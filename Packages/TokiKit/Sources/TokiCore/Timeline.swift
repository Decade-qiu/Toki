import CoreGraphics
import Foundation

public struct Bucket: Equatable, Sendable {
    public let date: Date
    public private(set) var tokens: Int64
    public private(set) var messages: Int64 = 0
    public private(set) var userMessages: Int64 = 0
    public private(set) var sessions: Int64 = 0
    public private(set) var costCents: Int64 = 0
    public let unit: Calendar.Component
    public init(date: Date, tokens: Int64, unit: Calendar.Component) {
        self.date = date
        self.tokens = tokens
        self.unit = unit
    }

    public init(date: Date, point: Point, unit: Calendar.Component) {
        self.init(date: date, tokens: max(0, point.tokens), unit: unit)
        messages = max(0, Int64(point.messages ?? 0))
        userMessages = max(0, Int64(point.userMessages ?? 0))
        sessions = max(0, Int64(point.sessions ?? 0))
        costCents = max(0, point.costCents ?? 0)
    }

    fileprivate mutating func add(_ sample: Bucket) {
        func sum(_ a: Int64, _ b: Int64) -> Int64 {
            let (value, overflow) = a.addingReportingOverflow(b)
            return overflow ? .max : value
        }
        tokens = sum(tokens, sample.tokens)
        messages = sum(messages, sample.messages)
        userMessages = sum(userMessages, sample.userMessages)
        sessions = sum(sessions, sample.sessions)
        costCents = sum(costCents, sample.costCents)
    }
}

extension Snapshot {
    public func trend(_ period: Period, calendar: Calendar = .current) -> [Bucket] {
        let points = periods[period.rawValue]?.daily ?? []
        if period == .day {
            let start = calendar.startOfDay(for: generatedAt)
            return points.enumerated().map { i, point in
                let time = (try? Date(point.date, strategy: .iso8601)) ?? start.addingTimeInterval(Double(i * 3600))
                return Bucket(date: time, point: point, unit: .hour)
            }
        }
        return timeline(points, days: period == .month ? 30 : period == .week ? 7 : nil, calendar: calendar)
    }

    public func activity(days: Int, calendar: Calendar = .current) -> [Bucket] {
        timeline(heatmap ?? [], days: days, calendar: calendar)
    }

    public func activity(year: Int, calendar: Calendar = .current) -> [Bucket] {
        guard (1970...3000).contains(year), let start = calendar.date(from: DateComponents(year: year, month: 1, day: 1)),
            start <= generatedAt, let last = calendar.date(from: DateComponents(year: year, month: 12, day: 31))
        else { return [] }
        let end = min(last, calendar.startOfDay(for: generatedAt))
        let count = (calendar.dateComponents([.day], from: start, to: end).day ?? 0) + 1
        let history = periods["all"]?.daily ?? []
        return timeline(history.isEmpty ? (heatmap ?? []) : history, days: count, calendar: calendar, ending: end)
    }

    private func timeline(_ points: [Point], days: Int?, calendar: Calendar, ending: Date? = nil) -> [Bucket] {
        // Daily keys are local calendar dates. Parsing them as UTC shifts the grid west of UTC.
        let end = ending ?? calendar.startOfDay(for: generatedAt)
        let samples: [Bucket] = points.compactMap { p in
            let parts = p.date.split(separator: "-").compactMap { Int($0) }
            guard parts.count == 3, (1...9999).contains(parts[0]),
                let date = calendar.date(from: DateComponents(year: parts[0], month: parts[1], day: parts[2])),
                date <= end
            else { return nil }
            return Bucket(date: date, point: p, unit: .day)
        }
        var start: Date
        var unit: Calendar.Component = .day
        if let days {
            start = calendar.date(byAdding: .day, value: 1 - max(1, min(366, days)), to: end) ?? end
        } else {
            guard let first = samples.map(\.date).min() else { return [] }
            start = first
            if (calendar.dateComponents([.day], from: first, to: end).day ?? 0) >= 62 {
                unit = (calendar.dateComponents([.month], from: first, to: end).month ?? 0) >= 48 ? .year : .month
                start = calendar.dateInterval(of: unit, for: first)?.start ?? first
            }
        }
        var totals: [Date: Bucket] = [:]
        for sample in samples where sample.date >= start {
            let key = calendar.dateInterval(of: unit, for: sample.date)?.start ?? sample.date
            totals[key, default: Bucket(date: key, tokens: 0, unit: unit)].add(sample)
        }
        var result: [Bucket] = []
        while start <= end && result.count < 366 {
            result.append(totals[start] ?? Bucket(date: start, tokens: 0, unit: unit))
            guard let next = calendar.date(byAdding: unit, value: 1, to: start) else { break }
            start = next
        }
        return result
    }
}

public enum ActivityGrid {
    public static let step: CGFloat = 13
    private static let top: CGFloat = 16

    public static func cell(slot: Int, step: CGFloat = step) -> CGRect {
        CGRect(
            x: CGFloat(slot / 7) * step, y: top + CGFloat(slot % 7) * step,
            width: step - 3, height: step - 3)
    }

    public static func index(at point: CGPoint, offset: Int, count: Int) -> Int? {
        guard point.x >= 0, point.x < 54 * step, point.y >= top, point.y < top + 7 * step else { return nil }
        let slot = Int(point.x / step) * 7 + Int((point.y - top) / step)
        let index = slot - offset
        return (0..<count).contains(index) && cell(slot: slot).contains(point) ? index : nil
    }
}
