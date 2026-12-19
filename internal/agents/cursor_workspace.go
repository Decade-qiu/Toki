package agents

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

func ParseCursorWorkspacesWithOptions(stateDBPath string, opts scanOptions) (*ParseResult, error) {
	reader := NewCursorReader(stateDBPath)
	workspaces, err := reader.ListWorkspaces()
	if err != nil {
		return &ParseResult{}, err
	}

	storageBase := filepath.Dir(filepath.Dir(stateDBPath))
	workspaceStorageDir := filepath.Join(storageBase, "workspaceStorage")
	resolvedStorageBase := storageBase
	if resolved, err := filepath.EvalSymlinks(storageBase); err == nil {
		resolvedStorageBase = resolved
	}

	var files []scanFile
	var allEntries []TokenEntry
	var allEvents []SessionEvent

	for _, ws := range workspaces {
		dbPath := filepath.Join(workspaceStorageDir, ws.Hash, "state.vscdb")
		if !fileExists(dbPath) {
			continue
		}
		resolved, err := filepath.EvalSymlinks(dbPath)
		if err != nil || !pathIsWithin(resolved, resolvedStorageBase) {
			continue
		}
		if opts.FullReportStore != nil && opts.FullScan {
			path := dbPath
			projectPath := ws.Path
			files = append(files, scanFile{
				Path: path,
				Parse: func() (*ParseResult, error) {
					entries, events, err := parseWorkspaceDB(path, projectPath)
					return &ParseResult{Entries: entries, Events: events}, err
				},
				ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
					return nil, parseWorkspaceDBToSink(path, projectPath, sink)
				},
			})
			continue
		}

		entries, events, err := parseWorkspaceDB(dbPath, ws.Path)
		if err != nil {
			return &ParseResult{Entries: allEntries, Events: allEvents}, err
		}
		allEntries = append(allEntries, entries...)
		allEvents = append(allEvents, events...)
	}

	if opts.FullReportStore != nil && opts.FullScan {
		if fileExists(stateDBPath) {
			path := stateDBPath
			files = append(files, scanFile{
				Path: path,
				Parse: func() (*ParseResult, error) {
					entries, events, err := parseCursorGlobalDiskKV(path)
					return &ParseResult{Entries: entries, Events: events}, err
				},
				ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
					return nil, parseCursorGlobalDiskKVToSink(path, sink)
				},
			})
		}
		return parseSourceFilesToFullReportStore("cursor-workspaces", files, opts)
	}
	if fileExists(stateDBPath) {
		if kvEntries, kvEvents, err := parseCursorGlobalDiskKV(stateDBPath); err == nil {
			allEntries = append(allEntries, kvEntries...)
			allEvents = append(allEvents, kvEvents...)
		}
	}
	return &ParseResult{Entries: dedupeTokenEntriesByKey(allEntries), Events: allEvents}, nil
}

func pathIsWithin(path, base string) bool {
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != "" && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

func parseWorkspaceDB(dbPath, workspacePath string) ([]TokenEntry, []SessionEvent, error) {
	var entries []TokenEntry
	var events []SessionEvent
	err := parseWorkspaceDBWithVisitors(dbPath, workspacePath, func(entry TokenEntry) {
		entries = append(entries, entry)
	}, func(event SessionEvent) {
		events = append(events, event)
	})
	return entries, events, err
}

func parseWorkspaceDBToSink(dbPath, workspacePath string, sink fullReportFileSink) error {
	var sinkErr error
	err := parseWorkspaceDBWithVisitors(dbPath, workspacePath, func(entry TokenEntry) {
		if sinkErr == nil {
			sinkErr = sink.AddEntry(entry)
		}
	}, func(event SessionEvent) {
		if sinkErr == nil {
			sinkErr = sink.AddEvent(event)
		}
	})
	if err != nil {
		return err
	}
	return sinkErr
}

func parseWorkspaceDBWithVisitors(dbPath, workspacePath string, visitEntry func(TokenEntry), visitEvent func(SessionEvent)) error {
	db, err := sql.Open(sqliteDriver, dbPath+"?mode=ro")
	if err != nil {
		return fmt.Errorf("open cursor workspace db %s: %w", dbPath, err)
	}
	defer db.Close()

	project := filepath.Base(workspacePath)
	if project == "" || project == "." {
		project = "unknown"
	}

	// Try reading AI conversation history from Cursor's chat storage.
	// Cursor stores chat data under various keys; scan for chat-related entries.
	rows, err := db.Query(`
		SELECT key, value FROM ItemTable 
		WHERE key LIKE 'aiChat%' OR key LIKE 'composer%' OR key LIKE 'chat%'
	`)
	if err != nil {
		return fmt.Errorf("query cursor workspace db %s: %w", dbPath, err)
	}
	defer rows.Close()

	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return fmt.Errorf("scan cursor workspace db %s: %w", dbPath, err)
		}

		parseCursorChatValueWithVisitors(key, value, project, visitEntry, visitEvent)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read cursor workspace db %s: %w", dbPath, err)
	}

	return nil
}

