package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Gemini CLI.

func geminiCLIDirs(home string) []string {
	var raw string
	switch {
	case strings.TrimSpace(os.Getenv("DECADE_COLLECTOR_GEMINI_DIRS")) != "":
		raw = os.Getenv("DECADE_COLLECTOR_GEMINI_DIRS")
	case strings.TrimSpace(os.Getenv("GEMINI_CLI_HOME")) != "":
		raw = os.Getenv("GEMINI_CLI_HOME")
	case strings.TrimSpace(os.Getenv("GEMINI_HOME")) != "":
		raw = os.Getenv("GEMINI_HOME")
	case strings.TrimSpace(os.Getenv("GEMINI_DATA_DIR")) != "":
		raw = os.Getenv("GEMINI_DATA_DIR")
	}
	var fallback []string
	if strings.TrimSpace(home) != "" {
		fallback = []string{filepath.Join(home, ".gemini")}
	}
	return parsePathList(raw, fallback)
}

func ParseGeminiCLIWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	dirs := geminiCLIDirs(home)
	if len(dirs) == 0 {
		return &ParseResult{}, nil
	}

	var scanFiles []scanFile
	for _, root := range dirs {
		tmpDir := filepath.Join(root, "tmp")
		if !fileExists(tmpDir) {
			continue
		}
		projectMap := geminiCLIProjectMap(root)
		for _, fp := range geminiCLISessionFiles(tmpDir) {
			path := fp
			project := geminiCLIProjectForPath(path, tmpDir, projectMap)
			scanFiles = append(scanFiles, scanFile{
				Path: path,
				Parse: func() (*ParseResult, error) {
					return parseGeminiCLIFileWithProject(path, project)
				},
				ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
					return nil, parseGeminiCLIFileToSinkWithProject(path, project, sink)
				},
			})
		}
	}
	if len(scanFiles) == 0 {
		return &ParseResult{}, nil
	}

	result, err := parseSourceFilesWithCache("gemini-cli", scanFiles, opts)
	if result != nil {
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
	}
	return result, err
}

func geminiCLIProjectMap(root string) map[string]string {
	out := make(map[string]string)
	data, err := os.ReadFile(filepath.Join(root, "projects.json"))
	if err != nil {
		return out
	}
	var obj struct {
		Projects map[string]string `json:"projects"`
	}
	if json.Unmarshal(data, &obj) == nil && len(obj.Projects) > 0 {
		for k, v := range obj.Projects {
			key := strings.TrimSpace(k)
			val := strings.TrimSpace(v)
			if key == "" || val == "" {
				continue
			}
			// projects.json may map path -> shortName or hash -> path.
			if strings.Contains(key, string(filepath.Separator)) || strings.HasPrefix(key, "/") {
				out[val] = filepath.Base(filepath.Clean(key))
			} else {
				out[key] = projectNameFromCWD(val)
			}
		}
	}
	return out
}

