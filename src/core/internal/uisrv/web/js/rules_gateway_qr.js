// ---------- 主界面联动 ----------

// 主界面启动时调用：轮询挂起状态、维护「暂停」标记。
// 不跑在执行器窗口里（那边有自己的、更快的轮询）。
function startBpWatch(){
  let _lastIdlePoll = 0;
  const tick = async (force) => {
    if(!force && (document.hidden || window.__qingWinHidden)) return;
    // 断点未启用且当前无待处理挂起项时降低轮询频率，避免空闲状态每 1.2s 发 HTTP 请求。
    const bpOn = !!(state.bp && state.bp.enabled);
    const hasPending = !!(state.bpExec && ((state.bpExec.lite && state.bpExec.lite.length) || (state.bpExec.list && state.bpExec.list.length)));
    if(!force && !bpOn && !hasPending){
      const now = Date.now();
      if(now - _lastIdlePoll < 8000) return;
      _lastIdlePoll = now;
    }
    await bpPollPending(true);
  };
  tick(true);
  setInterval(() => tick(false), 1200);
  document.addEventListener('visibilitychange', () => { if(!document.hidden) tick(true); });
  window.addEventListener('qing:win-vis', (e) => { if(!e || !e.detail || e.detail.visible !== false) tick(true); });
  const badge = document.getElementById('bpPause');
  if(badge) badge.onclick = () => {
    // 晚修复：按待办分布分派（与「命中自动置前」同口径）——
    // 有响应就开响应窗；纯请求/空则开请求窗；两类都有时两个窗都会打开。
    const _l = (state.bpExec && (state.bpExec.lite || state.bpExec.list)) || [];
    const _hasResp = _l.some(p => p.phase === 'response');
    const _hasReq = _l.some(p => p.phase !== 'response');
    try{
      if(_hasResp) openBpRespWin();
      if(_hasReq || !_hasResp) openBpExecWin();
    }catch(e){}
  };
}


function closeDetailWindow(){
  try{ if(typeof window.detailWinClose === 'function'){ window.detailWinClose(); return; } }catch(e){}
  closeDetail();
}
function bindDetailWindowClose(){
  const close = $('#respTabClose');
  if(close) close.onclick = closeDetailWindow;
  const blocked = new WeakSet();
  window.addEventListener('keydown', function(e){
    if(e.key !== 'Escape') return;
    if(e.isComposing || e.keyCode === 229 || document.querySelector('.rpd.show, .redlg.show, .cgdlg.show, .namedlg.show, .bpdlgmask.show')) blocked.add(e);
  }, true);
  window.addEventListener('keydown', function(e){
    if(e.key !== 'Escape' || e.defaultPrevented || blocked.has(e) || e.isComposing || e.keyCode === 229) return;
    if(window.LAYER && LAYER.hasOpen()) return;
    if(state.reqHdrFindOpen && state.reqTab === 'headers'){ e.preventDefault(); state.reqHdrFindOpen = false; refreshReqHdr(); return; }
    if(state.respHdrFindOpen && state.respTab === 'headers'){ e.preventDefault(); state.respHdrFindOpen = false; refreshRespHdr(); return; }
    if($('#reqFindBar').classList.contains('show')){ e.preventDefault(); toggleFind('req'); return; }
    if($('#respFindBar').classList.contains('show')){ e.preventDefault(); toggleFind('resp'); return; }
    e.preventDefault(); closeDetailWindow();
  });
}

// initDetailWindow 独立会话详情窗口的启动入口。
// 该窗口只显示请求/响应详情：没有列表，选中态由主窗口经 localStorage 传递。
async function initDetailWindow(){
  document.body.classList.add('detailwin');
  document.title = '会话详情 — qing';

  // 主题：先本地避免闪烁，再用内核配置校正（与设置/重写窗口一致）
  try{ const t = localStorage.getItem(THEME_KEY); if(t) applyTheme(t, false); }catch(e){}
  try{
    const tr = await fetch(CORE + '/api/theme');
    if(tr.ok){ applyThemeKernel(await tr.json()); }
  }catch(e){}
  initCodeTheme();

  state.lastArea = 'detail';
  bindSubTabs();
  bindDetMenu();
  initDetSplitter();
  bindDetailWindowClose();
  if(typeof refreshAppMeta === 'function') refreshAppMeta();
  openDetail();

  let currentRef = '', loadingRef = '';
  function parseRef(raw){
    try{ const v = JSON.parse(raw); if(v && typeof v.id === 'string' && typeof v.batch === 'string') return v; }catch(e){}
    return null;
  }
  function storedRef(){
    try{
      const id = localStorage.getItem(DETAIL_FLOW_KEY) || '';
      const ref = parseRef(localStorage.getItem(DETAIL_REF_KEY));
      return ref && (!id || ref.id === id) ? ref : {id:id, batch:''};
    }catch(e){ return {id:'', batch:''}; }
  }
  async function load(ref, refresh){
    if(document.hidden) return;
    ref = ref || storedRef();
    if(!ref.id){ setDetailEmpty('等待主窗口选择会话…'); return; }
    const key = flowRefKey(ref.id, ref.batch);
    if(key === currentRef && (!refresh || loadingRef === key)) return;
    if(key !== currentRef){
      currentRef = key;
      state.listTab = ref.batch ? 'batch:' + ref.batch : 'live';
      state.selectedId = ref.id;
      state._detailCache = null;
      wsStopPolling(); wsPanel = null;
    }
    loadingRef = key;
    try{ await renderDetail(); } finally { if(loadingRef === key) loadingRef = ''; }
  }
  let _pendingTimer = 0;
  function schedulePendingRefresh(){
    if(_pendingTimer){ clearTimeout(_pendingTimer); _pendingTimer = 0; }
    if(document.hidden || window.__qingWinHidden) return;
    const ref = storedRef();
    if((!ref.batch || isFavTabId(ref.batch)) && state._detailCache && state._detailCache.pending){
      _pendingTimer = setTimeout(() => {
        _pendingTimer = 0;
        if(document.hidden || window.__qingWinHidden) return;
        const r = storedRef();
        if((!r.batch || isFavTabId(r.batch)) && state._detailCache && state._detailCache.pending){
          load(r, true).then(schedulePendingRefresh);
        }
      }, 1500);
    }
  }
  window.addEventListener('storage', function(e){
    if(!e) return;
    if(e.key === DETAIL_REF_KEY){ const ref = parseRef(e.newValue); if(ref) load(ref, false).then(schedulePendingRefresh); }
    else if(e.key === DETAIL_FLOW_KEY){
      const ref = storedRef();
      if(ref.id !== String(state.selectedId || '') || flowRefKey(ref.id, ref.batch) !== currentRef) load(ref, false).then(schedulePendingRefresh);
    }
  });
  const onShow = function(){
    if(document.hidden || window.__qingWinHidden){
      if(_pendingTimer){ clearTimeout(_pendingTimer); _pendingTimer = 0; }
      return;
    }
    load(storedRef(), true).then(schedulePendingRefresh);
  };
  document.addEventListener('visibilitychange', onShow);
  window.addEventListener('qing:win-vis', onShow);

  await load();
  schedulePendingRefresh();
  hideBootMask();
}

// 见 SPEC/ref §12
//
// 数据形状（与内核一致，见 internal/proxy/gateway.go）：
// {enabled, folders, collapsed, gateways:[{id,name,layer,action,ruleType,rules:[{method,url,wildcard,enabled}],enabled,showInList,folder}]}
// folders = 文件夹名列表（含空文件夹）；collapsed 键 = 折叠的文件夹名；条目的 folder 空 = 根目录。
// L4：仅允许 / 绕行 / 屏蔽 L7：仅允许 / 绕行 / 屏蔽（出）/ 屏蔽（入）/ 挂起（出）/ 挂起（入）
state.gw = null;          // 整份配置
state.gwLoaded = false;   // 载入闸门：没载入前不许写回（否则空配置会把用户的规则清光）
state.gwSearch = '';
state.gwDlgId = '';
state.gwDlgFolder = '';   // 从文件夹行「新建规则」进来时预置的归属文件夹
state.gwMenuId = '';      // 行右键菜单/Delete 指向的那条规则 id（'' = 无）

const GW_LAYERS = [['l7', 'L7'], ['l4', 'L4']];
const GW_ACTIONS = {
  l4: [['allow', '仅允许'], ['bypass', '绕行'], ['block', '屏蔽']],
  l7: [['allow', '仅允许'], ['bypass', '绕行'], ['block', '屏蔽（出）'], ['blockIn', '屏蔽（入）'],
       ['suspend', '挂起（出）'], ['suspendIn', '挂起（入）']],
};
const GW_RULETYPES = {
  l4: [['domain', '域名'], ['ip', 'IP/CIDR']],
  l7: [['domain', '域名'], ['ip', 'IP/CIDR'], ['http', 'HTTP'], ['ws', 'WebSocket']],
};
// ：每种行为的一句话说明 —— 文案逐条取自参考实现的网关对话框
// （鼠标悬停时底部那行灰字），L4「屏蔽」参考里没有展示，按同一句式补写。
const GW_ACTION_DESC = {
  l4: {
    allow:  '只抓包指定的流量，忽略其它的流量（绕行策略）。',
    bypass: '忽略指定的流量，不对其进行抓包（绕行策略）。',
    block:  '屏蔽指定的流量，并立即断开连接。',
  },
  l7: {
    allow:     '只抓包指定的流量，忽略其它的流量（绕行策略）。',
    bypass:    '忽略指定的流量，不对其进行抓包（绕行策略）。',
    block:     '屏蔽客户端发送给服务器的数据，并立即断开连接。',
    blockIn:   '屏蔽服务器发送给客户端的数据，并立即断开连接。',
    suspend:   '挂起客户端发送给服务器的数据，但连接仍然会保持。',
    suspendIn: '挂起服务器发送给客户端的数据，但连接仍然会保持。',
  },
};
// 会话详情「总览」里展示命中行为用（内核下发的是机器值，L4 直接给中文）
const GW_ACTION_TEXT = {
  allow: '仅允许', bypass: '绕行', block: '屏蔽（出）', blockIn: '屏蔽（入）',
  suspend: '挂起（出）', suspendIn: '挂起（入）',
};
function gwActionText(f){
  const a = (f && f.gatewayAction) || '';
  if(!a) return '';
  const label = GW_ACTION_TEXT[a] || a;
  const rule = (f && f.gatewayRule) || '';
  return rule ? (label + ' · ' + rule) : label;
}
function gwActionLabel(e){
  const list = GW_ACTIONS[e.layer] || GW_ACTIONS.l7;
  for(const [v, t] of list){ if(v === e.action) return t; }
  return e.action || '';
}
function gwRuleTypeLabel(e){
  const list = GW_RULETYPES[e.layer] || GW_RULETYPES.l7;
  for(const [v, t] of list){ if(v === e.ruleType) return t; }
  return e.ruleType || '';
}
function gwNewId(){ return 'gw' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6); }
function gwBlank(extra){
  return Object.assign({ id: gwNewId(), name: '', layer: 'l7', action: 'bypass', ruleType: 'domain',
                         rules: [], enabled: true, showInList: false, folder: '' }, extra || {});
}

// ---------- 文件夹：归属 / 折叠 / 分组 / 顺序 ----------

