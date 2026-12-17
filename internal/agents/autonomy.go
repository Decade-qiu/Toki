package agents

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"
)

const (
	autonomySchemaVersion = 1
	autonomyIdleCap       = 30 * time.Minute
)

func autonomyWindow(now time.Time) (time.Time, time.Time) {
	end := now.UTC()
	return end.AddDate(0, 0, -7), end
}

func autonomySessionsFromResult(r *ParseResult, source string, windowStart, windowEnd time.Time) []AutonomySessionPayload {
	if r == nil || len(r.Events) == 0 {
		return nil
	}
	return BuildAutonomySessions(r.Events, source, windowStart, windowEnd)
}

func unsupportedAutonomySessionsFromSessions(sessions []SessionPayload, source string, windowStart, windowEnd time.Time) []AutonomySessionPayload {
	if len(sessions) == 0 {
		return nil
	}
	computedAt := time.Now().UTC().Format(time.RFC3339)
	out := make([]AutonomySessionPayload, 0, len(sessions))
	for _, session := range sessions {
		if session.SessionHash == "" || session.FirstMessageAt == "" || session.LastMessageAt == "" {
			continue
		}
		sessionSource := session.Source
		if sessionSource == "" {
			sessionSource = source
		}
		first, err := time.Parse(time.RFC3339, session.FirstMessageAt)
		if err != nil {
			continue
		}
		last, err := time.Parse(time.RFC3339, session.LastMessageAt)
		if err != nil || last.Before(first) {
			continue
		}
		if !sessionOverlapsWindow(first, last, windowStart, windowEnd) {
			continue
		}

		agentEvents := session.MessageCount - session.UserMessageCount
		if agentEvents < 0 {
			agentEvents = 0
		}
		project := session.Project
		if project == "" {
			project = "unknown"
		}
		payload := AutonomySessionPayload{
			Source:                 sessionSource,
			Project:                project,
			Skills:                 normalizeSkills(session.Skills),
			SessionHash:            session.SessionHash,
			FirstEventAt:           first.UTC().Format(time.RFC3339),
			LastEventAt:            last.UTC().Format(time.RFC3339),
			AutonomyStatus:         "unsupported",
			Confidence:             "low",
			ConfidenceReasons:      []string{"source_without_handoff_events"},
			MessageCount:           session.MessageCount,
			UserMessageCount:       session.UserMessageCount,
			AgentEventCount:        agentEvents,
			SchemaVersion:          autonomySchemaVersion,
			ParserVersion:          cliVersion(),
			ComputedAt:             computedAt,
			ClarificationTurnCount: 0,
		}
		if session.UserMessageCount > 0 {
			payload.FirstUserAt = first.UTC().Format(time.RFC3339)
		}
		out = append(out, payload)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FirstEventAt == out[j].FirstEventAt {
			return out[i].SessionHash < out[j].SessionHash
		}
		return out[i].FirstEventAt < out[j].FirstEventAt
	})
	return out
}

