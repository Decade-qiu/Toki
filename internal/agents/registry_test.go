package agents

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestDefaultSourceParsersRegistryCompleteAndUnique(t *testing.T) {
	t.Parallel()

	parsers := defaultSourceParsers()
	expectedOrder := []string{
		"claude-code",
		ohMyClaudeCodeSource,
		"codex",
		grokBuildSource,
		"gemini-cli",
		"cursor-workspaces",
		"cursor-hooks",
		openCodeSource,
		kimiCodeSource,
		"amp",
		"copilot",
		"openclaw",
		"claude-app",
		"hermes-agent",
		"antigravity",
		"antigravity-cli",
		"omp",
		piSource,
		droidSource,
		coworkSource,
		"zed",
		dshSource,
	}

	if len(parsers) != len(expectedOrder) {
		t.Fatalf("defaultSourceParsers() returned %d parsers, want %d", len(parsers), len(expectedOrder))
	}

	seen := make(map[string]bool, len(parsers))
	gotNames := make([]string, 0, len(parsers))
	for i, parser := range parsers {
		if parser.Name == "" {
			t.Fatalf("parser at index %d has empty Name", i)
		}
		if seen[parser.Name] {
			t.Fatalf("duplicate parser Name %q in registry", parser.Name)
		}
		seen[parser.Name] = true
		gotNames = append(gotNames, parser.Name)

		wantMetric := "parse." + parser.Name
		if parser.MetricName != wantMetric {
			t.Fatalf("parser %q MetricName = %q, want %q", parser.Name, parser.MetricName, wantMetric)
		}
		if parser.Run == nil {
			t.Fatalf("parser %q has nil Run func", parser.Name)
		}
		wantMulti := parser.Name == "antigravity"
		if parser.MultiResult != wantMulti {
			t.Fatalf("parser %q MultiResult = %v, want %v", parser.Name, parser.MultiResult, wantMulti)
		}
	}

	if !reflect.DeepEqual(gotNames, expectedOrder) {
		t.Fatalf("registered parser names = %v, want %v", gotNames, expectedOrder)
	}

	// Ensure every registered parser is covered by usageScanAggregator and
	// accepted during consume + finish without error.
	jobs := buildScanJobs(&Config{}, scanOptions{}, parsers)
	aggregator := newUsageScanAggregator(jobs)
	if err := aggregator.validateOutputCoverage(); err != nil {
		t.Fatalf("validateOutputCoverage failed for registered parsers: %v", err)
	}
	for idx, job := range jobs {
		completion := scanJobCompletion{
			index:  idx,
			result: scanJobResult{name: job.name},
		}
		if err := aggregator.consume(completion); err != nil {
			t.Fatalf("aggregator.consume(%q) failed: %v", job.name, err)
		}
	}
	if _, err := aggregator.finish(); err != nil {
		t.Fatalf("aggregator.finish() failed: %v", err)
	}

	// Mutating the returned slice must not affect subsequent calls.
	parsers[0].Name = "mutated"
	if again := defaultSourceParsers(); again[0].Name != expectedOrder[0] {
		t.Fatalf("defaultSourceParsers() returned aliased slice: got %q, want %q", again[0].Name, expectedOrder[0])
	}
}

func TestGatherUsageDataWithParsersSubsetInjection(t *testing.T) {
	t.Parallel()

	ts := time.Date(2026, 7, 25, 12, 10, 0, 0, time.UTC)
	parsers := []sourceParser{
		singleSourceParser("codex", func(_ *Config, _ scanOptions) (*ParseResult, error) {
			return &ParseResult{
				Entries: []TokenEntry{
					{
						Source:       "codex",
						Model:        "gpt-5",
						Project:      "decade",
						Timestamp:    ts,
						InputTokens:  120,
						OutputTokens: 30,
					},
				},
				Events: []SessionEvent{
					{SessionID: "s-codex", Source: "codex", Project: "decade", Timestamp: ts, Role: "user"},
					{SessionID: "s-codex", Source: "codex", Project: "decade", Timestamp: ts.Add(10 * time.Second), Role: "assistant"},
				},
			}, nil
		}),
		multiSourceParser("antigravity", func(_ *Config, _ scanOptions) ([]*ParseResult, error) {
			return []*ParseResult{
				{
					Entries: []TokenEntry{
						{
							Source:       "antigravity",
							Model:        "gemini-2.5-pro",
							Project:      "decade",
							Timestamp:    ts,
							InputTokens:  200,
							OutputTokens: 50,
						},
					},
				},
				{
					Entries: []TokenEntry{
						{
							Source:       "antigravity-hub",
							Model:        "gemini-2.5-flash",
							Project:      "decade",
							Timestamp:    ts,
							InputTokens:  80,
							OutputTokens: 20,
						},
					},
				},
			}, nil
		}),
		singleSourceParser("cursor-workspaces", func(_ *Config, _ scanOptions) (*ParseResult, error) {
			return &ParseResult{
				Entries: []TokenEntry{
					{
						Source:       "cursor",
						Model:        "claude-sonnet",
						Project:      "decade",
						Timestamp:    ts,
						InputTokens:  50,
						OutputTokens: 10,
					},
				},
			}, nil
		}),
		singleSourceParser("cursor-hooks", func(_ *Config, _ scanOptions) (*ParseResult, error) {
			return &ParseResult{}, nil
		}),
		singleSourceParser("amp", func(_ *Config, _ scanOptions) (*ParseResult, error) {
			return nil, errors.New("simulated non-fatal parser error")
		}),
	}

	buckets, sessions, err := gatherUsageDataWithParsers(&Config{}, scanOptions{}, parsers)
	if err != nil {
		t.Fatalf("gatherUsageDataWithParsers returned unexpected error: %v", err)
	}
	if len(buckets) != 4 {
		t.Fatalf("got %d buckets, want 4: %+v", len(buckets), buckets)
	}
	gotSources := make([]string, 0, len(buckets))
	for _, b := range buckets {
		gotSources = append(gotSources, b.Source)
	}
	wantSources := []string{"antigravity", "antigravity-hub", "codex", "cursor"}
	if !reflect.DeepEqual(gotSources, wantSources) {
		t.Fatalf("bucket sources = %v, want %v", gotSources, wantSources)
	}
	if len(sessions) != 1 || sessions[0].Source != "codex" {
		t.Fatalf("unexpected sessions: %+v", sessions)
	}
}

func TestGatherUsageDataWithParsersPropagatesRebuildError(t *testing.T) {
	t.Parallel()

	parsers := []sourceParser{
		singleSourceParser("codex", func(_ *Config, _ scanOptions) (*ParseResult, error) {
			return nil, errScanCacheBackgroundRebuildIncomplete
		}),
	}

	_, _, err := gatherUsageDataWithParsers(&Config{}, scanOptions{}, parsers)
	if !errors.Is(err, errScanCacheBackgroundRebuildIncomplete) {
		t.Fatalf("gatherUsageDataWithParsers err = %v, want %v", err, errScanCacheBackgroundRebuildIncomplete)
	}
}
