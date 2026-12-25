import AppKit
import SwiftUI
import TokiCore
import TokiProxy

struct Overview: View {
    @ObservedObject var model: AppModel
    @ObservedObject private var reports: ReportState
    @Environment(\.tokiAccent) private var accent
    @Environment(\.exportingPage) private var exporting
    let data: Dashboard

    init(model: AppModel, data: Dashboard) {
        self.model = model
        self.data = data
        _reports = ObservedObject(wrappedValue: model.reports)
    }

    var body: some View {
        if let report = reports.report {
            VStack(spacing: 16) {
                if model.isPanelVisible && !exporting {
                    TimelineView(.periodic(from: .now, by: 60)) { context in
                        summarySection(report: report, now: context.date)
                    }
                } else {
                    summarySection(report: report, now: Date())
                }
                if model.settings.homeTrendEnabled != false {
                    Color.line.frame(height: 1)
                    Trend(model: model, report: report)
                }
                let count = model.proxy.applicationCount(sample: !model.live)
                if !exporting && (model.live || model.sample) && (count > 0 || model.proxyStatus == .warning) {
                    Color.line.frame(height: 1)
                    OverviewProxy(model: model, count: count)
                }
                Text(model.live ? model.t("Local usage history", "用量历史保存在本机") : model.t("Read-only snapshot · This Mac only", "本机数据 · 只读快照"))
                    .font(.system(size: 10)).foregroundStyle(Color.muted)
            }
        }
    }

    private func summarySection(report: Report, now: Date) -> some View {
        VStack(spacing: 16) {
            if data.settings.visualDesign == "legacy" {
                ClassicSummary(model: model, report: report)
            } else {
                Hero(model: model, report: report, generated: data.snapshot.generatedAt, now: now, canCompare: model.canCompare)
            }
            if !data.providers.isEmpty {
                Quotas(model: model, data: data, now: now)
            }
        }
    }
}

private struct Hero: View {
    let model: AppModel
    @Environment(\.tokiAccent) private var accent
    let report: Report
    let generated: Date
    let now: Date
    let canCompare: Bool

    var body: some View {
        let totals = report.totals
        VStack(spacing: 0) {
            HStack(alignment: .top, spacing: 4) {
                VStack(alignment: .leading, spacing: 6) {
                    Text(model.t("TOTAL TOKENS", "总 TOKENS")).captionStyle()
                    HStack(spacing: 5) {
                        Text(totals.headline)
                            .font(.system(size: 28, weight: .bold, design: .monospaced))
                            .minimumScaleFactor(0.65)
                            .help(totals.total.formatted())
                        if let delta = report.deltaTokensPercent, delta != 0, canCompare {
                            let tint: Color = delta > 0 ? .dangerInk : accent
                            Text((delta > 0 ? "▲" : "▼") + String(format: "%.1f%%", abs(delta)))
                                .font(.system(size: 10, weight: .bold)).minimumScaleFactor(0.75)
                                .foregroundStyle(tint).padding(.horizontal, 5).frame(height: 18)
                                .background(tint.opacity(0.13), in: RoundedRectangle(cornerRadius: 5))
                        }
                    }
                }
                Spacer(minLength: 0)
                VStack(alignment: .trailing, spacing: 3) {
                    Text(model.t("Cost", "费用")).captionStyle().help(model.t("Estimated API cost", "预估 API 费用"))
                    Text(totals.cost).foregroundStyle(accent)
                        .font(.system(size: 18, weight: .bold, design: .monospaced)).minimumScaleFactor(0.65)
                    Text(relativeTime).font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(Color.muted.opacity(0.85)).help(generated.formatted())
                }.layoutPriority(1)
            }.frame(height: 54, alignment: .top)
            Track(share: totals.cacheShare, fill: accent, rest: totals.total == 0 ? .line : .fresh, height: 6)
                .padding(.top, 11)
            HStack(spacing: 4) {
                dot(accent)
                Text(model.t("Cached ", "缓存 ") + compact(totals.cacheTotal))
                Spacer(minLength: 4)
                dot(.fresh)
                Text(model.t("New ", "新增 ") + compact(max(0, totals.total - totals.cacheTotal)))
                Spacer(minLength: 4)
                let percent = String(format: "%.1f", totals.cacheShare * 100).replacingOccurrences(of: ".0", with: "")
                let shareText = model.t("Cache share", "缓存 {percent}%")
                Text(shareText == "Cache share" ? "\(percent)% cached" : shareText.replacingOccurrences(of: "{percent}", with: percent))
            }
            .font(.system(size: 10.7, weight: .medium))
            .foregroundStyle(Color.muted).minimumScaleFactor(0.8)
            .padding(.top, 8)
        }
        .lineLimit(1)
        .padding(.horizontal, 12)
        .frame(height: 118)
        .background(accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 13, style: .continuous))
    }

    private func dot(_ color: Color) -> some View {
        Circle().fill(color).frame(width: 7, height: 7)
    }

    private var relativeTime: String {
        let minutes = max(0, Int(now.timeIntervalSince(generated) / 60))
        switch minutes {
        case 0: return model.t("just now", "刚刚")
        case 1..<60: return model.counted("Minutes ago", minutes, "{count}m ago", "{count} 分钟前")
        case 60..<1440: return model.counted("Hours ago", minutes / 60, "{count}h ago", "{count} 小时前")
        default: return model.counted("Days ago", minutes / 1440, "{count}d ago", "{count} 天前")
        }
    }
}