func BuildAutonomySessions(events []SessionEvent, source string, windowStart, windowEnd time.Time) []AutonomySessionPayload {
	events = dedupeEventsByEventID(events)
	type groupKey struct {
		source    string
		sessionID string
	}
	groups := make(map[groupKey][]SessionEvent)
	for _, ev := range events {
		if ev.SessionID == "" || ev.Timestamp.IsZero() {
			continue
		}
		ev.Source = sessionEventSource(source, ev)
		key := groupKey{source: ev.Source, sessionID: ev.SessionID}
		groups[key] = append(groups[key], ev)
	}

	computedAt := time.Now().UTC().Format(time.RFC3339)
	out := make([]AutonomySessionPayload, 0, len(groups))
	for key, evts := range groups {
		sort.Slice(evts, func(i, j int) bool {
			if evts[i].Timestamp.Equal(evts[j].Timestamp) {
				if evts[i].Role != evts[j].Role {
					return evts[i].Role == "user"
				}
				return evts[i].EventID < evts[j].EventID
			}
			return evts[i].Timestamp.Before(evts[j].Timestamp)
		})
		first := evts[0]
		last := evts[len(evts)-1]
		if !sessionOverlapsWindow(first.Timestamp, last.Timestamp, windowStart, windowEnd) {
			continue
		}

		var skills []string
		var firstUser *SessionEvent
		var handoff *SessionEvent
		userMessages := 0
		agentEvents := 0
		toolCalls := 0
		for i := range evts {
			ev := &evts[i]
			skills = mergeSkills(skills, ev.Skills)
			if ev.Role == "user" && !ev.Synthetic {
				userMessages++
				if firstUser == nil {
					firstUser = ev
				}
			}
			if ev.HandoffEligible {
				toolCalls++
			}
			if ev.Role != "user" || ev.AutonomousActivity || ev.HandoffEligible {
				agentEvents++
			}
			if firstUser != nil && handoff == nil && ev.HandoffEligible && !ev.Timestamp.Before(firstUser.Timestamp) {
				handoff = ev
			}
		}

		payload := AutonomySessionPayload{
			Source:           first.Source,
			Project:          first.Project,
			Skills:           skills,
			SessionHash:      sessionHash(key.sessionID),
			FirstEventAt:     first.Timestamp.UTC().Format(time.RFC3339),
			LastEventAt:      last.Timestamp.UTC().Format(time.RFC3339),
			MessageCount:     len(evts),
			UserMessageCount: userMessages,
			AgentEventCount:  agentEvents,
			ToolCallCount:    toolCalls,
			SchemaVersion:    autonomySchemaVersion,
			ParserVersion:    cliVersion(),
			ComputedAt:       computedAt,
		}
		if payload.Project == "" {
			payload.Project = "unknown"
		}

		if firstUser != nil {
			payload.FirstUserAt = firstUser.Timestamp.UTC().Format(time.RFC3339)
		}

		if firstUser == nil {
			payload.AutonomyStatus = "insufficient_events"
			payload.Confidence = "low"
			payload.ConfidenceReasons = []string{"missing_real_user_event"}
			out = append(out, payload)
			continue
		}
		if handoff == nil {
			payload.AutonomyStatus = "no_handoff"
			payload.Confidence = "low"
			payload.ConfidenceReasons = []string{"missing_handoff_evidence"}
			out = append(out, payload)
			continue
		}

		handoffAt := handoff.Timestamp
		payload.HandoffAt = handoffAt.UTC().Format(time.RFC3339)
		payload.HandoffReason = handoffReason(*handoff)
		payload.AutonomyStatus = "tracked"
		payload.Confidence = autonomyConfidence(first.Source, *handoff)
		payload.ConfidenceReasons = autonomyConfidenceReasons(payload.Confidence, *handoff)

		for _, ev := range evts {
			if ev.Role == "user" && !ev.Synthetic {
				if ev.Timestamp.Before(handoffAt) {
					payload.ClarificationTurnCount++
				} else if ev.Timestamp.After(handoffAt) {
					payload.InterventionCount++
				}
			}
		}
		payload.ObservedAutonomousSeconds, payload.ClippedIdleSeconds = observedAutonomousSeconds(evts, handoffAt)
		out = append(out, payload)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].FirstEventAt == out[j].FirstEventAt {
			return out[i].SessionHash < out[j].SessionHash
		}
		return out[i].FirstEventAt < out[j].FirstEventAt
	})
	return out
}

func sessionOverlapsWindow(first, last, windowStart, windowEnd time.Time) bool {
	if windowStart.IsZero() || windowEnd.IsZero() {
		return true
	}
	return !last.Before(windowStart) && first.Before(windowEnd)
}

func sessionHash(sessionID string) string {
	h := sha256.Sum256([]byte(sessionID))
	return hex.EncodeToString(h[:])[:16]
}

func handoffReason(ev SessionEvent) string {
	switch ev.Kind {
	case "command":
		return "first_command"
	case "file_write":
		return "first_file_edit"
	case "file_read":
		return "first_file_read"
	case "browser":
		return "first_browser_action"
	case "execution":
		return "first_execution"
	case "tool_call":
		return "first_tool_call"
	default:
		return "first_agent_activity"
	}
}

func autonomyConfidence(source string, ev SessionEvent) string {
	if ev.Kind == "message" || ev.Kind == "" {
		return "medium"
	}
	if source == "codex" || source == "claude-code" {
		return "high"
	}
	return "medium"
}

func autonomyConfidenceReasons(confidence string, ev SessionEvent) []string {
	if confidence == "high" {
		return []string{"explicit_execution_event"}
	}
	if ev.Kind == "message" || ev.Kind == "" {
		return []string{"assistant_activity_without_explicit_tool"}
	}
	return []string{"execution_event_without_high_confidence_source"}
}

func observedAutonomousSeconds(evts []SessionEvent, handoffAt time.Time) (int, int) {
	prev := handoffAt
	var observed, clipped int
	for _, ev := range evts {
		if ev.Timestamp.Before(handoffAt) {
			continue
		}
		if !(ev.AutonomousActivity || ev.HandoffEligible || (ev.Role == "user" && !ev.Synthetic)) {
			continue
		}
		if ev.Timestamp.After(prev) {
			gap := ev.Timestamp.Sub(prev)
			if gap > autonomyIdleCap {
				observed += int(autonomyIdleCap.Seconds())
				clipped += int((gap - autonomyIdleCap).Seconds())
			} else {
				observed += int(gap.Seconds())
			}
			prev = ev.Timestamp
		}
	}
	return observed, clipped
}
