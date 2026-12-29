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

func TestReplaceAllAndReplaceHostPreserveForeignHosts(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "usage")
	store, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	oldMonth := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	sharedMonth := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	localOnlyMonth := time.Date(2025, 11, 1, 12, 0, 0, 0, time.UTC)

	if err := store.Merge(ctx, []domain.UsageEvent{
		{EventID: "foreign-mar", Hostname: "DF7MW6052R", Source: "cursor", Model: "claude-sonnet-4-5", Project: "p", Timestamp: oldMonth, InputTokens: 500},
		{EventID: "foreign-aug", Hostname: "DF7MW6052R", Source: "codex", Model: "gpt-5", Project: "p", Timestamp: sharedMonth, InputTokens: 600},
		{EventID: "local-old", Hostname: "MacBook-M3.local", Source: "codex", Model: "gpt-5", Project: "p", Timestamp: localOnlyMonth, InputTokens: 700},
		{EventID: "local-aug-stale", Hostname: "MacBook-M3.local", Source: "codex", Model: "gpt-5", Project: "p", Timestamp: sharedMonth, InputTokens: 800},
	}); err != nil {
		t.Fatal(err)
	}

	// ReplaceAll with explicit local hostname must replace local events/months while keeping foreign host rows intact.
	if err := store.ReplaceAll(ctx, []domain.UsageEvent{
		{EventID: "local-aug-fresh", Hostname: "MacBook-M3.local", Source: "codex", Model: "gpt-5", Project: "p", Timestamp: sharedMonth, InputTokens: 900},
	}); err != nil {
		t.Fatal(err)
	}

	events, err := store.ReadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]domain.UsageEvent, len(events))
	for _, ev := range events {
		byID[ev.EventID] = ev
	}
	if len(byID) != 3 || byID["foreign-mar"].InputTokens != 500 || byID["foreign-aug"].InputTokens != 600 || byID["local-aug-fresh"].InputTokens != 900 {
		t.Fatalf("unexpected events after ReplaceAll: %#v", byID)
	}
	if _, err := os.Stat(filepath.Join(root, "2025-11.json")); !os.IsNotExist(err) {
		t.Fatalf("obsolete local-only month should be removed, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "2026-03.json")); err != nil {
		t.Fatalf("foreign-only month 2026-03.json should be preserved: %v", err)
	}

	// ReplaceHost with empty local events must clear local rows without touching foreign hosts.
	if err := store.ReplaceHost(ctx, "MacBook-M3.local", nil); err != nil {
		t.Fatal(err)
	}
	events, err = store.ReadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 foreign events preserved after empty ReplaceHost, got %d: %#v", len(events), events)
	}
	for _, ev := range events {
		if ev.Hostname != "DF7MW6052R" {
			t.Fatalf("unexpected non-foreign event survived empty ReplaceHost: %#v", ev)
		}
	}
}

func TestMergeSkipsRewritingUnchangedHistoricalShards(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "usage")
	store, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	december := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	july := time.Date(2026, 7, 25, 0, 0, 0, 0, time.UTC)

	initial := []domain.UsageEvent{
		{EventID: "old-bucket", Source: "codex", Model: "gpt-5", Project: "p", Timestamp: december, InputTokens: 100, OutputTokens: 50},
		{EventID: "cur-bucket", Source: "codex", Model: "gpt-5", Project: "p", Timestamp: july, InputTokens: 200, OutputTokens: 80},
	}
	if err := store.Merge(ctx, initial); err != nil {
		t.Fatal(err)
	}

	decPath := filepath.Join(root, "2025-12.json")
	julPath := filepath.Join(root, "2026-07.json")
	past := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, p := range []string{decPath, julPath} {
		if err := os.Chtimes(p, past, past); err != nil {
			t.Fatal(err)
		}
	}

	// Re-merging identical rows must not rewrite either shard.
	if err := store.Merge(ctx, initial); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{decPath, julPath} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(past) {
			t.Fatalf("unchanged shard %s was rewritten: mtime=%v want=%v", p, info.ModTime(), past)
		}
	}

	// Growing only July must rewrite 2026-07.json while leaving 2025-12.json untouched.
	updated := []domain.UsageEvent{
		initial[0],
		{EventID: "cur-bucket", Source: "codex", Model: "gpt-5", Project: "p", Timestamp: july, InputTokens: 250, OutputTokens: 80},
	}
	if err := store.Merge(ctx, updated); err != nil {
		t.Fatal(err)
	}
	decInfo, err := os.Stat(decPath)
	if err != nil {
		t.Fatal(err)
	}
	if !decInfo.ModTime().Equal(past) {
		t.Fatalf("historical shard 2025-12.json was rewritten: mtime=%v want=%v", decInfo.ModTime(), past)
	}
	julInfo, err := os.Stat(julPath)
	if err != nil {
		t.Fatal(err)
	}
	if julInfo.ModTime().Equal(past) {
		t.Fatalf("updated shard 2026-07.json was not rewritten")
	}
}

