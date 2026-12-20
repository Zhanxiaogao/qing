// ============================================================
// qing 旧前端轻量多语言引擎（Tier 0 全局常驻，不被 childlibs 裁剪）。
// - 注册表区块由 scripts/i18n/qi18n.py gen 自动生成，请勿手改；
// - 支持 ICU MessageFormat 子集（插值 / plural / select / #）；
// - 跨窗口实时同步：localStorage['qing.locale'] / ['qing.locale.effective']
//   配合 storage 事件与 focus/visibilitychange 复活重读，零重载原地更新。
// - DOM 刷新约定：
//   [data-i18n] -> textContent
//   [data-i18n-placeholder] -> placeholder
//   [data-i18n-tip] -> data-tip（走全局唯一 #rcTip，绝不写 title）
//   [data-i18n-aria-label] -> aria-label
// ============================================================
(function () {
  'use strict';

  var LOCALE_KEY = 'qing.locale';
  var EFFECTIVE_KEY = 'qing.locale.effective';
  /* <i18n-registry:begin> */
  var DEFAULT_LOCALE = "zh-CN";
  var SYSTEM_FALLBACK = "en";
  var SUPPORTED = ["zh-CN", "zh-TW", "en", "ja", "ko"];
  var BETA_LOCALES = [];
  var NATIVE_NAMES = {"zh-TW": "繁體中文", "zh-CN": "简体中文", "en-XA": "Pseudo (en-XA)", "en": "English", "ja": "日本語", "ko": "한국어"};
  var MATCH_RULES = [{"code": "zh-TW", "patterns": ["zh-tw", "zh-hk", "zh-mo", "zh-hant*"]}, {"code": "zh-CN", "patterns": ["zh", "zh-cn", "zh-sg", "zh-hans*", "zh-*"]}, {"code": "en-XA", "patterns": ["en-xa"]}, {"code": "en", "patterns": ["en", "en-*"]}, {"code": "ja", "patterns": ["ja", "ja-*"]}, {"code": "ko", "patterns": ["ko", "ko-*"]}];
  /* <i18n-registry:end> */

  var catalogs = Object.create(null);
  var loading = Object.create(null);
  var listeners = [];
  var currentMode = 'system';
  var currentLocale = DEFAULT_LOCALE;
  var lastAppliedMode = '';
  var lastAppliedLocale = '';
  var domAppliedOnce = false;
  var applySeq = 0;
  var prefetchedSupported = false;
  var initialized = false;
  var localeBC = null;
  var readyResolve = null;
  var readyPromise = new Promise(function (resolve) { readyResolve = resolve; });

  function matchPattern(s, pat) {
    if (pat.charAt(pat.length - 1) === '*') {
      return s.indexOf(pat.slice(0, -1)) === 0;
    }
    return s === pat;
  }

  function normalizeLocale(tag) {
    var s = String(tag || '').trim();
    if (!s) return '';
    s = s.split('.')[0].split('@')[0].toLowerCase().replace(/_/g, '-');
    for (var i = 0; i < MATCH_RULES.length; i++) {
      var rule = MATCH_RULES[i];
      for (var j = 0; j < rule.patterns.length; j++) {
        if (matchPattern(s, rule.patterns[j])) return rule.code;
      }
    }
    return '';
  }

  function normalizeMode(mode) {
    var s = String(mode || '').trim();
    if (!s || s.toLowerCase() === 'system') return 'system';
    return normalizeLocale(s) || 'system';
  }

  function resolveLocale(mode) {
    var norm = normalizeMode(mode);
    if (norm !== 'system') return norm;
    var nav = (typeof navigator !== 'undefined' && navigator.language) || '';
    return normalizeLocale(nav) || SYSTEM_FALLBACK;
  }

  function readLS(key) {
    try {
      return localStorage.getItem(key);
    } catch (_) {
      return null;
    }
  }

  function writeLS(key, val) {
    try {
      localStorage.setItem(key, val);
    } catch (_) {
      /* 存储不可用时静默 */
    }
  }

  function preloadCatalogSync(loc) {
    var target = normalizeLocale(loc) || DEFAULT_LOCALE;
    if (catalogs[target]) return true;
    if (typeof XMLHttpRequest !== 'function' || typeof location === 'undefined') return false;
    if (location.protocol !== 'http:' && location.protocol !== 'https:') return false;
    try {
      var xhr = new XMLHttpRequest();
      xhr.open('GET', '/web/i18n/' + encodeURIComponent(target) + '.json', false);
      xhr.send(null);
      if (xhr.status >= 200 && xhr.status < 300 && xhr.responseText) {
        var data = JSON.parse(xhr.responseText);
        if (data && typeof data === 'object') {
          catalogs[target] = data;
          return true;
        }
      }
    } catch (_) {
      /* 同步预加载失败时静默回退到异步 fetchCatalog */
    }
    return false;
  }

  function fetchCatalog(loc) {
    var target = normalizeLocale(loc) || DEFAULT_LOCALE;
    if (catalogs[target]) return Promise.resolve(catalogs[target]);
    if (loading[target]) return loading[target];
    var p = fetch('/web/i18n/' + encodeURIComponent(target) + '.json')
      .then(function (res) {
        if (!res.ok) throw new Error('HTTP ' + res.status);
        return res.json();
      })
      .then(function (data) {
        catalogs[target] = data && typeof data === 'object' ? data : {};
        delete loading[target];
        return catalogs[target];
      })
      .catch(function () {
        delete loading[target];
        return catalogs[target] || {};
      });
    loading[target] = p;
    return p;
  }

  function schedulePrefetchSupported() {
    if (prefetchedSupported) return;
    if (typeof location === 'undefined' || (location.protocol !== 'http:' && location.protocol !== 'https:')) return;
    var isSettings = (location.pathname || '').replace(/\/+$/, '') === '/settings' || !!document.getElementById('setLocale');
    if (!isSettings) return;
    prefetchedSupported = true;
    var queue = [];
    for (var i = 0; i < SUPPORTED.length; i++) {
      if (!catalogs[SUPPORTED[i]] && !loading[SUPPORTED[i]]) queue.push(SUPPORTED[i]);
    }
    if (!queue.length) return;
    var pump = function () {
      if (!queue.length) return;
      var next = queue.shift();
      fetchCatalog(next).then(function () {
        if (!queue.length) return;
        setTimeout(pump, 100);
      });
    };
    if (typeof requestIdleCallback === 'function') {
      requestIdleCallback(function () { pump(); }, { timeout: 1500 });
    } else {
      setTimeout(pump, 600);
    }
  }

  function skipWs(s, i) {
    while (i < s.length && (s.charAt(i) === ' ' || s.charAt(i) === '\t' || s.charAt(i) === '\r' || s.charAt(i) === '\n')) {
      i++;
    }
    return i;
  }

  function pluralCategory(loc, n) {
    var l = String(loc || '').toLowerCase();
    if (l.indexOf('zh') === 0 || l.indexOf('ja') === 0 || l.indexOf('ko') === 0) return 'other';
    if (typeof Intl !== 'undefined' && typeof Intl.PluralRules === 'function') {
      try {
        return new Intl.PluralRules(loc).select(n);
      } catch (_) {}
    }
    return n === 1 ? 'one' : 'other';
  }

  function renderIcuSeq(loc, s, startIdx, stopAtBrace, params, pluralNum) {
    var out = '';
    var i = startIdx;
    var n = s.length;
    while (i < n) {
      var ch = s.charAt(i);
      if (ch === '}') {
        if (stopAtBrace) return [out, i];
        out += ch;
        i++;
        continue;
      }
      if (ch === '#' && pluralNum !== null) {
        out += pluralNum;
        i++;
        continue;
      }
      if (ch === '{') {
        var r = renderIcuArg(loc, s, i + 1, params, pluralNum);
        out += r[0];
        i = r[1];
        continue;
      }
      out += ch;
      i++;
    }
    return [out, i];
  }

  function renderIcuArg(loc, s, startIdx, params, outerPlural) {
    var origStart = startIdx - 1;
    var n = s.length;
    var i = skipWs(s, startIdx);
    var nameStart = i;
    while (i < n && s.charAt(i) !== ',' && s.charAt(i) !== '}') i++;
    var name = s.slice(nameStart, i).trim();
    if (i >= n) return [s.slice(origStart), n];
    if (s.charAt(i) === '}') {
      if (params && Object.prototype.hasOwnProperty.call(params, name)) {
        return [String(params[name]), i + 1];
      }
      return ['{' + name + '}', i + 1];
    }

    i = skipWs(s, i + 1);
    var kindStart = i;
    while (i < n && s.charAt(i) !== ',' && s.charAt(i) !== '}') i++;
    var kind = s.slice(kindStart, i).trim();
    if (i >= n || s.charAt(i) !== ',' || (kind !== 'plural' && kind !== 'select')) {
      var end = s.indexOf('}', i);
      if (end < 0) return [s.slice(origStart), n];
      return [s.slice(origStart, end + 1), end + 1];
    }
    i++;

    var branches = Object.create(null);
    while (true) {
      i = skipWs(s, i);
      if (i >= n) return [s.slice(origStart), n];
      if (s.charAt(i) === '}') {
        i++;
        break;
      }
      var bkStart = i;
      while (i < n && s.charAt(i) !== '{' && s.charAt(i) !== '}' && s.charAt(i) !== ' ' && s.charAt(i) !== '\t' && s.charAt(i) !== '\r' && s.charAt(i) !== '\n') {
        i++;
      }
      var bkey = s.slice(bkStart, i).trim();
      i = skipWs(s, i);
      if (i >= n || s.charAt(i) !== '{') return [s.slice(origStart), n];
      var bStart = i + 1;
      var depth = 1;
      var j = bStart;
      while (j < n && depth > 0) {
        if (s.charAt(j) === '{') depth++;
        else if (s.charAt(j) === '}') depth--;
        if (depth > 0) j++;
      }
      if (depth !== 0) return [s.slice(origStart), n];
      branches[bkey] = s.slice(bStart, j);
      i = j + 1;
    }

    var hasVal = params && Object.prototype.hasOwnProperty.call(params, name);
    if (!hasVal) {
      return [renderIcuSeq(loc, branches.other || '', 0, false, params, outerPlural)[0], i];
    }

    var rawVal = params[name];
    if (kind === 'select') {
      var sk = String(rawVal);
      var sbr = Object.prototype.hasOwnProperty.call(branches, sk) ? branches[sk] : (branches.other || '');
      return [renderIcuSeq(loc, sbr, 0, false, params, outerPlural)[0], i];
    }

    var num = Number(rawVal);
    if (!isFinite(num)) {
      return [renderIcuSeq(loc, branches.other || '', 0, false, params, outerPlural)[0], i];
    }
    var chosen;
    if (Math.floor(num) === num) {
      var ek = '=' + num;
      if (Object.prototype.hasOwnProperty.call(branches, ek)) chosen = branches[ek];
    }
    if (chosen === undefined) {
      var cat = pluralCategory(loc, num);
      chosen = Object.prototype.hasOwnProperty.call(branches, cat) ? branches[cat] : (branches.other || '');
    }
    return [renderIcuSeq(loc, chosen, 0, false, params, String(num))[0], i];
  }

  function formatICU(loc, msg, params) {
    var s = String(msg);
    if (s.indexOf('{') < 0) return s;
    return renderIcuSeq(loc, s, 0, false, params, null)[0];
  }

  function t(key, params) {
    var cur = catalogs[currentLocale];
    var base = catalogs[DEFAULT_LOCALE];
    var msg = (cur && cur[key]) || (base && base[key]) || key;
    return formatICU(currentLocale, msg, params);
  }

  function applyDom(root) {
    var scope = root || document;
    if (!scope || !scope.querySelectorAll) return;

    var nodes = scope.querySelectorAll('[data-i18n]');
    for (var i = 0; i < nodes.length; i++) {
      var k = nodes[i].getAttribute('data-i18n');
      if (k) nodes[i].textContent = t(k);
    }
    var phs = scope.querySelectorAll('[data-i18n-placeholder]');
    for (var j = 0; j < phs.length; j++) {
      var pk = phs[j].getAttribute('data-i18n-placeholder');
      if (pk) phs[j].setAttribute('placeholder', t(pk));
    }
    var tips = scope.querySelectorAll('[data-i18n-tip]');
    for (var m = 0; m < tips.length; m++) {
      var tk = tips[m].getAttribute('data-i18n-tip');
      if (tk) tips[m].setAttribute('data-tip', t(tk));
    }
    var arias = scope.querySelectorAll('[data-i18n-aria-label]');
    for (var n = 0; n < arias.length; n++) {
      var ak = arias[n].getAttribute('data-i18n-aria-label');
      if (ak) arias[n].setAttribute('aria-label', t(ak));
    }
    var htmls = scope.querySelectorAll('[data-i18n-html]');
    for (var h = 0; h < htmls.length; h++) {
      var hk = htmls[h].getAttribute('data-i18n-html');
      if (hk) htmls[h].innerHTML = t(hk);
    }
    var titles = scope.querySelectorAll('[data-i18n-title]');
    for (var ti = 0; ti < titles.length; ti++) {
      var ttk = titles[ti].getAttribute('data-i18n-title');
      if (ttk) {
        var ttv = t(ttk);
        if (titles[ti].hasAttribute('data-tip') && !titles[ti].hasAttribute('title')) {
          titles[ti].setAttribute('data-tip', ttv);
        } else {
          titles[ti].setAttribute('title', ttv);
        }
      }
    }
    var paneTitles = scope.querySelectorAll('[data-i18n-setpane-title]');
    for (var pt = 0; pt < paneTitles.length; pt++) {
      var ptk = paneTitles[pt].getAttribute('data-i18n-setpane-title');
      if (ptk) paneTitles[pt].setAttribute('data-setpane-title', t(ptk));
    }
    var setGrps = scope.querySelectorAll('[data-i18n-setgroup]');
    for (var sg = 0; sg < setGrps.length; sg++) {
      var sgk = setGrps[sg].getAttribute('data-i18n-setgroup');
      if (sgk) setGrps[sg].setAttribute('data-setgroup', t(sgk));
    }
    var npTitles = scope.querySelectorAll('[data-i18n-np-title]');
    for (var np = 0; np < npTitles.length; np++) {
      var npk = npTitles[np].getAttribute('data-i18n-np-title');
      if (npk) npTitles[np].setAttribute('data-np-title', t(npk));
    }
    if (typeof window.qsSyncEl === 'function') {
      var sels = scope.querySelectorAll('select[data-qsel]');
      for (var s = 0; s < sels.length; s++) {
        try { window.qsSyncEl(sels[s]); } catch (_) {}
      }
    }
    if (document.documentElement) {
      document.documentElement.lang = currentLocale;
    }
  }

  function setTip(el, key, params) {
    if (!el || !key) return;
    if (!params) el.setAttribute('data-i18n-tip', key);
    else el.removeAttribute('data-i18n-tip');
    el.setAttribute('data-tip', t(key, params));
  }

  function fmtNumber(val, opts) {
    var num = Number(val);
    if (!isFinite(num)) return String(val);
    if (typeof Intl !== 'undefined' && typeof Intl.NumberFormat === 'function') {
      try { return new Intl.NumberFormat(currentLocale, opts).format(num); } catch (_) {}
    }
    return String(num);
  }

  function fmtDate(val, opts) {
    var ts = typeof val === 'number' ? val : (val instanceof Date ? val.getTime() : Date.parse(String(val)));
    if (!isFinite(ts)) return String(val);
    if (typeof Intl !== 'undefined' && typeof Intl.DateTimeFormat === 'function') {
      try { return new Intl.DateTimeFormat(currentLocale, opts).format(ts); } catch (_) {}
    }
    return String(val);
  }

  function isBetaLocale(code) {
    for (var i = 0; i < BETA_LOCALES.length; i++) {
      if (BETA_LOCALES[i] === code) return true;
    }
    return false;
  }

  function syncSelectControl() {
    var sel = document.getElementById('setLocale');
    if (!sel) return;
    var items = [{ value: 'system', text: t('locale.system') }];
    for (var i = 0; i < SUPPORTED.length; i++) {
      var code = SUPPORTED[i];
      var label = NATIVE_NAMES[code] || code;
      if (isBetaLocale(code)) label += ' (Beta)';
      items.push({ value: code, text: label });
    }
    var prevVal = currentMode;
    var same = sel.options.length === items.length;
    if (same) {
      for (var k = 0; k < items.length; k++) {
        if (sel.options[k].value !== items[k].value || sel.options[k].textContent !== items[k].text) {
          same = false;
          break;
        }
      }
    }
    if (!same) {
      var frag = document.createDocumentFragment();
      for (var j = 0; j < items.length; j++) {
        var opt = document.createElement('option');
        opt.value = items[j].value;
        opt.textContent = items[j].text;
        frag.appendChild(opt);
      }
      sel.innerHTML = '';
      sel.appendChild(frag);
    }
    if (sel.value !== prevVal) {
      sel.value = prevVal;
    } else if (!same && typeof window.qsSyncEl === 'function') {
      try {
        window.qsSyncEl(sel);
      } catch (_) {}
    }
    if (!sel.dataset.qi18nBound) {
      sel.dataset.qi18nBound = '1';
      sel.addEventListener('change', function () {
        setMode(sel.value);
      });
    }
  }

  function isLangMotionReduced() {
    var b = document.body;
    if (b && b.classList && b.classList.contains('motion-reduced')) return true;
    try {
      if (b && b.dataset && b.dataset.motion === 'system' && window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
        return true;
      }
    } catch (_) {}
    return false;
  }

  function cancelLangHeightAnim(el) {
    if (!el || !el._qlangH) return;
    clearTimeout(el._qlangH.t);
    if (el._qlangH.onEnd) el.removeEventListener('transitionend', el._qlangH.onEnd);
    el._qlangH = null;
    el.classList.remove('qlang-height-anim');
    el.style.height = '';
  }

  function captureLangSwitchLayout() {
    var setContent = document.getElementById('setContent');
    if (!setContent || !setContent.offsetHeight) return null;
    var activePane = setContent.querySelector('.set-pane:not([hidden])');
    if (!activePane) return null;
    var anchor = null;
    var ae = document.activeElement;
    if (ae && setContent.contains(ae) && ae.closest) {
      anchor = ae.closest('.set-item');
    }
    if (!anchor) {
      var locBtn = document.getElementById('setLocale-qsel') || document.getElementById('setLocale');
      if (locBtn && activePane.contains(locBtn) && locBtn.closest) {
        anchor = locBtn.closest('.set-item');
      }
    }
    var items = Array.prototype.slice.call(activePane.querySelectorAll('.set-item'));
    var contentRect = setContent.getBoundingClientRect();
    var beforeItems = [];
    for (var i = 0; i < items.length; i++) {
      var it = items[i];
      if (it.hidden || it.offsetHeight <= 0) continue;
      cancelLangHeightAnim(it);
      var r = it.getBoundingClientRect();
      if (!anchor && r.bottom > contentRect.top + 4 && r.top < contentRect.bottom) {
        anchor = it;
      }
      beforeItems.push({ el: it, h: r.height, top: r.top });
    }
    var anchorBeforeTop = anchor ? anchor.getBoundingClientRect().top : 0;
    return {
      setContent: setContent,
      anchor: anchor,
      anchorBeforeTop: anchorBeforeTop,
      beforeItems: beforeItems,
    };
  }

  function settleLangSwitchLayout(snap) {
    if (!snap || !snap.setContent || !snap.setContent.isConnected) return;
    if (snap.anchor && snap.anchor.isConnected) {
      var afterTop = snap.anchor.getBoundingClientRect().top;
      var delta = afterTop - snap.anchorBeforeTop;
      if (Math.abs(delta) >= 0.5) {
        snap.setContent.scrollTop += delta;
      }
    }
  }

  function animateLangHeightChanges(snap) {
    if (!snap || !snap.beforeItems || !snap.beforeItems.length || isLangMotionReduced()) return;
    var anchorTop = snap.anchor ? snap.anchorBeforeTop : -Infinity;
    var changed = [];
    for (var i = 0; i < snap.beforeItems.length; i++) {
      var rec = snap.beforeItems[i];
      if (!rec.el || !rec.el.isConnected || rec.el.hidden) continue;
      // 仅对锚点自身及其下方条目做高度过渡，确保锚点上方已由 scrollTop 补偿后不再反向牵动当前操作行。
      if (rec.top < anchorTop - 1) continue;
      var newH = rec.el.getBoundingClientRect().height;
      if (Math.abs(newH - rec.h) >= 4) {
        changed.push({ el: rec.el, from: rec.h, to: newH });
      }
    }
    if (!changed.length) return;
    for (var j = 0; j < changed.length; j++) {
      changed[j].el.style.height = changed[j].from + 'px';
      changed[j].el.classList.add('qlang-height-anim');
    }
    void snap.setContent.offsetHeight;
    for (var k = 0; k < changed.length; k++) {
      (function (item) {
        var done = function (ev) {
          if (ev && ev.propertyName && ev.propertyName !== 'height') return;
          cancelLangHeightAnim(item.el);
        };
        var t = setTimeout(done, 320);
        item.el._qlangH = { t: t, onEnd: done };
        item.el.addEventListener('transitionend', done);
        item.el.style.height = item.to + 'px';
      })(changed[k]);
    }
  }

  function notify() {
    var isSwitch = domAppliedOnce;
    domAppliedOnce = true;
    lastAppliedMode = currentMode;
    lastAppliedLocale = currentLocale;
    var rootEl = document.documentElement;
    var snap = isSwitch ? captureLangSwitchLayout() : null;
    if (isSwitch) {
      window.__qingLangSwitching = true;
      if (rootEl && rootEl.classList) rootEl.classList.add('lang-switching');
    }
    try {
      applyDom(document);
      if (window.QPLAT && typeof QPLAT.localizeStaticShortcuts === 'function') {
        QPLAT.localizeStaticShortcuts(document, { refreshRaw: true });
      }
      if (window.QSC && typeof QSC.syncHints === 'function') {
        QSC.syncHints();
      }
      syncSelectControl();
      for (var i = 0; i < listeners.length; i++) {
        try {
          listeners[i](currentLocale, currentMode);
        } catch (_) {}
      }
      if (snap) settleLangSwitchLayout(snap);
    } finally {
      if (isSwitch) {
        if (rootEl) {
          void rootEl.offsetHeight;
          if (rootEl.classList) rootEl.classList.remove('lang-switching');
        }
        window.__qingLangSwitching = false;
      }
    }
    if (snap) animateLangHeightChanges(snap);
  }

  function applyResolved(mode, effective, persistLocal) {
    var normMode = normalizeMode(mode);
    var normEff = normalizeLocale(effective) || resolveLocale(normMode);
    var unchanged = domAppliedOnce && normMode === lastAppliedMode && normEff === lastAppliedLocale && !!catalogs[normEff] && !!catalogs[DEFAULT_LOCALE];
    currentMode = normMode;
    currentLocale = normEff;
    if (persistLocal) {
      writeLS(LOCALE_KEY, normMode);
      writeLS(EFFECTIVE_KEY, normEff);
      if (localeBC && !unchanged) {
        try { localeBC.postMessage({ mode: normMode, locale: normEff }); } catch (_) {}
      }
    }
    if (unchanged) {
      syncSelectControl();
      return Promise.resolve(normEff);
    }
    var seq = ++applySeq;
    var tasks = [];
    if (!catalogs[DEFAULT_LOCALE]) tasks.push(fetchCatalog(DEFAULT_LOCALE));
    if (normEff !== DEFAULT_LOCALE && !catalogs[normEff]) tasks.push(fetchCatalog(normEff));
    if (!tasks.length) {
      notify();
      return Promise.resolve(normEff);
    }
    return Promise.all(tasks).then(function () {
      if (seq !== applySeq) return currentLocale;
      notify();
      return normEff;
    });
  }

  function setMode(mode) {
    var normMode = normalizeMode(mode);
    var fallbackEff = resolveLocale(normMode);
    // 并发预拉目标语种词典，不再串行阻塞等待 POST /api/locale 写盘与原生壳标题同步完成。
    var preloadTasks = [];
    if (!catalogs[DEFAULT_LOCALE]) preloadTasks.push(fetchCatalog(DEFAULT_LOCALE));
    if (fallbackEff !== DEFAULT_LOCALE && !catalogs[fallbackEff]) preloadTasks.push(fetchCatalog(fallbackEff));
    var optimistic = (normMode !== 'system')
      ? Promise.all(preloadTasks).then(function () {
          return applyResolved(normMode, fallbackEff, true);
        })
      : null;
    var req = fetch('/api/locale', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ mode: normMode }),
    })
      .then(function (res) {
        return res.json().catch(function () { return {}; });
      })
      .then(function (data) {
        var eff = (data && data.locale) || fallbackEff;
        return applyResolved(normMode, eff, true);
      })
      .catch(function () {
        return applyResolved(normMode, fallbackEff, true);
      });
    return optimistic ? optimistic.then(function () { return req; }) : req;
  }

  function syncFromServer() {
    return fetch('/api/locale', { cache: 'no-store' })
      .then(function (res) {
        if (!res.ok) throw new Error('HTTP ' + res.status);
        return res.json();
      })
      .then(function (data) {
        if (!data || !data.mode) return currentLocale;
        return applyResolved(data.mode, data.locale, true);
      })
      .catch(function () {
        return currentLocale;
      });
  }

  function onChange(fn) {
    if (typeof fn !== 'function') return function () {};
    listeners.push(fn);
    return function () {
      var idx = listeners.indexOf(fn);
      if (idx >= 0) listeners.splice(idx, 1);
    };
  }

  function bindCrossWindow() {
    try {
      if (typeof BroadcastChannel === 'function') {
        localeBC = new BroadcastChannel('qing.locale.sync');
        localeBC.onmessage = function (ev) {
          var d = ev && ev.data;
          if (!d || typeof d !== 'object') return;
          var m = normalizeMode(d.mode || 'system');
          var eff = normalizeLocale(d.locale) || resolveLocale(m);
          if (m !== currentMode || eff !== currentLocale) {
            applyResolved(m, eff, false);
          }
        };
      }
    } catch (_) {
      localeBC = null;
    }
    window.addEventListener('storage', function (e) {
      if (!e || (e.key !== LOCALE_KEY && e.key !== EFFECTIVE_KEY)) return;
      var m = normalizeMode(readLS(LOCALE_KEY) || 'system');
      var eff = normalizeLocale(readLS(EFFECTIVE_KEY)) || resolveLocale(m);
      if (m !== currentMode || eff !== currentLocale) {
        applyResolved(m, eff, false);
      }
    });
    var revive = function () {
      if (document.visibilityState !== 'visible') return;
      var m = normalizeMode(readLS(LOCALE_KEY) || 'system');
      var eff = normalizeLocale(readLS(EFFECTIVE_KEY)) || resolveLocale(m);
      if (m !== currentMode || eff !== currentLocale) {
        applyResolved(m, eff, false);
      }
    };
    window.addEventListener('focus', revive);
    document.addEventListener('visibilitychange', revive);
  }

  function init() {
    if (initialized) return;
    initialized = true;
    var savedMode = normalizeMode(readLS(LOCALE_KEY) || 'system');
    var savedEff = normalizeLocale(readLS(EFFECTIVE_KEY)) || resolveLocale(savedMode);
    currentMode = savedMode;
    currentLocale = savedEff;
    preloadCatalogSync(savedEff);
    if (savedEff !== DEFAULT_LOCALE) preloadCatalogSync(DEFAULT_LOCALE);
    bindCrossWindow();
    applyResolved(savedMode, savedEff, false).then(function () {
      return syncFromServer();
    }).then(function () {
      if (readyResolve) { readyResolve(currentLocale); readyResolve = null; }
      schedulePrefetchSupported();
    });
    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', function () {
        applyDom(document);
        syncSelectControl();
      });
    } else {
      syncSelectControl();
    }
  }

  window.QI18N = {
    SUPPORTED: SUPPORTED.slice(),
    NATIVE_NAMES: NATIVE_NAMES,
    t: t,
    formatICU: formatICU,
    applyDom: applyDom,
    setTip: setTip,
    fmtNumber: fmtNumber,
    fmtDate: fmtDate,
    setMode: setMode,
    getMode: function () { return currentMode; },
    getLocale: function () { return currentLocale; },
    onChange: onChange,
    normalizeLocale: normalizeLocale,
    syncFromServer: syncFromServer,
    syncSelectControl: syncSelectControl,
    ready: readyPromise,
  };
  window.t = t;

  init();
})();
