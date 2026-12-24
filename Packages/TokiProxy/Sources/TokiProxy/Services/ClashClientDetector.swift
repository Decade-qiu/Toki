import AppKit
import Foundation

extension ClashClientKind {
    var displayName: String {
        switch self {
        case .clashVergeRev: return "Clash Verge Rev"
        case .clashParty: return "Clash Party"
        case .clashNyanpasu: return "Clash Nyanpasu"
        case .clashXMeta: return "ClashX Meta"
        case .custom: return "Custom"
        }
    }

    var supportsJavaScript: Bool {
        self != .clashXMeta
    }

    var defaultSyncFormat: ClashSyncFormat {
        supportsJavaScript ? .javascript : .yaml
    }

    var defaultControllerPort: Int {
        switch self {
        case .clashVergeRev, .clashNyanpasu, .custom: return 9097
        case .clashParty, .clashXMeta: return 9090
        }
    }

    var priority: Int {
        switch self {
        case .clashVergeRev: return 1
        case .clashParty: return 2
        case .clashNyanpasu: return 3
        case .clashXMeta: return 4
        case .custom: return 5
        }
    }
}

struct DetectedClashClient: Identifiable, Equatable {
    var id: String { "\(kind.rawValue):\(rootDirectory.path)" }
    var kind: ClashClientKind
    var rootDirectory: URL
    var targetFile: URL
    var targetFileExists: Bool
    var syncFormat: ClashSyncFormat
    var controllerHost: String
    var controllerPort: Int
    var controllerSecret: String?
    var controllerDetectedFromConfig: Bool
    var isRunning: Bool
    var controllerReachable: Bool = false
}

enum ClashClientDetector {
    struct RunningAppInfo: Equatable {
        var bundleIdentifier: String?
        var localizedName: String?
    }

    struct Environment {
        var homeDirectory: URL
        var runningApps: () -> [RunningAppInfo]
        var fileExists: (URL) -> Bool
        var isDirectory: (URL) -> Bool
        var readText: (URL) -> String?
        var listDirectory: (URL) -> [URL]
        var clashXSelectedConfig: () -> String?

        static var live: Environment {
            let fm = FileManager.default
            return Environment(
                homeDirectory: fm.homeDirectoryForCurrentUser,
                runningApps: {
                    NSWorkspace.shared.runningApplications.map {
                        RunningAppInfo(bundleIdentifier: $0.bundleIdentifier, localizedName: $0.localizedName)
                    }
                },
                fileExists: { fm.fileExists(atPath: $0.path) },
                isDirectory: { url in
                    var dir: ObjCBool = false
                    return fm.fileExists(atPath: url.path, isDirectory: &dir) && dir.boolValue
                },
                readText: { try? String(contentsOf: $0, encoding: .utf8) },
                listDirectory: {
                    (try? fm.contentsOfDirectory(at: $0, includingPropertiesForKeys: nil, options: .skipsHiddenFiles)) ?? []
                },
                clashXSelectedConfig: {
                    UserDefaults(suiteName: "com.metacubex.ClashX.meta")?.string(forKey: "selectConfigName")
                }
            )
        }
    }

    static func format(for url: URL, fallback: ClashSyncFormat = .javascript) -> ClashSyncFormat {
        switch url.pathExtension.lowercased() {
        case "js", "mjs", "cjs": return .javascript
        case "yaml", "yml": return .yaml
        default: return fallback
        }
    }

    static func sort(_ clients: [DetectedClashClient]) -> [DetectedClashClient] {
        clients.sorted { lhs, rhs in
            let lScore = (lhs.isRunning ? 2 : 0) + (lhs.controllerReachable ? 1 : 0)
            let rScore = (rhs.isRunning ? 2 : 0) + (rhs.controllerReachable ? 1 : 0)
            if lScore != rScore { return lScore > rScore }
            return lhs.kind.priority < rhs.kind.priority
        }
    }

    static func detect(environment: Environment = .live) -> [DetectedClashClient] {
        let running = environment.runningApps()
        let appSupport = environment.homeDirectory.appending(path: "Library/Application Support")
        var detected = [DetectedClashClient]()

        if let verge = detectVergeRev(appSupport: appSupport, running: running, env: environment) {
            detected.append(verge)
        }
        if let party = detectClashParty(appSupport: appSupport, running: running, env: environment) {
            detected.append(party)
        }
        if let nyanpasu = detectNyanpasu(appSupport: appSupport, running: running, env: environment) {
            detected.append(nyanpasu)
        }
        if let clashX = detectClashXMeta(home: environment.homeDirectory, running: running, env: environment) {
            detected.append(clashX)
        }

        return sort(detected)
    }

