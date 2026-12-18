package menubar

import (
	"testing"
	"time"

	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/domain"
)

func TestBuildDrawsActivityFromTodayAndTopModelFromTheWeek(t *testing.T) {
	t.Parallel()
	generated := time.Date(2026, 7, 25, 4, 0, 0, 0, time.UTC)
	source := analytics.Snapshot{
		GeneratedAt: generated,
		Periods: map[string]analytics.PeriodStats{
			"day": {
				Range:    "1D",
				Totals:   analytics.TokenTotals{Total: 1_500, CostCents: 120},
				Sessions: 3,
				Messages: 42,
			},
			"week": {
				Range:  "7D",
				Totals: analytics.TokenTotals{Total: 9_000, CostCents: 500},
				ByModel: []analytics.Breakdown{
					{Name: "claude-sonnet-4-5", Family: "anthropic", Tokens: 6_000, CostCents: 400},
					{Name: "gpt-5.6-sol", Family: "openai", Tokens: 3_000, CostCents: 100},
				},
			},
		},
	}

	snapshot := Build(source, Settings{}, "")

	if snapshot.Activity.Range != "1D" || snapshot.Activity.Sessions != 3 || snapshot.Activity.Messages != 42 {
		t.Fatalf("activity = %#v", snapshot.Activity)
	}
	if snapshot.Activity.SessionsDisplay != "3" || snapshot.Activity.MessagesDisplay != "42" {
		t.Fatalf("activity displays = %#v", snapshot.Activity)
	}
	if snapshot.Analytics.Range != "7D" {
		t.Fatalf("analytics range = %q", snapshot.Analytics.Range)
	}
	top := snapshot.TopModel
	if top == nil || top.Model != "claude-sonnet-4-5" || top.Range != "7D" || top.Family != "anthropic" {
		t.Fatalf("top model = %#v", top)
	}
	if top.Display != "claude sonnet 4 5" {
		t.Fatalf("top model display = %q", top.Display)
	}
	if got := snapshot.Analytics.Models[0].Share; got != 6000.0*100/9000.0 {
		t.Fatalf("model share = %v", got)
	}
}

func TestConvertToolsRanksBySessions(t *testing.T) {
	t.Parallel()
	tools := convertTools([]analytics.Breakdown{
		{Name: "claude-code", Tokens: 900, Sessions: 1},
		{Name: "codex", Tokens: 100, Sessions: 3},
	})
	if len(tools) != 2 {
		t.Fatalf("tools = %#v", tools)
	}
	if tools[0].Count != 1 || tools[0].Share != 25 {
		t.Fatalf("first = %#v", tools[0])
	}
	if tools[1].Count != 3 || tools[1].Share != 75 {
		t.Fatalf("second = %#v", tools[1])
	}
	if tools[0].DisplayName != "claude-code" {
		t.Fatalf("tool display names stay verbatim, got %q", tools[0].DisplayName)
	}
}

func TestConvertSkillsFallsBackToActiveDaysWhenInvocationsAreMissing(t *testing.T) {
	t.Parallel()
	skills := convertSkills([]analytics.SkillItem{
		{Name: "review", Tokens: 500, Invocations: 4, ActiveDays: 2},
		{Name: "refactor", Tokens: 100, ActiveDays: 6},
	})
	if len(skills) != 2 || skills[0].Count != 4 || skills[1].Count != 6 {
		t.Fatalf("skills = %#v", skills)
	}
}

func TestHeatLevelUsesQuartiles(t *testing.T) {
	t.Parallel()
	cases := []struct {
		tokens int64
		want   int
	}{
		{0, 0},
		{1, 1},
		{25, 1},
		{26, 2},
		{50, 2},
		{51, 3},
		{75, 3},
		{76, 4},
		{100, 4},
	}
	for _, testCase := range cases {
		if got := heatLevel(testCase.tokens, 100); got != testCase.want {
			t.Fatalf("heatLevel(%d, 100) = %d, want %d", testCase.tokens, got, testCase.want)
		}
	}
}

