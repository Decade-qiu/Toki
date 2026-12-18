import Foundation
import Testing
import TokiCore
import TokiData

private func snapshotJSON(total: Int = 2000) -> Data {
    let report = """
        {"totals":{"input":40,"output":30,"cached":100,"cache_creation":15,"total":\(total),
        "reasoning":0,"cost_cents":123},"daily":[{"date":"2026-03-08","tokens":40}]}
        """
    return Data("""
        {"schema_version":2,"generated_at":"2026-03-09T03:00:00.123456789Z","heatmap":null,
         "periods":{"day":\(report),"week":\(report),"month":\(report),"all":\(report)},
         "quotas":[{"provider":"claude-code","display_name":"Claude Code","status":"not_configured","quotas":null},
         {"provider":"codex","display_name":"Codex","status":"available","quotas":[
         {"key":"five_hour","label":"5 hours","remaining_percent":60,"used_percent":40,
          "resets_at":"2026-03-09T10:00:00+08:00"},
         {"key":"seven_day","label":"7 days","remaining_percent":75,"used_percent":25},
         {"key":"code_review","label":"Reviews","remaining_percent":0,"used_percent":100}]}]}
        """.utf8)
}

@Test func fileSchemaAndStatusTitle() throws {
    let settings = Data("""
        {"width_mode":"long","title_mode":"plan","visible_providers":["codex"],
         "plan_long_selections":[{"provider":"codex","quota":"five_hour"},{"provider":"auto","quota":"seven_day"}]}
        """.utf8)
    let d = try SnapshotFileSource.decode(snapshotJSON(), settings: settings)
    #expect(d.title == "60% · 75%")
    #expect(d.providers.count == 1)
    #expect(d.providers.first?.meters.map(\.name) == ["7d", "5h"])
    #expect(d.providers.first?.meters.last?.resetsAt != nil)
    #expect(d.snapshot.periods["day"]?.totals.cacheTotal == 115)
    #expect(d.snapshot.periods["month"]?.totals.cost == "$1.23")
    #expect(d.snapshot.generatedAt.timeIntervalSince1970.truncatingRemainder(dividingBy: 1) > 0.12)
}

@Test func titleSettingsAndEmptyUsage() throws {
    let d = try SnapshotFileSource.decode(snapshotJSON(total: 0), settings: Data("bad".utf8))
    #expect(d.title == "0")
    #expect(d.snapshot.periods["week"]?.totals.cacheShare == 0)
    var settings = Preferences()
    settings.visibleProviders = []
    settings.titleMode = "icon_only"
    let hidden = Dashboard(snapshot: d.snapshot, settings: settings)
    #expect(hidden.providers.isEmpty)
    #expect(hidden.title.isEmpty)
    settings.titleMode = "combined"
    settings.visibleProviders = ["codex"]
    settings.planValueSemantics = "used"
    #expect(Dashboard(snapshot: d.snapshot, settings: settings).title == "0 · 40%")
}