    // MARK: - Per-Client Detection

    private static func detectVergeRev(appSupport: URL, running: [RunningAppInfo], env: Environment) -> DetectedClashClient? {
        let root = appSupport.appending(path: "io.github.clash-verge-rev.clash-verge-rev")
        let isRunning = matchesRunning(running, patterns: ["clash-verge", "clash verge"])
        let dirExists = env.isDirectory(root)
        guard dirExists || isRunning else { return nil }

        let controller = firstController(
            in: [
                root.appending(path: "config.yaml"),
                root.appending(path: "clash-verge.yaml"),
                root.appending(path: "verge.yaml"),
            ],
            defaultPort: ClashClientKind.clashVergeRev.defaultControllerPort,
            env: env
        )

        let scriptFileName =
            env.readText(root.appending(path: "profiles.yaml"))
            .flatMap(parseVergeStyleScriptFile(from:)) ?? "Script.js"
        let targetFile = resolveChildFile(root.appending(path: "profiles"), fileName: scriptFileName)

        return DetectedClashClient(
            kind: .clashVergeRev,
            rootDirectory: root,
            targetFile: targetFile,
            targetFileExists: env.fileExists(targetFile),
            syncFormat: .javascript,
            controllerHost: controller.host,
            controllerPort: controller.port,
            controllerSecret: controller.secret,
            controllerDetectedFromConfig: controller.detected,
            isRunning: isRunning
        )
    }

    private static func detectClashParty(appSupport: URL, running: [RunningAppInfo], env: Environment) -> DetectedClashClient? {
        let candidates = [
            appSupport.appending(path: "mihomo-party"),
            appSupport.appending(path: "clash-party"),
        ]
        let isRunning = matchesRunning(running, patterns: ["mihomo-party", "clash-party", "mihomo party", "clash party"])
        let existingRoot = candidates.first(where: env.isDirectory)
        guard let root = existingRoot ?? (isRunning ? candidates[0] : nil) else { return nil }

        let controller = firstController(
            in: [
                root.appending(path: "work/config.yaml"),
                root.appending(path: "mihomo.yaml"),
                root.appending(path: "config.yaml"),
            ],
            defaultPort: ClashClientKind.clashParty.defaultControllerPort,
            env: env
        )

        let overrideDir = root.appending(path: "override")
        var targetFile: URL?
        if let overrideYAML = env.readText(root.appending(path: "override.yaml")),
            let fileName = parsePartyOverrideScriptFile(from: overrideYAML)
        {
            targetFile = resolveChildFile(overrideDir, fileName: fileName)
        }
        if targetFile == nil {
            let existingScripts = env.listDirectory(overrideDir)
                .filter { $0.pathExtension.lowercased() == "js" }
                .sorted { $0.lastPathComponent.localizedStandardCompare($1.lastPathComponent) == .orderedAscending }
            targetFile = existingScripts.first ?? overrideDir.appending(path: "toki-listeners.js")
        }
        let resolvedTarget = targetFile!

        return DetectedClashClient(
            kind: .clashParty,
            rootDirectory: root,
            targetFile: resolvedTarget,
            targetFileExists: env.fileExists(resolvedTarget),
            syncFormat: .javascript,
            controllerHost: controller.host,
            controllerPort: controller.port,
            controllerSecret: controller.secret,
            controllerDetectedFromConfig: controller.detected,
            isRunning: isRunning
        )
    }

    private static func detectNyanpasu(appSupport: URL, running: [RunningAppInfo], env: Environment) -> DetectedClashClient? {
        let root = appSupport.appending(path: "io.github.keiko233.clash-nyanpasu")
        let isRunning = matchesRunning(running, patterns: ["nyanpasu"])
        let dirExists = env.isDirectory(root)
        guard dirExists || isRunning else { return nil }

        let controller = firstController(
            in: [
                root.appending(path: "clash-config.yaml"),
                root.appending(path: "config.yaml"),
                root.appending(path: "nyanpasu-config.yaml"),
            ],
            defaultPort: ClashClientKind.clashNyanpasu.defaultControllerPort,
            env: env
        )

        let scriptFileName =
            env.readText(root.appending(path: "profiles.yaml"))
            .flatMap(parseVergeStyleScriptFile(from:)) ?? "Script.js"
        let targetFile = resolveChildFile(root.appending(path: "profiles"), fileName: scriptFileName)

        return DetectedClashClient(
            kind: .clashNyanpasu,
            rootDirectory: root,
            targetFile: targetFile,
            targetFileExists: env.fileExists(targetFile),
            syncFormat: .javascript,
            controllerHost: controller.host,
            controllerPort: controller.port,
            controllerSecret: controller.secret,
            controllerDetectedFromConfig: controller.detected,
            isRunning: isRunning
        )
    }

