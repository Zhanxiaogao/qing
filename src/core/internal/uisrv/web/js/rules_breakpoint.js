/* ==================== 断点====================
   两个独立窗口：
     /breakpoint —— 断点列表（管理规则：名称 / 匹配条件 / 请求 / 响应）
     /bpexec     —— 断点执行器（处置被拦下的请求/响应）
   配置落在内核 config 目录的 breakpoints.json，接口见 internal/uisrv/breakpoint.go。 */

const BREAKPOINT_WIN = location.pathname.replace(/\/+$/, '') === '/breakpoint';
// 断点详情窗：一条断点一个窗，?id= 交接（同 /rewriteedit）。
const BPEDIT_WIN     = location.pathname.replace(/\/+$/, '') === '/bpedit';
const BPEDIT_ID      = (()=>{ try{ return new URLSearchParams(location.search).get('id') || ''; }catch(e){ return ''; } })();
const BP_PRESET_FOLDER_KEY = 'qing.bp.presetFolder';
const BPEXEC_WIN     = location.pathname.replace(/\/+$/, '') === '/bpexec';
// 独立「断点执行器·响应窗」：只管 phase=response 的待办。
// 为什么拆：请求断点改「方法/URL/头/体」，响应断点改「状态码/头/体」，
// 可编辑字段完全不同，混在一条 tab 里既易误操作、标题又反复跳变。
const BPRES_WIN     = location.pathname.replace(/\/+$/, '') === '/bpresp';
// 见 SPEC/ref §12
const GATEWAY_WIN    = location.pathname.replace(/\/+$/, '') === '/gateway';
// 镜像与脚本各自独立窗口，各自有路由与 body class。
const MIRROR_WIN     = location.pathname.replace(/\/+$/, '') === '/mirror';
const SCRIPT_WIN     = location.pathname.replace(/\/+$/, '') === '/script';
// ：脚本列表 / 脚本编辑器 / 脚本模板各自独立窗口。
const SCRIPT_EDIT_WIN = location.pathname.replace(/\/+$/, '') === '/scriptedit';
const SCRIPT_TPL_WIN  = location.pathname.replace(/\/+$/, '') === '/scripttpl';

// SSL 代理窗口：独立窗口，见 cmd/desktop/sslwindow_windows.go 与 initSSLWindow
const SSL_WIN        = location.pathname.replace(/\/+$/, '') === '/ssl';
const UPSTREAM_WIN   = location.pathname.replace(/\/+$/, '') === '/upstream';

// 见 SPEC/ref §10
const QR_WIN         = location.pathname.replace(/\/+$/, '') === '/qr';
const QR_URL_KEY     = 'qing.qr.url';

// 断点配置（字段与 Go 侧 proxy.BreakpointStore / Breakpoint 一一对应）
state.bp = { enabled:false, folders:[], items:[] };
// 「整套断点是否已从内核成功载入过」：写回前的闸门。
// 没有它的话，任何**从没载入过**的窗口一旦触发保存，就会把默认空配置整包覆盖上去，
// 把用户的断点规则清空 —— 重写侧吃过这个亏（见 rwSaveConfig 的注释）。
state.bpLoaded = false;
state.bpSel = new Set();     // 多选：选中的断点 id
state.bpSelF = new Set();    // （问题3）：多选：选中的文件夹名
state.bpDlgFolder = '';      // （批二）：「在此文件夹新建断点」预置的归属夹
state.bpAnchor = null;       // Shift 连选的锚点（语义同列表页：上次点的那行）
state.bpSearch = '';         // 搜索关键字
state.bpOpen = new Set();    // 已展开的文件夹名
state.bpMenuId = '';         // 右键菜单当前指向的断点 id

// 顶栏右键「添加断点」→ 列表窗口直接弹新建对话框的跨窗口传令键
// （沿用工程里的 localStorage + storage 事件 handoff，见拦截器「打开」）。
const BP_NEW_KEY = 'qing.bp.new';

const BP_METHODS = ['ANY','GET','POST','PUT','DELETE','PATCH','HEAD','OPTIONS'];

// ---------- 小工具 ----------

function bpEsc(s){ return qEsc(s); }

function bpFind(id){ return state.bp.items.find(b => b.id === id) || null; }
function bpIdx(id){ return state.bp.items.findIndex(b => b.id === id); }
function bpNewId(){ return 'bp' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6); }

// 文件夹归属：引用了不存在的文件夹时退回根目录（防止导入的文件结构残缺导致条目消失）
function bpFolderOf(b){ return (b.folder && state.bp.folders.indexOf(b.folder) >= 0) ? b.folder : ''; }

// ---------- 数据层 ----------

async function bpLoad(){
  try{
    const r = await fetch(CORE + '/api/breakpoints');
    if(!r.ok) return false;
    const d = await r.json();
    state.bp.enabled = !!d.enabled;
    state.bp.folders = Array.isArray(d.folders) ? d.folders.slice() : [];
    state.bp.items   = Array.isArray(d.items)   ? d.items.slice()   : [];
    state.bpLoaded = true;
    // 载入即刷新顶栏图标 —— 主界面正是靠这一步把「断点已禁用」改成真实状态
    if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
    return true;
  }catch(e){ return false; }
}

async function bpSave(silent){
  // 载入前不许写回（否则空配置会把用户的断点清光，见 state.bpLoaded 的说明）
  if(!state.bpLoaded){
    // silent 只影响成功路径；失败一律提示，绝不被 silent 吞掉
    toast('断点保存失败：断点配置尚未载入');
    return false;
  }
  try{
    const r = await coreFetch(CORE + '/api/breakpoints', {
      method: 'PUT',
      headers: {'Content-Type':'application/json'},
      body: JSON.stringify(state.bp),
    });
    if(!r.ok){ toast('断点保存失败：HTTP ' + r.status); return false; }
    // 写成功后广播，让主界面顶栏图标与其它窗口跟着刷新
    if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
    return true;
  }catch(e){ toast('断点保存失败：' + coreErrText(e)); return false; }
}

// ---------- 总开关（主界面顶栏左键）与快捷菜单（右键）----------
// 与重写的 rwToggleEnabled / rwCtxOpen 同一套语义：左键切总开关、右键出菜单、
// 「管理列表」在菜单里（重写是「管理规则」，打开列表另走入口）。
// 断点独有的「命中弹窗/执行器」不在这里，保持原样。

let _bpQuickSaving = false;
let _bpQuickDirty = false;
let _bpQuickSeq = 0;
let _bpQuickConfirmed = null;

function bpCaptureQuickSnap(){
  const items = new Map();
  (state.bp && state.bp.items || []).forEach(b => { if(b && b.id) items.set(b.id, b.enabled !== false); });
  return { enabled: !!(state.bp && state.bp.enabled === true), items };
}

function bpRestoreQuickSnap(snap){
  if(!snap || !state.bp) return;
  state.bp.enabled = !!snap.enabled;
  (state.bp.items || []).forEach(b => {
    if(b && b.id && snap.items.has(b.id)) b.enabled = snap.items.get(b.id);
  });
}

