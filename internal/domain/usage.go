package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/decade-app/decade/internal/pricing"
)

const UsageSchemaVersion = 2

const (
	UsageRecordBucket  = "usage_bucket"
	UsageRecordSession = "session"
)

// maxNormalizedNameBytes mirrors the collector's skill/MCP name cap so a
// pathological name cannot bloat a month shard.
const maxNormalizedNameBytes = 100

// TokenCounts compares all billing categories independently when reconciling
// a parser correction with a stored bucket.
type TokenCounts struct {
	Input, Output, Cached, CacheCreation, CacheCreation1h, Reasoning int64
}

func (t *TokenCounts) Add(e UsageEvent) {
	t.Input += e.InputTokens
	t.Output += e.OutputTokens
	t.Cached += e.CachedInputTokens
	t.CacheCreation += e.CacheCreationInputTokens
	t.CacheCreation1h += e.CacheCreation1hInputTokens
	t.Reasoning += e.ReasoningOutputTokens
}

// Covers reports whether every token category in t is at least other's value.
func (t TokenCounts) Covers(other TokenCounts) bool {
	return t.Input >= other.Input &&
		t.Output >= other.Output &&
		t.Cached >= other.Cached &&
		t.CacheCreation >= other.CacheCreation &&
		t.CacheCreation1h >= other.CacheCreation1h &&
		t.Reasoning >= other.Reasoning
}

// UsageEvent is one deduplicated row of local usage. Bucket events carry the
// conflict key (hostname, source, model, project, timestamp); session events
// carry (hostname, source, session_id). Those two keys are what the aggregation
// layer groups on, so both must survive into the store.
type UsageEvent struct {
	// Transient compare-and-replace guard for verified parser corrections.
	PreviousUsage              *TokenCounts     `json:"-"`
	EventID                    string           `json:"event_id"`
	RecordType                 string           `json:"record_type,omitempty"`
	Hostname                   string           `json:"hostname,omitempty"`
	Source                     string           `json:"source"`
	Model                      string           `json:"model"`
	ModelFamily                string           `json:"model_family,omitempty"`
	Project                    string           `json:"project"`
	SessionID                  string           `json:"session_id,omitempty"`
	Timestamp                  time.Time        `json:"timestamp"`
	LastMessageAt              *time.Time       `json:"last_message_at,omitempty"`
	InputTokens                int64            `json:"input_tokens"`
	OutputTokens               int64            `json:"output_tokens"`
	CachedInputTokens          int64            `json:"cached_input_tokens"`
	CacheCreationInputTokens   int64            `json:"cache_creation_input_tokens"`
	CacheCreation1hInputTokens int64            `json:"cache_creation_1h_input_tokens,omitempty"`
	ReasoningOutputTokens      int64            `json:"reasoning_output_tokens"`
	MessageCount               int              `json:"message_count,omitempty"`
	UserMessageCount           int              `json:"user_message_count,omitempty"`
	DurationSeconds            int              `json:"duration_seconds,omitempty"`
	ActiveSeconds              int              `json:"active_seconds,omitempty"`
	EstimatedCostCents         int64            `json:"estimated_cost_cents,omitempty"`
	Skills                     []string         `json:"skills,omitempty"`
	SkillTokens                map[string]int64 `json:"skill_tokens,omitempty"`
	SkillCounts                map[string]int   `json:"skill_counts,omitempty"`
	MCPCounts                  map[string]int   `json:"mcp_counts,omitempty"`
}

func (e UsageEvent) Validate() error {
	if strings.TrimSpace(e.EventID) == "" {
		return errors.New("event_id is required")
	}
	if strings.TrimSpace(e.Source) == "" {
		return errors.New("source is required")
	}
	if e.Timestamp.IsZero() {
		return errors.New("timestamp is required")
	}
	if e.InputTokens < 0 || e.OutputTokens < 0 || e.CachedInputTokens < 0 ||
		e.CacheCreationInputTokens < 0 || e.CacheCreation1hInputTokens < 0 || e.ReasoningOutputTokens < 0 {
		return fmt.Errorf("token counts must be non-negative for event %s", e.EventID)
	}
	if e.MessageCount < 0 || e.UserMessageCount < 0 {
		return fmt.Errorf("message_count must be non-negative for event %s", e.EventID)
	}
	if e.DurationSeconds < 0 || e.ActiveSeconds < 0 {
		return fmt.Errorf("session seconds must be non-negative for event %s", e.EventID)
	}
	if e.EstimatedCostCents < 0 {
		return fmt.Errorf("estimated_cost_cents must be non-negative for event %s", e.EventID)
	}
	return nil
}

