// ---------- 规则渲染 ----------
// 规则卡片摘要：类型名 + 已配置内容概览
// - 新版（有 type）：按类型显示，并列出三部分各自是否已配 / 规模
// - 旧版（无 type）：沿用 target · op 的展示，保证历史规则看得懂
function ruleSummary(r){
  if(r.type){
    const T = reTypeOf(r.type);
    // 只统计**已启用**的部分（未启用 = 不参与替换，不该出现在摘要里）
    const on = (flag, val) => (flag === undefined || flag === null) ? String(val || '').trim() !== '' : !!flag;
    const parts = [];
    // R3：重定向显示目标地址；替换请求用「请求*」措辞（原来写死成响应，会把请求规则显示成响应）
    if(r.type === 'redirect'){
      parts.push('→ ' + (String(r.redirectTo || '').trim() || '—'));
      if(r.preserveHost) parts.push(QI18N.t('rw.preserve_host'));
      if(String(r.redirectExclude || '').trim()) parts.push(QI18N.t('rw.exclude_prefix', { v: r.redirectExclude }));
      return { name: T.name, ico: T.ico, cls: 'req', parts: parts.join(' · ') };
    }
    const side = r.type === 'replaceRequest' ? QI18N.t('col.req') : QI18N.t('col.resp');
    if(r.reqMethod || r.reqPath) parts.push(QI18N.t('rw.req_line', { v: [r.reqMethod, r.reqPath].filter(Boolean).join(' ') }));
    if(on(r.statusOn, r.statusValue)) parts.push(QI18N.t('rw.side_line', { side: side, v: String(r.statusValue || '').trim() || '—' }));
    if(on(r.headersOn, r.headersValue)){
      const n = String(r.headersValue || '').split('\n').filter(x => x.trim() !== '').length;
      parts.push(n ? QI18N.t('rw.side_hdr_n', { side: side, n: n }) : QI18N.t('rw.side_hdr_clear', { side: side }));
    }
    if(on(r.bodyOn, r.bodyValue)){
      parts.push(r.bodyValue ? QI18N.t('rw.side_body_len', { side: side, n: r.bodyValue.length }) : QI18N.t('rw.side_body_empty', { side: side }));
    }
    if(r.mods && r.mods.length){
      const modScopeActive = (sc) => {
        const flag = sc === 'query' ? r.queryOn : sc === 'header' ? r.headersOn : sc === 'body' ? r.bodyOn : undefined;
        return (flag === undefined || flag === null) ? true : !!flag;
      };
      const activeMods = r.mods.filter(m => m && m.enabled !== false && modScopeActive(m.scope));
      if(activeMods.length){
        parts.push(QI18N.t('rw.mod_n_items', { n: activeMods.length }));
        activeMods.slice(0, 2).forEach(m => parts.push(modOpSummary(m)));
      }
    }
    return { name: T.name, ico: T.ico, cls: r.type === 'replaceRequest' ? 'req' : 'res', parts: parts.join(' · ') || QI18N.t('rw.none_enabled') };
  }
  // 旧版单目标规则
  let parts = esc(r.target || '') + ' · ' + esc(r.op || '');
  if(r.headerName) parts += ' · ' + esc(r.headerName);
  if(r.value) parts += ' → ' + esc(String(r.value).slice(0, 60)) + (String(r.value).length > 60 ? '…' : '');
  return { name: r.kind === 'request' ? QI18N.t('col.req') : QI18N.t('col.resp'), ico: '', cls: r.kind === 'request' ? 'req' : 'res', parts };
}

// ---------- 重写列表：文件夹 / 搜索 / 右键菜单 / 总开关 ----------
//
// 文件夹与「启用重写」总开关存在后端的 rewrite.json（见 proxy/rewrite.go），
// 规则本身仍走 /api/rules（每条带 folder 字段）。

// 文件夹图标（图2 文件夹行左侧）。需求2：根据 open 状态切换图标 ——
// 闭合态 = 经典「文件夹」（仅露出上半页纸），展开态 = 「打开的文件夹」（纸面向上抬起、露出里面）
// 两个图标都用 24×24 viewBox，保证切换不抖动。
const RW_FOLDER_ICO_CLOSED = qSvg('ic_action_folder_collapse');
// 展开态：使用统一的展开文件夹图标。
const RW_FOLDER_ICO_OPEN   = qSvg('ic_action_folder_expand');
// 兼容旧名字（避免破坏引用了 RW_FOLDER_ICO 的旧代码分支；当前唯一调用已切到 *ICO(open)）
const RW_FOLDER_ICO = RW_FOLDER_ICO_CLOSED;
function RW_FOLDER_ICO_FOR(open){ return open ? RW_FOLDER_ICO_OPEN : RW_FOLDER_ICO_CLOSED; }

// rwEnsureState 懒初始化：不改 state 定义处，避免与其它分支的字段新增互相踩。
function rwEnsureState(){
  if(!Array.isArray(state.rwFolders)) state.rwFolders = [];
  if(!(state.rwOpen instanceof Set)) state.rwOpen = new Set();
  if(typeof state.rwEnabled !== 'boolean') state.rwEnabled = true;
  if(typeof state.rwSearch !== 'string') state.rwSearch = '';
  if(typeof state.rwMenuId !== 'string') state.rwMenuId = '';
  // 勾选框语义是「行选中」，选中集/连选锚点单独放（不等于规则的 enabled）
  if(!(state.rwSel instanceof Set)) state.rwSel = new Set();
  if(typeof state.rwAnchor !== 'string') state.rwAnchor = '';
  // （问题3）：文件夹行也可选中（与规则选中集分开存）
  if(!(state.rwSelF instanceof Set)) state.rwSelF = new Set();
}

function rwFind(id){ return (state.rules || []).find(r => r && r.id === id) || null; }

// 归属判定：文件夹已被删掉时，规则自动落回根目录（不丢数据）
function rwFolderOf(r){
  return (r && r.folder && state.rwFolders.indexOf(r.folder) >= 0) ? r.folder : '';
}

function rwFiltered(){
  const q = (state.rwSearch || '').trim().toLowerCase();
  if(!q) return state.rules;
  return state.rules.filter(r =>
    String(r.name || '').toLowerCase().indexOf(q) >= 0 ||
    String(r.urlPattern || '').toLowerCase().indexOf(q) >= 0 ||
    String(r.filter || '').toLowerCase().indexOf(q) >= 0);
}

const RW_BHV_NAME = {
  get replaceResponse(){ return QI18N.t('rw.type_replace_resp'); }, get replaceRequest(){ return QI18N.t('rw.type_replace_req'); }, get redirect(){ return QI18N.t('rw.type_redirect'); },
  get modifyRequest(){ return QI18N.t('rw.type_modify_req'); }, get modifyResponse(){ return QI18N.t('rw.type_modify_resp'); },
};

// 规则行：名称列内 = (缩进占位) + 勾选框(行选中) + 名字。
// 注意规则行**没有图标**（图里就是这样），编辑走双击 / 右键菜单。
function rwRowHTML(r, idx, inFolder){
  const sm = ruleSummary(r);
  const on = r.enabled !== false;
  const sel = state.rwSel.has(r.id);
  // 第二列显示「真正的匹配条件」：有表达式就显示表达式（它接管了匹配），否则显示旧的方法 + URL
  const pat = r.filter
    ? '<span class="u-purple">' + qSvg('ic_tool_regex') + '</span> ' + esc(r.filter)
    : (r.urlPattern ? esc(r.urlPattern) : '<span class="u-fg3">' + esc(QI18N.t('rw.any_url')) + '</span>');
  // 方法只在「非任意」时才作前缀（图里任意方法时该列直接是 URL 模式）
  const mtPre = (!r.filter && r.method && r.method !== 'ANY') ? esc(r.method) + ' ' : '';
  const bhv = RW_BHV_NAME[r.type] || sm.name || '';
  return `<tr class="frow ${on ? '' : 'off'} ${sel ? 'sel' : ''}" data-id="${esc(r.id)}">

    <td class="c-chk qlist-chk"><input type="checkbox" class="rwchk" data-act="sel" ${on ? 'checked' : ''}></td>
    <td><div class="nm">${inFolder ? '<span class="rw-ind"></span>' : ''}
      ${inFolder ? '' : '<span class="rw-foldind"></span>'}<span class="rwname">${esc(r.name || QI18N.t('rw.rule_hash', { n: idx + 1 }))}</span></div></td>
    <td class="pat">${mtPre}${pat}</td>
    <td class="bhv">${esc(bhv)}</td>
  </tr>`;
}

