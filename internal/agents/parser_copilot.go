package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultCopilotMaxFileKeys int64 = 100_000

func ParseCopilotWithOptions(opts scanOptions) (*ParseResult, error) {
	home, _ := os.UserHomeDir()

	// 1. OpenTelemetry file exporter logs (opt-in)
	customPath := os.Getenv("COPILOT_OTEL_FILE_EXPORTER_PATH")
	var otelFiles []string
	if customPath != "" && fileExists(customPath) {
		otelFiles = append(otelFiles, customPath)
	}
	for _, root := range copilotHomes(home) {
		otelDir := filepath.Join(root, "otel")
		if fileExists(otelDir) {
			otelFiles = append(otelFiles, findJsonlFiles(otelDir)...)
		}
	}
	otelFiles = dedupeStrings(otelFiles)

	// 2. Native GitHub Copilot CLI session logs ($COPILOT_HOME/session-state/)
	sessionStateFiles := copilotSessionStateFiles(home)

	// 3. Opt-in VS Code GitHub Copilot Chat agent debug logs
	vscodeDebugFiles := copilotVSCodeDebugLogFiles(home)

	if len(otelFiles) == 0 && len(sessionStateFiles) == 0 && len(vscodeDebugFiles) == 0 {
		return &ParseResult{}, nil
	}

	scanFiles := make([]scanFile, 0, len(otelFiles)+len(sessionStateFiles)+len(vscodeDebugFiles))
	for _, fp := range sessionStateFiles {
		path := fp
		scanFiles = append(scanFiles, scanFile{
			Path: path,
			Parse: func() (*ParseResult, error) {
				return parseCopilotCLISessionFile(path)
			},
			ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				return nil, parseCopilotCLISessionFileToSinkContext(ctx, path, sink)
			},
		})
	}
	for _, fp := range otelFiles {
		path := fp
		scanFiles = append(scanFiles, scanFile{
			Path: path,
			Parse: func() (*ParseResult, error) {
				return parseCopilotFile(path)
			},
			ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				return nil, parseCopilotFileToSinkContext(ctx, path, sink)
			},
		})
	}
	for _, fp := range vscodeDebugFiles {
		path := fp
		scanFiles = append(scanFiles, scanFile{
			Path: path,
			Parse: func() (*ParseResult, error) {
				return parseCopilotVSCodeDebugLogFile(path)
			},
			ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				return nil, parseCopilotVSCodeDebugLogFileToSinkContext(ctx, path, sink)
			},
		})
	}

	result, err := parseSourceFilesWithCache("copilot", scanFiles, opts)
	if result != nil {
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
	}
	return result, err
}

func parseCopilotFile(path string) (*ParseResult, error) {
	var records []map[string]interface{}
	fallbackTS := copilotFallbackTimestamp(path)

	err := forEachJSONLLine(path, func(line []byte) {
		var record map[string]interface{}
		if json.Unmarshal(line, &record) != nil {
			return
		}
		records = append(records, record)
	})

	traceContexts := collectCopilotTraceContexts(records)
	candidates := make([]copilotUsageCandidate, 0, len(records))
	for i, record := range records {
		if candidate, ok := copilotCandidateFromRecord(record, i, fallbackTS, traceContexts); ok {
			candidates = append(candidates, candidate)
		}
	}

	chatTraces := copilotCandidateTraces(candidates, copilotSourceChatSpan)
	inferenceTraces := copilotCandidateTraces(candidates, copilotSourceInferenceLog)
	agentTurnTraces := copilotCandidateTraces(candidates, copilotSourceAgentTurnLog)
	chatResponses := copilotCandidateResponses(candidates, copilotSourceChatSpan)
	inferenceResponses := copilotCandidateResponses(candidates, copilotSourceInferenceLog)
	agentTurnResponses := copilotCandidateResponses(candidates, copilotSourceAgentTurnLog)

	var entries []TokenEntry
	var events []SessionEvent
	for _, candidate := range candidates {
		if !shouldEmitCopilotCandidate(candidate, chatTraces, inferenceTraces, agentTurnTraces, chatResponses, inferenceResponses, agentTurnResponses) {
			continue
		}
		entry, event := candidate.toDecade()
		entries = append(entries, entry)
		events = append(events, event)
	}

	return &ParseResult{Entries: entries, Events: events}, err
}

