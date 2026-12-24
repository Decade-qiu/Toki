import Foundation
import Testing
import TokiCore
import TokiData

private func snapshotJSON(total: Int = 2000) -> Data {
    let report = """
        {"totals":{"input":40,"output":30,"cached":100,"cache_creation":15,"total":\(total),
        "reasoning":0,"cost_cents":123},"daily":[{"date":"2026-03-08","tokens":40}]}
        """
    return Data(
        """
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
    let settings = Data(
        """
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
        let report = dashboard.snapshot.periods[period.rawValue]
        #expect(series.reduce(Int64(0)) { $0 + $1.tokens } == report?.totals.total)
        #expect(series.reduce(Int64(0)) { $0 + $1.costCents } == report?.totals.costCents)
        #expect(series.reduce(0) { $0 + Int($1.messages) } == report?.messages)
        #expect(series.reduce(0) { $0 + Int($1.sessions) } == report?.sessions)
        #expect(series.reduce(0) { $0 + Int($1.userMessages) } == report?.userMessages)
        #expect(report?.sourceRows(for: .prompts).reduce(0) { $0 + Int($1.value) } == report?.userMessages)
    }
    #expect(dashboard.providers.first?.meters.map(\.name) == ["Gemini 7d", "Gemini 5h", "Claude + GPT 7d", "Claude + GPT 5h"])
    #expect(compact(1_250_000) == "1.25M")
}

