import Foundation
import XCTest

@testable import TokiProxy

final class ClashConnectionTrackerTests: XCTestCase {
    private func makeConfig(chromeEnabled: Bool = true, ports: String = "443") -> (ProxyConfiguration, Endpoint, ProxyApplication) {
        var config = ProxyConfiguration()
        let us = Endpoint(
            name: "🇺🇸 美国自动选择",
            kind: .socks5,
            host: "127.0.0.1",
            port: 17891,
            clashBinding: ClashBinding(listenerName: "toki-a1b2c3d4", proxyName: "🇺🇸 美国自动选择", isGroup: true)
        )
        config.put(us, preferred: true)
        config.clash = ClashIntegrationConfig(
            clientKind: .clashVergeRev,
            host: "127.0.0.1",
            port: 9097,
            secretCredentialID: nil,
            targetFilePath: nil,
            syncFormat: .javascript
        )
        let chrome = ProxyApplication(
            bundleID: "com.google.Chrome",
            name: "Google Chrome",
            executable: "Google Chrome",
            path: "/Applications/Google Chrome.app",
            endpointID: us.id,
            enabled: chromeEnabled,
            rules: [ForwardRule(ports: ports)],
            helperPaths: ["Contents/Helpers/Google Chrome Helper"]
        )
        config.applications = [chrome]
        return (config, us, chrome)
    }

    private func makeConn(
        id: String,
        network: String = "tcp",
        host: String? = "api.openai.com",
        destIP: String? = "104.18.7.192",
        port: String = "443",
        process: String? = "Google Chrome Helper",
        inboundName: String? = "mixed-in",
        rule: String? = "ProcessName",
        rulePayload: String? = "Google Chrome Helper",
        chains: [String]? = ["🇺🇸 美国 01", "🇺🇸 美国自动选择"],
        start: String? = "2026-12-24T15:10:01.123456+08:00"
    ) -> ClashConnection {
        ClashConnection(
            id: id,
            metadata: .init(
                network: network,
                host: host,
                destinationIP: destIP,
                destinationPort: port,
                process: process,
                inboundName: inboundName
            ),
            rule: rule,
            rulePayload: rulePayload,
            chains: chains,
            start: start
        )
    }

    func testIgnoresTokiInboundToPreventDoubleCounting() {
        let (config, us, _) = makeConfig()
        var tracker = ClashConnectionTracker()
        // Baseline
        XCTAssertTrue(tracker.ingest([], config: config).isEmpty)

        let fromToki = makeConn(id: "c1", inboundName: "toki-a1b2c3d4")
        let fromTokiUpper = makeConn(id: "c2", inboundName: "TOKI-99999999")
        let fromSystemProxy = makeConn(id: "c3", inboundName: "mixed-in")
        let fromDefaultInbound = makeConn(id: "c4", inboundName: nil)

        let hits = tracker.ingest([fromToki, fromTokiUpper, fromSystemProxy, fromDefaultInbound], config: config)
        XCTAssertEqual(hits.count, 2)
        XCTAssertTrue(hits.allSatisfy { $0.connection.viaClashRule })
        XCTAssertTrue(hits.allSatisfy { $0.connection.appID == "com.google.Chrome" })
        XCTAssertTrue(hits.allSatisfy { $0.connection.endpointID == us.id })
    }

    func testFourLayerFilterRejectsInvalidRuleAppPortAndChains() {
        let (config, _, _) = makeConfig(chromeEnabled: true, ports: "443,8443")
        var tracker = ClashConnectionTracker()
        _ = tracker.ingest([], config: config)

        let wrongRule = makeConn(id: "r1", rule: "DOMAIN-SUFFIX", rulePayload: "openai.com")
        let wrongNetwork = makeConn(id: "r2", network: "udp")
        let wrongPort = makeConn(id: "r3", port: "80")
        let wrongChains = makeConn(id: "r4", chains: ["DIRECT"])
        let wrongProcess = makeConn(id: "r5", process: "curl", rulePayload: "curl")
        let validUppercaseRule = makeConn(
            id: "ok1", host: "", destIP: "192.0.2.55", port: "8443", process: "Google Chrome", rule: "PROCESS-NAME", rulePayload: "Google Chrome")

        let hits = tracker.ingest([wrongRule, wrongNetwork, wrongPort, wrongChains, wrongProcess, validUppercaseRule], config: config)
        XCTAssertEqual(hits.count, 1)
        XCTAssertEqual(hits[0].connection.destination, "192.0.2.55:8443")
        XCTAssertEqual(hits[0].connection.process, "Google Chrome")
        XCTAssertTrue(hits[0].connection.viaClashRule)

        // Disabled app must be filtered out
        var disabledConfig = config
        disabledConfig.applications[0].enabled = false
        let disabledHits = tracker.ingest([makeConn(id: "d1")], config: disabledConfig)
        XCTAssertTrue(disabledHits.isEmpty)
        XCTAssertFalse(ClashConnectionTracker.hasActiveClashBoundApps(in: disabledConfig))
    }

