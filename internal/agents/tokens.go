package agents

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Token entry aggregation shared by every parser: half-hour bucketing,
// per-key merging, deduplication, and the skill/MCP counters that ride
// along with a bucket.

var (
	errCursorSourceUnavailable      = errors.New("cursor source unavailable")
	errJSONLRecordTooLarge          = errors.New("JSONL record exceeds maximum byte limit")
	errFullReportOversizedJSONLLine = errJSONLRecordTooLarge
)

const defaultJSONLMaxLineBytes int64 = 128 * 1024 * 1024

type TokenEntry struct {
	Source            string
	Model             string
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
	// Kind classifies events for local autonomy metrics. Empty means "message".
	Kind string
	// HandoffEligible marks observable agent execution, such as tool calls,
	// commands, file edits, or browser actions. Autonomy tracking starts at the
	// first such event after the user's task handoff.
	HandoffEligible bool
	// AutonomousActivity marks events that can contribute to observed agent
	// driving time after handoff.
	AutonomousActivity bool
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
	// EditLines holds applied, deduped AI-authored edit deltas (code_metric_version=2)
	// for parsers that extract real edit lines from tool logs (Claude family today).
	// Empty for parsers without edit telemetry — those buckets get no codeline data.
	EditLines  []EditLineEntry
	CacheState json.RawMessage
	// fullReportStored marks a source whose raw rows were written to the
	// resumable full-report store instead of being retained in these slices.
	fullReportStored  bool
	fullReportSource  string
	fullReportSources []string
}

// releaseParseResult nils out the large slice/byte fields of a ParseResult so
// the GC can reclaim the underlying arrays once the caller has finished
// aggregating them. Called after AggregateToBuckets / sessionsFromResult to
// avoid holding every parser's raw TokenEntry/SessionEvent rows in memory for
// the duration of gatherAllUsageData + Ingest.
func releaseParseResult(r *ParseResult) {
	if r == nil {
		return
	}
	r.Entries = nil
	r.Buckets = nil
	r.Events = nil
	r.Sessions = nil
	r.EditLines = nil
	r.CacheState = nil
}

// RoundToHalfHour rounds a time down to the nearest half-hour boundary.
func RoundToHalfHour(t time.Time) time.Time {
	min := t.Minute()
	if min < 30 {
		min = 0
	} else {
		min = 30
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), min, 0, 0, t.Location())
}

func AggregateToBuckets(entries []TokenEntry) []BucketPayload {
	type key struct {
		Source      string
		Model       string
		Project     string
		BucketStart string
	}
	m := make(map[key]*BucketPayload)

	for _, e := range entries {
		bs := RoundToHalfHour(e.Timestamp).UTC().Format(time.RFC3339)
		k := key{e.Source, e.Model, e.Project, bs}
		b, ok := m[k]
		if !ok {
			b = &BucketPayload{
				Source:      e.Source,
				Model:       e.Model,
				Project:     e.Project,
				Skills:      normalizeSkills(e.Skills),
				BucketStart: bs,
			}
			m[k] = b
		}
		b.Skills = mergeSkills(b.Skills, e.Skills)
		// For Codex rollouts, attribute only usage after the read in the
		// current turn, before other sessions share this half-hour bucket.
		// Keep zeroes for tool-only entries: zero is different from unknown.
		if len(e.Skills) > 0 && e.Source == "codex" {
			if b.SkillTokens == nil {
				b.SkillTokens = make(map[string]int64)
			}
			total := e.InputTokens + e.OutputTokens + e.CachedInputTokens + e.CacheCreationInputTokens + e.ReasoningOutputTokens
			for _, name := range normalizeSkills(e.Skills) {
				b.SkillTokens[name] += total
			}
		}
		b.SkillCounts = mergeSkillCounts(b.SkillCounts, e.SkillCounts)
		b.MCPCounts = mergeMCPCounts(b.MCPCounts, e.MCPCounts)
		b.InputTokens += e.InputTokens
		b.OutputTokens += e.OutputTokens
		b.CachedInputTokens += e.CachedInputTokens
		b.CacheCreationInputTokens += e.CacheCreationInputTokens
		b.CacheCreation1hInputTokens += min(e.CacheCreation1hInputTokens, e.CacheCreationInputTokens)
		b.ReasoningOutputTokens += e.ReasoningOutputTokens
	}

	buckets := make([]BucketPayload, 0, len(m))
	for _, b := range m {
		buckets = append(buckets, *b)
	}
	return buckets
}

