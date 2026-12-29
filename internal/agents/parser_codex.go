package agents

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Codex CLI and Desktop rollout log parser.

const (
	codexSource    = "codex"
	codexCLISource = "codex-cli"
)

func isCodexSource(source string) bool {
	return source == codexSource || source == codexCLISource
}

// classifyCodexRolloutSource separates Codex terminal CLI sessions (TUI, Rust
// CLI, and non-interactive `codex exec`) from Codex Desktop / IDE sessions.
// `originator` takes precedence over `source` because newer Codex versions can
// route TUI sessions through the shared app-server daemon (`source="vscode"`
// while `originator="codex-tui"`) and mark subagents with object `source`
// payloads.
func classifyCodexRolloutSource(originator string, rawSource interface{}) string {
	switch strings.ToLower(strings.TrimSpace(originator)) {
	case "codex-tui", "codex_tui", "codex_cli_rs", "codex_exec", "codex-exec", "codex-cli", "codex_cli":
		return codexCLISource
	case "codex desktop", "codex_desktop", "codex_work_desktop", "codex_vscode", "codex-vscode":
		return codexSource
	}
	if s, ok := rawSource.(string); ok {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "cli", "exec":
			return codexCLISource
		}
	}
	return codexSource
}

func ParseCodexDirsWithOptions(codexConfigDirs []string, opts scanOptions) (*ParseResult, error) {
	if len(codexConfigDirs) == 0 {
		codexConfigDirs = parseCodexDirs()
	}
	return parseCodexLikeDirsWithOptions(codexSource, codexConfigDirs, opts)
}

const codexRolloutKeySeparator = "\x00"

type codexRolloutLineage struct {
	rolloutKey         string
	parentRolloutKey   string
	hasParentReference bool // any parent_thread_id / forked_from_id / thread_spawn parent, even if conflicting or unresolvable
}

func codexRolloutKey(configHome, rolloutID string) string {
	configHome = strings.TrimSpace(configHome)
	rolloutID = strings.TrimSpace(rolloutID)
	if configHome == "" || rolloutID == "" {
		return ""
	}
	return filepath.Clean(configHome) + codexRolloutKeySeparator + rolloutID
}

func codexRolloutKeyHome(key string) string {
	idx := strings.LastIndex(key, codexRolloutKeySeparator)
	if idx <= 0 {
		return ""
	}
	return key[:idx]
}

