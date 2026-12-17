package agents

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// grokBuildSource is the DedupKey namespace and TokenEntry.Source tag for all
// Grok Build usage. It is also the scan-job name in gatherAllUsageData.
const grokBuildSource = "grok-build"

// ParseGrokBuildWithOptions parses Grok Build usage from an explicit list of
// config dirs. An empty/nil list returns an empty result (no fallback to the
// default dirs), matching ParseRelayWithOptions / ParseOrcaDirsWithOptions so
// callers can opt out of scanning by passing [].
func ParseGrokBuildWithOptions(grokBuildDirs []string, opts scanOptions) (*ParseResult, error) {
	if len(grokBuildDirs) == 0 {
		return &ParseResult{}, nil
	}

	var files []scanFile
	for _, dir := range grokBuildDirs {
		// Grok Build stores sessions under <dir>/sessions/<urlencoded-cwd>/<session-id>/.
		// Each session dir contains updates.jsonl (per-turn turn_completed usage
		// records), signals.json (agent edit-line totals), events.jsonl (turn
		// lifecycle events), summary.json (model + created/last-active
		// timestamps), and chat_history.jsonl (the transcript). We parse each
		// session dir as one unit.
		sessionsDir := filepath.Join(dir, "sessions")
		if !fileExists(sessionsDir) {
			continue
		}

		// First level: urlencoded cwd dirs (e.g. "%2Froot%2Fworkspace").
		cwdEntries, err := os.ReadDir(sessionsDir)
		if err != nil {
			continue
		}
		for _, cwdEntry := range cwdEntries {
			if !cwdEntry.IsDir() {
				continue
			}
			cwdDir := filepath.Join(sessionsDir, cwdEntry.Name())

			// Second level: session-id dirs.
			sessionEntries, err := os.ReadDir(cwdDir)
			if err != nil {
				continue
			}
			for _, sessionEntry := range sessionEntries {
				if !sessionEntry.IsDir() {
					continue
				}
				sessionDir := filepath.Join(cwdDir, sessionEntry.Name())
				chatHistory := filepath.Join(sessionDir, "chat_history.jsonl")
				if !fileExists(chatHistory) {
					continue
				}
				cachePath := filepath.Join(sessionDir, "updates.jsonl")
				if !fileExists(cachePath) {
					cachePath = chatHistory
				}

				sd := sessionDir
				dd := dir
				cwdName := cwdEntry.Name()
				sessionName := sessionEntry.Name()
				files = append(files, scanFile{
					// Usage is finalized in updates.jsonl after the transcript
					// may have stopped changing. Key the session cache by the
					// durable update stream so a late turn_completed record is
					// visible on the next report.
					Path: cachePath,
					Parse: func() (*ParseResult, error) {
						return parseGrokBuildSession(sd, dd, cwdName, sessionName)
					},
					ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
						return nil, parseGrokBuildSessionToSink(sd, dd, cwdName, sessionName, sink)
					},
				})
			}
		}
	}

	if len(files) == 0 {
		return &ParseResult{}, nil
	}

	result, err := parseSourceFilesWithCache(grokBuildSource, files, opts)
	if result != nil {
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
		if len(result.Events) > 0 {
			result.Sessions = ExtractSessions(result.Events, grokBuildSource)
		}
	}
	return result, err
}

// parseGrokBuildDirs resolves which Grok Build directories to scan.
// Default: ~/.grok (the confirmed Grok Build data root). Override via
// DECADE_COLLECTOR_GROKBUILD_DIRS (OS-list-separated, e.g. "/path/a:/path/b") or
// GROK_BUILD_DIR (single path). DECADE_COLLECTOR_GROKBUILD_DIRS wins if both are set.
func parseGrokBuildDirs() []string {
	var raw string
	if v := os.Getenv("DECADE_COLLECTOR_GROKBUILD_DIRS"); v != "" {
		raw = v
	} else if v := os.Getenv("GROK_BUILD_DIR"); v != "" {
		raw = v
	}

	home, _ := os.UserHomeDir()
	return parsePathList(raw, defaultGrokBuildDirs(home))
}