// ---------- 规则列表通用：行选中（规则行 + 文件夹行），**就地改 class** ----------
// 为什么不能整表重绘：单击若重建 tbody，浏览器两次点击落在**不同节点**上，
// 第二次点击的 clickCount 归 1 ⇒ dblclick 不再成立（用户报的「双击打不开」），顺带还会丢滚动位置。
// 键约定：文件夹 = 'f:<名>'，规则 = 'r:<id>'；文件夹选中集与规则选中集分开存（菜单/删除各自用）。
function ruleListKey(tr){
  return tr.classList.contains('folder')
    ? 'f:' + (tr.getAttribute('data-folder') || '')
    : 'r:' + (tr.getAttribute('data-id') || '');
}
function ruleListKeys(tb){
  const out = [];
  tb.querySelectorAll('tr').forEach(tr => {
    if(tr.classList.contains('folder')){
      if(tr.getAttribute('data-folder') !== null) out.push(ruleListKey(tr));
    }else if(tr.getAttribute('data-id')){
      out.push(ruleListKey(tr));
    }
  });
  return out;
}
function ruleListPaint(tb, selRules, selFolders){
  if(!tb) return;
  tb.querySelectorAll('tr').forEach(tr => {
    const on = tr.classList.contains('folder')
      ? !!(selFolders && selFolders.has(tr.getAttribute('data-folder') || ''))
      : !!(selRules && selRules.has(tr.getAttribute('data-id') || ''));
    tr.classList.toggle('sel', on);
  });
}
// 返回 true = 这次点击被选中逻辑消费（调用方别再重绘）
function ruleListClick(tb, e, selRules, selFolders){
  if(!tb || !selRules || !selFolders) return false;
  if(e.target.closest('input')) return false;
  const tr = e.target.closest('tr');
  if(!tr) return false;
  const isF = tr.classList.contains('folder');
  if(isF && tr.getAttribute('data-folder') === null) return false;
  const val = isF ? (tr.getAttribute('data-folder') || '') : (tr.getAttribute('data-id') || '');
  if(!isF && !val) return false;
  const key = ruleListKey(tr);
  if(e.shiftKey && tb.dataset.selAnchor){
    const keys = ruleListKeys(tb);
    const a = keys.indexOf(tb.dataset.selAnchor), b = keys.indexOf(key);
    if(a >= 0 && b >= 0){
      if(!(e.ctrlKey || e.metaKey)){ selRules.clear(); selFolders.clear(); }
      const lo = Math.min(a, b), hi = Math.max(a, b);
      for(let i = lo; i <= hi; i++){
        const k = keys[i];
        if(k.slice(0, 2) === 'f:') selFolders.add(k.slice(2)); else selRules.add(k.slice(2));
      }
    }else{
      if(!(e.ctrlKey || e.metaKey)){ selRules.clear(); selFolders.clear(); }
      if(isF) selFolders.add(val); else selRules.add(val);
      tb.dataset.selAnchor = key;
    }
  }else if(e.ctrlKey || e.metaKey){
    let added = false;
    if(isF){ if(selFolders.has(val)) selFolders.delete(val); else { selFolders.add(val); added = true; } }
    else { if(selRules.has(val)) selRules.delete(val); else { selRules.add(val); added = true; } }
    if(added){
      tb.dataset.selAnchor = key;
    }else if(tb.dataset.selAnchor === key){
      const firstR = selRules.size ? ('r:' + Array.from(selRules)[selRules.size - 1]) : '';
      const firstF = selFolders.size ? ('f:' + Array.from(selFolders)[selFolders.size - 1]) : '';
      tb.dataset.selAnchor = firstR || firstF || '';
    }
  }else{
    selRules.clear(); selFolders.clear();
    if(isF) selFolders.add(val); else selRules.add(val);
    tb.dataset.selAnchor = key;
  }
  ruleListPaint(tb, selRules, selFolders);
  return true;
}
// 点列表内容区空白（含表格下方空区）取消选中。
// 挂在列表的滚动容器上：表格只占内容高度，下面的空白属于容器（.bpbody）。
function bindBlankDeselect(tb, clear){
  if(!tb) return;
  const box = tb.closest('.bpbody') || tb.parentNode;
  if(!box || box.dataset.blankDeselect) return;
  box.dataset.blankDeselect = '1';
  box.addEventListener('click', (e) => {
    if(e.target.closest('tr')) return;                                // 点在行（含表头行）上不动
    if(e.target.closest('input,button,select,textarea,label')) return;
    clear();
  });
}

function renderRules(){
  const tb = $('#ruleRows');
  if(!tb) return;
  qlistAttach('ruleRows');
  if(!Array.isArray(state.rules)) state.rules = [];
  rwEnsureState();
  const items = rwFiltered();

  const groups = new Map();
  groups.set('', []);
  state.rwFolders.forEach(f => { if(!groups.has(f)) groups.set(f, []); });
  items.forEach(r => {
    const k = rwFolderOf(r);
    if(!groups.has(k)) groups.set(k, []);
    groups.get(k).push(r);
  });

  // 渲染顺序：**先各文件夹（含组内规则），最后才是根目录规则** ——
  let html = '';
  state.rwFolders.forEach(f => {
    const list = groups.get(f) || [];
    const open = state.rwOpen.has(f);
    const ids = list.map(r => r.id);
    // 文件夹勾选框 = 整组是否**全部启用**（对齐设置窗口/网关；不再是「选中」）
    const allOn = ids.length > 0 && ids.every(id => { const r = rwFind(id); return !!(r && r.enabled !== false); });
    // 文件夹行：勾选框（整组选中）+ 占位 + 图标 + 名字。
    // 没有折叠箭头 —— 展开/折叠靠**双击整行**（工具提示里写明）。
    html += `<tr class="folder${state.rwSelF.has(f) ? ' sel' : ''}" data-folder="${esc(f)}" data-gids="${esc(ids.join(','))}">
      <td class="c-chk qlist-chk"><input type="checkbox" class="rwchk" data-grp="1" ${allOn ? 'checked' : ''}></td>
      <td><div class="nm">
        <span class="rw-foldind"></span>
        <span class="rwico">${RW_FOLDER_ICO_FOR(open)}</span>
        <span class="rwname">${esc(f)}</span>
      </div></td><td></td><td></td></tr>`;
    if(open){ list.forEach(r => { html += rwRowHTML(r, state.rules.indexOf(r), true); }); }
  });
  (groups.get('') || []).forEach(r => { html += rwRowHTML(r, state.rules.indexOf(r), false); });

  tb.innerHTML = html;
  // 文件夹行「部分启用」用 indeterminate 表达（HTML 属性做不到，必须渲染后设）
  tb.querySelectorAll('tr.folder').forEach(tr => {
    const cb = tr.querySelector('input[data-grp]'); if(!cb) return;
    const ids = (tr.getAttribute('data-gids') || '').split(',').filter(Boolean);
    const on = ids.map(id => { const r = rwFind(id); return !!(r && r.enabled !== false); });
    cb.indeterminate = on.some(Boolean) && !on.every(Boolean);
  });

  // 总开关关闭时：列表**视觉置灰但仍可勾选**。
  tb.classList.toggle('rwoff', !state.rwEnabled);

  const emp = $('#ruleEmpty');
  if(emp) emp.style.display = state.rules.length ? 'none' : '';
  const en = $('#rwEnabled');
  if(en) en.checked = !!state.rwEnabled;

  // ---- 事件 ----
  // 文件夹勾选框 = 整组**启用/停用**
  tb.querySelectorAll('input[data-grp]').forEach(cb => {
    cb.onclick = (e) => e.stopPropagation();
    cb.onchange = async () => {
      const tr = cb.closest('tr');
      const ids = (tr.getAttribute('data-gids') || '').split(',').filter(Boolean);
      const want = cb.checked;
      ids.forEach(id => { const r = rwFind(id); if(r) r.enabled = want; });
      renderRules();
      const ok = await syncRules();
      if(!ok){ ids.forEach(id => { const r = rwFind(id); if(r) r.enabled = !want; }); renderRules(); }
    };
  });
  // 见 SPEC/ref §10
  // 原来这里是「行选中」，用户会误以为「勾掉 = 停用」而实际没生效 —— 当天 bug 的直接来源。
  // 失败时 rwToggleRule 内部会回滚 UI，保证界面与内核一致。
  tb.querySelectorAll('input[data-act="sel"]').forEach(cb => {
    cb.onclick = (e) => {
      e.stopPropagation();
      const tr = cb.closest('tr');
      const id = tr && tr.getAttribute('data-id');
      if(!id) return;
      rwToggleRule(id);
    };
  });
  // 双击：**文件夹行 = 展开 / 折叠该组**；规则行 = 打开编辑器。
  // （按需求去掉了文件夹左侧的折叠箭头，折叠能力改由双击承担）
  // 行左键点击 = **选中该条**（单选；Ctrl/Cmd 多选、Shift 连选）—— 用户要求：
  // 勾选框改作「启用/停用」后，选中改由**点行**触发（选中底仍 = --sel 强调色@25%）。
  tb.onclick = (e) => {
    // 单击 = 选中（规则行 / 文件夹行）—— **就地切 class、不重绘**
    if(!ruleListClick(tb, e, state.rwSel, state.rwSelF)) return;
    const tr = e.target.closest('tr');
    state.rwAnchor = (tr && tr.getAttribute('data-id')) || '';
  };
  // （问题3）：点列表空白取消选中（规则 + 文件夹一起清）
  bindBlankDeselect(tb, () => {
    if(!state.rwSel.size && !state.rwSelF.size) return;
    state.rwSel.clear(); state.rwSelF.clear();
    ruleListPaint(tb, state.rwSel, state.rwSelF);
  });
  tb.ondblclick = (e) => {
    const tr = e.target.closest('tr');
    if(!tr) return;
    if(e.target.closest('input')) return;   // 勾选框上的双击不当作展开 / 编辑
    if(tr.classList.contains('folder')){
      const f = tr.getAttribute('data-folder') || '';
      if(state.rwOpen.has(f)){
        const finish = () => { state.rwOpen.delete(f); renderRules(); };
        if(window.QMOTION) QMOTION.collapseRows(tb, tr, finish, 40);
        else finish();
      }else{
        state.rwOpen.add(f);
        renderRules();
        if(window.QMOTION) QMOTION.revealRows(tb, f, 40);
      }
      return;
    }
    const id = tr.getAttribute('data-id');
    if(id){ const r = rwFind(id); if(!openRewriteRuleWindow(id, r ? (r.name || '') : '')) loadRuleToEditor(id); }
  };
  // （批二）：右键按目标类型出菜单（规则 / 文件夹 / 混选 / 空白），
  // 右键未选中的行时先把它选上（与规则行一致；就地改 class 不重绘）。
  tb.oncontextmenu = (e) => {
    e.preventDefault();
    const tr = e.target.closest('tr');
    state.rwMenuBg = false;
    if(tr && tr.classList.contains('folder')){
      const f = tr.getAttribute('data-folder') || '';
      if(!state.rwSelF.has(f)){ state.rwSel.clear(); state.rwSelF.clear(); state.rwSelF.add(f); ruleListPaint(tb, state.rwSel, state.rwSelF); }
      const ctx = rwSelCtx();
      state.rwMenuId = (ctx.kind === 'rule' && ctx.ids.length === 1) ? ctx.ids[0] : '';
      rwMenuOpen(e.clientX, e.clientY);
      return;
    }
    if(tr && tr.getAttribute('data-id')){
      const rid = tr.getAttribute('data-id');
      if(!state.rwSel.has(rid)){ state.rwSel.clear(); state.rwSelF.clear(); state.rwSel.add(rid); ruleListPaint(tb, state.rwSel, state.rwSelF); }
      const ctx = rwSelCtx();
      state.rwMenuId = (ctx.kind === 'rule' && ctx.ids.length === 1) ? ctx.ids[0] : '';
      rwMenuOpen(e.clientX, e.clientY);
      return;
    }
    state.rwMenuBg = true;
    state.rwMenuId = '';
    rwMenuOpen(e.clientX, e.clientY);
  };

  if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
}

