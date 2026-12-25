import Foundation

extension Model {
    func sample() {
        var sampleConfig = ProxyConfiguration()
        let local = Endpoint(name: "Local", host: "127.0.0.1", port: 1080)
        let office = Endpoint(name: "Office", kind: .http, host: "192.0.2.8", port: 8080)
        sampleConfig.put(local, preferred: true)
        sampleConfig.put(office, preferred: false)
        for (i, name) in ["Gemini", "ChatGPT", "Antigravity", "Cursor"].enumerated() {
            sampleConfig.applications.append(
                .init(
                    bundleID: "sample.\(name)", name: name, executable: name,
                    path: "/Applications/\(name).app", endpointID: i == 1 ? office.id : local.id,
                    enabled: i < 3, rules: [ForwardRule(ports: i == 1 ? "80,443" : "443")]))
        }
        applySampleConfig(sampleConfig)
        runningApps = ["sample.Gemini", "sample.ChatGPT", "sample.Antigravity"]
        checks = [local.id: .success(2), office.id: .success(18)]
        environment = EngineCheck(version: "4.3.0", checked: true, extensionState: .active, signatureOK: true)
        let start = Date().addingTimeInterval(-310)
        session = ForwardSession(started: start)
        note(.init("Rules applied", "规则已生效"), kind: .routing, appID: "sample.ChatGPT", at: start)
        let hosts = ["api.example.org", "192.0.2.42", "2001:db8:8145:2251:db01:2a2a:7ab6:301a", "chat.example.net"]
        for i in 0..<24 {
            let name = i % 3 == 0 ? "ChatGPT" : "Gemini"
            let node = i % 3 == 0 ? office : local
            let process = i % 4 == 2 ? name + " Helper" : name
            let connection = ForwardedConnection(
                appID: "sample." + name, process: process, host: hosts[i % hosts.count],
                port: 443, proxyKind: node.kind, endpointID: node.id)
            recordConnection(connection, at: start.addingTimeInterval(Double(i * 10)))
        }
        let end = start.addingTimeInterval(260)
        session.finish(at: end)
        note(.init("2 ms", "2 ms"), kind: .endpoint, endpointID: local.id, at: end)
        note(.init("18 ms", "18 ms"), kind: .endpoint, endpointID: office.id, at: end)
        note(.init("Forwarding stopped", "转发已停止"), at: end)
    }
}
