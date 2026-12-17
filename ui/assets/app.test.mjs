import assertModule from "assert";
import { readFileSync } from "fs";
import vm from "vm";

const assert = assertModule.strict || assertModule;

const tests = [];

function test(name, fn) {
  tests.push({ name, fn });
}

function last(items) {
  return items[items.length - 1];
}

function cloneValue(value) {
  return typeof structuredClone === "function"
    ? structuredClone(value)
    : JSON.parse(JSON.stringify(value));
}

// The project ships no skins, so tests that need to exercise the theming
// engine register a scratch one first. This mirrors what a fork adding its own
// theme does, and keeps the engine covered without bundling anyone's artwork.
function registerTestTheme(api, value = "scratch", effects = null) {
  api.VISUAL_THEMES.push({ value, label: "Scratch", detail: "Test skin." });
  if (effects) api.THEME_EFFECT_SPECS[value] = effects;
  return value;
}

async function runTests() {
  let failed = 0;
  for (const [index, item] of tests.entries()) {
    try {
      await item.fn();
      console.log(`ok ${index + 1} - ${item.name}`);
    } catch (err) {
      failed += 1;
      console.error(`not ok ${index + 1} - ${item.name}`);
      console.error(err && err.stack ? err.stack : err);
    }
  }
  console.log(`1..${tests.length}`);
  console.log(`# tests ${tests.length}`);
  console.log(`# pass ${tests.length - failed}`);
  console.log(`# fail ${failed}`);
  if (failed > 0) process.exitCode = 1;
}

class FakeElement {
  constructor(tag = "div") {
    this.tagName = tag.toUpperCase();
    this.children = [];
    this.dataset = {};
    this.style = {};
    this.attributes = new Map();
    this.textContent = "";
    this._innerHTML = "";
    Object.defineProperty(this, "innerHTML", {
      get: () => this._innerHTML,
      set: (value) => {
        this._innerHTML = String(value || "");
        this.children = [];
      },
    });
    this.scrollTop = 0;
    this.scrollLeft = 0;
    this.offsetHeight = 0;
    this.scrollHeight = 0;
    this._classSet = new Set();
    Object.defineProperty(this, "className", {
      get: () => Array.from(this._classSet).join(" "),
      set: (value) => {
        this._classSet = new Set(String(value || "").split(/\s+/).filter(Boolean));
      },
    });
    this.classList = {
      add: (...names) => names.forEach((name) => this._classSet.add(String(name))),
      remove: (...names) => names.forEach((name) => this._classSet.delete(String(name))),
      toggle: (name, force) => {
        const key = String(name);
        const shouldAdd = force === undefined ? !this._classSet.has(key) : Boolean(force);
        if (shouldAdd) this._classSet.add(key);
        else this._classSet.delete(key);
        return shouldAdd;
      },
      contains: (name) => this._classSet.has(String(name)),
    };
  }
  appendChild(child) {
    this.children.push(child);
    return child;
  }
  append(...children) {
    children.forEach((child) => this.appendChild(child));
  }
  setAttribute(key, value) {
    if (key === "class") {
      this.className = String(value);
    }
    this.attributes.set(key, String(value));
  }
  getAttribute(key) {
    return this.attributes.get(key) || null;
  }
  removeAttribute(key) {
    this.attributes.delete(key);
  }
  hasAttribute(key) {
    return this.attributes.has(key);
  }
  toggleAttribute(key, force) {
    if (force) this.setAttribute(key, "");
    else this.removeAttribute(key);
  }
  addEventListener(type, fn) { this["on" + type] = fn; }
  focus() {}
  blur() { this.blurred = true; }
  querySelector() { return new FakeElement(); }
  querySelectorAll() { return []; }
  closest() { return null; }
  getBoundingClientRect() { return { top: 0, height: 0, width: 0 }; }
}

function loadApp(options = {}) {
  const timers = [];
  const cleared = [];
  const documentListeners = {};
  const windowListeners = {};
  const document = {
    body: new FakeElement("body"),
    documentElement: new FakeElement("html"),
    activeElement: null,
    addEventListener: (type, fn) => {
      if (!documentListeners[type]) documentListeners[type] = [];
      documentListeners[type].push(fn);
    },
    createElement: (tag) => new FakeElement(tag),
    createElementNS: (_, tag) => new FakeElement(tag),
    createTextNode: (text) => ({ textContent: String(text) }),
    querySelector: () => new FakeElement(),
    querySelectorAll: () => [],
  };
  const context = vm.createContext({
    console: { warn: () => {} },
    document,
    Element: FakeElement,
    HTMLElement: FakeElement,
    HTMLInputElement: FakeElement,
    HTMLSelectElement: FakeElement,
    Intl,
    MutationObserver: class { observe() {} },
    ResizeObserver: class { observe() {} },
    AbortController: class {
      constructor() { this.signal = {}; }
      abort() {}
    },
    window: {
      CSS: { escape: (value) => String(value) },
      addEventListener: (type, fn) => {
        if (!windowListeners[type]) windowListeners[type] = [];
        windowListeners[type].push(fn);
      },
      clearTimeout: (id) => cleared.push(id),
      close: () => {},
      dispatchEvent: () => true,
      location: new URL(options.url || "http://127.0.0.1/"),
      open: () => {},
      requestAnimationFrame: options.requestAnimationFrame || ((fn) => fn()),
      setTimeout: (fn, delay) => {
        const id = timers.length + 1;
        timers.push({ id, fn, delay });
        return id;
      },
    },
    Date,
    Error,
    Event: class {
      constructor(type) { this.type = type; }
    },
    Math,
    Map,
    Number,
    Object,
    Promise,
    Set,
    String,
    URL,
    fetch: options.fetch || (async () => ({ ok: false, status: 500, json: async () => ({}) })),
    setTimeout: (fn, delay) => {
      const id = timers.length + 1;
      timers.push({ id, fn, delay });
      return id;
    },
    clearTimeout: (id) => cleared.push(id),
    structuredClone: typeof structuredClone === "function"
      ? structuredClone
      : (value) => JSON.parse(JSON.stringify(value)),
  });
  context.window.document = document;
  if (options.testSnapshot) context.window.__DECADE_TEST_SNAPSHOT = options.testSnapshot;
  vm.runInContext(readFileSync(new URL("./quota-cards.js", import.meta.url), "utf8"), context);
  const source = readFileSync(new URL("./app.js", import.meta.url), "utf8");
  vm.runInContext(`${source}
globalThis.__decadeTest = {
  state,
  I18N,
  MENUBAR_LANGUAGES,
  PLAN_QUOTAS_BY_PROVIDER,
  STATUS_BAR_MODES,
  VISUAL_DESIGNS,
  VISUAL_THEMES,
  THEME_EFFECT_SPECS,
  alertThresholds,
  apportionedWholePercentShares,
  breakdownTokenValue,
  aggregateStatus,
  applyDashboardPeriodSnapshot,
  applyDocumentThemes,
  applyNativeSystemTheme,
  animateHeroValue,
  beginHeatmapAnimation,
  canUseWebKitViewTransition,
  randomVisualThemePool,
  renderBreakdownSection,
  renderCostDonut,
  renderDashboardPeriodTabs,
  rotateRandomVisualTheme,
  buildTrendBuckets,
  microStatTrendSeries,
  dashboardPeriodMissing,
  dashboardPeriodPending,
  dashboardReport,
  dashboardWindow,
  dashboardPresentationSignature,
  clearAuthRecoveryRefresh,
  clearPopoverActivationFocus,
  clearAntigravityCSRF,
  contextProviderFromTarget,
  contextMenuAllowed,
  attachHandlers,
  compactLegacyTopModelName,
  copyFullScreenshot,
  afterNextPaint,
  displayQuotasForPlan,
  fetchSnapshot,
  finishScreenshotCopy,
  prepareFullScreenshotCapture,
  restoreAfterScreenshotCapture,
  applyTestModeQaHooks,
  testModeQaParams,
  formatCurrency,
  formatCurrencyExact,
  formatMiniCurrency,
  formatTokenDisplay,
  formatTotalTokenDisplay,
  formatTpsDisplay,
  formatRelativeReset,
  headerSubtitleText,
  heatmapYearOptions,
  heatmapPresentationSignature,
  hasCountValues,
  languageId,
  isDecadeAuthError,
  isLowPriorityMenubarError,
  isSnapshotQuotaStale,
  defaultIconAnimationCurve,
  formatIconAnimationTPM,
  formatLiveTPMPreview,
  formatLiveTPSPreview,
  iconAnimationCurvePointDraft,
  iconAnimationRatioToTPM,
  iconAnimationTPMToRatio,
  normalizeHeatmapDays,
  normalizeIconAnimationCurve,
  normalizedRefreshDelayMs,
  normalizeVisualDesignId,
  paintSnapshot,
  planLongSelectionsForModeSwitch,
  popoverShownGeneration,
  postDecadeAction,
  persistControlSetting,
  persistSettings,
  parseLiveRatePayload,
  liveRatePresentation,
  mergeDashboardPeriodSnapshot,
  renderLiveRateIntoLegend,
  scheduleLiveRatePoll,
  startLiveRatePolling,
  stopLiveRatePolling,
  settingsValueFromControl,
  quotaMeterIsStale,
  quotaMetricDisplay,
  quotaMetricPercent,
  quotaSemanticsLabel,
  quotaUsedPercent,
  relativeCountBarShares,
  relativeTokenBarShares,
  runGachaDaily,
  refreshAndReport,
  buildDayTrendBuckets,
  buildTrendBuckets,
  currentDashboardPeriod,
  dashboardPeriodMissing,
  dashboardReport,
  periodAxisLabels,
  renderDashboardPeriodTabs,
  renderSummary,
  renderProviderCard,
  renderProviders,
  renderHomeHeatmap,
  renderMicroStats,
  renderTokenDetails,
  selectDashboardView,
  renderMiniBars,
  renderSummary,
  renderSummaryBreakdown,
  summaryBreakdownData,
  syncDashboardPeriod,
  collapseDisclosureRows,
  updateBreakdownDisclosure,
  renderSparkline,
  sparklinePath,
  renderUsageSplit,
  showMiniBarTooltip,
  hideMiniBarTooltip,
  renderSettingsDrawer,
  setIconAnimationPreview,
  settingsControlDraft,
  settingsControlFocusSelector,
  restoreSettingsControlDraft,
  resetHeroAnimation,
  resumePopoverRefresh,
  watchPopoverHeight,
  suppressThemeTransitionsForChange,
  renderTokensStrip,
  setDrawerOpen,
  setCostDonutHover,
  markScrollingSurface,
  scheduleSnapshotRetry,
  scheduleOpenRefresh,
  schedulePostReportSnapshotRefresh,
  scheduleSnapshotRefresh,
  selectDashboardPeriod,
  severityFromUsedPercent,
  snapshotHasDashboardPeriod,
  snapshotHasOpenRefreshData,
  sourceAgeSeconds,
  sparklinePath,
  snapshotGeneratedAtMs,
  snapshotHasDecadeAuthError,
  snapshotHasVisibleUsage,
  stopPopoverTimers,
  statusPlanPreviewSelections,
  statusPreviewText,
  reorderProviderInSettings,
  updateProviderVisibility,
  clearProviderDragState,
  updatePlanQuotaSelection,
  updateTokenMetricSelection,
  visiblePlansForSettings,
};`, context);
  return { api: context.__decadeTest, context, timers, cleared, documentListeners, windowListeners };
}

function collectText(node) {
  if (!node) return "";
  let out = node.textContent ? String(node.textContent) : "";
  for (const child of node.children || []) out += collectText(child);
  return out;
}

function findByDataset(node, key, value) {
  if (!node) return null;
  if (node.dataset && Object.prototype.hasOwnProperty.call(node.dataset, key)) {
    if (value === undefined || node.dataset[key] === value) return node;
  }
  for (const child of node.children || []) {
    const found = findByDataset(child, key, value);
    if (found) return found;
  }
  return null;
}

function collectByDataset(node, key) {
  if (!node) return [];
  const out = [];
  if (node.dataset && Object.prototype.hasOwnProperty.call(node.dataset, key)) out.push(node);
  for (const child of node.children || []) out.push(...collectByDataset(child, key));
  return out;
}

function findByClass(node, className) {
  if (!node) return null;
  const classes = String(node.className || "").split(/\s+/);
  if (classes.includes(className)) return node;
  for (const child of node.children || []) {
    const found = findByClass(child, className);
    if (found) return found;
  }
  return null;
}

function findAllByDataset(node, key, value, out = []) {
  if (!node) return out;
  if (node.dataset && Object.prototype.hasOwnProperty.call(node.dataset, key)) {
    if (value === undefined || node.dataset[key] === value) out.push(node);
  }
  for (const child of node.children || []) findAllByDataset(child, key, value, out);
  return out;
}

function collectByClass(node, className) {
  if (!node) return [];
  const out = [];
  const classes = String(node.className || "").split(/\s+/);
  if (classes.includes(className)) out.push(node);
  for (const child of node.children || []) out.push(...collectByClass(child, className));
  return out;
}

function installRenderNoops(context) {
  vm.runInContext(`
    aggregateStatus = () => ({ status: "healthy", highest: 0, warnings: 0, critical: 0, active: 0, quotaCount: 0 });
    applySettingsBusyState = () => {};
    renderErrors = () => {};
    renderHeader = () => {};
    renderProviders = () => {};
    renderSettingsDrawer = () => {};
    renderSettingsDrawerPreservingPosition = () => {};
    renderSettingsIfOpen = () => {};
    renderSummary = () => {};
    renderTokensStrip = () => {};
    showToast = (message) => { state.__toast = message; };
    updateInflightControls = () => {};
    updateSettingsSaveStatus = (message) => { state.__settingsStatus = message; };
    scheduleSettingsSavedClear = () => {};
  `, context);
}

test("snapshot helpers classify visible cache and stale data", () => {
  const { api } = loadApp();
  const oldISO = new Date(Date.now() - 6 * 60 * 1000).toISOString();
  assert.equal(api.isSnapshotQuotaStale(api.snapshotGeneratedAtMs({ generated_at: oldISO })), true);
  assert.equal(api.snapshotHasVisibleUsage({ tokens: { today: { display: "1.5B" } } }), true);
  assert.equal(api.snapshotHasDecadeAuthError({ errors: [{ source: "decade_signature", code: "auth_required" }] }), true);
});

test("initial settings and snapshot requests start in parallel after first paint", async () => {
  const calls = [];
  const pending = new Map();
  const fetch = (url) => {
    const key = String(url);
    calls.push(key);
    return new Promise((resolve) => pending.set(key, resolve));
  };
  const { context, documentListeners } = loadApp({ fetch });
  vm.runInContext(`
    attachHandlers = () => {};
    applyDocumentThemes = () => {};
    applyTestModeQaHooks = () => {};
    paintSnapshot = (snapshot) => { state.snapshot = snapshot; };
    scheduleOpenRefresh = () => {};
    scheduleSnapshotRefresh = () => {};
    startLiveRatePolling = () => {};
    watchPopoverHeight = () => {};
  `, context);

  const startup = documentListeners.DOMContentLoaded[0]();
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(calls, ["./api/settings", "./api/snapshot"]);

  pending.get("./api/settings")({ ok: true, json: async () => ({ language: "en" }) });
  pending.get("./api/snapshot")({ ok: true, json: async () => ({ generated_at: new Date().toISOString() }) });
  await startup;
});

test("a late initial settings response cannot overwrite a newer saved setting", async () => {
  const requests = [];
  const fetch = (url, options = {}) => new Promise((resolve) => {
    requests.push({ url: String(url), method: options.method || "GET", resolve });
  });
  const { api, context, documentListeners } = loadApp({ fetch });
  api.state.settings = { theme: "system" };
  vm.runInContext(`
    attachHandlers = () => {};
    applySettingsBusyState = () => {};
    applyTestModeQaHooks = () => {};
    renderSettingsDrawerPreservingPosition = () => {};
    scheduleOpenRefresh = () => {};
    scheduleSettingsSavedClear = () => {};
    scheduleSnapshotRefresh = () => {};
    showToast = () => {};
    startLiveRatePolling = () => {};
    updateInflightControls = () => {};
    updateSettingsSaveStatus = () => {};
    watchPopoverHeight = () => {};
  `, context);

  const startup = documentListeners.DOMContentLoaded[0]();
  await new Promise((resolve) => setImmediate(resolve));
  const initialSettings = requests.find((request) => request.url === "./api/settings");
  const initialSnapshot = requests.find((request) => request.url === "./api/snapshot");
  assert.ok(initialSettings);
  assert.ok(initialSnapshot);

  vm.runInContext("fetchSnapshot = async () => true;", context);
  const save = api.persistSettings({ theme: "dark" });
  await Promise.resolve();
  const write = requests.find((request) => request.url === "./api/settings" && request.method === "PUT");
  assert.ok(write);
  write.resolve({ ok: true, json: async () => ({ theme: "dark" }) });
  await save;

  initialSettings.resolve({ ok: true, json: async () => ({ theme: "system" }) });
  initialSnapshot.resolve({
    ok: true,
    json: async () => ({ generated_at: new Date().toISOString(), settings: { theme: "system" } }),
  });
  await startup;

  assert.equal(api.state.settings.theme, "dark");
  assert.equal(api.state.settingsPersisted.theme, "dark");
});

test("low priority errors are hidden only when cached data covers the source", () => {
  const { api } = loadApp();
  const snapshot = {
    heatmap: { cached: true, days: [{ date: "2026-06-05", tokens: 1 }] },
    plans: [{
      provider: "codex",
      status: "supported",
      cached: true,
      quotas: [{ key: "seven_day", used_percent: 20 }],
    }],
  };
  assert.equal(api.isLowPriorityMenubarError({ source: "decade_heatmap", code: "temporary_unavailable" }, snapshot), true);
  assert.equal(api.isLowPriorityMenubarError({ source: "codex", message: "context deadline exceeded" }, snapshot), true);
  assert.equal(api.isLowPriorityMenubarError({ source: "antigravity", message: "context deadline exceeded" }, snapshot), false);
  assert.equal(api.isLowPriorityMenubarError({ source: "decade_signature", code: "auth_required" }, snapshot), false);
});

test("warm snapshot fetch failure schedules background retry", async () => {
  const { api, context, timers } = loadApp();
  installRenderNoops(context);
  api.state.popoverVisible = true;
  api.state.snapshot = { generated_at: new Date().toISOString(), plans: [], tokens: { today: { display: "1.0M" } } };
  vm.runInContext(`
    fetchWithTimeout = async () => { throw new Error("context deadline exceeded"); };
  `, context);

  const ok = await api.fetchSnapshot(false);

  assert.equal(ok, false);
  assert.equal(timers.some((timer) => timer.delay === 5000), true);
  assert.equal(api.state.snapshotRetryAttempt, 1);
});

test("hidden preloaded popover does not schedule polling or snapshot retries", async () => {
  const { api, context, timers } = loadApp();
  installRenderNoops(context);
  api.state.snapshot = { generated_at: new Date().toISOString(), plans: [], tokens: { today: { display: "1.0M" } } };
  vm.runInContext(`
    fetchWithTimeout = async () => { throw new Error("context deadline exceeded"); };
  `, context);

  assert.equal(api.state.popoverVisible, false);
  assert.equal(api.scheduleLiveRatePoll(0), false);
  assert.equal(await api.fetchSnapshot(false), false);
  assert.equal(timers.length, 0);
  assert.equal(api.state.snapshotRetryAttempt, 0);
});

test("refresh success polls until a newer post-report snapshot is available", async () => {
  const { api, context, timers } = loadApp();
  installRenderNoops(context);
  api.state.popoverVisible = true;
  api.state.settings = { visual_theme: "default" };
  const oldSnapshot = {
    generated_at: "2026-07-16T10:00:00Z",
    settings: { visual_theme: "default" },
    plans: [],
    tokens: { seven_day: { display: "99.0M", tokens: 99000000, cost_display: "$99.00", cost_usd: 99 } },
    analytics: {
      periods: {
        week: {
          stats: { tokens: 1000000, token_display: "1.0M", cost_usd: 1, cost_display: "$1.00" },
          daily: [{ date: "2026-07-16", tokens: 1000000, cost_usd: 1 }],
          models: [{ name: "old-model", tokens: 1000000, cost_usd: 1 }],
          mcp: [{ name: "filesystem", count: 1, count_display: "1" }],
          active_mcp_servers: 1,
          installed_mcp_servers: 9,
          tools: [{ name: "read", count: 1, count_display: "1" }],
          skills: [{ name: "git-workflow", count: 1, count_display: "1" }],
        },
      },
    },
  };
  const updatedSnapshot = {
    generated_at: "2026-07-16T10:01:00Z",
    settings: { visual_theme: "default" },
    plans: [],
    tokens: { seven_day: { display: "99.0M", tokens: 99000000, cost_display: "$99.00", cost_usd: 99 } },
    analytics: {
      periods: {
        week: {
          stats: { tokens: 3000000, token_display: "3.0M", cost_usd: 3, cost_display: "$3.00" },
          daily: [{ date: "2026-07-16", tokens: 3000000, cost_usd: 3 }],
          models: [{ name: "new-model", tokens: 3000000, cost_usd: 3 }],
          mcp: [
            { name: "filesystem", count: 8, count_display: "8" },
            { name: "github", count: 2, count_display: "2" },
          ],
          active_mcp_servers: 2,
          installed_mcp_servers: 9,
          tools: [{ name: "read", count: 4, count_display: "4" }],
          skills: [{ name: "git-workflow", count: 2, count_display: "2" }],
        },
      },
    },
  };
  api.state.snapshot = cloneValue(oldSnapshot);
  const calls = [];
  vm.runInContext(`
    fetchWithTimeout = async (url, options) => {
      globalThis.__calls.push({ url, method: options && options.method });
      if (url === "./api/refresh") {
        return { ok: true, json: async () => ({ report_status: "ok", snapshot: globalThis.__oldSnapshot }) };
      }
      globalThis.__snapshotPolls = (globalThis.__snapshotPolls || 0) + 1;
      return { ok: true, json: async () => (
        globalThis.__snapshotPolls === 1 ? globalThis.__oldSnapshot : globalThis.__updatedSnapshot
      ) };
    };
  `, Object.assign(context, { __calls: calls, __oldSnapshot: oldSnapshot, __updatedSnapshot: updatedSnapshot }));
  assert.equal(await api.refreshAndReport(), true);
  assert.equal(calls[0].url, "./api/refresh");
  assert.equal(calls[0].method, "POST");
  assert.deepEqual(calls.map((call) => call.url), ["./api/refresh"]);

  const firstPoll = last(timers.filter((timer) => timer.delay === 0));
  assert.ok(firstPoll, "expected immediate post-report snapshot poll");
  await firstPoll.fn();
  await Promise.resolve();
  await Promise.resolve();
  assert.deepEqual(calls.map((call) => call.url), ["./api/refresh", "./api/snapshot?force=1"]);
  assert.equal(api.state.snapshot.generated_at, oldSnapshot.generated_at);

  const secondPoll = last(timers.filter((timer) => timer.delay === 2000));
  assert.ok(secondPoll, "expected retry while generated_at is still old");
  await secondPoll.fn();
  await Promise.resolve();
  await Promise.resolve();
  const report = api.dashboardReport(api.state.snapshot, "week");
  assert.deepEqual(calls.map((call) => call.url), ["./api/refresh", "./api/snapshot?force=1", "./api/snapshot?force=1"]);
  assert.equal(api.state.snapshot.generated_at, updatedSnapshot.generated_at);
  assert.equal(report.stats.token_display, "3.0M");
  assert.equal(api.dashboardWindow(api.state.snapshot, "week").window.tokens, 3000000);
  assert.equal(api.dashboardWindow(api.state.snapshot, "week").window.cost_usd, 3);
  assert.equal(api.buildTrendBuckets(api.state.snapshot, "week").buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 3000000);
  const breakdown = api.summaryBreakdownData(api.state.snapshot);
  assert.equal(breakdown.models[0].name, "new-model");
  assert.equal(report.mcp[0].count_display, "8");
  assert.equal(breakdown.tools[0].count_display, "4");
  assert.equal(breakdown.skills[0].count_display, "2");
  assert.equal(breakdown.activeMcpServers, 2);
  assert.equal(breakdown.installedMcpServers, 9);
});

test("gacha daily button posts to /api/gacha-daily and toasts the ticket haul", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.popoverVisible = true;
  const calls = [];
  vm.runInContext(`
    fetchWithTimeout = async (url, options) => {
      globalThis.__calls.push({ url, method: options && options.method });
      return { ok: true, json: async () => ({
        status: "ok",
        result: { tasks: { ticketsClaimed: 5, bonusClaimed: true } },
      }) };
    };
  `, Object.assign(context, { __calls: calls }));
  assert.equal(await api.runGachaDaily(), true);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, "./api/gacha-daily");
  assert.equal(calls[0].method, "POST");
  assert.ok(String(api.state.__toast).includes("5"), `expected ticket count in toast, got ${api.state.__toast}`);
  assert.equal(api.state.inflight, false);
});

test("gacha daily with no tickets toasts the empty variant", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.popoverVisible = true;
  const calls = [];
  vm.runInContext(`
    fetchWithTimeout = async (url, options) => {
      globalThis.__calls.push({ url, method: options && options.method });
      return { ok: true, json: async () => ({ status: "ok", result: { tasks: { ticketsClaimed: 0 } } }) };
    };
  `, Object.assign(context, { __calls: calls }));
  assert.equal(await api.runGachaDaily(), true);
  assert.equal(calls.length, 1);
  assert.ok(String(api.state.__toast).length > 0, "expected a success toast for the empty run");
});

test("gacha daily running/failed status surfaces a warning/error toast and returns false", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.popoverVisible = true;
  vm.runInContext(`
    fetchWithTimeout = async () => ({ ok: true, json: async () => ({ status: "running", message: "still going" }) });
  `, context);
  assert.equal(await api.runGachaDaily(), false);
  assert.ok(String(api.state.__toast).length > 0, "expected a warning toast for the running status");

  vm.runInContext(`
    fetchWithTimeout = async () => ({ ok: false, status: 500, json: async () => ({}) });
  `, context);
  assert.equal(await api.runGachaDaily(), false);
  assert.ok(String(api.state.__toast).length > 0, "expected an error toast for a failed response");
  assert.equal(api.state.inflight, false);
});

test("running report polls for a newer snapshot after the retry cooldown", async () => {
  const { api, context, timers } = loadApp();
  installRenderNoops(context);
  api.state.popoverVisible = true;
  api.state.snapshot = {
    generated_at: "2026-07-16T10:00:00Z",
    settings: {},
    plans: [],
    tokens: { today: { display: "1.0M" } },
  };
  const calls = [];
  vm.runInContext(`
    fetchWithTimeout = async (url, options) => {
      globalThis.__calls.push({ url, method: options && options.method });
      if (url === "./api/refresh") {
        return { ok: true, json: async () => ({
          report_status: "running",
          report_retry_after_ms: 30000,
          snapshot: state.snapshot,
        }) };
      }
      return { ok: true, json: async () => ({
        generated_at: "2026-07-16T10:01:00Z",
        settings: {},
        plans: [],
        tokens: { today: { display: "2.0M" } },
      }) };
    };
  `, Object.assign(context, { __calls: calls }));

  assert.equal(await api.refreshAndReport(), true);
  const cooldown = timers.find((timer) => timer.delay === 30000);
  assert.ok(cooldown, "expected report retry cooldown");
  await cooldown.fn();
  const completionPoll = last(timers.filter((timer) => timer.delay === 0));
  assert.ok(completionPoll, "expected completion poll after cooldown");
  await completionPoll.fn();
  await Promise.resolve();

  assert.equal(calls.some((call) => call.url === "./api/snapshot?force=1"), true);
  assert.equal(api.state.snapshot.generated_at, "2026-07-16T10:01:00Z");
});

test("deferred report stays in warning state and does not show success feedback", async () => {
  const { api, context, timers } = loadApp();
  installRenderNoops(context);
  api.state.popoverVisible = true;
  api.state.snapshot = {
    generated_at: "2026-07-16T10:00:00Z",
    settings: {},
    plans: [],
    tokens: { today: { display: "1.0M" } },
  };
  const calls = [];
  vm.runInContext(`
    fetchWithTimeout = async (url, options) => {
      globalThis.__calls.push({ url, method: options && options.method });
      return { ok: true, json: async () => ({
        report_status: "deferred",
        report_message: "local usage cache rebuild can be retried shortly",
        report_retry_after_ms: 15000,
        snapshot: state.snapshot,
      }) };
    };
  `, Object.assign(context, { __calls: calls }));

  assert.equal(await api.refreshAndReport(), true);
  assert.match(String(api.state.__toast || ""), /rebuild can be retried shortly/i);
  assert.equal(
    context.document.querySelector('[data-action="refresh"]').classList.contains("is-success"),
    false,
  );
  const cooldown = timers.find((timer) => timer.delay === 15000);
  assert.ok(cooldown, "expected deferred retry cooldown");
  await cooldown.fn();
  assert.equal(
    timers.some((timer) => timer !== cooldown && timer.delay === 0),
    false,
    "deferred work must not start a completion poll",
  );
  assert.equal(calls.some((call) => call.url === "./api/snapshot?force=1"), false);
});

test("completion polling honors transient deferred and running snapshot states", async () => {
  const deferred = loadApp();
  installRenderNoops(deferred.context);
  deferred.api.state.popoverVisible = true;
  deferred.api.state.snapshot = {
    generated_at: "2026-07-16T10:00:00Z",
    report_status: "running",
    settings: {},
    plans: [],
    tokens: { today: { display: "1.0M" } },
  };
  vm.runInContext(`
    fetchWithTimeout = async () => ({ ok: true, json: async () => ({
      generated_at: "2026-07-16T10:00:00Z",
      report_status: "deferred",
      report_retry_after_ms: 15000,
      settings: {},
      plans: [],
      tokens: { today: { display: "1.0M" } },
    }) });
  `, deferred.context);
  deferred.api.schedulePostReportSnapshotRefresh(Date.parse("2026-07-16T10:00:00Z"));
  await deferred.timers[0].fn();
  assert.equal(
    deferred.timers.length,
    1,
    "deferred snapshot state must stop completion polling",
  );

  const running = loadApp();
  installRenderNoops(running.context);
  running.api.state.popoverVisible = true;
  running.api.state.snapshot = {
    generated_at: "2026-07-16T10:00:00Z",
    report_status: "running",
    settings: {},
    plans: [],
    tokens: { today: { display: "1.0M" } },
  };
  vm.runInContext(`
    fetchWithTimeout = async () => ({ ok: true, json: async () => ({
      generated_at: "2026-07-16T10:00:00Z",
      report_status: "running",
      report_retry_after_ms: 45000,
      settings: {},
      plans: [],
      tokens: { today: { display: "1.0M" } },
    }) });
  `, running.context);
  running.api.schedulePostReportSnapshotRefresh(Date.parse("2026-07-16T10:00:00Z"));
  await running.timers[0].fn();
  assert.ok(
    running.timers.some((timer) => timer.delay === 45000),
    "running snapshot state must use the server retry interval",
  );
  assert.equal(
    running.timers.filter((timer) => timer.delay === 0).length,
    1,
    "running snapshot state must not queue an immediate completion poll",
  );
});

test("open refresh stops after receiving a newer generated_at", async () => {
  const { api, context, timers } = loadApp();
  installRenderNoops(context);
  api.state.popoverVisible = true;
  api.state.snapshot = {
    generated_at: "2026-07-07T00:00:00Z",
    settings: {},
    plans: [],
    tokens: { today: { display: "1.00M" } },
    analytics: { periods: { week: { stats: { tokens: 1000000, token_display: "1.00M" }, daily: [] } } },
  };
  vm.runInContext(`
    fetchWithTimeout = async () => ({ ok: true, json: async () => ({
      generated_at: "2026-07-07T00:01:00Z",
      settings: {},
      plans: [],
      tokens: { today: { display: "1.00M" } },
      analytics: { periods: { week: { stats: { tokens: 1000000, token_display: "1.00M" }, daily: [] } } },
    }) });
  `, context);

  api.scheduleOpenRefresh(0, Date.parse("2026-07-07T00:00:00Z"));
  assert.equal(timers[0].delay, 180);
  await timers[0].fn();
  await Promise.resolve();
  await Promise.resolve();

  assert.equal(api.state.openRefreshBaselineMs, 0);
  assert.equal(timers.some((timer) => timer.delay === 900), false);
});

test("cold open refresh retries placeholders until real snapshot data arrives", async () => {
  const placeholder = (generatedAt) => ({
    generated_at: generatedAt,
    settings: {},
    plans: [],
  });
  const loadedSnapshot = {
    generated_at: "2026-07-07T00:00:03Z",
    settings: {},
    plans: [],
    analytics: {
      periods: {
        week: {
          stats: { tokens: 0, token_display: "0" },
          daily: [],
        },
      },
    },
  };
  const responses = [
    placeholder("2026-07-07T00:00:01Z"),
    placeholder("2026-07-07T00:00:02Z"),
    loadedSnapshot,
  ];
  const calls = [];
  const { api, context, timers } = loadApp({
    fetch: async (url) => {
      calls.push(String(url));
      return { ok: true, json: async () => responses.shift() };
    },
  });
  installRenderNoops(context);
  vm.runInContext(`
    paintSnapshot = (snapshot) => { state.snapshot = snapshot; };
    scheduleSnapshotRefresh = () => {};
  `, context);
  api.state.popoverVisible = true;
  api.state.snapshot = placeholder("2026-07-07T00:00:00Z");

  assert.equal(api.snapshotHasOpenRefreshData(api.state.snapshot), false);
  api.scheduleOpenRefresh();

  const firstAttempt = timers.find((timer) => timer.delay === 180);
  assert.ok(firstAttempt);
  await firstAttempt.fn();
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(calls, ["./api/snapshot"]);

  const secondAttempt = timers.find((timer) => timer.delay === 900);
  assert.ok(secondAttempt);
  await secondAttempt.fn();
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(calls, ["./api/snapshot", "./api/snapshot"]);

  const finalAttempt = timers.find((timer) => timer.delay === 2200);
  assert.ok(finalAttempt);
  await finalAttempt.fn();
  await new Promise((resolve) => setImmediate(resolve));

  assert.deepEqual(calls, ["./api/snapshot", "./api/snapshot", "./api/snapshot?force=1"]);
  assert.equal(api.state.snapshot, loadedSnapshot);
  assert.equal(api.state.openRefreshBaselineMs, 0);
  assert.equal(timers.filter((timer) => timer.delay === 2200).length, 1);
});

test("refresh failure marks cached quota meters stale", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  const oldISO = new Date(Date.now() - 6 * 60 * 1000).toISOString();
  api.state.snapshot = { generated_at: oldISO, plans: [{ provider: "codex", status: "supported", quotas: [] }] };
  vm.runInContext(`
    renderProviders = (_plans, _now, stale) => { state.__renderProviderStale = stale; };
    fetchWithTimeout = async () => { throw new Error("offline"); };
  `, context);

  const ok = await api.refreshAndReport();

  assert.equal(ok, false);
  assert.equal(api.state.__renderProviderStale, true);
});

test("dashboard periods without matching analytics do not fall back to week or heatmap", () => {
  const { api } = loadApp();
  const snapshot = {
    generated_at: new Date(2026, 6, 16, 18, 0, 0, 0).toISOString(),
    tokens: { all_time: { display: "365.0K" } },
    heatmap: { days: [{ date: "2026-07-16", tokens: 365000 }] },
    analytics: {
      periods: {
        week: {
          range: "7D",
          stats: { tokens: 7000, token_display: "7.0K", cost_display: "$1.00" },
          daily: [{ date: "2026-07-16", tokens: 7000, token_display: "7.0K" }],
        },
      },
    },
  };

  assert.equal(api.dashboardReport(snapshot, "week")?.stats.token_display, "7.0K");
  assert.equal(api.dashboardReport(snapshot, "day"), null);
  assert.equal(api.dashboardReport(snapshot, "month"), null);
  assert.equal(api.dashboardReport(snapshot, "all"), null);
  assert.equal(api.snapshotHasDashboardPeriod(snapshot, "all"), false);
  assert.equal(api.dashboardPeriodMissing(snapshot, "all"), true);
});

test("day dashboard trend keeps a complete local 24 hour window", () => {
  const { api } = loadApp();
  const now = new Date(2026, 6, 16, 18, 30, 0, 0);
  const trend = [
    { date: new Date(2026, 6, 16, 9, 0, 0, 0).toISOString(), tokens: 60, token_display: "60" },
    { date: new Date(2026, 6, 16, 11, 0, 0, 0).toISOString(), tokens: 16, token_display: "16" },
  ];

  const { buckets } = api.buildDayTrendBuckets(trend, now);

  assert.equal(buckets.length, 24);
  assert.equal(buckets[0].key.endsWith("T00"), true);
  assert.equal(buckets[23].key.endsWith("T23"), true);
  assert.equal(buckets[9].tokens, 60);
  assert.equal(buckets[11].tokens, 16);
  assert.equal(buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 76);
});

test("day dashboard trend maps DST absolute hours onto 24 wall-clock buckets", () => {
  const { api } = loadApp();

  const spring = [
    { date: "2026-03-08T00:00:00-05:00", tokens: 1 },
    { date: "2026-03-08T01:00:00-05:00", tokens: 2 },
    { date: "2026-03-08T03:00:00-04:00", tokens: 3 },
    { date: "2026-03-08T23:00:00-04:00", tokens: 4 },
  ];
  const springBuckets = api.buildDayTrendBuckets(
    spring,
    new Date(2026, 2, 8, 23, 59, 0, 0),
    "2026-03-08T23:59:00-04:00",
  ).buckets;
  assert.equal(springBuckets.length, 24);
  assert.equal(springBuckets[2].tokens, 0);
  assert.equal(springBuckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 10);

  const fall = [
    { date: "2026-11-01T00:00:00-04:00", tokens: 1 },
    { date: "2026-11-01T01:00:00-04:00", tokens: 2 },
    { date: "2026-11-01T01:00:00-05:00", tokens: 3 },
    { date: "2026-11-01T23:00:00-05:00", tokens: 4 },
  ];
  const fallBuckets = api.buildDayTrendBuckets(
    fall,
    new Date(2026, 10, 1, 23, 59, 0, 0),
    "2026-11-01T23:59:00-05:00",
  ).buckets;
  assert.equal(fallBuckets.length, 24);
  assert.equal(fallBuckets[1].tokens, 5);
  assert.equal(fallBuckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 10);
});

test("day dashboard trend does not paint date-only aggregates as current-hour usage", () => {
  const { api } = loadApp();
  const now = new Date(2026, 6, 16, 18, 30, 0, 0);
  const trend = [
    { date: "2026-07-16", tokens: 1200, token_display: "1.2K" },
  ];

  const { buckets } = api.buildDayTrendBuckets(trend, now);

  assert.equal(buckets.length, 24);
  assert.equal(buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 0);
  assert.equal(buckets[18].tokens, 0);
});

