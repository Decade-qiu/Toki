import SwiftUI
import TokiCore

struct DashboardView: View {
    @ObservedObject var model: AppModel
    var exporting = false

    var body: some View {
        let scheme = model.colorScheme ?? systemScheme
        let palette = model.theme.palette(dark: scheme == .dark, gray: model.isGray)
        Group {
            switch model.page {
            case .proxy: model.proxy.view(sample: !model.live, back: model.back)
            case .settings: SettingsPage(model: model)
            default: dashboard
            }
        }
        .background {
            WindowCanvasBackground(
                canvas: palette.canvas,
                dark: scheme == .dark,
                glassEnabled: model.glassBackground,
                transparencyPercent: model.glassTransparencyPercent,
                cornerRadius: 17,
                exporting: exporting
            )
        }
        .clipShape(RoundedRectangle(cornerRadius: 17, style: .continuous))
        .environment(\.exportingPage, exporting)
        .environment(\.tokiAccent, palette.accent)
        .tint(palette.accent)
        .environment(\.colorScheme, scheme)
    }

    private var dashboard: some View {
        VStack(spacing: 0) {
            Header(model: model)
            Color.line.frame(height: 1)
            if exporting {
                content
            } else {
                ScrollView {
                    content.background {
                        if model.report != nil {
                            DashboardScrollAnchor(navigation: model.activityNavigation, page: model.page)
                        }
                    }
                }
                .id(model.page)
                .activityPreview(model: model)
            }

        }
        .foregroundStyle(Color.ink)
        .font(.system(size: 11.5, weight: .semibold))
    }

    private var content: some View {
        VStack(spacing: 16) {
            if let data = model.dashboard {
                if !model.message.isEmpty {
                    Text(model.message + (model.collection == .partial ? "" : model.t(" · Last known values", " · 上次读取的数值")))
                        .font(.caption).foregroundStyle(Color.fresh)
                }
                if model.reportFailed {
                    Text(model.t("History unavailable", "历史数据不可用"))
                    Button(model.t("Retry", "重试")) { model.loadReport() }
                } else if model.report == nil {
                    ProgressView().controlSize(.small).padding(.top, 48)
                }
                if model.page == .insights {
                    Insights(model: model)
                } else {
                    Overview(model: model, data: data)
                }
            } else if model.loading {
                ProgressView().controlSize(.small).padding(.top, 110)
            } else {
                notice(icon: "doc.badge.clock", title: model.message,
                       detail: model.t("Check the data folder and try again.", "请检查数据目录后重试。"))
                HStack {
                    Button(model.t("Retry", "重试")) { model.refresh() }
                    Button(model.t("View sample", "查看示例")) { model.reload(useSample: true) }
                        .buttonStyle(.borderedProminent).tint(.mintInk)
                }
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.horizontal, 16).padding(.top, 14).padding(.bottom, 18)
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

private struct Header: View {
    @ObservedObject var model: AppModel
    private static let logo: NSImage = {
        if let url = Bundle.main.url(forResource: "toki", withExtension: "png"),
           let image = NSImage(contentsOf: url) { return image }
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
            HStack(spacing: 4) {
                Image(nsImage: Self.logo).resizable().frame(width: 30, height: 30)
                    .padding(.leading, -9).padding(.trailing, 2).accessibilityHidden(true)
                Text("Toki").foregroundStyle(Color.ink).font(.system(size: 16.5, weight: .bold)).tracking(-0.5)
                if model.sample {
                    Text(model.t("SAMPLE", "示例")).font(.system(size: 9, weight: .bold))
                        .padding(.horizontal, 6).padding(.vertical, 3)
                        .foregroundStyle(accent).background(accent.opacity(0.10), in: Capsule())
                }
                Spacer()
                if !exporting && model.dashboard != nil {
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
                    .disabled(model.report == nil || (model.page == .insights && !model.rhythmFilter.isEmpty && model.filteredHours == nil))
                    .keyboardShortcut("c", modifiers: [.command, .shift])
                    .help(model.t("Copy full page", "复制完整页面") + " (⇧⌘C)")
                    .accessibilityLabel(model.t("Copy full page", "复制完整页面"))
                }
                if !exporting {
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
                    Button { model.navigate(.settings) } label: {
                        Image(systemName: "gearshape").font(.system(size: 14, weight: .medium))
                    }
                    .keyboardShortcut(",")
                    .help(model.t("Settings", "设置"))
                    .accessibilityLabel(model.t("Settings", "设置"))
                }
            }
            .buttonStyle(TinyButtonStyle())
            .foregroundStyle(Color.muted)
            .frame(height: 48)
            HStack(spacing: 14) {
                tab(.overview, model.t("Overview", "概览"))
                tab(.insights, model.t("Insights", "分析"))
                tab(.proxy, model.t("Proxy", "代理"))
                Spacer(minLength: 0)
                HStack(spacing: 6) {
                    Image(systemName: "clock").foregroundStyle(accent).font(.system(size: 10))
                    Text(model.periodName).font(.system(size: 11.5, weight: .bold)).lineLimit(1).minimumScaleFactor(0.7)
                    Image(systemName: "chevron.down").font(.system(size: 8, weight: .bold)).foregroundStyle(Color.muted)
                }
                .padding(.horizontal, 7).frame(width: 95, height: 25)
                .background(Color.ink.opacity(0.055), in: Capsule())
                .overlay(Capsule().strokeBorder(Color.ink.opacity(0.1)))
                .overlay {
                    if !exporting {
                        PeriodPicker(model: model)
                            .popover(isPresented: $model.editingDates) { DateRangeEditor(model: model) }
                    }
                }
                .help(model.t("Usage period", "用量周期"))
                .padding(.bottom, 6)
            }.frame(height: 35)
        }.padding(.horizontal, 15)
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

    private func tab(_ page: Page, _ name: String) -> some View {
        let selected = model.page == page
        return Button { model.navigate(page) } label: {
            HStack(spacing: 5) {
                Text(name).font(.system(size: 12.2, weight: .semibold)).lineLimit(1).minimumScaleFactor(0.76)
                if page == .proxy {
                    Circle().fill(proxyColor).frame(width: 6, height: 6)
                        .background(Circle().fill(proxyColor.opacity(0.2)).padding(-2.5))
                }
            }
            .foregroundStyle(selected ? accent : Color.muted)
            .padding(.bottom, 6)
            .frame(height: 35)
            .overlay(alignment: .bottom) { if selected { accent.frame(height: 2) } }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .keyboardShortcut(page == .overview ? "1" : page == .insights ? "2" : "3")
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}
