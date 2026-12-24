import Foundation

struct ClashProcessRule: Equatable, Hashable {
    var processName: String
    var proxyName: String
}

enum ClashSyncOutcome: Equatable {
    case applied(backupURL: URL?, skippedProxies: [String])
    case manualFallback(format: ClashSyncFormat, snippet: String, issue: ProxyIssue)
}

enum ClashConfigSync {
    static let jsStartMarker = "// >>> TOKI-PROXY-LISTENERS START"
    static let jsEndMarker = "// <<< TOKI-PROXY-LISTENERS END"
    static let yamlStartMarker = "# >>> TOKI-PROXY-LISTENERS START"
    static let yamlEndMarker = "# <<< TOKI-PROXY-LISTENERS END"
    static let yamlRulesStartMarker = "# >>> TOKI-PROXY-RULES START"
    static let yamlRulesEndMarker = "# <<< TOKI-PROXY-RULES END"

    static let malformedMarkersIssue = ProxyIssue(
        "Existing Toki listener markers are incomplete or duplicated. Please paste the snippet manually.",
        "目标文件中的 Toki 标记块不完整或重复，请手动粘贴配置片段。"
    )
    static let complexJSStructureIssue = ProxyIssue(
        "The Clash JS script has multiple return branches or a custom structure. Please paste the snippet manually.",
        "目标 JS 脚本包含多个 return 分支或自定义结构，无法安全自动插入，请手动粘贴代码片段。"
    )
    static let complexYAMLStructureIssue = ProxyIssue(
        "The Clash YAML file has a complex listeners or rules structure or anchors. Please paste the snippet manually.",
        "目标 YAML 文件的 listeners 或 rules 结构较复杂或含锚点语法，无法安全自动改写，请手动粘贴配置片段。"
    )
    static let fileAccessIssue = ProxyIssue(
        "Cannot read or write the Clash configuration file. Check permissions or choose the file manually.",
        "无法读写 Clash 配置文件，请检查文件权限或重新选择文件。"
    )

    // MARK: - Sync Input Extraction & Signature

    struct SyncSignature: Equatable {
        struct ListenerSpec: Equatable {
            var listenerName: String
            var host: String
            var port: Int
            var proxyName: String
        }
        var listeners: [ListenerSpec]
        var rules: [ClashProcessRule]
    }

    static func signature(for config: ProxyConfiguration) -> SyncSignature {
        let listeners = sortedClashEndpoints(config.endpoints).compactMap { endpoint -> SyncSignature.ListenerSpec? in
            guard let binding = endpoint.clashBinding else { return nil }
            return SyncSignature.ListenerSpec(
                listenerName: binding.listenerName,
                host: endpoint.host,
                port: endpoint.port,
                proxyName: binding.proxyName
            )
        }
        let rules = extractProcessRules(endpoints: config.endpoints, applications: config.applications)
        return SyncSignature(listeners: listeners, rules: rules)
    }

    static func extractProcessRules(
        endpoints: [Endpoint],
        applications: [ProxyApplication]
    ) -> [ClashProcessRule] {
        var clashProxyByID = [UUID: String]()
        for endpoint in endpoints {
            if let binding = endpoint.clashBinding {
                clashProxyByID[endpoint.id] = binding.proxyName
            }
        }
        guard !clashProxyByID.isEmpty else { return [] }

        var seenProcesses = Set<String>()
        var result = [ClashProcessRule]()

        for app in applications where app.enabled {
            let enabledRules = app.rules.filter(\.enabled)
            guard !enabledRules.isEmpty else { continue }

            let proxyName: String? = {
                if let direct = clashProxyByID[app.endpointID],
                   enabledRules.contains(where: { $0.endpointID == nil || $0.endpointID == app.endpointID }) {
                    return direct
                }
                for rule in enabledRules {
                    let targetID = rule.endpointID ?? app.endpointID
                    if let proxy = clashProxyByID[targetID] {
                        return proxy
                    }
                }
                return nil
            }()
            guard let proxyName,
                  !proxyName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                  proxyName.rangeOfCharacter(from: .controlCharacters) == nil else { continue }

            let rawProcessNames = [app.executable] + app.helpers.map { ($0 as NSString).lastPathComponent }
            for raw in rawProcessNames {
                let name = raw.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !name.isEmpty,
                      !name.contains(","),
                      name.rangeOfCharacter(from: .controlCharacters) == nil else { continue }
                if seenProcesses.insert(name).inserted {
                    result.append(ClashProcessRule(processName: name, proxyName: proxyName))
                }
            }
        }
        return result
    }