func parseCopilotFileToSinkContext(ctx context.Context, path string, sink fullReportFileSink) error {
	fallbackTS := copilotFallbackTimestamp(path)
	traceContexts := make(map[string]copilotTraceContext)
	bounds := newCopilotFullReportBounds(path)

	// Single read: collect trace contexts AND candidate keys in one pass.
	// Previously this was two separate reads (Pass 1: trace contexts, Pass 2:
	// candidate keys). Merging them is safe because a record's trace context
	// is merged before its candidate keys are computed, and trace contexts are
	// typically defined before they're referenced by usage records.
	chatTraces := make(map[string]bool)
	inferenceTraces := make(map[string]bool)
	agentTurnTraces := make(map[string]bool)
	chatResponses := make(map[string]bool)
	inferenceResponses := make(map[string]bool)
	agentTurnResponses := make(map[string]bool)
	if err := forEachCopilotRecordContext(ctx, path, func(record map[string]interface{}, index int) error {
		if err := bounds.allowTraceContext(traceContexts, record); err != nil {
			return err
		}
		mergeCopilotTraceContext(traceContexts, record)
		candidate, ok := copilotCandidateFromRecord(record, index, fallbackTS, traceContexts)
		if !ok {
			return nil
		}
		switch candidate.source {
		case copilotSourceChatSpan:
			return addCopilotCandidateKeysBounded(bounds, candidate, chatTraces, chatResponses)
		case copilotSourceInferenceLog:
			return addCopilotCandidateKeysBounded(bounds, candidate, inferenceTraces, inferenceResponses)
		case copilotSourceAgentTurnLog:
			return addCopilotCandidateKeysBounded(bounds, candidate, agentTurnTraces, agentTurnResponses)
		}
		return nil
	}); err != nil {
		return err
	}

	// Second read: emit entries using the collected trace contexts and keys.
	return forEachCopilotRecordContext(ctx, path, func(record map[string]interface{}, index int) error {
		candidate, ok := copilotCandidateFromRecord(record, index, fallbackTS, traceContexts)
		if !ok || !shouldEmitCopilotCandidate(
			candidate,
			chatTraces,
			inferenceTraces,
			agentTurnTraces,
			chatResponses,
			inferenceResponses,
			agentTurnResponses,
		) {
			return nil
		}
		entry, event := candidate.toDecade()
		if err := sink.AddEntry(entry); err != nil {
			return err
		}
		return sink.AddEvent(event)
	})
}

func forEachCopilotRecordContext(ctx context.Context, path string, visit func(map[string]interface{}, int) error) error {
	index := 0
	var visitErr error
	err := forEachJSONLLineContext(ctx, path, func(line []byte) {
		if visitErr != nil {
			return
		}
		var record map[string]interface{}
		if json.Unmarshal(line, &record) != nil {
			index++
			return
		}
		visitErr = visit(record, index)
		index++
	})
	if err != nil {
		return err
	}
	return visitErr
}

func mergeCopilotTraceContext(contexts map[string]copilotTraceContext, record map[string]interface{}) {
	traceID := copilotTraceID(record)
	if traceID == "" {
		return
	}
	attrs := copilotAttrs(record)
	if attrs == nil {
		return
	}
	ctx := contexts[traceID]
	if ctx.model == "" {
		ctx.model = copilotFirstAttr(attrs, copilotModelAttrs)
	}
	if sessionID, priority := copilotBestSessionAttr(attrs); sessionID != "" && priority > ctx.sessionIDPriority {
		ctx.sessionID = sessionID
		ctx.sessionIDPriority = priority
	}
	contexts[traceID] = ctx
}

