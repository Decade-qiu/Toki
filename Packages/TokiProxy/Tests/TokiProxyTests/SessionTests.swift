import AppKit
import XCTest

@testable import TokiProxy

private extension Notice {
    var connectionNumber: Int? {
        guard case .connection(_, let number, _) = content else { return nil }
        return number
    }
}

final class SessionTests: XCTestCase {
    final class Fixture: BridgeSession {
        var running = false
        var launches = 0
        var stops = 0
        var waits = 0
        var open = Set<String>()
        var endpointID: UUID?
        var event: (@MainActor (BridgeEvent) -> Void)?
        var exit: (@MainActor (Int32) -> Void)?
        var probe = ProbeResult.success(3)
        var pendingResults = [ProbeResult]()
        var runtime: ProxyRuntime {
            ProxyRuntime(
                check: { EngineCheck(checked: true, cli: URL(fileURLWithPath: "/fixture")) },
                resolve: { $0 }, running: { self.open }, probe: { _, _, _ in self.pendingResults.isEmpty ? self.probe : self.pendingResults.removeFirst() },
                makeSession: { self })
        }

        func start(
            profile: Profile, data: Data, cli: URL, onEvent: @escaping @MainActor (BridgeEvent) -> Void,
            exit: @escaping @MainActor (Int32) -> Void
        ) throws {
            XCTAssertFalse(running)
            running = true
            launches += 1
            endpointID = profile.endpoints.first?.id
            event = onEvent
            self.exit = exit
            MainActor.assumeIsolated {
                onEvent(.dnsOff)
                onEvent(.rules)
                onEvent(.ready)
            }
        }
        @MainActor func forward(_ app: String?) {
            event?(
                .forwarded(
                    ForwardedConnection(
                        appID: app, process: "Fixture Helper", host: "private.example.org",
                        port: 443, proxyKind: .socks5, endpointID: endpointID)))
        }
        func stop() { stops += 1 }
        func awaitExit() { waits += 1 }
        @MainActor func finish(cleared: Bool = true) {
            running = false
            if cleared { event?(.stopped) }
            exit?(0)
        }
    }

    @MainActor func setupModel(_ fixture: Fixture, runtime: ProxyRuntime? = nil) throws -> Model {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        addTeardownBlock { try? FileManager.default.removeItem(at: dir) }
        let store = ConfigurationStore(file: dir.appending(path: "proxy.json"))
        var config = ProxyConfiguration()
        let node = Endpoint(name: "Test", host: "localhost", port: 3128)
        config.put(node, preferred: true)
        config.applications = ["one", "two"].map { name in
            ProxyApplication(
                bundleID: "test." + name, name: name, executable: name,
                path: "/" + name + ".app", endpointID: node.id, follow: true)
        }
        try store.save(config)
        let model = Model(store: store, runtime: runtime ?? fixture.runtime)
        model.load()
        return model
    }

    @MainActor func settle(_ model: Model) async throws {
        for _ in 0..<350 where model.phase == .checking { try await Task.sleep(nanoseconds: 5_000_000) }
    }

    @MainActor func testMissingEngineOrAppDoesNotStartPartialSession() async throws {
        let fixture = Fixture()
        var runtime = fixture.runtime
        runtime.check = { EngineCheck(issue: .bridge, checked: true) }
        let missing = try setupModel(fixture, runtime: runtime)
        missing.start()
        try await settle(missing)
        XCTAssertEqual(missing.phase, .failed)
        XCTAssertTrue(missing.environment.checked)
        XCTAssertNil(missing.environment.cli)

        runtime = fixture.runtime
        runtime.resolve = { $0.id == "test.two" ? nil : $0 }
        let unresolved = try setupModel(fixture, runtime: runtime)
        unresolved.start()
        try await settle(unresolved)
        XCTAssertEqual(unresolved.phase, .failed)
        XCTAssertEqual(unresolved.issue?.context, "two")
        XCTAssertEqual(fixture.launches, 0)
    }

    @MainActor func testPanelDismissalWakeAndShutdown() async throws {
        let fixture = Fixture()
        fixture.open = ["test.one"]
        let model = try setupModel(fixture)
        let integration = Integration(model: model)
        let controller = NativeProxy(integration: integration)
        controller.bootIfNeeded()
        try await settle(model)
        controller.show(.activity, sample: false)
        controller.hide()
        XCTAssertFalse(integration.nativePageVisible)
        fixture.forward("test.one")
        XCTAssertEqual(model.session.count, 1)
        fixture.probe = .timeout
        integration.changed(Notification(name: NSWorkspace.didWakeNotification))
        for _ in 0..<100 where !model.probing.isEmpty { try await Task.sleep(for: .milliseconds(5)) }
        XCTAssertEqual(controller.status, .warning)
        XCTAssertEqual(fixture.stops, 0)
        fixture.probe = .success(6)
        controller.resume()
        XCTAssertTrue(integration.nativePageVisible)
        XCTAssertEqual(model.selectedTab, .activity)
        integration.changed(Notification(name: NSWorkspace.didWakeNotification))
        for _ in 0..<100 where !model.probing.isEmpty { try await Task.sleep(for: .milliseconds(5)) }
        XCTAssertEqual(controller.status, .running)
        XCTAssertEqual(fixture.launches, 1)
        controller.shutdown()
        XCTAssertEqual(fixture.stops, 1)
        XCTAssertEqual(fixture.waits, 1)
        fixture.finish()
        XCTAssertEqual(model.phase, .stopped)
    }

