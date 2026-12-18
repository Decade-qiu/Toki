import SwiftUI
import TokiCore

struct Insights: View {
    @ObservedObject var model: AppModel
    let data: Dashboard
    @Environment(\.tokiAccent) private var accent

    var body: some View {
        if let r = data.snapshot.periods[model.period.rawValue] {
            VStack(alignment: .leading, spacing: 13) {
                HStack(spacing: 0) {
                    metric(model.t("Input", "输入"), r.totals.input)
                    metric(model.t("Output", "输出"), r.totals.output)
                    metric(model.t("Reasoning", "推理"), r.totals.reasoning, optional: true)
                    metric(model.t("Prompts", "用户消息"), Int64(r.userMessages ?? 0), optional: true, count: true)
                }
                .padding(.vertical, 12)
                .background(accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 13))
                let models = r.tokenRows
                ranking("models", model.t("TOKENS BY MODEL", "按模型统计 TOKENS"), models)
                divider
                ModelCosts(model: model, report: r, tokenOrder: models.map(\.name))
                HStack(spacing: 8) {
                    let messages = (r.messages ?? 0) > 0 ? r.messages ?? 0 : r.userMessages ?? 0
                    let sessions = messages == 0 && (r.sessions ?? 0) > 0
                    mini(sessions ? model.t("SESSIONS", "会话数") : model.t("MESSAGES", "消息数"),
                         (sessions ? r.sessions ?? 0 : messages).formatted(),
                         model.counted("Session count", r.sessions ?? 0, "{count} sessions", "{count} 个会话"),
                         (r.daily ?? []).map { Double((sessions ? $0.sessions : $0.messages) ?? 0) }, accent)
                    mini(model.t("COST TREND", "费用趋势"), r.totals.cost,
                         model.periodName, (r.daily ?? []).map { Double($0.costCents ?? 0) }, .fresh)
                }
                ranking("agents", r.hasSourceSessions ? model.t("SESSIONS BY AGENT", "按工具统计会话")
                        : model.t("TOKENS BY AGENT", "按工具统计 TOKENS"), r.sourceRows, count: r.hasSourceSessions)
                ranking("mcp", model.t("MCP CALLS", "MCP 调用"), r.mcpRows, count: true)
                ranking("skills", r.hasSkillTokens ? model.t("SKILL TOKENS", "技能 TOKENS")
                        : model.t("SKILL CALLS", "技能调用"), r.skillRows, count: !r.hasSkillTokens)
            }
        }
    }

    private var divider: some View { Color.line.frame(height: 1) }

    private func metric(_ name: String, _ value: Int64, optional: Bool = false, count: Bool = false) -> some View {
        VStack(spacing: 6) {
            Text(name).font(.system(size: 10.5, weight: .semibold)).foregroundStyle(Color.muted)
            Text(optional && value == 0 ? "—" : count ? value.formatted() : compact(value))
                .font(.system(size: 14, weight: .bold, design: .monospaced))
                .help(optional && value == 0 ? "—" : value.formatted())
        }
        .lineLimit(1).minimumScaleFactor(0.72).frame(maxWidth: .infinity)
        .overlay(alignment: .trailing) { if !count { Color.line.frame(width: 1) } }
    }

    @ViewBuilder private func ranking(_ key: String, _ name: String, _ rows: [InsightRow], count: Bool = false) -> some View {
        let expanded = model.breakdowns.contains(key)
        let total = rows.reduce(0.0) { $0 + Double($1.value) }
        let maximum = Double(max(1, rows.first?.value ?? 0))
        divider
        VStack(alignment: .leading, spacing: 11) {
            HStack {
                Text(name).captionStyle()
                Spacer()
                if count && !rows.isEmpty {
                    Text(total.formatted(.number.precision(.fractionLength(0))) + " · " + "\(rows.count) " +
                         (key == "mcp" ? model.t("servers", "个服务") : key == "agents" ? model.t("agents", "个工具") : model.t("skills", "个技能")))
                        .font(.system(size: 10, weight: .medium)).foregroundStyle(Color.muted)
                }
            }
            if rows.isEmpty {
                Text(model.t("No data for this period", "当前周期暂无数据")).foregroundStyle(Color.muted)
            }
            ForEach(0..<(expanded ? rows.count : min(5, rows.count)), id: \.self) { i in
                let item = rows[i]
                let value = Double(item.value)
                HStack(spacing: 5) {
                    swatch(seriesColor(i, accent))
                    Text(item.name).lineLimit(1).truncationMode(.tail).frame(width: 120, alignment: .leading)
                    Track(share: max(0.018, value / maximum), fill: accent)
                    Text(count ? item.value.formatted() : compact(item.value))
                        .frame(width: 54, alignment: .trailing).foregroundStyle(Color.muted)
                    Text(value / total < 0.0005 ? "<0.1%" : String(format: "%.1f%%", 100 * value / total))
                        .frame(width: 44, alignment: .trailing).bold()
                }
                .font(.system(size: 11.5, weight: .semibold)).lineLimit(1).minimumScaleFactor(0.8)
                .contentShape(Rectangle())
                .help(item.name + " · " + item.value.formatted() +
                      (item.calls.map { model.t(" · \($0) calls", " · 调用 \($0) 次") } ?? ""))
            }
            MoreRows(model: model, section: key, count: rows.count)
        }
    }

    private func mini(_ title: String, _ value: String, _ detail: String, _ values: [Double], _ color: Color) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(title).captionStyle()
            HStack(spacing: 4) {
                Text(value).font(.system(size: 16, weight: .bold, design: .rounded))
                    .lineLimit(1).minimumScaleFactor(0.65)
                Spacer(minLength: 0)
                Canvas { context, size in
                    guard let peak = values.max(), peak > 0 else { return }
                    var line = Path()
                    for (i, value) in values.enumerated() {
                        let p = CGPoint(x: size.width * Double(i) / Double(max(1, values.count - 1)),
                                        y: 2 + (size.height - 4) * (1 - value / peak))
                        if i == 0 { line.move(to: p) } else { line.addLine(to: p) }
                    }
                    context.stroke(line, with: .color(color), style: StrokeStyle(lineWidth: 1.6, lineJoin: .round))
                    line.addLine(to: CGPoint(x: size.width, y: size.height))
                    line.addLine(to: CGPoint(x: 0, y: size.height))
                    context.fill(line, with: .linearGradient(Gradient(colors: [color.opacity(0.3), .clear]),
                                                             startPoint: .zero, endPoint: CGPoint(x: 0, y: size.height)))
                }.frame(width: 52, height: 21)
            }
            Text(detail).font(.system(size: 10, weight: .medium)).foregroundStyle(Color.muted)
        }.padding(11).background(Color.ink.opacity(0.055), in: RoundedRectangle(cornerRadius: 10))
    }
}

