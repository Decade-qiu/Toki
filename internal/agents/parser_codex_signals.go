package agents

import (
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
)

// codexSkillReadRE captures the skill name from a `<name>/SKILL.md` reference
// inside an exec/shell command. The name is the path segment immediately before
// `/SKILL.md`; the char class excludes `/`, so on a full path like
// `/home/user/.agents/skills/plantuml-ascii/SKILL.md` the capture stops at the
// last separator and yields `plantuml-ascii`.
//
// The leading `/` is REQUIRED so the captured name is a COMPLETE path component.
// Without it, a directory whose name contains a space — e.g. a macOS duplicate
// `…/Downloads/my-skill 2/SKILL.md` — yields only the post-space tail `2` (the
// char class can't span the space), surfacing a junk skill named `2`. Requiring
// `/` before the name drops that fragment while keeping every real
// `…/<name>/SKILL.md` read, whose name is always preceded by a separator.
var codexSkillReadRE = regexp.MustCompile(`/([A-Za-z0-9_.:+-]+)/SKILL\.md`)

// countCodexSkillReads returns per-skill invocation counts for one Codex rollout
// record. Codex has no Skill tool — in the OLD format a skill is "invoked" by an
// exec/shell function_call that genuinely READS the skill's SKILL.md. We count
// exactly one per such read, keyed on the directory segment before `/SKILL.md`.
//
// Only `function_call` payloads are considered, never `function_call_output` /
// `exec_command_end` / `*_output` (which echo the SKILL.md body and would
// double-count), and never the developer-message catalog (a `message` payload
// listing every available `r2/<name>/SKILL.md` — availability, not usage). The
// command text is read from arguments.cmd (current exec_command) or
// arguments.command (classic shell, string or array), and apply_patch / write
// shapes are excluded so editing a SKILL.md is not mistaken for invoking it.
//
// Only command SEGMENTS that genuinely read file content (cat/sed/head/… — see
// codexSegmentReadsFile) are scanned: a searcher/lister like
// `rg '.../skill-report/SKILL.md$'` references the path as a pattern or filename,
// not a read, and must NOT count (it falsely matched `skill-report`). A genuine
// read of ANY skill's SKILL.md (including skill-report) still counts.
//
// Returns nil when the record reads no skill.
func countCodexSkillReads(obj map[string]interface{}) map[string]int {
	payload, _ := obj["payload"].(map[string]interface{})
	// Desktop now wraps shell commands in JavaScript custom_tool_call exec.
	// Never search raw assistant text, tool results or the available-skills list.
	if obj["type"] == "response_item" && payload["type"] == "custom_tool_call" && payload["name"] == "exec" {
		input := stringValue(payload["input"])
		if !strings.Contains(input, "/SKILL.md") || !strings.Contains(input, "exec_command") {
			return nil
		}
		return codexProgrammaticUses(input, codexSkillCommandUses)
	}
	if payload == nil {
		return nil
	}
	if pType, _ := payload["type"].(string); pType != "function_call" {
		return nil
	}
	name, _ := payload["name"].(string)
	if !codexIsExecLikeFunction(name) {
		return nil
	}
	return codexSkillCommandCounts(codexCommandText(payload["arguments"]))
}

func codexSkillCommandCounts(cmd string) map[string]int {
	if cmd == "" || !strings.Contains(cmd, "/SKILL.md") {
		return nil
	}

	var counts map[string]int
	for _, seg := range codexSplitCommandSegments(cmd) {
		if !codexSegmentReadsFile(seg) || !strings.Contains(seg, "/SKILL.md") {
			continue
		}
		for _, m := range codexSkillReadRE.FindAllStringSubmatch(seg, -1) {
			if len(m) < 2 {
				continue
			}
			skill := normalizeSkillName(m[1])
			if skill == "" {
				continue
			}
			if counts == nil {
				counts = make(map[string]int)
			}
			counts[skill]++
		}
	}
	return counts
}

