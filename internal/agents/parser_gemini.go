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

func ParseGeminiCLIWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()
	tmpDir := filepath.Join(home, ".gemini", "tmp")
	if !fileExists(tmpDir) {
		return &ParseResult{}, nil
	}

	files := geminiCLISessionFiles(tmpDir)
	if opts.FullReportStore != nil && opts.FullScan {
		scanFiles := make([]scanFile, 0, len(files))
		for _, fp := range files {
			path := fp
			scanFiles = append(scanFiles, scanFile{
				Path: path,
				Parse: func() (*ParseResult, error) {
					return parseGeminiCLIFile(path)
				},
				ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
					return nil, parseGeminiCLIFileToSink(path, sink)
				},
			})
		}
		return parseSourceFilesToFullReportStore("gemini-cli", scanFiles, opts)
	}

	var entries []TokenEntry
	var events []SessionEvent

	for _, fp := range files {
		result, err := parseGeminiCLIFile(fp)
		if err != nil {
			continue
		}
		entries = append(entries, result.Entries...)
		events = append(events, result.Events...)
	}

	return &ParseResult{Entries: dedupeTokenEntriesByKey(entries), Events: events}, nil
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
	err := parseGeminiCLIFileWithEmit(path, func(entry TokenEntry) error {
		entries = append(entries, entry)
		return nil
	}, func(event SessionEvent) error {
		events = append(events, event)
		return nil
	}, backfillModel)
	return &ParseResult{Entries: entries, Events: events}, err
}

func parseGeminiCLIFileToSink(path string, sink fullReportFileSink) error {
	return parseGeminiCLIFileWithEmit(path, sink.AddEntry, sink.AddEvent, sink.BackfillUnknownModel)
}

type geminiCLIMessage struct {
	Timestamp     string                 `json:"timestamp"`
	CreateTime    string                 `json:"createTime"`
	Role          string                 `json:"role"`
	Model         string                 `json:"model"`
	Tokens        map[string]interface{} `json:"tokens"`
	UsageMetadata map[string]interface{} `json:"usageMetadata"`
}

func parseGeminiCLIFileWithEmit(path string, addEntry func(TokenEntry) error, addEvent func(SessionEvent) error, backfillModel func(string) error) error {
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
			if err := parseGeminiCLIMessageArray(dec, path, model, addEntry, addEvent); err != nil {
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
			if err := parseGeminiCLIMessageArray(dec, path, model, addEntry, addEvent); err != nil {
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

func parseGeminiCLIMessageArray(dec *json.Decoder, path, model string, addEntry func(TokenEntry) error, addEvent func(SessionEvent) error) error {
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
		if err := emitGeminiCLIMessage(path, model, msg, addEntry, addEvent); err != nil {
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

func emitGeminiCLIMessage(path, model string, msg geminiCLIMessage, addEntry func(TokenEntry) error, addEvent func(SessionEvent) error) error {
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
	role := "assistant"
	if msg.Role == "user" {
		role = "user"
	}
	if err := addEvent(SessionEvent{
		SessionID: path,
		Source:    "gemini-cli",
		Project:   "unknown",
		Timestamp: ts,
		Role:      role,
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
		cached := jsonInt64(msg.Tokens, "cached")
		thoughts := jsonInt64(msg.Tokens, "thoughts")
		in := max(0, jsonInt64(msg.Tokens, "input")-cached)
		out := max(0, jsonInt64(msg.Tokens, "output")-thoughts)
		return addEntry(TokenEntry{
			Source:                "gemini-cli",
			Model:                 msgModel,
			Project:               "unknown",
			Timestamp:             ts,
			InputTokens:           in,
			OutputTokens:          out,
			CachedInputTokens:     cached,
			ReasoningOutputTokens: thoughts,
			DedupKey:              contentDedupKey("gemini-cli", ts, msgModel, in, out, cached, thoughts, role),
		})
	}
	if msg.UsageMetadata != nil {
		cached := jsonInt64(msg.UsageMetadata, "cachedContentTokenCount")
		thoughts := jsonInt64(msg.UsageMetadata, "thoughtsTokenCount")
		in := max(0, jsonInt64(msg.UsageMetadata, "promptTokenCount")-cached)
		out := max(0, jsonInt64(msg.UsageMetadata, "candidatesTokenCount")-thoughts)
		return addEntry(TokenEntry{
			Source:                "gemini-cli",
			Model:                 msgModel,
			Project:               "unknown",
			Timestamp:             ts,
			InputTokens:           in,
			OutputTokens:          out,
			CachedInputTokens:     cached,
			ReasoningOutputTokens: thoughts,
			DedupKey:              contentDedupKey("gemini-cli", ts, msgModel, in, out, cached, thoughts, role),
		})
	}
	return nil
}