// 原地同步顶栏断点快捷菜单的开关态与置灰态，避免重设 innerHTML 销毁节点吞掉快速连点。
function bpCtxSyncDOM(){
  const m = document.getElementById('bpCtx');
  if(!m || !m.isConnected) return;
  const on = !!(state.bp && state.bp.enabled === true);
  const locked = !on;
  const lockedWhy = '断点总开关已禁用，请先启用';
  const tgl = m.querySelector('.mi[data-c="toggle"] > span:first-child');
  if(tgl) tgl.textContent = on ? '禁用' : '启用';
  if(locked){
    const oldSub = document.getElementById('bpCtxSub');
    if(oldSub){ if(window.QMOTION) QMOTION.leaveAndRemove(oldSub, 'menu'); else oldSub.remove(); }
  }
  m.querySelectorAll('.mi[data-bpgsub]').forEach(el => {
    el.classList.toggle('dis', locked);
    el.setAttribute('aria-disabled', locked ? 'true' : 'false');
    if(locked) el.setAttribute('data-why', lockedWhy);
    else el.removeAttribute('data-why');
    const chev = el.querySelector('.chev');
    if(chev) chev.textContent = locked ? '' : '›';
  });
  m.querySelectorAll('.mi[data-bptoggle]').forEach(el => {
    el.classList.toggle('dis', locked);
    el.setAttribute('aria-disabled', locked ? 'true' : 'false');
    if(locked) el.setAttribute('data-why', lockedWhy);
    else el.removeAttribute('data-why');
    const b = bpFind(el.getAttribute('data-bptoggle'));
    const chkEl = el.querySelector('.ctxchk');
    if(chkEl && b) chkEl.textContent = (b.enabled !== false) ? '✓' : '';
  });
  const sub = document.getElementById('bpCtxSub');
  if(sub && sub.isConnected){
    sub.querySelectorAll('.mi[data-bptoggle]').forEach(el => {
      el.classList.toggle('dis', locked);
      el.setAttribute('aria-disabled', locked ? 'true' : 'false');
      const b = bpFind(el.getAttribute('data-bptoggle'));
      const chkEl = el.querySelector('.ctxchk');
      if(chkEl && b) chkEl.textContent = (b.enabled !== false) ? '✓' : '';
    });
  }
}

function bpSyncQuickUI(){
  if(typeof bpRender === 'function' && document.getElementById('bpRows')) bpRender();
  if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
  bpCtxSyncDOM();
}

// 串行合并写回断点开关与单条启停，避免高频连点并发 PUT 乱序覆盖。
async function bpFlushQuickSave(){
  if(_bpQuickSaving){ _bpQuickDirty = true; return; }
  _bpQuickSaving = true;
  try{
    while(_bpQuickDirty){
      _bpQuickDirty = false;
      const sentSeq = _bpQuickSeq;
      const sentSnap = bpCaptureQuickSnap();
      const ok = await bpSave(true);
      if(ok){
        _bpQuickConfirmed = sentSnap;
      }else if(!_bpQuickDirty && _bpQuickSeq === sentSeq){
        bpRestoreQuickSnap(_bpQuickConfirmed);
        bpSyncQuickUI();
        toast('未保存，已恢复原状态');
      }
    }
  }finally{
    _bpQuickSaving = false;
  }
}

async function bpToggleEnabled(){
  if(!state.bpLoaded) await bpLoad();
  if(!state.bpLoaded){ toast('断点配置未载入，无法切换断点'); return; }
  if(!_bpQuickSaving) _bpQuickConfirmed = bpCaptureQuickSnap();
  const want = !(state.bp.enabled === true);
  state.bp.enabled = want;
  _bpQuickSeq++;
  _bpQuickDirty = true;
  bpSyncQuickUI();
  toast(want ? '断点已启用' : '断点已禁用');
  return bpFlushQuickSave();
}

function bpToggleRuleQuick(id){
  const b = bpFind(id);
  if(!b) return Promise.resolve();
  if(!_bpQuickSaving) _bpQuickConfirmed = bpCaptureQuickSnap();
  const want = !(b.enabled !== false);
  b.enabled = want;
  _bpQuickSeq++;
  _bpQuickDirty = true;
  bpSyncQuickUI();
  toast((want ? '已启用「' : '已停用「') + (b.name || '未命名') + '」');
  return bpFlushQuickSave();
}

// 断点快捷菜单（顶栏右键）——**照 rwCtxHTML / rwCtxOpen 镜像**（用户给的图就是这个结构：
// 启用 / 规则1..N（带 ✓，可点开关）/ 文件夹 › 子菜单 / 添加断点 / 管理断点）。
// 与重写共用 .bpmenu.rwctx 的样式（勾选槽 padding 已在 CSS 里固定，加 ✓ 不会挪动文字）。
function bpCtxHTML(){
  const item = (act, label, sc, dis) => {
    const scText = sc ? (window.QPLAT ? QPLAT.formatShortcut(sc) : sc) : '';
    return '<div class="mi ' + (dis ? 'dis' : '') + '" data-c="' + act + '"><span>' + label + '</span><span class="sc">' + scText + '</span></div>';
  };
  const chk = (on) => '<span class="ctxchk">' + (on ? '✓' : '') + '</span>';
  const locked = !(state.bp && state.bp.enabled === true);
  const lockedWhy = locked ? ' data-why="断点总开关已禁用，请先启用"' : '';

  // 与重写一致：Ctrl+Shift+B = 切总开关，「添加 / 管理」在禁用态也保持可点。
  let h = item('toggle', locked ? '启用' : '禁用', 'Ctrl+Shift+B');
  h += '<div class="sep"></div>';

  let n = 0;
  (state.bp.folders || []).forEach(f => {
    n++;
    h += '<div class="mi' + (locked ? ' dis' : '') + '" data-bpgsub="' + bpEsc(f) + '"' + lockedWhy + '><span>规则' + n + ': ' + bpEsc(f) +
         '</span><span class="chev">' + (locked ? '' : '›') + '</span></div>';
  });
  (state.bp.items || []).filter(b => bpFolderOf(b) === '').forEach(b => {
    n++;
    h += '<div class="mi' + (locked ? ' dis' : '') + '" data-bptoggle="' + bpEsc(b.id) + '"' + lockedWhy + '>' + chk(b.enabled !== false) +
         '<span>规则' + n + ': ' + bpEsc(b.name || '未命名') + '</span><span class="sc"></span></div>';
  });
  if(!n) h += '<div class="mi dis"><span>（暂无断点）</span><span class="sc"></span></div>';

  h += '<div class="sep"></div>';
  h += item('new', '添加断点', 'Shift+Alt+B');
  h += item('manage', '管理断点', 'Alt+B');
  return h;
}

function bpCtxClose(){
  const m = document.getElementById('bpCtx');
  if(m){ if(window.QMOTION) QMOTION.leaveAndRemove(m, 'menu'); else m.remove(); }
  const sub = document.getElementById('bpCtxSub');
  if(sub){ if(window.QMOTION) QMOTION.leaveAndRemove(sub, 'menu'); else sub.remove(); }
}

