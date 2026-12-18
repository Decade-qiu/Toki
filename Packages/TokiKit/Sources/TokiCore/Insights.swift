import Foundation

public struct InsightRow: Sendable {
    public let name: String
    public let value: Int64
    public var calls: Int64?

    public static func ranked(_ rows: [Self]) -> [Self] {
        rows.filter { $0.value > 0 }.sorted { $0.value > $1.value }
    }
}

extension Report {
    public var tokenRows: [InsightRow] {
        InsightRow.ranked((byModel ?? []).map { InsightRow(name: $0.name, value: $0.tokens) })
    }
    public var costRows: [InsightRow] {
        InsightRow.ranked((byModel ?? []).map { InsightRow(name: $0.name, value: $0.costCents ?? 0) })
    }
    public var unpriced: [String] {
        (byModel ?? []).filter { $0.tokens > 0 && ($0.costCents ?? 0) == 0 }.map(\.name)
    }
    public var hasSourceSessions: Bool { bySource?.contains { ($0.sessions ?? 0) > 0 } == true }
    public var sourceRows: [InsightRow] {
        let sessions = hasSourceSessions
        return InsightRow.ranked((bySource ?? []).map {
            InsightRow(name: $0.name, value: sessions ? $0.sessions ?? 0 : $0.tokens)
        })
    }
    public var mcpRows: [InsightRow] {
        InsightRow.ranked((mcpTools ?? []).map { InsightRow(name: $0.name, value: $0.count) })
    }
    public var hasSkillTokens: Bool { skills?.contains { $0.tokens > 0 } == true }
    public var skillRows: [InsightRow] {
        let showTokens = hasSkillTokens
        return InsightRow.ranked((skills ?? []).map {
            InsightRow(name: $0.name, value: showTokens ? $0.tokens : $0.invocations, calls: $0.invocations)
        })
    }
}