// 当前列表里可见（已渲染）的规则 id，按渲染顺序 —— Shift 连选用。
// 折叠起来的组不算在内，与用户看到的顺序一致。
function rwVisibleIds(){
  const out = [];
  const groups = new Map();
  groups.set('', []);
  state.rwFolders.forEach(f => groups.set(f, []));
  rwFiltered().forEach(r => {
    const k = rwFolderOf(r);
    if(!groups.has(k)) groups.set(k, []);
    groups.get(k).push(r);
  });
  state.rwFolders.forEach(f => {
    if(!state.rwOpen.has(f)) return;
    (groups.get(f) || []).forEach(r => out.push(r.id));
  });
  (groups.get('') || []).forEach(r => out.push(r.id));
  return out;
}

// ---------- 重写总开关与文件夹（后端 rewrite.json） ----------

let _rwConfigSyncBound = false;
let _rwRemoteToastAt = 0;

function rwEnsureConfigSync(){
  if(_rwConfigSyncBound) return;
  if(typeof window.subscribeConfigChanges !== 'function') return;
  if(!document.body || !document.body.classList.contains('rewritewin')) return;
  _rwConfigSyncBound = true;
  window.subscribeConfigChanges(['rewrite'], async function(){
    await rwReloadAll();
  });
}

async function rwLoadConfig(){
  rwEnsureState();
  rwEnsureConfigSync();
  if(state.coreOnline){
    try{
      const r = await fetch(CORE + '/api/rewrite/config', {cache:'no-store'});
      if(r.ok){
        const d = await r.json();
        state.rwEnabled = d.enabled !== false;
        state.rwFolders = Array.isArray(d.folders) ? d.folders.slice() : [];
        state.rwCfgLoaded = true; // 载入成功才允许 rwSaveConfig 写回
        if(!_rwCfgSaving && !_rwCfgDirty) _rwCfgConfirmed = !!state.rwEnabled;
      }
    }catch(e){}
  }
  renderRules();
}

async function rwSaveConfig(){
  rwEnsureState();
  if(!state.coreOnline) return false;
  if(!state.rwCfgLoaded){
    // 还没从内核读到过总开关/文件夹 → 拒绝写回。
    // 否则会把 state.rwFolders 的默认空数组覆盖上去，把用户的文件夹清空。
    if(typeof console !== 'undefined') console.warn('rwSaveConfig: config not loaded yet, skipping save');
    return false;
  }
  try{
    const r = await fetch(CORE + '/api/rewrite/config', {
      method:'PUT', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ enabled: !!state.rwEnabled, folders: state.rwFolders }),
    });
    // （需求3）：总开关的变更也要广播
    // —— syncRules 只覆盖单条规则，总开关走的是这里。
    if(r.ok && typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
    return r.ok;
  }catch(e){ return false; }
}

// rwReloadAll 重新拉「总开关 + 文件夹 + 规则列表」并重渲染。
// 供跨窗口同步用：总开关与单条规则的启用态可能在别的窗口被改过。
// ⚠ 正在编辑规则时**跳过重载**，否则会把用户没保存的草稿冲掉。
async function rwReloadAll(){
  if(typeof state === 'undefined' || !state.coreOnline) return false;
  try{
    const rr = await fetch(CORE + '/api/rules', {cache:'no-store'});
    if(rr.ok){
      const rd = await rr.json();
      state.rules = Array.isArray(rd) ? rd : [];
      state.rulesLoaded = true;
    }
  }catch(e){}
  await rwLoadConfig();   // 内部会 renderRules（主窗口无 #ruleRows，已有守卫）
  return true;
}

let _rwCfgSaving = false;
let _rwCfgDirty = false;
let _rwCfgSeq = 0;
let _rwCfgConfirmed = null;

// 原地同步顶栏重写快捷菜单的开关态与置灰态，避免重设 innerHTML 销毁节点吞掉快速连点。
function rwCtxSyncDOM(){
  const m = $('#rwMenu');
  if(!m || !m.classList.contains('show') || !m.classList.contains('rwctx')) return;
  const locked = !state.rwEnabled;
  const lockedWhy = QI18N.t('rw.master_off');
  const tgl = m.querySelector('.mi[data-c="toggle"] > span:first-child');
  if(tgl) tgl.textContent = state.rwEnabled ? QI18N.t('rl.disable') : QI18N.t('rl.enable');
  if(locked) hideRwMenuSub();
  m.querySelectorAll('.mi[data-gsub]').forEach(el => {
    el.classList.toggle('dis', locked);
    el.setAttribute('aria-disabled', locked ? 'true' : 'false');
    if(locked) el.setAttribute('data-why', lockedWhy);
    else el.removeAttribute('data-why');
    const chev = el.querySelector('.chev');
    if(chev) chev.textContent = locked ? '' : '›';
  });
  m.querySelectorAll('.mi[data-rtoggle]').forEach(el => {
    el.classList.toggle('dis', locked);
    el.setAttribute('aria-disabled', locked ? 'true' : 'false');
    if(locked) el.setAttribute('data-why', lockedWhy);
    else el.removeAttribute('data-why');
    const r = rwFind(el.getAttribute('data-rtoggle'));
    const chkEl = el.querySelector('.ctxchk');
    if(chkEl && r) chkEl.textContent = (r.enabled !== false) ? '✓' : '';
  });
  const sub = document.getElementById('rwMenuSub');
  if(sub){
    sub.querySelectorAll('.mi[data-rtoggle]').forEach(el => {
      el.classList.toggle('dis', locked);
      el.setAttribute('aria-disabled', locked ? 'true' : 'false');
      const r = rwFind(el.getAttribute('data-rtoggle'));
      const chkEl = el.querySelector('.rwsub-chk');
      if(chkEl && r) chkEl.textContent = (r.enabled !== false) ? '✓' : '';
    });
  }
}

