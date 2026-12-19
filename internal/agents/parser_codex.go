package agents

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Codex CLI rollout log parser.

func ParseCodexDirsWithOptions(codexConfigDirs []string, opts scanOptions) (*ParseResult, error) {
	if len(codexConfigDirs) == 0 {
		codexConfigDirs = parseCodexDirs()
	}
	return parseCodexLikeDirsWithOptions("codex", codexConfigDirs, opts)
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

// readCodexRolloutLineage reads only through the first session_meta. Codex
// Desktop stores the stable rollout id in payload.id; payload.session_id is a
// different field and must never participate in lineage identity.
func readCodexRolloutLineage(path string, configHomes []string) codexRolloutLineage {
	configHome := codexConfigHomeForPath(configHomes, path)
	if configHome == "" {
		return codexRolloutLineage{}
	}

	var lineage codexRolloutLineage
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
			lineage.hasParentReference = true
		}
		if len(uniqueParents) > 1 {
			logf("  %-14s lineage replay disabled: path=%s conflicting parents parent_thread_id=%q forked_from_id=%q source.subagent.thread_spawn.parent_thread_id=%q", "codex", path, parentThreadID, forkedFromID, spawnedParentID)
			return false
		}

		parentID := parentThreadID
		if parentID == "" {
			parentID = forkedFromID
		}
		if parentID == "" {
			parentID = spawnedParentID
		}
		lineage = codexRolloutLineage{
			rolloutKey:         rolloutKey,
			parentRolloutKey:   codexRolloutKey(configHome, parentID),
			hasParentReference: lineage.hasParentReference,
		}
		return false
	})
	return lineage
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
					ParseStream: func(ctx context.Context, sink fullReportFileSink) (json.RawMessage, error) {
						return parseCodexFileToSink(ctx, path, source, homes, sink)
					},
					ParseAppend: func(offset int64, state json.RawMessage) (*ParseResult, error) {
						return parseCodexFileFrom(path, offset, state, source, homes)
					},
				}
				files = append(files, file)
			}
		}
	}

	result, err := parseSourceFilesWithCache(source, files, opts)
	if result != nil {
		if source == "codex" {
			result.Entries = dedupeCodexInheritedReplay(result.Entries)
		}
		result.Entries = dedupeTokenEntriesByKey(result.Entries)
	}
	return result, err
}

func codexSessionDirs(codexHome string) []string {
	return []string{
		filepath.Join(codexHome, "sessions"),
		filepath.Join(codexHome, "archived_sessions"),
	}
}

func codexFunctionKind(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "exec") || strings.Contains(lower, "command") || strings.Contains(lower, "shell"):
		return "command"
	case strings.Contains(lower, "apply_patch") || strings.Contains(lower, "write") || strings.Contains(lower, "edit"):
		return "file_write"
	case strings.Contains(lower, "browser") || strings.Contains(lower, "click") || strings.Contains(lower, "open"):
		return "browser"
	default:
		return "tool_call"
	}
}

func codexFunctionStartsAutonomy(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch lower {
	case "request_user_input", "functions.request_user_input",
		"update_plan", "functions.update_plan",
		"create_goal", "functions.create_goal",
		"update_goal", "functions.update_goal",
		"get_goal", "functions.get_goal":
		return false
	default:
		return true
	}
}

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