func addCopilotCandidateKeysBounded(bounds *copilotFullReportBounds, candidate copilotUsageCandidate, traces, responses map[string]bool) error {
	if candidate.traceID != "" {
		if err := bounds.addSetKey(traces, candidate.traceID, "candidate trace"); err != nil {
			return err
		}
	}
	if candidate.responseID != "" {
		if err := bounds.addSetKey(responses, candidate.responseID, "candidate response"); err != nil {
			return err
		}
	}
	return nil
}

type copilotFullReportBounds struct {
	path string
	max  int64
	used int64
}

func newCopilotFullReportBounds(path string) *copilotFullReportBounds {
	return &copilotFullReportBounds{
		path: path,
		max:  copilotMaxFileKeys(),
	}
}

func (b *copilotFullReportBounds) allowTraceContext(contexts map[string]copilotTraceContext, record map[string]interface{}) error {
	traceID := copilotTraceID(record)
	if traceID == "" || contexts == nil {
		return nil
	}
	if copilotAttrs(record) == nil {
		return nil
	}
	if _, exists := contexts[traceID]; exists {
		return nil
	}
	return b.addKey("trace context")
}

func (b *copilotFullReportBounds) addSetKey(values map[string]bool, key, label string) error {
	if key == "" || values[key] {
		return nil
	}
	values[key] = true
	return b.addKey(label)
}

func (b *copilotFullReportBounds) addKey(label string) error {
	if b.max <= 0 {
		return nil
	}
	b.used++
	if b.used <= b.max {
		return nil
	}
	return fmt.Errorf("%w: copilot full-report file %s exceeded %s metadata key cap (%d); split the OTel file or rerun with DECADE_COLLECTOR_COPILOT_MAX_FILE_KEYS=<count>",
		errFullReportCapacity, b.path, label, b.max)
}

func copilotMaxFileKeys() int64 {
	raw := strings.TrimSpace(os.Getenv("DECADE_COLLECTOR_COPILOT_MAX_FILE_KEYS"))
	if raw == "" {
		return defaultCopilotMaxFileKeys
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		logf("invalid count limit env=DECADE_COLLECTOR_COPILOT_MAX_FILE_KEYS value=%q default=%d", raw, defaultCopilotMaxFileKeys)
		return defaultCopilotMaxFileKeys
	}
	return value
}

type copilotUsageSource int

const (
	copilotSourceChatSpan copilotUsageSource = iota
	copilotSourceInferenceLog
	copilotSourceAgentTurnLog
	copilotSourceAgentSummarySpan
)

type copilotSessionIDPriority int

const (
	copilotSessionMissing copilotSessionIDPriority = iota
	copilotSessionResponse
	copilotSessionInteraction
	copilotSessionSession
)

type copilotTraceContext struct {
	model             string
	sessionID         string
	sessionIDPriority copilotSessionIDPriority
}

type copilotUsageCandidate struct {
	source      copilotUsageSource
	traceID     string
	responseID  string
	model       string
	sessionID   string
	timestamp   time.Time
	input       int64
	output      int64
	cacheRead   int64
	cacheCreate int64
	reasoning   int64
	dedupKey    string
}

func (c copilotUsageCandidate) toDecade() (TokenEntry, SessionEvent) {
	entry := TokenEntry{
		Source:                   "copilot",
		Model:                    c.model,
		Project:                  "unknown",
		Timestamp:                c.timestamp,
		InputTokens:              c.input,
		OutputTokens:             c.output,
		CachedInputTokens:        c.cacheRead,
		CacheCreationInputTokens: c.cacheCreate,
		ReasoningOutputTokens:    c.reasoning,
		DedupKey:                 c.dedupKey,
	}
	event := SessionEvent{
		SessionID: c.sessionID,
		Source:    "copilot",
		Project:   "unknown",
		Timestamp: c.timestamp,
		Role:      "assistant",
	}
	return entry, event
}

