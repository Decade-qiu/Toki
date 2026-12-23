import SwiftUI
import TokiCore

func activityColors(accent: Color, green: Bool) -> [Color] {
    [.ink.opacity(0.085), green ? Color(red: 0.18, green: 0.54, blue: 0.33).opacity(0.38) : accent.opacity(0.23),
     green ? Color(red: 0.15, green: 0.59, blue: 0.32).opacity(0.7) : accent.opacity(0.46),
     green ? Color(red: 0.14, green: 0.63, blue: 0.37) : accent.opacity(0.72), accent]
}

struct Activity: View {
    @ObservedObject var model: AppModel
    let snapshot: Snapshot
    @Environment(\.tokiAccent) private var accent
    @Environment(\.exportingPage) private var exporting
    private let ranges = [(30, "1M"), (90, "3M"), (180, "6M"), (365, "1Y")]

    var body: some View {
        let span = model.activityRange
        let series = model.charts.activity(for: snapshot, span: span, calendar: model.calendar)
        let title = ranges.first(where: { $0.0 == span })?.1 ?? String(span)
        let colors = activityColors(accent: accent, green: model.theme == .default)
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
            ActivityWeeks(model: model, series: series, points: series.points, peak: series.peak, colors: colors, span: span,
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
    @ObservedObject var model: AppModel
    let series: ChartCache.ActivityData
    let points: [Bucket]
    let peak: Int64
    let colors: [Color]
    let span: Int
    let label: String
    let language: String
    let exporting: Bool
    @State private var hover: Int?
    @State private var focused: Int?
    private func detail(_ index: Int) -> ActivityDetail {
        let day = points[index]
        let point = series.details[day.date]
        let known = point != nil || day.date >= (series.coverage ?? .distantFuture)
        let active = day.tokens > 0 || (point?.sessions ?? 0) > 0
        return ActivityDetail(
            date: day.date.formatted(.dateTime.year().month().day().locale(Locale(identifier: language))),
            tokens: day.tokens.formatted(), point: point,
            empty: active ? nil : known ? model.t("No activity", "当日暂无活动")
                                       : model.t("History unavailable", "历史数据不可用"))
    }

    var body: some View {
        let offset = points.first.map { (model.calendar.component(.weekday, from: $0.date) - model.calendar.firstWeekday + 7) % 7 } ?? 0
        let columns = (points.count + offset + 6) / 7
        let step = ActivityGrid.step
        let width = max(step, CGFloat(columns) * step - 3)
        let grid = calendar(offset: offset, columns: columns, step: step)
            .frame(width: width, height: step * 7 + 14)
            .overlay {
                if !exporting {
                    GridInput(layout: .calendar(model.activityNavigation, span: span, offset: offset), count: points.count,
                              current: focused, label: focused.flatMap {
                                  points.indices.contains($0) ? detail($0).summary : nil
                              } ?? label,
                              hover: { hover = $0 }, focus: { focused = $0 }) { index in
                        guard points.indices.contains(index) else { return }
                        model.inspect(LocalDay(points[index].date, calendar: model.calendar))
                    }
                }
            }
            .anchorPreference(key: ActivityAnchor.self, value: .bounds) { bounds in
                guard !exporting, let index = hover ?? focused, points.indices.contains(index) else { return nil }
                return ActivityAnchor(grid: bounds, cell: ActivityGrid.cell(slot: index + offset), detail: detail(index))
            }
        Text(label)
            .foregroundStyle(Color.muted).lineLimit(1).minimumScaleFactor(0.78)
            .font(.system(size: 10.5, weight: .medium)).padding(.bottom, 8)
        Group {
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
                ScrollView(.horizontal, showsIndicators: false) { grid }
                    .frame(height: step * 7 + 14)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .onChange(of: span) { _ in hover = nil; focused = nil }
    }

    private func calendar(offset: Int, columns: Int, step: CGFloat, start: Int = 0) -> some View {
        let side = step - 3
        let months = model.calendar
        let cursor = exporting ? nil : hover ?? focused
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
                let rect = ActivityGrid.cell(slot: slot, step: step)
                let level = min(4, Int(ceil(Double(day.tokens) / Double(peak) * 4)))
                let shape = Path(roundedRect: rect, cornerRadius: min(2, side / 4))
                if series.details[day.date] == nil && day.date < (series.coverage ?? .distantFuture) {
                    context.stroke(shape, with: .color(colors[0]), lineWidth: 1)
                } else {
                    context.fill(shape, with: .color(colors[level]))
                    if level == 0 && (series.details[day.date]?.sessions ?? 0) > 0 {
                        context.fill(Path(ellipseIn: rect.insetBy(dx: side/3, dy: side/3)), with: .color(colors[3]))
                    }
                }
                if cursor == i {
                    context.stroke(Path(roundedRect: rect.insetBy(dx: -1, dy: -1), cornerRadius: 3),
                                   with: .color(.ink.opacity(0.85)), lineWidth: 1.5)
                }
            }
        }.contentShape(Rectangle())
    }
}

private struct ActivityDetail {
    let date: String
    let tokens: String
    let point: Point?
    let empty: String?

