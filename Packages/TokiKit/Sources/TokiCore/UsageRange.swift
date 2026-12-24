import Foundation

/// Civil dates survive a change in the machine's time zone.
public struct LocalDay: Hashable, Comparable, Sendable {
    public let key: String
    public init(_ date: Date, calendar: Calendar) {
        let parts = calendar.dateComponents([.year, .month, .day], from: date)
        key = String(format: "%04d-%02d-%02d", parts.year!, parts.month!, parts.day!)
    }
    public static func < (lhs: Self, rhs: Self) -> Bool { lhs.key < rhs.key }
    public func date(in calendar: Calendar) -> Date? { Self.date(key, in: calendar) }

    public static func date(_ key: String, in calendar: Calendar) -> Date? {
        let p = key.split(separator: "-").compactMap { Int($0) }
        guard p.count == 3, (1...9999).contains(p[0]), (1...12).contains(p[1]), (1...31).contains(p[2]),
            let d = calendar.date(from: DateComponents(year: p[0], month: p[1], day: p[2])),
            LocalDay(d, calendar: calendar).key == key
        else { return nil }
        return calendar.startOfDay(for: d)
    }
}

public struct ReportWindow: Hashable, Sendable {
    public let start: Date
    public let end: Date
    public let comparison: DateInterval?
    public let minutes: Int
    public let zone: String
}

public enum UsageRange: Hashable, Sendable {
    case preset(Period)
    case custom(LocalDay, LocalDay)

    public static let shortcuts = Period.allCases.map(Self.preset)

    public func resolve(at now: Date, calendar cal: Calendar) -> ReportWindow? {
        let today = cal.startOfDay(for: now)
        func offset(_ n: Int, _ date: Date) -> Date {
            cal.startOfDay(for: cal.date(byAdding: .day, value: n, to: date)!)
        }
        func window(
            _ start: Date, _ end: Date, _ prior: Date, _ priorEnd: Date,
            hourly: Bool = false
        ) -> ReportWindow {
            ReportWindow(
                start: start, end: end,
                comparison: prior < priorEnd ? DateInterval(start: prior, end: priorEnd) : nil,
                minutes: hourly ? 60 : 0, zone: cal.timeZone.identifier)
        }
        switch self {
        case .preset(.all): return nil
        case .preset(.day):
            return window(
                today, now, offset(-1, today), cal.date(byAdding: .day, value: -1, to: now)!,
                hourly: true)
        case .preset(let p):
            let n = p == .week ? 7 : 30
            let start = offset(1 - n, today)
            return window(start, now, offset(-n, start), start)
        case .custom(let first, let last):
            guard first <= last, let start = first.date(in: cal), let through = last.date(in: cal),
                through <= today
            else { return nil }
            if start == today { return UsageRange.preset(.day).resolve(at: now, calendar: cal) }
            let days = (cal.dateComponents([.day], from: start, to: through).day ?? 0) + 1
            let partial = through == today
            return window(
                start, partial ? now : offset(1, through), offset(-days, start), start,
                hourly: first == last)
        }
    }
}

extension Report {
    // Clip the first and last bucket to the requested interval. Never anchor
    // historical charts to the current snapshot's last day.
    public func series(in window: ReportWindow, calendar: Calendar) -> [Point] {
        let items = daily ?? []
        if window.minutes > 0 { return items }
        let last = calendar.startOfDay(for: window.end.addingTimeInterval(-0.001))
        var day = calendar.startOfDay(for: window.start)
        let length = calendar.dateComponents([.day], from: day, to: last).day ?? 0
        let unit: Calendar.Component = length > 1460 ? .year : length > 90 ? .month : length > 31 ? .weekOfYear : .day
        let byDate = Dictionary(items.map { ($0.date, $0) }, uniquingKeysWith: { a, _ in a })
        var result: [Point] = []
        var previous: Date?
        while day <= last {
            let key = LocalDay(day, calendar: calendar).key
            let anchor = calendar.dateInterval(of: unit, for: day)?.start ?? day
            if anchor != previous { result.append(Point(date: key, tokens: 0)) }
            previous = anchor
            if let item = byDate[key] {
                let p = result.removeLast()
                result.append(
                    Point(
                        date: p.date, tokens: p.tokens + item.tokens,
                        costCents: (p.costCents ?? 0) + (item.costCents ?? 0),
                        messages: (p.messages ?? 0) + (item.messages ?? 0),
                        userMessages: (p.userMessages ?? 0) + (item.userMessages ?? 0),
                        sessions: (p.sessions ?? 0) + (item.sessions ?? 0)))
            }
            guard let next = calendar.date(byAdding: .day, value: 1, to: day), next > day else { break }
            day = next
        }
        return result
    }
}
