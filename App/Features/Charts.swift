import SwiftUI
import TokiCore

enum UsageFormat {
    case tokens, cost, count

    func display(_ value: Int64, exact: Bool = false) -> String {
        switch self {
        case .tokens: exact ? value.formatted() + " tokens" : compact(value)
        case .cost: String(format: "$%.2f", Double(value) / 100)
        case .count: value.formatted()
        }
    }
}

extension AgentMetric {
    var format: UsageFormat {
        switch self {
        case .tokens: .tokens
        case .cost: .cost
        case .sessions, .messages, .prompts: .count
        }
    }

    func value(in bucket: Bucket) -> Int64 {
        switch self {
        case .tokens: bucket.tokens
        case .messages: bucket.messages
        case .prompts: bucket.userMessages
        case .sessions: bucket.sessions
        case .cost: bucket.costCents
        }
    }

    fileprivate func total(in report: Report) -> Int64 {
        switch self {
        case .tokens: report.totals.total
        case .messages: Int64(report.messages ?? 0)
        case .prompts: Int64(report.userMessages ?? 0)
        case .sessions: Int64(report.sessions ?? 0)
        case .cost: report.totals.costCents
        }
    }
}

struct Trend: View {
    let model: AppModel
    @ObservedObject private var interaction: ViewInteractionState
    @ObservedObject private var reports: ReportState
    @Environment(\.tokiAccent) private var accent
    @Environment(\.exportingPage) private var exporting
    let report: Report
    private var metric: AgentMetric { interaction.trendMetric }
    @State private var hover: Int?

    init(model: AppModel, report: Report) {
        self.model = model
        self.report = report
        _interaction = ObservedObject(wrappedValue: model.interaction)
        _reports = ObservedObject(wrappedValue: model.reports)
    }

    var body: some View {
        let total = metric.total(in: report)
        let bars = reports.bars
        let display = model.charts.trendDisplay(bars: bars, metric: metric, range: reports.range, language: model.language)
        let focused = hover.flatMap { bars.indices.contains($0) ? $0 : nil }
        VStack(spacing: 9) {
            HStack(spacing: 6) {
                if exporting {
                    Text(title(metric)).captionStyle()
                } else {
                    Menu {
                        Picker(selection: $interaction.trendMetric) {
                            ForEach([AgentMetric.tokens, .messages, .prompts, .sessions, .cost], id: \.self) { option in
                                Text(title(option)).tag(option)
                            }
                        } label: {
                            Text(title(metric))
                        }
                        .labelsHidden().pickerStyle(.inline)
                    } label: {
                        HStack(spacing: 4) {
                            Text(title(metric)).captionStyle()
                            Image(systemName: "chevron.down").font(.system(size: 9, weight: .bold))
                        }
                        .foregroundStyle(Color.muted)
                    }
                    .menuStyle(.button).buttonStyle(.plain)
                    .menuIndicator(.hidden).fixedSize()
                }
                Text(metric.format.display(total))
                    .font(.system(size: 11.5, weight: .bold)).foregroundStyle(Color.muted)
                    .help(metric.format.display(total, exact: true))
                Spacer(minLength: 0)
                if let index = focused ?? display.peak, focused != nil || display.values[index] > 0 {
                    Text((focused == nil ? model.t("Peak · ", "峰值 · ") : "") + display.stamps[index] + " · " + metric.format.display(display.values[index]))
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(focused == nil ? Color.muted : accent)
                }
            }.lineLimit(1).minimumScaleFactor(0.8).frame(height: 18)
            if metric == .prompts, total > 0, (display.peak.map { display.values[$0] } ?? 0) == 0 {
                Text(model.t("Refresh to view prompt details", "刷新后可查看用户消息明细"))
                    .foregroundStyle(Color.muted).frame(height: 102)
            } else {
                plot(display, focused: focused)
            }
        }
        .onChange(of: metric) { _ in hover = nil }
        .onChange(of: reports.range) { _ in hover = nil }
    }

    private func plot(_ display: ChartCache.TrendDisplay, focused: Int?) -> some View {
        let count = display.values.count
        return GeometryReader { proxy in
            let stride = proxy.size.width / CGFloat(max(1, count))
            let top = display.top
            ZStack(alignment: .topLeading) {
                ForEach(1..<5, id: \.self) { row in
                    Color.line.frame(height: 1).offset(y: 13.6 * CGFloat(row))
                }
                ForEach(display.values.indices, id: \.self) { index in
                    let value = display.values[index]
                    let height = value > 0 ? max(1, 68 * CGFloat(value) / top) : 0
                    let x = (CGFloat(index) + 0.5) * stride
                    RoundedRectangle(cornerRadius: 3, style: .continuous)
                        .fill(accent.opacity(focused == nil || index == hover ? 1 : 0.5))
                        .frame(width: min(24, stride * 0.71), height: height + 4)
                        .frame(height: height, alignment: .top).clipped()
                        .position(x: x, y: 68 - height / 2)
                        .accessibilityLabel(display.accessibilityLabels[index])
                    if let label = display.labels[index] {
                        Text(label).font(.system(size: 9.8, weight: .bold)).foregroundStyle(Color.muted)
                            .fixedSize().multilineTextAlignment(.center)
                            .frame(height: 26, alignment: .top)
                            .position(x: min(proxy.size.width - 10, max(10, x)), y: 88)
                    }
                }
            }
            .frame(width: proxy.size.width, height: 102, alignment: .topLeading)
            .contentShape(Rectangle())
            .onContinuousHover { phase in
                if case .active(let point) = phase, point.y <= 68 {
                    let next = Int(point.x / stride)
                    if next != hover { hover = next }
                } else if hover != nil {
                    hover = nil
                }
            }
        }.frame(height: 102)
    }

    private func title(_ metric: AgentMetric) -> String {
        switch metric {
        case .tokens: model.t("TOKEN TREND", "TOKEN 趋势")
        case .messages: model.t("MESSAGE TREND", "消息趋势")
        case .prompts: model.t("PROMPT TREND", "用户消息趋势")
        case .sessions: model.t("SESSION TREND", "会话趋势")
        case .cost: model.t("COST TREND", "费用趋势")
        }
    }
}