// 归属判定：文件夹已被删掉（或导入的文件结构残缺）时条目退回根目录，不丢数据。
function gwFolderOf(e){
  return (e && e.folder && (state.gw.folders || []).indexOf(e.folder) >= 0) ? e.folder : '';
}
// 折叠态存后端（gateways.json 的 collapsed），这样关窗重开还是用户离开时的样子。
function gwIsOpen(f){ return !(state.gw && state.gw.collapsed && state.gw.collapsed[f]); }
function gwSetOpen(f, open){
  if(!state.gw) return;
  if(!state.gw.collapsed) state.gw.collapsed = {};
  if(open) delete state.gw.collapsed[f]; else state.gw.collapsed[f] = true;
}
function gwFiltered(){
  const key = (state.gwSearch || '').trim().toLowerCase();
  const list = (state.gw && state.gw.gateways) || [];
  if(!key) return list;
  return list.filter(e => {
    const hay = (e.name || '') + ' ' + (e.rules || []).map(r => r.url).join(' ') + ' ' + gwActionLabel(e);
    return hay.toLowerCase().indexOf(key) >= 0;
  });
}
function gwGrouped(list){
  const byFolder = new Map();
  ((state.gw && state.gw.folders) || []).forEach(f => { if(!byFolder.has(f)) byFolder.set(f, []); });
  const root = [];
  (list || []).forEach(e => {
    const f = gwFolderOf(e);
    if(!f){ root.push(e); return; }
    if(!byFolder.has(f)) byFolder.set(f, []);
    byFolder.get(f).push(e);
  });
  return { root, byFolder };
}
// 展示顺序 = 存储顺序 = 匹配顺序：根目录条目在前，然后按文件夹顺序放各组的条目。
// 折叠的文件夹也要参与重排 —— 否则「展开/折叠」会顺手改掉命中优先级。
function gwFlatten(){
  const g = gwGrouped((state.gw && state.gw.gateways) || []);
  const out = g.root.slice();
  ((state.gw && state.gw.folders) || []).forEach(f => { (g.byFolder.get(f) || []).forEach(e => out.push(e)); });
  return out;
}
function gwNormalizeOrder(){ if(state.gw) state.gw.gateways = gwFlatten(); }

async function gwLoad(){
  try{
    const r = await fetch(CORE + '/api/gateway', { cache:'no-store' });
    if(!r.ok) throw new Error('HTTP ' + r.status);
    const j = await r.json();
    state.gw = { enabled: j.enabled === true,
                 folders: (j.folders || []).slice(),
                 collapsed: (j.collapsed && typeof j.collapsed === 'object') ? Object.assign({}, j.collapsed) : {},
                 gateways: j.gateways || [] };
    state.gwLoaded = true;
  }catch(e){
    state.gwLoaded = false;
    if(typeof toast === 'function') toast('网关配置读取失败：' + e.message);
  }
  return state.gwLoaded;
}
async function gwSave(silent){
  // 与断点/重写同一道闸门：载入前不许写回
  if(!state.gwLoaded){
    // silent 只影响成功路径；失败一律提示，绝不被 silent 吞掉
    if(typeof toast === 'function') toast('网关保存失败：网关配置尚未载入');
    return false;
  }
  // 存盘前把数组重排成界面顺序：网关是**按列表自上而下取第一条命中**，顺序即语义。
  gwNormalizeOrder();
  try{
    const r = await coreFetch(CORE + '/api/gateway', {
      method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(state.gw),
    });
    if(!r.ok){ toast('网关保存失败：HTTP ' + r.status); return false; }
    // 广播给主窗口：顶栏图标与 tooltip 要跟着变（对齐断点/重写的跨窗口同步做法）
    if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
    return true;
  }catch(e){ toast('网关保存失败：' + coreErrText(e)); return false; }
}

// 条目行。文件夹内的条目多缩进一级（与断点列表同款）。
function gwRowHTML(e, inFolder){
  const disabled = !((state.gw && state.gw.enabled) === true);
  const cond = e.showInList ? '屏蔽' : ((e.rules || []).length + ' 项');
  const condTxt = ((e.rules || []).map(r => r.url).join('  ') || '（任意）');
  return '<tr class="frow' + (!e.enabled ? ' off' : '') + (disabled ? ' gray' : '') + (state.gwSel.has(e.id) ? ' sel' : '') + '" data-id="' + esc(e.id) + '"'
    + (inFolder ? ' data-in-folder="1"' : '') + '>'
    + '<td class="c-chk qlist-chk"><input type="checkbox" class="rwchk" data-act="enable" ' + (e.enabled ? 'checked' : '') + '></td>'
    + '<td><div class="nm">' + (inFolder ? '<span class="rw-ind"></span>' : '<span class="rw-foldind"></span>')
    + '<span class="u-ellip">' + esc(e.name || '未命名') + '</span></div></td>'
    + '<td>' + esc((e.layer || 'l7').toUpperCase()) + '</td>'
    + '<td data-tip="' + esc(condTxt) + '" data-tip-always="1"><span class="gw-tag">' + esc(gwRuleTypeLabel(e)) + '</span> ' + esc(cond) + '</td>'
    + '<td>' + esc(gwActionLabel(e)) + '</td></tr>';
}
function gwRender(){
  const tb = document.getElementById('gwRows'); if(!tb) return;
  qlistAttach('gwRows');
  // （问题3）：网关列表补行选中（原先只有勾选框启停，没有「选中」这个概念）
  if(!(state.gwSel instanceof Set)) state.gwSel = new Set();
  if(!(state.gwSelF instanceof Set)) state.gwSelF = new Set();
  const list = gwFiltered();
  const g = gwGrouped(list);
  const onOf = (id) => { const e = list.find(x => x.id === id); return !!(e && e.enabled); };
  let html = '';
  (g.root || []).forEach(e => { html += gwRowHTML(e, false); });
  ((state.gw && state.gw.folders) || []).forEach(f => {
    const items = g.byFolder.get(f) || [];
    const open = gwIsOpen(f);
    const ids = items.map(e => e.id);
    const allOn = ids.length > 0 && ids.every(onOf);
    html += '<tr class="folder' + (state.gwSelF.has(f) ? ' sel' : '') + '" data-folder="' + esc(f) + '" data-gids="' + esc(ids.join(',')) + '">'
      + '<td class="c-chk qlist-chk"><input type="checkbox" class="rwchk" data-grp="1" ' + (allOn ? 'checked' : '') + '></td>'
      + '<td><div class="nm"><span class="rw-foldind"></span>'
      + '<span class="rwico">' + RW_FOLDER_ICO_FOR(open) + '</span>'
      + '<span class="rwname">' + esc(f) + '</span>'
      + '<span class="u-fg3-ml6">' + items.length + '</span></div></td><td></td><td></td><td></td></tr>';
    if(open) items.forEach(e => { html += gwRowHTML(e, true); });
  });
  tb.innerHTML = html;
  // 总开关关闭：整表置灰（勾选照常能点，只是不生效）。原来只有行上的 gray 类，
  // 而 .gray 根本没有对应 CSS ⇒ 关了总开关看不出任何区别。
  tb.classList.toggle('rwoff', !((state.gw && state.gw.enabled) === true));
  // 文件夹行的「部分启用」只能在渲染后设（HTML 属性做不到 indeterminate）
  tb.querySelectorAll('tr.folder').forEach(tr => {
    const cb = tr.querySelector('input[data-grp]'); if(!cb) return;
    const ids = (tr.getAttribute('data-gids') || '').split(',').filter(Boolean);
    const on = ids.map(onOf);
    cb.indeterminate = on.some(Boolean) && !on.every(Boolean);
  });
  const emp = document.getElementById('gwEmpty');
  if(emp) emp.style.display = list.length ? 'none' : '';
  const me = document.getElementById('gwEnabled');
  if(me) me.checked = !!((state.gw && state.gw.enabled) === true);
}

// 行内勾选 + 双击编辑；结构变化一律立即落盘（对齐断点列表的手感）
// 一组网关规则的「启用/停用」：写盘失败就回滚 UI（对齐断点列表的做法）。
async function gwApplyEnabled(ids, on){
  const list = (state.gw && state.gw.gateways) || [];
  const prev = [];
  ids.forEach(id => { const e = list.find(x => x.id === id); if(e){ prev.push([e, !!e.enabled]); e.enabled = !!on; } });
  if(!prev.length) return;
  gwRender();
  const ok = await gwSave(true);
  if(!ok){ prev.forEach(p => { p[0].enabled = p[1]; }); gwRender(); toast('未保存，已恢复原状态'); return; }
  toast(on ? '已启用' : '已停用');
}
function gwBindRows(){
  const tb = document.getElementById('gwRows'); if(!tb || tb.dataset.bound) return;
  tb.dataset.bound = '1';
  tb.addEventListener('click', async (ev) => {
    const gcb = ev.target.closest('input[data-grp]');
    if(gcb){
      ev.stopPropagation();
      const ids = (gcb.closest('tr').getAttribute('data-gids') || '').split(',').filter(Boolean);
      await gwApplyEnabled(ids, gcb.checked);
      return;
    }
    // （问题3）：行本身 = 选中（就地切 class，不重绘 ⇒ 双击编辑不被破坏）
    if(!ev.target.closest('input')) ruleListClick(tb, ev, state.gwSel, state.gwSelF);
    const cb = ev.target.closest('input[data-act="enable"]');
    if(!cb) return;
    ev.stopPropagation();
    const id = cb.closest('tr').dataset.id;
    await gwApplyEnabled([id], cb.checked);
  });
  // （问题3）：点列表空白取消选中
  bindBlankDeselect(tb, () => {
    if(!state.gwSel.size && !state.gwSelF.size && !state.gwMenuId) return;
    state.gwSel.clear(); state.gwSelF.clear(); state.gwMenuId = '';
    ruleListPaint(tb, state.gwSel, state.gwSelF);
  });
  tb.addEventListener('dblclick', async (ev) => {
    // 文件夹行 = 展开 / 折叠（与断点、重写列表一致）；条目行 = 打开编辑器
    const row = ev.target.closest('tr'); if(!row) return;
    if(ev.target.closest('input')) return;
    if(row.classList.contains('folder')){
      const f = row.getAttribute('data-folder') || '';
      const wasOpen = gwIsOpen(f);
      if(wasOpen){
        const finish = async () => { gwSetOpen(f, false); gwRender(); await gwSave(true); };
        if(window.QMOTION) QMOTION.collapseRows(tb, row, finish, 40);
        else await finish();
      }else{
        gwSetOpen(f, true);
        gwRender();
        if(window.QMOTION) QMOTION.revealRows(tb, f, 40);
        await gwSave(true);
      }
      return;
    }
    const id = row.dataset.id;
    if(id) gwDlgOpen(id);
  });
}

