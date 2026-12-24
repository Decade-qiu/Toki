import Foundation

extension ClashConfigSync {
    // MARK: - JS Block Renderer & Incremental Transform

    static func renderJSBlock(
        endpoints: [Endpoint],
        rules: [ClashProcessRule] = [],
        indent: String = "  ",
        configVar: String = "config"
    ) -> String {
        let items = sortedClashEndpoints(endpoints)
        var lines = [String]()
        lines.append("\(indent)\(jsStartMarker)")
        if items.isEmpty {
            lines.append("\(indent)const tokiListeners = [];")
        } else {
            lines.append("\(indent)const tokiListeners = [")
            for endpoint in items {
                guard let binding = endpoint.clashBinding else { continue }
                let nameLit = jsonQuoted(binding.listenerName)
                let listenLit = jsonQuoted(endpoint.host)
                let proxyLit = jsonQuoted(binding.proxyName)
                lines.append("\(indent)  { name: \(nameLit), type: \"mixed\", listen: \(listenLit), port: \(endpoint.port), proxy: \(proxyLit) },")
            }
            lines.append("\(indent)];")
        }
        lines.append("\(indent)const validTargets = new Set([")
        lines.append("\(indent)  ...(\(configVar).proxies || []).map((p) => p.name),")
        lines.append("\(indent)  ...(\(configVar)[\"proxy-groups\"] || []).map((g) => g.name),")
        lines.append("\(indent)]);")
        lines.append("\(indent)const otherListeners = (\(configVar).listeners || []).filter(")
        lines.append("\(indent)  (l) => !l.name?.startsWith(\"toki-\")")
        lines.append("\(indent));")
        lines.append("\(indent)\(configVar).listeners = [")
        lines.append("\(indent)  ...otherListeners,")
        lines.append("\(indent)  ...tokiListeners.filter((l) => validTargets.has(l.proxy)),")
        lines.append("\(indent)];")

        if !rules.isEmpty {
            lines.append("\(indent)const tokiRuleSpecs = [")
            for rule in rules {
                lines.append("\(indent)  { process: \(jsonQuoted(rule.processName)), proxy: \(jsonQuoted(rule.proxyName)) },")
            }
            lines.append("\(indent)];")
            lines.append("\(indent)const tokiRules = tokiRuleSpecs")
            lines.append("\(indent)  .filter((r) => validTargets.has(r.proxy))")
            lines.append("\(indent)  .map((r) => `PROCESS-NAME,${r.process},${r.proxy}`);")
            lines.append("\(indent)if (tokiRules.length > 0) {")
            lines.append("\(indent)  if (!\(configVar)[\"find-process-mode\"] || \(configVar)[\"find-process-mode\"] === \"off\") {")
            lines.append("\(indent)    \(configVar)[\"find-process-mode\"] = \"strict\";")
            lines.append("\(indent)  }")
            lines.append("\(indent)  const tokiRuleSet = new Set(tokiRules);")
            lines.append("\(indent)  \(configVar).rules = [")
            lines.append("\(indent)    ...tokiRules,")
            lines.append("\(indent)    ...(\(configVar).rules || []).filter((r) => !tokiRuleSet.has(r)),")
            lines.append("\(indent)  ];")
            lines.append("\(indent)}")
        }

        lines.append("\(indent)\(jsEndMarker)")
        return lines.joined(separator: "\n")
    }

    static func applyJS(
        to content: String?,
        endpoints: [Endpoint],
        applications: [ProxyApplication]
    ) -> Result<String, ProxyIssue> {
        let rules = extractProcessRules(endpoints: endpoints, applications: applications)
        return applyJS(to: content, endpoints: endpoints, rules: rules)
    }