function rwSyncAllUI(){
  renderRules();
  if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
  rwCtxSyncDOM();
}

// 串行合并写回总开关配置：连点期间只保留最新终态，避免并发 PUT 乱序覆盖。
async function rwFlushConfig(){
  if(_rwCfgSaving){ _rwCfgDirty = true; return; }
  _rwCfgSaving = true;
  try{
    while(_rwCfgDirty){
      _rwCfgDirty = false;
      const sentSeq = _rwCfgSeq;
      const sentEnabled = !!state.rwEnabled;
      const ok = await rwSaveConfig();
      if(ok){
        _rwCfgConfirmed = sentEnabled;
      }else if(!_rwCfgDirty && _rwCfgSeq === sentSeq){
        if(_rwCfgConfirmed !== null) state.rwEnabled = _rwCfgConfirmed;
        rwSyncAllUI();
        toast(QI18N.t('rw.toggle_unsaved'));
      }
    }
  }finally{
    _rwCfgSaving = false;
  }
}

// 切换「启用重写」总开关（供勾选框、顶栏快捷菜单与 Ctrl+Shift+K 共用）
function rwToggleEnabled(){
  rwEnsureState();
  if(!_rwCfgSaving) _rwCfgConfirmed = !!state.rwEnabled;
  const want = !state.rwEnabled;
  state.rwEnabled = want;
  _rwCfgSeq++;
  _rwCfgDirty = true;
  rwSyncAllUI();
  toast(want ? QI18N.t('rw.master_on_toast') : QI18N.t('rw.master_off_toast'));
  return rwFlushConfig();
}

function rwSetEnabled(on){
  rwEnsureState();
  const want = !!on;
  if(state.rwEnabled === want){ rwSyncAllUI(); return Promise.resolve(); }
  if(!_rwCfgSaving) _rwCfgConfirmed = !!state.rwEnabled;
  state.rwEnabled = want;
  _rwCfgSeq++;
  _rwCfgDirty = true;
  rwSyncAllUI();
  toast(want ? QI18N.t('rw.master_on_toast') : QI18N.t('rw.master_off_toast'));
  return rwFlushConfig();
}

function rwAddFolder(){
  rwEnsureState();
  bpPrompt(QI18N.t('rl.new_folder'), '', async (name) => {
    if(state.rwFolders.indexOf(name) >= 0){ toast(QI18N.t('rl.folder_exists')); return; }
    state.rwFolders.push(name);
    state.rwOpen.add(name);
    renderRules(); await rwSaveConfig();
    toast(QI18N.t('rl.folder_created', { name: name }));
  });
}

function rwRenameFolder(f){
  bpPrompt(QI18N.t('rl.rename_folder'), f, async (name) => {
    if(name === f) return;
    if(state.rwFolders.indexOf(name) >= 0){ toast(QI18N.t('rl.folder_exists')); return; }
    const i = state.rwFolders.indexOf(f);
    if(i < 0) return;
    state.rwFolders[i] = name;
    state.rules.forEach(r => { if(r && r.folder === f) r.folder = name; });   // 组内规则同步改名
    if(state.rwOpen.has(f)){ state.rwOpen.delete(f); state.rwOpen.add(name); }
    renderRules(); await rwSaveConfig(); await syncRules();
    toast(QI18N.t('rl.renamed_to', { name: name }));
  });
}

// （批二）：文件夹删除语义改为「删夹 + 删组内全部规则」（原来是「先移出去才能删」）。
async function rwDeleteFolder(f){
  const n = (state.rules || []).filter(r => r && rwFolderOf(r) === f).length;
  const text = n > 0
    ? QI18N.t('rl.del_folder_rules', { name: f, n: n })
    : QI18N.t('rl.del_folder', { name: f });
  const _okF = await openConfirm({ text, okText: QI18N.t('common.delete') });
  if(!_okF) return;
  state.rules = (state.rules || []).filter(r => rwFolderOf(r) !== f);
  state.rwFolders = state.rwFolders.filter(x => x !== f);
  state.rwOpen.delete(f);
  if(state.rwSelF) state.rwSelF.delete(f);
  renderRules(); await rwSaveConfig(); await syncRules();
  toast(QI18N.t('rl.folder_deleted', { name: f }));
}
// 混选（文件夹 + 规则）删除：文件夹连同组内规则一起删；提示里分开报夹数与条数。
async function rwDeleteSel(ctx){
  const folders = (ctx.folders || []).slice();
  const ids = (ctx.ids || []).slice();
  if(!folders.length && !ids.length) return;
  const parts = [];
  if(folders.length) parts.push(QI18N.t('rl.n_folders', { n: folders.length }));
  if(ids.length) parts.push(QI18N.t('rl.n_rules', { n: ids.length }));
  const ok = await openConfirm({ text: QI18N.t('rl.del_selected_confirm', { items: parts.join(QI18N.t('rl.and_join')) }), okText: QI18N.t('common.delete') });
  if(!ok) return;
  if(folders.length){
    const fset = new Set(folders);
    state.rules = (state.rules || []).filter(r => !fset.has(rwFolderOf(r)));
    state.rwFolders = state.rwFolders.filter(f => !fset.has(f));
    folders.forEach(f => state.rwOpen.delete(f));
  }
  if(ids.length){
    const idSet = new Set(ids);
    state.rules = (state.rules || []).filter(r => !idSet.has(r.id));
  }
  folders.forEach(f => state.rwSelF.delete(f));
  ids.forEach(i => state.rwSel.delete(i));
  renderRules(); await rwSaveConfig(); await syncRules();
  toast(QI18N.t('rl.deleted_items', { items: parts.join(QI18N.t('rl.and_join')) }));
}
// 文件夹排序（只在文件夹之间换位；规则顺序不受影响）
async function rwMoveFolder(f, dir){
  const arr = state.rwFolders || [];
  const i = arr.indexOf(f), j = i + dir;
  if(i < 0 || j < 0 || j >= arr.length) return;
  const t = arr[i]; arr[i] = arr[j]; arr[j] = t;
  renderRules(); await rwSaveConfig();
}

async function rwMoveToFolder(idsOrId, folder){
  const raw = Array.isArray(idsOrId) ? idsOrId : (idsOrId ? [idsOrId] : []);
  const seen = new Set();
  const targets = [];
  raw.forEach(id => {
    if(!id || seen.has(id)) return;
    seen.add(id);
    const r = rwFind(id);
    if(r) targets.push(r);
  });
  if(!targets.length) return;
  const dest = folder || '';
  const destName = dest ? ('「' + dest + '」') : QI18N.t('rl.root_dir');
  const toMove = targets.filter(r => rwFolderOf(r) !== dest);
  const skipped = targets.length - toMove.length;
  if(!toMove.length){
    toast(targets.length > 1 ? QI18N.t('rl.already_in_dest_multi', { dest: destName }) : QI18N.t('rl.already_in_dest_one', { dest: destName }));
    return;
  }
  toMove.forEach(r => { r.folder = dest; });
  if(dest) state.rwOpen.add(dest);
  renderRules();
  await syncRules();
  if(targets.length === 1){
    toast(dest ? QI18N.t('rl.moved_to', { dest: destName }) : QI18N.t('rl.moved_root'));
  } else {
    toast(QI18N.t('rl.moved_n', { n: toMove.length, dest: destName, skip: skipped ? QI18N.t('rl.moved_skip', { n: skipped }) : '' }));
  }
}

async function rwSetFolderEnabled(folder, on){
  const targets = (state.rules || []).filter(r => rwFolderOf(r) === folder);
  if(!targets.length){ toast(QI18N.t('rl.folder_no_rules')); return; }
  targets.forEach(r => { r.enabled = on; });
  renderRules(); await syncRules();
  toast(QI18N.t('rl.toggle_folder_rules', { act: on ? QI18N.t('rl.enable') : QI18N.t('rl.stop'), folder: folder, n: targets.length }));
}

// ---------- 重写右键菜单（行级 + 顶栏快捷菜单共用容器 #rwMenu） ----------

