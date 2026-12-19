package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func copilotHomes(home string) []string {
	if raw := strings.TrimSpace(os.Getenv("COPILOT_HOME")); raw != "" {
		return parsePathList(raw, nil)
	}
	if strings.TrimSpace(home) == "" {
		return nil
	}
	return []string{filepath.Join(home, ".copilot")}
}

// copilotSessionStateFiles discovers native GitHub Copilot CLI session logs:
//   - Modern (>= v1.0.11): $COPILOT_HOME/session-state/<session-id>/events.jsonl
//   - Legacy (< v1.0.11):  $COPILOT_HOME/session-state/*.jsonl
func copilotSessionStateFiles(home string) []string {
	var files []string
	for _, root := range copilotHomes(home) {
		stateDir := filepath.Join(root, "session-state")
		if !fileExists(stateDir) {
			continue
		}
		entries, err := os.ReadDir(stateDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			full := filepath.Join(stateDir, entry.Name())
			if entry.IsDir() {
				eventsPath := filepath.Join(full, "events.jsonl")
				if fileExists(eventsPath) {
					files = append(files, eventsPath)
				}
				continue
			}
			if isJSONLPath(full) {
				files = append(files, full)
			}
		}
	}
	sort.Strings(files)
	return dedupeStrings(files)
}

// copilotVSCodeDebugLogFiles discovers opt-in VS Code GitHub Copilot Chat agent
// debug logs (<editor>/User/workspaceStorage/*/GitHub.copilot-chat/debug-logs/*/main.jsonl).
func copilotVSCodeDebugLogFiles(home string) []string {
	if strings.TrimSpace(home) == "" {
		return nil
	}
	dirs := currentHostDirectories(home)
	if dirs.ApplicationDataRoot == "" {
		return nil
	}
	var files []string
	for _, appName := range []string{"Code", "Code - Insiders"} {
		wsRoot := filepath.Join(dirs.ApplicationDataRoot, appName, "User", "workspaceStorage")
		if !fileExists(wsRoot) {
			continue
		}
		pattern := filepath.Join(wsRoot, "*", "GitHub.copilot-chat", "debug-logs", "*", "main.jsonl")
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		files = append(files, matches...)
	}
	sort.Strings(files)
	return dedupeStrings(files)
}

type copilotCLIEvent struct {
	ID        string                 `json:"id"`
	Type      string                 `json:"type"`
	Timestamp string                 `json:"timestamp"`
	ParentID  string                 `json:"parentId"`
	Data      map[string]interface{} `json:"data"`
}

func copilotProjectFromWorkspaceYAML(eventsPath string) string {
	yamlPath := filepath.Join(filepath.Dir(eventsPath), "workspace.yaml")
	f, err := os.Open(yamlPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	var cwd, repo string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		if val == "" {
			continue
		}
		switch key {
		case "cwd", "working_directory", "workingDirectory":
			if cwd == "" {
				cwd = val
			}
		case "repository", "repo":
			if repo == "" {
				repo = val
			}
		}
	}
	if p := projectNameFromCWD(cwd); p != "" {
		return p
	}
	if repo != "" {
		parts := strings.Split(strings.TrimSuffix(repo, ".git"), "/")
		if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
			return last
		}
	}
	return ""
}

func copilotCLISessionIDFromPath(path string) string {
	base := filepath.Base(path)
	if base == "events.jsonl" {
		return filepath.Base(filepath.Dir(path))
	}
	return trimJSONLSuffix(base)
}

func parseCopilotCLISessionFile(path string) (*ParseResult, error) {
	return parseCopilotCLISessionFileContext(context.Background(), path, nil)
}

func parseCopilotCLISessionFileToSinkContext(ctx context.Context, path string, sink fullReportFileSink) error {
	_, err := parseCopilotCLISessionFileContext(ctx, path, sink)
	return err
}