@Test func rejectedFiles() {
    for json in ["{", "{}", #"{"schema_version":2,"periods":{}}"#] {
        #expect(throws: SourceError.self) { try SnapshotFileSource.decode(Data(json.utf8)) }
    }
    do {
        _ = try SnapshotFileSource.decode(Data(#"{"schema_version":5}"#.utf8))
        Issue.record("Accepted unsupported format")
    } catch SourceError.unsupported(5) {
    } catch { Issue.record("Incorrect error: \(error)") }
}

@Test func localDayAndMissingDates() throws {
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = try #require(TimeZone(identifier: "America/Los_Angeles"))
    let snapshot = try SnapshotFileSource.decode(snapshotJSON()).snapshot
    let week = snapshot.trend(.week, calendar: calendar)
    #expect(week.map(\.tokens) == [0, 0, 0, 0, 0, 0, 40])
    #expect(snapshot.trend(.month, calendar: calendar).count == 30)
    #expect(snapshot.activity(days: 365, calendar: calendar).count == 365)
    #expect(week.allSatisfy { calendar.component(.hour, from: $0.date) == 0 })
}

@Test func fixtureCoversAllPeriods() {
    let dashboard = Dashboard.sample()
    for period in Period.allCases {
        let series = dashboard.snapshot.trend(period)
        #expect(series.reduce(Int64(0)) { $0 + $1.tokens } == dashboard.snapshot.periods[period.rawValue]?.totals.total)
    }
    #expect(dashboard.providers.first?.meters.map(\.name) == ["Gemini 7d", "Gemini 5h", "Claude + GPT 7d", "Claude + GPT 5h"])
    #expect(compact(1_250_000) == "1.25M")
}

@Test func readsOnlySnapshotAndSettings() async throws {
    let folder = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
    try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: false)
    defer { try? FileManager.default.removeItem(at: folder) }
    let source = SnapshotFileSource(directory: folder)
    await #expect(throws: SourceError.self) { try await source.load() }
    let fixture = snapshotJSON()
    let file = folder.appending(path: "snapshot-cache.json")
    try fixture.write(to: file)
    let loaded = try await source.load()
    #expect(loaded.title == "2.0K")
    #expect(try Data(contentsOf: file) == fixture)
    #expect(try FileManager.default.contentsOfDirectory(atPath: folder.path) == ["snapshot-cache.json"])
}

@Test func insightRankingsAndFallbacks() throws {
    let details = """
        "by_source":[{"name":"A","sessions":2,"tokens":100},{"name":"B","sessions":4,"tokens":1}],
        "by_model":[{"name":"Free","tokens":300},{"name":"Priced","tokens":100,"cost_cents":123}],
        "skills":[{"name":"review","tokens":0,"invocations":4}],
        "mcp_tools":[{"name":"web","count":0},{"name":"files","count":7}],
        "daily":
        """
    let json = String(decoding: snapshotJSON(), as: UTF8.self).replacingOccurrences(of: "\"daily\":", with: details)
    let snapshot = try SnapshotFileSource.decode(Data(json.utf8)).snapshot
    let report = try #require(snapshot.periods["month"])
    #expect(report.tokenRows.map(\.name) == ["Free", "Priced"])
    #expect(report.costRows.map(\.value) == [123])
    #expect(report.unpriced == ["Free"])
    #expect(report.hasSourceSessions)
    #expect(report.sourceRows.map(\.name) == ["B", "A"])
    #expect(report.mcpRows.map(\.value) == [7])
    #expect(!report.hasSkillTokens)
    #expect(report.skillRows.first?.value == 4)

    let old = json.replacingOccurrences(of: "\"sessions\":2,", with: "")
        .replacingOccurrences(of: "\"sessions\":4,", with: "")
    let legacy = try SnapshotFileSource.decode(Data(old.utf8)).snapshot
    #expect(legacy.periods["day"]?.sourceRows.map(\.value) == [100, 1])
}

@Test func independentPreferenceOverrides() throws {
    var base = Preferences()
    base.language = "zh"
    base.popoverHotkeyEnabled = true
    base.surfaceMode = "desktop_floating"
    base.warningPercent = 90
    base.criticalPercent = 70
    var overrides = Preferences()
    overrides.refreshSeconds = -1
    overrides.visibleProviders = []
    overrides.planShortSelection = .init(provider: "codex", quota: "five_hour")
    let decoded = try JSONDecoder().decode(Preferences.self, from: JSONEncoder().encode(overrides))
    #expect(overrides == decoded)
    #expect(base.applying(decoded).popoverHotkeyEnabled == true)
    #expect(base.applying(decoded).surfaceMode == "desktop_floating")
    let result = base.applying(decoded, inheritWindow: false)
    #expect(result.language == "zh")
    #expect(result.refreshSeconds == 30)
    #expect(result.visibleProviders == [])
    #expect(result.criticalPercent == 91)
    #expect(result.popoverHotkeyEnabled == false)
    #expect(result.surfaceMode == "popover")
    #expect(base.surfaceMode == "desktop_floating")
    #expect(base.visibleProviders == nil)
}

@Test func sampleCostBreakdownAndProviderSettings() {
    let sample = Dashboard.sample()
    for report in sample.snapshot.periods.values {
        #expect(report.costRows.reduce(Int64(0)) { $0 + $1.value } == report.totals.costCents)
        #expect(report.hasSkillTokens)
    }
    var settings = Preferences()
    settings.providerOrder = ["codex", "antigravity"]
    settings.visibleProviders = ["antigravity", "codex"]
    let d = Dashboard(snapshot: sample.snapshot, settings: settings)
    #expect(d.providers.map(\.id) == ["codex", "antigravity"])
}

@Test func combinedMenuBarMatchesSelectedMetrics() throws {
    let snapshot = try SnapshotFileSource.decode(snapshotJSON()).snapshot
    var settings = Preferences()
    settings.titleMode = "combined"
    settings.widthMode = "long"
    settings.tokenLongMetrics = ["today_cost", "today_tokens"]
    settings.planLongSelections = [.init(provider: "codex", quota: "seven_day"),
                                   .init(provider: "codex", quota: "five_hour")]
    #expect(settings.statusMetrics == ["today_cost"])
    #expect(settings.statusQuotas.count == 1)
    #expect(Dashboard(snapshot: snapshot, settings: settings).title == "$1.23 · 75%")
    settings.widthMode = "short"
    #expect(Dashboard(snapshot: snapshot, settings: settings).title == "2.0K · 60%")
}

@Test func activityCalendarBoundaries() throws {
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = try #require(TimeZone(identifier: "America/Los_Angeles"))
    let snapshot = try SnapshotFileSource.decode(snapshotJSON()).snapshot
    let leap = snapshot.activity(year: 2024, calendar: calendar)
    #expect(leap.count == 366)
    #expect(calendar.component(.day, from: leap[59].date) == 29)
    #expect(calendar.component(.month, from: leap[59].date) == 2)
    let current = snapshot.activity(year: 2026, calendar: calendar)
    #expect(current.count == 67)
    #expect(current.last?.tokens == 40)
    #expect(snapshot.activity(year: 2027, calendar: calendar).isEmpty)
    #expect(current.allSatisfy { calendar.component(.hour, from: $0.date) == 0 })
}

@Test func expandedModelsHaveConsistentCosts() throws {
    let report = try #require(Dashboard.sample().snapshot.periods["month"])
    #expect(report.tokenRows.count == 12)
    #expect(Set(report.tokenRows.map(\.name)) == Set(report.costRows.map(\.name)))
    #expect(report.costRows.reduce(Int64(0)) { $0 + $1.value } == report.totals.costCents)
}

@Test func previewMigrationIsOneTimeAndPreservesExplicitOff() throws {
    let domain = "TokiTests.\(UUID().uuidString)"
    let defaults = try #require(UserDefaults(suiteName: domain))
    defer { defaults.removePersistentDomain(forName: domain) }
    defaults.set(false, forKey: "GeminiProxy.follow")
    var preview = Preferences()
    preview.language = "zh"
    let data = try JSONEncoder().encode(preview)
    NativePreferences.migrate(defaults: defaults, preview: [
        NativePreferences.key: data, "GeminiProxy.follow": true, "unknown": "secret"
    ])
    #expect(defaults.data(forKey: NativePreferences.key) == data)
    #expect(!defaults.bool(forKey: "GeminiProxy.follow"))
    #expect(defaults.object(forKey: "unknown") == nil)
    defaults.removeObject(forKey: NativePreferences.key)
    NativePreferences.migrate(defaults: defaults, preview: [NativePreferences.key: data])
    #expect(defaults.data(forKey: NativePreferences.key) == nil)
}

@Test func collectorExitCodesAndCancellation() async throws {
    let root = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
    try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: root) }
    let helper = root.appending(path: "collector fixture")
    func fixture(_ script: String, timeout: Duration = .seconds(5)) throws -> Collector {
        let content = """
        #!/bin/sh
        test "$1" = refresh && test -d "$DECADE_DATA_DIR" || exit 1
        \(script)
        """
        try content.write(to: helper, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: helper.path)
        return Collector(executable: helper, directory: root, timeout: timeout)
    }
    for outcome in [CollectionResult.success, .partial, .busy, .incompatible, .backupFailed] {
        let client = try fixture("exit \(outcome.rawValue)")
        let result = try await client.refresh()
        #expect(result == outcome)
    }
    let stalled = try fixture("trap '' TERM\nexec /bin/sleep 8", timeout: .milliseconds(500))
    let started = ContinuousClock.now
    let result = try await stalled.refresh()
    #expect(result == .timeout)
    #expect(ContinuousClock.now - started < .seconds(4))
    let client = try fixture("exec /bin/sleep 8")
    let job = Task { try await client.refresh() }
    try await Task.sleep(for: .milliseconds(80))
    job.cancel()
    await #expect(throws: CancellationError.self) { try await job.value }
}

@MainActor
@Test func coalescesAndStopsActiveChild() async throws {
    let root = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
    try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: root) }
    let helper = root.appending(path: "stub")
    let log = root.appending(path: "starts")
    let script = """
    #!/bin/sh
    echo $$ >> "$DECADE_DATA_DIR/starts"
    exec /bin/sleep 30
    """
    try script.write(to: helper, atomically: true, encoding: .utf8)
    try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: helper.path)
    let coordinator = RefreshCoordinator(collector: Collector(executable: helper, directory: root))
    defer { coordinator.stop() }
    for _ in 0..<4 {
        coordinator.start { _ in Issue.record("Unexpected callback on termination") }
    }
    for _ in 0..<100 {
        if FileManager.default.fileExists(atPath: log.path) { break }
        try await Task.sleep(for: .milliseconds(50))
    }
    let entries = try String(contentsOf: log, encoding: .utf8).split(separator: "\n")
    #expect(entries.count == 1)
    let pid = try #require(Int32(entries[0]))
    coordinator.stop()
    #expect(kill(pid, 0) == -1)
    #expect(!coordinator.running)
}
