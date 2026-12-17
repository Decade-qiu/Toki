(() => {
  const bridge = window.webkit?.messageHandlers?.decadeAction;
  const entry = document.getElementById('gemini-proxy-entry');
  if (!entry || !bridge) return;
  const labelsByLang = {
    en: 'Proxy',
    zh: '代理',
    'zh-hant': '代理',
    ja: 'プロキシ',
    ko: '프록시',
    es: 'Proxy',
    fr: 'Proxy',
    de: 'Proxy',
    pt: 'Proxy',
    ru: 'Прокси',
    it: 'Proxy',
  };
  const states = {
    en: ['Off', 'On', 'Busy', 'Error', 'Offline'],
    zh: ['关闭', '运行中', '切换中', '异常', '离线'],
    'zh-hant': ['關閉', '執行中', '切換中', '異常', '離線'],
    ja: ['オフ', 'オン', '切替中', '異常', 'オフライン'],
    ko: ['꺼짐', '켜짐', '전환 중', '오류', '오프라인'],
    es: ['Apagado', 'Activo', 'Ocupado', 'Error', 'Sin conexión'],
    fr: ['Inactif', 'Actif', 'En cours', 'Erreur', 'Hors ligne'],
    de: ['Aus', 'Ein', 'Aktiv…', 'Fehler', 'Offline'],
    pt: ['Inativo', 'Ativo', 'Ocupado', 'Erro', 'Offline'],
    ru: ['Выкл', 'Вкл', 'Занят', 'Ошибка', 'Офлайн'],
    it: ['Spento', 'Attivo', 'In corso', 'Errore', 'Offline'],
  };
  const currentContext = () => {
    const root = document.documentElement;
    return {
      theme: root.dataset.theme || 'system',
      systemTheme: root.dataset.systemTheme || '',
      visualTheme: root.dataset.visualTheme || 'default',
      language: root.lang || 'en',
    };
  };
  const updateLabel = () => {
    const lang = document.documentElement.lang || 'en';
    const titleLabel = labelsByLang[lang] || labelsByLang.en;
    const stateList = states[lang] || states.en;
    const labelEl = entry.querySelector('.gp-label');
    if (labelEl) labelEl.textContent = titleLabel;
    const stateLabel = stateList[entry.dataset.status];
    if (!stateLabel) return;
    const stateEl = entry.querySelector('.gp-state');
    if (stateEl) stateEl.textContent = stateLabel;
    entry.title = titleLabel + ' · ' + stateLabel + (entry.dataset.status === '4' ? ' (Clash)' : '');
    entry.setAttribute('aria-label', entry.title);
  };
  const syncContext = () => {
    bridge.postMessage(Object.assign({ action: 'proxy_context' }, currentContext()));
  };
  window.decadeOpenProxyPage = (tab = '') => {
    const payload = Object.assign({ action: 'proxy_page' }, currentContext());
    if (tab) payload.tab = tab;
    bridge.postMessage(payload);
  };
  new MutationObserver((records) => {
    let langChanged = false;
    let contextChanged = false;
    for (const rec of records) {
      if (rec.attributeName === 'lang') {
        langChanged = true;
        contextChanged = true;
      } else if (
        rec.attributeName === 'data-theme' ||
        rec.attributeName === 'data-visual-theme' ||
        rec.attributeName === 'data-system-theme'
      ) {
        contextChanged = true;
      }
    }
    if (langChanged) updateLabel();
    if (contextChanged) syncContext();
  }).observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['lang', 'data-theme', 'data-visual-theme', 'data-system-theme'],
  });
  window.decadeProxyBadge = code => {
    if (!Number.isInteger(code) || !states.en[code]) return;
    entry.dataset.status = String(code);
    document.documentElement.dataset.proxyAvailable = '1';
    document.documentElement.dataset.proxyStatus = String(code);
    updateLabel();
    entry.hidden = false;
    window.dispatchEvent(new CustomEvent('decadeProxyStateChanged', { detail: { code } }));
  };
  entry.addEventListener('click', () => window.decadeOpenProxyPage());
  const update = () => {
    syncContext();
    bridge.postMessage({ action: 'proxy_status' });
  };
  window.addEventListener('decadePopoverShown', update);
  update();
})();
