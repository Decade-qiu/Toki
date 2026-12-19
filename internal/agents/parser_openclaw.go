package agents

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ParseOpenClawWithOptions honours the incremental cache options; a file that
// fails to parse is skipped by the per-file cache layer rather than failing
// the whole scan.
func ParseOpenClawWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	sessionFiles := openClawSessionFiles(home)
	if len(sessionFiles) == 0 {
		return &ParseResult{}, nil
	}

	files := make([]scanFile, 0, len(sessionFiles))
	for _, sf := range sessionFiles {
		session := sf
		files = append(files, scanFile{Path: session.path, Parse: func() (*ParseResult, error) {
			return parseOpenClawFile(session.path, session.sessionID, session.agentID)
		}, ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
			return nil, parseOpenClawFileToSinkContext(ctx, session.path, session.sessionID, session.agentID, sink)
		}})
	}

	result, err := parseSourceFilesWithCache("openclaw", files, opts)
	if result != nil {
		// Cross-file dedup: a forked session lives under a new sessionId
		// but reuses upstream message ids (or content fingerprint) which
		// are now stable in DedupKey, so duplicates collapse here.
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
		// Sessions cached per-file by parseSourceFilesWithCache cannot fold
		// fork-copied SessionEvents on their own (each file is processed
		// independently). Re-extract from the combined Events slice so
		// ExtractSessions's (Source, EventID) dedup folds fork-copied
		// pre-fork events into the original session.
		if len(result.Events) > 0 {
			result.Sessions = ExtractSessions(result.Events, "openclaw")
		}
	}
	return result, err
}

type openClawSessionFile struct {
	path      string
	sessionID string
	agentID   string
}

type openClawSessionIndexRecord struct {
	SessionID   string `json:"sessionId"`
	SessionFile string `json:"sessionFile"`
}

func openClawAgentDirs(home string) []string {
	var roots []string
	for _, env := range []string{"DECADE_COLLECTOR_OPENCLAW_DIRS", "OPENCLAW_STATE_DIR", "OPENCLAW_HOME"} {
		if raw := strings.TrimSpace(os.Getenv(env)); raw != "" {
			for _, dir := range parsePathList(raw, nil) {
				if filepath.Base(dir) == "agents" {
					roots = appendPathList(roots, dir)
				} else {
					roots = appendPathList(roots, filepath.Join(dir, "agents"))
				}
			}
		}
	}
	if len(roots) > 0 {
		return roots
	}
	if strings.TrimSpace(home) == "" {
		return nil
	}
	for _, base := range []string{".openclaw", ".clawdbot", ".moltbot"} {
		dir := filepath.Join(home, base, "agents")
		if fileExists(dir) {
			roots = appendPathList(roots, dir)
		}
	}
	return roots
}

func openClawSessionFiles(home string) []openClawSessionFile {
	var out []openClawSessionFile
	seen := map[string]bool{}
	for _, agentsDir := range openClawAgentDirs(home) {
		agents, err := os.ReadDir(agentsDir)
		if err != nil {
			continue
		}
		for _, agent := range agents {
			if !agent.IsDir() {
				continue
			}
			agentID := agent.Name()
			sessionsDir := filepath.Join(agentsDir, agentID, "sessions")
			for _, sf := range openClawIndexedSessionFiles(sessionsDir, agentID) {
				key := openClawPathKey(sf.path)
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, sf)
			}
		}
	}
	return out
}

