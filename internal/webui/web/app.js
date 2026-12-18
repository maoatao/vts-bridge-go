(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);
  const clamp = (value, lo, hi) => Math.min(hi, Math.max(lo, value));
  const toNumber = (value, fallback = 0) => {
    const n = Number(value);
    return Number.isFinite(n) ? n : fallback;
  };
  const pad2 = (n) => String(n).padStart(2, '0');
  const clockTime = (ms) => {
    const d = new Date(ms);
    return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
  };
  const formatInt = (n) => toNumber(n, 0).toLocaleString('en-US');
  const errorText = (err) => (err && err.message ? err.message : '操作失败，请稍后重试');

  const ELEMENT_IDS = [
    'runPill', 'runPillText', 'btnQuit', 'btnToggle', 'btnToggleText', 'btnSim', 'btnSimText',
    'routePanel', 'nodePhone', 'routePhone', 'routePhoneSub', 'linkUDP', 'nodeRelay', 'routeRate',
    'routeRateNote', 'linkVTS', 'nodeVts', 'routeVtsHost', 'routeVtsSub',
    'faceBadge', 'sourceBadge', 'faceStage', 'faceSvg', 'faceEmpty', 'faceHead', 'eyeLeftScale',
    'eyeRightScale', 'pupilLeft', 'pupilRight', 'browLeft', 'browRight', 'mouthGroup',
    'mouthOpenShape', 'mouthInner', 'mouthTongue', 'mouthSmileLine', 'cheekLeft', 'cheekRight',
    'roYaw', 'roPitch', 'roRoll', 'statRx', 'statTx', 'statRxTotal', 'statInvalid', 'chartMouth',
    'chartHead', 'paramColumns', 'connNote', 'connNoteText', 'configForm', 'cfgIosIp', 'cfgIosPort',
    'cfgListenPort', 'cfgVtsUrl', 'cfgSmoothing', 'smoothingOut', 'cfgSendRate', 'cfgReqInterval',
    'cfgReqDuration', 'cfgPluginDev', 'cfgPluginName', 'tokenState', 'btnResetAuth', 'btnSave',
    'btnSaveText', 'saveHint', 'logCount', 'logList', 'toasts'
  ];
  const el = {};
  for (const id of ELEMENT_IDS) el[id] = $(id);

  const PARAMS = {
    FaceAngleX: { label: '左右转头', lo: -30, hi: 30, digits: 1, unit: '°', signed: true },
    FaceAngleY: { label: '抬头 / 低头', lo: -30, hi: 30, digits: 1, unit: '°', signed: true },
    FaceAngleZ: { label: '歪头', lo: -30, hi: 30, digits: 1, unit: '°', signed: true },
    FacePositionX: { label: '脸部横移', lo: -10, hi: 10, digits: 2, signed: true },
    FacePositionY: { label: '脸部升降', lo: -10, hi: 10, digits: 2, signed: true },
    FacePositionZ: { label: '脸部前后', lo: -10, hi: 10, digits: 2, signed: true },
    EyeOpenLeft: { label: '左眼睁开', lo: 0, hi: 1, digits: 2 },
    EyeOpenRight: { label: '右眼睁开', lo: 0, hi: 1, digits: 2 },
    EyeLeftX: { label: '左眼视线 X', lo: -1, hi: 1, digits: 2, signed: true },
    EyeLeftY: { label: '左眼视线 Y', lo: -1, hi: 1, digits: 2, signed: true },
    EyeRightX: { label: '右眼视线 X', lo: -1, hi: 1, digits: 2, signed: true },
    EyeRightY: { label: '右眼视线 Y', lo: -1, hi: 1, digits: 2, signed: true },
    MouthOpen: { label: '张嘴', lo: 0, hi: 1, digits: 2 },
    MouthSmile: { label: '微笑', lo: 0, hi: 1, digits: 2 },
    MouthX: { label: '嘴角横移', lo: -1, hi: 1, digits: 2, signed: true },
    Brows: { label: '双眉高度', lo: -1, hi: 1, digits: 2, signed: true },
    BrowLeftY: { label: '左眉高度', lo: -1, hi: 1, digits: 2, signed: true },
    BrowRightY: { label: '右眉高度', lo: -1, hi: 1, digits: 2, signed: true },
    CheekPuff: { label: '鼓腮', lo: 0, hi: 1, digits: 2 },
    TongueOut: { label: '吐舌', lo: 0, hi: 1, digits: 2 }
  };

  const PARAM_GROUPS = [
    {
      title: '头部',
      hint: '角度 / 位移',
      ids: ['FaceAngleX', 'FaceAngleY', 'FaceAngleZ', 'FacePositionX', 'FacePositionY', 'FacePositionZ']
    },
    {
      title: '眼睛',
      hint: '开合 / 视线',
      ids: ['EyeOpenLeft', 'EyeOpenRight', 'EyeLeftX', 'EyeLeftY', 'EyeRightX', 'EyeRightY']
    },
    {
      title: '嘴部与眉毛',
      hint: '基础表情',
      ids: ['MouthOpen', 'MouthSmile', 'MouthX', 'Brows', 'BrowLeftY', 'BrowRightY', 'CheekPuff', 'TongueOut']
    }
  ];

  const CHARTS = [
    {
      canvas: el.chartMouth,
      lo: 0,
      hi: 1,
      labels: ['1.0', '0.5', '0'],
      series: [
        { key: 'mouthOpen', color: '#93f2c1' },
        { key: 'mouthSmile', color: '#ff977a' }
      ]
    },
    {
      canvas: el.chartHead,
      lo: -30,
      hi: 30,
      labels: ['30°', '0°', '-30°'],
      series: [
        { key: 'yaw', color: '#93f2c1' },
        { key: 'pitch', color: '#8ecbff' },
        { key: 'roll', color: '#ffd279' }
      ]
    }
  ];

  const view = {
    data: null,
    offline: false,
    formDirty: false,
    formMsg: null,
    saving: false,
    actionPending: false,
    quitting: false,
    logKey: '',
    rows: new Map(),
    pollTimer: null,
    epoch: 0
  };

  function buildParams() {
    const fragment = document.createDocumentFragment();
    for (const group of PARAM_GROUPS) {
      const section = document.createElement('section');
      section.className = 'param-group';
      const heading = document.createElement('h4');
      heading.className = 'param-group-title';
      heading.append(document.createTextNode(group.title));
      const hint = document.createElement('span');
      hint.textContent = group.hint;
      heading.append(hint);
      section.append(heading);

      for (const id of group.ids) {
        const meta = PARAMS[id];
        const row = document.createElement('div');
        row.className = 'param-row';
        row.title = id;

        const top = document.createElement('div');
        top.className = 'param-top';
        const name = document.createElement('span');
        name.className = 'param-name';
        name.append(document.createTextNode(meta.label));
        const code = document.createElement('code');
        code.textContent = id;
        name.append(code);
        const value = document.createElement('span');
        value.className = 'param-value';
        value.textContent = '—';
        top.append(name, value);

        const bar = document.createElement('div');
        bar.className = 'pbar' + (meta.lo < 0 && meta.hi > 0 ? ' bipolar' : '');
        const fill = document.createElement('i');
        fill.className = 'pfill';
        bar.append(fill);

        row.append(top, bar);
        section.append(row);
        view.rows.set(id, { value, fill, meta });
      }
      fragment.append(section);
    }
    el.paramColumns.append(fragment);
  }

  function displayValue(v, digits, unit, signed) {
    let text = toNumber(v, 0).toFixed(digits);
    if (signed && toNumber(v, 0) > 0) text = '+' + text;
    text = text.replace('-', '−');
    return text + (unit || '');
  }

  function renderParams(s) {
    const values = new Map();
    for (const p of s.params || []) {
      const n = Number(p.value);
      if (Number.isFinite(n)) values.set(p.id, n);
    }
    for (const [id, row] of view.rows) {
      const value = values.get(id);
      if (value === undefined) {
        row.value.textContent = '—';
        row.fill.style.left = '0%';
        row.fill.style.width = '0%';
        continue;
      }
      const meta = row.meta;
      const v = clamp(value, meta.lo, meta.hi);
      const pct = ((v - meta.lo) / (meta.hi - meta.lo)) * 100;
      let left = 0;
      let width = pct;
      if (meta.lo < 0 && meta.hi > 0) {
        left = Math.min(50, pct);
        width = Math.abs(pct - 50);
      }
      row.fill.style.left = left.toFixed(2) + '%';
      row.fill.style.width = width.toFixed(2) + '%';
      row.value.textContent = displayValue(value, meta.digits, meta.unit, meta.signed);
    }
  }

  function initials(value) {
    return Math.abs(value) < 0.005 ? 0 : value;
  }

  function applyFace(raw) {
    const yaw = clamp(toNumber(raw.yaw), -30, 30);
    const pitch = clamp(toNumber(raw.pitch), -30, 30);
    const roll = clamp(toNumber(raw.roll), -30, 30);
    const eyeOpenL = clamp(toNumber(raw.eyeOpenLeft, 1), 0, 1);
    const eyeOpenR = clamp(toNumber(raw.eyeOpenRight, 1), 0, 1);
    const eyeLX = clamp(toNumber(raw.eyeLeftX), -1, 1);
    const eyeLY = clamp(toNumber(raw.eyeLeftY), -1, 1);
    const eyeRX = clamp(toNumber(raw.eyeRightX), -1, 1);
    const eyeRY = clamp(toNumber(raw.eyeRightY), -1, 1);
    const browL = clamp(toNumber(raw.browLeftY), -1, 1);
    const browR = clamp(toNumber(raw.browRightY), -1, 1);
    const mouthOpen = clamp(toNumber(raw.mouthOpen), 0, 1);
    const smile = clamp(toNumber(raw.mouthSmile), 0, 1);
    const mouthX = clamp(toNumber(raw.mouthX), -1, 1);
    const tongue = clamp(toNumber(raw.tongueOut), 0, 1);
    const cheek = clamp(toNumber(raw.cheekPuff), 0, 1);

    el.faceHead.setAttribute(
      'transform',
      `rotate(${(roll * 0.27).toFixed(2)} 180 174) translate(${(yaw / 30 * 17).toFixed(2)} ${(-pitch / 30 * 11).toFixed(2)})`
    );

    const scaleL = 0.08 + 0.92 * eyeOpenL;
    const scaleR = 0.08 + 0.92 * eyeOpenR;
    el.eyeLeftScale.setAttribute('transform', `translate(0 159) scale(1 ${scaleL.toFixed(3)}) translate(0 -159)`);
    el.eyeRightScale.setAttribute('transform', `translate(0 159) scale(1 ${scaleR.toFixed(3)}) translate(0 -159)`);
    el.pupilLeft.setAttribute('transform', `translate(${(eyeLX * 6).toFixed(2)} ${(-eyeLY * 3.2).toFixed(2)})`);
    el.pupilRight.setAttribute('transform', `translate(${(eyeRX * 6).toFixed(2)} ${(-eyeRY * 3.2).toFixed(2)})`);
    el.browLeft.setAttribute('transform', `translate(0 ${(-browL * 5).toFixed(2)})`);
    el.browRight.setAttribute('transform', `translate(0 ${(-browR * 5).toFixed(2)})`);

    el.mouthGroup.setAttribute('transform', `translate(${(mouthX * 8).toFixed(2)} 0)`);
    const rx = 21 + 10 * smile + 3 * mouthOpen;
    const ry = 2.6 + 24 * mouthOpen;
    const cy = 231 + 8 * mouthOpen;
    el.mouthOpenShape.setAttribute('rx', rx.toFixed(2));
    el.mouthOpenShape.setAttribute('ry', ry.toFixed(2));
    el.mouthOpenShape.setAttribute('cy', cy.toFixed(2));
    el.mouthInner.setAttribute('rx', (rx * 0.72).toFixed(2));
    el.mouthInner.setAttribute('ry', Math.max(0.2, ry * 0.58).toFixed(2));
    el.mouthInner.setAttribute('cy', (cy + ry * 0.25).toFixed(2));
    el.mouthInner.setAttribute('opacity', mouthOpen > 0.04 ? '0.95' : '0');
    el.mouthTongue.setAttribute('rx', (rx * 0.42).toFixed(2));
    el.mouthTongue.setAttribute('ry', Math.max(0.1, ry * 0.28 * tongue).toFixed(2));
    el.mouthTongue.setAttribute('cy', (cy + ry * 0.55).toFixed(2));
    el.mouthTongue.setAttribute('opacity', tongue > 0.03 && mouthOpen > 0.08 ? '0.95' : '0');

    const cornerY = cy - Math.max(1.3, ry * 0.5);
    const ctrlY = cy + (mouthOpen < 0.08 ? 3 + 7 * smile : ry * 0.35 + 2 * smile);
    el.mouthSmileLine.setAttribute(
      'd',
      `M ${(180 - rx).toFixed(2)} ${cornerY.toFixed(2)} Q 180 ${ctrlY.toFixed(2)} ${(180 + rx).toFixed(2)} ${cornerY.toFixed(2)}`
    );
    el.mouthSmileLine.setAttribute('opacity', (mouthOpen > 0.55 ? 0.3 + 0.25 * smile : 0.55 + 0.35 * smile).toFixed(2));

    const cheekOpacity = Math.min(0.4, 0.1 + smile * 0.18 + cheek * 0.22);
    for (const cheekEl of [el.cheekLeft, el.cheekRight]) {
      cheekEl.setAttribute('rx', (19 + cheek * 7).toFixed(2));
      cheekEl.setAttribute('opacity', cheekOpacity.toFixed(2));
    }
  }

  function renderFace(s) {
    const active = !!(s.input && s.input.receiving);
    const found = active && !!s.input.faceFound;
    el.faceStage.classList.toggle('is-idle', !found);
    el.faceEmpty.textContent = active ? '未检测到人脸' : '等待第一帧数据';

    if (!found) {
      applyFace({});
      el.roYaw.textContent = '—';
      el.roPitch.textContent = '—';
      el.roRoll.textContent = '—';
      return;
    }

    const params = new Map();
    for (const p of s.params || []) params.set(p.id, toNumber(p.value));
    const get = (id, fallback = 0) => (params.has(id) ? params.get(id) : fallback);
    applyFace({
      yaw: get('FaceAngleX'),
      pitch: get('FaceAngleY'),
      roll: get('FaceAngleZ'),
      eyeOpenLeft: get('EyeOpenLeft', 1),
      eyeOpenRight: get('EyeOpenRight', 1),
      eyeLeftX: get('EyeLeftX'),
      eyeLeftY: get('EyeLeftY'),
      eyeRightX: get('EyeRightX'),
      eyeRightY: get('EyeRightY'),
      browLeftY: get('BrowLeftY'),
      browRightY: get('BrowRightY'),
      mouthOpen: get('MouthOpen'),
      mouthSmile: get('MouthSmile'),
      mouthX: get('MouthX'),
      tongueOut: get('TongueOut'),
      cheekPuff: get('CheekPuff')
    });
    el.roYaw.textContent = displayValue(initials(get('FaceAngleX')), 1, '°', true);
    el.roPitch.textContent = displayValue(initials(get('FaceAngleY')), 1, '°', true);
    el.roRoll.textContent = displayValue(initials(get('FaceAngleZ')), 1, '°', true);
  }

  function drawChart(chart, history) {
    const canvas = chart.canvas;
    const cssWidth = Math.max(160, canvas.clientWidth || 280);
    const cssHeight = 104;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const width = Math.round(cssWidth * dpr);
    const height = Math.round(cssHeight * dpr);
    if (canvas.width !== width || canvas.height !== height) {
      canvas.width = width;
      canvas.height = height;
    }
    const ctx = canvas.getContext('2d');
    if (!ctx) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, cssWidth, cssHeight);

    const left = 31;
    const right = 8;
    const top = 8;
    const bottom = 7;
    const pw = cssWidth - left - right;
    const ph = cssHeight - top - bottom;
    const font = '9px "SFMono-Regular", Consolas, monospace';
    ctx.font = font;
    ctx.textBaseline = 'middle';
    ctx.lineWidth = 1;

    for (let i = 0; i < 3; i++) {
      const y = top + (ph * i) / 2;
      ctx.beginPath();
      ctx.moveTo(left, y + 0.5);
      ctx.lineTo(cssWidth - right, y + 0.5);
      ctx.strokeStyle = 'rgba(223, 245, 235, 0.075)';
      ctx.stroke();
      ctx.fillStyle = '#64736f';
      ctx.textAlign = 'right';
      ctx.fillText(chart.labels[i], left - 6, y + 0.5);
    }

    const rows = (history || [])
      .filter((p) => p && Number.isFinite(Number(p.t)))
      .slice()
      .sort((a, b) => Number(a.t) - Number(b.t));
    if (!rows.length) {
      ctx.fillStyle = '#64736f';
      ctx.font = '10px "PingFang SC", "Microsoft YaHei", sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText('等待数据', left + pw / 2, top + ph / 2);
      return;
    }

    const lastT = Number(rows[rows.length - 1].t);
    // Fill the chart as soon as data starts arriving, then keep scrolling
    // within a 30-second window once enough history exists.
    let firstT = lastT - 30000;
    const earliestT = Number(rows[0].t);
    if (earliestT > firstT) firstT = earliestT;
    if (lastT - firstT < 1000) firstT = lastT - 1000;
    const visible = rows.filter((p) => Number(p.t) >= firstT);
    if (!visible.length) {
      ctx.fillStyle = '#64736f';
      ctx.font = '10px "PingFang SC", "Microsoft YaHei", sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText('等待数据', left + pw / 2, top + ph / 2);
      return;
    }

    const xOf = (t) => left + ((Number(t) - firstT) / (lastT - firstT)) * pw;
    const yOf = (value) => top + ((chart.hi - clamp(value, chart.lo, chart.hi)) / (chart.hi - chart.lo)) * ph;

    ctx.save();
    ctx.beginPath();
    ctx.rect(left, top - 2, pw, ph + 4);
    ctx.clip();

    for (const series of chart.series) {
      ctx.beginPath();
      let previousT = null;
      let hasPoint = false;
      for (const p of visible) {
        const t = Number(p.t);
        const value = clamp(toNumber(p[series.key]), chart.lo, chart.hi);
        const x = xOf(t);
        const y = yOf(value);
        if (!hasPoint) {
          ctx.moveTo(x, y);
          hasPoint = true;
        } else if (t - previousT > 750) {
          ctx.moveTo(x, y);
        } else {
          ctx.lineTo(x, y);
        }
        previousT = t;
      }
      if (hasPoint) {
        ctx.strokeStyle = series.color;
        ctx.lineWidth = 1.75;
        ctx.lineJoin = 'round';
        ctx.lineCap = 'round';
        ctx.stroke();

        const last = visible[visible.length - 1];
        ctx.beginPath();
        ctx.arc(xOf(last.t), yOf(toNumber(last[series.key])), 2.25, 0, Math.PI * 2);
        ctx.fillStyle = series.color;
        ctx.fill();
      }
    }
    ctx.restore();
  }

  function renderCharts(s) {
    for (const chart of CHARTS) drawChart(chart, s.history || []);
  }

  function renderStats(s) {
    const input = s.input || {};
    el.statRx.textContent = toNumber(input.rxRate).toFixed(1);
    el.statTx.textContent = toNumber(input.txRate).toFixed(1);
    el.statRxTotal.textContent = formatInt(input.rxTotal);
    el.statInvalid.textContent = formatInt(input.invalid);
  }

  function hostOf(url) {
    try {
      return new URL(url).host || url;
    } catch (_) {
      return url || '—';
    }
  }

  function renderRoute(s) {
    const input = s.input || {};
    const cfg = s.config || {};
    const sim = !!s.simulate;
    const receiving = !!input.receiving;
    const running = !!s.enabled;

    el.routePhone.textContent = cfg.iosIP || '尚未设置';
    el.routePhoneSub.textContent = `UDP 请求端口 :${cfg.iosPort}`;
    el.routeRate.textContent = running ? toNumber(input.rxRate).toFixed(1) : '0.0';
    el.routeVtsHost.textContent = hostOf(cfg.vtsURL);

    let rateNote = 'UDP 已暂停';
    if (running) {
      if (sim) rateNote = '内置模拟输入';
      else if (receiving && input.source === 'iphone') rateNote = 'UDP 收包中';
      else if (cfg.iosIP) rateNote = '等待 iPhone 回包';
      else rateNote = '等待 iPhone 地址';
    }
    el.routeRateNote.textContent = '· ' + rateNote;

    let vtsText = '已暂停';
    const status = s.vts && s.vts.status;
    if (status === 'connected') vtsText = '已连接' + (s.vts.version ? ' · ' + s.vts.version : '');
    else if (status === 'authorizing') vtsText = '等待 Allow 授权';
    else if (status === 'connecting') vtsText = '正在连接…';
    else if (status === 'error') vtsText = '连接失败，自动重试中';
    else if (running) vtsText = '正在启动…';
    el.routeVtsSub.textContent = vtsText;

    el.nodePhone.className = 'route-node' +
      (sim ? ' is-bypassed' : (running && cfg.iosIP && !s.ios.error ? ' is-active' : '')) +
      (s.ios.error && running ? ' is-error' : '');
    el.nodeRelay.className = 'route-node route-core' + (running && s.udp.listening ? ' is-active' : '') + (s.udp.error ? ' is-error' : '');
    el.nodeVts.className = 'route-node' + (status === 'connected' ? ' is-active' : '') + (status === 'error' ? ' is-error' : '');

    const udpActive = running && s.udp.listening && !!cfg.iosIP && !sim && !s.ios.error;
    el.linkUDP.className = 'route-link' +
      (udpActive && s.ios.lastRequestAt ? ' is-ready' : '') +
      (udpActive && receiving && input.source === 'iphone' ? ' is-active' : '');
    el.linkVTS.className = 'route-link' +
      (status === 'connected' ? ' is-ready' : '') +
      (status === 'connected' && toNumber(input.txRate) > 0.2 ? ' is-active' : '');
  }

  function setBadge(node, text, kind) {
    node.textContent = text;
    node.className = 'micro-badge' + (kind ? ' ' + kind : '');
  }

  function renderBadges(s) {
    const input = s.input || {};
    if (!s.enabled) {
      setBadge(el.faceBadge, '已暂停', '');
    } else if (!input.receiving) {
      setBadge(el.faceBadge, '等待数据', '');
    } else if (!input.faceFound) {
      setBadge(el.faceBadge, '未检测到人脸', 'is-warn');
    } else if (input.source === 'simulator') {
      setBadge(el.faceBadge, '模拟 · 人脸已锁定', 'is-sim');
    } else {
      setBadge(el.faceBadge, '人脸已锁定', 'is-live');
    }

    if (!input.receiving) {
      setBadge(el.sourceBadge, '数据源 —', 'badge-quiet');
    } else if (input.source === 'simulator') {
      setBadge(el.sourceBadge, '数据源 内置模拟', 'is-sim');
    } else {
      setBadge(el.sourceBadge, '数据源 ' + (input.sender || 'iPhone'), 'badge-quiet');
    }
  }

  function pillFor(s) {
    if (view.offline) return ['控制服务离线', 'is-error'];
    if (!s.enabled) return ['已暂停', 'is-paused'];
    if (s.udp && s.udp.error) return ['UDP 端口异常', 'is-error'];
    const status = s.vts && s.vts.status;
    if (status === 'connected') {
      if (s.simulate) return ['模拟转发中', 'is-sim'];
      if (!s.config.iosIP) return ['待填写 iPhone', 'is-waiting'];
      return ['转发中', 'is-live'];
    }
    if (status === 'authorizing') return ['等待 VTS 授权', 'is-waiting'];
    if (status === 'connecting') return ['正在连接 VTS', 'is-waiting'];
    if (status === 'error') return ['VTS 未连接', 'is-error'];
    return ['正在启动', 'is-waiting'];
  }

  function renderPill(s) {
    const [text, kind] = pillFor(s);
    el.runPill.className = 'status-pill ' + kind;
    el.runPillText.textContent = text;
  }

  function renderConnNote(s) {
    const status = s.vts && s.vts.status;
    let text = '';
    let kind = 'is-info';
    if (!s.enabled) {
      text = '转发已暂停。点击「开始转发」后监听 UDP 并连接 VTS。';
    } else if (s.udp && s.udp.error) {
      kind = 'is-error';
      text = 'UDP 监听失败：' + s.udp.error;
    } else if (status === 'connected') {
      kind = 'is-ok';
      text = 'PC VTube Studio 已连接' + (s.vts.version ? ' · ' + s.vts.version : '');
      if (s.ios && s.ios.error) {
        kind = 'is-warn';
        text = 'VTS 已连接，但向 iPhone 请求失败：' + s.ios.error;
      } else if (s.simulate) {
        text += ' · 正在使用内置模拟输入';
      } else if (!s.config.iosIP) {
        text += ' · 填写 iPhone 地址后保存即可开始请求';
      } else if (s.input && s.input.receiving) {
        text += ' · 正在接收' + (s.input.source === 'simulator' ? '模拟' : ' iPhone ') + '面捕数据';
      } else {
        text += ' · 已向 iPhone 请求，等待回包';
      }
    } else if (status === 'authorizing') {
      kind = 'is-warn';
      text = (s.vts && s.vts.message) || '请在 VTube Studio 的弹窗中允许 GoRelay 连接';
    } else if (status === 'error') {
      kind = 'is-error';
      text = (s.vts && s.vts.message) || 'VTS 未连接，正在自动重试';
    } else if (status === 'connecting') {
      text = (s.vts && s.vts.message) || '正在连接 PC VTube Studio…';
    } else {
      text = '正在启动转发…';
    }
    el.connNote.className = 'conn-note ' + kind;
    el.connNoteText.textContent = text;
  }

  function renderLogs(s) {
    const logs = Array.isArray(s.logs) ? s.logs : [];
    const last = logs.length ? logs[logs.length - 1] : null;
    const key = `${logs.length}:${last ? last.id : 0}:${last ? last.text : ''}`;
    if (key === view.logKey) return;
    view.logKey = key;
    el.logCount.textContent = String(logs.length);
    el.logList.replaceChildren();
    if (!logs.length) {
      const empty = document.createElement('li');
      empty.className = 'log-empty';
      empty.textContent = '暂无事件';
      el.logList.append(empty);
      return;
    }
    const fragment = document.createDocumentFragment();
    for (let i = logs.length - 1; i >= 0; i--) {
      const entry = logs[i];
      const item = document.createElement('li');
      item.className = 'log-item log-' + (entry.level || 'info');
      const time = document.createElement('span');
      time.className = 'log-time';
      time.textContent = clockTime(entry.at);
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
  }

  function setSmoothingDisplay() {
    const value = clamp(toNumber(el.cfgSmoothing.value, 0.35), 0, 0.95);
    el.smoothingOut.textContent = Math.round(value * 100) + '%';
    el.cfgSmoothing.style.setProperty('--fill', (value / 0.95 * 100).toFixed(1) + '%');
  }

  function fillConfigForm(cfg) {
    if (!cfg) return;
    el.cfgIosIp.value = cfg.iosIP || '';
    el.cfgIosPort.value = String(cfg.iosPort);
    el.cfgListenPort.value = String(cfg.listenPort);
    el.cfgVtsUrl.value = cfg.vtsURL || '';
    el.cfgSmoothing.value = String(cfg.smoothing);
    el.cfgSendRate.value = String(cfg.sendRate);
    el.cfgReqInterval.value = String(cfg.requestIntervalMs);
    el.cfgReqDuration.value = String(cfg.requestDuration);
    el.cfgPluginName.value = cfg.pluginName || '';
    el.cfgPluginDev.value = cfg.pluginDeveloper || '';
    setSmoothingDisplay();
  }

  function readConfigForm() {
    return {
      iosIP: el.cfgIosIp.value.trim(),
      iosPort: Number(el.cfgIosPort.value),
      listenPort: Number(el.cfgListenPort.value),
      vtsURL: el.cfgVtsUrl.value.trim(),
      smoothing: Number(el.cfgSmoothing.value),
      sendRate: Number(el.cfgSendRate.value),
      requestIntervalMs: Number(el.cfgReqInterval.value),
      requestDuration: Number(el.cfgReqDuration.value),
      pluginName: el.cfgPluginName.value.trim(),
      pluginDeveloper: el.cfgPluginDev.value.trim()
    };
  }

  function updateFormUI() {
    el.btnSave.classList.toggle('is-dirty', view.formDirty);
    el.btnSave.disabled = view.saving || view.offline;
    el.btnSaveText.textContent = view.saving ? '正在应用…' : (view.formDirty ? '保存并应用更改' : '保存并应用');
    const message = view.formMsg || (view.formDirty
      ? { text: '有未保存的更改', kind: 'dirty' }
      : { text: '修改后点击保存；正在转发时会自动重连。', kind: '' });
    el.saveHint.textContent = message.text;
    el.saveHint.className = 'save-hint' + (message.kind ? ' is-' + message.kind : '');
  }

  function updateControls(s) {
    const blocked = view.actionPending || view.saving || view.offline;
    el.btnToggle.disabled = blocked;
    el.btnToggleText.textContent = s.enabled ? '暂停转发' : '开始转发';
    el.btnToggle.classList.toggle('is-start', !s.enabled);

    el.btnSim.disabled = blocked || !s.enabled || !s.udp.listening;
    el.btnSimText.textContent = s.simulate ? '停止模拟' : '模拟输入';
    el.btnSim.classList.toggle('is-on', !!s.simulate);
    el.btnSim.setAttribute('aria-pressed', s.simulate ? 'true' : 'false');

    el.btnQuit.disabled = view.actionPending;

    if (s.config.hasAuthToken) {
      el.tokenState.textContent = '授权令牌已保存 · 连接时自动复用';
      el.btnResetAuth.disabled = blocked;
    } else if (s.vts.status === 'authorizing') {
      el.tokenState.textContent = '等待 VTS 的 Allow 授权…';
      el.btnResetAuth.disabled = blocked;
    } else {
      el.tokenState.textContent = '尚未授权 · 首次连接 VTS 时会弹出 Allow';
      el.btnResetAuth.disabled = true;
    }
  }

  function applyState(s) {
    view.data = s;
    renderPill(s);
    renderConnNote(s);
    renderRoute(s);
    renderBadges(s);
    renderFace(s);
    renderStats(s);
    renderParams(s);
    renderCharts(s);
    renderLogs(s);
    if (!view.formDirty && !view.saving) fillConfigForm(s.config);
    updateFormUI();
    updateControls(s);
  }

  function markOffline(pillText, noteText) {
    el.runPill.className = 'status-pill is-error';
    el.runPillText.textContent = pillText;
    el.connNote.className = 'conn-note is-error';
    el.connNoteText.textContent = noteText;
    el.btnToggle.disabled = true;
    el.btnSim.disabled = true;
    el.btnSave.disabled = true;
    el.btnResetAuth.disabled = true;
    setBadge(el.faceBadge, pillText, 'is-warn');
  }

  async function api(url, method = 'GET', body) {
    const options = { method, cache: 'no-store', headers: {} };
    if (method !== 'GET' && method !== 'HEAD') {
      options.headers['Content-Type'] = 'application/json';
      options.body = JSON.stringify(body === undefined ? {} : body);
    }
    let response;
    try {
      response = await fetch(url, options);
    } catch (_) {
      throw new Error('无法连接本地控制服务');
    }
    const raw = await response.text();
    let data = null;
    if (raw) {
      try {
        data = JSON.parse(raw);
      } catch (_) {
        data = null;
      }
    }
    if (!response.ok) {
      throw new Error((data && data.error) ? data.error : `请求失败（HTTP ${response.status}）`);
    }
    return data;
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
      window.setTimeout(() => node.remove(), 230);
    }, 3800);
  }

  async function refresh() {
    if (view.quitting) return;
    const epoch = view.epoch;
    try {
      const data = await api('/api/state');
      if (epoch !== view.epoch) {
        scheduleNextPoll();
        return;
      }
      if (!data || typeof data.enabled !== 'boolean' || !data.config || !data.input) {
        throw new Error('控制服务返回了意外的数据');
      }
      const wasOffline = view.offline;
      view.offline = false;
      el.runPill.removeAttribute('title');
      applyState(data);
      if (wasOffline) toast('已恢复与本地控制服务的连接', 'ok');
    } catch (err) {
      if (epoch !== view.epoch) {
        scheduleNextPoll();
        return;
      }
      view.offline = true;
      markOffline('控制服务离线', '无法连接本地控制服务。请确认 vts-relay.exe 仍在运行，然后刷新本页。');
      if (err && err.message && err.message !== 'Failed to fetch') {
        el.runPill.title = err.message;
      }
    }
    scheduleNextPoll();
  }

  function scheduleNextPoll() {
    window.clearTimeout(view.pollTimer);
    view.pollTimer = window.setTimeout(refresh, view.offline ? 1500 : 260);
  }

  async function postAction(path, body) {
    if (view.actionPending) return null;
    view.actionPending = true;
    if (view.data) updateControls(view.data);
    try {
      const response = await api(path, 'POST', body);
      if (response && response.state) {
        view.epoch++;
        view.data = response.state;
        applyState(response.state);
      }
      return response;
    } catch (err) {
      toast(errorText(err), 'error');
      return null;
    } finally {
      view.actionPending = false;
      if (view.data && !view.quitting) updateControls(view.data);
    }
  }

  async function onToggle() {
    if (!view.data || view.actionPending) return;
    const target = !view.data.enabled;
    const response = await postAction('/api/control', { enabled: target });
    if (!response) return;
    if (target && view.data.udp && view.data.udp.error) {
      toast('已开启转发，但 UDP 端口仍不可用，请修改监听端口后保存', 'error');
    } else {
      toast(target ? '已开始转发' : '已暂停转发', 'ok');
    }
  }

  async function onSimulate() {
    if (!view.data || view.actionPending) return;
    const target = !view.data.simulate;
    const response = await postAction('/api/simulate', { enabled: target });
    if (!response) return;
    if (target) {
      const connected = view.data.vts && view.data.vts.status === 'connected';
      toast(connected ? '内置模拟输入已开启' : '内置模拟输入已开启，VTS 尚未连接，仅本机预览', connected ? 'ok' : '');
    } else {
      toast('已停止内置模拟输入', 'ok');
    }
  }

  async function onResetAuth() {
    if (!view.data || view.actionPending) return;
    const ok = window.confirm('重置后，VTube Studio 会再次弹出插件授权窗口。\n\n继续重置授权吗？');
    if (!ok) return;
    const response = await postAction('/api/auth/reset', {});
    if (!response) return;
    const running = view.data.enabled;
    toast(running ? '已清除授权令牌，请留意 VTube Studio 的 Allow 弹窗' : '已清除授权令牌，下次开始转发时会重新询问', 'ok');
  }

  async function onSave(event) {
    event.preventDefault();
    if (view.saving || view.actionPending || view.offline || !view.data) return;
    if (!el.configForm.checkValidity()) {
      el.configForm.reportValidity();
      view.formMsg = { text: '请先修正输入项，再保存设置。', kind: 'error' };
      updateFormUI();
      return;
    }
    view.formDirty = true; // ensure polling cannot overwrite values during the request
    view.saving = true;
    view.formMsg = null;
    updateFormUI();
    updateControls(view.data);
    try {
      const response = await api('/api/config', 'PUT', readConfigForm());
      view.saving = false;
      view.formDirty = false;
      view.formMsg = { text: '设置已保存并生效。', kind: '' };
      view.epoch++;
      if (response && response.state) {
        applyState(response.state);
      } else {
        updateFormUI();
        await refresh();
      }
      toast('设置已保存并生效', 'ok');
    } catch (err) {
      view.saving = false;
      view.formDirty = true;
      view.formMsg = { text: errorText(err), kind: 'error' };
      updateFormUI();
      toast(errorText(err), 'error');
    } finally {
      if (view.data && !view.quitting) updateControls(view.data);
    }
  }

  async function onQuit() {
    if (view.actionPending || view.quitting) return;
    const ok = window.confirm('退出后正在转发的面捕会停止。\n\n确定退出 VTS Relay 吗？');
    if (!ok) return;
    view.actionPending = true;
    if (view.data) updateControls(view.data);
    try {
      await api('/api/quit', 'POST', {});
      view.actionPending = false;
      view.epoch++;
      view.quitting = true;
      view.offline = true;
      window.clearTimeout(view.pollTimer);
      while (el.toasts.firstElementChild) el.toasts.firstElementChild.remove();
      markOffline('程序正在退出', 'VTS Relay 正在退出，现在可以关闭这个页面了。');
    } catch (err) {
      view.actionPending = false;
      toast(errorText(err), 'error');
      if (view.data) updateControls(view.data);
    }
  }

  function onFormInput(event) {
    if (event.target === el.cfgSmoothing) setSmoothingDisplay();
    if (!view.formDirty) view.formDirty = true;
    view.formMsg = null;
    updateFormUI();
  }

  function bindEvents() {
    el.btnToggle.addEventListener('click', onToggle);
    el.btnSim.addEventListener('click', onSimulate);
    el.btnResetAuth.addEventListener('click', onResetAuth);
    el.btnQuit.addEventListener('click', onQuit);
    el.configForm.addEventListener('submit', onSave);
    el.configForm.addEventListener('input', onFormInput);
    document.addEventListener('visibilitychange', () => {
      if (!document.hidden && !view.quitting) {
        window.clearTimeout(view.pollTimer);
        refresh();
      }
    });
    window.addEventListener('resize', () => {
      if (view.data) renderCharts(view.data);
    });
  }

  buildParams();
  bindEvents();
  setSmoothingDisplay();
  updateFormUI();
  refresh();
})();
