import AppKit
import SwiftUI
import TokiCore

extension SettingsPage {
    var statusBar: some View {
        let preview = StatusBarPresentation.resolve(dashboard: model.dashboard, settings: settings)
        let previewTitle = preview.title.isEmpty && mode != "icon_only" ? StatusBarPresentation.placeholder : preview.title
        return section(t("STATUS BAR", "菜单栏")) {
            HStack {
                help(t("Preview", "预览"))
                Spacer()
                if preview.showsIcon, let glyph = NSImage(named: "toki-template") {
                    Image(nsImage: glyph).renderingMode(.template).resizable().frame(width: 18, height: 18)
                        .foregroundStyle(preview.iconSeverity.alertColor ?? Color.ink)
                }
                if !previewTitle.isEmpty { Text(previewTitle).lineLimit(1).minimumScaleFactor(0.65) }
            }.padding(.horizontal, 8).frame(height: 29).background(Color.ink.opacity(0.045), in: Capsule())
            segments(
                binding(\.titleMode, "token"),
                [
                    ("token", "Token"), ("plan", t("Plan", "额度")), ("combined", t("Both", "组合")),
                    ("alerts", t("Alerts", "预警")), ("icon_only", t("Icon", "图标")),
                ])
            toggle(t("Show toucan icon", "显示大嘴鸟图标"), isOn: binding(\.statusBarShowIcon, true))
            if settings.showsStatusBarIcon {
                help(t("The toucan shows the highest alert across visible quotas.", "大嘴鸟颜色反映可见额度中最高的预警级别。"))
            }
            if mode == "token" || mode == "plan" {
                HStack {
                    Text(t("Width", "宽度"))
                    Spacer()
                    segments(binding(\.widthMode, "short"), [("short", t("Short", "短")), ("long", t("Long", "长"))])
                        .frame(width: 128)
                }
            }
            if mode == "token" || mode == "combined" {
                divider
                tokenOptions
            }
            if mode == "plan" || mode == "combined" {
                divider
                quotaOptions
                toggle(t("Show provider name", "显示服务商名称"), isOn: binding(\.planTitleShowProvider, false))
            }
            if mode == "alerts" { help(t("Counts visible quotas with a warning or critical alert.", "统计可见额度中达到预警阈值的项目。")) }
            if mode == "icon_only" {
                help(
                    settings.showsStatusBarIcon
                        ? t("Show only the Toki icon.", "仅显示 Toki 图标。")
                        : t(
                            "Toucan icon is hidden. Showing quota or usage text while keeping Icon mode selected.",
                            "已隐藏大嘴鸟图标，当前改显示用量份额（仍保留“图标”模式设置）。"))
            }
        }
    }

    private var tokenOptions: some View {
        let options = [
            ("today_tokens", t("Today’s tokens", "今日 Token")), ("seven_day_tokens", t("7-day tokens", "近 7 天 Token")),
            ("all_time_tokens", t("All-time tokens", "全部 Token")), ("today_cost", t("Today’s cost", "今日费用")),
            ("seven_day_cost", t("7-day cost", "近 7 天费用")),
        ]
        let selected = settings.statusMetrics
        return VStack(alignment: .leading, spacing: 8) {
            help(long ? t("Token metrics · up to 3", "用量指标 · 最多 3 项") : t("Token metric", "用量指标"))
            ForEach(options, id: \.0) { option in
                choice(option.1, value: option.0, selected: selected) { values in
                    model.change {
                        if settings.widthMode == "long" { $0.tokenLongMetrics = values } else { $0.tokenShortMetric = values.first }
                    }
                }
            }
        }
    }

    private var quotaOptions: some View {
        typealias Selection = Preferences.Selection
        let standard = Selection(provider: "auto", quota: "auto")
        let selected = settings.statusQuotas
        let defaults = [
            (standard, t("Most used", "已用比例最高")),
            (Selection(provider: "auto", quota: "seven_day"), t("Weekly", "周额度")),
            (Selection(provider: "auto", quota: "five_hour"), t("5 hours", "5 小时")),
        ]
        var options = long && !selected.contains(standard) ? Array(defaults.dropFirst()) : defaults
        for provider in model.dashboard?.providers ?? [] {
            for meter in provider.meters {
                options.append((Selection(provider: provider.id, quota: meter.canonicalKey), provider.displayName + " · " + meter.name))
            }
        }
        for existing in selected where !options.contains(where: { $0.0 == existing }) {
            options.append((existing, existing.provider + " · " + existing.quota))
        }
        return VStack(alignment: .leading, spacing: 8) {
            help(long ? t("Quota windows · up to 3", "额度窗口 · 最多 3 项") : t("Quota window", "额度窗口"))
            ForEach(options.indices, id: \.self) { i in
                choice(options[i].1, value: options[i].0, selected: selected) { values in
                    model.change {
                        if settings.widthMode == "long" && values != [standard] {
                            $0.planLongSelections = values.filter { $0.quota != "auto" }
                        } else {
                            if settings.widthMode == "long" { $0.planLongSelections = [] }
                            $0.planShortSelection = values.first
                        }
                    }
                }
            }
        }
    }

    private func choice<T: Hashable>(_ name: String, value: T, selected: [T], save: @escaping ([T]) -> Void) -> some View {
        let checked = selected.contains(value)
        return Button {
            if !long {
                save([value])
            } else if checked && selected.count > 1 {
                save(selected.filter { $0 != value })
            } else if !checked && selected.count < 3 {
                save(selected + [value])
            }
        } label: {
            HStack {
                Image(systemName: long ? (checked ? "checkmark.square.fill" : "square") : (checked ? "largecircle.fill.circle" : "circle"))
                    .foregroundStyle(checked ? accent : Color.muted)
                Text(name)
                Spacer()
                if long, let i = selected.firstIndex(of: value) { Text("\(i + 1)").foregroundStyle(Color.muted) }
            }.contentShape(Rectangle())
        }.buttonStyle(.plain).disabled(long && !checked && selected.count >= 3)
    }
}