func openClawIndexedSessionFiles(sessionsDir, agentID string) []openClawSessionFile {
	indexPath := filepath.Join(sessionsDir, "sessions.json")
	data, err := os.ReadFile(indexPath)
	if err != nil {
		return openClawFallbackSessionFiles(sessionsDir, agentID)
	}

	var index map[string]openClawSessionIndexRecord
	if json.Unmarshal(data, &index) != nil {
		return openClawFallbackSessionFiles(sessionsDir, agentID)
	}

	out := make([]openClawSessionFile, 0, len(index))
	for _, record := range index {
		path := record.SessionFile
		if path == "" || !strings.HasSuffix(path, ".jsonl") || !fileExists(path) {
			continue
		}
		sessionID := record.SessionID
		if sessionID == "" {
			sessionID = strings.TrimSuffix(filepath.Base(path), ".jsonl")
		}
		out = append(out, openClawSessionFile{path: path, sessionID: sessionID, agentID: agentID})
	}

	seen := make(map[string]bool, len(out))
	for _, sf := range out {
		seen[openClawPathKey(sf.path)] = true
	}
	for _, sf := range openClawFallbackSessionFiles(sessionsDir, agentID) {
		key := openClawPathKey(sf.path)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, sf)
	}
	return out
}

func openClawFallbackSessionFiles(sessionsDir, agentID string) []openClawSessionFile {
	var out []openClawSessionFile
	for _, path := range findJsonlFiles(sessionsDir) {
		name := filepath.Base(path)
		if strings.Contains(name, ".trajectory.") || strings.Contains(name, ".checkpoint.") {
			continue
		}
		out = append(out, openClawSessionFile{
			path:      path,
			sessionID: strings.TrimSuffix(name, ".jsonl"),
			agentID:   agentID,
		})
	}
	return out
}

func openClawPathKey(path string) string {
	if realPath, err := filepath.EvalSymlinks(path); err == nil {
		return realPath
	}
	return path
}

type openClawLine struct {
	Type      string           `json:"type"`
	ID        string           `json:"id"`
	Timestamp string           `json:"timestamp"`
	Message   *openClawMessage `json:"message"`
}

type openClawMessage struct {
	Role      string                 `json:"role"`
	Provider  string                 `json:"provider"`
	Model     string                 `json:"model"`
	Timestamp interface{}            `json:"timestamp"`
	Usage     map[string]interface{} `json:"usage"`
}

func parseOpenClawFile(path, sessionID, project string) (*ParseResult, error) {
	var entries []TokenEntry
	var events []SessionEvent

	err := parseOpenClawFileWithEmit(path, sessionID, project, func(entry TokenEntry) error {
		entries = append(entries, entry)
		return nil
	}, func(event SessionEvent) error {
		events = append(events, event)
		return nil
	})
	return &ParseResult{Entries: dedupeTokenEntriesByKey(entries), Events: events}, err
}

func parseOpenClawFileToSinkContext(ctx context.Context, path, sessionID, project string, sink fullReportFileSink) error {
	return parseOpenClawFileWithEmitContext(ctx, path, sessionID, project, sink.AddEntry, sink.AddEvent)
}

func parseOpenClawFileWithEmit(path, sessionID, project string, emitEntry func(TokenEntry) error, emitEvent func(SessionEvent) error) error {
	return parseOpenClawFileWithEmitContext(context.Background(), path, sessionID, project, emitEntry, emitEvent)
}

func parseOpenClawFileWithEmitContext(ctx context.Context, path, sessionID, project string, emitEntry func(TokenEntry) error, emitEvent func(SessionEvent) error) error {
	var visitErr error
	err := forEachJSONLLineContext(ctx, path, func(line []byte) {
		if visitErr != nil {
			return
		}
		var obj openClawLine
		if json.Unmarshal(line, &obj) != nil || obj.Type != "message" || obj.Message == nil {
			return
		}

		visitErr = emitOpenClawLine(obj, sessionID, project, emitEntry, emitEvent)
	})
	if err != nil {
		return err
	}
	return visitErr
}

func emitOpenClawLine(obj openClawLine, sessionID, project string, emitEntry func(TokenEntry) error, emitEvent func(SessionEvent) error) error {
	event, hasEvent, entry, hasEntry := openClawLineRecords(obj, sessionID, project)
	if hasEvent {
		if err := emitEvent(event); err != nil {
			return err
		}
	}
	if hasEntry {
		return emitEntry(entry)
	}
	return nil
}

