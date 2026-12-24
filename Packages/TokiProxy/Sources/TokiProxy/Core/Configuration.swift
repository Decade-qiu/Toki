import Foundation
import Network

struct ProxyIssue: LocalizedError, Equatable {
    let english: String
    let chinese: String
    var context: String?
    init(_ english: String, _ chinese: String, context: String? = nil) {
        self.context = context
        self.english = english
        self.chinese = chinese
    }
    var errorDescription: String? { english }
    static let invalid = Self("Invalid proxy configuration.", "代理配置无效。")
    static let endpoint = Self("Check the name, host and port (1–65535).", "请检查名称、服务器地址和端口（1–65535）。")
    static let ports = Self("Use TCP ports, ranges or * (e.g. 80,443,8000-8010).", "请填写 TCP 端口、范围或 *，例如 80,443,8000-8010。")
    static let missing = Self("Add a node and enable an app with a rule.", "请添加节点，并启用至少一个含有效规则的应用。")
    static let referenced = Self("Assign another endpoint to linked apps first.", "请先为引用此节点的应用选择其他节点。")
    static let password = Self("Check credentials and Keychain access.", "请检查账号、密码及钥匙串访问权限。")
    static let storage = Self("Cannot read or save proxy.json. Check the file and permissions.", "无法读写 proxy.json，请检查文件和权限。")
    static let scope = Self("Unexpected forwarding detected. Stopping.", "检测到超出配置范围的转发，正在停止。")
    static let conflict = Self("Quit the other ProxyBridge controller first.", "请先退出其他 ProxyBridge 控制实例。")
    static let bridge = Self("Check ProxyBridge version, rules and extension permissions.", "请检查 ProxyBridge 版本、规则和网络扩展权限。")
}

enum EndpointKind: String, Codable, CaseIterable {
    case socks5, http
    var label: String { rawValue.uppercased() }
}

enum ClashSyncFormat: String, Codable, Equatable, CaseIterable {
    case javascript
    case yaml
}

enum ClashClientKind: String, Codable, Equatable, CaseIterable {
    case clashVergeRev
    case clashParty
    case clashNyanpasu
    case clashXMeta
    case custom
}

struct ClashBinding: Codable, Equatable {
    var listenerName: String
    var proxyName: String
    var isGroup: Bool

    static func validListenerName(_ name: String) -> Bool {
        guard name.hasPrefix("toki-"), name.count > 5, name.count <= 64 else { return false }
        return name.allSatisfy { $0.isASCII && ($0.isLetter || $0.isNumber || $0 == "-" || $0 == "_") }
    }
}

struct ClashIntegrationConfig: Codable, Equatable {
    var clientKind: ClashClientKind = .clashVergeRev
    var host: String = "127.0.0.1"
    var port: Int = 9097
    var secretCredentialID: UUID?
    var targetFilePath: String?
    var syncFormat: ClashSyncFormat = .javascript
}

struct Endpoint: Codable, Equatable, Identifiable {
    var id = UUID()
    var name: String
    var kind: EndpointKind = .socks5
    var host: String
    var port: Int
    var username: String?
    var credentialID: UUID?
    var clashBinding: ClashBinding?
    var address: String { host.contains(":") ? "[\(host)]:\(port)" : "\(host):\(port)" }
    var logLabel: String { "\(kind.label) \(host):\(port)" }

    func validate() throws {
        guard !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
            name.count <= 100, (1...65535).contains(port), Self.validHost(host)
        else { throw ProxyIssue.endpoint }
        guard (credentialID == nil) == (username == nil) else { throw ProxyIssue.password }
        if let username {
            guard (1...255).contains(username.utf8.count), !username.contains(":"),
                username.rangeOfCharacter(from: .controlCharacters) == nil
            else { throw ProxyIssue.password }
        }
        if let clashBinding {
            guard ClashBinding.validListenerName(clashBinding.listenerName),
                !clashBinding.proxyName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            else { throw ProxyIssue.invalid }
        }
    }

    static func validHost(_ host: String) -> Bool {
        if IPv4Address(host) != nil || IPv6Address(host) != nil { return !host.contains("%") }
        return host.count <= 253 && host.contains(where: \.isLetter)
            && host.components(separatedBy: ".").allSatisfy {
                (1...63).contains($0.count) && !$0.hasPrefix("-") && !$0.hasSuffix("-")
                    && $0.allSatisfy { $0.isASCII && ($0.isLetter || $0.isNumber || $0 == "-") }
            }
    }
}

struct ForwardRule: Codable, Equatable, Identifiable {
    var id = UUID()
    var enabled = true
    var ports = "443"
    var hosts = "*"
    var endpointID: UUID?

    func ranges() throws -> [ClosedRange<UInt16>] {
        if ports == "*" { return [1...65535] }
        return try ports.components(separatedBy: ",").map { part in
            let pair = part.components(separatedBy: "-")
            guard pair.count <= 2, let low = UInt16(pair[0]), low > 0,
                let high = UInt16(pair.last ?? ""), low <= high,
                pair.allSatisfy({ $0.allSatisfy(\.isNumber) })
            else { throw ProxyIssue.ports }
            return low...high
        }
    }

