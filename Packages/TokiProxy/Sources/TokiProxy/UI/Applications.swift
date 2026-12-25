import AppKit
import SwiftUI

extension Panel {
    private var overview: some View {
        let running = m.phase == .running
        let apps = m.config.active
        let rules = apps.flatMap(\.rules).filter(\.enabled).count
        let tint = m.needsAttention ? Color.orange : p.accent
        let shape = RoundedRectangle(cornerRadius: 15, style: .continuous)
        return VStack(spacing: 12) {
            HStack(spacing: 11) {
                ZStack {
                    Circle().fill(tint.opacity(0.12))
                    if m.phase.busy {
                        ProgressView().controlSize(.small)
                    } else {
                        Image(systemName: m.needsAttention ? "exclamationmark.triangle" : "arrow.triangle.branch")
                            .font(.system(size: 18, weight: .semibold)).foregroundStyle(tint)
                    }
                }.frame(width: 38, height: 38)
                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 6) {
                        Text(m.status).font(.system(size: 16, weight: .semibold))
                        if running { Circle().fill(m.needsAttention ? .orange : .green).frame(width: 7, height: 7) }
                    }
                    let status = running ? t("Active rules", "生效规则") : t("Configured rules", "已配置规则")
                    hint(t("Apps", "应用") + " \(apps.count)   ·   " + status + " \(rules)")
                }
                Spacer(minLength: 2)
                Toggle("Proxy", isOn: Binding(get: { m.enabled }, set: { $0 ? m.start() : m.stop() }))
                    .labelsHidden().toggleStyle(.switch)
                    .disabled(m.simulated || m.phase == .stopping || (!m.enabled && apps.isEmpty))
            }
            if m.session.started != nil {
                line
                Button {
                    m.activityKind = nil
                    m.activityApp = nil
                    m.selectedTab = .activity
                } label: {
                    HStack(spacing: 6) {
                        Text(running ? t("Current session", "本次会话") : t("Last session", "上次会话"))
                            .foregroundStyle(p.textSecondary).lineLimit(2)
                        Spacer(minLength: 0)
                        Image(systemName: "arrow.left.arrow.right").foregroundStyle(tint)
                        Text(m.session.count.formatted()).monospacedDigit()
                            .accessibilityLabel(t("Total TCP connections", "累计转发连接数") + " \(m.session.count)")
                        Image(systemName: "clock").foregroundStyle(tint).padding(.leading, 6)
                        sessionTime
                        chevron.padding(.leading, 4)
                    }.font(.system(size: 12, weight: .medium)).contentShape(Rectangle())
                }.buttonStyle(.plain).help(t("Activity", "日志"))
            }
        }
        .padding(14)
        .background(
            LinearGradient(
                colors: [tint.opacity(0.13), tint.opacity(0.045)],
                startPoint: .topLeading, endPoint: .bottomTrailing), in: shape
        )
        .overlay(shape.strokeBorder(tint.opacity(0.14), lineWidth: 1))
    }

    var apps: some View {
        let config = m.config
        return Group {
            overview
            if m.environment.issue != nil {
                Button {
                    m.selectedTab = .settings
                } label: {
                    Label(t("Check ProxyBridge settings", "检查 ProxyBridge 设置"), systemImage: "exclamationmark.triangle")
                }.buttonStyle(.plain).foregroundStyle(.orange)
            }
            if config.applications.isEmpty {
                VStack(spacing: 10) {
                    Image(systemName: "square.stack.3d.up").font(.system(size: 30)).foregroundStyle(p.accent)
                    Text(t("Route apps individually", "为应用配置代理")).font(.headline)
                    hint(
                        t(
                            "Add a proxy endpoint, then choose an app and its TCP rules.",
                            "添加代理节点后，选择应用并设置 TCP 转发规则。"))
                }.multilineTextAlignment(.center).frame(maxWidth: .infinity).padding(.vertical, 38)
            } else {
                heading(t("Configured apps", "已配置应用") + " · \(config.applications.count)")
                card {
                    ForEach(config.applications) { app in
                        if app.id != config.applications.first?.id { line }
                        applicationRow(app)
                    }
                }
            }
            if config.applications.count == 1, let node = config.used.first, config.used.count == 1 {
                Button {
                    m.selectedTab = .endpoints
                } label: {
                    HStack(spacing: 8) {
                        Image(systemName: "server.rack").foregroundStyle(p.accent)
                        Text(node.kind.label).fontWeight(.medium)
                        Text(node.address).lineLimit(1).truncationMode(.middle).foregroundStyle(p.textSecondary)
                        Spacer(minLength: 0)
                        if let check = m.checks[node.id] {
                            Text(m.text(check.message)).monospacedDigit()
                                .foregroundStyle(check.ok ? p.accent : Color.orange)
                        }
                        chevron
                    }.font(.system(size: 12)).padding(.horizontal, 10).frame(minHeight: 25).contentShape(Rectangle())
                }.buttonStyle(.plain).help(t("Endpoints", "节点"))
            }
            action(config.endpoints.isEmpty ? t("Add endpoint", "添加节点") : t("Add app", "添加应用"), "plus", perform: add)
                .disabled(locked)
            if config.endpoints.isEmpty {
                Button(t("Import macOS proxy", "从 macOS 系统代理导入")) { detail = .system }
                    .buttonStyle(.plain).frame(maxWidth: .infinity).disabled(locked)
            }
        }
    }

    @ViewBuilder func appIcon(_ app: ProxyApplication) -> some View {
        if let image = AppIconCache.icon(forPath: app.path) {
            Image(nsImage: image)
                .resizable().frame(width: 34, height: 34)
        } else {
            Text(String(app.name.prefix(1)).uppercased()).font(.system(size: 17, weight: .semibold, design: .rounded))
                .foregroundStyle(p.accent).frame(width: 34, height: 34)
                .background(p.accent.opacity(0.12), in: RoundedRectangle(cornerRadius: 9))
        }
    }

    func applicationRow(_ app: ProxyApplication) -> some View {
        let rules = app.rules.filter(\.enabled)
        let ids = Set(rules.map { $0.endpointID ?? app.endpointID })
        let bad = ids.contains { m.checks[$0]?.ok == false }
        let name = ids.count > 1 ? t("Multiple endpoints", "多个节点") : m.config.endpoint(ids.first ?? app.endpointID)?.name ?? "—"
        let summary = rules.count == 1 ? "TCP " + rules[0].ports : t("Rules", "规则") + " \(rules.count)"
        return HStack(spacing: 9) {
            Button {
                detail = .app(app)
            } label: {
                HStack(spacing: 10) {
                    appIcon(app)
                    VStack(alignment: .leading, spacing: 5) {
                        HStack(spacing: 6) {
                            Text(app.name).fontWeight(.semibold).lineLimit(1)
                            if m.runningApps.contains(app.id) {
                                badge(t("Open", "运行中"))
                            }
                        }
                        Text(name + "  ·  " + summary).font(.system(size: 11.5))
                            .foregroundStyle(bad ? Color.orange : p.textSecondary).lineLimit(1)
                        if bad { hint(t("Endpoint unavailable", "节点不可用")) }
                    }
                    Spacer(minLength: 0)
                    if m.phase == .running, app.enabled, let count = m.session.counts[app.id] {
                        Label(count.formatted(), systemImage: "arrow.left.arrow.right")
                            .font(.caption).monospacedDigit().foregroundStyle(p.accent)
                            .help(t("Total TCP connections", "累计转发连接数"))
                    }
                    chevron
                }.contentShape(Rectangle())
            }.buttonStyle(.plain)
            Toggle(
                app.name,
                isOn: Binding(
                    get: { app.enabled },
                    set: { enabled in
                        update { config in
                            if let i = config.applications.firstIndex(where: { $0.id == app.id }) {
                                config.applications[i].enabled = enabled
                            }
                        }
                    })
            ).toggleStyle(.switch).controlSize(.small).labelsHidden().disabled(locked)
        }.padding(.vertical, 13)
            .contextMenu {
                Button(t("Open app", "打开应用")) {
                    if let target = AppCatalog.resolve(app) {
                        NSWorkspace.shared.openApplication(at: URL(fileURLWithPath: target.path), configuration: .init()) { _, problem in
                            if problem != nil { DispatchQueue.main.async { error = .invalid } }
                        }
                    } else {
                        error = .init("App not found", "未找到应用")
                    }
                }.disabled(m.simulated)
                Button(t("Edit", "编辑")) { detail = .app(app) }
                Menu(t("Endpoint", "代理节点")) {
                    ForEach(m.config.endpoints) { node in
                        Button {
                            update { config in
                                if let index = config.applications.firstIndex(where: { $0.id == app.id }) {
                                    config.applications[index].endpointID = node.id
                                }
                            }
                        } label: {
                            if node.id == app.endpointID { Label(node.name, systemImage: "checkmark") } else { Text(node.name) }
                        }
                    }
                }.disabled(locked)
                Button(t("Activity", "日志")) {
                    m.activityKind = nil
                    m.activityApp = app.id
                    m.selectedTab = .activity
                }
            }
    }
}