func geminiCLIProjectForPath(path, tmpDir string, projectMap map[string]string) string {
	rel, err := filepath.Rel(tmpDir, path)
	if err != nil {
		return "unknown"
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 {
		return "unknown"
	}
	dirName := strings.TrimSpace(parts[0])
	if dirName == "" {
		return "unknown"
	}
	if mapped := strings.TrimSpace(projectMap[dirName]); mapped != "" {
		return mapped
	}
	// Newer Gemini CLI names project tmp dirs by readable slug instead of SHA-256 hex.
	if !looksLikeHexHash(dirName) {
		return dirName
	}
	return "unknown"
}

func looksLikeHexHash(s string) bool {
	if len(s) != 32 && len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func geminiCLISessionFiles(tmpDir string) []string {
	var files []string
	dirs, err := os.ReadDir(tmpDir)
	if err != nil {
		return nil
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		chatsDir := filepath.Join(tmpDir, d.Name(), "chats")
		if !fileExists(chatsDir) {
			continue
		}
		chatFiles, _ := os.ReadDir(chatsDir)
		for _, f := range chatFiles {
			if !strings.HasPrefix(f.Name(), "session-") || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			files = append(files, filepath.Join(chatsDir, f.Name()))
		}
	}
	sort.Strings(files)
	return files
}

func parseGeminiCLIFile(path string) (*ParseResult, error) {
	return parseGeminiCLIFileWithProject(path, "unknown")
}

func parseGeminiCLIFileWithProject(path, project string) (*ParseResult, error) {
	var entries []TokenEntry
	var events []SessionEvent
	backfillModel := func(model string) error {
		model = strings.TrimSpace(model)
		if model == "" {
			return nil
		}
		for i := range entries {
			if entries[i].Model == "" || strings.EqualFold(entries[i].Model, "unknown") {
				entries[i].Model = model
			}
		}
		return nil
	}
	err := parseGeminiCLIFileWithEmit(path, project, func(entry TokenEntry) error {
		entries = append(entries, entry)
		return nil
	}, func(event SessionEvent) error {
		events = append(events, event)
		return nil
	}, backfillModel)
	return &ParseResult{Entries: entries, Events: events}, err
}

func parseGeminiCLIFileToSink(path string, sink fullReportFileSink) error {
	return parseGeminiCLIFileToSinkWithProject(path, "unknown", sink)
}

func parseGeminiCLIFileToSinkWithProject(path, project string, sink fullReportFileSink) error {
	return parseGeminiCLIFileWithEmit(path, project, sink.AddEntry, sink.AddEvent, sink.BackfillUnknownModel)
}

type geminiCLIMessage struct {
	ID            string                 `json:"id"`
	Type          string                 `json:"type"`
	Timestamp     string                 `json:"timestamp"`
	CreateTime    string                 `json:"createTime"`
	Role          string                 `json:"role"`
	Model         string                 `json:"model"`
	Tokens        map[string]interface{} `json:"tokens"`
	UsageMetadata map[string]interface{} `json:"usageMetadata"`
}

func parseGeminiCLIFileWithEmit(path, project string, addEntry func(TokenEntry) error, addEvent func(SessionEvent) error, backfillModel func(string) error) error {
	if strings.TrimSpace(project) == "" {
		project = "unknown"
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("gemini-cli session %s: expected JSON object", path)
	}

	model := ""
	sessionID := path
	streamedMessages := false
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("gemini-cli session %s: expected object key", path)
		}

		switch key {
		case "sessionId":
			var sid string
			if err := dec.Decode(&sid); err != nil {
				return err
			}
			if strings.TrimSpace(sid) != "" {
				sessionID = strings.TrimSpace(sid)
			}
		case "model":
			var nextModel string
			if err := dec.Decode(&nextModel); err != nil {
				return err
			}
			model = strings.TrimSpace(nextModel)
			if streamedMessages && model != "" && backfillModel != nil {
				if err := backfillModel(model); err != nil {
					return err
				}
			}
		case "messages":
			if err := parseGeminiCLIMessageArray(dec, path, sessionID, project, model, addEntry, addEvent); err != nil {
				return err
			}
			streamedMessages = true
		case "history":
			if streamedMessages {
				if err := skipJSONValue(dec); err != nil {
					return err
				}
				continue
			}
			if err := parseGeminiCLIMessageArray(dec, path, sessionID, project, model, addEntry, addEvent); err != nil {
				return err
			}
			streamedMessages = true
		default:
			if err := skipJSONValue(dec); err != nil {
				return err
			}
		}
	}
	if tok, err := dec.Token(); err != nil {
		return err
	} else if delim, ok := tok.(json.Delim); !ok || delim != '}' {
		return fmt.Errorf("gemini-cli session %s: expected end of object", path)
	}
	return nil
}

func parseGeminiCLIMessageArray(dec *json.Decoder, path, sessionID, project, model string, addEntry func(TokenEntry) error, addEvent func(SessionEvent) error) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '[' {
		return fmt.Errorf("gemini-cli session %s: expected messages array", path)
	}
	maxMessageBytes := jsonlMaxLineBytes()
	for dec.More() {
		startOffset := dec.InputOffset()
		var msg geminiCLIMessage
		if err := dec.Decode(&msg); err != nil {
			return err
		}
		if consumed := dec.InputOffset() - startOffset; maxMessageBytes > 0 && consumed > maxMessageBytes {
			return fmt.Errorf("%w: gemini-cli message in %s exceeds %s", errJSONLRecordTooLarge, path, formatBytes(maxMessageBytes))
		}
		if err := emitGeminiCLIMessage(sessionID, project, model, msg, addEntry, addEvent); err != nil {
			return err
		}
	}
	if tok, err := dec.Token(); err != nil {
		return err
	} else if delim, ok := tok.(json.Delim); !ok || delim != ']' {
		return fmt.Errorf("gemini-cli session %s: expected end of messages array", path)
	}
	return nil
}

