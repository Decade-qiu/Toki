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

func ParseAmpWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	threadsDir := filepath.Join(home, ".local", "share", "amp", "threads")
	if !fileExists(threadsDir) {
		return &ParseResult{}, nil
	}

	var files []scanFile
	for _, fp := range findAmpThreadFiles(threadsDir) {
		sessionID := strings.TrimSuffix(filepath.Base(fp), filepath.Ext(fp))
		project := extractAmpProject(fp, threadsDir)
		path := fp
		files = append(files, scanFile{Path: path, Parse: func() (*ParseResult, error) {
			return parseAmpFile(path, sessionID, project)
		}, ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
			return nil, parseAmpFileToSink(path, sessionID, project, sink)
		}})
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
	fallbackTS, err := ampThreadFallbackTimestamp(path)
	if err != nil {
		return err
	}
	return forEachAmpThreadJSONMessage(path, func(msg map[string]interface{}) error {
		ts := ampMessageTimestamp(msg, fallbackTS)
		if ts.IsZero() {
			return nil
		}
		return emitAmpMessage(msg, ts, sessionID, project, emitEntry, emitEvent)
	})
}

func ampThreadFallbackTimestamp(path string) (time.Time, error) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	dec.UseNumber()
	if err := expectAmpJSONDelim(dec, '{'); err != nil {
		return time.Time{}, err
	}
	var fallback time.Time
	for dec.More() {
		key, err := ampJSONKey(dec)
		if err != nil {
			return time.Time{}, err
		}
		if key == "created" {
			var raw interface{}
			if err := dec.Decode(&raw); err != nil {
				return time.Time{}, err
			}
			fallback = ampTimestamp(raw)
			continue
		}
		if err := skipAmpJSONValue(dec); err != nil {
			return time.Time{}, err
		}
	}
	if err := expectAmpJSONDelim(dec, '}'); err != nil {
		return time.Time{}, err
	}
	return fallback, nil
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

	legacyInputTokens := jsonInt64(usage, "input_tokens") + jsonInt64(usage, "prompt_tokens")
	currentInputTokens := jsonInt64(usage, "inputTokens")
	inputTokens := legacyInputTokens + currentInputTokens
	outputTokens := jsonInt64(usage, "output_tokens") + jsonInt64(usage, "completion_tokens") + jsonInt64(usage, "outputTokens")
	cacheRead := jsonInt64(usage, "cache_read_input_tokens") + jsonInt64(usage, "cached_tokens") + jsonInt64(usage, "cacheReadInputTokens")
	cacheCreation := jsonInt64(usage, "cache_creation_input_tokens") + jsonInt64(usage, "cacheCreationInputTokens")
	reasoning := jsonInt64(usage, "reasoning_tokens") + jsonInt64(usage, "reasoning_output_tokens") + jsonInt64(usage, "reasoningOutputTokens")

	if inputTokens+outputTokens+cacheRead+cacheCreation == 0 {
		return event, TokenEntry{}, false
	}

	// Amp's current whole-thread JSON already splits inputTokens from
	// cacheReadInputTokens/cacheCreationInputTokens (totalInputTokens is their
	// sum). The legacy JSONL parser historically treated input_tokens as a total
	// and subtracted cache reads, so preserve that behavior for snake_case rows.
	normalizedInput := currentInputTokens
	if currentInputTokens == 0 {
		normalizedInput = max(0, legacyInputTokens-cacheRead)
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