    static func applyJS(
        to content: String?,
        endpoints: [Endpoint],
        rules: [ClashProcessRule] = []
    ) -> Result<String, ProxyIssue> {
        let clashEndpoints = sortedClashEndpoints(endpoints)
        let isEmptySync = clashEndpoints.isEmpty && rules.isEmpty
        let normalized = content?.replacingOccurrences(of: "\r\n", with: "\n")

        if let normalized {
            let lines = normalized.components(separatedBy: "\n")
            let starts = lines.indices.filter { lines[$0].trimmingCharacters(in: .whitespaces) == jsStartMarker }
            let ends = lines.indices.filter { lines[$0].trimmingCharacters(in: .whitespaces) == jsEndMarker }

            if !starts.isEmpty || !ends.isEmpty {
                guard starts.count == 1, ends.count == 1, starts[0] < ends[0] else {
                    return .failure(malformedMarkersIssue)
                }
                let startIdx = starts[0]
                let endIdx = ends[0]
                var updatedLines = lines

                if isEmptySync {
                    updatedLines.removeSubrange(startIdx...endIdx)
                    collapseBlankLine(in: &updatedLines, around: startIdx)
                } else {
                    let indent = leadingWhitespace(of: lines[startIdx])
                    let configVar = detectExistingJSConfigVar(in: lines[startIdx...endIdx]) ?? "config"
                    let blockLines = renderJSBlock(
                        endpoints: clashEndpoints,
                        rules: rules,
                        indent: indent,
                        configVar: configVar
                    ).components(separatedBy: "\n")
                    updatedLines.replaceSubrange(startIdx...endIdx, with: blockLines)
                }
                return .success(updatedLines.joined(separator: "\n"))
            }
        }

        // First-time insertion
        if isEmptySync {
            return .success(normalized ?? "")
        }

        guard let normalized, !normalized.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            let block = renderJSBlock(endpoints: clashEndpoints, rules: rules, indent: "  ", configVar: "config")
            let template = """
                function main(config, profileName) {
                \(block)
                  return config;
                }

                """
            return .success(template)
        }

        guard let insertion = findSafeJSInsertionPoint(in: normalized) else {
            return .failure(complexJSStructureIssue)
        }

