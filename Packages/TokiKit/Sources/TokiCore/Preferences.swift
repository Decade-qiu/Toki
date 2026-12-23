import Foundation

public enum InsightSection: String, CaseIterable, Sendable {
    case agents, models, cache, skills, mcp
}

public enum InsightStyle: String, Sendable {
    case list, pie
}

public enum QuotaSeverity: Sendable {
    case normal, warning, critical
}

public struct QuotaThresholds: Sendable {
    // Persist used percentages so switching display modes never changes the alert policy.
    let warningUsed: Int
    let criticalUsed: Int
    private let used: Bool

    init(_ settings: Preferences) {
        warningUsed = min(99, max(1, settings.warningPercent ?? 50))
        criticalUsed = min(100, max(warningUsed + 1, settings.criticalPercent ?? 80))
        used = settings.used
    }

    public var warning: Int { used ? warningUsed : 100 - warningUsed }
    public var critical: Int { used ? criticalUsed : 100 - criticalUsed }
    public var warningRange: ClosedRange<Int> { used ? 1...(critical - 1) : (critical + 1)...99 }
    public var criticalRange: ClosedRange<Int> { used ? (warning + 1)...100 : 0...(warning - 1) }

    public func usedPercent(forDisplay value: Int) -> Int { used ? value : 100 - value }

    public func severity(usedPercent: Double) -> QuotaSeverity {
        if usedPercent >= Double(criticalUsed) { return .critical }
        if usedPercent >= Double(warningUsed) { return .warning }
        return .normal
    }
}

extension Preferences {
    public var quotaThresholds: QuotaThresholds { QuotaThresholds(self) }

    public subscript(styleFor section: InsightSection) -> InsightStyle {
        get {
            insightStyles?[section.rawValue].flatMap(InsightStyle.init(rawValue:))
                ?? (section == .agents ? .pie : .list)
        }
        set {
            if insightStyles == nil { insightStyles = [:] }
            insightStyles?[section.rawValue] = newValue.rawValue
        }
    }

    public static let defaultGlassTransparencyPercent = 55
    public static let glassTransparencyRange = 10...100

    // Settings, the live status item and its preview must resolve the same choices.
    public var showsStatusBarIcon: Bool {
        statusBarShowIcon ?? true
    }

    public var isGlassBackgroundEnabled: Bool {
        glassBackgroundEnabled == true
    }

    public var resolvedGlassTransparencyPercent: Int {
        Self.clampedGlassTransparencyPercent(glassTransparencyPercent ?? Self.defaultGlassTransparencyPercent)
    }

    public static func clampedGlassTransparencyPercent(_ value: Int) -> Int {
        min(glassTransparencyRange.upperBound, max(glassTransparencyRange.lowerBound, value))
    }

    public var statusMetrics: [String] {
        guard widthMode == "long" else { return [tokenShortMetric ?? "today_tokens"] }
        var values = tokenLongMetrics ?? []
        if values.isEmpty { values = [tokenShortMetric ?? "today_tokens", "seven_day_tokens"] }
        var unique = Set<String>()
        return Array(values.filter { unique.insert($0).inserted }.prefix(titleMode == "combined" ? 1 : 3))
    }

    public var statusQuotas: [Selection] {
        let short = planShortSelection ?? Selection(provider: "auto", quota: "auto")
        guard widthMode == "long" else { return [short] }
        let values = (planLongSelections ?? []).filter { $0.quota != "auto" }
        guard !values.isEmpty else { return [short] }
        return Array(values.prefix(titleMode == "combined" ? 1 : 3))
    }

    /// Only settings explicitly changed in the native app override the source file.
    public func applying(_ overrides: Preferences, inheritWindow: Bool = true) -> Preferences {
        var output = self
        func merge<T>(_ key: WritableKeyPath<Preferences, T?>) {
            if let value = overrides[keyPath: key] { output[keyPath: key] = value }
        }
        merge(\.theme)
        merge(\.glassBackgroundEnabled)
        merge(\.glassTransparencyPercent)
        merge(\.visualTheme)
        merge(\.visualDesign)
        merge(\.language)
        merge(\.firstWeekday)
        merge(\.homeHeatmapEnabled)
        merge(\.homeTrendEnabled)
        merge(\.activitySpan)
        if let styles = overrides.insightStyles {
            output.insightStyles = (insightStyles ?? [:]).merging(styles) { _, value in value }
        }
        merge(\.visibleProviders)
        merge(\.providerOrder)
        merge(\.planValueSemantics)
        merge(\.warningPercent)
        merge(\.criticalPercent)
        merge(\.titleMode)
        merge(\.statusBarShowIcon)
        merge(\.widthMode)
        merge(\.tokenShortMetric)
        merge(\.tokenLongMetrics)
        merge(\.planTitleShowProvider)
        merge(\.planShortSelection)
        merge(\.planLongSelections)
        merge(\.refreshSeconds)
        // Debug previews can coexist with the installed app.
        output.popoverHotkeyEnabled = overrides.popoverHotkeyEnabled ?? (inheritWindow ? popoverHotkeyEnabled : nil) ?? false
        output.popoverHotkey = overrides.popoverHotkey ?? popoverHotkey ?? "Cmd+Shift+K"
        output.surfaceMode = overrides.surfaceMode ?? (inheritWindow ? surfaceMode : nil) ?? "popover"
        if let transparency = output.glassTransparencyPercent {
            output.glassTransparencyPercent = Self.clampedGlassTransparencyPercent(transparency)
        }
        let thresholds = output.quotaThresholds
        output.warningPercent = thresholds.warningUsed
        output.criticalPercent = thresholds.criticalUsed
        output.refreshSeconds = min(86400, max(30, output.refreshSeconds ?? 300))
        return output
    }
}
