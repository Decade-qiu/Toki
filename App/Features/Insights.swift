import SwiftUI
import TokiCore

struct Insights: View {
    @ObservedObject var model: AppModel
    let data: Dashboard
    @Environment(\.tokiAccent) private var accent

    var body: some View {
        if let r = data.snapshot.periods[model.period.rawValue] {
            let models = r.tokenRows
            let indices = seriesIndices(models.map(\.name))
            VStack(alignment: .leading, spacing: 13) {
                HStack(spacing: 0) {
                    metric(model.t("Input", "输入"), r.totals.input)
                    metric(model.t("Output", "输出"), r.totals.output)
                    metric(model.t("Reasoning", "推理"), r.totals.reasoning, optional: true)
                    metric(model.t("Prompts", "用户消息"), Int64(r.userMessages ?? 0), optional: true, count: true)
                }
                .padding(.vertical, 12)
                .background(accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 13))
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
                divider
                modelBreakdown(r, rows: models, indices: indices)
                divider
                ModelCache(model: model, report: r, indices: indices)
                divider
                agentBreakdown(r)
                divider
                SkillBreakdown(model: model, report: r)
                divider
                MCPBreakdown(model: model, report: r)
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

    private func modelBreakdown(_ report: Report, rows: [InsightRow], indices: [String: Int]) -> some View {
        VStack(alignment: .leading, spacing: 11) {
            HStack {
                Text(model.t("MODELS", "模型")).captionStyle()
                Spacer()
                let unpriced = model.modelMetric == .cost ? report.unpriced : []
                if !unpriced.isEmpty {
                    Text(model.counted("Unpriced count", unpriced.count, "{count} unpriced", "{count} 个未计价"))
                        .font(.caption).foregroundStyle(Color.muted).help(unpriced.joined(separator: "\n"))
                }
                MetricSwitch(options: [(.tokens, model.t("Tokens", "Tokens")), (.cost, model.t("Cost", "费用"))],
                             selection: model.modelMetric) { model.modelMetric = $0 }
            }
            switch model.modelMetric {
            case .tokens:
                ranking("models", rows, metric: .tokens, indices: indices)
            case .cost:
                ModelCosts(model: model, report: report, indices: indices)
            }
        }
    }

    private func agentBreakdown(_ report: Report) -> some View {
        let metric = model.agentMetric ?? report.defaultAgentMetric
        let rows = report.sourceRows(for: metric)
        let summary = rows.isEmpty ? model.t("No data for this period", "当前周期暂无数据")
            : metric.display(rows.reduce(0) { $0 + $1.value }) + " · " + "\(rows.count) " + model.t("agents", "个工具")
        return VStack(alignment: .leading, spacing: 11) {
            HStack {
                Text(model.t("AGENTS", "工具")).captionStyle().fixedSize().help(summary)
                Spacer(minLength: 4)
                MetricSwitch(options: [
                    (.tokens, model.t("Tokens", "Tokens")), (.cost, model.t("Cost", "费用")),
                    (.sessions, model.t("Sessions", "会话")), (.messages, model.t("Messages", "消息"))
                ], selection: metric) { model.agentMetric = $0 }
            }
            ranking("agents", rows, metric: metric, indices: seriesIndices((report.bySource ?? []).map(\.name)))
        }
    }

    @ViewBuilder private func ranking(_ key: String, _ rows: [InsightRow], metric: AgentMetric, indices: [String: Int]) -> some View {
        let expanded = model.breakdowns.contains(key)
        let total = rows.reduce(0.0) { $0 + Double($1.value) }
        let maximum = Double(max(1, rows.first?.value ?? 0))
        if rows.isEmpty {
            Text(metric == .cost ? model.t("No cost data", "暂无费用数据")
                                 : model.t("No data for this period", "当前周期暂无数据"))
                .foregroundStyle(Color.muted)
        }
        ForEach(0..<(expanded ? rows.count : min(5, rows.count)), id: \.self) { i in
            let item = rows[i]
            let value = Double(item.value)
            HStack(spacing: 5) {
                swatch(seriesColor(indices[item.name] ?? i, accent))
                Text(item.name).lineLimit(1).truncationMode(.tail).frame(width: 120, alignment: .leading)
                Track(share: max(0.018, value / maximum), fill: accent, rest: model.insightTrackRest)
                Text(metric.display(item.value))
                    .frame(width: metric == .cost ? 66 : 54, alignment: .trailing).foregroundStyle(Color.muted)
                Text(shareText(total > 0 ? value / total : 0))
                    .frame(width: 44, alignment: .trailing).bold()
            }
            .font(.system(size: 11.5, weight: .semibold)).lineLimit(1).minimumScaleFactor(0.8)
            .contentShape(Rectangle())
            .help(item.name + " · " + metric.display(item.value, exact: true) + " · " + shareText(value / total))
        }
        MoreRows(model: model, section: key, count: rows.count)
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

private func currency(_ cents: Double) -> String { String(format: "$%.2f", cents / 100) }

private extension AgentMetric {
    func display(_ value: Int64, exact: Bool = false) -> String {
        switch self {
        case .tokens: exact ? value.formatted() + " tokens" : compact(value)
        case .cost: currency(Double(value))
        case .sessions, .messages: value.formatted()
        }
    }
}

private extension AppModel {
    var insightTrackRest: Color { .ink.opacity(isGray ? 0.15 : 0.06) }
}

private struct MetricSwitch<Metric: Hashable>: View {
    let options: [(Metric, String)]
    let selection: Metric
    let select: (Metric) -> Void
    @Environment(\.tokiAccent) private var accent
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        HStack(spacing: 2) {
            ForEach(options, id: \.0) { metric, title in
                let active = selection == metric
                Button {
                    choose(metric)
                } label: {
                    Text(title)
                        .font(.system(size: 10, weight: .bold))
                        .lineLimit(1).minimumScaleFactor(0.8)
                        .foregroundStyle(active ? accent : Color.muted)
                        .padding(.horizontal, 6).padding(.vertical, 2)
                        .background(active ? accent.opacity(0.14) : .clear, in: RoundedRectangle(cornerRadius: 4.5))
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(active ? .isSelected : [])
            }
        }
        .padding(2)
        .background {
            // Only Tab should focus the group. Pointer clicks belong to the plain buttons.
            RoundedRectangle(cornerRadius: 6)
                .fill(Color.ink.opacity(0.055))
                .focusable()
                .onMoveCommand { direction in
                    guard direction == .left || direction == .right,
                          let index = options.firstIndex(where: { $0.0 == selection }) else { return }
                    let offset = direction == .left ? -1 : 1
                    choose(options[(index + offset + options.count) % options.count].0)
                }
                .allowsHitTesting(false)
        }
    }

    private func choose(_ metric: Metric) {
        withAnimation(reduceMotion ? nil : .easeInOut(duration: 0.14)) {
            select(metric)
        }
    }
}

private func seriesIndices(_ names: [String]) -> [String: Int] {
    Dictionary(names.enumerated().map { ($1, $0) }, uniquingKeysWith: min)
}

private func seriesColor(_ i: Int, _ accent: Color) -> Color {
    if i == 0 { return accent }
    // Continue around the hue wheel for arbitrarily long lists.
    let hue = (0.43 + Double(i) * 0.61803398875).truncatingRemainder(dividingBy: 1)
    return Color(hue: hue, saturation: i.isMultiple(of: 2) ? 0.48 : 0.60, brightness: 0.88)
}

private func swatch(_ color: Color, size: CGFloat = 7) -> some View {
    RoundedRectangle(cornerRadius: 2).fill(color).frame(width: size, height: size)
}

private func shareText(_ share: Double) -> String {
    if share <= 0 { return "0.0%" }
    if share < 0.0005 { return "<0.1%" }
    if share >= 0.9995 { return "100%" }
    return String(format: "%.1f%%", 100 * share)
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
    let indices: [String: Int]
    @State private var focus: Int?

    var body: some View {
        let rows = report.costRows
        let colors = rows.enumerated().map { seriesColor(indices[$1.name] ?? $0, accent) }
        let total = rows.reduce(0.0) { $0 + Double($1.value) }
        let expanded = model.breakdowns.contains("models")
        let selected = focus.flatMap { rows.indices.contains($0) ? rows[$0] : nil }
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
                    .contentShape(Rectangle())
                    .help(rows[i].name + " · " + currency(Double(rows[i].value)) + " · " + shareText(Double(rows[i].value) / total))
                    .onHover { focus = $0 ? i : nil }
                }
                MoreRows(model: model, section: "models", count: rows.count)
            }
        }
    }
}

private struct ModelCache: View {
    @ObservedObject var model: AppModel
    let report: Report
    let indices: [String: Int]
    @Environment(\.tokiAccent) private var accent

