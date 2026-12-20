// ---------- 访问控制 / 设备 ----------
function accessControlItems(){
  return [
    { id:'__goto', t:'打开设置（代理认证与来源限制）' },
    { id:'__enable', t:'启用代理认证与来源限制', dis:true, why:'请打开设置分别配置代理认证和来源限制；此处没有统一开关' },
  ];
}
function accessControlAction(id){
  if(id === '__enable'){
    toast('请打开设置分别配置代理认证和来源限制；此处没有统一开关');
    return;
  }
  // 打开设置并滚到该分区
  try{ pushSettingsGoto('#setProxyAuthEnabled'); }catch(e){}
  openSettingsWindowIfSupported().then(()=>{
    setTimeout(()=>{
      const sec = document.getElementById('setProxyAuthEnabled');
      if(sec && sec.scrollIntoView) sec.scrollIntoView({ block:'center' });
      if(sec) sec.focus();
    }, 300);
  });
}

function deviceSubItems(){
  return [
    { id:'__qr', t:'设备二维码' },
    { id:'__sync', t:'协同控制', on:true, dis:true, why:'当前版本没有设备协同控制开关' },
    { id:'__discover', t:'设备发现', on:true, dis:true, why:'当前版本没有设备发现开关' },
  ];
}
function deviceSubAction(id){
  if(id === '__qr'){
    if(typeof openCertQR === 'function') openCertQR();
    else toast('当前环境不支持二维码弹窗');
    return;
  }
}

// ---------- 调试菜单：极速模式 / 无痕模式 ----------
// 极速模式：暂停列表 UI 实时刷新以降低高流量开销，代理与拦截规则照常运行；
// qing 的「抓包性能 → 低（约 500ms 一批）」就是同一件事，直接映射。
function toggleTurboMode(){
  const on = capturePerf === 'low';
  setCapturePerf(on ? 'high' : 'low');
  toast(on ? '已退出极速模式（列表实时刷新）' : '已进入极速模式（列表每 500ms 刷新，规则照常）');
}

// toggleIncognito 切换无痕模式。
//
// 原实现 `const next = !state.incognito` —— 而 **state 上根本没有 incognito 字段**
// （只在 menuCfgRefresh 里赋过一次，那个函数又没被调用）⇒ next 恒为 true
// ⇒ 连点两次是 false → true → true，**关不掉**。
// 现在改成：先现取内核真值，再取反提交。
function toggleIncognito(){
  return coreFetch(CORE + '/api/proxy/config', { cache:'no-store' })
    .then(r => { if(!r.ok) throw new Error('HTTP ' + r.status); return r.json(); })
    .then(j => {
      const cur = (j && typeof j.incognito === 'boolean') ? j.incognito : !!menuCfg().incognito;
      const next = !cur;
      return coreFetch(CORE + '/api/proxy/config', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ incognito: next }),
      }).then(r => { if(!r.ok) throw new Error('HTTP ' + r.status); return r.json(); }).then(jj => {
        if(jj && jj.ok === false){ toast(jj.error || '切换失败'); return; }
        if(_menuCfg) _menuCfg.incognito = next;
        state.incognito = next;
        toast(next ? '无痕模式已开启：该时段流量不写入历史' : '无痕模式已关闭');
      });
    })
    .catch(e => toast('切换失败：' + coreErrText(e)));
}

// ---------- 代理菜单 ----------
function toggleAutoDebug(){
  coreFetch(CORE + '/api/proxy/config', { cache:'no-store' })
    .then(r => { if(!r.ok) throw new Error('HTTP ' + r.status); return r.json(); })
    .then(j => {
      const cur = (j && typeof j.autoDebug === 'boolean') ? j.autoDebug : !!menuCfg().autoDebug;
      const next = !cur;
      return coreFetch(CORE + '/api/proxy/config', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ autoDebug: next }),
      }).then(r => { if(!r.ok) throw new Error('HTTP ' + r.status); return r.json(); }).then(jj => {
        if(jj && jj.ok === false){ toast(jj.error || '切换失败'); return; }
        if(_menuCfg) _menuCfg.autoDebug = next;
        const box = document.getElementById('setAutoDebug');
        if(box) box.checked = next;
        if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
        toast(next ? '已开启自动调试：下次启动自动开始抓包' : '已关闭自动调试：启动时不自动抓包');
      });
    })
    .catch(e => toast('切换失败：' + coreErrText(e)));
}

// openPortEditor 打开「修改端口号」弹窗。
//
// 走过的两条弯路（都记下来，避免以后又绕回去）：
// ① 最初：「打开设置窗 → 300ms 后 getElementById('setPort')」。但设置是独立窗口，
// 主窗口 DOM 里没有 #setPort ⇒ 静默失效。
// ② 然后：「pushSettingsGoto('#setPort') 再开窗」。仍然错 ——
// **#setPort 这个 id 全仓根本不存在**（设置面板已把「监听端口」移出，
// 改到抓包首页的「修改端口」）。goto 找不到目标，直接删 key 返回。
//
// 正确做法：主窗口本来就有专门的端口编辑弹窗 #portDlg + portDlgOpen，
// 它自带「载入当前端口 / 校验 / 未保存确认」全套，直接调即可。
function openPortEditor(){
  if(typeof portDlgOpen === 'function'){ portDlgOpen(); return; }
  toast('当前窗口不支持修改监听端口');
}

function proxyRuleAction(id){
  const n = parseInt(String(id).replace('r', ''), 10) || 1;
  coreFetch(CORE + '/api/proxy/config', {
    method:'POST', headers:{'Content-Type':'application/json'},
    body: JSON.stringify({ sysProxyRule: n }),
  }).then(r => { if(!r.ok) throw new Error('HTTP ' + r.status); return r.json(); }).then(j => {
    if(j && j.ok === false) throw new Error(j.error || '切换失败');
    if(_menuCfg) _menuCfg.sysProxyRule = n;
    toast('已切换代理规则 ' + n);
    if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
  }).catch(e => toast('切换失败：' + coreErrText(e)));
}

