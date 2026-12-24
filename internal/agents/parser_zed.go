package agents

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

const zedSourceName = "zed"

const defaultZedMaxBlobBytes int64 = 128 * 1024 * 1024

// zedThreadRow mirrors one row from Zed's threads.db.
type zedThreadRow struct {
	ID          string
	Summary     string
	UpdatedAt   string
	DataType    string
	Data        []byte
	FolderPaths string
	CreatedAt   string
}

// zedThreadData is the JSON shape of a decompressed Zed thread data blob.
type zedThreadData struct {
	Title                string                    `json:"title"`
	UpdatedAt            string                    `json:"updated_at"`
	Model                *zedModelInfo             `json:"model"`
	CumulativeTokenUsage *zedTokenUsage            `json:"cumulative_token_usage"`
	RequestTokenUsage    map[string]*zedTokenUsage `json:"request_token_usage"`
}

type zedModelInfo struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type zedTokenUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
}

// zedDataDirs returns candidate directories for Zed's application data.
func zedDataDirs(home string) []string {
	var out []string
	dirs := currentHostDirectories(home)
	if dir := applicationDataDir(dirs.ApplicationDataRoot, "Zed"); dir != "" {
		out = appendPathList(out, dir)
	}
	if xdgData := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdgData != "" {
		out = appendPathList(out, filepath.Join(xdgData, "zed"))
	}
	if home != "" {
		out = appendPathList(out, filepath.Join(home, ".local", "share", "zed"))
	}
	return out
}

// zedThreadsDBPath returns the path to Zed's threads SQLite database, or ""
// if not found. Users can override with DECADE_COLLECTOR_ZED_THREADS_DB.
func zedThreadsDBPath() string {
	if p := os.Getenv("DECADE_COLLECTOR_ZED_THREADS_DB"); p != "" {
		if fileExists(p) {
			return p
		}
	}
	home, _ := os.UserHomeDir()
	for _, dir := range zedDataDirs(home) {
		db := filepath.Join(dir, "threads", "threads.db")
		if fileExists(db) {
			return db
		}
	}
	return ""
}

// zedStateDBPaths returns candidate state databases that hold sidebar_threads
// (worktree metadata).
func zedStateDBPaths() []string {
	if p := os.Getenv("DECADE_COLLECTOR_ZED_STATE_DB"); p != "" {
		if fileExists(p) {
			return []string{p}
		}
	}
	home, _ := os.UserHomeDir()
	var paths []string
	for _, dir := range zedDataDirs(home) {
		for _, sub := range []string{"0-stable", "0-global"} {
			db := filepath.Join(dir, "db", sub, "db.sqlite")
			if fileExists(db) {
				paths = append(paths, db)
			}
		}
	}
	return paths
}

func ParseZedWithOptions(opts scanOptions) (*ParseResult, error) {
	threadsDB := zedThreadsDBPath()
	if threadsDB == "" {
		return &ParseResult{}, nil
	}
	ctx := contextForScan(opts)
	file := zedScanFile(ctx, opts.StateDir, threadsDB)
	return parseSourceFilesWithAggregatedCache(zedSourceName, []scanFile{file}, opts, dedupeTokenEntriesByKey)
}

func zedScanFile(ctx context.Context, stateDir, threadsDB string) scanFile {
	return scanFile{
		Path: threadsDB,
		CanReuse: func(state json.RawMessage) bool {
			return string(state) == `"zed-v2"` && standaloneSQLite(threadsDB)
		},
		Parse: func() (*ParseResult, error) {
			standalone := standaloneSQLite(threadsDB)
			result, err := parseZedThreadsDBContext(ctx, threadsDB, stateDir)
			if err != nil {
				return nil, err
			}
			if standalone && standaloneSQLite(threadsDB) && result != nil {
				result.CacheState = json.RawMessage(`"zed-v2"`)
			}
			return result, nil
		},
	}
}

func zedTableHasColumn(db *sql.DB, table, column string) bool {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var cid, notnull, pk int
		var name, dtype string
		var dflt sql.NullString
		if rows.Scan(&cid, &name, &dtype, &notnull, &dflt, &pk) == nil && name == column {
			return true
		}
	}
	return false
}