// 打开顶栏「断点」的快捷菜单（右键触发）。子菜单展开见 bpCtxBindHover。
function bpCtxOpen(x, y){
  bpCtxClose();
  const m = document.createElement('div');
  m.id = 'bpCtx';
  m.className = 'bpmenu rwctx';
  m.innerHTML = bpCtxHTML();
  m.classList.add('show');        // ⚠ 必须！.bpmenu 默认 display:none，只有 .show 才可见
  document.body.appendChild(m);
  // ：定位统一走 ctxPlace（真实尺寸 + 下方放不下向上翻）
  ctxPlace(m, x, y, 8);
  bpCtxBindHover(m);
}

// 主菜单上的点击 / 悬停（文件夹展开子菜单），与重写的 rwCtx 行为一致。
function bpCtxBindHover(m){
  m.onclick = async (e) => {
    const mi = e.target.closest('.mi'); if(!mi) return;
    if(mi.classList.contains('dis')){
      if(mi.dataset.why) toast(mi.dataset.why);
      return;
    }
    const id = mi.getAttribute('data-bptoggle');
    if(id){                                   // 单条规则：原地开/关，不关闭菜单
      bpToggleRuleQuick(id);
      return;
    }
    const g = e.target.closest ? e.target.closest('.mi[data-bpgsub]') : null;
    if(g){ if(window.SUBHOVER && SUBHOVER.press) SUBHOVER.press(g); return; }
    const act = mi.getAttribute('data-c');
    if(act === 'toggle'){
      bpToggleEnabled();
    }
    else if(act === 'manage'){ bpCtxClose(); openBreakpointWin(); }
    else if(act === 'new'){ bpCtxClose(); bpCtxOpenNew(); }
  };
}

// 「添加断点」：打开列表窗口并让它直接把新建对话框弹出来（跨窗口用 localStorage 传令，
// 与「拦截器 → 打开该规则」同一套 handoff 机制 —— 别新造 IPC）。
// K7：断点窗口消费预填信号（在「添加断点」信号之后调用）。
function bpPrefillFromSignal(){
  const v = flowPrefillApply('breakpoint');
  if(!v) return;
  try{
    const mEl = document.getElementById('bpDlgMethod');
    const uEl = document.getElementById('bpDlgUrl');
    if(mEl) mEl.value = '';
    if(uEl) uEl.value = v;
    toast('已按当前会话预填断点 URL');
  }catch(e){}
}
// bpCtxFolderSub 展开 / 收起顶栏「断点」菜单里的文件夹子菜单。
function bpCtxFolderSub(mi){
  const f = mi.getAttribute('data-bpgsub') || '';
  const parentMenu = document.getElementById('bpCtx');
  if(parentMenu) parentMenu.querySelectorAll('.mi.sub-open').forEach(el => el.classList.remove('sub-open'));
  const old = document.getElementById('bpCtxSub');
  if(old && old.getAttribute('data-folder') === f){ old.remove(); return; }   // 再点一次 = 收起
  if(old) old.remove();
  if(mi && mi.classList) mi.classList.add('sub-open');
  const list = (state.bp.items || []).filter(b => bpFolderOf(b) === f);
  const s = document.createElement('div');
  s.id = 'bpCtxSub';
  s.className = 'bpmenu rwctx';
  s.setAttribute('data-folder', f);
  s.innerHTML = list.length
    ? list.map(b => '<div class="mi" data-bptoggle="' + bpEsc(b.id) + '"><span class="ctxchk">' +
        (b.enabled !== false ? '✓' : '') + '</span><span>' + bpEsc(b.name || '未命名') + '</span><span class="sc"></span></div>').join('')
    : '<div class="mi dis"><span>（该文件夹为空）</span></div>';
  s.classList.add('show');      // .bpmenu 默认 display:none，只有 .show 才可见
  document.body.appendChild(s);
  ctxSubPlace(s, mi, -2);
  s.onclick = (e2) => {
    const it = e2.target.closest('.mi[data-bptoggle]'); if(!it) return;
    bpToggleRuleQuick(it.getAttribute('data-bptoggle'));
  };
}

function bpCtxOpenNew(){
  // ：桌面壳支持时直接开断点详情窗（新建），不绕列表窗；
  // URL 预填信号（PRE_KEY）5 秒 TTL）留给新窗自己消费，避免被列表窗先吃掉。
  try{
    if(typeof window.openBreakpointEditWindow === 'function' && window.openBreakpointEditWindow('', '')) return;
  }catch(e){}
  try{ localStorage.setItem(BP_NEW_KEY, String(Date.now())); }catch(e){}
  openBreakpointWin();
}

// ---------- 渲染 ----------

function bpFiltered(){
  const q = state.bpSearch.trim().toLowerCase();
  if(!q) return state.bp.items;
  return state.bp.items.filter(b =>
    (b.name || '').toLowerCase().indexOf(q) >= 0 ||
    (b.urlPattern || '').toLowerCase().indexOf(q) >= 0 ||
    (b.filter || '').toLowerCase().indexOf(q) >= 0);
}

function bpRowHTML(b, inFolder){
  const on = b.enabled !== false;
  const sel = state.bpSel.has(b.id);
  const pat = b.filter
    ? '<span class="u-purple">' + qSvg('ic_tool_regex') + '</span> ' + bpEsc(b.filter)
    : (b.urlPattern ? bpEsc(b.urlPattern) : '<span class="u-fg3">（任意 URL）</span>');
  const mt = (!b.filter && b.method && b.method !== 'ANY') ? bpEsc(b.method) : '任意';
  return `<tr class="frow ${on ? '' : 'off'} ${sel ? 'sel' : ''}" data-id="${bpEsc(b.id)}"${inFolder ? ' data-in-folder="1"' : ''}>
    <td class="c-chk"><input type="checkbox" class="rwchk" data-act="en" ${on ? 'checked' : ''}></td>
    <td><div class="nm">${inFolder ? '<span class="rw-ind"></span>' : '<span class="rw-foldind"></span>'}
      <!-- 第37批：行内不再放铅笔图标（对齐重写 —— 它行内没有图标），
           否则它会把名称顶开、与文件夹图标对不齐；编辑仍在：双击行 / 右键「编辑」。 -->
      <span class="u-ellip">${bpEsc(b.name || '未命名')}</span></div></td>
    <td class="pat">${bpEsc(mt)} ${pat}</td>
    <td class="c-mt"><input type="checkbox" class="rwchk" data-act="req" ${b.onRequest ? 'checked' : ''}></td>
    <td class="c-mt"><input type="checkbox" class="rwchk" data-act="resp" ${b.onResponse ? 'checked' : ''}></td>
  </tr>`;
}