    // MARK: - Public Sync API

    static func sync(
        endpoints: [Endpoint],
        applications: [ProxyApplication] = [],
        targetURL: URL,
        format: ClashSyncFormat,
        validProxyNames: Set<String>? = nil
    ) -> ClashSyncOutcome {
        let allClash = sortedClashEndpoints(endpoints)
        let allRules = extractProcessRules(endpoints: endpoints, applications: applications)
        var effectiveEndpoints = allClash
        var effectiveRules = allRules
        var skipped = [String]()
        var skippedSet = Set<String>()

        if format == .yaml, let validProxyNames {
            effectiveEndpoints = []
            for endpoint in allClash {
                guard let binding = endpoint.clashBinding else { continue }
                if validProxyNames.contains(binding.proxyName) {
                    effectiveEndpoints.append(endpoint)
                } else if skippedSet.insert(binding.proxyName).inserted {
                    skipped.append(binding.proxyName)
                }
            }
            effectiveRules = []
            for rule in allRules {
                if validProxyNames.contains(rule.proxyName) {
                    effectiveRules.append(rule)
                } else if skippedSet.insert(rule.proxyName).inserted {
                    skipped.append(rule.proxyName)
                }
            }
        }

        let fm = FileManager.default
        let fileExists = fm.fileExists(atPath: targetURL.path)
        var existingContent: String?

        if fileExists {
            do {
                existingContent = try String(contentsOf: targetURL, encoding: .utf8)
            } catch {
                return .manualFallback(
                    format: format,
                    snippet: fallbackSnippet(
                        endpoints: effectiveEndpoints,
                        rules: effectiveRules,
                        format: format,
                        includeYAMLHeader: true,
                        includeYAMLRulesHeader: true
                    ),
                    issue: fileAccessIssue
                )
            }
        }

        let transformResult: Result<String, ProxyIssue>
        switch format {
        case .javascript:
            transformResult = applyJS(to: existingContent, endpoints: effectiveEndpoints, rules: effectiveRules)
        case .yaml:
            transformResult = applyYAML(to: existingContent, endpoints: effectiveEndpoints, rules: effectiveRules)
        }

        let updatedContent: String
        switch transformResult {
        case .success(let text):
            updatedContent = text
        case .failure(let issue):
            let hasListenersKey = format == .yaml && (existingContent.map { containsTopLevelKey("listeners", in: $0) } ?? false)
            let hasRulesKey = format == .yaml && (existingContent.map { containsTopLevelKey("rules", in: $0) } ?? false)
            return .manualFallback(
                format: format,
                snippet: fallbackSnippet(
                    endpoints: effectiveEndpoints,
                    rules: effectiveRules,
                    format: format,
                    includeYAMLHeader: !hasListenersKey,
                    includeYAMLRulesHeader: !hasRulesKey
                ),
                issue: issue
            )
        }

        // If nothing existed and nothing to write, skip touching disk
        if !fileExists && effectiveEndpoints.isEmpty && effectiveRules.isEmpty {
            return .applied(backupURL: nil, skippedProxies: skipped)
        }
        // If unchanged, skip rewriting
        if let existingContent, existingContent == updatedContent {
            return .applied(backupURL: nil, skippedProxies: skipped)
        }

        do {
            let directory = targetURL.deletingLastPathComponent()
            try fm.createDirectory(at: directory, withIntermediateDirectories: true)

            var backupURL: URL?
            if fileExists, let existingContent {
                let backup = directory.appending(path: targetURL.lastPathComponent + ".toki.bak")
                try Data(existingContent.utf8).write(to: backup, options: .atomic)
                backupURL = backup
            }

            let tempURL = directory.appending(path: ".\(targetURL.lastPathComponent).toki-tmp-\(UUID().uuidString)")
            defer { try? fm.removeItem(at: tempURL) }
            try Data(updatedContent.utf8).write(to: tempURL, options: .withoutOverwriting)

            if fileExists {
                _ = try fm.replaceItemAt(targetURL, withItemAt: tempURL)
            } else {
                try fm.moveItem(at: tempURL, to: targetURL)
            }

            return .applied(backupURL: backupURL, skippedProxies: skipped)
        } catch {
            let hasListenersKey = format == .yaml && (existingContent.map { containsTopLevelKey("listeners", in: $0) } ?? false)
            let hasRulesKey = format == .yaml && (existingContent.map { containsTopLevelKey("rules", in: $0) } ?? false)
            return .manualFallback(
                format: format,
                snippet: fallbackSnippet(
                    endpoints: effectiveEndpoints,
                    rules: effectiveRules,
                    format: format,
                    includeYAMLHeader: !hasListenersKey,
                    includeYAMLRulesHeader: !hasRulesKey
                ),
                issue: fileAccessIssue
            )
        }
    }

