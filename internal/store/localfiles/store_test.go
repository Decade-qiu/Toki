package localfiles

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

func TestReplaceSourcePreservesOtherSourcesAndUsesSecureFiles(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "usage")
	store, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	timestamp := time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)

	if err := store.ReplaceSource(ctx, "claude-code", []domain.UsageEvent{{
		EventID:     "claude-code:1",
		Source:      "claude-code",
		Model:       "claude",
		Project:     "decade",
		Timestamp:   timestamp,
		InputTokens: 10,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := store.ReplaceSource(ctx, "codex", []domain.UsageEvent{{
		EventID:      "codex:1",
		Source:       "codex",
		Model:        "gpt",
		Project:      "decade",
		Timestamp:    timestamp,
		OutputTokens: 20,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := store.ReplaceSource(ctx, "claude-code", []domain.UsageEvent{{
		EventID:     "claude-code:2",
		Source:      "claude-code",
		Model:       "claude",
		Project:     "decade",
		Timestamp:   timestamp,
		InputTokens: 30,
	}}); err != nil {
		t.Fatal(err)
	}

	events, err := store.ReadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("got %d events, want 2", len(events))
	}
	seen := map[string]bool{}
	for _, event := range events {
		seen[event.EventID] = true
	}
	if seen["claude-code:1"] || !seen["claude-code:2"] || !seen["codex:1"] {
		t.Fatalf("unexpected replacement result: %#v", seen)
	}

	info, err := os.Stat(filepath.Join(root, "2026-07.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("usage file mode = %o, want 600", info.Mode().Perm())
	}
}

func TestReplaceAllReplacesEverySourceAndObsoleteMonth(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "usage")
	store, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	oldTime := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := store.ReplaceSource(ctx, "codex", []domain.UsageEvent{{
		EventID: "old", Source: "codex", Model: "gpt", Project: "old",
		Timestamp: oldTime, InputTokens: 1,
	}}); err != nil {
		t.Fatal(err)
	}
	newTime := time.Date(2026, 7, 25, 0, 0, 0, 0, time.UTC)
	if err := store.ReplaceAll(ctx, []domain.UsageEvent{
		{EventID: "cursor", Source: "cursor", Model: "claude", Project: "new", Timestamp: newTime, InputTokens: 2},
		{EventID: "opencode", Source: "opencode", Model: "deepseek", Project: "new", Timestamp: newTime, OutputTokens: 3},
	}); err != nil {
		t.Fatal(err)
	}
	events, err := store.ReadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].EventID == "old" || events[1].EventID == "old" {
		t.Fatalf("events = %#v", events)
	}
	if _, err := os.Stat(filepath.Join(root, "2025-12.json")); !os.IsNotExist(err) {
		t.Fatalf("obsolete month still exists: %v", err)
	}
}

// The reason Merge exists: Cursor's usage export is a rolling window, so a
// bucket collected in December is simply absent from a July scan. It has to
// survive anyway.
func TestMergeKeepsBucketsTheLatestScanNoLongerReports(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "usage")
	store, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	december := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	july := time.Date(2026, 7, 25, 0, 0, 0, 0, time.UTC)

	if err := store.Merge(ctx, []domain.UsageEvent{
		{EventID: "expired", Source: "cursor", Model: "claude", Project: "p", Timestamp: december, InputTokens: 1_000_000},
		{EventID: "current", Source: "cursor", Model: "claude", Project: "p", Timestamp: july, InputTokens: 5},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Merge(ctx, []domain.UsageEvent{
		{EventID: "current", Source: "cursor", Model: "claude", Project: "p", Timestamp: july, InputTokens: 9},
	}); err != nil {
		t.Fatal(err)
	}

	events, err := store.ReadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]domain.UsageEvent, len(events))
	for _, event := range events {
		byID[event.EventID] = event
	}
	if len(byID) != 2 {
		t.Fatalf("events = %#v", events)
	}
	if got := byID["expired"].InputTokens; got != 1_000_000 {
		t.Fatalf("expired bucket = %d tokens, want it preserved at 1000000", got)
	}
	if got := byID["current"].InputTokens; got != 9 {
		t.Fatalf("re-observed bucket = %d tokens, want 9", got)
	}
}

// Merge preserves rows, but must not preserve the price they were written at:
// the catalog is corrected over time and stored costs would otherwise keep
// charging the superseded rate forever.
func TestMergeRepricesStoredRowsFromTheCurrentCatalog(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "usage")
	store, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	at := time.Date(2026, 7, 25, 0, 0, 0, 0, time.UTC)

	if err := store.Merge(ctx, []domain.UsageEvent{{
		EventID: "bucket", Source: "codex", Model: "gpt-5", Project: "p",
		Timestamp: at, InputTokens: 8_000_000, EstimatedCostCents: 999999,
	}}); err != nil {
		t.Fatal(err)
	}
	events, err := store.ReadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].EstimatedCostCents != 1000 {
		t.Fatalf("cost = %#v, want $10 recomputed from 8M gpt-5 input tokens", events)
	}
}
