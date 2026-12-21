// ---------- 重命名 / 删除 / 清空 ----------
async function histRename(bid){
  const b = histFindBatch(bid); if(!b) return;
  const timeTxt = fmtBatchLabel(b);
  const name = await openNameDialog({
    title:t('history.rename_title'), label:t('history.rename_label'), value: histBatchName(b),
    // （需求2）：**禁止同名** —— 与其它批次的「自定义名」或「默认时间名」都比；
    // 命中则 toast 提醒并**保留弹窗**（closeNameDialog 见到非空返回值会拒绝关闭）
    validate: (v) => {
      const nm = String(v).trim();
      if(!nm) return '';
      // （SPEC §3）：与其它批次的「**自定义名**」或「**默认时间名**」**都要**比 ——
      // 旧写法用 histBatchName(x)（有自定义名就只返回自定义名）⇒ 带名字的批次其时间名漏比（复核 R1）。
      const dup = (histState.batches || []).some(x => {
        if(!x || x.id === bid) return false;
        const custom = String(x.name || '').trim();
        return (custom && custom === nm) || fmtBatchLabel(x) === nm;
      });
      return dup ? t('history.rename_dup') : '';
    },
  });
  if(name == null) return;
  const v = String(name).trim();
  const nextName = (v && v !== timeTxt) ? v : '';     // 输入等于时间 = 视为未命名
  try{
    await histPost('/batch/' + encodeURIComponent(bid) + '/rename', { name: nextName });
  }catch(e){
    toast(t('history.rename_failed', { msg: (e && e.message ? e.message : e) }));
    return;
  }
  b.name = nextName;
  renderHistory(); renderListTabs();
  toast(t('history.renamed'));
}
async function histDeleteOne(bid){
  const b = histFindBatch(bid); if(!b) return;
  const nm = histBatchName(b);
  const ok = await openConfirm({
    // （需求1）：名字**加黑**（只历史这一条；其余 7 类删除弹窗不加黑）。
    // 走 openConfirm 的 html 分支 ⇒ 名字必须 esc（防注入）。
    html: t('history.delete_confirm_html', { name: esc(nm) }),
    okText: t('common.delete'),
  });
  if(!ok) return;
  const i = (histState.batches || []).findIndex(x => x.id === bid);
  if(i < 0) return;
  try{
    await histApi('/batch/' + encodeURIComponent(bid), { method:'DELETE' });
  }catch(e){
    toast(t('history.delete_failed', { msg: (e && e.message ? e.message : e) }));
    return;
  }
  const curIdx = (histState.batches || []).findIndex(x => x.id === bid);
  if(curIdx >= 0) histState.batches.splice(curIdx, 1);
  histResetSavedIds();
  if(histState.activeId === bid) histState.activeId = null;
  if(histState.expanded) delete histState.expanded[bid];
  renderHistory();
  if(state.listTab === 'batch:' + bid) setActiveListTab('live'); else renderListTabs();
  toast(t('history.deleted'));
}
// 清空：**保留星标批次**
async function histClearAll(){
  const total = (histState.batches || []).length;
  if(!total){ toast(t('history.empty')); return; }
  const ok = await openConfirm({ html:t('history.clear_all_confirm_html'), okText:t('common.delete') });
  if(!ok) return;
  try{
    await histApi('/clear?keepStar=1', { method:'DELETE' });
  }catch(e){
    toast(t('history.clear_failed', { msg: (e && e.message ? e.message : e) }));
    return;
  }
  const kept = (histState.batches || []).filter(b => b.star);
  histState.batches = kept;
  histResetSavedIds();
  if(histState.activeId && !kept.some(b => b.id === histState.activeId)) histState.activeId = null;
  histState.expanded = {};
  renderHistory();
  const cur = String(state.listTab || '');
  if(cur.indexOf('batch:') === 0){
    const id = cur.slice(6);
    if(!isFavTabId(id) && !isFileTabId(id) && !kept.some(b => b.id === id)) setActiveListTab('live'); else renderListTabs();
  } else {
    renderListTabs();
  }
  toast(kept.length ? t('history.cleared_keep_star', { removed: (total - kept.length), kept: kept.length }) : t('history.cleared'));
}

