(() => {
  // =========================================================================
  // 1. Theme & Language Sync (synced with Vue console `app_theme` & `app_lang`)
  // =========================================================================
  const THEME_KEY = 'app_theme';
  const LANGUAGE_KEY = 'app_lang';
  const themeBtn = document.getElementById('theme-toggle');
  const colorSchemeMeta = document.querySelector('meta[name="color-scheme"]');
  const themeColorMeta = document.querySelector('meta[name="theme-color"]');
  const darkMediaQuery =
    typeof window.matchMedia === 'function'
      ? window.matchMedia('(prefers-color-scheme: dark)')
      : null;

  function readStoredTheme() {
    try {
      const raw = localStorage.getItem(THEME_KEY);
      if (raw === 'dark' || raw === 'light') return raw;
    } catch {
      // Storage blocked; fall back to system preference
    }
    return '';
  }

  function resolveTheme() {
    const stored = readStoredTheme();
    if (stored) return stored;
    if (darkMediaQuery && darkMediaQuery.matches) return 'dark';
    return 'light';
  }

  function currentSiteLang() {
    return (document.documentElement.lang || '').toLowerCase().startsWith('en') ? 'en' : 'zh';
  }

  function persistLanguage(lang) {
    const normalized = String(lang || '').toLowerCase().startsWith('en') ? 'en' : 'zh';
    try {
      localStorage.setItem(LANGUAGE_KEY, normalized);
    } catch {
      // Persistence blocked; continue navigation
    }
  }

  function applyTheme(next) {
    const mode = next === 'dark' ? 'dark' : 'light';
    document.documentElement.dataset.theme = mode;
    if (colorSchemeMeta) colorSchemeMeta.setAttribute('content', mode);
    if (themeColorMeta) {
      themeColorMeta.setAttribute('content', mode === 'dark' ? '#0d1117' : '#f6f7f9');
    }
    if (themeBtn) {
      themeBtn.setAttribute('aria-pressed', String(mode === 'dark'));
      const label =
        mode === 'dark'
          ? themeBtn.dataset.labelLight || 'Switch to light theme'
          : themeBtn.dataset.labelDark || 'Switch to dark theme';
      themeBtn.setAttribute('aria-label', label);
      themeBtn.setAttribute('title', label);
    }
  }

  applyTheme(resolveTheme());

  themeBtn?.addEventListener('click', () => {
    const next = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
    applyTheme(next);
    try {
      localStorage.setItem(THEME_KEY, next);
    } catch {
      // Persistence blocked; still works for current page view
    }
  });

  if (darkMediaQuery) {
    const onSystemThemeChange = () => {
      if (!readStoredTheme()) {
        applyTheme(resolveTheme());
      }
    };
    if (typeof darkMediaQuery.addEventListener === 'function') {
      darkMediaQuery.addEventListener('change', onSystemThemeChange);
    } else if (typeof darkMediaQuery.addListener === 'function') {
      darkMediaQuery.addListener(onSystemThemeChange);
    }
  }

  // Persist language choice to localStorage['app_lang'] when switching language or entering /app console
  // (切换语言或进入 /app 控制台时将语言同步写入 localStorage['app_lang']，与 SPA 控制台无缝衔接)
  document.addEventListener('click', (event) => {
    const langLink = event.target?.closest?.('a[data-lang-switch], a[hreflang]');
    if (langLink) {
      const code = langLink.dataset.langSwitch || langLink.getAttribute('hreflang') || '';
      if (code) persistLanguage(code);
      return;
    }
    const appLink = event.target?.closest?.('a[href]');
    if (!appLink) return;
    const rawHref = appLink.getAttribute('href') || '';
    if (rawHref === '/app' || rawHref.startsWith('/app?') || rawHref.startsWith('/app/')) {
      persistLanguage(currentSiteLang());
    }
  });

  // =========================================================================
  // 1b. Auth-Aware Header & CTA Verification (synced with Vue `app_token`)
  // =========================================================================
  const TOKEN_KEY = 'app_token';
  const headerAuthControls = document.getElementById('header-auth-controls');
  const headerUserLabel = document.getElementById('header-user-label');
  const logoutTriggers = Array.from(document.querySelectorAll('[data-logout-trigger]'));
  const authCtaLinks = Array.from(document.querySelectorAll('a[data-auth-cta]'));
  let isAuthenticated = false;
  let authVerifySeq = 0;
  let onAuthStateChange = null;

  function readStoredToken() {
    try {
      const raw = localStorage.getItem(TOKEN_KEY);
      return raw && raw.trim() ? raw.trim() : '';
    } catch {
      return '';
    }
  }

  function removeStoredTokenIfMatches(expected) {
    try {
      const current = localStorage.getItem(TOKEN_KEY);
      if (current && current.trim() === expected) {
        localStorage.removeItem(TOKEN_KEY);
      }
    } catch {
      // Storage blocked; skip cleanup
    }
  }

  function syncAuthCtaLinks(authed) {
    authCtaLinks.forEach((link) => {
      const href = authed ? link.dataset.authedHref : link.dataset.guestHref;
      const label = authed ? link.dataset.authedLabel : link.dataset.guestLabel;
      if (href) link.setAttribute('href', href);
      if (label) link.textContent = label;
    });
  }

  function applyGuestState() {
    isAuthenticated = false;
    delete document.documentElement.dataset.authed;
    if (headerAuthControls) headerAuthControls.setAttribute('hidden', '');
    if (headerUserLabel) {
      headerUserLabel.textContent = '';
      headerUserLabel.removeAttribute('title');
      headerUserLabel.setAttribute('hidden', '');
    }
    syncAuthCtaLinks(false);
    if (typeof onAuthStateChange === 'function') onAuthStateChange(false);
  }

  function applyAuthedState(user) {
    isAuthenticated = true;
    document.documentElement.dataset.authed = '1';
    if (headerAuthControls) headerAuthControls.removeAttribute('hidden');
    if (headerUserLabel) {
      const display =
        (user && typeof user.nickname === 'string' && user.nickname.trim()) ||
        (user && typeof user.email === 'string' && user.email.trim()) ||
        '';
      if (display) {
        headerUserLabel.textContent = display;
        if (user && typeof user.email === 'string' && user.email.trim()) {
          headerUserLabel.title = user.email.trim();
        } else {
          headerUserLabel.removeAttribute('title');
        }
        headerUserLabel.removeAttribute('hidden');
      } else {
        headerUserLabel.textContent = '';
        headerUserLabel.removeAttribute('title');
        headerUserLabel.setAttribute('hidden', '');
      }
    }
    syncAuthCtaLinks(true);
    if (typeof onAuthStateChange === 'function') onAuthStateChange(true);
  }

  async function verifyStoredSession() {
    const seq = ++authVerifySeq;
    const token = readStoredToken();
    if (!token) {
      applyGuestState();
      return 'guest';
    }

    // Keep optimistic auth UI active while verifying with GET /api/me (验活返回前保持顶栏与 CTA 一致，防闪烁)
    document.documentElement.dataset.authed = '1';
    if (headerAuthControls) headerAuthControls.removeAttribute('hidden');
    syncAuthCtaLinks(true);

    const headers = {
      Authorization: `Bearer ${token}`,
      'Accept-Language': document.documentElement.lang || 'zh-CN',
    };

    try {
      const resp = await fetch('/api/me', {
        method: 'GET',
        headers,
      });
      if (seq !== authVerifySeq) return isAuthenticated ? 'authed' : 'unknown';
      if (resp.status === 401) {
        removeStoredTokenIfMatches(token);
        applyGuestState();
        return 'guest';
      }
      if (!resp.ok) {
        return 'unknown';
      }
      let body = null;
      try {
        body = await resp.json();
      } catch {
        body = null;
      }
      if (seq !== authVerifySeq) return isAuthenticated ? 'authed' : 'unknown';
      applyAuthedState(body && typeof body === 'object' ? body.user : null);
      return 'authed';
    } catch {
      // Network error: preserve local token without forcing sign-out
      return 'unknown';
    }
  }

  window.addEventListener('storage', (event) => {
    if (event.key === THEME_KEY || event.key === null) {
      applyTheme(resolveTheme());
    }
    if (event.key === TOKEN_KEY || event.key === null) {
      verifyStoredSession();
    }
  });

  let logoutBusy = false;
  async function handleLogout() {
    if (logoutBusy) return;
    logoutBusy = true;
    const prevLabels = logoutTriggers.map((btn) => btn.dataset.idleLabel || btn.textContent || '');
    logoutTriggers.forEach((btn) => {
      btn.disabled = true;
      if (btn.dataset.busyLabel) {
        btn.textContent = btn.dataset.busyLabel;
      }
    });
    const token = readStoredToken();
    try {
      if (token) {
        await fetch('/api/auth/logout', {
          method: 'POST',
          headers: {
            Authorization: `Bearer ${token}`,
            'Accept-Language': document.documentElement.lang || 'zh-CN',
          },
        });
      }
    } catch {
      // Clear local session regardless of network failure
    } finally {
      try {
        localStorage.removeItem(TOKEN_KEY);
      } catch {
        // Storage blocked
      }
      applyGuestState();
      logoutTriggers.forEach((btn, idx) => {
        btn.disabled = false;
        btn.textContent = prevLabels[idx];
      });
      logoutBusy = false;
      window.location.reload();
    }
  }

  logoutTriggers.forEach((btn) => {
    btn.addEventListener('click', handleLogout);
  });

  window.addEventListener('pageshow', (event) => {
    if (event.persisted) {
      verifyStoredSession();
    }
  });

  // =========================================================================
  // 2. Accessible Tabs (Arrow/Home/End + hidden="until-found" + beforematch)
  // =========================================================================
  function initTabs(root, tabSelector, panelSelector, options = {}) {
    if (!root) return null;
    const tablist = root.querySelector('[role="tablist"]');
    const tabs = Array.from(root.querySelectorAll(tabSelector));
    const panels = Array.from(root.querySelectorAll(panelSelector));
    if (!tablist || tabs.length === 0 || panels.length === 0) return null;
    const onSelect = typeof options.onSelect === 'function' ? options.onSelect : null;

    function selectTab(nextTab, moveFocus = false, scrollTab = true) {
      if (!nextTab) return;
      tabs.forEach((tab, idx) => {
        const active = tab === nextTab;
        tab.setAttribute('aria-selected', String(active));
        tab.tabIndex = active ? 0 : -1;
        const panel = panels[idx];
        if (panel) {
          if (active) {
            panel.removeAttribute('hidden');
            panel.tabIndex = 0;
          } else {
            panel.setAttribute('hidden', 'until-found');
            panel.removeAttribute('tabindex');
          }
        }
      });
      if (scrollTab) {
        nextTab.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      }
      if (moveFocus) nextTab.focus();
      if (onSelect) onSelect(nextTab);
    }

    tabs.forEach((tab) => {
      tab.addEventListener('click', () => selectTab(tab, false, true));
    });

    tablist.addEventListener('keydown', (e) => {
      const currentIdx = tabs.indexOf(document.activeElement);
      if (currentIdx === -1) return;
      let nextIdx = -1;
      if (e.key === 'ArrowRight') nextIdx = (currentIdx + 1) % tabs.length;
      else if (e.key === 'ArrowLeft') nextIdx = (currentIdx - 1 + tabs.length) % tabs.length;
      else if (e.key === 'Home') nextIdx = 0;
      else if (e.key === 'End') nextIdx = tabs.length - 1;
      if (nextIdx !== -1) {
        e.preventDefault();
        selectTab(tabs[nextIdx], true, true);
      }
    });

    panels.forEach((panel, idx) => {
      panel.addEventListener('beforematch', () => {
        if (tabs[idx]) selectTab(tabs[idx], false, true);
      });
    });

    return {
      selectByData(key, value, scrollTab = false) {
        const target = tabs.find((tab) => tab.dataset[key] === value);
        if (target) selectTab(target, false, scrollTab);
      },
    };
  }

  initTabs(
    document.querySelector('.preview-shell'),
    '.preview-tab[role="tab"]',
    '.preview-panel[role="tabpanel"]'
  );

  const deployModeBtns = Array.from(
    document.querySelectorAll('#self-host .deploy-mode-btn[data-deploy-mode]')
  );
  function syncDeployModeBtns(mode) {
    deployModeBtns.forEach((btn) => {
      btn.setAttribute('aria-pressed', String(btn.dataset.deployMode === mode));
    });
  }
  const deployTabsCtrl = initTabs(
    document.querySelector('#self-host .code-card'),
    '.code-tab[role="tab"]',
    '.code-panel[role="tabpanel"]',
    {
      onSelect(tab) {
        if (tab?.dataset.deployMode) syncDeployModeBtns(tab.dataset.deployMode);
      },
    }
  );
  if (deployModeBtns.length > 0 && deployTabsCtrl) {
    const deployModesGroup = document.querySelector('#self-host .deploy-modes');
    function selectDeployMode(btn, moveFocus = false) {
      const mode = btn?.dataset.deployMode;
      if (!mode) return;
      syncDeployModeBtns(mode);
      deployTabsCtrl.selectByData('deployMode', mode, false);
      if (moveFocus) btn.focus();
    }
    deployModeBtns.forEach((btn) => {
      btn.addEventListener('click', () => selectDeployMode(btn, false));
    });
    deployModesGroup?.addEventListener('keydown', (e) => {
      const currentIdx = deployModeBtns.indexOf(document.activeElement);
      if (currentIdx === -1) return;
      let nextIdx = -1;
      if (e.key === 'ArrowRight') nextIdx = (currentIdx + 1) % deployModeBtns.length;
      else if (e.key === 'ArrowLeft') {
        nextIdx = (currentIdx - 1 + deployModeBtns.length) % deployModeBtns.length;
      } else if (e.key === 'Home') nextIdx = 0;
      else if (e.key === 'End') nextIdx = deployModeBtns.length - 1;
      if (nextIdx !== -1) {
        e.preventDefault();
        selectDeployMode(deployModeBtns[nextIdx], true);
      }
    });
  }

  // =========================================================================
  // 2b. Homepage Multi-Channel Alert Bubble Switcher (#panel-alert)
  // =========================================================================
  function initAlertShowcase(root) {
    if (!root) return;
    const tablist = root.querySelector('.alert-ch-tabs[role="tablist"]');
    const buttons = Array.from(root.querySelectorAll('.alert-ch-btn[data-alert-channel]'));
    const frames = Array.from(root.querySelectorAll('.alert-client-frame[data-alert-panel]'));
    if (!tablist || buttons.length === 0 || frames.length === 0) return;

    function selectChannel(channel, moveFocus = false) {
      let activeBtn = null;
      buttons.forEach((btn) => {
        const active = btn.dataset.alertChannel === channel;
        btn.setAttribute('aria-selected', String(active));
        btn.tabIndex = active ? 0 : -1;
        if (active) activeBtn = btn;
      });
      frames.forEach((frame) => {
        if (frame.dataset.alertPanel === channel) {
          frame.removeAttribute('hidden');
          frame.tabIndex = 0;
        } else {
          frame.setAttribute('hidden', '');
          frame.removeAttribute('tabindex');
        }
      });
      if (moveFocus && activeBtn) activeBtn.focus();
    }

    buttons.forEach((btn) => {
      btn.addEventListener('click', () => {
        if (btn.dataset.alertChannel) selectChannel(btn.dataset.alertChannel, false);
      });
    });

    tablist.addEventListener('keydown', (e) => {
      const currentIdx = buttons.indexOf(document.activeElement);
      if (currentIdx === -1) return;
      let nextIdx = -1;
      if (e.key === 'ArrowRight') nextIdx = (currentIdx + 1) % buttons.length;
      else if (e.key === 'ArrowLeft') nextIdx = (currentIdx - 1 + buttons.length) % buttons.length;
      else if (e.key === 'Home') nextIdx = 0;
      else if (e.key === 'End') nextIdx = buttons.length - 1;
      if (nextIdx !== -1) {
        e.preventDefault();
        const nextBtn = buttons[nextIdx];
        if (nextBtn?.dataset.alertChannel) selectChannel(nextBtn.dataset.alertChannel, true);
      }
    });
  }

  initAlertShowcase(document.querySelector('[data-alert-showcase]'));

  // =========================================================================
  // 3. Keyless Instant Ratio Check (#quick-check -> POST /api/sites/preview)
  // =========================================================================
  const quickBox = document.getElementById('quick-check');
  const quickForm = document.getElementById('quick-check-form');
  const urlInput = document.getElementById('quick-url-input');
  const submitBtn = document.getElementById('quick-submit-btn');
  const customPathBtn = document.getElementById('custom-path-btn');
  const customPathRow = document.getElementById('custom-path-row');
  const customPathInput = document.getElementById('custom-path-input');
  const publishSnapshotCheckbox = document.getElementById('quick-publish-snapshot');
  const quickResult = document.getElementById('quick-result');
  const protoBtns = Array.from(document.querySelectorAll('.proto-btn'));
  const sampleChips = Array.from(document.querySelectorAll('.sample-chip'));

  // =========================================================================
  // 2c. Global Toast + 2x (2400x1260) Canvas Share Card PNG Exporter
  // =========================================================================
  const toastEl = document.getElementById('rw-toast');
  let toastTimer = null;
  function showToast(message) {
    if (!toastEl || !message) return;
    clearTimeout(toastTimer);
    toastEl.textContent = String(message);
    toastEl.removeAttribute('hidden');
    toastTimer = setTimeout(() => {
      toastEl.setAttribute('hidden', '');
    }, 3200);
  }

  function formatMicrosForCanvas(micros) {
    if (typeof micros !== 'number' || !Number.isFinite(micros)) return '-';
    const raw = BigInt(Math.trunc(micros));
    const sign = raw < 0n ? '-' : '';
    const abs = raw < 0n ? -raw : raw;
    const whole = abs / 1000000n;
    const rem = abs % 1000000n;
    let frac = rem.toString().padStart(6, '0').replace(/0+$/, '');
    if (frac.length < 2) frac = frac.padEnd(2, '0');
    return `${sign}${whole.toString()}.${frac}×`;
  }

  function exportShareCardPNG(cardData) {
    const isENPage = (document.documentElement.lang || '').toLowerCase().startsWith('en');
    const host = (cardData && cardData.host) || 'relay.example';
    const protocol = (cardData && cardData.protocol) || 'Sub2API';
    const ratioPath = (cardData && cardData.ratio_path) || '';
    const timeCST = (cardData && cardData.time_cst) || new Date().toISOString().slice(0, 19).replace('T', ' ') + ' UTC';
    const shortURL = (cardData && cardData.url) || window.location.host;
    const groups = Array.isArray(cardData && cardData.groups) ? cardData.groups.slice(0, 4) : [];

    // Render 2x Retina resolution (2400x1260) for crisp sharing on IM / X / Reddit
    // (按 2x 视网膜分辨率 2400x1260 绘制，便于社区发帖与群聊分享清晰展示)
    const canvas = document.createElement('canvas');
    canvas.width = 2400;
    canvas.height = 1260;
    const ctx = canvas.getContext('2d');
    if (!ctx) {
      showToast(isENPage ? 'Canvas export is not supported in this browser.' : '当前浏览器不支持 Canvas 导出。');
      return;
    }
    ctx.scale(2, 2);

    const grad = ctx.createLinearGradient(0, 0, 1200, 630);
    grad.addColorStop(0, '#ffffff');
    grad.addColorStop(0.6, '#f4f9fd');
    grad.addColorStop(1, '#e8f5fc');
    ctx.fillStyle = grad;
    ctx.fillRect(0, 0, 1200, 630);

    ctx.strokeStyle = '#bfe0f0';
    ctx.lineWidth = 4;
    ctx.strokeRect(2, 2, 1196, 626);
    ctx.fillStyle = '#0088cc';
    ctx.fillRect(4, 4, 1192, 6);

    ctx.fillStyle = '#006699';
    ctx.font = 'bold 26px Inter, -apple-system, BlinkMacSystemFont, sans-serif';
    ctx.fillText(
      isENPage ? 'RatioWatch · Public Ratio Snapshot' : '倍率监控服务 RatioWatch · 公开查价快照',
      56,
      78
    );

    ctx.fillStyle = '#e9f6ef';
    ctx.strokeStyle = '#b7e4cc';
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.roundRect(844, 46, 300, 44, 22);
    ctx.fill();
    ctx.stroke();

    ctx.fillStyle = '#146c43';
    ctx.font = 'bold 20px Inter, -apple-system, BlinkMacSystemFont, sans-serif';
    ctx.textAlign = 'center';
    ctx.fillText(isENPage ? 'Zero API Key Verified' : '零 API Key 公开接口验证', 994, 75);
    ctx.textAlign = 'left';

    ctx.fillStyle = '#111827';
    ctx.font = 'bold 48px "SF Mono", Menlo, Monaco, Consolas, monospace';
    ctx.fillText(host.slice(0, 34), 56, 178);

    ctx.fillStyle = '#4b5563';
    ctx.font = '22px "SF Mono", Menlo, Monaco, Consolas, monospace';
    const metaLine = [timeCST, protocol, ratioPath].filter(Boolean).join(' · ');
    ctx.fillText(metaLine.slice(0, 74), 56, 224);

    if (groups.length > 0) {
      groups.forEach((g, idx) => {
        const x = 56 + idx * 276;
        const y = 278;
        ctx.fillStyle = '#ffffff';
        ctx.strokeStyle = '#d5e4ef';
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.roundRect(x, y, 256, 174, 14);
        ctx.fill();
        ctx.stroke();

        const gName = String(g.name || g.group_key || `group-${idx + 1}`).slice(0, 16);
        ctx.fillStyle = '#4b5563';
        ctx.font = '600 22px Inter, -apple-system, BlinkMacSystemFont, sans-serif';
        ctx.fillText(gName, x + 22, y + 48);

        const micros = Number(g.ratio_micros || 0);
        let valColor = '#006699';
        if (micros >= 1250000) valColor = '#9c2b31';
        else if (micros > 0 && micros <= 900000) valColor = '#146c43';
        ctx.fillStyle = valColor;
        ctx.font = 'bold 40px "SF Mono", Menlo, Monaco, Consolas, monospace';
        ctx.fillText(formatMicrosForCanvas(micros), x + 22, y + 114);

        ctx.fillStyle = '#6b7280';
        ctx.font = '16px "SF Mono", Menlo, Monaco, Consolas, monospace';
        ctx.fillText(`micros: ${Math.trunc(micros).toLocaleString('en-US')}`, x + 22, y + 150);
      });
    }

    ctx.strokeStyle = '#d5e4ef';
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(56, 528);
    ctx.lineTo(1144, 528);
    ctx.stroke();

    ctx.fillStyle = '#4b5563';
    ctx.font = '20px Inter, -apple-system, BlinkMacSystemFont, sans-serif';
    ctx.fillText(
      isENPage
        ? 'Objective records · MIT Open Source · Zero API key storage'
        : '客观留痕 · MIT 开源 · 零 API Key 留存',
      56,
      576
    );

    ctx.fillStyle = '#006699';
    ctx.font = 'bold 22px "SF Mono", Menlo, Monaco, Consolas, monospace';
    ctx.textAlign = 'right';
    ctx.fillText(String(shortURL).slice(0, 42), 1144, 576);
    ctx.textAlign = 'left';

    try {
      const link = document.createElement('a');
      const safeName = host.replace(/[^a-zA-Z0-9.-]+/g, '-');
      link.download = `ratiowatch-${safeName}-2x.png`;
      link.href = canvas.toDataURL('image/png');
      link.click();
      showToast(isENPage ? 'Exported 2x watermarked PNG share card.' : '已导出 2x 高清带水印 PNG 分享图。');
    } catch {
      showToast(isENPage ? 'Unable to trigger PNG download.' : '无法触发 PNG 下载，请重试。');
    }
  }

  const resultDialog = document.getElementById('quick-result-dialog');
  const dlgHostEl = document.getElementById('qr-dlg-host');
  const dlgProtoEl = document.getElementById('qr-dlg-proto');
  const dlgPathEl = document.getElementById('qr-dlg-path');
  const dlgStrippedEl = document.getElementById('qr-dlg-stripped');
  const dlgVisitEl = document.getElementById('qr-dlg-visit');
  const dlgCloseBtn = document.getElementById('qr-dlg-close');
  const dlgKpiCountEl = document.getElementById('qr-dlg-kpi-count');
  const dlgKpiMinEl = document.getElementById('qr-dlg-kpi-min');
  const dlgKpiMedianEl = document.getElementById('qr-dlg-kpi-median');
  const dlgKpiMaxEl = document.getElementById('qr-dlg-kpi-max');
  const dlgSearchInput = document.getElementById('qr-dlg-search');
  const dlgSortBtns = Array.from(document.querySelectorAll('.qr-sort-pill[data-qr-sort]'));
  const dlgGridEl = document.getElementById('qr-dlg-grid');
  const dlgSnapEl = document.getElementById('qr-dlg-snap');
  const dlgCtaTextEl = document.getElementById('qr-dlg-cta-text');
  const dlgCtaLinkEl = document.getElementById('qr-dlg-cta-link');

  if (quickBox && quickForm && urlInput && quickResult) {
    const isEN = (document.documentElement.lang || '').toLowerCase().startsWith('en');
    const msg = {
      emptyUrl: isEN
        ? 'Enter a relay site URL or domain, e.g. https://relay.example.com/'
        : '请输入中转站官网地址或域名，例如 https://relay.example.com/',
      badScheme: isEN
        ? 'Only https:// URLs or bare domains are allowed.'
        : '仅支持 https:// 网址或裸域名，已拦截非法协议。',
      badUrl: isEN
        ? 'Invalid URL format. Check the domain name and try again.'
        : '网址格式无法解析，请检查域名是否正确。',
      hasCreds: isEN
        ? 'Do not include credentials or API keys — a public domain is enough.'
        : '无需填写账号密码或凭据，仅提供公开域名即可。',
      ssrf: isEN
        ? 'Blocked by SSRF guard: bare IPs, localhost, and private domains are forbidden.'
        : '命中 SSRF 安全拦截：禁止探测裸 IP、localhost 或内网域名。',
      noTld: isEN
        ? 'Enter a complete public domain with a top-level suffix.'
        : '请输入完整公开域名（含顶级域后缀）。',
      badPath: isEN
        ? 'Custom path must start with "/" and stay under 256 characters.'
        : '自定义路径必须以 "/" 开头且不超过 256 个字符。',
      loading: isEN
        ? 'Probing public ratio endpoint without credentials…'
        : '正在免 Key 探测公开分组倍率接口…',
      btnIdle: submitBtn?.textContent?.trim() || (isEN ? 'Check Ratios' : '立即查倍率'),
      btnBusy: isEN ? 'Checking…' : '探测中…',
      strippedPrefix: isEN ? 'Auto-stripped path ' : '已自动剥离尾部路径 ',
      kpiGroups: (n) => (isEN ? (n === 1 ? '1 group' : `${n} groups`) : `${n} 组`),
      summaryPrefix: (n) => (isEN ? (n === 1 ? '1 group' : `${n} groups`) : `共 ${n} 组`),
      viewDetails: isEN ? 'View details' : '查看明细',
      watchSite: isEN ? 'Start 5-min Monitor' : '开启 5 分钟监控',
      watchSiteAuthed: isEN ? 'Open Console' : '前往监控',
      emptyGroups: isEN
        ? 'Endpoint responded, but no public group multipliers were found.'
        : '接口已响应，但未返回公开分组倍率数据。',
      emptyFilter: isEN ? 'No matching groups found.' : '没有匹配的分组名称',
      snapSaved: isEN ? 'Permanent snapshot: ' : '永久查价快照：',
      snapReused: isEN ? 'Reused snapshot (10m): ' : '10 分钟内倍率未变，已复用快照：',
      snapUnsaved: isEN ? 'Shareable 2x image ready' : '支持导出 2x 带水印查价分享图',
      copySnapBtn: isEN ? 'Copy Permalink' : '复制永久链接',
      exportPngBtn: isEN ? 'Export 2x PNG' : '导出 2x 分享图',
      viewProfileBtn: isEN ? 'Site Archive' : '查看历史档案',
      ctaText: isEN
        ? 'Keyless preview succeeded · Track 5-min diffs, upper caps, and real-time webhook alerts.'
        : '免 Key 试测成功 · 加入监控后每 5 分钟对比涨跌并推送告警',
      ctaBtn: isEN ? 'Sign up & Monitor' : '开启 5 分钟监控',
      ctaTextAuthed: isEN
        ? 'Keyless preview succeeded · Open Console to prefill and track 5-min diffs & alerts.'
        : '免 Key 试测成功 · 直达控制台自动预填并开启每 5 分钟监控与告警。',
      ctaBtnAuthed: isEN ? 'Open Console & Watch' : '前往控制台添加关注',
      rateLimited: isEN
        ? 'Too many preview requests from this IP. Please wait a minute and retry.'
        : '当前 IP 试测次数已达每分钟上限，请稍后再试。',
      networkErr: isEN
        ? 'Network request failed. Check your connection or try self-hosting with a proxy.'
        : '请求失败，请检查网络连接或稍后重试。',
    };

    let selectedProto = 'auto';
    let inFlight = false;
    let lastPreviewCta = null;
    const previewState = {
      groups: [],
      query: '',
      sort: 'default',
    };

    const MICRO_SCALE = 1000000n;
    const RATIO_LOW_MICROS = 250000;
    const RATIO_HIGH_MICROS = 1500000;

    function normalizeRatioMicros(raw) {
      if (typeof raw !== 'number' || !Number.isFinite(raw)) return null;
      return Math.trunc(raw);
    }

    function formatRatioMicros(micros) {
      if (typeof micros !== 'number' || !Number.isFinite(micros)) return '-';
      const raw = BigInt(Math.trunc(micros));
      const sign = raw < 0n ? '-' : '';
      const abs = raw < 0n ? -raw : raw;
      const whole = abs / MICRO_SCALE;
      const rem = abs % MICRO_SCALE;
      let frac = rem.toString().padStart(6, '0').replace(/0+$/, '');
      if (frac.length < 2) frac = frac.padEnd(2, '0');
      return `${sign}${whole.toString()}.${frac}×`;
    }

    function ratioToneClass(micros) {
      if (micros === null) return '';
      if (micros <= RATIO_LOW_MICROS) return 'is-low';
      if (micros >= RATIO_HIGH_MICROS) return 'is-high';
      return '';
    }

    function el(tag, className, text) {
      const node = document.createElement(tag);
      if (className) node.className = className;
      if (text !== undefined && text !== null) node.textContent = String(text);
      return node;
    }

    function buildSnapshotActionBar(data, resolvedHost, resolvedProto, resolvedPath, rawGroups) {
      const snapBar = el('div', 'qr-snap-bar');
      const snapInfo = el('div', 'qr-snap-info');
      let snapPath = '';
      if (data.snapshot_url) {
        snapPath = isEN && data.snapshot_url.startsWith('/r/')
          ? `/en${data.snapshot_url}`
          : data.snapshot_url;
        const snapLink = el('a', 'qr-snap-link', snapPath);
        snapLink.href = snapPath;
        snapInfo.append(
          document.createTextNode(data.reused ? msg.snapReused : msg.snapSaved),
          snapLink
        );
      } else {
        snapInfo.textContent = msg.snapUnsaved;
      }

      const snapActions = el('div', 'qr-snap-actions');
      if (snapPath) {
        const fullSnapUrl = `${window.location.origin}${snapPath}`;
        const copyBtn = el('button', 'btn btn-sm btn-secondary', msg.copySnapBtn);
        copyBtn.type = 'button';
        copyBtn.dataset.copyText = fullSnapUrl;
        snapActions.append(copyBtn);
      }

      const exportBtn = el('button', 'btn btn-sm btn-soft', msg.exportPngBtn);
      exportBtn.type = 'button';
      exportBtn.addEventListener('click', () => {
        exportShareCardPNG({
          host: resolvedHost,
          protocol: formatProtocolLabel(resolvedProto),
          ratio_path: resolvedPath,
          time_cst: new Date().toLocaleString('sv-SE', { timeZone: 'Asia/Shanghai' }) + ' CST',
          url: snapPath ? `${window.location.host}${snapPath}` : window.location.host,
          groups: rawGroups,
        });
      });
      snapActions.append(exportBtn);

      if (data.site_profile_url) {
        const profilePath = isEN && data.site_profile_url.startsWith('/site/')
          ? `/en${data.site_profile_url}`
          : data.site_profile_url;
        const profLink = el('a', 'btn btn-sm btn-secondary', msg.viewProfileBtn);
        profLink.href = profilePath;
        snapActions.append(profLink);
      }

      snapBar.append(snapInfo, snapActions);
      return snapBar;
    }

    function showError(text) {
      lastPreviewCta = null;
      previewState.groups = [];
      if (resultDialog && resultDialog.open) resultDialog.close();
      quickResult.removeAttribute('hidden');
      quickResult.replaceChildren(el('div', 'qr-error', text));
    }

    function showLoading() {
      lastPreviewCta = null;
      if (resultDialog && resultDialog.open) resultDialog.close();
      quickResult.removeAttribute('hidden');
      quickResult.replaceChildren(el('div', 'qr-loading', msg.loading));
    }

    function extractCleanHost(raw) {
      const trimmed = raw.trim();
      if (!trimmed) return { error: msg.emptyUrl };
      let candidate = trimmed;
      if (!/^https?:\/\//i.test(candidate)) {
        if (candidate.includes('://')) return { error: msg.badScheme };
        candidate = 'https://' + candidate;
      }
      let parsed;
      try {
        parsed = new URL(candidate);
      } catch {
        return { error: msg.badUrl };
      }
      if (parsed.username || parsed.password) {
        return { error: msg.hasCreds };
      }
      const hostname = parsed.hostname.toLowerCase();
      if (
        !hostname ||
        hostname === 'localhost' ||
        hostname.endsWith('.local') ||
        hostname.endsWith('.internal') ||
        /^\d{1,3}(\.\d{1,3}){3}$/.test(hostname) ||
        hostname.includes(':')
      ) {
        return { error: msg.ssrf };
      }
      if (!hostname.includes('.')) {
        return { error: msg.noTld };
      }
      const host = parsed.port ? `${hostname}:${parsed.port}` : hostname;
      const strippedPath = parsed.pathname && parsed.pathname !== '/' ? parsed.pathname : '';
      return { host, strippedPath };
    }

    function formatProtocolLabel(proto) {
      if (proto === 'sub2api') return 'Sub2API';
      if (proto === 'newapi') return 'New API';
      return proto;
    }

    function buildMonitorHref(authed, host, protocol, customPath) {
      const params = new URLSearchParams();
      if (authed) {
        if (host) params.set('prefill_host', host);
        if (protocol && protocol !== 'auto') params.set('prefill_protocol', protocol);
        if (customPath) params.set('prefill_path', customPath);
        const qs = params.toString();
        return qs ? `/app?${qs}` : '/app';
      }
      if (host) params.set('host', host);
      if (protocol && protocol !== 'auto') params.set('protocol', protocol);
      if (customPath) params.set('ratio_path', customPath);
      const qs = params.toString();
      return qs ? `/register?${qs}` : '/register';
    }

    function applyQuickCheckCta(authed) {
      if (!lastPreviewCta) return;
      const { summaryLinkEl, host, protocol, customPath } = lastPreviewCta;
      const href = buildMonitorHref(authed, host, protocol, customPath);

      if (dlgCtaLinkEl) {
        dlgCtaLinkEl.href = href;
        if (authed) delete dlgCtaLinkEl.dataset.authTrigger;
        else dlgCtaLinkEl.dataset.authTrigger = 'register';
        dlgCtaLinkEl.textContent = authed ? msg.ctaBtnAuthed : msg.ctaBtn;
      }
      if (dlgCtaTextEl) {
        dlgCtaTextEl.textContent = authed ? msg.ctaTextAuthed : msg.ctaText;
      }
      if (summaryLinkEl) {
        summaryLinkEl.href = href;
        if (authed) delete summaryLinkEl.dataset.authTrigger;
        else summaryLinkEl.dataset.authTrigger = 'register';
        summaryLinkEl.textContent = authed ? msg.watchSiteAuthed : msg.watchSite;
      }
    }

    onAuthStateChange = applyQuickCheckCta;

    function syncDialogSortButtons() {
      dlgSortBtns.forEach((btn) => {
        btn.setAttribute('aria-pressed', String(btn.dataset.qrSort === previewState.sort));
      });
    }

    function renderDialogGroups() {
      if (!dlgGridEl) return;
      const q = previewState.query.trim().toLowerCase();
      let list = previewState.groups.filter(
        (g) => !q || g.searchName.includes(q) || g.searchKey.includes(q)
      );

      if (previewState.sort === 'asc') {
        list = [...list].sort(
          (a, b) =>
            (a.ratioMicros === null ? Number.MAX_SAFE_INTEGER : a.ratioMicros) -
            (b.ratioMicros === null ? Number.MAX_SAFE_INTEGER : b.ratioMicros)
        );
      } else if (previewState.sort === 'desc') {
        list = [...list].sort(
          (a, b) =>
            (b.ratioMicros === null ? Number.MIN_SAFE_INTEGER : b.ratioMicros) -
            (a.ratioMicros === null ? Number.MIN_SAFE_INTEGER : a.ratioMicros)
        );
      }

      if (list.length === 0) {
        dlgGridEl.replaceChildren(el('div', 'qr-dlg-empty', msg.emptyFilter));
        return;
      }

      const frag = document.createDocumentFragment();
      for (const g of list) {
        const formatted = formatRatioMicros(g.ratioMicros);
        const cell = el('div', 'qr-dlg-cell');
        cell.title = `${g.displayName} · ${formatted}`;
        const nameEl = el('span', 'qr-dlg-name', g.displayName);
        nameEl.title = g.displayName;
        const tone = ratioToneClass(g.ratioMicros);
        const valEl = el('span', tone ? `qr-dlg-val ${tone}` : 'qr-dlg-val', formatted);
        cell.append(nameEl, valEl);
        frag.append(cell);
      }
      dlgGridEl.replaceChildren(frag);
    }

    function openResultDialog() {
      if (!resultDialog || typeof resultDialog.showModal !== 'function') return;
      if (!resultDialog.open) {
        resultDialog.showModal();
      }
    }

    if (resultDialog) {
      let pressedOutsideDialog = false;
      let sawPointerDown = false;

      function isOutsideDialogBox(event) {
        const rect = resultDialog.getBoundingClientRect();
        return (
          event.clientX < rect.left ||
          event.clientX > rect.right ||
          event.clientY < rect.top ||
          event.clientY > rect.bottom
        );
      }

      dlgCloseBtn?.addEventListener('click', () => {
        if (resultDialog.open) resultDialog.close();
      });

      resultDialog.addEventListener('pointerdown', (event) => {
        sawPointerDown = true;
        pressedOutsideDialog = isOutsideDialogBox(event);
      });

      // Support backdrop click dismissal while ignoring text-selection drags ending outside the modal
      // (支持点击遮罩关闭弹框，同时忽略在弹框内拖拽选中文字后在外部松手的误触发)
      resultDialog.addEventListener('click', (event) => {
        const outside = isOutsideDialogBox(event);
        const isPointerTriggered = event.clientX !== 0 || event.clientY !== 0;
        const shouldClose =
          event.target === resultDialog &&
          isPointerTriggered &&
          outside &&
          (!sawPointerDown || pressedOutsideDialog);
        sawPointerDown = false;
        pressedOutsideDialog = false;
        if (shouldClose && resultDialog.open) {
          resultDialog.close();
        }
      });

      resultDialog.addEventListener('close', () => {
        resultDialog.returnValue = '';
        sawPointerDown = false;
        pressedOutsideDialog = false;
      });

      dlgSearchInput?.addEventListener('input', () => {
        previewState.query = dlgSearchInput.value || '';
        renderDialogGroups();
      });

      dlgSortBtns.forEach((btn) => {
        btn.addEventListener('click', () => {
          previewState.sort = btn.dataset.qrSort || 'default';
          syncDialogSortButtons();
          renderDialogGroups();
        });
      });
    }

    function renderSuccess(data, strippedPath, customPath) {
      const resolvedHost = data.host || '';
      const resolvedProto = data.protocol || selectedProto;
      const resolvedPath = data.ratio_path || customPath || '';
      const rawGroups = Array.isArray(data.groups) ? data.groups : [];

      if (rawGroups.length === 0) {
        showError(msg.emptyGroups);
        return;
      }

      const validated = extractCleanHost(resolvedHost);
      let visitHost = '';
      if (!validated.error && validated.host) {
        visitHost = validated.host;
      }

      const normalizedGroups = rawGroups.map((g) => {
        const rawName = typeof g?.name === 'string' ? g.name : '';
        const rawKey = typeof g?.group_key === 'string' ? g.group_key : '';
        const displayName = rawName || rawKey || '-';
        return {
          displayName,
          searchName: rawName.toLowerCase(),
          searchKey: rawKey.toLowerCase(),
          ratioMicros: normalizeRatioMicros(g?.ratio_micros),
        };
      });

      const sortedMicros = normalizedGroups
        .map((g) => g.ratioMicros)
        .filter((v) => v !== null)
        .sort((a, b) => a - b);

      let minMicros = null;
      let medianMicros = null;
      let maxMicros = null;
      if (sortedMicros.length > 0) {
        minMicros = sortedMicros[0];
        maxMicros = sortedMicros[sortedMicros.length - 1];
        const mid = Math.trunc(sortedMicros.length / 2);
        medianMicros =
          sortedMicros.length % 2 === 1
            ? sortedMicros[mid]
            : Math.trunc((sortedMicros[mid - 1] + sortedMicros[mid]) / 2);
      }

      const protoLabel = formatProtocolLabel(resolvedProto);
      const minText = formatRatioMicros(minMicros);
      const medianText = formatRatioMicros(medianMicros);
      const maxText = formatRatioMicros(maxMicros);

      // Populate modal inspector
      if (dlgHostEl) dlgHostEl.textContent = resolvedHost;
      if (dlgProtoEl) dlgProtoEl.textContent = protoLabel;
      if (dlgPathEl) {
        if (resolvedPath) {
          dlgPathEl.textContent = resolvedPath;
          dlgPathEl.removeAttribute('hidden');
        } else {
          dlgPathEl.textContent = '';
          dlgPathEl.setAttribute('hidden', '');
        }
      }
      if (dlgStrippedEl) {
        if (strippedPath) {
          dlgStrippedEl.replaceChildren(
            document.createTextNode(`(${msg.strippedPrefix}`),
            el('span', 'mono', strippedPath),
            document.createTextNode(')')
          );
          dlgStrippedEl.removeAttribute('hidden');
        } else {
          dlgStrippedEl.replaceChildren();
          dlgStrippedEl.setAttribute('hidden', '');
        }
      }
      if (dlgVisitEl) {
        if (visitHost) {
          dlgVisitEl.href = `https://${visitHost}/`;
          dlgVisitEl.removeAttribute('hidden');
        } else {
          dlgVisitEl.href = '#';
          dlgVisitEl.setAttribute('hidden', '');
        }
      }

      if (dlgKpiCountEl) dlgKpiCountEl.textContent = msg.kpiGroups(normalizedGroups.length);
      if (dlgKpiMinEl) dlgKpiMinEl.textContent = minText;
      if (dlgKpiMedianEl) dlgKpiMedianEl.textContent = medianText;
      if (dlgKpiMaxEl) dlgKpiMaxEl.textContent = maxText;

      previewState.groups = normalizedGroups;
      previewState.query = '';
      previewState.sort = 'default';
      if (dlgSearchInput) dlgSearchInput.value = '';
      syncDialogSortButtons();
      renderDialogGroups();

      if (dlgSnapEl) {
        dlgSnapEl.replaceChildren(
          buildSnapshotActionBar(data, resolvedHost, resolvedProto, resolvedPath, rawGroups)
        );
        dlgSnapEl.removeAttribute('hidden');
      }

      // Render compact summary bar inside left column #quick-result
      const summaryFrag = document.createDocumentFragment();
      const summary = el('div', 'qr-summary');
      const info = el('div', 'qr-summary-info');
      const liveDot = el('span', 'live-dot');
      liveDot.setAttribute('aria-hidden', 'true');
      const statSpan = el('span', 'qr-summary-stat');
      if (minMicros !== null && maxMicros !== null) {
        statSpan.append(
          document.createTextNode(`${msg.summaryPrefix(normalizedGroups.length)} (`),
          el('span', 'mono', `${minText}–${maxText}`),
          document.createTextNode(')')
        );
      } else {
        statSpan.textContent = msg.summaryPrefix(normalizedGroups.length);
      }
      info.append(
        liveDot,
        el('strong', 'mono qr-summary-host', resolvedHost),
        el('span', 'badge badge-pri mono', protoLabel),
        statSpan
      );

      const actions = el('div', 'qr-summary-actions');
      const reopenBtn = el('button', 'btn btn-sm btn-secondary', msg.viewDetails);
      reopenBtn.type = 'button';
      reopenBtn.addEventListener('click', openResultDialog);

      const watchLink = el('a', 'btn btn-sm btn-primary', msg.watchSite);
      actions.append(reopenBtn, watchLink);
      summary.append(info, actions);
      summaryFrag.append(summary);

      if (data.snapshot_url || data.site_profile_url) {
        summaryFrag.append(
          buildSnapshotActionBar(data, resolvedHost, resolvedProto, resolvedPath, rawGroups)
        );
      }

      lastPreviewCta = {
        summaryLinkEl: watchLink,
        host: resolvedHost,
        protocol: resolvedProto,
        customPath,
      };
      applyQuickCheckCta(isAuthenticated);

      quickResult.removeAttribute('hidden');
      quickResult.replaceChildren(summaryFrag);

      openResultDialog();
    }

    async function runPreview(rawUrl) {
      if (inFlight) return;
      const extracted = extractCleanHost(rawUrl);
      if (extracted.error) {
        showError(extracted.error);
        return;
      }
      const customPath = (customPathInput?.value || '').trim();
      if (customPath && (!customPath.startsWith('/') || customPath.length > 256)) {
        showError(msg.badPath);
        return;
      }

      inFlight = true;
      if (submitBtn) {
        submitBtn.disabled = true;
        submitBtn.textContent = msg.btnBusy;
      }
      showLoading();

      const headers = {
        'Content-Type': 'application/json',
        'Accept-Language': document.documentElement.lang || 'zh-CN',
      };

      const payload = {
        host: extracted.host,
        protocol: selectedProto,
      };
      if (customPath) payload.ratio_path = customPath;
      if (publishSnapshotCheckbox) {
        payload.publish_snapshot = Boolean(publishSnapshotCheckbox.checked);
      }

      try {
        const resp = await fetch('/api/sites/preview', {
          method: 'POST',
          headers,
          body: JSON.stringify(payload),
        });
        let body = null;
        try {
          body = await resp.json();
        } catch {
          body = null;
        }
        if (!resp.ok) {
          if (resp.status === 429) {
            showError((body && body.message) || msg.rateLimited);
          } else {
            showError((body && body.message) || `${msg.networkErr} (HTTP ${resp.status})`);
          }
          return;
        }
        renderSuccess(body || {}, extracted.strippedPath, customPath);
      } catch {
        showError(msg.networkErr);
      } finally {
        inFlight = false;
        if (submitBtn) {
          submitBtn.disabled = false;
          submitBtn.textContent = msg.btnIdle;
        }
      }
    }

    protoBtns.forEach((btn) => {
      btn.addEventListener('click', () => {
        selectedProto = btn.dataset.proto || 'auto';
        protoBtns.forEach((b) => b.setAttribute('aria-pressed', String(b === btn)));
      });
    });

    customPathBtn?.addEventListener('click', () => {
      const expanded = customPathBtn.getAttribute('aria-expanded') === 'true';
      customPathBtn.setAttribute('aria-expanded', String(!expanded));
      if (expanded) customPathRow?.setAttribute('hidden', '');
      else {
        customPathRow?.removeAttribute('hidden');
        customPathInput?.focus();
      }
    });

    quickForm.addEventListener('submit', (e) => {
      e.preventDefault();
      let target = urlInput.value.trim();
      if (!target && urlInput.dataset.defaultUrl) {
        target = urlInput.dataset.defaultUrl;
        urlInput.value = target;
      }
      runPreview(target);
    });

    sampleChips.forEach((chip) => {
      chip.addEventListener('click', () => {
        const sampleUrl = chip.dataset.sample || '';
        const sampleProto = chip.dataset.sampleProto || 'auto';
        urlInput.value = sampleUrl;
        selectedProto = sampleProto;
        protoBtns.forEach((b) =>
          b.setAttribute('aria-pressed', String(b.dataset.proto === sampleProto))
        );
        runPreview(sampleUrl);
      });
    });
  }

  // =========================================================================
  // 3b. Native <dialog> Auth Modal (Scheme B · Split Telemetry)
  // =========================================================================
  const authDialog = document.getElementById('auth-dialog');
  const authForm = document.getElementById('auth-dialog-form');
  const authTitleEl = document.getElementById('auth-dialog-title');
  const authSubEl = document.getElementById('auth-dialog-sub');
  const authCloseBtn = document.getElementById('auth-dialog-close');
  const authPrefillBanner = document.getElementById('auth-prefill-banner');
  const authPrefillText = document.getElementById('auth-prefill-text');
  const authEmailInput = document.getElementById('auth-email');
  const authEmailErr = document.getElementById('auth-email-err');
  const authPasswordInput = document.getElementById('auth-password');
  const authPasswordErr = document.getElementById('auth-password-err');
  const authPasswordHint = document.getElementById('auth-password-hint');
  const authPwToggle = document.getElementById('auth-pw-toggle');
  const authNicknameInput = document.getElementById('auth-nickname');
  const authTurnstileSlot = document.getElementById('auth-turnstile-slot');
  const authTurnstileBox = document.getElementById('auth-turnstile-box');
  const authTurnstileWidget = document.getElementById('auth-turnstile-widget');
  const authTurnstileStatus = document.getElementById('auth-turnstile-status');
  const authTurnstileStatusText = document.getElementById('auth-turnstile-status-text');
  const authTurnstileRetry = document.getElementById('auth-turnstile-retry');
  const authTurnstileErr = document.getElementById('auth-turnstile-err');
  const authFormErr = document.getElementById('auth-form-err');
  const authSubmitBtn = document.getElementById('auth-submit-btn');
  const authFooterSwitch = document.getElementById('auth-footer-switch');
  const authSwitchHint = document.getElementById('auth-switch-hint');
  const authSwitchBtn = document.getElementById('auth-switch-btn');

  const AUTH_EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
  const AUTH_ALLOWED_PROTOCOLS = new Set(['auto', 'sub2api', 'newapi']);
  const authTextEncoder = typeof TextEncoder !== 'undefined' ? new TextEncoder() : null;

  function hasControlChars(str) {
    for (let i = 0; i < str.length; i += 1) {
      const code = str.charCodeAt(i);
      if (code <= 0x1f || code === 0x7f) return true;
    }
    return false;
  }

  // Strictly accept only same-origin /app console paths; reject protocol-relative,
  // external origins, auth routes, control chars, and dot-dot traversal.
  // (严格校验登录后跳转路径：仅放行同源 /app 及其子路径，拦截开放重定向、控制字符与路径穿越)
  function sanitizeConsoleRedirect(raw, fallback = '') {
    if (typeof raw !== 'string' || hasControlChars(raw)) return fallback;
    const trimmed = raw.trim();
    if (!trimmed || !trimmed.startsWith('/') || trimmed.startsWith('//') || trimmed.startsWith('/\\')) {
      return fallback;
    }
    const rawPathPart = trimmed.split(/[?#]/)[0];
    if (/(^|\/)\.\.(\/|$)/.test(rawPathPart)) {
      return fallback;
    }
    let parsed;
    try {
      parsed = new URL(trimmed, 'https://local.invalid');
    } catch {
      return fallback;
    }
    if (parsed.origin !== 'https://local.invalid' || parsed.username !== '' || parsed.password !== '') {
      return fallback;
    }
    const normalizedPath = parsed.pathname.replace(/\/+$/, '') || '/';
    if (normalizedPath !== '/app' && !normalizedPath.startsWith('/app/')) {
      return fallback;
    }
    return `${parsed.pathname}${parsed.search}${parsed.hash}`;
  }

  function normalizePrefillHost(raw) {
    if (typeof raw !== 'string' || hasControlChars(raw)) return '';
    const trimmed = raw.trim();
    if (!trimmed) return '';
    const withoutScheme = trimmed.replace(/^https?:\/\//i, '');
    const authority = withoutScheme.replace(/[/?#].*$/, '');
    const hostOnly = authority.includes('@')
      ? authority.slice(authority.lastIndexOf('@') + 1)
      : authority;
    return hostOnly.trim().toLowerCase();
  }

  function extractPrefillFromParams(params) {
    if (!params) return null;
    const host = normalizePrefillHost(params.get('host') || params.get('prefill_host') || '');
    if (!host) return null;
    const rawProto = (params.get('protocol') || params.get('prefill_protocol') || '').trim().toLowerCase();
    const protocol = AUTH_ALLOWED_PROTOCOLS.has(rawProto) ? rawProto : '';
    const rawPath = (params.get('ratio_path') || params.get('prefill_path') || '').trim();
    const ratioPath = rawPath.startsWith('/') && rawPath.length <= 256 ? rawPath : '';
    return { host, protocol, ratioPath };
  }

  function buildPostAuthTarget(prefill, redirect) {
    if (prefill && prefill.host) {
      const params = new URLSearchParams();
      params.set('prefill_host', prefill.host);
      if (prefill.protocol) params.set('prefill_protocol', prefill.protocol);
      if (prefill.ratioPath) params.set('prefill_path', prefill.ratioPath);
      return `/app?${params.toString()}`;
    }
    const safeRedirect = sanitizeConsoleRedirect(redirect, '');
    if (safeRedirect) return safeRedirect;
    return '/app';
  }

  let authMode = 'login';
  let authBusy = false;
  let authShowPw = false;
  let authRedirect = '';
  let authPrefill = null;

  const TURNSTILE_SCRIPT_URL = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
  const TURNSTILE_SCRIPT_ID = 'cf-turnstile-script';
  const TURNSTILE_LOAD_TIMEOUT_MS = 12000;
  const authConfig = {
    loaded: false,
    registerEnabled: true,
    turnstileEnabled: false,
    turnstileSiteKey: '',
  };
  let authConfigPromise = null;
  let turnstileScriptPromise = null;
  let turnstileWidgetId = null;
  let turnstileToken = '';
  let turnstileMountSeq = 0;
  let turnstileRenderedTheme = '';
  let turnstileRenderedAction = '';
  let turnstileRenderedSiteKey = '';

  function currentTurnstileTheme() {
    return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light';
  }

  function currentTurnstileLang() {
    return (document.documentElement.lang || '').toLowerCase().startsWith('en') ? 'en' : 'zh-cn';
  }

  function applyRegisterEnabledUI() {
    const disabled = authConfig.loaded && !authConfig.registerEnabled;
    if (disabled) {
      document.documentElement.dataset.registerDisabled = '1';
      if (authFooterSwitch) authFooterSwitch.setAttribute('hidden', '');
    } else {
      delete document.documentElement.dataset.registerDisabled;
      if (authFooterSwitch) authFooterSwitch.removeAttribute('hidden');
    }
  }

  async function fetchAuthConfig(force = false) {
    if (!force && authConfig.loaded) return authConfig;
    if (!force && authConfigPromise) return authConfigPromise;
    const req = (async () => {
      const resp = await fetch('/api/auth/config', {
        method: 'GET',
        cache: 'no-store',
        headers: {
          'Accept-Language': document.documentElement.lang || 'zh-CN',
        },
      });
      if (!resp.ok) {
        throw new Error(`auth config http ${resp.status}`);
      }
      const body = await resp.json();
      authConfig.loaded = true;
      authConfig.registerEnabled =
        body && typeof body.register_enabled === 'boolean' ? body.register_enabled : true;
      authConfig.turnstileEnabled = Boolean(body && body.turnstile_enabled);
      authConfig.turnstileSiteKey =
        body && typeof body.turnstile_site_key === 'string' ? body.turnstile_site_key.trim() : '';
      applyRegisterEnabledUI();
      return authConfig;
    })();
    authConfigPromise = req;
    try {
      return await req;
    } finally {
      if (authConfigPromise === req) authConfigPromise = null;
    }
  }

  function loadTurnstileScript() {
    if (window.turnstile && typeof window.turnstile.render === 'function') {
      return Promise.resolve(window.turnstile);
    }
    if (turnstileScriptPromise) return turnstileScriptPromise;

    const p = new Promise((resolve, reject) => {
      const existing = document.getElementById(TURNSTILE_SCRIPT_ID);
      if (existing && existing.dataset.failed === '1') {
        existing.remove();
      }
      let script = document.getElementById(TURNSTILE_SCRIPT_ID);
      let settled = false;
      const timer = window.setTimeout(() => {
        if (settled) return;
        settled = true;
        if (script) script.dataset.failed = '1';
        reject(new Error('turnstile script load timeout'));
      }, TURNSTILE_LOAD_TIMEOUT_MS);

      function finishOk() {
        if (settled) return;
        if (window.turnstile && typeof window.turnstile.render === 'function') {
          settled = true;
          window.clearTimeout(timer);
          resolve(window.turnstile);
        } else {
          settled = true;
          window.clearTimeout(timer);
          if (script) script.dataset.failed = '1';
          reject(new Error('turnstile api unavailable'));
        }
      }

      function finishErr() {
        if (settled) return;
        settled = true;
        window.clearTimeout(timer);
        if (script) script.dataset.failed = '1';
        reject(new Error('turnstile script load failed'));
      }

      if (!script) {
        script = document.createElement('script');
        script.id = TURNSTILE_SCRIPT_ID;
        script.src = TURNSTILE_SCRIPT_URL;
        script.async = true;
        script.defer = true;
        script.addEventListener('load', finishOk, { once: true });
        script.addEventListener('error', finishErr, { once: true });
        document.head.append(script);
      } else {
        script.addEventListener('load', finishOk, { once: true });
        script.addEventListener('error', finishErr, { once: true });
      }
    });

    turnstileScriptPromise = p.catch((err) => {
      if (turnstileScriptPromise === p) turnstileScriptPromise = null;
      throw err;
    });
    return turnstileScriptPromise;
  }

  // Eagerly load /api/auth/config so register_enabled=false hides register CTAs on initial view
  // (页面加载时预取 /api/auth/config，关闭注册时立即隐藏公开页注册入口)
  fetchAuthConfig().catch(() => {});

  if (authDialog && authForm && authEmailInput && authPasswordInput && authSubmitBtn) {
    const ds = authDialog.dataset;
    const registerOnlyEls = Array.from(authDialog.querySelectorAll('[data-auth-register-only]'));
    const eyeShowIcon = authPwToggle?.querySelector('.auth-eye-show');
    const eyeHideIcon = authPwToggle?.querySelector('.auth-eye-hide');

    function setTurnstileError(message, highlight = false) {
      if (authTurnstileErr) {
        if (message) {
          authTurnstileErr.textContent = message;
          authTurnstileErr.removeAttribute('hidden');
        } else {
          authTurnstileErr.textContent = '';
          authTurnstileErr.setAttribute('hidden', '');
        }
      }
      if (authTurnstileBox) {
        authTurnstileBox.classList.toggle('is-highlight', Boolean(message && highlight));
      }
    }

    function setTurnstileStatus(message, opts = {}) {
      if (!authTurnstileStatus || !authTurnstileStatusText) return;
      if (message) {
        authTurnstileStatusText.textContent = message;
        authTurnstileStatus.classList.toggle('is-error', Boolean(opts.isError));
        authTurnstileStatus.removeAttribute('hidden');
        if (authTurnstileWidget) authTurnstileWidget.setAttribute('hidden', '');
        if (authTurnstileRetry) {
          if (opts.showRetry) authTurnstileRetry.removeAttribute('hidden');
          else authTurnstileRetry.setAttribute('hidden', '');
        }
      } else {
        authTurnstileStatusText.textContent = '';
        authTurnstileStatus.classList.remove('is-error');
        authTurnstileStatus.setAttribute('hidden', '');
        if (authTurnstileRetry) authTurnstileRetry.setAttribute('hidden', '');
        if (authTurnstileWidget) authTurnstileWidget.removeAttribute('hidden');
      }
    }

    function destroyTurnstileWidget() {
      if (turnstileWidgetId !== null && window.turnstile && typeof window.turnstile.remove === 'function') {
        try {
          window.turnstile.remove(turnstileWidgetId);
        } catch {
          // Ignore cleanup errors if container was already cleared
        }
      }
      turnstileWidgetId = null;
      turnstileToken = '';
      turnstileRenderedTheme = '';
      turnstileRenderedAction = '';
      turnstileRenderedSiteKey = '';
      if (authTurnstileWidget) {
        authTurnstileWidget.replaceChildren();
      }
    }

    function resetTurnstileWidget() {
      turnstileToken = '';
      if (turnstileWidgetId !== null && window.turnstile && typeof window.turnstile.reset === 'function') {
        try {
          window.turnstile.reset(turnstileWidgetId);
        } catch {
          // Ignore reset errors; user can retry or remount
        }
      }
    }

    async function syncTurnstileForOpenModal(options = {}) {
      if (!authTurnstileSlot || !authTurnstileWidget) return;
      const seq = ++turnstileMountSeq;
      if (!authDialog.open) return;

      try {
        await fetchAuthConfig(Boolean(options.forceConfig));
      } catch {
        if (seq !== turnstileMountSeq || !authDialog.open) return;
        if (authConfig.turnstileEnabled) {
          authTurnstileSlot.removeAttribute('hidden');
          destroyTurnstileWidget();
          setTurnstileStatus(ds.turnstileLoadFailed || '', { isError: true, showRetry: true });
        }
        return;
      }

      if (seq !== turnstileMountSeq || !authDialog.open) return;

      // If registration was disabled server-side, switch open register modal to login with notice
      // (服务端关闭注册时自动切回登录模式并给出友好提示)
      if (!authConfig.registerEnabled && authMode === 'register') {
        authMode = 'login';
        renderAuthModal();
        setFormError(ds.registerDisabledNotice || '');
      }

      if (!authConfig.turnstileEnabled) {
        destroyTurnstileWidget();
        setTurnstileStatus('');
        setTurnstileError('', false);
        authTurnstileSlot.setAttribute('hidden', '');
        return;
      }

      authTurnstileSlot.removeAttribute('hidden');

      if (!authConfig.turnstileSiteKey) {
        destroyTurnstileWidget();
        setTurnstileError('', false);
        setTurnstileStatus(ds.turnstileMisconfigured || '', { isError: true, showRetry: true });
        return;
      }

      const nextTheme = currentTurnstileTheme();
      const nextAction = authMode === 'register' ? 'register' : 'login';
      const nextSiteKey = authConfig.turnstileSiteKey;
      if (
        !options.forceRemount &&
        turnstileWidgetId !== null &&
        turnstileRenderedTheme === nextTheme &&
        turnstileRenderedAction === nextAction &&
        turnstileRenderedSiteKey === nextSiteKey
      ) {
        setTurnstileStatus('');
        return;
      }

      destroyTurnstileWidget();
      setTurnstileError('', false);
      setTurnstileStatus(ds.turnstileLoading || '', { isError: false, showRetry: false });

      let api;
      try {
        api = await loadTurnstileScript();
      } catch {
        if (seq !== turnstileMountSeq || !authDialog.open) return;
        setTurnstileStatus(ds.turnstileLoadFailed || '', { isError: true, showRetry: true });
        return;
      }

      if (seq !== turnstileMountSeq || !authDialog.open) return;

      setTurnstileStatus('');
      authTurnstileWidget.replaceChildren();
      try {
        turnstileRenderedTheme = nextTheme;
        turnstileRenderedAction = nextAction;
        turnstileRenderedSiteKey = nextSiteKey;
        turnstileWidgetId = api.render(authTurnstileWidget, {
          sitekey: nextSiteKey,
          action: nextAction,
          theme: nextTheme,
          language: currentTurnstileLang(),
          size: 'flexible',
          callback(token) {
            if (seq !== turnstileMountSeq) return;
            turnstileToken = typeof token === 'string' ? token.trim() : '';
            setTurnstileError('', false);
            setFormError('');
          },
          'expired-callback'() {
            if (seq !== turnstileMountSeq) return;
            turnstileToken = '';
            setTurnstileError(ds.turnstileExpired || '', true);
            resetTurnstileWidget();
          },
          'timeout-callback'() {
            if (seq !== turnstileMountSeq) return;
            turnstileToken = '';
            setTurnstileError(ds.turnstileExpired || '', true);
            resetTurnstileWidget();
          },
          'error-callback'() {
            if (seq !== turnstileMountSeq) return;
            turnstileToken = '';
            setTurnstileStatus(ds.turnstileLoadFailed || '', { isError: true, showRetry: true });
          },
        });
      } catch {
        destroyTurnstileWidget();
        setTurnstileStatus(ds.turnstileLoadFailed || '', { isError: true, showRetry: true });
      }
    }

    if (typeof MutationObserver === 'function') {
      const themeObserver = new MutationObserver(() => {
        if (
          authDialog.open &&
          authConfig.turnstileEnabled &&
          authConfig.turnstileSiteKey &&
          turnstileRenderedTheme &&
          turnstileRenderedTheme !== currentTurnstileTheme()
        ) {
          syncTurnstileForOpenModal({ forceRemount: true });
        }
      });
      themeObserver.observe(document.documentElement, {
        attributes: true,
        attributeFilter: ['data-theme'],
      });
    }

    authTurnstileRetry?.addEventListener('click', () => {
      setTurnstileError('', false);
      setFormError('');
      syncTurnstileForOpenModal({ forceConfig: true, forceRemount: true });
    });

    function setFieldError(inputEl, errEl, message) {
      if (!inputEl || !errEl) return;
      if (message) {
        errEl.textContent = message;
        errEl.removeAttribute('hidden');
        inputEl.classList.add('is-invalid');
        inputEl.setAttribute('aria-invalid', 'true');
      } else {
        errEl.textContent = '';
        errEl.setAttribute('hidden', '');
        inputEl.classList.remove('is-invalid');
        inputEl.removeAttribute('aria-invalid');
      }
    }

    function setFormError(message) {
      if (!authFormErr) return;
      if (message) {
        authFormErr.textContent = message;
        authFormErr.removeAttribute('hidden');
      } else {
        authFormErr.textContent = '';
        authFormErr.setAttribute('hidden', '');
      }
    }

    function clearAuthErrors() {
      setFieldError(authEmailInput, authEmailErr, '');
      setFieldError(authPasswordInput, authPasswordErr, '');
      setTurnstileError('', false);
      setFormError('');
    }

    function syncPasswordVisibility() {
      authPasswordInput.type = authShowPw ? 'text' : 'password';
      if (authPwToggle) {
        authPwToggle.setAttribute('aria-pressed', String(authShowPw));
        authPwToggle.setAttribute('aria-label', authShowPw ? ds.hidePwAria || '' : ds.showPwAria || '');
      }
      if (eyeShowIcon) {
        if (authShowPw) eyeShowIcon.setAttribute('hidden', '');
        else eyeShowIcon.removeAttribute('hidden');
      }
      if (eyeHideIcon) {
        if (authShowPw) eyeHideIcon.removeAttribute('hidden');
        else eyeHideIcon.setAttribute('hidden', '');
      }
    }

    function renderPrefillBanner() {
      if (!authPrefillBanner || !authPrefillText) return;
      if (!authPrefill || !authPrefill.host) {
        authPrefillText.replaceChildren();
        authPrefillBanner.setAttribute('hidden', '');
        return;
      }
      const tpl =
        authMode === 'register'
          ? ds.prefillRegisterTpl || '{host}'
          : ds.prefillLoginTpl || '{host}';
      const parts = tpl.split('{host}');
      const frag = document.createDocumentFragment();
      parts.forEach((part, idx) => {
        if (part) frag.append(document.createTextNode(part));
        if (idx < parts.length - 1) {
          const strong = document.createElement('strong');
          strong.textContent = authPrefill.host;
          frag.append(strong);
        }
      });
      authPrefillText.replaceChildren(frag);
      authPrefillBanner.removeAttribute('hidden');
    }

    function renderAuthModal() {
      const isRegister = authMode === 'register';
      if (authTitleEl) authTitleEl.textContent = isRegister ? ds.registerTitle || '' : ds.loginTitle || '';
      if (authSubEl) authSubEl.textContent = isRegister ? ds.registerSub || '' : ds.loginSub || '';
      authPasswordInput.placeholder = isRegister
        ? ds.registerPwPlaceholder || ''
        : ds.loginPwPlaceholder || '';
      authPasswordInput.setAttribute('autocomplete', isRegister ? 'new-password' : 'current-password');
      authPasswordInput.setAttribute('enterkeyhint', isRegister ? 'next' : 'done');
      if (isRegister && authPasswordHint) {
        authPasswordInput.setAttribute('aria-describedby', 'auth-password-hint');
      } else {
        authPasswordInput.removeAttribute('aria-describedby');
      }
      registerOnlyEls.forEach((el) => {
        if (isRegister) el.removeAttribute('hidden');
        else el.setAttribute('hidden', '');
      });
      if (authSwitchHint) {
        authSwitchHint.textContent = isRegister
          ? ds.switchToLoginHint || ''
          : ds.switchToRegisterHint || '';
      }
      if (authSwitchBtn) {
        authSwitchBtn.textContent = isRegister
          ? ds.switchToLoginBtn || ''
          : ds.switchToRegisterBtn || '';
      }
      applyRegisterEnabledUI();
      authSubmitBtn.disabled = authBusy;
      authSubmitBtn.textContent = authBusy
        ? isRegister
          ? ds.registerSubmitting || ''
          : ds.loginSubmitting || ''
        : isRegister
          ? ds.registerSubmit || ''
          : ds.loginSubmit || '';
      syncPasswordVisibility();
      renderPrefillBanner();
    }

    function openAuthModal(mode, options) {
      // Close quick-check result inspector first so two native <dialog> modals never stack
      // (先关闭试测结果弹框，避免两层原生 <dialog> 叠加)
      if (resultDialog && resultDialog.open) {
        resultDialog.close();
      }
      const opts = options || {};
      let desiredMode = mode === 'register' ? 'register' : 'login';
      let showRegisterDisabled = false;
      if (desiredMode === 'register' && authConfig.loaded && !authConfig.registerEnabled) {
        desiredMode = 'login';
        showRegisterDisabled = true;
      }
      authMode = desiredMode;
      authRedirect = sanitizeConsoleRedirect(opts.redirect || '', '');
      authPrefill = opts.prefill || null;
      authBusy = false;
      authShowPw = false;
      authPasswordInput.value = '';
      clearAuthErrors();
      renderAuthModal();
      if (showRegisterDisabled) {
        setFormError(ds.registerDisabledNotice || '');
      }
      if (!authDialog.open && typeof authDialog.showModal === 'function') {
        authDialog.showModal();
      }
      syncTurnstileForOpenModal({ forceConfig: true });
      if (authEmailInput.value.trim()) authPasswordInput.focus();
      else authEmailInput.focus();
    }

    function switchAuthMode() {
      if (authBusy) return;
      if (authMode === 'login' && authConfig.loaded && !authConfig.registerEnabled) {
        setFormError(ds.registerDisabledNotice || '');
        return;
      }
      authMode = authMode === 'register' ? 'login' : 'register';
      authShowPw = false;
      authPasswordInput.value = '';
      clearAuthErrors();
      renderAuthModal();
      syncTurnstileForOpenModal({ forceRemount: true });
      if (authEmailInput.value.trim()) authPasswordInput.focus();
      else authEmailInput.focus();
    }

    function validateEmail() {
      const val = authEmailInput.value.trim();
      if (!AUTH_EMAIL_RE.test(val)) {
        setFieldError(authEmailInput, authEmailErr, ds.errEmail || '');
        return false;
      }
      setFieldError(authEmailInput, authEmailErr, '');
      return true;
    }

    function validatePassword() {
      const pw = authPasswordInput.value;
      if (authMode === 'login') {
        if (!pw) {
          setFieldError(authPasswordInput, authPasswordErr, ds.errPwRequired || '');
          return false;
        }
      } else {
        const byteLen = authTextEncoder ? authTextEncoder.encode(pw).length : pw.length;
        if (byteLen < 8 || byteLen > 72) {
          setFieldError(authPasswordInput, authPasswordErr, ds.errPwInvalid || '');
          return false;
        }
      }
      setFieldError(authPasswordInput, authPasswordErr, '');
      return true;
    }

    authCloseBtn?.addEventListener('click', () => {
      if (authDialog.open) authDialog.close();
    });

    authDialog.addEventListener('close', () => {
      turnstileMountSeq += 1;
      destroyTurnstileWidget();
      setTurnstileStatus('');
      authDialog.returnValue = '';
      authShowPw = false;
      authPasswordInput.value = '';
      clearAuthErrors();
      syncPasswordVisibility();
    });

    authPwToggle?.addEventListener('click', () => {
      authShowPw = !authShowPw;
      syncPasswordVisibility();
      authPasswordInput.focus();
    });

    authSwitchBtn?.addEventListener('click', () => {
      switchAuthMode();
    });

    authEmailInput.addEventListener('input', () => {
      if (authEmailInput.classList.contains('is-invalid')) {
        setFieldError(authEmailInput, authEmailErr, '');
      }
      setFormError('');
    });

    authPasswordInput.addEventListener('input', () => {
      if (authPasswordInput.classList.contains('is-invalid')) {
        setFieldError(authPasswordInput, authPasswordErr, '');
      }
      setFormError('');
    });

    authForm.addEventListener('submit', async (e) => {
      e.preventDefault();
      if (authBusy) return;
      setFormError('');
      const okEmail = validateEmail();
      const okPw = validatePassword();
      if (!okEmail) {
        authEmailInput.focus();
        return;
      }
      if (!okPw) {
        authPasswordInput.focus();
        return;
      }
      if (authConfig.turnstileEnabled) {
        if (!authConfig.turnstileSiteKey) {
          setTurnstileStatus(ds.turnstileMisconfigured || '', { isError: true, showRetry: true });
          return;
        }
        if (!turnstileToken) {
          setTurnstileError(ds.turnstileRequired || '', true);
          return;
        }
      }

      authBusy = true;
      renderAuthModal();
      let navigating = false;

      const email = authEmailInput.value.trim();
      const password = authPasswordInput.value;
      const endpoint = authMode === 'register' ? '/api/auth/register' : '/api/auth/login';
      const payload = { email, password };
      if (authMode === 'register' && authNicknameInput) {
        const nick = authNicknameInput.value.trim();
        if (nick) payload.nickname = nick;
      }
      if (turnstileToken) {
        payload.turnstile_token = turnstileToken;
      }

      const headers = {
        'Content-Type': 'application/json',
        'Accept-Language': document.documentElement.lang || 'zh-CN',
      };

      try {
        const resp = await fetch(endpoint, {
          method: 'POST',
          headers,
          body: JSON.stringify(payload),
        });
        let body = null;
        try {
          body = await resp.json();
        } catch {
          body = null;
        }
        if (!resp.ok) {
          const msgText =
            body && typeof body.message === 'string' && body.message.trim()
              ? body.message.trim()
              : ds.errNetwork || '';
          const refCode = body && typeof body.ref_code === 'number' ? body.ref_code : 0;
          if ((refCode === 400016 || refCode === 400017) && !authConfig.turnstileEnabled) {
            setFormError(msgText);
            syncTurnstileForOpenModal({ forceConfig: true, forceRemount: true });
          } else if (refCode === 400016 || refCode === 400017) {
            setTurnstileError(msgText, true);
            resetTurnstileWidget();
          } else {
            setFormError(msgText);
            if (authConfig.turnstileEnabled) resetTurnstileWidget();
          }
          return;
        }
        if (body && typeof body.token === 'string' && body.token.trim()) {
          try {
            localStorage.setItem(TOKEN_KEY, body.token.trim());
          } catch {
            // Persistence blocked; continue redirecting
          }
        }
        persistLanguage(currentSiteLang());
        applyAuthedState(body && typeof body === 'object' ? body.user : null);
        const target = buildPostAuthTarget(authPrefill, authRedirect);
        navigating = true;
        if (authDialog.open) authDialog.close();
        window.location.assign(target);
      } catch {
        setFormError(ds.errNetwork || '');
        if (authConfig.turnstileEnabled) resetTurnstileWidget();
      } finally {
        if (!navigating) {
          authBusy = false;
          renderAuthModal();
        }
      }
    });

    // Intercept normal left clicks on unauthenticated auth trigger links and open the modal in place
    // (拦截未登录态触发入口的普通左键点击改为原地弹窗；已登录态或修饰键/中键保留原生跳转)
    document.addEventListener('click', (event) => {
      if (
        event.defaultPrevented ||
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey
      ) {
        return;
      }
      const trigger = event.target?.closest?.('a[data-auth-trigger]');
      if (!trigger) return;
      if (isAuthenticated || document.documentElement.dataset.authed === '1') return;

      const mode = trigger.dataset.authTrigger === 'register' ? 'register' : 'login';
      let redirect = '';
      let prefill = null;
      const rawHref = trigger.getAttribute('href') || '';
      try {
        const parsed = new URL(rawHref, window.location.origin);
        prefill = extractPrefillFromParams(parsed.searchParams);
        redirect = sanitizeConsoleRedirect(parsed.searchParams.get('redirect') || '', '');
        if (!redirect && (parsed.pathname === '/app' || parsed.pathname.startsWith('/app/'))) {
          redirect = sanitizeConsoleRedirect(`${parsed.pathname}${parsed.search}${parsed.hash}`, '');
        }
      } catch {
        // Ignore malformed href
      }
      event.preventDefault();
      openAuthModal(mode, { redirect, prefill });
    });

    // Consume ?auth=login|register query parameters on page load and clean URL via history.replaceState
    // (消费页面初始 ?auth=login|register 参数：已登录直达目标页，游客态自动拉起对应弹框并清理一次性参数)
    function stripAuthQueryParams() {
      try {
        const current = new URL(window.location.href);
        const removable = [
          'auth',
          'redirect',
          'host',
          'protocol',
          'ratio_path',
          'prefill_host',
          'prefill_protocol',
          'prefill_path',
        ];
        let changed = false;
        removable.forEach((k) => {
          if (current.searchParams.has(k)) {
            current.searchParams.delete(k);
            changed = true;
          }
        });
        if (changed && typeof window.history?.replaceState === 'function') {
          const nextUrl = `${current.pathname}${current.search}${current.hash}`;
          window.history.replaceState(window.history.state, '', nextUrl);
        }
      } catch {
        // Ignore History API errors
      }
    }

    const initialParams = new URLSearchParams(window.location.search);
    const initialAuthMode = initialParams.get('auth');
    if (initialAuthMode === 'login' || initialAuthMode === 'register') {
      const initialRedirect = sanitizeConsoleRedirect(initialParams.get('redirect') || '', '');
      const initialPrefill = extractPrefillFromParams(initialParams);
      verifyStoredSession().then((status) => {
        stripAuthQueryParams();
        if (status === 'authed') {
          persistLanguage(currentSiteLang());
          window.location.replace(buildPostAuthTarget(initialPrefill, initialRedirect));
        } else {
          openAuthModal(initialAuthMode, {
            redirect: initialRedirect,
            prefill: initialPrefill,
          });
        }
      });
    } else {
      verifyStoredSession();
    }
  } else {
    verifyStoredSession();
  }

  // =========================================================================
  // 4. Accessible Copy Buttons (Invoker Commands + Fallback + Live Status)
  // =========================================================================
  const copyTimers = new WeakMap();
  let lastAnnouncement = '';

  function legacyCopy(text) {
    const prev = document.activeElement;
    const ta = Object.assign(document.createElement('textarea'), { value: text });
    ta.setAttribute('readonly', '');
    ta.style.cssText = 'position:fixed;inset-block-start:0;opacity:0';
    document.body.append(ta);
    ta.select();
    try {
      return document.execCommand('copy');
    } finally {
      ta.remove();
      prev?.focus?.({ preventScroll: true });
    }
  }

  function reportCopy(button, ok) {
    const tip = button.nextElementSibling;
    const isEN = (document.documentElement.lang || '').toLowerCase().startsWith('en');
    clearTimeout(copyTimers.get(button));
    button.removeAttribute('data-copied');
    button.removeAttribute('data-failed');
    let text = ok
      ? button.dataset.copiedLabel || (isEN ? 'Copied' : '已复制')
      : button.dataset.failedLabel || (isEN ? 'Copy failed' : '复制失败');
    if (text === lastAnnouncement) text += '\u00A0';
    lastAnnouncement = text;
    if (tip) tip.textContent = '';
    void button.offsetWidth;
    button.setAttribute(ok ? 'data-copied' : 'data-failed', '');
    requestAnimationFrame(() => {
      if (tip) tip.textContent = text;
    });
    copyTimers.set(
      button,
      setTimeout(() => {
        button.removeAttribute('data-copied');
        button.removeAttribute('data-failed');
        if (tip) tip.textContent = '';
      }, 2200)
    );
  }

  async function handleCopy(button, target) {
    const text = target.innerText.trim();
    if (!text) return;
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
      } else if (!legacyCopy(text)) {
        throw new Error('copy failed');
      }
      reportCopy(button, true);
    } catch {
      if (legacyCopy(text)) reportCopy(button, true);
      else reportCopy(button, false);
    }
  }

  if ('CommandEvent' in window) {
    document.addEventListener(
      'command',
      (event) => {
        if (event.command === '--copy') handleCopy(event.source, event.target);
      },
      true
    );
  } else {
    document.addEventListener('click', (event) => {
      if (event.defaultPrevented) return;
      const button = event.target.closest('button[command="--copy"]');
      if (!button) return;
      const target = document.getElementById(button.getAttribute('commandfor'));
      if (target) handleCopy(button, target);
    });
  }

  // =========================================================================
  // 5. Public Archive Interactions: Copy Permalink, Canvas Export, Live Recheck,
  //    Directory Auto-Submit & Operator Appeal Modal
  // =========================================================================
  const isENGlobal = (document.documentElement.lang || '').toLowerCase().startsWith('en');

  async function copyPlainText(text) {
    if (!text) return false;
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
        return true;
      }
      return legacyCopy(text);
    } catch {
      return legacyCopy(text);
    }
  }

  document.addEventListener('click', async (event) => {
    const copyBtn = event.target?.closest?.('[data-copy-text]');
    if (copyBtn) {
      const ok = await copyPlainText(copyBtn.dataset.copyText || '');
      showToast(
        ok
          ? isENGlobal
            ? 'Permalink copied to clipboard.'
            : '永久链接已复制到剪贴板。'
          : isENGlobal
            ? 'Copy failed. Please copy manually.'
            : '复制失败，请手动复制。'
      );
      return;
    }

    const exportBtn = event.target?.closest?.('[data-export-share-card]');
    if (exportBtn) {
      let payload = {};
      try {
        payload = JSON.parse(exportBtn.dataset.sharePayload || '{}');
      } catch {
        payload = {};
      }
      exportShareCardPNG(payload);
      return;
    }

    const recheckBtn = event.target?.closest?.('[data-public-recheck]');
    if (recheckBtn) {
      const host = (recheckBtn.dataset.publicRecheck || '').trim();
      if (!host || recheckBtn.disabled) return;
      const prevText = recheckBtn.textContent;
      recheckBtn.disabled = true;
      recheckBtn.textContent = isENGlobal ? 'Rechecking…' : '复测中…';
      try {
        const resp = await fetch(`/api/public/sites/${encodeURIComponent(host)}/recheck`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Accept-Language': document.documentElement.lang || 'zh-CN',
          },
          body: '{}',
        });
        let body = null;
        try {
          body = await resp.json();
        } catch {
          body = null;
        }
        if (resp.status === 429) {
          const msgText =
            body && typeof body.message === 'string' && body.message.trim()
              ? body.message.trim()
              : '';
          if (msgText) {
            showToast(msgText);
            return;
          }
          const rawRetry =
            (body && (body.retry_after_seconds ?? body.retry_after)) ??
            resp.headers.get('Retry-After');
          const parsedRetry = Number.parseInt(String(rawRetry ?? ''), 10);
          if (Number.isFinite(parsedRetry) && parsedRetry > 0) {
            showToast(
              isENGlobal
                ? `Recheck cooldown active. Retry in ${parsedRetry}s.`
                : `该站复测冷却中，请 ${parsedRetry} 秒后再试。`
            );
          } else {
            showToast(
              isENGlobal
                ? 'Recheck cooldown active. Please try again later.'
                : '该站复测冷却中，请稍后再试。'
            );
          }
          return;
        }
        if (!resp.ok) {
          showToast(
            (body && body.message) ||
              (isENGlobal ? `Recheck failed (HTTP ${resp.status}).` : `复测失败（HTTP ${resp.status}）。`)
          );
          return;
        }
        showToast(
          isENGlobal
            ? `Rechecked ${host} successfully. Refreshing archive…`
            : `已实时复测 ${host}，正在刷新最新公开倍率…`
        );
        setTimeout(() => window.location.reload(), 900);
      } catch {
        showToast(isENGlobal ? 'Network error during recheck.' : '网络异常，复测请求未送达。');
      } finally {
        recheckBtn.disabled = false;
        recheckBtn.textContent = prevText;
      }
      return;
    }

    const appealTrigger = event.target?.closest?.('[data-open-appeal]');
    if (appealTrigger && appealDialog) {
      openAppealModal(appealTrigger.dataset.openAppeal || '');
    }
  });

  document.querySelectorAll('select[data-auto-submit]').forEach((sel) => {
    sel.addEventListener('change', () => {
      sel.form?.submit();
    });
  });

  // Shared Operator Appeal Modal (POST /api/public/appeals + optional Turnstile)
  const appealDialog = document.getElementById('appeal-dialog');
  const appealForm = document.getElementById('appeal-dialog-form');
  const appealCloseBtn = document.getElementById('appeal-dialog-close');
  const appealHostInput = document.getElementById('appeal-host');
  const appealTypeSelect = document.getElementById('appeal-type');
  const appealReasonInput = document.getElementById('appeal-reason');
  const appealContactInput = document.getElementById('appeal-contact');
  const appealTurnstileSlot = document.getElementById('appeal-turnstile-slot');
  const appealTurnstileBox = document.getElementById('appeal-turnstile-box');
  const appealTurnstileWidget = document.getElementById('appeal-turnstile-widget');
  const appealTurnstileStatus = document.getElementById('appeal-turnstile-status');
  const appealTurnstileStatusText = document.getElementById('appeal-turnstile-status-text');
  const appealTurnstileRetry = document.getElementById('appeal-turnstile-retry');
  const appealTurnstileErr = document.getElementById('appeal-turnstile-err');
  const appealErrEl = document.getElementById('appeal-form-err');
  const appealOkEl = document.getElementById('appeal-form-ok');
  const appealSubmitBtn = document.getElementById('appeal-submit-btn');

  let appealTurnstileWidgetId = null;
  let appealTurnstileToken = '';
  let appealTurnstileMountSeq = 0;
  let appealTurnstileRenderedTheme = '';
  let appealTurnstileRenderedSiteKey = '';

  function setAppealTurnstileError(message, highlight = false) {
    if (appealTurnstileErr) {
      if (message) {
        appealTurnstileErr.textContent = message;
        appealTurnstileErr.removeAttribute('hidden');
      } else {
        appealTurnstileErr.textContent = '';
        appealTurnstileErr.setAttribute('hidden', '');
      }
    }
    if (appealTurnstileBox) {
      appealTurnstileBox.classList.toggle('is-highlight', Boolean(message && highlight));
    }
  }

  function setAppealTurnstileStatus(message, opts = {}) {
    if (!appealTurnstileStatus || !appealTurnstileStatusText) return;
    if (message) {
      appealTurnstileStatusText.textContent = message;
      appealTurnstileStatus.classList.toggle('is-error', Boolean(opts.isError));
      appealTurnstileStatus.removeAttribute('hidden');
      if (appealTurnstileWidget) appealTurnstileWidget.setAttribute('hidden', '');
      if (appealTurnstileRetry) {
        if (opts.showRetry) appealTurnstileRetry.removeAttribute('hidden');
        else appealTurnstileRetry.setAttribute('hidden', '');
      }
    } else {
      appealTurnstileStatusText.textContent = '';
      appealTurnstileStatus.classList.remove('is-error');
      appealTurnstileStatus.setAttribute('hidden', '');
      if (appealTurnstileRetry) appealTurnstileRetry.setAttribute('hidden', '');
      if (appealTurnstileWidget) appealTurnstileWidget.removeAttribute('hidden');
    }
  }

  function destroyAppealTurnstileWidget() {
    if (
      appealTurnstileWidgetId !== null &&
      window.turnstile &&
      typeof window.turnstile.remove === 'function'
    ) {
      try {
        window.turnstile.remove(appealTurnstileWidgetId);
      } catch {
        // Ignore cleanup errors if container was already cleared
      }
    }
    appealTurnstileWidgetId = null;
    appealTurnstileToken = '';
    appealTurnstileRenderedTheme = '';
    appealTurnstileRenderedSiteKey = '';
    if (appealTurnstileWidget) {
      appealTurnstileWidget.replaceChildren();
    }
  }

  function resetAppealTurnstileWidget() {
    appealTurnstileToken = '';
    if (
      appealTurnstileWidgetId !== null &&
      window.turnstile &&
      typeof window.turnstile.reset === 'function'
    ) {
      try {
        window.turnstile.reset(appealTurnstileWidgetId);
      } catch {
        // Ignore reset errors; user can retry or remount
      }
    }
  }

  async function syncAppealTurnstile(options = {}) {
    if (!appealDialog || !appealTurnstileSlot || !appealTurnstileWidget) return;
    const ads = appealDialog.dataset;
    const seq = ++appealTurnstileMountSeq;
    if (!appealDialog.open) return;

    try {
      await fetchAuthConfig(Boolean(options.forceConfig));
    } catch {
      if (seq !== appealTurnstileMountSeq || !appealDialog.open) return;
      if (authConfig.turnstileEnabled) {
        appealTurnstileSlot.removeAttribute('hidden');
        destroyAppealTurnstileWidget();
        setAppealTurnstileStatus(ads.turnstileLoadFailed || '', { isError: true, showRetry: true });
      }
      return;
    }

    if (seq !== appealTurnstileMountSeq || !appealDialog.open) return;

    if (!authConfig.turnstileEnabled) {
      destroyAppealTurnstileWidget();
      setAppealTurnstileStatus('');
      setAppealTurnstileError('', false);
      appealTurnstileSlot.setAttribute('hidden', '');
      return;
    }

    appealTurnstileSlot.removeAttribute('hidden');

    if (!authConfig.turnstileSiteKey) {
      destroyAppealTurnstileWidget();
      setAppealTurnstileError('', false);
      setAppealTurnstileStatus(ads.turnstileMisconfigured || '', { isError: true, showRetry: true });
      return;
    }

    const nextTheme = currentTurnstileTheme();
    const nextSiteKey = authConfig.turnstileSiteKey;
    if (
      !options.forceRemount &&
      appealTurnstileWidgetId !== null &&
      appealTurnstileRenderedTheme === nextTheme &&
      appealTurnstileRenderedSiteKey === nextSiteKey
    ) {
      setAppealTurnstileStatus('');
      return;
    }

    destroyAppealTurnstileWidget();
    setAppealTurnstileError('', false);
    setAppealTurnstileStatus(ads.turnstileLoading || '', { isError: false, showRetry: false });

    let api;
    try {
      api = await loadTurnstileScript();
    } catch {
      if (seq !== appealTurnstileMountSeq || !appealDialog.open) return;
      setAppealTurnstileStatus(ads.turnstileLoadFailed || '', { isError: true, showRetry: true });
      return;
    }

    if (seq !== appealTurnstileMountSeq || !appealDialog.open) return;

    setAppealTurnstileStatus('');
    appealTurnstileWidget.replaceChildren();
    try {
      appealTurnstileRenderedTheme = nextTheme;
      appealTurnstileRenderedSiteKey = nextSiteKey;
      appealTurnstileWidgetId = api.render(appealTurnstileWidget, {
        sitekey: nextSiteKey,
        action: 'appeal',
        theme: nextTheme,
        language: currentTurnstileLang(),
        size: 'flexible',
        callback(token) {
          if (seq !== appealTurnstileMountSeq) return;
          appealTurnstileToken = typeof token === 'string' ? token.trim() : '';
          setAppealTurnstileError('', false);
          if (appealErrEl) appealErrEl.setAttribute('hidden', '');
        },
        'expired-callback'() {
          if (seq !== appealTurnstileMountSeq) return;
          appealTurnstileToken = '';
          setAppealTurnstileError(ads.turnstileExpired || '', true);
          resetAppealTurnstileWidget();
        },
        'timeout-callback'() {
          if (seq !== appealTurnstileMountSeq) return;
          appealTurnstileToken = '';
          setAppealTurnstileError(ads.turnstileExpired || '', true);
          resetAppealTurnstileWidget();
        },
        'error-callback'() {
          if (seq !== appealTurnstileMountSeq) return;
          appealTurnstileToken = '';
          setAppealTurnstileStatus(ads.turnstileLoadFailed || '', { isError: true, showRetry: true });
        },
      });
    } catch {
      destroyAppealTurnstileWidget();
      setAppealTurnstileStatus(ads.turnstileLoadFailed || '', { isError: true, showRetry: true });
    }
  }

  function openAppealModal(prefillHost) {
    if (!appealDialog) return;
    if (appealHostInput) appealHostInput.value = prefillHost || '';
    if (appealReasonInput) appealReasonInput.value = '';
    if (appealErrEl) {
      appealErrEl.textContent = '';
      appealErrEl.setAttribute('hidden', '');
    }
    if (appealOkEl) {
      appealOkEl.textContent = '';
      appealOkEl.setAttribute('hidden', '');
    }
    setAppealTurnstileError('', false);
    if (!appealDialog.open && typeof appealDialog.showModal === 'function') {
      appealDialog.showModal();
    }
    syncAppealTurnstile({ forceConfig: true });
    if (prefillHost && appealReasonInput) appealReasonInput.focus();
    else appealHostInput?.focus();
  }

  appealCloseBtn?.addEventListener('click', () => {
    if (appealDialog?.open) appealDialog.close();
  });

  if (appealDialog && appealForm && appealSubmitBtn) {
    const ads = appealDialog.dataset;
    const ALLOWED_APPEAL_TYPES = new Set(['data_dispute', 'takedown_request', 'official_claim']);

    appealDialog.addEventListener('close', () => {
      appealTurnstileMountSeq += 1;
      destroyAppealTurnstileWidget();
      setAppealTurnstileStatus('');
      setAppealTurnstileError('', false);
      appealDialog.returnValue = '';
    });

    appealTurnstileRetry?.addEventListener('click', () => {
      setAppealTurnstileError('', false);
      if (appealErrEl) appealErrEl.setAttribute('hidden', '');
      syncAppealTurnstile({ forceConfig: true, forceRemount: true });
    });

    if (typeof MutationObserver === 'function') {
      const appealThemeObserver = new MutationObserver(() => {
        if (
          appealDialog.open &&
          authConfig.turnstileEnabled &&
          authConfig.turnstileSiteKey &&
          appealTurnstileRenderedTheme &&
          appealTurnstileRenderedTheme !== currentTurnstileTheme()
        ) {
          syncAppealTurnstile({ forceRemount: true });
        }
      });
      appealThemeObserver.observe(document.documentElement, {
        attributes: true,
        attributeFilter: ['data-theme'],
      });
    }

    appealForm.addEventListener('submit', async (e) => {
      e.preventDefault();
      if (appealErrEl) appealErrEl.setAttribute('hidden', '');
      if (appealOkEl) appealOkEl.setAttribute('hidden', '');
      setAppealTurnstileError('', false);

      const host = (appealHostInput?.value || '').trim();
      const rawAppealType = (appealTypeSelect?.value || '').trim();
      const appealType = ALLOWED_APPEAL_TYPES.has(rawAppealType) ? rawAppealType : 'data_dispute';
      const reason = (appealReasonInput?.value || '').trim();
      const contact = (appealContactInput?.value || '').trim();

      if (!host || !host.includes('.')) {
        if (appealErrEl) {
          appealErrEl.textContent = ads.errHost || '';
          appealErrEl.removeAttribute('hidden');
        }
        return;
      }
      if (reason.length < 10) {
        if (appealErrEl) {
          appealErrEl.textContent = ads.errReason || '';
          appealErrEl.removeAttribute('hidden');
        }
        return;
      }
      if (!contact) {
        if (appealErrEl) {
          appealErrEl.textContent = ads.errContact || '';
          appealErrEl.removeAttribute('hidden');
        }
        return;
      }
      if (authConfig.turnstileEnabled) {
        if (!authConfig.turnstileSiteKey) {
          setAppealTurnstileStatus(ads.turnstileMisconfigured || '', { isError: true, showRetry: true });
          return;
        }
        if (!appealTurnstileToken) {
          setAppealTurnstileError(ads.turnstileRequired || '', true);
          return;
        }
      }

      const payload = {
        host,
        appeal_type: appealType,
        reason,
        contact,
      };
      if (appealTurnstileToken) {
        payload.turnstile_token = appealTurnstileToken;
      }

      appealSubmitBtn.disabled = true;
      appealSubmitBtn.textContent = ads.submittingLabel || '...';
      try {
        const resp = await fetch('/api/public/appeals', {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Accept-Language': document.documentElement.lang || 'zh-CN',
          },
          body: JSON.stringify(payload),
        });
        let body = null;
        try {
          body = await resp.json();
        } catch {
          body = null;
        }
        if (!resp.ok) {
          const msgText = (body && body.message) || ads.errNetwork || '';
          const refCode = body && typeof body.ref_code === 'number' ? body.ref_code : 0;
          if ((refCode === 400016 || refCode === 400017) && !authConfig.turnstileEnabled) {
            if (appealErrEl) {
              appealErrEl.textContent = msgText;
              appealErrEl.removeAttribute('hidden');
            }
            syncAppealTurnstile({ forceConfig: true, forceRemount: true });
          } else if (refCode === 400016 || refCode === 400017) {
            setAppealTurnstileError(msgText, true);
            resetAppealTurnstileWidget();
          } else {
            if (appealErrEl) {
              appealErrEl.textContent = msgText;
              appealErrEl.removeAttribute('hidden');
            }
            if (authConfig.turnstileEnabled) resetAppealTurnstileWidget();
          }
          return;
        }
        if (appealOkEl) {
          appealOkEl.textContent = ads.successText || '';
          appealOkEl.removeAttribute('hidden');
        }
        appealForm.reset();
        if (authConfig.turnstileEnabled) resetAppealTurnstileWidget();
        showToast(ads.successText || '');
      } catch {
        if (appealErrEl) {
          appealErrEl.textContent = ads.errNetwork || '';
          appealErrEl.removeAttribute('hidden');
        }
        if (authConfig.turnstileEnabled) resetAppealTurnstileWidget();
      } finally {
        appealSubmitBtn.disabled = false;
        appealSubmitBtn.textContent = ads.submitLabel || '';
      }
    });
  }
})();