func parseCopilotCLISessionFileContext(ctx context.Context, path string, sink fullReportFileSink) (*ParseResult, error) {
	sessionID := copilotCLISessionIDFromPath(path)
	project := copilotProjectFromWorkspaceYAML(path)
	if project == "" {
		project = "unknown"
	}
	sessionModel := ""
	fallbackTS := copilotFallbackTimestamp(path)

	var entries []TokenEntry
	var shutdownFallback []TokenEntry
	var events []SessionEvent
	var emitErr error

	emitEvent := func(ev SessionEvent) {
		if emitErr != nil {
			return
		}
		if sink != nil {
			emitErr = sink.AddEvent(ev)
			return
		}
		events = append(events, ev)
	}

	err := forEachJSONLLineContext(ctx, path, func(line []byte) {
		if emitErr != nil {
			return
		}
		var rec copilotCLIEvent
		if json.Unmarshal(line, &rec) != nil || rec.Type == "" {
			return
		}
		ts := copilotCLITimestamp(rec.Timestamp, fallbackTS)

		switch rec.Type {
		case "session.start":
			if sid := strings.TrimSpace(jsonString(rec.Data, "sessionId")); sid != "" {
				sessionID = sid
			}
			if project == "unknown" {
				if cwd := strings.TrimSpace(jsonString(rec.Data, "cwd")); cwd != "" {
					if p := projectNameFromCWD(cwd); p != "" {
						project = p
					}
				}
			}
			if m := strings.TrimSpace(jsonString(rec.Data, "model")); m != "" {
				sessionModel = m
			}
			if !ts.IsZero() {
				emitEvent(SessionEvent{
					SessionID: sessionID,
					Source:    "copilot",
					Project:   project,
					Timestamp: ts,
					Role:      "user",
					Synthetic: true,
					EventID:   rec.ID,
				})
			}

		case "user.message":
			if !ts.IsZero() {
				emitEvent(SessionEvent{
					SessionID: sessionID,
					Source:    "copilot",
					Project:   project,
					Timestamp: ts,
					Role:      "user",
					EventID:   rec.ID,
				})
			}

		case "assistant.message":
			if !ts.IsZero() {
				emitEvent(SessionEvent{
					SessionID:          sessionID,
					Source:             "copilot",
					Project:            project,
					Timestamp:          ts,
					Role:               "assistant",
					EventID:            rec.ID,
					AutonomousActivity: true,
				})
			}

		case "assistant.usage":
			if rec.Data == nil || ts.IsZero() {
				return
			}
			model := strings.TrimSpace(jsonString(rec.Data, "model"))
			if model == "" {
				model = sessionModel
			}
			if model == "" {
				model = "unknown"
			}
			entry, ok := copilotCLIUsageEntry(rec.Data, rec.ID, sessionID, model, project, ts)
			if !ok {
				return
			}
			entries = append(entries, entry)
			emitEvent(SessionEvent{
				SessionID:          sessionID,
				Source:             "copilot",
				Project:            project,
				Timestamp:          ts,
				Role:               "assistant",
				EventID:            entry.DedupKey,
				AutonomousActivity: true,
			})

		case "session.shutdown":
			if rec.Data == nil || ts.IsZero() {
				return
			}
			shutdownFallback = append(shutdownFallback, copilotCLIShutdownFallbackEntries(rec.Data, sessionID, sessionModel, project, ts)...)
		}
	})
	if err != nil {
		return nil, err
	}
	if emitErr != nil {
		return nil, emitErr
	}

	// Prefer per-call assistant.usage entries; fall back to session.shutdown
	// modelMetrics only when a session logged no assistant.usage rows.
	finalEntries := entries
	if len(finalEntries) == 0 && len(shutdownFallback) > 0 {
		finalEntries = shutdownFallback
	}
	if project != "unknown" {
		for i := range finalEntries {
			if finalEntries[i].Project == "unknown" {
				finalEntries[i].Project = project
			}
		}
	}
	finalEntries = dedupeTokenEntriesByKey(finalEntries)

	if sink != nil {
		for _, entry := range finalEntries {
			if err := sink.AddEntry(entry); err != nil {
				return nil, err
			}
		}
		return &ParseResult{fullReportStored: true, fullReportSource: "copilot"}, nil
	}
	return &ParseResult{Entries: finalEntries, Events: events}, nil
}

