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
  if(t.dailyAt) return '每日 ' + t.dailyAt;
  if(t.everyMinutes > 0) return '每 ' + t.everyMinutes + ' 分钟';
  return '（未设排期）';
}
function setAiTaskLastText(t){
  if(!t.lastRun) return '上次：未运行';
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
    if(err) return '上次 ' + s + mark + ' ' + err;
  }
  return '上次 ' + s + mark;
}
function setAiTaskFillProfile(cur){
  const sel = setAiById('setAiTaskProfile'); if(!sel) return;
  sel.innerHTML = '';
  const o0 = setAiEl('option', '', '（当前激活）'); o0.value = '';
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
  const o0 = setAiEl('option', '', '（接入点默认）'); o0.value = '';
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
  if(hint) hint.textContent = list.length ? ('共 ' + list.length + ' 个任务') : '';
  if(!list.length){
    const em = setAiEl('div', 'ai-set-hint', '暂无定时任务，点下方「新增任务」添加。');
    box.appendChild(em);
    return;
  }
  list.forEach(function(t){
    const wrap = setAiEl('div', 'ai-task');
    const row = setAiEl('div', 'ai-set-row');
    const main = setAiEl('div', 'ai-set-main');
    const nm = setAiEl('div', 'ai-set-name', t.name || '(未命名任务)');
    nm.appendChild(setAiEl('span', 'ai-set-badge ' + (t.enabled ? 'ok' : 'no'), t.enabled ? '已启用' : '已停用'));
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
    const bRun = setAiEl('button', 'btn sm', '立即运行'); bRun.type = 'button';
    bRun.onclick = function(){ setAiTaskRun(t.id, ans, bRun); };
    const bEdit = setAiEl('button', 'btn sm', '编辑'); bEdit.type = 'button';
    bEdit.onclick = function(){ setAiTaskOpenEditor(t.id); };
    const bDel = setAiEl('button', 'btn sm danger', '删除'); bDel.type = 'button';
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
    const ok = await openConfirm({ text: '定时任务有未保存的改动，确定放弃？', okText: '放弃修改' });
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
  if(title) title.textContent = id ? '编辑任务' : '新增任务';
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
  if(!prompt){ setAiTaskHint('提示词必填', true); return; }
  if(mode === 'daily' && !/^\d{2}:\d{2}$/.test(dailyAt)){ setAiTaskHint('时间需为 HH:MM', true); return; }
  if(mode === 'every' && !(every > 0)){ setAiTaskHint('间隔需为正整数分钟', true); return; }
  const rec = {id: setAiS.taskEditingId || '', name: name, prompt: prompt, profileId: profileId,
               model: model, permission: permission, dailyAt: dailyAt, everyMinutes: (every > 0 ? every : 0), enabled: enabled};
  const list = (setAiS.tasks || []).slice();
  const prevIds = new Set(list.map(function(x){ return x && x.id; }));
  let hit = -1;
  if(setAiS.taskEditingId){
    for(let i = 0; i < list.length; i++){ if(list[i].id === setAiS.taskEditingId){ hit = i; break; } }
  }
  if(hit >= 0) list[hit] = Object.assign({}, list[hit], rec); else list.push(rec);
  setAiTaskHint('保存中…', false);
  try{
    const j = await setAiPost({tasks: list.map(setAiTaskPayload)});
    setAiApplyPayload(j);
    if(keepOpen){
      if(!setAiS.taskEditingId){
        const saved = (setAiS.tasks || []).find(function(x){ return x && x.id && !prevIds.has(x.id); });
        if(saved){
          setAiS.taskEditingId = saved.id;
          const title = setAiById('setAiTaskEditorTitle'); if(title) title.textContent = '编辑任务';
        }
      }
      setAiS.taskBaseline = setAiTaskEditorSnapshot();
      setAiTaskHint('已保存', false);
    }else{
      setAiTaskCloseEditor();
    }
    setAiStatus('已保存任务', false);
    if(typeof toast === 'function') toast('已保存定时任务');
  }catch(e){
    setAiTaskHint('保存失败：' + ((e && e.message) || e), true);
  }
}
async function setAiTaskDelete(id){
  if(!id) return;
  const _okDel = await openConfirm({ text: '确定删除这个定时任务？', okText: '删除' });
  if(!_okDel) return;
  const list = (setAiS.tasks || []).filter(function(t){ return t.id !== id; });
  setAiStatus('删除中…', false);
  try{
    const j = await setAiPost({tasks: list.map(setAiTaskPayload)});
    setAiApplyPayload(j);
    setAiStatus('已删除任务', false);
  }catch(e){
    setAiStatus('删除任务失败：' + ((e && e.message) || e), true);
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
  if(!id){ try{ toast('请先保存任务再运行'); }catch(e){} return; }
  if(btn) btn.disabled = true;
  if(ansEl){ ansEl.hidden = false; ansEl.textContent = '运行中…'; }
  setAiStatus('任务运行中…', false);
  try{
    const res = await fetch(CORE + '/api/ai/tasks/run', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({id: id})
    });
    let j = null; try{ j = await res.json(); }catch(e){}
    if(!res.ok) throw new Error((j && (j.message || j.error)) || ('HTTP ' + res.status));
    if(j && j.status === 'ok'){
      if(ansEl) ansEl.textContent = '✓ ' + (j.answer || '（空回答）') + (j.tools ? ('\n[工具调用 ' + j.tools + ' 次]') : '');
      setAiTaskAns[id] = ansEl ? ansEl.textContent : '';
      setAiStatus('任务已运行', false);
    }else{
      const msg = (j && j.message) || '运行失败';
      if(ansEl) ansEl.textContent = '✗ ' + msg;
      setAiTaskAns[id] = '✗ ' + msg;
      setAiStatus('任务运行失败：' + msg, true);
    }
  }catch(e){
    if(ansEl) ansEl.textContent = '✗ ' + ((e && e.message) || e);
    setAiTaskAns[id] = '✗ ' + ((e && e.message) || e);
    setAiStatus('任务运行失败：' + ((e && e.message) || e), true);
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
  sel.innerHTML = '';
  const o0 = setAiEl('option', '', '（不用官方 API，走网页抓取）'); o0.value = '';
  sel.appendChild(o0);
  (list || []).forEach(function(p){
    const o = setAiEl('option', '', p.name || p.id); o.value = p.id;
    sel.appendChild(o);
  });
}
/* ==================== 设置抽屉：顶层分区可折叠====================
   用户口径（已拍板）：**独立折叠、可多开**（非手风琴）· **记住展开状态** · **只折顶层分区**。
   状态：localStorage['qing.settings.zones'] = **已收起**的标识数组；无记录（首次）= 全部收起；
        标识优先用分区 id，否则用标题文本（`nm:主题`）—— 不用位置索引。
   实现：**不改任何设置项 id/name/事件绑定**；只在标题行加 caret + role/aria，
        并给分区容器挂 `.zonefold-closed`（正文由 CSS 隐藏，见该规则注释）。 */
const SET_ZONES_KEY = 'qing.settings.zones';
const setZoneS = { collapsed: [], zones: [], inited: false };

function setZoneDirectChild(el, sel){
  const kids = el.children || [];
  for(let i = 0; i < kids.length; i++){ if(kids[i].matches && kids[i].matches(sel)) return kids[i]; }
  return null;
}
function setZoneKey(zone){
  if(zone.id) return '#' + zone.id;
  const nm = zone.querySelector('.set-zone-name');
  if(nm && nm.textContent.trim()) return 'nm:' + nm.textContent.trim();
  const h = setZoneDirectChild(zone, 'h4');
  if(h && h.textContent.trim()) return 'nm:' + h.textContent.trim();
  return '';
}
// 顶层分区 → 它的标题行（.set-zone 取直接子 .set-zone-head；.section 取直接 h4）；无标题返回 null
function setZoneHeadOf(zone){
  if(!zone.classList) return null;
  if(zone.classList.contains('set-zone')) return setZoneDirectChild(zone, '.set-zone-head');
  if(zone.classList.contains('section')) return setZoneDirectChild(zone, 'h4');
  return null;
}
function setZoneRead(){
  try{
    const raw = localStorage.getItem(SET_ZONES_KEY);
    if(raw === null) return null;                       // 无记录 ⇒ 首次
    const arr = JSON.parse(raw);
    return Array.isArray(arr) ? arr.map(String) : null;
  }catch(e){ return null; }
}
function setZoneWrite(list){
  try{ localStorage.setItem(SET_ZONES_KEY, JSON.stringify(list || [])); }catch(e){}
}
function setZoneBodyWrap(zone, head){
  let wrap = setZoneDirectChild(zone, '.zonefold-body');
  if(wrap) return wrap;
  const kids = Array.prototype.slice.call(zone.children || []).filter(function(el){ return el !== head; });
  if(!kids.length) return null;
  wrap = document.createElement('div');
  wrap.className = 'zonefold-body';
  kids.forEach(function(k){ wrap.appendChild(k); });
  zone.appendChild(wrap);
  return wrap;
}
function setZoneSetCollapsed(zone, head, collapsed, animate){
  const wantClose = !!collapsed;
  head.setAttribute('aria-expanded', wantClose ? 'false' : 'true');
  const c = head.querySelector('.zonefold-caret');
  if(c) c.textContent = '▸';
  if(!animate || !window.QMOTION){
    zone.classList.remove('zonefold-closing');
    zone.classList.toggle('zonefold-closed', wantClose);
    const wrap = setZoneDirectChild(zone, '.zonefold-body');
    if(wrap) wrap.removeAttribute('style');
    return;
  }
  const wrap = setZoneBodyWrap(zone, head);
  if(!wrap){
    zone.classList.remove('zonefold-closing');
    zone.classList.toggle('zonefold-closed', wantClose);
    return;
  }
  if(wantClose){
    zone.classList.add('zonefold-closing');
    QMOTION.animateHeight(wrap, false, {
      maxHeight: 2600,
      onAfterCollapse: function(){
        zone.classList.remove('zonefold-closing');
        zone.classList.add('zonefold-closed');
        wrap.style.display = '';
      }
    });
  }else{
    zone.classList.remove('zonefold-closing');
    zone.classList.remove('zonefold-closed');
    QMOTION.animateHeight(wrap, true, { maxHeight: 2600 });
    // 分区从折叠态展开时重对齐内部 .qseg 滑块，避免折叠期间零尺寸测量导致指示条偏移。
    requestAnimationFrame(function(){
      try{
        if(zone.querySelector('#themeRow') && typeof syncThemeButtons === 'function') syncThemeButtons(false);
        if(zone.querySelector('#surfaceRow') && typeof syncSurfaceRow === 'function') syncSurfaceRow(document.body.getAttribute('data-surface') || 'glass', false);
      }catch(e){}
    });
  }
}
function setZoneToggle(zone, head){
  const key = setZoneKey(zone);
  const collapsed = zone.classList.contains('zonefold-closed') || zone.classList.contains('zonefold-closing');
  if(collapsed) setZoneS.collapsed = setZoneS.collapsed.filter(function(k){ return k !== key; });
  else if(key && setZoneS.collapsed.indexOf(key) < 0) setZoneS.collapsed.push(key);
  setZoneWrite(setZoneS.collapsed);
  setZoneSetCollapsed(zone, head, !collapsed, true);
}
function setZoneBind(){
  if(setZoneS.inited) return;  // 幂等闸门：已绑过就直接返回（DOM 未就绪时不置位，留给下次重试）
  const body = document.querySelector('#setDrawer .drawer-body'); if(!body) return;
  setZoneS.inited = true;      // 幂等闸门：绑定只做一次（此后 setZoneInit 只重放状态）
  setZoneS.zones = [];


  Array.prototype.slice.call(body.children || []).forEach(function(zone){
    const head = setZoneHeadOf(zone);
    if(!head) return;                                   // 无标题（如 #setHint 状态行）不折
    setZoneS.zones.push({zone: zone, head: head});
    if(!head.querySelector('.zonefold-caret')){
      const caret = document.createElement('span');
      caret.className = 'zonefold-caret';
      caret.setAttribute('aria-hidden', 'true');
      caret.textContent = '▸';
      head.appendChild(caret);
    }
    head.classList.add('zonefold-head');
    head.setAttribute('role', 'button');
    head.setAttribute('tabindex', '0');
    // ：容器级 title 会让悬停头部任意位置都弹（4 个分区头全如此），
  // 违反规范 §7.4「解释型提示禁止挂在容器上」。交互线索靠 caret 形态表达。
    head.addEventListener('click', function(){ setZoneToggle(zone, head); });
    head.addEventListener('keydown', function(ev){
      if(ev.key === 'Enter' || ev.key === ' ' || ev.key === 'Spacebar'){
        ev.preventDefault(); setZoneToggle(zone, head);
      }
    });




  });


}
(function setZoneBoot(){
  const run = function(){
    try{ setZoneInit(); }catch(e){}
    try{ initSettingsToolbar(); }catch(e){}
    // ：常驻监听「跳到某分区」的推送信号（设置窗口已开着时靠它定位）
    try{ watchSettingsGotoPush(); }catch(e){}
  };
  if(document.readyState === 'loading') document.addEventListener('DOMContentLoaded', run, {once:true});
  else run();
})();

function initSettingsToolbar(){
  const tb = document.getElementById('setToolbar');
  if(!tb || tb.dataset.bound) return;
  tb.dataset.bound = '1';
  const inp = document.getElementById('setSearchInput');
  const empty = document.getElementById('setSearchEmpty');
  const foldAllBtn = document.getElementById('setFoldAllBtn');
  const pills = document.getElementById('setNavPills');
  let preSearchClosed = null;

  function sectionSearchText(sec){
    const parts = [sec.textContent || ''];
    sec.querySelectorAll('[placeholder],[title],[aria-label]').forEach(el => {
      const ph = el.getAttribute('placeholder');
      const tt = el.getAttribute('title');
      const al = el.getAttribute('aria-label');
      if(ph) parts.push(ph);
      if(tt) parts.push(tt);
      if(al) parts.push(al);
    });
    return parts.join(' ').toLowerCase();
  }

  function syncFoldAllLabel(){
    if(!foldAllBtn || !setZoneS.zones || !setZoneS.zones.length) return;
    const allOpen = setZoneS.zones.every(it => !it.zone.classList.contains('zonefold-closed'));
    foldAllBtn.textContent = allOpen ? '收起全部' : '展开全部';
  }
  function syncNavPills(){
    if(!pills) return;
    pills.querySelectorAll('.set-nav-pill').forEach(p => {
      const target = p.dataset.gotoZone;
      const hit = (setZoneS.zones || []).find(it => setZoneKey(it.zone) === target);
      p.classList.toggle('on', !!(hit && !hit.zone.classList.contains('zonefold-closed')));
    });
  }
  function runSearch(qRaw){
    const q = String(qRaw || '').trim().toLowerCase();
    if(!q){
      document.querySelectorAll('#setDrawer .set-search-hide').forEach(el => el.classList.remove('set-search-hide'));
      document.querySelectorAll('#setDrawer .section.set-hit').forEach(el => el.classList.remove('set-hit'));
      if(empty) empty.hidden = true;
      if(preSearchClosed){
        const snap = preSearchClosed;
        preSearchClosed = null;
        (setZoneS.zones || []).forEach(it => {
          const isC = snap.indexOf(setZoneKey(it.zone)) >= 0;
          setZoneSetCollapsed(it.zone, it.head, isC);
        });
      }
      syncFoldAllLabel(); syncNavPills();
      return;
    }
    const tokens = q.split(/\s+/).filter(Boolean);
    if(!preSearchClosed){
      preSearchClosed = (setZoneS.zones || []).filter(it => it.zone.classList.contains('zonefold-closed')).map(it => setZoneKey(it.zone));
    }
    let matchedZones = 0;
    (setZoneS.zones || []).forEach(it => {
      const z = it.zone;
      const secs = Array.from(z.querySelectorAll('.section'));
      const zName = ((z.querySelector('.set-zone-name') || {}).textContent || '').toLowerCase();
      const zoneNameHit = tokens.every(t => zName.indexOf(t) >= 0);
      let zoneHits = 0;
      secs.forEach(sec => {
        if(sec.style && sec.style.display === 'none') return;
        const secTxt = sectionSearchText(sec);
        const combined = zName + ' ' + secTxt;
        const secOk = tokens.every(t => combined.indexOf(t) >= 0);
        const show = zoneNameHit || secOk;
        sec.classList.toggle('set-search-hide', !show);
        sec.classList.toggle('set-hit', secOk && !zoneNameHit);
        if(show) zoneHits++;
      });
      z.classList.toggle('set-search-hide', zoneHits === 0);
      setZoneSetCollapsed(z, it.head, zoneHits === 0);
      if(zoneHits > 0) matchedZones++;
    });
    if(empty) empty.hidden = matchedZones > 0;
    syncFoldAllLabel(); syncNavPills();
  }
  if(inp){
    inp.addEventListener('input', () => runSearch(inp.value));
    inp.addEventListener('keydown', (e) => {
      if(e.key === 'Escape' && inp.value){ e.stopPropagation(); inp.value = ''; runSearch(''); }
    });
  }
  if(pills){
    pills.addEventListener('click', (e) => {
      const btn = e.target.closest('.set-nav-pill');
      if(!btn) return;
      if(inp && inp.value){ inp.value = ''; runSearch(''); }
      const target = btn.dataset.gotoZone;
      const hit = (setZoneS.zones || []).find(it => setZoneKey(it.zone) === target);
      if(!hit) return;
      if(hit.zone.classList.contains('zonefold-closed')) setZoneToggle(hit.zone, hit.head);
      const red = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      try{ hit.zone.scrollIntoView({ behavior: red ? 'auto' : 'smooth', block: 'start' }); }catch(_){ hit.zone.scrollIntoView(); }
      syncFoldAllLabel(); syncNavPills();
    });
  }
  if(foldAllBtn){
    foldAllBtn.addEventListener('click', () => {
      if(inp && inp.value){ inp.value = ''; runSearch(''); }
      const allOpen = (setZoneS.zones || []).every(it => !it.zone.classList.contains('zonefold-closed'));
      const targetCollapsed = allOpen;
      const nextList = [];
      (setZoneS.zones || []).forEach(it => {
        setZoneSetCollapsed(it.zone, it.head, targetCollapsed);
        if(targetCollapsed){ const k = setZoneKey(it.zone); if(k) nextList.push(k); }
      });
      setZoneS.collapsed = nextList;
      setZoneWrite(nextList);
      syncFoldAllLabel(); syncNavPills();
    });
  }
  const body = document.querySelector('#setDrawer .drawer-body');
  if(body){
    body.addEventListener('click', (e) => {
      if(e.target.closest && e.target.closest('.zonefold-head')){
        setTimeout(() => { syncFoldAllLabel(); syncNavPills(); }, 0);
      }
    });
  }
  syncFoldAllLabel(); syncNavPills();
}
// 按 localStorage 把每个分区的展开/收起**整体重放**（可反复调用，不会重复绑定）。
// 还没绑过就先绑；DOM 未就绪时 setZoneBind 不置 inited，留给下次重试（不写脏记录）。
function setZoneApply(){
  if(!setZoneS.inited) setZoneBind();
  const saved = setZoneRead();                       // null = 首次（无记录 ⇒ 全部收起）
  const collapsed = [];
  (setZoneS.zones || []).forEach(function(it){
    const key = setZoneKey(it.zone);
    const isCollapsed = (saved === null) ? true : (saved.indexOf(key) >= 0);
    if(isCollapsed && key) collapsed.push(key);
    setZoneSetCollapsed(it.zone, it.head, isCollapsed);
  });
  setZoneS.collapsed = collapsed;
  if(saved === null && (setZoneS.zones || []).length) setZoneWrite(collapsed);  // 首次落一份记录
}
// 对外入口：绑定（幂等，只一次）+ 应用状态（每次都可调）⇒ 调多少次都安全。
function setZoneInit(){ setZoneBind(); setZoneApply(); try{ consumeSettingsGoto(); }catch(e){} }
// 走 localStorage 跨窗传递设置页目标选择器（如二级代理 / 代理认证输入框）。
//
// ：**设置窗口已经开着**时，本函数原本不会再被调用
// （唯一调用点是 setZoneInit，只在页面初始化跑一次）⇒ 窗口只被置前、停在旧位置，
// 写进去的 key 还会残留到下次被误消费。
// 现在补一条「推送」通道：pushSettingsGoto 写 GOTO_PUSH_KEY，
// 已打开的设置窗口监听它并重跑本函数。两把 key 分开，互不干扰。
const GOTO_PUSH_KEY = 'qing.settings.goto.push';
function pushSettingsGoto(sel){
  try{ localStorage.setItem('qing.settings.goto', sel); }catch(e){}
  // 已开窗口靠这条信号立即消费；没开窗口则等 setZoneInit 读上面那条。
  // 值必须**每次不同**：纯 Date.now 在同毫秒连点两次时值相同，
  // 浏览器不会为「值未变」的 setItem 派发 storage 事件 ⇒ 第二次点击失效。
  try{ localStorage.setItem(GOTO_PUSH_KEY, Date.now() + ':' + Math.random()); }catch(e){}
}
function watchSettingsGotoPush(){
  // ⚠ 只有**独立设置窗口**才消费推送。
  // 若主窗口也注册，它会与设置窗口抢同一把 goto key —— 主窗口几乎必然先跑到，
  // 于是设置窗口只被置前、不跳 AI 分区；设置窗口未开时更糟：key 被主窗口提前删掉，
  // 新窗口 setZoneInit 读不到 ⇒ 首次开窗也跳不过去（回归）。
  // 主窗口的**页内抽屉**形态仍由 setZoneInit / 抽屉打开时调 consumeSettingsGoto 覆盖，
  // 不受这里的影响。
  if(!SETTINGS_WIN) return;
  window.addEventListener('storage', function(e){
    if(!e || e.key !== GOTO_PUSH_KEY) return;
    try{ consumeSettingsGoto(); }catch(err){}
  });
}
// 消费「跳到某分区」信号。调用点均位于可见容器初始化流程中，
// 加上 watchSettingsGotoPush（仅独立设置窗口注册）覆盖「窗口已开着」的情形。
// ⚠ 不要把这个函数挂到任意窗口的全局监听上 —— 它会删 key，谁先跑到谁赢。
function consumeSettingsGoto(){
  let key = '';
  try{ key = localStorage.getItem('qing.settings.goto') || ''; }catch(e){}
  if(!key) return;
  try{ localStorage.removeItem('qing.settings.goto'); }catch(e){}
  const zone = document.querySelector(key);
  if(!zone) return;
  // ：目标可能是**分区里的叶子输入框**
  // （#setUpstreamProxy / #setUpstreamRules / #setProxyAuthEnabled 都在「特性」分区里），
  // 而「特性」分区首次默认折叠。原实现只对「目标本身是 .set-zone / .section」时展开，
  // 对叶子返回 null ⇒ 不展开祖先 ⇒ scrollIntoView 打在 display:none 上，完全无效。
  //
  // 修法：从目标向上找最近的、已折叠的 .set-zone 祖先，逐层展开（理论上可能多层嵌套）。
  // 先展开、再滚动（80ms 后布局已更新）。
  function expandAncestors(el){
    var chain = [];
    var p = el;
    while(p && p !== document.body){
      if(p.classList && p.classList.contains('set-zone')){
        var h = setZoneHeadOf(p);
        if(h && p.classList.contains('zonefold-closed')) chain.push({ zone: p, head: h });
      }
      p = p.parentElement;
    }
    // 从最外层往里展开，保证内层展开时外层已可见
    chain.reverse().forEach(function(it){
      setZoneSetCollapsed(it.zone, it.head, false);
      setZoneS.collapsed = (setZoneS.collapsed || []).filter(function(k){ return k !== setZoneKey(it.zone); });
    });
    if(chain.length) setZoneWrite(setZoneS.collapsed);
    return chain.length;
  }
  // 目标本身是分区时，走原来的直接展开逻辑
  var head = setZoneHeadOf(zone);
  if(head && zone.classList.contains('zonefold-closed')){
    setZoneSetCollapsed(zone, head, false);
    setZoneS.collapsed = (setZoneS.collapsed || []).filter(function(k){ return k !== setZoneKey(zone); });
    setZoneWrite(setZoneS.collapsed);
  } else if(!head){
    // 叶子元素：展开它的祖先分区
    expandAncestors(zone);
  }
  setTimeout(function(){
    try{ zone.scrollIntoView({block: 'center'}); }catch(e){}
    // 输入框顺手聚焦（用户从菜单点过来就是要改这个值）
    try{
      if(zone.matches && zone.matches('input,textarea,select')) zone.focus();
    }catch(e){}
  }, 80);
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
