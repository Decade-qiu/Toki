package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func ampThreadsDirs(home string) []string {
	var dirs []string
	if raw := strings.TrimSpace(os.Getenv("AMP_DATA_DIR")); raw != "" {
		for _, d := range parsePathList(raw, nil) {
			if filepath.Base(d) == "threads" {
				dirs = appendPathList(dirs, d)
			} else {
				dirs = appendPathList(dirs, filepath.Join(d, "threads"))
			}
		}
		return dirs
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		if dir := filepath.Join(xdg, "amp", "threads"); fileExists(dir) {
			dirs = appendPathList(dirs, dir)
		}
	}
	if home != "" {
		if dir := filepath.Join(home, ".local", "share", "amp", "threads"); fileExists(dir) {
			dirs = appendPathList(dirs, dir)
		}
	}
	return dirs
}

func ParseAmpWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	threadsDirs := ampThreadsDirs(home)
	if len(threadsDirs) == 0 {
		return &ParseResult{}, nil
	}

	var files []scanFile
	for _, threadsDir := range threadsDirs {
		dir := threadsDir
		for _, fp := range findAmpThreadFiles(dir) {
			sessionID := strings.TrimSuffix(filepath.Base(fp), filepath.Ext(fp))
			project := extractAmpProject(fp, dir)
			path := fp
			files = append(files, scanFile{Path: path, Parse: func() (*ParseResult, error) {
				return parseAmpFile(path, sessionID, project)
			}, ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				return nil, parseAmpFileToSink(path, sessionID, project, sink)
			}})
		}
	}
	if len(files) == 0 {
		return &ParseResult{}, nil
	}

	result, err := parseSourceFilesWithCache("amp", files, opts)
	if result != nil {
		// Cross-thread dedup: Amp's fork (copying a thread) lives in a new
		// jsonl, but assistant message ids (msg.id / line.id) remain stable;
		// for messages without an upstream id we fall back to a content
		// fingerprint in ampMessageRecords. Either way duplicates collapse.
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
	}
	return result, err
}

func findAmpThreadFiles(dir string) []string {
	var results []string
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		switch filepath.Ext(path) {
		case ".jsonl", ".json":
			results = append(results, path)
		}
		return nil
	})
	return results
}

func parseAmpFile(path, sessionID, project string) (*ParseResult, error) {
	var entries []TokenEntry
	var events []SessionEvent

	err := parseAmpFileWithEmit(path, sessionID, project, func(entry TokenEntry) error {
		entries = append(entries, entry)
		return nil
	}, func(event SessionEvent) error {
		events = append(events, event)
		return nil
	})
	return &ParseResult{Entries: entries, Events: events}, err
}

func parseAmpFileToSink(path, sessionID, project string, sink fullReportFileSink) error {
	return parseAmpFileWithEmit(path, sessionID, project, sink.AddEntry, sink.AddEvent)
}

func parseAmpFileWithEmit(path, sessionID, project string, emitEntry func(TokenEntry) error, emitEvent func(SessionEvent) error) error {
	if filepath.Ext(path) == ".json" {
		return parseAmpThreadJSONWithEmit(path, sessionID, project, emitEntry, emitEvent)
	}

	var visitErr error
	err := forEachJSONLLine(path, func(line []byte) {
		if visitErr != nil {
			return
		}
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return
		}

		ts := ampTimestamp(obj["timestamp"])
		if ts.IsZero() {
			return
		}

		visitErr = emitAmpMessage(obj, ts, sessionID, project, emitEntry, emitEvent)
	})
	if err != nil {
		return err
	}
	return visitErr
}

func parseAmpThreadJSONWithEmit(path, sessionID, project string, emitEntry func(TokenEntry) error, emitEvent func(SessionEvent) error) error {
	fallbackTS, ledgerEntries, err := ampThreadMetaAndLedger(path, sessionID, project)
	if err != nil {
		return err
	}
	hasLedger := len(ledgerEntries) > 0
	for _, entry := range ledgerEntries {
		if err := emitEntry(entry); err != nil {
			return err
		}
	}
	return forEachAmpThreadJSONMessage(path, func(msg map[string]interface{}) error {
		ts := ampMessageTimestamp(msg, fallbackTS)
		if ts.IsZero() {
			return nil
		}
		if hasLedger {
			// usageLedger.events already supplied authoritative token usage;
			// emit only SessionEvents from messages[] to avoid double-counting.
			event, _, _ := ampMessageRecords(msg, ts, sessionID, project)
			return emitEvent(event)
		}
		return emitAmpMessage(msg, ts, sessionID, project, emitEntry, emitEvent)
	})
}

