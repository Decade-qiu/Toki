import AppKit
import Combine

@MainActor final class Integration: NSObject {
    static let shared = Integration(model: Model())
    let model: Model

    init(model: Model) { self.model = model }
    var nativePageVisible = false
    private var timer: Timer?

    private var check: AnyCancellable?

    func boot() {
        guard timer == nil else { return }
        model.load()
        for name in [NSWorkspace.didLaunchApplicationNotification, NSWorkspace.didTerminateApplicationNotification, NSWorkspace.didWakeNotification] {
            NSWorkspace.shared.notificationCenter.addObserver(self, selector: #selector(changed(_:)), name: name, object: nil)
        }
        if NativeProxy.requested {
            if CommandLine.arguments.contains("--proxy-check") {
                // The first activation and up to five new connections. Do not log CLI lines.
                let deadline = Date().addingTimeInterval(180)
                check = model.$session.dropFirst().prefix(6)
                    .prefix(while: { $0.ended == nil && Date() < deadline })
                    .sink { [weak model] session in
                        guard let model else { return }
                        let line = session.summary(config: model.config, checks: model.checks)
                        try? FileHandle.standardOutput.write(contentsOf: Data((line + "\n").utf8))
                    }
            }
            model.start()
        }
        model.inspect()
        timer = Timer.scheduledTimer(withTimeInterval: 15, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.model.refreshActive() }
        }
        timer?.tolerance = 3
    }

    @objc func changed(_ notification: Notification) {
        if let app = notification.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication,
           !model.config.applications.contains(where: { $0.id == app.bundleIdentifier }) { return }
        model.inspect()
        if notification.name == NSWorkspace.didWakeNotification { model.refreshActive(force: true) }
    }

    func shutdown() {
        check = nil
        timer?.invalidate()
        timer = nil
        NSWorkspace.shared.notificationCenter.removeObserver(self)
        let child = model.child
        model.stop()
        child?.awaitExit()
    }
}
