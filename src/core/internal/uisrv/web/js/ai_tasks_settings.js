/* ==================== 定时任务====================
   任务存在 ai.json，经**既有** POST /api/ai/config 的 `tasks` 键**整表覆盖**保存
   （与 profiles 同款；只带真要改的键 ⇒ 没动过的键别传，否则会被覆盖）。
   只读字段 lastRun/lastStatus/lastError 原样回传（后端也会保留没带的旧值）。
   `dailyAt` 与 `everyMinutes` 必须给其一，否则后端 400 ⇒ 提交时**只保留当前模式那个**。
   「立即运行」= POST /api/ai/tasks/run {id}，同步返回 {status,answer,tools} | {status:error,message}。 */
function setAiTaskPayload(t){
  const o = {id: t.id || '', name: t.name || '', prompt: t.prompt || '', enabled: !!t.enabled};
  if(t.profileId) o.profileId = t.profileId;
  if(t.model) o.model = t.model;
  if(t.permission) o.permission = t.permission;
  if(t.dailyAt) o.dailyAt = t.dailyAt;
  if(t.everyMinutes && t.everyMinutes > 0) o.everyMinutes = t.everyMinutes;
  if(t.lastRun) o.lastRun = t.lastRun;
  if(t.lastStatus) o.lastStatus = t.lastStatus;
  if(t.lastError) o.lastError = t.lastError;
  return o;
}
function setAiTaskHint(text, isErr){
  const e = setAiById('setAiTaskHint'); if(!e) return;
  e.textContent = text || '';
  e.style.color = isErr ? 'var(--red)' : 'var(--fg3)';
}
function setAiTaskSched(t){
  if(t.dailyAt) return QI18N.t('ait.daily_at', { time: t.dailyAt });
  if(t.everyMinutes > 0) return QI18N.t('ait.every_min', { n: t.everyMinutes });
  return QI18N.t('ait.no_schedule');
}
function setAiTaskLastText(t){
  if(!t.lastRun) return QI18N.t('ait.last_never');
  const s = String(t.lastRun).replace('T', ' ').slice(0, 16);
  const mark = (t.lastStatus === 'ok') ? ' ✓' : (t.lastStatus === 'error' ? ' ✗' : '');
  // ：失败原因必须**可见**。
  // 原来它只挂在 last.title 上，而「内容值不许挂 title」定板后 title 被删 ⇒
  // 后台调度触发的失败（不经「立即运行」）在界面上彻底看不到。
  // 拼进可见文本（后台调度触发的失败也必须看得到）。
  // ：**不在这里截断** —— 视觉截断交给 CSS ellipsis，
  // 这样共享层取 textContent 拿到的是**完整错误**（需求②「显示对应的值」）。
  // 若在此 slice，悬停只能拿到摘要，信息仍会丢。
  if(t.lastStatus === 'error' && t.lastError){
    const err = String(t.lastError).replace(/\s+/g, ' ').trim();
    if(err) return QI18N.t('ait.last_run', { t: s, mark }) + ' ' + err;
  }
  return QI18N.t('ait.last_run', { t: s, mark });
}
function setAiTaskFillProfile(cur){
  const sel = setAiById('setAiTaskProfile'); if(!sel) return;
  sel.innerHTML = '';
  const o0 = setAiEl('option', '', QI18N.t('ait.cur_active_opt')); o0.value = '';
  sel.appendChild(o0);
  (setAiS.profiles || []).forEach(function(p){
    const o = setAiEl('option', '', p.name || p.id); o.value = p.id;
    sel.appendChild(o);
  });
  sel.value = cur || '';
  setAiTaskFillModel('');
}
function setAiTaskFillModel(cur){
  const sel = setAiById('setAiTaskModel'); if(!sel) return;
  sel.innerHTML = '';
  const o0 = setAiEl('option', '', QI18N.t('ait.ep_default_opt')); o0.value = '';
  sel.appendChild(o0);
  const pid = ((setAiById('setAiTaskProfile') || {}).value) || '';
  const p = (setAiS.profiles || []).filter(function(x){ return x.id === pid; })[0];
  const ms = (p && p.models && p.models.length) ? p.models : ((p && p.model) ? [p.model] : []);
  ms.forEach(function(m){ const o = setAiEl('option', '', m); o.value = m; sel.appendChild(o); });
  sel.value = cur || '';
}
function setAiTaskSyncRows(){
  const m = (setAiById('setAiTaskScheduleMode') || {}).value || 'daily';
  const dr = setAiById('setAiTaskDailyAtRow'), er = setAiById('setAiTaskEveryRow');
  if(dr) dr.style.display = (m === 'daily') ? 'flex' : 'none';
  if(er) er.style.display = (m === 'every') ? 'flex' : 'none';
}
function setAiTaskRender(){
  const box = setAiById('setAiTasks'); if(!box) return;
  box.innerHTML = '';
  const list = setAiS.tasks || [];
  const hint = setAiById('setAiTasksHint');
  if(hint) hint.textContent = list.length ? QI18N.t('ait.n_tasks', { n: list.length }) : '';
  if(!list.length){
    const em = setAiEl('div', 'ai-set-hint', QI18N.t('ait.empty_tasks'));
    box.appendChild(em);
    return;
  }
  list.forEach(function(t){
    const wrap = setAiEl('div', 'ai-task');
    const row = setAiEl('div', 'ai-set-row');
    const main = setAiEl('div', 'ai-set-main');
    const nm = setAiEl('div', 'ai-set-name', t.name || QI18N.t('ait.unnamed_task'));
    nm.appendChild(setAiEl('span', 'ai-set-badge ' + (t.enabled ? 'ok' : 'no'), QI18N.t(t.enabled ? 'mr.enabled' : 'ait.disabled_badge')));
    nm.appendChild(setAiEl('span', 'ai-set-badge', setAiTaskSched(t)));
    // ：prompt 单独成 span，让它先被 ellipsis 裁掉，
  // 「上次运行 + 失败原因」才不会被挤出可视区。
  const meta = setAiEl('div', 'ai-set-meta');
  // 按码点切（slice 按 UTF-16 code unit 会把 emoji 截成孤立高代理，渲染成 �）
  meta.appendChild(setAiEl('span', 'ai-set-meta-p',
    Array.from(String(t.prompt || '').replace(/\s+/g, ' ')).slice(0, 90).join('')));
    const last = setAiEl('span', '', setAiTaskLastText(t));
    last.style.color = (t.lastStatus === 'error') ? 'var(--red)' : 'var(--fg3)';
    // P3-b：内容值不许挂 title（靠共享层按截断判据接管）。
    meta.appendChild(last);
    main.appendChild(nm); main.appendChild(meta);
    const acts = setAiEl('div', 'ai-set-acts');
    const ans = setAiEl('pre', 'ai-task-ans', ''); ans.hidden = true;
    if(t.id && setAiTaskAns[t.id]){ ans.hidden = false; ans.textContent = setAiTaskAns[t.id]; }
    const bRun = setAiEl('button', 'btn sm', QI18N.t('ait.run_now')); bRun.type = 'button';
    bRun.onclick = function(){ setAiTaskRun(t.id, ans, bRun); };
    const bEdit = setAiEl('button', 'btn sm', QI18N.t('fx.edit')); bEdit.type = 'button';
    bEdit.onclick = function(){ setAiTaskOpenEditor(t.id); };
    const bDel = setAiEl('button', 'btn sm danger', QI18N.t('common.delete')); bDel.type = 'button';
    bDel.onclick = function(){ setAiTaskDelete(t.id); };
    acts.appendChild(bRun); acts.appendChild(bEdit); acts.appendChild(bDel);
    row.appendChild(main); row.appendChild(acts);
    wrap.appendChild(row); wrap.appendChild(ans);
    box.appendChild(wrap);
  });
}
function setAiTaskEditorSnapshot(){
  const val = function(id){ const e = setAiById(id); return e ? String(e.value || '') : ''; };
  return JSON.stringify({
    name: val('setAiTaskName').trim(),
    prompt: val('setAiTaskPrompt').trim(),
    mode: val('setAiTaskScheduleMode') || 'daily',
    dailyAt: val('setAiTaskDailyAt').trim(),
    every: val('setAiTaskEvery').trim(),
    profileId: val('setAiTaskProfile').trim(),
    model: val('setAiTaskModel').trim(),
    permission: val('setAiTaskPerm').trim(),
    enabled: !!(setAiById('setAiTaskEnabled') || {}).checked
  });
}
function setAiTaskEditorDirty(){
  const ed = setAiById('setAiTaskEditor');
  if(!ed || ed.hidden) return false;
  return setAiTaskEditorSnapshot() !== (setAiS.taskBaseline || '');
}
async function setAiTaskRequestCloseEditor(){
  if(setAiTaskEditorDirty()){
    const ok = await openConfirm({ text: QI18N.t('ait.discard_cfm'), okText: QI18N.t('ais.discard_edits') });
    if(!ok) return false;
  }
  setAiTaskCloseEditor();
  return true;
}
function setAiTaskOpenEditor(id){
  setAiS.taskEditingId = id || '';
  const ed = setAiById('setAiTaskEditor'); if(!ed) return;
  const t = id ? (setAiS.tasks || []).filter(function(x){ return x.id === id; })[0] : null;
  const title = setAiById('setAiTaskEditorTitle');
  if(title) title.textContent = QI18N.t(id ? 'ait.edit_task' : 'ait.new_task');
  const set = function(x, v){ const e = setAiById(x); if(e) e.value = v; };
  set('setAiTaskName', t ? (t.name || '') : '');
  set('setAiTaskPrompt', t ? (t.prompt || '') : '');
  set('setAiTaskScheduleMode', (t && t.everyMinutes > 0 && !t.dailyAt) ? 'every' : 'daily');
  set('setAiTaskDailyAt', t ? (t.dailyAt || '') : '');
  set('setAiTaskEvery', (t && t.everyMinutes) ? String(t.everyMinutes) : '');
  setAiTaskFillProfile(t ? (t.profileId || '') : '');
  setAiTaskFillModel(t ? (t.model || '') : '');
  set('setAiTaskPerm', (t && t.permission && t.permission !== 'readonly') ? t.permission : '');
  const en = setAiById('setAiTaskEnabled'); if(en) en.checked = t ? !!t.enabled : true;
  setAiTaskHint('', false);
  setAiTaskSyncRows();
  ed.hidden = false;
  aiSettingsSyncQselIn(ed);
  setAiS.taskBaseline = setAiTaskEditorSnapshot();
}
function setAiTaskCloseEditor(){
  const ed = setAiById('setAiTaskEditor'); if(ed) ed.hidden = true;
  setAiS.taskEditingId = '';
  setAiS.taskBaseline = '';
}
async function setAiTaskSubmitEditor(opts){
  const keepOpen = !!(opts && opts.close === false);
  const val = function(id){ const e = setAiById(id); return e ? e.value : ''; };
  const name = String(val('setAiTaskName')).trim();
  const prompt = String(val('setAiTaskPrompt')).trim();
  const mode = String(val('setAiTaskScheduleMode')) || 'daily';
  const dailyAt = (mode === 'daily') ? String(val('setAiTaskDailyAt')).trim() : '';
  const every = (mode === 'every') ? parseInt(String(val('setAiTaskEvery')).trim(), 10) : 0;
  const profileId = String(val('setAiTaskProfile')).trim();
  const model = String(val('setAiTaskModel')).trim();
  const permission = String(val('setAiTaskPerm')).trim();
  const enabled = !!(setAiById('setAiTaskEnabled') || {}).checked;
  if(!prompt){ setAiTaskHint(QI18N.t('ait.err_prompt_req'), true); return; }
  if(mode === 'daily' && !/^\d{2}:\d{2}$/.test(dailyAt)){ setAiTaskHint(QI18N.t('ait.err_daily_fmt'), true); return; }
  if(mode === 'every' && !(every > 0)){ setAiTaskHint(QI18N.t('ait.err_every_pos'), true); return; }
  const rec = {id: setAiS.taskEditingId || '', name: name, prompt: prompt, profileId: profileId,
               model: model, permission: permission, dailyAt: dailyAt, everyMinutes: (every > 0 ? every : 0), enabled: enabled};
  const list = (setAiS.tasks || []).slice();
  const prevIds = new Set(list.map(function(x){ return x && x.id; }));
  let hit = -1;
  if(setAiS.taskEditingId){
    for(let i = 0; i < list.length; i++){ if(list[i].id === setAiS.taskEditingId){ hit = i; break; } }
  }
  if(hit >= 0) list[hit] = Object.assign({}, list[hit], rec); else list.push(rec);
  setAiTaskHint(QI18N.t('ho.saving'), false);
  try{
    const j = await setAiPost({tasks: list.map(setAiTaskPayload)});
    setAiApplyPayload(j);
    if(keepOpen){
      if(!setAiS.taskEditingId){
        const saved = (setAiS.tasks || []).find(function(x){ return x && x.id && !prevIds.has(x.id); });
        if(saved){
          setAiS.taskEditingId = saved.id;
          const title = setAiById('setAiTaskEditorTitle'); if(title) title.textContent = QI18N.t('ait.edit_task');
        }
      }
      setAiS.taskBaseline = setAiTaskEditorSnapshot();
      setAiTaskHint(QI18N.t('fx.saved'), false);
    }else{
      setAiTaskCloseEditor();
    }
    setAiStatus(QI18N.t('ait.task_saved'), false);
    if(typeof toast === 'function') toast(QI18N.t('ait.task_saved_toast'));
  }catch(e){
    setAiTaskHint(QI18N.t('ais.save_fail', { msg: (e && e.message) || e }), true);
  }
}
async function setAiTaskDelete(id){
  if(!id) return;
  const _okDel = await openConfirm({ text: QI18N.t('ait.del_task_cfm'), okText: QI18N.t('common.delete') });
  if(!_okDel) return;
  const list = (setAiS.tasks || []).filter(function(t){ return t.id !== id; });
  setAiStatus(QI18N.t('ais.deleting'), false);
  try{
    const j = await setAiPost({tasks: list.map(setAiTaskPayload)});
    setAiApplyPayload(j);
    setAiStatus(QI18N.t('ait.task_deleted'), false);
  }catch(e){
    setAiStatus(QI18N.t('ait.task_del_fail', { msg: (e && e.message) || e }), true);
  }
}
// 只刷新任务表（不动其它表单字段 —— 运行完只想更新「上次运行」）。
async function setAiTaskRefresh(){
  try{
    const res = await fetch(CORE + '/api/ai/config', {cache: 'no-store'});
    if(!res.ok) return;
    const j = await res.json();
    setAiS.tasks = (((j && j.config) || {}).tasks || []).map(function(t){ return Object.assign({}, t); });
    setAiTaskRender();
  }catch(e){}
}
async function setAiTaskRun(id, ansEl, btn){
  if(!id){ try{ toast(QI18N.t('ait.save_before_run')); }catch(e){} return; }
  if(btn) btn.disabled = true;
  if(ansEl){ ansEl.hidden = false; ansEl.textContent = QI18N.t('ait.running'); }
  setAiStatus(QI18N.t('ait.task_running'), false);
  try{
    const res = await fetch(CORE + '/api/ai/tasks/run', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({id: id})
    });
    let j = null; try{ j = await res.json(); }catch(e){}
    if(!res.ok) throw new Error((j && (j.message || j.error)) || ('HTTP ' + res.status));
    if(j && j.status === 'ok'){
      if(ansEl) ansEl.textContent = '✓ ' + (j.answer || QI18N.t('ait.empty_answer')) + (j.tools ? ('\n' + QI18N.t('ait.tool_calls_n', { n: j.tools })) : '');
      setAiTaskAns[id] = ansEl ? ansEl.textContent : '';
      setAiStatus(QI18N.t('ait.task_done'), false);
    }else{
      const msg = (j && j.message) || QI18N.t('ait.run_fail');
      if(ansEl) ansEl.textContent = '✗ ' + msg;
      setAiTaskAns[id] = '✗ ' + msg;
      setAiStatus(QI18N.t('ait.task_run_fail', { msg }), true);
    }
  }catch(e){
    if(ansEl) ansEl.textContent = '✗ ' + ((e && e.message) || e);
    setAiTaskAns[id] = '✗ ' + ((e && e.message) || e);
    setAiStatus(QI18N.t('ait.task_run_fail', { msg: (e && e.message) || e }), true);
  }finally{
    if(btn) btn.disabled = false;
    setAiTaskRefresh();
  }
}
// 每条任务的运行结果缓存：列表重绘（运行后刷新 / 存设置 / 打开编辑）时不丢。
const setAiTaskAns = {};
// 官方搜索源下拉：首项空 = 不用官方 API（走网页抓取）；其余来自顶层 searchProviders。
function setAiRenderSearchProviders(list){
  const sel = setAiById('setAiSearchProvider'); if(!sel) return;
  const prev = sel.value || '';
  sel.innerHTML = '';
  const o0 = setAiEl('option', '', QI18N.t('ait.web_scrape_opt')); o0.value = '';
  sel.appendChild(o0);
  (list || []).forEach(function(p){
    const o = setAiEl('option', '', p.name || p.id); o.value = p.id;
    sel.appendChild(o);
  });
  sel.value = prev;
  if(typeof qsSyncEl === 'function') qsSyncEl(sel);
}
function setAiTaskRefreshLocale(){
  setAiTaskRender();
  const ed = setAiById('setAiTaskEditor');
  if(ed && !ed.hidden){
    const title = setAiById('setAiTaskEditorTitle');
    if(title) title.textContent = QI18N.t(setAiS.taskEditingId ? 'ait.edit_task' : 'ait.new_task');
    const curPf = ((setAiById('setAiTaskProfile') || {}).value) || '';
    const curMd = ((setAiById('setAiTaskModel') || {}).value) || '';
    setAiTaskFillProfile(curPf);
    setAiTaskFillModel(curMd);
    if(typeof aiSettingsSyncQselIn === 'function') aiSettingsSyncQselIn(ed);
  }
  if(setNavS.searching){
    const inp = document.getElementById('setSearchInput');
    if(inp && inp.value) setRunSearch(inp.value);
  }
}
window.setAiTaskRefreshLocale = setAiTaskRefreshLocale;
/* ==================== 设置页：左右分栏导航 + 跨分类搜索 ====================
   与 AI 设置弹窗共享同一套左侧分类导航 + 右侧分组行卡片交互模型：
   - localStorage['qing.settings.nav'] 记住上次浏览的分类 ID（默认 appearance）。
   - 输入搜索词时自动切换为跨分类汇总视图，仅展示命中项，清空后自动恢复原分类。
   - 保留 setZoneInit / initSettingsToolbar / pushSettingsGoto / consumeSettingsGoto
     外部入口，兼容既有跨窗定位（如代理认证跳转）与子窗口初始化流程。 */
