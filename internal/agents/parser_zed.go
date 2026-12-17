package agents

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	Messages             []json.RawMessage         `json:"messages"`
}

// zedMessage is one element of the messages array — keyed by "User" or "Agent".
type zedMessage struct {
	User  *zedUserMessage  `json:"User,omitempty"`
	Agent *zedAgentMessage `json:"Agent,omitempty"`
}

type zedUserMessage struct {
	ID      string            `json:"id"`
	Content []json.RawMessage `json:"content"`
}

type zedAgentMessage struct {
	Content     []json.RawMessage         `json:"content"`
	ToolResults map[string]*zedToolResult `json:"tool_results"`
}

type zedToolResult struct {
	ToolUseID string `json:"tool_use_id"`
	ToolName  string `json:"tool_name"`
	IsError   bool   `json:"is_error"`
}

// zedContentItem is one element of a message's content array — keyed by
// "ToolUse", "Text", or "Thinking".
type zedContentItem struct {
	ToolUse  *zedToolUse `json:"ToolUse,omitempty"`
	Text     *string     `json:"Text,omitempty"`
	Thinking *struct{}   `json:"Thinking,omitempty"`
}

type zedToolUse struct {
	ID    string                 `json:"id"`
	Name  string                 `json:"name"`
	Input map[string]interface{} `json:"input"`
}

type zedModelInfo struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type zedTokenUsage struct {
	InputTokens          int64 `json:"input_tokens"`
	OutputTokens         int64 `json:"output_tokens"`
	CacheReadInputTokens int64 `json:"cache_read_input_tokens"`
}

// zedDataDirs returns candidate directories for Zed's application data.
func zedDataDirs(home string) []string {
	dirs := currentHostDirectories(home)
	if dir := applicationDataDir(dirs.ApplicationDataRoot, "Zed"); dir != "" {
		return []string{dir}
	}
	return nil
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
	if opts.FullReportStore != nil && opts.FullScan {
		return parseZedThreadsDBToFullReportStore(threadsDB, opts.FullReportStore)
	}
	return parseZedThreadsDB(threadsDB, nil)
}

func parseZedThreadsDBToFullReportStore(threadsDB string, store *fullReportStore) (*ParseResult, error) {
	info, err := os.Stat(threadsDB)
	if err != nil || info.IsDir() {
		return &ParseResult{}, nil
	}
	current, err := store.fileCurrent(zedSourceName, threadsDB, info)
	if err != nil {
		return nil, fmt.Errorf("zed: inspect full report file: %w", err)
	}
	if current {
		if err := store.finishSource(zedSourceName); err != nil {
			return nil, fmt.Errorf("zed: finish full report source: %w", err)
		}
		return &ParseResult{fullReportStored: true, fullReportSource: zedSourceName}, nil
	}
	sink, err := store.beginFile(zedSourceName, threadsDB, info)
	if err != nil {
		return nil, fmt.Errorf("zed: begin full report file: %w", err)
	}
	if _, err := parseZedThreadsDB(threadsDB, sink); err != nil {
		if abortErr := sink.abort(); abortErr != nil {
			return nil, fmt.Errorf("%w; additionally failed to delete partial staged rows: %v", err, abortErr)
		}
		return nil, err
	}
	if err := sink.finish(nil); err != nil {
		if abortErr := sink.abort(); abortErr != nil {
			return nil, fmt.Errorf("zed: finish full report file: %w; additionally failed to delete partial staged rows: %v", err, abortErr)
		}
		return nil, fmt.Errorf("zed: finish full report file: %w", err)
	}
	if err := store.finishSource(zedSourceName); err != nil {
		return nil, fmt.Errorf("zed: finish full report source: %w", err)
	}
	return &ParseResult{fullReportStored: true, fullReportSource: zedSourceName}, nil
}

