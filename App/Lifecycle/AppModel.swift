import ServiceManagement
import SwiftUI
import TokiCore
import TokiData
import TokiProxy

enum Page {
    case overview, activity, insights, proxy, settings

    var showsUsage: Bool { self == .overview || self == .activity || self == .insights }
}

enum SettingsSection { case statusBar, providers, window, charts }
enum ModelMetric { case tokens, cost }

@MainActor
final class AppModel: ObservableObject {
    let interaction = ViewInteractionState()
    let reports = ReportState()
    @Published private(set) var dashboard: Dashboard?
    @Published private(set) var settings = Preferences()
    private(set) var calendar: Calendar = AppModel.makeCalendar(firstWeekday: nil)
    @Published private(set) var loading = false
    @Published private(set) var failure: SourceError?
    @Published private(set) var page: Page = .overview {
        didSet {
            if page == .activity && oldValue != page && !rhythmFilter.isEmpty && filteredHours == nil { loadRhythm() }
        }
    }
    let activityNavigation = ActivityNavigation()
    @Published private(set) var sample: Bool

    // Forwarded so existing coordinators, smoke checks and tests can keep using
    // AppModel as the façade. These are not @Published: SwiftUI views must
    // observe `interaction` / `reports` to refresh when the values change.
    var range: UsageRange {
        get { reports.range }
        set { reports.range = newValue }
    }
    var editingDates: Bool {
        get { interaction.editingDates }
        set { interaction.editingDates = newValue }
    }
    var customDates: UsageRange? {
        get { reports.customDates }
        set { reports.customDates = newValue }
    }
    var report: Report? {
        get { reports.report }
        set { reports.report = newValue }
    }
    var reportFailed: Bool {
        get { reports.reportFailed }
        set { reports.reportFailed = newValue }
    }
    var reportCalendar: Calendar? {
        get { reports.reportCalendar }
        set { reports.reportCalendar = newValue }
    }
    var reportTask: Task<Void, Never>? {
        get { reports.reportTask }
        set { reports.reportTask = newValue }
    }
    var reportCache: [(ReportWindow, Report)] {
        get { reports.reportCache }
        set { reports.reportCache = newValue }
    }
    var bars: [Bucket] {
        get { reports.bars }
        set { reports.bars = newValue }
    }
    var selectedDay: LocalDay? {
        get { interaction.selectedDay }
        set { interaction.selectedDay = newValue }
    }
    var settingsSection: SettingsSection? {
        get { interaction.settingsSection }
        set { interaction.settingsSection = newValue }
    }
    var expanded: Set<String> {
        get { interaction.expanded }
        set { interaction.expanded = newValue }
    }
    var breakdowns: Set<InsightSection> {
        get { interaction.breakdowns }
        set { interaction.breakdowns = newValue }
    }
    var drilldowns: Set<String> {
        get { interaction.drilldowns }
        set { interaction.drilldowns = newValue }
    }
    var trendMetric: AgentMetric {
        get { interaction.trendMetric }
        set { interaction.trendMetric = newValue }
    }
    var rhythmMetric: RhythmMetric {
        get { interaction.rhythmMetric }
        set { interaction.rhythmMetric = newValue }
    }
    var rhythmAverage: Bool {
        get { interaction.rhythmAverage }
        set { interaction.rhythmAverage = newValue }
    }
    var rhythmFilter: RhythmFilter {
        get { reports.rhythmFilter }
        set { reports.rhythmFilter = newValue }
    }
    var filteredHours: [ActivityHour]? {
        get { reports.filteredHours }
        set { reports.filteredHours = newValue }
    }
    var rhythmFailed: Bool {
        get { reports.rhythmFailed }
        set { reports.rhythmFailed = newValue }
    }
    var rhythmTask: Task<Void, Never>? {
        get { reports.rhythmTask }
        set { reports.rhythmTask = newValue }
    }
    var modelMetric: ModelMetric {
        get { interaction.modelMetric }
        set { interaction.modelMetric = newValue }
    }
    var agentMetric: AgentMetric? {
        get { interaction.agentMetric }
        set { interaction.agentMetric = newValue }
    }
    var skillMetric: SkillMetric? {
        get { interaction.skillMetric }
        set { interaction.skillMetric = newValue }
    }

    var activityRange: Int {
        get {
            guard let span = settings.activitySpan,
                [30, 90, 180, 365].contains(span) || (1970...3000).contains(span)
            else { return 180 }
            return span
        }
        set {
            selectedDay = nil
            change { $0.activitySpan = newValue }
        }
    }

    func selectRange(_ value: UsageRange) {
        activityNavigation.previous = nil
        selectedDay = nil
        range = value
    }