// countCodexMCPToolUses counts only real Codex function-call records whose
// tool name follows the MCP convention mcp__<server>__<tool>. Output records,
// programmatic custom-tool wrappers, messages, and text mentions are excluded
// so echoed tool names cannot inflate usage.
func countCodexMCPToolUses(obj map[string]interface{}) map[string]int {
	if msgType, _ := obj["type"].(string); msgType != "response_item" {
		return nil
	}
	payload, _ := obj["payload"].(map[string]interface{})
	if payload == nil {
		return nil
	}
	if payloadType, _ := payload["type"].(string); payloadType != "function_call" {
		return nil
	}
	name := strings.TrimSpace(stringValue(payload["name"]))
	server := mcpServerFromToolUseName(name)
	// Newer Codex clients split mcp__server and tool into separate fields.
	if namespace := strings.TrimSpace(stringValue(payload["namespace"])); server == "" && name != "" && strings.HasPrefix(namespace, "mcp__") {
		server = mcpServerFromToolUseName(namespace + "__" + name)
	}
	if server == "" {
		return nil
	}
	return map[string]int{server: 1}
}

func codexToolCountEntry(source, model, project string, ts time.Time, skillCounts, mcpCounts map[string]int, lineage codexRolloutLineage, inherited bool) TokenEntry {
	if model == "" {
		model = "unknown"
	}
	return TokenEntry{
		Source:                 source,
		Model:                  model,
		Project:                project,
		Skills:                 skillNames(skillCounts),
		SkillCounts:            skillCounts,
		MCPCounts:              mcpCounts,
		Timestamp:              ts,
		DedupKey:               contentDedupKey(source, ts, model, 0, 0, 0, 0, "tool-count-only", skillCountsFingerprint(skillCounts), mcpCountsFingerprint(mcpCounts)),
		CodexRolloutKey:        lineage.rolloutKey,
		CodexParentRolloutKey:  lineage.parentRolloutKey,
		CodexInheritedReplay:   inherited,
		CodexReplayFingerprint: "",
	}
}

type codexMCPAccumulator struct {
	source                 string
	retainUnmatchedOutputs bool
	pending                map[string]TokenEntry
	applied                map[string]bool
	outputOutcomes         map[string]codexOutputGate
	runningByCell          map[string]string
	waitOrigins            map[string]string
}

const codexPendingProgrammaticMCPCallCacheLimit = 64

var errCodexPendingMCPStateOverflow = errors.New("codex pending MCP cache state overflow")

type codexPendingProgrammaticMCPCall struct {
	CallID                string         `json:"callID"`
	Model                 string         `json:"model,omitempty"`
	Project               string         `json:"project,omitempty"`
	Timestamp             time.Time      `json:"timestamp"`
	MCPCounts             map[string]int `json:"mcpCounts"`
	CodexRolloutKey       string         `json:"codexRolloutKey,omitempty"`
	CodexParentRolloutKey string         `json:"codexParentRolloutKey,omitempty"`
	CodexInheritedReplay  bool           `json:"codexInheritedReplay,omitempty"`
	RunningCellID         string         `json:"runningCellID,omitempty"`
	WaitCallIDs           []string       `json:"waitCallIDs,omitempty"`
}

func newCodexMCPAccumulator(source string, retainUnmatchedOutputs bool) *codexMCPAccumulator {
	return &codexMCPAccumulator{
		source:                 source,
		retainUnmatchedOutputs: retainUnmatchedOutputs,
		pending:                map[string]TokenEntry{},
		applied:                map[string]bool{},
		outputOutcomes:         map[string]codexOutputGate{},
		runningByCell:          map[string]string{},
		waitOrigins:            map[string]string{},
	}
}

