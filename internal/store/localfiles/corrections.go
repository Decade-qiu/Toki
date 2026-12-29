package localfiles

import (
	"time"

	"github.com/decade-app/decade/internal/domain"
)

// retainedHistory excludes only rows the scan can account for in full. All
// other rows still go through the usual per-column maximum merge.
func retainedHistory(stored, incoming []domain.UsageEvent) []domain.UsageEvent {
	// Hub used to assign a single name per enum across all databases.
	// A change of name can split one bucket into several event IDs. Accept
	// that redistribution only when every token category balances.
	type interval struct {
		host, source, project string
		start                 time.Time
	}
	hubTotals := func(events []domain.UsageEvent) map[interval]domain.TokenCounts {
		totals := make(map[interval]domain.TokenCounts)
		for _, e := range events {
			if e.RecordType != domain.UsageRecordBucket || (e.Source != "antigravity" && e.Source != "antigravity-ide") || e.Project != e.Source {
				continue
			}
			k := interval{e.Hostname, e.Source, e.Project, e.Timestamp.UTC()}
			n := totals[k]
			n.Add(e)
			totals[k] = n
		}
		return totals
	}

	corrections := make(map[string]domain.TokenCounts)
	for _, e := range incoming {
		if e.PreviousUsage != nil && e.Source == "codex" && e.RecordType == domain.UsageRecordBucket {
			corrections[e.EventID] = *e.PreviousUsage
		}
	}
	fresh := hubTotals(incoming)
	if len(fresh) == 0 && len(corrections) == 0 {
		return stored
	}
	old := hubTotals(stored)
	kept := stored[:0]
	for _, e := range stored {
		if e.RecordType == domain.UsageRecordBucket {
			if expected, ok := corrections[e.EventID]; ok && e.Source == "codex" {
				var actual domain.TokenCounts
				actual.Add(e)
				if actual == expected {
					continue
				}
			}
			k := interval{e.Hostname, e.Source, e.Project, e.Timestamp.UTC()}
			if n, ok := fresh[k]; ok && n == old[k] {
				continue
			}
		}
		kept = append(kept, e)
	}
	return kept
}