// defaultGrokBuildDirs returns the candidate Grok Build config dirs for home.
// Only dirs that actually exist are returned, so a machine without Grok Build
// gets an empty list and ParseGrokBuild short-circuits to an empty result.
func defaultGrokBuildDirs(home string) []string {
	if strings.TrimSpace(home) == "" {
		return nil
	}
	candidates := []string{
		filepath.Join(home, ".grok"),
	}
	var dirs []string
	for _, d := range candidates {
		if fileExists(d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// grokBuildSummary is the relevant subset of a Grok Build session's
// summary.json file (see persistence.rs `Summary` upstream).
type grokBuildSummary struct {
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
	LastActiveAt    string `json:"last_active_at"`
	CurrentModelID  string `json:"current_model_id"`
	NumMessages     int    `json:"num_messages"`
	NumChatMessages int    `json:"num_chat_messages"`
}

// grokBuildTurnUsage mirrors the `usage` object of a `turn_completed` session
// update (upstream PromptUsage/PromptUsageModel, camelCase on the wire).
// Semantics confirmed against xai-org/grok-build:
//   - inputTokens is the FULL prompt size INCLUDING cache reads (the ACP
//     identity; headless reports uncached-only as input = full - cacheRead),
//   - outputTokens (completion_tokens) contains reasoningTokens as a subset
//     (OpenAI completion_tokens_details.reasoning_tokens),
//   - the usage attached to turn_completed is whole-PROMPT billing (one turn),
//     not session-cumulative, so one TokenEntry per turn sums correctly.
type grokBuildTurnUsage struct {
	InputTokens      int64                         `json:"inputTokens"`
	OutputTokens     int64                         `json:"outputTokens"`
	TotalTokens      int64                         `json:"totalTokens"`
	CachedReadTokens int64                         `json:"cachedReadTokens"`
	ReasoningTokens  int64                         `json:"reasoningTokens"`
	ModelCalls       int64                         `json:"modelCalls"`
	ModelUsage       map[string]grokBuildTurnUsage `json:"modelUsage"`
}

type grokBuildUsageBuckets struct {
	input     int64
	cacheRead int64
	output    int64
	reasoning int64
}

func (b grokBuildUsageBuckets) empty() bool {
	return b.input == 0 && b.cacheRead == 0 && b.output == 0 && b.reasoning == 0
}

func (b *grokBuildUsageBuckets) add(other grokBuildUsageBuckets) {
	b.input += other.input
	b.cacheRead += other.cacheRead
	b.output += other.output
	b.reasoning += other.reasoning
}

func (b grokBuildUsageBuckets) total() int64 {
	return b.input + b.cacheRead + b.output + b.reasoning
}

type grokBuildModelUsageEntry struct {
	model   string
	buckets grokBuildUsageBuckets
}

// grokBuildBillableBuckets normalizes one aggregate or per-model PromptUsage
// row. TotalTokens is used only to identify whether InputTokens includes cache
// reads; it is never emitted as usage because it may be a context high-water
// value in other Grok update metadata.
func grokBuildBillableBuckets(usage grokBuildTurnUsage) grokBuildUsageBuckets {
	cacheRead := max(0, usage.CachedReadTokens)
	reasoning := max(0, usage.ReasoningTokens)
	outputWithReasoning := max(0, usage.OutputTokens)
	if reasoning > outputWithReasoning {
		reasoning = outputWithReasoning
	}
	output := outputWithReasoning - reasoning

	fullPromptInput := max(0, usage.InputTokens-cacheRead)
	uncachedInput := max(0, usage.InputTokens)
	input := fullPromptInput
	if usage.TotalTokens > 0 {
		fullPromptTotal := fullPromptInput + cacheRead + output + reasoning
		uncachedTotal := uncachedInput + cacheRead + output + reasoning
		if grokBuildAbsDiff(uncachedTotal, usage.TotalTokens) < grokBuildAbsDiff(fullPromptTotal, usage.TotalTokens) {
			input = uncachedInput
		}
	}

	return grokBuildUsageBuckets{
		input:     input,
		cacheRead: cacheRead,
		output:    output,
		reasoning: reasoning,
	}
}

func grokBuildAbsDiff(a, b int64) int64 {
	if a >= b {
		return a - b
	}
	return b - a
}

func grokBuildModelUsageLedger(modelUsage map[string]grokBuildTurnUsage) ([]grokBuildModelUsageEntry, grokBuildUsageBuckets) {
	models := make([]string, 0, len(modelUsage))
	for model := range modelUsage {
		models = append(models, model)
	}
	sort.Strings(models)

	entries := make([]grokBuildModelUsageEntry, 0, len(models))
	var total grokBuildUsageBuckets
	for _, model := range models {
		buckets := grokBuildBillableBuckets(modelUsage[model])
		if buckets.empty() {
			continue
		}
		entries = append(entries, grokBuildModelUsageEntry{model: model, buckets: buckets})
		total.add(buckets)
	}
	return entries, total
}

// grokBuildPreferModelUsage chooses one ledger for the turn. The outer
// totalTokens is the strongest completeness signal: prefer whichever normalized
// ledger is closer to it, then prefer the aggregate on a tie to avoid replacing
// a complete canonical projection with a potentially duplicated model map.
func grokBuildPreferModelUsage(aggregate, perModel grokBuildUsageBuckets, reportedTotal int64) bool {
	aggregateTotal := aggregate.total()
	modelTotal := perModel.total()
	if modelTotal == 0 {
		return false
	}
	if aggregateTotal == 0 {
		return true
	}
	if reportedTotal <= 0 {
		return modelTotal > aggregateTotal
	}

	aggregateDistance := grokBuildAbsDiff(aggregateTotal, reportedTotal)
	modelDistance := grokBuildAbsDiff(modelTotal, reportedTotal)
	if modelDistance != aggregateDistance {
		return modelDistance < aggregateDistance
	}
	if modelTotal <= reportedTotal && aggregateTotal > reportedTotal {
		return true
	}
	return false
}

// grokBuildUpdateLine is the envelope of one updates.jsonl record:
// {"timestamp":<unix-s>,"method":"_x.ai/session/update","params":{"sessionId":...,
// "update":{...},"_meta":{"eventId":...,"agentTimestampMs":...}}}.
type grokBuildUpdateLine struct {
	Timestamp int64 `json:"timestamp"`
	Params    struct {
		Update struct {
			SessionUpdate string              `json:"sessionUpdate"`
			PromptID      string              `json:"prompt_id"`
			Usage         *grokBuildTurnUsage `json:"usage"`
		} `json:"update"`
		Meta struct {
			EventID          string `json:"eventId"`
			AgentTimestampMs int64  `json:"agentTimestampMs"`
		} `json:"_meta"`
	} `json:"params"`
}

// grokBuildSignals is the relevant subset of a session's signals.json
// (upstream SessionSignals, camelCase on the wire). The agent line counters
// are GROSS, monotonically increasing values — reverted lines are tracked in
// separate agentLinesAddedReverted/agentLinesRemovedReverted counters and are
// NOT subtracted here.
type grokBuildSignals struct {
	AgentLinesAdded   int64 `json:"agentLinesAdded"`
	AgentLinesRemoved int64 `json:"agentLinesRemoved"`
	AgentFilesTouched int64 `json:"agentFilesTouched"`
}

// grokBuildEventLine is one events.jsonl record in the workspace turn-event
// format: a flat EventEntry with an RFC3339-millis `ts` and a snake_case
// `type` tag (turn_started, turn_ended, first_token, tool_started, ...).
type grokBuildEventLine struct {
	Ts                  string `json:"ts"`
	Type                string `json:"type"`
	SessionID           string `json:"session_id"`
	TurnNumber          int64  `json:"turn_number"`
	SessionRelationship string `json:"session_relationship"`
}

func parseGrokBuildSession(sessionDir, configDir, encodedCWD, sessionID string) (*ParseResult, error) {
	return parseGrokBuildSessionWithSink(sessionDir, configDir, encodedCWD, sessionID, nil)
}

func parseGrokBuildSessionToSink(sessionDir, configDir, encodedCWD, sessionID string, sink fullReportFileSink) error {
	_, err := parseGrokBuildSessionWithSink(sessionDir, configDir, encodedCWD, sessionID, sink)
	return err
}

// parseGrokBuildSessionWithSink parses a single Grok Build session directory:
//   - updates.jsonl `turn_completed` records → one aggregate TokenEntry or
//     per-model TokenEntries per turn
//     (input = inputTokens - cachedReadTokens, cacheRead, output minus
//     reasoning, reasoning), deduped by the stable upstream prompt_id;
//   - signals.json → one session-level EditLineEntry (gross agent LOC);
//   - session events with a three-level fallback: (a) events.jsonl workspace
//     turn events (turn_started/turn_ended/first_token/tool_started) for
//     accurate active time, (b) chat_history.jsonl messages timestamped via
//     the sibling events.jsonl chat-message records, (c) synthetic
//     summary.json boundary events.
func parseGrokBuildSessionWithSink(sessionDir, configDir, encodedCWD, sessionID string, sink fullReportFileSink) (*ParseResult, error) {
	var entries []TokenEntry
	var events []SessionEvent
	var editLines []EditLineEntry
	var sinkErr error
	emittedEvents := 0
	emitEntry := func(entry TokenEntry) {
		if sinkErr != nil {
			return
		}
		if sink != nil {
			sinkErr = sink.AddEntry(entry)
			return
		}
		entries = append(entries, entry)
	}
	emitEvent := func(event SessionEvent) {
		if sinkErr != nil {
			return
		}
		emittedEvents++
		if sink != nil {
			sinkErr = sink.AddEvent(event)
			return
		}
		events = append(events, event)
	}
	emitEditLine := func(edit EditLineEntry) {
		if sinkErr != nil {
			return
		}
		if sink != nil {
			sinkErr = sink.AddEditLine(edit)
			return
		}
		editLines = append(editLines, edit)
	}

	// Decode the urlencoded cwd to derive the project name.
	project := grokBuildProjectFromCWD(encodedCWD)

	// Read summary.json for session-level model and timestamps.
	var summary grokBuildSummary
	summaryPath := filepath.Join(sessionDir, "summary.json")
	if data, err := os.ReadFile(summaryPath); err == nil {
		_ = json.Unmarshal(data, &summary)
	}
	sessionModel := summary.CurrentModelID
	if sessionModel == "" {
		sessionModel = "unknown"
	}
	sessionStart := grokBuildParseTime(summary.CreatedAt)
	sessionEnd := grokBuildParseTime(summary.LastActiveAt)
	if sessionEnd.IsZero() {
		sessionEnd = grokBuildParseTime(summary.UpdatedAt)
	}
	sessionFallbackTimestamp := firstNonZeroTime(sessionEnd, sessionStart)

	// updates.jsonl: one TokenEntry per turn_completed record with usage.
	var lastTurnTS time.Time
	lineNo := 0
	_ = forEachJSONLLine(filepath.Join(sessionDir, "updates.jsonl"), func(line []byte) {
		if sinkErr != nil {
			return
		}
		lineNo++
		var rec grokBuildUpdateLine
		if json.Unmarshal(line, &rec) != nil {
			return
		}
		if rec.Params.Update.SessionUpdate != "turn_completed" {
			return
		}
		usage := rec.Params.Update.Usage
		if usage == nil {
			// Cancelled/errored turns may terminate without billing data.
			return
		}

		// Turn timestamp: _meta.agentTimestampMs (Unix ms) preferred, then the
		// top-level Unix-second envelope timestamp, then session-level fallbacks.
		ts := time.Time{}
		if ms := rec.Params.Meta.AgentTimestampMs; ms > 0 {
			ts = time.Unix(0, ms*int64(time.Millisecond)).UTC()
		} else if rec.Timestamp > 0 {
			ts = time.Unix(rec.Timestamp, 0).UTC()
		}
		if ts.IsZero() {
			ts = sessionFallbackTimestamp
		}
		if ts.After(lastTurnTS) {
			lastTurnTS = ts
		}

		// DedupKey: the upstream prompt_id is the stable per-turn correlation
		// id; _meta.eventId ({session_id}-{process counter}) is the fallback,
		// then the line number so the key is at least stable across re-scans.
		dedupID := rec.Params.Update.PromptID
		if dedupID == "" {
			dedupID = rec.Params.Meta.EventID
		}
		if dedupID == "" {
			dedupID = "line-" + strconv.Itoa(lineNo)
		}
		dedupKey := grokBuildSource + ":" + sessionID + ":turn:" + dedupID

		aggregateBuckets := grokBuildBillableBuckets(*usage)
		modelEntries, modelBuckets := grokBuildModelUsageLedger(usage.ModelUsage)
		if grokBuildPreferModelUsage(aggregateBuckets, modelBuckets, usage.TotalTokens) {
			for _, modelEntry := range modelEntries {
				emitEntry(TokenEntry{
					Source:                grokBuildSource,
					Model:                 modelEntry.model,
					Project:               project,
					Timestamp:             ts,
					InputTokens:           modelEntry.buckets.input,
					OutputTokens:          modelEntry.buckets.output,
					CachedInputTokens:     modelEntry.buckets.cacheRead,
					ReasoningOutputTokens: modelEntry.buckets.reasoning,
					DedupKey:              dedupKey + ":model:" + modelEntry.model,
				})
			}
			return
		}
		if aggregateBuckets.empty() {
			return
		}

		emitEntry(TokenEntry{
			Source:                grokBuildSource,
			Model:                 grokBuildDominantModel(usage.ModelUsage),
			Project:               project,
			Timestamp:             ts,
			InputTokens:           aggregateBuckets.input,
			OutputTokens:          aggregateBuckets.output,
			CachedInputTokens:     aggregateBuckets.cacheRead,
			ReasoningOutputTokens: aggregateBuckets.reasoning,
			DedupKey:              dedupKey,
		})
	})
	if sinkErr != nil {
		return nil, sinkErr
	}

	// Model fallback chain: modelUsage → last chat_history assistant model_id →
	// summary.json current_model_id → "unknown".
	chatModel := grokBuildLastChatModel(filepath.Join(sessionDir, "chat_history.jsonl"))
	fallbackModel := chatModel
	if fallbackModel == "" {
		fallbackModel = sessionModel
	}
	for i := range entries {
		if entries[i].Model == "" {
			entries[i].Model = fallbackModel
		}
	}
	if sink != nil {
		// Streamed entries already went to the sink; patch empty models in
		// the store after the file completes.
		if err := sink.BackfillUnknownModel(fallbackModel); err != nil {
			return nil, err
		}
	}

	// signals.json → one session-level EditLineEntry. The counters are gross
	// (monotonic, reverts tracked separately upstream), so they map directly
	// onto decade's applied-edit buckets. ToolUseID dedups across re-scans and
	// overlapping full/incremental syncs.
	var signals grokBuildSignals
	if data, err := os.ReadFile(filepath.Join(sessionDir, "signals.json")); err == nil {
		_ = json.Unmarshal(data, &signals)
	}
	if signals.AgentLinesAdded > 0 || signals.AgentLinesRemoved > 0 {
		ts := lastTurnTS
		if ts.IsZero() {
			ts = sessionFallbackTimestamp
		}
		if ts.IsZero() {
			ts = time.Now().UTC()
		}
		emitEditLine(EditLineEntry{
			Source:    grokBuildSource,
			Model:     fallbackModel,
			Project:   project,
			Timestamp: ts,
			Added:     signals.AgentLinesAdded,
			Deleted:   signals.AgentLinesRemoved,
			ToolUseID: grokBuildSource + ":" + sessionID + ":signals",
		})
	}
	if sinkErr != nil {
		return nil, sinkErr
	}

	// Session events, level (a): events.jsonl workspace turn events.
	// ExtractSessions computes active time from the first assistant event
	// after each user boundary to the last one, so the turn needs activity
	// events INSIDE it — turn_started maps to the user role (a real prompt)
	// and first_token / tool_started / turn_ended map to assistant activity.
	// Subagent turns are excluded from user-prompt counting.
	sawTurnEvent := false
	eventsPath := filepath.Join(sessionDir, "events.jsonl")
	_ = forEachJSONLLine(eventsPath, func(line []byte) {
		if sinkErr != nil {
			return
		}
		var ev grokBuildEventLine
		if json.Unmarshal(line, &ev) != nil || ev.Ts == "" || ev.Type == "" {
			return
		}
		ts := grokBuildParseTime(ev.Ts)
		if ts.IsZero() {
			return
		}
		switch ev.Type {
		case "turn_started":
			// turn_started carries session_id + session_relationship: drop
			// anything that is not a primary turn of THIS session (upstream
			// writes one events.jsonl per session, so this is defensive).
			if ev.SessionID != "" && ev.SessionID != sessionID {
				return
			}
			if ev.SessionRelationship == "subagent" {
				return
			}
			sawTurnEvent = true
			emitEvent(SessionEvent{
				SessionID: sessionID,
				Source:    grokBuildSource,
				Project:   project,
				Timestamp: ts,
				Role:      "user",
				EventID:   sessionID + ":turn:" + strconv.FormatInt(ev.TurnNumber, 10) + ":start",
			})
		case "first_token", "tool_started", "turn_ended":
			// In-turn agent activity. These event types carry no
			// session/relationship fields upstream; the per-session
			// events.jsonl writer guarantees they belong here.
			sawTurnEvent = true
			emitEvent(SessionEvent{
				SessionID:          sessionID,
				Source:             grokBuildSource,
				Project:            project,
				Timestamp:          ts,
				Role:               "assistant",
				EventID:            sessionID + ":" + ev.Type + ":" + ev.Ts,
				HandoffEligible:    true,
				AutonomousActivity: true,
			})
		}
	})
	if sinkErr != nil {
		return nil, sinkErr
	}

	if !sawTurnEvent {
		// Level (b): no workspace turn events — fall back to chat_history
		// messages, timestamped via the sibling events.jsonl chat-message
		// records (created_at + message.message.role) when chat_history
		// itself omits timestamps.
		eventTimestamps := grokBuildTimestampsFromEvents(eventsPath, sessionID)
		eventTimestampCursor := newGrokBuildEventTimestampCursor(eventTimestamps)
		beforeEvents := emittedEvents
		emitGrokBuildChatHistoryEvents(emitEvent, filepath.Join(sessionDir, "chat_history.jsonl"),
			sessionID, project, eventTimestampCursor, sessionFallbackTimestamp)
		if sinkErr != nil {
			return nil, sinkErr
		}

		if emittedEvents == beforeEvents {
			// Level (c): no real events at all — synthesize session boundaries
			// from summary.json so DurationSeconds still works. An
			// unconditional synthetic assistant end at last_active_at would
			// extend the final turn's clock across trailing idle time and
			// inflate ActiveSeconds toward DurationSeconds, so these only
			// exist when nothing real was emitted.
			if !sessionStart.IsZero() {
				emitEvent(SessionEvent{
					SessionID: sessionID,
					Source:    grokBuildSource,
					Project:   project,
					Timestamp: sessionStart,
					Role:      "user",
					Synthetic: true,
					EventID:   sessionID + ":summary:start",
				})
			}
			if !sessionEnd.IsZero() && sessionEnd.After(sessionStart) {
				emitEvent(SessionEvent{
					SessionID: sessionID,
					Source:    grokBuildSource,
					Project:   project,
					Timestamp: sessionEnd,
					Role:      "assistant",
					Synthetic: true,
					EventID:   sessionID + ":summary:end",
				})
			}
		}
	}
	if sinkErr != nil {
		return nil, sinkErr
	}
	if sink != nil {
		return &ParseResult{fullReportStored: true, fullReportSource: grokBuildSource}, nil
	}

	return &ParseResult{Entries: entries, Events: events, EditLines: editLines}, nil
}

// emitGrokBuildChatHistoryEvents walks chat_history.jsonl and emits
// user/assistant/tool_result session events, resolving missing per-message
// timestamps from the events.jsonl chat-message cursor (in order) and then
// the session-level fallback timestamp.
func emitGrokBuildChatHistoryEvents(emitEvent func(SessionEvent), chatPath, sessionID, project string, cursor *grokBuildEventTimestampCursor, sessionFallbackTimestamp time.Time) {
	var turnTimestamp time.Time
	_ = forEachJSONLLine(chatPath, func(line []byte) {
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return
		}

		msgType, _ := obj["type"].(string)
		ts := grokBuildTimestampFromEvent(obj)

		switch msgType {
		case "user":
			if ts.IsZero() {
				ts = cursor.consume("user", "")
			}
			if ts.IsZero() {
				ts = firstNonZeroTime(turnTimestamp, sessionFallbackTimestamp)
			}
			if !ts.IsZero() {
				turnTimestamp = ts
			}
			emitEvent(SessionEvent{
				SessionID: sessionID,
				Source:    grokBuildSource,
				Project:   project,
				Timestamp: turnTimestamp,
				Role:      "user",
			})

		case "assistant":
			if ts.IsZero() {
				ts = cursor.consume("assistant", "")
			}
			if ts.IsZero() {
				ts = firstNonZeroTime(turnTimestamp, sessionFallbackTimestamp)
			}
			if !ts.IsZero() {
				turnTimestamp = ts
			}
			emitEvent(SessionEvent{
				SessionID:          sessionID,
				Source:             grokBuildSource,
				Project:            project,
				Timestamp:          turnTimestamp,
				Role:               "assistant",
				HandoffEligible:    true,
				AutonomousActivity: true,
			})

		case "tool_result":
			if ts.IsZero() {
				ts = cursor.consume("assistant", "execution")
			}
			if ts.IsZero() {
				ts = firstNonZeroTime(turnTimestamp, sessionFallbackTimestamp)
			}
			if !ts.IsZero() {
				turnTimestamp = ts
			}
			emitEvent(SessionEvent{
				SessionID:          sessionID,
				Source:             grokBuildSource,
				Project:            project,
				Timestamp:          turnTimestamp,
				Role:               "assistant",
				Kind:               "execution",
				Synthetic:          true,
				HandoffEligible:    true,
				AutonomousActivity: true,
			})
		}
	})
}

// grokBuildDominantModel returns the modelUsage key with the most normalized
// billable tokens, or "" when the map is empty. Normalize each row before
// comparing it because Grok can mix full-prompt and already-uncached input
// shapes in one modelUsage map.
func grokBuildDominantModel(modelUsage map[string]grokBuildTurnUsage) string {
	best := ""
	var bestTotal int64 = -1
	for model, u := range modelUsage {
		buckets := grokBuildBillableBuckets(u)
		total := buckets.input + buckets.cacheRead + buckets.output + buckets.reasoning
		if total > bestTotal || (total == bestTotal && (best == "" || model < best)) {
			bestTotal = total
			best = model
		}
	}
	return best
}

// grokBuildLastChatModel scans chat_history.jsonl and returns the model_id of
// the last assistant record, or "" when none is found. chat_history records
// carry no reliable timestamps, so this is only a model fallback.
func grokBuildLastChatModel(chatPath string) string {
	model := ""
	_ = forEachJSONLLine(chatPath, func(line []byte) {
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return
		}
		if t, _ := obj["type"].(string); t != "assistant" {
			return
		}
		if m, _ := obj["model_id"].(string); m != "" {
			model = m
		}
	})
	return model
}

type grokBuildEventTimestamp struct {
	Role      string
	Kind      string
	Timestamp time.Time
}

type grokBuildEventTimestampCursor struct {
	timestamps []grokBuildEventTimestamp
	used       []bool
}

func newGrokBuildEventTimestampCursor(timestamps []grokBuildEventTimestamp) *grokBuildEventTimestampCursor {
	return &grokBuildEventTimestampCursor{
		timestamps: timestamps,
		used:       make([]bool, len(timestamps)),
	}
}

// grokBuildTimestampsFromEvents reads the sibling events.jsonl timestamps for
// a session. The known local shape uses top-level created_at plus
// message.message.role; the parser also accepts the same explicit timestamp
// field names used by chat_history.jsonl. Malformed records are ignored.
func grokBuildTimestampsFromEvents(path, sessionID string) []grokBuildEventTimestamp {
	if !fileExists(path) {
		return nil
	}
	var timestamps []grokBuildEventTimestamp
	_ = forEachJSONLLine(path, func(line []byte) {
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return
		}
		if eventSessionID := strings.TrimSpace(jsonString(obj, "session_id")); eventSessionID != "" && eventSessionID != sessionID {
			return
		}
		ts := grokBuildTimestampFromEvent(obj)
		if ts.IsZero() {
			return
		}
		role, kind := grokBuildRoleKindFromEvent(obj)
		if role == "" {
			return
		}
		timestamps = append(timestamps, grokBuildEventTimestamp{
			Role:      role,
			Kind:      kind,
			Timestamp: ts,
		})
	})
	return timestamps
}

