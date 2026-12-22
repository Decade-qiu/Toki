import SwiftUI
import TokiCore

extension AppModel {
    func insightTitle(_ section: InsightSection) -> String {
        switch section {
        case .agents: t("AGENTS", "工具")
        case .models: t("MODELS", "模型")
        case .cache: t("CACHE BY MODEL", "按模型统计缓存")
        case .skills: t("SKILLS", "技能用量")
        case .mcp: t("MCP CALLS", "MCP 调用")
        }
    }
}

struct Insights: View {
    @ObservedObject var model: AppModel
    @Environment(\.tokiAccent) private var accent

    var body: some View {
        if let r = model.report {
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
                divider
                agentBreakdown(r)
                divider
                modelBreakdown(r, rows: models, indices: indices)
                divider
                ModelCache(model: model, report: r, indices: indices)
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
                Text(model.insightTitle(.models)).captionStyle()
                Spacer()
                let unpriced = model.modelMetric == .cost ? report.unpriced : []
                if !unpriced.isEmpty {
                    Text(model.counted("Unpriced count", unpriced.count, "{count} unpriced", "{count} 个未计价"))
                        .font(.caption).foregroundStyle(Color.muted).help(unpriced.joined(separator: "\n"))
                }
                MetricSwitch(options: [(.tokens, model.t("Tokens", "Tokens")), (.cost, model.t("Cost", "费用"))],
                             selection: model.modelMetric) { model.modelMetric = $0 }
            }
            let cost = model.modelMetric == .cost
            BreakdownRows(model: model, section: .models, rows: cost ? report.costRows : rows,
                          format: cost ? .cost : .tokens, indices: indices)
        }
    }

    private func agentBreakdown(_ report: Report) -> some View {
        let metric = model.agentMetric ?? report.defaultAgentMetric
        let rows = report.sourceRows(for: metric)
        let summary = rows.isEmpty ? model.t("No data for this period", "当前周期暂无数据")
            : metric.format.display(rows.reduce(0) { $0 + $1.value }) + " · " + "\(rows.count) " + model.t("agents", "个工具")
        return VStack(alignment: .leading, spacing: 11) {
            HStack {
                Text(model.insightTitle(.agents)).captionStyle().fixedSize().help(summary)
                Spacer(minLength: 4)
                MetricSwitch(options: [
                    (.tokens, model.t("Tokens", "Tokens")), (.cost, model.t("Cost", "费用")),
                    (.sessions, model.t("Sessions", "会话")), (.messages, model.t("Messages", "消息"))
                ], selection: metric) { model.agentMetric = $0 }
            }
            BreakdownRows(model: model, section: .agents, rows: rows,
                          format: metric.format, indices: seriesIndices((report.bySource ?? []).map(\.name)))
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
    let section: InsightSection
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

private struct BreakdownRows: View {
    @ObservedObject var model: AppModel
    let section: InsightSection
    let rows: [InsightRow]
    let format: UsageFormat
    var indices: [String: Int] = [:]
    var hitRate: ((Int) -> Double)?
    var detail: ((Int) -> String)?
    @Environment(\.tokiAccent) private var accent
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var focus: Int?

    private var pie: Bool { model.settings[styleFor: section] == .pie }

    var body: some View {
        let total = rows.reduce(Int64(0)) { $0 + $1.value }
        if rows.isEmpty {
            Text(format == .cost ? model.t("No cost data", "暂无费用数据")
                                 : model.t("No data for this period", "当前周期暂无数据"))
                .foregroundStyle(Color.muted)
        } else if pie {
            HStack(alignment: .top, spacing: 18) {
                ring(total: total)
                VStack(alignment: .leading, spacing: 9) {
                    entries(total: total)
                }
                .frame(minHeight: 104)
            }
            .onChange(of: model.range) { _ in focus = nil }
            .onChange(of: rows.map(\.name)) { _ in focus = nil }
            .onDisappear { focus = nil }
        } else {
            entries(total: total)
        }
    }

    private func color(_ i: Int) -> Color { seriesColor(indices[rows[i].name] ?? i, accent) }

    @ViewBuilder private func entries(total: Int64) -> some View {
        let expanded = model.breakdowns.contains(section)
        ForEach(0..<(expanded ? rows.count : min(5, rows.count)), id: \.self) { i in
            let item = rows[i]
            let share = Double(item.value) / Double(max(1, total))
            let info = detail?(i) ?? (item.name + " · " + format.display(item.value, exact: true))
            let key = (section == .skills ? "skill:" : "mcp:") + item.name
            let open = model.drilldowns.contains(key)
            VStack(alignment: .leading, spacing: 5) {
                Group {
                    if item.models.isEmpty {
                        label(i, share: share, open: false)
                    } else {
                        Button {
                            withAnimation(reduceMotion ? nil : .easeInOut(duration: 0.16)) {
                                if open { model.drilldowns.remove(key) } else { model.drilldowns.insert(key) }
                            }
                        } label: {
                            label(i, share: share, open: open)
                        }.buttonStyle(.plain)
                    }
                }
                .help(!pie && hitRate != nil ? info : info + " · " + shareText(share))
                .onHover { inside in
                    if pie { focus = inside ? i : nil }
                }
                if open && !item.models.isEmpty {
                    ModelDrilldownList(model: model, rows: item.models, count: format == .count, narrow: pie)
                }
            }
        }
        MoreRows(model: model, section: section, count: rows.count)
    }

    private func label(_ i: Int, share: Double, open: Bool) -> some View {
        let item = rows[i]
        let drillable = section == .skills || section == .mcp
        let rate = hitRate?(i)
        let progress = rate ?? Double(item.value) / Double(max(1, rows.first?.value ?? 0))
        return HStack(spacing: 5) {
            if drillable {
                Image(systemName: "chevron.right")
                    .font(.system(size: 8, weight: .bold)).foregroundStyle(Color.muted)
                    .rotationEffect(.degrees(open ? 90 : 0))
                    .opacity(item.models.isEmpty ? 0 : 0.85).frame(width: 8)
            }
            swatch(color(i))
            Text(item.name).lineLimit(1).truncationMode(.tail)
                .frame(width: pie ? nil : (drillable ? 107 : 120), alignment: .leading)
            if pie {
                Spacer(minLength: 2)
                Text(format.display(item.value)).foregroundStyle(Color.muted).fixedSize()
            } else {
                Track(share: progress > 0 ? max(0.018, progress) : 0, fill: accent, rest: model.insightTrackRest)
                Text(format.display(item.value))
                    .frame(width: format == .cost ? 66 : 54, alignment: .trailing).foregroundStyle(Color.muted)
                Text(shareText(rate ?? share)).frame(width: 44, alignment: .trailing).bold()
            }
        }
        .foregroundStyle(pie && focus == i ? color(i) : Color.ink)
        .font(.system(size: 11.5, weight: .semibold)).lineLimit(1).minimumScaleFactor(0.8)
        .contentShape(Rectangle())
    }

    private func ring(total: Int64) -> some View {
        let selected = focus.flatMap { rows.indices.contains($0) ? rows[$0] : nil }
        let value = selected?.value ?? total
        let colors = rows.indices.map(color)
        return ZStack {
            Canvas { context, size in
                let circle = Path(ellipseIn: CGRect(origin: .zero, size: size).insetBy(dx: 9, dy: 9))
                context.stroke(circle, with: .color(.line), lineWidth: 16)
                guard total > 0 else { return }
                var start = 0.0
                for (i, row) in rows.enumerated() where row.value > 0 {
                    let end = start + Double(row.value) / Double(total)
                    let tint = colors[i].opacity(focus == nil || focus == i ? 1 : 0.35)
                    context.stroke(circle.trimmedPath(from: start, to: min(1, end)), with: .color(tint), lineWidth: 16)
                    start = end
                }
            }.rotationEffect(.degrees(-90))
            Text(format.display(value))
                .font(.system(size: 16, weight: .heavy, design: .rounded))
                .lineLimit(1).minimumScaleFactor(0.55).frame(width: 64)
        }.frame(width: 104, height: 104)
        .contentShape(Circle())
        .onContinuousHover { phase in
            guard case let .active(p) = phase else { focus = nil; return }
            let dx = p.x - 52, dy = p.y - 52
            guard (34...52).contains(hypot(dx, dy)) else { focus = nil; return }
            let turns = atan2(dx, -dy) / (2 * Double.pi)
            var remaining = (turns < 0 ? turns + 1 : turns) * Double(total)
            focus = rows.firstIndex { row in
                remaining -= Double(row.value)
                return remaining < 0
            }
        }
        .help((selected?.name ?? model.insightTitle(section)) + " · " + format.display(value, exact: true))
    }
}

private struct ModelCache: View {
    @ObservedObject var model: AppModel
    let report: Report
    let indices: [String: Int]

    var body: some View {
        let rows = report.cacheRows
        let totalCached = rows.reduce(Int64(0)) { $0 + $1.cached }
        let totalPrompt = rows.reduce(Int64(0)) { $0 + $1.promptTokens }
        let overallRate = totalPrompt > 0 ? Double(totalCached) / Double(totalPrompt) : report.totals.cacheHitRate

        VStack(alignment: .leading, spacing: 11) {
            HStack {
                Text(model.insightTitle(.cache)).captionStyle()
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
            } else {
                BreakdownRows(model: model, section: .cache,
                              rows: rows.map { InsightRow(name: $0.name, value: $0.cached) },
                              format: .tokens, indices: indices,
                              hitRate: { rows[$0].hitRate }, detail: { tooltip(rows[$0]) })
            }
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

    var body: some View {
        let hasBoth = report.hasSkillTokens && report.hasSkillCalls
        let activeMetric: SkillMetric = hasBoth ? (model.skillMetric ?? report.defaultSkillMetric) : report.defaultSkillMetric
        let isCount = activeMetric == .calls
        let rows = report.skillRows(for: activeMetric)
        let total = rows.reduce(0.0) { $0 + Double($1.value) }

        VStack(alignment: .leading, spacing: 11) {
            HStack {
                Text(hasBoth ? model.insightTitle(.skills)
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
            BreakdownRows(model: model, section: .skills, rows: rows, format: isCount ? .count : .tokens,
                          detail: { skillTooltip(rows[$0], isCount: isCount) })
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

    var body: some View {
        let rows = report.mcpRows
        let total = rows.reduce(0.0) { $0 + Double($1.value) }

        VStack(alignment: .leading, spacing: 11) {
            HStack {
                Text(model.insightTitle(.mcp)).captionStyle()
                Spacer()
                if !rows.isEmpty {
                    Text(total.formatted(.number.precision(.fractionLength(0))) + " · " + "\(rows.count) " +
                         model.t("servers", "个服务"))
                        .font(.system(size: 10, weight: .medium)).foregroundStyle(Color.muted)
                }
            }
            BreakdownRows(model: model, section: .mcp, rows: rows, format: .count, detail: { i in
                rows[i].name + " · " + model.counted("Call count", Int(rows[i].value), "{count} calls", "{count} 次调用")
            })
        }
    }
}

private struct ModelDrilldownList: View {
    @ObservedObject var model: AppModel
    let rows: [ModelBreakdownRow]
    let count: Bool
    let narrow: Bool
    @Environment(\.tokiAccent) private var accent

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            ForEach(rows.indices, id: \.self) { i in
                let item = rows[i]
                HStack(spacing: 5) {
                    Text(item.name).lineLimit(1).truncationMode(.tail).frame(width: narrow ? nil : 111, alignment: .leading)
                    if narrow {
                        Spacer(minLength: 0)
                    } else {
                        Track(share: max(0.02, item.share), fill: accent, rest: model.insightTrackRest, height: 4)
                    }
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