func (e UsageEvent) TotalTokens() int64 {
	return e.InputTokens +
		e.OutputTokens +
		e.CachedInputTokens +
		e.CacheCreationInputTokens +
		e.ReasoningOutputTokens
}

func NormalizeEvent(event UsageEvent) UsageEvent {
	event.EventID = strings.TrimSpace(event.EventID)
	event.RecordType = strings.TrimSpace(event.RecordType)
	event.Hostname = strings.TrimSpace(event.Hostname)
	event.Source = normalizedLabel(event.Source, "unknown")
	event.Model = normalizedLabel(event.Model, "unknown")
	event.ModelFamily = strings.TrimSpace(event.ModelFamily)
	event.Project = normalizedLabel(event.Project, "unknown")
	event.SessionID = strings.TrimSpace(event.SessionID)
	event.Timestamp = event.Timestamp.UTC()
	if event.LastMessageAt != nil {
		last := event.LastMessageAt.UTC()
		event.LastMessageAt = &last
	}
	event.SkillCounts = normalizeCounts(event.SkillCounts)
	event.MCPCounts = normalizeCounts(event.MCPCounts)
	event.Skills = normalizeSkillList(event.Skills, event.SkillCounts)
	// Cost is derived, never carried. The store keeps buckets that the current
	// scan can no longer see, so a stored cost would otherwise pin those rows
	// to whatever the price catalog said on the day they were first written and
	// silently survive every later correction to the catalog.
	if event.CacheCreation1hInputTokens > event.CacheCreationInputTokens {
		event.CacheCreation1hInputTokens = event.CacheCreationInputTokens
	}
	event.EstimatedCostCents = pricing.EstimateCostCentsWithTiers(
		event.Model,
		event.InputTokens,
		event.OutputTokens,
		event.CachedInputTokens,
		event.CacheCreationInputTokens,
		event.CacheCreation1hInputTokens,
		event.ReasoningOutputTokens,
	)
	return event
}

// DeduplicateEvents collapses rows that share a conflict key, taking the
// per-column maximum. Each collector report carries the full running total for
// a bucket rather than a delta, so summing duplicates would inflate the counts.
// The event ID is a hash of exactly the conflict key, which makes it a
// stand-in for GROUP BY (hostname, source, model, project, bucket_start) on
// buckets and (hostname, source, session_hash) on sessions.
func DeduplicateEvents(events []UsageEvent) []UsageEvent {
	byID := make(map[string]UsageEvent, len(events))
	for _, raw := range events {
		event := NormalizeEvent(raw)
		if event.Validate() != nil {
			continue
		}
		current, exists := byID[event.EventID]
		if !exists {
			byID[event.EventID] = event
			continue
		}
		byID[event.EventID] = mergeEvents(current, event)
	}
	out := make([]UsageEvent, 0, len(byID))
	for _, event := range byID {
		out = append(out, event)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].EventID < out[j].EventID
		}
		return out[i].Timestamp.Before(out[j].Timestamp)
	})
	return out
}