func parseZedThreadsDB(threadsDB string, sink fullReportFileSink) (*ParseResult, error) {
	db, err := sql.Open(sqliteDriver, threadsDB+"?mode=ro")
	if err != nil {
		return &ParseResult{}, fmt.Errorf("zed: open threads db: %w", err)
	}
	defer db.Close()

	// Load sidebar_threads metadata (worktree → project mapping) keyed by
	// session_id (which equals threads.id).
	worktrees := zedLoadWorktreeMap()

	rows, err := db.Query(`
		SELECT id, summary, updated_at, data_type, data,
		       COALESCE(folder_paths, ''), COALESCE(created_at, '')
		FROM threads
	`)
	if err != nil {
		return &ParseResult{}, fmt.Errorf("zed: query threads: %w", err)
	}
	defer rows.Close()

	decoder, err := zstd.NewReader(nil)
	if err != nil {
		return &ParseResult{}, fmt.Errorf("zed: zstd decoder: %w", err)
	}
	defer decoder.Close()

	var entries []TokenEntry
	var events []SessionEvent
	var editLines []EditLineEntry
	var sinkErr error
	emitThread := func(tEntries []TokenEntry, tEvents []SessionEvent, tEdits []EditLineEntry) {
		if sinkErr != nil {
			return
		}
		if sink == nil {
			entries = append(entries, tEntries...)
			events = append(events, tEvents...)
			editLines = append(editLines, tEdits...)
			return
		}
		for _, entry := range tEntries {
			if sinkErr = sink.AddEntry(entry); sinkErr != nil {
				return
			}
		}
		for _, event := range tEvents {
			if sinkErr = sink.AddEvent(event); sinkErr != nil {
				return
			}
		}
		for _, edit := range tEdits {
			if sinkErr = sink.AddEditLine(edit); sinkErr != nil {
				return
			}
		}
	}

	for rows.Next() {
		var row zedThreadRow
		if err := rows.Scan(&row.ID, &row.Summary, &row.UpdatedAt,
			&row.DataType, &row.Data, &row.FolderPaths, &row.CreatedAt); err != nil {
			continue
		}

		tEntries, tEvents, tEdits, err := zedParseThread(row, worktrees, decoder)
		if err != nil {
			return &ParseResult{}, fmt.Errorf("zed: parse thread %s from %s: %w", row.ID, threadsDB, err)
		}
		emitThread(tEntries, tEvents, tEdits)
		if sinkErr != nil {
			return &ParseResult{}, fmt.Errorf("zed: write full report rows: %w", sinkErr)
		}
	}
	if err := rows.Err(); err != nil {
		return &ParseResult{
			Entries:   dedupeTokenEntriesByKey(entries),
			Events:    events,
			EditLines: editLines,
		}, fmt.Errorf("zed: threads rows: %w", err)
	}

	if sink != nil {
		return &ParseResult{fullReportStored: true, fullReportSource: zedSourceName}, nil
	}
	return &ParseResult{
		Entries:   dedupeTokenEntriesByKey(entries),
		Events:    events,
		EditLines: editLines,
	}, nil
}

