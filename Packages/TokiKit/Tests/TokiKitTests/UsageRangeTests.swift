import CoreGraphics
import Foundation
import Testing

@testable import TokiCore

@Test func calendarBoundariesAndComparisons() throws {
    var cal = Calendar(identifier: .gregorian)
    cal.timeZone = TimeZone(identifier: "America/Los_Angeles")!
    func date(_ key: String) -> Date { LocalDay.date(key, in: cal)! }
    func resolved(_ range: UsageRange, _ key: String) throws -> ReportWindow {
        try #require(range.resolve(at: date(key).addingTimeInterval(3600), calendar: cal))
    }
    #expect(UsageRange.shortcuts == [.preset(.day), .preset(.week), .preset(.month), .preset(.all)])
    #expect(try resolved(.preset(.week), "2026-01-01").start == date("2025-12-26"))
    for (key, hours) in [("2026-03-08", 23), ("2026-11-01", 25)] {
        let day = LocalDay(date(key), calendar: cal)
        let w = try resolved(.custom(day, day), "2026-12-15")
        #expect(w.minutes == 60)
        #expect(w.end.timeIntervalSince(w.start) == Double(hours * 3600))
    }
    let first = LocalDay(date("2024-02-28"), calendar: cal)
    let last = LocalDay(date("2024-02-29"), calendar: cal)
    let w = try resolved(.custom(first, last), "2024-03-15")
    #expect(w.end == date("2024-03-01"))
    #expect(w.comparison?.start == date("2024-02-26"))
    #expect(UsageRange.custom(last, first).resolve(at: Date(), calendar: cal) == nil)
    #expect(try resolved(.custom(last, last), "2024-03-01").end == date("2024-03-01"))
    #expect(try resolved(.custom(last, last), "2024-02-29") == resolved(.preset(.day), "2024-02-29"))
    #expect(UsageRange.custom(last, last).resolve(at: date("2024-02-28"), calendar: cal) == nil)
    cal.timeZone = TimeZone(identifier: "Asia/Tokyo")!
    #expect(first.date(in: cal) == date("2024-02-28"))
}

@Test func customRangeGroupsPromptsSeparatelyFromMessages() throws {
    var cal = Calendar(identifier: .gregorian)
    cal.timeZone = .gmt
    let now = try Date("2026-06-01T12:00:00Z", strategy: .iso8601)
    let first = LocalDay(try Date("2026-01-01T00:00:00Z", strategy: .iso8601), calendar: cal)
    let window = try #require(UsageRange.custom(first, LocalDay(now, calendar: cal)).resolve(at: now, calendar: cal))
    let points = [
        Point(date: "2026-01-03", tokens: 0, messages: 8, userMessages: 3),
        Point(date: "2026-01-10", tokens: 0, messages: 9, userMessages: 2),
        Point(date: "2026-03-02", tokens: 0, messages: 4, userMessages: 1),
    ]
    let report = Dashboard.sampleReport(window, days: points, calendar: cal, now: now)
    let bars = report.series(in: window, calendar: cal)
    #expect(bars.map { $0.userMessages ?? 0 } == [5, 0, 1, 0, 0, 0])
    #expect(report.userMessages == 6)
    #expect(report.messages == 21)
}

@Test func activityGridRejectsGapsAndPadding() {
    #expect(ActivityGrid.index(at: CGPoint(x: 2, y: 16), offset: 1, count: 7) == nil)
    #expect(ActivityGrid.index(at: CGPoint(x: 2, y: 30), offset: 1, count: 7) == 0)
    #expect(ActivityGrid.index(at: CGPoint(x: 11, y: 30), offset: 1, count: 7) == nil)
    #expect(ActivityGrid.index(at: CGPoint(x: 14, y: 18), offset: 1, count: 7) == 6)
    #expect(ActivityGrid.index(at: CGPoint(x: 14, y: 32), offset: 1, count: 7) == nil)
}

@Test func activityGridMatchesCalendarCells() {
    for offset in 0...6 {
        for index in 0..<366 {
            let cell = ActivityGrid.cell(slot: index + offset)
            let center = CGPoint(x: cell.midX, y: cell.midY)
            #expect(ActivityGrid.index(at: center, offset: offset, count: 366) == index)
        }
    }
}
