import SwiftUI

public enum ProxyVisualTheme: String, CaseIterable {
    case `default`
    case cobalt
    case amber
    case iris
    case rose
    case forest
    case nord
    case graphite

    public static func resolve(_ raw: String?) -> ProxyVisualTheme {
        guard let raw else { return .default }
        let normalized = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return ProxyVisualTheme(rawValue: normalized) ?? .default
    }

    public func palette(dark: Bool) -> ProxyPalette {
        switch (self, dark) {
        case (.default, true):
            return ProxyPalette(
                canvas: Color(hex: 0x171D26),
                surface: Color.white.opacity(0.055),
                surfaceStrong: Color.white.opacity(0.11),
                accent: Color(hex: 0x45D9B7),
                accentSoft: Color(hex: 0xF6AD66),
                accentForeground: Color(hex: 0x111820),
                textPrimary: Color.white.opacity(0.94),
                textSecondary: Color.white.opacity(0.66),
                divider: Color.white.opacity(0.09)
            )
        case (.default, false):
            return ProxyPalette(
                canvas: .white,
                surface: Color.black.opacity(0.042),
                surfaceStrong: Color.black.opacity(0.075),
                accent: Color(hex: 0x007E70),
                accentSoft: Color(hex: 0xF2A452),
                accentForeground: .white,
                textPrimary: Color(hex: 0x18263A),
                textSecondary: Color(hex: 0x566575),
                divider: Color.black.opacity(0.08)
            )
        case (.cobalt, true):
            return ProxyPalette(
                canvas: Color(hex: 0x111827),
                surface: Color(hex: 0x94B3E6).opacity(0.08),
                surfaceStrong: Color(hex: 0x5EA2FF).opacity(0.18),
                accent: Color(hex: 0x5EA2FF),
                accentSoft: Color(hex: 0x38D9C8),
                accentForeground: Color(hex: 0x0C1220),
                textPrimary: Color(hex: 0xF1F6FF),
                textSecondary: Color(hex: 0xC4D3EC).opacity(0.76),
                divider: Color(hex: 0x94B3E6).opacity(0.14)
            )
        case (.cobalt, false):
            return ProxyPalette(
                canvas: .white,
                surface: Color(hex: 0x1D5FD6).opacity(0.055),
                surfaceStrong: Color(hex: 0x1D5FD6).opacity(0.11),
                accent: Color(hex: 0x1D5FD6),
                accentSoft: Color(hex: 0x0E8CA3),
                accentForeground: .white,
                textPrimary: Color(hex: 0x132138),
                textSecondary: Color(hex: 0x4C5F7A),
                divider: Color(hex: 0x142C54).opacity(0.09)
            )
        case (.amber, true):
            return ProxyPalette(
                canvas: Color(hex: 0x1B1815),
                surface: Color(hex: 0xFFE8C8).opacity(0.06),
                surfaceStrong: Color(hex: 0xF0A94F).opacity(0.18),
                accent: Color(hex: 0xF0A94F),
                accentSoft: Color(hex: 0xE07B5F),
                accentForeground: Color(hex: 0x1A1510),
                textPrimary: Color(hex: 0xFCF5EB),
                textSecondary: Color(hex: 0xE2D2C0).opacity(0.75),
                divider: Color(hex: 0xFFE8C8).opacity(0.11)
            )
        case (.amber, false):
            return ProxyPalette(
                canvas: Color(hex: 0xFDFAF4),
                surface: Color(hex: 0x784E22).opacity(0.06),
                surfaceStrong: Color(hex: 0x784E22).opacity(0.12),
                accent: Color(hex: 0xB85C10),
                accentSoft: Color(hex: 0xC45141),
                accentForeground: .white,
                textPrimary: Color(hex: 0x2B2118),
                textSecondary: Color(hex: 0x6C5B4C),
                divider: Color(hex: 0x4A2E12).opacity(0.1)
            )
        case (.iris, true):
            return ProxyPalette(
                canvas: Color(hex: 0x171525),
                surface: Color(hex: 0xC4B5FD).opacity(0.075),
                surfaceStrong: Color(hex: 0xA78BFA).opacity(0.2),
                accent: Color(hex: 0xA78BFA),
                accentSoft: Color(hex: 0xF08CC8),
                accentForeground: Color(hex: 0x141122),
                textPrimary: Color(hex: 0xF6F3FF),
                textSecondary: Color(hex: 0xD1C8EE).opacity(0.76),
                divider: Color(hex: 0xC4B5FD).opacity(0.13)
            )
        case (.iris, false):
            return ProxyPalette(
                canvas: Color(hex: 0xFCFBFF),
                surface: Color(hex: 0x6342C9).opacity(0.055),
                surfaceStrong: Color(hex: 0x6342C9).opacity(0.12),
                accent: Color(hex: 0x6342C9),
                accentSoft: Color(hex: 0xBF4690),
                accentForeground: .white,
                textPrimary: Color(hex: 0x1F1936),
                textSecondary: Color(hex: 0x5D547A),
                divider: Color(hex: 0x362272).opacity(0.09)
            )
        case (.rose, true):
            return ProxyPalette(
                canvas: Color(hex: 0x1D161B),
                surface: Color(hex: 0xFBB6CE).opacity(0.07),
                surfaceStrong: Color(hex: 0xFB7185).opacity(0.19),
                accent: Color(hex: 0xFB7185),
                accentSoft: Color(hex: 0xF5B076),
                accentForeground: Color(hex: 0x1D1217),
                textPrimary: Color(hex: 0xFFF3F6),
                textSecondary: Color(hex: 0xE8CCD6).opacity(0.75),
                divider: Color(hex: 0xFBB6CE).opacity(0.13)
            )
        case (.rose, false):
            return ProxyPalette(
                canvas: Color(hex: 0xFFFBFC),
                surface: Color(hex: 0xBE2D52).opacity(0.055),
                surfaceStrong: Color(hex: 0xBE2D52).opacity(0.11),
                accent: Color(hex: 0xBE2D52),
                accentSoft: Color(hex: 0xD97736),
                accentForeground: .white,
                textPrimary: Color(hex: 0x2E1821),
                textSecondary: Color(hex: 0x735461),
                divider: Color(hex: 0x721C34).opacity(0.09)
            )
        case (.forest, true):
            return ProxyPalette(
                canvas: Color(hex: 0x131C18),
                surface: Color(hex: 0xA4D6B4).opacity(0.07),
                surfaceStrong: Color(hex: 0x6DD487).opacity(0.18),
                accent: Color(hex: 0x6DD487),
                accentSoft: Color(hex: 0xD7C167),
                accentForeground: Color(hex: 0x0F1813),
                textPrimary: Color(hex: 0xF0FAF3),
                textSecondary: Color(hex: 0xC1DAC9).opacity(0.75),
                divider: Color(hex: 0xA4D6B4).opacity(0.12)
            )
        case (.forest, false):
            return ProxyPalette(
                canvas: Color(hex: 0xFBFDFB),
                surface: Color(hex: 0x1F6E43).opacity(0.055),
                surfaceStrong: Color(hex: 0x1F6E43).opacity(0.11),
                accent: Color(hex: 0x1F6E43),
                accentSoft: Color(hex: 0x9B7E1E),
                accentForeground: .white,
                textPrimary: Color(hex: 0x16291E),
                textSecondary: Color(hex: 0x4C6455),
                divider: Color(hex: 0x18442A).opacity(0.09)
            )
        case (.nord, true):
            return ProxyPalette(
                canvas: Color(hex: 0x232934),
                surface: Color(hex: 0xD8DEE9).opacity(0.07),
                surfaceStrong: Color(hex: 0x88C0D0).opacity(0.2),
                accent: Color(hex: 0x88C0D0),
                accentSoft: Color(hex: 0x81A1C1),
                accentForeground: Color(hex: 0x1C212B),
                textPrimary: Color(hex: 0xECEFF4),
                textSecondary: Color(hex: 0xD8DEE9).opacity(0.74),
                divider: Color(hex: 0xD8DEE9).opacity(0.12)
            )
        case (.nord, false):
            return ProxyPalette(
                canvas: Color(hex: 0xF8FAFC),
                surface: Color(hex: 0x2B6B88).opacity(0.055),
                surfaceStrong: Color(hex: 0x2B6B88).opacity(0.11),
                accent: Color(hex: 0x2B6B88),
                accentSoft: Color(hex: 0x4E6FAE),
                accentForeground: .white,
                textPrimary: Color(hex: 0x242B38),
                textSecondary: Color(hex: 0x546276),
                divider: Color(hex: 0x2E3440).opacity(0.09)
            )
        case (.graphite, true):
            return ProxyPalette(
                canvas: Color(hex: 0x161618),
                surface: Color.white.opacity(0.06),
                surfaceStrong: Color.white.opacity(0.14),
                accent: Color(hex: 0xD4D4D8),
                accentSoft: Color(hex: 0x8E8E98),
                accentForeground: Color(hex: 0x141416),
                textPrimary: Color(hex: 0xFAFAFC),
                textSecondary: Color(hex: 0xD0D0D8).opacity(0.72),
                divider: Color.white.opacity(0.1)
            )
        case (.graphite, false):
            return ProxyPalette(
                canvas: .white,
                surface: Color(hex: 0x18181B).opacity(0.048),
                surfaceStrong: Color(hex: 0x18181B).opacity(0.1),
                accent: Color(hex: 0x27272A),
                accentSoft: Color(hex: 0x63636E),
                accentForeground: .white,
                textPrimary: Color(hex: 0x18181B),
                textSecondary: Color(hex: 0x52525B),
                divider: Color(hex: 0x18181B).opacity(0.09)
            )
        }
    }
}

