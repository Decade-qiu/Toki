package agents

import "github.com/decade-app/decade/internal/domain"

type BucketPayload struct {
	// Carried by the scan cache for retries, never written to usage shards.
	PreviousUsage *domain.TokenCounts `json:"previousUsage,omitempty"`

	Source                     string           `json:"source"`
	Model                      string           `json:"model"`
	ModelID                    string           `json:"modelId,omitempty"`
	Project                    string           `json:"project"`
	Skills                     []string         `json:"skills,omitempty"`
	SkillTokens                map[string]int64 `json:"skill_tokens,omitempty"`
	SkillCounts                map[string]int   `json:"skill_counts,omitempty"`
	MCPCounts                  map[string]int   `json:"mcp_counts,omitempty"`
	BucketStart                string           `json:"bucketStart"`
	Hostname                   string           `json:"hostname"`
	InputTokens                int64            `json:"inputTokens"`
	OutputTokens               int64            `json:"outputTokens"`
	CachedInputTokens          int64            `json:"cachedInputTokens"`
	CacheCreationInputTokens   int64            `json:"cacheCreationInputTokens,omitempty"`
	CacheCreation1hInputTokens int64            `json:"cacheCreation1hInputTokens,omitempty"`
	ReasoningOutputTokens      int64            `json:"reasoningOutputTokens"`
	TotalTokens                int64            `json:"totalTokens"`
}

type SessionPayload struct {
	Source           string   `json:"source"`
	Project          string   `json:"project"`
	Skills           []string `json:"skills,omitempty"`
	SessionHash      string   `json:"sessionHash"`
	Hostname         string   `json:"hostname"`
	FirstMessageAt   string   `json:"firstMessageAt"`
	LastMessageAt    string   `json:"lastMessageAt"`
	DurationSeconds  int      `json:"durationSeconds"`
	ActiveSeconds    int      `json:"activeSeconds"`
	MessageCount     int      `json:"messageCount"`
	UserMessageCount int      `json:"userMessageCount"`
}
