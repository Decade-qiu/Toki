package agents

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func ompSessionsDir(home string) string {
	return filepath.Join(home, ".omp", "agent", "sessions")
}

func ParseOMPWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	sessionsDir := ompSessionsDir(home)
	if !fileExists(sessionsDir) {
		return &ParseResult{}, nil
	}
	if opts.FullReportStore != nil && opts.FullScan {
		files := make([]scanFile, 0)
		for _, filePath := range findJsonlFiles(sessionsDir) {
			path := filePath
			files = append(files, scanFile{
				Path: path,
				Parse: func() (*ParseResult, error) {
					return parseOMPJSONLFile(path, sessionsDir)
				},
				ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
					return nil, parseOMPJSONLFileToSink(path, sessionsDir, sink)
				},
			})
		}
		return parseSourceFilesToFullReportStore("omp", files, opts)
	}

	var entries []TokenEntry
	var events []SessionEvent

	for _, filePath := range findJsonlFiles(sessionsDir) {
		result, err := parseOMPJSONLFile(filePath, sessionsDir)
		if err != nil {
			continue // Skip files that can't be parsed
		}

		entries = append(entries, result.Entries...)
		events = append(events, result.Events...)
	}

	return &ParseResult{
		Entries: entries,
		Events:  events,
	}, nil
}

type ompLogEntry struct {
	Type      string      `json:"type"`
	ID        string      `json:"id"`
	ParentID  *string     `json:"parentId"`
	Timestamp string      `json:"timestamp"`
	CWD       string      `json:"cwd"`
	Message   *ompMessage `json:"message"`
}

type ompMessage struct {
	Role      string                 `json:"role"`
	Model     string                 `json:"model"`
	Provider  string                 `json:"provider"`
	API       string                 `json:"api"`
	Timestamp interface{}            `json:"timestamp"`
	Usage     map[string]interface{} `json:"usage"`
	Synthetic bool                   `json:"synthetic"`
}

func parseOMPJSONLFile(path, sessionsDir string) (*ParseResult, error) {
	var entries []TokenEntry
	var events []SessionEvent
	err := parseOMPJSONLFileWithEmit(path, sessionsDir, func(entry TokenEntry) error {
		entries = append(entries, entry)
		return nil
	}, func(event SessionEvent) error {
		events = append(events, event)
		return nil
	})
	return &ParseResult{Entries: entries, Events: events}, err
}

func parseOMPJSONLFileToSink(path, sessionsDir string, sink fullReportFileSink) error {
	return parseOMPJSONLFileWithEmit(path, sessionsDir, sink.AddEntry, sink.AddEvent)
}

func parseOMPJSONLFileWithEmit(path, sessionsDir string, emitEntry func(TokenEntry) error, emitEvent func(SessionEvent) error) error {
	sessionID := path
	project := ompProjectFromSessionPath(path, sessionsDir)
	var emitErr error

	err := forEachJSONLLine(path, func(line []byte) {
		if emitErr != nil {
			return
		}
		var obj ompLogEntry
		if json.Unmarshal(line, &obj) != nil {
			return
		}

		if obj.Type == "session" {
			if obj.ID != "" {
				sessionID = obj.ID
			}
			if p := projectNameFromCWD(obj.CWD); p != "" {
				project = p
			}
			return
		}

		if obj.Type != "message" || obj.Message == nil {
			return
		}
		ts, ok := parseOMPTimestamp(obj.Timestamp, nil)
		if !ok {
			return
		}

		switch obj.Message.Role {
		case "user":
			emitErr = emitEvent(SessionEvent{
				SessionID: sessionID,
				Source:    "omp",
				Project:   project,
				Timestamp: ts,
				Role:      "user",
				Synthetic: obj.Message.Synthetic,
				EventID:   obj.ID,
			})
		case "assistant":
			if err := emitEvent(SessionEvent{
				SessionID:          sessionID,
				Source:             "omp",
				Project:            project,
				Timestamp:          ts,
				Role:               "assistant",
				EventID:            obj.ID,
				AutonomousActivity: true,
			}); err != nil {
				emitErr = err
				return
			}

			if entry, ok := ompTokenEntry(obj, ts, project); ok {
				emitErr = emitEntry(entry)
			}
		}
	})
	if err != nil {
		return err
	}
	return emitErr
}

func ompTokenEntry(obj ompLogEntry, fallbackTimestamp time.Time, project string) (TokenEntry, bool) {
	msg := obj.Message
	if msg == nil || len(msg.Usage) == 0 {
		return TokenEntry{}, false
	}

	model := strings.TrimSpace(msg.Model)
	if model == "" {
		model = "unknown"
	}

	ts := fallbackTimestamp
	if parsed, ok := parseOMPTimestamp("", msg.Timestamp); ok {
		ts = parsed
	}

	input := max(0, jsonInt64(msg.Usage, "input"))
	outputRaw := max(0, jsonInt64(msg.Usage, "output"))
	cacheRead := max(0, jsonInt64(msg.Usage, "cacheRead"))
	cacheWrite := max(0, jsonInt64(msg.Usage, "cacheWrite"))
	reasoning := max(0, jsonInt64(msg.Usage, "reasoningTokens"))
	if reasoning > outputRaw {
		reasoning = outputRaw
	}
	output := max(0, outputRaw-reasoning)

	return TokenEntry{
		Source:                   "omp",
		Model:                    model,
		Project:                  project,
		Timestamp:                ts,
		InputTokens:              input,
		OutputTokens:             output,
		CachedInputTokens:        cacheRead,
		CacheCreationInputTokens: cacheWrite,
		ReasoningOutputTokens:    reasoning,
		DedupKey: contentDedupKey(
			"omp", ts, model,
			input, output, cacheRead, reasoning,
			formatInt(cacheWrite), obj.ID, strings.TrimSpace(msg.Provider), strings.TrimSpace(msg.API),
		),
	}, true
}

func parseOMPTimestamp(ts string, raw interface{}) (time.Time, bool) {
	if strings.TrimSpace(ts) != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, ts); err == nil {
			return parsed, true
		}
	}
	switch v := raw.(type) {
	case float64:
		if v > 0 {
			return time.UnixMilli(int64(v)), true
		}
	case int64:
		if v > 0 {
			return time.UnixMilli(v), true
		}
	case json.Number:
		if ms, err := v.Int64(); err == nil && ms > 0 {
			return time.UnixMilli(ms), true
		}
	case string:
		if parsed, err := time.Parse(time.RFC3339Nano, v); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func ompProjectFromSessionPath(path, sessionsDir string) string {
	rel, err := filepath.Rel(sessionsDir, path)
	if err != nil {
		return "unknown"
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) == 0 {
		return "unknown"
	}
	folder := parts[0]
	decoded := strings.ReplaceAll(strings.TrimPrefix(folder, "--"), "--", "/")
	if decoded != "" {
		decoded = "/" + decoded
	}
	if p := projectNameFromCWD(decoded); p != "" {
		return p
	}
	return "unknown"
}

func projectNameFromCWD(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return ""
	}
	base := filepath.Base(filepath.Clean(cwd))
	if base == "." || base == string(filepath.Separator) || base == "" {
		return ""
	}
	return base
}
