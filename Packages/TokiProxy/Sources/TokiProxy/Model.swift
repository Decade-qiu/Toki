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
    private let store: ConfigurationStore
    private let runtime: ProxyRuntime
    private(set) var child: BridgeSession?
    private var profile: Profile?
    private var activation = Activation()
    private var token = UUID()
    private var automatic = false
    private var followers = Set<String>()
    private var keepAfterExit = false
    private var cleared = false
    private var applied = false
    private var restart = false
    private var failure: ProxyIssue?
    private var loaded = false
    private var cleanupUnconfirmed = false
    private var lastProbe = Date.distantPast
    private var clashTracker = ClashConnectionTracker()
    private var clashPollTask: Task<Void, Never>?
    private var clashPollGeneration = UUID()
    private var cachedClashSecret: (id: UUID, value: String)?

    var activeClashPollInterval: Duration {
        panelVisible ? runtime.clashPollVisibleInterval : runtime.clashPollHiddenInterval
    }
    var isPollingClashConnections: Bool { clashPollTask != nil }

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

    func load() {
        guard !simulated, !loaded else { return }
        do {
            config = try store.load()
            cachedClashSecret = nil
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

    private func recordConnection(_ connection: ForwardedConnection, at time: Date) {
        recordConnections([(connection, time)])
    }

    private func recordConnections(_ batch: [(ForwardedConnection, Date)]) {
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
        if let id = updated.clash?.secretCredentialID {
            if let secret, secret.0 == id {
                cachedClashSecret = (id, secret.1)
            } else if cachedClashSecret?.id != id {
                cachedClashSecret = nil
            }
        } else {
            cachedClashSecret = nil
        }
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
        if phase == .running, let profile {
            let next = try? Profile(updated)
            if next.map({ profile.sameRouting(as: $0) }) != true {
                stop(reload: next != nil)
            } else {
                updateClashPolling(immediate: true)
            }
        }
        inspect()
    }

    func setPanelVisible(_ visible: Bool) {
        guard panelVisible != visible else { return }
        panelVisible = visible
        guard clashPollTask != nil else { return }
        startClashPolling(immediate: visible)
    }

    private func updateClashPolling(immediate: Bool) {
        guard !simulated,
            phase == .running,
            config.trackClashConnections,
            ClashConnectionTracker.hasActiveClashBoundApps(in: config)
        else {
            stopClashPolling(resetTracker: true)
            return
        }
        if clashPollTask == nil {
            startClashPolling(immediate: immediate)
        }
    }

    private func startClashPolling(immediate: Bool) {
        clashPollTask?.cancel()
        let generation = UUID()
        clashPollGeneration = generation
        clashPollTask = Task { [weak self] in
            guard let self else { return }
            if !immediate {
                try? await Task.sleep(for: self.activeClashPollInterval)
            }
            while !Task.isCancelled {
                guard self.clashPollGeneration == generation,
                    self.phase == .running,
                    self.config.trackClashConnections,
                    let clash = self.config.clash,
                    ClashConnectionTracker.hasActiveClashBoundApps(in: self.config)
                else {
                    break
                }
                let host = clash.host
                let port = clash.port
                let secret = self.readClashSecret()
                let fetcher = self.runtime.fetchClashConnections

                let fetched: [ClashConnection]? = await Task.detached(priority: .utility) {
                    try? await fetcher(host, port, secret)
                }.value

                guard !Task.isCancelled,
                    self.clashPollGeneration == generation,
                    self.phase == .running
                else {
                    break
                }

                if let fetched {
                    let matches = self.clashTracker.ingest(fetched, config: self.config, now: Date())
                    if !matches.isEmpty {
                        self.recordConnections(matches.map { ($0.connection, $0.time) })
                    }
                }

                try? await Task.sleep(for: self.activeClashPollInterval)
            }
            if self.clashPollGeneration == generation {
                self.clashPollTask = nil
            }
        }
    }

    private func stopClashPolling(resetTracker: Bool = true) {
        clashPollGeneration = UUID()
        clashPollTask?.cancel()
        clashPollTask = nil
        if resetTracker {
            clashTracker.reset()
        }
    }

    func inspect() {
        guard !simulated, loaded else { return }
        let ids = Set(config.applications.map(\.id))
        runningApps = runtime.running().intersection(ids)
        let previous = followers
        followers = Set(config.active.filter(\.follow).map(\.id)).intersection(runningApps)
        if automatic && !previous.isEmpty && followers.isEmpty && (enabled || restart) {
            if keepAfterExit { automatic = false } else { stop() }
        }
        if !followers.isEmpty {
            keepAfterExit = config.active.contains { followers.contains($0.id) && $0.stopOnExit == false }
        }
        if !followers.subtracting(previous).isEmpty {
            if phase == .stopped { start(auto: true) } else if phase == .stopping && automatic && failure == nil { restart = true }
        }
    }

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

    func readClashSecret() -> String? {
        guard !simulated, let id = config.clash?.secretCredentialID else { return nil }
        if let cached = cachedClashSecret, cached.id == id {
            return cached.value
        }
        guard let value = try? store.credentials.read(id) else { return nil }
        cachedClashSecret = (id, value)
        return value
    }

    func syncClashIfConfigured(validProxyNames: Set<String>? = nil) -> ClashSyncOutcome? {
        guard !simulated, let clash = config.clash,
            let path = clash.targetFilePath?.trimmingCharacters(in: .whitespacesAndNewlines),
            !path.isEmpty
        else { return nil }
        let outcome = ClashConfigSync.sync(
            endpoints: config.endpoints,
            applications: config.applications,
            targetURL: URL(fileURLWithPath: path),
            format: clash.syncFormat,
            validProxyNames: validProxyNames
        )
        switch outcome {
        case .applied:
            note(.init("Clash listeners & rules synced", "Clash 监听与分流规则已自动同步"), kind: .endpoint)
            if clash.syncFormat == .yaml {
                let secret = readClashSecret()
                let host = clash.host
                let port = clash.port
                Task.detached(priority: .utility) {
                    _ = await ClashClient.triggerReload(host: host, port: port, secret: secret, configPath: path)
                }
            }
        case .manualFallback(_, _, let issue):
            note(issue, warning: true, kind: .endpoint)
        }
        return outcome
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

    func start(auto: Bool = false, reloading: Bool = false) {
        guard !simulated, loaded, child == nil, !phase.busy else { return }
        guard !cleanupUnconfirmed else {
            issue = Self.cleanup
            return
        }
        phase = .checking
        automatic = auto
        failure = nil
        issue = nil
        cleared = false
        applied = false
        activation = Activation()
        token = UUID()
        let current = token
        let snapshot = config
        Task {
            do {
                guard !snapshot.active.isEmpty else { throw ProxyIssue.missing }
                let inspectEngine = runtime.check
                let check = await Task.detached(priority: .userInitiated) { inspectEngine() }.value
                guard token == current else { return }
                environment = check
                if let error = check.issue { throw error }
                guard let cli = check.cli else { throw ProxyIssue.bridge }
                var resolved = snapshot
                let resolve = runtime.resolve
                resolved.applications = try await Task.detached(priority: .userInitiated) {
                    try snapshot.active.map { app in
                        guard let match = resolve(app) else {
                            throw ProxyIssue("Check the app and selected helpers.", "请检查应用和所选辅助进程。", context: app.name)
                        }
                        return match
                    }
                }.value
                guard token == current else { return }
                let scope = try Profile(resolved)
                try await withThrowingTaskGroup(of: (Endpoint, ProbeResult).self) { group in
                    for node in scope.endpoints {
                        group.addTask {
                            var status = await self.test(node)
                            // CLI 4.3 acknowledges stopTunnel before macOS has finished
                            // removing its paths. Only retry transient failures on reload.
                            if reloading && status == .unavailable {
                                try await Task.sleep(for: .milliseconds(650))
                                guard await self.token == current else { throw CancellationError() }
                                status = await self.test(node)
                            }
                            return (node, status)
                        }
                    }
                    for try await (node, result) in group {
                        guard token == current else { return }
                        checks[node.id] = result
                        if !result.ok {
                            throw ProxyIssue(result.message.english, result.message.chinese, context: node.name)
                        }
                    }
                }
                guard token == current else { return }
                let data = try scope.data(credentials: store.credentials)
                profile = scope
                phase = .enabling
                let proc = runtime.makeSession()
                child = proc
                try proc.start(
                    profile: scope, data: data, cli: cli, onBatch: { [weak self] in self?.receiveBatch($0) },
                    exit: { [weak self] in self?.finished($0) })
            } catch {
                guard token == current else { return }
                if child?.running == false { child = nil }
                fail(error as? ProxyIssue ?? .bridge)
            }
        }
    }

    private func receiveBatch(_ batch: [BridgeEvent]) {
        guard !batch.isEmpty else { return }
        var pendingForwarded = [(ForwardedConnection, Date)]()
        func flushForwarded() {
            guard !pendingForwarded.isEmpty else { return }
            if phase == .running {
                recordConnections(pendingForwarded)
            }
            pendingForwarded.removeAll(keepingCapacity: true)
        }
        for event in batch {
            if case .forwarded(let connection) = event {
                guard phase == .running else { continue }
                pendingForwarded.append((connection, Date()))
            } else {
                flushForwarded()
                receive(event)
            }
        }
        flushForwarded()
    }

    private func receive(_ event: BridgeEvent) {
        if case .stopped = event {
            cleared = true
            return
        }
        if case .rules = event { applied = true }
        guard phase != .stopping else { return }
        activation.receive(event)
        switch event {
        case .extensionActive:
            environment.extensionState = .active
        case .approval:
            environment.extensionState = .approval
            issue = .init("Allow ProxyBridge in System Settings.", "请在系统设置中批准 ProxyBridge 网络扩展。")
        case .ready:
            guard activation.ready, let profile else {
                fail(.bridge)
                return
            }
            phase = .running
            issue = nil
            lastProbe = Date()
            session = ForwardSession(started: Date())
            note(.init("Forwarding started", "转发已启动"))
            for id in Set(profile.routes.map(\.bundle)).sorted() {
                note(.init("Rules applied", "规则已生效"), kind: .routing, appID: id)
            }
            clashTracker.reset()
            updateClashPolling(immediate: true)
        case .forwarded(let connection):
            guard phase == .running else { return }
            recordConnection(connection, at: Date())
        case .failure(let error): fail(error)
        default: break
        }
    }

    private func fail(_ error: ProxyIssue) {
        stopClashPolling(resetTracker: true)
        failure = error
        issue = error
        note(error, warning: true, kind: .error)
        if child != nil { stop() } else { phase = .failed }
    }

    func stop(reload: Bool = false) {
        token = UUID()
        restart = reload
        stopClashPolling(resetTracker: true)
        if let child {
            if phase != .stopping {
                phase = .stopping
                child.stop()
            }
        } else {
            issue = nil
            phase = .stopped
        }
    }

    private static let cleanup = ProxyIssue(
        "Rule cleanup unconfirmed. Check ProxyBridge before restarting Toki.",
        "未确认规则清理，请检查 ProxyBridge 后重新打开 Toki。")
    private func finished(_ code: Int32) {
        stopClashPolling(resetTracker: true)
        session.finish(at: Date())
        child = nil
        profile = nil
        let shouldRestart = restart
        restart = false
        if applied && !cleared {
            cleanupUnconfirmed = true
            fail(Self.cleanup)
            return
        }
        if let failure {
            issue = failure
            phase = .failed
            return
        }
        guard phase == .stopping, code == 0, !shouldRestart || cleared else {
            fail(.bridge)
            return
        }
        phase = .stopped
        issue = nil
        note(.init("Forwarding stopped", "转发已停止"))
        if shouldRestart { start(auto: automatic, reloading: true) }
    }

    private func sample() {
        let local = Endpoint(name: "Local", host: "127.0.0.1", port: 1080)
        let office = Endpoint(name: "Office", kind: .http, host: "192.0.2.8", port: 8080)
        config.put(local, preferred: true)
        config.put(office, preferred: false)
        for (i, name) in ["Gemini", "ChatGPT", "Antigravity", "Cursor"].enumerated() {
            config.applications.append(
                .init(
                    bundleID: "sample.\(name)", name: name, executable: name,
                    path: "/Applications/\(name).app", endpointID: i == 1 ? office.id : local.id,
                    enabled: i < 3, rules: [ForwardRule(ports: i == 1 ? "80,443" : "443")]))
        }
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
