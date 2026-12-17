import Foundation

public enum Profile {
    public static let app = "com.google.GeminiMacOS"
    public static let upstream = "127.0.0.1:7890"
    // The only profile the app can send. No user-supplied wildcards or global DNS.
    public static func data() throws -> Data {
        let id = "9D44856B-DC37-42BE-9C55-373472B44B76"
        let settings: [String: Any] = [
            "name":"GeminiProxy-Phase1", "dnsEnabled":false,
            "proxyConfigs":[["id":id, "name":"Clash Party", "type":"socks5", "host":"127.0.0.1", "port":7890, "sendDomain":false]],
            "proxyRules":[["processNames":app, "targetHosts":"*", "targetPorts":"443", "protocol":"TCP", "action":id, "enabled":true, "includeLocalhost":false]]
        ]
        return try JSONSerialization.data(withJSONObject: settings, options: [.sortedKeys])
    }
}

public enum BridgeEvent: Equatable {
    case dnsOff, rule, ready, forwarded, stopped, approval
    case failure(String)
    public static func parse(_ s: String) -> BridgeEvent? {
        if s.hasPrefix("[") {
            guard s.contains(" via SOCKS5 ") || s.contains(" via HTTP ") else { return nil }
            let fields = s.split(separator: " ", maxSplits: 3)
            guard fields.count == 4, fields[1] == "TCP",
                  ["Gemini", Substring(Profile.app)].contains(fields[2]),
                  fields[3].hasPrefix("-> "), s.hasSuffix(":443 via SOCKS5 " + Profile.upstream)
            else { return .failure("出现未预期的转发，已请求停止。") }
            return .forwarded
        }
        if s.hasPrefix("Extension: waiting for your approval") { return .approval }
        if s.hasPrefix("DNS proxy: off") { return .dnsOff }
        if s == "Profile \"GeminiProxy-Phase1\": 1 proxies, 1 rules applied" { return .rule }
        if s.hasPrefix("Redirecting traffic.") { return .ready }
        if s.hasPrefix("Rules cleared, tunnel stopped.") { return .stopped }
        if s.hasPrefix("ERROR:") || s.hasPrefix("warning:") || s.hasPrefix("DNS proxy: on") || s.hasPrefix("Profile \"") {
            if s.contains("app is running") || s.contains("already running") { return .failure("请先退出 ProxyBridge 主程序或其他 CLI 实例。") }
            if s.contains("stopped by something else") { return .failure("转发被外部停止。请退出 ProxyBridge 主程序后重试。") }
            if s.contains("extension") || s.contains("network configuration") { return .failure("请检查系统设置中的网络扩展和代理配置授权。") }
            return .failure("代理配置未通过检查，请确认 ProxyBridge 版本及权限。")
        }
        return nil
    }
}

public struct Activation {
    private var dnsOff = false
    private var rule = false
    public private(set) var ready = false
    public init() {}
    public mutating func receive(_ e: BridgeEvent) -> Bool {
        switch e {
        case .dnsOff: dnsOff = true
        case .rule: rule = true
        case .ready: ready = dnsOff && rule
        case .failure, .stopped: ready = false
        default: break
        }
        return ready
    }
}

public struct AuthSnapshot: Equatable {
    public var received: Date?
    public var next: Date?
    public var failed = false
    public init() {}
    public static func parse(_ text: String) -> Self {
        var result = Self()
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyyMMdd-HHmmss.SSS"
        let pattern = #/refresh in (?:(\d+)h)?(?:(\d+)m)?(\d+(?:\.\d+)?)s/#
        for line in text.split(separator: "\n") where line.contains("access token") && (line.contains("oauth_credential.cc") || line.contains("account_manager.cc")) {
            guard let t = formatter.date(from: String(line.prefix(19))) else { continue }
            if line.contains("Received access token") {
                result.received = t
                result.failed = false
                result.next = nil
            } else if line.contains("Failed to refresh access token") {
                result.failed = true
            } else if line.contains("Scheduling access token"), let parts = line.firstMatch(of: pattern)?.output {
                let hours = Double(parts.1 ?? "0") ?? 0
                let mins = Double(parts.2 ?? "0") ?? 0
                result.next = t.addingTimeInterval(hours * 3600 + mins * 60 + (Double(parts.3) ?? 0))
            }
        }
        return result
    }
}


// One counter and timestamps per rule activation. Never retain destinations.
struct ForwardSession {
    let started: Date?
    private(set) var ended: Date?
    private(set) var latest: Date?
    private(set) var count = 0

    init(started: Date? = nil) { self.started = started }

    mutating func record(at time: Date) {
        guard started != nil, ended == nil else { return }
        latest = time
        count += 1
    }

    mutating func finish(at time: Date) {
        if started != nil && ended == nil { ended = time }
    }

    func duration(at now: Date) -> String {
        guard let started else { return "—" }
        let seconds = max(0, Int((ended ?? now).timeIntervalSince(started)))
        return String(format: "%02d:%02d:%02d", seconds / 3600, seconds / 60 % 60, seconds % 60)
    }
}
