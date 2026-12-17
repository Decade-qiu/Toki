package agents

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// editlines.go — core of the codelines redesign.
//
// Computes REAL AI-authored added/deleted lines from a tool's applied edit
// payloads, replacing the polluted git-diff heuristic (deleted codelines.go).
//
// Per-tool coverage (decided from real session-log inspection, not guessed):
//   - claude-code (and any tool sharing the Claude transcript shape):
//     FULL. Structured tool_use Edit/Write/MultiEdit/NotebookEdit payloads with
//     old/new content -> real per-edit line deltas. Implemented here + wired
//     (code_metric_version=2).
//   - codex: STRUCTURED. Codex applies edits via its canonical `apply_patch` tool,
//     which appears in the rollout JSONL in three real shapes (confirmed from
//     ~/.codex/sessions): (a) a `custom_tool_call` whose `input` is the raw
//     `*** Begin Patch ... *** End Patch` body; (b) a `function_call` named
//     `exec_command` whose `arguments.cmd` runs `apply_patch`; and (c) a
//     Programmatic Tool Calling `custom_tool_call(name=exec)` whose JavaScript
//     invokes `tools.apply_patch` with a JSON-escaped patch string. All carry a
//     documented patch we parse into real +/- line deltas, applied-gated by the
//     correlated *_call_output ("Exit code: 0" / "Process exited with code 0" /
//     "Success. Updated the following files" / "Script completed").
//     Non-apply_patch shell edits (sed, echo>, python -c) are NOT counted (rare
//     for agent edits; better to undercount than to fabricate). Implemented
//     here + wired (v2).
//   - cursor / gemini / copilot / amp / opencode / claude-app / etc.:
//     EXCLUDED. Their parsers capture tokens + session events only; no
//     structured edit/diff telemetry in the logs.
// Excluded sources are NOT stamped v2 -> they contribute 0 to the generated-lines
// headline (honest "we don't measure this", never a fabricated number). Add a
// source here only after confirming its logs carry structured applied edits.
//
// Semantics:
//   - Edit: a real line diff of old_string vs new_string (added=inserted lines,
//     deleted=removed lines). Never len()-based, so a 1-line change in a 100-line
//     block counts 1/1, not 100/100.
//   - Write: a whole-file write. We can only see the new content in the log, so
//     added = non-empty line count of the content, deleted = 0. The large-file /
//     generated-file guard (isGeneratedEditPath / line cap) keeps lockfiles and
//     generated blobs out of the headline.
//   - MultiEdit: sum of per-edit diffs.
// Counts are always >= 0; the generated-lines headline sums added only.

// editLineDelta is one applied edit's contribution.
type editLineDelta struct {
	Added   int64
	Deleted int64
}

// maxCountedEditLines caps a single edit's counted lines. A larger single edit
// is almost always a generated/vendored/data blob rather than authored code; we
// exclude it from the headline rather than let it dominate. Tunable.
const maxCountedEditLines = 2000

// lineDiff returns (added, deleted) between old and new text using an LCS of
// their lines: added = newLines - lcs, deleted = oldLines - lcs.
func lineDiff(oldText, newText string) (int64, int64) {
	oldLines := splitLines(oldText)
	newLines := splitLines(newText)
	lcs := lcsLen(oldLines, newLines)
	added := int64(len(newLines) - lcs)
	deleted := int64(len(oldLines) - lcs)
	if added < 0 {
		added = 0
	}
	if deleted < 0 {
		deleted = 0
	}
	return added, deleted
}

// splitLines splits on '\n' and drops a single trailing empty element so a
// trailing newline does not inflate the count.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}

// lcsLen is the length of the longest common subsequence of two line slices.
// O(n*m) time, O(min) space — fine for edit-sized inputs.
func lcsLen(a, b []string) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	// Ensure b is the shorter dimension for the rolling row.
	if len(b) > len(a) {
		a, b = b, a
	}
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				curr[j] = prev[j-1] + 1
			} else if prev[j] >= curr[j-1] {
				curr[j] = prev[j]
			} else {
				curr[j] = curr[j-1]
			}
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