func grokBuildRoleKindFromEvent(obj map[string]interface{}) (string, string) {
	msgType, _ := obj["type"].(string)
	switch msgType {
	case "user":
		return "user", ""
	case "assistant":
		return "assistant", ""
	case "tool_result":
		return "assistant", "execution"
	}
	if role := normalizeGrokBuildRole(jsonString(obj, "role")); role != "" {
		return role, ""
	}
	if outer, _ := obj["message"].(map[string]interface{}); outer != nil {
		if role := normalizeGrokBuildRole(jsonString(outer, "role")); role != "" {
			return role, ""
		}
		if inner, _ := outer["message"].(map[string]interface{}); inner != nil {
			if role := normalizeGrokBuildRole(jsonString(inner, "role")); role != "" {
				return role, ""
			}
		}
	}
	if _, ok := obj["tool_call_output"].(map[string]interface{}); ok {
		return "assistant", "execution"
	}
	if _, ok := obj["tool_result"].(map[string]interface{}); ok {
		return "assistant", "execution"
	}
	return "", ""
}

func normalizeGrokBuildRole(role string) string {
	switch strings.TrimSpace(role) {
	case "user":
		return "user"
	case "assistant":
		return "assistant"
	default:
		return ""
	}
}

func (c *grokBuildEventTimestampCursor) consume(role, kind string) time.Time {
	if c == nil {
		return time.Time{}
	}
	for idx, candidate := range c.timestamps {
		if c.used[idx] {
			continue
		}
		if candidate.Role != role {
			continue
		}
		if kind != "" && candidate.Kind != kind {
			continue
		}
		if kind == "" && candidate.Kind != "" {
			continue
		}
		c.used[idx] = true
		return candidate.Timestamp
	}
	return time.Time{}
}

