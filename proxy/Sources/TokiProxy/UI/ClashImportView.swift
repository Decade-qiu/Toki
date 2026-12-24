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

    @State private var detectedClients = [DetectedClashClient]()
    @State private var selectedClientID = "custom"
    @State private var clientKind: ClashClientKind = .clashVergeRev
    @State private var host = "127.0.0.1"
    @State private var portText = "9097"
    @State private var secret = ""
    @State private var initialStoredSecret: String?
    @State private var targetFilePath = ""
    @State private var syncFormat: ClashSyncFormat = .javascript

    @State private var detecting = true
    @State private var loadingProxies = false
    @State private var controllerStatus: ClashControllerStatus = .unreachable
    @State private var showAdvanced = false

    @State private var proxies = [ClashProxyItem]()
    @State private var selectedNames = Set<String>()
    @State private var query = ""
    @State private var delays = [String: Int]()
    @State private var testingDelay = Set<String>()

    @State private var saving = false
    @State private var retesting = false
    @State private var reloadPendingEndpoints = [Endpoint]()
    @State private var skippedYAMLProxies = [String]()
    @State private var error: ProxyIssue?
    @State private var fallbackPresentation: ClashFallbackPresentation?

    func t(_ en: String, _ zh: String) -> String { m.t(en, zh) }

    private var existingByProxyName: [String: Endpoint] {
        var map = [String: Endpoint]()
        for endpoint in m.config.endpoints {
            if let binding = endpoint.clashBinding {
                map[binding.proxyName] = endpoint
            }
        }
        return map
    }

    private var lockedProxyNames: Set<String> {
        Set(m.config.endpoints.compactMap { endpoint in
            guard let binding = endpoint.clashBinding, !m.config.users(endpoint.id).isEmpty else { return nil }
            return binding.proxyName
        })
    }

    private var filteredProxies: [ClashProxyItem] {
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
        return t("\(clientKind.displayName) connection failed", "\(clientKind.displayName) 连接失败")
    }

    private var failureDetail: String {
        let addr = "\(host):\(portText)"
        if controllerStatus == .unauthorized {
            return t("Check Secret for \(addr) in settings below.", "请在下方设置中填写 \(addr) 的正确 Secret。")
        }
        if clientKind == .custom && detectedClients.isEmpty {
            return t("Cannot connect to \(addr). Check host and port below.", "无法连接 \(addr)，请在下方确认地址与端口。")
        }
        return t("Controller \(addr) is unreachable. Ensure the client is running with External Controller enabled.",
                 "控制端口 \(addr) 无法连接，请确认客户端已运行并开启外部控制。")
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
                fieldRow(t("Host", "控制地址"), "127.0.0.1", $host)
                panel.line
                fieldRow(t("Port", "控制端口"), "9097", $portText)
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
                        Text(targetFilePath.isEmpty
                             ? t("Not selected", "未选择")
                             : (targetFilePath as NSString).abbreviatingWithTildeInPath)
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
                    panel.hint(t("Open Clash Party → Settings → External Controller, enable HTTP port (e.g. 127.0.0.1:9090), then click Reconnect.",
                                 "打开 Clash Party → 设置 → 外部控制，开启 HTTP 控制端口（如 127.0.0.1:9090）后点击重新连接。"))
                } else {
                    Text(t("Could not fetch nodes from Clash", "暂未获取到 Clash 节点列表"))
                        .fontWeight(.semibold)
                    panel.hint(t("Make sure your mihomo/Clash client is running and External Controller (usually 127.0.0.1:9097 or 9090) is enabled. Expand settings above to adjust host, port, or Secret.",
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
                    t("Configuration written automatically. Click Reload in your Clash client to activate the new ports.",
                      "配置已自动写入，请在 Clash 客户端中点击一次重载以生效。"),
                    systemImage: "arrow.triangle.2.circlepath.circle"
                )
                .font(.callout)
                .foregroundStyle(panel.p.accent)
                .fixedSize(horizontal: false, vertical: true)
            }
            if !skippedYAMLProxies.isEmpty {
                Label(
                    t("Skipped missing nodes in YAML: \(skippedYAMLProxies.joined(separator: ", "))",
                      "已自动跳过订阅中不存在的节点：\(skippedYAMLProxies.joined(separator: "、"))"),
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
                        if retesting { ProgressView().controlSize(.small) }
                        else { Text(t("Re-test", "重新测试")) }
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
                panel.hint(t("Selected: \(selectedNames.count)", "已选 \(selectedNames.count) 个节点")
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

    // MARK: - Detection & Controller Logic

    private func initializeDetection() async {
        selectedNames = Set(existingByProxyName.keys)
        let storedClash = m.config.clash
        let storedSecret = m.readClashSecret()
        initialStoredSecret = storedSecret

        detecting = true
        let initialDetected = await Task.detached(priority: .userInitiated) {
            ClashClientDetector.detect()
        }.value

        // Probe detected clients in parallel to prioritize running + reachable controller
        var probed = initialDetected
        await withTaskGroup(of: (Int, Bool).self) { group in
            for idx in probed.indices {
                let c = probed[idx]
                let candidateSecret = c.controllerSecret ?? (storedClash?.clientKind == c.kind ? storedSecret : nil)
                group.addTask {
                    let status = await ClashClient.probeController(host: c.controllerHost, port: c.controllerPort, secret: candidateSecret)
                    return (idx, status.isLive)
                }
            }
            for await (idx, live) in group {
                probed[idx].controllerReachable = live
            }
        }
        probed = ClashClientDetector.sort(probed)
        detectedClients = probed

        if let storedClash, storedClash.clientKind == .custom {
            selectedClientID = "custom"
            clientKind = .custom
            host = storedClash.host
            portText = String(storedClash.port)
            secret = storedSecret ?? ""
            targetFilePath = storedClash.targetFilePath ?? ""
            syncFormat = storedClash.syncFormat
        } else if let storedClash, let matching = probed.first(where: { $0.kind == storedClash.clientKind }) {
            selectedClientID = matching.id
            applyClient(matching, preferringStored: storedClash, storedSecret: storedSecret)
        } else if let best = probed.first {
            selectedClientID = best.id
            applyClient(best, preferringStored: nil, storedSecret: storedSecret)
        } else {
            selectedClientID = "custom"
            clientKind = .custom
            host = storedClash?.host ?? "127.0.0.1"
            secret = storedSecret ?? ""
            targetFilePath = storedClash?.targetFilePath ?? ""
            syncFormat = storedClash?.syncFormat ?? .javascript
            // Auto-probe fallback ports 9097 and 9090
            var foundPort = storedClash?.port ?? 9097
            for candidatePort in ClashClient.fallbackControllerPorts {
                let status = await ClashClient.probeController(host: host, port: candidatePort, secret: secret.isEmpty ? nil : secret)
                if status.isLive {
                    foundPort = candidatePort
                    break
                }
            }
            portText = String(foundPort)
        }

        detecting = false
        await loadProxies()
        if controllerStatus != .reachable || targetFilePath.isEmpty {
            showAdvanced = true
        }
    }

    private func applySelectedClient(id: String) {
        if let match = detectedClients.first(where: { $0.id == id }) {
            let stored = m.config.clash?.clientKind == match.kind ? m.config.clash : nil
            applyClient(match, preferringStored: stored, storedSecret: initialStoredSecret)
        } else {
            clientKind = .custom
        }
    }

    private func applyClient(
        _ client: DetectedClashClient,
        preferringStored stored: ClashIntegrationConfig?,
        storedSecret: String?
    ) {
        clientKind = client.kind
        host = stored?.host ?? client.controllerHost
        portText = String(stored?.port ?? client.controllerPort)
        secret = client.controllerSecret ?? storedSecret ?? ""
        if let savedPath = stored?.targetFilePath, !savedPath.isEmpty {
            targetFilePath = savedPath
            syncFormat = stored?.syncFormat ?? ClashClientDetector.format(for: URL(fileURLWithPath: savedPath), fallback: client.syncFormat)
        } else {
            targetFilePath = client.targetFile.path
            syncFormat = client.syncFormat
        }
    }

    private func loadProxies() async {
        error = nil
        let trimmedHost = host.trimmingCharacters(in: .whitespacesAndNewlines)
        guard ClashClient.isLoopbackHost(trimmedHost) else {
            controllerStatus = .unreachable
            error = ClashClient.loopbackOnlyIssue
            showAdvanced = true
            return
        }
        guard let port = Int(portText.trimmingCharacters(in: .whitespacesAndNewlines)), (1...65535).contains(port) else {
            controllerStatus = .unreachable
            error = ProxyIssue.endpoint
            showAdvanced = true
            return
        }

        loadingProxies = true
        let activeSecret = secret.trimmingCharacters(in: .whitespacesAndNewlines)
        do {
            let fetched = try await ClashClient.fetchProxies(
                host: trimmedHost,
                port: port,
                secret: activeSecret.isEmpty ? nil : activeSecret
            )
            proxies = fetched
            controllerStatus = .reachable
            for item in fetched {
                if let d = item.delay, delays[item.name] == nil {
                    delays[item.name] = d
                }
            }
        } catch let issue as ProxyIssue {
            proxies = []
            if issue == ClashClient.authIssue {
                controllerStatus = .unauthorized
            } else {
                controllerStatus = .unreachable
                if issue != ClashClient.unreachableIssue {
                    error = issue
                }
            }
            showAdvanced = true
        } catch {
            proxies = []
            controllerStatus = .unreachable
            showAdvanced = true
        }
        loadingProxies = false
    }

    private func testSingleDelay(_ proxyName: String) async {
        guard let port = Int(portText.trimmingCharacters(in: .whitespacesAndNewlines)),
              testingDelay.insert(proxyName).inserted else { return }
        defer { testingDelay.remove(proxyName) }
        let trimmedHost = host.trimmingCharacters(in: .whitespacesAndNewlines)
        let activeSecret = secret.trimmingCharacters(in: .whitespacesAndNewlines)
        if let ms = try? await ClashClient.testDelay(
            proxyName: proxyName,
            host: trimmedHost,
            port: port,
            secret: activeSecret.isEmpty ? nil : activeSecret
        ) {
            delays[proxyName] = ms
        }
    }

    private func testVisibleDelays() async {
        let targets = Array(filteredProxies.prefix(20))
        await withTaskGroup(of: Void.self) { group in
            for item in targets {
                group.addTask { await testSingleDelay(item.name) }
            }
        }
    }

    // MARK: - Save, Sync & Probe Verification

    private func saveAndSync() async {
        error = nil
        reloadPendingEndpoints = []
        skippedYAMLProxies = []

        let trimmedHost = host.trimmingCharacters(in: .whitespacesAndNewlines)
        guard ClashClient.isLoopbackHost(trimmedHost) else {
            error = ClashClient.loopbackOnlyIssue
            showAdvanced = true
            return
        }
        guard let controllerPort = Int(portText.trimmingCharacters(in: .whitespacesAndNewlines)),
              (1...65535).contains(controllerPort) else {
            error = ProxyIssue.endpoint
            showAdvanced = true
            return
        }

        saving = true
        defer { saving = false }

        do {
            var updated = m.config
            let existingMap = existingByProxyName
            let effectiveSelection = selectedNames.union(lockedProxyNames)

            // 1. Remove unchecked Clash endpoints that are not referenced by any app
            let toRemove = updated.endpoints.filter { endpoint in
                guard let binding = endpoint.clashBinding else { return false }
                return !effectiveSelection.contains(binding.proxyName) && updated.users(endpoint.id).isEmpty
            }
            for endpoint in toRemove {
                try updated.remove(endpoint.id)
            }

            // 2. Collect excluded ports and existing listener names
            var excludedPorts = Set(updated.endpoints.map(\.port))
            for sys in SystemProxy.endpoints() { excludedPorts.insert(sys.port) }
            excludedPorts.insert(7890)
            excludedPorts.insert(controllerPort)
            var existingListenerNames = Set(updated.endpoints.compactMap { $0.clashBinding?.listenerName })

            // 3. Add newly selected Clash nodes in stable display order
            let orderedNewNames = proxies.map(\.name).filter { effectiveSelection.contains($0) && existingMap[$0] == nil }
                + effectiveSelection.filter { name in existingMap[name] == nil && !proxies.contains(where: { $0.name == name }) }.sorted()

            let proxyLookup = Dictionary(uniqueKeysWithValues: proxies.map { ($0.name, $0) })

            for proxyName in orderedNewNames {
                guard let localPort = ClashClient.allocatePort(excluding: excludedPorts) else {
                    throw ProxyIssue(
                        "No free local port available in 17891–17990.",
                        "本地端口池 17891–17990 已无可用空闲端口。"
                    )
                }
                excludedPorts.insert(localPort)
                let listenerName = ClashClient.makeListenerName(existing: existingListenerNames)
                existingListenerNames.insert(listenerName)

                let isGroup = proxyLookup[proxyName]?.isGroup ?? false
                let displayName = String(proxyName.prefix(100))
                let endpoint = Endpoint(
                    name: displayName,
                    kind: .socks5,
                    host: "127.0.0.1",
                    port: localPort,
                    clashBinding: ClashBinding(listenerName: listenerName, proxyName: proxyName, isGroup: isGroup)
                )
                updated.put(endpoint, preferred: updated.defaultEndpointID == nil)
            }

            // 4. Update ClashIntegrationConfig and Keychain secret
            let trimmedSecret = secret.trimmingCharacters(in: .whitespacesAndNewlines)
            var secretID = m.config.clash?.secretCredentialID
            var newSecret: (UUID, String)?
            if trimmedSecret.isEmpty {
                secretID = nil
            } else if trimmedSecret != initialStoredSecret || secretID == nil {
                let id = UUID()
                secretID = id
                newSecret = (id, trimmedSecret)
            }

            let trimmedTarget = targetFilePath.trimmingCharacters(in: .whitespacesAndNewlines)
            updated.clash = ClashIntegrationConfig(
                clientKind: clientKind,
                host: trimmedHost,
                port: controllerPort,
                secretCredentialID: secretID,
                targetFilePath: trimmedTarget.isEmpty ? nil : trimmedTarget,
                syncFormat: syncFormat
            )

            try m.save(updated, secret: newSecret, syncClash: false)
            initialStoredSecret = trimmedSecret.isEmpty ? nil : trimmedSecret

            // 5. Auto-write Clash script / YAML config
            guard !trimmedTarget.isEmpty else {
                let snippet = ClashConfigSync.fallbackSnippet(
                    endpoints: updated.endpoints,
                    applications: updated.applications,
                    format: syncFormat
                )
                fallbackPresentation = ClashFallbackPresentation(
                    format: syncFormat,
                    snippet: snippet,
                    issue: ProxyIssue(
                        "No target Clash script or YAML file path was selected. Choose a file or copy the snippet manually.",
                        "未指定 Clash 脚本或配置文件路径，请选择文件或手动复制代码片段。"
                    ),
                    targetPath: nil
                )
                return
            }

            let validNames: Set<String>? = proxies.isEmpty ? nil : Set(proxies.map(\.name))
            let outcome = ClashConfigSync.sync(
                endpoints: updated.endpoints,
                applications: updated.applications,
                targetURL: URL(fileURLWithPath: trimmedTarget),
                format: syncFormat,
                validProxyNames: validNames
            )

            await handleSyncOutcome(outcome, updatedConfig: updated, controllerHost: trimmedHost, controllerPort: controllerPort, secret: trimmedSecret, targetPath: trimmedTarget)
        } catch let issue as ProxyIssue {
            error = issue
        } catch {
            self.error = .invalid
        }
    }

    private func retrySyncOnly(targetURL: URL) async {
        saving = true
        defer { saving = false }

        var updated = m.config
        if var clash = updated.clash {
            clash.targetFilePath = targetURL.path
            clash.syncFormat = syncFormat
            updated.clash = clash
            try? m.save(updated, syncClash: false)
        }

        let validNames: Set<String>? = proxies.isEmpty ? nil : Set(proxies.map(\.name))
        let outcome = ClashConfigSync.sync(
            endpoints: updated.endpoints,
            applications: updated.applications,
            targetURL: targetURL,
            format: syncFormat,
            validProxyNames: validNames
        )
        let trimmedHost = host.trimmingCharacters(in: .whitespacesAndNewlines)
        let controllerPort = Int(portText) ?? 9097
        let trimmedSecret = secret.trimmingCharacters(in: .whitespacesAndNewlines)
        await handleSyncOutcome(outcome, updatedConfig: updated, controllerHost: trimmedHost, controllerPort: controllerPort, secret: trimmedSecret, targetPath: targetURL.path)
    }

    private func handleSyncOutcome(
        _ outcome: ClashSyncOutcome,
        updatedConfig: ProxyConfiguration,
        controllerHost: String,
        controllerPort: Int,
        secret: String,
        targetPath: String
    ) async {
        switch outcome {
        case .manualFallback(let format, let snippet, let issue):
            m.note(issue, warning: true, kind: .endpoint)
            fallbackPresentation = ClashFallbackPresentation(
                format: format,
                snippet: snippet,
                issue: issue,
                targetPath: targetPath
            )

        case .applied(_, let skipped):
            skippedYAMLProxies = skipped
            if syncFormat == .yaml {
                _ = await ClashClient.triggerReload(
                    host: controllerHost,
                    port: controllerPort,
                    secret: secret.isEmpty ? nil : secret,
                    configPath: targetPath
                )
            }

            let clashEndpoints = updatedConfig.endpoints.filter { $0.clashBinding != nil }
            guard !clashEndpoints.isEmpty else {
                m.note(.init("Clash listeners cleared", "已清理 Clash 监听配置"), kind: .endpoint)
                panel.close()
                return
            }

            // Poll EndpointProbe briefly (~2 seconds) to verify newly configured listeners
            let unready = await pollEndpointReadiness(clashEndpoints, attempts: 4, intervalMs: 500)
            if unready.isEmpty && skipped.isEmpty {
                m.note(.init("Clash nodes imported and synced", "已导入 Clash 节点并完成自动配置"), kind: .endpoint)
                panel.close()
            } else {
                reloadPendingEndpoints = unready
            }
        }
    }

    private func pollEndpointReadiness(_ endpoints: [Endpoint], attempts: Int, intervalMs: UInt64) async -> [Endpoint] {
        var remaining = endpoints
        for attempt in 0..<attempts {
            var nextRemaining = [Endpoint]()
            for endpoint in remaining {
                let result = await m.test(endpoint)
                m.checks[endpoint.id] = result
                if !result.ok {
                    nextRemaining.append(endpoint)
                }
            }
            remaining = nextRemaining
            if remaining.isEmpty { return [] }
            if attempt + 1 < attempts {
                try? await Task.sleep(for: .milliseconds(intervalMs))
            }
        }
        return remaining
    }

    private func retestPendingEndpoints() async {
        retesting = true
        defer { retesting = false }
        let unready = await pollEndpointReadiness(reloadPendingEndpoints, attempts: 1, intervalMs: 0)
        reloadPendingEndpoints = unready
        if unready.isEmpty && skippedYAMLProxies.isEmpty {
            panel.close()
        }
    }

    private func chooseTargetFile() -> URL? {
        let openPanel = NSOpenPanel()
        openPanel.canChooseFiles = true
        openPanel.canChooseDirectories = false
        openPanel.allowsMultipleSelection = false
        openPanel.showsHiddenFiles = true
        openPanel.message = t("Choose the Clash global JS script or YAML configuration file.",
                              "请选择 Clash 全局扩展脚本（.js）或配置文件（.yaml / .yml）。")
        if !targetFilePath.isEmpty {
            let dir = URL(fileURLWithPath: targetFilePath).deletingLastPathComponent()
            if FileManager.default.fileExists(atPath: dir.path) {
                openPanel.directoryURL = dir
            }
        }
        return openPanel.runModal() == .OK ? openPanel.url : nil
    }
}

// MARK: - Manual Fallback Sheet

struct ClashManualFallbackSheet: View {
    @ObservedObject var m: Model
    let p: ProxyPalette
    let presentation: ClashFallbackPresentation
    let onRetryWithFile: (() -> Void)?
    let onDismiss: () -> Void
    @State private var copied = false

    func t(_ en: String, _ zh: String) -> String { m.t(en, zh) }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .foregroundStyle(.orange)
                    .font(.system(size: 16))
                Text(t("Manual Clash Configuration Required", "需要手动粘贴 Clash 配置"))
                    .font(.system(size: 14, weight: .bold))
                Spacer()
            }

            Text(m.text(presentation.issue))
                .font(.callout)
                .foregroundStyle(p.textSecondary)
                .fixedSize(horizontal: false, vertical: true)

            if let path = presentation.targetPath, !path.isEmpty {
                Text((path as NSString).abbreviatingWithTildeInPath)
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(p.textSecondary)
                    .lineLimit(2)
            }

            Text(presentation.format == .javascript
                 ? t("Paste this block before `return config;` in your Clash global extension script:",
                     "请将以下 JS 代码粘贴到 Clash 全局扩展脚本的 `return config;` 之前：")
                 : t("Paste this block into your Clash YAML configuration file:",
                     "请将以下 YAML 片段粘贴到 Clash 配置文件中："))
                .font(.system(size: 12, weight: .medium))

            ScrollView([.vertical, .horizontal]) {
                Text(presentation.snippet)
                    .font(.system(size: 11.5, design: .monospaced))
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(10)
            }
            .frame(minHeight: 150, maxHeight: 240)
            .background(p.surface, in: RoundedRectangle(cornerRadius: 9))
            .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(p.divider, lineWidth: 1))

            HStack(spacing: 8) {
                Button {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(presentation.snippet, forType: .string)
                    copied = true
                } label: {
                    Label(copied ? t("Copied", "已复制") : t("Copy snippet", "一键复制代码"),
                          systemImage: copied ? "checkmark" : "doc.on.doc")
                }

                if let onRetryWithFile {
                    Button(t("Choose file & retry", "选择文件重试"), action: onRetryWithFile)
                }

                Spacer()
                Button(t("Done", "完成"), action: onDismiss)
                    .buttonStyle(.borderedProminent)
            }
        }
        .padding(18)
        .frame(width: 460)
    }
}