    var summary: String { date + " · " + (empty ?? tokens + " tokens") }
}

private struct ActivityAnchor: PreferenceKey {
    let grid: Anchor<CGRect>
    let cell: CGRect
    let detail: ActivityDetail

    static var defaultValue: ActivityAnchor? { nil }
    static func reduce(value: inout ActivityAnchor?, nextValue: () -> ActivityAnchor?) {
        value = nextValue() ?? value
    }
}

extension View {
    // Resolve the cell in the dashboard viewport, outside both scrolling containers.
    func activityPreview(model: AppModel) -> some View {
        overlayPreferenceValue(ActivityAnchor.self) { anchor in
            if let anchor {
                GeometryReader { proxy in
                    let grid = proxy[anchor.grid]
                    let cell = anchor.cell.offsetBy(dx: grid.minX, dy: grid.minY)
                    let width = min(232, proxy.size.width - 16)
                    let left = min(max(8, cell.midX - width / 2), proxy.size.width - width - 8)
                    let above = cell.minY >= 110
                    if CGRect(origin: .zero, size: proxy.size).insetBy(dx: 14, dy: 0).contains(
                        CGPoint(x: cell.midX, y: cell.midY)) {
                        ActivityPreview(model: model, detail: anchor.detail)
                            .frame(width: width)
                            .background {
                                let shape = ActivityBubble(tip: cell.midX - left, above: above)
                                shape.fill(Color.surface)
                                    .overlay(shape.stroke(Color.line, lineWidth: 1))
                                    .shadow(color: .black.opacity(0.22), radius: 5, y: 2)
                            }
                            .fixedSize(horizontal: false, vertical: true)
                            .frame(height: 0, alignment: above ? .bottom : .top)
                            .offset(x: left, y: above ? cell.minY - 10 : cell.maxY + 10)
                    }
                }
                .allowsHitTesting(false)
                .accessibilityHidden(true)
            }
        }
    }
}

private struct ActivityBubble: Shape {
    let tip: CGFloat
    let above: Bool

    func path(in rect: CGRect) -> Path {
        let x = min(max(tip, 15), rect.width - 15)
        var path = Path()
        path.move(to: CGPoint(x: 9, y: 0))
        path.addLine(to: CGPoint(x: x - 6, y: 0))
        path.addLine(to: CGPoint(x: tip, y: -6))
        path.addLine(to: CGPoint(x: x + 6, y: 0))
        let topRight = CGPoint(x: rect.width, y: 0)
        let bottomRight = CGPoint(x: rect.width, y: rect.height)
        let bottomLeft = CGPoint(x: 0, y: rect.height)
        path.addArc(tangent1End: topRight, tangent2End: bottomRight, radius: 9)
        path.addArc(tangent1End: bottomRight, tangent2End: bottomLeft, radius: 9)
        path.addArc(tangent1End: bottomLeft, tangent2End: .zero, radius: 9)
        path.addArc(tangent1End: .zero, tangent2End: topRight, radius: 9)
        path.closeSubpath()
        return above ? path.applying(CGAffineTransform(a: 1, b: 0, c: 0, d: -1, tx: 0, ty: rect.height)) : path
    }
}

private struct ActivityPreview: View {
    let model: AppModel
    let detail: ActivityDetail
    @Environment(\.tokiAccent) private var accent

    var body: some View {
        VStack(alignment: .leading, spacing: 7) {
            HStack {
                Text(detail.date).foregroundStyle(Color.ink)
                Spacer(minLength: 4)
                if detail.empty == nil, let cents = detail.point?.costCents {
                    Text(String(format: "$%.2f", Double(cents) / 100)).foregroundStyle(accent)
                }
            }.font(.system(size: 12, weight: .bold))
            if let empty = detail.empty {
                Text(empty)
            } else {
                HStack(spacing: 8) {
                    metric(model.t("Tokens", "Tokens"), detail.tokens)
                    Spacer(minLength: 0)
                    if let messages = detail.point?.messages {
                        metric(model.t("Messages", "消息"), messages.formatted())
                    }
                    if let sessions = detail.point?.sessions {
                        Spacer(minLength: 0)
                        metric(model.t("Sessions", "会话"), sessions.formatted())
                    }
                }
                if let top = detail.point?.topModel {
                    HStack {
                        Text(model.t("Top model", "最常用模型"))
                        Spacer(minLength: 4)
                        Text(top).foregroundStyle(Color.ink).truncationMode(.middle)
                    }
                }
            }
        }
        .font(.system(size: 10.5, weight: .medium)).monospacedDigit()
        .lineLimit(1).minimumScaleFactor(0.8).foregroundStyle(Color.muted)
        .padding(.horizontal, 12).padding(.vertical, 9)
    }

    private func metric(_ title: String, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title)
            Text(value).font(.system(size: 12, weight: .semibold)).foregroundStyle(Color.ink)
        }
    }
}
