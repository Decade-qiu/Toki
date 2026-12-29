package agents

import (
	"database/sql"
	"fmt"
	"github.com/gofrs/flock"
	"os"
	"path/filepath"
)

func parseSourceFilesWithSQLiteCache(source string, files []scanFile, opts scanOptions, finalizeEntries func([]TokenEntry) []TokenEntry) (*ParseResult, error) {
	pendingBeforeOpen := false
	if opts.FullScan && source == "codex" && opts.scanCachePathOverride == "" {
		_, pendingBeforeOpen = scanCacheSQLiteStatusAt(scanCachePathForOptions(opts))
	}
	strictBackgroundRebuild := source == "codex" && opts.FullScan && pendingBeforeOpen
	store, err := openScanCacheStoreForOptions(opts)
	if err != nil && strictBackgroundRebuild {
		return nil, scanCacheBackgroundRebuildPersistenceError("open", "", err)
	}
	cacheAvailable := err == nil
	if cacheAvailable {
		defer store.close()
		if err := store.begin(); err != nil {
			if strictBackgroundRebuild {
				return nil, scanCacheBackgroundRebuildPersistenceError("begin", "", err)
			}
			cacheAvailable = false
		}
	}

	snapshotClean := true
	seen := make(map[string]bool, len(files))
	stated := make([]statedScanFile, 0, len(files))
	byPath := make(map[string]int, len(files))
	for _, file := range files {
		if seen[file.Path] {
			continue
		}
		info, err := os.Stat(file.Path)
		if err != nil || info.IsDir() {
			snapshotClean = false
			continue
		}
		seen[file.Path] = true
		byPath[file.Path] = len(stated)
		stated = append(stated, statedScanFile{file: file, info: info})
	}

	useAggregated := finalizeEntries != nil &&
		opts.AllowPreAggregatedBuckets &&
		!opts.FullScan &&
		!scanCacheSourceRequiresFullEvents(source)

	var sourceFingerprint string
	if useAggregated && cacheAvailable && len(stated) > 0 && snapshotClean {
		if store.allFilesMatchMetadata(source, stated, byPath) {
			sourceFingerprint = scanCacheSourceFingerprint(source, stated)
			if buckets, sessions, ok := store.getSourceSnapshot(source, sourceFingerprint); ok {
				if buckets == nil {
					buckets = []BucketPayload{}
				}
				_ = store.finish(false)
				logf("  %-14s scan cache hit: %d files (aggregated)", source, len(stated))
				return &ParseResult{Buckets: buckets, Sessions: sessions}, nil
			}
		}
	}

	var migration *codexMigration
	if source == "codex" && cacheAvailable && useAggregated {
		migration = store.pendingCodexMigration()
	}
	needEvents := !opts.AllowPreAggregatedBuckets || scanCacheSourceRequiresFullEvents(source)

	cacheDirty := false
	fullyCached := true

	var allEntries []TokenEntry
	var allEvents []SessionEvent
	var allSessions []SessionPayload

	handled := make([]bool, len(stated))
	var changedCached map[int]scanCacheEntry
	var missing []string
	streamed := false
	if cacheAvailable && !opts.FullScan {
		changedCached = make(map[int]scanCacheEntry)
		if err := store.streamCachedSource(
			source,
			stated,
			byPath,
			opts,
			needEvents,
			handled,
			changedCached,
			&missing,
			&allEntries,
			&allEvents,
			&allSessions,
			migration,
		); err != nil {
			cacheAvailable = false
		} else {
			streamed = true
		}
	}

	for idx, sf := range stated {
		if handled[idx] {
			continue
		}
		file := sf.file
		info := sf.info

		var cached scanCacheEntry
		cachedOK := false
		if streamed {
			cached, cachedOK = changedCached[idx]
		} else if cacheAvailable {
			if opts.FullScan {
				if source == "codex" {
					if ps, ok := store.getParserState(file.Path); ok {
						cached.Source = source
						cached.ParserState = ps
						cachedOK = true
					}
				}
			} else {
				cached, cachedOK = store.get(file.Path, needEvents)
			}
		}
		cachedPendingMCPOverflow := cachedOK && codexPendingProgrammaticMCPStateOverflow(cached.ParserState)
		strictBackgroundRebuild = strictBackgroundRebuild || source == "codex" && opts.FullScan && cachedPendingMCPOverflow
		if cachedPendingMCPOverflow {
			snapshotClean = false
		}
		if cachedOK && !opts.FullScan && cached.matches(source, info, file) {
			migration.observe(file.Path, cached.ParserState)
			store.appendCachedResult(file.Path, source, cached, opts, &allEntries, &allEvents, &allSessions)
			continue
		}
		if cacheAvailable && cachedOK && !opts.FullScan && !cachedPendingMCPOverflow && scanCacheCanAppend(source, file, cached, info) {
			appended, err := store.appendChangedCachedResult(file, source, cached, info, opts, &allEntries, &allEvents, &allSessions, migration)
			if appended {
				fullyCached = false
				cacheDirty = true
				if err != nil {
					cacheAvailable = false
				}
				continue
			}
		}

		fullyCached = false
		parsed, err := file.Parse()
		if err != nil {
			snapshotClean = false
			if strictBackgroundRebuild {
				cause := scanCacheBackgroundRebuildParseError(file.Path, err, cachedPendingMCPOverflow)
				return nil, scanCacheFinishSQLiteRebuildRequired(store, cause)
			}
			// Without this, a file that never parses looks identical to one
			// that has nothing to report.
			logf("  %-14s parse failed: %s: %v", source, file.Path, err)
			// Preserve the previous parsed snapshot on transient read errors. This
			// avoids replacing aggregate buckets with partial totals just
			// because one local file was briefly unreadable during a scan.
			if opts.FullScan && cacheAvailable {
				cached, cachedOK = store.get(file.Path, needEvents)
			}
			if cachedOK && cached.Source == source {
				store.appendCachedResult(file.Path, source, cached, opts, &allEntries, &allEvents, &allSessions)
			}
			continue
		}
		if parsed == nil {
			parsed = &ParseResult{}
		}

		sessions := parsed.Sessions
		if sessions == nil && len(parsed.Events) > 0 {
			sessions = ExtractSessions(parsed.Events, source)
		}

		firstEvent, lastEvent := scanCacheEventRange(parsed.Events)
		entry := scanCacheEntry{
			Source:             source,
			Size:               info.Size(),
			ModTimeUnixNano:    info.ModTime().UnixNano(),
			FirstEventUnixNano: firstEvent,
			LastEventUnixNano:  lastEvent,
			Entries:            parsed.Entries,
			Events:             parsed.Events,
			Sessions:           sessions,
			CompleteLineEnd:    jsonlCompleteLineEnd(file.Path, info.Size()),
			ParserState:        parsed.CacheState,
		}
		migration.observe(file.Path, entry.ParserState)
		if cacheAvailable {
			if err := store.put(file.Path, entry); err != nil {
				if strictBackgroundRebuild {
					return nil, scanCacheBackgroundRebuildPersistenceError("write", file.Path, err)
				}
				cacheAvailable = false
			} else {
				cacheDirty = true
			}
		}

		allEntries = append(allEntries, parsed.Entries...)
		if scanCacheShouldReturnEvents(source, entry, opts) {
			allEvents = append(allEvents, parsed.Events...)
		}
		allSessions = append(allSessions, sessions...)
	}

	if cacheAvailable {
		var deleted bool
		var err error
		if streamed {
			deleted, err = store.deletePaths(missing)
		} else {
			deleted, err = store.deleteMissing(source, seen)
		}
		if err != nil {
			if strictBackgroundRebuild {
				return nil, scanCacheBackgroundRebuildPersistenceError("delete missing rows", "", err)
			}
			cacheAvailable = false
		} else if deleted {
			cacheDirty = true
		}
	}

	if useAggregated {
		allEntries = finalizeEntries(allEntries)
		buckets := AggregateToBuckets(allEntries)
		allEntries = nil
		if buckets == nil {
			buckets = []BucketPayload{}
		}
		if cacheAvailable {
			migrated := snapshotClean && migration != nil && migration.reconcile(seen, buckets)
			if snapshotClean && len(stated) > 0 {
				if sourceFingerprint == "" {
					sourceFingerprint = scanCacheSourceFingerprint(source, stated)
				}
				if err := store.putSourceSnapshot(source, sourceFingerprint, buckets, allSessions); err == nil {
					if migrated {
						if _, err := store.tx.Exec("DELETE FROM scan_cache_meta WHERE key=?", codexMigrationKey); err != nil {
							return nil, err
						}
					}
					cacheDirty = true
				}
			} else {
				if deleted, err := store.deleteSourceSnapshot(source); err == nil && deleted {
					cacheDirty = true
				}
			}
		}
		if cacheAvailable {
			if err := store.finish(cacheDirty || opts.FullScan); err != nil {
				if strictBackgroundRebuild {
					return nil, scanCacheBackgroundRebuildPersistenceError("commit", "", err)
				}
				logf("  %-14s scan cache save failed: %v", source, err)
			}
		}
		if len(stated) > 0 && fullyCached {
			logf("  %-14s scan cache hit: %d files", source, len(stated))
		}
		return &ParseResult{Buckets: buckets, Sessions: allSessions}, nil
	}

	if cacheAvailable && (cacheDirty || opts.FullScan) {
		if deleted, err := store.deleteSourceSnapshot(source); err == nil && deleted {
			cacheDirty = true
		}
	}
	if cacheAvailable {
		if err := store.finish(cacheDirty || opts.FullScan); err != nil {
			if strictBackgroundRebuild {
				return nil, scanCacheBackgroundRebuildPersistenceError("commit", "", err)
			}
			logf("  %-14s scan cache save failed: %v", source, err)
		}
	}
	if len(stated) > 0 && fullyCached {
		logf("  %-14s scan cache hit: %d files", source, len(stated))
	}

	return &ParseResult{Entries: allEntries, Events: allEvents, Sessions: allSessions}, nil
}

