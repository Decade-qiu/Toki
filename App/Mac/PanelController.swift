import AppKit
import SwiftUI
import TokiProxy

private final class OverviewPanel: NSPanel {
    override var canBecomeKey: Bool { true }
    var onDismiss: (() -> Void)?
    var onStep: ((Int) -> Void)?
    override func cancelOperation(_ sender: Any?) { onDismiss?() }

    override func keyDown(with event: NSEvent) {
        switch event.keyCode {
        case 53: onDismiss?()
        case 123: onStep?(-1)
        case 124: onStep?(1)
        default: super.keyDown(with: event)
        }
    }
}

@MainActor
final class PanelController: NSObject, NSWindowDelegate {
    static let size = NSSize(width: 372, height: 580)
    private let model: AppModel
    private weak var anchor: NSStatusBarButton?
    private var panel: NSPanel?
    private var pinned = false
    private var glassBackground = false
    private var monitor: Any?
    private var focusTask: Task<Void, Never>?
    private var prewarmTask: Task<Void, Never>?
    private var didSchedulePrewarm = false
    private var underPressure = false
    private var memoryPressure: DispatchSourceMemoryPressure?
    var isVisible: Bool { panel?.isVisible == true }

    init(model: AppModel, anchor: NSStatusBarButton) {
        self.model = model
        self.anchor = anchor
        super.init()
        let source = DispatchSource.makeMemoryPressureSource(eventMask: [.normal, .warning, .critical], queue: .main)
        source.setEventHandler { [weak self] in
            MainActor.assumeIsolated {
                guard let self else { return }
                self.setMemoryPressure(self.memoryPressure?.data.contains(.normal) == false)
            }
        }
        source.resume()
        memoryPressure = source
    }

    // Layout once, outside the launch and click paths. Never order the window
    // on screen, register monitors or start the proxy while preparing it.
    func prepareIfNeeded() {
        guard !underPressure, !didSchedulePrewarm, model.dashboard != nil else { return }
        didSchedulePrewarm = true
        prewarmTask = Task { [weak self] in
            do { try await Task.sleep(for: .milliseconds(350)) } catch { return }
            guard let self, panel == nil, model.page == .overview else { return }
            let window = makePanel()
            panel = window
            position()
            window.contentView?.layoutSubtreeIfNeeded()
        }
    }