private struct Quotas: View {
    let model: AppModel
    @ObservedObject private var interaction: ViewInteractionState
    @Environment(\.tokiAccent) private var accent
    let data: Dashboard
    let now: Date
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    init(model: AppModel, data: Dashboard, now: Date) {
        self.model = model
        self.data = data
        self.now = now
        _interaction = ObservedObject(wrappedValue: model.interaction)
    }

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Text(model.t("PROVIDER QUOTA", "服务额度")).captionStyle()
                Spacer()
                Text(data.settings.used ? model.t("USED", "已用") : model.t("REMAINING", "剩余"))
                    .font(.system(size: 9.5, weight: .bold)).foregroundStyle(Color.muted.opacity(0.85))
            }.frame(height: 14).padding(.bottom, 7)
            let providers = data.providers
            ForEach(providers.indices, id: \.self) { index in
                if index != 0 { Color.line.frame(height: 1).padding(.vertical, 8) }
                provider(providers[index])
            }
        }
    }

    private func provider(_ plan: Provider) -> some View {
        let meters = plan.meters
        let expanded = interaction.expanded.contains(plan.id)
        let extra = meters.count - 2
        return VStack(spacing: 0) {
            HStack(spacing: 6) {
                RoundedRectangle(cornerRadius: 2).fill(severity(meters.map(\.usedPercent).max() ?? 0))
                    .frame(width: 7, height: 7)
                Text(plan.displayName).font(.system(size: 12, weight: .bold))
                if let tag = plan.plan ?? (plan.beta == true ? "beta" : nil) {
                    Text(tag).foregroundStyle(Color.muted.opacity(0.84)).font(.system(size: 10.5, weight: .bold))
                }
                if extra > 0 {
                    Button {
                        withAnimation(reduceMotion ? nil : .easeOut(duration: 0.16)) {
                            if expanded { interaction.expanded.remove(plan.id) } else { interaction.expanded.insert(plan.id) }
                        }
                    } label: {
                        HStack(spacing: 4) {
                            Text(expanded ? model.t("Less", "收起") : model.more(extra))
                            Image(systemName: expanded ? "chevron.up" : "chevron.down").font(.system(size: 9, weight: .bold))
                        }
                        .padding(.horizontal, 6).frame(height: 19).foregroundStyle(accent)
                        .background(accent.opacity(0.075), in: RoundedRectangle(cornerRadius: 6))
                    }.buttonStyle(.plain)
                }
                Spacer(minLength: 0)
                if plan.stale == true { Text(model.t("Cached", "缓存")).foregroundStyle(Color.muted) }
            }.frame(height: 20).padding(.bottom, 3)
            if meters.isEmpty {
                Text(plan.status == "not_configured" ? model.t("Not configured", "未配置") : model.t("Unavailable", "暂不可用"))
                    .foregroundStyle(Color.muted).frame(maxWidth: .infinity, alignment: .leading)
            }
            let visible = expanded ? meters.count : min(meters.count, 2)
            if data.settings.visualDesign == "legacy" {
                LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())]) {
                    ForEach(0..<visible, id: \.self) { i in
                        let item = meters[i]
                        let percent = item.value(used: data.settings.used)
                        HStack {
                            ZStack {
                                Circle().stroke(Color.line, lineWidth: 4)
                                Circle().trim(from: 0, to: percent / 100)
                                    .stroke(severity(item.usedPercent), style: StrokeStyle(lineWidth: 4, lineCap: .round))
                                    .rotationEffect(.degrees(-90))
                                Text("\(Int(percent.rounded()))%").font(.system(size: 10, weight: .bold))
                            }.frame(width: 40, height: 40)
                            VStack(alignment: .leading, spacing: 4) {
                                Text(item.name).minimumScaleFactor(0.75)
                                Text(item.resetsAt.map(reset) ?? "—").foregroundStyle(Color.muted)
                            }
                            Spacer(minLength: 0)
                        }.padding(9).background(Color.line.opacity(0.6), in: RoundedRectangle(cornerRadius: 10))
                            .opacity(plan.stale == true || item.stale == true ? 0.65 : 1)
                    }
                }.padding(.top, 5)
            } else {
                ForEach(0..<visible, id: \.self) { i in
                    meter(meters[i]).opacity(plan.stale == true || meters[i].stale == true ? 0.65 : 1)
                }
            }
        }.lineLimit(1).padding(.horizontal, 1)
    }

    private func severity(_ used: Double) -> Color {
        data.settings.quotaThresholds.severity(usedPercent: used).alertColor ?? accent
    }

    private func meter(_ meter: Meter) -> some View {
        let percent = meter.value(used: data.settings.used)
        return HStack(spacing: 0) {
            Text(meter.name).frame(width: 114, alignment: .leading).help(meter.label)
            Track(share: percent / 100, fill: severity(meter.usedPercent))
            Text("\(Int(percent.rounded()))%").monospacedDigit().bold().frame(width: 41, alignment: .trailing)
            HStack(spacing: 3) {
                if let time = meter.resetsAt {
                    Image(systemName: "clock").font(.system(size: 8))
                    Text(reset(time)).minimumScaleFactor(0.8)
                } else {
                    Text("—")
                }
            }
            .font(.system(size: 10.5, weight: .medium))
            .foregroundStyle(Color.muted).frame(width: 66, alignment: .trailing)
            .help(meter.resetsAt?.formatted() ?? "—")
        }.frame(height: 19)
    }

    private func reset(_ date: Date) -> String {
        let minutes = Int(ceil(date.timeIntervalSince(now) / 60))
        if minutes <= 0 { return "—" }
        if minutes >= 1440 { return "\(Int((Double(minutes) / 1440).rounded()))d" }
        if minutes < 60 { return "\(minutes)m" }
        return "\(minutes / 60)h" + (minutes % 60 > 0 ? " \(minutes % 60)m" : "")
    }
}