// claudeToolUseEditLines extracts the added/deleted lines from a single Claude
// tool_use content part (Edit / Write / MultiEdit / NotebookEdit). It returns
// ok=false when the tool is not an edit tool or the path is excluded.
//
// part is the decoded {"type":"tool_use","name":...,"input":{...}} object.
func claudeToolUseEditLines(part map[string]interface{}) (editLineDelta, bool) {
	name, _ := part["name"].(string)
	input, _ := part["input"].(map[string]interface{})
	if input == nil {
		return editLineDelta{}, false
	}
	filePath, _ := input["file_path"].(string)
	if isGeneratedEditPath(filePath) {
		return editLineDelta{}, false
	}

	switch name {
	case "Edit":
		oldS, _ := input["old_string"].(string)
		newS, _ := input["new_string"].(string)
		a, d := lineDiff(oldS, newS)
		return capDelta(a, d), true
	case "Write":
		content, _ := input["content"].(string)
		a := int64(len(splitLines(content)))
		return capDelta(a, 0), true
	case "NotebookEdit":
		newS, _ := input["new_source"].(string)
		oldS, _ := input["old_source"].(string)
		a, d := lineDiff(oldS, newS)
		return capDelta(a, d), true
	case "MultiEdit":
		edits, _ := input["edits"].([]interface{})
		var total editLineDelta
		for _, e := range edits {
			em, _ := e.(map[string]interface{})
			if em == nil {
				continue
			}
			oldS, _ := em["old_string"].(string)
			newS, _ := em["new_string"].(string)
			a, d := lineDiff(oldS, newS)
			total.Added += a
			total.Deleted += d
		}
		return capDelta(total.Added, total.Deleted), true
	default:
		return editLineDelta{}, false
	}
}

// capDelta zeroes a single edit whose magnitude exceeds maxCountedEditLines —
// treating it as a generated/vendored blob rather than authored code.
func capDelta(added, deleted int64) editLineDelta {
	if added > maxCountedEditLines || deleted > maxCountedEditLines {
		return editLineDelta{}
	}
	return editLineDelta{Added: added, Deleted: deleted}
}

// isGeneratedEditPath reports whether a path is generated/vendored/lock content
// that should not count toward AI-authored generated lines.
func isGeneratedEditPath(p string) bool {
	if p == "" {
		return false
	}
	lower := strings.ToLower(p)
	base := lower
	if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
		base = base[i+1:]
	}
	// Lockfiles and well-known generated single files.
	switch base {
	case "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "go.sum",
		"cargo.lock", "composer.lock", "poetry.lock", "gemfile.lock",
		"bun.lockb", "podfile.lock", "flake.lock":
		return true
	}
	// Generated-file suffixes.
	for _, suf := range []string{".min.js", ".min.css", ".pb.go", "_pb2.py",
		".g.dart", ".freezed.dart", ".generated.go", "_gen.go", ".lock"} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	// Vendored / build / dependency directories.
	// Codex apply_patch paths are normally repository-relative, so pad the
	// normalized path with separators before matching complete components.
	// This makes "vendor/x.go", "/repo/vendor/x.go", and `vendor\x.go`
	// equivalent without excluding similarly named directories like
	// "vendorized".
	componentPath := "/" + strings.Trim(strings.ReplaceAll(lower, "\\", "/"), "/") + "/"
	for _, dir := range []string{"/node_modules/", "/vendor/", "/dist/", "/build/",
		"/.next/", "/target/", "/.venv/", "/site-packages/", "/third_party/", "/.git/"} {
		if strings.Contains(componentPath, dir) {
			return true
		}
	}
	return false
}

