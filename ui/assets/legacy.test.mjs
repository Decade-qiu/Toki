import assertModule from "assert";
import { readFileSync } from "fs";
import vm from "vm";

const assert = assertModule.strict || assertModule;
const tests = [];

function test(name, fn) {
  tests.push({ name, fn });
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
    this.tagName = String(tag).toUpperCase();
    this.children = [];
    this.dataset = {};
    this.attributes = new Map();
    this.style = { setProperty: (key, value) => { this.style[key] = value; } };
    this.textContent = "";
    this.value = "";
    this.type = "";
    this.checked = false;
    this.disabled = false;
    this.scrollTop = 0;
    this.scrollLeft = 0;
    this.scrollHeight = 0;
    this.clientHeight = 0;
    this._listeners = {};
    this._classSet = new Set();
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
    Object.defineProperty(this, "className", {
      get: () => Array.from(this._classSet).join(" "),
      set: (value) => {
        this._classSet = new Set(String(value || "").split(/\s+/).filter(Boolean));
      },
    });
    Object.defineProperty(this, "innerHTML", {
      get: () => this._innerHTML || "",
      set: (value) => {
        this._innerHTML = String(value || "");
        this.children = [];
      },
    });
  }

  appendChild(child) {
    this.children.push(child);
    if (child && typeof child === "object") child.parentElement = this;
    return child;
  }

  append(...children) {
    children.forEach((child) => this.appendChild(child));
  }

  addEventListener(type, fn) {
    if (!this._listeners[type]) this._listeners[type] = [];
    this._listeners[type].push(fn);
  }

  setAttribute(key, value) {
    const stringValue = String(value);
    if (key === "class") {
      this.className = stringValue;
      return;
    }
    this.attributes.set(key, stringValue);
    if (key === "type") this.type = stringValue;
    if (key === "value") this.value = stringValue;
    if (key === "checked") this.checked = true;
    if (key === "disabled") this.disabled = true;
  }

  getAttribute(key) {
    return this.attributes.get(key) || null;
  }

  removeAttribute(key) {
    this.attributes.delete(key);
    if (key === "disabled") this.disabled = false;
  }

  hasAttribute(key) {
    return this.attributes.has(key);
  }

  toggleAttribute(key, force) {
    const shouldSet = force === undefined ? !this.hasAttribute(key) : Boolean(force);
    if (shouldSet) this.setAttribute(key, "");
    else this.removeAttribute(key);
    return shouldSet;
  }

  focus() {}
  blur() { this.blurred = true; }
  getBoundingClientRect() { return { top: 0, height: 0, width: 0 }; }

  querySelector(selector) {
    return findBySelector(this, selector);
  }

  querySelectorAll(selector) {
    return collectBySelector(this, selector);
  }

  closest(selector) {
    let node = this;
    while (node) {
      if (matchesSelector(node, selector)) return node;
      node = node.parentElement;
    }
    return null;
  }
}

function textNode(text) {
  return { textContent: String(text), children: [] };
}

function walk(node, visit) {
  if (!node || !node.children) return null;
  for (const child of node.children) {
    if (visit(child)) return child;
    const nested = walk(child, visit);
    if (nested) return nested;
  }
  return null;
}

function collect(node, visit, out = []) {
  if (!node || !node.children) return out;
  for (const child of node.children) {
    if (visit(child)) out.push(child);
    collect(child, visit, out);
  }
  return out;
}

function matchesSelector(node, selector) {
  if (!node || !node.tagName) return false;
  if (selector === "button, input, select") return ["BUTTON", "INPUT", "SELECT"].includes(node.tagName);
  const dataAttr = selector.match(/^\[data-([a-z0-9-]+)="([^"]*)"\]$/i);
  if (dataAttr) {
    const key = dataAttr[1].replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
    return node.dataset?.[key] === dataAttr[2];
  }
  if (selector.startsWith(".")) return node.classList?.contains(selector.slice(1));
  return node.tagName.toLowerCase() === selector.toLowerCase();
}

function findBySelector(root, selector) {
  return walk(root, (node) => matchesSelector(node, selector));
}

