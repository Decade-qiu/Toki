import SwiftUI

extension Model {
    private static var traditionalCache = [String: String]()

    func t(_ en: String, _ zh: String) -> String {
        if language == "zh-hant" {
            if let cached = Self.traditionalCache[zh] { return cached }
            let converted = zh.applyingTransform(StringTransform("Hans-Hant"), reverse: false) ?? zh
            if Self.traditionalCache.count >= 1024 {
                Self.traditionalCache.removeAll(keepingCapacity: true)
            }
            Self.traditionalCache[zh] = converted
            return converted
        }
        if language.hasPrefix("zh") { return zh }
        return ProxyLabels.localize(en, language: language)
    }
    func text(_ issue: ProxyIssue) -> String {
        (issue.context.map { $0 + " · " } ?? "") + t(issue.english, issue.chinese)
    }

    var status: String {
        switch phase {
        case .stopped: return t("Proxy off", "代理已关闭")
        case .checking: return t("Checking…", "正在检查…")
        case .enabling: return t("Starting…", "正在启动…")
        case .running: return t("Proxy running", "代理运行中")
        case .stopping: return t("Stopping…", "正在停止…")
        case .failed: return t("Needs attention", "需要检查")
        }
    }
}

enum Detail {
    case picker, catalog
    case app(ProxyApplication)
    case endpoint(Endpoint)
    case system, clash
}

struct Panel: View {
    @ObservedObject var m: Model
    @Environment(\.colorScheme) var scheme
    @State var detail: Detail?
    @State var error: ProxyIssue?
    var p: ProxyPalette { m.visualTheme.palette(dark: scheme == .dark, gray: m.grayAppearance) }
    var locked: Bool { m.simulated || m.storageFailed || m.phase.busy }
    func t(_ en: String, _ zh: String) -> String { m.t(en, zh) }

