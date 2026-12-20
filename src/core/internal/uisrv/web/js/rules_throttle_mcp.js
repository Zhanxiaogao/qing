// ==================== MCP 服务器====================
// 顶栏图标：悬停显示「没有运行中的MCP服务器 / X个MCP实例正在运行中」；单击开配置窗口；
// 右键菜单只有一项「配置MCP服务器」（= 单击）。
// MCP_WIN_PAGE 已上移至常驻脚本 core_icons_state.js。
if(MCP_WIN_PAGE) document.body.classList.add('mcpwin');

function isMainWinPage(){
  const p = location.pathname.replace(/\/+$/, '');
  return p === '' || p === '/index.html';
}

let _mcpStatus = null;
let _mcpTipTimer = 0;
let _mcpVisBound = false;

async function mcpFetchStatus(){
  try{
    const r = await fetch(CORE + '/api/mcp', {headers: {Accept: 'application/json'}});
    if(!r.ok) return null;
    return await r.json();
  }catch(e){ return null; }
}
function mcpTipText(n){ return n > 0 ? QI18N.t('tm.mcp_running_n', { n: n }) : QI18N.t('tm.mcp_none'); }

async function refreshMcpTip(){
  const tb = document.getElementById('tbMcp');
  if(!tb || document.hidden || window.__qingWinHidden) return;
  const st = await mcpFetchStatus();
  if(!st) return;
  _mcpStatus = st;
  // （需求①）：MCP 实例在跑 ⇒ 与其它已启用图标同款绿色（.qicon.on = --green）
  const n = Number(st.clients) || 0;
  tb.setAttribute('data-tip', mcpTipText(n));
  tb.classList.toggle('on', n > 0);
}

function openMcpWin(){
  if(typeof window.openMcpWindow === 'function'){
    try{ if(window.openMcpWindow()) return; }catch(e){}
  }
  toast(QI18N.t('tm.mcp_desktop_only'));   // ：删除浏览器窗口兜底
}

let _mcpMenuEl = null;
function mcpIconMenuClose(){
  if(_mcpMenuEl){
    const m = _mcpMenuEl; _mcpMenuEl = null;
    if(window.QMOTION) QMOTION.leaveAndRemove(m, 'menu'); else m.remove();
  }
}
function mcpIconMenu(x, y){
  mcpIconMenuClose();
  const m = document.createElement('div');
  m.id = 'mcpIconMenu';          // ：登记表按 id 取菜单，不赋 id 等于没登记
  m.className = 'colmenu show';
  m.style.position = 'fixed';
  m.style.zIndex = 'calc(var(--z-dialog2) + 10)';
  m.innerHTML = '<div class="item" data-mcpm="cfg"><span class="tick"></span><span>' + esc(QI18N.t('tm.mcp_cfg_menu')) + '</span></div>';
  document.body.appendChild(m);
  ctxPlace(m, x, y, 6);
  _mcpMenuEl = m;
  m.addEventListener('click', (e)=>{
    if(e.target.closest('[data-mcpm]')){ mcpIconMenuClose(); openMcpWin(); }
  });
}

function bindMcpIcon(){
  if(!isMainWinPage()) return;
  const tb = document.getElementById('tbMcp');
  if(!tb) return;
  tb.addEventListener('click', (e)=>{ e.preventDefault(); openMcpWin(); });
  tb.addEventListener('contextmenu', (e)=>{ e.preventDefault(); mcpIconMenu(e.clientX, e.clientY); });
  refreshMcpTip();
  if(!_mcpTipTimer) _mcpTipTimer = setInterval(refreshMcpTip, 10000);
  // 隐藏态跳过轮询，切回前台时立即补刷一次。
  if(!_mcpVisBound){
    _mcpVisBound = true;
    document.addEventListener('visibilitychange', ()=>{ if(!document.hidden && !window.__qingWinHidden) refreshMcpTip(); });
    window.addEventListener('qing:win-vis', (e)=>{ if(!e || !e.detail || e.detail.visible !== false) refreshMcpTip(); });
  }
}

// ---- MCP 配置窗口（/mcpwin）----
function mcpPaintStatus(st){
  const setText = (id, v)=>{ const el = document.getElementById(id); if(el) el.textContent = v; };
  if(!st){ setText('mcpClients', QI18N.t('tm.mcp_unavail')); return; }
  setText('mcpClients', mcpTipText(Number(st.clients) || 0));
  // ：AI 独立功能区（总开关 / 勾选 / 绑定设备 / 调试会话）
  mcpAiRender(st);
  const ep = st.endpoint || '';
  setText('mcpEndpointTxt', ep);
  const cfg = { mcpServers: { qing: { url: ep, type: 'http' } } };
  if(st.tokenEnabled) cfg.mcpServers.qing.headers = { Authorization: QI18N.t('tm.token_placeholder') };
  const code = document.getElementById('mcpHttpCode');
  if(code) code.textContent = JSON.stringify(cfg, null, 2);
  const th = document.getElementById('mcpTokenHint');
  if(th) th.textContent = st.tokenEnabled
    ? QI18N.t('tm.token_on_tip')
    : QI18N.t('tm.token_off_tip');
  const tools = document.getElementById('mcpTools');
  if(tools){
    const list = st.tools || [];
    // ：中文名 + 英文名（用户要求所有功能在英文名前加中文名）
    const labels = st.toolLabels || {};
    tools.innerHTML = list.length
      ? list.map(t=>{
          const cn = labels[t] || '';
          // 保留完整工具名（含 qing_ 前缀）：MCP 客户端 tools/list 里的名字就是它，
          // 截掉前缀会让用户照着界面填不上。中文名放前面，英文名放后面。
          return '<span class="mcp-tool">' + (cn ? (esc(cn) + ' ') : '') + esc(t) + '</span>';
        }).join('')
      : '<span class="mcp-empty">' + esc(QI18N.t('tm.no_tools')) + '</span>';
    setText('mcpToolCount', String(list.length));
  }
  const au = document.getElementById('mcpAudit');
  if(au){
    const rows = st.audit || [];
    au.innerHTML = rows.length ? rows.map(a=>{
      const cls = a.result === 'ok' ? 'r-ok' : (a.result === 'denied' ? 'r-denied' : 'r-error');
      return '<div class="mcp-audit-row"><span>' + esc(a.at || '') + '</span><span>' + esc(a.tool || '') + '</span>' +
             '<span class="' + cls + '">' + esc(a.result || '') + '</span><span>' + (a.durationMs || 0) + 'ms</span>' +
             '<span>' + esc((a.args || []).join(',')) + '</span></div>';
    }).join('') : '<span class="mcp-empty">' + esc(QI18N.t('tm.no_calls')) + '</span>';
  }
}
async function mcpWinRender(){
  const st = await mcpFetchStatus();
  if(st) _mcpStatus = st;
  mcpPaintStatus(st);
}
function mcpRefreshLocale(){
  const tb = document.getElementById('tbMcp');
  if(tb && _mcpStatus){
    tb.setAttribute('data-tip', mcpTipText(Number(_mcpStatus.clients) || 0));
  }
  if(typeof MCP_WIN_PAGE !== 'undefined' && MCP_WIN_PAGE){
    if(_mcpStatus) mcpPaintStatus(_mcpStatus);
    else mcpWinRender();
  }
  if(document.getElementById('aiIndepStrip')){
    aiIndepPaintStrip();
  }
  if(window.THDEV && typeof THDEV.refreshLocale === 'function'){
    THDEV.refreshLocale();
  }
}
window.mcpRefreshLocale = mcpRefreshLocale;