test("week dashboard trend uses the rolling 7 day Web window", () => {
  const { api } = loadApp();
  const snapshot = {
    generated_at: new Date(2026, 6, 16, 18, 30, 0, 0).toISOString(),
    analytics: {
      periods: {
        week: {
          stats: { tokens: 700, token_display: "700" },
          daily: [
            { date: "2026-07-09", tokens: 900 },
            { date: "2026-07-10", tokens: 100 },
            { date: "2026-07-16", tokens: 600 },
          ],
        },
      },
    },
  };

  const { className, buckets } = api.buildTrendBuckets(snapshot, "week");
  const labels = api.periodAxisLabels(snapshot, "week").filter(Boolean);

  assert.equal(className.includes("is-week-rolling"), true);
  assert.equal(buckets.length, 7);
  assert.equal(buckets[0].key, "2026-07-10");
  assert.equal(buckets[6].key, "2026-07-16");
  assert.equal(buckets[0].tokens, 100);
  assert.equal(buckets[6].tokens, 600);
  assert.equal(buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 700);
  assert.equal(labels.length, 7);
  assert.notDeepEqual(labels, ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"]);
});

test("month dashboard trend uses the rolling 30 day Web window", () => {
  const { api } = loadApp();
  const snapshot = {
    generated_at: new Date(2026, 6, 16, 18, 30, 0, 0).toISOString(),
    analytics: {
      periods: {
        month: {
          stats: { tokens: 3000, token_display: "3.0K" },
          daily: [
            { date: "2026-06-16", tokens: 900 },
            { date: "2026-06-17", tokens: 1000 },
            { date: "2026-07-01", tokens: 700 },
            { date: "2026-07-16", tokens: 1300 },
          ],
        },
      },
    },
  };

  const { className, buckets } = api.buildTrendBuckets(snapshot, "month");
  const labels = api.periodAxisLabels(snapshot, "month").filter(Boolean);

  assert.equal(className.includes("is-month-rolling"), true);
  assert.equal(buckets.length, 30);
  assert.equal(buckets[0].key, "2026-06-17");
  assert.equal(buckets[29].key, "2026-07-16");
  assert.equal(buckets[0].tokens, 1000);
  assert.equal(buckets[14].tokens, 700);
  assert.equal(buckets[29].tokens, 1300);
  assert.equal(buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 3000);
  assert.equal(labels.some((label) => label.includes("Jun")), true, labels.join(","));
  assert.equal(labels.some((label) => label.includes("Jul")), true, labels.join(","));
});

test("all dashboard trend emits readable axis labels", () => {
  const { api } = loadApp();
  const snapshot = {
    generated_at: new Date(2026, 6, 21, 12, 0, 0, 0).toISOString(),
    analytics: {
      periods: {
        all: {
          stats: { tokens: 9000, token_display: "9.0K" },
          daily: [
            { date: "2026-01-05", tokens: 1000 },
            { date: "2026-04-05", tokens: 3000 },
            { date: "2026-07-20", tokens: 5000 },
          ],
        },
      },
    },
  };

  const labels = api.periodAxisLabels(snapshot, "all").filter(Boolean);

  assert.ok(labels.length >= 2, `labels=${labels.join(",")}`);
  assert.equal(labels[0].includes("Jan"), true, labels.join(","));
  assert.equal(labels[labels.length - 1].includes("Jul"), true, labels.join(","));
});

test("missing requested dashboard period stays pending and retries until target data is ready", async () => {
  const { api, context, timers } = loadApp();
  const summary = new FakeElement("section");
  const generated = new FakeElement("span");
  context.document.querySelector = (selector) => {
    if (selector === '[data-region="summary"]') return summary;
    if (selector === '[data-bind="generated"]') return generated;
    return new FakeElement();
  };
  vm.runInContext(`
    renderHeader = () => {};
    renderTokensStrip = () => {};
    renderProviders = () => {};
    renderHomeHeatmap = () => {};
    renderErrors = () => {};
    renderSettingsIfOpen = () => {};
    updateAuthRecoveryRefresh = () => {};
  `, context);

  const missing = {
    generated_at: "2026-07-16T10:00:00Z",
    settings: {},
    plans: [],
    tokens: { all_time: { display: "365.0K" } },
    analytics: {
      periods: {
        week: {
          stats: { tokens: 7000, token_display: "7.0K", cost_display: "$1.00", sessions: 7, messages: 70 },
          daily: [{ date: "2026-07-16", tokens: 7000 }],
        },
      },
    },
  };
  const loaded = {
    ...missing,
    generated_at: "2026-07-16T10:00:02Z",
    analytics: {
      periods: {
        ...missing.analytics.periods,
        all: {
          stats: { tokens: 99000, token_display: "99.0K", cost_display: "$9.90", sessions: 9, messages: 99 },
          daily: [{ date: "2026-07-01", tokens: 40000 }, { date: "2026-07-16", tokens: 59000 }],
        },
      },
    },
  };
  let calls = 0;
  vm.runInContext(`
    fetchWithTimeout = async () => {
      globalThis.__periodFetchCalls += 1;
      return { ok: true, json: async () => globalThis.__periodFetchCalls === 1 ? globalThis.__missingSnapshot : globalThis.__loadedSnapshot };
    };
  `, Object.assign(context, {
    __periodFetchCalls: calls,
    __missingSnapshot: missing,
    __loadedSnapshot: loaded,
  }));

  api.state.snapshot = missing;
  api.state.dashboardPeriod = "all";
  api.state.dashboardPeriodRetryPeriod = "all";
  api.state.popoverVisible = true;
  api.renderSummary(missing, {});

  let text = collectText(summary);
  assert.ok(text.includes("All"), text);
  assert.ok(text.includes("Loading token usage"), text);
  assert.equal(text.includes("7.0K"), false, text);
  assert.equal(text.includes("365.0K"), false, text);
  assert.equal(timers[0].delay, 0);

  await timers[0].fn();
  assert.equal(api.state.snapshot.generated_at, "2026-07-16T10:00:00Z");
  assert.equal(timers[timers.length - 1].delay, 2500);

  await timers[timers.length - 1].fn();
  text = collectText(summary);
  assert.equal(api.state.snapshot.generated_at, "2026-07-16T10:00:00Z");
  assert.equal(api.dashboardReport(api.state.snapshot, "week").stats.token_display, "7.0K");
  assert.equal(summary.classList.contains("is-period-loading"), false);
  assert.equal(text.includes("Loading token usage"), false, text);
  assert.equal(api.dashboardReport(api.state.snapshot, "all").stats.token_display, "99.0K");
  assert.equal(api.state.dashboardPeriodRetryPeriod, "");
});

test("period summary keeps the sparkline node stable across equal repaints", () => {
  const { api, context } = loadApp();
  const summary = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="summary"]' ? summary : new FakeElement();
  const snapshot = {
    generated_at: new Date(2026, 6, 16, 18, 0, 0, 0).toISOString(),
    analytics: {
      periods: {
        week: {
          stats: { tokens: 7000, token_display: "7.0K", cost_display: "$1.00", sessions: 7, messages: 70 },
          daily: [
            { date: "2026-07-14", tokens: 1000 },
            { date: "2026-07-15", tokens: 2000 },
            { date: "2026-07-16", tokens: 4000 },
          ],
        },
      },
    },
  };

  api.state.snapshot = snapshot;
  api.state.dashboardPeriod = "week";
  api.renderSummary(snapshot, {});
  const svg = findByDataset(summary, "region", "period-sparkline");
  const path = findByDataset(summary, "region", "period-sparkline-path");
  const d = path.getAttribute("d");
  api.renderSummary(snapshot, {});

  assert.equal(findByDataset(summary, "region", "period-sparkline"), svg);
  assert.equal(findByDataset(summary, "region", "period-sparkline-path"), path);
  assert.equal(path.getAttribute("d"), d);
});

test("settings save failure rolls back optimistic state", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = { theme: "system", title_mode: "token" };
  vm.runInContext(`
    fetchWithTimeout = async () => ({ ok: false, status: 500, json: async () => ({}) });
    scheduleSettingsSavedClear = () => { state.__scheduledSettingsClear = true; };
  `, context);
  await api.persistSettings({ theme: "dark" });
  assert.equal(api.state.settings.theme, "system");
  assert.equal(api.state.__settingsStatus, "Save failed");
  assert.equal(api.state.__scheduledSettingsClear, true);
});

test("settings save surfaces validation and shortcut conflict details", async () => {
  for (const { status, message } of [
    { status: 400, message: "invalid popover_hotkey: must contain one supported key and at least one modifier" },
    { status: 409, message: "invalid popover_hotkey: is already in use" },
  ]) {
    const { api, context } = loadApp();
    installRenderNoops(context);
    api.state.settings = { popover_hotkey: "Cmd+Shift+K", popover_hotkey_enabled: false };
    vm.runInContext(`
      fetchWithTimeout = async () => ({
        ok: false,
        status: globalThis.__settingsErrorStatus,
        text: async () => globalThis.__settingsErrorMessage + "\\n",
      });
    `, Object.assign(context, {
      __settingsErrorStatus: status,
      __settingsErrorMessage: message,
    }));

    await api.persistSettings({ popover_hotkey_enabled: true });

    assert.equal(api.state.settings.popover_hotkey_enabled, false);
    assert.equal(api.state.__toast, message);
  }
});

test("non-visual settings saves do not rebuild the home heatmap", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = { theme: "system", snapshot_refresh_seconds: 300 };
  api.state.snapshot = { generated_at: new Date().toISOString(), plans: [] };
  vm.runInContext(`
    state.__heatmapRenders = 0;
    renderHomeHeatmap = () => { state.__heatmapRenders += 1; };
    fetchWithTimeout = async () => ({ ok: true, json: async () => ({ theme: "system", snapshot_refresh_seconds: 120 }) });
    fetchSnapshot = async () => true;
  `, context);

  await api.persistSettings({ snapshot_refresh_seconds: 120 });
  assert.equal(api.state.__heatmapRenders, 0);
});

test("document theme helper applies visual theme", () => {
  const { api, context } = loadApp();
  const region = new FakeElement("div");
  context.document.querySelector = (selector) => selector === '[data-region="theme-effects"]' ? region : new FakeElement();
  const theme = registerTestTheme(api, "scratch", [{ className: "fx-scratch" }]);

  api.applyDocumentThemes({ theme: "dark", visual_theme: theme });

  assert.equal(context.document.documentElement.dataset.theme, "dark");
  assert.equal(context.document.documentElement.dataset.visualTheme, theme);
  assert.equal(region.dataset.theme, theme);
  assert.ok(region.children.length > 0, "expected the registered effect to render");
});

test("document theme helper suppresses transitions across theme flips", () => {
  const { api, context } = loadApp();
  const frames = [];
  context.window.requestAnimationFrame = (fn) => {
    frames.push(fn);
    return frames.length;
  };
  context.document.querySelector = () => new FakeElement();

  api.applyDocumentThemes({ theme: "dark", visual_theme: "default" });
  assert.equal(context.document.documentElement.classList.contains("ts-no-transition"), false);

  api.applyDocumentThemes({ theme: "light", visual_theme: "default" });
  assert.equal(context.document.documentElement.classList.contains("ts-no-transition"), true);
  assert.equal(frames.length, 1);
  frames.shift()();
  assert.equal(context.document.documentElement.classList.contains("ts-no-transition"), true);
  assert.equal(frames.length, 1);
  frames.shift()();
  assert.equal(context.document.documentElement.classList.contains("ts-no-transition"), false);
});

test("native system theme state overrides stale WebKit media state without a visible cross-fade", () => {
  const { api, context } = loadApp();
  const frames = [];
  context.window.requestAnimationFrame = (fn) => {
    frames.push(fn);
    return frames.length;
  };

  api.applyNativeSystemTheme("light");
  assert.equal(context.document.documentElement.dataset.systemTheme, "light");
  assert.equal(context.document.documentElement.classList.contains("ts-no-transition"), true);
  assert.equal(frames.length, 1);

  frames.shift()();
  assert.equal(frames.length, 1);
  assert.equal(context.document.documentElement.classList.contains("ts-no-transition"), true);
  frames.shift()();
  assert.equal(context.document.documentElement.classList.contains("ts-no-transition"), false);

  api.applyNativeSystemTheme("dark");
  assert.equal(context.document.documentElement.dataset.systemTheme, "dark");
});

test("hero numeric animation uses Tokenscope reset and WebKit ViewTransition only for passive updates", async () => {
  const { api, context } = loadApp();
  const node = new FakeElement("div");
  let now = 0;
  const frames = [];
  context.window.requestAnimationFrame = (fn) => {
    frames.push(fn);
    return frames.length;
  };
  context.window.performance = { now: () => now };
  context.window.CSS.supports = (name, value) => {
    return (name === "view-transition-name" && value === "decade-numeric")
      || (name === "filter" && value === "blur(1px)");
  };
  context.document.startViewTransition = (update) => {
    update();
    return { ready: Promise.resolve(), finished: Promise.resolve() };
  };

  assert.equal(api.canUseWebKitViewTransition(), true);
  api.animateHeroValue(node, 1_240_000, "tokens:week:1", "1.24M");
  assert.equal(api.state.heroAnimationMode, "tokenscope");
  assert.equal(node.textContent, "0.00M");
  assert.equal(frames.length, 1);
  now = 50_000;
  frames.shift()(now);
  assert.equal(node.textContent, "0.00M", "a delayed first frame must start the animation instead of expiring it");
  now = 50_850;
  frames.shift()(now);
  assert.equal(node.textContent, "1.24M");

  api.animateHeroValue(node, 1_240_000, "tokens:week:1", "1.24M");
  assert.equal(frames.length, 0, "same-key same-value refresh should not replay");

  api.animateHeroValue(node, 2_000_000, "tokens:week:1", "2.00M");
  assert.equal(api.state.heroAnimationMode, "webkit-view-transition");
  assert.equal(node.textContent, "2.00M");
  assert.equal(node.classList.contains("is-webkit-view-transition"), true);
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(node.classList.contains("is-webkit-view-transition"), false);
  assert.equal(node.style.viewTransitionName, "");

  context.document.startViewTransition = () => {
    throw new Error("WebKit ViewTransition unavailable");
  };
  api.animateHeroValue(node, 3_000_000, "tokens:week:1", "3.00M");
  assert.equal(api.state.heroAnimationMode, "tokenscope");
  assert.equal(frames.length, 1);
  assert.equal(node.textContent, "2.00M", "passive fallback should continue from current value");
  now = 100_000;
  frames.shift()(now);
  now = 100_850;
  frames.shift()(now);
  assert.equal(node.textContent, "3.00M");

  api.animateHeroValue(node, 4_000_000, "tokens:month:2", "4.00M");
  assert.equal(api.state.heroAnimationMode, "tokenscope");
  assert.equal(node.textContent, "0.00M", "a new period key should restart from zero before paint");
  assert.equal(frames.length, 1);
  now = 150_000;
  frames.shift()(now);
  now = 150_850;
  frames.shift()(now);
  assert.equal(node.textContent, "4.00M");

  api.animateHeroValue(node, 2_000_000_000, "tokens:all:3", "2.00B");
  assert.equal(node.textContent, "0.00B", "count-up should keep the final unit from the first frame");
  now = 200_000;
  frames.shift()(now);
  now = 200_850;
  frames.shift()(now);
  assert.equal(node.textContent, "2.00B");
});

test("total token display switches from M to B at one billion", () => {
  const { api } = loadApp();
  assert.equal(api.formatTotalTokenDisplay(999_000_000), "999.00M");
  assert.equal(api.formatTotalTokenDisplay(999_994_999), "999.99M");
  assert.equal(api.formatTotalTokenDisplay(999_995_000), "1.00B");
  assert.equal(api.formatTotalTokenDisplay(1_000_000_000), "1.00B");
  assert.equal(api.formatTotalTokenDisplay(2_000_000_000), "2.00B");
  assert.equal(api.formatTotalTokenDisplay(8_707_270_000), "8.71B");
});

test("compact token display never rounds up to one thousand M", () => {
  const { api } = loadApp();
  assert.equal(api.formatTokenDisplay(999_949_999), "999.9M");
  assert.equal(api.formatTokenDisplay(999_950_000), "1B");
});

test("presentation signature ignores generated_at-only refreshes", () => {
  const { api } = loadApp();
  api.state.settings = { theme: "dark", visual_theme: "default" };
  api.state.dashboardPeriod = "week";
  const base = {
    generated_at: "2026-07-07T00:00:00Z",
    tokens: { seven_day: { display: "1.00M", tokens: 1000000 } },
    analytics: { periods: { week: { stats: { tokens: 1000000, token_display: "1.00M" }, daily: [] } } },
  };
  const next = cloneValue(base);
  next.generated_at = "2026-07-07T00:05:00Z";
  assert.equal(api.dashboardPresentationSignature(base), api.dashboardPresentationSignature(next));
  next.analytics.periods.week.stats.tokens = 1200000;
  assert.notEqual(api.dashboardPresentationSignature(base), api.dashboardPresentationSignature(next));
  const signatureOnly = cloneValue(base);
  signatureOnly.tokens.seven_day.tokens = 99000000;
  assert.equal(api.dashboardPresentationSignature(base), api.dashboardPresentationSignature(signatureOnly));
  const withMcp = cloneValue(base);
  withMcp.analytics.periods.week.mcp = [{ name: "filesystem", count: 4, count_display: "4" }];
  withMcp.analytics.periods.week.active_mcp_servers = 1;
  withMcp.analytics.periods.week.installed_mcp_servers = 2;
  assert.notEqual(api.dashboardPresentationSignature(base), api.dashboardPresentationSignature(withMcp));
  const darkSignature = api.dashboardPresentationSignature(base);
  api.state.settings = { theme: "light", visual_theme: "default" };
  assert.notEqual(darkSignature, api.dashboardPresentationSignature(base));
});

test("paintSnapshot skips default presentation rebuild for same content", () => {
  const { api, context, timers } = loadApp();
  const heatmapRegion = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="home-heatmap"]' ? heatmapRegion : new FakeElement();
  vm.runInContext(`
    renderHeader = () => {};
    renderProviders = () => {};
    renderErrors = () => {};
    renderSettingsIfOpen = () => {};
    updateAuthRecoveryRefresh = () => {};
    updateSnapshotFreshness = () => {};
    renderTokensStrip = () => { state.__tokensRenders = (state.__tokensRenders || 0) + 1; };
    renderSummary = () => { state.__summaryRenders = (state.__summaryRenders || 0) + 1; };
  `, context);
  api.state.settings = { visual_theme: "default" };
  const snapshot = {
    generated_at: "2026-07-07T00:00:00Z",
    settings: { visual_theme: "default", home_heatmap_enabled: true },
    plans: [],
    tokens: { seven_day: { display: "1.00M", tokens: 1000000 } },
    analytics: { periods: { week: { stats: { tokens: 1000000, token_display: "1.00M" }, daily: [] } } },
    heatmap: {
      range: "365D",
      days: [
        { date: "2026-07-06", tokens: 10, token_display: "10", cost_display: "$0.01", level: 2 },
        { date: "2026-07-07", tokens: 20, token_display: "20", cost_display: "$0.02", level: 4 },
      ],
    },
  };
  api.paintSnapshot(snapshot);
  assert.equal(timers.length, 0, "first paint should not add non-Tokenscope section animations");
  const firstHeatmapChildren = heatmapRegion.children.slice();
  const heatmapWrap = findByClass(heatmapRegion, "heatmap-grid-wrap");
  const heatmapCell = collectByDataset(heatmapRegion, "date").find((node) => node.dataset.date === "2026-07-07");
  assert.ok(heatmapWrap, "expected heatmap grid wrap");
  assert.ok(heatmapCell, "expected heatmap cell");
  heatmapWrap.scrollLeft = 42;
  heatmapCell.classList.add("is-hovered");
  context.document.activeElement = heatmapCell;
  api.paintSnapshot(Object.assign({}, snapshot, { generated_at: "2026-07-07T00:05:00Z" }));
  assert.equal(api.state.__tokensRenders, 1);
  assert.equal(api.state.__summaryRenders, 1);
  assert.equal(timers.length, 0, "generated_at-only refresh should stay animation-free");
  assert.equal(heatmapRegion.children[0], firstHeatmapChildren[0]);
  assert.equal(heatmapRegion.children[1], firstHeatmapChildren[1]);
  assert.equal(heatmapRegion.children[2], firstHeatmapChildren[2]);
  assert.equal(heatmapWrap.scrollLeft, 42);
  assert.equal(heatmapCell.classList.contains("is-hovered"), true);
  assert.equal(context.document.activeElement, heatmapCell);
});

test("period switch rerenders once and heatmap animation stays isolated", () => {
  const { api, timers, cleared, context } = loadApp();
  context.window.matchMedia = () => ({ matches: false });
  api.state.settings = { visual_theme: "default" };

  api.state.heatmapSelection = "rolling";
  api.state.heatmapAnimationGeneration = 1;
  const heatmapTimerStart = timers.length;
  const clearStart = cleared.length;
  assert.equal(api.beginHeatmapAnimation(), true);
  assert.equal(context.document.documentElement.classList.contains("is-heatmap-animating"), true);
  assert.equal(timers.length, heatmapTimerStart + 1);
  api.state.heatmapSelection = "2025";
  api.state.heatmapAnimationGeneration = 2;
  assert.equal(api.beginHeatmapAnimation(), true);
  assert.equal(timers.length, heatmapTimerStart + 2);
  assert.deepEqual(cleared.slice(clearStart), [heatmapTimerStart + 1]);
  timers[heatmapTimerStart].fn();
  assert.equal(context.document.documentElement.classList.contains("is-heatmap-animating"), true);
  timers[heatmapTimerStart + 1].fn();
  assert.equal(context.document.documentElement.classList.contains("is-heatmap-animating"), false);

  api.state.popoverOpenGeneration = 2;
  context.window.matchMedia = () => ({ matches: true });
  assert.equal(api.beginHeatmapAnimation("heatmap:reduced"), false);

  const switched = loadApp();
  switched.context.window.matchMedia = () => ({ matches: false });
  vm.runInContext(`
    renderHeader = () => { state.__headerRenders = (state.__headerRenders || 0) + 1; };
    renderTokensStrip = () => { state.__tokenRenders = (state.__tokenRenders || 0) + 1; };
    renderProviders = () => { state.__providerRenders = (state.__providerRenders || 0) + 1; };
    renderSummary = () => { state.__summaryRenders = (state.__summaryRenders || 0) + 1; };
    renderHomeHeatmap = () => { state.__heatmapRenders = (state.__heatmapRenders || 0) + 1; };
  `, switched.context);
  switched.api.attachHandlers();
  switched.api.state.settings = { visual_theme: "default" };
  switched.api.state.snapshot = {
    generated_at: "2026-07-07T00:00:00Z",
    settings: { visual_theme: "default" },
    plans: [],
    tokens: { seven_day: { display: "1.00M", tokens: 1000000 } },
    analytics: {
      periods: {
        week: { stats: { tokens: 1000000, token_display: "1.00M" }, daily: [] },
        month: { stats: { tokens: 2000000, token_display: "2.00M" }, daily: [] },
      },
    },
  };
  const monthTab = new FakeElement("button");
  monthTab.dataset.action = "dashboard-period";
  monthTab.dataset.value = "month";
  monthTab.closest = (selector) => selector === '[data-action="dashboard-period"]' ? monthTab : null;

  switched.documentListeners.click[0]({ target: monthTab });

  assert.equal(switched.api.state.dashboardPeriod, "month");
  assert.equal(switched.context.document.documentElement.classList.contains("is-heatmap-animating"), false);
  assert.equal(switched.timers.length, 0);
  assert.equal(switched.api.state.__headerRenders, 1);
  assert.equal(switched.api.state.__tokenRenders, 1);
  assert.equal(switched.api.state.__providerRenders || 0, 0);
  assert.equal(switched.api.state.__summaryRenders, 1);
  assert.equal(switched.api.state.__heatmapRenders || 0, 0);

  switched.documentListeners.click[0]({ target: monthTab });
  assert.equal(switched.timers.length, 0, "same period key should not queue an unrelated section animation");
  assert.equal(switched.api.state.__headerRenders, 1, "same period should not repaint the header");
  assert.equal(switched.api.state.__summaryRenders, 1, "same period should not replay presentation motion");
});

test("test mode URL hooks initialize period and settings drawer only with test snapshot", () => {
  const production = loadApp({ url: "http://127.0.0.1/?period=month&settings=1" }).api;
  assert.equal(production.applyTestModeQaHooks(), false);
  assert.equal(production.state.dashboardPeriod, "week");
  assert.equal(production.state.drawerOpen, false);

  const { api } = loadApp({
    url: "http://127.0.0.1/menubar-test?period=month&settings=1",
    testSnapshot: { settings: { visual_theme: "default" }, plans: [] },
  });
  assert.equal(api.applyTestModeQaHooks(), true);
  assert.equal(api.state.dashboardPeriod, "month");
  assert.equal(api.state.drawerOpen, true);
  assert.equal(api.state.testModeOpenSettings, true);
});

test("test mode URL hook ignores invalid period values", () => {
  const { api } = loadApp({
    url: "http://127.0.0.1/menubar-test?period=quarter&settings=0",
    testSnapshot: { settings: { visual_theme: "default" }, plans: [] },
  });
  api.state.dashboardPeriod = "day";
  assert.equal(api.applyTestModeQaHooks(), true);
  assert.equal(api.state.dashboardPeriod, "day");
  assert.equal(api.state.drawerOpen, false);
});

test("built-in theme registry ships only original color themes", () => {
  const { api } = loadApp();
  const values = api.VISUAL_THEMES.map((theme) => theme.value);
  // All shipped themes are original first-party palettes with zero third-party
  // trademarks or external artwork.
  // Values cross a vm realm boundary, so compare as text rather than with
  // deepEqual, which also checks prototypes.
  assert.equal(values.join("|"), "default|cobalt|amber|iris|rose|forest|nord|graphite");
});

test("all web visual themes have CSS roots and locale labels", () => {
  const { api } = loadApp();
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  const legacyStyles = readFileSync(new URL("./legacy.css", import.meta.url), "utf8");
  const webThemes = api.VISUAL_THEMES.map((theme) => theme.value).filter((value) => value !== "random");
  for (const theme of webThemes) {
    assert.ok(styles.includes(`:root[data-visual-theme="${theme}"]`), `missing CSS root for ${theme}`);
    assert.ok(styles.includes(`:root[data-theme="light"][data-visual-theme="${theme}"]`), `missing light CSS root for ${theme}`);
    assert.ok(styles.includes(`:root[data-theme="system"]:not([data-system-theme])[data-visual-theme="${theme}"]`), `missing system light fallback for ${theme}`);
    if (theme !== "default") {
      assert.ok(legacyStyles.includes(`:root[data-visual-theme="${theme}"]`), `missing legacy CSS root for ${theme}`);
      assert.ok(legacyStyles.includes(`:root[data-theme="light"][data-visual-theme="${theme}"]`), `missing legacy light CSS root for ${theme}`);
    }
    for (const { value: language } of api.MENUBAR_LANGUAGES) {
      assert.ok(api.I18N[language]?.[`visualTheme.${theme}`], `missing ${language} label for ${theme}`);
    }
  }
});

test("random picks from registered built-in visual themes", () => {
  const { api, context } = loadApp();
  const region = new FakeElement("div");
  context.document.querySelector = (selector) => selector === '[data-region="theme-effects"]' ? region : new FakeElement();

  api.applyDocumentThemes({ theme: "dark", visual_theme: "random" });

  const pool = api.randomVisualThemePool();
  assert.equal(pool.length, 7);
  assert.ok(pool.includes(context.document.documentElement.dataset.visualTheme));
  assert.equal(context.document.documentElement.dataset.theme, "dark");
});

test("frontend design and visual theme remain independently selectable", () => {
  const { api, context } = loadApp();
  context.document.querySelector = () => new FakeElement("div");
  const theme = registerTestTheme(api);

  assert.equal(Array.from(api.VISUAL_DESIGNS, (item) => item.value).join("|"), "default|legacy");
  assert.equal(api.VISUAL_THEMES.find((item) => item.value === "default")?.detail, "Toki's default analytics look.");
  api.applyDocumentThemes({ theme: "dark", visual_design: "legacy", visual_theme: theme });

  assert.equal(context.document.documentElement.dataset.visualDesign, "legacy");
  assert.equal(context.document.documentElement.dataset.visualTheme, theme);
  assert.equal(context.document.documentElement.dataset.theme, "dark");
  assert.equal(api.normalizeVisualDesignId("", "legacy"), "legacy");
});

test("legacy frontend design keeps selected visual theme effective and selectable", () => {
  const { api, context } = loadApp();
  const effects = new FakeElement("div");
  const theme = registerTestTheme(api);
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => {
    if (selector === '[data-region="theme-effects"]') return effects;
    if (selector === '[data-region="settings"]') return drawer;
    return new FakeElement();
  };

  const settings = {
    theme: "dark",
    visual_design: "legacy",
    visual_theme: theme,
    title_mode: "token",
    width_mode: "short",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens"],
    provider_order: ["codex"],
    visible_providers: ["codex"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
    home_heatmap_enabled: true,
  };

  api.applyDocumentThemes(settings);
  api.renderSettingsDrawer(settings);

  const visualThemeSelect = findByDataset(drawer, "setting", "visual_theme");
  assert.equal(context.document.documentElement.dataset.visualDesign, "legacy");
  assert.equal(context.document.documentElement.dataset.visualTheme, theme);
  assert.equal(effects.dataset.theme, theme);
  assert.equal(visualThemeSelect?.value, theme);
  assert.equal(visualThemeSelect?.hasAttribute("disabled"), false);
});

test("switching frontend design persists the selected visual theme", async () => {
  const calls = [];
  const { api } = loadApp({
    fetch: async (url, init) => {
      calls.push({ url: String(url), init });
      return { ok: true, json: async () => JSON.parse(init.body) };
    },
  });
  api.state.settings = {
    theme: "dark",
    visual_design: "default",
    visual_theme: "scratch",
    title_mode: "token",
    width_mode: "short",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens"],
    provider_order: ["codex"],
    visible_providers: ["codex"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
  };
  const select = new FakeElement("select");
  select.dataset.setting = "visual_design";
  select.value = "legacy";

  await api.persistControlSetting(select);

  const body = JSON.parse(calls[0].init.body);
  assert.equal(body.visual_design, "legacy");
  assert.equal(body.visual_theme, "scratch");
  assert.equal(api.state.settings.visual_theme, "scratch");
});

test("theme changes repaint dashboard colors without waiting for snapshot refresh", async () => {
  const settings = {
    theme: "light",
    visual_design: "default",
    visual_theme: "default",
    provider_order: [],
    visible_providers: [],
  };
  const { api, context } = loadApp({
    fetch: async (_url, init) => ({
      ok: true,
      json: async () => JSON.parse(init.body),
    }),
  });
  const theme = registerTestTheme(api);
  vm.runInContext(`
    applyDocumentThemes = () => {};
    renderSummary = (_snapshot, _agg, options = {}) => {
      state.__themeSummaryRenders = (state.__themeSummaryRenders || 0) + 1;
      state.__themeSummaryOptions = options;
    };
    renderHomeHeatmap = () => {};
    renderSettingsDrawerPreservingPosition = () => {};
    applySettingsBusyState = () => {};
    updateSettingsSaveStatus = () => {};
    scheduleSettingsSavedClear = () => {};
    fetchSnapshot = async () => {
      state.__themeSnapshotFetches = (state.__themeSnapshotFetches || 0) + 1;
      return false;
    };
  `, context);
  api.state.settings = cloneValue(settings);
  api.state.settingsPersisted = cloneValue(settings);
  api.state.snapshot = {
    settings: cloneValue(settings),
    plans: [],
    tokens: { seven_day: { tokens: 1_000_000 } },
    analytics: {
      periods: {
        week: { stats: { tokens: 1_000_000 }, daily: [], models: [] },
      },
    },
  };

  await api.persistSettings({ visual_theme: theme });

  assert.ok(api.state.__themeSummaryRenders >= 1);
  assert.equal(api.state.__themeSummaryOptions.suppressSecondaryMotion, true);
  assert.equal(api.state.__themeSnapshotFetches, 1);
  assert.ok(api.state.presentationSignature.includes(`"visual":"${theme}"`));
});

test("theme-scoped healthy color overrides stay qualified by the legacy design", () => {
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  // A skin may recolor the healthy state, but only for the legacy design. An
  // unqualified :root[data-visual-theme=...] rule would bleed into the
  // default design, which is what this guards against.
  const unqualified = styles.match(
    /:root\[data-visual-theme="[a-z0-9-]+"\]\s+\.provider-headline-percent\.status-healthy/g,
  ) ?? [];
  assert.equal(unqualified.join("|"), "");
});

test("native surface mode wins over the persisted floating-window preference", () => {
  const { api, context } = loadApp();
  context.document.querySelector = () => new FakeElement("div");
  context.document.documentElement.dataset.nativeSurfaceMode = "popover";

  api.applyDocumentThemes({ theme: "light", visual_design: "default", visual_theme: "default", surface_mode: "desktop_floating" });

  assert.equal(context.document.documentElement.dataset.surfaceMode, "popover");
  delete context.document.documentElement.dataset.nativeSurfaceMode;
  api.applyDocumentThemes({ theme: "light", visual_design: "default", visual_theme: "default", surface_mode: "desktop_floating" });
  assert.equal(context.document.documentElement.dataset.surfaceMode, "desktop_floating");
});

test("rotating a random theme cycles across built-in visual themes", () => {
  const { api, context } = loadApp();
  context.document.querySelector = () => new FakeElement("div");
  api.state.randomVisualTheme = "cobalt";

  const resolved = api.rotateRandomVisualTheme({ theme: "light", visual_theme: "random" });

  const pool = api.randomVisualThemePool();
  assert.ok(pool.includes(resolved));
  assert.notEqual(resolved, "cobalt");
  assert.equal(context.document.documentElement.dataset.visualTheme, resolved);
});

test("effect registry is empty and loads nothing from a remote host", () => {
  const { api } = loadApp();
  // Skins used to pull their artwork from a single asset host. Both the
  // artwork and the host are gone; a fork adding effects should bundle its
  // own assets rather than reintroduce a fetch to somebody else's CDN.
  assert.equal(Object.keys(api.THEME_EFFECT_SPECS).length, 0);
  const source = readFileSync(new URL("./app.js", import.meta.url), "utf8");
  // http://www.w3.org/2000/svg is an XML namespace identifier, never fetched.
  const origins = (source.match(/https?:\/\/[^"'`\s)]+/g) ?? [])
    .filter((url) => !/^https?:\/\/(127\.0\.0\.1|localhost)/.test(url))
    .filter((url) => url !== "http://www.w3.org/2000/svg");
  assert.equal(origins.join("|"), "", "front end should not fetch from a remote origin");
});

test("effect renderer splits background and foreground layers", () => {
  const { api, context } = loadApp();
  const background = new FakeElement("div");
  const foreground = new FakeElement("div");
  context.document.querySelector = (selector) => {
    if (selector === '[data-region="theme-effects"]') return background;
    if (selector === '[data-region="theme-foreground"]') return foreground;
    return new FakeElement();
  };
  context.document.querySelectorAll = () => [background, foreground];

  api.applyDocumentThemes({ theme: "dark", visual_theme: "default" });

  // No skin registers effects, so both layers stay empty; what matters is
  // that the renderer resolves them without throwing.
  assert.equal(background.children.length, 0);
  assert.equal(foreground.children.length, 0);
});

test("provider header hover does not repaint the card", () => {
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  const hoverBlocks = styles.match(/[^{}]*\.provider-header[^{}]*:hover[^{}]*\{[^{}]*\}/g) ?? [];
  const repaintBlocks = hoverBlocks.filter((block) => /\bbackground(?:-color|-image)?\s*:/.test(block));
  assert.deepEqual(
    repaintBlocks,
    [],
    "provider headers should stay visually stable on hover across all visual themes",
  );
});

test("tokenscope settings CSS uses flat controls and motion hooks", () => {
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  let legacyStyles = "";
  try {
    legacyStyles = readFileSync(new URL("./legacy.css", import.meta.url), "utf8");
  } catch (err) {
    if (err?.code !== "ENOENT") throw err;
  }
  const localFonts = [
    "ibm-plex-sans-latin-500-700.woff2",
    "ibm-plex-mono-latin-500.woff2",
    "ibm-plex-mono-latin-600.woff2",
    "ibm-plex-mono-latin-700.woff2",
    "space-grotesk-latin-700.woff2",
  ];
  assert.ok(styles.includes(".ts-no-transition"), "theme transition suppression class should be defined");
  assert.ok(styles.includes('font-family: "Decade IBM Plex Sans"'), "default should load local IBM Plex Sans");
  assert.ok(styles.includes('font-family: "Decade IBM Plex Mono"'), "default should load local IBM Plex Mono");
  assert.ok(styles.includes('font-family: "Decade Space Grotesk"'), "default should load local Space Grotesk");
  for (const font of localFonts) {
    assert.ok(styles.includes(`url("./fonts/${font}")`), `${font} should be used by default CSS`);
    assert.equal(legacyStyles.includes(font), false, `${font} should not be referenced by legacy CSS`);
  }
  assert.equal(styles.includes("fonts.googleapis.com"), false, "runtime CSS must not request Google Fonts");
  assert.equal(styles.includes("fonts.gstatic.com"), false, "runtime CSS must not request third-party font files");
  assert.ok(styles.includes("::view-transition-new(decade-numeric)"), "WebKit ViewTransition numeric path should be defined");
  assert.ok(styles.includes("@keyframes decade-webkit-view-transition-numeric-in"), "CSS blur ViewTransition should be defined");
  assert.ok(styles.includes(".is-heatmap-animating .heatmap-cell:not(.is-placeholder)"), "heatmap cells should use an isolated animation class");
  assert.ok(styles.includes("@keyframes tokenscope-row-in"), "period changes should replay row entry motion");
  assert.ok(styles.includes("@keyframes tokenscope-fill-x"), "period changes should replay bar fill motion");
  assert.ok(styles.includes(':root[data-surface-mode="desktop_floating"] .menubar-panel'), "floating windows should own a separate corner treatment");
  assert.equal(styles.includes(".is-tokenscope-animating"), false, "TokenScope parity should not add synthetic section-entry animations");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) input[type="checkbox"]'), "default settings should own checkbox styling");
  assert.ok(styles.includes(':root[data-theme="dark"][data-visual-theme="default"]'), "default-only color-scheme rules should not override web themes");
  assert.ok(styles.includes("var(--heatmap-level-4, var(--ts-accent))"), "heatmap levels should adapt to visual themes");
  assert.ok(styles.includes("--ts-warning: color-mix"), "modern runtime should derive warning from theme tokens");
  assert.ok(styles.includes("--ts-warning-text: var(--ts-warning);"), "modern warning text should default to the themed warning color");
  assert.ok(styles.includes("--ts-danger: color-mix"), "modern runtime should derive danger from theme tokens");
  assert.ok(styles.includes("--ts-critical: color-mix"), "modern runtime should derive critical from theme tokens");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .provider-list { order: 2; }'), "Provider quota should be second after Total Tokens");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .menubar-summary { order: 3; }'), "analytics sections should follow Provider quota");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .menubar-body {\n  display: flex;\n  flex-direction: column;\n  padding: 14px 15px 15px;'), "default body should match Tokenscope spacing");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .menubar-body::-webkit-scrollbar'), "default body should hide WebKit scrollbars");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .menubar-header {\n  display: grid;'), "header should reserve space for the Proxy and actions");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .menubar-panel.is-settings-open .menubar-header {\n  display: none;'), "modern settings should replace the dashboard header instead of stacking a second header below it");
  assert.ok(styles.includes('clamp(140px, calc(100vw - 172px), 186px)'), "period control should stay wide at the native width and shrink safely on narrow views");
  assert.ok(styles.includes('.dashboard-navigation {\n  grid-column: 1 / -1;'), "navigation should use the full second row");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .header-actions {\n  grid-column: 3;\n  justify-self: end;'), "header actions should occupy the right grid column");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .tokenscope-segmented button {\n  flex: 1 1 auto;\n  overflow: visible;\n  text-overflow: clip;\n  font-size: 10.5px;'), "period labels should receive content-aware space without reducing the font");
  assert.ok(styles.includes('@media (max-width: 340px)'), "narrow views should reserve enough room for the centered period rail");
  assert.ok(styles.includes('.menubar-header { column-gap: 4px; }'), "narrow views should compact toolbar spacing");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .icon-btn[data-action="refresh"].is-loading svg {\n  animation-name: decade-spin-counterclockwise;'), "modern refresh loading motion should follow the counterclockwise arrow");
  assert.ok(styles.includes('@keyframes decade-spin-counterclockwise {\n  to { transform: rotate(-360deg); }'), "counterclockwise refresh keyframes should not change other loading icons");
  assert.ok(styles.includes(".icon-btn svg {\n  width: 14px;\n  height: 14px;\n  flex: 0 0 14px;"), "icon button swaps should keep a stable icon box");
  assert.ok(styles.includes(".decade-screenshot-clone {\n  height: auto !important;\n  max-height: none !important;\n  overflow: visible !important;"), "full screenshot layout should expand only the offscreen clone");
  assert.equal(styles.includes("var(--decade-screenshot-panel-height)"), false, "visible screenshot panel should no longer lock height during capture");
  assert.equal(styles.includes("var(--decade-screenshot-body-height)"), false, "visible screenshot body should no longer lock height during capture");
  assert.equal(styles.includes(':root[data-screenshotting="1"]'), false, "screenshot clone styling should not keep unused screenshot mode selectors");
  assert.equal(styles.includes(':root[data-screenshotting="1"] .menubar-body {\n  max-height: none;'), false, "screenshot mode must not expand the visible scroll body");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .settings-card {\n  gap: 8px;\n  padding: 0;\n  border: 0 !important;\n  border-radius: 0;\n  background: transparent;'), "default settings cards should have no hard panel background");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .settings-drawer {\n  gap: 0;\n  padding: 0 15px 14px;\n  background: var(--ts-panel);'), "modern settings should use the same solid panel color as the dashboard");
  assert.ok(styles.includes('background-color: var(--ts-panel) !important;\n  background-image: none !important;'), "visual themes must not restore gradient settings surfaces");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .segmented {\n  border: 0;'), "modern settings segmented controls should not have hard borders");
  assert.ok(styles.includes('.segmented[data-segmented="title-mode"] {\n  grid-template-columns: repeat(5, minmax(0, 1fr));\n  grid-auto-flow: column;'), "status bar modes should stay on one row");
  assert.ok(styles.includes('.segmented[data-segmented="title-mode"] .segment {\n  min-width: 0;'), "long status mode labels should not expand the mode row");
  assert.ok(
    styles.includes(':root:not([data-visual-design="legacy"]) .field input[type="number"],') &&
      styles.includes(':root:not([data-visual-design="legacy"]) .field input[type="text"],'),
    "modern settings should own number and text input styling",
  );
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .plan-long-row select {\n  border: 0;\n  outline: 0;'), "modern settings inputs/selects should not have hard borders");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) input[type="checkbox"] {\n  width: 15px;\n  height: 15px;\n  margin: 0;\n  border: 0;'), "modern checkboxes should keep stable borderless sizing");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) input[type="checkbox"]:checked {\n  background-color: var(--ts-accent);\n  background-image: none;'), "checked checkboxes should use a flat native fill");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) input[type="checkbox"]:focus-visible {\n  outline: 2px solid'), "modern checkboxes should keep a focus-visible ring");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) input[type="checkbox"]:disabled {\n  cursor: default;\n  opacity: 0.42;'), "modern checkboxes should keep a disabled state");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) input[type="checkbox"].settings-switch {\n  position: relative;\n  width: 34px;\n  height: 20px;\n  border: 0;'), "modern switches should keep stable borderless sizing");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .appearance-settings-card .field select {\n  width: 144px;\n  max-width: 144px;'), "appearance selects should use one stable width");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .settings-option {\n  grid-template-columns: 18px minmax(0, 1fr);\n  align-items: center;'), "status choices should vertically center their radio indicator");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .settings-radio::after'), "status choices should use the shared flat radio treatment");
  assert.ok(styles.includes('.settings-check-item input.settings-choice-input'), "metric choices should hide the native checkbox beneath the shared indicator");
  assert.ok(styles.includes('.settings-choice-input:checked + .settings-radio'), "metric choices should reuse the status choice indicator state");
  assert.ok(styles.includes('.settings-disclosure[open] > .settings-disclosure-content'), "collapsed settings sections should use a focused reveal animation");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .quota-semantics-row > strong'), "quota semantics should use one compact inline row");
  assert.ok(styles.includes('.tokenscope-split-legend:has(.tokenscope-live-rate.is-visible)'), "TPS visibility should animate the legend layout");
  assert.ok(styles.includes('.tokenscope-live-rate.is-visible {\n  max-width: 76px;\n  opacity: 1;'), "live TPS should fade into a reserved animated column");
  assert.equal(styles.includes("data:image/svg+xml"), false, "runtime CSS should not embed checkbox SVG drawings");
  assert.ok(styles.includes(".segmented {\n  display: grid;\n  grid-template-columns: repeat(2, 1fr);\n  gap: 2px;\n  background: hsl(var(--muted));\n  padding: 2px;\n  border: 1px solid"), "legacy/base segmented controls should retain old borders");
  assert.ok(styles.includes(".field input[type=\"number\"],\n.field input[type=\"text\"],\n.field input[type=\"url\"],\n.field input[type=\"password\"],\n.field select {\n  background: hsl(var(--input));\n  border: 1px solid"), "legacy/base inputs should retain old borders");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .provider-card {\n  border-color: transparent;\n  border-radius: 0;\n  background: transparent;\n  box-shadow: none;\n  border-top: 0;'), "default provider rows should have no hard card background");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .provider-quotas--tokenscope .tokenscope-quota-row'), "default provider quota should use Tokenscope bar rows");
  assert.ok(styles.includes('.tokenscope-quota-row.status-warning .tokenscope-quota-track i {\n  background: var(--ts-warning);'), "provider warning quota bars should use themed semantic color");
  assert.ok(styles.includes('.tokenscope-quota-row.status-danger .tokenscope-quota-track i {\n  background: var(--ts-danger);'), "provider danger quota bars should use themed semantic color");
  assert.ok(styles.includes('.tokenscope-quota-row.status-critical .tokenscope-quota-track i {\n  background: var(--ts-critical);'), "provider critical quota bars should use themed semantic color");
  assert.equal(styles.includes("#d0a85e"), false, "provider warning quota bars should not keep fixed legacy gold");
  assert.equal(styles.includes("#d46f6f"), false, "provider danger quota bars should not keep fixed legacy red");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .tokenscope-quota-label {\n  min-width: 0;\n  overflow: hidden;\n  text-overflow: ellipsis;\n  white-space: nowrap;'), "long provider quota labels should truncate without shifting bar columns");
  assert.equal(styles.includes(':root:not([data-visual-design="legacy"]) .provider-quotas--tokenscope .quota-meter'), false, "default provider quota should not restyle circular meters");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .provider-quotas--tokenscope .tokenscope-quota-age {\n  display: inline-flex;'), "default provider quota should show reset countdown inline");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .heatmap-range-select {\n  min-width: 52px;'), "default heatmap should use a compact range select");
  assert.ok(styles.includes(':root:not([data-visual-design="legacy"]) .heatmap-range-select:focus'), "default heatmap range select should keep keyboard focus styling");
  assert.equal(styles.includes(".heatmap-grid-wrap.is-fit-window"), false, "long heatmaps should keep fixed-size cells and scroll instead of shrinking");
  assert.equal(styles.includes("--heatmap-cell: 5px;"), false, "default heatmap cells should not collapse to 5px");
});

