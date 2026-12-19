package agents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"

	"github.com/decade-app/decade/internal/atomicfile"
)

// scanCacheVersion tracks the local SQLite scan cache schema and parser
// revision. Incrementing it triggers incremental or per-source cache
// invalidation so newly parsed fields (such as reasoning tokens, edit lines,
// MCP calls, and skill reads) are populated cleanly.
const scanCacheVersion = 46

const scanCacheVersionKey = "version"
const scanCacheBackgroundRebuildPendingKey = "background_rebuild_pending"
const scanCacheBackgroundFullSyncPendingKey = "background_full_sync_pending"

const scanCacheMinCompatibleVersion = 41
const scanCacheLastGlobalRebuildVersion = 42

const scanCacheLifecycleLockSuffix = ".lock"
const (
	scanCacheBackendSQLite = "sqlite"
	scanCacheBackendJSON   = "json"
	scanCacheBackendOff    = "off"
)

// SQLite and legacy JSON cache backends share one local store. Parser jobs may
// run concurrently, but cache-backed file scans must serialize cache access so a
// long Codex transaction does not make another source silently drop cache writes.
var scanCacheMu sync.Mutex

var (
	scanCacheMaintenanceBusyTimeoutMS = 5000
	scanCacheMaintenanceAttempts      = 3
	scanCacheMaintenanceRetryDelay    = 250 * time.Millisecond
	syncScanCacheParentDir            = syncParentDir
)

var fastMenubarLargeCodexFileBytes int64 = 2 * 1024 * 1024
var fastMenubarRecentMCPDeltaBytes int64 = 512 * 1024
var fastMenubarMCPBoundaryRecoveryBytes int64 = 128 * 1024

var errCodexPendingMCPStateUnpersisted = errors.New("codex pending MCP cache state was not persisted")
var errScanCacheBackgroundRebuildIncomplete = errors.New("scan cache background rebuild incomplete")

// This allowlist must match gather jobs that persist rows through
// parseSourceFilesWithCache. Only these sources can make an atomic staging DB
// incomplete; all other parser failures remain best-effort.
var scanCacheAtomicRebuildRequiredSources = map[string]struct{}{
	"amp":           {},
	"claude-code":   {},
	"codex":         {},
	"copilot":       {},
	coworkSource:    {},
	dshSource:       {},
	grokBuildSource: {},
	"openclaw":      {},
}

func scanCacheAtomicRebuildRequiresSource(source string) bool {
	_, ok := scanCacheAtomicRebuildRequiredSources[source]
	return ok
}

type scanOptions struct {
	FullScan          bool
	FastMenubarReport bool
	CacheRebuildOnly  bool
	Context           context.Context
	TokenWindowStart  time.Time
	TokenWindowEnd    time.Time
	EventWindowStart  time.Time
	EventWindowEnd    time.Time
	FullReportStore   *fullReportStore

	scanCachePathOverride      string
	strictScanCacheRebuild     bool
	atomicScanCacheRebuild     bool
	scanCacheLifecycleLockHeld bool
	serviceReady               func() error
}

type scanFile struct {
	Path                  string
	Parse                 func() (*ParseResult, error)
	ParseAppend           func(offset int64, state json.RawMessage) (*ParseResult, error)
	ParseStream           func(context.Context, fullReportFileSink) (json.RawMessage, error)
	FullReportSemanticKey string
	// Additional dependencies beyond the primary file size and modification time.
	CanReuse func(json.RawMessage) bool
}

type scanCacheEntry struct {
	Source             string           `json:"source"`
	Size               int64            `json:"size"`
	ModTimeUnixNano    int64            `json:"modTimeUnixNano"`
	FirstEventUnixNano int64            `json:"firstEventUnixNano,omitempty"`
	LastEventUnixNano  int64            `json:"lastEventUnixNano,omitempty"`
	Entries            []TokenEntry     `json:"entries,omitempty"`
	Events             []SessionEvent   `json:"events,omitempty"`
	Sessions           []SessionPayload `json:"sessions,omitempty"`
	// EditLines is persisted so cache-hit files keep contributing real
	// AI-authored added/deleted lines (code_metric_version=2) to the headline.
	EditLines           []EditLineEntry `json:"editLines,omitempty"`
	CompleteLineEnd     bool            `json:"completeLineEnd,omitempty"`
	ParserState         json.RawMessage `json:"parserState,omitempty"`
	eventsLoadedFromSQL bool            `json:"-"`
}

type legacyScanCache struct {
	Version                         int                       `json:"version"`
	BackgroundRebuildPending        bool                      `json:"backgroundRebuildPending,omitempty"`
	BackgroundServerFullSyncPending bool                      `json:"backgroundServerFullSyncPending,omitempty"`
	Files                           map[string]scanCacheEntry `json:"files"`
	dirty                           bool
}

type scanCacheStore struct {
	db            *sql.DB
	tx            *sql.Tx
	lifecycleLock *flock.Flock
}

