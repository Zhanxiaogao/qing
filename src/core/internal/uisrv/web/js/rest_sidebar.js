(function(){
'use strict';
const _QR = window._QRest;
const {
  REST_METHODS, ENV_TAGS, enhanceSelects, restState, app, esc, toast, q, uid,
  apiFetch, blankAPI, normalizeApiItem, cloneObj, confirmAction, closeRestMenu,
  showRestMenu, scheduleSaveWorkspace, flushWorkspace, initRest, getTabs, findTab,
  newApiTab, newWsTab, parseRawHTTPText, openApiFromCollection, openWsFromCollection, openCollTab, openEnvTab,
  closeTab, composeFromFlow, saveFlowToCollection, saveFlowsToCollection, importCurlText, bindTabBarExtras,
  renderEnvSwitcher, buildUrlFromSpec, activeTab, markDirty, activateTab,
  onLayoutChange, resolveVarsInText, blankWS, normalizeWsConfig, isDefaultWsName,
  renderApiTab, sendApiTab, sendAllTabs,
  cancelAllTabs, findCollectionNode, textToKv, toggleTextAreaComments,
  renderKVEditor, renderReqAuthPane, toggleRespMax,
  renderWsTab, saveWsTab, connectWsTab, disconnectWsTab, getWsTabRuntime, isWsStatusActive
} = _QR;
// ---------- 集合侧栏（F2）与集合管理标签页 ----------
function renderCollectionsPane(){
  const pane = q('collPane');
  if(!pane) return;
  const kw = (restState.collFilter || '').toLowerCase();
  pane.innerHTML = `
    <div class="rest-side-head"><span>${esc(QI18N.t('rs.api_coll'))}</span><span class="spacer"></span>
      <button class="btn sm" id="collNewBtn" type="button">${esc(QI18N.t('rs.new_plus'))}</button>
      <button class="btn sm" id="collImpBtn" type="button">${esc(QI18N.t('rl.import'))}</button>
    </div>
    <div class="rest-side-tools">
      <input data-qsearch class="finput u-flex1-min0" id="collSearchIn" value="${esc(restState.collFilter)}" placeholder="${esc(QI18N.t('rs.search_coll_ph'))}">
    </div>
    <div class="rest-side-list" id="collTreeList"></div>`;

  q('collNewBtn').onclick = () => createCollectionPrompt(null);
  q('collImpBtn').onclick = () => openCollectionImportDialog();
  const si = q('collSearchIn');
  si.oninput = () => { restState.collFilter = si.value.trim(); renderCollectionTreeRows(q('collTreeList'), restState.collections, restState.collFilter.toLowerCase()); };
  renderCollectionTreeRows(q('collTreeList'), restState.collections, kw);
}

function renderCollectionTreeRows(host, nodes, kw, animParentId){
  if(!host) return;
  const rows = [];
  const walk = (list, depth, rootId, parentId) => {
    (list || []).forEach(n => {
      const rid = rootId || n.id;
      const match = !kw || (n.name || '').toLowerCase().includes(kw) ||
        (n.api && (n.api.url && n.api.url.base || '').toLowerCase().includes(kw)) ||
        (n.ws && (n.ws.url && n.ws.url.base || '').toLowerCase().includes(kw));
      const hasChild = n.items && n.items.length > 0;
      const exp = kw ? true : restState.collExpanded.has(n.id);
      if(match || hasChild){
        rows.push({ n, depth, rootId: rid, exp, parentId });
      }
      if(hasChild && exp) walk(n.items, depth + 1, rid, n.id);
    });
  };
  walk(nodes, 0, '', '');
  if(!rows.length){
    host.innerHTML = `<div class="rest-empty rest-empty-pad">${esc(QI18N.t('rs.empty_coll'))}</div>`;
    return;
  }
  const animCount = animParentId ? rows.filter(r => r.parentId === animParentId).length : 0;
  const doAnim = animCount > 0 && animCount <= 40;
  host.innerHTML = rows.map(({ n, depth, rootId, exp, parentId }) => {
    const pad = 8 + depth * 14;
    const badge = n.type === 'ws'
      ? `<span class="rest-lt-method m-ws">WS</span>`
      : (n.type === 'api' && n.api
        ? `<span class="rest-lt-method m-${esc((n.api.method||'get').toLowerCase())}">${esc(n.api.method||'GET')}</span>`
        : `<span><span class="rest-tree-caret${exp ? ' open' : ''}">▸</span> ${qSvg(exp ? 'ic_action_folder_expand' : 'ic_action_folder_collapse')}</span>`);
    const cls = 'rest-tree-row' + (doAnim && parentId === animParentId ? ' rest-row-in' : '');
    return `<div class="${cls}" data-nid="${esc(n.id)}" data-rid="${esc(rootId)}" data-ntype="${esc(n.type)}" style="padding-left:${pad}px">${badge}<span class="rest-tree-name">${esc(n.name)}</span></div>`; // ssot-allow: 动态树层级缩进
  }).join('');

  host.querySelectorAll('.rest-tree-row').forEach(row => {
    const nid = row.dataset.nid;
    const rid = row.dataset.rid;
    const ntype = row.dataset.ntype;
    row.onclick = () => {
      const node = findCollectionNode(restState.collections, nid);
      if(!node) return;
      if(ntype === 'api'){
        openApiFromCollection(node, rid);
      } else if(ntype === 'ws'){
        openWsFromCollection(node, rid);
      } else {
        const willOpen = !restState.collExpanded.has(nid);
        if(willOpen){
          restState.collExpanded.add(nid);
          renderCollectionTreeRows(host, restState.collections, kw, nid);
        } else {
          if(row.dataset.collapsing === '1') return;
          const baseDepth = parseInt(row.style.paddingLeft, 10) || 0;
          const kids = [];
          let cur = row.nextElementSibling;
          while(cur && cur.classList.contains('rest-tree-row')){
            const d = parseInt(cur.style.paddingLeft, 10) || 0;
            if(d <= baseDepth) break;
            kids.push(cur);
            cur = cur.nextElementSibling;
          }
          const reduced = !!(window.QMOTION && QMOTION.isReduced && QMOTION.isReduced());
          if(!kids.length || kids.length > 40 || reduced){
            restState.collExpanded.delete(nid);
            renderCollectionTreeRows(host, restState.collections, kw, '');
            return;
          }
          row.dataset.collapsing = '1';
          const caret = row.querySelector('.rest-tree-caret');
          if(caret) caret.classList.remove('open');
          kids.forEach(k => k.classList.add('rest-row-out'));
          const ms = (window.QMOTION && QMOTION.dur) ? QMOTION.dur('--m-exit-menu', 120) : 120;
          setTimeout(() => {
            restState.collExpanded.delete(nid);
            if(!host.isConnected) return;
            renderCollectionTreeRows(host, restState.collections, (restState.collFilter || '').toLowerCase(), '');
          }, ms);
        }
      }
    };
    row.ondblclick = () => {
      const node = findCollectionNode(restState.collections, nid);
      if(node && ntype !== 'api' && ntype !== 'ws') openCollTab(node);
    };
    row.oncontextmenu = (e) => {
      e.preventDefault(); e.stopPropagation();
      openCollContextMenu(nid, rid, ntype, e.clientX, e.clientY, row);
    };
  });
}

async function createCollectionPrompt(parentNode, type){
  type = type || 'collection';
  const title = QI18N.t(type === 'folder' ? 'rs.new_folder' : 'rs.new_coll');
  const name = await openInputModal(title, QI18N.t('rs.name_lbl'), '');
  if(!name) return;
  const node = { id: uid(), name, type, items: [], updatedAt: Date.now() };
  if(!parentNode){
    const res = await apiFetch('/api/rest/collections', { method:'POST', body: JSON.stringify(node) });
    if(res && res.ok){ restState.collections = res.collections || []; renderCollectionsPane(); }
    else toast((res && res.error) || QI18N.t('rs.create_fail'));
  } else {
    parentNode.items = parentNode.items || [];
    parentNode.items.push(node);
    restState.collExpanded.add(parentNode.id);
    const res = await apiFetch('/api/rest/collections', { method:'PUT', body: JSON.stringify({ collections: restState.collections }) });
    if(res && res.ok){ restState.collections = res.collections || []; renderCollectionsPane(); }
    else { parentNode.items.pop(); toast((res && res.error) || QI18N.t('rs.max_depth_err')); }
  }
}

function renderCollectionTab(stage, tab){
  const node = findCollectionNode(restState.collections, tab.refId);
  if(!node){ stage.innerHTML = `<div class="rest-empty">${esc(QI18N.t('rs.coll_not_found'))}</div>`; return; }
  node.query = node.query || [];
  node.headers = node.headers || [];
  node.auth = node.auth || { mode: 'none' };
  node.script = node.script || { isEnabled: false, code: '' };
  node.documentation = node.documentation || { content: '' };

  stage.innerHTML = `<div class="rest-form rest-form-wide">
    <div class="u-row-8">
      <h3 class="rest-form-title">${esc(node.name)}</h3>
      <span class="rest-form-hint">${esc(QI18N.t('rs.coll_hint'))}</span>
      <span class="rest-form-acts">
        <button class="btn sm" id="collExpQing" type="button">${esc(QI18N.t('rs.exp_qing'))}</button>
        <button class="btn sm" id="collExpPm" type="button">${esc(QI18N.t('rs.exp_pm'))}</button>
        <button class="btn sm" id="collExpMd" type="button">${esc(QI18N.t('rs.exp_md'))}</button>
        <button class="btn sm primary" id="collSaveBtn" type="button">${esc(QI18N.t('rs.save_coll_cfg'))}</button>
      </span>
    </div>
    <div class="rest-form-row"><span class="rest-form-lbl">${esc(QI18N.t('rs.coll_doc'))}</span><textarea class="finput u-flex1" id="collDocTa" rows="3">${esc(node.documentation.content || '')}</textarea></div>
    <div><strong>${esc(QI18N.t('rs.shared_query'))}</strong><div id="collQHost" class="rest-host-box"></div></div>
    <div><strong>${esc(QI18N.t('rs.shared_hdr'))}</strong><div id="collHHost" class="rest-host-box"></div></div>
    <div><strong>${esc(QI18N.t('rs.shared_auth'))}</strong><div id="collAHost" class="rest-host-box"></div></div>
    <div><strong>${esc(QI18N.t('rs.shared_script'))}</strong>
      <div class="rest-script-box">
        <label class="u-mb6"><input type="checkbox" id="collScEn"${node.script.isEnabled ? ' checked' : ''}><span>${esc(QI18N.t('rs.enable_shared_sc'))}</span></label>
        <textarea class="rest-text-ta" id="collScTa" rows="4" spellcheck="false" placeholder="def onRequest(context, request): ...">${esc(node.script.code || '')}</textarea>
      </div>
    </div>
  </div>`;

  renderKVEditor(q('collQHost'), node.query, { modeKey: tab.key + ':cq', onChange: ()=>markDirty(tab), onReplace: (a)=>{ node.query=a; markDirty(tab); } });
  renderKVEditor(q('collHHost'), node.headers, { modeKey: tab.key + ':ch', onChange: ()=>markDirty(tab), onReplace: (a)=>{ node.headers=a; markDirty(tab); } });
  renderReqAuthPane(q('collAHost'), tab, node);
  q('collScEn').onchange = () => { node.script.isEnabled = q('collScEn').checked; markDirty(tab); };
  q('collScTa').oninput = () => { node.script.code = q('collScTa').value; markDirty(tab); };
  q('collDocTa').oninput = () => { node.documentation.content = q('collDocTa').value; markDirty(tab); };
  q('collSaveBtn').onclick = async () => {
    try{
      const res = await apiFetch('/api/rest/collections', { method:'PUT', body: JSON.stringify({ collections: restState.collections }) });
      if(res && res.ok){
        tab.dirty = false;
        app().renderListTabs();
        toast(QI18N.t('rs.coll_cfg_saved'));
      } else {
        toast(QI18N.t('rs.coll_cfg_fail', { msg: (res && res.error) || QI18N.t('rs.retry_later') }));
      }
    }catch(e){
      toast(QI18N.t('rs.coll_cfg_fail', { msg: e && e.message ? e.message : e }));
    }
  };
  q('collExpQing').onclick = () => exportCollection(node.id, 'qing', node.name + '.qing.json');
  q('collExpPm').onclick = () => exportCollection(node.id, 'postman', node.name + '.postman_collection.json');
  q('collExpMd').onclick = async () => {
    const res = await apiFetch('/api/rest/collections/doc', { method:'POST', body: JSON.stringify({ id: node.id }) });
    if(res && res.ok && app().qingDownload) app().qingDownload(node.name + '.md', res.markdown);
  };
}

async function exportCollection(id, format, fname){
  const res = await apiFetch('/api/rest/collections/export', { method:'POST', body: JSON.stringify({ id, format }) });
  if(res && res.ok && app().qingDownload){
    app().qingDownload(fname, res.content);
    if(format === 'postman' && res.skippedWs > 0){
      toast(QI18N.t('rws.postman_skip_ws', { n: res.skippedWs }));
    }
  }
}

// ---------- 环境变量侧栏（F3）与编辑标签页 ----------
function renderEnvsPane(){
  const pane = q('envPane');
  if(!pane) return;
  const envs = restState.envData.environments || [];
  const actId = restState.envData.activatedId || '';
  pane.innerHTML = `
    <div class="rest-side-head"><span>${esc(QI18N.t('rs.env_vars'))}</span><span class="spacer"></span>
      <button class="btn sm" id="envImpBtn" type="button">${esc(QI18N.t('rl.import'))}</button>
      <button class="btn sm" id="envNewBtn" type="button">${esc(QI18N.t('rs.new_plus'))}</button>
    </div>
    <div class="rest-form-hint rest-env-hint">${esc(QI18N.t('rs.env_hint'))}</div>
    <div class="rest-side-list">
      <div class="rest-tree-row pl10" data-eid="environment-global">
        <span class="rest-env-dot accent"></span>
        <span class="rest-tree-name">${esc(QI18N.t('rs.global_and_builtin'))}</span>
      </div>
      ${envs.filter(e => e.id !== 'environment-global').map(ev => {
        const tag = ENV_TAGS.find(t => t.id === ev.tag) || ENV_TAGS[0];
        const on = ev.id === actId;
        const dotHtml = `<span class="rest-env-dot" style="background:${tag.color}"></span>`; // ssot-allow: dynamic env tag color
        return `<div class="rest-tree-row pl10${on ? ' active' : ''}" data-eid="${esc(ev.id)}">
          ${dotHtml}
          <span class="rest-tree-name">${esc(ev.name)}</span>
          <button class="btn sm env-act-btn" data-act="${esc(ev.id)}" type="button">${esc(QI18N.t(on ? 'rs.activated' : 'rs.activate'))}</button>
        </div>`;
      }).join('')}
    </div>`;

  q('envImpBtn').onclick = () => openEnvImportDialog();
  q('envNewBtn').onclick = async () => {
    const name = await openInputModal(QI18N.t('rs.new_env'), QI18N.t('rs.env_name'), '');
    if(!name) return;
    const ev = { id: uid(), name, tag: 'blue', variables: [{ name: 'baseUrl', value: 'https://api.example.com', enabled: true }] };
    restState.envData.environments.push(ev);
    const res = await apiFetch('/api/rest/environments', { method:'PUT', body: JSON.stringify(restState.envData) });
    if(res && res.ok){ restState.envData = res.data; renderEnvsPane(); renderEnvSwitcher(); openEnvTab(ev.id); }
  };
  pane.querySelectorAll('.rest-tree-row').forEach(r => {
    r.onclick = (e) => {
      if(e.target.closest('.env-act-btn')) return;
      openEnvTab(r.dataset.eid);
    };
  });
  pane.querySelectorAll('.env-act-btn').forEach(b => {
    b.onclick = async (e) => {
      e.stopPropagation();
      const target = b.dataset.act === actId ? '' : b.dataset.act;
      const res = await apiFetch('/api/rest/environments/activate', { method:'POST', body: JSON.stringify({ id: target }) });
      if(res && res.ok){ restState.envData = res.data; renderEnvsPane(); renderEnvSwitcher(); }
    };
  });
}

function validateEnvVarName(name){
  const n = String(name || '').trim();
  if(!n) return QI18N.t('rs.var_empty');
  if(!/^[a-zA-Z_$][a-zA-Z0-9_]*$/.test(n)) return QI18N.t('rs.var_invalid');
  return '';
}

function renderEnvTab(stage, tab){
  const envs = restState.envData.environments || [];
  const env = envs.find(e => e.id === tab.refId);
  if(!env){ stage.innerHTML = `<div class="rest-empty">${esc(QI18N.t('rs.env_not_found'))}</div>`; return; }
  const isGlobal = env.id === 'environment-global';
  const isText = !!restState.envTextMode[tab.key];

  stage.innerHTML = `<div class="rest-form rest-form-wide">
    <div class="rest-env-head">
      ${isGlobal
        ? `<h3 class="rest-form-title">${esc(QI18N.t('rs.global_vars'))}</h3>`
        : `<input class="finput rest-env-name-in" id="envNameIn" value="${esc(env.name)}">
           <select data-qsel class="finput rest-env-tag-sel" id="envTagSel">
             ${ENV_TAGS.map(t => `<option value="${esc(t.id)}"${(env.tag||'unset')===t.id?' selected':''}>${esc(t.name)}</option>`).join('')}
           </select>`}
      <span class="rest-form-hint">${esc(QI18N.t('rs.env_ref_hint'))}</span>
      <span class="rest-form-acts">
        <button class="btn sm" id="envExpBtn" type="button">${esc(QI18N.t('fx.export'))}</button>
        ${!isGlobal ? `<button class="btn sm" id="envDelBtn" type="button">${esc(QI18N.t('rs.del_env'))}</button>` : ''}
        <button class="btn sm primary" id="envSaveBtn" type="button">${esc(QI18N.t('rs.save_env'))}</button>
      </span>
    </div>
    <div class="rest-kv-bar">
      <button class="btn sm" id="envAddVar" type="button">${esc(QI18N.t('rs.add_var'))}</button>
      <button class="btn sm" id="envModeBtn" type="button">${esc(QI18N.t(isText ? 're2.mode_table' : 're2.mode_text'))}</button>
      <span class="rest-form-hint u-mla">${esc(isText ? QI18N.t('rs.env_text_hint') : '')}</span>
    </div>
    ${isText
      ? `<textarea class="rest-text-ta rest-env-ta" id="envTextTa" spellcheck="false" placeholder="baseUrl: https://api.example.com">${esc((env.variables||[]).map(v=>(!v.enabled?'// ':'')+(v.name||'')+': '+(v.value||'')).join('\n'))}</textarea>`
      : `<table class="rest-kv-table">
          <thead><tr><th class="rest-col-chk"></th><th>${esc(QI18N.t('rs.col_var_name'))}</th><th>${esc(QI18N.t('rs.col_var_val'))}</th><th class="rest-col-st">${esc(QI18N.t('rs.col_secret'))}</th><th class="rest-col-del"></th></tr></thead>
          <tbody id="envVarBody">
            ${(env.variables || []).map((v, i) => `<tr class="${v.enabled ? '' : 'disabled'}" data-vi="${i}">
              <td><input type="checkbox" class="ev-en"${v.enabled ? ' checked' : ''}></td>
              <td><input class="rest-kv-in ev-k" value="${esc(v.name)}" placeholder="varName"></td>
              <td><input class="rest-kv-in ev-v" type="${v.secret ? 'password' : 'text'}" value="${esc(v.value)}" placeholder="value"></td>
              <td><input type="checkbox" class="ev-sec"${v.secret ? ' checked' : ''}></td>
              <td><button class="rest-kv-del" data-evdel="${i}" type="button" data-tip="${esc(QI18N.t('rs.del_var'))}">×</button></td>
            </tr>`).join('')}
          </tbody>
        </table>`}
    ${isGlobal ? `<div><strong>${esc(QI18N.t('rs.builtin_vars_title', { n: (restState.builtins||[]).length }))}</strong>
      <table class="rest-kv-table u-mt6">
        <thead><tr><th>${esc(QI18N.t('rs.col_var_name'))}</th><th>${esc(QI18N.t('re2.desc_lbl'))}</th><th>${esc(QI18N.t('rs.col_live_sample'))}</th></tr></thead>
        <tbody>${(restState.builtins || []).map(b => `<tr><td class="u-mono-sel">&lt;&lt;${esc(b.name)}&gt;&gt;</td><td>${esc(b.desc)}</td><td class="u-mono-sel">${esc(b.example)}</td></tr>`).join('')}</tbody>
      </table>
    </div>` : ''}
  </div>`;

  if(!isGlobal){
    q('envNameIn').oninput = () => { env.name = q('envNameIn').value; tab.title = env.name || QI18N.t('rs.env_short'); markDirty(tab); };
    q('envTagSel').onchange = () => { env.tag = q('envTagSel').value; markDirty(tab); };
  }
  q('envModeBtn').onclick = () => { restState.envTextMode[tab.key] = !isText; renderEnvTab(stage, tab); };
  q('envExpBtn').onclick = () => {
    if(app().qingDownload){
      app().qingDownload((env.name || 'env') + '.env.json', JSON.stringify(env, null, 2));
    }
  };
  const mergeEnvVarsFromText = (prevVars, txt) => {
    const secretMap = new Map();
    for(const v of (prevVars || [])){
      const k = String(v && v.name || '').trim();
      if(k && v && v.secret) secretMap.set(k, true);
    }
    return textToKv(txt).map(x => {
      const name = x.key;
      const k = String(name || '').trim();
      return { name, value: x.value, enabled: !x.disabled, secret: !!(k && secretMap.get(k)) };
    });
  };
  q('envAddVar').onclick = () => {
    if(isText){
      const ta = q('envTextTa');
      ta.value = (ta.value ? ta.value + '\n' : '') + 'newVar: value';
      env.variables = mergeEnvVarsFromText(env.variables, ta.value);
      markDirty(tab);
      return;
    }
    env.variables.push({ name: '', value: '', secret: false, enabled: true });
    markDirty(tab);
    renderEnvTab(stage, tab);
  };
  if(isText){
    const ta = q('envTextTa');
    const sync = (txt) => {
      env.variables = mergeEnvVarsFromText(env.variables, txt);
      markDirty(tab);
    };
    ta.oninput = () => sync(ta.value);
    ta.addEventListener('keydown', (e) => {
      if((e.ctrlKey || e.metaKey) && e.key === '/'){ e.preventDefault(); toggleTextAreaComments(ta, sync); }
    });
  } else {
    stage.querySelectorAll('tr[data-vi]').forEach(tr => {
      const i = Number(tr.dataset.vi);
      const v = env.variables[i];
      tr.querySelector('.ev-en').onchange = (e) => { v.enabled = e.target.checked; tr.classList.toggle('disabled', !v.enabled); markDirty(tab); };
      tr.querySelector('.ev-k').oninput = (e) => { v.name = e.target.value; markDirty(tab); };
      tr.querySelector('.ev-v').oninput = (e) => { v.value = e.target.value; markDirty(tab); };
      tr.querySelector('.ev-sec').onchange = (e) => { v.secret = e.target.checked; markDirty(tab); renderEnvTab(stage, tab); };
      tr.querySelector('[data-evdel]').onclick = () => { env.variables.splice(i, 1); markDirty(tab); renderEnvTab(stage, tab); };
    });
  }
  q('envSaveBtn').onclick = async () => {
    for(const v of (env.variables || [])){
      if(!v.name && !v.value) continue;
      const err = validateEnvVarName(v.name);
      if(err){ toast(err); return; }
    }
    env.variables = (env.variables || []).filter(v => (v.name || '').trim() !== '');
    const res = await apiFetch('/api/rest/environments', { method:'PUT', body: JSON.stringify(restState.envData) });
    if(res && res.ok){ restState.envData = res.data; tab.dirty = false; renderEnvTab(stage, tab); app().renderListTabs(); renderEnvsPane(); renderEnvSwitcher(); toast(QI18N.t('rs.env_saved')); }
  };
  if(q('envDelBtn')) q('envDelBtn').onclick = async () => {
    if(!(await confirmAction(QI18N.t('rs.del_env'), QI18N.t('rs.del_env_cfm', { name: env.name }), true))) return;
    restState.envData.environments = restState.envData.environments.filter(x => x.id !== env.id);
    if(restState.envData.activatedId === env.id) restState.envData.activatedId = '';
    const res = await apiFetch('/api/rest/environments', { method:'PUT', body: JSON.stringify(restState.envData) });
    if(res && res.ok){ restState.envData = res.data; closeTab(tab.key, true); renderEnvsPane(); renderEnvSwitcher(); }
  };
  enhanceSelects(stage);
}

function openEnvImportDialog(){
  const { close } = ensureModalShell('restEnvImpDlg', QI18N.t('rs.imp_env_title'),
    `<div class="rpd-row"><span class="rp-lbl">${esc(QI18N.t('re2.pick_file'))}</span><div class="qfile"><input type="file" id="envImpFile"><button class="btn sm qfile-btn" id="envImpPick" type="button">${esc(QI18N.t('re2.pick_file'))}</button><span class="qfile-name" id="envImpName">${esc(QI18N.t('re2.no_file'))}</span></div></div>
     <textarea class="rpd-ta" id="envImpTa" rows="7" placeholder='${esc(QI18N.t('rs.env_imp_ph'))}'></textarea>`,
    `<span class="spacer"></span><button class="btn sm" id="envImpCancel" type="button">${esc(QI18N.t('common.cancel'))}</button><button class="btn sm primary" id="envImpOk" type="button">${esc(QI18N.t('rl.import'))}</button>`,
    'min(480px, calc(100vw - 40px))');
  if(q('envImpPick') && q('envImpFile')) q('envImpPick').onclick = () => q('envImpFile').click();
  q('envImpFile').onchange = (e) => {
    const f = e.target.files && e.target.files[0];
    if(!f) return;
    if(q('envImpName')){ q('envImpName').textContent = f.name; q('envImpName').classList.add('has-file'); }
    const rd = new FileReader();
    rd.onload = () => { q('envImpTa').value = rd.result || ''; };
    rd.readAsText(f);
  };
  q('envImpCancel').onclick = close;
  q('envImpOk').onclick = async () => {
    try{
      const obj = JSON.parse(q('envImpTa').value || '{}');
      const ev = {
        id: uid(),
        name: obj.name || QI18N.t('rs.imported_env_name'),
        tag: obj.tag || 'blue',
        variables: Array.isArray(obj.variables) ? obj.variables : [],
      };
      restState.envData.environments.push(ev);
      const res = await apiFetch('/api/rest/environments', { method:'PUT', body: JSON.stringify(restState.envData) });
      if(res && res.ok){ restState.envData = res.data; renderEnvsPane(); renderEnvSwitcher(); close(); toast(QI18N.t('rs.env_imported')); }
    }catch(_){ toast(QI18N.t('rs.env_bad_json')); }
  };
}

// ---------- 历史面板「调试 ⇄ 接口」模式切换 ----------
function bindHistoryModeSwitch(){
  const btn = q('histModeSwitch');
  if(!btn || btn._restBound) return;
  btn._restBound = true;
  btn.onclick = () => {
    restState.histMode = restState.histMode === 'capture' ? 'api' : 'capture';
    btn.textContent = QI18N.t(restState.histMode === 'api' ? 'rs.mode_api' : 'rs.mode_debug');
    if(restState.histMode === 'api'){
      renderApiHistory();
    } else if(typeof window.renderHistory === 'function'){
      window.renderHistory();
    }
  };
}

function dayGroupLabel(ts){
  if(!ts) return QI18N.t('rs.earlier');
  const d = new Date(ts);
  const now = new Date();
  const startToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  if(d.getTime() >= startToday) return QI18N.t('rs.today');
  if(d.getTime() >= startToday - 86400000) return QI18N.t('rs.yesterday');
  return `${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`;
}

function renderApiHistory(){
  const list = q('histList');
  if(!list || restState.histMode !== 'api') return;
  const kw = (restState.apiHistFilter || '').toLowerCase();
  const items = (restState.history || []).filter(h => !kw || (h.url || '').toLowerCase().includes(kw) || (h.method || '').toLowerCase().includes(kw));
  let bodyHtml = '';
  if(!items.length){
    bodyHtml = `<div class="rest-empty rest-empty-hist">${esc(QI18N.t(kw ? 'rs.hist_no_match' : 'rs.hist_empty'))}</div>`;
  } else if(restState.apiHistGroup === 'url'){
    const groups = new Map();
    items.forEach(h => {
      const base = String(h.url || '').split('?')[0] || QI18N.t('rs.unknown_url');
      if(!groups.has(base)) groups.set(base, []);
      groups.get(base).push(h);
    });
    for(const [base, arr] of groups.entries()){
      const collapsed = restState.apiHistCollapsed.has(base);
      const grpAnim = restState._histAnimGrp === base && arr.length <= 40;
      bodyHtml += `<div class="rest-tree-row hgrp" data-hgrp="${esc(base)}">
        <span class="rest-tree-caret${collapsed ? '' : ' open'}">▸</span>
        <span class="rest-tree-name">${esc(base)}</span><span class="cnt">(${arr.length})</span>
      </div>`;
      if(!collapsed){
        bodyHtml += arr.map(h => `
          <div class="rest-tree-row pl20${grpAnim ? ' rest-row-in' : ''}" data-hid="${esc(h.id)}">
            <span class="rest-lt-method m-${esc((h.method||'get').toLowerCase())}">${esc(h.method)}</span>
            <span class="rest-tree-name">${esc(h.url)}</span>
            <span class="rest-hist-st">${h.statusCode || 'ERR'}</span>
          </div>`).join('');
      }
    }
  } else {
    let lastGrp = '';
    items.forEach(h => {
      const grp = dayGroupLabel(h.timestamp);
      if(grp !== lastGrp){
        lastGrp = grp;
        bodyHtml += `<div class="rest-hist-grp">${esc(grp)}</div>`;
      }
      bodyHtml += `
        <div class="rest-tree-row pl10" data-hid="${esc(h.id)}">
          <span class="rest-lt-method m-${esc((h.method||'get').toLowerCase())}">${esc(h.method)}</span>
          <span class="rest-tree-name">${esc(h.url)}</span>
          <span class="rest-hist-st">${h.statusCode || 'ERR'}</span>
        </div>`;
    });
  }
  list.innerHTML = `
    <div class="rest-hist-tools">
      <div class="qsearch-wrap">
        <input data-qsearch class="finput rest-hist-search" id="apiHistSearch" value="${esc(restState.apiHistFilter)}" placeholder="${esc(QI18N.t('rs.hist_search_ph'))}">
      </div>
      <div class="rest-hist-acts">
        <button class="btn sm" id="apiHistGroupBtn" type="button">${esc(QI18N.t(restState.apiHistGroup === 'timeline' ? 'rs.hist_timeline' : 'rs.hist_by_url'))}</button>
        <button class="btn sm" id="apiHistClearBtn" type="button">${esc(QI18N.t('rs.clear_btn'))}</button>
      </div>
    </div>
    ${bodyHtml}`;

  const sIn = q('apiHistSearch');
  sIn.oninput = () => {
    restState.apiHistFilter = sIn.value;
    renderApiHistory();
    const nextIn = q('apiHistSearch');
    if(nextIn){ nextIn.focus(); nextIn.setSelectionRange(nextIn.value.length, nextIn.value.length); }
  };
  q('apiHistGroupBtn').onclick = () => { restState.apiHistGroup = restState.apiHistGroup === 'timeline' ? 'url' : 'timeline'; renderApiHistory(); };
  q('apiHistClearBtn').onclick = async () => {
    if(!(await confirmAction(QI18N.t('rs.clear_hist_title'), QI18N.t('rs.clear_hist_cfm'), true))) return;
    await apiFetch('/api/rest/history', { method:'DELETE' });
    restState.history = [];
    renderApiHistory();
  };
  list.querySelectorAll('[data-hgrp]').forEach(el => {
    el.onclick = () => {
      const k = el.dataset.hgrp;
      const willOpen = restState.apiHistCollapsed.has(k);
      if(willOpen){
        restState.apiHistCollapsed.delete(k);
        restState._histAnimGrp = k;
        renderApiHistory();
        restState._histAnimGrp = '';
      } else {
        if(el.dataset.collapsing === '1') return;
        const kids = [];
        let cur = el.nextElementSibling;
        while(cur && cur.classList.contains('rest-tree-row') && !cur.hasAttribute('data-hgrp')){
          kids.push(cur);
          cur = cur.nextElementSibling;
        }
        const reduced = !!(window.QMOTION && QMOTION.isReduced && QMOTION.isReduced());
        if(!kids.length || kids.length > 40 || reduced){
          restState.apiHistCollapsed.add(k);
          renderApiHistory();
          return;
        }
        el.dataset.collapsing = '1';
        const caret = el.querySelector('.rest-tree-caret');
        if(caret) caret.classList.remove('open');
        kids.forEach(c => c.classList.add('rest-row-out'));
        const ms = (window.QMOTION && QMOTION.dur) ? QMOTION.dur('--m-exit-menu', 120) : 120;
        setTimeout(() => {
          restState.apiHistCollapsed.add(k);
          renderApiHistory();
        }, ms);
      }
    };
  });
  list.querySelectorAll('[data-hid]').forEach(el => {
    const h = items.find(x => x.id === el.dataset.hid);
    el.onclick = () => {
      if(!h) return;
      if(h.kind === 'ws' && h.wsConfig) newWsTab(h.wsConfig);
      else if(h.request) newApiTab('http', h.request);
    };
    el.oncontextmenu = (e) => {
      e.preventDefault(); e.stopPropagation();
      if(!h) return;
      openApiHistoryMenu(h, e.clientX, e.clientY, el);
    };
  });
}

function openApiHistoryMenu(h, x, y, anchor){
  let menu = q('restHistCtxMenu');
  if(!menu){ menu = document.createElement('div'); menu.id = 'restHistCtxMenu'; menu.className = 'colmenu'; document.body.appendChild(menu); }
  const isWsHist = h && h.kind === 'ws' && h.wsConfig;
  const curTab = activeTab();
  const canRestore = !!(curTab && app().state && app().state.listTab === curTab.key && ((isWsHist && curTab.kind === 'ws') || (!isWsHist && curTab.kind === 'api')));
  menu.innerHTML = `
    <div class="item" data-ha="open"><span>${esc(QI18N.t('rs.open_new_tab'))}</span></div>
    ${canRestore ? `<div class="item" data-ha="restore"><span>${esc(QI18N.t('rs.restore_cur_tab'))}</span></div>` : ''}
    <div class="item" data-ha="copyurl"><span>${esc(QI18N.t('rs.copy_url'))}</span></div>
    ${isWsHist ? '' : `<div class="item" data-ha="copycurl"><span>${esc(QI18N.t('rs.copy_curl'))}</span></div>`}
    <div class="item" data-ha="savecoll"><span>${esc(QI18N.t('rs.save_to_coll_dots'))}</span></div>
    <div class="sep"></div>
    <div class="item qm-danger" data-ha="del"><span>${esc(QI18N.t('rs.del_record'))}</span></div>`;
  showRestMenu('restHistCtxMenu', menu, x, y, [anchor]);
  menu.onclick = async (e) => {
    const it = e.target.closest('[data-ha]');
    if(!it) return;
    closeRestMenu('restHistCtxMenu');
    const a = it.dataset.ha;
    if(a === 'open'){
      if(isWsHist) newWsTab(h.wsConfig);
      else if(h.request) newApiTab('http', h.request);
    }
    else if(a === 'restore' && canRestore){
      if(!(await confirmAction(QI18N.t('rs.restore_hist_title'), QI18N.t('rs.restore_hist_cfm')))) return;
      if(isWsHist){
        const next = normalizeWsConfig(h.wsConfig);
        next.id = curTab.ws.id;
        next.collectionId = curTab.ws.collectionId;
        curTab.ws = next;
        markDirty(curTab);
        renderWsTab(q('restStage'), curTab);
      } else if(h.request){
        const next = normalizeApiItem(h.request);
        next.id = curTab.api.id;
        next.collectionId = curTab.api.collectionId;
        curTab.api = next;
        curTab.lastResult = h.result || null;
        markDirty(curTab);
        renderApiTab(q('restStage'), curTab);
      }
    }
    else if(a === 'copyurl') app().copyText(h.url || '', QI18N.t('rs.copied_url'));
    else if(a === 'copycurl' && h.request){
      const res = await apiFetch('/api/rest/curl/export', { method:'POST', body: JSON.stringify({ api: h.request, options: { multiline: true, shell: 'bash', resolveEnv: true } }) });
      if(res && res.ok) app().copyText(res.curl, QI18N.t('rs.copied_curl'));
    } else if(a === 'savecoll'){
      if(isWsHist) openSaveToCollDialog(h.wsConfig, null);
      else if(h.request) openSaveToCollDialog(h.request, null);
    }
    else if(a === 'del'){
      await apiFetch('/api/rest/history?id=' + encodeURIComponent(h.id), { method:'DELETE' });
      restState.history = (restState.history || []).filter(x => x.id !== h.id);
      renderApiHistory();
    }
  };
}

// ---------- 弹窗与保存体系（.rpd + QSAVE） ----------
function ensureModalShell(id, title, bodyHtml, footHtml, width){
  let ov = q(id + 'Overlay');
  let dlg = q(id);
  if(!ov){
    ov = document.createElement('div');
    ov.className = 'overlay';
    ov.id = id + 'Overlay';
    document.body.appendChild(ov);
  }
  if(!dlg){
    dlg = document.createElement('div');
    dlg.className = 'rpd';
    dlg.id = id;
    if(width) dlg.style.width = width;
    document.body.appendChild(dlg);
  }
  dlg.innerHTML = `<div class="rpd-head"><span>${esc(title)}</span><span class="spacer"></span><button class="btn sm" data-close-rpd="${id}" type="button">${esc(QI18N.t('rr.find_close'))}</button></div>
    <div class="rpd-body">${bodyHtml}</div>
    <div class="rpd-foot">${footHtml}</div>`;
  enhanceSelects(dlg);
  ov.classList.add('show');
  dlg.classList.add('show');
  let offEsc = null;
  const close = () => {
    if(offEsc){ offEsc(); offEsc = null; }
    ov.classList.remove('show');
    dlg.classList.remove('show');
  };
  if(window.LAYER && LAYER.regEsc){
    offEsc = LAYER.regEsc({
      id: 'restModal:' + id,
      priority: 92,
      isOpen: () => dlg.classList.contains('show'),
      onEscape: close
    });
  }
  ov.onclick = close;
  dlg.querySelector(`[data-close-rpd="${id}"]`).onclick = close;
  return { dlg, close };
}

function openInputModal(title, label, initVal){
  return new Promise(resolve => {
    const { close } = ensureModalShell('restInputDlg', title,
      `<div class="rpd-row"><span class="rp-lbl">${esc(label)}</span><input class="rpd-in" id="restInputVal" value="${esc(initVal||'')}"></div>`,
      `<span class="spacer"></span><button class="btn sm" id="restInCancel" type="button">${esc(QI18N.t('common.cancel'))}</button><button class="btn sm primary" id="restInOk" type="button">${esc(QI18N.t('rs.ok_btn'))}</button>`,
      'min(420px, calc(100vw - 40px))');
    const inp = q('restInputVal');
    inp.focus(); inp.select();
    q('restInCancel').onclick = () => { close(); resolve(null); };
    q('restInOk').onclick = () => { const v = inp.value.trim(); close(); resolve(v); };
    inp.onkeydown = (e) => { if(e.key === 'Enter'){ e.preventDefault(); q('restInOk').click(); } };
  });
}

async function saveApiTab(tab){
  if(!tab || !tab.api) return;
  if(tab.api.collectionId){
    const root = findCollectionNode(restState.collections, tab.api.collectionId);
    const existing = root ? findCollectionNode([root], tab.api.id) : null;
    if(existing){
      existing.name = tab.api.name || existing.name;
      existing.api = cloneObj(tab.api);
      const res = await apiFetch('/api/rest/collections', { method:'PUT', body: JSON.stringify({ collections: restState.collections }) });
      if(res && res.ok){
        restState.collections = res.collections || [];
        tab.dirty = false;
        tab.originApi = cloneObj(tab.api);
        app().renderListTabs();
        renderCollectionsPane();
        toast(QI18N.t('rs.saved_to_coll'));
        return;
      }
    }
  }
  openSaveToCollDialog(tab.api, tab);
}

function collectFolderOptions(nodes, depth, rootId){
  const out = [];
  (nodes || []).forEach(n => {
    if(n.type === 'collection' || n.type === 'folder'){
      const rid = rootId || n.id;
      const prefix = depth ? '　'.repeat(depth) + '└ ' : '';
      out.push({ id: n.id, rootId: rid, label: prefix + n.name });
      if(n.items) out.push(...collectFolderOptions(n.items, depth + 1, rid));
    }
  });
  return out;
}

async function openSaveToCollDialog(item, tab){
  const isWs = item && item.type === 'ws';
  if(!restState.collections.length){
    const def = { id: uid(), name: QI18N.t('rs.default_coll'), type: 'collection', items: [] };
    await apiFetch('/api/rest/collections', { method:'POST', body: JSON.stringify(def) }).then(r => { if(r && r.collections) restState.collections = r.collections; });
  }
  const opts = collectFolderOptions(restState.collections, 0, '');
  const defName = isWs
    ? ((item.name && !isDefaultWsName(item.name)) ? item.name : ((item.url && item.url.base) || QI18N.t('rws.new_ws')))
    : ((item.name && !(typeof _QR.isDefaultApiName === 'function' && _QR.isDefaultApiName(item.name))) ? item.name : ((item.url && item.url.base) || QI18N.t('rs.new_api_name')));
  const { close } = ensureModalShell('restSaveCollDlg', QI18N.t('rs.save_to_coll'),
    `<div class="rpd-row"><span class="rp-lbl">${esc(QI18N.t(isWs ? 'rws.save_coll_ws' : 'rs.api_name_lbl'))}</span><input class="rpd-in" id="restSaveName" value="${esc(defName)}"></div>
     <div class="rpd-row"><span class="rp-lbl">${esc(QI18N.t('rs.target_pos'))}</span><select data-qsel class="rpd-in" id="restSaveColSel">${opts.map(o=>`<option value="${esc(o.id)}" data-rid="${esc(o.rootId)}">${esc(o.label)}</option>`).join('')}</select></div>`,
    `<span class="spacer"></span><button class="btn sm" id="restSaveCancel" type="button">${esc(QI18N.t('common.cancel'))}</button><button class="btn sm primary" id="restSaveOk" type="button">${esc(QI18N.t('common.save'))}</button>`,
    'min(440px, calc(100vw - 40px))');
  q('restSaveCancel').onclick = close;
  q('restSaveOk').onclick = async () => {
    const name = q('restSaveName').value.trim() || QI18N.t(isWs ? 'rws.new_ws' : 'rs.unnamed_api');
    const sel = q('restSaveColSel');
    if(!sel) return;
    const targetId = sel.value;
    const rootId = (sel.selectedOptions && sel.selectedOptions[0] && sel.selectedOptions[0].dataset.rid) || targetId;
    const targetNode = findCollectionNode(restState.collections, targetId);
    if(!targetNode) return;
    const cp = cloneObj(item);
    cp.name = name;
    cp.collectionId = rootId;
    targetNode.items = targetNode.items || [];
    if(isWs){
      cp.type = 'ws';
      targetNode.items.push({ id: cp.id, name, type: 'ws', ws: cp });
    } else {
      targetNode.items.push({ id: cp.id, name, type: 'api', api: cp });
    }
    restState.collExpanded.add(targetId);
    const res = await apiFetch('/api/rest/collections', { method:'PUT', body: JSON.stringify({ collections: restState.collections }) });
    if(res && res.ok){
      restState.collections = res.collections || [];
      if(tab){
        if(isWs){
          tab.ws = cp; tab.refId = cp.id; tab.title = name; tab.dirty = false; tab.originWs = cloneObj(cp);
          app().renderListTabs();
          if(restState.activeKey === tab.key){ const st = q('restStage'); if(st) renderWsTab(st, tab); }
        } else {
          tab.api = cp; tab.refId = cp.id; tab.title = name; tab.dirty = false; tab.originApi = cloneObj(cp);
          app().renderListTabs();
          if(restState.activeKey === tab.key){ const st = q('restStage'); if(st) renderApiTab(st, tab); }
        }
      }
      renderCollectionsPane();
      close();
      toast(QI18N.t('rs.saved_to_named', { name: targetNode.name }));
    } else {
      targetNode.items.pop();
      toast((res && res.error) || QI18N.t('ho.save_fail'));
    }
  };
}

async function openBatchSaveToCollDialog(flows, convertFlow){
  const list = (Array.isArray(flows) ? flows : []).filter(Boolean);
  if(!list.length || typeof convertFlow !== 'function') return;
  if(!restState.collections.length){
    const def = { id: uid(), name: QI18N.t('rs.default_coll'), type: 'collection', items: [] };
    await apiFetch('/api/rest/collections', { method:'POST', body: JSON.stringify(def) }).then(r => { if(r && r.collections) restState.collections = r.collections; });
  }
  const opts = collectFolderOptions(restState.collections, 0, '');
  const { close } = ensureModalShell('restSaveCollDlg', QI18N.t('rs.batch_save_title'),
    `<div class="rpd-row"><span class="rp-lbl">${esc(QI18N.t('rs.batch_save_cnt'))}</span><span class="u-flex1-min0">${esc(QI18N.t('rs.batch_save_desc', { n: list.length }))}</span></div>
     <div class="rpd-row"><span class="rp-lbl">${esc(QI18N.t('rs.target_pos'))}</span><select data-qsel class="rpd-in" id="restSaveColSel">${opts.map(o=>`<option value="${esc(o.id)}" data-rid="${esc(o.rootId)}">${esc(o.label)}</option>`).join('')}</select></div>`,
    `<span class="spacer"></span><button class="btn sm" id="restSaveCancel" type="button">${esc(QI18N.t('common.cancel'))}</button><button class="btn sm primary" id="restSaveOk" type="button">${esc(QI18N.t('common.save'))}</button>`,
    'min(440px, calc(100vw - 40px))');
  q('restSaveCancel').onclick = close;
  let busy = false;
  q('restSaveOk').onclick = async () => {
    if(busy) return;
    const sel = q('restSaveColSel');
    if(!sel) return;
    const targetId = sel.value;
    const rootId = (sel.selectedOptions && sel.selectedOptions[0] && sel.selectedOptions[0].dataset.rid) || targetId;
    const targetNode = findCollectionNode(restState.collections, targetId);
    if(!targetNode) return;
    busy = true;
    const okBtn = q('restSaveOk');
    if(okBtn) okBtn.disabled = true;
    try{
      const okApis = [];
      let failed = 0;
      const concurrency = 4;
      for(let i = 0; i < list.length; i += concurrency){
        const results = await Promise.all(list.slice(i, i + concurrency).map(async (f) => {
          try{ return await convertFlow(f); }catch(e){ return null; }
        }));
        results.forEach(api => { if(api) okApis.push(api); else failed++; });
      }
      if(!okApis.length){
        toast(QI18N.t('rs.batch_no_convert'));
        return;
      }
      targetNode.items = targetNode.items || [];
      const prevLen = targetNode.items.length;
      okApis.forEach(item => {
        const cp = cloneObj(item);
        const isWs = cp.type === 'ws';
        const fallback = QI18N.t(isWs ? 'rws.new_ws' : 'rs.unnamed_api');
        const name = (cp.name || (cp.url && cp.url.base) || fallback).trim() || fallback;
        cp.name = name;
        cp.collectionId = rootId;
        if(isWs) targetNode.items.push({ id: cp.id, name, type: 'ws', ws: cp });
        else targetNode.items.push({ id: cp.id, name, type: 'api', api: cp });
      });
      restState.collExpanded.add(targetId);
      const res = await apiFetch('/api/rest/collections', { method:'PUT', body: JSON.stringify({ collections: restState.collections }) });
      if(res && res.ok){
        restState.collections = res.collections || [];
        renderCollectionsPane();
        close();
        toast(QI18N.t('rs.batch_saved_ok', { n: okApis.length, name: targetNode.name }) + (failed ? QI18N.t('rs.batch_saved_fail_n', { n: failed }) : ''));
      } else {
        targetNode.items.length = prevLen;
        toast((res && res.error) || QI18N.t('ho.save_fail'));
      }
    }finally{
      busy = false;
      if(okBtn) okBtn.disabled = false;
    }
  };
}

function openCollectionImportDialog(){
  const { close } = ensureModalShell('restImpColDlg', QI18N.t('rs.imp_col_title'),
    `<div class="rpd-row"><span class="rp-lbl">${esc(QI18N.t('rs.format_lbl'))}</span>
       <select data-qsel class="rpd-in" id="restImpFmt">
         <option value="auto">${esc(QI18N.t('rs.fmt_auto'))}</option>
         <option value="curl">${esc(QI18N.t('rs.fmt_curl'))}</option>
         <option value="postman">Postman Collection v2.1</option>
         <option value="openapi">OpenAPI / Swagger (JSON/YAML)</option>
         <option value="har">HAR</option>
         <option value="qing">qing JSON</option>
       </select>
     </div>
     <div class="rpd-row"><span class="rp-lbl">${esc(QI18N.t('re2.pick_file'))}</span><div class="qfile"><input type="file" id="restImpFile"><button class="btn sm qfile-btn" id="restImpPick" type="button">${esc(QI18N.t('re2.pick_file'))}</button><span class="qfile-name" id="restImpName">${esc(QI18N.t('re2.no_file'))}</span></div></div>
     <textarea class="rpd-ta" id="restImpTa" rows="8" placeholder="${esc(QI18N.t('rs.imp_col_ph'))}"></textarea>`,
    `<span class="spacer"></span><button class="btn sm" id="restImpCancel" type="button">${esc(QI18N.t('common.cancel'))}</button><button class="btn sm primary" id="restImpOk" type="button">${esc(QI18N.t('rl.import'))}</button>`,
    'min(560px, calc(100vw - 40px))');
  if(q('restImpPick') && q('restImpFile')) q('restImpPick').onclick = () => q('restImpFile').click();
  q('restImpFile').onchange = (e) => {
    const f = e.target.files && e.target.files[0];
    if(!f) return;
    if(q('restImpName')){ q('restImpName').textContent = f.name; q('restImpName').classList.add('has-file'); }
    const rd = new FileReader();
    rd.onload = () => { q('restImpTa').value = rd.result || ''; };
    rd.readAsText(f);
  };
  q('restImpCancel').onclick = close;
  q('restImpOk').onclick = async () => {
    const res = await apiFetch('/api/rest/collections/import', {
      method:'POST',
      body: JSON.stringify({ format: q('restImpFmt').value, content: q('restImpTa').value }),
    });
    if(res && res.ok){
      restState.collections = res.collections || [];
      if(res.environments) restState.envData = res.environments;
      renderCollectionsPane(); renderEnvsPane(); renderEnvSwitcher();
      close();
      toast(QI18N.t('rs.imported_cols_n', { n: res.importedCols || 0 }));
    } else {
      toast((res && res.error) || QI18N.t('rs.import_fail'));
    }
  };
}

function defaultCookieDomain(){
  const t = activeTab();
  if(t && t.kind === 'api' && t.api && t.api.url && t.api.url.base){
    try{
      const b = resolveVarsInText(t.api.url.base);
      return new URL(b.includes('://') ? b : 'http://' + b).hostname || 'localhost';
    }catch(_){}
  }
  return 'localhost';
}

function openCookieManager(editIdx){
  const kw = (restState.cookieFilter || '').toLowerCase();
  const list = (restState.cookies || []).map((c, i) => ({ c, i })).filter(({ c }) => !kw || (c.domain || '').toLowerCase().includes(kw) || (c.name || '').toLowerCase().includes(kw));
  const editing = (editIdx != null && restState.cookies[editIdx]) ? restState.cookies[editIdx] : null;
  const { close } = ensureModalShell('restCkDlg', QI18N.t('rs.ck_title'),
    `<div class="rest-ck-bar">
       <input data-qsearch class="finput rest-ck-search" id="ckSearchIn" value="${esc(restState.cookieFilter)}" placeholder="${esc(QI18N.t('rs.ck_search_ph'))}">
       <button class="btn sm" id="ckNewBtn" type="button">${esc(QI18N.t('rs.add_plus'))}</button>
       <button class="btn sm" id="ckBulkBtn" type="button">${esc(QI18N.t('rs.bulk_imp'))}</button>
       <button class="btn sm" id="ckClearBtn" type="button">${esc(QI18N.t('ssl.clear_all_btn'))}</button>
     </div>
     ${editing ? `<div class="rest-form rest-ck-edit">
       <div class="rest-form-row"><span class="rest-form-lbl">${esc(QI18N.t('rs.ck_dom_path'))}</span>
         <input class="finput u-flex1" id="ckEdDom" value="${esc(editing.domain||'')}" placeholder="example.com">
         <input class="finput rest-ck-path" id="ckEdPath" value="${esc(editing.path||'/')}" placeholder="/">
       </div>
       <div class="rest-form-row"><span class="rest-form-lbl">${esc(QI18N.t('rs.ck_name_val'))}</span>
         <input class="finput rest-ck-name" id="ckEdName" value="${esc(editing.name||'')}" placeholder="name">
         <input class="finput u-flex1" id="ckEdVal" value="${esc(editing.value||'')}" placeholder="value">
       </div>
       <div class="rest-form-row"><span class="rest-form-lbl">${esc(QI18N.t('rs.ck_attrs'))}</span>
         <label><input type="checkbox" id="ckEdSec"${editing.secure?' checked':''}> Secure</label>
         <label><input type="checkbox" id="ckEdHttp"${editing.httpOnly?' checked':''}> HttpOnly</label>
         <button class="btn sm primary u-mla" id="ckEdSave" type="button">${esc(QI18N.t('rs.ck_save'))}</button>
       </div>
     </div>` : ''}
     <div class="rest-ck-scroll">
       <table class="rest-kv-table"><thead><tr><th>${esc(QI18N.t('rs.col_dom'))}</th><th>${esc(QI18N.t('rs.col_path'))}</th><th>${esc(QI18N.t('rs.name_lbl'))}</th><th>${esc(QI18N.t('re2.col_val'))}</th><th class="rest-col-act">${esc(QI18N.t('ssl.col_act'))}</th></tr></thead>
       <tbody id="ckBody">${list.map(({ c, i })=>`<tr><td>${esc(c.domain)}</td><td>${esc(c.path||'/')}</td><td>${esc(c.name)}</td><td class="rest-ck-val">${esc(c.value)}</td><td><button class="btn sm" data-ckedit="${i}" type="button">${esc(QI18N.t('rs.ck_edit_short'))}</button> <button class="rest-kv-del" data-ckdel="${i}" type="button" data-tip="${esc(QI18N.t('common.delete'))}">×</button></td></tr>`).join('') || `<tr><td colspan="5" class="rest-ck-empty">${esc(QI18N.t('rs.ck_empty'))}</td></tr>`}</tbody></table>
     </div>`,
    `<span class="spacer"></span><button class="btn sm primary" id="ckCloseOk" type="button">${esc(QI18N.t('rs.done_btn'))}</button>`,
    'min(640px, calc(100vw - 40px))');

  q('ckCloseOk').onclick = close;
  const sIn = q('ckSearchIn');
  sIn.oninput = () => { restState.cookieFilter = sIn.value; openCookieManager(editIdx); };
  q('ckNewBtn').onclick = () => {
    restState.cookies.push({ id: uid(), domain: defaultCookieDomain(), path: '/', name: '', value: '' });
    openCookieManager(restState.cookies.length - 1);
  };
  if(q('ckEdSave')){
    q('ckEdSave').onclick = async () => {
      editing.domain = q('ckEdDom').value.trim() || defaultCookieDomain();
      editing.path = q('ckEdPath').value.trim() || '/';
      editing.name = q('ckEdName').value.trim();
      editing.value = q('ckEdVal').value;
      editing.secure = q('ckEdSec').checked;
      editing.httpOnly = q('ckEdHttp').checked;
      if(!editing.name){ toast(QI18N.t('rs.ck_name_empty')); return; }
      await apiFetch('/api/rest/cookies', { method:'PUT', body: JSON.stringify({ cookies: restState.cookies }) });
      openCookieManager();
      toast(QI18N.t('rs.ck_saved'));
    };
  }
  q('ckClearBtn').onclick = async () => {
    if(!(await confirmAction(QI18N.t('rs.ck_clear_title'), QI18N.t('rs.ck_clear_cfm'), true))) return;
    await apiFetch('/api/rest/cookies', { method:'DELETE' });
    restState.cookies = [];
    openCookieManager();
  };
  q('ckBulkBtn').onclick = async () => {
    const dom = defaultCookieDomain();
    const txt = await openInputModal(QI18N.t('rs.bulk_imp') + ' Cookie', QI18N.t('rs.ck_bulk_prompt', { dom }), '');
    if(!txt) return;
    const res = await apiFetch('/api/rest/cookies/import', { method:'POST', body: JSON.stringify({ text: txt, domain: dom }) });
    if(res && res.ok){ restState.cookies = res.cookies || []; openCookieManager(); }
  };
  document.querySelectorAll('[data-ckedit]').forEach(b => {
    b.onclick = () => openCookieManager(Number(b.dataset.ckedit));
  });
  document.querySelectorAll('[data-ckdel]').forEach(b => {
    b.onclick = async () => {
      restState.cookies.splice(Number(b.dataset.ckdel), 1);
      await apiFetch('/api/rest/cookies', { method:'PUT', body: JSON.stringify({ cookies: restState.cookies }) });
      openCookieManager();
    };
  });
}

function openCurlImportDialog(){
  const { close } = ensureModalShell('restCurlInDlg', QI18N.t('rs.imp_curl_title'),
    `<textarea class="rpd-ta" id="restCurlInTa" rows="7" placeholder="curl -X POST 'https:// api.example.com' -H 'Content-Type: application/json' -d '{}'"></textarea>`,
    `<span class="spacer"></span><button class="btn sm" id="restCiCancel" type="button">${esc(QI18N.t('common.cancel'))}</button><button class="btn sm primary" id="restCiOk" type="button">${esc(QI18N.t('rs.imp_and_open'))}</button>`,
    'min(540px, calc(100vw - 40px))');
  q('restCiCancel').onclick = close;
  q('restCiOk').onclick = async () => {
    if(await importCurlText(q('restCurlInTa').value)) close();
  };
}

async function openCurlExportDialog(tab){
  if(!tab || !tab.api) return;
  const run = async (opts) => {
    const res = await apiFetch('/api/rest/curl/export', { method:'POST', body: JSON.stringify({ api: tab.api, options: opts }) });
    if(res && res.ok && q('restCurlOutTa')) q('restCurlOutTa').value = res.curl || '';
  };
  const { close } = ensureModalShell('restCurlOutDlg', QI18N.t('rs.exp_curl_title'),
    `<div class="rest-ce-opts">
       <label><input type="checkbox" id="ceMulti" checked> ${esc(QI18N.t('rs.ce_multi'))}</label>
       <label><input type="checkbox" id="ceLong"> ${esc(QI18N.t('rs.ce_long'))}</label>
       <label><input type="checkbox" id="ceSingle" checked> ${esc(QI18N.t('rs.ce_single'))}</label>
       <label><input type="checkbox" id="ceProxy"> ${esc(QI18N.t('rs.ce_proxy'))}</label>
       <label><input type="checkbox" id="ceEnv" checked> ${esc(QI18N.t('rs.ce_env'))}</label>
       <select data-qsel class="finput rest-ce-shell" id="ceShell"><option value="bash">Bash</option><option value="cmd">CMD</option><option value="powershell">PowerShell</option></select>
     </div>
     <textarea class="rpd-ta" id="restCurlOutTa" rows="7" readonly></textarea>`,
    `<span class="spacer"></span><button class="btn sm" id="ceClose" type="button">${esc(QI18N.t('rr.find_close'))}</button><button class="btn sm primary" id="ceCopy" type="button">${esc(QI18N.t('rr.copy_tip'))}</button>`,
    'min(580px, calc(100vw - 40px))');
  const refresh = () => run({
    multiline: q('ceMulti').checked,
    longFlags: q('ceLong').checked,
    singleQuote: q('ceSingle').checked,
    withProxy: q('ceProxy').checked,
    resolveEnv: q('ceEnv').checked,
    shell: q('ceShell').value,
  });
  ['ceMulti','ceLong','ceSingle','ceProxy','ceEnv','ceShell'].forEach(id => { q(id).onchange = refresh; });
  q('ceClose').onclick = close;
  q('ceCopy').onclick = () => { app().copyText(q('restCurlOutTa').value, QI18N.t('rs.copied_curl')); close(); };
  refresh();
}

function openCustomMethodsDialog(){
  const list = restState.customMethods || [];
  const { close } = ensureModalShell('restMethodsDlg', QI18N.t('rs.rm_title'),
    `<div class="rpd-row"><input class="rpd-in" id="rmNewIn" placeholder="${esc(QI18N.t('rs.rm_ph'))}"><button class="btn sm primary" id="rmAddBtn" type="button">${esc(QI18N.t('ho.btn_add'))}</button></div>
     <div class="rest-rm-list">${list.map((m,i)=>`<span class="rest-mode-pill">${esc(m)} <b data-rmdel="${i}" class="u-ptr">×</b></span>`).join('') || `<span class="rest-form-hint">${esc(QI18N.t('rs.rm_empty'))}</span>`}</div>`,
    `<span class="spacer"></span><button class="btn sm primary" id="rmDone" type="button">${esc(QI18N.t('rs.done_btn'))}</button>`,
    'min(400px, calc(100vw - 40px))');
  q('rmDone').onclick = close;
  q('rmAddBtn').onclick = () => {
    const v = q('rmNewIn').value.trim().toUpperCase();
    if(v && !REST_METHODS.includes(v) && !list.includes(v)){ list.push(v); restState.customMethods = list; scheduleSaveWorkspace(); openCustomMethodsDialog(); }
  };
  document.querySelectorAll('[data-rmdel]').forEach(b => {
    b.onclick = () => { list.splice(Number(b.dataset.rmdel), 1); scheduleSaveWorkspace(); openCustomMethodsDialog(); };
  });
}

function openSendComboMenu(anchor, tab){
  const fmtSc = (k) => (window.QPLAT ? QPLAT.formatShortcut(k) : k);
  let menu = q('restSendComboMenu');
  if(!menu){ menu = document.createElement('div'); menu.id = 'restSendComboMenu'; menu.className = 'colmenu'; document.body.appendChild(menu); }
  menu.innerHTML = `
    <div class="item" data-sa="sendall"><span>${esc(QI18N.t('rs.send_all_req'))}</span></div>
    <div class="item" data-sa="cancelall"><span>${esc(QI18N.t('rs.cancel_all_req'))}</span></div>
    <div class="sep"></div>
    <div class="item" data-sa="savecoll"><span>${esc(QI18N.t('rs.save_to_coll_short'))}</span><span class="sc">${esc(fmtSc('Ctrl+S'))}</span></div>`;
  const r = anchor.getBoundingClientRect();
  showRestMenu('restSendComboMenu', menu, r.right - 190, r.bottom + 4, [anchor]);
  menu.onclick = (e) => {
    const it = e.target.closest('[data-sa]');
    if(!it) return;
    closeRestMenu('restSendComboMenu');
    const a = it.dataset.sa;
    if(a === 'sendall') sendAllTabs();
    else if(a === 'cancelall') cancelAllTabs();
    else if(a === 'savecoll') saveApiTab(tab);
  };
}

function openApiMoreMenu(anchor, tab){
  const fmtSc = (k) => (window.QPLAT ? QPLAT.formatShortcut(k) : k);
  let menu = q('restMoreMenu');
  if(!menu){ menu = document.createElement('div'); menu.id = 'restMoreMenu'; menu.className = 'colmenu'; document.body.appendChild(menu); }
  menu.innerHTML = `
    <div class="item" data-ma="impcurl"><span>${esc(QI18N.t('rs.imp_curl_dots'))}</span><span class="sc">${esc(fmtSc('Ctrl+I'))}</span></div>
    <div class="item" data-ma="expcurl"><span>${esc(QI18N.t('rs.exp_curl_dots'))}</span><span class="sc">${esc(fmtSc('Ctrl+E'))}</span></div>
    <div class="item" data-ma="codegen"><span>${esc(QI18N.t('rs.codegen_dots'))}</span><span class="sc">${esc(fmtSc('Alt+S'))}</span></div>
    <div class="sep"></div>
    <div class="item" data-ma="cookies"><span>${esc(QI18N.t('rs.manage_ck_dots'))}</span></div>
    <div class="item" data-ma="dup"><span>${esc(QI18N.t('rs.dup_cur_tab'))}</span></div>
    <div class="item" data-ma="reset"><span>${esc(QI18N.t('rs.reset_cur_req'))}</span><span class="sc">${esc(fmtSc('Ctrl+R'))}</span></div>
    <div class="item" data-ma="clear"><span>${esc(QI18N.t('rs.clear_cur_req'))}</span></div>`;
  const r = anchor.getBoundingClientRect();
  showRestMenu('restMoreMenu', menu, r.right - 200, r.bottom + 4, [anchor]);
  menu.onclick = (e) => {
    const it = e.target.closest('[data-ma]');
    if(!it) return;
    closeRestMenu('restMoreMenu');
    const a = it.dataset.ma;
    if(a === 'impcurl') openCurlImportDialog();
    else if(a === 'expcurl') openCurlExportDialog(tab);
    else if(a === 'codegen' && app().codegenOpen){
      const api = tab.api;
      app().codegenOpen({
        method: api.method,
        url: buildUrlFromSpec(api.url, api.settings.omitEqualSign),
        reqHeaders: (api.headers || []).filter(h=>!h.disabled).map(h=>[h.key, h.value]),
        reqBody: api.body ? (api.body.text || '') : '',
      });
    } else if(a === 'cookies') openCookieManager();
    else if(a === 'dup'){ const cp = cloneObj(tab.api); cp.id = uid(); cp.collectionId = ''; newApiTab('http', cp); }
    else if(a === 'reset' && tab.originApi){ tab.api = normalizeApiItem(tab.originApi); tab.dirty = false; renderApiTab(q('restStage'), tab); app().renderListTabs(); }
    else if(a === 'clear'){ tab.api = blankAPI(); tab.dirty = true; renderApiTab(q('restStage'), tab); app().renderListTabs(); }
  };
}

async function importRequestIntoNode(node, rid, mode){
  const label = QI18N.t(mode === 'curl' ? 'rs.imp_from_curl_here' : 'rs.imp_from_raw_here');
  const ph = mode === 'curl' ? "curl -X GET 'https://api.example.com'" : 'GET /api/ping HTTP/1.1\nHost: api.example.com\n\n';
  const { close } = ensureModalShell('restCollImpReqDlg', label,
    `<textarea class="rpd-ta" id="collImpReqTa" rows="7" placeholder="${esc(ph)}"></textarea>`,
    `<span class="spacer"></span><button class="btn sm" id="collImpReqCancel" type="button">${esc(QI18N.t('common.cancel'))}</button><button class="btn sm primary" id="collImpReqOk" type="button">${esc(QI18N.t('rl.import'))}</button>`,
    'min(520px, calc(100vw - 40px))');
  q('collImpReqCancel').onclick = close;
  q('collImpReqOk').onclick = async () => {
    const txt = q('collImpReqTa').value.trim();
    if(!txt) return;
    let api = null;
    if(mode === 'curl'){
      const res = await apiFetch('/api/rest/curl/parse', { method:'POST', body: JSON.stringify({ curl: txt }) }).catch(()=>null);
      if(res && res.ok && res.api) api = normalizeApiItem(res.api);
    } else {
      api = parseRawHTTPText(txt);
    }
    if(!api){ toast(QI18N.t('rs.parse_fail')); return; }
    api.id = uid();
    api.collectionId = rid;
    node.items = node.items || [];
    node.items.push({ id: api.id, name: api.name || QI18N.t('rs.imported_api_name'), type: 'api', api });
    restState.collExpanded.add(node.id);
    const saveRes = await apiFetch('/api/rest/collections', { method:'PUT', body: JSON.stringify({ collections: restState.collections }) });
    if(saveRes && saveRes.ok){
      restState.collections = saveRes.collections || [];
      renderCollectionsPane();
      close();
      openApiFromCollection(node.items[node.items.length - 1], rid);
      toast(QI18N.t('rs.imported_opened'));
    }
  };
}

function openCollContextMenu(nid, rid, ntype, x, y, anchor){
  let menu = q('restCollCtxMenu');
  if(!menu){ menu = document.createElement('div'); menu.id = 'restCollCtxMenu'; menu.className = 'colmenu'; document.body.appendChild(menu); }
  const node = findCollectionNode(restState.collections, nid);
  if(!node) return;
  const isLeaf = ntype === 'api' || ntype === 'ws';
  menu.innerHTML = (!isLeaf
    ? `<div class="item" data-ca="newapi"><span>${esc(QI18N.t('rs.menu_new_api'))}</span></div>
       <div class="item" data-ca="newws"><span>${esc(QI18N.t('rws.menu_new_ws'))}</span></div>
       <div class="item" data-ca="newdir"><span>${esc(QI18N.t('rs.new_folder'))}</span></div>
       <div class="item" data-ca="impcurl"><span>${esc(QI18N.t('rs.menu_imp_curl'))}</span></div>
       <div class="item" data-ca="impraw"><span>${esc(QI18N.t('rs.menu_imp_raw'))}</span></div>
       <div class="item" data-ca="settings"><span>${esc(QI18N.t('rs.menu_col_settings'))}</span></div>
       <div class="sep"></div>`
    : `<div class="item" data-ca="open"><span>${esc(QI18N.t('rs.menu_open_api'))}</span></div>`) +
    `<div class="item" data-ca="rename"><span>${esc(QI18N.t('tse.rename'))}</span></div>
     <div class="item qm-danger" data-ca="delete"><span>${esc(QI18N.t('common.delete'))}</span></div>`;
  showRestMenu('restCollCtxMenu', menu, x, y, [anchor]);
  menu.onclick = async (e) => {
    const it = e.target.closest('[data-ca]');
    if(!it) return;
    closeRestMenu('restCollCtxMenu');
    const a = it.dataset.ca;
    if(a === 'open'){
      if(ntype === 'ws') openWsFromCollection(node, rid);
      else openApiFromCollection(node, rid);
    }
    else if(a === 'settings') openCollTab(node);
    else if(a === 'newdir') createCollectionPrompt(node, 'folder');
    else if(a === 'impcurl') importRequestIntoNode(node, rid, 'curl');
    else if(a === 'impraw') importRequestIntoNode(node, rid, 'raw');
    else if(a === 'newapi'){
      const api = blankAPI(); api.name = QI18N.t('rs.new_api_name'); api.collectionId = rid;
      node.items = node.items || [];
      node.items.push({ id: api.id, name: api.name, type: 'api', api });
      restState.collExpanded.add(node.id);
      const res = await apiFetch('/api/rest/collections', { method:'PUT', body: JSON.stringify({ collections: restState.collections }) });
      if(res && res.ok){ restState.collections = res.collections || []; renderCollectionsPane(); openApiFromCollection(node.items[node.items.length - 1], rid); }
      else { node.items.pop(); toast((res && res.error) || QI18N.t('rs.create_fail')); }
    } else if(a === 'newws'){
      const ws = blankWS(); ws.name = QI18N.t('rws.new_ws'); ws.collectionId = rid;
      node.items = node.items || [];
      node.items.push({ id: ws.id, name: ws.name, type: 'ws', ws });
      restState.collExpanded.add(node.id);
      const res = await apiFetch('/api/rest/collections', { method:'PUT', body: JSON.stringify({ collections: restState.collections }) });
      if(res && res.ok){ restState.collections = res.collections || []; renderCollectionsPane(); openWsFromCollection(node.items[node.items.length - 1], rid); }
      else { node.items.pop(); toast((res && res.error) || QI18N.t('rs.create_fail')); }
    } else if(a === 'rename'){
      const nv = await openInputModal(QI18N.t('tse.rename'), QI18N.t('rs.new_name_lbl'), node.name);
      if(!nv) return;
      node.name = nv;
      if(node.api) node.api.name = nv;
      if(node.ws) node.ws.name = nv;
      const res = await apiFetch('/api/rest/collections', { method:'PUT', body: JSON.stringify({ collections: restState.collections }) });
      if(res && res.ok){ restState.collections = res.collections || []; renderCollectionsPane(); }
    } else if(a === 'delete'){
      if(!(await confirmAction(QI18N.t('rs.del_confirm_title'), QI18N.t('rs.del_confirm_named', { name: node.name }), true))) return;
      if(ntype === 'collection'){
        await apiFetch('/api/rest/collections?id=' + encodeURIComponent(nid), { method:'DELETE' });
        restState.collections = restState.collections.filter(c => c.id !== nid);
      } else {
        removeNodeById(restState.collections, nid);
        await apiFetch('/api/rest/collections', { method:'PUT', body: JSON.stringify({ collections: restState.collections }) });
      }
      renderCollectionsPane();
    }
  };
}

function removeNodeById(list, id){
  for(let i = 0; i < (list || []).length; i++){
    if(list[i].id === id){ list.splice(i, 1); return true; }
    if(list[i].items && removeNodeById(list[i].items, id)) return true;
  }
  return false;
}

function openRestTabMenu(key, x, y, anchor){
  const tab = findTab(key);
  if(!tab) return;
  let menu = q('restTabMenu');
  if(!menu){ menu = document.createElement('div'); menu.id = 'restTabMenu'; menu.className = 'colmenu'; document.body.appendChild(menu); }
  const fmtSc = (k) => (window.QPLAT ? QPLAT.formatShortcut(k) : k);
  const isApi = tab.kind === 'api';
  const isWs = tab.kind === 'ws';
  const wsRt = isWs ? getWsTabRuntime(key) : null;
  const wsActive = !!(wsRt && isWsStatusActive(wsRt.status));
  menu.innerHTML = `
    ${isApi ? `<div class="item" data-ta="send"><span>${esc(QI18N.t('rs.send_req'))}</span><span class="sc">${esc(fmtSc('Ctrl+Enter'))}</span></div>
      <div class="item" data-ta="dup"><span>${esc(QI18N.t('rs.dup_tab'))}</span></div>
      <div class="item" data-ta="save"><span>${esc(QI18N.t('rs.save_to_coll_short'))}</span><span class="sc">${esc(fmtSc('Ctrl+S'))}</span></div>
      <div class="item" data-ta="expcurl"><span>${esc(QI18N.t('rs.exp_curl_dots'))}</span></div>
      <div class="item" data-ta="reset"><span>${esc(QI18N.t('rs.reset_edits'))}</span></div>
      <div class="sep"></div>` : ''}
    ${isWs ? `<div class="item" data-ta="wsconn"><span>${esc(QI18N.t(wsActive ? 'rws.disconnect' : 'rws.connect'))}</span><span class="sc">Ctrl+Enter</span></div>
      <div class="item" data-ta="dup"><span>${esc(QI18N.t('rws.dup_ws'))}</span></div>
      <div class="item" data-ta="save"><span>${esc(QI18N.t('rs.save_to_coll_short'))}</span><span class="sc">Ctrl+S</span></div>
      <div class="item" data-ta="reset"><span>${esc(QI18N.t('rs.reset_edits'))}</span></div>
      <div class="sep"></div>` : ''}
    <div class="item" data-ta="sendall"><span>${esc(QI18N.t('rs.send_all'))}</span></div>
    <div class="item" data-ta="cancelall"><span>${esc(QI18N.t('rs.cancel_all'))}</span></div>
    <div class="sep"></div>
    <div class="item" data-ta="close"><span>${esc(QI18N.t('rs.close_tab'))}</span></div>
    <div class="item" data-ta="closeright"><span>${esc(QI18N.t('rs.close_right'))}</span></div>
    <div class="item" data-ta="closeother"><span>${esc(QI18N.t('rs.close_other_rest'))}</span></div>`;
  showRestMenu('restTabMenu', menu, x, y, [anchor]);
  menu.onclick = async (e) => {
    const it = e.target.closest('[data-ta]');
    if(!it) return;
    closeRestMenu('restTabMenu');
    const a = it.dataset.ta;
    if(a === 'send' && isApi){ app().setActiveListTab(key); sendApiTab(tab); }
    else if(a === 'wsconn' && isWs){
      app().setActiveListTab(key);
      if(wsActive) disconnectWsTab(key);
      else connectWsTab(tab);
    }
    else if(a === 'dup' && isApi){ const cp = cloneObj(tab.api); cp.id = uid(); cp.collectionId = ''; newApiTab('http', cp); }
    else if(a === 'dup' && isWs){ const cp = cloneObj(tab.ws); cp.id = uid(); cp.collectionId = ''; newWsTab(cp); }
    else if(a === 'save' && isApi) saveApiTab(tab);
    else if(a === 'save' && isWs) saveWsTab(tab);
    else if(a === 'expcurl' && isApi) openCurlExportDialog(tab);
    else if(a === 'reset' && isApi && tab.originApi){ tab.api = normalizeApiItem(tab.originApi); tab.dirty = false; if(activeTab()===tab) renderApiTab(q('restStage'), tab); app().renderListTabs(); }
    else if(a === 'reset' && isWs && tab.originWs){ tab.ws = normalizeWsConfig(tab.originWs); tab.dirty = false; if(activeTab()===tab) renderWsTab(q('restStage'), tab); app().renderListTabs(); }
    else if(a === 'sendall') sendAllTabs();
    else if(a === 'cancelall') cancelAllTabs();
    else if(a === 'close') closeTab(key);
    else if(a === 'closeright' || a === 'closeother'){
      const idx = restState.tabs.findIndex(t => t.key === key);
      if(idx < 0) return;
      const targets = a === 'closeright' ? restState.tabs.slice(idx + 1) : restState.tabs.filter(t => t.key !== key);
      if(!targets.length) return;
      const dirtyCount = targets.filter(t => t.dirty).length;
      const wsActiveCount = targets.filter(t => {
        if(t.kind !== 'ws') return false;
        const rt = getWsTabRuntime(t.key);
        return !!(rt && isWsStatusActive(rt.status));
      }).length;
      if(dirtyCount > 0 || wsActiveCount > 0){
        const ok = await confirmAction(QI18N.t('rs.close_tab_title'), QI18N.t('tab.close_batch_confirm_ws', { n: targets.length, ws: wsActiveCount, dirty: dirtyCount }), true);
        if(!ok) return;
      }
      for(const tt of targets.slice()){
        await closeTab(tt.key, true);
      }
      app().setActiveListTab(key);
    }
  };
}

function registerModals(){
  if(app().QSAVE){
    app().QSAVE.register('restApiTab', () => {
      const t = activeTab();
      return !!(t && app().state && app().state.listTab === t.key);
    }, () => {
      const t = activeTab();
      if(!t) return;
      if(t.kind === 'api') saveApiTab(t);
      else if(t.kind === 'ws') saveWsTab(t);
      else if(t.kind === 'coll' && q('collSaveBtn')) q('collSaveBtn').click();
      else if(t.kind === 'env' && q('envSaveBtn')) q('envSaveBtn').click();
    });
  }
  document.addEventListener('keydown', (e) => {
    const t = activeTab();
    if(!t || !app().state || app().state.listTab !== t.key) return;
    if(t.kind === 'ws'){
      const ek = window.QPLAT ? QPLAT.eventKey(e) : String(e.key || '').toLowerCase();
      if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key === 'Enter'){
        e.preventDefault();
        const rt = getWsTabRuntime(t.key);
        if(rt && isWsStatusActive(rt.status)) return;
        connectWsTab(t);
        return;
      }
      if(!e.ctrlKey && !e.metaKey && e.altKey && /^[1-6]$/.test(ek)){
        const map = ['send','params','headers','protocols','auth','settings'];
        t.requestTab = map[Number(ek) - 1];
        e.preventDefault();
        renderWsTab(q('restStage'), t);
        return;
      }
      return;
    }
    if(t.kind !== 'api') return;
    const k = e.key;
    const ek = window.QPLAT ? QPLAT.eventKey(e) : String(k || '').toLowerCase();
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && k === 'Enter'){
      e.preventDefault(); sendApiTab(t); return;
    }
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (k === 'i' || k === 'I')){
      e.preventDefault(); openCurlImportDialog(); return;
    }
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (k === 'e' || k === 'E')){
      e.preventDefault(); openCurlExportDialog(t); return;
    }
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (k === 'r' || k === 'R')){
      e.preventDefault();
      if(t.originApi){ t.api = normalizeApiItem(t.originApi); t.dirty = false; renderApiTab(q('restStage'), t); app().renderListTabs(); }
      return;
    }
    if(!e.ctrlKey && !e.metaKey && e.altKey && ek === 's'){
      e.preventDefault();
      if(app().codegenOpen){
        app().codegenOpen({
          method: t.api.method,
          url: buildUrlFromSpec(t.api.url, t.api.settings.omitEqualSign),
          reqHeaders: (t.api.headers || []).filter(h=>!h.disabled).map(h=>[h.key, h.value]),
          reqBody: t.api.body ? (t.api.body.text || '') : '',
        });
      }
      return;
    }
    if(!e.ctrlKey && !e.metaKey && e.altKey && ek === 'c'){
      e.preventDefault(); t.api.settings.autoCookie = !t.api.settings.autoCookie; markDirty(t); toast(QI18N.t(t.api.settings.autoCookie ? 'rs.auto_cookie_on' : 'rs.auto_cookie_off')); return;
    }
    if(!e.ctrlKey && !e.metaKey && e.altKey && ek === 'h'){
      e.preventDefault(); t.api.settings.autoSave = !t.api.settings.autoSave; markDirty(t); toast(QI18N.t(t.api.settings.autoSave ? 'rs.auto_save_on' : 'rs.auto_save_off')); return;
    }
    if(!e.ctrlKey && !e.metaKey && e.altKey && ek === 'i'){
      e.preventDefault(); t.api.settings.autoId = !t.api.settings.autoId; markDirty(t); toast(QI18N.t(t.api.settings.autoId ? 'rs.auto_id_on' : 'rs.auto_id_off')); return;
    }
    if(!e.ctrlKey && !e.metaKey && e.altKey && /^[1-7]$/.test(ek)){
      const map = ['params','headers','body','auth','script','doc','settings'];
      t.requestTab = map[Number(ek) - 1];
      e.preventDefault();
      renderApiTab(q('restStage'), t);
      return;
    }
    if(k === 'Escape' && restState.respMax && (!app().LAYER || !app().LAYER.hasOpen || !app().LAYER.hasOpen())){
      const fIn = q('restRespFindIn');
      if(fIn && document.activeElement === fIn) return;
      e.preventDefault();
      toggleRespMax(t);
    }
  });
}

window.QRest = Object.assign(window.QRest || {}, {
  initRest,
  getTabs,
  newApiTab,
  newWsTab,
  openApiFromCollection,
  openWsFromCollection,
  openCollTab,
  openEnvTab,
  closeTab,
  activateTab,
  onLayoutChange,
  composeFromFlow,
  saveFlowToCollection,
  saveFlowsToCollection,
  importCurlText,
  bindTabBarExtras,
  renderCollectionsPane,
  renderEnvsPane,
  renderApiHistory,
  flushWorkspace,
  isApiHistoryMode: () => restState.histMode === 'api',
  openTabMenu: (key, x, y, anchor) => openRestTabMenu(key, x, y, anchor),
});

Object.assign(_QR, {
  renderCollectionsPane, renderCollectionTab, renderEnvsPane, renderEnvTab,
  bindHistoryModeSwitch, renderApiHistory, openInputModal, openSaveToCollDialog, openBatchSaveToCollDialog,
  openCookieManager, saveApiTab, openCustomMethodsDialog, openSendComboMenu, openApiMoreMenu, registerModals
});
if(document.readyState === 'loading'){
  document.addEventListener('DOMContentLoaded', initRest);
} else {
  initRest();
}
})();