private struct ClassicSummary: View {
    let model: AppModel
    @ObservedObject private var reports: ReportState
    let report: Report
    @Environment(\.tokiAccent) private var accent

    init(model: AppModel, report: Report) {
        self.model = model
        self.report = report
        _reports = ObservedObject(wrappedValue: model.reports)
    }

    var body: some View {
        VStack(spacing: 12) {
            HStack {
                ForEach(Period.allCases, id: \.self) { period in
                    let text = [Period.day: model.t("Today", "今日"), .week: "7D", .month: "30D", .all: model.t("All", "全部")]
                    Button {
                        model.selectRange(.preset(period))
                    } label: {
                        Text(text[period] ?? "").frame(maxWidth: .infinity).padding(.vertical, 5)
                            .background(reports.range == .preset(period) ? accent.opacity(0.16) : .clear, in: Capsule())
                            .foregroundStyle(reports.range == .preset(period) ? accent : Color.muted)
                    }.buttonStyle(.plain)
                }
            }
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text(model.t("TOTAL TOKENS", "总 TOKENS")).captionStyle()
                    Text(compact(report.totals.total)).font(.system(size: 26, weight: .bold, design: .rounded))
                }
                Spacer()
                VStack(alignment: .trailing, spacing: 4) {
                    Text(model.t("Cost", "费用")).captionStyle().help(model.t("Estimated API cost", "预估 API 费用"))
                    Text(report.totals.cost).font(.system(size: 20, weight: .bold)).foregroundStyle(accent)
                }
            }
            Divider()
            HStack {
                Text(model.t("Top model", "最常用模型")).foregroundStyle(Color.muted)
                Spacer()
                Text(report.tokenRows.first?.name ?? "—").lineLimit(1)
            }
        }.padding(12).background(Color.line.opacity(0.6), in: RoundedRectangle(cornerRadius: 12))
    }
}