    var body: some View {
        let rows = report.cacheRows
        let expanded = model.breakdowns.contains("cache")
        let totalCached = rows.reduce(Int64(0)) { $0 + $1.cached }
        let totalPrompt = rows.reduce(Int64(0)) { $0 + $1.promptTokens }
        let overallRate = totalPrompt > 0 ? Double(totalCached) / Double(totalPrompt) : report.totals.cacheHitRate

        VStack(alignment: .leading, spacing: 11) {
            HStack {
                Text(model.t("CACHE BY MODEL", "按模型统计缓存")).captionStyle()
                Spacer()
                if !rows.isEmpty {
                    Text(compact(totalCached) + " · " + shareText(overallRate) + " " + model.t("hit", "命中"))
                        .font(.system(size: 10, weight: .medium)).foregroundStyle(Color.muted)
                }
            }
            if rows.isEmpty {
                let needsRefresh = report.totals.cached > 0 || report.totals.input > 0
                Text(needsRefresh
                     ? model.t("Refresh to view per-model cache", "刷新后可查看各模型缓存明细")
                     : model.t("No data for this period", "当前周期暂无数据"))
                    .foregroundStyle(Color.muted)
            }
            ForEach(0..<(expanded ? rows.count : min(5, rows.count)), id: \.self) { i in
                let row = rows[i]
                let color = seriesColor(indices[row.name] ?? i, accent)
                HStack(spacing: 5) {
                    swatch(color)
                    Text(row.name).lineLimit(1).truncationMode(.tail).frame(width: 120, alignment: .leading)
                    Track(share: row.hitRate > 0 ? max(0.018, row.hitRate) : 0, fill: accent, rest: model.insightTrackRest)
                    Text(compact(row.cached))
                        .frame(width: 54, alignment: .trailing).foregroundStyle(Color.muted)
                    Text(shareText(row.hitRate))
                        .frame(width: 44, alignment: .trailing).bold()
                }
                .font(.system(size: 11.5, weight: .semibold)).lineLimit(1).minimumScaleFactor(0.8)
                .contentShape(Rectangle())
                .help(tooltip(row))
            }
            MoreRows(model: model, section: "cache", count: rows.count)
        }
    }

