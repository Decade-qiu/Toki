import Foundation
import Network

enum ProbeResult: Equatable, Sendable {
    case success(Int)
    case timeout, refused, auth, invalid, unavailable
    var ok: Bool {
        if case .success = self { return true }
        return false
    }
    var message: ProxyIssue {
        switch self {
        case .success(let ms): return ProxyIssue("\(ms) ms", "\(ms) ms")
        case .timeout: return ProxyIssue("Timed out", "连接超时")
        case .refused: return ProxyIssue("Refused", "连接被拒绝")
        case .auth: return ProxyIssue("Check credentials", "请检查认证信息")
        case .invalid: return ProxyIssue("Protocol error", "协议不符")
        case .unavailable: return ProxyIssue("Unreachable", "无法连接")
        }
    }
}

/// Only negotiate with the configured server. No CONNECT to a third-party test URL.
/// All mutable state (`completion`, `started`) is strictly serialized on `EndpointProbe.queue`.
final class EndpointProbe: @unchecked Sendable {
    private static let queue = DispatchQueue(label: "TokiProxy.probe")
    private let connection: NWConnection
    private let node: Endpoint
    private let secret: String?
    private var completion: (@Sendable (ProbeResult) -> Void)?
    private var started = DispatchTime.now()

    private init(_ node: Endpoint, secret: String?, port: NWEndpoint.Port) {
        self.node = node
        self.secret = secret
        connection = NWConnection(host: .init(node.host), port: port, using: .tcp)
    }

    static func test(_ node: Endpoint, secret: String?, timeout: Int) async -> ProbeResult {
        guard (try? node.validate()) != nil, let port = NWEndpoint.Port(rawValue: UInt16(node.port)) else { return .invalid }
        if node.username != nil && !(1...255).contains(secret?.utf8.count ?? 0) { return .auth }
        return await withCheckedContinuation { continuation in
            let probe = EndpointProbe(node, secret: secret, port: port)
            probe.run(timeout: timeout) { continuation.resume(returning: $0) }
        }
    }

    private func run(timeout: Int, completion: @escaping @Sendable (ProbeResult) -> Void) {
        self.completion = completion
        started = .now()
        connection.stateUpdateHandler = { [self] status in
            switch status {
            case .waiting(let error):
                // A path change can produce a temporary waiting state.
                if error == .posix(.ECONNREFUSED) { finish(.refused) }
            case .failed(let error):
                finish(error == .posix(.ECONNREFUSED) ? .refused : .unavailable)
            case .ready:
                if node.kind == .http { http() } else { socks() }
            default: break
            }
        }
        connection.start(queue: Self.queue)
        Self.queue.asyncAfter(deadline: .now() + .seconds(timeout)) { [weak self] in self?.finish(.timeout) }
    }

    private func finish(_ result: ProbeResult? = nil) {
        guard let complete = completion else { return }
        completion = nil
        connection.stateUpdateHandler = nil
        connection.cancel()
        let elapsed = Int((DispatchTime.now().uptimeNanoseconds - started.uptimeNanoseconds) / 1_000_000)
        complete(result ?? .success(max(1, elapsed)))
    }

    private func send(_ data: Data, then: @escaping @Sendable () -> Void) {
        connection.send(
            content: data,
            completion: .contentProcessed { [self] error in
                if error != nil { finish(.unavailable) } else { then() }
            })
    }
    private func pair(_ body: @escaping @Sendable (Data) -> Void) {
        connection.receive(minimumIncompleteLength: 2, maximumLength: 2) { [self] data, _, _, _ in
            guard let data, data.count == 2 else {
                finish(.invalid)
                return
            }
            body(data)
        }
    }
    private func socks() {
        send(Data([5, 1, node.username == nil ? 0 : 2])) { [self] in
            pair { [self] response in
                guard response.first == 5 else {
                    finish(.invalid)
                    return
                }
                if response.last == 0 && node.username == nil {
                    finish()
                    return
                }
                guard response.last == 2, let user = node.username, let secret else {
                    finish(.auth)
                    return
                }
                var auth = Data([1, UInt8(user.utf8.count)])
                auth.append(contentsOf: user.utf8)
                auth.append(UInt8(secret.utf8.count))
                auth.append(contentsOf: secret.utf8)
                send(auth) { [self] in pair { [self] in finish($0 == Data([1, 0]) ? nil : .auth) } }
            }
        }
    }
    private func http() {
        var request = "OPTIONS * HTTP/1.1\r\nHost: \(node.address)\r\nConnection: close\r\n"
        if let user = node.username, let secret {
            request += "Proxy-Authorization: Basic " + Data("\(user):\(secret)".utf8).base64EncodedString() + "\r\n"
        }
        send(Data((request + "\r\n").utf8)) { [self] in
            connection.receive(minimumIncompleteLength: 12, maximumLength: 512) { [self] data, _, _, _ in
                let status = String(decoding: data ?? Data(), as: UTF8.self).split(separator: " ")
                guard status.count >= 2, status[0].hasPrefix("HTTP/1."), let code = Int(status[1].prefix(3))
                else {
                    finish(.invalid)
                    return
                }
                finish([401, 407].contains(code) ? .auth : nil)
            }
        }
    }
}
