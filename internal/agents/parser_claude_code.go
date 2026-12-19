package agents

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Claude Code transcript parser.

func ParseClaudeCodeWithOptions(claudeConfigDirs []string, opts scanOptions) (*ParseResult, error) {
	if len(claudeConfigDirs) == 0 {
		claudeConfigDirs = parseClaudeDirs()
	}

	return parseClaudeTranscriptDirsWithOptions(claudeConfigDirs, "claude-code", opts)
}

func parseClaudeTranscriptDirsWithOptions(configDirs []string, source string, opts scanOptions) (*ParseResult, error) {
	var files []scanFile
	telemetrySkills := loadClaudeTelemetrySkills(configDirs)

	for _, dir := range configDirs {
		projectsDir := filepath.Join(dir, "projects")
		if !fileExists(projectsDir) {
			continue
		}

		jsonlFiles := findJsonlFiles(projectsDir)
		for _, fp := range jsonlFiles {
			// Skip Task sub-agent transcripts (<uuid>/subagents/agent-*.jsonl).
			// findJsonlFiles walks projectsDir recursively, so it would otherwise
			// treat each sub-agent file as a standalone main session — counting
			// its tokens and emitting session events. Sub-agent tokens are
			// excluded here; only their skill counts flow in via
			// parseClaudeSubagentSkills called from the parent main file.
			if isClaudeSubagentTranscript(fp) {
				continue
			}
			project := extractClaudeProject(fp, projectsDir)
			sessionID := filepath.Base(trimJSONLSuffix(fp))
			path := fp
			skills := telemetrySkills[sessionID]
			file := scanFile{Path: path, Parse: func() (*ParseResult, error) {
				return parseClaudeTranscriptFile(path, project, sessionID, skills, source)
			}}
			// Child transcripts and telemetry changes can leave the parent untouched.
			if len(skills) > 0 || fileExists(filepath.Join(trimJSONLSuffix(path), "subagents")) {
				file.CanReuse = func(json.RawMessage) bool { return false }
			}
			file.ParseStream = func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
				return nil, parseClaudeTranscriptFileToSinkContext(ctx, path, project, sessionID, skills, source, sink)
			}
			files = append(files, file)
		}
	}

	result, err := parseSourceFilesWithCache(source, files, opts)
	if result != nil {
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
	}
	return result, err
}

func claudeCodeEventShape(msgType string, obj map[string]interface{}) (role, kind string, handoffEligible, autonomousActivity, synthetic bool) {
	role = "assistant"
	kind = "message"
	if msgType == "user" {
		role = "user"
	}
	autonomousActivity = role == "assistant"

	contentKind := claudeCodeContentKind(obj)
	if contentKind != "" {
		kind = contentKind
		handoffEligible = true
		autonomousActivity = true
		if kind == "execution" {
			role = "assistant"
			synthetic = true
		}
		return role, kind, handoffEligible, autonomousActivity, synthetic
	}

	switch msgType {
	case "tool_use":
		kind = "tool_call"
		handoffEligible = true
		autonomousActivity = true
	case "tool_result":
		kind = "execution"
		handoffEligible = true
		autonomousActivity = true
		role = "assistant"
		synthetic = true
	}
	return role, kind, handoffEligible, autonomousActivity, synthetic
}

// countSkillToolUses walks a Claude Code record's message.content[] and returns
// the per-skill invocation counts for every block where
// type == "tool_use" && name == "Skill", reading input.skill (a string).
//
// This replicates the precise detector at
// cli/internal/ccsl/internal/transcript/parser.go:240 (name == "Skill",
// input.skill) without depending on the statusline module. Unlike
// extractSkillsFromJSON — which produces a deduped *presence* list from any
// "skill"/"skill_name"/… key anywhere in the line — this counts only genuine
// Skill tool invocations, so repeated calls to the same skill accumulate.
//
// Returns nil when the record invokes no skills.
func countSkillToolUses(obj map[string]interface{}) map[string]int {
	msg, _ := obj["message"].(map[string]interface{})
	if msg == nil {
		return nil
	}
	content, ok := msg["content"].([]interface{})
	if !ok {
		return nil
	}
	var counts map[string]int
	for _, item := range content {
		part, _ := item.(map[string]interface{})
		if part == nil {
			continue
		}
		if t, _ := part["type"].(string); t != "tool_use" {
			continue
		}
		if name, _ := part["name"].(string); name != "Skill" {
			continue
		}
		input, _ := part["input"].(map[string]interface{})
		if input == nil {
			continue
		}
		skill := normalizeSkillName(stringValue(input["skill"]))
		if skill == "" {
			continue
		}
		if counts == nil {
			counts = make(map[string]int)
		}
		counts[skill]++
	}
	return counts
}