func parseZedThreadsDBContext(ctx context.Context, threadsDB, stateDir string) (*ParseResult, error) {
	db, err := sql.Open(sqliteDriver, threadsDB+"?mode=ro")
	if err != nil {
		return &ParseResult{}, fmt.Errorf("zed: open threads db: %w", err)
	}
	defer func() { _ = db.Close() }()

	// Load sidebar_threads metadata (worktree → project mapping) keyed by
	// session_id (which equals threads.id).
	worktrees := zedLoadWorktreeMap()

	folderExpr := "''"
	if zedTableHasColumn(db, "threads", "folder_paths") {
		folderExpr = "COALESCE(folder_paths, '')"
	}
	createdExpr := "''"
	if zedTableHasColumn(db, "threads", "created_at") {
		createdExpr = "COALESCE(created_at, '')"
	}
	dataTypeExpr := "'zstd'"
	if zedTableHasColumn(db, "threads", "data_type") {
		dataTypeExpr = "COALESCE(data_type, 'zstd')"
	}

	rows, err := db.Query(`
		SELECT id, COALESCE(summary, ''), COALESCE(updated_at, ''), ` + dataTypeExpr + `, data,
		       ` + folderExpr + `, ` + createdExpr + `
		FROM threads
	`)
	if err != nil {
		return &ParseResult{}, fmt.Errorf("zed: query threads: %w", err)
	}
	defer func() { _ = rows.Close() }()

	decoder, err := zstd.NewReader(nil)
	if err != nil {
		return &ParseResult{}, fmt.Errorf("zed: zstd decoder: %w", err)
	}
	defer decoder.Close()

	type zedPendingEntry struct {
		entry TokenEntry
		key   zedRequestAnchorKey
	}
	var pending []zedPendingEntry
	anchorCandidates := make(map[zedRequestAnchorKey]time.Time)
	var events []SessionEvent

	for rows.Next() {
		var row zedThreadRow
		if err := rows.Scan(&row.ID, &row.Summary, &row.UpdatedAt,
			&row.DataType, &row.Data, &row.FolderPaths, &row.CreatedAt); err != nil {
			continue
		}

		tEntries, tKeys, tEvents, err := zedParseThreadAnchored(row, worktrees, decoder)
		if err != nil {
			return &ParseResult{}, fmt.Errorf("zed: parse thread %s from %s: %w", row.ID, threadsDB, err)
		}
		for i, entry := range tEntries {
			key := tKeys[i]
			pending = append(pending, zedPendingEntry{entry: entry, key: key})
			anchorCandidates[key] = entry.Timestamp
		}
		events = append(events, tEvents...)
	}
	if err := rows.Err(); err != nil {
		return &ParseResult{}, fmt.Errorf("zed: threads rows: %w", err)
	}

	// Anchor request timestamps in zed-usage.db so resuming an older thread does
	// not migrate historical requests into a newer bucket and double-count them.
	if len(anchorCandidates) > 0 {
		if ledger, err := openZedRequestLedger(ctx, stateDir); err == nil {
			if anchored, err := ledger.anchorTimestamps(ctx, anchorCandidates); err == nil {
				for i := range pending {
					if ts, ok := anchored[pending[i].key]; ok && !ts.IsZero() {
						pending[i].entry.Timestamp = ts
					}
				}
			}
			_ = ledger.close()
		}
	}

	entries := make([]TokenEntry, 0, len(pending))
	for _, p := range pending {
		entries = append(entries, p.entry)
	}
	entries = dedupeTokenEntriesByKey(entries)

	return &ParseResult{
		Entries: entries,
		Events:  events,
	}, nil
}

