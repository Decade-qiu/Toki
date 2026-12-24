import AppKit
import SwiftUI

extension ClashImportView {
    // MARK: - Detection & Controller Logic

    func initializeDetection() async {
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

    func applySelectedClient(id: String) {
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

    func loadProxies() async {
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

    func testSingleDelay(_ proxyName: String) async {
        guard let port = Int(portText.trimmingCharacters(in: .whitespacesAndNewlines)),
            testingDelay.insert(proxyName).inserted
        else { return }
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

    func testVisibleDelays() async {
        let targets = Array(filteredProxies.prefix(20))
        await withTaskGroup(of: Void.self) { group in
            for item in targets {
                group.addTask { await testSingleDelay(item.name) }
            }
        }
    }

    // MARK: - Save, Sync & Probe Verification

    func saveAndSync() async {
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
            (1...65535).contains(controllerPort)
        else {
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
            let orderedNewNames =
                proxies.map(\.name).filter { effectiveSelection.contains($0) && existingMap[$0] == nil }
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

            await handleSyncOutcome(
                outcome, updatedConfig: updated, controllerHost: trimmedHost, controllerPort: controllerPort, secret: trimmedSecret, targetPath: trimmedTarget)
        } catch let issue as ProxyIssue {
            error = issue
        } catch {
            self.error = .invalid
        }
    }

    func retrySyncOnly(targetURL: URL) async {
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
        await handleSyncOutcome(
            outcome, updatedConfig: updated, controllerHost: trimmedHost, controllerPort: controllerPort, secret: trimmedSecret, targetPath: targetURL.path)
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

    func retestPendingEndpoints() async {
        retesting = true
        defer { retesting = false }
        let unready = await pollEndpointReadiness(reloadPendingEndpoints, attempts: 1, intervalMs: 0)
        reloadPendingEndpoints = unready
        if unready.isEmpty && skippedYAMLProxies.isEmpty {
            panel.close()
        }
    }

    func chooseTargetFile() -> URL? {
        let openPanel = NSOpenPanel()
        openPanel.canChooseFiles = true
        openPanel.canChooseDirectories = false
        openPanel.allowsMultipleSelection = false
        openPanel.showsHiddenFiles = true
        openPanel.message = t(
            "Choose the Clash global JS script or YAML configuration file.",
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
