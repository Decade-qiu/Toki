package collector

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

type basicSource struct {
	id     string
	events []domain.UsageEvent
	err    error
}

func (b *basicSource) ID() string { return b.id }
func (b *basicSource) Scan(context.Context) ([]domain.UsageEvent, error) {
	return b.events, b.err
}

type richSource struct {
	id           string
	hostname     string
	fullSnapshot bool
	scanEvents   []domain.UsageEvent
	freshEvents  []domain.UsageEvent
}

func (r *richSource) ID() string         { return r.id }
func (r *richSource) Hostname() string   { return r.hostname }
func (r *richSource) FullSnapshot() bool { return r.fullSnapshot }
func (r *richSource) Scan(context.Context) ([]domain.UsageEvent, error) {
	return r.scanEvents, nil
}
func (r *richSource) ScanFresh(context.Context) ([]domain.UsageEvent, error) {
	return r.freshEvents, nil
}

func TestNewScannerValidation(t *testing.T) {
	t.Parallel()
	if _, err := NewScanner(nil); err == nil {
		t.Fatal("expected error for nil source")
	}
	if _, err := NewScanner(&basicSource{id: "dup"}, &basicSource{id: "dup"}); err == nil {
		t.Fatal("expected error for duplicate source ID")
	}
}

func TestScannerDispatchDeduplicationAndOrdering(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)
	zeta := &richSource{
		id:           "zeta",
		hostname:     "mac-1",
		fullSnapshot: true,
		scanEvents: []domain.UsageEvent{
			{EventID: "e1", Source: "codex", Timestamp: ts, InputTokens: 100, OutputTokens: 10},
			{EventID: "e1", Source: "codex", Timestamp: ts, InputTokens: 80, OutputTokens: 30},
		},
		freshEvents: []domain.UsageEvent{
			{EventID: "fresh-1", Source: "codex", Timestamp: ts, InputTokens: 50},
		},
	}
	alpha := &basicSource{
		id:  "alpha",
		err: errors.New("boom"),
	}
	scanner, err := NewScanner(zeta, alpha)
	if err != nil {
		t.Fatal(err)
	}

	got := scanner.Scan(context.Background())
	if len(got) != 2 || got[0].Source != "alpha" || got[1].Source != "zeta" {
		t.Fatalf("results not sorted by source ID: %+v", got)
	}
	if got[0].Err == nil || got[0].FullSnapshot || got[0].Hostname != "" {
		t.Fatalf("unexpected alpha result: %+v", got[0])
	}
	if !got[1].FullSnapshot || got[1].Hostname != "mac-1" || len(got[1].Events) != 1 {
		t.Fatalf("unexpected zeta result: %+v", got[1])
	}
	// DeduplicateEvents takes per-column max: input=100, output=30.
	if got[1].Events[0].InputTokens != 100 || got[1].Events[0].OutputTokens != 30 {
		t.Fatalf("unexpected deduped event: %+v", got[1].Events[0])
	}

	fresh := scanner.ScanFresh(context.Background())
	if len(fresh[1].Events) != 1 || fresh[1].Events[0].EventID != "fresh-1" {
		t.Fatalf("ScanFresh did not dispatch to FreshSource: %+v", fresh[1].Events)
	}
}