// EditLineEntry is one applied, deduplicated edit attributed to a usage bucket.
// It is the v2 (code_metric_version=2) analogue of a TokenEntry for code lines.
type EditLineEntry struct {
	Source    string
	Model     string
	Project   string
	Timestamp time.Time
	Added     int64
	Deleted   int64
	ToolUseID string // stable per-edit id; used for cross-file/source dedup
}

// claudeEditAccumulator extracts applied, deduped edit lines from a single
// Claude transcript (claude-code / claude-app share the shape). It correlates
// each edit tool_use (in assistant messages) with its tool_result (in the
// following user message) and only counts edits whose result is present and not
// an error — so proposed/rejected/failed edits never inflate the metric.
type claudeEditAccumulator struct {
	source  string
	project string
	pending map[string]EditLineEntry // tool_use.id -> edit (model/ts/delta)
	applied map[string]bool          // tool_use.id -> result present & not error
}

func newClaudeEditAccumulator(source, project string) *claudeEditAccumulator {
	return &claudeEditAccumulator{
		source:  source,
		project: project,
		pending: map[string]EditLineEntry{},
		applied: map[string]bool{},
	}
}

// observe ingests one decoded transcript line (the top-level JSONL object).
func (a *claudeEditAccumulator) observe(obj map[string]interface{}, ts time.Time) {
	msg, _ := obj["message"].(map[string]interface{})
	if msg == nil {
		return
	}
	content, ok := msg["content"].([]interface{})
	if !ok {
		return
	}
	model, _ := msg["model"].(string)
	for _, item := range content {
		part, _ := item.(map[string]interface{})
		if part == nil {
			continue
		}
		switch part["type"] {
		case "tool_use":
			id, _ := part["id"].(string)
			if id == "" {
				continue
			}
			delta, ok := claudeToolUseEditLines(part)
			if !ok || (delta.Added == 0 && delta.Deleted == 0) {
				continue
			}
			a.pending[id] = EditLineEntry{
				Source:    a.source,
				Model:     model,
				Project:   a.project,
				Timestamp: ts,
				Added:     delta.Added,
				Deleted:   delta.Deleted,
				ToolUseID: id,
			}
		case "tool_result":
			id, _ := part["tool_use_id"].(string)
			if id == "" {
				continue
			}
			isErr, _ := part["is_error"].(bool)
			a.applied[id] = !isErr
		}
	}
}

// finalize returns the applied (result present & success) edit entries.
func (a *claudeEditAccumulator) finalize() []EditLineEntry {
	out := make([]EditLineEntry, 0, len(a.pending))
	for id, e := range a.pending {
		if a.applied[id] {
			out = append(out, e)
		}
	}
	return out
}

// aggregateEditLinesToBuckets folds applied edit entries into per-bucket
// added/deleted, deduped globally by ToolUseID, keyed identically to tokens
// (source, model, project, RoundToHalfHour(ts)). Returns a map from the bucket
// key tuple to the summed delta; callers merge it onto BucketPayloads and stamp
// code_metric_version=2. Every entry carries a non-empty ToolUseID (the Claude
// tool_use id / Codex call_id required to create it), so dedup always applies.
func aggregateEditLinesToBuckets(entries []EditLineEntry) map[editBucketKey]editLineDelta {
	seen := map[string]bool{}
	out := map[editBucketKey]editLineDelta{}
	for _, e := range entries {
		if e.ToolUseID != "" {
			if seen[e.ToolUseID] {
				continue
			}
			seen[e.ToolUseID] = true
		}
		bs := RoundToHalfHour(e.Timestamp).UTC().Format(time.RFC3339)
		k := editBucketKey{Source: e.Source, Model: e.Model, Project: e.Project, BucketStart: bs}
		d := out[k]
		d.Added += e.Added
		d.Deleted += e.Deleted
		out[k] = d
	}
	return out
}

type editBucketKey struct {
	Source      string
	Model       string
	Project     string
	BucketStart string
}