    @MainActor func testReloadWaitsForCleanupAndSkipsCosmeticChanges() async throws {
        let fixture = Fixture()
        let model = try setupModel(fixture)
        model.start()
        try await settle(model)
        XCTAssertEqual(model.phase, .running)
        var config = model.config
        config.endpoints[0].name = "Renamed"
        try model.save(config)
        XCTAssertEqual(fixture.stops, 0)
        config.applications[0].enabled = false
        try model.save(config)
        XCTAssertEqual(model.phase, .stopping)
        XCTAssertEqual(fixture.launches, 1)
        fixture.finish()
        try await settle(model)
        XCTAssertEqual(fixture.launches, 2)
        fixture.event?(.failure(.scope))
        fixture.finish(cleared: false)
        XCTAssertEqual(model.phase, .failed)
        model.start()
        XCTAssertEqual(model.phase, .failed)
        XCTAssertEqual(fixture.launches, 2)
    }

    @MainActor func testFollowAndManualOverride() async throws {
        let fixture = Fixture()
        let model = try setupModel(fixture)
        fixture.open = ["test.one", "test.two"]
        model.inspect()
        try await settle(model)
        XCTAssertEqual(fixture.launches, 1)
        fixture.open.remove("test.one")
        model.inspect()
        XCTAssertTrue(model.enabled)
        fixture.open.removeAll()
        model.inspect()
        XCTAssertEqual(fixture.stops, 1)
        fixture.finish()
        model.start()
        try await settle(model)
        fixture.open = ["test.one"]
        model.inspect()
        fixture.open.removeAll()
        model.inspect()
        XCTAssertTrue(model.enabled)
        fixture.open = ["test.two"]
        model.inspect()
        model.stop()
        fixture.finish()
        model.inspect()
        XCTAssertEqual(model.phase, .stopped)
    }

    @MainActor func testProbeFailureAndCancelledStartup() async throws {
        let fixture = Fixture()
        let model = try setupModel(fixture)
        fixture.probe = .timeout
        model.start()
        try await settle(model)
        XCTAssertEqual(model.phase, .failed)
        XCTAssertEqual(fixture.launches, 0)
        fixture.probe = .success(4)
        model.start()
        model.stop()
        try await Task.sleep(nanoseconds: 20_000_000)
        XCTAssertEqual(model.phase, .stopped)
        XCTAssertEqual(fixture.launches, 0)
    }

    @MainActor func testEveryForwardIsLoggedEvenBeforeTheTenthConnection() async throws {
        let fixture = Fixture()
        let model = try setupModel(fixture)
        model.start()
        try await settle(model)
        for _ in 1...8 { fixture.forward("test.one") }
        let events = model.events.filter { $0.matches(kind: .connection, app: "test.one") }
        XCTAssertEqual(events.compactMap(\.connectionNumber), Array((1...8).reversed()))
        XCTAssertEqual(events.first?.time, model.session.lastByApp["test.one"])
        XCTAssertEqual(model.session.count, 8)
        XCTAssertEqual(model.events.filter { $0.matches(kind: nil, app: "test.one") }.count, 9)

        guard case .connection(let connection, _, let node) = events.first?.content else {
            return XCTFail("Missing destination and route")
        }
        XCTAssertEqual(connection.destination, "private.example.org:443")
        XCTAssertEqual(node, "Test")
        for value in ["private.example.org", "Fixture Helper", "test.one", "Test"] {
            XCTAssertFalse(model.diagnostics.contains(value))
        }
        model.events.removeAll()
        fixture.forward("test.one")
        XCTAssertEqual(model.events.count, 1)
        XCTAssertEqual(model.events.first?.connectionNumber, 9)
        fixture.forward(nil)
        XCTAssertNil(model.events.first?.appID)
        XCTAssertEqual(model.events.first?.connectionNumber, 10)
        XCTAssertEqual(model.session.counts["test.one"], 9)

        for _ in 1...81 { fixture.forward("test.one") }
        XCTAssertEqual(model.events.count, 80)
        XCTAssertEqual(model.events.first?.connectionNumber, 90)
        XCTAssertEqual(model.events.last?.connectionNumber, 11)
        XCTAssertEqual(model.session.count, 91)
    }