test("default theme heatmap uses Tokenscope green ramps in light and dark", () => {
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  const defaultBase = styles.match(/:root\[data-visual-theme="default"\]\s*\{[\s\S]*?\n\}/)?.[0] || "";
  const nativeLightBlock = styles.match(/:root\[data-theme="light"\]\[data-visual-theme="default"\],\s*:root\[data-theme="system"\]\[data-system-theme="light"\]\[data-visual-theme="default"\]\s*\{[\s\S]*?\n\}/)?.[0] || "";
  const systemLightFallbackBlocks = Array.from(styles.matchAll(/:root\[data-theme="system"\]:not\(\[data-system-theme\]\)\[data-visual-theme="default"\]\s*\{[\s\S]*?\n  \}/g)).map((match) => match[0]);

  for (const line of [
    "--heatmap-level-0: #2c2f33;",
    "--heatmap-level-1: #214a3a;",
    "--heatmap-level-2: #237948;",
    "--heatmap-level-3: #25a05d;",
    "--heatmap-level-4: #45d9b7;",
  ]) {
    assert.ok(defaultBase.includes(line), `dark default heatmap token missing: ${line}`);
  }
  for (const line of [
    "--heatmap-level-0: #f0f1f0;",
    "--heatmap-level-1: #bdddcf;",
    "--heatmap-level-2: #8bc5aa;",
    "--heatmap-level-3: #56a97e;",
    "--heatmap-level-4: #007e70;",
  ]) {
    assert.ok(nativeLightBlock.includes(line), `native light default heatmap token missing: ${line}`);
    assert.ok(systemLightFallbackBlocks.some((block) => block.includes(line)), `system media fallback heatmap token missing: ${line}`);
  }
  assert.equal(styles.includes(':root[data-visual-theme="legacy"] {\n  --heatmap-level-0: #f0f1f0;'), false);
});

test("home heatmap renders daily cells with tooltip data", () => {
  const { api, context } = loadApp();
  const region = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="home-heatmap"]' ? region : new FakeElement();
  api.state.settings = { home_heatmap_enabled: true };
  api.renderHomeHeatmap({
    heatmap: {
      range: "365D",
      age_seconds: 3600,
      cached: true,
      stale: true,
      days: [
        { date: "2026-06-01", tokens: 0, token_display: "0", cost_display: "$0.00", level: 0 },
        { date: "2026-06-02", tokens: 1200000, token_display: "1.2M", cost_display: "$1.20", model_display: "gpt5.5", level: 4 },
      ],
    },
  });
  assert.ok(collectText(region).includes("Activity"));
  assert.ok(collectText(region).includes("1Y"));
  assert.ok(collectText(region).includes("stale"));
  assert.ok(collectText(region).includes("1h old"));
  assert.equal(region.classList.contains("is-stale"), true);
  assert.ok(findByDataset(region, "action", "heatmap-selection"), "expected compact heatmap range select");
  assert.equal(findByDataset(region, "action", "heatmap-range"), null);
  assert.ok(findByClass(region, "heatmap-grid-wrap"), "expected heatmap alignment wrapper");
  const grid = findByClass(region, "heatmap-grid");
  assert.ok(grid, "expected heatmap grid");
  const cells = collectByDataset(grid, "level");
  assert.equal(cells.length, 2);
  assert.equal(cells[1].dataset.date, "2026-06-02");
  assert.ok(cells[1].dataset.tooltip.includes("1.2M tokens"));
  assert.ok(cells[1].dataset.tooltip.includes("gpt5.5"));
  assert.ok(cells[1].dataset.tooltip.includes("$1.20"));
});

test("home heatmap exposes one compact range select with rolling windows and years", () => {
  const { api, context } = loadApp();
  const region = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="home-heatmap"]' ? region : new FakeElement();
  api.state.settings = { home_heatmap_enabled: true, visual_theme: "default" };
  const snapshot = {
    generated_at: "2026-06-04T12:00:00Z",
    heatmap: {
      range: "365D",
      days: [
        { date: "2026-06-04", tokens: 12, token_display: "12", cost_display: "$0.01", level: 4 },
        { date: "2025-12-31", tokens: 8, token_display: "8", cost_display: "$0.01", level: 3 },
      ],
    },
  };

  api.renderHomeHeatmap(snapshot);

  assert.equal(findByDataset(region, "action", "heatmap-range"), null);
  assert.equal(findByDataset(region, "action", "heatmap-year"), null);
  const rangeSelect = findByDataset(region, "action", "heatmap-selection");
  assert.ok(rangeSelect, "expected compact heatmap range select");
  assert.equal(rangeSelect.value, "rolling");
  assert.deepEqual((rangeSelect.children || []).map((node) => collectText(node)), ["1M", "3M", "6M", "1Y", "Year", "2026", "2025"]);

  api.state.heatmapSelection = "2025";
  api.renderHomeHeatmap(snapshot);
  const selectedRange = findByDataset(region, "action", "heatmap-selection");
  assert.equal(selectedRange.value, "2025");
  const yearWrap = findByClass(region, "heatmap-grid-wrap");
  assert.equal(yearWrap?.dataset.weeks, "53");
  assert.equal(findByClass(region, "heatmap-week-grid")?.className.includes("is-fit-window"), false);
});

test("home heatmap range select changes selection and only repaints heatmap", () => {
  const { api, context, documentListeners, timers } = loadApp();
  const region = new FakeElement("section");
  context.window.matchMedia = () => ({ matches: false });
  context.document.querySelector = (selector) => selector === '[data-region="home-heatmap"]' ? region : new FakeElement();
  api.attachHandlers();
  api.state.settings = { home_heatmap_enabled: true, visual_theme: "default" };
  const snapshot = {
    generated_at: "2026-06-04T12:00:00Z",
    heatmap: {
      range: "365D",
      days: [
        { date: "2026-06-04", tokens: 12, token_display: "12", cost_display: "$0.01", level: 4 },
        { date: "2025-12-31", tokens: 8, token_display: "8", cost_display: "$0.01", level: 3 },
      ],
    },
  };
  api.state.snapshot = snapshot;
  api.renderHomeHeatmap(snapshot);
  const rangeSelect = findByDataset(region, "action", "heatmap-selection");
  const beforeGeneration = api.state.heatmapAnimationGeneration;
  vm.runInContext(`
    renderHomeHeatmap = () => { state.__heatmapRenders = (state.__heatmapRenders || 0) + 1; };
    renderHeader = () => { state.__headerRenders = (state.__headerRenders || 0) + 1; };
    renderProviders = () => { state.__providerRenders = (state.__providerRenders || 0) + 1; };
    renderSummary = () => { state.__summaryRenders = (state.__summaryRenders || 0) + 1; };
    renderTokensStrip = () => { state.__tokenRenders = (state.__tokenRenders || 0) + 1; };
  `, context);

  rangeSelect.value = "2025";
  documentListeners.change[0]({ target: rangeSelect });

  assert.equal(api.state.heatmapSelection, "2025");
  assert.equal(api.state.heatmapAnimationGeneration, beforeGeneration + 1);
  assert.equal(context.document.documentElement.classList.contains("is-heatmap-animating"), true);
  assert.equal(context.document.documentElement.classList.contains("is-tokenscope-animating"), false);
  assert.equal(timers.length, 1);
  assert.equal(api.state.__heatmapRenders, 1);
  assert.equal(api.state.__headerRenders, undefined);
  assert.equal(api.state.__providerRenders, undefined);
  assert.equal(api.state.__summaryRenders, undefined);
  assert.equal(api.state.__tokenRenders, undefined);
});

test("home heatmap range select restores rolling state", () => {
  const { api, context, documentListeners, timers } = loadApp();
  const region = new FakeElement("section");
  context.window.matchMedia = () => ({ matches: false });
  context.document.querySelector = (selector) => selector === '[data-region="home-heatmap"]' ? region : new FakeElement();
  api.attachHandlers();
  api.state.settings = { home_heatmap_enabled: true, visual_theme: "default" };
  api.state.heatmapSelection = "2025";
  const snapshot = {
    generated_at: "2026-06-04T12:00:00Z",
    heatmap: {
      range: "365D",
      days: [
        { date: "2026-06-04", tokens: 12, token_display: "12", cost_display: "$0.01", level: 4 },
        { date: "2025-12-31", tokens: 8, token_display: "8", cost_display: "$0.01", level: 3 },
      ],
    },
  };
  api.state.snapshot = snapshot;
  api.renderHomeHeatmap(snapshot);
  const rangeSelect = findByDataset(region, "action", "heatmap-selection");
  assert.equal(rangeSelect.value, "2025");
  rangeSelect.value = "rolling";

  documentListeners.change[0]({ target: rangeSelect });

  assert.equal(api.state.heatmapSelection, "rolling");
  assert.equal(findByDataset(region, "action", "heatmap-selection").value, "rolling");
  assert.equal(context.document.documentElement.classList.contains("is-heatmap-animating"), true);
  assert.equal(context.document.documentElement.classList.contains("is-tokenscope-animating"), false);
  assert.equal(timers.length, 1);
});

test("legacy heatmap keeps range tabs and year select", () => {
  const { api, context } = loadApp();
  const region = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="home-heatmap"]' ? region : new FakeElement();
  api.state.settings = { home_heatmap_enabled: true, visual_theme: "legacy" };
  api.renderHomeHeatmap({
    generated_at: "2026-06-04T12:00:00Z",
    heatmap: {
      range: "365D",
      days: [
        { date: "2026-06-04", tokens: 12, token_display: "12", cost_display: "$0.01", level: 4 },
        { date: "2025-12-31", tokens: 8, token_display: "8", cost_display: "$0.01", level: 3 },
      ],
    },
  });

  const rangeButtons = collectByDataset(region, "action")
    .filter((node) => node.dataset.action === "heatmap-range");
  assert.deepEqual(rangeButtons.map((node) => collectText(node)), ["1M", "3M", "6M", "1Y"]);
  const yearSelect = findByDataset(region, "action", "heatmap-year");
  assert.ok(yearSelect, "expected legacy year select");
  assert.equal(findByDataset(region, "action", "heatmap-selection"), null);
});

test("home heatmap year selection fills no-data days", () => {
  const { api } = loadApp();
  const days = api.normalizeHeatmapDays([
    { date: "2026-01-01", tokens: 0, token_display: "0", cost_display: "$0.00", level: 0 },
    { date: "2026-01-02", tokens: 1200000, token_display: "1.2M", cost_display: "$1.20", level: 4 },
    { date: "2026-01-03", tokens: 0, token_display: "0", cost_display: "$0.00", level: 0 },
    { date: "2026-01-04", tokens: 0, token_display: "0", cost_display: "$0.00", level: 0 },
  ], "2026", new Date("2026-01-04T12:00:00"));
  assert.equal(days.length, 4);
  assert.equal(days.map((day) => day.date).join("|"), "2026-01-01|2026-01-02|2026-01-03|2026-01-04");
  assert.equal(days[0].tokens, 0);
  assert.equal(days[1].token_display, "1.2M");
  assert.equal(days[2].level, 0);

  const options = api.heatmapYearOptions([
    { date: "2026-01-01" },
    { date: "2026-01-02" },
  ], new Date("2026-01-02T12:00:00"));
  assert.equal(options.map((option) => option.label).join("|"), "1M|3M|6M|1Y|2026");
});

test("home heatmap range options include recent months and partial years", () => {
  const { api } = loadApp();
  const days = [];
  for (const date = new Date(2025, 5, 5); date <= new Date(2026, 5, 4); date.setDate(date.getDate() + 1)) {
    const key = `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
    const tokens = key === "2026-05-05" ? 1000 : key === "2026-06-04" ? 10 : 0;
    days.push({
      date: key,
      tokens,
      token_display: String(tokens),
      cost_display: "$0.00",
      level: 0,
    });
  }
  const options = api.heatmapYearOptions(days, new Date("2026-06-04T12:00:00"));
  assert.equal(options.map((option) => option.label).join("|"), "1M|3M|6M|1Y|2026|2025");

  const recent = api.normalizeHeatmapDays(days, "rolling-30", new Date("2026-06-04T12:00:00"));
  assert.equal(recent.length, 30);
  assert.equal(recent[0].date, "2026-05-06");
  assert.equal(recent[29].date, "2026-06-04");
  assert.equal(recent[29].tokens, 10);
  assert.equal(recent[29].level, 1, "rolling-30 should keep the full snapshot intensity baseline");

  const visible = api.normalizeHeatmapDays(days, "2025", new Date("2026-06-04T12:00:00"));
  assert.equal(visible.length, 365);
  assert.equal(visible[0].date, "2025-01-01");
  assert.equal(visible[0].tokens, 0);
  assert.equal(visible[155].date, "2025-06-05");
});

test("home heatmap levels stay stable across range subsets", () => {
  const { api } = loadApp();
  const days = [
    { date: "2026-05-05", tokens: 1000, token_display: "1K", cost_display: "$0.01", level: 4 },
    { date: "2026-06-04", tokens: 10, token_display: "10", cost_display: "$0.00", level: 4 },
  ];
  const now = new Date("2026-06-04T12:00:00");
  const rolling = api.normalizeHeatmapDays(days, "rolling-30", now);
  const year = api.normalizeHeatmapDays(days, "2026", now);
  const rollingDay = rolling.find((day) => day.date === "2026-06-04");
  const yearDay = year.find((day) => day.date === "2026-06-04");
  assert.ok(rollingDay, "expected target day in rolling range");
  assert.ok(yearDay, "expected target day in year range");
  assert.equal(rollingDay.level, yearDay.level);
  assert.equal(yearDay.level, 1);
});

test("home heatmap empty source rolling windows return no synthetic days", () => {
  const { api } = loadApp();
  const now = new Date("2026-06-04T12:00:00");
  assert.equal(api.normalizeHeatmapDays([], "rolling-30", now).length, 0);
  assert.equal(api.normalizeHeatmapDays([], "rolling-90", now).length, 0);
  assert.equal(api.normalizeHeatmapDays([], "rolling-180", now).length, 0);
});

test("clear AntiGravity CSRF sends explicit unset flag", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  context.__savedSettings = null;
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  api.state.settings = { plan_antigravity_csrf_token_set: true };
  await api.clearAntigravityCSRF();
  const saved = api.state.__savedSettings;
  assert.equal(saved.plan_antigravity_csrf_token, "");
  assert.equal(saved.plan_antigravity_csrf_token_set, false);
});

test("test snapshot preserves settings after save refresh", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  context.window.__DECADE_TEST_SNAPSHOT = {
    generated_at: new Date().toISOString(),
    settings: { warning_percent: 70, critical_percent: 90 },
    plans: [],
  };
  api.state.settings = { warning_percent: 60, critical_percent: 85 };
  const ok = await api.fetchSnapshot(true);
  assert.equal(ok, true);
  assert.equal(api.state.settings.warning_percent, 60);
  assert.equal(api.state.settings.critical_percent, 85);
});

test("settings number control persists refresh interval as a number", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  api.state.settings = { refresh_seconds: 1800, warning_percent: 70, critical_percent: 90 };
  const input = new context.HTMLInputElement("input");
  input.type = "number";
  input.value = "600";
  input.dataset.setting = "refresh_seconds";

  await api.persistControlSetting(input);

  assert.equal(api.state.__savedSettings.refresh_seconds, 600);
  assert.equal(api.state.settings.refresh_seconds, 600);
});

test("stale settings icon heat quota control is ignored", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  api.state.settings = {
    status_icon_heat_quota_selection: { provider: "codex", quota: "seven_day" },
  };
  const select = new context.HTMLSelectElement("select");
  select.value = "claude_code|seven_day";
  select.dataset.setting = "status_icon_heat_quota_selection";

  const persisted = await api.persistControlSetting(select);

  assert.equal(persisted, false);
  assert.equal(api.state.__savedSettings, undefined);
  assert.equal(
    JSON.stringify(api.state.settings.status_icon_heat_quota_selection),
    JSON.stringify({ provider: "codex", quota: "seven_day" }),
  );
});

test("integration icon heat controls persist when the selector is valid", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  api.state.settings = {
    visual_design: "default",
    status_icon_heat_enabled: true,
    status_icon_heat_quota_selection: { provider: "auto", quota: "auto" },
    status_icon_heat_color_mode: "theme",
    status_icon_heat_color_scale: {
      low: "#112233",
      medium: "#445566",
      high: "#778899",
    },
  };
  api.state.snapshot = {
    plans: [
      {
        provider: "codex",
        status: "supported",
        display_name: "Codex",
        quotas: [
          { type: "subscription", key: "five_hour", label: "5h", display: "60%" },
          { type: "subscription", key: "seven_day", label: "7d", display: "23%" },
        ],
      },
    ],
  };

  const select = new context.HTMLSelectElement("select");
  select.value = "codex|seven_day";
  select.dataset.setting = "status_icon_heat_quota_selection";
  const quotaPersisted = await api.persistControlSetting(select);

  const mode = new context.HTMLSelectElement("select");
  mode.value = "custom";
  mode.dataset.setting = "status_icon_heat_color_mode";
  const modePersisted = await api.persistControlSetting(mode);

  const input = new context.HTMLInputElement("input");
  input.type = "color";
  input.value = "#abcdef";
  input.dataset.setting = "status_icon_heat_color_medium";
  const colorPersisted = await api.persistControlSetting(input);

  assert.notEqual(quotaPersisted, false);
  assert.notEqual(modePersisted, false);
  assert.notEqual(colorPersisted, false);
  assert.equal(
    JSON.stringify(api.state.settings.status_icon_heat_quota_selection),
    JSON.stringify({ provider: "codex", quota: "seven_day" }),
  );
  assert.equal(api.state.settings.status_icon_heat_color_mode, "custom");
  assert.equal(api.state.settings.status_icon_heat_color_scale.medium, "#ABCDEF");
});

test("integration icon heat invalid values are ignored", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  const palette = {
    low: "#112233",
    medium: "#445566",
    high: "#778899",
  };
  api.state.settings = {
    visual_design: "default",
    status_icon_heat_enabled: true,
    status_icon_heat_quota_selection: { provider: "codex", quota: "seven_day" },
    status_icon_heat_color_mode: "theme",
    status_icon_heat_color_scale: palette,
  };
  api.state.snapshot = {
    plans: [
      {
        provider: "codex",
        status: "supported",
        quotas: [{ key: "seven_day", label: "7d" }],
      },
    ],
  };

  const quota = new context.HTMLSelectElement("select");
  quota.value = "codex|seven_day|extra";
  quota.dataset.setting = "status_icon_heat_quota_selection";
  const quotaPersisted = await api.persistControlSetting(quota);

  const mode = new context.HTMLSelectElement("select");
  mode.value = "rainbow";
  mode.dataset.setting = "status_icon_heat_color_mode";
  const modePersisted = await api.persistControlSetting(mode);

  const color = new context.HTMLInputElement("input");
  color.type = "color";
  color.value = "red";
  color.dataset.setting = "status_icon_heat_color_medium";
  const colorPersisted = await api.persistControlSetting(color);

  const stop = new context.HTMLInputElement("input");
  stop.type = "color";
  stop.value = "#abcdef";
  stop.dataset.setting = "status_icon_heat_color_peak";
  const stopPersisted = await api.persistControlSetting(stop);

  assert.equal(quotaPersisted, false);
  assert.equal(modePersisted, false);
  assert.equal(colorPersisted, false);
  assert.equal(stopPersisted, false);
  assert.equal(api.state.__savedSettings, undefined);
  assert.deepEqual(api.state.settings.status_icon_heat_quota_selection, { provider: "codex", quota: "seven_day" });
  assert.equal(api.state.settings.status_icon_heat_color_mode, "theme");
  assert.deepEqual(api.state.settings.status_icon_heat_color_scale, palette);
});

test("integration icon heat color control persists", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  api.state.settings = {
    status_icon_heat_enabled: true,
    status_icon_heat_color_mode: "custom",
    status_icon_heat_color_scale: {
      low: "#112233",
      medium: "#445566",
      high: "#778899",
    },
  };
  const input = new context.HTMLInputElement("input");
  input.type = "color";
  input.value = "#abcdef";
  input.dataset.setting = "status_icon_heat_color_medium";

  const persisted = await api.persistControlSetting(input);

  assert.notEqual(persisted, false);
  assert.equal(JSON.stringify(api.state.settings.status_icon_heat_color_scale), JSON.stringify({
    low: "#112233",
    medium: "#ABCDEF",
    high: "#778899",
  }));
});

test("integration icon heat mode and toggle controls persist", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  const palette = { low: "#112233", medium: "#445566", high: "#778899" };
  api.state.settings = {
    status_icon_heat_enabled: true,
    status_icon_heat_color_mode: "theme",
    status_icon_heat_color_scale: palette,
  };
  const mode = new context.HTMLSelectElement("select");
  mode.value = "custom";
  mode.dataset.setting = "status_icon_heat_color_mode";
  const modePersisted = await api.persistControlSetting(mode);

  const toggle = new context.HTMLInputElement("input");
  toggle.type = "checkbox";
  toggle.checked = false;
  toggle.dataset.setting = "status_icon_heat_enabled";
  const togglePersisted = await api.persistControlSetting(toggle);

  assert.notEqual(modePersisted, false);
  assert.notEqual(togglePersisted, false);
  assert.equal(api.state.settings.status_icon_heat_color_mode, "custom");
  assert.equal(api.state.settings.status_icon_heat_enabled, false);
  assert.equal(JSON.stringify(api.state.settings.status_icon_heat_color_scale), JSON.stringify(palette));
});

test("settings Enter key persists refresh interval input", async () => {
  const { api, context, documentListeners } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  api.state.settings = { refresh_seconds: 1800, warning_percent: 70, critical_percent: 90 };
  api.attachHandlers();
  const input = new context.HTMLInputElement("input");
  input.type = "number";
  input.value = "900";
  input.dataset.setting = "refresh_seconds";
  let prevented = false;

  for (const listener of documentListeners.keydown || []) {
    listener({ key: "Enter", target: input, preventDefault: () => { prevented = true; } });
  }
  await Promise.resolve();
  await Promise.resolve();
  await Promise.resolve();

  assert.equal(prevented, true);
  assert.equal(api.state.__savedSettings.refresh_seconds, 900);
  assert.equal(api.state.settings.refresh_seconds, 900);
});

test("timers clamp refresh interval and clear auth recovery timer", () => {
  const { api, timers, cleared } = loadApp();
  api.state.settings = { refresh_seconds: 10 };
  api.state.popoverVisible = true;
  api.scheduleSnapshotRefresh();
  assert.equal(timers[timers.length - 1].delay, 30_000);

  api.state.settings = { refresh_seconds: 7200 };
  api.scheduleSnapshotRefresh();
  assert.equal(timers[timers.length - 1].delay, 7_200_000);

  api.state.settings = { refresh_seconds: 90000 };
  api.scheduleSnapshotRefresh();
  assert.equal(timers[timers.length - 1].delay, 86_400_000);

  const clearedBeforeAuthRecovery = cleared.length;
  api.state.authRecoveryTimer = 42;
  api.state.authRecoveryAttempt = 3;
  api.clearAuthRecoveryRefresh();
  assert.deepEqual(cleared.slice(clearedBeforeAuthRecovery), [42]);
  assert.equal(api.state.authRecoveryAttempt, 0);
});

test("popover stop clears transient toast and settings status", () => {
  const { api, context, cleared } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    showToast = (message) => { state.__toast = message; state.toastTimer = 77; };
    updateSettingsSaveStatus = (message) => { state.__settingsStatus = message; state.settingsStatus = message; };
  `, context);
  api.state.settingsStatusTimer = 88;
  api.state.refreshTimer = 99;
  api.state.heroAnimationKey = "tokens:week:1";
  api.state.heroAnimationValue = 12345;
  api.state.heroAnimationFrame = 100;
  vm.runInContext(`showToast("Refresh failed"); updateSettingsSaveStatus("Save failed");`, context);

  api.stopPopoverTimers();

  assert.equal(api.state.popoverVisible, false);
  assert.equal(api.state.toastTimer, null);
  assert.equal(api.state.settingsStatus, "");
  assert.equal(api.state.__settingsStatus, "");
  assert.equal(api.state.heroAnimationKey, "");
  assert.equal(api.state.heroAnimationValue, 0);
  assert.equal(api.state.heroAnimationFrame, 0);
  assert.ok(cleared.includes(77));
  assert.ok(cleared.includes(88));
  assert.ok(cleared.includes(99));
});

test("popover shown handling uses native generations when a hidden event is suspended", () => {
  const { api, context } = loadApp();
  vm.runInContext(`
    state.__snapshotFetches = 0;
    state.__liveStarts = 0;
    state.__heroRenders = 0;
    fetchSnapshot = async () => { state.__snapshotFetches += 1; return true; };
    startLiveRatePolling = () => { state.__liveStarts += 1; };
    rotateRandomVisualTheme = () => {};
    renderTokensStrip = (_tokens, _errors, options) => {
      state.__heroRenders += 1;
      state.__heroRenderOptions = options;
    };
  `, context);

  api.state.popoverVisible = true;
  api.resumePopoverRefresh();
  assert.equal(api.state.popoverOpenGeneration, 0);
  assert.equal(api.state.__snapshotFetches, 0);
  assert.equal(api.state.__liveStarts, 0);

  api.state.popoverVisible = false;
  api.state.inflight = true;
  api.state.settings = { visual_design: "default", visual_theme: "default" };
  api.state.snapshot = { tokens: { seven_day: { tokens: 1000 } }, errors: [] };
  api.state.presentationSignature = "stable-dashboard";
  api.resumePopoverRefresh({ detail: { generation: 1 } });
  assert.equal(api.state.popoverVisible, true);
  assert.equal(api.state.lastPopoverShownGeneration, 1);
  assert.equal(api.state.popoverOpenGeneration, 1);
  assert.equal(api.state.__snapshotFetches, 0);
  assert.equal(api.state.__liveStarts, 1);
  assert.equal(api.state.__heroRenders, 1);
  assert.equal(api.state.__heroRenderOptions.suppressSecondaryMotion, true);
  assert.equal(api.state.presentationSignature, "stable-dashboard", "reopening should not remount the lower dashboard");

  api.resumePopoverRefresh({ detail: { generation: 1 } });
  assert.equal(api.state.popoverOpenGeneration, 1, "duplicate native notifications must stay idempotent");

  api.resumePopoverRefresh({ detail: { generation: 2 } });
  assert.equal(api.state.lastPopoverShownGeneration, 2);
  assert.equal(api.state.popoverOpenGeneration, 2, "a new native generation must replay even if the hidden event was suspended");
  assert.equal(api.state.__liveStarts, 2);
  assert.equal(api.state.__heroRenders, 2);
});

test("warm popover reopen paints cached state before background refresh", () => {
  const { api, context } = loadApp();
  vm.runInContext(`
    state.__snapshotFetches = 0;
    state.__openRefreshes = 0;
    state.__scheduledRefreshes = 0;
    fetchSnapshot = async () => { state.__snapshotFetches += 1; return true; };
    scheduleOpenRefresh = () => { state.__openRefreshes += 1; };
    scheduleSnapshotRefresh = () => { state.__scheduledRefreshes += 1; };
    startLiveRatePolling = () => {};
    rotateRandomVisualTheme = () => {};
    renderTokensStrip = () => {};
    watchPopoverHeight = () => {};
  `, context);

  api.state.popoverVisible = false;
  api.state.settings = { visual_design: "default", visual_theme: "default" };
  api.state.snapshot = {
    generated_at: new Date().toISOString(),
    settings: api.state.settings,
    tokens: { seven_day: { tokens: 1000 } },
    errors: [],
  };

  api.resumePopoverRefresh({ detail: { generation: 1 } });

  assert.equal(api.state.__snapshotFetches, 0, "warm reopen must not repaint from an immediate request");
  assert.equal(api.state.__openRefreshes, 1, "warm reopen should refresh after the visible frame settles");
  assert.equal(api.state.__scheduledRefreshes, 1);
});

