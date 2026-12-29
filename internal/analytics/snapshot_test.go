package analytics

import (
	"testing"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

var testNow = time.Date(2026, 7, 25, 12, 0, 0, 0, time.Local)

func bucket(id, source, model string, at time.Time, tokens int64) domain.UsageEvent {
	return domain.UsageEvent{
		EventID:     id,
		RecordType:  domain.UsageRecordBucket,
		Hostname:    "host-a",
		Source:      source,
		Model:       model,
		Project:     "decade",
		Timestamp:   at,
		InputTokens: tokens,
	}
}

func session(id, source string, at time.Time, messages int) domain.UsageEvent {
	return domain.UsageEvent{
		EventID:      id,
		RecordType:   domain.UsageRecordSession,
		Hostname:     "host-a",
		Source:       source,
		Model:        "session",
		Project:      "decade",
		SessionID:    id,
		Timestamp:    at,
		MessageCount: messages,
	}
}

func TestBuildResolvesWindowsAndComparesAgainstPreviousBlock(t *testing.T) {
	t.Parallel()
	events := []domain.UsageEvent{
		{
			EventID:            "current",
			RecordType:         domain.UsageRecordBucket,
			Source:             "codex",
			Model:              "gpt-5",
			Project:            "decade",
			Timestamp:          testNow.Add(-time.Hour),
			InputTokens:        10,
			OutputTokens:       5,
			EstimatedCostCents: 300,
		},
		{
			EventID:            "previous",
			RecordType:         domain.UsageRecordBucket,
			Source:             "claude-code",
			Model:              "claude-sonnet-4-5",
			Project:            "decade",
			Timestamp:          testNow.AddDate(0, 0, -10),
			CachedInputTokens:  100,
			EstimatedCostCents: 50,
		},
		session("session-1", "codex", testNow.Add(-2*time.Hour), 17),
	}

	snapshot := Build(events, nil, testNow, nil)

	day := snapshot.Periods["day"]
	if day.Range != "1D" || day.Totals.Total != 15 || day.Sessions != 1 || day.Messages != 17 {
		t.Fatalf("day = %#v", day)
	}
	week := snapshot.Periods["week"]
	if week.Totals.Total != 15 || week.Totals.CostCents != 300 {
		t.Fatalf("week totals = %#v", week.Totals)
	}
	// The 10-day-old bucket lands in the preceding 7-day block, so the current
	// window is compared against 100 tokens and 50 cents.
	if !week.HasPrevious || week.PreviousTotals.Total != 100 {
		t.Fatalf("week previous = %#v", week.PreviousTotals)
	}
	if week.DeltaTokensPercent != -85 {
		t.Fatalf("delta tokens = %v, want -85", week.DeltaTokensPercent)
	}
	if week.DeltaCostPercent != 500 {
		t.Fatalf("delta cost = %v, want 500", week.DeltaCostPercent)
	}
	all := snapshot.Periods["all"]
	if all.Totals.Total != 115 || all.Sessions != 1 {
		t.Fatalf("all = %#v", all)
	}
	if all.HasPrevious || all.DeltaTokensPercent != 0 || all.DeltaCostPercent != 0 {
		t.Fatalf("all time must not have a comparison window: %#v", all)
	}
}

func TestBuildCountsMessagesOnlyFromSessionRecords(t *testing.T) {
	t.Parallel()
	events := []domain.UsageEvent{
		bucket("b1", "cursor", "claude-opus-4-8-thinking", testNow.Add(-time.Hour), 1_000),
		bucket("b2", "cursor", "claude-opus-4-8-thinking", testNow.Add(-2*time.Hour), 2_000),
	}
	week := Build(events, nil, testNow, nil).Periods["week"]
	if week.EventCount != 2 {
		t.Fatalf("event count = %d, want 2", week.EventCount)
	}
	if week.Sessions != 0 || week.Messages != 0 {
		t.Fatalf("token buckets must not stand in for sessions: %d sessions, %d messages", week.Sessions, week.Messages)
	}
}

func TestPromptsByPeriodTimeAndSource(t *testing.T) {
	t.Parallel()
	direct := session("a", "codex", testNow.Add(-time.Hour), 10)
	wrapped := session("b", "codex@proxy", testNow.Add(-time.Hour), 7)
	yesterday := session("c", "claude-code", testNow.AddDate(0, 0, -1), 16)
	direct.UserMessageCount, wrapped.UserMessageCount, yesterday.UserMessageCount = 3, 2, 4
	usage := bucket("d", "codex", "gpt", testNow, 100)
	usage.UserMessageCount = 99 // Only session records contribute prompts.
	periods := Build([]domain.UsageEvent{direct, wrapped, yesterday, usage}, nil, testNow, nil).Periods
	day := periods["day"]
	if day.UserMessages != 5 || day.Messages != 17 || day.Daily[11].UserMessages != 5 || day.Daily[12].UserMessages != 0 {
		t.Fatalf("unexpected hourly prompts: %+v", day)
	}
	if len(day.BySource) != 1 || day.BySource[0].UserMessages != 5 ||
		len(day.BySource[0].Via) != 1 || day.BySource[0].Via[0].UserMessages != 2 {
		t.Fatalf("unexpected wrapped prompts: %+v", day.BySource)
	}
	week := periods["week"]
	if week.UserMessages != 9 || len(week.Daily) != 2 || week.Daily[0].UserMessages != 4 || week.Daily[1].UserMessages != 5 ||
		len(week.BySource) != 2 || week.BySource[1].UserMessages != 4 {
		t.Fatalf("unexpected weekly prompts: %+v", week)
	}
}

func TestBuildFoldsDatedModelSuffixAndKeepsFamily(t *testing.T) {
	t.Parallel()
	events := []domain.UsageEvent{
		{
			EventID:     "one",
			Source:      "codex",
			Model:       "GPT-5.6-Sol",
			ModelFamily: "gpt",
			Project:     "a",
			Timestamp:   testNow,
			InputTokens: 10,
		},
		{
			EventID:      "two",
			Source:       "codex",
			Model:        "gpt-5.6-sol-2026-07-24-preview",
			ModelFamily:  "gpt",
			Project:      "b",
			Timestamp:    testNow,
			OutputTokens: 20,
		},
	}
	models := Build(events, nil, testNow, nil).Periods["day"].ByModel
	if len(models) != 1 {
		t.Fatalf("models = %#v", models)
	}
	if models[0].Name != "gpt-5.6-sol" || models[0].Tokens != 30 || models[0].Family != "gpt" {
		t.Fatalf("model = %#v", models[0])
	}
}

func TestBuildDecomposesCompositeSourcesIntoViaEntries(t *testing.T) {
	t.Parallel()
	events := []domain.UsageEvent{
		bucket("wrapped", "claude-code@proxy", "claude-sonnet-4-5", testNow.Add(-time.Hour), 100),
		bucket("direct", "claude-code", "claude-sonnet-4-5", testNow.Add(-time.Hour), 50),
		session("s-wrapped", "claude-code@proxy", testNow.Add(-time.Hour), 4),
		session("s-direct", "claude-code", testNow.Add(-time.Hour), 6),
	}
	sources := Build(events, nil, testNow, nil).Periods["day"].BySource
	if len(sources) != 1 {
		t.Fatalf("sources = %#v", sources)
	}
	parent := sources[0]
	if parent.Name != "claude-code" || parent.Tokens != 150 || parent.Sessions != 2 || parent.Messages != 10 {
		t.Fatalf("parent = %#v", parent)
	}
	if len(parent.Via) != 1 || parent.Via[0].Name != "proxy" || parent.Via[0].Tokens != 100 || parent.Via[0].Sessions != 1 {
		t.Fatalf("via = %#v", parent.Via)
	}
}

func TestBuildJoinsSourcesThatOnlyHaveSessions(t *testing.T) {
	t.Parallel()
	events := []domain.UsageEvent{
		bucket("tokens-only", "codex", "gpt-5", testNow.Add(-time.Hour), 90),
		session("sessions-only", "gemini-cli", testNow.Add(-time.Hour), 3),
	}
	sources := Build(events, nil, testNow, nil).Periods["day"].BySource
	if len(sources) != 2 {
		t.Fatalf("sources = %#v", sources)
	}
	if sources[0].Name != "codex" || sources[0].Sessions != 0 {
		t.Fatalf("first = %#v", sources[0])
	}
	if sources[1].Name != "gemini-cli" || sources[1].Tokens != 0 || sources[1].Sessions != 1 {
		t.Fatalf("second = %#v", sources[1])
	}
}

func TestBuildSumsMCPCountsAcrossDistinctBuckets(t *testing.T) {
	t.Parallel()
	first := bucket("mcp-1", "claude-code", "claude-sonnet-4-5", testNow.Add(-time.Hour), 10)
	first.MCPCounts = map[string]int{"github": 3, "linear": 1}
	second := bucket("mcp-2", "claude-code", "claude-sonnet-4-5", testNow.Add(-2*time.Hour), 10)
	second.MCPCounts = map[string]int{"github": 3}

	mcp := Build([]domain.UsageEvent{first, second}, nil, testNow, nil).Periods["day"].MCPTools
	if len(mcp) != 2 {
		t.Fatalf("mcp = %#v", mcp)
	}
	if mcp[0].Name != "github" || mcp[0].Count != 6 {
		t.Fatalf("first = %#v", mcp[0])
	}
	if mcp[1].Name != "linear" || mcp[1].Count != 1 {
		t.Fatalf("second = %#v", mcp[1])
	}
}

func TestBuildFansOutSkillTokensWithoutApportioning(t *testing.T) {
	t.Parallel()
	event := bucket("skilled", "claude-code", "claude-sonnet-4-5", testNow.Add(-time.Hour), 100)
	event.EstimatedCostCents = 40
	event.Skills = []string{"review", "refactor"}
	event.SkillCounts = map[string]int{"review": 2, "refactor": 3}

	period := Build([]domain.UsageEvent{event}, nil, testNow, nil).Periods["day"]
	if period.Totals.Total != 100 {
		t.Fatalf("period total = %d", period.Totals.Total)
	}
	if len(period.Skills) != 2 {
		t.Fatalf("skills = %#v", period.Skills)
	}
	for _, skill := range period.Skills {
		if skill.Tokens != 100 || skill.CostCents != 40 || skill.ActiveDays != 1 || skill.Models != 1 {
			t.Fatalf("skill %s = %#v", skill.Name, skill)
		}
	}
	byName := map[string]int64{}
	for _, skill := range period.Skills {
		byName[skill.Name] = skill.Invocations
	}
	if byName["review"] != 2 || byName["refactor"] != 3 {
		t.Fatalf("invocations = %#v", byName)
	}
}

func TestBuildTimelineIncludesSessionOnlyDays(t *testing.T) {
	t.Parallel()
	sessionOnlyDay := testNow.AddDate(0, 0, -2)
	events := []domain.UsageEvent{
		bucket("today", "codex", "gpt-5", testNow.Add(-time.Hour), 100),
		bucket("yesterday", "codex", "gpt-5", testNow.AddDate(0, 0, -1), 40),
		session("orphan", "codex", sessionOnlyDay, 9),
		session("paired", "codex", testNow.Add(-time.Hour), 5),
	}
	daily := Build(events, nil, testNow, nil).Periods["week"].Daily
	if len(daily) != 3 || daily[0].Messages != 9 || daily[0].Sessions != 1 || daily[0].Tokens != 0 {
		t.Fatalf("missing session-only day: %#v", daily)
	}
	daily = daily[1:]
	if daily[0].Date != testNow.AddDate(0, 0, -1).Format("2006-01-02") || daily[0].Tokens != 40 {
		t.Fatalf("first = %#v", daily[0])
	}
	if daily[1].Tokens != 100 || daily[1].Sessions != 1 || daily[1].Messages != 5 {
		t.Fatalf("second = %#v", daily[1])
	}
	if daily[1].TopModel != "gpt-5" {
		t.Fatalf("top model = %q", daily[1].TopModel)
	}
}

func TestBuildExpandsTodayIntoTwentyFourUTCHours(t *testing.T) {
	t.Parallel()
	events := []domain.UsageEvent{
		bucket("hour", "codex", "gpt-5", testNow.Add(-time.Hour), 100),
	}
	daily := Build(events, nil, testNow, nil).Periods["day"].Daily
	if len(daily) != 24 {
		t.Fatalf("hourly points = %d, want 24", len(daily))
	}
	start := localSince(1, testNow).UTC()
	for index, point := range daily {
		want := start.Add(time.Duration(index) * time.Hour).Format(time.RFC3339)
		if point.Date != want {
			t.Fatalf("point %d date = %q, want %q", index, point.Date, want)
		}
	}
	var total int64
	for _, point := range daily {
		total += point.Tokens
	}
	if total != 100 {
		t.Fatalf("hourly tokens = %d, want 100", total)
	}
}

func TestBuildProducesYearlyHeatmapTrend(t *testing.T) {
	t.Parallel()
	events := []domain.UsageEvent{
		bucket("recent", "codex", "gpt-5", testNow.Add(-time.Hour), 100),
		bucket("ancient", "codex", "gpt-5", testNow.AddDate(-2, 0, 0), 999),
	}
	snapshot := Build(events, nil, testNow, nil)
	if len(snapshot.Heatmap) != 1 {
		t.Fatalf("heatmap trend = %#v", snapshot.Heatmap)
	}
	if snapshot.Heatmap[0].Tokens != 100 {
		t.Fatalf("heatmap point = %#v", snapshot.Heatmap[0])
	}
	if snapshot.HeatmapTopModel != "gpt-5" {
		t.Fatalf("heatmap top model = %q", snapshot.HeatmapTopModel)
	}
}

func TestResumedSessionAndAttributedSkillTokens(t *testing.T) {
	old := session("old", "antigravity", testNow.Add(-72*time.Hour), 12)
	old.LastMessageAt = &testNow
	old.UserMessageCount = 4
	oldCLI := session("old-cli", "antigravity-cli", testNow.Add(-48*time.Hour), 6)
	oldCLI.LastMessageAt = &testNow
	oldCLI.UserMessageCount = 3
	usage := bucket("a", "codex", "gpt-5", testNow, 900)
	usage.Skills = []string{"pdf", "empty"}
	usage.SkillTokens = map[string]int64{"pdf": 120, "empty": 0}
	p := Build([]domain.UsageEvent{old, oldCLI, usage}, nil, testNow, nil).Periods
	day := p["day"]
	if day.Sessions != 2 || day.Messages != 0 || p["week"].Sessions != 2 || p["week"].Messages != 18 || p["all"].Sessions != 2 {
		t.Fatal("resumed conversation double counted")
	}
	if day.UserMessages != 0 || day.Daily[12].UserMessages != 0 || p["week"].Daily[0].UserMessages != 4 || p["week"].Daily[1].UserMessages != 3 || p["week"].Daily[2].UserMessages != 0 {
		t.Fatal("resumed conversation repeated earlier prompts")
	}
	if len(day.Skills) != 2 || day.Skills[0].Tokens != 120 || day.Skills[1].Tokens != 0 || day.Totals.Total != 900 {
		t.Fatal(day.Skills)
	}
}

func TestBuildPerModelCacheAndSkillMCPModelDrilldowns(t *testing.T) {
	t.Parallel()
	events := []domain.UsageEvent{
		{
			EventID:                  "e1",
			RecordType:               domain.UsageRecordBucket,
			Source:                   "claude-code",
			Model:                    "claude-opus-4-6-2026-01-01",
			Project:                  "decade",
			Timestamp:                testNow.Add(-time.Hour),
			InputTokens:              100,
			OutputTokens:             50,
			CachedInputTokens:        800,
			CacheCreationInputTokens: 100,
			ReasoningOutputTokens:    20,
			EstimatedCostCents:       40,
			Skills:                   []string{"pets"},
			SkillCounts:              map[string]int{"pets": 3},
			MCPCounts:                map[string]int{"github": 4},
		},
		{
			EventID:            "e2",
			RecordType:         domain.UsageRecordBucket,
			Source:             "codex",
			Model:              "gpt-5.3-codex",
			Project:            "decade",
			Timestamp:          testNow.Add(-2 * time.Hour),
			InputTokens:        50,
			OutputTokens:       25,
			CachedInputTokens:  450,
			EstimatedCostCents: 20,
			Skills:             []string{"pets"},
			SkillTokens:        map[string]int64{"pets": 300},
			SkillCounts:        map[string]int{"pets": 5},
			MCPCounts:          map[string]int{"github": 2},
		},
	}

	day := Build(events, nil, testNow, nil).Periods["day"]
	if len(day.ByModel) != 2 {
		t.Fatalf("by_model = %#v", day.ByModel)
	}
	opus := day.ByModel[0]
	if opus.Name != "claude-opus-4-6" || opus.Input != 100 || opus.Cached != 800 || opus.CacheCreation != 100 || opus.Output != 50 || opus.Reasoning != 20 {
		t.Fatalf("opus breakdown = %#v", opus)
	}
	codex := day.ByModel[1]
	if codex.Name != "gpt-5.3-codex" || codex.Input != 50 || codex.Cached != 450 || codex.CacheCreation != 0 {
		t.Fatalf("codex breakdown = %#v", codex)
	}

	if len(day.Skills) != 1 || day.Skills[0].Name != "pets" || day.Skills[0].Models != 2 || day.Skills[0].Invocations != 8 {
		t.Fatalf("skills = %#v", day.Skills)
	}
	skillModels := day.Skills[0].ByModel
	if len(skillModels) != 2 {
		t.Fatalf("skill by_model = %#v", skillModels)
	}
	if skillModels[0].Name != "claude-opus-4-6" || skillModels[0].Tokens != 1070 || skillModels[0].Invocations != 3 {
		t.Fatalf("skill model[0] = %#v", skillModels[0])
	}
	if skillModels[1].Name != "gpt-5.3-codex" || skillModels[1].Tokens != 300 || skillModels[1].Invocations != 5 {
		t.Fatalf("skill model[1] = %#v", skillModels[1])
	}

	if len(day.MCPTools) != 1 || day.MCPTools[0].Name != "github" || day.MCPTools[0].Count != 6 {
		t.Fatalf("mcp = %#v", day.MCPTools)
	}
	mcpModels := day.MCPTools[0].ByModel
	if len(mcpModels) != 2 || mcpModels[0].Name != "claude-opus-4-6" || mcpModels[0].Count != 4 || mcpModels[1].Name != "gpt-5.3-codex" || mcpModels[1].Count != 2 {
		t.Fatalf("mcp by_model = %#v", mcpModels)
	}
}
