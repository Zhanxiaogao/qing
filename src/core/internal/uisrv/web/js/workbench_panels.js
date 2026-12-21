// ---------- 工作台右键菜单 ----------
// 分组级（仅 收藏/书签）：新建文件夹 + 折叠/展开（文案随当前展开状态变）
// 文件夹级：新建书签 / 重命名 / 全选·全不选 / 清空 / 删除
// · 内置夹（我的收藏 / 我的书签）→ 重命名、删除置灰
// · 夹内为空 → 全选、全不选、清空置灰
function workFolderMenuItems(kind, fo){
  const has = !!(fo && fo.items && fo.items.length);
  const builtin = !!(fo && fo.builtin);
  const items = [];
  if(kind === 'bm') items.push({ label:QI18N.t('fx.add_bookmark'), act:'addbm' });
  items.push({ label:QI18N.t('wp.rename'), act:'rename', disabled: builtin, why: builtin ? QI18N.t('wp.builtin_no_rename') : '' });
  if(kind === 'bm'){
    items.push({ sep:true });
    items.push({ label:QI18N.t('fx.select_all'), act:'selall', disabled: !has, why: !has ? QI18N.t('wp.folder_empty') : '' });
    items.push({ label:QI18N.t('wp.select_none'), act:'selnone', disabled: !has, why: !has ? QI18N.t('wp.folder_empty') : '' });
  }
  items.push({ sep:true });
  items.push({ label:QI18N.t('jank.clear_btn'), act:'clear', disabled: !has, why: !has ? QI18N.t('wp.folder_empty') : '' });
  items.push({ label:QI18N.t('common.delete'), act:'del', disabled: builtin, why: builtin ? QI18N.t('wp.builtin_no_del') : '' });
  return items;
}
// （批二）：设备 / 应用程序 / 域名 条目的右键菜单。
// 「不可用项直接隐藏」（用户定板）：未知应用不提供复制名称/目录/包名；桌面应用没有包名、安卓应用没有目录。
// 结构 分组不提供菜单（用户没要求）。
function workFacetMenuItems(key, value, pkg){
  const g = WORK_GROUP_BY[key];
  if(!g || g.kind !== 'facet' || key === '结构') return null; // i18n-ignore: internal group key
  const items = [];
  const gwOk = (typeof openGatewayWindow === 'function');
  items.push({ label: workIsPinned(key, value) ? QI18N.t('wp.unpin') : QI18N.t('wp.pin'), act:'pin' });
  if(key === '设备') items.push({ label:QI18N.t('wp.set_alias'), act:'alias' }); // i18n-ignore: internal group key
  if(key === '应用程序'){ // i18n-ignore: internal group key
    const unknown = !value || value === '未知应用' || value === QI18N.t('fc.unknown_app'); // i18n-ignore: legacy sentinel
    if(!unknown){
      items.push({ label:QI18N.t('wp.copy_name'), act:'copyname' });
      if(pkg) items.push({ label:QI18N.t('wp.copy_pkg'), act:'copypkg' });
      else items.push({ label:QI18N.t('wp.copy_dir'), act:'copydir' });
      items.push({ sep:true });
      items.push({ label:QI18N.t('wp.new_gateway'), act:'newgw', disabled: !gwOk, why: !gwOk ? QI18N.t('fx.no_gw_win') : '' });
    }
  }
  if(key === '域名'){ // i18n-ignore: internal group key
    items.push({ label:QI18N.t('common.copy'), act:'copy' });
    if(String(value || '').trim()){
      items.push({ sep:true });
      items.push({ label:QI18N.t('wp.new_gateway'), act:'newgw', disabled: !gwOk, why: !gwOk ? QI18N.t('fx.no_gw_win') : '' });
    }
  }
  // 「我的收藏」是虚拟批次：删除语义不同（只从收藏移除），这里不出删除项。
  if(!(isBatchTab() && isFavTabId(String(state.listTab).slice(6)))){
    items.push({ sep:true });
    items.push({ label:QI18N.t('common.delete'), act:'fdel' });
    items.push({ label:QI18N.t('wp.delete_others'), act:'fdelother' });
  }
  return items;
}
function workGroupMenuItems(key){
  const g = WORK_GROUP_BY[key];
  if(!g || g.kind === 'facet') return null;   // 设备/应用程序/域名/结构 不出右键菜单
  return [
    { label:QI18N.t('wp.new_folder'), act:'newfolder' },
    { sep:true },
    { label: workTree.open[key] ? QI18N.t('wp.fold') : QI18N.t('fa.expand'), act:'toggle' },
  ];
}
function workBmLeafMenuItems(folderId, idx){
  const fo = findWorkFolder('bm', folderId);
  const it = (fo && fo.items) ? fo.items[idx] : null;
  if(!it) return null;
  const gwOk = (typeof openGatewayWindow === 'function');
  return [
    { label:QI18N.t('wp.modify'), act:'editbm' },
    { label:QI18N.t('wp.copy_domain'), act:'copybm' },
    { label:QI18N.t('wp.new_gateway'), act:'newgwbm', disabled: !gwOk, why: !gwOk ? QI18N.t('fx.no_gw_win') : '' },
    { sep:true },
    { label:QI18N.t('common.delete'), act:'delbm' },
  ];
}
function hideWorkMenu(){ const m=$('#workMenu'); if(m) m.classList.remove('show'); }
function showWorkMenu(x, y, target){
  const m = $('#workMenu'); if(!m) return;
  let items = null;
  if(target.type === 'group') items = workGroupMenuItems(target.key);
  else if(target.type === 'facet') items = workFacetMenuItems(target.key, target.value, !!target.pkg);
  else if(target.type === 'bmleaf') items = workBmLeafMenuItems(target.id, target.idx);
  else items = workFolderMenuItems(target.kind, findWorkFolder(target.kind, target.id));
  if(!items || !items.length){ hideWorkMenu(); return; }
  m.dataset.wtype = target.type;
  m.dataset.wkey  = (target.type === 'group' || target.type === 'facet') ? target.key : '';
  m.dataset.wkind = target.kind || '';
  m.dataset.wid   = target.id || '';
  m.dataset.wvalue = target.value || '';
  m.dataset.wpkg   = target.pkg ? '1' : '';
  m.dataset.widx   = (target.idx != null) ? String(target.idx) : '';
  // ：接入统一渲染器（结构不变，仍无 tick；置灰项补 title + 点击 toast）。
  const wOut = menuRender(items.map(it => it.sep ? { sep: true } : ({
    label: it.label, attr: { 'data-wact': it.act }, always: true,
    disabled: !!it.disabled, why: it.why || '',
  })), {}, { cls:'item', noTick:true });
  if(!wOut.any){ hideWorkMenu(); return; }
  m.innerHTML = wOut.html;
  m.style.left = Math.min(x, Math.max(0, innerWidth  - 200)) + 'px';
  m.style.top  = Math.min(y, Math.max(0, innerHeight - (items.length * 26 + 16))) + 'px';
  m.classList.add('show');
  m.querySelectorAll('[data-wact]').forEach(el => el.addEventListener('click', ()=>{
    if(el.classList.contains('disabled')){ if(el.dataset.why) toast(el.dataset.why); return; }
    handleWorkMenuAct(el.dataset.wact, m.dataset.wtype, m.dataset.wkey, m.dataset.wkind, m.dataset.wid,
                      m.dataset.wvalue || '', m.dataset.wpkg === '1', Number(m.dataset.widx));
  }));
}
async function handleWorkMenuAct(act, type, key, kind, id, value, pkg, idx){
  hideWorkMenu();
  // （批二）：设备 / 应用程序 / 域名 条目的动作
  if(type === 'facet'){
    if(act === 'pin'){ workTogglePin(key, value); renderWorkbench(); return; }
    if(act === 'alias'){
      const name = await openNameDialog({ title:QI18N.t('wp.set_alias'), label:QI18N.t('wp.device_alias'), placeholder: value,
                                          value: workAliasOf(value), optional: true });
      if(name === null) return;                    // 取消
      workSetAlias(value, name);                   // 留空 = 恢复默认名称
      renderWorkbench(); renderList(); renderDetail();
      return;
    }
    if(act === 'copyname'){
      const label = pkg ? (APP_META[value] || value) : value.replace(/\.exe$/i, '');
      copyText(label, QI18N.t('wp.copied_name')); return;
    }
    if(act === 'copypkg'){ copyText(value, QI18N.t('wp.copied_pkg')); return; }
    if(act === 'copy'){ copyText(value, QI18N.t('fg.copied_label', { label: QI18N.t('fx.domain') })); return; }
    if(act === 'copydir'){
      try{
        const r = await fetch(CORE + '/api/apppath?name=' + encodeURIComponent(value), { cache:'no-store' });
        if(!r.ok){ toast(QI18N.t('wp.app_dir_unavailable')); return; }
        const j = await r.json();
        if(!j || !j.path){ toast(QI18N.t('wp.app_dir_unavailable')); return; }
        copyText(j.path, QI18N.t('wp.copied_dir'));
      }catch(e){ toast(QI18N.t('common.copy_failed')); }
      return;
    }
    if(act === 'newgw'){
      const v = String(value || '').trim();
      if(!v) return;
      if(key === '应用程序'){ // i18n-ignore: internal group key
        const disp = pkg ? (APP_META[v] || v) : v.replace(/\.exe$/i, '');
        openNewGatewayWithPrefill({
          ruleType: 'app',
          action: 'bypass',
          name: QI18N.t('gw.default_name_bypass', { target: disp }),
          values: [v],
        });
      } else if(key === '域名'){ // i18n-ignore: internal group key
        openNewGatewayWithPrefill({
          ruleType: 'domain',
          action: 'bypass',
          name: QI18N.t('gw.default_name_bypass', { target: v }),
          values: [v],
        });
      }
      return;
    }
    if(act === 'fdel' || act === 'fdelother'){ await workFacetDelete(key, value, act === 'fdelother'); return; }
    return;
  }
  // 清空 / 删除夹后撤掉会话上的标记：只有「别的夹里也没有了」才撤 ——
  // 同一条会话允许同时待在多个收藏夹；书签按域名判定。
  const dropLostMarks = (k, removed) => {
    if(k === 'fav'){
      const rows = state.flows || [];
      (removed || []).forEach(it => {
        if(!it) return;
        const fl = it.flow || null;
        const live = rows.find(f => fl
          ? (fl._urlOnly ? flowURL(f) === it.url : f.id === fl.id)
          : (it.url && flowURL(f) === it.url));
        if(live && live.remark === '收藏' && !isCollected(live)) live.remark = ''; // i18n-ignore: legacy sentinel
      });
      return;
    }
    const hosts = new Set((removed || []).map(it => it && it.domain).filter(Boolean));
    (state.flows || []).forEach(f => {
      if(f && f.bookmark && hosts.has(flowHost(f)) && !isBookmarked(f)){ f.bookmark = false; f.bookmarkName = ''; }
    });
  };
  if(type === 'bmleaf'){
    const fo = findWorkFolder('bm', id);
    const it = (fo && Array.isArray(fo.items) && Number.isInteger(idx) && idx >= 0) ? fo.items[idx] : null;
    if(!it) return;
    if(act === 'copybm'){
      copyText(it.domain || '', QI18N.t('fg.copied_label', { label: QI18N.t('fx.domain') }));
      return;
    }
    if(act === 'newgwbm'){
      const dom = normDomain(it.domain || '');
      if(!dom) return;
      openNewGatewayWithPrefill({
        ruleType: 'domain',
        action: 'bypass',
        name: QI18N.t('gw.default_name_bypass', { target: dom }),
        values: [dom],
      });
      return;
    }
    if(act === 'editbm'){
      const d = await openNameDialog({ title:QI18N.t('wp.edit_bookmark'), label:QI18N.t('fx.bookmark_label'), placeholder:'qing.com', value: it.domain || '' });
      if(!d) return;
      const nd = normDomain(d);
      if(!nd){ toast(QI18N.t('wp.enter_valid_domain')); return; }
      const oldDomain = it.domain || '';
      if(nd === oldDomain) return;
      const dupIdx = fo.items.findIndex((x, k) => k !== idx && x && x.domain === nd);
      if(dupIdx >= 0){
        fo.items.splice(idx, 1);
        toast(QI18N.t('wp.domain_merged'));
      } else {
        it.domain = nd;
      }
      renameWorkBmSelection(fo.id, oldDomain, nd);
      if(oldDomain) dropLostMarks('bm', [{ domain: oldDomain }]);
      (Array.isArray(state.flows) ? state.flows : []).forEach(f => {
        if(flowHost(f) === nd){ f.bookmark = true; f.bookmarkName = nd; }
      });
      saveWorkTree(); applyWorkbenchFilter(); renderWorkbench(); renderList();
      return;
    }
    if(act === 'delbm'){
      const removed = fo.items.splice(idx, 1);
      if(it.domain) removeWorkBmSelection(fo.id, it.domain);
      dropLostMarks('bm', removed);
      saveWorkTree(); applyWorkbenchFilter(); renderWorkbench(); renderList();
      return;
    }
    return;
  }
  if(act === 'newfolder'){
    const name = await openNameDialog({ title:QI18N.t('wp.new_folder'), label:QI18N.t('wp.name_label'), placeholder:QI18N.t('wp.new_folder') });
    if(!name) return;
    const k = WORK_GROUP_BY[key].kind;
    // Date.now 只有毫秒精度：连建两个会撞 id，撞了就换后缀，否则两个夹会共用一个 key。
    let nid = k + ':f' + Date.now();
    for(let n = 2; findWorkFolder(k, nid); n++) nid = k + ':f' + Date.now() + '-' + n;
    const nf = { id: nid, name, builtin:false, open:true, items:[] };
    workFolders(k).push(nf);
    workTree.active[k] = nf.id;
    workTree.open[key] = true;        // 新建后分组收起会让人以为没建成
    saveWorkTree(); renderWorkbench();
    return;
  }
  if(act === 'toggle'){ toggleWorkGroup(key); return; }
  const fo = findWorkFolder(kind, id); if(!fo) return;
  if(act === 'rename'){
    const name = await openNameDialog({ title:QI18N.t('wp.rename'), label:QI18N.t('wp.name_label'), value: fo.name });
    if(!name) return;
    fo.name = name; saveWorkTree();
    // 收藏夹名同时是页签标题，不重画页签会一直停在旧名字
    if(kind === 'fav' && typeof renderListTabs === 'function') renderListTabs();
    renderWorkbench(); return;
  }
  if(act === 'addbm'){
    const sel = (state.flows || []).find(f => f.id === state.selectedId);
    const d = await openNameDialog({ title:QI18N.t('fx.add_bookmark'), label:QI18N.t('fx.bookmark_label'), placeholder:'qing.com', value: sel ? flowHost(sel) : '' });
    if(!d) return;
    if(addBookmark(d, fo.id)){ renderWorkbench(); renderList(); }
    return;
  }
  if(act === 'selall' || act === 'selnone'){ setWorkBmFolderSelection(fo, act === 'selall'); return; }
  if(act === 'clear'){
    const removed = (fo.items || []).slice();
    fo.items = [];
    // 只清属于这个夹的已选书签：别的夹的选中筛选与本次清空无关
    if(kind === 'bm') clearWorkBmFolderSelection(fo.id);
    dropLostMarks(kind, removed);
    saveWorkTree(); applyWorkbenchFilter(); renderWorkbench();
    if(kind === 'fav'){
      if(typeof renderListTabs === 'function') renderListTabs();
      renderList(); maybeResetFiltersForEmptyList();
    } else {
      renderList();
    }
    return;
  }
  if(act === 'del'){
    const _okF = await openConfirm({ text: QI18N.t('wp.del_folder_confirm', { name: fo.name || '' }), okText: QI18N.t('common.delete') });
    if(!_okF) return;
    const arr = workFolders(kind);
    const i = arr.findIndex(x => x.id === fo.id);
    if(i >= 0) arr.splice(i, 1);
    const removed = (fo.items || []).slice();
    dropLostMarks(kind, removed);
    if(workTree.active[kind] === fo.id) workTree.active[kind] = arr[0] ? arr[0].id : '';
    if(kind === 'bm') clearWorkBmFolderSelection(fo.id);
    saveWorkTree(); applyWorkbenchFilter(); renderWorkbench(); renderList();
    // 删掉的收藏夹若还开着页签：先关标签（关函数会负责切到相邻 tab）
    if(kind === 'fav'){
      const tabId = favTabIdOf(fo.id);
      if((state.openTabs || []).indexOf(tabId) >= 0) closeListTab('batch:' + tabId);
      if(typeof renderListTabs === 'function') renderListTabs();
    }
    return;
  }
}
// （批二）：工作台 facet 条目的「删除 / 删除其他」。
// 作用域 = **当前 tab 的全部会话**（忽略列表筛选，用户定板）；实时列表直接删，
// 历史批次先二次确认（文案按用户给定：「确定删除选中的历史记录？删除后将无法恢复！」）。
async function workFacetDelete(key, value, others){
  const g = WORK_GROUP_BY[key];
  if(!g || g.kind !== 'facet') return;
  const isApp = (key === '应用程序'); // i18n-ignore: internal group key
  const valOf = (f) => String((isApp ? flowApp(f).value : (g.get ? g.get(f) : '')) || '').trim();
  const flows = (typeof activeFlows === 'function' ? activeFlows() : (state.flows || [])) || [];
  const ids = flows.filter(f => { const v = valOf(f); return others ? (v !== value) : (v === value); }).map(f => f.id);
  if(!ids.length){ toast(QI18N.t('wp.no_matching_flows')); return; }
  if(isBatchTab()){
    const ok = await openConfirm({ text: QI18N.t('wp.del_history_confirm'), okText: QI18N.t('common.delete') });
    if(!ok) return;
  }
  await deleteFlowIds(ids);
  renderWorkbench();
}
function bindWorkbench(){
  const root = $('#workList'); if(!root) return;
  // 按需悬停完整提示：仅在名称实际发生省略截断、或存在别名/包名差异时展示 title，零渲染期同步布局开销
  root.addEventListener('mouseover', (e)=>{
    const row = e.target && e.target.closest ? e.target.closest('.work-item, .work-folder, .work-leaf, .work-group-head') : null;
    if(!row || !root.contains(row)) return;
    const lbl = (row.classList.contains('work-item') || row.classList.contains('work-leaf')) ? row.querySelector('.wi-name')
      : row.classList.contains('work-folder') ? row.querySelector('.wf-name')
      : row.querySelector('span:not(.caret):not(.num)');
    if(!lbl) return;
    const aliasTip = row.dataset ? (row.dataset.wfull || '') : '';
    const truncated = lbl.scrollWidth > lbl.clientWidth + 1;
    if(aliasTip || truncated){
      row.title = aliasTip || (lbl.textContent || '');
    }else if(row.hasAttribute('title')){
      row.removeAttribute('title');
    }
  });
  root.addEventListener('contextmenu', (e)=>{
    const leafEl = e.target.closest('[data-wleaf]');
    const folderEl = e.target.closest('[data-wfolder]');
    const headEl = e.target.closest('.work-group-head[data-wtoggle]');
    const itemEl = e.target.closest('[data-wgroup][data-wvalue]');
    if(leafEl && leafEl.dataset.wkind === 'bm'){
      e.preventDefault();
      showWorkMenu(e.clientX, e.clientY, { type:'bmleaf', kind:'bm', id: leafEl.dataset.wleaf, idx: Number(leafEl.dataset.widx) });
      return;
    }
    if(folderEl){ e.preventDefault(); showWorkMenu(e.clientX, e.clientY, { type:'folder', kind: folderEl.dataset.wkind, id: folderEl.dataset.wfolder }); return; }
    if(headEl){ e.preventDefault(); showWorkMenu(e.clientX, e.clientY, { type:'group', key: headEl.dataset.wtoggle }); return; }
    // （批二）：设备 / 应用程序 / 域名 条目（固定 / 别名 / 复制 / 删除 / 删除其他）
    if(itemEl){
      e.preventDefault();
      showWorkMenu(e.clientX, e.clientY, { type:'facet', key: itemEl.dataset.wgroup,
                                           value: itemEl.dataset.wvalue, pkg: itemEl.dataset.wpkg === '1' });
      return;
    }
    hideWorkMenu();
  });
}
// 左侧工具轨的竖条滑块：34x34 方块 + 最左 2px 强调竖条一起滑。
function syncToolRailIndicator(animate){
  const rail = $('#toolRail');
  if(!rail) return;
  syncTabIndicator(rail, { variant:'rail', activeSel:'.tool.active', keyAttr:'data-tool', animate: !!animate });
}
const SIDE_PANE_SELS = ['#workPane','#collPane','#envPane','#histPane','#statsPane'];
const _sideAnims = new WeakMap();
let _sidePostRaf = 0;
function cancelSidePostRaf(){
  if(_sidePostRaf){ cancelAnimationFrame(_sidePostRaf); _sidePostRaf = 0; }
}
function sidePaneDur(varName, fallback){
  if(window.QMOTION && typeof QMOTION.dur === 'function') return QMOTION.dur(varName, fallback);
  return fallback;
}
function sidePaneSyncLayout(){
  const col = $('#listCol');
  if(col) void col.offsetHeight;
  if(typeof syncDetailGeom === 'function') syncDetailGeom();
  if(typeof syncFlowFillerWidth === 'function') syncFlowFillerWidth();
  if(typeof virtRender === 'function') virtRender(false);
  if(typeof scheduleColRelayout === 'function') scheduleColRelayout();
  syncHistSplitter();
}
function clearDetailSideSlide(){
  const dp = $('#detailPane');
  if(dp) dp.classList.remove('side-sliding', 'side-sliding-close');
}
function clearSplitterSideAnim(){
  const sp = $('#histSplitter');
  if(sp){
    sp.classList.remove('pane-anim-prep', 'pane-opening', 'pane-closing');
    sp.style.opacity = '';
  }
}
function cancelSidePaneClose(p){
  if(!p) return;
  cancelSidePostRaf();
  const st = _sideAnims.get(p);
  if(st){
    if(st.raf) cancelAnimationFrame(st.raf);
    if(st.t) clearTimeout(st.t);
    if(st.onEnd) p.removeEventListener('transitionend', st.onEnd);
    if(st.onAnimEnd) p.removeEventListener('animationend', st.onAnimEnd);
    _sideAnims.delete(p);
  }
  p.classList.remove('pane-anim-prep', 'pane-opening', 'pane-closing', 'pane-switching');
  p.style.marginLeft = '';
  p.style.opacity = '';
  p.style.visibility = '';
  p.style.transform = '';
}
function cancelAllSidePaneAnims(){
  SIDE_PANE_SELS.forEach(sel => {
    const el = $(sel);
    if(!el) return;
    const wasClosing = el.classList.contains('pane-closing');
    cancelSidePaneClose(el);
    if(wasClosing) el.hidden = true;
  });
  clearSplitterSideAnim();
  clearDetailSideSlide();
  applySideSplit();
}
// 记录当前侧栏状态：用于判断是「已稳态打开」「从收起展开」「中途打断反向展开」还是「侧栏间互相切换」。
function captureSideOpenContext(targetPane){
  let alreadySteady = false;
  let wasSteadyOpen = false;
  let fromMargin = null;
  SIDE_PANE_SELS.forEach(sel => {
    const el = $(sel);
    if(!el || el.hidden) return;
    if(el.classList.contains('pane-closing') || el.classList.contains('pane-opening') || el.classList.contains('pane-anim-prep')){
      const cs = getComputedStyle(el);
      const ml = parseFloat(cs.marginLeft);
      if(isFinite(ml)) fromMargin = ml;
    }else if(el === targetPane){
      alreadySteady = true;
    }else{
      wasSteadyOpen = true;
    }
  });
  return { alreadySteady, wasSteadyOpen, fromMargin };
}
function sidePaneTransitionsDisabled(){
  const b = document.body;
  return !!(b && (b.classList.contains('booting') || b.classList.contains('col-resizing') || b.classList.contains('is-resizing')));
}
function openSidePaneAnimated(p, ctx){
  if(!p) return;
  ctx = ctx || {};
  const sp = $('#histSplitter');
  if(ctx.alreadySteady){
    cancelSidePaneClose(p);
    p.hidden = false;
    if(sp) sp.hidden = false;
    applySideSplit();
    sidePaneSyncLayout();
    return;
  }
  cancelSidePaneClose(p);
  clearSplitterSideAnim();
  clearDetailSideSlide();
  const instant = sidePaneTransitionsDisabled();
  const reduced = isMotionReduced();

  p.hidden = false;
  if(sp) sp.hidden = false;
  applySideSplit();

  if(instant){
    sidePaneSyncLayout();
    return;
  }
  if(ctx.wasSteadyOpen){
    if(!reduced){
      p.classList.add('pane-switching');
      const msSw = sidePaneDur('--m-fast', 180);
      const doneSw = () => {
        const cur = _sideAnims.get(p);
        if(!cur || cur.done) return;
        cur.done = true;
        clearTimeout(cur.t);
        p.removeEventListener('animationend', cur.onAnimEnd);
        _sideAnims.delete(p);
        p.classList.remove('pane-switching');
      };
      const onAnimEnd = (ev) => { if(ev && ev.target === p) doneSw(); };
      p.addEventListener('animationend', onAnimEnd);
      _sideAnims.set(p, { t: setTimeout(doneSw, msSw + 60), onAnimEnd, done: false });
    }
    sidePaneSyncLayout();
    return;
  }
  if(reduced){
    p.classList.add('pane-switching');
    const msR = sidePaneDur('--m-fast', 70);
    const doneR = () => {
      const cur = _sideAnims.get(p);
      if(!cur || cur.done) return;
      cur.done = true;
      clearTimeout(cur.t);
      p.removeEventListener('animationend', cur.onAnimEnd);
      _sideAnims.delete(p);
      p.classList.remove('pane-switching');
    };
    const onAnimEnd = (ev) => { if(ev && ev.target === p) doneR(); };
    p.addEventListener('animationend', onAnimEnd);
    _sideAnims.set(p, { t: setTimeout(doneR, msR + 40), onAnimEnd, done: false });
    sidePaneSyncLayout();
    return;
  }

  const col = $('#listCol');
  const colW = col ? col.getBoundingClientRect().width : 0;
  let w = p.getBoundingClientRect().width;
  if(!w || w < 10) w = Math.max(170, Math.round(colW * 0.22));
  w = Math.round(w);
  const spW = sp ? Math.round(sp.getBoundingClientRect().width || 2) : 2;
  const fullSlide = w + spW;
  const startMargin = (typeof ctx.fromMargin === 'number' && ctx.fromMargin <= 0)
    ? Math.max(-fullSlide, ctx.fromMargin) : -fullSlide;

  // 若已在展开位置（例如刚点关闭未满一帧就被反手点开），直接稳态落位，避免无过渡可触发 transitionend
  if(startMargin >= -1){
    applySideSplit();
    sidePaneSyncLayout();
    return;
  }

  // 垂直布局详情浮窗左缘同步右移
  const dp = $('#detailPane');
  const syncDp = !!(dp && state.detailOpen && !state.detailMax && state.layout === 'vertical'
    && !(typeof DETAIL_WIN !== 'undefined' && DETAIL_WIN));
  const mrect = syncDp && $('#mainArea') ? $('#mainArea').getBoundingClientRect() : null;
  const startDpLeft = syncDp && mrect ? Math.max(0, Math.round(dp.getBoundingClientRect().left - mrect.left)) : 0;
  const targetDpLeft = syncDp && mrect ? Math.max(0, Math.min(mrect.width - 160, fullSlide)) : 0;

  p.style.flex = `0 0 ${w}px`;
  p.classList.add('pane-anim-prep');
  p.style.marginLeft = startMargin + 'px';
  p.style.opacity = '';
  if(syncDp) dp.style.left = startDpLeft + 'px';
  void p.offsetWidth;

  const ms = sidePaneDur('--m-base', 220);
  const animState = { t: 0, raf: 0, onEnd: null, done: false };
  const finish = () => {
    const cur = _sideAnims.get(p);
    if(!cur || cur.done) return;
    cur.done = true;
    if(cur.raf) cancelAnimationFrame(cur.raf);
    if(cur.t) clearTimeout(cur.t);
    if(cur.onEnd) p.removeEventListener('transitionend', cur.onEnd);
    _sideAnims.delete(p);
    p.classList.remove('pane-opening', 'pane-anim-prep');
    p.style.marginLeft = '';
    p.style.opacity = '';
    p.style.visibility = '';
    p.style.transform = '';
    clearSplitterSideAnim();
    clearDetailSideSlide();
    applySideSplit();
    sidePaneSyncLayout();
    cancelSidePostRaf();
    _sidePostRaf = requestAnimationFrame(() => {
      _sidePostRaf = 0;
      if(!p.hidden && !p.classList.contains('pane-closing')) sidePaneSyncLayout();
    });
  };
  const onEnd = (ev) => { if(ev && ev.target === p && ev.propertyName === 'margin-left') finish(); };
  animState.onEnd = onEnd;
  _sideAnims.set(p, animState);

  // 经一帧 rAF 提交 display:flex 与初始布局后再启动滑移过渡，确保 WebView2 完整光栅化侧栏内容、杜绝重开空白
  animState.raf = requestAnimationFrame(() => {
    animState.raf = 0;
    const cur = _sideAnims.get(p);
    if(!cur || cur.done) return;
    p.classList.remove('pane-anim-prep');
    p.classList.add('pane-opening');
    p.style.marginLeft = '0px';
    if(syncDp){
      dp.classList.add('side-sliding');
      dp.style.left = targetDpLeft + 'px';
    }
    p.addEventListener('transitionend', onEnd);
    cur.t = setTimeout(finish, ms + 80);
  });
}
function hideSidePaneAnimated(p){
  if(!p) return;
  if(p.id === 'workPane' && _workRefreshTimer){ clearTimeout(_workRefreshTimer); _workRefreshTimer = 0; }
  const sp = $('#histSplitter');
  const instant = sidePaneTransitionsDisabled();
  if(p.hidden || isMotionReduced() || instant){
    cancelSidePaneClose(p);
    clearSplitterSideAnim();
    clearDetailSideSlide();
    p.hidden = true;
    if(!sidePaneNow() && sp) sp.hidden = true;
    applySideSplit();
    sidePaneSyncLayout();
    return;
  }

  // 在清掉旧动画前先采样当前实时几何，保证中途打断反向收起零跳变
  const cs = getComputedStyle(p);
  const curMargin = parseFloat(cs.marginLeft);
  let w = Math.round(p.getBoundingClientRect().width);
  if(!w || w < 10){
    const col = $('#listCol');
    w = Math.max(170, Math.round((col ? col.getBoundingClientRect().width : 800) * 0.22));
  }
  const startMargin = isFinite(curMargin) ? curMargin : 0;

  cancelSidePaneClose(p);
  clearSplitterSideAnim();
  clearDetailSideSlide();

  const spW = (sp && !sp.hidden) ? Math.round(sp.getBoundingClientRect().width || 2) : 0;
  const fullSlide = w + spW;
  if(startMargin <= -fullSlide + 1){
    p.hidden = true;
    if(!sidePaneNow() && sp) sp.hidden = true;
    applySideSplit();
    sidePaneSyncLayout();
    return;
  }

  const dp = $('#detailPane');
  const syncDp = !!(dp && state.detailOpen && !state.detailMax && state.layout === 'vertical'
    && !(typeof DETAIL_WIN !== 'undefined' && DETAIL_WIN));
  const mrect = syncDp && $('#mainArea') ? $('#mainArea').getBoundingClientRect() : null;
  const startDpLeft = syncDp && mrect ? Math.max(0, Math.round(dp.getBoundingClientRect().left - mrect.left)) : 0;

  p.style.flex = `0 0 ${w}px`;
  p.classList.add('pane-anim-prep');
  p.style.marginLeft = startMargin + 'px';
  p.style.opacity = '';
  if(syncDp) dp.style.left = startDpLeft + 'px';
  void p.offsetWidth;

  p.classList.remove('pane-anim-prep');
  p.classList.add('pane-closing');
  p.style.marginLeft = (-fullSlide) + 'px';
  if(syncDp){
    dp.classList.add('side-sliding-close');
    dp.style.left = '0px';
  }

  const ms = sidePaneDur('--m-fast', 180);
  const finish = () => {
    const cur = _sideAnims.get(p);
    if(!cur || cur.done) return;
    cur.done = true;
    if(cur.raf) cancelAnimationFrame(cur.raf);
    if(cur.t) clearTimeout(cur.t);
    if(cur.onEnd) p.removeEventListener('transitionend', cur.onEnd);
    _sideAnims.delete(p);
    p.classList.remove('pane-closing', 'pane-anim-prep');
    p.style.marginLeft = '';
    p.style.opacity = '';
    p.hidden = true;
    clearSplitterSideAnim();
    clearDetailSideSlide();
    if(!sidePaneNow() && sp) sp.hidden = true;
    applySideSplit();
    // 强制提交布局与合成帧，根治 WebView2 下偶发「空白未收起需移动鼠标才重绘」的旧帧残留
    sidePaneSyncLayout();
    cancelSidePostRaf();
    _sidePostRaf = requestAnimationFrame(() => {
      _sidePostRaf = 0;
      if(p.hidden) sidePaneSyncLayout();
    });
  };
  const onEnd = (ev) => { if(ev && ev.target === p && ev.propertyName === 'margin-left') finish(); };
  p.addEventListener('transitionend', onEnd);
  _sideAnims.set(p, { t: setTimeout(finish, ms + 80), raf: 0, onEnd, done: false });
}
// 统一收起除 except 外的所有左侧工具面板，避免新增面板时漏关导致并存
function closeAllSidePanes(except){
  if(except !== 'workbench'){
    const wp = $('#workPane'); cancelSidePaneClose(wp); if(wp) wp.hidden = true;
    $('#toolWorkbench')?.classList.remove('active');
  }
  if(except !== 'collections'){
    const cp = $('#collPane'); cancelSidePaneClose(cp); if(cp) cp.hidden = true;
    $('#toolCollections')?.classList.remove('active');
  }
  if(except !== 'envs'){
    const ep = $('#envPane'); cancelSidePaneClose(ep); if(ep) ep.hidden = true;
    $('#toolEnvs')?.classList.remove('active');
  }
  if(except !== 'history'){
    const hp = $('#histPane'); cancelSidePaneClose(hp); if(hp) hp.hidden = true;
    histState.open = false;
    $('#toolHistory')?.classList.remove('active');
  }
  if(except !== 'stats'){ cancelSidePaneClose($('#statsPane')); collapseStatsPane(); }
  if(!except){
    clearSplitterSideAnim();
    clearDetailSideSlide();
    syncToolRailIndicator(false);
  }
}
function toggleCollectionsPane(want){
  const p = $('#collPane'); if(!p) return;
  const show = want == null ? (p.hidden || p.classList.contains('pane-closing')) : !!want;
  $('#toolCollections')?.classList.toggle('active', show);
  if(show){
    const prev = captureSideOpenContext(p);
    closeAllSidePanes('collections');
    openSidePaneAnimated(p, prev);
    if(window.QRest && typeof window.QRest.renderCollectionsPane === 'function') window.QRest.renderCollectionsPane();
  } else {
    hideSidePaneAnimated(p);
  }
  saveSidePane();
  syncToolRailIndicator(true);
}
function toggleEnvsPane(want){
  const p = $('#envPane'); if(!p) return;
  const show = want == null ? (p.hidden || p.classList.contains('pane-closing')) : !!want;
  $('#toolEnvs')?.classList.toggle('active', show);
  if(show){
    const prev = captureSideOpenContext(p);
    closeAllSidePanes('envs');
    openSidePaneAnimated(p, prev);
    if(window.QRest && typeof window.QRest.renderEnvsPane === 'function') window.QRest.renderEnvsPane();
  } else {
    hideSidePaneAnimated(p);
  }
  saveSidePane();
  syncToolRailIndicator(true);
}
function toggleWorkbench(want){
  const p=$('#workPane'); if(!p) return; const show=want==null ? (p.hidden || p.classList.contains('pane-closing')) : !!want;
  $('#toolWorkbench')?.classList.toggle('active', show);
  if(show){
    const prev = captureSideOpenContext(p);
    closeAllSidePanes('workbench');
    openSidePaneAnimated(p, prev);
    renderWorkbench();
  } else {
    hideSidePaneAnimated(p);
  }
  saveSidePane();   // 需求1：面板开合落盘
  syncToolRailIndicator(true);
}
// ---------- A23：流量统计报表 ----------
//
// 数据源是 GET /api/stats —— 后端把**当前缓冲里的会话**按维度聚合好再下发。
// 为什么聚合放后端：列表可能上万条，把上万条摘要拉到前端再 groupBy，既慢又容易卡住主线程；
// 后端一次 O(n) 遍历就够，还能顺带把总计、时间窗口一起算好。
// 与工作台 / 日志 / 历史**四者互斥**，共用同一个拖拽条（applySideSplit）。
let statsState = { open:false, timer:null, inFlight:false, by:'host', sort:'size', kw:'', last:null, kwT:null };