public struct ProxyPalette {
    public let canvas: Color
    public let surface: Color
    public let surfaceStrong: Color
    public let accent: Color
    public let accentSoft: Color
    public let accentForeground: Color
    public let textPrimary: Color
    public let textSecondary: Color
    public let divider: Color
    public var warning: Color { .orange }
}

private extension Color {
    init(hex: UInt32) {
        self.init(
            red: Double((hex >> 16) & 0xFF) / 255.0,
            green: Double((hex >> 8) & 0xFF) / 255.0,
            blue: Double(hex & 0xFF) / 255.0
        )
    }
}

public struct ProxyCopy {
    public let title: String
    public let backToToki: String
    public let refreshHelp: String
    public let tabOverview: String
    public let tabConfig: String
    public let tabLogs: String

    public let phaseStopped: String
    public let phaseChecking: String
    public let phaseEnabling: String
    public let phaseRunning: String
    public let phaseStopping: String
    public let phaseFailed: String
    public let clashUnavailable: String

    public let layerSubtitle: String
    public let switchToGemini: String
    public let openGemini: String
    public let startAndOpenGemini: String
    public let managedApps: String
    public let ruleScopeChip: String
    public let thisSession: String
    public let lastSession: String
    public let connections: String
    public let uptime: String
    public let lastForward: String
    public let geminiAuth: String
    public let authRefreshFailed: String
    public let appRunning: String
    public let appNotRunning: String
    public let lastSuccess: String
    public let nextRefresh: String
    public let quickConfig: String

