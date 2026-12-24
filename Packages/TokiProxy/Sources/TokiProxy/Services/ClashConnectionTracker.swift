import Foundation
import Network

/// Tracks Clash `/connections` snapshots for a single Proxy session.
/// Establishes a silent baseline on the first snapshot, applies strict four-layer
/// filtering so only Toki-configured `PROCESS-NAME` traffic is attributed (never
/// double-counting `toki-` listener traffic), and bounds memory usage.
struct ClashConnectionTracker {
    struct MatchedConnection: Equatable {
        let connection: ForwardedConnection
        let time: Date
    }

    static let defaultMaxSeenCapacity = 2000
    private static let isoFractional = Date.ISO8601FormatStyle(includingFractionalSeconds: true)
    private static let isoStandard = Date.ISO8601FormatStyle(includingFractionalSeconds: false)

    let maxSeenCapacity: Int
    private(set) var hasBaseline = false
    private(set) var activeIDs = Set<String>()
    private var recentIDs = Set<String>()
    private var recentOrder = [String]()
    private var recentHead = 0
    private var cachedCandidatesKey: ([ProxyApplication], [Endpoint])?
    private var cachedCandidates = [AppRuleCandidate]()

    init(maxSeenCapacity: Int = defaultMaxSeenCapacity) {
        self.maxSeenCapacity = max(1, maxSeenCapacity)
    }

    mutating func reset() {
        hasBaseline = false
        activeIDs.removeAll()
        recentIDs.removeAll()
        recentOrder.removeAll()
        recentHead = 0
        cachedCandidatesKey = nil
        cachedCandidates.removeAll()
    }

    var trackedRecentCount: Int { recentIDs.count }

    static func hasActiveClashBoundApps(in config: ProxyConfiguration) -> Bool {
        guard config.clash != nil else { return false }
        let clashEndpointIDs = Set(config.endpoints.compactMap { $0.clashBinding != nil ? $0.id : nil })
        guard !clashEndpointIDs.isEmpty else { return false }
        return config.applications.contains { app in
            guard app.enabled else { return false }
            return app.rules.contains { rule in
                rule.enabled && clashEndpointIDs.contains(rule.endpointID ?? app.endpointID)
            }
        }
    }

    mutating func ingest(
        _ connections: [ClashConnection],
        config: ProxyConfiguration,
        now: Date = Date()
    ) -> [MatchedConnection] {
        let snapshotIDs = Set(connections.map(\.id))

        if !hasBaseline {
            hasBaseline = true
            activeIDs = snapshotIDs
            for conn in connections {
                recordSeenID(conn.id)
            }
            return []
        }

        let candidates = resolvedCandidates(from: config)
        var matched = [MatchedConnection]()

        for conn in connections {
            guard !isSeen(conn.id) else { continue }
            recordSeenID(conn.id)
            if let hit = match(conn, candidates: candidates, now: now) {
                matched.append(hit)
            }
        }

        activeIDs = snapshotIDs
        return matched
    }

    // MARK: - Bounded Deduplication

    private func isSeen(_ id: String) -> Bool {
        activeIDs.contains(id) || recentIDs.contains(id)
    }

    private mutating func recordSeenID(_ id: String) {
        guard recentIDs.insert(id).inserted else { return }
        recentOrder.append(id)
        if recentIDs.count > maxSeenCapacity {
            while recentHead < recentOrder.count && recentIDs.count > maxSeenCapacity {
                let oldest = recentOrder[recentHead]
                recentHead += 1
                recentIDs.remove(oldest)
            }
            if recentHead >= maxSeenCapacity {
                recentOrder.removeFirst(recentHead)
                recentHead = 0
            }
        }
    }

    // MARK: - Four-Layer Filter

    private struct AppRuleCandidate {
        let appID: String
        let executable: String
        let processNames: Set<String>
        let rules: [RuleRoute]

        struct RuleRoute {
            let endpoint: Endpoint
            let proxyName: String
            let portRanges: [ClosedRange<UInt16>]
            let hosts: String
        }
    }

    private mutating func resolvedCandidates(from config: ProxyConfiguration) -> [AppRuleCandidate] {
        if let (apps, endpoints) = cachedCandidatesKey,
            apps == config.applications,
            endpoints == config.endpoints
        {
            return cachedCandidates
        }
        let built = buildCandidates(from: config)
        cachedCandidatesKey = (config.applications, config.endpoints)
        cachedCandidates = built
        return built
    }

