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
                    enabledRules.contains(where: { $0.endpointID == nil || $0.endpointID == app.endpointID })
                {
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
                proxyName.rangeOfCharacter(from: .controlCharacters) == nil
            else { continue }

            let rawProcessNames = [app.executable] + app.helpers.map { ($0 as NSString).lastPathComponent }
            for raw in rawProcessNames {
                let name = raw.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !name.isEmpty,
                    !name.contains(","),
                    name.rangeOfCharacter(from: .controlCharacters) == nil
                else { continue }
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

    // MARK: - Shared Helpers

    static func sortedClashEndpoints(_ endpoints: [Endpoint]) -> [Endpoint] {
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

    static func leadingWhitespace(of line: String) -> String {
        String(line.prefix(while: { $0 == " " || $0 == "\t" }))
    }

    static func collapseBlankLine(in lines: inout [String], around index: Int) {
        if index > 0 && index < lines.count,
            lines[index - 1].trimmingCharacters(in: .whitespaces).isEmpty,
            lines[index].trimmingCharacters(in: .whitespaces).isEmpty
        {
            lines.remove(at: index)
        }
    }
}
