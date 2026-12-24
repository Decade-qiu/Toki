import Darwin
import Foundation

struct ClashProxyItem: Identifiable, Equatable, Hashable {
    var id: String { name }
    var name: String
    var type: String
    var isGroup: Bool
    var now: String?
    var delay: Int?
    var alive: Bool?
}

struct ClashConnection: Decodable, Equatable, Sendable {
    struct Metadata: Decodable, Equatable, Sendable {
        var network: String?
        var host: String?
        var destinationIP: String?
        var destinationPort: String?
        var process: String?
        var inboundName: String?
    }

    var id: String
    var metadata: Metadata
    var rule: String?
    var rulePayload: String?
    var chains: [String]?
    var start: String?
}

private struct ClashConnectionsResponse: Decodable {
    var connections: [ClashConnection]?
}

enum ClashControllerStatus: Equatable {
    case reachable
    case unauthorized
    case unreachable

    var isLive: Bool { self != .unreachable }
}

enum ClashClient {
    typealias Transport = (URLRequest) async throws -> (Data, URLResponse)

    static let portPool: ClosedRange<Int> = 17891...17990
    static let fallbackControllerPorts = [9097, 9090]

    static let builtInProxyNames: Set<String> = [
        "DIRECT", "REJECT", "REJECT-DROP", "COMPATIBLE", "PASS", "GLOBAL",
    ]

    static let groupTypes: Set<String> = [
        "selector", "urltest", "fallback", "loadbalance",
    ]

    static let loopbackOnlyIssue = ProxyIssue(
        "Only local loopback Clash controllers (127.0.0.1, localhost, ::1) are allowed.",
        "为保障安全，仅允许连接本机回环地址（127.0.0.1、localhost、::1）的 Clash 控制接口。"
    )
    static let authIssue = ProxyIssue(
        "Clash controller rejected authentication. Check the Secret.",
        "Clash 控制接口鉴权失败，请检查 Secret。"
    )
    static let unreachableIssue = ProxyIssue(
        "Cannot reach Clash controller. Check that the client is running and External Controller is enabled.",
        "无法连接 Clash 控制接口，请确认客户端正在运行并已开启外部控制端口。"
    )
    static let invalidResponseIssue = ProxyIssue(
        "Unexpected response from Clash controller.",
        "Clash 控制接口返回了无效的数据。"
    )

    static func isLoopbackHost(_ host: String) -> Bool {
        let normalized = host.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return normalized == "127.0.0.1" || normalized == "localhost" || normalized == "::1"
    }

    private static let sharedSession: URLSession = {
        let config = URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest = 6
        config.timeoutIntervalForResource = 8
        config.connectionProxyDictionary = [:] // Never route local controller API calls through a system proxy
        return URLSession(configuration: config)
    }()

    static var defaultTransport: Transport {
        { request in
            try await sharedSession.data(for: request)
        }
    }

    static func fetchProxies(
        host: String,
        port: Int,
        secret: String?,
        transport: Transport? = nil
    ) async throws -> [ClashProxyItem] {
        let request = try makeRequest(host: host, port: port, path: "/proxies", method: "GET", secret: secret, timeout: 6)
        let (data, http) = try await perform(request, transport: transport ?? defaultTransport)

        if http.statusCode == 401 || http.statusCode == 403 {
            throw authIssue
        }
        guard (200..<300).contains(http.statusCode) else {
            throw invalidResponseIssue
        }
        return try parseProxiesResponse(data)
    }

    static func fetchConnections(
        host: String,
        port: Int,
        secret: String?,
        transport: Transport? = nil
    ) async throws -> [ClashConnection] {
        let request = try makeRequest(host: host, port: port, path: "/connections", method: "GET", secret: secret, timeout: 2)
        let (data, http) = try await perform(request, transport: transport ?? defaultTransport)

        if http.statusCode == 401 || http.statusCode == 403 {
            throw authIssue
        }
        guard (200..<300).contains(http.statusCode) else {
            throw invalidResponseIssue
        }
        do {
            let decoded = try JSONDecoder().decode(ClashConnectionsResponse.self, from: data)
            return decoded.connections ?? []
        } catch {
            throw invalidResponseIssue
        }
    }

    static func testDelay(
        proxyName: String,
        host: String,
        port: Int,
        secret: String?,
        testURL: String = "http://www.gstatic.com/generate_204",
        timeoutMs: Int = 5000,
        transport: Transport? = nil
    ) async throws -> Int {
        var allowed = CharacterSet.urlPathAllowed
        allowed.remove(charactersIn: "/?#%")
        guard let encodedName = proxyName.addingPercentEncoding(withAllowedCharacters: allowed) else {
            throw ProxyIssue.invalid
        }
        var components = URLComponents()
        components.queryItems = [
            URLQueryItem(name: "url", value: testURL),
            URLQueryItem(name: "timeout", value: String(max(500, timeoutMs))),
        ]
        let query = components.percentEncodedQuery.map { "?\($0)" } ?? ""
        let request = try makeRequest(
            host: host,
            port: port,
            path: "/proxies/\(encodedName)/delay\(query)",
            method: "GET",
            secret: secret,
            timeout: Double(max(2000, timeoutMs + 2000)) / 1000.0
        )
        let (data, http) = try await perform(request, transport: transport ?? defaultTransport)
        if http.statusCode == 401 || http.statusCode == 403 {
            throw authIssue
        }
        guard (200..<300).contains(http.statusCode) else {
            throw ProxyIssue("Delay test timed out or failed.", "节点测速超时或不可用。", context: proxyName)
        }
        guard let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
            let delay = object["delay"] as? Int, delay > 0
        else {
            throw ProxyIssue("Delay test timed out or failed.", "节点测速超时或不可用。", context: proxyName)
        }
        return delay
    }

