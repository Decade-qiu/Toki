// Toki menu bar popover — vanilla JS controller.
//
// Information architecture mirrors OnWatch's standard menubar view:
//   header → tokens strip → aggregate summary → provider cards →
//   settings drawer (toggle) → footer.
// Each Toki plan provider (Claude Code, Codex, Grok, AntiGravity, Cursor,
// Kimi Code) maps to one OnWatch-style provider card, and each plan quota
// becomes a compact percentage cell. The visual style stays Toki's own:
// compact, dark-first, flat, and centered on the existing Toki avatar.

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
  { value: "claude_code", label: "Claude Code", hint: "Claude statusline" },
  { value: "claude_code_api", label: "Claude Code (API)", hint: "Third-party Claude API" },
  { value: "codex", label: "Codex", hint: "ChatGPT subscription" },
  { value: "grok", label: "Grok", hint: "Grok Build subscription" },
  { value: "antigravity", label: "AntiGravity", hint: "Hidden by default" },
  { value: "cursor", label: "Cursor", hint: "Hidden by default" },
  { value: "kimi_code", label: "Kimi Code", hint: "Hidden by default" },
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
  { value: "tpm", title: "Live TPM", detail: "Shows the same live token rate used by icon motion." },
  { value: "tps", title: "Live TPS", detail: "Shows the trailing three-minute output-token rate." },
  { value: "alerts", title: "Alert count", detail: "Shows warning and critical quota count." },
  { value: "icon_only", title: "Icon only", detail: "Shows only the tray icon." },
];