// ---------- 需求1：左侧面板开合 + 列表区 tab 顺序 记忆 ----------
function sidePaneNow(){
  const alive = el => !!(el && !el.hidden && !el.classList.contains('pane-closing'));
  if(alive($('#workPane'))) return 'workbench';
  if(alive($('#collPane'))) return 'collections';
  if(alive($('#envPane'))) return 'envs';
  if(alive($('#statsPane'))) return 'stats';
  if(alive($('#histPane'))) return 'history';
  return '';
}
function saveSidePane(){
  const cur = sidePaneNow();
  try{ localStorage.setItem(HIST_PANE_KEY, cur); }catch(e){ return; }
  if(cur && typeof HIST_LAST_PANE_KEY === 'string'){
    try{ localStorage.setItem(HIST_LAST_PANE_KEY, cur); }catch(e){}
  }
  try{ localStorage.setItem(SYNC_KEY, String(Date.now())); }catch(e){}
}
// 启动恢复：**等同用户点击**（含日志/统计的轮询启动；日志受「界面日志」开关影响）
function restoreSidePane(){
  let v = '';
  try{ v = localStorage.getItem(HIST_PANE_KEY) || ''; }catch(e){ v = ''; }
  if(v === 'workbench') toggleWorkbench(true);
  else if(v === 'collections') toggleCollectionsPane(true);
  else if(v === 'envs') toggleEnvsPane(true);
  else if(v === 'stats') toggleStatsPane(true);
  // （需求5）：左侧「日志」入口已注释，面板不再自动恢复 ——
  // 否则上次停在日志面板的用户会开一个没有入口可收的面板；顺便把记住的值清掉。
  else if(v === 'log') { try{ localStorage.removeItem(HIST_PANE_KEY); }catch(e){} }
  else if(v === 'history') toggleHistoryPane(true);
  else if(sidePaneNow()){
    // 跨窗口同步到「已收起」时，同步收起本窗口当前打开的侧栏
    closeAllSidePanes('');
    const hs = $('#histSplitter'); if(hs) hs.hidden = true;
    if(typeof sidePaneSyncLayout === 'function') sidePaneSyncLayout();
  }
}
function saveOpenTabs(){
  try{ localStorage.setItem(OPEN_TABS_KEY, JSON.stringify(state.openTabs || [])); }catch(e){}
}
function loadOpenTabs(){
  try{
    const raw = localStorage.getItem(OPEN_TABS_KEY);
    if(!raw) return;
    const arr = JSON.parse(raw);
    if(Array.isArray(arr)) state.openTabs = arr.filter(x => typeof x === 'string');
  }catch(e){}
}
function isFileTabId(id){ return String(id || '').indexOf('file:') === 0; }
function fileTabById(id){ return fileTabs.get(String(id || '')) || null; }
// 只持久化「有真实路径」的标签：粘贴/浏览器沙箱导入的内容没有落盘来源，重启后无法恢复。
function saveFileTabs(){
  const arr = [];
  fileTabs.forEach(function(t){
    if(!t || t.memoryOnly || !t.path) return;
    arr.push({ id:t.id, path:t.path, name:t.name, kind:t.kind || '', count:Number(t.count) || 0 });
  });
  try{ localStorage.setItem(FILE_TABS_KEY, JSON.stringify(arr)); }catch(e){}
}
// 恢复上次的文件标签清单：只还原元信息，会话明细等用户点开标签时再拉。
function loadFileTabs(){
  let arr = [];
  try{ arr = JSON.parse(localStorage.getItem(FILE_TABS_KEY) || '[]'); }catch(e){ arr = []; }
  if(!Array.isArray(arr)) return;
  arr.forEach(function(it){
    if(!it || !it.id || !it.path || fileTabs.has(it.id)) return;
    fileTabs.set(it.id, { id:it.id, path:it.path, name:it.name || '', kind:it.kind || '',
      memoryOnly:false, flows:null, count:Number(it.count) || 0, _loading:false, _loadErr:'', _missing:false, _missingPath:'' });
  });
}
// 某个 tab 里的会话条数（批次 / 收藏 tab 取它自己的 flows，调试 tab 取当前显示条数）
function tabFlowCount(key){
  const id = String(key).indexOf('batch:') === 0 ? String(key).slice(6) : '';
  if(!id) return listedCount();
  if(isFileTabId(id)){
    const t = fileTabById(id);
    return t ? (Array.isArray(t.flows) ? t.flows.length : (Number(t.count) || 0)) : 0;
  }
  if(isFavTabId(id)) return favFlows(favFolderIdOfTab(id)).length;
  const b = (histState.batches || []).find(x => x.id === id);
  return b ? (Array.isArray(b.flows) ? b.flows.length : (Number(b.count) || 0)) : 0;
}
// 导出某个 tab 的全部会话为 HAR（批次 tab 送本地存档，调试 tab 送「全部」由内核取）
async function exportTabHar(key){
  if(!state.coreOnline){ toast(t('io.offline_export')); return; }
  const isBatch = String(key).indexOf('batch:') === 0;
  if(isBatch){
    const id = String(key).slice(6);
    if(isFileTabId(id)){
      await ensureFileTabLoaded(id);
      const _ft = fileTabById(id);
      if(!_ft || !Array.isArray(_ft.flows)){ toast(t('io.file_tab_loading')); return; }
      if(!_ft.flows.length){ toast(t('io.no_export_flows')); return; }
      await exportPayload('har', { batchId: id, ids: [] });
      return;
    }
    if(!isFavTabId(id)) await ensureBatchFlows(id);   // 明细懒加载：导出前先拉齐
    const _bb = (histState.batches || []).find(x => x.id === id);
    if(!isFavTabId(id) && _bb && _bb._loadErr && !Array.isArray(_bb.flows)){
      toast(t('io.history_load_fail')); return;   // 别把「加载失败」说成「没有会话」
    }
    const flows = isFavTabId(id)
      ? favFlows(favFolderIdOfTab(id))
      : ((_bb && _bb.flows) || []);
    if(!flows.length){ toast(t('io.no_export_flows')); return; }
    // 同 exportFlowsFile：批次只有摘要，必须由内核回历史库取完整件。
    if(isFavTabId(id)){
      const ids = flows.map(f => String(f.id || '')).filter(x => x && x.indexOf('url:') !== 0);
      if(!ids.length){ toast(t('io.no_export_complete_flows')); return; }
      await exportPayload('har', { ids });
    }else{
      await exportPayload('har', { batchId: id, ids: [] });
    }
    return;
  }
  await exportPayload('har', { ids: [] });   // 空 ids = 内核侧全部实时会话
}

// importFlowsFile kind = 'auto' | 'har' | 'flow'
// 桌面壳先走原生「打开」拿真实路径（同一文件常驻标签）；无头内核 501 时退回浏览器文件输入，
// 读到的文本按内存标签打开，绝不落进抓包历史。
async function importFlowsFile(kind){
  if(!state.coreOnline){ toast(t('io.offline_import')); return; }
  try{
    const res = await fetch(CORE + '/api/openfile', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ dir:'', title:t('io.open_capture_title') }),
    });
    if(res.status === 501) return importFlowsFromInput(kind);
    if(!res.ok){
      let msg = '';
      try{ const e = await res.json(); msg = (e && e.error) || ''; }catch(e){}
      toast(t('io.open_failed', { msg: (msg || t('io.core_status', { status: res.status })) }));
      return;
    }
    let d = null;
    try{ d = await res.json(); }catch(e){ d = null; }
    if(d && d.canceled) return;
    if(d && d.ok && Array.isArray(d.paths) && d.paths.length){
      for(const p of d.paths) await openFileTabByPath(p);
      return;
    }
    toast((d && d.error) || t('io.no_file_selected'));
  }catch(e){
    // 桌面桥不可用（无头内核 / 纯浏览器）⇒ 退回浏览器文件输入
    importFlowsFromInput(kind);
  }
}
// importFlowsFromInput 浏览器兜底：没有原生路径权限，只能读文本挂成内存标签。
function importFlowsFromInput(kind){
  const inp = document.createElement('input');
  inp.type = 'file';
  const auto = (kind === 'auto');
  inp.accept = auto ? '.har,.flow,.json,application/json'
    : ((kind === 'har') ? '.har,application/json' : '.flow,application/json');
  inp.onchange = async () => {
    const file = inp.files && inp.files[0];
    if(!file) return;
    let text = '';
    try{ text = await file.text(); }catch(e){ toast(t('io.read_failed')); return; }
    if(!text.trim()){ toast(t('io.file_empty')); return; }
    await openMemoryFileTab(text, file.name, auto ? sniffImportKind(text) : kind);
  };
  inp.click();
}

