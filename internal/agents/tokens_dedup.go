package agents

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Token entry deduplication, content fingerprinting, and Codex Desktop
// inherited-replay reconciliation.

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

// Token keys are rollout-local. Collapse copies across rollouts only when
// the complete ancestry and running totals match. A missing child model is
// acceptable only in the inherited prefix before its first turn_context.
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
		if !isCodexSource(entry.Source) || entry.CodexRolloutKey == "" {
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
			if parent.firstEntry >= 0 {
				// Both indices must refer to the surviving rollout, even
				// when it has only inherited entries for this fingerprint.
				resolution.firstEntry = parent.firstEntry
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
		if !isCodexSource(candidate.Source) || candidate.CodexReplayFingerprint == "" ||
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

		if isUnknownModel(candidate.Model) {
			if !candidate.CodexInheritedReplay {
				continue
			}
		} else if strings.TrimSpace(candidate.Model) != resolution.model {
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
	_, _ = fmt.Fprintf(h, "%s|%d|%s|%d|%d|%d|%d", source, ts.UTC().UnixNano(), model, in, out, cached, reasoning)
	for _, x := range extra {
		_, _ = h.Write([]byte{'|'})
		_, _ = h.Write([]byte(x))
	}
	return source + ":" + hex.EncodeToString(h.Sum(nil)[:16])
}

// codexLikeTokenDedupKey fingerprints Codex token_count payloads without
// the local event timestamp. Codex fork/subagent replay can rewrite
// timestamps while preserving both last_token_usage and total_token_usage, so
// including wall-clock time lets replayed historical rows slip past
// deduplication.
func codexLikeTokenDedupKey(source, scope, model string, in, out, cached, cacheCreate, reasoning int64, totals ...int64) string {
	source = strings.TrimSpace(source)
	if source == "" {
		source = "codex"
	}
	h := sha256.New()
	if scope != "" {
		_, _ = fmt.Fprintf(h, "%s\x00", scope)
	}
	_, _ = fmt.Fprintf(h, "%s-token|%s|%d|%d|%d|%d|%d", source, model, in, out, cached, cacheCreate, reasoning)
	for _, total := range totals {
		_, _ = fmt.Fprintf(h, "|%d", total)
	}
	return source + ":" + hex.EncodeToString(h.Sum(nil)[:16])
}

// codexReplayFingerprint is deliberately secondary to DedupKey. It omits
// model, timestamp, path, and session identity so a model-less child replay can
// match the known-model ancestor, but is only populated when a running total is
// available to disambiguate otherwise-identical turns.
func codexReplayFingerprint(in, out, cached, cacheCreate, reasoning int64, totals ...int64) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "codex-replay|%d|%d|%d|%d|%d", in, out, cached, cacheCreate, reasoning)
	for _, total := range totals {
		_, _ = fmt.Fprintf(h, "|%d", total)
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