// ==================== 网速限制（网络环境模拟） 需求5 ====================
// 语义见 internal/proxy/throttle.go 文件头：预设数值由后端 /api/throttle/presets 下发（单一真源），
// 前端只负责展示与编辑；规则落盘在 certs/throttle.json。
// ==================== AI 独立功能====================
// 语义：勾选的功能由 AI 独立配置，只对「AI 来源」的请求生效；未勾选 = 全局生效 + 「AI」标记。
// 数据来自 GET /api/mcp 的 aiIndependent 字段（与后端同一份快照，不在前端推断）。
let _mcpAi = null;

function mcpAiDevName(d){
  if(!d) return '';
  return d.name || d.ip || d.id || '';
}
function mcpAiRender(st){
  const ai = st && st.aiIndependent;
  if(!ai) return;
  _mcpAi = ai;
  const en = document.getElementById('mcpAiEnabled');
  if(en) en.checked = !!ai.enabled;
  const bind = document.getElementById('mcpAiBind');
  if(bind){
    const devs = (ai.devices || []).filter(d => d.rules > 0);
    const rows = devs.length
      ? devs.map(d => '<div class="row"><span class="n">' + esc(QI18N.t('tm.bound_dev')) + '</span><span>' + esc(mcpAiDevName(d)) + '</span><span class="n">' + esc(QI18N.t('tm.n_items', { n: d.rules })) + '</span></div>').join('')
      : '<div class="row"><span class="n">' + esc(QI18N.t('tm.bound_dev')) + '</span><span>' + esc(QI18N.t('tm.no_bound_dev')) + '</span></div>';
    bind.innerHTML = rows + '<div class="row"><button class="mcp-ai-btn" id="mcpAiDevBtn" type="button">' + esc(QI18N.t('tm.manage_dev')) + '</button></div>';
    const db = document.getElementById('mcpAiDevBtn');
    if(db) db.onclick = mcpAiOpenDevices;
  }
  const list = document.getElementById('mcpAiList');
  if(list){
    list.innerHTML = (ai.features || []).map(f =>
      '<label class="mcp-ai-row' + (f.checked ? ' on' : '') + '">'
      + '<input type="checkbox" data-aifeat="' + esc(f.key) + '"' + (f.checked ? ' checked' : '') + '>'
      + '<span class="cn">' + esc(f.nameCn) + '</span>'
      + '<span class="en">' + esc(f.tool) + '</span>'
      + '<span class="ct">' + (f.count ? (QI18N.t('tm.n_items_short', { n: f.count })) : '—') + '</span></label>').join('');
    list.querySelectorAll('input[data-aifeat]').forEach(el => {
      el.onchange = () => mcpAiSetFeature(el.getAttribute('data-aifeat'), el.checked);
    });
  }
  const sess = document.getElementById('mcpAiSess');
  if(sess){
    const port = ai.aiProxy ? QI18N.t('tm.ai_port_on', { addr: esc(ai.aiProxy) }) : QI18N.t('tm.ai_port_off');
    const rows = (ai.sessions || []).map(s => {
      const dv = (ai.devices || []).find(d => d.id === s.deviceId) || { id: s.deviceId };
      return '<span>' + esc(QI18N.t('tm.debug_session', { id: s.id })) + ' · ' + esc(mcpAiDevName(dv))
        + ' <span class="x" data-aisess="' + esc(s.id) + '">' + esc(QI18N.t('tm.end_btn')) + '</span></span>';
    });
    sess.innerHTML = '<span>' + port + '</span>' + rows.join('');
    sess.querySelectorAll('[data-aisess]').forEach(el => el.onclick = () => mcpAiEndSession(el.getAttribute('data-aisess')));
  }
  const pb = document.getElementById('mcpAiProxyBtn'); if(pb) pb.onclick = mcpAiProxyDialog;
  const rb = document.getElementById('mcpAiRulesBtn'); if(rb) rb.onclick = mcpAiOpenRules;
  const cb = document.getElementById('mcpAiClearBtn'); if(cb) cb.onclick = mcpAiClear;
  const eb = document.getElementById('mcpAiEnabled'); if(eb) eb.onchange = () => mcpAiSetEnabled(eb.checked);
}

async function mcpAiPost(body){
  const r = await fetch(CORE + '/api/mcp/ai-independent', {
    method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(body || {}),
  });
  if(!r.ok){ const j = await r.json().catch(()=>({})); toast(j.error || QI18N.t('common.save_failed', { msg: '' })); return null; }
  return r.json();
}
async function mcpAiSetEnabled(on){
  const st = await mcpAiPost({ enabled: !!on });
  if(st) mcpAiRender({ aiIndependent: st });
}
async function mcpAiSetFeature(key, on){
  const st = await mcpAiPost({ feature: key, checked: !!on });
  if(st) mcpAiRender({ aiIndependent: st });
}
async function mcpAiEndSession(id){
  try{
    const r = await fetch(CORE + '/api/mcp/ai-sessions?id=' + encodeURIComponent(id), {method:'DELETE', headers:{'Content-Type':'application/json'}});
    if(!r.ok){ toast(QI18N.t('tm.end_fail')); return; }
    mcpWinRender();
  }catch(e){ toast(QI18N.t('tm.end_fail')); }
}
let _mcpAiClearBusy = false;
async function mcpAiClear(){
  if(_mcpAiClearBusy) return;
  _mcpAiClearBusy = true;
  try{
    if(!await openConfirm({ text: QI18N.t('tm.clear_ai_confirm'), okText: QI18N.t('jank.clear_btn') })) return;
    const r = await fetch(CORE + '/api/mcp/ai-independent/rules', {method:'DELETE', headers:{'Content-Type':'application/json'}});
    const j = await r.json().catch(()=>({}));
    toast(r.ok ? QI18N.t('tm.cleared_ai_n', { n: j.cleared || 0 }) : QI18N.t('tm.clear_fail'));
    mcpWinRender();
  }catch(e){ toast(QI18N.t('tm.clear_fail')); }finally{ _mcpAiClearBusy = false; }
}

function mcpAiDlgOpen(title, html){
  const d = document.getElementById('mcpAiDlg'), o = document.getElementById('mcpAiOverlay');
  const t = document.getElementById('mcpAiDlgTitle'), b = document.getElementById('mcpAiDlgBody');
  if(t) t.textContent = title || QI18N.t('tm.ai_ind_title');
  if(b) b.innerHTML = html || '';
  if(d) d.classList.add('show');
  if(o) o.classList.add('show');
}
function mcpAiDlgClose(){
  const d = document.getElementById('mcpAiDlg'), o = document.getElementById('mcpAiOverlay');
  if(d) d.classList.remove('show');
  if(o) o.classList.remove('show');
}

// 设备管理：进来拉一次；右上角「刷新」= 把当前抓包列表里的设备
// 登记进注册表并只显示「当前列表 ∪ 已固定 ∪ 已绑定 AI 规则」；固定状态存后端。
let _mcpDevs = [];
let _mcpDevFiltered = false;   // 是否已经点过刷新（决定头部文案）