func (s *scanCacheStore) appendChangedCachedResult(file scanFile, source string, cached scanCacheEntry, info os.FileInfo, opts scanOptions, entries *[]TokenEntry, events *[]SessionEvent, sessions *[]SessionPayload, migration *codexMigration) (bool, error) {
	// get() fetches events_json in the same query when needed, so cached.Events is
	// already populated and eventsLoadedFromSQL is true. Fall back to a
	// separate getEvents() when events were not preloaded.
	cachedEvents := cached.Events
	if !cached.eventsLoadedFromSQL {
		var ok bool
		cachedEvents, ok = s.getEvents(file.Path)
		if !ok {
			return false, nil
		}
	}
	cached.Events = cachedEvents
	cached.eventsLoadedFromSQL = true

	parsed, err := file.ParseAppend(cached.Size, cached.ParserState)
	if err != nil {
		return false, nil
	}
	if parsed == nil {
		parsed = &ParseResult{}
	}

	migration.observe(file.Path, parsed.CacheState)
	combinedEntries := append(append([]TokenEntry{}, cached.Entries...), parsed.Entries...)
	combinedEvents := append(append([]SessionEvent{}, cached.Events...), parsed.Events...)
	var combinedSessions []SessionPayload
	if len(combinedEvents) > 0 {
		combinedSessions = ExtractSessions(combinedEvents, source)
	} else {
		combinedSessions = append(append([]SessionPayload{}, cached.Sessions...), parsed.Sessions...)
	}

	firstEvent, lastEvent := scanCacheEventRange(combinedEvents)
	entry := scanCacheEntry{
		Source:              source,
		Size:                info.Size(),
		ModTimeUnixNano:     info.ModTime().UnixNano(),
		FirstEventUnixNano:  firstEvent,
		LastEventUnixNano:   lastEvent,
		Entries:             combinedEntries,
		Events:              combinedEvents,
		Sessions:            combinedSessions,
		CompleteLineEnd:     jsonlCompleteLineEnd(file.Path, info.Size()),
		ParserState:         parsed.CacheState,
		eventsLoadedFromSQL: true,
	}
	putErr := s.put(file.Path, entry)

	*entries = append(*entries, combinedEntries...)
	if scanCacheShouldReturnEvents(source, entry, opts) {
		*events = append(*events, combinedEvents...)
	}
	*sessions = append(*sessions, combinedSessions...)
	return true, putErr
}