// zedParseThread decompresses one thread's data blob and converts it into
// TokenEntry records (one per request_token_usage key), session events, and
// EditLineEntry records extracted from write_file / edit_file tool uses.
func zedParseThread(row zedThreadRow, worktrees map[string]string, decoder *zstd.Decoder) ([]TokenEntry, []SessionEvent, []EditLineEntry, error) {
	if len(row.Data) == 0 {
		return nil, nil, nil, nil
	}

	raw, err := zedDecompress(decoder, row.Data)
	if err != nil {
		if errors.Is(err, errFullReportCapacity) {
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
	updatedAt := zedParseTime(row.UpdatedAt)
	createdAt := zedParseTime(row.CreatedAt)
	if createdAt.IsZero() {
		createdAt = updatedAt
	}

	// Per-request token entries. Each request_token_usage key is a stable
	// request UUID, perfect for dedup.
	var entries []TokenEntry
	for reqID, usage := range data.RequestTokenUsage {
		if usage == nil || (usage.InputTokens == 0 && usage.OutputTokens == 0 && usage.CacheReadInputTokens == 0) {
			continue
		}
		entries = append(entries, TokenEntry{
			Source:            zedSourceName,
			Model:             model,
			Project:           project,
			Timestamp:         updatedAt,
			InputTokens:       usage.InputTokens,
			OutputTokens:      usage.OutputTokens,
			CachedInputTokens: usage.CacheReadInputTokens,
			DedupKey:          zedRequestDedupKey(row.ID, reqID, model, usage),
		})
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

	// Extract edit lines from write_file / edit_file tool uses, gated by
	// tool_results.is_error so failed / rejected edits don't inflate the count.
	editLines := zedExtractEditLines(data.Messages, model, project, updatedAt)

	return entries, sessionEvents, editLines, nil
}

// zedExtractEditLines walks a thread's messages array and extracts real
// AI-authored line deltas from write_file / edit_file tool uses. Each edit is
// correlated with its tool_result entry and only counted when the result is
// present and not an error — applied-gating, same discipline as Claude / Codex.
func zedExtractEditLines(messages []json.RawMessage, model, project string, ts time.Time) []EditLineEntry {
	if len(messages) == 0 {
		return nil
	}

	// pending: tool_use.id → EditLineEntry (computed delta, not yet applied-gated)
	pending := make(map[string]EditLineEntry)
	// applied: tool_use.id → success (tool_result present & is_error=false)
	applied := make(map[string]bool)

	for _, rawMsg := range messages {
		var msg zedMessage
		if err := json.Unmarshal(rawMsg, &msg); err != nil {
			continue
		}

		// Agent message: scan content for ToolUse items, record tool_results
		// for applied-gating.
		if msg.Agent != nil {
			for _, rawItem := range msg.Agent.Content {
				var item zedContentItem
				if err := json.Unmarshal(rawItem, &item); err != nil {
					continue
				}
				if item.ToolUse == nil || item.ToolUse.ID == "" {
					continue
				}
				delta, ok := zedToolUseEditLines(item.ToolUse)
				if !ok || (delta.Added == 0 && delta.Deleted == 0) {
					continue
				}
				pending[item.ToolUse.ID] = EditLineEntry{
					Source:    zedSourceName,
					Model:     model,
					Project:   project,
					Timestamp: ts,
					Added:     delta.Added,
					Deleted:   delta.Deleted,
					ToolUseID: item.ToolUse.ID,
				}
			}
			// Record tool_results for applied-gating.
			for id, tr := range msg.Agent.ToolResults {
				if tr == nil {
					continue
				}
				applied[id] = !tr.IsError
			}
		}
	}

	// Return only edits whose tool_result succeeded.
	out := make([]EditLineEntry, 0, len(pending))
	for id, e := range pending {
		if applied[id] {
			out = append(out, e)
		}
	}
	return out
}

// zedToolUseEditLines computes the line delta for a single Zed tool_use.
// Returns ok=false when the tool is not an edit tool or the path is excluded.
func zedToolUseEditLines(tu *zedToolUse) (editLineDelta, bool) {
	if tu == nil || tu.Input == nil {
		return editLineDelta{}, false
	}
	filePath, _ := tu.Input["path"].(string)
	if filePath == "" {
		// write_file v2 may use "file_path" — try both.
		filePath, _ = tu.Input["file_path"].(string)
	}
	if isGeneratedEditPath(filePath) {
		return editLineDelta{}, false
	}

	switch tu.Name {
	case "write_file":
		content, _ := tu.Input["content"].(string)
		a := int64(len(splitLines(content)))
		return capDelta(a, 0), true

	case "edit_file":
		editsRaw, _ := tu.Input["edits"].([]interface{})
		var total editLineDelta
		for _, e := range editsRaw {
			em, _ := e.(map[string]interface{})
			if em == nil {
				continue
			}
			oldS, _ := em["old_text"].(string)
			newS, _ := em["new_text"].(string)
			// Zed may also use old_string/new_string — try both.
			if oldS == "" && newS == "" {
				oldS, _ = em["old_string"].(string)
				newS, _ = em["new_string"].(string)
			}
			a, d := lineDiff(oldS, newS)
			total.Added += a
			total.Deleted += d
		}
		return capDelta(total.Added, total.Deleted), true

	default:
		return editLineDelta{}, false
	}
}

// zedDecompress decompresses a zstd frame using the shared decoder.
func zedDecompress(decoder *zstd.Decoder, compressed []byte) ([]byte, error) {
	maxBytes := zedMaxBlobBytes()
	if int64(len(compressed)) > maxBytes {
		return nil, fmt.Errorf("%w: zed compressed thread blob is %s, limit=%s; rerun with DECADE_COLLECTOR_ZED_MAX_BLOB_BYTES=<bytes> if this file is trusted",
			errFullReportCapacity, formatBytes(int64(len(compressed))), formatBytes(maxBytes))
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
			errFullReportCapacity, formatBytes(maxBytes))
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
			db.Close()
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
		rows.Close()
		db.Close()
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
	fmt.Fprintf(h, "zed|%s|%s|%s|%d|%d|%d",
		threadID, reqID, model, u.InputTokens, u.OutputTokens, u.CacheReadInputTokens)
	return zedSourceName + ":" + hex.EncodeToString(h.Sum(nil)[:16])
}
