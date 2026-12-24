import SwiftUI
import TokiCore
import TokiData
import TokiProxy

extension AppModel {
    static let languages = [
        ("en", "English"), ("zh", "简体中文"), ("zh-hant", "繁體中文"), ("ja", "日本語"), ("ko", "한국어"),
        ("es", "Español"), ("fr", "Français"), ("de", "Deutsch"), ("pt", "Português"), ("ru", "Русский"), ("it", "Italiano"),
    ]

    private static let translations: [String: Bundle] = {
        var bundles: [String: Bundle] = [:]
        for (code, _) in languages {
            let name = code == "zh-hant" ? "zh-Hant" : code
            if let url = Bundle.main.url(forResource: name, withExtension: "lproj") {
                bundles[code] = Bundle(url: url)
            }
        }
        return bundles
    }()

    var language: String {
        let raw = (settings.language ?? Locale.preferredLanguages.first ?? "en").lowercased()
        if raw.hasPrefix("zh-hant") || raw == "zh-tw" || raw == "zh-hk" { return "zh-hant" }
        return Self.languages.first { raw.hasPrefix($0.0) }?.0 ?? "en"
    }

    var chinese: Bool { language.hasPrefix("zh") }
    var pinned: Bool { settings.surfaceMode == "desktop_floating" }
    var theme: ProxyVisualTheme { .resolve(settings.visualTheme) }

    func t(_ en: String, _ zh: String) -> String {
        let fallback = chinese ? zh : en
        return Self.translations[language]?.localizedString(forKey: en, value: fallback, table: "Native") ?? fallback
    }

    func counted(_ key: String, _ count: Int, _ english: String, _ chinese: String) -> String {
        let template = t(key, chinese)
        return (template == key ? english : template).replacingOccurrences(of: "{count}", with: String(count))
    }

    func more(_ count: Int) -> String {
        let template = t("More", "+{count} 更多")
        return template == "More" ? "+\(count) more" : template.replacingOccurrences(of: "{count}", with: String(count))
    }

    var isGray: Bool { settings.theme == "gray" }
    var glassBackground: Bool { settings.isGlassBackgroundEnabled }
    var glassTransparencyPercent: Int { settings.resolvedGlassTransparencyPercent }

    var colorScheme: ColorScheme? {
        switch settings.theme {
        case "light": .light
        case "dark", "gray": .dark
        default: nil
        }
    }

    var message: String {
        switch collection {
        case .busy: return t("Another refresh is running", "已有其他进程在刷新")
        case .partial: return t("Some sources could not refresh", "部分来源刷新失败")
        case .failed: return t("Refresh failed", "刷新失败")
        case .timeout: return t("Refresh timed out", "刷新超时")
        case .incompatible: return t("Check data file versions and contents", "请检查数据文件版本及内容")
        case .backupFailed: return t("Backup failed. Check disk space and permissions.", "备份失败，请检查磁盘空间和权限。")
        default: break
        }
        return snapshotMessage
    }

    private var snapshotMessage: String {
        switch failure {
        case .missing: t("No snapshot yet", "未找到本地快照")
        case .unsupported(let version): t("Unsupported snapshot v\(version)", "暂不支持快照版本 v\(version)")
        case .invalid: t("Could not read snapshot", "快照读取失败")
        case nil: ""
        }
    }

    var proxyLabel: String {
        if sample { return t("Sample", "示例") }
        switch proxyStatus {
        case .off: return t("Off", "关闭")
        case .busy: return t("Checking", "处理中")
        case .running: return t("Running", "运行中")
        case .warning: return t("Check", "需检查")
        }
    }
}
