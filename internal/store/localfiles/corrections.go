package localfiles

import (
	"strings"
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
	normLabel := func(v, fallback string) string {
		v = strings.TrimSpace(v)
		if v == "" {
			return fallback
		}
		return v
	}
	hubTotals := func(events []domain.UsageEvent) map[interval]domain.TokenCounts {
		totals := make(map[interval]domain.TokenCounts)
		for _, e := range events {
			if e.RecordType != domain.UsageRecordBucket || (e.Source != "antigravity" && e.Source != "antigravity-ide") || e.Project != e.Source {
				continue
			}
			k := interval{strings.TrimSpace(e.Hostname), e.Source, normLabel(e.Project, "unknown"), e.Timestamp.UTC()}
			n := totals[k]
			n.Add(e)
			totals[k] = n
		}
		return totals
	}

	// Splitting Codex CLI rollouts out of "codex" into "codex-cli" changes
	// source (and thus event_id) while preserving (hostname, model, project,
	// timestamp) for buckets and (hostname, session_id) for sessions.
	type codexBucketSlot struct {
		host, model, project string
		start                time.Time
	}
	type codexSessionKey struct {
		host, sessionID string
	}
	codexTotals := func(events []domain.UsageEvent) (map[codexBucketSlot]domain.TokenCounts, map[codexBucketSlot]bool) {
		totals := make(map[codexBucketSlot]domain.TokenCounts)
		hasCLI := make(map[codexBucketSlot]bool)
		for _, e := range events {
			source := strings.TrimSpace(e.Source)
			if e.RecordType != domain.UsageRecordBucket || (source != "codex" && source != "codex-cli") {
				continue
			}
			k := codexBucketSlot{
				strings.TrimSpace(e.Hostname),
				normLabel(e.Model, "unknown"),
				normLabel(e.Project, "unknown"),
				e.Timestamp.UTC(),
			}
			n := totals[k]
			n.Add(e)
			totals[k] = n
			if source == "codex-cli" {
				hasCLI[k] = true
			}
		}
		return totals, hasCLI
	}

	corrections := make(map[string]domain.TokenCounts)
	migratedCLISessions := make(map[codexSessionKey]bool)
	for _, e := range incoming {
		source := strings.TrimSpace(e.Source)
		if e.PreviousUsage != nil && source == "codex" && e.RecordType == domain.UsageRecordBucket {
			corrections[strings.TrimSpace(e.EventID)] = *e.PreviousUsage
		}
		if e.RecordType == domain.UsageRecordSession && source == "codex-cli" {
			if sid := strings.TrimSpace(e.SessionID); sid != "" {
				migratedCLISessions[codexSessionKey{strings.TrimSpace(e.Hostname), sid}] = true
			}
		}
	}
	freshHub := hubTotals(incoming)
	freshCodex, freshCodexHasCLI := codexTotals(incoming)
	if len(freshHub) == 0 && len(corrections) == 0 && len(freshCodexHasCLI) == 0 && len(migratedCLISessions) == 0 {
		return stored
	}
	oldHub := hubTotals(stored)
	oldCodex, storedCodexHasCLI := codexTotals(stored)
	kept := make([]domain.UsageEvent, 0, len(stored))
	for _, e := range stored {
		if e.RecordType == domain.UsageRecordSession && e.Source == "codex" &&
			migratedCLISessions[codexSessionKey{e.Hostname, e.SessionID}] {
			continue
		}
		if e.RecordType == domain.UsageRecordBucket {
			if expected, ok := corrections[e.EventID]; ok && e.Source == "codex" {
				var actual domain.TokenCounts
				actual.Add(e)
				if actual == expected {
					continue
				}
			}
			if e.Source == "codex" {
				ck := codexBucketSlot{e.Hostname, e.Model, e.Project, e.Timestamp.UTC()}
				if !storedCodexHasCLI[ck] && freshCodexHasCLI[ck] && freshCodex[ck].Covers(oldCodex[ck]) {
					continue
				}
			}
			k := interval{e.Hostname, e.Source, e.Project, e.Timestamp.UTC()}
			if n, ok := freshHub[k]; ok && n == oldHub[k] {
				continue
			}
		}
		kept = append(kept, e)
	}
	return kept
}
