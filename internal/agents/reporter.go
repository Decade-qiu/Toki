package agents

type BucketPayload struct {
	Source                     string           `json:"source"`
	Model                      string           `json:"model"`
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
	LinesAdded                 int64            `json:"linesAdded,omitempty"`
	LinesDeleted               int64            `json:"linesDeleted,omitempty"`
	LinesNet                   int64            `json:"linesNet,omitempty"`
	// CodeMetricVersion tags how the codeline columns were measured: 2 = real
	// AI-authored edit lines (this CLI). Omitted (0) -> backend treats as legacy
	// and excludes it from the generated-lines headline.
	CodeMetricVersion int `json:"codeMetricVersion,omitempty"`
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
	UserPromptHours  []int    `json:"userPromptHours"`
}

type AutonomySessionPayload struct {
	Source                    string   `json:"source"`
	Project                   string   `json:"project"`
	Skills                    []string `json:"skills,omitempty"`
	SessionHash               string   `json:"sessionHash"`
	Hostname                  string   `json:"hostname"`
	FirstEventAt              string   `json:"firstEventAt"`
	LastEventAt               string   `json:"lastEventAt"`
	FirstUserAt               string   `json:"firstUserAt,omitempty"`
	HandoffAt                 string   `json:"handoffAt,omitempty"`
	HandoffReason             string   `json:"handoffReason,omitempty"`
	AutonomyStatus            string   `json:"autonomyStatus"`
	ClarificationTurnCount    int      `json:"clarificationTurnCount"`
	InterventionCount         int      `json:"interventionCount"`
	ObservedAutonomousSeconds int      `json:"observedAutonomousSeconds"`
	ClippedIdleSeconds        int      `json:"clippedIdleSeconds"`
	MessageCount              int      `json:"messageCount"`
	UserMessageCount          int      `json:"userMessageCount"`
	AgentEventCount           int      `json:"agentEventCount"`
	ToolCallCount             int      `json:"toolCallCount"`
	Confidence                string   `json:"confidence"`
	ConfidenceReasons         []string `json:"confidenceReasons,omitempty"`
	SchemaVersion             int      `json:"schemaVersion"`
	ParserVersion             string   `json:"parserVersion,omitempty"`
	ComputedAt                string   `json:"computedAt"`
}

type AutonomySourceStatusPayload struct {
	Source   string `json:"source"`
	Hostname string `json:"hostname"`
	Status   string `json:"status"`
	Error    string `json:"error,omitempty"`
}

type IngestRequest struct {
	Buckets                []BucketPayload               `json:"buckets"`
	Sessions               []SessionPayload              `json:"sessions,omitempty"`
	AutonomySessions       []AutonomySessionPayload      `json:"autonomySessions,omitempty"`
	AutonomySourceStatuses []AutonomySourceStatusPayload `json:"autonomySourceStatuses,omitempty"`
	AutonomyWindowStart    string                        `json:"autonomyWindowStart,omitempty"`
	AutonomyWindowEnd      string                        `json:"autonomyWindowEnd,omitempty"`
	FullSync               bool                          `json:"fullSync,omitempty"`
	FullSyncReset          bool                          `json:"fullSyncReset,omitempty"`
}