function mcpDevRow(d, i){
  const pin = d.pinned ? '★' : '☆';
  return '<div class="mcp-ai-devrow">'
    + '<button class="mcp-dev-pin' + (d.pinned ? ' on' : '') + '" data-devpin="' + i + '" title="' + (d.pinned ? QI18N.t('wp.unpin') : QI18N.t('tm.pin_always')) + '">' + pin + '</button>'
    + '<span class="nm">' + esc(mcpAiDevName(d)) + '</span>'
    + '<span>' + esc(d.ip || '') + '</span>'
    + '<span class="mac">' + esc(d.mac || '—') + '</span>'
    + '<span>' + esc(d.vendor || '') + '</span>'
    + '<span>' + esc(QI18N.t('tm.n_items', { n: d.rules || 0 })) + '</span>'
    + '<input data-devname="' + i + '" value="' + esc(d.name || '') + '" placeholder="' + esc(QI18N.t('tm.alias_ph')) + '">'
    + '</div>';
}

function mcpDevRender(list){
  _mcpDevs = Array.isArray(list) ? list : [];
  const rows = _mcpDevs.length ? _mcpDevs.map((d, i) => mcpDevRow(d, i)).join('')
    : '<div class="mcp-empty">' + esc(QI18N.t('tm.no_dev_yet')) + '</div>';
  const tip = _mcpDevFiltered
    ? QI18N.t('tm.dev_tip_filtered')
    : QI18N.t('tm.dev_tip_all');
  mcpAiDlgOpen(QI18N.t('tm.dev_mgr_title'),
    '<div class="mcp-ai-devbar"><span>' + esc(tip) + ' · ' + esc(QI18N.t('tm.total_n_devs', { n: _mcpDevs.length })) + '</span>'
    + '<span class="sp"></span><button class="mcp-ai-btn" id="mcpDevRefresh" type="button">' + esc(QI18N.t('dp.refresh')) + '</button></div>'
    + '<div class="mcp-ai-dev">' + rows + '</div>');

  const rf = document.getElementById('mcpDevRefresh');
  if(rf) rf.onclick = mcpDevRefresh;

  document.querySelectorAll('#mcpAiDlgBody [data-devpin]').forEach(el => {
    el.onclick = async () => {
      const d = _mcpDevs[Number(el.getAttribute('data-devpin'))];
      if(!d) return;
      try{
        const r = await fetch(CORE + '/api/devices', {
          method:'PUT', headers:{'Content-Type':'application/json'},
          body: JSON.stringify({ id: d.id, pinned: !d.pinned }),
        });
        if(!r.ok){ toast(QI18N.t('tm.pin_fail')); return; }
        d.pinned = !d.pinned;
        mcpDevRender(_mcpDevs);
      }catch(e){ toast(QI18N.t('tm.pin_fail')); }
    };
  });

  document.querySelectorAll('#mcpAiDlgBody input[data-devname]').forEach(el => {
    el.onchange = async () => {
      const d = _mcpDevs[Number(el.getAttribute('data-devname'))];
      if(!d) return;
      try{
        const r = await fetch(CORE + '/api/devices', {
          method:'PUT', headers:{'Content-Type':'application/json'},
          body: JSON.stringify({ id: d.id, name: el.value.trim() }),
        });
        if(!r.ok){ toast(QI18N.t('tm.save_alias_fail')); return; }
        d.name = el.value.trim();
        toast(QI18N.t('tm.saved_alias'));
        // 同步前端别名缓存，否则工作台/列表要等刷新才变
        try{ await loadDeviceAliases(); }catch(e){}
        mcpWinRender();
      }catch(e){ toast(QI18N.t('tm.save_alias_fail')); }
    };
  });
}

async function mcpAiOpenDevices(){
  _mcpDevFiltered = false;
  let list = [];
  try{ const r = await fetch(CORE + '/api/devices', {cache:'no-store'}); if(r.ok) list = await r.json(); }catch(e){}
  mcpDevRender(list);
}

async function mcpDevRefresh(){
  const btn = document.getElementById('mcpDevRefresh');
  if(btn){ btn.disabled = true; btn.textContent = QI18N.t('tm.refreshing'); }
  try{
    // 写接口必须带 application/json（后端 csrfGuard 要求，否则 415）
    const r = await fetch(CORE + '/api/devices/sync', { method:'POST', headers:{'Content-Type':'application/json'}, body:'{}' });
    const j = await r.json().catch(()=>({}));
    if(!r.ok){ toast(j.error || QI18N.t('tm.refresh_fail')); return; }
    _mcpDevFiltered = true;
    mcpDevRender(j.devices || []);
    if(j.added > 0) toast(QI18N.t('tm.added_n_devs', { n: j.added }));
    else toast(QI18N.t('tm.refreshed_devs'));
  }catch(e){ toast(QI18N.t('tm.refresh_fail')); }
  finally{
    // 失败/异常时按钮也要恢复（成功路径已被 mcpDevRender 重建）
    const cur = document.getElementById('mcpDevRefresh');
    if(cur){ cur.disabled = false; cur.textContent = QI18N.t('dp.refresh'); }
  }
}

async function mcpAiOpenRules(){
  let rules = [], touched = null;
  try{ const r = await fetch(CORE + '/api/mcp/ai-independent/rules', {cache:'no-store'}); if(r.ok) rules = await r.json(); }catch(e){}
  try{ const r2 = await fetch(CORE + '/api/mcp/ai-touched', {cache:'no-store'}); if(r2.ok) touched = await r2.json(); }catch(e){}
  const featNames = {};
  ((_mcpAi && _mcpAi.features) || []).forEach(f => { featNames[f.key] = f.nameCn; });
  const groups = {};
  (rules || []).forEach(r => { (groups[r.feature] = groups[r.feature] || []).push(r); });
  let html = '';
  Object.keys(groups).forEach(k => {
    html += '<div class="mcp-ai-grp-hd">' + esc(featNames[k] || k) + '（' + groups[k].length + '）</div>';
    groups[k].forEach(r => {
      html += '<div class="mcp-ai-rule"><span class="nm">' + esc(r.name || r.id) + '</span>'
            + '<span>' + esc(r.ip || r.deviceId || QI18N.t('tm.all_devs_short')) + '</span>'
            + '<span class="del" data-delrule="' + esc(k + '|' + r.id) + '">' + esc(QI18N.t('common.delete')) + '</span></div>';
    });
  });
  const changes = (touched && touched.changes) || [];
  if(changes.length){
    html += '<div class="mcp-ai-chg-hd">' + esc(QI18N.t('tm.ai_changed_rules_n', { n: changes.length })) + '</div>';
    changes.forEach(c => {
      html += '<div class="mcp-ai-rule"><span class="nm">' + esc(featNames[c.feature] || c.feature) + ' · ' + esc(c.ruleId) + '</span>'
            + '<span>' + esc(c.kind) + '</span>'
            + '<span class="del" data-revert="' + esc(c.feature + '|' + c.ruleId) + '">' + esc(QI18N.t('fa.restore')) + '</span></div>';
    });
  }
  if(!html) html = '<div class="mcp-empty">' + esc(QI18N.t('tm.no_ai_rules')) + '</div>';
  mcpAiDlgOpen(QI18N.t('tm.ai_rules_title'), html);
  document.querySelectorAll('#mcpAiDlgBody [data-delrule]').forEach(el => {
    el.onclick = async () => {
      const pair = el.getAttribute('data-delrule').split('|');
      const feat = pair[0], id = pair[1];
      if(el._mcpBusy) return;
      el._mcpBusy = true;
      try{
        if(!await openConfirm({ text: QI18N.t('tm.del_ai_rule_confirm'), okText: QI18N.t('common.delete') })) return;
        const r = await fetch(CORE + '/api/mcp/ai-independent/rules?feature=' + encodeURIComponent(feat)
          + '&id=' + encodeURIComponent(id), {method:'DELETE', headers:{'Content-Type':'application/json'}});
        if(!r.ok){ toast(QI18N.t('tm.del_fail_short')); return; }
        toast(QI18N.t('bp.deleted_one'));
        mcpAiOpenRules();
      }catch(e){ toast(QI18N.t('tm.del_fail_short')); }finally{ el._mcpBusy = false; }
    };
  });
  document.querySelectorAll('#mcpAiDlgBody [data-revert]').forEach(el => {
    el.onclick = async () => {
      const pair = el.getAttribute('data-revert').split('|');
      const feat = pair[0], id = pair[1];
      if(el._mcpBusy) return;
      el._mcpBusy = true;
      try{
        if(!await openConfirm({ text: QI18N.t('tm.revert_ai_confirm'), okText: QI18N.t('fa.restore') })) return;
        const r = await fetch(CORE + '/api/mcp/ai-independent/revert', {
          method:'POST', headers:{'Content-Type':'application/json'},
          body: JSON.stringify({ feature: feat, ruleId: id }),
        });
        if(!r.ok){ toast(QI18N.t('tm.revert_fail_short')); return; }
        toast(QI18N.t('be.reverted'));
        mcpAiOpenRules();
      }catch(e){ toast(QI18N.t('tm.revert_fail_short')); }finally{ el._mcpBusy = false; }
    };
  });
}

