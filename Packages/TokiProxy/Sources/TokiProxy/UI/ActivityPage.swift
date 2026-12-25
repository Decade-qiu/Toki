import SwiftUI

struct ActivityPage: View {
    @ObservedObject var m: Model
    let panel: Panel
    @State private var copied = false
    private var p: ProxyPalette { panel.p }
    private func t(_ en: String, _ zh: String) -> String { m.t(en, zh) }

    private func title(_ kind: EventKind) -> String {
        switch kind {
        case .engine: return t("Proxy engine", "代理引擎")
        case .routing: return t("Rules", "规则")
        case .connection: return t("Connections", "转发连接")
        case .endpoint: return t("Endpoints", "节点")
        case .error: return t("Errors", "错误")
        }
    }

    var body: some View {
        let visible = m.events.filter { $0.matches(kind: m.activityKind, app: m.activityApp) }
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                panel.heading(m.phase == .running ? t("Current session", "本次会话") : t("Last session", "上次会话"))
                Spacer()
                Button {
                    let board = NSPasteboard.general
                    board.clearContents()
                    copied = board.setString(m.diagnostics, forType: .string)
                } label: {
                    Label(
                        copied ? t("Copied", "已复制") : t("Copy diagnostics", "复制脱敏诊断"),
                        systemImage: copied ? "checkmark" : "doc.on.doc")
                }.buttonStyle(.plain).font(.caption).foregroundStyle(p.accent)
                    .task(id: copied) {
                        if copied {
                            try? await Task.sleep(for: .seconds(2))
                            copied = false
                        }
                    }
            }
            panel.card {
                HStack {
                    VStack(alignment: .leading, spacing: 5) {
                        panel.hint(t("Total TCP connections", "累计转发连接数"))
                        Text(m.session.count.formatted()).font(.title2).monospacedDigit()
                    }
                    .help(
                        t(
                            "Counts each TCP connection reported by ProxyBridge during this session.",
                            "统计本次会话中 ProxyBridge 报告的每一次 TCP 连接。"))
                    Spacer()
                    VStack(alignment: .trailing, spacing: 5) {
                        panel.hint(t("Session duration", "会话时长"))
                        panel.sessionTime.font(.title2)
                    }
                }.padding(.vertical, 12)
                ForEach(m.config.applications.filter { m.session.counts[$0.id] != nil }) { app in
                    panel.line
                    Button {
                        m.activityApp = app.id
                        m.activityKind = nil
                    } label: {
                        HStack {
                            panel.appIcon(app).scaleEffect(0.65).frame(width: 24, height: 24)
                            Text(app.name).lineLimit(1)
                            Spacer()
                            if let date = m.session.lastByApp[app.id] {
                                Text(date.formatted(date: .omitted, time: .standard)).font(.caption).foregroundStyle(p.textSecondary)
                            }
                            Text("\(m.session.counts[app.id] ?? 0)").fontWeight(.semibold).frame(minWidth: 28, alignment: .trailing)
                        }.monospacedDigit().padding(.vertical, 6).contentShape(Rectangle())
                    }.buttonStyle(.plain)
                }
            }
            HStack {
                Picker(t("Apps", "应用"), selection: $m.activityApp) {
                    Text(t("All apps", "所有应用")).tag(nil as String?)
                    ForEach(m.config.applications) { Text($0.name).tag(Optional($0.id)) }
                }
                Picker(t("Activity", "日志"), selection: $m.activityKind) {
                    Text(t("All events", "全部事件")).tag(nil as EventKind?)
                    ForEach(EventKind.allCases, id: \.self) { Text(title($0)).tag(Optional($0)) }
                }
                Button(t("Clear", "清空")) { m.events.removeAll() }.disabled(m.events.isEmpty || m.simulated)
            }.labelsHidden().controlSize(.small)
            if m.events.count == Model.eventLimit {
                panel.hint(
                    t("Only the latest {count} events across all apps are kept.", "仅保留所有应用最近的 {count} 条事件。")
                        .replacingOccurrences(of: "{count}", with: String(Model.eventLimit)))
            }
            if visible.isEmpty { panel.hint(t("No events yet.", "暂无活动。")) }
            ForEach(visible) { event in
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(event.time.formatted(date: .omitted, time: .standard)).font(.caption).monospacedDigit().fixedSize()
                        .foregroundStyle(p.textSecondary)
                    Circle().fill(event.warning ? Color.orange : p.accent).frame(width: 6, height: 6)
                    let app = m.config.applications.first { $0.id == event.appID }?.name
                    switch event.content {
                    case .message(let message):
                        let node = event.endpointID.flatMap { m.config.endpoint($0)?.name }
                        Text((app ?? node ?? title(event.kind)) + " · " + m.text(message))
                            .font(.callout).fixedSize(horizontal: false, vertical: true)
                    case .connection(let connection, let number, let node):
                        connectionRow(connection, app: app, number: number, node: node)
                    }
                }
            }
        }
    }

    private func connectionRow(_ connection: ForwardedConnection, app: String?, number: Int, node: String?) -> some View {
        let source = app ?? connection.process
        let helper = connection.process != source && connection.process != connection.appID ? connection.process : nil
        let transport = connection.viaClashRule ? "Clash" : connection.proxyKind.label
        let route = ["TCP", transport, node, helper].compactMap { $0 }.joined(separator: " · ")
        return VStack(alignment: .leading, spacing: 3) {
            HStack(spacing: 5) {
                Text(source).fontWeight(.medium).lineLimit(1)
                Image(systemName: "arrow.right").font(.caption2).foregroundStyle(p.accent)
                Text(connection.destination).lineLimit(1).truncationMode(.middle)
            }.font(.callout)
            HStack(spacing: 6) {
                Text(route).lineLimit(1).truncationMode(.middle)
                Spacer(minLength: 0)
                Text("#\(number)").monospacedDigit().fixedSize()
            }.font(.caption).foregroundStyle(p.textSecondary)
        }
        .help("\(source) → \(connection.destination)\n\(route)")
        .contextMenu {
            if connection.host != nil {
                Button(t("Copy destination", "复制目标地址")) {
                    let board = NSPasteboard.general
                    board.clearContents()
                    board.setString(connection.destination, forType: .string)
                }
            }
        }
    }
}