func countMCPToolUses(obj map[string]interface{}) map[string]int {
	msg, _ := obj["message"].(map[string]interface{})
	if msg == nil {
		return nil
	}
	content, ok := msg["content"].([]interface{})
	if !ok {
		return nil
	}
	var counts map[string]int
	for _, item := range content {
		part, _ := item.(map[string]interface{})
		if part == nil {
			continue
		}
		if t, _ := part["type"].(string); t != "tool_use" {
			continue
		}
		server := mcpServerFromToolUseName(stringValue(part["name"]))
		if server == "" {
			continue
		}
		if counts == nil {
			counts = make(map[string]int)
		}
		counts[server]++
	}
	return counts
}

func mcpServerFromToolUseName(name string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(name), "mcp__")
	if !ok {
		return ""
	}
	server, tool, ok := strings.Cut(rest, "__")
	if !ok || strings.TrimSpace(tool) == "" {
		return ""
	}
	return normalizeMCPServerName(server)
}

// skillNames returns the sorted, deduped keys of a skill-count map so they can
// be merged into a presence list (upholds the §4.1 invariant: every counted
// skill is also present in Skills).
func skillNames(counts map[string]int) []string {
	if len(counts) == 0 {
		return nil
	}
	out := make([]string, 0, len(counts))
	for name := range counts {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// stringValue coerces an arbitrary decoded JSON value into a string when it is
// one, returning "" otherwise. Used to read input.skill defensively.
func stringValue(v interface{}) string {
	s, _ := v.(string)
	return s
}

func claudeCodeContentKind(obj map[string]interface{}) string {
	msg, _ := obj["message"].(map[string]interface{})
	if msg == nil {
		return ""
	}
	content, ok := msg["content"].([]interface{})
	if !ok {
		return ""
	}
	for _, item := range content {
		part, _ := item.(map[string]interface{})
		partType, _ := part["type"].(string)
		switch partType {
		case "tool_use":
			return "tool_call"
		case "tool_result":
			return "execution"
		}
	}
	return ""
}

// claudeTurnSplit accumulates one assistant turn's thinking vs other-output
// character footprint. Claude Code writes a single turn as MULTIPLE jsonl lines
// that share one msg.id — each line carries one content block (thinking / text /
// tool_use) but repeats the turn's full usage (so output_tokens is identical on
// every line, NOT additive). To apportion that output between thinking and the
// rest we must therefore union the blocks across all of a turn's lines, not look
// at one line in isolation. seen dedups byte-identical blocks that streaming or
// fork re-flush can repeat within a turn (so a repeated block is counted once).
type claudeTurnSplit struct {
	thinkingChars int
	otherChars    int
	seen          map[string]struct{}
}

func (a *claudeTurnSplit) mark(kind, payload string) bool {
	h := sha256.Sum256([]byte(kind + "\x00" + payload))
	fp := string(h[:])
	if _, ok := a.seen[fp]; ok {
		return false
	}
	a.seen[fp] = struct{}{}
	return true
}

// splitOutputTokens apportions a turn's known output_tokens to thinking by the
// character ratio between thinking and the rest of the generated output. Rather
// than estimate an absolute token count (which would need a tokenizer we cannot
// ship and may not match Anthropic's billing), it splits the KNOWN total — the
// caller carves the result OUT of output_tokens, so the turn total is unchanged
// and the chars→tokens conversion bias cancels in the ratio. Returns 0 when
// there is no thinking text or nothing to split.
func splitOutputTokens(thinkingChars, otherChars int, outputTokens int64) int64 {
	if outputTokens <= 0 || thinkingChars <= 0 {
		return 0
	}
	denom := int64(thinkingChars + otherChars)
	if denom <= 0 {
		return 0
	}
	// Round-half-up integer split — no float, no tokenizer.
	// outputTokens*thinkingChars stays well within int64.
	est := (outputTokens*int64(thinkingChars) + denom/2) / denom
	if est > outputTokens {
		est = outputTokens
	}
	return est
}

// isAnthropicModel reports whether modelName is an Anthropic/Claude model,
// where reasoning tokens are billed at the output rate. The thinking carve-out
// is gated on this so moving tokens from output into reasoning never changes
// total estimated spend on model families whose reasoning price differs.
func isAnthropicModel(modelName string) bool {
	m := strings.ToLower(modelName)
	return strings.Contains(m, "claude") || strings.Contains(m, "sonnet") ||
		strings.Contains(m, "haiku") || strings.Contains(m, "opus")
}

func parseClaudeTranscriptFile(path, project, sessionID string, sessionSkills []string, source string) (*ParseResult, error) {
	return parseClaudeTranscriptFileWithSink(context.Background(), path, project, sessionID, sessionSkills, source, nil)
}

func parseClaudeTranscriptFileToSinkContext(ctx context.Context, path, project, sessionID string, sessionSkills []string, source string, sink fullReportFileSink) error {
	_, err := parseClaudeTranscriptFileWithSink(ctx, path, project, sessionID, sessionSkills, source, sink)
	return err
}

func parseClaudeTranscriptFileWithSink(ctx context.Context, path, project, sessionID string, sessionSkills []string, source string, sink fullReportFileSink) (*ParseResult, error) {
	var entries []TokenEntry
	var events []SessionEvent
	var editLines []EditLineEntry
	var sinkErr error
	// pendingEntries buffers token entries so the per-turn thinking-split can
	// be applied after the single file scan completes. The split needs the
	// full turn's character ratio (thinking vs other output), which is only
	// known after every line of a turn is seen — so we cannot split inline.
	// pendingStableIDs tracks which turn each buffered entry belongs to (the
	// parallel index), matching "" for entries that never need the split
	// (skill-count-only rows, sub-agent transcripts). This replaces the old
	// two-pass approach (aggregateClaudeTurnChars pre-pass followed by a
	// second forEachJSONLLineContext pass) which read the file twice.
	var pendingEntries []TokenEntry
	var pendingStableIDs []string
	emitEntry := func(entry TokenEntry) {
		if sinkErr != nil {
			return
		}
		pendingEntries = append(pendingEntries, entry)
		pendingStableIDs = append(pendingStableIDs, "")
	}
	emitEvent := func(event SessionEvent) {
		if sinkErr != nil {
			return
		}
		if sink != nil {
			sinkErr = sink.AddEvent(event)
			return
		}
		events = append(events, event)
	}
	emitEditLines := func(edits []EditLineEntry) {
		if sinkErr != nil || len(edits) == 0 {
			return
		}
		if sink == nil {
			editLines = append(editLines, edits...)
			return
		}
		for _, edit := range edits {
			if sinkErr = sink.AddEditLine(edit); sinkErr != nil {
				return
			}
		}
	}
	editAcc := newClaudeEditAccumulator(source, project)
	sessionSkills = normalizeSkills(sessionSkills)
	// turnChars accumulates per-turn thinking vs other-output character
	// counts, collected inline during the single scan below (previously a
	// separate aggregateClaudeTurnChars pre-pass that re-read the file).
	turnChars := map[string]*claudeTurnSplit{}
	// We deliberately do not dedup at the per-file layer. Claude Code may
	// re-flush the same msg.id several times within one jsonl — fork-style
	// (byte-identical rewrites) or streaming-style (partial rows with
	// usage=0/0/0/0 followed by a real-usage row). Both shapes collapse
	// correctly at the cross-file layer via dedupeTokenEntriesByKey, which
	// keys by stable msg id and keeps the largest-total entry.

	err := forEachJSONLLineContext(ctx, path, func(line []byte) {
		if sinkErr != nil {
			return
		}
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return
		}
		// Presence is NOT text-swept from arbitrary skill/skills fields here. Claude
		// Code emits `attachment` records (type=="invoked_skills" / "skill_listing")
		// that list skills LOADED into context — availability/load, not invocation —
		// whose names would otherwise enter skills[] with no skill_counts entry,
		// showing tokens/cost with 0 invocations. Claude presence therefore derives
		// only from genuine `Skill` tool_use blocks (the same signal as the counts;
		// see countSkillToolUses below) plus the tengu_skill_loaded telemetry
		// signal, mirroring the Codex path's usage-only presence. This upholds
		// counts ⊆ presence without inflating presence.

		tsStr, _ := obj["timestamp"].(string)
		if tsStr == "" {
			return
		}
		ts, err := time.Parse(time.RFC3339Nano, tsStr)
		if err != nil {
			ts, err = time.Parse("2006-01-02T15:04:05.000Z", tsStr)
			if err != nil {
				return
			}
		}

		msgType, _ := obj["type"].(string)
		localUUID, _ := obj["uuid"].(string)
		if msgType == "user" || msgType == "assistant" || msgType == "tool_use" || msgType == "tool_result" {
			role, kind, handoffEligible, autonomousActivity, synthetic := claudeCodeEventShape(msgType, obj)
			emitEvent(SessionEvent{
				SessionID:          sessionID,
				Source:             source,
				Project:            project,
				Skills:             sessionSkills,
				Timestamp:          ts,
				Role:               role,
				Synthetic:          synthetic,
				EventID:            localUUID,
				Kind:               kind,
				HandoffEligible:    handoffEligible,
				AutonomousActivity: autonomousActivity,
			})
		}

		// Edit-line extraction (v2 codelines): observe applied tool_use/tool_result
		// for every message type — tool_result lives in user messages, so this must
		// run before the assistant-only early return below.
		editAcc.observe(obj, ts)

		if msgType != "assistant" {
			return
		}
		if isErr, _ := obj["isApiErrorMessage"].(bool); isErr {
			return
		}

		msg, _ := obj["message"].(map[string]interface{})
		if msg == nil {
			return
		}
		// Prefer the real working directory recorded on the JSONL line over
		// hyphen-splitting the encoded directory name (which breaks repo names
		// containing hyphens like `decade-oss`).
		recordProject := project
		if cwd, _ := obj["cwd"].(string); strings.TrimSpace(cwd) != "" {
			if p := projectNameFromCWD(cwd); p != "" {
				recordProject = p
			}
		}

		// Accumulate per-turn thinking vs other-output character counts inline
		// (replaces the old aggregateClaudeTurnChars pre-pass that re-read the
		// file). The encrypted `signature` field is excluded; redacted_thinking
		// blocks carry no plaintext, so thinking-dominated turns are
		// under-counted on the thinking side — an honest floor, never an
		// over-count.
		if content, ok := msg["content"].([]interface{}); ok {
			id, _ := msg["id"].(string)
			if id == "" {
				id, _ = obj["uuid"].(string)
			}
			if id != "" {
				acc := turnChars[id]
				if acc == nil {
					acc = &claudeTurnSplit{seen: map[string]struct{}{}}
					turnChars[id] = acc
				}
				for _, item := range content {
					part, _ := item.(map[string]interface{})
					if part == nil {
						continue
					}
					switch typ, _ := part["type"].(string); typ {
					case "thinking":
						s := stringValue(part["thinking"])
						if s != "" && acc.mark("t", s) {
							acc.thinkingChars += len(s)
						}
					case "text":
						s := stringValue(part["text"])
						if s != "" && acc.mark("x", s) {
							acc.otherChars += len(s)
						}
					case "tool_use":
						name := stringValue(part["name"])
						inputJSON := ""
						if b, err := json.Marshal(part["input"]); err == nil {
							inputJSON = string(b)
						}
						if n := len(name) + len(inputJSON); n > 0 && acc.mark("u", name+"\x00"+inputJSON) {
							acc.otherChars += n
						}
					}
				}
			}
		}

		// Precise per-invocation skill counts: count every Skill tool_use block
		// in this assistant record. Every counted skill is also merged into the
		// presence list (sessionSkills) so the backend MV — which expands
		// unnest(skills) and reads skill_counts ->> skill — can attribute the
		// count (§4.1 invariant). This is now the PRIMARY presence source for the
		// Claude path (the every-line text-sweep was removed above), so presence
		// stays aligned with genuine invocations.
		recordSkillCounts := countSkillToolUses(obj)
		recordMCPCounts := countMCPToolUses(obj)
		if len(recordSkillCounts) > 0 {
			sessionSkills = mergeSkills(sessionSkills, skillNames(recordSkillCounts))
		}

		usage, _ := msg["usage"].(map[string]interface{})

		model, _ := msg["model"].(string)
		if model == "" {
			model = "unknown"
		}
		if strings.EqualFold(strings.TrimSpace(model), "<synthetic>") {
			return
		}

		if usage == nil {
			// No token usage on this record. Still emit a count-only entry when
			// it invoked skills, so the invocation rides this record's timestamp
			// and model into a bucket (token totals stay 0). This keeps counts
			// from being dropped when a Skill block lands in a usage-less
			// assistant record. The content fingerprint dedups concurrent
			// rewrites of the same skill-only turn.
			if len(recordSkillCounts) > 0 || len(recordMCPCounts) > 0 {
				emitEntry(TokenEntry{
					Source:      source,
					Model:       model,
					Project:     recordProject,
					Skills:      sessionSkills,
					SkillCounts: recordSkillCounts,
					MCPCounts:   recordMCPCounts,
					Timestamp:   ts,
					DedupKey:    contentDedupKey(source, ts, model, 0, 0, 0, 0, "tool-count-only", skillCountsFingerprint(recordSkillCounts), mcpCountsFingerprint(recordMCPCounts)),
				})
			}
			return
		}

		// Prefer the Anthropic API message id (msg_01...) — it is the only
		// identifier guaranteed to survive across forks/resumes/replays. The
		// local jsonl `uuid` is fork-stable for the SDK's copy-history flow
		// today, but tooling occasionally rewrites it (e.g. snapshot/repair
		// utilities), so we fall back to it only when the API id is missing.
		apiMsgID, _ := msg["id"].(string)
		stableID := apiMsgID
		if stableID == "" {
			stableID = localUUID
		}

		input := jsonInt64(usage, "input_tokens")
		output := jsonInt64(usage, "output_tokens")
		cached := jsonInt64(usage, "cache_read_input_tokens")
		cacheCreate, cacheCreate1h := claudeCacheCreationTokens(usage)
		reasoning := jsonInt64(usage, "reasoning_output_tokens")

		// The thinking split is deferred until after the scan completes (see
		// post-loop split) so it uses the full turn's character ratio. The
		// native reasoning field takes precedence — when present, no split is
		// applied. reasoning here is the native value used for DedupKey.

		dedupKey := ""
		if stableID != "" {
			dedupKey = source + ":" + stableID
		} else {
			// Last-resort: content fingerprint, so concurrent jsonl writes
			// of the same assistant turn still collapse to one entry. Include
			// cacheCreate so two turns differing only in cache-write volume keep
			// distinct keys.
			dedupKey = contentDedupKey(source, ts, model, input, output, cached, reasoning, formatInt(cacheCreate))
		}

		emitEntry(TokenEntry{
			Source:                     source,
			Model:                      model,
			Project:                    recordProject,
			Skills:                     sessionSkills,
			SkillCounts:                recordSkillCounts,
			MCPCounts:                  recordMCPCounts,
			Timestamp:                  ts,
			InputTokens:                input,
			OutputTokens:               output,
			CachedInputTokens:          cached,
			CacheCreationInputTokens:   cacheCreate,
			CacheCreation1hInputTokens: cacheCreate1h,
			ReasoningOutputTokens:      reasoning,
			DedupKey:                   dedupKey,
		})
		// Only set stableID when emitEntry actually buffered the entry.
		// If sinkErr was set (e.g. sink.AddEvent failed earlier in this
		// callback), emitEntry returns early without appending, so
		// pendingStableIDs may be empty — accessing index -1 would panic.
		if sinkErr == nil && len(pendingStableIDs) > 0 {
			pendingStableIDs[len(pendingStableIDs)-1] = stableID
		}
	})

	// Sub-agent (Task) transcripts live at <dir>/<uuid>/subagents/agent-*.jsonl
	// next to the main <dir>/<uuid>.jsonl file. Their token usage AND skill counts
	// are attributed to a bucket keyed by the sub-agent record's own model/timestamp,
	// the parent session's project, and the parent's source. Sub-agent entries
	// have no stableID so they bypass the thinking split below.
	subEntries := parseClaudeSubagentSkills(path, project, source)
	for _, entry := range subEntries {
		emitEntry(entry)
	}

	// Apply the per-turn thinking split to all buffered entries (main +
	// sub-agent). Only entries without a native reasoning field, with output
	// tokens, and from an Anthropic model get the split — identical to the
	// previous inline logic but applied once per turn after all lines are seen.
	for i := range pendingEntries {
		e := &pendingEntries[i]
		if e.ReasoningOutputTokens == 0 && e.OutputTokens > 0 && isAnthropicModel(e.Model) {
			if sid := pendingStableIDs[i]; sid != "" {
				if tc := turnChars[sid]; tc != nil {
					if est := splitOutputTokens(tc.thinkingChars, tc.otherChars, e.OutputTokens); est > 0 {
						e.ReasoningOutputTokens = est
						e.OutputTokens -= est
					}
				}
			}
		}
	}

	// Flush all buffered entries (main + sub-agent) to the sink, or assign
	// as the result for the non-sink path.
	if sink != nil {
		for _, e := range pendingEntries {
			if sinkErr != nil {
				break
			}
			sinkErr = sink.AddEntry(e)
		}
	} else {
		entries = pendingEntries
	}

	finalEditLines := editAcc.finalize()
	emitEditLines(finalEditLines)
	if sinkErr != nil {
		return &ParseResult{Entries: entries, Events: events, EditLines: editLines}, sinkErr
	}
	if err != nil {
		return &ParseResult{Entries: entries, Events: events, EditLines: finalEditLines}, err
	}

	return &ParseResult{Entries: entries, Events: events, EditLines: finalEditLines}, nil
}

// skillCountsFingerprint produces a stable, order-independent fingerprint of a
// skill-count map so two byte-identical fork copies of a skill-only (usage=0)
// turn collapse to the same content dedup key.
func skillCountsFingerprint(counts map[string]int) string {
	return countMapFingerprint(counts)
}

func mcpCountsFingerprint(counts map[string]int) string {
	return countMapFingerprint(counts)
}

func countMapFingerprint(counts map[string]int) string {
	if len(counts) == 0 {
		return ""
	}
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for i, name := range names {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(name)
		b.WriteByte('=')
		b.WriteString(strconv.Itoa(counts[name]))
	}
	return b.String()
}

// parseClaudeSubagentSkills locates and parses the Task sub-agent transcripts
// belonging to a main Claude Code session file and returns TokenEntries carrying
// both token usage and Skill tool_use counts found inside them.
//
// Layout: for a main file <dir>/<uuid>.jsonl, sub-agent transcripts live at
// <dir>/<uuid>/subagents/agent-*.jsonl. Sibling *.meta.json files (and any
// other non-agent files) are excluded by the agent-*.jsonl glob itself.
//
// Each record is attributed to a bucket keyed by:
//   - source  = claude-code
//   - model   = the sub-agent record's own model
//   - project = the parent session's project (sub-agent records inherit the
//     parent cwd; we fall back to the parent's project, which is already
//     derived from the cwd-encoded directory name)
//   - timestamp = the sub-agent record's timestamp
//
// Token usage IS summed (sub-agent work is real billed usage; ccusage/OpenUsage
// count it too). No SessionEvents are emitted for sub-agent files, so they never
// inflate session/active-time counts — the original §5.2 concern that made the
// main discovery walk skip them. See parseClaudeSubagentFile for the per-record
// token + skill extraction and dedup.
// isClaudeSubagentTranscript reports whether a discovered JSONL path is a Task
// sub-agent transcript — i.e. its parent directory is named "subagents" and the
// file basename matches agent-*.jsonl(.zst|.gz). Such files are handled count-only by
// parseClaudeSubagentSkills and must be excluded from the main token/session
// discovery walk.
func isClaudeSubagentTranscript(path string) bool {
	base := filepath.Base(path)
	if !strings.HasPrefix(trimJSONLSuffix(base), "agent-") || !isJSONLPath(base) {
		return false
	}
	return filepath.Base(filepath.Dir(path)) == "subagents"
}

func parseClaudeSubagentSkills(mainPath, parentProject, source string) []TokenEntry {
	subDir := filepath.Join(trimJSONLSuffix(mainPath), "subagents")
	var matches []string
	for _, pattern := range []string{"agent-*.jsonl", "agent-*.jsonl.zst", "agent-*.jsonl.zstd", "agent-*.jsonl.gz"} {
		found, err := filepath.Glob(filepath.Join(subDir, pattern))
		if err != nil {
			continue
		}
		matches = append(matches, found...)
	}
	sort.Strings(matches)

	var entries []TokenEntry
	for _, agentPath := range matches {
		// Defensive: the glob already excludes *.meta.json (those end in
		// .meta.json, not .jsonl after agent-), but guard explicitly so a
		// future rename can't sneak metadata into the token path.
		if strings.HasSuffix(agentPath, ".meta.json") {
			continue
		}
		entries = append(entries, parseClaudeSubagentFile(agentPath, parentProject, source)...)
	}
	return entries
}

// parseClaudeSubagentFile extracts token usage AND Skill tool_use counts from one
// sub-agent (Task) transcript and returns TokenEntries. The project falls back to
// the parent session's project; the model and timestamp come from each sub-agent
// record. Entries are keyed by the sub-agent record's stable msg.id so re-flushed
// streamed rows of one assistant turn collapse (largest-token wins; skill counts
// reconciled via mergeSkillCountsMax).
//
// Tokens ARE summed (sub-agent work is real billed usage that ccusage/OpenUsage
// also count). We deliberately do NOT carve thinking out of output here: the carve
// only shifts tokens between output and reasoning, both priced at the Anthropic
// output rate, so the sub-agent's total tokens and total cost are unchanged — the
// only effect skipped is attributing a separate "reasoning" component for the
// breakdown, an acceptable simplification on this secondary path. No SessionEvents
// are emitted, so sub-agent files never inflate session/active-time counts.
func parseClaudeSubagentFile(path, parentProject, source string) []TokenEntry {
	var entries []TokenEntry
	_ = forEachJSONLLine(path, func(line []byte) {
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return
		}
		if msgType, _ := obj["type"].(string); msgType != "assistant" {
			return
		}
		if isErr, _ := obj["isApiErrorMessage"].(bool); isErr {
			return
		}
		counts := countSkillToolUses(obj)
		mcpCounts := countMCPToolUses(obj)

		msg, _ := obj["message"].(map[string]interface{})
		usage, _ := msg["usage"].(map[string]interface{})

		var input, output, cached, cacheCreate, cacheCreate1h, reasoning int64
		if usage != nil {
			input = jsonInt64(usage, "input_tokens")
			output = jsonInt64(usage, "output_tokens")
			cached = jsonInt64(usage, "cache_read_input_tokens")
			cacheCreate, cacheCreate1h = claudeCacheCreationTokens(usage)
			reasoning = jsonInt64(usage, "reasoning_output_tokens")
		}

		// Skip records that carry neither usage nor a counted tool invocation.
		if usage == nil && len(counts) == 0 && len(mcpCounts) == 0 {
			return
		}

		tsStr, _ := obj["timestamp"].(string)
		if tsStr == "" {
			return
		}
		ts, err := time.Parse(time.RFC3339Nano, tsStr)
		if err != nil {
			ts, err = time.Parse("2006-01-02T15:04:05.000Z", tsStr)
			if err != nil {
				return
			}
		}

		project := parentProject
		if cwd, _ := obj["cwd"].(string); cwd != "" {
			project = filepath.Base(cwd)
		}

		model := ""
		apiMsgID := ""
		if msg != nil {
			model, _ = msg["model"].(string)
			apiMsgID, _ = msg["id"].(string)
		}
		if model == "" {
			model = "unknown"
		}
		if strings.EqualFold(strings.TrimSpace(model), "<synthetic>") {
			return
		}

		// Prefer the Anthropic API message id (msg_01...) as the dedup key.
		// Sub-agent transcripts re-flush the SAME assistant record across several
		// streamed rows with distinct local timestamps (and distinct uuids) but
		// one shared msg.id; keying on msg.id collapses them (dedupeTokenEntriesByKey
		// keeps the largest-token row and reconciles SkillCounts via
		// mergeSkillCountsMax). Only when msg.id is absent do we fall back to the
		// content fingerprint, which includes ts + the sub-agent file path + token
		// counts so two genuinely different records are not collapsed together.
		dedupKey := ""
		if apiMsgID != "" {
			dedupKey = source + ":" + apiMsgID
		} else {
			dedupKey = contentDedupKey(source, ts, model, input, output, cached, reasoning, "subagent", path, formatInt(cacheCreate), skillCountsFingerprint(counts), mcpCountsFingerprint(mcpCounts))
		}

		entries = append(entries, TokenEntry{
			Source:                     source,
			Model:                      model,
			Project:                    project,
			Skills:                     skillNames(counts),
			SkillCounts:                counts,
			MCPCounts:                  mcpCounts,
			Timestamp:                  ts,
			InputTokens:                input,
			OutputTokens:               output,
			CachedInputTokens:          cached,
			CacheCreationInputTokens:   cacheCreate,
			CacheCreation1hInputTokens: cacheCreate1h,
			ReasoningOutputTokens:      reasoning,
			DedupKey:                   dedupKey,
		})
	})
	return entries
}