func TestMergeReconcilesOnlyVerifiedCorrections(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	hub := domain.UsageEvent{Source: "antigravity", Project: "antigravity", Hostname: "mac", RecordType: domain.UsageRecordBucket,
		Model: "Gemini Neon (XHigh)", EventID: "old", Timestamp: time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC), InputTokens: 300, OutputTokens: 60}
	codex := hub
	codex.Source, codex.Model, codex.EventID = "codex", "gpt-5", "codex"
	if err := store.Merge(t.Context(), []domain.UsageEvent{hub, codex}); err != nil {
		t.Fatal(err)
	}
	split := hub
	split.InputTokens, split.OutputTokens = 100, 20
	other := hub
	other.EventID, other.Model = "new", "Gemini 4 Neon (XHigh)"
	other.InputTokens, other.OutputTokens = 200, 40
	// Same total as the stored event, but different categories. This scan
	// cannot account for the historical Codex bucket.
	codex.PreviousUsage = &domain.TokenCounts{Input: 310, Output: 50}
	codex.InputTokens, codex.OutputTokens = 10, 1
	for _, batch := range [][]domain.UsageEvent{{split, other, codex}, {split, other}, {split}} {
		if err := store.Merge(t.Context(), batch); err != nil {
			t.Fatal(err)
		}
		rows, err := store.ReadAll(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		totals := map[string]int64{}
		for _, e := range rows {
			totals[e.EventID] = e.TotalTokens()
		}
		if len(rows) != 3 || totals["codex"] != 360 || totals["old"] != 120 || totals["new"] != 240 {
			t.Fatal(totals)
		}
	}
}