// copilotCLIUsageEntry normalizes a GitHub Copilot CLI `assistant.usage` payload.
// Per Copilot CLI / SDK semantics:
//   - inputTokens includes cacheReadTokens and cacheWriteTokens.
//   - outputTokens includes reasoningTokens.
func copilotCLIUsageEntry(data map[string]interface{}, eventID, sessionID, model, project string, ts time.Time) (TokenEntry, bool) {
	inputRaw := max(0, jsonInt64(data, "inputTokens")+jsonInt64(data, "input_tokens"))
	outputRaw := max(0, jsonInt64(data, "outputTokens")+jsonInt64(data, "output_tokens"))
	cacheRead := max(0, jsonInt64(data, "cacheReadTokens")+jsonInt64(data, "cache_read_tokens"))
	cacheWrite := max(0, jsonInt64(data, "cacheWriteTokens")+jsonInt64(data, "cache_write_tokens"))
	reasoning := max(0, jsonInt64(data, "reasoningTokens")+jsonInt64(data, "reasoning_tokens"))

	cacheRead = minNonNegative(inputRaw, cacheRead)
	cacheWrite = minNonNegative(max(0, inputRaw-cacheRead), cacheWrite)
	uncachedInput := max(0, inputRaw-cacheRead-cacheWrite)

	reasoning = minNonNegative(outputRaw, reasoning)
	normalizedOutput := max(0, outputRaw-reasoning)

	if uncachedInput+normalizedOutput+cacheRead+cacheWrite+reasoning == 0 {
		return TokenEntry{}, false
	}

	// Share the `copilot:resp:<id>` namespace with OTel `gen_ai.response.id` so
	// users who also enabled OTel file export never double-count the same API call.
	dedupKey := ""
	if apiCallID := strings.TrimSpace(jsonString(data, "apiCallId")); apiCallID != "" {
		dedupKey = "copilot:resp:" + apiCallID
	} else if id := strings.TrimSpace(eventID); id != "" {
		dedupKey = "copilot:event:" + id
	} else {
		dedupKey = contentDedupKey("copilot", ts, model, uncachedInput, normalizedOutput, cacheRead, reasoning, formatInt(cacheWrite), sessionID)
	}

	return TokenEntry{
		Source:                   "copilot",
		Model:                    model,
		Project:                  project,
		Timestamp:                ts,
		InputTokens:              uncachedInput,
		OutputTokens:             normalizedOutput,
		CachedInputTokens:        cacheRead,
		CacheCreationInputTokens: cacheWrite,
		ReasoningOutputTokens:    reasoning,
		DedupKey:                 dedupKey,
	}, true
}

func copilotCLIShutdownFallbackEntries(data map[string]interface{}, sessionID, defaultModel, project string, ts time.Time) []TokenEntry {
	metrics, ok := data["modelMetrics"].(map[string]interface{})
	if !ok || len(metrics) == 0 {
		return nil
	}
	models := make([]string, 0, len(metrics))
	for model := range metrics {
		models = append(models, model)
	}
	sort.Strings(models)

	var out []TokenEntry
	for _, model := range models {
		metricObj, _ := metrics[model].(map[string]interface{})
		if metricObj == nil {
			continue
		}
		usageObj, _ := metricObj["usage"].(map[string]interface{})
		if usageObj == nil {
			usageObj = metricObj
		}
		resolvedModel := strings.TrimSpace(model)
		if resolvedModel == "" {
			resolvedModel = defaultModel
		}
		if resolvedModel == "" {
			resolvedModel = "unknown"
		}
		entry, ok := copilotCLIUsageEntry(usageObj, "shutdown:"+sessionID+":"+resolvedModel, sessionID, resolvedModel, project, ts)
		if ok {
			out = append(out, entry)
		}
	}
	return out
}

func copilotCLITimestamp(raw string, fallback time.Time) time.Time {
	raw = strings.TrimSpace(raw)
	if raw != "" {
		if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return ts.UTC()
		}
		if ts, err := time.Parse("2006-01-02T15:04:05.000Z", raw); err == nil {
			return ts.UTC()
		}
	}
	return fallback
}

// parseCopilotVSCodeDebugLogFile parses opt-in VS Code GitHub Copilot Chat
// agent debug logs (debug-logs/<sessionId>/main.jsonl).
func parseCopilotVSCodeDebugLogFile(path string) (*ParseResult, error) {
	return parseCopilotVSCodeDebugLogFileContext(context.Background(), path, nil)
}

func parseCopilotVSCodeDebugLogFileToSinkContext(ctx context.Context, path string, sink fullReportFileSink) error {
	_, err := parseCopilotVSCodeDebugLogFileContext(ctx, path, sink)
	return err
}

