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
)

const (
	fullReportStoreVersion             = 4
	fullReportParserVersionPrefix      = "scan-cache-v"
	fullReportSemanticRevision         = 2
	defaultFullReportBatchRows         = 512
	defaultFullReportStageBatchRows    = 4096
	defaultFullReportBatchBytes        = 4 * 1024 * 1024
	defaultFullReportMaintenanceRows   = 8192
	defaultFullReportWALMaxBytes       = int64(256 * 1024 * 1024)
	defaultFullReportStoreMaxBytes     = int64(32 * 1024 * 1024 * 1024)
	defaultFullReportDiskReserve       = int64(5 * 1024 * 1024 * 1024)
	fullReportWALCheckpointNumerator   = int64(3)
	fullReportWALCheckpointDenominator = int64(4)
	fullReportCheckpointBusyTimeout    = 5 * time.Second
	fullReportCheckpointRetryDelay     = 200 * time.Millisecond
	fullReportManagedTempDirName       = "decade-full-report-sqlite"
	fullReportTempDirMarker            = ".decade-full-report-temp"
	fullReportStoreOwnerMarkerSuffix   = ".decade-owner"
	fullReportStoreOwnerMarkerPrefix   = "decade full report store v1\n"
	fullReportStoreLockSuffix          = ".lock"
)

var fullReportMaintenanceRawTables = []string{
	"full_report_entries",
	"full_report_buckets_raw",
	"full_report_events",
	"full_report_sessions_raw",
	"full_report_edits",
}

var errFullReportCapacity = errors.New("full report resource safety limit reached")
var errFullReportCheckpointBusy = errors.New("full report WAL checkpoint is still busy")
var fullReportCheckpointBusyTimeoutForStore = fullReportCheckpointBusyTimeout
var fullReportMaintenanceBatchHook func(operation, table string, rows int64)

type fullReportCleanupCheckpointError struct {
	operation string
	err       error
}

func (e *fullReportCleanupCheckpointError) Error() string {
	if e == nil || e.err == nil {
		return ""
	}
	operation := strings.TrimSpace(e.operation)
	if operation == "" {
		operation = "cleanup"
	}
	return fmt.Sprintf("full report %s committed, but WAL checkpoint cleanup needs retry: %v", operation, e.err)
}

func (e *fullReportCleanupCheckpointError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

const (
	fullReportEntriesFinalizeIndexV2 = "idx_full_report_entries_finalize_dedup_v2"
	fullReportEventsSessionIndexV2   = "idx_full_report_events_session_v2"
)

type fullReportStore struct {
	db                      *sql.DB
	path                    string
	tempDir                 string
	tempDirManaged          bool
	lifecycleLock           *flock.Flock
	mu                      sync.Mutex
	stageBatchRows          int
	batchRows               int
	batchBytes              int
	maintenanceRows         int
	walMaxBytes             int64
	storeMax                int64
	diskReserve             int64
	skipOpenRecovery        bool
	passiveCheckpointCalls  int
	truncateCheckpointCalls int
	sourceModes             map[string]fullReportSourceMode
	sourceModePersistErrors map[string]string
	scanSources             map[string]struct{}
	scanMarkedSources       map[string]struct{}
}

type fullReportCapacitySnapshot struct {
	storeBytes int64
	storeFree  int64
	tempFree   int64
}

type fullReportSourceMode struct {
	editLines         bool
	autonomySupported bool
}

func fullReportSourceModeForSource(source string) fullReportSourceMode {
	switch strings.TrimSpace(source) {
	case "claude-code", coworkSource, "codex", zedSourceName:
		return fullReportSourceMode{editLines: true, autonomySupported: true}
	default:
		return fullReportSourceMode{}
	}
}

func mergeFullReportSourceMode(current, incoming fullReportSourceMode) fullReportSourceMode {
	current.editLines = current.editLines || incoming.editLines
	current.autonomySupported = current.autonomySupported || incoming.autonomySupported
	return current
}

type fullReportFileSink interface {
	AddEntry(TokenEntry) error
	AddBucket(BucketPayload) error
	AddEvent(SessionEvent) error
	AddSession(SessionPayload) error
	AddEditLine(EditLineEntry) error
	BackfillUnknownModel(string) error
}

type fullReportEntryRow struct {
	entry TokenEntry
}

type fullReportBucketRow struct {
	bucket BucketPayload
}

type fullReportEventRow struct {
	event SessionEvent
}

const (
	fullReportEventFlagSynthetic = 1 << iota
	fullReportEventFlagHandoffEligible
	fullReportEventFlagAutonomousActivity
)

const (
	fullReportEventKindEmpty = iota
	fullReportEventKindMessage
	fullReportEventKindCommand
	fullReportEventKindFileWrite
	fullReportEventKindFileRead
	fullReportEventKindBrowser
	fullReportEventKindExecution
	fullReportEventKindToolCall
	fullReportEventKindState
	fullReportEventKindCustom = 255
)

func fullReportEventFlags(event SessionEvent) int {
	flags := 0
	if event.Synthetic {
		flags |= fullReportEventFlagSynthetic
	}
	if event.HandoffEligible {
		flags |= fullReportEventFlagHandoffEligible
	}
	if event.AutonomousActivity {
		flags |= fullReportEventFlagAutonomousActivity
	}
	return flags
}

func fullReportEventRoleRank(role string) int {
	if strings.EqualFold(strings.TrimSpace(role), "user") {
		return 0
	}
	return 1
}

func fullReportEventKindCode(kind string) (int, string) {
	kind = strings.TrimSpace(kind)
	switch kind {
	case "":
		return fullReportEventKindEmpty, ""
	case "message":
		return fullReportEventKindMessage, ""
	case "command":
		return fullReportEventKindCommand, ""
	case "file_write":
		return fullReportEventKindFileWrite, ""
	case "file_read":
		return fullReportEventKindFileRead, ""
	case "browser":
		return fullReportEventKindBrowser, ""
	case "execution":
		return fullReportEventKindExecution, ""
	case "tool_call":
		return fullReportEventKindToolCall, ""
	case "state":
		return fullReportEventKindState, ""
	default:
		return fullReportEventKindCustom, kind
	}
}

func fullReportEventSkillsJSON(skills []string) (string, error) {
	skills = normalizeSkills(skills)
	if len(skills) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(skills)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

type fullReportSessionRow struct {
	session SessionPayload
}

type fullReportEditRow struct {
	edit EditLineEntry
}

type fullReportBufferedSink struct {
	store       *fullReportStore
	ctx         context.Context
	fileID      int64
	source      string
	path        string
	sourceMode  fullReportSourceMode
	sourceModes map[string]fullReportSourceMode
	entries     []fullReportEntryRow
	buckets     []fullReportBucketRow
	events      []fullReportEventRow
	sessions    []fullReportSessionRow
	edits       []fullReportEditRow
	rowCount    int
	stagedBytes int
	totalRows   int64
	backfill    string
	closed      bool
	firstEvent  int64
	lastEvent   int64
}

func fullReportParserSemanticVersion() string {
	return fullReportParserVersionPrefix + strconv.Itoa(scanCacheVersion) + "|full-sync-v" + strconv.Itoa(fullReportSemanticRevision)
}

func fullReportParserSemanticVersionForKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return fullReportParserSemanticVersion()
	}
	return fullReportParserSemanticVersion() + "|" + key
}