func ampThreadMetaAndLedger(path, sessionID, project string) (time.Time, []TokenEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, nil, err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	dec.UseNumber()
	if err := expectAmpJSONDelim(dec, '{'); err != nil {
		return time.Time{}, nil, err
	}
	var fallback time.Time
	var ledgerRaw struct {
		Events []struct {
			ID        string      `json:"id"`
			Timestamp interface{} `json:"timestamp"`
			Model     string      `json:"model"`
			Tokens    *struct {
				Input         int64 `json:"input"`
				Output        int64 `json:"output"`
				CacheRead     int64 `json:"cacheRead"`
				CacheWrite    int64 `json:"cacheWrite"`
				Reasoning     int64 `json:"reasoning"`
				InputTokens   int64 `json:"inputTokens"`
				OutputTokens  int64 `json:"outputTokens"`
				CacheReadIn   int64 `json:"cacheReadInputTokens"`
				CacheCreateIn int64 `json:"cacheCreationInputTokens"`
			} `json:"tokens"`
		} `json:"events"`
	}
	for dec.More() {
		key, err := ampJSONKey(dec)
		if err != nil {
			return time.Time{}, nil, err
		}
		switch key {
		case "created":
			var raw interface{}
			if err := dec.Decode(&raw); err != nil {
				return time.Time{}, nil, err
			}
			fallback = ampTimestamp(raw)
		case "usageLedger":
			if err := dec.Decode(&ledgerRaw); err != nil {
				return time.Time{}, nil, err
			}
		default:
			if err := skipAmpJSONValue(dec); err != nil {
				return time.Time{}, nil, err
			}
		}
	}
	if err := expectAmpJSONDelim(dec, '}'); err != nil {
		return time.Time{}, nil, err
	}

	var entries []TokenEntry
	for idx, ev := range ledgerRaw.Events {
		if ev.Tokens == nil {
			continue
		}
		in := max(0, ev.Tokens.Input+ev.Tokens.InputTokens)
		outRaw := max(0, ev.Tokens.Output+ev.Tokens.OutputTokens)
		cacheRead := max(0, ev.Tokens.CacheRead+ev.Tokens.CacheReadIn)
		cacheWrite := max(0, ev.Tokens.CacheWrite+ev.Tokens.CacheCreateIn)
		reasoning := max(0, ev.Tokens.Reasoning)
		if reasoning > outRaw {
			reasoning = outRaw
		}
		out := max(0, outRaw-reasoning)
		if in+out+cacheRead+cacheWrite+reasoning == 0 {
			continue
		}
		ts := ampTimestamp(ev.Timestamp)
		if ts.IsZero() {
			ts = fallback
		}
		if ts.IsZero() {
			continue
		}
		model := strings.TrimSpace(ev.Model)
		if model == "" {
			model = "unknown"
		}
		dedupKey := ""
		if strings.TrimSpace(ev.ID) != "" {
			dedupKey = "amp:ledger:" + strings.TrimSpace(ev.ID)
		} else {
			dedupKey = contentDedupKey("amp", ts, model, in, out, cacheRead, reasoning, "ledger", sessionID, strconv.Itoa(idx), formatInt(cacheWrite))
		}
		entries = append(entries, TokenEntry{
			Source:                   "amp",
			Model:                    model,
			Project:                  project,
			Timestamp:                ts,
			InputTokens:              in,
			OutputTokens:             out,
			CachedInputTokens:        cacheRead,
			CacheCreationInputTokens: cacheWrite,
			ReasoningOutputTokens:    reasoning,
			DedupKey:                 dedupKey,
		})
	}
	return fallback, entries, nil
}