struct ApplicationPicker: View {
    @ObservedObject var m: Model
    let panel: Panel
    var catalog = false
    @State private var apps = [ProxyApplication]()
    @State private var query = ""
    @State private var importer = false
    @State private var invalid = false

    @ViewBuilder func pickerRow(_ app: ProxyApplication) -> some View {
        let configured = m.config.applications.first { $0.id == app.id }
        Button {
            panel.detail = .app(configured ?? app)
        } label: {
            HStack {
                panel.appIcon(app)
                Text(app.name).lineLimit(1)
                Spacer()
                if configured != nil {
                    Text(m.t("Configured", "已添加")).font(.caption).foregroundStyle(panel.p.accent)
                } else if m.config.defaultEndpointID != nil {
                    Image(systemName: "plus").foregroundStyle(panel.p.accent)
                }
            }.padding(.vertical, 6).contentShape(Rectangle())
        }.buttonStyle(.plain).disabled(m.config.defaultEndpointID == nil)
        panel.line
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            TextField(m.t("Search installed apps", "搜索已安装应用"), text: $query).textFieldStyle(.roundedBorder)
            if catalog {
                panel.hint(
                    m.t(
                        "Installed apps with a selectable bundle ID. Helper processes may use a different ID. Routing is not verified for every app.",
                        "列出本机可按应用标识配置的应用。辅助进程可能使用其他标识，实际转发效果需逐一验证。"))
            } else {
                Button(m.t("Choose an app in Finder…", "从 Finder 选择应用…")) { importer = true }
            }
            if invalid { Text(m.t("Unavailable or already added.", "应用不可用或已添加。")).foregroundStyle(.orange) }
            let filtered = apps.filter { query.isEmpty || $0.name.localizedCaseInsensitiveContains(query) || $0.id.localizedCaseInsensitiveContains(query) }
            LazyVStack(alignment: .leading, spacing: 0) {
                ForEach([true, false], id: \.self) { suggested in
                    let section = filtered.filter { $0.suggested == suggested }
                    if !section.isEmpty {
                        panel.heading(suggested ? m.t("Suggested apps", "推荐应用") : m.t("Other apps", "其他应用"))
                            .padding(.vertical, 8)
                    }
                    ForEach(section) { app in
                        pickerRow(app)
                    }
                }
            }
            if filtered.isEmpty { panel.hint(m.t("No apps found", "未找到应用")) }

        }.task {
            guard !m.simulated else {
                apps = m.config.applications
                return
            }
            let id = m.config.defaultEndpointID ?? UUID()
            let ports = m.config.defaultPorts
            let all = await Task.detached { AppCatalog.installed(endpoint: id, ports: ports) }.value
            let configured = Set(m.config.applications.map(\.id))
            apps = catalog ? all : all.filter { !configured.contains($0.id) }
        }
        .fileImporter(isPresented: $importer, allowedContentTypes: [.applicationBundle]) { result in
            guard case .success(let url) = result else { return }
            guard let id = m.config.defaultEndpointID,
                let app = AppCatalog.application(url, endpoint: id, ports: m.config.defaultPorts),
                !m.config.applications.contains(where: { $0.id == app.id })
            else {
                invalid = true
                return
            }
            panel.detail = .app(app)
        }
    }
}

