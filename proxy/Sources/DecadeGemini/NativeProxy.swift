import SwiftUI

/// The process owns the session. Rebuilding or dismissing SwiftUI views never
/// tears down a running rule. Samples have a separate, inert model.
@MainActor
public final class NativeProxy {
    public enum Status { case off, busy, running, warning }
    private let example = Model(simulated: true)
    private var started = false
    public var onChange: ((Status) -> Void)?

    public init() {
        example.socks = true
        example.tun = false
        example.handshakeMS = 2
        example.envCheck = EnvironmentCheck(proxyBridgeOK: true, geminiAppOK: true, checkedAt: Date())
        example.note("SOCKS5 · 127.0.0.1:7890", kind: .success)
        example.note("Gemini · TCP 443")
    }

    public var status: Status {
        guard started else { return .off }
        let m = Integration.shared.model
        if m.needsAttention { return .warning }
        if m.phase.busy { return .busy }
        return m.phase == .running ? .running : .off
    }

    public func boot() {
        guard !started else { return }
        started = true
        Integration.boot()
        let model = Integration.shared.model
        let previous = model.onChange
        model.onChange = { [weak self] in
            previous?()
            guard let self else { return }
            self.onChange?(self.status)
        }
        onChange?(status)
    }

    public func configure(theme: String, language: String, sample: Bool) {
        let model = sample ? example : Integration.shared.model
        let palette = ProxyVisualTheme.resolve(theme)
        if model.visualTheme != palette { model.visualTheme = palette }
        if model.language != language { model.language = language }
    }

    public func show(_ tab: ProxyTab = .overview, sample: Bool) {
        if sample {
            example.selectedTab = tab
            return
        }
        boot()
        let model = Integration.shared.model
        Integration.shared.nativePageVisible = true
        model.selectedTab = tab
        model.inspect()
        model.probe()
        if tab == .config { model.checkEnvironment() }
    }

    public func resume() {
        guard started, !Integration.shared.nativePageVisible else { return }
        show(Integration.shared.model.selectedTab, sample: false)
    }

    public func hide() {
        if started { Integration.shared.nativePageVisible = false }
    }

    public func view(sample: Bool, back: @escaping () -> Void) -> some View {
        Panel(m: sample ? example : Integration.shared.model, back: back)
    }

    public var enabled: Bool { started && Integration.shared.model.enabled }

    public func toggle() {
        boot()
        Integration.toggleProxy()
    }

    public func shutdown() {
        if started { Integration.shutdown() }
    }
}
