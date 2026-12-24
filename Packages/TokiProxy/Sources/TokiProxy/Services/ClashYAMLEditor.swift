import Foundation

extension ClashConfigSync {
    // MARK: - YAML Block Renderers & Incremental Transform

    static func renderYAMLBlock(endpoints: [Endpoint], indent: String = "  ") -> String {
        let items = sortedClashEndpoints(endpoints)
        let subIndent = indent + "  "
        var lines = [String]()
        lines.append(yamlStartMarker)
        for endpoint in items {
            guard let binding = endpoint.clashBinding else { continue }
            lines.append("\(indent)- name: \(binding.listenerName)")
            lines.append("\(subIndent)type: mixed")
            lines.append("\(subIndent)listen: \(endpoint.host)")
            lines.append("\(subIndent)port: \(endpoint.port)")
            lines.append("\(subIndent)proxy: \(jsonQuoted(binding.proxyName))")
        }
        lines.append(yamlEndMarker)
        return lines.joined(separator: "\n")
    }

    static func renderYAMLRulesBlock(rules: [ClashProcessRule], indent: String = "  ") -> String {
        var lines = [String]()
        lines.append(yamlRulesStartMarker)
        for rule in rules {
            // Double-quote the entire YAML string scalar so Mihomo receives the exact rule
            // without literal quotes around the proxy name, while remaining YAML 1.2 safe.
            let ruleString = "PROCESS-NAME,\(rule.processName),\(rule.proxyName)"
            lines.append("\(indent)- \(jsonQuoted(ruleString))")
        }
        lines.append(yamlRulesEndMarker)
        return lines.joined(separator: "\n")
    }

    static func applyYAML(
        to content: String?,
        endpoints: [Endpoint],
        applications: [ProxyApplication]
    ) -> Result<String, ProxyIssue> {
        let rules = extractProcessRules(endpoints: endpoints, applications: applications)
        return applyYAML(to: content, endpoints: endpoints, rules: rules)
    }

    static func applyYAML(
        to content: String?,
        endpoints: [Endpoint],
        rules: [ClashProcessRule] = []
    ) -> Result<String, ProxyIssue> {
        let clashEndpoints = sortedClashEndpoints(endpoints)

        let afterListeners: String
        switch applyYAMLSection(
            to: content,
            key: "listeners",
            startMarker: yamlStartMarker,
            endMarker: yamlEndMarker,
            isEmpty: clashEndpoints.isEmpty,
            prepend: false,
            render: { indent in renderYAMLBlock(endpoints: clashEndpoints, indent: indent) }
        ) {
        case .success(let text):
            afterListeners = text
        case .failure(let issue):
            return .failure(issue)
        }

        return applyYAMLSection(
            to: afterListeners.isEmpty && content == nil ? nil : afterListeners,
            key: "rules",
            startMarker: yamlRulesStartMarker,
            endMarker: yamlRulesEndMarker,
            isEmpty: rules.isEmpty,
            prepend: true,
            render: { indent in renderYAMLRulesBlock(rules: rules, indent: indent) }
        )
    }

    static func containsTopLevelKey(_ key: String, in text: String) -> Bool {
        text.components(separatedBy: .newlines).contains { isTopLevelKeyLine(key, line: $0) }
    }

    private static func applyYAMLSection(
        to content: String?,
        key: String,
        startMarker: String,
        endMarker: String,
        isEmpty: Bool,
        prepend: Bool,
        render: (String) -> String
    ) -> Result<String, ProxyIssue> {
        let normalized = content?.replacingOccurrences(of: "\r\n", with: "\n")

        if let normalized {
            let lines = normalized.components(separatedBy: "\n")
            let starts = lines.indices.filter { lines[$0].trimmingCharacters(in: .whitespaces) == startMarker }
            let ends = lines.indices.filter { lines[$0].trimmingCharacters(in: .whitespaces) == endMarker }

            if !starts.isEmpty || !ends.isEmpty {
                guard starts.count == 1, ends.count == 1, starts[0] < ends[0] else {
                    return .failure(malformedMarkersIssue)
                }
                let startIdx = starts[0]
                let endIdx = ends[0]
                var updatedLines = lines

                if isEmpty {
                    updatedLines.removeSubrange(startIdx...endIdx)
                    removeEmptyTopLevelKeyIfNeeded(key, in: &updatedLines, near: startIdx)
                    collapseBlankLine(in: &updatedLines, around: min(startIdx, updatedLines.count))
                } else {
                    let indent = detectYAMLSequenceIndent(in: lines[startIdx...endIdx]) ?? "  "
                    let blockLines = render(indent).components(separatedBy: "\n")
                    updatedLines.replaceSubrange(startIdx...endIdx, with: blockLines)
                }
                return .success(updatedLines.joined(separator: "\n"))
            }
        }

        // First-time insertion
        if isEmpty {
            return .success(normalized ?? "")
        }

        guard let normalized, !normalized.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            return .success("\(key):\n" + render("  ") + "\n")
        }

        var lines = normalized.components(separatedBy: "\n")
        let hadTrailingNewline = lines.last == ""
        if hadTrailingNewline { lines.removeLast() }

        let keyIndices = lines.indices.filter { isTopLevelKeyLine(key, line: lines[$0]) }
        if keyIndices.count > 1 {
            return .failure(complexYAMLStructureIssue)
        }

        guard let keyIndex = keyIndices.first else {
            while lines.last?.trimmingCharacters(in: .whitespaces).isEmpty == true {
                lines.removeLast()
            }
            if !lines.isEmpty { lines.append("") }
            lines.append("\(key):")
            lines.append(contentsOf: render("  ").components(separatedBy: "\n"))
            return .success(lines.joined(separator: "\n") + "\n")
        }