// grokBuildTimestampFromEvent extracts a timestamp from a chat_history.jsonl
// or chat-message-style events.jsonl record. Returns the zero time when no
// usable timestamp is found (callers fall back to the events cursor or
// summary.json).
func grokBuildTimestampFromEvent(obj map[string]interface{}) time.Time {
	// Try a few common timestamp field names (defensive; not always present).
	for _, key := range []string{"timestamp", "ts", "created_at"} {
		switch v := obj[key].(type) {
		case string:
			if t := grokBuildParseTime(v); !t.IsZero() {
				return t
			}
		case float64:
			// Unix seconds are ~1.78e9 and Unix millis ~1.78e12 in 2026;
			// only values above 1e12 can be millis. A 1e9 threshold would
			// misread every post-2001 seconds value as millis → 1970.
			if v > 1e12 {
				return time.Unix(0, int64(v)*int64(time.Millisecond)).UTC()
			}
			if v > 0 {
				return time.Unix(int64(v), 0).UTC()
			}
		}
	}
	return time.Time{}
}

// firstNonZeroTime returns the first non-zero time value, or the zero time.
func firstNonZeroTime(values ...time.Time) time.Time {
	for _, v := range values {
		if !v.IsZero() {
			return v
		}
	}
	return time.Time{}
}