    func setPinned(_ enabled: Bool) {
        change { $0.surfaceMode = enabled ? "desktop_floating" : "popover" }
    }

    func setPanelVisible(_ visible: Bool) {
        guard isPanelVisible != visible else { return }
        isPanelVisible = visible
    }

    func inspect(_ day: LocalDay) {
        activityNavigation.startAtTop(.insights)
        activityNavigation.previous = range
        navigate(.insights)
        range = .custom(day, day)
    }

    @Published private(set) var isPanelVisible = false
    @Published private(set) var proxyStatus: NativeProxy.Status = .off
    @Published var settingsError: String?
    var onUpdate: (() -> Void)?
    var registerShortcut: ((String?) -> Bool)?
    let proxy = NativeProxy()
    let charts = ChartCache()
    private let source: any DashboardSource
    private let defaults: UserDefaults
    private let storageKey = NativePreferences.key
    @Published private(set) var collection: CollectionResult?
    @Published private(set) var loginStatus = SMAppService.mainApp.status
    private let coordinator = RefreshCoordinator(collector: .bundled)
    private var shuttingDown = false
    private var started = false
    static let name = Bundle.main.object(forInfoDictionaryKey: "CFBundleName") as? String ?? "Toki"
    static let version = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
    static let production = Bundle.main.bundleIdentifier == "io.github.decade-app.decade"
    let readOnly = CommandLine.arguments.contains("--smoke") || !AppModel.production || ProcessInfo.processInfo.environment["TOKI_READ_ONLY"] == "1"
    var live: Bool { !sample && !readOnly }
    var refreshLabel: String { readOnly ? t("Reload snapshot", "重新读取快照") : t("Refresh now", "立即刷新") }
    private var local: Preferences
    private var demo = Preferences()
    private var original = Preferences()
    private var history: [Page] = []
    private var task: Task<Void, Never>?
    private var clock: Task<Void, Never>?
    private var scheduled: Int?
    private let testing = CommandLine.arguments.contains("--smoke")
    private let persist: Bool

    init(
        source: any DashboardSource = SnapshotFileSource.local,
        defaults: UserDefaults = .standard,
        persist: Bool = !CommandLine.arguments.contains("--smoke"),
        sample: Bool = ProcessInfo.processInfo.environment["TOKI_SAMPLE"] == "1"
    ) {
        self.source = source
        self.defaults = defaults
        self.persist = persist
        self.sample = sample
        local =
            persist
            ? (defaults.data(forKey: storageKey)
                .flatMap { try? JSONDecoder().decode(Preferences.self, from: $0) } ?? Preferences()) : Preferences()
        settings = original.applying(sample ? demo : local, inheritWindow: live)
        refreshCalendar()
        proxy.onChange = { [weak self] in self?.proxyStatus = $0 }
        reports.onRangeChange = { [weak self] in self?.loadReport() }
        reports.onRhythmFilterChange = { [weak self] in self?.loadRhythm() }
    }

    static func makeCalendar(firstWeekday: Int?) -> Calendar {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = .current
        let first = firstWeekday ?? 0
        cal.firstWeekday = (1...7).contains(first) ? first : Calendar.current.firstWeekday
        return cal
    }

    func refreshCalendar() {
        calendar = Self.makeCalendar(firstWeekday: settings.firstWeekday)
    }

    func navigate(_ next: Page, tab: ProxyTab = .apps) {
        if next != page { activityNavigation.save(page) }
        if next != .settings && next != .insights, let previous = activityNavigation.previous {
            activityNavigation.previous = nil
            range = previous
        }
        if next != page { settingsSection = nil }
        if next == .settings || next == .proxy {
            if history.last == next { history.removeLast() } else if page != next { history.append(page) }
        } else {
            history.removeAll()
        }
        if page == .proxy { proxy.hide() }
        page = next
        if next == .proxy { proxy.show(tab, sample: !live) }
    }

    func back() {
        if page == .settings && settingsSection != nil {
            settingsSection = nil
            return
        }
        if page == .proxy { proxy.hide() }
        page = history.popLast() ?? .overview
        if page == .proxy && live { proxy.resume() }
    }

    func change(_ edit: (inout Preferences) -> Void) {
        var update = sample ? demo : local
        edit(&update)
        let next = original.applying(update, inheritWindow: live)
        settingsError = nil
        if next.popoverHotkeyEnabled != settings.popoverHotkeyEnabled || next.popoverHotkey != settings.popoverHotkey {
            let key = next.popoverHotkeyEnabled == true ? next.popoverHotkey : nil
            guard registerShortcut?(key) != false else {
                settingsError = t("Shortcut unavailable. Choose another combination.", "快捷键不可用，请更换组合。")
                return
            }
        }
        if sample {
            demo = update
        } else {
            local = update
            if persist, let encoded = try? JSONEncoder().encode(local) { defaults.set(encoded, forKey: storageKey) }
        }
        apply(next)
    }