func collectCopilotTraceContexts(records []map[string]interface{}) map[string]copilotTraceContext {
	contexts := make(map[string]copilotTraceContext)
	for _, record := range records {
		mergeCopilotTraceContext(contexts, record)
	}
	return contexts
}

func copilotCandidateFromRecord(record map[string]interface{}, index int, fallbackTS time.Time, traceContexts map[string]copilotTraceContext) (copilotUsageCandidate, bool) {
	attrs := copilotAttrs(record)
	if attrs == nil {
		return copilotUsageCandidate{}, false
	}

	traceID := copilotTraceID(record)
	traceContext := traceContexts[traceID]

	source, ok := copilotUsageSourceForRecord(record, attrs)
	if !ok {
		return copilotUsageCandidate{}, false
	}

	input := copilotAttrInt64First(attrs, "gen_ai.usage.input_tokens")
	outputRaw := copilotAttrInt64First(attrs, "gen_ai.usage.output_tokens")
	cacheRead := copilotAttrInt64First(attrs, "gen_ai.usage.cache_read.input_tokens")
	cacheCreate := copilotAttrInt64First(attrs, "gen_ai.usage.cache_creation.input_tokens", "gen_ai.usage.cache_write.input_tokens")
	reasoning := copilotAttrInt64First(attrs, "gen_ai.usage.reasoning.output_tokens", "gen_ai.usage.reasoning_tokens")

	// OTel GenAI Semantic Conventions report input_tokens inclusive of cache
	// reads/writes and output_tokens inclusive of reasoning tokens. Separate
	// them so TotalTokens never double-counts cached or reasoning tokens.
	cacheRead = minNonNegative(input, cacheRead)
	cacheCreate = minNonNegative(max(0, input-cacheRead), cacheCreate)
	normalizedInput := max(0, input-cacheRead-cacheCreate)
	reasoning = minNonNegative(outputRaw, reasoning)
	output := max(0, outputRaw-reasoning)
	if normalizedInput+output+cacheRead+cacheCreate+reasoning == 0 {
		return copilotUsageCandidate{}, false
	}

	model := copilotFirstAttr(attrs, copilotModelAttrs)
	if model == "" {
		model = traceContext.model
	}
	if model == "" {
		model = copilotModelFromName(record)
	}
	if model == "" {
		model = "unknown"
	}

	sessionID, _ := copilotBestSessionAttr(attrs)
	if sessionID == "" {
		sessionID = traceContext.sessionID
	}
	if sessionID == "" {
		sessionID = traceID
	}
	if sessionID == "" {
		sessionID = "unknown-session"
	}

	ts := copilotTimestampFromRecord(record)
	if ts.IsZero() {
		ts = fallbackTS
	}

	responseID := strings.TrimSpace(copilotAttrString(attrs, "gen_ai.response.id"))

	return copilotUsageCandidate{
		source:      source,
		traceID:     traceID,
		responseID:  responseID,
		model:       model,
		sessionID:   sessionID,
		timestamp:   ts,
		input:       normalizedInput,
		output:      output,
		cacheRead:   cacheRead,
		cacheCreate: cacheCreate,
		reasoning:   reasoning,
		dedupKey:    copilotDedupKey(source, record, attrs, traceID, responseID, sessionID, ts, index),
	}, true
}

var copilotModelAttrs = []string{"gen_ai.response.model", "gen_ai.request.model"}

var copilotSessionAttrs = []struct {
	key      string
	priority copilotSessionIDPriority
}{
	{"gen_ai.conversation.id", copilotSessionSession},
	{"copilot_chat.session_id", copilotSessionSession},
	{"copilot_chat.chat_session_id", copilotSessionSession},
	{"session.id", copilotSessionSession},
	{"github.copilot.interaction_id", copilotSessionInteraction},
	{"gen_ai.response.id", copilotSessionResponse},
}

