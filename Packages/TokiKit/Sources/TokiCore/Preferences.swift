import Foundation

public enum InsightSection: String, CaseIterable, Sendable {
    case agents, models, cache, skills, mcp
}

public enum InsightStyle: String, Sendable {
    case list, pie
}

extension Preferences {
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
        let warning = min(99, max(1, output.warningPercent ?? 70))
        output.warningPercent = warning
        output.criticalPercent = min(100, max(warning + 1, output.criticalPercent ?? 90))
        output.refreshSeconds = min(86400, max(30, output.refreshSeconds ?? 300))
        return output
    }
}