func TestBuildHeatmapAlwaysProducesAFullYearOfCells(t *testing.T) {
	t.Parallel()
	generated := time.Date(2026, 7, 25, 4, 0, 0, 0, time.UTC)
	today := generated.In(time.Local).Format("2006-01-02")
	heatmap := buildHeatmap([]analytics.DailyPoint{
		{Date: today, Tokens: 100, CostCents: 250},
	}, "gpt-5.6-sol", generated)

	if heatmap.Range != "365D" || len(heatmap.Days) != analytics.HeatmapCellCount {
		t.Fatalf("heatmap = %s with %d days", heatmap.Range, len(heatmap.Days))
	}
	last := heatmap.Days[len(heatmap.Days)-1]
	if last.Date != today || last.Tokens != 100 || last.Level != 4 || last.CostDisplay != "$2.50" {
		t.Fatalf("last day = %#v", last)
	}
	if last.Model != "gpt-5.6-sol" {
		t.Fatalf("a day with tokens but no top model falls back, got %q", last.Model)
	}
	if first := heatmap.Days[0]; first.Level != 0 || first.Model != "" {
		t.Fatalf("empty day = %#v", first)
	}
}

func TestPlanTitleShowsTheProviderNameOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	plans := []PlanCard{{
		Provider:    "codex",
		DisplayName: "Codex",
		Status:      "supported",
		Quotas:      []PlanQuota{{Key: "five_hour", RemainingPercent: 90, UsedPercent: 10}},
	}}
	var empty analytics.PeriodStats

	got := buildTitle(empty, empty, empty, plans, Settings{"title_mode": "plan"})
	if got != "90%" {
		t.Fatalf("title = %q, want the bare percentage", got)
	}

	got = buildTitle(empty, empty, empty, plans, Settings{
		"title_mode":               "plan",
		"plan_title_show_provider": true,
	})
	if got != "Codex 90%" {
		t.Fatalf("title = %q, want the provider name back", got)
	}
}

func TestBuildTitleUsesSavedProviderAndWindow(t *testing.T) {
	t.Parallel()
	source := analytics.Snapshot{Quotas: []domain.QuotaCard{
		{
			Provider: "antigravity", DisplayName: "Antigravity", Status: domain.QuotaStatusAvailable,
			Quotas: []domain.QuotaWindow{{Key: "gemini-weekly", UsedPercent: 100}},
		},
		{
			Provider: "codex", DisplayName: "Codex", Status: domain.QuotaStatusAvailable,
			Quotas: []domain.QuotaWindow{
				{Key: "five_hour", RemainingPercent: 100},
				{Key: "seven_day", UsedPercent: 41, RemainingPercent: 59},
			},
		},
	}}
	for _, tc := range []struct {
		name, provider, quota, want string
	}{
		{"explicit Codex five-hour", "codex", "five_hour", "100%"},
		{"explicit Codex weekly", "codex", "seven_day", "59%"},
		{"Codex legacy key", "codex", "tmux_usage_weekly", "59%"},
		{"auto window for Codex", "codex", "auto", "59%"},
		{"auto ignores hidden providers", "auto", "seven_day", "59%"},
		{"auto provider and window", "auto", "auto", "59%"},
		{"Antigravity weekly alias", "antigravity", "seven_day", "0%"},
		{"unavailable selection", "antigravity", "five_hour", "—"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings := Settings{
				"title_mode":           "plan",
				"visible_providers":    []any{"codex"},
				"plan_short_selection": map[string]any{"provider": tc.provider, "quota": tc.quota},
			}
			if got := Build(source, settings, "").Title.Text; got != tc.want {
				t.Fatalf("title = %q, want %q", got, tc.want)
			}
		})
	}

	settings := Settings{
		"title_mode":               "plan",
		"width_mode":               "long",
		"plan_value_semantics":     "used",
		"plan_title_show_provider": true,
		"plan_long_selections": []any{
			map[string]any{"provider": "codex", "quota": "seven_day"},
			map[string]any{"provider": "codex", "quota": "five_hour"},
			map[string]any{"provider": "antigravity", "quota": "gemini-weekly"},
		},
	}
	if got := Build(source, settings, "").Title.Text; got != "Codex 41% · Codex 0% · Antigravity 100%" {
		t.Fatalf("long title = %q", got)
	}
	settings["title_mode"] = "combined"
	if got := Build(source, settings, "").Title.Text; got != "0 · 0 · Codex 41%" {
		t.Fatalf("combined title = %q", got)
	}
}