// 仅统计当前可见的已选项，避免搜索筛选隐藏掉的条目被批量误操作。
function rwSelCtx(){
  const vis = new Set(rwVisibleIds());
  const folderSet = new Set(state.rwFolders || []);
  const folders = state.rwSelF ? Array.from(state.rwSelF).filter(f => folderSet.has(f)) : [];
  const ids = state.rwSel ? Array.from(state.rwSel).filter(id => vis.has(id)) : [];
  if(folders.length && ids.length) return { kind:'mixed', folders, ids };
  if(folders.length) return { kind:'folder', folders, ids: [] };
  if(ids.length) return { kind:'rule', folders: [], ids };
  return { kind:'bg', folders: [], ids: [] };
}
function rwCtxRuleTargets(ctx){
  const out = [];
  const seen = new Set();
  const push = (r) => { if(r && r.id && !seen.has(r.id)){ seen.add(r.id); out.push(r); } };
  (ctx.ids || []).forEach(id => push(rwFind(id)));
  const fset = new Set(ctx.folders || []);
  if(fset.size){
    (state.rules || []).forEach(r => { if(fset.has(rwFolderOf(r))) push(r); });
  }
  return out;
}
function rwRuleMoveBounds(id){
  const i = (state.rules || []).findIndex(r => r && r.id === id);
  if(i < 0) return { canUp: false, canDown: false };
  const f = rwFolderOf(state.rules[i]);
  let canUp = false, canDown = false;
  for(let k = i - 1; k >= 0; k--){ if(rwFolderOf(state.rules[k]) === f){ canUp = true; break; } }
  for(let k = i + 1; k < state.rules.length; k++){ if(rwFolderOf(state.rules[k]) === f){ canDown = true; break; } }
  return { canUp, canDown };
}
function rwMenuSpec(){
  const c = (state.rwMenuBg === true) ? { kind:'bg', folders: [], ids: [] } : rwSelCtx();
  const isBg = c.kind === 'bg', isRule = c.kind === 'rule', isFolder = c.kind === 'folder';
  const multi = (isRule && c.ids.length > 1) || (isFolder && c.folders.length > 1);
  const targets = rwCtxRuleTargets(c);
  const hasTargets = targets.length > 0;
  const allOn = hasTargets && targets.every(r => r.enabled !== false);
  const toggleWhy = isFolder ? QI18N.t('rl.sel_folder_no_rules') : QI18N.t('rl.sel_no_rules');
  const I = (act, label, sc, opt) => Object.assign({ label:label, sc:sc || '', attr:{'data-m':act}, always:true }, opt || {});
  const toggle = allOn
    ? I('disable', QI18N.t('rl.stop'), 'Space', { disabled: !hasTargets, why: toggleWhy })
    : I('enable',  QI18N.t('rl.enable'), 'Space', { disabled: !hasTargets, why: toggleWhy });
  if(isBg){
    return [
      I('new', QI18N.t('rl.new_rule'), 'Ctrl+N'),
      I('newfolder', QI18N.t('rl.new_folder'), 'Ctrl+Shift+N'),
      { sep:true },
      I('import', QI18N.t('rl.import'), 'Ctrl+I'),
      I('export', QI18N.t('fx.export'), 'Ctrl+Shift+E'),
    ];
  }
  if(isRule){
    const bounds = multi ? { canUp: false, canDown: false } : rwRuleMoveBounds(c.ids[0]);
    return [
      I('edit', QI18N.t('fx.edit'), 'Ctrl+E', { disabled: multi, why: QI18N.t('rl.no_multi_edit') }),
      I('rename', QI18N.t('wp.rename'), 'Ctrl+R', { disabled: multi, why: QI18N.t('rl.no_multi_rename') }),
      I('dup', QI18N.t('rl.dup_rule'), 'Ctrl+D', { disabled: multi, why: QI18N.t('rl.no_multi_dup') }),
      { sep:true },
      toggle,
      { sep:true },
      I('move', QI18N.t('rl.move_to'), 'Ctrl+M', { sub:true }),
      I('newfolder', QI18N.t('rl.new_folder'), 'Ctrl+Shift+N'),
      I('up', QI18N.t('rl.move_up'), 'Ctrl+↑', { disabled: multi || !bounds.canUp, why: multi ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.already_first') }),
      I('down', QI18N.t('rl.move_down'), 'Ctrl+↓', { disabled: multi || !bounds.canDown, why: multi ? QI18N.t('rl.no_multi_down') : QI18N.t('rl.already_last') }),
      { sep:true },
      I('selectall', QI18N.t('rl.select_all_menu'), 'Ctrl+A'),
      I('clearsel', QI18N.t('rl.clear_sel'), 'Esc'),
      { sep:true },
      I('del', QI18N.t('common.delete'), 'Delete'),
      I('import', QI18N.t('rl.import'), 'Ctrl+I'),
      I('export', QI18N.t('fx.export'), 'Ctrl+Shift+E'),
    ];
  }
  if(isFolder){
    const f = c.folders[0] || '';
    const open = state.rwOpen.has(f);
    const fi = state.rwFolders.indexOf(f);
    return [
      I('newrule', QI18N.t('rl.new_rule'), 'Ctrl+N', { disabled: multi, why: QI18N.t('rl.no_multi_new_rule') }),
      { sep:true },
      toggle,
      I('renamefolder', QI18N.t('wp.rename'), 'Ctrl+R', { disabled: multi || open, why: multi ? QI18N.t('rl.no_multi_rename') : QI18N.t('rl.no_rename_open_folder') }),
      { sep:true },
      I('fup', QI18N.t('rl.move_up'), 'Ctrl+↑', { disabled: multi || fi <= 0, why: multi ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.already_first_folder') }),
      I('fdown', QI18N.t('rl.move_down'), 'Ctrl+↓', { disabled: multi || fi >= state.rwFolders.length - 1, why: multi ? QI18N.t('rl.no_multi_down') : QI18N.t('rl.already_last_folder') }),
      { sep:true },
      I('selectall', QI18N.t('rl.select_all_menu'), 'Ctrl+A'),
      I('clearsel', QI18N.t('rl.clear_sel'), 'Esc'),
      { sep:true },
      I('del', QI18N.t('common.delete'), 'Delete'),
      I('import', QI18N.t('rl.import'), 'Ctrl+I'),
      I('export', QI18N.t('fx.export'), 'Ctrl+Shift+E'),
    ];
  }
  return [
    I('newrule', QI18N.t('rl.new_rule'), 'Ctrl+N', { disabled: true, why: QI18N.t('rl.no_mixed_new_rule') }),
    { sep:true },
    toggle,
    I('renamefolder', QI18N.t('wp.rename'), 'Ctrl+R', { disabled: true, why: QI18N.t('rl.no_mixed_rename') }),
    { sep:true },
    I('move', QI18N.t('rl.move_to'), 'Ctrl+M', { sub:true, disabled: true, why: QI18N.t('rl.no_mixed_move') }),
    I('fup', QI18N.t('rl.move_up'), 'Ctrl+↑', { disabled: true, why: QI18N.t('rl.no_mixed_up') }),
    I('fdown', QI18N.t('rl.move_down'), 'Ctrl+↓', { disabled: true, why: QI18N.t('rl.no_mixed_down') }),
    { sep:true },
    I('selectall', QI18N.t('rl.select_all_menu'), 'Ctrl+A'),
    I('clearsel', QI18N.t('rl.clear_sel'), 'Esc'),
    { sep:true },
    I('del', QI18N.t('common.delete'), 'Delete'),
    I('import', QI18N.t('rl.import'), 'Ctrl+I'),
    I('export', QI18N.t('fx.export'), 'Ctrl+Shift+E'),
  ];
}
function rwMenuHTML(){
  return menuRender(rwMenuSpec(), {}, { cls:'mi', noTick:true, scClass:'sc', disClass:'dis' }).html;
}

function rwMenuOpen(x, y){
  const m = $('#rwMenu');
  if(!m) return;
  rwEnsureState();
  m.innerHTML = rwMenuHTML();
  m.classList.remove('rwctx');
  m.classList.add('show');
  hideRwMenuSub();
  ctxPlace(m, x, y, 6);
}

function rwMenuClose(){
  const m = $('#rwMenu'); if(m) m.classList.remove('show');
  hideRwMenuSub();
}

function hideRwMenuSub(){
  const m = document.getElementById('rwMenu');
  if(m) m.querySelectorAll('.mi.sub-open').forEach(el => el.classList.remove('sub-open'));
  const old = document.getElementById('rwMenuSub');
  if(old){ if(window.QMOTION) QMOTION.leaveAndRemove(old, 'menu'); else old.remove(); }
}

function rwMoveMenu(anchorEl){
  const m = $('#rwMenu'); if(!m) return;
  hideRwMenuSub();
  const ctx = rwSelCtx();
  const ids = (ctx.kind === 'rule' && ctx.ids.length) ? ctx.ids : (state.rwMenuId ? [state.rwMenuId] : []);
  const rules = ids.map(id => rwFind(id)).filter(Boolean);
  const isMulti = rules.length > 1;
  const inDest = (dest) => rules.length > 0 && rules.every(r => rwFolderOf(r) === dest);
  const sub = document.createElement('div');
  sub.className = 'bpmenu show';
  sub.id = 'rwMenuSub';
  const items = [
    { label:QI18N.t('rl.root_dir'), attr:{'data-mv':''}, always:true, disabled:inDest(''),
      why: isMulti ? QI18N.t('rl.already_in_dest_multi', { dest: QI18N.t('rl.root_dir') }) : QI18N.t('rl.already_in_dest_one', { dest: QI18N.t('rl.root_dir') }) }
  ];
  if(state.rwFolders.length){
    state.rwFolders.forEach(f => {
      items.push({ label:f, attr:{'data-mv':f}, always:true, disabled:inDest(f),
        why: isMulti ? QI18N.t('rl.already_in_dest_multi', { dest: '「' + f + '」' }) : QI18N.t('rl.already_in_dest_one', { dest: '「' + f + '」' }) });
    });
  } else {
    items.push({ label:QI18N.t('rl.no_folders_yet'), always:true, disabled:true, why:QI18N.t('rl.create_folder_first') });
  }
  sub.innerHTML = menuRender(items, {}, { cls:'mi', noTick:true, scClass:'sc', disClass:'dis' }).html;
  document.body.appendChild(sub);
  ctxSubPlace(sub, anchorEl || m.querySelector('.mi[data-m="move"]') || m, -2);
}

async function rwMenuAction(act){
  const ctx = rwSelCtx();
  const id = (ctx.kind === 'rule' && ctx.ids.length === 1) ? ctx.ids[0] : (state.rwMenuId || '');
  const one = (ctx.kind === 'rule' && ctx.ids.length === 1) ? rwFind(ctx.ids[0]) : (ctx.kind === 'bg' && id ? rwFind(id) : null);
  const ids = ctx.ids.slice();
  switch(act){
    case 'edit':
      if(ctx.kind !== 'rule' || ctx.ids.length !== 1){
        if(ctx.kind === 'rule' && ctx.ids.length > 1) toast(QI18N.t('rl.no_multi_edit'));
        else if(ctx.kind === 'mixed' || ctx.kind === 'folder') toast(QI18N.t('rl.select_single_rule'));
        break;
      }
      if(one){ if(!openRewriteRuleWindow(one.id, one.name || '')) loadRuleToEditor(one.id); }
      break;
    case 'rename':
      if(ctx.kind === 'folder'){
        if(ctx.folders.length !== 1){ toast(QI18N.t('rl.no_multi_rename')); break; }
        if(state.rwOpen.has(ctx.folders[0])){ toast(QI18N.t('rl.no_rename_open_folder')); break; }
        rwRenameFolder(ctx.folders[0]);
        break;
      }
      if(ctx.kind === 'mixed'){ toast(QI18N.t('rl.no_mixed_rename')); break; }
      if(ctx.kind === 'rule' && ctx.ids.length > 1){ toast(QI18N.t('rl.no_multi_rename')); break; }
      if(one) bpPrompt(QI18N.t('rl.rename_rule'), one.name || '', async (v) => {
        one.name = v; renderRules(); await syncRules();
      });
      break;
    case 'dup':
      if(ctx.kind === 'rule' && ctx.ids.length > 1){ toast(QI18N.t('rl.no_multi_dup')); break; }
      if(ctx.kind === 'folder' || ctx.kind === 'mixed'){ toast(QI18N.t('rl.select_single_rule')); break; }
      if(one){
        const cp = JSON.parse(JSON.stringify(one));
        cp.id = 'r' + Date.now() + Math.floor(Math.random() * 1000);
        cp.name = (one.name || QI18N.t('rl.rule_word')) + QI18N.t('rl.copy_suffix');
        state.rules.push(cp); renderRules(); syncRules();
        toast(QI18N.t('rl.duplicated'));
      }
      break;
    case 'enable':
    case 'disable': {
      const want = act === 'enable';
      const targets = rwCtxRuleTargets(ctx);
      if(!targets.length){
        toast(ctx.kind === 'folder' ? QI18N.t('rl.sel_folder_no_rules') : QI18N.t('rl.sel_no_rules'));
        break;
      }
      const prev = targets.map(r => [r, r.enabled !== false]);
      targets.forEach(r => { r.enabled = want; });
      renderRules();
      const ok = await syncRules();
      if(!ok){ prev.forEach(p => { p[0].enabled = p[1]; }); renderRules(); break; }
      toast(want ? QI18N.t('rl.enabled_n', { n: targets.length }) : QI18N.t('rl.disabled_n', { n: targets.length }));
      break;
    }
    case 'move': {
      if(ctx.kind === 'mixed'){ toast(QI18N.t('rl.no_mixed_move')); break; }
      if(ctx.kind === 'folder'){ toast(QI18N.t('rl.no_move_folder')); break; }
      if(ctx.kind !== 'rule' || !ctx.ids.length) break;
      const _m = $('#rwMenu');
      if(_m && !_m.classList.contains('show')){
        const _row = document.querySelector('#ruleRows tr[data-id="' + ctx.ids[0] + '"]');
        const _r = _row ? _row.getBoundingClientRect() : null;
        rwMenuOpen(_r ? Math.round(_r.left + 20) : 300, _r ? Math.round(_r.top + 10) : 300);
      }
      const _mi = _m && _m.querySelector('.mi[data-m="move"]');
      if(_mi && window.SUBHOVER && SUBHOVER.press) SUBHOVER.press(_mi);
      else rwMoveMenu(_mi);
      break;
    }
    case 'newfolder': rwAddFolder(); break;
    case 'newrule':
      if(ctx.kind === 'mixed'){ toast(QI18N.t('rl.no_mixed_new_rule')); break; }
      if(ctx.kind === 'folder' && ctx.folders.length > 1){ toast(QI18N.t('rl.no_multi_new_rule')); break; }
      state.rwNewFolder = (ctx.folders || [])[0] || '';
      if(!openRewriteRuleWindow('', '')){ if(typeof openTypePicker === 'function') openTypePicker(); }
      break;
    case 'renamefolder':
      if(ctx.kind === 'mixed'){ toast(QI18N.t('rl.no_mixed_rename')); break; }
      if(ctx.folders.length !== 1){ toast(QI18N.t('rl.no_multi_rename')); break; }
      if(state.rwOpen.has(ctx.folders[0])){ toast(QI18N.t('rl.no_rename_open_folder')); break; }
      rwRenameFolder(ctx.folders[0]);
      break;
    case 'fup':
    case 'fdown':
      if(ctx.kind === 'mixed'){ toast(act === 'fup' ? QI18N.t('rl.no_mixed_up') : QI18N.t('rl.no_mixed_down')); break; }
      if(ctx.folders.length !== 1){ toast(act === 'fup' ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.no_multi_down')); break; }
      await rwMoveFolder(ctx.folders[0], act === 'fup' ? -1 : 1);
      break;
    case 'up':
    case 'down': {
      const dir = act === 'up' ? -1 : 1;
      if(ctx.kind === 'mixed'){ toast(dir < 0 ? QI18N.t('rl.no_mixed_up') : QI18N.t('rl.no_mixed_down')); break; }
      if(ctx.kind === 'folder'){
        if(ctx.folders.length !== 1){ toast(dir < 0 ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.no_multi_down')); break; }
        await rwMoveFolder(ctx.folders[0], dir);
        break;
      }
      if(ctx.kind === 'rule'){
        if(ctx.ids.length !== 1){ toast(dir < 0 ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.no_multi_down')); break; }
        await rwMoveOne(ctx.ids[0], dir);
      }
      break;
    }
    case 'del': {
      if(ctx.kind === 'folder' && ctx.folders.length === 1){ await rwDeleteFolder(ctx.folders[0]); break; }
      if(ctx.kind === 'folder' || ctx.kind === 'mixed'){ await rwDeleteSel(ctx); break; }
      if(ids.length){
        const _delIds = ids.slice();
        const _delTxt = _delIds.length === 1
          ? QI18N.t('rl.del_one_confirm', { name: ((rwFind(_delIds[0]) || {}).name) || QI18N.t('rl.unnamed') })
          : QI18N.t('rl.del_n_confirm', { n: _delIds.length });
        const _okDel = await openConfirm({ text: _delTxt, okText: QI18N.t('common.delete') });
        if(!_okDel) break;
        state.rules = state.rules.filter(r => _delIds.indexOf(r.id) < 0);
        _delIds.forEach(x => state.rwSel.delete(x));
        renderRules(); syncRules(); toast(QI18N.t('rl.deleted_n_rules', { n: _delIds.length }));
      }
      break;
    }
    case 'selectall': state.rwSel = new Set(rwVisibleIds()); state.rwSelF = new Set(state.rwFolders); renderRules(); break;
    case 'clearsel':  state.rwSel.clear(); state.rwSelF.clear(); renderRules(); break;
    case 'import':    rwImport(); break;
    case 'export':    rwExport(); break;
    case 'new':       if(!openRewriteRuleWindow('', '')){ if(typeof openTypePicker === 'function') openTypePicker(); } break;
  }
}


// ---------- 规则列表通用：.config 导入导出 ----------
// 用户定板：四张列表的导入/导出**一律 .config**，且不兼容旧的 .json。
function qingConfigDownload(name, obj){
  // ：改走统一「另存为」（桌面壳弹系统框；浏览器回退下载）
  const blob = new Blob([JSON.stringify(obj, null, 2)], { type:'application/json' });
  qingDownload(name, blob);
}
// 重名后缀：**全角括号**，首次重复从（1）开始
function qingUniqName(base, exists){
  base = String(base == null ? '' : base);
  if(!exists(base)) return base;
  for(let i = 1; i < 10000; i++){
    const cand = base + '（' + i + '）';
    if(!exists(cand)) return cand;
  }
  return base + '（' + Date.now() + '）';
}
function qingPickConfig(cb){
  const inp = document.createElement('input');
  inp.type = 'file';
  inp.accept = '.config';
  inp.onchange = () => {
    const f = inp.files && inp.files[0];
    if(!f) return;
    const fr = new FileReader();
    fr.onload = () => cb(String(fr.result || ''), f.name || '');
    fr.readAsText(f);
  };
  inp.click();
}

// ---------- 重写：导入 / 导出 ----------

// （批二）：导出范围 —— 有选中（规则 / 文件夹）就只导出选中的那部分，
// 文件夹导出会带上组内全部规则；没选中则整表导出。文件名一律 .config。
function rwExport(){
  rwEnsureState();
  const ctx = rwSelCtx();
  const fset = new Set(ctx.folders || []);
  const idSet = new Set(ctx.ids || []);
  const scoped = (ctx.kind === 'rule' || ctx.kind === 'folder' || ctx.kind === 'mixed');
  const items = scoped
    ? state.rules.filter(r => idSet.has(r.id) || fset.has(rwFolderOf(r)))
    : state.rules;
  const usedFolders = new Set(fset);
  if(scoped){ items.forEach(r => { const f = rwFolderOf(r); if(f) usedFolders.add(f); }); }
  const folders = scoped ? state.rwFolders.filter(f => usedFolders.has(f)) : state.rwFolders;
  const data = {
    _type: 'qing-rewrite',
    _version: 2,
    enabled: !!state.rwEnabled,
    folders,
    items,
  };
  const nm = (scoped && ctx.folders && ctx.folders.length === 1 && !(ctx.ids || []).length)
    ? (String(ctx.folders[0]).replace(/[\\/:*?"<>|]/g, '_') + '.config')
    : 'qing-rewrite.config';
  qingConfigDownload(nm, data);
  toast(QI18N.t('rw.exported_n', { n: data.items.length }));
}

// （批二）：导入 = **全局导入**（文件夹与规则直接进列表，不落指定文件夹）；
// 重名一律加全角序号（文件夹与规则同一套，首次从（1）开始）。
function rwImport(){
  rwEnsureState();
  qingPickConfig((text) => {
    let d = null;
    try{ d = JSON.parse(text); }catch(e){ toast(QI18N.t('rl.invalid_json_file')); return; }
    const items = Array.isArray(d) ? d : (d && Array.isArray(d.items) ? d.items : null);
    if(!items){ toast(QI18N.t('rw.no_rules_in_file')); return; }
    const srcFolders = (d && Array.isArray(d.folders)) ? d.folders.filter(x => typeof x === 'string') : [];
    const fmap = {};
    srcFolders.forEach(f => {
      const nm = qingUniqName(f, x => state.rwFolders.indexOf(x) >= 0);
      fmap[f] = nm;
      state.rwFolders.push(nm);
      state.rwOpen.add(nm);
    });
    let n = 0;
    items.forEach(it => {
      if(!it || typeof it !== 'object') return;
      const cp = JSON.parse(JSON.stringify(it));
      if(!cp.id || state.rules.some(r => r.id === cp.id)) cp.id = 'r' + Date.now() + Math.floor(Math.random() * 10000);
      cp.enabled = cp.enabled !== false;
      const fo = String(cp.folder || '');
      cp.folder = fo ? (fmap[fo] !== undefined ? fmap[fo] : fo) : '';
      if(cp.folder && state.rwFolders.indexOf(cp.folder) < 0) state.rwFolders.push(cp.folder);
      const base = String(cp.name || '').trim();
      if(base) cp.name = qingUniqName(base, x => state.rules.some(r => String(r.name || '') === x));
      state.rules.push(cp); n++;
    });
    renderRules(); syncRules(); rwSaveConfig();
    toast(QI18N.t('rl.imported_n_rules', { n: n }));
  });
}

// 见 SPEC/ref §14
//
// 与列表行菜单共用 #rwMenu 容器与 .bpmenu 样式。
// 结构：启用/禁用（总开关）｜ 各文件夹（二级：启用/禁用该组）｜ 添加规则 / 管理规则

function rwCtxHTML(){
  rwEnsureState();
  const item = (act, label, sc, dis) => {
    const scText = sc ? (window.QPLAT ? QPLAT.formatShortcut(sc) : sc) : '';
    return '<div class="mi ' + (dis ? 'dis' : '') + '" data-c="' + act + '"><span>' + label + '</span><span class="sc">' + scText + '</span></div>';
  };

  // 勾选槽：✓ = 该条规则**已启用**（与文件夹子菜单、列表里的语义一致）。
  // 槽位是 CSS 里固定留出来的（.bpmenu.rwctx .mi 的 padding-left），
  // 所以「勾上 / 取消」只会多一个 ✓ 字符，**文字位置不动**。
  const chk = (on) => '<span class="ctxchk">' + (on ? '✓' : '') + '</span>';

  // 需求1：总开关关闭时，只把「对单条规则做动作」的项置灰 ——
  // 文件夹项、根目录单条规则置灰不可点；总开关自己那条必须能点（要能切回「开」）。
  // **「添加规则 / 管理规则」不置灰**（用户明确要求）：禁用期间照样能进管理页维护规则，
  // 那边的列表走「视觉置灰但仍可勾选」（见 renderRules 的 rwoff），勾了也因总开关而不生效。
  const locked = !state.rwEnabled;
  const lockedWhy = locked ? ' data-why="' + esc(QI18N.t('rw.master_off')) + '"' : '';

  const rwSc = (k, fb) => (window.QSC && typeof QSC.getText === 'function') ? QSC.getText('rule.rewrite.' + k) : fb;
  let h = item('toggle', state.rwEnabled ? QI18N.t('rl.disable') : QI18N.t('rl.enable'), rwSc('toggle', 'Ctrl+Shift+K'));
  h += '<div class="sep"></div>';

  // 按**重写列表的显示顺序**列出：先各文件夹（带 › 子菜单），再根目录下的单条重写（无子菜单）。
  // 文件夹本身不带 ✓（它的勾选状态看子菜单里每条的 ✓）；根目录的单条重写带 ✓。
  let n = 0;
  state.rwFolders.forEach(f => {
    n++;
    // 文件夹项整体置灰（locked 时）：其子菜单里有大量动作，置灰整体比逐项 dis 更清晰
    h += '<div class="mi' + (locked ? ' dis' : '') + '" data-gsub="' + esc(f) + '"' + lockedWhy + '><span>' + esc(QI18N.t('rl.rule_word')) + n + ': ' + esc(f) + '</span><span class="chev">' + (locked ? '' : '›') + '</span></div>';
  });
  (state.rules || []).filter(r => rwFolderOf(r) === '').forEach(r => {
    n++;
    h += '<div class="mi' + (locked ? ' dis' : '') + '" data-rtoggle="' + esc(r.id) + '"' + lockedWhy + '>' + chk(r.enabled !== false) +
         '<span>' + esc(QI18N.t('rl.rule_word')) + n + ': ' + esc(r.name || QI18N.t('rl.unnamed')) + '</span><span class="sc"></span></div>';
  });
  if(!n) h += '<div class="mi dis"><span>' + esc(QI18N.t('rl.no_rules_paren')) + '</span><span class="sc"></span></div>';

  h += '<div class="sep"></div>';
  // 这两项在禁用态也保持可点：禁用期间照样进管理页维护规则
  h += item('new', QI18N.t('rl.add_rule'), rwSc('add', 'Shift+Alt+K'));
  h += item('manage', QI18N.t('rl.manage_rules'), rwSc('manage', 'Alt+K'));
  return h;
}

// 打开顶栏「重写」的快捷菜单（右键触发）。
// 注意：子菜单的展开由 document 上的 mouseover 委托负责（见下方 bindRwMenu 区），
// 这里只负责把主菜单渲染出来并贴边收拢。
function rwCtxOpen(x, y){
  const m = $('#rwMenu');
  if(!m) return;
  rwEnsureState();
  state.rwMenuId = '';
  m.innerHTML = rwCtxHTML();
  m.classList.add('rwctx');      // 顶栏菜单：左侧留勾选槽（✓ 在留白里，不挤动文字）
  m.classList.add('show');
  hideRwMenuSub();
  // ：定位统一走 ctxPlace（真实尺寸 + 下方放不下向上翻）
  ctxPlace(m, x, y, 6);
}

let _rwRulesSaving = false;
let _rwRulesDirty = false;
let _rwRulesSeq = 0;
let _rwRulesConfirmed = null;

function rwCaptureRuleEnabledMap(){
  const map = new Map();
  (state.rules || []).forEach(r => { if(r && r.id) map.set(r.id, r.enabled !== false); });
  return map;
}

function rwRestoreRuleEnabledMap(map){
  if(!map) return;
  (state.rules || []).forEach(r => {
    if(r && r.id && map.has(r.id)) r.enabled = map.get(r.id);
  });
}

// 串行合并写回单条规则启停，避免快速连点并发 PUT /api/rules 乱序覆盖。
async function rwFlushRulesToggle(){
  if(_rwRulesSaving){ _rwRulesDirty = true; return; }
  _rwRulesSaving = true;
  try{
    while(_rwRulesDirty){
      _rwRulesDirty = false;
      const sentSeq = _rwRulesSeq;
      const sentSnap = rwCaptureRuleEnabledMap();
      const ok = await syncRules();
      if(ok){
        _rwRulesConfirmed = sentSnap;
      }else if(!_rwRulesDirty && _rwRulesSeq === sentSeq){
        rwRestoreRuleEnabledMap(_rwRulesConfirmed);
        rwSyncAllUI();
        toast(QI18N.t('rl.rule_toggle_unsaved'));
      }
    }
  }finally{
    _rwRulesSaving = false;
  }
}

// 开关单条规则的启用状态（供右键菜单里的规则项与列表勾选框调用）
function rwToggleRule(id){
  const r = rwFind(id);
  if(!r) return Promise.resolve();
  if(!_rwRulesSaving) _rwRulesConfirmed = rwCaptureRuleEnabledMap();
  const want = !(r.enabled !== false);
  r.enabled = want;
  _rwRulesSeq++;
  _rwRulesDirty = true;
  rwSyncAllUI();
  toast(want ? QI18N.t('rl.rule_enabled_name', { name: r.name || QI18N.t('rl.unnamed') }) : QI18N.t('rl.rule_disabled_name', { name: r.name || QI18N.t('rl.unnamed') }));
  return rwFlushRulesToggle();
}

// 每行一条规则名，已启用的前面带 ✓；点一下即开/关该条规则。
// 悬停文件夹项就会展开它（见 rwCtxOpen 里的 mouseover 委托）。
function rwFolderSubMenu(folder, anchorEl){
  const m = $('#rwMenu'); if(!m) return;
  hideRwMenuSub();
  const list = (state.rules || []).filter(r => rwFolderOf(r) === folder);
  const sub = document.createElement('div');
  sub.className = 'bpmenu show rwsubmenu';
  sub.id = 'rwMenuSub';
  // 需求1：总开关关闭时，主菜单的文件夹项已经 dis、不会触发 mouseover 展开子菜单；
  // 这里是兜底——万一展开时正好状态变了（菜单打开期间用户按了 Ctrl+Shift+K 关掉总开关），
  // 子菜单里的规则项也整体置灰，保持视觉/交互一致。
  const locked = !state.rwEnabled;
  if(!list.length){
    sub.innerHTML = '<div class="mi dis"><span>(' + esc(QI18N.t('rl.folder_no_rules')) + ')</span><span class="sc"></span></div>';
  }else{
    sub.innerHTML = list.map(r =>
      '<div class="mi' + (locked ? ' dis' : '') + '" data-rtoggle="' + esc(r.id) + '">' +
        '<span class="rwsub-chk">' + (r.enabled !== false ? '✓' : '') + '</span>' +
        '<span class="rwsub-name">' + esc(r.name || QI18N.t('rl.unnamed')) + '</span>' +
      '</div>'
    ).join('');
  }
  const mr = m.getBoundingClientRect();
  document.body.appendChild(sub);
  const sr = sub.getBoundingClientRect();
  const anchor = anchorEl || m.querySelector('.mi[data-gsub]') || m;
  if(anchor && anchor.classList && anchor.classList.contains('mi')) anchor.classList.add('sub-open');
  sub.setAttribute('data-folder', folder);
  ctxSubPlace(sub, anchor, -2);
}

function rwCtxAction(act){
  switch(act){
    case 'toggle': return rwToggleEnabled();
    case 'new':    if(!openRewriteRuleWindow('', '')){ if(typeof openTypePicker === 'function') openTypePicker(); } break;
    case 'manage': openRulesDrawer(); break;
  }
}

// 菜单点击的统一委托（行级菜单 + 顶栏菜单共用）。
// 必须挂在 document 上、而不是 #rwMenu 自身：本段脚本先于 HTML 执行，
// 那一刻 #rwMenu 还不存在，挂自身会静默失效（表现为「菜单弹得出来但点不动」）。
document.addEventListener('click', async (e) => {
  const mi = (e.target && e.target.closest) ? e.target.closest('#rwMenu .mi, #rwMenuSub .mi') : null;
  if(!mi || mi.classList.contains('dis')){ if(mi && mi.dataset.why) toast(mi.dataset.why); return; }
  // 单条规则（主菜单里的根目录规则 / 子菜单里的组内规则）：点一下原地开/关，不关闭菜单
  if(mi.hasAttribute('data-rtoggle')){
    rwToggleRule(mi.getAttribute('data-rtoggle'));
    return;
  }
  if(mi.hasAttribute('data-gsub')){
    // 点击父项 = 保持展开（展开/收起统一交给 SUBHOVER，不再原地 toggle）
    if(window.SUBHOVER && SUBHOVER.press) SUBHOVER.press(mi);
    return;
  }
  if(mi.hasAttribute('data-c')){
    const a = mi.getAttribute('data-c');
    if(a === 'toggle'){
      rwCtxAction(a);
      return;
    }
    rwMenuClose(); rwCtxAction(a); return;
  }
  if(mi.hasAttribute('data-mv')){
    const to = mi.getAttribute('data-mv') || '';
    const ctx = rwSelCtx();
    const ids = (ctx.kind === 'rule' && ctx.ids.length) ? ctx.ids : (state.rwMenuId ? [state.rwMenuId] : []);
    rwMenuClose();
    rwMoveToFolder(ids, to);
    return;
  }
  if(mi.hasAttribute('data-m')){
    const a = mi.getAttribute('data-m');
    // 修 D：先量被点项的位置、且**不关主菜单**再展开「移动到」子菜单 ——
    // 原来是先 rwMenuClose 再算位置，#rwMenu 已隐藏 ⇒ rect 全 0，子菜单被摆到左上角。
    if(a === 'move'){ if(window.SUBHOVER && SUBHOVER.press) SUBHOVER.press(mi); return; }
    rwMenuClose(); rwMenuAction(a); return;
  }
});

// ：文件夹子菜单改为点击驱动（上面 click 委托里的 data-gsub 分支），
// 原「hover 自动开 + 移开自动收」的 document mouseover 委托已删除。
document.addEventListener('contextmenu', (e) => {
  const m = $('#rwMenu');
  if(m && m.contains(e.target)) e.preventDefault();
});

// ---------- 与 Go 内核同步规则 ----------
// 注意：PUT /api/rules 是**整包替换**语义 —— 内核会用它直接覆盖内存与 rules.json。
// 所以只有「已经从内核成功读到过规则」的窗口才允许写回。
//
// 为什么必须加这道闸：
// GET /api/rules 曾经返回的是匹配用的活跃子集（总开关关 → 空数组；有停用规则 → 只返回启用的），
// 前端把它当全部规则灌进 state.rules，任何一次编辑再整包 PUT 回去，
// 磁盘上被过滤掉的那些规则就被**永久删除**了。
// 接口本身已修（proxy.Rules 改为返回全部规则），这道闸是第二重保险：
// 万一某个窗口的规则还没载入成功（coreOnline 已 true 但 state.rules 仍是空数组），
// 也绝不拿空数组去覆盖磁盘。
async function syncRules(){
  if(!state.coreOnline){ toast(QI18N.t('rl.save_not_ready')); return false; }
  if(!state.rulesLoaded){
    // 规则尚未从内核成功载入 → 拒绝写回；
    // 但**必须让调用方知道没保存**：否则界面显示「已改」而内核没动。
    toast(QI18N.t('rl.save_not_loaded'));
    if(typeof console !== 'undefined') console.warn('syncRules: rules not loaded yet, skipping save');
    return false;
  }
  try{
    const r = await fetch(CORE + '/api/rules', {
      method:'PUT', headers:{'Content-Type':'application/json'},
      body: JSON.stringify(state.rules)
    });
    if(!r.ok){ toast(QI18N.t('rl.save_fail_http', { status: r.status })); return false; }
    if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
    return true;
  }catch(e){ toast(QI18N.t('rl.save_fail_msg', { msg: (e && e.message ? e.message : e) })); return false; }
}
