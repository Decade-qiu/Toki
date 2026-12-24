import SwiftUI

extension Panel {
    var endpoints: some View {
        Group {
            HStack {
                heading(t("Proxy endpoints", "代理节点") + " · \(m.config.endpoints.count)")
                Spacer()
                Button(t("Test all", "全部测试")) { m.probe(m.config.endpoints, user: true) }
                    .disabled(locked || m.config.endpoints.isEmpty || !m.probing.isEmpty)
            }
            if !m.config.endpoints.isEmpty {
                card {
                    ForEach(m.config.endpoints) { node in
                        if node.id != m.config.endpoints.first?.id { line }
                        endpointRow(node)
                    }
                }
            }
            action(t("Add endpoint", "添加节点"), "plus", perform: add).disabled(locked)
            Button {
                detail = .system
            } label: {
                HStack {
                    Image(systemName: "square.and.arrow.down")
                    Text(t("Import macOS proxy", "从 macOS 系统代理导入"))
                    Spacer()
                    chevron
                }.contentShape(Rectangle()).padding(.horizontal, 4)
            }.buttonStyle(.plain).disabled(locked)
            Button {
                detail = .clash
            } label: {
                HStack {
                    Image(systemName: "arrow.triangle.branch")
                    Text(t("Import from Clash", "从 Clash 导入节点"))
                    Spacer()
                    chevron
                }.contentShape(Rectangle()).padding(.horizontal, 4)
            }.buttonStyle(.plain).disabled(locked)
        }
    }

    func endpointRow(_ node: Endpoint) -> some View {
        HStack(spacing: 8) {
            Button {
                detail = .endpoint(node)
            } label: {
                HStack(spacing: 10) {
                    icon("server.rack")
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(spacing: 4) {
                            Text(node.name).fontWeight(.semibold).lineLimit(1)
                            if m.config.defaultEndpointID == node.id {
                                badge(t("Default", "默认"))
                            }
                        }
                        Text(node.address).font(.system(size: 11.5, design: .monospaced))
                            .foregroundStyle(p.textSecondary).lineLimit(1).truncationMode(.middle)
                        if let binding = node.clashBinding {
                            HStack(spacing: 4) {
                                Image(systemName: "arrow.triangle.branch").font(.system(size: 9.5))
                                Text("Clash · \(binding.proxyName)").lineLimit(1)
                            }
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(p.accent)
                        }
                        hint(node.kind.label + "  ·  " + t("Apps", "应用") + " \(m.config.users(node.id).count)")
                    }
                    Spacer(minLength: 0)
                }.contentShape(Rectangle())
            }.buttonStyle(.plain)
            if m.probing.contains(node.id) {
                ProgressView().controlSize(.small)
            } else {
                Button {
                    m.probe([node], user: true)
                } label: {
                    let result = m.checks[node.id]
                    let tint = result?.ok == false ? Color.orange : p.accent
                    HStack(spacing: 4) {
                        if let result {
                            Circle().fill(result.ok ? Color.green : Color.orange).frame(width: 6, height: 6)
                        }
                        Text(result.map { m.text($0.message) } ?? t("Test", "测试"))
                            .monospacedDigit().lineLimit(2)
                    }.font(.system(size: 11.5, weight: .medium))
                        .padding(.horizontal, 8).padding(.vertical, 5)
                        .background(tint.opacity(0.09), in: RoundedRectangle(cornerRadius: 8))
                        .frame(maxWidth: 88, alignment: .trailing)
                }.buttonStyle(.plain).disabled(locked).help(t("Test", "测试"))
            }
            Button {
                detail = .endpoint(node)
            } label: {
                chevron
            }.buttonStyle(.plain)
        }
        .padding(.vertical, 13)
        .contextMenu {
            Button(t("Set as default", "设为默认节点")) { update { $0.defaultEndpointID = node.id } }.disabled(locked)
            Button(t("Duplicate", "复制节点")) {
                var copy = node
                copy.id = UUID()
                copy.name += " 2"
                copy.username = nil
                copy.credentialID = nil
                copy.clashBinding = nil
                detail = .endpoint(copy)
            }.disabled(locked)
        }
    }

    var systemProxies: some View {
        let nodes = SystemProxy.endpoints()
        return VStack(alignment: .leading, spacing: 14) {
            hint(
                t(
                    "Import a fixed server as a copy. PAC scripts and system settings are left untouched.",
                    "只导入固定服务器的副本，不执行 PAC 脚本，也不会更改系统网络设置。"))
            if nodes.isEmpty { Text(t("No fixed system proxy found.", "没有检测到固定的系统代理。")) }
            ForEach(nodes) { node in
                Button {
                    detail = .endpoint(node)
                } label: {
                    card { row(node.name, node.address) }
                }.buttonStyle(.plain)
            }
        }
    }
}

