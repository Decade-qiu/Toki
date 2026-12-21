import SwiftUI

/// The process owns the session. Rebuilding or dismissing SwiftUI views never
/// tears down a running rule. Samples have a separate, inert model.
@MainActor
public final class NativeProxy {
    public enum Status { case off, busy, running, warning }
    private let example = Model(simulated: true)
    private var started = false
    public var onChange: ((Status) -> Void)?

    private let integration: Integration

    public convenience init() { self.init(integration: .shared) }
    init(integration: Integration) { self.integration = integration }

    static var requested: Bool {
        let env = ProcessInfo.processInfo.environment
        return CommandLine.arguments.contains("--start") || env["TOKI_PROXY_START"] == "1" || env["DECADE_GEMINI_START"] == "1"
    }

    public func bootIfNeeded() {
        let model = integration.model
        model.load()
        if Self.requested || model.config.active.contains(where: \.follow) { boot() }
    }

    public var status: Status {
        guard started else { return .off }
        let m = integration.model
        if m.needsAttention { return .warning }
        if m.phase.busy { return .busy }
        return m.phase == .running ? .running : .off
    }

    public func boot() {
        guard !started else { return }
        started = true
        integration.boot()
        let model = integration.model
        let previous = model.onChange
        model.onChange = { [weak self] in
            previous?()
            guard let self else { return }
            self.onChange?(self.status)
        }
        onChange?(status)
    }

    public func configure(theme: String, language: String, sample: Bool, gray: Bool = false, glass: Bool = false) {
        let model = sample ? example : integration.model
        let palette = ProxyVisualTheme.resolve(theme)
        if model.visualTheme != palette { model.visualTheme = palette }
        if model.grayAppearance != gray { model.grayAppearance = gray }
        if model.glassBackground != glass { model.glassBackground = glass }
        if model.language != language { model.language = language }
    }

    public func show(_ tab: ProxyTab = .apps, sample: Bool) {
        if sample {
            example.selectedTab = tab
            return
        }
        boot()
        let model = integration.model
        integration.nativePageVisible = true
        model.selectedTab = tab
        model.inspect()
        if !model.environment.checked { model.checkEngine() }
    }

    public func resume() {
        guard started, !integration.nativePageVisible else { return }
        show(integration.model.selectedTab, sample: false)
    }

    public func hide() {
        if started { integration.nativePageVisible = false }
    }

    public func view(sample: Bool, back: @escaping () -> Void) -> some View {
        Panel(m: sample ? example : integration.model, back: back)
    }

    public var enabled: Bool { started && integration.model.enabled }

    public func toggle() {
        boot()
        let model = integration.model
        if model.enabled { model.stop() } else { model.start() }
    }

    public func shutdown() {
        if started { integration.shutdown() }
    }
}