func copilotUsageSourceForRecord(record map[string]interface{}, attrs map[string]interface{}) (copilotUsageSource, bool) {
	switch {
	case isCopilotChatSpan(record, attrs):
		return copilotSourceChatSpan, true
	case isCopilotInferenceLog(record, attrs):
		return copilotSourceInferenceLog, true
	case isCopilotAgentTurnLog(record, attrs):
		return copilotSourceAgentTurnLog, true
	case isCopilotAgentSummarySpan(record, attrs):
		return copilotSourceAgentSummarySpan, true
	default:
		return 0, false
	}
}

func isCopilotChatSpan(record map[string]interface{}, attrs map[string]interface{}) bool {
	if !isCopilotSpanRecord(record) {
		return false
	}
	return copilotAttrString(attrs, "gen_ai.operation.name") == "chat" ||
		strings.HasPrefix(copilotRecordName(record), "chat ")
}

func isCopilotAgentSummarySpan(record map[string]interface{}, attrs map[string]interface{}) bool {
	if !isCopilotSpanRecord(record) {
		return false
	}
	return copilotAttrString(attrs, "gen_ai.operation.name") == "invoke_agent" ||
		strings.HasPrefix(copilotRecordName(record), "invoke_agent ")
}

func isCopilotInferenceLog(record map[string]interface{}, attrs map[string]interface{}) bool {
	if isCopilotSpanRecord(record) {
		return false
	}
	body := copilotRecordBody(record)
	return copilotAttrString(attrs, "event.name") == "gen_ai.client.inference.operation.details" ||
		strings.HasPrefix(body, "GenAI inference:")
}

func isCopilotAgentTurnLog(record map[string]interface{}, attrs map[string]interface{}) bool {
	if isCopilotSpanRecord(record) {
		return false
	}
	body := copilotRecordBody(record)
	return copilotAttrString(attrs, "event.name") == "copilot_chat.agent.turn" ||
		strings.HasPrefix(body, "copilot_chat.agent.turn")
}

func isCopilotSpanRecord(record map[string]interface{}) bool {
	if rawType, ok := record["type"].(string); ok {
		return rawType == "span"
	}
	_, hasName := record["name"].(string)
	if !hasName {
		return false
	}
	if copilotTraceID(record) != "" || copilotSpanID(record) != "" {
		return true
	}
	return record["startTime"] != nil || record["endTime"] != nil || record["duration"] != nil || record["kind"] != nil
}

func shouldEmitCopilotCandidate(candidate copilotUsageCandidate, chatTraces, inferenceTraces, agentTurnTraces, chatResponses, inferenceResponses, agentTurnResponses map[string]bool) bool {
	traceMatch := func(set map[string]bool) bool {
		return candidate.traceID != "" && set[candidate.traceID]
	}
	responseMatch := func(set map[string]bool) bool {
		return candidate.responseID != "" && set[candidate.responseID]
	}

	switch candidate.source {
	case copilotSourceChatSpan:
		return true
	case copilotSourceInferenceLog:
		return !traceMatch(chatTraces) && !responseMatch(chatResponses)
	case copilotSourceAgentTurnLog:
		return !traceMatch(chatTraces) &&
			!traceMatch(inferenceTraces) &&
			!responseMatch(chatResponses) &&
			!responseMatch(inferenceResponses)
	case copilotSourceAgentSummarySpan:
		return !traceMatch(chatTraces) &&
			!traceMatch(inferenceTraces) &&
			!traceMatch(agentTurnTraces) &&
			!responseMatch(chatResponses) &&
			!responseMatch(inferenceResponses) &&
			!responseMatch(agentTurnResponses)
	default:
		return false
	}
}

func copilotCandidateTraces(candidates []copilotUsageCandidate, source copilotUsageSource) map[string]bool {
	out := make(map[string]bool)
	for _, candidate := range candidates {
		if candidate.source == source && candidate.traceID != "" {
			out[candidate.traceID] = true
		}
	}
	return out
}

