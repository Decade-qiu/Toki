import SwiftUI
import TokiCore

struct DashboardView: View {
    @ObservedObject var model: AppModel
    @ObservedObject private var reports: ReportState
    var exporting = false

    init(model: AppModel, exporting: Bool = false) {
        self.model = model
        self.exporting = exporting
        _reports = ObservedObject(wrappedValue: model.reports)
    }

    var body: some View {
        let scheme = model.colorScheme ?? systemScheme
        let palette = model.theme.palette(dark: scheme == .dark, gray: model.isGray)
        Group {
            switch model.page {
            case .settings: SettingsPage(model: model)
            default: dashboard
            }
        }
        .id(model.language)
        .background {
            WindowCanvasBackground(
                canvas: palette.canvas,
                dark: scheme == .dark,
                glassEnabled: model.glassBackground,
                transparencyPercent: model.glassTransparencyPercent,
                cornerRadius: 17,
                active: model.isPanelVisible,
                exporting: exporting
            )
        }
        .modifier(ExportRoundedClip(exporting: exporting, cornerRadius: 17))
        .environment(\.exportingPage, exporting)
        .environment(\.tokiAccent, palette.accent)
        .tint(palette.accent)
        .environment(\.colorScheme, scheme)
    }

    private var dashboard: some View {
        VStack(spacing: 0) {
            Header(model: model)
            Color.line.frame(height: 1)
            if model.page == .proxy {
                model.proxy.view(sample: !model.live)
            } else if exporting {
                content
            } else {
                ScrollView(showsIndicators: false) {
                    content.background {
                        if reports.report != nil {
                            DashboardScrollAnchor(navigation: model.activityNavigation, page: model.page)
                        }
                    }
                }
                .id(model.page)
            }
        }
        .foregroundStyle(Color.ink)
        .font(.system(size: 11.5, weight: .semibold))
    }

    private var content: some View {
        VStack(spacing: 14) {
            if let data = model.dashboard {
                if !model.message.isEmpty {
                    Text(model.message + (model.collection == .partial ? "" : model.t(" · Last known values", " · 上次读取的数值")))
                        .font(.caption).foregroundStyle(Color.fresh)
                }
                if reports.reportFailed {
                    Text(model.t("History unavailable", "历史数据不可用"))
                    Button(model.t("Retry", "重试")) { model.loadReport() }
                } else if reports.report == nil {
                    ProgressView().controlSize(.small).padding(.top, 48)
                }
                if model.page == .insights, let original = model.activityNavigation.previous, !exporting {
                    DailyInsightsReturn(model: model, previous: original)
                    Color.line.frame(height: 1)
                }
                if let report = reports.report {
                    switch model.page {
                    case .overview: Overview(model: model, data: data)
                    case .activity:
                        Activity(model: model, snapshot: data.snapshot)
                        Color.line.frame(height: 1)
                        RhythmSection(model: model, report: report)
                    case .insights: Insights(model: model)
                    default: EmptyView()
                    }
                }
            } else if model.loading {
                ProgressView().controlSize(.small).padding(.top, 110)
            } else {
                notice(
                    icon: "doc.badge.clock", title: model.message,
                    detail: model.t("Check the data folder and try again.", "请检查数据目录后重试。"))
                HStack {
                    Button(model.t("Retry", "重试")) { model.refresh() }
                    Button(model.t("View sample", "查看示例")) { model.reload(useSample: true) }
                        .buttonStyle(.borderedProminent).tint(.mintInk)
                }
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.horizontal, model.page == .activity ? 12 : 16)
        .padding(.top, 14).padding(.bottom, 18)
    }

    @Environment(\.colorScheme) private var systemScheme

    private func notice(icon: String, title: String, detail: String) -> some View {
        VStack(spacing: 10) {
            Image(systemName: icon).font(.system(size: 27)).foregroundStyle(Color.mintInk)
            Text(title).font(.headline)
            Text(detail).foregroundStyle(Color.muted).multilineTextAlignment(.center).lineSpacing(3)
        }.padding(.horizontal, 28).padding(.top, 120)
    }
}

private struct ExportRoundedClip: ViewModifier {
    let exporting: Bool
    let cornerRadius: CGFloat

    func body(content: Content) -> some View {
        if exporting {
            content.clipShape(RoundedRectangle(cornerRadius: cornerRadius, style: .continuous))
        } else {
            content
        }
    }
}

private struct DailyInsightsReturn: View {
    let model: AppModel
    @ObservedObject private var interaction: ViewInteractionState
    @ObservedObject private var reports: ReportState
    let previous: UsageRange