    var body: some View {
        VStack(spacing: 0) {
            if detail == nil {
                tabs.padding(.top, 10)
            } else {
                toolbar
                line
            }
            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 14) {
                    if let message = error ?? m.issue {
                        Label(m.text(message), systemImage: "exclamationmark.triangle")
                            .font(.callout).fixedSize(horizontal: false, vertical: true)
                            .foregroundStyle(.orange).padding(10).frame(maxWidth: .infinity, alignment: .leading)
                            .background(Color.orange.opacity(0.09), in: RoundedRectangle(cornerRadius: 10))
                    }
                    if m.storageFailed {
                        Button(t("Retry", "重试")) {
                            m.load()
                            m.inspect()
                        }
                    } else {
                        content
                    }
                }
                .padding(.horizontal, 16).padding(.vertical, 15)
                .frame(maxWidth: .infinity, alignment: .leading)
            }.id(m.selectedTab.rawValue + title)
        }
        .font(.system(size: 13))
        .foregroundStyle(p.textPrimary)
        .background(m.glassBackground ? Color.clear : p.canvas)
        .tint(p.accent)
        .onChange(of: m.selectedTab) { _ in close() }
        .sheet(item: $m.clashFallback) { presentation in
            ClashManualFallbackSheet(m: m, p: p, presentation: presentation, onRetryWithFile: nil) {
                m.clashFallback = nil
            }
        }
    }

    @ViewBuilder var content: some View {
        switch detail {
        case .picker: ApplicationPicker(m: m, panel: self)
        case .catalog: ApplicationPicker(m: m, panel: self, catalog: true)
        case .app(let app): ApplicationEditor(m: m, panel: self, app: app)
        case .endpoint(let node): EndpointEditor(m: m, panel: self, initial: node)
        case .system: systemProxies
        case .clash: ClashImportView(m: m, panel: self)
        case nil:
            switch m.selectedTab {
            case .apps: apps
            case .endpoints: endpoints
            case .settings: settings
            case .activity: ActivityPage(m: m, panel: self)
            }
        }
    }

    var title: String {
        switch detail {
        case .picker: return t("Add app", "添加应用")
        case .catalog: return t("Available apps", "可选应用")
        case .app: return t("App settings", "应用配置")
        case .system: return t("System proxies", "系统代理")
        case .clash: return t("Import from Clash", "从 Clash 导入节点")
        case .endpoint(let node): return m.config.endpoint(node.id) == nil ? t("Add endpoint", "添加节点") : t("Edit endpoint", "编辑节点")
        case nil: return "Proxy"
        }
    }
    var toolbar: some View {
        ZStack {
            Text(title).font(.system(size: 14, weight: .bold))
            HStack {
                Button {
                    close()
                } label: {
                    Image(systemName: "chevron.left")
                        .font(.system(size: 13, weight: .semibold))
                        .frame(width: 47, height: 42)
                        .contentShape(Rectangle())
                }.accessibilityLabel(t("Back", "返回"))
                Spacer()
            }.buttonStyle(.plain)
        }.padding(.trailing, 10).frame(height: 42)
    }

    func tabIcon(_ tab: ProxyTab) -> String {
        switch tab {
        case .apps: return "square.grid.2x2"
        case .endpoints: return "server.rack"
        case .settings: return "gearshape"
        case .activity: return "waveform.path.ecg"
        }
    }

    var tabs: some View {
        HStack(spacing: 2) {
            ForEach([ProxyTab.apps, .endpoints, .activity, .settings], id: \.self) { tab in
                let selected = m.selectedTab == tab
                Button {
                    m.selectedTab = tab
                } label: {
                    HStack(spacing: 5) {
                        if m.language.hasPrefix("zh") {
                            Image(systemName: tabIcon(tab)).accessibilityHidden(true)
                        }
                        Text(tabName(tab)).lineLimit(1).minimumScaleFactor(0.8)
                    }
                    .font(.system(size: 12, weight: selected ? .semibold : .medium))
                    .foregroundStyle(selected ? p.accent : p.textSecondary)
                    .frame(maxWidth: .infinity).frame(height: 28)
                    .background {
                        if selected {
                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                .fill(scheme == .dark ? p.surfaceStrong : (m.glassBackground ? p.canvas.opacity(0.78) : p.canvas))
                                .shadow(color: .black.opacity(0.09), radius: 2, y: 1)
                        }
                    }
                    .contentShape(Rectangle())
                }.buttonStyle(.plain).accessibilityAddTraits(selected ? .isSelected : [])
            }
        }
        .padding(3).background(p.surface, in: RoundedRectangle(cornerRadius: 11, style: .continuous))
        .padding(.horizontal, 16)
    }

    func tabName(_ tab: ProxyTab) -> String {
        switch tab {
        case .apps: return t("Apps", "应用")
        case .endpoints: return t("Endpoints", "节点")
        case .settings: return t("Settings", "引擎")
        case .activity: return t("Activity", "日志")
        }
    }

    func close() {
        detail = nil
        error = nil
    }
    func add() {
        if m.selectedTab == .apps && m.config.defaultEndpointID != nil {
            detail = .picker
        } else {
            detail = .endpoint(Endpoint(name: "", host: "", port: 1080))
        }
    }

    func update(_ edit: (inout ProxyConfiguration) throws -> Void) {
        do {
            var next = m.config
            try edit(&next)
            try m.save(next)
            error = nil
        } catch { self.error = error as? ProxyIssue ?? .invalid }
    }

    var line: some View { Rectangle().fill(p.divider).frame(height: 1) }
    func card<Content: View>(@ViewBuilder _ content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 0, content: content)
            .padding(.horizontal, 12).frame(maxWidth: .infinity, alignment: .leading)
            .background(p.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
    }
    func badge(_ text: String) -> some View {
        Text(text).font(.system(size: 10, weight: .medium)).lineLimit(1)
            .foregroundStyle(p.accent).padding(.horizontal, 6).padding(.vertical, 2)
            .background(p.accent.opacity(0.10), in: Capsule())
    }

    var sessionTime: some View {
        Group {
            if m.phase == .running && m.panelVisible {
                TimelineView(.periodic(from: .now, by: 1)) { context in
                    Text(m.session.duration(at: context.date))
                }
            } else {
                Text(m.session.duration(at: .now))
            }
        }.monospacedDigit()
    }

    func heading(_ name: String) -> some View {
        Text(name).font(.system(size: 12, weight: .semibold)).foregroundStyle(p.textSecondary)
    }
    func hint(_ text: String) -> some View {
        Text(text).font(.system(size: 11.5)).foregroundStyle(p.textSecondary)
            .fixedSize(horizontal: false, vertical: true)
    }
    func action(_ title: String, _ symbol: String, perform: @escaping () -> Void) -> some View {
        Button(action: perform) {
            Label(title, systemImage: symbol).font(.system(size: 12, weight: .semibold))
                .foregroundStyle(p.accent).frame(maxWidth: .infinity).frame(height: 34)
                .background(p.accent.opacity(0.09), in: RoundedRectangle(cornerRadius: 9))
                .contentShape(Rectangle())
        }.buttonStyle(.plain)
    }
    func icon(_ symbol: String) -> some View {
        Image(systemName: symbol).font(.system(size: 15, weight: .medium)).foregroundStyle(p.accent)
            .frame(width: 32, height: 32).background(p.accent.opacity(0.11), in: RoundedRectangle(cornerRadius: 9))
    }
    var chevron: some View {
        Image(systemName: "chevron.right").font(.system(size: 10, weight: .semibold)).foregroundStyle(p.textSecondary)
    }
    func row(_ title: String, _ value: String) -> some View {
        HStack {
            Text(title)
            Spacer()
            Text(value).foregroundStyle(p.textSecondary).lineLimit(1)
        }
        .frame(minHeight: 38)
    }
    func choice<Value: Hashable, Options: View>(_ label: String, selection: Binding<Value>, @ViewBuilder options: () -> Options) -> some View {
        HStack {
            Text(label).fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 4)
            Picker(label, selection: selection, content: options).labelsHidden()
                .frame(maxWidth: 178, alignment: .trailing)
        }
    }

    func toggleRow(_ label: String, _ isOn: Binding<Bool>) -> some View {
        HStack {
            Text(label).font(.system(size: 13))
            Spacer()
            Toggle(label, isOn: isOn).labelsHidden().toggleStyle(.switch).controlSize(.small)
        }.frame(minHeight: 38)
    }

    func editorFooter(_ issue: ProxyIssue?, remove: (() -> Void)?, save: @escaping () -> Void) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            if let issue { Text(m.text(issue)).foregroundStyle(.orange).fixedSize(horizontal: false, vertical: true) }
            HStack {
                if let remove {
                    Button(t("Remove", "移除"), role: .destructive, action: remove).disabled(locked)
                }
                Spacer()
                Button(t("Cancel", "取消")) { close() }
                Button(t("Save", "保存"), action: save).buttonStyle(.borderedProminent).disabled(locked)
            }
        }
    }
}
