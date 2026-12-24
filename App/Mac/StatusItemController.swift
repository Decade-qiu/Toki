import AppKit
import SwiftUI
import TokiCore
import TokiData

@MainActor
final class StatusItemController: NSObject {
    let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    private let shortcut = HotKeyController()
    private let model: AppModel
    private let iconImage: NSImage?
    private var alertIcons: [QuotaSeverity: NSImage] = [:]
    private(set) var panel: PanelController?
    private var deferredRefreshTask: Task<Void, Never>?

    init(model: AppModel) {
        self.model = model
        let image = NSImage(named: "toki-template")
        image?.isTemplate = true
        image?.size = NSSize(width: 20, height: 20)
        self.iconImage = image
        super.init()
        item.autosaveName = AppModel.name
        item.isVisible = true
        guard let button = item.button else { return }
        button.setAccessibilityLabel(AppModel.name)
        button.setAccessibilityIdentifier(AppModel.name)
        button.target = self
        button.action = #selector(clicked)
        button.sendAction(on: [.leftMouseUp, .rightMouseUp])
        panel = PanelController(model: model, anchor: button)
        shortcut.action = { [weak self] in self?.toggle() }
        model.registerShortcut = { [weak self] key in self?.shortcut.set(key) ?? false }
        model.onUpdate = { [weak self] in self?.update() }
        update()
    }

    private func icon(for severity: QuotaSeverity) -> NSImage? {
        guard let iconImage, let color = severity.alertColor else { return iconImage }
        if let cached = alertIcons[severity] { return cached }
        // Tint only the image mask. A button-wide tint would also recolor the title.
        let tint = NSColor(color)
        let image = NSImage(size: iconImage.size, flipped: false) { rect in
            iconImage.draw(in: rect)
            tint.setFill()
            rect.fill(using: .sourceIn)
            return true
        }
        image.isTemplate = false
        alertIcons[severity] = image
        return image
    }

    private func update() {
        guard let button = item.button else { return }
        let presentation = StatusBarPresentation.resolve(
            dashboard: model.dashboard,
            settings: model.settings,
            sample: model.sample
        )
        if presentation.showsIcon {
            button.image = icon(for: presentation.iconSeverity)
            button.title = presentation.buttonTitle
            button.imagePosition = presentation.title.isEmpty ? .imageOnly : .imageLeft
        } else {
            button.title = presentation.buttonTitle
            button.imagePosition = .noImage
            button.image = nil
        }
        button.toolTip = model.message.isEmpty ? AppModel.name : AppModel.name + " · " + model.message
        panel?.syncMode()
        panel?.prepareIfNeeded()
    }

    @objc private func clicked() {
        let event = NSApp.currentEvent
        if event?.modifierFlags.contains(.command) == true { return }
        if event?.type == .rightMouseUp || event?.modifierFlags.contains(.control) == true {
            panel?.hide()
            item.menu = makeMenu()
            item.button?.performClick(nil)
            item.menu = nil
        } else {
            toggle()
        }
    }

    private func toggle() {
        if panel?.isVisible == true {
            deferredRefreshTask?.cancel()
            deferredRefreshTask = nil
            panel?.hide()
        } else {
            show()
        }
    }

    func makeMenu() -> NSMenu {
        let menu = NSMenu()
        func add(_ title: String, _ action: Selector, _ key: String = "") {
            menu.addItem(withTitle: title, action: action, keyEquivalent: key).target = self
        }
        add(model.t("Open Toki", "打开 Toki"), #selector(show))
        add(model.refreshLabel, #selector(refresh), "r")
        add(model.t("Settings…", "设置…"), #selector(settings), ",")
        add(model.t("Proxy Management…", "代理管理…"), #selector(proxy))
        if model.live {
            add(model.proxy.enabled ? model.t("Stop proxy", "停止代理") : model.t("Start proxy", "启动代理"), #selector(toggleProxy))
        }
        add(model.t("Use sample data", "使用示例数据"), #selector(toggleSample))
        menu.items.last?.state = model.sample ? .on : .off
        menu.addItem(.separator())
        add(model.t("Open data folder", "打开数据目录"), #selector(openData))
        add(model.t("About Toki", "关于 Toki"), #selector(about))
        add(model.t("Restart Toki", "重新启动 Toki"), #selector(restart))
        add(model.t("Quit Toki", "退出 Toki"), #selector(quit), "q")
        return menu
    }

    @objc func show() {
        panel?.show()
        deferredRefreshTask?.cancel()
        deferredRefreshTask = nil
        if model.live {
            if model.dashboard == nil {
                model.refreshIfStale()
            } else {
                deferredRefreshTask = Task { @MainActor [weak self] in
                    do { try await Task.sleep(for: .milliseconds(600)) } catch { return }
                    guard let self, self.panel?.isVisible == true else { return }
                    self.model.refreshIfStale()
                }
            }
        } else if !model.loading && !model.sample {
            model.reload()
        }
    }
    func shutdown() {
        deferredRefreshTask?.cancel()
        deferredRefreshTask = nil
        shortcut.clear()
        panel?.shutdown()
    }
    @objc private func settings() {
        model.navigate(.settings)
        show()
    }
    @objc private func proxy() {
        model.navigate(.proxy)
        show()
    }
    @objc private func refresh() { model.refresh() }
    @objc private func toggleProxy() {
        if model.live { model.proxy.toggle() }
    }
    @objc private func openData() {
        let directory = SnapshotFileSource.local.directory
        if !NSWorkspace.shared.open(directory) {
            NSWorkspace.shared.activateFileViewerSelecting([directory.deletingLastPathComponent()])
        }
    }
    @objc private func about() {
        NSApp.activate(ignoringOtherApps: true)
        NSApp.orderFrontStandardAboutPanel(nil)
    }
    @objc private func restart() {
        // LaunchServices would reopen the current instance until it has exited.
        let launcher = Process()
        launcher.executableURL = URL(fileURLWithPath: "/bin/sh")
        launcher.arguments = [
            "-c",
            """
            while kill -0 "$1" 2>/dev/null; do sleep 0.1; done
            exec /usr/bin/open -n "$2"
            """, "Toki", String(ProcessInfo.processInfo.processIdentifier), Bundle.main.bundlePath,
        ]
        do {
            try launcher.run()
            NSApp.terminate(nil)
        } catch { NSApp.presentError(error) }
    }
    @objc private func toggleSample() { model.reload(useSample: !model.sample) }
    @objc private func quit() { NSApp.terminate(nil) }
}