function collectBySelector(root, selector) {
  return collect(root, (node) => matchesSelector(node, selector));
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

function collectText(node) {
  if (!node) return "";
  let out = node.textContent ? String(node.textContent) : "";
  for (const child of node.children || []) out += collectText(child);
  return out;
}

function loadLegacy(options = {}) {
  const timers = [];
  const documentListeners = {};
  const regions = {
    settings: new FakeElement("section"),
    toast: new FakeElement("div"),
    themeEffects: new FakeElement("div"),
    themeForeground: new FakeElement("div"),
    bodyScroll: new FakeElement("div"),
  };
  regions.settings.dataset.region = "settings";
  regions.toast.dataset.region = "toast";
  regions.themeEffects.dataset.region = "theme-effects";
  regions.themeForeground.dataset.region = "theme-foreground";
  regions.bodyScroll.dataset.region = "body-scroll";

  const document = {
    body: new FakeElement("body"),
    documentElement: new FakeElement("html"),
    activeElement: null,
    title: "",
    addEventListener: (type, fn) => {
      if (!documentListeners[type]) documentListeners[type] = [];
      documentListeners[type].push(fn);
    },
    createElement: (tag) => new FakeElement(tag),
    createElementNS: (_, tag) => new FakeElement(tag),
    createTextNode: textNode,
    querySelector: (selector) => {
      if (selector === '[data-region="settings"]') return regions.settings;
      if (selector === '[data-region="toast"]') return regions.toast;
      if (selector === '[data-region="theme-effects"]') return regions.themeEffects;
      if (selector === '[data-region="theme-foreground"]') return regions.themeForeground;
      if (selector === '[data-region="body-scroll"]') return regions.bodyScroll;
      for (const region of Object.values(regions)) {
        const found = region.querySelector(selector);
        if (found) return found;
      }
      return null;
    },
    querySelectorAll: (selector) => {
      if (selector === '[data-region="theme-effects"], [data-region="theme-foreground"]') {
        return [regions.themeEffects, regions.themeForeground];
      }
      return Object.values(regions).flatMap((region) => region.querySelectorAll(selector));
    },
  };

  const context = vm.createContext({
    console: { warn: () => {}, error: () => {}, log: () => {} },
    document,
    Element: FakeElement,
    HTMLElement: FakeElement,
    HTMLInputElement: FakeElement,
    HTMLSelectElement: FakeElement,
    Intl,
    MutationObserver: class { observe() {} disconnect() {} },
    ResizeObserver: class { observe() {} disconnect() {} },
    AbortController: class {
      constructor() { this.signal = {}; }
      abort() {}
    },
    window: {
      CSS: { escape: (value) => String(value) },
      addEventListener: () => {},
      clearTimeout: () => {},
      close: () => {},
      dispatchEvent: () => true,
      location: new URL("http://127.0.0.1/"),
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
    JSON,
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
    clearTimeout: () => {},
    structuredClone: typeof structuredClone === "function"
      ? structuredClone
      : (value) => JSON.parse(JSON.stringify(value)),
  });
  context.window.document = document;
  vm.runInContext(readFileSync(new URL("./quota-cards.js", import.meta.url), "utf8"), context);
  const source = readFileSync(new URL("./legacy.js", import.meta.url), "utf8");
  vm.runInContext(`${source}
globalThis.__legacyTest = {
  PLAN_PROVIDERS,
  REAL_PLAN_PROVIDERS,
  PLAN_QUOTAS_BY_PROVIDER,
  TOKEN_METRICS,
  STATUS_BAR_MODES,
  state,
  attachHandlers,
  renderSettingsDrawer,
  renderProviderCard,
  persistSettings,
  persistControlSetting,
  quotaSelectionOptions,
  reorderProviderInSettings,
  selectedProviderOrder,
  settingsValueFromControl,
  surfaceModeKeepsDesktop,
  statusPreviewText,
  formatLiveTPSPreview,
  updateProviderVisibility,
  clearProviderDragState,
  updatePeriodTrend,
  afterNextPaint,
};`, context);
  return { api: context.__legacyTest, context, document, documentListeners, regions, timers };
}

function baseSettings(overrides = {}) {
  return {
    theme: "system",
    visual_design: "legacy",
    visual_theme: "default",
    language: "en",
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
    surface_mode: "desktop_floating",
    launch_at_login: true,
    ...overrides,
  };
}

test("legacy settings expose TPS title mode and previews", () => {
  const { api } = loadLegacy();
  assert.equal(api.STATUS_BAR_MODES.some((mode) => mode.value === "tps"), true);
  assert.equal(api.formatLiveTPSPreview(12_345.6, "short"), "12.3K TPS");
  assert.equal(api.formatLiveTPSPreview(12_345.6, "long"), "12,346 TPS");
  assert.equal(api.statusPreviewText(baseSettings({ title_mode: "tps" })), "123 TPS");
});

function installRenderNoops(context) {
  vm.runInContext(`
    applySettingsBusyState = () => {};
    renderHomeHeatmap = () => {};
    renderSettingsDrawer = () => {};
    renderSettingsDrawerPreservingPosition = () => {};
    showToast = (message) => { state.__toast = message; };
    updateInflightControls = () => {};
    updateSettingsSaveStatus = (message) => { state.__settingsStatus = message; };
    scheduleSettingsSavedClear = () => {};
    scheduleSnapshotRefresh = () => {};
  `, context);
}

test("legacy late initial settings cannot overwrite a newer saved setting", async () => {
  const requests = [];
  const fetch = (url, options = {}) => new Promise((resolve) => {
    requests.push({ url: String(url), method: options.method || "GET", resolve });
  });
  const { api, context, documentListeners } = loadLegacy({ fetch });
  api.state.settings = baseSettings({ theme: "system" });
  vm.runInContext(`
    attachHandlers = () => {};
    applyDocumentThemes = () => {};
    applySettingsBusyState = () => {};
    renderSettingsDrawerPreservingPosition = () => {};
    scheduleOpenRefresh = () => {};
    scheduleSettingsSavedClear = () => {};
    scheduleSnapshotRefresh = () => {};
    showToast = () => {};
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
  write.resolve({ ok: true, json: async () => baseSettings({ theme: "dark" }) });
  await save;

  initialSettings.resolve({ ok: true, json: async () => baseSettings({ theme: "system" }) });
  initialSnapshot.resolve({
    ok: true,
    json: async () => ({
      generated_at: new Date().toISOString(),
      settings: baseSettings({ theme: "system" }),
    }),
  });
  await startup;

  assert.equal(api.state.settings.theme, "dark");
  assert.equal(api.state.settingsPersisted.theme, "dark");
});

test("legacy weekly trend compacts only Chinese weekday labels in the narrow card", () => {
  const { api } = loadLegacy();
  api.state.settings = baseSettings({ language: "zh" });
  const container = new FakeElement("div");
  const snapshot = {
    generated_at: "2026-07-08T12:00:00+08:00",
    analytics: {
      periods: {
        week: {
          daily: [
            { date: "2026-07-06", tokens: 100 },
            { date: "2026-07-08", tokens: 300 },
          ],
        },
      },
    },
  };
  api.updatePeriodTrend(container, snapshot, "week", false);

  const axis = findByDataset(container, "region", "period-axis");
  assert.deepEqual(axis.children.map((label) => collectText(label)), ["一", "二", "三", "四", "五", "六", "日"]);
  assert.deepEqual(
    axis.children.map((label) => label.getAttribute("title")),
    [
      "周一 · 2026-07-06",
      "周二 · 2026-07-07",
      "周三 · 2026-07-08",
      "周四 · 2026-07-09",
      "周五 · 2026-07-10",
      "周六 · 2026-07-11",
      "周日 · 2026-07-12",
    ],
  );
  assert.deepEqual(
    axis.children.map((label) => label.getAttribute("aria-label")),
    axis.children.map((label) => label.getAttribute("title")),
  );

  api.state.settings = baseSettings({ language: "en" });
  const englishContainer = new FakeElement("div");
  api.updatePeriodTrend(englishContainer, snapshot, "week", false);
  const englishAxis = findByDataset(englishContainer, "region", "period-axis");
  assert.deepEqual(
    englishAxis.children.map((label) => collectText(label)),
    ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"],
  );

  const loadingContainer = new FakeElement("div");
  api.updatePeriodTrend(loadingContainer, snapshot, "week", true);
  const loadingAxis = findByDataset(loadingContainer, "region", "period-axis");
  assert.deepEqual(loadingAxis.children.map((label) => collectText(label)), ["Week"]);
});

test("legacy settings drawer renders desktop and login toggles", () => {
  const { api, regions } = loadLegacy();
  api.renderSettingsDrawer(baseSettings());

  const surfaceToggle = findByDataset(regions.settings, "setting", "surface_mode");
  const launchToggle = findByDataset(regions.settings, "setting", "launch_at_login");
  const text = collectText(regions.settings);

  assert.equal(surfaceToggle?.tagName, "INPUT");
  assert.equal(surfaceToggle?.type, "checkbox");
  assert.equal(surfaceToggle?.checked, true);
  assert.equal(surfaceToggle?.className.includes("settings-switch"), true);
  assert.equal(launchToggle?.tagName, "INPUT");
  assert.equal(launchToggle?.type, "checkbox");
  assert.equal(launchToggle?.checked, true);
  assert.equal(launchToggle?.className.includes("settings-switch"), true);
  assert.ok(text.includes("Keep on desktop"), text);
  assert.ok(text.includes("Launch at login"), text);
});

test("legacy settings read missing icon motion and providers as safe defaults", () => {
  const { api, regions } = loadLegacy();
  const settings = baseSettings({
    provider_order: ["claude_code", "codex", "grok", "antigravity", "cursor", "kimi_code"],
    status_icon_animation_enabled: undefined,
  });
  delete settings.visible_providers;
  delete settings.status_icon_animation_enabled;

  api.renderSettingsDrawer(settings);

  const motionToggle = findByDataset(regions.settings, "setting", "status_icon_animation_enabled");
  assert.ok(motionToggle);
  assert.equal(motionToggle.hasAttribute("checked"), false);

  const visibleByProvider = new Map(
    collect(regions.settings, (row) => Object.prototype.hasOwnProperty.call(row.dataset || {}, "providerOrderRow"))
      .map((row) => [row.dataset.providerOrderRow, !row.classList.contains("is-hidden-provider")]),
  );
  assert.equal(visibleByProvider.get("claude_code"), true);
  assert.equal(visibleByProvider.get("codex"), true);
  assert.equal(visibleByProvider.get("grok"), true);
  assert.equal(visibleByProvider.get("antigravity"), false);
  assert.equal(visibleByProvider.get("cursor"), false);
  assert.equal(visibleByProvider.get("kimi_code"), false);
});

test("legacy settings toggles submit writable settings through persistSettings", async () => {
  const calls = [];
  const { api, context, regions } = loadLegacy();
  api.state.settings = baseSettings({ surface_mode: "popover", launch_at_login: false });
  api.renderSettingsDrawer(api.state.settings);
  vm.runInContext(`
    fetchSnapshot = async () => true;
    scheduleSnapshotRefresh = () => {};
    fetchWithTimeout = async (url, init) => {
      globalThis.__legacyCalls.push({ url: String(url), init });
      return { ok: true, json: async () => JSON.parse(init.body) };
    };
  `, Object.assign(context, { __legacyCalls: calls }));

  const surfaceToggle = findByDataset(regions.settings, "setting", "surface_mode");
  surfaceToggle.checked = true;
  assert.equal(api.settingsValueFromControl(surfaceToggle), "desktop_floating");
  await api.persistControlSetting(surfaceToggle);

  const surfaceBody = JSON.parse(calls[0].init.body);
  assert.equal(calls[0].url, "./api/settings");
  assert.equal(surfaceBody.surface_mode, "desktop_floating");
  assert.equal(surfaceBody.launch_at_login, false);

  const launchToggle = findByDataset(regions.settings, "setting", "launch_at_login");
  launchToggle.checked = true;
  assert.equal(api.settingsValueFromControl(launchToggle), true);
  await api.persistControlSetting(launchToggle);

  const launchBody = JSON.parse(calls[1].init.body);
  assert.equal(calls[1].url, "./api/settings");
  assert.equal(launchBody.surface_mode, "desktop_floating");
  assert.equal(launchBody.launch_at_login, true);
});

test("legacy settings contract mirrors current provider and metric values", () => {
  const { api } = loadLegacy();

  assert.deepEqual(Array.from(api.PLAN_PROVIDERS, (item) => item.value), [
    "auto",
    "claude_code",
    "claude_code_api",
    "codex",
    "grok",
    "antigravity",
    "cursor",
    "kimi_code",
  ]);
  assert.deepEqual(Array.from(api.REAL_PLAN_PROVIDERS, (item) => item.value), [
    "claude_code",
    "claude_code_api",
    "codex",
    "grok",
    "antigravity",
    "cursor",
    "kimi_code",
  ]);
  assert.deepEqual(Array.from(api.TOKEN_METRICS, (item) => item.value), [
    "today_tokens",
    "seven_day_tokens",
    "all_time_tokens",
    "today_cost",
    "seven_day_cost",
  ]);
  assert.deepEqual(Array.from(api.PLAN_QUOTAS_BY_PROVIDER.claude_code, (item) => item.value), ["auto", "five_hour", "seven_day"]);
  assert.deepEqual(Array.from(api.PLAN_QUOTAS_BY_PROVIDER.claude_code_api, (item) => item.value), ["auto"]);
  assert.deepEqual(Array.from(api.PLAN_QUOTAS_BY_PROVIDER.codex, (item) => item.value), ["auto", "five_hour", "seven_day"]);
  assert.deepEqual(Array.from(api.PLAN_QUOTAS_BY_PROVIDER.kimi_code, (item) => item.value), ["auto", "five_hour", "seven_day"]);
  assert.equal(api.PLAN_QUOTAS_BY_PROVIDER.auto.some((item) => item.value === "code_review"), false);
});

test("legacy plan picker uses dynamic five-hour snapshot quotas", () => {
  const { api } = loadLegacy();
  api.state.settings = baseSettings({
    title_mode: "plan",
    width_mode: "short",
    provider_order: ["codex"],
    visible_providers: ["codex"],
    plan_short_selection: { provider: "codex", quota: "auto" },
  });
  api.state.snapshot = {
    plans: [{
      provider: "codex",
      status: "supported",
      quotas: [
        { key: "tmux_usage_weekly", label: "Weekly", used_percent: 41, remaining_percent: 59 },
        { key: "usage_5hour", label: "5 hour", used_percent: 88, remaining_percent: 12 },
      ],
    }],
  };

  const options = api.quotaSelectionOptions(api.state.settings);

  assert.equal(options.some((item) => item.provider === "codex" && item.quota === "five_hour"), true);
  assert.equal(options.some((item) => item.provider === "codex" && item.quota === "seven_day"), true);
  assert.equal(api.statusPreviewText(api.state.settings), "12%");
});

test("legacy plan picker shows the new Antigravity weekly quota", () => {
  const { api } = loadLegacy();
  api.state.settings = baseSettings({
    title_mode: "plan",
    width_mode: "short",
    visible_providers: ["antigravity"],
    plan_short_selection: { provider: "auto", quota: "seven_day" },
  });
  api.state.snapshot = {
    plans: [{
      provider: "antigravity",
      status: "supported",
      quotas: [{ key: "gemini-weekly", label: "Gemini 7d", used_percent: 58, remaining_percent: 42 }],
    }],
  };
  assert.equal(api.statusPreviewText(api.state.settings), "42%");
  assert.ok(api.quotaSelectionOptions(api.state.settings).some((option) =>
    option.provider === "antigravity" && option.title.includes("Gemini 7d")
  ));
});

test("legacy provider visibility can save an empty visible provider list", async () => {
  const calls = [];
  const { api, context } = loadLegacy();
  api.state.settings = baseSettings({
    title_mode: "plan",
    width_mode: "long",
    provider_order: ["claude_code_api", "codex", "kimi_code"],
    visible_providers: ["codex"],
    plan_short_selection: { provider: "codex", quota: "five_hour" },
    plan_long_selections: [
      { provider: "codex", quota: "five_hour" },
      { provider: "auto", quota: "seven_day" },
    ],
  });
  vm.runInContext(`
    fetchSnapshot = async () => true;
    scheduleSnapshotRefresh = () => {};
    fetchWithTimeout = async (url, init) => {
      globalThis.__legacyCalls.push({ url: String(url), init });
      return { ok: true, json: async () => JSON.parse(init.body) };
    };
  `, Object.assign(context, { __legacyCalls: calls }));

  await api.updateProviderVisibility("codex", false);

  const body = JSON.parse(calls[0].init.body);
  assert.deepEqual(body.provider_order.slice(0, 3), ["claude_code_api", "codex", "kimi_code"]);
  assert.deepEqual(body.visible_providers, []);
  assert.deepEqual(body.provider_visible_base, []);
  assert.equal(body.provider_visibility_overrides.codex, false);
  assert.deepEqual(body.plan_short_selection, { provider: "auto", quota: "auto" });
  assert.deepEqual(body.plan_long_selections, [{ provider: "auto", quota: "seven_day" }]);
});

test("legacy provider drag release guards one synthetic visibility interaction", () => {
  const visibilityCalls = [];
  const { api, context, documentListeners, timers } = loadLegacy();
  api.attachHandlers();
  vm.runInContext(`
    updateProviderVisibility = (provider, checked) => {
      globalThis.__visibilityCalls.push({ provider, checked });
      return true;
    };
  `, Object.assign(context, { __visibilityCalls: visibilityCalls }));
  api.state.settings = baseSettings({
    provider_order: ["claude_code_api", "antigravity"],
    visible_providers: ["claude_code_api", "antigravity"],
    provider_visible_base: ["claude_code_api", "antigravity"],
  });
  api.state.draggingProvider = "antigravity";
  api.clearProviderDragState(true);

  const input = new FakeElement("input");
  input.dataset.role = "provider-visible";
  input.value = "antigravity";
  input.checked = false;
  let prevented = false;
  documentListeners.click[0]({
    target: input,
    preventDefault: () => { prevented = true; },
    stopPropagation: () => {},
  });
  assert.equal(prevented, true);
  assert.equal(input.checked, true);

  input.checked = false;
  let changePrevented = false;
  documentListeners.change[0]({
    target: input,
    preventDefault: () => { changePrevented = true; },
  });
  assert.equal(changePrevented, true);
  assert.equal(input.checked, true);
  assert.equal(visibilityCalls.length, 0);

  input.checked = false;
  prevented = false;
  documentListeners.click[0]({
    target: input,
    preventDefault: () => { prevented = true; },
    stopPropagation: () => {},
  });
  documentListeners.change[0]({ target: input, preventDefault: () => {} });
  assert.equal(prevented, false);
  assert.equal(JSON.stringify(visibilityCalls), JSON.stringify([{ provider: "antigravity", checked: false }]));

  api.clearProviderDragState(true);
  const expiryTimers = timers.filter((timer) => timer.delay === 0);
  const expiry = expiryTimers[expiryTimers.length - 1];
  assert.ok(expiry, "one-shot drag guard should expire after the current event sequence");
  expiry.fn();
  prevented = false;
  documentListeners.click[0]({
    target: input,
    preventDefault: () => { prevented = true; },
    stopPropagation: () => {},
  });
  assert.equal(prevented, false);
});

test("legacy provider reorder keeps visibility and manual overrides intact", async () => {
  const { api, context } = loadLegacy();
  installRenderNoops(context);
  api.state.settings = baseSettings({
    provider_order: ["claude_code_api", "antigravity", "codex"],
    visible_providers: ["antigravity", "codex"],
    provider_visible_base: ["antigravity", "codex"],
    provider_visibility_overrides: { claude_code_api: false, antigravity: true },
  });
  vm.runInContext(`
    fetchWithTimeout = async (_url, options) => ({ ok: true, json: async () => JSON.parse(options.body) });
    fetchSnapshot = async () => true;
  `, context);

  const moved = api.reorderProviderInSettings("antigravity", "codex", "after");
  assert.notEqual(moved, false);
  await moved;

  assert.deepEqual(
    Array.from(api.state.settings.provider_order),
    ["claude_code_api", "codex", "antigravity", "claude_code", "grok", "cursor", "kimi_code"],
  );
  assert.deepEqual(Array.from(api.state.settings.visible_providers), ["codex", "antigravity"]);
  assert.deepEqual(Array.from(api.state.settings.provider_visible_base), ["codex", "antigravity"]);
  assert.equal(api.state.settings.provider_visibility_overrides.claude_code_api, false);
  assert.equal(api.state.settings.provider_visibility_overrides.antigravity, true);
});

test("legacy visibility and reorder changes are serialized without dropping either patch", async () => {
  const { api, context } = loadLegacy();
  installRenderNoops(context);
  api.state.settings = baseSettings({
    provider_order: ["claude_code_api", "antigravity", "codex"],
    visible_providers: ["claude_code_api", "antigravity", "codex"],
    provider_visible_base: ["claude_code_api", "antigravity", "codex"],
    provider_visibility_overrides: {},
  });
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

  const hidden = api.updateProviderVisibility("antigravity", false);
  const moved = api.reorderProviderInSettings("claude_code_api", "codex", "after");
  await Promise.resolve();
  assert.equal(responders.length, 1);
  assert.deepEqual(bodies[0].visible_providers, ["claude_code_api", "codex"]);
  assert.equal(bodies[0].provider_visibility_overrides.antigravity, false);

  responders[0]();
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(responders.length, 2);
  assert.deepEqual(
    bodies[1].provider_order,
    ["antigravity", "codex", "claude_code_api", "claude_code", "grok", "cursor", "kimi_code"],
  );
  assert.deepEqual(bodies[1].visible_providers, ["codex", "claude_code_api"]);
  assert.equal(bodies[1].provider_visibility_overrides.antigravity, false);

  responders[1]();
  await Promise.all([hidden, moved]);
  assert.deepEqual(
    Array.from(api.state.settings.provider_order),
    ["antigravity", "codex", "claude_code_api", "claude_code", "grok", "cursor", "kimi_code"],
  );
  assert.deepEqual(Array.from(api.state.settings.visible_providers), ["codex", "claude_code_api"]);
  assert.equal(api.state.settings.provider_visibility_overrides.antigravity, false);
  assert.equal(api.state.settingsSaving, false);
});

test("legacy failed visibility save cannot leak into a queued provider reorder", async () => {
  const { api, context } = loadLegacy();
  installRenderNoops(context);
  api.state.settings = baseSettings({
    provider_order: ["claude_code_api", "antigravity", "codex"],
    visible_providers: ["claude_code_api", "antigravity", "codex"],
    provider_visible_base: ["claude_code_api", "antigravity", "codex"],
    provider_visibility_overrides: { claude_code_api: true, antigravity: true },
  });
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

  const hidden = api.updateProviderVisibility("antigravity", false);
  const moved = api.reorderProviderInSettings("claude_code_api", "codex", "after");
  await Promise.resolve();
  assert.deepEqual(bodies[0].visible_providers, ["claude_code_api", "codex"]);
  assert.equal(bodies[0].provider_visibility_overrides.antigravity, false);

  responders[0]({ ok: false, status: 500, json: async () => ({}) });
  await new Promise((resolve) => setImmediate(resolve));

  assert.equal(responders.length, 2);
  assert.deepEqual(
    bodies[1].provider_order,
    ["antigravity", "codex", "claude_code_api", "claude_code", "grok", "cursor", "kimi_code"],
  );
  assert.deepEqual(bodies[1].visible_providers, ["antigravity", "codex", "claude_code_api"]);
  assert.deepEqual(bodies[1].provider_visible_base, ["antigravity", "codex", "claude_code_api"]);
  assert.equal(bodies[1].provider_visibility_overrides.antigravity, true);

  responders[1]({ ok: true, json: async () => bodies[1] });
  await Promise.all([hidden, moved]);

  assert.deepEqual(Array.from(api.state.settings.visible_providers), ["antigravity", "codex", "claude_code_api"]);
  assert.equal(api.state.settings.provider_visibility_overrides.antigravity, true);
  assert.equal(api.state.__settingsStatus, "Save failed");
});

test("legacy failed settings write rolls back only its patch and continues queued changes", async () => {
  const { api, context } = loadLegacy();
  installRenderNoops(context);
  api.state.settings = baseSettings({ theme: "system", refresh_seconds: 300 });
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
  const refreshSave = api.persistSettings({ refresh_seconds: 120 });
  await Promise.resolve();
  responders[0]({ ok: false, status: 500, json: async () => ({}) });
  await new Promise((resolve) => setImmediate(resolve));

  assert.equal(responders.length, 2);
  assert.equal(bodies[1].theme, "system");
  assert.equal(bodies[1].refresh_seconds, 120);
  responders[1]({ ok: true, json: async () => bodies[1] });
  await Promise.all([themeSave, refreshSave]);

  assert.equal(api.state.settings.theme, "system");
  assert.equal(api.state.settings.refresh_seconds, 120);
  assert.equal(api.state.settingsPersisted.theme, "system");
  assert.equal(api.state.settingsPersisted.refresh_seconds, 120);
  assert.equal(api.state.settingsSaving, false);
  assert.equal(api.state.__settingsStatus, "Save failed");
});

test("legacy successful queued visual design reloads after an earlier save failure", async () => {
  const { api, context } = loadLegacy();
  installRenderNoops(context);
  api.state.settings = baseSettings({ visual_design: "legacy", refresh_seconds: 300 });
  const responders = [];
  vm.runInContext(`
    reloadForVisualDesignChange = () => {
      state.__visualReloads = (state.__visualReloads || 0) + 1;
    };
    fetchWithTimeout = async (_url, options) => {
      const body = JSON.parse(options.body);
      return await new Promise((resolve) => globalThis.__settingsResponders.push((response) => resolve(response || {
        ok: true,
        json: async () => body,
      })));
    };
    fetchSnapshot = async () => true;
  `, Object.assign(context, { __settingsResponders: responders }));

  const refreshSave = api.persistSettings({ refresh_seconds: 120 });
  const designSave = api.persistSettings({ visual_design: "default" });
  await Promise.resolve();
  responders[0]({ ok: false, status: 500, json: async () => ({}) });
  await new Promise((resolve) => setImmediate(resolve));
  responders[1]();
  await Promise.all([refreshSave, designSave]);

  assert.equal(api.state.settings.refresh_seconds, 300);
  assert.equal(api.state.settings.visual_design, "default");
  assert.equal(api.state.__visualReloads, 1);
  assert.equal(api.state.__settingsStatus, "Save failed");
});

test("legacy queued settings changes keep the latest value for the same key", async () => {
  const { api, context } = loadLegacy();
  installRenderNoops(context);
  api.state.settings = baseSettings({ theme: "system" });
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
  assert.equal(api.state.settingsPersisted.theme, "system");
});

test("legacy provider visibility is not restored by a stale snapshot after save", async () => {
  const { api, context } = loadLegacy();
  api.state.settings = baseSettings({
    provider_order: ["codex", "grok"],
    visible_providers: ["codex", "grok"],
    provider_visible_base: ["codex", "grok"],
  });
  vm.runInContext(`
    paintSnapshot = (snapshot) => {
      state.snapshot = snapshot;
      state.settings = snapshot.settings || state.settings;
    };
    scheduleSnapshotRefresh = () => {};
    fetchWithTimeout = async (url, init) => {
      if (String(url).includes("api/settings")) {
        return { ok: true, json: async () => JSON.parse(init.body) };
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

  assert.deepEqual(Array.from(api.state.settings.visible_providers), ["codex"]);
  assert.deepEqual(Array.from(api.state.settings.provider_visible_base), ["codex"]);
  assert.equal(api.state.settings.provider_visibility_overrides.grok, false);
});

test("legacy provider order preserves current and saved provider ids", () => {
  const { api } = loadLegacy();
  const order = Array.from(api.selectedProviderOrder(baseSettings({
    provider_order: ["claude_code_api", "codex"],
    visible_providers: ["kimi_code", "future_provider"],
  })));

  assert.deepEqual(order.slice(0, 4), ["claude_code_api", "codex", "kimi_code", "future_provider"]);
});

test("legacy next-paint callback uses its timer when animation frames are suspended", () => {
  const frames = [];
  const { api, timers } = loadLegacy({
    requestAnimationFrame: (callback) => frames.push(callback),
  });
  let calls = 0;

  api.afterNextPaint(() => { calls += 1; });

  assert.equal(calls, 0);
  assert.equal(frames.length, 1);
  const fallback = timers.find((timer) => timer.delay === 100);
  assert.ok(fallback, "bounded first-paint fallback timer should be scheduled");
  fallback.fn();
  frames[0]();
  fallback.fn();
  assert.equal(calls, 1);
});

test("legacy provider meters expand by provider, weekly first", () => {
  const { api } = loadLegacy();
  api.state.settings = baseSettings();
  const card = api.renderProviderCard({
    provider: "antigravity", status: "supported",
    quotas: [
      {key:"gemini-5h", label:"Gemini 5h"}, {key:"gemini-weekly", label:"Gemini 7d"},
      {key:"3p-5h", label:"Other 5h"}, {key:"3p-weekly", label:"Other 7d"},
    ],
  }, Date.now(), false);
  const body = findByDataset(card, "region", "provider-body");
  const button = findBySelector(findBySelector(card, ".provider-name-row"), ".quota-more");
  const meters = body.children.find(node => node.classList.contains("provider-quotas"));
  const labels = () => meters.children.map(meter => collectText(meter.children[1]));
  assert.deepEqual(labels(), ["Gemini 7d", "Gemini 5h"]);
  button._listeners.click[0]();
  assert.deepEqual(labels(), ["Gemini 7d", "Gemini 5h", "Other 7d", "Other 5h"]);
  button._listeners.click[0]();
  assert.equal(meters.children.length, 2);
});

test("legacy settings expose all built-in themes, swatches, and Proxy entry when available", () => {
  const { api, context } = loadLegacy();
  const drawer = new FakeElement("section");
  context.document.querySelector = (selector) => selector === '[data-region="settings"]' ? drawer : new FakeElement("div");
  context.document.documentElement.dataset.proxyAvailable = "1";
  context.document.documentElement.dataset.proxyStatus = "0";
  const settings = Object.assign(baseSettings(), { visual_theme: "nord", language: "zh" });

  api.renderSettingsDrawer(settings);

  const select = findByDataset(drawer, "setting", "visual_theme");
  assert.equal(select?.children.length, 8);
  assert.equal(select?.value, "nord");
  const nordSwatch = findByDataset(drawer, "visualThemeSwatch", "nord");
  assert.equal(nordSwatch?.attributes.get("aria-pressed"), "true");
  const proxyBtn = findByDataset(drawer, "action", "open-proxy-manager");
  assert.ok(proxyBtn);
  assert.ok(collectText(proxyBtn).includes("Proxy 管理"));
});

await runTests();