// mergeBucketsByKey collapses BucketPayloads that share the backend's bucket
// uniqueness key — (Hostname, Source, Model, Project, BucketStart) — by
// summing token counters. The backend's INSERT ... ON CONFLICT (user_id,
// hostname, source, model, project, bucket_start) DO UPDATE refuses to touch
// the same target row twice in a single statement, so any duplicate key in a
// batch returns "ON CONFLICT DO UPDATE command cannot affect row a second
// time" (PostgreSQL error 21000).
//
// AggregateToBuckets already deduplicates within one parser's output, but
// gatherAllUsageData runs AggregateToBuckets per parser and concatenates the
// results. Two parsers that emit the same `Source` string (today: the cursor
// CSV/workspace branch and the cursor-hooks branch both emit Source="cursor")
// can therefore produce two buckets with identical conflict keys, which is
// what trips the upsert. Calling this function once after the concatenation
// fixes it without forcing every parser to know about its siblings.
func mergeBucketsByKey(buckets []BucketPayload) []BucketPayload {
	if len(buckets) == 0 {
		return buckets
	}
	type bucketKey struct {
		Hostname    string
		Source      string
		Model       string
		Project     string
		BucketStart string
	}
	merged := make(map[bucketKey]int, len(buckets))
	out := make([]BucketPayload, 0, len(buckets))
	for _, b := range buckets {
		k := bucketKey{b.Hostname, b.Source, b.Model, b.Project, b.BucketStart}
		if idx, ok := merged[k]; ok {
			out[idx].InputTokens += b.InputTokens
			out[idx].OutputTokens += b.OutputTokens
			out[idx].CachedInputTokens += b.CachedInputTokens
			out[idx].CacheCreationInputTokens += b.CacheCreationInputTokens
			out[idx].CacheCreation1hInputTokens += min(b.CacheCreation1hInputTokens, b.CacheCreationInputTokens)
			out[idx].ReasoningOutputTokens += b.ReasoningOutputTokens
			out[idx].TotalTokens += b.TotalTokens
			out[idx].LinesAdded += b.LinesAdded
			out[idx].LinesDeleted += b.LinesDeleted
			out[idx].LinesNet += b.LinesNet
			if b.CodeMetricVersion > out[idx].CodeMetricVersion {
				out[idx].CodeMetricVersion = b.CodeMetricVersion
			}
			out[idx].Skills = mergeSkills(out[idx].Skills, b.Skills)
			out[idx].SkillCounts = mergeSkillCounts(out[idx].SkillCounts, b.SkillCounts)
			if len(b.SkillTokens) > 0 {
				if out[idx].SkillTokens == nil {
					out[idx].SkillTokens = make(map[string]int64)
				}
				for name, n := range b.SkillTokens {
					out[idx].SkillTokens[name] += n
				}
			}
			out[idx].MCPCounts = mergeMCPCounts(out[idx].MCPCounts, b.MCPCounts)
			continue
		}
		merged[k] = len(out)
		b.Skills = normalizeSkills(b.Skills)
		b.MCPCounts = normalizeMCPCounts(b.MCPCounts)
		out = append(out, b)
	}
	return out
}

func normalizeSkills(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		skill := strings.TrimSpace(raw)
		if skill == "" || seen[skill] {
			continue
		}
		if len(skill) > 100 {
			skill = skill[:100]
		}
		seen[skill] = true
		out = append(out, skill)
	}
	return out
}

func mergeSkills(a, b []string) []string {
	if len(a) == 0 {
		return normalizeSkills(b)
	}
	if len(b) == 0 {
		return normalizeSkills(a)
	}
	return normalizeSkills(append(append([]string{}, a...), b...))
}

