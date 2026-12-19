/* ==================== 设置抽屉「AI」分区====================
   自成一套读/写函数，与既有 /api/proxy/config 的设置项收集/保存逻辑互不干涉：
     · 读：GET  /api/ai/config（含 profiles / presets / templates）
     · 写：POST /api/ai/config（**局部更新**）—— profiles 键 = **整表覆盖**，逐条按 ID 处理 Key：
           apiKey 非空 = 设新 Key；留空且不勾 clearKey = 保留；clearKey = true = 清除；id 留空 = 后端分配。
     · 测：POST /api/ai/ping {profileId}
   ⚠ `ai.DecodeUpdate` 用 DisallowUnknownFields（**对嵌套 struct 也生效**）⇒ 不能把 GET 回来的
     profile 原样回传（带 hasKey 会整包 400），必须先过 setAiProfilePayload 过滤（见该函数注释）。 */
const AI_CFG_SYNC_KEY = 'qing.ai.cfg.sync';
function signalAiConfigSync(){ try{ localStorage.setItem(AI_CFG_SYNC_KEY, Date.now() + ':' + Math.random()); }catch(e){} }
const setAiS = { cfg: null, presets: [], profiles: [], models: [], tasks: [], editingId: '', taskEditingId: '', bound: false };

function setAiById(id){ return document.getElementById(id); }
function setAiEl(tag, cls, txt){
  const e = document.createElement(tag);
  if(cls) e.className = cls;
  if(txt != null) e.textContent = txt;
  return e;
}
function setAiStatus(text, isErr){
  const e = setAiById('setAiStatus') || setAiById('setHint'); if(!e) return;
  e.textContent = text || '';
  e.classList.toggle('err', !!isErr);
  e.style.color = isErr ? 'var(--red)' : (text ? 'var(--fg3)' : '');
}
function setAiEditorHint(text, isErr){
  const e = setAiById('setAiEditorHint'); if(!e) return;
  e.textContent = text || '';
  e.style.color = isErr ? 'var(--red)' : 'var(--fg3)';
}
// 回传 profile：只保留后端 ai.Profile 认识的字（剔除 hasKey 等只读字段），否则 DecodeUpdate 会 400。
function setAiProfilePayload(p){
  const o = {id: p.id || '', name: p.name || '', baseUrl: p.baseUrl || '', model: p.model || ''};
  // models 恒为数组（显式 [] 才能清空清单；nil/缺省会被后端当作「保留旧值」）。
  o.models = Array.isArray(p.models) ? p.models.slice() : [];
  if(p.toolMode) o.toolMode = p.toolMode;
  if(p.headers) o.headers = p.headers;
  if(p.extraBody) o.extraBody = p.extraBody;
  if(p.temperature !== undefined && p.temperature !== null) o.temperature = p.temperature;
  if(p.maxTokens !== undefined && p.maxTokens !== null) o.maxTokens = p.maxTokens;
  if(p.apiKey) o.apiKey = p.apiKey;
  if(p.clearKey) o.clearKey = true;
  if(p.reasoning === true || p.reasoning === false) o.reasoning = p.reasoning;
  if(p.reasoningEffort) o.reasoningEffort = p.reasoningEffort;
  return o;
}
async function setAiPost(body){
  const res = await fetch(CORE + '/api/ai/config', {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify(body)
  });
  if(!res.ok){ throw new Error((await res.text()) || ('HTTP ' + res.status)); }
  const data = await res.json();
  signalAiConfigSync();
  if(typeof window.aiReloadConfigFromServer === 'function'){
    try{ window.aiReloadConfigFromServer(); }catch(e){}
  }
  return data;
}
function setAiApplyPayload(j, opts){
  opts = opts || {};
  const cfg = (j && j.config) || {};
  setAiS.cfg = cfg;
  setAiS.effectiveWorkDir = (j && j.effectiveWorkDir) || cfg.effectiveWorkDir || '';
  setAiS.profiles = (cfg.profiles || []).map(function(p){ return Object.assign({}, p); });
  setAiS.presets = (j && j.presets) || [];
  setAiS.tasks = (cfg.tasks || []).map(function(t){ return Object.assign({}, t); });
  const suEl = setAiById('setAiSearchUrl');
  if(suEl) suEl.placeholder = (j && j.effectiveSearchUrl) || 'https://cn.bing.com/search?q={q}';
  setAiRenderSearchProviders(j && j.searchProviders);
  setAiTaskRender();
  setAiRenderPresets();
  setAiRenderProfiles();
  if(!opts.skipForm) setAiFillForm(cfg);
  setAiSyncWorkDirEffective();
}
function setAiSyncWorkDirEffective(){
  const box = setAiById('setAiWorkDirEffective');
  const inp = setAiById('setAiWorkDir');
  if(!box) return;
  const blank = !(inp && String(inp.value || '').trim());
  const eff = setAiS.effectiveWorkDir || '';
  if(!eff || !blank){
    box.hidden = true;
    box.textContent = '';
    return;
  }
  box.textContent = '当前实际生效：' + eff;
  box.hidden = false;
}
function setAiSyncNativeDirButtons(){
  const on = !!window.__nativeDialogs;
  const pk = setAiById('setAiWorkDirPick');
  const op = setAiById('setAiWorkDirOpen');
  if(pk) pk.hidden = !on;
  if(op) op.hidden = !on;
}
async function setAiLoad(){
  setAiStatus('载入中…', false);
  try{
    const res = await fetch(CORE + '/api/ai/config', {cache: 'no-store'});
    if(!res.ok) throw new Error('HTTP ' + res.status);
    setAiApplyPayload(await res.json());
    setAiStatus('', false);
  }catch(e){
    setAiStatus('读取 AI 配置失败：' + ((e && e.message) || e), true);
  }
}
function setAiFillForm(cfg){
  const set = function(id, v){ const e = setAiById(id); if(e) e.value = v; };
  const chk = function(id, v){ const e = setAiById(id); if(e) e.checked = !!v; };
  set('setAiPerm', cfg.defaultPermission || 'approve');
  set('setAiSendMode', cfg.sendMode === 'interrupt' ? 'interrupt' : 'queue');
  set('setAiWorkDir', cfg.workDir || '');
  chk('setAiHistory', !!cfg.historyEnabled);
  chk('setAiShowReasoning', cfg.showReasoning !== false);
  set('setAiMaxSteps', cfg.maxSteps ? String(cfg.maxSteps) : '');
  set('setAiTokenBudget', cfg.tokenBudget ? String(cfg.tokenBudget) : '');
  set('setAiToolOutputLimit', cfg.toolOutputLimit ? String(cfg.toolOutputLimit) : '');
  set('setAiApprovalTimeoutSec', cfg.approvalTimeoutSec ? String(cfg.approvalTimeoutSec) : '');
  set('setAiSearchUrl', cfg.searchUrl || '');
  set('setAiSearchProvider', cfg.searchProvider || '');
  const skEl = setAiById('setAiSearchKey');
  if(skEl){ skEl.value = ''; skEl.placeholder = cfg.hasSearchKey ? '已设置（留空 = 不改）' : '未设置'; }
  const skc = setAiById('setAiSearchKeyClear'); if(skc) skc.checked = false;
  if(typeof qsSyncEl === 'function'){
    ['setAiPerm', 'setAiSendMode', 'setAiSearchProvider'].forEach(function(id){
      const el = setAiById(id); if(el) qsSyncEl(el);
    });
  }
  setAiSyncWorkDirEffective();
  setAiSyncNativeDirButtons();
}
function setAiRenderPresets(){
  const sel = setAiById('setAiPreset'); if(!sel) return;
  sel.innerHTML = '';
  const custom = setAiEl('option', '', '自定义'); custom.value = '';
  sel.appendChild(custom);
  (setAiS.presets || []).forEach(function(p){
    const o = setAiEl('option', '', p.name || p.id); o.value = p.id;
    sel.appendChild(o);
  });
}
// 接入点卡片：一行摘要（名称 / 默认 / 模型 / Key），点整行展开编辑器。
function setAiRenderProfiles(){
  const box = setAiById('setAiProfiles'); if(!box) return;
  box.innerHTML = '';
  const active = (setAiS.cfg && setAiS.cfg.activeProfile) || '';
  const list = setAiS.profiles || [];
  const hint = setAiById('setAiProfilesHint');
  if(hint) hint.textContent = list.length ? ('共 ' + list.length + ' 个接入点，点击卡片展开编辑') : '暂无接入点，点击右侧按钮新增';
  if(!list.length){
    const em = setAiEl('div', 'ai-set-hint', '暂无接入点');
    box.appendChild(em);
    return;
  }
  list.forEach(function(p){
    const card = setAiEl('div', 'ai-pf');
    const hd = setAiEl('div', 'ai-pf-hd');
    const nm = setAiEl('div', 'ai-pf-nm', p.name || p.id || '(未命名)');
    if(p.id && p.id === active) nm.appendChild(setAiEl('span', 'ai-set-badge def', '默认'));
    const meta = setAiEl('div', 'ai-pf-meta');
    const ms = (p.models && p.models.length) ? p.models : (p.model ? [p.model] : []);
    if(p.baseUrl){
      const host = setAiEl('span', 'ai-pf-host', String(p.baseUrl).replace(/^https?:\/\//, ''));
      // GAP-5：.ai-pf-host 是内容值（max-width+ellipsis），截断时共享层会给全文，
  // 挂 title 只造成「未截断也弹」，且截断场景会被共享层压过、根本没起作用。
  // host.title = p.baseUrl;
      meta.appendChild(host);
    }
    meta.appendChild(setAiEl('span', '', p.model || (ms[0] || '未设模型')));
    meta.appendChild(setAiEl('span', '', ms.length + ' 个模型'));
    meta.appendChild(setAiEl('span', 'ai-set-badge ' + (p.hasKey ? 'ok' : 'no'), p.hasKey ? '已设 Key' : '无 Key'));
    meta.appendChild(setAiEl('span', 'ai-ctxcaret', '▾'));
    hd.appendChild(nm); hd.appendChild(meta);
    hd.onclick = function(){ setAiOpenEditor(p.id); };
    card.appendChild(hd);
    box.appendChild(card);
  });
}
function setAiEditorSnapshot(){
  const val = function(id){ const e = setAiById(id); return e ? String(e.value || '') : ''; };
  const chk = function(id){ return !!(setAiById(id) || {}).checked; };
  return JSON.stringify({
    name: val('setAiPfName').trim(),
    baseUrl: val('setAiPfBase').trim(),
    apiKey: val('setAiPfKey'),
    clearKey: chk('setAiPfClearKey'),
    toolMode: val('setAiPfToolMode'),
    models: (setAiS.editorModels || []).slice(),
    def: setAiS.editorDefault || '',
    reasoning: chk('setAiPfReason'),
    effort: val('setAiPfEffort')
  });
}
function setAiEditorDirty(){
  const ed = setAiById('setAiEditor');
  if(!ed || ed.hidden) return false;
  return setAiEditorSnapshot() !== (setAiS.editorBaseline || '');
}
async function setAiRequestCloseEditor(){
  if(setAiEditorDirty()){
    const ok = await openConfirm({ text: '接入点编辑有未保存的改动，确定放弃？', okText: '放弃修改' });
    if(!ok) return false;
  }
  setAiCloseEditor();
  return true;
}
function setAiOpenEditor(id){
  setAiS.editingId = id || '';
  const ed = setAiById('setAiEditor'); if(!ed) return;
  const p = id ? (setAiS.profiles || []).filter(function(x){ return x.id === id; })[0] : null;
  const title = setAiById('setAiEditorTitle'); if(title) title.textContent = id ? '编辑接入点' : '新增接入点';
  const set = function(x, v){ const e = setAiById(x); if(e) e.value = v; };
  set('setAiPreset', '');
  set('setAiPfName', p ? (p.name || '') : '');
  set('setAiPfBase', p ? (p.baseUrl || '') : '');
  set('setAiPfKey', '');
  set('setAiPfToolMode', (p && p.toolMode && p.toolMode !== 'auto') ? p.toolMode : '');
  const k = setAiById('setAiPfKey');
  if(k) k.placeholder = id ? 'API Key（留空 = 不改动已存的 Key）' : 'API Key';
  const ck = setAiById('setAiPfClearKey'); if(ck) ck.checked = false;
  const ckRow = setAiById('setAiPfClearKeyRow'); if(ckRow) ckRow.style.display = id ? 'flex' : 'none';
  const delRow = setAiById('setAiEditorDel'); if(delRow) delRow.hidden = !id;
  // 模型清单（编辑器内本地状态；点「确定」才落盘）
  let ms = (p && p.models && p.models.length) ? p.models.slice() : ((p && p.model) ? [p.model] : []);
  let def = (p && p.model) || (ms[0] || '');
  if(def && ms.indexOf(def) < 0) ms.unshift(def);
  setAiS.editorModels = ms;
  setAiS.editorDefault = def;
  setAiS.models = [];
  setAiRenderUpstream([]);
  setAiRenderEditorModels();
  set('setAiPfModel', def);
  const addIn = setAiById('setAiPfModelAdd'); if(addIn) addIn.value = '';
  setAiSyncReasonUI(def, {enable: p ? (p.reasoning !== false) : true, effort: (p && p.reasoningEffort) || ''});
  setAiEditorHint('', false);
  ed.hidden = false;
  if(typeof qsEnhance === 'function') qsEnhance(ed);
  if(typeof qsSyncEl === 'function'){
    ['setAiPreset', 'setAiPfEffort', 'setAiPfToolMode'].forEach(function(x){
      const el = setAiById(x); if(el) qsSyncEl(el);
    });
  }
  setAiS.editorBaseline = setAiEditorSnapshot();
  try{ ed.scrollIntoView({block: 'nearest'}); }catch(e){}
}
function setAiRenderEditorModels(){
  const box = setAiById('setAiPfModels'); if(!box) return;
  box.innerHTML = '';
  const list = setAiS.editorModels || [];
  const hint = setAiById('setAiPfModelsHint');
  if(hint) hint.textContent = list.length ? ('共 ' + list.length + ' 个') : '';
  if(!list.length){
    const em = setAiEl('div', 'ai-set-hint', '暂无模型（可直接在下面添加，或从上游获取）');
    box.appendChild(em);
    return;
  }
  list.forEach(function(m){
    const row = setAiEl('div', 'ai-mrow');
    row.dataset.model = m;
    row.appendChild(setAiEl('span', 'nm', m));
    if(m === setAiS.editorDefault) row.appendChild(setAiEl('span', 'def', '默认'));
    const bDef = setAiEl('button', 'btn sm', '设为默认'); bDef.type = 'button';
    bDef.onclick = function(){ setAiSetEditorDefault(m); };
    row.appendChild(bDef);
    const bDel = setAiEl('button', 'btn sm danger', '删除'); bDel.type = 'button';
    bDel.onclick = function(){
      if(m === setAiS.editorDefault){ setAiEditorHint('默认模型不能删除，先把别的设为默认', true); return; }
      setAiS.editorModels = (setAiS.editorModels || []).filter(function(x){ return x !== m; });
      setAiRenderEditorModels();
    };
    row.appendChild(bDel);
    box.appendChild(row);
  });
}
function setAiAddEditorModel(m){
  const name = String(m || '').trim();
  if(!name) return;
  const list = setAiS.editorModels || [];
  if(list.indexOf(name) >= 0){ setAiEditorHint('已经在清单里', true); return; }
  if(list.length >= 200){ setAiEditorHint('模型太多（上限 200）', true); return; }
  list.push(name);
  setAiS.editorModels = list;
  const becameDefault = !setAiS.editorDefault;
  if(becameDefault) setAiSetEditorDefault(name);
  setAiEditorHint('', false);
  setAiRenderEditorModels();
  setAiRenderUpstream(setAiS.models || []);
  if(becameDefault) setAiSyncReasonUI(name, {enable: true});
}
// 设为默认：同步隐藏值（保存时用）与思考/档位/能力行。
function setAiSetEditorDefault(m){
  setAiS.editorDefault = String(m || '');
  const el = setAiById('setAiPfModel'); if(el) el.value = setAiS.editorDefault;
  setAiSyncReasonUI(setAiS.editorDefault, {enable: true});
  setAiRenderEditorModels();
}
function setAiRenderUpstream(models){
  const box = setAiById('setAiPfUp'); if(!box) return;
  const cur = setAiS.editorModels || [];
  const up = (models || []).filter(function(m){ return m && m.id && cur.indexOf(m.id) < 0; });
  box.innerHTML = '';
  if(!up.length){ box.hidden = true; return; }
  box.hidden = false;
  up.forEach(function(m){
    const b = setAiEl('button', 'ai-upchip', '+ ' + ((m.name && m.name !== m.id) ? m.name : m.id));
    b.type = 'button';
    b.dataset.modelId = m.id;
    b.onclick = function(){ setAiAddEditorModel(m.id); };
    box.appendChild(b);
  });
}
function setAiCloseEditor(){
  const ed = setAiById('setAiEditor'); if(ed) ed.hidden = true;
  setAiS.editingId = '';
  setAiS.editorBaseline = '';
}
async function setAiSubmitEditor(opts){
  const keepOpen = !!(opts && opts.close === false);
  const val = function(id){ const e = setAiById(id); return e ? e.value : ''; };
  const name = String(val('setAiPfName')).trim();
  const baseUrl = String(val('setAiPfBase')).trim();
  const apiKey = val('setAiPfKey');
  const toolMode = val('setAiPfToolMode');
  const clearKey = !!(setAiById('setAiPfClearKey') || {}).checked;
  const reasonEl = setAiById('setAiPfReason');
  const reasoning = reasonEl ? !!reasonEl.checked : true;
  const reasonEffort = ((setAiById('setAiPfEffort') || {}).value) || '';
  if(!name && !baseUrl){ setAiEditorHint('至少填「名称」或「Base URL」', true); return; }
  let models = (setAiS.editorModels || []).slice();
  let model = setAiS.editorDefault || '';
  if(model && models.indexOf(model) < 0) models.unshift(model);
  if(!model && models.length) model = models[0];
  // 先取服务端最新：只覆盖「正在编辑的这一条」，其余接入点用最新值，
  // 避免设置页打开后、别处（AI 窗口的模型清单接口）新增的模型被整表覆盖抹掉。
  let base = (setAiS.profiles || []).slice();
  try{
    const rr = await fetch(CORE + '/api/ai/config', {cache: 'no-store'});
    if(rr.ok){ const jj = await rr.json(); base = (((jj || {}).config || {}).profiles || []).map(function(x){ return Object.assign({}, x); }); }
  }catch(e){ /* 取不到就用本地快照 */ }
  const prevIds = new Set(base.map(function(x){ return x && x.id; }));
  const list = base;
  const rec = {id: setAiS.editingId || '', name: name, baseUrl: baseUrl, model: model, models: models,
               toolMode: toolMode, hasKey: !!apiKey};
  if(apiKey) rec.apiKey = apiKey;
  if(clearKey) rec.clearKey = true;
  rec.reasoning = reasoning;
  if(reasonEffort) rec.reasoningEffort = reasonEffort;
  if(setAiS.editingId){
    let hit = -1;
    for(let i = 0; i < list.length; i++){ if(list[i].id === setAiS.editingId){ hit = i; break; } }
    if(hit >= 0){
      const merged = Object.assign({}, list[hit], {name: name, baseUrl: baseUrl, model: model, models: models, toolMode: toolMode});
      if(apiKey){ merged.apiKey = apiKey; merged.hasKey = true; }
      if(clearKey){ merged.clearKey = true; merged.hasKey = false; delete merged.apiKey; }
      merged.reasoning = reasoning;
      if(reasonEffort) merged.reasoningEffort = reasonEffort; else delete merged.reasoningEffort;
      list[hit] = merged;
    }else{
      // 编辑中但服务端已没有这条（另一端刚删）⇒ 中止；否则会「用无 Key 的新记录重建」。
      setAiEditorHint('该接入点已被删除，请重新载入后再保存', true);
      setAiStatus('保存中止：接入点已不存在', true);
      return;
    }
  }else{
    list.push(rec);
  }
  setAiEditorHint('保存中…', false);
  try{
    const j = await setAiPost({profiles: list.map(setAiProfilePayload)});
    setAiApplyPayload(j);
    if(keepOpen){
      if(!setAiS.editingId){
        const saved = (setAiS.profiles || []).find(function(x){ return x && x.id && !prevIds.has(x.id); });
        if(saved){
          setAiS.editingId = saved.id;
          const delRow = setAiById('setAiEditorDel'); if(delRow) delRow.hidden = false;
          const ckRow = setAiById('setAiPfClearKeyRow'); if(ckRow) ckRow.style.display = 'flex';
          const title = setAiById('setAiEditorTitle'); if(title) title.textContent = '编辑接入点';
        }
      }
      const keyIn = setAiById('setAiPfKey'); if(keyIn) keyIn.value = '';
      const ckIn = setAiById('setAiPfClearKey'); if(ckIn) ckIn.checked = false;
      setAiS.editorBaseline = setAiEditorSnapshot();
      setAiEditorHint('已保存', false);
    }else{
      setAiCloseEditor();
    }
    setAiStatus('已保存接入点', false);
    if(typeof toast === 'function') toast('已保存接入点');
  }catch(e){
    setAiEditorHint('保存失败：' + ((e && e.message) || e), true);
  }
}
async function setAiDeleteProfile(id){
  if(!id) return;
  const _okDel = await openConfirm({ text: '确定删除这个模型配置？', okText: '删除' });
  if(!_okDel) return;
  // 取服务端最新再过滤：避免用打开页面时的旧快照把别处新增的接入点/模型一起抹掉。
  let base = (setAiS.profiles || []).slice();
  try{
    const rr = await fetch(CORE + '/api/ai/config', {cache: 'no-store'});
    if(rr.ok){ const jj = await rr.json(); base = (((jj || {}).config || {}).profiles || []).map(function(x){ return Object.assign({}, x); }); }
  }catch(e){}
  const list = base.filter(function(p){ return p.id !== id; });
  setAiStatus('删除中…', false);
  try{
    const j = await setAiPost({profiles: list.map(setAiProfilePayload)});
    setAiApplyPayload(j);
    if(setAiS.editingId === id) setAiCloseEditor();
    setAiStatus('已删除', false);
  }catch(e){
    setAiStatus('删除失败：' + ((e && e.message) || e), true);
  }
}
async function setAiPing(id, span, btn){
  if(!id){ if(span) span.textContent = '请先保存'; return; }
  if(span){ span.textContent = '测试中…'; span.style.color = 'var(--fg3)'; }
  if(btn) btn.disabled = true;
  try{
    const res = await fetch(CORE + '/api/ai/ping', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({profileId: id})
    });
    if(res.ok){
      if(span){ span.textContent = '✓ 连通'; span.style.color = 'var(--green)'; }
    }else{
      const tx = (await res.text()) || ('HTTP ' + res.status);
      if(span){ span.textContent = '✗ ' + tx.slice(0, 120); span.style.color = 'var(--red)'; }
    }
  }catch(e){
    if(span){ span.textContent = '✗ ' + ((e && e.message) || e); span.style.color = 'var(--red)'; }
  }finally{
    if(btn) btn.disabled = false;
  }
}
// ：AI 设置即时生效（选择类立即、文本 500ms 防抖）；失败提示并回滚。
const setAiDebounceT = {};
function setAiDebounce(key, build){
  clearTimeout(setAiDebounceT[key]);
  setAiDebounceT[key] = setTimeout(function(){
    let body = null;
    try{ body = build(); }catch(e){ body = null; }
    if(!body) return;
    setAiPatch(body, '已保存');
  }, 500);
}
// 后端会把越界数字静默 clamp（如 500 → 1000）⇒ 落盘后回填，界面与服务端保持一致。
// 只写「当前没聚焦」的那几个框，避免打断正在输入的内容。
function setAiSyncNumbers(cfg){
  if(!cfg) return;
  const put = function(id, v){
    const e = setAiById(id); if(!e) return;
    if(document.activeElement === e) return;
    e.value = (v === undefined || v === null || v === 0) ? '' : String(v);
  };
  put('setAiMaxSteps', cfg.maxSteps);
  put('setAiTokenBudget', cfg.tokenBudget);
  put('setAiToolOutputLimit', cfg.toolOutputLimit);
  put('setAiApprovalTimeoutSec', cfg.approvalTimeoutSec);
}
async function setAiPatch(body, label){
  try{
    const j = await setAiPost(body);
    setAiApplyPayload(j, {skipForm: true});
    setAiSyncNumbers((j && j.config) || {});
    setAiStatus(label || '已保存', false);
    if(typeof toast === 'function') toast(label || '已保存');
  }catch(e){
    setAiStatus('保存失败：' + ((e && e.message) || e), true);
    if(typeof toast === 'function') toast('保存失败：' + ((e && e.message) || e));
    try{ await setAiLoad(); }catch(_){}
  }
}
function setAiBindOnce(){
  if(setAiS.bound) return;
  setAiS.bound = true;
  const on = function(id, ev, fn){ const e = setAiById(id); if(e) e.addEventListener(ev, fn); };
  const val = function(id){ const e = setAiById(id); return e ? String(e.value || '') : ''; };
  const chk = function(id){ return !!(setAiById(id) || {}).checked; };
  const num = function(id){ const v = parseInt(val(id).trim(), 10); return isNaN(v) ? null : v; };

  on('setAiProfileNew', 'click', function(){ setAiOpenEditor(''); });
  on('setAiEditorOk', 'click', function(){ setAiSubmitEditor({ close: true }); });
  on('setAiEditorCancel', 'click', function(){ setAiRequestCloseEditor(); });
  on('setAiEditorDel', 'click', function(){ if(setAiS.editingId) setAiDeleteProfile(setAiS.editingId); });
  on('setAiPfFetchModels', 'click', setAiFetchModels);
  if(typeof QSAVE !== 'undefined' && QSAVE && typeof QSAVE.register === 'function'){
    QSAVE.register('aiProfileEd', function(){
      const e = setAiById('setAiEditor');
      const p = e && e.closest ? e.closest('[data-setpane]') : null;
      return !!(e && !e.hidden && (!p || !p.hidden));
    }, function(){ setAiSubmitEditor({ close: false }); });
  }

  // 编辑器内模型清单：回车 / 点「添加」
  const addIn = setAiById('setAiPfModelAdd'), addBtn = setAiById('setAiPfModelAddBtn');
  const doAdd = function(){
    const v = addIn ? addIn.value : '';
    setAiAddEditorModel(v);
    if(addIn){ addIn.value = ''; try{ addIn.focus(); }catch(e){} }
  };
  if(addBtn) addBtn.onclick = doAdd;
  if(addIn) addIn.addEventListener('keydown', function(ev){
    if(ev.key === 'Enter' || ev.keyCode === 13){ ev.preventDefault(); doAdd(); }
  });

  on('setAiTaskNew', 'click', function(){ setAiTaskOpenEditor(''); });
  on('setAiTaskOk', 'click', function(){ setAiTaskSubmitEditor({ close: true }); });
  on('setAiTaskCancel', 'click', function(){ setAiTaskRequestCloseEditor(); });
  if(typeof QSAVE !== 'undefined' && QSAVE && typeof QSAVE.register === 'function'){
    QSAVE.register('aiTaskEd', function(){
      const e = setAiById('setAiTaskEditor');
      const p = e && e.closest ? e.closest('[data-setpane]') : null;
      return !!(e && !e.hidden && (!p || !p.hidden));
    }, function(){ setAiTaskSubmitEditor({ close: false }); });
  }
  const tsm = setAiById('setAiTaskScheduleMode'); if(tsm) tsm.onchange = setAiTaskSyncRows;
  const tpf = setAiById('setAiTaskProfile');
  if(tpf) tpf.onchange = function(){ setAiTaskFillModel(''); };

  // 厂商预设：填地址 / 默认模型（不覆盖已填名称）
  const pre = setAiById('setAiPreset');
  if(pre) pre.onchange = function(){
    const p = (setAiS.presets || []).filter(function(x){ return x.id === pre.value; })[0];
    if(!p) return;
    const b = setAiById('setAiPfBase'); if(b) b.value = p.baseUrl || '';
    const m = setAiById('setAiPfModel'); if(m) m.value = p.defaultModel || '';
    if(p.defaultModel) setAiAddEditorModel(p.defaultModel);
    const n = setAiById('setAiPfName'); if(n && !n.value) n.value = p.name || '';
  };

  // ---- 即时生效：选择/开关立即，文本 500ms 防抖 ----
  on('setAiPerm', 'change', function(){ setAiPatch({defaultPermission: val('setAiPerm')}); });
  on('setAiSendMode', 'change', function(){
    const m = val('setAiSendMode') === 'interrupt' ? 'interrupt' : 'queue';
    aiS.sendMode = m;
    aiSyncSendModeUI();
    setAiPatch({sendMode: m});
  });
  on('setAiHistory', 'change', function(){ setAiPatch({historyEnabled: chk('setAiHistory')}); });
  on('setAiShowReasoning', 'change', function(){ setAiPatch({showReasoning: chk('setAiShowReasoning')}); });
  on('setAiWorkDir', 'input', function(){
    setAiSyncWorkDirEffective();
    setAiDebounce('workDir', function(){ return {workDir: val('setAiWorkDir').trim()}; });
  });
  on('setAiWorkDirPick', 'click', async function(){
    const el = setAiById('setAiWorkDir'); if(!el) return;
    try{
      const r = await fetch(CORE + '/api/pickdir', {
        method: 'POST', headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({ title: '选择 AI 工作目录', initial: String(el.value || '').trim(), exts: [] })
      });
      if(r.status === 501){ window.__nativeDialogs = false; setAiSyncNativeDirButtons(); toast('仅桌面版支持选择'); return; }
      const d = await r.json();
      if(!d || !d.ok){ toast((d && d.error) || '选择失败'); return; }
      if(d.canceled || !d.path) return;
      el.value = String(d.path).trim();
      setAiSyncWorkDirEffective();
      await setAiPatch({workDir: el.value});
    }catch(e){ toast('打不开系统对话框'); }
  });
  on('setAiWorkDirOpen', 'click', async function(){
    const el = setAiById('setAiWorkDir');
    const p = (el && String(el.value || '').trim()) || setAiS.effectiveWorkDir || '';
    if(!p){ toast('暂无可打开的目录'); return; }
    try{
      const r = await fetch(CORE + '/api/reveal', {
        method: 'POST', headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({ path: p })
      });
      if(r.status === 501){ toast('仅桌面版支持打开目录'); return; }
      if(!r.ok) toast('打开失败');
    }catch(e){ toast('打开失败'); }
  });
  on('setAiMaxSteps', 'input', function(){
    setAiDebounce('maxSteps', function(){ const v = num('setAiMaxSteps'); return {maxSteps: v === null ? 0 : v}; });
  });
  on('setAiTokenBudget', 'input', function(){
    setAiDebounce('tokenBudget', function(){ const v = num('setAiTokenBudget'); return {tokenBudget: v === null ? 0 : v}; });
  });
  on('setAiToolOutputLimit', 'input', function(){
    setAiDebounce('toolOut', function(){ const v = num('setAiToolOutputLimit'); return {toolOutputLimit: v === null ? 0 : v}; });
  });
  on('setAiApprovalTimeoutSec', 'input', function(){
    setAiDebounce('apprTo', function(){ const v = num('setAiApprovalTimeoutSec'); return {approvalTimeoutSec: v === null ? 0 : v}; });
  });
  on('setAiSearchProvider', 'change', function(){ setAiPatch({searchProvider: val('setAiSearchProvider')}); });
  on('setAiSearchUrl', 'input', function(){
    setAiDebounce('searchUrl', function(){ return {searchUrl: val('setAiSearchUrl')}; });
  });
  on('setAiSearchKey', 'input', function(){
    if(!val('setAiSearchKey')) return;
    setAiDebounce('searchKey', function(){ const v = val('setAiSearchKey'); return v ? {searchKey: v} : null; });
  });
  on('setAiSearchKeyClear', 'change', function(){
    if(chk('setAiSearchKeyClear')) setAiPatch({clearSearchKey: true}, '已清除搜索 Key');
  });
  on('setAiSearchUrlReset', 'click', function(){
    const e = setAiById('setAiSearchUrl'); if(e) e.value = '';
    setAiPatch({searchUrl: ''}, '已恢复默认');
  });
}
/* ==================== AI：模型多样化 + 思考====================
   「从上游获取模型」→ POST /api/ai/models（baseUrl/apiKey 可现填；给了 profileId 且 Key 留空则复用已存 Key）。
   上游元数据（ModelInfo）决定：能否思考（supportsReasoning）、能否关闭（canDisableThinking/onlyReasoning）、
   思考档位（reasoningSupportedEfforts）与默认档（reasoningDefaultEffort），并展示上下文/最大输出/工具/图片能力。
   缓存按 id 建索引（setAiS.models）；手改模型名或从下拉选择都会按缓存重新刷新 思考/档位/能力。
   ⚠ `Profile.reasoning` 后端是 *bool：nil = 跟随上游默认。故本文件里未编辑的 profile **不**被强加 bool
     （见 setAiProfilePayload），只有正在编辑/新增的那条才会带上显式 true/false。 */
function setAiModelInfoByModel(modelId){
  const id = String(modelId || '').trim();
  const list = setAiS.models || [];
  for(let i = 0; i < list.length; i++){ if(list[i] && list[i].id === id) return list[i]; }
  return null;
}
function setAiCacheModels(models){ setAiS.models = Array.isArray(models) ? models.slice() : []; }
function setAiRenderCaps(info){
  const el = setAiById('setAiPfCaps'); if(!el) return;
  if(!info){ el.textContent = '（未获取模型信息）'; el.hidden = true; return; }
  el.hidden = false;
  const ef = info.reasoningSupportedEfforts || [];
  const parts = [
    '上下文 ' + (info.contextLength || '—'),
    '最大输出 ' + (info.maxOutputTokens || '—'),
    '工具调用 ' + (info.supportsToolCall ? '✓' : '✗'),
    '图片 ' + (info.supportsImages ? '✓' : '✗'),
    '思考档位 ' + (info.supportsReasoning ? (ef.length ? (ef.join(',') + (info.reasoningDefaultEffort ? '（默认 ' + info.reasoningDefaultEffort + '）' : '')) : '（无档位）') : '不支持')
  ];
  el.textContent = parts.join('  ·  ');
}
function setAiRenderEfforts(info, effort){
  const sel = setAiById('setAiPfEffort');
  const row = setAiById('setAiPfEffortRow');
  if(!sel || !row) return;
  const ef = (info && info.reasoningSupportedEfforts) || [];
  sel.innerHTML = '';
  if(!ef.length){ row.style.display = 'none'; return; }
  row.style.display = 'flex';
  const none = setAiEl('option', '', ((info && info.reasoningDefaultEffort) ? ('跟随上游（默认 ' + info.reasoningDefaultEffort + '）') : '跟随上游')); none.value = '';
  sel.appendChild(none);
  ef.forEach(function(v){ const o = setAiEl('option', '', v); o.value = v; sel.appendChild(o); });
  const want = effort || '';   // 不替用户预选上游默认档：默认档只作提示（见上方选项文案 / 能力行）
  if(want && ef.indexOf(want) < 0){ const o = setAiEl('option', '', want); o.value = want; sel.appendChild(o); }
  sel.value = want;
}
// 按「模型元数据」刷新 启用思考 / 思考档位 / 能力 三处；缓存里没有该模型就保持不动（opts.effort 例外，照填）。
function setAiSyncReasonUI(modelId, opts){
  opts = opts || {};
  const info = setAiModelInfoByModel(modelId);
  const chk = setAiById('setAiPfReason');
  const rowR = setAiById('setAiPfReasonRow');
  const hintEl = setAiById('setAiPfReasonHint');
  const sel = setAiById('setAiPfEffort');
  const rowE = setAiById('setAiPfEffortRow');
  if(rowR) rowR.style.display = 'flex';
  if(info){
    const supported = !!info.supportsReasoning;
    const lockOn = supported && (!info.canDisableThinking || !!info.onlyReasoning);
    if(chk){
      if(supported) chk.checked = lockOn ? true : (opts.enable !== undefined ? !!opts.enable : true);
      else chk.checked = false;
      chk.disabled = !supported || lockOn;
    }
    const h = !supported ? '该模型不支持思考'
      : (lockOn ? (info.onlyReasoning ? '该模型只能思考（不可关闭）' : '该模型不支持关闭思考') : '');
    if(hintEl) hintEl.textContent = h;
    // P3-c：容器级 title（规范 §7.4 明禁）；同一文案已由 hintEl 显示，纯冗余。
    setAiRenderEfforts(supported ? info : null, opts.effort || '');
  }else{
    if(chk){ chk.disabled = false; if(opts.enable !== undefined) chk.checked = !!opts.enable; }
    if(hintEl) hintEl.textContent = '';
    if(rowR) rowR.title = '';
    if(opts.effort !== undefined && sel && rowE){
      sel.innerHTML = '';
      const none = setAiEl('option', '', '跟随上游'); none.value = ''; sel.appendChild(none);
      if(opts.effort){ const o = setAiEl('option', '', opts.effort); o.value = opts.effort; sel.appendChild(o); }
      sel.value = opts.effort || '';
      rowE.style.display = opts.effort ? 'flex' : 'none';
    }
  }
  setAiRenderCaps(info || null);
}
async function setAiFetchModels(){
  const btn = setAiById('setAiPfFetchModels');
  const baseEl = setAiById('setAiPfBase');
  const keyEl = setAiById('setAiPfKey');
  const body = {profileId: setAiS.editingId || '', baseUrl: baseEl ? String(baseEl.value).trim() : ''};
  const key = keyEl ? keyEl.value : '';
  if(key) body.apiKey = key;
  setAiEditorHint('获取模型中…', false);
  if(btn) btn.disabled = true;
  try{
    const res = await fetch(CORE + '/api/ai/models', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(body)
    });
    if(!res.ok){ throw new Error((await res.text()) || ('HTTP ' + res.status)); }
    const j = await res.json();
    const models = (j && j.models) || [];
    setAiCacheModels(models);
    setAiRenderUpstream(models);
    setAiEditorHint('已获取 ' + models.length + ' 个模型，点「+」加入清单', false);
  }catch(e){
    setAiEditorHint('获取模型失败：' + ((e && e.message) || e), true);
  }finally{
    if(btn) btn.disabled = false;
  }
}
