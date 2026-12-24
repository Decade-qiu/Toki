package application

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/collector"
	"github.com/decade-app/decade/internal/domain"
)

type stubSource struct {
	id           string
	fullSnapshot bool
	hostname     string
	events       []domain.UsageEvent
	freshEvents  []domain.UsageEvent
	err          error
	scanDelay    time.Duration
	onScan       func(fresh bool)
}

func (s *stubSource) ID() string         { return s.id }
func (s *stubSource) FullSnapshot() bool { return s.fullSnapshot }
func (s *stubSource) Hostname() string   { return s.hostname }
func (s *stubSource) Scan(ctx context.Context) ([]domain.UsageEvent, error) {
	if s.scanDelay > 0 {
		time.Sleep(s.scanDelay)
	}
	if s.onScan != nil {
		s.onScan(false)
	}
	return s.events, s.err
}
func (s *stubSource) ScanFresh(ctx context.Context) ([]domain.UsageEvent, error) {
	if s.scanDelay > 0 {
		time.Sleep(s.scanDelay)
	}
	if s.onScan != nil {
		s.onScan(true)
	}
	if s.freshEvents != nil {
		return s.freshEvents, s.err
	}
	return s.events, s.err
}

type memStore struct {
	mu                 sync.Mutex
	events             []domain.UsageEvent
	mergeCalls         int
	replaceAllCalls    int
	replaceSourceCalls map[string]int
}

func (m *memStore) ReadAll(context.Context) ([]domain.UsageEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.UsageEvent(nil), m.events...), nil
}

func (m *memStore) ReplaceSource(_ context.Context, source string, events []domain.UsageEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.replaceSourceCalls == nil {
		m.replaceSourceCalls = make(map[string]int)
	}
	m.replaceSourceCalls[source]++
	kept := m.events[:0]
	for _, ev := range m.events {
		if ev.Source != source {
			kept = append(kept, ev)
		}
	}
	m.events = append(kept, events...)
	return nil
}

func (m *memStore) Merge(_ context.Context, events []domain.UsageEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mergeCalls++
	m.events = domain.DeduplicateEvents(append(m.events, events...))
	return nil
}

func (m *memStore) ReplaceAll(_ context.Context, events []domain.UsageEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.replaceAllCalls++
	m.events = append([]domain.UsageEvent(nil), events...)
	return nil
}

type hostAwareMemStore struct {
	memStore
	replaceHostCalls []string
}

func (h *hostAwareMemStore) ReplaceHost(_ context.Context, host string, events []domain.UsageEvent) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.replaceHostCalls = append(h.replaceHostCalls, host)
	kept := make([]domain.UsageEvent, 0, len(h.events)+len(events))
	for _, ev := range h.events {
		if ev.Hostname != host {
			kept = append(kept, ev)
		}
	}
	h.events = append(kept, events...)
	return nil
}

type stubQuotas struct {
	mu           sync.Mutex
	cards        []domain.QuotaCard
	refreshCalls int
	saveErr      error
}

func (q *stubQuotas) Cards() []domain.QuotaCard {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]domain.QuotaCard(nil), q.cards...)
}

func (q *stubQuotas) Refresh(context.Context) []domain.QuotaCard {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.refreshCalls++
	return append([]domain.QuotaCard(nil), q.cards...)
}

func (q *stubQuotas) LastSaveError() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.saveErr
}

func TestServiceRefreshPartialFailureAndQuotas(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	good := &stubSource{
		id:           "good-source",
		fullSnapshot: true,
		events: []domain.UsageEvent{{
			EventID:     "e1",
			Source:      "codex",
			Model:       "gpt-5.4",
			Timestamp:   now,
			InputTokens: 100,
		}},
	}
	bad := &stubSource{
		id:  "bad-source",
		err: errors.New("disk timeout"),
	}
	scanner, err := collector.NewScanner(good, bad)
	if err != nil {
		t.Fatal(err)
	}
	store := &memStore{}
	quotas := &stubQuotas{
		cards: []domain.QuotaCard{
			{Provider: "codex", DisplayName: "Codex", Status: "ok"},
			{Provider: "claude-code", DisplayName: "Claude Code", Status: "error", Stale: true},
		},
	}
	snapPath := filepath.Join(t.TempDir(), "snapshot-cache.json")
	svc := NewService(scanner, store, quotas, snapPath)

	summary, err := svc.Refresh(context.Background())
	if err == nil {
		t.Fatal("expected partial refresh error")
	}
	if len(summary.Sources) != 2 {
		t.Fatalf("sources = %+v, want 2", summary.Sources)
	}
	if len(summary.Providers) != 2 || summary.Providers[1].Provider != "claude-code" || !summary.Providers[1].Stale {
		t.Fatalf("unexpected providers summary: %+v", summary.Providers)
	}
	if store.mergeCalls != 1 {
		t.Fatalf("mergeCalls = %d, want 1", store.mergeCalls)
	}
	raw, readErr := os.ReadFile(snapPath)
	if readErr != nil {
		t.Fatalf("snapshot not written on partial failure: %v", readErr)
	}
	var snap analytics.Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if snap.Periods["all"].Totals.Total != 100 || len(snap.Quotas) != 2 {
		t.Fatalf("unexpected snapshot content: total=%d quotas=%d", snap.Periods["all"].Totals.Total, len(snap.Quotas))
	}
}

