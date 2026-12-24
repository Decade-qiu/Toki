package agents

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func openCodeLegacyMessageScanFiles(storageDir, defaultSource string, sessionOverrides map[string]bool) []scanFile {
	var files []scanFile
	sessionDirs, _ := os.ReadDir(storageDir)
	for _, sess := range sessionDirs {
		if !sess.IsDir() {
			continue
		}
		sessionID := sess.Name()
		msgDir := filepath.Join(storageDir, sessionID)
		msgFiles, _ := os.ReadDir(msgDir)
		for _, f := range msgFiles {
			if !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			path := filepath.Join(msgDir, f.Name())
			sid := sessionID
			files = append(files, scanFile{
				Path: path,
				Parse: func() (*ParseResult, error) {
					entries, events := parseOpenCodeMessageFileWithSource(path, sid, defaultSource, sessionOverrides)
					return &ParseResult{Entries: entries, Events: events}, nil
				},
			})
		}
	}
	return files
}

func parseOpenCodeLegacyDB(db *sql.DB, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent, error) {
	// Legacy OpenCode stores messages with token usage in a messages table.
	// Schema: id, session_id, role, model_id, provider_id, tokens JSON, created_at.
	rows, err := db.Query(`
		SELECT
			COALESCE(id, ''),
			COALESCE(session_id, ''),
			COALESCE(role, ''),
			COALESCE(model_id, ''),
			COALESCE(tokens, '{}'),
			COALESCE(created_at, 0)
		FROM messages
		WHERE role = 'assistant' AND tokens IS NOT NULL AND tokens != '{}'
	`)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()

	var entries []TokenEntry
	var events []SessionEvent

	for rows.Next() {
		var messageID, sessionID, role, modelID, tokensJSON string
		var createdAt int64

		if rows.Scan(&messageID, &sessionID, &role, &modelID, &tokensJSON, &createdAt) != nil {
			continue
		}

		if createdAt == 0 || modelID == "" {
			continue
		}

		ts := openCodeUnixTime(createdAt)
		var tokens openCodeTokens
		if json.Unmarshal([]byte(tokensJSON), &tokens) != nil {
			continue
		}

		source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
		events = append(events, SessionEvent{
			SessionID: sessionID,
			Source:    source,
			Project:   "unknown",
			Timestamp: ts,
			Role:      role,
		})

		if entry, ok := openCodeTokenEntry(source, tokens, modelID, "unknown", ts, messageID); ok {
			entries = append(entries, entry)
		}
	}

	// Also get user messages for session tracking
	userRows, err := db.Query(`
		SELECT COALESCE(session_id, ''), COALESCE(created_at, 0)
		FROM messages WHERE role = 'user' AND created_at > 0
	`)
	if err == nil {
		defer func() { _ = userRows.Close() }()
		for userRows.Next() {
			var sessionID string
			var createdAt int64
			if userRows.Scan(&sessionID, &createdAt) != nil {
				continue
			}
			source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)
			events = append(events, SessionEvent{
				SessionID: sessionID,
				Source:    source,
				Project:   "unknown",
				Timestamp: openCodeUnixTime(createdAt),
				Role:      "user",
			})
		}
	}

	return entries, events, rows.Err()
}

func parseOpenCodeMessageFileWithSource(fp, sessionID, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent) {
	data, err := os.ReadFile(fp)
	if err != nil {
		return nil, nil
	}

	var msg openCodeLegacyMessage

	if json.Unmarshal(data, &msg) != nil {
		return nil, nil
	}

	return openCodeLegacyMessageRecords(msg, sessionID, defaultSource, sessionOverrides)
}

type openCodeLegacyMessage struct {
	ID         string          `json:"id"`
	Role       string          `json:"role"`
	ModelID    string          `json:"modelID"`
	ProviderID string          `json:"providerID"`
	Tokens     *openCodeTokens `json:"tokens"`
	Time       struct {
		Created int64 `json:"created"`
	} `json:"time"`
	Path struct {
		CWD  string `json:"cwd"`
		Root string `json:"root"`
	} `json:"path"`
}

