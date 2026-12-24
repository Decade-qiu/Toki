import CoreGraphics
import Foundation
import TokiCore

/// One visible series per chart. Reusing the arrays keeps date parsing and
/// calendar bucketing off the hover, focus-change and appearance paths.
@MainActor
final class ChartCache {
    struct ActivityData {
        let id: UUID
        let points: [Bucket]
        let years: [Int]
        let peak: Int64
        let peakIndex: Int?
        let active: Int
        let details: [Date: Point]
        let coverage: Date?
    }

    struct CachedRhythm {
        let id: UUID
        let data: CodingRhythm
    }

    struct TrendDisplay {
        let values: [Int64]
        let peak: Int?
        let top: CGFloat
        let stamps: [String]
        let labels: [String?]
        let accessibilityLabels: [String]
    }

    private struct RhythmKey: Equatable {
        let hours: [ActivityHour]?
        let firstWeekday: Int
        let metric: RhythmMetric
        let average: Bool
        let partial: Bool
    }

    private struct TrendDisplayKey: Equatable {
        let bars: [Bucket]
        let metric: AgentMetric
        let range: UsageRange
        let language: String
        let timeZoneID: String
    }

    private var trend: (Date, Calendar, Period, [Bucket])?
    private var heatmap: (Date, Calendar, Int, ActivityData)?
    private var rhythmEntry: (RhythmKey, CachedRhythm?)?
    private var trendDisplayEntry: (TrendDisplayKey, TrendDisplay)?

    func trend(for snapshot: Snapshot, period: Period, calendar: Calendar = .current) -> [Bucket] {
        if let (date, cal, selection, values) = trend,
            date == snapshot.generatedAt, cal == calendar, selection == period
        {
            return values
        }
        let values = snapshot.trend(period, calendar: calendar)
        trend = (snapshot.generatedAt, calendar, period, values)
        return values
    }

    func activity(for snapshot: Snapshot, span: Int, calendar: Calendar = .current) -> ActivityData {
        if let (date, cal, selection, values) = heatmap,
            date == snapshot.generatedAt, cal == calendar, selection == span
        {
            return values
        }
        let source = snapshot.heatmap ?? []
        let years = Set((snapshot.periods["all"]?.daily ?? source).compactMap { Int($0.date.prefix(4)) })
        let points =
            span > 366
            ? snapshot.activity(year: span, calendar: calendar)
            : snapshot.activity(days: span, calendar: calendar)
        var details: [Date: Point] = [:]
        let history = span > 366 ? snapshot.periods["all"]?.daily ?? source : source
        for p in history {
            if let date = LocalDay.date(p.date, in: calendar) { details[date] = p }
        }
        var best: Int?
        var active = 0
        for i in points.indices {
            let day = points[i]
            let isActive = day.tokens > 0 || (details[day.date]?.sessions ?? 0) > 0
            guard isActive else { continue }
            active += 1
            if let current = best {
                if day.tokens >= points[current].tokens { best = i }
            } else {
                best = i
            }
        }
        let values = ActivityData(
            id: UUID(),
            points: points,
            years: years.sorted(by: >),
            peak: max(1, source.lazy.map(\.tokens).max() ?? 0, points.lazy.map(\.tokens).max() ?? 0),
            peakIndex: best,
            active: active,
            details: details,
            coverage: snapshot.historyFrom.flatMap { LocalDay.date($0, in: calendar) }
        )
        heatmap = (snapshot.generatedAt, calendar, span, values)
        return values
    }

    func rhythm(
        hours: [ActivityHour]?,
        firstWeekday: Int,
        metric: RhythmMetric,
        average: Bool,
        partial: Bool
    ) -> CachedRhythm? {
        let key = RhythmKey(hours: hours, firstWeekday: firstWeekday, metric: metric, average: average, partial: partial)
        if let (cachedKey, cachedValue) = rhythmEntry, cachedKey == key {
            return cachedValue
        }
        let built = CodingRhythm(hours, firstWeekday: firstWeekday, metric: metric, average: average, partial: partial)
            .map { CachedRhythm(id: UUID(), data: $0) }
        rhythmEntry = (key, built)
        return built
    }

