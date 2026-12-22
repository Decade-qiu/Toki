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

    fileprivate func value(in bucket: Bucket) -> Int64 {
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
    @ObservedObject var model: AppModel
    @Environment(\.tokiAccent) private var accent
    @Environment(\.exportingPage) private var exporting
    let report: Report
    private var metric: AgentMetric { model.trendMetric }
    @State private var hover: Int?

    var body: some View {
        let total = metric.total(in: report)
        let bars = model.bars
        let values = bars.map { metric.value(in: $0) }
        let peak = values.indices.max { values[$0] < values[$1] }
        let focused = hover.flatMap { bars.indices.contains($0) ? $0 : nil }
        VStack(spacing: 9) {
            HStack(spacing: 6) {
                if exporting {
                    Text(title(metric)).captionStyle()
                } else {
                    Menu {
                        Picker(selection: $model.trendMetric) {
                            ForEach([AgentMetric.tokens, .messages, .prompts, .sessions, .cost], id: \.self) { option in
                                Text(title(option)).tag(option)
                            }
                        } label: { Text(title(metric)) }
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
                if let index = focused ?? peak, focused != nil || values[index] > 0 {
                    Text((focused == nil ? model.t("Peak · ", "峰值 · ") : "") +
                         stamp(bars[index]) + " · " + metric.format.display(values[index]))
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(focused == nil ? Color.muted : accent)
                }
            }.lineLimit(1).minimumScaleFactor(0.8).frame(height: 18)
            if metric == .prompts, total > 0, (peak.map { values[$0] } ?? 0) == 0 {
                Text(model.t("Refresh to view prompt details", "刷新后可查看用户消息明细"))
                    .foregroundStyle(Color.muted).frame(height: 102)
            } else {
                plot(bars, values: values, peak: peak, focused: focused)
            }
        }
        .onChange(of: metric) { _ in hover = nil }
        .onChange(of: model.range) { _ in hover = nil }
    }

    private func plot(_ bars: [Bucket], values: [Int64], peak: Int?, focused: Int?) -> some View {
        GeometryReader { proxy in
            let stride = proxy.size.width / CGFloat(max(1, bars.count))
            let top = CGFloat(max(1, peak.map { values[$0] } ?? 0))
            ZStack(alignment: .topLeading) {
                ForEach(1..<5, id: \.self) { row in
                    Color.line.frame(height: 1).offset(y: 13.6 * CGFloat(row))
                }
                ForEach(bars.indices, id: \.self) { index in
                    let item = bars[index]
                    let height = values[index] > 0 ? max(1, 68 * CGFloat(values[index]) / top) : 0
                    let x = (CGFloat(index) + 0.5) * stride
                    RoundedRectangle(cornerRadius: 3, style: .continuous)
                        .fill(accent.opacity(focused == nil || index == hover ? 1 : 0.5))
                        .frame(width: min(24, stride * 0.71), height: height + 4)
                        .frame(height: height, alignment: .top).clipped()
                        .position(x: x, y: 68 - height / 2)
                        .accessibilityLabel(stamp(item) + " · " + metric.format.display(values[index], exact: true))
                    if let label = label(item, index, bars.count) {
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
                if case let .active(point) = phase, point.y <= 68 {
                    let next = Int(point.x / stride)
                    if next != hover { hover = next }
                } else if hover != nil { hover = nil }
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

    private func stamp(_ item: Bucket) -> String {
        let date = item.date
        let d = Calendar.current.dateComponents([.year, .month, .day, .hour], from: date)
        let key = String(format: "%04d-%02d-%02d", d.year ?? 0, d.month ?? 0, d.day ?? 0)
        switch item.unit {
        case .hour: return key + String(format: " %02d:%02d", d.hour ?? 0, Calendar.current.component(.minute, from: date))
        case .year: return String(key.prefix(4))
        case .month: return String(key.prefix(7))
        default: return key
        }
    }

    private func label(_ item: Bucket, _ index: Int, _ count: Int) -> String? {
        let date = item.date
        let cal = Calendar.current
        let day = cal.component(.day, from: date)
        let locale = Locale(identifier: model.language)
        let month = date.formatted(.dateTime.month(.abbreviated).locale(locale))
        switch model.range {
        case _ where item.unit == .hour:
            return index % max(1, (count+5)/6) == 0 ? String(format: "%02d:%02d", cal.component(.hour, from: date), cal.component(.minute, from: date)) : nil
        case .preset(.week): return date.formatted(.dateTime.weekday(.abbreviated).locale(locale))
        case .preset(.month):
            guard index % 6 == 0 || index == count - 1 else { return nil }
            return index == 0 || index == count - 1 || day == 1 ? "\(month)\n\(day)" : "\(day)"
        default:
            let gap = max(1, Int(ceil(Double(count) / 6)))
            guard index == count - 1 || (index % gap == 0 && count - 1 - index >= gap) else { return nil }
            if item.unit == .year { return stamp(item) }
            if item.unit == .month { return count > 12 ? "\(month)\n\(cal.component(.year, from: date))" : month }
            return "\(month)\n\(day)"
        }
    }
}