// claudeCacheCreationTokens extracts total cache creation tokens along with the
// 1-hour ephemeral cache subset from Anthropic's usage.cache_creation object.
func claudeCacheCreationTokens(usage map[string]interface{}) (total int64, ephemeral1h int64) {
	if usage == nil {
		return 0, 0
	}
	total = max(0, jsonInt64(usage, "cache_creation_input_tokens"))
	if cc, ok := usage["cache_creation"].(map[string]interface{}); ok && cc != nil {
		eph5m := max(0, jsonInt64(cc, "ephemeral_5m_input_tokens"))
		ephemeral1h = max(0, jsonInt64(cc, "ephemeral_1h_input_tokens"))
		if total == 0 && eph5m+ephemeral1h > 0 {
			total = eph5m + ephemeral1h
		}
		if ephemeral1h > total {
			ephemeral1h = total
		}
	}
	return total, ephemeral1h
}

func loadClaudeTelemetrySkills(claudeConfigDirs []string) map[string][]string {
	out := make(map[string][]string)
	for _, dir := range claudeConfigDirs {
		telemetryDir := filepath.Join(dir, "telemetry")
		files, err := os.ReadDir(telemetryDir)
		if err != nil {
			continue
		}
		for _, file := range files {
			if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
				continue
			}
			path := filepath.Join(telemetryDir, file.Name())
			_ = forEachJSONLLine(path, func(line []byte) {
				var obj map[string]interface{}
				if json.Unmarshal(line, &obj) != nil {
					return
				}
				eventData, _ := obj["event_data"].(map[string]interface{})
				if eventData == nil {
					return
				}
				if eventName, _ := eventData["event_name"].(string); eventName != "tengu_skill_loaded" {
					return
				}
				sessionID, _ := eventData["session_id"].(string)
				if sessionID == "" {
					return
				}
				out[sessionID] = mergeSkills(out[sessionID], extractSkillsFromJSON(eventData))
			})
		}
	}
	return out
}
