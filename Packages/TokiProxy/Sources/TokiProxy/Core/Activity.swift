import Foundation

enum EventKind: String, CaseIterable {
    case engine, routing, connection, endpoint, error
}

struct Notice: Identifiable {
    enum Content {
        case message(ProxyIssue)
        case connection(ForwardedConnection, number: Int, endpointName: String?)
    }

    let id = UUID()
    var time = Date()
    let content: Content
    var warning = false
    var kind: EventKind = .engine
    var appID: String?
    var endpointID: UUID?

    func matches(kind filter: EventKind?, app: String?) -> Bool {
        (filter == nil || kind == filter) && (app == nil || appID == app)
    }
}

extension Model {
    /// Only controlled values are included. Names, IDs, account names, hosts and free text stay local.
    var diagnostics: String {
        let version =
            environment.version.flatMap {
                $0.allSatisfy { $0.isNumber || $0 == "." } ? $0 : nil
            } ?? "unknown"
        var lines = [
            "Toki Proxy · macOS \(ProcessInfo.processInfo.operatingSystemVersionString)",
            "ProxyBridge \(version) · \(phase) · extension \(environment.extensionState)",
            "Applications \(config.active.count) · rules \(config.active.flatMap(\.rules).filter(\.enabled).count)",
            "Connections \(session.count)",
        ]
        for (index, node) in config.used.enumerated() {
            let status = checks[node.id]?.message.english ?? "untested"
            lines.append("Endpoint \(index + 1) · \(node.kind.label) · \(status)")
        }
        for event in events.prefix(20) {
            let timestamp = event.time.formatted(date: .omitted, time: .standard)
            lines.append("\(timestamp) · \(event.kind.rawValue) · \(event.warning ? "warning" : "ok")")
        }
        return lines.joined(separator: "\n")
    }
}