// importFlowsText：把一份 HAR / .flow 文本交给内核导入并落成历史批次。
// 抽出来是为了让「文件 → 打开」与「拖拽到窗口」共用同一条链（否则两处行为会分叉）。
async function importFlowsText(kind, text){
  if(!state.coreOnline){ toast(t('io.offline_import')); return false; }
  if(!String(text || '').trim()){ toast(t('io.file_empty')); return false; }
  try{
    const res = await coreFetch(CORE + '/api/import/' + kind, {
      method:'POST', headers:{'Content-Type':'application/json'}, body: text,
    });
    if(!res.ok){ toast(t('io.import_failed_msg', { msg: t('io.core_status', { status: res.status }) })); return false; }
    const d = await res.json();
    if(!d || !d.ok){ toast(t('io.import_failed_msg', { msg: ((d && d.error) || t('io.unknown_error')) })); return false; }
    const n = importFlowsToHistory(d.flows || [], (kind === 'har' ? t('io.import_har_label') : t('io.import_flow_label')));
    if(!n){ toast(t('io.no_import_flows')); return false; }
    const warn = (d.warnings && d.warnings.length) ? t('io.degrade_warn_semi', { n: d.warnings.length, msg: d.warnings[0] }) : '';
    toast(t('io.imported_batch', { n: n, warn: warn }));
    return true;   // 供「打开最近」判断是否真的导入成功
  }catch(e){
    toast(t('io.import_failed_msg', { msg: coreErrText(e) }));
    return false;
  }
}