private func seriesColor(_ i: Int, _ accent: Color) -> Color {
    if i == 0 { return accent }
    // Continue around the hue wheel for arbitrarily long lists.
    let hue = (0.43 + Double(i) * 0.61803398875).truncatingRemainder(dividingBy: 1)
    return Color(hue: hue, saturation: i.isMultiple(of: 2) ? 0.48 : 0.60, brightness: 0.88)
}

private func swatch(_ color: Color) -> some View {
    RoundedRectangle(cornerRadius: 2).fill(color).frame(width: 7, height: 7)
}

private struct MoreRows: View {
    @ObservedObject var model: AppModel
    let section: String
    let count: Int
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.tokiAccent) private var accent
    var body: some View {
        if count > 5 {
            let open = model.breakdowns.contains(section)
            Button {
                withAnimation(reduceMotion ? nil : .easeInOut(duration: 0.16)) {
                    if open { model.breakdowns.remove(section) } else { model.breakdowns.insert(section) }
                }
            } label: {
                HStack(spacing: 4) {
                    Text(open ? model.t("Show less", "收起") : model.more(count - 5))
                    Image(systemName: open ? "chevron.up" : "chevron.down").font(.system(size: 9, weight: .bold))
                }.foregroundStyle(accent).font(.system(size: 11, weight: .bold))
                    .padding(.horizontal, 6).frame(height: 19).background(accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 6))
            }.buttonStyle(.plain)
        }
    }
}