function bpRender(){
  const tb = document.getElementById('bpRows');
  if(!tb) return;
  qlistAttach('bpRows');
  const items = bpFiltered();

  // 分组：'' 表示根目录
  const groups = new Map();
  groups.set('', []);
  state.bp.folders.forEach(f => { if(!groups.has(f)) groups.set(f, []); });
  items.forEach(b => {
    const k = bpFolderOf(b);
    if(!groups.has(k)) groups.set(k, []);
    groups.get(k).push(b);
  });

  let html = '';
  (groups.get('') || []).forEach(b => { html += bpRowHTML(b, false); });
  state.bp.folders.forEach(f => {
    const list = groups.get(f) || [];
    const open = state.bpOpen.has(f);
    const ids = list.map(b => b.id);
    // ：文件夹勾选框 = 整组是否**全部启用**（与重写/网关同一口径；不再看「选中」）
    const allOn = ids.length > 0 && ids.every(id => { const b = bpFind(id); return !!(b && b.enabled !== false); });
    // （对齐重写）：文件夹行 = **组勾选框 + 缩进 + 图标 + 名字**，展开/折叠靠**双击整行**
    // （原来是一个内联三角 + 单击展开，且没有组勾选）。计数徽标保留 —— 断点是一屏信息，重写没有这一项。
    html += `<tr class="folder${state.bpSelF.has(f) ? ' sel' : ''}" data-folder="${bpEsc(f)}" data-gids="${bpEsc(ids.join(','))}">
      <td class="c-chk"><input type="checkbox" class="rwchk" data-grp="1" ${allOn ? 'checked' : ''}></td>
      <td><div class="nm">
        <span class="rw-foldind"></span>
        <span class="rwico">${RW_FOLDER_ICO_FOR(open)}</span>
        <span class="rwname">${bpEsc(f)}</span>
        <span class="u-fg3-ml6">${list.length}</span>
      </div></td><td></td><td></td><td></td></tr>`;
    if(open){ list.forEach(b => { html += bpRowHTML(b, true); }); }
  });

  tb.innerHTML = html;

  // （对齐重写）：总开关关闭时列表**视觉置灰**（勾选照常可用，只是不生效）——
  // 原先关了总开关看不出任何区别，用户会怀疑"到底开没开"。
  tb.classList.toggle('rwoff', !state.bp.enabled);

  // ：文件夹勾选框的「部分启用」只能在渲染后设（HTML 属性做不到 indeterminate）。
  // 只看**启用**（enabled），不看「选中」—— 选中一条规则不该让文件夹看起来半选。
  tb.querySelectorAll('tr.folder').forEach(tr => {
    const gids = (tr.getAttribute('data-gids') || '').split(',').filter(Boolean);
    const on = gids.map(id => { const b = bpFind(id); return !!(b && b.enabled !== false); });
    const cb = tr.querySelector('input[data-grp]');
    if(cb) cb.indeterminate = on.some(Boolean) && !on.every(Boolean);
  });

  const emp = document.getElementById('bpEmpty');
  if(emp) emp.style.display = state.bp.items.length ? 'none' : '';
  const en = document.getElementById('bpEnabled');
  if(en) en.checked = !!state.bp.enabled;
}

// ---------- 选中 ----------

function bpSelectOnly(id){
  state.bpSel.clear();
  if(id) state.bpSel.add(id);
  state.bpAnchor = id || null;
  bpRender();
}

function bpToggleSel(id){
  if(state.bpSel.has(id)) state.bpSel.delete(id); else state.bpSel.add(id);
  state.bpAnchor = id;
  bpRender();
}

function bpOrderedIds(){
  // 按**列表真实顺序**取（与列表页 selectRange 的做法一致：先分组再按可见顺序）
  const out = [];
  const groups = new Map();
  groups.set('', []);
  state.bp.folders.forEach(f => groups.set(f, []));
  bpFiltered().forEach(b => {
    const k = bpFolderOf(b);
    if(!groups.has(k)) groups.set(k, []);
    groups.get(k).push(b);
  });
  (groups.get('') || []).forEach(b => out.push(b.id));
  state.bp.folders.forEach(f => {
    if(state.bpOpen.has(f)){ (groups.get(f) || []).forEach(b => out.push(b.id)); }
  });
  return out;
}

function bpSelectRange(id){
  const ids = bpOrderedIds();
  const ai = ids.indexOf(state.bpAnchor);
  const bi = ids.indexOf(id);
  if(ai < 0 || bi < 0){ bpSelectOnly(id); return; }
  const [a, b] = ai <= bi ? [ai, bi] : [bi, ai];
  state.bpSel.clear();
  for(let i = a; i <= b; i++) state.bpSel.add(ids[i]);
  bpRender();
}

// ---------- 条目操作 ----------

// 一组断点的「启用/停用」：写盘失败就回滚 UI（对齐 rwToggleRule，绝不留「看着关了其实还开着」）。
async function bpApplyEnabled(ids, on){
  const prev = [];
  ids.forEach(id => { const b = bpFind(id); if(b){ prev.push([b, b.enabled !== false]); b.enabled = !!on; } });
  if(!prev.length) return;
  bpRender();
  const ok = await bpSave(true);
  if(!ok){ prev.forEach(p => { p[0].enabled = p[1]; }); bpRender(); toast('未保存，已恢复原状态'); return; }
  toast((on ? '已启用 ' : '已停用 ') + prev.length + ' 条断点');
}
async function bpSetEnabled(id, v){
  await bpApplyEnabled([id], !!v);
}

// 上移/下移：顺序决定「多条同时命中时谁生效」（取第一条），所以顺序是有意义的
async function bpMove(id, dir){
  const i = bpIdx(id);
  if(i < 0) return;
  const f = bpFolderOf(state.bp.items[i]);
  // 只在同一个文件夹内挪动，避免跨文件夹跳来跳去让人困惑
  let j = i + dir;
  while(j >= 0 && j < state.bp.items.length && bpFolderOf(state.bp.items[j]) !== f){ j += dir; }
  if(j < 0 || j >= state.bp.items.length) return;
  const t = state.bp.items[i];
  state.bp.items[i] = state.bp.items[j];
  state.bp.items[j] = t;
  bpRender(); await bpSave(true);
}

async function bpDelete(ids){
  const list = Array.isArray(ids) ? ids : [ids];
  if(!list.length) return;
  const names = list.map(id => (bpFind(id) || {}).name || '未命名');
  const tip = list.length === 1 ? `确定删除断点「${names[0]}」？` : `确定删除选中的 ${list.length} 条断点？`;
  const _okDel = await openConfirm({ text: tip, okText: '删除' });
  if(!_okDel) return;
  state.bp.items = state.bp.items.filter(b => list.indexOf(b.id) < 0);
  list.forEach(id => state.bpSel.delete(id));
  bpRender(); await bpSave();
  toast(list.length === 1 ? '已删除' : `已删除 ${list.length} 条`);
}

async function bpDuplicate(id){
  const b = bpFind(id); if(!b) return;
  const cp = JSON.parse(JSON.stringify(b));
  cp.id = bpNewId();
  cp.name = (b.name || '未命名') + ' 副本';
  state.bp.items.splice(bpIdx(id) + 1, 0, cp);
  bpRender(); await bpSave();
}

// ---------- 新建 / 编辑对话框 ----------
//
// （用户需求）：一条断点只对应一个接口 —— 去掉「＋ 添加多个 URL」以及
// 保存时把多余 URL 追加成同级规则的逻辑。原先那排 URL 的「×」根本没绑点击处理器
// （data-u="rm" 全文件无消费者），所以用户看到的是「点删除没反应」。

