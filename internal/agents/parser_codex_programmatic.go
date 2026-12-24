package agents

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// Programmatic JavaScript tokenizer and call/output correlation helpers shared
// by Codex skill-read and MCP tool-use signal extractors.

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
			out.WriteByte(escape)
		}
	}
	return out.String(), true
}

// tokenizeCodexProgrammaticJS tokenizes the JavaScript surface needed to
// inspect programmatic tools.* calls. Strings and comments remain opaque so
// quoted examples in diagnostic scripts are ignored.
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

type codexOutputGate struct {
	legacyApplied        bool
	programmaticApplied  bool
	programmaticResolved bool
	runningCellID        string
}

func codexExecIsApplied(output string) bool {
	first := codexFirstNonEmptyOutputLine(output)
	if first != "" {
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
	first := codexFirstNonEmptyOutputLine(output)
	switch first {
	case "Script completed":
		return true, true
	case "Script running":
		return false, false
	case "Script failed":
		return false, true
	default:
		return false, false
	}
}

func codexCallID(payload map[string]interface{}) string {
	if id, _ := payload["call_id"].(string); id != "" {
		return id
	}
	if id, _ := payload["id"].(string); id != "" {
		return id
	}
	return ""
}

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