// 只在**主窗口**绑（规则列表/设置/详情窗口拖进来没有意义），且只认文件型拖拽（拖文本/元素不受影响）。
function bindDragImport(){
  const isExternalFileDrag = (e) => {
    if(window.__qingIsInternalDrag && window.__qingIsInternalDrag(e)) return false;
    const dt = e.dataTransfer;
    return !!(dt && Array.from(dt.types || []).indexOf('Files') >= 0);
  };
  document.addEventListener('dragover', (e) => {
    if(isExternalFileDrag(e)){
      e.preventDefault();
      try{ if(e.dataTransfer) e.dataTransfer.dropEffect = 'copy'; }catch(err){}
      document.body.classList.add('dragging-file');
    }
  });
  document.addEventListener('dragleave', (e) => {
    if(!e.relatedTarget) document.body.classList.remove('dragging-file');
  });
  document.addEventListener('drop', async (e) => {
    if(!isExternalFileDrag(e)) return;
    e.preventDefault();
    document.body.classList.remove('dragging-file');
    const files = Array.from((e.dataTransfer && e.dataTransfer.files) || []);
    if(files.length) await importDroppedFiles(files);
  });
}
// 逐个打开拖进来的文件：桌面壳能拿到真实路径就走文件标签（可搜索/导出/喂 AI），
// 拿不到路径（无头 / 普通浏览器）才读文本挂内存标签；两条路都不写抓包历史。
function resolveDroppedFilePaths(files){
  return new Promise(function(resolve){
    const wv = window.chrome && window.chrome.webview;
    if(!wv || typeof wv.postMessageWithAdditionalObjects !== 'function'){ resolve(null); return; }
    const reqId = 'drop-' + Date.now() + '-' + Math.random().toString(36).slice(2, 7);
    let done = false;
    const finish = function(paths){
      if(done) return;
      done = true;
      clearTimeout(timer);
      try{ wv.removeEventListener('message', onMsg); }catch(e){}
      resolve(paths);
    };
    const onMsg = function(ev){
      let d = null;
      try{ d = JSON.parse(ev && ev.data); }catch(e){ return; }
      if(!d || d.__qingDropReq !== reqId || !Array.isArray(d.__qingDropPaths)) return;
      finish(d.__qingDropPaths);
    };
    const timer = setTimeout(function(){ finish(null); }, 1500);
    wv.addEventListener('message', onMsg);
    try{ wv.postMessageWithAdditionalObjects('__qing_drop_files__:' + reqId, files); }
    catch(e){ finish(null); }
  });
}
async function importDroppedFiles(files){
  if(!state.coreOnline){ toast(t('io.offline_import')); return; }
  const valid = [];
  for(const file of files){
    const name = String((file && file.name) || '').toLowerCase();
    if(!(name.endsWith('.har') || name.endsWith('.flow') || name.endsWith('.json'))){
      toast(t('io.drop_ext_only', { name: name }));
      continue;
    }
    valid.push(file);
  }
  if(!valid.length) return;
  const paths = await resolveDroppedFilePaths(valid);
  if(Array.isArray(paths) && paths.length){
    for(const p of paths) await openFileTabByPath(p);
    return;
  }
  for(const file of valid){
    let text = '';
    try{ text = await file.text(); }catch(err){ toast(t('io.read_failed_name', { name: file.name })); continue; }
    await openMemoryFileTab(text, file.name, sniffImportKind(text));
  }
}
function sniffImportKind(text){
  try{
    const d = JSON.parse(text);
    if(d && d.log && d.log.entries) return 'har';
    if(d && Array.isArray(d.flows)) return 'flow';
  }catch(e){}
  return 'har';
}
// openFileTabByPath 按真实路径打开一个文件标签（同一路径复用服务端 id）。
async function openFileTabByPath(path, opts){
  opts = opts || {};
  const p = String(path || '').trim();
  if(!p){ toast(t('io.no_open_path')); return false; }
  if(!state.coreOnline){ toast(t('io.offline_open')); return false; }
  let d = null;
  try{
    const res = await coreFetch(CORE + '/api/import/tab/open', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ path: p, id: opts.id || '', name: opts.name || '' }),
    });
    if(!res.ok){ toast(t('io.open_failed', { msg: t('io.core_status', { status: res.status }) })); return false; }
    d = await res.json();
  }catch(e){ toast(t('io.open_failed', { msg: coreErrText(e) })); return false; }
  if(d && d.missing){
    const mid = opts.id || ('file:missing-' + Date.now());
    const name = opts.name || String(p).split(/[\\/]/).pop() || p;
    fileTabs.set(mid, { id:mid, path:d.path || p, name:name, kind:'', memoryOnly:false,
      flows:null, count:0, _loading:false, _loadErr:'', _missing:true, _missingPath:d.path || p });
    state.openTabs = state.openTabs || [];
    if(state.openTabs.indexOf(mid) < 0) state.openTabs.push(mid);
    saveFileTabs();
    setActiveListTab('batch:' + mid);
    return false;
  }
  if(!d || !d.ok){ toast((d && d.error) || t('io.import_failed')); return false; }
  const flows = Array.isArray(d.flows) ? d.flows : [];
  fileTabs.set(d.id, { id:d.id, path:d.path || p, name:d.name || '', kind:d.kind || '',
    memoryOnly:!!d.memoryOnly, flows:flows, count:Number(d.count) || flows.length,
    _loading:false, _loadErr:'', _missing:false, _missingPath:'' });
  state.openTabs = state.openTabs || [];
  if(state.openTabs.indexOf(d.id) < 0) state.openTabs.push(d.id);
  saveFileTabs();
  if(!d.memoryOnly && d.path && typeof recentFilesPush === 'function') recentFilesPush(d.path, d.name || '');
  setActiveListTab('batch:' + d.id);
  if(d.warnings && d.warnings.length) toast(t('io.degrade_warn', { n: d.warnings.length, msg: d.warnings[0] }));
  return true;
}
// ensureFileTabLoaded 懒加载文件标签的会话明细；force=true 用于「重试」。
async function ensureFileTabLoaded(id, force){
  const tab = fileTabById(id);
  if(!tab) return null;
  if(Array.isArray(tab.flows) && !force) return tab;
  if(tab._loadP && !force) return tab._loadP;
  if(tab._missing && !force) return tab;
  if(tab.memoryOnly){ tab._loadErr = t('io.mem_released'); return tab; }
  if(!tab.path) return tab;
  tab._loading = true; tab._loadErr = ''; tab._missing = false;
  if(state.listTab === 'batch:' + tab.id) renderList();
  tab._loadP = (async function(){
    try{
      const res = await fetch(CORE + '/api/import/tab/open', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ id:tab.id, path:tab.path, name:tab.name }),
      });
      let d = null;
      try{ d = await res.json(); }catch(e){ d = null; }
      if(!res.ok){
        tab._loadErr = (d && d.error) || t('io.core_status', { status: res.status });
      } else if(d && d.missing){
        tab.flows = null; tab._missing = true; tab._missingPath = d.path || tab.path; tab._loadErr = '';
      } else if(d && d.ok){
        tab.flows = Array.isArray(d.flows) ? d.flows : [];
        tab.count = Number(d.count) || tab.flows.length;
        tab.path = d.path || tab.path;
        tab.name = d.name || tab.name;
        tab._missing = false; tab._loadErr = '';
        saveFileTabs();
      } else {
        tab._loadErr = (d && d.error) || t('io.load_failed');
      }
    }catch(e){
      tab._loadErr = (e && e.message) || t('io.load_failed');
    }finally{
      tab._loading = false; tab._loadP = null;
      if(state.listTab === 'batch:' + tab.id){
        renderList();
        renderListTabs();
        updateSelCount();
        renderKindBar();
        scheduleSrvFind();
        updateFindStats();
      }
    }
    return tab;
  })();
  return tab._loadP;
}
// openMemoryFileTab 把一段文本（剪贴板 / 浏览器文件输入）挂成内存标签，不落盘、不写抓包历史。
async function openMemoryFileTab(text, name, kind){
  const s = String(text || '');
  if(!s.trim()){ toast(t('io.nothing_to_import')); return false; }
  if(!state.coreOnline){ toast(t('io.offline_import')); return false; }
  try{
    const res = await coreFetch(CORE + '/api/import/tab/open', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ text:s, name:name || t('io.import_default_name'), kind:kind || sniffImportKind(s) }),
    });
    const d = await res.json().catch(function(){ return {}; });
    if(!res.ok || !d.ok){ toast((d && d.error) || t('io.import_failed')); return false; }
    const flows = Array.isArray(d.flows) ? d.flows : [];
    fileTabs.set(d.id, { id:d.id, path:'', name:d.name || name || '', kind:d.kind || kind || '',
      memoryOnly:true, flows:flows, count:Number(d.count) || flows.length,
      _loading:false, _loadErr:'', _missing:false, _missingPath:'' });
    state.openTabs = state.openTabs || [];
    if(state.openTabs.indexOf(d.id) < 0) state.openTabs.push(d.id);
    setActiveListTab('batch:' + d.id);
    if(d.warnings && d.warnings.length) toast(t('io.degrade_warn', { n: d.warnings.length, msg: d.warnings[0] }));
    return true;
  }catch(e){ toast(t('io.import_failed_msg', { msg: coreErrText(e) })); return false; }
}

