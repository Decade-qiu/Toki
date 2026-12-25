import SwiftUI

extension Panel {
    func preference<Value>(_ key: WritableKeyPath<ProxyConfiguration, Value>) -> Binding<Value> {
        Binding(get: { m.config[keyPath: key] }, set: { value in update { $0[keyPath: key] = value } })
    }

    var extensionLabel: String {
        switch m.environment.extensionState {
        case .active: return m.phase == .running ? t("Active", "运行中") : t("Authorized", "已授权")
        case .inactive: return t("Disabled", "未启用")
        case .approval: return t("Awaiting approval", "等待授权")
        case .missing: return t("Not detected", "未检测到")
        case .unknown: return t("Checked on start", "启动时确认")
        }
    }

    var settings: some View {
        Group {
            heading(t("Proxy engine", "代理引擎"))
            card {
                HStack(spacing: 10) {
                    icon("network")
                    VStack(alignment: .leading, spacing: 3) {
                        Text("ProxyBridge CLI").fontWeight(.semibold)
                        hint(m.environment.version.map { "v" + $0 } ?? t("Not detected", "未检测到"))
                    }
                    Spacer()
                    if m.inspecting {
                        ProgressView().controlSize(.small)
                    } else if m.environment.signatureOK {
                        Label(t("Verified", "已验证"), systemImage: "checkmark.seal.fill").foregroundStyle(p.accent)
                    }
                }.padding(.vertical, 12)
                if let issue = m.environment.issue {
                    hint(m.text(issue)).padding(.bottom, 10)
                    if m.environment.url == nil {
                        Link(t("Get ProxyBridge", "下载 ProxyBridge"), destination: URL(string: "https://github.com/InterceptSuite/ProxyBridge/releases")!)
                            .padding(.bottom, 10)
                    }
                }
                line
                row(t("Network extension", "网络扩展"), extensionLabel)
                if m.environment.extensionState == .approval || m.environment.extensionState == .inactive {
                    Button(t("Open System Settings", "打开系统设置")) {
                        NSWorkspace.shared.open(URL(fileURLWithPath: "/System/Applications/System Settings.app"))
                    }.disabled(m.simulated).padding(.bottom, 8)
                }
                if let url = m.environment.url {
                    line
                    Button {
                        NSWorkspace.shared.activateFileViewerSelecting([url])
                    } label: {
                        row(t("Location", "安装位置"), url.path)
                    }.buttonStyle(.plain).help(url.path)
                }
                line
                Button(t("Check again", "重新检测")) { m.checkEngine() }
                    .disabled(locked || m.inspecting || m.enabled).padding(.vertical, 10)
            }
            Button {
                detail = .catalog
            } label: {
                card {
                    HStack {
                        Image(systemName: "square.grid.2x2").foregroundStyle(p.accent)
                        Text(t("Available apps", "可选应用"))
                        Spacer()
                        chevron
                    }.frame(height: 39).contentShape(Rectangle())
                }
            }.buttonStyle(.plain)
            heading(t("Defaults", "默认配置"))
            card {
                if !m.config.endpoints.isEmpty {
                    choice(t("Endpoint", "代理节点"), selection: preference(\.defaultEndpointID)) {
                        ForEach(m.config.endpoints) { Text($0.name).tag(Optional($0.id)) }
                    }.padding(.vertical, 9)
                    line
                }
                choice(t("Default TCP ports", "默认 TCP 端口"), selection: preference(\.defaultPorts)) {
                    Text("HTTPS · 443").tag("443")
                    Text("Web · 80,443").tag("80,443")
                    Text(t("All TCP", "全部 TCP")).tag("*")
                }.padding(.vertical, 9)
                line
                choice(t("Probe interval", "检测间隔"), selection: preference(\.interval)) {
                    ForEach([60, 180, 300, 600], id: \.self) { Text("\($0 / 60) min").tag($0) }
                }.padding(.vertical, 9)
                line
                choice(t("Timeout", "连接超时"), selection: preference(\.timeout)) {
                    ForEach([2, 3, 5, 10], id: \.self) { Text("\($0) s").tag($0) }
                }.padding(.vertical, 9)
                line
                toggleRow(
                    t("Parse Clash connections", "解析 Clash 连接统计"),
                    Binding(
                        get: { m.config.trackClashConnections },
                        set: { enabled in update { $0.clashConnectionTracking = enabled } }
                    )
                )
            }.disabled(locked)
            hint(
                t(
                    "When off, Toki does not poll Clash /connections and only displays connections intercepted by ProxyBridge.",
                    "关闭后不再请求 Clash 连接数据，仅显示和统计 ProxyBridge 拦截的连接。"))
        }
    }

}