async function mcpAiProxyDialog(){
  let info = {};
  try{ const r = await fetch(CORE + '/api/mcp/ai-proxy', {cache:'no-store'}); if(r.ok) info = await r.json(); }catch(e){}
  const html = '<div class="mcp-ai-proxy-tip">'
    + QI18N.t('tm.ai_proxy_desc') + '</div>'
    + '<div class="mcp-ai-proxy-row">'
    + '<label class="sw"><input type="checkbox" id="mcpAiProxyOn" aria-label="' + esc(QI18N.t('tm.enable_ai_proxy_aria')) + '"' + (info.enabled ? ' checked' : '') + '><i></i></label>'
    + '<span>' + esc(QI18N.t('rl.enable')) + '</span><input id="mcpAiProxyPort" class="mcp-ai-proxy-port" value="' + esc(String(info.port || 9001)) + '">'
    + '<span class="u-fg3">' + esc(QI18N.t('tm.current_addr', { addr: info.addr || QI18N.t('tm.not_listening') })) + '</span></div>';
  mcpAiDlgOpen(QI18N.t('tm.ai_port_title'), html);
  const oldBtn = document.getElementById('mcpAiProxySave');
  if(oldBtn) oldBtn.remove();
  const btn = document.createElement('button');
  btn.id = 'mcpAiProxySave';
  btn.className = 'btn sm'; btn.textContent = QI18N.t('common.save');
  btn.style.marginLeft = '8px';
  btn.onclick = async () => {
    const on = document.getElementById('mcpAiProxyOn').checked;
    const port = parseInt(document.getElementById('mcpAiProxyPort').value, 10) || 0;
    try{
      const r = await fetch(CORE + '/api/mcp/ai-proxy', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ enabled: on, port: port }),
      });
      const j = await r.json().catch(()=>({}));
      if(!r.ok){ toast(j.error || QI18N.t('common.save_failed', { msg: '' })); return; }
      toast(on ? QI18N.t('tm.ai_port_opened', { addr: j.addr || port }) : QI18N.t('tm.ai_port_closed'));
      mcpAiDlgClose(); mcpWinRender();
    }catch(e){ toast(QI18N.t('common.save_failed', { msg: '' })); }
  };
  const foot = document.querySelector('#mcpAiDlg .rpd-foot');
  if(foot) foot.insertBefore(btn, document.getElementById('mcpAiDlgClose'));
}

// ---- 功能页底部状态条：只在该功能有 AI 独立规则时出现 ----
const AI_INDEP_PAGE = { rewritewin:'rewrite', gatewaywin:'gateway', bpwin:'breakpoint', throttlewin:'throttle', mirrorwin:'mirror', scriptwin:'script' };
function aiIndepPageFeature(){
  for(const k in AI_INDEP_PAGE){ if(document.body.classList.contains(k)) return AI_INDEP_PAGE[k]; }
  return '';
}
async function aiIndepPaintStrip(){
  const feat = aiIndepPageFeature();
  if(!feat) return;
  let st = null;
  try{ const r = await fetch(CORE + '/api/mcp/ai-independent', {cache:'no-store'}); if(r.ok) st = await r.json(); }catch(e){}
  const f = st && (st.features || []).find(x => x.key === feat);
  let el = document.getElementById('aiIndepStrip');
  if(!f || !st.enabled || !(f.count > 0)){ if(el) el.remove(); return; }
  if(!el){ el = document.createElement('div'); el.id = 'aiIndepStrip'; document.body.appendChild(el); }
  const devs = (st.devices || []).filter(d => d.rules > 0).map(d => mcpAiDevName(d));
  let touched = 0;
  try{
    const r2 = await fetch(CORE + '/api/mcp/ai-touched', {cache:'no-store'});
    if(r2.ok){ const j = await r2.json(); touched = ((j.touched || {})[feat] || []).length; }
  }catch(e){}
  el.textContent = QI18N.t('tm.ai_banner_txt', { n: f.count })
    + (devs.length ? ('（' + devs.join('、') + '）') : '')
    + (touched > 0 ? QI18N.t('tm.ai_banner_touched', { n: touched }) : '');
  QI18N.setTip(el, 'tm.ai_banner_tip');
  el.onclick = () => { const b = document.getElementById('tbMcp'); if(b) b.click(); else toast(QI18N.t('tm.open_in_mcp')); };
}
if(isMainWinPage()) setTimeout(aiIndepPaintStrip, 1200);

// THROTTLE_WIN_PAGE 已上移至常驻脚本 core_icons_state.js。
if(THROTTLE_WIN_PAGE) document.body.classList.add('throttlewin');

const TH_MODE_NAMES = { get offline(){ return QI18N.t('tm.th_offline'); }, get 'offline-drop'(){ return QI18N.t('tm.th_offline_drop'); }, get bad(){ return QI18N.t('tm.th_bad'); }, get slow(){ return QI18N.t('tm.th_slow'); }, get fast(){ return QI18N.t('tm.th_fast'); }, '2g':'2G', '3g':'3G', '4g':'4G', '5g':'5G', wifi:'Wi-Fi', get delay(){ return QI18N.t('tm.th_delay'); }, get mindur(){ return QI18N.t('tm.th_mindur'); }, get custom(){ return QI18N.t('common.custom'); } };
const thState = { enabled:false, profiles:[], index:-1, sel:-1, loaded:false, presets:[], dlgIdx:-1, dlgBase:'', deviceScope:'', deviceIds:[] };