func (a *codexMCPAccumulator) unmatchedAppliedOutputCallIDs() map[string]struct{} {
	var ids map[string]struct{}
	for id, outcome := range a.outputOutcomes {
		if !outcome.programmaticApplied {
			continue
		}
		if _, matched := a.pending[id]; matched {
			continue
		}
		if ids == nil {
			ids = map[string]struct{}{}
		}
		ids[id] = struct{}{}
	}
	return ids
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

type codexProgrammaticJSScope struct {
	name          string
	parent        int
	iifeEligible  bool
	iife          bool
	expressionEnd int
	toolUses      map[string]int
	calls         map[string]int
}

type codexProgrammaticJSFrame struct {
	scope      int
	function   bool
	objectPath string
}

type codexProgrammaticJSFunctionBlock struct {
	name         string
	propertyName string
	ok           bool
	iifeEligible bool
	eager        bool
}

func codexProgrammaticMCPToolUses(input string) map[string]int {
	if !strings.Contains(input, "tools.mcp__") {
		return nil
	}
	return codexProgrammaticUses(input, func(name string, _ []codexJSToken) map[string]int {
		if server := mcpServerFromToolUseName(name); server != "" {
			return map[string]int{server: 1}
		}
		return nil
	})
}

// Accept a literal cmd property of the actual exec_command options object.
// Nested metadata, arbitrary JS strings and commands assembled at runtime
// are not evidence of a specific file read.
func codexSkillCommandUses(name string, args []codexJSToken) map[string]int {
	if name != "exec_command" || len(args) < 5 || args[0].text != "{" {
		return nil
	}
	depth := 0
	for i, t := range args {
		switch t.text {
		case "{", "(", "[":
			depth++
		case "}", ")", "]":
			depth--
		}
		if depth != 1 || i+3 >= len(args) || (t.text != "cmd" && t.stringValue != "cmd" && t.text != "'cmd'") || args[i+1].text != ":" {
			continue
		}
		v := args[i+2]
		if v.kind != codexJSTokenString || (args[i+3].text != "," && args[i+3].text != "}") {
			return nil
		}
		cmd := v.stringValue
		if !v.stringOK {
			if len(v.text) < 2 || v.text[0] != '\'' || v.text[len(v.text)-1] != '\'' {
				return nil
			}
			cmd = strings.ReplaceAll(v.text[1:len(v.text)-1], "\\'", "'")
		}
		return codexSkillCommandCounts(cmd)
	}
	return nil
}

// Both MCP and Skill extraction must skip comments, quoted examples and
// functions that are defined but never called.
func codexProgrammaticUses(input string, resolve func(string, []codexJSToken) map[string]int) map[string]int {
	tokens := tokenizeCodexProgrammaticJS(input)
	scopes := []codexProgrammaticJSScope{{parent: -1, expressionEnd: -1}}
	frames := make([]codexProgrammaticJSFrame, 0, 8)
	currentScope := 0

	for i := 0; i < len(tokens); i++ {
		for currentScope != 0 && scopes[currentScope].expressionEnd >= 0 && i > scopes[currentScope].expressionEnd {
			currentScope = scopes[currentScope].parent
		}
		token := tokens[i]
		if token.text == "=" && i+2 < len(tokens) && tokens[i+1].text == ">" && tokens[i+2].text != "{" {
			end := codexProgrammaticArrowExpressionEnd(tokens, i+2)
			name := codexProgrammaticAssignedArrowName(tokens, i)
			if name == "" {
				name = codexProgrammaticObjectCallableName(frames, codexProgrammaticArrowPropertyName(tokens, i))
			}
			scopes = append(scopes, codexProgrammaticJSScope{
				name:          name,
				parent:        currentScope,
				iifeEligible:  true,
				iife:          codexProgrammaticFunctionImmediatelyInvoked(tokens, end) || codexProgrammaticEagerCallback(tokens, i),
				expressionEnd: end,
			})
			currentScope = len(scopes) - 1
			continue
		}
		if token.kind == codexJSTokenPunct {
			switch token.text {
			case "{":
				block := codexProgrammaticFunctionBlock(tokens, i)
				if block.ok {
					name := block.name
					if name == "" {
						name = codexProgrammaticObjectCallableName(frames, block.propertyName)
					}
					scopes = append(scopes, codexProgrammaticJSScope{
						name:          name,
						parent:        currentScope,
						iifeEligible:  block.iifeEligible,
						iife:          block.eager,
						expressionEnd: -1,
					})
					currentScope = len(scopes) - 1
					frames = append(frames, codexProgrammaticJSFrame{scope: currentScope, function: true})
				} else {
					frames = append(frames, codexProgrammaticJSFrame{
						scope:      currentScope,
						objectPath: codexProgrammaticObjectBlockPath(tokens, i, frames),
					})
				}
				continue
			case "}":
				if len(frames) == 0 {
					continue
				}
				frame := frames[len(frames)-1]
				frames = frames[:len(frames)-1]
				if frame.function && scopes[frame.scope].iifeEligible {
					scopes[frame.scope].iife = codexProgrammaticFunctionImmediatelyInvoked(tokens, i) || scopes[frame.scope].iife
				}
				if frame.function {
					currentScope = scopes[frame.scope].parent
				} else {
					currentScope = frame.scope
				}
				continue
			}
		}

		if callName := codexProgrammaticDirectCallName(tokens, i); callName != "" {
			if scopes[currentScope].calls == nil {
				scopes[currentScope].calls = map[string]int{}
			}
			scopes[currentScope].calls[callName]++
		}

		if token.text != "tools" || i+3 >= len(tokens) || tokens[i+1].text != "." || tokens[i+3].text != "(" {
			continue
		}
		end := codexProgrammaticCallEnd(tokens, i+3)
		if end < 0 {
			continue
		}
		for key, count := range resolve(tokens[i+2].text, tokens[i+4:end]) {
			if scopes[currentScope].toolUses == nil {
				scopes[currentScope].toolUses = map[string]int{}
			}
			scopes[currentScope].toolUses[key] += count
		}
	}

	active := make([]bool, len(scopes))
	active[0] = true
	functionsByName := map[string]int{}
	ambiguousNames := map[string]bool{}
	for i := 1; i < len(scopes); i++ {
		if scopes[i].name == "" {
			continue
		}
		if _, exists := functionsByName[scopes[i].name]; exists {
			ambiguousNames[scopes[i].name] = true
			continue
		}
		functionsByName[scopes[i].name] = i
	}
	for changed := true; changed; {
		changed = false
		for i := range scopes {
			if i > 0 && !active[i] && scopes[i].iife && active[scopes[i].parent] {
				active[i] = true
				changed = true
			}
			if !active[i] {
				continue
			}
			for name := range scopes[i].calls {
				target, exists := functionsByName[name]
				if !exists || ambiguousNames[name] || active[target] || !active[scopes[target].parent] {
					continue
				}
				active[target] = true
				changed = true
			}
		}
	}

	iifeChildren := make(map[int][]int)
	for i := 1; i < len(scopes); i++ {
		if scopes[i].iife && active[i] {
			iifeChildren[scopes[i].parent] = append(iifeChildren[scopes[i].parent], i)
		}
	}
	var counts map[string]int
	visiting := make(map[int]bool)
	var visit func(int, int)
	visit = func(scope, executions int) {
		if executions <= 0 || visiting[scope] {
			return
		}
		visiting[scope] = true
		for server, count := range scopes[scope].toolUses {
			if counts == nil {
				counts = map[string]int{}
			}
			counts[server] += count * executions
		}
		for _, child := range iifeChildren[scope] {
			visit(child, executions)
		}
		for name, callCount := range scopes[scope].calls {
			target, exists := functionsByName[name]
			if !exists || ambiguousNames[name] || !active[target] || !active[scopes[target].parent] {
				continue
			}
			visit(target, executions*callCount)
		}
		delete(visiting, scope)
	}
	visit(0, 1)
	return counts
}

func codexProgrammaticFunctionBlock(tokens []codexJSToken, openBrace int) codexProgrammaticJSFunctionBlock {
	if openBrace <= 0 || openBrace >= len(tokens) || tokens[openBrace].text != "{" {
		return codexProgrammaticJSFunctionBlock{}
	}
	previous := openBrace - 1
	if previous >= 1 && tokens[previous-1].text == "=" && tokens[previous].text == ">" {
		return codexProgrammaticJSFunctionBlock{
			name:         codexProgrammaticAssignedArrowName(tokens, previous-1),
			propertyName: codexProgrammaticArrowPropertyName(tokens, previous-1),
			ok:           true,
			iifeEligible: true,
			eager:        codexProgrammaticEagerCallback(tokens, previous-1),
		}
	}
	if tokens[previous].text != ")" {
		return codexProgrammaticJSFunctionBlock{}
	}
	openParen := codexProgrammaticMatchingOpen(tokens, previous, "(", ")")
	if openParen < 0 {
		return codexProgrammaticJSFunctionBlock{}
	}
	beforeParen := openParen - 1
	if beforeParen >= 0 && codexProgrammaticControlBlockKeyword(tokens[beforeParen].text) {
		return codexProgrammaticJSFunctionBlock{}
	}
	if beforeParen >= 1 && tokens[beforeParen].text == "await" && tokens[beforeParen-1].text == "for" {
		return codexProgrammaticJSFunctionBlock{}
	}

	functionIndex := -1
	for i := beforeParen; i >= 0 && i >= beforeParen-4; i-- {
		if tokens[i].text == "function" {
			functionIndex = i
			break
		}
		if tokens[i].text == ";" || tokens[i].text == "{" || tokens[i].text == "}" {
			break
		}
	}
	if functionIndex >= 0 {
		propertyName := codexProgrammaticFunctionPropertyName(tokens, functionIndex)
		name := codexProgrammaticAssignedFunctionName(tokens, functionIndex)
		if name == "" && propertyName == "" {
			for i := functionIndex + 1; i < openParen; i++ {
				if tokens[i].kind == codexJSTokenIdentifier && tokens[i].text != "async" {
					name = tokens[i].text
					break
				}
			}
		}
		return codexProgrammaticJSFunctionBlock{
			name:         name,
			propertyName: propertyName,
			ok:           true,
			iifeEligible: codexProgrammaticFunctionExpressionContext(tokens, functionIndex),
			eager:        codexProgrammaticEagerCallback(tokens, functionIndex),
		}
	}

	if beforeParen >= 0 && tokens[beforeParen].kind == codexJSTokenIdentifier {
		return codexProgrammaticJSFunctionBlock{propertyName: tokens[beforeParen].text, ok: true}
	}
	return codexProgrammaticJSFunctionBlock{}
}

func codexProgrammaticFunctionExpressionContext(tokens []codexJSToken, functionIndex int) bool {
	start := functionIndex
	if start > 0 && tokens[start-1].text == "async" {
		start--
	}
	if start == 0 {
		return false
	}
	switch tokens[start-1].text {
	case "(", "[", "=", ":", ",", "return":
		return true
	default:
		return false
	}
}

func codexProgrammaticAssignedFunctionName(tokens []codexJSToken, before int) string {
	cursor := before - 1
	if cursor >= 0 && tokens[cursor].text == "async" {
		cursor--
	}
	if cursor >= 1 && tokens[cursor].text == "=" && tokens[cursor-1].kind == codexJSTokenIdentifier {
		return tokens[cursor-1].text
	}
	return ""
}

func codexProgrammaticAssignedArrowName(tokens []codexJSToken, arrowEqual int) string {
	cursor := arrowEqual - 1
	if cursor >= 0 && tokens[cursor].text == ")" {
		cursor = codexProgrammaticMatchingOpen(tokens, cursor, "(", ")") - 1
	} else if cursor >= 0 && tokens[cursor].kind == codexJSTokenIdentifier {
		cursor--
	} else {
		return ""
	}
	if cursor >= 0 && tokens[cursor].text == "async" {
		cursor--
	}
	if cursor >= 1 && tokens[cursor].text == "=" && tokens[cursor-1].kind == codexJSTokenIdentifier {
		return tokens[cursor-1].text
	}
	return ""
}

func codexProgrammaticArrowPropertyName(tokens []codexJSToken, arrowEqual int) string {
	cursor := arrowEqual - 1
	if cursor >= 0 && tokens[cursor].text == ")" {
		cursor = codexProgrammaticMatchingOpen(tokens, cursor, "(", ")") - 1
	} else if cursor >= 0 && tokens[cursor].kind == codexJSTokenIdentifier {
		cursor--
	} else {
		return ""
	}
	if cursor >= 0 && tokens[cursor].text == "async" {
		cursor--
	}
	if cursor >= 1 && tokens[cursor].text == ":" && tokens[cursor-1].kind == codexJSTokenIdentifier {
		return tokens[cursor-1].text
	}
	return ""
}

func codexProgrammaticFunctionPropertyName(tokens []codexJSToken, functionIndex int) string {
	cursor := functionIndex - 1
	if cursor >= 0 && tokens[cursor].text == "async" {
		cursor--
	}
	if cursor >= 1 && tokens[cursor].text == ":" && tokens[cursor-1].kind == codexJSTokenIdentifier {
		return tokens[cursor-1].text
	}
	return ""
}

func codexProgrammaticObjectCallableName(frames []codexProgrammaticJSFrame, property string) string {
	if property == "" {
		return ""
	}
	for i := len(frames) - 1; i >= 0; i-- {
		if frames[i].objectPath != "" {
			return frames[i].objectPath + "." + property
		}
	}
	return ""
}

func codexProgrammaticObjectBlockPath(tokens []codexJSToken, openBrace int, frames []codexProgrammaticJSFrame) string {
	if openBrace >= 2 && tokens[openBrace-1].text == "=" && tokens[openBrace-2].kind == codexJSTokenIdentifier {
		return tokens[openBrace-2].text
	}
	if openBrace >= 2 && tokens[openBrace-1].text == ":" && tokens[openBrace-2].kind == codexJSTokenIdentifier {
		return codexProgrammaticObjectCallableName(frames, tokens[openBrace-2].text)
	}
	return ""
}

func codexProgrammaticArrowExpressionEnd(tokens []codexJSToken, start int) int {
	parenDepth := 0
	bracketDepth := 0
	braceDepth := 0
	for i := start; i < len(tokens); i++ {
		switch tokens[i].text {
		case "(":
			parenDepth++
		case ")":
			if parenDepth == 0 {
				return i - 1
			}
			parenDepth--
		case "[":
			bracketDepth++
		case "]":
			if bracketDepth == 0 {
				return i - 1
			}
			bracketDepth--
		case "{":
			braceDepth++
		case "}":
			if braceDepth == 0 {
				return i - 1
			}
			braceDepth--
		case ",", ";":
			if parenDepth == 0 && bracketDepth == 0 && braceDepth == 0 {
				return i - 1
			}
		}
	}
	return len(tokens) - 1
}

func codexProgrammaticControlBlockKeyword(token string) bool {
	switch token {
	case "if", "for", "while", "switch", "catch", "with":
		return true
	default:
		return false
	}
}

func codexProgrammaticMatchingOpen(tokens []codexJSToken, close int, openToken, closeToken string) int {
	depth := 0
	for i := close; i >= 0; i-- {
		switch tokens[i].text {
		case closeToken:
			depth++
		case openToken:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func codexProgrammaticMatchingClose(tokens []codexJSToken, open int, openToken, closeToken string) int {
	depth := 0
	for i := open; i < len(tokens); i++ {
		switch tokens[i].text {
		case openToken:
			depth++
		case closeToken:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func codexProgrammaticDirectCallName(tokens []codexJSToken, i int) string {
	if i < 0 || i+1 >= len(tokens) || tokens[i].kind != codexJSTokenIdentifier || tokens[i+1].text != "(" {
		return ""
	}
	name := tokens[i].text
	if i > 0 && tokens[i-1].text == "." {
		parts := []string{name}
		for cursor := i - 2; cursor >= 0 && tokens[cursor].kind == codexJSTokenIdentifier; cursor -= 2 {
			parts = append(parts, tokens[cursor].text)
			if cursor < 2 || tokens[cursor-1].text != "." {
				break
			}
		}
		slices.Reverse(parts)
		name = strings.Join(parts, ".")
	} else if i > 0 && tokens[i-1].text == "function" {
		return ""
	}
	closeParen := codexProgrammaticMatchingClose(tokens, i+1, "(", ")")
	if closeParen >= 0 && closeParen+1 < len(tokens) && tokens[closeParen+1].text == "{" {
		if codexProgrammaticFunctionBlock(tokens, closeParen+1).ok {
			return ""
		}
	}
	return name
}

func codexProgrammaticFunctionImmediatelyInvoked(tokens []codexJSToken, closeBrace int) bool {
	for i := closeBrace + 1; i < len(tokens); i++ {
		if tokens[i].text == ")" {
			continue
		}
		return tokens[i].text == "("
	}
	return false
}

func codexProgrammaticEagerCallback(tokens []codexJSToken, functionToken int) bool {
	cursor := functionToken - 1
	if functionToken >= 0 && functionToken < len(tokens) && tokens[functionToken].text == "=" {
		if cursor >= 0 && tokens[cursor].text == ")" {
			cursor = codexProgrammaticMatchingOpen(tokens, cursor, "(", ")") - 1
		} else if cursor >= 0 && tokens[cursor].kind == codexJSTokenIdentifier {
			cursor--
		} else {
			return false
		}
	}
	if cursor >= 0 && tokens[cursor].text == "async" {
		cursor--
	}
	if cursor < 2 || tokens[cursor].text != "(" || tokens[cursor-1].kind != codexJSTokenIdentifier || tokens[cursor-2].text != "." {
		return false
	}
	switch tokens[cursor-1].text {
	case "map", "flatMap", "forEach", "filter", "some", "every", "find", "findIndex", "findLast", "findLastIndex", "reduce", "reduceRight", "sort":
		return true
	default:
		return false
	}
}

func codexProgrammaticCallEnd(tokens []codexJSToken, open int) int {
	if open < 0 || open >= len(tokens) || tokens[open].text != "(" {
		return -1
	}
	depth := 0
	for i := open; i < len(tokens); i++ {
		switch tokens[i].text {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// codexReaderCommands are shell tools that read file CONTENT, so reading a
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
	SessionProject                 string                            `json:"sessionProject,omitempty"`
	TurnContextModel               string                            `json:"turnContextModel,omitempty"`
	SessionSkills                  []string                          `json:"sessionSkills,omitempty"`
	NonAutonomyCallIDs             []string                          `json:"nonAutonomyCallIDs,omitempty"`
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

type codexRecentMCPDeltaOptions struct {
	TailOffset            int64
	TailEnd               int64
	SkipTailPartialLine   bool
	BoundaryOffset        int64
	BoundaryRecoveryBytes int64
	State                 json.RawMessage
	Source                string
}

type codexRecentMCPDeltaResult struct {
	Entries      []TokenEntry
	ScannedBytes int64
}

func parseCodexRecentMCPDelta(path string, opts codexRecentMCPDeltaOptions) (codexRecentMCPDeltaResult, error) {
	source := strings.TrimSpace(opts.Source)
	if source == "" {
		source = "codex"
	}
	sessionProject := "unknown"
	turnContextModel := "unknown"
	seenFirstTurnContext := false
	var cached codexParseCacheState
	if len(opts.State) > 0 {
		if json.Unmarshal(opts.State, &cached) == nil {
			if cached.PendingProgrammaticMCPOverflow {
				return codexRecentMCPDeltaResult{}, errCodexPendingMCPStateOverflow
			}
			if cached.SessionProject != "" {
				sessionProject = cached.SessionProject
			}
			if cached.TurnContextModel != "" {
				turnContextModel = cached.TurnContextModel
			}
			if source == "codex" {
				seenFirstTurnContext = cached.CodexSeenFirstTurnContext
			}
		}
	}

	var entries []TokenEntry
	mcpAcc := newCodexMCPAccumulator(source, true)
	mcpAcc.restorePending(cached.PendingProgrammaticMCPCalls)
	tailCallIDs := map[string]struct{}{}
	tailScanned, err := forEachPlainJSONLLineRange(path, opts.TailOffset, opts.TailEnd, opts.SkipTailPartialLine, func(line []byte) bool {
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return true
		}
		msgType, _ := obj["type"].(string)
		payload, _ := obj["payload"].(map[string]interface{})
		if msgType == "response_item" {
			switch payloadType, _ := payload["type"].(string); payloadType {
			case "custom_tool_call", "function_call":
				if id := codexCallID(payload); id != "" {
					tailCallIDs[id] = struct{}{}
				}
			}
		}
		if msgType == "session_meta" {
			if cwd, ok := payload["cwd"].(string); ok {
				sessionProject = filepath.Base(cwd)
			}
		}
		if msgType == "turn_context" {
			seenFirstTurnContext = true
			if m, ok := payload["model"].(string); ok && strings.TrimSpace(m) != "" {
				turnContextModel = strings.TrimSpace(m)
			}
		}
		tsStr, _ := obj["timestamp"].(string)
		if tsStr == "" {
			return true
		}
		ts, err := time.Parse(time.RFC3339Nano, tsStr)
		if err != nil {
			return true
		}
		counts := countCodexMCPToolUses(obj)
		if len(counts) > 0 {
			entries = append(entries, codexToolCountEntry(source, turnContextModel, sessionProject, ts, nil, counts, codexRolloutLineage{}, false))
		}
		if msgType == "response_item" {
			mcpAcc.observe(payload, turnContextModel, sessionProject, ts, codexRolloutLineage{}, false)
		}
		return true
	})
	if err != nil {
		return codexRecentMCPDeltaResult{}, err
	}
	entries = append(entries, mcpAcc.finalize()...)
	unmatchedOutputIDs := mcpAcc.unmatchedAppliedOutputCallIDs()
	for id := range tailCallIDs {
		delete(unmatchedOutputIDs, id)
	}
	boundaryScanned := int64(0)
	if opts.BoundaryOffset > 0 && opts.BoundaryRecoveryBytes > 0 && len(unmatchedOutputIDs) > 0 {
		boundaryStart := opts.BoundaryOffset - opts.BoundaryRecoveryBytes
		if boundaryStart < 0 {
			boundaryStart = 0
		}
		recovered, scanned, err := recoverCodexProgrammaticMCPCallsInRange(path, source, unmatchedOutputIDs, boundaryStart, opts.BoundaryOffset, turnContextModel, sessionProject, seenFirstTurnContext)
		if err != nil {
			return codexRecentMCPDeltaResult{}, err
		}
		boundaryScanned = scanned
		entries = append(entries, recovered...)
	}
	if turnContextModel != "" && !isUnknownModel(turnContextModel) && seenFirstTurnContext {
		for i := range entries {
			if isUnknownModel(entries[i].Model) {
				entries[i].Model = turnContextModel
			}
		}
	}
	pendingMCPCalls, pendingMCPOverflow := mcpAcc.pendingCacheState(codexPendingProgrammaticMCPCallCacheLimit)
	if pendingMCPOverflow {
		return codexRecentMCPDeltaResult{}, errCodexPendingMCPStateOverflow
	}
	if codexPendingMCPStateIntroducesUnpersisted(cached.PendingProgrammaticMCPCalls, pendingMCPCalls) {
		return codexRecentMCPDeltaResult{}, errCodexPendingMCPStateUnpersisted
	}
	return codexRecentMCPDeltaResult{
		Entries:      entries,
		ScannedBytes: tailScanned + boundaryScanned,
	}, nil
}

func codexPendingMCPStateIntroducesUnpersisted(cached, current []codexPendingProgrammaticMCPCall) bool {
	byID := make(map[string]codexPendingProgrammaticMCPCall, len(cached))
	for _, call := range cached {
		byID[call.CallID] = call
	}
	for _, call := range current {
		previous, ok := byID[call.CallID]
		if !ok || previous.RunningCellID != call.RunningCellID || !slices.Equal(previous.WaitCallIDs, call.WaitCallIDs) {
			return true
		}
	}
	return false
}

func recoverCodexProgrammaticMCPCallsInRange(path, source string, outputCallIDs map[string]struct{}, start, end int64, fallbackModel, fallbackProject string, fallbackSeenFirstTurnContext bool) ([]TokenEntry, int64, error) {
	if len(outputCallIDs) == 0 {
		return nil, 0, nil
	}
	sessionProject := strings.TrimSpace(fallbackProject)
	if sessionProject == "" {
		sessionProject = "unknown"
	}
	turnContextModel := strings.TrimSpace(fallbackModel)
	if turnContextModel == "" {
		turnContextModel = "unknown"
	}
	seenFirstTurnContext := fallbackSeenFirstTurnContext
	execEntries := make(map[string]TokenEntry, len(outputCallIDs))
	runningOriginByCell := map[string]string{}
	waitCellByID := map[string]string{}
	scanned, err := forEachPlainJSONLLineRange(path, start, end, start > 0, func(line []byte) bool {
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
			return true
		}
		msgType, _ := obj["type"].(string)
		payload, _ := obj["payload"].(map[string]interface{})
		switch msgType {
		case "session_meta":
			if cwd, ok := payload["cwd"].(string); ok {
				sessionProject = filepath.Base(cwd)
			}
		case "turn_context":
			seenFirstTurnContext = true
			if model, ok := payload["model"].(string); ok && strings.TrimSpace(model) != "" {
				turnContextModel = strings.TrimSpace(model)
			}
		case "response_item":
			payloadType, _ := payload["type"].(string)
			id := codexCallID(payload)
			if id == "" {
				return true
			}
			switch payloadType {
			case "custom_tool_call":
				if strings.TrimSpace(stringValue(payload["name"])) != "exec" {
					return true
				}
				counts := codexProgrammaticMCPToolUses(stringValue(payload["input"]))
				if len(counts) == 0 {
					return true
				}
				ts, err := time.Parse(time.RFC3339Nano, stringValue(obj["timestamp"]))
				if err == nil {
					execEntries[id] = codexToolCountEntry(source, turnContextModel, sessionProject, ts, nil, counts, codexRolloutLineage{}, false)
				}
			case "function_call":
				if strings.TrimSpace(stringValue(payload["name"])) != "wait" {
					return true
				}
				if cellID := codexWaitCellID(stringValue(payload["arguments"])); cellID != "" {
					waitCellByID[id] = cellID
				}
			case "custom_tool_call_output", "function_call_output":
				if cellID := codexProgrammaticRunningCellID(codexOutputString(payload)); cellID != "" {
					runningOriginByCell[cellID] = id
				}
			}
		}
		return true
	})
	if err != nil {
		return nil, scanned, err
	}
	entries := make([]TokenEntry, 0, len(outputCallIDs))
	seenEntryKeys := map[string]struct{}{}
	appendRecovered := func(entry TokenEntry) {
		if entry.DedupKey == "" {
			entry.DedupKey = contentDedupKey(entry.Source, entry.Timestamp, entry.Model, 0, 0, 0, 0, "tool-count-only", skillCountsFingerprint(entry.SkillCounts), mcpCountsFingerprint(entry.MCPCounts))
		}
		if _, exists := seenEntryKeys[entry.DedupKey]; exists {
			return
		}
		seenEntryKeys[entry.DedupKey] = struct{}{}
		entries = append(entries, entry)
	}
	for outputID := range outputCallIDs {
		if entry, ok := execEntries[outputID]; ok {
			appendRecovered(entry)
			continue
		}
		cellID := waitCellByID[outputID]
		if cellID == "" {
			continue
		}
		if originID := runningOriginByCell[cellID]; originID != "" {
			if entry, ok := execEntries[originID]; ok {
				appendRecovered(entry)
			}
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Timestamp.Equal(entries[j].Timestamp) {
			return entries[i].DedupKey < entries[j].DedupKey
		}
		return entries[i].Timestamp.Before(entries[j].Timestamp)
	})
	if turnContextModel != "" && !isUnknownModel(turnContextModel) && seenFirstTurnContext {
		for i := range entries {
			if isUnknownModel(entries[i].Model) {
				entries[i].Model = turnContextModel
			}
		}
	}
	return entries, scanned, nil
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
	return parseCodexFileFromWithSink(context.Background(), path, offset, state, source, providerHomes, nil)
}

func parseCodexFileToSink(ctx context.Context, path, source string, providerHomes []string, sink fullReportFileSink) (json.RawMessage, error) {
	result, err := parseCodexFileFromWithSink(ctx, path, 0, nil, source, providerHomes, sink)
	if result == nil {
		return nil, err
	}
	return result.CacheState, err
}

func parseCodexFileFromWithSink(ctx context.Context, path string, offset int64, state json.RawMessage, source string, providerHomes []string, sink fullReportFileSink) (*ParseResult, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		source = "codex"
	}
	var entries []TokenEntry
	var events []SessionEvent
	var editLines []EditLineEntry
	var emitErr error
	emitEntry := func(entry TokenEntry) {
		if emitErr != nil {
			return
		}
		if sink != nil {
			emitErr = sink.AddEntry(entry)
			return
		}
		entries = append(entries, entry)
	}
	emitEvent := func(event SessionEvent) {
		if emitErr != nil {
			return
		}
		if sink != nil {
			emitErr = sink.AddEvent(event)
			return
		}
		events = append(events, event)
	}
	emitEditLines := func(edits []EditLineEntry) {
		if emitErr != nil || len(edits) == 0 {
			return
		}
		if sink == nil {
			editLines = append(editLines, edits...)
			return
		}
		for _, edit := range edits {
			if emitErr = sink.AddEditLine(edit); emitErr != nil {
				return
			}
		}
	}
	sessionProject := "unknown"
	turnContextModel := "unknown"
	var sessionSkills []string
	nonAutonomyCallIDs := map[string]bool{}
	var rolloutLineage codexRolloutLineage
	seenFirstTurnContext := false
	var prevTotal codexLikeUsageTotals
	hasPrevTotal := false
	if source == "codex" {
		rolloutLineage = readCodexRolloutLineage(path, providerHomes)
	}
	editAcc := newCodexEditAccumulator(source)
	mcpAcc := newCodexMCPAccumulator(source, false)
	if offset > 0 && len(state) > 0 {
		var cached codexParseCacheState
		if json.Unmarshal(state, &cached) == nil {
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
			for _, callID := range cached.NonAutonomyCallIDs {
				if callID != "" {
					nonAutonomyCallIDs[callID] = true
				}
			}
			if source == "codex" {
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
		if emitErr != nil {
			return
		}
		var obj map[string]interface{}
		if json.Unmarshal(line, &obj) != nil {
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
		if source == "codex" && msgType == "turn_context" {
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
		inheritedReplay := source == "codex" && rolloutLineage.parentRolloutKey != "" && !seenFirstTurnContext
		if len(recordSkillCounts) > 0 || len(recordMCPCounts) > 0 {
			emitEntry(codexToolCountEntry(source, turnContextModel, sessionProject, ts, recordSkillCounts, recordMCPCounts, rolloutLineage, inheritedReplay))
		}

		payload, _ := obj["payload"].(map[string]interface{})
		payloadType, _ := payload["type"].(string)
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
		kind := "message"
		handoffEligible := false
		autonomousActivity := role == "assistant"
		if msgType == "response_item" {
			// Real AI-authored edit lines: apply_patch calls + their outputs.
			editAcc.observe(payload, turnContextModel, sessionProject, ts)
			mcpAcc.observe(payload, turnContextModel, sessionProject, ts, rolloutLineage, inheritedReplay)
			if payloadType == "function_call" || payloadType == "function_call_output" || strings.Contains(payloadType, "tool") {
				name, _ := payload["name"].(string)
				kind = codexFunctionKind(name)
				callID, _ := payload["call_id"].(string)
				if callID == "" {
					callID, _ = payload["id"].(string)
				}
				if payloadType == "function_call" && !codexFunctionStartsAutonomy(name) {
					if callID != "" {
						nonAutonomyCallIDs[callID] = true
					}
				} else if callID == "" || !nonAutonomyCallIDs[callID] {
					handoffEligible = true
					autonomousActivity = true
				}
			}
		}
		emitEvent(SessionEvent{
			SessionID:          path,
			Source:             source,
			Project:            sessionProject,
			Skills:             sessionSkills,
			Timestamp:          ts,
			Role:               role,
			Synthetic:          msgType == "session_meta",
			Kind:               kind,
			HandoffEligible:    handoffEligible,
			AutonomousActivity: autonomousActivity,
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
			source, model,
			normalizedInput, normalizedOutput, cachedInput, cacheCreationInput, reasoningOutput,
			totalInput, totalOutput, totalCached, totalCacheCreation, totalReasoning, totalTokens, lastTotalTokens,
		)
		var replayFingerprint string
		if source == "codex" && hasTotalSnapshot && replayTotalsComplete {
			replayFingerprint = codexReplayFingerprint(
				normalizedInput, normalizedOutput, cachedInput, cacheCreationInput, reasoningOutput,
				totalInput, totalOutput, totalCached, totalCacheCreation, totalReasoning, totalTokens, lastTotalTokens,
			)
		}

		emitEntry(TokenEntry{
			Source:                   source,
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
			CodexInheritedReplay:     source == "codex" && rolloutLineage.parentRolloutKey != "" && !seenFirstTurnContext,
		})
	})

	if err != nil {
		return nil, err
	}
	if emitErr != nil {
		return nil, emitErr
	}

	for _, entry := range mcpAcc.finalize() {
		emitEntry(entry)
	}
	if emitErr != nil {
		return nil, emitErr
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
		if sink != nil {
			if err := sink.BackfillUnknownModel(turnContextModel); err != nil {
				return nil, err
			}
		} else {
			for i := range entries {
				if isUnknownModel(entries[i].Model) {
					entries[i].Model = turnContextModel
				}
			}
		}
	}

	pendingMCPCalls, pendingMCPOverflow := mcpAcc.pendingCacheState(codexPendingProgrammaticMCPCallCacheLimit)
	var prevTotalState *codexPrevTotalUsage
	if hasPrevTotal {
		prevTotalState = codexPrevTotalFromTotals(prevTotal)
	}
	cacheState := codexParseCacheStateJSON(codexParseCacheState{
		SessionProject:                 sessionProject,
		TurnContextModel:               turnContextModel,
		SessionSkills:                  sessionSkills,
		NonAutonomyCallIDs:             trueMapKeys(nonAutonomyCallIDs),
		CodexSeenFirstTurnContext:      seenFirstTurnContext,
		PendingProgrammaticMCPCalls:    pendingMCPCalls,
		PendingProgrammaticMCPOverflow: pendingMCPOverflow,
		PrevTotalUsage:                 prevTotalState,
	})
	if editAcc.hasUnresolvedProgrammaticCalls() {
		// A live JSONL can be scanned after the patch call but before its output.
		// Without the pending accumulator in append state, the next append could
		// never correlate them. An empty state makes the next changed scan use the
		// existing full-reparse path and recover the call/output pair.
		cacheState = nil
	}
	emitEditLines(editAcc.finalize())
	if emitErr != nil {
		return nil, emitErr
	}
	if sink != nil {
		editLines = nil
	}
	return &ParseResult{
		Entries:          entries,
		Events:           events,
		EditLines:        editLines,
		CacheState:       cacheState,
		fullReportStored: sink != nil,
		fullReportSource: source,
	}, nil
}

func trueMapKeys(values map[string]bool) []string {
	keys := make([]string, 0, len(values))
	for key, enabled := range values {
		if key != "" && enabled {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func codexParseCacheStateJSON(state codexParseCacheState) json.RawMessage {
	state.SessionSkills = normalizeSkills(state.SessionSkills)
	sort.Strings(state.SessionSkills)
	sort.Strings(state.NonAutonomyCallIDs)
	data, err := json.Marshal(state)
	if err != nil {
		return nil
	}
	return data
}
