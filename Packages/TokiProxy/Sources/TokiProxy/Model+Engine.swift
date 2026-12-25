import Foundation

struct EngineState {
    var profile: Profile?
    var activation = Activation()
    var token = UUID()
    var automatic = false
    var followers = Set<String>()
    var keepAfterExit = false
    var cleared = false
    var applied = false
    var restart = false
    var failure: ProxyIssue?
    var cleanupUnconfirmed = false
}

extension Model {
    private static let cleanup = ProxyIssue(
        "Rule cleanup unconfirmed. Check ProxyBridge before restarting Toki.",
        "未确认规则清理，请检查 ProxyBridge 后重新打开 Toki。")

    func inspect() {
        guard !simulated, loaded else { return }
        let ids = Set(config.applications.map(\.id))
        runningApps = runtime.running().intersection(ids)
        let previous = engine.followers
        engine.followers = Set(config.active.filter(\.follow).map(\.id)).intersection(runningApps)
        if engine.automatic && !previous.isEmpty && engine.followers.isEmpty && (enabled || engine.restart) {
            if engine.keepAfterExit { engine.automatic = false } else { stop() }
        }
        if !engine.followers.isEmpty {
            engine.keepAfterExit = config.active.contains { engine.followers.contains($0.id) && $0.stopOnExit == false }
        }
        if !engine.followers.subtracting(previous).isEmpty {
            if phase == .stopped { start(auto: true) } else if phase == .stopping && engine.automatic && engine.failure == nil { engine.restart = true }
        }
    }

    func start(auto: Bool = false, reloading: Bool = false) {
        guard !simulated, loaded, child == nil, !phase.busy else { return }
        guard !engine.cleanupUnconfirmed else {
            issue = Self.cleanup
            return
        }
        phase = .checking
        engine.automatic = auto
        engine.failure = nil
        issue = nil
        engine.cleared = false
        engine.applied = false
        engine.activation = Activation()
        engine.token = UUID()
        let current = engine.token
        let snapshot = config
        Task {
            do {
                guard !snapshot.active.isEmpty else { throw ProxyIssue.missing }
                let inspectEngine = runtime.check
                let check = await Task.detached(priority: .userInitiated) { inspectEngine() }.value
                guard engine.token == current else { return }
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
                guard engine.token == current else { return }
                let scope = try Profile(resolved)
                try await withThrowingTaskGroup(of: (Endpoint, ProbeResult).self) { group in
                    for node in scope.endpoints {
                        group.addTask {
                            var status = await self.test(node)
                            // CLI 4.3 acknowledges stopTunnel before macOS has finished
                            // removing its paths. Only retry transient failures on reload.
                            if reloading && status == .unavailable {
                                try await Task.sleep(for: .milliseconds(650))
                                guard await self.engine.token == current else { throw CancellationError() }
                                status = await self.test(node)
                            }
                            return (node, status)
                        }
                    }
                    for try await (node, result) in group {
                        guard engine.token == current else { return }
                        checks[node.id] = result
                        if !result.ok {
                            throw ProxyIssue(result.message.english, result.message.chinese, context: node.name)
                        }
                    }
                }
                guard engine.token == current else { return }
                let data = try scope.data(credentials: store.credentials)
                engine.profile = scope
                phase = .enabling
                let proc = runtime.makeSession()
                setChild(proc)
                try proc.start(
                    profile: scope, data: data, cli: cli, onBatch: { [weak self] in self?.receiveBatch($0) },
                    exit: { [weak self] in self?.finished($0) })
            } catch {
                guard engine.token == current else { return }
                if child?.running == false { setChild(nil) }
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
            engine.cleared = true
            return
        }
        if case .rules = event { engine.applied = true }
        guard phase != .stopping else { return }
        engine.activation.receive(event)
        switch event {
        case .extensionActive:
            environment.extensionState = .active
        case .approval:
            environment.extensionState = .approval
            issue = .init("Allow ProxyBridge in System Settings.", "请在系统设置中批准 ProxyBridge 网络扩展。")
        case .ready:
            guard engine.activation.ready, let profile = engine.profile else {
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
            resetClashTracker()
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
        engine.failure = error
        issue = error
        note(error, warning: true, kind: .error)
        if child != nil { stop() } else { phase = .failed }
    }

    func stop(reload: Bool = false) {
        engine.token = UUID()
        engine.restart = reload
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

    private func finished(_ code: Int32) {
        stopClashPolling(resetTracker: true)
        session.finish(at: Date())
        setChild(nil)
        engine.profile = nil
        let shouldRestart = engine.restart
        engine.restart = false
        if engine.applied && !engine.cleared {
            engine.cleanupUnconfirmed = true
            fail(Self.cleanup)
            return
        }
        if let failure = engine.failure {
            issue = failure
            phase = .failed
            return
        }
        guard phase == .stopping, code == 0, !shouldRestart || engine.cleared else {
            fail(.bridge)
            return
        }
        phase = .stopped
        issue = nil
        note(.init("Forwarding stopped", "转发已停止"))
        if shouldRestart { start(auto: engine.automatic, reloading: true) }
    }
}
