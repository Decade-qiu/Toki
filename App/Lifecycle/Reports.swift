import SwiftUI
import TokiCore
import TokiData

extension AppModel {
    var calendar: Calendar {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = .current
        let first = settings.firstWeekday ?? 0
        cal.firstWeekday = (1...7).contains(first) ? first : Calendar.current.firstWeekday
        return cal
    }

    var window: ReportWindow? {
        guard let snapshot = dashboard?.snapshot else { return nil }
        return range.resolve(at: snapshot.generatedAt, calendar: calendar)
    }

    var periodName: String { name(range) }
    func name(_ value: UsageRange) -> String {
        switch value {
        case .preset(.day): t("Today", "今日")
        case .preset(.week): t("7 Days", "近 7 天")
        case .preset(.month): t("30 Days", "近 30 天")
        case .preset(.all): t("All Time", "全部")
        case let .custom(start, end):
            start == end ? String(start.key.suffix(5)) : t("Custom", "自定义")
        }
    }

    func loadReport() {
        reportTask?.cancel()
        reportCalendar = calendar
        reportFailed = false
        guard let snapshot = dashboard?.snapshot else { report = nil; return }
        if let p = shortcut(in: snapshot), let result = snapshot.periods[p.rawValue] {
            install(result)
            return
        }
        guard let w = window, w.end > w.start else { report = nil; reportFailed = true; return }
        if let cached = reportCache.first(where: { $0.0 == w }) {
            install(cached.1)
            return
        }
        if sample {
            install(Dashboard.sampleReport(w, days: snapshot.heatmap ?? [], calendar: calendar, now: snapshot.generatedAt))
            return
        }
        report = nil
        reportTask = Task { [weak self] in
            do {
                try await Task.sleep(for: .milliseconds(90))
                let result = try await Collector.bundled.report(w)
                guard !Task.isCancelled, let self else { return }
                reportCache.insert((w, result), at: 0)
                if reportCache.count > 12 { reportCache.removeLast() }
                install(result)
            } catch {
                if !Task.isCancelled { self?.reportFailed = true }
            }
        }
    }

    private func shortcut(in snapshot: Snapshot) -> Period? {
        if case .preset(let p) = range { return p }
        // A click on today's cell must agree with the cached Today report.
        if case .custom(let first, let last) = range, first == last,
           first == LocalDay(snapshot.generatedAt, calendar: calendar) { return .day }
        return nil
    }

    private func install(_ result: Report) {
        guard let snapshot = dashboard?.snapshot else { return }
        let cal = calendar
        if let w = window {
            series = result.series(in: w, calendar: cal)
            bars = series.compactMap { point in
                if let date = LocalDay.date(point.date, in: cal) {
                    return Bucket(date: date, tokens: point.tokens, unit: .day)
                }
                guard let date = (try? Date(point.date, strategy: .iso8601)) ?? (try? Date(point.date, strategy: .iso8601.time(includingFractionalSeconds: true))) else { return nil }
                return Bucket(date: date, tokens: point.tokens, unit: .hour)
            }
        } else {
            series = result.daily ?? []
            bars = charts.trend(for: snapshot, period: .all, calendar: cal)
        }
        report = result
    }

    var historyStart: Date? {
        guard let key = dashboard?.snapshot.historyFrom else { return nil }
        return LocalDay.date(key, in: calendar)
    }

    var canCompare: Bool {
        guard let comparison = window?.comparison, let historyStart else { return false }
        return historyStart <= comparison.start && collection != .partial
    }
}