func (a *codexMCPAccumulator) observe(payload map[string]interface{}, model, project string, ts time.Time, lineage codexRolloutLineage, inherited bool) {
	if payload == nil {
		return
	}
	switch payload["type"] {
	case "custom_tool_call", "function_call":
		id := codexCallID(payload)
		if id == "" {
			return
		}
		name, _ := payload["name"].(string)
		if strings.TrimSpace(name) == "wait" {
			a.observeWaitCall(id, stringValue(payload["arguments"]))
			return
		}
		if payload["type"] != "custom_tool_call" || strings.TrimSpace(name) != "exec" {
			return
		}
		counts := codexProgrammaticMCPToolUses(stringValue(payload["input"]))
		if len(counts) == 0 {
			return
		}
		a.pending[id] = codexToolCountEntry(a.source, model, project, ts, nil, counts, lineage, inherited)
		if outcome, exists := a.outputOutcomes[id]; exists {
			a.applyProgrammaticOutcome(id, outcome)
			delete(a.outputOutcomes, id)
		}
	case "custom_tool_call_output", "function_call_output":
		id := codexCallID(payload)
		if id == "" {
			return
		}
		output := codexOutputString(payload)
		programmaticApplied, programmaticResolved := codexProgrammaticExecOutcome(output)
		outcome := codexOutputGate{
			legacyApplied:        codexExecIsApplied(output),
			programmaticApplied:  programmaticApplied,
			programmaticResolved: programmaticResolved,
			runningCellID:        codexProgrammaticRunningCellID(output),
		}
		if origin, ok := a.waitOrigins[id]; ok {
			a.applyProgrammaticOutcome(origin, outcome)
			delete(a.waitOrigins, id)
			delete(a.outputOutcomes, id)
		} else if _, ok := a.pending[id]; ok {
			a.applyProgrammaticOutcome(id, outcome)
			delete(a.outputOutcomes, id)
		} else if a.retainUnmatchedOutputs {
			a.outputOutcomes[id] = outcome
		}
	}
}

func codexProgrammaticRunningCellID(output string) string {
	const prefix = "Script running with cell ID "
	first := codexFirstNonEmptyOutputLine(output)
	if !strings.HasPrefix(first, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(first, prefix))
}

func (a *codexMCPAccumulator) applyProgrammaticOutcome(origin string, outcome codexOutputGate) {
	if origin == "" {
		return
	}
	if outcome.runningCellID != "" {
		a.runningByCell[outcome.runningCellID] = origin
	}
	if outcome.programmaticResolved {
		a.applied[origin] = outcome.programmaticApplied
		for cellID, cellOrigin := range a.runningByCell {
			if cellOrigin == origin {
				delete(a.runningByCell, cellID)
			}
		}
	}
}

func (a *codexMCPAccumulator) observeWaitCall(waitID, arguments string) {
	if waitID == "" || arguments == "" {
		return
	}
	origin := a.runningByCell[codexWaitCellID(arguments)]
	if origin == "" {
		return
	}
	a.waitOrigins[waitID] = origin
	if outcome, ok := a.outputOutcomes[waitID]; ok {
		a.applyProgrammaticOutcome(origin, outcome)
		delete(a.waitOrigins, waitID)
		delete(a.outputOutcomes, waitID)
	}
}

func (a *codexMCPAccumulator) restorePending(calls []codexPendingProgrammaticMCPCall) {
	for _, call := range calls {
		id := strings.TrimSpace(call.CallID)
		counts := normalizeMCPCounts(call.MCPCounts)
		if id == "" || call.Timestamp.IsZero() || len(counts) == 0 {
			continue
		}
		lineage := codexRolloutLineage{
			rolloutKey:       call.CodexRolloutKey,
			parentRolloutKey: call.CodexParentRolloutKey,
		}
		a.pending[id] = codexToolCountEntry(a.source, call.Model, call.Project, call.Timestamp, nil, counts, lineage, call.CodexInheritedReplay)
		if cellID := strings.TrimSpace(call.RunningCellID); cellID != "" {
			a.runningByCell[cellID] = id
		}
		for _, waitID := range call.WaitCallIDs {
			if waitID = strings.TrimSpace(waitID); waitID != "" {
				a.waitOrigins[waitID] = id
			}
		}
	}
}