function gwDlgRulesRender(){
  const box = document.getElementById('gwDlgRules'); if(!box) return;
  const e = gwDlgCur();
  box.innerHTML = (e.rules || []).map((r, i) =>
    '<div class="gwd-rule" data-i="' + i + '">'
    + '<input type="checkbox" class="rwchk" data-act="ron" ' + (r.enabled ? 'checked' : '') + '>'
    + '<input type="text" data-act="rurl" value="' + esc(r.url || '') + '" placeholder="*example.com/*">'
    + '<button class="x" type="button" data-act="rdel" title="删除这一项">' + qSvg('ic_close') + '</button></div>').join('');
}
function gwDlgCur(){
  const list = (state.gw && state.gw.gateways) || [];
  let e = list.find(x => x.id === state.gwDlgId);
  if(!e){ e = gwBlank({ folder: state.gwDlgFolder || '' }); list.push(e); state.gwDlgId = e.id; }
  if(!e.rules) e.rules = [];
  if(!e.rules.length) e.rules.push({ method:'', url:'', wildcard:true, enabled:true });
  return e;
}
function gwDlgSyncSegs(){
  const e = gwDlgCur();
  const seg = (boxId, items, cur, attr) => {
    const box = document.getElementById(boxId); if(!box) return;
    box.innerHTML = items.map(([v, t]) =>
      '<button type="button" ' + attr + '="' + v + '"' + (v === cur ? ' class="on"' : '') + '>' + esc(t) + '</button>').join('');
  };
  seg('gwDlgLayer', GW_LAYERS, e.layer, 'data-layer');
  seg('gwDlgAction', GW_ACTIONS[e.layer] || GW_ACTIONS.l7, e.action, 'data-action');
  seg('gwDlgRuleType', GW_RULETYPES[e.layer] || GW_RULETYPES.l7, e.ruleType, 'data-rt');
  const desc = document.getElementById('gwDlgActionDesc');
  if(desc){
    const tbl = GW_ACTION_DESC[e.layer] || GW_ACTION_DESC.l7;
    desc.textContent = tbl[e.action] || '';
  }
  const row = document.getElementById('gwDlgShowInListRow');
  if(row) row.style.display = (e.action === 'block' || e.action === 'blockIn') ? '' : 'none';
}
let _gwDlgRollback = '';
let _gwDlgBaseSig = '';
let _gwDlgIsNew = false;

function gwDlgSnapshot(){
  const e = gwDlgCur();
  const sl = document.getElementById('gwDlgShowInList');
  return JSON.stringify({
    name: (document.getElementById('gwDlgName')?.value || '').trim(),
    layer: e.layer || 'l7',
    action: e.action || '',
    ruleType: e.ruleType || '',
    enabled: !!document.getElementById('gwDlgEnabled')?.checked,
    showInList: sl ? !!sl.checked : !!e.showInList,
    rules: (e.rules || []).map(r => ({ method: r.method || '', url: r.url || '', wildcard: r.wildcard !== false, enabled: r.enabled !== false }))
  });
}
function gwDlgIsDirty(){
  return gwDlgSnapshot() !== _gwDlgBaseSig;
}
function gwDlgRestoreRollback(){
  if(_gwDlgRollback && state.gw){
    try{ state.gw.gateways = JSON.parse(_gwDlgRollback); }catch(err){}
  }
}
function gwDlgOpen(id, folder){   // folder 非空 = 从该文件夹行的「新建规则」进来，新建的条目直接归它
  _gwDlgRollback = JSON.stringify((state.gw && state.gw.gateways) || []);
  _gwDlgIsNew = !id;
  state.gwDlgId = id || '';
  state.gwDlgFolder = folder || '';
  const e = gwDlgCur();
  document.getElementById('gwDlgName').value = e.name || '';
  document.getElementById('gwDlgEnabled').checked = e.enabled !== false;
  const sl = document.getElementById('gwDlgShowInList'); if(sl) sl.checked = !!e.showInList;
  const saveBtn = document.getElementById('gwDlgSave');
  if(saveBtn) saveBtn.textContent = _gwDlgIsNew ? '添加' : '保存';
  gwDlgSyncSegs(); gwDlgRulesRender();
  _gwDlgBaseSig = gwDlgSnapshot();
  document.getElementById('gwDlg').classList.add('show');
  document.getElementById('gwDlgOv').classList.add('show');
}
let _gwPendingReload = false;

function gwDlgClose(){
  document.getElementById('gwDlg').classList.remove('show');
  document.getElementById('gwDlgOv').classList.remove('show');
  // 关掉时若这条是新建的空规则（没名字也没填 URL），就撤掉，别留垃圾
  const list = (state.gw && state.gw.gateways) || [];
  const i = list.findIndex(x => x.id === state.gwDlgId);
  if(i >= 0){
    const e = list[i];
    if(!(e.name || '').trim() && !(e.rules || []).some(r => (r.url || '').trim())) list.splice(i, 1);
  }
  state.gwDlgId = '';
  state.gwDlgFolder = '';
  _gwDlgRollback = '';
  _gwDlgBaseSig = '';
  _gwDlgIsNew = false;
  if(_gwPendingReload){
    _gwPendingReload = false;
    gwLoad().then(()=>gwRender());
    return;
  }
  gwRender();
}
async function gwDlgSubmit(closeAfter){
  const e = gwDlgCur();
  e.name = (document.getElementById('gwDlgName').value || '').trim();
  e.enabled = document.getElementById('gwDlgEnabled').checked;
  const sl = document.getElementById('gwDlgShowInList');
  if(sl) e.showInList = sl.checked;
  const ok = await gwSave();
  if(!ok) return false;
  _gwDlgIsNew = false;
  const saveBtn = document.getElementById('gwDlgSave');
  if(saveBtn) saveBtn.textContent = '保存';
  _gwDlgRollback = JSON.stringify((state.gw && state.gw.gateways) || []);
  _gwDlgBaseSig = gwDlgSnapshot();
  gwRender();
  if(closeAfter !== false){
    gwDlgClose();
  }
  if(typeof toast === 'function') toast('已保存');
  return true;
}
function gwDlgSaveClick(){
  return gwDlgSubmit(true);
}
async function requestCloseGwDlg(){
  const dlg = document.getElementById('gwDlg');
  if(!dlg || !dlg.classList.contains('show')) return;
  if(!gwDlgIsDirty()){
    gwDlgRestoreRollback();
    gwDlgClose();
    return;
  }
  const ok = (typeof openConfirm === 'function')
    ? await openConfirm({ text: '有未保存的修改，确定放弃并关闭吗？', okText: '放弃' })
    : true;
  if(!ok) return;
  gwDlgRestoreRollback();
  gwDlgClose();
}
function gwDlgBind(){
  const dlg = document.getElementById('gwDlg'); if(!dlg || dlg.dataset.bound) return;
  dlg.dataset.bound = '1';
  dlg.addEventListener('click', async (ev) => {
    const lay = ev.target.closest('[data-layer]');
    if(lay){
      const e = gwDlgCur(); e.layer = lay.dataset.layer;
      const acts = GW_ACTIONS[e.layer].map(x => x[0]);
      if(acts.indexOf(e.action) < 0) e.action = acts[0];
      const rts = GW_RULETYPES[e.layer].map(x => x[0]);
      if(rts.indexOf(e.ruleType) < 0) e.ruleType = rts[0];
      gwDlgSyncSegs(); return;
    }
    const act = ev.target.closest('[data-action]');
    if(act){ const e = gwDlgCur(); e.action = act.dataset.action; gwDlgSyncSegs(); return; }
    const rt = ev.target.closest('[data-rt]');
    if(rt){ const e = gwDlgCur(); e.ruleType = rt.dataset.rt; gwDlgSyncSegs(); return; }
    const rdel = ev.target.closest('[data-act="rdel"]');
    if(rdel){
      const e = gwDlgCur(); const i = +rdel.closest('.gwd-rule').dataset.i;
      e.rules.splice(i, 1); if(!e.rules.length) e.rules.push({ method:'', url:'', wildcard:true, enabled:true });
      gwDlgRulesRender(); return;
    }
    const ron = ev.target.closest('[data-act="ron"]');
    if(ron){ const e = gwDlgCur(); e.rules[+ron.closest('.gwd-rule').dataset.i].enabled = ron.checked; return; }
  });
  dlg.addEventListener('input', (ev) => {
    const t = ev.target.closest('[data-act="rurl"]');
    if(t){ gwDlgCur().rules[+t.closest('.gwd-rule').dataset.i].url = t.value; }
  });
  document.getElementById('gwDlgAddRule').onclick = () => {
    gwDlgCur().rules.push({ method:'', url:'', wildcard:true, enabled:true }); gwDlgRulesRender();
  };
  document.getElementById('gwDlgX').onclick = requestCloseGwDlg;
  document.getElementById('gwDlgCancel').onclick = requestCloseGwDlg;
  document.getElementById('gwDlgSave').onclick = () => gwDlgSubmit(true);
  document.getElementById('gwDlgOv').onclick = requestCloseGwDlg;
  document.addEventListener('keydown', (e) => {
    if(e.defaultPrevented || e.key !== 'Escape') return;
    const d = document.getElementById('gwDlg');
    if(!d || !d.classList.contains('show')) return;
    const cfm = document.getElementById('cfmDlg');
    if(cfm && cfm.classList.contains('show')) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    requestCloseGwDlg();
  }, true);
  QSAVE.register('gwDlg', () => !!(document.getElementById('gwDlg')?.classList.contains('show')), () => gwDlgSubmit(false));
}

