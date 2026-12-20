(function(){
'use strict';
const _QR = window._QRest;
const {
  restState, app, esc, toast, q, closeRestMenu, showRestMenu,
  scheduleSaveWorkspace, buildUrlFromSpec, activeTab, syncRestRespIndicator,
  onLayoutChange, cancelApiTab
} = _QR;
let _respMoreSubhoverBound = false;
let _respMoreOpenSubFn = null;
// ---------- 响应面板渲染（一体化顶栏 / 查找 / 智能下载 / 阶梯瀑布图） ----------
function fmtMs(v){
  if(v == null || isNaN(v)) return '0 ms';
  return v >= 1000 ? (v / 1000).toFixed(2) + ' s' : Math.round(v) + ' ms';
}
function fmtBytes(b){
  if(!b || b <= 0) return '0 B';
  if(b < 1024) return b + ' B';
  if(b < 1024 * 1024) return (b / 1024).toFixed(1) + ' KB';
  return (b / 1024 / 1024).toFixed(2) + ' MB';
}

function guessRespFilename(tab, res){
  let ext = '.txt';
  const m = String(res.mime || '').toLowerCase();
  if(m.includes('svg')) ext = '.svg';
  else if(m.includes('json')) ext = '.json';
  else if(m.includes('xml')) ext = '.xml';
  else if(m.includes('html')) ext = '.html';
  else if(m.includes('markdown')) ext = '.md';
  else if(m.includes('png')) ext = '.png';
  else if(m.includes('jpeg') || m.includes('jpg')) ext = '.jpg';
  else if(m.includes('gif')) ext = '.gif';
  else if(m.includes('webp')) ext = '.webp';
  else if(m.includes('avif')) ext = '.avif';
  else if(m.includes('pdf')) ext = '.pdf';
  else if(m.includes('woff2')) ext = '.woff2';
  else if(m.includes('woff')) ext = '.woff';
  else if(m.includes('ttf')) ext = '.ttf';
  else if(m.includes('otf')) ext = '.otf';
  else if(m.includes('mp4')) ext = '.mp4';
  else if(m.includes('webm')) ext = '.webm';
  else if(m.includes('mpeg') || m.includes('mp3')) ext = '.mp3';
  else if(res.isBinary) ext = '.bin';

  let base = 'response';
  try{
    const u = new URL((res.reqSent && res.reqSent.url) || (tab.api && tab.api.url.base) || '');
    const seg = u.pathname.split('/').filter(Boolean).pop();
    if(seg) base = seg.replace(/\.[^.]+$/, '');
  }catch(_){}
  return base + ext;
}

function getResRawBytes(res){
  const QD = window.QDetail;
  if(res && res.bodyBase64){
    if(QD && typeof QD.base64ToBytes === 'function') return QD.base64ToBytes(res.bodyBase64);
    if(typeof bytesFromBase64 === 'function') return bytesFromBase64(res.bodyBase64);
  }
  const txt = (res && res.body) || '';
  if(QD && typeof QD.toByteArray === 'function') return QD.toByteArray(txt);
  try{ return new TextEncoder().encode(txt); }
  catch(_){ return new Uint8Array(0); }
}

function downloadRespData(tab, res){
  if(!app().qingDownload) return;
  const fname = guessRespFilename(tab, res);
  if(res.bodyBase64){
    const bytes = getResRawBytes(res);
    app().qingDownload(fname, new Blob([bytes], { type: res.mime || 'application/octet-stream' }));
  } else {
    app().qingDownload(fname, new Blob([res.body || ''], { type: (res.mime || 'text/plain') + ';charset=utf-8' }));
  }
}

const RESP_VIEW_ICONS = {
  find: qSvg('ui_search'),
  wrap: qSvg('ic_action_word_wrap'),
  copy: qSvg('ic_action_copy'),
  down: qSvg('ic_action_download'),
  prev: qSvg('ui_arrow_up'),
  next: qSvg('ui_arrow_down'),
  close: qSvg('ic_close'),
};

const RESP_TAB_SPECS = [
  { id: 'headers', label: '响应头', fixed: true },
  { id: 'body', label: '响应体', fixed: true },
  { id: 'cookies', label: 'Cookie', content: true },
  { id: 'trailers', label: '尾部', content: true },
  { id: 'raw', label: '原始', fixed: false },
  { id: 'metrics', label: '性能', fixed: false },
  { id: 'redirects', label: '重定向', content: true },
  { id: 'sse', label: 'SSE', content: true },
  { id: 'console', label: '控制台', content: true },
];

function saveRespPrefs(){
  try{
    localStorage.setItem('qing.rest.respViewPrefs', JSON.stringify(restState.respViewPrefs || {}));
    localStorage.setItem('qing.rest.respWrap.v2', restState.respWrapDefault ? '1' : '0');
    localStorage.setItem('qing.rest.respTabHidden', JSON.stringify(Array.from(restState.respTabHidden || [])));
    localStorage.setItem('qing.rest.respBadges', JSON.stringify(Array.from(restState.respBadgeHidden || [])));
  }catch(_){}
}

function getRespTabCount(res, id){
  if(id === 'headers') return (res.headers || []).length;
  if(id === 'cookies') return (res.headers || []).filter(h => /^set-cookie$/i.test(h[0])).length;
  if(id === 'trailers') return (res.trailers || []).length;
  if(id === 'redirects') return (res.redirects || []).length;
  if(id === 'sse') return (res.sseEvents || []).length;
  if(id === 'console') return (res.logs || []).length + (res.extractedVars ? Object.keys(res.extractedVars).length : 0);
  return 0;
}

function respTabHasContent(res, id){
  if(id === 'headers' || id === 'body' || id === 'raw' || id === 'metrics') return true;
  if(id === 'sse') return !!res.isSSE || (res.sseEvents || []).length > 0;
  return getRespTabCount(res, id) > 0;
}

function isRespTabVisible(res, spec){
  if(spec.fixed) return true;
  if(spec.content && !respTabHasContent(res, spec.id)) return false;
  return !restState.respTabHidden.has(spec.id);
}

function buildSyntheticFlow(tab, res){
  const rs = res.reqSent || {};
  const rawCt = (typeof headerVal === 'function' ? headerVal(res.headers || [], 'content-type') : '') || res.mime || '';
  const url = rs.url || (tab.api && buildUrlFromSpec(tab.api.url, tab.api.settings && tab.api.settings.omitEqualSign)) || '';
  let path = '';
  try{ path = new URL(url).pathname || ''; }catch(_){}
  return {
    id: res.id || tab.key,
    method: rs.method || (tab.api && tab.api.method) || 'GET',
    url,
    path,
    protocol: res.protocol || 'HTTP/1.1',
    status: res.statusCode || 0,
    statusCode: res.statusCode || 0,
    statusText: (res.statusText || '').replace(/^\d+\s*/, ''),
    reqHeaders: rs.headers || [],
    reqBody: rs.body || '',
    reqBodyBase64: rs.bodyBase64 || '',
    respHeaders: res.headers || [],
    respTrailers: res.trailers || [],
    respContentType: rawCt,
    respBody: res.body || '',
    respBodyBase64: res.bodyBase64 || '',
    respBodySize: res.size || 0,
    respSize: res.size || 0,
    sseEvents: res.sseEvents || [],
  };
}

function isBitmapPayload(res, f){
  if(typeof hasRespImage === 'function' && hasRespImage(f)) return true;
  const mt = String((res && res.mime) || f.respContentType || '').toLowerCase();
  if(mt.includes('svg')) return false;
  if(mt.startsWith('image/') && !!(res && (res.bodyBase64 || res.body))) return true;
  if(res && res.bodyBase64){
    const b = getResRawBytes(res);
    if(b.length >= 4){
      if(b[0] === 0x89 && b[1] === 0x50 && b[2] === 0x4e && b[3] === 0x47) return true; // PNG
      if(b[0] === 0xff && b[1] === 0xd8 && b[2] === 0xff) return true; // JPEG
      if(b[0] === 0x47 && b[1] === 0x49 && b[2] === 0x46 && b[3] === 0x38) return true; // GIF
      if(b[0] === 0x42 && b[1] === 0x4d) return true; // BMP
      if(b.length >= 12 && b[0] === 0x52 && b[1] === 0x49 && b[2] === 0x46 && b[3] === 0x46 &&
         b[8] === 0x57 && b[9] === 0x45 && b[10] === 0x42 && b[11] === 0x50) return true; // WebP
    }
  }
  return false;
}

function detectRespBodyPlan(tab, res, f){
  const QD = window.QDetail;
  const ct = String(f.respContentType || '').toLowerCase();
  const cs = typeof kvCharset === 'function' ? kvCharset(ct) : '';
  const body = f.respBody || '';
  const pvKind = (QD && QD.detectPreviewKind) ? QD.detectPreviewKind('resp', f) : '';
  const rawBytes = getResRawBytes(res);
  const hasCodec = typeof bodyCodecOf === 'function' && bodyCodecOf(ct, body, rawBytes);

  if(pvKind === 'svg'){
    const vs = ['raw', 'hex', 'preview'];
    return { views: hasCodec ? ['decoded'].concat(vs) : vs, spec: null, pvKind, rawBytes };
  }
  if(isBitmapPayload(res, f)){
    return { views: ['image', 'hex'], spec: null, pvKind: '', rawBytes };
  }
  const parts = (/multipart\/form-data/i.test(ct) && typeof multipartPartsOf === 'function')
    ? multipartPartsOf(f.respHeaders, body, f.respBodyBase64) : [];
  if(parts.length){
    return {
      views: ['multiparts', 'raw', 'hex'],
      spec: { kind: 'multipart', title: '表单字段', rows: typeof multipartRowsFrom === 'function' ? multipartRowsFrom(parts) : [] },
      pvKind: '', rawBytes,
    };
  }
  const pairs = (/x-www-form-urlencoded/i.test(ct) && typeof parseFormCharset === 'function')
    ? parseFormCharset(body, cs) : [];
  if(pairs.length){
    return {
      views: ['urlencode', 'raw', 'hex'],
      spec: { kind: 'form', title: '表单参数', rows: typeof kvPairsRows === 'function' ? kvPairsRows(pairs) : [] },
      pvKind: '', rawBytes,
    };
  }
  if((!ct || /^text\/plain/i.test(ct)) && typeof looksLikeForm === 'function' && looksLikeForm(body)){
    return {
      views: ['urlencode', 'raw', 'hex'],
      spec: { kind: 'form', title: '疑似表单', guessed: true, rows: typeof kvPairsRows === 'function' ? kvPairsRows(parseFormCharset(body, cs)) : [] },
      pvKind: '', rawBytes,
    };
  }

  let isJsonBody = false;
  if(!res.isBinary){
    if(typeof bodySniffHead === 'function' && /^[[{]/.test(bodySniffHead(body))){
      try{ JSON.parse(body); isJsonBody = true; }catch(_){ isJsonBody = /json/i.test(ct); }
    } else if(/json/i.test(ct) && body.trim()){
      try{ JSON.parse(body); isJsonBody = true; }catch(_){}
    }
  }

  let views;
  if(isJsonBody) views = ['json', 'tree', 'raw', 'hex'];
  else if(pvKind === 'pdf' || pvKind === 'audio' || pvKind === 'video' || pvKind === 'font') views = ['hex', 'preview'];
  else if(pvKind === 'html' || pvKind === 'markdown' || pvKind === 'xml') views = ['raw', 'hex', 'preview'];
  else if(res.isBinary) views = ['hex', 'raw'];
  else views = ['raw', 'hex'];

  if(hasCodec) views = ['decoded'].concat(views);
  return { views, spec: null, pvKind, rawBytes };
}

function respViewCategory(tabName, views){
  if(tabName === 'raw') return 'raw';
  if(!views || !views.length) return 'text';
  if(views.includes('decoded')) return 'decoded';
  if(views.includes('image')) return 'image';
  if(views.includes('multiparts') || views.includes('urlencode')) return 'form';
  if(views.includes('json') || views.includes('tree')) return 'json';
  if(views.includes('preview')){
    return (views.includes('raw') || views.includes('text')) ? 'previewText' : 'previewMedia';
  }
  if(views[0] === 'hex') return 'binary';
  return 'text';
}

function resolveRespViewKey(tab, tabName, views){
  if(!views || !views.length) return '';
  const cat = respViewCategory(tabName, views);
  const pref = restState.respViewPrefs[cat];
  if(pref && views.includes(pref)) return pref;
  if(cat === 'previewMedia' && views.includes('preview')) return 'preview';
  return views[0];
}

function isTabRespWrapped(tab){
  if(tab && Object.prototype.hasOwnProperty.call(restState.respWrap, tab.key)){
    return !!restState.respWrap[tab.key];
  }
  return !!restState.respWrapDefault;
}

function toggleRespMax(tab){
  const split = document.querySelector('#restStage .rest-split');
  const respPane = split ? split.querySelector('.rest-resp-pane') : null;
  const reduced = !!(window.QMOTION && QMOTION.isReduced && QMOTION.isReduced());
  const r0 = (respPane && !reduced) ? respPane.getBoundingClientRect() : null;
  if(respPane){
    if(respPane._maxAnimT){ clearTimeout(respPane._maxAnimT); respPane._maxAnimT = 0; }
    if(respPane._maxAnimEnd){ respPane.removeEventListener('transitionend', respPane._maxAnimEnd); respPane._maxAnimEnd = null; }
    respPane.style.transition = 'none';
    respPane.style.transform = '';
    respPane.style.transformOrigin = '';
  }
  restState.respMax = !restState.respMax;
  if(split) split.classList.toggle('resp-max', restState.respMax);
  if(respPane && r0 && r0.width > 0 && r0.height > 0 && !reduced){
    const r1 = respPane.getBoundingClientRect();
    if(r1.width > 0 && r1.height > 0){
      const dx = r0.left - r1.left;
      const dy = r0.top - r1.top;
      const sx = r0.width / r1.width;
      const sy = r0.height / r1.height;
      const ms = (window.QMOTION && QMOTION.dur) ? QMOTION.dur('--m-base', 220) : 220;
      respPane.style.transition = 'none';
      respPane.style.transformOrigin = '0 0';
      respPane.style.transform = `translate3d(${dx}px, ${dy}px, 0) scale(${sx}, ${sy})`;
      void respPane.offsetWidth;
      respPane.style.transition = `transform ${ms}ms var(--ease-move)`;
      respPane.style.transform = 'none';
      const cleanup = () => {
        if(respPane._maxAnimT){ clearTimeout(respPane._maxAnimT); respPane._maxAnimT = 0; }
        if(respPane._maxAnimEnd){ respPane.removeEventListener('transitionend', respPane._maxAnimEnd); respPane._maxAnimEnd = null; }
        respPane.style.transition = '';
        respPane.style.transformOrigin = '';
        respPane.style.transform = '';
      };
      const onEnd = (ev) => { if(ev && ev.target === respPane && ev.propertyName === 'transform') cleanup(); };
      respPane._maxAnimEnd = onEnd;
      respPane.addEventListener('transitionend', onEnd);
      respPane._maxAnimT = setTimeout(cleanup, ms + 70);
    }else{
      respPane.style.transition = '';
    }
  }else if(respPane){
    respPane.style.transition = '';
  }
}

function openRespMoreMenu(x, y, anchor, tab){
  let menu = q('restRespMoreMenu');
  let sub = q('restRespMoreSub');
  if(!menu){
    menu = document.createElement('div');
    menu.id = 'restRespMoreMenu';
    menu.className = 'colmenu';
    document.body.appendChild(menu);
  }
  if(!sub){
    sub = document.createElement('div');
    sub.id = 'restRespMoreSub';
    sub.className = 'colmenu sub';
    document.body.appendChild(sub);
  }

  const res = tab.lastResult || {};
  const isVert = app().state && app().state.layout === 'vertical';
  const mainItems = [
    { id: 'togglemax', label: restState.respMax ? '还原响应区' : '最大化响应区' },
    { id: 'layout', label: isVert ? '切换为上下分栏' : '切换为左右分栏' },
    { id: 'clear', label: '清空响应结果', disabled: !tab.lastResult, why: '当前没有响应结果' },
    { sep: true },
    { id: 'badges', label: '状态栏信息', sub: true },
    { id: 'tabs', label: '自定义选项卡', sub: true },
  ];

  const renderSubItems = (which) => {
    if(which === 'badges'){
      const badges = [
        ['proto', '协议版本'],
        ['status', '状态码'],
        ['time', '请求耗时'],
        ['size', '响应大小'],
      ];
      return badges.map(([id, lbl]) => {
        const checked = !restState.respBadgeHidden.has(id);
        return `<div class="item" data-rm-badge="${id}"><span class="tick">${checked ? '✓' : ''}</span><span>${lbl}</span></div>`;
      }).join('');
    }
    return RESP_TAB_SPECS.filter(sp => !sp.content || respTabHasContent(res, sp.id)).map(sp => {
      if(sp.fixed){
        return `<div class="item disabled" data-rm-tab="${sp.id}" data-why="固定显示，无法取消"><span class="tick">✓</span><span>${sp.label}</span></div>`;
      }
      const checked = !restState.respTabHidden.has(sp.id);
      return `<div class="item" data-rm-tab="${sp.id}"><span class="tick">${checked ? '✓' : ''}</span><span>${sp.label}</span></div>`;
    }).join('');
  };

  menu.innerHTML = mainItems.map(it => {
    if(it.sep) return '<div class="sep"></div>';
    return `<div class="item${it.disabled ? ' disabled' : ''}" data-rm-act="${it.id}"${it.why ? ` data-why="${esc(it.why)}"` : ''}>` +
      `<span>${esc(it.label)}</span>` +
      (it.sub ? `<span class="tail"><span class="chev">›</span></span>` : '') +
    `</div>`;
  }).join('');

  let activeSub = '';
  const openSubFor = (itemEl) => {
    const which = itemEl.dataset.rmAct;
    if(which !== 'badges' && which !== 'tabs') return;
    activeSub = which;
    sub.innerHTML = renderSubItems(which);
    sub.classList.add('show');
    const ir = itemEl.getBoundingClientRect();
    const sw = sub.offsetWidth || 180;
    const sh = sub.offsetHeight || 200;
    const left = (ir.right + sw + 8 <= window.innerWidth) ? (ir.right - 2) : Math.max(8, ir.left - sw + 2);
    const top = Math.max(8, Math.min(ir.top - 4, window.innerHeight - sh - 8));
    sub.style.left = left + 'px';
    sub.style.top = top + 'px';
  };

  _respMoreOpenSubFn = openSubFor;
  showRestMenu('restRespMoreMenu', menu, x, y, [anchor], [sub]);

  if(!_respMoreSubhoverBound && app().SUBHOVER && typeof app().SUBHOVER.reg === 'function'){
    _respMoreSubhoverBound = true;
    app().SUBHOVER.reg({
      root: 'restRespMoreMenu',
      sub: 'restRespMoreSub',
      sel: '[data-rm-act="badges"], [data-rm-act="tabs"]',
      open: (el) => { if(_respMoreOpenSubFn) _respMoreOpenSubFn(el); },
      close: () => {
        activeSub = '';
        const s = q('restRespMoreSub');
        if(s) s.classList.remove('show');
      },
    });
  }

  menu.onclick = (e) => {
    const it = e.target.closest('[data-rm-act]');
    if(!it) return;
    e.stopPropagation();
    if(it.classList.contains('disabled')){
      if(it.dataset.why) toast(it.dataset.why);
      return;
    }
    const act = it.dataset.rmAct;
    if(act === 'badges' || act === 'tabs'){
      if(app().SUBHOVER && app().SUBHOVER.press) app().SUBHOVER.press(it);
      else openSubFor(it);
      return;
    }
    closeRestMenu('restRespMoreMenu');
    if(act === 'togglemax'){
      toggleRespMax(tab);
    } else if(act === 'layout'){
      const btn = q('btnLayout');
      if(btn){ btn.click(); }
      else if(app().state){
        app().state.layout = app().state.layout === 'vertical' ? 'horizontal' : 'vertical';
        onLayoutChange(app().state.layout);
      }
    } else if(act === 'clear'){
      tab.lastResult = null;
      scheduleSaveWorkspace();
      renderRespPane(tab);
    }
  };

  sub.onclick = (e) => {
    e.stopPropagation();
    const el = e.target.closest('.item');
    if(!el) return;
    if(el.classList.contains('disabled')){
      if(el.dataset.why) toast(el.dataset.why);
      return;
    }
    const bId = el.getAttribute('data-rm-badge');
    if(bId){
      if(restState.respBadgeHidden.has(bId)) restState.respBadgeHidden.delete(bId);
      else restState.respBadgeHidden.add(bId);
      saveRespPrefs();
      sub.innerHTML = renderSubItems(activeSub || 'badges');
      renderRespPane(tab);
      return;
    }
    const tId = el.getAttribute('data-rm-tab');
    if(tId){
      if(restState.respTabHidden.has(tId)) restState.respTabHidden.delete(tId);
      else restState.respTabHidden.add(tId);
      saveRespPrefs();
      if(tab.responseTab === tId && restState.respTabHidden.has(tId)){
        tab.responseTab = 'body';
        scheduleSaveWorkspace();
      }
      sub.innerHTML = renderSubItems(activeSub || 'tabs');
      renderRespPane(tab);
    }
  };
}

function renderRespPane(tab){
  const pane = q('restRespPane');
  if(!pane) return;
  const QD = window.QDetail;
  if(QD && typeof QD.cleanupPreviewResources === 'function'){
    QD.cleanupPreviewResources('restResp');
    QD.cleanupPreviewResources('restImg');
  }
  if(restState.busyTabs.has(tab.key)){
    pane.innerHTML = `<div class="rest-empty"><div class="ro-spin"></div><div>正在发送请求…</div><button class="btn sm" id="restRespCancelBtn" type="button">取消请求</button></div>`;
    q('restRespCancelBtn').onclick = () => cancelApiTab(tab);
    return;
  }
  const res = tab.lastResult;
  if(!res){
    pane.innerHTML = `<div class="rest-empty">${window.QPLAT && QPLAT.formatShortcutText ? QPLAT.formatShortcutText('输入 URL 并点击「发送」或按 Ctrl+Enter 发起请求') : '输入 URL 并点击「发送」或按 Ctrl+Enter 发起请求'}</div>`;
    return;
  }
  if(res.error && !res.statusCode){
    pane.innerHTML = `<div class="rest-empty">
      <div class="rest-status-badge s0">${res.cancelled ? '已取消' : '请求失败'}</div>
      <div class="rest-err-msg">${esc(res.error)}</div>
      ${res.metrics && res.metrics.requestId ? `<button class="btn sm" id="restCopyErrId" type="button">复制 Request ID</button>` : ''}
    </div>`;
    if(q('restCopyErrId')) q('restCopyErrId').onclick = () => app().copyText(res.metrics.requestId, '已复制 Request ID');
    return;
  }

  const visibleTabs = RESP_TAB_SPECS.filter(sp => isRespTabVisible(res, sp));
  if(!visibleTabs.some(sp => sp.id === tab.responseTab)){
    tab.responseTab = 'body';
  }

  const sc = res.statusCode || 0;
  const sCls = 's' + Math.floor(sc / 100);
  const m = res.metrics || {};
  const protoShort = /2/i.test(res.protocol || '') ? 'h2' : (/3/i.test(res.protocol || '') ? 'h3' : 'h1.1');
  const timingTip = `DNS ${fmtMs(m.dnsMs)} · 连接 ${fmtMs(m.connectMs)} · TLS ${fmtMs(m.tlsMs)} · TTFB ${fmtMs(m.ttfbMs)} · 下载 ${fmtMs(m.downloadMs)}`;
  const bh = restState.respBadgeHidden;

  pane.innerHTML = `
    <div class="rest-resp-top">
      <div class="rest-tabs" id="restRespTabs">
        ${visibleTabs.map(sp => {
          const cnt = getRespTabCount(res, sp.id);
          const cntHtml = (sp.id === 'headers' || sp.id === 'cookies' || sp.id === 'trailers' || sp.id === 'redirects' || sp.id === 'sse' || sp.id === 'console')
            ? `<span class="cnt">(${cnt})</span>` : '';
          return `<div class="rest-tab${tab.responseTab === sp.id ? ' active' : ''}" data-stab="${sp.id}">${sp.label}${cntHtml}</div>`;
        }).join('')}
      </div>
      <div class="rest-resp-badges">
        ${bh.has('proto') ? '' : `<span class="rest-proto-badge" data-tip="${esc(res.protocol || 'HTTP/1.1')}">${esc(protoShort)}</span>`}
        ${bh.has('status') ? '' : `<span class="rest-status-badge ${sCls}">${esc(sc)} ${esc((res.statusText || '').replace(/^\d+\s*/, ''))}</span>`}
        ${res.cancelled ? `<span class="rest-status-badge s0" data-tip="${esc(res.error || '响应正文传输期间已取消，仅保留已接收部分')}">已取消</span>` : ''}
        ${res.truncated ? `<span class="rest-status-badge s3" data-tip="${esc(res.truncatedReason || '响应体超过 16 MiB 上限，已截断展示')}">已截断</span>` : ''}
        ${bh.has('time') ? '' : `<span class="rest-meta-num" data-tip="${esc(timingTip)}">${fmtMs(m.totalMs)}</span>`}
        ${bh.has('size') ? '' : `<span class="rest-meta-num">${fmtBytes(res.size)}${res.truncated ? '+' : ''}</span>`}
        <span class="det-more" id="restRespMore" tabindex="0" role="button" data-tip="更多设置">${qSvg('ic_action_more')}</span>
      </div>
    </div>
    <div class="rest-pane-body" id="restRespBody"></div>`;

  const tabsEl = q('restRespTabs');
  tabsEl.onclick = (e) => {
    const el = e.target.closest('[data-stab]');
    if(!el) return;
    tab.responseTab = el.dataset.stab;
    tabsEl.querySelectorAll('.rest-tab').forEach(x => x.classList.toggle('active', x === el));
    syncRestRespIndicator(true);
    renderRespSubPane(tab);
    scheduleSaveWorkspace();
  };
  tabsEl.oncontextmenu = (e) => {
    e.preventDefault();
    e.stopPropagation();
    openRespMoreMenu(e.clientX, e.clientY, tabsEl, tab);
  };
  const moreBtn = q('restRespMore');
  if(moreBtn){
    moreBtn.onclick = (e) => {
      e.stopPropagation();
      const r = moreBtn.getBoundingClientRect();
      openRespMoreMenu(r.right - 190, r.bottom + 4, moreBtn, tab);
    };
    moreBtn.onkeydown = (e) => {
      if(e.key === 'Enter' || e.key === ' '){
        e.preventDefault();
        moreBtn.click();
      }
    };
  }
  renderRespSubPane(tab);
  syncRestRespIndicator(false);
}

function getRespFindState(tab){
  const fs = restState.respFind[tab.key] || (restState.respFind[tab.key] = { open: false, q: '', cs: false, re: false, idx: 0, hits: [] });
  return fs;
}

function buildRestFindBarHTML(fs){
  return `
    <div class="qd-find qfind qfind-dock codefind${fs.open ? ' show' : ''}" id="restRespFindBar">
      <div class="qfind-row">
        <div class="qfind-box" id="restRespFindBox">
          <input data-qsearch id="restRespFindIn" value="${esc(fs.q)}" placeholder="查找…" spellcheck="false">
          <button type="button" class="qfind-opt cf-btn${fs.cs ? ' on' : ''}" id="restRespFindAa" data-tip="区分大小写">Aa</button>
          <button type="button" class="qfind-opt cf-btn${fs.re ? ' on' : ''}" id="restRespFindRe" data-tip="正则表达式">.*</button>
        </div>
        <span class="qfind-count cf-count" id="restRespFindCnt"></span>
        <div class="qfind-nav">
          <button type="button" class="qfind-btn cf-btn" id="restRespFindPrev" data-tip="上一个" data-tip-k="Shift+Enter">${RESP_VIEW_ICONS.prev}</button>
          <button type="button" class="qfind-btn cf-btn" id="restRespFindNext" data-tip="下一个" data-tip-k="Enter">${RESP_VIEW_ICONS.next}</button>
          <button type="button" class="qfind-btn cf-btn" id="restRespFindClose" data-tip="关闭" data-tip-k="Esc">${RESP_VIEW_ICONS.close}</button>
        </div>
      </div>
    </div>`;
}

function bindRestFindController(tab, hostEl, isCodeView){
  const QD = window.QDetail;
  const fs = getRespFindState(tab);
  const bar = q('restRespFindBar');
  const inp = q('restRespFindIn');
  const box = q('restRespFindBox');
  const cntEl = q('restRespFindCnt');
  const findBtn = q('restRespFindBtn');

  if(!isCodeView){
    if(bar) bar.classList.remove('show');
    if(findBtn){ findBtn.hidden = true; findBtn.classList.remove('on'); }
    return;
  }

  const applyFind = () => {
    if(!hostEl || !QD) return;
    QD.clearMarksIn(hostEl);
    fs.hits = [];
    if(!fs.q){
      if(cntEl){ cntEl.textContent = ''; cntEl.classList.remove('bad'); }
      if(box) box.classList.remove('bad');
      return;
    }
    const rx = QD.buildSearchRx(fs.q, fs.cs, fs.re);
    if(!rx){
      if(cntEl){ cntEl.textContent = '正则无效'; cntEl.classList.add('bad'); }
      if(box) box.classList.add('bad');
      return;
    }
    if(box) box.classList.remove('bad');
    fs.hits = QD.markTextMatches(hostEl, rx) || [];
    if(!fs.hits.length){
      fs.idx = 0;
      if(cntEl){ cntEl.textContent = '无结果'; cntEl.classList.add('bad'); }
      return;
    }
    if(fs.idx >= fs.hits.length || fs.idx < 0) fs.idx = 0;
    fs.hits.forEach(h => h.classList.remove('cur'));
    const cur = fs.hits[fs.idx];
    cur.classList.add('cur');
    cur.scrollIntoView({ block: 'nearest' });
    if(cntEl){ cntEl.textContent = `${fs.idx + 1}/${fs.hits.length}`; cntEl.classList.remove('bad'); }
  };

  const stepFind = (delta) => {
    if(!fs.hits || !fs.hits.length) return;
    fs.hits[fs.idx]?.classList.remove('cur');
    fs.idx = (fs.idx + delta + fs.hits.length) % fs.hits.length;
    const cur = fs.hits[fs.idx];
    cur.classList.add('cur');
    cur.scrollIntoView({ block: 'nearest' });
    if(cntEl) cntEl.textContent = `${fs.idx + 1}/${fs.hits.length}`;
  };

  const setOpen = (want) => {
    fs.open = !!want;
    if(bar) bar.classList.toggle('show', fs.open);
    if(findBtn) findBtn.classList.toggle('on', fs.open);
    if(fs.open && inp){
      setTimeout(() => { inp.focus(); inp.select(); }, 0);
      applyFind();
    } else {
      if(QD) QD.clearMarksIn(hostEl);
      fs.hits = [];
      if(cntEl) cntEl.textContent = '';
    }
  };

  if(findBtn){
    findBtn.style.display = '';
    findBtn.classList.toggle('on', fs.open);
    findBtn.onclick = () => setOpen(!fs.open);
  }
  let findTimer = 0;
  if(inp){
    inp.oninput = () => {
      fs.q = inp.value;
      fs.idx = 0;
      clearTimeout(findTimer);
      findTimer = setTimeout(applyFind, 120);
    };
    inp.onkeydown = (e) => {
      if(e.key === 'Enter'){ e.preventDefault(); stepFind(e.shiftKey ? -1 : 1); }
      else if(e.key === 'Escape'){ e.preventDefault(); setOpen(false); }
    };
  }
  if(q('restRespFindAa')) q('restRespFindAa').onclick = () => {
    fs.cs = !fs.cs;
    q('restRespFindAa').classList.toggle('on', fs.cs);
    fs.idx = 0;
    applyFind();
  };
  if(q('restRespFindRe')) q('restRespFindRe').onclick = () => {
    fs.re = !fs.re;
    q('restRespFindRe').classList.toggle('on', fs.re);
    fs.idx = 0;
    applyFind();
  };
  if(q('restRespFindPrev')) q('restRespFindPrev').onclick = () => stepFind(-1);
  if(q('restRespFindNext')) q('restRespFindNext').onclick = () => stepFind(1);
  if(q('restRespFindClose')) q('restRespFindClose').onclick = () => setOpen(false);

  if(hostEl){
    hostEl.tabIndex = 0;
    hostEl.onkeydown = (e) => {
      if((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f'){
        e.preventDefault();
        setOpen(true);
      }
    };
  }
  if(fs.open) applyFind();
}

function postBindRestCodeView(hostEl){
  if(typeof bindVirtualBodies === 'function') bindVirtualBodies();
  if(typeof bindPlainTextHL === 'function') bindPlainTextHL();
  if(typeof flushAsyncHLJobs === 'function') flushAsyncHLJobs(hostEl);
  if(typeof qhlBindLongLineExpand === 'function') qhlBindLongLineExpand(hostEl);
  if(typeof kvMountAll === 'function') kvMountAll();
  if(typeof foldJSONRow === 'function'){
    hostEl.querySelectorAll('.jfold').forEach(fb => { fb.onclick = () => foldJSONRow(fb); });
  }
}

function renderRespSubPane(tab){
  const body = q('restRespBody');
  const res = tab.lastResult;
  if(!body || !res) return;
  const QD = window.QDetail;
  const f = buildSyntheticFlow(tab, res);
  const labels = (QD && QD.VIEW_LABEL) ? QD.VIEW_LABEL : {
    json:'JSON', tree:'树形', text:'文本', raw:'原始', hex:'Hex',
    image:'图片', preview:'预览', urlencode:'表单', multiparts:'多段表单', decoded:'解码',
  };

  if(tab.responseTab === 'body'){
    const plan = detectRespBodyPlan(tab, res, f);
    const curMode = resolveRespViewKey(tab, 'body', plan.views);
    const cat = respViewCategory('body', plan.views);
    const wrap = isTabRespWrapped(tab);
    const isCode = curMode === 'json' || curMode === 'raw' || curMode === 'text' || curMode === 'decoded';
    const fs = getRespFindState(tab);

    body.innerHTML = `
      <div class="qd-toolbar viewbar" id="restRespToolbar">
        <div class="qd-subtabs" id="restRespSubTabs">
          ${plan.views.map(v =>
            `<span class="qd-subtab viewtab${curMode === v ? ' active' : ''}" data-vmode="${v}" role="tab" aria-selected="${curMode === v ? 'true' : 'false'}" tabindex="${curMode === v ? '0' : '-1'}">${esc(labels[v] || v)}</span>`
          ).join('')}
        </div>
        <div class="qd-toolbar-right vb-right">
          <div class="qd-actions det-tools">
            <button type="button" class="tb" id="restRespFindBtn" data-tip="查找" data-tip-k="Ctrl+F"${isCode ? '' : ' hidden'}>${RESP_VIEW_ICONS.find}</button>
            <button type="button" class="tb${wrap ? ' on' : ''}" id="restRespWrapBtn" data-tip="自动折行" aria-pressed="${wrap ? 'true' : 'false'}"${isCode ? '' : ' hidden'}>${RESP_VIEW_ICONS.wrap}</button>
            <button type="button" class="tb" id="restRespCopyBtn" data-tip="复制">${RESP_VIEW_ICONS.copy}</button>
            <button type="button" class="tb" id="restRespDownBtn" data-tip="导出">${RESP_VIEW_ICONS.down}</button>
          </div>
        </div>
      </div>
      ${buildRestFindBarHTML(fs)}
      <div class="detailbody qd-content rest-resp-content" id="restRespBodyHost"></div>`;

    body.querySelectorAll('#restRespSubTabs [data-vmode]').forEach(el => {
      el.onclick = () => {
        restState.respViewPrefs[cat] = el.dataset.vmode;
        saveRespPrefs();
        renderRespSubPane(tab);
      };
    });

    const wrapBtn = q('restRespWrapBtn');
    if(wrapBtn){
      wrapBtn.onclick = () => {
        const next = !wrap;
        restState.respWrap[tab.key] = next;
        restState.respWrapDefault = next;
        saveRespPrefs();
        renderRespSubPane(tab);
      };
    }

    const copyBytesAsImage = async (bytes, mime) => {
      if(navigator.clipboard && window.ClipboardItem){
        try{
          await navigator.clipboard.write([new ClipboardItem({ [mime || 'image/png']: new Blob([bytes], { type: mime || 'image/png' }) })]);
          toast('已复制图片到剪贴板');
          return;
        }catch(_){}
      }
      if(res.bodyBase64) app().copyText(`data:${mime || 'image/png'};base64,${res.bodyBase64}`, '已复制图片 DataURL');
    };

    q('restRespCopyBtn').onclick = () => {
      if(curMode === 'image'){
        copyBytesAsImage(plan.rawBytes, res.mime || f.respContentType);
      } else if(curMode === 'json'){
        let pretty = res.body || '';
        try{ pretty = JSON.stringify(JSON.parse(pretty), null, 2); }catch(_){}
        app().copyText(pretty, '已复制 JSON 响应体');
      } else if(curMode === 'hex'){
        const hexStr = Array.from(plan.rawBytes.slice(0, 262144)).map(b => b.toString(16).padStart(2, '0')).join(' ');
        app().copyText(hexStr, '已复制 Hex');
      } else {
        app().copyText(res.body || '', '已复制响应体');
      }
    };
    q('restRespDownBtn').onclick = () => downloadRespData(tab, res);

    const host = q('restRespBodyHost');
    const txt = res.body || '';
    const ct = f.respContentType || '';

    if(curMode === 'image' && QD && QD.mountImageViewer){
      QD.mountImageViewer(host, {
        scope: 'restImg',
        mime: res.mime || ct || 'image/png',
        bytes: plan.rawBytes,
        size: res.size || plan.rawBytes.length,
        onSave: () => downloadRespData(tab, res),
        onCopy: copyBytesAsImage,
      });
    } else if(curMode === 'preview' && QD && QD.mountPreviewViewer){
      QD.mountPreviewViewer(host, 'resp', f, {
        scope: 'restResp',
        useBlobOnly: true,
        isActive: () => activeTab() === tab && tab.responseTab === 'body',
        onSave: () => downloadRespData(tab, res),
      });
    } else if(curMode === 'tree' && QD && QD.mountJsonTree){
      QD.mountJsonTree(host, txt);
    } else if(curMode === 'hex' && QD && QD.mountHexViewer){
      QD.mountHexViewer(host, plan.rawBytes);
    } else if((curMode === 'urlencode' || curMode === 'multiparts') && plan.spec && typeof kvRenderTable === 'function'){
      host.innerHTML = kvRenderTable(plan.spec, f, 'resp');
      postBindRestCodeView(host);
    } else if(curMode === 'decoded' && typeof renderDecodedBody === 'function'){
      host.innerHTML = renderDecodedBody(res.bodyBase64 || '', txt, ct, 'resp');
      postBindRestCodeView(host);
    } else if(curMode === 'json' && typeof renderJSONView === 'function'){
      const inner = renderJSONView(txt, { bytes: plan.rawBytes, ct, url: f.url, id: f.id, part: 'restjson', wrap });
      host.innerHTML = `<div class="det-scroll${wrap ? ' wrap' : ''}">${inner}</div>`;
      postBindRestCodeView(host);
    } else if(typeof renderRawView === 'function'){
      const cls = typeof classifyBody === 'function' ? classifyBody(txt, plan.rawBytes, ct, f.url) : { lang: 'plain' };
      const inner = renderRawView(txt, cls.lang, { bytes: plan.rawBytes, ct, url: f.url, id: f.id, part: 'restraw', wrap });
      host.innerHTML = `<div class="det-scroll${wrap ? ' wrap' : ''}">${inner}</div>`;
      postBindRestCodeView(host);
    } else {
      host.innerHTML = `<div class="rest-resp-view raw-pre${wrap ? '' : ' nowrap'}">${esc(txt)}</div>`;
    }

    bindRestFindController(tab, host, isCode);
    return;
  }

  if(tab.responseTab === 'headers'){
    if(QD && QD.renderStructuredTable){
      const cfg = {
        key: 'restRespHeaders_' + tab.key,
        title: '响应头列表',
        emptyText: '无响应头',
        pairs: (res.headers || []).map(h => [h[0], h[1]]),
        allowTextMode: true,
        side: 'resp',
      };
      const tbl = QD.renderStructuredTable(cfg);
      body.innerHTML = `<div class="rest-resp-fill">${tbl.html}</div>`;
      if(QD.bindStructuredTable) QD.bindStructuredTable(body, cfg, tbl.filtered, () => renderRespSubPane(tab));
    } else {
      body.innerHTML = `<table class="rest-kv-table"><tbody>${(res.headers||[]).map(h=>`<tr><td>${esc(h[0])}</td><td class="u-sel-text">${esc(h[1])}</td></tr>`).join('')}</tbody></table>`;
    }
    return;
  }

  if(tab.responseTab === 'cookies'){
    const pairs = (res.headers || []).filter(h => /^set-cookie$/i.test(h[0])).map(h => {
      const m = (QD && QD.parseSetCookieMeta) ? QD.parseSetCookieMeta(h[1]) : null;
      return [m ? m.name : 'Set-Cookie', m ? m.value : h[1], m ? m.attrs : []];
    });
    if(QD && QD.renderStructuredTable){
      const cfg = { key: 'restRespSetCookie_' + tab.key, title: 'Set-Cookie 列表', emptyText: '无 Set-Cookie', pairs, allowTextMode: false, side: 'resp' };
      const tbl = QD.renderStructuredTable(cfg);
      body.innerHTML = `<div class="rest-resp-fill">${tbl.html}</div>`;
      if(QD.bindStructuredTable) QD.bindStructuredTable(body, cfg, tbl.filtered, () => renderRespSubPane(tab));
    }
    return;
  }

  if(tab.responseTab === 'trailers'){
    const pairs = (res.trailers || []).map(h => [h[0], h[1]]);
    if(QD && QD.renderStructuredTable){
      const cfg = { key: 'restRespTrailers_' + tab.key, title: '响应尾部字段', emptyText: '无响应尾部字段', pairs, allowTextMode: false, side: 'resp' };
      const tbl = QD.renderStructuredTable(cfg);
      body.innerHTML = `<div class="rest-resp-fill">${tbl.html}</div>`;
      if(QD.bindStructuredTable) QD.bindStructuredTable(body, cfg, tbl.filtered, () => renderRespSubPane(tab));
    }
    return;
  }

  if(tab.responseTab === 'sse'){
    const evs = res.sseEvents || [];
    if(!evs.length){
      body.innerHTML = `<div class="rest-empty">暂无 SSE 事件</div>`;
      return;
    }
    body.innerHTML = `<div class="rest-resp-view"><table class="rest-kv-table">
      <thead><tr><th class="rest-col-id">ID</th><th class="rest-col-ev">事件</th><th>数据</th></tr></thead>
      <tbody>${evs.map(ev => `<tr><td class="u-mono-sel">${esc(ev.id || '')}</td><td class="u-mono-sel">${esc(ev.event || 'message')}</td><td class="u-mono-sel">${esc(ev.data || '')}</td></tr>`).join('')}</tbody>
    </table></div>`;
    return;
  }

  if(tab.responseTab === 'raw'){
    const respHead = `${res.protocol || ''} ${res.statusCode} ${(res.statusText || '').replace(/^\d+\s*/, '')}\r\n` + (res.headers || []).map(h => `${h[0]}: ${h[1]}`).join('\r\n');
    const respTextBody = res.isBinary ? `<二进制数据 · ${fmtBytes(res.size)}>` : (res.body || '');
    const respFull = respHead + '\r\n\r\n' + respTextBody;

    const rawView = restState.respRawView[tab.key] || 'text';
    const wrap = isTabRespWrapped(tab);
    const fs = getRespFindState(tab);
    const isCode = rawView === 'text';

    body.innerHTML = `
      <div class="qd-toolbar viewbar" id="restRawToolbar">
        <div class="qd-subtabs">
          <span class="qd-subtab viewtab${rawView === 'text' ? ' active' : ''}" data-rawv="text">文本</span>
          <span class="qd-subtab viewtab${rawView === 'hex' ? ' active' : ''}" data-rawv="hex">Hex</span>
        </div>
        <div class="qd-toolbar-right vb-right">
          <div class="qd-actions det-tools">
            <button type="button" class="tb" id="restRespFindBtn" data-tip="查找" data-tip-k="Ctrl+F"${isCode ? '' : ' hidden'}>${RESP_VIEW_ICONS.find}</button>
            <button type="button" class="tb${wrap ? ' on' : ''}" id="restRespWrapBtn" data-tip="自动折行" aria-pressed="${wrap ? 'true' : 'false'}"${isCode ? '' : ' hidden'}>${RESP_VIEW_ICONS.wrap}</button>
            <button type="button" class="tb" id="restRawCopyBtn" data-tip="复制当前报文">${RESP_VIEW_ICONS.copy}</button>
          </div>
        </div>
      </div>
      ${buildRestFindBarHTML(fs)}
      <div class="detailbody qd-content rest-resp-content" id="restRawHost"></div>`;

    body.querySelectorAll('[data-rawv]').forEach(el => {
      el.onclick = () => { restState.respRawView[tab.key] = el.dataset.rawv; renderRespSubPane(tab); };
    });
    if(q('restRespWrapBtn')){
      q('restRespWrapBtn').onclick = () => {
        const next = !wrap;
        restState.respWrap[tab.key] = next;
        restState.respWrapDefault = next;
        saveRespPrefs();
        renderRespSubPane(tab);
      };
    }
    q('restRawCopyBtn').onclick = () => app().copyText(respFull, '已复制原始报文');

    const host = q('restRawHost');
    if(rawView === 'hex' && QD && QD.mountHexViewer){
      let rawBytes;
      if(res.bodyBase64){
        const hdrB = QD.toByteArray(respHead + '\r\n\r\n');
        const bodyB = getResRawBytes(res);
        rawBytes = new Uint8Array(hdrB.length + bodyB.length);
        rawBytes.set(hdrB, 0);
        rawBytes.set(bodyB, hdrB.length);
      } else {
        rawBytes = QD.toByteArray(respFull);
      }
      QD.mountHexViewer(host, rawBytes);
    } else if(typeof renderRespRawText === 'function'){
      host.innerHTML = renderRespRawText(f, { wrap });
      postBindRestCodeView(host);
    } else if(typeof renderRawView === 'function'){
      const inner = renderRawView(respFull, 'http', { id: f.id, part: 'restraw_resp', wrap });
      host.innerHTML = `<div class="det-scroll${wrap ? ' wrap' : ''}">${inner}</div>`;
      postBindRestCodeView(host);
    } else {
      host.innerHTML = `<div class="rest-resp-view raw-pre${wrap ? '' : ' nowrap'}">${esc(respFull)}</div>`;
    }
    bindRestFindController(tab, host, isCode);
    return;
  }

  if(tab.responseTab === 'metrics'){
    const m = res.metrics || {};
    const total = Math.max(1, m.totalMs || 1);
    const stages = [
      ['重定向', m.redirectMs, '#8b5cf6'],
      ['DNS 解析', m.dnsMs, '#3b82f6'],
      ['Socket 连接', m.connectMs, '#06b6d4'],
      ['SSL 握手', m.tlsMs, '#10b981'],
      ['数据上传', m.sendMs, '#f59e0b'],
      ['TTFB 等待', m.ttfbMs, '#ec4899'],
      ['数据下载', m.downloadMs, '#22c55e'],
      ['其它耗时', m.otherMs, '#64748b'],
    ];
    let acc = 0;
    body.innerHTML = `<div class="rest-metrics-grid">
      <div>
        ${stages.map(([lbl, val, col]) => {
          const v = val || 0;
          const leftPct = Math.min(98, (acc / total) * 100);
          const wPct = Math.max(v > 0 ? 1.5 : 0, Math.min(100 - leftPct, (v / total) * 100));
          acc += v;
          return `<div class="rest-waterfall-row"><span class="rest-wf-name">${lbl}</span><div class="rest-wf-track"><div class="rest-wf-bar" style="margin-left:${leftPct.toFixed(1)}%;width:${wPct.toFixed(1)}%;background:${col}"></div></div><span class="rest-wf-val">${fmtMs(v)}</span></div>`; // ssot-allow: 动态瀑布条几何与阶段色
        }).join('')}
      </div>
      <div class="rest-kv-summary">
        <div><span class="k">总耗时：</span><span class="v">${fmtMs(m.totalMs)}</span></div>
        <div><span class="k">连接复用：</span><span class="v">${m.socketReused ? '是' : '否'}</span></div>
        <div><span class="k">远端地址：</span><span class="v">${esc(m.remoteAddr || '-')}</span></div>
        <div><span class="k">TLS / ALPN：</span><span class="v">${esc([m.tlsVersion, m.alpn].filter(Boolean).join(' · ') || '-')}</span></div>
        <div><span class="k">上传字节：</span><span class="v">头 ${fmtBytes(m.reqHeaderBytes)} / 体 ${fmtBytes(m.reqBodyBytes)}</span></div>
        <div><span class="k">下载字节：</span><span class="v">头 ${fmtBytes(m.respHeaderBytes)} / 体 ${fmtBytes(m.respBodyBytes)} (解压 ${fmtBytes(m.respBodyUnzipBytes)})</span></div>
        <div class="rest-metrics-id-row"><span class="k">Request ID：</span><span class="v">${esc(m.requestId || '-')}</span>${m.requestId ? `<button class="btn sm" id="restCopyMetricId" type="button">复制</button>` : ''}</div>
      </div>
    </div>`;
    if(q('restCopyMetricId')) q('restCopyMetricId').onclick = () => app().copyText(m.requestId, '已复制 Request ID');
    return;
  }

  if(tab.responseTab === 'redirects'){
    body.innerHTML = `<div class="rest-resp-view"><table class="rest-kv-table">
      <thead><tr><th class="rest-col-st">状态</th><th>源 URL</th><th>目标 Location</th><th class="rest-col-dur">耗时</th></tr></thead>
      <tbody>${(res.redirects || []).map(h => `<tr><td>${h.statusCode}</td><td class="u-sel-text">${esc(h.url)}</td><td class="u-sel-text">${esc(h.location)}</td><td class="rest-meta-num">${fmtMs(h.durationMs)}</td></tr>`).join('')}</tbody>
    </table></div>`;
    return;
  }

  if(tab.responseTab === 'console'){
    const extList = Object.entries(res.extractedVars || {});
    body.innerHTML = `<div class="rest-resp-view raw-pre">${extList.length ? '=== 自动提取变量 ===\n' + esc(extList.map(([k,v]) => `${k} = ${v}`).join('\n')) + '\n\n' : ''}${(res.logs || []).length ? '=== 脚本与调试日志 ===\n' + esc((res.logs || []).join('\n')) : ''}</div>`;
  }
}

Object.assign(_QR, { fmtBytes, renderRespPane, toggleRespMax });
})();