const VISUAL_THEMES = [
  {
    value: "default",
    label: "Default",
    detail: "Toki menu bar classic.",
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

const VISUAL_DESIGNS = [
  { value: "default", label: "Default" },
  { value: "legacy", label: "Legacy" },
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

const DASHBOARD_PERIODS = [
  { value: "day", label: "Day" },
  { value: "week", label: "Week" },
  { value: "month", label: "Month" },
  { value: "all", label: "All" },
];

const I18N = {
  en: {
    "breakdown.more": "+{count} more",
    "breakdown.showLess": "show less",
    "document.title": "Toki Menu Bar",
    "action.settings": "Settings",
    "action.refresh": "Report local usage and refresh",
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
    "tokens.allTime": "All time",
    "tokens.unavailable": "Toki token usage unavailable",
    "tokens.todayLabel": "Today tokens",
    "tokens.sevenDaysLabel": "7 days tokens",
    "tokens.usage": "Toki token usage",
    "topModel.unavailable": "Top model unavailable",
    "topModel.label": "Top model",
    "provider.none": "No plan providers detected yet.",
    "provider.hiddenToast": "{provider} hidden. Use Settings to show it again.",
    "source.chatgpt": "via ChatGPT",
    "source.claudeApi": "via Claude API",
    "heatmap.title": "Activity",
    "heatmap.aria": "Daily usage heatmap",
    "heatmap.rangeAria": "Heatmap time range",
    "heatmap.activeDays": "{count} active days",
    "heatmap.noUsage": "No usage yet",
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
    "settings.short": "Short",
    "settings.long": "Long",
    "settings.current": "Current",
    "settings.preview": "Preview",
    "settings.appearance": "Appearance",
    "settings.appearanceTheme": "Appearance theme",
    "settings.visualDesign": "Visual design",
    "settings.visualTheme": "Visual theme",
    "settings.iconHeatEnabled": "Color icon by quota",
    "settings.iconHeatEnabledHelp": "Turn off to use the standard monochrome macOS menu bar icon.",
    "settings.iconHeatQuota": "Icon heat quota",
    "settings.iconHeatAuto": "Auto - first subscription's first quota",
    "settings.iconHeatColorMode": "Color scale",
    "settings.iconHeatColorModeTheme": "Built-in default",
    "settings.iconHeatColorModeCustom": "Custom",
    "settings.iconHeatColorLow": "0% used",
    "settings.iconHeatColorMedium": "50% used",
    "settings.iconHeatColorHigh": "100% used",
    "settings.iconHeatHelp": "Default blends green, yellow, and red. Custom uses your three saved colors. If a saved quota is unavailable, Auto is used without changing your choice.",
    "settings.iconHeatUnavailable": "{selection} (unavailable; using Auto)",
    "settings.iconAnimationEnabled": "Animate icon while working",
    "settings.iconAnimationEnabledHelp": "The icon pulses while tokens are being used, and pulses faster the higher the live token rate. Turn off to keep the icon static.",
    "settings.language": "Language",
    "settings.theme.system": "System",
    "settings.theme.light": "Light",
    "settings.theme.dark": "Dark",
    "settings.appearanceHelp": "System follows macOS appearance. Visual theme applies compact Toki or web skin colors.",
    "settings.dailyHeatmap": "Daily heatmap",
    "settings.dailyHeatmapHelp": "Show the GitHub-style usage strip at the bottom of Home.",
    "settings.iconMotion": "Status Icon Motion",
    "settings.iconShake": "Shake with live TPM",
    "settings.iconShakeHelp": "Animate the menu bar icon from the live token rate. Below 50 TPM stays still; 10M+ TPM uses the final curve point.",
    "settings.speedCurve": "TPM → FPS curve",
    "settings.speedCurveHelp": "Drag five points on the logarithmic TPM axis. Endpoints stay at 50 and 10M TPM; speed stays within 1.5–24 FPS.",
    "settings.resetCurve": "Reset curve",
    "settings.previewCurve": "Preview curve",
    "settings.stopPreview": "Stop preview",
    "settings.previewCurveHelp": "Sweeps 50 TPM → 10M → 50 over 12 seconds. Saved settings and real TPM stay unchanged.",
    "settings.previewUnavailable": "Could not start animation preview",
    "settings.curvePointAria": "Curve point {index}: {tpm} TPM, {fps} FPS",
    "settings.keepOnDesktop": "Keep on desktop",
    "settings.keepOnDesktopHelp": "Keep the panel on your desktop.",
    "settings.data": "Data",
    "settings.snapshotRefresh": "Snapshot refresh (sec)",
    "settings.warningPercent": "Warning (%)",
    "settings.criticalPercent": "Critical (%)",
    "settings.claudeApiMode": "Claude API mode",
    "settings.off": "Off",
    "settings.envToken": "Env token",
    "settings.envModeHelp": "Env token mode only reads DECADE_CLAUDE_OAUTH_TOKEN. Bridge install is handled by the terminal command.",
    "settings.antigravityBaseUrl": "AntiGravity base URL",
    "settings.antigravityCsrf": "AntiGravity CSRF",
    "settings.activeToken": "active token",
    "settings.manualToken": "manual token",
    "settings.clearAntigravityCsrf": "Clear AntiGravity CSRF",
    "settings.antigravityManualHelp": "Manual AntiGravity base URL must use a loopback host. CSRF stays in this menubar process or in DECADE_MENUBAR_ANTIGRAVITY_CSRF_TOKEN.",
    "settings.refreshHelp": "The header refresh button reports local usage in the background, then refreshes the menu bar snapshot. Codex and Grok Build subscription quotas are detected automatically; API key mode stays unsupported.",
    "settings.antigravityDiscovery": "AntiGravity local discovery",
    "settings.antigravityDiscoveryHelp": "Reads local process arguments in memory to find the loopback quota server.",
    "settings.openDiagnostics": "Open diagnostics",
    "settings.launchAtLogin": "Launch at login",
    "settings.launchAtLoginHelp": "Start Toki when you log in.",
    "settings.launchInstalled": "Launch at login installed. Run ",
    "settings.launchInstalledSuffix": " to remove.",
    "settings.launchMissing": "Launch at login not installed. Run ",
    "settings.launchMissingSuffix": " in a terminal.",
    "settings.providerOrder": "Provider Order",
    "settings.providerOrderHelp": "Use arrows to reorder. Toggle visibility on the right.",
    "settings.dragToReorder": "Drag to reorder",
    "settings.dragProvider": "Drag {provider} to reorder",
    "settings.moveUp": "Move up",
    "settings.moveDown": "Move down",
    "settings.showProvider": "Show provider",
    "settings.keepOneProvider": "Keep at least one provider visible",
    "settings.show": "Show",
    "settings.displayValue": "Display value",
    "settings.remaining": "Remaining",
    "settings.used": "Used",
    "settings.quotaValue": "Quota value",
    "settings.selectMetrics": "Select metrics ({count}/{max})",
    "settings.metricsHelp": "One metric uses short mode. Two or three metrics use long mode.",
    "settings.selectQuotas": "Select quotas ({count}/{max})",
    "settings.quotasHelp": "Short shows the weekly quota. Long can show up to three indicators.",
    "settings.alerts": "{count} alerts",
    "settings.iconOnly": "icon only",
    "settings.alertDetail": "Shows {preview}.",
    "statusMode.token.title": "Token usage",
    "statusMode.token.detail": "Shows selected Toki usage metrics.",
    "statusMode.plan.title": "Multi-provider",
    "statusMode.plan.detail": "Select up to three quota indicators.",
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
    "visualDesign.default": "Default",
    "visualDesign.legacy": "Legacy",
  },
  zh: {
    "breakdown.more": "+{count} 更多",
    "breakdown.showLess": "收起",
    "document.title": "Toki 菜单栏",
    "action.settings": "设置",
    "action.refresh": "上报本地用量并刷新",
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
    "tokens.allTime": "全部",
    "tokens.unavailable": "Toki token 用量暂不可用",
    "tokens.todayLabel": "今日 tokens",
    "tokens.sevenDaysLabel": "7 天 tokens",
    "tokens.usage": "Toki token 用量",
    "topModel.unavailable": "暂无 Top model",
    "topModel.label": "Top model",
    "provider.none": "暂未检测到订阅提供方。",
    "provider.hiddenToast": "已隐藏 {provider}。可在设置中重新显示。",
    "source.chatgpt": "来自 ChatGPT",
    "source.claudeApi": "来自 Claude API",
    "heatmap.title": "Activity",
    "heatmap.aria": "每日用量热力图",
    "heatmap.rangeAria": "热力图时间范围",
    "heatmap.activeDays": "{count} 个活跃日",
    "heatmap.noUsage": "暂无用量",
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
    "settings.statusBar": "状态栏",
    "settings.statusBarDisplay": "状态栏显示",
    "settings.titleMode": "标题模式",
    "settings.widthMode": "宽度模式",
    "settings.token": "Token",
    "settings.plan": "订阅",
    "settings.short": "短",
    "settings.long": "长",
    "settings.current": "当前",
    "settings.preview": "预览",
    "settings.appearance": "外观",
    "settings.appearanceTheme": "外观模式",
    "settings.visualDesign": "界面版本",
    "settings.visualTheme": "视觉主题",
    "settings.iconHeatEnabled": "图标随 quota 变色",
    "settings.iconHeatEnabledHelp": "关闭后恢复为 macOS 标准黑白菜单栏图标。",
    "settings.iconHeatQuota": "图标变色指标",
    "settings.iconHeatAuto": "自动 - 第一个订阅的第一个 quota",
    "settings.iconHeatColorMode": "色阶",
    "settings.iconHeatColorModeTheme": "内置默认",
    "settings.iconHeatColorModeCustom": "自定义",
    "settings.iconHeatColorLow": "已用 0%",
    "settings.iconHeatColorMedium": "已用 50%",
    "settings.iconHeatColorHigh": "已用 100%",
    "settings.iconHeatHelp": "默认按绿、黄、红渐变；自定义模式使用你保存的三种颜色。已保存的 quota 暂不可用时会自动回退，但不会改写你的选择。",
    "settings.iconHeatUnavailable": "{selection}（暂不可用，当前回退自动）",
    "settings.iconAnimationEnabled": "工作时图标跳动",
    "settings.iconAnimationEnabledHelp": "正在消耗 token 时图标会跳动，实时 token 速率越高跳得越快。关闭后图标保持静止。",
    "settings.language": "语言",
    "settings.theme.system": "跟随系统",
    "settings.theme.light": "浅色",
    "settings.theme.dark": "深色",
    "settings.appearanceHelp": "外观模式跟随 macOS；视觉主题应用 Toki compact 或 Web 主题配色。",
    "settings.dailyHeatmap": "每日热力图",
    "settings.dailyHeatmapHelp": "在首页底部展示 GitHub 风格的用量热力图。",
    "settings.iconMotion": "菜单栏图标动态",
    "settings.iconShake": "随实时 TPM 抖动",
    "settings.iconShakeHelp": "根据实时 token 速率驱动菜单栏图标抖动。低于 50 TPM 时静止，1000 万 TPM 以上使用曲线最后一个点。",
    "settings.speedCurve": "TPM → FPS 速率曲线",
    "settings.speedCurveHelp": "在 TPM 对数横轴上拖动五个点。首尾固定在 50 和 1000 万 TPM，速度限制在 1.5–24 FPS。",
    "settings.resetCurve": "恢复默认曲线",
    "settings.previewCurve": "预览曲线",
    "settings.stopPreview": "停止预览",
    "settings.previewCurveHelp": "用 12 秒模拟 50 TPM → 1000 万 → 50；不会改动真实 TPM 或已保存曲线。",
    "settings.previewUnavailable": "无法启动动画预览",
    "settings.curvePointAria": "曲线点 {index}：{tpm} TPM，{fps} FPS",
    "settings.keepOnDesktop": "常驻桌面",
    "settings.keepOnDesktopHelp": "将面板常驻桌面。",
    "settings.data": "数据",
    "settings.snapshotRefresh": "快照刷新间隔（秒）",
    "settings.warningPercent": "警告阈值（%）",
    "settings.criticalPercent": "严重阈值（%）",
    "settings.claudeApiMode": "Claude API 模式",
    "settings.off": "关闭",
    "settings.envToken": "环境变量 token",
    "settings.envModeHelp": "环境变量模式只读取 DECADE_CLAUDE_OAUTH_TOKEN。Bridge 安装通过终端命令处理。",
    "settings.antigravityBaseUrl": "AntiGravity Base URL",
    "settings.antigravityCsrf": "AntiGravity CSRF",
    "settings.activeToken": "已有 token",
    "settings.manualToken": "手动 token",
    "settings.clearAntigravityCsrf": "清除 AntiGravity CSRF",
    "settings.antigravityManualHelp": "手动 AntiGravity base URL 必须使用 loopback host。CSRF 只保存在本菜单栏进程或 DECADE_MENUBAR_ANTIGRAVITY_CSRF_TOKEN 中。",
    "settings.refreshHelp": "顶部刷新按钮会在后台上报本地用量，然后刷新菜单栏快照。Codex 与 Grok Build 订阅额度会自动检测；API Key 模式仍不支持。",
    "settings.antigravityDiscovery": "AntiGravity 本地发现",
    "settings.antigravityDiscoveryHelp": "在内存中读取本地进程参数，用于发现 loopback 额度服务。",
    "settings.openDiagnostics": "打开诊断页",
    "settings.launchAtLogin": "登录时启动",
    "settings.launchAtLoginHelp": "登录后自动启动。",
    "settings.launchInstalled": "登录启动已安装。运行 ",
    "settings.launchInstalledSuffix": " 可移除。",
    "settings.launchMissing": "登录启动未安装。请在终端运行 ",
    "settings.launchMissingSuffix": "。",
    "settings.providerOrder": "提供方顺序",
    "settings.providerOrderHelp": "使用箭头调整顺序，在右侧控制显示。",
    "settings.dragToReorder": "拖拽调整顺序",
    "settings.dragProvider": "拖拽 {provider} 调整顺序",
    "settings.moveUp": "上移",
    "settings.moveDown": "下移",
    "settings.showProvider": "显示提供方",
    "settings.keepOneProvider": "至少保留一个提供方",
    "settings.show": "显示",
    "settings.displayValue": "显示数值",
    "settings.remaining": "剩余",
    "settings.used": "已用",
    "settings.quotaValue": "额度数值",
    "settings.selectMetrics": "选择指标（{count}/{max}）",
    "settings.metricsHelp": "一个指标使用短模式，两个或三个指标使用长模式。",
    "settings.selectQuotas": "选择额度（{count}/{max}）",
    "settings.quotasHelp": "短模式显示周额度；长模式最多显示三个指标。",
    "settings.alerts": "{count} 个告警",
    "settings.iconOnly": "仅图标",
    "settings.alertDetail": "显示 {preview}。",
    "statusMode.token.title": "Token 用量",
    "statusMode.token.detail": "显示已选择的 Toki 用量指标。",
    "statusMode.plan.title": "多提供方",
    "statusMode.plan.detail": "最多选择三个额度指标。",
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
    "visualDesign.default": "Default",
    "visualDesign.legacy": "Legacy",
  },
  ja: {
    "breakdown.more": "+{count} 件を表示",
    "breakdown.showLess": "折りたたむ",
    "document.title": "Toki メニューバー",
    "action.settings": "設定",
    "action.refresh": "ローカル使用量を送信して更新",
    "action.refreshBlocked": "送信処理がまだ実行中です",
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
    "tokens.allTime": "全期間",
    "tokens.unavailable": "Toki token 使用量は利用できません",
    "tokens.todayLabel": "今日の tokens",
    "tokens.sevenDaysLabel": "7 日間の tokens",
    "tokens.usage": "Toki token 使用量",
    "topModel.unavailable": "Top model はありません",
    "topModel.label": "Top model",
    "provider.none": "プラン提供元はまだ検出されていません。",
    "provider.hiddenToast": "{provider} を非表示にしました。設定から再表示できます。",
    "source.chatgpt": "ChatGPT 経由",
    "source.claudeApi": "Claude API 経由",
    "heatmap.title": "Activity",
    "heatmap.aria": "日別使用量ヒートマップ",
    "heatmap.rangeAria": "ヒートマップの期間",
    "heatmap.activeDays": "{count} アクティブ日",
    "heatmap.noUsage": "使用量はまだありません",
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
    "settings.visualDesign": "表示デザイン",
    "settings.visualTheme": "ビジュアルテーマ",
    "settings.iconAnimationEnabled": "作業中にアイコンをアニメーション",
    "settings.iconAnimationEnabledHelp": "token を消費している間はアイコンが脈打ち、リアルタイムの token レートが高いほど速く脈打ちます。オフにするとアイコンは静止したままになります。",
    "settings.language": "言語",
    "settings.theme.system": "システム",
    "settings.theme.light": "ライト",
    "settings.theme.dark": "ダーク",
    "settings.appearanceHelp": "外観テーマは macOS に従います。ビジュアルテーマは compact Toki または Web スキンの配色を適用します。",
    "settings.dailyHeatmap": "日別ヒートマップ",
    "settings.dailyHeatmapHelp": "Home の下部に GitHub 風の使用量ストリップを表示します。",
    "settings.iconMotion": "メニューバーアイコンの動き",
    "settings.iconShake": "リアルタイム TPM で揺らす",
    "settings.iconShakeHelp": "リアルタイムの token 速度でアイコンを動かします。50 TPM 未満では静止し、1000 万 TPM 以上では最後のポイントを使います。",
    "settings.speedCurve": "TPM → FPS カーブ",
    "settings.speedCurveHelp": "TPM の対数軸で 5 つのポイントをドラッグします。両端は 50 / 1000 万 TPM、速度は 1.5–24 FPS の範囲です。",
    "settings.resetCurve": "カーブをリセット",
    "settings.previewCurve": "カーブをプレビュー",
    "settings.stopPreview": "プレビューを停止",
    "settings.previewCurveHelp": "12 秒間で 50 TPM → 1000 万 → 50 を再現します。保存済み設定と実際の TPM は変更しません。",
    "settings.previewUnavailable": "アニメーションのプレビューを開始できませんでした",
    "settings.curvePointAria": "カーブポイント {index}: {tpm} TPM、{fps} FPS",
    "settings.keepOnDesktop": "デスクトップに固定",
    "settings.keepOnDesktopHelp": "パネルをデスクトップに固定します。",
    "settings.data": "データ",
    "settings.snapshotRefresh": "snapshot 更新間隔（秒）",
    "settings.warningPercent": "警告しきい値（%）",
    "settings.criticalPercent": "重大しきい値（%）",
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
    "settings.refreshHelp": "ヘッダーの更新ボタンはバックグラウンドでローカル使用量を送信し、その後メニューバー snapshot を更新します。Codex と Grok Build のサブスクリプション quota は自動検出されます。API Key モードは未対応です。",
    "settings.antigravityDiscovery": "AntiGravity ローカル検出",
    "settings.antigravityDiscoveryHelp": "loopback quota server を見つけるため、ローカルプロセス引数をメモリ上で読み取ります。",
    "settings.openDiagnostics": "診断を開く",
    "settings.launchAtLogin": "ログイン時に起動",
    "settings.launchAtLoginHelp": "ログイン後に自動起動します。",
    "settings.launchInstalled": "ログイン時起動はインストール済みです。削除するには ",
    "settings.launchInstalledSuffix": " を実行してください。",
    "settings.launchMissing": "ログイン時起動は未インストールです。ターミナルで ",
    "settings.launchMissingSuffix": " を実行してください。",
    "settings.providerOrder": "提供元の順序",
    "settings.providerOrderHelp": "矢印で順序を変更し、右側で表示を切り替えます。",
    "settings.dragToReorder": "ドラッグして並べ替え",
    "settings.dragProvider": "{provider} をドラッグして並べ替え",
    "settings.moveUp": "上へ",
    "settings.moveDown": "下へ",
    "settings.showProvider": "提供元を表示",
    "settings.keepOneProvider": "少なくとも 1 つの提供元を表示してください",
    "settings.show": "表示",
    "settings.displayValue": "表示値",
    "settings.remaining": "残り",
    "settings.used": "使用済み",
    "settings.quotaValue": "quota 値",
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
    "visualDesign.default": "Default",
    "visualDesign.legacy": "Legacy",
  },
};

function addLocale(code, base, entries) {
  I18N[code] = Object.assign({}, I18N[base] || I18N.en, entries);
}

addLocale("zh-hant", "zh", {
  "breakdown.more": "+{count} 更多",
  "breakdown.showLess": "收起",
  "document.title": "Toki 選單列",
  "statusMode.tps.title": "即時 TPS",
  "statusMode.tps.detail": "顯示最近三分鐘的輸出 token 速率。",
  "action.settings": "設定",
  "action.refresh": "回報本機用量並重新整理",
  "action.refreshBlocked": "回報仍在進行中",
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
  "settings.visualDesign": "介面版本",
  "settings.visualTheme": "視覺主題",
  "settings.language": "語言",
  "settings.theme.system": "跟隨系統",
  "settings.theme.light": "淺色",
  "settings.theme.dark": "深色",
  "settings.appearanceHelp": "外觀模式跟隨 macOS；視覺主題套用 Toki compact 或 Web 主題配色。",
  "settings.dailyHeatmap": "每日熱力圖",
  "settings.dailyHeatmapHelp": "在首頁底部顯示 GitHub 風格的用量熱力圖。",
  "settings.previewCurve": "預覽曲線",
  "settings.stopPreview": "停止預覽",
  "settings.previewCurveHelp": "用 12 秒模擬 50 TPM → 1000 萬 → 50；不會變更真實 TPM 或已儲存曲線。",
  "settings.previewUnavailable": "無法啟動動畫預覽",
  "settings.keepOnDesktop": "常駐桌面",
  "settings.keepOnDesktopHelp": "讓面板常駐桌面。",
  "settings.data": "資料",
  "settings.snapshotRefresh": "快照重新整理間隔（秒）",
  "settings.warningPercent": "警告門檻（%）",
  "settings.criticalPercent": "嚴重門檻（%）",
  "settings.claudeApiMode": "Claude API 模式",
  "settings.off": "關閉",
  "settings.envToken": "環境變數 token",
  "settings.openDiagnostics": "開啟診斷頁",
  "settings.launchAtLogin": "登入時啟動",
  "settings.launchAtLoginHelp": "登入後自動啟動。",
  "settings.providerOrder": "提供方順序",
  "settings.providerOrderHelp": "使用箭頭調整順序，並在右側控制顯示。",
  "settings.dragToReorder": "拖曳調整順序",
  "settings.dragProvider": "拖曳 {provider} 調整順序",
  "settings.moveUp": "上移",
  "settings.moveDown": "下移",
  "settings.showProvider": "顯示提供方",
  "settings.keepOneProvider": "至少保留一個提供方",
  "settings.show": "顯示",
  "settings.displayValue": "顯示數值",
  "settings.remaining": "剩餘",
  "settings.used": "已用",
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
  "visualDesign.default": "Default",
  "visualDesign.legacy": "Legacy",
});

addLocale("ko", "en", {
  "breakdown.more": "+{count}개 더",
  "breakdown.showLess": "접기",
  "document.title": "Toki 메뉴 막대",
  "statusMode.tps.title": "실시간 TPS",
  "statusMode.tps.detail": "최근 3분의 출력 token 속도를 표시합니다.",
  "action.settings": "설정",
  "action.refresh": "로컬 사용량 보고 및 새로고침",
  "action.refreshBlocked": "보고가 아직 실행 중입니다",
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
  "settings.visualDesign": "화면 디자인",
  "settings.visualTheme": "비주얼 테마",
  "settings.language": "언어",
  "settings.theme.system": "시스템",
  "settings.theme.light": "라이트",
  "settings.theme.dark": "다크",
  "settings.dailyHeatmap": "일별 히트맵",
  "settings.data": "데이터",
  "settings.snapshotRefresh": "snapshot 새로고침(초)",
  "settings.warningPercent": "경고(%)",
  "settings.criticalPercent": "위험(%)",
  "settings.providerOrder": "제공자 순서",
  "settings.displayValue": "표시 값",
  "settings.remaining": "남음",
  "settings.used": "사용됨",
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
  "visualDesign.default": "Default",
  "visualDesign.legacy": "Legacy",
});

addLocale("es", "en", {
  "breakdown.more": "+{count} más",
  "breakdown.showLess": "mostrar menos",
  "document.title": "Barra de menús de Toki",
  "statusMode.tps.title": "TPS en vivo",
  "statusMode.tps.detail": "Muestra la tasa de token de salida de los últimos tres minutos.",
  "action.settings": "Ajustes",
  "action.refresh": "Informar uso local y actualizar",
  "action.refreshBlocked": "El informe sigue en curso",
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
  "settings.visualDesign": "Diseño visual",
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
  "visualDesign.default": "Default",
  "visualDesign.legacy": "Legacy",
});

addLocale("fr", "en", {
  "breakdown.more": "+{count} de plus",
  "breakdown.showLess": "réduire",
  "document.title": "Barre de menus Toki",
  "statusMode.tps.title": "TPS en direct",
  "statusMode.tps.detail": "Affiche le débit de token de sortie des trois dernières minutes.",
  "action.settings": "Réglages",
  "action.refresh": "Envoyer l'usage local et actualiser",
  "action.refreshBlocked": "L'envoi est encore en cours",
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
  "settings.visualDesign": "Design visuel",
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
  "visualDesign.default": "Default",
  "visualDesign.legacy": "Legacy",
});

addLocale("de", "en", {
  "breakdown.more": "+{count} mehr",
  "breakdown.showLess": "weniger anzeigen",
  "document.title": "Toki-Menüleiste",
  "statusMode.tps.title": "Live-TPS",
  "statusMode.tps.detail": "Zeigt die Ausgabe-Tokenrate der letzten drei Minuten.",
  "action.settings": "Einstellungen",
  "action.refresh": "Lokale Nutzung melden und aktualisieren",
  "action.refreshBlocked": "Bericht läuft noch",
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
  "settings.visualDesign": "Visuelles Design",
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
  "visualDesign.default": "Default",
  "visualDesign.legacy": "Legacy",
});

addLocale("pt", "en", {
  "breakdown.more": "+{count} mais",
  "breakdown.showLess": "mostrar menos",
  "document.title": "Barra de menu Toki",
  "statusMode.tps.title": "TPS ao vivo",
  "statusMode.tps.detail": "Mostra a taxa de token de saída dos últimos três minutos.",
  "action.settings": "Configurações",
  "action.refresh": "Enviar uso local e atualizar",
  "action.refreshBlocked": "O envio ainda está em andamento",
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
  "settings.visualDesign": "Design visual",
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
  "visualDesign.default": "Default",
  "visualDesign.legacy": "Legacy",
});

addLocale("ru", "en", {
  "breakdown.more": "+{count} еще",
  "breakdown.showLess": "свернуть",
  "document.title": "Toki в строке меню",
  "statusMode.tps.title": "TPS в реальном времени",
  "statusMode.tps.detail": "Показывает скорость выходных token за последние три минуты.",
  "action.settings": "Настройки",
  "action.refresh": "Отправить локальное использование и обновить",
  "action.refreshBlocked": "Отправка еще выполняется",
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
  "settings.visualDesign": "Визуальный режим",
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
  "visualDesign.default": "Default",
  "visualDesign.legacy": "Legacy",
});

addLocale("it", "en", {
  "breakdown.more": "+{count} altri",
  "breakdown.showLess": "mostra meno",
  "document.title": "Barra menu Toki",
  "statusMode.tps.title": "TPS in tempo reale",
  "statusMode.tps.detail": "Mostra la frequenza dei token di output degli ultimi tre minuti.",
  "action.settings": "Impostazioni",
  "action.refresh": "Invia uso locale e aggiorna",
  "action.refreshBlocked": "Invio ancora in corso",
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
  "settings.visualDesign": "Design visivo",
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
  "visualDesign.default": "Default",
  "visualDesign.legacy": "Legacy",
});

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
const STALE_SNAPSHOT_MS = 5 * 60 * 1000;
const SETTINGS_TIMEOUT_MS = 5 * 1000;
const SNAPSHOT_TIMEOUT_MS = 15 * 1000;
const REFRESH_TIMEOUT_MS = 75 * 1000;
const ICON_ANIMATION_PREVIEW_DURATION_MS = 12 * 1000;
const AUTH_RECOVERY_DELAYS_MS = [1200, 2500, 5000, 10000, 30000];
const SNAPSHOT_RETRY_DELAYS_MS = [5000, 15000, 30000];
const REPORT_COMPLETION_RETRY_DELAYS_MS = [0, 2000, 5000, 10000, 20000];
const DASHBOARD_PERIOD_RETRY_DELAYS_MS = [0, 2500];

const state = {
  snapshot: null,
  settings: null,
  settingsPersisted: null,
  settingsPendingPatch: null,
  settingsPendingProviderOrder: null,
  settingsSavePromise: null,
  inflight: false,
  settingsSaving: false,
  iconAnimationPreviewActive: false,
  iconAnimationPreviewBusy: false,
  iconAnimationPreviewTimer: null,
  refreshTimer: null,
  openRefreshTimer: null,
  drawerOpen: false,
  collapsedProviders: new Set(),
  expandedQuotaProviders: new Set(),
  toastTimer: null,
  postReportRefreshTimer: null,
  snapshotRetryTimer: null,
  snapshotRetryAttempt: 0,
  dashboardPeriod: "week",
  dashboardPeriodRetryTimer: null,
  dashboardPeriodRetryPeriod: "",
  dashboardPeriodRetryAttempt: 0,
  dashboardPeriodRetryInFlight: false,
  dashboardPeriodRetrySeq: 0,
  settingsStatus: "",
  settingsStatusTimer: null,
  snapshotRequestSeq: 0,
  settingsSeq: 0,
  popoverVisible: true,
  popoverOpenGeneration: 0,
  lastPopoverShownGeneration: 0,
  refreshRetryBlockedUntil: 0,
  refreshRetryTimer: null,
  authRecoveryTimer: null,
  authRecoveryAttempt: 0,
  draggingProvider: "",
  providerVisibilityGuardPending: false,
  providerVisibilityGuardInput: null,
  providerVisibilityGuardTimer: null,
  contextProvider: "",
  scrollHideTimers: new Map(),
  heatmapSelection: "rolling",
  randomVisualTheme: "",
};

document.documentElement.classList.add("is-popover-hidden");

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
  return I18N[languageId()]?.[`visualDesign.${design.value}`] || I18N.en[`visualDesign.${design.value}`] || design.label;
}

function settingsVisualDesign(settings) {
  return String(settings?.visual_design || "default").trim() || "default";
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
  const subtitle = document.querySelector('[data-bind="subtitle"]');
  if (subtitle && subtitle.textContent === "loading…") subtitle.textContent = t("header.loading", {}, settings);
  const settingsBtn = document.querySelector('[data-action="settings"]');
  if (settingsBtn) settingsBtn.title = t("action.settings", {}, settings);
  const refreshBtn = document.querySelector('[data-action="refresh"]');
  if (refreshBtn && !refreshBtn.classList.contains("is-loading")) refreshBtn.title = t("action.refresh", {}, settings);
  const closeBtn = document.querySelector('[data-action="close-popover"]');
  if (closeBtn) {
    closeBtn.title = t("action.close", {}, settings);
    closeBtn.setAttribute("aria-label", t("action.close", {}, settings));
  }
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

function randomVisualThemePool() {
  return VISUAL_THEMES.map((theme) => normalizeVisualThemeId(theme.value))
    .filter((value, index, values) => value !== "random" && values.indexOf(value) === index);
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
  const visual = effectiveVisualTheme(settings);
  applyStaticText(settings);
  document.documentElement.dataset.theme = mode;
  document.documentElement.dataset.visualTheme = visual;
  renderThemeEffects(visual);
  const body = document.querySelector('[data-region="body-scroll"]');
  updateThemeEffectScroll(body);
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
// quotaHeadlinePercent returns the highest used_percent across all
// quotas of a supported plan. The headline % rendered next to the
// provider name uses this so the user can scan the card at a glance
// (the OnWatch card carries the same affordance, mapped to its layout).
//
// snapshotGeneratedAtMs and isSnapshotQuotaStale provide the legacy
// global stale rule. Provider cards now prefer provider/quota-level
// freshness when the backend supplies fetched_at or age_seconds, and
// use the snapshot-level rule only for legacy cache entries.

function quotaHeadlinePercent(plan) {
  if (!plan || plan.status !== "supported" || !Array.isArray(plan.quotas)) return null;
  let highest = -1;
  for (const q of plan.quotas) {
    const used = Number(q.used_percent || 0);
    if (used > highest) highest = used;
  }
  return highest < 0 ? null : highest;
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
// Three small utilities that back the OnWatch-style resilience cluster:
// - statusError tags fetch failures with a numeric HTTP status so the
//   sanitizer can produce a fixed, log-safe string without leaking the
//   response body or URL.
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
  const tokens = snapshot.tokens || {};
  const activity = snapshot.activity || {};
  if (tokens.today?.display || tokens.seven_day?.display || tokens.all_time?.display) return true;
  if (snapshot.top_model?.display || snapshot.top_model?.model) return true;
  if (Number(activity.sessions || 0) > 0 || Number(activity.messages || 0) > 0) return true;
  return (snapshot.plans || []).some((plan) => plan.status === "supported" && Array.isArray(plan.quotas) && plan.quotas.length > 0);
}

function snapshotHasCachedHeatmap(snapshot) {
  return Boolean(snapshot?.heatmap?.cached && Array.isArray(snapshot.heatmap.days) && snapshot.heatmap.days.length > 0);
}

function snapshotHasCachedProvider(snapshot, provider) {
  return (snapshot?.plans || []).some((plan) => (
    plan.provider === provider
      && plan.cached
      && plan.status === "supported"
      && Array.isArray(plan.quotas)
      && plan.quotas.length > 0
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

function blockRefreshRetry(ms, pollForCompletion = false, baselineMs = snapshotGeneratedAtMs(state.snapshot), period = currentDashboardPeriod()) {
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
    paintSnapshot(snapshot);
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

function cloneSettings(value) {
  const source = value || {};
  if (typeof structuredClone === "function") return structuredClone(source);
  return JSON.parse(JSON.stringify(source));
}

function applySettingsBusyState() {
  const drawer = document.querySelector('[data-region="settings"]');
  if (!drawer) return;
  drawer.setAttribute("aria-busy", state.settingsSaving ? "true" : "false");
  drawer.querySelectorAll("button, input, select").forEach((control) => {
    if (state.settingsSaving) {
      if (!control.disabled) control.dataset.busyDisabled = "true";
      control.setAttribute("disabled", "");
      control.setAttribute("aria-disabled", "true");
      return;
    }
    if (control.dataset.busyDisabled === "true") {
      control.removeAttribute("disabled");
      delete control.dataset.busyDisabled;
    }
    control.removeAttribute("aria-disabled");
  });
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

function schedulePostReportSnapshotRefresh(baselineMs = snapshotGeneratedAtMs(state.snapshot), attempt = 0, period = currentDashboardPeriod()) {
  if (state.postReportRefreshTimer) {
    window.clearTimeout(state.postReportRefreshTimer);
    state.postReportRefreshTimer = null;
  }
  const index = Math.min(Math.max(0, attempt), REPORT_COMPLETION_RETRY_DELAYS_MS.length - 1);
  state.postReportRefreshTimer = window.setTimeout(async () => {
    state.postReportRefreshTimer = null;
    if (!state.popoverVisible) return;
    if (state.inflight || state.settingsSaving) {
      if (index < REPORT_COMPLETION_RETRY_DELAYS_MS.length - 1) {
        schedulePostReportSnapshotRefresh(baselineMs, attempt + 1, period);
      }
      return;
    }
    const ok = await fetchSnapshot(true);
    if (!state.popoverVisible) return;
    const updatedMs = snapshotGeneratedAtMs(state.snapshot);
    if (ok && (!baselineMs || updatedMs > baselineMs)) {
      if (dashboardPeriodMissing(state.snapshot, period)) scheduleDashboardPeriodRetry(period);
      scheduleSnapshotRefresh();
      return;
    }
    if (index < REPORT_COMPLETION_RETRY_DELAYS_MS.length - 1) {
      schedulePostReportSnapshotRefresh(baselineMs, attempt + 1, period);
    }
  }, REPORT_COMPLETION_RETRY_DELAYS_MS[index]);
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
    if (!Array.isArray(p.quotas)) continue;
    for (const q of p.quotas) {
      const used = Number(q.used_percent || 0);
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
  const activity = snapshot?.activity || {};
  if (Number(activity.sessions || 0) > 0) {
    parts.push(countText(activity.sessions, activity.sessions_display || activity.sessions, "header.chat.one", "header.chat.other"));
  }
  if (Number(activity.messages || 0) > 0) {
    parts.push(t("header.messages", { count: activity.messages_display || activity.messages }));
  }
  if (parts.length > 0) return parts.join(" · ");

  const tokens = snapshot?.tokens || {};
  if (tokens.today?.display) return t("header.tokens", { count: tokens.today.display });
  if (tokens.seven_day?.display) return t("header.tokens", { count: tokens.seven_day.display });
  if (tokens.all_time?.display) return t("header.tokens", { count: tokens.all_time.display });

  if (agg?.active) return countText(agg.active, agg.active, "header.plan.one", "header.plan.other");
  return t("header.companion");
}

// --- Renderers ---------------------------------------------------------

function renderHeader(snapshot, agg) {
  const subtitle = document.querySelector('[data-bind="subtitle"]');
  const badge = document.querySelector('[data-region="status-badge"]');
  const label = badge.querySelector('[data-bind="status-label"]');

  subtitle.textContent = headerSubtitleText(snapshot, agg);

  badge.classList.remove("status-healthy", "status-warning", "status-danger", "status-critical");
  badge.removeAttribute("title");
  if (agg.active === 0) {
    label.textContent = t("status.noPlans");
    badge.classList.add("status-healthy");
  } else if (!agg.quotaCount) {
    label.textContent = countText(agg.active, agg.active, "header.plan.one", "header.plan.other");
    badge.title = t("status.detectedNoQuota");
    badge.classList.add("status-healthy");
  } else if (agg.status === "danger") {
    label.textContent = t("status.quota", { percent: Math.round(agg.highest) });
    badge.title = t("status.highestQuota", { percent: Math.round(agg.highest) });
    badge.classList.add("status-danger");
  } else if (agg.status === "warning") {
    label.textContent = t("status.quota", { percent: Math.round(agg.highest) });
    badge.title = t("status.highestQuota", { percent: Math.round(agg.highest) });
    badge.classList.add("status-warning");
  } else {
    label.textContent = t("status.allGood");
    badge.classList.add("status-healthy");
  }
}

function renderTokensStrip(tokens, errors) {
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

function setNodeText(node, value) {
  if (!node) return;
  const text = String(value ?? "");
  if (node.textContent !== text) node.textContent = text;
}

function clearElement(node) {
  if (!node) return;
  node.innerHTML = "";
  while (node.firstChild) node.removeChild(node.firstChild);
  if (Array.isArray(node.children)) node.children.length = 0;
}

function resolveDashboardPeriod(preferred = state.dashboardPeriod) {
  return DASHBOARD_PERIODS.some((item) => item.value === preferred) ? preferred : "week";
}

function currentDashboardPeriod() {
  return resolveDashboardPeriod();
}

function syncDashboardPeriod() {
  const resolved = resolveDashboardPeriod();
  if (resolved === state.dashboardPeriod) return false;
  state.dashboardPeriod = resolved;
  return true;
}

function dashboardPeriodLabel(value) {
  return (DASHBOARD_PERIODS.find((item) => item.value === value) || { label: value }).label;
}

function dashboardHasExplicitPeriods(snapshot) {
  const periods = snapshot?.analytics?.periods;
  return Boolean(periods && typeof periods === "object" && Object.keys(periods).length > 0);
}

function dashboardReport(snapshot, period = currentDashboardPeriod()) {
  const analytics = snapshot?.analytics;
  if (!analytics) return null;
  if (dashboardHasExplicitPeriods(snapshot)) {
    return analytics.periods[period] || null;
  }
  return period === "week" ? analytics : null;
}

function snapshotHasDashboardPeriod(snapshot, period) {
  return Boolean(dashboardReport(snapshot, period));
}

function dashboardPeriodPending(snapshot, period = currentDashboardPeriod()) {
  return Boolean(
    snapshot
    && state.dashboardPeriodRetryPeriod === period
    && currentDashboardPeriod() === period
    && !snapshotHasDashboardPeriod(snapshot, period)
  );
}

function dashboardPeriodMissing(snapshot, period = currentDashboardPeriod()) {
  if (!snapshot) return false;
  if (snapshotHasDashboardPeriod(snapshot, period)) return false;
  return Boolean(
    dashboardHasExplicitPeriods(snapshot)
    || dashboardPeriodPending(snapshot, period)
  );
}

function formatCompactTokenCount(value) {
  const rounded = Math.max(0, Math.round(Number(value || 0)));
  if (rounded >= 1_000_000_000) return `${(rounded / 1_000_000_000).toFixed(1).replace(/\.0$/, "")}B`;
  if (rounded >= 1_000_000) return `${(rounded / 1_000_000).toFixed(1).replace(/\.0$/, "")}M`;
  if (rounded >= 1_000) return `${(rounded / 1_000).toFixed(1).replace(/\.0$/, "")}K`;
  return String(rounded);
}

function periodTokenDisplay(report) {
  return report?.stats?.token_display || formatCompactTokenCount(report?.stats?.tokens || 0);
}

function periodCostDisplay(report) {
  return report?.stats?.cost_display || (Number(report?.stats?.cost_usd || 0) > 0 ? `$${Number(report.stats.cost_usd).toFixed(2)}` : "—");
}

function trendPointDateText(point) {
  return String(point?.date || "").trim();
}

function parseTrendPointDate(point) {
  const raw = trendPointDateText(point);
  if (!raw) return null;
  const dateOnly = raw.match(/^(\d{4})-(\d{2})-(\d{2})$/);
  if (dateOnly) {
    const date = new Date(Number(dateOnly[1]), Number(dateOnly[2]) - 1, Number(dateOnly[3]));
    return Number.isNaN(date.getTime()) ? null : date;
  }
  const parsed = new Date(raw);
  return Number.isNaN(parsed.getTime()) ? null : parsed;
}

function trendDayKey(date) {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
}

function trendMonthKey(date) {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}`;
}

function makeTrendBucket(label, key, full, date) {
  return {
    label,
    key,
    full,
    date,
    tokens: 0,
    output: 0,
    cache: 0,
    token_display: "0",
  };
}

function addPointToBucket(bucket, point) {
  if (!bucket || !point) return;
  bucket.tokens += Math.max(0, Number(point.tokens || 0));
  bucket.output += Math.max(0, Number(point.output_tokens || 0));
  bucket.cache += Math.max(0, Number(point.cache_tokens || point.cached_tokens || 0));
  bucket.token_display = point.token_display || formatCompactTokenCount(bucket.tokens);
}

function localDayOrdinal(date) {
  return Math.floor(Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()) / 86400000);
}

function formatShortWeekday(date, fallback) {
  try {
    return new Intl.DateTimeFormat(languageId(), { weekday: "short" }).format(date);
  } catch (_) {
    return fallback;
  }
}

function formatWeekAxisLabel(label) {
  const text = String(label || "");
  if (!languageId().startsWith("zh")) return text;
  return text.replace(/^(?:星期|周|週)/u, "") || text;
}

function formatShortMonth(date, includeYear = false) {
  try {
    return new Intl.DateTimeFormat(languageId(), includeYear ? { month: "short", year: "2-digit" } : { month: "short" }).format(date);
  } catch (_) {
    const label = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"][date.getMonth()] || "";
    return includeYear ? `${label} ${String(date.getFullYear()).slice(-2)}` : label;
  }
}

function adaptiveTrendLabelIndexes(count, maxLabels = 7) {
  const total = Math.max(0, Math.floor(Number(count) || 0));
  const limit = Math.max(1, Math.floor(Number(maxLabels) || 1));
  if (total <= 0) return new Set();
  if (total <= limit) return new Set(Array.from({ length: total }, (_, index) => index));
  if (limit === 1) return new Set([0]);
  const last = total - 1;
  const indexes = new Set([0, last]);
  const step = Math.ceil(last / (limit - 1));
  for (let index = step; index < last; index += step) indexes.add(index);
  return indexes;
}

function analyticsTrendSource(snapshot, period) {
  const report = dashboardReport(snapshot, period);
  return Array.isArray(report?.daily) ? report.daily : [];
}

function buildDayTrendBuckets(points, now) {
  const dayKey = trendDayKey(now);
  const buckets = Array.from({ length: 24 }, (_, hour) => makeTrendBucket(
    hour % 4 === 0 ? String(hour).padStart(2, "0") : "",
    `${dayKey}T${String(hour).padStart(2, "0")}`,
    `${dayKey} ${String(hour).padStart(2, "0")}:00`,
    new Date(now.getFullYear(), now.getMonth(), now.getDate(), hour),
  ));
  const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
  const candidates = (points || []).map((point) => ({
    point,
    date: parseTrendPointDate(point),
    hasTime: !/^\d{4}-\d{2}-\d{2}$/.test(trendPointDateText(point)),
  })).filter(({ date }) => date && trendDayKey(date) === dayKey && date <= now);
  const timedCandidates = candidates.filter((item) => item.hasTime);
  for (const item of timedCandidates) {
    const hour = item.date.getHours();
    addPointToBucket(byKey.get(`${dayKey}T${String(hour).padStart(2, "0")}`), item.point);
  }
  return { className: "is-day", buckets };
}

function buildWeekTrendBuckets(points, now) {
  const end = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const daysFromMonday = (end.getDay() + 6) % 7;
  const start = new Date(end.getFullYear(), end.getMonth(), end.getDate() - daysFromMonday);
  const fallbackLabels = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
  const buckets = Array.from({ length: 7 }, (_, index) => {
    const date = new Date(start.getFullYear(), start.getMonth(), start.getDate() + index);
    return makeTrendBucket(formatShortWeekday(date, fallbackLabels[index]), trendDayKey(date), trendDayKey(date), date);
  });
  const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
  const startOrdinal = localDayOrdinal(start);
  const endOrdinal = localDayOrdinal(end);
  for (const point of points || []) {
    const date = parseTrendPointDate(point);
    if (!date || date > now) continue;
    const ordinal = localDayOrdinal(date);
    if (ordinal < startOrdinal || ordinal > endOrdinal) continue;
    addPointToBucket(byKey.get(trendDayKey(date)), point);
  }
  return { className: "is-week", buckets };
}

function buildMonthTrendBuckets(points, now) {
  const first = new Date(now.getFullYear(), now.getMonth(), 1);
  const last = new Date(now.getFullYear(), now.getMonth() + 1, 0);
  const buckets = Array.from({ length: last.getDate() }, (_, index) => {
    const date = new Date(first.getFullYear(), first.getMonth(), index + 1);
    const day = date.getDate();
    return makeTrendBucket(day === 1 || day % 5 === 0 ? String(day) : "", trendDayKey(date), trendDayKey(date), date);
  });
  for (const point of points || []) {
    const date = parseTrendPointDate(point);
    if (!date || date > now) continue;
    const offset = localDayOrdinal(date) - localDayOrdinal(first);
    if (offset < 0 || offset >= buckets.length) continue;
    addPointToBucket(buckets[offset], point);
  }
  return { className: "is-month", buckets };
}

function buildAllTrendBuckets(points, now) {
  const parsed = (points || [])
    .map((point) => ({ point, date: parseTrendPointDate(point) }))
    .filter((item) => item.date && item.date <= now)
    .sort((a, b) => a.date - b.date);
  if (parsed.length === 0) return { className: "is-all", buckets: [] };
  const first = parsed[0].date;
  const last = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const spanDays = Math.max(1, localDayOrdinal(last) - localDayOrdinal(first) + 1);
  if (spanDays <= 62) {
    const buckets = [];
    const cursor = new Date(first.getFullYear(), first.getMonth(), first.getDate());
    while (cursor <= last) {
      buckets.push(makeTrendBucket("", trendDayKey(cursor), trendDayKey(cursor), new Date(cursor)));
      cursor.setDate(cursor.getDate() + 1);
    }
    const labelIndexes = adaptiveTrendLabelIndexes(buckets.length);
    buckets.forEach((bucket, index) => {
      if (labelIndexes.has(index)) bucket.label = `${formatShortMonth(bucket.date)} ${bucket.date.getDate()}`;
    });
    const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
    for (const item of parsed) addPointToBucket(byKey.get(trendDayKey(item.date)), item.point);
    return { className: "is-all is-all-days", buckets };
  }
  const monthSpan = (last.getFullYear() - first.getFullYear()) * 12 + last.getMonth() - first.getMonth() + 1;
  if (monthSpan <= 48) {
    const buckets = [];
    const cursor = new Date(first.getFullYear(), first.getMonth(), 1);
    const limit = new Date(last.getFullYear(), last.getMonth(), 1);
    while (cursor <= limit) {
      buckets.push(makeTrendBucket("", trendMonthKey(cursor), `${formatShortMonth(cursor)} ${cursor.getFullYear()}`, new Date(cursor)));
      cursor.setMonth(cursor.getMonth() + 1);
    }
    const labels = adaptiveTrendLabelIndexes(buckets.length);
    const includeYear = monthSpan > 12;
    buckets.forEach((bucket, index) => {
      if (labels.has(index)) bucket.label = formatShortMonth(bucket.date, includeYear);
    });
    const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
    for (const item of parsed) addPointToBucket(byKey.get(trendMonthKey(item.date)), item.point);
    return { className: "is-all is-all-months", buckets };
  }
  const firstYear = first.getFullYear();
  const lastYear = last.getFullYear();
  const buckets = Array.from({ length: lastYear - firstYear + 1 }, (_, index) => {
    const year = firstYear + index;
    return makeTrendBucket(String(year), String(year), String(year), new Date(year, 0, 1));
  });
  const byKey = new Map(buckets.map((bucket) => [bucket.key, bucket]));
  for (const item of parsed) addPointToBucket(byKey.get(String(item.date.getFullYear())), item.point);
  return { className: "is-all is-all-years", buckets };
}

function buildTrendBuckets(snapshot, period = currentDashboardPeriod()) {
  const generated = snapshot?.generated_at ? new Date(snapshot.generated_at) : new Date();
  const now = Number.isNaN(generated.getTime()) ? new Date() : generated;
  const points = analyticsTrendSource(snapshot, period);
  if (period === "day") return buildDayTrendBuckets(points, now);
  if (period === "month") return buildMonthTrendBuckets(points, now);
  if (period === "all") return buildAllTrendBuckets(points, now);
  return buildWeekTrendBuckets(points, now);
}

function periodAxisLabels(snapshot, period = currentDashboardPeriod()) {
  return buildTrendBuckets(snapshot, period).buckets.map((bucket) => bucket.label);
}

function sparklinePath(values, width = 120, height = 30, pad = 3) {
  const safe = (values || []).map((value) => Number(value || 0)).filter((value) => Number.isFinite(value));
  const series = safe.length >= 2 ? safe : safe.length === 1 ? [safe[0], safe[0]] : [0, 0];
  const max = Math.max(...series);
  const min = Math.min(...series);
  const range = max - min || 1;
  const px = (index) => pad + (index / Math.max(1, series.length - 1)) * (width - pad * 2);
  const py = (value) => pad + (1 - (value - min) / range) * (height - pad * 2);
  return series.map((value, index) => `${index === 0 ? "M" : "L"} ${px(index).toFixed(1)} ${py(value).toFixed(1)}`).join(" ");
}

function renderDashboardPeriodTabs(snapshot = state.snapshot) {
  const active = currentDashboardPeriod();
  return el("div", { class: "period-tabs", role: "tablist", "aria-label": "Usage period" },
    DASHBOARD_PERIODS.map((period) => {
      const missing = dashboardPeriodMissing(snapshot, period.value);
      const pending = missing && period.value === active;
      return el("button", {
        type: "button",
        class: [
          "period-tab",
          period.value === active ? "is-active" : "",
          missing ? "is-missing" : "",
          pending ? "is-pending" : "",
        ].filter(Boolean).join(" "),
        role: "tab",
        "aria-selected": period.value === active ? "true" : "false",
        "aria-busy": pending ? "true" : null,
        dataset: { action: "dashboard-period", value: period.value },
      }, dashboardPeriodLabel(period.value));
    }),
  );
}

function ensureSummarySparkline(container) {
  let svg = container.querySelector('[data-region="period-sparkline"]');
  let path = svg?.querySelector('[data-region="period-sparkline-path"]');
  if (svg && path) return { svg, path };
  clearElement(container);
  svg = svgEl("svg", {
    class: "period-sparkline",
    viewBox: "0 0 120 30",
    "aria-hidden": "true",
    dataset: { region: "period-sparkline" },
  });
  path = svgEl("path", {
    class: "period-sparkline-path",
    d: "",
    dataset: { region: "period-sparkline-path" },
  });
  svg.appendChild(path);
  container.appendChild(svg);
  return { svg, path };
}

function updatePeriodTrend(container, snapshot, period, missing) {
  const { className, buckets } = missing
    ? { className: `is-${period} is-loading`, buckets: Array.from({ length: period === "day" ? 24 : period === "all" ? 12 : period === "month" ? 30 : 7 }, (_, index) => makeTrendBucket(index === 0 ? dashboardPeriodLabel(period) : "", String(index), String(index), new Date())) }
    : buildTrendBuckets(snapshot, period);
  const values = buckets.map((bucket) => bucket.tokens);
  const { svg, path } = ensureSummarySparkline(container);
  svg.dataset.period = period;
  svg.setAttribute("class", `period-sparkline ${className}`);
  const d = sparklinePath(values);
  if (path.getAttribute("d") !== d) path.setAttribute("d", d);

  let axis = container.querySelector('[data-region="period-axis"]');
  if (!axis) {
    axis = el("div", { class: "period-axis", dataset: { region: "period-axis" } });
    container.appendChild(axis);
  }
  const labels = buckets.map((bucket) => ({
    compact: !missing && period === "week"
      ? formatWeekAxisLabel(bucket.label)
      : bucket.label,
    full: [bucket.label, bucket.full].filter(Boolean).join(" · "),
  })).filter((label) => label.compact);
  clearElement(axis);
  for (const label of labels.slice(0, 7)) {
    axis.appendChild(el("span", {
      title: label.full,
      "aria-label": label.full,
    }, label.compact));
  }
}

function ensureSummaryShell(region) {
  let primary = region.querySelector('[data-region="period-summary-card"]');
  let stats = region.querySelector('[data-region="period-summary-stats"]');
  if (primary && stats) return { primary, stats };
  clearElement(region);
  primary = el("div", { class: "aggregate-card period-summary-card", dataset: { region: "period-summary-card" } },
    el("div", { dataset: { region: "period-tabs" } }),
    el("div", { class: "aggregate-value", dataset: { bind: "period-value" } }, "—"),
    el("div", { class: "aggregate-label", dataset: { bind: "period-label" } }, ""),
  );
  stats = el("div", { class: "aggregate-stats period-summary-stats", dataset: { region: "period-summary-stats" } },
    el("strong", { class: "aggregate-model-value", dataset: { bind: "period-cost" } }, "—"),
    el("span", { class: "aggregate-model-meta", dataset: { bind: "period-meta" } }, ""),
    el("div", { class: "period-trend", dataset: { region: "period-trend" } }),
  );
  region.appendChild(primary);
  region.appendChild(stats);
  return { primary, stats };
}

function renderSummary(snapshot, agg) {
  const region = document.querySelector('[data-region="summary"]');
  region.classList.remove("is-error");
  const period = currentDashboardPeriod();
  const report = dashboardReport(snapshot, period);
  const missing = dashboardPeriodMissing(snapshot, period);
  region.classList.toggle("is-period-loading", missing);

  const { primary, stats } = ensureSummaryShell(region);
  const tabs = primary.querySelector('[data-region="period-tabs"]');
  clearElement(tabs);
  tabs.appendChild(renderDashboardPeriodTabs(snapshot));

  const value = primary.querySelector('[data-bind="period-value"]');
  const label = primary.querySelector('[data-bind="period-label"]');
  value.classList.toggle("is-placeholder", missing);
  label.classList.toggle("is-loading", missing);
  if (missing) {
    setNodeText(value, "—");
    setNodeText(label, `Loading ${dashboardPeriodLabel(period)}`);
    scheduleDashboardPeriodRetry(period);
  } else if (report) {
    setNodeText(value, periodTokenDisplay(report));
    setNodeText(label, `${dashboardPeriodLabel(period)} tokens`);
  } else {
    const primaryToken = primaryTokenSummary(snapshot);
    setNodeText(value, primaryToken.headline);
    setNodeText(label, primaryToken.label);
  }

  const cost = stats.querySelector('[data-bind="period-cost"]');
  const meta = stats.querySelector('[data-bind="period-meta"]');
  if (missing) {
    setNodeText(cost, "—");
    setNodeText(meta, `${dashboardPeriodLabel(period)} pending`);
  } else if (report) {
    const messages = report.stats?.message_display || formatCompactTokenCount(report.stats?.messages || 0);
    const sessions = report.stats?.session_display || formatCompactTokenCount(report.stats?.sessions || 0);
    setNodeText(cost, periodCostDisplay(report));
    setNodeText(meta, `${sessions} chats · ${messages} msgs`);
  } else {
    const topModel = snapshot?.top_model?.display || snapshot?.top_model?.model || "—";
    const topModelMeta = snapshot?.top_model
      ? [t("topModel.label"), snapshot.top_model.range || "7D", snapshot.top_model.token_display].filter(Boolean).join(" · ")
      : `${t("topModel.label")} · 7D`;
    setNodeText(cost, topModel);
    setNodeText(meta, topModelMeta);
  }
  updatePeriodTrend(stats.querySelector('[data-region="period-trend"]'), snapshot, period, missing);
}

function meterMarkup(quota, now, stale, plan) {
  const radius = 24;
  const circumference = 2 * Math.PI * radius;
  const used = Math.max(0, Math.min(100, Number(quota.used_percent || 0)));
  const dashOffset = circumference - (circumference * used / 100);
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
  shell.appendChild(el("div", { class: "meter-value" }, quota.used_display || `${Math.round(used)}%`));

  // Stale meters stay visually subdued without adding repeated status text
  // below every quota ring.
  return el("div", { class: `quota-meter status-${severity}${quotaStale ? " is-stale" : ""}` },
    shell,
    el("div", { class: "meter-label" }, label),
    ageText ? el("div", { class: "meter-age", title: ageText === "now" ? t("meter.resettingNow") : t("meter.resetsIn", { age: ageText }) },
      iconClock(),
      el("span", {}, ageText),
    ) : null,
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
  if (plan.status !== "supported" || !Array.isArray(plan.quotas) || plan.quotas.length === 0) return "muted";
  let worst = "healthy";
  for (const q of plan.quotas) {
    const sev = severityFromUsedPercent(Number(q.used_percent || 0));
    if (sev === "danger") return "danger";
    if (sev === "warning") worst = "warning";
  }
  return worst;
}

function providerMeta(plan) {
  const parts = [];
  if (plan.plan) parts.push(formatPlanName(plan.plan));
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
  const headlineSev = headline === null ? null : severityFromUsedPercent(headline);
  const card = el("article", {
    class: `provider-card status-${severity}`,
    dataset: { providerCard: id, providerId: id },
  });

  const displayQuotas = displayQuotasForPlan(plan);
  const canCollapse = Boolean(plan.detail || displayQuotas.length);
  const nameRow = providerNameRow(plan, collapsed, canCollapse);
  const headerLeft = el("div", {}, nameRow,
    providerMeta(plan) ? el("div", { class: "provider-meta" }, providerMeta(plan)) : null,
  );

  // Right column packs the source/status pill alongside the headline
  // % (when applicable). The OnWatch idiom is a single inline row of
  // `via X 72%`, so we render source first then the percent.
  const headerRight = el("div", { class: "provider-header-right" });
  if (plan.status === "supported") {
    const sourceLabel = compactSourceLabel(plan.source);
    if (sourceLabel) headerRight.appendChild(el("span", { class: "provider-age" }, sourceLabel));
  } else {
    headerRight.appendChild(el("span", { class: "provider-status-pill" }, humanizeStatus(plan.status)));
  }
  if (headlineSev) {
    headerRight.appendChild(el("span", {
      class: `provider-headline-percent status-${headlineSev}`,
      title: "Highest used quota for this provider",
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
    const list = el("div", { class: "provider-quotas" });
    body.appendChild(list);
    fillCardQuotas(list, nameRow, plan, displayQuotas, quota => meterMarkup(quota, now, stale, plan));
  }
  card.appendChild(body);
  return card;
}

function renderProviders(plans, now, stale) {
  const region = document.querySelector('[data-region="providers"]');
  region.innerHTML = "";
  if (!Array.isArray(plans) || plans.length === 0) {
    region.appendChild(el("div", { class: "provider-detail" }, t("provider.none")));
    return;
  }
  for (const plan of plans) {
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

function normalizeHeatmapDays(days, selection, now = new Date()) {
  const source = new Map();
  for (const day of days || []) {
    const key = String(day?.date || "").slice(0, 10);
    if (!key) continue;
    source.set(key, day);
  }
  if (!selection || selection === "rolling") return days || [];
  const rolling = heatmapRollingOption(selection);
  if (rolling) {
    if (source.size === 0) return [];
    const end = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const start = new Date(end.getFullYear(), end.getMonth(), end.getDate());
    start.setDate(start.getDate() - (rolling.days - 1));
    return heatmapDateRange(start, end).map((date) => source.get(date) || emptyHeatmapDay(date));
  }
  const year = Number(selection);
  if (!Number.isInteger(year) || year < 1970 || year > 3000) return days || [];
  const nowYear = now.getFullYear();
  const start = new Date(year, 0, 1);
  const end = year === nowYear
    ? new Date(now.getFullYear(), now.getMonth(), now.getDate())
    : new Date(year, 11, 31);
  return heatmapDateRange(start, end).map((date) => source.get(date) || emptyHeatmapDay(date));
}

function heatmapSelectionLabel(selection, range) {
  const rolling = heatmapRollingOption(selection);
  if (rolling) return rolling.label;
  return selection;
}

function heatmapTooltipText(day) {
  const model = day.model_display || day.model || "—";
  return [
    day.date || t("heatmap.unknownDate"),
    t("heatmap.tokens", { value: day.token_display || "0" }),
    t("heatmap.model", { model }),
    day.cost_display || "$0.00",
  ].join(" · ");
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

function renderHomeHeatmap(snapshot) {
  const region = document.querySelector('[data-region="home-heatmap"]');
  if (!region) return;
  region.innerHTML = "";
  const enabled = state.settings?.home_heatmap_enabled !== false;
  region.classList.toggle("hidden", !enabled);
  if (!enabled) return;
  region.classList.toggle("is-stale", Boolean(snapshot?.heatmap?.stale));

  const days = Array.isArray(snapshot?.heatmap?.days) ? snapshot.heatmap.days : [];
  const now = snapshot?.generated_at ? new Date(snapshot.generated_at) : new Date();
  const safeNow = isNaN(now.getTime()) ? new Date() : now;
  const options = heatmapYearOptions(days, safeNow);
  const optionValues = new Set(options.map((option) => option.value));
  if (!optionValues.has(state.heatmapSelection)) state.heatmapSelection = "rolling";
  const visibleDays = normalizeHeatmapDays(days, state.heatmapSelection, safeNow);
  const activeDays = visibleDays.filter((day) => Number(day.tokens || 0) > 0).length;
  const range = snapshot?.heatmap?.range || "365D";
  const freshness = heatmapFreshnessLabel(snapshot?.heatmap, safeNow.getTime());
  const subtitle = activeDays
    ? `${t("heatmap.activeDays", { count: activeDays })} · ${heatmapSelectionLabel(state.heatmapSelection, range)}`
    : `${t("heatmap.noUsage")} · ${heatmapSelectionLabel(state.heatmapSelection, range)}`;
  region.appendChild(el("div", { class: "heatmap-header" },
    el("div", {},
      el("div", { class: "heatmap-title" }, t("heatmap.title")),
      el("div", { class: "heatmap-subtitle" }, freshness ? `${subtitle} · ${freshness}` : subtitle),
    ),
    el("select", {
      class: "heatmap-year-select",
      "aria-label": t("heatmap.rangeAria"),
      dataset: { role: "heatmap-year" },
    }, options.map((option) => {
      const node = el("option", { value: option.value }, option.label);
      if (option.value === state.heatmapSelection) node.selected = true;
      return node;
    })),
  ));

  if (visibleDays.length === 0) {
    region.appendChild(el("div", { class: "heatmap-empty" }, t("heatmap.empty")));
    return;
  }

  const grid = el("div", { class: "heatmap-grid", role: "list" });
  const firstDate = parseHeatmapDate(visibleDays[0]?.date);
  const leading = firstDate ? firstDate.getDay() : 0;
  for (let i = 0; i < leading; i++) {
    grid.appendChild(el("span", { class: "heatmap-cell is-placeholder", "aria-hidden": "true" }));
  }
  for (const day of visibleDays) {
    const tooltip = heatmapTooltipText(day);
    const level = Math.max(0, Math.min(4, Number(day.level || 0)));
    grid.appendChild(el("span", {
      class: "heatmap-cell",
      role: "listitem",
      tabindex: "0",
      title: tooltip,
      "aria-label": tooltip,
      dataset: { level: String(level), tooltip, date: day.date || "" },
    }));
  }
  const wrap = el("div", { class: "heatmap-grid-wrap" }, grid);
  region.appendChild(wrap);
  window.requestAnimationFrame?.(() => {
    wrap.scrollLeft = wrap.scrollWidth;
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
  tooltip.textContent = text;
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

function paintSnapshot(snapshot) {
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
  renderHeader(snapshot, agg);
  renderTokensStrip(snapshot.tokens, snapshot.errors);
  renderSummary(snapshot, agg);
  renderProviders(snapshot.plans, now, stale);
  renderHomeHeatmap(snapshot);
  renderErrors(snapshot.errors);
  updateAuthRecoveryRefresh(snapshot);
  renderSettingsIfOpen(state.settings);
  document.querySelector('[data-bind="generated"]').textContent = snapshot.generated_at
    ? t("footer.snapshot", { age: formatRelativeTime(snapshot.generated_at) })
    : "";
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
    o.value = quota.value; o.textContent = quota.label;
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
        buildSegment("title-mode", "tpm", "TPM"),
        buildSegment("title-mode", "tps", "TPS"),
      ),
      el("nav", { class: "segmented", role: "tablist", "aria-label": t("settings.widthMode"), dataset: { segmented: "width-mode" } },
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
  return (REAL_PLAN_PROVIDERS.find((p) => p.value === provider) || PLAN_PROVIDERS.find((p) => p.value === provider) || {}).label || provider;
}

function providerHint(provider) {
  return (REAL_PLAN_PROVIDERS.find((p) => p.value === provider) || {}).hint || "";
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
  if (compact[quota]) return compact[quota];
  const plan = (state.snapshot?.plans || []).find((item) => item.provider === "antigravity");
  return plan?.quotas?.find((item) => item.key === quota)?.label || quota;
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

function quotaMetricPercent(quota, semantics = "remaining") {
  if (semantics === "used") return quotaUsedPercent(quota);
  const remaining = boundedQuotaPercent(quota?.remaining_percent);
  if (remaining !== null) return remaining;
  return 100 - quotaUsedPercent(quota);
}

function normalizeProviderId(value) {
  const provider = String(value || "").trim();
  return provider && provider !== "auto" ? provider : "";
}

function selectedProviderOrder(settings) {
  const order = Array.isArray(settings.provider_order) ? settings.provider_order.slice() : [];
  const visible = Array.isArray(settings.visible_providers) ? settings.visible_providers.slice() : [];
  const baseVisible = Array.isArray(settings.provider_visible_base) ? settings.provider_visible_base.slice() : [];
  const seen = new Set();
  const out = [];
  for (const rawProvider of order.concat(visible, baseVisible, REAL_PLAN_PROVIDERS.map((p) => p.value))) {
    const provider = normalizeProviderId(rawProvider);
    if (!provider) continue;
    if (seen.has(provider)) continue;
    seen.add(provider);
    out.push(provider);
  }
  return out;
}

function visibleProviderSet(settings) {
  const fallback = ["claude_code", "codex", "grok"];
  const visible = Array.isArray(settings.visible_providers) ? settings.visible_providers : fallback;
  return new Set(visible.map(normalizeProviderId).filter(Boolean));
}

function desiredProviderSet(settings) {
  const fallback = Array.isArray(settings.visible_providers) ? settings.visible_providers : ["claude_code", "codex", "grok"];
  const visible = Array.isArray(settings.provider_visible_base) ? settings.provider_visible_base : fallback;
  return new Set(visible.map(normalizeProviderId).filter(Boolean));
}

function selectionKey(sel) {
  return `${sel.provider || "auto"}|${sel.quota || "auto"}`;
}

function parseSelectionKey(key) {
  const [provider, quota] = String(key || "").split("|");
  return { provider: provider || "auto", quota: canonicalQuotaKey(quota || "auto") };
}

function titleTokenMetrics(settings) {
  if ((settings.width_mode || "short") === "short") {
    return [settings.token_short_metric || "today_tokens"];
  }
  const metrics = Array.isArray(settings.token_long_metrics) ? settings.token_long_metrics : [];
  return metrics.length ? metrics.slice(0, MAX_LONG_SELECTIONS) : ["today_tokens", "seven_day_tokens"];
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
    .map((sel) => Object.assign({}, sel, { quota: canonicalQuotaKey(sel.quota) }))
    .slice(0, MAX_LONG_SELECTIONS);
  if (hasSelections && selections.length === 0) return [];
  return visible.length ? visible : defaultPlanLongSelections(settings);
}

function titlePlanSelections(settings) {
  if ((settings.width_mode || "short") === "short") {
    const sel = settings.plan_short_selection || {};
    return [{ provider: sel.provider || "auto", quota: sel.quota || "auto" }];
  }
  return planLongSelectionsForModeSwitch(settings);
}

function quotaSelectionOptions(settings) {
  const visible = visibleProviderSet(settings);
  const options = [
    (() => {
      const selection = defaultPlanSelection(settings, "auto");
      return {
        provider: "auto",
        quota: selection.quota,
        title: `Auto - ${quotaLabel(selection.quota)}`,
        detail: `${quotaLabel(selection.quota)} · best available`,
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
      const detailLabel = String(quota.label || quotaLabel(quotaKey)).replace(" window", "");
      options.push({
        provider,
        quota: quotaKey,
        title: `${providerLabel(provider)} - ${quotaLabel(quotaKey)}`,
        detail: `${detailLabel} · ${provider}`,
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
    const semantics = settings.plan_value_semantics || "remaining";
    const parts = statusPlanPreviewSelections(settings).map((sel) => {
      const match = findQuotaForSelection(sel, state.snapshot, settings);
      if (!match) return "";
      return `${Math.round(quotaMetricPercent(match.quota, semantics))}%`;
    }).filter(Boolean);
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
  if (sel.quota && sel.quota !== "auto") {
    return [Object.assign({}, sel, { quota: canonicalQuotaKey(sel.quota) })];
  }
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
    for (const quota of displayQuotasForPlan(plan)) {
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
  const normalize = (value, fallback) => /^#[0-9a-f]{6}$/i.test(String(value || "").trim())
    ? String(value).trim().toUpperCase()
    : fallback;
  return {
    low: normalize(source.low, DEFAULT_STATUS_ICON_HEAT_COLOR_SCALE.low),
    medium: normalize(source.medium, DEFAULT_STATUS_ICON_HEAT_COLOR_SCALE.medium),
    high: normalize(source.high, DEFAULT_STATUS_ICON_HEAT_COLOR_SCALE.high),
  };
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
  const enabled = settings.status_icon_heat_enabled !== false;
  const mode = settings.status_icon_heat_color_mode === "custom" ? "custom" : "theme";
  const scale = statusIconHeatColorScale(settings);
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
      el("label", { class: "field" },
        el("span", {}, t("settings.iconHeatQuota")),
        renderStatusIconHeatQuotaSelect(settings, !enabled),
      ),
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
      checked: selected.has(metric.value),
      disabled: selected.size >= MAX_LONG_SELECTIONS && !selected.has(metric.value),
      value: metric.value,
      dataset: { role: "status-token-metric" },
    }),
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

function renderPlanQuotaPicker(settings) {
  const selected = new Set(titlePlanSelections(settings).map(selectionKey));
  const options = quotaSelectionOptions(settings);
  const semantics = settings.plan_value_semantics || "remaining";
  const rows = options.map((opt) => el("label", { class: "settings-check-item" },
    el("input", {
      type: "checkbox",
      checked: selected.has(selectionKey(opt)),
      disabled: selected.size >= MAX_LONG_SELECTIONS && !selected.has(selectionKey(opt)),
      value: selectionKey(opt),
      dataset: { role: "status-plan-quota" },
    }),
    el("span", {},
      el("strong", {}, opt.title),
      el("small", {}, opt.detail),
    ),
  ));
  return el("div", { class: "settings-subsection" },
    el("div", { class: "settings-subhead" },
      el("span", {}, t("settings.displayValue")),
    ),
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
      dataset: { providerOrderRow: provider },
    },
      el("span", {
        class: "provider-drag-handle",
        draggable: "true",
        role: "button",
        tabindex: "0",
        title: t("settings.dragToReorder"),
        "aria-label": t("settings.dragProvider", { provider: providerLabel(provider) }),
        dataset: { providerDrag: provider },
      }, "⋮⋮"),
      el("div", { class: "provider-order-main" },
        el("strong", {}, providerLabel(provider)),
        el("small", {}, providerHint(provider)),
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
    el("h3", {}, t("settings.providerOrder")),
    el("div", { class: "settings-card" },
      el("p", { class: "settings-help" }, t("settings.providerOrderHelp")),
      el("div", { class: "provider-order-list" }, rows),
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

function renderIconAnimationCurveEditor(settings) {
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
      el("strong", {}, t("settings.speedCurve")),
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
  const enabled = settings.status_icon_animation_enabled === true;
  return el("section", { class: "drawer-section" },
    el("h3", {}, t("settings.iconMotion")),
    el("div", { class: "settings-card" },
      el("label", { class: "field field-checkbox" },
        el("input", {
          type: "checkbox",
          dataset: { setting: "status_icon_animation_enabled" },
          checked: enabled,
        }),
        el("span", {},
          el("strong", {}, t("settings.iconShake")),
          el("small", {}, t("settings.iconShakeHelp")),
        ),
      ),
      enabled ? renderIconAnimationCurveEditor(settings) : null,
    ),
  );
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

function renderThemeSwatchPicker(settings) {
  const active = normalizeVisualThemeId(settings?.visual_theme);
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
    el("button", { type: "button", class: "settings-nav-btn", dataset: { action: "close-settings" }, title: t("settings.back") }, "‹"),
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
    el("div", { class: "settings-card" },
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
          s.value = settings.visual_design || "default";
          return s;
        })(),
      ),
      el("label", { class: "field" },
        el("span", {}, t("settings.visualTheme")),
        (() => {
          const s = el("select", { dataset: { setting: "visual_theme" } },
            VISUAL_THEMES.map((theme) => el("option", { value: theme.value }, visualThemeLabel(theme))),
          );
          s.value = settings.visual_theme || "default";
          return s;
        })(),
      ),
      renderThemeSwatchPicker(settings),
      renderStatusIconSettings(settings),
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
      el("p", { class: "settings-help" }, t("settings.appearanceHelp")),
      el("label", { class: "field field-checkbox" },
        el("input", {
          type: "checkbox",
          dataset: { setting: "home_heatmap_enabled" },
          checked: settings.home_heatmap_enabled !== false,
        }),
        el("span", {},
          el("strong", {}, t("settings.dailyHeatmap")),
          el("small", {}, t("settings.dailyHeatmapHelp")),
        ),
      ),
      renderSettingsToggle(
        "surface_mode",
        surfaceModeKeepsDesktop(settings),
        "settings.keepOnDesktop",
        "settings.keepOnDesktopHelp",
      ),
    ),
  ));

  drawer.appendChild(renderStatusIconAnimationSettings(settings));

  const statusCard = el("div", { class: "settings-card" },
    el("div", { class: "settings-options" }, STATUS_BAR_MODES.map((mode) => renderStatusModeOption(settings, mode))),
    el("div", { class: "settings-divider" }),
    (settings.title_mode || "token") === "plan" ? renderPlanQuotaPicker(settings) : null,
    (settings.title_mode || "token") === "token" ? renderTokenMetricPicker(settings) : null,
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
      el("p", { class: "settings-help" }, t("settings.refreshHelp")),
      el("label", { class: "field field-checkbox" },
        el("input", {
          type: "checkbox",
          dataset: { setting: "plan_antigravity_local_discovery" },
          checked: settings.plan_antigravity_local_discovery !== false,
        }),
        el("span", {},
          el("strong", {}, t("settings.antigravityDiscovery")),
          el("small", {}, t("settings.antigravityDiscoveryHelp")),
        ),
      ),
      el("button", { type: "button", class: "settings-command-btn", dataset: { action: "open-diagnostics" } }, t("settings.openDiagnostics")),
      renderSettingsToggle(
        "launch_at_login",
        settings.launch_at_login === true,
        "settings.launchAtLogin",
        "settings.launchAtLoginHelp",
      ),
    ),
  ));

  const proxySection = renderProxySettingsSection();
  if (proxySection) drawer.appendChild(proxySection);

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

function setDrawerOpen(open) {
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
  }
  document.querySelector(".menubar-panel")?.classList.toggle("is-settings-open", open);
  const btn = document.querySelector('[data-action="settings"]');
  if (btn) btn.setAttribute("aria-pressed", open ? "true" : "false");
  window.dispatchEvent(new Event("decadeContentChanged"));
}

function renderSettingsDrawerPreservingPosition(settings) {
  const drawer = document.querySelector('[data-region="settings"]');
  const scrollTop = drawer?.scrollTop || 0;
  const active = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const selector = active?.dataset?.setting
    ? `[data-setting="${cssEscape(active.dataset.setting)}"]${active.dataset.value ? `[data-value="${cssEscape(active.dataset.value)}"]` : ""}`
    : active?.dataset?.segment
      ? `[data-segment="${cssEscape(active.dataset.segment)}"][data-value="${cssEscape(active.dataset.value || "")}"]`
      : null;
  renderSettingsDrawer(settings);
  if (drawer) drawer.scrollTop = scrollTop;
  if (selector) document.querySelector(selector)?.focus?.({ preventScroll: true });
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
      document.querySelector('[data-bind="subtitle"]').textContent = stale
        ? t("snapshot.staleRefreshFailed")
        : t("snapshot.refreshFailedCached");
      // If the warm snapshot is now older than STALE_SNAPSHOT_MS, demote
      // the visible meters so the user reads "this is stale" instead of
      // assuming the displayed numbers are fresh. Without this, a long-
      // running outage would leave a 5-minute-old snapshot rendered as
      // if it were live.
      if (stale) {
        renderProviders(state.snapshot.plans, Date.now(), true);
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
    if (payload.report_status === "running") {
      showToast(payload.report_message || t("toast.reportRunning"), 4000, "warning");
      blockRefreshRetry(payload.report_retry_after_ms || 30000, true, baselineMs, requestedPeriod);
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
      document.querySelector('[data-bind="subtitle"]').textContent = timedOut
        ? t("snapshot.reportRunningCached")
        : t("snapshot.refreshFailedCached");
      showToast(
        timedOut ? t("toast.reportRunning") : t("toast.refreshFailed"),
        4000,
        timedOut ? "warning" : "error",
      );
      if (timedOut) blockRefreshRetry(30000, true, baselineMs, requestedPeriod);
      const snapshotMs = snapshotGeneratedAtMs(state.snapshot);
      if (isSnapshotQuotaStale(snapshotMs)) {
        renderProviders(state.snapshot.plans, Date.now(), true);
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

function scheduleOpenRefresh(attempt = 0) {
  if (!state.popoverVisible) return;
  if (state.openRefreshTimer) {
    window.clearTimeout(state.openRefreshTimer);
    state.openRefreshTimer = null;
  }
  const delays = [1200, 2600, 5200];
  const delay = delays[Math.min(attempt, delays.length - 1)];
  state.openRefreshTimer = window.setTimeout(() => {
    state.openRefreshTimer = null;
    if (!state.popoverVisible) return;
    if (state.inflight || state.settingsSaving) {
      if (attempt < delays.length - 1) scheduleOpenRefresh(attempt + 1);
      return;
    }
    fetchSnapshot(false).then((ok) => {
      if (!state.popoverVisible) return;
      if (ok) scheduleSnapshotRefresh();
      if (attempt < delays.length - 1) scheduleOpenRefresh(attempt + 1);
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

async function persistSettings(patch, options = {}) {
  if (!patch || typeof patch !== "object") return false;
  if (!state.settingsPersisted) {
    state.settingsPersisted = cloneSettings(state.settings || {});
  }

  const renderSettingsState = (settings) => {
    state.settings = settings;
    applyDocumentThemes(settings);
    if (state.snapshot) renderHomeHeatmap(state.snapshot);
    renderSettingsDrawerPreservingPosition(settings);
    applySettingsBusyState();
  };

  if (Object.prototype.hasOwnProperty.call(patch, "visual_theme")) state.randomVisualTheme = "";
  state.settingsSeq++;
  const pendingPatch = options.pendingPatch && typeof options.pendingPatch === "object"
    ? options.pendingPatch
    : patch;
  state.settingsPendingPatch = Object.assign({}, state.settingsPendingPatch || {}, pendingPatch);
  if (Array.isArray(options.providerOrder)) {
    state.settingsPendingProviderOrder = options.providerOrder.slice();
  }
  renderSettingsState(Object.assign({}, state.settings || {}, patch));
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
        let currentPatch = state.settingsPendingPatch;
        const currentProviderOrder = state.settingsPendingProviderOrder;
        state.settingsPendingPatch = null;
        state.settingsPendingProviderOrder = null;
        const persistedBefore = cloneSettings(state.settingsPersisted || {});
        if (Array.isArray(currentProviderOrder)) {
          const trustedSettings = Object.assign({}, persistedBefore, currentPatch);
          currentPatch = Object.assign(
            {},
            currentPatch,
            providerOrderSettingsPatch(currentProviderOrder, trustedSettings),
          );
        }
        const requestSettings = Object.assign({}, persistedBefore, currentPatch);
        try {
          const res = await fetchWithTimeout("./api/settings", {
            method: "PUT",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(requestSettings),
          }, SETTINGS_TIMEOUT_MS);
          if (!res.ok) throw statusError("settings", res.status);
          const saved = await res.json();
          state.settingsPersisted = cloneSettings(saved);
          reloadVisualDesign = reloadVisualDesign || visualDesignChanged(persistedBefore, saved, currentPatch);
          savedAny = true;
          renderSettingsState(Object.assign({}, saved, state.settingsPendingPatch || {}));
        } catch (err) {
          failedAny = true;
          state.settingsSeq++;
          renderSettingsState(Object.assign({}, persistedBefore, state.settingsPendingPatch || {}));
          showToast(t("settings.saveFailedToast"), 4000, "error");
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

    if (savedAny && reloadVisualDesign) {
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
  if (key === "status_icon_heat_quota_selection") {
    return persistSettings({ status_icon_heat_quota_selection: parseSelectionKey(value) });
  }
  if (key === "status_icon_heat_color_mode") {
    return persistSettings({ status_icon_heat_color_mode: value });
  }
  if (key.startsWith("status_icon_heat_color_")) {
    const stop = key.slice("status_icon_heat_color_".length);
    if (!["low", "medium", "high"].includes(stop)) return false;
    const scale = statusIconHeatColorScale(state.settings || {});
    scale[stop] = String(value || "").toUpperCase();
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
  let current = titleTokenMetrics(state.settings || {});
  if (checked && !current.includes(metric)) {
    if (current.length >= MAX_LONG_SELECTIONS) return false;
    current = current.concat(metric);
  } else if (!checked) {
    current = current.filter((m) => m !== metric);
    if (current.length === 0) return false;
  }
  return persistSettings({
    title_mode: "token",
    width_mode: current.length > 1 ? "long" : "short",
    token_short_metric: current[0],
    token_long_metrics: current.slice(0, MAX_LONG_SELECTIONS),
  });
}

function updatePlanQuotaSelection(key, checked) {
  let current = titlePlanSelections(state.settings || {});
  const hasKey = new Set(current.map(selectionKey));
  if (checked && !hasKey.has(key)) {
    if (current.length >= MAX_LONG_SELECTIONS) return false;
    current = current.concat(parseSelectionKey(key));
  } else if (!checked) {
    current = current.filter((sel) => selectionKey(sel) !== key);
    if (current.length === 0) return false;
  }
  return persistSettings({
    title_mode: "plan",
    width_mode: current.length > 1 ? "long" : "short",
    plan_short_selection: current[0],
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
  return persistSettings(providerOrderSettingsPatch(next), {
    pendingPatch: { provider_order: next },
    providerOrder: next,
  });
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
  return persistSettings(providerOrderSettingsPatch(next), {
    pendingPatch: { provider_order: next },
    providerOrder: next,
  });
}

function providerOrderSettingsPatch(nextOrder, settings = state.settings || {}) {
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
    if (state.providerVisibilityGuardTimer) {
      window.clearTimeout(state.providerVisibilityGuardTimer);
    }
    state.providerVisibilityGuardPending = true;
    state.providerVisibilityGuardInput = null;
    state.providerVisibilityGuardTimer = window.setTimeout(() => {
      state.providerVisibilityGuardPending = false;
      state.providerVisibilityGuardInput = null;
      state.providerVisibilityGuardTimer = null;
    }, 0);
  }
  state.draggingProvider = "";
  document.querySelectorAll(".provider-order-row").forEach((row) => {
    row.classList.remove("is-dragging", "is-drop-before", "is-drop-after");
  });
}

function guardProviderVisibilityClick(input) {
  if (!state.providerVisibilityGuardPending) {
    state.providerVisibilityGuardInput = null;
    return false;
  }
  state.providerVisibilityGuardPending = false;
  state.providerVisibilityGuardInput = input;
  return true;
}

function guardProviderVisibilityChange(input) {
  const guarded = state.providerVisibilityGuardPending
    || state.providerVisibilityGuardInput === input;
  if (guarded) {
    state.providerVisibilityGuardPending = false;
    state.providerVisibilityGuardInput = null;
  }
  return guarded;
}

function clearProviderVisibilityGuard() {
  state.providerVisibilityGuardPending = false;
  state.providerVisibilityGuardInput = null;
  if (state.providerVisibilityGuardTimer) {
    window.clearTimeout(state.providerVisibilityGuardTimer);
    state.providerVisibilityGuardTimer = null;
  }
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

function attachHandlers() {
  // Top-level icon buttons.
  document.querySelector('[data-action="settings"]')?.addEventListener("click", () => setDrawerOpen(!state.drawerOpen));
  document.querySelector('[data-action="refresh"]')?.addEventListener("click", () => {
    if (state.inflight || state.settingsSaving) return;
    refreshAndReport().then((ok) => {
      if (ok) scheduleSnapshotRefresh();
    });
  });
  document.querySelector('[data-action="close-popover"]')?.addEventListener("click", () => {
    if (nativeBridgeAvailable("decadeAction")) {
      postDecadeAction("close");
      return;
    }
    window.close();
  });

  // Delegate inside the drawer + provider list.
  document.addEventListener("click", (event) => {
    const target = event.target;
    if (!(target instanceof Element)) return;
    const providerVisibleToggle = target.closest?.(".provider-visible-toggle");
    const providerVisibleInput = target instanceof HTMLInputElement && target.dataset.role === "provider-visible"
      ? target
      : providerVisibleToggle?.querySelector?.('input[data-role="provider-visible"]');
    if (providerVisibleInput && guardProviderVisibilityClick(providerVisibleInput)) {
      event.preventDefault();
      event.stopPropagation?.();
      restoreProviderVisibilityInput(providerVisibleInput);
      return;
    }
    if (!providerVisibleInput && state.providerVisibilityGuardPending) {
      clearProviderVisibilityGuard();
    }
    hideContextMenu();
    const dashboardPeriod = target.closest('[data-action="dashboard-period"]');
    if (dashboardPeriod) {
      const next = dashboardPeriod.dataset.value || "week";
      if (!DASHBOARD_PERIODS.some((period) => period.value === next)) return;
      if (next !== state.dashboardPeriod) {
        state.dashboardPeriod = next;
        if (state.dashboardPeriodRetryPeriod && state.dashboardPeriodRetryPeriod !== next) clearDashboardPeriodRetry();
        const snapshot = state.snapshot || {};
        const periodReady = snapshotHasDashboardPeriod(snapshot, next);
        if (!periodReady) state.dashboardPeriodRetryPeriod = next;
        renderSummary(snapshot, aggregateStatus(snapshot.plans || [], state.settings));
        if (!periodReady) scheduleDashboardPeriodRetry(next);
        window.dispatchEvent(new Event("decadeContentChanged"));
      }
      return;
    }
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
        renderProviders(snapshot.plans, now, isSnapshotQuotaStale(snapshotMs));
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
          persistSettings({
            title_mode: "plan",
            width_mode: state.settings?.width_mode || "short",
            plan_short_selection: state.settings?.plan_short_selection || { provider: "auto", quota: "auto" },
            plan_long_selections: selections.slice(0, MAX_LONG_SELECTIONS),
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
        persistSettings({
          title_mode: "plan",
          width_mode: state.settings?.width_mode || "short",
          plan_short_selection: state.settings?.plan_short_selection || { provider: "auto", quota: "auto" },
          plan_long_selections: selections.slice(0, MAX_LONG_SELECTIONS),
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
    const handle = target.closest("[data-provider-drag]");
    if (!handle) return;
    const provider = handle.dataset.providerDrag;
    if (!provider) return;
    state.draggingProvider = provider;
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = "move";
      event.dataTransfer.setData("text/plain", provider);
    }
    handle.closest("[data-provider-order-row]")?.classList.add("is-dragging");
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
      renderProviders(snapshot.plans, now, isSnapshotQuotaStale(snapshotMs));
    }
  });

  document.addEventListener("change", (event) => {
    const t = event.target;
    if (!(t instanceof HTMLElement)) return;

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
      if (guardProviderVisibilityChange(t)) {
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
    if (role === "heatmap-year" && t instanceof HTMLSelectElement) {
      state.heatmapSelection = t.value || "rolling";
      if (state.snapshot) renderHomeHeatmap(state.snapshot);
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
    const footer = panel.querySelector(".menubar-footer");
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
        + (body?.scrollHeight || 0)
        + (footer?.offsetHeight || 0),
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

function stopPopoverTimers() {
  state.popoverVisible = false;
  document.documentElement.classList.add("is-popover-hidden");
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
  hideToast();
  updateSettingsSaveStatus("");
  if (state.postReportRefreshTimer) {
    window.clearTimeout(state.postReportRefreshTimer);
    state.postReportRefreshTimer = null;
  }
  if (state.settingsStatusTimer) {
    window.clearTimeout(state.settingsStatusTimer);
    state.settingsStatusTimer = null;
  }
  if (state.refreshRetryTimer) {
    window.clearTimeout(state.refreshRetryTimer);
    state.refreshRetryTimer = null;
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
  document.documentElement.classList.remove("is-popover-hidden");
  state.popoverVisible = true;
  watchPopoverHeight();
  state.popoverOpenGeneration += 1;
  const openGeneration = state.popoverOpenGeneration;
  afterNextPaint(() => {
    if (!state.popoverVisible || openGeneration !== state.popoverOpenGeneration) return;
    rotateRandomVisualTheme();
    if (state.settingsSaving) return;
    if (state.inflight) {
      scheduleOpenRefresh();
      return;
    }
    if (state.snapshot !== null) {
      scheduleOpenRefresh();
      scheduleSnapshotRefresh();
      return;
    }
    fetchSnapshot(false).then((ok) => {
      if (!state.popoverVisible || openGeneration !== state.popoverOpenGeneration || !ok) return;
      scheduleOpenRefresh();
      scheduleSnapshotRefresh();
    });
  });
}

window.addEventListener("decadePopoverHidden", stopPopoverTimers);
window.addEventListener("pagehide", stopPopoverTimers);
window.addEventListener("decadePopoverShown", resumePopoverRefresh);

document.addEventListener("DOMContentLoaded", async () => {
  attachHandlers();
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
  if (ok) scheduleOpenRefresh();
  // Start the resize bridge after the first paint so we report a real
  // height, not the empty skeleton's.
  watchPopoverHeight();
  if (ok) scheduleSnapshotRefresh();
});
