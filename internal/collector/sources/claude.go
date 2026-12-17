package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/decade-app/decade/internal/domain"
)

const ClaudeCodeSourceID = "claude-code"

type ClaudeCode struct {
	ConfigDir string
}

func NewClaudeCode(configDir string) *ClaudeCode {
	return &ClaudeCode{ConfigDir: configDir}
}

func (c *ClaudeCode) ID() string {
	return ClaudeCodeSourceID
}

func (c *ClaudeCode) Scan(ctx context.Context) ([]domain.UsageEvent, error) {
	configDir := strings.TrimSpace(c.ConfigDir)
	if configDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("resolve Claude home: %w", err)
		}
		configDir = filepath.Join(home, ".claude")
	}

	projectsDir := filepath.Join(configDir, "projects")
	files, err := findJSONLFiles(ctx, projectsDir)
	if err != nil {
		return nil, err
	}

	var events []domain.UsageEvent
	for _, path := range files {
		if isClaudeSubagentPath(path) {
			continue
		}
		fileEvents, err := scanClaudeFile(ctx, path)
		if err != nil {
			return nil, err
		}
		events = append(events, fileEvents...)
	}
	return domain.DeduplicateEvents(events), nil
}

type claudeRecord struct {
	Type      string `json:"type"`
	UUID      string `json:"uuid"`
	SessionID string `json:"sessionId"`
	Timestamp string `json:"timestamp"`
	CWD       string `json:"cwd"`
	Message   struct {
		ID      string          `json:"id"`
		Model   string          `json:"model"`
		Usage   *claudeUsage    `json:"usage"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type claudeUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	ReasoningOutputTokens    int64 `json:"reasoning_output_tokens"`
}

type claudeContentBlock struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Input struct {
		Skill string `json:"skill"`
	} `json:"input"`
}

func scanClaudeFile(ctx context.Context, path string) ([]domain.UsageEvent, error) {
	var events []domain.UsageEvent
	err := forEachJSONL(ctx, path, func(line []byte, lineNumber int) error {
		var record claudeRecord
		if err := json.Unmarshal(line, &record); err != nil {
			return nil
		}
		if record.Type != "assistant" || record.Message.Usage == nil {
			return nil
		}
		timestamp, err := parseTimestamp(record.Timestamp)
		if err != nil {
			return nil
		}

		skills, mcp := claudeToolCounts(record.Message.Content)
		sessionID := strings.TrimSpace(record.SessionID)
		if sessionID == "" {
			sessionID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		upstreamID := strings.TrimSpace(record.Message.ID)
		if upstreamID == "" {
			upstreamID = strings.TrimSpace(record.UUID)
		}
		eventID := ""
		if upstreamID != "" {
			eventID = ClaudeCodeSourceID + ":" + upstreamID
		} else {
			eventID = ClaudeCodeSourceID + ":" + stableID(
				path,
				fmt.Sprintf("%d", lineNumber),
				record.Timestamp,
			)
		}

		usage := record.Message.Usage
		events = append(events, domain.NormalizeEvent(domain.UsageEvent{
			EventID:                  eventID,
			Source:                   ClaudeCodeSourceID,
			Model:                    record.Message.Model,
			Project:                  projectFromCWD(record.CWD),
			SessionID:                sessionID,
			Timestamp:                timestamp,
			InputTokens:              max64(0, usage.InputTokens),
			OutputTokens:             max64(0, usage.OutputTokens),
			CachedInputTokens:        max64(0, usage.CacheReadInputTokens),
			CacheCreationInputTokens: max64(0, usage.CacheCreationInputTokens),
			ReasoningOutputTokens:    max64(0, usage.ReasoningOutputTokens),
			SkillCounts:              skills,
			MCPCounts:                mcp,
		}))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return events, nil
}

func claudeToolCounts(raw json.RawMessage) (map[string]int, map[string]int) {
	if len(raw) == 0 {
		return nil, nil
	}
	var blocks []claudeContentBlock
	if json.Unmarshal(raw, &blocks) != nil {
		return nil, nil
	}
	var skills map[string]int
	var mcp map[string]int
	for _, block := range blocks {
		if block.Type != "tool_use" {
			continue
		}
		switch {
		case block.Name == "Skill":
			skills = mergeCount(skills, block.Input.Skill)
		case strings.HasPrefix(block.Name, "mcp__"):
			mcp = mergeCount(mcp, block.Name)
		}
	}
	return skills, mcp
}

func isClaudeSubagentPath(path string) bool {
	normalized := filepath.ToSlash(path)
	return strings.Contains(normalized, "/subagents/") &&
		strings.HasPrefix(filepath.Base(path), "agent-")
}

func max64(left, right int64) int64 {
	if left > right {
		return left
	}
	return right
}
