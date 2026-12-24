import AppKit
import TokiCore
import TokiData

@main
@MainActor
final class TokiApp: NSObject, NSApplicationDelegate {
    private lazy var model = AppModel()
    private var status: StatusItemController?

    static func main() {
        let app = NSApplication.shared
        let env = ProcessInfo.processInfo.environment
        if AppModel.production, let identifier = Bundle.main.bundleIdentifier {
            let other = NSRunningApplication.runningApplications(withBundleIdentifier: identifier)
                .first { $0.processIdentifier != ProcessInfo.processInfo.processIdentifier && !$0.isTerminated }
            if let other {
                if other.bundleURL == Bundle.main.bundleURL {
                    other.activate(options: [])
                    DistributedNotificationCenter.default().postNotificationName(.init("Toki.showPanel"), object: nil)
                } else {
                    let alert = NSAlert()
                    alert.messageText = NSLocalizedString("Toki is already running", tableName: "Native", comment: "")
                    alert.informativeText =
                        NSLocalizedString("Quit the other copy before opening Toki.", tableName: "Native", comment: "")
                        + "\n" + (other.bundleURL?.path ?? "Toki")
                    alert.runModal()
                }
                return
            }
            if env["TOKI_SAMPLE"] != "1", env["TOKI_READ_ONLY"] != "1" {
                let defaults = UserDefaults.standard
                NativePreferences.migrate(
                    defaults: defaults,
                    preview: defaults.persistentDomain(forName: "io.github.decade-app.decade.preview") ?? [:])
            }
        }
        let delegate = TokiApp()
        app.delegate = delegate
        app.setActivationPolicy(.accessory)
        withExtendedLifetime(delegate) { app.run() }
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        if ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] != nil {
            return
        }
        status = StatusItemController(model: model)
        model.reload()
        NSWorkspace.shared.notificationCenter.addObserver(
            self, selector: #selector(wake),
            name: NSWorkspace.didWakeNotification, object: nil)
        for name in [Notification.Name.NSCalendarDayChanged, .NSSystemTimeZoneDidChange] {
            NotificationCenter.default.addObserver(self, selector: #selector(dayChanged), name: name, object: nil)
        }
        if model.live {
            DistributedNotificationCenter.default().addObserver(
                self, selector: #selector(reopen),
                name: .init("Toki.showPanel"), object: nil)
        }
        #if DEBUG
        if CommandLine.arguments.contains("--smoke"), let status {
            Task {
                do {
                    try await runPreviewSmoke(model: model, status: status)
                    print("Native preview smoke passed")
                    NSApp.terminate(nil)
                } catch {
                    print("Native preview smoke failed", error)
                    exit(1)
                }
            }
            return
        }
        #endif
        if ProcessInfo.processInfo.environment["DECADE_SHOW_ON_LAUNCH"] == "1" {
            status?.show()
        }
    }

    // Foundation notifications such as NSCalendarDayChanged can be delivered off the main thread.
    // Keep Obj-C selectors nonisolated so Swift 6 does not trap before hopping to MainActor.
    @objc nonisolated private func reopen() {
        Task { @MainActor [weak self] in self?.status?.show() }
    }

    @objc nonisolated private func wake() {
        Task { @MainActor [weak self] in self?.model.refreshIfStale() }
    }

    @objc nonisolated private func dayChanged() {
        Task { @MainActor [weak self] in
            guard let self else { return }
            model.refreshCalendar()
            model.charts.clear()
            model.reportCache.removeAll()
            if model.live {
                model.refresh()
            } else if model.reportCalendar != model.calendar {
                // A read-only snapshot has a fixed as-of time. A clock tick alone
                // cannot change its bounds, but moving to a new time zone can.
                if model.sample { model.reload() } else { model.loadReport() }
            }
        }
    }

    func applicationWillTerminate(_ notification: Notification) {
        NotificationCenter.default.removeObserver(self)
        NSWorkspace.shared.notificationCenter.removeObserver(self)
        DistributedNotificationCenter.default().removeObserver(self)
        model.stop()
        status?.shutdown()
        model.proxy.shutdown()
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        status?.show()
        return true
    }

    func applicationDidChangeScreenParameters(_ notification: Notification) {
        status?.panel?.position()
    }
}