    public let upstreamSection: String
    public let protocolLabel: String
    public let endpointLabel: String
    public let localHandshake: String
    public let handshakeHelp: String
    public let testNow: String
    public let clashTun: String
    public let tunOn: String
    public let tunOff: String
    public let tunUnknown: String
    public let probing: String
    public let connectFailed: String
    public let upstreamHint: String

    public let rulesSection: String
    public let activeRuleCount: String
    public let configuredRuleCount: String
    public let targetApp: String
    public let protocolPort: String
    public let dnsProxy: String
    public let localhostBypass: String
    public let sendDomain: String
    public let offValue: String
    public let excludedValue: String
    public let rulesHint: String

    public let automationSection: String
    public let followGemini: String
    public let followGeminiHelp: String

    public let diagnosticsSection: String
    public let recheck: String
    public let checking: String
    public let signatureOK: String
    public let notChecked: String

    public let logsPrivacyNote: String
    public let clearLogs: String
    public let noLogs: String

    public let warnRestorePort: String
    public let warnCloseTun: String

    public static func forLanguage(_ raw: String?) -> ProxyCopy {
        let lang = (raw ?? "zh").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if lang.hasPrefix("zh-hant") || lang.hasPrefix("zh-tw") || lang.hasPrefix("zh-hk") {
            return .zhHant
        }
        if lang.hasPrefix("zh") {
            return .zh
        }
        if lang.hasPrefix("ja") {
            return .ja
        }
        if lang.hasPrefix("ko") {
            return .ko
        }
        return .en
    }