    init(model: AppModel, previous: UsageRange) {
        self.model = model
        self.previous = previous
        _interaction = ObservedObject(wrappedValue: model.interaction)
        _reports = ObservedObject(wrappedValue: model.reports)
    }

    var body: some View {
        HStack {
            Text(interaction.selectedDay?.key ?? model.periodName).monospacedDigit()
            Spacer()
            Button {
                model.navigate(.activity)
            } label: {
                Label(model.name(previous), systemImage: "arrow.uturn.backward")
            }.buttonStyle(.borderless)
        }
    }
}

private struct Header: View {
    @ObservedObject var model: AppModel
    @ObservedObject private var reports: ReportState

    init(model: AppModel) {
        self.model = model
        _reports = ObservedObject(wrappedValue: model.reports)
    }
    private static let logo: NSImage = {
        if let url = Bundle.main.url(forResource: "toki", withExtension: "png"),
            let image = NSImage(contentsOf: url)
        {
            return image
        }
        return NSApp.applicationIconImage
    }()
    @Environment(\.tokiAccent) private var accent
    @Environment(\.exportingPage) private var exporting
    @Environment(\.colorScheme) private var scheme
    @State private var copied: Bool?
    @State private var clearNotice: Task<Void, Never>?
    @State private var spinning = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        VStack(spacing: 0) {
            toolbar
            if !exporting {
                HStack(spacing: 4) {
                    NavigationBar(model: model)
                    Spacer(minLength: 4)
                    if model.page.showsUsage {
                        period.padding(.bottom, 6)
                    } else if model.live {
                        Label(model.proxyLabel, systemImage: model.proxyStatus == .warning ? "exclamationmark.triangle.fill" : "circle.fill")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(model.proxyStatus == .warning ? Color.fresh : model.proxyStatus == .off ? Color.muted : accent)
                            .fixedSize()
                            .padding(.bottom, 6)
                    }
                }
                .frame(height: 34)
            }
        }.padding(.horizontal, 14)
    }

    private var pinAction: String {
        model.pinned ? model.t("Unpin window", "取消窗口置顶") : model.t("Keep on top", "窗口置顶")
    }

    private var toolbar: some View {
        HStack(spacing: 5) {
            Image(nsImage: Self.logo).resizable().frame(width: 28, height: 28)
                .padding(.leading, -3).accessibilityHidden(true)
            Text(exporting && model.page != .overview ? model.pageTitle(model.page) : "Toki")
                .font(.system(size: 16, weight: .bold)).lineLimit(1).minimumScaleFactor(0.75)
                .foregroundStyle(Color.ink)
            if model.sample || (model.page == .proxy && !model.live) {
                Text(model.t("SAMPLE", "示例")).font(.system(size: 9, weight: .bold))
                    .padding(.horizontal, 6).padding(.vertical, 3)
                    .foregroundStyle(accent).background(accent.opacity(0.10), in: Capsule())
            }
            Spacer(minLength: 2)
            if exporting { period }
            if !exporting && model.dashboard != nil && model.page.showsUsage {
                Button {
                    copied = PageExport.copy(model: model, scheme: scheme)
                    clearNotice?.cancel()
                    clearNotice = Task {
                        try? await Task.sleep(for: .seconds(2))
                        if !Task.isCancelled { copied = nil }
                    }
                } label: {
                    Image(systemName: copied.map { $0 ? "checkmark" : "exclamationmark.triangle" } ?? "camera")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(copied == nil ? Color.muted : copied == true ? accent : Color.dangerInk)
                }
                .disabled(reports.report == nil || (model.page == .activity && !reports.rhythmFilter.isEmpty && reports.filteredHours == nil))
                .keyboardShortcut("c", modifiers: [.command, .shift])
                .help(model.t("Copy full page", "复制完整页面") + " (⇧⌘C)")
                .accessibilityLabel(model.t("Copy full page", "复制完整页面"))
            }
            if !exporting {
                if model.page.showsUsage {
                    Button {
                        if !reduceMotion { withAnimation(.easeInOut(duration: 0.4)) { spinning.toggle() } }
                        model.refresh()
                    } label: {
                        if model.loading {
                            ProgressView().controlSize(.mini).frame(width: 13, height: 13)
                        } else {
                            Image(systemName: "arrow.counterclockwise").font(.system(size: 12, weight: .semibold))
                                .rotationEffect(.degrees(spinning ? -360 : 0))
                        }
                    }
                    .disabled(model.loading).keyboardShortcut("r")
                    .help(model.refreshLabel + " (⌘R)")
                    .accessibilityLabel(model.refreshLabel)
                }
                Button {
                    model.setPinned(!model.pinned)
                } label: {
                    Image(systemName: model.pinned ? "pin.fill" : "pin")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(model.pinned ? accent : Color.muted)
                        .frame(width: 24, height: 25)
                        .background(model.pinned ? accent.opacity(0.14) : Color.clear, in: RoundedRectangle(cornerRadius: 6))
                }
                .help(pinAction)
                .accessibilityLabel(pinAction)
                .accessibilityIdentifier("pin-window")
                .accessibilityAddTraits(model.pinned ? .isSelected : [])
                Button {
                    model.navigate(.settings)
                } label: {
                    Image(systemName: "gearshape").font(.system(size: 14, weight: .medium))
                }
                .keyboardShortcut(",")
                .help(model.t("Settings", "设置"))
                .accessibilityLabel(model.t("Settings", "设置"))
            }
        }
        .buttonStyle(TinyButtonStyle())
        .foregroundStyle(Color.muted)
        .frame(height: 46)
    }