// codeMetricVersionEditLines is the code_metric_version stamped on buckets whose
// codeline data comes from real AI-authored edit extraction (v2).
const codeMetricVersionEditLines = 2

// applyEditLinesToBuckets stamps every bucket from an edit-extracted (v2) source
// with code_metric_version=2 and overlays the applied, deduped edit deltas onto
// the matching bucket (added/deleted, net=added-deleted). Buckets with no edits
// in the window keep 0 lines but are still v2 (we measured: no AI edits), which
// the headline counts as 0 — never as legacy garbage.
//
// Edits whose (source, model, project, half-hour) has no token bucket are
// materialized as zero-token v2 buckets so they still count. For Claude an edit
// always rides the same assistant message as its token usage, so the key matches
// an existing bucket; but a Codex apply_patch and its token_count are separate
// rollout lines, so when they straddle a half-hour boundary (or a model switch
// happens between them) the edit would otherwise be silently dropped. A
// zero-token bucket is an established shape (sub-agent skill counts use it) and
// the backend headline sums lines_added regardless of token totals.
func applyEditLinesToBuckets(buckets []BucketPayload, edits []EditLineEntry) []BucketPayload {
	deltas := aggregateEditLinesToBuckets(edits)
	matched := make(map[editBucketKey]bool, len(deltas))
	for i := range buckets {
		buckets[i].CodeMetricVersion = codeMetricVersionEditLines
		k := editBucketKey{
			Source:      buckets[i].Source,
			Model:       buckets[i].Model,
			Project:     buckets[i].Project,
			BucketStart: buckets[i].BucketStart,
		}
		if d, ok := deltas[k]; ok {
			buckets[i].LinesAdded = d.Added
			buckets[i].LinesDeleted = d.Deleted
			buckets[i].LinesNet = d.Added - d.Deleted
			matched[k] = true
		}
	}
	for k, d := range deltas {
		if matched[k] {
			continue
		}
		buckets = append(buckets, BucketPayload{
			Source:            k.Source,
			Model:             k.Model,
			Project:           k.Project,
			BucketStart:       k.BucketStart,
			LinesAdded:        d.Added,
			LinesDeleted:      d.Deleted,
			LinesNet:          d.Added - d.Deleted,
			CodeMetricVersion: codeMetricVersionEditLines,
		})
	}
	return buckets
}

// --- Codex (apply_patch) extraction -----------------------------------------
//
// Codex applies file edits by running its canonical `apply_patch` tool through
// an exec_command. The patch body (the documented *** Begin Patch ... *** End
// Patch format) is carried verbatim in the command string, so we can recover
// real added/deleted lines from it — far more reliable than diffing the repo.
// Non-apply_patch shell edits (sed, echo>, python -c) are NOT counted (rare for
// agent edits; better to undercount than to fabricate).

// codexApplyPatchLines parses an apply_patch body out of a shell command string
// and returns the added/deleted line delta. ok=false when the command is not an
// apply_patch invocation. Per-file generated/vendored paths are excluded.
func codexApplyPatchLines(cmd string) (editLineDelta, bool) {
	start := strings.Index(cmd, "*** Begin Patch")
	if start < 0 {
		return editLineDelta{}, false
	}
	body := cmd[start:]
	if end := strings.Index(body, "*** End Patch"); end >= 0 {
		body = body[:end]
	}
	var total editLineDelta
	skipFile := false
	for _, line := range strings.Split(body, "\n") {
		switch {
		case strings.HasPrefix(line, "*** Begin Patch"):
			continue
		case strings.HasPrefix(line, "*** Update File:"),
			strings.HasPrefix(line, "*** Add File:"),
			strings.HasPrefix(line, "*** Delete File:"):
			// New file section: decide inclusion by path.
			path := strings.TrimSpace(line[strings.Index(line, ":")+1:])
			skipFile = isGeneratedEditPath(path)
			continue
		case strings.HasPrefix(line, "*** Move to:"):
			// A moved file's final ownership follows the destination path.
			// Re-evaluate the current section so business -> generated moves
			// are excluded and generated -> business moves are counted.
			path := strings.TrimSpace(line[strings.Index(line, ":")+1:])
			skipFile = isGeneratedEditPath(path)
			continue
		case strings.HasPrefix(line, "***"), strings.HasPrefix(line, "@@"):
			continue
		}
		if skipFile {
			continue
		}
		// Diff body lines. Exclude unified-diff file headers (+++/---).
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			total.Added++
		} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			total.Deleted++
		}
	}
	if total.Added == 0 && total.Deleted == 0 {
		return editLineDelta{}, false
	}
	return capDelta(total.Added, total.Deleted), true
}