func parseCursorChatValueWithVisitors(key, value, project string, visitEntry func(TokenEntry), visitEvent func(SessionEvent)) {
	if value == "" || (value[0] != '{' && value[0] != '[') {
		return
	}

	// Try parsing as a chat session with messages array
	var chatSession struct {
		Messages []struct {
			Role      string                 `json:"role"`
			Model     string                 `json:"model"`
			Timestamp interface{}            `json:"timestamp"`
			Usage     map[string]interface{} `json:"usage"`
		} `json:"messages"`
		SessionID string `json:"sessionId"`
	}

	if json.Unmarshal([]byte(value), &chatSession) == nil && len(chatSession.Messages) > 0 {
		sessionID := chatSession.SessionID
		if sessionID == "" {
			sessionID = key
		}

		for _, msg := range chatSession.Messages {
			ts := parseCursorTimestamp(msg.Timestamp)
			if ts.IsZero() {
				continue
			}

			role := "assistant"
			if msg.Role == "user" {
				role = "user"
			}

			visitEvent(SessionEvent{
				SessionID: sessionID,
				Source:    "cursor",
				Project:   project,
				Timestamp: ts,
				Role:      role,
			})

			if msg.Usage == nil || msg.Role != "assistant" {
				continue
			}

			model := msg.Model
			if model == "" {
				model = "unknown"
			}

			in := jsonInt64(msg.Usage, "input_tokens") + jsonInt64(msg.Usage, "prompt_tokens")
			out := jsonInt64(msg.Usage, "output_tokens") + jsonInt64(msg.Usage, "completion_tokens")
			cached := jsonInt64(msg.Usage, "cache_read_input_tokens") + jsonInt64(msg.Usage, "cached_tokens")

			visitEntry(TokenEntry{
				Source:            "cursor",
				Model:             model,
				Project:           project,
				Timestamp:         ts,
				InputTokens:       in,
				OutputTokens:      out,
				CachedInputTokens: cached,
				// Fork-stable fingerprint: project is included so two unrelated
				// workspaces that happen to share (ts, model, tokens) stay
				// distinct, but sessionID is deliberately excluded so a Cursor
				// chat fork (new sessionId, copied pre-fork messages) folds
				// onto the original.
				DedupKey: contentDedupKey("cursor-ws", ts, model, in, out, cached, 0, project, role),
			})
		}
		return
	}

	// Try parsing as an array of individual exchanges
	var exchanges []struct {
		Role      string                 `json:"role"`
		Model     string                 `json:"model"`
		Timestamp interface{}            `json:"timestamp"`
		Usage     map[string]interface{} `json:"usage"`
	}

	if json.Unmarshal([]byte(value), &exchanges) == nil && len(exchanges) > 0 {
		for _, msg := range exchanges {
			ts := parseCursorTimestamp(msg.Timestamp)
			if ts.IsZero() {
				continue
			}

			role := "assistant"
			if msg.Role == "user" {
				role = "user"
			}

			visitEvent(SessionEvent{
				SessionID: key,
				Source:    "cursor",
				Project:   project,
				Timestamp: ts,
				Role:      role,
			})

			if msg.Usage == nil || msg.Role != "assistant" {
				continue
			}

			model := msg.Model
			if model == "" {
				model = "unknown"
			}

			in := jsonInt64(msg.Usage, "input_tokens") + jsonInt64(msg.Usage, "prompt_tokens")
			out := jsonInt64(msg.Usage, "output_tokens") + jsonInt64(msg.Usage, "completion_tokens")
			cached := jsonInt64(msg.Usage, "cache_read_input_tokens") + jsonInt64(msg.Usage, "cached_tokens")

			visitEntry(TokenEntry{
				Source:            "cursor",
				Model:             model,
				Project:           project,
				Timestamp:         ts,
				InputTokens:       in,
				OutputTokens:      out,
				CachedInputTokens: cached,
				DedupKey:          contentDedupKey("cursor-ws", ts, model, in, out, cached, 0, project, role),
			})
		}
	}
}

