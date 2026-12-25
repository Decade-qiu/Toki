import AppKit
import SwiftUI
import TokiCore

struct PeriodPicker: NSViewRepresentable {
    let model: AppModel
    @ObservedObject private var reports: ReportState

    init(model: AppModel) {
        self.model = model
        _reports = ObservedObject(wrappedValue: model.reports)
    }

    private final class MenuControl: NSPopUpButton {
        override func draw(_ dirtyRect: NSRect) {}
    }

    func sizeThatFits(_ proposal: ProposedViewSize, nsView: NSPopUpButton, context: Context) -> CGSize? {
        proposal.replacingUnspecifiedDimensions(by: CGSize(width: 95, height: 25))
    }

    func makeCoordinator() -> Coordinator { Coordinator(model) }

    func makeNSView(context: Context) -> NSPopUpButton {
        let button = MenuControl(frame: .zero, pullsDown: false)
        button.identifier = NSUserInterfaceItemIdentifier("usage-range")
        button.isBordered = false
        button.target = context.coordinator
        button.action = #selector(Coordinator.selectPeriod(_:))
        return button
    }

    func updateNSView(_ button: NSPopUpButton, context: Context) {
        button.setAccessibilityLabel(model.t("Usage period", "用量周期"))
        let titles = UsageRange.shortcuts.map(model.name) + [model.t("Custom", "自定义")]
        if button.itemTitles != titles {
            button.removeAllItems()
            button.addItems(withTitles: titles)
        }
        let selected = UsageRange.shortcuts.firstIndex(of: reports.range) ?? UsageRange.shortcuts.count
        button.selectItem(at: selected)
        button.setAccessibilityValue(model.periodName)
    }

    @MainActor
    final class Coordinator: NSObject {
        let model: AppModel
        init(_ model: AppModel) { self.model = model }

        var selectedIndex: Int {
            UsageRange.shortcuts.firstIndex(of: model.range) ?? UsageRange.shortcuts.count
        }

        @objc func selectPeriod(_ sender: NSPopUpButton) {
            let index = sender.indexOfSelectedItem
            if index == UsageRange.shortcuts.count {
                sender.selectItem(at: selectedIndex)
                model.editingDates = true
            } else if UsageRange.shortcuts.indices.contains(index) {
                model.selectRange(UsageRange.shortcuts[index])
            }
        }
    }
}

struct DateRangeEditor: View {
    let model: AppModel
    @ObservedObject private var reports: ReportState
    @ObservedObject private var interaction: ViewInteractionState
    @State private var start: Date
    @State private var end: Date
    let today: Date

    init(model: AppModel) {
        self.model = model
        _reports = ObservedObject(wrappedValue: model.reports)
        _interaction = ObservedObject(wrappedValue: model.interaction)
        let cal = model.calendar
        let now = model.dashboard?.snapshot.generatedAt ?? .now
        today = cal.startOfDay(for: now)
        let last = model.customDates?.resolve(at: now, calendar: cal) ?? model.window
        _start = State(initialValue: last.map { cal.startOfDay(for: $0.start) } ?? today)
        _end = State(initialValue: last.map { cal.startOfDay(for: $0.end.addingTimeInterval(-0.001)) } ?? today)
    }

    var body: some View {
        let cal = model.calendar
        let first = cal.startOfDay(for: start)
        let last = cal.startOfDay(for: end)
        let value = UsageRange.custom(LocalDay(first, calendar: cal), LocalDay(last, calendar: cal))
        let valid = first <= last && last <= today
        VStack(alignment: .leading, spacing: 12) {
            Text(model.t("Custom dates", "自定义日期")).font(.headline)
            DatePicker(model.t("Start", "开始日期"), selection: $start, in: ...today, displayedComponents: .date)
            DatePicker(model.t("End", "结束日期"), selection: $end, in: ...today, displayedComponents: .date)
            if valid {
                Text(
                    model.counted(
                        "Range days", (cal.dateComponents([.day], from: first, to: last).day ?? 0) + 1,
                        "{count} days", "共 {count} 天"))
            } else {
                Text(model.t("Check date order", "结束日期不能早于开始日期")).foregroundStyle(Color.dangerInk)
            }
            HStack {
                Spacer()
                Button(model.t("Cancel", "取消")) { interaction.editingDates = false }.keyboardShortcut(.cancelAction)
                Button(model.t("Apply", "应用")) {
                    reports.customDates = value
                    model.selectRange(value)
                    interaction.editingDates = false
                }.keyboardShortcut(.defaultAction).disabled(!valid)
            }
        }.padding(16).frame(width: 284).environment(\.calendar, cal)
    }
}