private struct OverviewProxy: View {
    @ObservedObject var model: AppModel
    @Environment(\.tokiAccent) private var accent
    let count: Int

    var body: some View {
        let activeApps = model.proxy.activeApplications(sample: !model.live)
        let tint = model.proxyStatus == .warning ? Color.fresh : accent
        Button {
            model.navigate(.proxy)
        } label: {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 6) {
                    Image(systemName: model.proxyStatus == .warning ? "exclamationmark.triangle.fill" : "network")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(tint)
                    Text(model.pageTitle(.proxy)).foregroundStyle(tint)
                    Text(model.proxyLabel).foregroundStyle(tint)
                    Spacer(minLength: 4)
                    if activeApps.isEmpty {
                        Text(model.counted("Configured apps count", count, "{count} configured apps", "已配置 {count} 个应用"))
                            .foregroundStyle(Color.muted)
                    }
                    Image(systemName: "chevron.right").font(.system(size: 10, weight: .bold)).foregroundStyle(tint)
                }
                if !activeApps.isEmpty {
                    let visible = activeApps.prefix(5)
                    VStack(spacing: 4) {
                        ForEach(visible) { app in
                            HStack(spacing: 6) {
                                appIcon(app)
                                Text(app.name).foregroundStyle(Color.ink).lineLimit(1)
                                if app.running {
                                    Circle().fill(app.unavailable ? Color.fresh : accent).frame(width: 5, height: 5)
                                }
                                Spacer(minLength: 6)
                                Text(app.detail)
                                    .font(.system(size: 10.5, weight: .medium))
                                    .foregroundStyle(app.unavailable ? Color.fresh : Color.muted)
                                    .lineLimit(1)
                                if let connections = app.connections, connections > 0 {
                                    HStack(spacing: 2) {
                                        Image(systemName: "arrow.left.arrow.right").font(.system(size: 8.5, weight: .semibold))
                                        Text(connections.formatted())
                                    }
                                    .font(.system(size: 10, weight: .semibold)).monospacedDigit()
                                    .foregroundStyle(accent)
                                }
                            }
                            .frame(height: 19)
                        }
                        if activeApps.count > 5 {
                            Text(model.more(activeApps.count - 5))
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundStyle(Color.muted)
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                    .padding(.top, 1)
                }
            }
            .contentShape(Rectangle())
        }.buttonStyle(.plain)
    }

    @ViewBuilder private func appIcon(_ app: NativeProxy.ActiveApp) -> some View {
        if let image = AppIconCache.icon(forPath: app.path) {
            Image(nsImage: image)
                .resizable().frame(width: 15, height: 15)
        } else {
            Text(String(app.name.prefix(1)).uppercased())
                .font(.system(size: 9, weight: .bold, design: .rounded))
                .foregroundStyle(accent)
                .frame(width: 15, height: 15)
                .background(accent.opacity(0.14), in: RoundedRectangle(cornerRadius: 4))
        }
    }
}