func TestServiceRefreshNonFullSnapshotUsesReplaceSource(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	src := &stubSource{
		id:           "claude-code",
		fullSnapshot: false,
		events: []domain.UsageEvent{{
			EventID:     "c1",
			Source:      "claude-code",
			Model:       "claude-sonnet-4-5",
			Timestamp:   now,
			InputTokens: 250,
		}},
	}
	scanner, err := collector.NewScanner(src)
	if err != nil {
		t.Fatal(err)
	}
	store := &memStore{
		events: []domain.UsageEvent{
			{EventID: "old-claude", Source: "claude-code", Timestamp: now, InputTokens: 999},
			{EventID: "keep-codex", Source: "codex", Timestamp: now, InputTokens: 50},
		},
	}
	svc := NewService(scanner, store, nil, "")
	if _, err := svc.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if store.replaceSourceCalls["claude-code"] != 1 {
		t.Fatalf("replaceSourceCalls = %+v", store.replaceSourceCalls)
	}
	all, _ := store.ReadAll(context.Background())
	if len(all) != 2 {
		t.Fatalf("events = %+v, want 2", all)
	}
}

func TestServiceRebuildPreservesForeignHostAndFallsBackWithoutHostSupport(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()

	t.Run("host-replacing store preserves foreign host", func(t *testing.T) {
		t.Parallel()
		var freshCalled bool
		src := &stubSource{
			id:           "agent-logs",
			fullSnapshot: true,
			hostname:     "mac-local",
			freshEvents: []domain.UsageEvent{{
				EventID:     "local-new",
				Hostname:    "mac-local",
				Source:      "codex",
				Model:       "gpt-5.4",
				Timestamp:   now,
				InputTokens: 300,
			}},
			onScan: func(fresh bool) { freshCalled = fresh },
		}
		scanner, _ := collector.NewScanner(src)
		store := &hostAwareMemStore{
			memStore: memStore{
				events: []domain.UsageEvent{
					{EventID: "foreign-1", Hostname: "mac-other", Source: "codex", Timestamp: now, InputTokens: 500},
					{EventID: "local-old", Hostname: "mac-local", Source: "codex", Timestamp: now, InputTokens: 900},
				},
			},
		}
		svc := NewService(scanner, store, nil, "")
		if _, err := svc.Rebuild(context.Background()); err != nil {
			t.Fatalf("Rebuild: %v", err)
		}
		if !freshCalled {
			t.Fatal("expected ScanFresh to be called during Rebuild")
		}
		if len(store.replaceHostCalls) != 1 || store.replaceHostCalls[0] != "mac-local" {
			t.Fatalf("replaceHostCalls = %+v", store.replaceHostCalls)
		}
		all, _ := store.ReadAll(context.Background())
		if len(all) != 2 {
			t.Fatalf("unexpected events after host-scoped rebuild: %+v", all)
		}
	})

	t.Run("plain store falls back to ReplaceAll", func(t *testing.T) {
		t.Parallel()
		src := &stubSource{
			id:           "agent-logs",
			fullSnapshot: true,
			hostname:     "mac-local",
			freshEvents: []domain.UsageEvent{{
				EventID:     "local-only",
				Hostname:    "mac-local",
				Source:      "codex",
				Timestamp:   now,
				InputTokens: 120,
			}},
		}
		scanner, _ := collector.NewScanner(src)
		store := &memStore{
			events: []domain.UsageEvent{{EventID: "stale", Source: "codex", Timestamp: now, InputTokens: 1}},
		}
		svc := NewService(scanner, store, nil, "")
		if _, err := svc.Rebuild(context.Background()); err != nil {
			t.Fatalf("Rebuild: %v", err)
		}
		if store.replaceAllCalls != 1 {
			t.Fatalf("replaceAllCalls = %d, want 1", store.replaceAllCalls)
		}
	})
}

func TestServiceRefreshSerializesConcurrentCallers(t *testing.T) {
	t.Parallel()
	var active atomic.Int32
	var maxConcurrent atomic.Int32
	src := &stubSource{
		id:           "agent-logs",
		fullSnapshot: true,
		onScan: func(bool) {
			cur := active.Add(1)
			defer active.Add(-1)
			for {
				prev := maxConcurrent.Load()
				if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(25 * time.Millisecond)
		},
	}
	scanner, _ := collector.NewScanner(src)
	store := &memStore{}
	svc := NewService(scanner, store, nil, filepath.Join(t.TempDir(), "snapshot-cache.json"))

	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Refresh(context.Background()); err != nil {
				t.Errorf("Refresh failed: %v", err)
			}
		}()
	}
	wg.Wait()

	if maxConcurrent.Load() != 1 {
		t.Fatalf("max concurrent refreshes = %d, want 1", maxConcurrent.Load())
	}
}

func TestServiceRefreshSurfacesQuotaCacheSaveError(t *testing.T) {
	t.Parallel()
	src := &stubSource{id: "agent-logs", fullSnapshot: true}
	scanner, err := collector.NewScanner(src)
	if err != nil {
		t.Fatal(err)
	}
	store := &memStore{}
	quotas := &stubQuotas{
		cards:   []domain.QuotaCard{{Provider: "codex", Status: "ok"}},
		saveErr: errors.New("disk full"),
	}
	snapPath := filepath.Join(t.TempDir(), "snapshot-cache.json")
	svc := NewService(scanner, store, quotas, snapPath)

	_, err = svc.Refresh(context.Background())
	if err == nil || !strings.Contains(err.Error(), "quota-cache:") {
		t.Fatalf("Refresh err = %v, want quota-cache error", err)
	}
	if _, statErr := os.Stat(snapPath); statErr != nil {
		t.Fatalf("expected snapshot to still be written despite quota cache save error: %v", statErr)
	}
}
