package application

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/decade-app/decade/internal/analytics"
	"github.com/decade-app/decade/internal/collector"
	"github.com/decade-app/decade/internal/domain"
)

type UsageStore interface {
	ReadAll(context.Context) ([]domain.UsageEvent, error)
	ReplaceSource(context.Context, string, []domain.UsageEvent) error
	Merge(context.Context, []domain.UsageEvent) error
	ReplaceAll(context.Context, []domain.UsageEvent) error
}

type hostReplacingStore interface {
	ReplaceHost(context.Context, string, []domain.UsageEvent) error
}

type QuotaSource interface {
	Cards() []domain.QuotaCard
	Refresh(context.Context) []domain.QuotaCard
}

type quotaSaveErrorReporter interface {
	LastSaveError() error
}

type Service struct {
	scanner      *collector.Scanner
	store        UsageStore
	quotas       QuotaSource
	snapshotFile string
	refreshMu    sync.Mutex
	stateMu      sync.RWMutex
	lastRefresh  *analytics.RefreshSummary
}

func NewService(scanner *collector.Scanner, store UsageStore, quotas QuotaSource, snapshotFile string) *Service {
	return &Service{
		scanner:      scanner,
		store:        store,
		quotas:       quotas,
		snapshotFile: snapshotFile,
	}
}

func (s *Service) Refresh(ctx context.Context) (analytics.RefreshSummary, error) {
	return s.refresh(ctx, false)
}

// Rebuild refreshes and then keeps only what this scan saw, dropping history
// that the agents have since expired. It is the way to re-apply a corrected
// parser or price catalog to rows a normal refresh would leave untouched.
func (s *Service) Rebuild(ctx context.Context) (analytics.RefreshSummary, error) {
	return s.refresh(ctx, true)
}

func (s *Service) refresh(ctx context.Context, rebuild bool) (analytics.RefreshSummary, error) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	started := time.Now().UTC()
	quotaResults := make(chan []domain.QuotaCard, 1)
	if s.quotas != nil {
		go func() {
			quotaResults <- s.quotas.Refresh(ctx)
			close(quotaResults)
		}()
	} else {
		close(quotaResults)
	}
	scan := s.scanner.Scan
	if rebuild {
		scan = s.scanner.ScanFresh
	}
	results := scan(ctx)
	summary := analytics.RefreshSummary{
		StartedAt: started,
		Sources:   make([]analytics.RefreshSourceSummary, 0, len(results)),
	}
	var failures []string
	for _, result := range results {
		item := analytics.RefreshSourceSummary{
			Source:     result.Source,
			EventCount: len(result.Events),
			DurationMS: result.Duration.Milliseconds(),
		}
		if result.Err != nil {
			item.Error = result.Err.Error()
			failures = append(failures, result.Source+": "+result.Err.Error())
		} else if result.FullSnapshot {
			write := s.store.Merge
			if rebuild {
				if host := strings.TrimSpace(result.Hostname); host != "" {
					if hs, ok := s.store.(hostReplacingStore); ok {
						write = func(ctx context.Context, events []domain.UsageEvent) error {
							return hs.ReplaceHost(ctx, host, events)
						}
					} else {
						write = s.store.ReplaceAll
					}
				} else {
					write = s.store.ReplaceAll
				}
			}
			if err := write(ctx, result.Events); err != nil {
				item.Error = err.Error()
				failures = append(failures, result.Source+": "+err.Error())
			}
		} else if err := s.store.ReplaceSource(ctx, result.Source, result.Events); err != nil {
			item.Error = err.Error()
			failures = append(failures, result.Source+": "+err.Error())
		}
		summary.Sources = append(summary.Sources, item)
	}
	for cards := range quotaResults {
		for _, card := range cards {
			summary.Providers = append(summary.Providers, analytics.RefreshProviderSummary{
				Provider: card.Provider,
				Status:   card.Status,
				Stale:    card.Stale,
			})
		}
	}
	if reporter, ok := s.quotas.(quotaSaveErrorReporter); ok {
		if err := reporter.LastSaveError(); err != nil {
			failures = append(failures, "quota-cache: "+err.Error())
		}
	}
	summary.FinishedAt = time.Now().UTC()

	s.stateMu.Lock()
	s.lastRefresh = &summary
	s.stateMu.Unlock()

	if _, err := s.Snapshot(ctx); err != nil {
		failures = append(failures, "snapshot: "+err.Error())
	}
	if len(failures) > 0 {
		return summary, fmt.Errorf("refresh completed with errors: %s", strings.Join(failures, "; "))
	}
	return summary, nil
}

func (s *Service) Snapshot(ctx context.Context) (analytics.Snapshot, error) {
	events, err := s.store.ReadAll(ctx)
	if err != nil {
		return analytics.Snapshot{}, err
	}
	s.stateMu.RLock()
	refresh := s.lastRefresh
	s.stateMu.RUnlock()
	var quotaCards []domain.QuotaCard
	if s.quotas != nil {
		quotaCards = s.quotas.Cards()
	}
	snapshot := analytics.Build(events, quotaCards, time.Now(), refresh)
	if strings.TrimSpace(s.snapshotFile) != "" {
		if err := writeJSONAtomic(s.snapshotFile, snapshot); err != nil {
			return analytics.Snapshot{}, fmt.Errorf("write snapshot cache: %w", err)
		}
	}
	return snapshot, nil
}

func writeJSONAtomic(path string, value any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".snapshot-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	committed := false
	defer func() {
		_ = temp.Close()
		if !committed {
			_ = os.Remove(tempPath)
		}
	}()
	if err := temp.Chmod(0o600); err != nil {
		return err
	}
	encoder := json.NewEncoder(temp)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	committed = true
	return nil
}
