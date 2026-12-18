import SwiftUI

struct Panel: View {
    @ObservedObject var m: Model
    let back: () -> Void
    @Environment(\.colorScheme) private var scheme

    private var dark: Bool { scheme == .dark }
    private var palette: ProxyPalette { m.visualTheme.palette(dark: dark) }
    private var copy: ProxyCopy { ProxyCopy.forLanguage(m.language) }
    private var signal: Color {
        if m.needsAttention { return palette.warning }
        if m.phase.busy { return Color(red: 0.36, green: 0.58, blue: 0.96) }
        return m.enabled ? palette.accent : palette.textSecondary
    }

    var body: some View {
        VStack(spacing: 0) {
            toolbar
            if m.simulated {
                Text(m.language.hasPrefix("zh") ? "示例 · 不会启动或更改代理" : "Sample · Proxy controls are disabled")
                    .font(.caption).foregroundStyle(palette.textSecondary).padding(.bottom, 4)
            }
            tabBar
            Rectangle().fill(palette.divider).frame(height: 1)
            Group {
                switch m.selectedTab {
                case .overview:
                    ScrollView(.vertical) {
                        overviewContent.frame(maxWidth: 520).frame(maxWidth: .infinity)
                    }
                case .config:
                    ScrollView(.vertical) {
                        configContent.frame(maxWidth: 520).frame(maxWidth: .infinity)
                    }
                case .logs:
                    logsContent
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .foregroundStyle(palette.textPrimary)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .background(palette.canvas.ignoresSafeArea())
        .onChange(of: m.selectedTab) { tab in
            if tab == .config && m.envCheck.checkedAt == nil {
                m.checkEnvironment()
            }
        }
    }

    // MARK: - Top Navigation Bar

    private var toolbar: some View {
        HStack(spacing: 8) {
            Button { back() } label: {
                Image(systemName: "chevron.left")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(palette.textSecondary)
                    .frame(width: 26, height: 28)
                    .contentShape(Rectangle())
            }
            .keyboardShortcut(.cancelAction)
            .accessibilityLabel(copy.backToToki)
            .help(copy.backToToki)

            HStack(spacing: 7) {
                Image(systemName: "square.3.layers.3d")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(palette.accent)
                Text(copy.title)
                    .font(.system(size: 15, weight: .semibold, design: .rounded))
                    .lineLimit(1)
            }

            Spacer(minLength: 4)

            Circle()
                .fill(signal)
                .frame(width: 7, height: 7)
                .accessibilityHidden(true)

            Button {
                m.inspect()
                m.probe(user: true)
                if m.selectedTab == .config {
                    m.checkEnvironment()
                }
            } label: {
                Image(systemName: "arrow.clockwise")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(palette.textSecondary)
                    .frame(width: 26, height: 28)
                    .contentShape(Rectangle())
            }
            .disabled(m.simulated || m.probing || m.checkingEnvironment)
            .help(copy.refreshHelp)
            .accessibilityLabel(copy.refreshHelp)
        }
        .buttonStyle(.plain)
        .padding(.horizontal, 12)
        .frame(height: 44)
    }

    private var tabBar: some View {
        HStack(spacing: 22) {
            tabButton(.overview, title: copy.tabOverview)
            tabButton(.config, title: copy.tabConfig)
            tabButton(.logs, title: copy.tabLogs, badge: m.events.isEmpty ? nil : m.events.count)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 16)
        .frame(height: 36)
    }

    private func tabButton(_ tab: ProxyTab, title: String, badge: Int? = nil) -> some View {
        let active = m.selectedTab == tab
        return Button {
            m.selectedTab = tab
        } label: {
            VStack(spacing: 0) {
                Spacer(minLength: 0)
                HStack(spacing: 4) {
                    Text(title)
                        .font(.system(size: 12, weight: active ? .semibold : .medium))
                        .foregroundStyle(active ? palette.accent : palette.textSecondary)
                    if let badge {
                        Text("\(badge)")
                            .font(.system(size: 9.5, weight: .semibold, design: .rounded))
                            .monospacedDigit()
                            .foregroundStyle(active ? palette.accent : palette.textSecondary)
                            .padding(.horizontal, 5)
                            .padding(.vertical, 1)
                            .background(
                                (active ? palette.accent.opacity(0.16) : palette.surfaceStrong),
                                in: Capsule()
                            )
                    }
                }
                Spacer(minLength: 0)
                Rectangle()
                    .fill(active ? palette.accent : Color.clear)
                    .frame(height: 2)
            }
            .fixedSize(horizontal: true, vertical: false)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    // MARK: - Tab 1: Overview

    private var overviewContent: some View {
        VStack(alignment: .leading, spacing: 13) {
            // Proxy layer master card
            VStack(spacing: 12) {
                HStack(spacing: 10) {
                    Image(systemName: m.needsAttention ? "exclamationmark.triangle.fill" : "shield.lefthalf.filled")
                        .font(.system(size: 18, weight: .semibold))
                        .foregroundStyle(signal)
                        .frame(width: 36, height: 36)
                        .background(signal.opacity(dark ? 0.16 : 0.12), in: Circle())
                    VStack(alignment: .leading, spacing: 2) {
                        Text(m.headline(copy: copy))
                            .font(.system(size: 16, weight: .semibold))
                            .lineLimit(1)
                        Text(copy.layerSubtitle)
                            .font(.system(size: 11))
                            .foregroundStyle(palette.textSecondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.82)
                    }
                    Spacer(minLength: 0)
                    if m.phase.busy { ProgressView().controlSize(.small) }
                    Toggle(copy.title, isOn: Binding(get: { m.enabled }, set: { $0 ? m.start() : m.stop() }))
                        .labelsHidden()
                        .disabled(m.simulated || m.phase == .stopping)
                }

                if let tip = m.info ?? warning {
                    HStack(alignment: .top, spacing: 6) {
                        Image(systemName: "exclamationmark.circle.fill")
                            .font(.system(size: 12))
                            .foregroundStyle(palette.warning)
                            .padding(.top, 1)
                        Text(tip)
                            .font(.system(size: 11.5))
                            .foregroundStyle(palette.textPrimary)
                            .fixedSize(horizontal: false, vertical: true)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .padding(9)
                    .background(palette.warning.opacity(dark ? 0.16 : 0.11), in: RoundedRectangle(cornerRadius: 9))
                }

                Button { m.openGemini() } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "arrow.up.forward.app")
                        Text(m.phase == .running ? (m.gemini ? copy.switchToGemini : copy.openGemini) : copy.startAndOpenGemini)
                    }
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundStyle(palette.accentForeground)
                    .frame(maxWidth: .infinity)
                    .frame(height: 34)
                    .background(palette.accent, in: RoundedRectangle(cornerRadius: 9))
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(m.simulated || m.phase.busy)
                .opacity(m.phase.busy ? 0.5 : 1)
            }
            .padding(13)
            .background(signal.opacity(dark ? 0.11 : 0.065), in: RoundedRectangle(cornerRadius: 14))
            .overlay(
                RoundedRectangle(cornerRadius: 14)
                    .strokeBorder(signal.opacity(dark ? 0.22 : 0.14), lineWidth: 1)
            )

            // Managed app profile card (extensible for future apps/rules)
            VStack(alignment: .leading, spacing: 8) {
                HStack {
                    sectionHeading(copy.managedApps)
                    Spacer()
                    let ruleActive = m.phase == .running
                    Text(ruleActive ? copy.activeRuleCount : copy.configuredRuleCount)
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(ruleActive ? palette.accent : palette.textSecondary)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2)
                        .background(
                            (ruleActive ? palette.accent.opacity(dark ? 0.16 : 0.1) : palette.surfaceStrong),
                            in: Capsule()
                        )
                }

                VStack(alignment: .leading, spacing: 11) {
                    HStack(spacing: 8) {
                        Image(systemName: "sparkle")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(m.enabled ? palette.accent : palette.textSecondary)
                            .frame(width: 26, height: 26)
                            .background((m.enabled ? palette.accent : palette.textSecondary).opacity(0.13), in: RoundedRectangle(cornerRadius: 7))

                        VStack(alignment: .leading, spacing: 1) {
                            HStack(spacing: 5) {
                                Text("Gemini")
                                    .font(.system(size: 13, weight: .semibold))
                                Text(copy.ruleScopeChip)
                                    .font(.system(size: 9.5, weight: .semibold, design: .monospaced))
                                    .foregroundStyle(palette.textSecondary)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .background(palette.surfaceStrong, in: RoundedRectangle(cornerRadius: 4))
                            }
                            Text(Profile.app)
                                .font(.system(size: 10, design: .monospaced))
                                .foregroundStyle(palette.textSecondary)
                                .lineLimit(1)
                        }

                        Spacer(minLength: 4)

                        Text(m.gemini ? (m.auth.failed ? copy.authRefreshFailed : copy.appRunning) : copy.appNotRunning)
                            .font(.system(size: 10.5, weight: .medium))
                            .foregroundStyle(m.auth.failed && m.gemini ? palette.warning : palette.textSecondary)
                    }

                    Rectangle().fill(palette.divider).frame(height: 1)

                    VStack(alignment: .leading, spacing: 7) {
                        Text(m.session.ended == nil ? copy.thisSession : copy.lastSession)
                            .font(.system(size: 10.5, weight: .semibold))
                            .foregroundStyle(palette.textSecondary)
                        HStack(spacing: 0) {
                            metric(copy.connections, m.session.started == nil ? "—" : m.session.count.formatted())
                            Rectangle().fill(palette.divider).frame(width: 1, height: 26)
                            if m.session.started != nil && m.session.ended == nil {
                                TimelineView(.periodic(from: .now, by: 1)) { context in
                                    metric(copy.uptime, m.session.duration(at: context.date))
                                }
                            } else {
                                metric(copy.uptime, m.session.duration(at: .now))
                            }
                            Rectangle().fill(palette.divider).frame(width: 1, height: 26)
                            metric(copy.lastForward, time(m.session.latest))
                        }
                    }

                    Rectangle().fill(palette.divider).frame(height: 1)

                    VStack(alignment: .leading, spacing: 7) {
                        Text(copy.geminiAuth)
                            .font(.system(size: 10.5, weight: .semibold))
                            .foregroundStyle(palette.textSecondary)
                        HStack(spacing: 0) {
                            metric(copy.lastSuccess, time(m.auth.received))
                            Rectangle().fill(palette.divider).frame(width: 1, height: 24)
                            metric(copy.nextRefresh, time(m.gemini ? m.auth.next : nil))
                        }
                    }
                }
                .padding(12)
                .background(palette.surface, in: RoundedRectangle(cornerRadius: 12))
            }

            // Quick Upstream Health & Config shortcut bar
            HStack(spacing: 8) {
                HStack(spacing: 5) {
                    Circle()
                        .fill(m.socks == false ? palette.warning : (m.socks == true ? palette.accent : palette.textSecondary))
                        .frame(width: 6, height: 6)
                    Text("SOCKS5")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(palette.textSecondary)
                    Text(handshake)
                        .font(.system(size: 11, weight: .semibold, design: .monospaced))
                        .foregroundStyle(m.socks == false ? palette.warning : palette.accent)
                }

                Rectangle().fill(palette.divider).frame(width: 1, height: 14)

                HStack(spacing: 4) {
                    Text("TUN")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(palette.textSecondary)
                    Text(tunLabel)
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(m.tun == true ? palette.warning : palette.textSecondary)
                }

                Spacer(minLength: 4)

                Button {
                    m.selectedTab = .config
                } label: {
                    HStack(spacing: 3) {
                        Text(copy.quickConfig)
                        Image(systemName: "chevron.right").font(.system(size: 9.5, weight: .semibold))
                    }
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(palette.accent)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(palette.accent.opacity(dark ? 0.14 : 0.1), in: Capsule())
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 11)
            .padding(.vertical, 9)
            .background(palette.surface, in: RoundedRectangle(cornerRadius: 11))
        }
        .toggleStyle(.switch)
        .tint(palette.accent)
        .padding(14)
    }

    // MARK: - Tab 2: Config

    private var configContent: some View {
        VStack(alignment: .leading, spacing: 14) {
            // Section 1: Upstream Gateway
            VStack(alignment: .leading, spacing: 7) {
                sectionHeading(copy.upstreamSection)
                VStack(spacing: 0) {
                    configRow("network", copy.protocolLabel, "SOCKS5 (Clash Party)")
                    hairline
                    configRow("server.rack", copy.endpointLabel, Profile.upstream, monospaced: true)
                    hairline
                    HStack(spacing: 8) {
                        Image(systemName: "waveform.path.ecg")
                            .foregroundStyle(palette.textSecondary)
                            .frame(width: 16)
                        Text(copy.localHandshake)
                        Spacer(minLength: 6)
                        Text(handshake)
                            .monospacedDigit()
                            .foregroundStyle(m.socks == false ? palette.warning : palette.accent)
                        Button {
                            m.probe(user: true)
                        } label: {
                            Text(copy.testNow)
                                .font(.system(size: 10.5, weight: .semibold))
                                .foregroundStyle(palette.accent)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 3)
                                .background(palette.accent.opacity(dark ? 0.16 : 0.1), in: Capsule())
                        }
                        .buttonStyle(.plain)
                        .disabled(m.simulated || m.probing)
                    }
                    .font(.system(size: 12))
                    .frame(height: 34)
                    .help(copy.handshakeHelp)
                    hairline
                    configRow("shield", copy.clashTun, tunLabel,
                              valueColor: m.tun == true ? palette.warning : palette.textSecondary)
                }
                .padding(.horizontal, 12)
                .background(palette.surface, in: RoundedRectangle(cornerRadius: 12))

                Text(copy.upstreamHint)
                    .font(.system(size: 10.5))
                    .foregroundStyle(palette.textSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 2)
            }

            // Section 2: Forwarding Rule Scope
            VStack(alignment: .leading, spacing: 7) {
                HStack {
                    sectionHeading(copy.rulesSection)
                    Spacer()
                    Text("GeminiProxy-Phase1")
                        .font(.system(size: 10, weight: .medium, design: .monospaced))
                        .foregroundStyle(palette.textSecondary)
                }
                VStack(spacing: 0) {
                    configRow("app.badge", copy.targetApp, Profile.app, monospaced: true)
                    hairline
                    configRow("arrow.left.arrow.right", copy.protocolPort, "TCP · 443", monospaced: true)
                    hairline
                    configRow("globe", copy.dnsProxy, copy.offValue)
                    hairline
                    configRow("house", copy.localhostBypass, copy.excludedValue)
                    hairline
                    configRow("text.magnifyingglass", copy.sendDomain, copy.offValue)
                }
                .padding(.horizontal, 12)
                .background(palette.surface, in: RoundedRectangle(cornerRadius: 12))

                Text(copy.rulesHint)
                    .font(.system(size: 10.5))
                    .foregroundStyle(palette.textSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 2)
            }

            // Section 3: Automation
            VStack(alignment: .leading, spacing: 7) {
                sectionHeading(copy.automationSection)
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 8) {
                        Image(systemName: "arrow.triangle.2.circlepath")
                            .foregroundStyle(palette.accent)
                            .frame(width: 16)
                        Text(copy.followGemini)
                            .font(.system(size: 12, weight: .medium))
                        Spacer()
                        Toggle(copy.followGemini, isOn: $m.openWithGemini).disabled(m.simulated)
                            .controlSize(.small)
                            .labelsHidden()
                    }
                    Text(copy.followGeminiHelp)
                        .font(.system(size: 10.5))
                        .foregroundStyle(palette.textSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(12)
                .background(palette.surface, in: RoundedRectangle(cornerRadius: 12))
            }

            // Section 4: Environment Diagnostics
            VStack(alignment: .leading, spacing: 7) {
                HStack {
                    sectionHeading(copy.diagnosticsSection)
                    Spacer()
                    Button {
                        m.checkEnvironment()
                    } label: {
                        Text(m.checkingEnvironment ? copy.checking : copy.recheck)
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(palette.accent)
                    }
                    .buttonStyle(.plain)
                    .disabled(m.simulated || m.checkingEnvironment)
                }
                VStack(spacing: 0) {
                    diagnosticRow("ProxyBridge.app", ok: m.envCheck.proxyBridgeOK, detail: m.envCheck.proxyBridgeError)
                    hairline
                    diagnosticRow("Gemini.app", ok: m.envCheck.geminiAppOK, detail: m.envCheck.geminiAppError)
                    hairline
                    diagnosticRow(copy.clashTun, ok: m.tun.map { !$0 }, detail: m.tun == true ? copy.tunOn : nil, okLabel: copy.tunOff)
                    hairline
                    diagnosticRow("SOCKS5 " + Profile.upstream, ok: m.socks, detail: m.socks == false ? copy.connectFailed : nil, okLabel: handshake)
                }
                .padding(.horizontal, 12)
                .background(palette.surface, in: RoundedRectangle(cornerRadius: 12))
            }
        }
        .toggleStyle(.switch)
        .tint(palette.accent)
        .padding(14)
    }

    // MARK: - Tab 3: Logs

    private var logsContent: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Text(copy.logsPrivacyNote)
                    .font(.system(size: 11))
                    .foregroundStyle(palette.textSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 4)
                Button(copy.clearLogs) { m.events.removeAll() }
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(m.events.isEmpty ? palette.textSecondary.opacity(0.45) : palette.accent)
                    .buttonStyle(.plain)
                    .disabled(m.events.isEmpty)
            }

            if m.events.isEmpty {
                VStack(spacing: 8) {
                    Image(systemName: "list.bullet.rectangle")
                        .font(.system(size: 22))
                        .foregroundStyle(palette.textSecondary.opacity(0.6))
                    Text(copy.noLogs)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(palette.textSecondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.top, 46)
            } else {
                ScrollView {
                    VStack(spacing: 0) {
                        ForEach(m.events) { event in
                            HStack(alignment: .firstTextBaseline, spacing: 8) {
                                Circle()
                                    .fill(eventColor(event.kind))
                                    .frame(width: 6, height: 6)
                                    .offset(y: -1)
                                Text(m.timeText(event.time))
                                    .font(.system(size: 11, design: .monospaced))
                                    .monospacedDigit()
                                    .foregroundStyle(palette.textSecondary)
                                Text(event.text)
                                    .font(.system(size: 12))
                                    .foregroundStyle(palette.textPrimary)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                            .padding(.vertical, 9)
                            if event.id != m.events.last?.id {
                                hairline
                            }
                        }
                    }
                    .padding(.horizontal, 12)
                    .background(palette.surface, in: RoundedRectangle(cornerRadius: 12))
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .padding(14)
    }

    // MARK: - Helpers

    private var warning: String? {
        if m.phase == .running && m.socks == false { return copy.warnRestorePort }
        if m.tun == true { return copy.warnCloseTun }
        return nil
    }

    private var handshake: String {
        if m.probing { return copy.probing }
        if m.socks == false { return copy.connectFailed }
        guard let value = m.handshakeMS else { return "—" }
        return value < 1 ? "< 1 ms" : String(format: "%.1f ms", value)
    }

    private var tunLabel: String {
        m.tun.map { $0 ? copy.tunOn : copy.tunOff } ?? copy.tunUnknown
    }

    private func eventColor(_ kind: NoticeKind) -> Color {
        switch kind {
        case .success: return palette.accent
        case .warning: return palette.warning
        case .error: return Color(red: 0.92, green: 0.34, blue: 0.34)
        case .info: return palette.textSecondary.opacity(0.7)
        }
    }

    private func time(_ date: Date?) -> String {
        guard let date else { return "—" }
        return Calendar.current.isDateInToday(date) ? m.timeText(date)
            : date.formatted(.dateTime.month(.twoDigits).day(.twoDigits).hour(.twoDigits(amPM: .omitted)).minute(.twoDigits))
    }

    private var hairline: some View {
        Rectangle().fill(palette.divider).frame(height: 1)
    }

    private func sectionHeading(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 11.5, weight: .semibold))
            .foregroundStyle(palette.textSecondary)
            .textCase(.uppercase)
    }

    private func metric(_ title: String, _ value: String) -> some View {
        VStack(spacing: 3) {
            Text(title)
                .font(.system(size: 10.5))
                .foregroundStyle(palette.textSecondary)
            Text(value)
                .font(.system(size: 14.5, weight: .semibold, design: .rounded))
                .monospacedDigit()
                .lineLimit(1)
                .minimumScaleFactor(0.7)
        }
        .frame(maxWidth: .infinity)
    }

    private func configRow(
        _ icon: String,
        _ title: String,
        _ value: String,
        monospaced: Bool = false,
        valueColor: Color? = nil
    ) -> some View {
        HStack(spacing: 8) {
            Image(systemName: icon)
                .foregroundStyle(palette.textSecondary)
                .frame(width: 16)
            Text(title)
                .lineLimit(1)
            Spacer(minLength: 8)
            Text(value)
                .font(monospaced ? .system(size: 11.5, design: .monospaced) : .system(size: 12))
                .monospacedDigit()
                .foregroundStyle(valueColor ?? palette.textSecondary)
                .lineLimit(1)
                .truncationMode(.middle)
        }
        .font(.system(size: 12))
        .frame(height: 33)
    }

    private func diagnosticRow(
        _ title: String,
        ok: Bool?,
        detail: String?,
        okLabel: String? = nil
    ) -> some View {
        HStack(spacing: 8) {
            Image(systemName: ok == true ? "checkmark.circle.fill" : (ok == false ? "exclamationmark.triangle.fill" : "circle.dashed"))
                .font(.system(size: 12))
                .foregroundStyle(ok == true ? palette.accent : (ok == false ? palette.warning : palette.textSecondary))
                .frame(width: 16)
            Text(title)
                .font(.system(size: 12))
                .lineLimit(1)
            Spacer(minLength: 8)
            Text(ok == true ? (okLabel ?? copy.signatureOK) : (ok == false ? (detail ?? copy.connectFailed) : copy.notChecked))
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(ok == true ? palette.accent : (ok == false ? palette.warning : palette.textSecondary))
                .lineLimit(1)
                .truncationMode(.tail)
        }
        .frame(height: 33)
    }
}