state.bpDlgId = '';        // 正在编辑的断点 id（'' = 新建）
state.bpDlgFilter = '';    // 条件表达式输入框被注释后，用它暂存老断点的表达式（需求6）

// ：断点编辑统一走独立详情窗（/bpedit）；桌面壳不支持时回退窗内对话框。
function openBreakpointEditor(id){
  const b = id ? bpFind(id) : null;
  if(openBreakpointEditWindowHost(id, b ? (b.name || '') : '')) return true;
  // 回退窗内对话框：归属夹走本窗 state，不能把交接键留给下一个新窗
  try{ localStorage.removeItem(BP_PRESET_FOLDER_KEY); }catch(e){}
  bpDlgOpen(id || '');
  return false;
}
function bpDlgOpen(id){
  state.bpDlgId = id || '';
  const b = id ? bpFind(id) : null;
  document.getElementById('bpDlgTitle').textContent = b ? '编辑断点' : '新建断点';
  { const ob = document.getElementById('bpDlgOk'); if(ob) ob.textContent = b ? '保存' : '添加'; }
  document.getElementById('bpDlgName').value = b ? (b.name || '') : '未命名';
  const bpFilterEl = document.getElementById('bpDlgFilter');
  if(bpFilterEl) bpFilterEl.value = b ? (b.filter || '') : '';
  // 需求6：输入框已注释；编辑老断点时先把它原来的表达式暂存，保存时原样带回
  state.bpDlgFilter = b ? (b.filter || '') : '';
  filterShowErr('bpDlgFilterErr', '');
  const mEl = document.getElementById('bpDlgMethod');
  const uEl = document.getElementById('bpDlgUrl');
  // 旧数据可能存字面量 'ANY'（早期界面写法）；新下拉的空值就是 ANY，回填时归一。
  const mv = b ? String(b.method || '') : '';
  if(mEl) mEl.value = (mv && mv.toUpperCase() !== 'ANY') ? mv : '';
  if(uEl) uEl.value = b ? (b.urlPattern || '') : '';
  document.getElementById('bpDlgReq').checked  = b ? !!b.onRequest  : true;
  document.getElementById('bpDlgResp').checked = b ? !!b.onResponse : false;
  bpEditBaseline = JSON.stringify(bpEditSnapshot());   // 打开即基线（脏 = 快照对比）
  document.getElementById('bpDlg').classList.add('show');
  // 独立详情窗打开时不自动全选名称（用户是来看/改的，不是一进来就覆盖）
  setTimeout(() => { const n = document.getElementById('bpDlgName'); if(n && !BPEDIT_WIN) n.select(); }, 30);
}
// 列表页（非独立详情窗）的关闭入口：有改动先确认
async function requestCloseBpDlg(){
  const d = document.getElementById('bpDlg');
  if(!d || !d.classList.contains('show')) return;
  if(!bpFormDirty()){ bpDlgClose(); return; }
  const ok = await openConfirm({ text: '有未保存的修改，确定放弃并关闭？', okText: '放弃并关闭' });
  if(ok) bpDlgClose();
}

function bpDlgClose(){
  document.getElementById('bpDlg').classList.remove('show');
  state.bpDlgId = '';
  // （批二）：预置归属夹是一次性的，取消对话框也要清（同重写）
  state.bpDlgFolder = '';
}

function bpDlgCollect(){
  const name = (document.getElementById('bpDlgName').value || '').trim() || '未命名';
  // 只在**真实 DOM** 上取当前输入值（用户可能改了还没触发 input 事件）
  const mEl = document.getElementById('bpDlgMethod');
  const uEl = document.getElementById('bpDlgUrl');
  const method = (mEl ? String(mEl.value || '') : '').trim();
  const pattern = (uEl ? String(uEl.value || '') : '').trim();
  const dlgF = document.getElementById('bpDlgFilter');
  // 需求6：输入框被注释掉时回退到打开时暂存的原值，避免保存把老断点的表达式清空
  const filter = (dlgF ? String(dlgF.value || '') : String(state.bpDlgFilter || '')).trim();
  const onReq  = document.getElementById('bpDlgReq').checked;
  const onResp = document.getElementById('bpDlgResp').checked;
  return { name, method, pattern, onReq, onResp, filter };
}

async function bpDlgSubmit(closeWin){
  const wasEdit = !!state.bpDlgId;
  const prevDlgId = state.bpDlgId;
  const prevFolder = state.bpDlgFolder;
  const { name, method, pattern, onReq, onResp, filter } = bpDlgCollect();
  if(!pattern && !filter){ toast('请填写 URL（这是匹配条件）'); return; }
  if(!onReq && !onResp){ toast('「请求」和「响应」至少要勾一个'); return; }
  if(filter && !(await filterValidate(filter, 'bpDlgFilterErr'))) return;

  // 多窗口编辑同一份全量断点配置时，提交前先拉最新快照再合并本条变更，避免旧窗口覆盖别窗保存。
  try{
    const rr = await fetch(CORE + '/api/breakpoints', { cache: 'no-store' });
    if(rr.ok){
      const rd = await rr.json();
      state.bp.enabled = !!rd.enabled;
      state.bp.folders = Array.isArray(rd.folders) ? rd.folders.slice() : [];
      state.bp.items   = Array.isArray(rd.items)   ? rd.items.slice()   : [];
      state.bpLoaded = true;
    }
  }catch(e){}
  const itemsBackup = JSON.parse(JSON.stringify((state.bp && state.bp.items) || []));

  let savedId = state.bpDlgId || '';
  if(wasEdit){
    const b = bpFind(state.bpDlgId);
    if(b){
      b.name = name;
      b.method = method;
      b.urlPattern = pattern;
      b.filter = filter;
      b.onRequest = onReq;
      b.onResponse = onResp;
    }
  }else{
    savedId = bpNewId();
    state.bp.items.push({
      id: savedId, name, enabled: true,
      method, urlPattern: pattern, filter,
      onRequest: onReq, onResponse: onResp, folder: state.bpDlgFolder || '',
    });
    state.bpDlgFolder = '';     // 一次性：下一条新断点不再落进该夹
  }

  // 独立详情窗：Ctrl+S 保存不关、「保存」按钮保存并关。
  const keep = (closeWin === false);
  if(BPEDIT_WIN){
    const ok = await bpSave();
    if(!ok){
      state.bp.items = itemsBackup;
      state.bpDlgId = prevDlgId;
      state.bpDlgFolder = prevFolder;
      bpRender();
      return;
    }
    bpEditCurrentId = savedId;
    state.bpDlgId = savedId;   // 保存后再改不会重复新增一条
    markBpBaseline();
    syncBpEditTitle(name);
    { const ob = document.getElementById('bpDlgOk'); if(ob) ob.textContent = '保存'; }
    { const tt = document.getElementById('bpDlgTitle'); if(tt) tt.textContent = '编辑断点'; }
    toast(wasEdit ? '断点已保存' : '断点已添加');
    if(!keep) doCloseBpEdit();
    return;
  }

  // 列表页对话框：先落盘，成功再关（失败保持打开，不丢已填内容）
  bpRender();
  const ok = await bpSave();
  if(!ok){
    state.bp.items = itemsBackup;
    state.bpDlgId = prevDlgId;
    state.bpDlgFolder = prevFolder;
    bpRender();
    return;
  }
  state.bpDlgId = savedId;
  bpEditBaseline = JSON.stringify(bpEditSnapshot());
  { const ob = document.getElementById('bpDlgOk'); if(ob) ob.textContent = '保存'; }
  { const tt = document.getElementById('bpDlgTitle'); if(tt) tt.textContent = '编辑断点'; }
  toast(wasEdit ? '断点已保存' : '断点已添加');
  if(!keep) bpDlgClose();
}

