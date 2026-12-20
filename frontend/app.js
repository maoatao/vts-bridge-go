(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);
  const ELEMENT_IDS = [
    'navConfig', 'navLogs', 'navSettings', 'navLogCount', 'sideDot', 'sideStatus', 'sideVersion', 'appVersion',
    'pageTitle', 'pageSubtitle', 'runPill', 'runPillText', 'btnToggle', 'btnToggleText',
    'viewConfig', 'viewLogs', 'viewSettings', 'statusUDP', 'statusPhone', 'statusVTS', 'udpText', 'phoneText',
    'vtsText', 'rxRate', 'txRate', 'notice', 'noticeTitle', 'noticeText', 'cfgIosIp', 'cfgVtsIp',
    'cfgSmoothing', 'smoothingOut', 'cfgSendRate', 'cfgReqInterval',
    'cfgReqDuration', 'tokenState', 'btnResetAuth', 'fwStatus',
    'fwTitle', 'fwText', 'btnFirewall', 'fwHelp', 'saveHint', 'btnSave', 'logSummary', 'autoScroll',
    'btnCopyLogs', 'btnClearLogs', 'logList', 'logEmpty', 'toasts', 'btnFactoryReset',
    'resetModal', 'btnResetCancel', 'btnResetConfirm'
  ];
  const el = {};
  for (const id of ELEMENT_IDS) el[id] = $(id);
  const numericInputs = ['cfgSendRate', 'cfgReqInterval', 'cfgReqDuration'].map((id) => el[id]);

  const view = {
    state: null,
    offline: false,
    dirty: false,
    saving: false,
    actionPending: false,
    firewallPending: false,
    activeView: 'config',
    epoch: 0,
    formMsg: null,
    logKey: '',
    polling: false,
    pollTimer: null,
    themeMode: 'system',
    nativeThemeMode: null,
    nativeTitleCleared: false
  };

  const VIEW_META = {
    config: { title: '中转配置', subtitle: 'iPhone 端 VTube Studio 与 PC 端 VTube Studio 的中转配置' },
    logs: { title: '运行日志', subtitle: '连接、授权与运行事件' },
    settings: { title: '应用设置', subtitle: '外观、版本与应用信息' }
  };

  const THEME_VALUES = ['system', 'light', 'dark'];
  const systemDark = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;
  const themeButtons = Array.from(document.querySelectorAll('[data-theme-option]'));

  /* ── Small helpers ─────────────────────────────────────────────────── */

  function bridge(method, ...args) {
    const api = window.go && window.go.main && window.go.main.App;
    if (!api || typeof api[method] !== 'function') {
      return Promise.reject(new Error('客户端后台尚未就绪'));
    }
    return api[method](...args);
  }

  function clearNativeWindowTitle() {
    if (view.nativeTitleCleared) return;
    const runtime = window.runtime;
    if (runtime && typeof runtime.WindowSetTitle === 'function') {
      // The sidebar already carries the app icon and name, so leave the native
      // title bar text empty on both Windows and macOS.
      runtime.WindowSetTitle('');
      view.nativeTitleCleared = true;
    }
  }

  function openExternalLink(event) {
    const href = event.currentTarget.getAttribute('href') || '';
    if (!/^https:\/\//.test(href)) return;
    event.preventDefault();
    const runtime = window.runtime;
    if (runtime && typeof runtime.BrowserOpenURL === 'function') {
      runtime.BrowserOpenURL(href);
    } else if (typeof window.open === 'function') {
      window.open(href, '_blank', 'noopener,noreferrer');
    }
  }

  function errorText(err) {
    if (!err) return '操作失败，请稍后重试';
    if (typeof err === 'string') return err;
    if (typeof err.message === 'string' && err.message) return err.message;
    return String(err);
  }

  function number(value, fallback = 0) {
    const n = Number(value);
    return Number.isFinite(n) ? n : fallback;
  }

  function pad2(n) {
    return String(n).padStart(2, '0');
  }

  function clock(ms) {
    const d = new Date(ms);
    return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
  }

  function formatInt(value) {
    return number(value).toLocaleString('en-US');
  }

  function toast(message, kind = '') {
    if (!message) return;
    while (el.toasts.children.length >= 4) el.toasts.firstElementChild.remove();
    const node = document.createElement('div');
    node.className = 'toast' + (kind ? ' is-' + kind : '');
    node.setAttribute('role', kind === 'error' ? 'alert' : 'status');
    node.textContent = message;
    el.toasts.append(node);
    window.setTimeout(() => {
      node.classList.add('is-leaving');
      window.setTimeout(() => node.remove(), 220);
    }, 3400);
  }

  /* ── Theme ─────────────────────────────────────────────────────────── */

  function resolveTheme(mode) {
    if (mode === 'light' || mode === 'dark') return mode;
    return systemDark && systemDark.matches ? 'dark' : 'light';
  }

  function rememberTheme(mode) {
    try {
      if (window.localStorage.getItem('vtubestudio-bridge-theme') !== mode) {
        window.localStorage.setItem('vtubestudio-bridge-theme', mode);
      }
    } catch (_) {
      // localStorage can be unavailable in hardened webviews; the backend
      // config remains authoritative, so this is only a first-paint cache.
    }
  }

  function applyTheme(mode, options = {}) {
    const normalized = THEME_VALUES.includes(mode) ? mode : 'system';
    const resolved = resolveTheme(normalized);
    const root = document.documentElement;
    root.dataset.theme = resolved;
    root.dataset.themeMode = normalized;
    view.themeMode = normalized;
    for (const button of themeButtons) {
      const active = button.dataset.themeOption === normalized;
      button.classList.toggle('is-active', active);
      button.setAttribute('aria-checked', active ? 'true' : 'false');
    }
    if (options.cache !== false) rememberTheme(normalized);
    if (options.native && view.nativeThemeMode !== normalized) {
      const runtime = window.runtime;
      if (runtime) {
        if (normalized === 'dark' && typeof runtime.WindowSetDarkTheme === 'function') {
          runtime.WindowSetDarkTheme();
        } else if (normalized === 'light' && typeof runtime.WindowSetLightTheme === 'function') {
          runtime.WindowSetLightTheme();
        } else if (normalized === 'system' && typeof runtime.WindowSetSystemDefaultTheme === 'function') {
          runtime.WindowSetSystemDefaultTheme();
        }
        view.nativeThemeMode = normalized;
      }
    }
  }

  async function onThemeClick(event) {
    const mode = event.currentTarget.dataset.themeOption;
    if (!view.state || busy() || !THEME_VALUES.includes(mode)) return;
    if ((view.state.config.theme || 'system') === mode) return;
    await runAction('SetTheme', mode);
  }

  if (systemDark) {
    systemDark.addEventListener('change', () => {
      if (view.themeMode === 'system') applyTheme('system', { native: false, cache: false });
    });
  }

  /* ── Header / controls ─────────────────────────────────────────────── */

  function pillFor(s) {
    if (view.offline) return ['后台未响应', 'is-error'];
    if (!s.enabled) {
      if (!s.config.iosIP) return ['等待配置', 'is-waiting'];
      return ['已暂停', 'is-paused'];
    }
    if (s.udp && s.udp.error) return ['UDP 端口异常', 'is-error'];
    const status = s.vts && s.vts.status;
    if (status === 'connected') {
      if (!s.config.iosIP) return ['待填写 iPhone', 'is-waiting'];
      return ['转发中', 'is-live'];
    }
    if (status === 'authorizing') return ['等待 VTube Studio 授权', 'is-waiting'];
    if (status === 'connecting') return ['正在连接 VTube Studio', 'is-waiting'];
    if (status === 'error') return ['VTube Studio 未连接', 'is-error'];
    return ['正在启动', 'is-waiting'];
  }

  function setPill(text, kind) {
    el.runPill.className = 'status-pill ' + kind;
    el.runPillText.textContent = text;
  }

  function setSideStatus(text, kind) {
    el.sideDot.className = kind;
    el.sideStatus.textContent = text;
  }

  function setStatusCell(id, text, kind) {
    const cell = $(id);
    cell.className = 'status-cell' + (kind ? ' ' + kind : '');
    cell.querySelector('strong').textContent = text;
  }

  function renderStatusLine(s) {
    const input = s.input || {};
    const udp = s.udp || {};
    const vts = s.vts || {};
    const ios = s.ios || {};

    if (udp.error && s.enabled) {
      setStatusCell('statusUDP', '监听失败', 'is-bad');
    } else if (!s.enabled) {
      setStatusCell('statusUDP', '已暂停', '');
    } else if (udp.listening) {
      setStatusCell('statusUDP', `监听 :${udp.port}`, 'is-good');
    } else {
      setStatusCell('statusUDP', '未启动', '');
    }

    if (!s.config.iosIP) {
      setStatusCell('statusPhone', '未设置 iPhone 地址', '');
    } else if (!s.enabled) {
      setStatusCell('statusPhone', '已暂停', '');
    } else if (ios.error) {
      setStatusCell('statusPhone', '请求发送失败', 'is-bad');
    } else if (input.receiving && input.source === 'iphone') {
      setStatusCell('statusPhone', '正在回包', 'is-good');
    } else if (udp.listening) {
      setStatusCell('statusPhone', '已请求，等待回包', 'is-warn');
    } else {
      setStatusCell('statusPhone', '等待启动', '');
    }

    if (vts.status === 'connected') {
      setStatusCell('statusVTS', '已连接' + (vts.version ? ' · ' + vts.version : ''), 'is-good');
    } else if (vts.status === 'authorizing') {
      setStatusCell('statusVTS', '等待 Allow 授权', 'is-warn');
    } else if (vts.status === 'connecting') {
      setStatusCell('statusVTS', '正在连接…', 'is-warn');
    } else if (vts.status === 'error') {
      setStatusCell('statusVTS', '未连接', 'is-bad');
    } else if (s.enabled) {
      setStatusCell('statusVTS', '正在启动…', '');
    } else {
      setStatusCell('statusVTS', '已暂停', '');
    }

    el.rxRate.textContent = number(input.rxRate).toFixed(1);
    el.txRate.textContent = number(input.txRate).toFixed(1);
    el.rxRate.title = `累计收到 ${formatInt(input.rxTotal)} 帧，无效 UDP 包 ${formatInt(input.invalid)} 个`;
    el.txRate.title = `累计转发 ${formatInt(input.txTotal)} 帧`;
  }

  function showNotice(kind, title, text) {
    el.notice.hidden = false;
    el.notice.className = 'notice' + (kind === 'error' ? ' is-error' : '');
    el.noticeTitle.textContent = title;
    el.noticeText.textContent = text;
  }

  function hideNotice() {
    el.notice.hidden = true;
  }

  function renderNotice(s) {
    if (!s.enabled) {
      if (!s.config.iosIP) {
        showNotice('warn', '先完成首次配置', '填写 iPhone 地址并保存后会自动开始转发；之后每次打开都会沿用上次的运行状态。');
      } else {
        hideNotice();
      }
      return;
    }
    const vts = s.vts || {};
    const udp = s.udp || {};
    if (udp.error) {
      showNotice('error', 'UDP 监听失败', `${udp.error}。请关闭占用 UDP 端口的其他程序后重试。`);
      return;
    }
    if (vts.status === 'authorizing') {
      showNotice('warn', '等待 VTube Studio 授权', (vts.message || '请在 VTube Studio 弹窗中允许该插件连接') + '。');
      return;
    }
    if (vts.status === 'error') {
      showNotice('error', 'PC VTube Studio 未连接', (vts.message || '正在自动重试') + '。');
      return;
    }
    if (vts.status === 'connected' && s.ios && s.ios.error) {
      showNotice('error', 'iPhone 请求发送失败', s.ios.error + '。');
      return;
    }
    if (vts.status === 'connected' && !s.config.iosIP) {
      showNotice('warn', '还差一步：填写 iPhone 地址', '填好 iPhone 地址并保存后，VTube Studio Bridge 就会向手机请求面捕数据。');
      return;
    }
    if (vts.status === 'connected' && s.config.iosIP && !s.input.receiving) {
      showNotice(
        'warn',
        '还没有收到 iPhone 回包',
        '确认手机和 PC 在同一个局域网、iPhone 端已开启“3rd Party PC Clients”；如果仍无数据，可检查右侧的防火墙放行状态。'
      );
      return;
    }
    hideNotice();
  }

  /* ── Config form ───────────────────────────────────────────────────── */

  function setSmoothingDisplay() {
    const value = Math.min(0.95, Math.max(0, number(el.cfgSmoothing.value, 0.35)));
    el.smoothingOut.textContent = Math.round(value * 100) + '%';
    el.cfgSmoothing.style.setProperty('--range-fill', ((value / 0.95) * 100).toFixed(1) + '%');
  }

  function fillForm(cfg) {
    if (!cfg) return;
    el.cfgIosIp.value = cfg.iosIP || '';
    el.cfgVtsIp.value = cfg.vtsIP || '';
    el.cfgSmoothing.value = String(cfg.smoothing);
    el.cfgSendRate.value = String(cfg.sendRate);
    el.cfgReqInterval.value = String(cfg.requestIntervalMs);
    el.cfgReqDuration.value = String(cfg.requestDuration);
    for (const input of numericInputs) input.setCustomValidity('');
    setSmoothingDisplay();
  }

  function readForm() {
    return {
      iosIP: el.cfgIosIp.value.trim(),
      vtsIP: el.cfgVtsIp.value.trim(),
      smoothing: Number(el.cfgSmoothing.value),
      sendRate: Number(el.cfgSendRate.value),
      requestIntervalMs: Number(el.cfgReqInterval.value),
      requestDuration: Number(el.cfgReqDuration.value)
    };
  }

  function validateNumericInput(input) {
    const raw = input.value.trim();
    const min = Number(input.dataset.min);
    const max = Number(input.dataset.max);
    let message = '';
    if (!raw) {
      message = '请填写正整数';
    } else if (!/^\d+$/.test(raw)) {
      message = '仅支持正整数';
    } else {
      const value = Number(raw);
      if (!Number.isSafeInteger(value)) message = '请输入有效的正整数';
      else if (value < min || value > max) message = `请输入 ${min}–${max} 之间的整数`;
    }
    input.setCustomValidity(message);
    return !message;
  }

  function validateNumericFields() {
    let valid = true;
    for (const input of numericInputs) {
      if (!validateNumericInput(input)) valid = false;
    }
    return valid;
  }

  function bumpNumericInput(input, direction) {
    if (!input) return;
    const min = Number(input.dataset.min);
    const max = Number(input.dataset.max);
    const step = Number(input.dataset.step) || 1;
    const raw = input.value.trim();
    let current;
    if (/^\d+$/.test(raw)) current = Math.min(max, Math.max(min, Number(raw)));
    else current = direction > 0 ? min - step : min + step;
    const next = Math.min(max, Math.max(min, current + direction * step));
    input.value = String(next);
    validateNumericInput(input);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  }

  function busy() {
    return view.offline || view.saving || view.actionPending || view.firewallPending;
  }

  function updateSaveUI() {
    el.btnSave.disabled = busy();
    el.btnSave.classList.toggle('is-dirty', view.dirty && !view.saving);
    el.btnSave.textContent = view.saving ? '正在应用…' : '保存并应用';
    let message;
    if (view.formMsg) message = view.formMsg;
    else if (view.dirty) message = { kind: 'dirty', text: '有未保存的更改' };
    else if (view.state) message = { kind: '', text: '所有设置已保存' };
    else message = { kind: '', text: '正在读取状态…' };
    el.saveHint.textContent = message.text;
    el.saveHint.className = 'save-hint' + (message.kind ? ' is-' + message.kind : '');
  }

  function updateTokenUI(s) {
    const hasToken = !!s.config.hasAuthToken;
    if (hasToken) {
      el.tokenState.textContent = '授权令牌已保存 · 连接 VTube Studio 时自动复用';
    } else if (s.vts.status === 'authorizing') {
      el.tokenState.textContent = '等待 VTube Studio 的 Allow 授权…';
    } else {
      el.tokenState.textContent = '尚未授权 · 首次连接 VTube Studio 时会弹出 Allow';
    }
    el.btnResetAuth.disabled = busy() || !(hasToken || s.vts.status === 'authorizing');
  }

  function updateFirewallUI(s) {
    const fw = s.firewall || { state: 'unavailable', supported: false };
    const supported = !!fw.supported;
    const canApply = !!fw.canApply;
    const titles = {
      allowed: '已放行',
      missing: '尚未放行',
      checking: '正在检查…',
      unknown: '状态未知',
      unavailable: '无需配置'
    };
    el.fwStatus.className = 'fw-status is-' + (fw.state || 'unknown');
    el.fwTitle.textContent = titles[fw.state] || '状态未知';
    el.fwText.textContent = fw.message || '';
    el.btnFirewall.hidden = !supported;
    el.fwHelp.hidden = !supported;
    if (!supported) return;

    el.btnFirewall.disabled = busy() || !canApply || fw.state === 'checking';
    if (view.firewallPending) el.btnFirewall.textContent = '等待管理员授权…';
    else if (fw.state === 'allowed') el.btnFirewall.textContent = '重新应用规则';
    else el.btnFirewall.textContent = '允许通过防火墙';
    el.fwHelp.textContent = fw.state === 'allowed'
      ? '规则按程序生效，修改监听端口后无需重新放行。'
      : '会弹出一次 UAC 管理员授权，由 Windows 添加规则；仅对专用 / 域网络生效。';
  }

  function updateLogButtons(s) {
    const count = s && Array.isArray(s.logs) ? s.logs.length : 0;
    el.btnCopyLogs.disabled = count === 0;
    el.btnClearLogs.disabled = count === 0 || busy();
  }

  function updateControls(s) {
    if (!s) return;
    const blocked = busy();
    el.btnToggle.disabled = blocked || (!s.enabled && !s.config.iosIP);
    el.btnToggleText.textContent = s.enabled ? '暂停转发' : '开始转发';
    el.btnToggle.classList.toggle('is-start', !s.enabled);
    el.btnToggle.title = !s.enabled && !s.config.iosIP ? '先填写并保存 iPhone 地址' : '';

    for (const button of themeButtons) button.disabled = blocked;
    el.btnFactoryReset.disabled = blocked;

    updateSaveUI();
    updateTokenUI(s);
    updateFirewallUI(s);
    updateLogButtons(s);
  }

  /* ── Logs view ─────────────────────────────────────────────────────── */

  function scrollLogsToBottom() {
    el.logList.scrollTop = el.logList.scrollHeight;
  }

  function renderLogs(s) {
    const logs = Array.isArray(s.logs) ? s.logs : [];
    const last = logs.length ? logs[logs.length - 1] : null;
    const first = logs.length ? logs[0] : null;
    const key = `${logs.length}:${first ? first.id : 0}:${last ? last.id : 0}:${last ? last.text : ''}`;
    el.navLogCount.textContent = logs.length ? String(logs.length) : '';
    el.logSummary.textContent = `${logs.length} 条`;
    if (key === view.logKey) {
      updateLogButtons(s);
      return;
    }
    view.logKey = key;
    const previousScrollTop = el.logList.scrollTop;
    el.logList.replaceChildren();
    el.logEmpty.hidden = logs.length > 0;
    if (!logs.length) {
      updateLogButtons(s);
      return;
    }

    const fragment = document.createDocumentFragment();
    for (const entry of logs) {
      const item = document.createElement('li');
      item.className = 'log-row log-' + (entry.level === 'warn' || entry.level === 'error' ? entry.level : 'info');
      const time = document.createElement('span');
      time.className = 'log-time';
      time.textContent = clock(number(entry.at));
      const dot = document.createElement('i');
      dot.className = 'log-dot';
      dot.setAttribute('aria-hidden', 'true');
      const text = document.createElement('span');
      text.className = 'log-text';
      text.textContent = entry.text || '';
      item.append(time, dot, text);
      fragment.append(item);
    }
    el.logList.append(fragment);
    if (el.autoScroll.checked) requestAnimationFrame(scrollLogsToBottom);
    else el.logList.scrollTop = previousScrollTop;
    updateLogButtons(s);
  }

  async function copyLogs() {
    const logs = (view.state && view.state.logs) || [];
    if (!logs.length) return;
    const text = logs.map((entry) => `[${clock(number(entry.at))}] [${String(entry.level || 'info').toUpperCase()}] ${entry.text || ''}`).join('\n');
    try {
      if (window.runtime && typeof window.runtime.ClipboardSetText === 'function') {
        await window.runtime.ClipboardSetText(text);
      } else if (navigator.clipboard && navigator.clipboard.writeText) {
        await navigator.clipboard.writeText(text);
      } else {
        throw new Error('当前环境不支持访问剪贴板');
      }
      toast('已复制全部日志', 'ok');
    } catch (err) {
      toast('复制失败：' + errorText(err), 'error');
    }
  }

  function setActiveView(name) {
    if (!VIEW_META[name]) return;
    view.activeView = name;
    el.viewConfig.hidden = name !== 'config';
    el.viewLogs.hidden = name !== 'logs';
    el.viewSettings.hidden = name !== 'settings';
    el.navConfig.classList.toggle('is-active', name === 'config');
    el.navLogs.classList.toggle('is-active', name === 'logs');
    el.navSettings.classList.toggle('is-active', name === 'settings');
    if (name === 'config') el.navConfig.setAttribute('aria-current', 'page');
    else el.navConfig.removeAttribute('aria-current');
    if (name === 'logs') el.navLogs.setAttribute('aria-current', 'page');
    else el.navLogs.removeAttribute('aria-current');
    if (name === 'settings') el.navSettings.setAttribute('aria-current', 'page');
    else el.navSettings.removeAttribute('aria-current');
    el.pageTitle.textContent = VIEW_META[name].title;
    el.pageSubtitle.textContent = VIEW_META[name].subtitle;
    if (name === 'logs' && el.autoScroll.checked) requestAnimationFrame(scrollLogsToBottom);
  }

  /* ── State → DOM ───────────────────────────────────────────────────── */

  function applyState(s) {
    view.state = s;
    applyTheme(s.config.theme || 'system', { native: true, cache: true });

    const [pillText, pillKind] = pillFor(s);
    setPill(pillText, pillKind);
    setSideStatus(pillText, pillKind);
    el.sideVersion.textContent = 'v' + (s.version || '—');
    el.appVersion.textContent = 'v' + (s.version || '—');
    document.title = s.enabled ? `${pillText} · VTube Studio Bridge` : 'VTube Studio Bridge';
    clearNativeWindowTitle();

    renderStatusLine(s);
    renderNotice(s);
    if (!view.dirty && !view.saving) fillForm(s.config);
    renderLogs(s);
    updateControls(s);
  }

  function applyOffline(message) {
    setPill('后台未响应', 'is-error');
    setSideStatus('后台未响应', 'is-error');
    if (view.activeView === 'config') {
      showNotice('error', '客户端后台未响应', (message || '请稍候') + '；界面会自动重试。');
    }
    el.btnToggle.disabled = true;
    el.btnSave.disabled = true;
    el.btnFirewall.disabled = true;
    el.btnResetAuth.disabled = true;
    el.btnClearLogs.disabled = true;
    for (const button of themeButtons) button.disabled = true;
    el.saveHint.textContent = '无法连接客户端后台，正在自动重试…';
    el.saveHint.className = 'save-hint is-error';
  }

  async function poll() {
    if (view.polling) return;
    view.polling = true;
    const epoch = view.epoch;
    try {
      const s = await bridge('GetState');
      if (epoch === view.epoch) {
        if (!s || typeof s.enabled !== 'boolean' || !s.config) throw new Error('客户端后台返回了意外的状态');
        const recovered = view.offline;
        view.offline = false;
        applyState(s);
        if (recovered) toast('已恢复与客户端后台的连接', 'ok');
      }
    } catch (err) {
      if (epoch === view.epoch) {
        view.offline = true;
        applyOffline(errorText(err));
      }
    } finally {
      view.polling = false;
      window.clearTimeout(view.pollTimer);
      view.pollTimer = window.setTimeout(poll, view.offline ? 1200 : 300);
    }
  }

  /* ── Actions ───────────────────────────────────────────────────────── */

  async function runAction(method, ...args) {
    if (view.actionPending || view.offline) return null;
    view.actionPending = true;
    if (view.state) updateControls(view.state);
    try {
      const result = await bridge(method, ...args);
      view.epoch++;
      if (result && typeof result === 'object' && result.config) {
        view.state = result;
        applyState(result);
      }
      return result;
    } catch (err) {
      toast(errorText(err), 'error');
      return null;
    } finally {
      view.actionPending = false;
      if (view.state) updateControls(view.state);
    }
  }

  async function onToggle() {
    if (!view.state || busy()) return;
    const target = !view.state.enabled;
    const s = await runAction('SetEnabled', target);
    if (!s) return;
    if (target && s.udp && s.udp.error) toast('已开启转发，但 UDP 端口仍不可用，请修改监听端口后保存', 'error');
    else toast(target ? '已开始转发' : '已暂停转发', 'ok');
  }

  async function onResetAuth() {
    if (!view.state || busy()) return;
    if (!window.confirm('重置后，VTube Studio 会再次弹出插件授权窗口。\n\n继续重置授权吗？')) return;
    const s = await runAction('ResetAuth');
    if (!s) return;
    toast(s.enabled ? '已清除授权令牌，请留意 VTube Studio 的 Allow 弹窗' : '已清除授权令牌，下次开始转发时会重新询问', 'ok');
  }

  function openResetModal() {
    if (!view.state || busy()) return;
    el.resetModal.hidden = false;
    el.btnResetConfirm.disabled = false;
    el.btnResetCancel.focus();
  }

  function closeResetModal() {
    if (view.actionPending) return;
    el.resetModal.hidden = true;
    el.btnFactoryReset.focus();
  }

  async function onFactoryResetConfirm() {
    if (!view.state || view.actionPending || view.offline) return;
    view.actionPending = true;
    el.btnResetConfirm.disabled = true;
    updateControls(view.state);
    try {
      const s = await bridge('ResetAll');
      view.epoch++;
      el.resetModal.hidden = true;
      view.dirty = false;
      view.saving = false;
      view.formMsg = { kind: 'ok', text: '已恢复出厂设置。' };
      if (s && s.config) {
        view.state = s;
        applyState(s);
      }
      toast('已恢复出厂设置，所有配置和授权已清除', 'ok');
    } catch (err) {
      el.btnResetConfirm.disabled = false;
      toast(errorText(err), 'error');
    } finally {
      view.actionPending = false;
      if (view.state) updateControls(view.state);
    }
  }

  async function onSave(event) {
    event.preventDefault();
    if (!view.state || view.saving || view.actionPending || view.firewallPending || view.offline) return;
    validateNumericFields();
    if (!el.viewConfig.reportValidity()) {
      view.formMsg = { kind: 'error', text: '请先修正输入项，再保存设置。' };
      updateSaveUI();
      return;
    }
    view.saving = true;
    view.formMsg = null;
    const wasEnabled = !!view.state.enabled;
    updateControls(view.state);
    try {
      const s = await bridge('SaveConfig', readForm());
      view.epoch++;
      view.saving = false;
      view.dirty = false;
      view.formMsg = { kind: 'ok', text: '设置已保存并生效。' };
      if (s) {
        view.state = s;
        applyState(s);
      }
      toast(!wasEnabled && s && s.enabled ? '设置已保存，转发已开始' : '设置已保存并生效', 'ok');
    } catch (err) {
      view.saving = false;
      view.formMsg = { kind: 'error', text: errorText(err) };
      updateSaveUI();
      toast(errorText(err), 'error');
    } finally {
      view.saving = false;
      if (view.state) updateControls(view.state);
    }
  }

  function onFormInput(event) {
    if (event.target === el.cfgSmoothing) setSmoothingDisplay();
    if (numericInputs.includes(event.target)) validateNumericInput(event.target);
    view.dirty = true;
    view.formMsg = null;
    updateSaveUI();
  }

  async function onCopyLogs() {
    await copyLogs();
  }

  async function onClearLogs() {
    if (!view.state || busy()) return;
    const s = await runAction('ClearLogs');
    if (s) toast('日志已清空', 'ok');
  }

  async function onAllowFirewall() {
    if (!view.state || busy()) return;
    view.firewallPending = true;
    updateControls(view.state);
    try {
      const s = await bridge('AllowFirewall');
      view.epoch++;
      if (s && s.config) {
        view.state = s;
        applyState(s);
      }
      toast('Windows 防火墙规则已应用', 'ok');
    } catch (err) {
      const message = errorText(err);
      view.epoch++;
      try {
        const s = await bridge('GetState');
        view.state = s;
        applyState(s);
      } catch (_) {
        // The regular polling loop will surface a backend disconnect.
      }
      toast(message, 'error');
    } finally {
      view.firewallPending = false;
      if (view.state) updateControls(view.state);
    }
  }

  /* ── Wiring ────────────────────────────────────────────────────────── */

  const initialMode = document.documentElement.dataset.themeMode;
  applyTheme(THEME_VALUES.includes(initialMode) ? initialMode : 'system', { native: false, cache: false });

  if (!window.go || !window.go.main || !window.go.main.App) {
    setTimeout(() => {
      if (!window.go || !window.go.main || !window.go.main.App) {
        view.offline = true;
        applyOffline('客户端桥接尚未就绪');
      }
    }, 1500);
  }

  el.navConfig.addEventListener('click', () => setActiveView('config'));
  el.navLogs.addEventListener('click', () => setActiveView('logs'));
  el.navSettings.addEventListener('click', () => setActiveView('settings'));
  el.btnToggle.addEventListener('click', onToggle);
  el.btnResetAuth.addEventListener('click', onResetAuth);
  el.btnCopyLogs.addEventListener('click', onCopyLogs);
  el.btnClearLogs.addEventListener('click', onClearLogs);
  el.btnFirewall.addEventListener('click', onAllowFirewall);
  el.autoScroll.addEventListener('change', () => {
    if (el.autoScroll.checked) scrollLogsToBottom();
  });
  for (const button of themeButtons) button.addEventListener('click', onThemeClick);
  for (const link of document.querySelectorAll('.project-link')) link.addEventListener('click', openExternalLink);
  el.viewConfig.addEventListener('submit', onSave);
  el.viewConfig.addEventListener('input', onFormInput);
  el.btnFactoryReset.addEventListener('click', openResetModal);
  el.btnResetCancel.addEventListener('click', closeResetModal);
  el.btnResetConfirm.addEventListener('click', onFactoryResetConfirm);
  el.resetModal.addEventListener('click', (event) => {
    if (event.target === el.resetModal) closeResetModal();
  });
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && !el.resetModal.hidden) closeResetModal();
  });
  for (const button of document.querySelectorAll('[data-step-for]')) {
    button.addEventListener('click', () => {
      if (busy()) return;
      bumpNumericInput(el[button.dataset.stepFor], Number(button.dataset.stepDir));
    });
  }
  for (const input of numericInputs) {
    input.addEventListener('keydown', (event) => {
      if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
      event.preventDefault();
      if (busy()) return;
      bumpNumericInput(input, event.key === 'ArrowUp' ? 1 : -1);
    });
  }

  setActiveView('config');
  setSmoothingDisplay();
  clearNativeWindowTitle();
  updateSaveUI();
  poll();
})();
