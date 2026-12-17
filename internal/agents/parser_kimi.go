package agents

import (
	"bufio"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	kimiCodeSource       = "kimi-code"
	kimiCodeDefaultModel = "kimi-code"
)

type kimiMetadata struct {
	WorkDirs []struct {
		Path string `json:"path"`
		Kaos string `json:"kaos"`
	} `json:"work_dirs"`
}

type kimiSessionIndexRecord struct {
	SessionID  string `json:"sessionId"`
	SessionDir string `json:"sessionDir"`
	WorkDir    string `json:"workDir"`
}

type kimiWireRecord struct {
	Timestamp float64 `json:"timestamp"`
	Time      int64   `json:"time"`
	Type      string  `json:"type"`
	Model     string  `json:"model"`
	Usage     *struct {
		InputOther         int64 `json:"inputOther"`
		Output             int64 `json:"output"`
		InputCacheRead     int64 `json:"inputCacheRead"`
		InputCacheCreation int64 `json:"inputCacheCreation"`
	} `json:"usage"`
	Event *struct {
		Type  string `json:"type"`
		Role  string `json:"role"`
		Usage *struct {
			InputOther         int64 `json:"inputOther"`
			Output             int64 `json:"output"`
			InputCacheRead     int64 `json:"inputCacheRead"`
			InputCacheCreation int64 `json:"inputCacheCreation"`
		} `json:"usage"`
	} `json:"event"`
	Message struct {
		Type    string                     `json:"type"`
		Payload map[string]json.RawMessage `json:"payload"`
	} `json:"message"`
}

type kimiTokenUsage struct {
	InputOther         int64 `json:"input_other"`
	Output             int64 `json:"output"`
	InputCacheRead     int64 `json:"input_cache_read"`
	InputCacheCreation int64 `json:"input_cache_creation"`
}

func ParseKimiCodeWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	shareDirs := kimiShareDirs(home)
	if opts.FullReportStore != nil && opts.FullScan {
		return parseKimiCodeToFullReportStore(shareDirs, opts)
	}

	var entries []TokenEntry
	var events []SessionEvent
	for _, shareDir := range shareDirs {
		e, ev := parseKimiCodeShareDir(shareDir)
		entries = append(entries, e...)
		events = append(events, ev...)
	}
	entries = dedupeTokenEntriesByKey(entries)
	return &ParseResult{Entries: entries, Events: events}, nil
}

func parseKimiCodeToFullReportStore(shareDirs []string, opts scanOptions) (*ParseResult, error) {
	var files []scanFile
	for _, shareDir := range shareDirs {
		files = append(files, kimiCodeShareDirScanFiles(shareDir)...)
	}
	if len(files) == 0 {
		if opts.FullReportStore != nil {
			if err := opts.FullReportStore.finishSource(kimiCodeSource); err != nil {
				return nil, err
			}
		}
		return &ParseResult{fullReportStored: true, fullReportSource: kimiCodeSource}, nil
	}
	return parseSourceFilesToFullReportStore(kimiCodeSource, files, opts)
}