    public static let zh = ProxyCopy(
        title: "Proxy 管理",
        backToToki: "返回 Toki",
        refreshHelp: "检查本机 SOCKS5 和认证状态",
        tabOverview: "概览",
        tabConfig: "配置",
        tabLogs: "日志",
        phaseStopped: "代理已关闭",
        phaseChecking: "正在检查环境",
        phaseEnabling: "正在加载规则",
        phaseRunning: "代理运行中",
        phaseStopping: "正在停止",
        phaseFailed: "代理未运行",
        clashUnavailable: "Clash 不可用",
        layerSubtitle: "1 条规则  ·  SOCKS5 127.0.0.1:7890",
        switchToGemini: "切换到 Gemini",
        openGemini: "打开 Gemini",
        startAndOpenGemini: "开启代理并打开 Gemini",
        managedApps: "应用代理",
        ruleScopeChip: "TCP 443",
        thisSession: "本次转发",
        lastSession: "上次转发",
        connections: "连接数",
        uptime: "运行时长",
        lastForward: "最近转发",
        geminiAuth: "Gemini 认证",
        authRefreshFailed: "刷新失败",
        appRunning: "应用运行中",
        appNotRunning: "应用未运行",
        lastSuccess: "最近成功",
        nextRefresh: "计划刷新",
        quickConfig: "管理配置",
        upstreamSection: "上游代理",
        protocolLabel: "代理协议",
        endpointLabel: "本机地址",
        localHandshake: "本机握手",
        handshakeHelp: "仅测量本机 SOCKS5 握手，不代表 Google 响应时间。",
        testNow: "测试",
        clashTun: "Clash TUN",
        tunOn: "已开启",
        tunOff: "已关闭",
        tunUnknown: "未知",
        probing: "检测中…",
        connectFailed: "连接失败",
        upstreamHint: "当前使用 Clash Party 本机回环上游；后续将在此支持多上游与自定义端口配置。",
        rulesSection: "转发规则",
        activeRuleCount: "1 条生效",
        configuredRuleCount: "1 条规则",
        targetApp: "目标应用",
        protocolPort: "协议与端口",
        dnsProxy: "DNS 代理",
        localhostBypass: "回环地址",
        sendDomain: "域名透传",
        offValue: "已关闭",
        excludedValue: "直连排除",
        rulesHint: "规则按单应用白名单隔离，后续可在此扩展更多应用与规则组。",
        automationSection: "自动化",
        followGemini: "跟随 Gemini 自动启停",
        followGeminiHelp: "仅在 Toki 运行时生效。自动启动的代理会随 Gemini 退出。",
        diagnosticsSection: "环境自检",
        recheck: "重新检查",
        checking: "检查中…",
        signatureOK: "签名正常",
        notChecked: "未检查",
        logsPrivacyNote: "仅在内存中保留最近 40 条事件，不保存聊天或令牌。",
        clearLogs: "清空",
        noLogs: "暂无记录",
        warnRestorePort: "规则仍在，请恢复 Clash 的 7890 端口。",
        warnCloseTun: "Clash TUN 已开启，请关闭虚拟网卡后再单独使用应用代理。"
    )