function statsByLabel(by){
  return ({ host:QI18N.t('fx.domain'), app:QI18N.t('fc.app'), device:QI18N.t('col.device'), method:QI18N.t('fl.find_method'), status:QI18N.t('fl.find_status'), proto:QI18N.t('col.proto'), mime:QI18N.t('fl.find_resp_type') })[by] || QI18N.t('fx.domain');
}
function statsFmtSize(n){
  const v = Number(n) || 0;
  if(v < 1024) return v + ' B';
  if(v < 1048576) return (v / 1024).toFixed(1) + ' KB';
  if(v < 1073741824) return (v / 1048576).toFixed(2) + ' MB';
  return (v / 1073741824).toFixed(2) + ' GB';
}
function statsFmtMs(ms){
  const v = Number(ms) || 0;
  return v >= 1000 ? (v / 1000).toFixed(2) + ' s' : v + ' ms';
}
function statsFmtDur(ms){
  const v = Number(ms) || 0;
  if(v < 1000) return v + ' ms';
  const s = Math.round(v / 1000);
  if(s < 60) return QI18N.t('wp.sec_n', { s: s });
  return QI18N.t('wp.min_sec', { m: Math.floor(s / 60), s: s % 60 });
}
async function loadStats(){
  if(!statsState.open || statsState.inFlight || document.hidden || window.__qingWinHidden) return;
  statsState.inFlight = true;
  try{
    const q = '?by=' + encodeURIComponent(statsState.by)
      + '&sort=' + encodeURIComponent(statsState.sort)
      + (statsState.kw ? '&keyword=' + encodeURIComponent(statsState.kw) : '');
    const r = await fetch(CORE + '/api/stats' + q, { cache:'no-store' });
    if(r.ok){ statsState.last = await r.json(); renderStats(); }
  }catch(e){ /* 内核离线时静默，下一次刷新再试 */ }
  finally{ statsState.inFlight = false; }
}
function statsKeyLabel(key){
  switch(key){
    case '(未知应用)': return QI18N.t('wp.stats_unknown_app'); // i18n-ignore: stats sentinel
    case '(未知设备)': return QI18N.t('wp.stats_unknown_device'); // i18n-ignore: stats sentinel
    case '(未知方法)': return QI18N.t('wp.stats_unknown_method'); // i18n-ignore: stats sentinel
    case '(无响应)': return QI18N.t('wp.stats_no_resp'); // i18n-ignore: stats sentinel
    case '(未知协议)': return QI18N.t('wp.stats_unknown_proto'); // i18n-ignore: stats sentinel
    case '(无主机)': return QI18N.t('wp.stats_no_host'); // i18n-ignore: stats sentinel
    case '(无响应类型)': return QI18N.t('wp.stats_no_mime'); // i18n-ignore: stats sentinel
    default:
      if(typeof formatDeviceLabel === 'function' && (key === '本机' || key === '手机' || String(key || '').indexOf('本机 ') === 0 || String(key || '').indexOf('手机 ') === 0)){ // i18n-ignore: internal device key
        return formatDeviceLabel(key);
      }
      return key;
  }
}
function renderStats(){
  const box = $('#statsList'), sumEl = $('#statsSum'), cnt = $('#statsCount');
  if(!box) return;
  const d = statsState.last;
  if(!d){ if(sumEl) sumEl.innerHTML = '<div class="ss-main">' + esc(QI18N.t('wp.stats_loading')) + '</div>'; box.innerHTML = ''; return; }
  if(cnt) cnt.textContent = QI18N.t('wp.stats_cnt', { flows: d.totalFlows, groups: d.groupTotal });
  if(sumEl){
    // 维度写在最前面：切完下拉第一眼要能看到「这张表现在按什么聚合」
    sumEl.innerHTML = '<div class="ss-main">' + QI18N.t('wp.stats_sum_main', { by: esc(statsByLabel(d.by)), total: d.totalFlows, bytes: esc(statsFmtSize(d.totalBytes)) }) + '</div>'
      + '<div class="ss-sub">' + esc(QI18N.t('wp.stats_sum_sub', { hosts: d.hostCount, up: statsFmtSize(d.reqBytes), down: statsFmtSize(d.respBytes), bad: d.bad, err: d.errors, win: d.startedMs ? statsFmtDur(d.durationMs) : '-' })) + '</div>';
  }
  if(!d.rows || !d.rows.length){
    box.innerHTML = '<div class="stats-empty">' + QI18N.t('wp.stats_empty_html', { by: esc(statsByLabel(d.by)) }) + '</div>';
    return;
  }
  const maxBytes = Math.max(1, d.rows[0].totalBytes || 0);
  const body = d.rows.map(g => {
    const w = Math.max(1, Math.round((g.totalBytes / maxBytes) * 100));
    const bad = (g.errors || 0) + (g.bad || 0);
    return '<div class="stats-item">'
      + '<div class="si-top">'
      + '<span class="si-bar"><i class="stats-bar" style="width:' + w + '%"></i></span>' // ssot-allow: 动态统计进度条宽
      + '<span class="si-key">' + esc(statsKeyLabel(g.key)) + '</span>'
      + '<span class="si-size">' + statsFmtSize(g.totalBytes) + '</span>'
      + '</div>'
      + '<div class="si-meta">' + esc(QI18N.t('wp.stats_row_meta', { count: g.count, up: statsFmtSize(g.reqBytes), down: statsFmtSize(g.respBytes), avg: statsFmtMs(g.avgMs), max: statsFmtMs(g.maxMs) }))
      + (bad ? ' · <span class="err">' + esc(QI18N.t('wp.stats_row_bad', { n: bad })) + '</span>' : '') + '</div>'
      + '</div>';
  }).join('');
  const more = d.truncated
    ? '<div class="stats-empty">' + esc(QI18N.t('wp.stats_trunc', { shown: d.rows.length, total: d.groupTotal })) + '</div>' : '';
  box.innerHTML = body + more;
}
// statsCsv 生成 CSV 文本（不去下载，便于测试直接取字符串核对）。
function statsCsv(){
  const d = statsState.last;
  if(!d || !d.rows || !d.rows.length) return null;
  const q = v => '"' + String(v == null ? '' : v).replace(/"/g, '""') + '"';
  const lines = [];
  lines.push([QI18N.t('wp.csv_dim'), statsByLabel(d.by), QI18N.t('wp.csv_gen_time'), new Date().toLocaleString()].map(q).join(','));
  lines.push([QI18N.t('wp.csv_total'), d.totalFlows, QI18N.t('wp.csv_hosts'), d.hostCount, QI18N.t('wp.csv_bytes'), d.totalBytes, QI18N.t('wp.csv_up'), d.reqBytes,
    QI18N.t('wp.csv_down'), d.respBytes, '4xx5xx', d.bad, QI18N.t('wp.csv_failed'), d.errors, QI18N.t('wp.csv_window'), d.durationMs].map(q).join(','));
  lines.push('');
  lines.push([QI18N.t('wp.csv_group'), QI18N.t('wp.csv_count'), QI18N.t('wp.csv_up'), QI18N.t('wp.csv_down'), QI18N.t('wp.csv_total_bytes'), QI18N.t('wp.csv_avg_ms'), QI18N.t('wp.csv_max_ms'), '4xx5xx', QI18N.t('wp.csv_failed')].map(q).join(','));
  d.rows.forEach(g => lines.push([statsKeyLabel(g.key), g.count, g.reqBytes, g.respBytes, g.totalBytes, g.avgMs, g.maxMs, g.bad, g.errors].map(q).join(',')));
  return lines.join('\r\n');
}
function downloadStatsCsv(){
  const csv = statsCsv();
  if(csv == null){ toast(QI18N.t('wp.stats_no_export')); return; }
  // 前置 BOM：否则 Excel 会按 GBK 解 UTF-8，中文表头变乱码（本工具用户基本都在 Windows 上）
  const blob = new Blob(['\ufeff' + csv], { type:'text/csv;charset=utf-8' });
  return qingDownload('qing-traffic-' + statsState.by + '-' + Date.now() + '.csv', blob);
}
function collapseStatsPane(){
  const p = $('#statsPane'); if(p) p.hidden = true;
  statsState.open = false;
  $('#toolStats')?.classList.remove('active');
  if(statsState.timer){ clearInterval(statsState.timer); statsState.timer = null; }
}
function toggleStatsPane(force){
  const p = $('#statsPane'); if(!p) return;
  const want = (force == null) ? (p.hidden || p.classList.contains('pane-closing')) : !!force;
  statsState.open = want;
  $('#toolStats')?.classList.toggle('active', want);
  if(want){
    const prev = captureSideOpenContext(p);
    closeAllSidePanes('stats');
    openSidePaneAnimated(p, prev);
    loadStats();
    if(statsState.timer) clearInterval(statsState.timer);
    statsState.timer = setInterval(loadStats, 2000);
  } else {
    if(statsState.timer){ clearInterval(statsState.timer); statsState.timer = null; }
    hideSidePaneAnimated(p);
  }
  saveSidePane();   // 需求1：面板开合落盘
  syncToolRailIndicator(true);
}

function bindToolRail(){
  // A23：统计面板入口 + 面板内的下拉/过滤/刷新/导出
  const ts = $('#toolStats'); if(ts) ts.addEventListener('click', ()=> toggleStatsPane());
  const sBy = $('#statsBy'); if(sBy) sBy.onchange = ()=>{ statsState.by = sBy.value; loadStats(); };
  const sSort = $('#statsSort'); if(sSort) sSort.onchange = ()=>{ statsState.sort = sSort.value; loadStats(); };
  const sKw = $('#statsKw');
  if(sKw) sKw.oninput = ()=>{
    statsState.kw = sKw.value.trim();
    // 输入框防抖：每敲一个字都发一次请求既没必要也会让表格闪
    if(statsState.kwT) clearTimeout(statsState.kwT);
    statsState.kwT = setTimeout(loadStats, 250);
  };
  const sRf = $('#btnStatsRefresh'); if(sRf) sRf.onclick = ()=> loadStats();
  const sEx = $('#btnStatsExport'); if(sEx) sEx.onclick = ()=> downloadStatsCsv();
  const tw = $('#toolWorkbench'); if(tw) tw.addEventListener('click', ()=>toggleWorkbench());
  const tc = $('#toolCollections'); if(tc) tc.addEventListener('click', ()=>toggleCollectionsPane());
  const te = $('#toolEnvs'); if(te) te.addEventListener('click', ()=>toggleEnvsPane());
  // 工作台的「清除」：把 facet 选中与叶子选中一起清掉（文件夹树本身不动）
  const clrW = $('#btnClearWorkbench'); if(clrW) clrW.addEventListener('click', ()=>{ workSelection={}; workLeaf=[]; applyWorkbenchFilter(); renderWorkbench(); });
  const th = $('#toolHistory');
  if(th) th.addEventListener('click', ()=> toggleHistoryPane());
  // 左下角工具列「设置」入口：仅打开独立设置窗口，抽屉不再作为主窗口回退。
  // #setDrawer 仍然存在，但它只服务 /settings 独立窗口（body.setwin 下铺满整窗），
  // 主窗口里不再有「侧边弹出」这种形态。桌面壳不可用时明确告知，不静默失败。
  const st = $('#toolSettings');
  if(st) st.addEventListener('click', async ()=>{
    // ：openSettingsWindowIfSupported 内部
    // 已经 toast 过了，这里再 toast 会弹两次。直接 await 即可。
    await openSettingsWindowIfSupported();
  });
  // 历史「缓存时间」下拉：选择批次保留时长
  // 见 SPEC/ref §10
  const hretBtn = $('#btnHistRet');
  if(hretBtn) hretBtn.addEventListener('click', (e)=>{
    e.stopPropagation();
    const r = hretBtn.getBoundingClientRect();
    openHistRetMenu(r.left, r.bottom + 4);
  });
  const clr = $('#btnClearHist');
  if(clr) clr.addEventListener('click', (e)=>{ e.stopPropagation(); histClearAll(); });
  // 批次交互（j版：左侧窄面板与会话区宽视图共享同一套委托）
  const onClick = (e)=>{
    const retry = e.target.closest('.hist-retry');
    if(retry){ e.stopPropagation(); ensureHistoryLoaded(true); return; }
    const starBtn = e.target.closest('[data-star]');
    if(starBtn){ e.stopPropagation(); histToggleStar(starBtn.dataset.star); return; }
    const batch = e.target.closest('.hist-batch');
    if(!batch) return;
    const bid = batch.dataset.bid;
    histState.activeId = bid;
    renderHistory();
    // 点批次头 → 它出现在「调试」右侧的 tab 里，并切过去
    openBatchTab(bid);
  };
  [$('#histList'), $('#histViewList')].forEach(list => {
    if(!list) return;
    list.addEventListener('click', onClick);
    list.addEventListener('contextmenu', (e)=>{
      const row = e.target.closest('.hist-batch');
      if(!row) return;
      e.preventDefault(); e.stopPropagation();
      openHistMenu(row.dataset.bid, e.clientX, e.clientY);
    });
  });
}

// 退出应用时保存当前批次（需求4）。
//
// 覆盖三条退出路径：
// - beforeunload ：窗口关闭 / 刷新 / 导航离开
// - pagehide ：移动端与部分 WebView2 场景更可靠
// - visibilitychange(hidden) ：WebView2 中窗口最小化/关闭前的兜底
// 用 _exitSaved 去重，避免同一批次被反复写入。
let _exitSaved = false;
function bindExitSave(){
  const doSave = async (reason)=>{
    if(_exitSaved) return;
    try{
      // 已暂停状态说明批次早就存过了，无需重复
      const paused = $('#capturePill') && $('#capturePill').classList.contains('paused');
      if(paused) { _exitSaved = true; return; }
      const n = await saveCurrentBatch(reason);
      if(n > 0) _exitSaved = true;
    }catch(e){}
  };
  const flushRest = ()=>{
    try{ if(window.QRest && typeof window.QRest.flushWorkspace === 'function') window.QRest.flushWorkspace(); }catch(e){}
  };
  window.addEventListener('beforeunload', ()=>{ flushRest(); doSave(QI18N.t('wp.autosave_exit')); });
  window.addEventListener('pagehide', ()=>{ flushRest(); doSave(QI18N.t('wp.autosave_exit')); });
  document.addEventListener('visibilitychange', ()=>{
    if(document.visibilityState === 'hidden'){ flushRest(); doSave(QI18N.t('wp.autosave_exit')); }
  });
  // Go 侧 WM_CLOSE 握手：等这里保存完成再真正关窗（WebView2 关窗不跑 beforeunload）
  window.__qingFlushHistory = async ()=>{
    flushRest();
    // 关闭链路打点（TAG=close，落 startup.log）：区分「JS 没跑」「保存卡住」「回电没到」三种情形
    const _ct0 = Date.now();
    const _clog = (k, kv)=>{
      try{
        fetch(CORE + '/api/perf-log', {
          method:'POST', headers:{'Content-Type':'application/json'}, keepalive:true,
          body: JSON.stringify({ tag:'close', kv: Object.assign({ js:k, at:_ct0, dt: Date.now()-_ct0 }, kv||{}) })
        }).catch(()=>{});
      }catch(e){}
    };
    _clog('js-start', { hasFinish: typeof window.winFinishClose === 'function' });
    let _cerr = '';
    try{ await doSave(QI18N.t('wp.autosave_exit')); }catch(e){ _cerr = String((e && e.message) || e); }
    _clog('js-saved', { err:_cerr, saved: _exitSaved });
    try{ if(window.winFinishClose) window.winFinishClose(); else _clog('js-no-finish'); }catch(e){ _clog('js-finish-throw'); }
  };
}
