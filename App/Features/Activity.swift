import SwiftUI
import TokiCore

func activityColors(accent: Color, green: Bool) -> [Color] {
    [
        .ink.opacity(0.085), green ? Color(red: 0.18, green: 0.54, blue: 0.33).opacity(0.38) : accent.opacity(0.23),
        green ? Color(red: 0.15, green: 0.59, blue: 0.32).opacity(0.7) : accent.opacity(0.46),
        green ? Color(red: 0.14, green: 0.63, blue: 0.37) : accent.opacity(0.72), accent,
    ]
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
                if exporting {
                    Text(title).foregroundStyle(Color.muted)
                } else {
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
            ActivityWeeks(
                model: model, series: series, points: series.points, peak: series.peak, colors: colors, span: span,
                label: summary + " · " + title, language: model.language, exporting: exporting)
        }
    }
}

private struct ActivityWeeks: View {
    let model: AppModel
    @ObservedObject private var interaction: ViewInteractionState
    let series: ChartCache.ActivityData
    let points: [Bucket]
    let peak: Int64
    let colors: [Color]
    let span: Int
    let label: String
    let language: String
    let exporting: Bool
    @Environment(\.tokiAccent) private var accent
    @Environment(\.colorScheme) private var scheme
    @State private var hover: Int?
    @State private var focused: Int?

    init(
        model: AppModel, series: ChartCache.ActivityData, points: [Bucket], peak: Int64, colors: [Color], span: Int,
        label: String, language: String, exporting: Bool
    ) {
        self.model = model
        self.series = series
        self.points = points
        self.peak = peak
        self.colors = colors
        self.span = span
        self.label = label
        self.language = language
        self.exporting = exporting
        _interaction = ObservedObject(wrappedValue: model.interaction)
    }

    private func detail(_ index: Int) -> ActivityDetail {
        let day = points[index]
        let point = series.details[day.date]
        let known = point != nil || day.date >= (series.coverage ?? .distantFuture)
        let active = day.tokens > 0 || (point?.sessions ?? 0) > 0
        return ActivityDetail(
            date: day.date.formatted(.dateTime.year().month().day().locale(Locale(identifier: language))),
            tokens: day.tokens.formatted(), point: point, known: known,
            empty: active
                ? nil
                : known
                    ? model.t("No activity", "当日暂无活动")
                    : model.t("History unavailable", "历史数据不可用"))
    }

    private func summaryValue(_ info: ActivityDetail) -> String {
        info.known ? info.tokens + " Tokens" : model.t("History unavailable", "历史数据不可用")
    }