// ---------- 通用输入框（新建文件夹 / 重命名） ----------

function bpPrompt(title, defVal, onOk){
  const mask = document.getElementById('bpPrompt');
  document.getElementById('bpPromptTitle').textContent = title;
  const inp = document.getElementById('bpPromptVal');
  inp.value = defVal || '';
  mask.classList.add('show');
  setTimeout(() => inp.select(), 30);
  const close = () => { mask.classList.remove('show'); };
  const ok = () => {
    const v = (inp.value || '').trim();
    if(!v){ toast('不能为空'); return; }
    close();
    onOk(v);
  };
  document.getElementById('bpPromptOk').onclick = ok;
  document.getElementById('bpPromptCancel').onclick = close;
  document.getElementById('bpPromptX').onclick = close;
  inp.onkeydown = (e) => { if(e.key === 'Enter') ok(); else if(e.key === 'Escape') close(); };
}

// ---------- 右键菜单 ----------

function bpMenuClose(){
  const m = document.getElementById('bpMenu');
  if(m) m.classList.remove('show');
  // 子菜单（移动到）是动态插进来的，一并清掉
  const sub = document.getElementById('bpMenuSub');
  if(sub){ if(window.QMOTION) QMOTION.leaveAndRemove(sub, 'menu'); else sub.remove(); }
}

// 仅统计当前可见的已选项，避免搜索筛选隐藏掉的条目被批量误操作。
function bpSelCtx(){
  const vis = new Set(bpOrderedIds());
  const folderSet = new Set((state.bp && state.bp.folders) || []);
  const folders = state.bpSelF ? Array.from(state.bpSelF).filter(f => folderSet.has(f)) : [];
  const ids = state.bpSel ? Array.from(state.bpSel).filter(id => vis.has(id)) : [];
  if(folders.length && ids.length) return { kind:'mixed', folders, ids };
  if(folders.length) return { kind:'folder', folders, ids: [] };
  if(ids.length) return { kind:'rule', folders: [], ids };
  return { kind:'bg', folders: [], ids: [] };
}
function bpCtxRuleTargets(ctx){
  const out = [];
  const seen = new Set();
  const push = (b) => { if(b && b.id && !seen.has(b.id)){ seen.add(b.id); out.push(b); } };
  (ctx.ids || []).forEach(id => push(bpFind(id)));
  const fset = new Set(ctx.folders || []);
  if(fset.size){
    ((state.bp && state.bp.items) || []).forEach(b => { if(fset.has(bpFolderOf(b))) push(b); });
  }
  return out;
}
function bpRuleMoveBounds(id){
  const list = (state.bp && state.bp.items) || [];
  const i = list.findIndex(b => b && b.id === id);
  if(i < 0) return { canUp: false, canDown: false };
  const f = bpFolderOf(list[i]);
  let canUp = false, canDown = false;
  for(let k = i - 1; k >= 0; k--){ if(bpFolderOf(list[k]) === f){ canUp = true; break; } }
  for(let k = i + 1; k < list.length; k++){ if(bpFolderOf(list[k]) === f){ canDown = true; break; } }
  return { canUp, canDown };
}
async function bpMoveToFolder(idsOrId, folder){
  const raw = Array.isArray(idsOrId) ? idsOrId : (idsOrId ? [idsOrId] : []);
  const seen = new Set();
  const targets = [];
  raw.forEach(id => {
    if(!id || seen.has(id)) return;
    seen.add(id);
    const b = bpFind(id);
    if(b) targets.push(b);
  });
  if(!targets.length) return;
  const dest = folder || '';
  const destName = dest ? ('「' + dest + '」') : '根目录';
  const toMove = targets.filter(b => bpFolderOf(b) !== dest);
  const skipped = targets.length - toMove.length;
  if(!toMove.length){
    toast(targets.length > 1 ? ('选中的断点都已在' + destName + '里了') : ('已经在' + destName + '里了'));
    return;
  }
  toMove.forEach(b => { b.folder = dest; });
  if(dest) state.bpOpen.add(dest);
  bpRender();
  await bpSave();
  if(targets.length === 1){
    toast(dest ? ('已移动到' + destName) : '已移回根目录');
  } else {
    toast('已移动 ' + toMove.length + ' 条到' + destName + (skipped ? ('（跳过 ' + skipped + ' 条已在目标位置）') : ''));
  }
}
function bpMenuSpec(){
  const c = (state.bpMenuBg === true) ? { kind:'bg', folders: [], ids: [] } : bpSelCtx();
  const isBg = c.kind === 'bg', isRule = c.kind === 'rule', isFolder = c.kind === 'folder';
  const multi = (isRule && c.ids.length > 1) || (isFolder && c.folders.length > 1);
  const targets = bpCtxRuleTargets(c);
  const hasTargets = targets.length > 0;
  const allOn = hasTargets && targets.every(x => x.enabled !== false);
  const toggleWhy = isFolder ? '选中的文件夹内暂无规则' : '当前选区暂无规则';
  const I = (act, label, sc, opt) => Object.assign({ label:label, sc:sc || '', attr:{'data-m':act}, always:true }, opt || {});
  const toggle = allOn
    ? I('disable', '停用', 'Space', { disabled: !hasTargets, why: toggleWhy })
    : I('enable',  '启用', 'Space', { disabled: !hasTargets, why: toggleWhy });
  if(isBg){
    return [
      I('new', '新建断点', 'Ctrl+N'),
      I('newfolder', '新建文件夹', 'Ctrl+Shift+N'),
      { sep:true },
      I('import', '导入', 'Ctrl+I'),
      I('export', '导出', 'Ctrl+Shift+E'),
    ];
  }
  if(isRule){
    const bounds = multi ? { canUp: false, canDown: false } : bpRuleMoveBounds(c.ids[0]);
    return [
      I('edit', '编辑', 'Ctrl+E', { disabled: multi, why: '多选时不支持编辑' }),
      I('rename', '重命名', 'Ctrl+R', { disabled: multi, why: '多选时不支持重命名' }),
      I('dup', '复制副本', 'Ctrl+D', { disabled: multi, why: '多选时不支持复制副本' }),
      { sep:true },
      toggle,
      { sep:true },
      I('move', '移动到', 'Ctrl+M', { sub:true }),
      I('newfolder', '新建文件夹', 'Ctrl+Shift+N'),
      I('up', '上移', 'Ctrl+↑', { disabled: multi || !bounds.canUp, why: multi ? '多选时不支持上移' : '已经是第一条' }),
      I('down', '下移', 'Ctrl+↓', { disabled: multi || !bounds.canDown, why: multi ? '多选时不支持下移' : '已经是最后一条' }),
      { sep:true },
      I('selectall', '选中全部', 'Ctrl+A'),
      I('clearsel', '取消选中', 'Esc'),
      { sep:true },
      I('del', '删除', 'Delete'),
      I('import', '导入', 'Ctrl+I'),
      I('export', '导出', 'Ctrl+Shift+E'),
    ];
  }
  if(isFolder){
    const f = c.folders[0] || '';
    const open = state.bpOpen.has(f);
    const fi = ((state.bp && state.bp.folders) || []).indexOf(f);
    const fLen = ((state.bp && state.bp.folders) || []).length;
    return [
      I('newrule', '新建断点', 'Ctrl+N', { disabled: multi, why: '多选时不支持新建断点' }),
      { sep:true },
      toggle,
      I('renamefolder', '重命名', 'Ctrl+R', { disabled: multi || open, why: multi ? '多选时不支持重命名' : '文件夹展开时不支持重命名' }),
      { sep:true },
      I('fup', '上移', 'Ctrl+↑', { disabled: multi || fi <= 0, why: multi ? '多选时不支持上移' : '已经是第一个文件夹' }),
      I('fdown', '下移', 'Ctrl+↓', { disabled: multi || fi >= fLen - 1, why: multi ? '多选时不支持下移' : '已经是最后一个文件夹' }),
      { sep:true },
      I('selectall', '选中全部', 'Ctrl+A'),
      I('clearsel', '取消选中', 'Esc'),
      { sep:true },
      I('del', '删除', 'Delete'),
      I('import', '导入', 'Ctrl+I'),
      I('export', '导出', 'Ctrl+Shift+E'),
    ];
  }
  return [
    I('newrule', '新建断点', 'Ctrl+N', { disabled: true, why: '混选时不支持新建断点' }),
    { sep:true },
    toggle,
    I('renamefolder', '重命名', 'Ctrl+R', { disabled: true, why: '混选时不支持重命名' }),
    { sep:true },
    I('move', '移动到', 'Ctrl+M', { sub:true, disabled: true, why: '不支持同时移动文件夹和规则' }),
    I('fup', '上移', 'Ctrl+↑', { disabled: true, why: '混选时不支持上移' }),
    I('fdown', '下移', 'Ctrl+↓', { disabled: true, why: '混选时不支持下移' }),
    { sep:true },
    I('selectall', '选中全部', 'Ctrl+A'),
    I('clearsel', '取消选中', 'Esc'),
    { sep:true },
    I('del', '删除', 'Delete'),
    I('import', '导入', 'Ctrl+I'),
    I('export', '导出', 'Ctrl+Shift+E'),
  ];
}
function bpMenuHTML(){
  return menuRender(bpMenuSpec(), {}, { cls:'mi', noTick:true, scClass:'sc', disClass:'dis' }).html;
}

