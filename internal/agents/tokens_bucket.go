package agents

import (
	"cmp"
	"strings"
	"time"
)

// Half-hour bucketing, cross-parser bucket merging, and skill/MCP counter
// normalization shared by every parser.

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
		k := key{e.Source, cmp.Or(e.ModelID, e.Model), e.Project, bs}
		b, ok := m[k]
		if !ok {
			b = &BucketPayload{
				Source:      e.Source,
				Model:       e.Model,
				ModelID:     e.ModelID,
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
		if len(e.Skills) > 0 && isCodexSource(e.Source) {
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

// ModelKey keeps aggregation and event identity independent of late display names.
func (b BucketPayload) ModelKey() string {
	return cmp.Or(b.ModelID, b.Model)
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
// workspace branch and the cursor-hooks branch both emit Source="cursor")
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
		k := bucketKey{b.Hostname, b.Source, b.ModelKey(), b.Project, b.BucketStart}
		if idx, ok := merged[k]; ok {
			out[idx].InputTokens += b.InputTokens
			out[idx].OutputTokens += b.OutputTokens
			out[idx].CachedInputTokens += b.CachedInputTokens
			out[idx].CacheCreationInputTokens += b.CacheCreationInputTokens
			out[idx].CacheCreation1hInputTokens += min(b.CacheCreation1hInputTokens, b.CacheCreationInputTokens)
			out[idx].ReasoningOutputTokens += b.ReasoningOutputTokens
			out[idx].TotalTokens += b.TotalTokens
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
