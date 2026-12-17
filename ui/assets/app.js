// Toki menu bar. Overview and Insights share a snapshot and selected range.

const TOKEN_METRICS = [
  { value: "today_tokens", label: "Today (tokens)" },
  { value: "seven_day_tokens", label: "7 days (tokens)" },
  { value: "all_time_tokens", label: "All time (tokens)" },
  { value: "today_cost", label: "Today (cost)" },
  { value: "seven_day_cost", label: "7 days (cost)" },
];

const PLAN_PROVIDERS = [
  { value: "auto", label: "Auto (most constrained)" },
  { value: "claude_code", label: "Claude Code" },
  { value: "claude_code_api", label: "Claude Code (API)" },
  { value: "codex", label: "Codex" },
  { value: "grok", label: "Grok" },
  { value: "antigravity", label: "AntiGravity" },
  { value: "cursor", label: "Cursor" },
  { value: "kimi_code", label: "Kimi Code" },
];

const REAL_PLAN_PROVIDERS = [
  { value: "claude_code", label: "Claude Code", hintKey: "providerHint.claude_code" },
  { value: "claude_code_api", label: "Claude Code (API)", hintKey: "providerHint.claude_code_api" },
  { value: "codex", label: "Codex", hintKey: "providerHint.codex" },
  { value: "grok", label: "Grok", hintKey: "providerHint.grok" },
  { value: "antigravity", label: "AntiGravity", hintKey: "providerHint.antigravity" },
  { value: "cursor", label: "Cursor", hintKey: "providerHint.cursor" },
  { value: "kimi_code", label: "Kimi Code", hintKey: "providerHint.kimi_code" },
];

const PLAN_QUOTAS_BY_PROVIDER = {
  auto: [
    { value: "auto", label: "Auto" },
    { value: "seven_day", label: "7d window" },
    { value: "combined", label: "Combined" },
    { value: "grok_monthly", label: "Monthly credits" },
    { value: "grok_on_demand", label: "On-demand" },
  ],
  claude_code: [
    { value: "auto", label: "Auto" },
    { value: "five_hour", label: "5h window" },
    { value: "seven_day", label: "7d window" },
  ],
  claude_code_api: [
    { value: "auto", label: "Auto" },
  ],
  codex: [
    { value: "auto", label: "Auto" },
    { value: "five_hour", label: "5h window" },
    { value: "seven_day", label: "7d window" },
  ],
  grok: [
    { value: "auto", label: "Auto" },
    { value: "grok_monthly", label: "Monthly credits" },
    { value: "grok_on_demand", label: "On-demand" },
  ],
  antigravity: [
    { value: "auto", label: "Auto" },
    { value: "combined", label: "Combined" },
    { value: "gemini_pro", label: "Pro" },
    { value: "gemini_flash", label: "Flash" },
  ],
  cursor: [
    { value: "auto", label: "Auto" },
    { value: "cursor_auto_composer", label: "Auto + Composer" },
    { value: "cursor_api_usage", label: "API Usage" },
  ],
  kimi_code: [
    { value: "auto", label: "Auto" },
    { value: "five_hour", label: "5h window" },
    { value: "seven_day", label: "7d window" },
  ],
};

const DEFAULT_STATUS_ICON_HEAT_COLOR_SCALE = Object.freeze({
  low: "#34C759",
  medium: "#FFCC00",
  high: "#FF3B30",
});

const STATUS_BAR_MODES = [
  { value: "token", title: "Token usage", detail: "Shows selected Toki usage metrics." },
  { value: "plan", title: "Multi-provider", detail: "Select up to three quota indicators." },
  { value: "combined", title: "Token + subscription", detail: "Shows Toki usage metrics and subscription quotas together." },
  { value: "tpm", title: "Live TPM", detail: "Shows the same live token rate used by icon motion." },
  { value: "tps", title: "Live TPS", detail: "Shows the trailing three-minute output-token rate." },
  { value: "alerts", title: "Alert count", detail: "Shows warning and critical quota count." },
  { value: "icon_only", title: "Icon only", detail: "Shows only the tray icon." },
];

const VISUAL_DESIGNS = [
  { value: "default", labelKey: "visualTheme.default" },
  { value: "legacy", labelKey: "visualTheme.legacy" },
];

const VISUAL_THEMES = [
  {
    value: "default",
    label: "Default",
    detail: "Toki's default analytics look.",
    swatch: { bg: "#171d26", accent: "#45d9b7", soft: "#f6ad66", bgLight: "#ffffff", accentLight: "#007e70", softLight: "#f2a452" },
  },
  {
    value: "cobalt",
    label: "Cobalt",
    detail: "Crisp oceanic blue for focused telemetry.",
    swatch: { bg: "#111827", accent: "#5ea2ff", soft: "#38d9c8", bgLight: "#ffffff", accentLight: "#1d5fd6", softLight: "#0e8ca3" },
  },
  {
    value: "amber",
    label: "Amber",
    detail: "Warm espresso dark and sunlit ivory paper.",
    swatch: { bg: "#1b1815", accent: "#f0a94f", soft: "#e07b5f", bgLight: "#fdfaf4", accentLight: "#b85c10", softLight: "#c45141" },
  },
  {
    value: "iris",
    label: "Iris",
    detail: "Calm twilight indigo with soft electric violet.",
    swatch: { bg: "#171525", accent: "#a78bfa", soft: "#f08cc8", bgLight: "#fcfbff", accentLight: "#6342c9", softLight: "#bf4690" },
  },
  {
    value: "rose",
    label: "Rose",
    detail: "Velvety charcoal and blush coral accents.",
    swatch: { bg: "#1d161b", accent: "#fb7185", soft: "#f5b076", bgLight: "#fffbfc", accentLight: "#be2d52", softLight: "#d97736" },
  },
  {
    value: "forest",
    label: "Forest",
    detail: "Organic pine slate and fresh botanical sage.",
    swatch: { bg: "#131c18", accent: "#6dd487", soft: "#d7c167", bgLight: "#fbfdfb", accentLight: "#1f6e43", softLight: "#9b7e1e" },
  },
  {
    value: "nord",
    label: "Frost",
    detail: "Nordic polar slate and glacier cyan.",
    swatch: { bg: "#232934", accent: "#88c0d0", soft: "#81a1c1", bgLight: "#f8fafc", accentLight: "#2b6b88", softLight: "#4e6fae" },
  },
  {
    value: "graphite",
    label: "Graphite",
    detail: "Quiet monochrome carbon and Swiss paper.",
    swatch: { bg: "#161618", accent: "#d4d4d8", soft: "#8e8e98", bgLight: "#ffffff", accentLight: "#27272a", softLight: "#63636e" },
  },
];

const MENUBAR_LANGUAGES = [
  { value: "en", label: "English" },
  { value: "zh", label: "中文" },
  { value: "zh-hant", label: "繁體中文" },
  { value: "ja", label: "日本語" },
  { value: "ko", label: "한국어" },
  { value: "es", label: "Español" },
  { value: "fr", label: "Français" },
  { value: "de", label: "Deutsch" },
  { value: "pt", label: "Português" },
  { value: "ru", label: "Русский" },
  { value: "it", label: "Italiano" },
];

const MENUBAR_LOCALES = {
  en: "en-US",
  zh: "zh-CN",
  "zh-hant": "zh-TW",
  ja: "ja-JP",
  ko: "ko-KR",
  es: "es-ES",
  fr: "fr-FR",
  de: "de-DE",
  pt: "pt-PT",
  ru: "ru-RU",
  it: "it-IT",
};

const DASHBOARD_PERIODS = [
  { value: "day", label: "Day" },
  { value: "week", label: "Week" },
  { value: "month", label: "Month" },
  { value: "all", label: "All" },
];

const MIN_REFRESH_SECONDS = 30;
const MAX_REFRESH_SECONDS = 86400;
const ICON_ANIMATION_POINT_COUNT = 5;
const ICON_ANIMATION_MIN_TPM = 50;
const ICON_ANIMATION_MAX_TPM = 10_000_000;
const ICON_ANIMATION_MIN_TPM_GAP = 100;
const ICON_ANIMATION_MIN_FPS = 1.5;
const ICON_ANIMATION_MAX_FPS = 24;
const ICON_ANIMATION_TPM_TICKS = Object.freeze([50, 1_000, 100_000, 1_000_000, 10_000_000]);
const DEFAULT_ICON_ANIMATION_CURVE = Object.freeze(Array.from(
  { length: ICON_ANIMATION_POINT_COUNT },
  (_, index) => {
    const u = index / (ICON_ANIMATION_POINT_COUNT - 1);
    const tpm = Math.round(ICON_ANIMATION_MIN_TPM
      * Math.exp(u * Math.log(ICON_ANIMATION_MAX_TPM / ICON_ANIMATION_MIN_TPM)));
    const fps = ICON_ANIMATION_MIN_FPS
      + (ICON_ANIMATION_MAX_FPS - ICON_ANIMATION_MIN_FPS)
        * ((Math.exp(u) - 1) / (Math.E - 1));
    return Object.freeze({
      tpm,
      fps: Math.round(fps * 100) / 100,
    });
  },
));

const HEATMAP_ROLLING_OPTIONS = [
  { value: "rolling-30", label: "1M", days: 30 },
  { value: "rolling-90", label: "3M", days: 90 },
  { value: "rolling-180", label: "6M", days: 180 },
  { value: "rolling", label: "1Y", days: 365 },
];

const I18N = {
  en: {
    "document.title": "Toki Menu Bar",
    "action.settings": "Settings",
    "action.refresh": "Report local usage and refresh",
    "action.screenshot": "Copy full screenshot",
    "action.daily": "Run daily routine",
    "action.dailyRunning": "Daily routine is still running",
    "action.refreshBlocked": "Report is still running",
    "action.close": "Close",
    "header.loading": "loading…",
    "header.chat.one": "{count} chat",
    "header.chat.other": "{count} chats",
    "header.messages": "{count} msgs",
    "header.tokens": "{count} tokens",
    "header.plan.one": "{count} plan",
    "header.plan.other": "{count} plans",
    "header.companion": "menu bar companion",
    "status.noPlans": "no plans",
    "status.quota": "{percent}% quota",
    "status.allGood": "all good",
    "status.detectedNoQuota": "Subscription detected; quota usage is not available yet",
    "status.highestQuota": "Highest active plan quota usage: {percent}%",
    "status.ready": "ready",
    "status.notConfigured": "not configured",
    "status.notRunning": "not running",
    "status.apiKeyMode": "API key mode",
    "status.error": "error",
    "status.beta": "beta",
    "tokens.signIn": "Token usage appears after the first local scan.",
    "tokens.loading": "Loading token usage…",
    "tokens.today": "Today",
    "tokens.sevenDays": "7 days",
    "tokens.month": "Month",
    "tokens.allTime": "All time",
    "tokens.unavailable": "Toki token usage unavailable",
    "tokens.todayLabel": "Today tokens",
    "tokens.sevenDaysLabel": "7 days tokens",
    "tokens.usage": "Toki token usage",
    "topModel.unavailable": "Top model unavailable",
    "topModel.label": "Top model",
    "provider.none": "No plan providers detected yet.",
    "provider.hiddenToast": "{provider} hidden. Use Settings to show it again.",
    "provider.otherTools": "Other tools",
    "provider.otherToolsTitle": "Today's tokens from tools without a dedicated card",
    "source.chatgpt": "via ChatGPT",
    "source.claudeApi": "via Claude API",
    "heatmap.title": "Daily Activity",
    "heatmap.aria": "Daily usage heatmap",
    "heatmap.rangeAria": "Heatmap time range",
    "heatmap.yearAria": "Heatmap calendar year",
    "heatmap.yearPlaceholder": "Year",
    "heatmap.activeDays": "{count} active days",
    "heatmap.noUsage": "No usage yet",
    "heatmap.noCalls": "No calls",
    "heatmap.stale": "stale",
    "heatmap.cached": "cached",
    "heatmap.less": "Less",
    "heatmap.more": "More",
    "heatmap.tokens": "{value} tokens",
    "heatmap.model": "model {model}",
    "heatmap.unknownDate": "Unknown date",
    "heatmap.empty": "Daily profile data is not available yet.",
    "errors.title": "Needs attention",
    "cold.subtitle": "snapshot unavailable",
    "cold.retry": "Retry",
    "cold.title": "Couldn't load snapshot",
    "snapshot.staleRefreshFailed": "snapshot stale - refresh failed",
    "snapshot.refreshFailedCached": "refresh failed - showing cached usage",
    "snapshot.reportRunningCached": "report still running - showing cached usage",
    "footer.snapshot": "snapshot {age}",
    "tokens.cached": "Cached",
    "tokens.new": "New",
    "tokens.tps": "TPS",
    "tokens.cachedPercent": "{percent}% cached",
    "tokens.total": "TOTAL TOKENS",
    "tokens.estimatedCost": "Est. cost",
    "liveRate.noData": "No live token rate data yet",
    "liveRate.stale": "Live token rate is stale",
    "liveRate.unavailable": "Live token rate is unavailable",
    "dashboard.usageRange": "Usage range",
    "period.day": "Day",
    "period.week": "Week",
    "period.month": "Month",
    "period.all": "All",
    "breakdown.more": "+{count} more",
    "breakdown.showLess": "show less",
    "breakdown.noData": "No data",
    "breakdown.tokensByModel": "TOKENS BY MODEL",
    "breakdown.costByModel": "COST BY MODEL",
    "breakdown.mcpCalls": "MCP CALLS",
    "breakdown.mcpSessions": "MCP SESSIONS",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "SOURCE SESSIONS",
    "breakdown.sourceTokens": "SOURCE TOKENS",
    "breakdown.skillCalls": "SKILL CALLS",
    "breakdown.skillTokens": "SKILL TOKENS",
    "breakdown.server.one": "1 server",
    "breakdown.server.other": "{count} servers",
    "breakdown.source.one": "1 source",
    "breakdown.source.other": "{count} sources",
    "breakdown.skill.one": "1 skill",
    "breakdown.skill.other": "{count} skills",
    "cost.unpriced.one": "1 model without pricing data (cost not counted):",
    "cost.unpriced.other": "{count} models without pricing data (cost not counted):",
    "stats.requests": "REQUESTS",
    "stats.costTrend": "COST TREND",
    "stats.sessions.one": "1 session",
    "stats.sessions.other": "{count} sessions",
    "stats.allTime": "all time",
    "stats.lastRange": "last {range}",
    "quotaSemantics.used": "USED",
    "quotaSemantics.remaining": "REMAINING",
    "quotaSemantics.title": "Provider quota values show {value}",
    "time.justNow": "just now",
    "time.minutesAgo": "{count}m ago",
    "time.hoursAgo": "{count}h ago",
    "time.minutesOld": "{count}m old",
    "time.hoursOld": "{count}h old",
    "time.daysOld": "{count}d old",
    "meter.resettingNow": "Resetting now",
    "meter.resetsIn": "Resets in {age}",
    "settings.title": "Settings",
    "settings.back": "Back",
    "settings.saving": "Saving…",
    "settings.saved": "Saved",
    "settings.saveFailed": "Save failed",
    "settings.saveFailedToast": "Settings save failed - changes were not saved",
    "settings.statusBar": "Status Bar",
    "settings.statusBarDisplay": "Status Bar Display",
    "settings.titleMode": "Title mode",
    "settings.widthMode": "Width mode",
    "settings.token": "Token",
    "settings.plan": "Plan",
    "settings.combined": "Both",
    "settings.short": "Short",
    "settings.long": "Long",
    "settings.current": "Current",
    "settings.preview": "Preview",
    "settings.appearance": "Appearance",
    "settings.appearanceTheme": "Appearance theme",
    "settings.visualDesign": "Frontend style",
    "settings.visualTheme": "Visual theme",
    "settings.iconHeatEnabled": "Color icon by quota",
    "settings.iconHeatEnabledHelp": "Off keeps the icon monochrome.",
    "settings.iconHeatQuota": "Icon heat quota",
    "settings.iconHeatAuto": "Auto - first subscription's first quota",
    "settings.iconHeatColorMode": "Color scale",
    "settings.iconHeatColorModeTheme": "Built-in default",
    "settings.iconHeatColorModeCustom": "Custom",
    "settings.iconHeatColorLow": "0% used",
    "settings.iconHeatColorMedium": "50% used",
    "settings.iconHeatColorHigh": "100% used",
    "settings.iconHeatHelp": "Default blends green, yellow, and red; Custom uses your three saved colors.",
    "settings.iconHeatUnavailable": "{selection} (unavailable; using Auto)",
    "settings.iconAnimationEnabled": "Animate icon while working",
    "settings.iconAnimationEnabledHelp": "The icon pulses while tokens are being used, and pulses faster the higher the live token rate. Turn off to keep the icon static.",
    "settings.language": "Language",
    "settings.theme.system": "System",
    "settings.theme.light": "Light",
    "settings.theme.dark": "Dark",
    "settings.dailyHeatmap": "Daily heatmap",
    "settings.dailyHeatmapHelp": "Show daily usage on Home.",
    "settings.iconMotion": "Status Icon Motion",
    "settings.iconShake": "Shake with live TPM",
    "settings.iconShakeHelp": "Speed follows live TPM.",
    "settings.speedCurve": "TPM → FPS curve",
    "settings.speedCurveHelp": "Adjust five points.",
    "settings.resetCurve": "Reset curve",
    "settings.previewCurve": "Preview curve",
    "settings.stopPreview": "Stop preview",
    "settings.previewCurveHelp": "12-second preview; settings unchanged.",
    "settings.previewUnavailable": "Could not start animation preview",
    "settings.curvePointAria": "Curve point {index}: {tpm} TPM, {fps} FPS",
    "settings.keepOnDesktop": "Keep on desktop",
    "settings.keepOnDesktopHelp": "Keep the panel on your desktop.",
    "settings.providerQuota": "Provider Quota",
    "settings.quotaSemanticsHelp": "Choose whether provider quota cards show remaining allowance or used allowance.",
    "settings.integrations": "Integrations",
    "settings.data": "Data",
    "settings.snapshotRefresh": "Snapshot refresh (sec)",
    "settings.warningPercent": "Used warning (%)",
    "settings.criticalPercent": "Used critical (%)",
    "settings.thresholdHelp": "Alert colors are always based on used quota, even when quota values show REMAINING.",
    "settings.claudeApiMode": "Claude API mode",
    "settings.off": "Off",
    "settings.envToken": "Env token",
    "settings.envModeHelp": "Reads DECADE_CLAUDE_OAUTH_TOKEN.",
    "settings.antigravityBaseUrl": "AntiGravity base URL",
    "settings.antigravityCsrf": "AntiGravity CSRF",
    "settings.activeToken": "active token",
    "settings.manualToken": "manual token",
    "settings.clearAntigravityCsrf": "Clear AntiGravity CSRF",
    "settings.antigravityManualHelp": "Use a local loopback URL.",
    "settings.antigravityDiscovery": "AntiGravity local discovery",
    "settings.antigravityDiscoveryHelp": "Find local quota services automatically.",
    "settings.openDiagnostics": "Open diagnostics",
    "settings.launchAtLogin": "Launch at login",
    "settings.launchAtLoginHelp": "Start Toki when you log in.",
    "settings.launchInstalled": "Launch at login installed. Run ",
    "settings.launchInstalledSuffix": " to remove.",
    "settings.launchMissing": "Launch at login not installed. Run ",
    "settings.launchMissingSuffix": " in a terminal.",
    "settings.providerOrder": "Provider Order",
    "settings.providerOrderHelp": "Use arrows to reorder. You may turn every provider off.",
    "settings.dragToReorder": "Drag to reorder",
    "settings.dragProvider": "Drag {provider} to reorder",
    "settings.moveUp": "Move up",
    "settings.moveDown": "Move down",
    "settings.showProvider": "Show provider",
    "settings.keepOneProvider": "All providers may be hidden",
    "settings.show": "Show",
    "settings.displayValue": "Display value",
    "settings.remaining": "Remaining",
    "settings.used": "Used",
    "settings.planTitleShowProvider": "Show provider name",
    "settings.planTitleShowProviderHelp": "Prefix the menu bar percentage with the provider name.",
    "settings.quotaValue": "Quota value",
    "provider.auto": "Auto",
    "provider.claude_code": "Claude Code",
    "provider.claude_code_api": "Claude Code (API)",
    "provider.codex": "Codex",
    "provider.grok": "Grok",
    "provider.antigravity": "AntiGravity",
    "provider.cursor": "Cursor",
    "provider.kimi_code": "Kimi Code",
    "providerHint.claude_code": "Claude statusline",
    "providerHint.claude_code_api": "Third-party Claude API",
    "providerHint.codex": "ChatGPT subscription",
    "providerHint.grok": "Grok Build",
    "providerHint.antigravity": "Hidden by default",
    "providerHint.cursor": "Hidden by default",
    "providerHint.kimi_code": "Hidden by default",
    "quota.auto": "Auto",
    "quota.five_hour": "5h",
    "quota.seven_day": "7d",
    "quota.combined": "Combined",
    "quota.gemini_pro": "Pro",
    "quota.gemini_flash": "Flash",
    "quota.cursor_auto_composer": "Auto + Composer",
    "quota.cursor_api_usage": "API Usage",
    "settings.bestAvailable": "best available",
    "settings.selectMetrics": "Select metrics ({count}/{max})",
    "settings.metricsHelp": "One metric uses short mode. Two or three metrics use long mode.",
    "settings.selectQuotas": "Select quotas ({count}/{max})",
    "settings.quotasHelp": "Short shows the weekly quota. Long can show up to three indicators.",
    "settings.hotkey": "Popover shortcut",
    "settings.hotkeyEnabled": "Open with shortcut",
    "settings.hotkeyEnabledHelp": "Toggle the menu bar popover from anywhere on macOS.",
    "settings.hotkeyInput": "Shortcut",
    "settings.alerts": "{count} alerts",
    "settings.iconOnly": "icon only",
    "settings.alertDetail": "Shows {preview}.",
    "statusMode.token.title": "Token usage",
    "statusMode.token.detail": "Shows selected Toki usage metrics.",
    "statusMode.plan.title": "Multi-provider",
    "statusMode.plan.detail": "Select up to three quota indicators.",
    "statusMode.combined.title": "Token + subscription",
    "statusMode.combined.detail": "Show token usage and subscription quota at the same time.",
    "statusMode.tpm.title": "Live TPM",
    "statusMode.tpm.detail": "Shows the same live token rate used by icon motion.",
    "statusMode.tps.title": "Live TPS",
    "statusMode.tps.detail": "Shows the trailing three-minute output-token rate.",
    "statusMode.alerts.title": "Alert count",
    "statusMode.alerts.detail": "Shows warning and critical quota count.",
    "statusMode.icon_only.title": "Icon only",
    "statusMode.icon_only.detail": "Shows only the tray icon.",
    "toast.testSnapshot": "Test snapshot refreshed",
    "toast.reportRunning": "Report is still running; cached snapshot is shown.",
    "toast.reportFailed": "Local usage report failed; refreshed snapshot is shown.",
    "toast.usageReported": "Usage reported - updating snapshot",
    "toast.refreshFailed": "Refresh failed - cached snapshot is shown.",
    "toast.screenshotCopied": "Screenshot copied to clipboard",
    "toast.screenshotFailed": "Screenshot copy failed",
    "toast.screenshotUnavailable": "Screenshot is only available in the menu bar app.",
    "toast.dailyDone": "Daily routine cleared — +{count} tickets",
    "toast.dailyDoneNoTickets": "Daily routine cleared",
    "toast.dailyRunning": "Daily routine is still running; tap again in a moment",
    "toast.dailyFailed": "Daily routine failed: {message}",
    "context.hideProvider": "Hide provider",
    "context.reportRefresh": "Report & refresh",
    "context.quit": "Quit",
    "metric.today_tokens": "Today (tokens)",
    "metric.seven_day_tokens": "7 days (tokens)",
    "metric.all_time_tokens": "All time (tokens)",
    "metric.today_cost": "Today (cost)",
    "metric.seven_day_cost": "7 days (cost)",
    "settings.proxy": "Proxy Layer",
    "settings.proxyTitle": "Proxy Management",
    "settings.proxyHelp": "Rules, upstream gateway, diagnostics & logs",
    "proxy.state.0": "Off",
    "proxy.state.1": "On",
    "proxy.state.2": "Busy",
    "proxy.state.3": "Error",
    "proxy.state.4": "Offline",
    "visualTheme.default": "Default",
    "visualTheme.cobalt": "Cobalt",
    "visualTheme.amber": "Amber",
    "visualTheme.iris": "Iris",
    "visualTheme.rose": "Rose",
    "visualTheme.forest": "Forest",
    "visualTheme.nord": "Frost",
    "visualTheme.graphite": "Graphite",
    "visualTheme.legacy": "Legacy",
  },
  zh: {
    "document.title": "Toki 菜单栏",
    "action.settings": "设置",
    "action.refresh": "上报本地用量并刷新",
    "action.screenshot": "复制完整截图",
    "action.daily": "一键清日常",
    "action.dailyRunning": "清日常仍在执行中",
    "action.refreshBlocked": "上报仍在进行中",
    "action.close": "关闭",
    "header.loading": "加载中…",
    "header.chat.one": "{count} 次聊天",
    "header.chat.other": "{count} 次聊天",
    "header.messages": "{count} 条消息",
    "header.tokens": "{count} tokens",
    "header.plan.one": "{count} 个方案",
    "header.plan.other": "{count} 个方案",
    "header.companion": "菜单栏助手",
    "status.noPlans": "暂无方案",
    "status.quota": "{percent}% 额度",
    "status.allGood": "状态良好",
    "status.detectedNoQuota": "已检测到订阅，额度用量暂不可用",
    "status.highestQuota": "当前最高订阅额度用量：{percent}%",
    "status.ready": "就绪",
    "status.notConfigured": "未配置",
    "status.notRunning": "未运行",
    "status.apiKeyMode": "API Key 模式",
    "status.error": "错误",
    "status.beta": "beta",
    "tokens.signIn": "首次本地扫描完成后显示 token 用量。",
    "tokens.loading": "正在加载 token 用量…",
    "tokens.today": "今日",
    "tokens.sevenDays": "7 天",
    "tokens.month": "本月",
    "tokens.allTime": "全部",
    "tokens.unavailable": "Toki token 用量暂不可用",
    "tokens.todayLabel": "今日 tokens",
    "tokens.sevenDaysLabel": "7 天 tokens",
    "tokens.usage": "Toki token 用量",
    "topModel.unavailable": "暂无 Top model",
    "topModel.label": "Top model",
    "provider.none": "暂未检测到订阅提供方。",
    "provider.hiddenToast": "已隐藏 {provider}。可在设置中重新显示。",
    "provider.otherTools": "其他工具",
    "provider.otherToolsTitle": "今日来自未展示卡片的工具 token 数",
    "source.chatgpt": "来自 ChatGPT",
    "source.claudeApi": "来自 Claude API",
    "heatmap.title": "每日活动",
    "heatmap.aria": "每日用量热力图",
    "heatmap.rangeAria": "热力图时间范围",
    "heatmap.yearAria": "热力图日历年份",
    "heatmap.yearPlaceholder": "年份",
    "heatmap.activeDays": "{count} 个活跃日",
    "heatmap.noUsage": "暂无用量",
    "heatmap.noCalls": "暂无调用",
    "heatmap.stale": "已过期",
    "heatmap.cached": "缓存",
    "heatmap.less": "少",
    "heatmap.more": "多",
    "heatmap.tokens": "{value} tokens",
    "heatmap.model": "模型 {model}",
    "heatmap.unknownDate": "未知日期",
    "heatmap.empty": "每日画像数据暂不可用。",
    "errors.title": "需要注意",
    "cold.subtitle": "快照不可用",
    "cold.retry": "重试",
    "cold.title": "无法加载快照",
    "snapshot.staleRefreshFailed": "快照已过期，刷新失败",
    "snapshot.refreshFailedCached": "刷新失败，显示缓存用量",
    "snapshot.reportRunningCached": "上报仍在进行中，显示缓存用量",
    "footer.snapshot": "快照 {age}",
    "tokens.cached": "Cached",
    "tokens.new": "New",
    "tokens.cachedPercent": "{percent}% cached",
    "tokens.total": "TOTAL TOKENS",
    "tokens.estimatedCost": "估算费用",
    "dashboard.usageRange": "用量周期",
    "period.day": "日",
    "period.week": "周",
    "period.month": "月",
    "period.all": "全部",
    "breakdown.more": "+{count} 更多",
    "breakdown.showLess": "收起",
    "breakdown.noData": "本周期暂无用量",
    "breakdown.tokensByModel": "按模型统计 TOKENS",
    "breakdown.costByModel": "按模型统计费用",
    "breakdown.mcpCalls": "MCP 调用",
    "breakdown.mcpSessions": "MCP 会话",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "来源会话",
    "breakdown.sourceTokens": "来源 TOKENS",
    "breakdown.skillCalls": "技能调用",
    "breakdown.skillTokens": "技能 TOKENS",
    "breakdown.server.one": "1 个服务",
    "breakdown.server.other": "{count} 个服务",
    "breakdown.source.one": "1 个来源",
    "breakdown.source.other": "{count} 个来源",
    "breakdown.skill.one": "1 个技能",
    "breakdown.skill.other": "{count} 个技能",
    "cost.unpriced.one": "1 个模型没有价格数据（未计入费用）：",
    "cost.unpriced.other": "{count} 个模型没有价格数据（未计入费用）：",
    "stats.requests": "请求数",
    "stats.costTrend": "费用趋势",
    "stats.sessions.one": "1 个会话",
    "stats.sessions.other": "{count} 个会话",
    "stats.allTime": "全部时间",
    "stats.lastRange": "最近 {range}",
    "quotaSemantics.used": "已用",
    "quotaSemantics.remaining": "剩余",
    "quotaSemantics.title": "Provider 额度显示 {value}",
    "time.justNow": "刚刚",
    "time.minutesAgo": "{count} 分钟前",
    "time.hoursAgo": "{count} 小时前",
    "time.minutesOld": "{count} 分钟前",
    "time.hoursOld": "{count} 小时前",
    "time.daysOld": "{count} 天前",
    "meter.resettingNow": "正在重置",
    "meter.resetsIn": "{age} 后重置",
    "settings.title": "设置",
    "settings.back": "返回",
    "settings.saving": "保存中…",
    "settings.saved": "已保存",
    "settings.saveFailed": "保存失败",
    "settings.saveFailedToast": "设置保存失败，改动未保存",
    "settings.statusBar": "菜单栏",
    "settings.statusBarDisplay": "菜单栏显示",
    "settings.titleMode": "显示内容",
    "settings.widthMode": "显示宽度",
    "settings.token": "Token",
    "settings.plan": "订阅",
    "settings.combined": "同时显示",
    "settings.short": "短",
    "settings.long": "长",
    "settings.current": "当前",
    "settings.preview": "预览",
    "settings.appearance": "外观",
    "settings.appearanceTheme": "外观模式",
    "settings.visualDesign": "界面样式",
    "settings.visualTheme": "视觉主题",
    "settings.iconHeatEnabled": "图标随 quota 变色",
    "settings.iconHeatEnabledHelp": "关闭后保持单色。",
    "settings.iconHeatQuota": "图标变色指标",
    "settings.iconHeatAuto": "自动 - 第一个订阅的第一个 quota",
    "settings.iconHeatColorMode": "色阶",
    "settings.iconHeatColorModeTheme": "内置默认",
    "settings.iconHeatColorModeCustom": "自定义",
    "settings.iconHeatColorLow": "已用 0%",
    "settings.iconHeatColorMedium": "已用 50%",
    "settings.iconHeatColorHigh": "已用 100%",
    "settings.iconHeatHelp": "默认按绿、黄、红渐变；自定义模式使用你保存的三种颜色。",
    "settings.iconHeatUnavailable": "{selection}（暂不可用，当前回退自动）",
    "settings.iconAnimationEnabled": "工作时图标跳动",
    "settings.iconAnimationEnabledHelp": "正在消耗 token 时图标会跳动，实时 token 速率越高跳得越快。关闭后图标保持静止。",
    "settings.language": "语言",
    "settings.theme.system": "跟随系统",
    "settings.theme.light": "浅色",
    "settings.theme.dark": "深色",
    "settings.dailyHeatmap": "每日热力图",
    "settings.dailyHeatmapHelp": "在首页显示每日用量。",
    "settings.iconMotion": "菜单栏图标动态",
    "settings.iconShake": "随实时 TPM 抖动",
    "settings.iconShakeHelp": "速度跟随实时 TPM。",
    "settings.speedCurve": "TPM → FPS 速率曲线",
    "settings.speedCurveHelp": "调整五个节点。",
    "settings.resetCurve": "恢复默认曲线",
    "settings.previewCurve": "预览曲线",
    "settings.stopPreview": "停止预览",
    "settings.previewCurveHelp": "预览 12 秒，不保存改动。",
    "settings.previewUnavailable": "无法启动动画预览",
    "settings.curvePointAria": "曲线点 {index}：{tpm} TPM，{fps} FPS",
    "settings.providerQuota": "服务商额度",
    "settings.quotaSemanticsHelp": "选择额度条显示剩余量或已用量。",
    "settings.integrations": "集成",
    "settings.data": "数据",
    "settings.snapshotRefresh": "数据刷新间隔（秒）",
    "settings.warningPercent": "已用警告（%）",
    "settings.criticalPercent": "已用严重（%）",
    "settings.thresholdHelp": "告警颜色始终按已用额度计算，即使首页额度数值显示 REMAINING。",
    "settings.claudeApiMode": "Claude API 模式",
    "settings.off": "关闭",
    "settings.envToken": "环境变量 token",
    "settings.envModeHelp": "读取 DECADE_CLAUDE_OAUTH_TOKEN。",
    "settings.antigravityBaseUrl": "AntiGravity Base URL",
    "settings.antigravityCsrf": "AntiGravity CSRF",
    "settings.activeToken": "已有 token",
    "settings.manualToken": "手动 token",
    "settings.clearAntigravityCsrf": "清除 AntiGravity CSRF",
    "settings.antigravityManualHelp": "使用本机回环地址。",
    "settings.antigravityDiscovery": "AntiGravity 本地发现",
    "settings.antigravityDiscoveryHelp": "自动发现本地额度服务。",
    "settings.openDiagnostics": "打开诊断页",
    "settings.launchInstalled": "登录启动已安装。运行 ",
    "settings.launchInstalledSuffix": " 可移除。",
    "settings.launchMissing": "登录启动未安装。请在终端运行 ",
    "settings.launchMissingSuffix": "。",
    "settings.providerOrder": "服务商顺序",
    "settings.providerOrderHelp": "拖拽或使用箭头调整顺序，也可隐藏全部服务商。",
    "settings.dragToReorder": "拖拽调整顺序",
    "settings.dragProvider": "拖拽 {provider} 调整顺序",
    "settings.moveUp": "上移",
    "settings.moveDown": "下移",
    "settings.showProvider": "显示服务商",
    "settings.keepOneProvider": "允许隐藏全部服务商",
    "settings.show": "显示",
    "settings.displayValue": "显示数值",
    "settings.remaining": "剩余",
    "settings.used": "已用",
    "settings.planTitleShowProvider": "显示服务商名称",
    "settings.planTitleShowProviderHelp": "在菜单栏百分比前加上服务商名称。",
    "settings.quotaValue": "额度数值",
    "provider.auto": "自动",
    "provider.claude_code": "Claude Code",
    "provider.claude_code_api": "Claude Code (API)",
    "provider.codex": "Codex",
    "provider.grok": "Grok",
    "provider.antigravity": "AntiGravity",
    "provider.cursor": "Cursor",
    "provider.kimi_code": "Kimi Code",
    "providerHint.claude_code": "Claude statusline",
    "providerHint.claude_code_api": "第三方 Claude API",
    "providerHint.codex": "ChatGPT 订阅",
    "providerHint.grok": "Grok Build",
    "providerHint.antigravity": "默认隐藏",
    "providerHint.cursor": "默认隐藏",
    "providerHint.kimi_code": "默认隐藏",
    "quota.auto": "自动",
    "quota.five_hour": "5h",
    "quota.seven_day": "7d",
    "quota.combined": "综合",
    "quota.gemini_pro": "Pro",
    "quota.gemini_flash": "Flash",
    "quota.cursor_auto_composer": "Auto + Composer",
    "quota.cursor_api_usage": "API 用量",
    "settings.bestAvailable": "自动选择",
    "settings.selectMetrics": "选择指标（{count}/{max}）",
    "settings.metricsHelp": "一个指标使用短模式，两个或三个指标使用长模式。",
    "settings.selectQuotas": "选择额度（{count}/{max}）",
    "settings.quotasHelp": "短模式显示周额度；长模式最多显示三个指标。",
    "settings.hotkey": "弹窗快捷键",
    "settings.hotkeyEnabled": "使用快捷键唤起",
    "settings.hotkeyEnabledHelp": "在 macOS 任意位置切换菜单栏弹窗。",
    "settings.hotkeyInput": "快捷键",
    "settings.alerts": "{count} 个告警",
    "settings.iconOnly": "仅图标",
    "settings.alertDetail": "显示 {preview}。",
    "statusMode.token.title": "Token 用量",
    "statusMode.token.detail": "显示已选择的 Toki 用量指标。",
    "statusMode.plan.title": "多提供方",
    "statusMode.plan.detail": "最多选择三个额度指标。",
    "statusMode.combined.title": "Token + 订阅",
    "statusMode.combined.detail": "同时显示 token 用量和订阅额度。",
    "statusMode.tpm.title": "实时 TPM",
    "statusMode.tpm.detail": "显示与图标抖动口径一致的实时 token 速率。",
    "statusMode.tps.title": "实时 TPS",
    "statusMode.tps.detail": "显示最近三分钟的输出 token 速率。",
    "statusMode.alerts.title": "告警数量",
    "statusMode.alerts.detail": "显示警告和严重额度数量。",
    "statusMode.icon_only.title": "仅图标",
    "statusMode.icon_only.detail": "只显示菜单栏图标。",
    "toast.testSnapshot": "测试快照已刷新",
    "toast.reportRunning": "上报仍在进行中，显示缓存快照。",
    "toast.reportFailed": "本地用量上报失败，已刷新快照。",
    "toast.usageReported": "用量已上报，正在更新快照",
    "toast.refreshFailed": "刷新失败，显示缓存快照。",
    "toast.screenshotCopied": "截图已复制到剪贴板",
    "toast.screenshotFailed": "截图复制失败",
    "toast.screenshotUnavailable": "截图功能只在菜单栏应用中可用。",
    "toast.dailyDone": "一键清日常完成 — +{count} 张限定券",
    "toast.dailyDoneNoTickets": "一键清日常完成",
    "toast.dailyRunning": "清日常仍在执行中，请稍后再试",
    "toast.dailyFailed": "清日常失败：{message}",
    "context.hideProvider": "隐藏提供方",
    "context.reportRefresh": "上报并刷新",
    "context.quit": "退出",
    "metric.today_tokens": "今日（tokens）",
    "metric.seven_day_tokens": "7 天（tokens）",
    "metric.all_time_tokens": "全部（tokens）",
    "metric.today_cost": "今日（费用）",
    "metric.seven_day_cost": "7 天（费用）",
    "settings.proxy": "代理层",
    "settings.proxyTitle": "Proxy 管理",
    "settings.proxyHelp": "应用转发规则、上游代理、环境自检与日志",
    "proxy.state.0": "关闭",
    "proxy.state.1": "运行中",
    "proxy.state.2": "切换中",
    "proxy.state.3": "异常",
    "proxy.state.4": "离线",
    "visualTheme.default": "默认",
    "visualTheme.cobalt": "深海蓝",
    "visualTheme.amber": "琥珀暖纸",
    "visualTheme.iris": "暮光紫",
    "visualTheme.rose": "绯樱粉",
    "visualTheme.forest": "森雾绿",
    "visualTheme.nord": "北欧霜",
    "visualTheme.graphite": "极简灰",
    "visualTheme.legacy": "旧版",
  },
  ja: {
    "document.title": "Toki メニューバー",
    "action.settings": "設定",
    "action.refresh": "ローカル使用量を送信して更新",
    "action.screenshot": "全体スクリーンショットをコピー",
    "action.refreshBlocked": "送信処理がまだ実行中です",
    "action.daily": "毎日のルーティンを実行",
    "action.dailyRunning": "ルーティンはまだ実行中です",
    "action.close": "閉じる",
    "header.loading": "読み込み中…",
    "header.chat.one": "{count} チャット",
    "header.chat.other": "{count} チャット",
    "header.messages": "{count} メッセージ",
    "header.tokens": "{count} tokens",
    "header.plan.one": "{count} プラン",
    "header.plan.other": "{count} プラン",
    "header.companion": "メニューバー補助",
    "status.noPlans": "プランなし",
    "status.quota": "{percent}% quota",
    "status.allGood": "問題なし",
    "status.detectedNoQuota": "サブスクリプションは検出済みですが、quota 使用量はまだ利用できません",
    "status.highestQuota": "有効なプランの最大 quota 使用率: {percent}%",
    "status.ready": "準備完了",
    "status.notConfigured": "未設定",
    "status.notRunning": "未実行",
    "status.apiKeyMode": "API Key モード",
    "status.error": "エラー",
    "status.beta": "beta",
    "tokens.signIn": "最初のローカルスキャンの完了後に token 使用量を表示します。",
    "tokens.loading": "token 使用量を読み込み中…",
    "tokens.today": "今日",
    "tokens.sevenDays": "7 日",
    "tokens.month": "月",
    "tokens.allTime": "全期間",
    "tokens.unavailable": "Toki token 使用量は利用できません",
    "tokens.todayLabel": "今日の tokens",
    "tokens.sevenDaysLabel": "7 日間の tokens",
    "tokens.usage": "Toki token 使用量",
    "topModel.unavailable": "Top model はありません",
    "topModel.label": "Top model",
    "provider.none": "プラン提供元はまだ検出されていません。",
    "provider.hiddenToast": "{provider} を非表示にしました。設定から再表示できます。",
    "provider.otherTools": "その他のツール",
    "provider.otherToolsTitle": "専用カードのないツールによる本日のトークン",
    "source.chatgpt": "ChatGPT 経由",
    "source.claudeApi": "Claude API 経由",
    "heatmap.title": "Daily Activity",
    "heatmap.aria": "日別使用量ヒートマップ",
    "heatmap.rangeAria": "ヒートマップの期間",
    "heatmap.yearAria": "ヒートマップの暦年",
    "heatmap.yearPlaceholder": "年",
    "heatmap.activeDays": "{count} アクティブ日",
    "heatmap.noUsage": "使用量はまだありません",
    "heatmap.noCalls": "呼び出しはありません",
    "heatmap.stale": "古い",
    "heatmap.cached": "キャッシュ",
    "heatmap.less": "少",
    "heatmap.more": "多",
    "heatmap.tokens": "{value} tokens",
    "heatmap.model": "model {model}",
    "heatmap.unknownDate": "不明な日付",
    "heatmap.empty": "日別プロフィールデータはまだ利用できません。",
    "errors.title": "確認が必要",
    "cold.subtitle": "snapshot を利用できません",
    "cold.retry": "再試行",
    "cold.title": "snapshot を読み込めませんでした",
    "snapshot.staleRefreshFailed": "snapshot が古く、更新に失敗しました",
    "snapshot.refreshFailedCached": "更新に失敗したため、キャッシュ使用量を表示しています",
    "snapshot.reportRunningCached": "送信処理が実行中のため、キャッシュ使用量を表示しています",
    "footer.snapshot": "snapshot {age}",
    "tokens.cached": "Cached",
    "tokens.new": "New",
    "tokens.cachedPercent": "{percent}% cached",
    "tokens.total": "TOTAL TOKENS",
    "tokens.estimatedCost": "推定コスト",
    "dashboard.usageRange": "使用量の期間",
    "period.day": "日",
    "period.week": "週",
    "period.month": "月",
    "period.all": "全期間",
    "breakdown.more": "+{count} 件を表示",
    "breakdown.showLess": "折りたたむ",
    "breakdown.noData": "この期間の使用量はありません",
    "breakdown.tokensByModel": "モデル別 TOKENS",
    "breakdown.costByModel": "モデル別コスト",
    "breakdown.mcpCalls": "MCP 呼び出し",
    "breakdown.mcpSessions": "MCP セッション",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "ソース別セッション",
    "breakdown.sourceTokens": "ソース別 TOKENS",
    "breakdown.skillCalls": "スキル呼び出し",
    "breakdown.skillTokens": "スキル TOKENS",
    "breakdown.server.one": "1 サーバー",
    "breakdown.server.other": "{count} サーバー",
    "breakdown.source.one": "1 ソース",
    "breakdown.source.other": "{count} ソース",
    "breakdown.skill.one": "1 スキル",
    "breakdown.skill.other": "{count} スキル",
    "cost.unpriced.one": "価格データのない model が 1 件あります（費用未計上）：",
    "cost.unpriced.other": "価格データのない model が {count} 件あります（費用未計上）：",
    "stats.requests": "リクエスト",
    "stats.costTrend": "コスト推移",
    "stats.sessions.one": "1 セッション",
    "stats.sessions.other": "{count} セッション",
    "stats.allTime": "全期間",
    "stats.lastRange": "直近 {range}",
    "quotaSemantics.used": "USED",
    "quotaSemantics.remaining": "REMAINING",
    "quotaSemantics.title": "Provider quota の表示値: {value}",
    "time.justNow": "たった今",
    "time.minutesAgo": "{count} 分前",
    "time.hoursAgo": "{count} 時間前",
    "time.minutesOld": "{count} 分前",
    "time.hoursOld": "{count} 時間前",
    "time.daysOld": "{count} 日前",
    "meter.resettingNow": "リセット中",
    "meter.resetsIn": "{age} 後にリセット",
    "settings.title": "設定",
    "settings.back": "戻る",
    "settings.saving": "保存中…",
    "settings.saved": "保存済み",
    "settings.saveFailed": "保存に失敗しました",
    "settings.saveFailedToast": "設定の保存に失敗しました。変更は保存されていません",
    "settings.statusBar": "ステータスバー",
    "settings.statusBarDisplay": "ステータスバー表示",
    "settings.titleMode": "タイトルモード",
    "settings.widthMode": "幅モード",
    "settings.token": "Token",
    "settings.plan": "プラン",
    "settings.short": "短",
    "settings.long": "長",
    "settings.current": "現在",
    "settings.preview": "プレビュー",
    "settings.appearance": "外観",
    "settings.appearanceTheme": "外観テーマ",
    "settings.visualDesign": "フロントエンドスタイル",
    "settings.visualTheme": "ビジュアルテーマ",
    "settings.iconAnimationEnabled": "作業中にアイコンをアニメーション",
    "settings.iconAnimationEnabledHelp": "token を消費している間はアイコンが脈打ち、リアルタイムの token レートが高いほど速く脈打ちます。オフにするとアイコンは静止したままになります。",
    "settings.language": "言語",
    "settings.theme.system": "システム",
    "settings.theme.light": "ライト",
    "settings.theme.dark": "ダーク",
    "settings.dailyHeatmap": "日別ヒートマップ",
    "settings.dailyHeatmapHelp": "ホームに日別使用量を表示します。",
    "settings.iconMotion": "メニューバーアイコンの動き",
    "settings.iconShake": "リアルタイム TPM で揺らす",
    "settings.iconShakeHelp": "速度はリアルタイム TPM に連動します。",
    "settings.speedCurve": "TPM → FPS カーブ",
    "settings.speedCurveHelp": "5 つのポイントを調整します。",
    "settings.resetCurve": "カーブをリセット",
    "settings.previewCurve": "カーブをプレビュー",
    "settings.stopPreview": "プレビューを停止",
    "settings.previewCurveHelp": "12 秒プレビュー。保存済み設定は変更しません。",
    "settings.previewUnavailable": "アニメーションのプレビューを開始できませんでした",
    "settings.curvePointAria": "カーブポイント {index}: {tpm} TPM、{fps} FPS",
    "settings.providerQuota": "Provider Quota",
    "settings.quotaSemanticsHelp": "quota カードに残量または使用済み量のどちらを表示するか選びます。",
    "settings.integrations": "連携",
    "settings.data": "データ",
    "settings.snapshotRefresh": "snapshot 更新間隔（秒）",
    "settings.warningPercent": "使用済み警告（%）",
    "settings.criticalPercent": "使用済み重大（%）",
    "settings.thresholdHelp": "quota 値が REMAINING 表示でも、警告色は常に使用済み quota を基準にします。",
    "settings.claudeApiMode": "Claude API モード",
    "settings.off": "オフ",
    "settings.envToken": "環境変数 token",
    "settings.envModeHelp": "環境変数モードでは DECADE_CLAUDE_OAUTH_TOKEN のみ読み取ります。Bridge のインストールはターミナルコマンドで行います。",
    "settings.antigravityBaseUrl": "AntiGravity base URL",
    "settings.antigravityCsrf": "AntiGravity CSRF",
    "settings.activeToken": "有効な token",
    "settings.manualToken": "手動 token",
    "settings.clearAntigravityCsrf": "AntiGravity CSRF をクリア",
    "settings.antigravityManualHelp": "手動 AntiGravity base URL は loopback host を使う必要があります。CSRF はこのメニューバープロセスまたは DECADE_MENUBAR_ANTIGRAVITY_CSRF_TOKEN に保持されます。",
    "settings.antigravityDiscovery": "AntiGravity ローカル検出",
    "settings.antigravityDiscoveryHelp": "loopback quota server を見つけるため、ローカルプロセス引数をメモリ上で読み取ります。",
    "settings.openDiagnostics": "診断を開く",
    "settings.launchInstalled": "ログイン時起動はインストール済みです。削除するには ",
    "settings.launchInstalledSuffix": " を実行してください。",
    "settings.launchMissing": "ログイン時起動は未インストールです。ターミナルで ",
    "settings.launchMissingSuffix": " を実行してください。",
    "settings.providerOrder": "提供元の順序",
    "settings.providerOrderHelp": "矢印で順序を変更できます。すべての提供元を非表示にできます。",
    "settings.dragToReorder": "ドラッグして並べ替え",
    "settings.dragProvider": "{provider} をドラッグして並べ替え",
    "settings.moveUp": "上へ",
    "settings.moveDown": "下へ",
    "settings.showProvider": "提供元を表示",
    "settings.keepOneProvider": "すべての提供元を非表示にできます",
    "settings.show": "表示",
    "settings.displayValue": "表示値",
    "settings.remaining": "残り",
    "settings.used": "使用済み",
    "settings.planTitleShowProvider": "プロバイダー名を表示",
    "settings.planTitleShowProviderHelp": "メニューバーのパーセンテージの前にプロバイダー名を付けます。",
    "settings.quotaValue": "quota 値",
    "provider.auto": "自動",
    "provider.claude_code": "Claude Code",
    "provider.claude_code_api": "Claude Code (API)",
    "provider.codex": "Codex",
    "provider.grok": "Grok",
    "provider.antigravity": "AntiGravity",
    "provider.cursor": "Cursor",
    "provider.kimi_code": "Kimi Code",
    "providerHint.claude_code": "Claude statusline",
    "providerHint.claude_code_api": "サードパーティ Claude API",
    "providerHint.codex": "ChatGPT サブスク",
    "providerHint.grok": "Grok Build",
    "providerHint.antigravity": "デフォルト非表示",
    "providerHint.cursor": "デフォルト非表示",
    "providerHint.kimi_code": "デフォルト非表示",
    "quota.auto": "自動",
    "quota.five_hour": "5h",
    "quota.seven_day": "7d",
    "quota.combined": "統合",
    "quota.gemini_pro": "Pro",
    "quota.gemini_flash": "Flash",
    "quota.cursor_auto_composer": "Auto + Composer",
    "quota.cursor_api_usage": "API 使用量",
    "settings.bestAvailable": "利用可能な最適",
    "settings.selectMetrics": "指標を選択（{count}/{max}）",
    "settings.metricsHelp": "1 つの指標は短モード、2 つまたは 3 つの指標は長モードを使います。",
    "settings.selectQuotas": "quota を選択（{count}/{max}）",
    "settings.quotasHelp": "短モードは週次 quota を表示します。長モードは最大 3 つの指標を表示できます。",
    "settings.alerts": "{count} 件のアラート",
    "settings.iconOnly": "アイコンのみ",
    "settings.alertDetail": "{preview} を表示します。",
    "statusMode.token.title": "Token 使用量",
    "statusMode.token.detail": "選択した Toki 使用量指標を表示します。",
    "statusMode.plan.title": "複数提供元",
    "statusMode.plan.detail": "最大 3 つの quota 指標を選択します。",
    "statusMode.tpm.title": "リアルタイム TPM",
    "statusMode.tpm.detail": "アイコンの動きと同じリアルタイム token 速度を表示します。",
    "statusMode.tps.title": "リアルタイム TPS",
    "statusMode.tps.detail": "直近 3 分間の出力 token 速度を表示します。",
    "statusMode.alerts.title": "アラート数",
    "statusMode.alerts.detail": "警告と重大 quota の数を表示します。",
    "statusMode.icon_only.title": "アイコンのみ",
    "statusMode.icon_only.detail": "トレイアイコンのみを表示します。",
    "toast.testSnapshot": "テスト snapshot を更新しました",
    "toast.reportRunning": "送信処理がまだ実行中です。キャッシュ snapshot を表示しています。",
    "toast.reportFailed": "ローカル使用量の送信に失敗しました。snapshot は更新済みです。",
    "toast.usageReported": "使用量を送信しました。snapshot を更新中",
    "toast.refreshFailed": "更新に失敗しました。キャッシュ snapshot を表示しています。",
    "toast.screenshotCopied": "スクリーンショットをクリップボードにコピーしました",
    "toast.screenshotFailed": "スクリーンショットのコピーに失敗しました",
    "toast.screenshotUnavailable": "スクリーンショットはメニューバーアプリ内でのみ利用できます。",
    "context.hideProvider": "提供元を隠す",
    "context.reportRefresh": "送信して更新",
    "context.quit": "終了",
    "metric.today_tokens": "今日（tokens）",
    "metric.seven_day_tokens": "7 日（tokens）",
    "metric.all_time_tokens": "全期間（tokens）",
    "metric.today_cost": "今日（コスト）",
    "metric.seven_day_cost": "7 日（コスト）",
    "settings.proxy": "プロキシ層",
    "settings.proxyTitle": "プロキシ管理",
    "settings.proxyHelp": "転送ルール・上流設定・診断とログ",
    "proxy.state.0": "オフ",
    "proxy.state.1": "オン",
    "proxy.state.2": "切替中",
    "proxy.state.3": "異常",
    "proxy.state.4": "オフライン",
    "visualTheme.default": "デフォルト",
    "visualTheme.cobalt": "コバルト",
    "visualTheme.amber": "アンバー",
    "visualTheme.iris": "アイリス",
    "visualTheme.rose": "ローズ",
    "visualTheme.forest": "フォレスト",
    "visualTheme.nord": "フロスト",
    "visualTheme.graphite": "グラファイト",
    "visualTheme.legacy": "レガシー",
  },
};

function addLocale(code, base, entries) {
  I18N[code] = Object.assign({}, I18N[base] || I18N.en, entries);
}

addLocale("zh-hant", "zh", {
  "document.title": "Toki 選單列",
  "action.settings": "設定",
  "action.refresh": "回報本機用量並重新整理",
  "action.refreshBlocked": "回報仍在進行中",
  "action.daily": "一鍵清日常",
  "action.dailyRunning": "清日常仍在執行中",
  "action.close": "關閉",
  "header.loading": "載入中…",
  "header.chat.one": "{count} 次聊天",
  "header.chat.other": "{count} 次聊天",
  "header.messages": "{count} 則訊息",
  "header.companion": "選單列助手",
  "status.noPlans": "暫無方案",
  "status.quota": "{percent}% 額度",
  "status.allGood": "狀態良好",
  "status.detectedNoQuota": "已偵測到訂閱，額度用量暫不可用",
  "status.highestQuota": "目前最高訂閱額度用量：{percent}%",
  "status.ready": "就緒",
  "status.notConfigured": "未設定",
  "status.notRunning": "未執行",
  "status.error": "錯誤",
  "tokens.signIn": "首次本機掃描完成後顯示 token 用量。",
  "tokens.loading": "正在載入 token 用量…",
  "tokens.today": "今日",
  "tokens.sevenDays": "7 天",
  "tokens.allTime": "全部",
  "tokens.unavailable": "Toki token 用量暫不可用",
  "tokens.todayLabel": "今日 tokens",
  "tokens.sevenDaysLabel": "7 天 tokens",
  "tokens.usage": "Toki token 用量",
  "provider.none": "尚未偵測到訂閱提供方。",
  "provider.hiddenToast": "已隱藏 {provider}。可在設定中重新顯示。",
  "source.chatgpt": "來自 ChatGPT",
  "source.claudeApi": "來自 Claude API",
  "heatmap.aria": "每日用量熱力圖",
  "heatmap.rangeAria": "熱力圖時間範圍",
  "heatmap.yearAria": "熱力圖日曆年份",
  "heatmap.yearPlaceholder": "年份",
  "heatmap.activeDays": "{count} 個活躍日",
  "heatmap.noUsage": "暫無用量",
  "heatmap.stale": "已過期",
  "heatmap.cached": "快取",
  "heatmap.less": "少",
  "heatmap.more": "多",
  "heatmap.model": "模型 {model}",
  "heatmap.unknownDate": "未知日期",
  "heatmap.empty": "每日畫像資料暫不可用。",
  "errors.title": "需要注意",
  "cold.subtitle": "快照不可用",
  "cold.retry": "重試",
  "cold.title": "無法載入快照",
  "snapshot.staleRefreshFailed": "快照已過期，重新整理失敗",
  "snapshot.refreshFailedCached": "重新整理失敗，顯示快取用量",
  "snapshot.reportRunningCached": "回報仍在進行中，顯示快取用量",
  "footer.snapshot": "快照 {age}",
  "breakdown.more": "+{count} 更多",
  "breakdown.showLess": "收起",
  "cost.unpriced.one": "1 個模型沒有價格資料（未計入費用）：",
  "cost.unpriced.other": "{count} 個模型沒有價格資料（未計入費用）：",
  "time.justNow": "剛剛",
  "time.minutesAgo": "{count} 分鐘前",
  "time.hoursAgo": "{count} 小時前",
  "time.minutesOld": "{count} 分鐘前",
  "time.hoursOld": "{count} 小時前",
  "time.daysOld": "{count} 天前",
  "meter.resettingNow": "正在重置",
  "meter.resetsIn": "{age} 後重置",
  "settings.title": "設定",
  "settings.back": "返回",
  "settings.saving": "儲存中…",
  "settings.saved": "已儲存",
  "settings.saveFailed": "儲存失敗",
  "settings.saveFailedToast": "設定儲存失敗，變更未儲存",
  "settings.statusBar": "狀態列",
  "settings.statusBarDisplay": "狀態列顯示",
  "settings.titleMode": "標題模式",
  "settings.widthMode": "寬度模式",
  "settings.plan": "訂閱",
  "settings.short": "短",
  "settings.long": "長",
  "settings.current": "目前",
  "settings.preview": "預覽",
  "settings.appearance": "外觀",
  "settings.appearanceTheme": "外觀模式",
  "settings.visualDesign": "前端樣式",
  "settings.visualTheme": "視覺主題",
  "settings.language": "語言",
  "settings.theme.system": "跟隨系統",
  "settings.theme.light": "淺色",
  "settings.theme.dark": "深色",
  "settings.dailyHeatmap": "每日熱力圖",
  "settings.dailyHeatmapHelp": "在首頁顯示每日用量。",
  "settings.previewCurve": "預覽曲線",
  "settings.stopPreview": "停止預覽",
  "settings.previewCurveHelp": "用 12 秒模擬 50 TPM → 1000 萬 → 50；不會變更真實 TPM 或已儲存曲線。",
  "settings.previewUnavailable": "無法啟動動畫預覽",
  "settings.data": "資料",
  "settings.snapshotRefresh": "快照重新整理間隔（秒）",
  "settings.warningPercent": "已用警告（%）",
  "settings.criticalPercent": "已用嚴重（%）",
  "settings.claudeApiMode": "Claude API 模式",
  "settings.off": "關閉",
  "settings.envToken": "環境變數 token",
  "settings.openDiagnostics": "開啟診斷頁",
  "settings.providerOrder": "提供方順序",
  "settings.providerOrderHelp": "使用箭頭調整順序，可關閉所有提供方。",
  "settings.dragToReorder": "拖曳調整順序",
  "settings.dragProvider": "拖曳 {provider} 調整順序",
  "settings.moveUp": "上移",
  "settings.moveDown": "下移",
  "settings.showProvider": "顯示提供方",
  "settings.keepOneProvider": "可隱藏所有提供方",
  "settings.show": "顯示",
  "settings.displayValue": "顯示數值",
  "settings.remaining": "剩餘",
  "settings.used": "已用",
  "settings.planTitleShowProvider": "顯示服務商名稱",
  "settings.planTitleShowProviderHelp": "在選單列百分比前加上服務商名稱。",
  "settings.selectMetrics": "選擇指標（{count}/{max}）",
  "settings.selectQuotas": "選擇額度（{count}/{max}）",
  "settings.alerts": "{count} 個警示",
  "settings.iconOnly": "僅圖示",
  "toast.testSnapshot": "測試快照已重新整理",
  "toast.reportRunning": "回報仍在進行中，顯示快取快照。",
  "toast.reportFailed": "本機用量回報失敗，已重新整理快照。",
  "toast.usageReported": "用量已回報，正在更新快照",
  "toast.refreshFailed": "重新整理失敗，顯示快取快照。",
  "context.hideProvider": "隱藏提供方",
  "context.reportRefresh": "回報並重新整理",
  "context.quit": "結束",
  "settings.proxy": "代理層",
  "settings.proxyTitle": "Proxy 管理",
  "settings.proxyHelp": "應用轉發規則、上游代理、環境檢查與日誌",
  "proxy.state.0": "關閉",
  "proxy.state.1": "執行中",
  "proxy.state.2": "切換中",
  "proxy.state.3": "異常",
  "proxy.state.4": "離線",
  "visualTheme.default": "預設",
  "visualTheme.cobalt": "深海藍",
  "visualTheme.amber": "琥珀暖紙",
  "visualTheme.iris": "暮光紫",
  "visualTheme.rose": "緋櫻粉",
  "visualTheme.forest": "森霧綠",
  "visualTheme.nord": "北歐霜",
  "visualTheme.graphite": "極簡灰",
  "visualTheme.legacy": "舊版",
});

addLocale("ko", "en", {
  "document.title": "Toki 메뉴 막대",
  "action.settings": "설정",
  "action.refresh": "로컬 사용량 보고 및 새로고침",
  "action.refreshBlocked": "보고가 아직 실행 중입니다",
  "action.daily": "일상 루틴 실행",
  "action.dailyRunning": "루틴이 아직 실행 중입니다",
  "action.close": "닫기",
  "header.loading": "불러오는 중…",
  "header.chat.one": "{count}개 채팅",
  "header.chat.other": "{count}개 채팅",
  "header.messages": "{count}개 메시지",
  "header.tokens": "{count} tokens",
  "header.plan.one": "{count}개 플랜",
  "header.plan.other": "{count}개 플랜",
  "header.companion": "메뉴 막대 도우미",
  "status.noPlans": "플랜 없음",
  "status.quota": "{percent}% 할당량",
  "status.allGood": "정상",
  "status.detectedNoQuota": "구독은 감지되었지만 할당량 사용량은 아직 사용할 수 없습니다",
  "status.highestQuota": "활성 플랜의 최대 할당량 사용률: {percent}%",
  "status.ready": "준비됨",
  "status.notConfigured": "설정되지 않음",
  "status.notRunning": "실행 중 아님",
  "status.apiKeyMode": "API key 모드",
  "status.error": "오류",
  "tokens.signIn": "첫 로컬 스캔이 끝나면 token 사용량이 표시됩니다.",
  "tokens.loading": "token 사용량을 불러오는 중…",
  "tokens.today": "오늘",
  "tokens.sevenDays": "7일",
  "tokens.allTime": "전체",
  "tokens.unavailable": "Toki token 사용량을 사용할 수 없습니다",
  "tokens.todayLabel": "오늘 tokens",
  "tokens.sevenDaysLabel": "7일 tokens",
  "topModel.unavailable": "Top model 없음",
  "provider.none": "아직 감지된 플랜 제공자가 없습니다.",
  "provider.hiddenToast": "{provider} 숨김. 설정에서 다시 표시할 수 있습니다.",
  "source.chatgpt": "ChatGPT 경유",
  "source.claudeApi": "Claude API 경유",
  "heatmap.title": "활동",
  "heatmap.aria": "일별 사용량 히트맵",
  "heatmap.rangeAria": "히트맵 기간",
  "heatmap.yearAria": "히트맵 연도",
  "heatmap.yearPlaceholder": "연도",
  "heatmap.activeDays": "{count} 활성일",
  "heatmap.noUsage": "아직 사용량 없음",
  "heatmap.stale": "오래됨",
  "heatmap.cached": "캐시됨",
  "heatmap.less": "적음",
  "heatmap.more": "많음",
  "heatmap.model": "model {model}",
  "heatmap.unknownDate": "알 수 없는 날짜",
  "errors.title": "확인 필요",
  "cold.subtitle": "snapshot 사용 불가",
  "cold.retry": "다시 시도",
  "cold.title": "snapshot을 불러오지 못했습니다",
  "snapshot.refreshFailedCached": "새로고침 실패, 캐시된 사용량 표시",
  "snapshot.reportRunningCached": "보고가 실행 중, 캐시된 사용량 표시",
  "footer.snapshot": "snapshot {age}",
  "time.justNow": "방금",
  "time.minutesAgo": "{count}분 전",
  "time.hoursAgo": "{count}시간 전",
  "time.minutesOld": "{count}분 전",
  "time.hoursOld": "{count}시간 전",
  "time.daysOld": "{count}일 전",
  "settings.title": "설정",
  "settings.back": "뒤로",
  "settings.saving": "저장 중…",
  "settings.saved": "저장됨",
  "settings.saveFailed": "저장 실패",
  "settings.statusBar": "상태 막대",
  "settings.statusBarDisplay": "상태 막대 표시",
  "settings.appearance": "모양",
  "settings.appearanceTheme": "모양 테마",
  "settings.visualDesign": "프런트엔드 스타일",
  "settings.visualTheme": "비주얼 테마",
  "settings.language": "언어",
  "settings.theme.system": "시스템",
  "settings.theme.light": "라이트",
  "settings.theme.dark": "다크",
  "settings.dailyHeatmap": "일별 히트맵",
  "settings.data": "데이터",
  "settings.snapshotRefresh": "snapshot 새로고침(초)",
  "settings.warningPercent": "사용량 경고(%)",
  "settings.criticalPercent": "사용량 위험(%)",
  "settings.providerOrder": "제공자 순서",
  "settings.displayValue": "표시 값",
  "settings.remaining": "남음",
  "settings.used": "사용됨",
  "settings.planTitleShowProvider": "제공자 이름 표시",
  "settings.planTitleShowProviderHelp": "메뉴 막대의 백분율 앞에 제공자 이름을 표시합니다.",
  "context.hideProvider": "제공자 숨기기",
  "context.reportRefresh": "보고 및 새로고침",
  "context.quit": "종료",
  "settings.proxy": "프록시 계층",
  "settings.proxyTitle": "프록시 관리",
  "settings.proxyHelp": "전달 규칙, 업스트림 설정, 진단 및 로그",
  "proxy.state.0": "꺼짐",
  "proxy.state.1": "켜짐",
  "proxy.state.2": "전환 중",
  "proxy.state.3": "오류",
  "proxy.state.4": "오프라인",
  "visualTheme.default": "기본",
  "visualTheme.cobalt": "코발트",
  "visualTheme.amber": "앰버",
  "visualTheme.iris": "아이리스",
  "visualTheme.rose": "로즈",
  "visualTheme.forest": "포레스트",
  "visualTheme.nord": "프로스트",
  "visualTheme.graphite": "그래파이트",
  "visualTheme.legacy": "레거시",
});

addLocale("es", "en", {
  "document.title": "Barra de menús de Toki",
  "action.settings": "Ajustes",
  "action.refresh": "Informar uso local y actualizar",
  "action.refreshBlocked": "El informe sigue en curso",
  "action.daily": "Ejecutar rutina diaria",
  "action.dailyRunning": "La rutina diaria sigue en curso",
  "action.close": "Cerrar",
  "header.loading": "cargando…",
  "header.chat.one": "{count} chat",
  "header.chat.other": "{count} chats",
  "header.messages": "{count} mensajes",
  "header.tokens": "{count} tokens",
  "header.plan.one": "{count} plan",
  "header.plan.other": "{count} planes",
  "header.companion": "asistente de barra de menús",
  "status.noPlans": "sin planes",
  "status.quota": "{percent}% de cuota",
  "status.allGood": "todo bien",
  "status.notConfigured": "sin configurar",
  "status.notRunning": "no se está ejecutando",
  "status.apiKeyMode": "modo API key",
  "tokens.today": "Hoy",
  "tokens.sevenDays": "7 días",
  "tokens.allTime": "Todo",
  "provider.none": "Aún no se detectaron proveedores de plan.",
  "source.chatgpt": "vía ChatGPT",
  "source.claudeApi": "vía Claude API",
  "heatmap.title": "Actividad",
  "heatmap.yearAria": "Año calendario del heatmap",
  "heatmap.yearPlaceholder": "Año",
  "heatmap.activeDays": "{count} días activos",
  "heatmap.noUsage": "Sin uso aún",
  "heatmap.less": "Menos",
  "heatmap.more": "Más",
  "errors.title": "Requiere atención",
  "cold.retry": "Reintentar",
  "footer.snapshot": "snapshot {age}",
  "time.justNow": "ahora",
  "time.minutesAgo": "hace {count} min",
  "time.hoursAgo": "hace {count} h",
  "settings.title": "Ajustes",
  "settings.appearance": "Apariencia",
  "settings.appearanceTheme": "Tema de apariencia",
  "settings.visualDesign": "Estilo de interfaz",
  "settings.visualTheme": "Tema visual",
  "settings.language": "Idioma",
  "settings.theme.system": "Sistema",
  "settings.theme.light": "Claro",
  "settings.theme.dark": "Oscuro",
  "settings.dailyHeatmap": "Mapa de calor diario",
  "settings.data": "Datos",
  "settings.providerOrder": "Orden de proveedores",
  "context.reportRefresh": "Informar y actualizar",
  "context.quit": "Salir",
  "visualTheme.default": "Predeterminado",
  "visualTheme.cobalt": "Cobalto",
  "visualTheme.amber": "Ámbar",
  "visualTheme.iris": "Iris",
  "visualTheme.rose": "Rosa",
  "visualTheme.forest": "Bosque",
  "visualTheme.nord": "Escarcha",
  "visualTheme.graphite": "Grafito",
  "visualTheme.legacy": "Legacy",
});

addLocale("fr", "en", {
  "document.title": "Barre de menus Toki",
  "action.settings": "Réglages",
  "action.refresh": "Envoyer l'usage local et actualiser",
  "action.refreshBlocked": "L'envoi est encore en cours",
  "action.daily": "Exécuter la routine quotidienne",
  "action.dailyRunning": "La routine quotidienne est encore en cours",
  "action.close": "Fermer",
  "header.loading": "chargement…",
  "header.chat.one": "{count} conversation",
  "header.chat.other": "{count} conversations",
  "header.messages": "{count} messages",
  "header.plan.one": "{count} formule",
  "header.plan.other": "{count} formules",
  "header.companion": "assistant de barre de menus",
  "status.noPlans": "aucune formule",
  "status.quota": "{percent}% de quota",
  "status.allGood": "tout va bien",
  "status.notConfigured": "non configuré",
  "status.notRunning": "non lancé",
  "status.apiKeyMode": "mode clé API",
  "tokens.today": "Aujourd'hui",
  "tokens.sevenDays": "7 jours",
  "tokens.allTime": "Total",
  "provider.none": "Aucun fournisseur de formule détecté pour le moment.",
  "source.chatgpt": "via ChatGPT",
  "source.claudeApi": "via Claude API",
  "heatmap.title": "Activité",
  "heatmap.yearAria": "Année calendaire de la heatmap",
  "heatmap.yearPlaceholder": "Année",
  "heatmap.activeDays": "{count} jours actifs",
  "heatmap.noUsage": "Aucun usage pour le moment",
  "heatmap.less": "Moins",
  "heatmap.more": "Plus",
  "errors.title": "Attention requise",
  "cold.retry": "Réessayer",
  "time.justNow": "à l'instant",
  "time.minutesAgo": "il y a {count} min",
  "time.hoursAgo": "il y a {count} h",
  "settings.title": "Réglages",
  "settings.appearance": "Apparence",
  "settings.appearanceTheme": "Thème d'apparence",
  "settings.visualDesign": "Style d'interface",
  "settings.visualTheme": "Thème visuel",
  "settings.language": "Langue",
  "settings.theme.system": "Système",
  "settings.theme.light": "Clair",
  "settings.theme.dark": "Sombre",
  "settings.dailyHeatmap": "Carte quotidienne",
  "settings.data": "Données",
  "settings.providerOrder": "Ordre des fournisseurs",
  "context.reportRefresh": "Envoyer et actualiser",
  "context.quit": "Quitter",
  "visualTheme.default": "Par défaut",
  "visualTheme.cobalt": "Cobalt",
  "visualTheme.amber": "Ambre",
  "visualTheme.iris": "Iris",
  "visualTheme.rose": "Rose",
  "visualTheme.forest": "Forêt",
  "visualTheme.nord": "Givre",
  "visualTheme.graphite": "Graphite",
  "visualTheme.legacy": "Legacy",
});

addLocale("de", "en", {
  "document.title": "Toki-Menüleiste",
  "action.settings": "Einstellungen",
  "action.refresh": "Lokale Nutzung melden und aktualisieren",
  "action.refreshBlocked": "Bericht läuft noch",
  "action.daily": "Tägliche Routine ausführen",
  "action.dailyRunning": "Tägliche Routine läuft noch",
  "action.close": "Schließen",
  "header.loading": "lädt…",
  "header.chat.one": "{count} Chat",
  "header.chat.other": "{count} Chats",
  "header.messages": "{count} Nachrichten",
  "header.plan.one": "{count} Plan",
  "header.plan.other": "{count} Pläne",
  "header.companion": "Menüleisten-Assistent",
  "status.noPlans": "keine Pläne",
  "status.quota": "{percent}% Kontingent",
  "status.allGood": "alles gut",
  "status.notConfigured": "nicht konfiguriert",
  "status.notRunning": "läuft nicht",
  "status.apiKeyMode": "API-Key-Modus",
  "tokens.today": "Heute",
  "tokens.sevenDays": "7 Tage",
  "tokens.allTime": "Gesamt",
  "provider.none": "Noch keine Plananbieter erkannt.",
  "source.chatgpt": "über ChatGPT",
  "source.claudeApi": "über Claude API",
  "heatmap.title": "Aktivität",
  "heatmap.yearAria": "Heatmap-Kalenderjahr",
  "heatmap.yearPlaceholder": "Jahr",
  "heatmap.activeDays": "{count} aktive Tage",
  "heatmap.noUsage": "Noch keine Nutzung",
  "heatmap.less": "Weniger",
  "heatmap.more": "Mehr",
  "errors.title": "Aufmerksamkeit erforderlich",
  "cold.retry": "Erneut versuchen",
  "time.justNow": "gerade eben",
  "time.minutesAgo": "vor {count} Min.",
  "time.hoursAgo": "vor {count} Std.",
  "settings.title": "Einstellungen",
  "settings.appearance": "Darstellung",
  "settings.appearanceTheme": "Darstellungsmodus",
  "settings.visualDesign": "Oberflächenstil",
  "settings.visualTheme": "Visuelles Theme",
  "settings.language": "Sprache",
  "settings.theme.system": "System",
  "settings.theme.light": "Hell",
  "settings.theme.dark": "Dunkel",
  "settings.dailyHeatmap": "Tägliche Heatmap",
  "settings.data": "Daten",
  "settings.providerOrder": "Anbieterreihenfolge",
  "context.reportRefresh": "Melden und aktualisieren",
  "context.quit": "Beenden",
  "visualTheme.default": "Standard",
  "visualTheme.cobalt": "Kobalt",
  "visualTheme.amber": "Bernstein",
  "visualTheme.iris": "Iris",
  "visualTheme.rose": "Rosé",
  "visualTheme.forest": "Wald",
  "visualTheme.nord": "Frost",
  "visualTheme.graphite": "Graphit",
  "visualTheme.legacy": "Legacy",
});

addLocale("pt", "en", {
  "document.title": "Barra de menu Toki",
  "action.settings": "Configurações",
  "action.refresh": "Enviar uso local e atualizar",
  "action.refreshBlocked": "O envio ainda está em andamento",
  "action.daily": "Executar rotina diária",
  "action.dailyRunning": "A rotina diária ainda está em andamento",
  "action.close": "Fechar",
  "header.loading": "carregando…",
  "header.chat.one": "{count} conversa",
  "header.chat.other": "{count} conversas",
  "header.messages": "{count} mensagens",
  "header.plan.one": "{count} plano",
  "header.plan.other": "{count} planos",
  "header.companion": "assistente da barra de menu",
  "status.noPlans": "sem planos",
  "status.quota": "{percent}% de cota",
  "status.allGood": "tudo certo",
  "status.notConfigured": "não configurado",
  "status.notRunning": "não está em execução",
  "tokens.today": "Hoje",
  "tokens.sevenDays": "7 dias",
  "tokens.allTime": "Tudo",
  "provider.none": "Nenhum provedor de plano detectado ainda.",
  "source.chatgpt": "via ChatGPT",
  "source.claudeApi": "via Claude API",
  "heatmap.title": "Atividade",
  "heatmap.yearAria": "Ano calendário do heatmap",
  "heatmap.yearPlaceholder": "Ano",
  "heatmap.activeDays": "{count} dias ativos",
  "heatmap.noUsage": "Ainda sem uso",
  "heatmap.less": "Menos",
  "heatmap.more": "Mais",
  "errors.title": "Precisa de atenção",
  "cold.retry": "Tentar novamente",
  "time.justNow": "agora",
  "time.minutesAgo": "há {count} min",
  "time.hoursAgo": "há {count} h",
  "settings.title": "Configurações",
  "settings.appearance": "Aparência",
  "settings.visualDesign": "Estilo da interface",
  "settings.visualTheme": "Tema visual",
  "settings.language": "Idioma",
  "settings.theme.system": "Sistema",
  "settings.theme.light": "Claro",
  "settings.theme.dark": "Escuro",
  "settings.dailyHeatmap": "Mapa diário",
  "settings.data": "Dados",
  "context.reportRefresh": "Enviar e atualizar",
  "context.quit": "Sair",
  "visualTheme.default": "Padrão",
  "visualTheme.cobalt": "Cobalto",
  "visualTheme.amber": "Âmbar",
  "visualTheme.iris": "Íris",
  "visualTheme.rose": "Rosa",
  "visualTheme.forest": "Floresta",
  "visualTheme.nord": "Gelo",
  "visualTheme.graphite": "Grafite",
  "visualTheme.legacy": "Legacy",
});

addLocale("ru", "en", {
  "document.title": "Toki в строке меню",
  "action.settings": "Настройки",
  "action.refresh": "Отправить локальное использование и обновить",
  "action.refreshBlocked": "Отправка еще выполняется",
  "action.daily": "Выполнить ежедневную рутину",
  "action.dailyRunning": "Ежедневная рутина еще выполняется",
  "action.close": "Закрыть",
  "header.loading": "загрузка…",
  "header.chat.one": "{count} чат",
  "header.chat.other": "{count} чатов",
  "header.messages": "{count} сообщений",
  "header.plan.one": "{count} план",
  "header.plan.other": "{count} планов",
  "header.companion": "помощник строки меню",
  "status.noPlans": "нет планов",
  "status.quota": "{percent}% квоты",
  "status.allGood": "все хорошо",
  "status.notConfigured": "не настроено",
  "status.notRunning": "не запущено",
  "tokens.today": "Сегодня",
  "tokens.sevenDays": "7 дней",
  "tokens.allTime": "Все время",
  "provider.none": "Поставщики планов пока не обнаружены.",
  "source.chatgpt": "через ChatGPT",
  "source.claudeApi": "через Claude API",
  "heatmap.title": "Активность",
  "heatmap.yearAria": "Календарный год теплокарты",
  "heatmap.yearPlaceholder": "Год",
  "heatmap.activeDays": "{count} активных дней",
  "heatmap.noUsage": "Пока нет использования",
  "heatmap.less": "Меньше",
  "heatmap.more": "Больше",
  "errors.title": "Требуется внимание",
  "cold.retry": "Повторить",
  "time.justNow": "только что",
  "time.minutesAgo": "{count} мин назад",
  "time.hoursAgo": "{count} ч назад",
  "settings.title": "Настройки",
  "settings.appearance": "Внешний вид",
  "settings.visualDesign": "Стиль интерфейса",
  "settings.visualTheme": "Визуальная тема",
  "settings.language": "Язык",
  "settings.theme.system": "Система",
  "settings.theme.light": "Светлая",
  "settings.theme.dark": "Темная",
  "settings.dailyHeatmap": "Дневная теплокарта",
  "settings.data": "Данные",
  "context.reportRefresh": "Отправить и обновить",
  "context.quit": "Выйти",
  "visualTheme.default": "По умолчанию",
  "visualTheme.cobalt": "Кобальт",
  "visualTheme.amber": "Янтарь",
  "visualTheme.iris": "Ирис",
  "visualTheme.rose": "Роза",
  "visualTheme.forest": "Лес",
  "visualTheme.nord": "Иней",
  "visualTheme.graphite": "Графит",
  "visualTheme.legacy": "Legacy",
});

addLocale("it", "en", {
  "document.title": "Barra menu Toki",
  "action.settings": "Impostazioni",
  "action.refresh": "Invia uso locale e aggiorna",
  "action.refreshBlocked": "Invio ancora in corso",
  "action.daily": "Esegui routine giornaliera",
  "action.dailyRunning": "La routine giornaliera è ancora in corso",
  "action.close": "Chiudi",
  "header.loading": "caricamento…",
  "header.chat.one": "{count} chat",
  "header.chat.other": "{count} chat",
  "header.messages": "{count} messaggi",
  "header.plan.one": "{count} piano",
  "header.plan.other": "{count} piani",
  "header.companion": "assistente barra menu",
  "status.noPlans": "nessun piano",
  "status.quota": "{percent}% quota",
  "status.allGood": "tutto ok",
  "status.notConfigured": "non configurato",
  "status.notRunning": "non in esecuzione",
  "tokens.today": "Oggi",
  "tokens.sevenDays": "7 giorni",
  "tokens.allTime": "Totale",
  "provider.none": "Nessun provider di piano rilevato.",
  "source.chatgpt": "via ChatGPT",
  "source.claudeApi": "via Claude API",
  "heatmap.title": "Attività",
  "heatmap.yearAria": "Anno calendario della heatmap",
  "heatmap.yearPlaceholder": "Anno",
  "heatmap.activeDays": "{count} giorni attivi",
  "heatmap.noUsage": "Ancora nessun uso",
  "heatmap.less": "Meno",
  "heatmap.more": "Più",
  "errors.title": "Richiede attenzione",
  "cold.retry": "Riprova",
  "time.justNow": "adesso",
  "time.minutesAgo": "{count} min fa",
  "time.hoursAgo": "{count} h fa",
  "settings.title": "Impostazioni",
  "settings.appearance": "Aspetto",
  "settings.visualDesign": "Stile interfaccia",
  "settings.visualTheme": "Tema visivo",
  "settings.language": "Lingua",
  "settings.theme.system": "Sistema",
  "settings.theme.light": "Chiaro",
  "settings.theme.dark": "Scuro",
  "settings.dailyHeatmap": "Heatmap giornaliera",
  "settings.data": "Dati",
  "context.reportRefresh": "Invia e aggiorna",
  "context.quit": "Esci",
  "visualTheme.default": "Predefinito",
  "visualTheme.cobalt": "Cobalto",
  "visualTheme.amber": "Ambra",
  "visualTheme.iris": "Iris",
  "visualTheme.rose": "Rosa",
  "visualTheme.forest": "Foresta",
  "visualTheme.nord": "Gelo",
  "visualTheme.graphite": "Grafite",
  "visualTheme.legacy": "Legacy",
});

const TOKENSCOPE_LOCALE_PATCHES = {
  zh: {
    "action.screenshot": "复制完整截图",
    "tokens.cached": "缓存",
    "tokens.new": "新增",
    "tokens.cachedPercent": "缓存 {percent}%",
    "tokens.total": "总 Tokens",
    "tokens.estimatedCost": "估算费用",
    "dashboard.usageRange": "用量周期",
    "breakdown.mcpSessions": "MCP 会话",
    "settings.providerQuota": "服务额度",
    "settings.quotaSemanticsHelp": "选择额度卡片显示剩余额度还是已用额度。",
    "settings.integrations": "集成",
    "settings.thresholdHelp": "告警颜色始终按已用额度计算，即使首页额度数值显示剩余。",
    "settings.envModeHelp": "读取 DECADE_CLAUDE_OAUTH_TOKEN。",
    "settings.antigravityBaseUrl": "AntiGravity Base URL",
    "settings.antigravityCsrf": "AntiGravity CSRF",
    "settings.activeToken": "已有 token",
    "settings.manualToken": "手动 token",
    "settings.clearAntigravityCsrf": "清除 AntiGravity CSRF",
    "settings.antigravityManualHelp": "使用本机回环地址。",
    "settings.antigravityDiscovery": "AntiGravity 本地发现",
    "settings.antigravityDiscoveryHelp": "自动发现本地额度服务。",
    "toast.screenshotCopied": "截图已复制到剪贴板",
    "toast.screenshotFailed": "截图复制失败",
    "toast.screenshotUnavailable": "截图只能在菜单栏 App 中使用。",
  },
  "zh-hant": {
    "action.screenshot": "複製完整截圖",
    "tokens.cached": "快取",
    "tokens.new": "新增",
    "tokens.cachedPercent": "快取 {percent}%",
    "tokens.total": "總 Tokens",
    "tokens.estimatedCost": "估算費用",
    "dashboard.usageRange": "用量週期",
    "period.day": "日",
    "period.week": "週",
    "period.month": "月",
    "period.all": "全部",
    "breakdown.noData": "本週期暫無用量",
    "breakdown.tokensByModel": "依模型統計 TOKENS",
    "breakdown.costByModel": "依模型統計費用",
    "breakdown.mcpSessions": "MCP 會話",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "來源會話",
    "breakdown.sourceTokens": "來源 TOKENS",
    "breakdown.skillCalls": "技能呼叫",
    "breakdown.skillTokens": "技能 TOKENS",
    "breakdown.server.one": "1 個服務",
    "breakdown.server.other": "{count} 個服務",
    "breakdown.source.one": "1 個來源",
    "breakdown.source.other": "{count} 個來源",
    "breakdown.skill.one": "1 個技能",
    "breakdown.skill.other": "{count} 個技能",
    "stats.requests": "請求數",
    "stats.costTrend": "費用趨勢",
    "stats.sessions.one": "1 個會話",
    "stats.sessions.other": "{count} 個會話",
    "stats.allTime": "全部時間",
    "stats.lastRange": "最近 {range}",
    "quotaSemantics.used": "已用",
    "quotaSemantics.remaining": "剩餘",
    "quotaSemantics.title": "Provider 額度顯示 {value}",
    "settings.providerQuota": "服務額度",
    "settings.quotaSemanticsHelp": "選擇額度卡片顯示剩餘額度或已用額度。",
    "settings.integrations": "整合",
    "settings.thresholdHelp": "警示顏色一律按已用額度計算，即使首頁額度數值顯示剩餘。",
    "settings.envModeHelp": "讀取 DECADE_CLAUDE_OAUTH_TOKEN。",
    "settings.antigravityBaseUrl": "AntiGravity Base URL",
    "settings.antigravityCsrf": "AntiGravity CSRF",
    "settings.activeToken": "已有 token",
    "settings.manualToken": "手動 token",
    "settings.clearAntigravityCsrf": "清除 AntiGravity CSRF",
    "settings.antigravityManualHelp": "使用本機回環位址。",
    "settings.antigravityDiscovery": "AntiGravity 本機探索",
    "settings.antigravityDiscoveryHelp": "自動尋找本機額度服務。",
    "toast.screenshotCopied": "截圖已複製到剪貼簿",
    "toast.screenshotFailed": "截圖複製失敗",
    "toast.screenshotUnavailable": "截圖只能在選單列 App 中使用。",
  },
  ja: {
    "action.screenshot": "全体スクリーンショットをコピー",
    "tokens.cached": "キャッシュ",
    "tokens.new": "新規",
    "tokens.cachedPercent": "キャッシュ {percent}%",
    "tokens.total": "合計 Tokens",
    "breakdown.mcpSessions": "MCP セッション",
    "breakdown.sourceSessions": "ソース別セッション",
    "breakdown.sourceTokens": "ソース別 TOKENS",
    "breakdown.source.one": "1 ソース",
    "breakdown.source.other": "{count} ソース",
    "quotaSemantics.used": "使用済み",
    "quotaSemantics.remaining": "残り",
    "quotaSemantics.title": "Provider quota の表示値: {value}",
    "settings.providerQuota": "サービス quota",
    "settings.integrations": "連携",
    "toast.screenshotCopied": "スクリーンショットをクリップボードにコピーしました",
    "toast.screenshotFailed": "スクリーンショットのコピーに失敗しました",
    "toast.screenshotUnavailable": "スクリーンショットはメニューバー App でのみ利用できます。",
  },
  ko: {
    "action.screenshot": "전체 스크린샷 복사",
    "tokens.cached": "캐시",
    "tokens.new": "신규",
    "tokens.cachedPercent": "{percent}% 캐시",
    "tokens.total": "총 Tokens",
    "tokens.estimatedCost": "예상 비용",
    "dashboard.usageRange": "사용 기간",
    "period.day": "일",
    "period.week": "주",
    "period.month": "월",
    "period.all": "전체",
    "breakdown.more": "+{count}개 더",
    "breakdown.showLess": "접기",
    "breakdown.noData": "이 기간에 사용량이 없습니다",
    "breakdown.tokensByModel": "모델별 TOKENS",
    "breakdown.costByModel": "모델별 비용",
    "breakdown.mcpSessions": "MCP 세션",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "소스 세션",
    "breakdown.sourceTokens": "소스 TOKENS",
    "breakdown.skillCalls": "스킬 호출",
    "breakdown.skillTokens": "스킬 TOKENS",
    "breakdown.server.one": "서버 1개",
    "breakdown.server.other": "서버 {count}개",
    "breakdown.source.one": "소스 1개",
    "breakdown.source.other": "소스 {count}개",
    "breakdown.skill.one": "스킬 1개",
    "breakdown.skill.other": "스킬 {count}개",
    "cost.unpriced.one": "가격 데이터가 없는 모델 1개(비용 미계산):",
    "cost.unpriced.other": "가격 데이터가 없는 모델 {count}개(비용 미계산):",
    "stats.requests": "요청",
    "stats.costTrend": "비용 추이",
    "stats.sessions.one": "세션 1개",
    "stats.sessions.other": "세션 {count}개",
    "stats.allTime": "전체 기간",
    "stats.lastRange": "최근 {range}",
    "quotaSemantics.used": "사용",
    "quotaSemantics.remaining": "남음",
    "quotaSemantics.title": "Provider 할당량 표시: {value}",
    "settings.providerQuota": "서비스 할당량",
    "settings.quotaSemanticsHelp": "할당량 카드에 남은 양 또는 사용량 중 무엇을 표시할지 선택합니다.",
    "settings.integrations": "연동",
    "settings.thresholdHelp": "할당량 값이 남음이어도 경고 색상은 항상 사용량 기준입니다.",
    "settings.envModeHelp": "DECADE_CLAUDE_OAUTH_TOKEN을 읽습니다.",
    "settings.antigravityBaseUrl": "AntiGravity base URL",
    "settings.antigravityCsrf": "AntiGravity CSRF",
    "settings.activeToken": "활성 token",
    "settings.manualToken": "수동 token",
    "settings.clearAntigravityCsrf": "AntiGravity CSRF 지우기",
    "settings.antigravityManualHelp": "로컬 loopback URL을 사용합니다.",
    "settings.antigravityDiscovery": "AntiGravity 로컬 검색",
    "settings.antigravityDiscoveryHelp": "로컬 할당량 서비스를 자동 검색합니다.",
    "toast.screenshotCopied": "스크린샷을 클립보드에 복사했습니다",
    "toast.screenshotFailed": "스크린샷 복사 실패",
    "toast.screenshotUnavailable": "스크린샷은 메뉴 막대 App에서만 사용할 수 있습니다.",
  },
  es: {
    "action.screenshot": "Copiar captura completa",
    "tokens.cached": "En caché",
    "tokens.new": "Nuevos",
    "tokens.cachedPercent": "{percent}% en caché",
    "tokens.total": "Tokens totales",
    "tokens.estimatedCost": "Coste est.",
    "dashboard.usageRange": "Periodo de uso",
    "period.day": "Día",
    "period.week": "Semana",
    "period.month": "Mes",
    "period.all": "Todo",
    "breakdown.more": "+{count} más",
    "breakdown.showLess": "mostrar menos",
    "breakdown.noData": "Sin datos en este periodo",
    "breakdown.tokensByModel": "TOKENS POR MODELO",
    "breakdown.costByModel": "COSTE POR MODELO",
    "breakdown.mcpSessions": "SESIONES MCP",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "SESIONES POR FUENTE",
    "breakdown.sourceTokens": "TOKENS POR FUENTE",
    "breakdown.skillCalls": "LLAMADAS DE SKILL",
    "breakdown.skillTokens": "TOKENS DE SKILL",
    "breakdown.server.one": "1 servidor",
    "breakdown.server.other": "{count} servidores",
    "breakdown.source.one": "1 fuente",
    "breakdown.source.other": "{count} fuentes",
    "breakdown.skill.one": "1 skill",
    "breakdown.skill.other": "{count} skills",
    "cost.unpriced.one": "1 modelo sin datos de precio (coste no contado):",
    "cost.unpriced.other": "{count} modelos sin datos de precio (coste no contado):",
    "stats.requests": "SOLICITUDES",
    "stats.costTrend": "TENDENCIA DE COSTE",
    "stats.sessions.one": "1 sesión",
    "stats.sessions.other": "{count} sesiones",
    "stats.allTime": "todo el tiempo",
    "stats.lastRange": "últimos {range}",
    "quotaSemantics.used": "USADO",
    "quotaSemantics.remaining": "RESTANTE",
    "quotaSemantics.title": "La cuota de provider muestra {value}",
    "settings.providerQuota": "Cuota de servicio",
    "settings.quotaSemanticsHelp": "Elige si las tarjetas de cuota muestran restante o usado.",
    "settings.integrations": "Integraciones",
    "settings.thresholdHelp": "Los colores de alerta siempre usan la cuota usada, aunque el valor muestre restante.",
    "settings.envModeHelp": "Lee DECADE_CLAUDE_OAUTH_TOKEN.",
    "settings.antigravityBaseUrl": "URL base de AntiGravity",
    "settings.antigravityCsrf": "CSRF de AntiGravity",
    "settings.activeToken": "token activo",
    "settings.manualToken": "token manual",
    "settings.clearAntigravityCsrf": "Borrar CSRF de AntiGravity",
    "settings.antigravityManualHelp": "Usa una URL loopback local.",
    "settings.antigravityDiscovery": "Detección local de AntiGravity",
    "settings.antigravityDiscoveryHelp": "Detecta servicios de cuota locales.",
    "toast.screenshotCopied": "Captura copiada al portapapeles",
    "toast.screenshotFailed": "Error al copiar la captura",
    "toast.screenshotUnavailable": "La captura solo está disponible en la app de barra de menús.",
  },
  fr: {
    "action.screenshot": "Copier la capture complète",
    "tokens.cached": "En cache",
    "tokens.new": "Nouveaux",
    "tokens.cachedPercent": "{percent}% en cache",
    "tokens.total": "Tokens totaux",
    "tokens.estimatedCost": "Coût estimé",
    "dashboard.usageRange": "Période d'usage",
    "period.day": "Jour",
    "period.week": "Semaine",
    "period.month": "Mois",
    "period.all": "Tout",
    "breakdown.more": "+{count} de plus",
    "breakdown.showLess": "réduire",
    "breakdown.noData": "Aucune donnée sur cette période",
    "breakdown.tokensByModel": "TOKENS PAR MODÈLE",
    "breakdown.costByModel": "COÛT PAR MODÈLE",
    "breakdown.mcpSessions": "SESSIONS MCP",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "SESSIONS PAR SOURCE",
    "breakdown.sourceTokens": "TOKENS PAR SOURCE",
    "breakdown.skillCalls": "APPELS SKILL",
    "breakdown.skillTokens": "TOKENS SKILL",
    "breakdown.server.one": "1 serveur",
    "breakdown.server.other": "{count} serveurs",
    "breakdown.source.one": "1 source",
    "breakdown.source.other": "{count} sources",
    "breakdown.skill.one": "1 skill",
    "breakdown.skill.other": "{count} skills",
    "cost.unpriced.one": "1 modèle sans données de prix (coût non compté) :",
    "cost.unpriced.other": "{count} modèles sans données de prix (coût non compté) :",
    "stats.requests": "REQUÊTES",
    "stats.costTrend": "TENDANCE DU COÛT",
    "stats.sessions.one": "1 session",
    "stats.sessions.other": "{count} sessions",
    "stats.allTime": "tout le temps",
    "stats.lastRange": "{range} derniers",
    "quotaSemantics.used": "UTILISÉ",
    "quotaSemantics.remaining": "RESTANT",
    "quotaSemantics.title": "Les quotas provider affichent {value}",
    "settings.providerQuota": "Quota de service",
    "settings.quotaSemanticsHelp": "Choisissez si les cartes de quota affichent le restant ou l'utilisé.",
    "settings.integrations": "Intégrations",
    "settings.thresholdHelp": "Les couleurs d'alerte utilisent toujours le quota utilisé, même si la valeur affiche restant.",
    "settings.envModeHelp": "Lit DECADE_CLAUDE_OAUTH_TOKEN.",
    "settings.antigravityBaseUrl": "URL de base AntiGravity",
    "settings.antigravityCsrf": "CSRF AntiGravity",
    "settings.activeToken": "token actif",
    "settings.manualToken": "token manuel",
    "settings.clearAntigravityCsrf": "Effacer le CSRF AntiGravity",
    "settings.antigravityManualHelp": "Utilise une URL loopback locale.",
    "settings.antigravityDiscovery": "Détection locale AntiGravity",
    "settings.antigravityDiscoveryHelp": "Détecte les services de quota locaux.",
    "toast.screenshotCopied": "Capture copiée dans le presse-papiers",
    "toast.screenshotFailed": "Échec de la copie de capture",
    "toast.screenshotUnavailable": "La capture est disponible uniquement dans l'app de barre de menus.",
  },
  de: {
    "action.screenshot": "Vollständigen Screenshot kopieren",
    "tokens.cached": "Cache",
    "tokens.new": "Neu",
    "tokens.cachedPercent": "{percent}% Cache",
    "tokens.total": "Tokens gesamt",
    "tokens.estimatedCost": "Gesch. Kosten",
    "dashboard.usageRange": "Nutzungszeitraum",
    "period.day": "Tag",
    "period.week": "Woche",
    "period.month": "Monat",
    "period.all": "Alle",
    "breakdown.more": "+{count} mehr",
    "breakdown.showLess": "weniger anzeigen",
    "breakdown.noData": "Keine Daten in diesem Zeitraum",
    "breakdown.tokensByModel": "TOKENS NACH MODELL",
    "breakdown.costByModel": "KOSTEN NACH MODELL",
    "breakdown.mcpSessions": "MCP-SESSIONS",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "SOURCE-SESSIONS",
    "breakdown.sourceTokens": "SOURCE TOKENS",
    "breakdown.skillCalls": "SKILL-AUFRUFE",
    "breakdown.skillTokens": "SKILL-TOKENS",
    "breakdown.server.one": "1 Server",
    "breakdown.server.other": "{count} Server",
    "breakdown.source.one": "1 Source",
    "breakdown.source.other": "{count} Sources",
    "breakdown.skill.one": "1 Skill",
    "breakdown.skill.other": "{count} Skills",
    "cost.unpriced.one": "1 Modell ohne Preisdaten (Kosten nicht gezählt):",
    "cost.unpriced.other": "{count} Modelle ohne Preisdaten (Kosten nicht gezählt):",
    "stats.requests": "ANFRAGEN",
    "stats.costTrend": "KOSTENTREND",
    "stats.sessions.one": "1 Session",
    "stats.sessions.other": "{count} Sessions",
    "stats.allTime": "gesamt",
    "stats.lastRange": "letzte {range}",
    "quotaSemantics.used": "GENUTZT",
    "quotaSemantics.remaining": "REST",
    "quotaSemantics.title": "Provider-Kontingente zeigen {value}",
    "settings.providerQuota": "Service-Kontingent",
    "settings.quotaSemanticsHelp": "Wählen Sie, ob Kontingentkarten verbleibendes oder genutztes Kontingent zeigen.",
    "settings.integrations": "Integrationen",
    "settings.thresholdHelp": "Warnfarben basieren immer auf genutztem Kontingent, auch wenn der Wert Rest zeigt.",
    "settings.envModeHelp": "Liest DECADE_CLAUDE_OAUTH_TOKEN.",
    "settings.antigravityBaseUrl": "AntiGravity-Basis-URL",
    "settings.antigravityCsrf": "AntiGravity-CSRF",
    "settings.activeToken": "aktiver Token",
    "settings.manualToken": "manueller Token",
    "settings.clearAntigravityCsrf": "AntiGravity-CSRF löschen",
    "settings.antigravityManualHelp": "Verwendet eine lokale Loopback-URL.",
    "settings.antigravityDiscovery": "Lokale AntiGravity-Erkennung",
    "settings.antigravityDiscoveryHelp": "Findet lokale Kontingentdienste automatisch.",
    "toast.screenshotCopied": "Screenshot in die Zwischenablage kopiert",
    "toast.screenshotFailed": "Screenshot konnte nicht kopiert werden",
    "toast.screenshotUnavailable": "Screenshot ist nur in der Menüleisten-App verfügbar.",
  },
  pt: {
    "action.screenshot": "Copiar captura completa",
    "tokens.cached": "Em cache",
    "tokens.new": "Novos",
    "tokens.cachedPercent": "{percent}% em cache",
    "tokens.total": "Tokens totais",
    "tokens.estimatedCost": "Custo est.",
    "dashboard.usageRange": "Período de uso",
    "period.day": "Dia",
    "period.week": "Semana",
    "period.month": "Mês",
    "period.all": "Tudo",
    "breakdown.more": "+{count} mais",
    "breakdown.showLess": "mostrar menos",
    "breakdown.noData": "Sem dados neste período",
    "breakdown.tokensByModel": "TOKENS POR MODELO",
    "breakdown.costByModel": "CUSTO POR MODELO",
    "breakdown.mcpSessions": "SESSÕES MCP",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "SESSÕES POR FONTE",
    "breakdown.sourceTokens": "TOKENS POR FONTE",
    "breakdown.skillCalls": "CHAMADAS DE SKILL",
    "breakdown.skillTokens": "TOKENS DE SKILL",
    "breakdown.server.one": "1 servidor",
    "breakdown.server.other": "{count} servidores",
    "breakdown.source.one": "1 fonte",
    "breakdown.source.other": "{count} fontes",
    "breakdown.skill.one": "1 skill",
    "breakdown.skill.other": "{count} skills",
    "cost.unpriced.one": "1 modelo sem dados de preço (custo não contado):",
    "cost.unpriced.other": "{count} modelos sem dados de preço (custo não contado):",
    "stats.requests": "REQUISIÇÕES",
    "stats.costTrend": "TENDÊNCIA DE CUSTO",
    "stats.sessions.one": "1 sessão",
    "stats.sessions.other": "{count} sessões",
    "stats.allTime": "todo o período",
    "stats.lastRange": "últimos {range}",
    "quotaSemantics.used": "USADO",
    "quotaSemantics.remaining": "RESTANTE",
    "quotaSemantics.title": "A cota do provider mostra {value}",
    "settings.providerQuota": "Cota de serviço",
    "settings.quotaSemanticsHelp": "Escolha se os cartões de cota mostram restante ou usado.",
    "settings.integrations": "Integrações",
    "settings.thresholdHelp": "As cores de alerta sempre usam a cota usada, mesmo quando o valor mostra restante.",
    "settings.envModeHelp": "Lê DECADE_CLAUDE_OAUTH_TOKEN.",
    "settings.antigravityBaseUrl": "URL base do AntiGravity",
    "settings.antigravityCsrf": "CSRF do AntiGravity",
    "settings.activeToken": "token ativo",
    "settings.manualToken": "token manual",
    "settings.clearAntigravityCsrf": "Limpar CSRF do AntiGravity",
    "settings.antigravityManualHelp": "Usa uma URL loopback local.",
    "settings.antigravityDiscovery": "Descoberta local do AntiGravity",
    "settings.antigravityDiscoveryHelp": "Encontra serviços de cota locais.",
    "toast.screenshotCopied": "Captura copiada para a área de transferência",
    "toast.screenshotFailed": "Falha ao copiar captura",
    "toast.screenshotUnavailable": "Captura só está disponível no app da barra de menu.",
  },
  ru: {
    "action.screenshot": "Скопировать полный снимок",
    "tokens.cached": "Кэш",
    "tokens.new": "Новые",
    "tokens.cachedPercent": "{percent}% кэша",
    "tokens.total": "Всего tokens",
    "tokens.estimatedCost": "Оценка стоимости",
    "dashboard.usageRange": "Период использования",
    "period.day": "День",
    "period.week": "Неделя",
    "period.month": "Месяц",
    "period.all": "Все",
    "breakdown.more": "+{count} еще",
    "breakdown.showLess": "свернуть",
    "breakdown.noData": "Нет данных за этот период",
    "breakdown.tokensByModel": "TOKENS ПО МОДЕЛЯМ",
    "breakdown.costByModel": "СТОИМОСТЬ ПО МОДЕЛЯМ",
    "breakdown.mcpSessions": "MCP-СЕССИИ",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "СЕССИИ ПО ИСТОЧНИКАМ",
    "breakdown.sourceTokens": "TOKENS ПО ИСТОЧНИКАМ",
    "breakdown.skillCalls": "ВЫЗОВЫ SKILL",
    "breakdown.skillTokens": "ТОКЕНЫ SKILL",
    "breakdown.server.one": "1 сервер",
    "breakdown.server.other": "{count} серверов",
    "breakdown.source.one": "1 источник",
    "breakdown.source.other": "{count} источников",
    "breakdown.skill.one": "1 skill",
    "breakdown.skill.other": "{count} skills",
    "cost.unpriced.one": "1 модель без данных цены (стоимость не учтена):",
    "cost.unpriced.other": "{count} моделей без данных цены (стоимость не учтена):",
    "stats.requests": "ЗАПРОСЫ",
    "stats.costTrend": "ТРЕНД СТОИМОСТИ",
    "stats.sessions.one": "1 сессия",
    "stats.sessions.other": "{count} сессий",
    "stats.allTime": "за все время",
    "stats.lastRange": "последние {range}",
    "quotaSemantics.used": "ИСП.",
    "quotaSemantics.remaining": "ОСТАТОК",
    "quotaSemantics.title": "Квота provider показывает {value}",
    "settings.providerQuota": "Квота сервиса",
    "settings.quotaSemanticsHelp": "Выберите, показывать в карточках квоты остаток или использованное.",
    "settings.integrations": "Интеграции",
    "settings.thresholdHelp": "Цвета предупреждений всегда основаны на использованной квоте, даже если значение показывает остаток.",
    "settings.envModeHelp": "Читает DECADE_CLAUDE_OAUTH_TOKEN.",
    "settings.antigravityBaseUrl": "Base URL AntiGravity",
    "settings.antigravityCsrf": "CSRF AntiGravity",
    "settings.activeToken": "активный token",
    "settings.manualToken": "ручной token",
    "settings.clearAntigravityCsrf": "Очистить CSRF AntiGravity",
    "settings.antigravityManualHelp": "Использует локальный loopback URL.",
    "settings.antigravityDiscovery": "Локальное обнаружение AntiGravity",
    "settings.antigravityDiscoveryHelp": "Автоматически находит локальные сервисы квот.",
    "toast.screenshotCopied": "Снимок скопирован в буфер обмена",
    "toast.screenshotFailed": "Не удалось скопировать снимок",
    "toast.screenshotUnavailable": "Снимок доступен только в приложении строки меню.",
  },
  it: {
    "action.screenshot": "Copia screenshot completo",
    "tokens.cached": "Cache",
    "tokens.new": "Nuovi",
    "tokens.cachedPercent": "{percent}% cache",
    "tokens.total": "Token totali",
    "tokens.estimatedCost": "Costo stim.",
    "dashboard.usageRange": "Periodo di utilizzo",
    "period.day": "Giorno",
    "period.week": "Settimana",
    "period.month": "Mese",
    "period.all": "Tutto",
    "breakdown.more": "+{count} altri",
    "breakdown.showLess": "mostra meno",
    "breakdown.noData": "Nessun dato in questo periodo",
    "breakdown.tokensByModel": "TOKENS PER MODELLO",
    "breakdown.costByModel": "COSTO PER MODELLO",
    "breakdown.mcpSessions": "SESSIONI MCP",
    "breakdown.mcpTokens": "MCP TOKENS",
    "breakdown.sourceSessions": "SESSIONI PER FONTE",
    "breakdown.sourceTokens": "TOKENS PER FONTE",
    "breakdown.skillCalls": "CHIAMATE SKILL",
    "breakdown.skillTokens": "TOKEN SKILL",
    "breakdown.server.one": "1 server",
    "breakdown.server.other": "{count} server",
    "breakdown.source.one": "1 fonte",
    "breakdown.source.other": "{count} fonti",
    "breakdown.skill.one": "1 skill",
    "breakdown.skill.other": "{count} skill",
    "cost.unpriced.one": "1 modello senza dati di prezzo (costo non contato):",
    "cost.unpriced.other": "{count} modelli senza dati di prezzo (costo non contato):",
    "stats.requests": "RICHIESTE",
    "stats.costTrend": "ANDAMENTO COSTI",
    "stats.sessions.one": "1 sessione",
    "stats.sessions.other": "{count} sessioni",
    "stats.allTime": "tutto il periodo",
    "stats.lastRange": "ultimi {range}",
    "quotaSemantics.used": "USATO",
    "quotaSemantics.remaining": "RESIDUO",
    "quotaSemantics.title": "La quota provider mostra {value}",
    "settings.providerQuota": "Quota servizio",
    "settings.quotaSemanticsHelp": "Scegli se le card quota mostrano il restante o l'usato.",
    "settings.integrations": "Integrazioni",
    "settings.thresholdHelp": "I colori di avviso usano sempre la quota usata, anche quando il valore mostra residuo.",
    "settings.envModeHelp": "Legge DECADE_CLAUDE_OAUTH_TOKEN.",
    "settings.antigravityBaseUrl": "URL base AntiGravity",
    "settings.antigravityCsrf": "CSRF AntiGravity",
    "settings.activeToken": "token attivo",
    "settings.manualToken": "token manuale",
    "settings.clearAntigravityCsrf": "Cancella CSRF AntiGravity",
    "settings.antigravityManualHelp": "Usa un URL loopback locale.",
    "settings.antigravityDiscovery": "Rilevamento locale AntiGravity",
    "settings.antigravityDiscoveryHelp": "Trova automaticamente i servizi quota locali.",
    "toast.screenshotCopied": "Screenshot copiato negli appunti",
    "toast.screenshotFailed": "Copia screenshot non riuscita",
    "toast.screenshotUnavailable": "Screenshot disponibile solo nell'app barra menu.",
  },
};

for (const [code, entries] of Object.entries(TOKENSCOPE_LOCALE_PATCHES)) {
  Object.assign(I18N[code] || I18N.en, entries);
}

const MCP_EMPTY_LABELS = {
  en: "No MCP calls in this period",
  zh: "本周期暂无 MCP 调用",
  "zh-hant": "本週期暫無 MCP 呼叫",
  ja: "この期間の MCP 呼び出しはありません",
  ko: "이 기간에 MCP 호출이 없습니다",
  es: "No hay llamadas MCP en este periodo",
  fr: "Aucun appel MCP sur cette période",
  de: "Keine MCP-Aufrufe in diesem Zeitraum",
  pt: "Sem chamadas MCP neste período",
  ru: "Нет вызовов MCP за этот период",
  it: "Nessuna chiamata MCP in questo periodo",
};

const MCP_CALL_LABELS = {
  "zh-hant": "MCP 呼叫",
  ko: "MCP 호출",
  es: "LLAMADAS MCP",
  fr: "APPELS MCP",
  de: "MCP-AUFRUFE",
  pt: "CHAMADAS MCP",
  ru: "ВЫЗОВЫ MCP",
  it: "CHIAMATE MCP",
};

for (const [code, label] of Object.entries(MCP_EMPTY_LABELS)) {
  (I18N[code] || I18N.en)["breakdown.noMcpCalls"] = label;
}

for (const [code, label] of Object.entries(MCP_CALL_LABELS)) {
  (I18N[code] || I18N.en)["breakdown.mcpCalls"] = label;
}

const LIVE_SETTINGS_LOCALE_PATCHES = {
  zh: {
    "settings.combined": "同时显示",
    "tokens.tps": "TPS",
    "settings.hotkeyEnabledHelp": "在 macOS 任意位置切换菜单栏弹窗。",
    "statusMode.combined.title": "Token + 订阅",
    "statusMode.combined.detail": "同时显示 token 用量和订阅额度。",
    "statusMode.tps.title": "实时 TPS",
    "statusMode.tps.detail": "显示最近三分钟的输出 token 速率。",
    "liveRate.noData": "暂无实时 Token 速率数据",
    "liveRate.stale": "实时 Token 速率数据已过期",
    "liveRate.unavailable": "实时 Token 速率暂不可用",
    "settings.iconAnimation": "菜单栏图标动画",
    "settings.iconAnimationHelp": "随实时用量变化。",
    "settings.keepOnDesktop": "常驻桌面",
    "settings.keepOnDesktopHelp": "将面板常驻桌面。",
    "settings.launchAtLogin": "登录时启动",
    "settings.launchAtLoginHelp": "登录后自动启动。",
  },
  "zh-hant": {
    "settings.combined": "同時顯示",
    "tokens.tps": "TPS",
    "settings.hotkey": "彈窗快捷鍵",
    "settings.hotkeyEnabled": "使用快捷鍵開啟",
    "settings.hotkeyEnabledHelp": "可在 macOS 任意位置切換選單列彈窗。",
    "settings.hotkeyInput": "快捷鍵",
    "statusMode.combined.title": "Token + 訂閱",
    "statusMode.combined.detail": "同時顯示 token 用量與訂閱額度。",
    "statusMode.tps.title": "即時 TPS",
    "statusMode.tps.detail": "顯示最近三分鐘的輸出 token 速率。",
    "liveRate.noData": "暫無即時 token 速率資料",
    "liveRate.stale": "即時 token 速率已過期",
    "liveRate.unavailable": "即時 token 速率不可用",
    "settings.iconAnimation": "圖示動畫",
    "settings.iconAnimationHelp": "隨即時用量變化。",
    "settings.iconMotion": "狀態列圖示動態",
    "settings.iconShake": "隨即時 TPM 搖動",
    "settings.iconShakeHelp": "速度跟隨即時 TPM。",
    "settings.speedCurve": "TPM → FPS 曲線",
    "settings.speedCurveHelp": "調整五個 TPM 與 FPS 節點。",
    "settings.resetCurve": "重設曲線",
    "settings.previewCurve": "預覽曲線",
    "settings.stopPreview": "停止預覽",
    "settings.previewCurveHelp": "預覽 12 秒，不變更已儲存設定。",
    "providerHint.kimi_code": "預設隱藏",
    "settings.keepOnDesktop": "常駐桌面",
    "settings.keepOnDesktopHelp": "讓面板常駐桌面。",
    "settings.launchAtLogin": "登入時啟動",
    "settings.launchAtLoginHelp": "登入後自動啟動。",
  },
  ja: {
    "settings.combined": "同時表示",
    "tokens.tps": "TPS",
    "settings.hotkey": "ポップオーバーのショートカット",
    "settings.hotkeyEnabled": "ショートカットで開く",
    "settings.hotkeyEnabledHelp": "macOS のどこからでもメニューバーのポップオーバーを切り替えます。",
    "settings.hotkeyInput": "ショートカット",
    "statusMode.combined.title": "Token + サブスクリプション",
    "statusMode.combined.detail": "token 使用量とサブスクリプション quota を同時に表示します。",
    "statusMode.tps.title": "リアルタイム TPS",
    "statusMode.tps.detail": "直近 3 分間の出力 token 速度を表示します。",
    "liveRate.noData": "ライブ token レートのデータはまだありません",
    "liveRate.stale": "ライブ token レートが古くなっています",
    "liveRate.unavailable": "ライブ token レートを利用できません",
    "settings.iconAnimation": "アイコンアニメーション",
    "settings.iconAnimationHelp": "ライブ使用量に合わせて動きます。",
    "settings.keepOnDesktop": "デスクトップに固定",
    "settings.keepOnDesktopHelp": "パネルをデスクトップに固定します。",
    "settings.launchAtLogin": "ログイン時に起動",
    "settings.launchAtLoginHelp": "ログイン後に自動起動します。",
  },
  ko: {
    "settings.combined": "함께 표시",
    "tokens.tps": "TPS",
    "settings.hotkey": "팝오버 단축키",
    "settings.hotkeyEnabled": "단축키로 열기",
    "settings.hotkeyEnabledHelp": "macOS 어디서나 메뉴 막대 팝오버를 토글합니다.",
    "settings.hotkeyInput": "단축키",
    "statusMode.combined.title": "Token + 구독",
    "statusMode.combined.detail": "token 사용량과 구독 quota를 함께 표시합니다.",
    "statusMode.tps.title": "실시간 TPS",
    "statusMode.tps.detail": "최근 3분의 출력 token 속도를 표시합니다.",
    "liveRate.noData": "실시간 token 속도 데이터가 아직 없습니다",
    "liveRate.stale": "실시간 token 속도가 오래되었습니다",
    "liveRate.unavailable": "실시간 token 속도를 사용할 수 없습니다",
    "settings.iconAnimation": "아이콘 애니메이션",
    "settings.iconAnimationHelp": "실시간 사용량에 맞춰 움직입니다.",
    "settings.iconMotion": "상태 아이콘 모션",
    "settings.iconShake": "실시간 TPM으로 흔들기",
    "settings.iconShakeHelp": "속도는 실시간 TPM을 따릅니다.",
    "settings.speedCurve": "TPM → FPS 곡선",
    "settings.speedCurveHelp": "TPM과 FPS 지점 5개를 조정합니다.",
    "settings.resetCurve": "곡선 재설정",
    "settings.previewCurve": "곡선 미리보기",
    "settings.stopPreview": "미리보기 중지",
    "settings.previewCurveHelp": "12초 미리보기이며 저장된 설정은 바뀌지 않습니다.",
    "providerHint.kimi_code": "기본 숨김",
    "settings.keepOnDesktop": "데스크톱에 유지",
    "settings.keepOnDesktopHelp": "패널을 데스크톱에 유지합니다.",
    "settings.launchAtLogin": "로그인 시 실행",
    "settings.launchAtLoginHelp": "로그인 후 자동으로 시작합니다.",
  },
  es: {
    "settings.combined": "Mostrar ambos",
    "tokens.tps": "TPS",
    "settings.hotkey": "Atajo del popover",
    "settings.hotkeyEnabled": "Abrir con atajo",
    "settings.hotkeyEnabledHelp": "Alterna el popover de la barra de menú desde cualquier lugar de macOS.",
    "settings.hotkeyInput": "Atajo",
    "statusMode.combined.title": "Token + suscripción",
    "statusMode.combined.detail": "Muestra al mismo tiempo el uso de token y la cuota de suscripción.",
    "statusMode.tps.title": "TPS en vivo",
    "statusMode.tps.detail": "Muestra la tasa de token de salida de los últimos tres minutos.",
    "liveRate.noData": "Aún no hay datos de tasa token en vivo",
    "liveRate.stale": "La tasa token en vivo está caducada",
    "liveRate.unavailable": "La tasa token en vivo no está disponible",
    "settings.iconAnimation": "Animación del icono",
    "settings.iconAnimationHelp": "Se anima con el uso en vivo.",
    "settings.iconMotion": "Movimiento del icono de estado",
    "settings.iconShake": "Mover con TPM en vivo",
    "settings.iconShakeHelp": "La velocidad sigue el TPM en vivo.",
    "settings.speedCurve": "Curva TPM → FPS",
    "settings.speedCurveHelp": "Ajusta cinco puntos de TPM y FPS.",
    "settings.resetCurve": "Restablecer curva",
    "settings.previewCurve": "Previsualizar curva",
    "settings.stopPreview": "Detener vista previa",
    "settings.previewCurveHelp": "Vista previa de 12 segundos sin cambiar los ajustes guardados.",
    "providerHint.kimi_code": "Oculto por defecto",
    "settings.keepOnDesktop": "Mantener en escritorio",
    "settings.keepOnDesktopHelp": "Mantén el panel en el escritorio.",
    "settings.launchAtLogin": "Abrir al iniciar sesión",
    "settings.launchAtLoginHelp": "Inicia Toki al entrar.",
  },
  fr: {
    "settings.combined": "Afficher les deux",
    "tokens.tps": "TPS",
    "settings.hotkey": "Raccourci du popover",
    "settings.hotkeyEnabled": "Ouvrir avec un raccourci",
    "settings.hotkeyEnabledHelp": "Bascule le popover de la barre des menus depuis n'importe où sur macOS.",
    "settings.hotkeyInput": "Raccourci",
    "statusMode.combined.title": "Token + abonnement",
    "statusMode.combined.detail": "Affiche en même temps l'usage de token et le quota d'abonnement.",
    "statusMode.tps.title": "TPS en direct",
    "statusMode.tps.detail": "Affiche le débit de token de sortie des trois dernières minutes.",
    "liveRate.noData": "Aucune donnée de débit token en direct pour le moment",
    "liveRate.stale": "Le débit token en direct est obsolète",
    "liveRate.unavailable": "Le débit token en direct est indisponible",
    "settings.iconAnimation": "Animation de l'icône",
    "settings.iconAnimationHelp": "S'anime avec l'utilisation en direct.",
    "settings.iconMotion": "Mouvement de l'icône d'état",
    "settings.iconShake": "Animer selon le TPM en direct",
    "settings.iconShakeHelp": "La vitesse suit le TPM en direct.",
    "settings.speedCurve": "Courbe TPM → FPS",
    "settings.speedCurveHelp": "Ajustez cinq points TPM et FPS.",
    "settings.resetCurve": "Réinitialiser la courbe",
    "settings.previewCurve": "Aperçu de la courbe",
    "settings.stopPreview": "Arrêter l'aperçu",
    "settings.previewCurveHelp": "Aperçu de 12 secondes sans modifier les réglages enregistrés.",
    "providerHint.kimi_code": "Masqué par défaut",
    "settings.keepOnDesktop": "Garder sur le bureau",
    "settings.keepOnDesktopHelp": "Garde le panneau sur le bureau.",
    "settings.launchAtLogin": "Lancer à la connexion",
    "settings.launchAtLoginHelp": "Lance Toki à la connexion.",
  },
  de: {
    "settings.combined": "Beides anzeigen",
    "tokens.tps": "TPS",
    "settings.hotkey": "Popover-Tastenkürzel",
    "settings.hotkeyEnabled": "Mit Tastenkürzel öffnen",
    "settings.hotkeyEnabledHelp": "Schaltet das Menüleisten-Popover überall unter macOS um.",
    "settings.hotkeyInput": "Tastenkürzel",
    "statusMode.combined.title": "Token + Abo",
    "statusMode.combined.detail": "Zeigt Token-Nutzung und Abo-Quota gleichzeitig an.",
    "statusMode.tps.title": "Live-TPS",
    "statusMode.tps.detail": "Zeigt die Ausgabe-Tokenrate der letzten drei Minuten.",
    "liveRate.noData": "Noch keine Live-Tokenrate verfügbar",
    "liveRate.stale": "Die Live-Tokenrate ist veraltet",
    "liveRate.unavailable": "Die Live-Tokenrate ist nicht verfügbar",
    "settings.iconAnimation": "Symbolanimation",
    "settings.iconAnimationHelp": "Animiert sich mit der Live-Nutzung.",
    "settings.iconMotion": "Statussymbol-Bewegung",
    "settings.iconShake": "Mit Live-TPM bewegen",
    "settings.iconShakeHelp": "Die Geschwindigkeit folgt der Live-TPM.",
    "settings.speedCurve": "TPM → FPS-Kurve",
    "settings.speedCurveHelp": "Fünf TPM- und FPS-Punkte anpassen.",
    "settings.resetCurve": "Kurve zurücksetzen",
    "settings.previewCurve": "Kurve testen",
    "settings.stopPreview": "Vorschau stoppen",
    "settings.previewCurveHelp": "12-Sekunden-Vorschau ohne Änderung gespeicherter Einstellungen.",
    "providerHint.kimi_code": "Standardmäßig ausgeblendet",
    "settings.keepOnDesktop": "Auf Desktop behalten",
    "settings.keepOnDesktopHelp": "Hält das Panel auf dem Desktop.",
    "settings.launchAtLogin": "Bei Anmeldung starten",
    "settings.launchAtLoginHelp": "Startet Toki bei der Anmeldung.",
  },
  pt: {
    "settings.combined": "Mostrar ambos",
    "tokens.tps": "TPS",
    "settings.hotkey": "Atalho do popover",
    "settings.hotkeyEnabled": "Abrir com atalho",
    "settings.hotkeyEnabledHelp": "Alterna o popover da barra de menu em qualquer lugar do macOS.",
    "settings.hotkeyInput": "Atalho",
    "statusMode.combined.title": "Token + assinatura",
    "statusMode.combined.detail": "Mostra o uso de token e a quota de assinatura ao mesmo tempo.",
    "statusMode.tps.title": "TPS ao vivo",
    "statusMode.tps.detail": "Mostra a taxa de token de saída dos últimos três minutos.",
    "liveRate.noData": "Ainda não há dados de taxa token ao vivo",
    "liveRate.stale": "A taxa token ao vivo está desatualizada",
    "liveRate.unavailable": "A taxa token ao vivo está indisponível",
    "settings.iconAnimation": "Animação do ícone",
    "settings.iconAnimationHelp": "Anima com o uso ao vivo.",
    "settings.iconMotion": "Movimento do ícone de estado",
    "settings.iconShake": "Mover com TPM ao vivo",
    "settings.iconShakeHelp": "A velocidade acompanha o TPM ao vivo.",
    "settings.speedCurve": "Curva TPM → FPS",
    "settings.speedCurveHelp": "Ajuste cinco pontos de TPM e FPS.",
    "settings.resetCurve": "Redefinir curva",
    "settings.previewCurve": "Pré-visualizar curva",
    "settings.stopPreview": "Parar pré-visualização",
    "settings.previewCurveHelp": "Pré-visualização de 12 segundos sem alterar as configurações salvas.",
    "providerHint.kimi_code": "Oculto por padrão",
    "settings.keepOnDesktop": "Manter no desktop",
    "settings.keepOnDesktopHelp": "Mantém o painel no desktop.",
    "settings.launchAtLogin": "Iniciar ao entrar",
    "settings.launchAtLoginHelp": "Inicia o Toki ao entrar.",
  },
  ru: {
    "settings.combined": "Показывать оба",
    "tokens.tps": "TPS",
    "settings.hotkey": "Сочетание клавиш popover",
    "settings.hotkeyEnabled": "Открывать сочетанием клавиш",
    "settings.hotkeyEnabledHelp": "Переключает popover строки меню из любого места macOS.",
    "settings.hotkeyInput": "Сочетание клавиш",
    "statusMode.combined.title": "Token + подписка",
    "statusMode.combined.detail": "Показывает usage token и quota подписки одновременно.",
    "statusMode.tps.title": "TPS в реальном времени",
    "statusMode.tps.detail": "Показывает скорость выходных token за последние три минуты.",
    "liveRate.noData": "Данных live token rate пока нет",
    "liveRate.stale": "Live token rate устарел",
    "liveRate.unavailable": "Live token rate недоступен",
    "settings.iconAnimation": "Анимация значка",
    "settings.iconAnimationHelp": "Движется вместе с текущей нагрузкой.",
    "settings.iconMotion": "Движение значка статуса",
    "settings.iconShake": "Двигать по текущему TPM",
    "settings.iconShakeHelp": "Скорость зависит от текущего TPM.",
    "settings.speedCurve": "Кривая TPM → FPS",
    "settings.speedCurveHelp": "Настройте пять точек TPM и FPS.",
    "settings.resetCurve": "Сбросить кривую",
    "settings.previewCurve": "Проверить кривую",
    "settings.stopPreview": "Остановить просмотр",
    "settings.previewCurveHelp": "12-секундный просмотр без изменения сохранённых настроек.",
    "providerHint.kimi_code": "Скрыто по умолчанию",
    "settings.keepOnDesktop": "Оставлять на рабочем столе",
    "settings.keepOnDesktopHelp": "Оставляет панель на рабочем столе.",
    "settings.launchAtLogin": "Запускать при входе",
    "settings.launchAtLoginHelp": "Запускает Toki при входе.",
  },
  it: {
    "settings.combined": "Mostra entrambi",
    "tokens.tps": "TPS",
    "settings.hotkey": "Scorciatoia del popover",
    "settings.hotkeyEnabled": "Apri con scorciatoia",
    "settings.hotkeyEnabledHelp": "Attiva o nasconde il popover della barra menu da qualsiasi punto di macOS.",
    "settings.hotkeyInput": "Scorciatoia",
    "statusMode.combined.title": "Token + abbonamento",
    "statusMode.combined.detail": "Mostra insieme l'uso di token e la quota di abbonamento.",
    "statusMode.tps.title": "TPS in tempo reale",
    "statusMode.tps.detail": "Mostra la frequenza dei token di output degli ultimi tre minuti.",
    "liveRate.noData": "Nessun dato di frequenza token live disponibile",
    "liveRate.stale": "La frequenza token live è obsoleta",
    "liveRate.unavailable": "La frequenza token live non è disponibile",
    "settings.iconAnimation": "Animazione icona",
    "settings.iconAnimationHelp": "Si anima con l'utilizzo live.",
    "settings.iconMotion": "Movimento dell'icona di stato",
    "settings.iconShake": "Muovi con TPM in tempo reale",
    "settings.iconShakeHelp": "La velocità segue il TPM in tempo reale.",
    "settings.speedCurve": "Curva TPM → FPS",
    "settings.speedCurveHelp": "Regola cinque punti TPM e FPS.",
    "settings.resetCurve": "Reimposta curva",
    "settings.previewCurve": "Anteprima curva",
    "settings.stopPreview": "Interrompi anteprima",
    "settings.previewCurveHelp": "Anteprima di 12 secondi senza modificare le impostazioni salvate.",
    "providerHint.kimi_code": "Nascosto per impostazione predefinita",
    "settings.keepOnDesktop": "Tieni sul desktop",
    "settings.keepOnDesktopHelp": "Mantiene il pannello sul desktop.",
    "settings.launchAtLogin": "Avvia al login",
    "settings.launchAtLoginHelp": "Avvia Toki al login.",
  },
};

for (const [code, entries] of Object.entries(LIVE_SETTINGS_LOCALE_PATCHES)) {
  Object.assign(I18N[code] || I18N.en, entries);
}

const VISUAL_THEME_LOCALE_NAMES = {
  zh: {
    default: "默认",
    legacy: "旧版",
    random: "随机",
  },
  "zh-hant": {
    default: "預設",
    legacy: "舊版",
    random: "隨機",
  },
  ja: {
    default: "デフォルト",
    legacy: "レガシー",
    random: "ランダム",
  },
  ko: {
    default: "기본",
    legacy: "레거시",
    random: "랜덤",
  },
  es: { default: "Predeterminado", legacy: "Clásico", random: "Aleatorio" },
  fr: { default: "Par défaut", legacy: "Classique", random: "Aléatoire" },
  de: { default: "Standard", legacy: "Klassisch", random: "Zufällig" },
  pt: { default: "Padrão", legacy: "Clássico", random: "Aleatório" },
  ru: { default: "По умолчанию", legacy: "Классика", random: "Случайно" },
  it: { default: "Predefinito", legacy: "Classico", random: "Casuale" },
};

for (const { value: code } of MENUBAR_LANGUAGES) {
  const target = I18N[code] || I18N.en;
  const labels = VISUAL_THEME_LOCALE_NAMES[code] || {};
  for (const theme of VISUAL_THEMES) {
    const key = `visualTheme.${theme.value}`;
    if (!target[key]) target[key] = labels[theme.value] || theme.label;
  }
}

// default and legacy are the two shipped looks; random is a selector, not a
// skin. Anything else has to be registered in VISUAL_THEMES to be accepted.
const RESERVED_VISUAL_THEMES = new Set(["default", "legacy", "random"]);







function foregroundEffect(item) {
  return { ...item, layer: "foreground" };
}


// Visual themes may register overlay elements here, keyed by theme id. No
// skins ship with the project, so the table is empty by default.
const THEME_EFFECT_SPECS = {};

const MAX_LONG_SELECTIONS = 3;
const MAX_COMBINED_PLAN_SELECTIONS = 1;
const STALE_SNAPSHOT_MS = 5 * 60 * 1000;
const SETTINGS_TIMEOUT_MS = 5 * 1000;
const SNAPSHOT_TIMEOUT_MS = 15 * 1000;
const REFRESH_TIMEOUT_MS = 75 * 1000;
const GACHA_DAILY_TIMEOUT_MS = 70 * 1000;
const ICON_ANIMATION_PREVIEW_DURATION_MS = 12 * 1000;
const AUTH_RECOVERY_DELAYS_MS = [1200, 2500, 5000, 10000, 30000];
const SNAPSHOT_RETRY_DELAYS_MS = [5000, 15000, 30000];
const REPORT_COMPLETION_RETRY_DELAYS_MS = [0, 2000, 5000, 10000, 20000];
const DASHBOARD_PERIOD_RETRY_DELAYS_MS = [0, 2500];
const LIVE_RATE_INTERVAL_MS = 1000;
const LIVE_RATE_TIMEOUT_MS = 2500;
const LIVE_RATE_RETRY_DELAYS_MS = [1000, 2000, 5000, 10000, 30000];
const PROVIDER_DRAG_VISIBILITY_GUARD_MS = 400;

const state = {
  snapshot: null,
  settings: null,
  settingsPersisted: null,
  settingsPendingPatch: null,
  settingsSavePromise: null,
  inflight: false,
  settingsSaving: false,
  iconAnimationPreviewActive: false,
  iconAnimationPreviewBusy: false,
  iconAnimationPreviewTimer: null,
  refreshTimer: null,
  openRefreshTimer: null,
  drawerOpen: false,
  integrationsOpen: false,
  iconMotionCurveOpen: false,
  iconColorScaleOpen: false,
  collapsedProviders: new Set(),
  expandedQuotaProviders: new Set(),
  toastTimer: null,
  screenshotTimer: null,
  screenshotSuccessTimer: null,
  screenshotRestore: null,
  screenshotSeq: 0,
  activeScreenshotSeq: 0,
  snapshotRetryTimer: null,
  snapshotRetryAttempt: 0,
  dashboardPeriodRetryTimer: null,
  dashboardPeriodRetryPeriod: "",
  dashboardPeriodRetryAttempt: 0,
  dashboardPeriodRetryInFlight: false,
  dashboardPeriodRetrySeq: 0,
  settingsStatus: "",
  settingsStatusTimer: null,
  snapshotRequestSeq: 0,
  settingsSeq: 0,
  popoverVisible: false,
  liveRate: { state: "no_data", tps: null },
  liveRateTimer: null,
  liveRateAttempt: 0,
  liveRateRequestSeq: 0,
  liveRateInFlight: false,
  refreshRetryBlockedUntil: 0,
  refreshRetryTimer: null,
  reportCompletionTimer: null,
  authRecoveryTimer: null,
  authRecoveryAttempt: 0,
  draggingProvider: "",
  providerVisibilityGuardUntil: 0,
  contextProvider: "",
  scrollHideTimers: new Map(),
  heatmapSelection: "rolling",
  dashboardPeriod: "week",
  expandedBreakdowns: new Set(),
  randomVisualTheme: "",
  heroAnimationKey: "",
  heroAnimationValue: 0,
  heroAnimationFrame: 0,
  heroAnimationMode: "",
  popoverOpenGeneration: 0,
  lastPopoverShownGeneration: 0,
  dashboardPeriodGeneration: 0,
  heatmapAnimationGeneration: 0,
  heatmapAnimationKey: "",
  heatmapAnimationTimer: null,
  heatmapPresentationSignature: "",
  presentationSignature: "",
  openRefreshBaselineMs: 0,
  themeSignature: "",
  appliedDocumentThemeSignature: "",
  settingsFocusRestore: null,
  testModeOpenSettings: false,
};

document.documentElement.classList.add("is-popover-hidden");

const dashboardLabels = {
  en: ["Overview", "Insights", "Token trend", "Peak", "Input", "Output", "Reasoning", "Prompts", "Messages", "Sessions"],
  zh: ["概览", "分析", "Token 趋势", "峰值", "输入", "输出", "推理", "用户消息", "消息数", "会话数"],
  "zh-hant": ["概覽", "分析", "Token 趨勢", "峰值", "輸入", "輸出", "推理", "使用者訊息", "訊息數", "工作階段"],
  ja: ["概要", "分析", "トークン推移", "ピーク", "入力", "出力", "推論", "ユーザー発言", "メッセージ", "セッション"],
  ko: ["개요", "분석", "토큰 추이", "최대", "입력", "출력", "추론", "사용자 메시지", "메시지", "세션"],
  es: ["Resumen", "Análisis", "Tokens", "Pico", "Entrada", "Salida", "Razonamiento", "Consultas", "Mensajes", "Sesiones"],
  fr: ["Aperçu", "Analyse", "Tokens", "Pic", "Entrée", "Sortie", "Raisonnement", "Requêtes", "Messages", "Sessions"],
  de: ["Übersicht", "Analyse", "Token-Verlauf", "Spitze", "Eingabe", "Ausgabe", "Denken", "Prompts", "Nachrichten", "Sitzungen"],
  pt: ["Resumo", "Análise", "Tokens", "Pico", "Entrada", "Saída", "Raciocínio", "Perguntas", "Mensagens", "Sessões"],
  ru: ["Обзор", "Анализ", "Токены", "Пик", "Ввод", "Вывод", "Мышление", "Запросы", "Сообщения", "Сеансы"],
  it: ["Sintesi", "Analisi", "Token", "Picco", "Input", "Output", "Ragionamento", "Richieste", "Messaggi", "Sessioni"],
};
const dashboardKeys = ["overview", "detail", "trend", "peak", "input", "output", "reasoning", "prompts", "messages", "sessions"];
for (const [lang, labels] of Object.entries(dashboardLabels)) {
  dashboardKeys.forEach((key, i) => { I18N[lang]["dashboard." + key] = labels[i]; });
}

function languageId(settings = state.settings) {
  const raw = String(settings?.language || "en").trim().toLowerCase().replace("_", "-");
  if (raw === "zh-cn" || raw === "zh-hans" || raw === "cn") return "zh";
  if (raw === "zh-hant" || raw === "zh-tw" || raw === "zh-hk" || raw === "zh-mo" || raw === "tw" || raw === "hk") return "zh-hant";
  if (raw === "jp") return "ja";
  if (raw === "ja-jp") return "ja";
  if (raw === "ko-kr" || raw === "kr") return "ko";
  if (raw === "es-es" || raw === "es-mx" || raw === "es-419") return "es";
  if (raw === "fr-fr" || raw === "fr-ca") return "fr";
  if (raw === "de-de" || raw === "de-at" || raw === "de-ch") return "de";
  if (raw === "pt-br" || raw === "pt-pt") return "pt";
  if (raw === "ru-ru") return "ru";
  if (raw === "it-it") return "it";
  return Object.prototype.hasOwnProperty.call(I18N, raw) ? raw : "en";
}

function localeId(settings = state.settings) {
  return MENUBAR_LOCALES[languageId(settings)] || MENUBAR_LOCALES.en;
}

function t(key, params = {}, settings = state.settings) {
  const lang = languageId(settings);
  const fallback = I18N.en[key] || key;
  const template = (I18N[lang] && I18N[lang][key]) || fallback;
  return String(template).replace(/\{(\w+)\}/g, (_, name) => {
    if (Object.prototype.hasOwnProperty.call(params, name)) return String(params[name]);
    return "";
  });
}

function countText(count, display, oneKey, otherKey) {
  const n = Number(count || 0);
  const key = n === 1 ? oneKey : otherKey;
  return t(key, { count: display ?? count });
}

function tokenMetricLabel(value) {
  return t(`metric.${value}`) || (TOKEN_METRICS.find((m) => m.value === value) || {}).label || value;
}

function visualThemeLabel(theme) {
  return I18N[languageId()]?.[`visualTheme.${theme.value}`] || I18N.en[`visualTheme.${theme.value}`] || theme.label;
}

function visualDesignLabel(design) {
  return t(design.labelKey) || design.value;
}

function settingsVisualDesign(settings) {
  return normalizeVisualDesignId(settings?.visual_design, settings?.visual_theme);
}

function visualDesignChanged(prev, next, patch) {
  return Object.prototype.hasOwnProperty.call(patch || {}, "visual_design")
    && settingsVisualDesign(prev) !== settingsVisualDesign(next);
}

function reloadForVisualDesignChange() {
  if (window.location && typeof window.location.reload === "function") {
    window.location.reload();
  } else if (window.location) {
    window.location.href = window.location.href || "./";
  }
}

function applyStaticText(settings = state.settings) {
  document.documentElement.lang = languageId(settings);
  document.title = t("document.title", {}, settings);
  for (const view of ["overview", "detail"]) {
    const button = document.querySelector(`[data-view="${view}"]`);
    if (button) button.textContent = t("dashboard." + view, {}, settings);
  }
  const subtitle = document.querySelector('[data-bind="subtitle"]');
  if (subtitle && subtitle.textContent === "loading…") subtitle.textContent = t("header.loading", {}, settings);
  const settingsBtn = document.querySelector('[data-action="settings"]');
  if (settingsBtn) settingsBtn.title = t("action.settings", {}, settings);
  if (settingsBtn) settingsBtn.setAttribute("aria-label", t("action.settings", {}, settings));
  const refreshBtn = document.querySelector('[data-action="refresh"]');
  if (refreshBtn && !refreshBtn.classList.contains("is-loading")) refreshBtn.title = t("action.refresh", {}, settings);
  if (refreshBtn) refreshBtn.setAttribute("aria-label", t("action.refresh", {}, settings));
  const screenshotBtn = document.querySelector('[data-action="copy-screenshot"]');
  if (screenshotBtn && !screenshotBtn.classList.contains("is-loading")) screenshotBtn.title = t("action.screenshot", {}, settings);
  if (screenshotBtn) screenshotBtn.setAttribute("aria-label", t("action.screenshot", {}, settings));
  const dailyBtn = document.querySelector('[data-action="daily"]');
  if (dailyBtn && !dailyBtn.classList.contains("is-loading")) dailyBtn.title = t("action.daily", {}, settings);
  if (dailyBtn) dailyBtn.setAttribute("aria-label", t("action.daily", {}, settings));
  const heatmap = document.querySelector('[data-region="home-heatmap"]');
  if (heatmap) heatmap.setAttribute("aria-label", t("heatmap.aria", {}, settings));
}

function isCurrentSnapshotResponse(requestSeq, settingsSeq) {
  return requestSeq === state.snapshotRequestSeq && settingsSeq === state.settingsSeq;
}

function el(tag, attrs = {}, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "class") node.className = v;
    else if (k.startsWith("on") && typeof v === "function") node.addEventListener(k.slice(2).toLowerCase(), v);
    else if (k === "dataset" && v && typeof v === "object") {
      for (const [dk, dv] of Object.entries(v)) node.dataset[dk] = dv;
    }
    else if (k === "style" && v && typeof v === "object") {
      const entries = Object.entries(v).filter(([, sv]) => sv !== undefined && sv !== null);
      if (node.style && typeof node.style.setProperty === "function") {
        for (const [sk, sv] of entries) node.style.setProperty(sk, String(sv));
      } else if (entries.length) {
        node.setAttribute("style", entries.map(([sk, sv]) => `${sk}: ${String(sv)}`).join("; "));
      }
    }
    else if (v !== undefined && v !== null && v !== false) node.setAttribute(k, v === true ? "" : v);
  }
  for (const child of children) {
    if (child == null) continue;
    if (Array.isArray(child)) child.forEach((c) => c != null && node.appendChild(typeof c === "string" ? document.createTextNode(c) : c));
    else node.appendChild(typeof child === "string" ? document.createTextNode(child) : child);
  }
  return node;
}

function svgEl(tag, attrs = {}, ...children) {
  const node = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [key, value] of Object.entries(attrs)) {
    if (key === "dataset" && value && typeof value === "object") {
      for (const [dataKey, dataValue] of Object.entries(value)) node.dataset[dataKey] = String(dataValue);
    } else if (value !== undefined && value !== null && value !== false) {
      node.setAttribute(key, value === true ? "" : String(value));
    }
  }
  for (const child of children) {
    if (child == null) continue;
    node.appendChild(typeof child === "string" ? document.createTextNode(child) : child);
  }
  return node;
}

function clampIconAnimationValue(value, min, max) {
  return Math.min(max, Math.max(min, value));
}

function iconAnimationTPMToRatio(tpm) {
  const safeTPM = clampIconAnimationValue(
    Number.isFinite(Number(tpm)) ? Number(tpm) : ICON_ANIMATION_MIN_TPM,
    ICON_ANIMATION_MIN_TPM,
    ICON_ANIMATION_MAX_TPM,
  );
  const logMin = Math.log(ICON_ANIMATION_MIN_TPM);
  return (Math.log(safeTPM) - logMin) / (Math.log(ICON_ANIMATION_MAX_TPM) - logMin);
}

function iconAnimationRatioToTPM(ratio) {
  const safeRatio = clampIconAnimationValue(Number.isFinite(Number(ratio)) ? Number(ratio) : 0, 0, 1);
  const logMin = Math.log(ICON_ANIMATION_MIN_TPM);
  return Math.exp(logMin + safeRatio * (Math.log(ICON_ANIMATION_MAX_TPM) - logMin));
}

function iconAnimationTPMRoundingStep(tpm) {
  if (tpm < 1_000) return 10;
  if (tpm < 100_000) return 100;
  if (tpm < 1_000_000) return 1_000;
  return 10_000;
}

function formatIconAnimationTPM(tpm) {
  const value = Math.max(0, Math.round(Number(tpm) || 0));
  if (value >= 1_000_000) {
    const millions = value / 1_000_000;
    return `${Number.isInteger(millions) ? millions.toFixed(0) : millions.toFixed(1)}M`;
  }
  if (value >= 1_000) {
    const thousands = value / 1_000;
    return `${Number.isInteger(thousands) ? thousands.toFixed(0) : thousands.toFixed(1)}K`;
  }
  return String(value);
}

function defaultIconAnimationCurve() {
  return DEFAULT_ICON_ANIMATION_CURVE.map((point) => ({ tpm: point.tpm, fps: point.fps }));
}

function normalizeIconAnimationCurve(points) {
  if (!Array.isArray(points) || points.length !== ICON_ANIMATION_POINT_COUNT) {
    return defaultIconAnimationCurve();
  }
  const defaults = defaultIconAnimationCurve();
  const curve = points.map((point, index) => {
    const tpm = Number(point?.tpm);
    const fps = Number(point?.fps);
    return {
      tpm: Number.isFinite(tpm) ? Math.round(tpm) : defaults[index].tpm,
      fps: Number.isFinite(fps)
        ? Math.round(clampIconAnimationValue(fps, ICON_ANIMATION_MIN_FPS, ICON_ANIMATION_MAX_FPS) * 100) / 100
        : defaults[index].fps,
    };
  });
  curve[0].tpm = ICON_ANIMATION_MIN_TPM;
  curve[curve.length - 1].tpm = ICON_ANIMATION_MAX_TPM;
  for (let index = 1; index < curve.length - 1; index += 1) {
    const minTPM = curve[index - 1].tpm + ICON_ANIMATION_MIN_TPM_GAP;
    const remainingGaps = curve.length - 1 - index;
    const maxTPM = ICON_ANIMATION_MAX_TPM - remainingGaps * ICON_ANIMATION_MIN_TPM_GAP;
    curve[index].tpm = clampIconAnimationValue(curve[index].tpm, minTPM, maxTPM);
  }
  for (let index = 1; index < curve.length; index += 1) {
    curve[index].fps = Math.max(curve[index - 1].fps, curve[index].fps);
  }
  return curve;
}

function iconAnimationCurvePointDraft(points, index, nextTPM, nextFPS) {
  const curve = normalizeIconAnimationCurve(points);
  if (!Number.isInteger(index) || index < 0 || index >= curve.length) return curve;
  const point = curve[index];
  const requestedTPM = Number(nextTPM);
  const requestedFPS = Number(nextFPS);
  if (index === 0) {
    point.tpm = ICON_ANIMATION_MIN_TPM;
  } else if (index === curve.length - 1) {
    point.tpm = ICON_ANIMATION_MAX_TPM;
  } else {
    const minTPM = curve[index - 1].tpm + ICON_ANIMATION_MIN_TPM_GAP;
    const maxTPM = curve[index + 1].tpm - ICON_ANIMATION_MIN_TPM_GAP;
    const rawTPM = Number.isFinite(requestedTPM) ? requestedTPM : point.tpm;
    const roundingStep = iconAnimationTPMRoundingStep(rawTPM);
    point.tpm = clampIconAnimationValue(
      Math.round(rawTPM / roundingStep) * roundingStep,
      minTPM,
      maxTPM,
    );
  }
  const minFPS = index === 0 ? ICON_ANIMATION_MIN_FPS : curve[index - 1].fps;
  const maxFPS = index === curve.length - 1 ? ICON_ANIMATION_MAX_FPS : curve[index + 1].fps;
  point.fps = clampIconAnimationValue(
    Math.round((Number.isFinite(requestedFPS) ? requestedFPS : point.fps) * 10) / 10,
    minFPS,
    maxFPS,
  );
  return curve;
}

function normalizeVisualThemeId(value) {
  const text = String(value || "default").trim() || "default";
  if (RESERVED_VISUAL_THEMES.has(text)) return text;
  // A settings file can name a skin this build does not carry, either from an
  // older release or from a fork that registered its own. Fall back rather
  // than tagging the document with a theme no stylesheet answers to.
  return VISUAL_THEMES.some((theme) => theme.value === text) ? text : "default";
}

function normalizeVisualDesignId(value, visualTheme = "") {
  const text = String(value || "").trim().toLowerCase();
  if (text === "legacy" || text === "default") return text;
  return normalizeVisualThemeId(visualTheme) === "legacy" ? "legacy" : "default";
}

function randomVisualThemePool() {
  return VISUAL_THEMES.map((theme) => normalizeVisualThemeId(theme.value))
    .filter((value, index, values) => !["default", "random"].includes(value) && values.indexOf(value) === index);
}

function chooseRandomVisualTheme(previous = "") {
  const pool = randomVisualThemePool();
  if (!pool.length) return "default";
  const candidates = pool.length > 1 ? pool.filter((theme) => theme !== previous) : pool;
  const index = Math.floor(Math.random() * candidates.length);
  return candidates[index] || pool[0] || "default";
}

function effectiveVisualTheme(settings = state.settings) {
  const visual = normalizeVisualThemeId(settings?.visual_theme);
  if (visual === "legacy") {
    state.randomVisualTheme = "";
    return "default";
  }
  if (visual !== "random") {
    state.randomVisualTheme = "";
    return visual;
  }
  if (!state.randomVisualTheme) state.randomVisualTheme = chooseRandomVisualTheme();
  return state.randomVisualTheme;
}

function rotateRandomVisualTheme(settings = state.settings) {
  if (normalizeVisualThemeId(settings?.visual_theme) !== "random") {
    state.randomVisualTheme = "";
    return "";
  }
  state.randomVisualTheme = chooseRandomVisualTheme(state.randomVisualTheme);
  applyDocumentThemes(settings);
  return state.randomVisualTheme;
}

function renderThemeEffectRegion(region, visual, spec, baseClassName) {
  region.className = `${baseClassName}${spec.length ? "" : " hidden"}`;
  if (region.dataset.theme === visual && region.dataset.rendered === "1") return;
  region.dataset.theme = visual;
  region.dataset.rendered = spec.length ? "1" : "0";
  region.innerHTML = "";
  for (const item of spec) {
    const tag = item.tag || (item.src ? "img" : "span");
    const attrs = { class: `theme-effect ${item.className}` };
    if (item.src) {
      attrs.src = item.src;
      attrs.alt = "";
      attrs.decoding = "async";
      attrs.loading = "lazy";
    }
    if (item.style) attrs.style = item.style;
    region.appendChild(el(tag, attrs, item.text || ""));
  }
}

function renderThemeEffects(visualTheme) {
  const backgroundRegion = document.querySelector('[data-region="theme-effects"]');
  const foregroundRegion = document.querySelector('[data-region="theme-foreground"]');
  if (!backgroundRegion) return;
  const visual = normalizeVisualThemeId(visualTheme);
  const spec = THEME_EFFECT_SPECS[visual] || [];
  const backgroundSpec = foregroundRegion ? spec.filter((item) => item.layer !== "foreground") : spec;
  const foregroundSpec = foregroundRegion ? spec.filter((item) => item.layer === "foreground") : [];
  renderThemeEffectRegion(backgroundRegion, visual, backgroundSpec, "menubar-theme-effects");
  if (foregroundRegion) {
    renderThemeEffectRegion(foregroundRegion, visual, foregroundSpec, "menubar-theme-effects menubar-theme-foreground");
  }
}


// Scroll position no longer drives any theme: the one skin that reacted
// to it is gone. Kept as a no-op so callers stay untouched.
function updateThemeEffectScroll() {}

function applyDocumentThemes(settings = state.settings) {
  const mode = settings?.theme || "system";
  const design = normalizeVisualDesignId(settings?.visual_design, settings?.visual_theme);
  const visual = effectiveVisualTheme(settings);
  const language = languageId(settings);
  const signature = `${mode}:${design}:${visual}:${language}`;
  const root = document.documentElement;
  suppressThemeTransitionsForChange(signature);
  root.dataset.theme = mode;
  root.dataset.visualDesign = design;
  root.dataset.visualTheme = visual;
  root.dataset.surfaceMode = root.dataset.nativeSurfaceMode
    || (surfaceModeKeepsDesktop(settings) ? "desktop_floating" : "popover");
  if (state.appliedDocumentThemeSignature !== signature) {
    state.appliedDocumentThemeSignature = signature;
    applyStaticText(settings);
    renderThemeEffects(visual);
  }
  const body = document.querySelector('[data-region="body-scroll"]');
  updateThemeEffectScroll(body);
}

function suppressThemeTransitionsForChange(signature) {
  const root = document.documentElement;
  if (!root) return;
  if (!state.themeSignature) {
    state.themeSignature = signature;
    return;
  }
  if (state.themeSignature === signature) return;
  state.themeSignature = signature;
  root.classList.add("ts-no-transition");
  const remove = () => root.classList.remove("ts-no-transition");
  if (typeof window.requestAnimationFrame === "function") {
    window.requestAnimationFrame(() => window.requestAnimationFrame(remove));
    return;
  }
  if (typeof window.setTimeout === "function") window.setTimeout(remove, 32);
  else remove();
}

function applyNativeSystemTheme(theme) {
  const root = document.documentElement;
  if (!root) return;
  const next = theme === "dark" ? "dark" : theme === "light" ? "light" : "";
  if (!next || root.dataset.systemTheme === next) return;
  root.classList.add("ts-no-transition");
  root.dataset.systemTheme = next;
  const remove = () => root.classList.remove("ts-no-transition");
  if (typeof window.requestAnimationFrame === "function") {
    window.requestAnimationFrame(() => window.requestAnimationFrame(remove));
    return;
  }
  if (typeof window.setTimeout === "function") window.setTimeout(remove, 32);
  else remove();
}

function formatRelativeTime(iso) {
  if (!iso) return "";
  const date = new Date(iso);
  if (isNaN(date.getTime())) return "";
  const delta = (Date.now() - date.getTime()) / 1000;
  if (delta < 60) return t("time.justNow");
  if (delta < 3600) return t("time.minutesAgo", { count: Math.round(delta / 60) });
  if (delta < 86400) return t("time.hoursAgo", { count: Math.round(delta / 3600) });
  return date.toLocaleString();
}

function cssEscape(value) {
  if (window.CSS && typeof window.CSS.escape === "function") return window.CSS.escape(value);
  return String(value).replace(/["\\]/g, "\\$&");
}

function formatRelativeReset(iso, now) {
  if (!iso) return "";
  const t = new Date(iso);
  if (isNaN(t.getTime())) return "";
  const delta = (t.getTime() - (now || Date.now())) / 1000;
  if (delta <= 0) return "now";
  if (delta < 60) return "<1m";
  const totalMinutes = Math.round(delta / 60);
  if (totalMinutes < 60) return `${totalMinutes}m`;
  if (delta < 86400) {
    const h = Math.floor(totalMinutes / 60);
    const m = totalMinutes % 60;
    return m === 0 ? `${h}h` : `${h}h ${m}m`;
  }
  return `${Math.round(delta / 86400)}d`;
}

function canonicalQuotaKey(key) {
  const value = String(key || "").trim();
  if (value === "weekly" || value === "usage_weekly" || value === "tmux_usage_weekly") return "seven_day";
  if (value === "usage_5hour" || value === "tmux_usage_5hour") return "five_hour";
  return value;
}

function quotaDisplayLabel(quota) {
  const key = canonicalQuotaKey(quota?.key);
  if (key === "five_hour") return "5h";
  if (key === "seven_day") return "7d";
  return quota?.label || key || "—";
}

function quotaSlotClass(quota) {
  const key = canonicalQuotaKey(quota?.key);
  if (key === "five_hour") return "quota-slot-five-hour";
  if (key === "seven_day") return "quota-slot-weekly";
  return "quota-slot-extra";
}

function normalizeDisplayQuota(quota) {
  if (!quota) return null;
  const key = canonicalQuotaKey(quota.key);
  return Object.assign({}, quota, { key, label: quotaDisplayLabel(Object.assign({}, quota, { key })) });
}

function isClaudeOrCodexProvider(provider) {
  return provider === "claude_code" || provider === "codex";
}

function isVisiblePlanQuota(provider, quotaKey) {
  const key = canonicalQuotaKey(quotaKey);
  if (!isClaudeOrCodexProvider(provider)) return key !== "code_review";
  return key === "five_hour" || key === "seven_day";
}

function displayQuotasForPlan(plan) {
  if (!plan || !Array.isArray(plan.quotas)) return [];
  return plan.quotas
    .map(normalizeDisplayQuota)
    .filter((quota) => quota && isVisiblePlanQuota(plan.provider, quota.key));
}

function hasDisplayQuotas(plan) {
  return plan?.status === "supported" && displayQuotasForPlan(plan).length > 0;
}

function planValueSemantics(settings = state.settings) {
  return settings?.plan_value_semantics === "used" ? "used" : "remaining";
}

function quotaSemanticsLabel(settings = state.settings) {
  const semantics = planValueSemantics(settings);
  return semantics === "used" ? t("quotaSemantics.used", {}, settings) : t("quotaSemantics.remaining", {}, settings);
}

function boundedQuotaPercent(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) return null;
  return Math.max(0, Math.min(100, n));
}

function quotaUsedPercent(quota) {
  const used = boundedQuotaPercent(quota?.used_percent);
  if (used !== null) return used;
  const remaining = boundedQuotaPercent(quota?.remaining_percent);
  if (remaining !== null) return 100 - remaining;
  return 0;
}

function moreConstrainedQuota(left, right) {
  if (!right) return true;
  const leftQuota = left?.quota || left;
  const rightQuota = right?.quota || right;
  const leftUsed = quotaUsedPercent(leftQuota);
  const rightUsed = quotaUsedPercent(rightQuota);
  if (leftUsed !== rightUsed) return leftUsed > rightUsed;
  const leftRemaining = boundedQuotaPercent(leftQuota?.remaining_percent);
  const rightRemaining = boundedQuotaPercent(rightQuota?.remaining_percent);
  if (leftRemaining !== null && rightRemaining !== null && leftRemaining !== rightRemaining) {
    return leftRemaining < rightRemaining;
  }
  return false;
}

function quotaMetricPercent(quota, semantics = planValueSemantics()) {
  if (semantics === "used") return quotaUsedPercent(quota);
  const remaining = boundedQuotaPercent(quota?.remaining_percent);
  if (remaining !== null) return remaining;
  return 100 - quotaUsedPercent(quota);
}

function quotaMetricDisplay(quota, semantics = planValueSemantics()) {
  return `${Math.round(quotaMetricPercent(quota, semantics))}%`;
}

function alertThresholds(settings = state.settings) {
  const warning = Number(settings?.warning_percent || 70);
  const critical = Number(settings?.critical_percent || 90);
  return {
    warning: Math.min(99, Math.max(1, Number.isFinite(warning) ? warning : 70)),
    critical: Math.min(100, Math.max(2, Number.isFinite(critical) ? critical : 90)),
  };
}

function severityFromUsedPercent(used, settings = state.settings) {
  const t = alertThresholds(settings);
  if (used >= t.critical) return "danger";
  if (used >= t.warning) return "warning";
  return "healthy";
}

function sourceAgeSeconds(item, now) {
  if (!item) return 0;
  if (item.fetched_at) {
    const t = new Date(item.fetched_at);
    if (!isNaN(t.getTime())) return Math.max(0, Math.round(((now || Date.now()) - t.getTime()) / 1000));
  }
  if (Number.isFinite(Number(item.age_seconds)) && Number(item.age_seconds) > 0) return Number(item.age_seconds);
  return 0;
}

// --- Provider-card helpers (B1/B2/B3) --------------------------------
//
// quotaRiskPercent returns the highest usage pressure across displayed
// quotas. Severity stays risk-based even when visible values show
// remaining quota.
//
// snapshotGeneratedAtMs and isSnapshotQuotaStale provide the legacy
// global stale rule. Provider cards now prefer provider/quota-level
// freshness when the backend supplies fetched_at or age_seconds, and
// use the snapshot-level rule only for legacy cache entries.

function quotaRiskPercent(plan) {
  if (!plan || plan.status !== "supported") return null;
  let highest = -1;
  for (const q of displayQuotasForPlan(plan)) {
    const used = quotaUsedPercent(q);
    if (used > highest) highest = used;
  }
  return highest < 0 ? null : highest;
}

function quotaHeadlinePercent(plan, settings = state.settings) {
  if (!plan || plan.status !== "supported") return null;
  const semantics = planValueSemantics(settings);
  let chosen = null;
  for (const q of displayQuotasForPlan(plan)) {
    const value = quotaMetricPercent(q, semantics);
    if (chosen === null) {
      chosen = value;
      continue;
    }
    chosen = semantics === "used" ? Math.max(chosen, value) : Math.min(chosen, value);
  }
  return chosen;
}

function snapshotGeneratedAtMs(snapshot) {
  if (!snapshot || !snapshot.generated_at) return 0;
  const t = new Date(snapshot.generated_at);
  return isNaN(t.getTime()) ? 0 : t.getTime();
}

function isSnapshotQuotaStale(snapshotMs) {
  if (!snapshotMs) return false;
  return Date.now() - snapshotMs > STALE_SNAPSHOT_MS;
}

function hasSourceTiming(item) {
  return Boolean(item && (item.fetched_at || Number(item.age_seconds || 0) > 0));
}

function sourceTimingIsStale(item, now) {
  if (!hasSourceTiming(item)) return false;
  return sourceAgeSeconds(item, now) * 1000 > STALE_SNAPSHOT_MS;
}

function quotaMeterIsStale(quota, plan, snapshotStale, now) {
  if (quota?.stale || quota?.source_state === "stale" || plan?.stale || plan?.cached || plan?.source_state === "stale") {
    return true;
  }
  if (hasSourceTiming(quota)) return sourceTimingIsStale(quota, now);
  if (hasSourceTiming(plan)) return sourceTimingIsStale(plan, now);
  return Boolean(snapshotStale);
}

function providerId(plan) {
  return String((plan && (plan.provider || plan.display_name)) || "unknown");
}

function toggleProviderCollapsed(id) {
  if (!id) return;
  if (state.collapsedProviders.has(id)) state.collapsedProviders.delete(id);
  else state.collapsedProviders.add(id);
}

// --- Resilience helpers ----------------------------------------------
//
// Utilities that back the OnWatch-style resilience cluster:
// - statusError tags fetch failures with a numeric HTTP status so the
//   sanitizer can produce a fixed, log-safe string without leaking the
//   response body or URL.
// - settingsSaveError exposes bounded validation/conflict text returned by
//   the local settings server while keeping other failures generic.
// - sanitizeErrorDetail strips URLs and clamps length so the user-visible
//   error never accidentally reflects a token-bearing path.
// - updateInflightControls applies disabled/aria-busy to every refresh
//   surface (top-right icon + first-screen Retry) so the spinner state
//   stays consistent regardless of which control triggered the fetch.

function statusError(scope, status) {
  const err = new Error(`${scope} ${status}`);
  err.status = status;
  return err;
}

async function settingsSaveError(response) {
  const err = statusError("settings", response?.status);
  if (![400, 409].includes(response?.status) || typeof response?.text !== "function") {
    return err;
  }
  try {
    const detail = String(await response.text())
      .replace(/[\u0000-\u001f\u007f]+/g, " ")
      .replace(/\s+/g, " ")
      .trim()
      .slice(0, 240);
    if (detail) err.userMessage = detail;
  } catch (_) {
    // Preserve the generic status error when the response body is unreadable.
  }
  return err;
}

function sanitizeErrorDetail(err) {
  if (err && err.status) return `Request failed with HTTP ${err.status}.`;
  const text = String((err && err.message) || err || "Snapshot request failed");
  return text
    .replace(/https?:\/\/[^\s)]+/g, "[redacted-url]")
    .replace(/\s+/g, " ")
    .trim()
    .slice(0, 120) || "Snapshot request failed";
}

function isDecadeAuthError(err) {
  if (!err || err.source !== "decade_signature") return false;
  if (err.code === "auth_required") return true;
  if (err.code === "temporary_unavailable") return false;
  const message = String(err.message || "").toLowerCase();
  return message.includes("not authenticated") || message.includes("rejected sso") || message.includes("token expired") || message.includes("login");
}

function snapshotHasDecadeAuthError(snapshot) {
  return (snapshot?.errors || []).some(isDecadeAuthError);
}

function snapshotHasVisibleUsage(snapshot) {
  if (!snapshot) return false;
  const report = dashboardReport(snapshot, currentDashboardPeriod(snapshot));
  if (report?.stats?.token_display || Number(report?.stats?.tokens || 0) > 0) return true;
  if ((report?.models || []).length > 0 || (report?.tools || []).length > 0) return true;
  const tokens = snapshot.tokens || {};
  const activity = snapshot.activity || {};
  if (tokens.today?.display || tokens.seven_day?.display || tokens.all_time?.display) return true;
  if (snapshot.top_model?.display || snapshot.top_model?.model) return true;
  if (Number(activity.sessions || 0) > 0 || Number(activity.messages || 0) > 0) return true;
  return (snapshot.plans || []).some(hasDisplayQuotas);
}

function snapshotHasOpenRefreshData(snapshot) {
  if (!snapshot) return false;
  const analytics = snapshot.analytics;
  const hasAnalytics = Boolean(
    analytics
    && typeof analytics === "object"
    && (
      (analytics.stats && typeof analytics.stats === "object")
      || (
        analytics.periods
        && typeof analytics.periods === "object"
        && Object.values(analytics.periods).some((period) => period && typeof period === "object")
      )
    )
  );
  const tokens = snapshot.tokens;
  const hasTokens = Boolean(
    tokens
    && typeof tokens === "object"
    && ["today", "seven_day", "all_time"].some((window) => tokens[window] && typeof tokens[window] === "object")
  );
  const hasPlans = Array.isArray(snapshot.plans)
    && snapshot.plans.some((plan) => plan && typeof plan === "object" && (plan.provider || plan.status));
  return hasAnalytics || hasTokens || hasPlans;
}

function snapshotHasCachedHeatmap(snapshot) {
  return Boolean(snapshot?.heatmap?.cached && Array.isArray(snapshot.heatmap.days) && snapshot.heatmap.days.length > 0);
}

function snapshotHasCachedProvider(snapshot, provider) {
  return (snapshot?.plans || []).some((plan) => (
    plan.provider === provider
      && plan.cached
      && hasDisplayQuotas(plan)
  ));
}

function isTemporaryMenubarError(err) {
  if (!err) return false;
  if (err.code === "temporary_unavailable") return true;
  const message = String(err.message || "").toLowerCase();
  return message.includes("context deadline exceeded")
    || message.includes("client.timeout")
    || message.includes("timeout")
    || message.includes("temporary")
    || message.includes("network is unreachable")
    || message.includes("connection refused");
}

function isLowPriorityMenubarError(err, snapshot = state.snapshot) {
  if (!isTemporaryMenubarError(err)) return false;
  if (err.source === "decade_signature") return true;
  if (err.source === "decade_heatmap") return snapshotHasCachedHeatmap(snapshot);
  return snapshotHasCachedProvider(snapshot, err.source);
}

async function fetchWithTimeout(url, options = {}, timeoutMs = REFRESH_TIMEOUT_MS) {
  if (typeof AbortController === "undefined" || !timeoutMs) return fetch(url, options);
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), timeoutMs);
  try {
    return await fetch(url, Object.assign({}, options, { signal: controller.signal }));
  } finally {
    window.clearTimeout(timer);
  }
}

function updateInflightControls() {
  const refreshBlocked = Date.now() < Number(state.refreshRetryBlockedUntil || 0);
  const active = !!state.inflight || !!state.settingsSaving;
  const busy = active || refreshBlocked;
  document.querySelectorAll('[data-action="refresh"], [data-action="retry-snapshot"]').forEach((btn) => {
    btn.toggleAttribute("disabled", busy);
    if (active) {
      btn.setAttribute("aria-busy", "true");
    } else {
      btn.removeAttribute("aria-busy");
    }
    if (busy) {
      btn.setAttribute("aria-disabled", "true");
    } else {
      btn.removeAttribute("aria-disabled");
    }
    if (btn.dataset.action === "refresh") {
      btn.classList.toggle("is-loading", active);
      btn.title = refreshBlocked ? t("action.refreshBlocked") : t("action.refresh");
    }
  });
}

function clearAuthRecoveryRefresh() {
  if (state.authRecoveryTimer) {
    window.clearTimeout(state.authRecoveryTimer);
    state.authRecoveryTimer = null;
  }
  state.authRecoveryAttempt = 0;
}

function updateAuthRecoveryRefresh(snapshot) {
  if (!state.popoverVisible || !snapshotHasDecadeAuthError(snapshot)) {
    clearAuthRecoveryRefresh();
    return;
  }
  if (state.authRecoveryTimer || state.inflight || state.settingsSaving) return;
  const delay = AUTH_RECOVERY_DELAYS_MS[Math.min(state.authRecoveryAttempt, AUTH_RECOVERY_DELAYS_MS.length - 1)];
  state.authRecoveryTimer = window.setTimeout(async () => {
    state.authRecoveryTimer = null;
    if (!state.popoverVisible) return;
    if (state.inflight || state.settingsSaving) {
      updateAuthRecoveryRefresh(state.snapshot);
      return;
    }
    state.authRecoveryAttempt += 1;
    const ok = await fetchSnapshot(true);
    if (!state.popoverVisible) return;
    if (ok && !snapshotHasDecadeAuthError(state.snapshot)) {
      clearAuthRecoveryRefresh();
      scheduleSnapshotRefresh();
      return;
    }
    updateAuthRecoveryRefresh(state.snapshot);
  }, delay);
}

function schedulePostReportSnapshotRefresh(
  baselineMs = snapshotGeneratedAtMs(state.snapshot),
  attempt = 0,
  period = currentDashboardPeriod(),
) {
  if (state.reportCompletionTimer) {
    window.clearTimeout(state.reportCompletionTimer);
    state.reportCompletionTimer = null;
  }
  const index = Math.min(Math.max(0, attempt), REPORT_COMPLETION_RETRY_DELAYS_MS.length - 1);
  state.reportCompletionTimer = window.setTimeout(async () => {
    state.reportCompletionTimer = null;
    if (!state.popoverVisible) return;
    if (state.inflight || state.settingsSaving) {
      if (index < REPORT_COMPLETION_RETRY_DELAYS_MS.length - 1) {
        schedulePostReportSnapshotRefresh(baselineMs, index + 1, period);
      }
      return;
    }
    const ok = await fetchSnapshot(true);
    if (!state.popoverVisible) return;
    const reportStatus = String(state.snapshot?.report_status || "").trim();
    if (reportStatus === "failed" || reportStatus === "deferred") {
      return;
    }
    if (reportStatus === "running") {
      blockRefreshRetry(
        state.snapshot?.report_retry_after_ms || 30000,
        true,
        baselineMs,
        period,
      );
      return;
    }
    const updatedMs = snapshotGeneratedAtMs(state.snapshot);
    if (ok && (!baselineMs || updatedMs > baselineMs)) {
      if (dashboardPeriodMissing(state.snapshot, period)) scheduleDashboardPeriodRetry(period);
      scheduleSnapshotRefresh();
      return;
    }
    if (index < REPORT_COMPLETION_RETRY_DELAYS_MS.length - 1) {
      schedulePostReportSnapshotRefresh(baselineMs, index + 1, period);
    }
  }, REPORT_COMPLETION_RETRY_DELAYS_MS[index]);
  return true;
}

function blockRefreshRetry(
  ms,
  pollForCompletion = false,
  baselineMs = snapshotGeneratedAtMs(state.snapshot),
  period = currentDashboardPeriod(),
) {
  const duration = Math.max(0, Number(ms || 0));
  state.refreshRetryBlockedUntil = duration > 0 ? Date.now() + duration : 0;
  if (state.refreshRetryTimer) {
    window.clearTimeout(state.refreshRetryTimer);
    state.refreshRetryTimer = null;
  }
  if (duration > 0) {
    state.refreshRetryTimer = window.setTimeout(() => {
      state.refreshRetryBlockedUntil = 0;
      state.refreshRetryTimer = null;
      updateInflightControls();
      if (pollForCompletion) schedulePostReportSnapshotRefresh(baselineMs, 0, period);
    }, duration);
  } else if (pollForCompletion) {
    schedulePostReportSnapshotRefresh(baselineMs, 0, period);
  }
  updateInflightControls();
}

function clearSnapshotRetry() {
  if (state.snapshotRetryTimer) {
    window.clearTimeout(state.snapshotRetryTimer);
    state.snapshotRetryTimer = null;
  }
  state.snapshotRetryAttempt = 0;
}

function scheduleSnapshotRetry() {
  if (!state.popoverVisible || state.settingsSaving || state.snapshotRetryTimer) return;
  const delay = SNAPSHOT_RETRY_DELAYS_MS[Math.min(state.snapshotRetryAttempt, SNAPSHOT_RETRY_DELAYS_MS.length - 1)];
  state.snapshotRetryAttempt += 1;
  state.snapshotRetryTimer = window.setTimeout(async () => {
    state.snapshotRetryTimer = null;
    if (!state.popoverVisible || state.inflight || state.settingsSaving) {
      scheduleSnapshotRetry();
      return;
    }
    const ok = await fetchSnapshot(false);
    if (!state.popoverVisible) return;
    if (ok) {
      clearSnapshotRetry();
      scheduleSnapshotRefresh();
      return;
    }
    scheduleSnapshotRetry();
  }, delay);
}

function clearDashboardPeriodRetry() {
  if (state.dashboardPeriodRetryTimer) {
    window.clearTimeout(state.dashboardPeriodRetryTimer);
    state.dashboardPeriodRetryTimer = null;
  }
  state.dashboardPeriodRetryPeriod = "";
  state.dashboardPeriodRetryAttempt = 0;
  state.dashboardPeriodRetryInFlight = false;
  state.dashboardPeriodRetrySeq += 1;
}

function syncDashboardPeriodRetryState(snapshot = state.snapshot) {
  const period = state.dashboardPeriodRetryPeriod;
  if (!period) return;
  if (currentDashboardPeriod(snapshot) !== period || snapshotHasDashboardPeriod(snapshot, period)) {
    clearDashboardPeriodRetry();
  }
}

function scheduleDashboardPeriodRetry(period, attempt = 0) {
  if (
    !state.popoverVisible
    || !DASHBOARD_PERIODS.some((item) => item.value === period)
    || currentDashboardPeriod() !== period
    || snapshotHasDashboardPeriod(state.snapshot, period)
  ) {
    if (state.dashboardPeriodRetryPeriod === period || snapshotHasDashboardPeriod(state.snapshot, period)) {
      clearDashboardPeriodRetry();
    }
    return false;
  }
  if (state.dashboardPeriodRetryInFlight && state.dashboardPeriodRetryPeriod !== period) {
    clearDashboardPeriodRetry();
  }
  if (state.dashboardPeriodRetryInFlight) return false;
  if (state.dashboardPeriodRetryTimer) {
    window.clearTimeout(state.dashboardPeriodRetryTimer);
    state.dashboardPeriodRetryTimer = null;
  }
  state.dashboardPeriodRetryPeriod = period;
  state.dashboardPeriodRetryAttempt = attempt;
  if (attempt >= DASHBOARD_PERIOD_RETRY_DELAYS_MS.length) {
    state.dashboardPeriodRetryAttempt = DASHBOARD_PERIOD_RETRY_DELAYS_MS.length;
    return false;
  }
  const index = Math.min(Math.max(0, attempt), DASHBOARD_PERIOD_RETRY_DELAYS_MS.length - 1);
  state.dashboardPeriodRetryTimer = window.setTimeout(async () => {
    state.dashboardPeriodRetryTimer = null;
    if (
      !state.popoverVisible
      || currentDashboardPeriod() !== period
      || snapshotHasDashboardPeriod(state.snapshot, period)
    ) {
      clearDashboardPeriodRetry();
      return;
    }
    if (state.inflight || state.settingsSaving) {
      scheduleDashboardPeriodRetry(period, attempt + 1);
      return;
    }
    const loaded = await fetchDashboardPeriodSnapshot(period);
    if (
      !loaded
      && state.popoverVisible
      && currentDashboardPeriod() === period
      && !snapshotHasDashboardPeriod(state.snapshot, period)
    ) {
      scheduleDashboardPeriodRetry(period, attempt + 1);
    }
  }, DASHBOARD_PERIOD_RETRY_DELAYS_MS[index]);
  return true;
}

async function fetchDashboardPeriodSnapshot(period) {
  if (state.dashboardPeriodRetryInFlight) return false;
  const requestSeq = ++state.dashboardPeriodRetrySeq;
  const settingsSeq = state.settingsSeq;
  const snapshotSeq = state.snapshotRequestSeq;
  state.dashboardPeriodRetryInFlight = true;
  let ok = false;
  try {
    const res = await fetchWithTimeout("./api/snapshot?force=1", { credentials: "same-origin" }, SNAPSHOT_TIMEOUT_MS);
    if (!res.ok) throw statusError("dashboard-period", res.status);
    const snapshot = await res.json();
    if (
      requestSeq !== state.dashboardPeriodRetrySeq
      || settingsSeq !== state.settingsSeq
      || snapshotSeq !== state.snapshotRequestSeq
    ) return false;
    if (!snapshotHasDashboardPeriod(snapshot, period)) return false;
    if (!applyDashboardPeriodSnapshot(snapshot, period)) return false;
    ok = true;
  } catch (err) {
    if (err && err.status) console.warn("dashboard period retry error", err.status);
    else console.warn("dashboard period retry error");
  } finally {
    if (requestSeq === state.dashboardPeriodRetrySeq) {
      state.dashboardPeriodRetryInFlight = false;
    }
  }
  return ok;
}

function mergeDashboardPeriodSnapshot(current, incoming, period) {
  // Period retries can return a sparse snapshot. Keep the mounted dashboard
  // intact and merge only the analytics window that was explicitly requested.
  const report = dashboardReport(incoming, period);
  if (!report) return null;
  const currentSnapshot = current && typeof current === "object" ? current : {};
  const currentAnalytics = currentSnapshot.analytics && typeof currentSnapshot.analytics === "object"
    ? currentSnapshot.analytics
    : {};
  const currentPeriods = currentAnalytics.periods && typeof currentAnalytics.periods === "object"
    ? currentAnalytics.periods
    : {};
  return {
    ...currentSnapshot,
    analytics: {
      ...currentAnalytics,
      periods: {
        ...currentPeriods,
        [period]: report,
      },
    },
  };
}

function applyDashboardPeriodSnapshot(incoming, period) {
  const merged = mergeDashboardPeriodSnapshot(state.snapshot, incoming, period);
  if (!merged) return false;
  state.snapshot = merged;
  syncDashboardPeriodRetryState(merged);
  const agg = aggregateStatus(merged.plans, state.settings);
  renderHeader(merged, agg);
  renderTokensStrip(merged.tokens, merged.errors, { suppressSecondaryMotion: true });
  renderSummary(merged, agg, { suppressSecondaryMotion: true });
  state.presentationSignature = dashboardPresentationSignature(merged);
  return true;
}

function cloneSettings(value) {
  const source = value || {};
  if (typeof structuredClone === "function") return structuredClone(source);
  return JSON.parse(JSON.stringify(source));
}

function applySettingsBusyState() {
  const drawer = document.querySelector('[data-region="settings"]');
  if (!drawer) return;
  drawer.setAttribute("aria-busy", state.settingsSaving ? "true" : "false");
}

function updateSettingsSaveStatus(text) {
  state.settingsStatus = text || "";
  const node = document.querySelector('[data-bind="settings-save-status"]');
  if (!node) return;
  node.textContent = state.settingsStatus;
  node.classList.toggle("hidden", !state.settingsStatus);
}

function scheduleSettingsSavedClear() {
  if (state.settingsStatusTimer) window.clearTimeout(state.settingsStatusTimer);
  state.settingsStatusTimer = window.setTimeout(() => {
    updateSettingsSaveStatus("");
    state.settingsStatusTimer = null;
  }, 1800);
}

function showToast(message, ms = 4000, kind = "info") {
  const toast = document.querySelector('[data-region="toast"]');
  if (!toast) return;
  toast.textContent = message;
  toast.classList.remove("is-success", "is-warning", "is-error");
  if (kind) toast.classList.add(`is-${kind}`);
  toast.classList.remove("hidden");
  if (state.toastTimer) window.clearTimeout(state.toastTimer);
  state.toastTimer = window.setTimeout(() => {
    toast.classList.add("hidden");
  }, ms);
}

function hideToast() {
  const toast = document.querySelector('[data-region="toast"]');
  if (toast) {
    toast.textContent = "";
    toast.classList.add("hidden");
  }
  if (state.toastTimer) window.clearTimeout(state.toastTimer);
  state.toastTimer = null;
}

// --- Native bridge ----------------------------------------------------
//
// The popover is loaded inside an NSPanel-hosted WKWebView. The native
// side exposes two WKScriptMessageHandler channels: `decadeResize` for
// dynamic height adjustments (clamped to the current screen in the .m file) and
// `decadeAction` for host-driven actions like opening the dashboard.
// All callers must feature-detect because the same HTML is reachable
// via the loopback server in a regular browser during development; in
// that case `window.webkit` is undefined and we silently no-op.

function nativeBridgeAvailable(channel) {
  return typeof window !== "undefined"
    && window.webkit
    && window.webkit.messageHandlers
    && window.webkit.messageHandlers[channel];
}

function postDecadeAction(action) {
  if (!nativeBridgeAvailable("decadeAction")) return;
  try { window.webkit.messageHandlers.decadeAction.postMessage({ action }); }
  catch (_) { /* host disconnect: ignore. */ }
}

function afterNextPaint(callback) {
  let finished = false;
  const finish = () => {
    if (finished) return;
    finished = true;
    window.clearTimeout(fallbackTimer);
    callback();
  };
  // Hidden WKWebViews may suspend animation frames until the panel is shown.
  const fallbackTimer = window.setTimeout(finish, 100);
  if (typeof window.requestAnimationFrame !== "function") return;
  window.requestAnimationFrame(() => {
    if (finished) return;
    window.requestAnimationFrame(finish);
  });
}

function removeInlineStyleProperty(style, name) {
  if (!style || !name) return;
  if (typeof style.removeProperty === "function") {
    style.removeProperty(name);
    return;
  }
  delete style[name];
}

const SCREENSHOT_CAMERA_ICON_HTML = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M14.5 5 13 3h-2L9.5 5H6.8A2.8 2.8 0 0 0 4 7.8v9.4A2.8 2.8 0 0 0 6.8 20h10.4a2.8 2.8 0 0 0 2.8-2.8V7.8A2.8 2.8 0 0 0 17.2 5h-2.7Z"/><circle cx="12" cy="12.5" r="3.4"/></svg>';
const SCREENSHOT_CHECK_ICON_HTML = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>';

function setScreenshotButtonIcon(kind) {
  const btn = document.querySelector('[data-action="copy-screenshot"]');
  if (!btn) return;
  btn.innerHTML = kind === "success" ? SCREENSHOT_CHECK_ICON_HTML : SCREENSHOT_CAMERA_ICON_HTML;
}

function clearScreenshotButtonSuccess() {
  if (state.screenshotSuccessTimer) {
    window.clearTimeout(state.screenshotSuccessTimer);
    state.screenshotSuccessTimer = null;
  }
  const btn = document.querySelector('[data-action="copy-screenshot"]');
  btn?.classList.remove("is-success");
  if (btn && !btn.classList.contains("is-loading")) {
    btn.disabled = false;
    btn.removeAttribute("aria-disabled");
    btn.removeAttribute("disabled");
  }
  setScreenshotButtonIcon("camera");
}

function setScreenshotButtonBusy(active) {
  const btn = document.querySelector('[data-action="copy-screenshot"]');
  if (!btn) return;
  btn.classList.toggle("is-loading", active);
  btn.disabled = Boolean(active);
  if (active) {
    clearScreenshotButtonSuccess();
    btn.setAttribute("aria-busy", "true");
    btn.setAttribute("aria-disabled", "true");
    btn.setAttribute("disabled", "");
    return;
  }
  btn.removeAttribute("aria-busy");
  btn.removeAttribute("aria-disabled");
  btn.removeAttribute("disabled");
  btn.title = t("action.screenshot");
}

function finishScreenshotCopy(ok, options = {}) {
  const seq = Number(options.seq || 0);
  if (seq > 0 && state.activeScreenshotSeq > 0 && seq !== state.activeScreenshotSeq) {
    return false;
  }
  if (state.screenshotTimer) {
    window.clearTimeout(state.screenshotTimer);
    state.screenshotTimer = null;
  }
  state.activeScreenshotSeq = 0;
  setScreenshotButtonBusy(false);
  restoreAfterScreenshotCapture();
  if (options.suppressFeedback || !state.popoverVisible) {
    clearScreenshotButtonSuccess();
    return true;
  }
  const btn = document.querySelector('[data-action="copy-screenshot"]');
  if (ok) {
    setScreenshotButtonIcon("success");
    btn?.classList.add("is-success");
    btn?.removeAttribute("aria-busy");
    btn?.setAttribute("aria-disabled", "true");
    btn?.setAttribute("disabled", "");
    if (btn) btn.disabled = true;
    state.screenshotSuccessTimer = window.setTimeout(() => {
      clearScreenshotButtonSuccess();
    }, 1600);
    showToast(t("toast.screenshotCopied"), 1800, "success");
    return true;
  }
  clearScreenshotButtonSuccess();
  showToast(t("toast.screenshotFailed"), 3200, "error");
  return true;
}

function prepareFullScreenshotCapture() {
  const body = document.querySelector('[data-region="body-scroll"]');
  const drawer = document.querySelector('[data-region="settings"]');
  state.screenshotRestore = {
    bodyScrollTop: body?.scrollTop || 0,
    bodyScrollLeft: body?.scrollLeft || 0,
    drawerOpen: Boolean(state.drawerOpen),
    drawerScrollTop: drawer?.scrollTop || 0,
    drawerScrollLeft: drawer?.scrollLeft || 0,
    integrationsOpen: Boolean(state.integrationsOpen),
    iconMotionCurveOpen: Boolean(state.iconMotionCurveOpen),
    iconColorScaleOpen: Boolean(state.iconColorScaleOpen),
  };
  hideHeatmapTooltip();
  hideContextMenu();
}

function restoreAfterScreenshotCapture() {
  const restore = state.screenshotRestore;
  state.screenshotRestore = null;
  if (!restore) return;
  const root = document.documentElement;
  delete root.dataset.screenshotting;
  removeInlineStyleProperty(root.style, "--decade-screenshot-panel-height");
  removeInlineStyleProperty(root.style, "--decade-screenshot-body-height");
  document.querySelector('[data-decade-screenshot-clone="1"]')?.remove?.();
  state.drawerOpen = Boolean(restore.drawerOpen);
  state.integrationsOpen = Boolean(restore.integrationsOpen);
  state.iconMotionCurveOpen = Boolean(restore.iconMotionCurveOpen);
  state.iconColorScaleOpen = Boolean(restore.iconColorScaleOpen);
  const body = document.querySelector('[data-region="body-scroll"]');
  const drawer = document.querySelector('[data-region="settings"]');
  const restoreScroll = () => {
    if (body) {
      body.scrollTop = restore.bodyScrollTop || 0;
      body.scrollLeft = restore.bodyScrollLeft || 0;
    }
    if (restore.drawerOpen && drawer) {
      drawer.scrollTop = restore.drawerScrollTop || 0;
      drawer.scrollLeft = restore.drawerScrollLeft || 0;
    }
  };
  restoreScroll();
  window.requestAnimationFrame?.(restoreScroll);
}

function copyFullScreenshot() {
  if (state.screenshotTimer || state.screenshotSuccessTimer) return;
  if (!nativeBridgeAvailable("decadeAction")) {
    showToast(t("toast.screenshotUnavailable"), 2600, "warning");
    return;
  }
  const seq = ++state.screenshotSeq;
  state.activeScreenshotSeq = seq;
  prepareFullScreenshotCapture();
  setScreenshotButtonBusy(true);
  state.screenshotTimer = window.setTimeout(() => {
    finishScreenshotCopy(false, { seq, suppressFeedback: !state.popoverVisible });
  }, 12000);
  if (window.requestAnimationFrame) {
    window.requestAnimationFrame(() => postDecadeAction(`copy_full_screenshot:${seq}`));
    return;
  }
  postDecadeAction(`copy_full_screenshot:${seq}`);
}

function postDecadeResize(height) {
  if (!nativeBridgeAvailable("decadeResize")) return;
  try { window.webkit.messageHandlers.decadeResize.postMessage({ height }); }
  catch (_) { /* host disconnect: ignore. */ }
}

function iconClock() {
  const svgNS = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(svgNS, "svg");
  svg.setAttribute("class", "meter-clock");
  svg.setAttribute("viewBox", "0 0 12 12");
  svg.setAttribute("aria-hidden", "true");
  const circle = document.createElementNS(svgNS, "circle");
  circle.setAttribute("cx", "6");
  circle.setAttribute("cy", "6");
  circle.setAttribute("r", "4.5");
  const hour = document.createElementNS(svgNS, "path");
  hour.setAttribute("d", "M6 3.5v2.7");
  const minute = document.createElementNS(svgNS, "path");
  minute.setAttribute("d", "M6 6.2l2 1.2");
  svg.appendChild(circle);
  svg.appendChild(hour);
  svg.appendChild(minute);
  return svg;
}

function aggregateStatus(plans, settings = state.settings) {
  let worst = "healthy";
  let highest = null;
  let warnings = 0;
  let critical = 0;
  let active = 0;
  let quotaCount = 0;
  for (const p of plans || []) {
    if (p.status !== "supported") continue;
    active++;
    for (const q of displayQuotasForPlan(p)) {
      const used = quotaUsedPercent(q);
      quotaCount++;
      if (highest === null || used > highest) highest = used;
      const sev = severityFromUsedPercent(used, settings);
      if (sev === "danger") critical++;
      else if (sev === "warning") warnings++;
      if (sev === "danger") worst = "danger";
      else if (sev === "warning" && worst !== "danger") worst = "warning";
    }
  }
  return { status: worst, highest, warnings, critical, active, quotaCount };
}

function headerSubtitleText(snapshot, agg) {
  const parts = [];
  const activity = isLegacyVisualDesign()
    ? (snapshot?.activity || {})
    : (dashboardReport(snapshot, "day")?.stats || {});
  if (Number(activity.sessions || 0) > 0) {
    parts.push(countText(activity.sessions, activity.session_display || activity.sessions_display || activity.sessions, "header.chat.one", "header.chat.other"));
  }
  if (Number(activity.messages || 0) > 0) {
    parts.push(t("header.messages", { count: activity.message_display || activity.messages_display || activity.messages }));
  }
  if (parts.length > 0) return parts.join(" · ");

  if (!isLegacyVisualDesign()) {
    const stats = dashboardReport(snapshot)?.stats;
    if (stats?.token_display) return t("header.tokens", { count: stats.token_display });
  } else {
    const tokens = snapshot?.tokens || {};
    if (tokens.today?.display) return t("header.tokens", { count: tokens.today.display });
    if (tokens.seven_day?.display) return t("header.tokens", { count: tokens.seven_day.display });
    if (tokens.all_time?.display) return t("header.tokens", { count: tokens.all_time.display });
  }

  if (agg?.active) return countText(agg.active, agg.active, "header.plan.one", "header.plan.other");
  return t("header.companion");
}

// --- Renderers ---------------------------------------------------------

function renderHeader(snapshot, agg) {
  if (!isLegacyVisualDesign()) return renderDefaultHeader(snapshot, agg);
  return renderLegacyHeader(snapshot, agg);
}

function renderDefaultHeader(snapshot, agg) {
  const subtitle = document.querySelector('[data-bind="subtitle"]');
  const periodRail = document.querySelector('[data-region="period-rail"]');
  if (!periodRail) return;
  if (subtitle) subtitle.textContent = headerSubtitleText(snapshot, agg);
  periodRail.innerHTML = "";
  periodRail.appendChild(renderDashboardPeriodTabs());
}

function renderLegacyHeader(snapshot, agg) {
  const subtitle = document.querySelector('[data-bind="subtitle"]');
  const badge = document.querySelector('[data-region="status-badge"]');
  if (!badge) return;
  let label = badge.querySelector('[data-bind="status-label"]');
  if (!label) {
    badge.innerHTML = '<span class="menubar-status-dot"></span><span data-bind="status-label"></span>';
    label = badge.querySelector('[data-bind="status-label"]');
  }

  if (subtitle) subtitle.textContent = headerSubtitleText(snapshot, agg);

  badge.classList.remove("status-healthy", "status-warning", "status-danger", "status-critical");
  badge.removeAttribute("title");
  if (agg.active === 0) {
    if (label) label.textContent = t("status.noPlans");
    badge.classList.add("status-healthy");
  } else if (!agg.quotaCount) {
    if (label) label.textContent = countText(agg.active, agg.active, "header.plan.one", "header.plan.other");
    badge.title = t("status.detectedNoQuota");
    badge.classList.add("status-healthy");
  } else if (agg.status === "danger") {
    if (label) label.textContent = t("status.quota", { percent: Math.round(agg.highest) });
    badge.title = t("status.highestQuota", { percent: Math.round(agg.highest) });
    badge.classList.add("status-danger");
  } else if (agg.status === "warning") {
    if (label) label.textContent = t("status.quota", { percent: Math.round(agg.highest) });
    badge.title = t("status.highestQuota", { percent: Math.round(agg.highest) });
    badge.classList.add("status-warning");
  } else {
    if (label) label.textContent = t("status.allGood");
    badge.classList.add("status-healthy");
  }
}

function isLegacyVisualDesign(settings = state.settings) {
  return normalizeVisualDesignId(settings?.visual_design, settings?.visual_theme) === "legacy";
}

function dashboardPeriodAvailable(snapshot, period) {
  return Boolean(dashboardReport(snapshot, period));
}

function dashboardHasExplicitPeriods(snapshot) {
  const periods = snapshot?.analytics?.periods;
  return Boolean(periods && typeof periods === "object" && Object.keys(periods).length > 0);
}

function snapshotHasDashboardPeriod(snapshot, period) {
  return Boolean(dashboardReport(snapshot, period));
}

function dashboardPeriodPending(snapshot, period = currentDashboardPeriod(snapshot)) {
  return Boolean(
    state.dashboardPeriodRetryPeriod === period
    && currentDashboardPeriod(snapshot) === period
    && !snapshotHasDashboardPeriod(snapshot, period)
  );
}

function dashboardPeriodMissing(snapshot, period = currentDashboardPeriod(snapshot)) {
  if (!isLegacyVisualDesign() && snapshot?.analytics && !snapshotHasDashboardPeriod(snapshot, period)) return true;
  return Boolean(
    (dashboardHasExplicitPeriods(snapshot) && !snapshotHasDashboardPeriod(snapshot, period))
    || dashboardPeriodPending(snapshot, period)
  );
}

function resolveDashboardPeriod(snapshot, preferred = state.dashboardPeriod) {
  const normalized = DASHBOARD_PERIODS.some((item) => item.value === preferred) ? preferred : "week";
  return normalized;
}

function currentDashboardPeriod(snapshot = state.snapshot) {
  return resolveDashboardPeriod(snapshot);
}

function syncDashboardPeriod(snapshot) {
  const resolved = resolveDashboardPeriod(snapshot);
  if (resolved === state.dashboardPeriod) return false;
  state.dashboardPeriod = resolved;
  state.dashboardPeriodGeneration += 1;
  state.presentationSignature = "";
  state.expandedBreakdowns.clear();
  return true;
}

function testModeQaParams() {
  if (!window.__DECADE_TEST_SNAPSHOT) return null;
  try {
    const href = String(window.location?.href || window.location || "http://127.0.0.1/");
    return new URL(href, "http://127.0.0.1/").searchParams;
  } catch (_) {
    return null;
  }
}

function applyTestModeQaHooks() {
  const params = testModeQaParams();
  if (!params) return false;
  const period = String(params.get("period") || "").trim().toLowerCase();
  if (DASHBOARD_PERIODS.some((item) => item.value === period)) {
    if (state.dashboardPeriod !== period) state.dashboardPeriodGeneration += 1;
    state.dashboardPeriod = period;
  }
  if (params.get("settings") === "1") {
    state.testModeOpenSettings = true;
    state.drawerOpen = true;
  }
  return true;
}

function dashboardPeriodLabel(period) {
  return t(`period.${period.value}`) || period.label;
}

function dashboardWindow(snapshot, period = currentDashboardPeriod()) {
  const report = dashboardReport(snapshot, period);
  if (report?.stats) {
    return {
      label: t("tokens.total"),
      window: {
        display: report.stats.token_display || formatTokenDisplay(report.stats.tokens || 0),
        tokens: report.stats.tokens,
        cost_display: report.stats.cost_display,
        cost_usd: report.stats.cost_usd,
      },
      meta: period,
    };
  }
  if (dashboardPeriodMissing(snapshot, period)) {
    return {
      label: t("tokens.total"),
      window: null,
      meta: dashboardPeriodLabel({ value: period, label: period }),
      missing: true,
    };
  }
  if (!isLegacyVisualDesign()) {
    return {
      label: t("tokens.total"),
      window: null,
      meta: dashboardPeriodLabel({ value: period, label: period }),
      missing: true,
    };
  }
  const tokens = snapshot?.tokens || {};
  if (period === "day") return { label: t("tokens.total"), window: tokens.today, meta: t("tokens.todayLabel") };
  if (period === "month") return { label: t("tokens.total"), window: null, meta: t("tokens.month") || "Month" };
  if (period === "all") return { label: t("tokens.total"), window: tokens.all_time, meta: t("tokens.allTime") };
  return { label: t("tokens.total"), window: tokens.seven_day, meta: t("tokens.sevenDaysLabel") };
}

function dashboardPeriodMeta(period = currentDashboardPeriod()) {
  return dashboardPeriodLabel({ value: period, label: period });
}

function renderDashboardPeriodLoadingHero(period = currentDashboardPeriod()) {
  return el("section", {
    class: "tokenscope-hero tokenscope-period-loading",
    dataset: { periodStatus: "loading", period },
  },
    el("div", { class: "tokenscope-hero-top" },
      el("div", {},
        el("span", { class: "tokenscope-section-title" }, t("tokens.total")),
        el("div", { class: "tokenscope-hero-value-row" },
          el("div", { class: "tokenscope-hero-value is-placeholder", "aria-label": t("tokens.loading") }, "—"),
        ),
      ),
      el("div", { class: "tokenscope-hero-actions" },
        el("div", { class: "tokenscope-cost-estimate" },
          el("span", {}, t("tokens.estimatedCost")),
          el("strong", { title: t("tokens.loading"), "aria-label": t("tokens.loading") }, "—"),
          el("small", {}, dashboardPeriodMeta(period)),
        ),
      ),
    ),
    el("div", { class: "tokenscope-period-loading-note" }, t("tokens.loading")),
  );
}

function loadingBarCountForPeriod(period) {
  if (period === "day") return 24;
  if (period === "month") return 30;
  if (period === "all") return 12;
  return 7;
}

function renderDashboardPeriodLoadingBars(period = currentDashboardPeriod()) {
  const count = loadingBarCountForPeriod(period);
  const heights = [28, 46, 34, 62, 40, 72, 52, 36];
  const columns = Array.from({ length: count }, (_, index) => el("div", {
    class: "tokenscope-bar-column is-placeholder",
    style: { "--ts-placeholder-height": `${heights[index % heights.length]}%` },
  }, el("span", { class: "tokenscope-bar is-empty" })));
  const labels = Array.from({ length: count }, (_, index) => el("span", { class: "tokenscope-bar-label" }, index === 0 ? dashboardPeriodMeta(period) : ""));
  return el("div", { class: `tokenscope-bars is-loading is-${period}`, style: { "--bar-count": String(Math.max(1, count)) } },
    el("div", { class: "tokenscope-bars-plot" },
      el("div", { class: "tokenscope-chart-grid", "aria-hidden": "true" },
        [20, 40, 60, 80].map((position) => el("span", { style: { bottom: `${position}%` } })),
      ),
      el("div", { class: "tokenscope-bars-columns" }, columns),
    ),
    el("div", { class: "tokenscope-bar-labels", "aria-hidden": "true" }, labels),
  );
}

function renderDashboardPeriodLoadingSummary(period = currentDashboardPeriod()) {
  return [
    el("section", {
      class: "tokenscope-section tokenscope-chart-section tokenscope-period-loading",
      dataset: { periodStatus: "loading", period },
    },
      el("div", { class: "tokenscope-section-head" },
        el("div", { class: "tokenscope-section-title" }, dashboardPeriodMeta(period)),
        el("span", { class: "tokenscope-section-meta" }, t("tokens.loading")),
      ),
      renderDashboardPeriodLoadingBars(period),
    ),
    el("section", { class: "tokenscope-section tokenscope-period-loading-card" },
      el("div", { class: "tokenscope-section-head" },
        el("div", { class: "tokenscope-section-title" }, t("breakdown.tokensByModel")),
        el("span", { class: "tokenscope-section-meta" }, dashboardPeriodMeta(period)),
      ),
      el("div", { class: "tokenscope-loading-rows", "aria-label": t("tokens.loading") },
        [0, 1, 2].map((index) => el("div", {
          class: "tokenscope-loading-row",
          style: { "--ts-row-delay": `${index * 45}ms` },
        },
          el("span", {}),
          el("i", {}),
          el("strong", {}),
        )),
      ),
    ),
  ];
}

function dashboardReport(snapshot, period = currentDashboardPeriod()) {
  const analytics = snapshot?.analytics;
  if (!analytics) return null;
  if (analytics.periods && Object.keys(analytics.periods).length > 0) {
    return analytics.periods[period] || null;
  }
  return period === "week" ? analytics : null;
}

function stableStringify(value) {
  if (value === null || value === undefined) return "";
  if (typeof value !== "object") return JSON.stringify(value);
  if (Array.isArray(value)) return `[${value.map(stableStringify).join(",")}]`;
  return `{${Object.keys(value).sort().map((key) => `${JSON.stringify(key)}:${stableStringify(value[key])}`).join(",")}}`;
}

function dashboardPresentationSignature(snapshot) {
  if (isLegacyVisualDesign()) return "";
  const period = currentDashboardPeriod();
  const report = dashboardReport(snapshot, period);
  const payload = {
    period,
    language: languageId(state.settings),
    appearance: state.settings?.theme || "system",
    design: normalizeVisualDesignId(state.settings?.visual_design, state.settings?.visual_theme),
    visual: normalizeVisualThemeId(state.settings?.visual_theme),
    report: report ? {
      range: report.range,
      stats: report.stats,
      daily: report.daily,
      models: report.models,
      tools: report.tools,
      mcp: report.mcp,
      active_mcp_servers: report.active_mcp_servers,
      skills: report.skills,
    } : null,
  };
  return stableStringify(payload);
}

function renderDashboardPeriodTabs(snapshot = state.snapshot) {
  const active = currentDashboardPeriod(snapshot);
  return el("div", { class: "tokenscope-segmented", role: "tablist", "aria-label": t("dashboard.usageRange") },
    DASHBOARD_PERIODS.map((period) => {
      const missing = dashboardPeriodMissing(snapshot, period.value);
      const pending = missing && period.value === active;
      return el("button", {
        type: "button",
        class: [
          period.value === active ? "is-active" : "",
          missing ? "is-missing" : "",
          pending ? "is-pending" : "",
        ].filter(Boolean).join(" "),
        role: "tab",
        "aria-disabled": "false",
        "aria-selected": period.value === active ? "true" : "false",
        "aria-busy": pending ? "true" : null,
        dataset: { action: "dashboard-period", value: period.value },
      }, dashboardPeriodLabel(period));
    }),
  );
}

function selectDashboardPeriod(next) {
  if (
    !DASHBOARD_PERIODS.some((period) => period.value === next)
    || next === currentDashboardPeriod()
  ) return false;
  state.dashboardPeriod = next;
  state.dashboardPeriodGeneration += 1;
  state.expandedBreakdowns.clear();
  if (state.snapshot) {
    const periodReady = snapshotHasDashboardPeriod(state.snapshot, next);
    if (periodReady) {
      clearDashboardPeriodRetry();
    } else {
      if (state.dashboardPeriodRetryPeriod && state.dashboardPeriodRetryPeriod !== next) {
        clearDashboardPeriodRetry();
      }
      state.dashboardPeriodRetryPeriod = next;
    }
    const agg = aggregateStatus(state.snapshot.plans, state.settings);
    renderHeader(state.snapshot, agg);
    renderTokensStrip(state.snapshot.tokens, state.snapshot.errors, { suppressSecondaryMotion: true });
    renderSummary(state.snapshot, agg, { suppressSecondaryMotion: true });
    state.presentationSignature = dashboardPresentationSignature(state.snapshot);
    if (!periodReady) scheduleDashboardPeriodRetry(next);
  }
  return true;
}

function formatShare(value) {
  const n = Number(value || 0);
  if (!Number.isFinite(n) || n <= 0) return "0.0%";
  return `${(Math.round(n * 10) / 10).toFixed(1)}%`;
}

function apportionedWholePercentShares(items = []) {
  let values = items.map((item) => {
    const value = Number(item?.share || 0);
    return Number.isFinite(value) && value > 0 ? value : 0;
  });
  let total = values.reduce((sum, value) => sum + value, 0);
  if (total <= 0) {
    values = items.map(breakdownTokenValue);
    total = values.reduce((sum, value) => sum + value, 0);
  }
  if (total <= 0) return values.map(() => 0);
  const raw = values.map((value) => (value / total) * 1000);
  const units = raw.map(Math.floor);
  let remaining = 1000 - units.reduce((sum, value) => sum + value, 0);
  raw
    .map((value, index) => ({ index, fraction: value - Math.floor(value) }))
    .sort((a, b) => b.fraction - a.fraction || a.index - b.index)
    .forEach(({ index }) => {
      if (remaining <= 0) return;
      units[index] += 1;
      remaining -= 1;
    });
  return units.map((value) => value / 10);
}

function relativeCountBarShares(items = []) {
  const values = items.map(breakdownCountValue);
  const max = values.reduce((current, value) => Math.max(current, value), 0);
  if (max <= 0) return values.map(() => 0);
  return values.map((value) => clampPercent((value / max) * 100));
}

function relativeTokenBarShares(items = []) {
  const values = items.map(breakdownTokenValue);
  const max = values.reduce((current, value) => Math.max(current, value), 0);
  if (max <= 0) return values.map(() => 0);
  return values.map((value) => clampPercent((value / max) * 100));
}

function formatOneDecimalPercent(value) {
  const n = Number(value || 0);
  if (!Number.isFinite(n)) return "0";
  const rounded = Math.round(Math.abs(n) * 10) / 10;
  return Number.isInteger(rounded) ? String(rounded) : rounded.toFixed(1);
}

function formatTokenDisplay(value) {
	const n = Math.max(0, Number(value || 0));
	if (!Number.isFinite(n)) return "0";
	if (n >= 999_950_000) return `${(n / 1_000_000_000).toFixed(n >= 10_000_000_000 ? 1 : 2).replace(/\.0+$/, "").replace(/(\.\d)0$/, "$1")}B`;
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(n >= 10_000_000 ? 1 : 2).replace(/\.0+$/, "").replace(/(\.\d)0$/, "$1")}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(n >= 10_000 ? 1 : 2).replace(/\.0+$/, "").replace(/(\.\d)0$/, "$1")}K`;
  return String(Math.round(n));
}

function formatTotalTokenDisplay(value) {
	const n = Math.max(0, Number(value || 0));
	if (!Number.isFinite(n)) return "0.00M";
	if (n >= 999_995_000) return `${(n / 1_000_000_000).toFixed(2)}B`;
  return `${(n / 1_000_000).toFixed(2)}M`;
}

function formatAnimatedTotalTokenDisplay(value, target) {
  const n = Math.max(0, Number(value || 0));
  const finalValue = Math.max(0, Number(target || 0));
  if (!Number.isFinite(n) || !Number.isFinite(finalValue)) return "0.00M";
  if (finalValue >= 999_995_000) return `${(n / 1_000_000_000).toFixed(2)}B`;
  return `${(n / 1_000_000).toFixed(2)}M`;
}

function formatCountDisplay(value) {
  const n = Math.max(0, Number(value || 0));
  if (!Number.isFinite(n)) return "0";
  return Math.round(n).toLocaleString("en-US");
}

function trimFixedNumber(value, digits) {
  const text = Number(value).toFixed(digits);
  return text.replace(/\.0+$/, "").replace(/(\.\d*[1-9])0+$/, "$1");
}

function formatTpsDisplay(value) {
  const n = Math.max(0, Number(value || 0));
  if (!Number.isFinite(n)) return "0";
  if (n >= 100) return trimFixedNumber(n, 0);
  if (n > 0) return trimFixedNumber(n, 1);
  return "0";
}

function numericCurrencyValue(value, fallbackDisplay = "") {
  const hasDirectValue = typeof value === "number"
    || (typeof value === "string" && value.trim() !== "");
  const direct = hasDirectValue ? Number(value) : NaN;
  if (Number.isFinite(direct)) return direct;
  const text = String(fallbackDisplay || "").replace(/,/g, "").trim();
  const match = text.match(/(-?\d+(?:\.\d+)?)\s*([KMB])?/i);
  if (!match) return NaN;
  const multiplier = { K: 1_000, M: 1_000_000, B: 1_000_000_000 }[String(match[2] || "").toUpperCase()] || 1;
  return Number(match[1]) * multiplier;
}

function formatCurrencyExact(value, fallbackDisplay = "") {
  const n = numericCurrencyValue(value, fallbackDisplay);
  if (!Number.isFinite(n)) return fallbackDisplay || "$0.00";
  return `$${n.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
}

function formatCurrencyCompact(value, fallbackDisplay = "") {
  const n = numericCurrencyValue(value, fallbackDisplay);
  if (!Number.isFinite(n)) return fallbackDisplay || "$0.00";
  const sign = n < 0 ? "-" : "";
  const abs = Math.abs(n);
  if (abs >= 1_000_000_000) return `${sign}$${trimFixedNumber(abs / 1_000_000_000, abs >= 10_000_000_000 ? 1 : 2)}B`;
  if (abs >= 1_000_000) return `${sign}$${trimFixedNumber(abs / 1_000_000, abs >= 10_000_000 ? 1 : 2)}M`;
  if (abs >= 100_000) return `${sign}$${Math.round(abs / 1_000)}K`;
  if (abs >= 10_000) return `${sign}$${trimFixedNumber(abs / 1_000, 1)}K`;
  return formatCurrencyExact(n);
}

function formatMiniCurrency(value, fallbackDisplay = "") {
  const n = numericCurrencyValue(value, fallbackDisplay);
  if (!Number.isFinite(n)) return fallbackDisplay || "$0.00";
  if (Math.abs(n) < 10_000) return `$${n.toFixed(2)}`;
  return formatCurrencyCompact(n, fallbackDisplay);
}

function renderDeltaBadge(percent) {
  const n = Number(percent || 0);
  if (!Number.isFinite(n) || Math.abs(n) < 0.05) return null;
  const direction = n > 0 ? "up" : "down";
  const glyph = n > 0 ? "▲" : "▼";
  return el("span", { class: `tokenscope-delta is-${direction}` }, `${glyph}${formatOneDecimalPercent(n)}%`);
}

function cancelHeroAnimation() {
  if (!state.heroAnimationFrame) return;
  if (typeof window.cancelAnimationFrame === "function") window.cancelAnimationFrame(state.heroAnimationFrame);
  state.heroAnimationFrame = 0;
}

function resetHeroAnimation() {
  cancelHeroAnimation();
  state.heroAnimationKey = "";
  state.heroAnimationValue = 0;
  state.heroAnimationMode = "";
}

function heatmapAnimationKey() {
  return [
    "heatmap",
    state.heatmapSelection || "rolling",
    state.heatmapAnimationGeneration || 0,
  ].join(":");
}

function beginHeatmapAnimation(key = heatmapAnimationKey()) {
  if (isLegacyVisualDesign() || reduceMotionPreferred()) return false;
  state.heatmapAnimationKey = key;
  const root = document.documentElement;
  root.classList.remove("is-heatmap-animating");
  root.dataset.heatmapAnimationKey = key;
  void root.offsetWidth;
  root.classList.add("is-heatmap-animating");
  if (state.heatmapAnimationTimer) window.clearTimeout(state.heatmapAnimationTimer);
  state.heatmapAnimationTimer = window.setTimeout(() => {
    if (state.heatmapAnimationKey === key) root.classList.remove("is-heatmap-animating");
    state.heatmapAnimationTimer = null;
  }, 920);
  return true;
}

function setHeroValueText(node, value, fallback, target = value) {
  if (!node) return;
  const n = Number(value || 0);
  const text = Number.isFinite(n) ? formatAnimatedTotalTokenDisplay(n, target) : (fallback || "—");
  if (node.textContent !== text) node.textContent = text;
}

function reduceMotionPreferred() {
  return Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches);
}

function canUseWebKitViewTransition() {
  return !reduceMotionPreferred()
    && typeof document.startViewTransition === "function"
    && typeof window.CSS?.supports === "function"
    && window.CSS.supports("view-transition-name", "decade-numeric")
    && window.CSS.supports("filter", "blur(1px)");
}

function restoreViewTransitionName(node, previousName) {
  if (!node?.style) return;
  if (previousName) node.style.viewTransitionName = previousName;
  else node.style.viewTransitionName = "";
  node.classList?.remove?.("is-webkit-view-transition");
}

function tryWebKitViewTransition(node, finalText, fromText, runFallback) {
  if (!node || !canUseWebKitViewTransition()) return false;
  const previousName = node.style?.viewTransitionName || "";
  node.textContent = fromText;
  node.style.viewTransitionName = "decade-numeric";
  node.classList?.add?.("is-webkit-view-transition");

  let transition;
  try {
    transition = document.startViewTransition(() => {
      node.textContent = finalText;
    });
  } catch (_) {
    restoreViewTransitionName(node, previousName);
    node.textContent = fromText;
    return false;
  }

  let fallbackStarted = false;
  const fallback = () => {
    if (fallbackStarted) return;
    fallbackStarted = true;
    restoreViewTransitionName(node, previousName);
    node.textContent = fromText;
    runFallback?.();
  };
  transition?.ready?.catch?.(fallback);
  transition?.finished?.finally?.(() => {
    if (!fallbackStarted) restoreViewTransitionName(node, previousName);
  });
  return true;
}

function runTokenScopeHeroCountUp(node, from, finalValue, fallback, key) {
  cancelHeroAnimation();
  state.heroAnimationKey = key;
  state.heroAnimationMode = "tokenscope";
  let start = null;
  const duration = 850;
  const step = (now) => {
    const frameTime = Number(now || window.performance.now());
    if (start === null) start = frameTime;
    const elapsed = Math.max(0, frameTime - start);
    const tValue = Math.min(1, elapsed / duration);
    const eased = 1 - Math.pow(1 - tValue, 3);
    const current = from + ((finalValue - from) * eased);
    state.heroAnimationValue = current;
    setHeroValueText(node, current, fallback, finalValue);
    if (tValue < 1) {
      state.heroAnimationFrame = window.requestAnimationFrame(step);
    } else {
      state.heroAnimationFrame = 0;
      state.heroAnimationValue = finalValue;
      setHeroValueText(node, finalValue, fallback, finalValue);
    }
  };
  setHeroValueText(node, from, fallback, finalValue);
  state.heroAnimationFrame = window.requestAnimationFrame(step);
}

function animateHeroValue(node, target, key, fallback, options = {}) {
  if (!node) return;
  const finalValue = Number(target || 0);
  if (!Number.isFinite(finalValue)) {
    cancelHeroAnimation();
    node.textContent = fallback || "—";
    state.heroAnimationKey = key;
    state.heroAnimationValue = 0;
    state.heroAnimationMode = "";
    return;
  }
  if (finalValue <= 0) {
    cancelHeroAnimation();
    setHeroValueText(node, 0, fallback, 0);
    state.heroAnimationKey = key;
    state.heroAnimationValue = 0;
    state.heroAnimationMode = "";
    return;
  }
  const canAnimate = typeof window.requestAnimationFrame === "function"
    && typeof window.performance?.now === "function";
  if (reduceMotionPreferred() || !canAnimate) {
    cancelHeroAnimation();
    setHeroValueText(node, finalValue, fallback, finalValue);
    state.heroAnimationKey = key;
    state.heroAnimationValue = finalValue;
    state.heroAnimationMode = "";
    return;
  }
  const sameKey = state.heroAnimationKey === key;
  const from = sameKey ? Math.max(0, Number(state.heroAnimationValue || 0)) : 0;
  if (sameKey && Math.abs(from - finalValue) < 1) {
    setHeroValueText(node, finalValue, fallback, finalValue);
    return;
  }
  const finalText = Number.isFinite(finalValue) ? formatAnimatedTotalTokenDisplay(finalValue, finalValue) : (fallback || "—");
  const fromText = Number.isFinite(from) ? formatAnimatedTotalTokenDisplay(from, finalValue) : (fallback || "—");
  const runFallback = () => runTokenScopeHeroCountUp(node, from, finalValue, fallback, key);
  const allowViewTransition = options.allowViewTransition !== false && sameKey;
  if (allowViewTransition && tryWebKitViewTransition(node, finalText, fromText, runFallback)) {
    cancelHeroAnimation();
    state.heroAnimationKey = key;
    state.heroAnimationValue = finalValue;
    state.heroAnimationMode = "webkit-view-transition";
    return;
  }
  runFallback();
}

function clampPercent(value) {
  const n = Number(value || 0);
  if (!Number.isFinite(n)) return 0;
  return Math.max(0, Math.min(100, n));
}

function parseLiveRatePayload(payload) {
  const rawState = String(payload?.state || payload?.status || "").trim().toLowerCase();
  const basis = String(payload?.basis || "").trim().toLowerCase();
  let tps = Number(payload?.tps ?? payload?.tokens_per_second ?? payload?.rate ?? payload?.value);
  if (!Number.isFinite(tps)) {
    const tpm = Number(payload?.tpm ?? payload?.tokens_per_minute);
    if (Number.isFinite(tpm)) tps = tpm / 60;
  }
  const outputBasis = basis === "output";
  const hasTps = outputBasis && Number.isFinite(tps);
  const normalizedTps = hasTps ? Math.max(0, tps) : null;
  let stateValue = rawState || "";
  if (stateValue !== "no_data" && stateValue !== "stale" && stateValue !== "unavailable") {
    stateValue = hasTps ? (normalizedTps > 0 ? "live" : "zero") : "no_data";
  }
  return {
    state: stateValue,
    tps: normalizedTps,
    basis: outputBasis ? "output" : (basis || ""),
    window_seconds: Number(payload?.window_seconds || 0),
    active_sessions: Number(payload?.active_sessions || 0),
    sampled_at: payload?.sampled_at || "",
    latest_event_at: payload?.latest_event_at || null,
  };
}

function liveRatePresentation(rate = state.liveRate) {
  const status = String(rate?.state || "no_data");
  const tps = Number(rate?.tps);
  if (status !== "no_data" && status !== "stale" && status !== "unavailable" && Number.isFinite(tps)) {
    const windowSeconds = Math.max(0, Math.round(Number(rate?.window_seconds || 0)));
    const activeSessions = Math.max(0, Math.round(Number(rate?.active_sessions || 0)));
    const details = [
      `${t("tokens.tps")} ${formatTpsDisplay(tps)}`,
      windowSeconds > 0 ? formatDurationCompact(windowSeconds) : "",
      activeSessions > 0 ? countText(activeSessions, activeSessions, "stats.sessions.one", "stats.sessions.other") : "",
    ].filter(Boolean).join(" · ");
    return {
      text: `${t("tokens.tps")} ${formatTpsDisplay(tps)}`,
      title: details,
      status,
      visible: tps > 0,
    };
  }
  const titleKey = status === "stale"
    ? "liveRate.stale"
    : status === "unavailable"
      ? "liveRate.unavailable"
      : "liveRate.noData";
  return {
    text: `${t("tokens.tps")} —`,
    title: t(titleKey),
    status,
    visible: false,
  };
}

function renderLiveRateIntoLegend(node, rate = state.liveRate) {
  if (!node) return;
  const presentation = liveRatePresentation(rate);
  node.textContent = presentation.text;
  node.dataset.liveRateState = presentation.status;
  node.classList?.toggle?.("is-visible", presentation.visible);
  node.classList?.toggle?.("is-muted", presentation.text.includes("—"));
  node.setAttribute?.("aria-hidden", presentation.visible ? "false" : "true");
  if (presentation.visible && presentation.title) {
    node.setAttribute("title", presentation.title);
    node.setAttribute?.("aria-label", presentation.title);
  } else {
    node.removeAttribute?.("title");
    node.removeAttribute?.("aria-label");
  }
}

function updateLiveRateLegend() {
  renderLiveRateIntoLegend(document.querySelector('[data-region="live-rate"]'), state.liveRate);
}

function setLiveRateState(next) {
  state.liveRate = next;
  updateLiveRateLegend();
}

function scheduleLiveRatePoll(delay = LIVE_RATE_INTERVAL_MS) {
  if (!state.popoverVisible) return false;
  if (state.liveRateTimer) {
    window.clearTimeout(state.liveRateTimer);
    state.liveRateTimer = null;
  }
  const requestSeq = state.liveRateRequestSeq;
  state.liveRateTimer = window.setTimeout(() => {
    state.liveRateTimer = null;
    return pollLiveRate(requestSeq);
  }, Math.max(0, Number(delay || 0)));
  return true;
}

function stopLiveRatePolling() {
  state.liveRateRequestSeq += 1;
  state.liveRateInFlight = false;
  if (state.liveRateTimer) {
    window.clearTimeout(state.liveRateTimer);
    state.liveRateTimer = null;
  }
}

function startLiveRatePolling(delay = 0) {
  stopLiveRatePolling();
  state.liveRateAttempt = 0;
  state.liveRateRequestSeq += 1;
  scheduleLiveRatePoll(delay);
}

async function pollLiveRate(requestSeq = state.liveRateRequestSeq) {
  if (!state.popoverVisible || requestSeq !== state.liveRateRequestSeq || state.liveRateInFlight) return false;
  state.liveRateInFlight = true;
  let ok = false;
  let nextDelay = LIVE_RATE_INTERVAL_MS;
  try {
    const res = await fetchWithTimeout("./api/live-rate", { credentials: "same-origin" }, LIVE_RATE_TIMEOUT_MS);
    if (!res.ok) throw statusError("live-rate", res.status);
    const payload = await res.json();
    if (!state.popoverVisible || requestSeq !== state.liveRateRequestSeq) return false;
    setLiveRateState(parseLiveRatePayload(payload));
    state.liveRateAttempt = 0;
    ok = true;
  } catch (err) {
    if (!state.popoverVisible || requestSeq !== state.liveRateRequestSeq) return false;
    setLiveRateState({ state: "unavailable", tps: null });
    const attempt = Math.min(state.liveRateAttempt, LIVE_RATE_RETRY_DELAYS_MS.length - 1);
    nextDelay = LIVE_RATE_RETRY_DELAYS_MS[attempt];
    state.liveRateAttempt = Math.min(state.liveRateAttempt + 1, LIVE_RATE_RETRY_DELAYS_MS.length - 1);
    if (err && err.status) console.warn("live rate error", err.status);
    else console.warn("live rate error");
  } finally {
    state.liveRateInFlight = false;
    if (state.popoverVisible && requestSeq === state.liveRateRequestSeq) scheduleLiveRatePoll(nextDelay);
  }
  return ok;
}

function renderUsageSplit(stats) {
  const cacheTokens = Math.max(0, Number(stats?.cached_tokens || 0) + Number(stats?.cache_creation_tokens || 0));
  const totalTokens = Math.max(0, Number(stats?.tokens || 0));
  const fallbackTotal = Math.max(0, Number(stats?.input_tokens || 0) + Number(stats?.output_tokens || 0) + cacheTokens);
  const total = totalTokens > 0 ? totalTokens : fallbackTotal;
  const newTokens = Math.max(0, Number(stats?.new_tokens ?? (total - cacheTokens)));
  const cachePct = total > 0 ? (cacheTokens / total) * 100 : 0;
  const newPct = total > 0 ? Math.max(0, 100 - cachePct) : 0;
  return el("div", { class: "tokenscope-split" },
    el("div", { class: "tokenscope-split-track" },
      total > 0 ? el("span", { class: "tokenscope-split-cache", style: { width: `${cachePct}%`, "--ts-fill-delay": "70ms" } }) : null,
      total > 0 ? el("span", { class: "tokenscope-split-new", style: { width: `${newPct}%`, "--ts-fill-delay": "140ms" } }) : null,
    ),
    el("div", { class: "tokenscope-split-legend" },
      el("span", {}, el("i", { class: "dot cache" }), `${t("tokens.cached")} ${stats?.cache_total_display || stats?.cached_display || formatTokenDisplay(cacheTokens)}`),
      el("span", {}, el("i", { class: "dot new" }), `${t("tokens.new")} ${stats?.new_display || formatTokenDisplay(newTokens)}`),
      el("span", {}, t("tokens.cachedPercent", { percent: formatOneDecimalPercent(stats?.cache_percent ?? cachePct) })),
      (() => {
        const live = el("span", { class: "tokenscope-live-rate", dataset: { region: "live-rate" } });
        renderLiveRateIntoLegend(live, state.liveRate);
        return live;
      })(),
    ),
  );
}

function formatShortWeekday(date, fallback = "") {
  try {
    return new Intl.DateTimeFormat(localeId(), { weekday: "short" }).format(date);
  } catch (_) {
    return fallback;
  }
}

function formatShortMonth(date) {
  try {
    return new Intl.DateTimeFormat(localeId(), { month: "short" }).format(date);
  } catch (_) {
    return date.toLocaleString("en-US", { month: "short" });
  }
}

function formatDurationCompact(seconds) {
  const n = Math.max(0, Math.round(Number(seconds || 0)));
  if (!Number.isFinite(n) || n <= 0) return "";
  if (n < 60) return `${n}s`;
  const minutes = Math.floor(n / 60);
  const remainingSeconds = n % 60;
  if (minutes < 60) return remainingSeconds ? `${minutes}m ${remainingSeconds}s` : `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  const remainingMinutes = minutes % 60;
  return remainingMinutes ? `${hours}h ${remainingMinutes}m` : `${hours}h`;
}

function trendPointDateText(point) {
  const raw = point?.hour_start ?? point?.bucket_start ?? point?.hour ?? point?.datetime ?? point?.timestamp ?? point?.time ?? point?.date;
  return String(raw || "").trim();
}

function parseTrendPointDate(point) {
  const text = trendPointDateText(point);
  if (!text) return null;
  let date = null;
  if (/^\d{4}-\d{2}-\d{2}$/.test(text)) date = new Date(`${text}T00:00:00`);
  else if (/^\d{4}-\d{2}-\d{2}[T ][0-2]\d(:\d{2})?/.test(text)) date = new Date(text.replace(" ", "T"));
  else date = new Date(text);
  return date && !Number.isNaN(date.getTime()) ? date : null;
}

function trendWallClockParts(text) {
  const value = String(text || "").trim();
  const dateOnly = value.match(/^(\d{4})-(\d{2})-(\d{2})$/);
  if (dateOnly) {
    return {
      dayKey: `${dateOnly[1]}-${dateOnly[2]}-${dateOnly[3]}`,
      year: Number(dateOnly[1]),
      month: Number(dateOnly[2]),
      day: Number(dateOnly[3]),
      hour: null,
      minute: 0,
      hasTime: false,
      useWallClock: true,
    };
  }
  const timed = value.match(/^(\d{4})-(\d{2})-(\d{2})[T ]([01]\d|2[0-3])(?::(\d{2}))?/);
  if (!timed) return null;
  return {
    dayKey: `${timed[1]}-${timed[2]}-${timed[3]}`,
    year: Number(timed[1]),
    month: Number(timed[2]),
    day: Number(timed[3]),
    hour: Number(timed[4]),
    minute: Number(timed[5] || 0),
    hasTime: true,
    useWallClock: !/[zZ]\s*$/.test(value),
  };
}

function trendWallClockDate(text, date) {
  const parts = trendWallClockParts(text);
  if (!parts || parts.useWallClock === false) return date;
  return new Date(parts.year, parts.month - 1, parts.day, parts.hour || 0, parts.minute || 0);
}

function trendDayKeyForText(text, date) {
  const parts = trendWallClockParts(text);
  if (parts?.useWallClock === false && date) return trendDayKey(date);
  if (parts?.dayKey) return parts.dayKey;
  return date ? trendDayKey(date) : "";
}

function trendHourForText(text, date) {
  const parts = trendWallClockParts(text);
  if (Number.isInteger(parts?.hour) && parts.useWallClock !== false) return parts.hour;
  return date ? date.getHours() : -1;
}

function trendPointTokens(point) {
  const explicit = Number(point?.tokens);
  if (Number.isFinite(explicit) && explicit > 0) return explicit;
  return Math.max(0,
    Number(point?.input_tokens || point?.input || 0)
    + trendPointCacheTokens(point)
    + trendPointOutputTokens(point),
  );
}

function trendPointCacheTokens(point) {
  const explicit = Number(point?.cache_tokens);
  if (Number.isFinite(explicit) && explicit > 0) return explicit;
  return Math.max(0,
    Number(point?.cached_tokens || point?.cached_input_tokens || point?.cache || 0)
    + Number(point?.cache_creation_tokens || point?.cache_creation_input_tokens || 0),
  );
}

function trendPointOutputTokens(point) {
  return Math.max(0,
    Number(point?.output_tokens || point?.output || 0)
    + Number(point?.reasoning_output_tokens || 0),
  );
}

function trendPointParts(point) {
  const cache = trendPointCacheTokens(point);
  const output = trendPointOutputTokens(point);
  const total = trendPointTokens(point);
  const input = Math.max(0, Number(point?.input_tokens || point?.input || 0) || (total - cache - output));
  return { input, cache, output, total };
}

function trendDayKey(date) {
  return formatHeatmapDateKey(date);
}

function trendMonthKey(date) {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}`;
}

function trendQuarterKey(date) {
  return `${date.getFullYear()}-Q${Math.floor(date.getMonth() / 3) + 1}`;
}

function trendYearKey(date, groupYears = 1) {
  const startYear = Math.floor(date.getFullYear() / groupYears) * groupYears;
  return groupYears <= 1 ? String(startYear) : `${startYear}-${startYear + groupYears - 1}`;
}

function trendBucketTitle(bucket) {
  if (bucket.full) return bucket.full;
  if (bucket.date) return bucket.date;
  if (bucket.month) return bucket.month;
  return bucket.label || "";
}

function makeTrendBucket(label, key, full, date = null, month = "") {
  return {
    label,
    key,
    full,
    date,
    month,
    input: 0,
    cache: 0,
    output: 0,
    tokens: 0,
    cost_usd: 0,
    messages: 0,
    sessions: 0,
    token_display: "0",
  };
}

function trendPointMetric(point, keys) {
  for (const key of keys) {
    const value = Number(point?.[key]);
    if (Number.isFinite(value)) return Math.max(0, value);
  }
  return 0;
}

function addPointToBucket(bucket, point) {
  if (!bucket) return;
  const parts = trendPointParts(point);
  bucket.input += parts.input;
  bucket.cache += parts.cache;
  bucket.output += parts.output;
  bucket.tokens += parts.total;
  bucket.cost_usd += trendPointMetric(point, ["cost_usd", "cost"]);
  bucket.messages += trendPointMetric(point, ["messages", "requests", "message_count"]);
  bucket.sessions += trendPointMetric(point, ["sessions", "session_count"]);
  bucket.token_display = formatTokenDisplay(bucket.tokens);
}

function trendPointHourKey(point) {
  const text = trendPointDateText(point);
  const date = parseTrendPointDate(point);
  if (!date) return "";
  const parts = trendWallClockParts(text);
  if (parts && !parts.hasTime) return "";
  const dayKey = trendDayKeyForText(text, date);
  const hour = trendHourForText(text, date);
  if (!dayKey || hour < 0 || hour > 23) return "";
  return `${dayKey}T${String(hour).padStart(2, "0")}`;
}

function localDayTrendCandidates(snapshot, report) {
  return [
    report?.local_daily,
    report?.local_hourly,
    report?.local_hours,
    report?.local_trend,
    report?.local?.daily,
    report?.local?.hours,
    report?.local_usage?.daily,
    report?.local_usage?.hours,
    snapshot?.analytics?.local_daily,
    snapshot?.analytics?.local_hourly,
    snapshot?.analytics?.local_hours,
    snapshot?.analytics?.local_usage?.daily,
    snapshot?.analytics?.local_usage?.hours,
    snapshot?.local_usage?.daily,
    snapshot?.local_usage?.hours,
  ].filter((items) => Array.isArray(items) && items.length > 0);
}

function mergeDayTrendSources(serverPoints = [], localPointGroups = []) {
  const server = Array.isArray(serverPoints) ? serverPoints : [];
  const local = localPointGroups.flat().filter(Boolean);
  if (!local.length) return server;
  if (!server.length) return local;

  const byHour = new Map();
  const merged = [];
  for (const point of local) {
    const key = trendPointHourKey(point);
    if (!key || byHour.has(key)) continue;
    byHour.set(key, merged.length);
    merged.push(point);
  }
  for (const point of server) {
    const key = trendPointHourKey(point);
    if (!key) {
      merged.push(point);
      continue;
    }
    const index = byHour.get(key);
    if (index === undefined) {
      byHour.set(key, merged.length);
      merged.push(point);
    } else {
      merged[index] = point;
    }
  }
  return merged;
}

function analyticsTrendSource(snapshot, period) {
  const report = dashboardReport(snapshot, period);
  if (period === "day") {
    return mergeDayTrendSources(report?.daily, localDayTrendCandidates(snapshot, report));
  }
  if (Array.isArray(report?.daily) && report.daily.length) return report.daily;
  if (!dashboardHasExplicitPeriods(snapshot) && period === "all" && Array.isArray(snapshot?.heatmap?.days)) return snapshot.heatmap.days;
  return [];
}

function buildDayTrendBuckets(points, now, nowText = "") {
  const displayNow = trendWallClockDate(nowText, now);
  const dayKey = trendDayKeyForText(nowText, displayNow) || trendDayKey(displayNow);
  const buckets = Array.from({ length: 24 }, (_, hour) => makeTrendBucket(
    [4, 8, 12, 16, 20].includes(hour) ? String(hour).padStart(2, "0") : "",
    `${dayKey}T${String(hour).padStart(2, "0")}`,
    `${dayKey} ${String(hour).padStart(2, "0")}:00`,
    new Date(displayNow.getFullYear(), displayNow.getMonth(), displayNow.getDate(), hour),
  ));
  const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
  const candidates = (points || []).map((point) => ({
    point,
    date: parseTrendPointDate(point),
    text: trendPointDateText(point),
  })).filter(({ date, text }) => {
    if (!date || trendWallClockDate(text, date) > displayNow) return false;
    return trendDayKeyForText(text, date) === dayKey;
  });
  const timedCandidates = candidates.filter(({ text }) => trendWallClockParts(text)?.hasTime !== false);
  for (const { point, date, text } of timedCandidates) {
    const hour = trendHourForText(text, date);
    const bucket = byKey.get(`${dayKey}T${String(hour).padStart(2, "0")}`);
    addPointToBucket(bucket, point);
  }
  return { className: "is-day", buckets };
}

function buildWeekTrendBuckets(points, now, nowText = "") {
  return buildRollingDayTrendBuckets(points, now, nowText, 7, "is-week is-week-rolling", (date) => (
    formatShortWeekday(date, ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"][date.getDay()] || "")
  ));
}

function localDayOrdinal(date) {
  return Math.floor(Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()) / 86400000);
}

function parsedTrendDayItems(points, displayNow) {
  return (points || [])
    .map((point) => {
      const parsedDate = parseTrendPointDate(point);
      return { point, date: trendWallClockDate(trendPointDateText(point), parsedDate) };
    })
    .filter((item) => item.date && item.date <= displayNow)
    .sort((a, b) => a.date - b.date);
}

function buildRollingDayTrendBuckets(points, now, nowText, dayCount, className, labelForDate, alwaysLabelDate = null) {
  const displayNow = trendWallClockDate(nowText, now);
  const total = Math.max(1, Math.floor(Number(dayCount) || 1));
  const end = new Date(displayNow.getFullYear(), displayNow.getMonth(), displayNow.getDate());
  const start = new Date(end.getFullYear(), end.getMonth(), end.getDate() - total + 1);
  const labelIndexes = adaptiveTrendLabelIndexes(total, total <= 7 ? total : 7);
  const buckets = Array.from({ length: total }, (_, index) => {
    const date = new Date(start.getFullYear(), start.getMonth(), start.getDate() + index);
    const key = trendDayKey(date);
    const shouldLabel = labelIndexes.has(index) || Boolean(alwaysLabelDate?.(date, index, total));
    const label = shouldLabel ? labelForDate(date, index, total) : "";
    return makeTrendBucket(label, key, key, date);
  });
  const startOrdinal = localDayOrdinal(start);
  const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
  for (const item of parsedTrendDayItems(points, displayNow)) {
    const offset = localDayOrdinal(item.date) - startOrdinal;
    if (offset < 0 || offset >= total) continue;
    addPointToBucket(byKey.get(trendDayKey(item.date)), item.point);
  }
  return { className, buckets };
}

function buildMonthTrendBuckets(points, now, nowText = "") {
  const displayNow = trendWallClockDate(nowText, now);
  const start = new Date(displayNow.getFullYear(), displayNow.getMonth(), displayNow.getDate() - 29);
  const crossesMonth = start.getMonth() !== displayNow.getMonth() || start.getFullYear() !== displayNow.getFullYear();
  return buildRollingDayTrendBuckets(points, now, nowText, 30, "is-month is-month-rolling", (date, index, total) => {
    if (crossesMonth && (index === 0 || index === total - 1 || date.getDate() === 1)) return formatTrendMonthDay(date);
    return String(date.getDate());
  }, (date) => crossesMonth && date.getDate() === 1);
}

function monthSpanInclusive(first, last) {
  return (last.getFullYear() - first.getFullYear()) * 12 + (last.getMonth() - first.getMonth()) + 1;
}

function adaptiveTrendLabelIndexes(count, maxLabels = 7) {
  const total = Math.max(0, Math.floor(Number(count) || 0));
  const limit = Math.max(1, Math.floor(Number(maxLabels) || 1));
  if (total <= 0) return new Set();
  if (total <= limit) return new Set(Array.from({ length: total }, (_, index) => index));
  if (limit === 1) return new Set([0]);

  const last = total - 1;
  const minimumStep = last / (limit - 1);
  const niceSteps = [1, 2, 3, 4, 6, 8, 12, 16, 24, 36, 48, 60, 72, 96, 120];
  const step = niceSteps.find((candidate) => candidate >= minimumStep) || Math.ceil(minimumStep);
  const indexes = new Set([0, last]);
  for (let index = step; index < last; index += step) indexes.add(index);
  return indexes;
}

function formatTrendMonthDay(date) {
  try {
    return new Intl.DateTimeFormat(localeId(), { month: "short", day: "numeric" }).format(date);
  } catch (_) {
    return `${formatShortMonth(date)} ${date.getDate()}`;
  }
}

function formatTrendMonthAxisLabel(date, includeYear = false) {
  if (!includeYear) return formatShortMonth(date);
  try {
    return new Intl.DateTimeFormat(localeId(), { month: "short", year: "2-digit" }).format(date);
  } catch (_) {
    return `${formatShortMonth(date)} ${String(date.getFullYear()).slice(-2)}`;
  }
}

function buildAllTrendBuckets(points, now, nowText = "") {
  const displayNow = trendWallClockDate(nowText, now);
  const parsed = (points || [])
    .map((point) => {
      const parsedDate = parseTrendPointDate(point);
      return { point, date: trendWallClockDate(trendPointDateText(point), parsedDate) };
    })
    .filter((item) => item.date && item.date <= displayNow)
    .sort((a, b) => a.date - b.date);
  if (!parsed.length) return { className: "is-all", buckets: [] };
  const first = parsed[0].date;
  const last = new Date(displayNow.getFullYear(), displayNow.getMonth(), displayNow.getDate());
  const spanDays = Math.max(1, localDayOrdinal(last) - localDayOrdinal(first) + 1);
  if (spanDays <= 62) {
    const buckets = [];
    const cursor = new Date(first.getFullYear(), first.getMonth(), first.getDate());
    const limit = new Date(last.getFullYear(), last.getMonth(), last.getDate());
    while (cursor <= limit) {
      const key = trendDayKey(cursor);
      buckets.push(makeTrendBucket("", key, key, new Date(cursor)));
      cursor.setDate(cursor.getDate() + 1);
    }
    const labelIndexes = adaptiveTrendLabelIndexes(buckets.length);
    buckets.forEach((bucket, index) => {
      if (labelIndexes.has(index)) bucket.label = formatTrendMonthDay(bucket.date);
    });
    const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
    for (const item of parsed) addPointToBucket(byKey.get(trendDayKey(item.date)), item.point);
    return { className: "is-all is-all-days", buckets };
  }

  const monthSpan = monthSpanInclusive(first, last);
  if (monthSpan <= 48) {
    const buckets = [];
    const cursor = new Date(first.getFullYear(), first.getMonth(), 1);
    const limit = new Date(last.getFullYear(), last.getMonth(), 1);
    while (cursor <= limit) {
      const key = trendMonthKey(cursor);
      const title = `${formatShortMonth(cursor)} ${cursor.getFullYear()}`;
      buckets.push(makeTrendBucket("", key, title, new Date(cursor), key));
      cursor.setMonth(cursor.getMonth() + 1);
    }
    const labelIndexes = adaptiveTrendLabelIndexes(buckets.length);
    const includeYear = monthSpan > 12;
    buckets.forEach((bucket, index) => {
      if (labelIndexes.has(index)) bucket.label = formatTrendMonthAxisLabel(bucket.date, includeYear);
    });
    const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
    for (const item of parsed) addPointToBucket(byKey.get(trendMonthKey(item.date)), item.point);
    return { className: "is-all is-all-months", buckets };
  }

  if (monthSpan <= 144) {
    const buckets = [];
    const cursor = new Date(first.getFullYear(), Math.floor(first.getMonth() / 3) * 3, 1);
    const limit = new Date(last.getFullYear(), Math.floor(last.getMonth() / 3) * 3, 1);
    while (cursor <= limit) {
      const key = trendQuarterKey(cursor);
      const end = new Date(cursor.getFullYear(), cursor.getMonth() + 2, 1);
      const title = `${formatShortMonth(cursor)} ${cursor.getFullYear()} - ${formatShortMonth(end)} ${end.getFullYear()}`;
      buckets.push(makeTrendBucket("", key, title, new Date(cursor), key));
      cursor.setMonth(cursor.getMonth() + 3);
    }
    const labelIndexes = adaptiveTrendLabelIndexes(buckets.length);
    let previousLabel = "";
    buckets.forEach((bucket, index) => {
      if (!labelIndexes.has(index)) return;
      const year = String(bucket.date.getFullYear());
      const quarter = Math.floor(bucket.date.getMonth() / 3) + 1;
      bucket.label = buckets.length <= 8 || year === previousLabel ? `Q${quarter}` : year;
      previousLabel = bucket.label;
    });
    const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
    for (const item of parsed) addPointToBucket(byKey.get(trendQuarterKey(item.date)), item.point);
    return { className: "is-all is-all-quarters", buckets };
  }

  const firstYear = first.getFullYear();
  const lastYear = last.getFullYear();
  const yearSpan = Math.max(1, lastYear - firstYear + 1);
  const groupYears = Math.max(1, Math.ceil(yearSpan / 48));
  const buckets = [];
  const startYear = Math.floor(firstYear / groupYears) * groupYears;
  const endYear = Math.floor(lastYear / groupYears) * groupYears;
  const bucketCount = Math.floor((endYear - startYear) / groupYears) + 1;
  const labelIndexes = adaptiveTrendLabelIndexes(bucketCount);
  for (let year = startYear; year <= endYear; year += groupYears) {
    const index = Math.floor((year - startYear) / groupYears);
    const key = groupYears <= 1 ? String(year) : `${year}-${year + groupYears - 1}`;
    const full = groupYears <= 1 ? String(year) : `${year}-${year + groupYears - 1}`;
    const label = labelIndexes.has(index) ? String(year) : "";
    buckets.push(makeTrendBucket(label, key, full, new Date(year, 0, 1), key));
  }
  const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
  for (const item of parsed) addPointToBucket(byKey.get(trendYearKey(item.date, groupYears)), item.point);
  return { className: `is-all is-all-years${groupYears > 1 ? " is-all-year-groups" : ""}`, buckets };
}

function buildTrendBuckets(snapshot, period = currentDashboardPeriod()) {
  const generatedText = snapshot?.generated_at || "";
  const generated = generatedText ? new Date(generatedText) : new Date();
  const now = Number.isNaN(generated.getTime()) ? new Date() : generated;
  const points = analyticsTrendSource(snapshot, period);
  if (period === "day") return buildDayTrendBuckets(points, now, generatedText);
  if (period === "month") return buildMonthTrendBuckets(points, now, generatedText);
  if (period === "all") return buildAllTrendBuckets(points, now, generatedText);
  return buildWeekTrendBuckets(points, now, generatedText);
}

function periodAxisLabels(snapshot, period = currentDashboardPeriod()) {
  return buildTrendBuckets(snapshot, period).buckets.map((bucket) => bucket.label || "");
}

function renderMiniBars(snapshot) {
  const period = currentDashboardPeriod();
  const { className, buckets } = buildTrendBuckets(snapshot, period);
  const max = Math.max(1, ...buckets.map((bucket) => Number(bucket.tokens || 0)));
  const peak = buckets.find(bucket => Number(bucket.tokens) === max);
  const columns = buckets.map((bucket, index) => {
    const value = Number(bucket?.tokens || 0);
    const height = value > 0 ? Math.min(100, Math.max(0, Number(((value / max) * 100).toFixed(3)))) : 0;
    const outputPct = value > 0 ? Math.max(0, Math.min(100, Math.round((Number(bucket.output || 0) / value) * 100))) : 0;
    const cacheTokens = Math.max(0, Number(bucket.cache || 0));
    const newTokens = Math.max(0, value - cacheTokens);
    const bucketLabel = trendBucketTitle(bucket);
    const bucketTokens = bucket?.token_display || formatTokenDisplay(value);
    const column = el("div", {
      class: `tokenscope-bar-column${value > 0 ? " has-value" : ""}`,
      title: [bucketLabel, bucketTokens].filter(Boolean).join(" · ") || "0",
      dataset: {
        bucketKey: bucket.key,
        label: bucketLabel,
        tokens: bucketTokens,
        cached: formatTokenDisplay(cacheTokens),
        new: formatTokenDisplay(newTokens),
      },
      style: { "--ts-bar-delay": `${Math.min(360, index * 28)}ms` },
    },
      el("span", {
        class: `tokenscope-bar${value > 0 ? "" : " is-empty"}`,
        style: {
          height: `${height}%`,
        },
      },
        el("span", { class: "tokenscope-bar-output", style: { height: `${outputPct}%` } }),
      ),
    );
    if (value > 0) {
      column.addEventListener("mouseenter", () => showMiniBarTooltip(column));
      column.addEventListener("mouseleave", () => hideMiniBarTooltip());
      column.addEventListener("focus", () => showMiniBarTooltip(column));
      column.addEventListener("blur", () => hideMiniBarTooltip());
      column.setAttribute("tabindex", "0");
    }
    return column;
  });
  const labels = buckets.map((bucket) => el("span", { class: "tokenscope-bar-label" }, bucket.label));
  return el("div", { class: `tokenscope-bars ${className}`, style: { "--bar-count": String(Math.max(1, buckets.length)) } },
    el("div", { class: "trend-caption" },
      el("span", { class: "tokenscope-section-title" }, t("dashboard.trend")),
      peak ? el("span", {}, [t("dashboard.peak"), trendBucketTitle(peak), formatTokenDisplay(max)].join(" · ")) : null,
    ),
    el("div", { class: "tokenscope-bars-plot" },
      el("div", { class: "tokenscope-chart-grid", "aria-hidden": "true" },
        [20, 40, 60, 80].map((position) => el("span", { style: { bottom: `${position}%` } })),
      ),
      el("div", { class: "tokenscope-bars-columns" }, columns),
    ),
    el("div", { class: "tokenscope-bar-labels", "aria-hidden": "true" }, labels),
  );
}

function ensureMiniBarTooltip() {
  let tooltip = document.querySelector('[data-region="tokenscope-bar-tooltip"]');
  if (tooltip) return tooltip;
  tooltip = el("div", {
    class: "tokenscope-bar-tooltip hidden",
    role: "tooltip",
    dataset: { region: "tokenscope-bar-tooltip" },
  });
  document.body.appendChild(tooltip);
  return tooltip;
}

function hideMiniBarTooltip() {
  const tooltip = document.querySelector('[data-region="tokenscope-bar-tooltip"]');
  tooltip?.classList.add("hidden");
  document.querySelector(".tokenscope-bars")?.classList.remove("is-hovering");
  document.querySelectorAll(".tokenscope-bar-column.is-active").forEach((node) => node.classList.remove("is-active"));
}

function showMiniBarTooltip(column) {
  if (!column || !column.classList?.contains("has-value")) return;
  const tooltip = ensureMiniBarTooltip();
  tooltip.innerHTML = "";
  tooltip.appendChild(el("strong", {}, column.dataset.label || ""));
  tooltip.appendChild(el("span", {}, `${column.dataset.tokens || "0"} · ${t("tokens.cached")} ${column.dataset.cached || "0"} · ${t("tokens.new")} ${column.dataset.new || "0"}`));
  tooltip.classList.remove("hidden");
  column.closest(".tokenscope-bars")?.classList.add("is-hovering");
  column.classList.add("is-active");

  const columnRect = column.getBoundingClientRect();
  const bar = column.querySelector?.(".tokenscope-bar:not(.is-empty)");
  const barRect = bar?.getBoundingClientRect?.() || columnRect;
  const tooltipRect = tooltip.getBoundingClientRect();
  const panelRect = document.querySelector(".menubar-panel")?.getBoundingClientRect();
  const minX = (panelRect?.left ?? 0) + 8;
  const maxX = Math.max(minX, (panelRect?.right ?? window.innerWidth) - tooltipRect.width - 8);
  const idealX = barRect.left + (barRect.width / 2) - (tooltipRect.width / 2);
  const x = Math.min(maxX, Math.max(minX, idealX));
  const top = Math.max((panelRect?.top ?? 0) + 8, barRect.top - tooltipRect.height - 8);
  tooltip.style.left = `${x}px`;
  tooltip.style.top = `${top}px`;
}

function breakdownSectionKey(sectionId, mode = "tokens") {
  const raw = String(sectionId || "section").trim().toLowerCase();
  const asciiSlug = raw.replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
  const stableId = asciiSlug || `u-${Array.from(raw).map((char) => char.codePointAt(0).toString(36)).join("-")}`;
  return `${currentDashboardPeriod()}:${stableId}:${mode}`;
}

function parsedCompactCount(value) {
  const direct = Number(value);
  if (Number.isFinite(direct) && direct > 0) return direct;
  const text = String(value ?? "").replace(/,/g, "").trim();
  const match = text.match(/^(-?\d+(?:\.\d+)?)\s*([KMB])?$/i);
  if (!match) return 0;
  const multiplier = { K: 1_000, M: 1_000_000, B: 1_000_000_000 }[String(match[2] || "").toUpperCase()] || 1;
  const parsed = Number(match[1]) * multiplier;
  return Number.isFinite(parsed) && parsed > 0 ? parsed : 0;
}

function breakdownCountValue(item) {
  const count = parsedCompactCount(item?.count);
  if (count > 0) return count;
  const displayCount = parsedCompactCount(item?.count_display);
  if (displayCount > 0) return displayCount;
  return 0;
}

function breakdownTokenValue(item) {
  const tokens = Number(item?.tokens);
  if (Number.isFinite(tokens) && tokens > 0) return tokens;
  return parsedCompactCount(item?.token_display);
}

function breakdownTotalCount(items = []) {
  return items.reduce((sum, item) => sum + breakdownCountValue(item), 0);
}

function disclosureRowAnimationTiming(index, total, limit = 5) {
  const rowCount = Math.max(1, Math.floor(Number(total) || 1));
  const overflowCount = Math.max(0, rowCount - Math.max(0, Math.floor(Number(limit) || 0)));
  const cascadeBudget = overflowCount > 40 ? 160 : overflowCount > 20 ? 210 : overflowCount > 10 ? 300 : 420;
  const step = rowCount > 1 ? Math.min(42, cascadeBudget / (rowCount - 1)) : 0;
  const rowDuration = overflowCount > 40 ? 260 : overflowCount > 20 ? 310 : overflowCount > 10 ? 380 : 480;
  const fillDuration = overflowCount > 40 ? 360 : overflowCount > 20 ? 430 : overflowCount > 10 ? 520 : 620;
  const rowDelay = Math.round(Math.max(0, index) * step);
  return {
    rowDelay,
    rowDuration,
    fillDelay: 90 + rowDelay,
    fillDuration,
  };
}

function disclosureExitAnimationTiming(count) {
  const rowCount = Math.max(1, Math.floor(Number(count) || 1));
  const duration = rowCount > 40 ? 150 : rowCount > 20 ? 165 : 190;
  const cascadeBudget = rowCount > 40 ? 150 : rowCount > 20 ? 190 : 240;
  const step = rowCount > 1 ? Math.min(14, cascadeBudget / (rowCount - 1)) : 0;
  return { duration, step };
}

function renderBreakdownRows(items = [], limit = 5, mode = "tokens", sectionKey = "", emptyText = t("breakdown.noData")) {
  const expanded = Boolean(sectionKey && state.expandedBreakdowns.has(sectionKey));
  const rows = items.slice(0, expanded ? items.length : limit);
  if (!rows.length) return el("div", { class: "tokenscope-empty-row" }, emptyText);
  const showShare = mode !== "count";
  const displayShares = showShare ? apportionedWholePercentShares(items) : relativeCountBarShares(items);
  const barShares = showShare ? relativeTokenBarShares(items) : displayShares;
  const nodes = rows.map((item, index) => {
    const share = displayShares[index] || 0;
    const barShare = barShares[index] || 0;
    const value = mode === "count"
      ? (item.count_display || item.count || "—")
      : (item.token_display || item.cost_display || item.count_display || "—");
    const timing = disclosureRowAnimationTiming(index, rows.length, limit);
    return el("div", {
      class: `tokenscope-breakdown-row${showShare ? "" : " is-count-mode"}`,
      style: {
        "--ts-row-delay": `${timing.rowDelay}ms`,
        "--ts-row-duration": `${timing.rowDuration}ms`,
      },
    },
      el("span", { class: "tokenscope-row-dot", style: { "--dot-index": String(index) } }),
      el("span", { class: "tokenscope-row-name", title: item.tooltip || item.name || item.display_name || "" }, item.display_name || item.name || "—"),
      el("span", { class: "tokenscope-row-bar" }, el("i", {
        style: {
          width: `${barShare}%`,
          "--ts-fill-delay": `${timing.fillDelay}ms`,
          "--ts-fill-duration": `${timing.fillDuration}ms`,
        },
      })),
      el("span", { class: "tokenscope-row-value" }, value),
      showShare ? el("strong", { class: "tokenscope-row-share" }, formatShare(share)) : null,
    );
  });
  const more = items.length - rows.length;
  if (more > 0 && sectionKey) {
    nodes.push(el("button", {
      type: "button",
      class: "tokenscope-breakdown-toggle",
      "aria-expanded": "false",
      dataset: { action: "breakdown-toggle", breakdownKey: sectionKey, value: "expand" },
    }, t("breakdown.more", { count: more })));
  } else if (expanded && items.length > limit && sectionKey) {
    nodes.push(el("button", {
      type: "button",
      class: "tokenscope-breakdown-toggle",
      "aria-expanded": "true",
      dataset: { action: "breakdown-toggle", breakdownKey: sectionKey, value: "collapse" },
    }, t("breakdown.showLess")));
  }
  return nodes;
}

function renderBreakdownSection(title, items, mode = "tokens", meta = "", emptyText = t("breakdown.noData"), options = {}) {
  const sectionKey = options.expandable === false ? "" : breakdownSectionKey(options.sectionId || title, mode);
  const sectionId = options.sectionId || "";
  return el("section", {
    class: "tokenscope-section",
    dataset: sectionKey
      ? { breakdownSectionKey: sectionKey, breakdownSectionId: sectionId }
      : (sectionId ? { breakdownSectionId: sectionId } : {}),
  },
    el("div", { class: "tokenscope-section-head" },
      el("div", { class: "tokenscope-section-title" }, title),
      meta ? el("span", { class: "tokenscope-section-meta" }, meta) : null,
    ),
    el("div", { class: "tokenscope-breakdown-list" }, renderBreakdownRows(items, 5, mode, sectionKey, emptyText)),
  );
}

function hasCountValues(items = []) {
  return items.some((item) => breakdownCountValue(item) > 0);
}

function itemHasPricingData(item) {
  if (item?.priced === true) return true;
  if (item?.priced === false) return false;
  const tokens = Number(item?.tokens || 0);
  const cost = Number(item?.cost_usd || 0);
  return !(tokens > 0 && cost <= 0);
}

function unpricedModelItems(items = []) {
  return items.filter((item) => !itemHasPricingData(item) && Number(item?.tokens || 0) > 0);
}

const DONUT_PALETTE = [
  "var(--ts-series-1)",
  "var(--ts-series-2)",
  "var(--ts-series-3)",
  "var(--ts-series-4)",
  "var(--ts-series-5)",
];
const DONUT_OVERFLOW = "var(--ts-series-overflow)";
const COST_DONUT_TOP_LIMIT = 5;

function costDonutArcPath(cx, cy, rOut, rIn, startAngle, endAngle) {
  const large = endAngle - startAngle > Math.PI ? 1 : 0;
  const x0 = cx + rOut * Math.cos(startAngle);
  const y0 = cy + rOut * Math.sin(startAngle);
  const x1 = cx + rOut * Math.cos(endAngle);
  const y1 = cy + rOut * Math.sin(endAngle);
  const x2 = cx + rIn * Math.cos(endAngle);
  const y2 = cy + rIn * Math.sin(endAngle);
  const x3 = cx + rIn * Math.cos(startAngle);
  const y3 = cy + rIn * Math.sin(startAngle);
  return `M ${x0.toFixed(2)} ${y0.toFixed(2)} A ${rOut} ${rOut} 0 ${large} 1 ${x1.toFixed(2)} ${y1.toFixed(2)} L ${x2.toFixed(2)} ${y2.toFixed(2)} A ${rIn} ${rIn} 0 ${large} 0 ${x3.toFixed(2)} ${y3.toFixed(2)} Z`;
}

function nodesByDatasetKey(root, key) {
  const out = [];
  const visit = (node) => {
    if (!node) return;
    if (node.dataset && Object.prototype.hasOwnProperty.call(node.dataset, key)) out.push(node);
    for (const child of node.children || []) visit(child);
  };
  visit(root);
  return out;
}

function nodeHasClass(node, className) {
  if (node?.classList?.contains?.(className)) return true;
  return String(node?.className || "").split(/\s+/).includes(className);
}

function nodeByClass(root, className) {
  if (!root) return null;
  if (nodeHasClass(root, className)) return root;
  for (const child of root.children || []) {
    const found = nodeByClass(child, className);
    if (found) return found;
  }
  return null;
}

function replaceElementText(node, text) {
  if (!node) return;
  if (Array.isArray(node.children)) node.children.length = 0;
  node.textContent = String(text ?? "");
}

function setCostDonutHover(root, activeIndex, sourceNode = null) {
  if (!root) return;
  const active = Number(activeIndex);
  const hasActive = Number.isInteger(active) && active >= 0;
  const queried = Array.from(root.querySelectorAll?.("[data-cost-index]") || []);
  const nodes = queried.length ? queried : nodesByDatasetKey(root, "costIndex");
  const activeSource = sourceNode?.dataset?.costDisplay ? sourceNode : null;
  const activeNode = activeSource || (hasActive
    ? nodes.find((node) => Number(node.dataset?.costIndex) === active && node.dataset?.costDisplay)
    : null);
  const activeRole = activeNode?.dataset?.costRole || "";
  const activeKind = activeNode?.dataset?.costKind || "";
  const total = nodeByClass(root, "tokenscope-donut-total");
  if (total) {
    const nextDisplay = hasActive && activeNode?.dataset?.costDisplay
      ? activeNode.dataset.costDisplay
      : (total.dataset.totalDisplay || total.textContent);
    const nextExact = hasActive && activeNode?.dataset?.costExact
      ? activeNode.dataset.costExact
      : (total.dataset.totalExact || nextDisplay);
    replaceElementText(total, nextDisplay);
    total.style.color = hasActive && activeNode?.dataset?.costColor
      ? activeNode.dataset.costColor
      : "";
    total.style.fontSize = costDonutFontSize(nextDisplay, hasActive);
    total.setAttribute?.("title", nextExact);
    total.setAttribute?.("aria-label", nextExact);
  }
  for (const node of nodes) {
    const index = Number(node.dataset?.costIndex);
    const role = node.dataset?.costRole || "";
    const isRow = role === "row" || nodeHasClass(node, "tokenscope-cost-row");
    let isActive = hasActive && index === active;
    if (activeRole === "row" && isRow) {
      isActive = node === activeNode;
    } else if (activeRole === "wedge" && activeKind === "other" && isRow) {
      isActive = false;
    }
    node.classList?.toggle?.("is-dimmed", hasActive && !isActive);
    node.classList?.toggle?.("is-active", isActive);
    if (isRow) {
      node.style.color = isActive && node.dataset?.costColor ? node.dataset.costColor : "";
    }
  }
}

function costDonutFontSize(text, active = false, size = 104, thickness = 16) {
  const avail = (size - 2 - thickness * 2) * 0.98;
  const base = active ? 15 : 17;
  const width = String(text || "").length * 0.62;
  return `${Math.min(base, Math.max(10, avail / Math.max(1, width))).toFixed(1)}px`;
}

function renderCostDonut(items = [], options = {}) {
  const costModels = items
    .filter((item) => itemHasPricingData(item) && Number(item.cost_usd || 0) > 0)
    .slice()
    .sort((a, b) => Number(b.cost_usd || 0) - Number(a.cost_usd || 0))
    .map((item, index) => Object.assign({}, item, {
      costIndex: String(index < COST_DONUT_TOP_LIMIT ? index : COST_DONUT_TOP_LIMIT),
      color: index < COST_DONUT_TOP_LIMIT ? DONUT_PALETTE[index] : DONUT_OVERFLOW,
      costKind: index < COST_DONUT_TOP_LIMIT ? "model" : "other",
    }));
  const topCostModels = costModels.slice(0, COST_DONUT_TOP_LIMIT);
  const tailCostModels = costModels.slice(COST_DONUT_TOP_LIMIT);
  const otherCost = tailCostModels.reduce((sum, item) => sum + Number(item.cost_usd || 0), 0);
  const donutModels = tailCostModels.length
    ? topCostModels.concat([{
      name: "Other",
      display_name: "Other",
      cost_usd: otherCost,
      color: DONUT_OVERFLOW,
      costIndex: String(COST_DONUT_TOP_LIMIT),
      costKind: "other",
    }])
    : costModels;
  const sectionKey = breakdownSectionKey("cost-models", "cost");
  const expanded = state.expandedBreakdowns.has(sectionKey);
  const rows = costModels.slice(0, expanded ? costModels.length : COST_DONUT_TOP_LIMIT);
  const unpriced = unpricedModelItems(items);
  const total = costModels.reduce((sum, item) => sum + Number(item.cost_usd || 0), 0);
  const totalDisplay = total > 0 ? formatCurrency(total) : "—";
  const totalExact = total > 0 ? formatCurrencyExact(total) : "—";
  const size = 104;
  const thickness = 16;
  const cx = size / 2;
  const cy = size / 2;
  const rOut = (size - 2) / 2;
  const rIn = rOut - thickness;
  const svgNS = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(svgNS, "svg");
  svg.setAttribute("class", "tokenscope-donut-svg");
  svg.setAttribute("width", String(size));
  svg.setAttribute("height", String(size));
  svg.setAttribute("viewBox", `0 0 ${size} ${size}`);
  svg.setAttribute("aria-hidden", "true");
  if (donutModels.length === 1) {
    const circle = document.createElementNS(svgNS, "circle");
    circle.setAttribute("class", "tokenscope-donut-wedge");
    circle.setAttribute("cx", String(cx));
    circle.setAttribute("cy", String(cy));
    circle.setAttribute("r", String((rOut + rIn) / 2));
    circle.setAttribute("fill", "none");
    circle.setAttribute("stroke", donutModels[0].color);
    circle.setAttribute("stroke-width", String(thickness));
    circle.dataset.costIndex = donutModels[0].costIndex || "0";
    circle.dataset.costDisplay = formatCurrency(donutModels[0].cost_usd, donutModels[0].cost_display);
    circle.dataset.costExact = formatCurrencyExact(donutModels[0].cost_usd, donutModels[0].cost_display);
    circle.dataset.costColor = donutModels[0].color;
    circle.dataset.costKind = donutModels[0].costKind || "model";
    circle.dataset.costRole = "wedge";
    circle.style["--donut-hover-x"] = "0px";
    circle.style["--donut-hover-y"] = "-2.5px";
    svg.appendChild(circle);
  } else if (donutModels.length > 1) {
    let angle = -Math.PI / 2;
    donutModels.forEach((item) => {
      const frac = Number(item.cost_usd || 0) / total;
      const start = angle;
      const end = angle + frac * 2 * Math.PI;
      const mid = start + ((end - start) / 2);
      angle = end;
      const path = document.createElementNS(svgNS, "path");
      path.setAttribute("class", "tokenscope-donut-wedge");
      path.setAttribute("d", costDonutArcPath(cx, cy, rOut, rIn, start, end));
      path.setAttribute("fill", item.color);
      path.dataset.costIndex = item.costIndex;
      path.dataset.costDisplay = formatCurrency(item.cost_usd, item.cost_display);
      path.dataset.costExact = formatCurrencyExact(item.cost_usd, item.cost_display);
      path.dataset.costColor = item.color;
      path.dataset.costKind = item.costKind || "model";
      path.dataset.costRole = "wedge";
      path.style["--donut-hover-x"] = `${(Math.cos(mid) * 2.5).toFixed(2)}px`;
      path.style["--donut-hover-y"] = `${(Math.sin(mid) * 2.5).toFixed(2)}px`;
      svg.appendChild(path);
    });
  } else {
    const circle = document.createElementNS(svgNS, "circle");
    circle.setAttribute("class", "tokenscope-donut-empty-ring");
    circle.setAttribute("cx", String(cx));
    circle.setAttribute("cy", String(cy));
    circle.setAttribute("r", String((rOut + rIn) / 2));
    circle.setAttribute("fill", "none");
    circle.setAttribute("stroke-width", String(thickness));
    svg.appendChild(circle);
  }

  const section = el("section", {
    class: "tokenscope-section tokenscope-cost",
    dataset: { breakdownSectionKey: sectionKey, breakdownSectionId: "cost-models" },
  },
    el("div", { class: "tokenscope-section-title" }, t("breakdown.costByModel")),
    el("div", { class: "tokenscope-cost-grid" },
      el("div", { class: "tokenscope-donut" },
        svg,
        el("span", {
          class: "tokenscope-donut-total",
          title: totalExact,
          "aria-label": totalExact,
          dataset: { totalDisplay, totalExact },
          style: { "font-size": costDonutFontSize(totalDisplay) },
        }, totalDisplay),
      ),
      el("div", { class: "tokenscope-cost-list" },
        rows.length ? rows.map((item) => {
          const costDisplay = formatCurrency(item.cost_usd, item.cost_display);
          const costExact = formatCurrencyExact(item.cost_usd, item.cost_display);
          return el("div", {
            class: "tokenscope-cost-row",
            dataset: {
              costIndex: item.costIndex,
              costDisplay,
              costExact,
              costColor: item.color,
              costKind: item.costKind,
              costRole: "row",
            },
          },
            el("span", { class: "tokenscope-row-dot", style: { "background": item.color } }),
            el("span", { class: "tokenscope-row-name", title: item.display_name || item.name || "—" }, item.display_name || item.name || "—"),
            el("strong", { class: "tokenscope-animated-number", title: costExact, "aria-label": costExact }, costDisplay),
          );
        }) : el("div", { class: "tokenscope-cost-empty" }, "—"),
        costModels.length > rows.length ? el("button", {
          type: "button",
          class: "tokenscope-breakdown-toggle",
          "aria-expanded": "false",
          dataset: { action: "breakdown-toggle", breakdownKey: sectionKey, value: "expand" },
        }, t("breakdown.more", { count: costModels.length - rows.length })) : null,
        expanded && costModels.length > 5 ? el("button", {
          type: "button",
          class: "tokenscope-breakdown-toggle",
          "aria-expanded": "true",
          dataset: { action: "breakdown-toggle", breakdownKey: sectionKey, value: "collapse" },
        }, t("breakdown.showLess")) : null,
      ),
    ),
    unpriced.length ? el("div", { class: "tokenscope-unpriced-note" },
      countText(unpriced.length, unpriced.length, "cost.unpriced.one", "cost.unpriced.other"),
      " ",
      el("span", {}, unpriced.map((item) => item.display_name || item.name || "—").join(", ")),
    ) : null,
  );
  const wedges = nodesByDatasetKey(section, "costIndex").filter((node) => nodeHasClass(node, "tokenscope-donut-wedge"));
  wedges.forEach((node) => {
    node.addEventListener("mouseenter", () => setCostDonutHover(section, Number(node.dataset.costIndex)));
    node.addEventListener("mouseleave", () => setCostDonutHover(section, -1));
  });
  const costRows = nodesByDatasetKey(section, "costIndex").filter((node) => nodeHasClass(node, "tokenscope-cost-row"));
  costRows.forEach((node) => {
    node.addEventListener("mouseenter", () => setCostDonutHover(section, Number(node.dataset.costIndex), node));
    node.addEventListener("mouseleave", () => setCostDonutHover(section, -1));
  });
  return section;
}

function formatCurrency(value, fallbackDisplay = "") {
  return formatCurrencyCompact(value, fallbackDisplay);
}

function renderTokenDetails(stats = {}) {
  // Only show counts reported for this period. A missing reasoning breakdown
  // does not mean that the model used no reasoning tokens.
  const rows = [
    ["input", stats.input_tokens], ["output", stats.output_tokens],
    ["reasoning", stats.reasoning_tokens], ["prompts", stats.user_messages],
  ];
  return el("section", { class: "token-details" }, rows.map(([key, value]) => {
    const known = Number.isFinite(value) && (value > 0 || key === "input" || key === "output");
    const display = key === "prompts" ? formatCountDisplay : formatTokenDisplay;
    return el("div", {},
      el("span", {}, t("dashboard." + key)),
      el("strong", { title: known ? formatCountDisplay(value) : "" }, known ? display(value) : "—"),
    );
  }));
}

function renderMicroStats(snapshot) {
  const report = dashboardReport(snapshot);
  const stats = report?.stats || {};
  const trend = microStatTrendSeries(snapshot);
  const fallbackActivity = report ? snapshot?.activity : null;
  const requestUsesSessions = trend.requestMetric === "sessions";
  const requestCount = Number(requestUsesSessions
    ? (stats.sessions ?? fallbackActivity?.sessions)
    : (stats.messages ?? fallbackActivity?.messages));
  const requestValue = (requestUsesSessions
    ? (stats.session_display || fallbackActivity?.sessions_display)
    : (stats.message_display || fallbackActivity?.messages_display))
    || (Number.isFinite(requestCount) ? formatCountDisplay(requestCount) : "—");
  const requestExact = Number.isFinite(requestCount) ? formatCountDisplay(requestCount) : requestValue;
  const costDisplay = formatMiniCurrency(stats.cost_usd, stats.cost_display);
  const costExact = formatCurrencyExact(stats.cost_usd, stats.cost_display);
  return el("div", { class: "tokenscope-mini-grid" },
    el("div", { class: "tokenscope-mini-card", style: { "--ts-row-delay": "0ms" } },
      el("span", { class: "tokenscope-section-title" }, t(requestUsesSessions ? "dashboard.sessions" : "dashboard.messages")),
      el("div", { class: "tokenscope-mini-card-body" },
        el("div", { class: "tokenscope-mini-card-text" },
          el("strong", { class: "tokenscope-animated-number", title: requestExact, "aria-label": requestExact }, requestValue),
          el("small", {}, countText(
            stats.sessions ?? fallbackActivity?.sessions ?? 0,
            stats.session_display || fallbackActivity?.sessions_display || "0",
            "stats.sessions.one",
            "stats.sessions.other",
          )),
        ),
        renderSparkline(trend.requests, "requests", trend.requestSource),
      ),
    ),
    el("div", { class: "tokenscope-mini-card is-cost", style: { "--ts-row-delay": "70ms" } },
      el("span", { class: "tokenscope-section-title" }, t("stats.costTrend")),
      el("div", { class: "tokenscope-mini-card-body" },
        el("div", { class: "tokenscope-mini-card-text" },
          el("strong", { class: "tokenscope-animated-number", title: costExact, "aria-label": costExact }, costDisplay),
          el("small", {}, currentDashboardPeriod() === "all" ? t("stats.allTime") : dashboardPeriodLabel({ value: currentDashboardPeriod(), label: currentDashboardPeriod() })),
        ),
        renderSparkline(trend.cost, "cost", "cost"),
      ),
    ),
  );
}

function proportionalSeries(total, weights) {
  const safeTotal = Number(total || 0);
  const safeWeights = weights.map((value) => Math.max(0, Number(value || 0)));
  const weightTotal = safeWeights.reduce((sum, value) => sum + value, 0);
  if (!(safeTotal > 0) || !(weightTotal > 0)) return safeWeights.map(() => 0);
  return safeWeights.map((value) => (safeTotal * value) / weightTotal);
}

function dayAggregateTrendWeights(snapshot, report, bucketCount) {
  if (currentDashboardPeriod() !== "day" || !bucketCount) return [];
  const generatedText = snapshot?.generated_at || "";
  const generated = generatedText ? new Date(generatedText) : new Date();
  const now = Number.isNaN(generated.getTime()) ? new Date() : generated;
  const displayNow = trendWallClockDate(generatedText, now);
  const dayKey = trendDayKeyForText(generatedText, displayNow) || trendDayKey(displayNow);
  const aggregatePoints = (Array.isArray(report?.daily) ? report.daily : [])
    .map((point) => ({ point, date: parseTrendPointDate(point), text: trendPointDateText(point) }))
    .filter(({ date, text }) => date && text && /^\d{4}-\d{2}-\d{2}$/.test(text) && trendDayKeyForText(text, date) === dayKey);
  const total = aggregatePoints.reduce((sum, { point }) => sum + Number(point?.tokens || 0), 0);
  if (!(total > 0)) return [];
  const weights = Array.from({ length: bucketCount }, () => 0);
  weights[Math.max(0, Math.min(bucketCount - 1, displayNow.getHours()))] = total;
  return weights;
}

function microStatTrendSeries(snapshot) {
  const { buckets } = buildTrendBuckets(snapshot, currentDashboardPeriod());
  const messages = buckets.map((bucket) => Number(bucket.messages || 0));
  const sessions = buckets.map((bucket) => Number(bucket.sessions || 0));
  const tokens = buckets.map((bucket) => Number(bucket.tokens || 0));
  const report = dashboardReport(snapshot);
  const aggregateWeights = dayAggregateTrendWeights(snapshot, report, buckets.length);
  const aggregateMessages = Number(report?.stats?.messages || 0);
  const exactMessages = messages.some((value) => value > 0);
  const sessionWeights = sessions.some((value) => value > 0);
  const tokenWeights = tokens.some((value) => value > 0);
  let requests = messages;
  let requestSource = "messages";
  let requestMetric = "messages";
  if (!exactMessages && aggregateMessages > 0) {
    requests = proportionalSeries(aggregateMessages, sessionWeights ? sessions : tokenWeights ? tokens : aggregateWeights);
    requestSource = "messages-estimated";
  } else if (!exactMessages && sessionWeights) {
    requests = sessions;
    requestSource = "sessions";
    requestMetric = "sessions";
  }
  let cost = buckets.map((bucket) => Number(bucket.cost_usd || 0));
  const aggregateCost = Number(report?.stats?.cost_usd || 0);
  if (!cost.some((value) => value > 0) && aggregateCost > 0) {
    cost = proportionalSeries(aggregateCost, tokenWeights ? tokens : aggregateWeights);
  }
  return {
    requests,
    requestSource,
    requestMetric,
    cost,
  };
}

function sparklinePath(values, width = 52, height = 20, pad = 2.6) {
  const safe = values.map((v) => Number(v || 0)).filter((v) => Number.isFinite(v));
  const series = safe.length >= 2 ? safe : safe.length === 1 ? [safe[0], safe[0]] : [0, 0];
  const max = Math.max(...series);
  const min = Math.min(...series);
  const range = max - min || 1;
  const px = (i) => pad + (i / Math.max(1, series.length - 1)) * (width - pad * 2);
  const py = (v) => pad + (1 - (v - min) / range) * (height - pad * 2);
  const pts = series.map((v, i) => [px(i), py(v)]);
  let d = `M ${pts[0][0].toFixed(1)} ${pts[0][1].toFixed(1)}`;
  for (let i = 0; i < pts.length - 1; i += 1) {
    const p0 = pts[i - 1] || pts[i];
    const p1 = pts[i];
    const p2 = pts[i + 1];
    const p3 = pts[i + 2] || p2;
    const c1x = p1[0] + (p2[0] - p0[0]) / 6;
    const c1y = p1[1] + (p2[1] - p0[1]) / 6;
    const c2x = p2[0] - (p3[0] - p1[0]) / 6;
    const c2y = p2[1] - (p3[1] - p1[1]) / 6;
    d += ` C ${c1x.toFixed(1)} ${c1y.toFixed(1)}, ${c2x.toFixed(1)} ${c2y.toFixed(1)}, ${p2[0].toFixed(1)} ${p2[1].toFixed(1)}`;
  }
  return { d, width, height, startX: pts[0][0], endX: pts[pts.length - 1][0] };
}

function renderSparkline(values, key, source = key) {
  const width = 52;
  const height = 20;
  const line = sparklinePath(values, width, height, 2.4);
  const id = `spark-${key}-${currentDashboardPeriod()}`;
  const svgNS = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(svgNS, "svg");
  svg.setAttribute("class", "tokenscope-spark-svg");
  svg.setAttribute("width", String(width));
  svg.setAttribute("height", String(height));
  svg.setAttribute("viewBox", `0 0 ${width} ${height}`);
  svg.setAttribute("aria-hidden", "true");
  svg.dataset.seriesSource = source;
  if (key === "requests") svg.dataset.region = "period-sparkline";
  const defs = document.createElementNS(svgNS, "defs");
  const gradient = document.createElementNS(svgNS, "linearGradient");
  gradient.setAttribute("id", id);
  gradient.setAttribute("x1", "0");
  gradient.setAttribute("y1", "0");
  gradient.setAttribute("x2", "0");
  gradient.setAttribute("y2", "1");
  const stopTop = document.createElementNS(svgNS, "stop");
  stopTop.setAttribute("offset", "0%");
  stopTop.setAttribute("stop-color", "currentColor");
  stopTop.setAttribute("stop-opacity", "0.32");
  const stopBottom = document.createElementNS(svgNS, "stop");
  stopBottom.setAttribute("offset", "100%");
  stopBottom.setAttribute("stop-color", "currentColor");
  stopBottom.setAttribute("stop-opacity", "0");
  gradient.append(stopTop, stopBottom);
  defs.appendChild(gradient);
  const area = document.createElementNS(svgNS, "path");
  area.setAttribute("class", "tokenscope-spark-area");
  area.setAttribute("d", `${line.d} L ${line.endX.toFixed(1)} ${height} L ${line.startX.toFixed(1)} ${height} Z`);
  area.setAttribute("fill", `url(#${id})`);
  const path = document.createElementNS(svgNS, "path");
  path.setAttribute("class", "tokenscope-spark-line");
  path.setAttribute("d", line.d);
  path.setAttribute("pathLength", "1");
  if (key === "requests") path.dataset.region = "period-sparkline-path";
  svg.append(defs, area, path);
  return svg;
}

function renderTokensStrip(tokens, errors, options = {}) {
  if (isLegacyVisualDesign()) return renderLegacyTokensStrip(tokens, errors);
  const region = document.querySelector('[data-region="tokens-strip"]');
  region.classList.toggle("suppress-secondary-motion", Boolean(options.suppressSecondaryMotion));
  region.innerHTML = "";
  const authMsg = (errors || []).find(isDecadeAuthError);
  const hasVisibleUsage = snapshotHasVisibleUsage(state.snapshot);
  const period = currentDashboardPeriod();
  const report = dashboardReport(state.snapshot, period);
  if (!report) {
    const text = authMsg && !hasVisibleUsage
      ? t("tokens.signIn")
      : t("tokens.loading");
    region.appendChild(el("div", { class: "tokens-empty" }, text));
    return;
  }
  if (dashboardPeriodMissing(state.snapshot, period)) {
    region.appendChild(renderDashboardPeriodLoadingHero(period));
    return;
  }
  const selected = dashboardWindow(state.snapshot, period);
  const targetTokens = Number(report.stats?.tokens || 0);
  const valueNode = el("div", { class: "tokenscope-hero-value" }, formatTotalTokenDisplay(targetTokens));
  const deltaBadge = renderDeltaBadge(report?.stats?.delta_tokens_percent);
  const heroCostValue = report?.stats?.cost_usd;
  const heroCostFallback = report?.stats?.cost_display || "";
  const heroCostNumeric = numericCurrencyValue(heroCostValue, heroCostFallback);
  const hasHeroCost = Number.isFinite(heroCostNumeric);
  const heroCostDisplay = hasHeroCost ? formatCurrency(heroCostNumeric) : "—";
  const heroCostExact = hasHeroCost ? formatCurrencyExact(heroCostNumeric) : "—";
  region.appendChild(el("section", { class: "tokenscope-hero" },
    el("div", { class: "tokenscope-hero-top" },
      el("div", {},
        el("span", { class: "tokenscope-section-title" }, selected.label),
        el("div", { class: "tokenscope-hero-value-row" }, valueNode, deltaBadge),
      ),
      el("div", { class: "tokenscope-hero-actions" },
        el("div", { class: "tokenscope-cost-estimate" },
          el("span", {}, t("tokens.estimatedCost")),
          el("strong", { title: heroCostExact, "aria-label": heroCostExact }, heroCostDisplay),
          state.snapshot?.generated_at ? el("small", {}, formatRelativeTime(state.snapshot.generated_at)) : null,
        ),
      ),
    ),
    renderUsageSplit(report?.stats),
  ));
  const key = `tokens:${period}:open${state.popoverOpenGeneration || 0}:period${state.dashboardPeriodGeneration || 0}`;
  animateHeroValue(valueNode, targetTokens, key, formatTotalTokenDisplay(targetTokens));
}

function renderLegacyTokensStrip(tokens, errors) {
  const region = document.querySelector('[data-region="tokens-strip"]');
  region.innerHTML = "";
  const authMsg = (errors || []).find(isDecadeAuthError);
  const hasVisibleUsage = snapshotHasVisibleUsage(state.snapshot);
  if (!tokens) {
    // Distinguish a real auth failure from a transient empty state. The
    // backend tags signature failures with `source: "decade_signature"` and
    // an explicit auth message; only that case warrants the "sign in" hint.
    // Otherwise the snapshot is mid-load (cold cache, slow network) and we
    // show a neutral placeholder so a healthy login or cached snapshot does
    // not flash a misleading sign-in warning between paints.
    const text = authMsg && !hasVisibleUsage
      ? t("tokens.signIn")
      : t("tokens.loading");
    region.appendChild(el("div", { class: "tokens-empty" }, text));
    return;
  }
  const cell = (label, value, sub) => el("div", { class: "tokens-cell" },
    el("span", { class: "tokens-cell-label" }, label),
    el("span", { class: "tokens-cell-value" }, value || "—"),
    el("span", { class: "tokens-cell-cost" }, sub || ""),
  );
  region.appendChild(cell(t("tokens.today"), tokens.today?.display, tokens.today?.cost_display));
  region.appendChild(cell(t("tokens.sevenDays"), tokens.seven_day?.display, tokens.seven_day?.cost_display));
  region.appendChild(cell(t("tokens.allTime"), tokens.all_time?.display, tokens.all_time?.cost_display));
}

function primaryTokenSummary(snapshot) {
  const tokens = snapshot?.tokens;
  if (!tokens) {
    return {
      headline: "—",
      label: t("tokens.unavailable"),
    };
  }
  if (tokens.today?.display) {
    return {
      headline: tokens.today.display,
      label: tokens.today.cost_display
        ? `${t("tokens.todayLabel")} · ${tokens.today.cost_display}`
        : t("tokens.todayLabel"),
    };
  }
  if (tokens.seven_day?.display) {
    return {
      headline: tokens.seven_day.display,
      label: tokens.seven_day.cost_display
        ? `${t("tokens.sevenDaysLabel")} · ${tokens.seven_day.cost_display}`
        : t("tokens.sevenDaysLabel"),
    };
  }
  return {
    headline: snapshot?.title?.text || "—",
    label: t("tokens.usage"),
  };
}

function renderSummary(snapshot, agg, options = {}) {
  const region = document.querySelector('[data-region="summary"]');
  if (isLegacyVisualDesign()) return renderLegacySummary(snapshot, agg);
  const period = currentDashboardPeriod();
  const missingPeriod = dashboardPeriodMissing(snapshot, period);
  const nextSummarySignature = dashboardPresentationSignature(snapshot);
  region.classList.toggle("suppress-secondary-motion", Boolean(options.suppressSecondaryMotion));
  const nextSummaryState = missingPeriod ? "loading" : "ready";
  if (
    region.dataset.summaryPresentationSignature === nextSummarySignature
    && region.dataset.summaryPresentationState === nextSummaryState
  ) return;
  region.dataset.summaryPresentationSignature = nextSummarySignature;
  region.dataset.summaryPresentationState = nextSummaryState;
  region.classList.remove("is-error");
  region.classList.toggle("is-period-loading", missingPeriod);
  if (missingPeriod) {
    if (state.popoverVisible && state.dashboardPeriodRetryPeriod === period) scheduleDashboardPeriodRetry(period);
    replaceSummaryChildren(region, renderDashboardPeriodLoadingSummary(period));
    return;
  }
  const data = summaryBreakdownData(snapshot);
  replaceSummaryChildren(region, [
    el("section", { class: "tokenscope-section tokenscope-chart-section" }, renderMiniBars(snapshot)),
    renderTokenDetails(dashboardReport(snapshot, period)?.stats),
    renderSummaryBreakdown(data, "models"),
    renderSummaryBreakdown(data, "cost-models"),
    renderMicroStats(snapshot),
    renderSummaryBreakdown(data, "sources"),
    renderSummaryBreakdown(data, "mcp"),
    renderSummaryBreakdown(data, "skills"),
  ]);
}

function replaceSummaryChildren(region, children) {
  if (typeof region?.replaceChildren === "function") {
    region.replaceChildren(...children);
    return;
  }
  region.innerHTML = "";
  region.append(...children);
}

function summaryBreakdownData(snapshot) {
  const report = dashboardReport(snapshot);
  const models = report?.models || [];
  const tools = report?.tools || [];
  const mcp = report?.mcp || [];
  const skills = report?.skills || [];
  const activeMcpServers = Math.max(0, Number(
    report?.active_mcp_servers
      ?? snapshot?.analytics?.active_mcp_servers
      ?? 0,
  ) || 0);
  const installedMcpServers = Math.max(0, Number(
    report?.installed_mcp_servers
      ?? snapshot?.analytics?.installed_mcp_servers
      ?? 0,
  ) || 0);
  return {
    models,
    tools,
    mcp,
    activeMcpServers,
    installedMcpServers,
    skills,
    toolMode: hasCountValues(tools) ? "count" : "tokens",
    skillMode: skills.some(item => breakdownTokenValue(item) > 0) || !hasCountValues(skills) ? "tokens" : "count",
  };
}

function renderSummaryBreakdown(data, sectionId, options = {}) {
  if (sectionId === "models") {
    return renderBreakdownSection(
      t("breakdown.tokensByModel"), data.models, "tokens", "", t("breakdown.noData"),
      { sectionId: "models", localUpdate: options.localUpdate },
    );
  }
  if (sectionId === "cost-models") return renderCostDonut(data.models, options);
  if (sectionId === "sources") {
    const count = data.tools.length;
    return renderBreakdownSection(
      data.toolMode === "count" ? t("breakdown.sourceSessions") : t("breakdown.sourceTokens"),
      data.tools,
      data.toolMode,
      data.toolMode === "count" ? `${formatCountDisplay(breakdownTotalCount(data.tools))} · ${countText(count, count, "breakdown.source.one", "breakdown.source.other")}` : "",
      t("breakdown.noData"),
      { sectionId: "sources", localUpdate: options.localUpdate },
    );
  }
  if (sectionId === "mcp") {
    const serverCount = data.activeMcpServers || data.mcp.length;
    return renderBreakdownSection(
      t("breakdown.mcpCalls"),
      data.mcp,
      "count",
      `${formatCountDisplay(breakdownTotalCount(data.mcp))} · ${countText(serverCount, serverCount, "breakdown.server.one", "breakdown.server.other")}`,
      t("breakdown.noMcpCalls"),
      { sectionId: "mcp", localUpdate: options.localUpdate },
    );
  }
  const count = data.skills.length;
  const rows = data.skillMode === "tokens"
    ? data.skills.map(item => ({ ...item, share: breakdownTokenValue(item), tooltip: [item.name, item.count_display ? `${t("breakdown.skillCalls")} · ${item.count_display}` : ""].filter(Boolean).join(" · ") }))
    : data.skills;
  return renderBreakdownSection(
    data.skillMode === "count" ? t("breakdown.skillCalls") : t("breakdown.skillTokens"),
    rows,
    data.skillMode,
    data.skillMode === "count" ? `${formatCountDisplay(breakdownTotalCount(data.skills))} · ${countText(count, count, "breakdown.skill.one", "breakdown.skill.other")}` : "",
    t("breakdown.noData"),
    { sectionId: "skills", localUpdate: options.localUpdate },
  );
}

function disclosureDescendantByClass(root, className) {
  for (const child of Array.from(root?.children || [])) {
    if (nodeHasClass(child, className)) return child;
    const nested = disclosureDescendantByClass(child, className);
    if (nested) return nested;
  }
  return null;
}

function removeDisclosureChild(parent, child) {
  if (!parent || !child) return;
  if (typeof child.remove === "function") {
    child.remove();
    return;
  }
  if (typeof parent.removeChild === "function") {
    parent.removeChild(child);
    return;
  }
  if (Array.isArray(parent.children)) parent.children = parent.children.filter((node) => node !== child);
}

function appendDisclosureToggle(list, toggle) {
  if (list && toggle) list.appendChild(toggle);
}

function collapseDisclosureRows(list, rows, replacementToggle, currentToggles = []) {
  const reducedMotion = Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches);
  const canAnimate = !reducedMotion
    && rows.length > 0
    && typeof list?.animate === "function"
    && rows.every((row) => typeof row?.animate === "function");
  if (!canAnimate) {
    rows.forEach((row) => removeDisclosureChild(list, row));
    currentToggles.forEach((toggle) => removeDisclosureChild(list, toggle));
    appendDisclosureToggle(list, replacementToggle);
    return false;
  }

  const timing = disclosureExitAnimationTiming(rows.length);
  const duration = timing.duration;
  const listHeight = Math.max(0, Number(list.getBoundingClientRect?.().height || list.offsetHeight || 0));
  const rowHeights = rows.map((row) => Math.max(0, Number(row.getBoundingClientRect?.().height || row.offsetHeight || 0)));
  const computed = window.getComputedStyle?.(list);
  const gap = Number.parseFloat(computed?.rowGap || computed?.gap || "0") || 0;
  // Keep the existing "show less" control in flow while the tail rows leave.
  // It has the same one-line footprint as the replacement "+N more" control,
  // so the animated target is also the final intrinsic list height.
  const retainedToggleHeight = currentToggles.length > 0
    ? 0
    : Math.max(0, Number(replacementToggle?.getBoundingClientRect?.().height || replacementToggle?.offsetHeight || 0)) + gap;
  const targetHeight = Math.max(0, listHeight
    - rowHeights.reduce((sum, height) => sum + height, 0)
    - (gap * rows.length)
    + retainedToggleHeight);
  list.classList.add("is-collapsing");

  const animations = [list.animate([
    { height: `${listHeight}px`, overflow: "hidden" },
    { height: `${targetHeight}px`, overflow: "hidden" },
  ], {
    duration: duration + Math.max(0, rows.length - 1) * timing.step,
    easing: "cubic-bezier(0.22, 1, 0.36, 1)",
    fill: "both",
  })];
  rows.forEach((row, index) => {
    animations.push(row.animate([
      { opacity: 1, transform: "translate3d(0, 0, 0)" },
      { opacity: 0, transform: "translate3d(0, -5px, 0)" },
    ], {
      duration,
      delay: Math.max(0, rows.length - index - 1) * timing.step,
      easing: "cubic-bezier(0.4, 0, 0.2, 1)",
      fill: "both",
    }));
  });

  Promise.all(animations.map((animation) => Promise.resolve(animation?.finished).catch(() => {})))
    .then(() => {
      rows.forEach((row) => removeDisclosureChild(list, row));
      currentToggles.forEach((toggle) => removeDisclosureChild(list, toggle));
      appendDisclosureToggle(list, replacementToggle);
      animations.forEach((animation) => animation?.cancel?.());
      list.classList.remove("is-collapsing");
      window.dispatchEvent(new Event("decadeContentChanged"));
    });
  return true;
}

function reconcileDisclosureList(current, replacement) {
  const layouts = [
    ["tokenscope-breakdown-list", "tokenscope-breakdown-row"],
    ["tokenscope-cost-list", "tokenscope-cost-row"],
  ];
  for (const [listClass, rowClass] of layouts) {
    const currentList = disclosureDescendantByClass(current, listClass);
    const replacementList = disclosureDescendantByClass(replacement, listClass);
    if (!currentList || !replacementList) continue;
    const currentChildren = Array.from(currentList.children || []);
    const replacementChildren = Array.from(replacementList.children || []);
    const currentRows = currentChildren.filter((node) => nodeHasClass(node, rowClass));
    const replacementRows = replacementChildren.filter((node) => nodeHasClass(node, rowClass));
    const currentToggles = currentChildren.filter((node) => node?.dataset?.action === "breakdown-toggle");
    const replacementToggle = replacementChildren.find((node) => node?.dataset?.action === "breakdown-toggle");

    const removedRows = currentRows.slice(replacementRows.length);
    if (removedRows.length > 0) {
      collapseDisclosureRows(currentList, removedRows, replacementToggle, currentToggles);
      return true;
    }
    for (const toggle of currentToggles) removeDisclosureChild(currentList, toggle);
    for (const row of replacementRows.slice(currentRows.length)) currentList.appendChild(row);
    appendDisclosureToggle(currentList, replacementToggle);
    return true;
  }
  return false;
}

function updateBreakdownDisclosure(key, sectionHint = "") {
  if (!state.snapshot || !key) return false;
  const data = summaryBreakdownData(state.snapshot);
  const sectionIds = ["models", "cost-models", "sources", "mcp", "skills"];
  const region = document.querySelector('[data-region="summary"]');
  const escapedKey = window.CSS?.escape ? window.CSS.escape(key) : key.replace(/["\\]/g, "\\$&");
  let current = region?.querySelector?.(`[data-breakdown-section-key="${escapedKey}"]`);
  const sectionId = sectionIds.find((candidate) => {
    if (candidate === "cost-models") return key === breakdownSectionKey(candidate, "cost");
    const mode = candidate === "models"
      ? "tokens"
      : candidate === "sources"
        ? data.toolMode
        : candidate === "mcp"
          ? "count"
          : data.skillMode;
    return key === breakdownSectionKey(candidate, mode);
  }) || sectionHint || current?.dataset?.breakdownSectionId;
  if (!sectionId) return false;
  if (!current && sectionHint) {
    const escapedSection = window.CSS?.escape ? window.CSS.escape(sectionHint) : sectionHint.replace(/["\\]/g, "\\$&");
    current = region?.querySelector?.(`[data-breakdown-section-id="${escapedSection}"]`);
  }
  if (!current) return false;
  const replacement = renderSummaryBreakdown(data, sectionId);
  const canReconcile = current.dataset?.breakdownSectionKey === key;
  current.className = replacement.className;
  for (const name of Object.keys(current.dataset || {})) delete current.dataset[name];
  for (const [name, value] of Object.entries(replacement.dataset || {})) current.dataset[name] = value;
  if (canReconcile && reconcileDisclosureList(current, replacement)) return true;
  const children = Array.from(replacement.children || []);
  if (typeof current.replaceChildren === "function") current.replaceChildren(...children);
  else {
    current.innerHTML = "";
    for (const child of children) current.appendChild(child);
  }
  return true;
}

function compactLegacyTopModelName(model, display) {
  const raw = String(display || model || "").trim();
  if (!raw) return "—";
  let text = raw
    .replace(/^anthropic[\s:_/-]+/i, "")
    .replace(/^claude[\s:_/-]+/i, "")
    .replace(/[_-]+/g, " ")
    .replace(/\s+/g, " ")
    .trim();
  text = text
    .replace(/\b20\d{6}\b/g, "")
    .replace(/\b20\d{2} \d{2} \d{2}\b/g, "")
    .replace(/\s+/g, " ")
    .trim();
  text = text.replace(/^(sonnet|opus|haiku)\b/i, (m) => m.charAt(0).toUpperCase() + m.slice(1).toLowerCase());
  return text || raw;
}

function renderLegacySummary(snapshot, agg) {
  const region = document.querySelector('[data-region="summary"]');
  region.innerHTML = "";
  region.classList.remove("is-error");
  const primary = primaryTokenSummary(snapshot);
  const topModel = compactLegacyTopModelName(snapshot?.top_model?.model, snapshot?.top_model?.display);
  const topModelTitle = snapshot?.top_model
    ? [snapshot.top_model.model, snapshot.top_model.range || "7D", snapshot.top_model.token_display].filter(Boolean).join(" · ")
    : t("topModel.unavailable");
  const topModelMeta = snapshot?.top_model
    ? [t("topModel.label"), snapshot.top_model.range || "7D", snapshot.top_model.token_display].filter(Boolean).join(" · ")
    : `${t("topModel.label")} · 7D`;
  const card = el("div", { class: "aggregate-card" },
    el("div", { class: "aggregate-value" }, primary.headline),
    el("div", { class: "aggregate-label" }, primary.label),
  );
  const stats = el("div", { class: "aggregate-stats is-top-model", title: topModelTitle },
    el("strong", { class: "aggregate-model-value" }, topModel),
    el("span", { class: "aggregate-model-meta" }, topModelMeta),
  );
  region.appendChild(card);
  region.appendChild(stats);
}

function meterMarkup(quota, now, stale, plan) {
  const radius = 24;
  const circumference = 2 * Math.PI * radius;
  const used = Math.max(0, Math.min(100, Number(quota.used_percent || 0)));
  const semantics = planValueSemantics();
  const value = quotaMetricPercent(quota, semantics);
  const valueText = quotaMetricDisplay(quota, semantics);
  const dashOffset = circumference - (circumference * value / 100);
  const severity = severityFromUsedPercent(used);
  const label = quota.label || quota.key || "—";
  const ageText = quota.resets_at ? formatRelativeReset(quota.resets_at, now) : "";
  const quotaStale = quotaMeterIsStale(quota, plan, stale, now);
  const svgNS = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(svgNS, "svg");
  svg.setAttribute("class", "meter-svg");
  svg.setAttribute("viewBox", "0 0 64 64");
  svg.setAttribute("aria-hidden", "true");
  const track = document.createElementNS(svgNS, "circle");
  track.setAttribute("class", "meter-track");
  track.setAttribute("cx", "32"); track.setAttribute("cy", "32"); track.setAttribute("r", String(radius));
  const ring = document.createElementNS(svgNS, "circle");
  ring.setAttribute("class", "meter-ring");
  ring.setAttribute("cx", "32"); ring.setAttribute("cy", "32"); ring.setAttribute("r", String(radius));
  ring.setAttribute("stroke-dasharray", String(circumference));
  ring.setAttribute("stroke-dashoffset", String(dashOffset));
  svg.appendChild(track);
  svg.appendChild(ring);

  const shell = el("div", { class: "meter-shell" });
  shell.appendChild(svg);
  shell.appendChild(el("div", { class: "meter-value" }, valueText));

  // Stale meters stay visually subdued without adding repeated status text
  // below every quota ring.
  return el("div", { class: `quota-meter ${quotaSlotClass(quota)} status-${severity}${quotaStale ? " is-stale" : ""}` },
    shell,
    el("div", { class: "meter-label" }, label),
    ageText ? el("div", { class: "meter-age", title: ageText === "now" ? t("meter.resettingNow") : t("meter.resetsIn", { age: ageText }) },
      iconClock(),
      el("span", {}, ageText),
    ) : null,
  );
}

function renderTokenscopeQuotaRow(quota, now, stale, plan) {
  const semantics = planValueSemantics();
  const used = quotaUsedPercent(quota);
  const value = quotaMetricPercent(quota, semantics);
  const valueText = quotaMetricDisplay(quota, semantics);
  const severity = severityFromUsedPercent(used);
  const ageText = quota.resets_at ? formatRelativeReset(quota.resets_at, now) : "";
  const quotaStale = quotaMeterIsStale(quota, plan, stale, now);
  const label = quota.label || quota.key || "—";
  return el("div", { class: `tokenscope-quota-row ${quotaSlotClass(quota)} status-${severity}${quotaStale ? " is-stale" : ""}` },
    el("span", { class: "tokenscope-quota-label", title: label }, label),
    el("span", { class: "tokenscope-quota-track" },
      el("i", { style: { width: `${value}%`, "--ts-fill-delay": "120ms" } }),
    ),
    el("strong", { class: "tokenscope-quota-percent" }, valueText),
    ageText ? el("span", { class: "tokenscope-quota-age", title: ageText === "now" ? t("meter.resettingNow") : t("meter.resetsIn", { age: ageText }) },
      iconClock(),
      el("span", {}, ageText),
    ) : el("span", { class: "quota-no-reset" }, "—"),
  );
}

function humanizeStatus(status) {
  switch (status) {
    case "supported": return t("status.ready");
    case "not_configured": return t("status.notConfigured");
    case "not_running": return t("status.notRunning");
    case "unsupported_api_key": return t("status.apiKeyMode");
    case "error": return t("status.error");
    case "beta": return t("status.beta");
    default: return status || "—";
  }
}

function providerSeverity(plan) {
  const quotas = displayQuotasForPlan(plan);
  if (!plan || plan.status !== "supported" || quotas.length === 0) return "muted";
  let worst = "healthy";
  for (const q of quotas) {
    const sev = severityFromUsedPercent(quotaUsedPercent(q));
    if (sev === "danger") return "danger";
    if (sev === "warning") worst = "warning";
  }
  return worst;
}

function providerPlanLooksLikeUsageSummary(value) {
  const text = String(value || "").trim();
  if (!text) return false;
  const hasCost = /[$￥¥€£]\s*\d/.test(text);
  const hasTokenCount = /\b\d+(?:\.\d+)?\s*[KMBT]\b/i.test(text) || /\btokens?\b/i.test(text);
  return hasCost && hasTokenCount;
}

function providerPlanMetaParts(value) {
  return String(value || "")
    .split(/\s*[·•]\s*/)
    .map((part) => part.trim())
    .filter(Boolean);
}

function providerPlanPartLooksLikeUsageSummary(value) {
  const text = String(value || "").trim();
  if (!text) return false;
  if (providerPlanLooksLikeUsageSummary(text)) return true;
  if (/[$￥¥€£]\s*\d/.test(text)) return true;
  if (/^\d+(?:\.\d+)?\s*[KMBT](?:\s+tokens?)?$/i.test(text)) return true;
  if (/^\d+(?:\.\d+)?\s*(?:tokens?)$/i.test(text)) return true;
  return false;
}

function displayProviderPlanMeta(value, hideUsageSummary = false) {
  if (!value) return "";
  if (!hideUsageSummary) return formatPlanName(value);
  const parts = providerPlanMetaParts(value).filter((part) => !providerPlanPartLooksLikeUsageSummary(part));
  return parts.length ? parts.map(formatPlanName).join(" · ") : "";
}

function providerMeta(plan, options = {}) {
  const parts = [];
  const planText = displayProviderPlanMeta(plan.plan, options.hideUsageSummary);
  if (planText) parts.push(planText);
  else if (plan.status === "unsupported_api_key") parts.push(t("status.apiKeyMode"));
  if (plan.beta) parts.push(t("status.beta"));
  return parts.join(" · ");
}

function formatPlanName(value) {
  const text = String(value || "").trim();
  if (!text) return "";
  if (text.length <= 4) return text.toUpperCase() === text ? text : text.charAt(0).toUpperCase() + text.slice(1);
  return text;
}

function compactSourceLabel(source) {
  if (!source) return "";
  if (source.includes("chatgpt.com")) return t("source.chatgpt");
  if (source.includes("api.anthropic.com")) return t("source.claudeApi");
  return "";
}

function renderProviderCard(plan, now, stale) {
  const severity = providerSeverity(plan);
  const id = providerId(plan);
  const collapsed = state.collapsedProviders.has(id);
  const headline = quotaHeadlinePercent(plan);
  const risk = quotaRiskPercent(plan);
  const headlineSev = risk === null ? null : severityFromUsedPercent(risk);
  const displayQuotas = displayQuotasForPlan(plan);
  const defaultDesign = !isLegacyVisualDesign();
  const metaText = providerMeta(plan, { hideUsageSummary: defaultDesign });
  const card = el("article", {
    class: `provider-card status-${severity}`,
    dataset: { providerCard: id, providerId: id },
  });

  const canCollapse = Boolean(plan.detail || (!defaultDesign && displayQuotas.length));
  const nameRow = providerNameRow(plan, collapsed, canCollapse);
  if (defaultDesign && metaText) nameRow.appendChild(el("span", { class: "provider-inline-meta" }, metaText));
  const headerLeft = el("div", {}, nameRow,
    !defaultDesign && metaText ? el("div", { class: "provider-meta" }, metaText) : null,
  );

  const headerRight = el("div", { class: "provider-header-right" });
  if (plan.status !== "supported") {
    headerRight.appendChild(el("span", { class: "provider-status-pill" }, humanizeStatus(plan.status)));
  }
  if (headlineSev && (!defaultDesign || displayQuotas.length === 0)) {
    headerRight.appendChild(el("span", {
      class: `provider-headline-percent status-${headlineSev}`,
      title: t("quotaSemantics.title", { value: quotaSemanticsLabel() }),
    }, `${Math.round(headline)}%`));
  }
  const header = el("header", {
    class: "provider-header",
    dataset: canCollapse ? { action: "toggle-provider", providerId: id } : {},
  }, headerLeft, headerRight);
  card.appendChild(header);

  const body = el("div", { class: `provider-body${collapsed ? " is-collapsed" : ""}` });
  body.dataset.region = "provider-body";

  if (plan.detail) {
    body.appendChild(el("div", { class: "provider-detail" }, plan.detail));
  }

  if (displayQuotas.length > 0) {
    const list = el("div", { class: defaultDesign ? "provider-quotas--tokenscope" : "provider-quotas" });
    if (!defaultDesign) {
      body.appendChild(el("div", {
        class: "provider-quota-mode",
        title: t("quotaSemantics.title", { value: quotaSemanticsLabel() }),
      }, quotaSemanticsLabel()));
    }
    (defaultDesign ? headerRight : body).appendChild(list);
    const renderRow = defaultDesign ? renderTokenscopeQuotaRow : meterMarkup;
    fillCardQuotas(list, nameRow, plan, displayQuotas,
      quota => renderRow(quota, now, stale, plan));
    if (defaultDesign && displayQuotas.some(q => quotaMeterIsStale(q, plan, stale, now))) {
      nameRow.appendChild(el("span", { class: "quota-snapshot-age", title: plan.fetched_at || "" },
        formatRelativeTime(plan.fetched_at) || t("heatmap.stale")));
    }
  }
  card.appendChild(body);
  return card;
}

function renderOtherToolsRow(otherTools) {
  if (!otherTools || !otherTools.display || Number(otherTools.tokens || 0) <= 0) return null;
  const value = otherTools.cost_display
    ? `${otherTools.display} · ${otherTools.cost_display}`
    : otherTools.display;
  return el("div", { class: "provider-other-tools", title: t("provider.otherToolsTitle") },
    el("span", { class: "provider-other-tools-label" }, t("provider.otherTools")),
    el("span", { class: "provider-other-tools-value" }, value),
  );
}

function renderProviderQuotaSectionHead() {
  return el("div", { class: "provider-section-head" },
    el("span", { class: "tokenscope-section-title" }, t("settings.providerQuota")),
    el("span", {
      class: "provider-quota-mode",
      title: t("quotaSemantics.title", { value: quotaSemanticsLabel() }),
    }, quotaSemanticsLabel()),
  );
}

function renderProviders(plans, now, stale, otherTools) {
  const region = document.querySelector('[data-region="providers"]');
  region.innerHTML = "";
  const visiblePlans = visiblePlansForSettings(plans, state.settings || {});
  if (visiblePlans.length === 0) {
    region.classList.add("hidden");
    return;
  }
  region.classList.remove("hidden");
  if (!isLegacyVisualDesign() && visiblePlans.length > 0) region.appendChild(renderProviderQuotaSectionHead());
  for (const plan of visiblePlans) {
    region.appendChild(renderProviderCard(plan, now, stale));
  }
}

function parseHeatmapDate(value) {
  const text = String(value || "").trim();
  if (!text) return null;
  const date = new Date(`${text.slice(0, 10)}T00:00:00`);
  return isNaN(date.getTime()) ? null : date;
}

function formatHeatmapDateKey(date) {
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, "0");
  const d = String(date.getDate()).padStart(2, "0");
  return `${y}-${m}-${d}`;
}

function heatmapDateRange(start, end) {
  const days = [];
  const cursor = new Date(start.getFullYear(), start.getMonth(), start.getDate());
  const limit = new Date(end.getFullYear(), end.getMonth(), end.getDate());
  while (cursor <= limit) {
    days.push(formatHeatmapDateKey(cursor));
    cursor.setDate(cursor.getDate() + 1);
  }
  return days;
}

function heatmapDateSet(days) {
  const dates = new Set();
  for (const day of days || []) {
    const key = String(day?.date || "").slice(0, 10);
    if (parseHeatmapDate(key)) dates.add(key);
  }
  return dates;
}

function heatmapRollingOption(selection) {
  const value = selection || "rolling";
  return HEATMAP_ROLLING_OPTIONS.find((option) => option.value === value) || null;
}

function emptyHeatmapDay(date) {
  return {
    date,
    tokens: 0,
    token_display: "0",
    cost_usd: 0,
    cost_display: "$0.00",
    level: 0,
  };
}

function heatmapYearOptions(days, now = new Date()) {
  const dates = heatmapDateSet(days);
  const years = new Set();
  for (const key of dates) {
    const date = parseHeatmapDate(key);
    if (date) years.add(date.getFullYear());
  }
  const availableYears = Array.from(years).sort((a, b) => b - a);
  return [
    ...HEATMAP_ROLLING_OPTIONS.map((option) => ({ value: option.value, label: option.label })),
    ...availableYears.map((year) => ({ value: String(year), label: String(year) })),
  ];
}

function normalizeHeatmapDays(days, selection, now = new Date(), intensityDays = days || []) {
  const source = new Map();
  for (const day of days || []) {
    const key = String(day?.date || "").slice(0, 10);
    if (!key) continue;
    source.set(key, day);
  }
  if (!selection || selection === "rolling") return normalizeHeatmapLevels(days || [], intensityDays);
  const rolling = heatmapRollingOption(selection);
  if (rolling) {
    if (source.size === 0) return [];
    const end = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const start = new Date(end.getFullYear(), end.getMonth(), end.getDate());
    start.setDate(start.getDate() - (rolling.days - 1));
    return normalizeHeatmapLevels(
      heatmapDateRange(start, end).map((date) => source.get(date) || emptyHeatmapDay(date)),
      intensityDays,
    );
  }
  const year = Number(selection);
  if (!Number.isInteger(year) || year < 1970 || year > 3000) return normalizeHeatmapLevels(days || [], intensityDays);
  const nowYear = now.getFullYear();
  const start = new Date(year, 0, 1);
  const end = year === nowYear
    ? new Date(now.getFullYear(), now.getMonth(), now.getDate())
    : new Date(year, 11, 31);
  return normalizeHeatmapLevels(
    heatmapDateRange(start, end).map((date) => source.get(date) || emptyHeatmapDay(date)),
    intensityDays,
  );
}

function heatmapLevelForTokens(tokens, maxTokens) {
  const value = Math.max(0, Number(tokens || 0));
  const max = Math.max(0, Number(maxTokens || 0));
  if (value <= 0 || max <= 0) return 0;
  return Math.max(1, Math.min(4, Math.ceil((value / max) * 4)));
}

function normalizeHeatmapLevels(days, intensityDays = days) {
  const maxTokens = Math.max(0, ...((intensityDays || []).map((day) => Number(day?.tokens || 0))));
  return (days || []).map((day) => Object.assign({}, day, {
    level: heatmapLevelForTokens(day?.tokens, maxTokens),
  }));
}

function heatmapSelectionLabel(selection, range) {
  const rolling = heatmapRollingOption(selection);
  if (rolling) return rolling.label;
  return selection;
}

function heatmapTooltipParts(day) {
  const model = day.model_display || day.model || "—";
  const date = day.date || t("heatmap.unknownDate");
  const tokens = Number(day.tokens || 0) > 0
    ? t("heatmap.tokens", { value: day.token_display || formatTokenDisplay(day.tokens) })
    : t("heatmap.noCalls");
  const title = `${tokens} · ${date}`;
  const meta = Number(day.tokens || 0) > 0
    ? [model && model !== "—" ? model : "", day.cost_display || "$0.00"].filter(Boolean).join(" · ")
    : "";
  return { title, meta };
}

function heatmapTooltipText(day) {
  const parts = heatmapTooltipParts(day);
  return [parts.title, parts.meta].filter(Boolean).join(" · ");
}

function heatmapWeekColumns(days) {
  const firstDate = parseHeatmapDate(days[0]?.date);
  const leading = firstDate ? firstDate.getDay() : 0;
  const cells = [];
  for (let i = 0; i < leading; i++) cells.push(null);
  for (const day of days) cells.push(day);
  const weeks = [];
  for (let i = 0; i < cells.length; i += 7) weeks.push(cells.slice(i, i + 7));
  return weeks;
}

function heatmapWeekMonthLabel(week, index, previousLabel) {
  for (const day of week) {
    const date = parseHeatmapDate(day?.date);
    if (!date) continue;
    const label = formatShortMonth(date);
    if (index === 0 || (date.getDate() <= 7 && label !== previousLabel)) return label;
    return "";
  }
  return "";
}

function formatAgeSeconds(seconds) {
  const value = Math.max(0, Number(seconds || 0));
  if (value < 60) return t("time.justNow");
  if (value < 3600) return t("time.minutesOld", { count: Math.round(value / 60) });
  if (value < 86400) return t("time.hoursOld", { count: Math.round(value / 3600) });
  return t("time.daysOld", { count: Math.round(value / 86400) });
}

function heatmapFreshnessLabel(heatmap, now) {
  if (!heatmap) return "";
  const parts = [];
  if (heatmap.stale) parts.push(t("heatmap.stale"));
  else if (heatmap.cached) parts.push(t("heatmap.cached"));
  const age = sourceAgeSeconds(heatmap, now);
  if (age > 0) parts.push(formatAgeSeconds(age));
  return parts.join(" · ");
}

function heatmapPresentationSignature(snapshot, days, selection) {
  const settings = state.settings || {};
  const heatmap = snapshot?.heatmap || {};
  const payload = {
    enabled: settings.home_heatmap_enabled !== false,
    selection,
    language: languageId(settings),
    theme: settings.theme || "",
    visual: normalizeVisualThemeId(settings.visual_theme),
    range: heatmap.range || "365D",
    stale: Boolean(heatmap.stale),
    cached: Boolean(heatmap.cached),
    days: (days || []).map((day) => ({
      date: day?.date || "",
      tokens: Number(day?.tokens || 0),
      token_display: day?.token_display || "",
      cost_display: day?.cost_display || "",
      model_display: day?.model_display || "",
      level: Math.max(0, Math.min(4, Number(day?.level || 0))),
    })),
  };
  return stableStringify(payload);
}

function renderHomeHeatmap(snapshot) {
  const region = document.querySelector('[data-region="home-heatmap"]');
  if (!region) return;
  const enabled = state.settings?.home_heatmap_enabled !== false;
  region.classList.toggle("hidden", !enabled);
  if (!enabled) {
    region.dataset.heatmapPresentationSignature = "";
    state.heatmapPresentationSignature = "";
    return;
  }
  region.classList.toggle("is-stale", Boolean(snapshot?.heatmap?.stale));

  const days = Array.isArray(snapshot?.heatmap?.days) ? snapshot.heatmap.days : [];
  const now = snapshot?.generated_at ? new Date(snapshot.generated_at) : new Date();
  const safeNow = isNaN(now.getTime()) ? new Date() : now;
  const options = heatmapYearOptions(days, safeNow);
  const rollingOptions = options.filter((option) => Boolean(heatmapRollingOption(option.value)));
  const yearOptions = options.filter((option) => !heatmapRollingOption(option.value));
  const optionValues = new Set(options.map((option) => option.value));
  if (!optionValues.has(state.heatmapSelection)) state.heatmapSelection = "rolling";
  const presentationSignature = heatmapPresentationSignature(snapshot, days, state.heatmapSelection);
  if (
    region.dataset.heatmapPresentationSignature === presentationSignature
    && state.heatmapPresentationSignature === presentationSignature
    && region.children.length > 0
  ) {
    return;
  }
  region.dataset.heatmapPresentationSignature = presentationSignature;
  state.heatmapPresentationSignature = presentationSignature;
  region.innerHTML = "";
  const visibleDays = normalizeHeatmapDays(days, state.heatmapSelection, safeNow, days);
  const activeDays = visibleDays.filter((day) => Number(day.tokens || 0) > 0).length;
  const range = snapshot?.heatmap?.range || "365D";
  const freshness = heatmapFreshnessLabel(snapshot?.heatmap, safeNow.getTime());
  const subtitle = activeDays
    ? `${t("heatmap.activeDays", { count: activeDays })} · ${heatmapSelectionLabel(state.heatmapSelection, range)}`
    : `${t("heatmap.noUsage")} · ${heatmapSelectionLabel(state.heatmapSelection, range)}`;
  const controls = [
  ];
  if (isLegacyVisualDesign()) {
    controls.push(el("div", { class: "heatmap-range-tabs", role: "tablist", "aria-label": t("heatmap.rangeAria") },
      rollingOptions.map((option) => el("button", {
        type: "button",
        class: option.value === state.heatmapSelection ? "is-active" : "",
        role: "tab",
        "aria-selected": option.value === state.heatmapSelection ? "true" : "false",
        dataset: { action: "heatmap-range", value: option.value },
      }, option.label)),
    ));
  }
  if (isLegacyVisualDesign() && yearOptions.length > 0) {
    const yearSelect = el("select", {
      class: "heatmap-year-select",
      "aria-label": t("heatmap.yearAria"),
      title: t("heatmap.yearAria"),
      dataset: { action: "heatmap-year" },
    },
    el("option", { value: "", disabled: true }, t("heatmap.yearPlaceholder")),
    yearOptions.map((option) => el("option", { value: option.value }, option.label)));
    yearSelect.value = heatmapRollingOption(state.heatmapSelection) ? "" : state.heatmapSelection;
    controls.push(yearSelect);
  } else if (!isLegacyVisualDesign()) {
    const select = el("select", {
      class: "heatmap-range-select",
      "aria-label": t("heatmap.rangeAria"),
      title: t("heatmap.rangeAria"),
      dataset: { action: "heatmap-selection" },
    },
    rollingOptions.map((option) => el("option", { value: option.value }, option.label)),
    yearOptions.length > 0 ? el("option", { value: "__year_label", disabled: true }, t("heatmap.yearPlaceholder")) : null,
    yearOptions.map((option) => el("option", { value: option.value }, option.label)));
    select.value = optionValues.has(state.heatmapSelection) ? state.heatmapSelection : "rolling";
    controls.push(select);
  }
  region.appendChild(el("div", { class: "heatmap-header" },
    el("div", {},
      el("div", { class: "heatmap-title" }, t("heatmap.title")),
      el("div", { class: "heatmap-subtitle" }, freshness ? `${subtitle} · ${freshness}` : subtitle),
    ),
    el("div", { class: "heatmap-controls" }, controls),
  ));

  if (visibleDays.length === 0) {
    region.appendChild(el("div", { class: "heatmap-empty" }, t("heatmap.empty")));
    return;
  }

  const weeks = heatmapWeekColumns(visibleDays);
  const grid = el("div", {
    class: "heatmap-grid heatmap-week-grid",
    role: "list",
  });
  let previousMonth = "";
  for (const [weekIndex, week] of weeks.entries()) {
    const month = heatmapWeekMonthLabel(week, weekIndex, previousMonth);
    if (month) previousMonth = month;
    const column = el("div", { class: "heatmap-week", dataset: { month } });
    for (let i = 0; i < 7; i++) {
      const day = week[i];
      if (!day) {
        column.appendChild(el("span", { class: "heatmap-cell is-placeholder", "aria-hidden": "true" }));
        continue;
      }
      const tooltipParts = heatmapTooltipParts(day);
      const tooltip = [tooltipParts.title, tooltipParts.meta].filter(Boolean).join("\n");
      const level = Math.max(0, Math.min(4, Number(day.level || 0)));
      const cellIndex = (weekIndex * 7) + i;
      column.appendChild(el("span", {
        class: "heatmap-cell",
        role: "listitem",
        tabindex: "0",
        title: heatmapTooltipText(day),
        "aria-label": heatmapTooltipText(day),
        style: { "--ts-cell-delay": `${Math.min(720, cellIndex * 4)}ms` },
        dataset: { level: String(level), tooltip, tooltipMeta: tooltipParts.meta, date: day.date || "" },
      }));
    }
    grid.appendChild(column);
  }
  const wrap = el("div", {
    class: "heatmap-grid-wrap",
    dataset: { weeks: String(weeks.length) },
  }, grid);
  region.appendChild(wrap);
  window.requestAnimationFrame?.(() => {
    wrap.scrollLeft = state.heatmapSelection === "rolling" ? wrap.scrollWidth : 0;
  });
  region.appendChild(el("div", { class: "heatmap-legend", "aria-hidden": "true" },
    el("span", {}, t("heatmap.less")),
    [0, 1, 2, 3, 4].map((level) => el("span", { class: "heatmap-legend-cell", dataset: { level: String(level) } })),
    el("span", {}, t("heatmap.more")),
  ));
}

function ensureHeatmapTooltip() {
  let tooltip = document.querySelector('[data-region="heatmap-tooltip"]');
  if (tooltip) return tooltip;
  tooltip = el("div", {
    class: "heatmap-tooltip hidden",
    role: "tooltip",
    dataset: { region: "heatmap-tooltip" },
  });
  document.body.appendChild(tooltip);
  return tooltip;
}

function hideHeatmapTooltip() {
  const tooltip = document.querySelector('[data-region="heatmap-tooltip"]');
  if (!tooltip) return;
  tooltip.classList.add("hidden");
}

function showHeatmapTooltip(target) {
  if (!(target instanceof Element)) return;
  const text = target.dataset?.tooltip || "";
  if (!text) return;
  const tooltip = ensureHeatmapTooltip();
  tooltip.innerHTML = "";
  const lines = String(text).split("\n");
  tooltip.appendChild(el("strong", {}, lines[0] || ""));
  if (lines[1]) tooltip.appendChild(el("span", {}, lines[1]));
  tooltip.classList.remove("hidden");
  const cellRect = target.getBoundingClientRect();
  const tooltipRect = tooltip.getBoundingClientRect();
  const panelRect = document.querySelector(".menubar-panel")?.getBoundingClientRect();
  const minX = (panelRect?.left ?? 0) + 8;
  const maxX = Math.max(minX, (panelRect?.right ?? window.innerWidth) - tooltipRect.width - 8);
  const idealX = cellRect.left + (cellRect.width / 2) - (tooltipRect.width / 2);
  const x = Math.min(Math.max(minX, idealX), maxX);
  const minY = (panelRect?.top ?? 0) + 8;
  const maxY = Math.max(minY, (panelRect?.bottom ?? window.innerHeight) - tooltipRect.height - 8);
  const aboveY = cellRect.top - tooltipRect.height - 8;
  const belowY = cellRect.bottom + 8;
  const y = aboveY >= minY ? aboveY : Math.min(Math.max(minY, belowY), maxY);
  tooltip.style.left = `${x}px`;
  tooltip.style.top = `${y}px`;
}

function renderErrors(errors) {
  const card = document.querySelector('[data-region="errors-card"]');
  const list = document.querySelector('[data-region="errors"]');
  const title = card?.querySelector("h3");
  list.innerHTML = "";
  const hasVisibleUsage = snapshotHasVisibleUsage(state.snapshot);
  const visibleErrors = (errors || []).filter((err) => {
    if (isDecadeAuthError(err)) return !hasVisibleUsage;
    if (hasVisibleUsage && isLowPriorityMenubarError(err, state.snapshot)) return false;
    return true;
  });
  if (!visibleErrors.length) {
    card.classList.add("hidden");
    return;
  }
  if (title) title.textContent = t("errors.title");
  card.classList.remove("hidden");
  for (const err of visibleErrors) {
    list.appendChild(el("li", {}, `${err.source}: ${err.message}`));
  }
}

function updateSnapshotFreshness(snapshot) {
  const generated = document.querySelector('[data-bind="generated"]');
  if (!generated) return;
  generated.textContent = snapshot?.generated_at
    ? t("footer.snapshot", { age: formatRelativeTime(snapshot.generated_at) })
    : "";
}

function paintSnapshot(snapshot) {
  const hadPresentation = Boolean(state.presentationSignature);
  state.snapshot = snapshot;
  if (snapshot.settings && !state.settingsSaving) {
    state.settings = snapshot.settings;
    state.settingsPersisted = cloneSettings(snapshot.settings);
  }
  syncDashboardPeriod(snapshot);
  syncDashboardPeriodRetryState(snapshot);
  applyDocumentThemes(state.settings);
  const snapshotMs = snapshotGeneratedAtMs(snapshot);
  const now = Date.now();
  const stale = isSnapshotQuotaStale(snapshotMs);
  const agg = aggregateStatus(snapshot.plans, state.settings);
  const nextPresentationSignature = dashboardPresentationSignature(snapshot);
  const shouldRenderPresentation = isLegacyVisualDesign()
    || !state.presentationSignature
    || state.presentationSignature !== nextPresentationSignature;
  renderHeader(snapshot, agg);
  if (shouldRenderPresentation) {
    // The hero owns numeric reload motion. Once mounted, charts and cards update
    // without replaying their entrance animations on every snapshot refresh.
    const options = { suppressSecondaryMotion: hadPresentation };
    renderTokensStrip(snapshot.tokens, snapshot.errors, options);
    renderSummary(snapshot, agg, options);
    state.presentationSignature = nextPresentationSignature;
  }
  renderProviders(snapshot.plans, now, stale, snapshot.other_tools);
  renderHomeHeatmap(snapshot);
  renderErrors(snapshot.errors);
  updateAuthRecoveryRefresh(snapshot);
  renderSettingsIfOpen(state.settings);
  updateSnapshotFreshness(snapshot);
  const period = currentDashboardPeriod(snapshot);
  if (state.popoverVisible && !state.dashboardPeriodRetryPeriod && dashboardPeriodMissing(snapshot, period)) {
    state.dashboardPeriodRetryPeriod = period;
    scheduleDashboardPeriodRetry(period);
  }
  return { snapshotMs, now, stale, agg };
}

// First-paint fallback when the very first snapshot request fails. The
// rest of the popover is intentionally cleared so the user sees a single,
// unambiguous error region instead of half-rendered placeholders. Once a
// real snapshot has loaded, transient refresh failures take a softer
// path (subtitle hint only) so existing data stays on screen.
function renderColdStartError(err) {
  const subtitle = document.querySelector('[data-bind="subtitle"]');
  const badge = document.querySelector('[data-region="status-badge"]');
  const label = badge?.querySelector('[data-bind="status-label"]');
  const tokens = document.querySelector('[data-region="tokens-strip"]');
  const summary = document.querySelector('[data-region="summary"]');
  const providers = document.querySelector('[data-region="providers"]');
  const generated = document.querySelector('[data-bind="generated"]');
  const settings = document.querySelector('[data-region="settings"]');
  const settingsBtn = document.querySelector('[data-action="settings"]');
  const toast = document.querySelector('[data-region="toast"]');
  const heatmap = document.querySelector('[data-region="home-heatmap"]');

  if (subtitle) subtitle.textContent = t("cold.subtitle");
  if (badge && label) {
    badge.classList.remove("status-healthy", "status-warning", "status-danger", "status-critical");
    badge.classList.add("status-danger");
    label.textContent = t("status.error");
  }
  if (tokens) tokens.innerHTML = "";
  if (providers) providers.innerHTML = "";
  if (heatmap) {
    heatmap.innerHTML = "";
    heatmap.classList.add("hidden");
  }
  if (generated) generated.textContent = "";
  renderErrors([]);
  // Force the popover back to a single error region: collapse any open
  // drawer and dismiss any pending toast so the user is not staring at
  // a half-broken UI underneath the cold-start error.
  if (settings) settings.classList.add("hidden");
  if (settingsBtn) settingsBtn.setAttribute("aria-pressed", "false");
  if (toast) toast.classList.add("hidden");
  if (state.toastTimer) window.clearTimeout(state.toastTimer);
  state.toastTimer = null;
  state.drawerOpen = false;

  if (!summary) return;
  summary.innerHTML = "";
  summary.classList.add("is-error");
  const retry = el("button", { type: "button", class: "retry-btn", dataset: { action: "retry-snapshot" } }, t("cold.retry"));
  retry.addEventListener("click", async () => {
    if (state.inflight) return;
    const ok = await fetchSnapshot(true);
    if (ok) scheduleSnapshotRefresh();
  });
  summary.appendChild(el("section", { class: "errors-card first-screen-error" },
    el("h3", {}, t("cold.title")),
    el("p", {}, sanitizeErrorDetail(err)),
    retry,
  ));
  updateInflightControls();
}

// --- Settings drawer ---------------------------------------------------

function fillTokenSelect(select, selected) {
  select.innerHTML = "";
  for (const opt of TOKEN_METRICS) {
    const o = document.createElement("option");
    o.value = opt.value; o.textContent = tokenMetricLabel(opt.value);
    if (Array.isArray(selected)) o.selected = selected.includes(opt.value);
    else o.selected = opt.value === selected;
    select.appendChild(o);
  }
}

function fillProviderSelect(select, selected) {
  select.innerHTML = "";
  for (const provider of PLAN_PROVIDERS) {
    const o = document.createElement("option");
    o.value = provider.value; o.textContent = provider.label;
    o.selected = provider.value === selected;
    select.appendChild(o);
  }
}

function fillQuotaSelect(select, provider, selected) {
  select.innerHTML = "";
  const options = PLAN_QUOTAS_BY_PROVIDER[provider] || PLAN_QUOTAS_BY_PROVIDER.auto;
  for (const quota of options) {
    const o = document.createElement("option");
    o.value = quota.value; o.textContent = quotaLabel(quota.value);
    o.selected = quota.value === selected;
    select.appendChild(o);
  }
  if (!Array.from(select.options).some((o) => o.value === selected)) select.value = "auto";
}

function buildSegment(name, value, label) {
  const btn = el("button", { type: "button", class: "segment", role: "tab", dataset: { segment: name, value } }, label);
  return btn;
}

function renderStatusBarQuickControls(settings) {
  const titleMode = settings.title_mode || "token";
  return el("section", { class: "drawer-section status-quick-section" },
    el("h3", {}, t("settings.statusBar")),
    el("div", { class: "settings-card status-quick-card" },
      el("nav", { class: "segmented", role: "tablist", "aria-label": t("settings.titleMode"), dataset: { segmented: "title-mode" } },
        buildSegment("title-mode", "token", t("settings.token")),
        buildSegment("title-mode", "plan", t("settings.plan")),
        buildSegment("title-mode", "combined", t("settings.combined")),
        buildSegment("title-mode", "tpm", "TPM"),
        buildSegment("title-mode", "tps", "TPS"),
      ),
      titleMode === "combined"
        ? null
        : el("nav", { class: "segmented", role: "tablist", "aria-label": t("settings.widthMode"), dataset: { segmented: "width-mode" } },
          buildSegment("width-mode", "short", t("settings.short")),
          buildSegment("width-mode", "long", t("settings.long")),
        ),
      el("div", { class: "settings-preview" },
        el("span", {}, t(titleMode === "tpm" || titleMode === "tps" ? "settings.preview" : "settings.current")),
        el("strong", {}, statusPreviewText(settings)),
      ),
    ),
  );
}

function providerLabel(provider) {
  const meta = REAL_PLAN_PROVIDERS.find((p) => p.value === provider) || PLAN_PROVIDERS.find((p) => p.value === provider) || {};
  const key = `provider.${provider}`;
  const text = t(key);
  return text === key ? (meta.label || provider) : text;
}

function providerHintLabel(provider) {
  const meta = REAL_PLAN_PROVIDERS.find((p) => p.value === provider) || {};
  if (!meta.hintKey) return "";
  const text = t(meta.hintKey);
  return text === meta.hintKey ? "" : text;
}

function quotaLabel(quota) {
  const compact = {
    auto: "Auto",
    five_hour: "5h",
    seven_day: "7d",
    code_review: "Code Review",
    combined: "Combined",
    gemini_pro: "Pro",
    gemini_flash: "Flash",
    cursor_auto_composer: "Auto + Composer",
    cursor_api_usage: "API Usage",
  };
  const key = `quota.${quota}`;
  const text = t(key);
  if (text !== key) return text;
  if (compact[quota]) return compact[quota];
  const plan = (state.snapshot?.plans || []).find((item) => item.provider === "antigravity");
  return plan?.quotas?.find((item) => item.key === quota)?.label || quota;
}

function selectedProviderOrder(settings) {
  const order = Array.isArray(settings.provider_order) ? settings.provider_order.slice() : [];
  const seen = new Set();
  const out = [];
  for (const provider of order.concat(REAL_PLAN_PROVIDERS.map((p) => p.value))) {
    if (!REAL_PLAN_PROVIDERS.some((p) => p.value === provider)) continue;
    if (seen.has(provider)) continue;
    seen.add(provider);
    out.push(provider);
  }
  return out;
}

function visibleProviderSet(settings) {
  const fallback = ["claude_code", "codex", "grok"];
  const visible = Array.isArray(settings.visible_providers) ? settings.visible_providers : fallback;
  return new Set(visible.filter((provider) => REAL_PLAN_PROVIDERS.some((p) => p.value === provider)));
}

function desiredProviderSet(settings) {
  const fallback = Array.isArray(settings.visible_providers) ? settings.visible_providers : ["claude_code", "codex", "grok"];
  const visible = Array.isArray(settings.provider_visible_base) ? settings.provider_visible_base : fallback;
  return new Set(visible.filter((provider) => REAL_PLAN_PROVIDERS.some((p) => p.value === provider)));
}

function visiblePlansForSettings(plans, settings) {
  if (!Array.isArray(plans) || plans.length === 0) return [];
  const visible = visibleProviderSet(settings || {});
  if (visible.size === 0) return [];
  return plans.filter((plan) => visible.has(plan?.provider));
}

function selectionKey(sel) {
  return `${sel.provider || "auto"}|${sel.quota || "auto"}`;
}

function parseSelectionKey(key) {
  const [provider, quota] = String(key || "").split("|");
  return { provider: provider || "auto", quota: quota || "auto" };
}

function titleTokenMetrics(settings) {
  if ((settings.width_mode || "short") === "short") {
    return [settings.token_short_metric || "today_tokens"];
  }
  const metrics = Array.isArray(settings.token_long_metrics) ? settings.token_long_metrics : [];
  const selected = metrics.length ? metrics.slice(0, MAX_LONG_SELECTIONS) : ["today_tokens", "seven_day_tokens"];
  return settings?.title_mode === "combined" ? selected.slice(0, 1) : selected;
}

function visibleSnapshotQuotaOptions(provider, settings = state.settings, snapshot = state.snapshot) {
  const visible = visibleProviderSet(settings || {});
  const quotas = [];
  for (const plan of (snapshot && snapshot.plans) || []) {
    if (plan?.status !== "supported") continue;
    if (provider && provider !== "auto" && plan.provider !== provider) continue;
    if ((provider || "auto") === "auto" && !visible.has(plan.provider)) continue;
    for (const quota of displayQuotasForPlan(plan)) {
      quotas.push({ provider: plan.provider, quota });
    }
  }
  return quotas;
}

function defaultPlanSelection(settings = state.settings, provider = "auto") {
  const targetProvider = provider || "auto";
  const visible = visibleSnapshotQuotaOptions(targetProvider, settings, state.snapshot);
  let constrained = null;
  for (const item of visible) {
    if (moreConstrainedQuota(item, constrained)) constrained = item;
  }
  if (constrained) {
    return {
      provider: targetProvider === "auto" ? "auto" : constrained.provider,
      quota: constrained.quota.key,
    };
  }
  return { provider: targetProvider, quota: "seven_day" };
}

function defaultPlanLongSelections(settings = state.settings) {
  const short = settings?.plan_short_selection || {};
  if (short.quota && short.quota !== "auto") {
    return [{ provider: short.provider || "auto", quota: canonicalQuotaKey(short.quota) }];
  }
  return [defaultPlanSelection(settings, short.provider || "auto")];
}

function planLongSelectionsForModeSwitch(settings) {
  const hasSelections = Array.isArray(settings.plan_long_selections);
  const selections = hasSelections ? settings.plan_long_selections : [];
  const visible = selections
    .filter((sel) => sel && (sel.quota || "auto") !== "auto")
    .slice(0, MAX_LONG_SELECTIONS);
  if (hasSelections && selections.length === 0) return [];
  return visible.length ? visible : defaultPlanLongSelections(settings);
}

function titlePlanSelections(settings) {
  if ((settings.width_mode || "short") === "short") {
    const sel = settings.plan_short_selection || {};
    return [{ provider: sel.provider || "auto", quota: sel.quota || "auto" }];
  }
  const selections = planLongSelectionsForModeSwitch(settings);
  return settings?.title_mode === "combined"
    ? selections.slice(0, MAX_COMBINED_PLAN_SELECTIONS)
    : selections;
}

function normalizeSettingsPatchForSave(settings, patch) {
  const next = Object.assign({}, settings || {}, patch || {});
  const touchesPlanContract = Object.prototype.hasOwnProperty.call(patch, "title_mode")
    || Object.prototype.hasOwnProperty.call(patch, "plan_long_selections");
  if (next.title_mode !== "combined" || !touchesPlanContract) {
    return Object.assign({}, patch);
  }
  return Object.assign({}, patch, {
    plan_long_selections: planLongSelectionsForModeSwitch(next)
      .slice(0, MAX_COMBINED_PLAN_SELECTIONS),
  });
}

function titleModeIncludesTokens(settings) {
  const mode = settings?.title_mode || "token";
  return mode === "token" || mode === "combined";
}

function titleModeIncludesPlans(settings) {
  const mode = settings?.title_mode || "token";
  return mode === "plan" || mode === "combined";
}

function quotaSelectionOptions(settings) {
  const visible = visibleProviderSet(settings);
  const options = [
    (() => {
      const selection = defaultPlanSelection(settings, "auto");
      return {
        provider: "auto",
        quota: selection.quota,
        title: `${providerLabel("auto")} · ${quotaLabel(selection.quota)}`,
        detail: `${quotaLabel(selection.quota)} · ${t("settings.bestAvailable")}`,
      };
    })(),
  ];
  for (const provider of selectedProviderOrder(settings)) {
    if (!visible.has(provider)) continue;
    const snapshotPlan = (state.snapshot?.plans || []).find((plan) => plan?.provider === provider && plan.status === "supported");
    const snapshotQuotas = displayQuotasForPlan(snapshotPlan).map((quota) => ({ value: quota.key, label: quotaDisplayLabel(quota) }));
    const fallbackQuotas = (PLAN_QUOTAS_BY_PROVIDER[provider] || []).filter((quota) => quota.value !== "auto");
    const sourceQuotas = isClaudeOrCodexProvider(provider)
      ? fallbackQuotas.concat(snapshotQuotas)
      : (snapshotQuotas.length ? snapshotQuotas : fallbackQuotas);
    const seen = new Set();
    for (const quota of sourceQuotas) {
      const quotaKey = canonicalQuotaKey(quota.value);
      if (!quotaKey || quotaKey === "auto" || !isVisiblePlanQuota(provider, quotaKey) || seen.has(quotaKey)) continue;
      seen.add(quotaKey);
      options.push({
        provider,
        quota: quotaKey,
        title: `${providerLabel(provider)} · ${quotaLabel(quotaKey)}`,
        detail: `${quotaLabel(quotaKey)} · ${providerLabel(provider)}`,
      });
    }
  }
  return options;
}

function metricDisplay(metric) {
  return tokenMetricLabel(metric);
}

function tokenMetricPreview(metric, snapshot) {
  const tokens = snapshot && snapshot.tokens;
  if (!tokens) return "—";
  const map = {
    today_tokens: tokens.today?.display,
    seven_day_tokens: tokens.seven_day?.display,
    all_time_tokens: tokens.all_time?.display,
    today_cost: tokens.today?.cost_display,
    seven_day_cost: tokens.seven_day?.cost_display,
  };
  return map[metric] || "—";
}

function findQuotaForSelection(sel, snapshot, settings) {
  const plans = (snapshot && snapshot.plans) || [];
  const provider = sel.provider || "auto";
  const visible = visibleProviderSet(settings);
  const quotaKey = canonicalQuotaKey(sel.quota || "auto");
  let best = null;
  for (const plan of plans) {
    if (plan.status !== "supported") continue;
    if (provider === "auto" ? !visible.has(plan.provider) : plan.provider !== provider) continue;
    for (const quota of displayQuotasForPlan(plan)) {
      if (quotaKey !== "auto" && quota.key !== quotaKey
        && !(plan.provider === "antigravity" && antigravityQuotaMatchesSelection(quota.key, quotaKey))) continue;
      if (moreConstrainedQuota(quota, best?.quota)) {
        best = { plan, quota };
      }
    }
  }
  return best;
}

function antigravityQuotaMatchesSelection(key, selection) {
  switch (selection) {
    case "seven_day": return key.endsWith("-weekly");
    case "five_hour": return key.endsWith("-5h");
    case "gemini_pro":
    case "gemini_flash": return key === "gemini-weekly" || key === "gemini-5h";
    case "combined": return key === "3p-weekly" || key === "3p-5h";
    default: return false;
  }
}

function statusPreviewText(settings) {
  const titleMode = settings.title_mode || "token";
  if (titleMode === "icon_only") return t("settings.iconOnly");
  if (titleMode === "tpm") return formatLiveTPMPreview(12_345, settings.width_mode || "short");
  if (titleMode === "tps") return formatLiveTPSPreview(123.4, settings.width_mode || "short");
  if (titleMode === "alerts") {
    const agg = aggregateStatus((state.snapshot && state.snapshot.plans) || [], settings);
    return t("settings.alerts", { count: (agg.warnings || 0) + (agg.critical || 0) });
  }
  if (titleMode === "plan") {
    const semantics = planValueSemantics(settings);
    const parts = statusPlanPreviewSelections(settings).map((sel) => {
      const match = findQuotaForSelection(sel, state.snapshot, settings);
      if (!match) return "";
      return quotaMetricDisplay(match.quota, semantics);
    }).filter(Boolean);
    return parts.length ? parts.join("·") : "—";
  }
  if (titleMode === "combined") {
    const tokenParts = titleTokenMetrics(settings).map((metric) => {
      const value = tokenMetricPreview(metric, state.snapshot);
      if (!value || value === "—") return "";
      if (metric === "today_tokens") return `1D ${value}`;
      if (metric === "seven_day_tokens") return `7D ${value}`;
      if (metric === "all_time_tokens") return `All ${value}`;
      if (metric === "seven_day_cost") return `7D ${value}`;
      return value;
    }).filter(Boolean);
    const semantics = planValueSemantics(settings);
    const planParts = statusPlanPreviewSelections(settings).map((sel) => {
      const match = findQuotaForSelection(sel, state.snapshot, settings);
      if (!match) return "";
      return `${quotaDisplayLabel(match.quota)} ${quotaMetricDisplay(match.quota, semantics)}`;
    }).filter(Boolean);
    const parts = tokenParts.concat(planParts);
    return parts.length ? parts.join("·") : "—";
  }
  const parts = titleTokenMetrics(settings).map((metric) => tokenMetricPreview(metric, state.snapshot)).filter(Boolean);
  return parts.length ? parts.join("·") : "—";
}

function formatLiveTPMPreview(rateTPM, widthMode = "short") {
  const rounded = Math.max(0, Math.round(Number(rateTPM) || 0));
  if (widthMode === "long") {
    return `${String(rounded).replace(/\B(?=(\d{3})+(?!\d))/g, ",")} TPM`;
  }
  const formatUnit = (divisor, suffix) => {
    const value = (rounded / divisor).toFixed(1).replace(/\.0$/, "");
    return `${value}${suffix} TPM`;
  };
  if (rounded >= 1_000_000_000) return formatUnit(1_000_000_000, "B");
  if (rounded >= 1_000_000) return formatUnit(1_000_000, "M");
  if (rounded >= 1_000) return formatUnit(1_000, "K");
  return `${rounded} TPM`;
}

function formatLiveTPSPreview(rateTPS, widthMode = "short") {
  const value = Math.max(0, Number(rateTPS) || 0);
  if (widthMode === "short" && value >= 1_000) {
    const formatUnit = (divisor, suffix) => {
      const compact = (value / divisor).toFixed(1).replace(/\.0$/, "");
      return `${compact}${suffix} TPS`;
    };
    if (value >= 1_000_000_000) return formatUnit(1_000_000_000, "B");
    if (value >= 1_000_000) return formatUnit(1_000_000, "M");
    return formatUnit(1_000, "K");
  }
  const digits = value >= 100 ? 0 : 1;
  const exact = value.toLocaleString("en-US", {
    minimumFractionDigits: 0,
    maximumFractionDigits: digits,
  });
  return `${exact} TPS`;
}

function statusPlanPreviewSelections(settings) {
  if ((settings.width_mode || "short") === "long") return titlePlanSelections(settings);
  const sel = Object.assign({ provider: "auto", quota: "auto" }, settings.plan_short_selection || {});
  if (sel.quota && sel.quota !== "auto") return [sel];
  return [defaultPlanSelection(settings, sel.provider || "auto")];
}

function statusIconHeatQuotaOptions(snapshot = state.snapshot) {
  const options = [{
    provider: "auto",
    quota: "auto",
    label: t("settings.iconHeatAuto"),
  }];
  const seen = new Set([selectionKey(options[0])]);
  for (const plan of (snapshot && snapshot.plans) || []) {
    if (plan.status !== "supported") continue;
    const provider = String(plan.provider || "").trim();
    if (!provider) continue;
    for (const quota of plan.quotas || []) {
      const quotaKey = String(quota && quota.key || "").trim();
      if (!quotaKey) continue;
      const option = { provider, quota: quotaKey };
      const key = selectionKey(option);
      if (seen.has(key)) continue;
      seen.add(key);
      option.label = `${plan.display_name || providerLabel(provider)} - ${quota.label || quotaLabel(quotaKey)}`;
      options.push(option);
    }
  }
  return options;
}

function statusIconHeatColorScale(settings = state.settings || {}) {
  const source = settings.status_icon_heat_color_scale || {};
  return {
    low: normalizeStatusIconHeatColor(source.low) || DEFAULT_STATUS_ICON_HEAT_COLOR_SCALE.low,
    medium: normalizeStatusIconHeatColor(source.medium) || DEFAULT_STATUS_ICON_HEAT_COLOR_SCALE.medium,
    high: normalizeStatusIconHeatColor(source.high) || DEFAULT_STATUS_ICON_HEAT_COLOR_SCALE.high,
  };
}

function normalizeStatusIconHeatColor(value) {
  const color = String(value || "").trim();
  return /^#[0-9a-f]{6}$/i.test(color) ? color.toUpperCase() : "";
}

function renderStatusIconHeatQuotaSelect(settings, disabled = false) {
  const selected = Object.assign(
    { provider: "auto", quota: "auto" },
    settings.status_icon_heat_quota_selection || {},
  );
  const selectedKey = selectionKey(selected);
  const options = statusIconHeatQuotaOptions(state.snapshot);
  if (!options.some((option) => selectionKey(option) === selectedKey)) {
    options.push({
      provider: selected.provider,
      quota: selected.quota,
      disabled: true,
      label: t("settings.iconHeatUnavailable", {
        selection: `${providerLabel(selected.provider)} - ${quotaLabel(selected.quota)}`,
      }),
    });
  }
  const select = el("select", {
    dataset: { setting: "status_icon_heat_quota_selection" },
    disabled,
  },
    options.map((option) => el("option", {
      value: selectionKey(option),
      disabled: option.disabled === true,
    }, option.label)),
  );
  select.value = selectedKey;
  return select;
}

function renderStatusIconSettings(settings) {
  const enabled = settings.status_icon_heat_enabled === true;
  const mode = settings.status_icon_heat_color_mode === "custom" ? "custom" : "theme";
  const scale = statusIconHeatColorScale(settings);
  const quotaSelect = renderStatusIconHeatQuotaSelect(settings, !enabled);
  const modeSelect = el("select", {
    dataset: { setting: "status_icon_heat_color_mode" },
    disabled: !enabled,
  },
    el("option", { value: "theme" }, t("settings.iconHeatColorModeTheme")),
    el("option", { value: "custom" }, t("settings.iconHeatColorModeCustom")),
  );
  modeSelect.value = mode;

  const customControls = mode === "custom"
    ? el("div", {
      class: "status-icon-heat-colors",
      dataset: { region: "status-icon-heat-colors" },
    },
      [
        ["low", "settings.iconHeatColorLow"],
        ["medium", "settings.iconHeatColorMedium"],
        ["high", "settings.iconHeatColorHigh"],
      ].map(([stop, label]) => {
        const input = el("input", {
          type: "color",
          value: scale[stop],
          disabled: !enabled,
          dataset: { setting: `status_icon_heat_color_${stop}` },
          "aria-label": t(label),
        });
        input.value = scale[stop];
        return el("label", { class: "field field-color" },
          el("span", {}, t(label)),
          input,
        );
      }),
      el("div", {
        class: "status-icon-heat-preview",
        "aria-hidden": "true",
        style: {
          "--heat-low": scale.low,
          "--heat-medium": scale.medium,
          "--heat-high": scale.high,
        },
      }),
    )
    : null;

  return el("div", { class: "status-icon-settings" },
    el("label", { class: "field field-checkbox" },
      el("input", {
        type: "checkbox",
        dataset: { setting: "status_icon_heat_enabled" },
        checked: enabled,
      }),
      el("span", {},
        el("strong", {}, t("settings.iconHeatEnabled")),
        el("small", {}, t("settings.iconHeatEnabledHelp")),
      ),
    ),
    el("div", {
      class: "status-icon-heat-dependent",
      "aria-disabled": enabled ? "false" : "true",
    },
      quotaSelect ? el("label", { class: "field" },
        el("span", {}, t("settings.iconHeatQuota")),
        quotaSelect,
      ) : null,
      el("label", { class: "field" },
        el("span", {}, t("settings.iconHeatColorMode")),
        modeSelect,
      ),
      customControls,
      el("p", { class: "settings-help" }, t("settings.iconHeatHelp")),
    ),
  );
}

function renderStatusModeOption(settings, mode) {
  const active = (settings.title_mode || "token") === mode.value;
  const detail = mode.value === "alerts"
    ? t("settings.alertDetail", { preview: statusPreviewText(Object.assign({}, settings, { title_mode: "alerts" })) })
    : t(`statusMode.${mode.value}.detail`) || mode.detail;
  return el("button", {
    type: "button",
    class: `settings-option${active ? " is-active" : ""}`,
    "aria-pressed": active ? "true" : "false",
    dataset: { statusMode: mode.value },
  },
    el("span", { class: "settings-radio", "aria-hidden": "true" }),
    el("span", { class: "settings-option-copy" },
      el("strong", {}, t(`statusMode.${mode.value}.title`) || mode.title),
      el("small", {}, detail),
    ),
  );
}

function renderTokenMetricPicker(settings) {
  const selected = new Set(titleTokenMetrics(settings));
  const rows = TOKEN_METRICS.map((metric) => el("label", { class: "settings-check-item" },
    el("input", {
      type: "checkbox",
      class: "settings-choice-input",
      checked: selected.has(metric.value),
      disabled: selected.size >= MAX_LONG_SELECTIONS && !selected.has(metric.value),
      value: metric.value,
      dataset: { role: "status-token-metric" },
    }),
    el("span", { class: "settings-radio settings-check-indicator", "aria-hidden": "true" }),
    el("span", {},
      el("strong", {}, tokenMetricLabel(metric.value)),
      el("small", {}, tokenMetricPreview(metric.value, state.snapshot)),
    ),
  ));
  return el("div", { class: "settings-subsection" },
    el("div", { class: "settings-subhead" },
      el("span", {}, t("settings.selectMetrics", { count: selected.size, max: MAX_LONG_SELECTIONS })),
    ),
    el("p", { class: "settings-help" }, t("settings.metricsHelp")),
    el("div", { class: "settings-checklist" }, rows),
  );
}

function renderQuotaSemanticsPicker(settings) {
  const semantics = planValueSemantics(settings);
  return el("div", { class: "settings-subsection quota-semantics-section" },
    el("div", { class: "settings-control-row quota-semantics-row" },
      el("strong", {}, t("settings.displayValue")),
      el("nav", { class: "segmented compact-segmented", role: "tablist", "aria-label": t("settings.quotaValue") },
        el("button", {
          type: "button",
          class: "segment",
          role: "tab",
          "aria-pressed": semantics === "remaining" ? "true" : "false",
          dataset: { setting: "plan_value_semantics", value: "remaining" },
        }, t("settings.remaining")),
        el("button", {
          type: "button",
          class: "segment",
          role: "tab",
          "aria-pressed": semantics === "used" ? "true" : "false",
          dataset: { setting: "plan_value_semantics", value: "used" },
        }, t("settings.used")),
      ),
    ),
    renderSettingsToggle(
      "plan_title_show_provider",
      settings?.plan_title_show_provider === true,
      "settings.planTitleShowProvider",
      "settings.planTitleShowProviderHelp",
    ),
  );
}

function renderPlanQuotaPicker(settings) {
  const selected = new Set(titlePlanSelections(settings).map(selectionKey));
  const options = quotaSelectionOptions(settings);
  const rows = options.map((opt) => el("label", { class: "settings-check-item" },
    el("input", {
      type: "checkbox",
      class: "settings-choice-input",
      checked: selected.has(selectionKey(opt)),
      disabled: selected.size >= MAX_LONG_SELECTIONS && !selected.has(selectionKey(opt)),
      value: selectionKey(opt),
      dataset: { role: "status-plan-quota" },
    }),
    el("span", { class: "settings-radio settings-check-indicator", "aria-hidden": "true" }),
    el("span", {},
      el("strong", {}, opt.title),
      el("small", {}, opt.detail),
    ),
  ));
  return el("div", { class: "settings-subsection" },
    el("div", { class: "settings-subhead" },
      el("span", {}, t("settings.selectQuotas", { count: selected.size, max: MAX_LONG_SELECTIONS })),
    ),
    el("p", { class: "settings-help" }, t("settings.quotasHelp")),
    el("div", { class: "settings-checklist" }, rows),
  );
}

function renderProviderOrder(settings) {
  const order = selectedProviderOrder(settings);
  const visible = visibleProviderSet(settings);
  const rows = order.map((provider, index) => {
    return el("div", {
      class: `provider-order-row${visible.has(provider) ? "" : " is-hidden-provider"}`,
      draggable: "true",
      role: "listitem",
      tabindex: "0",
      title: t("settings.dragToReorder"),
      "aria-label": t("settings.dragProvider", { provider: providerLabel(provider) }),
      "aria-grabbed": "false",
      dataset: { providerOrderRow: provider, providerDrag: provider },
    },
      el("span", {
        class: "provider-drag-handle",
        "aria-hidden": "true",
      }, "⋮⋮"),
      el("div", { class: "provider-order-main" },
        el("strong", {}, providerLabel(provider)),
        el("small", {}, providerHintLabel(provider)),
      ),
      el("div", { class: "provider-order-actions" },
        el("button", { type: "button", class: "mini-icon-btn", title: t("settings.moveUp"), disabled: index === 0, dataset: { providerMove: "up", providerId: provider } }, "↑"),
        el("button", { type: "button", class: "mini-icon-btn", title: t("settings.moveDown"), disabled: index === order.length - 1, dataset: { providerMove: "down", providerId: provider } }, "↓"),
        el("label", { class: "provider-visible-toggle", title: t("settings.showProvider") },
          el("input", {
            type: "checkbox",
            checked: visible.has(provider),
            value: provider,
            dataset: { role: "provider-visible" },
          }),
          el("span", {}, t("settings.show")),
        ),
      ),
    );
  });
  return el("section", { class: "drawer-section" },
    el("h3", {}, t("settings.providerQuota")),
    el("div", { class: "settings-card" },
      renderQuotaSemanticsPicker(settings),
      el("div", { class: "settings-inline-fields" },
        el("label", { class: "field" },
          el("span", {}, t("settings.warningPercent")),
          (() => { const i = el("input", { type: "number", min: 1, max: 99, step: 1, dataset: { setting: "warning_percent" } }); i.value = settings.warning_percent || 70; return i; })(),
        ),
        el("label", { class: "field" },
          el("span", {}, t("settings.criticalPercent")),
          (() => { const i = el("input", { type: "number", min: 2, max: 100, step: 1, dataset: { setting: "critical_percent" } }); i.value = settings.critical_percent || 90; return i; })(),
        ),
      ),
      el("div", { class: "settings-divider" }),
      el("div", { class: "settings-subhead" },
        el("span", {}, t("settings.providerOrder")),
      ),
      el("div", { class: "provider-order-list", role: "list" }, rows),
    ),
  );
}

function iconAnimationCurvePosition(point) {
  const chart = {
    width: 300,
    height: 170,
    left: 34,
    right: 290,
    top: 12,
    bottom: 142,
  };
  return {
    chart,
    x: chart.left + iconAnimationTPMToRatio(point.tpm) * (chart.right - chart.left),
    y: chart.top + ((ICON_ANIMATION_MAX_FPS - point.fps) / (ICON_ANIMATION_MAX_FPS - ICON_ANIMATION_MIN_FPS)) * (chart.bottom - chart.top),
  };
}

function renderIconAnimationCurveEditor(settings, options = {}) {
  let curve = normalizeIconAnimationCurve(settings.status_icon_animation_curve);
  const chart = iconAnimationCurvePosition(curve[0]).chart;
  const svg = svgEl("svg", {
    class: "icon-animation-curve-plot",
    viewBox: `0 0 ${chart.width} ${chart.height}`,
    role: "group",
    "aria-label": t("settings.speedCurve"),
    dataset: { region: "icon-animation-curve-plot" },
  });

  for (const tickTPM of ICON_ANIMATION_TPM_TICKS) {
    const x = chart.left + iconAnimationTPMToRatio(tickTPM) * (chart.right - chart.left);
    svg.appendChild(svgEl("line", { class: "icon-animation-curve-grid", x1: x, y1: chart.top, x2: x, y2: chart.bottom }));
  }
  for (let index = 0; index < ICON_ANIMATION_POINT_COUNT; index += 1) {
    const ratio = index / (ICON_ANIMATION_POINT_COUNT - 1);
    const y = chart.top + ratio * (chart.bottom - chart.top);
    svg.appendChild(svgEl("line", { class: "icon-animation-curve-grid", x1: chart.left, y1: y, x2: chart.right, y2: y }));
  }
  svg.appendChild(svgEl("line", { class: "icon-animation-curve-axis", x1: chart.left, y1: chart.bottom, x2: chart.right, y2: chart.bottom }));
  svg.appendChild(svgEl("line", { class: "icon-animation-curve-axis", x1: chart.left, y1: chart.top, x2: chart.left, y2: chart.bottom }));
  svg.appendChild(svgEl("text", { class: "icon-animation-curve-axis-label", x: 8, y: 19 }, "FPS"));
  svg.appendChild(svgEl("text", { class: "icon-animation-curve-axis-label", x: chart.right, y: 165, "text-anchor": "end" }, "TPM · LOG"));
  svg.appendChild(svgEl("text", { class: "icon-animation-curve-tick", x: chart.left - 5, y: chart.top + 3, "text-anchor": "end" }, ICON_ANIMATION_MAX_FPS.toFixed(1)));
  svg.appendChild(svgEl("text", { class: "icon-animation-curve-tick", x: chart.left - 5, y: chart.bottom + 3, "text-anchor": "end" }, ICON_ANIMATION_MIN_FPS.toFixed(1)));
  for (const tickTPM of ICON_ANIMATION_TPM_TICKS) {
    const x = chart.left + iconAnimationTPMToRatio(tickTPM) * (chart.right - chart.left);
    const anchor = tickTPM === ICON_ANIMATION_MIN_TPM
      ? "start"
      : tickTPM === ICON_ANIMATION_MAX_TPM ? "end" : "middle";
    svg.appendChild(svgEl("text", {
      class: "icon-animation-curve-tick",
      x,
      y: chart.bottom + 15,
      "text-anchor": anchor,
    }, formatIconAnimationTPM(tickTPM)));
  }

  const line = svgEl("polyline", { class: "icon-animation-curve-line", points: "" });
  svg.appendChild(line);
  const handles = [];
  const readouts = curve.map((point, index) => el("span", {
    class: "icon-animation-curve-readout",
    dataset: { curveReadoutIndex: String(index) },
  },
    el("strong", {}, point.fps.toFixed(1)),
    el("small", { title: `${point.tpm} TPM` }, `${formatIconAnimationTPM(point.tpm)} TPM`),
  ));

  let activeIndex = -1;
  let activePointerID = null;
  const paint = () => {
    const positions = curve.map(iconAnimationCurvePosition);
    line.setAttribute("points", positions.map((position) => `${position.x.toFixed(1)},${position.y.toFixed(1)}`).join(" "));
    handles.forEach((handle, index) => {
      const point = curve[index];
      const position = positions[index];
      handle.setAttribute("transform", `translate(${position.x.toFixed(1)} ${position.y.toFixed(1)})`);
      handle.setAttribute("aria-valuenow", point.fps.toFixed(1));
      handle.setAttribute("aria-valuetext", `${point.tpm} TPM, ${point.fps.toFixed(1)} FPS`);
      handle.setAttribute("aria-label", t("settings.curvePointAria", {
        index: index + 1,
        tpm: point.tpm,
        fps: point.fps.toFixed(1),
      }));
      handle.classList.toggle("is-active", index === activeIndex);
      readouts[index].children[0].textContent = point.fps.toFixed(1);
      readouts[index].children[1].textContent = `${formatIconAnimationTPM(point.tpm)} TPM`;
      readouts[index].children[1].setAttribute("title", `${point.tpm} TPM`);
      readouts[index].classList.toggle("is-active", index === activeIndex);
    });
  };

  const updateFromPointer = (event) => {
    if (activeIndex < 0) return;
    const rect = svg.getBoundingClientRect();
    if (!rect || rect.width <= 0 || rect.height <= 0) return;
    const x = (event.clientX - rect.left) * (chart.width / rect.width);
    const y = (event.clientY - rect.top) * (chart.height / rect.height);
    const nextTPM = iconAnimationRatioToTPM((x - chart.left) / (chart.right - chart.left));
    const nextFPS = ICON_ANIMATION_MAX_FPS
      - ((y - chart.top) / (chart.bottom - chart.top)) * (ICON_ANIMATION_MAX_FPS - ICON_ANIMATION_MIN_FPS);
    curve = iconAnimationCurvePointDraft(curve, activeIndex, nextTPM, nextFPS);
    paint();
  };

  const finishPointer = (event) => {
    if (activeIndex < 0) return;
    const handle = handles[activeIndex];
    if (activePointerID !== null && typeof handle?.releasePointerCapture === "function") {
      try {
        handle.releasePointerCapture(activePointerID);
      } catch (_) {
        // Pointer capture can already be released when WebKit sends cancel.
      }
    }
    activeIndex = -1;
    activePointerID = null;
    paint();
    persistSettings({ status_icon_animation_curve: curve.map((point) => ({ ...point })) });
    event?.preventDefault?.();
  };

  curve.forEach((point, index) => {
    const handle = svgEl("g", {
      class: "icon-animation-curve-point",
      tabindex: "0",
      role: "slider",
      "aria-valuemin": ICON_ANIMATION_MIN_FPS,
      "aria-valuemax": ICON_ANIMATION_MAX_FPS,
      dataset: { curvePointIndex: String(index) },
    },
      svgEl("circle", { class: "icon-animation-curve-hit", cx: 0, cy: 0, r: 14 }),
      svgEl("circle", { class: "icon-animation-curve-dot", cx: 0, cy: 0, r: 5.5 }),
    );
    handle.addEventListener("pointerdown", (event) => {
      activeIndex = index;
      activePointerID = event.pointerId;
      if (typeof handle.setPointerCapture === "function") handle.setPointerCapture(event.pointerId);
      updateFromPointer(event);
      paint();
      event.preventDefault();
    });
    handle.addEventListener("keydown", (event) => {
      if (!["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(event.key)) return;
      const tpmRatioStep = event.shiftKey ? 0.05 : 0.01;
      const fpsStep = event.shiftKey ? 0.5 : 0.1;
      let nextTPM = curve[index].tpm;
      let nextFPS = curve[index].fps;
      if (event.key === "ArrowLeft") {
        nextTPM = iconAnimationRatioToTPM(iconAnimationTPMToRatio(nextTPM) - tpmRatioStep);
      }
      if (event.key === "ArrowRight") {
        nextTPM = iconAnimationRatioToTPM(iconAnimationTPMToRatio(nextTPM) + tpmRatioStep);
      }
      if (event.key === "ArrowUp") nextFPS += fpsStep;
      if (event.key === "ArrowDown") nextFPS -= fpsStep;
      curve = iconAnimationCurvePointDraft(curve, index, nextTPM, nextFPS);
      activeIndex = index;
      paint();
      persistSettings({ status_icon_animation_curve: curve.map((item) => ({ ...item })) });
      event.preventDefault();
    });
    handles.push(handle);
    svg.appendChild(handle);
  });
  svg.addEventListener("pointermove", (event) => {
    if (activeIndex < 0 || (activePointerID !== null && event.pointerId !== activePointerID)) return;
    updateFromPointer(event);
    event.preventDefault();
  });
  svg.addEventListener("pointerup", finishPointer);
  svg.addEventListener("pointercancel", finishPointer);
  paint();

  return el("div", { class: "icon-animation-curve-editor", dataset: { region: "icon-animation-curve" } },
    el("div", { class: "icon-animation-curve-header" },
      options.showTitle === false ? null : el("strong", {}, t("settings.speedCurve")),
      el("button", {
        type: "button",
        class: "icon-animation-curve-reset",
        onClick: () => persistSettings({ status_icon_animation_curve: defaultIconAnimationCurve() }),
      }, t("settings.resetCurve")),
    ),
    el("p", { class: "settings-help" }, t("settings.speedCurveHelp")),
    svg,
    el("div", { class: "icon-animation-curve-readouts" }, readouts),
    el("button", {
      type: "button",
      class: `icon-animation-curve-preview${state.iconAnimationPreviewActive ? " is-active" : ""}`,
      disabled: state.iconAnimationPreviewBusy,
      "aria-pressed": state.iconAnimationPreviewActive ? "true" : "false",
      "aria-busy": state.iconAnimationPreviewBusy ? "true" : null,
      dataset: { action: "preview-icon-animation" },
      onClick: () => setIconAnimationPreview(!state.iconAnimationPreviewActive),
    }, t(state.iconAnimationPreviewActive ? "settings.stopPreview" : "settings.previewCurve")),
    el("p", { class: "settings-help icon-animation-curve-preview-help" }, t("settings.previewCurveHelp")),
  );
}

function renderStatusIconAnimationSettings(settings) {
  return renderSettingsToggle(
    "status_icon_animation_enabled",
    settings.status_icon_animation_enabled === true,
    "settings.iconMotion",
    "settings.iconShakeHelp",
  );
}

function renderIntegrationSubmodule(key, titleKey, open, content, onToggle) {
  const module = el("details", {
    class: "settings-nested-disclosure",
    open,
    dataset: { settingsSubDisclosure: key },
  },
    el("summary", { class: "settings-nested-disclosure-summary" }, t(titleKey)),
    el("div", { class: "settings-nested-disclosure-content" }, content),
  );
  module.addEventListener("toggle", () => onToggle(module.open));
  return module;
}

function renderIntegrationsSection(settings) {
  const motionCurve = renderIntegrationSubmodule(
    "icon-motion-curve",
    "settings.speedCurve",
    state.iconMotionCurveOpen,
    renderIconAnimationCurveEditor(settings, { showTitle: false }),
    (open) => {
      state.iconMotionCurveOpen = open;
    },
  );
  const colorScale = renderIntegrationSubmodule(
    "icon-color-scale",
    "settings.iconHeatColorMode",
    state.iconColorScaleOpen,
    renderStatusIconSettings(settings),
    (open) => {
      state.iconColorScaleOpen = open;
    },
  );
  const section = el("details", {
    class: "drawer-section settings-disclosure",
    open: state.integrationsOpen,
    dataset: { settingsDisclosure: "integrations" },
  },
    el("summary", { class: "settings-disclosure-summary" },
      el("span", { class: "settings-disclosure-title" }, t("settings.integrations")),
    ),
    el("div", { class: "settings-card settings-disclosure-content" },
      motionCurve,
      el("div", { class: "settings-divider" }),
      colorScale,
      el("div", { class: "settings-divider" }),
      el("label", { class: "field" },
        el("span", {}, t("settings.claudeApiMode")),
        (() => {
          const s = el("select", { dataset: { setting: "plan_claude_api_mode" } },
            el("option", { value: "off" }, t("settings.off")),
            el("option", { value: "env" }, t("settings.envToken")),
          );
          s.value = settings.plan_claude_api_mode || "off";
          return s;
        })(),
      ),
      el("p", { class: "settings-help" }, t("settings.envModeHelp")),
      el("label", { class: "field" },
        el("span", {}, t("settings.antigravityBaseUrl")),
        (() => { const i = el("input", { type: "url", placeholder: "https://127.0.0.1:27015", dataset: { setting: "plan_antigravity_base_url" } }); i.value = settings.plan_antigravity_base_url || ""; return i; })(),
      ),
      el("label", { class: "field" },
        el("span", {}, t("settings.antigravityCsrf")),
        (() => { const i = el("input", { type: "password", autocomplete: "off", placeholder: settings.plan_antigravity_csrf_token_set ? t("settings.activeToken") : t("settings.manualToken"), dataset: { setting: "plan_antigravity_csrf_token" } }); i.value = ""; return i; })(),
      ),
      settings.plan_antigravity_csrf_token_set
        ? el("button", { type: "button", class: "settings-command-btn", dataset: { action: "clear-antigravity-csrf" } }, t("settings.clearAntigravityCsrf"))
        : null,
      el("p", { class: "settings-help" }, t("settings.antigravityManualHelp")),
      renderSettingsToggle(
        "plan_antigravity_local_discovery",
        settings.plan_antigravity_local_discovery !== false,
        "settings.antigravityDiscovery",
        "settings.antigravityDiscoveryHelp",
      ),
      el("button", { type: "button", class: "settings-command-btn", dataset: { action: "open-diagnostics" } }, t("settings.openDiagnostics")),
    ),
  );
  section.addEventListener("toggle", () => {
    state.integrationsOpen = section.open;
  });
  return section;
}

function renderThemeSwatchPicker(settings) {
  const active = normalizeVisualThemeId(settings?.visual_theme) === "legacy"
    ? "default"
    : normalizeVisualThemeId(settings?.visual_theme);
  return el("div", { class: "theme-swatch-grid", role: "group", "aria-label": t("settings.visualTheme") },
    VISUAL_THEMES.map((theme) => {
      const swatch = theme.swatch || {};
      const label = visualThemeLabel(theme);
      return el("button", {
        type: "button",
        class: "theme-swatch-btn",
        dataset: { visualThemeSwatch: theme.value },
        "aria-pressed": active === theme.value ? "true" : "false",
        title: label,
      },
        el("span", {
          class: "theme-swatch-chip",
          "aria-hidden": "true",
          style: {
            "--swatch-bg": swatch.bg || "#171d26",
            "--swatch-accent": swatch.accent || "#45d9b7",
            "--swatch-soft": swatch.soft || "#f6ad66",
            "--swatch-bg-light": swatch.bgLight || "#ffffff",
            "--swatch-accent-light": swatch.accentLight || "#007e70",
            "--swatch-soft-light": swatch.softLight || "#f2a452",
          },
        },
          el("span", { class: "theme-swatch-dot" }),
          el("span", { class: "theme-swatch-dot is-secondary" }),
        ),
        el("span", { class: "theme-swatch-name" }, label),
      );
    }),
  );
}

function renderProxySettingsSection() {
  if (document.documentElement?.dataset?.proxyAvailable !== "1") return null;
  const status = document.documentElement?.dataset?.proxyStatus ?? "0";
  const stateLabel = t(`proxy.state.${status}`) || t("proxy.state.0");
  return el("section", { class: "drawer-section", dataset: { section: "proxy-manager" } },
    el("h3", {}, t("settings.proxy")),
    el("div", { class: "settings-card" },
      el("button", {
        type: "button",
        class: "settings-proxy-btn",
        dataset: { action: "open-proxy-manager", proxyStatus: status },
      },
        el("span", { class: "settings-proxy-lead" },
          el("span", { class: "settings-proxy-icon", "aria-hidden": "true" },
            svgEl("svg", { width: "14", height: "14", viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "stroke-width": "1.9", "stroke-linecap": "round", "stroke-linejoin": "round" },
              svgEl("path", { d: "M12 3 4 7l8 4 8-4-8-4Z" }),
              svgEl("path", { d: "m4 12 8 4 8-4" }),
              svgEl("path", { d: "m4 17 8 4 8-4" }),
            ),
          ),
          el("span", { class: "settings-proxy-copy" },
            el("strong", {}, t("settings.proxyTitle")),
            el("small", {}, t("settings.proxyHelp")),
          ),
        ),
        el("span", { class: "settings-proxy-trail" },
          el("span", { class: "settings-proxy-dot", "aria-hidden": "true" }),
          el("span", { dataset: { bind: "settings-proxy-state" } }, stateLabel),
          svgEl("svg", { width: "10", height: "10", viewBox: "0 0 12 12", fill: "none", stroke: "currentColor", "stroke-width": "1.6", "aria-hidden": "true" },
            svgEl("path", { d: "m4 2 4 4-4 4" }),
          ),
        ),
      ),
    ),
  );
}

function renderSettingsDrawer(settings) {
  if (settings) state.settings = settings;
  const drawer = document.querySelector('[data-region="settings"]');
  drawer.innerHTML = "";

  const header = el("div", { class: "settings-header" },
    el("button", {
      type: "button",
      class: "settings-nav-btn",
      dataset: { action: "close-settings" },
      title: t("settings.back"),
      "aria-label": t("settings.back"),
    }, "‹"),
    el("strong", {}, t("settings.title")),
    el("span", {
      class: `settings-save-status${state.settingsStatus ? "" : " hidden"}`,
      dataset: { bind: "settings-save-status" },
    }, state.settingsStatus),
  );
  drawer.appendChild(header);

  drawer.appendChild(renderStatusBarQuickControls(settings));

  drawer.appendChild(el("section", { class: "drawer-section" },
    el("h3", {}, t("settings.appearance")),
    el("div", { class: "settings-card appearance-settings-card" },
      el("label", { class: "field" },
        el("span", {}, t("settings.appearanceTheme")),
        (() => {
          const s = el("select", { dataset: { setting: "theme" } },
            el("option", { value: "system" }, t("settings.theme.system")),
            el("option", { value: "light" }, t("settings.theme.light")),
            el("option", { value: "dark" }, t("settings.theme.dark")),
          );
          s.value = settings.theme || "system";
          return s;
        })(),
      ),
      el("label", { class: "field" },
        el("span", {}, t("settings.visualDesign")),
        (() => {
          const s = el("select", { dataset: { setting: "visual_design" } },
            VISUAL_DESIGNS.map((design) => el("option", { value: design.value }, visualDesignLabel(design))),
          );
          s.value = normalizeVisualDesignId(settings.visual_design, settings.visual_theme);
          return s;
        })(),
      ),
      el("label", { class: "field" },
        el("span", {}, t("settings.visualTheme")),
        (() => {
          const s = el("select", { dataset: { setting: "visual_theme" } },
            VISUAL_THEMES.map((theme) => el("option", { value: theme.value }, visualThemeLabel(theme))),
          );
          s.value = normalizeVisualThemeId(settings.visual_theme) === "legacy" ? "default" : (settings.visual_theme || "default");
          return s;
        })(),
      ),
      renderThemeSwatchPicker(settings),
      el("label", { class: "field" },
        el("span", {}, t("settings.language")),
        (() => {
          const s = el("select", { dataset: { setting: "language" } },
            MENUBAR_LANGUAGES.map((language) => el("option", { value: language.value }, language.label)),
          );
          s.value = languageId(settings);
          return s;
        })(),
      ),
      renderSettingsToggle(
        "home_heatmap_enabled",
        settings.home_heatmap_enabled !== false,
        "settings.dailyHeatmap",
        "settings.dailyHeatmapHelp",
      ),
      renderStatusIconAnimationSettings(settings),
      renderSettingsToggle(
        "surface_mode",
        surfaceModeKeepsDesktop(settings),
        "settings.keepOnDesktop",
        "settings.keepOnDesktopHelp",
      ),
      renderSettingsToggle(
        "launch_at_login",
        settings.launch_at_login === true,
        "settings.launchAtLogin",
        "settings.launchAtLoginHelp",
      ),
      renderSettingsToggle(
        "popover_hotkey_enabled",
        settings.popover_hotkey_enabled === true,
        "settings.hotkeyEnabled",
        "settings.hotkeyEnabledHelp",
      ),
      settings.popover_hotkey_enabled === true
        ? el("label", { class: "field popover-hotkey-field" },
          el("span", {}, t("settings.hotkeyInput")),
          (() => {
            const input = el("input", {
              type: "text",
              inputmode: "text",
              autocomplete: "off",
              spellcheck: "false",
              placeholder: "Cmd+Shift+K",
              dataset: { setting: "popover_hotkey" },
            });
            input.value = settings.popover_hotkey || "Cmd+Shift+K";
            return input;
          })(),
        )
        : null,
    ),
  ));

  const statusCard = el("div", { class: "settings-card" },
    el("div", { class: "settings-options" }, STATUS_BAR_MODES.map((mode) => renderStatusModeOption(settings, mode))),
    el("div", { class: "settings-divider" }),
    titleModeIncludesTokens(settings) ? renderTokenMetricPicker(settings) : null,
    titleModeIncludesPlans(settings) ? renderPlanQuotaPicker(settings) : null,
    el("div", { class: "settings-preview" },
      el("span", {}, t("settings.preview")),
      el("strong", {}, statusPreviewText(settings)),
    ),
  );
  drawer.appendChild(el("section", { class: "drawer-section" },
    el("h3", {}, t("settings.statusBarDisplay")),
    statusCard,
  ));

  drawer.appendChild(renderProviderOrder(settings));

  drawer.appendChild(el("section", { class: "drawer-section" },
    el("h3", {}, t("settings.data")),
    el("div", { class: "settings-card" },
      el("label", { class: "field" },
        el("span", {}, t("settings.snapshotRefresh")),
        (() => { const i = el("input", { type: "number", min: MIN_REFRESH_SECONDS, max: MAX_REFRESH_SECONDS, step: 30, dataset: { setting: "refresh_seconds" } }); i.value = settings.refresh_seconds || 300; return i; })(),
      ),
    ),
  ));

  const proxySection = renderProxySettingsSection();
  if (proxySection) drawer.appendChild(proxySection);

  drawer.appendChild(renderIntegrationsSection(settings));

  applyDocumentThemes(settings);
  document.querySelectorAll('[data-segment]').forEach((btn) => {
    const seg = btn.dataset.segment;
    const target = seg === "title-mode" ? settings.title_mode : settings.width_mode;
    btn.setAttribute("aria-pressed", btn.dataset.value === target ? "true" : "false");
  });
  applySettingsBusyState();
}

function renderSettingsIfOpen(settings) {
  if (!settings) return;
  applyDocumentThemes(settings);
  if (state.drawerOpen) renderSettingsDrawerPreservingPosition(settings);
}

function surfaceModeKeepsDesktop(settings = state.settings) {
  return String(settings?.surface_mode || "popover") === "desktop_floating";
}

function renderSettingsToggle(setting, checked, titleKey, helpKey) {
  return el("label", { class: "field field-checkbox settings-toggle" },
    el("input", {
      type: "checkbox",
      class: "settings-switch",
      dataset: { setting },
      checked,
    }),
    el("span", {},
      el("strong", {}, t(titleKey)),
      helpKey ? el("small", {}, t(helpKey)) : null,
    ),
  );
}

function setDrawerOpen(open) {
  const wasOpen = state.drawerOpen;
  if (open && !wasOpen) {
    state.settingsFocusRestore = document.activeElement;
    state.integrationsOpen = false;
    state.iconMotionCurveOpen = false;
    state.iconColorScaleOpen = false;
  }
  state.drawerOpen = open;
  const drawer = document.querySelector('[data-region="settings"]');
  if (!drawer) return;
  if (open && state.settings) renderSettingsDrawer(state.settings);
  drawer.classList.toggle("hidden", !open);
  drawer.setAttribute("aria-hidden", open ? "false" : "true");
  drawer.toggleAttribute("inert", !open);
  if (open) {
    const body = document.querySelector('[data-region="body-scroll"]');
    if (body) {
      body.scrollTop = 0;
      body.scrollLeft = 0;
      window.requestAnimationFrame?.(() => {
        body.scrollTop = 0;
        body.scrollLeft = 0;
      });
    }
    drawer.scrollTop = 0;
    hideHeatmapTooltip();
    hideContextMenu();
    window.requestAnimationFrame?.(() => drawer.querySelector('[data-action="close-settings"]')?.focus?.());
  } else if (wasOpen) {
    const target = state.settingsFocusRestore?.focus ? state.settingsFocusRestore : document.querySelector('[data-action="settings"]');
    state.settingsFocusRestore = null;
    window.requestAnimationFrame?.(() => target?.focus?.());
  }
  document.querySelector(".menubar-panel")?.classList.toggle("is-settings-open", open);
  const btn = document.querySelector('[data-action="settings"]');
  if (btn) btn.setAttribute("aria-pressed", open ? "true" : "false");
  window.dispatchEvent(new Event("decadeContentChanged"));
}

function settingsControlFocusSelector(active) {
  if (!active) return null;
  if (active.dataset?.setting) {
    return `[data-setting="${cssEscape(active.dataset.setting)}"]${active.dataset.value ? `[data-value="${cssEscape(active.dataset.value)}"]` : ""}`;
  }
  if (active.dataset?.segment) {
    return `[data-segment="${cssEscape(active.dataset.segment)}"][data-value="${cssEscape(active.dataset.value || "")}"]`;
  }
  if (active.dataset?.statusMode) {
    return `[data-status-mode="${cssEscape(active.dataset.statusMode)}"]`;
  }
  if (active.dataset?.role) {
    const value = active.value || active.dataset.value || "";
    const index = active.dataset.index || "";
    return `[data-role="${cssEscape(active.dataset.role)}"]`
      + (value ? `[value="${cssEscape(value)}"]` : "")
      + (index ? `[data-index="${cssEscape(index)}"]` : "");
  }
  if (active.dataset?.providerDrag) {
    return `[data-provider-drag="${cssEscape(active.dataset.providerDrag)}"]`;
  }
  if (active.dataset?.providerMove && active.dataset?.providerId) {
    return `[data-provider-move="${cssEscape(active.dataset.providerMove)}"][data-provider-id="${cssEscape(active.dataset.providerId)}"]`;
  }
  return null;
}

function settingsControlDraft(active) {
  if (!active?.dataset?.setting) return null;
  const tag = String(active.tagName || "").toLowerCase();
  if (!["input", "select", "textarea"].includes(tag)) return null;
  return {
    value: active.value,
    checked: active.type === "checkbox" ? Boolean(active.checked) : null,
    selectionStart: Number.isInteger(active.selectionStart) ? active.selectionStart : null,
    selectionEnd: Number.isInteger(active.selectionEnd) ? active.selectionEnd : null,
  };
}

function restoreSettingsControlDraft(control, draft) {
  if (!control || !draft) return;
  if (draft.checked !== null) control.checked = draft.checked;
  if (draft.value !== undefined) control.value = draft.value;
  if (
    draft.selectionStart !== null
    && draft.selectionEnd !== null
    && typeof control.setSelectionRange === "function"
  ) {
    try {
      control.setSelectionRange(draft.selectionStart, draft.selectionEnd);
    } catch (_) {
      // Some input types do not expose a selectable text range.
    }
  }
}

function renderSettingsDrawerPreservingPosition(settings) {
  const drawer = document.querySelector('[data-region="settings"]');
  const scrollTop = drawer?.scrollTop || 0;
  const active = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const selector = settingsControlFocusSelector(active);
  const draft = settingsControlDraft(active);
  renderSettingsDrawer(settings);
  if (drawer) drawer.scrollTop = scrollTop;
  if (selector) {
    const restored = document.querySelector(selector);
    restoreSettingsControlDraft(restored, draft);
    restored?.focus?.({ preventScroll: true });
  }
}

// --- Network ----------------------------------------------------------

async function fetchSnapshot(force = false, savedSettings = null) {
  if ((state.inflight || state.settingsSaving) && !force) return false;
  if (window.__DECADE_TEST_SNAPSHOT) {
    const testSnapshot = cloneSettings(window.__DECADE_TEST_SNAPSHOT);
    testSnapshot.settings = state.settings || testSnapshot.settings;
    paintSnapshot(testSnapshot);
    return true;
  }
  const requestSeq = ++state.snapshotRequestSeq;
  const settingsSeq = state.settingsSeq;
  state.inflight = true;
  updateInflightControls();
  let ok = false;
  try {
    const url = `./api/snapshot${force ? "?force=1" : ""}`;
    const res = await fetchWithTimeout(url, { credentials: "same-origin" }, SNAPSHOT_TIMEOUT_MS);
    if (!res.ok) throw statusError("snapshot", res.status);
    const snapshot = await res.json();
    if (!isCurrentSnapshotResponse(requestSeq, settingsSeq)) return false;
    // A post-save refresh may still carry the preceding cached settings.
    if (savedSettings) snapshot.settings = cloneSettings(savedSettings);
    paintSnapshot(snapshot);
    clearSnapshotRetry();
    ok = true;
  } catch (err) {
    if (!isCurrentSnapshotResponse(requestSeq, settingsSeq)) return false;
    // Never log the response body or URL - status code is enough for
    // diagnostics and avoids leaking auth-bearing query strings.
    if (err && err.status) console.warn("snapshot error", err.status);
    else console.warn("snapshot error");
    if (state.snapshot === null) renderColdStartError(err);
    else {
      const snapshotMs = snapshotGeneratedAtMs(state.snapshot);
      const stale = isSnapshotQuotaStale(snapshotMs);
      const subtitle = document.querySelector('[data-bind="subtitle"]');
      if (subtitle) {
        subtitle.textContent = stale
          ? t("snapshot.staleRefreshFailed")
          : t("snapshot.refreshFailedCached");
      }
      // If the warm snapshot is now older than STALE_SNAPSHOT_MS, demote
      // the visible meters so the user reads "this is stale" instead of
      // assuming the displayed numbers are fresh. Without this, a long-
      // running outage would leave a 5-minute-old snapshot rendered as
      // if it were live.
      if (stale) {
        renderProviders(state.snapshot.plans, Date.now(), true, state.snapshot.other_tools);
      }
      updateAuthRecoveryRefresh(state.snapshot);
      scheduleSnapshotRetry();
    }
  } finally {
    if (requestSeq === state.snapshotRequestSeq) {
      state.inflight = false;
      updateInflightControls();
      updateAuthRecoveryRefresh(state.snapshot);
    }
  }
  return ok;
}

async function refreshAndReport() {
  if (state.inflight || state.settingsSaving) return false;
  if (Date.now() < Number(state.refreshRetryBlockedUntil || 0)) return false;
  if (window.__DECADE_TEST_SNAPSHOT) {
    const testSnapshot = cloneSettings(window.__DECADE_TEST_SNAPSHOT);
    testSnapshot.settings = state.settings || testSnapshot.settings;
    paintSnapshot(testSnapshot);
    showToast(t("toast.testSnapshot"), 1200, "success");
    return true;
  }
  const baselineMs = snapshotGeneratedAtMs(state.snapshot);
  const requestedPeriod = currentDashboardPeriod();
  const requestSeq = ++state.snapshotRequestSeq;
  const settingsSeq = state.settingsSeq;
  state.inflight = true;
  updateInflightControls();
  let ok = false;
  try {
    const res = await fetchWithTimeout("./api/refresh", {
      method: "POST",
      credentials: "same-origin",
    }, REFRESH_TIMEOUT_MS);
    if (!res.ok) throw statusError("refresh", res.status);
    const payload = await res.json();
    if (!isCurrentSnapshotResponse(requestSeq, settingsSeq)) return false;
    const snapshot = payload.snapshot || payload;
    paintSnapshot(snapshot);
    if (dashboardPeriodMissing(state.snapshot, requestedPeriod)) scheduleDashboardPeriodRetry(requestedPeriod);
    if (payload.report_status === "running" || payload.report_status === "deferred") {
      showToast(payload.report_message || t("toast.reportRunning"), 4000, "warning");
      blockRefreshRetry(
        payload.report_retry_after_ms || 30000,
        payload.report_status === "running",
        baselineMs,
        requestedPeriod,
      );
    } else if (payload.report_status === "failed") {
      showToast(payload.report_message || t("toast.reportFailed"), 4000, "error");
      if (String(payload.report_message || "").toLowerCase().includes("already running")) {
        blockRefreshRetry(10000, true, baselineMs, requestedPeriod);
      }
    } else {
      showToast(t("toast.usageReported"), 1800, "success");
      schedulePostReportSnapshotRefresh(baselineMs, 0, requestedPeriod);
      const refreshBtn = document.querySelector('[data-action="refresh"]');
      refreshBtn?.classList.add("is-success");
      window.setTimeout(() => refreshBtn?.classList.remove("is-success"), 1600);
    }
    ok = true;
  } catch (err) {
    if (!isCurrentSnapshotResponse(requestSeq, settingsSeq)) return false;
    if (err && err.status) console.warn("refresh error", err.status);
    else console.warn("refresh error");
    if (state.snapshot === null) renderColdStartError(err);
    else {
      const timedOut = err && err.name === "AbortError";
      const subtitle = document.querySelector('[data-bind="subtitle"]');
      if (subtitle) {
        subtitle.textContent = timedOut
          ? t("snapshot.reportRunningCached")
          : t("snapshot.refreshFailedCached");
      }
      showToast(
        timedOut ? t("toast.reportRunning") : t("toast.refreshFailed"),
        4000,
        timedOut ? "warning" : "error",
      );
      if (timedOut) blockRefreshRetry(30000, true);
      const snapshotMs = snapshotGeneratedAtMs(state.snapshot);
      if (isSnapshotQuotaStale(snapshotMs)) {
        renderProviders(state.snapshot.plans, Date.now(), true, state.snapshot.other_tools);
      }
      updateAuthRecoveryRefresh(state.snapshot);
    }
  } finally {
    if (requestSeq === state.snapshotRequestSeq) {
      state.inflight = false;
      updateInflightControls();
      updateAuthRecoveryRefresh(state.snapshot);
    }
  }
  return ok;
}

async function runGachaDaily() {
  if (state.inflight || state.settingsSaving) return false;
  const btn = document.querySelector('[data-action="daily"]');
  if (btn?.classList.contains("is-loading")) return false;
  const requestSeq = ++state.snapshotRequestSeq;
  state.inflight = true;
  updateInflightControls();
  btn?.classList.add("is-loading");
  btn?.setAttribute("aria-busy", "true");
  if (btn) btn.title = t("action.dailyRunning");
  if (btn) btn.setAttribute("aria-label", t("action.dailyRunning"));
  let ok = false;
  try {
    const res = await fetchWithTimeout("./api/gacha-daily", {
      method: "POST",
      credentials: "same-origin",
    }, GACHA_DAILY_TIMEOUT_MS);
    if (!res.ok) throw statusError("gacha-daily", res.status);
    const payload = await res.json();
    const status = String(payload.status || "");
    const message = payload.message || "";
    if (status === "running") {
      showToast(message || t("toast.dailyRunning"), 4000, "warning");
    } else if (status === "failed") {
      showToast(t("toast.dailyFailed", { message: message || "unknown error" }), 4000, "error");
    } else {
      const tickets = Number(payload?.result?.tasks?.ticketsClaimed || 0);
      if (tickets > 0) {
        showToast(t("toast.dailyDone", { count: String(tickets) }), 2600, "success");
      } else {
        showToast(t("toast.dailyDoneNoTickets"), 1800, "success");
      }
      ok = true;
    }
  } catch (err) {
    const timedOut = err && err.name === "AbortError";
    showToast(
      timedOut ? t("toast.dailyRunning") : t("toast.dailyFailed", { message: err && err.message ? err.message : "network error" }),
      4000,
      timedOut ? "warning" : "error",
    );
  } finally {
    if (requestSeq === state.snapshotRequestSeq) {
      state.inflight = false;
      updateInflightControls();
    }
    btn?.classList.remove("is-loading");
    btn?.removeAttribute("aria-busy");
    if (btn) btn.title = t("action.daily");
    if (btn) btn.setAttribute("aria-label", t("action.daily"));
  }
  return ok;
}

function scheduleOpenRefresh(
  attempt = 0,
  baselineMs = state.openRefreshBaselineMs || snapshotGeneratedAtMs(state.snapshot),
  baselineHasData = snapshotHasOpenRefreshData(state.snapshot),
) {
  if (!state.popoverVisible) return;
  state.openRefreshBaselineMs = baselineMs || 0;
  if (state.openRefreshTimer) {
    window.clearTimeout(state.openRefreshTimer);
    state.openRefreshTimer = null;
  }
  const delays = [180, 900, 2200];
  const delay = delays[Math.min(attempt, delays.length - 1)];
  state.openRefreshTimer = window.setTimeout(() => {
    state.openRefreshTimer = null;
    if (!state.popoverVisible) return;
    if (state.inflight || state.settingsSaving) {
      if (attempt < delays.length - 1) scheduleOpenRefresh(attempt + 1, baselineMs, baselineHasData);
      return;
    }
    const currentHasData = snapshotHasOpenRefreshData(state.snapshot);
    const shouldForce = attempt === delays.length - 1
      && (
        !currentHasData
        || (Boolean(baselineMs) && snapshotGeneratedAtMs(state.snapshot) <= baselineMs)
      );
    fetchSnapshot(shouldForce).then((ok) => {
      if (!state.popoverVisible) return;
      if (ok) {
        const updatedMs = snapshotGeneratedAtMs(state.snapshot);
        const hasData = snapshotHasOpenRefreshData(state.snapshot);
        scheduleSnapshotRefresh();
        if (hasData && (!baselineHasData || !baselineMs || updatedMs > baselineMs)) {
          state.openRefreshBaselineMs = 0;
          return;
        }
      }
      if (attempt < delays.length - 1) scheduleOpenRefresh(attempt + 1, baselineMs, baselineHasData);
    });
  }, delay);
}

function updateIconAnimationPreviewControl() {
  const button = document.querySelector('[data-action="preview-icon-animation"]');
  if (!button) return;
  const active = state.iconAnimationPreviewActive;
  const busy = state.iconAnimationPreviewBusy || state.settingsSaving;
  button.textContent = t(active ? "settings.stopPreview" : "settings.previewCurve");
  button.classList.toggle("is-active", active);
  button.setAttribute("aria-pressed", active ? "true" : "false");
  button.toggleAttribute("disabled", busy);
  if (state.iconAnimationPreviewBusy) {
    button.setAttribute("aria-busy", "true");
  } else {
    button.removeAttribute("aria-busy");
  }
}

function clearIconAnimationPreviewTimer() {
  if (!state.iconAnimationPreviewTimer) return;
  window.clearTimeout(state.iconAnimationPreviewTimer);
  state.iconAnimationPreviewTimer = null;
}

async function setIconAnimationPreview(active) {
  if (state.iconAnimationPreviewBusy || state.settingsSaving) return false;
  const previousActive = state.iconAnimationPreviewActive;
  state.iconAnimationPreviewBusy = true;
  updateIconAnimationPreviewControl();
  let ok = false;
  try {
    const res = await fetchWithTimeout("./api/icon-animation-preview", {
      method: active ? "POST" : "DELETE",
      credentials: "same-origin",
    }, SETTINGS_TIMEOUT_MS);
    if (!res.ok) throw statusError("icon animation preview", res.status);
    const payload = await res.json();
    state.iconAnimationPreviewActive = Boolean(payload?.active);
    clearIconAnimationPreviewTimer();
    if (state.iconAnimationPreviewActive) {
      const duration = Math.max(1, Number(payload?.duration_ms) || ICON_ANIMATION_PREVIEW_DURATION_MS);
      state.iconAnimationPreviewTimer = window.setTimeout(() => {
        state.iconAnimationPreviewTimer = null;
        state.iconAnimationPreviewActive = false;
        updateIconAnimationPreviewControl();
      }, duration);
    }
    ok = true;
  } catch (err) {
    state.iconAnimationPreviewActive = previousActive;
    showToast(t("settings.previewUnavailable"), 3000, "error");
    if (err && err.status) console.warn("icon animation preview failed", err.status);
    else console.warn("icon animation preview failed");
  } finally {
    state.iconAnimationPreviewBusy = false;
    updateIconAnimationPreviewControl();
  }
  return ok;
}

async function persistSettings(patch) {
  if (!patch || typeof patch !== "object") return false;
  patch = normalizeSettingsPatchForSave(state.settings || {}, patch);
  if (!state.settingsPersisted) {
    state.settingsPersisted = cloneSettings(state.settings || {});
  }

  const heatmapKeys = ["home_heatmap_enabled", "language", "theme", "visual_design", "visual_theme"];
  const touchesHeatmap = (value) => heatmapKeys
    .some((key) => Object.prototype.hasOwnProperty.call(value || {}, key));
  const presentationKeys = ["language", "theme", "visual_theme"];
  const touchesPresentation = (value) => presentationKeys
    .some((key) => Object.prototype.hasOwnProperty.call(value || {}, key));
  const renderSettingsState = (settings, changedPatch) => {
    state.settings = settings;
    applyDocumentThemes(settings);
    if (touchesPresentation(changedPatch) && state.snapshot && !isLegacyVisualDesign()) {
      renderSummary(state.snapshot, aggregateStatus(state.snapshot.plans, settings), {
        suppressSecondaryMotion: true,
      });
      state.presentationSignature = dashboardPresentationSignature(state.snapshot);
    }
    if (touchesHeatmap(changedPatch) && state.snapshot) renderHomeHeatmap(state.snapshot);
    renderSettingsDrawerPreservingPosition(settings);
    applySettingsBusyState();
  };

  if (Object.prototype.hasOwnProperty.call(patch, "visual_theme")) state.randomVisualTheme = "";
  state.settingsSeq++;
  state.settingsPendingPatch = Object.assign({}, state.settingsPendingPatch || {}, patch);
  renderSettingsState(Object.assign({}, state.settings || {}, patch), patch);
  if (state.settingsSaving) return state.settingsSavePromise || Promise.resolve(true);

  state.settingsSaving = true;
  updateSettingsSaveStatus(t("settings.saving"));
  applySettingsBusyState();
  state.settingsSavePromise = (async () => {
    let savedAny = false;
    let failedAny = false;
    let reloadVisualDesign = false;

    try {
      while (state.settingsPendingPatch && Object.keys(state.settingsPendingPatch).length > 0) {
        const currentPatch = state.settingsPendingPatch;
        state.settingsPendingPatch = null;
        const persistedBefore = cloneSettings(state.settingsPersisted || {});
        const requestSettings = Object.assign({}, persistedBefore, currentPatch);
        try {
          const res = await fetchWithTimeout("./api/settings", {
            method: "PUT",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(requestSettings),
          }, SETTINGS_TIMEOUT_MS);
          if (!res.ok) throw await settingsSaveError(res);
          const saved = await res.json();
          state.settingsPersisted = cloneSettings(saved);
          reloadVisualDesign = reloadVisualDesign || visualDesignChanged(persistedBefore, saved, currentPatch);
          savedAny = true;
          renderSettingsState(
            Object.assign({}, saved, state.settingsPendingPatch || {}),
            Object.assign({}, currentPatch, state.settingsPendingPatch || {}),
          );
        } catch (err) {
          failedAny = true;
          state.settingsSeq++;
          renderSettingsState(
            Object.assign({}, persistedBefore, state.settingsPendingPatch || {}),
            Object.assign({}, currentPatch, state.settingsPendingPatch || {}),
          );
          showToast(err?.userMessage || t("settings.saveFailedToast"), 4000, "error");
          if (err && err.status) console.warn("settings save failed", err.status);
          else console.warn("settings save failed");
        }
      }
    } finally {
      state.settingsSaving = false;
      state.settingsSavePromise = null;
      applySettingsBusyState();
      updateInflightControls();
      updateSettingsSaveStatus(failedAny ? t("settings.saveFailed") : t("settings.saved"));
      scheduleSettingsSavedClear();
    }

    if (savedAny && reloadVisualDesign && !failedAny) {
      reloadForVisualDesignChange();
      return !failedAny;
    }
    if (savedAny) {
      const refreshed = await fetchSnapshot(true, state.settings);
      if (refreshed) scheduleSnapshotRefresh();
    }
    return !failedAny;
  })();
  return state.settingsSavePromise;
}

function clearAntigravityCSRF() {
  return persistSettings({
    plan_antigravity_csrf_token: "",
    plan_antigravity_csrf_token_set: false,
  });
}

function readSelectMulti(el) {
  return Array.from(el.selectedOptions).map((o) => o.value);
}

function settingsValueFromControl(control) {
  if (control?.dataset?.setting === "surface_mode" && control instanceof HTMLInputElement && control.type === "checkbox") {
    return control.checked ? "desktop_floating" : "popover";
  }
  if (control instanceof HTMLInputElement && control.type === "checkbox") return control.checked;
  if (control instanceof HTMLInputElement && control.type === "number") {
    const value = Number(control.value);
    return Number.isFinite(value) ? Math.trunc(value) : 0;
  }
  if (control instanceof HTMLSelectElement && control.multiple) return readSelectMulti(control);
  return control.value;
}

function persistControlSetting(control) {
  const key = control?.dataset?.setting;
  if (!key) return false;
  const value = settingsValueFromControl(control);

  if (key === "plan_short_provider") {
    const current = state.settings?.plan_short_selection || { provider: "auto", quota: "auto" };
    const next = { provider: value, quota: current.quota || "auto" };
    const allowed = (PLAN_QUOTAS_BY_PROVIDER[value] || []).map((q) => q.value);
    if (!allowed.includes(next.quota)) next.quota = "auto";
    return persistSettings({ plan_short_selection: next });
  }
  if (key === "plan_short_quota") {
    const current = state.settings?.plan_short_selection || { provider: "auto", quota: "auto" };
    return persistSettings({ plan_short_selection: { provider: current.provider || "auto", quota: value } });
  }
  if (key === "status_icon_heat_enabled") {
    if (typeof value !== "boolean") return false;
    return persistSettings({ status_icon_heat_enabled: value });
  }
  if (key === "status_icon_heat_quota_selection") {
    const rawKey = String(value || "");
    const next = parseSelectionKey(value);
    const nextKey = selectionKey(next);
    if (rawKey !== nextKey) return false;
    const options = statusIconHeatQuotaOptions(state.snapshot);
    if (!options.some((option) => selectionKey(option) === nextKey)) return false;
    return persistSettings({ status_icon_heat_quota_selection: next });
  }
  if (key === "status_icon_heat_color_mode") {
    if (!["theme", "custom"].includes(value)) return false;
    return persistSettings({ status_icon_heat_color_mode: value });
  }
  if (key.startsWith("status_icon_heat_color_")) {
    const stop = key.slice("status_icon_heat_color_".length);
    if (!["low", "medium", "high"].includes(stop)) return false;
    const nextColor = normalizeStatusIconHeatColor(value);
    if (!nextColor) return false;
    const scale = statusIconHeatColorScale(state.settings || {});
    scale[stop] = nextColor;
    return persistSettings({ status_icon_heat_color_scale: scale });
  }
  if (key === "status_icon_animation_enabled" && value === false && state.iconAnimationPreviewActive) {
    clearIconAnimationPreviewTimer();
    state.iconAnimationPreviewActive = false;
    setIconAnimationPreview(false);
  }
  return persistSettings({ [key]: value });
}

function updateTokenMetricSelection(metric, checked) {
  const combinedMode = state.settings?.title_mode === "combined";
  let current = titleTokenMetrics(state.settings || {});
  if (combinedMode && checked) {
    current = [metric];
  } else if (checked && !current.includes(metric)) {
    if (current.length >= MAX_LONG_SELECTIONS) return false;
    current = current.concat(metric);
  } else if (!checked) {
    current = current.filter((m) => m !== metric);
    if (current.length === 0) return false;
  }
  const combined = titleModeIncludesPlans(state.settings || {});
  const nextMode = combined ? "combined" : "token";
  return persistSettings({
    title_mode: nextMode,
    width_mode: combined || current.length > 1 ? "long" : "short",
    token_short_metric: current[0],
    token_long_metrics: current.slice(0, MAX_LONG_SELECTIONS),
  });
}

function updatePlanQuotaSelection(key, checked) {
  const combinedMode = state.settings?.title_mode === "combined";
  let current = titlePlanSelections(state.settings || {});
  const tokenModeIncluded = titleModeIncludesTokens(state.settings || {});
  const hasKey = new Set(current.map(selectionKey));
  if (combinedMode && checked) {
    current = [parseSelectionKey(key)];
  } else if (checked && !hasKey.has(key)) {
    if (current.length >= MAX_LONG_SELECTIONS) return false;
    current = current.concat(parseSelectionKey(key));
  } else if (!checked) {
    current = current.filter((sel) => selectionKey(sel) !== key);
  }
  if (current.length === 0) {
    if (!tokenModeIncluded) return false;
    return persistSettings({
      title_mode: "token",
      width_mode: titleTokenMetrics(state.settings || {}).length > 1 ? "long" : "short",
      plan_long_selections: [],
    });
  }
  const nextMode = tokenModeIncluded ? "combined" : "plan";
  return persistSettings({
    title_mode: nextMode,
    width_mode: tokenModeIncluded || current.length > 1 ? "long" : "short",
    plan_short_selection: current[0] || state.settings?.plan_short_selection || { provider: "auto", quota: "auto" },
    plan_long_selections: current.slice(0, MAX_LONG_SELECTIONS),
  });
}

function moveProviderInSettings(provider, direction) {
  const order = selectedProviderOrder(state.settings || {});
  const index = order.indexOf(provider);
  if (index < 0) return false;
  const nextIndex = direction === "up" ? index - 1 : index + 1;
  if (nextIndex < 0 || nextIndex >= order.length) return false;
  const next = order.slice();
  [next[index], next[nextIndex]] = [next[nextIndex], next[index]];
  return persistSettings(providerOrderSettingsPatch(next));
}

function reorderProviderInSettings(provider, targetProvider, placement) {
  if (!provider || !targetProvider || provider === targetProvider) return false;
  const order = selectedProviderOrder(state.settings || {});
  const from = order.indexOf(provider);
  if (from < 0) return false;
  const next = order.slice();
  next.splice(from, 1);
  let targetIndex = next.indexOf(targetProvider);
  if (targetIndex < 0) return false;
  if (placement === "after") targetIndex += 1;
  next.splice(targetIndex, 0, provider);
  if (next.join("|") === order.join("|")) return false;
  return persistSettings(providerOrderSettingsPatch(next));
}

function providerOrderSettingsPatch(nextOrder) {
  const settings = state.settings || {};
  const visible = visibleProviderSet(settings);
  const desired = desiredProviderSet(settings);
  const orderedVisible = nextOrder.filter((provider) => visible.has(provider));
  const orderedDesired = nextOrder.filter((provider) => desired.has(provider));
  return {
    provider_order: nextOrder,
    visible_providers: orderedVisible,
    provider_visible_base: orderedDesired,
    provider_visibility_overrides: Object.assign({}, settings.provider_visibility_overrides || {}),
  };
}

function clearProviderDragState(guardVisibility = false) {
  if (guardVisibility === true) {
    state.providerVisibilityGuardUntil = Date.now() + PROVIDER_DRAG_VISIBILITY_GUARD_MS;
  }
  state.draggingProvider = "";
  document.querySelectorAll(".provider-order-row").forEach((row) => {
    row.classList.remove("is-dragging", "is-drop-before", "is-drop-after");
    row.setAttribute("aria-grabbed", "false");
  });
}

function providerVisibilityInteractionGuarded() {
  return Date.now() < Number(state.providerVisibilityGuardUntil || 0);
}

function restoreProviderVisibilityInput(input) {
  if (!(input instanceof HTMLInputElement) || input.dataset.role !== "provider-visible") return;
  input.checked = visibleProviderSet(state.settings || {}).has(input.value);
}

function providerDropPlacement(row, clientY) {
  const rect = row.getBoundingClientRect();
  return clientY > rect.top + rect.height / 2 ? "after" : "before";
}

function updateProviderDropIndicator(row, placement) {
  document.querySelectorAll(".provider-order-row").forEach((item) => {
    if (item !== row) item.classList.remove("is-drop-before", "is-drop-after");
  });
  row.classList.toggle("is-drop-before", placement === "before");
  row.classList.toggle("is-drop-after", placement === "after");
}

function updateProviderVisibility(provider, checked) {
  const visible = desiredProviderSet(state.settings || {});
  if (checked) visible.add(provider);
  else visible.delete(provider);
  const visibleList = selectedProviderOrder(state.settings || {}).filter((p) => visible.has(p));
  const overrides = Object.assign({}, state.settings?.provider_visibility_overrides || {});
  overrides[provider] = checked === true;
  let selections = Array.isArray(state.settings?.plan_long_selections) ? state.settings.plan_long_selections.slice() : [];
  selections = selections.filter((sel) => sel.provider === "auto" || visible.has(sel.provider));
  const shortSelection = Object.assign({ provider: "auto", quota: "auto" }, state.settings?.plan_short_selection || {});
  if (shortSelection.provider !== "auto" && !visible.has(shortSelection.provider)) {
    shortSelection.provider = "auto";
    shortSelection.quota = "auto";
  }
  return persistSettings({
    visible_providers: visibleList,
    provider_visible_base: visibleList,
    provider_visibility_overrides: overrides,
    plan_short_selection: shortSelection,
    plan_long_selections: selections,
  });
}

function ensureContextMenu() {
  let menu = document.querySelector('[data-region="context-menu"]');
  if (menu) {
    const hideLabel = menu.querySelector('[data-role="context-hide-provider-label"]');
    const reportLabel = menu.querySelector('[data-role="context-report-refresh-label"]');
    const quitLabel = menu.querySelector('[data-role="context-quit-label"]');
    if (hideLabel) hideLabel.textContent = t("context.hideProvider");
    if (reportLabel) reportLabel.textContent = t("context.reportRefresh");
    if (quitLabel) quitLabel.textContent = t("context.quit");
    return menu;
  }
  menu = el("div", { class: "context-menu hidden", role: "menu", dataset: { region: "context-menu" } },
    el("button", { type: "button", role: "menuitem", class: "hidden", dataset: { action: "context-hide-provider" } },
      el("span", { "aria-hidden": "true" }, "−"),
      el("span", { dataset: { role: "context-hide-provider-label" } }, t("context.hideProvider")),
    ),
    el("button", { type: "button", role: "menuitem", dataset: { action: "context-reload" } },
      el("span", { "aria-hidden": "true" }, "↻"),
      el("span", { dataset: { role: "context-report-refresh-label" } }, t("context.reportRefresh")),
    ),
    el("button", { type: "button", role: "menuitem", dataset: { action: "context-quit" } },
      el("span", { "aria-hidden": "true" }, "⏻"),
      el("span", { dataset: { role: "context-quit-label" } }, t("context.quit")),
    ),
  );
  document.body.appendChild(menu);
  return menu;
}

function hideContextMenu() {
  document.querySelector('[data-region="context-menu"]')?.classList.add("hidden");
}

function contextProviderFromTarget(target) {
  if (!(target instanceof Element)) return "";
  return target.closest("[data-provider-card]")?.dataset.providerId || "";
}

function showContextMenu(x, y, target) {
  const menu = ensureContextMenu();
  const provider = contextProviderFromTarget(target);
  state.contextProvider = provider;
  const hideProvider = menu.querySelector('[data-action="context-hide-provider"]');
  const hideLabel = menu.querySelector('[data-role="context-hide-provider-label"]');
  if (hideProvider) {
    const visible = visibleProviderSet(state.settings || {});
    const canHide = provider && visible.has(provider);
    hideProvider.classList.toggle("hidden", !provider);
    hideProvider.toggleAttribute("disabled", Boolean(provider) && !canHide);
    hideProvider.setAttribute("aria-disabled", Boolean(provider) && !canHide ? "true" : "false");
    hideProvider.title = canHide ? `Hide ${providerLabel(provider)}` : "";
  }
  if (hideLabel && provider) {
    hideLabel.textContent = `Hide ${providerLabel(provider)}`;
  }
  menu.classList.remove("hidden");
  const rect = menu.getBoundingClientRect();
  const maxX = Math.max(8, window.innerWidth - rect.width - 8);
  const maxY = Math.max(8, window.innerHeight - rect.height - 8);
  menu.style.left = `${Math.min(Math.max(8, x), maxX)}px`;
  menu.style.top = `${Math.min(Math.max(8, y), maxY)}px`;
}

function contextMenuAllowed(target) {
  if (!(target instanceof Element)) return false;
  if (target.closest("button, a, input, select, textarea, label, [contenteditable='true']")) return false;
  return Boolean(target.closest(".menubar-panel"));
}

function markScrollingSurface(surface) {
  if (!(surface instanceof Element)) return;
  hideHeatmapTooltip();
  updateThemeEffectScroll(surface);
  surface.classList.add("is-scrolling");
  const previousTimer = state.scrollHideTimers.get(surface);
  if (previousTimer) window.clearTimeout(previousTimer);
  const timer = window.setTimeout(() => {
    surface.classList.remove("is-scrolling");
    state.scrollHideTimers.delete(surface);
  }, 900);
  state.scrollHideTimers.set(surface, timer);
}

function selectDashboardView(view) {
  const panel = document.querySelector(".menubar-panel");
  if (!panel || !["overview", "detail"].includes(view) || panel.dataset.dashboard === view) return;
  hideMiniBarTooltip();
  hideHeatmapTooltip();
  panel.dataset.dashboard = view;
  for (const button of panel.querySelectorAll("[data-view]")) {
    button.setAttribute("aria-pressed", String(button.dataset.view === view));
  }
  panel.querySelector(".menubar-body").scrollTop = 0;
  popoverHeightWatcher.schedule?.();
}

function attachHandlers() {
  document.querySelectorAll("[data-view]").forEach(button => {
    button.addEventListener("click", () => selectDashboardView(button.dataset.view));
  });
  // Top-level icon buttons.
  document.querySelector('[data-action="settings"]')?.addEventListener("click", () => setDrawerOpen(!state.drawerOpen));
  document.querySelector('[data-action="copy-screenshot"]')?.addEventListener("click", copyFullScreenshot);
  document.querySelector('[data-action="refresh"]')?.addEventListener("click", () => {
    if (state.inflight || state.settingsSaving) return;
    refreshAndReport().then((ok) => {
      if (ok) scheduleSnapshotRefresh();
    });
  });
  document.querySelector('[data-action="daily"]')?.addEventListener("click", () => {
    if (state.inflight || state.settingsSaving) return;
    runGachaDaily();
  });

  // Delegate inside the drawer + provider list.
  document.addEventListener("click", (event) => {
    const target = event.target;
    if (!(target instanceof Element)) return;
    const providerVisibleToggle = target.closest?.(".provider-visible-toggle");
    const providerVisibleInput = target instanceof HTMLInputElement && target.dataset.role === "provider-visible"
      ? target
      : providerVisibleToggle?.querySelector?.('input[data-role="provider-visible"]');
    if (providerVisibleInput && providerVisibilityInteractionGuarded()) {
      event.preventDefault();
      event.stopPropagation?.();
      restoreProviderVisibilityInput(providerVisibleInput);
      return;
    }
    hideContextMenu();
    const contextAction = target.closest('[data-action="context-hide-provider"], [data-action="context-reload"], [data-action="context-quit"]');
    if (contextAction?.dataset.action === "context-hide-provider") {
      const provider = state.contextProvider;
      if (!provider || contextAction.hasAttribute("disabled")) return;
      const result = updateProviderVisibility(provider, false);
      if (result !== false) {
        showToast(t("provider.hiddenToast", { provider: providerLabel(provider) }), 2600, "success");
      }
      return;
    }
    if (contextAction?.dataset.action === "context-reload") {
      if (state.inflight || state.settingsSaving) return;
      refreshAndReport().then((ok) => {
        if (ok) scheduleSnapshotRefresh();
      });
      return;
    }
    if (contextAction?.dataset.action === "context-quit") {
      fetch("./api/quit", { method: "POST", credentials: "same-origin" }).catch(() => {});
      return;
    }
    if (target.dataset.action === "close-settings") {
      setDrawerOpen(false);
      return;
    }
    if (target.dataset.action === "open-diagnostics") {
      window.open("./diagnostics", "_blank", "noopener");
      return;
    }
    const openProxy = target.closest('[data-action="open-proxy-manager"]');
    if (openProxy) {
      if (typeof window.decadeOpenProxyPage === "function") window.decadeOpenProxyPage();
      return;
    }
    const themeSwatch = target.closest("[data-visual-theme-swatch]");
    if (themeSwatch) {
      const nextTheme = normalizeVisualThemeId(themeSwatch.dataset.visualThemeSwatch);
      const current = normalizeVisualThemeId(state.settings?.visual_theme);
      if (nextTheme === current) return;
      const select = document.querySelector('[data-setting="visual_theme"]');
      if (select) select.value = nextTheme;
      persistSettings({ visual_theme: nextTheme });
      return;
    }
    if (target.dataset.action === "clear-antigravity-csrf") {
      clearAntigravityCSRF();
      return;
    }
    const dashboardPeriod = target.closest('[data-action="dashboard-period"]');
    if (dashboardPeriod) {
      const next = dashboardPeriod.dataset.value || "week";
      selectDashboardPeriod(next);
      return;
    }
    const breakdownToggle = target.closest('[data-action="breakdown-toggle"]');
    if (breakdownToggle) {
      const key = breakdownToggle.dataset.breakdownKey || "";
      if (!key) return;
      if (breakdownToggle.dataset.value === "collapse") state.expandedBreakdowns.delete(key);
      else state.expandedBreakdowns.add(key);
      const sectionHint = breakdownToggle.closest?.("[data-breakdown-section-id]")?.dataset?.breakdownSectionId || "";
      updateBreakdownDisclosure(key, sectionHint);
      return;
    }
    const heatmapRange = target.closest('[data-action="heatmap-range"]');
    if (heatmapRange) {
      const next = heatmapRange.dataset.value || "rolling";
      if (next === state.heatmapSelection) return;
      state.heatmapSelection = next;
      state.heatmapAnimationGeneration += 1;
      beginHeatmapAnimation();
      if (state.snapshot) renderHomeHeatmap(state.snapshot);
      return;
    }
    // Provider card collapse toggle. We intercept clicks on the
    // header (and any descendant that did not stop propagation), but
    // skip clicks on focusable controls inside the header so the user
    // can still interact with them without firing the toggle.
    const headerToggle = target.closest('[data-action="toggle-provider"]');
    if (headerToggle) {
      if (target.closest('button, a, input, select, label')) return;
      const id = headerToggle.dataset.providerId;
      toggleProviderCollapsed(id);
      const snapshot = state.snapshot;
      if (snapshot) {
        const snapshotMs = snapshotGeneratedAtMs(snapshot);
        const now = Date.now();
        renderProviders(snapshot.plans, now, isSnapshotQuotaStale(snapshotMs), snapshot.other_tools);
      }
      return;
    }
    if (target.closest('[data-segment]')) {
      const btn = target.closest('[data-segment]');
      const seg = btn.dataset.segment;
      const value = btn.dataset.value;
      if (seg === "title-mode") {
        if (value === "token") {
          const metrics = titleTokenMetrics(state.settings || {});
          persistSettings({
            title_mode: "token",
            width_mode: metrics.length > 1 ? "long" : (state.settings?.width_mode || "short"),
            token_short_metric: metrics[0] || "today_tokens",
            token_long_metrics: metrics.slice(0, MAX_LONG_SELECTIONS),
          });
        } else if (value === "plan") {
          const selections = planLongSelectionsForModeSwitch(state.settings || {});
          const effectiveSelections = selections.length ? selections : defaultPlanLongSelections(state.settings || {});
          persistSettings({
            title_mode: "plan",
            width_mode: state.settings?.width_mode || "short",
            plan_short_selection: state.settings?.plan_short_selection || { provider: "auto", quota: "auto" },
            plan_long_selections: effectiveSelections.slice(0, MAX_LONG_SELECTIONS),
          });
        } else if (value === "combined") {
          const metrics = titleTokenMetrics(state.settings || {});
          const selections = planLongSelectionsForModeSwitch(state.settings || {});
          const effectiveSelections = selections.length ? selections : defaultPlanLongSelections(state.settings || {});
          persistSettings({
            title_mode: "combined",
            width_mode: "long",
            token_short_metric: metrics[0] || "today_tokens",
            token_long_metrics: metrics.slice(0, MAX_LONG_SELECTIONS),
            plan_short_selection: effectiveSelections[0] || state.settings?.plan_short_selection || { provider: "auto", quota: "auto" },
            plan_long_selections: effectiveSelections.slice(0, MAX_COMBINED_PLAN_SELECTIONS),
          });
        } else {
          persistSettings({
            title_mode: value,
            width_mode: state.settings?.width_mode || "short",
          });
        }
      }
      if (seg === "width-mode") persistSettings({ width_mode: value });
      return;
    }
    if (target.closest('[data-setting="plan_value_semantics"]')) {
      const btn = target.closest('[data-setting="plan_value_semantics"]');
      persistSettings({ plan_value_semantics: btn.dataset.value || "remaining" });
      return;
    }
    if (target.closest("[data-status-mode]")) {
      const btn = target.closest("[data-status-mode]");
      const mode = btn.dataset.statusMode;
      if (!mode) return;
      if (mode === "token") {
        const metrics = titleTokenMetrics(state.settings || {});
        persistSettings({
          title_mode: "token",
          width_mode: metrics.length > 1 ? "long" : "short",
          token_short_metric: metrics[0] || "today_tokens",
          token_long_metrics: metrics.slice(0, MAX_LONG_SELECTIONS),
        });
      } else if (mode === "plan") {
        const selections = planLongSelectionsForModeSwitch(state.settings || {});
        const effectiveSelections = selections.length ? selections : defaultPlanLongSelections(state.settings || {});
        persistSettings({
          title_mode: "plan",
          width_mode: state.settings?.width_mode || "short",
          plan_short_selection: state.settings?.plan_short_selection || { provider: "auto", quota: "auto" },
          plan_long_selections: effectiveSelections.slice(0, MAX_LONG_SELECTIONS),
        });
      } else if (mode === "combined") {
        const metrics = titleTokenMetrics(state.settings || {});
        const selections = planLongSelectionsForModeSwitch(state.settings || {});
        const effectiveSelections = selections.length ? selections : defaultPlanLongSelections(state.settings || {});
        persistSettings({
          title_mode: "combined",
          width_mode: "long",
          token_short_metric: metrics[0] || "today_tokens",
          token_long_metrics: metrics.slice(0, MAX_LONG_SELECTIONS),
          plan_short_selection: effectiveSelections[0] || state.settings?.plan_short_selection || { provider: "auto", quota: "auto" },
          plan_long_selections: effectiveSelections.slice(0, MAX_COMBINED_PLAN_SELECTIONS),
        });
      } else {
        persistSettings({ title_mode: mode });
      }
      return;
    }
    if (target.closest("[data-provider-move]")) {
      const btn = target.closest("[data-provider-move]");
      moveProviderInSettings(btn.dataset.providerId, btn.dataset.providerMove);
      return;
    }
    if (target.dataset.role === "long-remove") {
      const idx = parseInt(target.dataset.index || "0", 10);
      const current = (state.settings?.plan_long_selections || []).slice();
      current.splice(idx, 1);
      persistSettings({ plan_long_selections: current });
      return;
    }
    if (target.dataset.action === "plan-long-add") {
      const current = (state.settings?.plan_long_selections || []).slice();
      if (current.length >= MAX_LONG_SELECTIONS) return;
      current.push({ provider: "auto", quota: "auto" });
      persistSettings({ plan_long_selections: current });
      return;
    }
  });

  document.addEventListener("mouseover", (event) => {
    const target = event.target instanceof Element ? event.target.closest(".heatmap-cell[data-tooltip]") : null;
    if (target) showHeatmapTooltip(target);
  });

  document.addEventListener("focusin", (event) => {
    const target = event.target instanceof Element ? event.target.closest(".heatmap-cell[data-tooltip]") : null;
    if (target) showHeatmapTooltip(target);
  });

  document.addEventListener("mouseout", (event) => {
    const target = event.target instanceof Element ? event.target.closest(".heatmap-cell[data-tooltip]") : null;
    if (!target) return;
    const next = event.relatedTarget instanceof Element ? event.relatedTarget.closest(".heatmap-cell[data-tooltip]") : null;
    if (next === target) return;
    hideHeatmapTooltip();
  });

  document.addEventListener("focusout", (event) => {
    if (event.target instanceof Element && event.target.closest(".heatmap-cell[data-tooltip]")) hideHeatmapTooltip();
  });

  document.addEventListener("dragstart", (event) => {
    const target = event.target;
    if (!(target instanceof HTMLElement)) return;
    if (target.closest("button, input, label, select")) return;
    const row = target.closest('[data-provider-order-row][draggable="true"]');
    if (!row) return;
    const provider = row.dataset.providerOrderRow;
    if (!provider) return;
    state.draggingProvider = provider;
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = "move";
      event.dataTransfer.setData("text/plain", provider);
    }
    row.classList.add("is-dragging");
    row.setAttribute("aria-grabbed", "true");
  });

  document.addEventListener("dragover", (event) => {
    if (!state.draggingProvider) return;
    const target = event.target;
    if (!(target instanceof HTMLElement)) return;
    const row = target.closest("[data-provider-order-row]");
    if (!row) return;
    const targetProvider = row.dataset.providerOrderRow;
    if (!targetProvider || targetProvider === state.draggingProvider) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    updateProviderDropIndicator(row, providerDropPlacement(row, event.clientY));
  });

  document.addEventListener("drop", (event) => {
    if (!state.draggingProvider) return;
    const target = event.target;
    if (!(target instanceof HTMLElement)) return;
    const row = target.closest("[data-provider-order-row]");
    if (!row) {
      clearProviderDragState(true);
      return;
    }
    event.preventDefault();
    const targetProvider = row.dataset.providerOrderRow;
    const placement = providerDropPlacement(row, event.clientY);
    const provider = state.draggingProvider;
    clearProviderDragState(true);
    reorderProviderInSettings(provider, targetProvider, placement);
  });

  document.addEventListener("dragend", () => clearProviderDragState(true));

  // Keyboard parity for the provider header toggle. Space + Enter mirror
  // the click affordance so VoiceOver / Tab navigation can collapse and
  // expand cards without a pointing device. preventDefault() on Space
  // stops the page from scrolling.
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      hideContextMenu();
      if (state.drawerOpen) setDrawerOpen(false);
      return;
    }
    const target = event.target;
    if (!(target instanceof HTMLElement)) return;
    if (target.dataset.providerDrag && (event.key === "ArrowUp" || event.key === "ArrowDown")) {
      event.preventDefault();
      moveProviderInSettings(target.dataset.providerDrag, event.key === "ArrowUp" ? "up" : "down");
      return;
    }
    if (event.key !== "Enter" && event.key !== " ") return;
    if (event.key === "Enter" && target.dataset.setting && target instanceof HTMLInputElement && target.type !== "checkbox") {
      event.preventDefault();
      persistControlSetting(target);
      if (typeof target.blur === "function") target.blur();
      return;
    }
    const header = target.closest('[data-action="toggle-provider"]');
    if (!header) return;
    if (target.closest('button, a, input, select, label')) return;
    event.preventDefault();
    const id = header.dataset.providerId;
    toggleProviderCollapsed(id);
    const snapshot = state.snapshot;
    if (snapshot) {
      const snapshotMs = snapshotGeneratedAtMs(snapshot);
      const now = Date.now();
      renderProviders(snapshot.plans, now, isSnapshotQuotaStale(snapshotMs), snapshot.other_tools);
    }
  });

  document.addEventListener("change", (event) => {
    const t = event.target;
    if (!(t instanceof HTMLElement)) return;

    if (t.dataset.action === "heatmap-year" && t instanceof HTMLSelectElement) {
      const next = t.value || "";
      if (/^\d{4}$/.test(next) && next !== state.heatmapSelection) {
        state.heatmapSelection = next;
        state.heatmapAnimationGeneration += 1;
        beginHeatmapAnimation();
        if (state.snapshot) renderHomeHeatmap(state.snapshot);
      }
      return;
    }

    if (t.dataset.action === "heatmap-selection" && t instanceof HTMLSelectElement) {
      const next = t.value || "rolling";
      const valid = Boolean(heatmapRollingOption(next)) || /^\d{4}$/.test(next);
      if (valid && next !== state.heatmapSelection) {
        state.heatmapSelection = next;
        state.heatmapAnimationGeneration += 1;
        beginHeatmapAnimation();
        if (state.snapshot) renderHomeHeatmap(state.snapshot);
      }
      return;
    }

    const role = t.dataset.role;
    if (role === "status-token-metric" && t instanceof HTMLInputElement) {
      const ok = updateTokenMetricSelection(t.value, t.checked);
      if (ok === false) renderSettingsDrawer(state.settings);
      return;
    }
    if (role === "status-plan-quota" && t instanceof HTMLInputElement) {
      const ok = updatePlanQuotaSelection(t.value, t.checked);
      if (ok === false) renderSettingsDrawer(state.settings);
      return;
    }
    if (role === "provider-visible" && t instanceof HTMLInputElement) {
      if (providerVisibilityInteractionGuarded()) {
        event.preventDefault?.();
        restoreProviderVisibilityInput(t);
        return;
      }
      const ok = updateProviderVisibility(t.value, t.checked);
      if (ok === false) renderSettingsDrawer(state.settings);
      return;
    }
    if ((role === "long-provider" || role === "long-quota") && t instanceof HTMLSelectElement) {
      const idx = parseInt(t.dataset.index || "0", 10);
      const current = (state.settings?.plan_long_selections || []).slice();
      while (current.length <= idx) current.push({ provider: "auto", quota: "auto" });
      if (role === "long-provider") {
        current[idx].provider = t.value;
        const allowed = (PLAN_QUOTAS_BY_PROVIDER[t.value] || []).map((q) => q.value);
        if (!allowed.includes(current[idx].quota)) current[idx].quota = "auto";
      } else {
        current[idx].quota = t.value;
      }
      persistSettings({ plan_long_selections: current });
      return;
    }
    const key = t.dataset.setting;
    if (!key) return;
    persistControlSetting(t);
  });

  document.addEventListener("contextmenu", (event) => {
    event.preventDefault();
    if (!contextMenuAllowed(event.target)) {
      hideContextMenu();
      return;
    }
    showContextMenu(event.clientX, event.clientY, event.target);
  });
  document.addEventListener("scroll", (event) => {
    hideContextMenu();
    const target = event.target;
    if (!(target instanceof Element)) return;
    if (target.classList.contains("menubar-body") || target.classList.contains("settings-drawer") || target.classList.contains("heatmap-grid-wrap")) {
      markScrollingSurface(target);
    }
  }, true);
}

// --- Dynamic height reporting -----------------------------------------
//
// The native NSPanel keeps a fixed width (360px) but resizes vertically
// to fit the primary popover content. Settings is an overlay inside that
// height and scrolls internally; reporting its full scrollHeight would stretch
// the NSPanel down to the bottom of the screen.
const DEFAULT_POPOVER_HEIGHT = 600;
const MAX_REPORTED_POPOVER_HEIGHT = 600;
const MIN_SETTINGS_POPOVER_HEIGHT = 420;
const popoverHeightWatcher = {
  resizeObserver: null,
  mutationObserver: null,
  schedule: null,
};

function watchPopoverHeight() {
  if (popoverHeightWatcher.schedule) {
    popoverHeightWatcher.schedule();
    return;
  }
  if (!nativeBridgeAvailable("decadeResize")) return;
  const panel = document.querySelector(".menubar-panel");
  if (!panel) return;
  if (typeof ResizeObserver === "undefined") return;

  let lastReported = 0;
  let lastPrimaryHeight = DEFAULT_POPOVER_HEIGHT;
  let scheduled = false;
  let settleTimer = 0;

  const report = () => {
    scheduled = false;
    const header = panel.querySelector(".menubar-header");
    const body = panel.querySelector(".menubar-body");
    const drawer = panel.querySelector(".settings-drawer");
    const drawerOpen = drawer && !drawer.classList.contains("hidden");
    // WKWebView keeps document.body.scrollHeight at the current viewport
    // height. Measuring the three visible panel regions avoids reporting a
    // false 600px height when the content is shorter.
    let next;
    if (drawerOpen) {
      const currentPanelHeight = Math.ceil(panel.getBoundingClientRect().height || panel.offsetHeight || 0);
      next = Math.ceil(Math.max(
        MIN_SETTINGS_POPOVER_HEIGHT,
        Math.min(lastPrimaryHeight || currentPanelHeight || DEFAULT_POPOVER_HEIGHT, MAX_REPORTED_POPOVER_HEIGHT),
      ));
    } else {
      next = Math.ceil(
        (header?.offsetHeight || 0)
        + (body?.scrollHeight || 0),
      );
      lastPrimaryHeight = Math.min(Math.max(next, MIN_SETTINGS_POPOVER_HEIGHT), MAX_REPORTED_POPOVER_HEIGHT);
    }
    if (Math.abs(next - lastReported) < 4) return;
    lastReported = next;
    postDecadeResize(next);
  };

  const schedule = () => {
    if (scheduled) return;
    scheduled = true;
    if (settleTimer) window.clearTimeout(settleTimer);
    // Two animation frames let class toggles, scrollbar changes, and WebKit
    // layout settle before the native NSPanel gets a new height. This avoids
    // the visible one-two resize when opening Settings.
    const run = () => {
      report();
      settleTimer = window.setTimeout(report, 80);
    };
    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(() => requestAnimationFrame(run));
    } else {
      setTimeout(run, 32);
    }
  };

  const resizeObserver = new ResizeObserver(schedule);
  resizeObserver.observe(panel);
  resizeObserver.observe(document.body);
  // Snapshot fetches mutate inner content without changing the panel's
  // own bounds (e.g. provider list re-render at the same height). A
  // MutationObserver covers that gap so the native side learns about
  // settings drawer expansion before any pixel changes are forced.
  const mutationObserver = new MutationObserver(schedule);
  mutationObserver.observe(panel, { childList: true, subtree: true, attributes: true, attributeFilter: ["class", "hidden", "style"] });
  window.addEventListener("decadeContentChanged", schedule);
  popoverHeightWatcher.resizeObserver = resizeObserver;
  popoverHeightWatcher.mutationObserver = mutationObserver;
  popoverHeightWatcher.schedule = schedule;

  schedule();
}

function normalizedRefreshDelayMs() {
  const seconds = Number(state.settings?.refresh_seconds || 300);
  const clamped = Math.min(MAX_REFRESH_SECONDS, Math.max(MIN_REFRESH_SECONDS, Number.isFinite(seconds) ? seconds : 300));
  return clamped * 1000;
}

function scheduleSnapshotRefresh() {
  if (!state.popoverVisible) return;
  if (state.refreshTimer) window.clearTimeout(state.refreshTimer);
  state.refreshTimer = window.setTimeout(async () => {
    if (!state.popoverVisible) return;
    const ok = await fetchSnapshot(false);
    if (state.popoverVisible && (ok || state.snapshot !== null)) scheduleSnapshotRefresh();
  }, normalizedRefreshDelayMs());
}

function clearPopoverActivationFocus() {
  const root = document.documentElement;
  root.classList.add("suppress-brand-focus-ring");
  const clear = () => {
    root.classList.remove("suppress-brand-focus-ring");
  };
  if (typeof window.requestAnimationFrame === "function") {
    window.requestAnimationFrame(() => window.requestAnimationFrame(clear));
  } else {
    window.setTimeout(clear, 32);
  }
}

function stopPopoverTimers() {
  document.documentElement.classList.add("suppress-brand-focus-ring");
  state.popoverVisible = false;
  stopLiveRatePolling();
  resetHeroAnimation();
  if (state.snapshot && !isLegacyVisualDesign()) {
    const target = Number(dashboardWindow(state.snapshot)?.window?.tokens || 0);
    const hero = document.querySelector(".tokenscope-hero-value");
    if (hero && Number.isFinite(target) && target > 0) {
      setHeroValueText(hero, 0, formatTotalTokenDisplay(target), target);
    }
  }
  state.openRefreshBaselineMs = 0;
  if (state.refreshTimer) {
    window.clearTimeout(state.refreshTimer);
    state.refreshTimer = null;
  }
  if (state.openRefreshTimer) {
    window.clearTimeout(state.openRefreshTimer);
    state.openRefreshTimer = null;
  }
  if (state.toastTimer) {
    window.clearTimeout(state.toastTimer);
    state.toastTimer = null;
  }
  if (state.heatmapAnimationTimer) {
    window.clearTimeout(state.heatmapAnimationTimer);
    state.heatmapAnimationTimer = null;
  }
  document.documentElement.classList.remove("is-heatmap-animating");
  clearScreenshotButtonSuccess();
  if (!state.screenshotTimer) {
    const screenshotRoot = document.documentElement;
    delete screenshotRoot.dataset.screenshotting;
    removeInlineStyleProperty(screenshotRoot.style, "--decade-screenshot-panel-height");
    removeInlineStyleProperty(screenshotRoot.style, "--decade-screenshot-body-height");
    document.querySelector('[data-decade-screenshot-clone="1"]')?.remove?.();
  }
  hideToast();
  updateSettingsSaveStatus("");
  if (state.settingsStatusTimer) {
    window.clearTimeout(state.settingsStatusTimer);
    state.settingsStatusTimer = null;
  }
  if (state.refreshRetryTimer) {
    window.clearTimeout(state.refreshRetryTimer);
    state.refreshRetryTimer = null;
  }
  if (state.reportCompletionTimer) {
    window.clearTimeout(state.reportCompletionTimer);
    state.reportCompletionTimer = null;
  }
  if (state.snapshotRetryTimer) {
    window.clearTimeout(state.snapshotRetryTimer);
    state.snapshotRetryTimer = null;
  }
  state.snapshotRetryAttempt = 0;
  clearDashboardPeriodRetry();
  if (state.scrollHideTimers.size > 0) {
    for (const timer of state.scrollHideTimers.values()) window.clearTimeout(timer);
    state.scrollHideTimers.clear();
  }
  clearAuthRecoveryRefresh();
}

function popoverShownGeneration(event) {
  const generation = Number(event?.detail?.generation || 0);
  return Number.isSafeInteger(generation) && generation > 0 ? generation : 0;
}

function resumePopoverRefresh(event) {
  const generation = popoverShownGeneration(event);
  if (generation > 0) {
    if (generation <= state.lastPopoverShownGeneration) return;
    state.lastPopoverShownGeneration = generation;
  } else if (state.popoverVisible) {
    return;
  }
  clearPopoverActivationFocus();
  state.popoverVisible = true;
  watchPopoverHeight();
  state.popoverOpenGeneration += 1;
  rotateRandomVisualTheme();
  // TokenScope restarts the hero count-up on every open, while the lower
  // dashboard stays mounted. Repaint only the hero so bars, donut, sparklines,
  // and disclosure rows do not replay their entrance animations.
  if (state.snapshot && !isLegacyVisualDesign()) {
    renderTokensStrip(state.snapshot.tokens, state.snapshot.errors, { suppressSecondaryMotion: true });
  }
  startLiveRatePolling(0);
  if (state.snapshot) {
    scheduleOpenRefresh();
    scheduleSnapshotRefresh();
    return;
  }
  if (state.inflight || state.settingsSaving) return;
  fetchSnapshot(false).then((ok) => {
    if (!state.popoverVisible) return;
    if (!ok) return;
    scheduleOpenRefresh();
    scheduleSnapshotRefresh();
  });
}

window.addEventListener("decadePopoverHidden", stopPopoverTimers);
window.addEventListener("pagehide", stopPopoverTimers);
window.addEventListener("decadePopoverShown", resumePopoverRefresh);
window.addEventListener("decadeSystemThemeChanged", (event) => {
  applyNativeSystemTheme(event?.detail?.theme);
});
window.addEventListener("decadeProxyStateChanged", () => {
  if (state.drawerOpen && state.settings) renderSettingsDrawerPreservingPosition(state.settings);
});
window.addEventListener("decadeScreenshotCopied", (event) => {
  finishScreenshotCopy(event?.detail?.ok !== false, {
    seq: event?.detail?.seq,
    suppressFeedback: !state.popoverVisible,
  });
});

document.addEventListener("DOMContentLoaded", async () => {
  attachHandlers();
  clearPopoverActivationFocus();
  await new Promise((resolve) => afterNextPaint(resolve));
  postDecadeAction("first_paint");
  const settingsPromise = (async () => {
    const requestSettingsSeq = state.settingsSeq;
    try {
      const res = await fetchWithTimeout("./api/settings", { credentials: "same-origin" }, SETTINGS_TIMEOUT_MS);
      if (!res.ok) return null;
      const settings = await res.json();
      if (!state.settingsSaving && requestSettingsSeq === state.settingsSeq) {
        state.settingsPersisted = cloneSettings(settings);
        if (state.snapshot === null) {
          state.settings = settings;
          applyDocumentThemes(settings);
        }
      }
      return settings;
    } catch (_) {
      return null;
    }
  })();
  const snapshotPromise = fetchSnapshot(false);
  const [, ok] = await Promise.all([settingsPromise, snapshotPromise]);
  applyDocumentThemes(state.settings);
  applyTestModeQaHooks();
  // First open paints cached data immediately; scheduleOpenRefresh then
  // runs a forced refresh after first paint so stale data updates without
  // making the popover open on a blank or login-looking screen.
  if (state.testModeOpenSettings) setDrawerOpen(true);
  if (ok) scheduleOpenRefresh();
  // Start the resize bridge after the first paint so we report a real
  // height, not the empty skeleton's.
  watchPopoverHeight();
  if (ok) scheduleSnapshotRefresh();
  startLiveRatePolling(0);
});