function bpMenuOpen(x, y){
  const m = document.getElementById('bpMenu');
  if(!m) return;
  m.innerHTML = bpMenuHTML();
  m.classList.add('show');
  ctxPlace(m, x, y, 6);
}

async function bpMenuAction(act){
  const ctx = bpSelCtx();
  const ids = ctx.ids.slice();
  const one = (ctx.kind === 'rule' && ids.length === 1) ? ids[0] : (ctx.kind === 'bg' ? (state.bpMenuId || '') : '');
  switch(act){
    case 'edit':
      if(ctx.kind === 'rule' && ids.length > 1){ toast('多选时不支持编辑'); break; }
      if(ctx.kind === 'folder' || ctx.kind === 'mixed'){ toast('请先选中单条断点'); break; }
      if(one) openBreakpointEditor(one);
      break;
    case 'dup':
      if(ctx.kind === 'rule' && ids.length > 1){ toast('多选时不支持复制副本'); break; }
      if(ctx.kind === 'folder' || ctx.kind === 'mixed'){ toast('请先选中单条断点'); break; }
      if(one) bpDuplicate(one);
      break;
    case 'rename':
      if(ctx.kind === 'folder'){
        if(ctx.folders.length !== 1){ toast('多选时不支持重命名'); break; }
        if(state.bpOpen.has(ctx.folders[0])){ toast('文件夹展开时不支持重命名'); break; }
        bpRenameFolder(ctx.folders[0]);
        break;
      }
      if(ctx.kind === 'mixed'){ toast('混选时不支持重命名'); break; }
      if(ctx.kind === 'rule' && ids.length > 1){ toast('多选时不支持重命名'); break; }
      if(one) bpPrompt('重命名', (bpFind(one) || {}).name || '', async (v) => {
        const b = bpFind(one); if(b){ b.name = v; bpRender(); await bpSave(); }
      });
      break;
    case 'enable':
    case 'disable': {
      const targets = bpCtxRuleTargets(ctx).map(b => b.id);
      if(!targets.length){
        toast(ctx.kind === 'folder' ? '选中的文件夹内暂无规则' : '当前选区暂无规则');
        break;
      }
      await bpApplyEnabled(targets, act === 'enable');
      break;
    }
    case 'newfolder': bpAddFolder(); break;
    case 'move': {
      if(ctx.kind === 'mixed'){ toast('不支持同时移动文件夹和规则'); break; }
      if(ctx.kind === 'folder'){ toast('不支持移动文件夹'); break; }
      if(ctx.kind !== 'rule' || !ids.length) break;
      const m = document.getElementById('bpMenu');
      if(m && !m.classList.contains('show')){
        const row = document.querySelector('#bpRows tr[data-id="' + ids[0] + '"]');
        const r = row ? row.getBoundingClientRect() : null;
        bpMenuOpen(r ? Math.round(r.left + 20) : 300, r ? Math.round(r.top + 10) : 300);
      }
      const mi = m && m.querySelector('.mi[data-m="move"]');
      if(mi && window.SUBHOVER && SUBHOVER.press) SUBHOVER.press(mi);
      else bpMoveMenu(mi);
      break;
    }
    case 'newrule': {
      if(ctx.kind === 'mixed'){ toast('混选时不支持新建断点'); break; }
      if(ctx.kind === 'folder' && ctx.folders.length > 1){ toast('多选时不支持新建断点'); break; }
      const nf = (ctx.folders || [])[0] || '';
      state.bpDlgFolder = nf;
      try{ localStorage.setItem(BP_PRESET_FOLDER_KEY, JSON.stringify({ folder: nf, ts: Date.now() })); }catch(e){}
      openBreakpointEditor('');
      break;
    }
    case 'renamefolder':
      if(ctx.kind === 'mixed'){ toast('混选时不支持重命名'); break; }
      if(ctx.folders.length !== 1){ toast('多选时不支持重命名'); break; }
      if(state.bpOpen.has(ctx.folders[0])){ toast('文件夹展开时不支持重命名'); break; }
      bpRenameFolder(ctx.folders[0]);
      break;
    case 'fup':
    case 'fdown':
      if(ctx.kind === 'mixed'){ toast(act === 'fup' ? '混选时不支持上移' : '混选时不支持下移'); break; }
      if(ctx.folders.length !== 1){ toast(act === 'fup' ? '多选时不支持上移' : '多选时不支持下移'); break; }
      await bpMoveFolder(ctx.folders[0], act === 'fup' ? -1 : 1);
      break;
    case 'up':
    case 'down': {
      const dir = act === 'up' ? -1 : 1;
      if(ctx.kind === 'mixed'){ toast(dir < 0 ? '混选时不支持上移' : '混选时不支持下移'); break; }
      if(ctx.kind === 'folder'){
        if(ctx.folders.length !== 1){ toast(dir < 0 ? '多选时不支持上移' : '多选时不支持下移'); break; }
        await bpMoveFolder(ctx.folders[0], dir);
        break;
      }
      if(ctx.kind === 'rule'){
        if(ids.length !== 1){ toast(dir < 0 ? '多选时不支持上移' : '多选时不支持下移'); break; }
        await bpMove(ids[0], dir);
      }
      break;
    }
    case 'del':
      if(ctx.kind === 'folder' && ctx.folders.length === 1){ await bpDeleteFolder(ctx.folders[0]); break; }
      if(ctx.kind === 'folder' || ctx.kind === 'mixed'){ await bpDeleteSel(ctx); break; }
      bpDelete(ids);
      break;
    case 'import':    bpImport(); break;
    case 'export':    bpExport(); break;
    case 'selectall': state.bpSel = new Set(bpOrderedIds()); state.bpSelF = new Set(state.bp.folders); bpRender(); break;
    case 'clearsel':  state.bpSel.clear(); state.bpSelF.clear(); bpRender(); break;
    case 'new':       openBreakpointEditor(''); break;
  }
}

