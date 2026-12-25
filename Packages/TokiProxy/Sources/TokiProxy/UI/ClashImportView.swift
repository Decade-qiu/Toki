import AppKit
import SwiftUI

struct ClashFallbackPresentation: Identifiable, Equatable {
    let id = UUID()
    let format: ClashSyncFormat
    let snippet: String
    let issue: ProxyIssue
    let targetPath: String?
}

struct ClashImportView: View {
    @ObservedObject var m: Model
    let panel: Panel

    @State var detectedClients = [DetectedClashClient]()
    @State var selectedClientID = "custom"
    @State var clientKind: ClashClientKind = .clashVergeRev
    @State var host = "127.0.0.1"
    @State var portText = "9097"
    @State var secret = ""
    @State var initialStoredSecret: String?
    @State var targetFilePath = ""
    @State var syncFormat: ClashSyncFormat = .javascript

    @State var detecting = true
    @State var loadingProxies = false
    @State var controllerStatus: ClashControllerStatus = .unreachable
    @State var showAdvanced = false

    @State var proxies = [ClashProxyItem]()
    @State var selectedNames = Set<String>()
    @State var query = ""
    @State var delays = [String: Int]()
    @State var testingDelay = Set<String>()

    @State var saving = false
    @State var retesting = false
    @State var reloadPendingEndpoints = [Endpoint]()
    @State var skippedYAMLProxies = [String]()
    @State var error: ProxyIssue?
    @State var fallbackPresentation: ClashFallbackPresentation?

    func t(_ en: String, _ zh: String) -> String { m.t(en, zh) }

    var existingByProxyName: [String: Endpoint] {
        var map = [String: Endpoint]()
        for endpoint in m.config.endpoints {
            if let binding = endpoint.clashBinding {
                map[binding.proxyName] = endpoint
            }
        }
        return map
    }

    var lockedProxyNames: Set<String> {
        Set(
            m.config.endpoints.compactMap { endpoint in
                guard let binding = endpoint.clashBinding, !m.config.users(endpoint.id).isEmpty else { return nil }
                return binding.proxyName
            })
    }