    static func probeController(
        host: String,
        port: Int,
        secret: String?,
        transport: Transport? = nil
    ) async -> ClashControllerStatus {
        guard let request = try? makeRequest(host: host, port: port, path: "/version", method: "GET", secret: secret, timeout: 1.5) else {
            return .unreachable
        }
        do {
            let (_, http) = try await perform(request, transport: transport ?? defaultTransport)
            if (200..<300).contains(http.statusCode) { return .reachable }
            if http.statusCode == 401 || http.statusCode == 403 { return .unauthorized }
            return .unreachable
        } catch {
            return .unreachable
        }
    }

    static func triggerReload(
        host: String,
        port: Int,
        secret: String?,
        configPath: String? = nil,
        transport: Transport? = nil
    ) async -> Bool {
        guard
            var request = try? makeRequest(
                host: host,
                port: port,
                path: "/configs?force=true",
                method: "PUT",
                secret: secret,
                timeout: 4
            )
        else { return false }
        let payload: [String: String] = ["path": configPath ?? ""]
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try? JSONSerialization.data(withJSONObject: payload)
        do {
            let (_, http) = try await perform(request, transport: transport ?? defaultTransport)
            return (200..<300).contains(http.statusCode)
        } catch {
            return false
        }
    }

    // MARK: - Port & Listener Allocation

    static func allocatePort(
        excluding excluded: Set<Int>,
        isPortFree: (Int) -> Bool = isLocalTCPPortFree
    ) -> Int? {
        for port in portPool where !excluded.contains(port) {
            if isPortFree(port) { return port }
        }
        return nil
    }

    static func isLocalTCPPortFree(_ port: Int) -> Bool {
        guard (1...65535).contains(port) else { return false }
        let fd = socket(AF_INET, SOCK_STREAM, 0)
        guard fd >= 0 else { return false }
        defer { close(fd) }

        var addr = sockaddr_in()
        addr.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
        addr.sin_family = sa_family_t(AF_INET)
        addr.sin_port = in_port_t(UInt16(port).bigEndian)
        addr.sin_addr = in_addr(s_addr: inet_addr("127.0.0.1"))

        let result = withUnsafePointer(to: &addr) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                bind(fd, $0, socklen_t(MemoryLayout<sockaddr_in>.size))
            }
        }
        return result == 0
    }

    static func makeListenerName(existing: Set<String>) -> String {
        for _ in 0..<32 {
            let hex = UUID().uuidString.replacingOccurrences(of: "-", with: "").prefix(8).lowercased()
            let candidate = "toki-\(hex)"
            if !existing.contains(candidate) { return candidate }
        }
        return "toki-\(UUID().uuidString.replacingOccurrences(of: "-", with: "").prefix(12).lowercased())"
    }

    // MARK: - Parsing & Request Construction

    static func parseProxiesResponse(_ data: Data) throws -> [ClashProxyItem] {
        guard let root = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
            let proxies = root["proxies"] as? [String: [String: Any]]
        else {
            throw invalidResponseIssue
        }

        var items = [ClashProxyItem]()
        items.reserveCapacity(proxies.count)

        for (key, info) in proxies {
            let name = (info["name"] as? String) ?? key
            guard !builtInProxyNames.contains(name.uppercased()) else { continue }
            let type = (info["type"] as? String) ?? "Unknown"
            let isGroup = groupTypes.contains(type.lowercased())
            let now = info["now"] as? String
            let alive = info["alive"] as? Bool
            var latestDelay: Int?
            if let history = info["history"] as? [[String: Any]] {
                for entry in history.reversed() {
                    if let d = entry["delay"] as? Int, d > 0 {
                        latestDelay = d
                        break
                    }
                }
            }
            items.append(
                ClashProxyItem(
                    name: name,
                    type: type,
                    isGroup: isGroup,
                    now: now,
                    delay: latestDelay,
                    alive: alive
                ))
        }

        return items.sorted { lhs, rhs in
            if lhs.isGroup != rhs.isGroup { return lhs.isGroup && !rhs.isGroup }
            return lhs.name.localizedStandardCompare(rhs.name) == .orderedAscending
        }
    }

    private static func makeRequest(
        host: String,
        port: Int,
        path: String,
        method: String,
        secret: String?,
        timeout: TimeInterval
    ) throws -> URLRequest {
        let trimmedHost = host.trimmingCharacters(in: .whitespacesAndNewlines)
        guard isLoopbackHost(trimmedHost) else { throw loopbackOnlyIssue }
        guard (1...65535).contains(port) else { throw ProxyIssue.endpoint }

        let hostForURL = trimmedHost.contains(":") ? "[\(trimmedHost)]" : trimmedHost
        guard let url = URL(string: "http://\(hostForURL):\(port)\(path)") else {
            throw ProxyIssue.endpoint
        }

        var request = URLRequest(url: url)
        request.httpMethod = method
        request.timeoutInterval = timeout
        if let secret, !secret.isEmpty {
            request.setValue("Bearer \(secret)", forHTTPHeaderField: "Authorization")
        }
        return request
    }

    private static func perform(_ request: URLRequest, transport: Transport) async throws -> (Data, HTTPURLResponse) {
        do {
            let (data, response) = try await transport(request)
            guard let http = response as? HTTPURLResponse else {
                throw invalidResponseIssue
            }
            return (data, http)
        } catch let issue as ProxyIssue {
            throw issue
        } catch {
            throw unreachableIssue
        }
    }
}
