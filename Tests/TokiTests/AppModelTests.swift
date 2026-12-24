import TokiCore
import TokiData
import XCTest

@testable import Toki

@MainActor
final class AppModelTests: XCTestCase {
    private struct StubSource: DashboardSource {
        let result: Result<Dashboard, Error>
        func load() async throws -> Dashboard { try result.get() }
    }

    private func makeModel(sample: Bool = true, source: any DashboardSource = StubSource(result: .success(Dashboard.sample()))) -> AppModel {
        let suiteName = "TokiTests.AppModel.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suiteName)!
        defaults.removePersistentDomain(forName: suiteName)
        addTeardownBlock { defaults.removePersistentDomain(forName: suiteName) }
        return AppModel(source: source, defaults: defaults, persist: false, sample: sample)
    }

    func testRangeSelectionAndShortcutStepping() {
        let model = makeModel()
        XCTAssertEqual(model.page, .overview)
        XCTAssertEqual(model.range, .preset(.month))

        model.step(by: 1)
        XCTAssertEqual(model.range, .preset(.all))

        model.step(by: 1)
        XCTAssertEqual(model.range, .preset(.day))

        model.step(by: -1)
        XCTAssertEqual(model.range, .preset(.all))

        // Non-usage pages ignore range stepping shortcuts.
        model.navigate(.settings)
        model.step(by: 1)
        XCTAssertEqual(model.range, .preset(.all))
    }

    func testDailyInsightsRestoresPreviousRangeUnlessUserSelectsAnother() throws {
        let model = makeModel()
        let day = LocalDay(try Date("2026-05-12T12:00:00Z", strategy: .iso8601), calendar: model.calendar)

        model.selectRange(.preset(.week))
        model.navigate(.activity)
        model.inspect(day)

        XCTAssertEqual(model.page, .insights)
        XCTAssertEqual(model.range, .custom(day, day))
        XCTAssertEqual(model.activityNavigation.previous, .preset(.week))

        // Leaving Insights back to Activity restores the prior range.
        model.navigate(.activity)
        XCTAssertEqual(model.page, .activity)
        XCTAssertEqual(model.range, .preset(.week))
        XCTAssertNil(model.activityNavigation.previous)

        // Picking a new range explicitly while in Daily insights clears the saved return range.
        model.inspect(day)
        model.selectRange(.preset(.all))
        XCTAssertNil(model.activityNavigation.previous)
        model.navigate(.activity)
        XCTAssertEqual(model.range, .preset(.all))
    }

    func testSettingsSectionBackNavigationAndHistoryStack() {
        let model = makeModel()
        model.navigate(.activity)
        model.navigate(.settings)
        model.settingsSection = .providers

        XCTAssertEqual(model.page, .settings)
        XCTAssertEqual(model.settingsSection, .providers)

        // First back() exits the nested settings subsection.
        model.back()
        XCTAssertEqual(model.page, .settings)
        XCTAssertNil(model.settingsSection)

        // Second back() returns to the previous page (.activity).
        model.back()
        XCTAssertEqual(model.page, .activity)
    }

    func testPreferencesChangeValidatesShortcutAndUpdatesCalendar() {
        let model = makeModel()
        model.registerShortcut = { key in key != "BadShortcut" }

        model.change {
            $0.popoverHotkeyEnabled = true
            $0.popoverHotkey = "BadShortcut"
        }
        XCTAssertNotNil(model.settingsError)
        XCTAssertNotEqual(model.settings.popoverHotkey, "BadShortcut")

        model.change {
            $0.popoverHotkeyEnabled = true
            $0.popoverHotkey = "Cmd+Shift+K"
            $0.firstWeekday = 2
        }
        XCTAssertNil(model.settingsError)
        XCTAssertEqual(model.settings.popoverHotkey, "Cmd+Shift+K")
        XCTAssertEqual(model.calendar.firstWeekday, 2)
    }

    func testReloadSwitchesSampleAndResetsTransientState() async {
        let model = makeModel(sample: true)
        model.reload()
        for _ in 0..<40 where model.dashboard == nil {
            try? await Task.sleep(for: .milliseconds(10))
        }
        XCTAssertNotNil(model.dashboard)

        model.expanded.insert("codex")
        model.modelMetric = .cost
        model.reload(useSample: false)
        for _ in 0..<40 where model.dashboard == nil && model.failure == nil {
            try? await Task.sleep(for: .milliseconds(10))
        }

        XCTAssertFalse(model.sample)
        XCTAssertTrue(model.expanded.isEmpty)
        XCTAssertEqual(model.modelMetric, .tokens)
        XCTAssertNotNil(model.dashboard)
    }
}