    private static func detectClashXMeta(home: URL, running: [RunningAppInfo], env: Environment) -> DetectedClashClient? {
        let candidates = [
            home.appending(path: ".config/clash"),
            home.appending(path: ".config/clash.meta"),
        ]
        let isRunning = matchesRunning(running, patterns: ["clashx"])
        let existingRoots = candidates.filter(env.isDirectory)
        guard !existingRoots.isEmpty || isRunning else { return nil }

        let selectedName = env.clashXSelectedConfig()?.trimmingCharacters(in: .whitespacesAndNewlines)
        let root =
            existingRoots.first(where: { findClashXYAML(in: $0, selectedName: selectedName, env: env) != nil })
            ?? existingRoots.first
            ?? candidates[0]

        let targetFile =
            findClashXYAML(in: root, selectedName: selectedName, env: env)
            ?? root.appending(path: "config.yaml")

        let controller = firstController(
            in: [targetFile, root.appending(path: "config.yaml")],
            defaultPort: ClashClientKind.clashXMeta.defaultControllerPort,
            env: env
        )

        return DetectedClashClient(
            kind: .clashXMeta,
            rootDirectory: root,
            targetFile: targetFile,
            targetFileExists: env.fileExists(targetFile),
            syncFormat: .yaml,
            controllerHost: controller.host,
            controllerPort: controller.port,
            controllerSecret: controller.secret,
            controllerDetectedFromConfig: controller.detected,
            isRunning: isRunning
        )
    }

    private static func findClashXYAML(in root: URL, selectedName: String?, env: Environment) -> URL? {
        if let selectedName, !selectedName.isEmpty {
            let directCandidates = [
                root.appending(path: selectedName),
                root.appending(path: selectedName + ".yaml"),
                root.appending(path: selectedName + ".yml"),
            ]
            if let match = directCandidates.first(where: env.fileExists) {
                return match
            }
        }
        for name in ["config.yaml", "config.yml"] {
            let url = root.appending(path: name)
            if env.fileExists(url) { return url }
        }
        return env.listDirectory(root)
            .filter {
                let ext = $0.pathExtension.lowercased()
                return (ext == "yaml" || ext == "yml") && !$0.lastPathComponent.hasSuffix(".toki.bak")
            }
            .sorted { $0.lastPathComponent.localizedStandardCompare($1.lastPathComponent) == .orderedAscending }
            .first
    }

    private static func matchesRunning(_ running: [RunningAppInfo], patterns: [String]) -> Bool {
        running.contains { app in
            let fields = [app.bundleIdentifier, app.localizedName].compactMap { $0?.lowercased() }
            return patterns.contains { pattern in fields.contains { $0.contains(pattern) } }
        }
    }

    private static func resolveChildFile(_ directory: URL, fileName: String) -> URL {
        if fileName.hasPrefix("/") {
            return URL(fileURLWithPath: fileName)
        }
        return directory.appending(path: fileName)
    }

    // MARK: - Lightweight YAML Parsing

    private struct ParsedController {
        var host: String
        var port: Int
        var secret: String?
        var detected: Bool
    }

    private static func firstController(in files: [URL], defaultPort: Int, env: Environment) -> ParsedController {
        var host: String?
        var port: Int?
        var secret: String?
        var detected = false

        for url in files {
            guard let text = env.readText(url) else { continue }
            let parsed = parseControllerConfig(from: text)
            if host == nil, let h = parsed.host { host = h }
            if port == nil, let p = parsed.port {
                port = p
                detected = true
            }
            if secret == nil, let s = parsed.secret, !s.isEmpty { secret = s }
        }

        return ParsedController(
            host: host ?? "127.0.0.1",
            port: port ?? defaultPort,
            secret: secret,
            detected: detected
        )
    }

