package sources

import (
	"testing"
	"time"

	"github.com/decade-app/decade/internal/agents"
	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/pricing"
	"github.com/decade-app/decade/internal/store/localfiles"
)

// The fixture below exercises, end to end, the six places where a naive
// aggregation diverges from the semantics the menu bar is supposed to show:
// per-column maximum on repeated bucket reports, session deduplication that
// ignores the project, window attribution by first message, skill fan-out,
// composite `agent@wrapper` sources, and a timeline driven only by bucket rows.
func parityFixture(now time.Time) agents.Result {
	stamp := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	today := stamp(now.Add(-2 * time.Hour))
	// An hour earlier than "exactly 24h ago" so it lands inside the previous
	// 1D window, which is half-open at now-24h.
	yesterday := stamp(now.Add(-25 * time.Hour))
	beforeMidnight := stamp(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Add(-30 * time.Minute))

	return agents.Result{
		Buckets: []agents.BucketPayload{
			{Source: "codex", Model: "gpt-5.6-sol", Project: "decade", BucketStart: today, Hostname: "mac-a",
				InputTokens: 1000, OutputTokens: 100},
			{Source: "codex", Model: "gpt-5.6-sol", Project: "decade", BucketStart: today, Hostname: "mac-a",
				InputTokens: 900, OutputTokens: 300, CachedInputTokens: 50},
			{Source: "codex", Model: "gpt-5.6-sol", Project: "decade", BucketStart: today, Hostname: "mac-b",
				InputTokens: 10, OutputTokens: 10},
			{Source: "claude-code", Model: "claude-sonnet-4-5", Project: "decade", BucketStart: today, Hostname: "mac-a",
				InputTokens: 400, OutputTokens: 40,
				Skills:      []string{"review", "refactor"},
				SkillCounts: map[string]int{"review": 2, "refactor": 3},
				MCPCounts:   map[string]int{"github": 4}},
			{Source: "claude-code@proxy", Model: "claude-sonnet-4-5", Project: "decade", BucketStart: today, Hostname: "mac-a",
				InputTokens: 600, OutputTokens: 60, MCPCounts: map[string]int{"github": 1}},
			{Source: "codex", Model: "gpt-5.6-sol", Project: "decade", BucketStart: yesterday, Hostname: "mac-a",
				InputTokens: 70, OutputTokens: 30},
		},
		Sessions: []agents.SessionPayload{
			{Source: "codex", Project: "decade", SessionHash: "session-a", Hostname: "mac-a",
				FirstMessageAt: beforeMidnight, LastMessageAt: today,
				MessageCount: 8, UserMessageCount: 3, DurationSeconds: 120, ActiveSeconds: 90},
			{Source: "codex", Project: "other-project", SessionHash: "session-a", Hostname: "mac-a",
				FirstMessageAt: beforeMidnight, LastMessageAt: today,
				MessageCount: 11, UserMessageCount: 2, DurationSeconds: 150, ActiveSeconds: 60},
			{Source: "claude-code@proxy", Project: "decade", SessionHash: "session-b", Hostname: "mac-a",
				FirstMessageAt: today, MessageCount: 4, UserMessageCount: 1},
		},
	}
}