private struct HelperDisclosureStyle: DisclosureGroupStyle {
    func makeBody(configuration: Configuration) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Button {
                configuration.isExpanded.toggle()
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: configuration.isExpanded ? "chevron.down" : "chevron.right")
                        .font(.system(size: 11, weight: .semibold)).frame(width: 14)
                        .accessibilityHidden(true)
                    configuration.label
                    Spacer(minLength: 0)
                }
                .frame(maxWidth: .infinity, minHeight: 34, alignment: .leading)
                .contentShape(Rectangle())
            }.buttonStyle(.plain)
            if configuration.isExpanded {
                configuration.content.padding(.leading, 20)
            }
        }
    }
}

struct ApplicationEditor: View {
    @ObservedObject var m: Model
    let panel: Panel
    @State var app: ProxyApplication
    @State private var error: ProxyIssue?
    @State private var removing = false
    @State private var tools = [String]()
    @State private var advanced = false
    var exists: Bool { m.config.applications.contains { $0.id == app.id } }

    private var usesClashEndpoint: Bool {
        if m.config.endpoint(app.endpointID)?.clashBinding != nil { return true }
        return app.rules.contains { $0.enabled && m.config.endpoint($0.endpointID ?? app.endpointID)?.clashBinding != nil }
    }

    private var isBrowserApp: Bool {
        let id = app.id.lowercased()
        let name = app.name.lowercased()
        let browserIDs = [
            "com.google.chrome", "com.brave.browser", "com.microsoft.edgemac",
            "company.thebrowser.browser", "com.vivaldi.vivaldi", "org.chromium.chromium",
            "com.operasoftware.opera", "org.mozilla.firefox", "com.apple.safari",
        ]
        if browserIDs.contains(where: { id.hasPrefix($0) }) { return true }
        return ["chrome", "edge", "brave", "vivaldi", "chromium", "firefox", "safari"].contains { name.contains($0) }
    }

