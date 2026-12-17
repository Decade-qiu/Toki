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
		return parseSourceFilesToFullReportStore("cursor-workspaces", files, opts)
	}
	return &ParseResult{Entries: allEntries, Events: allEvents}, nil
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

// mergeCursorResults combines CSV-based entries with workspace-based entries,
// preferring workspace data when both have entries for the same time period
// (since workspace data has finer granularity).
func mergeCursorResults(csvResult, wsResult *ParseResult) *ParseResult {
	merged := &ParseResult{}
	merged.Entries = append(merged.Entries, csvResult.Entries...)
	merged.Events = append(merged.Events, wsResult.Events...)

	// Workspace entries provide session-level data that CSV doesn't have.
	// We add workspace token entries only if they aren't already covered by CSV.
	type dedup struct {
		model  string
		bucket string
	}
	seen := make(map[dedup]bool)
	for _, e := range csvResult.Entries {
		k := dedup{e.Model, RoundToHalfHour(e.Timestamp).UTC().Format(time.RFC3339)}
		seen[k] = true
	}
	for _, e := range wsResult.Entries {
		k := dedup{e.Model, RoundToHalfHour(e.Timestamp).UTC().Format(time.RFC3339)}
		if !seen[k] {
			merged.Entries = append(merged.Entries, e)
			seen[k] = true
		}
	}

	// Final DedupKey-based pass: catches duplicates that survive the bucket
	// heuristic above (e.g. two fork-copied workspace rows with the same
	// content fingerprint, or repeated CSV export ingests).
	merged.Entries = dedupeTokenEntriesByKey(merged.Entries)

	return merged
}