function thPresetOf(mode){ return (thState.presets || []).find(p => p.mode === mode) || null; }
// 界面上看到的「是否启用」= 后端 enabled 且真的有用户规则。
// 后端允许「enabled=true + 0 条规则」（AI 独立限速的规则在 AIConfig 里，aiThrottleFor 要求它），
// 但那种组合对用户没有任何可见效果 —— 界面对它一律显示「已禁用」，避免假启用。
function thShownEnabled(){ return !!(thState.enabled && (thState.profiles || []).length > 0); }
function thModeName(p){ return TH_MODE_NAMES[p && p.mode] || (p && p.mode) || QI18N.t('rl.unnamed'); }
function thSpecsOf(p){
  const pre = thPresetOf(p && p.mode);
  if(pre) return { up: pre.up, down: pre.down };
  const z = { minKbps:0, maxKbps:0, latencyMs:0, loss:0 };
  return { up: (p && p.up) || z, down: (p && p.down) || z };
}
// kbps → Mbps 格式化显示（去掉多余的 .0 后缀）
function thMbps(kbps){
  const v = (+kbps || 0) / 1000;
  const s = (Math.round(v * 100) / 100).toFixed(2);
  return s.replace(/\.?0+$/, '') || '0';
}
function thSpecText(s){
  s = s || {};
  return '<div class="throw"><span>' + esc(QI18N.t('tm.th_bw')) + '</span><b>' + thMbps(s.minKbps) + ' ~ ' + thMbps(s.maxKbps) + '</b><span>Mbps</span></div>'
       + '<div class="throw"><span>' + esc(QI18N.t('tm.th_lat')) + '</span><b>' + (+s.latencyMs || 0) + '</b><span>ms</span></div>'
       + '<div class="throw"><span>' + esc(QI18N.t('tm.th_loss')) + '</span><b>' + (Math.round((+s.loss || 0) * 1000) / 10) + '</b><span>%</span></div>';
}
function thDelayText(r){
  const a = Math.round((+((r && r.minMs) || 0)) / 100) / 10;
  const b = Math.round((+((r && r.maxMs) || 0)) / 100) / 10;
  return (a === b ? String(a) : (a + '~' + b)) + 's';
}
function thModeSummary(p){
  if(!p) return '';
  if(p.mode === 'mindur'){
    const m = thMinDurOf(p);
    if(!(+m.minMs > 0 || +m.maxMs > 0)) return QI18N.t('tm.th_mindur');
    return QI18N.t('tm.th_mindur') + ' ' + thDelayText(m);
  }
  if(p.mode === 'delay'){
    const d = thDelaysOf(p);
    const hasReq = (+d.req.minMs > 0 || +d.req.maxMs > 0);
    const hasResp = (+d.resp.minMs > 0 || +d.resp.maxMs > 0);
    if(hasReq && hasResp) return QI18N.t('tm.th_delay_both', { req: thDelayText(d.req), resp: thDelayText(d.resp) });
    if(hasResp) return QI18N.t('tm.th_delay_resp', { resp: thDelayText(d.resp) });
    if(hasReq) return QI18N.t('tm.th_delay_req', { req: thDelayText(d.req) });
    return QI18N.t('tm.th_delay');
  }
  if(p.mode !== 'custom') return thModeName(p);
  const sp = thSpecsOf(p);
  return QI18N.t('common.custom') + ' ' + thMbps(sp.up.minKbps) + '~' + thMbps(sp.up.maxKbps) + '↑/'
       + thMbps(sp.down.minKbps) + '~' + thMbps(sp.down.maxKbps) + '↓ · '
       + (+sp.up.latencyMs || 0) + 'ms · ' + (Math.round(thLossOf(p) * 1000) / 10) + '%';
}
// ---- 设备多选器（全局浮层与规则弹窗共用的唯一实现）----
//
// 两档语义：all = 全部设备（含后续新接入）；selected = 勾中的若干台。
// 「跟随全局」由调用方的分段控件表达，不进这个控件。
// 全站复选框、搜索框、按钮分别复用原生 checkbox / QSEARCH / .btn.sm，不另造皮肤。
const THDEV = (function(){
  const cache = { list: [], loaded: false, pending: null, syncPending: null };
  const mounted = new Set();

  function label(d){ return (d && (d.name || d.ip || d.id)) || ''; }
  function subText(d){
    const parts = [];
    if(d && d.mac) parts.push(d.mac);
    if(d && d.vendor) parts.push(d.vendor);
    return parts.join(' · ');
  }
  function allIds(){ return (cache.list || []).map(d => d.id).filter(Boolean); }
  async function all(){
    if(cache.pending) return cache.pending;
    const p = (async () => {
      try{
        const r = await coreFetch('/api/devices', { cache:'no-store' });
        if(r.ok){
          const j = await r.json();
          cache.list = Array.isArray(j) ? j : [];
          cache.loaded = true;
        }
      }catch(e){}
      return cache.list;
    })();
    cache.pending = p;
    try{ return await p; } finally { cache.pending = null; }
  }
  async function load(force){
    if(cache.loaded && !force) return cache.list;
    return all();
  }
  function renderAllMounted(){
    mounted.forEach(root => {
      if(!root || !root.isConnected){ mounted.delete(root); return; }
      renderList(root);
    });
  }
  async function sync(opts){
    if(cache.syncPending) return cache.syncPending;
    const silent = !!(opts && opts.silent);
    const p = (async () => {
      const prevIds = new Set(allIds());
      let ok = false;
      let added = 0;
      let err = null;
      try{
        const r = await coreFetch('/api/devices/sync', { method:'POST', body:'{}' });
        let raw = '';
        try{ raw = await r.text(); }catch(e){}
        let j = null;
        if(raw){ try{ j = JSON.parse(raw); }catch(e){} }
        if(r.ok && j && Array.isArray(j.devices)){
          cache.list = j.devices;
          cache.loaded = true;
          ok = true;
          if(typeof j.added === 'number') added = j.added;
          else added = cache.list.filter(d => d && d.id && !prevIds.has(d.id)).length;
        }else if(r.ok){
          await load(true);
          ok = cache.loaded;
          added = cache.list.filter(d => d && d.id && !prevIds.has(d.id)).length;
        }else{
          const msg = (j && (j.error || j.message)) || String(raw || '').trim().slice(0, 200) || ('HTTP ' + r.status);
          err = new Error(msg);
          err.status = r.status;
        }
      }catch(e){
        err = e;
      }
      if(!ok && silent){
        await load(true);
        ok = cache.loaded;
      }
      renderAllMounted();
      try{ window.dispatchEvent(new CustomEvent('qing:devices-synced')); }catch(e){}
      return { ok, added, total: (cache.list || []).length, err };
    })();
    cache.syncPending = p;
    try{ return await p; } finally { cache.syncPending = null; }
  }

  function html(opts){
    const hideAll = !!(opts && opts.hideAll);
    return '<div class="thdev">'
      + '<div class="thdev-bar">'
      +   '<label class="thdev-all"' + (hideAll ? ' hidden' : '') + '><input type="checkbox" data-thdev-all><span>' + esc(QI18N.t('tm.th_all_devs_new')) + '</span></label>'
      +   '<span class="thdev-all-lbl"' + (hideAll ? '' : ' hidden') + '>' + esc(QI18N.t('tm.th_pick_devs')) + '</span>'
      +   '<span class="sp"></span><span class="thdev-count tabular-nums" data-thdev-count>' + esc(QI18N.t('tm.th_selected_n', { n: 0 })) + '</span>'
      + '</div>'
      + '<div class="thdev-search"><input data-thdev-q data-qsearch placeholder="' + esc(QI18N.t('tm.th_search_dev_ph')) + '" autocomplete="off" spellcheck="false"></div>'
      + '<div class="thdev-list" data-thdev-list></div>'
      + '<div class="thdev-foot"><span class="thdev-hint" data-thdev-hint></span><span class="sp"></span>'
      +   '<button class="btn sm" type="button" data-thdev-refresh>' + esc(QI18N.t('tm.th_refresh_devs')) + '</button></div>'
      + '</div>';
  }

  function makeRow(root, d){
    const el = document.createElement('label');
    el.className = 'thdev-row' + (d && d._offline ? ' is-offline' : '');
    const id = d.id || '';
    el.setAttribute('data-dev-id', id);
    el.setAttribute('data-search', (label(d) + ' ' + (d.ip || '') + ' ' + (d.mac || '') + ' ' + (d.vendor || '') + ' ' + id).toLowerCase());
    const chk = document.createElement('input');
    chk.type = 'checkbox';
    chk.setAttribute('data-thdev-chk', id);
    chk.onchange = () => onRow(root, id, chk.checked);
    const txt = document.createElement('span');
    txt.className = 'thdev-txt';
    const nm = document.createElement('span'); nm.className = 'thdev-nm'; nm.textContent = label(d);
    const sb = document.createElement('span'); sb.className = 'thdev-sub';
    sb.textContent = d && d._offline ? QI18N.t('tm.th_offline_dev') : (subText(d) || id);
    txt.appendChild(nm); txt.appendChild(sb);
    const star = document.createElement('span');
    star.className = 'thdev-star' + (d.pinned ? ' on' : '');
    star.textContent = d.pinned ? '★' : '☆';
    star.setAttribute('aria-hidden', 'true');
    el.appendChild(chk); el.appendChild(txt); el.appendChild(star);
    return el;
  }

  function buildEmptyCard(titleText, subTextMsg, extraCls){
    const empty = document.createElement('div');
    empty.className = 'thdev-empty' + (extraCls ? (' ' + extraCls) : '');
    if(typeof qSvg === 'function'){
      const ico = document.createElement('span');
      ico.className = 'thdev-empty-ico';
      ico.innerHTML = qSvg('ic_device_desktop', '', 'width="24" height="24"');
      empty.appendChild(ico);
    }
    const tt = document.createElement('div');
    tt.className = 'thdev-empty-title';
    tt.textContent = titleText;
    empty.appendChild(tt);
    if(subTextMsg){
      const sb = document.createElement('div');
      sb.className = 'thdev-empty-sub';
      sb.textContent = subTextMsg;
      empty.appendChild(sb);
    }
    return empty;
  }

  function renderList(root){
    const listEl = root.querySelector('[data-thdev-list]');
    if(!listEl) return;
    listEl.textContent = '';
    const items = (cache.list || []).slice();
    const seen = new Set(items.map(d => d && d.id).filter(Boolean));
    const st = root && root._thdev;
    // 兜底保留已选中但不在当前列表的离线/历史设备，避免 UI 看不到或无法手动取消。
    if(st && st.scope === 'selected' && Array.isArray(st.ids)){
      st.ids.forEach(id => {
        if(id && !seen.has(id)){
          seen.add(id);
          items.push({ id, name: id, _offline: true });
        }
      });
    }
    if(!items.length){
      listEl.appendChild(buildEmptyCard(
        cache.loaded ? QI18N.t('tm.th_no_devs') : QI18N.t('tm.th_loading_devs'),
        cache.loaded
          ? QI18N.t('tm.th_no_devs_hint')
          : QI18N.t('tm.th_syncing_devs'),
        ''
      ));
    } else {
      items.forEach(d => listEl.appendChild(makeRow(root, d)));
    }
    applyFilter(root);
    paint(root);
  }

  function applyFilter(root){
    const q = root.querySelector('[data-thdev-q]');
    const kw = ((q && q.value) || '').trim().toLowerCase();
    const listEl = root.querySelector('[data-thdev-list]');
    let visibleCount = 0;
    const rows = root.querySelectorAll('.thdev-row');
    rows.forEach(row => {
      const hit = !kw || (row.getAttribute('data-search') || '').indexOf(kw) >= 0;
      if(hit){ row.removeAttribute('hidden'); visibleCount++; }
      else row.setAttribute('hidden', '');
    });
    if(listEl){
      const oldNoMatch = listEl.querySelector('.thdev-nomatch');
      if(rows.length > 0 && visibleCount === 0){
        if(!oldNoMatch){
          listEl.appendChild(buildEmptyCard(QI18N.t('tm.th_no_match_dev'), QI18N.t('tm.th_no_match_hint'), 'thdev-nomatch'));
        }
      }else if(oldNoMatch){
        oldNoMatch.remove();
      }
    }
  }

  function paint(root){
    const st = root && root._thdev;
    if(!st) return;
    const ids = st.ids || [];
    root.querySelectorAll('[data-thdev-chk]').forEach(chk => {
      const id = chk.getAttribute('data-thdev-chk');
      chk.checked = st.scope === 'all' || ids.indexOf(id) >= 0;
    });
    const allChk = root.querySelector('[data-thdev-all]');
    if(allChk){
      allChk.checked = st.scope === 'all';
      allChk.indeterminate = st.scope !== 'all' && ids.length > 0;
    }
    const cnt = root.querySelector('[data-thdev-count]');
    if(cnt) cnt.textContent = st.scope === 'all' ? QI18N.t('tm.th_all_devs') : QI18N.t('tm.th_selected_n', { n: ids.length });
    const hint = root.querySelector('[data-thdev-hint]');
    if(hint) hint.textContent = st.scope === 'all'
      ? QI18N.t('tm.th_cur_all')
      : QI18N.t('tm.th_cur_n', { n: ids.length });
  }

  function changed(root){
    const st = root._thdev;
    paint(root);
    if(typeof st.opts.onChange === 'function') st.opts.onChange(st.scope, st.ids.slice());
  }

  function onRow(root, id, checked){
    const st = root._thdev;
    if(!st) return;
    const total = allIds();
    let ids = st.scope === 'all' ? total.slice() : st.ids.slice();
    if(checked){ if(ids.indexOf(id) < 0) ids.push(id); }
    else ids = ids.filter(x => x !== id);
    // 永不因「勾选数 >= 列表数」自动升格为「全部设备」：
    // 只有主动勾选顶部「全部设备」或选择弹窗「全部设备」分段时才切为 all。
    st.scope = 'selected';
    st.ids = ids;
    // 指定设备但一台都没勾 = 暂不写回后端，保留空选态供用户继续勾选（不强行重置成全部）。
    if(st.scope === 'selected' && !st.ids.length && st.opts.minOne){
      paint(root);
      if(typeof st.opts.onInvalid === 'function') st.opts.onInvalid();
      return;
    }
    changed(root);
  }

  function onAll(root, checked){
    const st = root._thdev;
    if(!st) return;
    st.scope = checked ? 'all' : 'selected';
    st.ids = [];
    if(!checked && st.opts.minOne){
      paint(root);
      if(typeof st.opts.onInvalid === 'function') st.opts.onInvalid();
      return;
    }
    changed(root);
  }

  async function refreshDevices(root, btn){
    if(btn){ btn.disabled = true; btn.textContent = QI18N.t('tm.refreshing'); }
    try{
      const res = await sync({ silent: false });
      if(!res.ok){
        toast(QI18N.t('tm.th_refresh_err', { msg: typeof coreErrText === 'function' ? coreErrText(res.err) : QI18N.t('tm.refresh_fail') }));
      }else if(res.total === 0){
        toast(QI18N.t('tm.th_no_dev_traffic'));
      }else if(res.added > 0){
        toast(QI18N.t('tm.th_found_devs', { added: res.added, total: res.total }));
      }else{
        toast(QI18N.t('tm.th_synced_devs', { total: res.total }));
      }
      if(typeof THROTTLE_WIN_PAGE !== 'undefined' && THROTTLE_WIN_PAGE && typeof thRender === 'function'){
        thRender();
      }
    }finally{
      if(btn){ btn.disabled = false; btn.textContent = QI18N.t('tm.th_refresh_devs'); }
    }
  }

  // mount：建控件 + 绑事件 + 按缓存渲染。调用方随后用 setState 落初始值。
  function mount(root, opts){
    if(!root) return;
    mounted.add(root);
    const o = opts || {};
    if(!root.querySelector('.thdev')) root.innerHTML = html(o);
    const allWrap = root.querySelector('.thdev-all');
    const allLbl = root.querySelector('.thdev-all-lbl');
    if(allWrap) allWrap.hidden = !!o.hideAll;
    if(allLbl) allLbl.hidden = !o.hideAll;
    root._thdev = { scope: o.hideAll ? 'selected' : 'all', ids:[], opts: o };
    const q = root.querySelector('[data-thdev-q]');
    if(q && !q._thdevBound){
      q._thdevBound = true;
      q.oninput = () => applyFilter(root);
      if(window.QSEARCH) QSEARCH.mount(q);
    }
    const allChk = root.querySelector('[data-thdev-all]');
    if(allChk && !allChk._thdevBound){
      allChk._thdevBound = true;
      allChk.onchange = () => onAll(root, allChk.checked);
    }
    const rf = root.querySelector('[data-thdev-refresh]');
    if(rf && !rf._thdevBound){
      rf._thdevBound = true;
      rf.onclick = () => refreshDevices(root, rf);
    }
    renderList(root);
  }
  function setState(root, scope, ids){
    const st = root && root._thdev;
    if(!st) return;
    st.scope = (!st.opts.hideAll && scope === 'all') ? 'all' : 'selected';
    st.ids = st.scope === 'all' ? [] : (ids || []).slice();
    renderList(root);
  }
  function getState(root){
    const st = root && root._thdev;
    if(!st) return { scope:'selected', ids:[] };
    return { scope: st.scope, ids: st.ids.slice() };
  }
  function summary(scope, ids){
    return scope === 'selected' ? QI18N.t('tm.th_selected_n', { n: (ids || []).length }) : QI18N.t('tm.th_all_devs');
  }
  function names(ids){
    const map = {};
    (cache.list || []).forEach(d => { map[d.id] = label(d); });
    return (ids || []).map(id => map[id] || id).join('、');
  }
  function refreshLocale(){
    mounted.forEach(root => {
      if(!root || !root.isConnected) return;
      const q = root.querySelector('[data-thdev-q]');
      if(q) q.placeholder = QI18N.t('tm.th_search_dev_ph');
      const rf = root.querySelector('[data-thdev-refresh]');
      if(rf && !rf.disabled) rf.textContent = QI18N.t('tm.th_refresh_devs');
      renderList(root);
    });
  }
  return { load, sync, mount, setState, getState, summary, names, refreshLocale };
})();
window.THDEV = THDEV;

