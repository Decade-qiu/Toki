import SwiftUI
import ServiceManagement
import AppKit
import TokiCore
import TokiProxy

struct SettingsPage: View {
    @ObservedObject var model: AppModel
    @Environment(\.colorScheme) private var scheme
    @Environment(\.tokiAccent) private var accent
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @State private var shortcut = ""
    @State private var saved = false
    @State private var noticeTask: Task<Void, Never>?
    @State private var expandedCredentialID: String?
    @State private var credentialsDoc = ProviderCredentialsDocument()
    private var settings: Preferences { model.settings }
    private func t(_ en: String, _ zh: String) -> String { model.t(en, zh) }
    private var mode: String { settings.titleMode ?? "token" }
    private var long: Bool { settings.widthMode == "long" && mode != "combined" }

    private func binding<T>(_ key: WritableKeyPath<Preferences, T?>, _ fallback: T) -> Binding<T> {
        Binding(get: { settings[keyPath: key] ?? fallback },
                set: { value in model.change { $0[keyPath: key] = value } })
    }

    var body: some View {
        VStack(spacing: 0) {
            ZStack {
                Text(model.settingsSection.map(sectionTitle) ?? t("Settings", "设置"))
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
                    switch model.settingsSection {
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
            }.id(model.settingsSection)
        }
        .font(.system(size: 11.5, weight: .semibold))
        .foregroundStyle(Color.ink)
        .toggleStyle(.switch).controlSize(.small)
        .onAppear {
            shortcut = settings.popoverHotkey ?? "Cmd+Shift+K"
        }
        .onChange(of: model.settingsSection) { next in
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

    private func section<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).captionStyle()
            VStack(alignment: .leading, spacing: 10, content: content)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(11)
                .background(Color.ink.opacity(0.045), in: RoundedRectangle(cornerRadius: 11))
        }
    }

    private var divider: some View { Color.line.frame(height: 1) }

    private func help(_ value: String) -> some View {
        Text(value).font(.system(size: 10.5, weight: .regular)).foregroundStyle(Color.muted)
            .fixedSize(horizontal: false, vertical: true)
    }

    private func segments(_ selection: Binding<String>, _ items: [(String, String)]) -> some View {
        HStack(spacing: 0) {
            ForEach(items, id: \.0) { item in
                let selected = item.0 == selection.wrappedValue
                Button { selection.wrappedValue = item.0 } label: {
                    Text(item.1).font(.system(size: 10.8, weight: .semibold))
                        .lineLimit(1).minimumScaleFactor(0.75)
                        .foregroundStyle(selected ? Color.ink : .muted)
                        .frame(maxWidth: .infinity).frame(height: 22)
                        .background(selected ? (scheme == .dark ? Color.white.opacity(0.14) : (model.glassBackground ? Color.white.opacity(0.78) : .white)) : .clear,
                                    in: RoundedRectangle(cornerRadius: 5))
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain).accessibilityAddTraits(selected ? .isSelected : [])
            }
        }.padding(3).background(Color.ink.opacity(0.06), in: RoundedRectangle(cornerRadius: 7))
    }