test("popover height watcher is reused and measures after reopen", () => {
  const { api, context, timers, windowListeners } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    rotateRandomVisualTheme = () => {};
    scheduleOpenRefresh = () => {};
    scheduleSnapshotRefresh = () => {};
  `, context);

  let resizeObserverCount = 0;
  let mutationObserverCount = 0;
  let measurementCount = 0;
  const reportedHeights = [];
  context.ResizeObserver = class {
    constructor() { resizeObserverCount += 1; }
    observe() {}
  };
  context.MutationObserver = class {
    constructor() { mutationObserverCount += 1; }
    observe() {}
  };
  context.window.webkit = {
    messageHandlers: {
      decadeResize: {
        postMessage: ({ height }) => reportedHeights.push(height),
      },
    },
  };
  context.webkit = context.window.webkit;

  const panel = new context.HTMLElement();
  panel.className = "menubar-panel";
  const header = new context.HTMLElement();
  header.className = "menubar-header";
  header.offsetHeight = 80;
  const body = new context.HTMLElement();
  body.className = "menubar-body";
  body.scrollHeight = 250;
  const footer = new context.HTMLElement();
  footer.className = "menubar-footer";
  footer.offsetHeight = 40;
  panel.appendChild(header);
  panel.appendChild(body);
  panel.appendChild(footer);
  panel.querySelector = (selector) => {
    const key = String(selector);
    if (key === ".menubar-header") measurementCount += 1;
    if (key === ".menubar-header") return header;
    if (key === ".menubar-body") return body;
    if (key === ".menubar-footer") return footer;
    return null;
  };
  context.document.querySelector = (selector) => selector === ".menubar-panel" ? panel : null;

  let heightTimerIndex = 0;
  const runHeightMeasure = () => {
    const heightTimers = timers.filter(({ delay }) => delay === 32);
    if (!heightTimers[heightTimerIndex]) return;
    heightTimers[heightTimerIndex].fn();
    heightTimerIndex += 1;
  };

  api.state.popoverVisible = false;
  api.state.snapshot = { generated_at: new Date().toISOString(), plans: [], settings: api.state.settings };
  api.resumePopoverRefresh({ detail: { generation: 1 } });
  runHeightMeasure();
  api.resumePopoverRefresh({ detail: { generation: 2 } });
  runHeightMeasure();

  assert.equal(resizeObserverCount, 1);
  assert.equal(mutationObserverCount, 1);
  assert.equal(windowListeners.decadeContentChanged.length, 1);
  assert.equal(measurementCount, 2);
  assert.deepEqual(reportedHeights, [330]);

  api.stopPopoverTimers();
  body.scrollHeight = 270;
  api.resumePopoverRefresh({ detail: { generation: 3 } });
  runHeightMeasure();

  assert.equal(resizeObserverCount, 1);
  assert.equal(mutationObserverCount, 1);
  assert.equal(windowListeners.decadeContentChanged.length, 1);
  assert.equal(measurementCount, 3);
  assert.deepEqual(reportedHeights, [330, 350]);
});

test("popover activation clears WebKit auto-focus without removing keyboard focus styling", () => {
  const { api, context } = loadApp();

  api.clearPopoverActivationFocus();

  assert.equal(context.document.documentElement.classList.contains("suppress-brand-focus-ring"), false);
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  assert.ok(styles.includes(':root:not(.suppress-brand-focus-ring) .brand:focus-visible'));
  assert.ok(styles.includes(':root.suppress-brand-focus-ring .brand'));
});

test("plan short auto preview uses the most constrained visible quota", () => {
  const { api } = loadApp();
  api.state.snapshot = {
    plans: [{
      provider: "codex",
      status: "supported",
      quotas: [
        { key: "five_hour", used_percent: 84, remaining_percent: 16 },
        { key: "seven_day", used_percent: 80, remaining_percent: 20 },
      ],
    }],
  };
  const settings = {
    title_mode: "plan",
    width_mode: "short",
    plan_value_semantics: "used",
    plan_short_selection: { provider: "codex", quota: "auto" },
  };
  assert.equal(JSON.stringify(api.statusPlanPreviewSelections(settings)), JSON.stringify([
    { provider: "codex", quota: "five_hour" },
  ]));
  assert.equal(api.statusPreviewText(settings), "84%");

  api.state.snapshot.plans[0].quotas = [
    { key: "five_hour", remaining_percent: 9 },
    { key: "seven_day", remaining_percent: 12 },
  ];
  assert.equal(JSON.stringify(api.statusPlanPreviewSelections(settings)), JSON.stringify([
    { provider: "codex", quota: "five_hour" },
  ]));
  assert.equal(api.statusPreviewText(settings), "91%");
});

test("Antigravity's grouped quotas work with weekly and saved model selections", () => {
  const { api } = loadApp();
  api.state.snapshot = {
    plans: [{
      provider: "antigravity",
      status: "supported",
      quotas: [
        { key: "gemini-weekly", label: "Gemini 7d", used_percent: 58, remaining_percent: 42 },
        { key: "3p-5h", label: "Claude + GPT 5h", used_percent: 80, remaining_percent: 20 },
      ],
    }],
  };
  const settings = {
    title_mode: "plan",
    width_mode: "short",
    visible_providers: ["antigravity"],
    plan_short_selection: { provider: "auto", quota: "seven_day" },
  };
  assert.equal(api.statusPreviewText(settings), "42%");
  settings.plan_short_selection = { provider: "antigravity", quota: "gemini_pro" };
  assert.equal(api.statusPreviewText(settings), "42%");
  settings.plan_short_selection = { provider: "antigravity", quota: "3p-5h" };
  assert.equal(api.statusPreviewText(settings), "20%");
});

test("live TPM and TPS status modes provide compact and exact previews", () => {
  const { api } = loadApp();
  assert.equal(api.STATUS_BAR_MODES.some((mode) => mode.value === "combined"), true);
  assert.equal(api.STATUS_BAR_MODES.some((mode) => mode.value === "tpm"), true);
  assert.equal(api.STATUS_BAR_MODES.some((mode) => mode.value === "tps"), true);
  assert.equal(api.formatLiveTPMPreview(12_345, "short"), "12.3K TPM");
  assert.equal(api.formatLiveTPMPreview(12_345, "long"), "12,345 TPM");
  assert.equal(api.statusPreviewText({ title_mode: "tpm", width_mode: "short" }), "12.3K TPM");
  assert.equal(api.statusPreviewText({ title_mode: "tpm", width_mode: "long" }), "12,345 TPM");
  assert.equal(api.formatLiveTPSPreview(12_345.6, "short"), "12.3K TPS");
  assert.equal(api.formatLiveTPSPreview(12_345.6, "long"), "12,346 TPS");
  assert.equal(api.statusPreviewText({ title_mode: "tps", width_mode: "short" }), "123 TPS");
  assert.equal(api.statusPreviewText({ title_mode: "tps", width_mode: "long" }), "123 TPS");
});

test("combined status mode previews token usage and subscription quota together", () => {
  const { api } = loadApp();
  api.state.snapshot = {
    tokens: { today: { display: "16.7M" } },
    plans: [{
      provider: "codex",
      status: "supported",
      quotas: [
        { key: "seven_day", used_percent: 80, remaining_percent: 20 },
        { key: "five_hour", used_percent: 35, remaining_percent: 65 },
      ],
    }],
  };
  const settings = {
    title_mode: "combined",
    width_mode: "long",
    token_long_metrics: ["today_tokens"],
    plan_value_semantics: "remaining",
    plan_long_selections: [
      { provider: "codex", quota: "seven_day" },
      { provider: "codex", quota: "five_hour" },
    ],
  };
  assert.equal(JSON.stringify(api.statusPlanPreviewSelections(settings)), JSON.stringify([
    { provider: "codex", quota: "seven_day" },
  ]));
  assert.equal(api.statusPreviewText(settings), "1D 16.7M·7d 20%");
});

test("combined status mode hides the ineffective width selector", () => {
  const { api, context } = loadApp();
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? drawer : new FakeElement();
  api.renderSettingsDrawer({
    title_mode: "combined",
    width_mode: "long",
    token_long_metrics: ["today_tokens"],
    plan_long_selections: [{ provider: "codex", quota: "seven_day" }],
    provider_order: ["codex"],
    visible_providers: ["codex"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
  });
  assert.equal(findByDataset(drawer, "segmented", "width-mode"), null);
});

test("Claude and Codex static quota choices allow 5h and hide code review", () => {
  const { api } = loadApp();
  for (const provider of ["claude_code", "codex"]) {
    const values = api.PLAN_QUOTAS_BY_PROVIDER[provider].map((quota) => quota.value);
    assert.equal(values.includes("five_hour"), true, provider);
    assert.equal(values.includes("seven_day"), true, provider);
    assert.equal(values.includes("code_review"), false, provider);
  }
  assert.equal(api.PLAN_QUOTAS_BY_PROVIDER.antigravity.some((quota) => quota.value === "combined"), true);
});

test("Codex quota settings keep 5h selectable while cards follow snapshot quotas", () => {
  const { api, context } = loadApp();
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? drawer : new FakeElement();
  const settings = {
    title_mode: "plan",
    width_mode: "long",
    plan_long_selections: [],
    provider_order: ["codex"],
    visible_providers: ["codex"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
  };
  api.state.snapshot = {
    plans: [{
      provider: "codex",
      display_name: "Codex",
      status: "supported",
      quotas: [
        { key: "five_hour", label: "5h", used_percent: 50 },
        { key: "seven_day", label: "Weekly", used_percent: 30 },
        { key: "code_review", label: "Review", used_percent: 99 },
      ],
    }],
  };
  api.renderSettingsDrawer(settings);
  let text = collectText(drawer);
  assert.ok(text.includes("Codex · 5h"), text);
  assert.ok(text.includes("Codex · 7d"), text);
  assert.equal(text.includes("Code Review"), false, text);

  drawer.children = [];
  api.state.snapshot.plans[0].quotas = [{ key: "seven_day", label: "Weekly", used_percent: 30 }];
  api.renderSettingsDrawer(settings);
  text = collectText(drawer);
  assert.ok(text.includes("Codex · 5h"), text);
  assert.ok(text.includes("Codex · 7d"), text);
  const card = api.renderProviderCard(api.state.snapshot.plans[0], Date.parse("2026-06-01T12:00:00Z"), false);
  assert.equal(findByClass(card, "quota-slot-weekly") !== null, true);
  assert.equal(findByClass(card, "quota-slot-five-hour") !== null, false);
  assert.equal(collectText(card).includes("5h"), false);
});

test("Codex dual-window snapshot renders and previews explicit five-hour quota", () => {
  const { api } = loadApp();
  api.state.settings = { plan_value_semantics: "used" };
  api.state.snapshot = {
    plans: [{
      provider: "codex",
      display_name: "Codex",
      status: "supported",
      quotas: [
        { key: "five_hour", used_percent: 56, remaining_percent: 44 },
        { key: "seven_day", used_percent: 31, remaining_percent: 69 },
      ],
    }],
  };
  const settings = {
    title_mode: "plan",
    width_mode: "short",
    plan_value_semantics: "used",
    plan_short_selection: { provider: "codex", quota: "five_hour" },
  };
  const card = api.renderProviderCard(api.state.snapshot.plans[0], Date.parse("2026-06-01T12:00:00Z"), false);
  const text = collectText(card);
  assert.equal(findByClass(card, "quota-slot-five-hour") !== null, true);
  assert.equal(findByClass(card, "quota-slot-weekly") !== null, true);
  assert.ok(text.includes("56%"), text);
  assert.ok(text.includes("31%"), text);
  assert.equal(api.statusPreviewText(settings), "56%");
});

test("alert thresholds and source age use provider settings", () => {
  const { api } = loadApp();
  const settings = { warning_percent: 60, critical_percent: 85 };
  assert.equal(api.severityFromUsedPercent(59, settings), "healthy");
  assert.equal(api.severityFromUsedPercent(60, settings), "warning");
  assert.equal(api.severityFromUsedPercent(85, settings), "danger");
  const agg = api.aggregateStatus([
    { status: "supported", quotas: [{ used_percent: 62 }, { used_percent: 91 }] },
  ], settings);
  assert.equal(agg.warnings, 1);
  assert.equal(agg.critical, 1);
  assert.equal(api.sourceAgeSeconds({ age_seconds: 123 }, Date.now()), 123);
  const now = Date.parse("2026-06-01T12:00:00Z");
  assert.equal(api.sourceAgeSeconds({
    age_seconds: 123,
    fetched_at: "2026-06-01T11:55:00Z",
  }, now), 300);
});

test("default header subtitle uses analytics while legacy keeps signature data", () => {
  const { api } = loadApp();
  api.state.settings = { visual_theme: "default", visual_design: "default" };
  assert.equal(api.headerSubtitleText({
    analytics: { periods: { day: { stats: {
      sessions: 185,
      session_display: "185",
      messages: 26600,
      message_display: "26.6k",
    } } } },
    activity: { sessions: 1, sessions_display: "1", messages: 2, messages_display: "2" },
    tokens: { today: { display: "99.0B" } },
  }, { active: 1 }), "185 chats · 26.6k msgs");

  assert.equal(api.headerSubtitleText({
    analytics: { periods: { week: { stats: { tokens: 2400000, token_display: "2.4M" } } } },
    tokens: { today: { display: "99.0B" } },
  }, { active: 1 }), "2.4M tokens");

  assert.equal(api.headerSubtitleText({}, { active: 1 }), "1 plan");

  api.state.settings = { visual_theme: "default", visual_design: "legacy" };
  assert.equal(api.headerSubtitleText({
    activity: { sessions: 3, sessions_display: "3" },
    tokens: { today: { display: "9.9M" } },
  }, { active: 1 }), "3 chats");
});

test("reset countdown normalizes rounded minute overflow", () => {
  const { api } = loadApp();
  const now = Date.parse("2026-06-01T12:00:00Z");
  const after = (seconds) => new Date(now + seconds * 1000).toISOString();

  assert.equal(api.formatRelativeReset(after(5 * 3600), now), "5h");
  assert.equal(api.formatRelativeReset(after(5 * 3600 - 60), now), "4h 59m");
  assert.equal(api.formatRelativeReset(after(5 * 3600 - 1), now), "5h");

  const nearOneHour = api.formatRelativeReset(after(3600 - 1), now);
  const nearTwoHours = api.formatRelativeReset(after(2 * 3600 - 1), now);
  assert.equal(nearOneHour, "1h");
  assert.equal(nearTwoHours, "2h");
  assert.equal(nearOneHour.includes("60m"), false);
  assert.equal(nearTwoHours.includes("60m"), false);
});

test("compact provider quota rows show reset countdowns beside each meter", () => {
  const { api } = loadApp();
  api.state.settings = { plan_value_semantics: "remaining", visual_design: "default" };
  const now = Date.parse("2026-06-01T12:00:00Z");
  const card = api.renderProviderCard({
    provider: "claude_code",
    display_name: "Claude Code",
    status: "supported",
    quotas: [
      {
        key: "five_hour",
        label: "5h",
        used_percent: 20,
        remaining_percent: 80,
        resets_at: new Date(now + (4 * 3600 + 46 * 60) * 1000).toISOString(),
      },
      {
        key: "seven_day",
        label: "7d",
        used_percent: 69,
        remaining_percent: 31,
        resets_at: new Date(now + 5 * 86400 * 1000).toISOString(),
      },
    ],
  }, now, false);

  const ages = collectByClass(card, "tokenscope-quota-age");
  assert.deepEqual(ages.map((node) => collectText(node)), ["5d", "4h 46m"]);
  assert.deepEqual(collectByClass(card, "tokenscope-quota-label").map(collectText), ["7d", "5h"]);
  assert.equal(findByClass(card, "quota-more"), null);
  assert.equal(ages.every((node) => findByClass(node, "meter-clock") !== null), true);

  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  const compactRule = styles.match(/\.provider-quotas--tokenscope \.tokenscope-quota-age\s*\{([^}]*)\}/)?.[1] || "";
  assert.ok(compactRule.includes("display: inline-flex"), compactRule);
  assert.equal(compactRule.includes("display: none"), false, compactRule);
});

test("provider card keeps source text in the header only", () => {
  const { api } = loadApp();
  api.state.settings = { plan_value_semantics: "used" };
  const now = Date.parse("2026-06-01T12:00:00Z");
  const card = api.renderProviderCard({
    provider: "codex",
    display_name: "Codex",
    status: "supported",
    source: "chatgpt.com/api/accounts",
    source_state: "confirmed",
    fetched_at: "2026-06-01T11:55:00Z",
    quotas: [{
      key: "five_hour",
      label: "5h",
      used_percent: 72,
      remaining_percent: 28,
      fetched_at: "2026-06-01T11:55:00Z",
      source_state: "confirmed",
      source: "chatgpt.com/api/accounts",
    }, {
      key: "seven_day",
      label: "7d",
      used_percent: 48,
      remaining_percent: 52,
      source_state: "confirmed",
      source: "chatgpt.com/api/accounts",
    }],
  }, now, true);
  assert.equal(card.dataset.providerCard, "codex");
  assert.equal(card.dataset.providerId, "codex");
  const text = collectText(card);
  assert.ok(text.includes("Codex"), text);
  assert.ok(text.includes("72%"), text);
  assert.ok(text.includes("48%"), text);
  assert.equal((text.match(/via ChatGPT/g) || []).length, 0, text);
  assert.equal(text.includes("confirmed"), false, text);
  assert.equal(text.includes("5m ago"), false, text);
  assert.equal(text.includes("stale"), false, text);
  assert.equal(findByClass(card, "is-stale") !== null, false);
});

test("provider card keeps token and cost summaries out of quota rows", () => {
  const { api } = loadApp();
  const now = Date.parse("2026-06-01T12:00:00Z");
  const plan = {
    provider: "codex",
    display_name: "Codex",
    status: "supported",
    plan: "Pro",
    today_tokens: {
      tokens: 1230000,
      display: "1.2M",
      cost_display: "$1.23",
    },
    quotas: [{
      key: "seven_day",
      label: "7d",
      used_percent: 48,
      remaining_percent: 52,
    }],
  };

  api.state.settings = { plan_value_semantics: "used", visual_design: "default" };
  const card = api.renderProviderCard(plan, now, false);
  const text = collectText(card);
  assert.ok(text.includes("Pro"), text);
  assert.equal(findByClass(card, "provider-today-tokens"), null);
  assert.equal(text.includes("1.2M"), false, text);
  assert.equal(text.includes("$1.23"), false, text);
  assert.equal(findByClass(card, "provider-quotas--tokenscope") !== null, true);

  api.state.settings = { plan_value_semantics: "used", visual_design: "legacy" };
  const legacy = api.renderProviderCard(plan, now, false);
  const legacyText = collectText(legacy);
  assert.equal(findByClass(legacy, "provider-today-tokens"), null);
  assert.equal(legacyText.includes("1.2M"), false, legacyText);
  assert.equal(legacyText.includes("$1.23"), false, legacyText);
  assert.equal(findByClass(legacy, "quota-meter") !== null, true);
});

test("default provider card hides usage-like plan metadata", () => {
  const { api } = loadApp();
  const now = Date.parse("2026-06-01T12:00:00Z");
  const plan = {
    provider: "codex",
    display_name: "Codex",
    status: "supported",
    plan: "12.2B · $7954.00",
    quotas: [{
      key: "seven_day",
      label: "7d",
      used_percent: 48,
      remaining_percent: 52,
    }],
  };

  api.state.settings = { plan_value_semantics: "used", visual_design: "default" };
  const card = api.renderProviderCard(plan, now, false);
  const text = collectText(card);
  assert.ok(text.includes("Codex"), text);
  assert.ok(text.includes("7d"), text);
  assert.ok(text.includes("48%"), text);
  assert.equal(findByClass(card, "provider-inline-meta"), null);
  assert.equal(text.includes("12.2B"), false, text);
  assert.equal(text.includes("$7954"), false, text);
  assert.equal(findByClass(card, "provider-quotas--tokenscope") !== null, true);

  api.state.settings = { plan_value_semantics: "used", visual_design: "legacy" };
  const legacy = api.renderProviderCard(plan, now, false);
  const legacyText = collectText(legacy);
  assert.ok(legacyText.includes("12.2B"), legacyText);
  assert.ok(legacyText.includes("$7954.00"), legacyText);
  assert.equal(findByClass(legacy, "provider-meta") !== null, true);
  assert.equal(findByClass(legacy, "quota-meter") !== null, true);
});

test("default provider card keeps real plan suffix when stripping mixed usage metadata", () => {
  const { api } = loadApp();
  const now = Date.parse("2026-06-01T12:00:00Z");
  api.state.settings = { plan_value_semantics: "used", visual_design: "default" };
  const card = api.renderProviderCard({
    provider: "codex",
    display_name: "Codex",
    status: "supported",
    plan: "12.2B · $7954.40 · pro",
    quotas: [{
      key: "seven_day",
      label: "7d",
      used_percent: 6,
      remaining_percent: 94,
    }],
  }, now, false);
  const text = collectText(card);
  assert.ok(text.includes("Pro"), text);
  assert.equal(text.includes("12.2B"), false, text);
  assert.equal(text.includes("$7954.40"), false, text);
});

test("provider list omits aggregate other tools from quota rows", () => {
  const { api, context } = loadApp();
  const region = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="providers"]' ? region : new FakeElement();
  api.state.settings = {
    plan_value_semantics: "used",
    visible_providers: ["claude_code_api"],
    provider_order: ["claude_code_api"],
  };

  api.renderProviders([{
    provider: "claude_code_api",
    display_name: "Claude Code (API)",
    status: "unsupported_api_key",
    today_tokens: { tokens: 3000000, display: "3.0M", cost_display: "$3.00" },
    quotas: [],
  }], Date.parse("2026-06-01T12:00:00Z"), false, {
    tokens: 200000,
    display: "200k",
    cost_display: "$0.20",
  });

  const text = collectText(region);
  assert.equal(region.classList.contains("hidden"), false);
  assert.equal(findByClass(region, "provider-section-head") !== null, true);
  assert.equal(findByClass(region, "provider-other-tools") !== null, false);
  assert.ok(text.includes("Claude Code (API)"), text);
  assert.equal(text.includes("3.0M"), false, text);
  assert.equal(text.includes("Other tools"), false, text);
  assert.equal(text.includes("200k"), false, text);
  assert.equal(findByClass(region, "quota-card"), null);
});

test("codex provider card hides cached code review quota", () => {
  const { api } = loadApp();
  api.state.settings = { plan_value_semantics: "remaining" };
  const now = Date.parse("2026-06-01T12:00:00Z");
  const plan = {
    provider: "codex",
    display_name: "Codex",
    status: "supported",
    quotas: [
      { key: "five_hour", label: "5h", used_percent: 72, remaining_percent: 28 },
      { key: "weekly", label: "Weekly", used_percent: 48, remaining_percent: 52 },
      { key: "code_review", label: "Review", used_percent: 99, remaining_percent: 1 },
    ],
  };
  assert.equal(JSON.stringify(api.displayQuotasForPlan(plan).map((q) => q.key)), JSON.stringify(["five_hour", "seven_day"]));
  assert.equal(JSON.stringify(api.displayQuotasForPlan(plan).map((q) => q.label)), JSON.stringify(["5h", "7d"]));
  const card = api.renderProviderCard(plan, now, false);
  const text = collectText(card);
  assert.equal(api.quotaMetricDisplay(plan.quotas[0]), "28%");
  assert.ok(text.includes("28%"), text);
  assert.ok(text.includes("52%"), text);
  assert.ok(text.includes("7d"), text);
  assert.equal(findByClass(card, "provider-quotas--tokenscope") !== null, true);
  assert.equal(findByClass(card, "tokenscope-quota-row") !== null, true);
  assert.equal(findByClass(card, "quota-meter"), null);
  assert.equal(text.includes("99%"), false, text);
  assert.equal(text.includes("Review"), false, text);
});

test("provider quota bars follow used and remaining semantics", () => {
  const { api, context } = loadApp();
  const now = Date.parse("2026-06-01T12:00:00Z");
  const plan = {
    provider: "codex",
    display_name: "Codex",
    status: "supported",
    quotas: [
      { key: "five_hour", used_percent: 72, remaining_percent: 28 },
      { key: "seven_day", used_percent: 48, remaining_percent: 52 },
    ],
  };

  api.state.settings = { plan_value_semantics: "remaining" };
  const remainingText = collectText(api.renderProviderCard(plan, now, false));
  assert.ok(remainingText.includes("28%"), remainingText);
  assert.ok(remainingText.includes("52%"), remainingText);
  assert.equal(api.quotaSemanticsLabel(), "REMAINING");

  api.state.settings = { plan_value_semantics: "used" };
  const usedText = collectText(api.renderProviderCard(plan, now, false));
  assert.ok(usedText.includes("72%"), usedText);
  assert.ok(usedText.includes("48%"), usedText);
  assert.equal(api.quotaSemanticsLabel(), "USED");

  const region = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="providers"]' ? region : new FakeElement();
  api.renderProviders([plan], now, false);
  const mode = findByClass(region, "provider-quota-mode");
  assert.ok(mode, collectText(region));
  assert.equal(collectText(mode), "USED");
  assert.equal(findByClass(region, "provider-section-head") !== null, true);
  assert.equal(findByClass(region, "provider-quotas--tokenscope") !== null, true);
  assert.equal(findByClass(region, "tokenscope-quota-row") !== null, true);
  assert.equal(findByClass(region, "quota-meter"), null);
  assert.equal(findByClass(region, "quota-slot-five-hour") !== null, true);
  assert.equal(findByClass(region, "quota-slot-weekly") !== null, true);

  api.state.settings = { plan_value_semantics: "remaining", visual_theme: "legacy" };
  const legacyRemaining = collectText(api.renderProviderCard(plan, now, false));
  assert.ok(legacyRemaining.includes("REMAINING"), legacyRemaining);
  assert.ok(legacyRemaining.includes("28%"), legacyRemaining);
  assert.ok(legacyRemaining.includes("52%"), legacyRemaining);
  assert.equal(legacyRemaining.includes("72%"), false, legacyRemaining);

  api.state.settings = { plan_value_semantics: "used", visual_theme: "legacy" };
  const legacyUsedCard = api.renderProviderCard(plan, now, false);
  const legacyUsed = collectText(legacyUsedCard);
  assert.ok(legacyUsed.includes("USED"), legacyUsed);
  assert.ok(legacyUsed.includes("72%"), legacyUsed);
  assert.ok(legacyUsed.includes("48%"), legacyUsed);
  assert.equal(findByClass(legacyUsedCard, "quota-meter") !== null, true);
});

test("provider quota bars keep snapshot five-hour and weekly slots", () => {
  const { api } = loadApp();
  api.state.settings = { plan_value_semantics: "used" };
  const now = Date.parse("2026-06-01T12:00:00Z");
  const codexWeeklyOnly = api.renderProviderCard({
    provider: "codex",
    display_name: "Codex",
    status: "supported",
    quotas: [{ key: "weekly", used_percent: 43, remaining_percent: 57 }],
  }, now, false);
  assert.equal(findByClass(codexWeeklyOnly, "quota-slot-weekly") !== null, true);
  assert.equal(findByClass(codexWeeklyOnly, "quota-slot-five-hour") !== null, false);
  assert.equal(collectText(codexWeeklyOnly).includes("5h"), false);

  const claudeBoth = api.renderProviderCard({
    provider: "claude_code",
    display_name: "Claude Code",
    status: "supported",
    quotas: [
      { key: "usage_5hour", used_percent: 11, remaining_percent: 89 },
      { key: "tmux_usage_weekly", used_percent: 22, remaining_percent: 78 },
      { key: "code_review", label: "Review", used_percent: 99, remaining_percent: 1 },
    ],
  }, now, false);
  const claudeText = collectText(claudeBoth);
  assert.equal(findByClass(claudeBoth, "quota-slot-five-hour") !== null, true);
  assert.equal(findByClass(claudeBoth, "quota-slot-weekly") !== null, true);
  assert.equal(findByClass(claudeBoth, "quota-slot-extra") !== null, false);
  assert.equal(claudeText.includes("Review"), false);
  assert.equal(claudeText.includes("99%"), false);
});

test("compact provider quota rows preserve long non-Claude labels in title", () => {
  const { api } = loadApp();
  api.state.settings = { plan_value_semantics: "used" };
  const card = api.renderProviderCard({
    provider: "cursor",
    display_name: "Cursor",
    status: "supported",
    quotas: [
      { key: "cursor_auto_composer", label: "Auto + Composer", used_percent: 65, remaining_percent: 35 },
      { key: "cursor_api_usage", label: "API Usage", used_percent: 12, remaining_percent: 88 },
    ],
  }, Date.parse("2026-06-01T12:00:00Z"), false);

  const labels = collectByClass(card, "tokenscope-quota-label");
  assert.deepEqual(labels.map((node) => collectText(node)), ["Auto + Composer", "API Usage"]);
  assert.deepEqual(labels.map((node) => node.attributes.get("title")), ["Auto + Composer", "API Usage"]);
  assert.equal(findByClass(card, "provider-quotas--tokenscope") !== null, true);
});

test("legacy top model display prefers Claude model family name", () => {
  const { api } = loadApp();
  assert.equal(api.compactLegacyTopModelName("claude-sonnet-4-20250514", "Claude Sonnet 4"), "Sonnet 4");
  assert.equal(api.compactLegacyTopModelName("claude-opus-4-1", "Claude Opus 4.1"), "Opus 4.1");
});

test("provider meter staleness prefers provider timing over snapshot age", () => {
  const { api } = loadApp();
  const now = Date.parse("2026-06-01T12:00:00Z");
  assert.equal(api.quotaMeterIsStale(
    { used_percent: 40, fetched_at: "2026-06-01T11:59:00Z" },
    { fetched_at: "2026-06-01T11:59:00Z" },
    true,
    now,
  ), false);
  assert.equal(api.quotaMeterIsStale(
    { used_percent: 40 },
    {},
    true,
    now,
  ), true);
  assert.equal(api.quotaMeterIsStale(
    { used_percent: 40, fetched_at: "2026-06-01T11:50:00Z" },
    {},
    false,
    now,
  ), true);
});

test("icon animation curve normalization keeps five safe monotonic points", () => {
  const { api } = loadApp();
  const curve = api.normalizeIconAnimationCurve([
    { tpm: -100, fps: 0.2 },
    { tpm: 10, fps: 8.2 },
    { tpm: 20, fps: 4 },
    { tpm: 20_000_000, fps: 99 },
    { tpm: 30_000_000, fps: 2 },
  ]);
  assert.equal(curve.length, 5);
  assert.equal(curve[0].tpm, 50);
  assert.equal(curve[4].tpm, 10_000_000);
  for (let index = 1; index < curve.length; index += 1) {
    assert.ok(curve[index].tpm - curve[index - 1].tpm >= 100, JSON.stringify(curve));
    assert.ok(curve[index].fps >= curve[index - 1].fps, JSON.stringify(curve));
  }
  assert.ok(curve.every((point) => point.fps >= 1.5 && point.fps <= 24), JSON.stringify(curve));
  assert.equal(api.normalizeIconAnimationCurve([]).length, 5);
});

test("icon animation curve point dragging locks endpoints and neighbors", () => {
  const { api } = loadApp();
  const defaults = api.defaultIconAnimationCurve();
  assert.deepEqual(Array.from(defaults, (point) => ({ tpm: point.tpm, fps: point.fps })), [
    { tpm: 50, fps: 1.5 },
    { tpm: 1_057, fps: 5.22 },
    { tpm: 22_361, fps: 9.99 },
    { tpm: 472_871, fps: 16.13 },
    { tpm: 10_000_000, fps: 24 },
  ]);
  const middle = api.iconAnimationCurvePointDraft(defaults, 2, 9_999_999, 99);
  assert.ok(middle[2].tpm <= middle[3].tpm - 100, JSON.stringify(middle));
  assert.equal(middle[2].fps, middle[3].fps);
  const first = api.iconAnimationCurvePointDraft(defaults, 0, 3_000_000, 0);
  assert.equal(first[0].tpm, 50);
  assert.equal(first[0].fps, 1.5);
  const last = api.iconAnimationCurvePointDraft(defaults, 4, 1000, 99);
  assert.equal(last[4].tpm, 10_000_000);
  assert.equal(last[4].fps, 24);
});

test("icon animation editor maps TPM logarithmically and formats large ticks", () => {
  const { api } = loadApp();
  assert.equal(api.iconAnimationTPMToRatio(50), 0);
  assert.equal(api.iconAnimationTPMToRatio(10_000_000), 1);
  const midpointTPM = api.iconAnimationRatioToTPM(0.5);
  assert.ok(Math.abs(api.iconAnimationTPMToRatio(midpointTPM) - 0.5) < 1e-9);
  assert.ok(midpointTPM > 22_000 && midpointTPM < 23_000, midpointTPM);
  assert.equal(api.formatIconAnimationTPM(50), "50");
  assert.equal(api.formatIconAnimationTPM(100_000), "100K");
  assert.equal(api.formatIconAnimationTPM(3_000_000), "3M");
  assert.equal(api.formatIconAnimationTPM(10_000_000), "10M");
});

test("status icon motion is a primary switch while integration editors stay collapsed", () => {
  const enabledApp = loadApp();
  const enabledDrawer = new FakeElement("section");
  enabledApp.context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? enabledDrawer : new FakeElement();
  const settings = {
    theme: "dark",
    visual_theme: "default",
    language: "en",
    title_mode: "token",
    width_mode: "short",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens"],
    provider_order: ["claude_code", "codex", "antigravity"],
    visible_providers: ["claude_code", "codex", "antigravity"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
    status_icon_animation_enabled: true,
    status_icon_animation_curve: enabledApp.api.defaultIconAnimationCurve(),
  };
  enabledApp.api.renderSettingsDrawer(settings);
  const integrations = findByDataset(enabledDrawer, "settingsDisclosure", "integrations");
  assert.ok(integrations);
  assert.equal(integrations.hasAttribute("open"), false);
  const toggle = findByDataset(enabledDrawer, "setting", "status_icon_animation_enabled");
  assert.ok(toggle);
  assert.equal(findByDataset(integrations, "setting", "status_icon_animation_enabled"), null);
  assert.equal(findByDataset(findByClass(enabledDrawer, "appearance-settings-card"), "setting", "status_icon_animation_enabled"), toggle);
  assert.equal(toggle.hasAttribute("checked"), true);
  const curveDisclosure = findByDataset(integrations, "settingsSubDisclosure", "icon-motion-curve");
  const colorDisclosure = findByDataset(integrations, "settingsSubDisclosure", "icon-color-scale");
  assert.ok(curveDisclosure);
  assert.ok(colorDisclosure);
  assert.equal(curveDisclosure.hasAttribute("open"), false);
  assert.equal(colorDisclosure.hasAttribute("open"), false);
  assert.ok(findByDataset(enabledDrawer, "region", "icon-animation-curve"));
  assert.equal(findAllByDataset(enabledDrawer, "curvePointIndex").length, 5);
  assert.ok(findByDataset(enabledDrawer, "action", "preview-icon-animation"));
  assert.ok(collectText(enabledDrawer).includes("TPM → FPS curve"));
  assert.ok(collectText(enabledDrawer).includes("Adjust five points."));

  const disabledApp = loadApp();
  const disabledDrawer = new FakeElement("section");
  disabledApp.context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? disabledDrawer : new FakeElement();
  disabledApp.api.renderSettingsDrawer({ ...settings, status_icon_animation_enabled: false });
  assert.ok(findByDataset(disabledDrawer, "setting", "status_icon_animation_enabled"));
  assert.ok(findByDataset(disabledDrawer, "region", "icon-animation-curve"));
});

test("icon animation preview toggles a temporary native sweep", async () => {
  const { api, context, timers } = loadApp();
  const calls = [];
  context.fetch = async (url, options = {}) => {
    calls.push({ url, options });
    const active = options.method === "POST";
    return {
      ok: true,
      status: 200,
      json: async () => ({ active, duration_ms: active ? 12_000 : 0 }),
    };
  };

  assert.equal(await api.setIconAnimationPreview(true), true);
  assert.equal(calls[0].url, "./api/icon-animation-preview");
  assert.equal(calls[0].options.method, "POST");
  assert.equal(calls[0].options.credentials, "same-origin");
  assert.equal(api.state.iconAnimationPreviewActive, true);
  assert.ok(timers.some((timer) => timer.delay === 12_000));

  assert.equal(await api.setIconAnimationPreview(false), true);
  assert.equal(calls[1].options.method, "DELETE");
  assert.equal(api.state.iconAnimationPreviewActive, false);
});

test("usage split renders cached and new tokens", () => {
  const { api } = loadApp();
  api.state.liveRate = { state: "zero", tps: 0 };
  const node = api.renderUsageSplit({
    tokens: 1000,
    cached_tokens: 250,
    cache_creation_tokens: 150,
    cache_total_display: "400",
    new_tokens: 600,
    new_display: "600",
    cache_percent: 40,
  });
  const text = collectText(node);
  assert.ok(text.includes("Cached 400"), text);
  assert.ok(text.includes("New 600"), text);
  assert.ok(text.includes("40% cached"), text);
  assert.equal(findByClass(node, "tokenscope-split-cache") !== null, true);
  assert.equal(findByClass(node, "tokenscope-split-new") !== null, true);
  const liveRate = findByDataset(node, "region", "live-rate");
  assert.equal(liveRate !== null, true);
  assert.equal(liveRate.classList.contains("is-visible"), false);
  assert.equal(liveRate.attributes.get("aria-hidden"), "true");
  assert.ok(findByClass(node, "tokenscope-split-cache").attributes.get("style").includes("--ts-fill-delay: 70ms"));
});

test("usage split preserves extreme cached and new width percentages", () => {
  const { api } = loadApp();
  const node = api.renderUsageSplit({
    tokens: 1000,
    cached_tokens: 999,
    new_tokens: 1,
  });
  const cacheStyle = findByClass(node, "tokenscope-split-cache").attributes.get("style");
  const newStyle = findByClass(node, "tokenscope-split-new").attributes.get("style");
  assert.ok(cacheStyle.includes("width: 99.9%"), cacheStyle);
  const newWidth = Number((newStyle.match(/width: ([0-9.]+)%/) || [])[1]);
  assert.ok(newWidth > 0.099 && newWidth < 0.101, newStyle);
});

test("usage split renders an empty track when usage is zero", () => {
  const { api } = loadApp();
  const node = api.renderUsageSplit({ tokens: 0, cached_tokens: 0, new_tokens: 0 });
  assert.equal(findByClass(node, "tokenscope-split-cache"), null);
  assert.equal(findByClass(node, "tokenscope-split-new"), null);
});

test("usage split segment CSS does not force a minimum width", () => {
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  const block = styles.match(/\.tokenscope-split-track span\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(block.includes("display: block"), block);
  assert.equal(/min-width\s*:/.test(block), false, block);
});

test("tokenscope large-data CSS reserves sparkline and wraps long unpriced model ids", () => {
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  const sparkBlock = styles.match(/\.tokenscope-spark-svg\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(sparkBlock.includes("position: static"), sparkBlock);
  assert.ok(sparkBlock.includes("52px"), sparkBlock);
  const miniBodyBlock = styles.match(/\.tokenscope-mini-card-body\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(miniBodyBlock.includes("grid-template-columns: minmax(0, 1fr) 52px"), miniBodyBlock);
  const sparkLineBlock = styles.match(/\.tokenscope-spark-line\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(sparkLineBlock.includes("stroke-width: 1.6"), sparkLineBlock);
  const sparkAnimationBlock = styles.match(/:root:not\(\[data-visual-design="legacy"\]\) \.tokenscope-spark-line\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(sparkAnimationBlock.includes("stroke-dasharray: 1"), sparkAnimationBlock);
  assert.ok(sparkAnimationBlock.includes("stroke-dashoffset: 1"), sparkAnimationBlock);
  const sparkAreaAnimationBlock = styles.match(/:root:not\(\[data-visual-design="legacy"\]\) \.suppress-secondary-motion \.tokenscope-spark-area\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(sparkAreaAnimationBlock.includes("animation: none"), sparkAreaAnimationBlock);
  const sparkLineSuppressedBlock = styles.match(/:root:not\(\[data-visual-design="legacy"\]\) \.suppress-secondary-motion \.tokenscope-spark-line\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(sparkLineSuppressedBlock.includes("animation: none"), sparkLineSuppressedBlock);
  assert.ok(sparkLineSuppressedBlock.includes("stroke-dashoffset: 0"), sparkLineSuppressedBlock);
  const allDaysBlock = styles.match(/\.tokenscope-bars\.is-all-days\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(allDaysBlock.includes("--tokenscope-bar-gap: 2px"), allDaysBlock);
  const chartPlotBlock = styles.match(/\.tokenscope-bars-plot\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(chartPlotBlock.includes("height: 84px"), chartPlotBlock);
  assert.ok(chartPlotBlock.includes("position: relative"), chartPlotBlock);
  assert.equal(chartPlotBlock.includes("repeat-y"), false, chartPlotBlock);
  assert.equal(chartPlotBlock.includes("padding-top"), false, chartPlotBlock);
  const chartGridLineBlock = styles.match(/\.tokenscope-chart-grid span\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(chartGridLineBlock.includes("border-top: 1px solid var(--ts-grid)"), chartGridLineBlock);
  const chartSectionBlock = styles.match(/\.tokenscope-chart-section\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(chartSectionBlock.includes("border-top: 0"), chartSectionBlock);
  const chartLabelsBlock = Array.from(styles.matchAll(/\.tokenscope-bar-labels\s*\{[^}]*\}/g))
    .map((match) => match[0])
    .find((block) => block.includes("margin-top")) || "";
  assert.ok(chartLabelsBlock.includes("margin-top: 6px"), chartLabelsBlock);
  const unpricedBlock = styles.match(/\.tokenscope-unpriced-note span\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(unpricedBlock.includes("overflow-wrap: anywhere"), unpricedBlock);
});

test("live TPS polling updates only the legend with bounded retry", async () => {
  const { api, context, timers, cleared } = loadApp();
  const liveNode = new FakeElement("span");
  liveNode.dataset.region = "live-rate";
  context.document.querySelector = (selector) => selector === '[data-region="live-rate"]' ? liveNode : new FakeElement();
  vm.runInContext(`
    state.__tokensRenders = 0;
    state.__summaryRenders = 0;
    renderTokensStrip = () => { state.__tokensRenders += 1; };
    renderSummary = () => { state.__summaryRenders += 1; };
    state.__liveCalls = 0;
    fetchWithTimeout = async (url) => {
      state.__liveCalls += 1;
      state.__liveUrl = url;
      return { ok: true, json: async () => ({ state: "live", basis: "output", tps: 179804.24, window_seconds: 180, active_sessions: 2 }) };
    };
  `, context);

  api.state.popoverVisible = true;
  api.state.liveRateRequestSeq += 1;
  api.scheduleLiveRatePoll(0);
  assert.equal(last(timers).delay, 0);
  await last(timers).fn();
  assert.equal(api.state.__liveUrl, "./api/live-rate");
  assert.equal(api.state.__liveCalls, 1);
  assert.equal(liveNode.textContent, "TPS 179804");
  assert.equal(liveNode.classList.contains("is-visible"), true);
  assert.equal(liveNode.attributes.get("aria-hidden"), "false");
  assert.equal(liveNode.attributes.get("title"), "TPS 179804 · 3m · 2 sessions");
  assert.equal(liveNode.attributes.get("aria-label"), "TPS 179804 · 3m · 2 sessions");
  assert.equal(api.state.__tokensRenders, 0);
  assert.equal(api.state.__summaryRenders, 0);
  assert.equal(last(timers).delay, 1000);

  vm.runInContext(`
    fetchWithTimeout = async () => ({ ok: false, status: 503, json: async () => ({}) });
  `, context);
  await last(timers).fn();
  assert.equal(liveNode.textContent, "TPS —");
  assert.equal(liveNode.classList.contains("is-visible"), false);
  assert.equal(liveNode.attributes.get("aria-hidden"), "true");
  assert.equal(liveNode.attributes.has("title"), false);
  assert.equal(liveNode.attributes.has("aria-label"), false);
  assert.equal(last(timers).delay, 1000);

  const timerToClear = last(timers).id;
  api.stopLiveRatePolling();
  assert.ok(cleared.includes(timerToClear));
  assert.equal(api.state.liveRateTimer, null);
});

test("live TPS parser preserves zero and marks no_data or stale as dash", () => {
  const { api } = loadApp();
  assert.deepEqual(api.parseLiveRatePayload({ state: "zero", basis: "output", tps: 0 }).state, "zero");
  assert.equal(api.liveRatePresentation({ state: "zero", basis: "output", tps: 0 }).text, "TPS 0");
  assert.equal(api.liveRatePresentation({ state: "zero", basis: "output", tps: 0 }).visible, false);
  assert.equal(api.liveRatePresentation({ state: "live", basis: "output", tps: 3.456 }).text, "TPS 3.5");
  assert.equal(api.liveRatePresentation({ state: "live", basis: "output", tps: 3.456 }).visible, true);
  assert.equal(api.liveRatePresentation({ state: "live", basis: "output", tps: 3.456, window_seconds: 5, active_sessions: 2 }).title, "TPS 3.5 · 5s · 2 sessions");
  assert.equal(api.liveRatePresentation({ state: "live", basis: "output", tps: 3.456, window_seconds: 180, active_sessions: 2 }).title, "TPS 3.5 · 3m · 2 sessions");
  assert.equal(api.liveRatePresentation({ state: "live", basis: "output", tps: 3.456, window_seconds: 5, active_sessions: 2 }).title.includes("Recent output TPS"), false);
  assert.equal(api.liveRatePresentation({ state: "live", basis: "output", tps: 3.456, window_seconds: 5, active_sessions: 2 }).title.includes("over"), false);
  assert.equal(api.liveRatePresentation({ state: "live", basis: "output", tps: 179804.24 }).text, "TPS 179804");
  assert.equal(api.liveRatePresentation({ state: "live", basis: "output", tps: 999.9 }).text.includes("k"), false);
  assert.equal(api.liveRatePresentation({ state: "no_data", tps: 12 }).text, "TPS —");
  assert.equal(api.liveRatePresentation({ state: "no_data", tps: 12 }).visible, false);
  assert.equal(api.liveRatePresentation({ state: "stale", tpm: 120 }).text, "TPS —");
  assert.equal(api.parseLiveRatePayload({ state: "live", basis: "output", tpm: 120 }).tps, 2);
  assert.equal(api.parseLiveRatePayload({ state: "live", tps: 219300 }).state, "no_data");
  assert.equal(api.parseLiveRatePayload({ state: "live", basis: "total", tps: 219300 }).state, "no_data");
});

test("month mini bars render dense date ticks", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "month";
  const daily = Array.from({ length: 31 }, (_, index) => ({
    date: `2026-07-${String(index + 1).padStart(2, "0")}`,
    tokens: index % 6 === 0 ? 1000 * (index + 1) : 0,
    token_display: `${index + 1}K`,
  }));
  const node = api.renderMiniBars({ generated_at: "2026-07-14T12:00:00+08:00", analytics: { periods: { month: { daily } } } });
  assert.equal(findByClass(node, "is-month") !== null, true);
  assert.equal(collectByClass(node, "tokenscope-bar-column").length, 30);
  const labels = collectByClass(node, "tokenscope-bar-label").map((item) => collectText(item)).filter(Boolean);
  assert.equal(labels.length, 7);
  assert.ok(labels[0].includes("Jun"), labels.join(","));
  assert.ok(labels.some((label) => label.includes("Jul") && label.includes("1")), labels.join(","));
  assert.ok(labels[labels.length - 1].includes("Jul"), labels.join(","));
});

test("mini bars keep the plot and axis labels in separate aligned rows", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "day";
  const node = api.renderMiniBars({
    generated_at: "2026-07-16T14:00:00+08:00",
    analytics: { periods: { day: { daily: [
      { date: "2026-07-16T14:00:00+08:00", tokens: 1000, token_display: "1K" },
    ] } } },
  });
  const plot = findByClass(node, "tokenscope-bars-plot");
  const grid = findByClass(node, "tokenscope-chart-grid");
  const columnsRow = findByClass(node, "tokenscope-bars-columns");
  const labelsRow = findByClass(node, "tokenscope-bar-labels");
  const columns = collectByClass(node, "tokenscope-bar-column");
  const labels = collectByClass(node, "tokenscope-bar-label");
  assert.ok(plot, "expected an isolated chart plot");
  assert.ok(grid, "expected explicit TokenScope grid lines");
  assert.ok(columnsRow, "expected an isolated bar columns row");
  assert.ok(labelsRow, "expected an isolated axis-label row");
  assert.equal(columnsRow.children.length, columns.length);
  assert.equal(grid.children.length, 4);
  assert.deepEqual(
    grid.children.map((line) => line.attributes.get("style")),
    ["bottom: 20%", "bottom: 40%", "bottom: 60%", "bottom: 80%"],
  );
  assert.equal(labelsRow.children.length, labels.length);
  assert.equal(columns.some((column) => findByClass(column, "tokenscope-bar-label")), false);
});

test("mini bar tooltip anchors only real usage buckets", () => {
  const { api, context } = loadApp();
  api.state.dashboardPeriod = "week";
  const panel = new FakeElement("section");
  panel.className = "menubar-panel";
  panel.getBoundingClientRect = () => ({ left: 0, right: 372, top: 0, bottom: 600, width: 372, height: 600 });
  context.document.querySelector = (selector) => {
    if (selector === ".menubar-panel") return panel;
    if (selector === '[data-region="tokenscope-bar-tooltip"]') return null;
    return null;
  };
  const node = api.renderMiniBars({
    generated_at: "2026-07-08T12:00:00+08:00",
    analytics: { periods: { week: { daily: [
      { date: "2026-07-06", tokens: 3000, cache_tokens: 2000, output_tokens: 300, token_display: "3K" },
    ] } } },
  });
  const columns = collectByClass(node, "tokenscope-bar-column");
  const activeColumn = columns.find((column) => column.classList.contains("has-value"));
  assert.equal(activeColumn.dataset.bucketKey, "2026-07-06");
  assert.equal(columns.findIndex((column) => column === activeColumn), 4);
  assert.equal(columns[0].classList.contains("has-value"), false);
  assert.equal(activeColumn.attributes.get("tabindex"), "0");
  assert.equal(activeColumn.dataset.cached, "2K");
  assert.equal(activeColumn.dataset.new, "1K");
  activeColumn.closest = (selector) => selector === ".tokenscope-bars" ? node : null;

  api.showMiniBarTooltip(activeColumn);
  const tooltip = last(context.document.body.children);
  assert.equal(tooltip.dataset.region, "tokenscope-bar-tooltip");
  assert.equal(tooltip.classList.contains("hidden"), false);
  assert.ok(collectText(tooltip).includes("Cached 2K"), collectText(tooltip));
  assert.equal(node.classList.contains("is-hovering"), true);
  assert.equal(activeColumn.classList.contains("is-active"), true);
});

test("sparklines render static line and area for sparse inputs", () => {
  const { api } = loadApp();
  const node = api.renderSparkline([7], "requests");
  const path = findByClass(node, "tokenscope-spark-line");
  const area = findByClass(node, "tokenscope-spark-area");
  assert.ok(path, "sparkline path should render");
  assert.ok(area, "sparkline area should render");
  assert.equal(path.attributes.get("pathLength"), "1");
  assert.equal(String(path.attributes.get("d")).includes("NaN"), false);
});

test("micro stat trends use adaptive period buckets and stay non-flat with legacy aggregate points", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "day";
  const snapshot = {
    generated_at: "2026-07-15T12:00:00+08:00",
    analytics: {
      periods: {
        day: {
          range: "1D",
          stats: {
            messages: 5900000,
            message_display: "5.9M",
            sessions: 1100,
            session_display: "1.1K",
            cost_usd: 8131.99,
            cost_display: "$8,131.99",
          },
          daily: [
            { date: "2026-07-15", tokens: 8700000000, messages: null, cost_usd: 8131.99 },
          ],
        },
      },
    },
  };

  const trend = api.microStatTrendSeries(snapshot);
  assert.equal(trend.requests.length, 24);
  assert.equal(trend.cost.length, 24);
  assert.equal(trend.requestSource, "messages-estimated");
  assert.equal(trend.requestMetric, "messages");
  assert.ok(Math.abs(trend.requests.reduce((sum, value) => sum + value, 0) - 5900000) < 0.001);
  assert.equal(trend.requests.some((value) => value > 0), true);
  assert.equal(trend.requests.some((value) => value === 0), true);
  assert.equal(trend.cost.some((value) => value > 0), true);
  assert.equal(trend.cost.some((value) => value === 0), true);

  const node = api.renderMicroStats(snapshot);
  const cards = collectByClass(node, "tokenscope-mini-card");
  const requestSparkline = findByClass(cards[0], "tokenscope-spark-svg");
  const costSparkline = findByClass(cards[1], "tokenscope-spark-svg");
  assert.equal(requestSparkline.dataset.seriesSource, "messages-estimated");
  for (const sparkline of [requestSparkline, costSparkline]) {
    const d = findByClass(sparkline, "tokenscope-spark-line").attributes.get("d");
    const numbers = String(d).match(/-?\d+(?:\.\d+)?/g).map(Number);
    const yValues = numbers.filter((_, index) => index % 2 === 1);
    assert.ok(new Set(yValues).size > 1, `expected non-flat sparkline: ${d}`);
  }
});

test("micro stat request trend prefers exact messages over fallback activity", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "day";
  const trend = api.microStatTrendSeries({
    generated_at: "2026-07-15T12:00:00+08:00",
    analytics: { periods: { day: { daily: [
      { date: "2026-07-15T08:00:00+08:00", messages: 12, sessions: 3, tokens: 9000, cost_usd: 1.25 },
      { date: "2026-07-15T09:00:00+08:00", messages: 48, sessions: 4, tokens: 12000, cost_usd: 3.75 },
    ] } } },
  });
  assert.equal(trend.requestSource, "messages");
  assert.equal(trend.requestMetric, "messages");
  assert.equal(trend.requests.reduce((sum, value) => sum + value, 0), 60);
  assert.equal(trend.cost.reduce((sum, value) => sum + value, 0), 5);
});

test("micro stat request value and trend fall back to sessions together", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "day";
  const snapshot = {
    generated_at: "2026-07-15T12:00:00+08:00",
    analytics: { periods: { day: {
      stats: { messages: 0, sessions: 7, session_display: "7" },
      daily: [
        { date: "2026-07-15T08:00:00+08:00", sessions: 2, tokens: 9000 },
        { date: "2026-07-15T09:00:00+08:00", sessions: 5, tokens: 12000 },
      ],
    } } },
  };
  const trend = api.microStatTrendSeries(snapshot);
  assert.equal(trend.requestSource, "sessions");
  assert.equal(trend.requestMetric, "sessions");
  assert.equal(trend.requests.reduce((sum, value) => sum + value, 0), 7);
  const card = collectByClass(api.renderMicroStats(snapshot), "tokenscope-mini-card")[0];
  assert.equal(collectText(findByClass(card, "tokenscope-animated-number")), "7");
  assert.equal(findByClass(card, "tokenscope-spark-svg").dataset.seriesSource, "sessions");
});

test("mini cards reserve a sibling sparkline column and keep exact value titles", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "all";
  const node = api.renderMicroStats({
    analytics: {
      periods: {
        all: {
          range: "ALL",
          stats: {
            messages: 123456789,
            message_display: "123456789",
            sessions: 9,
            session_display: "9",
            cost_usd: 104817.57,
            cost_display: "$104817.57",
          },
          daily: [
            { date: "2026-07-01", messages: 10, cost_usd: 1 },
            { date: "2026-07-02", messages: 20, cost_usd: 2 },
          ],
        },
      },
    },
  });
  const cards = collectByClass(node, "tokenscope-mini-card");
  assert.equal(cards.length, 2);
  for (const card of cards) {
    const body = findByClass(card, "tokenscope-mini-card-body");
    assert.ok(body, "mini card should use a body grid");
    assert.equal(body.children.length, 2);
    assert.ok(findByClass(body.children[0], "tokenscope-mini-card-text"));
    const sparkline = findByClass(body.children[1], "tokenscope-spark-svg");
    assert.ok(sparkline);
    assert.equal(sparkline.attributes.get("width"), "52");
    assert.equal(sparkline.attributes.get("height"), "20");
  }
  const requestValue = findByClass(cards[0], "tokenscope-animated-number");
  const costValue = findByClass(cards[1], "tokenscope-animated-number");
  assert.equal(requestValue.attributes.get("title"), "123,456,789");
  assert.equal(collectText(costValue), "$105K");
  assert.equal(costValue.attributes.get("title"), "$104,817.57");
});

test("day cost trend keeps a four-digit exact amount visible", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "day";
  const node = api.renderMicroStats({
    analytics: {
      periods: {
        day: {
          range: "1D",
          stats: {
            messages: 1700000,
            message_display: "1.7M",
            sessions: 472,
            session_display: "472",
            cost_usd: 2596.74,
            cost_display: "$2,596.74",
          },
          daily: [
            { date: "2026-07-15T00:00:00Z", messages: 10, cost_usd: 12 },
            { date: "2026-07-15T01:00:00Z", messages: 20, cost_usd: 24 },
          ],
        },
      },
    },
  });
  const cards = collectByClass(node, "tokenscope-mini-card");
  const costValue = findByClass(cards[1], "tokenscope-animated-number");
  assert.equal(collectText(costValue), "$2596.74");
  assert.equal(costValue.attributes.get("title"), "$2,596.74");
  assert.equal(costValue.attributes.get("aria-label"), "$2,596.74");
  assert.equal(cards[1].classList.contains("is-cost"), true);
});

test("mini currency compacts only at the five-digit boundary", () => {
  const { api } = loadApp();
  assert.equal(api.formatMiniCurrency(9999.99), "$9999.99");
  assert.equal(api.formatMiniCurrency(10000), "$10K");
});

test("cost donut discloses models without pricing data", () => {
  const { api } = loadApp();
  const node = api.renderCostDonut([
    {
      name: "claude-opus-4-8",
      display_name: "claude-opus-4-8",
      tokens: 1500000,
      token_display: "1.50M",
      cost_usd: 1418.31,
      cost_display: "$1,418.31",
      priced: true,
    },
    {
      name: "model_api/experimental_0630",
      display_name: "model_api/experimental_0630",
      tokens: 1700000,
      token_display: "1.70M",
      cost_usd: 0,
      priced: false,
    },
    {
      name: "custom/unpriced-model-0608",
      display_name: "custom/unpriced-model-0608",
      tokens: 800000,
      token_display: "800K",
      cost_usd: 0,
      priced: false,
    },
  ]);
  const text = collectText(node);
  assert.ok(text.includes("COST BY MODEL"), text);
  assert.ok(text.includes("$1,418.31"), text);
  assert.ok(text.includes("2 models without pricing data"), text);
  assert.ok(text.includes("model_api/experimental_0630"), text);
  assert.ok(text.includes("custom/unpriced-model-0608"), text);
  assert.equal(collectByClass(node, "tokenscope-cost-row").length, 1);
});

test("cost donut legend folds priced models but keeps total and can expand", () => {
  const { api } = loadApp();
  const costs = [3, 1, 6, 2, 5, 4];
  const node = api.renderCostDonut(Array.from({ length: 6 }, (_, index) => ({
    name: `priced-${index + 1}`,
    display_name: `priced-${index + 1}`,
    tokens: 1000,
    cost_usd: costs[index],
    cost_display: `$${costs[index].toFixed(2)}`,
    priced: true,
  })));
  const text = collectText(node);
  assert.ok(text.includes("$21.00"), text);
  assert.ok(text.includes("priced-6"), text);
  assert.ok(text.includes("+1 more"), text);
  assert.equal(text.includes("priced-2"), false, text);
  const rows = collectByClass(node, "tokenscope-cost-row");
  assert.equal(rows.length, 5);
  assert.deepEqual(rows.map((row) => collectText(findByClass(row, "tokenscope-row-name"))), [
    "priced-3",
    "priced-5",
    "priced-6",
    "priced-1",
    "priced-4",
  ]);
  assert.equal(collectByClass(node, "tokenscope-donut-wedge").length, 6);
  const otherWedge = collectByClass(node, "tokenscope-donut-wedge").find((wedge) => wedge.dataset.costKind === "other");
  assert.equal(otherWedge?.dataset.costDisplay, "$1.00");

  api.state.expandedBreakdowns.add("week:cost-models:cost");
  const expanded = api.renderCostDonut(Array.from({ length: 6 }, (_, index) => ({
    name: `priced-${index + 1}`,
    display_name: `priced-${index + 1}`,
    tokens: 1000,
    cost_usd: costs[index],
    cost_display: `$${costs[index].toFixed(2)}`,
    priced: true,
  })));
  assert.equal(collectByClass(expanded, "tokenscope-cost-row").length, 6);
  assert.ok(collectText(expanded).includes("show less"), collectText(expanded));
  assert.ok(collectText(expanded).includes("priced-2"), collectText(expanded));
});

test("cost donut compacts large USD and folds many cost models into Other wedge", () => {
  const { api } = loadApp();
  const models = Array.from({ length: 42 }, (_, index) => ({
    name: `priced-${String(index + 1).padStart(2, "0")}`,
    display_name: `priced-${String(index + 1).padStart(2, "0")}`,
    tokens: 1000 + index,
    cost_usd: index === 0 ? 104817.57 : 0.01,
    priced: true,
  }));
  const node = api.renderCostDonut(models);
  const total = findByClass(node, "tokenscope-donut-total");
  assert.equal(collectText(total), "$105K");
  assert.equal(total.attributes.get("title"), "$104,817.98");
  assert.ok(total.attributes.get("style").includes("font-size: 17.0px"), total.attributes.get("style"));
  assert.equal(collectByClass(node, "tokenscope-cost-row").length, 5);
  assert.equal(collectByClass(node, "tokenscope-donut-wedge").length, 6);
  assert.ok(collectText(node).includes("+37 more"), collectText(node));
  const otherWedge = collectByClass(node, "tokenscope-donut-wedge").find((wedge) => wedge.dataset.costKind === "other");
  assert.equal(otherWedge?.dataset.costDisplay, "$0.37");
  const firstAmount = findByClass(collectByClass(node, "tokenscope-cost-row")[0], "tokenscope-animated-number");
  assert.equal(collectText(firstAmount), "$105K");
  assert.equal(firstAmount.attributes.get("title"), "$104,817.57");

  const bigNode = api.renderCostDonut([{ name: "big", display_name: "big", tokens: 1, cost_usd: 104817570, priced: true }]);
  const bigTotal = findByClass(bigNode, "tokenscope-donut-total");
  assert.equal(collectText(bigTotal), "$104.8M");
  assert.ok(bigTotal.attributes.get("style").includes("font-size: 15.8px"), bigTotal.attributes.get("style"));
});

test("cost donut groups twenty priced models into Top 5 plus Other without losing rows or total", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "week";
  const models = Array.from({ length: 20 }, (_, index) => ({
    name: `model-${index + 1}`,
    display_name: `model-${index + 1}`,
    tokens: 1000 + index,
    cost_usd: index + 1,
    cost_display: `$${(index + 1).toFixed(2)}`,
    priced: true,
  }));
  const collapsed = api.renderCostDonut(models);
  const collapsedText = collectText(collapsed);
  const collapsedTotal = findByClass(collapsed, "tokenscope-donut-total");
  assert.equal(collectText(collapsedTotal), "$210.00");
  assert.equal(collapsedTotal.attributes.get("title"), "$210.00");
  assert.equal(collapsedTotal.attributes.get("aria-label"), "$210.00");
  assert.equal(collectByClass(collapsed, "tokenscope-donut-wedge").length, 6);
  assert.equal(collectByClass(collapsed, "tokenscope-cost-row").length, 5);
  assert.ok(collapsedText.includes("+15 more"), collapsedText);
  assert.equal(collapsedText.includes("model-15"), false, collapsedText);
  const collapsedOther = collectByClass(collapsed, "tokenscope-donut-wedge").find((wedge) => wedge.dataset.costKind === "other");
  assert.equal(collapsedOther?.dataset.costDisplay, "$120.00");
  assert.equal(collapsedOther?.dataset.costExact, "$120.00");

  api.state.expandedBreakdowns.add("week:cost-models:cost");
  const expanded = api.renderCostDonut(models);
  const rows = collectByClass(expanded, "tokenscope-cost-row");
  const wedges = collectByClass(expanded, "tokenscope-donut-wedge");
  const otherWedge = wedges.find((wedge) => wedge.dataset.costKind === "other");
  assert.equal(wedges.length, 6);
  assert.equal(rows.length, 20);
  assert.ok(collectText(expanded).includes("show less"), collectText(expanded));
  assert.deepEqual(rows.slice(0, 5).map((row) => collectText(findByClass(row, "tokenscope-row-name"))), [
    "model-20",
    "model-19",
    "model-18",
    "model-17",
    "model-16",
  ]);
  const tailRow = rows[5];
  assert.equal(collectText(findByClass(tailRow, "tokenscope-row-name")), "model-15");
  assert.equal(tailRow.dataset.costIndex, otherWedge?.dataset.costIndex);
  api.setCostDonutHover(expanded, Number(tailRow.dataset.costIndex), tailRow);
  assert.equal(collectText(findByClass(expanded, "tokenscope-donut-total")), "$15.00");
  assert.equal(findByClass(expanded, "tokenscope-donut-total").attributes.get("title"), "$15.00");
  assert.equal(otherWedge.classList.contains("is-active"), true);
  assert.equal(tailRow.classList.contains("is-active"), true);
  assert.equal(rows[6].classList.contains("is-dimmed"), true);

  api.setCostDonutHover(expanded, Number(otherWedge.dataset.costIndex));
  assert.equal(collectText(findByClass(expanded, "tokenscope-donut-total")), "$120.00");
  assert.equal(otherWedge.classList.contains("is-active"), true);
});

test("cost donut sorts priced costs before assigning palette colors", () => {
  const { api } = loadApp();
  const node = api.renderCostDonut([
    { name: "low", display_name: "low", tokens: 100, cost_usd: 1, cost_display: "$1.00", priced: true },
    { name: "free-priced", display_name: "free-priced", tokens: 100, cost_usd: 0, cost_display: "$0.00", priced: true },
    { name: "unpriced-cost", display_name: "unpriced-cost", tokens: 100, cost_usd: 10, cost_display: "$10.00", priced: false },
    { name: "high", display_name: "high", tokens: 100, cost_usd: 9, cost_display: "$9.00", priced: true },
    { name: "mid", display_name: "mid", tokens: 100, cost_usd: 5, cost_display: "$5.00", priced: true },
  ]);
  const rows = collectByClass(node, "tokenscope-cost-row");
  const wedges = collectByClass(node, "tokenscope-donut-wedge");
  assert.deepEqual(rows.map((row) => collectText(findByClass(row, "tokenscope-row-name"))), ["high", "mid", "low"]);
  assert.deepEqual(rows.map((row) => row.dataset.costColor), ["var(--ts-series-1)", "var(--ts-series-2)", "var(--ts-series-3)"]);
  assert.deepEqual(wedges.map((wedge) => wedge.dataset.costDisplay), ["$9.00", "$5.00", "$1.00"]);
  api.setCostDonutHover(node, 0);
  assert.equal(collectText(findByClass(node, "tokenscope-donut-total")), "$9.00");
  assert.equal(findByClass(node, "tokenscope-donut-total").style.color, "var(--ts-series-1)");
  const text = collectText(node);
  assert.ok(text.includes("1 model without pricing data"), text);
  assert.ok(text.includes("unpriced-cost"), text);
  assert.equal(text.includes("free-priced"), false);
});

test("cost donut hover contract dims non-selected wedges and rows", () => {
  const { api } = loadApp();
  const node = api.renderCostDonut([
    { name: "a", display_name: "a", tokens: 100, cost_usd: 3, cost_display: "$3.00", priced: true },
    { name: "b", display_name: "b", tokens: 100, cost_usd: 2, cost_display: "$2.00", priced: true },
    { name: "c", display_name: "c", tokens: 100, cost_usd: 1, cost_display: "$1.00", priced: true },
  ]);
  const wedges = collectByClass(node, "tokenscope-donut-wedge");
  const rows = collectByClass(node, "tokenscope-cost-row");
  assert.equal(wedges.length, 3);
  assert.equal(rows.length, 3);
  api.setCostDonutHover(node, 1);
  assert.equal(wedges[0].classList.contains("is-dimmed"), true);
  assert.equal(wedges[1].classList.contains("is-active"), true);
  assert.equal(rows[0].classList.contains("is-dimmed"), true);
  assert.equal(rows[1].classList.contains("is-active"), true);
  assert.equal(collectText(findByClass(node, "tokenscope-donut-total")), "$2.00");
  assert.equal(findByClass(node, "tokenscope-donut-total").style.color, "var(--ts-series-2)");
  assert.equal(rows[1].style.color, "var(--ts-series-2)");
  api.setCostDonutHover(node, -1);
  assert.equal(collectText(findByClass(node, "tokenscope-donut-total")), "$6.00");
  assert.equal(findByClass(node, "tokenscope-donut-total").style.color, "");
});

test("cost donut palette is driven by visual theme variables", () => {
  const { api } = loadApp();
  const node = api.renderCostDonut([
    { name: "a", display_name: "a", tokens: 100, cost_usd: 3, cost_display: "$3.00", priced: true },
    { name: "b", display_name: "b", tokens: 100, cost_usd: 2, cost_display: "$2.00", priced: true },
  ]);
  const wedges = collectByClass(node, "tokenscope-donut-wedge");
  assert.equal(wedges[0].getAttribute("fill"), "var(--ts-series-1)");
  assert.equal(wedges[1].getAttribute("fill"), "var(--ts-series-2)");
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  assert.ok(styles.includes("--ts-series-1: hsl(var(--primary));"));
  assert.ok(styles.includes(".tokenscope-cost-row:nth-child(2) .tokenscope-row-dot { background: var(--ts-series-2); }"));
});

test("single-model cost donut renders a complete SVG ring", () => {
  const { api } = loadApp();
  const node = api.renderCostDonut([
    { name: "only", display_name: "only", tokens: 100, cost_usd: 5, cost_display: "$5.00", priced: true },
  ]);
  assert.equal(collectByClass(node, "tokenscope-donut-wedge").length, 1);
  assert.equal(findByClass(node, "tokenscope-donut-wedge").tagName, "CIRCLE");
});

test("source session count sections expand and collapse without row percentages", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "week";
  const items = Array.from({ length: 7 }, (_, index) => ({
    name: `tool-${index + 1}`,
    display_name: `tool-${index + 1}`,
    count: 70 - index,
    count_display: String(70 - index),
    share: 100 - index * 8,
  }));

  const collapsed = api.renderBreakdownSection("SOURCE SESSIONS", items, "count");
  const collapsedText = collectText(collapsed);
  assert.equal(collectByClass(collapsed, "tokenscope-breakdown-row").length, 5);
  assert.ok(collapsedText.includes("+2 more"), collapsedText);
  assert.equal(collapsedText.includes("tool-6"), false, collapsedText);
  assert.equal(collapsedText.includes("%"), false, collapsedText);
  assert.equal(findByClass(collapsed, "tokenscope-row-share"), null);
  assert.equal(findByDataset(collapsed, "action", "breakdown-toggle")?.attributes.get("aria-expanded"), "false");
  const collapsedRows = collectByClass(collapsed, "tokenscope-breakdown-row");
  const firstBarStyle = findByClass(collapsedRows[0], "tokenscope-row-bar").children[0].attributes.get("style");
  const secondBarStyle = findByClass(collapsedRows[1], "tokenscope-row-bar").children[0].attributes.get("style");
  assert.match(firstBarStyle, /width: 100%/);
  assert.ok(Math.abs(Number(secondBarStyle.match(/width: ([\d.]+)%/)[1]) - (69 / 70) * 100) < 0.001);

  api.state.expandedBreakdowns.add("week:source-sessions:count");
  const expanded = api.renderBreakdownSection("SOURCE SESSIONS", items, "count");
  const expandedText = collectText(expanded);
  assert.equal(collectByClass(expanded, "tokenscope-breakdown-row").length, 7);
  assert.ok(expandedText.includes("tool-7"), expandedText);
  assert.ok(expandedText.includes("show less"), expandedText);
  assert.equal(expandedText.includes("%"), false, expandedText);
  assert.equal(findByDataset(expanded, "action", "breakdown-toggle")?.attributes.get("aria-expanded"), "true");
});

test("MCP calls render above skills with TokenScope totals and independent disclosure", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "week";
  const mcp = Array.from({ length: 6 }, (_, index) => ({
    name: `server-${index + 1}`,
    count: 6 - index,
    count_display: String(6 - index),
  }));
  const data = {
    models: [],
    tools: [],
    mcp,
    activeMcpServers: 12,
    installedMcpServers: 20,
    skills: [],
    toolMode: "count",
    skillMode: "count",
  };
  const collapsed = api.renderSummaryBreakdown(data, "mcp");
  const collapsedText = collectText(collapsed);
  assert.ok(collapsedText.includes("MCP CALLS"), collapsedText);
  assert.ok(collapsedText.includes("21 · 12 servers"), collapsedText);
  assert.equal(collectByClass(collapsed, "tokenscope-breakdown-row").length, 5);
  const toggle = findByDataset(collapsed, "action", "breakdown-toggle");
  assert.equal(toggle.dataset.breakdownKey, "week:mcp:count");
  assert.ok(collapsedText.includes("+1 more"), collapsedText);

  api.state.expandedBreakdowns.add(toggle.dataset.breakdownKey);
  const expanded = api.renderSummaryBreakdown(data, "mcp");
  assert.equal(collectByClass(expanded, "tokenscope-breakdown-row").length, 6);
  assert.ok(collectText(expanded).includes("show less"), collectText(expanded));

  const empty = api.renderSummaryBreakdown({ ...data, mcp: [] }, "mcp");
  assert.ok(collectText(empty).includes("No MCP calls in this period"), collectText(empty));
});

test("summary places MCP calls immediately above skill calls", () => {
  const { api, context } = loadApp();
  api.state.dashboardPeriod = "week";
  const region = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="summary"]' ? region : null;
  api.renderSummary({
    generated_at: "2026-07-16T12:00:00+08:00",
    analytics: { periods: { week: {
      stats: {},
      daily: [],
      models: [],
      tools: [],
      mcp: [{ name: "filesystem", count: 3, count_display: "3" }],
      active_mcp_servers: 1,
      installed_mcp_servers: 2,
      skills: [{ name: "pdf-reader", count: 1, count_display: "1" }],
    } } },
  }, {});
  const titles = collectByClass(region, "tokenscope-section-title").map((node) => collectText(node));
  const mcpIndex = titles.indexOf("MCP CALLS");
  const skillIndex = titles.findIndex((title) => title.startsWith("SKILL "));
  assert.ok(mcpIndex >= 0, titles.join(", "));
  assert.equal(skillIndex, mcpIndex + 1, titles.join(", "));
  assert.ok(collectText(region).includes("3 · 1 server"), collectText(region));
});

test("summary preserves the MCP empty state above skill calls", () => {
  const { api, context } = loadApp();
  api.state.dashboardPeriod = "week";
  const region = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="summary"]' ? region : null;
  api.renderSummary({
    generated_at: "2026-07-16T12:00:00+08:00",
    analytics: { periods: { week: {
      stats: {},
      daily: [],
      models: [],
      tools: [],
      mcp: [],
      installed_mcp_servers: 0,
      skills: [],
    } } },
  }, {});
  const titles = collectByClass(region, "tokenscope-section-title").map((node) => collectText(node));
  const mcpIndex = titles.indexOf("MCP CALLS");
  const skillIndex = titles.findIndex((title) => title.startsWith("SKILL "));
  assert.ok(mcpIndex >= 0, titles.join(", "));
  assert.equal(skillIndex, mcpIndex + 1, titles.join(", "));
  assert.ok(collectText(region).includes("No MCP calls in this period"), collectText(region));
});

test("summary presentation is committed atomically and identical presentations stay mounted", () => {
  const { api, context } = loadApp();
  const region = new FakeElement("section");
  let replacements = 0;
  region.replaceChildren = (...children) => {
    replacements += 1;
    region.children = children;
  };
  context.document.querySelector = (selector) => selector === '[data-region="summary"]' ? region : null;
  api.state.settings = { visual_design: "default", visual_theme: "default", language: "en" };
  api.state.dashboardPeriod = "week";
  const snapshot = {
    analytics: {
      periods: {
        week: {
          stats: { token_display: "1.0K", tokens: 1000 },
          daily: [],
          models: [],
          tools: [],
          mcp: [],
          skills: [],
        },
      },
    },
  };
  api.state.snapshot = snapshot;

  api.renderSummary(snapshot, {});
  const mountedChildren = region.children;
  api.renderSummary(snapshot, {}, { suppressSecondaryMotion: true });

  assert.equal(replacements, 1);
  assert.equal(region.children, mountedChildren);
  assert.equal(region.dataset.summaryPresentationState, "ready");
  assert.equal(region.classList.contains("suppress-secondary-motion"), true);

  const source = readFileSync(new URL("./app.js", import.meta.url), "utf8");
  const renderBlock = source.match(/function renderSummary\([\s\S]*?\n}\n\nfunction replaceSummaryChildren/)?.[0] || "";
  assert.ok(renderBlock.includes("replaceSummaryChildren(region"), renderBlock);
  assert.equal(renderBlock.includes('region.innerHTML = ""'), false, renderBlock);
  const replaceBlock = source.match(/function replaceSummaryChildren\([\s\S]*?\n}\n\nfunction summaryBreakdownData/)?.[0] || "";
  assert.ok(replaceBlock.includes("region.replaceChildren(...children)"), replaceBlock);
});

test("count breakdown bars stay empty when every count is zero", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "day";
  const node = api.renderBreakdownSection("SOURCE SESSIONS", [
    { name: "codex", count: 0, count_display: "0" },
    { name: "claude-code", count: -1, count_display: "0" },
  ], "count");
  const rows = collectByClass(node, "tokenscope-breakdown-row");
  assert.equal(rows.length, 2);
  rows.forEach((row) => {
    const style = findByClass(row, "tokenscope-row-bar").children[0].attributes.get("style");
    assert.match(style, /width: 0%/);
  });
});

test("count breakdown bars parse display-only compact counts", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "day";
  const node = api.renderBreakdownSection("SKILL CALLS", [
    { name: "code-review", count_display: "1.2K" },
    { name: "llm-wiki", count_display: "600" },
    { name: "coding-standards", count_display: "300" },
  ], "count");
  const rows = collectByClass(node, "tokenscope-breakdown-row");
  const widths = rows.map((row) => {
    const style = findByClass(row, "tokenscope-row-bar").children[0].attributes.get("style");
    return Number(style.match(/width: ([\d.]+)%/)[1]);
  });
  assert.deepEqual(widths, [100, 50, 25]);
});

test("count breakdown bars prefer exact counts over rounded labels", () => {
  const { api } = loadApp();
  const shares = api.relativeCountBarShares([
    { count: 1199, count_display: "1.2K" },
    { count: 600, count_display: "600" },
  ]);
  assert.equal(shares[0], 100);
  assert.ok(Math.abs(shares[1] - (600 / 1199) * 100) < 0.001);
});

test("zero count displays fall back to token mode when token data exists", () => {
  const { api } = loadApp();
  const tokenOnly = [
    { name: "codex", tokens: 1200, token_display: "1.2K", count: 0, count_display: "0" },
    { name: "claude-code", tokens: 600, token_display: "600", count_display: "0" },
  ];
  assert.equal(api.hasCountValues(tokenOnly), false);
  assert.equal(api.hasCountValues([...tokenOnly, { name: "code-review", count_display: "3" }]), true);
});

test("localized breakdown titles use independent stable expansion keys", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "week";
  const items = Array.from({ length: 6 }, (_, index) => ({
    name: `item-${index + 1}`,
    count: 6 - index,
    count_display: String(6 - index),
  }));
  const sources = api.renderBreakdownSection("来源会话", items, "count", "", "暂无数据", { sectionId: "sources" });
  const skills = api.renderBreakdownSection("技能调用", items, "count", "", "暂无数据", { sectionId: "skills" });
  const sourceKey = findByDataset(sources, "action", "breakdown-toggle").dataset.breakdownKey;
  const skillKey = findByDataset(skills, "action", "breakdown-toggle").dataset.breakdownKey;
  assert.notEqual(sourceKey, skillKey);

  api.state.expandedBreakdowns.add(sourceKey);
  const expandedSources = api.renderBreakdownSection("来源会话", items, "count", "", "暂无数据", { sectionId: "sources" });
  const collapsedSkills = api.renderBreakdownSection("技能调用", items, "count", "", "暂无数据", { sectionId: "skills" });
  assert.equal(collectByClass(expandedSources, "tokenscope-breakdown-row").length, 6);
  assert.equal(collectByClass(collapsedSkills, "tokenscope-breakdown-row").length, 5);
});

test("token breakdown sections also expand and collapse from five rows", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "week";
  const items = Array.from({ length: 6 }, (_, index) => ({
    name: `server-${index + 1}`,
    display_name: `server-${index + 1}`,
    tokens: 6000 - index,
    token_display: `${6 - index}K`,
    share: 100 - index * 10,
  }));

  const collapsed = api.renderBreakdownSection("SOURCE TOKENS", items, "tokens");
  const collapsedText = collectText(collapsed);
  assert.equal(collectByClass(collapsed, "tokenscope-breakdown-row").length, 5);
  assert.ok(collapsedText.includes("+1 more"), collapsedText);
  assert.equal(collapsedText.includes("server-6"), false, collapsedText);
  assert.ok(collapsedText.includes("%"), collapsedText);

  api.state.expandedBreakdowns.add("week:source-tokens:tokens");
  const expanded = api.renderBreakdownSection("SOURCE TOKENS", items, "tokens");
  const expandedText = collectText(expanded);
  assert.equal(collectByClass(expanded, "tokenscope-breakdown-row").length, 6);
  assert.ok(expandedText.includes("server-6"), expandedText);
  assert.ok(expandedText.includes("show less"), expandedText);
});

test("model share display uses tenth-percent largest remainder so expanded percentages total 100.0", () => {
  const { api } = loadApp();
  const shares = api.apportionedWholePercentShares([
    { share: 33.3 },
    { share: 33.3 },
    { share: 33.3 },
  ]);
  assert.deepEqual(Array.from(shares), [33.4, 33.3, 33.3]);
  assert.equal(shares.reduce((sum, value) => sum + value, 0).toFixed(1), "100.0");
});

test("token breakdown derives percentages when source shares are absent", () => {
  const { api } = loadApp();
  const node = api.renderBreakdownSection("SOURCE TOKENS", [
    { name: "codex", tokens: 950, token_display: "950" },
    { name: "claude-code", tokens: 50, token_display: "50" },
  ], "tokens");
  const rows = collectByClass(node, "tokenscope-breakdown-row");
  assert.equal(collectText(findByClass(rows[0], "tokenscope-row-share")), "95.0%");
  assert.equal(collectText(findByClass(rows[1], "tokenscope-row-share")), "5.0%");
});

test("model bars compare against the largest model while labels keep total share", () => {
  const { api } = loadApp();
  const node = api.renderBreakdownSection("TOKENS BY MODEL", [
    { name: "large", tokens: 800, token_display: "800", share: 80 },
    { name: "small", tokens: 100, token_display: "100", share: 10 },
  ], "tokens");
  const rows = collectByClass(node, "tokenscope-breakdown-row");
  const firstWidth = findByClass(rows[0], "tokenscope-row-bar").children[0].attributes.get("style");
  const secondWidth = findByClass(rows[1], "tokenscope-row-bar").children[0].attributes.get("style");
  assert.match(firstWidth, /width: 100%/);
  assert.match(secondWidth, /width: 12.5%/);
  assert.equal(collectText(findByClass(rows[0], "tokenscope-row-share")), "88.9%");
  assert.equal(collectText(findByClass(rows[1], "tokenscope-row-share")), "11.1%");
});

test("all locales include a token fallback label for skill data", () => {
  const { api } = loadApp();
  for (const { value: language } of api.MENUBAR_LANGUAGES) {
    assert.ok(api.I18N[language]?.["breakdown.skillTokens"], `missing skill token label for ${language}`);
  }
});

test("all locales include combined status mode and popover hotkey copy", () => {
  const { api } = loadApp();
  for (const { value: language } of api.MENUBAR_LANGUAGES) {
    assert.ok(api.I18N[language]?.["settings.combined"], `missing combined label for ${language}`);
    assert.ok(api.I18N[language]?.["statusMode.combined.title"], `missing combined title for ${language}`);
    assert.ok(api.I18N[language]?.["statusMode.combined.detail"], `missing combined detail for ${language}`);
    assert.ok(api.I18N[language]?.["settings.hotkey"], `missing popover hotkey heading for ${language}`);
    assert.ok(api.I18N[language]?.["settings.hotkeyEnabled"], `missing popover hotkey toggle for ${language}`);
    assert.ok(api.I18N[language]?.["settings.hotkeyEnabledHelp"], `missing popover hotkey help for ${language}`);
    assert.ok(api.I18N[language]?.["settings.hotkeyInput"], `missing popover hotkey input for ${language}`);
  }
});

test("tokens by model hides the sixth row until expanded", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "week";
  const items = Array.from({ length: 6 }, (_, index) => ({
    name: `model-${index + 1}`,
    display_name: `model-${index + 1}`,
    tokens: 6000 - index,
    token_display: `${6 - index}K`,
    share: 100 - index * 10,
  }));

  const collapsed = api.renderBreakdownSection("TOKENS BY MODEL", items, "tokens");
  assert.equal(collectByClass(collapsed, "tokenscope-breakdown-row").length, 5);
  assert.equal(collectText(collapsed).includes("model-6"), false, collectText(collapsed));
  assert.ok(collectText(collapsed).includes("+1 more"), collectText(collapsed));

  api.state.expandedBreakdowns.add("week:tokens-by-model:tokens");
  const expanded = api.renderBreakdownSection("TOKENS BY MODEL", items, "tokens");
  assert.equal(collectByClass(expanded, "tokenscope-breakdown-row").length, 6);
  assert.ok(collectText(expanded).includes("model-6"), collectText(expanded));
});

test("breakdown disclosure click updates only the targeted section", () => {
  const { api, context, documentListeners } = loadApp();
  api.attachHandlers();
  api.state.dashboardPeriod = "week";
  api.state.snapshot = { plans: [], analytics: { periods: { week: { models: [], tools: [], skills: [] } } } };
  api.state.presentationSignature = "week-presentation";
  vm.runInContext(`
    updateBreakdownDisclosure = (key) => {
      state.__disclosureUpdates = (state.__disclosureUpdates || 0) + 1;
      state.__disclosureKey = key;
      return true;
    };
    renderSummary = () => { state.__summaryRenders = (state.__summaryRenders || 0) + 1; };
    renderTokensStrip = () => { state.__heroRenders = (state.__heroRenders || 0) + 1; };
    paintSnapshot = () => { state.__snapshotPaints = (state.__snapshotPaints || 0) + 1; };
  `, context);

  const toggle = new FakeElement("button");
  toggle.dataset.action = "breakdown-toggle";
  toggle.dataset.breakdownKey = "week:sources:count";
  toggle.dataset.value = "expand";
  toggle.closest = (selector) => selector === '[data-action="breakdown-toggle"]' ? toggle : null;
  documentListeners.click[0]({ target: toggle });

  assert.equal(api.state.expandedBreakdowns.has("week:sources:count"), true);
  assert.equal(api.state.__disclosureUpdates, 1);
  assert.equal(api.state.__disclosureKey, "week:sources:count");
  assert.equal(api.state.__summaryRenders, undefined);
  assert.equal(api.state.__heroRenders, undefined);
  assert.equal(api.state.__snapshotPaints, undefined);
  assert.equal(api.state.presentationSignature, "week-presentation");
});

test("local disclosure replacement is scoped without a persistent update state", () => {
  const { api, context } = loadApp();
  api.state.dashboardPeriod = "week";
  api.state.snapshot = {
    analytics: { periods: { week: { tools: Array.from({ length: 6 }, (_, index) => ({
      name: `source-${index + 1}`,
      count: 6 - index,
      count_display: String(6 - index),
    })) } } },
  };
  const key = "week:sources:count";
  api.state.expandedBreakdowns.add(key);
  const current = new FakeElement("section");
  const summary = new FakeElement("div");
  summary.querySelector = (selector) => selector.includes(key) ? current : null;
  context.document.querySelector = (selector) => selector === '[data-region="summary"]' ? summary : null;

  assert.equal(api.updateBreakdownDisclosure(key), true);
  assert.equal(summary.classList.contains("is-disclosure-updated"), false);
  assert.equal(current.dataset.breakdownSectionKey, key);
  assert.equal(current.classList.contains("is-disclosure-update"), false);
  assert.equal(collectByClass(current, "tokenscope-breakdown-row").length, 6);
});

test("local disclosure preserves existing rows while appending the expanded tail", () => {
  const { api, context } = loadApp();
  api.state.dashboardPeriod = "week";
  const tools = Array.from({ length: 7 }, (_, index) => ({
    name: `source-${index + 1}`,
    count: 7 - index,
    count_display: String(7 - index),
  }));
  api.state.snapshot = { analytics: { periods: { week: { tools } } } };
  const key = "week:sources:count";
  const current = api.renderBreakdownSection("SOURCE SESSIONS", tools, "count", "", "No data", { sectionId: "sources" });
  const originalRows = collectByClass(current, "tokenscope-breakdown-row");
  const summary = new FakeElement("div");
  summary.querySelector = () => current;
  context.document.querySelector = (selector) => selector === '[data-region="summary"]' ? summary : null;

  api.state.expandedBreakdowns.add(key);
  assert.equal(api.updateBreakdownDisclosure(key), true);
  const expandedRows = collectByClass(current, "tokenscope-breakdown-row");
  assert.equal(expandedRows.length, 7);
  assert.deepEqual(expandedRows.slice(0, 5), originalRows);
  assert.ok(collectText(current).includes("show less"), collectText(current));

  api.state.expandedBreakdowns.delete(key);
  assert.equal(api.updateBreakdownDisclosure(key), true);
  const collapsedRows = collectByClass(current, "tokenscope-breakdown-row");
  assert.equal(collapsedRows.length, 5);
  assert.deepEqual(collapsedRows, originalRows);
  assert.ok(collectText(current).includes("+2 more"), collectText(current));
});

test("large disclosure expansions compress their animation cascade", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "week";
  const items = Array.from({ length: 100 }, (_, index) => ({
    name: `skill-${index + 1}`,
    count: 100 - index,
    count_display: String(100 - index),
  }));
  api.state.expandedBreakdowns.add("week:skills:count");
  const section = api.renderBreakdownSection("SKILL CALLS", items, "count", "", "No data", { sectionId: "skills" });
  const rows = collectByClass(section, "tokenscope-breakdown-row");
  const lastRowStyle = last(rows).attributes.get("style");
  const lastBarStyle = findByClass(last(rows), "tokenscope-row-bar").children[0].attributes.get("style");
  const rowDelay = Number((lastRowStyle.match(/--ts-row-delay:\s*(\d+)ms/) || [])[1]);
  const rowDuration = Number((lastRowStyle.match(/--ts-row-duration:\s*(\d+)ms/) || [])[1]);
  const fillDelay = Number((lastBarStyle.match(/--ts-fill-delay:\s*(\d+)ms/) || [])[1]);
  assert.equal(rows.length, 100);
  assert.ok(rowDelay <= 160, lastRowStyle);
  assert.ok(rowDuration <= 260, lastRowStyle);
  assert.ok(fillDelay <= 250, lastBarStyle);
});

test("large disclosure collapses cap their total exit time", async () => {
  const { api, context } = loadApp();
  context.window.matchMedia = () => ({ matches: false });
  context.window.getComputedStyle = () => ({ gap: "10px" });
  const list = new FakeElement("div");
  list.className = "tokenscope-breakdown-list";
  list.offsetHeight = 3000;
  let listDuration = 0;
  let maxRowDelay = 0;
  const rows = Array.from({ length: 100 }, () => {
    const row = new FakeElement("div");
    row.className = "tokenscope-breakdown-row";
    row.offsetHeight = 20;
    row.animate = (_frames, options) => {
      maxRowDelay = Math.max(maxRowDelay, Number(options?.delay || 0));
      return { finished: Promise.resolve(), cancel() {} };
    };
    list.appendChild(row);
    return row;
  });
  const toggle = new FakeElement("button");
  toggle.dataset.action = "breakdown-toggle";
  list.animate = (_frames, options) => {
    listDuration = Number(options?.duration || 0);
    return { finished: Promise.resolve(), cancel() {} };
  };

  assert.equal(api.collapseDisclosureRows(list, rows, toggle), true);
  assert.ok(listDuration <= 300, String(listDuration));
  assert.ok(maxRowDelay <= 150, String(maxRowDelay));
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(list.children, [toggle]);
});

test("local disclosure collapse keeps rows until its exit animation finishes", async () => {
  const { api, context } = loadApp();
  context.window.matchMedia = () => ({ matches: false });
  context.window.getComputedStyle = () => ({ gap: "10px" });
  const list = new FakeElement("div");
  list.className = "tokenscope-breakdown-list";
  list.offsetHeight = 100;
  const rows = Array.from({ length: 2 }, () => {
    const row = new FakeElement("div");
    row.className = "tokenscope-breakdown-row";
    row.offsetHeight = 20;
    row.animate = () => ({ finished: Promise.resolve(), cancel() { this.cancelled = true; } });
    list.appendChild(row);
    return row;
  });
  const toggle = new FakeElement("button");
  toggle.dataset.action = "breakdown-toggle";
  list.animate = () => ({ finished: Promise.resolve(), cancel() { this.cancelled = true; } });

  assert.equal(api.collapseDisclosureRows(list, rows, toggle), true);
  assert.equal(list.classList.contains("is-collapsing"), true);
  assert.equal(list.children.length, 2, "rows should remain visible during the exit animation");
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(list.classList.contains("is-collapsing"), false);
  assert.deepEqual(list.children, [toggle]);
});

test("local disclosure collapse reserves the replacement toggle height", async () => {
  const { api, context } = loadApp();
  context.window.matchMedia = () => ({ matches: false });
  context.window.getComputedStyle = () => ({ gap: "10px" });
  const list = new FakeElement("div");
  list.offsetHeight = 150;
  const keptRow = new FakeElement("div");
  keptRow.offsetHeight = 40;
  list.appendChild(keptRow);
  const removedRows = Array.from({ length: 2 }, () => {
    const row = new FakeElement("div");
    row.offsetHeight = 30;
    row.animate = () => ({ finished: Promise.resolve(), cancel() {} });
    list.appendChild(row);
    return row;
  });
  const currentToggle = new FakeElement("button");
  currentToggle.dataset.action = "breakdown-toggle";
  currentToggle.offsetHeight = 20;
  list.appendChild(currentToggle);
  const replacementToggle = new FakeElement("button");
  replacementToggle.dataset.action = "breakdown-toggle";
  replacementToggle.offsetHeight = 20;
  let listFrames = null;
  list.animate = (frames) => {
    listFrames = frames;
    return { finished: Promise.resolve(), cancel() {} };
  };

  assert.equal(api.collapseDisclosureRows(list, removedRows, replacementToggle, [currentToggle]), true);
  assert.equal(listFrames[0].height, "150px");
  assert.equal(listFrames[1].height, "70px");
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(list.children, [keptRow, replacementToggle]);
});

test("settings focus restoration covers status, checklist, and provider order controls", () => {
  const { api } = loadApp();
  const status = new FakeElement("button");
  status.dataset.statusMode = "plan";
  assert.equal(api.settingsControlFocusSelector(status), '[data-status-mode="plan"]');

  const metric = new FakeElement("input");
  metric.dataset.role = "status-token-metric";
  metric.value = "today_tokens";
  assert.equal(
    api.settingsControlFocusSelector(metric),
    '[data-role="status-token-metric"][value="today_tokens"]',
  );

  const provider = new FakeElement("div");
  provider.dataset.providerDrag = "codex";
  assert.equal(api.settingsControlFocusSelector(provider), '[data-provider-drag="codex"]');

  const move = new FakeElement("button");
  move.dataset.providerMove = "down";
  move.dataset.providerId = "codex";
  assert.equal(
    api.settingsControlFocusSelector(move),
    '[data-provider-move="down"][data-provider-id="codex"]',
  );
});

test("settings rerenders preserve an active input draft and selection", () => {
  const { api } = loadApp();
  const source = new FakeElement("input");
  source.dataset.setting = "plan_antigravity_base_url";
  source.type = "url";
  source.value = "https://127.0.0.1:27015/draft";
  source.selectionStart = 8;
  source.selectionEnd = 17;
  const draft = api.settingsControlDraft(source);

  const restored = new FakeElement("input");
  restored.type = "url";
  restored.value = "https://saved.example";
  restored.setSelectionRange = (start, end) => {
    restored.selectionStart = start;
    restored.selectionEnd = end;
  };
  api.restoreSettingsControlDraft(restored, draft);

  assert.equal(restored.value, "https://127.0.0.1:27015/draft");
  assert.equal(restored.selectionStart, 8);
  assert.equal(restored.selectionEnd, 17);
});

test("default settings focus chrome is keyboard-only and checked rows stay flat", () => {
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  assert.ok(styles.includes(".settings-check-item:has(input:focus-visible)"));
  assert.equal(styles.includes(".settings-check-item:focus-within"), false);
  assert.equal(styles.includes(".settings-check-item:has(input:checked) {\n  background: color-mix"), false);
  assert.ok(styles.includes('.field input[type="number"]:focus-visible'));
});

test("local disclosure recovers when a background refresh changes the section key", () => {
  const { api, context } = loadApp();
  api.state.dashboardPeriod = "week";
  api.state.snapshot = {
    analytics: { periods: { week: { tools: [{ name: "codex", count: 3, count_display: "3" }] } } },
  };
  const staleKey = "week:sources:tokens";
  const current = new FakeElement("section");
  current.dataset.breakdownSectionId = "sources";
  const summary = new FakeElement("div");
  summary.querySelector = (selector) => selector.includes("breakdown-section-id") ? current : null;
  context.document.querySelector = (selector) => selector === '[data-region="summary"]' ? summary : null;

  assert.equal(api.updateBreakdownDisclosure(staleKey, "sources"), true);
  assert.equal(summary.classList.contains("is-disclosure-updated"), false);
  assert.equal(current.dataset.breakdownSectionId, "sources");
  assert.equal(current.dataset.breakdownSectionKey, "week:sources:count");
  assert.equal(current.classList.contains("is-disclosure-update"), false);
});

test("count breakdown rows do not fall back to token values", () => {
  const { api } = loadApp();
  const node = api.renderBreakdownSection("SOURCE SESSIONS", [{
    name: "filesystem",
    display_name: "filesystem",
    tokens: 12345,
    token_display: "12.3K",
    share: 100,
  }], "count");
  const text = collectText(node);
  assert.ok(text.includes("—"), text);
  assert.equal(text.includes("12.3K"), false, text);
});

test("dashboard periods without matching analytics do not fall back to week", () => {
  const { api } = loadApp();
  const snapshot = {
    analytics: {
      stats: { token_display: "7.0K", tokens: 7000 },
      periods: {
        week: { stats: { token_display: "7.0K", tokens: 7000 }, daily: [{ date: "2026-07-01", tokens: 7000 }] },
      },
    },
  };
  assert.equal(api.dashboardReport(snapshot, "day"), null);
  assert.equal(api.dashboardReport(snapshot, "month"), null);
  assert.equal(api.dashboardReport(snapshot, "all"), null);
  assert.equal(api.dashboardReport(snapshot, "week")?.stats?.token_display, "7.0K");
});

test("missing analytics periods stay selectable and schedule bounded retry", () => {
  const { api, timers } = loadApp();
  const snapshot = {
    analytics: {
      periods: {
        week: { stats: { token_display: "7.0K", tokens: 7000 }, daily: [{ date: "2026-07-01", tokens: 7000 }] },
      },
    },
  };
  api.state.snapshot = snapshot;
  api.state.dashboardPeriod = "week";
  api.state.popoverVisible = true;
  assert.equal(api.selectDashboardPeriod("month"), true);
  assert.equal(api.state.dashboardPeriod, "month");
  assert.equal(api.dashboardPeriodMissing(snapshot, "month"), true);
  assert.equal(api.dashboardPeriodPending(snapshot, "month"), true);
  const tabs = api.renderDashboardPeriodTabs(snapshot);
  const buttons = tabs.children;
  assert.equal(buttons[0].hasAttribute("disabled"), false);
  assert.equal(buttons[1].hasAttribute("disabled"), false);
  assert.equal(buttons[2].hasAttribute("disabled"), false);
  assert.equal(buttons[2].classList.contains("is-active"), true);
  assert.equal(buttons[2].classList.contains("is-missing"), true);
  assert.equal(buttons[2].classList.contains("is-pending"), true);
  assert.equal(buttons[3].hasAttribute("disabled"), false);
  assert.equal(api.buildTrendBuckets(snapshot, "all").buckets.length, 0);
  assert.ok(timers.some((timer) => timer.delay === 0), "missing period should schedule an immediate force retry");
});

test("missing period retry preserves the visible snapshot until target data arrives", async () => {
  const regions = {
    subtitle: new FakeElement("span"),
    badge: new FakeElement("div"),
    tokens: new FakeElement("section"),
    summary: new FakeElement("section"),
  };
  const missingSnapshot = {
    generated_at: "2026-07-18T12:00:00+08:00",
    settings: { visual_theme: "default", visual_design: "default", language: "en" },
    plans: [],
    tokens: {
      seven_day: { display: "7.0K", tokens: 7000, cost_display: "$7.00", cost_usd: 7 },
      all_time: { display: "365.0K", tokens: 365000, cost_display: "$365.00", cost_usd: 365 },
    },
    heatmap: { range: "365D", days: [{ date: "2026-07-01", tokens: 365000, token_display: "365.0K" }] },
    analytics: {
      periods: {
        week: {
          stats: { token_display: "7.0K", tokens: 7000, cost_display: "$7.00", cost_usd: 7 },
          daily: [{ date: "2026-07-01", tokens: 7000 }],
        },
      },
    },
  };
  const placeholderSnapshot = {
    generated_at: "2026-07-18T12:00:03+08:00",
    settings: { visual_theme: "default", visual_design: "default", language: "en" },
    plans: [],
    tokens: { all_time: { display: "1.0K", tokens: 1000, cost_display: "$1.00", cost_usd: 1 } },
  };
  const loadedSnapshot = {
    analytics: {
      periods: {
        all: {
          range: "ALL",
          stats: { token_display: "99.0K", tokens: 99000, cost_display: "$99.00", cost_usd: 99 },
          models: [{ name: "gpt-5.5", token_display: "99.0K", tokens: 99000, cost_usd: 99, cost_display: "$99.00", share: 100 }],
          tools: [],
          mcp: [],
          skills: [],
          daily: [{ date: "2026-01-01", tokens: 33000 }, { date: "2026-07-01", tokens: 66000 }],
        },
      },
    },
  };
  const responses = [placeholderSnapshot, loadedSnapshot];
  const calls = [];
  const { api, context, timers } = loadApp({
    fetch: async (url) => {
      calls.push(String(url));
      return { ok: true, json: async () => responses.shift() };
    },
  });
  context.document.querySelector = (selector) => {
    if (selector === '[data-bind="subtitle"]') return regions.subtitle;
    if (selector === '[data-region="period-rail"]') return regions.badge;
    if (selector === '[data-region="tokens-strip"]') return regions.tokens;
    if (selector === '[data-region="summary"]') return regions.summary;
    return null;
  };
  context.document.querySelectorAll = () => [];
  vm.runInContext(`
    applyDocumentThemes = () => {};
    renderProviders = () => {};
    renderHomeHeatmap = () => {};
    renderErrors = () => {};
    renderSettingsIfOpen = () => {};
    updateAuthRecoveryRefresh = () => {};
    updateSnapshotFreshness = () => {};
    paintSnapshot = () => {
      state.__fullSnapshotPaints = (state.__fullSnapshotPaints || 0) + 1;
    };
    animateHeroValue = (node, target, key, fallback) => {
      state.__heroAnimationCalls = (state.__heroAnimationCalls || 0) + 1;
      state.__heroAnimationKeys = (state.__heroAnimationKeys || []).concat(key);
      node.textContent = fallback;
    };
    const originalRenderSummary = renderSummary;
    renderSummary = (snapshot, agg, options = {}) => {
      if (!dashboardPeriodMissing(snapshot, currentDashboardPeriod())) {
        state.__readySummaryRenders = (state.__readySummaryRenders || 0) + 1;
      }
      return originalRenderSummary(snapshot, agg, options);
    };
  `, context);

  api.state.settings = { visual_theme: "default", visual_design: "default", language: "en" };
  api.state.snapshot = missingSnapshot;
  api.state.dashboardPeriod = "week";
  api.state.presentationSignature = api.dashboardPresentationSignature(missingSnapshot);
  api.state.popoverVisible = true;

  assert.equal(api.selectDashboardPeriod("all"), true);
  assert.equal(api.dashboardPeriodMissing(missingSnapshot, "all"), true);
  assert.equal(api.state.__heroAnimationCalls || 0, 0);
  assert.equal(api.state.__readySummaryRenders || 0, 0);
  assert.ok(collectText(regions.tokens).includes("Loading token usage"), collectText(regions.tokens));
  assert.equal(collectText(regions.tokens).includes("365.0K"), false);
  assert.ok(collectText(regions.summary).includes("Loading token usage"), collectText(regions.summary));

  const firstRetry = timers.find((timer) => timer.delay === 0);
  assert.ok(firstRetry);
  await firstRetry.fn();
  assert.deepEqual(calls, ["./api/snapshot?force=1"]);
  assert.equal(api.state.snapshot, missingSnapshot);
  assert.equal(collectText(regions.tokens).includes("1.0K"), false);

  const secondRetry = timers.find((timer) => timer.delay === 2500);
  assert.ok(secondRetry);
  await secondRetry.fn();
  assert.deepEqual(calls, ["./api/snapshot?force=1", "./api/snapshot?force=1"]);
  assert.notEqual(api.state.snapshot, loadedSnapshot);
  assert.equal(api.state.snapshot.tokens.seven_day.tokens, 7000);
  assert.equal(api.state.snapshot.heatmap.days[0].tokens, 365000);
  assert.equal(api.state.snapshot.analytics.periods.week.stats.tokens, 7000);
  assert.equal(api.state.snapshot.analytics.periods.all.stats.tokens, 99000);
  assert.equal(api.state.dashboardPeriodRetryPeriod, "");
  assert.equal(api.state.__fullSnapshotPaints || 0, 0);
  assert.ok(collectText(regions.tokens).includes("0.10M"), collectText(regions.tokens));
  assert.equal(api.state.__heroAnimationCalls, 1);
  assert.equal(api.state.__heroAnimationKeys[0].includes("tokens:all:"), true);
  assert.equal(api.state.__readySummaryRenders, 1);
});

test("period switch preserves numeric reload while suppressing secondary dashboard motion", () => {
  const { api, context } = loadApp();
  api.state.settings = { visual_theme: "default" };
  vm.runInContext(`
    const originalRenderTokensStrip = renderTokensStrip;
    renderTokensStrip = (tokens, errors, options = {}) => {
      state.__lastHeroOptions = options;
      return originalRenderTokensStrip(tokens, errors, options);
    };
    const originalRenderSummary = renderSummary;
    renderSummary = (snapshot, agg, options = {}) => {
      state.__lastSummaryOptions = options;
      return originalRenderSummary(snapshot, agg, options);
    };
  `, context);
  const snapshot = {
    generated_at: "2026-07-07T00:00:00Z",
    settings: { visual_theme: "default" },
    plans: [],
    tokens: { seven_day: { display: "1.00M", tokens: 1_000_000 } },
    analytics: {
      periods: {
        week: { stats: { token_display: "1.00M", tokens: 1_000_000 }, daily: [] },
        month: { stats: { token_display: "2.00M", tokens: 2_000_000 }, daily: [] },
      },
    },
  };
  api.paintSnapshot(snapshot);
  assert.equal(api.selectDashboardPeriod("month"), true);
  assert.equal(api.state.__lastHeroOptions?.suppressSecondaryMotion, true);
  assert.equal(api.state.__lastSummaryOptions?.suppressSecondaryMotion, true);

  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  const suppressedAreaBlock = styles.match(/\.suppress-secondary-motion \.tokenscope-spark-area\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(suppressedAreaBlock.includes("animation: none"), suppressedAreaBlock);
  const suppressedLineBlock = styles.match(/\.suppress-secondary-motion \.tokenscope-spark-line\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(suppressedLineBlock.includes("animation: none"), suppressedLineBlock);
  assert.ok(suppressedLineBlock.includes("stroke-dashoffset: 0"), suppressedLineBlock);
  const suppressedDashboardMotion = styles.match(/\.suppress-secondary-motion \.tokenscope-breakdown-row,[\s\S]*?\.tokenscope-donut-svg\s*\{[^}]*\}/)?.[0] || "";
  assert.ok(suppressedDashboardMotion.includes(".tokenscope-mini-card"), suppressedDashboardMotion);
  assert.ok(suppressedDashboardMotion.includes(".tokenscope-row-bar i"), suppressedDashboardMotion);
  assert.ok(suppressedDashboardMotion.includes(".tokenscope-bar:not(.is-empty)"), suppressedDashboardMotion);
  assert.ok(suppressedDashboardMotion.includes("animation: none"), suppressedDashboardMotion);
  assert.equal(suppressedDashboardMotion.includes(".tokenscope-animated-number"), false);
});

test("passive snapshot updates keep numeric reload but do not replay secondary dashboard motion", () => {
  const { api, context } = loadApp();
  vm.runInContext(`
    applyDocumentThemes = () => {};
    renderHeader = () => {};
    renderProviders = () => {};
    renderHomeHeatmap = () => {};
    renderErrors = () => {};
    renderSettingsIfOpen = () => {};
    updateAuthRecoveryRefresh = () => {};
    updateSnapshotFreshness = () => {};
    renderTokensStrip = (_tokens, _errors, options = {}) => {
      state.__heroRenderOptions = (state.__heroRenderOptions || []).concat(options);
    };
    renderSummary = (_snapshot, _agg, options = {}) => {
      state.__summaryRenderOptions = (state.__summaryRenderOptions || []).concat(options);
    };
  `, context);
  const snapshot = {
    generated_at: "2026-07-07T00:00:00Z",
    settings: { visual_theme: "default", visual_design: "default" },
    plans: [],
    tokens: { seven_day: { display: "1.00M", tokens: 1_000_000 } },
    analytics: {
      periods: {
        week: { stats: { token_display: "1.00M", tokens: 1_000_000 }, daily: [] },
      },
    },
  };

  api.paintSnapshot(snapshot);
  api.paintSnapshot({
    ...snapshot,
    generated_at: "2026-07-07T00:05:00Z",
    analytics: {
      periods: {
        week: { stats: { token_display: "1.10M", tokens: 1_100_000 }, daily: [] },
      },
    },
  });

  assert.equal(api.state.__heroRenderOptions.length, 2);
  assert.equal(api.state.__summaryRenderOptions.length, 2);
  assert.equal(api.state.__heroRenderOptions[0].suppressSecondaryMotion, false);
  assert.equal(api.state.__summaryRenderOptions[0].suppressSecondaryMotion, false);
  assert.equal(api.state.__heroRenderOptions[1].suppressSecondaryMotion, true);
  assert.equal(api.state.__summaryRenderOptions[1].suppressSecondaryMotion, true);
});

test("day mini bars use 24 hourly buckets with sparse ticks", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "day";
  const node = api.renderMiniBars({
    generated_at: "2026-07-07T12:30:00+08:00",
    analytics: {
      periods: {
        day: { daily: [{ date: "2026-07-07T04:00:00+08:00", tokens: 4200, token_display: "4.2K" }] },
      },
    },
  });
  const labels = collectByClass(node, "tokenscope-bar-label").map((item) => collectText(item)).filter(Boolean);
  assert.deepEqual(labels, ["04", "08", "12", "16", "20"]);
  assert.equal(collectByClass(node, "tokenscope-bar-column").length, 24);
});

test("day mini bars merge sparse server hours with local hourly usage", () => {
  const { api } = loadApp();
  const result = api.buildTrendBuckets({
    generated_at: "2026-07-15T12:30:00+08:00",
    analytics: {
      periods: {
        day: {
          daily: [
            { date: "2026-07-15T08:00:00+08:00", tokens: 1000, output_tokens: 100, token_display: "1.0K" },
          ],
          local_daily: [
            { hour_start: "2026-07-15T08:00:00+08:00", tokens: 9999 },
            { hour_start: "2026-07-15T09:00:00+08:00", tokens: 2000, cached_input_tokens: 300 },
            { hour_start: "2026-07-15T10:00:00+08:00", tokens: 3000, cache_creation_input_tokens: 400 },
          ],
        },
      },
    },
  }, "day");

  assert.equal(result.buckets.length, 24);
  assert.equal(result.buckets[8].tokens, 1000, "server hour should replace duplicate local hour");
  assert.equal(result.buckets[8].output, 100);
  assert.equal(result.buckets[9].tokens, 2000);
  assert.equal(result.buckets[9].cache, 300);
  assert.equal(result.buckets[10].tokens, 3000);
  assert.equal(result.buckets[10].cache, 400);
  assert.equal(result.buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 6000);
});

test("date-only day aggregates do not paint a misleading hourly bar", () => {
  const { api } = loadApp();
  const generatedAt = "2026-07-07T12:30:00+08:00";
  const result = api.buildTrendBuckets({
    generated_at: generatedAt,
    analytics: {
      periods: {
        day: { daily: [{ date: "2026-07-07", tokens: 4200, cost_usd: 1.25 }] },
      },
    },
  }, "day");
  assert.equal(result.buckets.length, 24);
  assert.equal(result.buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 0);
  assert.equal(result.buckets.some((bucket) => bucket.cost_usd > 0), false);
});

test("hourly day points take precedence over a duplicate date-only aggregate", () => {
  const { api } = loadApp();
  const result = api.buildTrendBuckets({
    generated_at: "2026-07-07T12:30:00+08:00",
    analytics: {
      periods: {
        day: { daily: [
          { date: "2026-07-07", tokens: 9999 },
          { date: "2026-07-07T04:00:00+08:00", tokens: 4200 },
        ] },
      },
    },
  }, "day");
  assert.equal(result.buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 4200);
});

test("adaptive trend buckets keep sparse cost request and session metrics local", () => {
  const { api } = loadApp();
  const snapshot = {
    generated_at: "2026-07-15T12:00:00+08:00",
    analytics: { periods: { day: { daily: [
      { date: "2026-07-15T08:00:00+08:00", tokens: 9000, cost_usd: 1.25, messages: 12, sessions: 3 },
    ] } } },
  };
  const { buckets } = api.buildTrendBuckets(snapshot, "day");
  assert.equal(buckets.length, 24);
  assert.equal(buckets[8].cost_usd, 1.25);
  assert.equal(buckets[8].messages, 12);
  assert.equal(buckets[8].sessions, 3);
  for (const index of [7, 9]) {
    assert.equal(buckets[index].cost_usd, 0);
    assert.equal(buckets[index].messages, 0);
    assert.equal(buckets[index].sessions, 0);
  }
});

test("mini trend bars keep sparse nonzero values proportional", () => {
  const { api } = loadApp();
  api.state.dashboardPeriod = "week";
  const node = api.renderMiniBars({
    generated_at: "2026-07-08T12:00:00+08:00",
    analytics: {
      periods: {
        week: { daily: [
          { date: "2026-07-06", tokens: 1, token_display: "1" },
          { date: "2026-07-08", tokens: 1000, token_display: "1.0K" },
        ] },
      },
    },
  });
  const activeBars = collectByClass(node, "tokenscope-bar-column")
    .filter((column) => column.classList.contains("has-value"))
    .map((column) => findByClass(column, "tokenscope-bar").attributes.get("style"));
  assert.ok(activeBars[0].includes("height: 0.1%"), activeBars[0]);
  assert.ok(activeBars[1].includes("height: 100%"), activeBars[1]);
  assert.equal(activeBars[0].includes("height: 6px"), false, activeBars[0]);
});

test("day mini trend bars keep extremely sparse values proportional", () => {
  const { api } = loadApp();
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  api.state.dashboardPeriod = "day";
  const node = api.renderMiniBars({
    generated_at: "2026-07-08T12:00:00+08:00",
    analytics: {
      periods: {
        day: { daily: [
          { date: "2026-07-08T01:00:00+08:00", tokens: 1, token_display: "1" },
          { date: "2026-07-08T10:00:00+08:00", tokens: 1000, token_display: "1.0K" },
        ] },
      },
    },
  });
  const activeBars = collectByClass(node, "tokenscope-bar-column")
    .filter((column) => column.classList.contains("has-value"))
    .map((column) => findByClass(column, "tokenscope-bar").attributes.get("style"));
  assert.ok(activeBars[0].includes("height: 0.1%"), activeBars[0]);
  assert.ok(activeBars[1].includes("height: 100%"), activeBars[1]);
  assert.ok(
    styles.includes(".tokenscope-bar-column.has-value .tokenscope-bar {\n  min-height: 1px;"),
    "nonzero bars should use a one-pixel visual floor without changing percentage height",
  );
});

test("week month and all trend axes use their own bucket rules", () => {
  const { api } = loadApp();
  const week = api.buildTrendBuckets({
    generated_at: "2026-07-08T12:00:00+08:00",
    analytics: { periods: { week: { daily: [{ date: "2026-07-06", tokens: 100 }] } } },
  }, "week");
  assert.equal(JSON.stringify(week.buckets.map((bucket) => bucket.label)), JSON.stringify(["Thu", "Fri", "Sat", "Sun", "Mon", "Tue", "Wed"]));

  const february = api.buildTrendBuckets({
    generated_at: "2026-02-10T12:00:00+08:00",
    analytics: { periods: { month: { daily: [{ date: "2026-02-01", tokens: 100 }] } } },
  }, "month");
  assert.equal(february.buckets.length, 30);
  assert.equal(february.buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 100);
  assert.ok(february.buckets.some((bucket) => bucket.full === "2026-02-01"));
  const monthLabels = Array.from(february.buckets.map((bucket) => bucket.label).filter(Boolean));
  assert.equal(monthLabels.length, 7);
  assert.ok(monthLabels[0].includes("Jan"), monthLabels.join(","));
  assert.ok(monthLabels.some((label) => label.includes("Feb") && label.includes("1")), monthLabels.join(","));
  assert.ok(monthLabels[monthLabels.length - 1].includes("Feb"), monthLabels.join(","));

  const all = api.buildTrendBuckets({
    generated_at: "2026-07-10T12:00:00+08:00",
    analytics: { periods: { all: { daily: [
      { date: "2026-01-01", tokens: 100 },
      { date: "2026-03-01", tokens: 200 },
      { date: "2026-07-01", tokens: 300 },
      { date: "2026-07-20", tokens: 999 },
    ] } } },
  }, "all");
  assert.ok(all.className.includes("is-all-months"), all.className);
  assert.equal(all.buckets.length, 7);
  assert.equal(all.buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 600);
});

test("week and month charts ignore data outside the visible windows", () => {
  const { api } = loadApp();
  const week = api.buildTrendBuckets({
    generated_at: "2026-07-08T12:00:00+08:00",
    analytics: { periods: { week: { daily: [
      { date: "2026-07-01", tokens: 700 },
      { date: "2026-07-08", tokens: 300 },
    ] } } },
  }, "week");
  assert.equal(week.buckets.length, 7);
  assert.equal(week.buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 300);
  assert.equal(week.buckets[6].tokens, 300);
  assert.equal(week.buckets[6].full, "2026-07-08");
  assert.equal(week.buckets.some((bucket) => bucket.full === "2026-07-01"), false);

  const month = api.buildTrendBuckets({
    generated_at: "2026-02-10T12:00:00+08:00",
    analytics: { periods: { month: { daily: [
      { date: "2026-01-11", tokens: 2000 },
      { date: "2026-02-10", tokens: 1000 },
    ] } } },
  }, "month");
  assert.equal(month.buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 1000);
  assert.equal(month.buckets.some((bucket) => bucket.full === "2026-01-11"), false);
  assert.ok(month.buckets.some((bucket) => bucket.full === "2026-02-10"));
});

test("all trend buckets switch from days to months quarters and years near 48 buckets", () => {
  const { api } = loadApp();

  const shortAll = api.buildTrendBuckets({
    generated_at: "2026-07-10T12:00:00+08:00",
    analytics: { periods: { all: { daily: [
      { date: "2026-06-01", tokens: 100 },
      { date: "2026-07-01", tokens: 200 },
    ] } } },
  }, "all");
  assert.ok(shortAll.className.includes("is-all-days"), shortAll.className);
  assert.equal(shortAll.buckets.length, 40);
  assert.equal(last(shortAll.buckets).full, "2026-07-10");

  const monthly = api.buildTrendBuckets({
    generated_at: "2026-07-10T12:00:00+08:00",
    analytics: { periods: { all: { daily: [
      { date: "2025-01-01", tokens: 100 },
      { date: "2026-07-01", tokens: 200 },
    ] } } },
  }, "all");
  assert.ok(monthly.className.includes("is-all-months"), monthly.className);
  assert.equal(monthly.buckets.length, 19);

  const quarterly = api.buildTrendBuckets({
    generated_at: "2026-07-10T12:00:00+08:00",
    analytics: { periods: { all: { daily: [
      { date: "2020-01-01", tokens: 100 },
      { date: "2025-03-01", tokens: 200 },
    ] } } },
  }, "all");
  assert.ok(quarterly.className.includes("is-all-quarters"), quarterly.className);
  assert.equal(quarterly.buckets.length, 27);
  assert.equal(last(quarterly.buckets).key, "2026-Q3");
  assert.ok(quarterly.buckets[0].full.includes(new Intl.DateTimeFormat("en-US", { month: "short" }).format(new Date(2020, 0, 1))));

  const yearly = api.buildTrendBuckets({
    generated_at: "2026-07-10T12:00:00+08:00",
    analytics: { periods: { all: { daily: [
      { date: "2010-01-01", tokens: 100 },
      { date: "2025-01-01", tokens: 200 },
    ] } } },
  }, "all");
  assert.ok(yearly.className.includes("is-all-years"), yearly.className);
  assert.equal(yearly.buckets.length, 17);
  const yearlyLabels = yearly.buckets.map((bucket) => bucket.label).filter(Boolean);
  assert.ok(yearlyLabels.length <= 7, yearlyLabels.join(","));
  assert.equal(yearlyLabels[0], "2010");
  assert.equal(last(yearlyLabels), "2026");

  const groupedYears = api.buildTrendBuckets({
    generated_at: "2026-07-10T12:00:00+08:00",
    analytics: { periods: { all: { daily: [
      { date: "1970-01-01", tokens: 100 },
      { date: "2026-01-01", tokens: 200 },
    ] } } },
  }, "all");
  assert.ok(groupedYears.className.includes("is-all-year-groups"), groupedYears.className);
  assert.ok(groupedYears.buckets.length > 0, "expected grouped year buckets");
  assert.ok(groupedYears.buckets.length <= 48, String(groupedYears.buckets.length));
  assert.ok(groupedYears.buckets.map((bucket) => bucket.label).filter(Boolean).length <= 7);
  assert.equal(groupedYears.buckets.reduce((sum, bucket) => sum + bucket.tokens, 0), 300);
});

test("all trend axis adapts labels to short and long month spans", () => {
  const { api } = loadApp();
  const shortMonths = api.buildTrendBuckets({
    generated_at: "2026-07-16T12:00:00+08:00",
    analytics: { periods: { all: { daily: [
      { date: "2026-04-01", tokens: 100 },
      { date: "2026-07-01", tokens: 200 },
    ] } } },
  }, "all");
  assert.ok(shortMonths.className.includes("is-all-months"), shortMonths.className);
  assert.equal(
    JSON.stringify(shortMonths.buckets.map((bucket) => bucket.label)),
    JSON.stringify(["Apr", "May", "Jun", "Jul"]),
  );

  const longMonths = api.buildTrendBuckets({
    generated_at: "2026-07-16T12:00:00+08:00",
    analytics: { periods: { all: { daily: [
      { date: "2024-01-01", tokens: 100 },
      { date: "2026-07-01", tokens: 200 },
    ] } } },
  }, "all");
  const labels = longMonths.buckets.map((bucket) => bucket.label).filter(Boolean);
  assert.ok(labels.length >= 4 && labels.length <= 7, labels.join(","));
  assert.match(labels[0], /Jan.*24|24.*Jan/);
  assert.match(last(labels), /Jul.*26|26.*Jul/);
});

test("dashboard presentation signature changes immediately with language", () => {
  const { api } = loadApp();
  const snapshot = {
    tokens: {},
    analytics: { periods: { week: { range: "7D", stats: {}, daily: [] } } },
  };
  api.state.settings = { language: "en", visual_design: "default", visual_theme: "default" };
  const english = api.dashboardPresentationSignature(snapshot);
  api.state.settings = { language: "zh", visual_design: "default", visual_theme: "default" };
  const chinese = api.dashboardPresentationSignature(snapshot);
  assert.notEqual(chinese, english);
});

test("large currency values stay compact while preserving exact accessible text", () => {
  const { api } = loadApp();
  assert.equal(api.formatCurrency(104817.57), "$105K");
  assert.equal(api.formatCurrency(null, "$104.8K"), "$105K");
  assert.equal(api.formatCurrencyExact(null, "$104.8K"), "$104,800.00");

  const section = api.renderCostDonut([
    { name: "gpt5.5", display_name: "gpt5.5", cost_usd: 104817.57, has_pricing: true },
  ]);
  const total = findByClass(section, "tokenscope-donut-total");
  assert.equal(collectText(total), "$105K");
  assert.equal(total.attributes.get("title"), "$104,817.57");
  const fontSize = Number.parseFloat(total.attributes.get("style").match(/font-size:\s*([\d.]+)/)?.[1]);
  assert.ok(fontSize <= 17, total.attributes.get("style"));
});

test("legacy tokens strip keeps classic cells without Tokenscope hero", () => {
  const { api, context } = loadApp();
  const region = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="tokens-strip"]' ? region : new FakeElement();
  api.state.settings = { visual_theme: "legacy" };
  api.renderTokensStrip({
    today: { display: "1.00M", cost_display: "$1.00" },
    seven_day: { display: "7.00M", cost_display: "$7.00" },
    all_time: { display: "99.00M", cost_display: "$99.00" },
  }, []);
  assert.equal(findByClass(region, "tokenscope-hero"), null);
  assert.equal(collectByClass(region, "tokens-cell").length, 3);
});

test("localized dashboard labels use current language", () => {
  const { api, context } = loadApp();
  api.state.settings = { language: "zh" };
  const tabs = api.renderDashboardPeriodTabs();
  assert.equal(tabs.attributes.get("aria-label"), "用量周期");
  const cost = api.renderCostDonut([]);
  assert.ok(collectText(cost).includes("按模型统计费用"), collectText(cost));
  api.state.dashboardPeriod = "week";
  const bars = api.renderMiniBars({
    generated_at: "2026-07-12T12:00:00+08:00",
    analytics: {
      periods: {
        week: {
          daily: [
            { date: "2026-07-06", tokens: 100, token_display: "100" },
            { date: "2026-07-07", tokens: 200, token_display: "200" },
          ],
        },
      },
    },
  });
  const labels = collectByClass(bars, "tokenscope-bar-label").map((item) => collectText(item)).filter(Boolean);
  assert.deepEqual(labels, Array.from({ length: 7 }, (_, index) => new Intl.DateTimeFormat("zh-CN", { weekday: "short" }).format(new Date(2026, 6, 6 + index))));
  assert.equal(api.quotaSemanticsLabel({ language: "zh", plan_value_semantics: "remaining" }), "剩余");
  assert.equal(api.quotaSemanticsLabel({ language: "zh", plan_value_semantics: "used" }), "已用");

  const region = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="home-heatmap"]' ? region : new FakeElement();
  api.state.settings = { language: "zh", home_heatmap_enabled: true };
  api.renderHomeHeatmap({
    generated_at: "2026-07-07T12:00:00Z",
    heatmap: {
      range: "365D",
      days: [
        { date: "2026-06-30", tokens: 0, token_display: "0", cost_display: "$0.00", level: 0 },
        { date: "2026-07-01", tokens: 1000, token_display: "1K", cost_display: "$0.01", level: 1 },
      ],
    },
  });
  const months = collectByClass(region, "heatmap-week").map((item) => item.dataset.month).filter(Boolean);
  assert.ok(months.includes(new Intl.DateTimeFormat("zh-CN", { month: "short" }).format(new Date("2026-06-30T00:00:00"))), months.join(","));
  assert.equal(months.includes("Jun"), false, months.join(","));

  api.state.settings = { language: "ja" };
  const jaWeek = api.renderMiniBars({
    generated_at: "2026-07-08T12:00:00+08:00",
    analytics: { periods: { week: { daily: [{ date: "2026-07-06", tokens: 100, token_display: "100" }] } } },
  });
  const jaWeekLabels = collectByClass(jaWeek, "tokenscope-bar-label").map((item) => collectText(item)).filter(Boolean);
  assert.deepEqual(jaWeekLabels, Array.from({ length: 7 }, (_, index) => new Intl.DateTimeFormat("ja-JP", { weekday: "short" }).format(new Date(2026, 6, 2 + index))));

  api.state.dashboardPeriod = "all";
  const jaAll = api.renderMiniBars({
    generated_at: "2026-07-08T12:00:00+08:00",
    analytics: { periods: { all: { daily: [
      { date: "2026-01-01", tokens: 100, token_display: "100" },
      { date: "2026-03-01", tokens: 100, token_display: "100" },
      { date: "2026-07-01", tokens: 100, token_display: "100" },
    ] } } },
  });
  const jaMonths = collectByClass(jaAll, "tokenscope-bar-label").map((item) => collectText(item)).filter(Boolean);
  assert.ok(jaMonths.includes(new Intl.DateTimeFormat("ja-JP", { month: "short" }).format(new Date(2026, 0, 1))), jaMonths.join(","));
  assert.equal(jaMonths.includes("Jan"), false, jaMonths.join(","));
});

test("tokenscope locale patches avoid English fallback in public languages", () => {
  const { api } = loadApp();
  const keys = [
    "action.screenshot",
    "tokens.cachedPercent",
    "breakdown.mcpSessions",
    "breakdown.mcpCalls",
    "breakdown.noMcpCalls",
    "quotaSemantics.used",
    "quotaSemantics.remaining",
    "settings.integrations",
    "settings.thresholdHelp",
    "settings.iconMotion",
    "settings.iconShake",
    "settings.iconShakeHelp",
    "settings.speedCurve",
    "settings.speedCurveHelp",
    "settings.resetCurve",
    "settings.previewCurve",
    "settings.stopPreview",
    "settings.previewCurveHelp",
    "providerHint.kimi_code",
    "settings.keepOnDesktop",
    "settings.keepOnDesktopHelp",
    "settings.launchAtLogin",
    "settings.launchAtLoginHelp",
    "liveRate.noData",
    "liveRate.stale",
    "liveRate.unavailable",
    "toast.screenshotCopied",
  ];
  for (const { value } of api.MENUBAR_LANGUAGES) {
    if (value === "en") continue;
    for (const key of keys) {
      assert.notEqual(api.I18N[value]?.[key], api.I18N.en[key], `${value} ${key}`);
    }
  }
});

test("settings drawer renders AntiGravity manual controls and diagnostics command", () => {
  const { api, context } = loadApp();
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? drawer : new FakeElement();
  const settings = {
    theme: "dark",
    title_mode: "plan",
    width_mode: "short",
    plan_value_semantics: "used",
    plan_short_selection: { provider: "antigravity", quota: "five_hour" },
    plan_long_selections: [{ provider: "antigravity", quota: "five_hour" }],
    provider_order: ["claude_code", "codex", "antigravity"],
    visible_providers: ["claude_code", "codex", "antigravity"],
    refresh_seconds: 300,
    warning_percent: 68,
    critical_percent: 92,
    plan_claude_api_mode: "off",
    plan_antigravity_base_url: "https://127.0.0.1:27015",
    plan_antigravity_csrf_token_set: true,
    plan_antigravity_local_discovery: true,
    status_icon_animation_enabled: false,
    surface_mode: "desktop_floating",
    launch_at_login: true,
  };
  api.renderSettingsDrawer(settings);
  const text = collectText(drawer);
  assert.ok(text.includes("AntiGravity base URL"), text);
  assert.ok(text.includes("AntiGravity CSRF"), text);
  assert.ok(text.includes("Clear AntiGravity CSRF"), text);
  assert.ok(text.includes("Open diagnostics"), text);
  assert.ok(text.includes("Claude API mode"), text);
  assert.ok(text.includes("Status Icon Motion"), text);
  assert.ok(text.includes("Keep on desktop"), text);
  assert.ok(text.includes("Launch at login"), text);
  assert.equal(text.includes("System follows macOS appearance"), false, text);
  assert.equal(text.includes("The header refresh button reports local usage"), false, text);
  assert.equal(findByDataset(drawer, "setting", "plan_antigravity_base_url")?.attributes.get("type"), "url");
  assert.equal(findByDataset(drawer, "setting", "plan_antigravity_csrf_token")?.attributes.get("type"), "password");
  assert.equal(findByDataset(drawer, "setting", "home_heatmap_enabled")?.className.includes("settings-switch"), true);
  assert.equal(findByDataset(drawer, "setting", "status_icon_animation_enabled")?.className.includes("settings-switch"), true);
  assert.equal(findByDataset(drawer, "setting", "surface_mode")?.className.includes("settings-switch"), true);
  assert.equal(findByDataset(drawer, "setting", "launch_at_login")?.className.includes("settings-switch"), true);
  assert.equal(findByDataset(drawer, "setting", "plan_antigravity_local_discovery")?.className.includes("settings-switch"), true);
  const appearanceCard = findByClass(drawer, "appearance-settings-card");
  assert.ok(appearanceCard);
  assert.ok(findByDataset(appearanceCard, "setting", "theme"));
  assert.ok(findByDataset(appearanceCard, "setting", "visual_design"));
  assert.ok(findByDataset(appearanceCard, "setting", "visual_theme"));
  assert.ok(findByDataset(appearanceCard, "setting", "language"));
  assert.ok(findByDataset(appearanceCard, "setting", "status_icon_animation_enabled"));
  assert.ok(findByDataset(appearanceCard, "setting", "launch_at_login"));
  const activeStatusOption = findByDataset(drawer, "statusMode", "plan");
  assert.ok(activeStatusOption?.classList.contains("is-active"));
  assert.ok(findByClass(activeStatusOption, "settings-radio"));
  assert.equal(findByDataset(drawer, "role", "status-plan-quota")?.className.includes("settings-choice-input"), true);
  assert.ok(findByClass(drawer, "quota-semantics-row"));
  const integrations = findByDataset(drawer, "settingsDisclosure", "integrations");
  assert.equal(integrations?.tagName, "DETAILS");
  assert.equal(integrations?.hasAttribute("open"), false);
  assert.equal(findByDataset(integrations, "setting", "status_icon_animation_enabled"), null);
  assert.equal(findByDataset(integrations, "settingsSubDisclosure", "icon-motion-curve")?.hasAttribute("open"), false);
  assert.equal(findByDataset(integrations, "settingsSubDisclosure", "icon-color-scale")?.hasAttribute("open"), false);
  const providerRow = collectByDataset(drawer, "providerOrderRow")[0];
  assert.equal(providerRow?.attributes.get("draggable"), "true");
  assert.equal(providerRow?.dataset.providerDrag, providerRow?.dataset.providerOrderRow);
  assert.equal(findByClass(providerRow, "provider-drag-handle")?.hasAttribute("draggable"), false);
  assert.equal(findByDataset(drawer, "setting", "refresh_seconds")?.attributes.get("max"), "86400");
  assert.ok(findByDataset(drawer, "action", "open-diagnostics"));
  assert.ok(findByDataset(drawer, "action", "clear-antigravity-csrf"));

  api.state.integrationsOpen = true;
  api.renderSettingsDrawer(Object.assign({}, settings, {
    title_mode: "token",
    token_long_metrics: ["today_tokens"],
  }));
  assert.equal(findByDataset(drawer, "settingsDisclosure", "integrations")?.hasAttribute("open"), true);
  assert.equal(findByDataset(drawer, "role", "status-token-metric")?.className.includes("settings-choice-input"), true);

  const surfaceControl = new FakeElement("input");
  surfaceControl.dataset.setting = "surface_mode";
  surfaceControl.type = "checkbox";
  surfaceControl.checked = true;
  assert.equal(api.settingsValueFromControl(surfaceControl), "desktop_floating");
  surfaceControl.checked = false;
  assert.equal(api.settingsValueFromControl(surfaceControl), "popover");
});

test("integration color scale uses the available icon heat quota", () => {
  const { api, context } = loadApp();
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? drawer : new FakeElement();
  api.state.snapshot = {
    plans: [{
      provider: "codex",
      display_name: "Codex",
      status: "supported",
      quotas: [{ key: "seven_day", label: "Weekly", used_percent: 35 }],
    }],
  };
  const settings = {
    visual_theme: "default",
    title_mode: "token",
    width_mode: "short",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens"],
    status_icon_heat_quota_selection: { provider: "codex", quota: "seven_day" },
    provider_order: ["codex"],
    visible_providers: ["codex"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
  };

  api.renderSettingsDrawer(settings);

  const text = collectText(drawer);
  const quotaSelection = findByDataset(drawer, "setting", "status_icon_heat_quota_selection");
  assert.ok(quotaSelection);
  assert.equal(quotaSelection.value, "codex|seven_day");
  assert.equal(text.includes("Icon heat quota"), true, text);
  assert.equal(findByDataset(drawer, "setting", "status_icon_animation_enabled")?.className.includes("settings-switch"), true);
  assert.equal(JSON.stringify(api.state.settings.status_icon_heat_quota_selection), JSON.stringify({ provider: "codex", quota: "seven_day" }));
});

test("disabled quota color keeps its settings controls available", () => {
  const { api, context } = loadApp();
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? drawer : new FakeElement();
  const settings = {
    theme: "dark",
    visual_theme: "default",
    title_mode: "token",
    width_mode: "short",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens"],
    status_icon_heat_enabled: false,
    status_icon_heat_color_mode: "theme",
    status_icon_heat_quota_selection: { provider: "auto", quota: "auto" },
    status_icon_animation_enabled: true,
    provider_order: ["claude_code", "codex", "antigravity"],
    visible_providers: ["claude_code", "codex", "antigravity"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
  };

  api.renderSettingsDrawer(settings);

  const toggle = findByDataset(drawer, "setting", "status_icon_animation_enabled");
  assert.ok(toggle, "expected icon animation toggle");
  assert.equal(toggle.hasAttribute("checked"), true);
  assert.equal(toggle.hasAttribute("disabled"), false);
  assert.equal(toggle.className.includes("settings-switch"), true);
  const colorMode = findByDataset(drawer, "setting", "status_icon_heat_color_mode");
  assert.ok(colorMode);
  assert.equal(colorMode.hasAttribute("disabled"), true);
  assert.ok(findByClass(drawer, "status-icon-heat-dependent"));
  const text = collectText(drawer);
  assert.ok(text.includes("Status Icon Motion"), text);
  assert.ok(text.includes("Speed follows live TPM."), text);

  settings.status_icon_animation_enabled = false;
  const offDrawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? offDrawer : new FakeElement();
  api.renderSettingsDrawer(settings);
  assert.equal(findByDataset(offDrawer, "setting", "status_icon_animation_enabled")?.hasAttribute("checked"), false);

  // Settings saved before this toggle existed have no key at all; the popover
  // must read that as animation off, matching the Go-side opt-in default.
  delete settings.status_icon_animation_enabled;
  const legacyDrawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? legacyDrawer : new FakeElement();
  api.renderSettingsDrawer(settings);
  assert.equal(findByDataset(legacyDrawer, "setting", "status_icon_animation_enabled")?.hasAttribute("checked"), false);
});

test("icon animation toggle persists through the generic checkbox path", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  api.state.settings = {
    schema_version: 11,
    status_icon_heat_enabled: true,
    status_icon_animation_enabled: true,
  };
  const toggle = new context.HTMLInputElement("input");
  toggle.type = "checkbox";
  toggle.checked = false;
  toggle.dataset.setting = "status_icon_animation_enabled";

  await api.persistControlSetting(toggle);

  assert.equal(api.state.__savedSettings.status_icon_animation_enabled, false);
  // The PUT carries the whole object, so the stored schema version rides along
  // and the backend can tell a deliberate opt-out from a pre-toggle file.
  assert.equal(api.state.__savedSettings.schema_version, 11);
  assert.equal(api.state.__savedSettings.status_icon_heat_enabled, true);
});

test("legacy settings drawer preserves an unavailable icon heat quota as a disabled fallback", () => {
  const { api, context } = loadApp();
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? drawer : new FakeElement();
  const settings = {
    visual_theme: "legacy",
    title_mode: "token",
    width_mode: "short",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens"],
    status_icon_heat_quota_selection: { provider: "codex", quota: "code_review" },
    provider_order: ["codex"],
    visible_providers: ["codex"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
  };

  api.renderSettingsDrawer(settings);

  const text = collectText(drawer);
  const quotaSelect = findByDataset(drawer, "setting", "status_icon_heat_quota_selection");
  assert.equal(quotaSelect?.value, "codex|code_review");
  const unavailable = quotaSelect?.children.find((option) => option.attributes.get("value") === "codex|code_review");
  assert.equal(unavailable?.hasAttribute("disabled"), true);
  assert.equal(text.includes("Icon heat quota"), true, text);
  assert.equal(text.includes("unavailable; using Auto"), true, text);
  assert.equal(findByDataset(drawer, "setting", "status_icon_animation_enabled")?.className.includes("settings-switch"), true);
  assert.equal(JSON.stringify(api.state.settings.status_icon_heat_quota_selection), JSON.stringify({ provider: "codex", quota: "code_review" }));
});

test("settings drawer renders language selector and localized labels", () => {
  const { api, context } = loadApp();
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? drawer : new FakeElement();

  const settings = {
    theme: "light",
    visual_theme: "random",
    language: "zh",
    title_mode: "token",
    width_mode: "short",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens", "seven_day_tokens"],
    provider_order: ["claude_code", "codex", "antigravity"],
    visible_providers: ["claude_code", "codex", "antigravity"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
    plan_claude_api_mode: "off",
    plan_antigravity_local_discovery: true,
    home_heatmap_enabled: true,
  };
  api.renderSettingsDrawer(settings);

  const text = collectText(drawer);
  assert.ok(text.includes("外观"), text);
  assert.ok(text.includes("语言"), text);
  assert.ok(text.includes("界面样式"), text);
  assert.ok(text.includes("菜单栏显示"), text);
  assert.ok(text.includes("菜单栏图标动态"), text);
  assert.ok(text.includes("多提供方"), text);
  assert.ok(text.includes("ChatGPT 订阅"), text);
  assert.ok(text.includes("默认隐藏"), text);
  assert.ok(text.includes("显示数值"), text);
  assert.equal(text.includes("外观模式可跟随 macOS"), false, text);
  assert.equal(text.includes("顶部刷新按钮会在后台上报本地用量"), false, text);
  assert.ok(text.includes("已用警告"), text);
  assert.equal(text.includes("告警颜色始终按已用额度计算"), false, text);
  assert.ok(text.includes("繁體中文"), text);
  assert.ok(text.includes("한국어"), text);
  assert.ok(text.includes("Español"), text);
  assert.equal(text.includes("Hidden by default"), false, text);
  assert.equal(text.includes("ChatGPT subscription"), false, text);
  assert.equal(text.includes("Status Bar Display"), false, text);
  assert.equal(findByDataset(drawer, "setting", "home_heatmap_enabled")?.className.includes("settings-switch"), true);
  assert.equal(findByDataset(drawer, "setting", "status_icon_animation_enabled")?.className.includes("settings-switch"), true);
  assert.equal(findByDataset(drawer, "setting", "surface_mode")?.className.includes("settings-switch"), true);
  assert.equal(findByDataset(drawer, "setting", "language")?.value, "zh");
  assert.equal(api.languageId({ language: "jp" }), "ja");
  assert.equal(api.languageId({ language: "zh-TW" }), "zh-hant");
  assert.equal(api.languageId({ language: "ko-KR" }), "ko");
  assert.equal(api.languageId({ language: "pt-BR" }), "pt");
  assert.equal(api.MENUBAR_LANGUAGES.map((item) => item.value).join(","), "en,zh,zh-hant,ja,ko,es,fr,de,pt,ru,it");
});

test("opening settings from scrolled home resets the body scroll", () => {
  const { api, context } = loadApp();
  const body = new FakeElement("div");
  body.className = "menubar-body";
  body.dataset.region = "body-scroll";
  body.scrollTop = 420;
  body.scrollLeft = 12;
  const drawer = new FakeElement("section");
  drawer.className = "settings-drawer hidden";
  drawer.dataset.region = "settings";
  drawer.scrollTop = 80;
  const panel = new FakeElement("section");
  panel.className = "menubar-panel";
  const button = new FakeElement("button");
  button.dataset.action = "settings";
  context.document.querySelector = (selector) => {
    if (selector === '[data-region="settings"]') return drawer;
    if (selector === '[data-region="body-scroll"]') return body;
    if (selector === ".menubar-panel") return panel;
    if (selector === '[data-action="settings"]') return button;
    return null;
  };

  api.setDrawerOpen(true);

  assert.equal(body.scrollTop, 0);
  assert.equal(body.scrollLeft, 0);
  assert.equal(drawer.scrollTop, 0);
  assert.equal(drawer.classList.contains("hidden"), false);
  assert.equal(drawer.attributes.get("aria-hidden"), "false");
  assert.equal(drawer.hasAttribute("inert"), false);
  assert.equal(panel.classList.contains("is-settings-open"), true);
  assert.equal(button.attributes.get("aria-pressed"), "true");
});

test("copy full screenshot keeps the visible surface in place while busy", () => {
  const { api, context, timers } = loadApp();
  const body = new FakeElement("div");
  body.className = "menubar-body";
  body.dataset.region = "body-scroll";
  body.scrollTop = 360;
  body.scrollLeft = 18;
  const drawer = new FakeElement("section");
  drawer.className = "settings-drawer";
  drawer.dataset.region = "settings";
  drawer.scrollTop = 240;
  drawer.scrollLeft = 7;
  const panel = new FakeElement("section");
  panel.className = "menubar-panel is-settings-open";
  const settingsButton = new FakeElement("button");
  settingsButton.dataset.action = "settings";
  settingsButton.setAttribute("aria-pressed", "true");
  const screenshotButton = new FakeElement("button");
  screenshotButton.dataset.action = "copy-screenshot";
  const toast = new FakeElement("div");
  toast.dataset.region = "toast";
  toast.className = "settings-toast hidden";
  const actions = [];
  context.window.webkit = {
    messageHandlers: {
      decadeAction: {
        postMessage: (message) => actions.push(message),
      },
    },
  };
  context.document.querySelector = (selector) => {
    if (selector === '[data-region="body-scroll"]') return body;
    if (selector === '[data-region="settings"]') return drawer;
    if (selector === ".menubar-panel") return panel;
    if (selector === '[data-action="settings"]') return settingsButton;
    if (selector === '[data-action="copy-screenshot"]') return screenshotButton;
    if (selector === '[data-region="toast"]') return toast;
    return null;
  };
  api.state.drawerOpen = true;
  api.state.integrationsOpen = true;
  api.state.iconMotionCurveOpen = true;
  api.state.iconColorScaleOpen = true;
  api.state.popoverVisible = true;

  api.copyFullScreenshot();
  api.copyFullScreenshot();

  assert.equal(JSON.stringify(actions), JSON.stringify([{ action: "copy_full_screenshot:1" }]));
  assert.equal(api.state.drawerOpen, true);
  assert.equal(body.scrollTop, 360);
  assert.equal(body.scrollLeft, 18);
  assert.equal(drawer.scrollTop, 240);
  assert.equal(drawer.scrollLeft, 7);
  assert.equal(drawer.classList.contains("hidden"), false);
  assert.equal(panel.classList.contains("is-settings-open"), true);
  assert.equal(settingsButton.attributes.get("aria-pressed"), "true");
  assert.equal(screenshotButton.classList.contains("is-loading"), true);
  assert.equal(screenshotButton.attributes.get("aria-busy"), "true");
  assert.equal(screenshotButton.hasAttribute("disabled"), true);
  assert.equal(api.state.screenshotRestore.integrationsOpen, true);
  assert.equal(api.state.screenshotRestore.iconMotionCurveOpen, true);
  assert.equal(api.state.screenshotRestore.iconColorScaleOpen, true);

  api.finishScreenshotCopy(true, { seq: 1 });

  assert.equal(api.state.drawerOpen, true);
  assert.equal(api.state.integrationsOpen, true);
  assert.equal(api.state.iconMotionCurveOpen, true);
  assert.equal(api.state.iconColorScaleOpen, true);
  assert.equal(drawer.classList.contains("hidden"), false);
  assert.equal(panel.classList.contains("is-settings-open"), true);
  assert.equal(settingsButton.attributes.get("aria-pressed"), "true");
  assert.equal(body.scrollTop, 360);
  assert.equal(body.scrollLeft, 18);
  assert.equal(drawer.scrollTop, 240);
  assert.equal(drawer.scrollLeft, 7);
  assert.equal(screenshotButton.classList.contains("is-loading"), false);
  assert.equal(screenshotButton.hasAttribute("aria-busy"), false);
  assert.equal(screenshotButton.hasAttribute("disabled"), true);
  assert.ok(screenshotButton.innerHTML.includes("M20 6"), "success should replace the camera with a check icon");
  assert.equal(toast.classList.contains("hidden"), false);

  api.copyFullScreenshot();
  assert.equal(JSON.stringify(actions), JSON.stringify([{ action: "copy_full_screenshot:1" }]), "success feedback should block immediate re-clicks");

  timers.find((timer) => timer.delay === 1600)?.fn();
  assert.equal(screenshotButton.hasAttribute("disabled"), false);
  assert.ok(screenshotButton.innerHTML.includes("A2.8 2.8"), "success icon should restore to the camera after the feedback delay");

  toast.classList.add("hidden");
  api.copyFullScreenshot();
  assert.equal(actions.length, 2);
  assert.equal(actions[1].action, "copy_full_screenshot:2");
  api.stopPopoverTimers();
  assert.notEqual(api.state.screenshotTimer, null, "hiding should keep the native screenshot request in flight");
  assert.notEqual(api.state.screenshotRestore, null, "hiding should preserve capture layout state until native completion");
  assert.equal(screenshotButton.classList.contains("is-loading"), true);
  assert.equal(screenshotButton.hasAttribute("disabled"), true);

  api.finishScreenshotCopy(true, { seq: 1 });
  assert.notEqual(api.state.screenshotTimer, null, "stale screenshot completions should be ignored");
  assert.equal(screenshotButton.classList.contains("is-loading"), true, "stale completions should not clear the active loading state");

  api.finishScreenshotCopy(true, { seq: 2, suppressFeedback: true });
  assert.equal(api.state.screenshotTimer, null);
  assert.equal(api.state.screenshotRestore, null);
  assert.equal(screenshotButton.classList.contains("is-loading"), false);
  assert.equal(screenshotButton.hasAttribute("disabled"), false);
  assert.ok(screenshotButton.innerHTML.includes("A2.8 2.8"), "hidden completion should restore the camera without replaying success");
  assert.equal(toast.classList.contains("hidden"), true, "hidden completion should not replay a toast");
});

test("native screenshot bridge captures an offscreen clone without mutating visible scroll state", () => {
  const source = readFileSync(new URL("../../internal/platform/macos/popover_darwin.m", import.meta.url), "utf8");
  assert.ok(source.includes("clone.dataset.decadeScreenshotClone = '1';"), "native screenshot should create an isolated clone");
  assert.ok(source.includes("snapshotConfig.rect = NSMakeRect(x, y, width, height);"), "native snapshot should target the clone rectangle");
  assert.ok(source.includes("if (clone) clone.remove();"), "native restore should remove the screenshot clone");
  assert.ok(source.includes("var cloneY = Math.ceil(Math.max(panelRect.height, 600) + 32);"), "native screenshot clone should live below the visible panel");
  assert.ok(source.includes("viewWidth: width"), "native screenshot should keep the original viewport width");
  assert.equal(source.includes("root.dataset.screenshotting = '1';"), false, "native screenshot should not mutate the visible panel state");
  assert.equal(source.includes("root.style.setProperty('--decade-screenshot-panel-height'"), false, "native screenshot should not freeze the visible panel height");
  assert.equal(source.includes("root.style.setProperty('--decade-screenshot-body-height'"), false, "native screenshot should not freeze the visible body height");
  assert.ok(source.includes("root.style.removeProperty('--decade-screenshot-panel-height');"), "native cleanup should still clear any stale panel-height residue");
  assert.ok(source.includes("copyFullScreenshotToPasteboardForWebView:(WKWebView *)sourceWebView seq:(NSInteger)seq"), "native capture should retain the initiating WebView and screenshot sequence");
  assert.ok(source.includes("[self_ dispatchScreenshotResult:ok seq:seq toWebView:web];"), "native completion should return to the initiating WebView with the matching screenshot sequence");
  assert.ok(source.includes("[self dispatchScreenshotResult:NO seq:seq toWebView:sourceWebView];"), "native busy rejection should answer instead of silently timing out");
  assert.ok(source.includes("if ([action hasPrefix:@\"copy_full_screenshot\"])"), "native bridge should accept sequenced screenshot actions");
  assert.equal(source.includes("var originalSettingsOpen ="), false, "native screenshot should not switch screenshot semantics based on the visible settings state");
  assert.equal(source.includes("clone.classList.add('is-settings-open');"), false, "native screenshot should keep the clone on Home even when settings are open");
  assert.equal(source.includes("if (panel.classList) panel.classList.remove('is-settings-open');"), false, "native screenshot must not close visible settings");
  assert.equal(source.includes("var bodyScroll = document.querySelector('[data-region=\\\"body-scroll\\\"]');"), false, "native screenshot must not select and scroll the visible body");
  assert.equal(source.includes("window.scrollTo(0, 0);"), false, "native screenshot must not scroll the visible page");
});

test("default entry reports first paint through the native bridge before network fetches", async () => {
  const { context, documentListeners } = loadApp();
  const actions = [];
  const fetches = [];
  const settings = { theme: "system", visual_design: "default", visual_theme: "default", refresh_seconds: 300 };
  context.window.webkit = {
    messageHandlers: {
      decadeAction: {
        postMessage: (message) => actions.push(message),
      },
    },
  };
  context.fetch = async (url) => {
    fetches.push(String(url));
    return {
      ok: true,
      json: async () => String(url).includes("/api/settings")
        ? settings
        : { generated_at: new Date(0).toISOString(), settings, plans: [] },
    };
  };

  await documentListeners.DOMContentLoaded[0]();

  assert.equal(JSON.stringify(actions), JSON.stringify([{ action: "first_paint" }]));
  assert.deepEqual(fetches.slice(0, 2), ["./api/settings", "./api/snapshot"]);
});

test("hidden prewarm falls back when animation frames are suspended", async () => {
  const frames = [];
  const { context, documentListeners, timers } = loadApp({
    requestAnimationFrame: (callback) => frames.push(callback),
  });
  const actions = [];
  const fetches = [];
  const settings = { theme: "system", visual_design: "default", visual_theme: "default", refresh_seconds: 300 };
  context.window.webkit = {
    messageHandlers: {
      decadeAction: {
        postMessage: (message) => actions.push(message),
      },
    },
  };
  context.fetch = async (url) => {
    fetches.push(String(url));
    return {
      ok: true,
      json: async () => String(url).includes("/api/settings")
        ? settings
        : { generated_at: new Date(0).toISOString(), settings, plans: [] },
    };
  };

  const frameStart = frames.length;
  const timerStart = timers.length;
  const startup = documentListeners.DOMContentLoaded[0]();
  assert.deepEqual(actions, []);
  assert.deepEqual(fetches, []);
  assert.ok(frames.length > frameStart);

  const fallback = timers.slice(timerStart).find((timer) => timer.delay === 100);
  assert.ok(fallback, "bounded first-paint fallback timer should be scheduled");
  fallback.fn();
  await startup;

  assert.equal(JSON.stringify(actions), JSON.stringify([{ action: "first_paint" }]));
  assert.deepEqual(fetches.slice(0, 2), ["./api/settings", "./api/snapshot"]);

  for (let index = frameStart; index < frames.length; index += 1) {
    frames[index]();
  }
  fallback.fn();
  assert.equal(actions.length, 1);
  assert.equal(fetches.length, 2);
});

test("scrollbar visibility timers are isolated per scroll surface", () => {
  const { api, timers, cleared } = loadApp();
  const body = new FakeElement("div");
  const drawer = new FakeElement("section");

  api.markScrollingSurface(body);
  api.markScrollingSurface(drawer);
  api.markScrollingSurface(body);

  assert.equal(timers.length, 3);
  assert.deepEqual(cleared, [1]);
  assert.equal(body.classList.contains("is-scrolling"), true);
  assert.equal(drawer.classList.contains("is-scrolling"), true);

  timers[2].fn();
  assert.equal(body.classList.contains("is-scrolling"), false);
  assert.equal(drawer.classList.contains("is-scrolling"), true);
  timers[1].fn();
  assert.equal(drawer.classList.contains("is-scrolling"), false);
});

test("plan mode switch keeps visible long quota selections", () => {
  const { api } = loadApp();
  const selections = api.planLongSelectionsForModeSwitch({
    width_mode: "short",
    plan_short_selection: { provider: "auto", quota: "auto" },
    plan_long_selections: [{ provider: "auto", quota: "auto" }],
  });
  assert.equal(JSON.stringify(selections), JSON.stringify([
    { provider: "auto", quota: "seven_day" },
  ]));
});

test("plan mode switch resolves auto from snapshot and preserves five-hour", () => {
  const { api } = loadApp();
  api.state.snapshot = {
    plans: [{
      provider: "codex",
      display_name: "Codex",
      status: "supported",
      quotas: [{ key: "seven_day", used_percent: 44 }],
    }],
  };
  let selections = api.planLongSelectionsForModeSwitch({
    width_mode: "short",
    plan_short_selection: { provider: "codex", quota: "auto" },
    plan_long_selections: [{ provider: "auto", quota: "auto" }],
    provider_order: ["codex"],
    visible_providers: ["codex"],
  });
  assert.equal(JSON.stringify(selections), JSON.stringify([
    { provider: "codex", quota: "seven_day" },
  ]));

  api.state.snapshot.plans[0].quotas = [
    { key: "five_hour", used_percent: 12 },
    { key: "seven_day", used_percent: 44 },
  ];
  selections = api.planLongSelectionsForModeSwitch({
    width_mode: "short",
    plan_short_selection: { provider: "codex", quota: "five_hour" },
    plan_long_selections: [{ provider: "auto", quota: "auto" }],
    provider_order: ["codex"],
    visible_providers: ["codex"],
  });
  assert.equal(JSON.stringify(selections), JSON.stringify([
    { provider: "codex", quota: "five_hour" },
  ]));
});

test("plan mode switch preserves explicit empty long quota selections", () => {
  const { api } = loadApp();
  const selections = api.planLongSelectionsForModeSwitch({
    width_mode: "short",
    plan_short_selection: { provider: "auto", quota: "auto" },
    plan_long_selections: [],
  });
  assert.equal(JSON.stringify(selections), JSON.stringify([]));
});

test("settings plan quota picker keeps the final long quota in plan-only mode", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  api.state.settings = {
    title_mode: "plan",
    width_mode: "long",
    plan_short_selection: { provider: "auto", quota: "auto" },
    plan_long_selections: [{ provider: "codex", quota: "seven_day" }],
    provider_order: ["codex"],
    visible_providers: ["codex"],
  };

  const result = api.updatePlanQuotaSelection("codex|seven_day", false);
  assert.equal(result, false);
  assert.equal(api.state.__savedSettings, undefined);
  assert.equal(JSON.stringify(api.state.settings.plan_long_selections), JSON.stringify([{ provider: "codex", quota: "seven_day" }]));
});

test("combined plan quota picker falls back to token mode after removing the final plan", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      if (opts && opts.body) {
        state.__savedSettings = JSON.parse(opts.body);
        return { ok: true, json: async () => state.__savedSettings };
      }
      return { ok: true, json: async () => ({ generated_at: new Date().toISOString(), settings: state.settings, plans: [] }) };
    };
  `, context);
  api.state.settings = {
    title_mode: "combined",
    width_mode: "long",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens"],
    plan_short_selection: { provider: "codex", quota: "seven_day" },
    plan_long_selections: [{ provider: "codex", quota: "seven_day" }],
    provider_order: ["codex"],
    visible_providers: ["codex"],
  };

  const result = api.updatePlanQuotaSelection("codex|seven_day", false);
  assert.notEqual(result, false);
  await result;

  assert.equal(api.state.__savedSettings.title_mode, "token");
  assert.equal(api.state.__savedSettings.width_mode, "short");
  assert.equal(JSON.stringify(api.state.__savedSettings.plan_long_selections), JSON.stringify([]));
});

