import Foundation
import Network

/// Immutable scope for a single CLI process. Never use an in-progress edit to validate its output.
struct Profile: Equatable {
    struct Route: Equatable {
        let bundle: String
        let processes: String
        let labels: Set<String>
        let hosts: String
        let ports: String
        let ranges: [ClosedRange<UInt16>]
        let endpoint: UUID
    }
    let endpoints: [Endpoint]
    let routes: [Route]

    init(_ config: ProxyConfiguration) throws {
        try config.validate()
        endpoints = config.used
        routes = try config.active.flatMap { app in
            try app.rules.filter(\.enabled).map { rule in
                Route(
                    bundle: app.id, processes: app.patterns, labels: app.processLabels, hosts: rule.hosts, ports: rule.ports,
                    ranges: try rule.ranges(), endpoint: rule.endpointID ?? app.endpointID)
            }
        }
        guard !routes.isEmpty else { throw ProxyIssue.missing }
    }

    func data(credentials: Credentials) throws -> Data {
        let nodes: [[String: Any]] = try endpoints.map { node in
            var item: [String: Any] = [
                "id": node.id.uuidString, "name": node.name,
                "type": node.kind.rawValue, "host": node.host, "port": node.port, "sendDomain": false,
            ]
            if let key = node.credentialID {
                item["username"] = node.username
                item["password"] = try credentials.read(key)
            }
            return item
        }
        let rules: [[String: Any]] = routes.map {
            [
                "processNames": $0.processes, "targetHosts": $0.hosts.replacingOccurrences(of: ",", with: ";"), "targetPorts": $0.ports,
                "protocol": "TCP", "action": $0.endpoint.uuidString, "enabled": true, "includeLocalhost": false,
            ]
        }
        let data = try JSONSerialization.data(
            withJSONObject: [
                "name": "Toki", "dnsEnabled": false, "proxyConfigs": nodes, "proxyRules": rules,
            ], options: [.sortedKeys])
        guard data.count <= 4 * 1024 * 1024 else { throw ProxyIssue.invalid }
        return data
    }

    func sameRouting(as other: Profile) -> Bool {
        func transport(_ node: Endpoint) -> Endpoint {
            var node = node
            node.name = ""
            return node
        }
        return routes == other.routes && endpoints.map(transport) == other.endpoints.map(transport)
    }

    func parse(_ line: String) -> BridgeEvent? {
        if line.hasPrefix("[") {
            guard let via = line.range(of: " via ", options: .backwards) else { return nil }
            let label = String(line[via.upperBound...])
            guard label.hasPrefix("SOCKS5 ") || label.hasPrefix("HTTP ") else { return nil }
            guard let tcp = line.range(of: "] TCP "), let arrow = line.range(of: " -> ", options: .backwards),
                tcp.upperBound <= arrow.lowerBound, arrow.upperBound < via.lowerBound
            else { return .failure(.scope) }
            let process = String(line[tcp.upperBound..<arrow.lowerBound])
            let destination = line[arrow.upperBound..<via.lowerBound]
            guard let colon = destination.lastIndex(of: ":"), let port = UInt16(destination[destination.index(after: colon)...])
            else { return .failure(.scope) }
            let host = String(destination[..<colon]).trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
            let displayHost = host.hasSuffix(".") ? String(host.dropLast()) : host
            guard !host.hasPrefix("127."), IPv6Address(host) != IPv6Address("::1"), displayHost.lowercased() != "localhost" else { return .failure(.scope) }
            let nodes = endpoints.filter { $0.logLabel == label }
            guard let kind = nodes.first?.kind else { return .failure(.scope) }
            let matches = routes.filter { route in
                route.labels.contains(process) && route.ranges.contains { $0.contains(port) }
                    && (route.hosts == "*"
                        || route.hosts.components(separatedBy: ",").contains { value in
                            value == host || (IPv6Address(host) != nil && IPv6Address(host) == IPv6Address(value))
                        })
                    && nodes.contains { $0.id == route.endpoint }
            }
            guard !matches.isEmpty else { return .failure(.scope) }
            let endpointIDs = Set(matches.map(\.endpoint))
            // Wildcard rules can match arbitrary CLI text. Only display a host or IP.
            let safeHost = Endpoint.validHost(displayHost) ? displayHost : nil
            return .forwarded(
                ForwardedConnection(
                    appID: matches.count == 1 ? matches[0].bundle : nil, process: process,
                    host: safeHost, port: port, proxyKind: kind,
                    endpointID: endpointIDs.count == 1 ? endpointIDs.first : nil))
        }
        if line == "Extension: active" { return .extensionActive }
        if line.hasPrefix("Extension: waiting for your approval") { return .approval }
        if line.hasPrefix("DNS proxy: off") { return .dnsOff }
        if line == "Profile \"Toki\": \(endpoints.count) proxies, \(routes.count) rules applied" { return .rules }
        if line.hasPrefix("Redirecting traffic.") { return .ready }
        if line.hasPrefix("Rules cleared, tunnel stopped.") { return .stopped }
        if ["ERROR:", "warning:", "DNS proxy: on", "Profile \""].contains(where: line.hasPrefix) {
            return .failure(line.contains("app is running") || line.contains("already running") ? .conflict : .bridge)
        }
        return nil
    }
}

struct ForwardedConnection: Equatable {
    let appID: String?
    let process: String
    let host: String?
    let port: UInt16
    let proxyKind: EndpointKind
    let endpointID: UUID?
    var viaClashRule: Bool = false
    var destination: String {
        guard let host else { return "—:\(port)" }
        return host.contains(":") ? "[\(host)]:\(port)" : "\(host):\(port)"
    }
}

enum BridgeEvent: Equatable {
    case extensionActive, dnsOff, rules, ready
    case forwarded(ForwardedConnection)
    case stopped, approval
    case failure(ProxyIssue)
}

struct Activation {
    private var dnsOff = false
    private var rules = false
    private(set) var ready = false
    mutating func receive(_ event: BridgeEvent) {
        switch event {
        case .dnsOff: dnsOff = true
        case .rules: rules = true
        case .ready: ready = dnsOff && rules
        case .failure, .stopped: self = Activation()
        default: break
        }
    }
}