type codexJSToken struct {
	kind        byte
	text        string
	stringValue string
	stringOK    bool
}

const (
	codexJSTokenIdentifier byte = 'i'
	codexJSTokenString     byte = 's'
	codexJSTokenPunct      byte = 'p'
)

func isCodexJSIdentifierStart(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isCodexJSIdentifierPart(c byte) bool {
	return isCodexJSIdentifierStart(c) || c >= '0' && c <= '9'
}

func parseCodexJSHex(s string) (rune, bool) {
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil || v > 0x10ffff {
		return 0, false
	}
	return rune(v), true
}

// decodeCodexJSStaticTemplate decodes an untagged JavaScript template literal
// only when its value is statically knowable. Any unescaped ${...}
// interpolation makes the body runtime-dependent and is rejected.
func decodeCodexJSStaticTemplate(raw string) (string, bool) {
	if len(raw) < 2 || raw[0] != '`' || raw[len(raw)-1] != '`' {
		return "", false
	}
	content := raw[1 : len(raw)-1]
	var out strings.Builder
	out.Grow(len(content))
	for i := 0; i < len(content); {
		if content[i] == '$' && i+1 < len(content) && content[i+1] == '{' {
			return "", false
		}
		if content[i] != '\\' {
			out.WriteByte(content[i])
			i++
			continue
		}
		if i+1 >= len(content) {
			return "", false
		}

		escape := content[i+1]
		i += 2
		switch escape {
		case '\\', '`', '"', '\'', '$':
			out.WriteByte(escape)
		case 'b':
			out.WriteByte('\b')
		case 'f':
			out.WriteByte('\f')
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case 'v':
			out.WriteByte('\v')
		case '0':
			if i < len(content) && content[i] >= '0' && content[i] <= '9' {
				return "", false
			}
			out.WriteByte(0)
		case '\n':
			// JavaScript line continuation contributes no character.
		case '\r':
			if i < len(content) && content[i] == '\n' {
				i++
			}
		case 'x':
			if i+2 > len(content) {
				return "", false
			}
			r, ok := parseCodexJSHex(content[i : i+2])
			if !ok {
				return "", false
			}
			out.WriteRune(r)
			i += 2
		case 'u':
			if i < len(content) && content[i] == '{' {
				end := strings.IndexByte(content[i+1:], '}')
				if end < 0 {
					return "", false
				}
				end += i + 1
				r, ok := parseCodexJSHex(content[i+1 : end])
				if !ok || r >= 0xd800 && r <= 0xdfff {
					return "", false
				}
				out.WriteRune(r)
				i = end + 1
				continue
			}
			if i+4 > len(content) {
				return "", false
			}
			r, ok := parseCodexJSHex(content[i : i+4])
			if !ok {
				return "", false
			}
			i += 4
			if r >= 0xd800 && r <= 0xdbff {
				if i+6 > len(content) || content[i] != '\\' || content[i+1] != 'u' {
					return "", false
				}
				low, ok := parseCodexJSHex(content[i+2 : i+6])
				if !ok || low < 0xdc00 || low > 0xdfff {
					return "", false
				}
				r = 0x10000 + (r-0xd800)<<10 + low - 0xdc00
				i += 6
			} else if r >= 0xdc00 && r <= 0xdfff {
				return "", false
			}
			out.WriteRune(r)
		default:
			// JavaScript identity escapes cook to the escaped character. A script
			// with an invalid escape cannot produce Script completed anyway.
			out.WriteByte(escape)
		}
	}
	return out.String(), true
}

// tokenizeCodexProgrammaticJS tokenizes only the JavaScript surface needed to
// prove a tools.apply_patch call. Strings and comments remain opaque, which is
// important because diagnostic scripts often quote this protocol verbatim.
func tokenizeCodexProgrammaticJS(src string) []codexJSToken {
	tokens := make([]codexJSToken, 0, 32)
	for i := 0; i < len(src); {
		c := src[i]
		switch c {
		case ' ', '\t', '\r', '\n', '\f':
			i++
			continue
		}

		if c == '/' && i+1 < len(src) {
			switch src[i+1] {
			case '/':
				i += 2
				for i < len(src) && src[i] != '\n' {
					i++
				}
				continue
			case '*':
				i += 2
				for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
					i++
				}
				if i+1 < len(src) {
					i += 2
				}
				continue
			}
		}

		if c == '"' || c == '\'' || c == '`' {
			quote := c
			start := i
			i++
			closed := false
			for i < len(src) {
				if src[i] == '\\' {
					if i+1 < len(src) {
						i += 2
					} else {
						i++
					}
					continue
				}
				if src[i] == quote {
					i++
					closed = true
					break
				}
				i++
			}
			token := codexJSToken{kind: codexJSTokenString, text: src[start:i]}
			if quote == '"' && closed {
				var decoded string
				if json.Unmarshal([]byte(token.text), &decoded) == nil {
					token.stringValue = decoded
					token.stringOK = true
				}
			} else if quote == '`' && closed {
				if decoded, ok := decodeCodexJSStaticTemplate(token.text); ok {
					token.stringValue = decoded
					token.stringOK = true
				}
			}
			tokens = append(tokens, token)
			continue
		}

		if isCodexJSIdentifierStart(c) {
			start := i
			i++
			for i < len(src) && isCodexJSIdentifierPart(src[i]) {
				i++
			}
			tokens = append(tokens, codexJSToken{kind: codexJSTokenIdentifier, text: src[start:i]})
			continue
		}

		tokens = append(tokens, codexJSToken{kind: codexJSTokenPunct, text: src[i : i+1]})
		i++
	}
	return tokens
}