test("switching plan mode with multiple quotas to combined persists one quota", async () => {
  const { api, context, documentListeners } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_url, options) => {
      state.__savedSettings = JSON.parse(options.body);
      return { ok: true, json: async () => state.__savedSettings };
    };
    fetchSnapshot = async () => true;
  `, context);
  api.state.settings = {
    title_mode: "plan",
    width_mode: "long",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens"],
    plan_short_selection: { provider: "codex", quota: "seven_day" },
    plan_long_selections: [
      { provider: "codex", quota: "seven_day" },
      { provider: "claude_code", quota: "five_hour" },
    ],
    provider_order: ["codex", "claude_code"],
    visible_providers: ["codex", "claude_code"],
  };
  api.attachHandlers();
  const combined = new FakeElement("button");
  combined.dataset.statusMode = "combined";
  combined.closest = (selector) => selector === "[data-status-mode]" ? combined : null;

  documentListeners.click[0]({ target: combined });
  await new Promise((resolve) => setImmediate(resolve));

  assert.equal(api.state.__savedSettings.title_mode, "combined");
  assert.equal(JSON.stringify(api.state.__savedSettings.plan_long_selections), JSON.stringify([
    { provider: "codex", quota: "seven_day" },
  ]));
  assert.equal(JSON.stringify(api.state.settings.plan_long_selections), JSON.stringify([
    { provider: "codex", quota: "seven_day" },
  ]));
});

test("switching to plan mode keeps multiple quota selections", async () => {
  const { api, context, documentListeners } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_url, options) => {
      state.__savedSettings = JSON.parse(options.body);
      return { ok: true, json: async () => state.__savedSettings };
    };
    fetchSnapshot = async () => true;
  `, context);
  api.state.settings = {
    title_mode: "token",
    width_mode: "long",
    plan_short_selection: { provider: "codex", quota: "seven_day" },
    plan_long_selections: [
      { provider: "codex", quota: "seven_day" },
      { provider: "claude_code", quota: "five_hour" },
    ],
    provider_order: ["codex", "claude_code"],
    visible_providers: ["codex", "claude_code"],
  };
  api.attachHandlers();
  const plan = new FakeElement("button");
  plan.dataset.statusMode = "plan";
  plan.closest = (selector) => selector === "[data-status-mode]" ? plan : null;

  documentListeners.click[0]({ target: plan });
  await new Promise((resolve) => setImmediate(resolve));

  assert.equal(api.state.__savedSettings.title_mode, "plan");
  assert.equal(JSON.stringify(api.state.__savedSettings.plan_long_selections), JSON.stringify([
    { provider: "codex", quota: "seven_day" },
    { provider: "claude_code", quota: "five_hour" },
  ]));
});