    static func parseControllerConfig(from yaml: String) -> (host: String?, port: Int?, secret: String?) {
        var host: String?
        var port: Int?
        var secret: String?

        for rawLine in yaml.components(separatedBy: .newlines) {
            // Only match top-level keys (no leading whitespace)
            guard let first = rawLine.first, !first.isWhitespace, first != "#" else { continue }
            guard let colon = rawLine.firstIndex(of: ":") else { continue }
            let key = rawLine[..<colon].trimmingCharacters(in: .whitespaces)
            let valueStart = rawLine.index(after: colon)
            let rawValue = String(rawLine[valueStart...])
            let value = parseYAMLScalar(rawValue)

            if key == "external-controller", let value, !value.isEmpty {
                if let parsed = parseHostPort(value) {
                    host = parsed.host
                    port = parsed.port
                }
            } else if key == "secret", let value, !value.isEmpty {
                secret = value
            }
        }
        return (host, port, secret)
    }

    static func parseHostPort(_ raw: String) -> (host: String, port: Int)? {
        var text = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if text.lowercased().hasPrefix("http://") {
            text = String(text.dropFirst(7))
        } else if text.lowercased().hasPrefix("https://") {
            text = String(text.dropFirst(8))
        }
        if let slash = text.firstIndex(of: "/") {
            text = String(text[..<slash])
        }
        guard !text.isEmpty else { return nil }

        if text.hasPrefix("[") {
            guard let close = text.firstIndex(of: "]") else { return nil }
            let hostPart = String(text[text.index(after: text.startIndex)..<close])
            let rest = text[text.index(after: close)...]
            guard rest.hasPrefix(":"), let port = Int(rest.dropFirst()), (1...65535).contains(port) else { return nil }
            let normalized = (hostPart == "::" || hostPart.isEmpty) ? "::1" : hostPart
            return (normalized, port)
        }

        if text.hasPrefix(":") {
            guard let port = Int(text.dropFirst()), (1...65535).contains(port) else { return nil }
            return ("127.0.0.1", port)
        }

        guard let colon = text.lastIndex(of: ":") else { return nil }
        let hostPart = String(text[..<colon]).trimmingCharacters(in: .whitespaces)
        guard let port = Int(text[text.index(after: colon)...]), (1...65535).contains(port) else { return nil }
        let normalized = (hostPart.isEmpty || hostPart == "0.0.0.0") ? "127.0.0.1" : hostPart
        return (normalized, port)
    }

    static func parseVergeStyleScriptFile(from profilesYAML: String) -> String? {
        let lines = profilesYAML.components(separatedBy: .newlines)
        var chainedUIDs = Set<String>()
        var inChain = false
        var inItems = false

        var items = [ProfileItemFields]()
        var current: ProfileItemFields?

        for rawLine in lines {
            let trimmed = rawLine.trimmingCharacters(in: .whitespaces)
            if trimmed.isEmpty || trimmed.hasPrefix("#") { continue }
            let indent = rawLine.prefix(while: { $0 == " " || $0 == "\t" }).count

            if indent == 0 {
                if let item = current {
                    items.append(item)
                    current = nil
                }
                inChain = false
                inItems = false
                if trimmed.hasPrefix("chain:") {
                    inChain = true
                    let inline = String(trimmed.dropFirst(6)).trimmingCharacters(in: .whitespaces)
                    if inline.hasPrefix("[") && inline.hasSuffix("]") {
                        let inner = inline.dropFirst().dropLast()
                        for part in inner.split(separator: ",") {
                            if let val = parseYAMLScalar(String(part)), !val.isEmpty {
                                chainedUIDs.insert(val)
                            }
                        }
                    }
                } else if trimmed.hasPrefix("items:") {
                    inItems = true
                }
                continue
            }

            if inChain, trimmed.hasPrefix("-") {
                if let val = parseYAMLScalar(String(trimmed.dropFirst())), !val.isEmpty {
                    chainedUIDs.insert(val)
                }
            } else if inItems {
                if trimmed.hasPrefix("- ") {
                    if let item = current { items.append(item) }
                    current = ProfileItemFields()
                    let remainder = String(trimmed.dropFirst(2))
                    applyProfileField(remainder, to: &current!)
                } else if current != nil {
                    applyProfileField(trimmed, to: &current!)
                }
            }
        }
        if let item = current { items.append(item) }

        let scriptItems = items.filter { item in
            let typeLower = item.type?.lowercased() ?? ""
            let isScriptType = typeLower == "script" || typeLower == "javascript"
            let hasJSFile = item.file?.lowercased().hasSuffix(".js") == true
            return (isScriptType || hasJSFile) && item.file != nil
        }

        // Priority: explicit uid "Script", then referenced in top-level chain, then first script item
        if let global = scriptItems.first(where: { $0.uid == "Script" }) { return global.file }
        if let chained = scriptItems.first(where: { item in item.uid.map(chainedUIDs.contains) == true }) { return chained.file }
        return scriptItems.first?.file
    }