    private func makePanel() -> NSPanel {
        let window = OverviewPanel(
            contentRect: NSRect(origin: .zero, size: Self.size),
            styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
        window.onDismiss = { [weak self] in
            guard let self else { return }
            if model.page == .proxy || model.page == .settings {
                model.back()
            } else if model.page == .insights && model.activityNavigation.previous != nil {
                model.navigate(.activity)
            } else if model.page == .activity && model.selectedDay != nil {
                model.selectedDay = nil
            } else {
                hide()
            }
        }
        window.onStep = { [weak model] in model?.step(by: $0) }
        window.title = AppModel.name
        window.isReleasedWhenClosed = false
        window.animationBehavior = .none
        window.becomesKeyOnlyIfNeeded = true
        window.isOpaque = false
        window.backgroundColor = .clear
        window.hasShadow = true
        window.level = .statusBar
        window.hidesOnDeactivate = false
        window.collectionBehavior = [.moveToActiveSpace, .fullScreenAuxiliary, .transient]
        let host = NSHostingView(rootView: DashboardView(model: model))
        host.sizingOptions = []
        host.wantsLayer = true
        host.layer?.cornerRadius = 17
        host.layer?.cornerCurve = .continuous
        host.layer?.masksToBounds = true
        window.contentView = host
        window.initialFirstResponder = host
        window.delegate = self
        glassBackground = model.glassBackground
        return window
    }

    func show() {
        prewarmTask?.cancel()
        let window = panel ?? makePanel()
        panel = window
        position()
        model.setPanelVisible(true)
        if model.page == .proxy && model.live { model.proxy.resume() }
        window.orderFrontRegardless()
        // A nonactivating panel can present before AppKit negotiates key
        // status with the foreground app. Submit the live view first.
        window.displayIfNeeded()
        CATransaction.flush()
        focusTask?.cancel()
        focusTask = Task { @MainActor [weak self, weak window] in
            guard !Task.isCancelled, let self, let window, self.panel === window,
                window.isVisible
            else { return }
            if !window.isKeyWindow { window.makeKey() }
        }
        if monitor == nil && !pinned {
            monitor = NSEvent.addGlobalMonitorForEvents(matching: [.leftMouseDown, .rightMouseDown, .otherMouseDown]) {
                [weak self] _ in
                MainActor.assumeIsolated { self?.globalMouseDown(at: NSEvent.mouseLocation) }
            }
        }
    }

    // macOS can deliver a status item press to the global monitor before the
    // button's mouse-up action. Only the button should toggle the panel.
    func globalMouseDown(at point: NSPoint) {
        guard !pinned, !isStatusItem(at: point) else { return }
        hide()
    }

    private func isStatusItem(at point: NSPoint) -> Bool {
        anchor?.window?.frame.contains(point) == true
    }

    func syncMode() {
        if glassBackground != model.glassBackground {
            glassBackground = model.glassBackground
            panel?.invalidateShadow()
        }
        if pinned != model.pinned {
            pinned = model.pinned
            if let monitor { NSEvent.removeMonitor(monitor) }
            monitor = nil
            if pinned || isVisible { show() }
        } else if isVisible && !pinned {
            position()
        }
    }

    func position() {
        guard let panel else { return }
        if panel.isMovableByWindowBackground != pinned { panel.isMovableByWindowBackground = pinned }
        let level: NSWindow.Level = pinned ? .floating : .statusBar
        if panel.level != level { panel.level = level }
        let behavior: NSWindow.CollectionBehavior =
            pinned
            ? [.canJoinAllSpaces, .fullScreenAuxiliary]
            : [.moveToActiveSpace, .fullScreenAuxiliary, .transient]
        if panel.collectionBehavior != behavior { panel.collectionBehavior = behavior }
        let button = anchor?.window
        let screen = button?.screen ?? NSScreen.screens.first { $0.frame.contains(NSEvent.mouseLocation) } ?? NSScreen.main
        guard let screen else { return }
        let visible = screen.visibleFrame.insetBy(dx: 6, dy: 6)
        let middle = button?.frame.midX ?? NSEvent.mouseLocation.x
        let width = min(Self.size.width, visible.width)
        let height = min(Self.size.height, visible.height)
        let x = max(visible.minX, min(middle - width / 2, visible.maxX - width))
        var frame = NSRect(x: round(x), y: visible.maxY - height, width: width, height: height)
        if pinned, !model.sample, let saved = UserDefaults.standard.string(forKey: "native.panel.frame") {
            let origin = NSRectFromString(saved).origin
            if let screen = NSScreen.screens.first(where: { $0.frame.contains(origin) }) {
                frame.origin = origin
                frame = panel.constrainFrameRect(frame, to: screen)
            }
        }
        if panel.frame != frame { panel.setFrame(frame, display: isVisible) }
    }

    func windowDidMove(_ notification: Notification) {
        if pinned, !model.sample, let panel, isVisible {
            UserDefaults.standard.set(NSStringFromRect(panel.frame), forKey: "native.panel.frame")
        }
    }

    func hide() {
        focusTask?.cancel()
        focusTask = nil
        if let monitor { NSEvent.removeMonitor(monitor) }
        monitor = nil
        model.proxy.hide()
        panel?.orderOut(nil)
        model.setPanelVisible(false)
        // Keep the laid-out panel available across ordinary closes.
        if underPressure { releaseHiddenPanel() }
    }

    // A visible panel must keep the active text field and navigation state.
    // Defer eviction until dismissal if pressure arrives during interaction.
    func setMemoryPressure(_ active: Bool) {
        underPressure = active
        guard active else { return }
        prewarmTask?.cancel()
        releaseHiddenPanel()
    }

    func shutdown() {
        prewarmTask?.cancel()
        memoryPressure?.cancel()
        memoryPressure = nil
        hide()
        releaseHiddenPanel()
    }

    private func releaseHiddenPanel() {
        guard !isVisible else { return }
        panel?.delegate = nil
        panel?.contentView = nil
        panel?.close()
        panel = nil
        model.charts.clear()
        AppIconCache.clear()
    }

    func windowDidResignKey(_ notification: Notification) {
        // Native menus and child popovers can take key focus temporarily.
        guard let previous = notification.object as? NSPanel, !isStatusItem(at: NSEvent.mouseLocation) else { return }
        Task { [weak self, weak previous] in
            guard let self, !pinned, isVisible, previous === panel,
                panel?.isKeyWindow == false, NSApp.keyWindow == nil
            else { return }
            hide()
        }
    }
}