    func validateHosts() throws {
        guard
            hosts == "*"
                || hosts.components(separatedBy: ",").allSatisfy({
                    !$0.contains("%") && (IPv4Address($0) != nil || IPv6Address($0) != nil)
                })
        else { throw ProxyIssue("Enter IP addresses separated by commas or *.", "请填写逗号分隔的 IP 地址或 *。") }
    }
}

struct ProxyApplication: Codable, Equatable, Identifiable {
    var id: String { bundleID }
    var bundleID: String
    var name: String
    var executable: String
    var path: String
    var endpointID: UUID
    var enabled = true
    var follow = false
    var rules = [ForwardRule()]
    var expectedTeam: String?
    var helperPaths: [String]?
    var stopOnExit: Bool?

    static func validID(_ id: String) -> Bool {
        !id.isEmpty && id.allSatisfy { $0.isASCII && ($0.isLetter || $0.isNumber || ".-_".contains($0)) }
    }
}

struct ProxyConfiguration: Codable, Equatable {
    var schemaVersion = 1
    var endpoints = [Endpoint]()
    var defaultEndpointID: UUID?
    var applications = [ProxyApplication]()
    var timeout = 3
    var interval = 180
    var defaultPorts = "443"
    var clash: ClashIntegrationConfig?
    var clashConnectionTracking: Bool?
    var trackClashConnections: Bool { clashConnectionTracking ?? false }
    var active: [ProxyApplication] { applications.filter { $0.enabled && $0.rules.contains(where: \.enabled) } }
    var activeIDs: Set<UUID> {
        Set(active.flatMap { app in app.rules.filter(\.enabled).map { $0.endpointID ?? app.endpointID } })
    }
    var used: [Endpoint] {
        let ids = activeIDs
        return endpoints.filter { ids.contains($0.id) }
    }
    func users(_ id: UUID) -> [ProxyApplication] {
        applications.filter { $0.endpointID == id || $0.rules.contains { $0.endpointID == id } }
    }
    func endpoint(_ id: UUID) -> Endpoint? { endpoints.first { $0.id == id } }

    mutating func put(_ endpoint: Endpoint, preferred: Bool) {
        if let i = endpoints.firstIndex(where: { $0.id == endpoint.id }) { endpoints[i] = endpoint } else { endpoints.append(endpoint) }
        if preferred || defaultEndpointID == nil { defaultEndpointID = endpoint.id }
    }

    mutating func remove(_ id: UUID) throws {
        guard users(id).isEmpty else { throw ProxyIssue.referenced }
        endpoints.removeAll { $0.id == id }
        if defaultEndpointID == id { defaultEndpointID = endpoints.first?.id }
    }

    func validate() throws {
        let ids = Set(endpoints.map(\.id))
        let credentials = endpoints.compactMap(\.credentialID)
        let listenerNames = endpoints.compactMap { $0.clashBinding?.listenerName }
        guard schemaVersion == 1, ids.count == endpoints.count,
            Set(credentials).count == credentials.count, endpoints.count <= 100,
            Set(listenerNames).count == listenerNames.count,
            defaultEndpointID.map(ids.contains) ?? endpoints.isEmpty,
            (1...60).contains(timeout), (30...3600).contains(interval),
            Set(applications.map { $0.id.lowercased() }).count == applications.count,
            applications.flatMap(\.rules).count <= 5000
        else { throw ProxyIssue.invalid }
        if let clash {
            guard (1...65535).contains(clash.port), Endpoint.validHost(clash.host) else { throw ProxyIssue.invalid }
            if let secretID = clash.secretCredentialID, Set(credentials).contains(secretID) {
                throw ProxyIssue.invalid
            }
        }
        _ = try ForwardRule(ports: defaultPorts).ranges()
        for endpoint in endpoints { try endpoint.validate() }
        for app in applications {
            guard ProxyApplication.validID(app.id), !app.name.isEmpty, !app.executable.isEmpty,
                ids.contains(app.endpointID), !app.rules.isEmpty,
                Set(app.rules.map(\.id)).count == app.rules.count
            else { throw ProxyIssue.invalid }
            if !app.helpers.isEmpty {
                guard app.path.hasPrefix("/"), app.path.hasSuffix(".app"), EmbeddedTools.safePattern(app.path),
                    app.helpers.allSatisfy({ $0.hasPrefix("Contents/") && EmbeddedTools.safePattern($0) }),
                    Set(app.helpers).count == app.helpers.count
                else { throw ProxyIssue.invalid }
            }
            var accepted = [(Set<String>, [ClosedRange<UInt16>])]()
            for rule in app.rules {
                guard ids.contains(rule.endpointID ?? app.endpointID) else { throw ProxyIssue.referenced }
                try rule.validateHosts()
                let ports = try rule.ranges()
                guard rule.enabled else { continue }
                let hosts = Set(
                    rule.hosts.components(separatedBy: ",").map {
                        IPv6Address($0)?.rawValue.base64EncodedString() ?? $0
                    })
                for (other, ranges) in accepted where hosts.contains("*") || other.contains("*") || !hosts.isDisjoint(with: other) {
                    if ranges.contains(where: { range in ports.contains { range.overlaps($0) } }) {
                        throw ProxyIssue("Enabled rules overlap. Check IPs and ports.", "已启用的规则重叠，请检查 IP 和端口。")
                    }
                }
                accepted.append((hosts, ports))
            }
        }
    }
}