    private func tooltip(_ row: ModelCacheRow) -> String {
        var parts = [
            row.name,
            model.t("Hit rate ", "命中率 ") + shareText(row.hitRate),
            model.t("Cached ", "缓存读取 ") + row.cached.formatted(),
            model.t("Uncached input ", "未命中输入 ") + row.input.formatted()
        ]
        if row.cacheCreation > 0 {
            parts.append(model.t("Cache write ", "缓存写入 ") + row.cacheCreation.formatted())
        }
        return parts.joined(separator: " · ")
    }
}

private struct SkillBreakdown: View {
    @ObservedObject var model: AppModel
    let report: Report
    @Environment(\.tokiAccent) private var accent
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let hasBoth = report.hasSkillTokens && report.hasSkillCalls
        let activeMetric: SkillMetric = hasBoth ? (model.skillMetric ?? report.defaultSkillMetric) : report.defaultSkillMetric
        let isCount = activeMetric == .calls
        let rows = report.skillRows(for: activeMetric)
        let expanded = model.breakdowns.contains("skills")
        let total = rows.reduce(0.0) { $0 + Double($1.value) }
        let maximum = Double(max(1, rows.first?.value ?? 0))

        VStack(alignment: .leading, spacing: 11) {
            HStack {
                Text(hasBoth ? model.t("SKILLS", "技能用量")
                     : (isCount ? model.t("SKILL CALLS", "技能调用") : model.t("SKILL TOKENS", "技能 TOKENS")))
                    .captionStyle()
                Spacer()
                if hasBoth {
                    MetricSwitch(options: [(.tokens, model.t("Tokens", "Tokens")), (.calls, model.t("Calls", "调用"))],
                                 selection: activeMetric) { model.skillMetric = $0 }
                } else if isCount && !rows.isEmpty {
                    Text(total.formatted(.number.precision(.fractionLength(0))) + " · " + "\(rows.count) " +
                         model.t("skills", "个技能"))
                        .font(.system(size: 10, weight: .medium)).foregroundStyle(Color.muted)
                }
            }
            if rows.isEmpty {
                Text(model.t("No data for this period", "当前周期暂无数据")).foregroundStyle(Color.muted)
            }
            ForEach(0..<(expanded ? rows.count : min(5, rows.count)), id: \.self) { i in
                let item = rows[i]
                let drillKey = "skill:\(item.name)"
                let open = model.drilldowns.contains(drillKey)
                let canDrill = !item.models.isEmpty
                VStack(alignment: .leading, spacing: 5) {
                    Button {
                        guard canDrill else { return }
                        withAnimation(reduceMotion ? nil : .easeInOut(duration: 0.16)) {
                            if open { model.drilldowns.remove(drillKey) } else { model.drilldowns.insert(drillKey) }
                        }
                    } label: {
                        HStack(spacing: 5) {
                            Image(systemName: "chevron.right")
                                .font(.system(size: 8, weight: .bold))
                                .foregroundStyle(Color.muted)
                                .rotationEffect(.degrees(open ? 90 : 0))
                                .opacity(canDrill ? 0.85 : 0)
                                .frame(width: 8)
                            swatch(seriesColor(i, accent))
                            Text(item.name).lineLimit(1).truncationMode(.tail).frame(width: 107, alignment: .leading)
                            Track(share: max(0.018, Double(item.value) / maximum), fill: accent, rest: model.insightTrackRest)
                            Text(isCount ? item.value.formatted() : compact(item.value))
                                .frame(width: 54, alignment: .trailing).foregroundStyle(Color.muted)
                            Text(shareText(total > 0 ? Double(item.value) / total : 0))
                                .frame(width: 44, alignment: .trailing).bold()
                        }
                        .font(.system(size: 11.5, weight: .semibold)).lineLimit(1).minimumScaleFactor(0.8)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .help(skillTooltip(item, isCount: isCount))

                    if open && canDrill {
                        ModelDrilldownList(model: model, rows: item.models, count: isCount)
                    }
                }
            }
            MoreRows(model: model, section: "skills", count: rows.count)
        }
    }

