import Foundation

public enum Period: String, CaseIterable, Sendable {
    case day, week, month, all
}

// File schema from internal/analytics/snapshot.go.
// Go encodes nil slices as null and UTC instants with up to nine fractional digits.
public struct Snapshot: Decodable, Sendable {
    public let schemaVersion: Int
    public let generatedAt: Date
    public let periods: [String: Report]
    public var historyFrom: String?
    public let heatmap: [Point]?
    public let quotas: [Provider]?
}

public struct Report: Decodable, Sendable {
    public let totals: Totals
    public let deltaTokensPercent: Double?
    public let daily: [Point]?
    public let userMessages: Int?
    public let byModel: [Breakdown]?
    public let bySource: [Breakdown]?
    public var sessions: Int?
    public var messages: Int?
    public var skills: [Skill]?
    public var mcpTools: [CallCount]?
    public var activityHours: [ActivityHour]?
}

public struct SkillModel: Decodable, Sendable, Equatable {
    public let name: String
    public let tokens: Int64
    public let invocations: Int64
    public var costCents: Int64?

    public init(name: String, tokens: Int64, invocations: Int64, costCents: Int64? = nil) {
        self.name = name
        self.tokens = tokens
        self.invocations = invocations
        self.costCents = costCents
    }
}

public struct Skill: Decodable, Sendable {
    public let name: String
    public let tokens: Int64
    public let invocations: Int64
    public var byModel: [SkillModel]?

    public init(name: String, tokens: Int64, invocations: Int64, byModel: [SkillModel]? = nil) {
        self.name = name
        self.tokens = tokens
        self.invocations = invocations
        self.byModel = byModel
    }
}

public struct CallCount: Decodable, Sendable, Equatable {
    public let name: String
    public let count: Int64
    public var byModel: [CallCount]?

    public init(name: String, count: Int64, byModel: [CallCount]? = nil) {
        self.name = name
        self.count = count
        self.byModel = byModel
    }
}

public struct Totals: Decodable, Sendable {
    public let total: Int64
    public let cached: Int64
    public let cacheCreation: Int64
    public let costCents: Int64
    public let input: Int64
    public let output: Int64
    public let reasoning: Int64

    public var cacheTotal: Int64 {
        let read = min(max(0, cached), max(0, total))
        return read + min(max(0, cacheCreation), max(0, total) - read)
    }
    public var cacheShare: Double { total > 0 ? Double(cacheTotal) / Double(total) : 0 }
    public var promptTokens: Int64 { max(0, input) + max(0, cached) + max(0, cacheCreation) }
    public var cacheHitRate: Double { promptTokens > 0 ? Double(max(0, cached)) / Double(promptTokens) : 0 }
    public var cost: String { String(format: "$%.2f", Double(costCents) / 100) }
    public var headline: String {
        total >= 999_995_000 ? String(format: "%.2fB", Double(total) / 1e9)
            : String(format: "%.2fM", Double(total) / 1e6)
    }
}

public struct Point: Decodable, Sendable {
    public let date: String
    public var topModel: String?
    public let tokens: Int64
    public var costCents: Int64?
    public var messages: Int?
    public var userMessages: Int?
    public var sessions: Int?
}

public struct Breakdown: Decodable, Sendable {
    public var costCents: Int64?
    public var sessions: Int64?
    public var messages: Int64?
    public var userMessages: Int64?
    public var input: Int64?
    public var output: Int64?
    public var cached: Int64?
    public var cacheCreation: Int64?
    public var reasoning: Int64?
    public let name: String
    public let tokens: Int64

    public init(costCents: Int64? = nil, sessions: Int64? = nil, messages: Int64? = nil,
                userMessages: Int64? = nil, input: Int64? = nil, output: Int64? = nil, cached: Int64? = nil,
                cacheCreation: Int64? = nil, reasoning: Int64? = nil,
                name: String, tokens: Int64) {
        self.costCents = costCents
        self.sessions = sessions
        self.messages = messages
        self.userMessages = userMessages
        self.input = input
        self.output = output
        self.cached = cached
        self.cacheCreation = cacheCreation
        self.reasoning = reasoning
        self.name = name
        self.tokens = tokens
    }
}

public struct Provider: Decodable, Sendable {
    public let provider: String
    public let displayName: String
    public let status: String
    public let plan: String?
    public let beta: Bool?
    public let stale: Bool?
    public let quotas: [Meter]?

    public var id: String {
        switch provider {
        case "claude", "claude-code": "claude_code"
        case "kimi", "kimi-code": "kimi_code"
        default: provider.replacingOccurrences(of: "-", with: "_")
        }
    }

    /// Fallback display names for known providers before a snapshot arrives.
    public static let knownDisplayNames: [String: String] = [
        "codex": "Codex",
        "antigravity": "AntiGravity",
        "claude_code": "Claude Code",
        "cursor": "Cursor",
        "kimi_code": "Kimi Code",
        "grok": "Grok",
        "copilot": "GitHub Copilot",
        "windsurf": "Windsurf",
        "zed": "Zed",
        "openrouter": "OpenRouter",
        "zai": "Z.ai",
        "trae": "Trae",
        "workbuddy": "WorkBuddy"
    ]