struct EndpointEditor: View {
    @ObservedObject var m: Model
    let panel: Panel
    let initial: Endpoint
    @State private var draft: Endpoint
    @State private var port: String
    @State private var preferred: Bool
    @State private var auth: Bool
    @State private var user: String
    @State private var password = ""
    @State private var error: ProxyIssue?
    @State private var result: ProbeResult?
    @State private var testing = false
    @State private var removing = false
    init(m: Model, panel: Panel, initial: Endpoint) {
        self.m = m
        self.panel = panel
        self.initial = initial
        _draft = State(initialValue: initial)
        _port = State(initialValue: String(initial.port))
        _preferred = State(initialValue: m.config.defaultEndpointID == nil || initial.id == m.config.defaultEndpointID)
        _auth = State(initialValue: initial.username != nil)
        _user = State(initialValue: initial.username ?? "")
    }
    func t(_ en: String, _ zh: String) -> String { m.t(en, zh) }
    var existing: Bool { m.config.endpoint(initial.id) != nil }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            panel.card {
                field(t("Name", "名称"), "Local SOCKS5", $draft.name)
                panel.line
                panel.choice(t("Protocol", "代理协议"), selection: $draft.kind) {
                    ForEach(EndpointKind.allCases, id: \.self) { Text($0.label).tag($0) }
                }.pickerStyle(.segmented).padding(.vertical, 9)
                panel.line
                field(t("Host", "服务器"), "127.0.0.1", $draft.host)
                panel.line
                field(t("Port", "端口"), "1080", $port)
            }
            panel.card {
                panel.toggleRow(t("Authentication", "身份认证"), $auth)
                if auth {
                    panel.line
                    field(t("Username", "用户名"), "", $user)
                    panel.line
                    LabeledContent(t("Password", "密码")) {
                        SecureField(initial.credentialID == nil ? "" : t("Unchanged", "留空保留原密码"), text: $password)
                            .multilineTextAlignment(.trailing).textFieldStyle(.plain)
                    }.frame(height: 36)
                }
                panel.line
                panel.toggleRow(t("Default for new apps", "设为新应用的默认节点"), $preferred)
                    .disabled(m.config.defaultEndpointID == nil || m.config.defaultEndpointID == draft.id)
            }
            if auth {
                panel.hint(
                    t(
                        "Credentials are kept in Keychain. Use only trusted networks and servers. Proxy authentication is unencrypted.",
                        "密码保存在钥匙串中。代理认证未加密，请仅使用可信网络和节点。"))
            }
            if let binding = draft.clashBinding {
                panel.hint(t("Managed by Clash sync", "由 Clash 自动同步管理") + " · \(binding.proxyName) (\(binding.listenerName))")
            }
            let names = m.config.users(draft.id).map(\.name)
            if !names.isEmpty { panel.hint(t("Used by ", "引用应用 · ") + names.joined(separator: ", ")) }
            HStack {
                Button(t("Test connection", "测试连接")) { test() }.disabled(testing || panel.locked)
                Spacer()
                if testing {
                    ProgressView().controlSize(.small)
                } else if let result {
                    Text(m.text(result.message)).foregroundStyle(result.ok ? panel.p.accent : .orange)
                }
            }
            panel.editorFooter(error, remove: existing ? { removing = true } : nil, save: save)
        }
        .disabled(testing)
        .onChange(of: draft) { _ in result = nil }
        .onChange(of: [port, user, password, String(auth)]) { _ in result = nil }
        .confirmationDialog(t("Remove this endpoint?", "确定移除此节点？"), isPresented: $removing) {
            Button(t("Remove", "移除"), role: .destructive) {
                do {
                    var config = m.config
                    try config.remove(draft.id)
                    try m.save(config)
                    panel.close()
                } catch { self.error = error as? ProxyIssue ?? .invalid }
            }
        }
    }

    func field(_ title: String, _ placeholder: String, _ value: Binding<String>) -> some View {
        HStack {
            Text(title).frame(minWidth: 60, alignment: .leading)
            TextField(placeholder, text: value).multilineTextAlignment(.trailing).textFieldStyle(.plain)
        }.frame(height: 37)
    }

    func node(testOnly: Bool = false) throws -> Endpoint {
        var node = draft
        node.name = node.name.trimmingCharacters(in: .whitespacesAndNewlines)
        if testOnly && node.name.isEmpty { node.name = "Test" }
        node.host = node.host.trimmingCharacters(in: .whitespacesAndNewlines)
        node.port = Int(port) ?? 0
        node.username = auth ? user : nil
        node.credentialID = auth ? (password.isEmpty ? initial.credentialID : UUID()) : nil
        if auth && password.isEmpty && (node.logLabel != initial.logLabel || user != initial.username) {
            throw ProxyIssue("Re-enter the password for this server.", "请为此服务器重新输入密码。")
        }
        try node.validate()
        return node
    }

    func test() {
        do {
            let node = try node(testOnly: true)
            testing = true
            error = nil
            Task {
                result = await m.test(node, password: auth && !password.isEmpty ? password : nil)
                testing = false
            }
        } catch { self.error = error as? ProxyIssue ?? .invalid }
    }
    func save() {
        do {
            let node = try node()
            var config = m.config
            config.put(node, preferred: preferred)
            try m.save(config, secret: node.credentialID.flatMap { password.isEmpty ? nil : ($0, password) })
            panel.close()
        } catch { self.error = error as? ProxyIssue ?? .invalid }
    }
}