func zedParseThreadAnchored(row zedThreadRow, worktrees map[string]string, decoder *zstd.Decoder) ([]TokenEntry, []zedRequestAnchorKey, []SessionEvent, error) {
	if len(row.Data) == 0 {
		return nil, nil, nil, nil
	}

	raw, err := zedDecodeThreadBlob(decoder, row.DataType, row.Data)
	if err != nil {
		if errors.Is(err, errResourceLimit) {
			return nil, nil, nil, err
		}
		return nil, nil, nil, nil
	}

	var data zedThreadData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, nil, nil, nil
	}

	project := zedProjectForThread(row, worktrees)
	model := zedModelName(data.Model)
	if model == "" {
		model = "unknown"
	}
	updatedAt := zedParseTime(row.UpdatedAt)
	if updatedAt.IsZero() {
		updatedAt = zedParseTime(data.UpdatedAt)
	}
	createdAt := zedParseTime(row.CreatedAt)
	if createdAt.IsZero() {
		createdAt = updatedAt
	}
	if updatedAt.IsZero() {
		updatedAt = createdAt
	}

	// Per-request token entries. Each request_token_usage key is a stable
	// ClientUserMessageId UUID, perfect for dedup and timestamp anchoring.
	var entries []TokenEntry
	var keys []zedRequestAnchorKey
	if len(data.RequestTokenUsage) > 0 {
		reqIDs := make([]string, 0, len(data.RequestTokenUsage))
		for reqID := range data.RequestTokenUsage {
			reqIDs = append(reqIDs, reqID)
		}
		sort.Strings(reqIDs)
		for _, reqID := range reqIDs {
			usage := data.RequestTokenUsage[reqID]
			if usage == nil || (usage.InputTokens == 0 && usage.OutputTokens == 0 &&
				usage.CacheReadInputTokens == 0 && usage.CacheCreationInputTokens == 0) {
				continue
			}
			entries = append(entries, TokenEntry{
				Source:                   zedSourceName,
				Model:                    model,
				Project:                  project,
				Timestamp:                updatedAt,
				InputTokens:              max(0, usage.InputTokens),
				OutputTokens:             max(0, usage.OutputTokens),
				CachedInputTokens:        max(0, usage.CacheReadInputTokens),
				CacheCreationInputTokens: max(0, usage.CacheCreationInputTokens),
				DedupKey:                 zedRequestDedupKey(row.ID, reqID, model, usage),
			})
			keys = append(keys, zedRequestAnchorKey{ThreadID: row.ID, ReqID: reqID})
		}
	} else if u := data.CumulativeTokenUsage; u != nil &&
		(u.InputTokens > 0 || u.OutputTokens > 0 || u.CacheReadInputTokens > 0 || u.CacheCreationInputTokens > 0) {
		entries = append(entries, TokenEntry{
			Source:                   zedSourceName,
			Model:                    model,
			Project:                  project,
			Timestamp:                updatedAt,
			InputTokens:              max(0, u.InputTokens),
			OutputTokens:             max(0, u.OutputTokens),
			CachedInputTokens:        max(0, u.CacheReadInputTokens),
			CacheCreationInputTokens: max(0, u.CacheCreationInputTokens),
			DedupKey:                 zedRequestDedupKey(row.ID, "__cumulative__", model, u),
		})
		keys = append(keys, zedRequestAnchorKey{ThreadID: row.ID, ReqID: "__cumulative__"})
	}

	// Session boundary events so ExtractSessions can compute duration.
	var sessionEvents []SessionEvent
	if !createdAt.IsZero() {
		sessionEvents = append(sessionEvents, SessionEvent{
			SessionID: row.ID,
			Source:    zedSourceName,
			Project:   project,
			Timestamp: createdAt,
			Role:      "user",
			Synthetic: false, // a user-initiated turn is a real event, so it counts toward user_message_count
			EventID:   row.ID + ":start",
		})
	}
	if !updatedAt.IsZero() && updatedAt.After(createdAt) {
		sessionEvents = append(sessionEvents, SessionEvent{
			SessionID: row.ID,
			Source:    zedSourceName,
			Project:   project,
			Timestamp: updatedAt,
			Role:      "assistant",
			Synthetic: true,
			EventID:   row.ID + ":end",
		})
	}

	return entries, keys, sessionEvents, nil
}