    var filteredProxies: [ClashProxyItem] {
        let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return proxies }
        return proxies.filter {
            $0.name.localizedCaseInsensitiveContains(trimmed)
                || $0.type.localizedCaseInsensitiveContains(trimmed)
                || ($0.now?.localizedCaseInsensitiveContains(trimmed) == true)
        }
    }

    private var filteredGroups: [ClashProxyItem] { filteredProxies.filter(\.isGroup) }
    private var filteredNodes: [ClashProxyItem] { filteredProxies.filter { !$0.isGroup } }

    private var hasChangesOrSelection: Bool {
        let existingNames = Set(existingByProxyName.keys)
        return !selectedNames.isEmpty || !existingNames.isEmpty
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if let error {
                Label(m.text(error), systemImage: "exclamationmark.triangle")
                    .font(.callout).fixedSize(horizontal: false, vertical: true)
                    .foregroundStyle(.orange).padding(10).frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color.orange.opacity(0.09), in: RoundedRectangle(cornerRadius: 10))
            }

            if !reloadPendingEndpoints.isEmpty || !skippedYAMLProxies.isEmpty {
                reloadNoticeCard
            }

            detectionCard
            advancedSettingsSection

            if loadingProxies {
                HStack(spacing: 8) {
                    ProgressView().controlSize(.small)
                    panel.hint(t("Loading proxy groups and nodes…", "正在拉取 Clash 策略组与节点…"))
                }.padding(.vertical, 8)
            } else if !proxies.isEmpty {
                proxyListSection
            } else if !detecting {
                emptyControllerHint
            }

            footerActions
        }
        .task { await initializeDetection() }
        .sheet(item: $fallbackPresentation) { presentation in
            ClashManualFallbackSheet(
                m: m,
                p: panel.p,
                presentation: presentation,
                onRetryWithFile: {
                    if let chosen = chooseTargetFile() {
                        targetFilePath = chosen.path
                        syncFormat = ClashClientDetector.format(for: chosen, fallback: syncFormat)
                        fallbackPresentation = nil
                        Task { await retrySyncOnly(targetURL: chosen) }
                    }
                },
                onDismiss: {
                    fallbackPresentation = nil
                    panel.close()
                }
            )
        }
    }

    // MARK: - Sections

    private var detectionCard: some View {
        panel.card {
            HStack(spacing: 9) {
                if detecting {
                    ProgressView().controlSize(.small)
                    Text(t("Detecting Clash…", "正在探测 Clash…"))
                        .fontWeight(.medium)
                    Spacer(minLength: 4)
                } else if controllerStatus == .reachable {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 15))
                        .foregroundStyle(.green)
                    if detectedClients.count > 1 {
                        Picker(t("Clash client", "Clash 客户端"), selection: $selectedClientID) {
                            ForEach(detectedClients) { client in
                                Text(clientPickerTitle(client)).tag(client.id)
                            }
                            Text(t("Custom", "自定义")).tag("custom")
                        }
                        .labelsHidden()
                        .fixedSize()
                        .onChange(of: selectedClientID) { newID in
                            applySelectedClient(id: newID)
                            Task { await loadProxies() }
                        }
                    } else {
                        Text(clientKind == .custom ? t("Connected", "已连接") : clientKind.displayName)
                            .fontWeight(.semibold)
                            .lineLimit(1)
                    }
                    Text("\(host):\(portText)")
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(panel.p.textSecondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                    Spacer(minLength: 4)
                    refreshControllerButton
                } else {
                    Image(systemName: failureIconName)
                        .font(.system(size: 15))
                        .foregroundStyle(failureIconColor)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(failureHeadline)
                            .fontWeight(.semibold)
                            .lineLimit(1)
                        panel.hint(failureDetail)
                    }
                    Spacer(minLength: 4)
                    refreshControllerButton
                }
            }.padding(.vertical, 10)

            if !detecting && controllerStatus != .reachable && detectedClients.count > 1 {
                panel.line
                panel.choice(t("Clash client", "Clash 客户端"), selection: $selectedClientID) {
                    ForEach(detectedClients) { client in
                        Text(clientPickerTitle(client)).tag(client.id)
                    }
                    Text(t("Custom", "自定义")).tag("custom")
                }
                .padding(.vertical, 7)
                .onChange(of: selectedClientID) { newID in
                    applySelectedClient(id: newID)
                    Task { await loadProxies() }
                }
            }
        }
    }

    private var refreshControllerButton: some View {
        Button {
            Task { await loadProxies() }
        } label: {
            Image(systemName: "arrow.clockwise")
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(panel.p.accent)
                .frame(width: 26, height: 26)
                .background(panel.p.accent.opacity(0.10), in: RoundedRectangle(cornerRadius: 7))
        }
        .buttonStyle(.plain)
        .disabled(loadingProxies || saving)
        .help(t("Reconnect", "重新连接"))
    }

    private var failureIconName: String {
        switch controllerStatus {
        case .unauthorized: return "exclamationmark.triangle.fill"
        case .unreachable: return clientKind == .custom && detectedClients.isEmpty ? "exclamationmark.triangle.fill" : "xmark.circle.fill"
        case .reachable: return "checkmark.circle.fill"
        }
    }

    private var failureIconColor: Color {
        switch controllerStatus {
        case .unauthorized: return .orange
        case .unreachable: return clientKind == .custom && detectedClients.isEmpty ? .orange : .red
        case .reachable: return .green
        }
    }

    private var failureHeadline: String {
        if controllerStatus == .unauthorized {
            return t("Secret authentication failed", "Secret 鉴权失败")
        }
        if clientKind == .custom && detectedClients.isEmpty {
            return t("No Clash client detected", "未检测到 Clash 客户端")
        }
        return t("{client} connection failed", "{client} 连接失败")
            .replacingOccurrences(of: "{client}", with: clientKind.displayName)
    }

    private var failureDetail: String {
        let addr = "\(host):\(portText)"
        if controllerStatus == .unauthorized {
            return t("Check Secret for {addr} in settings below.", "请在下方设置中填写 {addr} 的正确 Secret。")
                .replacingOccurrences(of: "{addr}", with: addr)
        }
        if clientKind == .custom && detectedClients.isEmpty {
            return t("Cannot connect to {addr}. Check host and port below.", "无法连接 {addr}，请在下方确认地址与端口。")
                .replacingOccurrences(of: "{addr}", with: addr)
        }
        return t(
            "Controller {addr} is unreachable. Ensure the client is running with External Controller enabled.",
            "控制端口 {addr} 无法连接，请确认客户端已运行并开启外部控制。"
        )
        .replacingOccurrences(of: "{addr}", with: addr)
    }

    private func clientPickerTitle(_ client: DetectedClashClient) -> String {
        client.isRunning ? "\(client.kind.displayName) · \(t("Running", "运行中"))" : client.kind.displayName
    }

    private var advancedSettingsSection: some View {
        DisclosureGroup(
            t("Connection & sync settings", "连接与写入设置"),
            isExpanded: $showAdvanced
        ) {
            panel.card {
                fieldRow(t("Controller host", "控制地址"), "127.0.0.1", $host)
                panel.line
                fieldRow(t("Controller port", "控制端口"), "9097", $portText)
                panel.line
                HStack {
                    Text("Secret").frame(minWidth: 60, alignment: .leading)
                    SecureField(t("Optional", "留空表示无密钥"), text: $secret)
                        .multilineTextAlignment(.trailing)
                        .textFieldStyle(.plain)
                }.frame(height: 36)
                panel.line
                panel.choice(t("Sync format", "写入策略"), selection: $syncFormat) {
                    Text("JS").tag(ClashSyncFormat.javascript)
                    Text("YAML").tag(ClashSyncFormat.yaml)
                }.pickerStyle(.segmented).padding(.vertical, 8)
                panel.line
                panel.toggleRow(
                    t("Parse Clash connections", "解析 Clash 连接统计"),
                    Binding(
                        get: { m.config.trackClashConnections },
                        set: { enabled in panel.update { $0.clashConnectionTracking = enabled } }
                    )
                ).disabled(panel.locked)
                panel.line
                HStack(spacing: 8) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(t("Target file", "目标文件"))
                        Text(
                            targetFilePath.isEmpty
                                ? t("Not selected", "未选择")
                                : (targetFilePath as NSString).abbreviatingWithTildeInPath
                        )
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(panel.p.textSecondary)
                        .lineLimit(2)
                        .truncationMode(.middle)
                    }
                    Spacer(minLength: 4)
                    Button(t("Choose…", "选择…")) {
                        if let chosen = chooseTargetFile() {
                            targetFilePath = chosen.path
                            syncFormat = ClashClientDetector.format(for: chosen, fallback: syncFormat)
                        }
                    }
                }.padding(.vertical, 8)
                panel.line
                HStack {
                    Spacer()
                    Button(t("Connect & fetch nodes", "连接并拉取节点")) {
                        Task { await loadProxies() }
                    }
                    .disabled(loadingProxies || saving)
                }.padding(.vertical, 8)
            }.padding(.top, 6)
        }
    }

    private var emptyControllerHint: some View {
        panel.card {
            VStack(alignment: .leading, spacing: 8) {
                if clientKind == .clashParty {
                    Text(t("Enable External Controller in Clash Party", "在 Clash Party 中开启外部控制"))
                        .fontWeight(.semibold)
                    panel.hint(
                        t(
                            "Open Clash Party → Settings → External Controller, enable HTTP port (e.g. 127.0.0.1:9090), then click Reconnect.",
                            "打开 Clash Party → 设置 → 外部控制，开启 HTTP 控制端口（如 127.0.0.1:9090）后点击重新连接。"))
                } else {
                    Text(t("Could not fetch nodes from Clash", "暂未获取到 Clash 节点列表"))
                        .fontWeight(.semibold)
                    panel.hint(
                        t(
                            "Make sure your mihomo/Clash client is running and External Controller (usually 127.0.0.1:9097 or 9090) is enabled. Expand settings above to adjust host, port, or Secret.",
                            "请确认 mihomo / Clash 客户端正在运行并开启了外部控制端口（常见为 127.0.0.1:9097 或 9090）。可展开上方设置手动调整地址、端口或 Secret。"))
                }
            }.padding(.vertical, 12)
        }
    }

    private var proxyListSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                TextField(t("Search groups or nodes", "搜索策略组或节点"), text: $query)
                    .textFieldStyle(.roundedBorder)
                Button(t("Test delays", "测速")) {
                    Task { await testVisibleDelays() }
                }
                .disabled(filteredProxies.isEmpty || !testingDelay.isEmpty)
            }

            if !filteredGroups.isEmpty {
                panel.heading(t("Proxy groups (Recommended)", "策略组（推荐）") + " · \(filteredGroups.count)")
                panel.card {
                    ForEach(filteredGroups) { item in
                        if item.id != filteredGroups.first?.id { panel.line }
                        proxyRow(item)
                    }
                }
            }

            if !filteredNodes.isEmpty {
                panel.heading(t("Proxy nodes", "具体节点") + " · \(filteredNodes.count)")
                panel.card {
                    ForEach(filteredNodes) { item in
                        if item.id != filteredNodes.first?.id { panel.line }
                        proxyRow(item)
                    }
                }
            }

            if filteredGroups.isEmpty && filteredNodes.isEmpty {
                panel.hint(t("No matching groups or nodes.", "没有匹配的策略组或节点。"))
            }
        }
    }

    private func proxyRow(_ item: ClashProxyItem) -> some View {
        let isSelected = selectedNames.contains(item.name)
        let isLocked = lockedProxyNames.contains(item.name)
        let existing = existingByProxyName[item.name]
        let delay = delays[item.name] ?? item.delay

        return HStack(spacing: 8) {
            Button {
                guard !isLocked else { return }
                if isSelected { selectedNames.remove(item.name) } else { selectedNames.insert(item.name) }
            } label: {
                HStack(spacing: 9) {
                    Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                        .font(.system(size: 16))
                        .foregroundStyle(isSelected ? panel.p.accent : panel.p.textSecondary)
                        .opacity(isLocked ? 0.6 : 1)
                    VStack(alignment: .leading, spacing: 3) {
                        HStack(spacing: 5) {
                            Text(item.name).fontWeight(.medium).lineLimit(1)
                            if existing != nil {
                                panel.badge(isLocked ? t("In use", "应用中") : t("Imported", "已导入"))
                            }
                        }
                        HStack(spacing: 5) {
                            Text(item.type)
                            if let now = item.now, !now.isEmpty {
                                Text("→ \(now)").lineLimit(1)
                            }
                            if let existing {
                                Text("· :\(existing.port)").font(.system(size: 11, design: .monospaced))
                            }
                        }
                        .font(.system(size: 11))
                        .foregroundStyle(panel.p.textSecondary)
                    }
                    Spacer(minLength: 4)
                }.contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .help(isLocked ? t("Referenced by an app. Reassign the app before unselecting.", "正被应用引用，请先在应用配置中更换节点。") : "")

            if testingDelay.contains(item.name) {
                ProgressView().controlSize(.small).frame(width: 48)
            } else {
                Button {
                    Task { await testSingleDelay(item.name) }
                } label: {
                    Text(delay.map { "\($0) ms" } ?? t("Ping", "测速"))
                        .font(.system(size: 11, weight: .medium))
                        .monospacedDigit()
                        .foregroundStyle(delayColor(delay))
                        .padding(.horizontal, 7).padding(.vertical, 4)
                        .background(delayColor(delay).opacity(0.10), in: RoundedRectangle(cornerRadius: 6))
                }
                .buttonStyle(.plain)
                .help(t("Test proxy delay", "测试节点延迟"))
            }
        }
        .padding(.vertical, 9)
    }

    private func delayColor(_ delay: Int?) -> Color {
        guard let delay else { return panel.p.textSecondary }
        if delay < 300 { return .green }
        if delay < 800 { return .orange }
        return .red
    }

    private var reloadNoticeCard: some View {
        VStack(alignment: .leading, spacing: 8) {
            if !reloadPendingEndpoints.isEmpty {
                Label(
                    t(
                        "Configuration written automatically. Click Reload in your Clash client to activate the new ports.",
                        "配置已自动写入，请在 Clash 客户端中点击一次重载以生效。"),
                    systemImage: "arrow.triangle.2.circlepath.circle"
                )
                .font(.callout)
                .foregroundStyle(panel.p.accent)
                .fixedSize(horizontal: false, vertical: true)
            }
            if !skippedYAMLProxies.isEmpty {
                let separator = m.language.hasPrefix("zh") ? "、" : ", "
                Label(
                    t(
                        "Skipped missing nodes in YAML: {nodes}",
                        "已自动跳过订阅中不存在的节点：{nodes}"
                    )
                    .replacingOccurrences(of: "{nodes}", with: skippedYAMLProxies.joined(separator: separator)),
                    systemImage: "exclamationmark.triangle"
                )
                .font(.caption)
                .foregroundStyle(.orange)
                .fixedSize(horizontal: false, vertical: true)
            }
            HStack {
                if !reloadPendingEndpoints.isEmpty {
                    Button {
                        Task { await retestPendingEndpoints() }
                    } label: {
                        if retesting { ProgressView().controlSize(.small) } else { Text(t("Re-test", "重新测试")) }
                    }
                    .disabled(retesting)
                }
                Spacer()
                Button(t("Done", "完成")) { panel.close() }
                    .buttonStyle(.borderedProminent)
            }
        }
        .padding(11)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(panel.p.accent.opacity(0.09), in: RoundedRectangle(cornerRadius: 10))
    }

    private var footerActions: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                panel.hint(
                    t("Selected: {count}", "已选 {count} 个节点")
                        .replacingOccurrences(of: "{count}", with: String(selectedNames.count))
                        + "  ·  " + (syncFormat == .javascript ? "JS" : "YAML"))
                Spacer()
                Button(t("Cancel", "取消")) { panel.close() }
                Button {
                    Task { await saveAndSync() }
                } label: {
                    if saving {
                        HStack(spacing: 6) {
                            ProgressView().controlSize(.small)
                            Text(t("Configuring…", "配置中…"))
                        }
                    } else {
                        Text(t("Import & Configure", "导入并自动配置"))
                    }
                }
                .buttonStyle(.borderedProminent)
                .disabled(panel.locked || saving || !hasChangesOrSelection)
            }
        }
    }

    private func fieldRow(_ title: String, _ placeholder: String, _ value: Binding<String>) -> some View {
        HStack {
            Text(title).frame(minWidth: 60, alignment: .leading)
            TextField(placeholder, text: value)
                .multilineTextAlignment(.trailing)
                .textFieldStyle(.plain)
        }.frame(height: 36)
    }
}