func emitGeminiCLIMessage(sessionID, project, model string, msg geminiCLIMessage, addEntry func(TokenEntry) error, addEvent func(SessionEvent) error) error {
	tsStr := msg.Timestamp
	if tsStr == "" {
		tsStr = msg.CreateTime
	}
	if tsStr == "" {
		return nil
	}
	ts, err := time.Parse(time.RFC3339Nano, tsStr)
	if err != nil {
		return nil
	}
	// Gemini CLI session JSON uses `"type": "user" | "gemini"`, while older or
	// alternate exports may use `"role": "user" | "model" | "assistant"`.
	role := "assistant"
	if strings.EqualFold(strings.TrimSpace(msg.Type), "user") || strings.EqualFold(strings.TrimSpace(msg.Role), "user") {
		role = "user"
	}
	if err := addEvent(SessionEvent{
		SessionID: sessionID,
		Source:    "gemini-cli",
		Project:   project,
		Timestamp: ts,
		Role:      role,
		EventID:   strings.TrimSpace(msg.ID),
	}); err != nil {
		return err
	}
	msgModel := strings.TrimSpace(model)
	if msg.Model != "" {
		msgModel = strings.TrimSpace(msg.Model)
	}
	if msgModel == "" {
		msgModel = "unknown"
	}
	if msg.Tokens != nil {
		// In Gemini CLI `tokens`, `input` includes `cached`, while `output`,
		// `thoughts`, and `tool` are separate non-overlapping components.
		rawIn := max(0, jsonInt64(msg.Tokens, "input"))
		cached := max(0, jsonInt64(msg.Tokens, "cached"))
		if cached > rawIn {
			cached = rawIn
		}
		out := max(0, jsonInt64(msg.Tokens, "output"))
		thoughts := max(0, jsonInt64(msg.Tokens, "thoughts"))
		toolTokens := max(0, jsonInt64(msg.Tokens, "tool"))
		totalReported := max(0, jsonInt64(msg.Tokens, "total"))

		in := max(0, rawIn-cached)
		// Include tool-use prompt tokens as uncached input only when they are
		// separate from `input` (verified against `total` when present).
		if toolTokens > 0 && (totalReported == 0 || rawIn+out+thoughts+toolTokens <= totalReported+1) {
			in += toolTokens
		}
		if in+out+cached+thoughts == 0 {
			return nil
		}
		dedupKey := contentDedupKey("gemini-cli", ts, msgModel, in, out, cached, thoughts, role)
		if id := strings.TrimSpace(msg.ID); id != "" {
			dedupKey = "gemini-cli:" + id
		}
		return addEntry(TokenEntry{
			Source:                "gemini-cli",
			Model:                 msgModel,
			Project:               project,
			Timestamp:             ts,
			InputTokens:           in,
			OutputTokens:          out,
			CachedInputTokens:     cached,
			ReasoningOutputTokens: thoughts,
			DedupKey:              dedupKey,
		})
	}
	if msg.UsageMetadata != nil {
		// In Gemini API `usageMetadata`, `promptTokenCount` includes
		// `cachedContentTokenCount`; `candidatesTokenCount` and
		// `thoughtsTokenCount` are separate fields.
		rawIn := max(0, jsonInt64(msg.UsageMetadata, "promptTokenCount"))
		cached := max(0, jsonInt64(msg.UsageMetadata, "cachedContentTokenCount"))
		if cached > rawIn {
			cached = rawIn
		}
		out := max(0, jsonInt64(msg.UsageMetadata, "candidatesTokenCount"))
		thoughts := max(0, jsonInt64(msg.UsageMetadata, "thoughtsTokenCount"))
		toolTokens := max(0, jsonInt64(msg.UsageMetadata, "toolUsePromptTokenCount"))
		in := max(0, rawIn-cached) + toolTokens
		if in+out+cached+thoughts == 0 {
			return nil
		}
		dedupKey := contentDedupKey("gemini-cli", ts, msgModel, in, out, cached, thoughts, role)
		if id := strings.TrimSpace(msg.ID); id != "" {
			dedupKey = "gemini-cli:" + id
		}
		return addEntry(TokenEntry{
			Source:                "gemini-cli",
			Model:                 msgModel,
			Project:               project,
			Timestamp:             ts,
			InputTokens:           in,
			OutputTokens:          out,
			CachedInputTokens:     cached,
			ReasoningOutputTokens: thoughts,
			DedupKey:              dedupKey,
		})
	}
	return nil
}
