package agents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// scanCacheVersion tracks the local SQLite scan cache schema and parser
// revision. Incrementing it triggers incremental or per-source cache
// invalidation so newly parsed fields (such as reasoning tokens, edit lines,
// MCP calls, and skill reads) are populated cleanly.
const scanCacheVersion = 50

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
// Per-path mutexes serialize concurrent parsers sharing one cache file while
// allowing independent StateDirs (including parallel tests) to run concurrently.
var scanCacheLocks sync.Map // clean path -> *sync.Mutex

func lockScanCachePath(path string) func() {
	key := filepath.Clean(path)
	actual, _ := scanCacheLocks.LoadOrStore(key, &sync.Mutex{})
	mu := actual.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

var errScanCacheBackgroundRebuildIncomplete = errors.New("scan cache background rebuild incomplete")

// This allowlist must match gather jobs that persist rows through
// parseSourceFilesWithCache.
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

type scanOptions struct {
	FullScan                  bool
	AllowPreAggregatedBuckets bool
	Context                   context.Context
	StateDir                  string

	scanCachePathOverride      string
	scanCacheLifecycleLockHeld bool
}

type scanFile struct {
	Path        string
	Parse       func() (*ParseResult, error)
	ParseAppend func(offset int64, state json.RawMessage) (*ParseResult, error)
	// Additional dependencies beyond the primary file size and modification time.
	CanReuse func(json.RawMessage) bool
}

type scanCacheEntry struct {
	Source              string           `json:"source"`
	Size                int64            `json:"size"`
	ModTimeUnixNano     int64            `json:"modTimeUnixNano"`
	FirstEventUnixNano  int64            `json:"firstEventUnixNano,omitempty"`
	LastEventUnixNano   int64            `json:"lastEventUnixNano,omitempty"`
	Entries             []TokenEntry     `json:"entries,omitempty"`
	Events              []SessionEvent   `json:"events,omitempty"`
	Sessions            []SessionPayload `json:"sessions,omitempty"`
	CompleteLineEnd     bool             `json:"completeLineEnd,omitempty"`
	ParserState         json.RawMessage  `json:"parserState,omitempty"`
	eventsLoadedFromSQL bool             `json:"-"`
}

type statedScanFile struct {
	file scanFile
	info os.FileInfo
}

func parseSourceFilesWithCache(source string, files []scanFile, opts scanOptions) (*ParseResult, error) {
	return parseSourceFilesWithCacheInternal(source, files, opts, nil)
}

func parseSourceFilesWithAggregatedCache(source string, files []scanFile, opts scanOptions, finalizeEntries func([]TokenEntry) []TokenEntry) (*ParseResult, error) {
	result, err := parseSourceFilesWithCacheInternal(source, files, opts, finalizeEntries)
	if result != nil && result.Buckets == nil && finalizeEntries != nil {
		result.Entries = finalizeEntries(result.Entries)
	}
	return result, err
}

func parseSourceFilesWithCacheInternal(source string, files []scanFile, opts scanOptions, finalizeEntries func([]TokenEntry) []TokenEntry) (*ParseResult, error) {
	backend := scanCacheBackend()
	if backend == scanCacheBackendOff {
		return parseSourceFilesWithoutCache(source, files)
	}
	cachePath := scanCachePathForOptions(opts)
	if backend == scanCacheBackendSQLite && opts.scanCachePathOverride == "" && !opts.scanCacheLifecycleLockHeld {
		lifecycleLock, err := acquireSharedScanCacheLifecycleLock(cachePath)
		if err != nil {
			return nil, err
		}
		defer releaseScanCacheLifecycleLock(lifecycleLock)
		opts.scanCacheLifecycleLockHeld = true
	}

	unlockCache := lockScanCachePath(cachePath)
	defer unlockCache()

	switch backend {
	case scanCacheBackendOff:
		return parseSourceFilesWithoutCache(source, files)
	case scanCacheBackendJSON:
		return parseSourceFilesWithJSONCache(source, files, opts)
	default:
		return parseSourceFilesWithSQLiteCache(source, files, opts, finalizeEntries)
	}
}

func scanCacheSourceFingerprint(source string, stated []statedScanFile) string {
	ordered := make([]statedScanFile, len(stated))
	copy(ordered, stated)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].file.Path < ordered[j].file.Path
	})
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "v%d\x00%s\x00%d\x00", scanCacheVersion, source, len(ordered))
	for _, sf := range ordered {
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00%d\n", sf.file.Path, sf.info.Size(), sf.info.ModTime().UnixNano())
	}
	return hex.EncodeToString(h.Sum(nil))
}

func parseSourceFilesWithoutCache(source string, files []scanFile) (*ParseResult, error) {
	seen := make(map[string]bool, len(files))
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
	}

	return &ParseResult{Entries: allEntries, Events: allEvents, Sessions: allSessions}, nil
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

func scanCacheFinishSQLiteRebuildRequired(store *scanCacheStore, cause error) error {
	if store == nil || store.tx == nil {
		return cause
	}
	if err := scanCacheWriteBoolMeta(store.tx, scanCacheBackgroundRebuildPendingKey, true); err != nil {
		return fmt.Errorf("%w: persist background rebuild marker: %v", cause, err)
	}
	if err := store.finish(true); err != nil {
		return fmt.Errorf("%w: commit background rebuild marker: %v", cause, err)
	}
	return cause
}

func (e scanCacheEntry) matches(source string, info os.FileInfo, file scanFile) bool {
	return e.Source == source && e.Size == info.Size() && e.ModTimeUnixNano == info.ModTime().UnixNano() &&
		(file.CanReuse == nil || file.CanReuse(e.ParserState))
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
		return version < 48
	case "codex":
		return version < 50
	case "amp", "claude-code", "copilot", coworkSource, "openclaw":
		return version < 46
	}
	return false
}

func scanCacheCompatibleVersionNeedsCodexPre49Migration(value string) bool {
	version, err := strconv.Atoi(value)
	return err == nil && version >= scanCacheMinCompatibleVersion && version < 49
}

func scanCacheShouldReturnEvents(source string, entry scanCacheEntry, opts scanOptions) bool {
	if entry.FirstEventUnixNano == 0 || entry.LastEventUnixNano == 0 {
		return false
	}
	if scanCacheSourceRequiresFullEvents(source) {
		return true
	}
	return !opts.AllowPreAggregatedBuckets
}

func scanCacheSourceRequiresFullEvents(source string) bool {
	switch source {
	case "antigravity-cli", "openclaw", openCodeSource, dshSource, grokBuildSource:
		// These parser wrappers re-run ExtractSessions over the combined event
		// stream for fork dedup / multi-file sessions, so skipping or windowing
		// events would truncate session metrics.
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
	defer func() { _ = f.Close() }()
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

func scanCachePathIn(stateDir string) string {
	if scanCacheBackend() == scanCacheBackendJSON {
		return statePathIn(stateDir, "scan-cache.json")
	}
	return statePathIn(stateDir, "scan-cache.db")
}

func scanCachePathForOptions(opts scanOptions) string {
	if opts.scanCachePathOverride != "" {
		return opts.scanCachePathOverride
	}
	return scanCachePathIn(opts.StateDir)
}
