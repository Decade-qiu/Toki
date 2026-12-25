import SwiftUI
import TokiCore

struct RhythmSection: View {
    @ObservedObject var model: AppModel
    @ObservedObject private var interaction: ViewInteractionState
    @ObservedObject private var reports: ReportState
    let report: Report
    @Environment(\.exportingPage) private var exporting

    init(model: AppModel, report: Report) {
        self.model = model
        self.report = report
        _interaction = ObservedObject(wrappedValue: model.interaction)
        _reports = ObservedObject(wrappedValue: model.reports)
    }

    private func weekdays(first: Int) -> [String] {
        var calendar = model.calendar
        calendar.locale = Locale(identifier: model.language)
        let labels = calendar.shortStandaloneWeekdaySymbols
        return (0..<7).map { labels[($0 + first - 1) % 7] }
    }

    private var options: [(RhythmMetric, String)] {
        [(.tokens, "Tokens"), (.cost, model.t("Cost", "费用"))]
    }

    private func filterMenu(_ title: String, rows: [Breakdown]?, selection: Binding<String>) -> some View {
        Menu(title) {
            Picker(title, selection: selection) {
                Text(model.t("All", "全部")).tag("")
                if !selection.wrappedValue.isEmpty && rows?.contains(where: { $0.name == selection.wrappedValue }) != true {
                    Text(verbatim: selection.wrappedValue).tag(selection.wrappedValue)
                }
                ForEach(rows ?? [], id: \.name) { row in
                    Text(verbatim: row.name).tag(row.name)
                }
            }.labelsHidden().pickerStyle(.inline)
        }
    }

    private var controls: some View {
        Menu {
            Picker(model.t("Aggregation", "统计方式"), selection: $interaction.rhythmAverage) {
                Text(model.t("Totals", "累计")).tag(false)
                Text(model.t("Average", "平均")).tag(true)
            }.pickerStyle(.inline)
            Divider()
            filterMenu(model.insightTitle(.agents), rows: report.bySource, selection: $reports.rhythmFilter.source)
            filterMenu(model.insightTitle(.models), rows: report.byModel, selection: $reports.rhythmFilter.model)
            if !reports.rhythmFilter.isEmpty {
                Divider()
                Button(model.t("Clear filters", "清除筛选")) { reports.rhythmFilter = RhythmFilter() }
            }
        } label: {
            Image(systemName: reports.rhythmFilter.isEmpty ? "line.3.horizontal.decrease.circle" : "line.3.horizontal.decrease.circle.fill")
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(reports.rhythmFilter.isEmpty ? Color.muted : accent)
                .frame(width: 18, height: 20).contentShape(Rectangle())
        }
        .menuStyle(.button).buttonStyle(.plain).menuIndicator(.hidden)
        .accessibilityLabel(model.t("Aggregation and filters", "统计方式与筛选"))
        .help(model.t("Aggregation and filters", "统计方式与筛选"))
    }

    @Environment(\.tokiAccent) private var accent