func copilotCandidateResponses(candidates []copilotUsageCandidate, source copilotUsageSource) map[string]bool {
	out := make(map[string]bool)
	for _, candidate := range candidates {
		if candidate.source == source && candidate.responseID != "" {
			out[candidate.responseID] = true
		}
	}
	return out
}

func copilotDedupKey(source copilotUsageSource, record map[string]interface{}, attrs map[string]interface{}, traceID, responseID, sessionID string, ts time.Time, index int) string {
	// Prefer provider response ID when present so records mirrored in both
	// Copilot CLI session-state (apiCallId) and OTel (gen_ai.response.id)
	// collapse to a single entry.
	if responseID != "" && (source == copilotSourceChatSpan || source == copilotSourceInferenceLog) {
		return "copilot:resp:" + responseID
	}
	spanID := copilotSpanID(record)
	tsPart := ts.UTC().Format(time.RFC3339Nano)

	// All keys carry a "copilot:" namespace so they cannot collide with
	// DedupKeys from other parsers that also use trace/span ids.
	// OTel trace+span ids are globally unique, so the fork-copied OTel
	// records that share them will collapse to one entry; agent-turn entries
	// without a span use (trace, turn-index), still fork-stable because
	// turn.index is set by the Copilot client, not by sessionID rebases.
	switch source {
	case copilotSourceChatSpan, copilotSourceAgentSummarySpan:
		if traceID != "" && spanID != "" {
			return "copilot:span:" + traceID + ":" + spanID
		}
		return fmt.Sprintf("copilot:span:%s:%s:%d", sessionID, tsPart, index)
	case copilotSourceInferenceLog:
		if traceID != "" && spanID != "" {
			return "copilot:log:" + traceID + ":" + spanID
		}
		return fmt.Sprintf("copilot:log:%s:%s:%d", sessionID, tsPart, index)
	case copilotSourceAgentTurnLog:
		turnPart := ""
		for _, key := range []string{"turn.index", "copilot_chat.turn.index"} {
			if v, ok := copilotValueInt64(attrs[key]); ok {
				turnPart = fmt.Sprintf("%d", v)
				break
			}
		}
		if turnPart == "" {
			turnPart = fmt.Sprintf("idx-%d", index)
		}
		if traceID != "" {
			return "copilot:agent-turn:" + traceID + ":" + turnPart
		}
		return fmt.Sprintf("copilot:agent-turn:%s:%s:%d", sessionID, turnPart, index)
	default:
		return fmt.Sprintf("copilot:%s:%d", tsPart, index)
	}
}

func copilotAttrs(record map[string]interface{}) map[string]interface{} {
	attrs, _ := record["attributes"].(map[string]interface{})
	return attrs
}

