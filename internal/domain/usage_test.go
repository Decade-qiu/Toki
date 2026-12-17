package domain

import (
	"testing"
	"time"
)

func TestDeduplicateEventsTakesPerColumnMaximum(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 7, 25, 10, 0, 0, 0, time.UTC)
	events := []UsageEvent{
		{
			EventID:            "bucket",
			RecordType:         UsageRecordBucket,
			Hostname:           "host-a",
			Source:             "codex",
			Model:              "gpt-5",
			Project:            "decade",
			Timestamp:          at,
			InputTokens:        8_000_000,
			EstimatedCostCents: 1000,
		},
		{
			EventID:            "bucket",
			RecordType:         UsageRecordBucket,
			Hostname:           "host-a",
			Source:             "codex",
			Model:              "gpt-5",
			Project:            "decade",
			Timestamp:          at,
			OutputTokens:       2_000_000,
			EstimatedCostCents: 2000,
		},
	}

	deduplicated := DeduplicateEvents(events)
	if len(deduplicated) != 1 {
		t.Fatalf("events = %#v", deduplicated)
	}
	merged := deduplicated[0]
	// Taking the larger row wholesale would yield 8M or 2M total tokens;
	// bucket deduplication maxes each column independently.
	if merged.InputTokens != 8_000_000 || merged.OutputTokens != 2_000_000 {
		t.Fatalf("merged tokens = %#v", merged)
	}
	if merged.TotalTokens() != 10_000_000 {
		t.Fatalf("total tokens = %d, want 10000000", merged.TotalTokens())
	}
	// gpt-5 bills $1.25/Mtok in and $10/Mtok out, so the merged row costs
	// $10 + $20. Carrying either row's own figure forward, or taking the
	// larger of the two, would report $20 for ten million tokens.
	if merged.EstimatedCostCents != 3000 {
		t.Fatalf("cost cents = %d, want 3000", merged.EstimatedCostCents)
	}
}

func TestDeduplicateEventsMaxesSessionCountersAndUnionsSkills(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 7, 25, 10, 0, 0, 0, time.UTC)
	base := UsageEvent{
		EventID:    "session",
		RecordType: UsageRecordSession,
		Hostname:   "host-a",
		Source:     "claude-code",
		Model:      "session",
		Project:    "decade",
		SessionID:  "abc",
		Timestamp:  at,
	}
	first := base
	first.MessageCount = 12
	first.UserMessageCount = 5
	first.Skills = []string{"review"}
	first.SkillCounts = map[string]int{"review": 2}
	second := base
	second.MessageCount = 20
	second.UserMessageCount = 3
	second.Skills = []string{"refactor"}
	second.SkillCounts = map[string]int{"review": 1, "refactor": 4}

	merged := DeduplicateEvents([]UsageEvent{first, second})[0]
	if merged.MessageCount != 20 || merged.UserMessageCount != 5 {
		t.Fatalf("counters = %#v", merged)
	}
	if len(merged.Skills) != 2 || merged.Skills[0] != "refactor" || merged.Skills[1] != "review" {
		t.Fatalf("skills = %#v", merged.Skills)
	}
	if merged.SkillCounts["review"] != 2 || merged.SkillCounts["refactor"] != 4 {
		t.Fatalf("skill counts = %#v", merged.SkillCounts)
	}
}

func TestNormalizeEventUnionsSkillCountKeysIntoSkillList(t *testing.T) {
	t.Parallel()
	event := NormalizeEvent(UsageEvent{
		EventID:     "bucket",
		Source:      "claude-code",
		Timestamp:   time.Now(),
		SkillCounts: map[string]int{"only-in-counts": 3},
	})
	if len(event.Skills) != 1 || event.Skills[0] != "only-in-counts" {
		t.Fatalf("skills = %#v", event.Skills)
	}
}

func TestDeduplicateEventsKeepsDistinctHostnames(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 7, 25, 10, 0, 0, 0, time.UTC)
	events := []UsageEvent{
		{EventID: "host-a", Hostname: "a", Source: "codex", Model: "gpt-5", Timestamp: at, InputTokens: 10},
		{EventID: "host-b", Hostname: "b", Source: "codex", Model: "gpt-5", Timestamp: at, InputTokens: 10},
	}
	if got := len(DeduplicateEvents(events)); got != 2 {
		t.Fatalf("events = %d, want 2", got)
	}
}
