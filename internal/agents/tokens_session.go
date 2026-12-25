package agents

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"
)

// Session event deduplication and per-session metric extraction.

// dedupeEventsByEventID collapses SessionEvents that share the same
// (Source, EventID) — typically a fork copy reusing the upstream provider's
// message id under a different SessionID/file. First occurrence (sorted by
// Timestamp, then SessionID for determinism) wins, so the original session
// keeps the pre-fork events and the fork session retains only its post-fork
// additions. Events with empty EventID are passed through unchanged so
// parsers that don't expose a stable id keep their pre-existing behavior.
func dedupeEventsByEventID(events []SessionEvent) []SessionEvent {
	if len(events) == 0 {
		return events
	}

	indexed := make([]int, len(events))
	for i := range indexed {
		indexed[i] = i
	}
	sort.SliceStable(indexed, func(a, b int) bool {
		ea, eb := events[indexed[a]], events[indexed[b]]
		if !ea.Timestamp.Equal(eb.Timestamp) {
			return ea.Timestamp.Before(eb.Timestamp)
		}
		return ea.SessionID < eb.SessionID
	})

	keep := make([]bool, len(events))
	seen := make(map[string]bool, len(events))
	for _, idx := range indexed {
		ev := events[idx]
		if ev.EventID == "" {
			keep[idx] = true
			continue
		}
		key := ev.Source + "\x00" + ev.EventID
		if seen[key] {
			continue
		}
		seen[key] = true
		keep[idx] = true
	}

	out := events[:0]
	for i, ev := range events {
		if keep[i] {
			out = append(out, ev)
		}
	}
	return out
}

func ExtractSessions(events []SessionEvent, source string) []SessionPayload {
	events = dedupeEventsByEventID(events)
	type groupKey struct {
		source    string
		sessionID string
	}
	groups := make(map[groupKey][]SessionEvent)
	for _, e := range events {
		e.Source = sessionEventSource(source, e)
		groups[groupKey{source: e.Source, sessionID: e.SessionID}] = append(groups[groupKey{source: e.Source, sessionID: e.SessionID}], e)
	}

	var sessions []SessionPayload
	for key, evts := range groups {
		sort.Slice(evts, func(i, j int) bool {
			return evts[i].Timestamp.Before(evts[j].Timestamp)
		})

		first := evts[0]
		last := evts[len(evts)-1]
		durationSeconds := int(last.Timestamp.Sub(first.Timestamp).Seconds())
		var skills []string

		var activeSeconds, userMessageCount int
		var turnStart, turnEnd *time.Time
		waitingForFirstResponse := false

		for _, ev := range evts {
			skills = mergeSkills(skills, ev.Skills)
			if ev.Role == "user" {
				if !ev.Synthetic {
					userMessageCount++
				}
				if turnStart != nil && turnEnd != nil && turnEnd.After(*turnStart) {
					activeSeconds += int(turnEnd.Sub(*turnStart).Seconds())
				}
				turnStart = nil
				turnEnd = nil
				waitingForFirstResponse = true
			} else if waitingForFirstResponse {
				ts := ev.Timestamp
				turnStart = &ts
				turnEnd = &ts
				waitingForFirstResponse = false
			} else if turnStart != nil {
				ts := ev.Timestamp
				turnEnd = &ts
			}
		}
		if turnStart != nil && turnEnd != nil && turnEnd.After(*turnStart) {
			activeSeconds += int(turnEnd.Sub(*turnStart).Seconds())
		}

		hash := sha256.Sum256([]byte(key.sessionID))
		sessionHash := hex.EncodeToString(hash[:])[:16]

		sessions = append(sessions, SessionPayload{
			Source:           first.Source,
			Project:          first.Project,
			Skills:           skills,
			SessionHash:      sessionHash,
			Hostname:         "", // filled by caller
			FirstMessageAt:   first.Timestamp.UTC().Format(time.RFC3339),
			LastMessageAt:    last.Timestamp.UTC().Format(time.RFC3339),
			DurationSeconds:  durationSeconds,
			ActiveSeconds:    activeSeconds,
			MessageCount:     len(evts),
			UserMessageCount: userMessageCount,
		})
	}
	return sessions
}

func sessionEventSource(fallback string, ev SessionEvent) string {
	if ev.Source != "" {
		return ev.Source
	}
	return fallback
}