    public static let zhHant = ProxyCopy(
        title: "Proxy 管理",
        backToToki: "返回 Toki",
        refreshHelp: "檢查本機 SOCKS5 與認證狀態",
        tabOverview: "概覽",
        tabConfig: "設定",
        tabLogs: "日誌",
        phaseStopped: "代理已關閉",
        phaseChecking: "正在檢查環境",
        phaseEnabling: "正在載入規則",
        phaseRunning: "代理執行中",
        phaseStopping: "正在停止",
        phaseFailed: "代理未執行",
        clashUnavailable: "Clash 無法使用",
        layerSubtitle: "1 條規則  ·  SOCKS5 127.0.0.1:7890",
        switchToGemini: "切換到 Gemini",
        openGemini: "開啟 Gemini",
        startAndOpenGemini: "開啟代理並啟動 Gemini",
        managedApps: "應用代理",
        ruleScopeChip: "TCP 443",
        thisSession: "本次轉發",
        lastSession: "上次轉發",
        connections: "連線數",
        uptime: "執行時長",
        lastForward: "最近轉發",
        geminiAuth: "Gemini 認證",
        authRefreshFailed: "重新整理失敗",
        appRunning: "應用執行中",
        appNotRunning: "應用未執行",
        lastSuccess: "最近成功",
        nextRefresh: "排程更新",
        quickConfig: "管理設定",
        upstreamSection: "上游代理",
        protocolLabel: "代理協定",
        endpointLabel: "本機位址",
        localHandshake: "本機握手",
        handshakeHelp: "僅量測本機 SOCKS5 握手，不代表 Google 回應時間。",
        testNow: "測試",
        clashTun: "Clash TUN",
        tunOn: "已開啟",
        tunOff: "已關閉",
        tunUnknown: "未知",
        probing: "檢測中…",
        connectFailed: "連線失敗",
        upstreamHint: "目前使用 Clash Party 本機回環上游；後續將支援多上游與自訂連接埠設定。",
        rulesSection: "轉發規則",
        activeRuleCount: "1 條生效",
        configuredRuleCount: "1 條規則",
        targetApp: "目標應用",
        protocolPort: "協定與連接埠",
        dnsProxy: "DNS 代理",
        localhostBypass: "回環位址",
        sendDomain: "網域透傳",
        offValue: "已關閉",
        excludedValue: "直連排除",
        rulesHint: "規則依單一應用白名單隔離，後續可在此擴充更多應用與規則組。",
        automationSection: "自動化",
        followGemini: "跟隨 Gemini 自動啟停",
        followGeminiHelp: "僅在 Toki 執行時生效。自動啟動的代理會隨 Gemini 結束。",
        diagnosticsSection: "環境檢查",
        recheck: "重新檢查",
        checking: "檢查中…",
        signatureOK: "簽章正常",
        notChecked: "未檢查",
        logsPrivacyNote: "僅在記憶體中保留最近 40 筆事件，不儲存聊天或權杖。",
        clearLogs: "清空",
        noLogs: "暫無記錄",
        warnRestorePort: "規則仍在，請恢復 Clash 的 7890 連接埠。",
        warnCloseTun: "Clash TUN 已開啟，請關閉虛擬網卡後再單獨使用應用代理。"
    )

    public static let en = ProxyCopy(
        title: "Proxy Manager",
        backToToki: "Back to Toki",
        refreshHelp: "Check local SOCKS5 and auth status",
        tabOverview: "Overview",
        tabConfig: "Config",
        tabLogs: "Logs",
        phaseStopped: "Proxy Off",
        phaseChecking: "Checking Environment",
        phaseEnabling: "Applying Rules",
        phaseRunning: "Proxy Active",
        phaseStopping: "Stopping",
        phaseFailed: "Proxy Stopped",
        clashUnavailable: "Clash Unavailable",
        layerSubtitle: "1 rule  ·  SOCKS5 127.0.0.1:7890",
        switchToGemini: "Switch to Gemini",
        openGemini: "Open Gemini",
        startAndOpenGemini: "Enable Proxy & Open Gemini",
        managedApps: "Managed Apps",
        ruleScopeChip: "TCP 443",
        thisSession: "Current Session",
        lastSession: "Last Session",
        connections: "Connections",
        uptime: "Uptime",
        lastForward: "Last Forward",
        geminiAuth: "Gemini Auth",
        authRefreshFailed: "Refresh failed",
        appRunning: "App running",
        appNotRunning: "App closed",
        lastSuccess: "Last Success",
        nextRefresh: "Next Refresh",
        quickConfig: "Configure",
        upstreamSection: "Upstream Gateway",
        protocolLabel: "Protocol",
        endpointLabel: "Endpoint",
        localHandshake: "Local Handshake",
        handshakeHelp: "Measures local SOCKS5 handshake only, not Google latency.",
        testNow: "Test",
        clashTun: "Clash TUN",
        tunOn: "Enabled",
        tunOff: "Disabled",
        tunUnknown: "Unknown",
        probing: "Testing…",
        connectFailed: "Failed",
        upstreamHint: "Uses Clash Party local loopback upstream. Custom endpoints and presets will live here.",
        rulesSection: "Forwarding Rules",
        activeRuleCount: "1 active",
        configuredRuleCount: "1 rule",
        targetApp: "Target App",
        protocolPort: "Protocol & Port",
        dnsProxy: "DNS Proxy",
        localhostBypass: "Localhost",
        sendDomain: "Send Hostname",
        offValue: "Off",
        excludedValue: "Excluded",
        rulesHint: "Scoped to an explicit app allowlist; additional app profiles can be managed here later.",
        automationSection: "Automation",
        followGemini: "Auto-toggle with Gemini",
        followGeminiHelp: "Active while Toki runs. Auto-started proxy stops when Gemini quits.",
        diagnosticsSection: "Environment Check",
        recheck: "Re-check",
        checking: "Checking…",
        signatureOK: "Verified",
        notChecked: "Not checked",
        logsPrivacyNote: "Keeps the latest 40 events in memory only. No chat content or tokens stored.",
        clearLogs: "Clear",
        noLogs: "No events yet",
        warnRestorePort: "Rule is still active. Restore Clash on port 7890.",
        warnCloseTun: "Clash TUN is enabled. Turn off TUN before using per-app proxy."
    )