// Full-sync revisions evolve persisted fields lazily. Parser-incompatible
// changes must still bump the scan-cache version or the per-file semantic key.
func fullReportParserSemanticVersionCompatible(stored, requested string) bool {
	if stored == requested {
		return true
	}
	storedBase, storedRevision, storedOK := splitFullReportParserSemanticVersion(stored)
	requestedBase, requestedRevision, requestedOK := splitFullReportParserSemanticVersion(requested)
	return storedOK &&
		requestedOK &&
		storedBase == requestedBase &&
		storedRevision <= requestedRevision
}

func splitFullReportParserSemanticVersion(value string) (string, int, bool) {
	const marker = "|full-sync-v"
	value = strings.TrimSpace(value)
	if value == "" {
		return "", 0, false
	}
	markerIndex := strings.Index(value, marker)
	if markerIndex < 0 {
		return value, 0, true
	}
	revisionStart := markerIndex + len(marker)
	revisionEnd := revisionStart
	for revisionEnd < len(value) && value[revisionEnd] >= '0' && value[revisionEnd] <= '9' {
		revisionEnd++
	}
	if revisionEnd == revisionStart || (revisionEnd < len(value) && value[revisionEnd] != '|') {
		return "", 0, false
	}
	revision, err := strconv.Atoi(value[revisionStart:revisionEnd])
	if err != nil {
		return "", 0, false
	}
	return value[:markerIndex] + value[revisionEnd:], revision, true
}

func normalizeFullReportFilePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" || strings.HasPrefix(path, "@") {
		return path, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func fullReportIntEnv(name string, fallback, minValue, maxValue int64) int64 {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < minValue {
		return fallback
	}
	if maxValue > 0 && value > maxValue {
		return maxValue
	}
	return value
}

func fullReportStoreLockPath(path string) string {
	return path + fullReportStoreLockSuffix
}

func (s *fullReportStore) secureFiles() error {
	for _, path := range []string{s.path, s.path + "-wal", s.path + "-shm", fullReportStoreOwnerMarkerPath(s.path), fullReportStoreLockPath(s.path)} {
		if err := os.Chmod(path, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("secure full report store %s: %w", path, err)
		}
	}
	if s.tempDir != "" && s.tempDirManaged {
		if err := os.Chmod(s.tempDir, 0o700); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("secure full report store %s: %w", s.tempDir, err)
		}
	}
	return nil
}

func fullReportStoreOwnerMarkerPath(path string) string {
	return path + fullReportStoreOwnerMarkerSuffix
}

func (s *fullReportStore) markSource(source string, editLines, autonomySupported bool) {
	if s == nil || strings.TrimSpace(source) == "" {
		return
	}
	source = strings.TrimSpace(source)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.markSourceLocked(source, fullReportSourceMode{editLines: editLines, autonomySupported: autonomySupported})
}

func (s *fullReportStore) markSourceLocked(source string, incoming fullReportSourceMode) {
	if s == nil || strings.TrimSpace(source) == "" {
		return
	}
	source = strings.TrimSpace(source)
	if s.sourceModes == nil {
		s.sourceModes = make(map[string]fullReportSourceMode)
	}
	mode := s.sourceModes[source]
	mode.editLines = mode.editLines || incoming.editLines
	mode.autonomySupported = mode.autonomySupported || incoming.autonomySupported
	s.sourceModes[source] = mode
	if s.scanMarkedSources == nil {
		s.scanMarkedSources = make(map[string]struct{})
	}
	s.scanMarkedSources[source] = struct{}{}
	if s.db != nil {
		_, err := s.db.Exec(`INSERT INTO full_report_source_modes(source, edit_lines, autonomy_supported)
					VALUES (?, ?, ?)
					ON CONFLICT(source) DO UPDATE SET
						edit_lines=max(edit_lines, excluded.edit_lines),
						autonomy_supported=max(autonomy_supported, excluded.autonomy_supported)`,
			source, boolInt(mode.editLines), boolInt(mode.autonomySupported))
		if err != nil {
			if s.sourceModePersistErrors == nil {
				s.sourceModePersistErrors = make(map[string]string)
			}
			s.sourceModePersistErrors[source] = err.Error()
			logf("  full-report   source mode persist deferred for %s: %v", source, err)
		} else if s.sourceModePersistErrors != nil {
			delete(s.sourceModePersistErrors, source)
		}
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (s *fullReportStore) fileCurrent(source, path string, info os.FileInfo) (bool, error) {
	return s.fileCurrentWithSemanticVersion(source, path, info, fullReportParserSemanticVersion())
}

func (s *fullReportStore) beginSourceScanLocked(source string) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return nil
	}
	if s.scanSources == nil {
		s.scanSources = make(map[string]struct{})
	}
	if _, ok := s.scanSources[source]; ok {
		return nil
	}
	if _, err := s.db.Exec(`UPDATE full_report_files SET seen=0 WHERE source=?`, source); err != nil {
		return err
	}
	s.scanSources[source] = struct{}{}
	return nil
}

func (s *fullReportStore) fileCurrentWithSemanticVersion(source, path string, info os.FileInfo, semanticVersion string) (bool, error) {
	normalizedPath, err := normalizeFullReportFilePath(path)
	if err != nil {
		return false, err
	}
	path = normalizedPath
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.beginSourceScanLocked(source); err != nil {
		return false, err
	}
	s.markSourceLocked(source, fullReportSourceModeForSource(source))
	if semanticVersion == "" {
		semanticVersion = fullReportParserSemanticVersion()
	}
	var fileID, size, mtime, rowCount int64
	var status, parserVersion string
	err = s.db.QueryRow(`SELECT id, size, mtime_ns, status, parser_semantic_version, row_count FROM full_report_files WHERE source=? AND path=?`, source, path).
		Scan(&fileID, &size, &mtime, &status, &parserVersion, &rowCount)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if status != "complete" ||
		size != info.Size() ||
		mtime != info.ModTime().UnixNano() ||
		!fullReportParserSemanticVersionCompatible(parserVersion, semanticVersion) {
		return false, nil
	}
	storedRows, err := s.countRawRowsLocked(fileID)
	if err != nil {
		return false, err
	}
	if storedRows != rowCount {
		return false, nil
	}
	_, err = s.db.Exec(`UPDATE full_report_files SET seen=1, updated_at_ns=? WHERE source=? AND path=?`,
		time.Now().UTC().UnixNano(), source, path)
	return err == nil, err
}

func (s *fullReportStore) countRawRowsLocked(fileID int64) (int64, error) {
	var total int64
	for _, table := range []string{"full_report_entries", "full_report_buckets_raw", "full_report_events", "full_report_sessions_raw", "full_report_edits"} {
		var count int64
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE file_id=?`, fileID).Scan(&count); err != nil {
			return 0, err
		}
		total += count
	}
	return total, nil
}

func deleteFullReportRawRowsByFileIDTx(tx *sql.Tx, fileID int64) error {
	for _, table := range []string{"full_report_entries", "full_report_buckets_raw", "full_report_events", "full_report_sessions_raw", "full_report_edits"} {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE file_id=?`, fileID); err != nil {
			return err
		}
	}
	return nil
}

func fullReportFileIDTx(tx *sql.Tx, source, path string) (int64, error) {
	var fileID int64
	err := tx.QueryRow(`SELECT id FROM full_report_files WHERE source=? AND path=?`, source, path).Scan(&fileID)
	return fileID, err
}

func (s *fullReportStore) beginFile(source, path string, info os.FileInfo) (*fullReportBufferedSink, error) {
	return s.beginFileWithContext(context.Background(), source, path, info)
}