    // MARK: - Block Renderers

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

    static func fallbackSnippet(
        endpoints: [Endpoint],
        applications: [ProxyApplication] = [],
        format: ClashSyncFormat,
        includeYAMLHeader: Bool = true,
        includeYAMLRulesHeader: Bool = true
    ) -> String {
        let rules = extractProcessRules(endpoints: endpoints, applications: applications)
        return fallbackSnippet(
            endpoints: endpoints,
            rules: rules,
            format: format,
            includeYAMLHeader: includeYAMLHeader,
            includeYAMLRulesHeader: includeYAMLRulesHeader
        )
    }

    static func fallbackSnippet(
        endpoints: [Endpoint],
        rules: [ClashProcessRule],
        format: ClashSyncFormat,
        includeYAMLHeader: Bool = true,
        includeYAMLRulesHeader: Bool = true
    ) -> String {
        switch format {
        case .javascript:
            return renderJSBlock(endpoints: endpoints, rules: rules, indent: "  ")
        case .yaml:
            var parts = [String]()
            let clashEndpoints = sortedClashEndpoints(endpoints)
            if !clashEndpoints.isEmpty || rules.isEmpty {
                let block = renderYAMLBlock(endpoints: clashEndpoints, indent: "  ")
                parts.append(includeYAMLHeader ? "listeners:\n\(block)" : block)
            }
            if !rules.isEmpty {
                let rulesBlock = renderYAMLRulesBlock(rules: rules, indent: "  ")
                parts.append(includeYAMLRulesHeader ? "rules:\n\(rulesBlock)" : rulesBlock)
            }
            return parts.joined(separator: "\n\n")
        }
    }

    // MARK: - JS Incremental Transform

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

    // MARK: - YAML Incremental Transform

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

    // MARK: - Helpers

    private static func sortedClashEndpoints(_ endpoints: [Endpoint]) -> [Endpoint] {
        endpoints
            .filter { $0.clashBinding != nil }
            .sorted { lhs, rhs in
                if lhs.port != rhs.port { return lhs.port < rhs.port }
                return (lhs.clashBinding?.listenerName ?? "") < (rhs.clashBinding?.listenerName ?? "")
            }
    }

    static func jsonQuoted(_ string: String) -> String {
        var result = "\""
        for scalar in string.unicodeScalars {
            switch scalar.value {
            case 0x22: result += "\\\""
            case 0x5C: result += "\\\\"
            case 0x08: result += "\\b"
            case 0x0C: result += "\\f"
            case 0x0A: result += "\\n"
            case 0x0D: result += "\\r"
            case 0x09: result += "\\t"
            case 0x2028: result += "\\u2028"
            case 0x2029: result += "\\u2029"
            case 0x00...0x1F:
                result += String(format: "\\u%04x", scalar.value)
            default:
                result.unicodeScalars.append(scalar)
            }
        }
        result += "\""
        return result
    }

    private static func leadingWhitespace(of line: String) -> String {
        String(line.prefix(while: { $0 == " " || $0 == "\t" }))
    }