    public static let ja = ProxyCopy(
        title: "プロキシ管理",
        backToToki: "Toki に戻る",
        refreshHelp: "ローカル SOCKS5 と認証状態を確認",
        tabOverview: "概要",
        tabConfig: "設定",
        tabLogs: "ログ",
        phaseStopped: "プロキシ停止",
        phaseChecking: "環境を確認中",
        phaseEnabling: "ルールを適用中",
        phaseRunning: "プロキシ稼働中",
        phaseStopping: "停止中",
        phaseFailed: "プロキシ未稼働",
        clashUnavailable: "Clash 未接続",
        layerSubtitle: "1 ルール  ·  SOCKS5 127.0.0.1:7890",
        switchToGemini: "Gemini に切替",
        openGemini: "Gemini を開く",
        startAndOpenGemini: "プロキシを有効にして Gemini を開く",
        managedApps: "対象アプリ",
        ruleScopeChip: "TCP 443",
        thisSession: "今回の転送",
        lastSession: "前回の転送",
        connections: "接続数",
        uptime: "稼働時間",
        lastForward: "最終転送",
        geminiAuth: "Gemini 認証",
        authRefreshFailed: "更新失敗",
        appRunning: "起動中",
        appNotRunning: "未起動",
        lastSuccess: "前回成功",
        nextRefresh: "次回予定",
        quickConfig: "設定を開く",
        upstreamSection: "上流プロキシ",
        protocolLabel: "プロトコル",
        endpointLabel: "アドレス",
        localHandshake: "ローカル接続",
        handshakeHelp: "ローカル SOCKS5 のハンドシェイクのみを計測します。",
        testNow: "テスト",
        clashTun: "Clash TUN",
        tunOn: "有効",
        tunOff: "無効",
        tunUnknown: "不明",
        probing: "確認中…",
        connectFailed: "失敗",
        upstreamHint: "現在は Clash Party のローカル上流を使用します。今後の拡張設定はここに集約されます。",
        rulesSection: "転送ルール",
        activeRuleCount: "1 件有効",
        configuredRuleCount: "1 件設定",
        targetApp: "対象アプリ",
        protocolPort: "プロトコル / ポート",
        dnsProxy: "DNS プロキシ",
        localhostBypass: "ローカルホスト",
        sendDomain: "ドメイン送信",
        offValue: "オフ",
        excludedValue: "除外",
        rulesHint: "アプリ単位の許可リストで分離されています。将来的に複数アプリへ拡張可能です。",
        automationSection: "自動化",
        followGemini: "Gemini に連動して自動切替",
        followGeminiHelp: "Toki 起動中のみ有効。自動起動したプロキシは Gemini 終了時に停止します。",
        diagnosticsSection: "環境診断",
        recheck: "再確認",
        checking: "確認中…",
        signatureOK: "署名OK",
        notChecked: "未確認",
        logsPrivacyNote: "直近 40 件のみメモリに保持します。会話やトークンは保存しません。",
        clearLogs: "クリア",
        noLogs: "イベントなし",
        warnRestorePort: "ルールは有効です。Clash の 7890 ポートを確認してください。",
        warnCloseTun: "Clash TUN が有効です。アプリ別プロキシの前に TUN をオフにしてください。"
    )

