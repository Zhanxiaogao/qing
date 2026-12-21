/* qing REST API 测试模块 —— 复用 qing 全局组件体系 */
(function(){
'use strict';
const _QR = window._QRest = window._QRest || {};
function renderApiTab(...a){ return _QR.renderApiTab.apply(this, a); }
function renderReqSubPane(...a){ return _QR.renderReqSubPane.apply(this, a); }
function renderCollectionsPane(...a){ return _QR.renderCollectionsPane.apply(this, a); }
function renderCollectionTab(...a){ return _QR.renderCollectionTab.apply(this, a); }
function renderEnvsPane(...a){ return _QR.renderEnvsPane.apply(this, a); }
function renderEnvTab(...a){ return _QR.renderEnvTab.apply(this, a); }
function bindHistoryModeSwitch(...a){ return _QR.bindHistoryModeSwitch.apply(this, a); }
function renderApiHistory(...a){ return _QR.renderApiHistory.apply(this, a); }
function openInputModal(...a){ return _QR.openInputModal.apply(this, a); }
function openSaveToCollDialog(...a){ return _QR.openSaveToCollDialog.apply(this, a); }
function openBatchSaveToCollDialog(...a){ return _QR.openBatchSaveToCollDialog.apply(this, a); }
function registerModals(...a){ return _QR.registerModals.apply(this, a); }
function renderWsTab(...a){ return _QR.renderWsTab.apply(this, a); }
function saveWsTab(...a){ return _QR.saveWsTab.apply(this, a); }
function disconnectWsTab(...a){ return _QR.disconnectWsTab.apply(this, a); }
function getWsTabRuntime(...a){ return _QR.getWsTabRuntime ? _QR.getWsTabRuntime.apply(this, a) : null; }
function clearWsUnread(...a){ return _QR.clearWsUnread ? _QR.clearWsUnread.apply(this, a) : undefined; }
function disposeWsRuntime(...a){ return _QR.disposeWsRuntime ? _QR.disposeWsRuntime.apply(this, a) : undefined; }

const REST_METHODS = ['GET','POST','PUT','PATCH','DELETE','HEAD','OPTIONS','CONNECT','TRACE'];
const DEFAULT_API_NAME = '新建请求'; // i18n-ignore: default api sentinel
const DEFAULT_WS_NAME = '新建 WebSocket'; // i18n-ignore: default ws sentinel
const ENV_TAGS = [
  { id:'unset',  get name(){ return QI18N.t('rs.color_unset'); }, color:'var(--fg3)' },
  { id:'green',  get name(){ return QI18N.t('fl.hl_green'); }, color:'#22c55e' },
  { id:'teal',   get name(){ return QI18N.t('fl.hl_teal'); }, color:'#14b8a6' },
  { id:'blue',   get name(){ return QI18N.t('fl.hl_blue'); }, color:'#3b82f6' },
  { id:'indigo', get name(){ return QI18N.t('rs.color_indigo'); }, color:'#6366f1' },
  { id:'yellow', get name(){ return QI18N.t('fl.hl_yellow'); }, color:'#eab308' },
  { id:'orange', get name(){ return QI18N.t('htmlui.acc_orange'); }, color:'#f97316' },
  { id:'purple', get name(){ return QI18N.t('htmlui.acc_purple'); }, color:'#a855f7' },
  { id:'pink',   get name(){ return QI18N.t('htmlui.acc_pink'); }, color:'#ec4899' },
  { id:'red',    get name(){ return QI18N.t('fl.hl_red'); }, color:'#ef4444' },
];
const COMMON_HEADERS = [
  'Accept','Accept-Encoding','Accept-Language','Authorization','Cache-Control',
  'Content-Type','Cookie','Host','Origin','Referer','User-Agent','X-Requested-With'
];

function enhanceSelects(root){
  if(typeof window.qsEnhance === 'function') window.qsEnhance(root);
}

const restState = {
  loaded: false,
  tabs: [],
  activeKey: '',
  collections: [],
  envData: { environments: [], activatedId: '' },
  builtins: [],
  cookies: [],
  history: [],
  historyDays: 3,
  histMode: 'capture',
  apiHistGroup: 'timeline',
  apiHistFilter: '',
  apiHistCollapsed: new Set(),
  defaults: null,
  customMethods: [],
  busyTabs: new Set(),
  respViewPrefs: (() => { try{ return JSON.parse(localStorage.getItem('qing.rest.respViewPrefs') || '{}') || {}; }catch(_){ return {}; } })(),
  respWrap: {},
  respWrapDefault: (() => { try{ return localStorage.getItem('qing.rest.respWrap.v2') === '1'; }catch(_){ return false; } })(),
  respFind: {},
  respRawView: {},
  respTabHidden: (() => { try{ return new Set(JSON.parse(localStorage.getItem('qing.rest.respTabHidden') || '[]')); }catch(_){ return new Set(); } })(),
  respBadgeHidden: (() => { try{ return new Set(JSON.parse(localStorage.getItem('qing.rest.respBadges') || '[]')); }catch(_){ return new Set(); } })(),
  respMax: false,
  kvTextMode: {},
  envTextMode: {},
  mpExpanded: {},
  docPreview: {},
  saveTimer: null,
  collExpanded: new Set(),
  collFilter: '',
  cookieFilter: '',
};

const app = () => window.QApp || {};
const esc = (s) => (app().esc ? app().esc(s) : String(s == null ? '' : s).replace(/[&<>"']/g, m => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[m])));
const toast = (m) => { if(app().toast) app().toast(m); };
const q = (id) => document.getElementById(id);

function uid(){
  if(crypto && crypto.randomUUID) return crypto.randomUUID();
  return 'id-' + Math.random().toString(36).slice(2, 10) + Date.now().toString(36);
}

async function apiFetch(url, opts){
  opts = opts || {};
  const headers = Object.assign({}, opts.headers || {});
  if(opts.method && opts.method !== 'GET' && !headers['Content-Type']){
    headers['Content-Type'] = 'application/json';
  }
  const r = await fetch(url, Object.assign({}, opts, { headers }));
  return r.json();
}

function defaultSettings(){
  return Object.assign({
    protocol: 'auto',
    proxy: { type: 'system', value: '' },
    maxRedirect: 10,
    autoSave: true,
    autoCookie: true,
    autoId: true,
    sslVerify: false,
    omitEqualSign: true,
    urlAutocomplete: true,
    timeoutMs: 60000,
  }, restState.defaults || {});
}

function isDefaultApiName(name){
  const s = String(name || '').trim();
  return !s || s === DEFAULT_API_NAME || s === QI18N.t('rs.new_req');
}

function isDefaultWsName(name){
  const s = String(name || '').trim();
  return !s || s === DEFAULT_WS_NAME || s === QI18N.t('rws.new_ws');
}

function defaultWsSettings(){
  const d = defaultSettings();
  return {
    proxy: Object.assign({ type: 'system', value: '' }, d.proxy || {}),
    autoSave: d.autoSave !== false,
    autoCookie: d.autoCookie !== false,
    autoId: d.autoId !== false,
    sslVerify: !!d.sslVerify,
    omitEqualSign: d.omitEqualSign !== false,
    urlAutocomplete: d.urlAutocomplete !== false,
    timeoutMs: d.timeoutMs || 60000,
    heartbeatEnabled: false,
    heartbeatIntervalMs: 30000,
    reconnectEnabled: false,
    reconnectMaxAttempts: 5,
    reconnectBaseMs: 1000,
    reconnectMaxMs: 30000,
  };
}

function blankWS(){
  return {
    id: uid(),
    type: 'ws',
    name: DEFAULT_WS_NAME,
    url: { base: '', fragment: '', query: [] },
    headers: [],
    subprotocols: [],
    auth: { mode: 'none' },
    settings: defaultWsSettings(),
    presets: [],
    collectionId: '',
  };
}

function normalizeWsConfig(raw){
  const b = blankWS();
  if(!raw || typeof raw !== 'object') return b;
  const ws = cloneObj(raw);
  ws.id = ws.id || b.id;
  ws.type = 'ws';
  ws.name = ws.name || DEFAULT_WS_NAME;
  ws.url = ws.url || { base: '', fragment: '', query: [] };
  ws.url.base = ws.url.base || '';
  ws.url.fragment = ws.url.fragment || '';
  ws.url.query = Array.isArray(ws.url.query) ? ws.url.query : [];
  ws.headers = Array.isArray(ws.headers) ? ws.headers : [];
  ws.subprotocols = Array.isArray(ws.subprotocols) ? ws.subprotocols.filter(Boolean).map(String) : [];
  ws.auth = Object.assign({ mode: 'none' }, ws.auth || {});
  ws.settings = Object.assign(defaultWsSettings(), ws.settings || {});
  ws.settings.proxy = Object.assign({ type: 'system', value: '' }, ws.settings.proxy || {});
  if(ws.settings.urlAutocomplete == null) ws.settings.urlAutocomplete = true;
  if(!ws.settings.heartbeatIntervalMs || ws.settings.heartbeatIntervalMs < 1000) ws.settings.heartbeatIntervalMs = 30000;
  if(!ws.settings.reconnectMaxAttempts || ws.settings.reconnectMaxAttempts < 1) ws.settings.reconnectMaxAttempts = 5;
  if(!ws.settings.reconnectBaseMs || ws.settings.reconnectBaseMs < 100) ws.settings.reconnectBaseMs = 1000;
  if(!ws.settings.reconnectMaxMs || ws.settings.reconnectMaxMs < ws.settings.reconnectBaseMs) ws.settings.reconnectMaxMs = 30000;
  ws.presets = Array.isArray(ws.presets) ? ws.presets : [];
  return ws;
}

function displayTabTitle(t){
  if(!t) return 'API';
  if(t.kind === 'env' && t.refId === 'environment-global') return QI18N.t('rs.global_vars');
  if(t.kind === 'ws'){
    const raw = t.title || (t.ws ? t.ws.name : '');
    return isDefaultWsName(raw) ? QI18N.t('rws.new_ws') : raw;
  }
  if(t.kind === 'api'){
    const raw = t.title || (t.api ? t.api.name : '');
    return isDefaultApiName(raw) ? QI18N.t('rs.new_req') : raw;
  }
  return t.title || 'API';
}

function blankAPI(){
  return {
    id: uid(),
    type: 'api',
    name: DEFAULT_API_NAME,
    method: 'GET',
    url: { base: '', fragment: '', query: [] },
    headers: [],
    showInternalHeaders: false,
    body: { mode: 'none', text: '', urlencodes: [], multiparts: [] },
    auth: { mode: 'none' },
    script: { isEnabled: false, runtime: 'auto', code: '', extracts: [] },
    documentation: { content: '' },
    settings: defaultSettings(),
    collectionId: '',
  };
}

function normalizeApiItem(raw){
  const b = blankAPI();
  if(!raw || typeof raw !== 'object') return b;
  const api = cloneObj(raw);
  api.id = api.id || b.id;
  api.type = 'api';
  api.name = api.name || DEFAULT_API_NAME;
  api.method = String(api.method || 'GET').toUpperCase();
  api.url = api.url || { base: '', fragment: '', query: [] };
  api.url.base = api.url.base || '';
  api.url.fragment = api.url.fragment || '';
  api.url.query = Array.isArray(api.url.query) ? api.url.query : [];
  api.headers = Array.isArray(api.headers) ? api.headers : [];
  api.body = Object.assign({ mode: 'none', text: '', urlencodes: [], multiparts: [] }, api.body || {});
  api.body.urlencodes = Array.isArray(api.body.urlencodes) ? api.body.urlencodes : [];
  api.body.multiparts = Array.isArray(api.body.multiparts) ? api.body.multiparts : [];
  api.auth = Object.assign({ mode: 'none' }, api.auth || {});
  api.script = Object.assign({ isEnabled: false, runtime: 'auto', code: '', extracts: [] }, api.script || {});
  api.script.extracts = Array.isArray(api.script.extracts) ? api.script.extracts : [];
  api.documentation = Object.assign({ content: '' }, api.documentation || {});
  api.settings = Object.assign(defaultSettings(), api.settings || {});
  api.settings.proxy = Object.assign({ type: 'system', value: '' }, api.settings.proxy || {});
  if(api.settings.urlAutocomplete == null) api.settings.urlAutocomplete = true;
  return api;
}

function cloneObj(o){ return JSON.parse(JSON.stringify(o)); }

async function confirmAction(title, text, danger){
  if(app().openConfirm){
    return !!(await app().openConfirm({ title, text, danger: !!danger }));
  }
  return true;
}

function placeMenu(menu, x, y){
  if(window.QUI && QUI.placeMenu){ QUI.placeMenu(menu, x, y, 8); return; }
  if(app().ctxPlace){ app().ctxPlace(menu, x, y, 8); return; }
  menu.style.left = Math.min(window.innerWidth - 200, Math.max(8, x)) + 'px';
  menu.style.top = Math.min(window.innerHeight - 240, Math.max(8, y)) + 'px';
}

const _restLayerRegistered = new Set();
const _restMenuMeta = {};

function closeRestMenu(id){
  if(app().LAYER && app().LAYER.closeById && app().LAYER.closeById(id)) return;
  const el = q(id);
  if(el) el.classList.remove('show');
  const meta = _restMenuMeta[id];
  if(meta && meta.extraIds){
    meta.extraIds.forEach(xid => { const x = q(xid); if(x) x.classList.remove('show'); });
  }
}

function showRestMenu(id, menu, x, y, anchors, extraEls){
  const extraIds = (extraEls || []).map(el => el && el.id).filter(Boolean);
  _restMenuMeta[id] = {
    extraIds,
    anchors: (anchors || []).filter(Boolean),
  };
  menu.classList.add('show');
  placeMenu(menu, x, y);
  if(app().LAYER){
    if(!_restLayerRegistered.has(id)){
      _restLayerRegistered.add(id);
      const els = [() => q(id)].concat(extraIds.map(xid => () => q(xid)));
      app().LAYER.reg({
        id,
        els,
        anchors: [() => (_restMenuMeta[id] && _restMenuMeta[id].anchors) || []],
        close: () => {
          const m = q(id);
          if(m) m.classList.remove('show');
          const xs = (_restMenuMeta[id] && _restMenuMeta[id].extraIds) || [];
          xs.forEach(xid => { const el = q(xid); if(el) el.classList.remove('show'); });
        },
      });
    }
    app().LAYER.sync();
  }
  if(app().QMENU && typeof app().QMENU.bind === 'function'){
    try{ app().QMENU.bind(menu); }catch(_){}
  }
}

function buildWorkspacePayload(){
  return JSON.stringify({
    tabs: restState.tabs.map(t => Object.assign({}, t, {
      lastResult: t.lastResult ? Object.assign({}, t.lastResult, {
        body: (t.lastResult.body || '').slice(0, 65536),
        bodyBase64: '',
      }) : null,
    })),
    activeTabKey: restState.activeKey,
    defaults: defaultSettings(),
    customMethods: restState.customMethods || [],
    historyDays: restState.historyDays || 0,
  });
}

function scheduleSaveWorkspace(){
  if(restState.saveTimer) clearTimeout(restState.saveTimer);
  restState.saveTimer = setTimeout(()=>{
    restState.saveTimer = null;
    apiFetch('/api/rest/workspace', {
      method: 'PUT',
      body: buildWorkspacePayload(),
    }).catch(()=>{});
  }, 450);
}

function flushWorkspace(){
  if(!restState.loaded || !restState.saveTimer) return;
  clearTimeout(restState.saveTimer);
  restState.saveTimer = null;
  try{
    fetch('/api/rest/workspace', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: buildWorkspacePayload(),
      keepalive: true,
    }).catch(()=>{});
  }catch(_){}
}

function syncVisibleRestSidePanes(){
  const sp = q('collPane');
  if(sp && !sp.hidden && !sp.classList.contains('pane-closing')) renderCollectionsPane();
  const ep = q('envPane');
  if(ep && !ep.hidden && !ep.classList.contains('pane-closing')) renderEnvsPane();
  const hp = q('histPane');
  if(hp && !hp.hidden && !hp.classList.contains('pane-closing') && restState.histMode === 'api') renderApiHistory();
}

// ---------- 初始化加载 ----------
async function initRest(){
  if(restState.loaded) return;
  restState.loaded = true;
  // 若启动恢复已经展开了集合/环境变量面板，先渲染骨架避免等待接口期间空白，拉完后再刷新真实数据
  syncVisibleRestSidePanes();
  try{
    const [ws, cols, envs, builtins, cookies, hist] = await Promise.all([
      apiFetch('/api/rest/workspace').catch(()=>({})),
      apiFetch('/api/rest/collections').catch(()=>({ collections: [] })),
      apiFetch('/api/rest/environments').catch(()=>({ environments: [], activatedId: '' })),
      apiFetch('/api/rest/environments/builtins').catch(()=>({ builtins: [] })),
      apiFetch('/api/rest/cookies').catch(()=>({ cookies: [] })),
      apiFetch('/api/rest/history').catch(()=>({ history: [], historyDays: 3 })),
    ]);
    restState.tabs = Array.isArray(ws.tabs) ? ws.tabs.map(t => {
      if(t.kind === 'api' && t.api) t.api = normalizeApiItem(t.api);
      if(t.kind === 'ws' && t.ws) t.ws = normalizeWsConfig(t.ws);
      return t;
    }) : [];
    restState.defaults = ws.defaults || null;
    restState.customMethods = Array.isArray(ws.customMethods) ? ws.customMethods : [];
    restState.historyDays = ws.historyDays != null ? ws.historyDays : 3;
    restState.collections = Array.isArray(cols.collections) ? cols.collections : [];
    restState.envData = envs && envs.environments ? envs : { environments: [], activatedId: '' };
    restState.builtins = Array.isArray(builtins.builtins) ? builtins.builtins : [];
    restState.cookies = Array.isArray(cookies.cookies) ? cookies.cookies : [];
    restState.history = Array.isArray(hist.history) ? hist.history : [];
  }catch(e){}

  bindHistoryModeSwitch();
  registerModals();
  if(app().renderListTabs) app().renderListTabs();
  syncVisibleRestSidePanes();
}

// ---------- 顶层 Tab 管理 ----------
function getTabs(){
  return restState.tabs.map(t => {
    if(t.kind === 'ws'){
      const rt = getWsTabRuntime(t.key);
      const wsStatus = rt ? (rt.status || 'disconnected') : 'disconnected';
      const wsActive = wsStatus === 'connected' || wsStatus === 'connecting' || wsStatus === 'reconnecting';
      return {
        key: t.key,
        rest: true,
        kind: 'ws',
        label: displayTabTitle(t),
        badge: 'WS',
        ico: '',
        dirty: !!t.dirty,
        wsStatus,
        wsActive,
        unread: rt ? (rt.unread || 0) : 0,
      };
    }
    return {
      key: t.key,
      rest: true,
      kind: t.kind,
      label: displayTabTitle(t),
      badge: t.kind === 'api' && t.api ? t.api.method : '',
      ico: t.kind === 'coll' ? qSvg('ic_action_folder_collapse', 'qi', 'width="12" height="12"') : (t.kind === 'env' ? qSvg('ic_tab_variable', 'qi', 'width="12" height="12"') : ''),
      dirty: !!t.dirty,
    };
  });
}

function findTab(key){ return restState.tabs.find(t => t.key === key); }

function newApiTab(mode, prefill){
  const api = normalizeApiItem(prefill);
  if(mode === 'raw'){
    try{
      const raw = localStorage.getItem('qing.newreq.raw') || '';
      localStorage.removeItem('qing.newreq.raw');
      if(raw){
        const parsed = parseRawHTTPText(raw);
        if(parsed) Object.assign(api, parsed);
      }
    }catch(e){}
  }
  const hasEnabledQuery = (api.url.query || []).some(x => !x.disabled && (x.key || '').trim() !== '');
  const hasBody = api.body && api.body.mode && api.body.mode !== 'none';
  const initReqTab = (hasBody && !hasEnabledQuery) ? 'body' : 'params';
  const key = 'api:' + uid();
  const tab = {
    key, kind: 'api', refId: api.collectionId ? api.id : '',
    title: !isDefaultApiName(api.name) ? api.name : (api.url.base || DEFAULT_API_NAME),
    dirty: false,
    originApi: cloneObj(api),
    api,
    requestTab: initReqTab,
    responseTab: 'body',
    fraction: 0.46,
    lastResult: null,
  };
  restState.tabs.push(tab);
  scheduleSaveWorkspace();
  if(app().setActiveListTab) app().setActiveListTab(key);
  return tab;
}

function parseRawHTTPText(raw){
  const lines = String(raw).replace(/\r\n/g, '\n').split('\n');
  if(!lines.length) return null;
  const m = lines[0].match(/^([A-Z]+)\s+(\S+)\s+HTTP\/\d/i);
  if(!m) return null;
  const headers = [];
  let i = 1;
  let host = '';
  let ct = '';
  for(; i < lines.length; i++){
    if(lines[i].trim() === ''){ i++; break; }
    const idx = lines[i].indexOf(':');
    if(idx > 0){
      const k = lines[i].slice(0, idx).trim();
      const v = lines[i].slice(idx + 1).trim();
      if(k.toLowerCase() === 'host') host = v;
      else if(k.toLowerCase() === 'content-length') continue;
      else {
        if(k.toLowerCase() === 'content-type') ct = v;
        headers.push({ key: k, value: v });
      }
    }
  }
  const body = lines.slice(i).join('\n');
  let url = m[2];
  if(!/^https?:\/\//i.test(url) && host){
    url = 'http://' + host + (url.startsWith('/') ? url : '/' + url);
  }
  const api = blankAPI();
  api.method = m[1].toUpperCase();
  api.url = splitUrlToSpec(url);
  api.headers = headers;
  if(body){
    const lowCT = ct.toLowerCase();
    if(lowCT.includes('x-www-form-urlencoded')){
      api.body = { mode: 'urlencode', urlencodes: splitUrlToSpec('?' + body).query };
    } else if(lowCT.includes('xml')){
      api.body = { mode: 'xml', text: body };
    } else if(lowCT.includes('json') || body.trim().startsWith('{') || body.trim().startsWith('[')){
      api.body = { mode: 'json', text: body };
    } else {
      api.body = { mode: ct ? 'text' : 'raw', text: body };
    }
  }
  api.name = url;
  return api;
}

function openApiFromCollection(node, collId){
  const exist = restState.tabs.find(t => t.kind === 'api' && t.refId === node.id);
  if(exist){
    if(app().setActiveListTab) app().setActiveListTab(exist.key);
    return;
  }
  const api = normalizeApiItem(node.api || blankAPI());
  api.id = node.id;
  api.name = node.name || api.name;
  api.collectionId = collId || api.collectionId || '';
  const key = 'api:' + uid();
  const hasEnabledQuery = (api.url.query || []).some(x => !x.disabled && (x.key || '').trim() !== '');
  const hasBody = api.body && api.body.mode && api.body.mode !== 'none';
  const tab = {
    key, kind: 'api', refId: node.id,
    title: api.name, dirty: false,
    originApi: cloneObj(api), api,
    requestTab: (hasBody && !hasEnabledQuery) ? 'body' : 'params',
    responseTab: 'body', fraction: 0.46, lastResult: null,
  };
  restState.tabs.push(tab);
  scheduleSaveWorkspace();
  if(app().setActiveListTab) app().setActiveListTab(key);
}

function newWsTab(prefill){
  const ws = normalizeWsConfig(prefill);
  const key = 'ws:' + uid();
  const tab = {
    key, kind: 'ws', refId: ws.collectionId ? ws.id : '',
    title: !isDefaultWsName(ws.name) ? ws.name : (ws.url.base || DEFAULT_WS_NAME),
    dirty: false,
    originWs: cloneObj(ws),
    ws,
    requestTab: 'params',
    responseTab: 'messages',
    fraction: 0.46,
  };
  restState.tabs.push(tab);
  scheduleSaveWorkspace();
  if(app().setActiveListTab) app().setActiveListTab(key);
  return tab;
}

function openWsFromCollection(node, collId){
  const exist = restState.tabs.find(t => t.kind === 'ws' && t.refId === node.id);
  if(exist){
    if(app().setActiveListTab) app().setActiveListTab(exist.key);
    return;
  }
  const ws = normalizeWsConfig(node.ws || blankWS());
  ws.id = node.id;
  ws.name = node.name || ws.name;
  ws.collectionId = collId || ws.collectionId || '';
  const key = 'ws:' + uid();
  const tab = {
    key, kind: 'ws', refId: node.id,
    title: ws.name, dirty: false,
    originWs: cloneObj(ws), ws,
    requestTab: 'params',
    responseTab: 'messages',
    fraction: 0.46,
  };
  restState.tabs.push(tab);
  scheduleSaveWorkspace();
  if(app().setActiveListTab) app().setActiveListTab(key);
}

function openCollTab(node){
  const exist = restState.tabs.find(t => t.kind === 'coll' && t.refId === node.id);
  if(exist){ if(app().setActiveListTab) app().setActiveListTab(exist.key); return; }
  const key = 'coll:' + node.id;
  restState.tabs.push({ key, kind: 'coll', refId: node.id, title: node.name, dirty: false });
  scheduleSaveWorkspace();
  if(app().setActiveListTab) app().setActiveListTab(key);
}

function openEnvTab(envId){
  const envs = restState.envData.environments || [];
  const env = envs.find(e => e.id === envId);
  if(!env) return;
  const exist = restState.tabs.find(t => t.kind === 'env' && t.refId === envId);
  if(exist){ if(app().setActiveListTab) app().setActiveListTab(exist.key); return; }
  const key = 'env:' + envId;
  restState.tabs.push({ key, kind: 'env', refId: envId, title: env.id === 'environment-global' ? QI18N.t('rs.global_vars') : env.name, dirty: false });
  scheduleSaveWorkspace();
  if(app().setActiveListTab) app().setActiveListTab(key);
}

async function closeTab(key, skipConfirm){
  const idx = restState.tabs.findIndex(t => t.key === key);
  if(idx < 0) return;
  const tab = restState.tabs[idx];
  const isWs = tab.kind === 'ws';
  const rt = isWs ? getWsTabRuntime(key) : null;
  const wsActive = !!(rt && (rt.status === 'connected' || rt.status === 'connecting' || rt.status === 'reconnecting'));
  if(!skipConfirm && (wsActive || tab.dirty)){
    const tabDisp = displayTabTitle(tab) || QI18N.t('rl.unnamed');
    let msg = QI18N.t('rs.close_tab_dirty_cfm', { title: tabDisp });
    if(wsActive && tab.dirty) msg = QI18N.t('rws.close_active_dirty_cfm', { title: tabDisp });
    else if(wsActive) msg = QI18N.t('rws.close_active_cfm', { title: tabDisp });
    const ok = await confirmAction(QI18N.t('rs.close_tab_title'), msg, true);
    if(!ok) return;
  }
  if(isWs){
    try{ await disconnectWsTab(key, true); }catch(_){}
    try{ disposeWsRuntime(key); }catch(_){}
  }
  restState.tabs.splice(idx, 1);
  scheduleSaveWorkspace();
  if(app().state && app().state.listTab === key){
    const next = restState.tabs[idx] || restState.tabs[idx - 1];
    app().setActiveListTab(next ? next.key : 'live');
  } else if(app().renderListTabs){
    app().renderListTabs();
  }
}

async function fetchFullFlowForRest(f){
  if(!f) return null;
  const source = app().flowSource ? app().flowSource(f) : '';
  let fullFlow = f;
  if(f.id && (!f.reqHeaders || f.reqBody === undefined) && app().flowApiBase && app().state && app().state.coreOnline){
    try{
      const r = await fetch(app().flowApiBase(f.id, source));
      if(r.ok){
        const fetched = await r.json();
        if(fetched && fetched.id) fullFlow = fetched;
      }
    }catch(_){}
  }
  return { batchId: source || '', flow: fullFlow };
}

async function composeFromFlow(f){
  if(!f) return;
  try{
    const info = await fetchFullFlowForRest(f);
    const res = await apiFetch('/api/rest/from-flow', {
      method: 'POST',
      body: JSON.stringify({ id: f.id || '', batchId: info.batchId, flow: info.flow }),
    });
    if(res && res.ok && res.kind === 'ws' && res.ws){
      newWsTab(res.ws);
      return;
    }
    if(res && res.ok && res.api){
      newApiTab('http', res.api);
      return;
    }
    toast((res && res.error) || QI18N.t('rs.compose_fail'));
  }catch(e){
    toast(QI18N.t('rs.compose_fail'));
  }
}

async function convertFlowToRestApi(f){
  const info = await fetchFullFlowForRest(f);
  const res = await apiFetch('/api/rest/from-flow', {
    method: 'POST',
    body: JSON.stringify({ id: f.id || '', batchId: info.batchId, flow: info.flow }),
  });
  if(res && res.ok && res.kind === 'ws' && res.ws) return normalizeWsConfig(res.ws);
  if(res && res.ok && res.api) return normalizeApiItem(res.api);
  throw new Error((res && res.error) || QI18N.t('rs.read_flow_fail'));
}

async function saveFlowToCollection(f){
  if(!f) return;
  try{
    const api = await convertFlowToRestApi(f);
    openSaveToCollDialog(api, null);
  }catch(e){
    toast((e && e.message) || QI18N.t('rs.read_flow_fail'));
  }
}

async function saveFlowsToCollection(flows){
  const list = (Array.isArray(flows) ? flows : []).filter(Boolean);
  if(!list.length) return;
  if(list.length === 1){ return saveFlowToCollection(list[0]); }
  return openBatchSaveToCollDialog(list, convertFlowToRestApi);
}

async function importCurlText(text){
  try{
    const res = await apiFetch('/api/rest/curl/parse', {
      method: 'POST',
      body: JSON.stringify({ curl: text }),
    });
    if(res && res.ok && res.api){
      newApiTab('http', res.api);
      toast(QI18N.t('rs.curl_imported'));
      return true;
    }
    toast((res && res.error) || QI18N.t('rs.curl_parse_fail'));
  }catch(e){ toast(QI18N.t('rs.curl_parse_fail')); }
  return false;
}

async function importFromClipboardForTabBar(){
  try{
    const txt = await navigator.clipboard.readText();
    if(/^curl(\.exe)?\s+/i.test(txt.trim())){
      await importCurlText(txt);
    } else if(/^[A-Z]{3,7}\s+\S+\s+HTTP\/\d/i.test(txt.trim())){
      localStorage.setItem('qing.newreq.raw', txt);
      newApiTab('raw');
    } else {
      toast(QI18N.t('rs.clip_no_curl_blank'));
      newApiTab('http');
    }
  }catch(err){
    newApiTab('http');
  }
}

function openNewTabMenu(anchor, x, y){
  let menu = q('restNewTabMenu');
  if(!menu){
    menu = document.createElement('div');
    menu.id = 'restNewTabMenu';
    menu.className = 'colmenu';
    document.body.appendChild(menu);
  }
  menu.innerHTML = `
    <div class="item" data-nt="http"><span>${esc(QI18N.t('rws.menu_new_http'))}</span><span class="sc">Ctrl+T</span></div>
    <div class="item" data-nt="ws"><span>${esc(QI18N.t('rws.menu_new_ws'))}</span><span class="sc">Shift+Ctrl+T</span></div>
    <div class="item" data-nt="raw"><span>${esc(QI18N.t('rws.menu_new_raw'))}</span></div>
    <div class="sep"></div>
    <div class="item" data-nt="clip"><span>${esc(QI18N.t('rws.menu_from_clip'))}</span></div>`;
  showRestMenu('restNewTabMenu', menu, x, y, [anchor]);
  menu.onclick = async (e) => {
    const it = e.target.closest('[data-nt]');
    if(!it) return;
    closeRestMenu('restNewTabMenu');
    const a = it.dataset.nt;
    if(a === 'http') newApiTab('http');
    else if(a === 'ws') newWsTab();
    else if(a === 'raw') newApiTab('raw');
    else if(a === 'clip') await importFromClipboardForTabBar();
  };
}

function bindTabBarExtras(){
  const addBtn = q('btnNewApiTab');
  if(addBtn){
    addBtn.onclick = () => newApiTab('http');
    addBtn.oncontextmenu = (e) => {
      e.preventDefault(); e.stopPropagation();
      openNewTabMenu(addBtn, e.clientX, e.clientY);
    };
  }
  renderEnvSwitcher();
}

function renderEnvSwitcher(){
  const host = q('restEnvSwitch');
  if(!host) return;
  const envs = restState.envData.environments || [];
  const act = envs.find(e => e.id === restState.envData.activatedId && e.id !== 'environment-global');
  const tag = act ? (ENV_TAGS.find(t => t.id === act.tag) || ENV_TAGS[0]) : ENV_TAGS[0];
  const envDotHtml = `<span class="rest-env-dot" style="background:${act ? tag.color : 'var(--fg3)'}"></span>`; // ssot-allow: 动态环境标签色
  host.innerHTML = `<button class="rest-env-btn" id="restEnvBtn" type="button" data-tip="${esc(QI18N.t('rs.env_switch_tip'))}">
    ${envDotHtml}
    <span class="rest-env-name">${esc(act ? act.name : QI18N.t('rs.no_env'))}</span>
    <span class="u-op6">▾</span>
  </button>`;
  q('restEnvBtn').onclick = () => openEnvSwitchMenu(q('restEnvBtn'));
}

function openEnvSwitchMenu(anchor){
  let menu = q('restEnvMenu');
  if(!menu){
    menu = document.createElement('div');
    menu.id = 'restEnvMenu';
    menu.className = 'colmenu';
    document.body.appendChild(menu);
  }
  const envs = (restState.envData.environments || []).filter(e => e.id !== 'environment-global');
  const actId = restState.envData.activatedId || '';
  const envSc = (window.QSC && typeof QSC.getText === 'function') ? (QSC.getText('view.envs') || 'F3') : 'F3';
  menu.innerHTML = `
    <div class="item${!actId ? ' on' : ''}" data-eid=""><span>${esc(QI18N.t('rs.no_env'))}</span></div>
    ${envs.map(e => {
      const tag = ENV_TAGS.find(t => t.id === e.tag) || ENV_TAGS[0];
      return `<div class="item${actId === e.id ? ' on' : ''}" data-eid="${esc(e.id)}"><span class="rest-env-dot" style="background:${tag.color}"></span><span>${esc(e.name)}</span></div>`; // ssot-allow: dynamic env tag color
    }).join('')}
    <div class="sep"></div>
    <div class="rest-env-tip">${esc(QI18N.t('rs.env_hint'))}</div>
    <div class="item" data-eid="__global__"><span>${esc(QI18N.t('rs.manage_global_vars'))}</span></div>
    <div class="item" data-eid="__manage__"><span>${esc(QI18N.t('rs.open_env_pane', { key: envSc }))}</span></div>`;

  const r = anchor.getBoundingClientRect();
  showRestMenu('restEnvMenu', menu, r.right - 190, r.bottom + 4, [anchor]);
  menu.onclick = async (e) => {
    const it = e.target.closest('[data-eid]');
    if(!it) return;
    closeRestMenu('restEnvMenu');
    const id = it.dataset.eid;
    if(id === '__global__'){ openEnvTab('environment-global'); return; }
    if(id === '__manage__'){ if(app().toggleEnvsPane) app().toggleEnvsPane(true); return; }
    const res = await apiFetch('/api/rest/environments/activate', { method:'POST', body: JSON.stringify({ id }) });
    if(res && res.ok){
      restState.envData = res.data;
      renderEnvSwitcher();
      renderEnvsPane();
    }
  };
}

// ---------- URL <-> Query 安全双向解析 ----------
function safeDecode(s){ try{ return decodeURIComponent(String(s).replace(/\+/g, ' ')); }catch(e){ return s; } }

function safeQueryEncode(s){
  // 保护 <<var>> 与 {{var}} 占位符不被百分号编码，同时转义 &, #, =, % 等破坏 URL 结构的字符
  return String(s == null ? '' : s).replace(/(<<[^<>]+>>|\{\{[^{}]+\}\})|([^<<>{}]+)/g, (_, tok, plain) => {
    if(tok) return tok;
    return String(plain).replace(/%/g, '%25').replace(/&/g, '%26').replace(/#/g, '%23').replace(/=/g, '%3D').replace(/\s/g, '%20');
  });
}

function splitUrlToSpec(raw){
  let s = String(raw || '').trim();
  let frag = '';
  const hi = s.indexOf('#');
  if(hi >= 0){ frag = s.slice(hi + 1); s = s.slice(0, hi); }
  const query = [];
  const qi = s.indexOf('?');
  if(qi >= 0){
    const qStr = s.slice(qi + 1);
    s = s.slice(0, qi);
    qStr.split('&').forEach(p => {
      if(!p) return;
      const eq = p.indexOf('=');
      if(eq < 0) query.push({ key: safeDecode(p), value: '' });
      else query.push({ key: safeDecode(p.slice(0, eq)), value: safeDecode(p.slice(eq + 1)) });
    });
  }
  return { base: s, fragment: frag, query };
}

function buildUrlFromSpec(u, omitEq){
  if(!u) return '';
  let out = u.base || '';
  const qs = (u.query || []).filter(x => !x.disabled && (x.key || '').trim() !== '').map(x => {
    const k = safeQueryEncode(x.key);
    const v = safeQueryEncode(x.value || '');
    if(!v && omitEq) return k;
    return k + '=' + v;
  });
  if(qs.length) out += (out.includes('?') ? '&' : '?') + qs.join('&');
  if(u.fragment) out += '#' + u.fragment;
  return out;
}

function activeTab(){ return findTab(restState.activeKey); }

function isSettingsModified(s){
  const d = defaultSettings();
  return s.protocol !== d.protocol ||
    (s.proxy && s.proxy.type) !== (d.proxy && d.proxy.type) ||
    (s.proxy && s.proxy.type === 'custom' && (s.proxy.value || '') !== (d.proxy.value || '')) ||
    s.maxRedirect !== d.maxRedirect ||
    s.timeoutMs !== d.timeoutMs ||
    !!s.sslVerify !== !!d.sslVerify ||
    !!s.autoCookie !== !!d.autoCookie ||
    !!s.autoSave !== !!d.autoSave ||
    !!s.autoId !== !!d.autoId ||
    !!s.omitEqualSign !== !!d.omitEqualSign ||
    (s.urlAutocomplete !== false) !== (d.urlAutocomplete !== false);
}

// REST 内部页签的底部横条：请求/响应两侧同一套几何（左右内缩 8px）。
function syncRestReqIndicator(animate){
  const box = q('restReqTabs');
  if(box && typeof syncTabIndicator === 'function'){
    syncTabIndicator(box, { variant:'bar', activeSel:'.rest-tab.active', keyAttr:'data-rtab', barH:2.5, insetX:8, animate:!!animate });
  }
}
function syncRestRespIndicator(animate){
  const box = q('restRespTabs');
  if(box && typeof syncTabIndicator === 'function'){
    syncTabIndicator(box, { variant:'bar', activeSel:'.rest-tab.active', keyAttr:'data-stab', barH:2.5, insetX:8, animate:!!animate });
  }
}

function syncReqTabBadges(tab){
  const box = q('restReqTabs');
  if(!box || !tab || !tab.api) return;
  const api = tab.api;
  const qCnt = (api.url.query || []).filter(x => !x.disabled && (x.key || '').trim() !== '').length;
  const hCnt = (api.headers || []).filter(x => !x.disabled && !x.internal && (x.key || '').trim() !== '').length;
  const hasBody = api.body && api.body.mode && api.body.mode !== 'none';
  const hasAuth = api.auth && api.auth.mode && api.auth.mode !== 'none';
  const scCnt = (api.script && api.script.extracts || []).filter(x => x.enabled).length;
  const setMod = isSettingsModified(api.settings || {});

  const map = {
    params: qCnt ? `<span class="cnt">(${qCnt})</span>` : '',
    headers: hCnt ? `<span class="cnt">(${hCnt})</span>` : '',
    body: hasBody ? `<span class="dot"></span>` : '',
    auth: hasAuth ? `<span class="dot"></span>` : '',
    script: (scCnt || (api.script && api.script.isEnabled)) ? (scCnt ? `<span class="cnt">(${scCnt})</span>` : `<span class="dot"></span>`) : '',
    doc: (api.documentation && api.documentation.content) ? `<span class="dot"></span>` : '',
    settings: setMod ? `<span class="dot"></span>` : '',
  };
  box.querySelectorAll('[data-rtab]').forEach(el => {
    const id = el.dataset.rtab;
    const badge = el.querySelector('.rest-tab-badge');
    if(badge && id in map) badge.innerHTML = map[id];
  });
  syncRestReqIndicator(false);
}

function markDirty(tab){
  if(!tab) return;
  tab.dirty = true;
  if(tab.kind === 'api' && tab.api){
    tab.title = !isDefaultApiName(tab.api.name) ? tab.api.name : (tab.api.url.base || DEFAULT_API_NAME);
    syncReqTabBadges(tab);
  } else if(tab.kind === 'ws' && tab.ws){
    tab.title = !isDefaultWsName(tab.ws.name) ? tab.ws.name : (tab.ws.url.base || DEFAULT_WS_NAME);
  }
  if(app().renderListTabs) app().renderListTabs();
  scheduleSaveWorkspace();
}

function activateTab(key){
  restState.activeKey = key;
  const stage = q('restStage');
  if(!stage) return;
  const tab = findTab(key);
  if(!tab){ stage.innerHTML = ''; return; }
  if(tab.kind === 'api') renderApiTab(stage, tab);
  else if(tab.kind === 'ws'){ clearWsUnread(key); renderWsTab(stage, tab); }
  else if(tab.kind === 'coll') renderCollectionTab(stage, tab);
  else if(tab.kind === 'env') renderEnvTab(stage, tab);
}

function onLayoutChange(layout){
  const sp = document.querySelector('#restStage .rest-split');
  if(sp) sp.dataset.layout = layout === 'vertical' ? 'vertical' : 'horizontal';
}

// ---------- 环境变量实时计算、自动补全与悬浮预览 ----------
function getEffectiveVarsDetail(){
  const envs = restState.envData.environments || [];
  const globalEnv = envs.find(e => e.id === 'environment-global');
  const activeEnv = envs.find(e => e.id === restState.envData.activatedId && e.id !== 'environment-global');
  const map = new Map();
  if(globalEnv){
    (globalEnv.variables || []).filter(v => v.enabled && v.name).forEach(v => {
      map.set(v.name, { name: v.name, value: v.value || '', secret: !!v.secret, source: QI18N.t('rs.global_vars'), envId: globalEnv.id });
    });
  }
  if(activeEnv){
    (activeEnv.variables || []).filter(v => v.enabled && v.name).forEach(v => {
      map.set(v.name, { name: v.name, value: v.value || '', secret: !!v.secret, source: activeEnv.name, envId: activeEnv.id });
    });
  }
  (restState.builtins || []).forEach(b => {
    if(!map.has(b.name)){
      map.set(b.name, { name: b.name, value: b.example || b.desc, secret: false, source: QI18N.t('rs.builtin_var_src'), builtin: true });
    }
  });
  return map;
}

function getEffectiveVarsMap(){
  const detail = getEffectiveVarsDetail();
  const out = [];
  for(const item of detail.values()) out.push(item);
  return out;
}

function resolveVarsInText(str){
  const detail = getEffectiveVarsDetail();
  return String(str || '').replace(/<<([^<>]+)>>|\{\{([^{}]+)\}\}/g, (full, a, b) => {
    const key = (a || b || '').trim();
    const hit = detail.get(key);
    return hit ? (hit.secret ? '••••••' : hit.value) : full;
  });
}

let _varPopAnchor = null;
let _varPopDismissBound = false;

function bindVarPopDismiss(){
  if(_varPopDismissBound) return;
  _varPopDismissBound = true;
  const isVarPopOpen = () => {
    const pop = q('restVarPop');
    return !!(pop && pop.style.display !== 'none');
  };
  document.addEventListener('pointerdown', (e) => {
    const pop = q('restVarPop');
    if(!pop || pop.style.display === 'none') return;
    if(pop.contains(e.target) || (_varPopAnchor && _varPopAnchor.contains(e.target))) return;
    hideVarPreview();
  }, true);
  if(window.LAYER && typeof LAYER.regEsc === 'function'){
    LAYER.regEsc({
      id: 'restVarPop',
      priority: 94,
      isOpen: isVarPopOpen,
      onEscape: hideVarPreview
    });
  } else {
    document.addEventListener('keydown', (e) => {
      if(e.key !== 'Escape' || !isVarPopOpen()) return;
      hideVarPreview();
    }, true);
  }
  if(window.LAYER && typeof LAYER.bindTransientGuard === 'function'){
    LAYER.bindTransientGuard({
      isOpen: isVarPopOpen,
      contains: (target, path) => {
        const pop = q('restVarPop');
        return !!(pop && ((path && path.indexOf(pop) >= 0) || (target && pop.contains(target))));
      },
      onDismiss: hideVarPreview,
      closeOnBlur: false
    });
  }
}

function hideVarPreview(){
  _varPopAnchor = null;
  const pop = q('restVarPop');
  if(!pop) return;
  if(window.QMOTION) QMOTION.leaveStyle(pop, 'menu', () => { pop.style.display = 'none'; });
  else pop.style.display = 'none';
}

function showVarPreviewAtCaret(inputEl){
  const val = inputEl.value || '';
  const pos = inputEl.selectionStart != null ? inputEl.selectionStart : -1;
  if(pos < 0){ hideVarPreview(); return; }
  const re = /<<([^<>\s]+)>>|\{\{([^{}\s]+)\}\}/g;
  let m, hitName = '';
  while((m = re.exec(val)) !== null){
    if(pos >= m.index && pos <= m.index + m[0].length){
      hitName = (m[1] || m[2] || '').trim();
      break;
    }
  }
  if(!hitName){ hideVarPreview(); return; }

  let pop = q('restVarPop');
  if(!pop){
    pop = document.createElement('div');
    pop.id = 'restVarPop';
    pop.className = 'rest-var-pop';
    document.body.appendChild(pop);
  }
  bindVarPopDismiss();
  _varPopAnchor = inputEl;
  const detail = getEffectiveVarsDetail();
  const info = detail.get(hitName);
  if(info){
    const emptyStr = QI18N.t('rs.empty_str');
    const displayVal = info.secret ? '••••••••' : (info.value || emptyStr);
    pop.innerHTML = `
      <div class="vp-head"><span>${esc(hitName)}</span><span class="rest-kv-tag">${esc(info.source)}</span></div>
      <div class="vp-val" id="vpValText">${esc(displayVal)}</div>
      ${info.secret ? `<button class="btn sm" id="vpRevealBtn" type="button">${esc(QI18N.t('rs.reveal_val'))}</button>` : ''}`;
    if(q('vpRevealBtn')){
      q('vpRevealBtn').onclick = () => {
        q('vpValText').textContent = info.value || emptyStr;
        q('vpRevealBtn').remove();
      };
    }
  } else {
    const actEnv = (restState.envData.environments || []).find(e => e.id === restState.envData.activatedId && e.id !== 'environment-global');
    pop.innerHTML = `
      <div class="vp-head"><span class="vp-miss">${esc(QI18N.t('rs.var_undefined'))}</span><span>${esc(hitName)}</span></div>
      <div class="rest-form-hint">${esc(QI18N.t('rs.var_undefined_hint'))}</div>
      <div class="u-row-6-wrap">
        ${actEnv ? `<button class="btn sm primary" id="vpAddAct" type="button">${esc(QI18N.t('rs.add_to_env', { name: actEnv.name }))}</button>` : ''}
        <button class="btn sm" id="vpAddGlobal" type="button">${esc(QI18N.t('rs.add_to_global'))}</button>
      </div>`;
    const addTo = async (envId) => {
      hideVarPreview();
      const v = await openInputModal(QI18N.t('rs.new_var_title', { name: hitName }), QI18N.t('rs.col_var_val'), '');
      if(v === null) return;
      const target = (restState.envData.environments || []).find(e => e.id === envId);
      if(!target) return;
      target.variables = target.variables || [];
      target.variables.push({ name: hitName, value: v, enabled: true, secret: false });
      const res = await apiFetch('/api/rest/environments', { method:'PUT', body: JSON.stringify(restState.envData) });
      if(res && res.ok){ restState.envData = res.data; toast(QI18N.t('rs.var_added', { name: hitName })); }
    };
    if(q('vpAddAct')) q('vpAddAct').onclick = () => addTo(actEnv.id);
    if(q('vpAddGlobal')) q('vpAddGlobal').onclick = () => addTo('environment-global');
  }
  const r = inputEl.getBoundingClientRect();
  if(window.QMOTION) QMOTION.cancelLeave(pop);
  pop.style.left = Math.min(window.innerWidth - 360, Math.max(8, r.left)) + 'px';
  pop.style.top = Math.min(window.innerHeight - 140, r.bottom + 4) + 'px';
  pop.style.display = 'flex';
}

function attachVarAutocomplete(inputEl, onChange){
  if(!inputEl || inputEl._acBound) return;
  inputEl._acBound = true;
  let selIdx = 0;
  let items = [];
  let tokenStart = -1;

  const getMenu = () => {
    let m = q('restAcMenu');
    if(!m){ m = document.createElement('div'); m.id = 'restAcMenu'; m.className = 'rest-ac-menu'; document.body.appendChild(m); }
    return m;
  };
  const close = () => {
    const m = q('restAcMenu');
    if(m){
      if(window.QMOTION) QMOTION.leaveStyle(m, 'menu', () => { m.style.display = 'none'; });
      else m.style.display = 'none';
    }
    items = []; tokenStart = -1;
  };

  const applyPick = (idx) => {
    const it = items[idx];
    if(!it) return;
    if(it.isUrl){
      inputEl.value = it.name;
      close();
      if(onChange) onChange();
      return;
    }
    const pos = inputEl.selectionStart || 0;
    const val = inputEl.value;
    const before = val.slice(0, tokenStart) + '<<' + it.name + '>>';
    const after = val.slice(pos);
    inputEl.value = before + after;
    inputEl.setSelectionRange(before.length, before.length);
    close();
    if(onChange) onChange();
  };

  const renderMenu = () => {
    const m = getMenu();
    if(!items.length){ close(); return; }
    const r = inputEl.getBoundingClientRect();
    if(window.QMOTION) QMOTION.cancelLeave(m);
    m.style.left = Math.min(window.innerWidth - 300, Math.max(8, r.left)) + 'px';
    m.style.top = Math.min(window.innerHeight - 250, r.bottom + 2) + 'px';
    m.style.display = 'block';
    m.innerHTML = items.map((it, i) => `
      <div class="rest-ac-item${i === selIdx ? ' active' : ''}" data-aci="${i}">
        <span class="rest-ac-k">${it.isUrl ? esc(it.name) : `&lt;&lt;${esc(it.name)}&gt;&gt;`}</span>
        <span class="rest-ac-v">${esc(it.isUrl ? it.source : (it.secret ? '••••••' : (it.value || it.source)))}</span>
      </div>`).join('');
    m.querySelectorAll('[data-aci]').forEach(el => {
      el.onmousedown = (e) => { e.preventDefault(); applyPick(Number(el.dataset.aci)); };
    });
  };

  inputEl.addEventListener('input', () => {
    const pos = inputEl.selectionStart || 0;
    const head = inputEl.value.slice(0, pos);
    const hit = head.match(/(<<|\{\{)([^<>{}\s]*)$/);
    if(!hit){ close(); showVarPreviewAtCaret(inputEl); return; }
    hideVarPreview();
    tokenStart = hit.index;
    const kw = hit[2].toLowerCase();
    items = getEffectiveVarsMap().filter(v => v.name.toLowerCase().includes(kw)).slice(0, 20);
    selIdx = 0;
    renderMenu();
  });

  inputEl.addEventListener('click', () => showVarPreviewAtCaret(inputEl));
  inputEl.addEventListener('keyup', (e) => {
    if(!['ArrowUp','ArrowDown','Enter','Escape'].includes(e.key)) showVarPreviewAtCaret(inputEl);
  });

  inputEl.addEventListener('keydown', (e) => {
    if(!items.length) return;
    if(e.key === 'ArrowDown'){ e.preventDefault(); selIdx = (selIdx + 1) % items.length; renderMenu(); }
    else if(e.key === 'ArrowUp'){ e.preventDefault(); selIdx = (selIdx - 1 + items.length) % items.length; renderMenu(); }
    else if(e.key === 'Enter' || e.key === 'Tab'){ e.preventDefault(); applyPick(selIdx); }
    else if(e.key === 'Escape'){ close(); }
  });
  inputEl.addEventListener('blur', () => setTimeout(() => { close(); hideVarPreview(); }, 180));
}

function collectUrlCandidates(kw){
  const seen = new Set();
  const out = [];
  const push = (u, src) => {
    const clean = String(u || '').trim();
    if(!clean || seen.has(clean)) return;
    if(kw && !clean.toLowerCase().includes(kw)) return;
    seen.add(clean);
    out.push({ isUrl: true, name: clean, source: src });
  };
  (restState.history || []).slice(0, 25).forEach(h => push(h.url, QI18N.t('rs.url_src_hist', { method: h.method || 'GET' })));
  const walkCol = (nodes) => {
    (nodes || []).forEach(n => {
      if(n.type === 'api' && n.api && n.api.url && n.api.url.base){
        push(buildUrlFromSpec(n.api.url, true), n.name || QI18N.t('menu.view.collections'));
      } else if(n.type === 'ws' && n.ws && n.ws.url && n.ws.url.base){
        push(buildUrlFromSpec(n.ws.url, true), n.name || QI18N.t('menu.view.collections'));
      }
      if(n.items) walkCol(n.items);
    });
  };
  walkCol(restState.collections);
  return out.slice(0, 14);
}

function attachUrlAutocomplete(urlIn, tab){
  if(!urlIn || urlIn._urlAcBound) return;
  urlIn._urlAcBound = true;
  const openSuggest = async () => {
    if(tab.api && tab.api.settings && tab.api.settings.urlAutocomplete === false) return;
    const val = urlIn.value || '';
    if(/(<<|\{\{)[^<>{}\s]*$/.test(val.slice(0, urlIn.selectionStart || 0))) return;
    const kw = val.trim().toLowerCase();
    const list = collectUrlCandidates(kw);
    try{
      if(navigator.clipboard && navigator.clipboard.readText){
        const clip = (await navigator.clipboard.readText() || '').trim();
        if(/^https?:\/\/\S+$/i.test(clip) && !list.some(x => x.name === clip)){
          if(!kw || clip.toLowerCase().includes(kw)){
            list.unshift({ isUrl: true, name: clip, source: QI18N.t('rs.url_src_clip') });
          }
        }
      }
    }catch(_){}
    if(!list.length || document.activeElement !== urlIn) return;
    let m = q('restAcMenu');
    if(!m){ m = document.createElement('div'); m.id = 'restAcMenu'; m.className = 'rest-ac-menu'; document.body.appendChild(m); }
    const r = urlIn.getBoundingClientRect();
    m.style.left = Math.min(window.innerWidth - 340, Math.max(8, r.left)) + 'px';
    m.style.top = Math.min(window.innerHeight - 260, r.bottom + 2) + 'px';
    if(window.QMOTION && typeof QMOTION.cancelLeave === 'function') QMOTION.cancelLeave(m);
    m.style.display = 'block';
    m.innerHTML = list.map((it, i) => `
      <div class="rest-ac-item" data-uac="${i}">
        <span class="rest-ac-k">${esc(it.name)}</span>
        <span class="rest-ac-v">${esc(it.source)}</span>
      </div>`).join('');
    m.querySelectorAll('[data-uac]').forEach(el => {
      el.onmousedown = (e) => {
        e.preventDefault();
        const picked = list[Number(el.dataset.uac)];
        if(!picked) return;
        urlIn.value = picked.name;
        tab.api.url = splitUrlToSpec(picked.name);
        markDirty(tab);
        if(tab.requestTab === 'params') renderReqSubPane(tab);
        m.style.display = 'none';
      };
    });
  };
  urlIn.addEventListener('focus', openSuggest);
  urlIn.addEventListener('input', () => {
    if(!urlIn.value.trim()) openSuggest();
  });
}

function refreshRestLocale(){
  renderEnvSwitcher();
  syncVisibleRestSidePanes();
  const rs = q('restStage');
  if(rs && !rs.hidden && restState.activeKey){
    activateTab(restState.activeKey);
  }
  if(restState.loaded){
    apiFetch('/api/rest/environments/builtins').then((builtins) => {
      if(builtins && Array.isArray(builtins.builtins)){
        restState.builtins = builtins.builtins;
        const cur = activeTab();
        if(rs && !rs.hidden && cur && cur.kind === 'env') renderEnvTab(rs, cur);
      }
    }).catch(()=>{});
  }
}

if(window.QI18N && typeof window.QI18N.onChange === 'function'){
  window.QI18N.onChange(() => {
    try{ refreshRestLocale(); }catch(_e){}
  });
}

Object.assign(_QR, {
  REST_METHODS, ENV_TAGS, COMMON_HEADERS, enhanceSelects, restState, app, esc, toast, q,
  uid, apiFetch, defaultSettings, blankAPI, normalizeApiItem, cloneObj, confirmAction,
  closeRestMenu, showRestMenu, scheduleSaveWorkspace, flushWorkspace, initRest,
  getTabs, findTab, newApiTab, newWsTab, parseRawHTTPText, openApiFromCollection, openWsFromCollection, openCollTab,
  openEnvTab, closeTab, composeFromFlow, saveFlowToCollection, saveFlowsToCollection, importCurlText,
  bindTabBarExtras, renderEnvSwitcher, splitUrlToSpec, buildUrlFromSpec, activeTab,
  syncRestReqIndicator, syncRestRespIndicator, syncReqTabBadges, markDirty, activateTab,
  onLayoutChange, resolveVarsInText, attachVarAutocomplete, attachUrlAutocomplete,
  isDefaultApiName, isDefaultWsName, blankWS, normalizeWsConfig, defaultWsSettings,
  displayTabTitle, refreshRestLocale
});
})();
