package agents

import (
	"encoding/json"
	"fmt"
	"github.com/decade-app/decade/internal/atomicfile"
	"os"
	"path/filepath"
	"strconv"
)

type legacyScanCache struct {
	Version                         int                       `json:"version"`
	BackgroundRebuildPending        bool                      `json:"backgroundRebuildPending,omitempty"`
	BackgroundServerFullSyncPending bool                      `json:"backgroundServerFullSyncPending,omitempty"`
	Files                           map[string]scanCacheEntry `json:"files"`
	dirty                           bool
}

func parseSourceFilesWithJSONCache(source string, files []scanFile, opts scanOptions) (*ParseResult, error) {
	cache := loadLegacyScanCache(opts.StateDir)
	strictBackgroundRebuild := source == "codex" && opts.FullScan && cache.BackgroundRebuildPending
	seen := make(map[string]bool, len(files))
	changed := cache.dirty
	fullyCached := true

	var allEntries []TokenEntry
	var allEvents []SessionEvent
	var allSessions []SessionPayload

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
			continue
		}

		fullyCached = false
		parsed, err := file.Parse()
		if err != nil {
			if strictBackgroundRebuild {
				cache.BackgroundRebuildPending = true
				cause := scanCacheBackgroundRebuildParseError(file.Path, err, cachedPendingMCPOverflow)
				if saveErr := saveLegacyScanCache(opts.StateDir, cache); saveErr != nil {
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
			CompleteLineEnd:    jsonlCompleteLineEnd(file.Path, info.Size()),
			ParserState:        parsed.CacheState,
		}
		changed = true

		allEntries = append(allEntries, parsed.Entries...)
		allEvents = append(allEvents, parsed.Events...)
		allSessions = append(allSessions, sessions...)
	}

	for path, entry := range cache.Files {
		if entry.Source == source && !seen[path] {
			delete(cache.Files, path)
			changed = true
		}
	}

	if changed || opts.FullScan {
		if err := saveLegacyScanCache(opts.StateDir, cache); err != nil {
			if strictBackgroundRebuild {
				return nil, scanCacheBackgroundRebuildPersistenceError("save", "", err)
			}
			logf("  %-14s scan cache save failed: %v", source, err)
		}
	}
	if len(files) > 0 && fullyCached {
		logf("  %-14s scan cache hit: %d files", source, len(files))
	}

	return &ParseResult{Entries: allEntries, Events: allEvents, Sessions: allSessions}, nil
}

func loadLegacyScanCache(stateDir string) *legacyScanCache {
	path := scanCachePathIn(stateDir)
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

func saveLegacyScanCache(stateDir string, cache *legacyScanCache) error {
	path := scanCachePathIn(stateDir)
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
	defer func() { _ = os.Remove(tmpPath) }()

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