func openCodeLegacyMessageRecords(msg openCodeLegacyMessage, sessionID, defaultSource string, sessionOverrides map[string]bool) ([]TokenEntry, []SessionEvent) {
	if msg.Time.Created == 0 {
		return nil, nil
	}

	ts := openCodeUnixTime(msg.Time.Created)
	project := openCodeProjectName(msg.Path.Root, msg.Path.CWD)
	source := openCodeSourceForSession(sessionID, defaultSource, sessionOverrides)

	role := "assistant"
	if msg.Role == "user" {
		role = "user"
	}

	events := []SessionEvent{{
		SessionID: sessionID,
		Source:    source,
		Project:   project,
		Timestamp: ts,
		Role:      role,
	}}

	if msg.Tokens == nil || role != "assistant" {
		return nil, events
	}

	model := msg.ModelID
	if model == "" {
		model = "unknown"
	}

	entry, ok := openCodeTokenEntry(source, *msg.Tokens, model, project, ts, msg.ID)
	if !ok {
		return nil, events
	}

	return []TokenEntry{entry}, events
}

func openCodeTokenEntry(source string, tokens openCodeTokens, model, project string, ts time.Time, messageID string) (TokenEntry, bool) {
	if source == "" {
		source = openCodeSource
	}
	entry := TokenEntry{
		Source:                   source,
		Model:                    model,
		Project:                  project,
		Timestamp:                ts,
		InputTokens:              max(0, tokens.Input),
		OutputTokens:             max(0, tokens.Output),
		CachedInputTokens:        max(0, tokens.Cache.Read),
		CacheCreationInputTokens: max(0, tokens.Cache.Write),
		ReasoningOutputTokens:    max(0, tokens.Reasoning),
	}
	if messageID != "" {
		entry.DedupKey = source + ":" + messageID
	}
	total := entry.InputTokens + entry.OutputTokens + entry.CachedInputTokens + entry.CacheCreationInputTokens + entry.ReasoningOutputTokens
	return entry, total > 0
}

func openCodeProjectName(paths ...string) string {
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		cleaned := filepath.Clean(p)
		if cleaned == "." || cleaned == string(filepath.Separator) {
			continue
		}
		if base := filepath.Base(cleaned); base != "" && base != "." && base != string(filepath.Separator) {
			return base
		}
	}
	return "unknown"
}

func openCodeSessionModelID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var model struct {
		ID string `json:"id"`
	}
	if json.Unmarshal([]byte(raw), &model) != nil {
		return raw
	}
	return strings.TrimSpace(model.ID)
}

func openCodeSessionTokenTime(createdAt, updatedAt int64) time.Time {
	if updatedAt > 0 {
		return openCodeUnixTime(updatedAt)
	}
	return openCodeUnixTime(createdAt)
}

func openCodeSessionAggregateEvents(source, sessionID, project string, createdAt, updatedAt int64) []SessionEvent {
	if source == "" {
		source = openCodeSource
	}
	if createdAt == 0 && updatedAt == 0 {
		return nil
	}
	if createdAt == 0 {
		createdAt = updatedAt
	}
	if updatedAt == 0 {
		updatedAt = createdAt
	}

	events := []SessionEvent{{
		SessionID: sessionID,
		Source:    source,
		Project:   project,
		Timestamp: openCodeUnixTime(createdAt),
		Role:      "user",
		Synthetic: true,
	}}
	if updatedAt != createdAt {
		events = append(events, SessionEvent{
			SessionID: sessionID,
			Source:    source,
			Project:   project,
			Timestamp: openCodeUnixTime(updatedAt),
			Role:      "assistant",
		})
	}
	return events
}

func openCodeColumnExists(db *sql.DB, table, column string) bool {
	validTables := map[string]bool{"session": true, "message": true, "part": true, "tool_result": true}
	if !validTables[table] {
		return false
	}
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var cid int
		var name, dtype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if rows.Scan(&cid, &name, &dtype, &notnull, &dflt, &pk) != nil {
			continue
		}
		if name == column {
			return true
		}
	}
	return false
}

func openCodeIsMissingSQLiteSchemaError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") || strings.Contains(msg, "no such column")
}

func openCodeUnixTime(value int64) time.Time {
	if value > 1e12 {
		return time.UnixMilli(value).UTC()
	}
	return time.Unix(value, 0).UTC()
}
