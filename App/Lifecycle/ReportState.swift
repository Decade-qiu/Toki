import Foundation
import SwiftUI
import TokiCore
import TokiData

/// Date range, report cache and Rhythm filter state. Isolated from `AppModel`
/// so report reloads do not invalidate views that only need application chrome.
@MainActor
final class ReportState: ObservableObject {
    @Published var range: UsageRange = .preset(.month) {
        didSet { if range != oldValue { onRangeChange?() } }
    }
    @Published var report: Report?
    @Published var reportFailed = false
    @Published var rhythmFilter = RhythmFilter() {
        didSet { if rhythmFilter != oldValue { onRhythmFilterChange?() } }
    }
    @Published var filteredHours: [ActivityHour]?
    @Published var rhythmFailed = false
    var customDates: UsageRange?
    var reportCalendar: Calendar?
    var reportTask: Task<Void, Never>?
    var reportCache: [(ReportWindow, Report)] = []
    var bars: [Bucket] = []
    var rhythmTask: Task<Void, Never>?
    var onRangeChange: (() -> Void)?
    var onRhythmFilterChange: (() -> Void)?

    func cancelTasks() {
        reportTask?.cancel()
        rhythmTask?.cancel()
    }

    func reset() {
        cancelTasks()
        reportCache.removeAll()
        range = .preset(.month)
        rhythmFilter = RhythmFilter()
    }
}