func codexProgrammaticAwaitContext(tokens []codexJSToken, i int) bool {
	if i == 0 {
		return true
	}
	switch tokens[i-1].text {
	case "=", "(", ";", "return":
		return true
	default:
		return false
	}
}

// codexProgrammaticPatchBody extracts only a proven, top-level
// `await tools.apply_patch(...)` invocation. The patch argument may be an inline
// JSON-compatible double-quoted string or an identifier assigned such a string
// by a preceding top-level const/let/var declaration. No JavaScript is executed.
func codexProgrammaticPatchBody(input string) string {
	tokens := tokenizeCodexProgrammaticJS(input)
	stringVars := map[string]string{}
	braceDepth := 0
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		if token.kind == codexJSTokenPunct {
			switch token.text {
			case "{":
				braceDepth++
				continue
			case "}":
				if braceDepth > 0 {
					braceDepth--
				}
				continue
			}
		}
		if braceDepth != 0 {
			continue
		}

		if (token.text == "const" || token.text == "let" || token.text == "var") && i+3 < len(tokens) &&
			tokens[i+1].kind == codexJSTokenIdentifier && tokens[i+2].text == "=" && tokens[i+3].stringOK {
			stringVars[tokens[i+1].text] = tokens[i+3].stringValue
		}

		if token.text != "await" || !codexProgrammaticAwaitContext(tokens, i) || i+6 >= len(tokens) ||
			tokens[i+1].text != "tools" || tokens[i+2].text != "." || tokens[i+3].text != "apply_patch" ||
			tokens[i+4].text != "(" || tokens[i+6].text != ")" {
			continue
		}

		arg := tokens[i+5]
		body := ""
		switch {
		case arg.stringOK:
			body = arg.stringValue
		case arg.kind == codexJSTokenIdentifier:
			body = stringVars[arg.text]
		}
		if strings.Contains(body, "*** Begin Patch") && strings.Contains(body, "*** End Patch") {
			return body
		}
	}
	return ""
}