    func trendDisplay(
        bars: [Bucket],
        metric: AgentMetric,
        range: UsageRange,
        language: String,
        calendar: Calendar = .current
    ) -> TrendDisplay {
        let key = TrendDisplayKey(
            bars: bars,
            metric: metric,
            range: range,
            language: language,
            timeZoneID: calendar.timeZone.identifier
        )
        if let (cachedKey, cachedValue) = trendDisplayEntry, cachedKey == key {
            return cachedValue
        }
        let count = bars.count
        let locale = Locale(identifier: language)
        var values = [Int64]()
        values.reserveCapacity(count)
        var stamps = [String]()
        stamps.reserveCapacity(count)
        var labels = [String?]()
        labels.reserveCapacity(count)
        var accessibilityLabels = [String]()
        accessibilityLabels.reserveCapacity(count)
        var peak: Int?

        for (index, item) in bars.enumerated() {
            let value = metric.value(in: item)
            values.append(value)
            if let currentPeak = peak {
                if values[currentPeak] < value { peak = index }
            } else {
                peak = index
            }

            let date = item.date
            let parts = calendar.dateComponents([.year, .month, .day, .hour, .minute], from: date)
            let dayKey = String(format: "%04d-%02d-%02d", parts.year ?? 0, parts.month ?? 0, parts.day ?? 0)
            let stamp: String
            switch item.unit {
            case .hour:
                stamp = dayKey + String(format: " %02d:%02d", parts.hour ?? 0, parts.minute ?? 0)
            case .year:
                stamp = String(dayKey.prefix(4))
            case .month:
                stamp = String(dayKey.prefix(7))
            default:
                stamp = dayKey
            }
            stamps.append(stamp)
            accessibilityLabels.append(stamp + " · " + metric.format.display(value, exact: true))

            let label: String?
            switch range {
            case _ where item.unit == .hour:
                if index % max(1, (count + 5) / 6) == 0 {
                    label = String(format: "%02d:%02d", parts.hour ?? 0, parts.minute ?? 0)
                } else {
                    label = nil
                }
            case .preset(.week):
                label = date.formatted(.dateTime.weekday(.abbreviated).locale(locale))
            case .preset(.month):
                if index % 6 == 0 || index == count - 1 {
                    let day = parts.day ?? 0
                    if index == 0 || index == count - 1 || day == 1 {
                        let month = date.formatted(.dateTime.month(.abbreviated).locale(locale))
                        label = "\(month)\n\(day)"
                    } else {
                        label = "\(day)"
                    }
                } else {
                    label = nil
                }
            default:
                let gap = max(1, Int(ceil(Double(count) / 6)))
                if index == count - 1 || (index % gap == 0 && count - 1 - index >= gap) {
                    if item.unit == .year {
                        label = stamp
                    } else {
                        let month = date.formatted(.dateTime.month(.abbreviated).locale(locale))
                        if item.unit == .month {
                            label = count > 12 ? "\(month)\n\(parts.year ?? 0)" : month
                        } else {
                            label = "\(month)\n\(parts.day ?? 0)"
                        }
                    }
                } else {
                    label = nil
                }
            }
            labels.append(label)
        }

        let top = CGFloat(max(1, peak.map { values[$0] } ?? 0))
        let display = TrendDisplay(
            values: values,
            peak: peak,
            top: top,
            stamps: stamps,
            labels: labels,
            accessibilityLabels: accessibilityLabels
        )
        trendDisplayEntry = (key, display)
        return display
    }

    var isEmpty: Bool {
        trend == nil && heatmap == nil && rhythmEntry == nil && trendDisplayEntry == nil
    }

    func clear() {
        trend = nil
        heatmap = nil
        rhythmEntry = nil
        trendDisplayEntry = nil
    }
}
