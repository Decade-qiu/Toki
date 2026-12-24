import SwiftUI

/// The process owns the session. Rebuilding or dismissing SwiftUI views never
/// tears down a running rule. Samples have a separate, inert model.
@MainActor
public final class NativeProxy {
    public enum Status { case off, busy, running, warning }
    public struct ActiveApp: Identifiable, Equatable, Sendable {
        public let id: String
        public let name: String
        public let path: String
        public let detail: String
        public let connections: Int?
        public let running: Bool
        public let unavailable: Bool
    }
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

    public func applicationCount(sample: Bool) -> Int {
        (sample ? example : integration.model).config.applications.count
    }

    public func activeApplications(sample: Bool) -> [ActiveApp] {
        let model = sample ? example : integration.model
        guard sample || model.phase == .running else { return [] }
        return model.config.active.map { app in
            let rules = app.rules.filter(\.enabled)
            let ids = Set(rules.map { $0.endpointID ?? app.endpointID })
            let unavailable = ids.contains { model.checks[$0]?.ok == false }
            let endpoint =
                ids.count > 1
                ? model.t("Multiple endpoints", "多个节点")
                : model.config.endpoint(ids.first ?? app.endpointID)?.name ?? "—"
            let ports = rules.count == 1 ? "TCP " + rules[0].ports : model.t("Rules", "规则") + " \(rules.count)"
            return ActiveApp(
                id: app.id,
                name: app.name,
                path: app.path,
                detail: endpoint + " · " + ports,
                connections: model.session.counts[app.id],
                running: model.runningApps.contains(app.id),
                unavailable: unavailable
            )
        }
    }

    public func view(sample: Bool) -> some View {
        Panel(m: sample ? example : integration.model)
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