// codexExecIsApplied reports whether a codex *_call_output indicates the patch
// actually applied. Codex emits three output shapes for apply_patch (confirmed
// from real rollouts):
//   - custom_tool_call_output: "Exit code: 0" + "Success. Updated the following
//     files:".
//   - function_call_output (exec_command shell): "Process exited with code 0".
//   - programmatic custom_tool_call_output: an input_text array whose first
//     non-empty line is exactly "Script completed".
//
// A failed patch shows a non-zero exit code and an error body, so none of the
// success markers match.
func codexExecIsApplied(output string) bool {
	first := codexFirstNonEmptyOutputLine(output)
	if first != "" {
		// Programmatic wrapper status is authoritative. A Script failed body can
		// quote an old success marker while explaining the failure.
		if strings.HasPrefix(first, "Script ") {
			return first == "Script completed"
		}
	}
	return strings.Contains(output, "exited with code 0") ||
		strings.Contains(output, "Exit code: 0") ||
		strings.Contains(output, "Success. Updated the following files")
}

func codexFirstNonEmptyOutputLine(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if line := strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

func codexProgrammaticExecOutcome(output string) (bool, bool) {
	switch codexFirstNonEmptyOutputLine(output) {
	case "Script completed":
		return true, true
	case "Script running", "Script failed":
		return false, codexFirstNonEmptyOutputLine(output) == "Script failed"
	default:
		return false, false
	}
}

// codexCallID returns the stable per-call id used to correlate an apply_patch
// call with its output and to dedup edits across re-parses.
func codexCallID(payload map[string]interface{}) string {
	if id, _ := payload["call_id"].(string); id != "" {
		return id
	}
	if id, _ := payload["id"].(string); id != "" {
		return id
	}
	return ""
}

func codexPatchBodyWithProtocol(payload map[string]interface{}) (body string, programmatic bool) {
	payloadType, _ := payload["type"].(string)
	name, _ := payload["name"].(string)
	if in, _ := payload["input"].(string); in != "" {
		if payloadType == "custom_tool_call" && name == "exec" {
			if body := codexProgrammaticPatchBody(in); body != "" {
				return body, true
			}
			// Preserve a hypothetical raw custom exec patch without letting a
			// JavaScript diagnostic fall through to marker-only detection.
			if strings.HasPrefix(strings.TrimSpace(in), "*** Begin Patch") {
				return in, false
			}
			return "", false
		}
		if strings.Contains(in, "*** Begin Patch") {
			return in, false
		}
	}
	if args, _ := payload["arguments"].(string); strings.Contains(args, "*** Begin Patch") {
		var decoded struct {
			Cmd string `json:"cmd"`
		}
		// Modern Codex Desktop records exec_command arguments as a JSON string:
		// {"cmd":"cat > /tmp/p.patch <<'EOF'\n*** Begin Patch\n..."}.
		// The outer JSONL unmarshal leaves the inner command's newlines escaped
		// as literal "\\n"; scanning that wrapper directly finds the marker but
		// cannot split diff lines, so every patch contributes 0 lines. Decode the
		// inner arguments first when possible, then fall back to legacy raw bodies.
		if json.Unmarshal([]byte(args), &decoded) == nil && strings.Contains(decoded.Cmd, "*** Begin Patch") {
			return decoded.Cmd, false
		}
		return args, false
	}
	return "", false
}

// codexOutputString normalizes a codex *_call_output's output field, which is a
// string in current rollouts but may be wrapped in an object in some variants.
func codexOutputString(payload map[string]interface{}) string {
	switch v := payload["output"].(type) {
	case string:
		return v
	case map[string]interface{}:
		for _, k := range []string{"content", "output", "text"} {
			if s, _ := v[k].(string); s != "" {
				return s
			}
		}
	case []interface{}:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			m, _ := item.(map[string]interface{})
			itemType, _ := m["type"].(string)
			text, _ := m["text"].(string)
			if itemType == "input_text" && text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// codexEditAccumulator extracts applied, deduped apply_patch edit lines from a
// single codex rollout. It correlates each apply_patch call (custom_tool_call /
// function_call) with its *_call_output by call_id and only counts edits whose
// output reports success — so proposed/failed patches never inflate the metric.
// It mirrors claudeEditAccumulator's applied-only semantics for the codex shape.
type codexEditAccumulator struct {
	source         string
	pending        map[string]EditLineEntry   // call_id -> edit (model/ts/project/delta)
	applied        map[string]bool            // call_id -> output present & success
	programmatic   map[string]bool            // call_id -> custom exec protocol
	outputOutcomes map[string]codexOutputGate // call_id -> compact out-of-order gate
}

type codexOutputGate struct {
	legacyApplied        bool
	programmaticApplied  bool
	programmaticResolved bool
	runningCellID        string
}

func newCodexEditAccumulator(source string) *codexEditAccumulator {
	return &codexEditAccumulator{
		source:         source,
		pending:        map[string]EditLineEntry{},
		applied:        map[string]bool{},
		programmatic:   map[string]bool{},
		outputOutcomes: map[string]codexOutputGate{},
	}
}

// observe ingests one decoded codex response_item payload, with the current
// turn model and session project (both discovered progressively in the rollout).
func (a *codexEditAccumulator) observe(payload map[string]interface{}, model, project string, ts time.Time) {
	if payload == nil {
		return
	}
	switch payload["type"] {
	case "custom_tool_call", "function_call":
		id := codexCallID(payload)
		if id == "" {
			return
		}
		body, programmatic := codexPatchBodyWithProtocol(payload)
		if body == "" {
			return
		}
		delta, ok := codexApplyPatchLines(body)
		if !ok || (delta.Added == 0 && delta.Deleted == 0) {
			return
		}
		a.pending[id] = EditLineEntry{
			Source:    a.source,
			Model:     model,
			Project:   project,
			Timestamp: ts,
			Added:     delta.Added,
			Deleted:   delta.Deleted,
			ToolUseID: id,
		}
		if programmatic {
			a.programmatic[id] = true
			if outcome, exists := a.outputOutcomes[id]; exists {
				a.applied[id] = outcome.programmaticApplied
			}
		}
		// The call payload may carry a definitive status; the output line (which
		// arrives later) is authoritative and overrides this seed when present.
		if !programmatic {
			if st, _ := payload["status"].(string); st == "completed" {
				a.applied[id] = true
			} else if st == "failed" {
				a.applied[id] = false
			}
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
		a.outputOutcomes[id] = outcome
		if a.programmatic[id] {
			a.applied[id] = outcome.programmaticApplied
		} else {
			a.applied[id] = outcome.legacyApplied
		}
	}
}

func (a *codexEditAccumulator) hasUnresolvedProgrammaticCalls() bool {
	for id := range a.programmatic {
		if _, resolved := a.applied[id]; !resolved {
			return true
		}
	}
	return false
}

// finalize returns the applied (output present & success) edit entries.
func (a *codexEditAccumulator) finalize() []EditLineEntry {
	out := make([]EditLineEntry, 0, len(a.pending))
	for id, e := range a.pending {
		if a.applied[id] {
			out = append(out, e)
		}
	}
	return out
}