    var body: some View {
        let offset = points.first.map { (model.calendar.component(.weekday, from: $0.date) - model.calendar.firstWeekday + 7) % 7 } ?? 0
        let columns = (points.count + offset + 6) / 7
        let selected =
            exporting
            ? nil
            : interaction.selectedDay?.date(in: model.calendar).flatMap { date in
                points.firstIndex { $0.date == date }
            }
        let peakDay = series.peakIndex
        let activeHover = hover.flatMap { points.indices.contains($0) ? $0 : nil }
        let activeFocused = focused.flatMap { points.indices.contains($0) ? $0 : nil }
        let cursor = exporting ? nil : activeHover ?? activeFocused ?? selected
        let displayed = cursor ?? peakDay
        let expanded = !exporting && selected != nil
        let step = ActivityGrid.step
        let width = max(step, CGFloat(columns) * step - 3)
        let grid = ActivityHeatmapCanvas(
            seriesID: series.id,
            series: series,
            offset: offset,
            columns: columns,
            step: step,
            start: 0,
            colors: colors,
            calendar: model.calendar,
            language: language,
            scheme: scheme
        )
        .equatable()
        .frame(width: width, height: step * 7 + 14)
        .overlay(alignment: .topLeading) {
            if !exporting, let activeHover {
                let rect = ActivityGrid.cell(slot: activeHover + offset, step: step)
                RoundedRectangle(cornerRadius: 3)
                    .stroke(Color.ink.opacity(0.85), lineWidth: 1.5)
                    .frame(width: rect.width + 2, height: rect.height + 2)
                    .offset(x: rect.minX - 1, y: rect.minY - 1)
                    .allowsHitTesting(false)
            }
        }
        .overlay {
            if !exporting {
                GridInput(
                    layout: .calendar(model.activityNavigation, span: span, offset: offset), count: points.count,
                    current: activeFocused, hovered: activeHover,
                    label: activeFocused.map { detail($0).summary } ?? label,
                    hover: { next in
                        if focused != nil { focused = nil }
                        if hover != next { hover = next }
                    },
                    focus: { next in
                        if next != nil && hover != nil { hover = nil }
                        if focused != next { focused = next }
                    }
                ) { index in
                    guard points.indices.contains(index) else { return }
                    let day = LocalDay(points[index].date, calendar: model.calendar)
                    interaction.selectedDay = interaction.selectedDay == day ? nil : day
                }
            }
        }
        Text(label)
            .foregroundStyle(Color.muted).lineLimit(1).minimumScaleFactor(0.78)
            .font(.system(size: 10.5, weight: .medium)).padding(.bottom, 8)
        Group {
            if exporting && columns > ActivityNavigation.visibleWeeks {
                // A static image cannot scroll. Keep all cells legible across two rows.
                let split = (columns + 1) / 2
                let exportStep = min(step, 343 / CGFloat(split))
                ForEach([0, split], id: \.self) { start in
                    ActivityHeatmapCanvas(
                        seriesID: series.id,
                        series: series,
                        offset: offset,
                        columns: min(split, columns - start),
                        step: exportStep,
                        start: start,
                        colors: colors,
                        calendar: model.calendar,
                        language: language,
                        scheme: scheme
                    )
                    .equatable()
                    .frame(width: CGFloat(split) * exportStep - 3, height: exportStep * 7 + 14)
                    .padding(.bottom, 5)
                }
            } else if columns <= ActivityNavigation.visibleWeeks {
                grid
            } else {
                ScrollView(.horizontal, showsIndicators: false) { grid }
                    .frame(height: step * 7 + 14)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .onChange(of: span) { _ in
            hover = nil
            focused = nil
        }
        HStack(spacing: 4) {
            Spacer()
            Text(model.language == "en" ? "Less" : model.t("Activity less", "少"))
            ForEach(colors.indices, id: \.self) { i in
                RoundedRectangle(cornerRadius: 2).fill(colors[i]).frame(width: 9, height: 9)
            }
            Text(model.language == "en" ? "More" : model.t("Activity more", "多"))
        }
        .foregroundStyle(Color.muted).font(.system(size: 10, weight: .medium))
        .padding(.top, 8)
        Button {
            if expanded {
                interaction.selectedDay = nil
            } else if let target = displayed {
                interaction.selectedDay = LocalDay(points[target].date, calendar: model.calendar)
            }
        } label: {
            HStack(spacing: 4) {
                if !exporting && displayed != nil {
                    Image(systemName: expanded ? "chevron.down" : "chevron.right")
                        .font(.system(size: 9, weight: .bold)).foregroundStyle(Color.muted)
                }
                if let index = displayed {
                    let info = detail(index)
                    if cursor == nil {
                        Text(model.t("Peak · ", "峰值 · ")).foregroundStyle(Color.muted)
                    }
                    Text(info.date).foregroundStyle(Color.ink)
                    Spacer(minLength: 4)
                    Text(summaryValue(info)).foregroundStyle(Color.ink).layoutPriority(1)
                } else {
                    Text(model.t("No data for this period", "当前周期暂无数据")).foregroundStyle(Color.muted)
                    Spacer()
                }
            }
            .font(.system(size: 10.5, weight: .semibold)).monospacedDigit()
            .lineLimit(1).minimumScaleFactor(0.76)
            .frame(height: 15).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(displayed == nil)
        .padding(.top, 8)
        if let selected, let day = interaction.selectedDay {
            let activeIndex = activeHover ?? activeFocused ?? selected
            ActivityDetailPanel(
                model: model, detail: detail(activeIndex),
                inspect: { model.inspect(day) }
            )
            .padding(.top, 8)
        }
    }
}

private struct ActivityHeatmapCanvas: View, Equatable {
    let seriesID: UUID
    let series: ChartCache.ActivityData
    let offset: Int
    let columns: Int
    let step: CGFloat
    let start: Int
    let colors: [Color]
    let calendar: Calendar
    let language: String
    let scheme: ColorScheme

    nonisolated static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.seriesID == rhs.seriesID && lhs.offset == rhs.offset && lhs.columns == rhs.columns && lhs.step == rhs.step && lhs.start == rhs.start
            && lhs.colors == rhs.colors && lhs.calendar == rhs.calendar && lhs.language == rhs.language && lhs.scheme == rhs.scheme
    }

    var body: some View {
        let side = step - 3
        let points = series.points
        let peak = series.peak
        let locale = Locale(identifier: language)
        Canvas { context, size in
            var lastMonth = -1
            var right: CGFloat = -1
            for col in 0..<columns {
                let first = max(0, (start + col) * 7 - offset)
                let date = points[first].date
                let number = calendar.component(.month, from: date)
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
                        context.fill(Path(ellipseIn: rect.insetBy(dx: side / 3, dy: side / 3)), with: .color(colors[3]))
                    }
                }
            }
        }.contentShape(Rectangle())
    }
}