    private var period: some View {
        PeriodChrome(model: model, exporting: exporting)
    }
}

private struct PeriodChrome: View {
    let model: AppModel
    @ObservedObject private var reports: ReportState
    @ObservedObject private var interaction: ViewInteractionState
    let exporting: Bool
    @Environment(\.tokiAccent) private var accent

    init(model: AppModel, exporting: Bool) {
        self.model = model
        self.exporting = exporting
        _reports = ObservedObject(wrappedValue: model.reports)
        _interaction = ObservedObject(wrappedValue: model.interaction)
    }

    private var displayPeriod: String {
        if exporting, case .custom(let first, let last) = reports.range {
            return first == last ? first.key : first.key + " – " + last.key
        }
        return model.periodName
    }

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: "clock").foregroundStyle(accent).font(.system(size: 10))
            Text(displayPeriod).font(.system(size: 11.5, weight: .bold)).lineLimit(1).minimumScaleFactor(0.7)
            if !exporting { Image(systemName: "chevron.down").font(.system(size: 8, weight: .bold)).foregroundStyle(Color.muted) }
        }
        .padding(.horizontal, 7).frame(width: exporting ? nil : 94, height: 25)
        .background(Color.ink.opacity(0.055), in: Capsule())
        .overlay(Capsule().strokeBorder(Color.ink.opacity(0.1)))
        .overlay {
            if !exporting {
                PeriodPicker(model: model)
                    .popover(isPresented: $interaction.editingDates) { DateRangeEditor(model: model) }
            }
        }
        .help(model.t("Usage period", "用量周期"))
    }
}

extension AppModel {
    func pageTitle(_ value: Page) -> String {
        switch value {
        case .overview: t("Overview", "总览")
        case .activity: t("Activity", "活动")
        case .insights: t("Insights", "分析")
        case .proxy: t("Proxy", "代理")
        case .settings: t("Settings", "设置")
        }
    }
}

private struct NavigationBar: View {
    @ObservedObject var model: AppModel
    @Environment(\.tokiAccent) private var accent

    var body: some View {
        HStack(spacing: 8) {
            tab(.overview, "square.grid.2x2", "1")
            tab(.activity, "chart.bar", "2")
            tab(.insights, "chart.pie", "3")
            tab(.proxy, "network", "4")
        }
        .layoutPriority(1)
    }

    private var proxyColor: Color {
        if model.sample { return .muted }
        return switch model.proxyStatus {
        case .running: accent
        case .busy: .blue
        case .warning: .fresh
        case .off: .muted
        }
    }

    private func tab(_ page: Page, _ symbol: String, _ key: KeyEquivalent) -> some View {
        let selected = model.page == page
        let name = model.pageTitle(page)
        return Button {
            if model.page != page { model.navigate(page) }
        } label: {
            HStack(spacing: 5) {
                Image(systemName: symbol)
                    .font(.system(size: 12.5, weight: .semibold))
                    .overlay(alignment: .topTrailing) {
                        if page == .proxy && model.live && model.proxyStatus != .off {
                            Circle().fill(proxyColor).frame(width: 6, height: 6).offset(x: 3, y: -2)
                        }
                    }
                if selected {
                    Text(name)
                        .font(.system(size: 12, weight: .semibold))
                        .lineLimit(1)
                        .fixedSize()
                }
            }
            .foregroundStyle(selected ? accent : Color.muted)
            .padding(.horizontal, selected ? 4 : 6)
            .padding(.bottom, 6)
            .frame(minWidth: 28, minHeight: 34)
            .overlay(alignment: .bottom) { if selected { accent.frame(height: 2) } }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .keyboardShortcut(key)
        .help(name + " (⌘" + String(key.character) + ")")
        .accessibilityLabel(name)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}