func codexConfigHomeForPath(configHomes []string, path string) string {
	cleanPath := filepath.Clean(path)
	var best string
	for _, home := range configHomes {
		home = strings.TrimSpace(home)
		if home == "" {
			continue
		}
		home = filepath.Clean(home)
		if cleanPath == home || strings.HasPrefix(cleanPath, home+string(filepath.Separator)) {
			if len(home) > len(best) {
				best = home
			}
		}
	}
	if best != "" {
		return best
	}

	// Direct parseCodexFile callers do not pass config homes. Recover the
	// conventional home from `<home>/{sessions,archived_sessions}/...` rather
	// than falling back to the full rollout path (which would break lineage).
	for dir := filepath.Dir(cleanPath); ; dir = filepath.Dir(dir) {
		base := filepath.Base(dir)
		if base == "sessions" || base == "archived_sessions" {
			return filepath.Dir(dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return ""
}

type codexRolloutMeta struct {
	lineage codexRolloutLineage
	source  string
}

// readCodexRolloutMeta reads only through the first session_meta. It classifies
// whether the rollout belongs to Codex Desktop/IDE (`codex`) or Codex CLI
// (`codex-cli`), and resolves lineage from payload.id (Codex Desktop stores the
// stable rollout id in payload.id; payload.session_id must never participate in
// lineage identity).
func readCodexRolloutMeta(path string, configHomes []string) codexRolloutMeta {
	meta := codexRolloutMeta{source: codexSource}
	configHome := codexConfigHomeForPath(configHomes, path)

	_ = forEachJSONLLineUntil(path, func(line []byte) bool {
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return true
		}
		if msgType, _ := obj["type"].(string); msgType != "session_meta" {
			return true
		}

		payload, _ := obj["payload"].(map[string]interface{})
		if payload == nil {
			return false
		}
		originator, _ := payload["originator"].(string)
		meta.source = classifyCodexRolloutSource(originator, payload["source"])

		if configHome == "" {
			return false
		}
		rolloutID, _ := payload["id"].(string)
		rolloutKey := codexRolloutKey(configHome, rolloutID)
		if rolloutKey == "" {
			return false
		}

		parentThreadID, _ := payload["parent_thread_id"].(string)
		forkedFromID, _ := payload["forked_from_id"].(string)
		var spawnedParentID string
		if source, ok := payload["source"].(map[string]interface{}); ok {
			if subagent, ok := source["subagent"].(map[string]interface{}); ok {
				if threadSpawn, ok := subagent["thread_spawn"].(map[string]interface{}); ok {
					spawnedParentID, _ = threadSpawn["parent_thread_id"].(string)
				}
			}
		}
		parentThreadID = strings.TrimSpace(parentThreadID)
		forkedFromID = strings.TrimSpace(forkedFromID)
		spawnedParentID = strings.TrimSpace(spawnedParentID)

		uniqueParents := make(map[string]bool)
		for _, candidate := range []string{parentThreadID, forkedFromID, spawnedParentID} {
			if candidate != "" {
				uniqueParents[candidate] = true
			}
		}
		if len(uniqueParents) > 0 {
			meta.lineage.hasParentReference = true
		}
		if len(uniqueParents) > 1 {
			logf("  %-14s lineage replay disabled: path=%s conflicting parents parent_thread_id=%q forked_from_id=%q source.subagent.thread_spawn.parent_thread_id=%q", meta.source, path, parentThreadID, forkedFromID, spawnedParentID)
			return false
		}

		parentID := parentThreadID
		if parentID == "" {
			parentID = forkedFromID
		}
		if parentID == "" {
			parentID = spawnedParentID
		}
		meta.lineage = codexRolloutLineage{
			rolloutKey:         rolloutKey,
			parentRolloutKey:   codexRolloutKey(configHome, parentID),
			hasParentReference: meta.lineage.hasParentReference,
		}
		return false
	})
	return meta
}

func parseCodexLikeDirsWithOptions(source string, configDirs []string, opts scanOptions) (*ParseResult, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		source = "codex"
	}
	var files []scanFile
	seen := map[string]bool{}
	for _, root := range configDirs {
		for _, dir := range codexSessionDirs(root) {
			for _, fp := range findJsonlFilesForScanOptions(dir, opts) {
				if seen[fp] {
					continue
				}
				seen[fp] = true
				path := fp
				homes := configDirs
				file := scanFile{
					Path: path,
					Parse: func() (*ParseResult, error) {
						return parseCodexFileFrom(path, 0, nil, source, homes)
					},
					ParseAppend: func(offset int64, state json.RawMessage) (*ParseResult, error) {
						return parseCodexFileFrom(path, offset, state, source, homes)
					},
				}
				files = append(files, file)
			}
		}
	}

	finalize := func(entries []TokenEntry) []TokenEntry {
		if source == "codex" {
			entries = dedupeCodexInheritedReplay(entries)
		}
		return dedupeTokenEntriesByKey(entries)
	}
	return parseSourceFilesWithAggregatedCache(source, files, opts, finalize)
}

func codexSessionDirs(codexHome string) []string {
	return []string{
		filepath.Join(codexHome, "sessions"),
		filepath.Join(codexHome, "archived_sessions"),
	}
}

type codexPrevTotalUsage struct {
	Input         int64 `json:"input,omitempty"`
	Output        int64 `json:"output,omitempty"`
	Cached        int64 `json:"cached,omitempty"`
	CacheCreation int64 `json:"cacheCreation,omitempty"`
	Reasoning     int64 `json:"reasoning,omitempty"`
	Total         int64 `json:"total,omitempty"`
}

func (p codexPrevTotalUsage) toTotals() codexLikeUsageTotals {
	return codexLikeUsageTotals{
		input:         p.Input,
		output:        p.Output,
		cached:        p.Cached,
		cacheCreation: p.CacheCreation,
		reasoning:     p.Reasoning,
		total:         p.Total,
	}
}

func codexPrevTotalFromTotals(t codexLikeUsageTotals) *codexPrevTotalUsage {
	return &codexPrevTotalUsage{
		Input:         t.input,
		Output:        t.output,
		Cached:        t.cached,
		CacheCreation: t.cacheCreation,
		Reasoning:     t.reasoning,
		Total:         t.total,
	}
}

type codexParseCacheState struct {
	Degraded                       bool                              `json:"degraded,omitempty"`
	SessionProject                 string                            `json:"sessionProject,omitempty"`
	TurnContextModel               string                            `json:"turnContextModel,omitempty"`
	SessionSkills                  []string                          `json:"sessionSkills,omitempty"`
	CodexSeenFirstTurnContext      bool                              `json:"codexSeenFirstTurnContext,omitempty"`
	PendingProgrammaticMCPCalls    []codexPendingProgrammaticMCPCall `json:"pendingProgrammaticMCPCalls,omitempty"`
	PendingProgrammaticMCPOverflow bool                              `json:"pendingProgrammaticMCPOverflow,omitempty"`
	PrevTotalUsage                 *codexPrevTotalUsage              `json:"prevTotalUsage,omitempty"`
}

func codexPendingProgrammaticMCPStateOverflow(state json.RawMessage) bool {
	if len(state) == 0 {
		return false
	}
	var cached codexParseCacheState
	return json.Unmarshal(state, &cached) == nil && cached.PendingProgrammaticMCPOverflow
}

func codexWaitCellID(arguments string) string {
	if strings.TrimSpace(arguments) == "" {
		return ""
	}
	var args struct {
		CellID string `json:"cell_id"`
	}
	if json.Unmarshal([]byte(arguments), &args) != nil {
		return ""
	}
	return strings.TrimSpace(args.CellID)
}

func parseCodexFileFrom(path string, offset int64, state json.RawMessage, source string, providerHomes []string) (*ParseResult, error) {
	return parseCodexFileFromContext(context.Background(), path, offset, state, source, providerHomes)
}

func parseCodexFileFromContext(ctx context.Context, path string, offset int64, state json.RawMessage, source string, providerHomes []string) (*ParseResult, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		source = codexSource
	}
	isCodex := source == codexSource
	entrySource := source
	var entries []TokenEntry
	var events []SessionEvent
	emitEntry := func(entry TokenEntry) {
		entries = append(entries, entry)
	}
	emitEvent := func(event SessionEvent) {
		events = append(events, event)
	}
	sessionProject := "unknown"
	turnContextModel := "unknown"
	var sessionSkills []string
	var rolloutLineage codexRolloutLineage
	seenFirstTurnContext := false
	var degraded bool
	var prevTotal codexLikeUsageTotals
	hasPrevTotal := false
	if isCodex {
		meta := readCodexRolloutMeta(path, providerHomes)
		rolloutLineage = meta.lineage
		entrySource = meta.source
	}
	// Older files may have no session_meta.id. Still isolate unrelated logs.
	scope := rolloutLineage.rolloutKey
	if isCodex && scope == "" {
		scope = trimJSONLSuffix(filepath.Clean(path))
	}
	mcpAcc := newCodexMCPAccumulator(entrySource, false)
	if offset > 0 && len(state) > 0 {
		var cached codexParseCacheState
		if json.Unmarshal(state, &cached) == nil {
			degraded = cached.Degraded
			if cached.PendingProgrammaticMCPOverflow {
				return nil, errCodexPendingMCPStateOverflow
			}
			if cached.SessionProject != "" {
				sessionProject = cached.SessionProject
			}
			if cached.TurnContextModel != "" {
				turnContextModel = cached.TurnContextModel
			}
			sessionSkills = normalizeSkills(cached.SessionSkills)
			if isCodex {
				seenFirstTurnContext = cached.CodexSeenFirstTurnContext
			}
			if cached.PrevTotalUsage != nil {
				prevTotal = cached.PrevTotalUsage.toTotals()
				hasPrevTotal = true
			}
			mcpAcc.restorePending(cached.PendingProgrammaticMCPCalls)
		}
	}

	err := forEachJSONLLineFromContext(ctx, path, offset, func(line []byte) {
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			degraded = true
			return
		}
		// Codex persists the active skills in append state, but an unrelated
		// later turn must not inherit them. ExtractSessions still unions
		// skills from the individual events when summarizing a conversation.
		if obj["type"] == "turn_context" {
			sessionSkills = nil
		}
		// Structured skill keys (skill / skill_name / …) are kept as a presence
		// signal when present — those are genuine usage markers, not catalog. Real
		// Codex sessions rarely emit them, but they cost nothing to honor.
		sessionSkills = mergeSkills(sessionSkills, extractSkillsFromJSON(obj))

		// Skill reads (including JS-wrapped commands) and mentions are distinct. A
		// record is at most one of them, so they never double-count:
		//   1. An exec/shell command (direct or via tools.exec_command) that
		//      READS `<name>/SKILL.md` (countCodexSkillReads). Search/list commands
		//      (rg/grep/find) that only match the path as a pattern do NOT count.
		//   2. A `$skill` mention rendered as `[$name](…/SKILL.md)` in
		//      the user message (countCodexSkillMarkers). The skill-picker / `$`
		//      mention loads the skill without an explicit read, so older CLIs that
		//      only watched format 1 under-counted these.
		// Both are also the presence signal; the previous catalog sweep
		// (extractCodexSkillsFromJSON over session_meta.instructions) marked every
		// AVAILABLE skill — availability, not usage — and is intentionally NOT used.
		// Every counted skill is merged into the presence list so counts ⊆ presence
		// (§4.1). function_call_output / *_end events (which echo the SKILL.md body)
		// are never counted.
		recordSkillCounts := countCodexSkillReads(obj)
		if len(recordSkillCounts) == 0 {
			recordSkillCounts = countCodexSkillMarkers(obj)
		}
		recordMCPCounts := countCodexMCPToolUses(obj)
		if len(recordSkillCounts) > 0 {
			sessionSkills = mergeSkills(sessionSkills, skillNames(recordSkillCounts))
		}

		msgType, _ := obj["type"].(string)
		// The first semantic turn_context closes a Codex child's inherited
		// replay prefix even when the record cannot emit a timestamped event.
		// Model extraction and event emission remain timestamp-gated below.
		if isCodex && msgType == "turn_context" {
			seenFirstTurnContext = true
		}

		if msgType == "session_meta" {
			if payload, ok := obj["payload"].(map[string]interface{}); ok {
				if cwd, ok := payload["cwd"].(string); ok {
					sessionProject = filepath.Base(cwd)
				}
			}
		}

		tsStr, _ := obj["timestamp"].(string)
		if tsStr == "" {
			return
		}
		ts, err := time.Parse(time.RFC3339Nano, tsStr)
		if err != nil {
			return
		}

		// Emit a count-only entry for each skill or MCP call on this record, attributed
		// to the read's own timestamp and the current turn model. Tokens stay 0
		// (the tool record is not a model call), so this never double-counts
		// tokens; the token_count event below carries the real usage. The content
		// fingerprint folds in ts + the counted tools so two genuinely distinct calls
		// are not collapsed, while byte-identical fork replays of one read are.
		inheritedReplay := isCodex && rolloutLineage.parentRolloutKey != "" && !seenFirstTurnContext
		if len(recordSkillCounts) > 0 || len(recordMCPCounts) > 0 {
			emitEntry(codexToolCountEntry(entrySource, turnContextModel, sessionProject, ts, recordSkillCounts, recordMCPCounts, rolloutLineage, inheritedReplay))
		}

		payload, _ := obj["payload"].(map[string]interface{})
		// Extract model from any event that carries it (e.g. collab_agent_spawn_end).
		// turn_context appears later but is authoritative per-turn, so only update
		// when current value is unknown.
		if (turnContextModel == "" || turnContextModel == "unknown") && payload != nil {
			if m, _ := payload["model"].(string); strings.TrimSpace(m) != "" {
				turnContextModel = strings.TrimSpace(m)
			} else if cm, ok := payload["collaboration_mode"].(map[string]interface{}); ok {
				if settings, ok := cm["settings"].(map[string]interface{}); ok {
					if m, _ := settings["model"].(string); strings.TrimSpace(m) != "" {
						turnContextModel = strings.TrimSpace(m)
					}
				}
			}
		}
		isUserTurn := msgType == "turn_context" || msgType == "session_meta"
		role := "assistant"
		if isUserTurn {
			role = "user"
		}
		if msgType == "response_item" {
			mcpAcc.observe(payload, turnContextModel, sessionProject, ts, rolloutLineage, inheritedReplay)
		}
		emitEvent(SessionEvent{
			SessionID: path,
			Source:    entrySource,
			Project:   sessionProject,
			Skills:    sessionSkills,
			Timestamp: ts,
			Role:      role,
			Synthetic: msgType == "session_meta",
		})

		if msgType == "turn_context" {
			if payload, ok := obj["payload"].(map[string]interface{}); ok {
				if m, ok := payload["model"].(string); ok {
					turnContextModel = m
				}
			}
			return
		}

		if msgType != "event_msg" {
			return
		}

		if payload == nil {
			return
		}
		if pType, _ := payload["type"].(string); pType != "token_count" {
			return
		}

		info, _ := payload["info"].(map[string]interface{})
		if info == nil {
			return
		}

		lastUsage, hasLastUsage := info["last_token_usage"].(map[string]interface{})
		var totalInput, totalOutput, totalCached, totalCacheCreation, totalReasoning, totalTokens int64
		var totalSnapshot codexLikeUsageTotals
		var hasTotalSnapshot, replayTotalsComplete bool
		if totalUsage, ok := info["total_token_usage"].(map[string]interface{}); ok {
			replayTotalsComplete = codexReplayTotalsComplete(totalUsage)
			totalSnapshot, hasTotalSnapshot = codexLikeTotalsFromUsage(totalUsage)
			totalInput = totalSnapshot.input
			totalOutput = totalSnapshot.output
			totalCached = totalSnapshot.cached
			totalCacheCreation = totalSnapshot.cacheCreation
			totalReasoning = totalSnapshot.reasoning
			totalTokens = totalSnapshot.total
		}
		if !hasLastUsage && !hasTotalSnapshot {
			return
		}

		// Skip duplicate consecutive status snapshots where total_token_usage
		// did not change at all since the previous token_count event.
		if hasTotalSnapshot && hasPrevTotal && totalSnapshot == prevTotal {
			return
		}

		var inputRaw, outputRaw, cachedInput, cacheCreationInput, reasoningOutput, lastTotalTokens int64
		if hasLastUsage {
			inputRaw = jsonInt64(lastUsage, "input_tokens")
			outputRaw = jsonInt64(lastUsage, "output_tokens")
			cachedInput = jsonInt64(lastUsage, "cached_input_tokens") + jsonInt64(lastUsage, "cache_read_input_tokens")
			cacheCreationInput = jsonInt64(lastUsage, "cache_creation_input_tokens")
			reasoningOutput = jsonInt64(lastUsage, "reasoning_output_tokens")
			lastTotalTokens = jsonInt64(lastUsage, "total_tokens")
		} else {
			// Fallback when last_token_usage is omitted: total_token_usage is
			// cumulative across the session, so compute the per-turn delta
			// against prevTotal (resetting cleanly if counters ever decreased).
			if hasPrevTotal && totalSnapshot.input >= prevTotal.input && totalSnapshot.output >= prevTotal.output {
				inputRaw = max(0, totalSnapshot.input-prevTotal.input)
				outputRaw = max(0, totalSnapshot.output-prevTotal.output)
				cachedInput = max(0, totalSnapshot.cached-prevTotal.cached)
				cacheCreationInput = max(0, totalSnapshot.cacheCreation-prevTotal.cacheCreation)
				reasoningOutput = max(0, totalSnapshot.reasoning-prevTotal.reasoning)
				lastTotalTokens = max(0, totalSnapshot.total-prevTotal.total)
			} else {
				inputRaw = totalSnapshot.input
				outputRaw = totalSnapshot.output
				cachedInput = totalSnapshot.cached
				cacheCreationInput = totalSnapshot.cacheCreation
				reasoningOutput = totalSnapshot.reasoning
				lastTotalTokens = totalSnapshot.total
			}
		}
		if hasTotalSnapshot {
			prevTotal = totalSnapshot
			hasPrevTotal = true
		}
		if inputRaw == 0 && outputRaw == 0 && cachedInput == 0 && cacheCreationInput == 0 && reasoningOutput == 0 {
			return
		}

		model, _ := info["model"].(string)
		if model == "" {
			model = turnContextModel
		}

		if cachedInput > inputRaw {
			cachedInput = inputRaw
		}
		if cacheCreationInput > inputRaw-cachedInput {
			cacheCreationInput = max(0, inputRaw-cachedInput)
		}
		if reasoningOutput > outputRaw {
			reasoningOutput = outputRaw
		}

		normalizedInput := max(0, inputRaw-cachedInput-cacheCreationInput)
		normalizedOutput := max(0, outputRaw-reasoningOutput)

		// Codex rollouts have no stable message/turn id, but token_count
		// events carry both last_token_usage (per-turn) and total_token_usage
		// (running total). Fork/subagent replay can rewrite the local event
		// timestamp while preserving both usage tuples, so the token dedup key
		// intentionally ignores timestamp and lets total_token_usage act as the
		// per-turn disambiguator.
		dedupKey := codexLikeTokenDedupKey(
			entrySource, scope, model,
			normalizedInput, normalizedOutput, cachedInput, cacheCreationInput, reasoningOutput,
			totalInput, totalOutput, totalCached, totalCacheCreation, totalReasoning, totalTokens, lastTotalTokens,
		)
		var replayFingerprint string
		if isCodex && hasTotalSnapshot && replayTotalsComplete {
			replayFingerprint = codexReplayFingerprint(
				normalizedInput, normalizedOutput, cachedInput, cacheCreationInput, reasoningOutput,
				totalInput, totalOutput, totalCached, totalCacheCreation, totalReasoning, totalTokens, lastTotalTokens,
			)
		}

		emitEntry(TokenEntry{
			Source:                   entrySource,
			Model:                    model,
			Project:                  sessionProject,
			Skills:                   sessionSkills,
			Timestamp:                ts,
			InputTokens:              normalizedInput,
			OutputTokens:             normalizedOutput,
			CachedInputTokens:        cachedInput,
			CacheCreationInputTokens: cacheCreationInput,
			ReasoningOutputTokens:    reasoningOutput,
			DedupKey:                 dedupKey,
			CodexReplayFingerprint:   replayFingerprint,
			CodexRolloutKey:          rolloutLineage.rolloutKey,
			CodexParentRolloutKey:    rolloutLineage.parentRolloutKey,
			CodexInheritedReplay:     isCodex && rolloutLineage.parentRolloutKey != "" && !seenFirstTurnContext,
		})
	})

	if err != nil {
		return nil, err
	}

	for _, entry := range mcpAcc.finalize() {
		emitEntry(entry)
	}

	// Backfill: token_count events can appear before the first turn_context in
	// forked/recovered/compacted sessions, leaving them attributed to "unknown".
	// If the file later reveals a real model name via turn_context, reassign those
	// entries so the model breakdown shows the actual model (e.g. gpt-5.6-sol)
	// instead of "unknown". The DedupKey is intentionally left unchanged: it is
	// hashed with the original "unknown" model, which stays consistent across
	// re-scans (same backfill → same hash). Cross-file parent/child dedup is
	// handled separately by dedupeCodexInheritedReplay, which uses the
	// model-agnostic CodexReplayFingerprint. We only backfill when the session
	// has NO parent reference: any parent_thread_id / forked_from_id / thread_spawn
	// parent (resolvable or conflicting) means pre-turn_context entries may be
	// inherited replays and must retain "unknown" for that reconciler to act on.
	if turnContextModel != "" && !isUnknownModel(turnContextModel) && !rolloutLineage.hasParentReference {
		for i := range entries {
			if isUnknownModel(entries[i].Model) {
				entries[i].Model = turnContextModel
			}
		}
	}

	pendingMCPCalls, pendingMCPOverflow := mcpAcc.pendingCacheState(codexPendingProgrammaticMCPCallCacheLimit)
	var prevTotalState *codexPrevTotalUsage
	if hasPrevTotal {
		prevTotalState = codexPrevTotalFromTotals(prevTotal)
	}
	cacheState := codexParseCacheStateJSON(codexParseCacheState{
		Degraded:                       degraded,
		SessionProject:                 sessionProject,
		TurnContextModel:               turnContextModel,
		SessionSkills:                  sessionSkills,
		CodexSeenFirstTurnContext:      seenFirstTurnContext,
		PendingProgrammaticMCPCalls:    pendingMCPCalls,
		PendingProgrammaticMCPOverflow: pendingMCPOverflow,
		PrevTotalUsage:                 prevTotalState,
	})
	return &ParseResult{
		Entries:    entries,
		Events:     events,
		CacheState: cacheState,
		Degraded:   degraded,
	}, nil
}

func codexParseCacheStateJSON(state codexParseCacheState) json.RawMessage {
	state.SessionSkills = normalizeSkills(state.SessionSkills)
	sort.Strings(state.SessionSkills)
	data, err := json.Marshal(state)
	if err != nil {
		return nil
	}
	return data
}