        let block = renderJSBlock(
            endpoints: clashEndpoints,
            rules: rules,
            indent: insertion.indent,
            configVar: insertion.paramName
        )
        var result = normalized
        result.insert(contentsOf: block + "\n", at: insertion.lineStartIndex)
        return .success(result)
    }

    // MARK: - Safe JavaScript Scanner for main(config)

    private struct JSInsertionPoint {
        var lineStartIndex: String.Index
        var indent: String
        var paramName: String
    }

    private enum JSTokenKind: Equatable {
        case identifier(String)
        case symbol(Character)
        case arrow
        case other
    }

    private struct JSToken {
        var kind: JSTokenKind
        var start: String.Index
        var end: String.Index
    }

    private struct MainFunctionHeader {
        var paramName: String
        var openBraceIndex: Int
    }

    private static func detectExistingJSConfigVar(in slice: ArraySlice<String>) -> String? {
        for line in slice {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if let range = trimmed.range(of: ".listeners = [") {
                let candidate = String(trimmed[..<range.lowerBound])
                if isJSIdentifier(candidate) { return candidate }
            }
        }
        return nil
    }

    private static func isJSIdentifier(_ s: String) -> Bool {
        guard let first = s.first, first.isLetter || first == "_" || first == "$" else { return false }
        return s.allSatisfy { $0.isLetter || $0.isNumber || $0 == "_" || $0 == "$" }
    }

    private static func tokenizeJS(_ source: String) -> [JSToken] {
        var tokens = [JSToken]()
        var i = source.startIndex
        let end = source.endIndex

        while i < end {
            let ch = source[i]

            if ch.isWhitespace {
                i = source.index(after: i)
                continue
            }

            // Line comment //
            if ch == "/" {
                let next = source.index(after: i)
                if next < end && source[next] == "/" {
                    i = source.index(after: next)
                    while i < end && source[i] != "\n" { i = source.index(after: i) }
                    continue
                }
                // Block comment /* ... */
                if next < end && source[next] == "*" {
                    i = source.index(after: next)
                    while i < end {
                        if source[i] == "*" {
                            let afterStar = source.index(after: i)
                            if afterStar < end && source[afterStar] == "/" {
                                i = source.index(after: afterStar)
                                break
                            }
                        }
                        i = source.index(after: i)
                    }
                    continue
                }
            }

            // String or template literal
            if ch == "'" || ch == "\"" || ch == "`" {
                let quote = ch
                let start = i
                i = source.index(after: i)
                while i < end {
                    let c = source[i]
                    if c == "\\" {
                        i = source.index(after: i)
                        if i < end { i = source.index(after: i) }
                        continue
                    }
                    if c == quote {
                        i = source.index(after: i)
                        break
                    }
                    i = source.index(after: i)
                }
                tokens.append(JSToken(kind: .other, start: start, end: i))
                continue
            }

            // Arrow =>
            if ch == "=" {
                let next = source.index(after: i)
                if next < end && source[next] == ">" {
                    let after = source.index(after: next)
                    tokens.append(JSToken(kind: .arrow, start: i, end: after))
                    i = after
                    continue
                }
            }

            // Identifier / keyword
            if ch.isLetter || ch == "_" || ch == "$" {
                let start = i
                i = source.index(after: i)
                while i < end {
                    let c = source[i]
                    if c.isLetter || c.isNumber || c == "_" || c == "$" {
                        i = source.index(after: i)
                    } else {
                        break
                    }
                }
                tokens.append(JSToken(kind: .identifier(String(source[start..<i])), start: start, end: i))
                continue
            }

            // Single-character punctuation
            let next = source.index(after: i)
            if "{}()[];,.:".contains(ch) {
                tokens.append(JSToken(kind: .symbol(ch), start: i, end: next))
            } else {
                tokens.append(JSToken(kind: .other, start: i, end: next))
            }
            i = next
        }
        return tokens
    }

    private static func findSafeJSInsertionPoint(in source: String) -> JSInsertionPoint? {
        let tokens = tokenizeJS(source)
        guard let mainHeader = locateMainFunction(in: tokens) else { return nil }

        // Walk inside main's body starting at tokens[mainHeader.openBraceIndex]
        var depth = 0
        var nestedFunctionDepths = [Int]()
        var pendingNestedFunction = false

        struct ReturnInfo {
            var tokenIndex: Int
            var depth: Int
        }
        var mainReturns = [ReturnInfo]()
        var closeBraceIndex: Int?

        var idx = mainHeader.openBraceIndex
        while idx < tokens.count {
            let tok = tokens[idx]
            switch tok.kind {
            case .identifier("function"):
                if depth >= 1 { pendingNestedFunction = true }
            case .arrow:
                if depth >= 1, idx + 1 < tokens.count, tokens[idx + 1].kind == .symbol("{") {
                    pendingNestedFunction = true
                }
            case .symbol("{"):
                depth += 1
                if pendingNestedFunction {
                    nestedFunctionDepths.append(depth)
                    pendingNestedFunction = false
                }
            case .symbol("}"):
                if nestedFunctionDepths.last == depth {
                    nestedFunctionDepths.removeLast()
                }
                depth -= 1
                if depth == 0 {
                    closeBraceIndex = idx
                }
            case .identifier("return"):
                if nestedFunctionDepths.isEmpty {
                    mainReturns.append(ReturnInfo(tokenIndex: idx, depth: depth))
                }
            default:
                break
            }
            if closeBraceIndex != nil { break }
            idx += 1
        }

        guard let closeIdx = closeBraceIndex,
            mainReturns.count == 1,
            let onlyReturn = mainReturns.first,
            onlyReturn.depth == 1
        else {
            return nil
        }

        // Verify the return statement is simply `return <paramName>;` (optional `;`) right before main's closing `}`
        let rIdx = onlyReturn.tokenIndex
        guard rIdx + 1 < closeIdx,
            tokens[rIdx + 1].kind == .identifier(mainHeader.paramName)
        else {
            return nil
        }
        let afterExprIdx = rIdx + 2
        if afterExprIdx == closeIdx {
            // `return config` directly before `}`
        } else if afterExprIdx + 1 == closeIdx && tokens[afterExprIdx].kind == .symbol(";") {
            // `return config;` directly before `}`
        } else {
            return nil
        }

        // Verify `return` is at the start of its own line (only whitespace before it)
        let returnStart = tokens[rIdx].start
        let lineStart = source[..<returnStart].lastIndex(of: "\n").map { source.index(after: $0) } ?? source.startIndex
        let prefixOnLine = source[lineStart..<returnStart]
        guard prefixOnLine.allSatisfy({ $0 == " " || $0 == "\t" }) else { return nil }

        // Guard against unbraced control flow immediately preceding `return` (e.g. `if (x)\n  return config;`)
        if rIdx > mainHeader.openBraceIndex + 1 {
            let prev = tokens[rIdx - 1].kind
            if prev == .identifier("else") || prev == .symbol(")") {
                if prev == .identifier("else") { return nil }
                if isControlFlowCloseParen(at: rIdx - 1, in: tokens) { return nil }
            }
        }

        return JSInsertionPoint(
            lineStartIndex: lineStart,
            indent: String(prefixOnLine),
            paramName: mainHeader.paramName
        )
    }

    private static func locateMainFunction(in tokens: [JSToken]) -> MainFunctionHeader? {
        var i = 0
        while i < tokens.count {
            // Pattern 1: `function main(config, ...)`
            if tokens[i].kind == .identifier("function"),
                i + 2 < tokens.count,
                tokens[i + 1].kind == .identifier("main"),
                tokens[i + 2].kind == .symbol("("),
                let parsed = parseParamAndBodyBrace(parenOpen: i + 2, expectArrow: false, in: tokens)
            {
                return parsed
            }
            // Pattern 2: `(const|let|var) main = (config, ...) => {` or `= function(config) {`
            if tokens[i].kind == .identifier("const") || tokens[i].kind == .identifier("let") || tokens[i].kind == .identifier("var"),
                i + 3 < tokens.count,
                tokens[i + 1].kind == .identifier("main"),
                tokens[i + 2].kind == .other
            {
                if tokens[i + 3].kind == .symbol("("),
                    let parsed = parseParamAndBodyBrace(parenOpen: i + 3, expectArrow: true, in: tokens)
                {
                    return parsed
                }
                if tokens[i + 3].kind == .identifier("function"),
                    i + 4 < tokens.count,
                    tokens[i + 4].kind == .symbol("("),
                    let parsed = parseParamAndBodyBrace(parenOpen: i + 4, expectArrow: false, in: tokens)
                {
                    return parsed
                }
                if case .identifier(let param) = tokens[i + 3].kind,
                    i + 5 < tokens.count,
                    tokens[i + 4].kind == .arrow,
                    tokens[i + 5].kind == .symbol("{")
                {
                    return MainFunctionHeader(paramName: param, openBraceIndex: i + 5)
                }
            }
            i += 1
        }
        return nil
    }

    private static func parseParamAndBodyBrace(
        parenOpen: Int,
        expectArrow: Bool,
        in tokens: [JSToken]
    ) -> MainFunctionHeader? {
        guard parenOpen + 1 < tokens.count,
            case .identifier(let paramName) = tokens[parenOpen + 1].kind
        else {
            return nil
        }
        var depth = 0
        var closeParen: Int?
        var idx = parenOpen
        while idx < tokens.count {
            if tokens[idx].kind == .symbol("(") {
                depth += 1
            } else if tokens[idx].kind == .symbol(")") {
                depth -= 1
                if depth == 0 {
                    closeParen = idx
                    break
                }
            }
            idx += 1
        }
        guard let closeParen else { return nil }
        if expectArrow {
            guard closeParen + 2 < tokens.count,
                tokens[closeParen + 1].kind == .arrow,
                tokens[closeParen + 2].kind == .symbol("{")
            else {
                return nil
            }
            return MainFunctionHeader(paramName: paramName, openBraceIndex: closeParen + 2)
        } else {
            guard closeParen + 1 < tokens.count,
                tokens[closeParen + 1].kind == .symbol("{")
            else {
                return nil
            }
            return MainFunctionHeader(paramName: paramName, openBraceIndex: closeParen + 1)
        }
    }

    private static func isControlFlowCloseParen(at closeParenIdx: Int, in tokens: [JSToken]) -> Bool {
        var depth = 0
        var idx = closeParenIdx
        while idx >= 0 {
            if tokens[idx].kind == .symbol(")") {
                depth += 1
            } else if tokens[idx].kind == .symbol("(") {
                depth -= 1
                if depth == 0 {
                    guard idx > 0 else { return false }
                    let prev = tokens[idx - 1].kind
                    return prev == .identifier("if") || prev == .identifier("for") || prev == .identifier("while")
                }
            }
            idx -= 1
        }
        return false
    }
}