func TestAgentLogsMatchAggregationSemantics(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 25, 12, 0, 0, 0, time.Local)
	events, err := convertAgentResult(parityFixture(now))
	if err != nil {
		t.Fatal(err)
	}

	// Two reports of the same bucket collapse to one row that takes the
	// maximum of every column, not the larger of the two rows.
	var codexToday int64
	for _, event := range events {
		if event.Hostname == "mac-a" && event.Source == "codex" && event.Timestamp.Day() == now.Day() {
			codexToday = event.TotalTokens()
		}
	}
	if codexToday != 1000+300+50 {
		t.Fatalf("per-column maximum = %d, want %d", codexToday, 1000+300+50)
	}

	snapshot := analytics.Build(events, nil, now, nil)
	day := snapshot.Periods["day"]

	// mac-a codex 1350 + mac-b codex 20 + claude-code 440 + proxy 660.
	if day.Totals.Total != 2470 {
		t.Fatalf("day tokens = %d, want 2470", day.Totals.Total)
	}
	// The codex session began 30 minutes before midnight, so it belongs to
	// yesterday's window even though its last message is today. Only the
	// claude-code session is inside today.
	if day.Sessions != 1 || day.Messages != 4 || day.UserMessages != 1 {
		t.Fatalf("sessions = %d, messages = %d, user messages = %d", day.Sessions, day.Messages, day.UserMessages)
	}

	// Both codex session rows carry the same hash on the same host, so they
	// are one session whose counters take the maximum of each column; the
	// project difference is deliberately not part of the key.
	week := snapshot.Periods["week"]
	if week.Sessions != 2 || week.Messages != 11+4 || week.UserMessages != 3+1 {
		t.Fatalf("week sessions = %d, messages = %d, user messages = %d", week.Sessions, week.Messages, week.UserMessages)
	}
	if week.DurationSeconds != 150 || week.ActiveSeconds != 90 {
		t.Fatalf("duration = %ds, active = %ds", week.DurationSeconds, week.ActiveSeconds)
	}

	// Composite sources fold into the base agent, which carries the full
	// volume, with the wrapper repeated as a nested row.
	var claude *analytics.Breakdown
	for index := range day.BySource {
		if day.BySource[index].Name == "claude-code" {
			claude = &day.BySource[index]
		}
	}
	if claude == nil || claude.Tokens != 1100 || claude.Sessions != 1 {
		t.Fatalf("claude-code = %#v", claude)
	}
	if len(claude.Via) != 1 || claude.Via[0].Name != "proxy" || claude.Via[0].Tokens != 660 {
		t.Fatalf("via = %#v", claude.Via)
	}

	// Skill tokens are fanned out, so they intentionally exceed the bucket's
	// own token count, while invocations come from the per-skill counters.
	if len(day.Skills) != 2 {
		t.Fatalf("skills = %#v", day.Skills)
	}
	for _, skill := range day.Skills {
		if skill.Tokens != 440 || skill.ActiveDays != 1 {
			t.Fatalf("skill %s = %#v", skill.Name, skill)
		}
	}

	if len(day.MCPTools) != 1 || day.MCPTools[0].Name != "github" || day.MCPTools[0].Count != 5 {
		t.Fatalf("mcp = %#v", day.MCPTools)
	}

	// Yesterday's bucket is the whole previous 1D window.
	if !day.HasPrevious || day.PreviousTotals.Total != 100 {
		t.Fatalf("previous window = %#v", day.PreviousTotals)
	}
	if day.DeltaTokensPercent != 2370 {
		t.Fatalf("delta = %v, want 2370", day.DeltaTokensPercent)
	}
	if all := snapshot.Periods["all"]; all.HasPrevious {
		t.Fatal("all time must not carry a comparison window")
	}

	// Cost is rounded once per bucket and only then summed.
	var expectedCost int64
	for _, event := range events {
		expectedCost += pricing.EstimateCostCents(
			event.Model,
			event.InputTokens,
			event.OutputTokens,
			event.CachedInputTokens,
			event.CacheCreationInputTokens,
			event.ReasoningOutputTokens,
		)
	}
	if snapshot.Periods["all"].Totals.CostCents != expectedCost {
		t.Fatalf("cost = %d, want %d", snapshot.Periods["all"].Totals.CostCents, expectedCost)
	}
}

func TestAgentLogsRejectUnparsableTimestamps(t *testing.T) {
	t.Parallel()
	result := agents.Result{
		Buckets: []agents.BucketPayload{{Source: "codex", Model: "gpt-5", BucketStart: "not-a-time"}},
	}
	if _, err := convertAgentResult(result); err == nil {
		t.Fatal("expected an error for an unparsable bucketStart")
	}
}

func TestAntigravityCLILateModelNameSurvivesMerge(t *testing.T) {
	store, err := localfiles.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const model = "Claude Sonnet 4.6 (Thinking)"
	bucket := agents.BucketPayload{
		Source: "antigravity-cli", Project: "antigravity-cli", Hostname: "mac",
		BucketStart: "2026-12-14T08:30:00Z", ModelID: "MODEL_1401",
	}
	// The generator row arrives after the first scan. Losing it later
	// must not downgrade the stored model or its price.
	for i, name := range []string{bucket.ModelID, model, bucket.ModelID} {
		bucket.Model = name
		bucket.InputTokens = int64(i+1) * 1_000_000
		events, err := convertAgentResult(agents.Result{Buckets: []agents.BucketPayload{bucket}})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Merge(t.Context(), events); err != nil {
			t.Fatal(err)
		}
		got, err := store.ReadAll(t.Context())
		if err != nil || len(got) != 1 || got[0].TotalTokens() != bucket.InputTokens {
			t.Fatalf("scan %d: events = %+v, err = %v", i, got, err)
		}
		if i > 0 && (got[0].Model != model || got[0].ModelFamily != "anthropic" || got[0].EstimatedCostCents != 300*int64(i+1)) {
			t.Fatalf("scan %d: expected resolved model and pricing, got %+v", i, got[0])
		}
	}
}