func (a *codexMCPAccumulator) pendingCacheState(limit int) ([]codexPendingProgrammaticMCPCall, bool) {
	calls := make([]codexPendingProgrammaticMCPCall, 0, len(a.pending))
	for id, entry := range a.pending {
		if _, resolved := a.applied[id]; resolved {
			continue
		}
		counts := normalizeMCPCounts(entry.MCPCounts)
		if id == "" || entry.Timestamp.IsZero() || len(counts) == 0 {
			continue
		}
		call := codexPendingProgrammaticMCPCall{
			CallID:                id,
			Model:                 entry.Model,
			Project:               entry.Project,
			Timestamp:             entry.Timestamp,
			MCPCounts:             counts,
			CodexRolloutKey:       entry.CodexRolloutKey,
			CodexParentRolloutKey: entry.CodexParentRolloutKey,
			CodexInheritedReplay:  entry.CodexInheritedReplay,
		}
		for cellID, origin := range a.runningByCell {
			if origin == id {
				call.RunningCellID = cellID
				break
			}
		}
		for waitID, origin := range a.waitOrigins {
			if origin == id {
				call.WaitCallIDs = append(call.WaitCallIDs, waitID)
			}
		}
		sort.Strings(call.WaitCallIDs)
		calls = append(calls, call)
	}
	sort.Slice(calls, func(i, j int) bool {
		if calls[i].Timestamp.Equal(calls[j].Timestamp) {
			return calls[i].CallID < calls[j].CallID
		}
		return calls[i].Timestamp.Before(calls[j].Timestamp)
	})
	overflow := len(calls) > limit
	if limit <= 0 {
		return nil, len(calls) > 0
	}
	if overflow {
		calls = append([]codexPendingProgrammaticMCPCall(nil), calls[len(calls)-limit:]...)
	}
	return calls, overflow
}

func (a *codexMCPAccumulator) finalize() []TokenEntry {
	out := make([]TokenEntry, 0, len(a.pending))
	for id, entry := range a.pending {
		if a.applied[id] {
			out = append(out, entry)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].DedupKey < out[j].DedupKey
		}
		return out[i].Timestamp.Before(out[j].Timestamp)
	})
	return out
}

// `<name>/SKILL.md` with one genuinely loads/invokes that skill. Searchers and
// listers (rg/grep/find/ls/…) are deliberately absent: they reference the path
// as a pattern or filename, not a read, so they must not count as a skill read.
var codexReaderCommands = map[string]bool{
	"cat": true, "bat": true, "sed": true, "head": true, "tail": true,
	"less": true, "more": true, "nl": true, "view": true, "xxd": true,
	"od": true, "strings": true, "fold": true, "tac": true,
}

// codexSegmentSplitRE splits a shell command on pipes and statement separators
// (||, &&, |, ;, newline) so each segment is classified by its own executable.
var codexSegmentSplitRE = regexp.MustCompile(`\|\||&&|[|;\n]`)

func codexSplitCommandSegments(cmd string) []string {
	return codexSegmentSplitRE.Split(cmd, -1)
}

// codexSegmentReadsFile reports whether a command segment's leading executable
// reads file content (see codexReaderCommands), skipping leading `VAR=value`
// assignments and wrappers like sudo/command/time/env/exec/nohup.
func codexSegmentReadsFile(seg string) bool {
	for _, tok := range strings.Fields(strings.TrimSpace(seg)) {
		tok = strings.TrimLeft(tok, "({ ")
		if tok == "" {
			continue
		}
		// Leading environment assignment (FOO=bar) — not the executable.
		if i := strings.IndexByte(tok, '='); i > 0 && !strings.HasPrefix(tok, "/") && !strings.HasPrefix(tok, ".") {
			continue
		}
		switch tok {
		case "sudo", "command", "time", "exec", "nohup", "env", "\\":
			continue
		}
		base := tok
		if i := strings.LastIndexByte(base, '/'); i >= 0 {
			base = base[i+1:]
		}
		return codexReaderCommands[base]
	}
	return false
}