    private static func collapseBlankLine(in lines: inout [String], around index: Int) {
        if index > 0 && index < lines.count,
           lines[index - 1].trimmingCharacters(in: .whitespaces).isEmpty,
           lines[index].trimmingCharacters(in: .whitespaces).isEmpty {
            lines.remove(at: index)
        }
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

    private static func detectYAMLSequenceIndent(in slice: ArraySlice<String>) -> String? {
        for line in slice {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("- ") {
                return leadingWhitespace(of: line)
            }
        }
        return nil
    }

    private static func containsTopLevelKey(_ key: String, in text: String) -> Bool {
        text.components(separatedBy: .newlines).contains { isTopLevelKeyLine(key, line: $0) }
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
              onlyReturn.depth == 1 else {
            return nil
        }

        // Verify the return statement is simply `return <paramName>;` (optional `;`) right before main's closing `}`
        let rIdx = onlyReturn.tokenIndex
        guard rIdx + 1 < closeIdx,
              tokens[rIdx + 1].kind == .identifier(mainHeader.paramName) else {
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

    private struct MainFunctionHeader {
        var paramName: String
        var openBraceIndex: Int
    }

    private static func locateMainFunction(in tokens: [JSToken]) -> MainFunctionHeader? {
        var i = 0
        while i < tokens.count {
            // Pattern 1: `function main(config, ...)`
            if tokens[i].kind == .identifier("function"),
               i + 2 < tokens.count,
               tokens[i + 1].kind == .identifier("main"),
               tokens[i + 2].kind == .symbol("("),
               let parsed = parseParamAndBodyBrace(parenOpen: i + 2, expectArrow: false, in: tokens) {
                return parsed
            }
            // Pattern 2: `(const|let|var) main = (config, ...) => {` or `= function(config) {`
            if (tokens[i].kind == .identifier("const") || tokens[i].kind == .identifier("let") || tokens[i].kind == .identifier("var")),
               i + 3 < tokens.count,
               tokens[i + 1].kind == .identifier("main"),
               tokens[i + 2].kind == .other {
                if tokens[i + 3].kind == .symbol("("),
                   let parsed = parseParamAndBodyBrace(parenOpen: i + 3, expectArrow: true, in: tokens) {
                    return parsed
                }
                if tokens[i + 3].kind == .identifier("function"),
                   i + 4 < tokens.count,
                   tokens[i + 4].kind == .symbol("("),
                   let parsed = parseParamAndBodyBrace(parenOpen: i + 4, expectArrow: false, in: tokens) {
                    return parsed
                }
                if case .identifier(let param) = tokens[i + 3].kind,
                   i + 5 < tokens.count,
                   tokens[i + 4].kind == .arrow,
                   tokens[i + 5].kind == .symbol("{") {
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
              case .identifier(let paramName) = tokens[parenOpen + 1].kind else {
            return nil
        }
        var depth = 0
        var closeParen: Int?
        var idx = parenOpen
        while idx < tokens.count {
            if tokens[idx].kind == .symbol("(") { depth += 1 }
            else if tokens[idx].kind == .symbol(")") {
                depth -= 1
                if depth == 0 { closeParen = idx; break }
            }
            idx += 1
        }
        guard let closeParen else { return nil }
        if expectArrow {
            guard closeParen + 2 < tokens.count,
                  tokens[closeParen + 1].kind == .arrow,
                  tokens[closeParen + 2].kind == .symbol("{") else {
                return nil
            }
            return MainFunctionHeader(paramName: paramName, openBraceIndex: closeParen + 2)
        } else {
            guard closeParen + 1 < tokens.count,
                  tokens[closeParen + 1].kind == .symbol("{") else {
                return nil
            }
            return MainFunctionHeader(paramName: paramName, openBraceIndex: closeParen + 1)
        }
    }

    private static func isControlFlowCloseParen(at closeParenIdx: Int, in tokens: [JSToken]) -> Bool {
        var depth = 0
        var idx = closeParenIdx
        while idx >= 0 {
            if tokens[idx].kind == .symbol(")") { depth += 1 }
            else if tokens[idx].kind == .symbol("(") {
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