    private func buildCandidates(from config: ProxyConfiguration) -> [AppRuleCandidate] {
        let endpointByID = Dictionary(uniqueKeysWithValues: config.endpoints.map { ($0.id, $0) })
        var result = [AppRuleCandidate]()

        for app in config.applications where app.enabled {
            var routes = [AppRuleCandidate.RuleRoute]()
            for rule in app.rules where rule.enabled {
                guard let endpoint = endpointByID[rule.endpointID ?? app.endpointID],
                    let binding = endpoint.clashBinding,
                    let ranges = try? rule.ranges()
                else { continue }
                routes.append(
                    AppRuleCandidate.RuleRoute(
                        endpoint: endpoint,
                        proxyName: binding.proxyName,
                        portRanges: ranges,
                        hosts: rule.hosts
                    ))
            }
            guard !routes.isEmpty else { continue }

            var names = Set<String>()
            let exec = app.executable.trimmingCharacters(in: .whitespacesAndNewlines)
            if !exec.isEmpty { names.insert(exec) }
            for helper in app.helpers {
                let last = (helper as NSString).lastPathComponent.trimmingCharacters(in: .whitespacesAndNewlines)
                if !last.isEmpty { names.insert(last) }
            }
            guard !names.isEmpty else { continue }

            result.append(
                AppRuleCandidate(
                    appID: app.id,
                    executable: app.executable,
                    processNames: names,
                    rules: routes
                ))
        }
        return result
    }

    private func match(
        _ conn: ClashConnection,
        candidates: [AppRuleCandidate],
        now: Date
    ) -> MatchedConnection? {
        // 1. Prevent double-counting: ignore connections entering through Toki's own listeners (`toki-*`)
        if let inbound = conn.metadata.inboundName?.trimmingCharacters(in: .whitespacesAndNewlines),
            inbound.lowercased().hasPrefix("toki-")
        {
            return nil
        }

        // 2. Require PROCESS-NAME / ProcessName rule
        let normalizedRule = conn.rule?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard normalizedRule == "processname" || normalizedRule == "process-name" else {
            return nil
        }

        // 4a. Require TCP transport and valid destination port
        guard conn.metadata.network?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "tcp",
            let rawPort = conn.metadata.destinationPort?.trimmingCharacters(in: .whitespacesAndNewlines),
            let port = UInt16(rawPort), port > 0
        else {
            return nil
        }

        let chains = Set((conn.chains ?? []).map { $0.trimmingCharacters(in: .whitespacesAndNewlines) })
        guard !chains.isEmpty else { return nil }

        let metaProcess = conn.metadata.process?.trimmingCharacters(in: .whitespacesAndNewlines)
        let payloadProcess = conn.rulePayload?.trimmingCharacters(in: .whitespacesAndNewlines)
        let destIP = conn.metadata.destinationIP?.trimmingCharacters(in: .whitespacesAndNewlines)

        for candidate in candidates {
            // 2b. Match enabled app's executable or selected helper filename
            let matchedProcess: String? = {
                if let metaProcess, !metaProcess.isEmpty, candidate.processNames.contains(metaProcess) {
                    return metaProcess
                }
                if let payloadProcess, !payloadProcess.isEmpty, candidate.processNames.contains(payloadProcess) {
                    return payloadProcess
                }
                return nil
            }()
            guard let processName = matchedProcess else { continue }

            // 3 & 4b. Verify target proxy in `chains` AND port/host matches an enabled ForwardRule
            for route in candidate.rules {
                guard chains.contains(route.proxyName),
                    route.portRanges.contains(where: { $0.contains(port) }),
                    hostMatches(route.hosts, destinationIP: destIP)
                else {
                    continue
                }

                let resolvedHost = sanitizedHost(conn.metadata.host, fallbackIP: destIP)
                let eventTime = parseISO8601(conn.start) ?? now
                let forwarded = ForwardedConnection(
                    appID: candidate.appID,
                    process: processName,
                    host: resolvedHost,
                    port: port,
                    proxyKind: route.endpoint.kind,
                    endpointID: route.endpoint.id,
                    viaClashRule: true
                )
                return MatchedConnection(connection: forwarded, time: eventTime)
            }
        }
        return nil
    }

    private func hostMatches(_ ruleHosts: String, destinationIP: String?) -> Bool {
        if ruleHosts == "*" { return true }
        guard let destinationIP, !destinationIP.isEmpty else { return false }
        let targetIPv6 = IPv6Address(destinationIP)
        return ruleHosts.components(separatedBy: ",").contains { entry in
            let trimmed = entry.trimmingCharacters(in: .whitespaces)
            if trimmed == destinationIP { return true }
            if let targetIPv6, let ruleIPv6 = IPv6Address(trimmed) {
                return targetIPv6 == ruleIPv6
            }
            return false
        }
    }

    private func sanitizedHost(_ rawHost: String?, fallbackIP: String?) -> String? {
        for raw in [rawHost, fallbackIP] {
            guard let raw else { continue }
            var cleaned = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            if cleaned.hasPrefix("[") && cleaned.hasSuffix("]") {
                cleaned = String(cleaned.dropFirst().dropLast())
            }
            if cleaned.hasSuffix(".") {
                cleaned = String(cleaned.dropLast())
            }
            if !cleaned.isEmpty && Endpoint.validHost(cleaned) {
                return cleaned
            }
        }
        return nil
    }

    private func parseISO8601(_ raw: String?) -> Date? {
        guard let raw, !raw.isEmpty else { return nil }
        if let date = try? Self.isoFractional.parse(raw) { return date }
        return try? Self.isoStandard.parse(raw)
    }
}