func copilotTraceID(record map[string]interface{}) string {
	if v, ok := record["traceId"].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	if context, ok := record["spanContext"].(map[string]interface{}); ok {
		if v, ok := context["traceId"].(string); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func copilotSpanID(record map[string]interface{}) string {
	if v, ok := record["spanId"].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	if context, ok := record["spanContext"].(map[string]interface{}); ok {
		if v, ok := context["spanId"].(string); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func copilotFirstAttr(attrs map[string]interface{}, keys []string) string {
	for _, key := range keys {
		value := strings.TrimSpace(copilotAttrString(attrs, key))
		if value != "" {
			return value
		}
	}
	return ""
}

func copilotBestSessionAttr(attrs map[string]interface{}) (string, copilotSessionIDPriority) {
	bestValue := ""
	bestPriority := copilotSessionMissing
	for _, candidate := range copilotSessionAttrs {
		value := strings.TrimSpace(copilotAttrString(attrs, candidate.key))
		if value == "" {
			continue
		}
		if candidate.priority > bestPriority {
			bestValue = value
			bestPriority = candidate.priority
		}
	}
	return bestValue, bestPriority
}

func copilotAttrString(attrs map[string]interface{}, key string) string {
	if attrs == nil {
		return ""
	}
	v, _ := attrs[key].(string)
	return v
}

func copilotAttrInt64First(attrs map[string]interface{}, keys ...string) int64 {
	for _, key := range keys {
		if v, ok := copilotValueInt64(attrs[key]); ok && v > 0 {
			return v
		}
	}
	return 0
}

func copilotValueInt64(v interface{}) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case string:
		i, err := json.Number(strings.TrimSpace(n)).Int64()
		if err == nil {
			return i, true
		}
	}
	return 0, false
}

func copilotRecordName(record map[string]interface{}) string {
	name, _ := record["name"].(string)
	return name
}

func copilotRecordBody(record map[string]interface{}) string {
	for _, key := range []string{"body", "_body"} {
		if body, ok := record[key].(string); ok {
			return body
		}
	}
	return ""
}

func copilotModelFromName(record map[string]interface{}) string {
	name := copilotRecordName(record)
	if strings.HasPrefix(name, "chat ") {
		return strings.TrimSpace(strings.TrimPrefix(name, "chat "))
	}
	return ""
}

func copilotTimestampFromRecord(record map[string]interface{}) time.Time {
	for _, key := range []string{"endTime", "startTime", "hrTime", "_hrTime", "time"} {
		if ts := copilotTimestampFromArray(record[key]); !ts.IsZero() {
			return ts
		}
	}
	for _, key := range []string{"endTimeUnixNano", "startTimeUnixNano", "timeUnixNano"} {
		if ts := copilotTimestampFromUnixNanos(record[key]); !ts.IsZero() {
			return ts
		}
	}
	for _, key := range []string{"timestamp", "observedTimestamp"} {
		if ts := copilotTimestampFromScalar(record[key]); !ts.IsZero() {
			return ts
		}
	}
	return time.Time{}
}

func copilotTimestampFromArray(v interface{}) time.Time {
	parts, ok := v.([]interface{})
	if !ok || len(parts) < 2 {
		return time.Time{}
	}
	seconds, ok := copilotValueInt64(parts[0])
	if !ok {
		return time.Time{}
	}
	nanos, ok := copilotValueInt64(parts[1])
	if !ok {
		return time.Time{}
	}
	return time.Unix(seconds, nanos).UTC()
}

func copilotTimestampFromScalar(v interface{}) time.Time {
	if text, ok := v.(string); ok {
		if parsed, err := time.Parse(time.RFC3339Nano, text); err == nil {
			return parsed.UTC()
		}
	}
	raw, ok := copilotValueInt64(v)
	if !ok {
		return time.Time{}
	}
	if raw == 0 {
		return time.Time{}
	}
	absRaw := raw
	if absRaw < 0 {
		absRaw = -absRaw
	}
	switch {
	case absRaw >= 100_000_000_000_000_000:
		return time.UnixMilli(raw / 1_000_000).UTC()
	case absRaw >= 100_000_000_000_000:
		return time.UnixMilli(raw / 1_000).UTC()
	case absRaw >= 100_000_000_000:
		return time.UnixMilli(raw).UTC()
	default:
		return time.Unix(raw, 0).UTC()
	}
}

func copilotTimestampFromUnixNanos(v interface{}) time.Time {
	raw, ok := copilotValueInt64(v)
	if !ok || raw <= 0 {
		return time.Time{}
	}
	return time.Unix(0, raw).UTC()
}

func copilotFallbackTimestamp(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Now().UTC()
	}
	return info.ModTime().UTC()
}

func minNonNegative(a, b int64) int64 {
	if a < 0 {
		a = 0
	}
	if b < 0 {
		b = 0
	}
	if a < b {
		return a
	}
	return b
}

func dedupeStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := values[:0]
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