@Test func insightStylesAreIndependentAndPersisted() throws {
    var settings = try JSONDecoder().decode(Preferences.self, from: Data(#"{"theme":"dark"}"#.utf8))
    for section in InsightSection.allCases {
        #expect(settings[styleFor: section] == (section == .agents ? .pie : .list))
    }
    settings[styleFor: .models] = .pie
    var overrides = Preferences()
    overrides[styleFor: .agents] = .list
    overrides[styleFor: .cache] = .pie
    overrides[styleFor: .skills] = .pie
    overrides[styleFor: .mcp] = .pie
    overrides[styleFor: .skills] = .list
    let saved = try JSONDecoder().decode(Preferences.self, from: JSONEncoder().encode(overrides))
    let merged = settings.applying(saved)
    #expect(merged[styleFor: .agents] == .list)
    #expect(merged[styleFor: .models] == .pie)
    #expect(merged[styleFor: .cache] == .pie)
    #expect(merged[styleFor: .skills] == .list)
    #expect(merged[styleFor: .mcp] == .pie)
    #expect(merged.theme == "dark")
}

@Test func allTimeTrendKeepsNonTokenActivityAndEmptyYears() throws {
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = .gmt
    let days = """
        {"date":"2021-02-05","tokens":0,"messages":8,"user_messages":3,"sessions":2},
        {"date":"2021-08-17","tokens":22,"cost_cents":13,"messages":1,"user_messages":1,"sessions":1},
        {"date":"2026-03-08","tokens":40,"cost_cents":44}
        """
    let json = String(decoding: snapshotJSON(), as: UTF8.self)
        .replacingOccurrences(of: #"{"date":"2026-03-08","tokens":40}"#, with: days)
    let snapshot = try SnapshotFileSource.decode(Data(json.utf8)).snapshot
    let bars = snapshot.trend(.all, calendar: calendar)
    #expect(bars.first?.unit == .year)
    #expect(bars.map(\.costCents) == [13, 0, 0, 0, 0, 44])
    #expect(bars.map(\.sessions) == [3, 0, 0, 0, 0, 0])
    #expect(bars.map(\.messages) == [9, 0, 0, 0, 0, 0])
    #expect(bars.map(\.userMessages) == [4, 0, 0, 0, 0, 0])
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
    #expect(legacy.periods["day"]?.sourceRows(for: .messages).isEmpty == true)
    #expect(legacy.periods["day"]?.sourceRows(for: .cost).isEmpty == true)
}

@Test func agentMetricRankingsUseOnlyReportedValues() throws {
    let details = """
        "by_source":[
            {"name":"B","tokens":20,"cost_cents":123,"sessions":5,"messages":12,"user_messages":5},
            {"name":"A","tokens":30,"cost_cents":123,"sessions":4,"messages":20,"user_messages":3},
            {"name":"C","tokens":10,"cost_cents":456,"messages":0,"user_messages":0},
            {"name":"D","tokens":0,"sessions":1,"messages":33}
        ],
        "daily":
        """
    let json = String(decoding: snapshotJSON(), as: UTF8.self).replacingOccurrences(of: "\"daily\":", with: details)
    let snapshot = try SnapshotFileSource.decode(Data(json.utf8)).snapshot
    let report = try #require(snapshot.periods["month"])
    #expect(report.defaultAgentMetric == .sessions)
    #expect(report.sourceRows(for: .tokens).map(\.name) == ["A", "B", "C"])
    #expect(report.sourceRows(for: .cost).map(\.name) == ["C", "A", "B"])
    #expect(report.sourceRows(for: .cost).map(\.value) == [456, 123, 123])
    #expect(report.sourceRows(for: .sessions).map(\.name) == ["B", "A", "D"])
    #expect(report.sourceRows(for: .messages).map(\.name) == ["D", "A", "B"])
    #expect(report.sourceRows(for: .messages).map(\.value) == [33, 20, 12])
    #expect(report.sourceRows(for: .prompts).map(\.name) == ["B", "A"])
    #expect(report.sourceRows(for: .prompts).map(\.value) == [5, 3])
}

@Test func perModelCacheHitRateAndSkillMCPDrilldowns() throws {
    let details = """
        "by_model":[
            {"name":"claude-opus","tokens":1070,"input":100,"output":50,"cached":800,"cache_creation":100,"reasoning":20,"cost_cents":40},
            {"name":"gpt-5.3-codex","tokens":525,"input":50,"output":25,"cached":450,"cache_creation":0,"cost_cents":20},
            {"name":"zero-cache","tokens":120,"input":100,"output":20,"cached":0,"cache_creation":0}
        ],
        "skills":[
            {"name":"pets","tokens":1370,"invocations":8,"by_model":[
                {"name":"claude-opus","tokens":1070,"invocations":3},
                {"name":"gpt-5.3-codex","tokens":300,"invocations":5}
            ]}
        ],
        "mcp_tools":[
            {"name":"github","count":6,"by_model":[
                {"name":"claude-opus","count":4},
                {"name":"gpt-5.3-codex","count":2}
            ]}
        ],
        "daily":
        """
    let json = String(decoding: snapshotJSON(), as: UTF8.self).replacingOccurrences(of: "\"daily\":", with: details)
    let report = try #require(try SnapshotFileSource.decode(Data(json.utf8)).snapshot.periods["month"])

    // Standard prompt cache hit rate: cached / (input + cached + cache_creation), sorted by cached desc.
    #expect(report.cacheRows.map(\.name) == ["claude-opus", "gpt-5.3-codex", "zero-cache"])
    #expect(report.cacheRows[0].cached == 800)
    #expect(report.cacheRows[0].cacheCreation == 100)
    #expect(report.cacheRows[0].promptTokens == 1000)
    #expect(abs(report.cacheRows[0].hitRate - 0.8) < 0.0001)
    #expect(abs(report.cacheRows[1].hitRate - 0.9) < 0.0001)
    #expect(report.cacheRows[2].hitRate == 0)

    // Skill rows support both token and call metrics, with model drilldown ordered and scaled by the active metric.
    #expect(report.hasSkillTokens && report.hasSkillCalls)
    let byTokens = try #require(report.skillRows(for: .tokens).first)
    #expect(byTokens.name == "pets" && byTokens.value == 1370 && byTokens.secondary == 8)
    #expect(byTokens.models.map(\.name) == ["claude-opus", "gpt-5.3-codex"])
    #expect(byTokens.models[0].value == 1070 && byTokens.models[0].secondary == 3)
    #expect(abs(byTokens.models[0].share - (1070.0 / 1370.0)) < 0.0001)

    let byCalls = try #require(report.skillRows(for: .calls).first)
    #expect(byCalls.name == "pets" && byCalls.value == 8 && byCalls.secondary == 1370)
    #expect(byCalls.models.map(\.name) == ["gpt-5.3-codex", "claude-opus"])
    #expect(byCalls.models[0].value == 5 && byCalls.models[0].secondary == 300)
    #expect(abs(byCalls.models[0].share - (5.0 / 8.0)) < 0.0001)

    // MCP rows support model drilldown by call count.
    let mcp = try #require(report.mcpRows.first)
    #expect(mcp.name == "github" && mcp.value == 6)
    #expect(mcp.models.map(\.name) == ["claude-opus", "gpt-5.3-codex"])
    #expect(mcp.models.map(\.value) == [4, 2])
    #expect(abs(mcp.models[0].share - (4.0 / 6.0)) < 0.0001)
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
    settings.planLongSelections = [
        .init(provider: "codex", quota: "seven_day"),
        .init(provider: "codex", quota: "five_hour"),
    ]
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
    NativePreferences.migrate(
        defaults: defaults,
        preview: [
            NativePreferences.key: data, "GeminiProxy.follow": true, "unknown": "secret",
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

@Test func quotaThresholdDisplayAndBoundaries() {
    var settings = Preferences().applying(Preferences())
    let remaining = settings.quotaThresholds
    #expect(remaining.warning == 50)
    #expect(remaining.critical == 20)
    #expect(remaining.warningRange == 21...99)
    #expect(remaining.criticalRange == 0...49)
    #expect(remaining.severity(usedPercent: 49.99) == .normal)
    #expect(remaining.severity(usedPercent: 50) == .warning)
    #expect(remaining.severity(usedPercent: 79.99) == .warning)
    #expect(remaining.severity(usedPercent: 80) == .critical)

    settings.planValueSemantics = "used"
    let used = settings.quotaThresholds
    #expect(used.warning == 50)
    #expect(used.critical == 80)
    #expect(used.warningRange == 1...79)
    #expect(used.criticalRange == 51...100)
    #expect(used.usedPercent(forDisplay: 65) == 65)

    settings.warningPercent = remaining.usedPercent(forDisplay: 35)
    settings.criticalPercent = remaining.usedPercent(forDisplay: 0)
    #expect(settings.quotaThresholds.warning == 65)
    #expect(settings.quotaThresholds.critical == 100)
    settings.planValueSemantics = "remaining"
    #expect(settings.quotaThresholds.warning == 35)
    #expect(settings.quotaThresholds.critical == 0)
}

@Test func quotaIconUsesWorstVisibleAlertAndPreservesSavedLimits() throws {
    let file = Data(#"{"warning_percent":30,"critical_percent":90}"#.utf8)
    let dashboard = try SnapshotFileSource.decode(snapshotJSON(), settings: file)
    var settings = dashboard.settings.applying(Preferences())
    #expect(settings.quotaThresholds.warning == 70)
    #expect(settings.quotaThresholds.critical == 10)
    func presentation() -> StatusBarPresentation {
        StatusBarPresentation.resolve(dashboard: dashboard, settings: settings)
    }
    settings.titleMode = "plan"
    settings.planShortSelection = .init(provider: "codex", quota: "seven_day")
    #expect(presentation().buttonTitle == " 75%")
    #expect(presentation().iconSeverity == .warning)
    settings.planValueSemantics = "used"
    #expect(presentation().buttonTitle == " 25%")
    #expect(presentation().iconSeverity == .warning)
    settings.warningPercent = 25
    settings.criticalPercent = 40
    settings.titleMode = "alerts"
    #expect(presentation().iconSeverity == .critical)
    #expect(presentation().buttonTitle == " 2 alerts")
    settings.statusBarShowIcon = false
    #expect(presentation().iconSeverity == .normal)
    #expect(presentation().buttonTitle == "2 alerts")
    settings.statusBarShowIcon = true
    settings.visibleProviders = ["claude_code"]
    #expect(presentation().iconSeverity == .normal)
    #expect(presentation().buttonTitle == " ✓")
}

@Test func statusBarIconDefaultAndOtherModes() throws {
    let snapshot = try SnapshotFileSource.decode(snapshotJSON()).snapshot
    let emptySnapshot = try SnapshotFileSource.decode(snapshotJSON(total: 0)).snapshot

    let defaults = Preferences()
    #expect(defaults.statusBarShowIcon == nil)
    #expect(defaults.showsStatusBarIcon)
    let defaultPresentation = StatusBarPresentation.resolve(
        dashboard: Dashboard(snapshot: snapshot, settings: defaults),
        settings: defaults
    )
    #expect(defaultPresentation == .init(showsIcon: true, title: "2.0K"))
    #expect(defaultPresentation.buttonTitle == " 2.0K")

    // Hidden icon preserves original text across all non-icon_only modes without leading space.
    var settings = Preferences()
    settings.statusBarShowIcon = false
    for (mode, expected) in [("token", "2.0K"), ("plan", "60%"), ("combined", "2.0K · 60%"), ("alerts", "✓")] {
        settings.titleMode = mode
        let dashboard = Dashboard(snapshot: snapshot, settings: settings)
        let presentation = StatusBarPresentation.resolve(dashboard: dashboard, settings: settings)
        #expect(!presentation.showsIcon)
        #expect(presentation.title == expected)
        #expect(presentation.buttonTitle == expected)
        #expect(settings.titleMode == mode)
    }

    // Token mode with zero usage still keeps its existing "0" text when icon is hidden.
    settings.titleMode = "token"
    let zeroToken = StatusBarPresentation.resolve(
        dashboard: Dashboard(snapshot: emptySnapshot, settings: settings),
        settings: settings
    )
    #expect(zeroToken == .init(showsIcon: false, title: "0"))
    #expect(zeroToken.buttonTitle == "0")

    // Missing dashboard keeps icon-only when icon is enabled, and uses placeholder when hidden.
    #expect(StatusBarPresentation.resolve(dashboard: nil, settings: Preferences()).buttonTitle == "")
    let nilDashboardHidden = StatusBarPresentation.resolve(dashboard: nil, settings: settings)
    #expect(nilDashboardHidden == .init(showsIcon: false, title: StatusBarPresentation.placeholder))
    #expect(nilDashboardHidden.buttonTitle == StatusBarPresentation.placeholder)

    // Sample mode keeps "Demo" while honoring icon visibility.
    #expect(StatusBarPresentation.resolve(dashboard: nil, settings: Preferences(), sample: true).buttonTitle == " Demo")
    let sampleHidden = StatusBarPresentation.resolve(dashboard: nil, settings: settings, sample: true)
    #expect(sampleHidden == .init(showsIcon: false, title: "Demo"))
    #expect(sampleHidden.buttonTitle == "Demo")
}

@Test func iconOnlyHiddenIconConflictFallbackPriority() throws {
    let snapshot = try SnapshotFileSource.decode(snapshotJSON()).snapshot
    let emptyUsageSnapshot = try SnapshotFileSource.decode(snapshotJSON(total: 0)).snapshot

    // Icon enabled in icon_only mode preserves existing icon-only behavior.
    var settings = Preferences()
    settings.titleMode = "icon_only"
    let iconOnlyVisible = StatusBarPresentation.resolve(
        dashboard: Dashboard(snapshot: snapshot, settings: settings),
        settings: settings
    )
    #expect(iconOnlyVisible == .init(showsIcon: true, title: ""))
    #expect(iconOnlyVisible.buttonTitle == "")

    // Conflict 1: icon hidden + icon_only with quota data -> prioritizes quota percentage, keeps titleMode.
    settings.statusBarShowIcon = false
    let withQuota = StatusBarPresentation.resolve(
        dashboard: Dashboard(snapshot: snapshot, settings: settings),
        settings: settings
    )
    #expect(withQuota == .init(showsIcon: false, title: "60%"))
    #expect(withQuota.buttonTitle == "60%")
    #expect(settings.titleMode == "icon_only")

    // Respects used semantics, provider name option, and auto fallback if configured provider is unavailable.
    settings.planValueSemantics = "used"
    settings.planTitleShowProvider = true
    settings.planShortSelection = .init(provider: "claude_code", quota: "five_hour")
    let fallbackQuota = StatusBarPresentation.resolve(
        dashboard: Dashboard(snapshot: snapshot, settings: settings),
        settings: settings
    )
    #expect(fallbackQuota == .init(showsIcon: false, title: "Codex 40%"))
    #expect(settings.titleMode == "icon_only")

    // Conflict 2: no quota data + has token usage -> displays token usage, keeps titleMode.
    var noQuotaSettings = Preferences()
    noQuotaSettings.titleMode = "icon_only"
    noQuotaSettings.statusBarShowIcon = false
    noQuotaSettings.visibleProviders = []
    let withTokensOnly = StatusBarPresentation.resolve(
        dashboard: Dashboard(snapshot: snapshot, settings: noQuotaSettings),
        settings: noQuotaSettings
    )
    #expect(withTokensOnly == .init(showsIcon: false, title: "2.0K"))
    #expect(withTokensOnly.buttonTitle == "2.0K")
    #expect(noQuotaSettings.titleMode == "icon_only")

    // If today has 0 tokens but all-time has token usage, still falls back to available token usage.
    let zeroDayReport = #"{"totals":{"input":0,"output":0,"cached":0,"cache_creation":0,"total":0,"reasoning":0,"cost_cents":0}}"#
    let allTimeReport = #"{"totals":{"input":123,"output":45,"cached":0,"cache_creation":0,"total":168,"reasoning":0,"cost_cents":0}}"#
    let historyOnlyJSON = Data(
        """
        {"schema_version":2,"generated_at":"2026-03-09T03:00:00Z","heatmap":null,
         "periods":{"day":\(zeroDayReport),"week":\(zeroDayReport),"month":\(zeroDayReport),"all":\(allTimeReport)},
         "quotas":null}
        """.utf8)
    let historyOnlySnapshot = try SnapshotFileSource.decode(historyOnlyJSON).snapshot
    let withHistoricalTokens = StatusBarPresentation.resolve(
        dashboard: Dashboard(snapshot: historyOnlySnapshot, settings: noQuotaSettings),
        settings: noQuotaSettings
    )
    #expect(withHistoricalTokens == .init(showsIcon: false, title: "168"))
    #expect(noQuotaSettings.titleMode == "icon_only")

    // Conflict 3: neither quota data nor token usage -> placeholder to keep menu bar clickable.
    let noData = StatusBarPresentation.resolve(
        dashboard: Dashboard(snapshot: emptyUsageSnapshot, settings: noQuotaSettings),
        settings: noQuotaSettings
    )
    #expect(noData == .init(showsIcon: false, title: StatusBarPresentation.placeholder))
    #expect(noData.buttonTitle == StatusBarPresentation.placeholder)
    #expect(noQuotaSettings.titleMode == "icon_only")

    // Conflict 4: dashboard not loaded yet -> placeholder, keeps titleMode.
    let loadingNoData = StatusBarPresentation.resolve(dashboard: nil, settings: noQuotaSettings)
    #expect(loadingNoData == .init(showsIcon: false, title: StatusBarPresentation.placeholder))
    #expect(noQuotaSettings.titleMode == "icon_only")

    // Re-enabling icon restores original icon_only behavior cleanly.
    noQuotaSettings.statusBarShowIcon = true
    let restored = StatusBarPresentation.resolve(
        dashboard: Dashboard(snapshot: snapshot, settings: noQuotaSettings),
        settings: noQuotaSettings
    )
    #expect(restored == .init(showsIcon: true, title: ""))
    #expect(restored.buttonTitle == "")
    #expect(noQuotaSettings.titleMode == "icon_only")
}

@Test func statusBarShowIconPersistenceAndOverrides() throws {
    // Legacy JSON without statusBarShowIcon defaults to showing icon.
    let legacy = try JSONDecoder().decode(Preferences.self, from: Data(#"{"titleMode":"plan"}"#.utf8))
    #expect(legacy.statusBarShowIcon == nil)
    #expect(legacy.showsStatusBarIcon)

    // Snake-case settings.json decodes status_bar_show_icon properly.
    let fileSettings = Data(#"{"title_mode":"icon_only","status_bar_show_icon":false}"#.utf8)
    let decodedFromFile = try SnapshotFileSource.decode(snapshotJSON(), settings: fileSettings)
    #expect(decodedFromFile.settings.titleMode == "icon_only")
    #expect(decodedFromFile.settings.statusBarShowIcon == false)
    #expect(!decodedFromFile.settings.showsStatusBarIcon)
    #expect(decodedFromFile.title == "60%")

    // Overrides merge cleanly in both directions.
    var base = Preferences()
    base.titleMode = "icon_only"
    base.statusBarShowIcon = false
    #expect(base.applying(Preferences()).statusBarShowIcon == false)
    var showOverride = Preferences()
    showOverride.statusBarShowIcon = true
    #expect(base.applying(showOverride).statusBarShowIcon == true)
    #expect(base.applying(showOverride).titleMode == "icon_only")

    // UserDefaults round-trip and preview migration preserve explicit false.
    let domain = "TokiTests.StatusIcon.\(UUID().uuidString)"
    let defaults = try #require(UserDefaults(suiteName: domain))
    defer { defaults.removePersistentDomain(forName: domain) }
    var saved = Preferences()
    saved.titleMode = "icon_only"
    saved.statusBarShowIcon = false
    let encoded = try JSONEncoder().encode(saved)
    NativePreferences.migrate(defaults: defaults, preview: [NativePreferences.key: encoded])
    let loadedData = try #require(defaults.data(forKey: NativePreferences.key))
    let loaded = try JSONDecoder().decode(Preferences.self, from: loadedData)
    #expect(loaded.statusBarShowIcon == false)
    #expect(loaded.titleMode == "icon_only")
}

@Test func glassBackgroundPreferencesClampingAndPersistence() throws {
    // Legacy JSON without glass settings defaults to disabled and 55% transparency.
    let legacy = try JSONDecoder().decode(Preferences.self, from: Data(#"{"theme":"dark"}"#.utf8))
    #expect(legacy.glassBackgroundEnabled == nil)
    #expect(!legacy.isGlassBackgroundEnabled)
    #expect(legacy.glassTransparencyPercent == nil)
    #expect(legacy.resolvedGlassTransparencyPercent == Preferences.defaultGlassTransparencyPercent)

    // Snake-case settings.json decodes glass settings properly.
    let fileSettings = Data(#"{"glass_background_enabled":true,"glass_transparency_percent":75}"#.utf8)
    let decoded = try SnapshotFileSource.decode(snapshotJSON(), settings: fileSettings)
    #expect(decoded.settings.isGlassBackgroundEnabled)
    #expect(decoded.settings.resolvedGlassTransparencyPercent == 75)

    // Out-of-bounds transparency percentages clamp cleanly on both resolution and merge.
    var base = Preferences()
    base.glassBackgroundEnabled = true
    base.glassTransparencyPercent = 5
    #expect(base.resolvedGlassTransparencyPercent == Preferences.glassTransparencyRange.lowerBound)
    #expect(base.applying(Preferences()).glassTransparencyPercent == Preferences.glassTransparencyRange.lowerBound)

    var high = Preferences()
    high.glassTransparencyPercent = 150
    let mergedHigh = base.applying(high)
    #expect(mergedHigh.isGlassBackgroundEnabled)
    #expect(mergedHigh.glassTransparencyPercent == Preferences.glassTransparencyRange.upperBound)
    #expect(mergedHigh.resolvedGlassTransparencyPercent == Preferences.glassTransparencyRange.upperBound)

    var disable = Preferences()
    disable.glassBackgroundEnabled = false
    let mergedDisabled = mergedHigh.applying(disable)
    #expect(!mergedDisabled.isGlassBackgroundEnabled)
    #expect(mergedDisabled.resolvedGlassTransparencyPercent == Preferences.glassTransparencyRange.upperBound)

    // UserDefaults round-trip preserves glass toggle and transparency value.
    let domain = "TokiTests.GlassBackground.\(UUID().uuidString)"
    let defaults = try #require(UserDefaults(suiteName: domain))
    defer { defaults.removePersistentDomain(forName: domain) }
    var saved = Preferences()
    saved.glassBackgroundEnabled = true
    saved.glassTransparencyPercent = 80
    let encoded = try JSONEncoder().encode(saved)
    NativePreferences.migrate(defaults: defaults, preview: [NativePreferences.key: encoded])
    let loadedData = try #require(defaults.data(forKey: NativePreferences.key))
    let loaded = try JSONDecoder().decode(Preferences.self, from: loadedData)
    #expect(loaded.glassBackgroundEnabled == true)
    #expect(loaded.glassTransparencyPercent == 80)
}

@Test func dashboardLayoutPreferencesRoundTrip() throws {
    let old = try JSONDecoder().decode(Preferences.self, from: Data(#"{"homeHeatmapEnabled":false}"#.utf8))
    #expect(old.homeTrendEnabled == nil)
    #expect(old.activitySpan == nil)
    var local = Preferences()
    local.homeTrendEnabled = false
    local.activitySpan = 365
    let merged = old.applying(try JSONDecoder().decode(Preferences.self, from: JSONEncoder().encode(local)))
    #expect(merged.homeTrendEnabled == false)
    #expect(merged.activitySpan == 365)
}