    func testSilentBaselineAndBoundedDeduplication() {
        let (config, _, _) = makeConfig()
        var tracker = ClashConnectionTracker(maxSeenCapacity: 4)

        // First snapshot establishes silent baseline (old connections are NOT counted)
        let old1 = makeConn(id: "old-1")
        let old2 = makeConn(id: "old-2")
        XCTAssertTrue(tracker.ingest([old1, old2], config: config).isEmpty)
        XCTAssertTrue(tracker.hasBaseline)

        // Repeated old connections still ignored; new connection counted once
        let new1 = makeConn(id: "new-1")
        let firstNew = tracker.ingest([old1, new1], config: config)
        XCTAssertEqual(firstNew.count, 1)
        XCTAssertTrue(tracker.ingest([old1, new1], config: config).isEmpty)

        // Flood more closed connections than maxSeenCapacity while keeping `old1` active
        for i in 1...10 {
            let burst = makeConn(id: "burst-\(i)")
            let hits = tracker.ingest([old1, burst], config: config)
            XCTAssertEqual(hits.count, 1, "Only burst-\(i) should count, never long-lived old-1")
            XCTAssertLessThanOrEqual(tracker.trackedRecentCount, 4)
        }

        // Reset starts a fresh baseline for a new session
        tracker.reset()
        XCTAssertFalse(tracker.hasBaseline)
        XCTAssertTrue(tracker.ingest([new1], config: config).isEmpty)
    }

    func testFetchConnectionsDecodesResponseAndHandlesAuth() async throws {
        let json = """
            {
              "connections": [
                {
                  "id": "abc-123",
                  "metadata": {
                    "network": "tcp",
                    "host": "example.org",
                    "destinationIP": "93.184.216.34",
                    "destinationPort": "443",
                    "process": "Google Chrome Helper",
                    "inboundName": "mixed-in"
                  },
                  "rule": "ProcessName",
                  "rulePayload": "Google Chrome Helper",
                  "chains": ["🇺🇸 美国 01", "🇺🇸 美国自动选择"],
                  "start": "2026-12-24T15:10:01.000000+08:00"
                }
              ]
            }
            """
        let okTransport: ClashClient.Transport = { request in
            let response = HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil, headerFields: nil)!
            return (Data(json.utf8), response)
        }
        let connections = try await ClashClient.fetchConnections(host: "127.0.0.1", port: 9097, secret: "s", transport: okTransport)
        XCTAssertEqual(connections.count, 1)
        XCTAssertEqual(connections[0].id, "abc-123")
        XCTAssertEqual(connections[0].metadata.process, "Google Chrome Helper")
        XCTAssertEqual(connections[0].metadata.inboundName, "mixed-in")
        XCTAssertEqual(connections[0].chains, ["🇺🇸 美国 01", "🇺🇸 美国自动选择"])

