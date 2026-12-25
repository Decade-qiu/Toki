import AppKit
import SwiftUI

public enum ProxyTab: String, CaseIterable {
    case apps, endpoints, settings, activity
}

enum Phase {
    case stopped, checking, enabling, running, stopping, failed
    var busy: Bool { self == .checking || self == .enabling || self == .stopping }
}

struct ProxyRuntime {
    var check: @Sendable () -> EngineCheck = EngineCheck.inspect
    var resolve: @Sendable (ProxyApplication) -> ProxyApplication? = AppCatalog.resolve
    var running = { Set(NSWorkspace.shared.runningApplications.compactMap(\.bundleIdentifier)) }
    var probe: (Endpoint, String?, Int) async -> ProbeResult = EndpointProbe.test
    var makeSession: () -> BridgeSession = { BridgeProcess() }
    var fetchClashConnections: @Sendable (String, Int, String?) async throws -> [ClashConnection] = { host, port, secret in
        try await ClashClient.fetchConnections(host: host, port: port, secret: secret)
    }
    var clashPollVisibleInterval: Duration = .seconds(2)
    var clashPollHiddenInterval: Duration = .seconds(10)
}

@MainActor final class Model: ObservableObject {
    @Published private(set) var config = ProxyConfiguration() { didSet { onChange?() } }
    @Published var phase = Phase.stopped { didSet { onChange?() } }
    @Published var issue: ProxyIssue?
    @Published var events = [Notice]()
    @Published var activityApp: String?
    @Published var activityKind: EventKind?
    @Published var session = ForwardSession()
    @Published var checks = [UUID: ProbeResult]() { didSet { onChange?() } }
    @Published var probing = Set<UUID>()
    @Published var environment = EngineCheck()
    @Published var inspecting = false
    @Published var runningApps = Set<String>() { didSet { if runningApps != oldValue { onChange?() } } }
    @Published var selectedTab: ProxyTab = .apps
    @Published var visualTheme: ProxyVisualTheme = .default
    @Published var grayAppearance = false
    @Published var glassBackground = false
    @Published var language = "zh"
    @Published var storageFailed = false
    @Published var clashFallback: ClashFallbackPresentation?
    @Published private(set) var panelVisible = false
    let simulated: Bool
    var onChange: (() -> Void)?
    let store: ConfigurationStore
    let runtime: ProxyRuntime
    private(set) var child: BridgeSession?
    var engine = EngineState()
    var clashState = ClashPollState()
    var loaded = false
    var lastProbe = Date.distantPast

    var activeClashPollInterval: Duration {
        panelVisible ? runtime.clashPollVisibleInterval : runtime.clashPollHiddenInterval
    }
    var isPollingClashConnections: Bool { clashState.isPolling }

    init(simulated: Bool = false, store: ConfigurationStore = ConfigurationStore(), runtime: ProxyRuntime = ProxyRuntime()) {
        self.runtime = runtime
        self.simulated = simulated
        self.store = store
        if simulated { sample() }
    }

    var enabled: Bool { phase == .running || phase == .checking || phase == .enabling }
    var needsAttention: Bool {
        phase == .failed || storageFailed || (phase == .running && config.activeIDs.contains { checks[$0]?.ok == false })
    }

    func applySampleConfig(_ sampleConfig: ProxyConfiguration) {
        config = sampleConfig
    }

    func updatePanelVisibleFlag(_ visible: Bool) {
        panelVisible = visible
    }

    func setChild(_ session: BridgeSession?) {
        child = session
    }

    func load() {
        guard !simulated, !loaded else { return }
        do {
            config = try store.load()
            clashState.clearSecretCache()
            loaded = true
            storageFailed = false
            issue = nil
        } catch {
            storageFailed = true
            issue = .storage
        }
    }

    static let eventLimit = 80

    func note(
        _ message: ProxyIssue, warning: Bool = false, kind: EventKind = .engine,
        appID: String? = nil, endpointID: UUID? = nil, at time: Date = Date()
    ) {
        appendEvent(Notice(time: time, content: .message(message), warning: warning, kind: kind, appID: appID, endpointID: endpointID))
    }

    private func appendEvent(_ event: Notice) {
        events = [event] + events.prefix(Self.eventLimit - 1)
    }

    func recordConnection(_ connection: ForwardedConnection, at time: Date) {
        recordConnections([(connection, time)])
    }

    func recordConnections(_ batch: [(ForwardedConnection, Date)]) {
        guard !batch.isEmpty else { return }
        var nextSession = session
        var created = [Notice]()
        let keepNew = min(batch.count, Self.eventLimit)
        let startIndex = batch.count - keepNew
        created.reserveCapacity(keepNew)
        let endpointNames = Dictionary(uniqueKeysWithValues: config.endpoints.map { ($0.id, $0.name) })
        for (idx, (connection, time)) in batch.enumerated() {
            let id = connection.appID
            nextSession.record(at: time, appID: id)
            if idx >= startIndex {
                let count = id.flatMap { nextSession.counts[$0] } ?? nextSession.count
                let node = connection.endpointID.flatMap { endpointNames[$0] }
                created.append(
                    Notice(
                        time: time,
                        content: .connection(connection, number: count, endpointName: node),
                        kind: .connection,
                        appID: id
                    ))
            }
        }
        session = nextSession
        created.reverse()
        let keepExisting = max(0, Self.eventLimit - created.count)
        if keepExisting > 0 && !events.isEmpty {
            created.append(contentsOf: events.prefix(keepExisting))
        }
        events = created
    }

    func save(_ updated: ProxyConfiguration, secret: (UUID, String)? = nil, syncClash: Bool = true) throws {
        guard loaded, !simulated, !phase.busy else { throw ProxyIssue.invalid }
        try store.save(updated, replacing: config, newSecret: secret)
        clashState.invalidateSecret(for: updated.clash?.secretCredentialID, newSecret: secret)
        let old = config
        config = updated
        if let activityApp, !updated.applications.contains(where: { $0.id == activityApp }) { self.activityApp = nil }
        for app in updated.applications where !old.applications.contains(app) {
            note(.init("Configuration saved", "已保存配置"), kind: .routing, appID: app.id)
        }
        checks = checks.filter { updated.endpoint($0.key) == old.endpoint($0.key) }
        if syncClash, ClashConfigSync.signature(for: old) != ClashConfigSync.signature(for: updated) {
            if case .manualFallback(let format, let snippet, let issue) = syncClashIfConfigured() {
                clashFallback = ClashFallbackPresentation(
                    format: format,
                    snippet: snippet,
                    issue: issue,
                    targetPath: config.clash?.targetFilePath
                )
            }
        }
        if phase == .running, let profile = engine.profile {
            let next = try? Profile(updated)
            if next.map({ profile.sameRouting(as: $0) }) != true {
                stop(reload: next != nil)
            } else {
                updateClashPolling(immediate: true)
            }
        }
        inspect()
    }
}