private struct ActivityDetail {
    let date: String
    let tokens: String
    let point: Point?
    let known: Bool
    let empty: String?

    var summary: String { date + " · " + (empty ?? tokens + " tokens") }
}

private struct ActivityDetailPanel: View {
    let model: AppModel
    let detail: ActivityDetail
    let inspect: () -> Void
    @Environment(\.tokiAccent) private var accent

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            if let empty = detail.empty {
                Text(empty).foregroundStyle(Color.muted)
            } else {
                let hasBreakdown = detail.point?.costCents != nil || detail.point?.messages != nil || detail.point?.sessions != nil
                if hasBreakdown {
                    HStack(spacing: 8) {
                        if let cents = detail.point?.costCents {
                            metric(model.t("Cost", "费用"), String(format: "$%.2f", Double(cents) / 100))
                        }
                        if let messages = detail.point?.messages {
                            if detail.point?.costCents != nil { Spacer(minLength: 0) }
                            metric(model.t("Messages", "消息"), messages.formatted())
                        }
                        if let sessions = detail.point?.sessions {
                            if detail.point?.costCents != nil || detail.point?.messages != nil { Spacer(minLength: 0) }
                            metric(model.t("Sessions", "会话"), sessions.formatted())
                        }
                    }
                } else {
                    HStack {
                        Text(model.t("Tokens", "Tokens")).foregroundStyle(Color.muted)
                        Spacer(minLength: 4)
                        Text(detail.tokens).foregroundStyle(Color.ink)
                    }
                }
                if let top = detail.point?.topModel {
                    HStack {
                        Text(model.t("Top model", "最常用模型")).foregroundStyle(Color.muted)
                        Spacer(minLength: 4)
                        Text(top).foregroundStyle(Color.ink).truncationMode(.middle)
                    }
                }
            }
            Color.line.frame(height: 1)
            HStack {
                Spacer()
                Button(action: inspect) {
                    HStack(spacing: 4) {
                        Text(model.t("Daily insights", "查看当日分析"))
                        Image(systemName: "arrow.right")
                    }.foregroundStyle(accent)
                }
            }.buttonStyle(.plain)
        }
        .font(.system(size: 10.5, weight: .semibold)).monospacedDigit()
        .lineLimit(1).minimumScaleFactor(0.8)
        .padding(9)
        .background(Color.ink.opacity(0.045), in: RoundedRectangle(cornerRadius: 7))
    }

    private func metric(_ title: String, _ value: String) -> some View {
        HStack(spacing: 4) {
            Text(title).foregroundStyle(Color.muted)
            Text(value).foregroundStyle(Color.ink)
        }
    }
}