        let unauthTransport: ClashClient.Transport = { request in
            let response = HTTPURLResponse(url: request.url!, statusCode: 401, httpVersion: nil, headerFields: nil)!
            return (Data(), response)
        }
        do {
            _ = try await ClashClient.fetchConnections(host: "127.0.0.1", port: 9097, secret: "bad", transport: unauthTransport)
            XCTFail("Expected authIssue")
        } catch let issue as ProxyIssue {
            XCTAssertEqual(issue, ClashClient.authIssue)
        }
    }

    final class StubSession: BridgeSession {
        var running = false
        var event: (@MainActor (BridgeEvent) -> Void)?
        var exit: (@MainActor (Int32) -> Void)?
        func start(
            profile: Profile, data: Data, cli: URL, onEvent: @escaping @MainActor (BridgeEvent) -> Void, exit: @escaping @MainActor (Int32) -> Void
        ) throws {
            running = true
            event = onEvent
            self.exit = exit
            MainActor.assumeIsolated {
                onEvent(.dnsOff)
                onEvent(.rules)
                onEvent(.ready)
            }
        }
        func stop() {
            running = false
            let onEvent = event
            let onExit = exit
            MainActor.assumeIsolated {
                onEvent?(.stopped)
                onExit?(0)
            }
        }
        func awaitExit() {}
    }

    actor PollRecorder {
        private(set) var count = 0
        private let snapshots: [[ClashConnection]]
        init(snapshots: [[ClashConnection]]) { self.snapshots = snapshots }
        func next() -> [ClashConnection] {
            let idx = min(count, snapshots.count - 1)
            count += 1
            return snapshots[idx]
        }
    }

    @MainActor
    func testDynamicPollingIntervalsVisibilitySwitchAndCancellationOnStop() async throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        let store = ConfigurationStore(file: dir.appending(path: "proxy.json"))
        var (config, _, _) = makeConfig()
        config.clashConnectionTracking = true
        try store.save(config)

        let recorder = PollRecorder(snapshots: [
            [makeConn(id: "baseline-old")],
            [makeConn(id: "baseline-old"), makeConn(id: "live-1", host: "secret.example.org")],
            [makeConn(id: "baseline-old"), makeConn(id: "live-1", host: "secret.example.org")],
        ])

        let stub = StubSession()
        var runtime = ProxyRuntime(
            check: { EngineCheck(checked: true, cli: URL(fileURLWithPath: "/fixture")) },
            resolve: { $0 },
            running: { [] },
            probe: { _, _, _ in .success(2) },
            makeSession: { stub }
        )
        // Verify default intervals match 2s visible / 10s hidden before overriding for fast test execution
        XCTAssertEqual(runtime.clashPollVisibleInterval, .seconds(2))
        XCTAssertEqual(runtime.clashPollHiddenInterval, .seconds(10))

        runtime.clashPollVisibleInterval = .milliseconds(40)
        runtime.clashPollHiddenInterval = .seconds(30)
        runtime.fetchClashConnections = { _, _, _ in
            await recorder.next()
        }

        let model = Model(store: store, runtime: runtime)
        let integration = Integration(model: model)
        let proxy = NativeProxy(integration: integration)
        model.load()

        XCTAssertFalse(model.isPollingClashConnections)
        XCTAssertEqual(model.activeClashPollInterval, .seconds(30))

        model.start()
        for _ in 0..<200 where model.phase != .running {
            try await Task.sleep(for: .milliseconds(5))
        }
        XCTAssertEqual(model.phase, .running)
        XCTAssertTrue(model.isPollingClashConnections)

        // Wait for baseline poll
        for _ in 0..<100 {
            if await recorder.count >= 1 { break }
            try await Task.sleep(for: .milliseconds(10))
        }
        // Baseline must NOT count old connections
        XCTAssertEqual(model.session.count, 0)

        // Panel hidden -> visible switches interval to visible (2s default / 40ms test) and polls immediately!
        proxy.show(.activity, sample: false)
        XCTAssertTrue(model.panelVisible)
        XCTAssertEqual(model.activeClashPollInterval, .milliseconds(40))

        for _ in 0..<100 where model.session.count < 1 {
            try await Task.sleep(for: .milliseconds(10))
        }
        XCTAssertEqual(model.session.count, 1)
        XCTAssertEqual(model.session.counts["com.google.Chrome"], 1)
        let connEvent = model.events.first { $0.kind == .connection }
        guard case .connection(let recorded, _, _) = connEvent?.content else {
            return XCTFail("Expected Clash rule connection event")
        }
        XCTAssertTrue(recorded.viaClashRule)
        XCTAssertEqual(recorded.destination, "secret.example.org:443")
        // Diagnostics must keep redacting private hosts/process/app names
        XCTAssertFalse(model.diagnostics.contains("secret.example.org"))
        XCTAssertFalse(model.diagnostics.contains("Google Chrome"))

        // Hiding panel switches back to hidden interval
        proxy.hide()
        XCTAssertFalse(model.panelVisible)
        XCTAssertEqual(model.activeClashPollInterval, .seconds(30))

        // Stopping proxy cancels polling task cleanly
        model.stop()
        XCTAssertEqual(model.phase, .stopped)
        XCTAssertFalse(model.isPollingClashConnections)

        let countAfterStop = await recorder.count
        try await Task.sleep(for: .milliseconds(120))
        let countLater = await recorder.count
        XCTAssertEqual(countLater, countAfterStop)
    }

    @MainActor
    func testDisablingClashConnectionTrackingStopsAndPreventsAllRequests() async throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        let store = ConfigurationStore(file: dir.appending(path: "proxy.json"))
        let (config, _, _) = makeConfig()
        XCTAssertNil(config.clashConnectionTracking)
        XCTAssertFalse(config.trackClashConnections)
        try store.save(config)

        let recorder = PollRecorder(snapshots: [
            [makeConn(id: "c-1")],
            [makeConn(id: "c-1"), makeConn(id: "c-2")],
        ])

        let stub = StubSession()
        var runtime = ProxyRuntime(
            check: { EngineCheck(checked: true, cli: URL(fileURLWithPath: "/fixture")) },
            resolve: { $0 },
            running: { [] },
            probe: { _, _, _ in .success(2) },
            makeSession: { stub }
        )
        runtime.clashPollVisibleInterval = .milliseconds(30)
        runtime.clashPollHiddenInterval = .milliseconds(30)
        runtime.fetchClashConnections = { _, _, _ in
            await recorder.next()
        }

        let model = Model(store: store, runtime: runtime)
        model.load()
        XCTAssertFalse(model.config.trackClashConnections)

        // Start proxy with toggle OFF -> zero polling, zero requests
        model.start()
        for _ in 0..<200 where model.phase != .running {
            try await Task.sleep(for: .milliseconds(5))
        }
        XCTAssertEqual(model.phase, .running)
        XCTAssertFalse(model.isPollingClashConnections)
        try await Task.sleep(for: .milliseconds(100))
        let countWhileOff = await recorder.count
        XCTAssertEqual(countWhileOff, 0)

        // Turning toggle ON live while running starts polling without restarting ProxyBridge
        var enabled = model.config
        enabled.clashConnectionTracking = true
        try model.save(enabled)
        XCTAssertEqual(model.phase, .running)
        XCTAssertTrue(model.isPollingClashConnections)
        for _ in 0..<100 where model.session.count < 1 {
            try await Task.sleep(for: .milliseconds(10))
        }
        XCTAssertEqual(model.session.count, 1)

        // Turning toggle OFF live immediately cancels polling without restarting ProxyBridge
        var disabled = model.config
        disabled.clashConnectionTracking = false
        try model.save(disabled)
        XCTAssertEqual(model.phase, .running)
        XCTAssertFalse(model.isPollingClashConnections)
        let countAfterDisable = await recorder.count
        try await Task.sleep(for: .milliseconds(100))
        let countLater = await recorder.count
        XCTAssertEqual(countLater, countAfterDisable)

        model.stop()
    }

    func testISO8601ParsingAndCandidateCacheInvalidation() {
        var (config, _, _) = makeConfig(chromeEnabled: true, ports: "443")
        var tracker = ClashConnectionTracker()
        _ = tracker.ingest([], config: config)

        let fallback = Date(timeIntervalSince1970: 100)
        let samples: [(String, String, TimeInterval)] = [
            ("t1", "2026-12-24T15:10:01.123456+08:00", 1_798_096_201.123),
            ("t2", "2026-12-24T15:10:02+08:00", 1_798_096_202),
            ("t3", "2026-12-24T07:10:03.500Z", 1_798_096_203.5),
            ("t4", "2026-12-24T07:10:04Z", 1_798_096_204),
        ]
        let conns = samples.map { makeConn(id: $0.0, start: $0.1) }
        let hits = tracker.ingest(conns, config: config, now: fallback)
        XCTAssertEqual(hits.count, samples.count)
        for (hit, sample) in zip(hits, samples) {
            XCTAssertNotEqual(hit.time, fallback, "Timestamp \(sample.1) should parse instead of falling back")
            XCTAssertEqual(hit.time.timeIntervalSince1970, sample.2, accuracy: 0.01)
        }

        // Port 8443 initially rejected by cached candidates
        XCTAssertTrue(tracker.ingest([makeConn(id: "p1", port: "8443")], config: config).isEmpty)

        // Updating rule ports must invalidate cached candidates
        config.applications[0].rules[0].ports = "443,8443"
        let afterUpdate = tracker.ingest([makeConn(id: "p2", port: "8443")], config: config)
        XCTAssertEqual(afterUpdate.count, 1)
    }

    final class CountingCredentials: Credentials {
        var values = [UUID: String]()
        var readCount = 0
        func read(_ id: UUID) throws -> String {
            readCount += 1
            guard let v = values[id] else { throw ProxyIssue.password }
            return v
        }
        func add(_ password: String, id: UUID) throws { values[id] = password }
        func delete(_ id: UUID) { values.removeValue(forKey: id) }
    }

    @MainActor
    func testClashSecretCachingAndInvalidationOnSave() throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        let creds = CountingCredentials()
        let firstID = UUID()
        try creds.add("secret-1", id: firstID)
        let store = ConfigurationStore(file: dir.appending(path: "proxy.json"), credentials: creds)
        var (config, _, _) = makeConfig()
        config.clash?.secretCredentialID = firstID
        try store.save(config)

        let model = Model(store: store)
        model.load()
        XCTAssertEqual(model.readClashSecret(), "secret-1")
        XCTAssertEqual(model.readClashSecret(), "secret-1")
        XCTAssertEqual(model.readClashSecret(), "secret-1")
        XCTAssertEqual(creds.readCount, 1, "Repeated reads should reuse cached secret")

        // Saving a rotated secret updates the cache without requiring an extra Keychain read
        let secondID = UUID()
        var updated = model.config
        updated.clash?.secretCredentialID = secondID
        try model.save(updated, secret: (secondID, "secret-2"), syncClash: false)
        XCTAssertEqual(model.readClashSecret(), "secret-2")
        XCTAssertEqual(creds.readCount, 1)

        // Clearing secretCredentialID clears the cached value
        var cleared = model.config
        cleared.clash?.secretCredentialID = nil
        try model.save(cleared, syncClash: false)
        XCTAssertNil(model.readClashSecret())
    }

    @MainActor
    func testVisibilityToggleWhileStoppedAndFailureStopsPollingCleanly() async throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: dir) }
        let store = ConfigurationStore(file: dir.appending(path: "proxy.json"))
        var (config, _, _) = makeConfig()
        config.clashConnectionTracking = true
        try store.save(config)

        let recorder = PollRecorder(snapshots: [
            [makeConn(id: "base-1")],
            [makeConn(id: "base-1"), makeConn(id: "conn-1")],
            [makeConn(id: "base-1"), makeConn(id: "conn-1")],
        ])

        let stub = StubSession()
        var runtime = ProxyRuntime(
            check: { EngineCheck(checked: true, cli: URL(fileURLWithPath: "/fixture")) },
            resolve: { $0 },
            running: { [] },
            probe: { _, _, _ in .success(2) },
            makeSession: { stub }
        )
        runtime.clashPollVisibleInterval = .seconds(30)
        runtime.clashPollHiddenInterval = .seconds(60)
        runtime.fetchClashConnections = { _, _, _ in
            await recorder.next()
        }

        let model = Model(store: store, runtime: runtime)
        model.load()

        // Toggling panel visibility before start updates the interval without starting polling.
        model.setPanelVisible(true)
        XCTAssertTrue(model.panelVisible)
        XCTAssertEqual(model.activeClashPollInterval, .seconds(30))
        XCTAssertFalse(model.isPollingClashConnections)
        let countBeforeStart = await recorder.count
        XCTAssertEqual(countBeforeStart, 0)

        model.start()
        for _ in 0..<200 where model.phase != .running {
            try await Task.sleep(for: .milliseconds(5))
        }
        XCTAssertTrue(model.isPollingClashConnections)
        for _ in 0..<100 {
            if await recorder.count >= 1 { break }
            try await Task.sleep(for: .milliseconds(10))
        }
        let countAfterBaseline = await recorder.count
        XCTAssertEqual(countAfterBaseline, 1)

        // Redundant same-value visibility update must not cancel/restart polling or trigger an extra fetch.
        model.setPanelVisible(true)
        try await Task.sleep(for: .milliseconds(60))
        let countAfterRedundant = await recorder.count
        XCTAssertEqual(countAfterRedundant, countAfterBaseline)

        // Bridge failure must cancel Clash polling immediately and leave tracker reset.
        stub.event?(.failure(.scope))
        XCTAssertEqual(model.phase, .failed)
        XCTAssertFalse(model.isPollingClashConnections)
        XCTAssertFalse(model.clashState.tracker.hasBaseline)
        try await Task.sleep(for: .milliseconds(60))
        let countAfterFailure = await recorder.count
        XCTAssertEqual(countAfterFailure, countAfterBaseline)
    }
}