func (s *fullReportStore) beginFileWithContext(ctx context.Context, source, path string, info os.FileInfo) (*fullReportBufferedSink, error) {
	return s.beginFileWithSemanticVersionWithContext(ctx, source, path, info, fullReportParserSemanticVersion())
}

func (s *fullReportStore) beginFileWithSemanticVersionWithContext(ctx context.Context, source, path string, info os.FileInfo, semanticVersion string) (*fullReportBufferedSink, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	normalizedPath, err := normalizeFullReportFilePath(path)
	if err != nil {
		return nil, err
	}
	path = normalizedPath
	if semanticVersion == "" {
		semanticVersion = fullReportParserSemanticVersion()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCapacityLocked(); err != nil {
		return nil, err
	}
	if err := s.beginSourceScanLocked(source); err != nil {
		return nil, err
	}
	s.markSourceLocked(source, fullReportSourceModeForSource(source))
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO full_report_files(
			source, path, size, mtime_ns, parser_semantic_version, row_count, status, seen, parser_state,
			first_event_ns, last_event_ns, updated_at_ns
		) VALUES (?, ?, ?, ?, ?, 0, 'pending', 1, NULL, 0, 0, ?)
		ON CONFLICT(source, path) DO UPDATE SET
			size=excluded.size,
			mtime_ns=excluded.mtime_ns,
			parser_semantic_version=excluded.parser_semantic_version,
			row_count=0,
			status='pending',
			seen=1,
			parser_state=NULL,
			first_event_ns=0,
			last_event_ns=0,
			updated_at_ns=excluded.updated_at_ns`,
		source, path, info.Size(), info.ModTime().UnixNano(), semanticVersion, time.Now().UTC().UnixNano()); err != nil {
		return nil, err
	}
	fileID, err := fullReportFileIDTx(tx, source, path)
	if err != nil {
		return nil, err
	}
	if err := deleteFullReportRawRowsByFileIDTx(tx, fileID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if err := s.checkpointAfterCommitLocked(); err != nil {
		return nil, err
	}
	return &fullReportBufferedSink{
		store:      s,
		ctx:        ctx,
		fileID:     fileID,
		source:     source,
		path:       path,
		sourceMode: fullReportSourceModeForSource(source),
	}, nil
}

func (s *fullReportStore) beginSyntheticResult(ownerSource, path string) (*fullReportBufferedSink, error) {
	return s.beginSyntheticResultWithContext(context.Background(), ownerSource, path)
}

func (s *fullReportStore) beginSyntheticResultWithContext(ctx context.Context, ownerSource, path string) (*fullReportBufferedSink, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureCapacityLocked(); err != nil {
		return nil, err
	}
	if err := s.beginSourceScanLocked(ownerSource); err != nil {
		return nil, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UTC().UnixNano()
	if _, err := tx.Exec(`INSERT INTO full_report_files(
			source, path, size, mtime_ns, parser_semantic_version, row_count, status, seen, parser_state,
			first_event_ns, last_event_ns, updated_at_ns
		) VALUES (?, ?, 0, 0, ?, 0, 'pending', 1, NULL, 0, 0, ?)
		ON CONFLICT(source, path) DO UPDATE SET
			size=0,
			mtime_ns=0,
			parser_semantic_version=excluded.parser_semantic_version,
			row_count=0,
			status='pending',
			seen=1,
			parser_state=NULL,
			first_event_ns=0,
			last_event_ns=0,
			updated_at_ns=excluded.updated_at_ns`,
		ownerSource, path, fullReportParserSemanticVersion(), now); err != nil {
		return nil, err
	}
	fileID, err := fullReportFileIDTx(tx, ownerSource, path)
	if err != nil {
		return nil, err
	}
	if err := deleteFullReportRawRowsByFileIDTx(tx, fileID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if err := s.checkpointAfterCommitLocked(); err != nil {
		return nil, err
	}
	return &fullReportBufferedSink{store: s, ctx: ctx, fileID: fileID, source: ownerSource, path: path}, nil
}

func (s *fullReportBufferedSink) AddEntry(entry TokenEntry) error {
	if s.closed {
		return errors.New("full report file sink is closed")
	}
	if err := checkContext(s.ctx); err != nil {
		return err
	}
	s.observeSourceMode(entry.Source, fullReportSourceMode{})
	s.entries = append(s.entries, fullReportEntryRow{entry: entry})
	s.rowCount++
	s.stagedBytes += estimateFullReportTokenEntryBytes(entry)
	s.totalRows++
	return s.flushIfNeeded()
}

func (s *fullReportBufferedSink) AddBucket(bucket BucketPayload) error {
	if s.closed {
		return errors.New("full report file sink is closed")
	}
	if err := checkContext(s.ctx); err != nil {
		return err
	}
	s.observeSourceMode(bucket.Source, fullReportSourceMode{})
	s.buckets = append(s.buckets, fullReportBucketRow{bucket: bucket})
	s.rowCount++
	s.stagedBytes += estimateFullReportBucketBytes(bucket)
	s.totalRows++
	return s.flushIfNeeded()
}

func (s *fullReportBufferedSink) AddEvent(event SessionEvent) error {
	if s.closed {
		return errors.New("full report file sink is closed")
	}
	if err := checkContext(s.ctx); err != nil {
		return err
	}
	s.observeSourceMode(event.Source, fullReportSourceMode{})
	s.events = append(s.events, fullReportEventRow{event: event})
	s.rowCount++
	s.stagedBytes += estimateFullReportSessionEventBytes(event)
	s.totalRows++
	ns := event.Timestamp.UnixNano()
	if s.firstEvent == 0 || ns < s.firstEvent {
		s.firstEvent = ns
	}
	if ns > s.lastEvent {
		s.lastEvent = ns
	}
	return s.flushIfNeeded()
}

func (s *fullReportBufferedSink) AddSession(session SessionPayload) error {
	if s.closed {
		return errors.New("full report file sink is closed")
	}
	if err := checkContext(s.ctx); err != nil {
		return err
	}
	s.observeSourceMode(session.Source, fullReportSourceMode{})
	s.sessions = append(s.sessions, fullReportSessionRow{session: session})
	s.rowCount++
	s.stagedBytes += estimateFullReportSessionBytes(session)
	s.totalRows++
	return s.flushIfNeeded()
}

func (s *fullReportBufferedSink) AddEditLine(edit EditLineEntry) error {
	if s.closed {
		return errors.New("full report file sink is closed")
	}
	if err := checkContext(s.ctx); err != nil {
		return err
	}
	s.observeSourceMode(edit.Source, fullReportSourceMode{editLines: true})
	s.edits = append(s.edits, fullReportEditRow{edit: edit})
	s.rowCount++
	s.stagedBytes += estimateFullReportEditBytes(edit)
	s.totalRows++
	return s.flushIfNeeded()
}

func (s *fullReportBufferedSink) observeSourceMode(source string, rowMode fullReportSourceMode) {
	if s == nil {
		return
	}
	source = strings.TrimSpace(source)
	if source == "" {
		source = s.source
	}
	if source == "" {
		return
	}
	mode := mergeFullReportSourceMode(fullReportSourceModeForSource(source), s.sourceMode)
	mode = mergeFullReportSourceMode(mode, rowMode)
	if s.sourceModes == nil {
		s.sourceModes = make(map[string]fullReportSourceMode)
	}
	s.sourceModes[source] = mergeFullReportSourceMode(s.sourceModes[source], mode)
}

func (s *fullReportBufferedSink) persistObservedSourceModes() {
	if s == nil || s.store == nil || len(s.sourceModes) == 0 {
		return
	}
	for source, mode := range s.sourceModes {
		s.store.markSource(source, mode.editLines, mode.autonomySupported)
	}
}

func (s *fullReportBufferedSink) BackfillUnknownModel(model string) error {
	if err := checkContext(s.ctx); err != nil {
		return err
	}
	model = strings.TrimSpace(model)
	if model != "" && !isUnknownModel(model) {
		s.backfill = model
	}
	return nil
}

func (s *fullReportBufferedSink) flushIfNeeded() error {
	if s.rowCount < s.store.stageBatchRows && s.stagedBytes < s.store.batchBytes {
		return nil
	}
	return s.flush()
}

func fullReportOptionalJSON(value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if string(raw) == "null" || string(raw) == "[]" || string(raw) == "{}" {
		return nil, nil
	}
	return string(raw), nil
}

func fullReportEntryStoredJSON(entry TokenEntry) (any, any, any, error) {
	skills, err := fullReportOptionalJSON(normalizeSkills(entry.Skills))
	if err != nil {
		return nil, nil, nil, err
	}
	skillCounts, err := fullReportOptionalJSON(mergeSkillCounts(nil, entry.SkillCounts))
	if err != nil {
		return nil, nil, nil, err
	}
	mcpCounts, err := fullReportOptionalJSON(normalizeMCPCounts(entry.MCPCounts))
	if err != nil {
		return nil, nil, nil, err
	}
	return skills, skillCounts, mcpCounts, nil
}

func (s *fullReportBufferedSink) flush() error {
	if s.rowCount == 0 {
		return nil
	}
	if err := checkContext(s.ctx); err != nil {
		return err
	}
	estimatedGrowth, err := s.estimatedFlushGrowth()
	if err != nil {
		return err
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if err := s.store.preflightCapacityLocked("stage raw full report rows", estimatedGrowth); err != nil {
		return err
	}
	tx, err := s.store.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	statements := newFullReportFlushStatements(tx)
	defer statements.close()
	entryStatement, err := statements.entriesStatement(len(s.entries) > 0)
	if err != nil {
		return err
	}
	for _, row := range s.entries {
		source := strings.TrimSpace(row.entry.Source)
		if source == "" {
			source = s.source
		}
		skillsJSON, skillCountsJSON, mcpCountsJSON, err := fullReportEntryStoredJSON(row.entry)
		if err != nil {
			return err
		}
		inherited := 0
		if row.entry.CodexInheritedReplay {
			inherited = 1
		}
		if _, err := entryStatement.Exec(
			s.fileID, source, row.entry.Model, row.entry.Project, row.entry.Timestamp.UnixNano(),
			row.entry.InputTokens, row.entry.OutputTokens, row.entry.CachedInputTokens,
			row.entry.CacheCreationInputTokens, row.entry.ReasoningOutputTokens,
			row.entry.DedupKey,
			row.entry.CodexRolloutKey, row.entry.CodexParentRolloutKey,
			row.entry.CodexReplayFingerprint, inherited, skillsJSON, skillCountsJSON, mcpCountsJSON); err != nil {
			return err
		}
	}
	bucketStatement, err := statements.bucketsStatement(len(s.buckets) > 0)
	if err != nil {
		return err
	}
	for _, row := range s.buckets {
		source := strings.TrimSpace(row.bucket.Source)
		if source == "" {
			source = s.source
		}
		payload, err := json.Marshal(row.bucket)
		if err != nil {
			return err
		}
		if _, err := bucketStatement.Exec(s.fileID, source, payload); err != nil {
			return err
		}
	}
	eventStatement, err := statements.eventsStatement(len(s.events) > 0)
	if err != nil {
		return err
	}
	for _, row := range s.events {
		source := strings.TrimSpace(row.event.Source)
		if source == "" {
			source = s.source
		}
		skillsJSON, err := fullReportEventSkillsJSON(row.event.Skills)
		if err != nil {
			return err
		}
		kindCode, kindText := fullReportEventKindCode(row.event.Kind)
		if _, err := eventStatement.Exec(
			s.fileID,
			source,
			row.event.EventID,
			row.event.SessionID,
			row.event.Timestamp.UnixNano(),
			row.event.Role,
			fullReportEventRoleRank(row.event.Role),
			row.event.Project,
			skillsJSON,
			kindCode,
			kindText,
			fullReportEventFlags(row.event),
		); err != nil {
			return err
		}
	}
	sessionStatement, err := statements.sessionsStatement(len(s.sessions) > 0)
	if err != nil {
		return err
	}
	for _, row := range s.sessions {
		source := strings.TrimSpace(row.session.Source)
		if source == "" {
			source = s.source
		}
		payload, err := json.Marshal(row.session)
		if err != nil {
			return err
		}
		if _, err := sessionStatement.Exec(s.fileID, source, row.session.SessionHash, payload); err != nil {
			return err
		}
	}
	editStatement, err := statements.editsStatement(len(s.edits) > 0)
	if err != nil {
		return err
	}
	for _, row := range s.edits {
		source := strings.TrimSpace(row.edit.Source)
		if source == "" {
			source = s.source
		}
		payload, err := json.Marshal(row.edit)
		if err != nil {
			return err
		}
		if _, err := editStatement.Exec(
			s.fileID, source, row.edit.ToolUseID, row.edit.Timestamp.UnixNano(), payload); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// Release the transaction's prepared statements before checkpointing so
	// SQLite does not retain a read mark that pins the WAL.
	statements.close()
	s.entries = s.entries[:0]
	s.buckets = s.buckets[:0]
	s.events = s.events[:0]
	s.sessions = s.sessions[:0]
	s.edits = s.edits[:0]
	s.rowCount = 0
	s.stagedBytes = 0
	return s.store.checkpointAfterCommitLocked()
}

func (s *fullReportBufferedSink) estimatedFlushGrowth() (int64, error) {
	if s == nil {
		return 0, nil
	}
	var total int64
	basePathOverhead := len(s.source) + len(s.path) + 128
	for _, row := range s.entries {
		skillsJSON, skillCountsJSON, mcpCountsJSON, err := fullReportEntryStoredJSON(row.entry)
		if err != nil {
			return 0, err
		}
		total += int64(len(fmt.Sprint(skillsJSON)) + len(fmt.Sprint(skillCountsJSON)) + len(fmt.Sprint(mcpCountsJSON)) +
			len(strings.TrimSpace(row.entry.Source)) + len(row.entry.DedupKey) +
			len(row.entry.Model) + len(row.entry.CodexRolloutKey) + len(row.entry.CodexParentRolloutKey) +
			len(row.entry.CodexReplayFingerprint) + basePathOverhead + 192)
	}
	for _, row := range s.buckets {
		payload, err := json.Marshal(row.bucket)
		if err != nil {
			return 0, err
		}
		total += int64(len(payload) + len(strings.TrimSpace(row.bucket.Source)) + basePathOverhead + 160)
	}
	for _, row := range s.events {
		skillsJSON, err := fullReportEventSkillsJSON(row.event.Skills)
		if err != nil {
			return 0, err
		}
		total += int64(len(strings.TrimSpace(row.event.Source)) + len(row.event.EventID) + len(row.event.SessionID) +
			len(row.event.Role) + len(row.event.Project) + len(skillsJSON) + len(row.event.Kind) +
			basePathOverhead + 160)
	}
	for _, row := range s.sessions {
		payload, err := json.Marshal(row.session)
		if err != nil {
			return 0, err
		}
		total += int64(len(payload) + len(strings.TrimSpace(row.session.Source)) + len(row.session.SessionHash) +
			basePathOverhead + 160)
	}
	for _, row := range s.edits {
		payload, err := json.Marshal(row.edit)
		if err != nil {
			return 0, err
		}
		total += int64(len(payload) + len(strings.TrimSpace(row.edit.Source)) + len(row.edit.ToolUseID) +
			basePathOverhead + 160)
	}
	minimum := int64(s.rowCount) * 256
	if total < minimum {
		total = minimum
	}
	return total, nil
}

func estimateFullReportTokenEntryBytes(entry TokenEntry) int {
	size := 256
	size += len(entry.Source) + len(entry.Model) + len(entry.Project) + len(entry.DedupKey)
	size += len(entry.CodexReplayFingerprint) + len(entry.CodexRolloutKey) + len(entry.CodexParentRolloutKey)
	size += estimateStringSliceBytes(entry.Skills)
	size += estimateStringIntMapBytes(entry.SkillCounts)
	size += estimateStringIntMapBytes(entry.MCPCounts)
	return size
}

func estimateFullReportBucketBytes(bucket BucketPayload) int {
	size := 256
	size += len(bucket.Source) + len(bucket.Model) + len(bucket.Project) + len(bucket.BucketStart) + len(bucket.Hostname)
	size += estimateStringSliceBytes(bucket.Skills)
	size += estimateStringIntMapBytes(bucket.SkillCounts)
	return size
}

func estimateFullReportSessionEventBytes(event SessionEvent) int {
	size := 192
	size += len(event.SessionID) + len(event.Source) + len(event.Project) + len(event.Role) + len(event.EventID) + len(event.Kind)
	size += estimateStringSliceBytes(event.Skills)
	return size
}

func estimateFullReportSessionBytes(session SessionPayload) int {
	size := 192
	size += len(session.Source) + len(session.Project) + len(session.SessionHash) + len(session.Hostname)
	size += len(session.FirstMessageAt) + len(session.LastMessageAt)
	size += estimateStringSliceBytes(session.Skills)
	size += len(session.UserPromptHours) * 4
	return size
}

func estimateFullReportEditBytes(edit EditLineEntry) int {
	return 128 + len(edit.Source) + len(edit.Model) + len(edit.Project) + len(edit.ToolUseID)
}

func estimateStringSliceBytes(values []string) int {
	size := 0
	for _, value := range values {
		size += len(value) + 8
	}
	return size
}

func estimateStringIntMapBytes(values map[string]int) int {
	size := 0
	for key := range values {
		size += len(key) + 16
	}
	return size
}

type fullReportFlushStatements struct {
	tx       *sql.Tx
	entries  *sql.Stmt
	buckets  *sql.Stmt
	events   *sql.Stmt
	sessions *sql.Stmt
	edits    *sql.Stmt
}

func newFullReportFlushStatements(tx *sql.Tx) *fullReportFlushStatements {
	return &fullReportFlushStatements{tx: tx}
}

func (s *fullReportFlushStatements) entriesStatement(needed bool) (*sql.Stmt, error) {
	if !needed || s.entries != nil {
		return s.entries, nil
	}
	stmt, err := s.tx.Prepare(`INSERT INTO full_report_entries(
		file_id, source, model, project, timestamp_ns,
		input_tokens, output_tokens, cached_input_tokens, cache_creation_input_tokens, reasoning_output_tokens,
		dedup_key, rollout_key, parent_rollout_key, replay_fingerprint, inherited_replay,
		skills_json, skill_counts_json, mcp_counts_json
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	s.entries = stmt
	return s.entries, nil
}

func (s *fullReportFlushStatements) bucketsStatement(needed bool) (*sql.Stmt, error) {
	if !needed || s.buckets != nil {
		return s.buckets, nil
	}
	stmt, err := s.tx.Prepare(`INSERT INTO full_report_buckets_raw(
		file_id, source, payload
	) VALUES (?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	s.buckets = stmt
	return s.buckets, nil
}

func (s *fullReportFlushStatements) eventsStatement(needed bool) (*sql.Stmt, error) {
	if !needed || s.events != nil {
		return s.events, nil
	}
	stmt, err := s.tx.Prepare(`INSERT INTO full_report_events(
		file_id, source, event_id, session_id, timestamp_ns,
		role, role_rank, project, skills_json, kind_code, kind_text, flags
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	s.events = stmt
	return s.events, nil
}

func (s *fullReportFlushStatements) sessionsStatement(needed bool) (*sql.Stmt, error) {
	if !needed || s.sessions != nil {
		return s.sessions, nil
	}
	stmt, err := s.tx.Prepare(`INSERT INTO full_report_sessions_raw(
		file_id, source, session_hash, payload
	) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	s.sessions = stmt
	return s.sessions, nil
}

func (s *fullReportFlushStatements) editsStatement(needed bool) (*sql.Stmt, error) {
	if !needed || s.edits != nil {
		return s.edits, nil
	}
	stmt, err := s.tx.Prepare(`INSERT INTO full_report_edits(
		file_id, source, tool_use_id, timestamp_ns, payload
	) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	s.edits = stmt
	return s.edits, nil
}

func (s *fullReportFlushStatements) close() {
	if s == nil {
		return
	}
	for _, stmt := range []*sql.Stmt{s.entries, s.buckets, s.events, s.sessions, s.edits} {
		if stmt != nil {
			_ = stmt.Close()
		}
	}
	s.entries = nil
	s.buckets = nil
	s.events = nil
	s.sessions = nil
	s.edits = nil
}

func (s *fullReportBufferedSink) finish(parserState json.RawMessage) error {
	if s.closed {
		return errors.New("full report file sink is closed")
	}
	if err := checkContext(s.ctx); err != nil {
		return err
	}
	if err := s.flush(); err != nil {
		return err
	}
	if err := checkContext(s.ctx); err != nil {
		return err
	}
	s.store.mu.Lock()
	tx, err := s.store.db.Begin()
	if err != nil {
		s.store.mu.Unlock()
		return err
	}
	defer tx.Rollback()
	if s.backfill != "" {
		if _, err := tx.Exec(`UPDATE full_report_entries
			SET model=?
			WHERE file_id=? AND (model='' OR lower(model)='unknown')`,
			s.backfill, s.fileID); err != nil {
			s.store.mu.Unlock()
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE full_report_files
		SET status='complete', parser_state=?, row_count=?, first_event_ns=?, last_event_ns=?, seen=1, updated_at_ns=?
		WHERE id=?`,
		[]byte(parserState), s.totalRows, s.firstEvent, s.lastEvent, time.Now().UTC().UnixNano(), s.fileID); err != nil {
		s.store.mu.Unlock()
		return err
	}
	if err := tx.Commit(); err != nil {
		s.store.mu.Unlock()
		return err
	}
	s.closed = true
	if err := s.store.checkpointAfterCommitLocked(); err != nil {
		s.store.mu.Unlock()
		return err
	}
	s.store.mu.Unlock()
	s.persistObservedSourceModes()
	return nil
}

func (s *fullReportBufferedSink) abort() error {
	if s == nil || s.closed {
		return nil
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	tx, err := s.store.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM full_report_files WHERE id=?`, s.fileID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.closed = true
	s.entries = nil
	s.buckets = nil
	s.events = nil
	s.sessions = nil
	s.edits = nil
	s.rowCount = 0
	s.totalRows = 0
	s.stagedBytes = 0
	if err := s.store.checkpointTruncateForCleanupLocked("abort"); err != nil {
		return &fullReportCleanupCheckpointError{operation: "abort", err: err}
	}
	return nil
}

func wrapFullReportAbortError(primary error, abortErr error) error {
	if abortErr == nil {
		return primary
	}
	if primary == nil {
		return abortErr
	}
	var checkpointErr *fullReportCleanupCheckpointError
	if errors.As(abortErr, &checkpointErr) {
		return fmt.Errorf("%w; partial staged rows were deleted, but WAL cleanup needs retry: %v", primary, checkpointErr)
	}
	return fmt.Errorf("%w; additionally failed to delete partial staged rows: %v", primary, abortErr)
}

func (s *fullReportStore) finishSource(source string) error {
	return s.finishSourceContext(context.Background(), source)
}

func (s *fullReportStore) finishSourceContext(ctx context.Context, source string) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	source = strings.TrimSpace(source)
	if source == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.beginSourceScanLocked(source); err != nil {
		return err
	}
	return s.pruneFilesBatchedLockedContext(ctx, "finish source "+source, `files.source=? AND files.seen=0`, source)
}

func (s *fullReportStore) fullReportMaintenanceBatchRowsLocked() int {
	if s == nil || s.maintenanceRows <= 0 {
		return defaultFullReportMaintenanceRows
	}
	return s.maintenanceRows
}

func (s *fullReportStore) pruneFilesBatchedLockedContext(ctx context.Context, operation, selectorSQL string, args ...any) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	selectorSQL = strings.TrimSpace(selectorSQL)
	if selectorSQL == "" {
		return errors.New("full report maintenance selector is empty")
	}
	for _, table := range fullReportMaintenanceRawTables {
		for {
			rows, err := s.deleteFullReportMaintenanceRawBatchLockedContext(ctx, table, selectorSQL, args...)
			if err != nil {
				return err
			}
			if rows == 0 {
				break
			}
			if err := s.afterFullReportMaintenanceBatchLockedContext(ctx, operation, table, rows); err != nil {
				return err
			}
		}
	}
	for {
		rows, err := s.deleteFullReportMaintenanceFileBatchLockedContext(ctx, selectorSQL, args...)
		if err != nil {
			return err
		}
		if rows == 0 {
			break
		}
		if err := s.afterFullReportMaintenanceBatchLockedContext(ctx, operation, "full_report_files", rows); err != nil {
			return err
		}
	}
	return checkContext(ctx)
}

func (s *fullReportStore) deleteFullReportMaintenanceRawBatchLockedContext(ctx context.Context, table, selectorSQL string, args ...any) (int64, error) {
	if err := checkContext(ctx); err != nil {
		return 0, err
	}
	query := fmt.Sprintf(`DELETE FROM %s
		WHERE id IN (
			SELECT raw.id
			FROM %s AS raw
			JOIN full_report_files AS files ON files.id=raw.file_id
			WHERE %s
			ORDER BY raw.file_id, raw.id
			LIMIT ?
		)`, table, table, selectorSQL)
	return s.execFullReportMaintenanceBatchLockedContext(ctx, query, append(args, s.fullReportMaintenanceBatchRowsLocked())...)
}

func (s *fullReportStore) deleteFullReportMaintenanceFileBatchLockedContext(ctx context.Context, selectorSQL string, args ...any) (int64, error) {
	if err := checkContext(ctx); err != nil {
		return 0, err
	}
	childEmptyChecks := make([]string, 0, len(fullReportMaintenanceRawTables))
	for _, table := range fullReportMaintenanceRawTables {
		childEmptyChecks = append(childEmptyChecks, fmt.Sprintf(`NOT EXISTS (
			SELECT 1 FROM %s AS raw WHERE raw.file_id=files.id
		)`, table))
	}
	query := fmt.Sprintf(`DELETE FROM full_report_files
		WHERE id IN (
			SELECT files.id
			FROM full_report_files AS files
			WHERE %s
				AND %s
			ORDER BY files.id
			LIMIT ?
		)`, selectorSQL, strings.Join(childEmptyChecks, "\n\t\t\t\tAND "))
	return s.execFullReportMaintenanceBatchLockedContext(ctx, query, append(args, s.fullReportMaintenanceBatchRowsLocked())...)
}

func (s *fullReportStore) execFullReportMaintenanceBatchLockedContext(ctx context.Context, query string, args ...any) (int64, error) {
	if err := checkContext(ctx); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return rows, nil
}

func (s *fullReportStore) afterFullReportMaintenanceBatchLockedContext(ctx context.Context, operation, table string, rows int64) error {
	if err := s.checkpointAfterCommitLockedContext(ctx); err != nil {
		return err
	}
	if fullReportMaintenanceBatchHook != nil {
		fullReportMaintenanceBatchHook(operation, table, rows)
	}
	return checkContext(ctx)
}

func (s *fullReportStore) ensureCapacityLocked() error {
	if err := s.checkpointIfNeededLocked(); err != nil {
		return err
	}
	return s.ensureCapacityOnlyLocked()
}

func (s *fullReportStore) ensureCapacityOnlyLocked() error {
	snapshot, err := s.capacitySnapshotLocked()
	if err != nil {
		return err
	}
	needsReclaim := (s.storeMax > 0 && snapshot.storeBytes > s.storeMax) ||
		(snapshot.storeFree >= 0 && s.diskReserve > 0 && snapshot.storeFree < s.diskReserve) ||
		(snapshot.tempFree >= 0 && s.diskReserve > 0 && snapshot.tempFree < s.diskReserve)
	if needsReclaim {
		snapshot, err = s.reclaimRetainedWALBeforeCapacityFailureLocked(snapshot, "capacity check")
		if err != nil {
			return err
		}
	}
	if s.storeMax > 0 && snapshot.storeBytes > s.storeMax {
		return fmt.Errorf("%w: %s uses %s, limit %s; staged rows were retained for resume; after confirming disk headroom, retry with a larger DECADE_COLLECTOR_FULL_REPORT_STORE_MAX_BYTES",
			errFullReportCapacity, s.path, formatBytes(snapshot.storeBytes), formatBytes(s.storeMax))
	}
	if snapshot.storeFree >= 0 && s.diskReserve > 0 && snapshot.storeFree < s.diskReserve {
		return fmt.Errorf("%w: only %s free near %s, reserve %s; source sessions were not modified",
			errFullReportCapacity, formatBytes(snapshot.storeFree), s.path, formatBytes(s.diskReserve))
	}
	if s.tempDir != "" && snapshot.tempFree >= 0 && s.diskReserve > 0 && snapshot.tempFree < s.diskReserve {
		return fmt.Errorf("%w: only %s free near SQLite temp dir %s, reserve %s; source sessions were not modified",
			errFullReportCapacity, formatBytes(snapshot.tempFree), s.tempDir, formatBytes(s.diskReserve))
	}
	return nil
}

func (s *fullReportStore) capacitySnapshotLocked() (fullReportCapacitySnapshot, error) {
	if err := s.secureFiles(); err != nil {
		return fullReportCapacitySnapshot{}, err
	}
	snapshot := fullReportCapacitySnapshot{storeFree: -1, tempFree: -1}
	for _, path := range []string{s.path, s.path + "-wal", s.path + "-shm"} {
		info, err := os.Stat(path)
		switch {
		case err == nil:
			snapshot.storeBytes = saturatingAddInt64(snapshot.storeBytes, info.Size())
		case errors.Is(err, os.ErrNotExist):
			continue
		default:
			return fullReportCapacitySnapshot{}, fmt.Errorf("measure full report store file %s: %w", path, err)
		}
	}
	if s.tempDir != "" && s.tempDirManaged {
		if tempBytes, err := directorySize(s.tempDir); err == nil {
			snapshot.storeBytes = saturatingAddInt64(snapshot.storeBytes, tempBytes)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fullReportCapacitySnapshot{}, fmt.Errorf("measure full report SQLite temp directory %s: %w", s.tempDir, err)
		}
	}
	if s.diskReserve > 0 {
		if free, err := diskFreeBytes(filepath.Dir(s.path)); err == nil {
			snapshot.storeFree = free
		} else {
			return fullReportCapacitySnapshot{}, fmt.Errorf("%w: cannot verify free space near %s: %v; source sessions were not modified",
				errFullReportCapacity, filepath.Dir(s.path), err)
		}
		if s.tempDir != "" {
			if free, err := diskFreeBytes(s.tempDir); err == nil {
				snapshot.tempFree = free
			} else {
				return fullReportCapacitySnapshot{}, fmt.Errorf("%w: cannot verify free space near SQLite temp dir %s: %v; source sessions were not modified",
					errFullReportCapacity, s.tempDir, err)
			}
		}
	}
	return snapshot, nil
}

func (s *fullReportStore) preflightCapacityLocked(operation string, estimatedGrowth int64) error {
	return s.preflightCapacityLockedContext(context.Background(), operation, estimatedGrowth)
}

func (s *fullReportStore) preflightCapacityLockedContext(ctx context.Context, operation string, estimatedGrowth int64) error {
	if estimatedGrowth < 0 {
		estimatedGrowth = 0
	}
	if err := checkContext(ctx); err != nil {
		return err
	}
	if err := s.checkpointIfNeededLocked(); err != nil {
		return err
	}
	if err := checkContext(ctx); err != nil {
		return err
	}
	snapshot, err := s.capacitySnapshotLocked()
	if err != nil {
		return err
	}
	walAllowance := max(s.walMaxBytes, int64(16*1024*1024))
	projected := saturatingAddInt64(snapshot.storeBytes, estimatedGrowth, walAllowance)
	operation = strings.TrimSpace(operation)
	if operation == "" {
		operation = "full report SQLite operation"
	}
	neededFree := saturatingAddInt64(s.diskReserve, estimatedGrowth, walAllowance)
	tempNeededFree := saturatingAddInt64(s.diskReserve, max(estimatedGrowth/2, int64(0)))
	needsReclaim := (s.storeMax > 0 && projected > s.storeMax) ||
		(snapshot.storeFree >= 0 && s.diskReserve > 0 && snapshot.storeFree < neededFree) ||
		(snapshot.tempFree >= 0 && s.diskReserve > 0 && snapshot.tempFree < tempNeededFree)
	if needsReclaim {
		snapshot, err = s.reclaimRetainedWALBeforeCapacityFailureLocked(snapshot, "capacity preflight")
		if err != nil {
			return err
		}
		projected = saturatingAddInt64(snapshot.storeBytes, estimatedGrowth, walAllowance)
	}
	if s.storeMax > 0 && projected > s.storeMax {
		return fmt.Errorf("%w: %s needs about %s extra plus %s WAL safety; %s currently uses %s, projected %s exceeds limit %s; source sessions and staged rows were not modified; after confirming disk headroom, retry with a larger DECADE_COLLECTOR_FULL_REPORT_STORE_MAX_BYTES",
			errFullReportCapacity, operation, formatBytes(estimatedGrowth), formatBytes(walAllowance),
			s.path, formatBytes(snapshot.storeBytes), formatBytes(projected), formatBytes(s.storeMax))
	}
	if snapshot.storeFree >= 0 && s.diskReserve > 0 && snapshot.storeFree < neededFree {
		return fmt.Errorf("%w: %s needs about %s extra plus %s WAL safety near %s; only %s free, reserve %s; source sessions and existing store rows were not modified",
			errFullReportCapacity, operation, formatBytes(estimatedGrowth), formatBytes(walAllowance),
			s.path, formatBytes(snapshot.storeFree), formatBytes(s.diskReserve))
	}
	if s.tempDir != "" && snapshot.tempFree >= 0 && s.diskReserve > 0 && snapshot.tempFree < tempNeededFree {
		return fmt.Errorf("%w: %s may spill about %s to SQLite temp dir %s; only %s free, reserve %s; source sessions and existing store rows were not modified",
			errFullReportCapacity, operation, formatBytes(estimatedGrowth/2), s.tempDir,
			formatBytes(snapshot.tempFree), formatBytes(s.diskReserve))
	}
	return nil
}

func (s *fullReportStore) reclaimRetainedWALBeforeCapacityFailureLocked(snapshot fullReportCapacitySnapshot, reason string) (fullReportCapacitySnapshot, error) {
	if s.walFileBytesLocked() <= 0 {
		return snapshot, nil
	}
	if err := s.checkpointTruncateForCleanupLocked(reason); err != nil {
		return fullReportCapacitySnapshot{}, err
	}
	return s.capacitySnapshotLocked()
}

type fullReportCheckpointResult struct {
	busy         int
	logFrames    int
	checkpointed int
}

func (s *fullReportStore) walPageSizeLocked() int64 {
	var pageSize int64
	if err := s.db.QueryRow(`PRAGMA page_size`).Scan(&pageSize); err != nil || pageSize <= 0 {
		return 4096
	}
	return pageSize
}

func (s *fullReportStore) walHardLimitBytesLocked() int64 {
	if s == nil {
		return 1
	}
	return max(s.walMaxBytes, int64(1))
}

func (s *fullReportStore) walCheckpointStartBytesLocked() int64 {
	hardLimit := s.walHardLimitBytesLocked()
	threshold := hardLimit * fullReportWALCheckpointNumerator / fullReportWALCheckpointDenominator
	if threshold < 1 {
		return 1
	}
	if threshold >= hardLimit && hardLimit > 1 {
		return hardLimit - 1
	}
	return threshold
}

func (s *fullReportStore) checkpointRemainingBytesLocked(result fullReportCheckpointResult) int64 {
	remainingFrames := result.logFrames - result.checkpointed
	if remainingFrames < 0 {
		remainingFrames = 0
	}
	return int64(remainingFrames) * s.walPageSizeLocked()
}

func (s *fullReportStore) walFileBytesLocked() int64 {
	info, err := os.Stat(s.path + "-wal")
	if err != nil {
		return 0
	}
	return info.Size()
}

func (s *fullReportStore) walCheckpointLocked(mode string) (fullReportCheckpointResult, error) {
	if s == nil || s.db == nil {
		return fullReportCheckpointResult{}, errors.New("full report store is closed")
	}
	mode = strings.ToUpper(strings.TrimSpace(mode))
	switch mode {
	case "PASSIVE", "TRUNCATE":
	default:
		return fullReportCheckpointResult{}, fmt.Errorf("unsupported full report checkpoint mode %q", mode)
	}
	var busyTimeout int
	if err := s.db.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		return fullReportCheckpointResult{}, err
	}
	if _, err := s.db.Exec(`PRAGMA busy_timeout=0`); err != nil {
		return fullReportCheckpointResult{}, err
	}
	defer func() {
		_, _ = s.db.Exec(fmt.Sprintf(`PRAGMA busy_timeout=%d`, busyTimeout))
	}()
	switch mode {
	case "PASSIVE":
		s.passiveCheckpointCalls++
	case "TRUNCATE":
		s.truncateCheckpointCalls++
	}
	var result fullReportCheckpointResult
	if err := s.db.QueryRow(`PRAGMA wal_checkpoint(`+mode+`)`).
		Scan(&result.busy, &result.logFrames, &result.checkpointed); err != nil {
		return fullReportCheckpointResult{}, err
	}
	return result, nil
}

func (s *fullReportStore) checkpointAfterCommitLocked() error {
	return s.checkpointAfterCommitLockedContext(context.Background())
}

func (s *fullReportStore) checkpointAfterCommitLockedContext(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if err := checkContext(ctx); err != nil {
		return err
	}
	if err := s.checkpointIfNeededLocked(); err != nil {
		return err
	}
	if err := checkContext(ctx); err != nil {
		return err
	}
	return s.ensureCapacityOnlyLocked()
}

func (s *fullReportStore) checkpointIfNeededLocked() error {
	checkpointStart := s.walCheckpointStartBytesLocked()
	if s.walFileBytesLocked() < checkpointStart {
		return nil
	}
	started := time.Now()
	_, remainingWalBytes, busy, err := s.retryCheckpointLocked("PASSIVE", started.Add(fullReportCheckpointBusyTimeoutForStore))
	if err != nil {
		return err
	}
	if time.Since(started) > fullReportCheckpointBusyTimeoutForStore {
		logf("  full-report   WAL checkpoint took %s", time.Since(started).Round(time.Millisecond))
	}
	actualWalBytes := s.walFileBytesLocked()
	hardLimit := s.walHardLimitBytesLocked()
	if busy && actualWalBytes <= hardLimit && remainingWalBytes <= hardLimit {
		return nil
	}
	if actualWalBytes >= checkpointStart || remainingWalBytes >= checkpointStart {
		return s.checkpointTruncateLocked()
	}
	return nil
}

func (s *fullReportStore) checkpointTruncateLocked() error {
	return s.checkpointTruncateBeforeLocked(time.Now().Add(fullReportCheckpointBusyTimeoutForStore))
}

func (s *fullReportStore) checkpointTruncateBeforeLocked(deadline time.Time) error {
	_, walBytes, busy, err := s.retryCheckpointLocked("TRUNCATE", deadline)
	if err != nil {
		return err
	}
	hardLimit := s.walHardLimitBytesLocked()
	if busy {
		if walBytes > hardLimit {
			return fmt.Errorf("%w: WAL remains %s after truncate checkpoint (limit %s); retry after other SQLite readers close and rerun report --full to resume",
				errFullReportCapacity, formatBytes(walBytes), formatBytes(hardLimit))
		}
		return fmt.Errorf("%w: WAL remains %s after truncate checkpoint; retry after other SQLite readers close and rerun report --full to resume",
			errFullReportCheckpointBusy, formatBytes(walBytes))
	}
	if walBytes > hardLimit {
		return fmt.Errorf("%w: WAL remains %s after truncate checkpoint (limit %s); retry after other SQLite readers close and rerun report --full to resume",
			errFullReportCapacity, formatBytes(walBytes), formatBytes(hardLimit))
	}
	return s.ensureCapacityOnlyLocked()
}

func (s *fullReportStore) checkpointTruncateForCleanupLocked(reason string) error {
	return s.checkpointTruncateForCleanupBeforeLocked(reason, time.Now().Add(fullReportCheckpointBusyTimeoutForStore))
}

func (s *fullReportStore) checkpointTruncateForCleanupBeforeLocked(reason string, deadline time.Time) error {
	_, walBytes, busy, err := s.retryCheckpointLocked("TRUNCATE", deadline)
	if err != nil {
		return err
	}
	hardLimit := s.walHardLimitBytesLocked()
	if busy {
		if walBytes > hardLimit {
			return fmt.Errorf("%w: WAL remains %s after truncate checkpoint during %s (limit %s); cleanup changes were committed where applicable, retry after other SQLite readers close",
				errFullReportCapacity, formatBytes(walBytes), reason, formatBytes(hardLimit))
		}
		return fmt.Errorf("%w: WAL remains %s after truncate checkpoint during %s; cleanup changes were committed where applicable, retry after other SQLite readers close",
			errFullReportCheckpointBusy, formatBytes(walBytes), reason)
	}
	if walBytes > hardLimit {
		return fmt.Errorf("%w: WAL remains %s after truncate checkpoint during %s (limit %s); cleanup changes were committed where applicable, retry after other SQLite readers close",
			errFullReportCapacity, formatBytes(walBytes), reason, formatBytes(hardLimit))
	}
	return nil
}

func (s *fullReportStore) retryCheckpointLocked(mode string, deadline time.Time) (fullReportCheckpointResult, int64, bool, error) {
	for {
		result, err := s.walCheckpointLocked(mode)
		if err != nil {
			if fullReportSQLiteCheckpointBusyError(err) {
				walBytes := s.walFileBytesLocked()
				if !fullReportWaitBeforeCheckpointRetry(deadline) {
					return fullReportCheckpointResult{}, walBytes, true, nil
				}
				continue
			}
			if strings.EqualFold(mode, "TRUNCATE") {
				return fullReportCheckpointResult{}, 0, false, fmt.Errorf("truncate full report WAL: %w", err)
			}
			return fullReportCheckpointResult{}, 0, false, fmt.Errorf("checkpoint full report WAL: %w", err)
		}
		remainingWalBytes := s.checkpointRemainingBytesLocked(result)
		walBytes := remainingWalBytes
		busy := result.busy > 0 || remainingWalBytes > 0
		if strings.EqualFold(mode, "TRUNCATE") {
			actualWalBytes := s.walFileBytesLocked()
			walBytes = max(walBytes, actualWalBytes)
			busy = busy || actualWalBytes > 0
		}
		if !busy {
			return result, walBytes, busy, nil
		}
		if !fullReportWaitBeforeCheckpointRetry(deadline) {
			return result, walBytes, busy, nil
		}
	}
}

func fullReportSQLiteCheckpointBusyError(err error) bool {
	if err == nil {
		return false
	}
	for current := err; current != nil; current = errors.Unwrap(current) {
		message := strings.ToLower(current.Error())
		if strings.Contains(message, "sqlite_busy") ||
			strings.Contains(message, "sqlite_locked") ||
			strings.Contains(message, "database is locked") ||
			strings.Contains(message, "database table is locked") ||
			strings.Contains(message, "database schema is locked") ||
			strings.Contains(message, "database is busy") {
			return true
		}
	}
	return false
}

func fullReportWaitBeforeCheckpointRetry(deadline time.Time) bool {
	if !time.Now().Before(deadline) {
		return false
	}
	delay := fullReportCheckpointRetryDelay
	if untilDeadline := time.Until(deadline); untilDeadline < delay {
		delay = untilDeadline
	}
	if delay > 0 {
		time.Sleep(delay)
	}
	return true
}

func directorySize(path string) (int64, error) {
	var total int64
	err := filepath.WalkDir(path, func(_ string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total = saturatingAddInt64(total, info.Size())
		return nil
	})
	return total, err
}

func formatBytes(value int64) string {
	const unit = int64(1024)
	if value < unit {
		return fmt.Sprintf("%d B", value)
	}
	div, exp := unit, 0
	for n := value / unit; n >= unit && exp < 5; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(value)/float64(div), "KMGTPE"[exp])
}