func mergeEvents(current, incoming UsageEvent) UsageEvent {
	merged := current
	merged.InputTokens = maxInt64(current.InputTokens, incoming.InputTokens)
	merged.OutputTokens = maxInt64(current.OutputTokens, incoming.OutputTokens)
	merged.CachedInputTokens = maxInt64(current.CachedInputTokens, incoming.CachedInputTokens)
	merged.CacheCreationInputTokens = maxInt64(current.CacheCreationInputTokens, incoming.CacheCreationInputTokens)
	merged.CacheCreation1hInputTokens = maxInt64(current.CacheCreation1hInputTokens, incoming.CacheCreation1hInputTokens)
	if merged.CacheCreation1hInputTokens > merged.CacheCreationInputTokens {
		merged.CacheCreation1hInputTokens = merged.CacheCreationInputTokens
	}
	merged.ReasoningOutputTokens = maxInt64(current.ReasoningOutputTokens, incoming.ReasoningOutputTokens)
	merged.MessageCount = maxInt(current.MessageCount, incoming.MessageCount)
	merged.UserMessageCount = maxInt(current.UserMessageCount, incoming.UserMessageCount)
	merged.DurationSeconds = maxInt(current.DurationSeconds, incoming.DurationSeconds)
	merged.ActiveSeconds = maxInt(current.ActiveSeconds, incoming.ActiveSeconds)
	// agy can write usage to the WAL before the display name. Both
	// observations share the enum-based event ID, including on later scans
	// where the name is unavailable again.
	if current.Source == "antigravity-cli" && strings.HasPrefix(current.Model, "MODEL_") && !strings.HasPrefix(incoming.Model, "MODEL_") {
		merged.Model = incoming.Model
		merged.ModelFamily = incoming.ModelFamily
	}
	if merged.ModelFamily == "" {
		merged.ModelFamily = incoming.ModelFamily
	}
	if merged.LastMessageAt == nil ||
		(incoming.LastMessageAt != nil && incoming.LastMessageAt.After(*merged.LastMessageAt)) {
		merged.LastMessageAt = incoming.LastMessageAt
	}
	merged.SkillCounts = mergeCounts(current.SkillCounts, incoming.SkillCounts)
	if len(incoming.SkillTokens) > 0 {
		merged.SkillTokens = make(map[string]int64)
		for name, n := range current.SkillTokens {
			merged.SkillTokens[name] = n
		}
		for name, n := range incoming.SkillTokens {
			if old, ok := merged.SkillTokens[name]; !ok || n > old {
				merged.SkillTokens[name] = n
			}
		}
	}
	merged.MCPCounts = mergeCounts(current.MCPCounts, incoming.MCPCounts)
	merged.Skills = normalizeSkillList(append(append([]string(nil), current.Skills...), incoming.Skills...), merged.SkillCounts)
	// Each column took its own maximum, so the merged row can exceed both
	// inputs and its cost has to come from the merged tokens rather than from
	// either side's already-computed figure.
	merged.EstimatedCostCents = pricing.EstimateCostCentsWithTiers(
		merged.Model,
		merged.InputTokens,
		merged.OutputTokens,
		merged.CachedInputTokens,
		merged.CacheCreationInputTokens,
		merged.CacheCreation1hInputTokens,
		merged.ReasoningOutputTokens,
	)
	return merged
}

func normalizedLabel(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

// NormalizeName trims a skill or MCP server name and caps it at the same byte
// length the collector uses, so both sides agree on the grouping key.
func NormalizeName(raw string) string {
	name := strings.TrimSpace(raw)
	if len(name) > maxNormalizedNameBytes {
		name = name[:maxNormalizedNameBytes]
	}
	return name
}

func normalizeCounts(input map[string]int) map[string]int {
	if len(input) == 0 {
		return nil
	}
	out := make(map[string]int, len(input))
	for rawName, count := range input {
		name := NormalizeName(rawName)
		if name == "" || count <= 0 {
			continue
		}
		out[name] += count
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// normalizeSkillList unions the declared skill list with the keys of
// skill_counts. Skill token attribution fans out over this list, and a skill
// that only appears in the count map would otherwise be invisible.
func normalizeSkillList(skills []string, counts map[string]int) []string {
	seen := make(map[string]bool, len(skills)+len(counts))
	for _, raw := range skills {
		if name := NormalizeName(raw); name != "" {
			seen[name] = true
		}
	}
	for name := range counts {
		if name = NormalizeName(name); name != "" {
			seen[name] = true
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func mergeCounts(current, incoming map[string]int) map[string]int {
	if len(current) == 0 && len(incoming) == 0 {
		return nil
	}
	out := make(map[string]int, len(current)+len(incoming))
	for name, count := range current {
		out[name] = count
	}
	for name, count := range incoming {
		if count > out[name] {
			out[name] = count
		}
	}
	return out
}

func maxInt64(left, right int64) int64 {
	if right > left {
		return right
	}
	return left
}

func maxInt(left, right int) int {
	if right > left {
		return right
	}
	return left
}