// importFlowsToHistory 把导入的会话落成一个历史批次（可像抓到的批次一样查看 / 重发 / 再导出）。
// 为什么自己造批次的 id：内核给的 id 是 har-1 / qf-1 这种按文件内序号编的，
// 反复导入同一个文件会撞 id（批次里的选中、删除、去重都按 id 认人）。
function importFlowsToHistory(flows, reason){
  const stamp = Date.now();
  const fresh = (flows || []).map((f, i) => {
    if(!f) return null;
    const cp = cloneFlowForHistory(f);
    cp.id = 'imp' + stamp + '-' + (i + 1);
    return cp;
  }).filter(f => f && (f.url || f.path));
  if(!fresh.length) return 0;

  const tsList = fresh.map(f => f.reqStartMs).filter(Boolean);
  const batch = {
    id: 'b' + stamp,
    startedAt: tsList.length ? Math.min(...tsList) : stamp,
    endedAt: stamp,
    count: fresh.length,
    reason: reason || t('io.import_reason'),
    flows: fresh,
  };
  histState.batches.unshift(batch);
  histState.batches = sanitizeBatches(histState.batches);   // 星标批次豁免 12 上限
  histState.activeId = batch.id;
  trimHistoryToQuota(batch.id);
  // 同步落 Go 权威库（幂等导入）；本地批次立即显示，失败只影响持久化。
  histApi('/import-legacy', { method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({ batches: [batch] }) }).catch(()=>{});
  if(histState.open) renderHistory();
  openBatchTab(batch.id);   // 直接切过去看导入结果，免得用户以为没反应
  return fresh.length;
}

async function setProxyType(ptype){
  const target = (ptype === 'socks5') ? 'socks5' : 'http';
  const typeLabel = target === 'socks5' ? 'Socks' : 'Web';
  try{
    let curRaw = (_menuCfg && typeof _menuCfg.proxyType === 'string') ? _menuCfg.proxyType : '';
    if(!curRaw){
      try{
        const cfg = await coreRequestJson('/api/proxy/config', { cache:'no-store' });
        if(cfg && typeof cfg.proxyType === 'string'){
          curRaw = cfg.proxyType;
          if(!_menuCfg) _menuCfg = cfg;
          else _menuCfg.proxyType = cfg.proxyType;
        }
      }catch(_){}
    }
    if(curRaw){
      const cur = (curRaw === 'socks5') ? 'socks5' : 'http';
      if(cur === target){
        toast(t('io.sys_proxy_type_already', { type: typeLabel }));
        return;
      }
    }
    const d = await coreRequestJson('/api/proxy/config', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ proxyType: target })
    });
    if(d && d.ok){
      const ptSel = $('#setProxyType');
      if(ptSel){
        ptSel.value = target;
        if(typeof qsSyncEl === 'function') qsSyncEl(ptSel);
      }
      if(_menuCfg) _menuCfg.proxyType = target;
      if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
      toast(t('io.sys_proxy_type', { type: typeLabel }));
    } else toast((d && d.error) || t('io.switch_failed'));
  }catch(e){ toast(t('io.switch_failed_msg', { msg: coreErrText(e) })); }
}

