/* ==================== /ai 历史回看面板====================
   后端：GET /api/ai/history?date=YYYY-MM-DD → {dates:[…], date, records:[{ts,conversationId,
   flowIds,question,answer,tools}], enabled}；DELETE /api/ai/history?date=… （date=all/不带 = 全清）。
   ⚠ DELETE 也过 csrfGuard ⇒ 必须带 Content-Type: application/json。
   enabled=false（设置 → AI 的「对话历史」没开）时不落盘，但**已有记录照旧可看**，只多一行灰字提示。 */
const aiHistS = { open: false, date: '', dates: [], records: [], enabled: true, expanded: '' };

/* ---------- ：模型条目 / 记忆 / 浮层 / 空态 / 摘要 ---------- */
const AI_LAST_MODEL_KEY = 'qing.ai.lastModel';
const AI_EFFORT_KEY = 'qing.ai.effort';
function aiLSGet(k, def){ try{ const s = localStorage.getItem(k); return s == null ? def : JSON.parse(s); }catch(e){ return def; } }
function aiLSSet(k, v){ try{ localStorage.setItem(k, JSON.stringify(v)); }catch(e){} }
function aiModelKey(pid, m){ return String(pid || '') + '\u0000' + String(m || ''); }
function aiEntryCurrent(){
  const list = aiS.entries || [];
  for(let i = 0; i < list.length; i++){ if(list[i].profileId === aiS.profileId && list[i].model === aiS.model) return list[i]; }
  return null;
}
function aiApplyEntry(e, remember){
  if(!e) return;
  aiS.profileId = e.profileId; aiS.model = e.model;
  aiSyncModelBtn();
  if(remember !== false) aiLSSet(AI_LAST_MODEL_KEY, {profileId: e.profileId, model: e.model});
}
function aiSyncModelBtn(){
  const nm = document.getElementById('aiModelName');
  if(nm) nm.textContent = aiS.model || QI18N.t('aic.no_model_cfg');
  const cur = aiEntryCurrent();
  const btn = document.getElementById('aiModelBtn');
  if(btn) btn.title = cur ? (cur.model + ' · ' + cur.profileName) : QI18N.t('aic.pick_model');
  // 原生标题栏副标题（壳读的是 #aiModel，这里直接同步更即时）
  const sub = document.querySelector('#childTitleBar .ctb-sub');
  if(sub) sub.textContent = aiS.model || '';
}
function aiEffortAll(){ return aiLSGet(AI_EFFORT_KEY, {}) || {}; }
function aiEffortGet(pid, model){ const m = aiEffortAll(); return String(m[aiModelKey(pid, model)] || ''); }
function aiEffortSet(pid, model, v){
  const m = aiEffortAll(); const k = aiModelKey(pid, model);
  if(v) m[k] = v; else delete m[k];
  aiLSSet(AI_EFFORT_KEY, m);
}
// 上游模型：按接入点缓存；失败只缓存空清单，不反复重试。
async function aiModelFetchUpstream(pid, force){
  if(!pid) return;
  if(!force && Array.isArray(aiS.modelsMeta[pid])) return;
  try{
    const r = await fetch(CORE + '/api/ai/models', {
      method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({profileId: pid})
    });
    if(!r.ok) throw new Error((await r.text()) || ('HTTP ' + r.status));
    const j = await r.json();
    aiS.modelsMeta[pid] = (j && j.models) || [];
  }catch(e){
    aiS.modelsMeta[pid] = aiS.modelsMeta[pid] || [];
    if(force){ try{ toast(QI18N.t('aic.pull_upstream_fail', { msg: (e && e.message) || e })); }catch(_){} }
  }
}
function aiModelCtxLabel(n){
  const v = Number(n) || 0;
  if(v >= 1000000) return (Math.round(v / 100000) / 10) + 'M';
  if(v >= 1000) return Math.round(v / 1000) + 'K';
  return String(v || '');
}
function aiFillAddProfileSel(cfg){
  const sel = document.getElementById('aiModelAddPf'); if(!sel) return;
  const profs = ((cfg && cfg.profiles) || aiS.cfgProfiles || []);
  sel.innerHTML = '';
  profs.forEach(function(p){
    const o = document.createElement('option'); o.value = p.id; o.textContent = p.name || p.id;
    sel.appendChild(o);
  });
  if(aiS.profileId && profs.some(function(p){ return p.id === aiS.profileId; })) sel.value = aiS.profileId;
}
var _aiModelHi = -1;
function aiModelClosed(){
  const pop = document.getElementById('aiModelPop'), btn = document.getElementById('aiModelBtn');
  const search = document.getElementById('aiModelSearch');
  if(pop) pop.hidden = true;
  if(btn) btn.setAttribute('aria-expanded', 'false');
  if(search) search.removeAttribute('aria-activedescendant');
  _aiModelHi = -1;
}
function aiModelPopOpen(force, restore){
  const pop = document.getElementById('aiModelPop'); if(!pop) return;
  const want = (typeof force === 'boolean') ? force : pop.hidden;
  const btn = document.getElementById('aiModelBtn'), search = document.getElementById('aiModelSearch');
  if(!want){
    if(window.LAYER) LAYER.closeById('qselPop');
    if(!window.LAYER || !LAYER.closeById('aiModelPop')) aiModelClosed();
    if(restore && btn) btn.focus();
    return;
  }
  if(search) search.value = '';
  aiModelPopRender();
  pop.hidden = false;
  if(btn) btn.setAttribute('aria-expanded', 'true');
  if(window.LAYER) LAYER.sync();
  if(search) search.focus();
}
function aiModelSearchKey(e){
  if(e.isComposing || e.keyCode === 229 || e.ctrlKey || e.metaKey || e.altKey) return;
  const body = document.getElementById('aiModelBody');
  const rows = body ? Array.from(body.querySelectorAll('.amp-item')) : [];
  if(e.key === 'ArrowDown' || e.key === 'ArrowUp'){
    e.preventDefault(); e.stopPropagation();
    const indices = rows.map(function(_, i){ return i; });
    _aiModelHi = qpickMove(indices, _aiModelHi, e.key);
    aiModelHighlight(rows);
  }else if(e.key === 'Enter' && _aiModelHi >= 0 && rows[_aiModelHi]){
    e.preventDefault(); e.stopPropagation(); rows[_aiModelHi].click();
  }
}
function aiModelHighlight(rows){
  const search = document.getElementById('aiModelSearch');
  rows.forEach(function(row, i){ row.classList.toggle('hi', i === _aiModelHi); });
  if(search){
    search.removeAttribute('aria-activedescendant');
  }
  if(_aiModelHi >= 0 && rows[_aiModelHi]){ rows[_aiModelHi].scrollIntoView({block:'nearest'}); rows[_aiModelHi].focus(); }
}
function aiModelPopRender(){
  const body = document.getElementById('aiModelBody'); if(!body) return;
  const q = String((document.getElementById('aiModelSearch') || {}).value || '').trim().toLowerCase();
  _aiModelHi = -1;
  const search = document.getElementById('aiModelSearch'); if(search) search.removeAttribute('aria-activedescendant');
  body.innerHTML = '';
  const profs = (aiS.cfgProfiles || []).slice();
  if(!profs.length){
    body.appendChild(aiEl('div', 'amp-empty', QI18N.t('ais.ep_empty')));
    return;
  }
  let shown = 0;
  profs.forEach(function(p){
    const ms = (p.models && p.models.length) ? p.models : (p.model ? [p.model] : []);
    const rows = ms.filter(function(m){
      return !q || String(m).toLowerCase().indexOf(q) >= 0 || String(p.name || p.id).toLowerCase().indexOf(q) >= 0;
    });
    const meta = aiS.modelsMeta[p.id] || [];
    const up = meta.filter(function(mi){
      if(!mi || ms.indexOf(mi.id) >= 0) return false;
      return !q || String(mi.id).toLowerCase().indexOf(q) >= 0;
    });
    if(!rows.length && !up.length && q) return;
    shown++;
    const g = aiEl('div', 'amp-group');
    const hd = aiEl('div', 'amp-ghead');
    hd.appendChild(aiEl('span', 'nm', p.name || p.id));
    hd.appendChild(aiEl('span', '', String(p.baseUrl || '').replace(/^https?:\/\//, '')));
    hd.appendChild(aiEl('span', 'sp'));
    const bUp = aiEl('button', 'amp-gact', QI18N.t(Array.isArray(aiS.modelsMeta[p.id]) ? 'aic.refresh_upstream' : 'aic.pull_upstream'));
    bUp.type = 'button';
    bUp.onclick = function(ev){
      ev.stopPropagation();
      aiModelFetchUpstream(p.id, true).then(function(){ aiModelPopRender(); });
    };
    hd.appendChild(bUp);
    g.appendChild(hd);
    rows.forEach(function(m){
      const it = aiEl('button', 'amp-item'); it.type = 'button';
      it.id = 'ai-model-option-' + body.querySelectorAll('.amp-item').length + '-' + g.querySelectorAll('.amp-item').length;
      it.addEventListener('keydown', aiModelSearchKey);
      const cur = (aiS.profileId === p.id && aiS.model === m);
      it.appendChild(aiEl('span', 'ck', cur ? '✓' : ''));
      it.appendChild(aiEl('span', 'nm', m));
      const info = meta.filter(function(x){ return x && x.id === m; })[0];
      if(info){
        if(info.contextLength) it.appendChild(aiEl('span', 'tag', aiModelCtxLabel(info.contextLength)));
        if(info.supportsReasoning) it.appendChild(aiEl('span', 'tag', QI18N.t('aic.tag_reasoning')));
        if(info.supportsImages) it.appendChild(aiEl('span', 'tag', QI18N.t('aic.tag_image')));
      }
      it.onclick = function(){
        aiApplyEntry({key: aiModelKey(p.id, m), profileId: p.id, profileName: p.name || p.id, baseUrl: p.baseUrl || '', model: m});
        aiFillEfforts();
        aiModelPopOpen(false, true);
      };
      g.appendChild(it);
    });
    if(up.length){
      const sub = aiEl('div', 'amp-sub');
      up.forEach(function(mi){
        const b = aiEl('button', 'amp-additem', '+ ' + (mi.name && mi.name !== mi.id ? mi.name : mi.id));
        b.type = 'button';
        b.onclick = function(ev){ ev.stopPropagation(); aiModelAddToProfile(p.id, [mi.id]).then(function(){ aiModelPopRender(); }); };
        sub.appendChild(b);
      });
      if(up.length > 1){
        const all = aiEl('button', 'amp-additem', QI18N.t('aic.add_all'));
        all.type = 'button';
        all.onclick = function(ev){ ev.stopPropagation(); aiModelAddAll(p.id, up.map(function(x){ return x.id; })); };
        sub.appendChild(all);
      }
      g.appendChild(sub);
    }
    body.appendChild(g);
  });
  if(!shown) body.appendChild(aiEl('div', 'amp-empty', QI18N.t('aic.no_matching_model')));
}
async function aiModelAddToProfile(pid, models){
  const arr = (Array.isArray(models) ? models : [models]).map(function(s){ return String(s || '').trim(); }).filter(Boolean);
  if(!pid || !arr.length) return false;
  try{
    const r = await fetch(CORE + '/api/ai/profile/models', {
      method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({profileId: pid, add: arr})
    });
    if(!r.ok) throw new Error((await r.text()) || ('HTTP ' + r.status));
    const j = await r.json();
    const cfg = (j && j.config) || {};
    aiS.cfgProfiles = (cfg.profiles || []).slice();
    aiFillModels(cfg, {keep: true});
    return true;
  }catch(e){
    try{ toast(QI18N.t('aic.add_model_fail', { msg: (e && e.message) || e })); }catch(_){}
    return false;
  }
}
async function aiModelAddAll(pid, ids){
  const p = (aiS.cfgProfiles || []).filter(function(x){ return x.id === pid; })[0] || {};
  const ok = await openConfirm({text: QI18N.t('aic.add_n_models_cfm', { n: ids.length, name: p.name || pid }), okText: QI18N.t('aic.add_btn')});
  if(!ok) return;
  if(await aiModelAddToProfile(pid, ids)) aiModelPopRender();
}
async function aiModelAddManual(){
  const sel = document.getElementById('aiModelAddPf');
  const inp = document.getElementById('aiModelAddInput');
  const pid = sel ? sel.value : aiS.profileId;
  const m = inp ? String(inp.value || '').trim() : '';
  if(!m) return;
  if(!pid){ try{ toast(QI18N.t('aic.add_ep_first')); }catch(e){} return; }
  if(await aiModelAddToProfile(pid, [m])){
    if(inp) inp.value = '';
    aiModelPopRender();
  }
}
async function aiModelRefreshAll(){
  const btn = document.getElementById('aiModelRefresh');
  if(btn) btn.disabled = true;
  const profs = (aiS.cfgProfiles || []).slice();
  await Promise.all(profs.map(function(p){ return aiModelFetchUpstream(p.id, true); }));
  if(btn) btn.disabled = false;
  aiModelPopRender();
  aiFillEfforts();
}
function aiTemplateApply(t){
  const inp = document.getElementById('aiInput');
  if(inp){ inp.value = t.prompt || ''; try{ inp.focus(); }catch(e){} aiAutoGrow(); }
  if(typeof aiSyncSendControls === 'function') aiSyncSendControls();
  const menu = document.getElementById('aiPlusMenu'); if(menu) menu.hidden = true;
  aiModelPopOpen(false);
}
function aiMaybeEmpty(){
  const chat = document.getElementById('aiChat'), empty = document.getElementById('aiEmpty');
  if(!chat || !empty) return;
  const has = !!chat.querySelector('.ai-msg, .ai-turn, .ai-tl, .ai-plan, .ai-appr');
  empty.hidden = has;
  if(has) return;
  const n = aiS.flowIds.length;
  const noModel = !(aiS.entries || []).length;
  const t = document.getElementById('aiEmptyText');
  if(t) t.textContent = noModel ? QI18N.t('aic.no_usable_model') : (n ? QI18N.t('aic.selected_n_flows', { n }) : QI18N.t('aic.ask_hint'));
  const box = document.getElementById('aiEmptyTpls');
  if(!box) return;
  box.innerHTML = '';
  if(noModel){
    const b = aiEl('button', 'ai-tpl', QI18N.t('aic.go_settings')); b.type = 'button';
    b.onclick = function(){ aiSettingsOpen('models'); };
    box.appendChild(b);
    return;
  }
  (aiS.templates || []).slice(0, 3).forEach(function(tp){
    const b = aiEl('button', 'ai-tpl', tp.label || tp.id || QI18N.t('aic.tpl_fallback'));
    b.type = 'button'; b.title = tp.prompt || '';
    b.onclick = function(){ aiTemplateApply(tp); };
    box.appendChild(b);
  });
}
function aiCtxToggle(force){
  const l = document.getElementById('aiCtxList'); if(!l) return;
  if(!aiS.flowIds.length){ l.hidden = true; return; }
  const want = (typeof force === 'boolean') ? force : l.hidden;
  l.hidden = !want;
  const btn = document.getElementById('aiCtxBtn');
  if(btn) btn.setAttribute('aria-expanded', want ? 'true' : 'false');
}
async function aiNewChat(){
  if(aiS.queue && aiS.queue.length){
    const ok = await openConfirm({
      text: QI18N.t('aic.new_chat_queue_cfm', { n: aiS.queue.length }),
      okText: QI18N.t('aic.new_chat_btn')
    });
    if(!ok) return;
    aiS.queue = [];
    aiS.pendingInterrupt = null;
    if(typeof aiRenderQueue === 'function') aiRenderQueue();
  }
  const chat = document.getElementById('aiChat');
  if(chat){
    Array.prototype.slice.call(chat.children).forEach(function(c){
      if(c.id !== 'aiEmpty') chat.removeChild(c);
    });
  }
  aiS.conversationId = 'conv-' + Date.now();
  aiS.ctxDirty = true;
  aiS.images = []; aiImageClear();
  const usage = document.getElementById('aiUsage'); if(usage) usage.textContent = '';
  aiSetStatus(QI18N.t('aic.ready'));
  _aiFollow = true;
  aiMaybeEmpty();
  aiScroll(true);
  const inp = document.getElementById('aiInput'); if(inp){ inp.value = ''; aiAutoGrow(); try{ inp.focus(); }catch(e){} }
  if(typeof aiSyncSendControls === 'function') aiSyncSendControls();
}
const AI_SET_PANE_MAP = {
  models: '#setAiPaneModels',
  chat:   '#setAiPaneChat',
  guard:  '#setAiPaneGuard',
  search: '#setAiPaneSearch',
  tasks:  '#setAiPaneTasks',
  mcp:    '#setAiPaneMcp'
};
async function aiSettingsGuardDirty(reasonText, okText){
  if(typeof setAiEditorDirty === 'function' && setAiEditorDirty()){
    const ok = await openConfirm({ text: reasonText, okText: okText });
    if(!ok) return false;
    if(typeof setAiCloseEditor === 'function') setAiCloseEditor();
  }
  if(typeof setAiTaskEditorDirty === 'function' && setAiTaskEditorDirty()){
    const ok = await openConfirm({ text: reasonText, okText: okText });
    if(!ok) return false;
    if(typeof setAiTaskCloseEditor === 'function') setAiTaskCloseEditor();
  }
  return true;
}
function aiSettingsSyncQselIn(scope){
  if(!scope) return;
  try{ if(typeof qsEnhance === 'function') qsEnhance(scope); }catch(e){}
  if(typeof qsSyncEl === 'function'){
    scope.querySelectorAll('select[data-qsel]').forEach(function(sel){
      try{ qsSyncEl(sel); }catch(e){}
    });
  }
}
async function aiSettingsOpen(section){
  const key = (typeof section === 'string' && AI_SET_PANE_MAP[section]) ? section : 'models';
  const paneSel = AI_SET_PANE_MAP[key];
  if(typeof SETTINGS_WIN !== 'undefined' && SETTINGS_WIN){
    if(typeof setNavSwitch === 'function') await setNavSwitch('ai-' + key, { expandParent: true });
    return true;
  }
  try{
    if(typeof pushSettingsGoto === 'function') pushSettingsGoto(paneSel);
  }catch(e){}
  if(typeof openSettingsWindowIfSupported === 'function'){
    return await openSettingsWindowIfSupported();
  }
  if(typeof toast === 'function') toast(QI18N.t('aic.settings_desktop_only'));
  return false;
}
function aiAutoGrow(){
  const inp = document.getElementById('aiInput'); if(!inp) return;
  inp.style.height = 'auto';
  inp.style.height = Math.min(inp.scrollHeight, 200) + 'px';
}
async function aiHistDeleteOne(r){
  const id = String((r && (r.id || r.ts)) || '');
  if(!id) return;
  const ok = await openConfirm({text: QI18N.t('aic.del_hist_cfm'), okText: QI18N.t('common.delete')});
  if(!ok) return;
  const day = aiHistS.date || aiHistTodayISO();
  aiHistNote(QI18N.t('ais.deleting'), false);
  try{
    const res = await fetch(CORE + '/api/ai/history?date=' + encodeURIComponent(day) + '&id=' + encodeURIComponent(id), {
      method: 'DELETE', headers: {'Content-Type': 'application/json'}
    });
    if(!res.ok) throw new Error((await res.text()) || ('HTTP ' + res.status));
    await aiHistLoad(day);
    aiHistNote(QI18N.t('ais.deleted'), false);
  }catch(e){
    aiHistNote(QI18N.t('ais.del_fail', { msg: (e && e.message) || e }), true);
  }
}

function aiHistTodayISO(){
  const d = new Date();
  const p = function(n){ return (n < 10 ? '0' : '') + n; };
  return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate());
}
function aiHistNote(text, isErr){
  const e = document.getElementById('aiHistNote'); if(!e) return;
  e.textContent = text || '';
  e.style.color = isErr ? 'var(--red)' : 'var(--fg3)';
  e.hidden = !text;
}
function aiHistTime(ts){
  const s = String(ts || '');
  const i = s.indexOf('T');
  const t = i >= 0 ? s.slice(i + 1) : s;
  return t.replace(/Z$/, '').slice(0, 8) || s.slice(0, 19);
}
function aiHistBrief(s){
  const t = String(s == null ? '' : s).replace(/\s+/g, ' ').trim();
  return t.length > 84 ? (t.slice(0, 84) + '…') : (t || QI18N.t('aic.empty_paren'));
}
function aiHistKey(r, i){ return String((r && r.ts) || '') + '#' + i; }
function aiHistRenderDates(){
  const sel = document.getElementById('aiHistDates'); if(!sel) return;
  const dates = (aiHistS.dates || []).slice();
  const cur = aiHistS.date || dates[0] || aiHistTodayISO();
  if(dates.indexOf(cur) < 0) dates.unshift(cur);
  sel.innerHTML = '';
  dates.forEach(function(d){ const o = aiEl('option', '', d); o.value = d; sel.appendChild(o); });
  sel.value = cur;
  sel.onchange = function(){ aiHistLoad(sel.value); };
}
function aiHistRender(){
  const box = document.getElementById('aiHistList'); if(!box) return;
  box.innerHTML = '';
  const recs = aiHistS.records || [];
  if(!recs.length){
    box.appendChild(aiEl('div', 'ai-hist-empty', QI18N.t('aic.hist_day_empty')));
    return;
  }
  recs.forEach(function(r, i){
    const item = aiEl('div', 'ai-hist-item');
    const hd = aiEl('div', 'ai-hist-hd');
    hd.appendChild(aiEl('span', '', aiHistTime(r && r.ts)));
    hd.appendChild(aiEl('span', '', (r && r.tools) ? QI18N.t('aic.tools_n', { n: r.tools }) : ''));
    if(r && r.flowIds && r.flowIds.length) hd.appendChild(aiEl('span', '', QI18N.t('aic.flows_n', { n: r.flowIds.length })));
    const del = aiEl('button', 'ai-hist-del', QI18N.t('common.delete')); del.type = 'button'; del.dataset.tip = QI18N.t('aic.del_this_rec');
    del.onclick = function(ev){ if(ev){ ev.stopPropagation(); } aiHistDeleteOne(r); };
    hd.appendChild(del);
    item.appendChild(hd);
    item.appendChild(aiEl('div', 'ai-hist-q', aiHistBrief(r && r.question)));
    const key = aiHistKey(r, i);
    if(aiHistS.expanded === key){
      const body = aiEl('div', 'ai-hist-body');
      body.appendChild(aiEl('div', '', QI18N.t('aic.q_prefix', { q: (r && r.question) || '' })));
      body.appendChild(aiEl('div', '', QI18N.t('aic.a_prefix', { a: (r && r.answer) || '' })));
      const _imgs = (r && r.images) || [];
      if(_imgs.length){
        const iw = aiEl('div', 'ai-hist-imgs');
        _imgs.forEach(function(nm){
          const url = CORE + '/api/ai/history/image?date=' + encodeURIComponent(aiHistS.date || aiHistTodayISO()) +
                      '&name=' + encodeURIComponent(nm);
          const im = document.createElement('img');
          im.src = url; im.className = 'ai-hist-thumb'; im.alt = nm; im.dataset.tip = QI18N.t('aic.click_zoom');
          im.onerror = function(){ im.dataset.tip = QI18N.t('aic.img_missing'); };
          im.onclick = function(e){ e.stopPropagation(); aiImageLightbox(url); };
          iw.appendChild(im);
        });
        body.appendChild(iw);
      }
      item.appendChild(body);
    }
    item.onclick = function(ev){
      const t = ev && ev.target;
      if(t && t.closest && (t.closest('.ai-hist-body') || t.closest('.ai-hist-del'))) return;
      aiHistS.expanded = (aiHistS.expanded === key) ? '' : key;
      aiHistRender();
    };
    box.appendChild(item);
  });
}
async function aiHistLoad(date){
  const day = date || aiHistS.date || aiHistTodayISO();
  aiHistNote(QI18N.t('ais.loading'), false);
  try{
    const res = await fetch(CORE + '/api/ai/history?date=' + encodeURIComponent(day), {cache: 'no-store'});
    if(!res.ok) throw new Error('HTTP ' + res.status);
    const j = await res.json();
    aiHistS.enabled = (j && j.enabled !== false);
    aiHistS.dates = (j && j.dates) || [];
    aiHistS.date = (j && j.date) || day;
    aiHistS.records = (j && j.records) || [];
    aiHistS.expanded = '';
    aiHistRenderDates();
    aiHistRender();
    aiHistNote(aiHistS.enabled ? '' : QI18N.t('aic.hist_disabled_hint'), false);
  }catch(e){
    aiHistNote(QI18N.t('aic.hist_load_fail', { msg: (e && e.message) || e }), true);
  }
}
function aiHistToggle(force){
  const p = document.getElementById('aiHistoryPanel'); if(!p) return;
  const want = (typeof force === 'boolean') ? force : p.hidden;
  p.hidden = !want;
  // 停靠栏模式：开时给 #aiPage 让出左内边距（窄窗口由 CSS 媒体查询回落成覆盖+遮罩）
  const pg = document.getElementById('aiPage');
  if(pg) pg.classList.toggle('histopen', want);
  const back = document.getElementById('aiHistBack'); if(back) back.hidden = !want;
  aiHistS.open = want;
  if(want) aiHistLoad(aiHistS.date || aiHistTodayISO());
}
async function aiHistClear(all){
  const day = all ? 'all' : (aiHistS.date || aiHistTodayISO());
  const msg = all ? QI18N.t('aic.clear_all_hist_cfm') : QI18N.t('aic.clear_day_hist_cfm', { day });
  const _okDel = await openConfirm({ text: msg, okText: QI18N.t('common.delete') });
  if(!_okDel) return;
  aiHistNote(QI18N.t('aic.clearing'), false);
  try{
    const res = await fetch(CORE + '/api/ai/history?date=' + encodeURIComponent(day), {
      method: 'DELETE',
      headers: {'Content-Type': 'application/json'}
    });
    if(!res.ok) throw new Error((await res.text()) || ('HTTP ' + res.status));
    await aiHistLoad(all ? (aiHistS.date || aiHistTodayISO()) : day);
    aiHistNote(all ? QI18N.t('aic.cleared_all_hist') : QI18N.t('aic.cleared_day_hist', { day }), false);
  }catch(e){
    aiHistNote(QI18N.t('aic.clear_fail', { msg: (e && e.message) || e }), true);
  }
}
/* ==================== 执行计划卡====================
   SSE `plan`：{"type":"plan","steps":[…],"planStatus":["pending|doing|done",…]}，一一对应。
   同一条对话可能多次收到（update_plan 每推进一段发一次）⇒ 只更新 `live.planEl` 那张卡：
   卡不存在就新建并 append；已存在则**只重绘卡内标题/进度/步骤**，位置不动。
   `planStatus` 缺省按 `pending` 处理。 */
/* ==================== 思考块====================
   后端已把 reasoning 与正文**分流**：思考走 `reasoning` 事件、正文走 `delta`。
   流式时单行紧凑预览：rAF 逐帧平滑缓冲吐字 + 惯性阻尼左移（避免分片硬跳与同步重排）；
   一旦思考完毕（正文开始 / 工具调用 / 整轮结束 / 手动停止）立即平滑收拢为「已思考 · 持续 X 秒」，
   点击整行可展开/收起完整思考过程（用户手动展开则尊重用户状态）。 */
const AI_RSN_BRAIN = qSvg('ui_brain', '');
const AI_RSN_CHEVRON = qSvg('ui_chevron_down', '');

// 开关关掉 ⇒ 连那一行都不渲染（事件照收，只是不显示）。
function aiReasoningEnabled(){ return aiS.showReasoning !== false; }

// 判断当前是否处于减弱动效 / 节能动效档位
function aiReasoningMotionMode(){
  const b = document.body;
  if(!b) return 'full';
  if(b.classList.contains('motion-reduced')) return 'reduced';
  if(b.dataset && b.dataset.motion === 'system' && typeof window.matchMedia === 'function'){
    try{ if(window.matchMedia('(prefers-reduced-motion: reduce)').matches) return 'reduced'; }catch(_e){}
  }
  if(b.classList.contains('motion-eco')) return 'eco';
  return 'full';
}

// 思考耗时格式化：不足 1 秒按 0.X 秒（0.95s 及以上进位为 1 秒），1~59 秒按整数秒，≥60 秒按「X 分 Y 秒」
function aiReasoningFormatDuration(ms){
  const clamped = Math.max(0, Number(ms) || 0);
  if(clamped < 950){
    const d = Math.max(0.1, Math.round(clamped / 100) / 10);
    return QI18N.t('aic.dur_s_dec', { n: d.toFixed(1) });
  }
  const totalSec = Math.round(clamped / 1000);
  if(totalSec >= 60){
    return QI18N.t('aic.dur_m_s', { m: Math.floor(totalSec / 60), s: totalSec % 60 });
  }
  return QI18N.t('aic.dur_s_dec', { n: totalSec });
}

// 「一行内流动」= **整段 reasoning 压成一条不换行的单行**。
// 折叠规则：换行/制表 → 单空格；连续空白 → 单空格；首尾去空白。展开体仍是原始全文。
function aiReasoningFlat(text){
  return String(text == null ? '' : text).replace(/[\r\n\t]+/g, ' ').replace(/\s{2,}/g, ' ').trim();
}

// 安全推进字符数，避免把 UTF-16 代理对（如 emoji）截断在中间
function aiReasoningClampLen(str, len){
  const n = Math.min(str.length, Math.max(0, len));
  if(n > 0 && n < str.length){
    const code = str.charCodeAt(n - 1);
    if(code >= 0xD800 && code <= 0xDBFF) return n + 1;
  }
  return n;
}

// 单帧 rAF 引擎：平滑缓冲吐字 + 帧率无关指数阻尼左移（零同步重排抖动）
function aiReasoningTick(st, ts){
  st.rafId = 0;
  if(!st || st.done) return;
  const mode = aiReasoningMotionMode();
  const now = typeof ts === 'number' ? ts : ((typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now());
  const dt = st.lastFrameTs ? Math.min(50, Math.max(4, now - st.lastFrameTs)) : 16;
  st.lastFrameTs = now;

  let textChanged = false;
  const target = st.targetFlat || '';
  if(st.shownLen > target.length){
    st.shownLen = target.length;
    textChanged = true;
  }
  const backlog = target.length - st.shownLen;
  if(backlog > 0){
    if(mode === 'reduced'){
      st.shownLen = target.length;
      st.charCarry = 0;
      textChanged = true;
    } else {
      // 自适应吐字速率：平稳基准（~52 字/秒）+ 积压比例追赶，突发分片时丝滑加速、追上后轻柔减速
      const baseRate = (mode === 'eco' ? 75 : 52) * (dt / 1000);
      const catchUp = backlog * (mode === 'eco' ? 0.24 : 0.145) * (dt / 16.67);
      st.charCarry += Math.max(baseRate, catchUp);
      const step = Math.floor(st.charCarry);
      if(step >= 1){
        st.charCarry -= step;
        const nextLen = aiReasoningClampLen(target, st.shownLen + step);
        if(nextLen !== st.shownLen){
          st.shownLen = nextLen;
          textChanged = true;
        }
      }
    }
  } else {
    st.charCarry = 0;
  }

  if(textChanged){
    st.prevIn.textContent = target.slice(0, st.shownLen);
    // 仅在字符实际更新后每帧最多测量一次，避免高频同步重排
    const cw = st.prev.clientWidth;
    const sw = st.prevIn.scrollWidth;
    st.targetShift = Math.max(0, sw - cw);
  }

  // 若用户已手动展开查看全文，按 rAF 节流同步正文（未展开时延迟到点击或收尾再写，节省 DOM 开销）
  if(st.bodyDirty && st.wrap.classList.contains('open')){
    st.bodyDirty = false;
    st.bodyC.textContent = st.text;
  }

  // 水平位移：减弱档直接落位；标准/节能档走帧率无关指数阻尼平滑追随
  const diff = st.targetShift - st.curShift;
  if(mode === 'reduced' || Math.abs(diff) < 0.25){
    st.curShift = st.targetShift;
  } else {
    const tau = mode === 'eco' ? 42 : 70;
    const alpha = 1 - Math.exp(-dt / tau);
    st.curShift += diff * alpha;
  }
  st.shiftPx = st.curShift;
  st.prevIn.style.transform = st.curShift > 0.05 ? ('translate3d(' + (-st.curShift).toFixed(2) + 'px, 0, 0)') : 'translate3d(0, 0, 0)';
  st.prev.classList.toggle('has-left-fade', st.curShift > 2);

  if(st.shownLen < target.length || Math.abs(st.targetShift - st.curShift) >= 0.25){
    aiReasoningSchedule(st);
  } else {
    st.lastFrameTs = 0;
  }
}

function aiReasoningSchedule(st){
  if(!st || st.done || st.rafId) return;
  if(typeof requestAnimationFrame === 'function'){
    st.rafId = requestAnimationFrame(function(ts){ aiReasoningTick(st, ts); });
  } else {
    st.rafId = setTimeout(function(){ aiReasoningTick(st, Date.now()); }, 16);
  }
}

function aiReasoningCancelRaf(st){
  if(!st || !st.rafId) return;
  if(typeof cancelAnimationFrame === 'function' && typeof st.rafId === 'number') cancelAnimationFrame(st.rafId);
  else clearTimeout(st.rafId);
  st.rafId = 0;
  st.lastFrameTs = 0;
}

const AI_PHASE_LABELS = {
  get reading_flows(){ return QI18N.t('aic.ph_reading_flows'); },
  get waiting_prev(){ return QI18N.t('aic.ph_waiting_prev'); },
  get assembling_context(){ return QI18N.t('aic.ph_assembling'); },
  get calling_model(){ return QI18N.t('aic.ph_calling'); },
  get compacting_retry(){ return QI18N.t('aic.ph_compacting'); },
  get connecting(){ return QI18N.t('aic.ph_calling'); },
  get thinking_hidden(){ return QI18N.t('aic.ph_thinking'); },
};

function aiPendingFormatDuration(ms){
  const clamped = Math.max(0, Number(ms) || 0);
  if(clamped < 60000){
    return (clamped / 1000).toFixed(1) + 's';
  }
  const totalSec = Math.floor(clamped / 1000);
  const m = Math.floor(totalSec / 60);
  const s = String(totalSec % 60).padStart(2, '0');
  return QI18N.t('aic.dur_ms_short', { m, s });
}

function aiPendingStopTimer(p){
  if(!p) return;
  if(p.timer){ clearInterval(p.timer); p.timer = 0; }
}

function aiPendingDestroyNow(p){
  if(!p) return;
  aiPendingStopTimer(p);
  if(p.fadeTimer){ clearTimeout(p.fadeTimer); p.fadeTimer = 0; }
  if(p.el && p.el.parentNode) p.el.parentNode.removeChild(p.el);
}

function aiPendingShow(live, phase){
  if(!live) return null;
  if(live.pend && live.pend.el && live.pend.el.parentNode && !live.pend.leaving){
    aiPendingSetPhase(live, phase);
    return live.pend;
  }
  if(live.pend) aiPendingDestroyNow(live.pend);
  const turn = aiTurnEnsure(live);
  if(!turn) return null;
  const key = AI_PHASE_LABELS[phase] ? phase : 'calling_model';
  const text = AI_PHASE_LABELS[key];
  const el = aiEl('div', 'ai-pend');
  el.setAttribute('role', 'status');
  el.setAttribute('aria-live', 'polite');
  const head = aiEl('div', 'ai-pend-head');
  const ico = aiEl('span', 'ai-rsn-ico'); ico.innerHTML = AI_RSN_BRAIN;
  const label = aiEl('span', 'ai-rsn-shine', text);
  const dot = aiEl('span', 'ai-pend-dot', '·');
  const timeEl = aiEl('span', 'ai-pend-time', '0.0s');
  head.appendChild(ico); head.appendChild(label); head.appendChild(dot); head.appendChild(timeEl);
  el.appendChild(head);
  turn.appendChild(el);
  const p = { el: el, label: label, timeEl: timeEl, phase: key, t0: Date.now(), timer: 0, fadeTimer: 0, leaving: false };
  p.timer = setInterval(function(){
    if(!p.el || !p.el.parentNode || p.leaving){ aiPendingStopTimer(p); return; }
    p.timeEl.textContent = aiPendingFormatDuration(Date.now() - p.t0);
  }, 100);
  live.pend = p;
  if(typeof aiSetStatus === 'function') aiSetStatus(text + '…');
  aiScroll();
  return p;
}

function aiPendingSetPhase(live, phase){
  if(!live) return;
  const key = AI_PHASE_LABELS[phase] ? phase : 'calling_model';
  if(!live.pend || !live.pend.el || !live.pend.el.parentNode || live.pend.leaving){
    aiPendingShow(live, key);
    return;
  }
  const p = live.pend;
  p.phase = key;
  const text = AI_PHASE_LABELS[key];
  p.label.textContent = text;
  if(typeof aiSetStatus === 'function') aiSetStatus(text + '…');
}

function aiPendingClear(live, immediate){
  if(!live || !live.pend) return;
  const p = live.pend;
  live.pend = null;
  aiPendingStopTimer(p);
  if(immediate || aiReasoningMotionMode() === 'reduced' || !p.el || !p.el.parentNode){
    aiPendingDestroyNow(p);
    return;
  }
  p.leaving = true;
  p.el.classList.add('ai-pend-leaving');
  p.fadeTimer = setTimeout(function(){ aiPendingDestroyNow(p); }, 190);
}

function aiReasoningUpgradeFromPending(turn, live){
  const p = live ? live.pend : null;
  if(p && p.el && p.el.parentNode === turn && !p.leaving){
    live.pend = null;
    aiPendingStopTimer(p);
    const st = aiReasoningCreateIn(turn);
    if(st){
      turn.insertBefore(st.wrap, p.el);
      if(!Array.isArray(live.rsnAll)) live.rsnAll = [];
      live.rsnAll.push(st);
    }
    aiPendingDestroyNow(p);
    return st;
  }
  aiPendingClear(live, true);
  return aiTurnReasoning(live);
}

// container 缺省 = #aiChat（旧行为）；分段流传当轮容器 ⇒ 思考段与正文段交替出现在同一轮内。
function aiReasoningCreateIn(container){
  const chat = container || document.getElementById('aiChat'); if(!chat) return null;
  const wrap = aiEl('div', 'ai-rsn');
  const head = aiEl('div', 'ai-rsn-head');
  head.setAttribute('role', 'button');
  head.setAttribute('tabindex', '0');
  head.setAttribute('aria-expanded', 'false');
  const ico = aiEl('span', 'ai-rsn-ico'); ico.innerHTML = AI_RSN_BRAIN;
  const label = aiEl('span', 'ai-rsn-shine', QI18N.t('aic.thinking_now'));
  const dot = aiEl('span', 'ai-rsn-dot', '·');
  const prev = aiEl('span', 'ai-rsn-prev');
  const prevIn = aiEl('span', 'ai-rsn-prev-in', '');
  prev.appendChild(prevIn);
  const caret = aiEl('span', 'ai-rsn-caret'); caret.innerHTML = AI_RSN_CHEVRON;
  head.appendChild(ico); head.appendChild(label); head.appendChild(dot); head.appendChild(prev); head.appendChild(caret);
  const body = aiEl('div', 'ai-rsn-body');
  const bodyC = aiEl('div', 'ai-rsn-body-c', '');
  body.appendChild(aiEl('div', 'ai-rsn-body-t', QI18N.t('aic.thought_proc')));
  body.appendChild(bodyC);
  body.hidden = true;
  wrap.appendChild(head); wrap.appendChild(body);
  chat.appendChild(wrap);
  const st = { wrap:wrap, head:head, label:label, dot:dot, prev:prev, prevIn:prevIn, caret:caret,
               body:body, bodyC:bodyC, text:'', t0:Date.now(), manual:false, done:false,
               prevFlat:'', targetFlat:'', shownLen:0, charCarry:0,
               curShift:0, targetShift:0, shiftPx:0, rafId:0, lastFrameTs:0, bodyDirty:false };
  const toggleOpen = function(){
    st.manual = true;
    const want = !wrap.classList.contains('open');
    if(want && st.bodyDirty){
      st.bodyDirty = false;
      st.bodyC.textContent = st.text;
    }
    wrap.classList.toggle('open', want);
    head.setAttribute('aria-expanded', want ? 'true' : 'false');
    if(window.QMOTION) QMOTION.animateHeight(body, want, { useHidden: true });
    else body.hidden = !want;
  };
  head.onclick = toggleOpen;
  head.onkeydown = function(e){
    if(e.key === 'Enter' || e.key === ' '){ e.preventDefault(); toggleOpen(); }
  };
  return st;
}
// 收尾**本轮全部**思考段。多段流下一轮可能有多个 `.ai-rsn`，
// 只结束最后一个会让前面的段卡在「正在思考」（且不显耗时）—— 实测缺陷。
function aiReasoningFinalize(live){
  const all = (live && Array.isArray(live.rsnAll)) ? live.rsnAll : [];
  const list = all.length ? all : [live && live.rsn];
  list.forEach(function(s){ aiReasoningFinalizeOne(s); });
}

function aiReasoningEvent(ev, live){
  if(!aiReasoningEnabled()){
    // 关闭思考显示时不展示预览与展开体，仅把等待行切为「思考中 · X.Xs」，收到正文后淡出。
    aiPendingSetPhase(live, 'thinking_hidden');
    aiScroll();
    return;
  }
  if(!live.rsn || live.rsnAfterText || live.rsn.done){
    const turn = aiTurnEnsure(live);
    live.rsn = turn ? aiReasoningUpgradeFromPending(turn, live) : aiTurnReasoning(live);
    live.rsnAfterText = false;
    // 新思考段 ⇒ 之后的正文要**另起一段**（否则会追加到上一段正文气泡后面）
    live.segText = null;
    if(typeof aiSetStatus === 'function') aiSetStatus(QI18N.t('aic.thinking_dots'));
  }
  if(!live.rsn) return;
  const st = live.rsn;
  st.text += (ev.content || '');
  st.bodyDirty = true;
  const flat = aiReasoningFlat(st.text);
  if(flat !== st.targetFlat){
    st.targetFlat = flat;
    st.prevFlat = flat;
    aiReasoningSchedule(st);
  }
  aiScroll();
}

// 收尾**单个**思考段（正文开始 / 工具调用 / 整轮结束 / 停止时立即调用）。
function aiReasoningFinalizeOne(st){
  if(!st || st.done) return;
  st.done = true;
  aiReasoningCancelRaf(st);
  if(st.bodyDirty){
    st.bodyDirty = false;
    st.bodyC.textContent = st.text;
  }
  const dur = aiReasoningFormatDuration(Date.now() - st.t0);
  st.label.classList.remove('ai-rsn-shine');
  st.label.classList.add('ai-rsn-done-lbl');
  st.label.textContent = QI18N.t('aic.thought_dur', { dur });
  st.wrap.classList.add('ai-rsn-done');
  st.prevFlat = '';
  st.targetFlat = '';
  st.shiftPx = 0;
  st.curShift = 0;
  st.targetShift = 0;

  const finishCollapsePreview = function(){
    st.dot.style.display = 'none';
    st.prev.style.display = 'none';
    st.prev.style.maxWidth = '';
    st.prev.classList.remove('has-left-fade');
    st.prevIn.textContent = '';
    st.prevIn.style.transform = '';
    st.prevIn.style.setProperty('--ai-rsn-shift', '0px');
    st.prevIn.classList.remove('ai-rsn-tail');
    st.wrap.classList.remove('ai-rsn-collapsing');
  };

  const mode = aiReasoningMotionMode();
  const prevW = st.prev ? st.prev.getBoundingClientRect().width : 0;
  if(mode === 'reduced' || prevW <= 1){
    finishCollapsePreview();
  } else {
    // 锁住当前宽度后在下一帧过渡到 max-width:0 + opacity:0，视觉丝滑收拢为持续时间
    st.prev.style.maxWidth = Math.ceil(prevW) + 'px';
    const startCollapse = function(){
      st.wrap.classList.add('ai-rsn-collapsing');
      const baseMs = (window.QMOTION && QMOTION.dur) ? QMOTION.dur('--m-base', 220) : 220;
      const fallbackMs = Math.max(120, baseMs + 60);
      if(window.QMOTION && typeof QMOTION.waitTransition === 'function'){
        QMOTION.waitTransition(st.prev, 'max-width', fallbackMs, finishCollapsePreview);
      } else {
        let settled = false;
        let timer = 0;
        const onEnd = function(ev){
          if(ev && (ev.target !== st.prev || ev.propertyName !== 'max-width')) return;
          if(settled) return;
          settled = true;
          clearTimeout(timer);
          st.prev.removeEventListener('transitionend', onEnd);
          finishCollapsePreview();
        };
        st.prev.addEventListener('transitionend', onEnd);
        timer = setTimeout(function(){ onEnd(null); }, fallbackMs);
      }
    };
    if(typeof requestAnimationFrame === 'function') requestAnimationFrame(startCollapse);
    else startCollapse();
  }

  // 若用户未手动展开详情体，确保收起并保持历史滚动位置稳定
  if(!st.manual && st.wrap.classList.contains('open')){
    const c = document.getElementById('aiChat');
    const hBefore = c ? c.scrollHeight : 0;
    st.wrap.classList.remove('open');
    st.head.setAttribute('aria-expanded', 'false');
    if(window.QMOTION) QMOTION.animateHeight(st.body, false, { useHidden: true });
    else st.body.hidden = true;
    if(c){
      if(_aiFollow){
        aiScroll();
      } else {
        const shrink = hBefore - c.scrollHeight;
        if(shrink > 0 && st.wrap.getBoundingClientRect().top < c.getBoundingClientRect().top)
          c.scrollTop = Math.max(0, c.scrollTop - shrink);
      }
    }
  }
}
/* Markdown 重渲节流：流式下 delta 极密集，逐帧重渲会明显卡顿。
   用 requestAnimationFrame 合并同一帧内的多次变更；停止后再补一次 flush 保证落盘。 */
function aiScheduleMarkdown(live, seg){
  if(live.mdRaf) return;
  live.mdTarget = seg;
  const run = function(){
    live.mdRaf = 0;
    // 目标段 = 这份 md 源所属的那一段（mdTarget），不是「当前正在写的段」
    const target = live.mdTarget;
    if(!live.mdDirty || !target) return;
    live.mdDirty = false;
    target.innerHTML = aiMdRender(live.mdText || '');
    // ⚠ 重渲改变高度 ⇒ 必须在**写完之后**再决定是否贴底（顺序错位会让底边反复上下抖）
    aiScroll();
  };
  if(typeof requestAnimationFrame === 'function'){ live.mdRaf = requestAnimationFrame(run); }
  else { live.mdRaf = setTimeout(run, 16); }
}
function aiFlushMarkdown(live){
  if(live.mdRaf){
    if(typeof cancelAnimationFrame === 'function' && typeof live.mdRaf === 'number') cancelAnimationFrame(live.mdRaf);
    else clearTimeout(live.mdRaf);
    live.mdRaf = 0;
  }
  if(live.mdDirty && live.mdTarget){ live.mdDirty = false; live.mdTarget.innerHTML = aiMdRender(live.mdText || ''); }
  aiScroll();     // 收尾最后落一次盘 ⇒ 跟随态下同帧补到底（否则末段会被截断在视口外）
}

/* 见 SPEC/ref §1 */
const AI_TL_ICONS = {
  read_file: qSvg('ic_editor_raw', ''),
  list_dir: qSvg('ic_action_folder_collapse', ''),
  search_files: qSvg('ui_search', ''),
  write_file: qSvg('ic_action_save', ''),
  edit_file: qSvg('ic_capture_rewrite', ''),
  shell: qSvg('ic_bar_console', ''),
  web_fetch: qSvg('ic_editor_web', ''),
  web_search: qSvg('ic_editor_web', ''),
  replay: qSvg('ic_action_resend', ''),
  rewrite_rules_crud: qSvg('ic_capture_rewrite', ''),
  breakpoint_rules_crud: qSvg('ic_capture_breakpoint', ''),
  gateway_rules_crud: qSvg('ic_capture_gateway', ''),
  export_har: qSvg('ic_action_export', ''),
  capture_control: qSvg('ic_tab_capture', ''),
  update_plan: qSvg('ic_action_clipboard', ''),
  spawn_agent: qSvg('ic_group', ''),
  list_flows: qSvg('ic_state_list_table', ''),
  get_flow: qSvg('ic_editor_raw', ''),
  read_other_flows: qSvg('ic_tab_collection', ''),
  get_stats: qSvg('ui_stats', ''),
  get_raw: qSvg('ic_action_raw', ''),
  throttle_rules_crud: qSvg('ic_capture_network_throttling', ''),
  mirror_rules_crud: qSvg('ic_capture_mirror', ''),
  script_rules_crud: qSvg('ic_capture_script', ''),
  list_devices: qSvg('ic_device_iphone', ''),
  begin_debug_session: qSvg('ic_state_engine_started', ''),
  end_debug_session: qSvg('ic_state_engine_stopped', ''),
  '__default': qSvg('ic_tab_toolbox', '')
};

function aiIconSpan(cls, svg){
  const s = aiEl('span', cls);
  s.innerHTML = svg || AI_TL_ICONS['__default'];
  return s;
}
function aiToolIcon(name){ return AI_TL_ICONS[name] || AI_TL_ICONS['__default']; }

function aiToolArg(name, argsRaw){
  let a = {};
  try{ a = JSON.parse(argsRaw || '{}') || {}; }catch(e){ a = {}; }
  const cut = function(v, n){
    const s = String(v == null ? '' : v).replace(/\s+/g, ' ').trim();
    return s.length > n ? s.slice(0, n) + '…' : s;
  };
  switch(name){
    case 'shell': return cut(a.command, 90);
    case 'read_file': case 'write_file': case 'edit_file': case 'list_dir': case 'export_har': return cut(a.path, 80);
    case 'search_files': case 'web_search': return cut(a.query, 60);
    case 'web_fetch': return cut(a.url, 80);
    case 'replay': return cut(a.flowId, 40);
    case 'rewrite_rules_crud': case 'breakpoint_rules_crud': case 'gateway_rules_crud': return cut(a.action, 24);
    case 'capture_control': return cut(a.action, 20);
    case 'update_plan': return (a.steps && a.steps.length) ? (QI18N.t('aic.n_steps', { n: a.steps.length })) : '';
    case 'spawn_agent': return cut(a.task, 60);
    default:
      for(const k in a){ if(typeof a[k] === 'string' && a[k]) return cut(a[k], 60); }
      return '';
  }
}

// 元信息：耗时（全工具）· shell 退出码/超时 · edit/write 的 ±行数。
function aiToolMetaText(ev){
  const parts = [];
  if(ev && typeof ev.durationMs === 'number' && ev.durationMs >= 0) parts.push(ev.durationMs + 'ms');
  const m = ev && ev.meta;
  if(m){
    if(m.timedOut) parts.push(QI18N.t('aic.timed_out'));
    else if(m.exitCode !== undefined && m.exitCode !== null) parts.push(QI18N.t('aic.exit_code_n', { code: m.exitCode }));
    if(m.added !== undefined || m.removed !== undefined) parts.push('+' + (m.added || 0) + ' -' + (m.removed || 0));
  }
  return parts.join(' · ');
}

function aiToolCard(ev, container){
  const name = (ev && ev.tool) || 'tool';
  const wrap = aiEl('div', 'ai-tl');
  const hd = aiEl('div', 'ai-hd');
  hd.appendChild(aiIconSpan('ai-hd-ico', aiToolIcon(name)));
  hd.appendChild(aiEl('span', 'ai-hd-name', name));
  const argTxt = aiToolArg(name, ev && ev.args);
  if(argTxt) hd.appendChild(aiEl('span', 'ai-hd-arg', argTxt));
  const meta = aiEl('span', 'ai-hd-meta');
  const spin = aiEl('span', 'ai-spin');
  meta.appendChild(spin);
  hd.appendChild(meta);
  hd.appendChild(aiIconSpan('ai-hd-caret', AI_RSN_CHEVRON));
  wrap.appendChild(hd);
  const bd = aiEl('div', 'ai-bd');
  bd.hidden = true;
  wrap.appendChild(bd);
  const st = { wrap:wrap, hd:hd, bd:bd, meta:meta, spin:spin, name:name, open:false };
  hd.onclick = function(){
    st.open = !st.open;
    wrap.classList.toggle('open', st.open);
    if(window.QMOTION) QMOTION.animateHeight(bd, st.open, { useHidden: true });
    else bd.hidden = !st.open;
  };
  wrap.__setResult = function(ev2){
    if(st.spin && st.spin.parentNode) st.spin.parentNode.removeChild(st.spin);
    st.meta.textContent = aiToolMetaText(ev2);
    bd.innerHTML = '';
    if(st.name === 'shell'){
      let a = {};
      try{ a = JSON.parse((ev && ev.args) || '{}') || {}; }catch(e){ a = {}; }
      if(a.command) bd.appendChild(aiEl('div', 'ai-sh-cmd', '$ ' + a.command));
      bd.appendChild(aiEl('div', 'ai-sh-out', (ev2 && ev2.result) || QI18N.t('aic.empty_paren')));
    }else{
      bd.appendChild(aiEl('pre', '', (ev2 && ev2.result) || QI18N.t('aic.empty_paren')));
    }
    if(ev2 && ev2.failed){
      wrap.classList.add('err');
      const btn = aiEl('button', 'btn sm ai-copybtn', 'Copy error');
      btn.type = 'button';
      btn.onclick = function(e){
        e.stopPropagation();
        qCopyText(String((ev2 && ev2.result) || ''), { silent: true });
      };
      bd.appendChild(btn);
      // 失败**自动展开**（让用户立刻看到错在哪）
      st.open = true; bd.hidden = false; wrap.classList.add('open');
    }
    aiScroll();
  };
  // container = 当轮容器（分段流：工具卡要落在该轮提问之下）；缺省 #aiChat 保持旧行为。
  const chat = container || document.getElementById('aiChat');
  if(chat){ chat.appendChild(wrap); aiScroll(); }
  return wrap;
}
/* ==================== 图片附件====================
   三种来源：Ctrl+V 粘贴 / 「图片」按钮选文件 / 拖拽到窗口；单张 ≤5MB、单轮 ≤4 张；
   当前模型 `supportsImages === false` 时**直接拦下并提示**（上游是权威，问一次即缓存）。 */
const AI_IMG_MAX = 5 * 1024 * 1024;
const AI_IMG_MAX_N = 4;

function aiImageExt(mime){
  const m = String(mime || '').toLowerCase();
  if(m.indexOf('jpeg') >= 0 || m.indexOf('jpg') >= 0) return 'jpg';
  if(m.indexOf('webp') >= 0) return 'webp';
  if(m.indexOf('gif') >= 0) return 'gif';
  return 'png';
}

function aiImagesPayload(){
  return (aiS.images || []).map(function(x){
    return { mime: x.mime, dataBase64: x.dataBase64, name: x.name };
  });
}

function aiImageRender(){
  const box = document.getElementById('aiImgs'); if(!box) return;
  box.innerHTML = '';
  const list = aiS.images || [];
  box.hidden = list.length === 0;
  list.forEach(function(x, i){
    const t = aiEl('span', 'ai-img');
    const im = document.createElement('img'); im.src = x.dataUrl; im.alt = x.name || '';
    const rm = aiEl('button', 'x', '×'); rm.type = 'button'; rm.dataset.tip = QI18N.t('ssl.btn_remove');
    rm.onclick = function(){ aiS.images.splice(i, 1); aiImageRender(); };
    t.appendChild(im); t.appendChild(rm);
    box.appendChild(t);
  });
  if(typeof aiSyncSendControls === 'function') aiSyncSendControls();
}

function aiImageClear(){
  aiS.images = [];
  aiImageRender();
}

// 问上游「当前模型支不支持图片」，按 profile 缓存（查不到/网络不通就放行，交给上游报错）。
function aiImageCheckModel(cb){
  // ：模型改成「接入点 × 模型」后，选择框的值不再是 profileId ⇒ 直接读当前状态。
  const pid = aiS.profileId || '';
  aiS.imageSupport = aiS.imageSupport || {};
  const ck = pid + '|' + (aiS.model || '');
  if(aiS.imageSupport[ck] !== undefined){ cb(aiS.imageSupport[ck]); return; }
  const want = String(aiS.model || '').trim();
  fetch(CORE + '/api/ai/models', {
    method: 'POST', headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({ profileId: pid })
  }).then(function(r){ return r.ok ? r.json() : null; }).then(function(j){
    const models = (j && j.models) || [];
    let ok = true;
    if(want){
      const hit = models.filter(function(m){ return m && m.id === want; })[0];
      if(hit && hit.supportsImages === false) ok = false;
    }
    aiS.imageSupport[ck] = ok;
    cb(ok);
  }).catch(function(){ aiS.imageSupport[ck] = true; cb(true); });
}

function aiImageAdd(file){
  if(!file) return;
  if(!/^image\//.test(file.type || '')){ toast('只能添加图片文件'); return; }
  if(file.size > AI_IMG_MAX){ toast(QI18N.t('aic.img_too_big', { name: file.name || '' })); return; }
  if((aiS.images || []).length >= AI_IMG_MAX_N){ toast(QI18N.t('aic.img_max_n', { n: AI_IMG_MAX_N })); return; }
  const rd = new FileReader();
  rd.onload = function(){
    const dataUrl = String(rd.result || '');
    const comma = dataUrl.indexOf(',');
    const b64 = comma >= 0 ? dataUrl.slice(comma + 1) : '';
    if(!b64) return;
    aiS.images = aiS.images || [];
    aiS.images.push({ mime: file.type, dataBase64: b64, dataUrl: dataUrl,
                      name: file.name || ('image.' + aiImageExt(file.type)) });
    aiImageRender();
  };
  rd.readAsDataURL(file);
}

function aiImageAddFiles(files){
  const arr = Array.prototype.slice.call(files || []).filter(function(f){ return /^image\//.test((f && f.type) || ''); });
  if(!arr.length) return;
  aiImageCheckModel(function(ok){
    if(!ok){ toast(QI18N.t('aic.no_vision')); return; }
    const room = Math.max(0, AI_IMG_MAX_N - (aiS.images || []).length); if(arr.length > room) toast(QI18N.t('aic.img_max_n', { n: AI_IMG_MAX_N })); arr.slice(0, room).forEach(aiImageAdd);
  });
}

// 历史缩略图点击放大（点任意处关闭）
function aiImageLightbox(url){
  const ov = aiEl('div', 'ai-lb');
  const im = document.createElement('img'); im.src = url;
  ov.appendChild(im);
  ov.onclick = function(){ if(ov.parentNode) ov.parentNode.removeChild(ov); };
  document.body.appendChild(ov);
}
function aiPlanCard(ev, live){
  const steps = (ev && ev.steps) || [];
  const st = (ev && ev.planStatus) || [];
  let card = live ? live.planEl : null;
  if(!card || !card.parentNode){
    card = aiEl('div', 'ai-plan');
    const hd = aiEl('div', 'ai-plan-hd');
    hd.appendChild(aiEl('span', 'ai-plan-ttl', QI18N.t('aic.exec_plan')));
    hd.insertBefore(aiIconSpan('ai-plan-ico', aiToolIcon('update_plan')), hd.firstChild);
    hd.appendChild(aiEl('span', 'ai-plan-prog', ''));
    card.appendChild(hd);
    card.appendChild(aiEl('div', 'ai-plan-steps'));
    if(live) live.planEl = card;
    // 与工具卡同口径：计划卡落在**当轮容器**里，卡之后的正文才排在卡下面
    const host = (live && aiTurnEnsure(live)) || document.getElementById('aiChat');
    if(host) host.appendChild(card);
  }
  let done = 0, doing = 0;
  const statuses = steps.map(function(_, i){
    const s = String(st[i] || 'pending');
    if(s === 'done') done++; else if(s === 'doing') doing++;
    return s;
  });
  const prog = card.querySelector('.ai-plan-prog');
  if(prog) prog.textContent = QI18N.t('aic.plan_prog', { done, total: steps.length }) + (doing ? QI18N.t('aic.plan_doing', { n: doing }) : '');
  const body = card.querySelector('.ai-plan-steps');
  if(body){
    body.innerHTML = '';
    steps.forEach(function(txt, i){
      const s = statuses[i];
      const row = aiEl('div', 'ai-plan-step ' + s);
      row.appendChild(aiEl('span', 'ai-plan-mark', s === 'done' ? '✓' : (s === 'doing' ? '◐' : '○')));
      row.appendChild(aiEl('span', 'ai-plan-txt', String(txt == null ? '' : txt)));
      body.appendChild(row);
    });
  }
  aiScroll();
  return card;
}