    static func parsePartyOverrideScriptFile(from overrideYAML: String) -> String? {
        let lines = overrideYAML.components(separatedBy: .newlines)
        struct OverrideItem {
            var id: String?
            var ext: String?
            var isGlobal: Bool = false
        }
        var items = [OverrideItem]()
        var current: OverrideItem?
        var inItems = false

        for rawLine in lines {
            let trimmed = rawLine.trimmingCharacters(in: .whitespaces)
            if trimmed.isEmpty || trimmed.hasPrefix("#") { continue }
            let indent = rawLine.prefix(while: { $0 == " " || $0 == "\t" }).count
            if indent == 0 {
                if let item = current {
                    items.append(item)
                    current = nil
                }
                inItems = trimmed.hasPrefix("items:")
                continue
            }
            guard inItems else { continue }
            let pairText: String
            if trimmed.hasPrefix("- ") {
                if let item = current { items.append(item) }
                current = OverrideItem()
                pairText = String(trimmed.dropFirst(2))
            } else {
                pairText = trimmed
            }
            guard current != nil, let colon = pairText.firstIndex(of: ":") else { continue }
            let key = pairText[..<colon].trimmingCharacters(in: .whitespaces)
            let val = parseYAMLScalar(String(pairText[pairText.index(after: colon)...]))
            switch key {
            case "id": current?.id = val
            case "ext": current?.ext = val?.lowercased()
            case "global": current?.isGlobal = (val?.lowercased() == "true")
            default: break
            }
        }
        if let item = current { items.append(item) }

        let jsItems = items.filter { $0.ext == "js" && ($0.id?.isEmpty == false) }
        if let globalJS = jsItems.first(where: \.isGlobal), let id = globalJS.id {
            return id.hasSuffix(".js") ? id : "\(id).js"
        }
        if let firstJS = jsItems.first, let id = firstJS.id {
            return id.hasSuffix(".js") ? id : "\(id).js"
        }
        return nil
    }

    private static func applyProfileField(_ line: String, to item: inout ProfileItemFields) {
        guard let colon = line.firstIndex(of: ":") else { return }
        let key = line[..<colon].trimmingCharacters(in: .whitespaces)
        let val = parseYAMLScalar(String(line[line.index(after: colon)...]))
        switch key {
        case "uid": item.uid = val
        case "type": item.type = val
        case "file": item.file = val
        default: break
        }
    }

    private static func parseYAMLScalar(_ raw: String) -> String? {
        let trimmed = raw.trimmingCharacters(in: .whitespaces)
        guard !trimmed.isEmpty else { return nil }

        if trimmed.hasPrefix("\"") {
            var result = ""
            var escaped = false
            var index = trimmed.index(after: trimmed.startIndex)
            while index < trimmed.endIndex {
                let ch = trimmed[index]
                if escaped {
                    switch ch {
                    case "n": result.append("\n")
                    case "t": result.append("\t")
                    case "\"": result.append("\"")
                    case "\\": result.append("\\")
                    default: result.append(ch)
                    }
                    escaped = false
                } else if ch == "\\" {
                    escaped = true
                } else if ch == "\"" {
                    return result
                } else {
                    result.append(ch)
                }
                index = trimmed.index(after: index)
            }
            return result
        }

        if trimmed.hasPrefix("'") {
            var result = ""
            var index = trimmed.index(after: trimmed.startIndex)
            while index < trimmed.endIndex {
                let ch = trimmed[index]
                if ch == "'" {
                    let next = trimmed.index(after: index)
                    if next < trimmed.endIndex && trimmed[next] == "'" {
                        result.append("'")
                        index = trimmed.index(after: next)
                        continue
                    }
                    return result
                }
                result.append(ch)
                index = trimmed.index(after: index)
            }
            return result
        }

        // Unquoted: strip inline comment preceded by whitespace
        var value = trimmed
        if let range = value.range(of: " #") ?? value.range(of: "\t#") {
            value = String(value[..<range.lowerBound]).trimmingCharacters(in: .whitespaces)
        }
        if value == "null" || value == "~" { return nil }
        return value
    }
}

private extension ClashClientDetector {
    struct ProfileItemFields {
        var uid: String?
        var type: String?
        var file: String?
    }
}