const SET_NAV_KEY = 'qing.settings.nav';
const SET_AI_OPEN_KEY = 'qing.settings.aiOpen';
const SET_AI_LAST_KEY = 'qing.settings.aiLast';
const SET_NAV_IDS = [
  'appearance', 'interface', 'network', 'security', 'storage',
  'ai-models', 'ai-chat', 'ai-guard', 'ai-search', 'ai-tasks', 'ai-mcp',
  'about'
];
const setNavS = { active: 'appearance', aiOpen: false, lastAi: 'ai-models', inited: false, searching: false };

function setIsAiNav(id){ return typeof id === 'string' && id.indexOf('ai-') === 0; }
function setIsNarrowNav(){ return !!(window.matchMedia && window.matchMedia('(max-width: 559px)').matches); }

function setMotionTier(){
  const b = document.body;
  if(b && b.classList.contains('motion-reduced')) return 'reduced';
  if(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return 'reduced';
  if(b && b.classList.contains('motion-eco')) return 'eco';
  return 'full';
}

function setSyncNavIndicator(navEl, keyAttr, animate){
  if(!navEl || typeof syncTabIndicator !== 'function') return;
  const allowAnim = !!animate && setMotionTier() !== 'reduced'
    && !(document.body && document.body.classList.contains('booting'));
  try{
    syncTabIndicator(navEl, {
      variant: 'setnav',
      activeSel: '.active',
      keyAttr: keyAttr || 'data-setnav',
      animate: allowAnim
    });
  }catch(e){}
}
window.setSyncNavIndicator = setSyncNavIndicator;

let _setSubAnimTimer = 0;
function setFinishSubAnim(){
  if(_setSubAnimTimer){ clearTimeout(_setSubAnimTimer); _setSubAnimTimer = 0; }
  const nav = document.getElementById('setNav');
  if(!nav || !nav.classList.contains('is-sub-anim')) return;
  const ind = nav.querySelector(':scope > .qtab-ind');
  // 强制先锁 .still 并提交最终几何，避免 syncTabIndicator 命中 sameRect 早退时漏加 .still 导致透明度过渡闪烁。
  if(ind) ind.classList.add('still');
  setSyncNavIndicator(nav, 'data-setnav', false);
  if(ind){
    ind.classList.add('still');
    void ind.offsetWidth;
  }
  nav.classList.remove('is-sub-anim');
}
function setBeginSubAnim(){
  const nav = document.getElementById('setNav');
  if(!nav) return;
  if(_setSubAnimTimer){ clearTimeout(_setSubAnimTimer); _setSubAnimTimer = 0; }
  nav.classList.add('is-sub-anim');
  const waitMs = setMotionTier() === 'eco' ? 200 : 300;
  _setSubAnimTimer = setTimeout(setFinishSubAnim, waitMs);
}

function setSyncNavActiveUI(opts){
  const cfg = (typeof opts === 'boolean') ? { slide: opts, instant: !opts } : (opts || {});
  const nav = document.getElementById('setNav');
  const parentBtn = document.getElementById('setNavAiToggle');
  const sub = document.getElementById('setNavAiSub');
  const subbar = document.getElementById('setAiSubbar');
  const target = setNavS.active;
  const inAi = setIsAiNav(target);
  const narrow = setIsNarrowNav();
  const anchorParent = inAi && (!setNavS.aiOpen || narrow);
  const wasCollapsed = sub ? sub.classList.contains('is-collapsed') : !setNavS.aiOpen;
  const wantCollapsed = !setNavS.aiOpen;
  const subChanged = !!sub && !narrow && (wasCollapsed !== wantCollapsed);
  const tier = setMotionTier();
  const booting = !!(document.body && document.body.classList.contains('booting'));
  // 仅当新选中项位于二级容器内（展开态）或二级容器下方（如「关于」）时，才需要原位承接；
  // 选中项在上方或收起回父项「AI 设置」时，滑块可直接稳定保持或顺滑上移，无需隐藏交接。
  const targetInSub = inAi && !anchorParent;
  const targetBelowSub = target === 'about';
  const needSubAnim = subChanged && (targetInSub || targetBelowSub);
  const animateSub = needSubAnim && !cfg.instant && tier !== 'reduced' && !booting;

  if(animateSub){
    setBeginSubAnim();
  }else if(subChanged || cfg.instant){
    if(_setSubAnimTimer){ clearTimeout(_setSubAnimTimer); _setSubAnimTimer = 0; }
    if(nav) nav.classList.remove('is-sub-anim');
  }

  if(parentBtn){
    parentBtn.setAttribute('aria-expanded', setNavS.aiOpen ? 'true' : 'false');
    parentBtn.classList.toggle('active', anchorParent);
    parentBtn.classList.toggle('is-child-active', inAi && setNavS.aiOpen && !narrow);
  }
  if(sub){
    sub.classList.toggle('is-collapsed', wantCollapsed);
    sub.querySelectorAll('button').forEach(function(b){
      b.tabIndex = setNavS.aiOpen ? 0 : -1;
    });
  }
  if(nav){
    nav.querySelectorAll('[data-setnav]').forEach(function(btn){
      const id = btn.getAttribute('data-setnav');
      const on = (id === target) && !(anchorParent && setIsAiNav(id));
      btn.classList.toggle('active', on);
      btn.setAttribute('aria-selected', id === target ? 'true' : 'false');
    });
    if(!nav.classList.contains('is-sub-anim')){
      setSyncNavIndicator(nav, 'data-setnav', !!cfg.slide && (!subChanged || anchorParent));
    }
  }
  if(subbar){
    const showBar = inAi && !setNavS.searching;
    subbar.hidden = !showBar;
    let activeChip = null;
    subbar.querySelectorAll('[data-setnav]').forEach(function(btn){
      const on = btn.getAttribute('data-setnav') === target;
      btn.classList.toggle('on', on);
      btn.setAttribute('aria-selected', on ? 'true' : 'false');
      if(on) activeChip = btn;
    });
    if(showBar && activeChip && narrow){
      try{ activeChip.scrollIntoView({ inline: 'nearest', block: 'nearest' }); }catch(e){}
    }
  }
}

function setAiOpenRead(){
  try{
    const raw = localStorage.getItem(SET_AI_OPEN_KEY);
    if(raw === '1') return true;
    if(raw === '0') return false;
  }catch(e){}
  return false;
}
function setAiOpenWrite(open){
  try{ localStorage.setItem(SET_AI_OPEN_KEY, open ? '1' : '0'); }catch(e){}
}
function setAiLastRead(){
  try{
    const v = localStorage.getItem(SET_AI_LAST_KEY);
    if(setIsAiNav(v) && SET_NAV_IDS.indexOf(v) >= 0) return v;
  }catch(e){}
  return 'ai-models';
}
function setAiLastWrite(id){
  if(!setIsAiNav(id)) return;
  try{ localStorage.setItem(SET_AI_LAST_KEY, id); }catch(e){}
}
function setApplyAiSubOpen(open, opts){
  opts = opts || {};
  setNavS.aiOpen = !!open;
  if(!opts.skipSave) setAiOpenWrite(setNavS.aiOpen);
  setSyncNavActiveUI(!opts.instant);
}

function setApplyPaneMotion(pane, dir, animate){
  if(!pane) return;
  pane.classList.remove('pane-enter-down', 'pane-enter-up', 'pane-enter-fade');
  if(!animate) return;
  if(document.body && document.body.classList.contains('booting')) return;
  void pane.offsetWidth;
  const tier = setMotionTier();
  if(tier === 'reduced' || !dir){
    pane.classList.add('pane-enter-fade');
  }else{
    pane.classList.add(dir > 0 ? 'pane-enter-down' : 'pane-enter-up');
  }
}
window.setApplyPaneMotion = setApplyPaneMotion;

let _setNarrowMql = null;
const _setNarrowNavs = [];
function setApplyNarrowTips(navEl, isNarrow){
  if(!navEl) return;
  navEl.querySelectorAll('button[aria-label]').forEach(function(btn){
    const lbl = btn.getAttribute('aria-label') || '';
    if(isNarrow && lbl) btn.setAttribute('data-tip', lbl);
    else btn.removeAttribute('data-tip');
  });
}
function setSyncNarrowNavTips(navEl){
  if(!navEl) return;
  if(_setNarrowNavs.indexOf(navEl) < 0) _setNarrowNavs.push(navEl);
  if(!_setNarrowMql && window.matchMedia){
    _setNarrowMql = window.matchMedia('(max-width: 559px)');
    const onChange = function(){
      const narrow = !!_setNarrowMql.matches;
      _setNarrowNavs.forEach(function(n){
        setApplyNarrowTips(n, narrow);
      });
      setSyncNavActiveUI(false);
    };
    if(_setNarrowMql.addEventListener) _setNarrowMql.addEventListener('change', onChange);
    else if(_setNarrowMql.addListener) _setNarrowMql.addListener(onChange);
  }
  setApplyNarrowTips(navEl, !!(_setNarrowMql && _setNarrowMql.matches));
}
window.setSyncNarrowNavTips = setSyncNarrowNavTips;

function setCollectSearchText(el){
  const parts = [el.textContent || ''];
  el.querySelectorAll('[placeholder],[title],[aria-label]').forEach(function(node){
    const ph = node.getAttribute('placeholder');
    const tt = node.getAttribute('title');
    const al = node.getAttribute('aria-label');
    if(ph) parts.push(ph);
    if(tt) parts.push(tt);
    if(al) parts.push(al);
  });
  return parts.join(' ').toLowerCase();
}

function setSyncCardFirstVis(root){
  if(!root) return;
  root.querySelectorAll('.set-card').forEach(function(card){
    let firstDone = false;
    Array.prototype.slice.call(card.children || []).forEach(function(child){
      if(!child.classList || !child.classList.contains('set-item')) return;
      const hidden = child.hidden || child.classList.contains('set-s-hide');
      if(!hidden && !firstDone){
        child.classList.add('set-first-vis');
        firstDone = true;
      }else{
        child.classList.remove('set-first-vis');
      }
    });
  });
}
window.setSyncCardFirstVis = setSyncCardFirstVis;

function setSyncPaneControls(pane){
  if(!pane) return;
  try{ if(typeof qsEnhance === 'function') qsEnhance(pane); }catch(e){}
  if(typeof qsSyncEl === 'function'){
    pane.querySelectorAll('select[data-qsel]').forEach(function(sel){
      try{ qsSyncEl(sel); }catch(e){}
    });
  }
  if(pane.querySelector('#themeRow') || pane.querySelector('#surfaceRow')){
    requestAnimationFrame(function(){
      try{
        if(pane.querySelector('#themeRow') && typeof syncThemeButtons === 'function') syncThemeButtons(false);
        if(pane.querySelector('#surfaceRow') && typeof syncSurfaceRow === 'function') syncSurfaceRow(document.body.getAttribute('data-surface') || 'glass', false);
      }catch(e){}
    });
  }
}

function setNavRead(){
  try{
    const v = localStorage.getItem(SET_NAV_KEY);
    if(v && SET_NAV_IDS.indexOf(v) >= 0) return v;
  }catch(e){}
  return 'appearance';
}

function setNavWrite(id){
  try{ localStorage.setItem(SET_NAV_KEY, id); }catch(e){}
}

function setClearSearchState(){
  const content = document.getElementById('setContent');
  const nav = document.getElementById('setNav');
  const empty = document.getElementById('setSearchEmpty');
  setNavS.searching = false;
  if(nav) nav.classList.remove('is-searching');
  if(content){
    content.classList.remove('is-searching');
    content.querySelectorAll('.set-s-hide').forEach(function(el){ el.classList.remove('set-s-hide'); });
    content.querySelectorAll('.set-hit').forEach(function(el){ el.classList.remove('set-hit'); });
    setSyncCardFirstVis(content);
  }
  if(empty) empty.hidden = true;
}

async function setNavSwitch(id, opts){
  opts = opts || {};
  const target = SET_NAV_IDS.indexOf(id) >= 0 ? id : 'appearance';
  const prevIdx = SET_NAV_IDS.indexOf(setNavS.active);
  const nextIdx = SET_NAV_IDS.indexOf(target);
  const dir = (prevIdx >= 0 && nextIdx >= 0 && prevIdx !== nextIdx) ? (nextIdx - prevIdx) : 0;
  if(!opts.skipDirty && target !== setNavS.active && setIsAiNav(setNavS.active)){
    if(typeof aiSettingsGuardDirty === 'function'){
      const can = await aiSettingsGuardDirty(QI18N.t('ait.form_dirty_cfm'), QI18N.t('ais.discard_edits'));
      if(!can) return;
    }
  }
  const inp = document.getElementById('setSearchInput');
  const wasSearching = setNavS.searching;
  if(wasSearching && !opts.keepSearch){
    if(inp && inp.value){
      inp.value = '';
      if(typeof QSEARCH !== 'undefined' && QSEARCH && typeof QSEARCH.refresh === 'function'){
        try{ QSEARCH.refresh(inp); }catch(e){}
      }
    }
    setClearSearchState();
  }
  setNavS.active = target;
  if(setIsAiNav(target)){
    setNavS.lastAi = target;
    if(!opts.skipSave) setAiLastWrite(target);
    if(opts.expandParent && !setNavS.aiOpen){
      setNavS.aiOpen = true;
      if(!opts.skipSave) setAiOpenWrite(true);
    }
  }
  if(!opts.skipSave) setNavWrite(target);
  const wantAnim = !opts.instant && (dir !== 0 || wasSearching);
  setSyncNavActiveUI({ slide: !opts.instant && dir !== 0 && !wasSearching, instant: !!opts.instant });
  const content = document.getElementById('setContent');
  if(content){
    let activePane = null;
    content.querySelectorAll('[data-setpane]').forEach(function(pane){
      const match = pane.getAttribute('data-setpane') === target;
      pane.hidden = !match;
      if(match) activePane = pane;
    });
    if(!opts.keepScroll) content.scrollTop = 0;
    if(activePane){
      setSyncCardFirstVis(activePane);
      setSyncPaneControls(activePane);
      setApplyPaneMotion(activePane, dir, wantAnim);
    }
  }
  if(target === 'about' && typeof renderAboutDialog === 'function'){
    try{ renderAboutDialog(); }catch(e){}
  }else if(target === 'ai-mcp' && typeof tokRender === 'function'){
    try{ tokRender(); }catch(e){}
  }else if(setIsAiNav(target) && typeof setAiLoad === 'function' && typeof setAiS !== 'undefined' && !setAiS.cfg){
    try{ setAiLoad(); }catch(e){}
  }
}

function setRunSearch(qRaw){
  const q = String(qRaw || '').trim().toLowerCase();
  const content = document.getElementById('setContent');
  const nav = document.getElementById('setNav');
  const subbar = document.getElementById('setAiSubbar');
  const empty = document.getElementById('setSearchEmpty');
  if(!content) return;
  if(!q){
    setClearSearchState();
    setNavSwitch(setNavS.active, { skipSave: true, keepSearch: true, instant: true });
    return;
  }
  const tokens = q.split(/\s+/).filter(Boolean);
  setNavS.searching = true;
  if(nav) nav.classList.add('is-searching');
  if(subbar) subbar.hidden = true;
  content.classList.add('is-searching');
  let matchedPanes = 0;
  content.querySelectorAll('[data-setpane]').forEach(function(pane){
    const paneTitle = String(pane.getAttribute('data-setpane-title') || '').toLowerCase();
    const paneTitleHit = tokens.every(function(t){ return paneTitle.indexOf(t) >= 0; });
    let paneHits = 0;
    pane.querySelectorAll('.set-group').forEach(function(grp){
      if(grp.hidden){
        grp.classList.add('set-s-hide');
        return;
      }
      const grpTitle = String(grp.getAttribute('data-setgroup') || '').toLowerCase();
      const grpHit = paneTitleHit || tokens.every(function(t){ return (paneTitle + ' ' + grpTitle).indexOf(t) >= 0; });
      let grpHits = 0;
      const items = grp.querySelectorAll('[data-setitem]');
      if(!items.length){
        const rawOk = grpHit || tokens.every(function(t){ return (paneTitle + ' ' + setCollectSearchText(grp)).indexOf(t) >= 0; });
        grp.classList.toggle('set-s-hide', !rawOk);
        if(rawOk) paneHits++;
        return;
      }
      items.forEach(function(item){
        if(item.hidden){
          item.classList.add('set-s-hide');
          item.classList.remove('set-hit');
          return;
        }
        const combined = paneTitle + ' ' + grpTitle + ' ' + setCollectSearchText(item);
        const itemOk = tokens.every(function(t){ return combined.indexOf(t) >= 0; });
        const show = grpHit || itemOk;
        item.classList.toggle('set-s-hide', !show);
        item.classList.toggle('set-hit', itemOk && !paneTitleHit);
        if(show) grpHits++;
      });
      grp.classList.toggle('set-s-hide', grpHits === 0);
      paneHits += grpHits;
    });
    pane.hidden = (paneHits === 0);
    if(paneHits > 0){
      matchedPanes++;
      setSyncPaneControls(pane);
    }
  });
  setSyncCardFirstVis(content);
  if(empty) empty.hidden = matchedPanes > 0;
  content.scrollTop = 0;
}

function setNavBind(){
  if(setNavS.inited) return;
  const nav = document.getElementById('setNav');
  if(!nav) return;
  setNavS.inited = true;
  setSyncNarrowNavTips(nav);
  nav.addEventListener('click', function(e){
    const parentBtn = e.target && e.target.closest ? e.target.closest('#setNavAiToggle') : null;
    if(parentBtn){
      if(setIsNarrowNav()){
        if(!setIsAiNav(setNavS.active) || setNavS.searching){
          setNavSwitch(setNavS.lastAi || 'ai-models');
        }
        return;
      }
      if(!setNavS.aiOpen){
        setNavS.aiOpen = true;
        setAiOpenWrite(true);
        if(setIsAiNav(setNavS.active) && !setNavS.searching){
          setSyncNavActiveUI(true);
        }else{
          setNavSwitch(setNavS.lastAi || 'ai-models');
        }
      }else{
        setApplyAiSubOpen(false);
      }
      return;
    }
    const btn = e.target && e.target.closest ? e.target.closest('[data-setnav]') : null;
    if(!btn) return;
    setNavSwitch(btn.getAttribute('data-setnav'));
  });
  const sub = document.getElementById('setNavAiSub');
  if(sub){
    sub.addEventListener('transitionend', function(e){
      if(e.target === sub && e.propertyName === 'grid-template-rows'){
        if(nav.classList.contains('is-sub-anim')) setFinishSubAnim();
        else setSyncNavIndicator(nav, 'data-setnav', false);
      }
    });
  }
  const subbar = document.getElementById('setAiSubbar');
  if(subbar){
    subbar.addEventListener('click', function(e){
      const btn = e.target && e.target.closest ? e.target.closest('[data-setnav]') : null;
      if(!btn) return;
      setNavSwitch(btn.getAttribute('data-setnav'));
    });
  }
}

function initSettingsToolbar(){
  const inp = document.getElementById('setSearchInput');
  if(!inp || inp.dataset.setSearchBound) return;
  inp.dataset.setSearchBound = '1';
  inp.addEventListener('input', function(){ setRunSearch(inp.value); });
  inp.addEventListener('keydown', function(e){
    if(e.key === 'Escape' && inp.value){
      e.stopPropagation();
      inp.value = '';
      setRunSearch('');
    }
  });
}

function setZoneInit(){
  setNavS.aiOpen = setAiOpenRead();
  setNavS.lastAi = setAiLastRead();
  setNavBind();
  initSettingsToolbar();
  setNavSwitch(setNavRead(), { skipSave: true, instant: true });
  try{ consumeSettingsGoto(); }catch(e){}
}

(function setZoneBoot(){
  const run = function(){
    try{ setZoneInit(); }catch(e){}
    try{ watchSettingsGotoPush(); }catch(e){}
  };
  if(document.readyState === 'loading') document.addEventListener('DOMContentLoaded', run, {once:true});
  else run();
})();

// 走 localStorage 跨窗传递设置页目标选择器（如代理认证输入框），支持未开窗与已开窗两种场景。
const GOTO_PUSH_KEY = 'qing.settings.goto.push';
function pushSettingsGoto(sel){
  try{ localStorage.setItem('qing.settings.goto', sel); }catch(e){}
  // 值必须每次不同，避免同毫秒连点不触发 storage 事件。
  try{ localStorage.setItem(GOTO_PUSH_KEY, Date.now() + ':' + Math.random()); }catch(e){}
}
function watchSettingsGotoPush(){
  // 只有独立设置窗口才消费推送，避免主窗口抢先删除 goto key。
  if(!SETTINGS_WIN) return;
  window.addEventListener('storage', function(e){
    if(!e || e.key !== GOTO_PUSH_KEY) return;
    try{ consumeSettingsGoto(); }catch(err){}
  });
}
function consumeSettingsGoto(){
  let key = '';
  try{ key = localStorage.getItem('qing.settings.goto') || ''; }catch(e){}
  if(!key) return;
  try{ localStorage.removeItem('qing.settings.goto'); }catch(e){}
  const targetEl = document.querySelector(key);
  if(!targetEl) return;
  const pane = targetEl.closest ? targetEl.closest('[data-setpane]') : null;
  if(pane){
    const paneId = pane.getAttribute('data-setpane');
    if(paneId) setNavSwitch(paneId, { keepScroll: true, expandParent: setIsAiNav(paneId) });
  }
  setTimeout(function(){
    try{ targetEl.scrollIntoView({block: 'center'}); }catch(e){}
    try{
      if(targetEl.matches && targetEl.matches('input,textarea,select')) targetEl.focus();
    }catch(e){}
  }, 60);
}
/* ==================== /ai：按来源回源取完整 Flow ====================
   会话引用只带 id + batch：文件标签走 /api/import/tab/...，历史批次走 /api/history/batch/...，
   实时 / 收藏走 /api/flow/...。正文在发送前才取，既避免 localStorage 爆掉，也让重启后的
   文件标签仍然可用。取不到的不阻断发送；收藏交由后端 flowRefs 回源解析。 */
function aiFlowPick(f){
  const cut = function(v){ return v == null ? '' : String(v).slice(0, 65536); };
  return {
    id: f.id || '',
    method: f.method || '',
    url: f.url || '',
    statusCode: f.statusCode,
    statusText: f.statusText || '',
    protocol: f.protocol || '',
    reqHeaders: Array.isArray(f.reqHeaders) ? f.reqHeaders : [],
    respHeaders: Array.isArray(f.respHeaders) ? f.respHeaders : [],
    reqBody: cut(f.reqBody),
    respBody: cut(f.respBody),
    notes: Array.isArray(f.notes) ? f.notes : [],
    error: f.error || '',
    time: f.time || '',
    reqSize: f.reqSize,
    respSize: f.respSize,
    durationMs: f.durationMs
  };
}
// 返回 {flows:[内联 Flow…], missing:[取不到的 id…], aborted?:boolean}；内部失败一律降级，绝不抛给调用方。
async function aiCollectFlows(items, signal){
  const order = (items || []).filter(Boolean);
  const picked = {};
  const pending = [];
  order.forEach(function(item){
    const key = aiFlowCacheKey(item);
    if(aiS.flows[key]) picked[key] = aiS.flows[key];
    else pending.push(item);
  });
  for(let i = 0; i < pending.length; i++){
    if(signal && signal.aborted) return {flows: [], missing: [], aborted: true};
    const item = pending[i];
    const key = aiFlowCacheKey(item);
    const id = (item && item.id) || '';
    const batch = (item && item.batch) || '';
    let url = CORE + '/api/flow/' + encodeURIComponent(id);
    if(isFileTabId(batch)) url = CORE + '/api/import/tab/' + encodeURIComponent(batch) + '/flow/' + encodeURIComponent(id);
    else if(batch && !isFavTabId(batch)) url = CORE + '/api/history/batch/' + encodeURIComponent(batch) + '/flow/' + encodeURIComponent(id);
    let f = null;
    try{
      const opts = signal ? {cache: 'no-store', signal: signal} : {cache: 'no-store'};
      const res = await fetch(url, opts);
      if(res.ok){ const j = await res.json(); if(j && j.id) f = j; }
    }catch(e){
      if((signal && signal.aborted) || (e && e.name === 'AbortError')){
        return {flows: [], missing: [], aborted: true};
      }
      /* 取不到：按来源交后端 flowRefs 兜底 */
    }
    if(f){ aiS.flows[key] = f; picked[key] = f; }
  }
  if(signal && signal.aborted) return {flows: [], missing: [], aborted: true};
  const needLegacy = pending.filter(function(item){ return !picked[aiFlowCacheKey(item)] && !(item && item.batch); });
  if(needLegacy.length && typeof histGetAll === 'function'){
    let batches = null;
    try{ batches = await histGetAll(); }catch(e){ batches = null; }
    if(signal && signal.aborted) return {flows: [], missing: [], aborted: true};
    if(Array.isArray(batches)){
      const byId = {};
      batches.forEach(function(bt){
        const fs = (bt && Array.isArray(bt.flows)) ? bt.flows : [];
        fs.forEach(function(fl){ if(fl && fl.id && !byId[fl.id]) byId[fl.id] = fl; });
      });
      needLegacy.forEach(function(item){
        const key = aiFlowCacheKey(item), id = (item && item.id) || '';
        if(byId[id]){ aiS.flows[key] = byId[id]; picked[key] = byId[id]; }
      });
    }
  }
  const flows = [], missing = [];
  order.forEach(function(item){
    const key = aiFlowCacheKey(item);
    if(picked[key]) flows.push(aiFlowPick(picked[key]));
    else if(!isFavTabId(item && item.batch)) missing.push((item && item.id) || '');
  });
  return {flows: flows, missing: missing.filter(Boolean)};
}
