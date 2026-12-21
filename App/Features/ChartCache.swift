import Foundation
import TokiCore

/// One visible series per chart. Reusing the arrays keeps date parsing and
/// calendar bucketing off the hover, focus-change and appearance paths.
@MainActor
final class ChartCache {
    struct ActivityData {
        let points: [Bucket]
        let years: [Int]
        let peak: Int64
        let active: Int
    }

    private var trend: (Date, Calendar, Period, [Bucket])?
    private var heatmap: (Date, Calendar, Int, ActivityData)?

    func trend(for snapshot: Snapshot, period: Period, calendar: Calendar = .current) -> [Bucket] {
        if let (date, cal, selection, values) = trend,
           date == snapshot.generatedAt, cal == calendar, selection == period { return values }
        let values = snapshot.trend(period, calendar: calendar)
        trend = (snapshot.generatedAt, calendar, period, values)
        return values
    }

    func activity(for snapshot: Snapshot, span: Int, calendar: Calendar = .current) -> ActivityData {
        if let (date, cal, selection, values) = heatmap,
           date == snapshot.generatedAt, cal == calendar, selection == span { return values }
        let source = snapshot.heatmap ?? []
        let years = Set((snapshot.periods["all"]?.daily ?? source).compactMap { Int($0.date.prefix(4)) })
        let points = span > 366 ? snapshot.activity(year: span, calendar: calendar)
            : snapshot.activity(days: span, calendar: calendar)
        let values = ActivityData(points: points, years: years.sorted(by: >),
            peak: max(1, source.lazy.map(\.tokens).max() ?? 0, points.lazy.map(\.tokens).max() ?? 0),
            active: points.lazy.filter { $0.tokens > 0 }.count)
        heatmap = (snapshot.generatedAt, calendar, span, values)
        return values
    }

    var isEmpty: Bool { trend == nil && heatmap == nil }

    func clear() {
        trend = nil
        heatmap = nil
    }
}