    private func apply(_ preferences: Preferences) {
        let changedWeek = settings.firstWeekday != preferences.firstWeekday
        settings = preferences
        if changedWeek { refreshCalendar() }
        if let dashboard { self.dashboard = Dashboard(snapshot: dashboard.snapshot, settings: settings) }
        if changedWeek { loadReport() }
        proxy.configure(theme: theme.rawValue, language: language, sample: !live, gray: isGray, glass: glassBackground)
        let seconds = sample || testing ? 0 : settings.refreshSeconds ?? 300
        if scheduled != seconds {
            scheduled = seconds
            clock?.cancel()
            if seconds > 0 {
                clock = Task { [weak self] in
                    while !Task.isCancelled {
                        do { try await Task.sleep(for: .seconds(seconds), tolerance: .seconds(2)) } catch { return }
                        guard let self else { return }
                        if !loading { refresh() }
                    }
                }
            }
        }
        onUpdate?()
    }

    func reload(useSample: Bool? = nil) {
        guard !shuttingDown else { return }
        if let useSample, useSample != sample {
            if page == .proxy || history.contains(.proxy) { navigate(.overview) }
            charts.clear()
            dashboard = nil
            reports.reset()
            original = Preferences()
            activityNavigation.reset()
            interaction.reset()
            sample = useSample
            started = false
            collection = nil
            clock?.cancel()
            scheduled = nil
        }
        task?.cancel()
        loading = dashboard == nil || (live && coordinator.running)
        task = Task {
            await readSnapshot()
            guard !Task.isCancelled, !started else { return }
            started = true
            if live {
                proxy.bootIfNeeded()
                if CommandLine.arguments.contains("--refresh") { refresh() } else { refreshIfStale() }
            }
        }
    }

    private func readSnapshot() async {
        do {
            let result = sample ? Dashboard.sample() : try await source.load()
            guard !Task.isCancelled else { return }
            failure = nil
            original = result.settings
            dashboard = result
            reportCache.removeAll()
            loadReport()
        } catch {
            guard !Task.isCancelled else { return }
            failure = error as? SourceError ?? .invalid
            if dashboard == nil, let file = source as? SnapshotFileSource {
                let base = await file.preferences()
                guard !Task.isCancelled else { return }
                original = base
            }
        }
        loading = live && coordinator.running
        var effective = original.applying(sample ? demo : local, inheritWindow: live)
        let key = effective.popoverHotkeyEnabled == true ? effective.popoverHotkey : nil
        if registerShortcut?(key) == false {
            effective.popoverHotkeyEnabled = false
            settingsError = t("Shortcut unavailable", "快捷键不可用")
        }
        apply(effective)
    }

    func refreshIfStale() {
        guard live else { return }
        guard started else { return }
        if let date = dashboard?.snapshot.generatedAt, Calendar.current.isDateInToday(date),
            (0..<Double(settings.refreshSeconds ?? 300)).contains(-date.timeIntervalSinceNow)
        {
            return
        }
        refresh()
    }

    // All triggers enter on MainActor. A running job satisfies repeated requests.
    func refresh() {
        guard !shuttingDown else { return }
        guard live else {
            reload()
            return
        }
        guard !coordinator.running else { return }
        loading = true
        collection = nil
        coordinator.start { [weak self] result in
            guard let self, live else { return }
            collection = result
            loading = false
            if result == .success || result == .partial { reload() } else { onUpdate?() }
        }
    }

    func stop() {
        shuttingDown = true
        clock?.cancel()
        task?.cancel()
        reports.cancelTasks()
        coordinator.stop()
    }

    func setLogin(_ enabled: Bool) {
        guard live else { return }
        settingsError = nil
        do {
            if enabled { try SMAppService.mainApp.register() } else { try SMAppService.mainApp.unregister() }
        } catch {
            settingsError = t("Could not update login item", "无法修改登录项")
        }
        updateLoginStatus()
        if loginStatus == .requiresApproval { SMAppService.openSystemSettingsLoginItems() }
    }

    func updateLoginStatus() {
        let next = SMAppService.mainApp.status
        if loginStatus != next { loginStatus = next }
    }

    func step(by amount: Int) {
        guard page.showsUsage else { return }
        let items = UsageRange.shortcuts
        let index = items.firstIndex(of: range) ?? (amount > 0 ? -1 : 0)
        selectRange(items[(index + amount + items.count) % items.count])
    }
}