function bindMenuBar(){
  if(window.QPLAT && typeof QPLAT.isMacShell === 'function' && QPLAT.isMacShell()){
    if(window.LAYER && LAYER.regEsc){
      LAYER.regEsc({
        id: 'certModals',
        priority: 50,
        isOpen: () => {
          const qr = document.getElementById('qrDialog');
          const cd = document.getElementById('certDlg');
          return !!((qr && qr.classList.contains('show')) || (cd && cd.classList.contains('show')));
        },
        onEscape: () => {
          if(typeof closeCertQR === 'function') closeCertQR();
          if(typeof closeCertModal === 'function') closeCertModal();
        }
      });
    }
    if(typeof window.__qingInstallMacMenuStateObserver === 'function') window.__qingInstallMacMenuStateObserver();
    if(typeof window.__qingScheduleMacMenuStateSync === 'function') window.__qingScheduleMacMenuStateSync();
    return;
  }
  const bar = $('#menuBar');
  const drop = $('#menuDrop');
  // 二级、三级子菜单容器（#menuDrop 的兄弟，避免被 overflow 裁掉）
  const sub = $('#menuSub');
  const sub3 = $('#menuSub3');
  if(!bar || !drop || !sub) return;
  let curKey = null;
  let subItem = null;      // 已展开子菜单对应的菜单项定义
  let subAnchor = null;    // 已展开二级菜单对应的父项元素
  let subList = [];        // 当前二级菜单渲染的数据列表（供三级子菜单索引）
  let sub3FolderId = '';   // 当前展开的三级文件夹标识（用于原地刷新时恢复展开态）

  const placeMenuPop = (popEl, anchorEl)=>{
    if(!popEl || !anchorEl || popEl.hidden) return;
    const r = anchorEl.getBoundingClientRect();
    const sr = popEl.getBoundingClientRect();
    let x = r.right - 2, y = r.top - 5;
    if(x + sr.width > innerWidth - 6) x = Math.max(4, r.left - sr.width + 2);
    if(y + sr.height > innerHeight - 6) y = Math.max(6, innerHeight - sr.height - 6);
    popEl.style.left = x + 'px';
    popEl.style.top  = y + 'px';
  };

  const renderSubItemsHTML = (list)=>{
    return (list || []).map((s, idx) => {
      if(s && s.sep) return '<div class="md-sep"></div>';
      const cls = 'md-item' + (s.hasSub || Array.isArray(s.sub) ? ' has-sub' : '') + (s.dis ? ' dis' : '');
      const why = (s.dis && s.why) ? ` data-why="${esc(s.why)}"` : '';
      const ko = s.keepOpen ? ' data-keepopen="1"' : '';
      if(Array.isArray(s.sub)){
        return `<button class="${cls}" data-ms3="${idx}" data-fid="${esc(s.id || '')}"${why}><span class="md-lead"><span class="md-tick"></span><span>${esc(s.t)}</span></span><span class="md-tail"><span class="chev">›</span></span></button>`;
      }
      // 勾位永远占位，避免有勾/无勾的文字左边缘错位
      const tick = (s.on === true) ? '<span class="md-tick">✓</span>' : '<span class="md-tick"></span>';
      const kRaw = s.k ? (window.QPLAT ? QPLAT.formatShortcut(s.k) : s.k) : '';
      const k = kRaw ? `<span class="md-key">${esc(kRaw)}</span>` : '';
      return `<button class="${cls}" data-ms="${esc(s.id)}"${ko}${why}><span class="md-lead">${tick}<span>${esc(s.t)}</span></span>${k}</button>`;
    }).join('');
  };

  const hideSub3 = ()=>{
    sub3FolderId = '';
    if(!sub3) return;
    sub3.hidden = true;
    sub3.innerHTML = '';
    sub.querySelectorAll('.md-item.has-sub.on').forEach(b => b.classList.remove('on'));
  };

  const openSub3 = (rowEl, groupItem, opts)=>{
    if(!sub3 || !rowEl || !groupItem || !Array.isArray(groupItem.sub)){ hideSub3(); return; }
    const prevScroll = (opts && opts.preserveScroll) ? sub3.scrollTop : 0;
    sub3FolderId = groupItem.id || '';
    sub3.innerHTML = renderSubItemsHTML(groupItem.sub);
    sub3.hidden = false;
    placeMenuPop(sub3, rowEl);
    if(prevScroll > 0) sub3.scrollTop = prevScroll;
    sub.querySelectorAll('.md-item.has-sub').forEach(b => b.classList.toggle('on', b === rowEl));
  };

  let subScrollSuppressUntil = 0;
  // renderSub 渲染当前父项的子菜单（opts.preserveScroll 为真时原地保留滚动位置与三级展开态）
  const renderSub = (it, opts)=>{
    const preserve = !!(opts && opts.preserveScroll);
    const cur = (typeof it.subActive === 'function') ? it.subActive() : '';
    const paint = (list)=>{
      const prevScroll = preserve ? sub.scrollTop : 0;
      const prevFolder = preserve ? sub3FolderId : '';
      const prevSub3Scroll = (preserve && sub3 && !sub3.hidden) ? sub3.scrollTop : 0;
      const normalized = (list || []).map(s => {
        if(!s || s.sep) return s;
        return Object.assign({}, s, { on: (s.on === true || s.id === cur) });
      });
      subList = normalized;
      sub.innerHTML = renderSubItemsHTML(normalized);
      if(preserve && prevScroll > 0){
        subScrollSuppressUntil = Date.now() + 80;
        sub.scrollTop = prevScroll;
      }
      if(preserve && prevFolder){
        const fIdx = normalized.findIndex(s => s && s.id === prevFolder && Array.isArray(s.sub) && !s.dis);
        const fRow = fIdx >= 0 ? sub.querySelector(`[data-ms3="${fIdx}"]`) : null;
        if(fRow){
          openSub3(fRow, normalized[fIdx], { preserveScroll: false });
          if(prevSub3Scroll > 0 && sub3) sub3.scrollTop = prevSub3Scroll;
          return;
        }
      }
      hideSub3();
    };
    if(typeof it.subSource === 'function'){
      // 保留滚动原地刷新时跳过空列表预刷，避免列表闪烁与滚动条弹回顶部
      if(!preserve) paint(it.sub || []);
      const key = it;
      Promise.resolve()
        .then(()=> it.subSource())
        .then(list => {
          if(subItem !== key) return;      // 已被别的项接管 / 已关闭
          paint(list);
          // 异步数据撑高子菜单后重新贴边，防止超出窗口底部
          if(subAnchor && subAnchor.isConnected && !sub.hidden) placeMenuPop(sub, subAnchor);
          if(window.SUBHOVER && typeof SUBHOVER.remeasure === 'function'){
            try{ SUBHOVER.remeasure(key); }catch(e){}
          }
          if(curKey === 'debug' && typeof window.__menuBarRedraw === 'function'){
            window.__menuBarRedraw('debug', { skipSub: true });
          }
        })
        .catch(err => {
          if(subItem !== key) return;
          paint([{ id:'__err', t:t('io.read_failed_msg', { msg: (err && err.message || err) }), dis:true }]);
          if(subAnchor && subAnchor.isConnected && !sub.hidden) placeMenuPop(sub, subAnchor);
          if(window.SUBHOVER && typeof SUBHOVER.remeasure === 'function'){
            try{ SUBHOVER.remeasure(key); }catch(e){}
          }
        });
      return;
    }
    paint(it.sub || []);
  };
  const hideSub = ()=>{
    hideSub3();
    subItem = null;
    subAnchor = null;
    subList = [];
    sub.hidden = true;
    drop.querySelectorAll('.md-item.has-sub.on').forEach(b => b.classList.remove('on'));
  };
  // openSub 把子菜单贴到父项右侧（重叠 2px，消除鼠标穿越时的空档）
  const openSub = (rowEl, it)=>{
    if(!it || (!it.sub && typeof it.subSource !== 'function')){ hideSub(); return; }
    subItem = it;
    subAnchor = rowEl;
    renderSub(it);
    sub.hidden = false;
    placeMenuPop(sub, rowEl);
    drop.querySelectorAll('.md-item.has-sub').forEach(b => b.classList.toggle('on', b === rowEl));
  };

  const renderDrop = (key)=>{
    const def = MENU_DEFS[key];
    if(!def) return;
    let html = `<div class="md-head">${def.label}</div>`;
    html += def.items.map((it, i)=>{
      if(it.sep) return `<div class="md-sep"></div>`;
      const kBase = (window.QSC && typeof QSC.menuShortcut === 'function') ? QSC.menuShortcut(key, it) : (it.k || '');
      const kRaw = kBase ? (window.QPLAT ? QPLAT.formatShortcut(kBase) : kBase) : '';
      const k = kRaw ? `<span class="md-key">${kRaw}</span>` : '';
      // （需求4）：带 sub 的项是「两级菜单」的父项 —— 行尾给当前值 + › 箭头
      // （悬停/点击向右展开子菜单，见 openSub）。
      // ：sub 或 subSource 都算「有二级」；tick 是一级项自己的勾选态
      // （如「运行 / 系统代理 / 无痕模式」等带 ✓ 勾选态的一级开关项）。
      if(it.sub || typeof it.subSource === 'function'){
        const cur = (typeof it.subText === 'function') ? it.subText() : '';
        // 同上一级项：勾位永远占位，使用伪元素类 .is-dot 避免嵌套 span 干扰文案节点
        let tk = '<span class="md-tick"></span>';
        if(typeof it.dot === 'function'){
          tk = it.dot() ? '<span class="md-tick is-dot" aria-hidden="true"></span>' : '<span class="md-tick"></span>';
        } else if(typeof it.tick === 'function' && it.tick()){
          tk = '<span class="md-tick">✓</span>';
        }
        return `<button class="md-item has-sub" data-misub="${i}">`
             + `<span class="md-lead">${tk}<span>${it.t}</span></span>`
             + `<span class="md-tail">${cur ? `<span class="md-key">${cur}</span>` : ''}<span class="md-caret">›</span></span>`
             + `</button>`;
      }
      // 置灰项：仍然可点，点了只弹 why（规范要求，不用 pointer-events:none）。
      if(it.disabled){
        return `<button class="md-item dis" data-mi="${i}" data-why="${esc(it.why || '')}"><span class="md-lead"><span class="md-tick"></span><span>${it.t}</span></span>${k}</button>`;
      }
      // 2026-11-24（用户验收 #7）：勾位固定，不再让 flex 均摊。
      // 原写法把 <span class="md-tick"> 直接塞进 justify-content:space-between 的
      // 容器里 → 三个子元素（勾 / 文字 / 键位）被平均分配，勾贴最左、文字居中飘。
      // 现在统一包成 .md-lead（固定 16px 勾位 + 文字），键位仍靠右。
      // 2026-11-24（用户验收 #7）：勾位**必须永远占位**。
      // 之前只在有勾时才输出 .md-tick，导致「有勾的项文字」比「无勾的项文字」
      // 右移 12px(勾宽)+6px(gap)=18px —— 实测 spread 正是 18px。
      const tick = (typeof it.tick === 'function' && it.tick()) ? '<span class="md-tick">✓</span>' : '<span class="md-tick"></span>';
      return `<button class="md-item" data-mi="${i}"><span class="md-lead">${tick}<span>${it.t}</span></span>${k}</button>`;
    }).join('');
    drop.innerHTML = html;
    // 2026-11-05：悬停展开改由统一的 SUBHOVER 驱动（下方登记表），这里不再单独绑 mouseenter。
  };

  const openMenu = (key, btn)=>{
    curKey = key;
    if(key === 'help') refreshDocsAvailability().then(()=>{ if(curKey === 'help' && !drop.hidden) renderDrop('help'); });
    if(key === 'debug' && typeof refreshDebugRuleDots === 'function') refreshDebugRuleDots();
    renderDrop(key);
    // 定位到对应菜单按钮下方
    const r = btn.getBoundingClientRect();
    const br = bar.getBoundingClientRect();
    drop.style.left = Math.max(4, r.left - br.left) + 'px';
    drop.hidden = false;
    bar.querySelectorAll('.menuitem').forEach(b => b.classList.toggle('open', b === btn));
  };
  const closeMenu = ()=>{
    curKey = null;
    hideSub();
    drop.hidden = true;
    bar.querySelectorAll('.menuitem').forEach(b => b.classList.remove('open'));
  };

  bar.querySelectorAll('.menuitem').forEach(btn=>{
    btn.addEventListener('click', (e)=>{
      e.stopPropagation();
      const key = btn.dataset.menu;
      if(curKey === key){ closeMenu(); return; }
      openMenu(key, btn);
    });
    // 悬停时若已有菜单打开，则跟随切换（贴近原生菜单体验）
    btn.addEventListener('mouseenter', ()=>{
      if(curKey && curKey !== btn.dataset.menu) openMenu(btn.dataset.menu, btn);
    });
  });

  drop.addEventListener('click', (e)=>{
    // 两级菜单的父项：点击也展开/收起（鼠标党走 mouseenter，键盘/点击党走这里）
    const p = e.target.closest('[data-misub]');
    if(p){
      // 2026-11-10：点击父项 = 保持展开（与其它菜单同口径），展开/收起统一交给 SUBHOVER
      SUBHOVER.press(p);
      return;
    }
    const it = e.target.closest('[data-mi]');
    if(!it) return;
    const def = MENU_DEFS[curKey];
    const item = def && def.items[+it.dataset.mi];
    // 置灰项只提示原因，不关闭菜单也不执行 act
    if(item && item.disabled){
      toast(it.dataset.why || t('io.unsupported_version'));
      return;
    }
    const keepOpen = !!(item && item.keepOpen);
    const activeKey = curKey;
    if(!keepOpen) closeMenu();
    if(item && typeof item.act === 'function'){
      try{
        const ret = item.act();
        if(keepOpen){
          Promise.resolve(ret).finally(()=>{
            if(typeof menuCfgRefresh === 'function'){
              menuCfgRefresh().then(()=>{
                if(curKey === activeKey && !drop.hidden && typeof window.__menuBarRedraw === 'function'){
                  window.__menuBarRedraw(activeKey, { skipSub: true });
                }
              }).catch(()=>{});
            } else if(curKey === activeKey && !drop.hidden && typeof window.__menuBarRedraw === 'function'){
              window.__menuBarRedraw(activeKey, { skipSub: true });
            }
          });
        }
      }catch(err){ toast(t('io.op_failed_msg', { msg: err.message })); }
    }
  });

  // 2026-11-05：顶栏菜单并入统一 SUBHOVER —— 只把「开子菜单 / 收子菜单 / 关整张」暴露给驱动，
  // 不再自己绑 mouseenter/mouseleave（九组二级菜单的最后一处分歧到此收口）。
  window.__menuBarSub = {
    open: (rowEl)=>{ const def = MENU_DEFS[curKey]; if(!def) return; openSub(rowEl, def.items[+rowEl.dataset.misub]); },
    close: hideSub
  };
  window.__menuBarClose = closeMenu;
  // 2026-11-24（第 3 轮复核 §三-1）：把「按 key 重绘当前下拉」暴露出去，
  // 供 bindMenuBarCfgRefresh 在拉到新配置后调用（否则勾选态永远慢一帧）。
  // 2026-11-24（第 4 轮复核 ②）：**不能**整树重绘（renderDrop 会 drop.innerHTML=...）。
  //
  // 整树替换的后果（复核实测）：openSub 把 `.on` 加在旧父项节点上，新节点没有；
  // 而 SUBHOVER.active.item 指向已脱离文档的旧节点 ⇒ onMove 里
  // `!active.item.isConnected` 立刻 closeSub ⇒ 用户看到「二级还挂着、父项不高亮、
  // 鼠标一移过去就消失」。窗口期就是 fetch 的 12~100ms，内核忙时够得着。
  //
  // 正确做法：**原地只更新勾位与动态文案**，不替换任何节点。
  // 这样父项节点、SUBHOVER.active、二级菜单的关联全部保持不变。
  window.__menuBarRedraw = (key, opts)=>{
    if(!key || key !== curKey) return;
    const def = MENU_DEFS[key];
    if(!def) return;
    const rows = Array.from(drop.querySelectorAll('.md-item'));
    (def.items || []).forEach((it, i)=>{
      if(!it || it.sep) return;
      // 找到这一项对应的行（data-mi / data-misub 都按 index 标）
      const row = rows.find(b => b.dataset.mi === String(i) || b.dataset.misub === String(i));
      if(!row) return;
      // ① 更新勾位 / 状态点
      if(typeof it.dot === 'function'){
        const tickEl = row.querySelector('.md-tick');
        if(tickEl){
          let on = false;
          try{ on = !!it.dot(); }catch(e){ on = false; }
          tickEl.classList.toggle('is-dot', on);
          if(tickEl.textContent) tickEl.textContent = '';
        }
      } else if(typeof it.tick === 'function'){
        const tickEl = row.querySelector('.md-tick');
        if(tickEl){
          let on = false;
          try{ on = !!it.tick(); }catch(e){ on = false; }
          tickEl.classList.remove('is-dot');
          tickEl.textContent = on ? '✓' : '';
        }
      }
      // ② 更新动态文案（getter 项，如「展开/收起侧边栏」「垂直/水平布局」）
      if(typeof it.t === 'string' || (it.t !== undefined && it.t !== null)){
        const lead = row.querySelector('.md-lead');
        const labelEl = lead ? lead.querySelector(':scope > span:last-child') : null;
        if(labelEl){
          let txt = '';
          try{ txt = String(it.t == null ? '' : it.t); }catch(e){ txt = ''; }
          if(txt && labelEl.textContent !== txt) labelEl.textContent = txt;
        }
      }
      // ③ 更新二级父项行尾的「当前值」文案（subText，如「代理规则」右侧显示当前档位）。
      //    2026-11-24 自查：原来漏了这一项 ⇒ 那个值永远停在打开菜单那一刻。
      if(typeof it.subText === 'function'){
        const tail = row.querySelector('.md-tail');
        if(tail){
          let cur = '';
          try{ cur = String(it.subText() == null ? '' : it.subText()); }catch(e){ cur = ''; }
          let keyEl = tail.querySelector('.md-key');
          if(cur){
            if(!keyEl){
              keyEl = document.createElement('span');
              keyEl.className = 'md-key';
              const caret = tail.querySelector('.md-caret');
              if(caret) tail.insertBefore(keyEl, caret); else tail.appendChild(keyEl);
            }
            if(keyEl.textContent !== cur) keyEl.textContent = cur;
          } else if(keyEl){
            keyEl.remove();
          }
        }
      }
    });
    // 二级若正开着：保留滚动位置原地刷新（仅在未显式 skipSub 时刷新）
    if(!(opts && opts.skipSub) && subItem && !sub.hidden){
      try{ renderSub(subItem, { preserveScroll: true }); }catch(e){}
      if(window.SUBHOVER && typeof SUBHOVER.remeasure === 'function'){
        try{ SUBHOVER.remeasure(subItem); }catch(e){}
      }
    }
  };
  // 二级子菜单悬停展开文件夹三级菜单，滚动时收起避免定位错位
  sub.addEventListener('mouseover', (e)=>{
    const row = e.target.closest('.md-item');
    if(!row || !sub.contains(row)) return;
    if(row.classList.contains('has-sub') && !row.classList.contains('dis')){
      openSub3(row, subList[+row.dataset.ms3]);
    } else {
      hideSub3();
    }
  });
  sub.addEventListener('scroll', ()=>{
    if(Date.now() < subScrollSuppressUntil) return;
    hideSub3();
  });
  const handleSubItemClick = (e)=>{
    const grp = e.target.closest('[data-ms3]');
    if(grp){
      if(grp.classList.contains('dis')){
        toast(grp.dataset.why || t('io.unsupported_version'));
        return;
      }
      openSub3(grp, subList[+grp.dataset.ms3]);
      return;
    }
    const b = e.target.closest('[data-ms]');
    if(!b) return;
    // 子项置灰：仅提示原因，不关闭菜单（方便直接点顶部「启用」）
    if(b.classList.contains('dis')){
      toast(b.dataset.why || t('io.unsupported_version'));
      return;
    }
    const it = subItem;
    const keepOpen = b.dataset.keepopen === '1';
    const activeKey = curKey;
    if(!keepOpen) closeMenu();
    if(it && typeof it.onSub === 'function'){
      try{
        const ret = it.onSub(b.dataset.ms);
        if(keepOpen){
          Promise.resolve(ret).finally(()=>{
            if(subItem === it && !sub.hidden){
              renderSub(it, { preserveScroll: true });
            }
            if(curKey === activeKey && !drop.hidden && typeof window.__menuBarRedraw === 'function'){
              window.__menuBarRedraw(activeKey, { skipSub: true });
            }
          });
        }
      }catch(err){ toast(t('io.op_failed_msg', { msg: err.message })); }
    }
  };
  sub.addEventListener('click', handleSubItemClick);
  if(sub3) sub3.addEventListener('click', handleSubItemClick);

  if(window.LAYER && LAYER.regEsc){
    LAYER.regEsc({
      id: 'certModals',
      priority: 50,
      isOpen: () => {
        const qr = document.getElementById('qrDialog');
        const cd = document.getElementById('certDlg');
        return !!((qr && qr.classList.contains('show')) || (cd && cd.classList.contains('show')));
      },
      onEscape: () => {
        if(typeof closeCertQR === 'function') closeCertQR();
        if(typeof closeCertModal === 'function') closeCertModal();
      }
    });
  }
}
