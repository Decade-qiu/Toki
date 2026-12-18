import AppKit
import SwiftUI
import TokiCore

/// Keep native menu tracking, selection, keyboard handling and VoiceOver while
/// SwiftUI draws the same clock capsule as the Overview header.
struct PeriodPicker: NSViewRepresentable {
    @Binding var selection: Period
    let names: [String]
    let label: String

    private final class MenuControl: NSPopUpButton {
        // The host draws the entire label, including the chevron.
        override func draw(_ dirtyRect: NSRect) {}
    }

    func sizeThatFits(_ proposal: ProposedViewSize, nsView: NSPopUpButton, context: Context) -> CGSize? {
        proposal.replacingUnspecifiedDimensions(by: CGSize(width: 95, height: 25))
    }

    func makeCoordinator() -> Coordinator { Coordinator(selection: $selection) }

    func makeNSView(context: Context) -> NSPopUpButton {
        let button = MenuControl(frame: .zero, pullsDown: false)
        button.isBordered = false
        button.target = context.coordinator
        button.action = #selector(Coordinator.selectPeriod(_:))
        return button
    }

    func updateNSView(_ button: NSPopUpButton, context: Context) {
        button.setAccessibilityLabel(label)
        if button.itemTitles != names {
            button.removeAllItems()
            button.addItems(withTitles: names)
        }
        if let index = Period.allCases.firstIndex(of: selection) { button.selectItem(at: index) }
    }

    @MainActor
    final class Coordinator: NSObject {
        var selection: Binding<Period>
        init(selection: Binding<Period>) { self.selection = selection }
        @objc func selectPeriod(_ sender: NSPopUpButton) {
            guard Period.allCases.indices.contains(sender.indexOfSelectedItem) else { return }
            selection.wrappedValue = Period.allCases[sender.indexOfSelectedItem]
        }
    }
}