async function gwToggleEnabled(){
  if(!state.gwLoaded) await gwLoad();
  if(!state.gwLoaded){ toast('网关配置未载入，无法切换网关'); return; }
  const was = state.gw.enabled === true;
  state.gw.enabled = !was;
  gwRender();
  const ok = await gwSave(true);
  if(!ok){ state.gw.enabled = was; gwRender(); toast('未保存，已恢复原状态'); return; }
  // ：主界面顶栏图标要跟着变 —— 两个窗口各有一份 state，必须发信号。
  try{ localStorage.setItem(SYNC_KEY, String(Date.now())); }catch(e){}
  if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
  toast(state.gw.enabled ? '网关已启用' : '网关已禁用');
}
// （批二）：网关的导入/导出也改 .config（前端直接读写 state.gw），
// 与另三张列表同一套：全局导入、重名加全角序号、首次从（1）开始。
function gwImportFile(){
  if(!state.gwLoaded){ toast('网关配置尚未载入，无法导入'); return; }
  qingPickConfig(async (text) => {
    let d = null;
    try{ d = JSON.parse(text); }catch(e){ toast('文件不是合法 JSON'); return; }
    const items = Array.isArray(d) ? d : (d && Array.isArray(d.gateways) ? d.gateways
      : (d && Array.isArray(d.items) ? d.items : null));
    if(!items){ toast('文件里没有网关规则'); return; }
    const srcFolders = (d && Array.isArray(d.folders)) ? d.folders.filter(x => typeof x === 'string') : [];
    const fmap = {};
    srcFolders.forEach(f => {
      const nm = qingUniqName(f, x => (state.gw.folders || []).indexOf(x) >= 0);
      fmap[f] = nm;
      state.gw.folders.push(nm);
      gwSetOpen(nm, true);
    });
    let n = 0;
    items.forEach(it => {
      if(!it || typeof it !== 'object') return;
      const cp = JSON.parse(JSON.stringify(it));
      cp.id = gwNewId();
      const fo = String(cp.folder || '');
      cp.folder = fo ? (fmap[fo] !== undefined ? fmap[fo] : fo) : '';
      if(cp.folder && (state.gw.folders || []).indexOf(cp.folder) < 0) state.gw.folders.push(cp.folder);
      const base = String(cp.name || '未命名').trim();
      cp.name = qingUniqName(base, x => (state.gw.gateways || []).some(e => String(e.name || '') === x));
      if(!Array.isArray(cp.rules)) cp.rules = [];
      state.gw.gateways.push(cp); n++;
    });
    gwRender(); await gwSave();
    toast('已导入 ' + n + ' 条网关规则');
  });
}
// scope 为空 = 整表；{folders:[f]} = 只导出该文件夹（含组内规则）
function gwExportFile(scope){
  const sc = (scope && typeof scope === 'object') ? scope : null;
  const fset = new Set(sc ? (sc.folders || []) : []);
  const items = sc ? (state.gw.gateways || []).filter(e => fset.has(gwFolderOf(e))) : (state.gw.gateways || []);
  const folders = sc ? (state.gw.folders || []).filter(f => fset.has(f)) : (state.gw.folders || []);
  const data = { _type:'qing-gateway', _version: 2, enabled: !!state.gw.enabled, folders, gateways: items };
  const nm = (sc && folders.length === 1)
    ? (String(folders[0]).replace(/[\\/:*?"<>|]/g, '_') + '.config')
    : 'qing-gateway.config';
  qingConfigDownload(nm, data);
  toast('已导出 ' + items.length + ' 条网关规则');
}

// 独立网关窗口的启动入口
// ---- 网关「新建规则」意图（Ctrl+Shift+Alt+G / 菜单「添加规则」用）----
// 跨窗口只能靠 localStorage（与断点 ITC_OPEN_KEY 同款做法），并且**只生效一次**：
// 主窗口写、网关窗口读后立即删，避免下次打开窗口时又冒出一个空对话框。
const GW_NEW_KEY = 'qing.gw.new';
// K7：网关窗口消费预填信号（在 gwTakePendingNew 之后调用）。
// 新建时已经有一行空匹配项 → 优先填它；否则追加一行（与 gwDlgAddRule 同样的形状）。
function gwPrefillFromSignal(){
  const v = flowPrefillApply('gateway');
  if(!v) return;
  try{
    const cur = gwDlgCur();
    const rows = cur.rules || (cur.rules = []);
    if(rows.length === 1 && !rows[0].url) rows[0].url = v;
    else rows.push({ method:'', url:v, wildcard:true, enabled:true });
    gwDlgRulesRender();
    toast('已按当前会话预填网关匹配条件');
  }catch(e){}
}
function gwSetPendingNew(){ try{ localStorage.setItem(GW_NEW_KEY, String(Date.now())); }catch(e){} }
function gwTakePendingNew(){
  try{
    const v = localStorage.getItem(GW_NEW_KEY);
    if(!v) return false;
    localStorage.removeItem(GW_NEW_KEY);
    return (Date.now() - (+v)) < 5000;      // 5 秒内才算数（防陈旧意图）
  }catch(e){ return false; }
}

async function initGatewayWindow(){
  document.body.classList.add('gatewaywin');
  // ：让「菜单 → 添加规则」在窗口已开着时也生效。
  // ⚠ 必须放在 add('gatewaywin') **之后** —— bindPendingNewIntents 靠 body class
  // 判断「我是哪个窗口」，放在前面会读到空 class ⇒ 监听不注册（修复形同虚设）。
  try{ bindPendingNewIntents(); }catch(e){}
  document.title = '网关列表 — qing';
  try{ const t = localStorage.getItem(THEME_KEY); if(t) applyTheme(t, false); }catch(e){}
  // 以内核的有效值为准（system 模式下 WebView2 的 prefers-color-scheme 不等于 Windows 应用外观）
  try{ await syncThemeFromKernel(); }catch(e){}
  await gwLoad();
  gwRender(); gwBindRows(); gwDlgBind();
  // 主窗口点了「添加规则 / Shift+Alt+G」⇒ 本窗口起来后直接把新建对话框弹出来
  if(gwTakePendingNew()) gwDlgOpen('');
  gwPrefillFromSignal();
  const me = document.getElementById('gwEnabled');
  if(me) me.onchange = gwToggleEnabled;
  const nw = document.getElementById('gwNew');   if(nw) nw.onclick = () => gwDlgOpen('');
  const nwf = document.getElementById('gwNewFolder'); if(nwf) nwf.onclick = gwAddFolder;
  const im = document.getElementById('gwImport'); if(im) im.onclick = gwImportFile;
  const ex = document.getElementById('gwExport'); if(ex) ex.onclick = () => gwExportFile(false);
  const hp = document.getElementById('gwHelp');   if(hp) hp.onclick = () => toast('同一请求命中多条规则时按「仅允许 > 绕行 > 屏蔽 > 挂起」生效'
    + '（列表顺序只影响同优先级）；双击文件夹行展开 / 折叠；右键规则可编辑（改名在编辑对话框里）/ 移动到文件夹');
  // 一体式搜索（对齐断点/重写：点图标展开，展开时样式不跳动）
  const ico = document.getElementById('gwSearchIco'), se = document.getElementById('gwSearch');
  if(ico && se){
    ico.onclick = (ev) => { ev.preventDefault(); const w = document.getElementById('gwSearchWrap');
      w.classList.toggle('open'); if(w.classList.contains('open')) se.focus(); else { se.value=''; state.gwSearch=''; gwRender(); } };
    se.oninput = () => { state.gwSearch = se.value; gwRender(); };
    se.onkeydown = (e) => { if(e.key === 'Escape'){ se.value=''; state.gwSearch=''; gwRender(); se.blur(); } };
  }
  // 行右键：编辑 / 复制 / 删除
  const tb = document.getElementById('gwRows');
  if(tb){
    tb.addEventListener('contextmenu', (ev) => {
      const row = ev.target.closest('tr'); if(!row) return;
      ev.preventDefault();
      if(row.classList.contains('folder')){
        showGwFolderMenu(ev.clientX, ev.clientY, row.getAttribute('data-folder') || '');
        return;
      }
      const id = row.dataset.id; if(!id) return;
      showGwRowMenu(ev.clientX, ev.clientY, id);
    });
  }
  document.addEventListener('keydown', async (e) => {
    const k = String(e.key).toLowerCase();
    if(k === 'escape'){ gwDlgClose(); return; }
    if((e.ctrlKey || e.metaKey) && k === 'a'){
      const tag = (document.activeElement && document.activeElement.tagName) || '';
      if(tag !== 'INPUT' && tag !== 'TEXTAREA'){ e.preventDefault(); }
      return;
    }
    // ⚠ 原来这里按 Delete 会**把全部网关规则清空**（还没有确认框）—— 一个误按就毁配置。
    // 改成「删除右键选中的那一条」，与断点列表「先选中再删、且有确认」的安全惯例一致。
    if(e.key === 'Delete' || e.key === 'Backspace'){
      const dlg = $('#gwDlg');
      if(dlg && dlg.classList.contains('show')) return;
      const ae = document.activeElement;
      const tag = (ae && ae.tagName) || '';
      if(tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || (ae && ae.isContentEditable) || (ae && ae.closest && ae.closest('.bpdlgmask.show, .qd-mask.show'))) return;
      e.preventDefault();
      const list = (state.gw && state.gw.gateways) || [];
      const exist = new Set(list.map(x => x.id));
      let targets = [];
      if(state.gwSel instanceof Set && state.gwSel.size){
        targets = Array.from(state.gwSel).filter(id => exist.has(id));
      } else if(state.gwMenuId && exist.has(state.gwMenuId)){
        targets = [state.gwMenuId];
      }
      if(!targets.length){ toast('请先选中一条规则'); return; }
      if(targets.length === 1){
        await gwDeleteRow(targets[0]);
      } else {
        const okDel = await openConfirm({ text: '确定删除已选中的 ' + targets.length + ' 条网关规则？', okText: '删除' });
        if(!okDel) return;
        const delSet = new Set(targets);
        state.gw.gateways = list.filter(x => !delSet.has(x.id));
        targets.forEach(id => { if(state.gwSel instanceof Set) state.gwSel.delete(id); });
        state.gwMenuId = '';
        gwRender(); await gwSave();
        toast('已删除 ' + targets.length + ' 条规则');
      }
    }
    // Ctrl+Shift+N = 新建文件夹（与断点列表同一套快捷键）
    if((e.ctrlKey || e.metaKey) && e.shiftKey && k === 'n'){
      const tag = (document.activeElement && document.activeElement.tagName) || '';
      if(tag === 'INPUT' || tag === 'TEXTAREA') return;
      e.preventDefault(); gwAddFolder();
    }
  });
  if(typeof window.subscribeConfigChanges === 'function'){
    let lastGwTipAt = 0;
    window.subscribeConfigChanges(['gateway'], async function(){
      const dlg = document.getElementById('gwDlg');
      const dlgOpen = !!(dlg && dlg.classList.contains('show'));
      if(dlgOpen){
        // 网关弹窗直接引用并修改 state.gw.gateways，打开期间延后重载以免覆盖用户草稿
        _gwPendingReload = true;
        if(gwDlgIsDirty()){
          const now = Date.now();
          if(now - lastGwTipAt > 3000){
            lastGwTipAt = now;
            if(typeof toast === 'function') toast('网关规则已在其他位置更新，关闭编辑框后将刷新');
          }
        }
        return;
      }
      await gwLoad();
      gwRender();
    });
  }
  hideBootMask();
}

// 行右键菜单（自包含，避免与主界面菜单的定位/隐藏逻辑纠缠）
// 行右键菜单（自包含，避免与主界面菜单的定位/隐藏逻辑纠缠）
function gwRowMenuClose(){
  const m = document.getElementById('gwMenu');
  if(m){ if(window.QMOTION) QMOTION.leaveAndRemove(m, 'menu'); else m.remove(); }
  const s = document.getElementById('gwMenuSub');
  if(s){ if(window.QMOTION) QMOTION.leaveAndRemove(s, 'menu'); else s.remove(); }
}
// ⚠ 菜单按 **id** 而不是下标定位：菜单打开期间用户可能触发了重绘/重排（移动、上下移），
// 用下标会在重排后指到隔壁那条上。
function showGwRowMenu(x, y, id){
  gwRowMenuClose();
  const list = (state.gw && state.gw.gateways) || [];
  if(list.findIndex(e => e.id === id) < 0) return;
  state.gwMenuId = id;
  const m = document.createElement('div');
  m.id = 'gwMenu'; m.className = 'colmenu show';
  m.style.position = 'fixed'; m.style.zIndex = 'var(--z-dialog2)';
  const _i = list.findIndex(e => e.id === id);
  // ：首/末行的上移/下移原先亮着却静默无效 -> 按边界置灰并给出原因。
  m.innerHTML = menuRender([
    { label:'编辑', attr:{'data-c':'edit'}, always:true },
    { label:'复制一份', attr:{'data-c':'copy'}, always:true },
    { label:'移动到', attr:{'data-c':'move'}, sub:true, always:true },
    { label:'上移', attr:{'data-c':'up'}, always:true, disabled:_i <= 0, why:'已经是第一条' },
    { label:'下移', attr:{'data-c':'down'}, always:true, disabled:_i >= list.length - 1, why:'已经是最后一条' },
    { sep:true },
    { label:'删除', attr:{'data-c':'del'}, always:true },
  ], {}, { cls:'item' }).html;
  document.body.appendChild(m);
  // ：改为 append 之后走 ctxPlace（原先在 append 前写死 170/190 估算，量不到真实尺寸）
  ctxPlace(m, x, y, 6);
  m.addEventListener('click', async (ev) => {
    const it = ev.target.closest('[data-c]'); if(!it) return;
    if(it.classList.contains('disabled')){ if(it.dataset.why) toast(it.dataset.why); return; }
    const c = it.dataset.c;
    // ：点击展开 / 再点收起（先别关主菜单，子菜单要贴着这一项）
    if(c === 'move'){ if(window.SUBHOVER && SUBHOVER.press) SUBHOVER.press(it); return; }
    gwRowMenuClose();
    if(c === 'edit'){ gwDlgOpen(id); return; }
    const i = list.findIndex(e => e.id === id); if(i < 0) return;
    if(c === 'copy'){ const cp = JSON.parse(JSON.stringify(list[i])); cp.id = gwNewId();
      cp.name = (list[i].name || '未命名') + ' 副本'; list.splice(i + 1, 0, cp); }
    if(c === 'up' && i > 0){ const t = list[i - 1]; list[i - 1] = list[i]; list[i] = t; }
    if(c === 'down' && i < list.length - 1){ const t = list[i + 1]; list[i + 1] = list[i]; list[i] = t; }
    if(c === 'del'){ await gwDeleteRow(id); return; }
    gwRender(); await gwSave();
  });
}

// 「移动到 → 文件夹」子菜单（与断点列表同款二级菜单）
function showGwMoveMenu(){
  const old = document.getElementById('gwMenuSub'); if(old) old.remove();
  const m = document.getElementById('gwMenu'); if(!m) return;
  const sub = document.createElement('div');
  sub.id = 'gwMenuSub'; sub.className = 'colmenu show';
  sub.style.position = 'fixed'; sub.style.zIndex = 'calc(var(--z-dialog2) + 1)';
  let html = '<div class="item" data-mv=""><span class="tick"></span><span>根目录</span></div>';
  ((state.gw && state.gw.folders) || []).forEach(f => {
    html += '<div class="item" data-mv="' + esc(f) + '"><span class="tick"></span><span>' + esc(f) + '</span></div>';
  });
  if(!((state.gw && state.gw.folders) || []).length)
    html += '<div class="item dis"><span class="tick"></span><span>（暂无文件夹）</span></div>';
  sub.innerHTML = html;
  document.body.appendChild(sub);
  const r = m.getBoundingClientRect();
  // ：贴「移动到」那一项展开，统一走 ctxSubPlace
  ctxSubPlace(sub, m.querySelector('[data-c="move"]') || m, -2);
  sub.addEventListener('click', async (ev) => {
    const it = ev.target.closest('[data-mv]'); if(!it) return;
    const to = it.getAttribute('data-mv') || '';
    const e = ((state.gw && state.gw.gateways) || []).find(x => x.id === state.gwMenuId);
    gwRowMenuClose();
    if(!e) return;
    e.folder = to;
    gwRender(); await gwSave();
    toast(to ? '已移动到「' + to + '」' : '已移回根目录');
  });
}

// ---------- 文件夹（对齐断点列表：底栏「新建文件夹」+ 双击折叠 + 右键重命名/删除）----------

async function gwAddFolder(){
  if(!state.gwLoaded){ toast('网关配置尚未载入，已跳过'); return; }
  bpPrompt('新建文件夹', '', async (name) => {
    if(state.gw.folders.indexOf(name) >= 0){ toast('同名文件夹已存在'); return; }
    state.gw.folders.push(name);
    gwSetOpen(name, true);
    gwRender(); await gwSave();
    toast('已新建文件夹「' + name + '」');
  });
}
async function gwRenameFolder(old){
  bpPrompt('重命名文件夹', old, async (name) => {
    if(name === old) return;
    if(state.gw.folders.indexOf(name) >= 0){ toast('同名文件夹已存在'); return; }
    state.gw.folders[state.gw.folders.indexOf(old)] = name;
    state.gw.gateways.forEach(e => { if(e.folder === old) e.folder = name; });
    if(state.gw.collapsed && Object.prototype.hasOwnProperty.call(state.gw.collapsed, old)){
      state.gw.collapsed[name] = state.gw.collapsed[old];
      delete state.gw.collapsed[old];
    }
    gwRender(); await gwSave();
    toast('已重命名为「' + name + '」');
  });
}
// （批二）：删文件夹 = 连同组内规则一起删（原来是「移回根目录、不删规则」）。
async function gwDeleteFolder(f){
  const n = state.gw.gateways.filter(e => gwFolderOf(e) === f).length;
  const text = n > 0
    ? ('确定删除文件夹「' + f + '」及其下的 ' + n + ' 条规则？删除后将无法恢复！')
    : ('确定删除文件夹「' + f + '」？删除后将无法恢复！');
  const _okDel = await openConfirm({ text, okText: '删除' });
  if(!_okDel) return;
  state.gw.gateways = state.gw.gateways.filter(e => gwFolderOf(e) !== f);
  state.gw.folders = state.gw.folders.filter(x => x !== f);
  if(state.gw.collapsed) delete state.gw.collapsed[f];
  if(state.gwSelF) state.gwSelF.delete(f);
  gwRender(); await gwSave();
  toast('已删除文件夹「' + f + '」');
}
// 混选（文件夹 + 规则）删除：提示里分开报夹数与条数
async function gwDeleteSel(f, ids){
  const sel = Array.from(new Set(ids || []));
  const nIn = ((state.gw && state.gw.gateways) || []).filter(e => gwFolderOf(e) === f).length;
  const parts = [];
  if(f) parts.push('1 个文件夹');
  if(sel.length) parts.push(sel.length + ' 条规则');
  const ok = await openConfirm({ text: '确定删除选中的 ' + parts.join('和 ') + '？删除后将无法恢复！', okText:'删除' });
  if(!ok) return;
  const idSet = new Set(sel);
  state.gw.gateways = ((state.gw && state.gw.gateways) || []).filter(e => gwFolderOf(e) !== f && !idSet.has(e.id));
  if(f){
    state.gw.folders = state.gw.folders.filter(x => x !== f);
    if(state.gw.collapsed) delete state.gw.collapsed[f];
  }
  state.gwSel.clear();
  if(state.gwSelF) state.gwSelF.clear();
  gwRender(); await gwSave();
  toast('已删除 ' + parts.join('和'));
}
// 文件夹排序（只在文件夹之间换位）
async function gwMoveFolder(f, dir){
  const arr = (state.gw && state.gw.folders) || [];
  const i = arr.indexOf(f), j = i + dir;
  if(i < 0 || j < 0 || j >= arr.length) return;
  const t = arr[i]; arr[i] = arr[j]; arr[j] = t;
  gwRender(); await gwSave();
}
// 删一条规则：带确认（原来行右键的「删除」是**不确认直接删**的）
async function gwDeleteRow(id){
  const list = (state.gw && state.gw.gateways) || [];
  const i = list.findIndex(e => e.id === id);
  if(i < 0) return;
  const _okDel = await openConfirm({ text: '确定删除网关规则「' + (list[i].name || '未命名') + '」？', okText: '删除' });
  if(!_okDel) return;
  list.splice(i, 1);
  if(state.gwSel instanceof Set) state.gwSel.delete(id);
  state.gwMenuId = '';
  gwRender(); await gwSave();
  toast('已删除');
}
// （批二）：文件夹右键菜单，与另三张列表同构。
// 若当前有选中的规则（gwSel），视为「文件夹 + 规则混选」：只开放 启用/禁用、删除、导入、导出。
function showGwFolderMenu(x, y, f){
  gwRowMenuClose();
  const mixed = !!(state.gwSel && state.gwSel.size);
  const list = (state.gw && state.gw.gateways) || [];
  const groupIds = list.filter(e => gwFolderOf(e) === f).map(e => e.id);
  const allIds = mixed ? groupIds.concat(Array.from(state.gwSel)) : groupIds;
  const allOn = allIds.length > 0 && allIds.every(id => { const e = list.find(x => x.id === id); return !!(e && e.enabled); });
  const open = gwIsOpen(f);
  // ：原先用 .dis —— 但 .colmenu 只有 .item.disabled 的样式，置灰形同虚设。
  // 统一改成 .disabled + 原因，并接入统一渲染器。
  const m = document.createElement('div');
  m.id = 'gwMenu'; m.className = 'colmenu show';
  m.style.position = 'fixed'; m.style.zIndex = 'var(--z-dialog2)';
  m.innerHTML = menuRender([
    { label:'新建规则', attr:{'data-f':'new'}, always:true, disabled:mixed, why:'混选时不支持新建规则' },
    { label:(allOn ? '禁用' : '启用'), attr:{'data-f':(allOn ? 'disable' : 'enable')}, always:true },
    { label:'重命名', attr:{'data-f':'rename'}, always:true, disabled:(mixed || open), why:(open ? '文件夹展开时不支持重命名' : '混选时不支持重命名') },
    { sep:true },
    { label:'上移', attr:{'data-f':'fup'}, always:true, disabled:mixed, why:'混选时不支持上移' },
    { label:'下移', attr:{'data-f':'fdown'}, always:true, disabled:mixed, why:'混选时不支持下移' },
    { sep:true },
    { label:'导入', attr:{'data-f':'import'}, always:true },
    { label:'导出', attr:{'data-f':'export'}, always:true },
    { sep:true },
    { label:'删除', attr:{'data-f':'del'}, always:true },
  ], {}, { cls:'item' }).html;
  document.body.appendChild(m);
  // ：改为 append 之后走 ctxPlace（原先在 append 前写死 190/150 估算）
  ctxPlace(m, x, y, 6);
  m.addEventListener('click', async (ev) => {
    const it2 = ev.target.closest('[data-f]');
    if(!it2 || it2.classList.contains('disabled')){ if(it2 && it2.dataset.why) toast(it2.dataset.why); return; }
    const c = it2.dataset.f; gwRowMenuClose();
    if(c === 'new'){ gwDlgOpen('', f); return; }
    if(c === 'enable' || c === 'disable'){ await gwApplyEnabled(allIds, c === 'enable'); return; }
    if(c === 'rename'){ await gwRenameFolder(f); return; }
    if(c === 'fup'){ await gwMoveFolder(f, -1); return; }
    if(c === 'fdown'){ await gwMoveFolder(f, 1); return; }
    if(c === 'import'){ gwImportFile(); return; }
    if(c === 'export'){ gwExportFile({ folders: [f] }); return; }
    if(c === 'del'){
      if(mixed) await gwDeleteSel(f, Array.from(state.gwSel));
      else await gwDeleteFolder(f);
      return;
    }
  });
}


// ---------- 网关：主窗口侧的顶栏交互（左键切总开关 / 右键快捷菜单）----------
// 主窗口不持有整份网关配置，按需拉取一次即可（菜单里要列规则名与勾选态）。
async function gwQuickLoad(){
  try{
    const r = await fetch(CORE + '/api/gateway', { cache:'no-store' });
    if(!r.ok) return null;
    return await r.json();
  }catch(e){ return null; }
}
let _gwQuickData = null;
let _gwQuickSaving = false;
let _gwQuickDirty = false;
let _gwQuickSeq = 0;
let _gwQuickConfirmed = null;

function gwQuickCaptureSnap(j){
  const ents = (j && Array.isArray(j.gateways)) ? j.gateways.map(e => !!(e && e.enabled)) : [];
  return { enabled: !!(j && j.enabled === true), ents };
}

function gwQuickRestoreSnap(j, snap){
  if(!j || !snap) return;
  j.enabled = !!snap.enabled;
  if(Array.isArray(j.gateways)){
    j.gateways.forEach((e, i) => {
      if(e && i < snap.ents.length) e.enabled = snap.ents[i];
    });
  }
}

// 原地同步顶栏网关快捷菜单的开关态与置灰态，避免重设 innerHTML 销毁节点吞掉快速连点。
function gwQuickMenuSyncDOM(j){
  const m = document.getElementById('gwQMenu');
  if(!m || !m.isConnected || !j) return;
  const on = j.enabled === true;
  const locked = !on;
  const lockedWhy = '网关总开关已禁用，请先启用';
  const tgl = m.querySelector('.item[data-c="toggle"] > span:nth-child(2)');
  if(tgl) tgl.textContent = on ? '禁用' : '启用';
  const ents = j.gateways || [];
  m.querySelectorAll('.item[data-i]').forEach(el => {
    const e = ents[+el.dataset.i];
    el.classList.toggle('disabled', locked);
    el.setAttribute('aria-disabled', locked ? 'true' : 'false');
    if(locked) el.setAttribute('data-why', lockedWhy);
    else el.removeAttribute('data-why');
    const tk = el.querySelector('.tick');
    if(tk && e) tk.textContent = e.enabled ? '✓' : '';
  });
}

function gwQuickSyncUI(j){
  if(j) state.gwQuickOn = j.enabled === true;
  if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
  gwQuickMenuSyncDOM(j);
}

// 串行合并写回网关配置：连点期间只保留最新终态，避免并发 PUT 乱序覆盖。
async function gwQuickFlush(){
  if(_gwQuickSaving){ _gwQuickDirty = true; return; }
  _gwQuickSaving = true;
  try{
    while(_gwQuickDirty){
      _gwQuickDirty = false;
      const j = _gwQuickData;
      if(!j) break;
      const sentSeq = _gwQuickSeq;
      const sentSnap = gwQuickCaptureSnap(j);
      let ok = false;
      let errMsg = '';
      try{
        const resp = await coreFetch(CORE + '/api/gateway', {
          method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j),
        });
        if(resp.ok){
          ok = true;
          try{ localStorage.setItem(SYNC_KEY, String(Date.now())); }catch(e2){}
        }else{
          errMsg = 'HTTP ' + resp.status;
        }
      }catch(e){
        errMsg = coreErrText(e);
      }
      if(ok){
        _gwQuickConfirmed = sentSnap;
      }else if(!_gwQuickDirty && _gwQuickSeq === sentSeq){
        gwQuickRestoreSnap(j, _gwQuickConfirmed);
        gwQuickSyncUI(j);
        toast('网关保存失败：' + (errMsg || '已恢复原状态'));
      }
    }
  }finally{
    _gwQuickSaving = false;
  }
}

async function gwQuickToggle(){
  const menuOpen = !!(document.getElementById('gwQMenu') && document.getElementById('gwQMenu').isConnected);
  let j = _gwQuickData;
  if(!j || (!menuOpen && !_gwQuickSaving)){
    const fresh = await gwQuickLoad();
    if(!fresh){ toast('网关配置未载入，无法切换网关'); return; }
    j = fresh;
    _gwQuickData = j;
  }
  if(!_gwQuickSaving) _gwQuickConfirmed = gwQuickCaptureSnap(j);
  const want = !(j.enabled === true);
  j.enabled = want;
  _gwQuickSeq++;
  _gwQuickDirty = true;
  gwQuickSyncUI(j);
  toast(want ? '网关已启用' : '网关已禁用');
  return gwQuickFlush();
}
async function gwQuickMenu(x, y){
  const j = await gwQuickLoad();
  if(j){
    _gwQuickData = j;
    if(!_gwQuickSaving) _gwQuickConfirmed = gwQuickCaptureSnap(j);
  }
  const old = document.getElementById('gwQMenu'); if(old) old.remove();
  const m = document.createElement('div');
  m.id = 'gwQMenu'; m.className = 'colmenu show';
  m.style.position = 'fixed'; m.style.zIndex = 'calc(var(--z-dialog2) + 10)';
  const paint = () => {
    const cur = _gwQuickData || j;
    const on = !!(cur && cur.enabled === true);
    const locked = !on;
    const lockedWhy = locked ? ' data-why="网关总开关已禁用，请先启用"' : '';
    // 总开关纯文字切换（不打勾），与重写/断点/左上角调试菜单保持一致
    let h = '<div class="item" data-c="toggle"><span class="tick"></span><span>'
          + (on ? '禁用' : '启用') + '</span><span class="arrow">Ctrl+Shift+G</span></div>';
    const ents = (cur && cur.gateways) || [];
    h += '<div class="sep"></div>';
    if(ents.length){
      ents.forEach((e, i) => {
        h += '<div class="item' + (locked ? ' disabled' : '') + '" data-i="' + i + '"' + lockedWhy + '><span class="tick">' + (e.enabled ? '✓' : '') + '</span><span>规则'
          + (i + 1) + ': ' + esc(e.name || '未命名') + '</span></div>';
      });
    } else {
      h += '<div class="item disabled"><span class="tick"></span><span>（暂无规则）</span></div>';
    }
    h += '<div class="sep"></div>'
      + '<div class="item" data-c="add"><span class="tick"></span><span>添加规则</span><span class="arrow">Shift+Alt+G</span></div>'
      + '<div class="item" data-c="manage"><span class="tick"></span><span>管理规则</span><span class="arrow">Alt+G</span></div>';
    m.innerHTML = h;
  };
  paint();
  document.body.appendChild(m);
  ctxPlace(m, x, y, 8);
  // 本菜单是异步上屏的（先 await gwQuickLoad）⇒ 补一次层同步，确保点外关闭与模态锁定立刻生效
  try{ LAYER.sync(); }catch(e){}
  m.addEventListener('click', (ev) => {
    const it = ev.target.closest('.item'); if(!it) return;
    if(it.classList.contains('disabled')){
      if(it.dataset.why) toast(it.dataset.why);
      return;
    }
    const c = it.dataset.c;
    if(c === 'toggle'){
      gwQuickToggle();
      return;
    }
    if(c === 'manage'){
      if(window.QMOTION) QMOTION.leaveAndRemove(m, 'menu'); else m.remove();
      if(typeof openGatewayWindow === 'function') openGatewayWindow(); else toast('当前环境不支持独立网关窗口');
      return;
    }
    if(c === 'add'){
      if(window.QMOTION) QMOTION.leaveAndRemove(m, 'menu'); else m.remove();
      if(typeof openGatewayWindow === 'function'){ openGatewayWindow(); gwSetPendingNew(); }
      else toast('当前环境不支持独立网关窗口');
      return;
    }
    if(it.dataset.i !== undefined && _gwQuickData){
      const e = (_gwQuickData.gateways || [])[+it.dataset.i];
      if(e){
        if(!_gwQuickSaving) _gwQuickConfirmed = gwQuickCaptureSnap(_gwQuickData);
        const want = !e.enabled;
        e.enabled = want;
        _gwQuickSeq++;
        _gwQuickDirty = true;
        gwQuickSyncUI(_gwQuickData);
        toast((e.name || '规则') + (want ? ' 已启用' : ' 已禁用'));
        gwQuickFlush();
      }
    }
  });
}

// ---------- 独立「二维码」窗口（/qr，R5）----------
// 输入（可编辑 URL，上限 512）+ 容错级别（L/M/Q/H）+ 下载 + 二维码。
// URL 由主窗口经 localStorage 信号（QR_URL_KEY）送来；本窗口监听 storage 变化实时刷新 ——
// 所以窗口已经开着时换一条会话，二维码也会跟着变（不用重新开窗）。
const QR_ECC_LABEL = { L:'Low', M:'Medium', Q:'Quartile', H:'High' };

function qrPaint(){
  const ta = $('#qwInput'), cnt = $('#qwCount');
  if(cnt) cnt.textContent = String((ta && ta.value || '').length) + '/512';
  const st = $('#qwStage'); if(!st) return;
  const url = (ta && ta.value) || '';
  if(!url){ st.innerHTML = '<span class="qrp-empty">没有可生成的内容</span>'; return; }
  const ecc = ($('#qwEcc') || {}).value || 'M';
  try{
    const qr = qrcode(0, ecc);
    qr.addData(url);
    qr.make();
    st.innerHTML = qr.createSvgTag({ cellSize: 6, margin: 2 });
  }catch(e){
    st.innerHTML = '<span class="qrp-empty">内容过长，无法生成二维码</span>';
  }
}

// 收信号：主窗口写 QR_URL_KEY → 本窗口 storage 事件 / 首次加载时读取
function qrLoadFromSignal(){
  try{
    const v = localStorage.getItem(QR_URL_KEY);
    if(v == null) return false;
    const ta = $('#qwInput');
    if(!ta) return false;
    ta.value = v;
    qrPaint();
    return true;
  }catch(e){ return false; }
}

// 保存为 PNG：把模块画到 canvas 再导出（SVG 直接下载在部分环境打不开）
function qrSavePNG(){
  const url = ($('#qwInput') || {}).value || '';
  if(!url){ toast('没有可生成的内容'); return; }
  const ecc = ($('#qwEcc') || {}).value || 'M';
  let qr;
  try{ qr = qrcode(0, ecc); qr.addData(url); qr.make(); }
  catch(e){ toast('内容过长，无法生成二维码'); return; }
  const n = qr.getModuleCount(), cs = 8, m = 4, px = (n + m * 2) * cs;
  const cv = document.createElement('canvas'); cv.width = cv.height = px;
  const g = cv.getContext('2d');
  g.fillStyle = '#fff'; g.fillRect(0, 0, px, px);
  g.fillStyle = '#000';
  for(let r = 0; r < n; r++) for(let c = 0; c < n; c++){
    if(qr.isDark(r, c)) g.fillRect((c + m) * cs, (r + m) * cs, cs, cs);
  }
  cv.toBlob(function(b){
    if(!b){ toast('导出失败'); return; }
    qingDownload('qing-qrcode.png', b);
  }, 'image/png');
}

async function initQRWindow(){
  document.body.classList.add('qrwin');
  document.title = '二维码 — qing';
  try{ const t = localStorage.getItem(THEME_KEY); if(t) applyTheme(t, false); }catch(e){}
  try{
    const tr = await fetch(CORE + '/api/theme');
    if(tr.ok){ applyThemeKernel(await tr.json()); }
  }catch(e){}

  const ta = $('#qwInput');
  if(ta){
    ta.oninput = qrPaint;
    const cp = $('#qwCopy'); if(cp) cp.onclick = function(){ copyText(ta.value, '已复制'); };
    const ec = $('#qwEcc');  if(ec) ec.onchange = qrPaint;
    const dl = $('#qwDown'); if(dl) dl.onclick = qrSavePNG;
  }
  window.addEventListener('storage', function(e){ if(e && e.key === QR_URL_KEY) qrLoadFromSignal(); });

  qrLoadFromSignal();   // 没有信号时也把计数与空态画出来
  hideBootMask();       // 窗口立刻显示，遮罩在这里淡出（同其它独立窗口）
}

async function init(){
  bootMark('initStart');
  // 统一下拉（QSEL）：所有窗口共用同一份界面 → 先把静态位点挂上；
  // 动态重渲染的位点由各自渲染函数末尾再调 qsEnhance(root)。
  try{ qsEnhance(document); }catch(e){ console.warn('qsel', e); }
  // ：深色 tooltip 必须在所有子窗口 early-return 之前挂好，
  // 否则 title→data-tip 机制在子窗口删了 title 却没人渲染（原生黄条也丢了）。
  try{ mountTooltips(); }catch(e){}
  // 独立子窗共用的在线状态初始化：这些窗口此前从不探测 /api/health，
  // state.coreOnline 恒为 false ⇒ 菜单项整片按「内核未连接」禁用。
  // 主界面不在此列：它的在线标志由 probeOnline 自愈循环维护（含离线重连），
  // 这里抢着改会绕过那条重连路径。
  if(SETTINGS_WIN || REWRITE_WIN || REWRITE_EDIT_WIN || DYN_ASSIST_WIN || MOD_ASSIST_WIN ||
     DETAIL_WIN || BREAKPOINT_WIN || BPEDIT_WIN || BPEXEC_WIN || BPRES_WIN || GATEWAY_WIN ||
     QR_WIN || AI_WIN || SSL_WIN || UPSTREAM_WIN || MCP_WIN_PAGE || THROTTLE_WIN_PAGE || HOSTS_WIN_PAGE ||
     MIRROR_WIN || SCRIPT_WIN || SCRIPT_EDIT_WIN || SCRIPT_TPL_WIN || !!TOOL_WIN_KIND){
    // 子窗页面本身由本机内核刚下发，先乐观置在线并后台并发校验，
    // 消除首屏串行阻塞在 /api/health 往返上的耗时。
    state.coreOnline = true;
    ensureCoreOnline();
    // 窗口重新可见时复检一次（节流在 ensureCoreOnline 内部）。
    window.addEventListener('qing:win-vis', function(e){
      if(e && e.detail && e.detail.visible === false) return;
      ensureCoreOnline();
    });
  }
  // 兜底：若 init 中途抛错、没走到 hideBootMask，也要在 3s 后解除启动动画抑制，
  // 否则「无动画」会永久生效（比跳变更糟）。
  setTimeout(()=>{ try{ document.body.classList.remove('booting'); }catch(e){} }, 3000);
  // 统一所有子窗口的 Ctrl+A 兜底（定义在常驻的 rules_breakpoint.js）
  if(typeof bindCtrlAGuard === 'function') bindCtrlAGuard();
  // 独立设置窗口：只初始化设置面板后即退出，不进入主界面逻辑
  if(SETTINGS_WIN){ await initSettingsWindow(); return; }
  // 独立重写窗口：只初始化规则编辑器后即退出
  if(REWRITE_WIN){ await initRewriteWindow(); return; }
  // 独立重写详情窗口
  if(REWRITE_EDIT_WIN){ await initRewriteEditWindow(); return; }
  // 独立动态替换「变量助手」窗口
  if(DYN_ASSIST_WIN){ await initDynamicAssistWindow(); return; }
  // 独立局部修改「修改助手」窗口
  if(MOD_ASSIST_WIN){ await initModifyAssistWindow(); return; }
  // 独立会话详情窗口：只显示请求/响应详情
  if(DETAIL_WIN){ await initDetailWindow(); return; }
  // 独立断点窗口：断点列表（管理规则）/ 断点执行器（处置被拦请求）
  if(BREAKPOINT_WIN){ await initBreakpointWindow(); return; }
  // 独立断点详情窗
  if(BPEDIT_WIN){ await initBpEditWindow(); return; }
  if(BPEXEC_WIN){ await initBpexecWindow(); return; }
  if(BPRES_WIN){ state.bpExec.phase = 'response'; await initBpexecWindow(); return; }
  // 独立网关窗口：只初始化网关列表后即退出
  if(GATEWAY_WIN){ await initGatewayWindow(); return; }  // 独立拦截器窗口：镜像 / 脚本规则的统一列表。
  // 独立二维码窗口（R5）：只渲染二维码页后即退出。
  if(QR_WIN){ await initQRWindow(); return; }
  // 独立 AI 助手窗口（/ai）：只初始化 AI 面板后即退出（与其它独立窗口同构）。
  if(AI_WIN){ if(typeof initAIWindow === 'function') await initAIWindow(); return; }
  // 独立 SSL 代理窗口：只初始化 SSL 策略列表后即退出。
  if(SSL_WIN){ await initSSLWindow(); return; }
  if(UPSTREAM_WIN){ await initUpstreamWindow(); return; }
  // 独立 MCP / 网络限制 / Hosts 管理窗口：由各自模块初始化，此处同步主题后即早退，避免穿透执行主窗口逻辑。
  if(MCP_WIN_PAGE || THROTTLE_WIN_PAGE || HOSTS_WIN_PAGE){
    try{ const t = localStorage.getItem(THEME_KEY); if(t) applyTheme(t, false); }catch(e){}
    if(document.documentElement && document.documentElement.dataset && document.documentElement.dataset.ssrTheme){
      try{ syncThemeFromKernel().catch(()=>{}); }catch(e){}
    }else{
      try{ await syncThemeFromKernel(); }catch(e){}
    }
    return;
  }
  // 工具类窗口：代理终端 / 编解码 / 开发小工具 / IP 查询 / cURL 选项 / 反向代理。
  // 六个窗口共用本页，只跑各自的初始化，主界面逻辑（SSE / 列表 / 快捷键）全部跳过。
  if(TOOL_WIN_KIND){ await initToolWindows(); return; }
  //
  // ⚠ 它的入口函数定义在文档**末尾**的独立 <script> 块里，而 init 是在本块内
  // 联执行的（早于末尾块被解析）——**函数声明不跨 script 块提升**，直接调用会
  // `ReferenceError: initInterceptWindow is not defined`。本轮自验就真踩了这个。
  // 所以这里等到 DOMContentLoaded：那时全文所有 script 都已解析完毕。
  // ：/intercept 已拆成 /mirror 与 /script，三者共用同一个初始化函数。
  // /script 使用独立脚本列表实现，与镜像列表解耦。
  // 三个函数定义在文档末尾的独立 <script> 块里，不跨块提升 ⇒ 同样要等 DOMContentLoaded。
  if(SCRIPT_WIN){
    if(typeof initScriptWindow === 'function'){ initScriptWindow(); }
    else { window.addEventListener('DOMContentLoaded', function(){ try{ initScriptWindow(); }catch(e){} }); }
    return;
  }
  if(SCRIPT_EDIT_WIN){
    if(typeof initScriptEditWindow === 'function'){ initScriptEditWindow(); }
    else { window.addEventListener('DOMContentLoaded', function(){ try{ initScriptEditWindow(); }catch(e){} }); }
    return;
  }
  if(SCRIPT_TPL_WIN){
    if(typeof initScriptTplWindow === 'function'){ initScriptTplWindow(); }
    else { window.addEventListener('DOMContentLoaded', function(){ try{ initScriptTplWindow(); }catch(e){} }); }
    return;
  }
  if(MIRROR_WIN){
    if(typeof initInterceptWindow === 'function'){ await initInterceptWindow(); }
    else { window.addEventListener('DOMContentLoaded', function(){ try{ initInterceptWindow(); }catch(e){} }); }
    return;
  }

  // 主窗口菜单快捷键与 Tab 方向键切换（定义在 tool_windows.js，仅主窗口需要，绝不放在子窗早退之前）
  if(typeof bindMenuShortcuts === 'function') bindMenuShortcuts();
  if(typeof bindTabNavAltArrows === 'function') bindTabNavAltArrows();

  bindFilter(); bindSubTabs(); bindCertModal(); bindSettingsDrawer();
  bindCrossWindowSync();                       // 跨窗口同步（独立设置窗口改动 → 主窗口刷新）
  if(typeof window.subscribeConfigChanges === 'function'){
    window.subscribeConfigChanges(['rewrite', 'breakpoint', 'gateway', 'throttle', 'mirror', 'script', 'ssl'], function(){
      if(typeof refreshUIFromServer === 'function') refreshUIFromServer();
    });
  }
  bindAddRule(); bindTopActions(); bindListEvents(); bindFlowMenu(); renderChips(); bindTheme();
  bindReplayDialog();                          // 编辑并重发：请求编辑器
  startBpWatch();                              // 断点：轮询挂起状态 + 维护「暂停」标记
  bindDetMenu();                               // 详情区右键菜单（收起/展开/最大化/新窗口打开/自定义选项卡）
  codegenBind();                               // 生成代码弹窗（R7）
  applyTabVisibility();                        // 选项卡显示偏好（默认全显示）
  renderKindBar();                             // 资源类型筛选行（All / HTTP / HTTPS / …）
  bindFindRowsOnce();                          // 结构化搜索行的全局关闭/Esc
  renderFindRows();                            // 结构化搜索行（默认收起）
  loadWorkTree();                                    // 必须先于 renderListTabs：否则自定义收藏夹会被当成失效标签永久剔除
  loadOpenTabs(); loadFileTabs();                    // 需求1：恢复上次打开的 tab 顺序（仍落「调试」）
  renderListTabs();                                  // 列表区 tab：调试(N) + 历史批次
  if(typeof restoreZoom === 'function') restoreZoom(); // 恢复上次缩放比例（静默不弹 toast）
  initCodeTheme();                             // 代码配色：恢复偏好（默认 Atom One）+ 构建下拉
  initUiFont();                                // 界面字体：恢复偏好（默认系统无衬线）+ 绑定下拉
  bindMenuBar();
  // （用户验收 #3）：命令面板的输入 / 方向键 / 回车 / 点击
  // 全部由 bindCommandPalette 绑定，而它原先**从未被调用**（只有定义）
  // ⇒ 面板能打开但点什么都没反应。这里补上。
  bindCommandPalette();
  // ：菜单勾选态的数据源。
  // bindMenuBarCfgRefresh 会拉一次 /api/proxy/config 填进 _menuCfg，
  // 并在每次点开菜单时后台刷新。**它原先同样只有定义、没有调用点** ⇒
  // _menuCfg 恒为 null ⇒ menuCfg 恒 {} ⇒ 所有 tick 都拿不到真值 ⇒
  // 「运行 / 系统代理 / 自动启用 / Web代理 / Socks代理 / 配置回环 / 无痕模式」
  // 全线无勾（用户 #8「没获取实时数据」的根因之一）。
  bindMenuBarCfgRefresh();                               // 顶部菜单栏：文件/工具/视图/调试/代理/证书/帮助
  initTitleBar();                              // 自定义标题栏：窗口按钮/拖拽/双击最大化（仅桌面壳生效）
  loadColPrefs(); bindColMenu(); renderHead(); // 列自定义：恢复偏好 + 绑定右键 + 渲染表头
  listuiLoad();                                // B2-2/B2-3：列配置 + 已存条件从内核读回（异步；读回前不回写）
  bindDragImport();                             // 拖拽导入：把 HAR/.flow 拖到窗口里释放
  initDetSplitter();                           // 请求↔响应 面板分隔条
  initDetailEdges();                           // j版：详情浮窗左缘/上缘拖线调大小
  // 布局：先从本地恢复（避免闪烁），稍后联网时再从内核配置校正
  try{
    const lv = localStorage.getItem(LAYOUT_KEY);
    state.splitHorizontal = 58; state.splitVertical = 52;
    const ds = parseFloat(localStorage.getItem(DETSPLIT_KEY));
    if(ds >= 0.15 && ds <= 0.85) state.detSplit = ds;
    const dg = JSON.parse(localStorage.getItem(DETAILGEOM_KEY) || 'null');
    if(dg){
      if(dg.w >= 20 && dg.w <= 80) state.detailW = dg.w;
      if(dg.h >= 20 && dg.h <= 80) state.detailH = dg.h;
    }
    applyLayout(lv || state.layout, false);
  }catch(e){ applyLayout(state.layout, false); }
  bindCaptureToggle();                         // 需求4：抓包开关
  bindQuickBar();
  bindSysProxyMenu();                          // j版：系统代理右键菜单
  if(typeof bindUpstreamQuickIcon === 'function') bindUpstreamQuickIcon();
  // 深色 tooltip 已在 init 开头统一挂载（覆盖所有独立窗口）。
  loadShortcut(); bindShortcutDrawer();        // 需求5：快捷键
  bindListKeyboard();                          // 需求1/2：区域感知 Ctrl+A + 多选/删除
  // 列表区搜索改为「结构化搜索行」（Ctrl+F 唤出），控件事件在 renderFindRows 内绑定
  // 历史记录改走 IndexedDB（异步）；读取较慢（实测数百 ms），不再阻塞首屏 ——
  // 延后到遮罩淡出之后再做（见下方 hideBootMask 之后的 hP）。bindListTabs 先按空态渲染，
  // loadHistory 读完内部会自行 renderListTabs/renderHistory 补刷（历史批次功能不受影响）。
  bindToolRail(); bindHistSplitter(); bindListTabs();  // 需求4：左侧工具列表 + 历史记录
  applySideSplit(); try{ restoreSidePane(); }catch(e){ console.warn('restoreSidePane', e); }               // ② 需求1/2：四面板共享宽度 + 恢复上次面板
  // ⚠ F1：上面那两步会**改变 .tablewrap 的可用宽度**，
  // 而 21282 行的首次 `renderHead` 是在分栏**之前**跑（量到未分栏的满宽）⇒ 弹性列先算宽、
  // 之后没人重算，直到数据渲染才跳一次（遮罩后可见）。这里补一次，让**首帧就用最终宽度**。
  if(state.flows && $('#colHead')) renderHead();
  bindWorkbench(); bindNameDialog();                 // ③ ：工作台交互绑定 + 命名弹窗
  bindExitSave();                              // 需求4：退出应用时自动保存当前批次
  bindGlobalRelayout();                        // 容器尺寸变化时重算列宽（弹性列）

  // 主题：服务端已通过 injectInitialTheme 直出有效明暗标记（data-ssr-theme），
  // 不再在 hideBootMask 前串行等待 /api/theme 往返（实测可省 ~250ms），改由后台异步校准；
  // 无 SSR 标记（如 file:// 打开）时保持原串行等待兜底。
  try{
    const local = localStorage.getItem(THEME_KEY);
    if(local) applyTheme(local, false);
  }catch(e){}
  const hasSSRTheme = !!(document.documentElement && document.documentElement.dataset && document.documentElement.dataset.ssrTheme);
  if(hasSSRTheme){
    bootMark('themeLoaded');
    hideBootMask(); bootMark('bootMaskHidden'); bootFlush();
    try{ syncThemeFromKernel().catch(()=>{}); }catch(e){}
  }else{
    await syncThemeFromKernel();
    bootMark('themeLoaded');
    hideBootMask(); bootMark('bootMaskHidden'); bootFlush();
  }

  // ：历史**不再在启动时读取**。本机历史库 45,127 个文件 / 3.2GB，后端为它
  // 走整棵树能把窗口拖住 55s。改成首次打开历史面板时才拉（见 ensureHistoryLoaded）。
  // 例外：上次退出时开着历史批次 tab ⇒ 恢复标签名必须要批次列表，这时补拉一次；
  // 只开着「调试」tab 的常见情况仍然一个历史请求都不发。
  try{
    if((state.openTabs || []).some(function(id){ return id && !isFavTabId(id) && !isFileTabId(id); })) ensureHistoryLoaded();
  }catch(e){}

  // 尝试连接内核
  // 冷启动先拉一次配置，据 maxFlows 设内存上限 MAX_STATE（必须在 loadInitialFlows/connectStream 之前）。
  // try/catch 容错：拉不到就保留兜底 MAX_STATE，绝不让配置拉取失败拖垮页面启动。
  // 该结果同时供下面复用，去掉原实现对 /api/proxy/config 的重复拉取。
  let cfgPayload = null;
  try{
    const cfgr = await fetch(CORE + '/api/proxy/config', {cache:'no-store'});
    if(cfgr.ok){ cfgPayload = await cfgr.json(); applyConfigLimits(cfgPayload.config || cfgPayload); }
  }catch(e){ console.warn('启动拉取配置设置 maxFlows 上限失败，保留默认 MAX_STATE:', e); }

  const ok = await loadInitialFlows();
  if(ok){
    try{
      // 并行化：rules / capturing / autodecrypt 彼此无依赖，一起发；
      // 每个各自 catch → null，单个失败不连累其余（也仍走外层 catch 的兜底）。
      const batch = await Promise.all([
        fetch(CORE+'/api/rules').catch(function(){ return null; }),
        fetch(CORE+'/api/capturing').catch(function(){ return null; }),
        fetch(CORE+'/api/autodecrypt').catch(function(){ return null; })
      ]);
      const rr = batch[0], cap = batch[1], ad = batch[2];
      if(rr && rr.ok){
        // 独立 try：解析失败不许把（其后的配置/抓包/布局处理所在的）大 try 一起掀翻 ——
        // 否则 rulesLoaded 卡在 false，之后所有规则改动都会被 syncRules 静默拒绝。
        try{
          const rd = await rr.json();
          state.rules = Array.isArray(rd) ? rd : [];
          state.rulesLoaded = true; // 载入成功才允许 syncRules 写回（见 syncRules 注释）
        }catch(e){ console.warn('规则解析失败（不影响其它初始化）:', e); }
      }
      // 配置态：复用首次拉取的 cfgPayload（处理顺序仍在 capturing 之前，capturing 以地址栏文案兜底）。
      if(cfgPayload){
        const cfg = cfgPayload.config || cfgPayload;
        const actual = typeof cfgPayload.systemProxyActual === 'boolean' ? cfgPayload.systemProxyActual : !!cfg.systemProxy;
        // 默认不抓包：只有内核明确返回 capturing=true 时才显示抓包态
        updateCaptureUI(cfg.capturing === true, cfg.listenIP+':'+cfg.port);
        sysProxyOn = !!actual;
        if(typeof applyUpstreamFromCfg === 'function') applyUpstreamFromCfg(cfgPayload);
        // （启动无跳变）：**本地已存过布局 ⇒ 首屏已按本地渲染**，此处若再用内核
        // 配置覆盖，用户会在遮罩淡出后看到布局/分隔条跳一下 ⇒ 本地优先（内核仅本机没存过时生效）。
        // ⚠ 另一处调用（配置变更刷新）属用户主动操作，保持内核优先，不受此判据影响。
        if(!bootHasLocalLayout()) loadLayoutFromServer(cfg); // 从内核配置恢复布局（本机没存过时）
      }
      // 读取抓包开关真实状态（最终以此为准）
      if(cap && cap.ok){ const cj = await cap.json(); updateCaptureUI(!!cj.capturing, $('#captureAddr') ? $('#captureAddr').textContent : ''); }
      // 读取 SSL 自动解密真实状态，校准图标
      try{
        if(ad && ad.ok){
          const aj = await ad.json();
          sslEnabled = !!aj.autoDecrypt;
          if(typeof aj.certInstalled === 'boolean') certInstalled = aj.certInstalled;
          if(typeof aj.certVerified === 'boolean') certVerified = aj.certVerified;
          if(typeof aj.certStore === 'string') certStore = aj.certStore;
          const adBox = $('#setAutoDecrypt');
          if(adBox) adBox.checked = sslEnabled;
        }
      }catch(e){}
      // ：启动时对齐一次网关总开关。顶栏图标读的是 state.gwQuickOn，
      // 不拉这一次它永远是「已禁用」（这正是「开了网关图标不变绿」的根因）。
      try{
        const gwr = await fetch(CORE + '/api/gateway', { cache:'no-store' });
        if(gwr.ok){ const gj = await gwr.json(); state.gwQuickOn = gj.enabled === true; }
      }catch(e){}
      if(typeof syncMainAutoBypassStatus === 'function') await syncMainAutoBypassStatus({ notify: false });
      refreshQuickIcons();
    }catch(e){
      // 注意：这里**绝不能**清空 state.rules。
      // 本 try 块里除了拉规则，还夹着代理配置/抓包开关/布局等一堆无关请求，
      // 其中任意一步抛异常都会落到这里；一旦把 state.rules 置空，下一次编辑
      // 就会把空数组整包 PUT 回内核，磁盘上的规则被永久删除。
      // 规则拉取失败时保持原值（初始就是空数组，且 rulesLoaded 仍为 false，syncRules 会拒绝写回）。
      console.warn('主界面初始化部分步骤失败（不动规则列表）:', e);
    }
    connectStream(); // SSE 增量接收，替代轮询
    bootMark('streamConnected');
    // 重写总开关与文件夹：必须等 coreOnline=true 之后再拉。
    // 原因：bindAddRule 里那次 rwLoadConfig 发生在 coreOnline=false 时、会被整体跳过且不再重试，
    // 于是主窗口的 state.rwFolders 永远为空数组 —— 而顶栏「重写」左键/Ctrl+Shift+K 会调
    // rwSaveConfig，把 folders **整包**写回去，用户的文件夹就被清空了。
    if(typeof rwLoadConfig === 'function') rwLoadConfig();
    refreshAppMeta(); // 手机应用信息表（包名→应用名），用于工作台「应用程序」分组
    // 需求：启动时不再弹连接成功提示，静默进入界面（界面本身已是连接成功的证明）
  } else {
    // 内核离线 → 生成一批模拟数据用于演示界面
    for(let i=0;i<8;i++) state.flows.push(genMockFlow());
    setInterval(()=>{
      const f = genMockFlow();
      state.flows.push(f);
      appendFlow(f); // 增量追加
      if(state.flows.length>120) state.flows.splice(0, state.flows.length-120);
    }, 2600);
    toast('内核未连接，已加载模拟数据');
  }
  renderList(); renderDetail(); renderRules();
  bootMark('firstRender');

  // 在线状态自愈：前台健康在线时 10s 轻量巡检，掉线态 3s 快速重连，后台隐藏态休眠跳过。
  let _lastHealthAt = Date.now();
  setInterval(() => {
    if(document.hidden || window.__qingWinHidden) return;
    const now = Date.now();
    if(state.coreOnline && now - _lastHealthAt < 10000) return;
    _lastHealthAt = now;
    probeOnline();
  }, 3000);
  const probeOnShow = () => {
    if(!document.hidden && !window.__qingWinHidden){
      _lastHealthAt = Date.now();
      probeOnline();
    }
  };
  document.addEventListener('visibilitychange', probeOnShow);
  window.addEventListener('qing:win-vis', probeOnShow);
  bootFlush();
}