func scanCacheSQLiteStatusAt(path string) (bool, bool) {
	if _, err := os.Stat(path); err != nil {
		return false, false
	}
	db, err := sql.Open(sqliteDriver, path)
	if err != nil {
		return false, false
	}
	defer func() { _ = db.Close() }()

	var version string
	if err := db.QueryRow(`SELECT value FROM scan_cache_meta WHERE key = ?`, scanCacheVersionKey).Scan(&version); err != nil {
		return false, false
	}
	current := scanCacheVersionIsCompatible(version)
	if !current {
		return false, false
	}
	pending := scanCacheCompatibleVersionNeedsBackgroundRebuild(version) ||
		scanCacheReadBoolMeta(db, scanCacheBackgroundRebuildPendingKey)
	return true, pending
}

func scanCacheReadBoolMeta(q interface {
	QueryRow(string, ...interface{}) *sql.Row
}, key string) bool {
	var value string
	if err := q.QueryRow(`SELECT value FROM scan_cache_meta WHERE key = ?`, key).Scan(&value); err != nil {
		return false
	}
	return value == "1"
}

func scanCacheWriteBoolMeta(exec interface {
	Exec(string, ...interface{}) (sql.Result, error)
}, key string, value bool) error {
	stored := "0"
	if value {
		stored = "1"
	}
	_, err := exec.Exec(`INSERT INTO scan_cache_meta(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, stored)
	return err
}

func acquireSharedScanCacheLifecycleLock(path string) (*flock.Flock, error) {
	lockPath := scanCacheLifecycleLockPath(path)
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, fmt.Errorf("create scan cache lock directory: %w", err)
	}
	lock := flock.New(lockPath)
	if err := lock.RLock(); err != nil {
		return nil, fmt.Errorf("acquire shared scan cache lock: %w", err)
	}
	return lock, nil
}

func releaseScanCacheLifecycleLock(lock *flock.Flock) {
	if lock == nil {
		return
	}
	if err := lock.Unlock(); err != nil {
		logf("  scan cache lock release: %v", err)
	}
}

func scanCacheLifecycleLockPath(path string) string {
	return path + scanCacheLifecycleLockSuffix
}
