import SwiftUI
import TokiCore

struct Activity: View {
    @ObservedObject var model: AppModel
    let snapshot: Snapshot
    @Environment(\.tokiAccent) private var accent
    @Environment(\.exportingPage) private var exporting
    private let ranges = [(30, "1M"), (90, "3M"), (180, "6M"), (365, "1Y")]

    var body: some View {
        let span = model.activityRange
        let series = model.charts.activity(for: snapshot, span: span)
        let title = ranges.first(where: { $0.0 == span })?.1 ?? String(span)
        let green = model.theme == .default
        let colors: [Color] = [.ink.opacity(0.085), green ? Color(red: 0.18, green: 0.54, blue: 0.33).opacity(0.38) : accent.opacity(0.23),
            green ? Color(red: 0.15, green: 0.59, blue: 0.32).opacity(0.7) : accent.opacity(0.46),
            green ? Color(red: 0.14, green: 0.63, blue: 0.37) : accent.opacity(0.72), accent]
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text(model.t("DAILY ACTIVITY", "每日活动")).captionStyle()
                Spacer()
                if exporting { Text(title) }
                else {
                    Picker("", selection: $model.activityRange) {
                        ForEach(ranges, id: \.0) { Text($0.1).tag($0.0) }
                        if !series.years.isEmpty {
                            Divider()
                            ForEach(series.years, id: \.self) { Text(String($0)).tag($0) }
                        }
                    }.labelsHidden().pickerStyle(.menu).controlSize(.small).frame(width: 65)
                        .accessibilityLabel(model.t("Activity period", "活动周期"))
                }
            }
            let summary = model.counted("Active days", series.active, "{count} active days", "{count} 个活跃日")
            ActivityWeeks(points: series.points, peak: series.peak, colors: colors, span: span,
                          label: summary + " · " + title, language: model.language, exporting: exporting)
            HStack(spacing: 4) {
                Spacer()
                Text(model.language == "en" ? "Less" : model.t("Activity less", "少"))
                ForEach(colors.indices, id: \.self) { i in
                    RoundedRectangle(cornerRadius: 2).fill(colors[i]).frame(width: 10, height: 10)
                }
                Text(model.language == "en" ? "More" : model.t("Activity more", "多"))
            }.font(.system(size: 10, weight: .medium)).padding(.top, 10)
        }.foregroundStyle(Color.muted)
    }
}

private struct ActivityWeeks: View {
    let points: [Bucket]
    let peak: Int64
    let colors: [Color]
    let span: Int
    let label: String
    let language: String
    let exporting: Bool
    @State private var selected: Int?

    var body: some View {
        let offset = points.first.map { Calendar.current.component(.weekday, from: $0.date) - 1 } ?? 0
        let columns = (points.count + offset + 6) / 7
        let step: CGFloat = 13
        let width = max(step, CGFloat(columns) * step - 3)
        let grid = calendar(offset: offset, columns: columns, step: step)
            .frame(width: width, height: step * 7 + 14)
            .accessibilityLabel(label)
        Group {
            if let i = selected, points.indices.contains(i) {
                let day = points[i]
                Text(day.date.formatted(.dateTime.year().month().day().locale(Locale(identifier: language))) +
                     " · " + day.tokens.formatted() + " tokens").foregroundStyle(Color.ink)
            } else { Text(label) }
        }.font(.system(size: 10.5, weight: .medium)).padding(.bottom, 8)
        if exporting && columns > 26 {
            // A static image cannot scroll. Keep all cells legible across two rows.
            let split = (columns + 1) / 2
            let exportStep = min(step, 343 / CGFloat(split))
            ForEach([0, split], id: \.self) { start in
                calendar(offset: offset, columns: min(split, columns - start), step: exportStep, start: start)
                    .frame(width: CGFloat(split) * exportStep - 3, height: exportStep * 7 + 14)
                    .padding(.bottom, 5)
            }
        } else if width <= 340 {
            grid
        } else {
            ScrollViewReader { reader in
                ScrollView(.horizontal, showsIndicators: false) {
                    grid.id("weeks")
                }
                .frame(height: step * 7 + 14)
                .task(id: span) {
                    await Task.yield()
                    guard !Task.isCancelled else { return }
                    reader.scrollTo("weeks", anchor: span == 365 ? .trailing : .leading)
                }
            }
        }
    }

    private func calendar(offset: Int, columns: Int, step: CGFloat, start: Int = 0) -> some View {
        let side = step - 3
        let months = Calendar.current
        let locale = Locale(identifier: language)
        return Canvas { context, size in
            var lastMonth = -1
            var right: CGFloat = -1
            for col in 0..<columns {
                let first = max(0, (start + col) * 7 - offset)
                let date = points[first].date
                let number = months.component(.month, from: date)
                defer { lastMonth = number }
                guard number != lastMonth else { continue }
                let month = date.formatted(.dateTime.month(.abbreviated).locale(locale))
                let text = context.resolve(Text(month).font(.system(size: 9, weight: .bold)).foregroundColor(Color.muted))
                let width = text.measure(in: size).width
                let x = max(0, min(size.width - width, CGFloat(col) * step))
                guard x > right else { continue }
                context.draw(text, at: CGPoint(x: x, y: 1), anchor: .topLeading)
                right = x + width + 4
            }
            for (i, day) in points.enumerated() {
                let slot = i + offset - start * 7
                guard slot >= 0, slot < columns * 7 else { continue }
                let rect = CGRect(x: CGFloat(slot / 7) * step, y: 16 + CGFloat(slot % 7) * step, width: side, height: side)
                let level = min(4, Int(ceil(Double(day.tokens) / Double(peak) * 4)))
                context.fill(Path(roundedRect: rect, cornerRadius: min(2, side / 4)), with: .color(colors[level]))
                if selected == i {
                    context.stroke(Path(roundedRect: rect.insetBy(dx: -1, dy: -1), cornerRadius: 3),
                                   with: .color(.ink.opacity(0.65)), lineWidth: 1)
                }
            }
        }.contentShape(Rectangle())
        .onContinuousHover { phase in
            guard case let .active(p) = phase, p.x >= 0, p.y >= 16, p.y < 16 + 7 * step,
                  p.x.truncatingRemainder(dividingBy: step) < side,
                  (p.y - 16).truncatingRemainder(dividingBy: step) < side else { selected = nil; return }
            let index = Int(p.x / step) * 7 + Int((p.y - 16) / step) - offset
            if selected != index { selected = points.indices.contains(index) ? index : nil }
        }
        .onChange(of: span) { _ in selected = nil }
    }
}
