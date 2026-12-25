import AppKit
import ServiceManagement
import SwiftUI
import TokiCore
import TokiData
import TokiProxy

struct SettingsPage: View {
    @ObservedObject var model: AppModel
    @ObservedObject private var interaction: ViewInteractionState
    @Environment(\.colorScheme) var scheme
    @Environment(\.tokiAccent) var accent
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @State private var shortcut = ""
    @State private var saved = false
    @State private var noticeTask: Task<Void, Never>?
    @State var expandedCredentialID: String?
    @State var credentialsDoc = ProviderCredentialsDocument()

    init(model: AppModel) {
        self.model = model
        _interaction = ObservedObject(wrappedValue: model.interaction)
    }

    var settings: Preferences { model.settings }
    func t(_ en: String, _ zh: String) -> String { model.t(en, zh) }
    var mode: String { settings.titleMode ?? "token" }
    var long: Bool { settings.widthMode == "long" && mode != "combined" }

    func binding<T>(_ key: WritableKeyPath<Preferences, T?>, _ fallback: T) -> Binding<T> {
        Binding(
            get: { settings[keyPath: key] ?? fallback },
            set: { value in model.change { $0[keyPath: key] = value } })
    }

    var body: some View {
        VStack(spacing: 0) {
            ZStack {
                Text(interaction.settingsSection.map(sectionTitle) ?? t("Settings", "设置"))
                    .font(.system(size: 14, weight: .bold)).lineLimit(1).minimumScaleFactor(0.75)
                    .padding(.horizontal, 56)
                HStack {
                    Button(action: model.back) {
                        Image(systemName: "chevron.left").font(.system(size: 13, weight: .bold))
                    }
                    .buttonStyle(TinyButtonStyle()).keyboardShortcut(.cancelAction)
                    .accessibilityLabel(t("Back", "返回"))
                    Spacer()
                    if saved || model.sample {
                        Text(model.sample ? t("Sample", "示例") : t("Saved", "已保存"))
                            .foregroundStyle(accent).font(.system(size: 10, weight: .medium))
                    }
                }
            }.padding(.horizontal, 14).frame(height: 47)
            Color.line.frame(height: 1)
            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 18) {
                    switch interaction.settingsSection {
                    case .statusBar: statusBar
                    case .providers: providers
                    case .window: window
                    case .charts:
                        usage
                        insightStyles
                    case nil:
                        appearance
                        VStack(spacing: 0) {
                            link(.statusBar, "menubar.rectangle")
                            divider
                            link(.providers, "key")
                            divider
                            link(.charts, "chart.pie")
                            divider
                            link(.window, "macwindow")
                        }
                        .padding(.horizontal, 11).padding(.vertical, 5)
                        .background(Color.ink.opacity(0.045), in: RoundedRectangle(cornerRadius: 11))
                        general
                    }
                }.padding(.horizontal, 16).padding(.vertical, 14)
            }.id(interaction.settingsSection)
        }
        .font(.system(size: 11.5, weight: .semibold))
        .foregroundStyle(Color.ink)
        .toggleStyle(.switch).controlSize(.small)
        .onAppear {
            shortcut = settings.popoverHotkey ?? "Cmd+Shift+K"
        }
        .onChange(of: interaction.settingsSection) { next in
            expandedCredentialID = nil
            credentialsDoc = next == .providers ? ProviderCredentialsStore.load() : ProviderCredentialsDocument()
        }
        .onChange(of: settings) { value in
            shortcut = value.popoverHotkey ?? "Cmd+Shift+K"
            saved = true
            noticeTask?.cancel()
            noticeTask = Task {
                try? await Task.sleep(for: .seconds(1.5))
                if !Task.isCancelled { saved = false }
            }
        }
        .onDisappear { noticeTask?.cancel() }
    }

    func section<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).captionStyle()
            VStack(alignment: .leading, spacing: 10, content: content)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(11)
                .background(Color.ink.opacity(0.045), in: RoundedRectangle(cornerRadius: 11))
        }
    }

    var divider: some View { Color.line.frame(height: 1) }

    func help(_ value: String) -> some View {
        Text(value).font(.system(size: 10.5, weight: .regular)).foregroundStyle(Color.muted)
            .fixedSize(horizontal: false, vertical: true)
    }

    func segments(_ selection: Binding<String>, _ items: [(String, String)]) -> some View {
        HStack(spacing: 0) {
            ForEach(items, id: \.0) { item in
                let selected = item.0 == selection.wrappedValue
                Button {
                    selection.wrappedValue = item.0
                } label: {
                    Text(item.1).font(.system(size: 10.8, weight: .semibold))
                        .lineLimit(1).minimumScaleFactor(0.75)
                        .foregroundStyle(selected ? Color.ink : .muted)
                        .frame(maxWidth: .infinity).frame(height: 22)
                        .background(
                            selected ? (scheme == .dark ? Color.white.opacity(0.14) : (model.glassBackground ? Color.white.opacity(0.78) : .white)) : .clear,
                            in: RoundedRectangle(cornerRadius: 5)
                        )
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain).accessibilityAddTraits(selected ? .isSelected : [])
            }
        }.padding(3).background(Color.ink.opacity(0.06), in: RoundedRectangle(cornerRadius: 7))
    }

    func toggle(_ title: String, isOn: Binding<Bool>) -> some View {
        HStack {
            Text(title)
            Spacer(minLength: 5)
            Toggle(title, isOn: isOn).labelsHidden()
        }
    }

    private var appearance: some View {
        section(t("APPEARANCE", "外观")) {
            HStack {
                Text(t("Appearance", "外观模式"))
                    .lineLimit(1).minimumScaleFactor(0.85)
                Spacer(minLength: 8)
                segments(
                    binding(\.theme, "system"),
                    [
                        ("system", t("System", "系统")),
                        ("light", t("Light", "浅色")),
                        ("dark", t("Dark", "深色")),
                        ("gray", t("Gray", "灰色")),
                    ]
                )
                .frame(width: 224)
            }
            divider
            HStack {
                Text(t("Color theme", "配色主题"))
                Spacer()
                help(themeName(model.theme))
            }
            HStack(spacing: 0) {
                ForEach(ProxyVisualTheme.allCases, id: \.rawValue) { theme in
                    let palette = theme.palette(dark: scheme == .dark)
                    Button {
                        model.change { $0.visualTheme = theme.rawValue }
                    } label: {
                        Circle().fill(palette.accent).frame(width: 21, height: 21)
                            .overlay {
                                if theme == model.theme {
                                    Image(systemName: "checkmark").font(.system(size: 10, weight: .heavy))
                                        .foregroundStyle(palette.accentForeground)
                                }
                            }
                            .padding(3)
                            .overlay(Circle().strokeBorder(theme == model.theme ? palette.accent : Color.clear, lineWidth: 1.5))
                            .frame(maxWidth: .infinity)
                    }.buttonStyle(.plain).help(themeName(theme)).accessibilityLabel(themeName(theme))
                }
            }
            divider
            toggle(t("Glass background", "透明玻璃背景"), isOn: binding(\.glassBackgroundEnabled, false))
            if model.glassBackground {
                VStack(alignment: .leading, spacing: 6) {
                    HStack {
                        Text(t("Transparency", "透明度"))
                            .foregroundStyle(Color.muted)
                        Spacer()
                        Text("\(model.glassTransparencyPercent)%")
                            .foregroundStyle(Color.muted)
                            .monospacedDigit()
                    }
                    Slider(
                        value: glassTransparencyBinding,
                        in: Double(Preferences.glassTransparencyRange.lowerBound)...Double(Preferences.glassTransparencyRange.upperBound)
                    )
                    .controlSize(.small)
                    .accessibilityLabel(t("Transparency", "透明度"))
                    if reduceTransparency {
                        help(t("Reduce Transparency is enabled in System Settings.", "系统已开启“降低透明度”，当前已回退为实色背景。"))
                    }
                }
            }
            divider
            HStack {
                Text(t("Language", "语言"))
                Spacer()
                Picker(
                    "",
                    selection: Binding(
                        get: { model.language },
                        set: { language in
                            model.change { $0.language = language }
                        })
                ) {
                    ForEach(AppModel.languages, id: \.0) { item in Text(item.1).tag(item.0) }
                }.labelsHidden().frame(width: 125)
            }
        }
    }

    private var usage: some View {
        section(model.pageTitle(.overview)) {
            HStack {
                Text(t("Week starts on", "每周开始于"))
                Spacer()
                Picker("", selection: binding(\.firstWeekday, 0)) {
                    Text(t("Follow system", "跟随系统")).tag(0)
                    Text(t("Monday", "星期一")).tag(2)
                    Text(t("Sunday", "星期日")).tag(1)
                }.labelsHidden().frame(width: 125)
            }
            divider
            toggle(t("Overview trend", "总览趋势图"), isOn: binding(\.homeTrendEnabled, true))
            divider
            HStack {
                Text(t("Overview layout", "概览布局"))
                Spacer()
                segments(binding(\.visualDesign, "default"), [("default", t("Default", "默认")), ("legacy", t("Classic", "经典"))])
                    .frame(width: 152)
            }
        }
    }

    private var insightStyles: some View {
        section(model.pageTitle(.insights)) {
            ForEach(InsightSection.allCases, id: \.self) { object in
                HStack {
                    Text(model.insightTitle(object)).lineLimit(1).minimumScaleFactor(0.8)
                    Spacer(minLength: 4)
                    segments(
                        Binding(
                            get: { settings[styleFor: object].rawValue },
                            set: { value in
                                guard let style = InsightStyle(rawValue: value) else { return }
                                model.change { $0[styleFor: object] = style }
                            }
                        ),
                        [
                            (InsightStyle.list.rawValue, t("List", "纯列表")),
                            (InsightStyle.pie.rawValue, t("Pie chart", "饼状图")),
                        ]
                    )
                    .frame(width: 152)
                    .accessibilityElement(children: .contain)
                    .accessibilityLabel(model.insightTitle(object))
                }
            }
        }
    }

    private var glassTransparencyBinding: Binding<Double> {
        Binding(
            get: { Double(model.glassTransparencyPercent) },
            set: { value in
                let next = Preferences.clampedGlassTransparencyPercent(Int(value.rounded()))
                guard next != model.glassTransparencyPercent else { return }
                model.change { $0.glassTransparencyPercent = next }
            }
        )
    }

    private func themeName(_ theme: ProxyVisualTheme) -> String {
        switch theme {
        case .default: t("Default", "默认")
        case .cobalt: t("Cobalt", "钴蓝")
        case .amber: t("Warm Paper", "暖纸")
        case .iris: t("Twilight", "暮光")
        case .rose: t("Sakura", "樱花")
        case .forest: t("Forest Mist", "林雾")
        case .nord: t("Nordic Frost", "北欧霜蓝")
        case .graphite: t("Minimal Slate", "极简灰")
        }
    }

    private var window: some View {
        section(t("WINDOW & SYNC", "窗口与同步")) {
            toggle(
                t("Keep on top", "窗口置顶"),
                isOn: Binding(
                    get: { model.pinned }, set: { model.setPinned($0) }))
            divider
            toggle(
                t("Open with shortcut", "全局快捷键"),
                isOn: Binding(
                    get: { settings.popoverHotkeyEnabled == true },
                    set: { enabled in
                        model.change {
                            $0.popoverHotkey = shortcut
                            $0.popoverHotkeyEnabled = enabled
                        }
                    }))
            HStack {
                TextField("Cmd+Shift+K", text: $shortcut).onSubmit { saveShortcut() }
                Button(t("Apply", "应用"), action: saveShortcut).disabled(shortcut.isEmpty)
            }
            if let error = model.settingsError { Text(error).foregroundStyle(Color.dangerInk) }
            divider
            HStack {
                Text(t("Refresh interval", "刷新间隔"))
                Spacer()
                let intervals = Set([30, 60, 300, 600, 900, 1800, 3600, settings.refreshSeconds ?? 300]).sorted()
                Picker("", selection: binding(\.refreshSeconds, 300)) {
                    ForEach(intervals, id: \.self) { seconds in
                        Text(
                            seconds % 60 == 0
                                ? t("\(seconds / 60) min", "\(seconds / 60) 分钟")
                                : t("\(seconds) sec", "\(seconds) 秒")
                        ).tag(seconds)
                    }
                }.labelsHidden().frame(width: 112)
            }
            if model.readOnly { help(t("Read-only snapshot", "只读快照")) }
        }
    }

    private func saveShortcut() {
        let key = shortcut.replacingOccurrences(of: " ", with: "")
        model.change {
            $0.popoverHotkey = key
            $0.popoverHotkeyEnabled = true
        }
    }

    private func sectionTitle(_ section: SettingsSection) -> String {
        switch section {
        case .statusBar: t("STATUS BAR", "菜单栏")
        case .providers: t("PROVIDER QUOTA", "服务额度") + " · " + t("Credentials", "密钥与认证")
        case .charts: t("Usage & charts", "用量与图表")
        case .window: t("WINDOW & SYNC", "窗口与同步")
        }
    }

    private func link(_ section: SettingsSection, _ icon: String) -> some View {
        Button {
            interaction.settingsSection = section
        } label: {
            HStack(spacing: 9) {
                Image(systemName: icon).foregroundStyle(accent).frame(width: 18)
                Text(sectionTitle(section))
                Spacer()
                Image(systemName: "chevron.right").foregroundStyle(Color.muted)
            }.frame(height: 33).contentShape(Rectangle())
        }.buttonStyle(.plain)
    }

    private var general: some View {
        section("Toki " + AppModel.version) {
            if model.live {
                toggle(
                    t("Launch at login", "登录时启动"),
                    isOn: Binding(
                        get: { model.loginStatus == .enabled }, set: { model.setLogin($0) })
                )
                .onAppear { model.updateLoginStatus() }
                .onChange(of: model.isPanelVisible) { visible in
                    if visible { model.updateLoginStatus() }
                }
                .onReceive(NSWorkspace.shared.notificationCenter.publisher(for: NSWorkspace.didActivateApplicationNotification)) { _ in
                    if model.isPanelVisible { model.updateLoginStatus() }
                }
                if model.loginStatus == .requiresApproval {
                    Button(t("Approve in System Settings", "前往系统设置允许启动")) {
                        SMAppService.openSystemSettingsLoginItems()
                    }.buttonStyle(.plain).foregroundStyle(accent)
                }
            }
            toggle(
                t("Use sample data", "使用示例数据"),
                isOn: Binding(
                    get: { model.sample }, set: { model.reload(useSample: $0) }))
            if model.sample {
                help(t("Demo changes are temporary. Proxy controls are disabled.", "示例设置仅本次有效，代理控制已禁用。"))
            }
            if !model.sample {
                Button(t("Open diagnostics log folder", "打开诊断日志目录")) {
                    openDiagnosticsLogsFolder()
                }
                .buttonStyle(.plain).foregroundStyle(accent)
            }
            Button(t("Reset display and window settings", "还原显示和窗口设置")) {
                model.change { $0 = Preferences() }
            }
            .buttonStyle(.plain).foregroundStyle(accent)
        }
    }

    private func openDiagnosticsLogsFolder() {
        let source = SnapshotFileSource.local
        let logsDir = source.logsDirectory
        if model.live {
            try? FileManager.default.createDirectory(
                at: logsDir,
                withIntermediateDirectories: true,
                attributes: [.posixPermissions: 0o700]
            )
        }
        let target = FileManager.default.fileExists(atPath: logsDir.path) ? logsDir : source.directory
        if !NSWorkspace.shared.open(target) {
            NSWorkspace.shared.activateFileViewerSelecting([target.deletingLastPathComponent()])
        }
    }
}