    private func toggle(_ title: String, isOn: Binding<Bool>) -> some View {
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
                segments(binding(\.theme, "system"), [
                    ("system", t("System","系统")),
                    ("light", t("Light","浅色")),
                    ("dark", t("Dark","深色")),
                    ("gray", t("Gray","灰色"))
                ])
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
                    Button { model.change { $0.visualTheme = theme.rawValue } } label: {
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
                Picker("", selection: Binding(get: { model.language }, set: { language in
                    model.change { $0.language = language }
                })) {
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
                    Text(t("System", "跟随系统")).tag(0)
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
                    segments(Binding(
                        get: { settings[styleFor: object].rawValue },
                        set: { value in
                            guard let style = InsightStyle(rawValue: value) else { return }
                            model.change { $0[styleFor: object] = style }
                        }
                    ), [(InsightStyle.list.rawValue, t("List", "纯列表")),
                        (InsightStyle.pie.rawValue, t("Pie chart", "饼状图"))])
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

    private var statusBar: some View {
        let preview = StatusBarPresentation.resolve(dashboard: model.dashboard, settings: settings)
        let previewTitle = preview.title.isEmpty && mode != "icon_only" ? StatusBarPresentation.placeholder : preview.title
        return section(t("STATUS BAR", "菜单栏")) {
            HStack {
                help(t("Preview", "预览"))
                Spacer()
                if preview.showsIcon, let glyph = NSImage(named: "toki-template") {
                    Image(nsImage: glyph).renderingMode(.template).resizable().frame(width: 18, height: 18)
                        .foregroundStyle(preview.iconSeverity.alertColor ?? Color.ink)
                }
                if !previewTitle.isEmpty { Text(previewTitle).lineLimit(1).minimumScaleFactor(0.65) }
            }.padding(.horizontal, 8).frame(height: 29).background(Color.ink.opacity(0.045), in: Capsule())
            segments(binding(\.titleMode, "token"), [
                ("token","Token"), ("plan",t("Plan","额度")), ("combined",t("Both","组合")),
                ("alerts",t("Alerts","预警")), ("icon_only",t("Icon","图标"))
            ])
            toggle(t("Show toucan icon", "显示大嘴鸟图标"), isOn: binding(\.statusBarShowIcon, true))
            if settings.showsStatusBarIcon {
                help(t("The toucan shows the highest alert across visible quotas.", "大嘴鸟颜色反映可见额度中最高的预警级别。"))
            }
            if mode == "token" || mode == "plan" {
                HStack {
                    Text(t("Width", "宽度"))
                    Spacer()
                    segments(binding(\.widthMode, "short"), [("short",t("Short","短")), ("long",t("Long","长"))])
                        .frame(width: 128)
                }
            }
            if mode == "token" || mode == "combined" {
                divider
                tokenOptions
            }
            if mode == "plan" || mode == "combined" {
                divider
                quotaOptions
                toggle(t("Show provider name", "显示服务商名称"), isOn: binding(\.planTitleShowProvider, false))
            }
            if mode == "alerts" { help(t("Counts visible quotas with a warning or critical alert.", "统计可见额度中达到预警阈值的项目。")) }
            if mode == "icon_only" {
                help(settings.showsStatusBarIcon
                     ? t("Show only the Toki icon.", "仅显示 Toki 图标。")
                     : t("Toucan icon is hidden. Showing quota or usage text while keeping Icon mode selected.",
                         "已隐藏大嘴鸟图标，当前改显示用量份额（仍保留“图标”模式设置）。"))
            }
        }
    }

    private var tokenOptions: some View {
        let options = [("today_tokens",t("Today’s tokens","今日 Token")), ("seven_day_tokens",t("7-day tokens","近 7 天 Token")),
                       ("all_time_tokens",t("All-time tokens","全部 Token")), ("today_cost",t("Today’s cost","今日费用")),
                       ("seven_day_cost",t("7-day cost","近 7 天费用"))]
        let selected = settings.statusMetrics
        return VStack(alignment: .leading, spacing: 8) {
            help(long ? t("Token metrics · up to 3", "用量指标 · 最多 3 项") : t("Token metric", "用量指标"))
            ForEach(options, id: \.0) { option in
                choice(option.1, value: option.0, selected: selected) { values in
                    model.change {
                        if settings.widthMode == "long" { $0.tokenLongMetrics = values }
                        else { $0.tokenShortMetric = values.first }
                    }
                }
            }
        }
    }

    private var quotaOptions: some View {
        typealias Selection = Preferences.Selection
        let standard = Selection(provider: "auto", quota: "auto")
        let selected = settings.statusQuotas
        let defaults = [(standard, t("Most used", "已用比例最高")),
                        (Selection(provider: "auto", quota: "seven_day"), t("Weekly", "周额度")),
                        (Selection(provider: "auto", quota: "five_hour"), t("5 hours", "5 小时"))]
        var options = long && !selected.contains(standard) ? Array(defaults.dropFirst()) : defaults
        for provider in model.dashboard?.providers ?? [] {
            for meter in provider.meters {
                options.append((Selection(provider: provider.id, quota: meter.canonicalKey), provider.displayName + " · " + meter.name))
            }
        }
        for existing in selected where !options.contains(where: { $0.0 == existing }) {
            options.append((existing, existing.provider + " · " + existing.quota))
        }
        return VStack(alignment: .leading, spacing: 8) {
            help(long ? t("Quota windows · up to 3", "额度窗口 · 最多 3 项") : t("Quota window", "额度窗口"))
            ForEach(options.indices, id: \.self) { i in
                choice(options[i].1, value: options[i].0, selected: selected) { values in
                    model.change {
                        if settings.widthMode == "long" && values != [standard] {
                            $0.planLongSelections = values.filter { $0.quota != "auto" }
                        } else {
                            if settings.widthMode == "long" { $0.planLongSelections = [] }
                            $0.planShortSelection = values.first
                        }
                    }
                }
            }
        }
    }

    private func choice<T: Hashable>(_ name: String, value: T, selected: [T], save: @escaping ([T]) -> Void) -> some View {
        let checked = selected.contains(value)
        return Button {
            if !long { save([value]) }
            else if checked && selected.count > 1 { save(selected.filter { $0 != value }) }
            else if !checked && selected.count < 3 { save(selected + [value]) }
        } label: {
            HStack {
                Image(systemName: long ? (checked ? "checkmark.square.fill" : "square") :
                        (checked ? "largecircle.fill.circle" : "circle"))
                    .foregroundStyle(checked ? accent : Color.muted)
                Text(name)
                Spacer()
                if long, let i = selected.firstIndex(of: value) { Text("\(i + 1)").foregroundStyle(Color.muted) }
            }.contentShape(Rectangle())
        }.buttonStyle(.plain).disabled(long && !checked && selected.count >= 3)
    }
}

private extension SettingsPage {
    var providerIDs: [String] {
        let candidates = (settings.providerOrder ?? []) + (model.dashboard?.snapshot.quotas ?? []).map(\.id)
        var seen = Set<String>()
        return candidates.filter { knownProviders[$0] != nil && seen.insert($0).inserted } +
            knownProviders.keys.sorted().filter { !seen.contains($0) }
    }

    var knownProviders: [String: String] {
        ["codex": "Codex", "antigravity": "AntiGravity", "claude_code": "Claude Code",
         "cursor": "Cursor", "kimi_code": "Kimi Code", "grok": "Grok",
         "copilot": "GitHub Copilot", "windsurf": "Windsurf", "zed": "Zed",
         "openrouter": "OpenRouter", "zai": "Z.ai", "trae": "Trae", "workbuddy": "WorkBuddy"]
    }

    private func thresholdBinding(_ display: KeyPath<QuotaThresholds, Int>,
                                  _ stored: WritableKeyPath<Preferences, Int?>) -> Binding<Int> {
        Binding(get: { settings.quotaThresholds[keyPath: display] }, set: { value in
            let used = settings.quotaThresholds.usedPercent(forDisplay: value)
            model.change { $0[keyPath: stored] = used }
        })
    }

    var providers: some View {
        let ids = providerIDs
        let visible = settings.visibleProviders ?? model.dashboard?.providers.map(\.id) ?? []
        return section(t("PROVIDER QUOTA", "服务额度")) {
            HStack {
                Text(t("Display", "显示方式"))
                Spacer()
                segments(binding(\.planValueSemantics, "remaining"),
                         [("remaining",t("Remaining","剩余")), ("used",t("Used","已用"))])
                    .frame(width: 162)
            }
            divider
            HStack {
                let thresholds = settings.quotaThresholds
                let comparison = settings.used ? "≥" : "≤"
                Stepper(t("Warn", "预警") + " \(comparison) \(thresholds.warning)%",
                        value: thresholdBinding(\.warning, \.warningPercent), in: thresholds.warningRange)
                    .foregroundStyle(Color.fresh)
                Spacer(minLength: 8)
                Stepper(t("Critical", "严重") + " \(comparison) \(thresholds.critical)%",
                        value: thresholdBinding(\.critical, \.criticalPercent), in: thresholds.criticalRange)
                    .foregroundStyle(Color.dangerInk)
            }
            divider
            help(t("Providers · Drag to reorder · Click key to configure credentials", "服务商 · 拖动排序 · 点击钥匙图标配置密钥/认证头"))
            ForEach(ids, id: \.self) { id in
                let index = ids.firstIndex(of: id) ?? 0
                let spec = ProviderCredentialSpec.catalog[id]
                let configured = credentialsDoc.providers[id]?.hasSecret == true
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 7) {
                        Image(systemName: "line.3.horizontal").foregroundStyle(Color.muted)
                        Text(knownProviders[id] ?? id)
                        if spec != nil && configured {
                            Circle().fill(accent).frame(width: 5, height: 5)
                                .help(t("Custom credentials saved", "已配置自定义凭据"))
                        }
                        Spacer()
                        if spec != nil {
                            Button {
                                expandedCredentialID = expandedCredentialID == id ? nil : id
                            } label: {
                                Image(systemName: configured ? "key.fill" : "key")
                                    .foregroundStyle(expandedCredentialID == id || configured ? accent : Color.muted)
                            }
                            .accessibilityLabel(t("Credentials", "密钥与认证"))
                            .help(t("Configure API key / token / headers", "配置 API Key / Token / 认证头"))
                        }
                        Button { move(id, to: index - 1) } label: { Image(systemName: "chevron.up") }
                            .disabled(index == 0).accessibilityLabel(t("Move up", "上移"))
                        Button { move(id, to: index + 1) } label: { Image(systemName: "chevron.down") }
                            .disabled(index == ids.count - 1).accessibilityLabel(t("Move down", "下移"))
                        Toggle(knownProviders[id] ?? id, isOn: Binding(get: { visible.contains(id) }, set: { flag in
                            model.change { $0.visibleProviders = flag ? visible + [id] : visible.filter { $0 != id } }
                        })).labelsHidden()
                    }
                    .buttonStyle(.plain)
                    .contentShape(Rectangle())
                    .draggable(id)
                    .dropDestination(for: String.self) { values, _ in
                        guard let value = values.first, ids.contains(value) else { return false }
                        move(value, to: index)
                        return true
                    }
                    if let spec, expandedCredentialID == id {
                        ProviderCredentialEditor(
                            model: model,
                            spec: spec,
                            existing: credentialsDoc.providers[id] ?? ProviderCredentialEntry()
                        ) { updated in
                            if let updated { credentialsDoc.providers[id] = updated }
                            else { credentialsDoc.providers.removeValue(forKey: id) }
                        }
                    }
                }
            }
        }
    }

    func move(_ item: String, to index: Int) {
        var ids = providerIDs
        guard ids.indices.contains(index), let start = ids.firstIndex(of: item) else { return }
        ids.remove(at: start)
        ids.insert(item, at: index)
        model.change { $0.providerOrder = ids }
    }

    var window: some View {
        section(t("WINDOW & SYNC", "窗口与同步")) {
            toggle(t("Keep on top", "窗口置顶"), isOn: Binding(
                get: { model.pinned }, set: { model.setPinned($0) }))
            divider
            toggle(t("Open with shortcut", "全局快捷键"), isOn: Binding(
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
                let intervals = Set([30,60,300,600,900,1800,3600,settings.refreshSeconds ?? 300]).sorted()
                Picker("", selection: binding(\.refreshSeconds, 300)) {
                    ForEach(intervals, id: \.self) { seconds in
                        Text(seconds % 60 == 0 ? t("\(seconds / 60) min", "\(seconds / 60) 分钟")
                             : t("\(seconds) sec", "\(seconds) 秒")).tag(seconds)
                    }
                }.labelsHidden().frame(width: 112)
            }
            if model.readOnly { help(t("Read-only snapshot", "只读快照")) }
        }
    }

    func saveShortcut() {
        let key = shortcut.replacingOccurrences(of: " ", with: "")
        model.change { $0.popoverHotkey = key; $0.popoverHotkeyEnabled = true }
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
        Button { model.settingsSection = section } label: {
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
                toggle(t("Launch at login", "登录时启动"), isOn: Binding(
                    get: { model.loginStatus == .enabled }, set: { model.setLogin($0) }))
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
            toggle(t("Use sample data", "使用示例数据"), isOn: Binding(
                get: { model.sample }, set: { model.reload(useSample: $0) }))
            if model.sample {
                help(t("Demo changes are temporary. Proxy controls are disabled.", "示例设置仅本次有效，代理控制已禁用。"))
            }
            Button(t("Reset display and window settings", "还原显示和窗口设置")) {
                model.change { $0 = Preferences() }
            }
            .buttonStyle(.plain).foregroundStyle(accent)
        }
    }
}