    var body: some View {
        let hours = reports.rhythmFilter.isEmpty ? report.activityHours : reports.filteredHours
        let first = model.calendar.firstWeekday
        let partial = model.collection == .partial || model.dashboard?.snapshot.historyFrom == nil
        let title = model.t("CODING RHYTHM", "AI 编程生物钟")
        VStack(alignment: .leading, spacing: 9) {
            HStack(spacing: 4) {
                Text(title).captionStyle().lineLimit(1).minimumScaleFactor(0.75)
                    .help(interaction.rhythmMetric == .cost ? model.t("Estimated API cost", "预估 API 费用") : title)
                if !exporting { controls }
                Spacer(minLength: 4)
                if exporting {
                    Text(options.first { $0.0 == interaction.rhythmMetric }?.1 ?? "Tokens")
                        .font(.system(size: 10, weight: .bold)).foregroundStyle(Color.muted)
                } else {
                    MetricSwitch(options: options, selection: interaction.rhythmMetric) { interaction.rhythmMetric = $0 }
                }
            }
            if !reports.rhythmFilter.isEmpty {
                let names = reports.rhythmFilter.names.joined(separator: " · ")
                HStack(spacing: 6) {
                    Text(verbatim: names).lineLimit(exporting ? nil : 1).truncationMode(.middle).help(names)
                    if !exporting {
                        Button {
                            reports.rhythmFilter = RhythmFilter()
                        } label: {
                            Image(systemName: "xmark.circle.fill")
                        }.buttonStyle(.plain).accessibilityLabel(model.t("Clear filters", "清除筛选"))
                    }
                }.foregroundStyle(accent).font(.system(size: 10.5, weight: .semibold))
            }
            if let cached = model.charts.rhythm(
                hours: hours, firstWeekday: first, metric: interaction.rhythmMetric,
                average: interaction.rhythmAverage, partial: partial)
            {
                RhythmGrid(model: model, cacheID: cached.id, data: cached.data, days: weekdays(first: first), title: title)
            } else if reports.rhythmFailed {
                HStack {
                    Text(model.t("History unavailable", "历史数据不可用"))
                    if !exporting { Button(model.t("Retry", "重试")) { model.loadRhythm() } }
                }.frame(height: 160)
            } else if !reports.rhythmFilter.isEmpty && hours == nil {
                ProgressView().controlSize(.small).frame(maxWidth: .infinity).frame(height: 160)
            } else {
                Text(model.t("Refresh for hourly usage", "刷新后可查看分时用量"))
                    .foregroundStyle(Color.muted)
            }
        }
    }
}

private struct RhythmGrid: View {
    let model: AppModel
    @ObservedObject private var interaction: ViewInteractionState
    @ObservedObject private var reports: ReportState
    let cacheID: UUID
    let data: CodingRhythm
    let days: [String]
    let title: String
    @Environment(\.tokiAccent) private var accent
    @Environment(\.exportingPage) private var exporting
    @Environment(\.colorSchemeContrast) private var contrast
    @Environment(\.colorScheme) private var scheme
    @State private var hover: Int?
    @State private var focused: Int?
    @State private var selected: Int?

    init(model: AppModel, cacheID: UUID, data: CodingRhythm, days: [String], title: String) {
        self.model = model
        self.cacheID = cacheID
        self.data = data
        self.days = days
        self.title = title
        _interaction = ObservedObject(wrappedValue: model.interaction)
        _reports = ObservedObject(wrappedValue: model.reports)
    }

    private func time(_ h: Int) -> String {
        String(format: "%02d:00–%02d:00", h, h + 1)
    }

    private func interval(_ i: Int) -> String { days[i / 24] + " " + time(i % 24) }

    private func value(_ hour: ActivityHour) -> String {
        switch hour.coverage {
        case .outside: return model.t("Outside range", "不在统计范围内")
        case .unknown: return model.t("History unavailable", "历史数据不可用")
        default:
            let total = hour.total(interaction.rhythmMetric)
            let amount = Double(total) / Double(interaction.rhythmAverage ? max(1, hour.coveredDays) : 1)
            if interaction.rhythmMetric == .cost {
                return amount > 0 && amount < 1 ? "<$0.01" : String(format: "$%.2f", amount / 100)
            }
            let number =
                interaction.rhythmAverage
                ? (amount > 0 && amount < 0.01 ? "<0.01" : amount.formatted(.number.precision(.fractionLength(0...2)))) : total.formatted()
            return number + " Tokens"
        }
    }

    private func missing(_ hour: ActivityHour) -> String {
        guard hour.coverage == .partial else { return "" }
        return model.counted("Missing days", hour.days - hour.coveredDays, "Missing: {count}d", "缺 {count} 天")
    }

