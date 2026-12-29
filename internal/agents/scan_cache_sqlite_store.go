package agents

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/gofrs/flock"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type scanCacheStore struct {
	db            *sql.DB
	tx            *sql.Tx
	lifecycleLock *flock.Flock
}

func openScanCacheStore(stateDir string) (*scanCacheStore, error) {
	path := scanCachePathIn(stateDir)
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
		return openScanCacheStoreAt(scanCachePathIn(opts.StateDir), true)
	}
	return openScanCacheStore(opts.StateDir)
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
			if source == "codex" && scanCacheCompatibleVersionNeedsCodexPre49Migration(version) {
				if err := s.rememberCodexUsage(); err != nil {
					return err
				}
			}
			if _, err := s.db.Exec("DELETE FROM scan_files WHERE source = ?", source); err != nil {
				return err
			}
			if _, err := s.db.Exec("DELETE FROM scan_source_snapshots WHERE source = ?", source); err != nil {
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
	if _, err := s.db.Exec(`DROP TABLE IF EXISTS scan_source_snapshots`); err != nil {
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
		`CREATE TABLE IF NOT EXISTS scan_source_snapshots (
			source TEXT PRIMARY KEY,
			fingerprint TEXT NOT NULL,
			buckets_json BLOB NOT NULL,
			sessions_json BLOB NOT NULL,
			updated_at_ns INTEGER NOT NULL
		)`,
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

func (s *scanCacheStore) allFilesMatchMetadata(source string, stated []statedScanFile, byPath map[string]int) bool {
	if s == nil || s.tx == nil {
		return false
	}
	rows, err := s.tx.Query(`SELECT path, size, mtime_ns, parser_state_json FROM scan_files WHERE source = ?`, source)
	if err != nil {
		return false
	}
	defer func() { _ = rows.Close() }()

	matched := 0
	for rows.Next() {
		var path string
		var size, mtimeNS int64
		var parserState []byte
		if err := rows.Scan(&path, &size, &mtimeNS, &parserState); err != nil {
			return false
		}
		idx, ok := byPath[path]
		if !ok {
			return false
		}
		if codexPendingProgrammaticMCPStateOverflow(parserState) {
			return false
		}
		meta := scanCacheEntry{
			Source:          source,
			Size:            size,
			ModTimeUnixNano: mtimeNS,
			ParserState:     parserState,
		}
		sf := stated[idx]
		if !meta.matches(source, sf.info, sf.file) {
			return false
		}
		matched++
	}
	return rows.Err() == nil && matched == len(stated)
}

func (s *scanCacheStore) getSourceSnapshot(source, fingerprint string) ([]BucketPayload, []SessionPayload, bool) {
	if s == nil || s.tx == nil || fingerprint == "" {
		return nil, nil, false
	}
	var storedFP string
	var bucketsJSON, sessionsJSON []byte
	err := s.tx.QueryRow(`SELECT fingerprint, buckets_json, sessions_json FROM scan_source_snapshots WHERE source = ?`, source).
		Scan(&storedFP, &bucketsJSON, &sessionsJSON)
	if err != nil || storedFP != fingerprint {
		return nil, nil, false
	}
	var buckets []BucketPayload
	if err := json.Unmarshal(bucketsJSON, &buckets); err != nil {
		return nil, nil, false
	}
	var sessions []SessionPayload
	if err := json.Unmarshal(sessionsJSON, &sessions); err != nil {
		return nil, nil, false
	}
	return buckets, sessions, true
}

func (s *scanCacheStore) putSourceSnapshot(source, fingerprint string, buckets []BucketPayload, sessions []SessionPayload) error {
	if s == nil || s.tx == nil {
		return nil
	}
	bucketsJSON, err := json.Marshal(buckets)
	if err != nil {
		return err
	}
	sessionsJSON, err := json.Marshal(sessions)
	if err != nil {
		return err
	}
	_, err = s.tx.Exec(`INSERT INTO scan_source_snapshots (source, fingerprint, buckets_json, sessions_json, updated_at_ns)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(source) DO UPDATE SET
			fingerprint = excluded.fingerprint,
			buckets_json = excluded.buckets_json,
			sessions_json = excluded.sessions_json,
			updated_at_ns = excluded.updated_at_ns`,
		source,
		fingerprint,
		bucketsJSON,
		sessionsJSON,
		time.Now().UTC().UnixNano(),
	)
	return err
}

func (s *scanCacheStore) deleteSourceSnapshot(source string) (bool, error) {
	if s == nil || s.tx == nil {
		return false, nil
	}
	res, err := s.tx.Exec(`DELETE FROM scan_source_snapshots WHERE source = ?`, source)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *scanCacheStore) getParserState(path string) (json.RawMessage, bool) {
	if s == nil || s.tx == nil {
		return nil, false
	}
	var parserState []byte
	if err := s.tx.QueryRow(`SELECT parser_state_json FROM scan_files WHERE path = ?`, path).Scan(&parserState); err != nil {
		return nil, false
	}
	return json.RawMessage(parserState), true
}

func (s *scanCacheStore) streamCachedSource(
	source string,
	stated []statedScanFile,
	byPath map[string]int,
	opts scanOptions,
	needEvents bool,
	handled []bool,
	changedCached map[int]scanCacheEntry,
	missing *[]string,
	allEntries *[]TokenEntry,
	allEvents *[]SessionEvent,
	allSessions *[]SessionPayload,
	migration *codexMigration,
) error {
	if s == nil || s.tx == nil {
		return errors.New("scan cache transaction unavailable")
	}
	query := `SELECT path, size, mtime_ns, first_event_ns, last_event_ns, entries_json, sessions_json, complete_line_end, parser_state_json
		FROM scan_files WHERE source = ? ORDER BY path`
	if needEvents {
		query = `SELECT path, size, mtime_ns, first_event_ns, last_event_ns, entries_json, sessions_json, complete_line_end, parser_state_json, events_json
			FROM scan_files WHERE source = ? ORDER BY path`
	}

	rows, err := s.tx.Query(query, source)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var path string
		var entry scanCacheEntry
		var entriesJSON, sessionsJSON, eventsJSON, parserState []byte
		var completeLineEnd int
		var scanErr error
		if needEvents {
			scanErr = rows.Scan(&path, &entry.Size, &entry.ModTimeUnixNano, &entry.FirstEventUnixNano, &entry.LastEventUnixNano,
				&entriesJSON, &sessionsJSON, &completeLineEnd, &parserState, &eventsJSON)
		} else {
			scanErr = rows.Scan(&path, &entry.Size, &entry.ModTimeUnixNano, &entry.FirstEventUnixNano, &entry.LastEventUnixNano,
				&entriesJSON, &sessionsJSON, &completeLineEnd, &parserState)
		}
		if scanErr != nil {
			return scanErr
		}
		idx, exists := byPath[path]
		if !exists {
			*missing = append(*missing, path)
			continue
		}
		entry.Source = source
		entry.CompleteLineEnd = completeLineEnd != 0
		if len(parserState) > 0 {
			entry.ParserState = append([]byte(nil), parserState...)
		}
		entry.eventsLoadedFromSQL = needEvents

		if json.Unmarshal(entriesJSON, &entry.Entries) != nil {
			continue
		}
		if json.Unmarshal(sessionsJSON, &entry.Sessions) != nil {
			continue
		}

		sf := stated[idx]
		if entry.matches(source, sf.info, sf.file) && !codexPendingProgrammaticMCPStateOverflow(entry.ParserState) {
			migration.observe(path, entry.ParserState)
			*allEntries = append(*allEntries, entry.Entries...)
			if needEvents && scanCacheShouldReturnEvents(source, entry, opts) && len(eventsJSON) > 0 {
				var events []SessionEvent
				if json.Unmarshal(eventsJSON, &events) == nil {
					*allEvents = append(*allEvents, events...)
				}
			}
			*allSessions = append(*allSessions, entry.Sessions...)
			handled[idx] = true
			continue
		}

		if needEvents && len(eventsJSON) > 0 {
			_ = json.Unmarshal(eventsJSON, &entry.Events)
		}
		changedCached[idx] = entry
	}
	return rows.Err()
}

func (s *scanCacheStore) deletePaths(paths []string) (bool, error) {
	if s == nil || s.tx == nil || len(paths) == 0 {
		return false, nil
	}
	for _, path := range paths {
		if _, err := s.tx.Exec(`DELETE FROM scan_files WHERE path = ?`, path); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (s *scanCacheStore) get(path string, needEvents bool) (scanCacheEntry, bool) {
	if s == nil || s.tx == nil {
		return scanCacheEntry{}, false
	}
	var entry scanCacheEntry
	var entriesJSON, sessionsJSON, eventsJSON []byte
	var completeLineEnd int
	var err error
	if needEvents {
		err = s.tx.QueryRow(`SELECT source, size, mtime_ns, first_event_ns, last_event_ns, entries_json, sessions_json, complete_line_end, parser_state_json, events_json
			FROM scan_files WHERE path = ?`, path).Scan(
			&entry.Source, &entry.Size, &entry.ModTimeUnixNano, &entry.FirstEventUnixNano, &entry.LastEventUnixNano,
			&entriesJSON, &sessionsJSON, &completeLineEnd, &entry.ParserState, &eventsJSON,
		)
	} else {
		err = s.tx.QueryRow(`SELECT source, size, mtime_ns, first_event_ns, last_event_ns, entries_json, sessions_json, complete_line_end, parser_state_json
			FROM scan_files WHERE path = ?`, path).Scan(
			&entry.Source, &entry.Size, &entry.ModTimeUnixNano, &entry.FirstEventUnixNano, &entry.LastEventUnixNano,
			&entriesJSON, &sessionsJSON, &completeLineEnd, &entry.ParserState,
		)
	}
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
	if needEvents {
		if len(eventsJSON) > 0 {
			_ = json.Unmarshal(eventsJSON, &entry.Events)
		}
		entry.eventsLoadedFromSQL = true
	}
	return entry, true
}

func (s *scanCacheStore) appendCachedResult(path, source string, cached scanCacheEntry, opts scanOptions, entries *[]TokenEntry, events *[]SessionEvent, sessions *[]SessionPayload) {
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
		[]byte("[]"),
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
	defer func() { _ = rows.Close() }()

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