    @MainActor func testTransientFailureDuringReloadAndAttribution() async throws {
        let fixture = Fixture()
        let model = try setupModel(fixture)
        model.start()
        try await settle(model)
        fixture.forward("test.one")
        fixture.forward("test.two")
        fixture.forward("test.one")
        XCTAssertEqual(model.session.counts, ["test.one": 2, "test.two": 1])
        XCTAssertEqual(model.events.filter { $0.matches(kind: .connection, app: "test.one") }.count, 2)
        XCTAssertNotNil(model.session.lastByApp["test.two"])
        XCTAssertEqual(
            model.session.summary(config: model.config, checks: model.checks),
            "Proxy ready · endpoints [SOCKS5 3 ms] · total 3 · by app [2,1]")
        var config = model.config
        config.applications[0].rules[0].ports = "8443"
        try model.save(config)
        fixture.pendingResults = [.unavailable, .success(6)]
        fixture.finish()
        try await settle(model)
        XCTAssertEqual(model.phase, .running)
        XCTAssertEqual(model.session.count, 0)
        XCTAssertTrue(fixture.pendingResults.isEmpty)
        XCTAssertFalse(model.diagnostics.contains("test.one"))
        XCTAssertFalse(model.diagnostics.contains("localhost"))
    }

    @MainActor func testFollowCanKeepSessionOpen() async throws {
        let fixture = Fixture()
        let model = try setupModel(fixture)
        var config = model.config
        config.applications[0].stopOnExit = false
        try model.save(config)
        fixture.open = ["test.one"]
        model.inspect()
        try await settle(model)
        fixture.open = []
        model.inspect()
        XCTAssertTrue(model.enabled)
        XCTAssertEqual(fixture.stops, 0)
    }

    @MainActor func testWorkspaceNotificationOffMainThreadHopsToMainActor() async throws {
        let fixture = Fixture()
        fixture.open = ["test.one"]
        let model = try setupModel(fixture)
        let integration = Integration(model: model)
        let controller = NativeProxy(integration: integration)
        controller.bootIfNeeded()
        try await settle(model)
        fixture.probe = .timeout
        await withCheckedContinuation { continuation in
            DispatchQueue.global(qos: .utility).async {
                integration.workspaceDidChange(Notification(name: NSWorkspace.didWakeNotification))
                continuation.resume()
            }
        }
        for _ in 0..<100 where controller.status != .warning {
            try await Task.sleep(for: .milliseconds(5))
        }
        XCTAssertEqual(controller.status, .warning)
        controller.shutdown()
        fixture.finish()
    }

    @MainActor func testBatchedForwardedEventsPreserveOrderNumberingAndLimit() async throws {
        final class BatchFixture: BridgeSession {
            var running = false
            var endpointID: UUID?
            var batchHandler: (@MainActor ([BridgeEvent]) -> Void)?
            var exitHandler: (@MainActor (Int32) -> Void)?
            func start(
                profile: Profile, data: Data, cli: URL, onEvent: @escaping @MainActor (BridgeEvent) -> Void, exit: @escaping @MainActor (Int32) -> Void
            ) throws {
                try start(profile: profile, data: data, cli: cli, onBatch: { $0.forEach(onEvent) }, exit: exit)
            }
            func start(
                profile: Profile, data: Data, cli: URL, onBatch: @escaping @MainActor ([BridgeEvent]) -> Void, exit: @escaping @MainActor (Int32) -> Void
            ) throws {
                running = true
                endpointID = profile.endpoints.first?.id
                batchHandler = onBatch
                exitHandler = exit
                MainActor.assumeIsolated {
                    onBatch([.dnsOff, .rules, .ready])
                }
            }
            func stop() {
                running = false
                let onBatch = batchHandler
                let onExit = exitHandler
                MainActor.assumeIsolated {
                    onBatch?([.stopped])
                    onExit?(0)
                }
            }
            func awaitExit() {}
        }

        let fixture = BatchFixture()
        let runtime = ProxyRuntime(
            check: { EngineCheck(checked: true, cli: URL(fileURLWithPath: "/fixture")) },
            resolve: { $0 },
            running: { [] },
            probe: { _, _, _ in .success(2) },
            makeSession: { fixture }
        )
        let model = try setupModel(Fixture(), runtime: runtime)
        model.start()
        try await settle(model)
        XCTAssertEqual(model.phase, .running)

        let burst = (1...95).map { i -> BridgeEvent in
            .forwarded(
                ForwardedConnection(
                    appID: i % 2 == 0 ? "test.two" : "test.one",
                    process: "Helper",
                    host: "h\(i).example.org",
                    port: 443,
                    proxyKind: .socks5,
                    endpointID: fixture.endpointID
                ))
        }
        fixture.batchHandler?(burst)

        XCTAssertEqual(model.session.count, 95)
        XCTAssertEqual(model.session.counts["test.one"], 48)
        XCTAssertEqual(model.session.counts["test.two"], 47)
        XCTAssertEqual(model.events.count, Model.eventLimit)
        // Latest connection (#95) is test.one (#48 for test.one)
        XCTAssertEqual(model.events.first?.appID, "test.one")
        XCTAssertEqual(model.events.first?.connectionNumber, 48)
        // Second latest (#94) is test.two (#47 for test.two)
        XCTAssertEqual(model.events[1].appID, "test.two")
        XCTAssertEqual(model.events[1].connectionNumber, 47)

        model.stop()
    }
}