// grokBuildParseTime parses an ISO/RFC3339 timestamp string. Returns the zero
// time when the string cannot be parsed.
func grokBuildParseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC()
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC()
	}
	return time.Time{}
}

// grokBuildProjectFromCWD derives the project name from the urlencoded cwd
// directory name (e.g. "%2Froot%2Fworkspace%2Fmyproject" → "myproject").
// It URL-decodes the path and returns the basename. Falls back to "unknown"
// on decode failure or empty path.
func grokBuildProjectFromCWD(encoded string) string {
	decoded, err := url.PathUnescape(encoded)
	if err != nil {
		// Try query-unescape as fallback (some encodings use '+' for space).
		decoded, err = url.QueryUnescape(encoded)
		if err != nil {
			return "unknown"
		}
	}
	// The directory name records a path from the machine that produced the
	// session, which may not use the same separators as the machine parsing it.
	// Normalize both path families, then apply URL/POSIX path semantics so the
	// result is independent of the current host OS.
	decoded = strings.ReplaceAll(decoded, `\`, "/")
	cleaned := path.Clean(decoded)
	if cleaned == "." || cleaned == "/" || isGrokBuildDriveRoot(cleaned) {
		return "unknown"
	}
	base := path.Base(cleaned)
	if base == "." || base == "/" || base == "" {
		return "unknown"
	}
	return base
}

func isGrokBuildDriveRoot(cleaned string) bool {
	if len(cleaned) != 2 || cleaned[1] != ':' {
		return false
	}
	letter := cleaned[0]
	return (letter >= 'A' && letter <= 'Z') || (letter >= 'a' && letter <= 'z')
}
