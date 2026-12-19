package agents

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const piSource = "pi"

func piSessionsDirs(home string) []string {
	var dirs []string
	for _, env := range []string{"PI_CODING_AGENT_DIR", "PI_AGENT_DIR"} {
		if raw := strings.TrimSpace(os.Getenv(env)); raw != "" {
			for _, d := range parsePathList(raw, nil) {
				if filepath.Base(d) == "sessions" {
					dirs = appendPathList(dirs, d)
				} else {
					dirs = appendPathList(dirs, filepath.Join(d, "sessions"))
				}
			}
		}
	}
	if len(dirs) > 0 {
		return dirs
	}
	if strings.TrimSpace(home) != "" {
		return []string{filepath.Join(home, ".pi", "agent", "sessions")}
	}
	return nil
}

func ParsePiWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	var files []scanFile
	for _, sessionsDir := range piSessionsDirs(home) {
		if !fileExists(sessionsDir) {
			continue
		}
		dir := sessionsDir
		for _, filePath := range findJsonlFiles(dir) {
			path := filePath
			files = append(files, scanFile{
				Path: path,
				Parse: func() (*ParseResult, error) {
					return parsePiJSONLFile(path, dir)
				},
				ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
					return nil, parsePiJSONLFileToSink(path, dir, sink)
				},
			})
		}
	}
	if len(files) == 0 {
		return &ParseResult{}, nil
	}

	result, err := parseSourceFilesWithCache(piSource, files, opts)
	if result != nil {
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
	}
	return result, err
}

func parsePiJSONLFile(path, sessionsDir string) (*ParseResult, error) {
	var entries []TokenEntry
	var events []SessionEvent
	err := parsePiJSONLFileWithEmit(path, sessionsDir, func(entry TokenEntry) error {
		entries = append(entries, entry)
		return nil
	}, func(event SessionEvent) error {
		events = append(events, event)
		return nil
	})
	return &ParseResult{Entries: entries, Events: events}, err
}

func parsePiJSONLFileToSink(path, sessionsDir string, sink fullReportFileSink) error {
	return parsePiJSONLFileWithEmit(path, sessionsDir, sink.AddEntry, sink.AddEvent)
}

func parsePiJSONLFileWithEmit(path, sessionsDir string, emitEntry func(TokenEntry) error, emitEvent func(SessionEvent) error) error {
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
				Source:    piSource,
				Project:   project,
				Timestamp: ts,
				Role:      "user",
				Synthetic: obj.Message.Synthetic,
				EventID:   obj.ID,
			})
		case "assistant":
			if err := emitEvent(SessionEvent{
				SessionID:          sessionID,
				Source:             piSource,
				Project:            project,
				Timestamp:          ts,
				Role:               "assistant",
				EventID:            obj.ID,
				AutonomousActivity: true,
			}); err != nil {
				emitErr = err
				return
			}

			if entry, ok := piTokenEntry(obj, ts, project); ok {
				emitErr = emitEntry(entry)
			}
		}
	})
	if err != nil {
		return err
	}
	return emitErr
}

func piTokenEntry(obj ompLogEntry, fallbackTimestamp time.Time, project string) (TokenEntry, bool) {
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
	reasoning := max(0, jsonInt64(msg.Usage, "reasoning"))
	if reasoning == 0 {
		// Tolerate the OMP spelling in case a pi build emits it.
		reasoning = max(0, jsonInt64(msg.Usage, "reasoningTokens"))
	}
	// pi folds reasoning into `output` (totalTokens == input+output+cacheRead+
	// cacheWrite), while the backend adds ReasoningOutputTokens on top, so split
	// them apart to keep the reported total consistent with pi's own accounting.
	if reasoning > outputRaw {
		reasoning = outputRaw
	}
	output := max(0, outputRaw-reasoning)

	return TokenEntry{
		Source:                   piSource,
		Model:                    model,
		Project:                  project,
		Timestamp:                ts,
		InputTokens:              input,
		OutputTokens:             output,
		CachedInputTokens:        cacheRead,
		CacheCreationInputTokens: cacheWrite,
		ReasoningOutputTokens:    reasoning,
		DedupKey: contentDedupKey(
			piSource, ts, model,
			input, output, cacheRead, reasoning,
			formatInt(cacheWrite), obj.ID, strings.TrimSpace(msg.Provider), strings.TrimSpace(msg.API),
		),
	}, true
}
