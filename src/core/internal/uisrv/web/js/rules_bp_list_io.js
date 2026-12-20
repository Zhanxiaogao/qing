// ---------- 导入 / 导出 ----------

// （批二）：导出范围 = 选中（文件夹含组内条目 / 条目）或整表；文件名 .config。
function bpExport(){
  const c0 = bpSelCtx();
  const fset = new Set(c0.folders || []);
  const idSet = new Set(c0.ids || []);
  const scoped = (c0.kind === 'rule' || c0.kind === 'folder' || c0.kind === 'mixed');
  const items = scoped
    ? state.bp.items.filter(b => idSet.has(b.id) || fset.has(bpFolderOf(b)))
    : state.bp.items;
  const usedFolders = new Set(fset);
  if(scoped){ items.forEach(b => { const f = bpFolderOf(b); if(f) usedFolders.add(f); }); }
  const folders = scoped ? state.bp.folders.filter(f => usedFolders.has(f)) : state.bp.folders;
  const data = { _type:'qing-breakpoints', _version: 2, folders, items };
  const nm = (scoped && (c0.folders || []).length === 1 && !(c0.ids || []).length)
    ? (String(c0.folders[0]).replace(/[\\/:*?"<>|]/g, '_') + '.config')
    : 'qing-breakpoints.config';
  qingConfigDownload(nm, data);
  toast(QI18N.t('bi.exported_n', { n: data.items.length }));
}

// （批二）：导入 = 全局导入；文件夹与条目重名一律加全角序号（首次从（1）开始）。
function bpImport(){
  qingPickConfig(async (text) => {
    let d = null;
    try{ d = JSON.parse(text); }catch(e){ toast(QI18N.t('rl.invalid_json_file')); return; }
    const items = Array.isArray(d) ? d : (d && Array.isArray(d.items) ? d.items : null);
    if(!items){ toast(QI18N.t('bi.no_bp_data')); return; }
    const srcFolders = (d && Array.isArray(d.folders)) ? d.folders.filter(x => typeof x === 'string') : [];
    const fmap = {};
    srcFolders.forEach(f2 => {
      const nm = qingUniqName(f2, x => state.bp.folders.indexOf(x) >= 0);
      fmap[f2] = nm;
      state.bp.folders.push(nm);
      state.bpOpen.add(nm);
    });
    let n = 0;
    items.forEach(it => {
      if(!it || typeof it !== 'object') return;
      const fo = String(it.folder || '');
      const folder = fo ? (fmap[fo] !== undefined ? fmap[fo] : fo) : '';
      if(folder && state.bp.folders.indexOf(folder) < 0) state.bp.folders.push(folder);
      const base = String(it.name || QI18N.t('rl.unnamed')).trim();
      state.bp.items.push({
        id: bpNewId(),
        name: qingUniqName(base, x => (state.bp.items || []).some(b => String(b.name || '') === x)),
        enabled: it.enabled !== false,
        method: it.method || 'ANY',
        urlPattern: it.urlPattern || it.pattern || '',
        matchType: it.matchType || '',
        onRequest: !!it.onRequest,
        onResponse: !!it.onResponse,
        folder,
      });
      n++;
    });
    bpRender();
    await bpSave();
    toast(n ? QI18N.t('bi.imported_n', { n: n }) : QI18N.t('bi.nothing_import'));
  });
}

// ---------- 事件绑定（列表窗口） ----------

function bindBreakpointList(){
  const rows = document.getElementById('bpRows');
  if(!rows) return;

  // 整行点击 / 复选框：用委托，避免每次渲染都重绑
  rows.onclick = async (e) => {
    const tr = e.target.closest('tr');
    if(!tr) return;

    // 文件夹行：组勾选框 = **整组启用/停用**。
    // 展开/折叠仍由双击承担（对齐重写）。
    if(tr.classList.contains('folder')){
      if(e.target.getAttribute && e.target.getAttribute('data-grp')){
        const gids = (tr.getAttribute('data-gids') || '').split(',').filter(Boolean);
        const want = e.target.checked;
        gids.forEach(id => { const b = bpFind(id); if(b) b.enabled = want; });
        bpRender();
        const ok = await bpSave(true);
        if(!ok){ gids.forEach(id => { const b = bpFind(id); if(b) b.enabled = !want; }); bpRender(); return; }
      }
      // （问题3）：文件夹行（非勾选框）= 选中该夹
      ruleListClick(rows, e, state.bpSel, state.bpSelF);
      return;
    }
    const id = tr.getAttribute('data-id');
    if(!id) return;

    const act = e.target.getAttribute && e.target.getAttribute('data-act');
    if(act === 'en'){ bpSetEnabled(id, e.target.checked); return; }
    if(act === 'req' || act === 'resp'){
      const b = bpFind(id);
      if(b){
        if(act === 'req') b.onRequest = e.target.checked; else b.onResponse = e.target.checked;
        if(!b.onRequest && !b.onResponse){
          // 两个都关掉等于这条永远不会触发，直接拦住并回滚
          e.target.checked = true;
          if(act === 'req') b.onRequest = true; else b.onResponse = true;
          toast(QI18N.t('bi.keep_one_side'));
          return;
        }
        bpSave(true);
      }
      return;
    }
    if(act === 'edit'){ openBreakpointEditor(id); return; }

    // 行本身：选择
    ruleListClick(rows, e, state.bpSel, state.bpSelF);
  };

  // （问题3）：点列表空白取消选中（规则 + 文件夹一起清）
  bindBlankDeselect(rows, () => {
    if(!state.bpSel.size && !state.bpSelF.size) return;
    state.bpSel.clear(); state.bpSelF.clear();
    ruleListPaint(rows, state.bpSel, state.bpSelF);
  });

  // 双击（对齐重写）：**文件夹行 = 展开 / 折叠该组**；规则行 = 打开编辑器。
  rows.ondblclick = (e) => {
    const tr = e.target.closest('tr');
    if(!tr) return;
    if(e.target.closest('input')) return;      // 勾选框上的双击不当作展开 / 编辑
    if(tr.classList.contains('folder')){
      const f = tr.getAttribute('data-folder') || '';
      if(state.bpOpen.has(f)){
        const finish = () => { state.bpOpen.delete(f); bpRender(); };
        if(window.QMOTION) QMOTION.collapseRows(rows, tr, finish, 40);
        else finish();
      }else{
        state.bpOpen.add(f);
        bpRender();
        if(window.QMOTION) QMOTION.revealRows(rows, f, 40);
      }
      return;
    }
    const id = tr.getAttribute('data-id');
    if(id) openBreakpointEditor(id);
  };

  // （批二）：右键按目标出四态菜单；未选中的行先选上（就地改 class，不重绘）。
  rows.oncontextmenu = (e) => {
    const tr = e.target.closest('tr');
    e.preventDefault();
    state.bpMenuBg = false;
    if(tr && tr.classList.contains('folder')){
      const f = tr.getAttribute('data-folder') || '';
      if(!state.bpSelF.has(f)){ state.bpSel.clear(); state.bpSelF.clear(); state.bpSelF.add(f); ruleListPaint(rows, state.bpSel, state.bpSelF); }
      const c0 = bpSelCtx();
      state.bpMenuId = (c0.kind === 'rule' && c0.ids.length === 1) ? c0.ids[0] : '';
      bpMenuOpen(e.clientX, e.clientY);
      return;
    }
    if(tr && tr.getAttribute('data-id')){
      const id = tr.getAttribute('data-id');
      if(!state.bpSel.has(id)){ state.bpSel.clear(); state.bpSelF.clear(); state.bpSel.add(id); ruleListPaint(rows, state.bpSel, state.bpSelF); }
      const c0 = bpSelCtx();
      state.bpMenuId = (c0.kind === 'rule' && c0.ids.length === 1) ? c0.ids[0] : '';
      bpMenuOpen(e.clientX, e.clientY);
      return;
    }
    state.bpMenuBg = true;
    state.bpMenuId = '';
    bpMenuOpen(e.clientX, e.clientY);
  };

  // 总开关
  const en = document.getElementById('bpEnabled');
  if(en) en.onchange = async () => {
    const was = state.bp.enabled === true;
    state.bp.enabled = en.checked;
    const ok = await bpSave();
    // 必须**立刻重绘** —— 列表的置灰(rwoff)与各条状态是在 bpRender 里实时判断的，
    // 少了这一步，开了总开关以后列表还是灰的（用户反馈的原话）。
    if(!ok){ state.bp.enabled = was; bpRender(); toast(QI18N.t('bp.unsaved_reverted')); return; }
    bpRender();
    toast(en.checked ? QI18N.t('bp.master_on') : QI18N.t('bp.master_off_toast'));
  };

  // 搜索
  const se = document.getElementById('bpSearch');
  if(se){
    se.value = state.bpSearch || '';
    se.oninput = () => { state.bpSearch = se.value; bpRender(); };
    const wrap = se.closest('.bpsearchwrap');
    if(wrap) wrap.onclick = () => se.focus();
    se.onkeydown = (e) => { if(e.key === 'Escape'){ se.value = ''; state.bpSearch = ''; bpRender(); se.blur(); } };
  }

  // 底部按钮
  const nw = document.getElementById('bpNew');
  if(nw) nw.onclick = () => openBreakpointEditor('');
  const bpf = document.getElementById('bpDlgFilter');
  if(bpf) bpf.onblur = () => filterValidate(bpf.value, 'bpDlgFilterErr');
  const nf = document.getElementById('bpNewFolder');
  if(nf) nf.onclick = () => bpAddFolder();
  // （对齐重写）：底栏「?」帮助按钮
  const hlp = document.getElementById('bpHelp');
  if(hlp) hlp.onclick = () => toast(QI18N.t('bi.help_toast'));
  const im = document.getElementById('bpImport');
  if(im) im.onclick = () => bpImport();
  const ex = document.getElementById('bpExport');
  if(ex) ex.onclick = () => bpExport();

  // 右键菜单项
  const menu = document.getElementById('bpMenu');
  if(menu){
    menu.onclick = (e) => {
      const mi = e.target.closest('.mi');
      if(!mi || mi.classList.contains('dis')){ if(mi && mi.dataset.why) toast(mi.dataset.why); return; }
      const act = mi.getAttribute('data-m');
      // 修 D：先量被点项的位置、且不关主菜单再展开「移动到」子菜单。
      // 原来先 bpMenuClose 再 bpMoveMenu ⇒ #bpMenu 已隐藏，rect 全 0 ⇒ 子菜单在左上角。
      if(act === 'move'){ if(window.SUBHOVER && SUBHOVER.press) SUBHOVER.press(mi); return; }
      bpMenuClose();
      if(act) bpMenuAction(act);
    };
    menu.oncontextmenu = (e) => e.preventDefault();
  }

  // 对话框
  const dl = document.getElementById('bpDlg');
  if(dl){
    dl.onclick = (e) => { if(e.target === dl) requestCloseBpDlg(); };
    document.getElementById('bpDlgX').onclick = requestCloseBpDlg;
    document.getElementById('bpDlgCancel').onclick = requestCloseBpDlg;
    document.getElementById('bpDlgOk').onclick = () => bpDlgSubmit(true);   // 保存并关
    // Ctrl+S：保存不关窗（列表页与独立详情窗同一口径）
    QSAVE.register('bpDlg', function(){
      const d = document.getElementById('bpDlg');
      return !!(d && d.classList.contains('show'));
    }, function(){ bpDlgSubmit(false); });
  }

}

// 因为 Ctrl+E 已被「编辑」占用）
function bindBreakpointKeys(){
  if(window.LAYER && LAYER.regEsc){
    LAYER.regEsc({
      id: 'bpWinEsc',
      priority: 50,
      isOpen: () => {
        if(!BREAKPOINT_WIN) return false;
        const bpDlgEl = document.getElementById('bpDlg');
        const promptEl = document.getElementById('bpPrompt');
        const pd = document.getElementById('bpPartDlg');
        const bm = document.getElementById('bpMenu');
        return !!((bpDlgEl && bpDlgEl.classList.contains('show')) ||
                  (promptEl && promptEl.classList.contains('show')) ||
                  (pd && pd.classList.contains('show')) ||
                  (bm && bm.classList.contains('show')));
      },
      onEscape: () => {
        const bpDlgEl = document.getElementById('bpDlg');
        if(bpDlgEl && bpDlgEl.classList.contains('show')){ requestCloseBpDlg(); return; }
        const promptEl = document.getElementById('bpPrompt');
        if(promptEl && promptEl.classList.contains('show')){ promptEl.classList.remove('show'); return; }
        const pd = document.getElementById('bpPartDlg');
        if(pd && pd.classList.contains('show')){ pd.classList.remove('show'); return; }
        const bm = document.getElementById('bpMenu');
        if(bm && bm.classList.contains('show')){ bpMenuClose(); return; }
      }
    });
  }
  document.addEventListener('keydown', (e) => {
    if(!BREAKPOINT_WIN) return;
    const tag = (e.target.tagName || '').toLowerCase();
    const typing = tag === 'input' || tag === 'textarea' || tag === 'select';
    if(typing) return;

    const ctrl = e.ctrlKey || e.metaKey;
    const kl = String(e.key || '').toLowerCase();
    if(ctrl && !e.shiftKey && kl === 'e'){ e.preventDefault(); bpMenuAction('edit'); return; }
    if(ctrl && !e.shiftKey && kl === 'r'){ e.preventDefault(); bpMenuAction('rename'); return; }
    if(ctrl && !e.shiftKey && kl === 'd'){ e.preventDefault(); bpMenuAction('dup'); return; }
    if(ctrl && !e.shiftKey && kl === 'm'){ e.preventDefault(); bpMenuAction('move'); return; }
    if(ctrl && !e.shiftKey && kl === 'n'){ e.preventDefault(); bpMenuAction('new'); return; }
    if(ctrl && e.shiftKey && kl === 'n'){ e.preventDefault(); bpMenuAction('newfolder'); return; }
    if(ctrl && !e.shiftKey && kl === 'i'){ e.preventDefault(); bpMenuAction('import'); return; }
    if(ctrl && e.shiftKey && kl === 'e'){ e.preventDefault(); bpMenuAction('export'); return; }
    if(ctrl && !e.shiftKey && kl === 'a'){ e.preventDefault(); bpMenuAction('selectall'); return; }
    if(ctrl && e.key === 'ArrowUp'){ e.preventDefault(); bpMenuAction('up'); return; }
    if(ctrl && e.key === 'ArrowDown'){ e.preventDefault(); bpMenuAction('down'); return; }
    if(e.key === ' '){
      const ctx = bpSelCtx();
      if(ctx.kind === 'bg') return;
      e.preventDefault();
      const targets = bpCtxRuleTargets(ctx);
      if(!targets.length){ toast(ctx.kind === 'folder' ? QI18N.t('rl.sel_folder_no_rules') : QI18N.t('rl.sel_no_rules')); return; }
      const anyOff = targets.some(b => b.enabled === false);
      bpMenuAction(anyOff ? 'enable' : 'disable');
      return;
    }
    if(e.key === 'Delete'){
      const ctx = bpSelCtx();
      if(ctx.kind !== 'bg'){ e.preventDefault(); bpMenuAction('del'); }
      return;
    }
  });
}

// bindRewriteKeys：重写窗口的列表快捷键。
// 补 —— 重写菜单里一直标着 Ctrl+E / Ctrl+R / Ctrl+D / Ctrl+N / Ctrl+Shift+N / Ctrl+I /
// Ctrl+Shift+E / Ctrl+A / Space / Delete / Esc，但**从来没绑过**（全局键在 bindQuickBar 里，
// 而 rewrite 窗口在 init 时提前 return，根本走不到）—— 与断点窗口的 bindBreakpointKeys 对齐补齐。
// 动作一律转给 rwMenuAction，与右键菜单走同一套实现，避免两处语义分叉。
// 单条上移 / 下移一位（只在**同一个文件夹内**挪动 —— 与断点列表的 bpMove 同一套语义，
// 跨文件夹跳来跳去会让人困惑）。重写是按列表顺序取第一条命中的 ⇒ **数组顺序就是优先级**，
// 所以挪完必须整份写回内核，否则界面看变了、实际生效顺序没变。
async function rwMoveOne(id, dir){
  if(!state.rulesLoaded) return;
  const i = state.rules.findIndex(r => r.id === id);
  if(i < 0) return;
  const f = rwFolderOf(state.rules[i]);
  let j = i + dir;
  while(j >= 0 && j < state.rules.length && rwFolderOf(state.rules[j]) !== f) j += dir;
  if(j < 0 || j >= state.rules.length) return;
  const t = state.rules[i];
  state.rules[i] = state.rules[j];
  state.rules[j] = t;
  renderRules();
  await syncRules();
}

function bindRewriteKeys(){
  if(window.LAYER && LAYER.regEsc){
    LAYER.regEsc({
      id: 'rwWinEsc',
      priority: 50,
      isOpen: () => !!REWRITE_WIN,
      onEscape: () => {
        const dlg = document.getElementById('reDlg');
        if(dlg && dlg.classList.contains('show')){ requestCloseRewriteEdit(); return; }
        const mk = document.getElementById('rwMenu');
        if(mk && mk.classList.contains('show')){ rwMenuClose(); return; }
        rwMenuAction('clearsel');
      }
    });
  }
  document.addEventListener('keydown', (e) => {
    if(!REWRITE_WIN) return;
    const tag = (e.target.tagName || '').toLowerCase();
    const typing = tag === 'input' || tag === 'textarea' || tag === 'select';
    if(typing) return;

    const ctrl = e.ctrlKey || e.metaKey;
    const kl = String(e.key || '').toLowerCase();
    if(ctrl && !e.shiftKey && kl === 'e'){ e.preventDefault(); rwMenuAction('edit'); return; }
    if(ctrl && !e.shiftKey && kl === 'r'){ e.preventDefault(); rwMenuAction('rename'); return; }
    if(ctrl && !e.shiftKey && kl === 'd'){ e.preventDefault(); rwMenuAction('dup'); return; }
    if(ctrl && !e.shiftKey && kl === 'n'){ e.preventDefault(); rwMenuAction('new'); return; }
    if(ctrl && e.shiftKey && kl === 'n'){ e.preventDefault(); rwMenuAction('newfolder'); return; }
    if(ctrl && !e.shiftKey && kl === 'i'){ e.preventDefault(); rwMenuAction('import'); return; }
    if(ctrl && e.shiftKey && kl === 'e'){ e.preventDefault(); rwMenuAction('export'); return; }
    if(ctrl && !e.shiftKey && kl === 'm'){ e.preventDefault(); rwMenuAction('move'); return; }
    if(ctrl && e.key === 'ArrowUp'){ e.preventDefault(); rwMenuAction('up'); return; }
    if(ctrl && e.key === 'ArrowDown'){ e.preventDefault(); rwMenuAction('down'); return; }
    if(ctrl && !e.shiftKey && kl === 'a'){ e.preventDefault(); rwMenuAction('selectall'); return; }
    if(e.key === ' '){
      const ctx = rwSelCtx();
      if(ctx.kind === 'bg') return;
      e.preventDefault();
      const targets = rwCtxRuleTargets(ctx);
      if(!targets.length){ toast(ctx.kind === 'folder' ? QI18N.t('rl.sel_folder_no_rules') : QI18N.t('rl.sel_no_rules')); return; }
      const anyOff = targets.some(r => r.enabled === false);
      rwMenuAction(anyOff ? 'enable' : 'disable');
      return;
    }
    if(e.key === 'Delete'){
      const ctx = rwSelCtx();
      if(ctx.kind !== 'bg'){ e.preventDefault(); rwMenuAction('del'); }
      return;
    }
  });
}

// ---------- 断点列表窗口启动入口 ----------

async function initBreakpointWindow(){
  // 注意：断点的 body class 由调用方在本函数之前加（见 init 分发），
  // 这里只补监听；若发现未加则先补一次，保证 bindPendingNewIntents 能认出来。
  try{ if(!document.body.classList.contains('bpwin')) document.body.classList.add('bpwin'); }catch(e){}
  // ：让「菜单 → 添加规则」在窗口已开着时也生效
  try{ bindPendingNewIntents(); }catch(e){}
  document.body.classList.add('bpwin');
  document.title = QI18N.t('bi.win_title_list');

  // 主题：优先尊重 SSR，再由内核配置校正
  applyThemeFromLocalOrSSR();
  try{ await syncThemeFromKernel(); }catch(e){}

  await bpLoad();
  // 同步内核的「启用断点」状态，让开关一进来就是真实值
  bindBreakpointList();
  bindBreakpointKeys();
  bpRender();
  hideBootMask();

  // （需求2）：从详情「拦截器」页签跳过来 → 选中 + 打开编辑对话框
  {
    const hit = interceptorOpenTake('breakpoint');
    if(hit && !bpFocusItem(hit.id)) toast(QI18N.t('bi.bp_missing'));
  }

  // 别的窗口（或另一台会话）改了断点，回到本窗口时刷新一下
  window.addEventListener('focus', async () => {
    await bpLoad(); bpRender();
    // 需求2：本窗口已开着、主窗口点了「打开」→ 回到前台时把那条定位出来
    const hit = interceptorOpenTake('breakpoint');
    if(hit && !bpFocusItem(hit.id)) toast(QI18N.t('bi.bp_missing'));
  });

  // 顶栏右键「添加断点」的传令（TTL 5 秒，防陈旧信号把对话框又弹出来）
  try{
    const nv = localStorage.getItem(BP_NEW_KEY);
    if(nv && Date.now() - Number(nv) < 5000){ localStorage.removeItem(BP_NEW_KEY); openBreakpointEditor(''); }
    bpPrefillFromSignal();
  }catch(e){}

  // （对齐 /rewrite 的做法）：跨窗口同步 —— 主界面顶栏切了总开关、
  // 或另一个窗口改了规则时，本窗口要跟着刷新。只盯 SYNC_KEY，
  // 不要搬主窗口那套 refreshUIFromServer（它会去刷主窗口的抓包状态，本窗口没有那些 DOM）。
  window.addEventListener('storage', (e)=>{
    if(!e) return;
    if(e.key === ITC_OPEN_KEY){
      const hit = interceptorOpenTake('breakpoint');
      if(hit && !bpFocusItem(hit.id)) toast(QI18N.t('bi.bp_missing'));
      return;
    }
    if(e.key !== SYNC_KEY) return;
    bpLoad().then(()=>bpRender());
  });

  if(typeof window.subscribeConfigChanges === 'function'){
    let lastRemoteTipAt = 0;
    window.subscribeConfigChanges(['breakpoint'], async function(){
      const dlg = document.getElementById('bpDlg');
      const dlgOpen = !!(dlg && dlg.classList.contains('show'));
      const dirty = dlgOpen && typeof bpFormDirty === 'function' && bpFormDirty();
      // bpLoad/bpRender 只更新后台列表数据与表格，不触碰弹窗内用户输入
      await bpLoad();
      bpRender();
      if(dirty){
        const now = Date.now();
        if(now - lastRemoteTipAt > 3000){
          lastRemoteTipAt = now;
          if(typeof toast === 'function') toast(QI18N.t('bi.bp_updated_elsewhere'));
        }
      }
    });
  }
}

/* ==================== 断点详情独立窗====================
   与重写详情窗（/rewriteedit）同构：Ctrl+S 只保存不关窗；「保存」= 保存并关窗；
   X / Esc 有未保存改动先确认；标题脏标记 *；草稿 800ms 防抖落 localStorage，重开可恢复。 */

let bpEditDirty = false;
let bpEditTitle = '';
let bpEditBaseline = '';   // 打开/保存那一刻的表单指纹
let bpEditCurrentId = '';

function setBpEditTitle(txt, dirty){
  bpEditTitle = txt || QI18N.t('bi.detail_title');
  const bar = document.querySelector('#childTitleBar .ctb-title');
  const t = (dirty ? bpEditTitle + ' *' : bpEditTitle);
  window.__reTitleDynamic = t;   // 自绘标题栏初始化时读它（与重写详情同一口径）
  if(bar) bar.textContent = t;
  // ：只有独立详情窗才动 document.title（主窗口页内对话框不能改整窗标题）
  if(BPEDIT_WIN){ try{ document.title = t + ' — qing'; }catch(e){} }
}
function syncBpEditTitle(name){ setBpEditTitle(QI18N.t('bi.edit_prefix', { name: name || QI18N.t('rl.unnamed') }), bpEditDirty); }
function setBpEditDirty(on){ bpEditDirty = !!on; setBpEditTitle(bpEditTitle, bpEditDirty); }
function bpEditRefreshLocale(){
  if(typeof BPEDIT_WIN === 'undefined' || !BPEDIT_WIN) return;
  const okBtn = document.getElementById('bpDlgOk');
  const hasId = !!(state && state.bpDlgId);
  if(okBtn) okBtn.textContent = hasId ? QI18N.t('common.save') : QI18N.t('fx.add');
  const nm = ((document.getElementById('bpDlgName') || {}).value || '').trim();
  if(hasId) syncBpEditTitle(nm);
  else setBpEditTitle(QI18N.t('bp.new_bp'), bpEditDirty);
}
window.bpEditRefreshLocale = bpEditRefreshLocale;
function bpExecRefreshLocale(){
  if(typeof BPEXEC_WIN === 'undefined' || !BPEXEC_WIN) return;
  const isResp = !!(state && state.bpExec && state.bpExec.phase === 'response');
  document.title = isResp ? QI18N.t('be.win_title_resp') : QI18N.t('be.win_title_req');
  const bar = document.querySelector('#childTitleBar .ctb-title');
  if(bar) bar.textContent = isResp ? QI18N.t('win.title.bpexecwin') : QI18N.t('win.title.bpexecwin');
  if(state && state.bpExec){
    state.bpExec.fp = '';
    bpExecRender();
  }
}
window.bpExecRefreshLocale = bpExecRefreshLocale;
// 定板：断点详情与重写详情同一口径 —— 删除跨会话草稿，脏 = 快照对比。
function bpEditSnapshot(){
  return {
    name: (document.getElementById('bpDlgName') || {}).value || '',
    method: (document.getElementById('bpDlgMethod') || {}).value || '',
    url: (document.getElementById('bpDlgUrl') || {}).value || '',
    req: !!(document.getElementById('bpDlgReq') || {}).checked,
    resp: !!(document.getElementById('bpDlgResp') || {}).checked,
  };
}
function markBpBaseline(){
  bpEditBaseline = JSON.stringify(bpEditSnapshot());
  setBpEditDirty(false);
}
function bpFormDirty(){
  if(!bpEditBaseline) return false;
  return JSON.stringify(bpEditSnapshot()) !== bpEditBaseline;
}
function syncBpDirtyTitle(){
  const d = bpFormDirty();
  if(d !== bpEditDirty) setBpEditDirty(d);
}
function doCloseBpEdit(){
  try{ if(typeof window.winFinishClose === 'function'){ window.winFinishClose(); return; } }catch(e){}
  try{ if(typeof window.winClose === 'function'){ window.winClose(); return; } }catch(e){}
  try{ if(typeof window.childWinClose === 'function'){ window.childWinClose(); return; } }catch(e){}
}
// （定板）：详情窗关闭即销毁（Go 侧 destroyOnClose）⇒ 放弃时无需回滚表单；
// 关闭入口统一走全局确认框 openConfirm。
async function requestCloseBpEdit(){
  if(!bpFormDirty()){ doCloseBpEdit(); return; }
  try{ if(typeof window.winClosePromptShown === 'function') window.winClosePromptShown(); }catch(e){}
  const ok = await openConfirm({ text: QI18N.t('common.unsaved_confirm'), okText: QI18N.t('common.discard_and_close') });
  if(ok){ doCloseBpEdit(); return; }
  try{ if(typeof window.winCancelClose === 'function') window.winCancelClose(); }catch(e){}
}
function bindBpEditClose(){
  if(!BPEDIT_WIN) return;
  // 原生 WM_CLOSE（Alt+F4 / 系统菜单 / 任务栏关闭）统一复用同一份脏确认逻辑
  window.__qingBeforeChildClose = () => {
    if(document.querySelector('#cfmDlg.show')) return;
    requestCloseBpEdit();
  };
  const btn = document.getElementById('ctbClose');
  if(btn && !btn.dataset.bpDirtyClose){
    btn.dataset.bpDirtyClose = '1';
    btn.addEventListener('click', (e)=>{
      if(!bpFormDirty()) return;         // 无改动：交给默认 winClose
      e.preventDefault(); e.stopImmediatePropagation();
      requestCloseBpEdit();
    }, true);
  }
  document.addEventListener('keydown', (e)=>{
    if(e.key !== 'Escape') return;
    if(document.querySelector('#cfmDlg.show')) return;
    e.preventDefault(); e.stopPropagation();
    requestCloseBpEdit();
  }, true);
  // Ctrl+S 交给全局 QSAVE（保存不关窗），见 initBpEditWindow 的注册
}
function bindBpEditDirty(){
  const dlg = document.getElementById('bpDlg');
  if(!dlg || dlg.dataset.bpDirtyBound) return;
  dlg.dataset.bpDirtyBound = '1';
  dlg.addEventListener('input', syncBpDirtyTitle, true);
  dlg.addEventListener('change', syncBpDirtyTitle, true);
}

async function initBpEditWindow(){
  document.body.classList.add('bpeditwin');
  setBpEditTitle(QI18N.t('bi.detail_title'), false);
  // 主题：优先尊重 SSR，再由内核配置校正
  applyThemeFromLocalOrSSR();
  try{ await syncThemeFromKernel(); }catch(e){}

  bpEditCurrentId = BPEDIT_ID;
  await bpLoad();
  const id = BPEDIT_ID;
  // ：文件夹右键「新建断点」的归属夹（一次性交接，5s TTL，消费即删）
  try{
    const raw = localStorage.getItem(BP_PRESET_FOLDER_KEY);
    if(raw){
      localStorage.removeItem(BP_PRESET_FOLDER_KEY);
      const o = JSON.parse(raw);
      if(!id && o && typeof o.folder === 'string' && (Date.now() - (o.ts || 0)) < 5000){
        state.bpDlgFolder = o.folder;
      }
    }
  }catch(e){}

  const okBtn = document.getElementById('bpDlgOk');
  if(okBtn) okBtn.textContent = id ? QI18N.t('common.save') : QI18N.t('fx.add');
  document.getElementById('bpDlgX').onclick = requestCloseBpEdit;
  document.getElementById('bpDlgCancel').onclick = requestCloseBpEdit;
  if(okBtn) okBtn.onclick = () => { bpDlgSubmit(true); };   // 保存并关窗
  bindBpEditDirty();
  bindBpEditClose();
  // ：新建窗已开着时，官方交接只是 focus、页面不重新 init
  // ⇒ 在重新获得焦点时再消费一次（归属夹 5s TTL / URL 仅在空框时填）。
  window.addEventListener('focus', ()=>{
    if(state.bpDlgId) return;
    try{
      const raw = localStorage.getItem(BP_PRESET_FOLDER_KEY);
      if(raw){
        localStorage.removeItem(BP_PRESET_FOLDER_KEY);
        const o = JSON.parse(raw);
        if(o && typeof o.folder === 'string' && (Date.now() - (o.ts || 0)) < 5000){ state.bpDlgFolder = o.folder; }
      }
    }catch(e){}
    try{
      const u = document.getElementById('bpDlgUrl');
      if(u && !String(u.value || '').trim()){
        const pv = (typeof flowPrefillApply === 'function') ? flowPrefillApply('breakpoint') : '';
        if(pv){ u.value = pv; setBpEditDirty(true); toast(QI18N.t('bp.prefilled_url')); }
      }
    }catch(e){}
  });

  // Ctrl+S：保存不关窗
  QSAVE.register('bpDlg', function(){
    const d = document.getElementById('bpDlg');
    return !!(d && d.classList.contains('show'));
  }, function(){ bpDlgSubmit(false); });

  const b = id ? bpFind(id) : null;
  if(id && !b){
    toast(QI18N.t('bi.bp_missing'));
    setBpEditTitle(QI18N.t('bi.detail_title'), false);
  }else{
    bpDlgOpen(id);
    markBpBaseline();   // 打开即基线；随后的 URL 预填会让它变成「有改动」
    setBpEditTitle(id ? QI18N.t('bi.edit_prefix', { name: b.name || QI18N.t('rl.unnamed') }) : QI18N.t('bp.new_bp'), false);
    // ：会话右键「断点」的 URL 预填（PRE_KEY，5s TTL）—— 由新窗自己消费
    if(!id){
      const pv = (typeof flowPrefillApply === 'function') ? flowPrefillApply('breakpoint') : '';
      if(pv){
        const u = document.getElementById('bpDlgUrl');
        if(u){ u.value = pv; setBpEditDirty(true); toast(QI18N.t('bp.prefilled_url')); }
      }
    }
  }
  hideBootMask();
}

// 打开断点列表窗口（主界面工具栏「断点」按钮调用）
function openBreakpointWin(){
  let ok = false;
  try{ if(typeof window.openBreakpointWindow === 'function') ok = !!window.openBreakpointWindow(); }catch(e){}
  if(!ok) toast(QI18N.t('bi.no_bp_win'));
  return ok;
}

/* ==================== 断点执行器====================
   被断点拦下的请求/响应会挂在这里等用户处置。本段同时负责：
     1. /bpexec 独立窗口的界面（tab 列表 + 请求/响应两套编辑器 + 执行/中止）
     2. 主界面的联动（轮询到有挂起项时显示「暂停」标记，并把执行器顶到前台）
   后端行为见 internal/proxy/breakpoint.go（含 60 秒超时自动放行）。 */

state.bpExec = {
  list: [],        // 当前挂起项（来自 /api/breakpoints/pending）
  curId: '',       // 正在处理的挂起项 id
  pane: 'hdr',     // 当前分页签
  drafts: {},      // id -> 本地编辑草稿
  fp: '',          // 增量渲染指纹：相同则本轮不重绘
  phase: '',       // 拆窗：本窗只管哪一类（'request' | 'response'），由 URL 决定
  done: {},        // id -> {action, at, dirty} 已处置/已超时（供查看/复制）
  syncTimer: null, // 草稿防抖写回内核的定时器
  pollTimer: null,
  lite: [],       // 主界面只用轻量列表（id + phase），不再搬整份正文
  liteCount: 0,
};

const BP_STATUS_LIST = [200,201,202,204,301,302,304,400,401,403,404,405,409,418,422,429,500,501,502,503,504];

// ---------- 增量渲染指纹 + 草稿「已修改」判定 ----------
// 指纹只含「影响用户所见」的维度：待办 id 序列（含顺序）+ 当前 tab + 当前页签 + 每条 method/url/phase。
// 不含倒计时秒数（倒计时独立 tick）⇒ 静止时指纹恒定 ⇒ 零重绘。
// ---------- 拆窗：本窗只处理 phase 与自己相符的待办 ----------
// 内核 pending 是请求+响应混在一起的；拆窗后两个窗口各取一半。
// ⚠ 草稿字典 state.bpExec.drafts 仍按 id 全量维护（响应窗也要能写草稿），
// 只有「显示与处置」这一层按 phase 过滤。
function bpListForPhase(){
  const all = state.bpExec.list || [];
  const ph = state.bpExec.phase || 'request';
  return all.filter(p => (p.phase || 'request') === ph);
}

// 本窗当前选中的待办（按 phase 过滤后再找 curId）
function bpCurPending(){
  const list = bpListForPhase();
  return list.find(p => p.id === state.bpExec.curId) || list[0] || null;
}

// ---------- 增量渲染指纹 + 草稿「已修改」判定 ----------
// 指纹只含「影响用户所见」的维度：待办 id 序列（含顺序）+ 当前 tab + 当前页签 + 每条 method/url/phase。
// 不含倒计时秒数（倒计时独立 tick）⇒ 静止时指纹恒定 ⇒ 零重绘。
function bpExecFingerprint(){
  const list = bpListForPhase();   // 拆窗：只对本窗 phase 的待办算指纹
  const parts = list.map(p => {
    const dr = state.bpExec.drafts[p.id];
    return [p.id, p.method || '', p.url || '', p.phase || '', dr ? (dr.url || '') : ''].join('\u0001');
  });
  return [state.bpExec.curId || '', state.bpExec.pane || '', parts.join('\u0002')].join('\u0003');
}

// 草稿是否被用户改过（与内核发来的原值逐字段比）
function bpDraftDirty(p, d){
  if(!p || !d) return false;
  const n = (v) => String(v == null ? '' : v);
  const hx = (arr) => (arr || []).map(kv => n(kv[0]) + '=' + n(kv[1])).join('\u0001');
  if(p.phase === 'request'){
    if(n(d.method) !== n(p.method) || n(d.url) !== n(p.url)) return true;
    if(d.bodyDirty) return true;
    if(bpHasRepl(p)) return true;
    return hx(d.reqHeaders) !== hx(p.reqHeaders);
  }
  if(n(d.statusCode) !== n(p.statusCode) || n(d.statusText) !== n(p.statusText)) return true;
  if(d.bodyDirty) return true;
  if(bpHasRepl(p)) return true;
  return hx(d.respHeaders) !== hx(p.respHeaders);
}

// 该条是否已过 60s deadline（内核已自动放行 ⇒ 此时的修改**未生效**，仅供查看/复制）
function bpIsExpired(p){
  return !!(p && p.deadlineMs && Date.now() > Number(p.deadlineMs));
}

// ---------- 草稿 ----------

function bpDraftFrom(p){
  const isReq = p.phase === 'request';
  return {
    phase: p.phase,
    method: p.method || '',
    url: p.url || '',
    reqHeaders: (p.reqHeaders || []).map(kv => [kv[0], kv[1]]),
    reqBody: p.reqBody || '',
    reqBodyType: p.reqBodyType || (isReq ? 'text' : 'text'),
    statusCode: p.statusCode || 200,
    statusText: p.statusText || '',
    respHeaders: (p.respHeaders || []).map(kv => [kv[0], kv[1]]),
    respBody: p.respBody || '',
    respBodyType: p.respBodyType || 'text',
    // ：大正文/二进制默认不内联 —— 草稿里先没有内容，用户点「加载正文」再拉。
    bodyLoaded: !!(p.phase === 'response' ? p.respBodyInline : p.reqBodyInline) ||
                (Number(p.phase === 'response' ? p.respBodySize : p.reqBodySize) || 0) === 0,
    bodyDirty: false,
    // 大正文是「点开才加载」的：加载下来的就是原值，不能因为「非空」就判成用户改过
    bodyOrig: (p.phase === 'response' ? (p.respBody || '') : (p.reqBody || '')),
    rawLoaded: false,
    rawText: '',
  };
}


function bpCurDraft(){ return state.bpExec.drafts[state.bpExec.curId] || null; }

// URL 查询参数 ↔ [][2]
function bpParseQuery(u){
  const i = String(u || '').indexOf('?');
  if(i < 0) return { base: u, qs: [] };
  const base = u.slice(0, i);
  const qs = [];
  u.slice(i + 1).split('&').forEach(kv => {
    if(!kv) return;
    const j = kv.indexOf('=');
    if(j < 0) qs.push([decodeURIComponent(kv), '']);
    else qs.push([decodeURIComponent(kv.slice(0, j)), decodeURIComponent(kv.slice(j + 1))]);
  });
  return { base, qs };
}

function bpBuildQuery(base, qs){
  const parts = qs.filter(kv => String(kv[0]).trim() !== '')
    .map(kv => encodeURIComponent(kv[0]) + '=' + encodeURIComponent(kv[1]));
  return parts.length ? (base + '?' + parts.join('&')) : base;
}

// urlencoded 体 ↔ [][2]（Form data 页签用）
function bpDecodeFormComp(s){
  const raw = String(s == null ? '' : s);
  if(typeof decodeFormComponent === 'function') return decodeFormComponent(raw, 'utf-8');
  try{ return decodeURIComponent(raw.replace(/\+/g, '%20')); }catch(e){ return raw; }
}

function bpParseForm(s){
  if(!s) return [];
  return String(s).split('&').filter(x => x !== '').map(kv => {
    const j = kv.indexOf('=');
    if(j < 0) return [bpDecodeFormComp(kv), ''];
    return [bpDecodeFormComp(kv.slice(0, j)), bpDecodeFormComp(kv.slice(j + 1))];
  });
}

function bpTryParseJSON(s){
  if(typeof s !== 'string') return null;
  const t = s.trim();
  if(!t || (t[0] !== '{' && t[0] !== '[')) return null;
  try{
    const v = JSON.parse(t);
    if(v && typeof v === 'object') return v;
  }catch(e){}
  return null;
}

function bpBuildForm(pairs){
  return pairs.filter(kv => String(kv[0]).trim() !== '')
    .map(kv => encodeURIComponent(kv[0]) + '=' + encodeURIComponent(kv[1])).join('&');
}

// ---------- 轮询 ----------

async function bpPollPending(lite){
  try{
    const r = await fetch(CORE + '/api/breakpoints/pending' + (lite ? '?lite=1' : ''));
    if(!r.ok) return;
    const d = await r.json();
    if(lite) applyBpBadge(d); else applyBpPending(d);
  }catch(e){}
}

// 主界面角标：只认「几条 / 各自阶段」，不再把整份 pending（含正文）搬回来。
// ：以前主界面也在跑完整轮询，为更新一个数字，每 1200ms 白传几 MB。
function applyBpBadge(d){
  const list = Array.isArray(d.pending) ? d.pending : [];
  const count = (typeof d.count === 'number') ? d.count : list.length;
  const before = Number(state.bpExec.liteCount) || 0;
  state.bpExec.liteCount = count;
  state.bpExec.lite = list;
  const badge = document.getElementById('bpPause');
  if(badge){
    badge.classList.toggle('show', count > 0);
    const n = badge.querySelector('.n');
    if(n) n.textContent = String(count);
  }
  if(count > 0 && before === 0){
    const hasResp = list.some(p => p.phase === 'response');
    const hasReq = list.some(p => p.phase !== 'response');
    try{
      if(hasReq && typeof window.activateBreakpointExec === 'function') window.activateBreakpointExec();
      if(hasResp && typeof window.activateBreakpointResp === 'function') window.activateBreakpointResp();
    }catch(e){}
  }
}

function applyBpPending(d){
  const list = Array.isArray(d.pending) ? d.pending : [];
  const before = state.bpExec.list.length;
  state.bpExec.list = list;

  // 给新来的项建草稿；清掉已消失项的草稿
  const ids = new Set(list.map(p => p.id));
  list.forEach(p => { if(!state.bpExec.drafts[p.id]) state.bpExec.drafts[p.id] = bpDraftFrom(p); });
  Object.keys(state.bpExec.drafts).forEach(k => { if(!ids.has(k)) delete state.bpExec.drafts[k]; });

  // 当前项没了就切到第一个
  if(!ids.has(state.bpExec.curId)) state.bpExec.curId = list.length ? list[0].id : '';

  // ---- 主界面联动：有挂起项时显示「暂停」标记，并把执行器顶到前台 ----
  if(!BREAKPOINT_WIN && !BPEXEC_WIN && !BPRES_WIN){
    const badge = document.getElementById('bpPause');
    if(badge){
      badge.classList.toggle('show', list.length > 0);
      const n = badge.querySelector('.n');
      if(n) n.textContent = String(list.length);
    }
    // 只在「从无到有」的那一刻自动顶窗口，否则用户手动最小化后每轮都会被弹回来
    if(list.length > 0 && before === 0){
      // 拆窗 +（当晚修复）：按 phase 置前对应执行器 —— 有请求开请求窗、有响应开响应窗；
      // 两类都有就都开。两个壳绑定都会在「窗口未创建」时顺手创建，不再出现「响应命中不弹窗」。
      const _hasReq = list.some(p => p.phase !== 'response');
      const _hasResp = list.some(p => p.phase === 'response');
      try{
        if(_hasReq && typeof window.activateBreakpointExec === 'function') window.activateBreakpointExec();
        if(_hasResp && typeof window.activateBreakpointResp === 'function') window.activateBreakpointResp();
      }catch(e){}
    }
    return;
  }

  bpExecRender();
}

// ---------- 执行器渲染 ----------

function bpExecRender(){
  // 修「每 600ms 全量重建 ⇒ 编辑内容/页签/光标被冲掉」：
  // 指纹 = 待办 id 序列 + 当前 tab + 当前页签 + 每条内容摘要。
  // 指纹不变 ⇒ 本轮**完全不重绘**（tabs/panes/body 都不碰），保留用户正在输入的内容与焦点。
  // ⚠ 倒计时不走这里（bpTickTimer 独立 tick），所以「不重绘」不会让倒计时停摆。
  const _fp = bpExecFingerprint();
  if(_fp === state.bpExec.fp){ return; }
  if(window.QKVOverlay) window.QKVOverlay.close(true);
  if(typeof closeBpJsonDlg === 'function') closeBpJsonDlg();
  state.bpExec.fp = _fp;
  const page = document.getElementById('bpexecPage');
  const tabs = document.getElementById('bpExecTabs');
  const panes = document.getElementById('bpExecPanes');
  const body = document.getElementById('bpExecBody');
  const methodEl = document.getElementById('bpExecMethod');
  const urlEl = document.getElementById('bpExecUrl');
  const noteEl = document.getElementById('bpExecNote');
  const cntEl = document.getElementById('bpExecCount');
  if(!tabs) return;

  const list = bpListForPhase();   // 拆窗：只处理本窗 phase
  if(cntEl) cntEl.textContent = String(list.length);
  const empty = !list.length;
  if(page) page.classList.toggle('bp-empty', empty);

  if(empty){
    // （用户需求）：无待办时整块编辑区收起，不再留空的倒计时胶囊 / 一排点不动的按钮。
    tabs.innerHTML = '';
    panes.innerHTML = '';
    body.innerHTML = '<div class="bpexec-empty">' + esc(QI18N.t('bi.no_pending_side', { side: state.bpExec.phase === 'response' ? QI18N.t('col.resp') : QI18N.t('col.req') })) + '<span class="sub">' + esc(QI18N.t('bi.no_pending_sub', { side: state.bpExec.phase === 'response' ? QI18N.t('col.resp') : QI18N.t('col.req') })) + '</span></div>';
    if(methodEl){ methodEl.textContent = ''; methodEl.className = 'm'; }
    if(urlEl) urlEl.textContent = '';
    if(noteEl) noteEl.textContent = '';
    bpSetActionsEnabled(false, null);
    return;
  }

  // 左侧待办列表：一行 = 一条待办（方法 + URL），已修改/超时/还原都收进行内。
  tabs.innerHTML = list.map((p) => {
    const short = (() => { try{ const u = new URL(p.url); return u.pathname + (u.search || ''); }catch(e){ return p.url || ''; } })();
    const _dr = state.bpExec.drafts[p.id];
    const _dirty = bpDraftDirty(p, _dr);
    const _exp = bpIsExpired(p);
    return `<div class="bptab bprow ${(bpCurPending() || {}).id === p.id ? 'on' : ''}${_dirty ? ' dirty' : ''}"
      data-id="${bpEsc(p.id)}">
      <span class="pm m ${bpEsc(methodClass(p.method || ''))}">${bpEsc(p.method || '')}</span>
      <span class="bpurl">${bpEsc(short)}</span>
      ${_dirty ? `<span class="bpdirty" title="${_exp ? QI18N.t('bi.dirty_exp_tip') : QI18N.t('bi.dirty_tip')}">${_exp ? QI18N.t('bi.timeout_badge') : QI18N.t('bi.dirty_badge')}</span>` : ''}
      ${_dirty ? `<span class="bpreset" data-tip="${esc(QI18N.t('bi.revert_tip'))}">${esc(QI18N.t('fa.restore'))}</span>` : ''}
    </div>`;
  }).join('');

  const p = bpCurPending();
  const d = bpCurDraft();
  if(!p || !d){
    // 防御：list 非空时正常不会走到这里（curId 会落到一条）
    panes.innerHTML = '';
    body.innerHTML = '<div class="bpexec-empty">' + esc(QI18N.t('bi.loading_pending')) + '</div>';
    bpSetActionsEnabled(false, null);
    return;
  }

  bpSetActionsEnabled(true, p);
  const m = String(d.method || p.method || '').toUpperCase();
  methodEl.textContent = m || '—';
  methodEl.className = m ? ('m ' + methodClass(m)) : 'm';
  urlEl.textContent = d.url || p.url || '';
  let np = null; try{ np = new URL(d.url || p.url); }catch(e){}
  noteEl.innerHTML = (p.ruleName ? '<span class="hit">' + esc(QI18N.t('bi.hit_bp', { name: p.ruleName })) + '</span>　' : '')
    + bpEsc(np ? np.host : (p.host || '')) + '　' + esc(QI18N.t('bi.stage_lbl')) + esc(p.phase === 'request' ? QI18N.t('bi.phase_req') : QI18N.t('bi.phase_resp'))
    + (bpDraftDirty(p, d) ? (bpIsExpired(p) ? '　<span class="dirty">' + esc(QI18N.t('bi.dirty_exp_inline')) + '</span>' : '　<span class="dirty">' + esc(QI18N.t('bi.dirty_inline')) + '</span>') : '');

  // 非文本正文（图片/表单/二进制）额外给一个「原文」页签：让用户还能看到整段报文长什么样。
  const _rawOk = ['multipart','image','binary'].indexOf(bpKindOf(p)) >= 0;
  const _rawTab = _rawOk ? `<div class="bppane ${state.bpExec.pane === 'raw' ? 'on' : ''}" data-p="raw">${esc(QI18N.t('ma.view_raw'))}</div>` : '';
  if(p.phase === 'request'){
    panes.innerHTML = `
      <div class="bppane ${state.bpExec.pane === 'param' ? 'on' : ''}" data-p="param">${esc(QI18N.t('fa.tab_query'))}</div>
      <div class="bppane ${state.bpExec.pane === 'hdr' ? 'on' : ''}" data-p="hdr">${esc(QI18N.t('ds.tab_cnt_headers', { n: (d.reqHeaders || []).length }))}</div>
      <div class="bppane ${state.bpExec.pane === 'body' ? 'on' : ''}" data-p="body">${esc(QI18N.t('fl.find_req_body'))}</div>` + _rawTab;
  }else{
    panes.innerHTML = `
      <div class="bppane ${state.bpExec.pane === 'stat' ? 'on' : ''}" data-p="stat">${esc(QI18N.t('fl.find_status'))}</div>
      <div class="bppane ${state.bpExec.pane === 'hdr' ? 'on' : ''}" data-p="hdr">${esc(QI18N.t('ds.tab_cnt_resp_headers', { n: (d.respHeaders || []).length }))}</div>
      <div class="bppane ${state.bpExec.pane === 'body' ? 'on' : ''}" data-p="body">${esc(QI18N.t('fl.find_resp_body'))}</div>` + _rawTab;
  }

  // 阶段切换后如果当前页签在新阶段不存在，回到第一个
  const valid = p.phase === 'request' ? ['param','hdr','body'] : ['stat','hdr','body'];
  if(_rawOk) valid.push('raw');
  if(valid.indexOf(state.bpExec.pane) < 0) state.bpExec.pane = valid[0];

  bpRevokeImages();
  body.innerHTML = bpPaneHTML(p, d);
  bpFillImages(body);
  qsEnhance(body);            // 统一下拉：断点执行器里的正文类型/状态码下拉
  if(typeof EDX === 'object') EDX.autoBp();
  // 先尝试 CM6 接管，未接管时再走 codeHLFor 回退，避免创建透明底外层冻结旧主题色。
  const _taBody = document.getElementById('bpBodyEdit');
  if(_taBody && _taBody.dataset.cm !== '1'){
    codeHLFor(_taBody, function(){
      const s = document.getElementById('bpBodyType');
      const v = s ? s.value : 'text';
      if(v === 'json') return 'json';
      if(v === 'html') return 'html';
      if(v === 'xml') return 'xml';
      if(v === 'none') return 'plain';
      return pickLang('', _taBody.value, '');
    });
  }
  bpTickTimer();
}

function bpPaneHTML(p, d){
  if(state.bpExec.pane === 'raw'){ return bpRawPaneHTML(p, d); }
  if(p.phase === 'request'){
    if(state.bpExec.pane === 'param'){
      const { base, qs } = bpParseQuery(d.url || '');
      const rows = qs.length ? qs : [['','']];
      return `<div class="bpexec-hint">${esc(QI18N.t('bi.query_hint'))}</div>`
        + `<table class="kvt" data-kv="query"><tbody>`
        + rows.map((kv, i) => bpKvRowHTML(kv, i)).join('')
        + `</tbody></table>`;
    }
    if(state.bpExec.pane === 'hdr'){
      const rows = (d.reqHeaders && d.reqHeaders.length) ? d.reqHeaders : [['','']];
      return `<table class="kvt" data-kv="reqhdr"><tbody>`
        + rows.map((kv, i) => bpKvRowHTML(kv, i)).join('')
        + `</tbody></table>`;
    }
    return bpBodyPaneHTML(p, d);
  }

  // ---- 响应 ----
  if(state.bpExec.pane === 'stat'){
    const cur = d.statusCode || 200;
    const custom = BP_STATUS_LIST.indexOf(cur) < 0;
    return `<div class="bp-stat-row">
        <select data-qsel class="bpsel bp-stat-sel" id="bpStatSel">
          ${BP_STATUS_LIST.map(s => `<option value="${s}"${s===cur?' selected':''}>${s} ${bpEsc(bpStatusText(s))}</option>`).join('')}
          <option value="custom"${custom?' selected':''}>${esc(QI18N.t('common.custom'))}…</option>
        </select>
        <input class="bpinput bp-stat-custom" id="bpStatCustom" placeholder="100~599"
               value="${custom ? cur : ''}" ${custom ? '' : 'disabled'}>
      </div>
      <div class="bpexec-hint">${esc(QI18N.t('bi.status_hint'))}</div>`;
  }
  if(state.bpExec.pane === 'hdr'){
    const rows = (d.respHeaders && d.respHeaders.length) ? d.respHeaders : [['','']];
    return `<div class="bpexec-hint">${esc(QI18N.t('bi.resp_hdr_hint'))}</div>`
      + `<table class="kvt" data-kv="resphdr"><tbody>`
      + rows.map((kv, i) => bpKvRowHTML(kv, i)).join('')
      + `</tbody></table>`;
  }
  return bpBodyPaneHTML(p, d);
}

function bpStatusText(code){
  const m = {200:'OK',201:'Created',202:'Accepted',204:'No Content',301:'Moved Permanently',
    302:'Found',304:'Not Modified',400:'Bad Request',401:'Unauthorized',403:'Forbidden',
    404:'Not Found',405:'Method Not Allowed',409:'Conflict',418:"I'm a teapot",
    422:'Unprocessable Entity',429:'Too Many Requests',500:'Internal Server Error',
    501:'Not Implemented',502:'Bad Gateway',503:'Service Unavailable',504:'Gateway Timeout'};
  return m[code] || '';
}

function bpKvRowHTML(kv, i, kind){
  const valStr = kv[1] || '';
  const valCell = kind === 'reqform'
    ? `<td class="kvt-valcell"><div class="kvt-valwrap"><input data-kv-v placeholder="${esc(QI18N.t('bi.val_ph'))}" value="${bpEsc(valStr)}">`
      + `<button type="button" class="kvt-json-btn" data-bp-json="1" data-tip="${esc(QI18N.t('bi.json_fmt_tip'))}"${bpTryParseJSON(valStr) ? '' : ' hidden'}>JSON</button>`
      + `</div></td>`
    : `<td><input data-kv-v placeholder="${esc(QI18N.t('bi.val_ph'))}" value="${bpEsc(valStr)}"></td>`;
  return `<tr data-i="${i}">
    <td class="k"><input data-kv-k placeholder="${esc(QI18N.t('wp.name_label'))}" value="${bpEsc(kv[0] || '')}"></td>
    ${valCell}
    <td class="d"><span class="del" data-tip="${esc(QI18N.t('re.del_row'))}">${qSvg('ic_action_remove')}</span></td>
  </tr>`;
}

function bpFormHTML(formText, tag){
  const rows = bpParseForm(formText);
  const list = rows.length ? rows : [['','']];
  return `<div class="bpexec-hint">${esc(QI18N.t('bi.form_hint'))}</div>`
    + `<table class="kvt" data-kv="${tag}"><tbody>`
    + list.map((kv, i) => bpKvRowHTML(kv, i, tag)).join('')
    + `</tbody></table>`;
}
