import Foundation

struct ClashPollState {
    var tracker = ClashConnectionTracker()
    var pollTask: Task<Void, Never>?
    var pollGeneration = UUID()
    var cachedSecret: (id: UUID, value: String)?

    var isPolling: Bool { pollTask != nil }

    mutating func invalidateSecret(for updatedSecretID: UUID?, newSecret: (UUID, String)? = nil) {
        if let id = updatedSecretID {
            if let newSecret, newSecret.0 == id {
                cachedSecret = (id, newSecret.1)
            } else if cachedSecret?.id != id {
                cachedSecret = nil
            }
        } else {
            cachedSecret = nil
        }
    }

    mutating func clearSecretCache() {
        cachedSecret = nil
    }
}

extension Model {
    func setPanelVisible(_ visible: Bool) {
        guard panelVisible != visible else { return }
        updatePanelVisibleFlag(visible)
        guard clashState.isPolling else { return }
        startClashPolling(immediate: visible)
    }

    func resetClashTracker() {
        clashState.tracker.reset()
    }

    func updateClashPolling(immediate: Bool) {
        guard !simulated,
            phase == .running,
            config.trackClashConnections,
            ClashConnectionTracker.hasActiveClashBoundApps(in: config)
        else {
            stopClashPolling(resetTracker: true)
            return
        }
        if !clashState.isPolling {
            startClashPolling(immediate: immediate)
        }
    }

    func startClashPolling(immediate: Bool) {
        clashState.pollTask?.cancel()
        let generation = UUID()
        clashState.pollGeneration = generation
        clashState.pollTask = Task { [weak self] in
            guard let self else { return }
            if !immediate {
                try? await Task.sleep(for: self.activeClashPollInterval)
            }
            while !Task.isCancelled {
                guard self.clashState.pollGeneration == generation,
                    self.phase == .running,
                    self.config.trackClashConnections,
                    let clash = self.config.clash,
                    ClashConnectionTracker.hasActiveClashBoundApps(in: self.config)
                else {
                    break
                }
                let host = clash.host
                let port = clash.port
                let secret = self.readClashSecret()
                let fetcher = self.runtime.fetchClashConnections

                let fetched: [ClashConnection]? = await Task.detached(priority: .utility) {
                    try? await fetcher(host, port, secret)
                }.value

                guard !Task.isCancelled,
                    self.clashState.pollGeneration == generation,
                    self.phase == .running
                else {
                    break
                }

                if let fetched {
                    let matches = self.clashState.tracker.ingest(fetched, config: self.config, now: Date())
                    if !matches.isEmpty {
                        self.recordConnections(matches.map { ($0.connection, $0.time) })
                    }
                }

                try? await Task.sleep(for: self.activeClashPollInterval)
            }
            if self.clashState.pollGeneration == generation {
                self.clashState.pollTask = nil
            }
        }
    }

    func stopClashPolling(resetTracker: Bool = true) {
        clashState.pollGeneration = UUID()
        clashState.pollTask?.cancel()
        clashState.pollTask = nil
        if resetTracker {
            clashState.tracker.reset()
        }
    }

    func readClashSecret() -> String? {
        guard !simulated, let id = config.clash?.secretCredentialID else { return nil }
        if let cached = clashState.cachedSecret, cached.id == id {
            return cached.value
        }
        guard let value = try? store.credentials.read(id) else { return nil }
        clashState.cachedSecret = (id, value)
        return value
    }

    func syncClashIfConfigured(validProxyNames: Set<String>? = nil) -> ClashSyncOutcome? {
        guard !simulated, let clash = config.clash,
            let path = clash.targetFilePath?.trimmingCharacters(in: .whitespacesAndNewlines),
            !path.isEmpty
        else { return nil }
        let outcome = ClashConfigSync.sync(
            endpoints: config.endpoints,
            applications: config.applications,
            targetURL: URL(fileURLWithPath: path),
            format: clash.syncFormat,
            validProxyNames: validProxyNames
        )
        switch outcome {
        case .applied:
            note(.init("Clash listeners & rules synced", "Clash 监听与分流规则已自动同步"), kind: .endpoint)
            if clash.syncFormat == .yaml {
                let secret = readClashSecret()
                let host = clash.host
                let port = clash.port
                Task.detached(priority: .utility) {
                    _ = await ClashClient.triggerReload(host: host, port: port, secret: secret, configPath: path)
                }
            }
        case .manualFallback(_, _, let issue):
            note(issue, warning: true, kind: .endpoint)
        }
        return outcome
    }
}