func forEachAmpThreadJSONMessage(path string, visit func(map[string]interface{}) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	dec.UseNumber()
	if err := expectAmpJSONDelim(dec, '{'); err != nil {
		return err
	}
	for dec.More() {
		key, err := ampJSONKey(dec)
		if err != nil {
			return err
		}
		if key != "messages" {
			if err := skipAmpJSONValue(dec); err != nil {
				return err
			}
			continue
		}
		if err := expectAmpJSONDelim(dec, '['); err != nil {
			return err
		}
		for dec.More() {
			var msg map[string]interface{}
			if err := dec.Decode(&msg); err != nil {
				return err
			}
			if err := visit(msg); err != nil {
				return err
			}
		}
		if err := expectAmpJSONDelim(dec, ']'); err != nil {
			return err
		}
	}
	return expectAmpJSONDelim(dec, '}')
}

func ampJSONKey(dec *json.Decoder) (string, error) {
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	key, ok := tok.(string)
	if !ok {
		return "", fmt.Errorf("expected JSON object key, got %T", tok)
	}
	return key, nil
}

func expectAmpJSONDelim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	got, ok := tok.(json.Delim)
	if !ok || got != want {
		return fmt.Errorf("expected JSON delimiter %q, got %v", want, tok)
	}
	return nil
}

func skipAmpJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		for dec.More() {
			if _, err := ampJSONKey(dec); err != nil {
				return err
			}
			if err := skipAmpJSONValue(dec); err != nil {
				return err
			}
		}
		return expectAmpJSONDelim(dec, '}')
	case '[':
		for dec.More() {
			if err := skipAmpJSONValue(dec); err != nil {
				return err
			}
		}
		return expectAmpJSONDelim(dec, ']')
	default:
		return nil
	}
}

func emitAmpMessage(obj map[string]interface{}, ts time.Time, sessionID, project string, emitEntry func(TokenEntry) error, emitEvent func(SessionEvent) error) error {
	event, entry, hasEntry := ampMessageRecords(obj, ts, sessionID, project)
	if err := emitEvent(event); err != nil {
		return err
	}
	if hasEntry {
		return emitEntry(entry)
	}
	return nil
}