func parseCursorTimestamp(v interface{}) time.Time {
	switch t := v.(type) {
	case float64:
		if t > 1e12 {
			return time.UnixMilli(int64(t)).UTC()
		}
		return time.Unix(int64(t), 0).UTC()
	case string:
		if parsed, err := time.Parse(time.RFC3339Nano, t); err == nil {
			return parsed.UTC()
		}
		if parsed, err := time.Parse("2006-01-02T15:04:05.000Z", t); err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}

func parseCursorGlobalDiskKV(dbPath string) ([]TokenEntry, []SessionEvent, error) {
	var entries []TokenEntry
	var events []SessionEvent
	err := parseCursorGlobalDiskKVWithVisitors(dbPath, func(entry TokenEntry) {
		entries = append(entries, entry)
	}, func(event SessionEvent) {
		events = append(events, event)
	})
	return entries, events, err
}

func parseCursorGlobalDiskKVToSink(dbPath string, sink fullReportFileSink) error {
	var sinkErr error
	err := parseCursorGlobalDiskKVWithVisitors(dbPath, func(entry TokenEntry) {
		if sinkErr == nil {
			sinkErr = sink.AddEntry(entry)
		}
	}, func(event SessionEvent) {
		if sinkErr == nil {
			sinkErr = sink.AddEvent(event)
		}
	})
	if err != nil {
		return err
	}
	return sinkErr
}

// parseCursorGlobalDiskKVWithVisitors reads modern Cursor Agent/Composer bubble
// records from globalStorage/state.vscdb's cursorDiskKV table. Local tokenCount
// values are best-effort fallback data when official Cursor CSV export is
// unavailable; missing tables or zero-token bubbles are silently skipped.
func parseCursorGlobalDiskKVWithVisitors(dbPath string, visitEntry func(TokenEntry), visitEvent func(SessionEvent)) error {
	db, err := sql.Open(sqliteDriver, dbPath+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()

	var tableName string
	if err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='cursorDiskKV'`).Scan(&tableName); err != nil {
		return nil
	}

	rows, err := db.Query(`
		SELECT key, value FROM cursorDiskKV
		WHERE key LIKE 'bubbleId:%'
		  AND (value LIKE '%"tokenCount"%' OR value LIKE '%"timingInfo"%' OR value LIKE '%"createdAt"%')
	`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	type cursorBubble struct {
		BubbleID   string      `json:"bubbleId"`
		Type       int         `json:"type"` // 1 = user, 2 = assistant
		CreatedAt  interface{} `json:"createdAt"`
		TimingInfo *struct {
			ClientStartTime interface{} `json:"clientStartTime"`
			ClientEndTime   interface{} `json:"clientEndTime"`
		} `json:"timingInfo"`
		TokenCount *struct {
			InputTokens  int64 `json:"inputTokens"`
			OutputTokens int64 `json:"outputTokens"`
		} `json:"tokenCount"`
		ModelInfo *struct {
			ModelName string `json:"modelName"`
		} `json:"modelInfo"`
		UsageData *struct {
			Model string `json:"model"`
		} `json:"usageData"`
	}

	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			continue
		}
		if len(raw) == 0 || raw[0] != '{' {
			continue
		}
		var b cursorBubble
		if json.Unmarshal(raw, &b) != nil {
			continue
		}
		parts := strings.SplitN(key, ":", 3)
		sessionID := key
		bubbleID := b.BubbleID
		if len(parts) >= 2 && parts[1] != "" {
			sessionID = parts[1]
		}
		if bubbleID == "" && len(parts) == 3 {
			bubbleID = parts[2]
		}

		var ts time.Time
		if b.TimingInfo != nil {
			ts = parseCursorTimestamp(b.TimingInfo.ClientEndTime)
			if ts.IsZero() {
				ts = parseCursorTimestamp(b.TimingInfo.ClientStartTime)
			}
		}
		if ts.IsZero() {
			ts = parseCursorTimestamp(b.CreatedAt)
		}
		if ts.IsZero() {
			continue
		}

		role := "assistant"
		if b.Type == 1 {
			role = "user"
		}
		eventID := ""
		if bubbleID != "" {
			eventID = "cursor-kv:" + bubbleID
		}
		visitEvent(SessionEvent{
			SessionID: sessionID,
			Source:    "cursor",
			Project:   "unknown",
			Timestamp: ts,
			Role:      role,
			EventID:   eventID,
		})

		if b.Type == 1 || b.TokenCount == nil {
			continue
		}
		in := max(0, b.TokenCount.InputTokens)
		out := max(0, b.TokenCount.OutputTokens)
		if in+out == 0 {
			continue
		}
		model := ""
		if b.ModelInfo != nil {
			model = strings.TrimSpace(b.ModelInfo.ModelName)
		}
		if model == "" && b.UsageData != nil {
			model = strings.TrimSpace(b.UsageData.Model)
		}
		if model == "" {
			model = "unknown"
		}
		dedupKey := contentDedupKey("cursor-kv", ts, model, in, out, 0, 0, role)
		if bubbleID != "" {
			dedupKey = "cursor-kv:" + bubbleID
		}
		visitEntry(TokenEntry{
			Source:       "cursor",
			Model:        model,
			Project:      "unknown",
			Timestamp:    ts,
			InputTokens:  in,
			OutputTokens: out,
			DedupKey:     dedupKey,
		})
	}
	return rows.Err()
}

// mergeCursorResults combines CSV-based entries with workspace-based entries.
func mergeCursorResults(csvResult, wsResult *ParseResult) *ParseResult {
	return mergeCursorResultsWithHooks(csvResult, wsResult, nil)
}

// mergeCursorResultsWithHooks combines official Cursor CSV entries with local
// hooks and workspace fallback sources without double-counting:
//   - Official CSV entries are authoritative for billed token totals.
//   - Hooks and workspace entries always contribute SessionEvents, and only
//     contribute TokenEntries for half-hour buckets (or UTC dates, when CSV
//     rows are daily midnight aggregates) not already covered by CSV.
func mergeCursorResultsWithHooks(csvResult, wsResult, hooksResult *ParseResult) *ParseResult {
	merged := &ParseResult{}
	if csvResult != nil {
		merged.Entries = append(merged.Entries, csvResult.Entries...)
	}
	if hooksResult != nil {
		merged.Events = append(merged.Events, hooksResult.Events...)
	}
	if wsResult != nil {
		merged.Events = append(merged.Events, wsResult.Events...)
	}

	coveredHalfHours := make(map[string]bool)
	coveredDays := make(map[string]bool)
	if csvResult != nil {
		for _, e := range csvResult.Entries {
			utc := e.Timestamp.UTC()
			coveredHalfHours[RoundToHalfHour(utc).Format(time.RFC3339)] = true
			// Cursor CSV v1/daily rows parse "YYYY-MM-DD" to midnight UTC; cover
			// the entire UTC date so hourly hooks/ws rows on that day do not double-count.
			if utc.Hour() == 0 && utc.Minute() == 0 && utc.Second() == 0 && utc.Nanosecond() == 0 {
				coveredDays[utc.Format("2006-01-02")] = true
			}
		}
	}

	isCSVCovered := func(ts time.Time) bool {
		utc := ts.UTC()
		return coveredHalfHours[RoundToHalfHour(utc).Format(time.RFC3339)] ||
			coveredDays[utc.Format("2006-01-02")]
	}

	// Prefer hooks over workspace SQLite for uncovered buckets because hooks
	// carry full cache-read/cache-write breakdowns and workspace project names.
	hooksCoveredHalfHours := make(map[string]bool)
	if hooksResult != nil {
		for _, e := range hooksResult.Entries {
			if isCSVCovered(e.Timestamp) {
				continue
			}
			merged.Entries = append(merged.Entries, e)
			hooksCoveredHalfHours[RoundToHalfHour(e.Timestamp.UTC()).Format(time.RFC3339)] = true
		}
	}
	if wsResult != nil {
		for _, e := range wsResult.Entries {
			if isCSVCovered(e.Timestamp) {
				continue
			}
			if hooksCoveredHalfHours[RoundToHalfHour(e.Timestamp.UTC()).Format(time.RFC3339)] {
				continue
			}
			merged.Entries = append(merged.Entries, e)
		}
	}

	merged.Entries = dedupeTokenEntriesByKey(merged.Entries)
	return merged
}
