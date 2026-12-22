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
            return Point(date: formatter.string(from: date), topModel: weight > 0 ? "GPT-5.3 Codex" : nil, tokens: Int64(weight) * 2_017_000,
                         costCents: Int64(weight) * 97, messages: weight * 3, userMessages: weight, sessions: weight / 2)
        }
        var periods: [String: Report] = [:]
        for period in Period.allCases {
            if let window = UsageRange.preset(period).resolve(at: now, calendar: calendar) {
                periods[period.rawValue] = sampleReport(window, days: days, calendar: calendar, now: now)
            } else {
                periods[period.rawValue] = sampleReport(days, previous: nil)
            }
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
                                            historyFrom: days.first?.date, heatmap: days, quotas: providers), settings: settings)
    }

    public static func sampleReport(_ window: ReportWindow, days: [Point], calendar: Calendar, now: Date) -> Report {
        // Distribute the same synthetic daily totals over actual local clock
        // slots, including 23/25-hour days.
        let points = Dictionary(uniqueKeysWithValues: days.map { ($0.date, $0) })
        func slice(_ start: Date, _ end: Date, minutes: Int) -> [Point] {
            var result: [Point] = []
            var cursor = start
            while cursor < end {
                let day = calendar.startOfDay(for: cursor)
                let next = calendar.date(byAdding: .day, value: 1, to: day)!
                let until = minutes > 0 ? min(cursor.addingTimeInterval(Double(minutes * 60)), end) : min(next, end)
                let key = LocalDay(day, calendar: calendar).key
                let point = points[key]
                let duration = max(0.001, min(next, now).timeIntervalSince(day))
                func part(_ amount: Int64) -> Int64 {
                    func value(_ date: Date) -> Int64 {
                        Int64((Double(amount) * (date.timeIntervalSince(day) / duration)).rounded())
                    }
                    return value(until) - value(cursor)
                }
                result.append(Point(date: minutes > 0 ? cursor.ISO8601Format() : key,
                                    tokens: part(point?.tokens ?? 0), costCents: part(point?.costCents ?? 0),
                                    messages: Int(part(Int64(point?.messages ?? 0))),
                                    userMessages: Int(part(Int64(point?.userMessages ?? 0))),
                                    sessions: Int(part(Int64(point?.sessions ?? 0)))))
                cursor = until
            }
            return result
        }
        let current = slice(window.start, window.end, minutes: window.minutes)
        let previous = window.comparison.map { slice($0.start, $0.end, minutes: 0).reduce(Int64(0)) { $0 + $1.tokens } }
        return sampleReport(current, previous: previous)
    }

    private static func sampleReport(_ series: [Point], previous: Int64?) -> Report {
        let total = series.reduce(Int64(0)) { $0 + $1.tokens }
        let cache = total * 954 / 1000
        let totals = Totals(total: total, cached: cache, cacheCreation: 0, costCents: series.reduce(0) { $0 + ($1.costCents ?? 0) },
                            input: total * 3 / 100, output: total * 1 / 100, reasoning: total * 6 / 1000)
        let names = ["GPT-5.3 Codex", "Gemini Pro", "Claude Opus", "Gemini Flash", "Claude Sonnet", "GPT-5 mini", "GPT-5",
                     "Claude Haiku", "Gemini Flash Lite", "GPT-4.1", "GPT-4o mini", "o4-mini"]
        let hitPerMille: [Int64] = [972, 958, 916, 944, 884, 926, 902, 854, 830, 795, 760, 710]
        let writePerMille: [Int64] = [0, 0, 48, 0, 62, 0, 0, 74, 0, 0, 0, 0]
        var remainder = totals.costCents
        let models = [42, 23, 12, 7, 4, 3, 2, 2, 2, 1, 1, 1].enumerated().map { index, percent in
            let cost = index == names.count - 1 ? remainder : totals.costCents * Int64(percent) / 100
            remainder -= cost
            let modelTokens = total * Int64(percent) / 100
            let modelOutput = modelTokens * 1 / 100
            let modelReasoning = modelTokens * 6 / 1000
            let prompt = max(0, modelTokens - modelOutput - modelReasoning)
            let modelCached = prompt * hitPerMille[index] / 1000
            let modelWrite = prompt * writePerMille[index] / 1000
            let modelInput = max(0, prompt - modelCached - modelWrite)
            return Breakdown(costCents: cost, input: modelInput, output: modelOutput,
                             cached: modelCached, cacheCreation: modelWrite, reasoning: modelReasoning,
                             name: names[index], tokens: modelTokens)
        }
        let messages = Int64(series.reduce(0) { $0 + ($1.messages ?? 0) })
        let prompts = Int64(series.reduce(0) { $0 + ($1.userMessages ?? 0) })
        let cost = totals.costCents
        let sessions = Int64(series.reduce(0) { $0 + ($1.sessions ?? 0) })
        let agents = [
            Breakdown(costCents: cost / 3, sessions: sessions / 2, messages: messages / 4,
                      userMessages: prompts / 2, name: "Codex", tokens: total / 2),
            Breakdown(costCents: cost / 6, sessions: sessions / 3, messages: messages / 2,
                      userMessages: prompts / 3, name: "AntiGravity", tokens: total / 3),
            Breakdown(costCents: cost - cost / 3 - cost / 6, sessions: sessions - sessions / 2 - sessions / 3, messages: messages - messages / 4 - messages / 2,
                      userMessages: prompts - prompts / 2 - prompts / 3, name: "Claude Code", tokens: total - total / 2 - total / 3)
        ]
        let reviewTokens = total / 6
        let buildTokens = total / 9
        let skills = [
            Skill(name: "Review", tokens: reviewTokens, invocations: 24, byModel: [
                SkillModel(name: "GPT-5.3 Codex", tokens: reviewTokens * 55 / 100, invocations: 13),
                SkillModel(name: "Claude Opus", tokens: reviewTokens * 30 / 100, invocations: 7),
                SkillModel(name: "Gemini Pro", tokens: reviewTokens - reviewTokens * 85 / 100, invocations: 4)
            ]),
            Skill(name: "Build", tokens: buildTokens, invocations: 16, byModel: [
                SkillModel(name: "GPT-5.3 Codex", tokens: buildTokens * 62 / 100, invocations: 10),
                SkillModel(name: "Claude Sonnet", tokens: buildTokens - buildTokens * 62 / 100, invocations: 6)
            ])
        ]
        let mcpTools = [
            CallCount(name: "Xcode", count: 93, byModel: [
                CallCount(name: "Claude Opus", count: 52),
                CallCount(name: "GPT-5.3 Codex", count: 29),
                CallCount(name: "Claude Sonnet", count: 12)
            ]),
            CallCount(name: "GitHub", count: 58, byModel: [
                CallCount(name: "GPT-5.3 Codex", count: 35),
                CallCount(name: "Gemini Pro", count: 15),
                CallCount(name: "Claude Opus", count: 8)
            ])
        ]
        let delta = previous.flatMap { $0 > 0 ? 100 * Double(total - $0) / Double($0) : nil }
        return Report(totals: totals, deltaTokensPercent: delta,
                               daily: series, userMessages: Int(prompts), byModel: models, bySource: agents,
                               sessions: series.reduce(0) { $0 + ($1.sessions ?? 0) }, messages: Int(messages),
                               skills: total > 0 ? skills : [], mcpTools: total > 0 ? mcpTools : [])
    }
}