func parseCopilotVSCodeDebugLogFileContext(ctx context.Context, path string, sink fullReportFileSink) (*ParseResult, error) {
	sessionID := filepath.Base(filepath.Dir(path))
	fallbackTS := copilotFallbackTimestamp(path)
	project := copilotProjectFromVSCodeWorkspace(path)
	if project == "" {
		project = "unknown"
	}

	var entries []TokenEntry
	var events []SessionEvent
	var emitErr error

	err := forEachJSONLLineContext(ctx, path, func(line []byte) {
		if emitErr != nil {
			return
		}
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return
		}
		eventType := strings.ToLower(strings.TrimSpace(jsonString(obj, "type")))
		if eventType != "llm_request" && eventType != "llm_response" && eventType != "usage" {
			return
		}
		usage, _ := obj["usage"].(map[string]interface{})
		if usage == nil {
			if details, ok := obj["details"].(map[string]interface{}); ok {
				if u, ok := details["usage"].(map[string]interface{}); ok {
					usage = u
				} else {
					usage = details
				}
			} else {
				usage = obj
			}
		}

		inputRaw := max(0, jsonInt64(usage, "promptTokens")+jsonInt64(usage, "prompt_tokens")+jsonInt64(usage, "inputTokens")+jsonInt64(usage, "input_tokens"))
		outputRaw := max(0, jsonInt64(usage, "completionTokens")+jsonInt64(usage, "completion_tokens")+jsonInt64(usage, "outputTokens")+jsonInt64(usage, "output_tokens"))
		cacheRead := max(0, jsonInt64(usage, "cachedTokens")+jsonInt64(usage, "cacheReadTokens")+jsonInt64(usage, "cache_read_input_tokens"))
		cacheWrite := max(0, jsonInt64(usage, "cacheWriteTokens")+jsonInt64(usage, "cache_creation_input_tokens"))
		reasoning := max(0, jsonInt64(usage, "reasoningTokens")+jsonInt64(usage, "reasoning_tokens"))

		cacheRead = minNonNegative(inputRaw, cacheRead)
		cacheWrite = minNonNegative(max(0, inputRaw-cacheRead), cacheWrite)
		uncachedInput := max(0, inputRaw-cacheRead-cacheWrite)
		reasoning = minNonNegative(outputRaw, reasoning)
		normalizedOutput := max(0, outputRaw-reasoning)
		if uncachedInput+normalizedOutput+cacheRead+cacheWrite+reasoning == 0 {
			return
		}

		model := strings.TrimSpace(jsonString(obj, "model"))
		if model == "" {
			model = strings.TrimSpace(jsonString(usage, "model"))
		}
		if model == "" {
			model = "unknown"
		}
		ts := copilotTimestampFromRecord(obj)
		if ts.IsZero() {
			ts = fallbackTS
		}

		respID := strings.TrimSpace(jsonString(obj, "responseId"))
		if respID == "" {
			respID = strings.TrimSpace(jsonString(obj, "requestId"))
		}
		dedupKey := ""
		if respID != "" {
			dedupKey = "copilot:resp:" + respID
		} else {
			dedupKey = contentDedupKey("copilot", ts, model, uncachedInput, normalizedOutput, cacheRead, reasoning, "vscode-debug", formatInt(cacheWrite), sessionID)
		}

		entry := TokenEntry{
			Source:                   "copilot",
			Model:                    model,
			Project:                  project,
			Timestamp:                ts,
			InputTokens:              uncachedInput,
			OutputTokens:             normalizedOutput,
			CachedInputTokens:        cacheRead,
			CacheCreationInputTokens: cacheWrite,
			ReasoningOutputTokens:    reasoning,
			DedupKey:                 dedupKey,
		}
		ev := SessionEvent{
			SessionID:          sessionID,
			Source:             "copilot",
			Project:            project,
			Timestamp:          ts,
			Role:               "assistant",
			EventID:            dedupKey,
			AutonomousActivity: true,
		}
		if sink != nil {
			if err := sink.AddEntry(entry); err != nil {
				emitErr = err
				return
			}
			if err := sink.AddEvent(ev); err != nil {
				emitErr = err
				return
			}
		} else {
			entries = append(entries, entry)
			events = append(events, ev)
		}
	})
	if err != nil {
		return nil, err
	}
	if emitErr != nil {
		return nil, emitErr
	}
	if sink != nil {
		return &ParseResult{fullReportStored: true, fullReportSource: "copilot"}, nil
	}
	return &ParseResult{Entries: dedupeTokenEntriesByKey(entries), Events: events}, nil
}

func copilotProjectFromVSCodeWorkspace(debugLogPath string) string {
	// <wsHash>/GitHub.copilot-chat/debug-logs/<sessionId>/main.jsonl
	wsDir := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(debugLogPath))))
	data, err := os.ReadFile(filepath.Join(wsDir, "workspace.json"))
	if err != nil {
		return ""
	}
	var ws struct {
		Folder string `json:"folder"`
	}
	if json.Unmarshal(data, &ws) != nil || strings.TrimSpace(ws.Folder) == "" {
		return ""
	}
	folder := strings.TrimPrefix(strings.TrimSpace(ws.Folder), "file://")
	return projectNameFromCWD(folder)
}
