import Foundation

extension Dashboard {
    /// Synthetic values only. Never passed to a storage writer or mixed with a local report.
    public static func sample(now: Date = .now) -> Self {
        let calendar = Calendar.current
        let today = calendar.startOfDay(for: now)
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyy-MM-dd"
        let lastMonth = [2, 3, 1, 1, 3, 6, 15, 1, 21, 5, 12, 39, 42, 59, 38, 4, 5, 1, 10, 4, 0, 11, 2, 96, 34, 55, 15, 18, 53, 23]
        let days = (0..<365).map { i in
            let date = calendar.date(byAdding: .day, value: i - 364, to: today) ?? today
            let weight = i >= 335 ? lastMonth[i - 335] : (i % 5 == 0 ? 0 : (i * 73) % 57)
            return Point(date: formatter.string(from: date), tokens: Int64(weight) * 2_017_000,
                         costCents: Int64(weight) * 97, messages: weight * 3, sessions: weight / 2)
        }
        let hours = (0..<24).map { i in
            Point(date: today.addingTimeInterval(Double(i * 3600)).ISO8601Format(),
                  tokens: i == 9 ? days.last!.tokens : 0, costCents: i == 9 ? days.last?.costCents : 0, messages: i == 9 ? days.last?.messages : 0)
        }
        var periods: [String: Report] = [:]
        for (name, series) in [("day", hours), ("week", Array(days.suffix(7))), ("month", Array(days.suffix(30))), ("all", days)] {
            let total = series.reduce(Int64(0)) { $0 + $1.tokens }
            let cache = total * 954 / 1000
            let totals = Totals(total: total, cached: cache, cacheCreation: 0, costCents: total / 20700,
                                input: total * 3 / 100, output: total * 1 / 100, reasoning: total * 6 / 1000)
            let names = ["GPT-5.3 Codex", "Gemini Pro", "Claude Opus", "Gemini Flash", "Claude Sonnet", "GPT-5 mini", "GPT-5",
                         "Claude Haiku", "Gemini Flash Lite", "GPT-4.1", "GPT-4o mini", "o4-mini"]
            var remainder = totals.costCents
            let models = [42, 23, 12, 7, 4, 3, 2, 2, 2, 1, 1, 1].enumerated().map { index, percent in
                let cost = index == names.count - 1 ? remainder : totals.costCents * Int64(percent) / 100
                remainder -= cost
                return Breakdown(costCents: cost, name: names[index],
                          tokens: total * Int64(percent) / 100)
            }
            let agents = [Breakdown(sessions: 74, name: "Codex", tokens: total / 2),
                          Breakdown(sessions: 31, name: "AntiGravity", tokens: total / 3),
                          Breakdown(sessions: 12, name: "Claude Code", tokens: total / 6)]
            periods[name] = Report(totals: totals, deltaTokensPercent: name == "all" ? nil : 245.4,
                                   daily: series, userMessages: Int(total / 1_000_000), byModel: models, bySource: agents,
                                   sessions: 117, messages: series.reduce(0) { $0 + ($1.messages ?? 0) },
                                   skills: [Skill(name: "Review", tokens: total / 6, invocations: 24),
                                            Skill(name: "Build", tokens: total / 9, invocations: 16)],
                                   mcpTools: [CallCount(name: "Xcode", count: 93), CallCount(name: "GitHub", count: 58)])
        }
        func meter(_ key: String, _ label: String, _ remaining: Double, _ minutes: Double) -> Meter {
            Meter(key: key, label: label, usedPercent: 100 - remaining, remainingPercent: remaining,
                  resetsAt: now.addingTimeInterval(minutes * 60), stale: nil)
        }
        let providers = [
            Provider(provider: "antigravity", displayName: "AntiGravity", status: "available", plan: nil,
                     beta: true, stale: nil, quotas: [
                        meter("gemini-weekly", "Gemini 7d", 3, 1440), meter("gemini-5h", "Gemini 5h", 60, 110),
                        meter("3p-weekly", "Claude + GPT 7d", 75, 4320), meter("3p-5h", "Claude + GPT 5h", 100, 185)
                     ]),
            Provider(provider: "codex", displayName: "Codex", status: "available", plan: "Plus",
                     beta: nil, stale: nil, quotas: [
                        meter("five_hour", "5 hours", 95, 295), meter("seven_day", "7 days", 55, 8640)
                     ])
        ]
        var settings = Preferences()
        settings.theme = "dark"
        settings.language = "en"
        return Dashboard(snapshot: Snapshot(schemaVersion: 2, generatedAt: now, periods: periods,
                                            heatmap: days, quotas: providers), settings: settings)
    }
}