    var body: some View {
        let cursor = exporting ? nil : hover ?? focused ?? selected
        let colors = activityColors(accent: accent, green: model.theme == .default)
        let start = data.peakIndex ?? data.hours.firstIndex { $0.days > 0 } ?? 0
        VStack(spacing: 8) {
            HStack(alignment: .bottom, spacing: 5) {
                VStack(spacing: 0) {
                    ForEach(days.indices, id: \.self) { i in
                        Text(days[i]).frame(width: 24, height: 13, alignment: .leading)
                            .lineLimit(1).minimumScaleFactor(0.72)
                    }
                }
                VStack(spacing: 2) {
                    HStack(spacing: 0) {
                        ForEach(0..<8, id: \.self) { i in
                            Text(String(format: "%02d", i * 3)).frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                    RhythmMatrixCanvas(cacheID: cacheID, data: data, colors: colors, contrast: contrast, scheme: scheme)
                        .equatable()
                        .frame(height: 91)
                        .overlay {
                            if !exporting, let hover {
                                Canvas { context, size in
                                    let step = size.width / 24
                                    let rect = CGRect(x: CGFloat(hover % 24) * step, y: CGFloat(hover / 24) * 13, width: step, height: 13)
                                        .insetBy(dx: 1.2, dy: 1.2)
                                    context.stroke(
                                        Path(roundedRect: rect.insetBy(dx: -0.8, dy: -0.8), cornerRadius: 3),
                                        with: .color(.ink), lineWidth: 1.5)
                                }
                                .allowsHitTesting(false)
                            }
                        }
                        .overlay {
                            if !exporting {
                                let i = focused ?? start
                                let hour = data.hours[i]
                                GridInput(
                                    layout: .rhythm(start: start), count: 168, current: focused, hovered: hover,
                                    label: [title, interval(i), value(hour), missing(hour)].joined(separator: " "),
                                    hover: { next in
                                        if focused != nil { focused = nil }
                                        if hover != next { hover = next }
                                    },
                                    focus: { next in
                                        if next != nil && hover != nil { hover = nil }
                                        if focused != next { focused = next }
                                    },
                                    choose: { index in
                                        selected = selected == index ? nil : index
                                    })
                            }
                        }
                }
            }
            .font(.system(size: 9.5, weight: .semibold)).foregroundStyle(Color.muted)
            HStack(spacing: 4) {
                Text(interaction.rhythmAverage ? model.t("Average", "平均") : model.t("Totals", "累计"))
                    .help(
                        interaction.rhythmAverage
                            ? model.t("Average per covered date, including zeroes.", "按有记录的日期平均，包含零用量时段。")
                            : model.t("Only dates in range count, including partial weeks.", "仅累计所选范围内的日期，不足一周按实际天数统计。"))
                Spacer(minLength: 2)
                if let i = cursor ?? data.peakIndex, data.hours[i].coverage == .partial {
                    Text(missing(data.hours[i])).padding(.trailing, 4)
                } else if data.hours.contains(where: { $0.coverage == .unknown }) {
                    RoundedRectangle(cornerRadius: 2).stroke(Color.muted, lineWidth: 1).frame(width: 8, height: 8)
                    Text(model.t("Unknown", "未知")).padding(.trailing, 4)
                }
                Text(model.language == "en" ? "Less" : model.t("Activity less", "少"))
                ForEach(colors.indices, id: \.self) { i in
                    RoundedRectangle(cornerRadius: 2).fill(colors[i]).frame(width: 9, height: 9)
                }
                Text(model.language == "en" ? "More" : model.t("Activity more", "多"))
            }
            .foregroundStyle(Color.muted).font(.system(size: 10, weight: .medium))
            if let peak = data.peakIndex {
                patterns(cursor: cursor, peak: peak)
            } else {
                HStack {
                    Text(
                        data.hours.contains { $0.coveredDays > 0 }
                            ? model.t("No data for this period", "当前周期暂无数据")
                            : model.t("History unavailable", "历史数据不可用")
                    ).foregroundStyle(Color.muted)
                    Spacer()
                }
                .font(.system(size: 10.5, weight: .semibold)).frame(height: 15)
            }
        }
        .lineLimit(1).minimumScaleFactor(0.76)
        .onChange(of: reports.range) { _ in
            hover = nil
            focused = nil
            selected = nil
        }
    }

    private func patterns(cursor: Int?, peak: Int) -> some View {
        let index = cursor ?? peak
        let slot = data.hours[index]
        return VStack(spacing: 6) {
            HStack(spacing: 4) {
                if cursor == nil { Text(model.t("Peak · ", "峰值 · ")).foregroundStyle(Color.muted) }
                Text(interval(index)).foregroundStyle(Color.ink)
                Spacer(minLength: 4)
                Text(value(slot)).foregroundStyle(Color.ink).layoutPriority(1)
            }
            Color.line.frame(height: 1)
            HStack {
                Text(model.t("Days active", "活跃日")).foregroundStyle(Color.muted)
                Text(slot.coveredDays > 0 ? "\(slot.activeDays)/\(slot.coveredDays)" : "—")
                    .help(
                        model.t(
                            "Dates with tokens / recorded dates for the time shown above.",
                            "上方时段有 Token 用量的天数 / 该时段有记录的天数。"))
                Spacer()
                if let weekend = data.weekendShare {
                    Text(model.t("Weekdays / weekend", "工作日 / 周末")).foregroundStyle(Color.muted)
                    let format = FloatingPointFormatStyle<Double>.Percent().precision(.fractionLength(0...1))
                    Text((1 - weekend).formatted(format) + " / " + weekend.formatted(format))
                        .help(model.t("Share of the range total", "占周期总量的比例"))
                }
            }
            if let day = data.busiestDay, let hour = data.busiestHour {
                HStack {
                    Text(model.t("Top day", "高峰星期")).foregroundStyle(Color.muted)
                    Text(days[day])
                    Spacer()
                    Text(model.t("Top hour", "高峰时段")).foregroundStyle(Color.muted)
                    Text(time(hour))
                }
                .help(
                    interaction.rhythmAverage
                        ? model.t(
                            "Top day sums hourly averages. Top hour averages across recorded dates.",
                            "高峰星期按每天 24 个时段的平均值之和比较，高峰时段按各小时在有记录日期的平均值比较。")
                        : model.t(
                            "Compare totals by day of the week and by hour, including weekends.",
                            "按周一至周日分别累计，再按每天的小时分别累计，两项独立比较，均包含周末。"))
            }
            if let i = data.regularIndex {
                HStack {
                    Text(model.t("Most regular", "最规律时段")).foregroundStyle(Color.muted)
                    Spacer()
                    Text(interval(i))
                }
            }
        }
        .font(.system(size: 10.5, weight: .semibold)).monospacedDigit()
        .padding(9).background(Color.ink.opacity(0.045), in: RoundedRectangle(cornerRadius: 7))
    }
}

private struct RhythmMatrixCanvas: View, Equatable {
    let cacheID: UUID
    let data: CodingRhythm
    let colors: [Color]
    let contrast: ColorSchemeContrast
    let scheme: ColorScheme

    nonisolated static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.cacheID == rhs.cacheID && lhs.colors == rhs.colors && lhs.contrast == rhs.contrast && lhs.scheme == rhs.scheme
    }

    var body: some View {
        Canvas { context, size in
            let step = size.width / 24
            for (i, hour) in data.hours.enumerated() {
                let rect = CGRect(x: CGFloat(i % 24) * step, y: CGFloat(i / 24) * 13, width: step, height: 13)
                    .insetBy(dx: 1.2, dy: 1.2)
                let shape = Path(roundedRect: rect, cornerRadius: 2)
                let level = data.level(at: i)
                switch hour.coverage {
                case .outside:
                    context.fill(Path(ellipseIn: rect.insetBy(dx: rect.width * 0.38, dy: 4)), with: .color(.muted.opacity(0.45)))
                case .unknown:
                    context.stroke(shape, with: .color(.muted.opacity(0.65)), lineWidth: 0.8)
                case .partial, .recorded:
                    context.fill(shape, with: .color(colors[level]))
                    if contrast == .increased && level > 0 {
                        context.stroke(shape, with: .color(.ink), lineWidth: 0.8)
                    }
                }
            }
        }
    }
}