func kimiShareDirs(home string) []string {
	if raw := strings.TrimSpace(os.Getenv("KIMI_SHARE_DIR")); raw != "" {
		return parsePathList(raw, nil)
	}
	if strings.TrimSpace(home) == "" {
		return nil
	}
	candidates := []string{
		filepath.Join(home, ".kimi-code"),
		filepath.Join(home, ".kimi"),
	}
	var dirs []string
	for _, dir := range candidates {
		if fileExists(dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func parseKimiCodeShareDir(shareDir string) ([]TokenEntry, []SessionEvent) {
	sessionsRoot := filepath.Join(shareDir, "sessions")
	if !fileExists(sessionsRoot) {
		return nil, nil
	}

	projectLookup := kimiProjectLookup(shareDir)
	wireFiles, _ := filepath.Glob(filepath.Join(sessionsRoot, "*", "*", "wire.jsonl"))
	nestedWireFiles, _ := filepath.Glob(filepath.Join(sessionsRoot, "*", "*", "agents", "*", "wire.jsonl"))
	wireFiles = append(wireFiles, nestedWireFiles...)
	var entries []TokenEntry
	var events []SessionEvent
	for _, wirePath := range wireFiles {
		project := kimiProjectForWire(wirePath, projectLookup)
		e, ev := parseKimiWireFile(wirePath, project)
		entries = append(entries, e...)
		events = append(events, ev...)
	}
	return entries, events
}

func kimiCodeShareDirScanFiles(shareDir string) []scanFile {
	sessionsRoot := filepath.Join(shareDir, "sessions")
	if !fileExists(sessionsRoot) {
		return nil
	}
	projectLookup := kimiProjectLookup(shareDir)
	wireFiles, _ := filepath.Glob(filepath.Join(sessionsRoot, "*", "*", "wire.jsonl"))
	nestedWireFiles, _ := filepath.Glob(filepath.Join(sessionsRoot, "*", "*", "agents", "*", "wire.jsonl"))
	wireFiles = append(wireFiles, nestedWireFiles...)
	files := make([]scanFile, 0, len(wireFiles))
	for _, wirePath := range wireFiles {
		path := wirePath
		project := kimiProjectForWire(path, projectLookup)
		files = append(files, scanFile{
			Path: path,
			Parse: func() (*ParseResult, error) {
				e, ev := parseKimiWireFile(path, project)
				return &ParseResult{Entries: e, Events: ev}, nil
			},
			ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				return nil, parseKimiWireFileToSinkContext(ctx, path, project, sink)
			},
		})
	}
	return files
}

func kimiProjectForWire(wirePath string, projectLookup map[string]string) string {
	sessionDir := kimiSessionDirForWire(wirePath)
	workKey := filepath.Base(filepath.Dir(sessionDir))
	project := projectLookup[filepath.Clean(sessionDir)]
	if strings.TrimSpace(project) == "" {
		project = projectLookup[workKey]
	}
	if strings.TrimSpace(project) == "" {
		project = "unknown"
	}
	return project
}

func kimiProjectLookup(shareDir string) map[string]string {
	out := kimiSessionIndexProjectMap(shareDir)
	for key, project := range kimiMetadataProjectMap(shareDir) {
		out[key] = project
	}
	return out
}

func kimiMetadataProjectMap(shareDir string) map[string]string {
	data, err := os.ReadFile(filepath.Join(shareDir, "kimi.json"))
	if err != nil {
		return nil
	}
	var meta kimiMetadata
	if json.Unmarshal(data, &meta) != nil {
		return nil
	}
	out := make(map[string]string, len(meta.WorkDirs))
	for _, wd := range meta.WorkDirs {
		path := strings.TrimSpace(wd.Path)
		if path == "" {
			continue
		}
		hash := md5.Sum([]byte(path))
		key := hex.EncodeToString(hash[:])
		if strings.TrimSpace(wd.Kaos) != "" && wd.Kaos != "local" {
			key = wd.Kaos + "_" + key
		}
		out[key] = openCodeProjectName(path)
	}
	return out
}

func kimiSessionIndexProjectMap(shareDir string) map[string]string {
	data, err := os.ReadFile(filepath.Join(shareDir, "session_index.jsonl"))
	if err != nil {
		return map[string]string{}
	}
	out := map[string]string{}
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		var rec kimiSessionIndexRecord
		if json.Unmarshal([]byte(line), &rec) != nil {
			continue
		}
		sessionDir := strings.TrimSpace(rec.SessionDir)
		workDir := strings.TrimSpace(rec.WorkDir)
		if sessionDir == "" || workDir == "" {
			continue
		}
		project := openCodeProjectName(workDir)
		out[filepath.Clean(sessionDir)] = project
		out[filepath.Base(filepath.Dir(sessionDir))] = project
	}
	return out
}

func kimiSessionDirForWire(wirePath string) string {
	dir := filepath.Dir(wirePath)
	if filepath.Base(filepath.Dir(dir)) == "agents" {
		return filepath.Dir(filepath.Dir(dir))
	}
	return dir
}

func parseKimiWireFile(wirePath, project string) ([]TokenEntry, []SessionEvent) {
	entries, events, err := parseKimiWireFileWithSink(wirePath, project, nil)
	if err != nil {
		return nil, nil
	}
	return entries, events
}

func parseKimiWireFileToSinkContext(ctx context.Context, wirePath, project string, sink fullReportFileSink) error {
	_, _, err := parseKimiWireFileWithSinkContext(ctx, wirePath, project, sink)
	return err
}

func parseKimiWireFileWithSink(wirePath, project string, sink fullReportFileSink) ([]TokenEntry, []SessionEvent, error) {
	return parseKimiWireFileWithSinkContext(context.Background(), wirePath, project, sink)
}

func parseKimiWireFileWithSinkContext(ctx context.Context, wirePath, project string, sink fullReportFileSink) ([]TokenEntry, []SessionEvent, error) {
	sessionID := filepath.Base(kimiSessionDirForWire(wirePath))
	model := kimiCodeDefaultModel
	var entries []TokenEntry
	var events []SessionEvent
	hasUsageRecord, err := kimiWireFileContainsUsageRecordContext(ctx, wirePath)
	if err != nil {
		return nil, nil, err
	}
	turnIndex := 0
	err = readKimiWireLinesContext(ctx, wirePath, func(line string) error {
		if line == "" {
			return nil
		}
		var rec kimiWireRecord
		if json.Unmarshal([]byte(line), &rec) != nil || rec.Message.Type == "" {
			if json.Unmarshal([]byte(line), &rec) != nil || rec.Type == "" {
				return nil
			}
		}
		ts := kimiWireTimestamp(rec.Timestamp, wirePath)
		if rec.Time > 0 {
			ts = time.UnixMilli(rec.Time).UTC()
		}
		if rec.Type == "usage.record" && rec.Usage != nil {
			if strings.TrimSpace(rec.Model) != "" {
				model = rec.Model
			}
			entry, ok := kimiCamelTokenEntry(*rec.Usage, model, project, ts, wirePath, rec.Type)
			if ok {
				if err := emitKimiEntry(sink, &entries, entry); err != nil {
					return err
				}
				event := SessionEvent{
					SessionID:          sessionID,
					Source:             kimiCodeSource,
					Project:            project,
					Timestamp:          ts,
					Role:               "assistant",
					EventID:            entry.DedupKey,
					AutonomousActivity: true,
					HandoffEligible:    true,
				}
				if err := emitKimiEvent(sink, &events, event); err != nil {
					return err
				}
			}
			return nil
		}
		if rec.Type == "context.append_message" && rec.Event != nil && rec.Event.Role == "user" {
			turnIndex++
			return emitKimiEvent(sink, &events, SessionEvent{
				SessionID: sessionID,
				Source:    kimiCodeSource,
				Project:   project,
				Timestamp: ts,
				Role:      "user",
				EventID:   kimiCodeSource + ":" + sessionID + ":user:" + formatInt(int64(turnIndex)),
			})
		}
		if rec.Type == "context.append_loop_event" && rec.Event != nil && rec.Event.Type == "step.end" && rec.Event.Usage != nil {
			if hasUsageRecord {
				return nil
			}
			entry, ok := kimiCamelTokenEntry(*rec.Event.Usage, model, project, ts, wirePath, rec.Event.Type)
			if ok {
				if err := emitKimiEntry(sink, &entries, entry); err != nil {
					return err
				}
				event := SessionEvent{
					SessionID:          sessionID,
					Source:             kimiCodeSource,
					Project:            project,
					Timestamp:          ts,
					Role:               "assistant",
					EventID:            entry.DedupKey,
					AutonomousActivity: true,
					HandoffEligible:    true,
				}
				if err := emitKimiEvent(sink, &events, event); err != nil {
					return err
				}
			}
			return nil
		}
		switch rec.Message.Type {
		case "TurnBegin", "SteerInput":
			turnIndex++
			if err := emitKimiEvent(sink, &events, SessionEvent{
				SessionID: sessionID,
				Source:    kimiCodeSource,
				Project:   project,
				Timestamp: ts,
				Role:      "user",
				EventID:   kimiCodeSource + ":" + sessionID + ":user:" + formatInt(int64(turnIndex)),
			}); err != nil {
				return err
			}
		case "StatusUpdate":
			if m := kimiWireStringPayload(rec.Message.Payload, "model", "model_name", "modelName"); m != "" {
				model = m
			}
			entry, ok := kimiTokenEntry(rec.Message.Payload, model, project, ts, wirePath)
			if ok {
				if err := emitKimiEntry(sink, &entries, entry); err != nil {
					return err
				}
				eventID := entry.DedupKey
				if eventID == "" {
					eventID = contentDedupKey(kimiCodeSource, ts, model, entry.InputTokens, entry.OutputTokens, entry.CachedInputTokens, 0, sessionID)
				}
				if err := emitKimiEvent(sink, &events, SessionEvent{
					SessionID:          sessionID,
					Source:             kimiCodeSource,
					Project:            project,
					Timestamp:          ts,
					Role:               "assistant",
					EventID:            eventID,
					AutonomousActivity: true,
					HandoffEligible:    true,
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return entries, events, nil
}

func emitKimiEntry(sink fullReportFileSink, entries *[]TokenEntry, entry TokenEntry) error {
	if sink != nil {
		return sink.AddEntry(entry)
	}
	*entries = append(*entries, entry)
	return nil
}

func emitKimiEvent(sink fullReportFileSink, events *[]SessionEvent, event SessionEvent) error {
	if sink != nil {
		return sink.AddEvent(event)
	}
	*events = append(*events, event)
	return nil
}

func kimiWireFileContainsUsageRecordContext(ctx context.Context, wirePath string) (bool, error) {
	found := false
	err := readKimiWireLinesContext(ctx, wirePath, func(line string) error {
		if strings.Contains(line, `"type":"usage.record"`) {
			found = true
			return io.EOF
		}
		return nil
	})
	if err == io.EOF {
		return found, nil
	}
	return found, err
}

func readKimiWireLinesContext(ctx context.Context, wirePath string, handle func(string) error) error {
	if err := checkContext(ctx); err != nil {
		return err
	}
	f, err := os.Open(wirePath)
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	for {
		if err := checkContext(ctx); err != nil {
			return err
		}
		rawLine, err := reader.ReadString('\n')
		line := strings.TrimSpace(rawLine)
		if line != "" {
			if handleErr := handle(line); handleErr != nil {
				return handleErr
			}
			if err := checkContext(ctx); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func kimiCamelTokenEntry(usage struct {
	InputOther         int64 `json:"inputOther"`
	Output             int64 `json:"output"`
	InputCacheRead     int64 `json:"inputCacheRead"`
	InputCacheCreation int64 `json:"inputCacheCreation"`
}, model, project string, ts time.Time, wirePath, kind string) (TokenEntry, bool) {
	entry := TokenEntry{
		Source:                   kimiCodeSource,
		Model:                    model,
		Project:                  project,
		Timestamp:                ts,
		InputTokens:              max(0, usage.InputOther),
		OutputTokens:             max(0, usage.Output),
		CachedInputTokens:        max(0, usage.InputCacheRead),
		CacheCreationInputTokens: max(0, usage.InputCacheCreation),
	}
	entry.DedupKey = contentDedupKey(kimiCodeSource, ts, model, entry.InputTokens, entry.OutputTokens, entry.CachedInputTokens, 0, filepath.Clean(wirePath), kind, formatInt(entry.CacheCreationInputTokens))
	total := entry.InputTokens + entry.OutputTokens + entry.CachedInputTokens + entry.CacheCreationInputTokens
	return entry, total > 0
}

func kimiTokenEntry(payload map[string]json.RawMessage, model, project string, ts time.Time, wirePath string) (TokenEntry, bool) {
	raw, ok := payload["token_usage"]
	if !ok {
		return TokenEntry{}, false
	}
	var usage kimiTokenUsage
	if json.Unmarshal(raw, &usage) != nil {
		return TokenEntry{}, false
	}
	entry := TokenEntry{
		Source:                   kimiCodeSource,
		Model:                    model,
		Project:                  project,
		Timestamp:                ts,
		InputTokens:              max(0, usage.InputOther),
		OutputTokens:             max(0, usage.Output),
		CachedInputTokens:        max(0, usage.InputCacheRead),
		CacheCreationInputTokens: max(0, usage.InputCacheCreation),
	}
	if messageID := kimiWireStringPayload(payload, "message_id", "messageId"); messageID != "" {
		entry.DedupKey = kimiCodeSource + ":" + messageID
	} else {
		entry.DedupKey = contentDedupKey(kimiCodeSource, ts, model, entry.InputTokens, entry.OutputTokens, entry.CachedInputTokens, 0, filepath.Clean(wirePath), formatInt(entry.CacheCreationInputTokens))
	}
	total := entry.InputTokens + entry.OutputTokens + entry.CachedInputTokens + entry.CacheCreationInputTokens
	return entry, total > 0
}

func kimiWireStringPayload(payload map[string]json.RawMessage, keys ...string) string {
	for _, key := range keys {
		raw, ok := payload[key]
		if !ok {
			continue
		}
		var value string
		if json.Unmarshal(raw, &value) == nil {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func kimiWireTimestamp(seconds float64, wirePath string) time.Time {
	if seconds > 0 {
		sec := int64(seconds)
		nsec := int64((seconds - float64(sec)) * 1e9)
		return time.Unix(sec, nsec).UTC()
	}
	if st, err := os.Stat(wirePath); err == nil {
		return st.ModTime()
	}
	return time.Now()
}
