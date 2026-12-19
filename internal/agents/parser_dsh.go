package agents

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DeepSeek Harness (`dsh`) session log parser.
//
// Layout (under $DSH_HOME, default ~/.dsh):
//   - sessions/<slugified-cwd>/<session-id>/session[.v<N>].jsonl[.zstd|.zst|.gz]
//   - storages/session_projcache/sessions/<session-id>.json (fallback when raw
//     session JSONL files are absent)
const dshSource = "deepseek-harness"

func ParseDSHWithOptions(dshDirs []string, opts scanOptions) (*ParseResult, error) {
	if len(dshDirs) == 0 {
		return &ParseResult{}, nil
	}

	var files []scanFile
	coveredSessions := make(map[string]bool)

	for _, root := range dshDirs {
		sessionsDir := filepath.Join(root, "sessions")
		if fileExists(sessionsDir) {
			for _, fp := range findDSHSessionFiles(sessionsDir) {
				path := fp
				sessionID := dshSessionIDFromPath(path)
				project := dshProjectFromSessionPath(path, sessionsDir)
				if sessionID != "" {
					coveredSessions[sessionID] = true
				}
				files = append(files, scanFile{
					Path: path,
					Parse: func() (*ParseResult, error) {
						return parseDSHSessionFile(path, sessionID, project)
					},
					ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
						return nil, parseDSHSessionFileToSinkContext(ctx, path, sessionID, project, sink)
					},
				})
			}
		}

		// Fallback: projection cache JSONs for sessions whose raw JSONL logs
		// are no longer on disk.
		projCacheDir := filepath.Join(root, "storages", "session_projcache", "sessions")
		if fileExists(projCacheDir) {
			entries, err := os.ReadDir(projCacheDir)
			if err == nil {
				for _, entry := range entries {
					if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
						continue
					}
					sessionID := strings.TrimSuffix(entry.Name(), ".json")
					if coveredSessions[sessionID] {
						continue
					}
					path := filepath.Join(projCacheDir, entry.Name())
					sid := sessionID
					files = append(files, scanFile{
						Path: path,
						Parse: func() (*ParseResult, error) {
							return parseDSHProjCacheFile(path, sid)
						},
						ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
							res, err := parseDSHProjCacheFile(path, sid)
							if err != nil {
								return nil, err
							}
							return nil, stageParseResultToFullReportStore(sink, res, dshSource)
						},
					})
				}
			}
		}
	}

	if len(files) == 0 {
		return &ParseResult{}, nil
	}

	result, err := parseSourceFilesWithCache(dshSource, files, opts)
	if result != nil {
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
		if len(result.Events) > 0 {
			result.Sessions = ExtractSessions(result.Events, dshSource)
		}
	}
	return result, err
}