    public static let ko = ProxyCopy(
        title: "프록시 관리",
        backToToki: "Toki로 돌아가기",
        refreshHelp: "로컬 SOCKS5 및 인증 상태 확인",
        tabOverview: "개요",
        tabConfig: "설정",
        tabLogs: "로그",
        phaseStopped: "프록시 꺼짐",
        phaseChecking: "환경 확인 중",
        phaseEnabling: "규칙 적용 중",
        phaseRunning: "프록시 실행 중",
        phaseStopping: "중지 중",
        phaseFailed: "프록시 미실행",
        clashUnavailable: "Clash 연결 불가",
        layerSubtitle: "1개 규칙  ·  SOCKS5 127.0.0.1:7890",
        switchToGemini: "Gemini로 전환",
        openGemini: "Gemini 열기",
        startAndOpenGemini: "프록시 켜고 Gemini 열기",
        managedApps: "관리 대상 앱",
        ruleScopeChip: "TCP 443",
        thisSession: "현재 세션",
        lastSession: "이전 세션",
        connections: "연결 수",
        uptime: "가동 시간",
        lastForward: "최근 전달",
        geminiAuth: "Gemini 인증",
        authRefreshFailed: "갱신 실패",
        appRunning: "실행 중",
        appNotRunning: "미실행",
        lastSuccess: "최근 성공",
        nextRefresh: "예정 갱신",
        quickConfig: "설정 관리",
        upstreamSection: "업스트림 프록시",
        protocolLabel: "프로토콜",
        endpointLabel: "주소",
        localHandshake: "로컬 핸드셰이크",
        handshakeHelp: "로컬 SOCKS5 핸드셰이크만 측정하며 Google 지연 시간이 아닙니다.",
        testNow: "테스트",
        clashTun: "Clash TUN",
        tunOn: "켜짐",
        tunOff: "꺼짐",
        tunUnknown: "알 수 없음",
        probing: "확인 중…",
        connectFailed: "실패",
        upstreamHint: "현재 Clash Party 로컬 업스트림을 사용합니다. 추후 다중 업스트림과 포트 설정이 확장됩니다.",
        rulesSection: "전달 규칙",
        activeRuleCount: "1개 활성",
        configuredRuleCount: "1개 규칙",
        targetApp: "대상 앱",
        protocolPort: "프로토콜 / 포트",
        dnsProxy: "DNS 프록시",
        localhostBypass: "로컬호스트",
        sendDomain: "도메인 전달",
        offValue: "꺼짐",
        excludedValue: "제외",
        rulesHint: "단일 앱 허용 목록으로 격리되어 있으며 추후 추가 앱 규칙을 확장할 수 있습니다.",
        automationSection: "자동화",
        followGemini: "Gemini와 함께 자동 켜기/끄기",
        followGeminiHelp: "Toki 실행 중에만 적용됩니다. 자동 시작된 프록시는 Gemini 종료 시 멈춥니다.",
        diagnosticsSection: "환경 진단",
        recheck: "다시 확인",
        checking: "확인 중…",
        signatureOK: "서명 정상",
        notChecked: "미확인",
        logsPrivacyNote: "최근 40개 이벤트만 메모리에 보관하며 대화나 토큰은 저장하지 않습니다.",
        clearLogs: "지우기",
        noLogs: "기록 없음",
        warnRestorePort: "규칙은 유지 중입니다. Clash 7890 포트를 복구하세요.",
        warnCloseTun: "Clash TUN이 켜져 있습니다. 앱 프록시 사용 전 TUN을 꺼 주세요."
    )
}
