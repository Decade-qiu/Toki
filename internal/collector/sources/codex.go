package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/decade-app/decade/internal/domain"
)

const CodexSourceID = "codex"

type Codex struct {
	ConfigDir string
}

func NewCodex(configDir string) *Codex {
	return &Codex{ConfigDir: configDir}
}

func (c *Codex) ID() string {
	return CodexSourceID
}

func (c *Codex) Scan(ctx context.Context) ([]domain.UsageEvent, error) {
	configDir := strings.TrimSpace(c.ConfigDir)
	if configDir == "" {
		if env := strings.TrimSpace(os.Getenv("CODEX_HOME")); env != "" {
			configDir = env
		} else {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, fmt.Errorf("resolve Codex home: %w", err)
			}
			configDir = filepath.Join(home, ".codex")
		}
	}

	var files []string
	for _, dir := range []string{
		filepath.Join(configDir, "sessions"),
		filepath.Join(configDir, "archived_sessions"),
	} {
		found, err := findJSONLFiles(ctx, dir)
		if err != nil {
			return nil, err
		}
		files = append(files, found...)
	}

	var events []domain.UsageEvent
	for _, path := range files {
		fileEvents, err := scanCodexFile(ctx, path)
		if err != nil {
			return nil, err
		}
		events = append(events, fileEvents...)
	}
	return domain.DeduplicateEvents(events), nil
}

type codexRecord struct {
	Type      string          `json:"type"`
	Timestamp string          `json:"timestamp"`
	Payload   json.RawMessage `json:"payload"`
}

type codexPayload struct {
	Type   string          `json:"type"`
	ID     string          `json:"id"`
	CallID string          `json:"call_id"`
	Name   string          `json:"name"`
	CWD    string          `json:"cwd"`
	Model  string          `json:"model"`
	Info   *codexUsageInfo `json:"info"`
}

type codexUsageInfo struct {
	Model           string      `json:"model"`
	LastTokenUsage  *codexUsage `json:"last_token_usage"`
	TotalTokenUsage *codexUsage `json:"total_token_usage"`
}

type codexUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CachedInputTokens        int64 `json:"cached_input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	ReasoningOutputTokens    int64 `json:"reasoning_output_tokens"`
	TotalTokens              int64 `json:"total_tokens"`
}

func scanCodexFile(ctx context.Context, path string) ([]domain.UsageEvent, error) {
	project := "unknown"
	model := "unknown"
	sessionID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var events []domain.UsageEvent

	err := forEachJSONL(ctx, path, func(line []byte, lineNumber int) error {
		var record codexRecord
		if json.Unmarshal(line, &record) != nil {
			return nil
		}
		var payload codexPayload
		if json.Unmarshal(record.Payload, &payload) != nil {
			return nil
		}

		switch record.Type {
		case "session_meta":
			if payload.CWD != "" {
				project = projectFromCWD(payload.CWD)
			}
			if payload.ID != "" {
				sessionID = payload.ID
			}
			return nil
		case "turn_context":
			if strings.TrimSpace(payload.Model) != "" {
				model = strings.TrimSpace(payload.Model)
			}
			return nil
		case "response_item":
			return appendCodexToolEvent(&events, record, payload, path, lineNumber, project, model, sessionID)
		case "event_msg":
			if payload.Type != "token_count" || payload.Info == nil {
				return nil
			}
		default:
			return nil
		}

		timestamp, err := parseTimestamp(record.Timestamp)
		if err != nil {
			return nil
		}
		usage := payload.Info.LastTokenUsage
		if usage == nil {
			usage = payload.Info.TotalTokenUsage
		}
		if usage == nil {
			return nil
		}
		eventModel := strings.TrimSpace(payload.Info.Model)
		if eventModel == "" {
			eventModel = model
		}

		cached := max64(0, usage.CachedInputTokens+usage.CacheReadInputTokens)
		inputRaw := max64(0, usage.InputTokens)
		if cached > inputRaw {
			cached = inputRaw
		}
		cacheCreation := max64(0, usage.CacheCreationInputTokens)
		if cacheCreation > inputRaw-cached {
			cacheCreation = inputRaw - cached
		}
		reasoning := max64(0, usage.ReasoningOutputTokens)
		outputRaw := max64(0, usage.OutputTokens)
		if reasoning > outputRaw {
			reasoning = outputRaw
		}

		totalFingerprint := codexUsageFingerprint(payload.Info.TotalTokenUsage)
		lastFingerprint := codexUsageFingerprint(usage)
		eventID := CodexSourceID + ":" + stableID(eventModel, lastFingerprint, totalFingerprint)
		if totalFingerprint == "" {
			eventID = CodexSourceID + ":" + stableID(path, strconv.Itoa(lineNumber), record.Timestamp)
		}

		events = append(events, domain.NormalizeEvent(domain.UsageEvent{
			EventID:                  eventID,
			Source:                   CodexSourceID,
			Model:                    eventModel,
			Project:                  project,
			SessionID:                sessionID,
			Timestamp:                timestamp,
			InputTokens:              inputRaw - cached - cacheCreation,
			OutputTokens:             outputRaw - reasoning,
			CachedInputTokens:        cached,
			CacheCreationInputTokens: cacheCreation,
			ReasoningOutputTokens:    reasoning,
		}))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return events, nil
}

func appendCodexToolEvent(
	events *[]domain.UsageEvent,
	record codexRecord,
	payload codexPayload,
	path string,
	lineNumber int,
	project string,
	model string,
	sessionID string,
) error {
	if payload.Type != "function_call" && payload.Type != "custom_tool_call" {
		return nil
	}
	var mcp map[string]int
	if strings.HasPrefix(payload.Name, "mcp__") {
		mcp = mergeCount(mcp, payload.Name)
	}
	if len(mcp) == 0 {
		return nil
	}
	timestamp, err := parseTimestamp(record.Timestamp)
	if err != nil {
		return nil
	}
	callID := strings.TrimSpace(payload.CallID)
	if callID == "" {
		callID = strings.TrimSpace(payload.ID)
	}
	if callID == "" {
		callID = stableID(path, strconv.Itoa(lineNumber), record.Timestamp)
	}
	*events = append(*events, domain.NormalizeEvent(domain.UsageEvent{
		EventID:   CodexSourceID + ":tool:" + callID,
		Source:    CodexSourceID,
		Model:     model,
		Project:   project,
		SessionID: sessionID,
		Timestamp: timestamp,
		MCPCounts: mcp,
	}))
	return nil
}

func codexUsageFingerprint(usage *codexUsage) string {
	if usage == nil {
		return ""
	}
	return fmt.Sprintf(
		"%d:%d:%d:%d:%d:%d:%d",
		usage.InputTokens,
		usage.OutputTokens,
		usage.CachedInputTokens,
		usage.CacheReadInputTokens,
		usage.CacheCreationInputTokens,
		usage.ReasoningOutputTokens,
		usage.TotalTokens,
	)
}