    public static func resolvedDisplayName(for id: String, in providers: [Provider] = []) -> String {
        if let live = providers.first(where: { $0.id == id })?.displayName, !live.isEmpty {
            return live
        }
        return knownDisplayNames[id] ?? id
    }

    public static func orderedIDs(preferredOrder: [String]?, snapshotProviders: [Provider]?) -> [String] {
        let snapshotIDs = (snapshotProviders ?? []).map(\.id)
        let valid = Set(knownDisplayNames.keys).union(snapshotIDs)
        let candidates = (preferredOrder ?? []) + snapshotIDs
        var seen = Set<String>()
        return candidates.filter { valid.contains($0) && seen.insert($0).inserted } +
            valid.sorted().filter { !seen.contains($0) }
    }

    // Keep each model's weekly and 5h windows together, in first-seen model order.
    public var meters: [Meter] {
        var groups: [String] = []
        let visible = (quotas ?? []).filter {
            if id == "codex" || id == "claude_code" {
                return ["seven_day", "five_hour"].contains($0.canonicalKey)
            }
            return $0.key != "code_review"
        }
        for meter in visible where !groups.contains(meter.group) { groups.append(meter.group) }
        return groups.flatMap { group in
            visible.filter { $0.group == group }.sorted { $0.weekly && !$1.weekly }
        }
    }
}

public struct Meter: Decodable, Sendable {
    public let key: String
    public let label: String
    public let usedPercent: Double
    public let remainingPercent: Double
    public let resetsAt: Date?
    public let stale: Bool?

    public var canonicalKey: String {
        switch key {
        case "weekly", "usage_weekly", "tmux_usage_weekly": "seven_day"
        case "usage_5hour", "tmux_usage_5hour": "five_hour"
        default: key
        }
    }
    var weekly: Bool { canonicalKey == "seven_day" || key.hasSuffix("-weekly") }
    var group: String {
        if ["seven_day", "five_hour"].contains(canonicalKey) { return "" }
        for suffix in ["-weekly", "-5h"] where key.hasSuffix(suffix) {
            return String(key.dropLast(suffix.count))
        }
        return key
    }
    public var name: String {
        switch canonicalKey {
        case "seven_day": "7d"
        case "five_hour": "5h"
        default: label.isEmpty ? key : label
        }
    }
    public func value(used: Bool) -> Double { min(100, max(0, used ? usedPercent : remainingPercent)) }
}

public struct Preferences: Codable, Sendable, Equatable {
    public var visualDesign: String?
    public var visualTheme: String?
    public var providerOrder: [String]?
    public var refreshSeconds: Int?
    public var surfaceMode: String?
    public var popoverHotkeyEnabled: Bool?
    public var popoverHotkey: String?
    public var theme: String?
    public var glassBackgroundEnabled: Bool?
    public var glassTransparencyPercent: Int?
    public var language: String?
    public var firstWeekday: Int?
    public var homeHeatmapEnabled: Bool?
    public var homeTrendEnabled: Bool?
    public var activitySpan: Int?
    public var insightStyles: [String: String]?
    public var visibleProviders: [String]?
    public var planValueSemantics: String?
    public var warningPercent: Int?
    public var criticalPercent: Int?
    public var titleMode: String?
    public var statusBarShowIcon: Bool?
    public var widthMode: String?
    public var tokenShortMetric: String?
    public var tokenLongMetrics: [String]?
    public var planTitleShowProvider: Bool?
    public var planShortSelection: Selection?
    public var planLongSelections: [Selection]?

    public struct Selection: Codable, Sendable, Hashable {
        public let provider: String
        public let quota: String

        public init(provider: String, quota: String) {
            self.provider = provider
            self.quota = quota
        }
    }
    public init() {}
    public var used: Bool { planValueSemantics == "used" }
}

public struct StatusBarPresentation: Equatable, Sendable {
    public static let placeholder = "—"

    public let showsIcon: Bool
    public let title: String
    public let iconSeverity: QuotaSeverity

    public init(showsIcon: Bool, title: String, iconSeverity: QuotaSeverity = .normal) {
        self.showsIcon = showsIcon
        self.title = title
        self.iconSeverity = iconSeverity
    }

    public var buttonTitle: String {
        if showsIcon {
            return title.isEmpty ? "" : " " + title
        }
        return title.isEmpty ? Self.placeholder : title
    }

    public static func resolve(dashboard: Dashboard?, settings: Preferences, sample: Bool = false) -> Self {
        let showsIcon = settings.showsStatusBarIcon
        let resolved = dashboard.map {
            $0.settings == settings ? $0 : Dashboard(snapshot: $0.snapshot, settings: settings)
        }
        let rawTitle = sample ? "Demo" : (resolved?.title ?? "")
        let title = showsIcon ? rawTitle : (rawTitle.isEmpty ? placeholder : rawTitle)
        let severity = showsIcon ? resolved?.quotaSeverity ?? .normal : .normal
        return Self(showsIcon: showsIcon, title: title, iconSeverity: severity)
    }
}

