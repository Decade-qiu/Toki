import AppKit
import SwiftUI

// One instance per Toki process. Only the AppKit menu bar calls these entry points.
@MainActor @objc(DecadeGeminiController) final class Integration: NSObject {
    static let shared = Integration()
    static let diagnosticLogging = ProcessInfo.processInfo.environment["DECADE_PROXY_DIAGNOSTICS"] == "1"
        || CommandLine.arguments.contains("--diagnose")
    let model = Model()
    static let inspectInterval: TimeInterval = 300
    static let probeInterval: TimeInterval = 180
    private var inspectTimer: Timer?
    private var probeTimer: Timer?
    private weak var page: NSView?
    private var stopping = false

    @objc static func boot() { shared.bootIfNeeded() }

    private func bootIfNeeded() {
        guard inspectTimer == nil && !stopping else { return }
        model.onChange = { [weak self] in
            guard let self else { return }
            NotificationCenter.default.post(name:.init("DecadeGeminiStatus"), object:nil)
            if Integration.diagnosticLogging {
                NSLog("Toki proxy: %@", self.model.headline)
            }
        }
        for name in [NSWorkspace.didLaunchApplicationNotification, NSWorkspace.didTerminateApplicationNotification] {
            NSWorkspace.shared.notificationCenter.addObserver(self,selector:#selector(appChanged(_:)),name:name,object:nil)
        }
        NSWorkspace.shared.notificationCenter.addObserver(self,selector:#selector(wake),name:NSWorkspace.didWakeNotification,object:nil)
        if ProcessInfo.processInfo.environment["DECADE_GEMINI_START"] == "1" || CommandLine.arguments.contains("--start") {
            model.start(auto:model.openWithGemini)
        }
        inspectIfNeeded()
        probeIfNeeded()
        let inspect = Timer.scheduledTimer(withTimeInterval: Self.inspectInterval, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.inspectIfNeeded() }
        }
        inspect.tolerance = 15
        inspectTimer = inspect
        let probe = Timer.scheduledTimer(withTimeInterval: Self.probeInterval, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.probeIfNeeded() }
        }
        probe.tolerance = 10
        probeTimer = probe
    }

    @objc private func appChanged(_ notification: Notification) {
        guard let app = notification.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication,
              app.bundleIdentifier == Profile.app else { return }
        model.inspect()
    }

    @objc private func wake() {
        inspectIfNeeded()
        probeIfNeeded()
    }

    private func inspectIfNeeded() {
        guard !stopping else { return }
        if model.enabled || model.openWithGemini || page != nil { model.inspect() }
    }

    private func probeIfNeeded() {
        guard !stopping else { return }
        if model.enabled { model.probe() }
    }

    @objc static func stateCode() -> Int {
        let m = shared.model
        if m.needsAttention { return m.enabled ? 4 : 3 }
        if m.phase.busy { return 2 }
        return m.phase == .running ? 1 : 0
    }

    @objc static func toggleProxy() {
        let m = shared.model
        if m.enabled { m.stop() }
        else if !m.phase.busy { m.start() }
    }

    @objc static func configureVisualTheme(_ visualTheme: String, language: String) {
        let owner = shared
        owner.model.visualTheme = ProxyVisualTheme.resolve(visualTheme)
        if !language.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            owner.model.language = language
        }
    }

    @objc static func showIn(_ container:NSView) {
        showIn(container, tab: "")
    }

    @objc static func showIn(_ container:NSView, tab: String) {
        let owner = shared
        owner.bootIfNeeded()
        owner.dismiss()
        owner.model.inspect()
        owner.model.probe()
        let resolvedTab = ProxyTab.resolve(tab)
        owner.model.selectedTab = resolvedTab
        if resolvedTab == .config {
            owner.model.checkEnvironment()
        }
        let root = Panel(m:owner.model) { [weak owner] in owner?.dismiss() }
        let host = NSHostingView(rootView:root)
        host.sizingOptions = []
        host.frame = container.bounds
        host.autoresizingMask = [.width,.height]
        host.identifier = .init("DecadeGeminiPage")
        container.addSubview(host, positioned:.above, relativeTo:nil)
        owner.page = host
        container.window?.makeFirstResponder(host)
    }

    private func dismiss() {
        let old = page
        page = nil
        old?.removeFromSuperview()
        model.selectedTab = .overview
    }

    @objc static func hidePage() { shared.dismiss() }

    @objc static func shutdown() {
        let owner = shared
        guard !owner.stopping else { return }
        owner.stopping = true
        owner.inspectTimer?.invalidate()
        owner.inspectTimer = nil
        owner.probeTimer?.invalidate()
        owner.probeTimer = nil
        owner.dismiss()
        NSWorkspace.shared.notificationCenter.removeObserver(owner)
        let child = owner.model.child
        owner.model.stop()
        // The CLI clears its own rules on SIGTERM, with its own five-second timeout.
        // Only wait on our own child, never stop another owner's proxy.
        child?.awaitExit()
    }
}