// toggleSysProxyLoopback 切换「配置回环」。
//
// 原实现 `const next = !(state.sysProxyLoopback !== false)` —— state 上没有该字段
// ⇒ `!(undefined !== false)` = `!(true)` = false ⇒ 连点两次是 true → false → false，
// **开不回来**。改成现取内核真值再取反。
function toggleSysProxyLoopback(){
  coreFetch(CORE + '/api/proxy/config', { cache:'no-store' })
    .then(r => { if(!r.ok) throw new Error('HTTP ' + r.status); return r.json(); })
    .then(j => {
      const cur = (j && typeof j.sysProxyLoopback === 'boolean')
        ? j.sysProxyLoopback
        : (menuCfg().sysProxyLoopback !== false);
      const next = !cur;
      return coreFetch(CORE + '/api/proxy/config', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ sysProxyLoopback: next }),
      }).then(r => { if(!r.ok) throw new Error('HTTP ' + r.status); return r.json(); }).then(j => {
        if(j && j.ok === false) throw new Error(j.error || '切换失败');
        if(_menuCfg) _menuCfg.sysProxyLoopback = next;
        state.sysProxyLoopback = next;
        toast(next ? '已开启配置回环' : '已关闭配置回环（本机地址绕过代理）');
      });
    })
    .catch(e => toast('切换失败：' + coreErrText(e)));
}

// ==================== 二级代理（独立窗口 /upstream + 纯文字统一菜单 + 浏览器页内弹窗兜底）====================
const UPSTREAM_ADD_INTENT_KEY = 'qing.upstream.add';
let _upIconMenu = null;
let _upRowMenu = null;
let _upState = {
  enabled: false,
  url: '',
  mode: 'allow',
  rules: '',
  activeId: '',
  fallbackDirect: true,
  bypassLocal: true,
  status: 'disabled',
  lastError: '',
  fallbackCount: 0,
  presets: [],
  selId: '',
  search: '',
  editingId: null,
};