// zedDecodeThreadBlob decodes either uncompressed JSON (`data_type == "json"` or
// leading `{`) or zstd-compressed JSON (`data_type == "zstd"`).
func zedDecodeThreadBlob(decoder *zstd.Decoder, dataType string, blob []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(blob)
	if strings.EqualFold(strings.TrimSpace(dataType), "json") || (len(trimmed) > 0 && trimmed[0] == '{') {
		maxBytes := zedMaxBlobBytes()
		if int64(len(blob)) > maxBytes {
			return nil, fmt.Errorf("%w: zed thread JSON is %s, limit=%s", errResourceLimit, formatBytes(int64(len(blob))), formatBytes(maxBytes))
		}
		return blob, nil
	}
	return zedDecompress(decoder, blob)
}

// zedDecompress decompresses a zstd frame using the shared decoder.
func zedDecompress(decoder *zstd.Decoder, compressed []byte) ([]byte, error) {
	maxBytes := zedMaxBlobBytes()
	if int64(len(compressed)) > maxBytes {
		return nil, fmt.Errorf("%w: zed compressed thread blob is %s, limit=%s; rerun with DECADE_COLLECTOR_ZED_MAX_BLOB_BYTES=<bytes> if this file is trusted",
			errResourceLimit, formatBytes(int64(len(compressed))), formatBytes(maxBytes))
	}
	if err := decoder.Reset(bytes.NewReader(compressed)); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(decoder, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maxBytes {
		return nil, fmt.Errorf("%w: zed decompressed thread JSON exceeds %s; rerun with DECADE_COLLECTOR_ZED_MAX_BLOB_BYTES=<bytes> if this file is trusted",
			errResourceLimit, formatBytes(maxBytes))
	}
	return raw, nil
}

func zedMaxBlobBytes() int64 {
	return byteLimitFromEnv("DECADE_COLLECTOR_ZED_MAX_BLOB_BYTES", defaultZedMaxBlobBytes)
}

// zedLoadWorktreeMap reads sidebar_threads from all candidate state DBs
// and returns a map of session_id → main_worktree_paths.
func zedLoadWorktreeMap() map[string]string {
	result := make(map[string]string)
	for _, dbPath := range zedStateDBPaths() {
		db, err := sql.Open(sqliteDriver, dbPath+"?mode=ro")
		if err != nil {
			continue
		}
		rows, err := db.Query(`
			SELECT session_id, COALESCE(main_worktree_paths, ''), COALESCE(folder_paths, '')
			FROM sidebar_threads
			WHERE session_id IS NOT NULL AND session_id != ''
		`)
		if err != nil {
			_ = db.Close()
			continue
		}
		for rows.Next() {
			var sessionID, worktree, folder string
			if err := rows.Scan(&sessionID, &worktree, &folder); err != nil {
				continue
			}
			path := strings.TrimSpace(worktree)
			if path == "" {
				path = strings.TrimSpace(folder)
			}
			if path != "" {
				result[sessionID] = path
			}
		}
		_ = rows.Close()
		_ = db.Close()
	}
	return result
}

// zedProjectForThread extracts a project label from folder_paths (preferred)
// or from sidebar_threads lookup by session_id.
func zedProjectForThread(row zedThreadRow, worktrees map[string]string) string {
	path := strings.TrimSpace(row.FolderPaths)
	if path == "" {
		path = worktrees[row.ID]
	}
	if path == "" {
		return ""
	}
	// Use the basename of the first path as the project label.
	first := strings.SplitN(path, ",", 2)[0]
	first = strings.TrimSpace(first)
	if first == "" {
		return ""
	}
	return filepath.Base(first)
}

// zedModelName extracts a display model name.
func zedModelName(m *zedModelInfo) string {
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m.Model)
}

// zedParseTime parses Zed's RFC3339 timestamps. Returns zero time on failure.
func zedParseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// zedRequestDedupKey builds a stable fingerprint for one Zed request's
// token usage so dedupe skips already-seen requests across scans.
func zedRequestDedupKey(threadID, reqID, model string, u *zedTokenUsage) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "zed|%s|%s|%s|%d|%d|%d|%d",
		threadID, reqID, model, u.InputTokens, u.OutputTokens, u.CacheReadInputTokens, u.CacheCreationInputTokens)
	return zedSourceName + ":" + hex.EncodeToString(h.Sum(nil)[:16])
}
