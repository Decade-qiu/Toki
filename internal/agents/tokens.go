package agents

import (
	"encoding/json"
	"errors"
	"time"
)

// Core token/session data models shared by every parser. Aggregation,
// deduplication, and session extraction live in tokens_bucket.go,
// tokens_dedup.go, and tokens_session.go.

var errJSONLRecordTooLarge = errors.New("JSONL record exceeds maximum byte limit")

const defaultJSONLMaxLineBytes int64 = 128 * 1024 * 1024

type TokenEntry struct {
	Source string
	Model  string
	// ModelID is a stable bucket key when the display name can arrive later.
	ModelID           string `json:"modelId,omitempty"`
	Project           string
	Skills            []string
	SkillCounts       map[string]int
	MCPCounts         map[string]int
	Timestamp         time.Time
	InputTokens       int64
	OutputTokens      int64
	CachedInputTokens int64
	// CacheCreationInputTokens is Anthropic's cache_creation_input_tokens — the
	// prompt prefix written to the cache this turn, billed at ~1.25x input. It is
	// a DISTINCT, non-overlapping token category from input/cached(read)/output.
	// Claude-family parsers populate it when the local transcript exposes the
	// field (Anthropic is the only family that bills a separate cache-write tier);
	// other parsers leave it 0 (Codex/OpenAI have no cache-write charge; a few
	// parsers historically fold cache writes into InputTokens). Kept out of
	// OutputTokens.
	CacheCreationInputTokens int64
	// CacheCreation1hInputTokens is the subset of CacheCreationInputTokens
	// written with a 1-hour ephemeral TTL (billed at 2.0x input for Anthropic
	// rather than 1.25x). It is NOT added to TotalTokens a second time.
	CacheCreation1hInputTokens int64
	ReasoningOutputTokens      int64
	DedupKey                   string `json:"dedupKey,omitempty"`
	// CodexReplayFingerprint is a model-agnostic fingerprint used only to
	// reconcile inherited Codex Desktop subagent history with its ancestors.
	// DedupKey remains model-aware and keeps its existing global contract.
	CodexReplayFingerprint string `json:"codexReplayFingerprint,omitempty"`
	CodexRolloutKey        string `json:"codexRolloutKey,omitempty"`
	CodexParentRolloutKey  string `json:"codexParentRolloutKey,omitempty"`
	CodexInheritedReplay   bool   `json:"codexInheritedReplay,omitempty"`
}

type SessionEvent struct {
	SessionID string
	Source    string
	Project   string
	Skills    []string
	Timestamp time.Time
	Role      string // "user" or "assistant"
	// Synthetic events are session boundaries inferred from metadata rather
	// than real user prompts. They still shape duration/active-time, but do
	// not count as user interventions.
	Synthetic bool
	// EventID is the upstream provider's stable, fork-stable message id.
	// Forked sessions reuse the same EventID for pre-fork messages even
	// though they live under a different SessionID/file, so ExtractSessions
	// uses (Source, EventID) to collapse duplicates before grouping. Leave
	// empty when the parser has no stable per-event id; such events skip
	// dedup and behave like before.
	EventID string
	// Branch marks events read from a forked/branched conversation database
	// (such as AntiGravity parent_references) so original conversations win
	// cross-file EventID deduplication even when a fork sorts earlier.
	Branch bool `json:"branch,omitempty"`
}

type ParseResult struct {
	Entries  []TokenEntry
	Buckets  []BucketPayload
	Events   []SessionEvent
	Sessions []SessionPayload
	// Degraded means the parser returned usable incremental data, but it is not
	// fresh enough to be trusted for destructive full-sync replacement.
	Degraded       bool
	DegradedReason string
	CacheState     json.RawMessage
}

// releaseParseResult nils out the large slice/byte fields of a ParseResult so
// the GC can reclaim the underlying arrays once the caller has finished
// aggregating them. Called after AggregateToBuckets / sessionsFromResult to
// avoid holding every parser's raw TokenEntry/SessionEvent rows in memory for
// the duration of gatherAllUsageData.
func releaseParseResult(r *ParseResult) {
	if r == nil {
		return
	}
	r.Entries = nil
	r.Buckets = nil
	r.Events = nil
	r.Sessions = nil
	r.CacheState = nil
}