function upEsc(s){
  return String(s == null ? '' : s).replace(/[&<>"']/g, c => ({ '&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;' }[c]));
}

function upParseProxyURL(raw){
  const out = { scheme:'http', host:'', port:'', user:'', pass:'' };
  const s = String(raw || '').trim();
  if(!s) return out;
  try{
    const withScheme = /^[a-z][a-z0-9+.-]*:\/\//i.test(s) ? s : ('http://' + s);
    const u = new URL(withScheme);
    const sc = String(u.protocol || 'http:').replace(/:$/, '').toLowerCase();
    out.scheme = (sc === 'http' || sc === 'https' || sc === 'socks5' || sc === 'socks5h') ? sc : 'http';
    out.host = String(u.hostname || '').replace(/^\[|\]$/g, '');
    out.port = u.port || (out.scheme === 'https' ? '443' : (out.scheme.startsWith('socks5') ? '1080' : '80'));
    out.user = decodeURIComponent(u.username || '');
    out.pass = decodeURIComponent(u.password || '');
  }catch(e){
    out.host = s;
  }
  return out;
}

function upBuildProxyURL(scheme, host, port, user, pass){
  const sc = String(scheme || 'http').trim().toLowerCase();
  const h = String(host || '').trim();
  const p = String(port || '').trim();
  if(!h) return '';
  const hostPart = (h.includes(':') && !h.startsWith('[')) ? ('[' + h + ']') : h;
  const auth = user ? (encodeURIComponent(user) + (pass ? (':' + encodeURIComponent(pass)) : '') + '@') : '';
  return sc + '://' + auth + hostPart + (p ? (':' + p) : '');
}

function upFormatAddrDisplay(raw){
  const p = upParseProxyURL(raw);
  if(!p.host) return String(raw || '');
  return (p.user ? (p.user + '@') : '') + p.host + (p.port ? (':' + p.port) : '');
}

function upEffectivePresets(presets, curUrl, curMode, curRules, activeId){
  const list = Array.isArray(presets) ? presets.filter(x => x && x.id).map(x => ({
    id: String(x.id),
    name: String(x.name || ''),
    url: String(x.url || ''),
    mode: String(x.mode || 'allow'),
    rules: String(x.rules || ''),
  })) : [];
  const u = String(curUrl || '').trim();
  if(list.length === 0 && u){
    const p = upParseProxyURL(u);
    list.push({
      id: activeId || 'up_legacy',
      name: (p.host && p.port) ? (p.host + ':' + p.port) : u,
      url: u,
      mode: curMode || 'allow',
      rules: curRules || '',
    });
  }
  return list;
}

function applyUpstreamFromCfg(payload){
  if(!payload) return;
  const cfg = payload.config || payload;
  const st = payload.upstreamStatus || (payload.state ? payload : null);
  const url = String((st && st.url) || cfg.upstreamProxy || _upState.url || '').trim();
  const mode = String(cfg.upstreamProxyMode || payload.mode || _upState.mode || 'allow');
  const rules = (typeof cfg.upstreamProxyRules === 'string') ? cfg.upstreamProxyRules : ((typeof payload.rules === 'string') ? payload.rules : _upState.rules);
  const rawPresets = Array.isArray(cfg.upstreamProxyPresets) ? cfg.upstreamProxyPresets
    : (Array.isArray(payload.presets) ? payload.presets : _upState.presets);
  const activeId = (typeof cfg.upstreamProxyActiveId === 'string') ? cfg.upstreamProxyActiveId
    : ((typeof payload.activeId === 'string') ? payload.activeId : _upState.activeId);

  const presets = upEffectivePresets(rawPresets, url, mode, rules, activeId);
  const resolvedActive = (activeId && presets.some(p => p.id === activeId))
    ? activeId
    : ((presets.find(p => p.url === url) || {}).id || '');

  const enabled = st ? !!st.enabled
    : ((typeof cfg.upstreamProxyEnabled === 'boolean') ? (cfg.upstreamProxyEnabled && !!url) : !!url);
  const statusVal = st ? String(st.state || (enabled ? 'ok' : 'disabled'))
    : (enabled ? ((_upState.status && _upState.status !== 'disabled') ? _upState.status : 'ok') : 'disabled');
  const fallbackDirect = st ? (st.fallbackDirect !== false) : (cfg.upstreamFallbackDirect !== false);
  const bypassLocal = st ? (st.bypassLocal !== false) : (cfg.upstreamBypassLocal !== false);

  _upState.enabled = enabled;
  _upState.url = url;
  _upState.mode = mode;
  _upState.rules = rules;
  _upState.presets = presets;
  _upState.activeId = resolvedActive;
  _upState.fallbackDirect = fallbackDirect;
  _upState.bypassLocal = bypassLocal;
  _upState.status = statusVal;
  _upState.lastError = st ? String(st.lastError || '') : _upState.lastError;
  _upState.fallbackCount = st ? Number(st.fallbackCount || 0) : _upState.fallbackCount;

  state.upstreamProxy = url;
  state.upstreamPresets = presets.slice();
  state.upstreamActiveId = resolvedActive;
  state.upstreamStatus = {
    enabled,
    url,
    state: statusVal,
    fallbackDirect,
    bypassLocal,
    lastError: _upState.lastError,
    fallbackCount: _upState.fallbackCount,
    failedAtMs: st ? Number(st.failedAtMs || 0) : 0,
    nextProbeAtMs: st ? Number(st.nextProbeAtMs || 0) : 0,
  };
  if(_menuCfg){
    _menuCfg.upstreamProxy = url;
    _menuCfg.upstreamProxyEnabled = enabled;
    _menuCfg.upstreamProxyPresets = presets.slice();
    _menuCfg.upstreamProxyActiveId = resolvedActive;
    _menuCfg.upstreamFallbackDirect = fallbackDirect;
    _menuCfg.upstreamBypassLocal = bypassLocal;
  }
  if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
  if(UPSTREAM_WIN || document.body.classList.contains('up-modal-open')) upRenderPage();
}

async function refreshUpstreamStatus(quiet){
  try{
    const r = await fetch(CORE + '/api/upstream/status', { cache:'no-store' });
    if(!r.ok) return null;
    const j = await r.json();
    if(j && j.ok !== false){
      applyUpstreamFromCfg(j);
      return j;
    }
  }catch(e){
    if(!quiet) toast('获取二级代理状态失败');
  }
  return null;
}

async function postUpstreamPatch(body, okMsg){
  try{
    const r = await coreFetch(CORE + '/api/proxy/config', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify(body),
    });
    const j = await r.json().catch(()=>({ ok:false, error:'HTTP ' + r.status }));
    if(!r.ok || j.ok === false){
      toast('保存失败：' + (j.error || ('HTTP ' + r.status)));
      return null;
    }
    applyUpstreamFromCfg(j);
    if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
    if(okMsg) toast(okMsg);
    return j;
  }catch(e){
    toast('操作失败：' + coreErrText(e));
    return null;
  }
}

function openUpstreamManager(wantAdd){
  if(wantAdd){
    try{ localStorage.setItem(UPSTREAM_ADD_INTENT_KEY, String(Date.now())); }catch(e){}
  }
  if(typeof window.openUpstreamWindow === 'function'){
    try{
      if(window.openUpstreamWindow()) return true;
    }catch(e){}
  }
  // 浏览器 / 纯内核模式兜底：复用同一份 #upPage 以页内弹窗展示
  upOpenModalFallback(!!wantAdd);
  return true;
}

function upCloseModalFallback(){
  document.body.classList.remove('up-modal-open');
  upRowMenuClose();
}

async function upOpenModalFallback(wantAdd){
  document.body.classList.add('up-modal-open');
  upBindPage();
  await refreshUpstreamStatus(true);
  upRenderPage();
  if(wantAdd){
    try{ localStorage.removeItem(UPSTREAM_ADD_INTENT_KEY); }catch(e){}
    upDlgOpen(null);
  }
}

async function toggleUpstreamEnabledQuick(){
  const list = _upState.presets || [];
  const url = String(_upState.url || '').trim();
  if(!_upState.enabled && !url){
    if(list.length > 0){
      await activateUpstreamPreset(list[0].id);
      return;
    }
    openUpstreamManager(true);
    return;
  }
  const next = !_upState.enabled;
  await postUpstreamPatch({ upstreamProxyEnabled: next }, next ? '二级代理已启用' : '二级代理已禁用');
}

async function activateUpstreamPreset(presetId){
  const list = _upState.presets || [];
  const p = list.find(x => x && x.id === presetId);
  if(!p) return;
  await postUpstreamPatch({
    upstreamProxy: p.url || '',
    upstreamProxyMode: p.mode || 'allow',
    upstreamProxyRules: p.rules || '',
    upstreamProxyEnabled: true,
    upstreamProxyPresets: list,
    upstreamProxyActiveId: p.id,
  }, '已启用二级代理：' + (p.name || upFormatAddrDisplay(p.url)));
}

async function retryUpstreamConnection(){
  try{
    const r = await coreFetch(CORE + '/api/upstream/retry', { method:'POST', headers:{'Content-Type':'application/json'}, body:'{}' });
    if(!r.ok) throw new Error('HTTP ' + r.status);
    const j = await r.json();
    if(j && j.status) applyUpstreamFromCfg(j.status);
    if(j && j.ok){
      toast(j.message || ('二级代理连接正常（' + (j.latencyMs || 0) + 'ms）'));
    }else{
      toast('二级代理不可达：' + ((j && j.error) || '连接失败'));
    }
  }catch(e){
    toast('检测失败：' + coreErrText(e));
  }
}

// ---------- 顶栏纸飞机右键菜单（复用 .bpmenu.rwctx，与网关 / 网速限制完全一致，无表情） ----------
function upstreamQuickMenuClose(){
  if(_upIconMenu){
    const m = _upIconMenu; _upIconMenu = null;
    if(window.QMOTION) QMOTION.leaveAndRemove(m, 'menu'); else m.remove();
  }
}

function upIconMenuHTML(){
  const item = (act, label, sc, dis) => {
    const scText = sc ? (window.QPLAT ? QPLAT.formatShortcut(sc) : sc) : '';
    return '<div class="mi' + (dis ? ' dis' : '') + '" data-a="' + act + '"><span>' + upEsc(label) + '</span><span class="sc">' + upEsc(scText) + '</span></div>';
  };
  const chk = (on) => '<span class="ctxchk">' + (on ? '✓' : '') + '</span>';
  const on = !!_upState.enabled;
  const st = _upState.status || 'disabled';
  const list = _upState.presets || [];
  let h = item('toggle', on ? '禁用' : '启用');
  h += '<div class="sep"></div>';
  if(list.length === 0){
    h += '<div class="mi dis"><span>（暂无规则）</span><span class="sc"></span></div>';
  }else{
    list.forEach((p, i) => {
      const isAct = on && (_upState.activeId ? _upState.activeId === p.id : p.url === _upState.url);
      const title = p.name || upFormatAddrDisplay(p.url) || ('规则' + (i + 1));
      h += '<div class="mi" data-upid="' + upEsc(p.id) + '">' + chk(isAct)
        + '<span>' + upEsc(title) + '</span><span class="sc"></span></div>';
    });
  }
  h += '<div class="sep"></div>';
  if(st === 'degraded' || st === 'failed'){
    h += item('retry', '立即重连检测');
  }else if(_upState.url){
    h += item('retry', '测试当前连接');
  }
  h += item('add', '添加规则');
  h += item('manage', '管理规则');
  return h;
}

function upIconMenuOpen(x, y){
  upstreamQuickMenuClose();
  const m = document.createElement('div');
  m.id = 'upIconMenu';
  m.className = 'bpmenu rwctx show';
  m.innerHTML = upIconMenuHTML();
  document.body.appendChild(m);
  _upIconMenu = m;
  ctxPlace(m, x, y, 8);
  try{ LAYER.sync(); }catch(e){}
  m.onclick = async (ev) => {
    const mi = ev.target.closest('.mi');
    if(!mi || mi.classList.contains('dis')) return;
    const pid = mi.getAttribute('data-upid');
    const act = mi.getAttribute('data-a');
    if(pid){
      const prevScroll = m.scrollTop;
      await activateUpstreamPreset(pid);
      if(_upIconMenu === m && m.isConnected){
        m.innerHTML = upIconMenuHTML();
        m.scrollTop = prevScroll;
      }
      return;
    }
    if(act === 'toggle'){
      const prevScroll = m.scrollTop;
      await toggleUpstreamEnabledQuick();
      if(_upIconMenu === m && m.isConnected){
        m.innerHTML = upIconMenuHTML();
        m.scrollTop = prevScroll;
      }
      return;
    }
    upstreamQuickMenuClose();
    if(act === 'retry') await retryUpstreamConnection();
    else if(act === 'add') openUpstreamManager(true);
    else if(act === 'manage') openUpstreamManager(false);
  };
  refreshUpstreamStatus(true).then(()=>{
    if(_upIconMenu === m){
      const prevScroll = m.scrollTop;
      m.innerHTML = upIconMenuHTML();
      ctxPlace(m, x, y, 8);
      if(prevScroll > 0) m.scrollTop = prevScroll;
    }
  });
}

function bindUpstreamQuickIcon(){
  const btn = document.getElementById('tbUpstream');
  if(btn && !btn._upBound){
    btn._upBound = true;
    btn.onclick = () => { toggleUpstreamEnabledQuick(); };
    btn.oncontextmenu = (ev) => {
      ev.preventDefault();
      upIconMenuOpen(ev.clientX, ev.clientY);
    };
  }
  if(!window.__upStatusTimer){
    window.__upStatusTimer = setInterval(()=>{
      if(document.hidden || window.__qingWinHidden) return;
      if(!_upState.enabled) return;
      refreshUpstreamStatus(true);
    }, 5000);
  }
}

// ---------- 顶栏菜单栏「代理 → 二级代理」（纯文字，无表情） ----------
function upstreamProxyItems(){
  const cfg = menuCfg();
  const list = (_upState.presets && _upState.presets.length)
    ? _upState.presets
    : upEffectivePresets(cfg.upstreamProxyPresets, cfg.upstreamProxy, cfg.upstreamProxyMode, cfg.upstreamProxyRules, cfg.upstreamProxyActiveId);
  const on = !!_upState.enabled;
  const st = _upState.status || 'disabled';
  const items = [{ id:'__none', t:'不使用', on: !on }];
  list.forEach((p, i) => {
    const isAct = on && (_upState.activeId ? _upState.activeId === p.id : p.url === _upState.url);
    items.push({ id:'__preset:' + p.id, t:(p.name || upFormatAddrDisplay(p.url) || ('规则' + (i + 1))), on: isAct });
  });
  if(st === 'degraded' || st === 'failed'){
    items.push({ id:'__retry', t:'立即重连检测' });
  }
  items.push({ id:'__add', t:'添加规则' });
  items.push({ id:'__manage', t:'管理规则' });
  return items;
}

function upstreamProxyAction(id){
  if(id === '__none'){
    postUpstreamPatch({ upstreamProxyEnabled: false }, '二级代理已禁用');
    return;
  }
  if(id === '__retry'){
    retryUpstreamConnection();
    return;
  }
  if(String(id).startsWith('__preset:')){
    activateUpstreamPreset(String(id).slice(9));
    return;
  }
  if(id === '__add'){
    openUpstreamManager(true);
    return;
  }
  openUpstreamManager(false);
}

// ---------- 独立「二级代理」窗口（/upstream）与兜底页内弹窗 ----------
async function initUpstreamWindow(){
  document.body.classList.add('upstreamwin');
  document.title = '二级代理 — qing';
  applyThemeFromLocalOrSSR();
  try{ await syncThemeFromKernel(); }catch(e){}
  qlistAttach('upRows');
  upBindPage();
  try{ await refreshUpstreamStatus(true); }catch(e){ toast('二级代理配置载入失败'); }
  upRenderPage();
  hideBootMask();
  // 消费「添加规则」意图
  try{
    const intent = localStorage.getItem(UPSTREAM_ADD_INTENT_KEY);
    if(intent){
      localStorage.removeItem(UPSTREAM_ADD_INTENT_KEY);
      if(Date.now() - Number(intent) < 15000) upDlgOpen(null);
    }
  }catch(e){}
  // 跨窗口同步 + 定期同步健康状态
  window.addEventListener('storage', (e)=>{
    if(!e) return;
    if(e.key === UPSTREAM_ADD_INTENT_KEY && e.newValue){
      try{ localStorage.removeItem(UPSTREAM_ADD_INTENT_KEY); }catch(err){}
      upDlgOpen(null);
    }else if(e.key === SYNC_KEY){
      refreshUpstreamStatus(true);
    }
  });
  if(!window.__upWinTimer){
    window.__upWinTimer = setInterval(()=>{
      if(document.hidden || window.__qingWinHidden || !_upState.enabled) return;
      refreshUpstreamStatus(true);
    }, 5000);
  }
}

function upStatusTextAndClass(isActive){
  if(!isActive || !_upState.enabled) return { text:'未启用', cls:'up-st-off', tip:'' };
  if(_upState.status === 'degraded'){
    const n = _upState.fallbackCount > 0 ? ('（已回退 ' + _upState.fallbackCount + ' 次）') : '';
    return { text:'已降级直连' + n, cls:'up-st-warn', tip:_upState.lastError || '二级代理不可达，已自动回退直连' };
  }
  if(_upState.status === 'failed'){
    return { text:'不可达', cls:'up-st-err', tip:_upState.lastError || '二级代理不可达（严格模式未降级）' };
  }
  return { text:'正常', cls:'up-st-ok', tip:'二级代理运行正常' };
}

function upRenderPage(){
  qlistAttach('upRows');
  const en = document.getElementById('upEnabled');
  const fb = document.getElementById('upFallback');
  const bl = document.getElementById('upBypassLocal');
  if(en) en.checked = !!_upState.enabled;
  if(fb) fb.checked = _upState.fallbackDirect !== false;
  if(bl) bl.checked = _upState.bypassLocal !== false;

  const tbody = document.getElementById('upRows');
  const empty = document.getElementById('upEmpty');
  if(!tbody) return;
  const kw = String(_upState.search || '').trim().toLowerCase();
  const list = (_upState.presets || []).filter(p => {
    if(!kw) return true;
    return (p.name || '').toLowerCase().includes(kw)
      || (p.url || '').toLowerCase().includes(kw)
      || (p.rules || '').toLowerCase().includes(kw);
  });

  if(list.length === 0){
    tbody.innerHTML = '';
    if(empty){
      empty.style.display = '';
      empty.textContent = kw ? '未找到匹配的二级代理规则' : '暂无二级代理规则，点击右上角「新建」或「探测本机」添加';
    }
    return;
  }
  if(empty) empty.style.display = 'none';

  tbody.innerHTML = list.map(p => {
    const parsed = upParseProxyURL(p.url);
    const isAct = _upState.enabled && (_upState.activeId ? _upState.activeId === p.id : p.url === _upState.url);
    const modeLabel = (p.mode === 'bypass') ? '绕行模式' : '允许模式';
    const rulesText = String(p.rules || '').trim() ? String(p.rules).replace(/\s*\n\s*/g, ', ') : '全部流量';
    const st = upStatusTextAndClass(isAct);
    return '<tr data-upid="' + upEsc(p.id) + '" class="' + (!isAct ? 'off' : '') + '">'
      + '<td class="c-chk qlist-chk"><input type="checkbox" class="rwchk up-row-chk" data-upid="' + upEsc(p.id) + '"' + (isAct ? ' checked' : '') + '></td>'
      + '<td>' + upEsc(p.name || '未命名') + (isAct ? '<span class="qlist-badge">当前</span>' : '') + '</td>'
      + '<td>' + upEsc(parsed.scheme.toUpperCase()) + '</td>'
      + '<td class="pat">' + upEsc(upFormatAddrDisplay(p.url)) + '</td>'
      + '<td>' + upEsc(modeLabel) + '</td>'
      + '<td class="pat">' + upEsc(rulesText) + '</td>'
      + '<td class="' + st.cls + '">' + upEsc(st.text) + '</td>'
      + '</tr>';
  }).join('');
  if(window.QLIST && QLIST.syncRows) QLIST.syncRows('upRows');
}

function upRowMenuClose(){
  if(_upRowMenu){ _upRowMenu.classList.remove('show'); }
}

function upVisibleSelectedIds(fallbackId){
  const list = (window.QLIST && QLIST.getVisibleSelected) ? QLIST.getVisibleSelected('upRows') : [];
  if(list.length) return list;
  return fallbackId ? [fallbackId] : [];
}

function upOpenRowMenu(p, x, y){
  const m = document.getElementById('upMenu');
  if(!m || !p) return;
  _upRowMenu = m;
  const selIds = upVisibleSelectedIds(p.id);
  const multi = selIds.length > 1;
  const isAct = _upState.enabled && (_upState.activeId ? _upState.activeId === p.id : p.url === _upState.url);
  const I = (act, label, opt) => Object.assign({ label, attr:{ 'data-act': act }, always: true }, opt || {});
  const items = [
    I('toggle', isAct ? '停用' : '启用', { disabled: multi, why: '二级代理仅支持单条生效' }),
    I('test', '测试连接', { disabled: multi, why: '多选时不支持测试连接' }),
  ];
  if(!multi && isAct && (_upState.status === 'degraded' || _upState.status === 'failed')){
    items.push(I('retry', '立即重连检测'));
  }
  items.push({ sep: true });
  items.push(I('edit', '编辑', { disabled: multi, why: '多选时不支持编辑' }));
  items.push(I('dup', '复制副本', { disabled: multi, why: '多选时不支持复制副本' }));
  items.push({ sep: true });
  items.push(I('del', '删除'));
  m.innerHTML = menuRender(items, {}, { cls:'mi', noTick:true, scClass:'sc', disClass:'dis' }).html;
  m.dataset.upid = p.id;
  m.classList.add('show');
  ctxPlace(m, x, y, 8);
  if(window.LAYER && LAYER.sync) LAYER.sync();
}

async function upTestRawURL(rawURL){
  const r = await coreFetch(CORE + '/api/upstream/test', {
    method:'POST', headers:{'Content-Type':'application/json'},
    body: JSON.stringify({ url: rawURL }),
  });
  if(!r.ok) throw new Error('HTTP ' + r.status);
  const j = await r.json();
  if(j && j.status) applyUpstreamFromCfg({ upstreamStatus: j.status });
  return j;
}

function upDlgUpdateGutter(){
  const ta = document.getElementById('upDlgRules');
  const g = document.getElementById('upDlgGutter');
  if(!ta || !g) return;
  const n = Math.max(1, String(ta.value || '').split('\n').length);
  let out = '';
  for(let i = 1; i <= n; i++) out += (i > 1 ? '\n' : '') + i;
  g.textContent = out;
}

let _upDlgBaseSig = '';
function upDlgSnapshot(){
  return JSON.stringify(upDlgCollect());
}
function upDlgIsDirty(){
  return upDlgSnapshot() !== _upDlgBaseSig;
}
function upDlgOpen(preset){
  const mask = document.getElementById('upDlg');
  if(!mask) return;
  _upState.editingId = preset ? preset.id : null;
  const title = document.getElementById('upDlgTitle');
  if(title) title.textContent = preset ? '编辑二级代理' : '新建二级代理';
  const okBtn = document.getElementById('upDlgOk');
  if(okBtn) okBtn.textContent = preset ? '保存' : '添加';
  const parsed = preset ? upParseProxyURL(preset.url) : { scheme:'http', host:'127.0.0.1', port:'7890', user:'', pass:'' };
  const setV = (id, v) => { const el = document.getElementById(id); if(el) el.value = v == null ? '' : String(v); };
  setV('upDlgName', preset ? (preset.name || '') : '');
  setV('upDlgScheme', parsed.scheme || 'http');
  setV('upDlgHost', parsed.host || '');
  setV('upDlgPort', parsed.port || '');
  setV('upDlgUser', parsed.user || '');
  setV('upDlgPass', parsed.pass || '');
  const modeVal = (preset && preset.mode === 'bypass') ? 'bypass' : 'allow';
  mask.querySelectorAll('input[name="upmode"]').forEach(r => { r.checked = (r.value === modeVal); });
  setV('upDlgRules', preset ? (preset.rules || '') : '');
  upDlgUpdateGutter();
  const msg = document.getElementById('upDlgTestMsg');
  if(msg){ msg.textContent = ''; msg.className = 'up-dlg-test-msg'; }
  _upDlgBaseSig = upDlgSnapshot();
  mask.classList.add('show');
  setTimeout(()=>{ const el = document.getElementById('upDlgHost'); if(el) el.focus(); }, 30);
}

function upDlgClose(){
  const mask = document.getElementById('upDlg');
  if(mask) mask.classList.remove('show');
  _upDlgBaseSig = '';
}
async function requestCloseUpDlg(){
  const mask = document.getElementById('upDlg');
  if(!mask || !mask.classList.contains('show')) return;
  if(!upDlgIsDirty()){
    upDlgClose();
    return;
  }
  const ok = (typeof openConfirm === 'function')
    ? await openConfirm({ text: '有未保存的修改，确定放弃并关闭吗？', okText: '放弃' })
    : true;
  if(!ok) return;
  upDlgClose();
}

function upDlgCollect(){
  const val = (id) => String((document.getElementById(id) || {}).value || '').trim();
  const scheme = val('upDlgScheme') || 'http';
  const host = val('upDlgHost');
  const port = val('upDlgPort');
  const user = val('upDlgUser');
  const pass = String((document.getElementById('upDlgPass') || {}).value || '');
  const url = upBuildProxyURL(scheme, host, port, user, pass);
  const name = val('upDlgName') || ((host && port) ? (host + ':' + port) : host);
  const modeEl = document.querySelector('#upDlg input[name="upmode"]:checked');
  const mode = (modeEl && modeEl.value === 'bypass') ? 'bypass' : 'allow';
  const rules = String((document.getElementById('upDlgRules') || {}).value || '').trim();
  return { name, scheme, host, port, user, pass, url, mode, rules };
}

async function upDlgSave(closeAfter){
  const form = upDlgCollect();
  if(!form.host){ toast('请输入代理服务器主机地址'); return false; }
  const portNum = parseInt(form.port, 10);
  if(!form.port || !isFinite(portNum) || portNum < 1 || portNum > 65535){
    toast('请输入有效的端口号（1-65535）');
    return false;
  }
  const list = (_upState.presets || []).slice();
  let targetId = _upState.editingId;
  let isActiveTarget = false;
  if(targetId){
    const idx = list.findIndex(p => p.id === targetId);
    if(idx >= 0){
      list[idx] = { id: targetId, name: form.name, url: form.url, mode: form.mode, rules: form.rules };
      isActiveTarget = (_upState.activeId === targetId);
    }
  }else{
    targetId = 'up_' + Date.now().toString(36) + Math.random().toString(36).slice(2, 5);
    list.push({ id: targetId, name: form.name, url: form.url, mode: form.mode, rules: form.rules });
    // 新建第一条时自动激活并启用；否则仅保存列表，由用户勾选激活
    if(list.length === 1) isActiveTarget = true;
  }
  const patch = { upstreamProxyPresets: list };
  if(isActiveTarget){
    patch.upstreamProxy = form.url;
    patch.upstreamProxyMode = form.mode;
    patch.upstreamProxyRules = form.rules;
    patch.upstreamProxyActiveId = targetId;
    if(!_upState.editingId && list.length === 1) patch.upstreamProxyEnabled = true;
  }
  const res = await postUpstreamPatch(patch, _upState.editingId ? '二级代理已更新' : '二级代理已添加');
  if(res){
    _upState.editingId = targetId;
    const title = document.getElementById('upDlgTitle');
    if(title) title.textContent = '编辑二级代理';
    const okBtn = document.getElementById('upDlgOk');
    if(okBtn) okBtn.textContent = '保存';
    _upState.selId = targetId;
    _upDlgBaseSig = upDlgSnapshot();
    if(closeAfter !== false) upDlgClose();
    upRenderPage();
    return true;
  }
  return false;
}

async function upDeletePreset(id){
  const list = (_upState.presets || []).filter(p => p.id !== id);
  const wasActive = (_upState.activeId === id);
  const patch = { upstreamProxyPresets: list };
  if(wasActive){
    patch.upstreamProxyActiveId = '';
    patch.upstreamProxy = '';
    patch.upstreamProxyEnabled = false;
    patch.upstreamProxyMode = 'allow';
    patch.upstreamProxyRules = '';
  }
  const res = await postUpstreamPatch(patch, '已删除二级代理规则');
  if(res){
    if(_upState.selId === id) _upState.selId = '';
    if(window.QLIST && QLIST.clearSelected) QLIST.clearSelected('upRows');
    upRenderPage();
  }
}

async function upDeletePresets(ids){
  const uniq = Array.from(new Set((ids || []).filter(Boolean)));
  if(!uniq.length) return;
  if(uniq.length === 1){ await upDeletePreset(uniq[0]); return; }
  const ok = await openConfirm({ text:'确定删除选中的 ' + uniq.length + ' 条二级代理规则？', okText:'删除' });
  if(!ok) return;
  const idSet = new Set(uniq);
  const removed = _upState.presets.filter(x => idSet.has(x.id));
  const list = _upState.presets.filter(x => !idSet.has(x.id));
  const patch = { upstreamProxyPresets: list };
  if(removed.some(p => _upState.activeId === p.id || _upState.url === p.url)){
    patch.upstreamProxyActiveId = '';
    patch.upstreamProxy = '';
    patch.upstreamProxyEnabled = false;
    patch.upstreamProxyMode = 'allow';
    patch.upstreamProxyRules = '';
  }
  const res = await postUpstreamPatch(patch, '已删除 ' + removed.length + ' 条二级代理规则');
  if(res){
    _upState.selId = '';
    if(window.QLIST && QLIST.clearSelected) QLIST.clearSelected('upRows');
    upRenderPage();
  }
}

async function upDetectOpen(){
  const mask = document.getElementById('upDetectDlg');
  const tbody = document.getElementById('upDetectRows');
  const empty = document.getElementById('upDetectEmpty');
  if(!mask || !tbody) return;
  qlistAttach('upDetectRows');
  if(window.QLIST && QLIST.bindRows){
    QLIST.bindRows('upDetectRows', {
      multi: false,
      getId: (tr) => tr.getAttribute('data-det-row') || '',
      onEnter: (_, tr) => { const b = tr && tr.querySelector('button[data-det-idx]'); if(b) b.click(); }
    });
  }
  tbody.innerHTML = '';
  if(empty){ empty.style.display = ''; empty.textContent = '正在扫描本机常见代理端口…'; }
  mask.classList.add('show');
  if(window.QLIST && QLIST.autoFit) QLIST.autoFit('upDetectRows');
  try{
    const r = await coreFetch(CORE + '/api/upstream/detect', { cache:'no-store' });
    if(!r.ok) throw new Error('HTTP ' + r.status);
    const j = await r.json();
    const items = (j && Array.isArray(j.items)) ? j.items : [];
    if(items.length === 0){
      if(empty){ empty.style.display = ''; empty.textContent = '未探测到运行中的本机常见代理端口（如 Clash 7890/7897、v2rayN 10808/10809）'; }
      return;
    }
    if(empty) empty.style.display = 'none';
    tbody.innerHTML = items.map((it, i) =>
      '<tr data-det-row="' + i + '">'
      + '<td>' + upEsc(it.name || '本机代理') + '</td>'
      + '<td>' + upEsc(String(it.scheme || 'http').toUpperCase()) + '</td>'
      + '<td class="pat">' + upEsc(it.url) + '</td>'
      + '<td>' + upEsc(String(it.latencyMs || 0) + ' ms') + '</td>'
      + '<td class="u-tr"><button class="bpbtn pri" type="button" data-det-idx="' + i + '">添加并启用</button></td>'
      + '</tr>'
    ).join('');
    tbody._items = items;
    if(window.QLIST && QLIST.syncRows) QLIST.syncRows('upDetectRows');
  }catch(e){
    if(empty){ empty.style.display = ''; empty.textContent = '探测失败：' + coreErrText(e); }
  }
}

function upBindPage(){
  const page = document.getElementById('upPage');
  if(!page || page._bound) return;
  page._bound = true;

  const q = (id) => document.getElementById(id);

  // 顶栏三个全局开关
  const en = q('upEnabled');
  if(en) en.onchange = async () => {
    const want = !!en.checked;
    if(want && !_upState.url){
      if(_upState.presets.length > 0){
        await activateUpstreamPreset(_upState.presets[0].id);
      }else{
        en.checked = false;
        toast('请先新建或探测一条二级代理规则');
        upDlgOpen(null);
      }
      return;
    }
    await postUpstreamPatch({ upstreamProxyEnabled: want }, want ? '二级代理已启用' : '二级代理已禁用');
  };
  const fb = q('upFallback');
  if(fb) fb.onchange = () => postUpstreamPatch({ upstreamFallbackDirect: !!fb.checked }, fb.checked ? '已开启：不可达时自动回退直连' : '已切换为严格模式');
  const bl = q('upBypassLocal');
  if(bl) bl.onchange = () => postUpstreamPatch({ upstreamBypassLocal: !!bl.checked }, bl.checked ? '已开启：本地回环绕行二级代理' : '已关闭本地回环绕行');

  // 搜索框
  const se = q('upSearch');
  if(se){
    se.oninput = () => { _upState.search = se.value; upRenderPage(); };
    se.onkeydown = (e) => { if(e.key === 'Escape'){ se.value = ''; _upState.search = ''; upRenderPage(); se.blur(); } };
  }

  // 顶栏操作按钮
  const btnNew = q('upNew'); if(btnNew) btnNew.onclick = () => upDlgOpen(null);
  const btnDet = q('upDetect'); if(btnDet) btnDet.onclick = () => upDetectOpen();
  const modalX = q('upModalClose'); if(modalX) modalX.onclick = upCloseModalFallback;

  // 表格行交互：统一交由 QLIST.bindRows 管选中 / 多选 / 点空白 / 键盘，不整表重绘
  qlistAttach('upRows');
  if(window.QLIST && QLIST.bindRows){
    QLIST.bindRows('upRows', {
      multi: true,
      getId: (tr) => tr.getAttribute('data-upid') || '',
      onChange: (sel, primary) => { _upState.selId = primary || ''; },
      onEnter: (id) => {
        const p = _upState.presets.find(x => x.id === id);
        if(p) upDlgOpen(p);
      },
      onDelete: (ids) => upDeletePresets(ids)
    });
  }
  const tbody = q('upRows');
  if(tbody){
    tbody.addEventListener('change', async (e) => {
      const chk = e.target.closest('.up-row-chk');
      if(!chk) return;
      const id = chk.getAttribute('data-upid');
      if(chk.checked){
        await activateUpstreamPreset(id);
      }else{
        await postUpstreamPatch({ upstreamProxyEnabled: false }, '二级代理已停用');
      }
    });
    tbody.addEventListener('dblclick', (e) => {
      if(e.target.closest('.up-row-chk,td.c-chk')) return;
      const tr = e.target.closest('tr[data-upid]');
      if(!tr) return;
      const p = _upState.presets.find(x => x.id === tr.getAttribute('data-upid'));
      if(p) upDlgOpen(p);
    });
    tbody.addEventListener('contextmenu', (e) => {
      const tr = e.target.closest('tr[data-upid]');
      if(!tr) return;
      e.preventDefault();
      const id = tr.getAttribute('data-upid') || '';
      _upState.selId = id;
      const p = _upState.presets.find(x => x.id === id);
      if(p) upOpenRowMenu(p, e.clientX, e.clientY);
    });
  }

  // 行右键菜单事件
  const rowMenu = q('upMenu');
  if(rowMenu){
    rowMenu.addEventListener('click', async (e) => {
      const mi = e.target.closest('.mi[data-act]');
      if(!mi) return;
      if(mi.classList.contains('dis')){ if(mi.dataset.why) toast(mi.dataset.why); return; }
      const act = mi.getAttribute('data-act');
      const id = rowMenu.dataset.upid || '';
      const selIds = upVisibleSelectedIds(id);
      upRowMenuClose();
      if(act === 'del' || act === 'delSel'){
        await upDeletePresets(selIds.length ? selIds : [id]);
        return;
      }
      const p = _upState.presets.find(x => x.id === id);
      if(!p) return;
      if(act === 'toggle'){
        const isAct = _upState.enabled && (_upState.activeId ? _upState.activeId === p.id : p.url === _upState.url);
        if(isAct) await postUpstreamPatch({ upstreamProxyEnabled: false }, '二级代理已停用');
        else await activateUpstreamPreset(p.id);
      }else if(act === 'test'){
        try{
          const res = await upTestRawURL(p.url);
          if(res && res.ok) toast(res.message || ('已连接（' + (res.latencyMs || 0) + 'ms）'));
          else toast('测试失败：' + ((res && res.error) || '不可达'));
        }catch(err){ toast('测试失败：' + coreErrText(err)); }
      }else if(act === 'retry'){
        await retryUpstreamConnection();
      }else if(act === 'edit'){
        upDlgOpen(p);
      }else if(act === 'dup'){
        const copy = Object.assign({}, p, {
          id: 'up_' + Date.now().toString(36) + Math.random().toString(36).slice(2, 5),
          name: (p.name || '未命名') + ' 副本',
        });
        const list = _upState.presets.concat([copy]);
        await postUpstreamPatch({ upstreamProxyPresets: list }, '已复制副本');
      }
    });
  }

  // 新建/编辑对话框绑定
  const dlgX = q('upDlgX'); if(dlgX) dlgX.onclick = requestCloseUpDlg;
  const dlgCancel = q('upDlgCancel'); if(dlgCancel) dlgCancel.onclick = requestCloseUpDlg;
  const dlgMask = q('upDlg');
  if(dlgMask) dlgMask.addEventListener('click', (e)=>{ if(e.target === dlgMask) requestCloseUpDlg(); });
  const dlgOk = q('upDlgOk'); if(dlgOk) dlgOk.onclick = () => upDlgSave(true);
  document.addEventListener('keydown', (e)=>{
    if(e.defaultPrevented || e.key !== 'Escape') return;
    const mask = document.getElementById('upDlg');
    if(!mask || !mask.classList.contains('show')) return;
    const cfm = document.getElementById('cfmDlg');
    if(cfm && cfm.classList.contains('show')) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    requestCloseUpDlg();
  }, true);
  QSAVE.register('upDlg', () => !!(document.getElementById('upDlg')?.classList.contains('show')), () => upDlgSave(false));
  const dlgRules = q('upDlgRules'); if(dlgRules) dlgRules.oninput = upDlgUpdateGutter;
  const dlgHost = q('upDlgHost');
  if(dlgHost){
    // 支持直接粘贴完整 URL 自动拆分协议/主机/端口/认证
    dlgHost.addEventListener('paste', (e) => {
      const txt = (e.clipboardData && e.clipboardData.getData('text')) || '';
      if(/^(https?|socks5h?):\/\//i.test(txt.trim())){
        e.preventDefault();
        const parsed = upParseProxyURL(txt.trim());
        if(q('upDlgScheme')) q('upDlgScheme').value = parsed.scheme;
        dlgHost.value = parsed.host;
        if(q('upDlgPort') && parsed.port) q('upDlgPort').value = parsed.port;
        if(q('upDlgUser') && parsed.user) q('upDlgUser').value = parsed.user;
        if(q('upDlgPass') && parsed.pass) q('upDlgPass').value = parsed.pass;
      }
    });
  }
  const dlgTest = q('upDlgTest');
  if(dlgTest){
    dlgTest.onclick = async () => {
      const form = upDlgCollect();
      const msg = q('upDlgTestMsg');
      if(!form.host || !form.port){
        if(msg){ msg.textContent = '请先填写主机和端口'; msg.className = 'up-dlg-test-msg up-st-err'; }
        return;
      }
      dlgTest.disabled = true;
      if(msg){ msg.textContent = '正在测试连接…'; msg.className = 'up-dlg-test-msg'; }
      try{
        const res = await upTestRawURL(form.url);
        if(res && res.ok){
          if(msg){ msg.textContent = res.message || ('连接成功（' + (res.latencyMs || 0) + 'ms）'); msg.className = 'up-dlg-test-msg up-st-ok'; }
        }else{
          if(msg){ msg.textContent = (res && res.error) || '连接失败'; msg.className = 'up-dlg-test-msg up-st-err'; }
        }
      }catch(err){
        if(msg){ msg.textContent = '测试失败：' + coreErrText(err); msg.className = 'up-dlg-test-msg up-st-err'; }
      }finally{
        dlgTest.disabled = false;
      }
    };
  }

  // 本机代理探测对话框绑定
  const detX = q('upDetectX'); if(detX) detX.onclick = () => { const m = q('upDetectDlg'); if(m) m.classList.remove('show'); };
  const detClose = q('upDetectClose'); if(detClose) detClose.onclick = () => { const m = q('upDetectDlg'); if(m) m.classList.remove('show'); };
  const detRefresh = q('upDetectRefresh'); if(detRefresh) detRefresh.onclick = () => upDetectOpen();
  const detRows = q('upDetectRows');
  if(detRows){
    detRows.addEventListener('click', async (e) => {
      const btn = e.target.closest('button[data-det-idx]');
      if(!btn) return;
      const idx = parseInt(btn.getAttribute('data-det-idx'), 10);
      const it = (detRows._items || [])[idx];
      if(!it) return;
      const list = (_upState.presets || []).slice();
      let hit = list.find(p => p.url === it.url);
      if(!hit){
        hit = {
          id: 'up_' + Date.now().toString(36) + Math.random().toString(36).slice(2, 5),
          name: it.name || ('本机 ' + it.port),
          url: it.url,
          mode: 'allow',
          rules: '',
        };
        list.push(hit);
      }
      const res = await postUpstreamPatch({
        upstreamProxy: hit.url,
        upstreamProxyMode: hit.mode || 'allow',
        upstreamProxyRules: hit.rules || '',
        upstreamProxyEnabled: true,
        upstreamProxyPresets: list,
        upstreamProxyActiveId: hit.id,
      }, '已添加并启用：' + hit.name);
      if(res){
        const m = q('upDetectDlg'); if(m) m.classList.remove('show');
        upRenderPage();
      }
    });
  }

  // 键盘快捷键：Esc 统一托管到 LAYER.regEsc，Delete 删选中规则
  if(window.LAYER && LAYER.regEsc){
    LAYER.regEsc({
      id: 'upstreamWinEsc',
      priority: 50,
      isOpen: () => {
        if(!(UPSTREAM_WIN || document.body.classList.contains('up-modal-open'))) return false;
        return !!((q('upDlg') && q('upDlg').classList.contains('show')) ||
                  (q('upDetectDlg') && q('upDetectDlg').classList.contains('show')) ||
                  document.body.classList.contains('up-modal-open'));
      },
      onEscape: () => {
        if(q('upDlg') && q('upDlg').classList.contains('show')){ upDlgClose(); return; }
        if(q('upDetectDlg') && q('upDetectDlg').classList.contains('show')){ q('upDetectDlg').classList.remove('show'); return; }
        if(document.body.classList.contains('up-modal-open')){ upCloseModalFallback(); return; }
      }
    });
  }
  document.addEventListener('keydown', (e) => {
    if(!(UPSTREAM_WIN || document.body.classList.contains('up-modal-open'))) return;
    if(e.defaultPrevented || isTypingEl(document.activeElement)) return;
    if((q('upDlg') && q('upDlg').classList.contains('show')) ||
       (q('upDetectDlg') && q('upDetectDlg').classList.contains('show'))) return;
    const selIds = upVisibleSelectedIds(_upState.selId);
    if(e.key === 'Delete' && selIds.length){
      e.preventDefault();
      upDeletePresets(selIds);
    }
  });
}
