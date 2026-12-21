/* qing WebSocket 客户端调试标签页 —— 复用 qing REST 工作台与详情气泡视图 */
(function(){
'use strict';
const _QR = window._QRest;
const {
  enhanceSelects, restState, app, esc, toast, q, uid, apiFetch, cloneObj,
  confirmAction, closeRestMenu, showRestMenu, scheduleSaveWorkspace, findTab,
  newWsTab, closeTab, splitUrlToSpec, buildUrlFromSpec, activeTab, markDirty,
  attachVarAutocomplete, isDefaultWsName, blankWS, normalizeWsConfig,
  bindRestSplitter, renderKVEditor, renderReqAuthPane
} = _QR;
function openInputModal(...a){ return _QR.openInputModal.apply(this, a); }
function openSaveToCollDialog(...a){ return _QR.openSaveToCollDialog.apply(this, a); }
function openCookieManager(...a){ return _QR.openCookieManager.apply(this, a); }
function renderCollectionsPane(...a){ return _QR.renderCollectionsPane.apply(this, a); }
function renderApiHistory(...a){ return _QR.renderApiHistory.apply(this, a); }
function findCollectionNode(...a){ return _QR.findCollectionNode.apply(this, a); }

const wsRuntimes = new Map();

function ensureWsRuntime(tabKey){
  let rt = wsRuntimes.get(tabKey);
  if(!rt){
    rt = {
      status: 'disconnected',
      url: '',
      subprotocol: '',
      error: '',
      handshake: null,
      messages: [],
      dropped: 0,
      unread: 0,
      es: null,
      viewMode: 'list',
      filter: '',
      hideHeartbeat: false,
      autoScroll: true,
      wrap: false,
      expanded: new Set(),
      prettyJson: new Set(),
      binMode: {},
      fullCache: {},
      draftMode: 'text',
      binEnc: 'hex',
      draftText: '',
      closeCode: 1000,
      closeReason: '',
      timerOn: false,
      timerIntervalMs: 2000,
      timerCount: 0,
      timerSent: 0,
      timerId: null,
    };
    wsRuntimes.set(tabKey, rt);
  }
  return rt;
}

function getWsTabRuntime(tabKey){
  return wsRuntimes.get(tabKey) || null;
}

function clearWsUnread(tabKey){
  const rt = wsRuntimes.get(tabKey);
  if(rt && rt.unread){
    rt.unread = 0;
    if(app().renderListTabs) app().renderListTabs();
  }
}

function stopWsTimer(rt, notify){
  if(!rt) return;
  if(rt.timerId){
    clearInterval(rt.timerId);
    rt.timerId = null;
  }
  const wasOn = !!rt.timerOn;
  rt.timerOn = false;
  if(wasOn && notify){
    toast(QI18N.t('rws.timer_paused_disc'));
  }
}

function disposeWsRuntime(tabKey){
  const rt = wsRuntimes.get(tabKey);
  if(!rt) return;
  stopWsTimer(rt, false);
  if(rt.es){
    try{ rt.es.close(); }catch(_){}
    rt.es = null;
  }
  wsRuntimes.delete(tabKey);
}

function isWsStatusActive(st){
  return st === 'connected' || st === 'connecting' || st === 'reconnecting';
}

function wsStatusLabel(rt){
  if(!rt) return QI18N.t('rws.st_disconnected');
  switch(rt.status){
    case 'connected': return QI18N.t('rws.st_connected');
    case 'connecting': return QI18N.t('rws.st_connecting');
    case 'reconnecting': return QI18N.t('rws.st_reconnecting', { n: rt.reconnectAttempt || 1 });
    case 'error': return QI18N.t('rws.st_error');
    default: return QI18N.t('rws.st_disconnected');
  }
}

function refreshWsHistorySilent(){
  apiFetch('/api/rest/history').then(hist => {
    if(hist && Array.isArray(hist.history)){
      restState.history = hist.history;
      if(restState.histMode === 'api') renderApiHistory();
    }
  }).catch(()=>{});
}

function ensureWsStream(tab){
  const rt = ensureWsRuntime(tab.key);
  if(rt.es) return;
  const es = new EventSource('/api/rest/ws/stream?tabKey=' + encodeURIComponent(tab.key));
  rt.es = es;

  const applyState = (st, isSnapshot) => {
    if(!st) return;
    const prevStatus = rt.status;
    rt.status = st.status || 'disconnected';
    rt.url = st.url || rt.url;
    rt.subprotocol = st.subprotocol || '';
    rt.reconnectAttempt = st.reconnectAttempt || 0;
    rt.error = st.error || '';
    if(st.handshake) rt.handshake = st.handshake;
    if(isSnapshot && Array.isArray(st.messages)){
      rt.messages = st.messages;
      rt.dropped = st.dropped || 0;
    }
    if(prevStatus === 'connected' && !isWsStatusActive(rt.status) && rt.timerOn){
      stopWsTimer(rt, true);
    } else if(rt.status === 'reconnecting' && rt.timerOn){
      stopWsTimer(rt, true);
    }
    if(prevStatus !== 'connected' && rt.status === 'connected'){
      refreshWsHistorySilent();
      if(restState.activeKey === tab.key){
        tab.requestTab = 'send';
        const stg = q('restStage');
        if(stg){
          renderWsTab(stg, tab);
          const ta = q('rwsDraftTa');
          if(ta) ta.focus();
        }
      }
    } else if(restState.activeKey === tab.key){
      syncWsHeaderStatus(tab, rt);
      if(tab.responseTab === 'handshake') renderWsHandshakePane(tab, rt);
    }
    if(app().renderListTabs) app().renderListTabs();
  };

  es.addEventListener('snapshot', (e) => {
    try{ applyState(JSON.parse(e.data), true); }catch(_){}
    if(restState.activeKey === tab.key && tab.responseTab === 'messages') renderWsMessages(tab, rt);
  });

  es.addEventListener('state', (e) => {
    try{ applyState(JSON.parse(e.data), false); }catch(_){}
  });

  es.addEventListener('message', (e) => {
    try{
      const msg = JSON.parse(e.data);
      rt.messages.push(msg);
      if(rt.messages.length > 2000){
        const ev = rt.messages.shift();
        rt.dropped++;
        if(ev) delete rt.fullCache[ev.seq];
      }
      if(restState.activeKey === tab.key && app().state && app().state.listTab === tab.key){
        if(tab.responseTab === 'messages') appendWsMessageDom(tab, rt, msg);
      } else if(msg.dir === 'down' && msg.kind !== 'ping' && msg.kind !== 'pong'){
        rt.unread = (rt.unread || 0) + 1;
        if(app().renderListTabs) app().renderListTabs();
      }
    }catch(_){}
  });

  es.addEventListener('cleared', () => {
    rt.messages = [];
    rt.dropped = 0;
    rt.fullCache = {};
    if(restState.activeKey === tab.key && tab.responseTab === 'messages') renderWsMessages(tab, rt);
  });

  es.onerror = () => {
    // 浏览器 EventSource 自动重连；若标签页已被销毁则关闭
    if(!findTab(tab.key)){
      try{ es.close(); }catch(_){}
      rt.es = null;
    }
  };
}

async function connectWsTab(tab){
  const rt = ensureWsRuntime(tab.key);
  ensureWsStream(tab);
  const ws = normalizeWsConfig(tab.ws);
  tab.ws = ws;
  if(!(ws.url && ws.url.base && ws.url.base.trim())){
    toast(QI18N.t('rws.url_ph'));
    const u = q('rwsUrlIn');
    if(u) u.focus();
    return;
  }
  const res = await apiFetch('/api/rest/ws/connect', {
    method: 'POST',
    body: JSON.stringify({ tabKey: tab.key, ws }),
  }).catch(() => null);
  if(!res || !res.ok){
    toast((res && res.error) || QI18N.t('cap.op_failed'));
    return;
  }
  if(res.state){
    rt.status = res.state.status || 'connecting';
    syncWsHeaderStatus(tab, rt);
    if(app().renderListTabs) app().renderListTabs();
  }
}

async function disconnectWsTab(tabKey, silent){
  const rt = wsRuntimes.get(tabKey);
  stopWsTimer(rt, false);
  const code = (rt && Number(rt.closeCode)) || 1000;
  const reason = (rt && rt.closeReason) || '';
  const res = await apiFetch('/api/rest/ws/disconnect', {
    method: 'POST',
    body: JSON.stringify({ tabKey, code, reason }),
  }).catch(() => null);
  if(rt && res && res.state){
    rt.status = res.state.status || 'disconnected';
  }
  if(!silent && app().renderListTabs) app().renderListTabs();
}

async function sendWsFrame(tab, opts){
  const rt = ensureWsRuntime(tab.key);
  if(rt.status !== 'connected'){
    toast(QI18N.t('rws.not_connected'));
    return false;
  }
  const body = Object.assign({ tabKey: tab.key }, opts || {});
  const res = await apiFetch('/api/rest/ws/send', {
    method: 'POST',
    body: JSON.stringify(body),
  }).catch(() => null);
  if(!res || !res.ok){
    toast((res && res.error) || QI18N.t('cap.op_failed'));
    return false;
  }
  return true;
}

async function sendWsDraft(tab){
  const rt = ensureWsRuntime(tab.key);
  if(rt.draftMode === 'json' && rt.draftText.trim()){
    try{ JSON.parse(rt.draftText); }catch(e){
      toast(QI18N.t('rws.json_invalid', { msg: e.message || String(e) }));
      return false;
    }
  }
  return sendWsFrame(tab, {
    mode: rt.draftMode,
    encoding: rt.binEnc,
    payload: rt.draftText,
  });
}

function toggleWsTimer(tab, rt){
  if(rt.timerOn){
    stopWsTimer(rt, false);
    if(restState.activeKey === tab.key && tab.requestTab === 'send') renderWsReqSubPane(tab, rt);
    return;
  }
  if(rt.status !== 'connected'){
    toast(QI18N.t('rws.not_connected'));
    return;
  }
  const interval = Math.max(100, Number(rt.timerIntervalMs) || 2000);
  const total = Math.max(0, Number(rt.timerCount) || 0);
  rt.timerIntervalMs = interval;
  rt.timerCount = total;
  rt.timerSent = 0;
  rt.timerOn = true;
  const tick = async () => {
    if(!rt.timerOn || rt.status !== 'connected'){
      stopWsTimer(rt, rt.timerOn);
      if(restState.activeKey === tab.key && tab.requestTab === 'send') renderWsReqSubPane(tab, rt);
      return;
    }
    const ok = await sendWsDraft(tab);
    if(!ok){
      stopWsTimer(rt, false);
      if(restState.activeKey === tab.key && tab.requestTab === 'send') renderWsReqSubPane(tab, rt);
      return;
    }
    rt.timerSent++;
    const prog = q('rwsTimerProg');
    if(prog) prog.textContent = QI18N.t('rws.timer_progress', { sent: rt.timerSent, total: total || '∞' });
    if(total > 0 && rt.timerSent >= total){
      stopWsTimer(rt, false);
      if(restState.activeKey === tab.key && tab.requestTab === 'send') renderWsReqSubPane(tab, rt);
    }
  };
  rt.timerId = setInterval(tick, interval);
  if(restState.activeKey === tab.key && tab.requestTab === 'send') renderWsReqSubPane(tab, rt);
}

async function saveWsTab(tab){
  if(!tab || !tab.ws) return;
  if(tab.ws.collectionId){
    const root = findCollectionNode(restState.collections, tab.ws.collectionId);
    const existing = root ? findCollectionNode([root], tab.ws.id) : null;
    if(existing){
      existing.name = tab.ws.name || existing.name;
      existing.ws = cloneObj(tab.ws);
      const res = await apiFetch('/api/rest/collections', {
        method: 'PUT',
        body: JSON.stringify({ collections: restState.collections }),
      });
      if(res && res.ok){
        restState.collections = res.collections || [];
        tab.dirty = false;
        tab.originWs = cloneObj(tab.ws);
        app().renderListTabs();
        renderCollectionsPane();
        toast(QI18N.t('rs.saved_to_coll'));
        return;
      }
    }
  }
  openSaveToCollDialog(tab.ws, tab);
}

function syncWsHeaderStatus(tab, rt){
  const btn = q('rwsConnBtn');
  if(btn){
    const active = isWsStatusActive(rt.status);
    btn.classList.toggle('busy', active);
    if(rt.status === 'connected') btn.textContent = QI18N.t('rws.disconnect');
    else if(rt.status === 'connecting' || rt.status === 'reconnecting') btn.textContent = QI18N.t('rws.cancel_conn');
    else btn.textContent = QI18N.t('rws.connect');
  }
  const dot = q('rwsConnDot');
  if(dot) dot.className = 'ws-conn-dot ' + (rt.status === 'connected' ? 'open' : 'closed') + ' st-' + rt.status;
  const lbl = q('rwsConnLbl');
  if(lbl){
    lbl.className = 'ws-conn-lbl' + (rt.status === 'connected' ? ' open' : '');
    lbl.textContent = wsStatusLabel(rt);
  }
}

function syncWsTabBadges(tab){
  const box = q('restWsReqTabs');
  if(!box || !tab || !tab.ws) return;
  const ws = tab.ws;
  const qCnt = (ws.url.query || []).filter(x => !x.disabled && (x.key || '').trim() !== '').length;
  const hCnt = (ws.headers || []).filter(x => !x.disabled && (x.key || '').trim() !== '').length;
  const pCnt = (ws.subprotocols || []).filter(Boolean).length;
  const hasAuth = ws.auth && ws.auth.mode && ws.auth.mode !== 'none';
  const hasPreset = (ws.presets || []).length;
  const map = {
    send: hasPreset ? `<span class="cnt">(${hasPreset})</span>` : '',
    params: qCnt ? `<span class="cnt">(${qCnt})</span>` : '',
    headers: hCnt ? `<span class="cnt">(${hCnt})</span>` : '',
    protocols: pCnt ? `<span class="cnt">(${pCnt})</span>` : '',
    auth: hasAuth ? `<span class="dot"></span>` : '',
    settings: (ws.settings && (ws.settings.heartbeatEnabled || ws.settings.reconnectEnabled)) ? `<span class="dot"></span>` : '',
  };
  box.querySelectorAll('[data-wtab]').forEach(el => {
    const id = el.dataset.wtab;
    const badge = el.querySelector('.rest-tab-badge');
    if(badge && id in map) badge.innerHTML = map[id];
  });
}

function renderWsTab(stage, tab){
  const ws = tab.ws = normalizeWsConfig(tab.ws);
  const rt = ensureWsRuntime(tab.key);
  ensureWsStream(tab);
  const layout = (app().state && app().state.layout === 'vertical') ? 'vertical' : 'horizontal';
  const isDebug = ws.settings.proxy && ws.settings.proxy.type === 'debug';
  const fullUrl = buildUrlFromSpec(ws.url, ws.settings.omitEqualSign);
  const reqPaneFlex = `style="flex:0 0 ${Math.round((tab.fraction || 0.46) * 100)}%"`; // ssot-allow: 动态分栏比例
  const active = isWsStatusActive(rt.status);
  const connText = rt.status === 'connected' ? QI18N.t('rws.disconnect') : (active ? QI18N.t('rws.cancel_conn') : QI18N.t('rws.connect'));
  if(!tab.requestTab) tab.requestTab = 'params';
  if(!tab.responseTab) tab.responseTab = 'messages';

  stage.innerHTML = `
    <div class="rest-addrbar">
      <span class="rest-ws-badge">WS</span>
      <div class="rest-url-wrap">
        <input class="rest-url-in" id="rwsUrlIn" type="text" value="${esc(fullUrl)}" placeholder="${esc(QI18N.t('rws.url_ph'))}" spellcheck="false" autocomplete="off">
        <button class="rest-dbg-btn${isDebug ? ' on' : ''}" id="rwsDbgBtn" type="button" data-tip="${esc(QI18N.t(isDebug ? 're2.dbg_on_tip' : 're2.dbg_off_tip'))}">${qSvg('ic_tab_capture', 'qi', 'width="15" height="15"')}</button>
      </div>
      <button class="btn primary rest-send-btn rws-conn-btn${active ? ' busy' : ''}" id="rwsConnBtn" type="button" data-tip-k="Ctrl+Enter">${esc(connText)}</button>
      <button class="btn sm" id="rwsSaveBtn" type="button" data-tip="${esc(QI18N.t('re2.save_tip'))}" data-tip-k="Ctrl+S">${esc(QI18N.t('common.save'))}</button>
      <button class="qicon" id="rwsMoreBtn" type="button" data-tip="${esc(QI18N.t('re2.more_ops'))}">${qSvg('ic_action_more')}</button>
    </div>
    <div class="rest-split" data-layout="${layout}">
      <div class="rest-req-pane" id="restReqPane" ${reqPaneFlex}>
        <div class="rest-tabs" id="restWsReqTabs">
          ${[
            ['send', QI18N.t('rws.tab_send')],
            ['params', QI18N.t('re2.tab_params')],
            ['headers', QI18N.t('re2.tab_headers')],
            ['protocols', QI18N.t('rws.tab_protocols')],
            ['auth', QI18N.t('re2.tab_auth')],
            ['settings', QI18N.t('re2.tab_settings')],
          ].map(([id, lbl]) =>
            `<div class="rest-tab${tab.requestTab === id ? ' active' : ''}" data-wtab="${id}">${esc(lbl)}<span class="rest-tab-badge"></span></div>`
          ).join('')}
        </div>
        <div class="rest-pane-body" id="restWsReqBody"></div>
      </div>
      <div class="rest-splitter" id="restSplitter"></div>
      <div class="rest-resp-pane qd-root" id="restWsRespPane">
        <div class="rest-tabs" id="restWsRespTabs">
          <div class="rest-tab${tab.responseTab === 'messages' ? ' active' : ''}" data-wstab="messages">${esc(QI18N.t('rws.tab_messages'))}</div>
          <div class="rest-tab${tab.responseTab === 'handshake' ? ' active' : ''}" data-wstab="handshake">${esc(QI18N.t('rws.tab_handshake'))}</div>
          <span class="ws-stat rws-head-stat">
            <span class="ws-conn-dot ${rt.status === 'connected' ? 'open' : 'closed'} st-${esc(rt.status)}" id="rwsConnDot"></span>
            <span class="ws-conn-lbl${rt.status === 'connected' ? ' open' : ''}" id="rwsConnLbl">${esc(wsStatusLabel(rt))}</span>
          </span>
        </div>
        <div class="rws-resp-body" id="restWsRespBody"></div>
      </div>
    </div>
    <div class="rest-debug-bar" id="rwsDebugBar"${isDebug ? '' : ' hidden'}>
      <span>${esc(QI18N.t('re2.dbg_banner'))}</span>
      <button class="rest-dbg-off" id="rwsDbgOffBtn" type="button">${esc(QI18N.t('rr.find_close'))}</button>
    </div>`;

  syncWsTabBadges(tab);

  const urlIn = q('rwsUrlIn');
  urlIn.oninput = () => {
    ws.url = splitUrlToSpec(urlIn.value);
    markDirty(tab);
    syncWsTabBadges(tab);
    if(tab.requestTab === 'params') renderWsReqSubPane(tab, rt);
  };
  urlIn.addEventListener('keydown', (e) => {
    if(e.key === 'Enter' && (e.ctrlKey || e.metaKey || !e.shiftKey)){
      const ac = q('restAcMenu');
      if(ac && ac.style.display === 'block') return;
      e.preventDefault();
      if(isWsStatusActive(rt.status)) disconnectWsTab(tab.key);
      else connectWsTab(tab);
    }
  });
  attachVarAutocomplete(urlIn, () => {
    ws.url = splitUrlToSpec(urlIn.value);
    markDirty(tab);
    syncWsTabBadges(tab);
    if(tab.requestTab === 'params') renderWsReqSubPane(tab, rt);
  });

  const toggleDebug = () => {
    ws.settings.proxy = ws.settings.proxy || { type: 'system', value: '' };
    ws.settings.proxy.type = ws.settings.proxy.type === 'debug' ? 'system' : 'debug';
    markDirty(tab);
    renderWsTab(stage, tab);
    toast(QI18N.t(ws.settings.proxy.type === 'debug' ? 're2.dbg_turned_on' : 're2.dbg_turned_off'));
  };
  q('rwsDbgBtn').onclick = toggleDebug;
  q('rwsDbgOffBtn').onclick = toggleDebug;

  q('rwsConnBtn').onclick = () => {
    if(isWsStatusActive(rt.status)) disconnectWsTab(tab.key);
    else connectWsTab(tab);
  };
  q('rwsSaveBtn').onclick = () => saveWsTab(tab);
  q('rwsMoreBtn').onclick = () => openWsMoreMenu(q('rwsMoreBtn'), tab);

  q('restWsReqTabs').onclick = (e) => {
    const el = e.target.closest('[data-wtab]');
    if(!el) return;
    tab.requestTab = el.dataset.wtab;
    q('restWsReqTabs').querySelectorAll('.rest-tab').forEach(x => x.classList.toggle('active', x === el));
    renderWsReqSubPane(tab, rt);
    scheduleSaveWorkspace();
  };
  q('restWsRespTabs').onclick = (e) => {
    const el = e.target.closest('[data-wstab]');
    if(!el) return;
    tab.responseTab = el.dataset.wstab;
    q('restWsRespTabs').querySelectorAll('.rest-tab').forEach(x => x.classList.toggle('active', x === el));
    renderWsRightPane(tab, rt);
    scheduleSaveWorkspace();
  };

  bindRestSplitter(stage, tab);
  enhanceSelects(stage);
  renderWsReqSubPane(tab, rt);
  renderWsRightPane(tab, rt);
}

function openWsMoreMenu(anchor, tab){
  let menu = q('restWsMoreMenu');
  if(!menu){ menu = document.createElement('div'); menu.id = 'restWsMoreMenu'; menu.className = 'colmenu'; document.body.appendChild(menu); }
  menu.innerHTML = `
    <div class="item" data-wm="cookies"><span>${esc(QI18N.t('rs.manage_ck_dots'))}</span></div>
    <div class="item" data-wm="dup"><span>${esc(QI18N.t('rws.dup_ws'))}</span></div>
    <div class="sep"></div>
    <div class="item" data-wm="reset"><span>${esc(QI18N.t('rs.reset_edits'))}</span></div>
    <div class="item" data-wm="clear"><span>${esc(QI18N.t('rs.clear_cur_req'))}</span></div>`;
  const r = anchor.getBoundingClientRect();
  showRestMenu('restWsMoreMenu', menu, r.right - 180, r.bottom + 4, [anchor]);
  menu.onclick = (e) => {
    const it = e.target.closest('[data-wm]');
    if(!it) return;
    closeRestMenu('restWsMoreMenu');
    const a = it.dataset.wm;
    if(a === 'cookies') openCookieManager();
    else if(a === 'dup'){ const cp = cloneObj(tab.ws); cp.id = uid(); cp.collectionId = ''; newWsTab(cp); }
    else if(a === 'reset' && tab.originWs){ tab.ws = normalizeWsConfig(tab.originWs); tab.dirty = false; renderWsTab(q('restStage'), tab); app().renderListTabs(); }
    else if(a === 'clear'){ tab.ws = blankWS(); tab.dirty = true; renderWsTab(q('restStage'), tab); app().renderListTabs(); }
  };
}

function renderWsReqSubPane(tab, rt){
  const body = q('restWsReqBody');
  if(!body) return;
  const ws = tab.ws;
  switch(tab.requestTab){
    case 'send': renderWsComposePane(body, tab, rt); break;
    case 'params':
      renderKVEditor(body, ws.url.query, {
        modeKey: tab.key + ':wsp',
        onChange: () => {
          const u = q('rwsUrlIn');
          if(u) u.value = buildUrlFromSpec(ws.url, ws.settings.omitEqualSign);
          markDirty(tab); syncWsTabBadges(tab);
        },
        onReplace: (arr) => {
          ws.url.query = arr;
          const u = q('rwsUrlIn');
          if(u) u.value = buildUrlFromSpec(ws.url, ws.settings.omitEqualSign);
          markDirty(tab); syncWsTabBadges(tab);
        },
      });
      break;
    case 'headers':
      renderKVEditor(body, ws.headers, {
        modeKey: tab.key + ':wsh',
        isHeader: true,
        onChange: () => { markDirty(tab); syncWsTabBadges(tab); },
        onReplace: (arr) => { ws.headers = arr; markDirty(tab); syncWsTabBadges(tab); },
      });
      break;
    case 'protocols': renderWsProtocolsPane(body, tab); break;
    case 'auth': renderReqAuthPane(body, tab, ws); break;
    case 'settings': renderWsSettingsPane(body, tab); break;
  }
}

function renderWsComposePane(body, tab, rt){
  const ws = tab.ws;
  const presets = Array.isArray(ws.presets) ? ws.presets : (ws.presets = []);
  const ph = rt.draftMode === 'binary'
    ? (rt.binEnc === 'base64' ? QI18N.t('rws.msg_ph_b64') : QI18N.t('rws.msg_ph_hex'))
    : QI18N.t('rws.msg_ph_text');

  body.innerHTML = `<div class="rws-compose">
    <div class="rws-comp-bar">
      <div class="rws-seg">
        ${[['text', QI18N.t('rws.mode_text')], ['json', QI18N.t('rws.mode_json')], ['binary', QI18N.t('rws.mode_binary')]].map(([md, lbl]) => `<button type="button" class="rws-seg-btn${rt.draftMode === md ? ' on' : ''}" data-wmode="${md}">${esc(lbl)}</button>`).join('')}
      </div>
      ${rt.draftMode === 'binary' ? `<select data-qsel class="finput rws-enc-sel" id="rwsBinEnc"><option value="hex"${rt.binEnc === 'hex' ? ' selected' : ''}>Hex</option><option value="base64"${rt.binEnc === 'base64' ? ' selected' : ''}>Base64</option></select>` : ''}
      ${rt.draftMode === 'json' ? `<button type="button" class="btn sm" id="rwsFmtJsonBtn">${esc(QI18N.t('rws.fmt_json'))}</button>` : ''}
      <span class="spacer"></span>
      <button type="button" class="btn sm" id="rwsSavePresetBtn">${esc(QI18N.t('rws.preset_save'))}</button>
      <button type="button" class="btn sm primary" id="rwsSendMsgBtn" data-tip-k="Ctrl+Enter">${esc(QI18N.t('rws.send_btn'))}</button>
    </div>
    <textarea class="rest-text-ta rws-draft-ta" id="rwsDraftTa" spellcheck="false" placeholder="${esc(ph)}">${esc(rt.draftText || '')}</textarea>
    <div class="rws-ctrl-bar">
      <span class="rws-sec-lbl">${esc(QI18N.t('rws.ctrl_title'))}</span>
      <button type="button" class="btn sm" id="rwsSendPingBtn">Ping</button>
      <button type="button" class="btn sm" id="rwsSendPongBtn">Pong</button>
      <input type="number" class="finput rws-close-code" id="rwsCloseCode" value="${Number(rt.closeCode) || 1000}" min="1000" max="4999" data-tip="${esc(QI18N.t('rws.close_code_ph'))}">
      <input type="text" class="finput rws-close-reason" id="rwsCloseReason" value="${esc(rt.closeReason || '')}" placeholder="${esc(QI18N.t('rws.close_reason_ph'))}">
      <button type="button" class="btn sm" id="rwsSendCloseBtn">Close</button>
    </div>
    <div class="rws-timer-bar">
      <span class="rws-sec-lbl">${esc(QI18N.t('rws.timer_title'))}</span>
      <label class="rws-inline-lbl"><span>${esc(QI18N.t('rws.timer_interval'))}</span><input type="number" class="finput rws-num-in" id="rwsTimerInt" value="${Number(rt.timerIntervalMs) || 2000}" min="100" step="100"></label>
      <label class="rws-inline-lbl"><span>${esc(QI18N.t('rws.timer_count'))}</span><input type="number" class="finput rws-num-in" id="rwsTimerCnt" value="${Number(rt.timerCount) || 0}" min="0"></label>
      <button type="button" class="btn sm${rt.timerOn ? ' danger' : ''}" id="rwsTimerBtn">${esc(QI18N.t(rt.timerOn ? 'rws.timer_stop' : 'rws.timer_start'))}</button>
      <span class="rws-timer-prog" id="rwsTimerProg">${rt.timerOn ? esc(QI18N.t('rws.timer_progress', { sent: rt.timerSent, total: rt.timerCount || '∞' })) : ''}</span>
    </div>
    <div class="rws-presets">
      <div class="rws-sec-lbl">${esc(QI18N.t('rws.preset_title'))}</div>
      ${presets.length
        ? `<div class="rws-preset-list">${presets.map((p, i) => `<div class="rws-preset-item" data-pi="${i}">
            <span class="rest-lt-method m-ws">${esc(p.mode)}</span>
            <span class="rws-preset-name">${esc(p.name)}</span>
            <span class="rws-preset-pv">${esc(String(p.payload || '').slice(0, 60))}</span>
            <button type="button" class="btn sm" data-pact="load" data-pi="${i}">${esc(QI18N.t('rws.preset_load'))}</button>
            <button type="button" class="btn sm" data-pact="send" data-pi="${i}">${esc(QI18N.t('rws.preset_send'))}</button>
            <button type="button" class="rest-kv-del" data-pact="del" data-pi="${i}" data-tip="${esc(QI18N.t('common.delete'))}">×</button>
          </div>`).join('')}</div>`
        : `<div class="rest-form-hint">${esc(QI18N.t('rws.preset_empty'))}</div>`}
    </div>
  </div>`;

  enhanceSelects(body);
  body.querySelectorAll('[data-wmode]').forEach(b => {
    b.onclick = () => { rt.draftMode = b.dataset.wmode; renderWsComposePane(body, tab, rt); };
  });
  if(q('rwsBinEnc')) q('rwsBinEnc').onchange = (e) => { rt.binEnc = e.target.value; renderWsComposePane(body, tab, rt); };
  const ta = q('rwsDraftTa');
  ta.oninput = () => { rt.draftText = ta.value; };
  ta.addEventListener('keydown', (e) => {
    if((e.ctrlKey || e.metaKey) && e.key === 'Enter'){ e.preventDefault(); sendWsDraft(tab); }
  });
  attachVarAutocomplete(ta, () => { rt.draftText = ta.value; });

  if(q('rwsFmtJsonBtn')){
    q('rwsFmtJsonBtn').onclick = () => {
      try{
        rt.draftText = JSON.stringify(JSON.parse(ta.value || ''), null, 2);
        ta.value = rt.draftText;
      }catch(e){
        toast(QI18N.t('rws.json_invalid', { msg: e.message || String(e) }));
      }
    };
  }
  q('rwsSendMsgBtn').onclick = () => sendWsDraft(tab);
  q('rwsSendPingBtn').onclick = () => sendWsFrame(tab, { mode: 'ping', payload: rt.draftText && rt.draftText.length <= 125 ? rt.draftText : '' });
  q('rwsSendPongBtn').onclick = () => sendWsFrame(tab, { mode: 'pong', payload: rt.draftText && rt.draftText.length <= 125 ? rt.draftText : '' });
  q('rwsCloseCode').oninput = (e) => { rt.closeCode = Number(e.target.value) || 1000; };
  q('rwsCloseReason').oninput = (e) => { rt.closeReason = e.target.value; };
  q('rwsSendCloseBtn').onclick = () => sendWsFrame(tab, { mode: 'close', closeCode: Number(q('rwsCloseCode').value) || 1000, closeReason: q('rwsCloseReason').value || '' });
  q('rwsTimerInt').oninput = (e) => { rt.timerIntervalMs = Math.max(100, Number(e.target.value) || 2000); };
  q('rwsTimerCnt').oninput = (e) => { rt.timerCount = Math.max(0, Number(e.target.value) || 0); };
  q('rwsTimerBtn').onclick = () => toggleWsTimer(tab, rt);

  q('rwsSavePresetBtn').onclick = async () => {
    const name = await openInputModal(QI18N.t('rws.preset_save'), QI18N.t('rws.preset_name_lbl'), '');
    if(!name) return;
    const mode = rt.draftMode === 'binary' ? rt.binEnc : rt.draftMode;
    ws.presets.push({ id: uid(), name, mode, payload: rt.draftText || '' });
    markDirty(tab);
    syncWsTabBadges(tab);
    renderWsComposePane(body, tab, rt);
  };
  body.querySelectorAll('[data-pact]').forEach(btn => {
    btn.onclick = () => {
      const i = Number(btn.dataset.pi);
      const p = ws.presets[i];
      if(!p) return;
      const act = btn.dataset.pact;
      if(act === 'del'){
        ws.presets.splice(i, 1);
        markDirty(tab); syncWsTabBadges(tab);
        renderWsComposePane(body, tab, rt);
      } else if(act === 'load'){
        if(p.mode === 'hex' || p.mode === 'base64'){ rt.draftMode = 'binary'; rt.binEnc = p.mode; }
        else rt.draftMode = p.mode || 'text';
        rt.draftText = p.payload || '';
        renderWsComposePane(body, tab, rt);
      } else if(act === 'send'){
        const isBin = p.mode === 'hex' || p.mode === 'base64';
        sendWsFrame(tab, { mode: isBin ? 'binary' : (p.mode || 'text'), encoding: isBin ? p.mode : '', payload: p.payload || '' });
      }
    };
  });
}

function renderWsProtocolsPane(body, tab){
  const ws = tab.ws;
  const list = Array.isArray(ws.subprotocols) ? ws.subprotocols : (ws.subprotocols = []);
  body.innerHTML = `<div class="rest-form">
    <div class="rws-proto-add">
      <input class="finput u-flex1" id="rwsProtoIn" placeholder="${esc(QI18N.t('rws.proto_ph'))}">
      <button type="button" class="btn sm primary" id="rwsProtoAddBtn">${esc(QI18N.t('rws.proto_add'))}</button>
    </div>
    ${list.length
      ? `<div class="rws-proto-list">${list.map((p, i) => `<span class="rest-mode-pill">${esc(p)} <b data-wpdel="${i}" class="u-ptr">×</b></span>`).join('')}</div>`
      : `<div class="rest-form-hint">${esc(QI18N.t('rws.proto_empty'))}</div>`}
  </div>`;
  const add = () => {
    const v = (q('rwsProtoIn').value || '').trim();
    if(!v) return;
    if(!list.includes(v)) list.push(v);
    markDirty(tab); syncWsTabBadges(tab);
    renderWsProtocolsPane(body, tab);
  };
  q('rwsProtoAddBtn').onclick = add;
  q('rwsProtoIn').onkeydown = (e) => { if(e.key === 'Enter'){ e.preventDefault(); add(); } };
  body.querySelectorAll('[data-wpdel]').forEach(b => {
    b.onclick = () => { list.splice(Number(b.dataset.wpdel), 1); markDirty(tab); syncWsTabBadges(tab); renderWsProtocolsPane(body, tab); };
  });
}

function renderWsSettingsPane(body, tab){
  const s = tab.ws.settings;
  s.proxy = s.proxy || { type: 'system', value: '' };
  body.innerHTML = `<div class="rest-form">
    <div class="rest-form-row"><span class="rest-form-lbl">${esc(QI18N.t('re2.set_proxy'))}</span>
      <select data-qsel class="finput rest-form-ctrl" id="rwspProxyType">
        <option value="system"${s.proxy.type === 'system' ? ' selected' : ''}>${esc(QI18N.t('re2.set_proxy_sys'))}</option>
        <option value="debug"${s.proxy.type === 'debug' ? ' selected' : ''}>${esc(QI18N.t('re2.set_proxy_dbg'))}</option>
        <option value="none"${s.proxy.type === 'none' ? ' selected' : ''}>${esc(QI18N.t('re2.set_proxy_none'))}</option>
        <option value="custom"${s.proxy.type === 'custom' ? ' selected' : ''}>${esc(QI18N.t('re2.set_proxy_custom'))}</option>
      </select>
    </div>
    ${s.proxy.type === 'custom' ? `<div class="rest-form-row"><span class="rest-form-lbl">${esc(QI18N.t('re2.set_proxy_addr'))}</span><input class="finput rest-form-ctrl" id="rwspProxyVal" value="${esc(s.proxy.value || '')}" placeholder="http://127.0.0.1:8888"></div>` : ''}
    <div class="rest-form-row"><span class="rest-form-lbl">${esc(QI18N.t('re2.set_timeout'))}</span><input class="finput rest-form-ctrl" id="rwspTimeout" type="number" min="1000" value="${Number(s.timeoutMs) || 60000}"></div>
    <div class="rest-form-row"><label><input type="checkbox" id="rwspSsl"${s.sslVerify ? ' checked' : ''}> ${esc(QI18N.t('re2.set_ssl_lbl'))}</label></div>
    <div class="rest-form-row"><label><input type="checkbox" id="rwspCookie"${s.autoCookie ? ' checked' : ''}> ${esc(QI18N.t('re2.set_cookie_lbl'))}</label></div>
    <div class="rest-form-row"><label><input type="checkbox" id="rwspSave"${s.autoSave ? ' checked' : ''}> ${esc(QI18N.t('re2.set_autosave_lbl'))}</label></div>
    <div class="rest-form-row"><label><input type="checkbox" id="rwspId"${s.autoId ? ' checked' : ''}> ${esc(QI18N.t('re2.set_autoid_lbl'))}</label></div>
    <div class="rest-form-row"><label><input type="checkbox" id="rwspHbOn"${s.heartbeatEnabled ? ' checked' : ''}> ${esc(QI18N.t('rws.set_heartbeat'))}</label></div>
    ${s.heartbeatEnabled ? `<div class="rest-form-row"><span class="rest-form-lbl">${esc(QI18N.t('rws.set_hb_interval'))}</span><input class="finput rest-form-ctrl" id="rwspHbSec" type="number" min="1" value="${Math.max(1, Math.round((s.heartbeatIntervalMs || 30000) / 1000))}"></div>` : ''}
    <div class="rest-form-row"><label><input type="checkbox" id="rwspRcOn"${s.reconnectEnabled ? ' checked' : ''}> ${esc(QI18N.t('rws.set_reconnect'))}</label></div>
    <div class="rest-form-hint">${esc(QI18N.t('rws.set_reconnect_hint'))}</div>
    ${s.reconnectEnabled ? `
      <div class="rest-form-row"><span class="rest-form-lbl">${esc(QI18N.t('rws.set_reconnect_max'))}</span><input class="finput rest-form-ctrl" id="rwspRcMax" type="number" min="1" max="50" value="${Number(s.reconnectMaxAttempts) || 5}"></div>
      <div class="rest-form-row"><span class="rest-form-lbl">${esc(QI18N.t('rws.set_reconnect_base'))}</span><input class="finput rest-form-ctrl" id="rwspRcBase" type="number" min="100" step="100" value="${Number(s.reconnectBaseMs) || 1000}"></div>` : ''}
  </div>`;
  enhanceSelects(body);
  q('rwspProxyType').onchange = (e) => { s.proxy.type = e.target.value; markDirty(tab); renderWsTab(q('restStage'), tab); };
  if(q('rwspProxyVal')) q('rwspProxyVal').oninput = (e) => { s.proxy.value = e.target.value; markDirty(tab); };
  q('rwspTimeout').oninput = (e) => { s.timeoutMs = Math.max(1000, Number(e.target.value) || 60000); markDirty(tab); };
  q('rwspSsl').onchange = (e) => { s.sslVerify = e.target.checked; markDirty(tab); };
  q('rwspCookie').onchange = (e) => { s.autoCookie = e.target.checked; markDirty(tab); };
  q('rwspSave').onchange = (e) => { s.autoSave = e.target.checked; markDirty(tab); };
  q('rwspId').onchange = (e) => { s.autoId = e.target.checked; markDirty(tab); };
  q('rwspHbOn').onchange = (e) => { s.heartbeatEnabled = e.target.checked; markDirty(tab); syncWsTabBadges(tab); renderWsSettingsPane(body, tab); };
  if(q('rwspHbSec')) q('rwspHbSec').oninput = (e) => { s.heartbeatIntervalMs = Math.max(1, Number(e.target.value) || 30) * 1000; markDirty(tab); };
  q('rwspRcOn').onchange = (e) => { s.reconnectEnabled = e.target.checked; markDirty(tab); syncWsTabBadges(tab); renderWsSettingsPane(body, tab); };
  if(q('rwspRcMax')) q('rwspRcMax').oninput = (e) => { s.reconnectMaxAttempts = Math.max(1, Number(e.target.value) || 5); markDirty(tab); };
  if(q('rwspRcBase')) q('rwspRcBase').oninput = (e) => { s.reconnectBaseMs = Math.max(100, Number(e.target.value) || 1000); markDirty(tab); };
}

function renderWsRightPane(tab, rt){
  if(tab.responseTab === 'handshake') renderWsHandshakePane(tab, rt);
  else renderWsMessagesPane(tab, rt);
}

function renderWsMessagesPane(tab, rt){
  const body = q('restWsRespBody');
  if(!body) return;
  body.innerHTML = `<div class="ws-view">
    <div class="ws-bar">
      <div class="ws-filter-wrap"><input data-qsearch class="finput ws-filter" id="rwsFilterIn" value="${esc(rt.filter || '')}" placeholder="${esc(QI18N.t('di.ws_filter_ph'))}"></div>
      <span class="ws-bar-sep"></span>
      <button type="button" class="tb${rt.viewMode === 'chat' ? ' on' : ''}" id="rwsViewBtn" data-tip="${esc(QI18N.t(rt.viewMode === 'chat' ? 'di.ws_mode_chat' : 'di.ws_mode_list'))}">${qSvg('ic_editor_chat')}</button>
      <button type="button" class="tb${!rt.hideHeartbeat ? ' on' : ''}" id="rwsHbFilterBtn" data-tip="${esc(QI18N.t(!rt.hideHeartbeat ? 'di.ws_hb_shown' : 'di.ws_hb_hidden'))}">${qSvg('ic_editor_event')}</button>
      <button type="button" class="tb${rt.autoScroll ? ' on' : ''}" id="rwsAutoScrBtn" data-tip="${esc(QI18N.t('di.ws_auto_tip'))}">${qSvg('ui_auto_scroll')}</button>
      <button type="button" class="tb${rt.wrap ? ' on' : ''}" id="rwsWrapBtn" data-tip="${esc(QI18N.t('di.ws_wrap_tip'))}">${qSvg('ic_action_word_wrap')}</button>
      <button type="button" class="tb" id="rwsTopBtn" data-tip="${esc(QI18N.t('di.ws_top'))}">${qSvg('ui_scroll_top')}</button>
      <button type="button" class="tb" id="rwsBotBtn" data-tip="${esc(QI18N.t('di.ws_bot'))}">${qSvg('ui_scroll_bottom')}</button>
      <span class="ws-bar-sep"></span>
      <button type="button" class="btn sm" id="rwsExpJsonBtn" data-tip="${esc(QI18N.t('rws.exp_json'))}">JSON</button>
      <button type="button" class="btn sm" id="rwsExpTxtBtn" data-tip="${esc(QI18N.t('rws.exp_txt'))}">TXT</button>
      <button type="button" class="tb" id="rwsClearBtn" data-tip="${esc(QI18N.t('di.ws_clear_tip'))}">${qSvg('ic_action_clean')}</button>
      <span class="ws-stat" id="rwsMsgStat"></span>
    </div>
    <div class="ws-list${rt.viewMode === 'chat' ? ' chat' : ''}" id="rwsMsgList"></div>
  </div>`;

  q('rwsFilterIn').oninput = (e) => { rt.filter = e.target.value; renderWsMessages(tab, rt); };
  q('rwsViewBtn').onclick = () => { rt.viewMode = rt.viewMode === 'chat' ? 'list' : 'chat'; renderWsMessagesPane(tab, rt); };
  q('rwsHbFilterBtn').onclick = () => { rt.hideHeartbeat = !rt.hideHeartbeat; q('rwsHbFilterBtn').classList.toggle('on', !rt.hideHeartbeat); q('rwsHbFilterBtn').dataset.tip = QI18N.t(!rt.hideHeartbeat ? 'di.ws_hb_shown' : 'di.ws_hb_hidden'); renderWsMessages(tab, rt); };
  q('rwsAutoScrBtn').onclick = () => { rt.autoScroll = !rt.autoScroll; q('rwsAutoScrBtn').classList.toggle('on', rt.autoScroll); };
  q('rwsWrapBtn').onclick = () => { rt.wrap = !rt.wrap; q('rwsWrapBtn').classList.toggle('on', rt.wrap); renderWsMessages(tab, rt); };
  q('rwsTopBtn').onclick = () => { const el = q('rwsMsgList'); if(el) el.scrollTop = 0; };
  q('rwsBotBtn').onclick = () => { const el = q('rwsMsgList'); if(el) el.scrollTop = el.scrollHeight; };
  q('rwsClearBtn').onclick = async () => {
    await apiFetch('/api/rest/ws/clear', { method: 'POST', body: JSON.stringify({ tabKey: tab.key }) });
    rt.messages = []; rt.dropped = 0; rt.fullCache = {};
    renderWsMessages(tab, rt);
  };
  q('rwsExpJsonBtn').onclick = () => exportWsMessages(tab, rt, 'json');
  q('rwsExpTxtBtn').onclick = () => exportWsMessages(tab, rt, 'txt');

  const list = q('rwsMsgList');
  list.addEventListener('click', async (e) => {
    const item = e.target.closest('[data-seq]');
    if(!item) return;
    const seq = Number(item.dataset.seq);
    const m = rt.messages.find(x => x.seq === seq);
    if(!m) return;
    const actBtn = e.target.closest('[data-wact]');
    if(actBtn){
      e.stopPropagation();
      const act = actBtn.dataset.wact;
      if(act === 'copy'){
        const payload = await loadWsFullPayload(tab.key, rt, m);
        app().copyText(payload, QI18N.t('dw.copied_msg'));
      } else if(act === 'load'){
        const payload = await loadWsFullPayload(tab.key, rt, m);
        if(m.kind === 'binary'){ rt.draftMode = 'binary'; rt.binEnc = 'base64'; }
        else rt.draftMode = 'text';
        rt.draftText = payload;
        tab.requestTab = 'send';
        renderWsTab(q('restStage'), tab);
      } else if(act === 'resend'){
        const payload = await loadWsFullPayload(tab.key, rt, m);
        sendWsFrame(tab, { mode: m.kind === 'binary' ? 'binary' : 'text', encoding: m.kind === 'binary' ? 'base64' : '', payload });
      } else if(act === 'json'){
        if(rt.prettyJson.has(seq)) rt.prettyJson.delete(seq); else rt.prettyJson.add(seq);
        renderWsMessages(tab, rt);
      } else if(act === 'bin'){
        rt.binMode[seq] = actBtn.dataset.bmode || 'hex';
        renderWsMessages(tab, rt);
      } else if(act === 'expand'){
        if(rt.expanded.has(seq)) rt.expanded.delete(seq);
        else {
          if(m.trunc && !rt.fullCache[seq]) await loadWsFullPayload(tab.key, rt, m);
          rt.expanded.add(seq);
        }
        renderWsMessages(tab, rt);
      }
      return;
    }
    if(m.trunc && !rt.fullCache[seq]) await loadWsFullPayload(tab.key, rt, m);
    if(rt.expanded.has(seq)) rt.expanded.delete(seq); else rt.expanded.add(seq);
    renderWsMessages(tab, rt);
  });

  renderWsMessages(tab, rt);
}

async function loadWsFullPayload(tabKey, rt, m){
  if(rt.fullCache[m.seq] !== undefined) return rt.fullCache[m.seq];
  if(m.trunc){
    const res = await apiFetch('/api/rest/ws/message?tabKey=' + encodeURIComponent(tabKey) + '&seq=' + m.seq).catch(() => null);
    if(res && res.ok && res.message){
      const val = res.message.kind === 'binary' ? (res.message.rawB64 || '') : (res.message.text || '');
      rt.fullCache[m.seq] = val;
      return val;
    }
  }
  return m.kind === 'binary' ? (m.rawB64 || '') : (m.text || '');
}

function wsMsgMatches(m, kw, hideHb){
  if(hideHb && (m.kind === 'ping' || m.kind === 'pong')) return false;
  if(!kw) return true;
  const hay = (m.text || '') + ' ' + (m.kind || '') + ' ' + (m.closeReason || '') + ' ' + (m.sysEvent || '');
  return hay.toLowerCase().includes(kw);
}

function fmtWsTime(ms){
  if(!ms) return '';
  const d = new Date(ms);
  return String(d.getHours()).padStart(2,'0') + ':' + String(d.getMinutes()).padStart(2,'0') + ':' + String(d.getSeconds()).padStart(2,'0');
}

function fmtWsSysLabel(m){
  const ev = m.sysEvent || 'info';
  if(ev === 'connected') return QI18N.t('rws.sys_connected') + (m.text ? ' · ' + m.text : '');
  if(ev === 'disconnected') return QI18N.t('rws.sys_disconnected') + (m.text ? ' · ' + m.text : '');
  if(ev === 'reconnecting') return QI18N.t('rws.sys_reconnecting', { n: String(m.text || '').replace('#', '') || 1 });
  if(ev === 'error') return QI18N.t('rws.sys_error') + (m.text ? ' · ' + m.text : '');
  return m.text || ev;
}

function b64ToHex(b64){
  try{
    const bin = atob(b64 || '');
    const out = [];
    for(let i = 0; i < bin.length; i++){
      out.push(bin.charCodeAt(i).toString(16).padStart(2, '0'));
    }
    return out.join(' ');
  }catch(_){ return b64 || ''; }
}

function renderWsMsgHtml(rt, m){
  const seq = m.seq;
  if(m.kind === 'sys'){
    return `<div class="ws-chat-sys ws-item sys" data-seq="${seq}"><span class="ws-sys-pill${m.sysEvent === 'disconnected' || m.sysEvent === 'error' ? ' close' : ''}">${esc(fmtWsSysLabel(m))}<span class="ws-time">${esc(fmtWsTime(m.timeMs))}</span></span></div>`;
  }
  const dirIcon = m.dir === 'up' ? '↑' : '↓';
  const expanded = rt.expanded.has(seq);
  const full = rt.fullCache[seq];
  let displayText = '';
  let isHex = false;
  if(m.kind === 'binary'){
    const rawB64 = full !== undefined ? full : (m.rawB64 || '');
    const bm = rt.binMode[seq] || 'hex';
    if(bm === 'b64') displayText = rawB64;
    else { displayText = b64ToHex(rawB64); isHex = true; }
  } else if(m.kind === 'close'){
    displayText = `${m.closeCode || 1000}${m.closeReason ? ' ' + m.closeReason : ''}`;
  } else if(m.kind === 'ping' || m.kind === 'pong'){
    displayText = m.kind.toUpperCase() + (m.text ? ' ' + m.text : '');
  } else {
    displayText = full !== undefined ? full : (m.text || '');
    if(rt.prettyJson.has(seq)){
      try{ displayText = JSON.stringify(JSON.parse(displayText), null, 2); }catch(_){}
    }
  }
  const truncTag = m.trunc && full === undefined ? `<span class="ws-trunc">${esc(QI18N.t('di.ws_pv_6'))} (${m.fullLen}B)</span>` : '';
  const acts = `<span class="ws-acts">
    ${m.kind === 'text' ? `<button type="button" class="btn sm" data-wact="json">JSON</button>` : ''}
    ${m.kind === 'binary' ? `<button type="button" class="btn sm" data-wact="bin" data-bmode="${(rt.binMode[seq]||'hex') === 'hex' ? 'b64' : 'hex'}">${(rt.binMode[seq]||'hex') === 'hex' ? 'B64' : 'HEX'}</button>` : ''}
    ${(m.kind === 'text' || m.kind === 'binary') ? `<button type="button" class="btn sm" data-wact="load">${esc(QI18N.t('rws.load_to_composer'))}</button><button type="button" class="btn sm" data-wact="resend">${esc(QI18N.t('rws.resend_msg'))}</button>` : ''}
    <button type="button" class="btn sm" data-wact="copy">${esc(QI18N.t('common.copy'))}</button>
  </span>`;

  if(rt.viewMode === 'chat'){
    const textCls = 'ws-text ws-chat-text' + (expanded ? ' expanded' : ' clamped') + (isHex ? ' ws-hex' : '');
    return `<div class="ws-chat-row ws-item ${esc(m.dir)} ${esc(m.kind)}" data-seq="${seq}">
      <div class="ws-chat-meta">
        <span class="ws-chat-sender">${m.dir === 'up' ? 'Client' : 'Server'}</span>
        <span class="ws-time">${esc(fmtWsTime(m.timeMs))}</span>
        <span class="ws-size">${m.fullLen || 0}B</span>
        <span class="ws-chat-acts">${acts}</span>
      </div>
      <div class="ws-bubble">
        <div class="ws-bubble-body"><span class="${textCls}">${esc(displayText)}</span>${truncTag}</div>
      </div>
    </div>`;
  }
  const textCls = 'ws-text' + (rt.wrap || expanded ? ' wrap' : '') + (isHex ? ' ws-hex' : '');
  return `<div class="ws-item ${esc(m.dir)} ${esc(m.kind)}" data-seq="${seq}">
    <span class="ws-dir">${dirIcon}</span>
    <span class="ws-idx">${seq + 1}</span>
    <span class="ws-body-col"><span class="ws-body-line"><span class="${textCls}">${esc(displayText)}</span>${truncTag}</span></span>
    <span class="ws-size">${m.fullLen || 0}B</span>
    <span class="ws-time">${esc(fmtWsTime(m.timeMs))}</span>
    ${acts}
  </div>`;
}

function renderWsMessages(tab, rt){
  const list = q('rwsMsgList');
  if(!list) return;
  const kw = (rt.filter || '').trim().toLowerCase();
  const visible = rt.messages.filter(m => wsMsgMatches(m, kw, rt.hideHeartbeat));
  const stat = q('rwsMsgStat');
  if(stat) stat.textContent = `${visible.length}/${rt.messages.length}` + (rt.dropped ? ` (+${rt.dropped})` : '');
  if(!visible.length){
    list.innerHTML = `<div class="rest-empty rest-empty-pad">${esc(QI18N.t('rws.msg_empty'))}</div>`;
    return;
  }
  list.innerHTML = visible.map(m => renderWsMsgHtml(rt, m)).join('');
  if(rt.autoScroll) list.scrollTop = list.scrollHeight;
}

function appendWsMessageDom(tab, rt, msg){
  const list = q('rwsMsgList');
  if(!list) return;
  const kw = (rt.filter || '').trim().toLowerCase();
  const stat = q('rwsMsgStat');
  if(!wsMsgMatches(msg, kw, rt.hideHeartbeat)){
    if(stat) stat.textContent = `${list.querySelectorAll('[data-seq]').length}/${rt.messages.length}` + (rt.dropped ? ` (+${rt.dropped})` : '');
    return;
  }
  const empty = list.querySelector('.rest-empty');
  if(empty) empty.remove();
  list.insertAdjacentHTML('beforeend', renderWsMsgHtml(rt, msg));
  while(list.children.length > 2000){ list.firstElementChild.remove(); }
  if(stat) stat.textContent = `${list.querySelectorAll('[data-seq]').length}/${rt.messages.length}` + (rt.dropped ? ` (+${rt.dropped})` : '');
  if(rt.autoScroll) list.scrollTop = list.scrollHeight;
}

function exportWsMessages(tab, rt, fmt){
  if(!rt.messages.length){ toast(QI18N.t('rws.no_msg_export')); return; }
  const base = (tab.ws && tab.ws.name ? tab.ws.name : 'websocket').replace(/[\\/:*?"<>|]+/g, '_');
  if(fmt === 'json'){
    const content = JSON.stringify({ url: rt.url || (tab.ws && tab.ws.url && tab.ws.url.base) || '', messages: rt.messages }, null, 2);
    if(app().qingDownload) app().qingDownload(base + '.messages.json', content);
  } else {
    const lines = rt.messages.map(m => {
      const ts = fmtWsTime(m.timeMs);
      if(m.kind === 'sys') return `[${ts}] [SYS] ${fmtWsSysLabel(m)}`;
      const arrow = m.dir === 'up' ? '-->' : '<--';
      const body = m.kind === 'binary' ? (m.rawB64 || '') : (m.kind === 'close' ? `${m.closeCode || 1000} ${m.closeReason || ''}` : (m.text || ''));
      return `[${ts}] ${arrow} [${m.kind}] ${body}`;
    });
    if(app().qingDownload) app().qingDownload(base + '.messages.txt', lines.join('\n'));
  }
  toast(QI18N.t('rws.exp_ok', { n: rt.messages.length }));
}

function renderWsHandshakePane(tab, rt){
  const body = q('restWsRespBody');
  if(!body) return;
  const hs = rt.handshake;
  if(!hs){
    body.innerHTML = `<div class="rest-empty rest-empty-pad">${esc(QI18N.t('rws.hs_empty'))}</div>`;
    return;
  }
  const m = hs.metrics || {};
  const hdrRows = (pairs) => (pairs || []).map(([k, v]) => `<tr><td class="u-mono-sel">${esc(k)}</td><td class="u-mono-sel">${esc(v)}</td></tr>`).join('') || `<tr><td colspan="2" class="rest-ck-empty">—</td></tr>`;
  body.innerHTML = `<div class="rest-form rws-hs">
    <div><strong>${esc(QI18N.t('rws.hs_summary'))}</strong>
      <table class="rest-kv-table u-mt6"><tbody>
        <tr><td>Status</td><td class="u-mono-sel">${esc(hs.statusText || String(hs.statusCode || 'ERR'))}</td></tr>
        <tr><td>URL</td><td class="u-mono-sel">${esc(hs.url || rt.url || '')}</td></tr>
        <tr><td>${esc(QI18N.t('rws.hs_subproto'))}</td><td class="u-mono-sel">${esc(hs.subprotocol || '—')}</td></tr>
        <tr><td>${esc(QI18N.t('rws.hs_remote'))}</td><td class="u-mono-sel">${esc(m.remoteAddr || '—')}</td></tr>
        ${m.tlsVersion ? `<tr><td>TLS</td><td class="u-mono-sel">${esc([m.tlsVersion, m.cipherSuite, m.alpn].filter(Boolean).join(' · '))}</td></tr>` : ''}
        <tr><td>${esc(QI18N.t('rws.hs_timing'))}</td><td class="u-mono-sel">DNS ${Number(m.dnsMs||0).toFixed(1)}ms · TCP ${Number(m.connectMs||0).toFixed(1)}ms · TLS ${Number(m.tlsMs||0).toFixed(1)}ms · TTFB ${Number(m.ttfbMs||0).toFixed(1)}ms · Total ${Number(m.totalMs||0).toFixed(1)}ms</td></tr>
      </tbody></table>
    </div>
    <div><strong>${esc(QI18N.t('rws.hs_req_hdrs'))}</strong>
      <table class="rest-kv-table u-mt6"><tbody>${hdrRows(hs.reqHeaders)}</tbody></table>
    </div>
    <div><strong>${esc(QI18N.t('rws.hs_resp_hdrs'))}</strong>
      <table class="rest-kv-table u-mt6"><tbody>${hdrRows(hs.respHeaders)}</tbody></table>
    </div>
  </div>`;
}

Object.assign(_QR, {
  renderWsTab, saveWsTab, connectWsTab, disconnectWsTab, getWsTabRuntime,
  clearWsUnread, disposeWsRuntime, isWsStatusActive
});
})();
