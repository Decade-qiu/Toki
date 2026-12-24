import SwiftUI
import TokiCore

@MainActor
final class ActivityNavigation {
    // 372 pt minus two 12 pt insets fits 27 weeks at a 13 pt pitch.
    static let visibleWeeks = 27
    weak var overview: NSScrollView?
    weak var activity: NSScrollView?
    weak var insights: NSScrollView?
    private weak var grid: NSScrollView?
    weak var input: NSView?
    var previous: UsageRange?
    private var vertical: [Page: CGFloat] = [:]
    private var horizontal: CGFloat?
    private var focusIndex: Int?

    func startAtTop(_ page: Page) {
        vertical[page] = 0
    }

    func reset() {
        previous = nil
        vertical.removeAll()
        horizontal = nil
        focusIndex = nil
    }

    func save(_ page: Page) {
        let scroll: NSScrollView?
        switch page {
        case .overview: scroll = overview
        case .activity: scroll = activity
        case .insights: scroll = insights
        default: return
        }
        if let scroll, scroll.window != nil {
            vertical[page] = scroll.contentView.bounds.minY
        }
        guard page == .activity else { return }
        if let grid, grid.window != nil { horizontal = grid.contentView.bounds.minX }
        if let input = input as? GridInput.Input, input.window?.firstResponder === input {
            focusIndex = input.grid?.current
        } else {
            focusIndex = nil
        }
    }

    func attachPage(_ view: NSView, page: Page) {
        guard let window = view.window, let scroll = view.enclosingScrollView else { return }
        switch page {
        case .overview: overview = scroll
        case .activity: activity = scroll
        case .insights: insights = scroll
        default: return
        }
        guard let y = vertical.removeValue(forKey: page) else { return }
        window.contentView?.layoutSubtreeIfNeeded()
        let bottom = max(0, (scroll.documentView?.bounds.height ?? 0) - scroll.contentSize.height)
        scroll.contentView.scroll(to: NSPoint(x: 0, y: min(max(0, y), bottom)))
        scroll.reflectScrolledClipView(scroll.contentView)
    }

    func attach(_ view: GridInput.Input) {
        guard let window = view.window, let config = view.grid else { return }
        input = view
        grid = config.scrollable ? view.enclosingScrollView : nil
        if let focusIndex {
            self.focusIndex = nil
            window.makeFirstResponder(view)
            config.focus(focusIndex)
        }
        // Only default to the latest week if there is no saved position.
        defer { horizontal = nil }
        guard let grid, let document = grid.documentView else { return }
        window.contentView?.layoutSubtreeIfNeeded()
        let end = max(0, document.bounds.width - grid.contentSize.width)
        let x = horizontal ?? (config.span == 365 ? end : 0)
        grid.contentView.scroll(to: NSPoint(x: min(max(0, x), end), y: 0))
        grid.reflectScrolledClipView(grid.contentView)
    }
}

// Attach only once the report has content so a loading placeholder cannot
// consume a saved offset before the full document has been laid out.
struct DashboardScrollAnchor: NSViewRepresentable {
    let navigation: ActivityNavigation
    let page: Page

    final class AnchorView: NSView {
        var anchor: DashboardScrollAnchor?

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            guard window != nil else { return }
            DispatchQueue.main.async { [weak self] in
                guard let self, let anchor else { return }
                anchor.navigation.attachPage(self, page: anchor.page)
            }
        }
    }

    func makeNSView(context: Context) -> AnchorView { AnchorView() }
    func updateNSView(_ view: AnchorView, context: Context) { view.anchor = self }
}

/// The hosting app supports macOS 13, before SwiftUI's scrollPosition APIs.
struct GridInput: NSViewRepresentable {
    enum Layout {
        case calendar(ActivityNavigation, span: Int, offset: Int)
        case rhythm(start: Int)
    }
    let layout: Layout
    var span: Int {
        if case .calendar(_, let span, _) = layout { return span }
        return 0
    }
    var offset: Int {
        if case .calendar(_, _, let offset) = layout { return offset }
        return 0
    }
    var initialIndex: Int {
        if case .rhythm(let start) = layout { return start }
        return count - 1
    }
    let count: Int
    var scrollable: Bool { count + offset > ActivityNavigation.visibleWeeks * 7 }
    let current: Int?
    let hovered: Int?
    let label: String
    let hover: (Int?) -> Void
    let focus: (Int?) -> Void
    let choose: (Int) -> Void

    func makeNSView(context: Context) -> Input { Input() }
    func updateNSView(_ view: Input, context: Context) {
        let previous = view.grid
        let needsLayout = previous.map { $0.span != span || $0.scrollable != scrollable } ?? false
        view.grid = self
        if previous?.hovered != hovered || previous?.span != span || previous?.count != count {
            view.syncHover(hovered)
        }
        view.setAccessibilityElement(true)
        view.setAccessibilityRole(.slider)
        view.setAccessibilityLabel(label)
        view.setAccessibilityValueDescription(label)
        if needsLayout { view.attachAfterLayout() }
    }