    private func skillTooltip(_ item: InsightRow, isCount: Bool) -> String {
        var parts = [item.name]
        if isCount {
            parts.append(model.counted("Call count", Int(item.value), "{count} calls", "{count} 次调用"))
            if let tokens = item.secondary, tokens > 0 {
                parts.append(tokens.formatted() + " tokens")
            }
        } else {
            parts.append(item.value.formatted() + " tokens")
            if let calls = item.secondary, calls > 0 {
                parts.append(model.counted("Call count", Int(calls), "{count} calls", "{count} 次调用"))
            }
        }
        return parts.joined(separator: " · ")
    }
}

private struct MCPBreakdown: View {
    @ObservedObject var model: AppModel
    let report: Report
    @Environment(\.tokiAccent) private var accent
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let rows = report.mcpRows
        let expanded = model.breakdowns.contains("mcp")
        let total = rows.reduce(0.0) { $0 + Double($1.value) }
        let maximum = Double(max(1, rows.first?.value ?? 0))

        VStack(alignment: .leading, spacing: 11) {
            HStack {
                Text(model.t("MCP CALLS", "MCP 调用")).captionStyle()
                Spacer()
                if !rows.isEmpty {
                    Text(total.formatted(.number.precision(.fractionLength(0))) + " · " + "\(rows.count) " +
                         model.t("servers", "个服务"))
                        .font(.system(size: 10, weight: .medium)).foregroundStyle(Color.muted)
                }
            }
            if rows.isEmpty {
                Text(model.t("No data for this period", "当前周期暂无数据")).foregroundStyle(Color.muted)
            }
            ForEach(0..<(expanded ? rows.count : min(5, rows.count)), id: \.self) { i in
                let item = rows[i]
                let drillKey = "mcp:\(item.name)"
                let open = model.drilldowns.contains(drillKey)
                let canDrill = !item.models.isEmpty
                VStack(alignment: .leading, spacing: 5) {
                    Button {
                        guard canDrill else { return }
                        withAnimation(reduceMotion ? nil : .easeInOut(duration: 0.16)) {
                            if open { model.drilldowns.remove(drillKey) } else { model.drilldowns.insert(drillKey) }
                        }
                    } label: {
                        HStack(spacing: 5) {
                            Image(systemName: "chevron.right")
                                .font(.system(size: 8, weight: .bold))
                                .foregroundStyle(Color.muted)
                                .rotationEffect(.degrees(open ? 90 : 0))
                                .opacity(canDrill ? 0.85 : 0)
                                .frame(width: 8)
                            swatch(seriesColor(i, accent))
                            Text(item.name).lineLimit(1).truncationMode(.tail).frame(width: 107, alignment: .leading)
                            Track(share: max(0.018, Double(item.value) / maximum), fill: accent, rest: model.insightTrackRest)
                            Text(item.value.formatted())
                                .frame(width: 54, alignment: .trailing).foregroundStyle(Color.muted)
                            Text(shareText(total > 0 ? Double(item.value) / total : 0))
                                .frame(width: 44, alignment: .trailing).bold()
                        }
                        .font(.system(size: 11.5, weight: .semibold)).lineLimit(1).minimumScaleFactor(0.8)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .help(item.name + " · " + model.counted("Call count", Int(item.value), "{count} calls", "{count} 次调用"))

                    if open && canDrill {
                        ModelDrilldownList(model: model, rows: item.models, count: true)
                    }
                }
            }
            MoreRows(model: model, section: "mcp", count: rows.count)
        }
    }
}

private struct ModelDrilldownList: View {
    @ObservedObject var model: AppModel
    let rows: [ModelBreakdownRow]
    let count: Bool
    @Environment(\.tokiAccent) private var accent

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            ForEach(rows.indices, id: \.self) { i in
                let item = rows[i]
                HStack(spacing: 5) {
                    Text(item.name).lineLimit(1).truncationMode(.tail).frame(width: 111, alignment: .leading)
                    Track(share: max(0.02, item.share), fill: accent, rest: model.insightTrackRest, height: 4)
                    Text(count ? item.value.formatted() : compact(item.value))
                        .frame(width: 48, alignment: .trailing).foregroundStyle(Color.muted)
                    Text(shareText(item.share))
                        .frame(width: 42, alignment: .trailing).bold()
                }
                .font(.system(size: 10.5, weight: .semibold)).lineLimit(1).minimumScaleFactor(0.8)
                .contentShape(Rectangle())
                .help(tooltip(item))
            }
        }
        .padding(.horizontal, 9)
        .padding(.vertical, 7)
        .background(Color.ink.opacity(0.038), in: RoundedRectangle(cornerRadius: 8))
        .padding(.leading, 12)
    }

    private func tooltip(_ item: ModelBreakdownRow) -> String {
        var parts = [
            item.name,
            count
                ? model.counted("Call count", Int(item.value), "{count} calls", "{count} 次调用")
                : item.value.formatted() + " tokens",
            shareText(item.share)
        ]
        if let secondary = item.secondary, secondary > 0 {
            parts.append(count
                         ? secondary.formatted() + " tokens"
                         : model.counted("Call count", Int(secondary), "{count} calls", "{count} 次调用"))
        }
        return parts.joined(separator: " · ")
    }
}