func openClawLineRecords(obj openClawLine, sessionID, project string) (SessionEvent, bool, TokenEntry, bool) {
	ts := parseOpenClawTimestamp(obj.Message.Timestamp, obj.Timestamp)
	if ts.IsZero() {
		return SessionEvent{}, false, TokenEntry{}, false
	}

	role := obj.Message.Role
	var event SessionEvent
	hasEvent := false
	if role == "user" || role == "assistant" {
		event = SessionEvent{
			SessionID: sessionID,
			Source:    "openclaw",
			Project:   project,
			Timestamp: ts,
			Role:      role,
			// obj.ID is the upstream provider's message id; carrying it
			// through lets ExtractSessions collapse fork-copied
			// pre-fork events even though they live under a different
			// sessionID/file, avoiding message-count double-counting on
			// `openclaw fork`.
			EventID: obj.ID,
		}
		hasEvent = true
	}

	if role != "assistant" || obj.Message.Usage == nil {
		return event, hasEvent, TokenEntry{}, false
	}

	input := max(0, jsonInt64(obj.Message.Usage, "input"))
	outputRaw := max(0, jsonInt64(obj.Message.Usage, "output"))
	cacheRead := max(0, jsonInt64(obj.Message.Usage, "cacheRead"))
	cacheWrite := max(0, jsonInt64(obj.Message.Usage, "cacheWrite"))
	reasoning := max(0, jsonInt64(obj.Message.Usage, "reasoning"))
	if reasoning == 0 {
		reasoning = max(0, jsonInt64(obj.Message.Usage, "reasoningTokens"))
	}
	totalReported := max(0, jsonInt64(obj.Message.Usage, "totalTokens"))
	output := outputRaw
	// When output already includes reasoning (Pi/OpenClaw convention where
	// totalTokens == input + output + cacheRead + cacheWrite), split reasoning
	// out so TotalTokens does not double-count it.
	if reasoning > 0 && (totalReported == 0 || input+outputRaw+cacheRead+cacheWrite >= totalReported) {
		if reasoning > outputRaw {
			reasoning = outputRaw
		}
		output = max(0, outputRaw-reasoning)
	}
	if input+output+cacheRead+cacheWrite+reasoning == 0 {
		return event, hasEvent, TokenEntry{}, false
	}

	model := obj.Message.Model
	if model == "" {
		model = "unknown"
	}

	// OpenClaw's `id` comes from the upstream provider's message id and
	// is globally unique. Dropping the sessionID prefix lets fork-copied
	// pre-fork rows collapse with the originals across files.
	dedupKey := ""
	if obj.ID != "" {
		dedupKey = "openclaw:" + obj.ID
	} else {
		dedupKey = contentDedupKey("openclaw", ts, model, input, output, cacheRead, reasoning, formatInt(cacheWrite), role)
	}

	entry := TokenEntry{
		Source:                   "openclaw",
		Model:                    model,
		Project:                  project,
		Timestamp:                ts,
		InputTokens:              input,
		OutputTokens:             output,
		CachedInputTokens:        cacheRead,
		CacheCreationInputTokens: cacheWrite,
		ReasoningOutputTokens:    reasoning,
		DedupKey:                 dedupKey,
	}
	return event, hasEvent, entry, true
}

func parseOpenClawTimestamp(messageTS interface{}, lineTS string) time.Time {
	switch ts := messageTS.(type) {
	case float64:
		if ts > 1e12 {
			return time.UnixMilli(int64(ts)).UTC()
		}
		if ts > 0 {
			return time.Unix(int64(ts), 0).UTC()
		}
	case json.Number:
		if n, err := ts.Int64(); err == nil {
			if n > 1e12 {
				return time.UnixMilli(n).UTC()
			}
			if n > 0 {
				return time.Unix(n, 0).UTC()
			}
		}
	}

	if lineTS != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, lineTS); err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}