    private var recommendedNetworkHelper: String? {
        let expected = app.executable + " Helper"
        return tools.first { ($0 as NSString).lastPathComponent == expected }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                panel.appIcon(app)
                VStack(alignment: .leading, spacing: 3) {
                    Text(app.name).font(.headline)
                    panel.hint(app.id)
                }
                Spacer()
                Toggle(m.t("Enable", "启用"), isOn: $app.enabled).labelsHidden().toggleStyle(.switch)
            }
            panel.card {
                panel.choice(m.t("Endpoint", "代理节点"), selection: $app.endpointID) {
                    ForEach(m.config.endpoints) { Text($0.name).tag($0.id) }
                }.padding(.vertical, 9)
                panel.line
                panel.toggleRow(m.t("Start proxy when app opens", "随应用启动代理"), $app.follow)
            }
            if app.follow {
                panel.toggleRow(
                    m.t("Stop after last followed app exits", "最后一个跟随应用退出时停止"),
                    Binding(get: { app.stopOnExit ?? true }, set: { app.stopOnExit = $0 }))
                panel.hint(m.t("Starts all enabled rules. Manual sessions stay on.", "启动全部已启用规则，手动开启的代理不会自动停止。"))
            }
            if usesClashEndpoint && isBrowserApp && !tools.isEmpty && app.helpers.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    Label(
                        m.t(
                            "Browsers like Chrome send network requests from a Helper process. Select its Helper below so Clash PROCESS-NAME rules match reliably.",
                            "Chrome 等浏览器的网络请求由 Helper 进程发出，请勾选下方辅助进程（如 {app} Helper）以确保命中 Clash 独立节点。"
                        )
                        .replacingOccurrences(of: "{app}", with: app.executable),
                        systemImage: "info.circle"
                    )
                    .font(.system(size: 11.5))
                    .foregroundStyle(panel.p.accent)
                    .fixedSize(horizontal: false, vertical: true)
                    if let helper = recommendedNetworkHelper {
                        Button(
                            m.t("Select {helper}", "一键勾选 {helper}")
                                .replacingOccurrences(of: "{helper}", with: (helper as NSString).lastPathComponent)
                        ) {
                            app.helperPaths = [helper]
                            advanced = true
                        }
                        .font(.system(size: 11.5, weight: .medium))
                    }
                }
                .padding(9)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(panel.p.accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 9))
            }
            if !tools.isEmpty || !app.helpers.isEmpty {
                DisclosureGroup(m.t("Helper processes", "辅助进程") + " · \(app.helpers.count)", isExpanded: $advanced) {
                    VStack(alignment: .leading, spacing: 8) {
                        ForEach(Array(Set(tools + app.helpers)).sorted(), id: \.self) { path in
                            Toggle(
                                isOn: Binding(
                                    get: { app.helpers.contains(path) },
                                    set: { selected in
                                        app.helperPaths = selected ? app.helpers + [path] : app.helpers.filter { $0 != path }
                                    })
                            ) {
                                Text((path as NSString).lastPathComponent).lineLimit(2)
                                    .foregroundStyle(tools.contains(path) ? panel.p.textPrimary : .orange).help(path)
                            }
                        }
                    }.padding(.vertical, 6)
                }.disclosureGroupStyle(HelperDisclosureStyle())
            }
            HStack {
                panel.heading(m.t("TCP forwarding", "TCP 转发规则"))
                Spacer()
                Button(m.t("Add rule", "添加规则")) { app.rules.append(ForwardRule(ports: "")) }
            }
            ForEach($app.rules) { $rule in
                panel.card {
                    HStack {
                        Toggle(m.t("Enabled", "启用"), isOn: $rule.enabled)
                        Spacer()
                        Menu(m.t("Presets", "预设")) {
                            Button("HTTPS · 443") { rule.ports = "443" }
                            Button("Web · 80,443") { rule.ports = "80,443" }
                            Button(m.t("All TCP", "全部 TCP")) { rule.ports = "*" }
                        }.fixedSize()
                        if app.rules.count > 1 {
                            Button {
                                let id = rule.id
                                app.rules.removeAll { $0.id == id }
                            } label: {
                                Image(systemName: "minus.circle")
                            }
                            .buttonStyle(.plain)
                        }
                    }.padding(.vertical, 8)
                    panel.line
                    Grid(alignment: .leading, horizontalSpacing: 10, verticalSpacing: 8) {
                        GridRow {
                            Text(m.t("Target IPs", "目标 IP"))
                            TextField("*", text: $rule.hosts)
                        }
                        GridRow {
                            Text(m.t("TCP ports", "目标端口"))
                            TextField("80,443", text: $rule.ports)
                        }
                    }.padding(.vertical, 8)
                    panel.choice(m.t("Route via", "转发至"), selection: $rule.endpointID) {
                        Text(m.t("App default", "跟随应用")).tag(nil as UUID?)
                        ForEach(m.config.endpoints) { Text($0.name).tag(Optional($0.id)) }
                    }.padding(.bottom, 9)
                }.textFieldStyle(.roundedBorder)
            }
            panel.hint(
                m.t(
                    "Comma-separated IPs and ports, ranges such as 8000-8080, or * for all. DNS and loopback excluded.",
                    "IP 和端口用逗号分隔，端口支持 8000-8080，* 表示全部。不代理 DNS 和本机回环流量。"))
            panel.editorFooter(error, remove: exists ? { removing = true } : nil) { save() }
        }.task(id: app.id) {
            guard !m.simulated else { return }
            let path = app.path
            tools = await Task.detached { EmbeddedTools.candidates(in: path) }.value
        }.confirmationDialog(m.t("Remove app?", "确定移除应用？"), isPresented: $removing) {
            Button(m.t("Remove", "移除"), role: .destructive) { save(remove: true) }
        }
    }

    func save(remove: Bool = false) {
        do {
            var config = m.config
            for i in app.rules.indices {
                app.rules[i].ports = app.rules[i].ports.components(separatedBy: ",").map { $0.trimmingCharacters(in: .whitespaces) }.joined(separator: ",")
                app.rules[i].hosts = app.rules[i].hosts.components(separatedBy: ",").map { $0.trimmingCharacters(in: .whitespaces) }.joined(separator: ",")
            }
            if remove {
                config.applications.removeAll { $0.id == app.id }
            } else if let index = config.applications.firstIndex(where: { $0.id == app.id }) {
                config.applications[index] = app
            } else {
                config.applications.append(app)
            }
            try m.save(config)
            panel.close()
        } catch { self.error = error as? ProxyIssue ?? .invalid }
    }
}
