import Foundation
import Testing

@testable import TokiCore

@Test func rhythmOrderCoverageAndPeak() throws {
    var report = try #require(Dashboard.sample().snapshot.periods["week"])
    report.activityHours = nil
    func rhythm(_ cost: Bool = false, partial: Bool = false) -> CodingRhythm? {
        CodingRhythm(report.activityHours, firstWeekday: 2, metric: cost ? .cost : .tokens, average: false, partial: partial)
    }
    #expect(rhythm() == nil)
    report.activityHours = []
    #expect(rhythm() == nil)
    var cells = Array(repeating: ActivityHour(), count: 168)
    cells[0] = ActivityHour(tokens: 100, costCents: 4, days: 3, coveredDays: 2, activeDays: 1)
    cells[24] = ActivityHour(tokens: 10, costCents: 6, days: 2, coveredDays: 2, activeDays: 2)
    cells[25] = ActivityHour(days: 1, coveredDays: 1)
    cells[26] = ActivityHour(days: 1)
    report.activityHours = cells
    let value = try #require(rhythm())
    #expect(value.peakIndex == 144)
    #expect(rhythm(true)?.peakIndex == 0)
    #expect(value.hours[144].coverage == .partial)
    #expect(value.hours[1].coverage == .recorded)
    #expect(value.hours[2].coverage == .unknown)
    #expect(value.hours[3].coverage == .outside)
    #expect(rhythm(partial: true)?.hours[1].coverage == .unknown)
    #expect(value.level(at: 144) == 4)
    #expect(value.level(at: 0) == 2)
    #expect(value.level(at: 1) == 0)
}

@Test func sampleRhythmTotals() throws {
    for report in Dashboard.sample().snapshot.periods.values {
        let cells = try #require(report.activityHours)
        #expect(cells.count == 168)
        #expect(cells.reduce(0) { $0 + $1.tokens } == report.totals.total)
        #expect(cells.reduce(0) { $0 + $1.costCents } == report.totals.costCents)
    }
}

@Test func averagesAndRecurringHours() throws {
    var hours = Array(repeating: ActivityHour(), count: 168)
    hours[3] = ActivityHour(tokens: 90, days: 5, coveredDays: 4, activeDays: 3)
    hours[36] = ActivityHour(tokens: 60, days: 4, coveredDays: 2, activeDays: 1)
    hours[150] = ActivityHour(tokens: 10, days: 5, coveredDays: 5, activeDays: 2)
    let totals = try #require(CodingRhythm(hours, firstWeekday: 2, metric: .tokens, average: false, partial: false))
    #expect(totals.peakIndex == 147)
    #expect(totals.busiestDay == 6)
    #expect(totals.busiestHour == 3)
    #expect(totals.weekendShare == 100.0 / 160)
    let mean = try #require(CodingRhythm(hours, firstWeekday: 2, metric: .tokens, average: true, partial: false))
    #expect(mean.values[147] == 22.5)
    #expect(mean.peakIndex == 12)
    #expect(mean.busiestDay == 0)
    #expect(mean.regularIndex == 147)
    #expect(mean.weekendShare == totals.weekendShare)
    #expect(mean.busiestHour == 12)
}

@Test func topDayAndHourAreIndependentOfPeak() throws {
    var hours = Array(repeating: ActivityHour(days: 2, coveredDays: 2), count: 168)
    // Sunday has the highest total, Monday has the highest individual cell,
    // and the two smaller 10:00 observations win across all days.
    hours[9].tokens = 60
    hours[10].tokens = 60
    hours[24 + 14].tokens = 90
    hours[48 + 10].tokens = 50
    let rhythm = try #require(CodingRhythm(hours, firstWeekday: 1, metric: .tokens, average: false, partial: false))
    #expect(rhythm.peakIndex == 24 + 14)
    #expect(rhythm.busiestDay == 0)
    #expect(rhythm.busiestHour == 10)
}
