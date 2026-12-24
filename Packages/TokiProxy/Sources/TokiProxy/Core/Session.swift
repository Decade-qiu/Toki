import Foundation

// One counter and timestamps per rule activation. Never retain destinations.
struct ForwardSession {
    let started: Date?
    private(set) var ended: Date?
    private(set) var latest: Date?
    private(set) var count = 0
    private(set) var counts = [String: Int]()
    private(set) var lastByApp = [String: Date]()

    init(started: Date? = nil) { self.started = started }

    mutating func record(at time: Date, appID: String? = nil) {
        guard started != nil, ended == nil else { return }
        latest = time
        count += 1
        if let appID {
            counts[appID, default: 0] += 1
            lastByApp[appID] = time
        }
    }

    mutating func finish(at time: Date) {
        if started != nil && ended == nil { ended = time }
    }

    func summary(config: ProxyConfiguration, checks: [UUID: ProbeResult]) -> String {
        let byApp = config.active.map { String(counts[$0.id, default: 0]) }.joined(separator: ",")
        let probes = config.used.map { node in
            node.kind.label + " " + (checks[node.id]?.message.english ?? "untested")
        }.joined(separator: ",")
        return "Proxy ready · endpoints [\(probes)] · total \(count) · by app [\(byApp)]"
    }

    func duration(at now: Date) -> String {
        guard let started else { return "—" }
        let seconds = max(0, Int((ended ?? now).timeIntervalSince(started)))
        return String(format: "%02d:%02d:%02d", seconds / 3600, seconds / 60 % 60, seconds % 60)
    }
}
