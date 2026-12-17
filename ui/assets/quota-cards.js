// Keep each model's windows together in first-seen group order. Other quotas
// keep their own slots. This presentation order never mutates the snapshot.
function orderedCardQuotas(quotas) {
  const groups = new Map();
  for (const quota of quotas) {
    const key = canonicalQuotaKey(quota.key);
    const window = key.match(/^(?:(.+)[-_])?(seven_day|weekly|7d|five_hour|5h)$/i)
      || String(quota.label || "").match(/^(?:(.+)\s+)?(7d|5h)$/i);
    const group = window ? window[1] || "" : quota;
    if (!groups.has(group)) groups.set(group, { weekly: [], other: [] });
    const bucket = groups.get(group);
    if (window && /^(seven_day|weekly|7d)$/i.test(window[2])) bucket.weekly.push(quota);
    else bucket.other.push(quota);
  }
  return Array.from(groups.values()).flatMap(({ weekly, other }) => weekly.concat(other));
}

// The provider name and More are sibling controls. The header still handles
// clicks on non-interactive content through the delegated event handlers.
function providerNameRow(plan, collapsed, canCollapse) {
  const toggle = canCollapse ? {
    role: "button", tabindex: "0", "aria-expanded": String(!collapsed),
  } : {};
  return el("div", { class: "provider-name-row" },
    el("span", { class: "provider-status-dot" }),
    el("span", { class: "provider-name", ...toggle }, plan.display_name || plan.provider),
  );
}

function fillCardQuotas(list, nameRow, plan, quotas, renderRow) {
  const id = providerId(plan);
  const ordered = orderedCardQuotas(quotas);
  const limit = 2;
  const extra = ordered.length - limit;
  const button = extra > 0 ? el("button", {
    type: "button", class: "quota-more",
    onClick: () => {
      if (state.expandedQuotaProviders.has(id)) state.expandedQuotaProviders.delete(id);
      else state.expandedQuotaProviders.add(id);
      update();
    },
  }) : null;

  function update() {
    const expanded = state.expandedQuotaProviders.has(id);
    const visible = expanded ? ordered : ordered.slice(0, limit);
    list.dataset.count = String(Math.min(limit, visible.length));
    list.innerHTML = "";
    for (const quota of visible) list.appendChild(renderRow(quota));
    if (!button) return;
    const label = expanded ? t("breakdown.showLess") : t("breakdown.more", { count: extra });
    button.textContent = label;
    button.setAttribute("aria-expanded", String(expanded));
    button.setAttribute("aria-label", (plan.display_name || id) + " · " + label);
  }

  update();
  if (button) nameRow.appendChild(button);
}
