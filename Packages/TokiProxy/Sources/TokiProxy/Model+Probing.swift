import Foundation

extension Model {
    func checkEngine() {
        guard !simulated, !inspecting, child == nil else { return }
        inspecting = true
        Task {
            let check = runtime.check
            let result = await Task.detached(priority: .utility) { check() }.value
            if child == nil { environment = result }
            inspecting = false
        }
    }

    func test(_ node: Endpoint, password: String? = nil) async -> ProbeResult {
        guard !simulated else { return .unavailable }
        do {
            let secret = try password ?? node.credentialID.map { try store.credentials.read($0) }
            return await runtime.probe(node, secret, config.timeout)
        } catch { return .auth }
    }

    func probe(_ nodes: [Endpoint], user: Bool = false) {
        guard !simulated else { return }
        for node in nodes where probing.insert(node.id).inserted {
            Task {
                let result = await test(node)
                probing.remove(node.id)
                guard config.endpoint(node.id) == node else { return }
                if user || checks[node.id]?.ok != result.ok {
                    note(result.message, warning: !result.ok, kind: .endpoint, endpointID: node.id)
                }
                checks[node.id] = result
            }
        }
    }

    func refreshActive(force: Bool = false) {
        guard phase == .running, force || Date().timeIntervalSince(lastProbe) >= Double(config.interval) else { return }
        lastProbe = Date()
        probe(config.used)
    }
}