// codexSkillMarkerRE captures the skill name from Codex's `$skill` mention,
// which the rollout records as a Markdown link `[$<name>](…/SKILL.md)` inside
// the user message. This is the NEW-format invocation signal (skill-picker /
// `$mention`), distinct from the OLD-format exec read of `<name>/SKILL.md`.
var codexSkillMarkerRE = regexp.MustCompile(`\[\$([A-Za-z0-9_.:+-]+)\]\([^)]*?/SKILL\.md\)`)

// countCodexSkillMarkers counts `$skill` invocation markers in a Codex user
// message (response_item payload type=="message", role=="user"). Each distinct
// skill is counted once per record; the duplicate event_msg (type=="user_message")
// that mirrors the same turn is intentionally NOT read here, so one invocation is
// not double-counted. The developer-message catalog (role=="developer") is also
// skipped. Returns nil when the record carries no marker.
func countCodexSkillMarkers(obj map[string]interface{}) map[string]int {
	payload, _ := obj["payload"].(map[string]interface{})
	if payload == nil {
		return nil
	}
	if pType, _ := payload["type"].(string); pType != "message" {
		return nil
	}
	if role, _ := payload["role"].(string); role != "user" {
		return nil
	}
	text := codexMessageText(payload["content"])
	if text == "" || !strings.Contains(text, "/SKILL.md") {
		return nil
	}
	var counts map[string]int
	for _, m := range codexSkillMarkerRE.FindAllStringSubmatch(text, -1) {
		if len(m) < 2 {
			continue
		}
		skill := normalizeSkillName(m[1])
		if skill == "" {
			continue
		}
		if counts == nil {
			counts = make(map[string]int)
		}
		if _, seen := counts[skill]; !seen {
			counts[skill] = 1
		}
	}
	return counts
}

// codexMessageText flattens a Codex message payload's content into text. content
// is typically a list of {type, text|input_text} parts; a bare string is also
// honored.
func codexMessageText(v interface{}) string {
	switch c := v.(type) {
	case string:
		return c
	case []interface{}:
		var parts []string
		for _, item := range c {
			m, _ := item.(map[string]interface{})
			if m == nil {
				continue
			}
			if t, ok := m["text"].(string); ok && t != "" {
				parts = append(parts, t)
			} else if t, ok := m["input_text"].(string); ok && t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// codexIsExecLikeFunction reports whether a Codex function_call name denotes a
// shell/exec command (which can read a SKILL.md). apply_patch / write / edit
// shapes are excluded — authoring a skill file is not invoking it.
func codexIsExecLikeFunction(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	if strings.Contains(lower, "apply_patch") || strings.Contains(lower, "patch") ||
		strings.Contains(lower, "write") || strings.Contains(lower, "edit") {
		return false
	}
	return strings.Contains(lower, "exec") || strings.Contains(lower, "command") || strings.Contains(lower, "shell")
}

// codexCommandText extracts the shell command string from a Codex function_call
// `arguments` value, which is a JSON-encoded string. It supports the current
// exec_command shape ({"cmd": "..."}) and the classic shell shape
// ({"command": "..."} or {"command": ["sh","-c","..."]}).
func codexCommandText(arguments interface{}) string {
	raw, _ := arguments.(string)
	if raw == "" {
		return ""
	}
	var args map[string]interface{}
	if json.Unmarshal([]byte(raw), &args) != nil {
		return ""
	}
	if cmd, ok := args["cmd"].(string); ok && cmd != "" {
		return cmd
	}
	switch c := args["command"].(type) {
	case string:
		return c
	case []interface{}:
		parts := make([]string, 0, len(c))
		for _, item := range c {
			if s, ok := item.(string); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " ")
	}
	return ""
}