test("combined token metric updates keep long width", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_, opts) => {
      state.__savedSettings = JSON.parse(opts.body);
      return { ok: true, json: async () => state.__savedSettings };
    };
  `, context);
  api.state.settings = {
    title_mode: "combined",
    width_mode: "long",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens", "seven_day_tokens"],
    plan_long_selections: [{ provider: "codex", quota: "seven_day" }],
  };

  const result = api.updateTokenMetricSelection("seven_day_tokens", false);
  assert.notEqual(result, false);
  await result;

  assert.equal(api.state.__savedSettings.title_mode, "combined");
  assert.equal(api.state.__savedSettings.width_mode, "long");
  assert.equal(JSON.stringify(api.state.__savedSettings.token_long_metrics), JSON.stringify(["today_tokens"]));
});

test("switching provider preserves explicit five-hour selection", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  vm.runInContext(`
    fetchWithTimeout = async (_url, options) => {
      state.__savedSettings = JSON.parse(options.body);
      return { ok: true, json: async () => state.__savedSettings };
    };
    fetchSnapshot = async () => true;
  `, context);
  api.state.settings = {
    plan_short_selection: { provider: "claude_code", quota: "five_hour" },
  };
  const control = new FakeElement("select");
  control.dataset.setting = "plan_short_provider";
  control.value = "codex";

  const result = api.persistControlSetting(control);
  assert.notEqual(result, false);
  await result;

  assert.equal(JSON.stringify(api.state.__savedSettings.plan_short_selection), JSON.stringify({ provider: "codex", quota: "five_hour" }));
  assert.equal(JSON.stringify(api.state.settings.plan_short_selection), JSON.stringify({ provider: "codex", quota: "five_hour" }));
});

test("context menu works from SVG meter descendants but skips controls", () => {
  const { api } = loadApp();
  const svgTarget = new FakeElement("svg");
  svgTarget.closest = (selector) => selector === ".menubar-panel" ? new FakeElement("div") : null;
  assert.equal(api.contextMenuAllowed(svgTarget), true);

  const buttonChild = new FakeElement("span");
  buttonChild.closest = (selector) => selector.includes("button") ? new FakeElement("button") : new FakeElement("div");
  assert.equal(api.contextMenuAllowed(buttonChild), false);
});

test("context menu always suppresses the native WebView menu", () => {
  const { api, documentListeners } = loadApp();
  api.attachHandlers();
  const input = new FakeElement("input");
  input.closest = (selector) => selector.includes("input") ? input : null;
  let prevented = false;

  documentListeners.contextmenu[0]({
    target: input,
    clientX: 0,
    clientY: 0,
    preventDefault: () => { prevented = true; },
  });

  assert.equal(prevented, true);
});

test("context menu detects provider card target", () => {
  const { api } = loadApp();
  const target = new FakeElement("span");
  const card = new FakeElement("article");
  card.dataset.providerId = "codex";
  target.closest = (selector) => selector === "[data-provider-card]" ? card : null;
  assert.equal(api.contextProviderFromTarget(target), "codex");
});

test("provider order drag starts from the whole non-interactive row", () => {
  const { api, documentListeners } = loadApp();
  api.attachHandlers();
  const row = new FakeElement("div");
  row.dataset.providerOrderRow = "codex";
  row.setAttribute("draggable", "true");
  const content = new FakeElement("span");
  content.closest = (selector) => {
    if (selector === "button, input, label, select") return null;
    if (selector === '[data-provider-order-row][draggable="true"]') return row;
    return null;
  };
  const transfer = {
    effectAllowed: "",
    value: "",
    setData: (_, value) => { transfer.value = value; },
  };

  documentListeners.dragstart[0]({ target: content, dataTransfer: transfer });

  assert.equal(api.state.draggingProvider, "codex");
  assert.equal(transfer.effectAllowed, "move");
  assert.equal(transfer.value, "codex");
  assert.equal(row.classList.contains("is-dragging"), true);
  assert.equal(row.attributes.get("aria-grabbed"), "true");
});

test("provider drag release cannot toggle the visibility checkbox", () => {
  const { api, documentListeners } = loadApp();
  api.attachHandlers();
  api.state.settings = {
    provider_order: ["claude_code", "codex"],
    visible_providers: ["claude_code", "codex"],
    provider_visible_base: ["claude_code", "codex"],
  };
  api.state.draggingProvider = "codex";
  api.clearProviderDragState(true);

  const input = new FakeElement("input");
  input.dataset.role = "provider-visible";
  input.value = "codex";
  input.checked = false;
  let prevented = false;
  documentListeners.click[0]({
    target: input,
    preventDefault: () => { prevented = true; },
    stopPropagation: () => {},
  });
  assert.equal(prevented, true);
  assert.equal(input.checked, true);

  const label = new FakeElement("label");
  label.className = "provider-visible-toggle";
  label.closest = (selector) => selector === ".provider-visible-toggle" ? label : null;
  label.querySelector = (selector) => selector === 'input[data-role="provider-visible"]' ? input : null;
  const labelText = new FakeElement("span");
  labelText.closest = (selector) => selector === ".provider-visible-toggle" ? label : null;
  input.checked = false;
  prevented = false;
  documentListeners.click[0]({
    target: labelText,
    preventDefault: () => { prevented = true; },
    stopPropagation: () => {},
  });
  assert.equal(prevented, true);
  assert.equal(input.checked, true);

  input.checked = false;
  documentListeners.change[0]({ target: input, preventDefault: () => {} });
  assert.equal(input.checked, true);
  assert.equal(JSON.stringify(api.state.settings.visible_providers), JSON.stringify(["claude_code", "codex"]));
});

test("provider visibility can hide and restore a provider", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = {
    provider_order: ["claude_code", "codex", "antigravity"],
    visible_providers: ["claude_code", "codex", "antigravity"],
    plan_short_selection: { provider: "codex", quota: "seven_day" },
    plan_long_selections: [{ provider: "codex", quota: "seven_day" }],
  };
  vm.runInContext(`
    fetchWithTimeout = async (_url, options) => ({ ok: true, json: async () => JSON.parse(options.body) });
    fetchSnapshot = async () => true;
  `, context);

  const hidden = api.updateProviderVisibility("codex", false);
  assert.notEqual(hidden, false);
  await hidden;
  assert.equal(JSON.stringify(api.state.settings.visible_providers), JSON.stringify(["claude_code", "antigravity"]));
  assert.equal(JSON.stringify(api.state.settings.provider_visible_base), JSON.stringify(["claude_code", "antigravity"]));
  assert.equal(api.state.settings.provider_visibility_overrides?.codex, false);
  assert.equal(JSON.stringify(api.state.settings.plan_short_selection), JSON.stringify({ provider: "auto", quota: "auto" }));
  assert.equal(JSON.stringify(api.state.settings.plan_long_selections), JSON.stringify([]));

  const restored = api.updateProviderVisibility("codex", true);
  assert.notEqual(restored, false);
  await restored;
  assert.equal(JSON.stringify(api.state.settings.visible_providers), JSON.stringify(["claude_code", "codex", "antigravity"]));
  assert.equal(JSON.stringify(api.state.settings.provider_visible_base), JSON.stringify(["claude_code", "codex", "antigravity"]));
  assert.equal(api.state.settings.provider_visibility_overrides?.codex, true);
  assert.equal(JSON.stringify(api.state.settings.plan_long_selections), JSON.stringify([]));
});

test("provider reorder keeps visibility selections and overrides intact", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = {
    provider_order: ["claude_code", "codex", "antigravity", "cursor"],
    visible_providers: ["claude_code", "codex"],
    provider_visible_base: ["claude_code", "codex"],
    provider_visibility_overrides: { codex: true, antigravity: false, cursor: false },
  };
  vm.runInContext(`
    fetchWithTimeout = async (_url, options) => ({ ok: true, json: async () => JSON.parse(options.body) });
    fetchSnapshot = async () => true;
  `, context);

  const moved = api.reorderProviderInSettings("codex", "cursor", "after");
  assert.notEqual(moved, false);
  await moved;

  assert.equal(
    JSON.stringify(api.state.settings.provider_order),
    JSON.stringify(["claude_code", "antigravity", "cursor", "codex", "claude_code_api", "grok", "kimi_code"]),
  );
  assert.equal(JSON.stringify(api.state.settings.visible_providers), JSON.stringify(["claude_code", "codex"]));
  assert.equal(JSON.stringify(api.state.settings.provider_visible_base), JSON.stringify(["claude_code", "codex"]));
  assert.equal(JSON.stringify(api.state.settings.provider_visibility_overrides), JSON.stringify({ codex: true, antigravity: false, cursor: false }));
});

test("provider visibility is not restored by a stale snapshot after save", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = {
    provider_order: ["codex", "grok"],
    visible_providers: ["codex", "grok"],
    provider_visible_base: ["codex", "grok"],
  };
  vm.runInContext(`
    paintSnapshot = (snapshot) => {
      state.snapshot = snapshot;
      state.settings = snapshot.settings || state.settings;
    };
    fetchWithTimeout = async (url, options) => {
      if (String(url).includes("api/settings")) {
        return { ok: true, json: async () => JSON.parse(options.body) };
      }
      return {
        ok: true,
        json: async () => ({
          settings: {
            provider_order: ["codex", "grok"],
            visible_providers: ["codex", "grok"],
            provider_visible_base: ["codex", "grok"],
          },
        }),
      };
    };
  `, context);

  await api.updateProviderVisibility("grok", false);

  assert.equal(JSON.stringify(api.state.settings.visible_providers), JSON.stringify(["codex"]));
  assert.equal(JSON.stringify(api.state.settings.provider_visible_base), JSON.stringify(["codex"]));
  assert.equal(api.state.settings.provider_visibility_overrides?.grok, false);
});

test("provider visibility and reorder changes are serialized without dropping either patch", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = {
    provider_order: ["claude_code", "codex", "grok"],
    visible_providers: ["claude_code", "codex", "grok"],
    provider_visible_base: ["claude_code", "codex", "grok"],
    provider_visibility_overrides: {},
  };
  const bodies = [];
  const responders = [];
  vm.runInContext(`
    fetchWithTimeout = async (url, options) => {
      if (String(url).includes("api/settings")) {
        const body = JSON.parse(options.body);
        globalThis.__settingsBodies.push(body);
        return await new Promise((resolve) => globalThis.__settingsResponders.push((response) => resolve(response || {
          ok: true,
          json: async () => body,
        })));
      }
      return { ok: true, json: async () => ({ settings: state.settings }) };
    };
    fetchSnapshot = async () => true;
  `, Object.assign(context, { __settingsBodies: bodies, __settingsResponders: responders }));

  const hidden = api.updateProviderVisibility("grok", false);
  const moved = api.reorderProviderInSettings("codex", "grok", "after");
  await Promise.resolve();
  assert.equal(responders.length, 1);
  assert.equal(JSON.stringify(bodies[0].visible_providers), JSON.stringify(["claude_code", "codex"]));

  responders[0]();
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(responders.length, 2);
  assert.equal(
    JSON.stringify(bodies[1].provider_order),
    JSON.stringify(["claude_code", "grok", "codex", "claude_code_api", "antigravity", "cursor", "kimi_code"]),
  );
  assert.equal(JSON.stringify(bodies[1].visible_providers), JSON.stringify(["claude_code", "codex"]));

  responders[1]();
  await Promise.all([hidden, moved]);
  assert.equal(
    JSON.stringify(api.state.settings.provider_order),
    JSON.stringify(["claude_code", "grok", "codex", "claude_code_api", "antigravity", "cursor", "kimi_code"]),
  );
  assert.equal(JSON.stringify(api.state.settings.visible_providers), JSON.stringify(["claude_code", "codex"]));
  assert.equal(api.state.settings.provider_visibility_overrides?.grok, false);
  assert.equal(api.state.settingsSaving, false);
});

test("a failed settings write rolls back only its patch and continues queued changes", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = { theme: "system", snapshot_refresh_seconds: 300 };
  const bodies = [];
  const responders = [];
  vm.runInContext(`
    fetchWithTimeout = async (_url, options) => {
      const body = JSON.parse(options.body);
      globalThis.__settingsBodies.push(body);
      return await new Promise((resolve) => globalThis.__settingsResponders.push((response) => resolve(response)));
    };
    fetchSnapshot = async () => true;
  `, Object.assign(context, { __settingsBodies: bodies, __settingsResponders: responders }));

  const themeSave = api.persistSettings({ theme: "dark" });
  const refreshSave = api.persistSettings({ snapshot_refresh_seconds: 120 });
  await Promise.resolve();
  responders[0]({ ok: false, status: 500, json: async () => ({}) });
  await new Promise((resolve) => setImmediate(resolve));

  assert.equal(responders.length, 2);
  assert.equal(bodies[1].theme, "system");
  assert.equal(bodies[1].snapshot_refresh_seconds, 120);
  responders[1]({ ok: true, json: async () => bodies[1] });
  await Promise.all([themeSave, refreshSave]);

  assert.equal(api.state.settings.theme, "system");
  assert.equal(api.state.settings.snapshot_refresh_seconds, 120);
  assert.equal(api.state.settingsSaving, false);
  assert.equal(api.state.__settingsStatus, "Save failed");
});

test("a failed combined-mode save preserves queued plan-mode quota selections", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = {
    title_mode: "plan",
    width_mode: "long",
    theme: "system",
    plan_long_selections: [
      { provider: "codex", quota: "seven_day" },
      { provider: "claude_code", quota: "five_hour" },
    ],
  };
  const bodies = [];
  const responders = [];
  vm.runInContext(`
    fetchWithTimeout = async (_url, options) => {
      const body = JSON.parse(options.body);
      globalThis.__settingsBodies.push(body);
      return await new Promise((resolve) => globalThis.__settingsResponders.push((response) => resolve(response)));
    };
    fetchSnapshot = async () => true;
  `, Object.assign(context, { __settingsBodies: bodies, __settingsResponders: responders }));

  const combinedSave = api.persistSettings({
    title_mode: "combined",
    width_mode: "long",
    plan_long_selections: api.state.settings.plan_long_selections,
  });
  const themeSave = api.persistSettings({ theme: "dark" });
  await Promise.resolve();
  responders[0]({
    ok: false,
    status: 409,
    text: async () => "invalid popover_hotkey: is already in use\n",
  });
  await new Promise((resolve) => setImmediate(resolve));

  assert.equal(responders.length, 2);
  assert.equal(bodies[1].title_mode, "plan");
  assert.equal(JSON.stringify(bodies[1].plan_long_selections), JSON.stringify([
    { provider: "codex", quota: "seven_day" },
    { provider: "claude_code", quota: "five_hour" },
  ]));
  responders[1]({ ok: true, json: async () => bodies[1] });
  await Promise.all([combinedSave, themeSave]);

  assert.equal(api.state.settings.title_mode, "plan");
  assert.equal(api.state.settings.theme, "dark");
  assert.equal(JSON.stringify(api.state.settings.plan_long_selections), JSON.stringify([
    { provider: "codex", quota: "seven_day" },
    { provider: "claude_code", quota: "five_hour" },
  ]));
});

test("queued settings changes keep the latest value for the same key", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = { theme: "system", snapshot_refresh_seconds: 300 };
  const bodies = [];
  const responders = [];
  vm.runInContext(`
    fetchWithTimeout = async (_url, options) => {
      const body = JSON.parse(options.body);
      globalThis.__settingsBodies.push(body);
      return await new Promise((resolve) => globalThis.__settingsResponders.push(() => resolve({
        ok: true,
        json: async () => body,
      })));
    };
    fetchSnapshot = async () => true;
  `, Object.assign(context, { __settingsBodies: bodies, __settingsResponders: responders }));

  const first = api.persistSettings({ theme: "dark" });
  const second = api.persistSettings({ theme: "light" });
  const third = api.persistSettings({ theme: "system" });
  await Promise.resolve();
  responders[0]();
  await new Promise((resolve) => setImmediate(resolve));

  assert.equal(responders.length, 2);
  assert.equal(bodies[1].theme, "system");
  responders[1]();
  await Promise.all([first, second, third]);
  assert.equal(api.state.settings.theme, "system");
});

test("partial settings failure does not hide the error behind a visual design reload", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = { visual_design: "legacy", snapshot_refresh_seconds: 300 };
  const responders = [];
  vm.runInContext(`
    reloadForVisualDesignChange = () => { state.__visualReloads = (state.__visualReloads || 0) + 1; };
    fetchWithTimeout = async (_url, options) => {
      const body = JSON.parse(options.body);
      return await new Promise((resolve) => globalThis.__settingsResponders.push((response) => resolve(response || {
        ok: true,
        json: async () => body,
      })));
    };
    fetchSnapshot = async () => true;
  `, Object.assign(context, { __settingsResponders: responders }));

  const designSave = api.persistSettings({ visual_design: "default" });
  const refreshSave = api.persistSettings({ snapshot_refresh_seconds: 120 });
  await Promise.resolve();
  responders[0]();
  await new Promise((resolve) => setImmediate(resolve));
  responders[1]({ ok: false, status: 500, json: async () => ({}) });
  await Promise.all([designSave, refreshSave]);

  assert.equal(api.state.settings.visual_design, "default");
  assert.equal(api.state.settings.snapshot_refresh_seconds, 300);
  assert.equal(api.state.__visualReloads || 0, 0);
  assert.equal(api.state.__settingsStatus, "Save failed");
});

test("provider visibility can hide every provider", async () => {
  const { api, context } = loadApp();
  installRenderNoops(context);
  api.state.settings = {
    provider_order: ["claude_code", "codex"],
    visible_providers: ["claude_code"],
    plan_short_selection: { provider: "claude_code", quota: "five_hour" },
    plan_long_selections: [{ provider: "claude_code", quota: "seven_day" }],
  };
  vm.runInContext(`
    fetchWithTimeout = async (_url, options) => ({ ok: true, json: async () => JSON.parse(options.body) });
    fetchSnapshot = async () => true;
  `, context);

  const hidden = api.updateProviderVisibility("claude_code", false);
  assert.notEqual(hidden, false);
  await hidden;
  assert.equal(JSON.stringify(api.state.settings.visible_providers), JSON.stringify([]));
  assert.equal(JSON.stringify(api.state.settings.provider_visible_base), JSON.stringify([]));
  assert.equal(api.state.settings.provider_visibility_overrides?.claude_code, false);
  assert.equal(JSON.stringify(api.state.settings.plan_short_selection), JSON.stringify({ provider: "auto", quota: "auto" }));
  assert.equal(JSON.stringify(api.state.settings.plan_long_selections), JSON.stringify([]));
});

test("provider visibility copy allows every provider to be hidden", () => {
  const { api } = loadApp();
  const forbidden = [
    "at least one",
    "keep at least",
    "至少保留",
    "保留一个",
    "保留一個",
    "少なくとも",
  ];
  for (const lang of api.MENUBAR_LANGUAGES.map((item) => item.value)) {
    const locale = api.I18N[lang];
    const copy = [
      locale["settings.providerOrderHelp"],
      locale["settings.keepOneProvider"],
    ].filter(Boolean).join(" ").toLowerCase();
    for (const phrase of forbidden) {
      assert.equal(copy.includes(phrase.toLowerCase()), false, `${lang}: ${copy}`);
    }
  }
  assert.ok(api.I18N.en["settings.providerOrderHelp"].includes("every provider off"));
  assert.ok(api.I18N.zh["settings.providerOrderHelp"].includes("隐藏全部服务商"));
  assert.ok(api.I18N["zh-hant"]["settings.providerOrderHelp"].includes("關閉所有提供方"));
  assert.ok(api.I18N.ja["settings.providerOrderHelp"].includes("すべての提供元を非表示"));
});

test("Kimi provider hint says hidden by default in every locale", () => {
  const { api } = loadApp();
  const expected = {
    en: "Hidden by default",
    zh: "默认隐藏",
    "zh-hant": "預設隱藏",
    ja: "デフォルト非表示",
    ko: "기본 숨김",
    es: "Oculto por defecto",
    fr: "Masqué par défaut",
    de: "Standardmäßig ausgeblendet",
    pt: "Oculto por padrão",
    ru: "Скрыто по умолчанию",
    it: "Nascosto per impostazione predefinita",
  };
  for (const [lang, text] of Object.entries(expected)) {
    assert.equal(api.I18N[lang]["providerHint.kimi_code"], text);
  }
});

test("provider rendering uses visible provider settings", () => {
  const { api } = loadApp();
  const plans = [
    { provider: "claude_code", display_name: "Claude Code", quotas: [] },
    { provider: "codex", display_name: "Codex", quotas: [] },
    { provider: "grok", display_name: "Grok", quotas: [] },
    { provider: "antigravity", display_name: "AntiGravity", quotas: [] },
    { provider: "cursor", display_name: "Cursor", quotas: [] },
    { provider: "kimi_code", display_name: "Kimi Code", quotas: [] },
  ];
  assert.equal(JSON.stringify(api.visiblePlansForSettings(plans, { visible_providers: [] })), "[]");
  assert.equal(
    JSON.stringify(api.visiblePlansForSettings(plans, { visible_providers: ["codex"] }).map((plan) => plan.provider)),
    JSON.stringify(["codex"]),
  );
  assert.equal(
    JSON.stringify(api.visiblePlansForSettings(plans, {}).map((plan) => plan.provider)),
    JSON.stringify(["claude_code", "codex", "grok"]),
  );
});

test("dashboard shortcut ends the scrollable Home content instead of creating a fixed footer", () => {
  const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
  const styles = readFileSync(new URL("./styles.css", import.meta.url), "utf8");
  const dashboardStylesStart = styles.indexOf("/* The dashboard entry ends the Home content flow");
  const dashboardStylesEnd = styles.indexOf("\n.tokenscope-section {", dashboardStylesStart);
  const dashboardStyles = styles.slice(dashboardStylesStart, dashboardStylesEnd);
  const bodyStart = html.indexOf('<div class="menubar-body"');
  const bodyEnd = html.indexOf('<section class="settings-drawer');
  const toast = html.indexOf('data-region="toast"');
  const settings = html.indexOf('data-region="settings"');
  const dashboardLink = html.indexOf('class="dashboard-link" aria-label="All Toki data is stored locally"');
  assert.ok(bodyStart >= 0, "menubar body exists");
  assert.ok(toast > bodyStart && toast < bodyEnd, "toast should be in scroll body");
  assert.ok(toast < settings, "toast should not cover settings drawer");
  assert.equal(html.includes('data-action="close-popover"'), false, "close button should be removed");
  assert.equal(html.includes('<footer class="menubar-footer">'), false, "new design should not restore a fixed dashboard footer");
  assert.ok(dashboardLink > toast && dashboardLink < settings, "local-data notice should be the final Home-flow item");
  assert.ok(html.includes("Local data · this Mac only"), "footer should explain the local-only storage model");
  assert.ok(dashboardStylesStart >= 0 && dashboardStylesEnd > dashboardStylesStart, "new design should scope the dashboard link treatment");
  assert.equal(/position:\s*(?:absolute|fixed|sticky)/.test(dashboardStyles), false, "dashboard shortcut should scroll with Home content");
  assert.ok(dashboardStyles.includes("font-family: var(--ts-mono-font);"), "dashboard shortcut should use the panel typography");
  assert.ok(html.includes('class="brand">'), "brand should stay non-navigational");
  assert.ok(html.includes('data-action="copy-screenshot"'), "screenshot button should be present");
  assert.ok(html.includes('data-action="refresh" title="Report local usage and refresh" aria-label="Report local usage and refresh"'), "refresh has an accessible name");
  assert.ok(html.includes('data-action="settings" title="Settings" aria-label="Settings"'), "settings has an accessible name");
  assert.equal(html.includes('data-action="daily"'), false, "daily routine should not occupy the dashboard header");
  assert.ok(
    html.indexOf('data-action="refresh"') < html.indexOf('data-action="copy-screenshot"'),
    "refresh button should sit before screenshot",
  );
  assert.ok(
    html.indexOf('data-action="copy-screenshot"') < html.indexOf('data-action="settings"'),
    "screenshot button should sit before settings",
  );
});

test("legacy entry preserves the classic menubar chrome", () => {
  let html = "";
  try {
    html = readFileSync(new URL("./legacy.html", import.meta.url), "utf8");
  } catch (err) {
    if (err?.code === "ENOENT") return;
    throw err;
  }
  assert.ok(html.includes('href="./legacy.css"'), "legacy entry should load legacy CSS");
  assert.ok(html.includes('src="./legacy.js"'), "legacy entry should load legacy JS");
  assert.ok(html.includes('data-action="close-popover"'), "legacy entry should keep the close button");
  assert.ok(html.includes('<footer class="menubar-footer"'), "legacy entry should keep the dashboard footer");
  assert.equal(html.includes('data-action="copy-screenshot"'), false, "legacy entry should not inherit the default screenshot button");
});

test("recent periods render sessions, MCP calls and skill tokens together", () => {
  const { api } = loadApp();
  for (const period of ["day", "week", "month", "all"]) {
    api.state.dashboardPeriod = period;
    api.state.snapshot = { analytics: { periods: { [period]: {
      tools: [{name: "antigravity", count: 3, count_display: "3"}],
      mcp: [{name: "cua_repl", count: 7, count_display: "7"}],
      skills: [{name: "pdf", count: 2, count_display: "2", tokens: 1234, token_display: "1.2K"}],
    } } } };
    const data = api.summaryBreakdownData(api.state.snapshot);
    const text = id => collectText(api.renderSummaryBreakdown(data,id));
    assert.match(text("sources"), /antigravity/);
    assert.match(text("mcp"), /cua_repl/);
    assert.match(text("skills"), /SKILL TOKENS/);
    assert.match(text("skills"), /1.2K/);
  }
});

test("insights distinguish a missing breakdown from a reported zero", () => {
  const { api } = loadApp();
  api.state.settings = { language: "zh" };
  const counts = api.renderTokenDetails({ input_tokens: 0, output_tokens: 120, reasoning_tokens: 42 });
  assert.deepEqual(Array.from(counts.children, collectText), ["输入0", "输出120", "推理42", "用户消息—"]);
  assert.ok(collectText(api.renderTokenDetails({ user_messages: 19 })).includes("用户消息19"));
});

test("switching pages retains the time range and resets the body scroll", () => {
  const { api, context } = loadApp();
  const body = { scrollTop: 200 };
  const buttons = ["overview", "detail"].map(view => {
    const button = new FakeElement("button");
    button.dataset.view = view;
    return button;
  });
  const panel = { dataset: { dashboard: "overview" }, querySelector: () => body, querySelectorAll: () => buttons };
  context.document.querySelector = selector => selector === ".menubar-panel" ? panel : null;
  context.document.querySelectorAll = () => [];
  api.state.dashboardPeriod = "month";
  api.selectDashboardView("detail");
  assert.equal(panel.dataset.dashboard, "detail");
  assert.equal(buttons[1].attributes.get("aria-pressed"), "true");
  assert.equal(buttons[0].attributes.get("aria-pressed"), "false");
  assert.equal(body.scrollTop, 0);
  assert.equal(api.state.dashboardPeriod, "month");
  api.selectDashboardView("overview");
  assert.equal(panel.dataset.dashboard, "overview");
});

test("quota cards pair interleaved windows before limiting, and expand independently", () => {
  const { api } = loadApp();
  const plan = {
    provider: "antigravity", display_name: "AntiGravity", status: "supported",
    quotas: [
      { key: "gemini-5h", label: "Gemini 5h", used_percent: 12 },
      { key: "3p-5h", label: "Claude + GPT 5h", used_percent: 91 },
      { key: "3p-weekly", label: "Claude + GPT 7d", used_percent: 15 },
      { key: "gemini-weekly", label: "Gemini 7d", used_percent: 30 },
    ],
  };
  const original = JSON.stringify(plan);
  const render = (provider = plan.provider) => api.renderProviderCard({ ...plan, provider }, Date.now(), false);
  const labels = card => collectByClass(card, "tokenscope-quota-label").map(collectText);
  const card = render();
  const nameRow = findByClass(card, "provider-name-row");
  const button = findByClass(nameRow, "quota-more");
  assert.ok(nameRow.children.indexOf(button) > nameRow.children.indexOf(findByClass(nameRow, "provider-name")));
  assert.deepEqual(labels(card), ["Gemini 7d", "Gemini 5h"]);
  assert.equal(button.getAttribute("aria-expanded"), "false");
  assert.equal(collectText(button), "+2 more");
  button.onclick();
  assert.equal(button.getAttribute("aria-expanded"), "true");
  assert.deepEqual(labels(card), ["Gemini 7d", "Gemini 5h", "Claude + GPT 7d", "Claude + GPT 5h"]);
  assert.deepEqual(labels(render()), labels(card));
  assert.equal(labels(render("other")).length, 2);
  button.onclick();
  assert.equal(labels(card).length, 2);
  assert.equal(JSON.stringify(plan), original);
});

test("unrelated limits retain their source order and missing periods are not invented", () => {
  const { api } = loadApp();
  const card = api.renderProviderCard({
    provider: "cursor", status: "supported",
    quotas: [
      {key:"auto", label:"Auto"}, {key:"api", label:"API"}, {key:"extra", label:"Extra 5h"},
    ],
  }, Date.now(), false);
  const labels = () => collectByClass(card, "tokenscope-quota-label").map(collectText);
  assert.deepEqual(labels(), ["Auto", "API"]);
  const button = findByClass(card, "quota-more");
  assert.equal(collectText(button), "+1 more");
  button.onclick();
  assert.deepEqual(labels(), ["Auto", "API", "Extra 5h"]);
});

test("settings drawer renders visual theme swatches and switches theme on click", async () => {
  const saved = [];
  const { api, context, documentListeners } = loadApp({
    fetch: async (_url, init) => {
      saved.push(JSON.parse(init.body));
      return { ok: true, json: async () => JSON.parse(init.body) };
    },
  });
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => {
    if (selector === '[data-region="settings"]') return drawer;
    if (selector === '[data-setting="visual_theme"]') return findByDataset(drawer, "setting", "visual_theme");
    return new FakeElement("div");
  };
  const settings = {
    theme: "dark",
    visual_design: "default",
    visual_theme: "amber",
    language: "zh",
    title_mode: "token",
    width_mode: "short",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens"],
    provider_order: ["codex"],
    visible_providers: ["codex"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
  };
  api.state.settings = cloneValue(settings);
  api.state.settingsPersisted = cloneValue(settings);

  api.renderSettingsDrawer(settings);

  const swatches = collectByClass(drawer, "theme-swatch-btn");
  assert.equal(swatches.length, api.VISUAL_THEMES.length);
  const amberBtn = findByDataset(drawer, "visualThemeSwatch", "amber");
  const irisBtn = findByDataset(drawer, "visualThemeSwatch", "iris");
  assert.equal(amberBtn?.getAttribute("aria-pressed"), "true");
  assert.equal(irisBtn?.getAttribute("aria-pressed"), "false");

  irisBtn.closest = (sel) => sel === "[data-visual-theme-swatch]" ? irisBtn : null;
  api.attachHandlers();
  documentListeners.click[0]({ target: irisBtn });
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert.equal(saved.at(-1)?.visual_theme, "iris");
  assert.equal(context.document.documentElement.dataset.visualTheme, "iris");
});

test("settings drawer exposes dedicated Proxy entry only when native proxy is available", () => {
  const { api, context, documentListeners } = loadApp();
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? drawer : new FakeElement("div");
  const settings = {
    theme: "dark",
    visual_design: "default",
    visual_theme: "default",
    language: "zh",
    title_mode: "token",
    width_mode: "short",
    token_short_metric: "today_tokens",
    token_long_metrics: ["today_tokens"],
    provider_order: ["codex"],
    visible_providers: ["codex"],
    refresh_seconds: 300,
    warning_percent: 70,
    critical_percent: 90,
  };

  api.renderSettingsDrawer(settings);
  assert.equal(findByDataset(drawer, "action", "open-proxy-manager"), null);

  context.document.documentElement.dataset.proxyAvailable = "1";
  context.document.documentElement.dataset.proxyStatus = "1";
  api.renderSettingsDrawer(settings);
  const btn = findByDataset(drawer, "action", "open-proxy-manager");
  assert.ok(btn);
  assert.equal(btn.dataset.proxyStatus, "1");
  assert.ok(collectText(btn).includes("Proxy 管理"));
  assert.ok(collectText(btn).includes("运行中"));

  let opened = 0;
  context.window.decadeOpenProxyPage = () => { opened += 1; };
  btn.closest = (sel) => sel === '[data-action="open-proxy-manager"]' ? btn : null;
  api.attachHandlers();
  documentListeners.click[0]({ target: btn });
  assert.equal(opened, 1);
});

test("gemini.js localizes Proxy entry and forwards theme and language to native bridge", () => {
  const posted = [];
  const labelEl = new FakeElement("span");
  labelEl.className = "gp-label";
  const stateEl = new FakeElement("span");
  stateEl.className = "gp-state";
  const entry = new FakeElement("button");
  entry.hidden = true;
  entry.appendChild(labelEl);
  entry.appendChild(stateEl);
  entry.querySelector = (sel) => sel === ".gp-label" ? labelEl : sel === ".gp-state" ? stateEl : null;

  let observerCallback = null;
  const listeners = new Map();
  const dispatched = [];
  const docEl = {
    lang: "zh",
    dataset: { theme: "dark", systemTheme: "dark", visualTheme: "cobalt" },
  };
  const win = {
    webkit: { messageHandlers: { decadeAction: { postMessage: (msg) => posted.push(msg) } } },
    addEventListener: (name, fn) => listeners.set(name, fn),
    dispatchEvent: (ev) => dispatched.push(ev),
  };
  const sandbox = {
    window: win,
    document: {
      documentElement: docEl,
      getElementById: (id) => id === "gemini-proxy-entry" ? entry : null,
    },
    MutationObserver: class {
      constructor(cb) { observerCallback = cb; }
      observe() {}
    },
    CustomEvent: class {
      constructor(type, init) { this.type = type; this.detail = init?.detail; }
    },
  };
  const source = readFileSync(new URL("./gemini.js", import.meta.url), "utf8");
  vm.runInNewContext(source, sandbox);

  assert.equal(posted[0].action, "proxy_context");
  assert.equal(posted[0].visualTheme, "cobalt");
  assert.equal(posted[0].language, "zh");
  assert.equal(posted[1].action, "proxy_status");

  win.decadeProxyBadge(1);
  assert.equal(entry.hidden, false);
  assert.equal(docEl.dataset.proxyAvailable, "1");
  assert.equal(docEl.dataset.proxyStatus, "1");
  assert.equal(labelEl.textContent, "代理");
  assert.equal(stateEl.textContent, "运行中");
  assert.equal(dispatched.at(-1)?.type, "decadeProxyStateChanged");

  docEl.lang = "en";
  docEl.dataset.visualTheme = "iris";
  observerCallback([{ attributeName: "lang" }, { attributeName: "data-visual-theme" }]);
  assert.equal(labelEl.textContent, "Proxy");
  assert.equal(stateEl.textContent, "On");
  assert.equal(posted.at(-1).action, "proxy_context");
  assert.equal(posted.at(-1).visualTheme, "iris");
  assert.equal(posted.at(-1).language, "en");

  win.decadeOpenProxyPage("config");
  const openMsg = posted.at(-1);
  assert.equal(openMsg.action, "proxy_page");
  assert.equal(openMsg.theme, "dark");
  assert.equal(openMsg.visualTheme, "iris");
  assert.equal(openMsg.language, "en");
  assert.equal(openMsg.tab, "config");
});

runTests().catch((err) => {
  console.error(err && err.stack ? err.stack : err);
  process.exitCode = 1;
});