public struct Dashboard: Sendable {
    public let snapshot: Snapshot
    public let settings: Preferences

    public init(snapshot: Snapshot, settings: Preferences) {
        self.snapshot = snapshot
        self.settings = settings
    }

    public var providers: [Provider] {
        let visible = (snapshot.quotas ?? []).filter { settings.visibleProviders?.contains($0.id) ?? ($0.status == "available") }
        guard let order = settings.providerOrder else { return visible }
        return visible.sorted { (order.firstIndex(of: $0.id) ?? .max) < (order.firstIndex(of: $1.id) ?? .max) }
    }

    private var alertMeters: [Meter] {
        providers.filter { $0.status == "available" }.flatMap(\.meters)
    }

    fileprivate var quotaSeverity: QuotaSeverity {
        settings.quotaThresholds.severity(usedPercent: alertMeters.map(\.usedPercent).max() ?? 0)
    }

    public var title: String {
        let usage = formattedUsage()

        switch settings.titleMode {
        case "icon_only":
            guard !settings.showsStatusBarIcon else { return "" }
            return hiddenIconFallbackTitle(usage: usage)
        case "alerts":
            let thresholds = settings.quotaThresholds
            let count = alertMeters.filter { thresholds.severity(usedPercent: $0.usedPercent) != .normal }.count
            return count == 0 ? "✓" : "\(count) alerts"
        case "combined", "plan":
            let combined = settings.titleMode == "combined"
            var parts = settings.statusQuotas.compactMap(planTitle)
            if combined && !usage.isEmpty { parts.insert(usage, at: 0) }
            return parts.isEmpty ? StatusBarPresentation.placeholder : parts.joined(separator: " · ")
        default: return usage
        }
    }

    private func periodKey(for metric: String) -> String {
        metric.hasPrefix("seven_day") ? "week" : (metric == "all_time_tokens" ? "all" : "day")
    }

    private func formattedUsage() -> String {
        settings.statusMetrics.compactMap { metric -> String? in
            guard let totals = snapshot.periods[periodKey(for: metric)]?.totals else { return nil }
            return metric.hasSuffix("_cost") ? totals.cost : compact(totals.total, status: true)
        }.joined(separator: " · ")
    }

    private func hiddenIconFallbackTitle(usage: String) -> String {
        let plans = settings.statusQuotas.compactMap(planTitle)
        if !plans.isEmpty { return plans.joined(separator: " · ") }
        if let fallbackPlan = planTitle(.init(provider: "auto", quota: "auto")) { return fallbackPlan }
        let hasConfiguredUsage = settings.statusMetrics.contains { metric in
            guard let totals = snapshot.periods[periodKey(for: metric)]?.totals else { return false }
            return metric.hasSuffix("_cost") ? totals.costCents > 0 : totals.total > 0
        }
        if hasConfiguredUsage && !usage.isEmpty { return usage }
        for period in ["day", "week", "month", "all"] {
            if let totals = snapshot.periods[period]?.totals, totals.total > 0 {
                return compact(totals.total, status: true)
            }
        }
        return StatusBarPresentation.placeholder
    }

    private func planTitle(_ selection: Preferences.Selection) -> String? {
        let available = selection.provider == "auto" ? providers :
            (snapshot.quotas ?? []).filter { $0.id == selection.provider }
        var best: (Provider, Meter)?
        for plan in available where plan.status == "available" {
            for meter in plan.meters {
                let key = selection.quota
                let match = key == "auto" || key == meter.canonicalKey ||
                    (key == "seven_day" && meter.weekly) || (key == "five_hour" && meter.key.hasSuffix("-5h")) ||
                    (["gemini_pro", "gemini_flash"].contains(key) && meter.group == "gemini") ||
                    (key == "combined" && meter.group == "3p")
                if match && meter.usedPercent > (best?.1.usedPercent ?? -1) { best = (plan, meter) }
            }
        }
        guard let (plan, meter) = best else { return nil }
        let prefix = settings.planTitleShowProvider == true ? plan.displayName + " " : ""
        return prefix + "\(Int(meter.value(used: settings.used).rounded()))%"
    }
}

public func compact(_ value: Int64, status: Bool = false) -> String {
    let scale: Double
    let suffix: String
    switch value {
    case 999_950_000...: (scale, suffix) = (1e9, "B")
    case 1_000_000...: (scale, suffix) = (1e6, "M")
    case 1_000...: (scale, suffix) = (1e3, "K")
    default: return String(value)
    }
    let number = Double(value) / scale
    if status { return String(format: "%.1f", number) + suffix }
    var text = String(format: number >= 10 ? "%.1f" : "%.2f", number)
    while text.last == "0" { text.removeLast() }
    if text.last == "." { text.removeLast() }
    return text + suffix
}