// 返回「是否真的读到了服务端配置」：调用方要在写回前判它，
// 读失败时不能在陈旧快照上整份 PUT（否则会把别处删掉的规则写回来）。
async function thFetch(){
  let ok = false;
  try{
    const r = await coreFetch('/api/throttle', { cache:'no-store' });
    if(r.ok){
      const j = await r.json();
      thState.enabled = !!j.enabled;
      thState.profiles = Array.isArray(j.profiles) ? j.profiles : [];
      thState.index = (typeof j.index === 'number') ? j.index : -1;
      thState.deviceScope = (j.deviceScope === 'selected') ? 'selected' : '';
      thState.deviceIds = Array.isArray(j.deviceIds) ? j.deviceIds.slice() : [];
      ok = true;
    }
  }catch(e){}
  if(!(thState.presets || []).length){
    try{
      const r2 = await coreFetch('/api/throttle/presets', { cache:'no-store' });
      if(r2.ok){ const j2 = await r2.json(); thState.presets = Array.isArray(j2.presets) ? j2.presets : []; }
    }catch(e){}
  }
  thState.loaded = true;
  return ok;
}
async function thPut(){
  const body = {
    enabled: !!thState.enabled, profiles: thState.profiles, index: thState.index,
    // 设备范围随整份配置一起写：全局 only（规则自己的范围在 profiles 里）。
    deviceScope: thState.deviceScope === 'selected' ? 'selected' : '',
    deviceIds: thState.deviceScope === 'selected' ? (thState.deviceIds || []).slice() : [],
  };
  try{
    const r = await coreFetch('/api/throttle', {
      method:'PUT', body: JSON.stringify(body),
    });
    if(r.ok) return { ok: true, msg: '' };
    // 后端会用 400 说明原因（域名必填 / 延迟放行两阶段为 0）；吞掉它会让人只看到
    // 「保存失败」而不知道是哪条规则坏了，进而所有操作都失败。
    let raw = '';
    try{ raw = await r.text(); }catch(e){}
    let msg = '';
    if(raw){
      try{ const j = JSON.parse(raw); msg = (j && (j.message || j.error)) || ''; }catch(e){}
      if(!msg) msg = String(raw).trim().slice(0, 200);
    }
    return { ok: false, msg: msg || ('HTTP ' + r.status) };
  }catch(e){ return { ok: false, msg: (typeof coreErrText === 'function' ? coreErrText(e) : '') }; }
}
// 顶栏图标状态：主窗口的 refreshQuickIcons 读 state.thEnabled / state.thModeLabel
function thSyncTopIcon(){
  if(typeof state === 'undefined') return;
  // 没有规则 ⇒ 图标不点亮（同上：后端 enabled 可能是 AI 独立限速在用）
  state.thEnabled = thShownEnabled();
  const p = (thState.index >= 0 && thState.profiles[thState.index]) ? thState.profiles[thState.index] : null;
  state.thModeLabel = p ? thModeName(p) : '';
  if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
}
let _thToggleBusy = false;
async function thToggleEnabled(force){
  if(_thToggleBusy) return;
  _thToggleBusy = true;
  try{
    // ⚠ 先取一次最新配置：主窗口与列表窗口各持一份 thState，而 PUT 是**整份覆盖写**。
    // 不先取的话，窗口里刚删掉/改过的规则，会在主窗口按 Alt+J 时被这份陈旧快照复活。
    // 读失败时绝不拿陈旧快照覆盖写回。
    if(!(await thFetch())){ toast(QI18N.t('tm.read_cfg_retry')); return; }
    const next = (typeof force === 'boolean') ? force : !thShownEnabled();
    if(next && !thState.profiles.length){ toast(QI18N.t('tm.no_th_rules')); return; }
    thState.enabled = next;
    if(next && thState.index < 0 && thState.profiles.length) thState.index = 0;
    const res = await thPut();
    if(!res.ok){
      await thFetch();
      thSyncTopIcon();
      if(THROTTLE_WIN_PAGE) thRender();
      toast(QI18N.t('tm.save_fail_msg', { msg: res.msg || '' }));
      return;
    }
    thSyncTopIcon();
    if(THROTTLE_WIN_PAGE) thRender();
    const cur = thState.profiles[thState.index];
    toast(next ? (QI18N.t('tm.th_on') + (cur ? ': ' + thModeName(cur) : '')) : QI18N.t('tm.th_off'));
  }finally{
    _thToggleBusy = false;
  }
}
// ---- 顶栏右键菜单----
let _thIconMenu = null;
function thIconMenuClose(){
  if(_thIconMenu){
    const m = _thIconMenu; _thIconMenu = null;
    if(window.QMOTION) QMOTION.leaveAndRemove(m, 'menu'); else m.remove();
  }
}
// 行右键菜单（#thRowMenu）与顶栏菜单共用的条目模板：与 .bpmenu .mi 同构（无二级）。
function thMenuHTML(items){
  return items.map(it => {
    if(it.sep) return '<div class="sep"></div>';
    const sc = it.sc ? (window.QPLAT ? QPLAT.formatShortcut(it.sc) : it.sc) : '';
    return '<div class="mi' + (it.dis ? ' dis' : '') + '" data-a="' + it.act + '">'
      + '<span>' + esc(it.label) + '</span><span class="sc">' + esc(sc) + '</span>'
      + '</div>';
  }).join('');
}
// 菜单项 / 带勾选槽的规则行：和 rwCtxHTML / bpCtxHTML 一字不差的形状。
function thIconMenuHTML(){
  const item = (act, label, sc, dis) => {
    const scText = sc ? (window.QPLAT ? QPLAT.formatShortcut(sc) : sc) : '';
    return '<div class="mi' + (dis ? ' dis' : '') + '" data-a="' + act + '"><span>' + esc(label) + '</span><span class="sc">' + esc(scText) + '</span></div>';
  };
  const chk = (on) => '<span class="ctxchk">' + (on ? '✓' : '') + '</span>';
  const on = thShownEnabled();
  const locked = !on;
  const lockedWhy = locked ? ' data-why="' + esc(QI18N.t('tm.th_master_off')) + '"' : '';
  const sc = (k, fb) => (window.QSC && typeof QSC.getText === 'function') ? QSC.getText('rule.throttle.' + k) : fb;
  let h = item('toggle', on ? QI18N.t('rl.disable') : QI18N.t('rl.enable'), sc('toggle', 'Ctrl+Shift+J'));
  h += '<div class="sep"></div>';
  let n = 0;
  (thState.profiles || []).forEach((p, i) => {
    n++;
    h += '<div class="mi' + (locked ? ' dis' : '') + '" data-rid="' + esc(p.id || '') + '" data-tidx="' + i + '"' + lockedWhy + '>' + chk(i === thState.index)
      + '<span>' + esc(QI18N.t('tm.rule_idx_name', { n, name: p.name || QI18N.t('rl.unnamed') })) + '</span><span class="sc"></span></div>';
  });
  if(!n) h += '<div class="mi dis"><span>' + esc(QI18N.t('rl.no_rules_paren')) + '</span><span class="sc"></span></div>';
  h += '<div class="sep"></div>';
  h += item('add', QI18N.t('rl.add_rule'), sc('add', ''));
  h += item('manage', QI18N.t('rl.manage_rules'), sc('manage', ''));
  return h;
}
function thOpenIconMenu(x, y){
  thIconMenuClose();
  const m = document.createElement('div');
  m.className = 'bpmenu rwctx';   // rwctx = 左侧勾选槽（✓ 落在固定留白里，不挤动文字）
  m.id = 'thIconMenu';            // 登记表按 id 取菜单，不赋 id 等于没登记
  m.innerHTML = thIconMenuHTML();
  // 使用容器级事件委托，支持原地重绘菜单内容并保留滚动位置
  m.onclick = async (ev) => {
    const el = ev.target.closest('.mi');
    if(!el) return;
    ev.stopPropagation();
    if(el.classList.contains('dis')){
      if(el.dataset.why) toast(el.dataset.why);
      return;
    }
    if(el.hasAttribute('data-rid')){
      const rid = el.getAttribute('data-rid') || '';
      const idx = parseInt(el.getAttribute('data-tidx'), 10);
      const prevScroll = m.scrollTop;
      if(!(await thFetch())){ toast(QI18N.t('tm.read_cfg_retry')); return; }
      const at = rid ? (thState.profiles || []).findIndex(x => x && x.id === rid) : idx;
      if(at < 0){ toast(QI18N.t('tm.rule_missing')); return; }
      if(at !== thState.index){
        thState.index = at;
        await thAfterChange();
      }
      if(_thIconMenu === m && m.isConnected){
        m.innerHTML = thIconMenuHTML();
        m.scrollTop = prevScroll;
      }
      return;
    }
    const a = el.getAttribute('data-a');
    if(a === 'toggle'){
      const prevScroll = m.scrollTop;
      await thToggleEnabled();
      if(_thIconMenu === m && m.isConnected){
        m.innerHTML = thIconMenuHTML();
        m.scrollTop = prevScroll;
      }
      return;
    }
    thIconMenuClose();
    if(a === 'add'){ thOpenWindow(); setTimeout(() => { try{ localStorage.setItem('qing.throttle.add', '1'); }catch(e){} }, 250); }
    if(a === 'manage') thOpenWindow();
  };
  document.body.appendChild(m);
  m.classList.add('show');
  if(typeof ctxPlace === 'function') ctxPlace(m, x, y, 6);
  else {
    m.style.left = Math.max(4, Math.min(x, innerWidth - m.offsetWidth - 8)) + 'px';
    m.style.top = Math.max(4, Math.min(y, innerHeight - m.offsetHeight - 8)) + 'px';
  }
  _thIconMenu = m;
}
function thOpenWindow(){
  if(typeof window.openThrottleWindow === 'function'){
    try{ if(window.openThrottleWindow()) return; }catch(e){}
  }
  toast(QI18N.t('tm.th_desktop_only'));   // ：删除浏览器窗口兜底
}
function bindThrottleIcon(){
  const tb = document.getElementById('tbThrottle');
  // ⚠ 这里**不能**用 THROTTLE_WIN_PAGE：bindQuickBar 在 init 里先跑，而这个 const 在
  // 脚本更靠后的位置才初始化 ⇒ 引用会命中 TDZ 抛 ReferenceError，把整个 init 打断
  // 。改用 body 类名判断。
  if(!tb || document.body.classList.contains('throttlewin')) return;
  tb.onclick = () => thToggleEnabled();
  tb.oncontextmenu = (e) => { e.preventDefault(); e.stopPropagation(); thOpenIconMenu(e.clientX, e.clientY); };
}