func TestFormatCountsUseTheirOwnSuffixCasing(t *testing.T) {
	t.Parallel()
	if got := formatCount(1_500); got != "1.5k" {
		t.Fatalf("formatCount = %q", got)
	}
	if got := formatBreakdownCount(1_500); got != "1.5K" {
		t.Fatalf("formatBreakdownCount = %q", got)
	}
	if got := formatTokenCount(999_949_999); got != "999.9M" {
		t.Fatalf("formatTokenCount = %q", got)
	}
	if got := formatTokenCount(999_950_000); got != "1.0B" {
		t.Fatalf("formatTokenCount = %q", got)
	}
}

func TestTokenDetailsUseReportedCountsWithoutAddingReasoningTwice(t *testing.T) {
	stats := convertStats(analytics.PeriodStats{
		Totals:   analytics.TokenTotals{Total: 140, Input: 40, Cached: 60, Output: 30, Reasoning: 10},
		Messages: 13, UserMessages: 5,
	})
	if stats.Tokens != 140 || stats.NewTokens != 80 || stats.ReasoningTokens != 10 ||
		stats.OutputTokens != 30 || stats.Messages != 13 || stats.UserMessages != 5 {
		t.Fatalf("unexpected token breakdown: %+v", stats)
	}
}

func TestAlertsTitleRespectsWarningThresholdAndVisibleProviders(t *testing.T) {
	t.Parallel()
	plans := []PlanCard{
		{
			Provider: "codex",
			Status:   "supported",
			Quotas:   []PlanQuota{{Key: "seven_day", UsedPercent: 75}},
		},
		{
			Provider: "cursor",
			Status:   "supported",
			Quotas:   []PlanQuota{{Key: "auto", UsedPercent: 95}},
		},
	}
	var empty analytics.PeriodStats

	got := buildTitle(empty, empty, empty, plans, Settings{
		"title_mode":        "alerts",
		"warning_percent":   70,
		"visible_providers": []any{"codex"},
	})
	if got != "1 alerts" {
		t.Fatalf("alerts title = %q, want 1 alerts", got)
	}

	got = buildTitle(empty, empty, empty, plans, Settings{
		"title_mode":        "alerts",
		"warning_percent":   80,
		"visible_providers": []any{"codex"},
	})
	if got != "✓" {
		t.Fatalf("alerts title above threshold = %q, want ✓", got)
	}
}

func TestNormalizeSettingsStripsObsoleteAndUnimplementedKeys(t *testing.T) {
	t.Parallel()
	normalized := normalizeSettings(Settings{
		"title_mode":                    "tpm",
		"visual_design":                 "legacy",
		"launch_at_login":               true,
		"status_icon_animation_enabled": true,
		"status_icon_heat_enabled":      true,
		"plan_claude_api_mode":          "env",
		"plan_antigravity_base_url":     "https://127.0.0.1:27015",
		"refresh_seconds":               600,
	})
	if normalized["title_mode"] != "token" {
		t.Fatalf("obsolete tpm mode should normalize to token, got %v", normalized["title_mode"])
	}
	if normalized["visual_design"] != "default" {
		t.Fatalf("visual_design should normalize to default, got %v", normalized["visual_design"])
	}
	if normalized["refresh_seconds"] != 600 {
		t.Fatalf("refresh_seconds = %v, want 600", normalized["refresh_seconds"])
	}
	for _, key := range []string{
		"launch_at_login",
		"status_icon_animation_enabled",
		"status_icon_heat_enabled",
		"plan_claude_api_mode",
		"plan_antigravity_base_url",
	} {
		if _, exists := normalized[key]; exists {
			t.Fatalf("obsolete key %q should be stripped", key)
		}
	}
}
