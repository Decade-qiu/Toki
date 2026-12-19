package collector

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/decade-app/decade/internal/domain"
)

type Source interface {
	ID() string
	Scan(context.Context) ([]domain.UsageEvent, error)
}

// FreshSource can bypass parser caches for explicit history rebuilds.
type FreshSource interface {
	ScanFresh(context.Context) ([]domain.UsageEvent, error)
}

type FullSnapshotSource interface {
	FullSnapshot() bool
}

// HostScopedSource reports which canonical hostname its scans represent so
// destructive rebuilds replace only local-host rows and never discard history
// imported from other machines.
type HostScopedSource interface {
	Hostname() string
}

type SourceResult struct {
	Source       string
	Hostname     string
	Events       []domain.UsageEvent
	FullSnapshot bool
	Duration     time.Duration
	Err          error
}

type Scanner struct {
	sources []Source
}

func NewScanner(sources ...Source) (*Scanner, error) {
	seen := make(map[string]bool, len(sources))
	for _, source := range sources {
		if source == nil {
			return nil, errors.New("collector source cannot be nil")
		}
		if seen[source.ID()] {
			return nil, fmt.Errorf("duplicate collector source %q", source.ID())
		}
		seen[source.ID()] = true
	}
	return &Scanner{sources: append([]Source(nil), sources...)}, nil
}

func (s *Scanner) Scan(ctx context.Context) []SourceResult {
	return s.scan(ctx, false)
}

func (s *Scanner) ScanFresh(ctx context.Context) []SourceResult {
	return s.scan(ctx, true)
}

func (s *Scanner) scan(ctx context.Context, fresh bool) []SourceResult {
	results := make(chan SourceResult, len(s.sources))
	var wg sync.WaitGroup

	for _, source := range s.sources {
		source := source
		wg.Add(1)
		go func() {
			defer wg.Done()
			started := time.Now()
			scan := source.Scan
			if f, ok := source.(FreshSource); fresh && ok {
				scan = f.ScanFresh
			}
			events, err := scan(ctx)
			if err == nil {
				events = domain.DeduplicateEvents(events)
			}
			fullSnapshot := false
			if candidate, ok := source.(FullSnapshotSource); ok {
				fullSnapshot = candidate.FullSnapshot()
			}
			hostname := ""
			if candidate, ok := source.(HostScopedSource); ok {
				hostname = candidate.Hostname()
			}
			results <- SourceResult{
				Source:       source.ID(),
				Hostname:     hostname,
				Events:       events,
				FullSnapshot: fullSnapshot,
				Duration:     time.Since(started),
				Err:          err,
			}
		}()
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	out := make([]SourceResult, 0, len(s.sources))
	for result := range results {
		out = append(out, result)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Source < out[j].Source
	})
	return out
}