func TestMergeMigratesCodexSplitWithoutDoubleCounting(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tsMixed := time.Date(2026, 12, 29, 1, 0, 0, 0, time.UTC)
	tsPureCLI := time.Date(2026, 12, 29, 1, 30, 0, 0, time.UTC)
	tsGrowing := time.Date(2026, 12, 29, 2, 0, 0, 0, time.UTC)
	tsMissingLog := time.Date(2026, 12, 29, 2, 30, 0, 0, time.UTC)

	initial := []domain.UsageEvent{
		// Mixed bucket (200 desktop + 100 cli previously merged under codex).
		{EventID: "mixed-codex", RecordType: domain.UsageRecordBucket, Hostname: "mac", Source: "codex", Model: "gpt-6", Project: "app", Timestamp: tsMixed, InputTokens: 250, OutputTokens: 50},
		// Pure CLI bucket previously stored under codex.
		{EventID: "pure-codex", RecordType: domain.UsageRecordBucket, Hostname: "mac", Source: "codex", Model: "gpt-6", Project: "app", Timestamp: tsPureCLI, InputTokens: 80, OutputTokens: 20},
		// In-flight CLI bucket that also grows during the upgrade scan.
		{EventID: "grow-codex", RecordType: domain.UsageRecordBucket, Hostname: "mac", Source: "codex", Model: "gpt-6", Project: "app", Timestamp: tsGrowing, InputTokens: 80, OutputTokens: 20},
		// Partially rotated bucket where incoming cannot cover stored totals.
		{EventID: "partial-codex", RecordType: domain.UsageRecordBucket, Hostname: "mac", Source: "codex", Model: "gpt-6", Project: "app", Timestamp: tsMissingLog, InputTokens: 300, OutputTokens: 60},
		// Other host's pure CLI bucket must not be touched by mac's scan.
		{EventID: "other-host", RecordType: domain.UsageRecordBucket, Hostname: "linux", Source: "codex", Model: "gpt-6", Project: "app", Timestamp: tsPureCLI, InputTokens: 80, OutputTokens: 20},
		// CLI session previously recorded under codex.
		{EventID: "sess-old-codex", RecordType: domain.UsageRecordSession, Hostname: "mac", Source: "codex", Model: "session", Project: "app", SessionID: "hash-cli-1", Timestamp: tsPureCLI, MessageCount: 4, UserMessageCount: 2},
		// Desktop session that remains under codex.
		{EventID: "sess-desktop", RecordType: domain.UsageRecordSession, Hostname: "mac", Source: "codex", Model: "session", Project: "app", SessionID: "hash-desk-1", Timestamp: tsMixed, MessageCount: 6, UserMessageCount: 3},
	}
	if err := store.Merge(t.Context(), initial); err != nil {
		t.Fatal(err)
	}

	splitScan := []domain.UsageEvent{
		{EventID: "mixed-codex", RecordType: domain.UsageRecordBucket, Hostname: "mac", Source: "codex", Model: "gpt-6", Project: "app", Timestamp: tsMixed, InputTokens: 170, OutputTokens: 30},
		{EventID: "mixed-cli", RecordType: domain.UsageRecordBucket, Hostname: "mac", Source: "codex-cli", Model: "gpt-6", Project: "app", Timestamp: tsMixed, InputTokens: 80, OutputTokens: 20},
		{EventID: "pure-cli", RecordType: domain.UsageRecordBucket, Hostname: "mac", Source: "codex-cli", Model: "gpt-6", Project: "app", Timestamp: tsPureCLI, InputTokens: 80, OutputTokens: 20},
		{EventID: "grow-cli", RecordType: domain.UsageRecordBucket, Hostname: "mac", Source: "codex-cli", Model: "gpt-6", Project: "app", Timestamp: tsGrowing, InputTokens: 120, OutputTokens: 30},
		{EventID: "partial-cli", RecordType: domain.UsageRecordBucket, Hostname: "mac", Source: "codex-cli", Model: "gpt-6", Project: "app", Timestamp: tsMissingLog, InputTokens: 100, OutputTokens: 20},
		{EventID: "sess-new-cli", RecordType: domain.UsageRecordSession, Hostname: "mac", Source: "codex-cli", Model: "session", Project: "app", SessionID: "hash-cli-1", Timestamp: tsPureCLI, MessageCount: 4, UserMessageCount: 2},
		{EventID: "sess-desktop", RecordType: domain.UsageRecordSession, Hostname: "mac", Source: "codex", Model: "session", Project: "app", SessionID: "hash-desk-1", Timestamp: tsMixed, MessageCount: 6, UserMessageCount: 3},
	}
	if err := store.Merge(t.Context(), splitScan); err != nil {
		t.Fatal(err)
	}

	rows, err := store.ReadAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]domain.UsageEvent{}
	for _, r := range rows {
		byID[r.EventID] = r
	}
	// Mixed bucket split cleanly (200 + 100 = 300, no double counting).
	if byID["mixed-codex"].TotalTokens() != 200 || byID["mixed-cli"].TotalTokens() != 100 {
		t.Fatalf("mixed bucket mismatch: codex=%+v cli=%+v", byID["mixed-codex"], byID["mixed-cli"])
	}
	// Pure CLI bucket and growing CLI bucket replaced old codex rows.
	if _, exists := byID["pure-codex"]; exists || byID["pure-cli"].TotalTokens() != 100 {
		t.Fatalf("pure CLI migration failed: %+v", byID)
	}
	if _, exists := byID["grow-codex"]; exists || byID["grow-cli"].TotalTokens() != 150 {
		t.Fatalf("growing CLI migration failed: %+v", byID)
	}
	// Partial scan did not delete unaccounted stored bucket; other host stayed intact.
	if byID["partial-codex"].TotalTokens() != 360 || byID["other-host"].TotalTokens() != 100 {
		t.Fatalf("conservative retention violated: partial=%+v other=%+v", byID["partial-codex"], byID["other-host"])
	}
	// CLI session migrated cleanly without double counting; Desktop session retained.
	if _, exists := byID["sess-old-codex"]; exists || byID["sess-new-cli"].Source != "codex-cli" || byID["sess-desktop"].Source != "codex" {
		t.Fatalf("session migration mismatch: %+v", byID)
	}

	// Once migrated, if CLI logs later rotate out, historical codex-cli rows must survive.
	afterRotation := []domain.UsageEvent{
		{EventID: "mixed-codex", RecordType: domain.UsageRecordBucket, Hostname: "mac", Source: "codex", Model: "gpt-6", Project: "app", Timestamp: tsMixed, InputTokens: 170, OutputTokens: 30},
		{EventID: "sess-desktop", RecordType: domain.UsageRecordSession, Hostname: "mac", Source: "codex", Model: "session", Project: "app", SessionID: "hash-desk-1", Timestamp: tsMixed, MessageCount: 6, UserMessageCount: 3},
	}
	if err := store.Merge(t.Context(), afterRotation); err != nil {
		t.Fatal(err)
	}
	rows, err = store.ReadAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	byID = map[string]domain.UsageEvent{}
	for _, r := range rows {
		byID[r.EventID] = r
	}
	if byID["mixed-cli"].TotalTokens() != 100 || byID["pure-cli"].TotalTokens() != 100 || byID["sess-new-cli"].Source != "codex-cli" {
		t.Fatalf("rotated codex-cli history was lost: %+v", byID)
	}
}