func findDSHSessionFiles(sessionsDir string) []string {
	var out []string
	_ = filepath.Walk(sessionsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if !isJSONLPath(path) {
			return nil
		}
		base := strings.ToLower(filepath.Base(path))
		if strings.HasPrefix(base, "session.") {
			out = append(out, path)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func dshSessionIDFromPath(path string) string {
	dir := filepath.Base(filepath.Dir(path))
	if dir != "" && dir != "." && dir != string(filepath.Separator) {
		return dir
	}
	return trimJSONLSuffix(filepath.Base(path))
}

func dshProjectFromSessionPath(path, sessionsDir string) string {
	rel, err := filepath.Rel(sessionsDir, path)
	if err != nil {
		return "unknown"
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 3 {
		return "unknown"
	}
	slug := strings.TrimSpace(parts[0])
	if slug == "" {
		return "unknown"
	}
	segments := filterEmpty(strings.Split(slug, "-"))
	if len(segments) == 0 {
		return "unknown"
	}
	return segments[len(segments)-1]
}

func parseDSHSessionFile(path, sessionID, project string) (*ParseResult, error) {
	return parseDSHSessionFileContext(context.Background(), path, sessionID, project, nil)
}

func parseDSHSessionFileToSinkContext(ctx context.Context, path, sessionID, project string, sink fullReportFileSink) error {
	_, err := parseDSHSessionFileContext(ctx, path, sessionID, project, sink)
	return err
}

func parseDSHSessionFileContext(ctx context.Context, path, sessionID, project string, sink fullReportFileSink) (*ParseResult, error) {
	if strings.TrimSpace(project) == "" {
		project = "unknown"
	}
	var entries []TokenEntry
	var events []SessionEvent
	var emitErr error

	emitEntry := func(entry TokenEntry) {
		if emitErr != nil {
			return
		}
		if sink != nil {
			emitErr = sink.AddEntry(entry)
			return
		}
		entries = append(entries, entry)
	}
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

	fallbackTS := copilotFallbackTimestamp(path)
	sessionModel := ""
	lineNo := 0

	err := forEachJSONLLineContext(ctx, path, func(line []byte) {
		if emitErr != nil {
			return
		}
		lineNo++
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return
		}
		recType := strings.TrimSpace(jsonString(obj, "type"))
		data, _ := obj["data"].(map[string]interface{})

		if recType == "session" {
			if sid := strings.TrimSpace(jsonString(obj, "id")); sid != "" {
				sessionID = sid
			} else if sid := strings.TrimSpace(jsonString(data, "id")); sid != "" {
				sessionID = sid
			}
			for _, cwd := range []string{jsonString(obj, "cwd"), jsonString(data, "cwd")} {
				if p := projectNameFromCWD(cwd); p != "" {
					project = p
					break
				}
			}
			if m := strings.TrimSpace(jsonString(obj, "model")); m != "" {
				sessionModel = m
			} else if m := strings.TrimSpace(jsonString(data, "model")); m != "" {
				sessionModel = m
			}
			return
		}

		// Update project if a later event carries cwd.
		if cwd := strings.TrimSpace(jsonString(obj, "cwd")); cwd != "" {
			if p := projectNameFromCWD(cwd); p != "" {
				project = p
			}
		} else if cwd := strings.TrimSpace(jsonString(data, "cwd")); cwd != "" {
			if p := projectNameFromCWD(cwd); p != "" {
				project = p
			}
		}

		// Ignore retry boundary markers for usage emission; retried attempts
		// either carry their own sequence/message usage or collapse by DedupKey.
		if recType == "llm/retry-started" {
			return
		}

		ts := dshTimestamp(obj["timestamp"])
		if ts.IsZero() && data != nil {
			ts = dshTimestamp(data["timestamp"])
		}
		if ts.IsZero() {
			ts = fallbackTS
		}

		var msgObj map[string]interface{}
		if data != nil {
			msgObj, _ = data["message"].(map[string]interface{})
		}
		if msgObj == nil {
			msgObj, _ = obj["message"].(map[string]interface{})
		}

		role := ""
		switch recType {
		case "user/message", "user":
			role = "user"
		case "assistant/message", "assistant":
			role = "assistant"
		default:
			if msgObj != nil {
				switch strings.ToLower(strings.TrimSpace(jsonString(msgObj, "role"))) {
				case "user":
					role = "user"
				case "assistant":
					role = "assistant"
				}
			}
		}

		seq := jsonInt64(obj, "sequence")
		if seq == 0 && data != nil {
			seq = jsonInt64(data, "sequence")
		}
		recID := strings.TrimSpace(jsonString(obj, "id"))
		if recID == "" && data != nil {
			recID = strings.TrimSpace(jsonString(data, "id"))
		}
		if recID == "" && msgObj != nil {
			recID = strings.TrimSpace(jsonString(msgObj, "id"))
		}

		if role == "user" || role == "assistant" {
			eventID := recID
			if eventID == "" && seq > 0 {
				eventID = dshSource + ":" + sessionID + ":seq:" + strconv.FormatInt(seq, 10)
			}
			emitEvent(SessionEvent{
				SessionID:          sessionID,
				Source:             dshSource,
				Project:            project,
				Timestamp:          ts,
				Role:               role,
				EventID:            eventID,
				AutonomousActivity: role == "assistant",
			})
		}

		if role == "user" {
			return
		}

		usage := dshExtractUsageMap(obj, data, msgObj)
		if usage == nil {
			return
		}

		model := dshExtractModel(obj, data, msgObj, usage, sessionModel)
		in, out, cacheRead, cacheWrite, reasoning, ok := dshNormalizeUsage(usage)
		if !ok {
			return
		}

		dedupKey := ""
		switch {
		case seq > 0:
			dedupKey = dshSource + ":" + sessionID + ":seq:" + strconv.FormatInt(seq, 10)
		case recID != "":
			dedupKey = dshSource + ":msg:" + recID
		default:
			dedupKey = contentDedupKey(dshSource, ts, model, in, out, cacheRead, reasoning, formatInt(cacheWrite), sessionID, strconv.Itoa(lineNo))
		}

		emitEntry(TokenEntry{
			Source:                   dshSource,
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
	})
	if err != nil {
		return nil, err
	}
	if emitErr != nil {
		return nil, emitErr
	}
	if sink != nil {
		return &ParseResult{fullReportStored: true, fullReportSource: dshSource}, nil
	}
	return &ParseResult{Entries: dedupeTokenEntriesByKey(entries), Events: events}, nil
}

func dshExtractUsageMap(obj, data, msgObj map[string]interface{}) map[string]interface{} {
	if data != nil {
		if u, ok := data["usage"].(map[string]interface{}); ok && len(u) > 0 {
			return u
		}
	}
	if u, ok := obj["usage"].(map[string]interface{}); ok && len(u) > 0 {
		return u
	}
	if msgObj != nil {
		if u, ok := msgObj["usage"].(map[string]interface{}); ok && len(u) > 0 {
			return u
		}
	}
	return nil
}

func dshExtractModel(obj, data, msgObj, usage map[string]interface{}, fallback string) string {
	candidates := []string{
		jsonString(obj, "servedModel"),
		jsonString(obj, "served_model"),
		jsonString(data, "servedModel"),
		jsonString(data, "served_model"),
		jsonString(msgObj, "servedModel"),
		jsonString(msgObj, "model"),
		jsonString(data, "model"),
		jsonString(obj, "model"),
		jsonString(usage, "model"),
		fallback,
	}
	for _, c := range candidates {
		if m := strings.TrimSpace(c); m != "" {
			return m
		}
	}
	return "unknown"
}

// dshNormalizeUsage converts DeepSeek Harness TokenUsage into Toki's disjoint
// token buckets:
//   - uncachedInputTokens, cacheReadTokens, cacheWriteTokens are disjoint.
//   - reasoningTokens is a subset of outputTokens (do not double-count).
func dshNormalizeUsage(usage map[string]interface{}) (in, out, cacheRead, cacheWrite, reasoning int64, ok bool) {
	if usage == nil {
		return 0, 0, 0, 0, 0, false
	}
	uncached, hasUncached := dshOptionalInt64(usage, "uncachedInputTokens", "uncached_input_tokens")
	inputRaw := max(0, jsonInt64(usage, "inputTokens")+jsonInt64(usage, "input_tokens")+jsonInt64(usage, "prompt_tokens"))
	cacheRead = max(0, jsonInt64(usage, "cacheReadTokens")+jsonInt64(usage, "cache_read_tokens")+jsonInt64(usage, "cache_read_input_tokens"))
	cacheWrite = max(0, jsonInt64(usage, "cacheWriteTokens")+jsonInt64(usage, "cache_write_tokens")+jsonInt64(usage, "cache_creation_input_tokens"))
	outputRaw := max(0, jsonInt64(usage, "outputTokens")+jsonInt64(usage, "output_tokens")+jsonInt64(usage, "completion_tokens"))
	reasoning = max(0, jsonInt64(usage, "reasoningTokens")+jsonInt64(usage, "reasoning_tokens")+jsonInt64(usage, "reasoning_output_tokens"))
	totalReported := max(0, jsonInt64(usage, "totalTokens")+jsonInt64(usage, "total_tokens"))

	reasoning = minNonNegative(outputRaw, reasoning)
	out = max(0, outputRaw-reasoning)

	if hasUncached {
		in = max(0, uncached)
	} else {
		inclusiveIn := max(0, inputRaw-cacheRead-cacheWrite)
		in = inclusiveIn
		if totalReported > 0 && inputRaw > 0 {
			disjointTotal := inputRaw + cacheRead + cacheWrite + outputRaw
			inclusiveTotal := inclusiveIn + cacheRead + cacheWrite + outputRaw
			if dshAbsDiff(disjointTotal, totalReported) < dshAbsDiff(inclusiveTotal, totalReported) {
				in = inputRaw
			}
		}
	}

	if in+out+cacheRead+cacheWrite+reasoning == 0 {
		return 0, 0, 0, 0, 0, false
	}
	return in, out, cacheRead, cacheWrite, reasoning, true
}

func dshOptionalInt64(m map[string]interface{}, keys ...string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	for _, key := range keys {
		if _, exists := m[key]; exists {
			return jsonInt64(m, key), true
		}
	}
	return 0, false
}

func dshAbsDiff(a, b int64) int64 {
	if a >= b {
		return a - b
	}
	return b - a
}

func dshTimestamp(v interface{}) time.Time {
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return time.Time{}
		}
		if parsed, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return parsed.UTC()
		}
		if parsed, err := time.Parse("2006-01-02T15:04:05.000Z", s); err == nil {
			return parsed.UTC()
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
			return dshTimestamp(n)
		}
	}
	return time.Time{}
}

// parseDSHProjCacheFile parses $DSH_HOME/storages/session_projcache/sessions/<id>.json
// as a fallback when the raw session JSONL has been pruned.
func parseDSHProjCacheFile(path, sessionID string) (*ParseResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		SessionID string      `json:"sessionId"`
		CWD       string      `json:"cwd"`
		Model     string      `json:"model"`
		UpdatedAt interface{} `json:"updatedAt"`
		CreatedAt interface{} `json:"createdAt"`
		Rows      struct {
			TokenUsage struct {
				Totals  map[string]interface{}            `json:"totals"`
				ByModel map[string]map[string]interface{} `json:"byModel"`
			} `json:"tokenUsage"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return &ParseResult{}, nil
	}
	if strings.TrimSpace(doc.SessionID) != "" {
		sessionID = strings.TrimSpace(doc.SessionID)
	}
	project := projectNameFromCWD(doc.CWD)
	if project == "" {
		project = "unknown"
	}
	ts := dshTimestamp(doc.UpdatedAt)
	if ts.IsZero() {
		ts = dshTimestamp(doc.CreatedAt)
	}
	if ts.IsZero() {
		ts = copilotFallbackTimestamp(path)
	}

	var entries []TokenEntry
	if len(doc.Rows.TokenUsage.ByModel) > 0 {
		models := make([]string, 0, len(doc.Rows.TokenUsage.ByModel))
		for m := range doc.Rows.TokenUsage.ByModel {
			models = append(models, m)
		}
		sort.Strings(models)
		for _, m := range models {
			in, out, cacheRead, cacheWrite, reasoning, ok := dshNormalizeUsage(doc.Rows.TokenUsage.ByModel[m])
			if !ok {
				continue
			}
			model := strings.TrimSpace(m)
			if model == "" {
				model = "unknown"
			}
			entries = append(entries, TokenEntry{
				Source:                   dshSource,
				Model:                    model,
				Project:                  project,
				Timestamp:                ts,
				InputTokens:              in,
				OutputTokens:             out,
				CachedInputTokens:        cacheRead,
				CacheCreationInputTokens: cacheWrite,
				ReasoningOutputTokens:    reasoning,
				DedupKey:                 dshSource + ":projcache:" + sessionID + ":" + model,
			})
		}
	} else if len(doc.Rows.TokenUsage.Totals) > 0 {
		in, out, cacheRead, cacheWrite, reasoning, ok := dshNormalizeUsage(doc.Rows.TokenUsage.Totals)
		if ok {
			model := strings.TrimSpace(doc.Model)
			if model == "" {
				model = "unknown"
			}
			entries = append(entries, TokenEntry{
				Source:                   dshSource,
				Model:                    model,
				Project:                  project,
				Timestamp:                ts,
				InputTokens:              in,
				OutputTokens:             out,
				CachedInputTokens:        cacheRead,
				CacheCreationInputTokens: cacheWrite,
				ReasoningOutputTokens:    reasoning,
				DedupKey:                 dshSource + ":projcache:" + sessionID,
			})
		}
	}
	if len(entries) == 0 {
		return &ParseResult{}, nil
	}
	events := []SessionEvent{{
		SessionID: sessionID,
		Source:    dshSource,
		Project:   project,
		Timestamp: ts,
		Role:      "assistant",
		Synthetic: true,
		EventID:   dshSource + ":projcache:" + sessionID,
	}}
	return &ParseResult{Entries: entries, Events: events}, nil
}
