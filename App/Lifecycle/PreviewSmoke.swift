#if DEBUG
import AppKit
import TokiCore
import TokiData

/// Exercises the actual status item and window without screen recording or accessibility access.
/// Only export views populated by the built-in synthetic fixture.
@MainActor
func runPreviewSmoke(model: AppModel, status: StatusItemController) async throws {
    enum Failure: Error {
        case focus, earlyShow, lingeringKey
        case shortcut(line: Int)
        case eviction, statusItem, missingWindow, layout, image, dismissal, hiddenIconDismissal, hiddenIconToggle, snapshot, periodPicker, navigation, settings,
            backgroundDayChange
    }
    func picker(in view: NSView) -> NSPopUpButton? {
        if let selector = view as? NSPopUpButton, selector.identifier?.rawValue == "usage-range" { return selector }
        for child in view.subviews {
            if let match = picker(in: child) { return match }
        }
        return nil
    }
    guard let button = status.item.button, button.image != nil, status.makeMenu().items.count >= 5
    else { throw Failure.statusItem }

    try await Task.sleep(for: .milliseconds(650))
    guard status.panel?.isVisible == false else { throw Failure.earlyShow }
    button.performClick(nil)
    try await Task.sleep(for: .milliseconds(400))
    guard status.panel?.isVisible == true, let window = NSApp.windows.first(where: { $0 is NSPanel && $0.title == AppModel.name }),
        let view = window.contentView
    else { throw Failure.missingWindow }
    for _ in 0..<20 where !window.isKeyWindow {
        try await Task.sleep(for: .milliseconds(50))
    }
    guard window.isKeyWindow else {
        print(
            "Focus check", type(of: window), "active", NSApp.isActive, "visible", window.isVisible, "key eligible", window.canBecomeKey, "key",
            NSApp.keyWindow != nil, "size", window.frame.size)
        throw Failure.focus
    }
    guard view.bounds.size == PanelController.size else { throw Failure.layout }
    guard model.dashboard != nil else { throw Failure.snapshot }
    if ProcessInfo.processInfo.environment["TOKI_OFFLINE_FIXTURE"] == "1" {
        guard model.dashboard?.snapshot.periods["all"]?.totals.total == 168,
            model.settings.refreshSeconds == 600
        else { throw Failure.snapshot }
        let day = LocalDay(try Date("2026-05-12T12:00:00Z", strategy: .iso8601), calendar: model.calendar)
        model.navigate(.activity)
        model.selectRange(.custom(day, day))
        for _ in 0..<100 where model.report == nil && !model.reportFailed {
            try await Task.sleep(for: .milliseconds(40))
        }
        guard model.report?.activityHours?.count == 168,
            model.report?.activityHours?.reduce(0, { $0 + $1.tokens }) == 168,
            model.report?.totals.total == 168, model.bars.reduce(0, { $0 + $1.tokens }) == 168
        else {
            throw Failure.snapshot
        }
        model.rhythmFilter.source = "codex"
        for _ in 0..<100 where model.filteredHours == nil && !model.rhythmFailed {
            try await Task.sleep(for: .milliseconds(40))
        }
        guard model.filteredHours?.reduce(0, { $0 + $1.tokens }) == 168 else { throw Failure.snapshot }
        model.rhythmMetric = .cost
        guard model.filteredHours?.count == 168 else { throw Failure.snapshot }
        model.rhythmFilter = RhythmFilter()
        model.rhythmMetric = .tokens
        model.navigate(.overview)
    }

    if model.sample, let path = ProcessInfo.processInfo.environment["TOKI_RENDER_DIR"] {
        func command(_ digit: String, key: UInt16) throws {
            guard
                let event = NSEvent.keyEvent(
                    with: .keyDown, location: .zero,
                    modifierFlags: [.command], timestamp: ProcessInfo.processInfo.systemUptime,
                    windowNumber: window.windowNumber, context: nil, characters: digit,
                    charactersIgnoringModifiers: digit, isARepeat: false, keyCode: key),
                window.performKeyEquivalent(with: event)
            else { throw Failure.shortcut(line: #line) }
        }
        try command("2", key: 19)
        try await Task.sleep(for: .milliseconds(200))
        view.layoutSubtreeIfNeeded()
        guard model.page == .activity, model.activityRange == 180 else { throw Failure.shortcut(line: #line) }
        // Full Keyboard Access adds other buttons to the tab order, and macOS 15 SwiftUI
        // keeps selectNextKeyView focus on SwiftUI.KeyViewProxy instead of GridInput.Input.
        if #available(macOS 26, *), !NSApp.isFullKeyboardAccessEnabled {
            let period = model.range
            var movedInRhythm = false
            func advanceFocus() async throws -> Bool {
                window.selectNextKeyView(nil)
                try await Task.sleep(for: .milliseconds(80))
                let right = "\u{F703}"
                guard
                    let event = NSEvent.keyEvent(
                        with: .keyDown, location: .zero,
                        modifierFlags: [.function, .numericPad], timestamp: ProcessInfo.processInfo.systemUptime,
                        windowNumber: window.windowNumber, context: nil, characters: right,
                        charactersIgnoringModifiers: right, isARepeat: false, keyCode: 124)
                else { throw Failure.shortcut(line: #line) }
                let input = window.firstResponder as? GridInput.Input
                let before = input?.grid?.current
                window.sendEvent(event)
                try await Task.sleep(for: .milliseconds(180))
                if let input, case .rhythm = input.grid?.layout, let before {
                    guard input.grid?.current == (before % 24 == 23 ? before : before + 1) else { throw Failure.shortcut(line: #line) }
                    return true
                }
                return false
            }
            for _ in 0..<16 where !(movedInRhythm && model.rhythmMetric == .cost) {
                if try await advanceFocus() { movedInRhythm = true }
            }
            guard movedInRhythm, model.range == period, model.rhythmMetric == .cost else {
                print(
                    "Activity shortcut check failed", "movedInRhythm:", movedInRhythm, "range:", model.range, "rhythmMetric:", model.rhythmMetric,
                    "firstResponder:", String(describing: window.firstResponder))
                throw Failure.shortcut(line: #line)
            }
            try command("3", key: 20)
            guard model.page == .insights else { throw Failure.navigation }
            try await Task.sleep(for: .milliseconds(200))
            view.layoutSubtreeIfNeeded()
            for _ in 0..<12 where !(model.modelMetric == .cost && model.agentMetric == .prompts && model.skillMetric == .calls) {
                _ = try await advanceFocus()
            }
            guard model.modelMetric == .cost, model.agentMetric == .prompts, model.skillMetric == .calls
            else {
                print(
                    "Insights shortcut check failed", "modelMetric:", model.modelMetric, "agentMetric:", String(describing: model.agentMetric), "skillMetric:",
                    String(describing: model.skillMetric))
                throw Failure.shortcut(line: #line)
            }
            model.rhythmMetric = .tokens
            model.modelMetric = .tokens
            model.agentMetric = nil
            model.skillMetric = nil
        }
        try command("4", key: 21)
        try await Task.sleep(for: .milliseconds(150))
        guard model.page == .proxy else { throw Failure.shortcut(line: #line) }
        try command("1", key: 18)
        try await Task.sleep(for: .milliseconds(100))
        guard model.page == .overview else { throw Failure.shortcut(line: #line) }
        let root = URL(fileURLWithPath: path)
        for (name, period) in [("overview", Period.month), ("week", .week), ("day", .day), ("all", .all)] {
            guard let control = picker(in: view), let index = Period.allCases.firstIndex(of: period),
                control.itemTitles == UsageRange.shortcuts.map(model.name) + [model.t("Custom", "自定义")]
            else { throw Failure.periodPicker }
            control.selectItem(at: index)
            guard control.sendAction(control.action, to: control.target), model.range == .preset(period)
            else { throw Failure.periodPicker }
            if period == .week {
                model.expanded.insert("antigravity")
                model.change {
                    $0.theme = "light"
                    $0.language = "zh"
                }
            }
            try await capture(name)
        }
        model.navigate(.overview)
        for metric in [AgentMetric.messages, .prompts, .sessions, .cost] {
            model.trendMetric = metric
            try await capture("trend-" + metric.rawValue)
        }
        model.trendMetric = .tokens
        guard let custom = picker(in: view) else { throw Failure.periodPicker }
        custom.selectItem(at: 4)
        guard custom.sendAction(custom.action, to: custom.target), model.editingDates,
            model.range == .preset(.all)
        else { throw Failure.periodPicker }
        try await Task.sleep(for: .milliseconds(200))
        model.editingDates = false
        model.range = .preset(.month)
        for dark in [true, false] {
            let suffix = dark ? "" : "-light"
            model.change {
                $0.theme = dark ? "dark" : "light"
                $0.language = dark ? "en" : "zh"
                $0.visualTheme = dark ? "default" : "cobalt"
                $0.titleMode = "plan"
            }
            model.navigate(.overview)
            try await Task.sleep(for: .milliseconds(300))
            model.expanded.removeAll()
            try await capture("home" + suffix)
            try await captureScroll("home-bottom" + suffix)
            try export("overview-full" + suffix)
            model.trendMetric = .prompts
            try export("overview-prompts" + suffix)
            model.trendMetric = .tokens
            model.navigate(.activity)
            model.activityRange = 180
            try await Task.sleep(for: .milliseconds(180))
            try await captureScroll("activity-default" + suffix, y: 0)
            model.activityRange = 365
            try await captureScroll("activity" + suffix)
            if dark {
                func horizontal(in parent: NSView) -> NSScrollView? {
                    if let scroll = parent as? NSScrollView,
                        (scroll.documentView?.bounds.width ?? 0) > scroll.contentSize.width + 200
                    {
                        return scroll
                    }
                    for child in parent.subviews {
                        if let match = horizontal(in: child) { return match }
                    }
                    return nil
                }
                guard let scroll = horizontal(in: view), let document = scroll.documentView else { throw Failure.layout }
                let recent = scroll.contentView.bounds.origin
                guard recent.x > 300, abs(document.bounds.width - scroll.contentSize.width - recent.x) < 2
                else { throw Failure.layout }
                scroll.contentView.scroll(to: .zero)
                scroll.reflectScrolledClipView(scroll.contentView)
                try await captureScroll("activity-start")
                guard scroll.contentView.bounds.origin.x < 1 else { throw Failure.layout }
                scroll.contentView.scroll(to: recent)
                scroll.reflectScrolledClipView(scroll.contentView)
                model.activityRange = 90
                try await Task.sleep(for: .milliseconds(200))
                try await captureScroll("activity-quarter")
                model.activityRange = 365
                try await Task.sleep(for: .milliseconds(200))
                try export("activity-full")
                guard let snapshot = model.dashboard?.snapshot else { throw Failure.snapshot }
                let days = snapshot.activity(days: 365, calendar: model.calendar)
                let original = UsageRange.custom(
                    LocalDay(days[330].date, calendar: model.calendar),
                    LocalDay(days[343].date, calendar: model.calendar))
                model.range = original
                try await Task.sleep(for: .milliseconds(180))
                guard let input = model.activityNavigation.input as? GridInput.Input, let grid = input.grid,
                    let h = horizontal(in: view), let v = model.activityNavigation.activity,
                    let document = v.documentView
                else { throw Failure.navigation }
                h.contentView.scroll(to: NSPoint(x: 175, y: 0))
                v.contentView.scroll(to: NSPoint(x: 0, y: max(0, document.bounds.height - v.contentSize.height)))
                let x = h.contentView.bounds.minX
                let y = v.contentView.bounds.minY
                let height = document.bounds.height
                let i = 182
                let day = LocalDay(days[i].date, calendar: model.calendar)
                func mouse(_ type: NSEvent.EventType, index: Int) throws -> NSEvent {
                    let rect = ActivityGrid.cell(slot: index + grid.offset)
                    let point = input.convert(NSPoint(x: rect.midX, y: rect.midY), to: nil)
                    guard
                        let event = NSEvent.mouseEvent(
                            with: type, location: point, modifierFlags: [],
                            timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber,
                            context: nil, eventNumber: 1, clickCount: 1, pressure: 1)
                    else { throw Failure.navigation }
                    return event
                }
                for (edge, column) in [("left", 14), ("right", 38)] {
                    input.mouseMoved(with: try mouse(.mouseMoved, index: column * 7 + 5 - grid.offset))
                    try await capture("activity-hover-" + edge)
                }
                input.mouseMoved(with: try mouse(.mouseMoved, index: i))
                try await capture("activity-hover")
                guard document.bounds.height == height, model.page == .activity,
                    model.range == original
                else { throw Failure.layout }
                try export("activity-static")
                window.sendEvent(try mouse(.leftMouseDown, index: i))
                window.sendEvent(try mouse(.leftMouseUp, index: i))
                try await Task.sleep(for: .milliseconds(180))
                guard model.page == .activity, model.selectedDay == day, model.range == original else { throw Failure.navigation }
                try await capture("activity-selection")
                model.inspect(day)
                try await Task.sleep(for: .milliseconds(200))
                guard model.range == .custom(day, day), model.page == .insights,
                    model.report?.totals.total == days[i].tokens
                else { throw Failure.navigation }
                try await capture("day-insights-panel")
                try export("day-insights")
                guard let insights = model.activityNavigation.insights,
                    abs(insights.contentView.bounds.minY) < 2, let details = insights.documentView
                else {
                    print("Missing Insights scroll view after day selection")
                    throw Failure.navigation
                }
                let detailY = min(95, details.bounds.height - insights.contentSize.height)
                guard detailY > 0 else { throw Failure.layout }
                insights.contentView.scroll(to: NSPoint(x: 0, y: detailY))
                insights.reflectScrolledClipView(insights.contentView)
                model.navigate(.activity)
                try await Task.sleep(for: .milliseconds(250))
                guard model.range == original, model.activityRange == 365,
                    let restoredH = horizontal(in: view), let restoredV = model.activityNavigation.activity,
                    abs(restoredH.contentView.bounds.minX - x) < 2,
                    abs(restoredV.contentView.bounds.minY - y) < 2
                else {
                    print(
                        "Activity scroll mismatch", x, y, horizontal(in: view)?.contentView.bounds.minX ?? -1,
                        model.activityNavigation.activity?.contentView.bounds.minY ?? -1)
                    throw Failure.navigation
                }
                // Plain tab changes also restore both documents, including the grid's horizontal offset.
                try command("3", key: 20)
                try await Task.sleep(for: .milliseconds(200))
                guard let restoredInsights = model.activityNavigation.insights,
                    abs(restoredInsights.contentView.bounds.minY - detailY) < 2
                else {
                    print("Insights scroll mismatch", detailY, model.activityNavigation.insights?.contentView.bounds.minY ?? -1)
                    throw Failure.navigation
                }
                try command("2", key: 19)
                try await Task.sleep(for: .milliseconds(200))
                guard let overview = model.activityNavigation.activity, let weeks = horizontal(in: view),
                    abs(overview.contentView.bounds.minY - y) < 2,
                    abs(weeks.contentView.bounds.minX - x) < 2
                else {
                    print(
                        "Overview tab scroll mismatch", x, y, horizontal(in: view)?.contentView.bounds.minX ?? -1,
                        model.activityNavigation.activity?.contentView.bounds.minY ?? -1)
                    throw Failure.navigation
                }
                guard let restoredInput = model.activityNavigation.input,
                    window.makeFirstResponder(restoredInput)
                else { throw Failure.shortcut(line: #line) }
                for code: UInt16 in [126, 126, 36] {
                    try await Task.sleep(for: .milliseconds(80))
                    guard
                        let event = NSEvent.keyEvent(
                            with: .keyDown, location: .zero, modifierFlags: [],
                            timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber,
                            context: nil, characters: "", charactersIgnoringModifiers: "", isARepeat: false,
                            keyCode: code)
                    else { throw Failure.shortcut(line: #line) }
                    window.sendEvent(event)
                }
                let keyDay = LocalDay(days[days.count - 3].date, calendar: model.calendar)
                guard model.page == .activity, model.selectedDay == keyDay, model.range == original else { throw Failure.shortcut(line: #line) }
                window.cancelOperation(nil)
                guard model.selectedDay == nil, model.page == .activity else { throw Failure.shortcut(line: #line) }
                model.navigate(.overview)
                model.range = .preset(.month)
                model.change { $0.visualDesign = "legacy" }
                try await capture("classic")
                try export("classic-full")
                model.change { $0.visualDesign = "default" }
            }
            model.navigate(.activity)
            try await capture("activity-page" + suffix)
            try await captureScroll("rhythm" + suffix)
            if dark {
                func rhythmInput(_ parent: NSView) -> GridInput.Input? {
                    if let input = parent as? GridInput.Input, case .rhythm = input.grid?.layout { return input }
                    for view in parent.subviews {
                        if let found = rhythmInput(view) { return found }
                    }
                    return nil
                }
                guard let input = rhythmInput(view), let scroll = input.enclosingScrollView else { throw Failure.navigation }
                let origin = scroll.contentView.bounds.origin
                input.scrollToVisible(input.bounds)
                let point = input.convert(NSPoint(x: input.bounds.width * 11.5 / 24, y: input.bounds.height / 2), to: nil)
                func pointer(_ type: NSEvent.EventType) throws -> NSEvent {
                    guard
                        let event = NSEvent.mouseEvent(
                            with: type, location: point, modifierFlags: [],
                            timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber,
                            context: nil, eventNumber: 1, clickCount: 1, pressure: 1)
                    else { throw Failure.navigation }
                    return event
                }
                input.mouseMoved(with: try pointer(.mouseMoved))
                input.mouseDown(with: try pointer(.leftMouseDown))
                try await capture("rhythm-hover")
                input.mouseExited(with: try pointer(.mouseMoved))
                try await capture("rhythm-exit")
                guard input.grid?.current == nil else { throw Failure.focus }
                scroll.contentView.scroll(to: origin)
                scroll.reflectScrolledClipView(scroll.contentView)
            }
            model.rhythmMetric = .cost
            try await captureScroll("rhythm-cost" + suffix)
            model.rhythmAverage = true
            model.rhythmFilter.source = "Codex"
            model.rhythmFilter.model = "GPT-5.3 Codex"
            guard model.filteredHours?.contains(where: { $0.costCents > 0 }) == true else { throw Failure.snapshot }
            try await captureScroll("rhythm-patterns" + suffix)
            try export("rhythm-patterns-export" + suffix)
            model.rhythmFilter = RhythmFilter()
            model.rhythmAverage = false
            model.rhythmMetric = .tokens
            model.navigate(.insights)
            try await Task.sleep(for: .milliseconds(180))
            try await captureScroll("insights" + suffix, y: 0)
            try export("insights-default" + suffix)
            model.agentMetric = .prompts
            try export("insights-prompts" + suffix)
            model.agentMetric = nil
            model.breakdowns = [.models, .cache]
            model.drilldowns = ["skill:Review", "mcp:Xcode"]
            try await capture("expanded" + suffix)
            try export("insights-full" + suffix)
            model.rhythmMetric = .cost
            model.modelMetric = .cost
            try export("insights-cost-expanded" + suffix)
            model.rhythmMetric = .tokens
            model.modelMetric = .tokens
            model.breakdowns = []
            if dark {
                model.change { preferences in
                    for section in InsightSection.allCases {
                        preferences[styleFor: section] = section == .agents ? .list : .pie
                    }
                }
                try export("insights-custom")
                model.change { $0.insightStyles = nil }
            }
            try await captureScroll("insights-detail" + suffix)
            model.drilldowns = []
            model.navigate(.settings)
            try await capture("settings" + suffix)
            model.settingsSection = .charts
            try await capture("settings-insights" + suffix)
            model.settingsSection = .providers
            try await capture("settings-quotas" + suffix)
            model.settingsSection = .window
            try await capture("settings-detail" + suffix)
            model.settingsSection = .statusBar
            try await capture("settings-menu" + suffix)
            if !dark {
                model.change { $0.statusBarShowIcon = false }
                try await capture("settings-no-icon")
                model.change { $0.titleMode = "icon_only" }
                try await capture("settings-icon-only-hidden")
                model.change {
                    $0.statusBarShowIcon = true
                    $0.titleMode = "plan"
                }
            }
            model.back()
            guard model.settingsSection == nil, model.page == .settings else { throw Failure.settings }
            model.change {
                $0.providerOrder = ["codex", "antigravity"]
                $0.warningPercent = 60
                $0.planValueSemantics = "used"
            }
            guard model.dashboard?.providers.first?.id == "codex", model.settings.warningPercent == 60,
                model.settings.used
            else { throw Failure.settings }
            model.change { $0.warningPercent = nil }
            model.navigate(.proxy)
            try await capture("proxy" + suffix)
            model.navigate(.proxy, tab: .endpoints)
            try await capture("proxy-endpoints" + suffix)
            model.navigate(.proxy, tab: .settings)
            try await capture("proxy-config" + suffix)
            model.navigate(.proxy, tab: .activity)
            try await capture("proxy-logs" + suffix)
            if !dark {
                let themes = ["default", "cobalt", "amber", "iris", "rose", "forest", "nord", "graphite"]
                for mode in ["dark", "light"] {
                    for theme in themes {
                        model.change {
                            $0.visualTheme = theme
                            $0.theme = mode
                        }
                        model.navigate(.proxy, tab: .apps)
                        try await capture("proxy-\(theme)-\(mode)")
                    }
                }
                let languages = ["ja", "ko", "es", "fr", "de", "pt", "ru", "it", "zh-hant"]
                for (i, language) in languages.enumerated() {
                    model.change {
                        $0.language = language
                        $0.visualTheme = themes[i % themes.count]
                        $0.theme = i.isMultiple(of: 2) ? "dark" : "light"
                    }
                    model.navigate(.proxy, tab: [.apps, .endpoints, .settings, .activity][i % 4])
                    try await capture("proxy-" + language)
                }
                model.change {
                    $0.language = "zh"
                    $0.theme = "light"
                    $0.visualTheme = "cobalt"
                }
            }
            window.cancelOperation(nil)
            guard model.page == .settings else { throw Failure.navigation }
            model.back()
            guard model.page == .insights else { throw Failure.navigation }
        }
        model.navigate(.activity)
        model.activityRange = 180
        guard let asOf = model.dashboard?.snapshot.generatedAt else { throw Failure.snapshot }
        model.selectedDay = LocalDay(asOf, calendar: model.calendar)
        let previous = model.range
        if let selected = model.selectedDay {
            model.inspect(selected)
            model.navigate(.settings)
            model.back()
            guard model.page == .insights, model.range == .custom(selected, selected),
                model.activityNavigation.previous == previous
            else { throw Failure.navigation }
            model.selectRange(.preset(.week))
            model.navigate(.overview)
            guard model.range == .preset(.week), model.activityNavigation.previous == nil,
                model.selectedDay == nil
            else { throw Failure.navigation }
        }
        model.selectRange(previous)
        model.change {
            $0.theme = "gray"
            $0.visualTheme = "default"
            $0.language = "zh"
        }
        guard model.isGray, model.colorScheme == .dark else { throw Failure.settings }
        model.navigate(.overview)
        try await capture("overview-gray")
        model.navigate(.settings)
        try await capture("settings-gray")
        model.change { $0.language = "en" }
        try await capture("settings-gray-en")
        model.navigate(.insights)
        for metric in [AgentMetric.tokens, .cost, .sessions, .prompts] {
            model.agentMetric = metric
            model.rhythmMetric = metric == .cost ? .cost : .tokens
            model.modelMetric = metric == .cost ? .cost : .tokens
            try export("insights-gray-" + metric.rawValue)
        }
        model.agentMetric = nil
        model.modelMetric = .tokens
        model.navigate(.proxy, tab: .apps)
        try await capture("proxy-gray")
        model.change {
            $0.theme = "dark"
            $0.glassBackgroundEnabled = true
            $0.glassTransparencyPercent = 55
            $0.language = "zh"
        }
        guard model.glassBackground, model.glassTransparencyPercent == 55 else { throw Failure.settings }
        model.navigate(.overview)
        try await capture("overview-glass")
        try export("overview-glass-export")
        model.navigate(.settings)
        try await capture("settings-glass")
        model.change {
            $0.theme = "light"
            $0.glassTransparencyPercent = 85
            $0.language = "en"
        }
        guard model.glassTransparencyPercent == 85 else { throw Failure.settings }
        try await capture("settings-glass-light-en")
        model.navigate(.proxy, tab: .apps)
        try await capture("proxy-glass-light")
        model.change {
            $0.theme = "dark"
            $0.glassBackgroundEnabled = false
            $0.glassTransparencyPercent = Preferences.defaultGlassTransparencyPercent
        }
        guard !model.isGray, !model.glassBackground, model.colorScheme == .dark else { throw Failure.settings }
        model.navigate(.overview)
        model.change { $0.language = "ja" }
        guard model.counted("Active days", 9, "{count} active days", "{count} 个活跃日").contains("9") else { throw Failure.settings }
        guard model.t("Overview", "总览") == "概要", model.t("Insights", "分析") == "分析"
        else { throw Failure.settings }
        // Exercise the actual toolbar button, not just the saved preference.
        func clickPin() async throws {
            view.layoutSubtreeIfNeeded()
            let location = NSPoint(x: view.bounds.width - 55, y: view.bounds.height - 23)
            for type in [NSEvent.EventType.leftMouseDown, .leftMouseUp] {
                guard
                    let event = NSEvent.mouseEvent(
                        with: type, location: location, modifierFlags: [],
                        timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber,
                        context: nil, eventNumber: 1, clickCount: 1, pressure: 1)
                else { throw Failure.settings }
                window.sendEvent(event)
            }
            try await Task.sleep(for: .milliseconds(160))
        }
        try await Task.sleep(for: .milliseconds(200))
        try await clickPin()
        guard model.pinned, window.isMovableByWindowBackground, window.level == .floating,
            window.collectionBehavior.contains(.canJoinAllSpaces), !window.hidesOnDeactivate
        else {
            print("Pin did not enable floating mode", model.pinned, window.level.rawValue)
            throw Failure.settings
        }
        status.panel?.globalMouseDown(at: NSPoint(x: window.frame.minX - 20, y: window.frame.midY))
        guard window.isVisible else { throw Failure.dismissal }
        try await capture("pinned")
        try await clickPin()
        guard !model.pinned, !window.isMovableByWindowBackground, window.level == .statusBar,
            !window.collectionBehavior.contains(.canJoinAllSpaces)
        else { throw Failure.settings }
        model.change {
            $0.popoverHotkey = "invalid"
            $0.popoverHotkeyEnabled = true
        }
        guard model.settingsError != nil, model.settings.popoverHotkeyEnabled == false else { throw Failure.settings }

        func export(_ name: String) throws {
            let minHeight = model.page == .insights ? 1100 : 500
            guard let png = PageExport.png(model: model, scheme: .dark),
                let image = NSBitmapImageRep(data: png), image.pixelsHigh > minHeight,
                image.pixelsWide == Int(PanelController.size.width * 2)
            else { throw Failure.image }
            try png.write(to: root.appending(path: "\(name).png"), options: .atomic)
        }

        func captureScroll(_ name: String, y: CGFloat? = nil) async throws {
            func findScrollView(_ parent: NSView) -> NSScrollView? {
                if let scroll = parent as? NSScrollView, scroll.bounds.height > 200 { return scroll }
                for child in parent.subviews {
                    if let result = findScrollView(child) { return result }
                }
                return nil
            }
            guard let scroll = findScrollView(view), let doc = scroll.documentView else { throw Failure.layout }
            let origin = scroll.contentView.bounds.origin
            let maxY = max(0, doc.bounds.height - scroll.contentSize.height)
            scroll.contentView.scroll(to: NSPoint(x: 0, y: min(maxY, y ?? maxY)))
            scroll.reflectScrolledClipView(scroll.contentView)
            try await capture(name)
            scroll.contentView.scroll(to: origin)
            scroll.reflectScrolledClipView(scroll.contentView)
        }

        func capture(_ name: String) async throws {
            try await Task.sleep(for: .milliseconds(250))
            view.layoutSubtreeIfNeeded()
            if name.hasPrefix("proxy"), view.bounds.size != PanelController.size {
                throw Failure.layout
            }
            guard let bitmap = view.bitmapImageRepForCachingDisplay(in: view.bounds) else { throw Failure.image }
            view.cacheDisplay(in: view.bounds, to: bitmap)
            guard let png = bitmap.representation(using: .png, properties: [:]) else { throw Failure.image }
            try png.write(to: root.appending(path: "\(name).png"), options: .atomic)
        }
    }

    // Include the global press before the status item's mouse-up, which
    // performClick alone skips. Check that the next click can reopen it.
    guard let anchor = button.window?.frame, let controller = status.panel else { throw Failure.statusItem }
    let center = NSPoint(x: anchor.midX, y: anchor.midY)
    controller.globalMouseDown(at: center)
    guard controller.isVisible else { throw Failure.dismissal }
    button.performClick(nil)
    guard !controller.isVisible else { throw Failure.dismissal }
    button.performClick(nil)
    guard controller.isVisible else { throw Failure.dismissal }
    controller.globalMouseDown(at: NSPoint(x: anchor.minX - 20, y: anchor.midY))
    guard !controller.isVisible else { throw Failure.dismissal }

    // Verify hiding the toucan icon on the live status item preserves click-to-open.
    let previousShowIcon = model.settings.statusBarShowIcon
    model.change { $0.statusBarShowIcon = false }
    guard button.image == nil, button.imagePosition == .noImage,
        !button.title.isEmpty, !button.title.hasPrefix(" ")
    else { throw Failure.statusItem }
    try await Task.sleep(for: .milliseconds(80))
    button.performClick(nil)
    guard controller.isVisible else { throw Failure.hiddenIconToggle }
    // Opening a read-only snapshot can update the title and move the status item.
    // Click the current center after AppKit has re-laid out the menu bar.
    try await Task.sleep(for: .milliseconds(100))
    guard let hiddenAnchor = button.window?.frame, hiddenAnchor.width > 0 else { throw Failure.statusItem }
    controller.globalMouseDown(at: NSPoint(x: hiddenAnchor.midX, y: hiddenAnchor.midY))
    guard controller.isVisible else { throw Failure.hiddenIconDismissal }
    button.performClick(nil)
    guard !controller.isVisible else { throw Failure.hiddenIconToggle }
    model.change { $0.statusBarShowIcon = previousShowIcon ?? true }
    let presentation = StatusBarPresentation.resolve(dashboard: model.dashboard, settings: model.settings)
    guard button.image?.isTemplate == (presentation.iconSeverity == .normal),
        button.imagePosition == .imageLeft
    else { throw Failure.statusItem }

    status.show()
    window.cancelOperation(nil)
    guard status.panel?.isVisible == false else { throw Failure.dismissal }
    // Closing in the same event turn must cancel pending key acquisition.
    try await Task.sleep(for: .milliseconds(80))
    guard !window.isKeyWindow, !window.isVisible else { throw Failure.lingeringKey }
    if model.sample, let controller = status.panel {
        model.navigate(.insights)
        model.range = .preset(.week)
        controller.show()
        try await Task.sleep(for: .milliseconds(150))
        controller.setMemoryPressure(true)
        guard window.isVisible, window.contentView === view else { throw Failure.eviction }
        controller.hide()
        guard window.contentView == nil else { throw Failure.eviction }
        controller.setMemoryPressure(false)
        controller.show()
        try await Task.sleep(for: .milliseconds(200))
        guard let fresh = NSApp.keyWindow, fresh !== window, fresh.isVisible,
            model.page == .insights, model.range == .preset(.week)
        else { throw Failure.eviction }
        controller.hide()
        controller.setMemoryPressure(true)
        guard fresh.contentView == nil else { throw Failure.eviction }
        controller.setMemoryPressure(false)
    }

    // Foundation posts NSCalendarDayChanged / NSSystemTimeZoneDidChange off the main thread.
    // Posting them from a background queue must not trigger Swift 6 MainActor isolation traps.
    if let snapshot = model.dashboard?.snapshot {
        _ = model.charts.trend(for: snapshot, period: .week)
        guard !model.charts.isEmpty else { throw Failure.backgroundDayChange }
        await withCheckedContinuation { continuation in
            DispatchQueue.global(qos: .utility).async {
                NotificationCenter.default.post(name: .NSCalendarDayChanged, object: nil)
                NotificationCenter.default.post(name: .NSSystemTimeZoneDidChange, object: nil)
                continuation.resume()
            }
        }
        for _ in 0..<40 where !model.charts.isEmpty {
            try await Task.sleep(for: .milliseconds(10))
        }
        guard model.charts.isEmpty else { throw Failure.backgroundDayChange }
    }

    try await verifyStatusBarIconPersistenceAndConflict()
}

private struct SmokeStaticSource: DashboardSource {
    let result: Result<Dashboard, SourceError>
    func load() async throws -> Dashboard { try result.get() }
}

@MainActor
private func verifyStatusBarIconPersistenceAndConflict() async throws {
    enum VerificationError: Error {
        case defaultsSuite, defaultState, iconOnlyVisible, conflictQuota, conflictTokens,
            conflictNoData, conflictMissingDashboard, persistence, restoredIconOnly, clickToggle, alertTint
    }

    func makeDashboard(total: Int, includeQuota: Bool) throws -> Dashboard {
        let report = """
            {"totals":{"input":40,"output":30,"cached":100,"cache_creation":15,"total":\(total),
            "reasoning":0,"cost_cents":0},"daily":[{"date":"2026-03-08","tokens":\(total)}]}
            """
        let quotas =
            includeQuota
            ? #"[{"provider":"codex","display_name":"Codex","status":"available","quotas":[{"key":"five_hour","label":"5 hours","remaining_percent":60,"used_percent":40}]}]"#
            : "null"
        let data = Data(
            """
            {"schema_version":2,"generated_at":"2026-03-09T03:00:00Z","heatmap":null,
             "periods":{"day":\(report),"week":\(report),"month":\(report),"all":\(report)},
             "quotas":\(quotas)}
            """.utf8)
        return try SnapshotFileSource.decode(data)
    }

    func waitForLoad(_ model: AppModel) async throws {
        for _ in 0..<40 where model.dashboard == nil && model.failure == nil {
            try await Task.sleep(for: .milliseconds(25))
        }
    }

    func opaquePixel(_ image: NSImage?) throws -> NSColor {
        guard let data = image?.tiffRepresentation, let bitmap = NSBitmapImageRep(data: data) else {
            throw VerificationError.alertTint
        }
        for y in 0..<bitmap.pixelsHigh {
            for x in 0..<bitmap.pixelsWide {
                if let color = bitmap.colorAt(x: x, y: y)?.usingColorSpace(.sRGB), color.alphaComponent > 0.95 {
                    return color
                }
            }
        }
        throw VerificationError.alertTint
    }

    func assertClickToggles(_ status: StatusItemController) throws {
        guard let button = status.item.button, let panel = status.panel else { throw VerificationError.clickToggle }
        guard !panel.isVisible else { throw VerificationError.clickToggle }
        button.performClick(nil)
        guard panel.isVisible else { throw VerificationError.clickToggle }
        button.performClick(nil)
        guard !panel.isVisible else { throw VerificationError.clickToggle }
    }

    let suite = "TokiSmoke.StatusIcon.\(UUID().uuidString)"
    guard let defaults = UserDefaults(suiteName: suite) else { throw VerificationError.defaultsSuite }
    defer { defaults.removePersistentDomain(forName: suite) }

    let quotaDashboard = try makeDashboard(total: 2000, includeQuota: true)
    let tokensOnlyDashboard = try makeDashboard(total: 2000, includeQuota: false)
    let emptyDashboard = try makeDashboard(total: 0, includeQuota: false)

    // 1. Default state -> icon_only -> hide icon (conflict with quota data) -> persisted in UserDefaults.
    do {
        let model = AppModel(
            source: SmokeStaticSource(result: .success(quotaDashboard)),
            defaults: defaults, persist: true, sample: false)
        let status = StatusItemController(model: model)
        defer {
            model.stop()
            status.shutdown()
            NSStatusBar.system.removeStatusItem(status.item)
        }
        model.reload()
        try await waitForLoad(model)
        guard let button = status.item.button else { throw VerificationError.defaultState }
        guard model.settings.showsStatusBarIcon, button.image?.isTemplate == true,
            button.title == " 2.0K", button.imagePosition == .imageLeft
        else {
            throw VerificationError.defaultState
        }

        let originalTint = button.contentTintColor
        model.change { $0.warningPercent = 40 }
        let warning = try opaquePixel(button.image)
        guard button.image?.isTemplate == false, warning.redComponent > warning.greenComponent,
            warning.greenComponent > warning.blueComponent + 0.1,
            button.title == " 2.0K", button.contentTintColor == originalTint
        else { throw VerificationError.alertTint }
        model.change {
            $0.titleMode = "plan"
            $0.warningPercent = 30
            $0.criticalPercent = 40
        }
        let critical = try opaquePixel(button.image)
        guard button.image?.isTemplate == false, critical.redComponent > critical.greenComponent + 0.25,
            critical.greenComponent < warning.greenComponent,
            button.title == " 60%", button.contentTintColor == originalTint
        else { throw VerificationError.alertTint }
        model.change {
            $0.titleMode = "icon_only"
            $0.warningPercent = nil
            $0.criticalPercent = nil
        }
        guard button.image?.isTemplate == true, button.title == "",
            button.imagePosition == .imageOnly
        else {
            throw VerificationError.iconOnlyVisible
        }

        model.change { $0.statusBarShowIcon = false }
        guard button.image == nil, button.imagePosition == .noImage, button.title == "60%",
            model.settings.titleMode == "icon_only", !model.settings.showsStatusBarIcon
        else {
            throw VerificationError.conflictQuota
        }
        try assertClickToggles(status)
    }

    // 2. Cold relaunch with same UserDefaults: placeholder before load, then quota without icon, then restore icon.
    do {
        let model = AppModel(
            source: SmokeStaticSource(result: .success(quotaDashboard)),
            defaults: defaults, persist: true, sample: false)
        let status = StatusItemController(model: model)
        defer {
            model.stop()
            status.shutdown()
            NSStatusBar.system.removeStatusItem(status.item)
        }
        guard let button = status.item.button else { throw VerificationError.persistence }
        guard model.settings.statusBarShowIcon == false, model.settings.titleMode == "icon_only",
            button.image == nil, button.imagePosition == .noImage,
            button.title == StatusBarPresentation.placeholder
        else {
            throw VerificationError.persistence
        }

        model.reload()
        try await waitForLoad(model)
        guard button.image == nil, button.imagePosition == .noImage, button.title == "60%",
            model.settings.titleMode == "icon_only"
        else {
            throw VerificationError.persistence
        }
        try assertClickToggles(status)

        model.change { $0.statusBarShowIcon = true }
        guard button.image?.isTemplate == true, button.title == "",
            button.imagePosition == .imageOnly, model.settings.titleMode == "icon_only"
        else {
            throw VerificationError.restoredIconOnly
        }

        // Persist icon hidden again for the remaining conflict fallbacks.
        model.change { $0.statusBarShowIcon = false }
    }

    // 3. Conflict fallback: no quota data, has token usage -> shows token usage without icon, keeps icon_only.
    do {
        let model = AppModel(
            source: SmokeStaticSource(result: .success(tokensOnlyDashboard)),
            defaults: defaults, persist: true, sample: false)
        let status = StatusItemController(model: model)
        defer {
            model.stop()
            status.shutdown()
            NSStatusBar.system.removeStatusItem(status.item)
        }
        model.reload()
        try await waitForLoad(model)
        guard let button = status.item.button, button.image == nil, button.imagePosition == .noImage,
            button.title == "2.0K", model.settings.titleMode == "icon_only"
        else {
            throw VerificationError.conflictTokens
        }
        try assertClickToggles(status)
    }

    // 4. Conflict fallback: no quota data and zero token usage -> placeholder, clickable, keeps icon_only.
    do {
        let model = AppModel(
            source: SmokeStaticSource(result: .success(emptyDashboard)),
            defaults: defaults, persist: true, sample: false)
        let status = StatusItemController(model: model)
        defer {
            model.stop()
            status.shutdown()
            NSStatusBar.system.removeStatusItem(status.item)
        }
        model.reload()
        try await waitForLoad(model)
        guard let button = status.item.button, button.image == nil, button.imagePosition == .noImage,
            button.title == StatusBarPresentation.placeholder,
            model.settings.titleMode == "icon_only"
        else {
            throw VerificationError.conflictNoData
        }
        try assertClickToggles(status)
    }

    // 5. Conflict fallback: missing snapshot (dashboard == nil) -> placeholder, clickable, keeps icon_only.
    do {
        let model = AppModel(
            source: SmokeStaticSource(result: .failure(.missing)),
            defaults: defaults, persist: true, sample: false)
        let status = StatusItemController(model: model)
        defer {
            model.stop()
            status.shutdown()
            NSStatusBar.system.removeStatusItem(status.item)
        }
        model.reload()
        try await waitForLoad(model)
        guard let button = status.item.button, model.dashboard == nil,
            button.image == nil, button.imagePosition == .noImage,
            button.title == StatusBarPresentation.placeholder,
            model.settings.titleMode == "icon_only"
        else {
            throw VerificationError.conflictMissingDashboard
        }
        try assertClickToggles(status)
    }
}
#endif