// normalizeSkillName applies the same trim / empty-drop / 100-char cap used by
// normalizeSkills so a skill key recorded in SkillCounts matches its presence
// entry in the Skills list byte-for-byte. This upholds the §4.1 invariant: the
// backend MV expands unnest(skills) and looks up skill_counts ->> skill, so the
// count key and the presence name must be identical after normalization.
func normalizeSkillName(raw string) string {
	skill := strings.TrimSpace(raw)
	if skill == "" {
		return ""
	}
	if len(skill) > 100 {
		skill = skill[:100]
	}
	return skill
}

// mergeSkillCounts adds the per-skill invocation counts from b into a and
// returns the merged map. Keys are normalized with normalizeSkillName so they
// align with the normalized presence list. Non-positive counts are dropped.
// Returns nil when the result is empty so omitempty keeps the payload lean for
// sources (Codex, OpenCode, …) that never count invocations.
func mergeSkillCounts(a, b map[string]int) map[string]int {
	return mergeCountMaps(a, b, normalizeSkillName)
}

func normalizeMCPServerName(raw string) string {
	server := strings.TrimSpace(raw)
	if server == "" {
		return ""
	}
	if len(server) > 100 {
		server = server[:100]
	}
	return server
}

func normalizeMCPCounts(in map[string]int) map[string]int {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]int, len(in))
	for name, n := range in {
		if n <= 0 {
			continue
		}
		key := normalizeMCPServerName(name)
		if key == "" {
			continue
		}
		out[key] += n
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func mergeMCPCounts(a, b map[string]int) map[string]int {
	return mergeCountMaps(a, b, normalizeMCPServerName)
}

func mergeCountMaps(a, b map[string]int, normalizeName func(string) string) map[string]int {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := make(map[string]int, len(a)+len(b))
	for _, src := range []map[string]int{a, b} {
		for name, n := range src {
			if n <= 0 {
				continue
			}
			key := normalizeName(name)
			if key == "" {
				continue
			}
			out[key] += n
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// mergeSkillCountsMax folds b's per-skill counts into a, keeping the LARGER
// count per skill (not the sum) and the union of skill keys. Keys are
// normalized with normalizeSkillName so they align with the normalized
// presence list. Non-positive counts are dropped.
//
// This is the correct semantic when reconciling multiple streamed rows that
// share one stable upstream message id (msg.id): each row is a re-flush /
// partial view of the SAME assistant turn, so a skill invoked once in that
// turn appears with count 1 in several rows — summing would over-count it.
// Taking the per-skill max collapses re-flushed copies of the same invocation
// to a single count while still preserving DISTINCT skills that happened to be
// emitted on different rows of the same msg.id (the union of keys). Repeats of
// the same skill within ONE row are already folded into that row's own
// SkillCounts by countSkillToolUses, so the per-row count itself is faithful.
func mergeSkillCountsMax(a, b map[string]int) map[string]int {
	return mergeCountMapsMax(a, b, normalizeSkillName)
}

func mergeMCPCountsMax(a, b map[string]int) map[string]int {
	return mergeCountMapsMax(a, b, normalizeMCPServerName)
}

func mergeCountMapsMax(a, b map[string]int, normalizeName func(string) string) map[string]int {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := make(map[string]int, len(a)+len(b))
	for _, src := range []map[string]int{a, b} {
		for name, n := range src {
			if n <= 0 {
				continue
			}
			key := normalizeName(name)
			if key == "" {
				continue
			}
			if n > out[key] {
				out[key] = n
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

type codexRolloutNode struct {
	parentKey    string
	seen         bool
	conflict     bool
	fingerprints map[string]*codexReplayFingerprintIndex
}

type codexReplayFingerprintIndex struct {
	model          string
	ambiguousModel bool
	firstEntry     int
	firstNonReplay int
}

type codexReplayLineageValidation struct {
	state uint8
	valid bool
}

type codexReplayResolutionKey struct {
	rolloutKey  string
	fingerprint string
}

type codexReplayResolution struct {
	valid          bool
	model          string
	ambiguousModel bool
	firstEntry     int
	firstNonReplay int
}

type codexReplayEntryAccessor struct {
	entries      []TokenEntry
	observeEntry func()
}

// at is the single TokenEntry inspection point for replay deduplication. Tests
// use its observer to guard against reintroducing per-candidate ancestor scans.
func (a codexReplayEntryAccessor) at(idx int) *TokenEntry {
	if a.observeEntry != nil {
		a.observeEntry()
	}
	return &a.entries[idx]
}

// dedupeCodexInheritedReplay reconciles the one Codex Desktop replay shape
// that the model-aware DedupKey intentionally cannot collapse: a modern child
// rollout can copy ancestor token_count rows before its first turn_context,
// leaving the copied rows model-less ("unknown") while the original ancestor
// has a real model. Only lineage-proven, model-less inherited rows participate;
// every ambiguous or incomplete graph is kept fail-safe.
func dedupeCodexInheritedReplay(entries []TokenEntry) []TokenEntry {
	return dedupeCodexInheritedReplayWithEntryAccessObserver(entries, nil)
}

// dedupeCodexInheritedReplayWithEntryAccessObserver exposes one deterministic
// complexity signal for tests: observeEntry is called for every TokenEntry
// inspection performed by replay deduplication.
func dedupeCodexInheritedReplayWithEntryAccessObserver(entries []TokenEntry, observeEntry func()) []TokenEntry {
	if len(entries) == 0 {
		return entries
	}
	entryAccessor := codexReplayEntryAccessor{entries: entries, observeEntry: observeEntry}

	// Build each rollout's known-model fingerprint summaries once. Candidate
	// resolution below reads these indexes instead of rescanning ancestor entry
	// slices for every inherited row.
	nodes := make(map[string]*codexRolloutNode)
	for idx := range entries {
		entry := entryAccessor.at(idx)
		if entry.Source != "codex" || entry.CodexRolloutKey == "" {
			continue
		}
		node := nodes[entry.CodexRolloutKey]
		if node == nil {
			node = &codexRolloutNode{fingerprints: make(map[string]*codexReplayFingerprintIndex)}
			nodes[entry.CodexRolloutKey] = node
		}
		if !node.seen {
			node.parentKey = entry.CodexParentRolloutKey
			node.seen = true
		} else if node.parentKey != entry.CodexParentRolloutKey {
			node.conflict = true
		}

		if entry.CodexReplayFingerprint == "" || isUnknownModel(entry.Model) {
			continue
		}
		fingerprint := node.fingerprints[entry.CodexReplayFingerprint]
		if fingerprint == nil {
			fingerprint = &codexReplayFingerprintIndex{
				model:          strings.TrimSpace(entry.Model),
				firstEntry:     idx,
				firstNonReplay: -1,
			}
			node.fingerprints[entry.CodexReplayFingerprint] = fingerprint
		} else if fingerprint.model != strings.TrimSpace(entry.Model) {
			fingerprint.ambiguousModel = true
		}
		if !entry.CodexInheritedReplay && fingerprint.firstNonReplay < 0 {
			fingerprint.firstNonReplay = idx
		}
	}

	lineageValidation := make(map[string]codexReplayLineageValidation, len(nodes))
	var lineageValid func(string) bool
	lineageValid = func(rolloutKey string) bool {
		validation := lineageValidation[rolloutKey]
		switch validation.state {
		case 1:
			return false
		case 2:
			return validation.valid
		}

		lineageValidation[rolloutKey] = codexReplayLineageValidation{state: 1}
		node := nodes[rolloutKey]
		valid := node != nil && !node.conflict && codexRolloutKeyHome(rolloutKey) != ""
		if valid && node.parentKey != "" {
			valid = codexRolloutKeyHome(node.parentKey) == codexRolloutKeyHome(rolloutKey) && lineageValid(node.parentKey)
		}
		lineageValidation[rolloutKey] = codexReplayLineageValidation{state: 2, valid: valid}
		return valid
	}

	// A nested replay repeats the same ancestor fingerprints at every level.
	// Memoizing (rollout, fingerprint) keeps each such ancestry resolution to one
	// lineage walk while retaining the complete-chain fail-safe validation.
	resolutionMemo := make(map[codexReplayResolutionKey]codexReplayResolution)
	var resolveAncestors func(string, string) codexReplayResolution
	resolveAncestors = func(rolloutKey, fingerprint string) codexReplayResolution {
		key := codexReplayResolutionKey{rolloutKey: rolloutKey, fingerprint: fingerprint}
		if resolution, ok := resolutionMemo[key]; ok {
			return resolution
		}
		resolution := codexReplayResolution{
			valid:          lineageValid(rolloutKey),
			firstEntry:     -1,
			firstNonReplay: -1,
		}
		if !resolution.valid {
			resolutionMemo[key] = resolution
			return resolution
		}

		node := nodes[rolloutKey]
		if indexed := node.fingerprints[fingerprint]; indexed != nil {
			resolution.model = indexed.model
			resolution.ambiguousModel = indexed.ambiguousModel
			resolution.firstEntry = indexed.firstEntry
			resolution.firstNonReplay = indexed.firstNonReplay
		}
		if node.parentKey != "" {
			parent := resolveAncestors(node.parentKey, fingerprint)
			if !parent.valid {
				resolution.valid = false
				resolutionMemo[key] = resolution
				return resolution
			}
			if resolution.model == "" {
				resolution.model = parent.model
			} else if parent.model != "" && resolution.model != parent.model {
				resolution.ambiguousModel = true
			}
			resolution.ambiguousModel = resolution.ambiguousModel || parent.ambiguousModel
			if resolution.firstEntry < 0 {
				resolution.firstEntry = parent.firstEntry
			}
			if resolution.firstNonReplay < 0 {
				resolution.firstNonReplay = parent.firstNonReplay
			}
		}
		resolutionMemo[key] = resolution
		return resolution
	}

	keep := make([]bool, len(entries))
	for idx := range keep {
		keep[idx] = true
	}

	for idx := range entries {
		candidate := entryAccessor.at(idx)
		if candidate.Source != "codex" || !candidate.CodexInheritedReplay ||
			!isUnknownModel(candidate.Model) || candidate.CodexReplayFingerprint == "" ||
			candidate.CodexRolloutKey == "" || candidate.CodexParentRolloutKey == "" {
			continue
		}

		candidateNode := nodes[candidate.CodexRolloutKey]
		if candidateNode == nil || candidateNode.parentKey != candidate.CodexParentRolloutKey || !lineageValid(candidate.CodexRolloutKey) {
			continue
		}

		resolution := resolveAncestors(candidate.CodexParentRolloutKey, candidate.CodexReplayFingerprint)
		if !resolution.valid || resolution.model == "" || resolution.ambiguousModel || resolution.firstEntry < 0 {
			continue
		}

		targetIdx := resolution.firstEntry
		if resolution.firstNonReplay >= 0 {
			targetIdx = resolution.firstNonReplay
		}
		target := entryAccessor.at(targetIdx)
		target.Skills = mergeSkills(target.Skills, candidate.Skills)
		target.SkillCounts = mergeSkillCountsMax(target.SkillCounts, candidate.SkillCounts)
		target.MCPCounts = mergeMCPCountsMax(target.MCPCounts, candidate.MCPCounts)
		keep[idx] = false
	}

	out := entries[:0]
	for idx := range entries {
		if keep[idx] {
			out = append(out, *entryAccessor.at(idx))
		}
	}
	return out
}

func isUnknownModel(model string) bool {
	model = strings.TrimSpace(model)
	return model == "" || strings.EqualFold(model, "unknown")
}

// dedupeTokenEntriesByKey collapses entries sharing the same DedupKey, keeping
// the one with the largest token total. Skill counts are reconciled separately
// from the token total (see below) so they are never dropped just because a
// sibling row won the token comparison.
//
// Two parser families share this function:
//
//   - Content-fingerprint keys (Codex, Cursor, Gemini CLI, Hermes, …) hash
//     the usage tuple into the key itself, so any two entries that collide on
//     DedupKey are byte-identical. Largest-wins reduces to first-seen and is a
//     no-op.
//
//   - Stable-upstream-id keys (Claude Code, Claude App, OpenClaw, Amp,
//     Antigravity, OpenCode, Copilot) use a provider-supplied id
//     (msg.id, request id, span id, …). Most of the time colliding entries
//     are byte-identical fork copies. But a few upstream clients (notably
//     OpenRouter-routed Claude Code for K2.6 / DeepSeek-v4-pro / GPT-5.4 /
//     GLM) re-flush the same id several times during streaming, with the
//     first N rows carrying usage=0/0/0/0 and only the last row carrying
//     the real counts. Largest-wins picks the real-usage row; first-seen
//     would silently drop it.
//
// Largest-wins is therefore the correct global contract for TOKENS: a strict
// super-set of first-seen that is byte-equivalent for the fingerprint family
// and correct for the stable-id family.
//
// Skill counts, however, are NOT a property of the winning token row. A single
// assistant turn (one msg.id) can stream across several rows, each carrying a
// DIFFERENT Skill tool_use block (one row invokes "search", the next
// "write-docs"); the highest-token row may carry neither. If we
// simply adopted the winning row's SkillCounts we would drop every other row's
// invocation (an UNDERCOUNT, and its name would vanish from the presence list
// too). Conversely, summing across rows would OVERCOUNT a single invocation
// that was merely re-flushed. So for every set of entries sharing a DedupKey we
// fold their SkillCounts with mergeSkillCountsMax (union of keys, per-skill max)
// and union their presence Skills, then attach the reconciled values to the
// surviving (largest-token) entry. This keeps the §4.1 invariant intact: every
// counted skill in the kept entry also appears in its presence list.
func dedupeTokenEntriesByKey(entries []TokenEntry) []TokenEntry {
	seen := make(map[string]int)
	out := entries[:0]
	for _, entry := range entries {
		if entry.DedupKey == "" {
			out = append(out, entry)
			continue
		}
		if idx, ok := seen[entry.DedupKey]; ok {
			prev := out[idx]
			// Reconcile skill counts / presence across all rows of this key,
			// independently of which row wins the token comparison.
			mergedCounts := mergeSkillCountsMax(prev.SkillCounts, entry.SkillCounts)
			mergedMCPCounts := mergeMCPCountsMax(prev.MCPCounts, entry.MCPCounts)
			mergedSkills := mergeSkills(prev.Skills, entry.Skills)
			prevTotal := prev.InputTokens + prev.OutputTokens + prev.CachedInputTokens + prev.CacheCreationInputTokens + prev.ReasoningOutputTokens
			newTotal := entry.InputTokens + entry.OutputTokens + entry.CachedInputTokens + entry.CacheCreationInputTokens + entry.ReasoningOutputTokens
			if newTotal > prevTotal {
				out[idx] = entry
			}
			out[idx].SkillCounts = mergedCounts
			out[idx].MCPCounts = mergedMCPCounts
			out[idx].Skills = mergedSkills
			continue
		}
		seen[entry.DedupKey] = len(out)
		out = append(out, entry)
	}
	return out
}

// contentDedupKey fingerprints an entry that has no stable upstream ID.
//
// Two rules for callers:
//   - source must not be empty. The result is namespaced as "<source>:" so
//     keys cannot collide across sources.
//   - Do not put sessionId, file paths, or anything else that changes when a
//     session is forked into extra. Only content fields that survive the copy
//     belong there: role, kind, turn index, total tokens.
//
// The point is that (ts, model, in, out, cached, reasoning) for one turn is
// byte-identical in both halves of a forked session, so the duplicate lands on
// the same key and dedupeTokenEntriesByKey folds it away.
func contentDedupKey(source string, ts time.Time, model string, in, out, cached, reasoning int64, extra ...string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%d|%s|%d|%d|%d|%d", source, ts.UTC().UnixNano(), model, in, out, cached, reasoning)
	for _, x := range extra {
		h.Write([]byte{'|'})
		h.Write([]byte(x))
	}
	return source + ":" + hex.EncodeToString(h.Sum(nil)[:16])
}

// codexLikeTokenDedupKey fingerprints Codex token_count payloads without
// the local event timestamp. Codex fork/subagent replay can rewrite
// timestamps while preserving both last_token_usage and total_token_usage, so
// including wall-clock time lets replayed historical rows slip past
// deduplication.
func codexLikeTokenDedupKey(source, model string, in, out, cached, cacheCreate, reasoning int64, totals ...int64) string {
	source = strings.TrimSpace(source)
	if source == "" {
		source = "codex"
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s-token|%s|%d|%d|%d|%d|%d", source, model, in, out, cached, cacheCreate, reasoning)
	for _, total := range totals {
		fmt.Fprintf(h, "|%d", total)
	}
	return source + ":" + hex.EncodeToString(h.Sum(nil)[:16])
}

// codexReplayFingerprint is deliberately secondary to DedupKey. It omits
// model, timestamp, path, and session identity so a model-less child replay can
// match the known-model ancestor, but is only populated when a running total is
// available to disambiguate otherwise-identical turns.
func codexReplayFingerprint(in, out, cached, cacheCreate, reasoning int64, totals ...int64) string {
	h := sha256.New()
	fmt.Fprintf(h, "codex-replay|%d|%d|%d|%d|%d", in, out, cached, cacheCreate, reasoning)
	for _, total := range totals {
		fmt.Fprintf(h, "|%d", total)
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

type codexLikeUsageTotals struct {
	input         int64
	output        int64
	cached        int64
	cacheCreation int64
	reasoning     int64
	total         int64
}

func (t codexLikeUsageTotals) sum() int64 {
	return t.input + t.output + t.cached + t.cacheCreation + t.reasoning
}

func codexLikeTotalsFromUsage(totalUsage map[string]interface{}) (codexLikeUsageTotals, bool) {
	if totalUsage == nil {
		return codexLikeUsageTotals{}, false
	}
	t := codexLikeUsageTotals{
		input:         jsonInt64(totalUsage, "input_tokens"),
		output:        jsonInt64(totalUsage, "output_tokens"),
		cached:        jsonInt64(totalUsage, "cached_input_tokens") + jsonInt64(totalUsage, "cache_read_input_tokens"),
		cacheCreation: jsonInt64(totalUsage, "cache_creation_input_tokens"),
		reasoning:     jsonInt64(totalUsage, "reasoning_output_tokens"),
		total:         jsonInt64(totalUsage, "total_tokens"),
	}
	return t, t.sum() > 0 || t.total > 0
}

func codexReplayTotalsComplete(totalUsage map[string]interface{}) bool {
	if totalUsage == nil {
		return false
	}
	for _, key := range []string{"input_tokens", "output_tokens", "total_tokens"} {
		switch totalUsage[key].(type) {
		case float64, int64, json.Number:
		default:
			return false
		}
	}
	return true
}

// formatInt is a tiny convenience so callers can append numeric fields to
// contentDedupKey's extra slice without each parser importing strconv.
func formatInt(n int64) string { return strconv.FormatInt(n, 10) }

// dedupeEventsByEventID collapses SessionEvents that share the same
// (Source, EventID) — typically a fork copy reusing the upstream provider's
// message id under a different SessionID/file. First occurrence (sorted by
// Timestamp, then SessionID for determinism) wins, so the original session
// keeps the pre-fork events and the fork session retains only its post-fork
// additions. Events with empty EventID are passed through unchanged so
// parsers that don't expose a stable id keep their pre-existing behavior.
func dedupeEventsByEventID(events []SessionEvent) []SessionEvent {
	if len(events) == 0 {
		return events
	}

	indexed := make([]int, len(events))
	for i := range indexed {
		indexed[i] = i
	}
	sort.SliceStable(indexed, func(a, b int) bool {
		ea, eb := events[indexed[a]], events[indexed[b]]
		if !ea.Timestamp.Equal(eb.Timestamp) {
			return ea.Timestamp.Before(eb.Timestamp)
		}
		return ea.SessionID < eb.SessionID
	})

	keep := make([]bool, len(events))
	seen := make(map[string]bool, len(events))
	for _, idx := range indexed {
		ev := events[idx]
		if ev.EventID == "" {
			keep[idx] = true
			continue
		}
		key := ev.Source + "\x00" + ev.EventID
		if seen[key] {
			continue
		}
		seen[key] = true
		keep[idx] = true
	}

	out := events[:0]
	for i, ev := range events {
		if keep[i] {
			out = append(out, ev)
		}
	}
	return out
}

func ExtractSessions(events []SessionEvent, source string) []SessionPayload {
	events = dedupeEventsByEventID(events)
	type groupKey struct {
		source    string
		sessionID string
	}
	groups := make(map[groupKey][]SessionEvent)
	for _, e := range events {
		e.Source = sessionEventSource(source, e)
		groups[groupKey{source: e.Source, sessionID: e.SessionID}] = append(groups[groupKey{source: e.Source, sessionID: e.SessionID}], e)
	}

	var sessions []SessionPayload
	for key, evts := range groups {
		sort.Slice(evts, func(i, j int) bool {
			return evts[i].Timestamp.Before(evts[j].Timestamp)
		})

		first := evts[0]
		last := evts[len(evts)-1]
		durationSeconds := int(last.Timestamp.Sub(first.Timestamp).Seconds())
		var skills []string

		var activeSeconds int
		var turnStart, turnEnd *time.Time
		waitingForFirstResponse := false

		for _, ev := range evts {
			if ev.Role == "user" {
				if turnStart != nil && turnEnd != nil && turnEnd.After(*turnStart) {
					activeSeconds += int(turnEnd.Sub(*turnStart).Seconds())
				}
				turnStart = nil
				turnEnd = nil
				waitingForFirstResponse = true
			} else if waitingForFirstResponse {
				ts := ev.Timestamp
				turnStart = &ts
				turnEnd = &ts
				waitingForFirstResponse = false
			} else if turnStart != nil {
				ts := ev.Timestamp
				turnEnd = &ts
			}
		}
		if turnStart != nil && turnEnd != nil && turnEnd.After(*turnStart) {
			activeSeconds += int(turnEnd.Sub(*turnStart).Seconds())
		}

		promptHours := make([]int, 24)
		userMessageCount := 0
		for _, ev := range evts {
			skills = mergeSkills(skills, ev.Skills)
			if ev.Role == "user" && !ev.Synthetic {
				userMessageCount++
				promptHours[ev.Timestamp.UTC().Hour()]++
			}
		}

		hash := sha256.Sum256([]byte(key.sessionID))
		sessionHash := hex.EncodeToString(hash[:])[:16]

		sessions = append(sessions, SessionPayload{
			Source:           first.Source,
			Project:          first.Project,
			Skills:           skills,
			SessionHash:      sessionHash,
			Hostname:         "", // filled by caller
			FirstMessageAt:   first.Timestamp.UTC().Format(time.RFC3339),
			LastMessageAt:    last.Timestamp.UTC().Format(time.RFC3339),
			DurationSeconds:  durationSeconds,
			ActiveSeconds:    activeSeconds,
			MessageCount:     len(evts),
			UserMessageCount: userMessageCount,
			UserPromptHours:  promptHours,
		})
	}
	return sessions
}

func sessionEventSource(fallback string, ev SessionEvent) string {
	if ev.Source != "" {
		return ev.Source
	}
	return fallback
}

func appendFullReportResultSource(sources []string, source string) []string {
	source = strings.TrimSpace(source)
	if source == "" {
		return sources
	}
	for _, existing := range sources {
		if existing == source {
			return sources
		}
	}
	sources = append(sources, source)
	sort.Strings(sources)
	return sources
}