func parseSourceFilesWithCache(source string, files []scanFile, opts scanOptions) (*ParseResult, error) {
	if opts.FullScan && opts.FullReportStore != nil {
		return parseSourceFilesToFullReportStore(source, files, opts)
	}

	backend := scanCacheBackend()
	if backend == scanCacheBackendOff {
		return parseSourceFilesWithoutCache(source, files)
	}
	if backend == scanCacheBackendSQLite && opts.scanCachePathOverride == "" && !opts.scanCacheLifecycleLockHeld {
		lifecycleLock, err := acquireSharedScanCacheLifecycleLock(scanCachePath())
		if err != nil {
			return nil, err
		}
		defer releaseScanCacheLifecycleLock(lifecycleLock)
		opts.scanCacheLifecycleLockHeld = true
	}

	scanCacheMu.Lock()
	defer scanCacheMu.Unlock()

	switch backend {
	case scanCacheBackendOff:
		return parseSourceFilesWithoutCache(source, files)
	case scanCacheBackendJSON:
		return parseSourceFilesWithJSONCache(source, files, opts)
	default:
		return parseSourceFilesWithSQLiteCache(source, files, opts)
	}
}

func parseSourceFilesWithSQLiteCache(source string, files []scanFile, opts scanOptions) (*ParseResult, error) {
	pendingBeforeOpen := false
	if opts.scanCachePathOverride == "" {
		_, pendingBeforeOpen = scanCacheSQLiteStatusAt(scanCachePath())
	}
	strictBackgroundRebuild := opts.FullScan && opts.strictScanCacheRebuild && scanCacheAtomicRebuildRequiresSource(source)
	strictBackgroundRebuild = strictBackgroundRebuild || source == "codex" && opts.FullScan && (opts.CacheRebuildOnly || pendingBeforeOpen)
	store, err := openScanCacheStoreForOptions(opts)
	if err != nil && strictBackgroundRebuild {
		return nil, scanCacheBackgroundRebuildPersistenceError("open", "", err)
	}
	cacheAvailable := err == nil
	if cacheAvailable {
		defer store.close()
		if source == "codex" && opts.CacheRebuildOnly && opts.FullScan && !opts.atomicScanCacheRebuild {
			if err := scanCacheWriteBoolMeta(store.db, scanCacheBackgroundRebuildPendingKey, true); err != nil {
				return nil, scanCacheBackgroundRebuildPersistenceError("mark pending", "", err)
			}
		}
		if err := store.begin(); err != nil {
			if strictBackgroundRebuild {
				return nil, scanCacheBackgroundRebuildPersistenceError("begin", "", err)
			}
			cacheAvailable = false
		}
	}

	seen := make(map[string]bool, len(files))
	cacheDirty := false
	fullyCached := true

	var allEntries []TokenEntry
	var allEvents []SessionEvent
	var allSessions []SessionPayload
	var allEditLines []EditLineEntry

	for _, file := range files {
		if seen[file.Path] {
			continue
		}
		info, err := os.Stat(file.Path)
		if err != nil || info.IsDir() {
			continue
		}

		seen[file.Path] = true
		var cached scanCacheEntry
		cachedOK := false
		if cacheAvailable {
			cached, cachedOK = store.get(file.Path)
		}
		cachedPendingMCPOverflow := cachedOK && codexPendingProgrammaticMCPStateOverflow(cached.ParserState)
		strictBackgroundRebuild = strictBackgroundRebuild || source == "codex" && opts.FullScan && cachedPendingMCPOverflow
		if cachedOK && !opts.FullScan && cached.matches(source, info, file) {
			store.appendCachedResult(file.Path, source, cached, opts, &allEntries, &allEvents, &allSessions, &allEditLines)
			continue
		}
		if scanCacheShouldDeferLargeFastFile(source, info, opts) {
			fullyCached = false
			if cachedOK && cached.Source == source && cacheAvailable {
				store.appendCachedResult(file.Path, source, cached, opts, &allEntries, &allEvents, &allSessions, &allEditLines)
				if !cachedPendingMCPOverflow {
					if err := scanCacheAppendFastRecentMCPDelta(file, source, cached, info, opts, &allEntries); err != nil {
						logf("  %-14s recent MCP delta deferred: %s: %v", source, file.Path, err)
					}
				}
			}
			if cacheAvailable {
				if err := scanCacheWriteBoolMeta(store.tx, scanCacheBackgroundRebuildPendingKey, true); err != nil {
					logf("  %-14s scan cache rebuild marker failed: %v", source, err)
					cacheAvailable = false
				} else {
					cacheDirty = true
				}
			}
			continue
		}
		if cacheAvailable && cachedOK && !opts.FullScan && !cachedPendingMCPOverflow && scanCacheCanAppend(source, file, cached, info) {
			appended, err := store.appendChangedCachedResult(file, source, cached, info, opts, &allEntries, &allEvents, &allSessions, &allEditLines)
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
			if strictBackgroundRebuild {
				cause := scanCacheBackgroundRebuildParseError(file.Path, err, cachedPendingMCPOverflow)
				return nil, scanCacheFinishSQLiteRebuildRequired(store, opts, cause)
			}
			// Without this, a file that never parses looks identical to one
			// that has nothing to report.
			logf("  %-14s parse failed: %s: %v", source, file.Path, err)
			// Preserve the previous parsed snapshot on transient read errors. This
			// avoids replacing server-side aggregate buckets with partial totals just
			// because one local file was briefly unreadable during a report run.
			if cachedOK && cached.Source == source {
				store.appendCachedResult(file.Path, source, cached, opts, &allEntries, &allEvents, &allSessions, &allEditLines)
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
			EditLines:          parsed.EditLines,
			CompleteLineEnd:    jsonlCompleteLineEnd(file.Path, info.Size()),
			ParserState:        parsed.CacheState,
		}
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
		allEditLines = append(allEditLines, parsed.EditLines...)
	}

	if cacheAvailable {
		deleted, err := store.deleteMissing(source, seen)
		if err != nil {
			if strictBackgroundRebuild {
				return nil, scanCacheBackgroundRebuildPersistenceError("delete missing rows", "", err)
			}
			cacheAvailable = false
		} else if deleted {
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
	if len(files) > 0 && fullyCached {
		logf("  %-14s scan cache hit: %d files", source, len(files))
	}

	return &ParseResult{Entries: allEntries, Events: allEvents, Sessions: allSessions, EditLines: allEditLines}, nil
}

func parseSourceFilesWithJSONCache(source string, files []scanFile, opts scanOptions) (*ParseResult, error) {
	cache := loadLegacyScanCache()
	strictBackgroundRebuild := source == "codex" && opts.FullScan && (opts.CacheRebuildOnly || cache.BackgroundRebuildPending)
	if source == "codex" && opts.CacheRebuildOnly && opts.FullScan {
		cache.BackgroundRebuildPending = true
		if err := saveLegacyScanCache(cache); err != nil {
			return nil, scanCacheBackgroundRebuildPersistenceError("mark pending", "", err)
		}
	}
	seen := make(map[string]bool, len(files))
	changed := cache.dirty
	fullyCached := true

	var allEntries []TokenEntry
	var allEvents []SessionEvent
	var allSessions []SessionPayload
	var allEditLines []EditLineEntry

	for _, file := range files {
		if seen[file.Path] {
			continue
		}
		info, err := os.Stat(file.Path)
		if err != nil || info.IsDir() {
			continue
		}

		seen[file.Path] = true
		cached, ok := cache.Files[file.Path]
		cachedPendingMCPOverflow := ok && codexPendingProgrammaticMCPStateOverflow(cached.ParserState)
		strictBackgroundRebuild = strictBackgroundRebuild || source == "codex" && opts.FullScan && cachedPendingMCPOverflow
		if ok && !opts.FullScan && cached.matches(source, info, file) {
			allEntries = append(allEntries, cached.Entries...)
			allEvents = append(allEvents, cached.Events...)
			allSessions = append(allSessions, cached.Sessions...)
			allEditLines = append(allEditLines, cached.EditLines...)
			continue
		}
		if scanCacheShouldDeferLargeFastFile(source, info, opts) {
			fullyCached = false
			if ok && cached.Source == source {
				allEntries = append(allEntries, cached.Entries...)
				allEvents = append(allEvents, cached.Events...)
				allSessions = append(allSessions, cached.Sessions...)
				allEditLines = append(allEditLines, cached.EditLines...)
				if !cachedPendingMCPOverflow {
					if err := scanCacheAppendFastRecentMCPDelta(file, source, cached, info, opts, &allEntries); err != nil {
						logf("  %-14s recent MCP delta deferred: %s: %v", source, file.Path, err)
					}
				}
			}
			cache.BackgroundRebuildPending = true
			changed = true
			continue
		}

		fullyCached = false
		parsed, err := file.Parse()
		if err != nil {
			if strictBackgroundRebuild {
				cache.BackgroundRebuildPending = true
				cause := scanCacheBackgroundRebuildParseError(file.Path, err, cachedPendingMCPOverflow)
				if saveErr := saveLegacyScanCache(cache); saveErr != nil {
					return nil, fmt.Errorf("%w: persist background rebuild marker: %v", cause, saveErr)
				}
				return nil, cause
			}
			// Same for the legacy JSON cache path.
			logf("  %-14s parse failed: %s: %v", source, file.Path, err)
			if ok && cached.Source == source {
				allEntries = append(allEntries, cached.Entries...)
				allEvents = append(allEvents, cached.Events...)
				allSessions = append(allSessions, cached.Sessions...)
				allEditLines = append(allEditLines, cached.EditLines...)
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
		cache.Files[file.Path] = scanCacheEntry{
			Source:             source,
			Size:               info.Size(),
			ModTimeUnixNano:    info.ModTime().UnixNano(),
			FirstEventUnixNano: firstEvent,
			LastEventUnixNano:  lastEvent,
			Entries:            parsed.Entries,
			Events:             parsed.Events,
			Sessions:           sessions,
			EditLines:          parsed.EditLines,
			CompleteLineEnd:    jsonlCompleteLineEnd(file.Path, info.Size()),
			ParserState:        parsed.CacheState,
		}
		changed = true

		allEntries = append(allEntries, parsed.Entries...)
		allEvents = append(allEvents, parsed.Events...)
		allSessions = append(allSessions, sessions...)
		allEditLines = append(allEditLines, parsed.EditLines...)
	}

	for path, entry := range cache.Files {
		if entry.Source == source && !seen[path] {
			delete(cache.Files, path)
			changed = true
		}
	}

	if changed || opts.FullScan {
		if err := saveLegacyScanCache(cache); err != nil {
			if strictBackgroundRebuild {
				return nil, scanCacheBackgroundRebuildPersistenceError("save", "", err)
			}
			logf("  %-14s scan cache save failed: %v", source, err)
		}
	}
	if len(files) > 0 && fullyCached {
		logf("  %-14s scan cache hit: %d files", source, len(files))
	}

	return &ParseResult{Entries: allEntries, Events: allEvents, Sessions: allSessions, EditLines: allEditLines}, nil
}

func parseSourceFilesWithoutCache(source string, files []scanFile) (*ParseResult, error) {
	seen := make(map[string]bool, len(files))
	var allEntries []TokenEntry
	var allEvents []SessionEvent
	var allSessions []SessionPayload
	var allEditLines []EditLineEntry

	for _, file := range files {
		if seen[file.Path] {
			continue
		}
		info, err := os.Stat(file.Path)
		if err != nil || info.IsDir() {
			continue
		}
		seen[file.Path] = true
		parsed, err := file.Parse()
		if err != nil {
			continue
		}
		if parsed == nil {
			parsed = &ParseResult{}
		}
		sessions := parsed.Sessions
		if sessions == nil && len(parsed.Events) > 0 {
			sessions = ExtractSessions(parsed.Events, source)
		}
		allEntries = append(allEntries, parsed.Entries...)
		allEvents = append(allEvents, parsed.Events...)
		allSessions = append(allSessions, sessions...)
		allEditLines = append(allEditLines, parsed.EditLines...)
	}

	return &ParseResult{Entries: allEntries, Events: allEvents, Sessions: allSessions, EditLines: allEditLines}, nil
}

func scanCacheCanAppend(source string, file scanFile, cached scanCacheEntry, info os.FileInfo) bool {
	if file.ParseAppend == nil || (file.CanReuse != nil && !file.CanReuse(cached.ParserState)) {
		return false
	}
	if cached.Source != source || info.Size() <= cached.Size {
		return false
	}
	if !cached.CompleteLineEnd || len(cached.ParserState) == 0 {
		return false
	}
	if !strings.HasSuffix(strings.ToLower(file.Path), ".jsonl") {
		return false
	}
	return true
}

func (s *scanCacheStore) appendChangedCachedResult(file scanFile, source string, cached scanCacheEntry, info os.FileInfo, opts scanOptions, entries *[]TokenEntry, events *[]SessionEvent, sessions *[]SessionPayload, editLines *[]EditLineEntry) (bool, error) {
	// get() now fetches events_json in the same query, so cached.Events is
	// already populated and eventsLoadedFromSQL is true. Fall back to a
	// separate getEvents() only if the events were not loaded (e.g. a
	// partially-written row from an older CLI version).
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

	combinedEntries := append(append([]TokenEntry{}, cached.Entries...), parsed.Entries...)
	combinedEvents := append(append([]SessionEvent{}, cached.Events...), parsed.Events...)
	combinedEditLines := append(append([]EditLineEntry{}, cached.EditLines...), parsed.EditLines...)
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
		EditLines:           combinedEditLines,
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
	*editLines = append(*editLines, combinedEditLines...)
	return true, putErr
}

func scanCacheShouldDeferLargeFastFile(source string, info os.FileInfo, opts scanOptions) bool {
	return opts.FastMenubarReport &&
		!opts.FullScan &&
		source == "codex" &&
		fastMenubarLargeCodexFileBytes > 0 &&
		info != nil &&
		info.Size() > fastMenubarLargeCodexFileBytes
}

func scanCacheAppendFastRecentMCPDelta(file scanFile, source string, cached scanCacheEntry, info os.FileInfo, opts scanOptions, entries *[]TokenEntry) error {
	if source != "codex" || !opts.FastMenubarReport || entries == nil || info == nil {
		return nil
	}
	if codexPendingProgrammaticMCPStateOverflow(cached.ParserState) {
		return errCodexPendingMCPStateOverflow
	}
	if fastMenubarRecentMCPDeltaBytes <= 0 || cached.Size <= 0 || info.Size() <= cached.Size || !cached.CompleteLineEnd {
		return nil
	}
	if isCompressedJSONLPath(file.Path) {
		return nil
	}
	offset := cached.Size
	skipPartial := false
	if delta := info.Size() - cached.Size; delta > fastMenubarRecentMCPDeltaBytes {
		offset = info.Size() - fastMenubarRecentMCPDeltaBytes
		skipPartial = true
	}
	recent, err := parseCodexRecentMCPDelta(file.Path, codexRecentMCPDeltaOptions{
		TailOffset:            offset,
		TailEnd:               info.Size(),
		SkipTailPartialLine:   skipPartial,
		BoundaryOffset:        cached.Size,
		BoundaryRecoveryBytes: fastMenubarMCPBoundaryRecoveryBytes,
		State:                 cached.ParserState,
		Source:                source,
	})
	if err != nil {
		return err
	}
	*entries = append(*entries, recent.Entries...)
	return nil
}

func scanCacheRebuildRequiredError(opts scanOptions, cause error) error {
	if opts.FastMenubarReport {
		return fmt.Errorf("%w: %w", errFastMenubarCacheRebuildRequired, cause)
	}
	return cause
}

func scanCacheBackgroundRebuildParseError(path string, parseErr error, pendingMCPOverflow bool) error {
	if pendingMCPOverflow {
		return fmt.Errorf("%w: %w: full parse failed for %s: %v", errScanCacheBackgroundRebuildIncomplete, errCodexPendingMCPStateOverflow, path, parseErr)
	}
	return fmt.Errorf("%w: full parse failed for %s: %v", errScanCacheBackgroundRebuildIncomplete, path, parseErr)
}

func scanCacheBackgroundRebuildPersistenceError(operation, path string, persistErr error) error {
	if path == "" {
		return fmt.Errorf("%w: cache %s failed: %v", errScanCacheBackgroundRebuildIncomplete, operation, persistErr)
	}
	return fmt.Errorf("%w: cache %s failed for %s: %v", errScanCacheBackgroundRebuildIncomplete, operation, path, persistErr)
}

func scanCacheFinishSQLiteRebuildRequired(store *scanCacheStore, opts scanOptions, cause error) error {
	rebuildErr := scanCacheRebuildRequiredError(opts, cause)
	if opts.atomicScanCacheRebuild {
		if store != nil && store.tx != nil {
			_ = store.finish(false)
		}
		return rebuildErr
	}
	if store == nil || store.tx == nil {
		return rebuildErr
	}
	if err := scanCacheWriteBoolMeta(store.tx, scanCacheBackgroundRebuildPendingKey, true); err != nil {
		return fmt.Errorf("%w: persist background rebuild marker: %v", rebuildErr, err)
	}
	if err := store.finish(true); err != nil {
		return fmt.Errorf("%w: commit background rebuild marker: %v", rebuildErr, err)
	}
	return rebuildErr
}

func (e scanCacheEntry) matches(source string, info os.FileInfo, file scanFile) bool {
	return e.Source == source && e.Size == info.Size() && e.ModTimeUnixNano == info.ModTime().UnixNano() &&
		(file.CanReuse == nil || file.CanReuse(e.ParserState))
}

func scanCacheSQLiteStatusAt(path string) (bool, bool) {
	if _, err := os.Stat(path); err != nil {
		return false, false
	}
	db, err := sql.Open(sqliteDriver, path)
	if err != nil {
		return false, false
	}
	defer db.Close()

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

func scanCacheVersionIsCompatible(value string) bool {
	version, err := strconv.Atoi(value)
	return err == nil && version >= scanCacheMinCompatibleVersion && version <= scanCacheVersion
}

func scanCacheCompatibleVersionNeedsBackgroundRebuild(value string) bool {
	version, err := strconv.Atoi(value)
	return err == nil &&
		version >= scanCacheMinCompatibleVersion &&
		version < scanCacheLastGlobalRebuildVersion
}

func scanCacheCompatibleVersionNeedsServerFullSync(value string) bool {
	version, err := strconv.Atoi(value)
	return err == nil && version >= scanCacheMinCompatibleVersion && version < scanCacheVersion
}

func scanCacheCompatibleVersionNeedsSourceInvalidation(value, source string) bool {
	version, err := strconv.Atoi(value)
	if err != nil || version < scanCacheMinCompatibleVersion {
		return false
	}
	switch source {
	case grokBuildSource:
		return version < 44
	case "codex":
		return version < 45
	case "amp", "claude-code", "copilot", coworkSource, "openclaw":
		return version < 46
	}
	return false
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

type atomicScanCacheRebuild struct {
	activePath                     string
	tempPath                       string
	lock                           *flock.Flock
	serverFullSyncPendingAfterSwap bool
	committed                      bool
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

func openScanCacheStore() (*scanCacheStore, error) {
	path := scanCachePath()
	lifecycleLock, err := acquireSharedScanCacheLifecycleLock(path)
	if err != nil {
		return nil, err
	}
	store, err := openScanCacheStoreAt(path, true)
	if err != nil {
		releaseScanCacheLifecycleLock(lifecycleLock)
		return nil, err
	}
	store.lifecycleLock = lifecycleLock
	return store, nil
}

func openScanCacheStoreForOptions(opts scanOptions) (*scanCacheStore, error) {
	if opts.scanCachePathOverride != "" {
		return openScanCacheStoreAt(opts.scanCachePathOverride, false)
	}
	if opts.scanCacheLifecycleLockHeld {
		return openScanCacheStoreAt(scanCachePath(), true)
	}
	return openScanCacheStore()
}

func openScanCacheStoreAt(path string, resetInvalidDefault bool) (*scanCacheStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	store, err := openSQLiteScanCache(path)
	if err != nil {
		return nil, err
	}
	if err := store.init(); err != nil {
		store.close()
		if !resetInvalidDefault {
			return nil, err
		}
		_ = os.Remove(path)
		_ = os.Remove(path + "-wal")
		_ = os.Remove(path + "-shm")
		store, err = openSQLiteScanCache(path)
		if err != nil {
			return nil, err
		}
		if err := store.init(); err != nil {
			store.close()
			return nil, err
		}
	}
	_ = os.Chmod(path, 0o600)
	return store, nil
}

func openSQLiteScanCache(path string) (*scanCacheStore, error) {
	db, err := sql.Open(sqliteDriver, path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return &scanCacheStore{db: db}, nil
}

func (s *scanCacheStore) init() error {
	if _, err := s.db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`PRAGMA synchronous = NORMAL`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS scan_cache_meta (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`); err != nil {
		return err
	}

	var version string
	err := s.db.QueryRow(`SELECT value FROM scan_cache_meta WHERE key = ?`, scanCacheVersionKey).Scan(&version)
	if err == sql.ErrNoRows || (err == nil && !scanCacheVersionIsCompatible(version)) {
		return s.reset()
	}
	if err != nil {
		return err
	}
	if err := s.createTables(); err != nil {
		return err
	}
	for source := range scanCacheAtomicRebuildRequiredSources {
		if scanCacheCompatibleVersionNeedsSourceInvalidation(version, source) {
			if _, err := s.db.Exec("DELETE FROM scan_files WHERE source = ?", source); err != nil {
				return err
			}
		}
	}
	if version != strconv.Itoa(scanCacheVersion) {
		needsRebuild := scanCacheCompatibleVersionNeedsBackgroundRebuild(version) ||
			scanCacheReadBoolMeta(s.db, scanCacheBackgroundRebuildPendingKey)
		needsServerFullSync := scanCacheCompatibleVersionNeedsServerFullSync(version) ||
			scanCacheReadBoolMeta(s.db, scanCacheBackgroundFullSyncPendingKey)
		if _, err := s.db.Exec(`UPDATE scan_cache_meta SET value = ? WHERE key = ?`, strconv.Itoa(scanCacheVersion), scanCacheVersionKey); err != nil {
			return err
		}
		if err := scanCacheWriteBoolMeta(s.db, scanCacheBackgroundRebuildPendingKey, needsRebuild); err != nil {
			return err
		}
		return scanCacheWriteBoolMeta(s.db, scanCacheBackgroundFullSyncPendingKey, needsServerFullSync)
	}
	if !scanCacheReadBoolMeta(s.db, scanCacheBackgroundRebuildPendingKey) {
		if err := scanCacheWriteBoolMeta(s.db, scanCacheBackgroundRebuildPendingKey, false); err != nil {
			return err
		}
	}
	if !scanCacheReadBoolMeta(s.db, scanCacheBackgroundFullSyncPendingKey) {
		return scanCacheWriteBoolMeta(s.db, scanCacheBackgroundFullSyncPendingKey, false)
	}
	return nil
}

func (s *scanCacheStore) reset() error {
	if _, err := s.db.Exec(`DROP TABLE IF EXISTS scan_files`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM scan_cache_meta`); err != nil {
		return err
	}
	if err := s.createTables(); err != nil {
		return err
	}
	if _, err := s.db.Exec(`INSERT INTO scan_cache_meta(key, value) VALUES(?, ?)`, scanCacheVersionKey, strconv.Itoa(scanCacheVersion)); err != nil {
		return err
	}
	if err := scanCacheWriteBoolMeta(s.db, scanCacheBackgroundRebuildPendingKey, false); err != nil {
		return err
	}
	return scanCacheWriteBoolMeta(s.db, scanCacheBackgroundFullSyncPendingKey, false)
}

func (s *scanCacheStore) createTables() error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS scan_files (
			path TEXT PRIMARY KEY,
			source TEXT NOT NULL,
			size INTEGER NOT NULL,
			mtime_ns INTEGER NOT NULL,
			first_event_ns INTEGER NOT NULL DEFAULT 0,
			last_event_ns INTEGER NOT NULL DEFAULT 0,
			entries_json BLOB NOT NULL,
			events_json BLOB NOT NULL,
			sessions_json BLOB NOT NULL,
			edit_lines_json BLOB NOT NULL DEFAULT '[]',
			complete_line_end INTEGER NOT NULL DEFAULT 0,
			parser_state_json BLOB NOT NULL DEFAULT '',
			updated_at_ns INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_scan_files_source ON scan_files(source)`,
		`CREATE INDEX IF NOT EXISTS idx_scan_files_source_events ON scan_files(source, last_event_ns, first_event_ns)`,
	}
	for _, stmt := range statements {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *scanCacheStore) begin() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	s.tx = tx
	return nil
}

func (s *scanCacheStore) close() {
	if err := s.closeWithError(); err != nil {
		logf("  scan cache close: %v", err)
	}
}

func (s *scanCacheStore) closeWithError() error {
	if s == nil {
		return nil
	}
	var out error
	if s.tx != nil {
		_ = s.tx.Rollback()
		s.tx = nil
	}
	if s.db != nil {
		if err := s.db.Close(); err != nil {
			out = errors.Join(out, err)
		}
		s.db = nil
	}
	if s.lifecycleLock != nil {
		if err := s.lifecycleLock.Unlock(); err != nil {
			out = errors.Join(out, err)
		}
		s.lifecycleLock = nil
	}
	return out
}

func (s *scanCacheStore) finish(commit bool) error {
	if s.tx == nil {
		return nil
	}
	tx := s.tx
	s.tx = nil
	if !commit {
		return tx.Rollback()
	}
	return tx.Commit()
}

func (s *scanCacheStore) get(path string) (scanCacheEntry, bool) {
	if s == nil || s.tx == nil {
		return scanCacheEntry{}, false
	}
	var entry scanCacheEntry
	var entriesJSON, sessionsJSON, editLinesJSON, eventsJSON []byte
	var completeLineEnd int
	// Fetch events_json in the same query to avoid a second round-trip per
	// cached file (the previous get()/getEvents() split issued 2 queries for
	// every file where events were needed — an N+1 pattern on large scans).
	// The extra column read is far cheaper than a separate statement execution.
	err := s.tx.QueryRow(`SELECT source, size, mtime_ns, first_event_ns, last_event_ns, entries_json, sessions_json, edit_lines_json, complete_line_end, parser_state_json, events_json
		FROM scan_files WHERE path = ?`, path).Scan(
		&entry.Source,
		&entry.Size,
		&entry.ModTimeUnixNano,
		&entry.FirstEventUnixNano,
		&entry.LastEventUnixNano,
		&entriesJSON,
		&sessionsJSON,
		&editLinesJSON,
		&completeLineEnd,
		&entry.ParserState,
		&eventsJSON,
	)
	if err != nil {
		return scanCacheEntry{}, false
	}
	entry.CompleteLineEnd = completeLineEnd != 0
	if json.Unmarshal(entriesJSON, &entry.Entries) != nil {
		return scanCacheEntry{}, false
	}
	if json.Unmarshal(sessionsJSON, &entry.Sessions) != nil {
		return scanCacheEntry{}, false
	}
	// edit_lines_json defaults to '[]' for rows written before this column; an
	// unmarshal failure leaves EditLines nil (file re-parses on next scan).
	_ = json.Unmarshal(editLinesJSON, &entry.EditLines)
	// events_json defaults to '[]' for rows written before this column existed.
	// Unmarshal eagerly so appendCachedResult never needs a separate getEvents()
	// query; an empty events array is harmless when events are not returned.
	if len(eventsJSON) > 0 {
		_ = json.Unmarshal(eventsJSON, &entry.Events)
	}
	entry.eventsLoadedFromSQL = true
	return entry, true
}

func (s *scanCacheStore) appendCachedResult(path, source string, cached scanCacheEntry, opts scanOptions, entries *[]TokenEntry, events *[]SessionEvent, sessions *[]SessionPayload, editLines *[]EditLineEntry) {
	*entries = append(*entries, cached.Entries...)
	if scanCacheShouldReturnEvents(source, cached, opts) {
		if !cached.eventsLoadedFromSQL {
			if loaded, ok := s.getEvents(path); ok {
				cached.Events = loaded
				cached.eventsLoadedFromSQL = true
			}
		}
		*events = append(*events, cached.Events...)
	}
	*sessions = append(*sessions, cached.Sessions...)
	*editLines = append(*editLines, cached.EditLines...)
}

func (s *scanCacheStore) getEvents(path string) ([]SessionEvent, bool) {
	if s == nil || s.tx == nil {
		return nil, false
	}
	var eventsJSON []byte
	if err := s.tx.QueryRow(`SELECT events_json FROM scan_files WHERE path = ?`, path).Scan(&eventsJSON); err != nil {
		return nil, false
	}
	var events []SessionEvent
	if json.Unmarshal(eventsJSON, &events) != nil {
		return nil, false
	}
	return events, true
}

func (s *scanCacheStore) put(path string, entry scanCacheEntry) error {
	if s == nil || s.tx == nil {
		return nil
	}
	entriesJSON, err := json.Marshal(entry.Entries)
	if err != nil {
		return err
	}
	eventsJSON, err := json.Marshal(entry.Events)
	if err != nil {
		return err
	}
	sessionsJSON, err := json.Marshal(entry.Sessions)
	if err != nil {
		return err
	}
	editLinesJSON, err := json.Marshal(entry.EditLines)
	if err != nil {
		return err
	}
	parserState := []byte(entry.ParserState)
	if parserState == nil {
		parserState = []byte{}
	}
	completeLineEnd := 0
	if entry.CompleteLineEnd {
		completeLineEnd = 1
	}
	_, err = s.tx.Exec(`INSERT INTO scan_files (
			path, source, size, mtime_ns, first_event_ns, last_event_ns,
			entries_json, events_json, sessions_json, edit_lines_json, complete_line_end, parser_state_json, updated_at_ns
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET
			source = excluded.source,
			size = excluded.size,
			mtime_ns = excluded.mtime_ns,
			first_event_ns = excluded.first_event_ns,
			last_event_ns = excluded.last_event_ns,
			entries_json = excluded.entries_json,
			events_json = excluded.events_json,
			sessions_json = excluded.sessions_json,
			edit_lines_json = excluded.edit_lines_json,
			complete_line_end = excluded.complete_line_end,
			parser_state_json = excluded.parser_state_json,
			updated_at_ns = excluded.updated_at_ns`,
		path,
		entry.Source,
		entry.Size,
		entry.ModTimeUnixNano,
		entry.FirstEventUnixNano,
		entry.LastEventUnixNano,
		entriesJSON,
		eventsJSON,
		sessionsJSON,
		editLinesJSON,
		completeLineEnd,
		parserState,
		time.Now().UTC().UnixNano(),
	)
	return err
}

func (s *scanCacheStore) deleteMissing(source string, seen map[string]bool) (bool, error) {
	if s == nil || s.tx == nil {
		return false, nil
	}
	rows, err := s.tx.Query(`SELECT path FROM scan_files WHERE source = ?`, source)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	var missing []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return false, err
		}
		if !seen[path] {
			missing = append(missing, path)
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	for _, path := range missing {
		if _, err := s.tx.Exec(`DELETE FROM scan_files WHERE path = ?`, path); err != nil {
			return false, err
		}
	}
	return len(missing) > 0, nil
}

func scanCacheShouldReturnEvents(source string, entry scanCacheEntry, opts scanOptions) bool {
	if entry.FirstEventUnixNano == 0 || entry.LastEventUnixNano == 0 {
		return false
	}
	if scanCacheSourceRequiresFullEvents(source) {
		return true
	}
	if opts.EventWindowStart.IsZero() || opts.EventWindowEnd.IsZero() {
		return true
	}
	first := time.Unix(0, entry.FirstEventUnixNano).UTC()
	last := time.Unix(0, entry.LastEventUnixNano).UTC()
	return sessionOverlapsWindow(first, last, opts.EventWindowStart, opts.EventWindowEnd)
}

func scanCacheSourceRequiresFullEvents(source string) bool {
	switch source {
	case "openclaw", openCodeSource:
		// These parser wrappers re-run ExtractSessions over the combined event
		// stream for fork dedup, so returning a time-windowed subset would
		// truncate session metrics.
		return true
	default:
		return false
	}
}

func scanCacheEventRange(events []SessionEvent) (int64, int64) {
	var first, last time.Time
	for _, ev := range events {
		if ev.Timestamp.IsZero() {
			continue
		}
		ts := ev.Timestamp.UTC()
		if first.IsZero() || ts.Before(first) {
			first = ts
		}
		if last.IsZero() || ts.After(last) {
			last = ts
		}
	}
	if first.IsZero() || last.IsZero() {
		return 0, 0
	}
	return first.UnixNano(), last.UnixNano()
}

func jsonlCompleteLineEnd(path string, size int64) bool {
	if size <= 0 {
		return true
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var last [1]byte
	n, err := f.ReadAt(last[:], size-1)
	return err == nil && n == 1 && last[0] == '\n'
}

func scanCacheBackend() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("DECADE_COLLECTOR_SCAN_CACHE_BACKEND"))) {
	case "", scanCacheBackendSQLite:
		return scanCacheBackendSQLite
	case scanCacheBackendJSON, "legacy":
		return scanCacheBackendJSON
	case scanCacheBackendOff, "none", "disabled", "false", "0":
		return scanCacheBackendOff
	default:
		return scanCacheBackendSQLite
	}
}

func scanCachePath() string {
	if scanCacheBackend() == scanCacheBackendJSON {
		return statePath("scan-cache.json")
	}
	return statePath("scan-cache.db")
}

func loadLegacyScanCache() *legacyScanCache {
	path := scanCachePath()
	data, err := os.ReadFile(path)
	if err != nil {
		return newLegacyScanCache()
	}

	var cache legacyScanCache
	if json.Unmarshal(data, &cache) != nil || !scanCacheVersionIsCompatible(strconv.Itoa(cache.Version)) || cache.Files == nil {
		return newLegacyScanCache()
	}
	previousVersion := strconv.Itoa(cache.Version)
	if scanCacheCompatibleVersionNeedsBackgroundRebuild(previousVersion) {
		cache.BackgroundRebuildPending = true
	}
	if scanCacheCompatibleVersionNeedsServerFullSync(previousVersion) {
		cache.BackgroundServerFullSyncPending = true
	}
	for path, entry := range cache.Files {
		if scanCacheCompatibleVersionNeedsSourceInvalidation(previousVersion, entry.Source) {
			delete(cache.Files, path)
		}
	}
	cache.dirty = cache.Version != scanCacheVersion
	cache.Version = scanCacheVersion
	return &cache
}

func newLegacyScanCache() *legacyScanCache {
	return &legacyScanCache{Version: scanCacheVersion, Files: make(map[string]scanCacheEntry)}
}

func saveLegacyScanCache(cache *legacyScanCache) error {
	path := scanCachePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	data, err := json.Marshal(cache)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".scan-cache-*.json")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := atomicfile.Replace(tmpPath, path); err != nil {
		return err
	}
	cache.dirty = false
	return nil
}