private struct ModelCosts: View {
    @ObservedObject var model: AppModel
    let report: Report
    @Environment(\.tokiAccent) private var accent
    let tokenOrder: [String]
    @State private var focus: Int?

    private func currency(_ cents: Double) -> String { String(format: "$%.2f", cents / 100) }

    var body: some View {
        let rows = report.costRows
        let indices = Dictionary(tokenOrder.enumerated().map { ($1, $0) }, uniquingKeysWith: min)
        let colors = rows.enumerated().map { seriesColor(indices[$1.name] ?? $0, accent) }
        let total = rows.reduce(0.0) { $0 + Double($1.value) }
        let expanded = model.breakdowns.contains("cost")
        let selected = focus.flatMap { rows.indices.contains($0) ? rows[$0] : nil }
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text(model.t("COST BY MODEL", "按模型统计费用")).captionStyle()
                Spacer()
                if !report.unpriced.isEmpty {
                    Text(model.t("\(report.unpriced.count) unpriced", "\(report.unpriced.count) 个未计价"))
                        .font(.caption).foregroundStyle(Color.muted).help(report.unpriced.joined(separator: "\n"))
                }
            }
            HStack(alignment: .top, spacing: 22) {
                ZStack {
                    Canvas { context, size in
                        let circle = Path(ellipseIn: CGRect(origin: .zero, size: size).insetBy(dx: 9, dy: 9))
                        context.stroke(circle, with: .color(.line), lineWidth: 16)
                        var start = 0.0
                        for (i, row) in rows.enumerated() {
                            let end = start + Double(row.value) / total
                            let tint = colors[i].opacity(focus == nil || focus == i ? 1 : 0.35)
                            context.stroke(circle.trimmedPath(from: start, to: end), with: .color(tint), lineWidth: 16)
                            start = end
                        }
                    }.rotationEffect(.degrees(-90))
                    Text(total > 0 ? currency(selected.map { Double($0.value) } ?? total) : "—")
                        .font(.system(size: 16, weight: .heavy, design: .rounded))
                        .lineLimit(1).minimumScaleFactor(0.55).frame(width: 61)
                }.frame(width: 104, height: 104)
                .contentShape(Circle())
                .onContinuousHover { phase in
                    guard case let .active(p) = phase else { focus = nil; return }
                    let dx = p.x - 52, dy = p.y - 52
                    guard (34...52).contains(hypot(dx, dy)) else { focus = nil; return }
                    let turns = atan2(dx, -dy) / (2 * Double.pi)
                    var remaining = (turns < 0 ? turns + 1 : turns) * total
                    focus = rows.firstIndex { row in
                        remaining -= Double(row.value)
                        return remaining < 0
                    }
                }
                .help(selected?.name ?? model.t("COST BY MODEL", "按模型统计费用"))
                .onChange(of: model.period) { _ in focus = nil }
                VStack(alignment: .leading, spacing: 9) {
                    if rows.isEmpty { Text(model.t("No cost data", "暂无费用数据")).foregroundStyle(Color.muted) }
                    ForEach(0..<(expanded ? rows.count : min(rows.count, 5)), id: \.self) { i in
                        HStack(spacing: 6) {
                            swatch(colors[i])
                            Text(rows[i].name).lineLimit(1)
                            Spacer(minLength: 3)
                            Text(currency(Double(rows[i].value))).foregroundStyle(Color.muted).fixedSize()
                        }
                        .foregroundStyle(focus == i ? colors[i] : Color.ink)
                        .contentShape(Rectangle()).help(rows[i].name)
                        .onHover { focus = $0 ? i : nil }
                    }
                    MoreRows(model: model, section: "cost", count: rows.count)
                }
            }
        }
    }
}
