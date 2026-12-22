import SwiftUI
import TokiCore

struct Trend: View {
    @ObservedObject var model: AppModel
    @Environment(\.tokiAccent) private var accent
    let snapshot: Snapshot
    @State private var hover: Int?

    var body: some View {
        let bars = model.bars
        let peak = bars.max { $0.tokens < $1.tokens }
        let focused = hover.flatMap { bars.indices.contains($0) ? bars[$0] : nil }
        VStack(spacing: 9) {
            HStack {
                Text(model.t("TOKEN TREND", "TOKEN 趋势")).captionStyle()
                Spacer(minLength: 2)
                if let point = focused ?? peak {
                    Text((focused == nil ? model.t("Peak · ", "峰值 · ") : "") +
                         stamp(point) + " · " + compact(point.tokens))
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(focused == nil ? Color.muted : accent)
                        .lineLimit(1).minimumScaleFactor(0.8)
                }
            }.frame(height: 14)
            GeometryReader { proxy in
                let stride = proxy.size.width / CGFloat(max(1, bars.count))
                let top = CGFloat(max(1, peak?.tokens ?? 0))
                ZStack(alignment: .topLeading) {
                    ForEach(1..<5, id: \.self) { row in
                        Color.line.frame(height: 1).offset(y: 13.6 * CGFloat(row))
                    }
                    ForEach(bars.indices, id: \.self) { index in
                        let item = bars[index]
                        let height = item.tokens > 0 ? max(1, 68 * CGFloat(item.tokens) / top) : 0
                        let x = (CGFloat(index) + 0.5) * stride
                        RoundedRectangle(cornerRadius: 3, style: .continuous)
                            .fill(accent.opacity(focused == nil || index == hover ? 1 : 0.5))
                            .frame(width: min(24, stride * 0.71), height: height + 4)
                            .frame(height: height, alignment: .top).clipped()
                            .position(x: x, y: 68 - height / 2)
                            .accessibilityLabel(stamp(item) + " · " + compact(item.tokens))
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
        .onChange(of: model.range) { _ in hover = nil }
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