        let keyLine = lines[keyIndex]
        let inlineValue = extractYAMLInlineValue(afterKey: key, from: keyLine)

        if inlineValue == "[]" || inlineValue == "[ ]" {
            lines[keyIndex] = "\(key):"
            let blockLines = render("  ").components(separatedBy: "\n")
            lines.insert(contentsOf: blockLines, at: keyIndex + 1)
            return .success(lines.joined(separator: "\n") + (hadTrailingNewline ? "\n" : ""))
        }

        guard inlineValue.isEmpty || inlineValue == "null" || inlineValue == "~" else {
            return .failure(complexYAMLStructureIssue)
        }

        // Scan existing section until next top-level key or EOF
        var sectionEnd = lines.count
        var lastContentIndex = keyIndex
        var itemIndent: String?

        for i in (keyIndex + 1)..<lines.count {
            let raw = lines[i]
            let trimmed = raw.trimmingCharacters(in: .whitespaces)
            if trimmed.isEmpty || trimmed.hasPrefix("#") {
                continue
            }
            let indent = leadingWhitespace(of: raw)
            // Next top-level key (indent == 0 and not a sequence item "- ")
            if indent.isEmpty && !trimmed.hasPrefix("- ") && trimmed != "-" {
                sectionEnd = i
                break
            }

            if containsUnsafeYAMLSyntax(trimmed) {
                return .failure(complexYAMLStructureIssue)
            }

            if itemIndent == nil {
                guard trimmed.hasPrefix("- ") || trimmed == "-" else {
                    return .failure(complexYAMLStructureIssue)
                }
                itemIndent = indent
            } else if indent.count < itemIndent!.count {
                return .failure(complexYAMLStructureIssue)
            }

            lastContentIndex = i
        }

        let resolvedIndent = itemIndent ?? "  "
        let blockLines = render(resolvedIndent).components(separatedBy: "\n")
        let insertAt = prepend ? (keyIndex + 1) : min(lastContentIndex + 1, sectionEnd)
        lines.insert(contentsOf: blockLines, at: insertAt)
        return .success(lines.joined(separator: "\n") + (hadTrailingNewline ? "\n" : ""))
    }

    private static func detectYAMLSequenceIndent(in slice: ArraySlice<String>) -> String? {
        for line in slice {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("- ") {
                return leadingWhitespace(of: line)
            }
        }
        return nil
    }

    private static func isTopLevelKeyLine(_ key: String, line: String) -> Bool {
        guard line.hasPrefix("\(key):") else { return false }
        let rest = line.dropFirst(key.count + 1)
        return rest.isEmpty || rest.first?.isWhitespace == true || rest.first == "#"
    }

    private static func extractYAMLInlineValue(afterKey key: String, from line: String) -> String {
        guard line.hasPrefix(key + ":") else { return "" }
        var rest = String(line.dropFirst(key.count + 1)).trimmingCharacters(in: .whitespaces)
        if let comment = rest.range(of: " #") ?? rest.range(of: "\t#") {
            rest = String(rest[..<comment.lowerBound]).trimmingCharacters(in: .whitespaces)
        } else if rest.hasPrefix("#") {
            rest = ""
        }
        return rest
    }

    private static func containsUnsafeYAMLSyntax(_ trimmedLine: String) -> Bool {
        if trimmedLine.hasPrefix("<<:") || trimmedLine.hasPrefix("&") || trimmedLine.hasPrefix("*") {
            return true
        }
        if trimmedLine.hasPrefix("[") || trimmedLine.hasPrefix("|") || trimmedLine.hasPrefix(">") {
            return true
        }
        if let colon = trimmedLine.firstIndex(of: ":") {
            let after = trimmedLine[trimmedLine.index(after: colon)...].trimmingCharacters(in: .whitespaces)
            if after.hasPrefix("&") || after.hasPrefix("*") {
                return true
            }
        }
        if trimmedLine.hasPrefix("- ") {
            let afterDash = trimmedLine.dropFirst(2).trimmingCharacters(in: .whitespaces)
            if afterDash.hasPrefix("&") || afterDash.hasPrefix("*") || afterDash.hasPrefix("[") {
                return true
            }
        }
        return false
    }

    private static func removeEmptyTopLevelKeyIfNeeded(_ key: String, in lines: inout [String], near index: Int) {
        var keyIdx: Int?
        var i = min(index, lines.count) - 1
        while i >= 0 {
            let trimmed = lines[i].trimmingCharacters(in: .whitespaces)
            if !trimmed.isEmpty && !trimmed.hasPrefix("#") {
                if isTopLevelKeyLine(key, line: lines[i]) {
                    keyIdx = i
                }
                break
            }
            i -= 1
        }
        guard let keyIdx else { return }

        var hasOtherItems = false
        for j in (keyIdx + 1)..<lines.count {
            let raw = lines[j]
            let trimmed = raw.trimmingCharacters(in: .whitespaces)
            if trimmed.isEmpty || trimmed.hasPrefix("#") { continue }
            let indent = leadingWhitespace(of: raw)
            if indent.isEmpty && !trimmed.hasPrefix("- ") && trimmed != "-" {
                break
            }
            hasOtherItems = true
            break
        }

        if !hasOtherItems {
            lines.remove(at: keyIdx)
            while lines.last?.trimmingCharacters(in: .whitespaces).isEmpty == true && lines.count > 1 {
                lines.removeLast()
            }
        }
    }
}