    final class Input: NSView {
        var grid: GridInput?
        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            if window != nil { attachAfterLayout() }
        }

        func attachAfterLayout() {
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                if case .calendar(let navigation, _, _) = grid?.layout { navigation.attach(self) }
            }
        }

        override var isFlipped: Bool { true }
        override var acceptsFirstResponder: Bool { true }
        override var canBecomeKeyView: Bool { true }
        override func becomeFirstResponder() -> Bool {
            guard super.becomeFirstResponder() else { return false }
            if NSApp.currentEvent?.type != .leftMouseDown, let grid, grid.count > 0 {
                grid.focus(grid.current ?? grid.initialIndex)
            }
            return true
        }
        override func resignFirstResponder() -> Bool {
            grid?.focus(nil)
            return super.resignFirstResponder()
        }

        private var tracking: NSTrackingArea?
        private var lastHoverIndex: Int?

        func syncHover(_ value: Int?) {
            lastHoverIndex = value
        }

        override func updateTrackingAreas() {
            super.updateTrackingAreas()
            if let tracking { removeTrackingArea(tracking) }
            let area = NSTrackingArea(
                rect: .zero,
                options: [
                    .activeAlways, .inVisibleRect, .mouseMoved,
                    .mouseEnteredAndExited,
                ], owner: self)
            addTrackingArea(area)
            tracking = area
        }

        private func index(for event: NSEvent) -> Int? {
            guard let grid else { return nil }
            let point = convert(event.locationInWindow, from: nil)
            if case .rhythm = grid.layout {
                guard bounds.contains(point), bounds.width > 0, bounds.height > 0 else { return nil }
                let width = bounds.width / 24
                let height = bounds.height / 7
                let x = Int(point.x / width)
                let y = Int(point.y / height)
                guard (0..<24).contains(x), (0..<7).contains(y),
                    CGRect(x: CGFloat(x) * width, y: CGFloat(y) * height, width: width, height: height)
                        .insetBy(dx: 1.2, dy: 1.2).contains(point)
                else { return nil }
                return y * 24 + x
            }
            return ActivityGrid.index(at: point, offset: grid.offset, count: grid.count)
        }

        override func mouseEntered(with event: NSEvent) { mouseMoved(with: event) }
        override func mouseMoved(with event: NSEvent) {
            let next = index(for: event)
            guard next != lastHoverIndex else { return }
            lastHoverIndex = next
            grid?.hover(next)
        }
        override func mouseExited(with event: NSEvent) {
            guard lastHoverIndex != nil else { return }
            lastHoverIndex = nil
            grid?.hover(nil)
        }
        override func mouseDown(with event: NSEvent) {
            grid?.focus(nil)
            if let index = index(for: event) { grid?.choose(index) }
        }
        override func mouseDragged(with event: NSEvent) {
            if case .rhythm = grid?.layout { mouseMoved(with: event) } else { super.mouseDragged(with: event) }
        }

        private func move(_ change: Int) {
            guard let grid, grid.count > 0 else { return }
            let index = max(0, min((grid.current ?? grid.initialIndex) + change, grid.count - 1))
            grid.focus(index)
            if case .rhythm = grid.layout { return }
            let slot = index + grid.offset
            scrollToVisible(ActivityGrid.cell(slot: slot).insetBy(dx: -1, dy: -1))
        }

        override func accessibilityPerformIncrement() -> Bool {
            move(1)
            return true
        }
        override func accessibilityPerformDecrement() -> Bool {
            move(-1)
            return true
        }
        override func accessibilityPerformPress() -> Bool {
            guard let grid, let i = grid.current else { return false }
            grid.choose(i)
            return true
        }

        override func keyDown(with event: NSEvent) {
            guard let grid, event.modifierFlags.intersection([.command, .option, .control]).isEmpty else {
                super.keyDown(with: event)
                return
            }
            if case .rhythm = grid.layout {
                let index = grid.current ?? grid.initialIndex
                switch event.keyCode {
                case 123:
                    if index % 24 > 0 { move(-1) }
                    return
                case 124:
                    if index % 24 < 23 { move(1) }
                    return
                case 125:
                    if index < 144 { move(24) }
                    return
                case 126:
                    if index >= 24 { move(-24) }
                    return
                default: break
                }
            }
            switch event.keyCode {
            case 123: move(-7)
            case 124: move(7)
            case 125: move(1)
            case 126: move(-1)
            case 36, 76, 49:
                if let index = grid.current { grid.choose(index) }
            case 53: window?.cancelOperation(nil)
            case 48:
                if event.modifierFlags.contains(.shift) { window?.selectPreviousKeyView(self) } else { window?.selectNextKeyView(self) }
            default: super.keyDown(with: event)
            }
        }
    }
}