func ampMessageRecords(obj map[string]interface{}, ts time.Time, sessionID, project string) (SessionEvent, TokenEntry, bool) {
	role, _ := obj["role"].(string)
	msgType, _ := obj["type"].(string)

	eventRole := "assistant"
	if role == "user" || msgType == "user" {
		eventRole = "user"
	}

	event := SessionEvent{
		SessionID: sessionID,
		Source:    "amp",
		Project:   project,
		Timestamp: ts,
		Role:      eventRole,
	}

	if eventRole != "assistant" {
		return event, TokenEntry{}, false
	}

	// Extract usage from various Amp JSON shapes
	var usage map[string]interface{}

	if u, ok := obj["usage"].(map[string]interface{}); ok {
		usage = u
	} else if msg, ok := obj["message"].(map[string]interface{}); ok {
		if u, ok := msg["usage"].(map[string]interface{}); ok {
			usage = u
		}
	}

	if usage == nil {
		return event, TokenEntry{}, false
	}

	model, _ := obj["model"].(string)
	if model == "" {
		if msg, ok := obj["message"].(map[string]interface{}); ok {
			model, _ = msg["model"].(string)
		}
	}
	if model == "" {
		model, _ = usage["model"].(string)
	}
	if model == "" {
		model = "unknown"
	}

	anthropicInput := jsonInt64(usage, "input_tokens")
	openaiPrompt := jsonInt64(usage, "prompt_tokens")
	currentInputTokens := jsonInt64(usage, "inputTokens")
	inputTokens := anthropicInput + openaiPrompt + currentInputTokens
	outputTokens := jsonInt64(usage, "output_tokens") + jsonInt64(usage, "completion_tokens") + jsonInt64(usage, "outputTokens")
	cacheRead := jsonInt64(usage, "cache_read_input_tokens") + jsonInt64(usage, "cached_tokens") + jsonInt64(usage, "cacheReadInputTokens")
	cacheCreation := jsonInt64(usage, "cache_creation_input_tokens") + jsonInt64(usage, "cacheCreationInputTokens")
	reasoning := jsonInt64(usage, "reasoning_tokens") + jsonInt64(usage, "reasoning_output_tokens") + jsonInt64(usage, "reasoningOutputTokens")

	if inputTokens+outputTokens+cacheRead+cacheCreation == 0 {
		return event, TokenEntry{}, false
	}

	// Amp's camelCase `inputTokens` and Anthropic's `input_tokens` already
	// exclude cache_read_input_tokens; OpenAI's `prompt_tokens` includes
	// cached_tokens, so subtract cacheRead only for the prompt_tokens shape.
	var normalizedInput int64
	switch {
	case currentInputTokens > 0:
		normalizedInput = currentInputTokens
	case openaiPrompt > 0:
		normalizedInput = max(0, openaiPrompt-cacheRead)
	default:
		normalizedInput = max(0, anthropicInput)
	}
	if reasoning > outputTokens {
		reasoning = outputTokens
	}
	normalizedOutput := max(0, outputTokens-reasoning)

	// Prefer the upstream message.id (Anthropic msg_01...) so fork-copied
	// threads collapse onto the original. Fall back to obj["id"] (older Amp
	// shape) and finally to a content fingerprint when no id is present.
	msgID := ""
	if msg, ok := obj["message"].(map[string]interface{}); ok {
		msgID, _ = msg["id"].(string)
	}
	if msgID == "" {
		msgID, _ = obj["id"].(string)
	}
	if msgID == "" {
		if v := jsonInt64(obj, "messageId"); v > 0 {
			msgID = sessionID + ":" + strconv.FormatInt(v, 10)
		}
	}
	dedupKey := ""
	if msgID != "" {
		dedupKey = "amp:msg:" + msgID
	} else {
		dedupKey = contentDedupKey("amp", ts, model,
			normalizedInput, normalizedOutput, cacheRead, reasoning,
			eventRole)
	}
	_ = sessionID

	return event, TokenEntry{
		Source:                   "amp",
		Model:                    model,
		Project:                  project,
		Timestamp:                ts,
		InputTokens:              normalizedInput,
		OutputTokens:             normalizedOutput,
		CachedInputTokens:        cacheRead,
		CacheCreationInputTokens: cacheCreation,
		ReasoningOutputTokens:    reasoning,
		DedupKey:                 dedupKey,
	}, true
}

func ampMessageTimestamp(msg map[string]interface{}, fallback time.Time) time.Time {
	for _, key := range []string{"timestamp", "created", "createdAt"} {
		if ts := ampTimestamp(msg[key]); !ts.IsZero() {
			return ts
		}
	}
	if usage, ok := msg["usage"].(map[string]interface{}); ok {
		if ts := ampTimestamp(usage["timestamp"]); !ts.IsZero() {
			return ts
		}
	}
	if nested, ok := msg["message"].(map[string]interface{}); ok {
		for _, key := range []string{"timestamp", "created", "createdAt"} {
			if ts := ampTimestamp(nested[key]); !ts.IsZero() {
				return ts
			}
		}
		if usage, ok := nested["usage"].(map[string]interface{}); ok {
			if ts := ampTimestamp(usage["timestamp"]); !ts.IsZero() {
				return ts
			}
		}
	}
	return fallback
}

func ampTimestamp(v interface{}) time.Time {
	switch t := v.(type) {
	case string:
		if t == "" {
			return time.Time{}
		}
		if ts, err := time.Parse(time.RFC3339Nano, t); err == nil {
			return ts
		}
		if ts, err := time.Parse("2006-01-02T15:04:05.000Z", t); err == nil {
			return ts
		}
	case float64:
		if t > 1e12 {
			return time.UnixMilli(int64(t)).UTC()
		}
		if t > 0 {
			return time.Unix(int64(t), 0).UTC()
		}
	case int64:
		if t > 1e12 {
			return time.UnixMilli(t).UTC()
		}
		if t > 0 {
			return time.Unix(t, 0).UTC()
		}
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return ampTimestamp(n)
		}
	}
	return time.Time{}
}

func extractAmpProject(fp, threadsDir string) string {
	rel, err := filepath.Rel(threadsDir, fp)
	if err != nil {
		return "unknown"
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 {
		return "unknown"
	}
	return parts[0]
}
