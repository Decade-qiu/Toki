import Foundation

public enum AgentMetric: String, CaseIterable, Sendable {
    case tokens, cost, sessions, messages, prompts

    fileprivate func value(in source: Breakdown) -> Int64? {
        switch self {
        case .tokens: source.tokens
        case .cost: source.costCents
        case .sessions: source.sessions
        case .messages: source.messages
        case .prompts: source.userMessages
        }
    }
}

public enum SkillMetric: String, CaseIterable, Sendable {
    case tokens
    case calls
}

public struct ModelBreakdownRow: Sendable, Equatable {
    public let name: String
    public let value: Int64
    public let secondary: Int64?
    public let share: Double

    public init(name: String, value: Int64, secondary: Int64? = nil, share: Double) {
        self.name = name
        self.value = value
        self.secondary = secondary
        self.share = share
    }
}

public struct ModelCacheRow: Sendable, Equatable {
    public let name: String
    public let cached: Int64
    public let cacheCreation: Int64
    public let input: Int64
    public let tokens: Int64

    public init(name: String, cached: Int64, cacheCreation: Int64, input: Int64, tokens: Int64) {
        self.name = name
        self.cached = cached
        self.cacheCreation = cacheCreation
        self.input = input
        self.tokens = tokens
    }

    public var promptTokens: Int64 { max(0, input) + max(0, cached) + max(0, cacheCreation) }
    public var hitRate: Double { promptTokens > 0 ? Double(max(0, cached)) / Double(promptTokens) : 0 }
}

public struct InsightRow: Sendable {
    public let name: String
    public let value: Int64
    public var calls: Int64?
    public var secondary: Int64?
    public var models: [ModelBreakdownRow]

    public init(name: String, value: Int64, calls: Int64? = nil, secondary: Int64? = nil, models: [ModelBreakdownRow] = []) {
        self.name = name
        self.value = value
        self.calls = calls
        self.secondary = secondary
        self.models = models
    }

    public static func ranked(_ rows: [Self]) -> [Self] {
        rows.filter { $0.value > 0 }.sorted {
            if $0.value != $1.value { return $0.value > $1.value }
            return $0.name < $1.name
        }
    }
}

extension Report {
    public var tokenRows: [InsightRow] {
        InsightRow.ranked((byModel ?? []).map { InsightRow(name: $0.name, value: $0.tokens) })
    }
    public var costRows: [InsightRow] {
        InsightRow.ranked((byModel ?? []).map { InsightRow(name: $0.name, value: $0.costCents ?? 0) })
    }
    public var cacheRows: [ModelCacheRow] {
        (byModel ?? []).compactMap { item -> ModelCacheRow? in
            let cached = max(0, item.cached ?? 0)
            let cacheCreation = max(0, item.cacheCreation ?? 0)
            let input = max(0, item.input ?? 0)
            guard cached + cacheCreation + input > 0 else { return nil }
            return ModelCacheRow(
                name: item.name, cached: cached, cacheCreation: cacheCreation,
                input: input, tokens: item.tokens)
        }.sorted { lhs, rhs in
            if lhs.cached != rhs.cached { return lhs.cached > rhs.cached }
            if lhs.promptTokens != rhs.promptTokens { return lhs.promptTokens > rhs.promptTokens }
            return lhs.name < rhs.name
        }
    }
    public var unpriced: [String] {
        (byModel ?? []).filter { $0.tokens > 0 && ($0.costCents ?? 0) == 0 }.map(\.name)
    }
    public var hasSourceSessions: Bool { bySource?.contains { ($0.sessions ?? 0) > 0 } == true }
    public var defaultAgentMetric: AgentMetric { hasSourceSessions ? .sessions : .tokens }
    public var sourceRows: [InsightRow] { sourceRows(for: defaultAgentMetric) }
    public func sourceRows(for metric: AgentMetric) -> [InsightRow] {
        InsightRow.ranked(
            (bySource ?? []).compactMap { source in
                guard let value = metric.value(in: source) else { return nil }
                return InsightRow(name: source.name, value: value)
            })
    }
    public var mcpRows: [InsightRow] {
        InsightRow.ranked(
            (mcpTools ?? []).map { tool in
                let active = (tool.byModel ?? []).filter { $0.count > 0 }.sorted {
                    if $0.count != $1.count { return $0.count > $1.count }
                    return $0.name < $1.name
                }
                let total = active.reduce(Int64(0)) { $0 + $1.count }
                let models = active.map { item in
                    ModelBreakdownRow(
                        name: item.name, value: item.count,
                        share: total > 0 ? Double(item.count) / Double(total) : 0)
                }
                return InsightRow(name: tool.name, value: tool.count, models: models)
            })
    }
    public var hasSkillTokens: Bool { skills?.contains { $0.tokens > 0 } == true }
    public var hasSkillCalls: Bool { skills?.contains { $0.invocations > 0 } == true }
    public var defaultSkillMetric: SkillMetric { hasSkillTokens ? .tokens : .calls }
    public func skillRows(for metric: SkillMetric) -> [InsightRow] {
        InsightRow.ranked(
            (skills ?? []).map { skill in
                let primary = metric == .tokens ? skill.tokens : skill.invocations
                let secondaryValue = metric == .tokens ? skill.invocations : skill.tokens
                let active = (skill.byModel ?? []).compactMap { item -> (String, Int64, Int64?)? in
                    let value = metric == .tokens ? item.tokens : item.invocations
                    guard value > 0 else { return nil }
                    let other = metric == .tokens ? item.invocations : item.tokens
                    return (item.name, value, other > 0 ? other : nil)
                }.sorted {
                    if $0.1 != $1.1 { return $0.1 > $1.1 }
                    return $0.0 < $1.0
                }
                let total = active.reduce(Int64(0)) { $0 + $1.1 }
                let models = active.map { item in
                    ModelBreakdownRow(
                        name: item.0, value: item.1, secondary: item.2,
                        share: total > 0 ? Double(item.1) / Double(total) : 0)
                }
                return InsightRow(
                    name: skill.name, value: primary, calls: skill.invocations,
                    secondary: secondaryValue > 0 ? secondaryValue : nil, models: models)
            })
    }
    public var skillRows: [InsightRow] {
        skillRows(for: defaultSkillMetric)
    }
}
