import AppKit
import Security
import SystemConfiguration

struct EngineCheck {
    var url: URL?
    var version: String?
    var issue: ProxyIssue?
    var checked = false
    var cli: URL?
    var extensionState: ExtensionState = .unknown
    var signatureOK = false

    static let identifier = "com.interceptsuite.ProxyBridge"
    static func inspect() -> Self {
        let url =
            NSWorkspace.shared.urlForApplication(withBundleIdentifier: identifier)
            ?? URL(fileURLWithPath: "/Applications/ProxyBridge.app")
        guard let bundle = Bundle(url: url), let cli = bundle.executableURL,
            FileManager.default.isExecutableFile(atPath: cli.path)
        else {
            return Self(issue: ProxyIssue("Install ProxyBridge to start forwarding.", "请安装 ProxyBridge 后再启动转发。"), checked: true)
        }
        let version = bundle.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
        var result = Self(url: url, version: version, checked: true, cli: cli)
        let verify = Process()
        verify.executableURL = URL(fileURLWithPath: "/usr/bin/codesign")
        verify.arguments = [
            "--verify", "--strict",
            "-R=anchor apple generic and identifier \"\(identifier)\" and certificate leaf[subject.OU] = \"L4HJT32Z59\"", url.path,
        ]
        verify.standardError = FileHandle.nullDevice
        do {
            try verify.run()
            verify.waitUntilExit()
            if verify.terminationStatus != 0 { result.issue = ProxyIssue("Invalid ProxyBridge signature.", "ProxyBridge 签名验证失败。") }
        } catch { result.issue = .bridge }
        result.extensionState = ExtensionState.inspect()
        result.signatureOK = result.issue == nil
        if result.signatureOK && (ExtensionState.hasController || !NSRunningApplication.runningApplications(withBundleIdentifier: identifier).isEmpty) {
            result.issue = .conflict
        }
        return result
    }
}

enum AppCatalog {
    static func application(_ url: URL, endpoint: UUID, ports: String) -> ProxyApplication? {
        guard url.pathExtension.lowercased() == "app", let bundle = Bundle(url: url),
            let id = bundle.bundleIdentifier, ProxyApplication.validID(id),
            id != EngineCheck.identifier, id != Bundle.main.bundleIdentifier,
            let executable = bundle.executableURL, FileManager.default.isExecutableFile(atPath: executable.path)
        else { return nil }
        return ProxyApplication(
            bundleID: id, name: url.deletingPathExtension().lastPathComponent,
            executable: executable.lastPathComponent, path: url.path, endpointID: endpoint,
            rules: [ForwardRule(ports: ports)])
    }

    static func installed(endpoint: UUID, ports: String) -> [ProxyApplication] {
        let fm = FileManager.default
        let folders = [
            URL(fileURLWithPath: "/Applications"), URL(fileURLWithPath: "/System/Applications"),
            fm.homeDirectoryForCurrentUser.appending(path: "Applications"),
        ]
        var seen = Set<String>()
        return folders.flatMap {
            (try? fm.contentsOfDirectory(
                at: $0, includingPropertiesForKeys: nil,
                options: .skipsHiddenFiles)) ?? []
        }
        .compactMap { application($0, endpoint: endpoint, ports: ports) }
        .filter { seen.insert($0.id).inserted }
        .sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
    }

    // Preserve the signature constraint on imported legacy profiles.
    static func signed(_ url: URL, identifier: String, team: String) -> Bool {
        guard team.allSatisfy({ $0.isASCII && ($0.isLetter || $0.isNumber) }),
            ProxyApplication.validID(identifier)
        else { return false }
        var code: SecStaticCode?
        var requirement: SecRequirement?
        let rule = "anchor apple generic and identifier \"\(identifier)\" and certificate leaf[subject.OU] = \"\(team)\""
        guard SecStaticCodeCreateWithPath(url as CFURL, [], &code) == errSecSuccess, let code,
            SecRequirementCreateWithString(rule as CFString, [], &requirement) == errSecSuccess,
            let requirement
        else { return false }
        return SecStaticCodeCheckValidity(code, [], requirement) == errSecSuccess
    }

    static func resolve(_ app: ProxyApplication) -> ProxyApplication? {
        for url in [URL(fileURLWithPath: app.path), NSWorkspace.shared.urlForApplication(withBundleIdentifier: app.id)].compactMap({ $0 }) {
            if let current = application(url, endpoint: app.endpointID, ports: "443"), current.id == app.id {
                if let team = app.expectedTeam, !signed(url, identifier: app.id, team: team) { continue }
                var resolved = app
                resolved.path = current.path
                resolved.executable = current.executable
                return resolved
            }
        }
        return nil
    }
}

enum SystemProxy {
    static func endpoints(_ settings: [String: Any]? = SCDynamicStoreCopyProxies(nil) as? [String: Any]) -> [Endpoint] {
        guard let settings else { return [] }
        var seen = Set<String>()
        return ["SOCKS", "HTTP", "HTTPS"].compactMap { key in
            guard (settings[key + "Enable"] as? NSNumber)?.boolValue == true,
                let host = settings[key + "Proxy"] as? String, let port = settings[key + "Port"] as? Int
            else { return nil }
            let candidate = Endpoint(name: "macOS · " + key, kind: key == "SOCKS" ? .socks5 : .http, host: host, port: port)
            guard (try? candidate.validate()) != nil, seen.insert(candidate.logLabel).inserted else { return nil }
            return candidate
        }
    }
}
