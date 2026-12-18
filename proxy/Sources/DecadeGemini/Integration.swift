import AppKit

// One proxy session per application, independent of the SwiftUI view lifetime.
@MainActor final class Integration: NSObject {
    static let shared = Integration()
    static let diagnosticLogging = ProcessInfo.processInfo.environment["DECADE_PROXY_DIAGNOSTICS"] == "1"
        || CommandLine.arguments.contains("--diagnose")
    let model = Model()
    static let inspectInterval: TimeInterval = 300
    static let probeInterval: TimeInterval = 180
    private var inspectTimer: Timer?
    private var probeTimer: Timer?
    var nativePageVisible = false
    private var stopping = false

    static func boot() { shared.bootIfNeeded() }

    private func bootIfNeeded() {
        guard inspectTimer == nil && !stopping else { return }
        model.onChange = { [weak self] in
            guard let self else { return }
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
        if model.enabled || model.openWithGemini || nativePageVisible { model.inspect() }
    }

    private func probeIfNeeded() {
        guard !stopping else { return }
        if model.enabled { model.probe() }
    }

    static func toggleProxy() {
        let m = shared.model
        if m.enabled { m.stop() }
        else if !m.phase.busy { m.start() }
    }

    static func shutdown() {
        let owner = shared
        guard !owner.stopping else { return }
        owner.stopping = true
        owner.inspectTimer?.invalidate()
        owner.inspectTimer = nil
        owner.probeTimer?.invalidate()
        owner.probeTimer = nil
        NSWorkspace.shared.notificationCenter.removeObserver(owner)
        let child = owner.model.child
        owner.model.stop()
        // The CLI clears its own rules on SIGTERM, with its own five-second timeout.
        // Only wait on our own child, never stop another owner's proxy.
        child?.awaitExit()
    }
}