function bpMoveMenu(anchorEl){
  const m = document.getElementById('bpMenu');
  if(!m) return;
  const old = document.getElementById('bpMenuSub');
  if(old) old.remove();
  const ctx = bpSelCtx();
  const ids = (ctx.kind === 'rule' && ctx.ids.length) ? ctx.ids : (state.bpMenuId ? [state.bpMenuId] : []);
  const rules = ids.map(id => bpFind(id)).filter(Boolean);
  const isMulti = rules.length > 1;
  const inDest = (dest) => rules.length > 0 && rules.every(b => bpFolderOf(b) === dest);
  const sub = document.createElement('div');
  sub.className = 'bpmenu show';
  sub.id = 'bpMenuSub';
  const items = [
    { label:'根目录', attr:{'data-mv':''}, always:true, disabled:inDest(''),
      why: isMulti ? '选中的断点都已在根目录里了' : '已经在根目录里了' }
  ];
  if(state.bp.folders.length){
    state.bp.folders.forEach(f => {
      items.push({ label:f, attr:{'data-mv':f}, always:true, disabled:inDest(f),
        why: isMulti ? ('选中的断点都已在「' + f + '」里了') : ('已经在「' + f + '」里了') });
    });
  } else {
    items.push({ label:'（暂无文件夹）', always:true, disabled:true, why:'请先新建文件夹' });
  }
  sub.innerHTML = menuRender(items, {}, { cls:'mi', noTick:true, scClass:'sc', disClass:'dis' }).html;
  document.body.appendChild(sub);
  ctxSubPlace(sub, anchorEl || m.querySelector('.mi[data-m="move"]') || m, -2);
  sub.onclick = async (e) => {
    e.stopPropagation();
    const el = e.target.closest('.mi');
    if(!el) return;
    if(el.classList.contains('dis')){ if(el.dataset.why) toast(el.dataset.why); return; }
    if(!el.hasAttribute('data-mv')) return;
    const to = el.getAttribute('data-mv') || '';
    bpMenuClose();
    await bpMoveToFolder(ids, to);
  };
}

// （批二）：文件夹重命名（组内条目的 folder 一起改）
function bpRenameFolder(old){
  bpPrompt('重命名文件夹', old, async (name) => {
    if(name === old) return;
    if(state.bp.folders.indexOf(name) >= 0){ toast('同名文件夹已存在'); return; }
    const i = state.bp.folders.indexOf(old);
    if(i < 0) return;
    state.bp.folders[i] = name;
    state.bp.items.forEach(b => { if(b && b.folder === old) b.folder = name; });
    if(state.bpOpen.has(old)){ state.bpOpen.delete(old); state.bpOpen.add(name); }
    bpRender(); await bpSave();
    toast('已重命名为「' + name + '」');
  });
}
// 文件夹排序（只在文件夹之间换位）
async function bpMoveFolder(f, dir){
  const arr = state.bp.folders || [];
  const i = arr.indexOf(f), j = i + dir;
  if(i < 0 || j < 0 || j >= arr.length) return;
  const t = arr[i]; arr[i] = arr[j]; arr[j] = t;
  bpRender(); await bpSave();
}
// （批二）：删文件夹 = 连同组内断点一起删（原来是移回根目录）
async function bpDeleteFolder(f){
  const n = ((state.bp && state.bp.items) || []).filter(b => bpFolderOf(b) === f).length;
  const text = n > 0
    ? ('确定删除文件夹「' + f + '」及其下的 ' + n + ' 条规则？删除后将无法恢复！')
    : ('确定删除文件夹「' + f + '」？删除后将无法恢复！');
  const ok = await openConfirm({ text, okText:'删除' });
  if(!ok) return;
  state.bp.items = (state.bp.items || []).filter(b => bpFolderOf(b) !== f);
  state.bp.folders = (state.bp.folders || []).filter(x => x !== f);
  state.bpOpen.delete(f);
  if(state.bpSelF) state.bpSelF.delete(f);
  bpRender(); await bpSave();
  toast('已删除文件夹「' + f + '」');
}
// 混选（文件夹 + 规则）删除
async function bpDeleteSel(ctx){
  const folders = (ctx.folders || []).slice();
  const ids = (ctx.ids || []).slice();
  if(!folders.length && !ids.length) return;
  const parts = [];
  if(folders.length) parts.push(folders.length + ' 个文件夹');
  if(ids.length) parts.push(ids.length + ' 条规则');
  const ok = await openConfirm({ text: '确定删除选中的 ' + parts.join('和 ') + '？删除后将无法恢复！', okText:'删除' });
  if(!ok) return;
  if(folders.length){
    const fset = new Set(folders);
    state.bp.items = (state.bp.items || []).filter(b => !fset.has(bpFolderOf(b)));
    state.bp.folders = (state.bp.folders || []).filter(x => !fset.has(x));
    folders.forEach(f => state.bpOpen.delete(f));
  }
  if(ids.length){
    const idSet = new Set(ids);
    state.bp.items = (state.bp.items || []).filter(b => !idSet.has(b.id));
  }
  folders.forEach(f => state.bpSelF.delete(f));
  ids.forEach(i => state.bpSel.delete(i));
  bpRender(); await bpSave();
  toast('已删除 ' + parts.join('和'));
}
async function bpAddFolder(){
  bpPrompt('新建文件夹', '', async (name) => {
    if(state.bp.folders.indexOf(name) >= 0){ toast('同名文件夹已存在'); return; }
    state.bp.folders.push(name);
    state.bpOpen.add(name);
    bpRender(); await bpSave();
    toast('已新建文件夹「' + name + '」');
  });
}
