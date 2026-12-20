(function(){
'use strict';
const _QR = window._QRest;
const {
  REST_METHODS, COMMON_HEADERS, enhanceSelects, restState, app, esc, toast, q,
  uid, apiFetch, defaultSettings, normalizeApiItem, cloneObj, confirmAction,
  scheduleSaveWorkspace, splitUrlToSpec, buildUrlFromSpec, activeTab,
  syncRestReqIndicator, syncReqTabBadges, markDirty, resolveVarsInText,
  attachVarAutocomplete, attachUrlAutocomplete
} = _QR;
function fmtBytes(...a){ return _QR.fmtBytes.apply(this, a); }
function renderRespPane(...a){ return _QR.renderRespPane.apply(this, a); }
function renderApiHistory(...a){ return _QR.renderApiHistory.apply(this, a); }
function saveApiTab(...a){ return _QR.saveApiTab.apply(this, a); }
function openCustomMethodsDialog(...a){ return _QR.openCustomMethodsDialog.apply(this, a); }
function openSendComboMenu(...a){ return _QR.openSendComboMenu.apply(this, a); }
function openApiMoreMenu(...a){ return _QR.openApiMoreMenu.apply(this, a); }
// ---------- API 请求标签页主渲染 ----------
function renderApiTab(stage, tab){
  const api = tab.api = normalizeApiItem(tab.api);
  const layout = (app().state && app().state.layout === 'vertical') ? 'vertical' : 'horizontal';
  const busy = restState.busyTabs.has(tab.key);
  const fullUrl = buildUrlFromSpec(api.url, api.settings.omitEqualSign);
  const allMethods = [...REST_METHODS, ...(restState.customMethods || [])];
  const isDebug = api.settings.proxy && api.settings.proxy.type === 'debug';
  const protoLabel = api.settings.protocol === 'http2' ? 'H2' : (api.settings.protocol === 'http1' ? 'H1.1' : 'Auto');
  const mCls = 'm-' + String(api.method || 'GET').toLowerCase();
  const reqPaneFlex = `style="flex:0 0 ${Math.round((tab.fraction || 0.46) * 100)}%"`; // ssot-allow: 动态分栏比例

  stage.innerHTML = `
    <div class="rest-addrbar">
      <select data-qsel data-qsel-method class="rest-method-sel ${esc(mCls)}" id="restMethodSel">
        ${allMethods.map(m => `<option value="${esc(m)}"${api.method === m ? ' selected' : ''}>${esc(m)}</option>`).join('')}
        <option value="__manage__">管理自定义方法…</option>
      </select>
      <div class="rest-url-wrap">
        <input class="rest-url-in" id="restUrlIn" type="text" value="${esc(fullUrl)}" placeholder="输入请求 URL（支持 <<变量>>，或直接粘贴 cURL 命令）" spellcheck="false" autocomplete="off">
        <button class="rest-proto-btn" id="restProtoBtn" type="button" data-tip="切换 HTTP 协议版本">${esc(protoLabel)}</button>
        <button class="rest-dbg-btn${isDebug ? ' on' : ''}" id="restDbgBtn" type="button" data-tip="${isDebug ? '跟随调试已开启：API 流量将走本地调试代理进入抓包列表' : '开启跟随调试（流量进入抓包列表并命中拦截器）'}">${qSvg('ic_tab_capture', 'qi', 'width="15" height="15"')}
        </button>
      </div>
      <div class="rest-send-grp">
        <button class="rest-send-btn${busy ? ' busy' : ''}" id="restSendBtn" type="button" data-tip="发送当前请求" data-tip-k="Ctrl+Enter">${busy ? '取消' : '发送'}</button>
        <button class="rest-send-arr${busy ? ' busy' : ''}" id="restSendArr" type="button" data-tip="批量发送 / 导入导出">▾</button>
      </div>
      <button class="btn sm" id="restSaveBtn" type="button" data-tip="保存到 API 集合" data-tip-k="Ctrl+S">保存</button>
      <button class="qicon" id="restMoreBtn" type="button" data-tip="更多操作">${qSvg('ic_action_more')}</button>
    </div>
    <div class="rest-split${restState.respMax ? ' resp-max' : ''}" data-layout="${layout}">
      <div class="rest-req-pane" id="restReqPane" ${reqPaneFlex}>
        <div class="rest-tabs" id="restReqTabs">
          ${[
            ['params', '参数'],
            ['headers', '请求头'],
            ['body', '请求体'],
            ['auth', '授权'],
            ['script', '脚本与提取'],
            ['doc', '文档'],
            ['settings', '设置'],
          ].map(([id, lbl]) =>
            `<div class="rest-tab${tab.requestTab === id ? ' active' : ''}" data-rtab="${id}">${lbl}<span class="rest-tab-badge"></span></div>`
          ).join('')}
        </div>
        <div class="rest-pane-body" id="restReqBody"></div>
      </div>
      <div class="rest-splitter" id="restSplitter"></div>
      <div class="rest-resp-pane qd-root" id="restRespPane"></div>
    </div>
    <div class="rest-debug-bar" id="restDebugBar"${isDebug ? '' : ' hidden'}>
      <span>跟随调试模式：API 流量将被拦截</span>
      <button class="rest-dbg-off" id="restDbgOffBtn" type="button">关闭</button>
    </div>`;

  syncReqTabBadges(tab);
  syncRestReqIndicator(false);

  const mSel = q('restMethodSel');
  mSel.onchange = () => {
    if(mSel.value === '__manage__'){
      mSel.value = api.method;
      openCustomMethodsDialog();
      return;
    }
    api.method = mSel.value;
    Array.from(mSel.classList).forEach(c => { if(/^m-/.test(c)) mSel.classList.remove(c); });
    mSel.classList.add('m-' + api.method.toLowerCase());
    if(typeof window.qsSyncEl === 'function') window.qsSyncEl(mSel);
    markDirty(tab);
  };

  const urlIn = q('restUrlIn');
  urlIn.oninput = () => {
    api.url = splitUrlToSpec(urlIn.value);
    markDirty(tab);
    if(tab.requestTab === 'params') renderReqSubPane(tab);
  };
  urlIn.addEventListener('paste', (e)=>{
    const txt = (e.clipboardData && e.clipboardData.getData('text')) || '';
    if(/^curl(\.exe)?\s+/i.test(txt.trim())){
      e.preventDefault();
      apiFetch('/api/rest/curl/parse', { method:'POST', body: JSON.stringify({ curl: txt }) }).then(res => {
        if(res && res.ok && res.api){
          const next = normalizeApiItem(res.api);
          next.id = api.id;
          next.collectionId = api.collectionId;
          tab.api = next;
          markDirty(tab);
          renderApiTab(stage, tab);
          toast('已自动解析粘贴的 cURL');
        }
      }).catch(()=>{});
    }
  });
  urlIn.addEventListener('keydown', (e)=>{
    if(e.key === 'Enter' && (e.ctrlKey || e.metaKey || !e.shiftKey)){
      const ac = q('restAcMenu');
      if(ac && ac.style.display === 'block') return;
      e.preventDefault();
      sendApiTab(tab);
    }
  });
  attachVarAutocomplete(urlIn, ()=>{
    api.url = splitUrlToSpec(urlIn.value);
    markDirty(tab);
    if(tab.requestTab === 'params') renderReqSubPane(tab);
  });
  attachUrlAutocomplete(urlIn, tab);

  q('restProtoBtn').onclick = () => {
    const order = ['auto', 'http1', 'http2'];
    const next = order[(order.indexOf(api.settings.protocol) + 1) % order.length];
    api.settings.protocol = next;
    markDirty(tab);
    renderApiTab(stage, tab);
  };

  const toggleDebug = () => {
    api.settings.proxy = api.settings.proxy || { type: 'system', value: '' };
    api.settings.proxy.type = (api.settings.proxy.type === 'debug') ? 'system' : 'debug';
    markDirty(tab);
    renderApiTab(stage, tab);
    toast(api.settings.proxy.type === 'debug' ? '已开启跟随调试（流量将进入抓包列表）' : '已关闭跟随调试');
  };
  q('restDbgBtn').onclick = toggleDebug;
  q('restDbgOffBtn').onclick = toggleDebug;

  q('restSendBtn').onclick = () => {
    if(restState.busyTabs.has(tab.key)) cancelApiTab(tab);
    else sendApiTab(tab);
  };
  q('restSendArr').onclick = () => openSendComboMenu(q('restSendArr'), tab);
  q('restSaveBtn').onclick = () => saveApiTab(tab);
  q('restMoreBtn').onclick = () => openApiMoreMenu(q('restMoreBtn'), tab);

  q('restReqTabs').onclick = (e) => {
    const el = e.target.closest('[data-rtab]');
    if(!el) return;
    tab.requestTab = el.dataset.rtab;
    q('restReqTabs').querySelectorAll('.rest-tab').forEach(x => x.classList.toggle('active', x === el));
    syncRestReqIndicator(true);
    renderReqSubPane(tab);
    scheduleSaveWorkspace();
  };

  bindRestSplitter(stage, tab);
  enhanceSelects(stage);
  renderReqSubPane(tab);
  renderRespPane(tab);
}

function bindRestSplitter(stage, tab){
  const sp = q('restSplitter');
  const reqPane = q('restReqPane');
  const split = stage.querySelector('.rest-split');
  if(!sp || !reqPane || !split) return;
  sp.onmousedown = (e) => {
    e.preventDefault();
    sp.classList.add('drag');
    document.body.classList.add('is-resizing');
    const isVert = split.dataset.layout === 'vertical';
    const rect = split.getBoundingClientRect();
    const onMove = (ev) => {
      const ratio = isVert
        ? (ev.clientX - rect.left) / Math.max(1, rect.width)
        : (ev.clientY - rect.top) / Math.max(1, rect.height);
      const clamped = Math.max(0.2, Math.min(0.8, ratio));
      tab.fraction = clamped;
      reqPane.style.flex = `0 0 ${Math.round(clamped * 100)}%`;
    };
    const onUp = () => {
      sp.classList.remove('drag');
      document.body.classList.remove('is-resizing');
      document.removeEventListener('mousemove', onMove);
      document.removeEventListener('mouseup', onUp);
      scheduleSaveWorkspace();
    };
    document.addEventListener('mousemove', onMove);
    document.addEventListener('mouseup', onUp);
  };
}

// ---------- 发送与取消 ----------
async function sendApiTab(tab){
  if(!tab || !tab.api) return;
  const reqId = uid();
  tab._inflightReqId = reqId;
  restState.busyTabs.add(tab.key);
  if(activeTab() === tab){
    const btn = q('restSendBtn');
    const arr = q('restSendArr');
    if(btn){ btn.textContent = '取消'; btn.classList.add('busy'); }
    if(arr) arr.classList.add('busy');
    renderRespPane(tab);
  }
  try{
    const res = await apiFetch('/api/rest/send', {
      method: 'POST',
      body: JSON.stringify({ reqId, api: tab.api }),
    });
    if(res && res.result){
      tab.lastResult = res.result;
      if(res.result.extractedVars && Object.keys(res.result.extractedVars).length){
        const envs = await apiFetch('/api/rest/environments').catch(()=>null);
        if(envs && envs.environments) restState.envData = envs;
      }
      if(tab.api.settings && tab.api.settings.autoCookie){
        const ck = await apiFetch('/api/rest/cookies').catch(()=>null);
        if(ck && Array.isArray(ck.cookies)) restState.cookies = ck.cookies;
      }
      if(tab.api.settings && tab.api.settings.autoSave){
        const hist = await apiFetch('/api/rest/history').catch(()=>null);
        if(hist && Array.isArray(hist.history)){
          restState.history = hist.history;
          if(restState.histMode === 'api') renderApiHistory();
        }
      }
    } else {
      tab.lastResult = { error: (res && res.error) || '发送失败', metrics: {} };
    }
  }catch(e){
    tab.lastResult = { error: String(e && e.message || e), metrics: {} };
  } finally {
    restState.busyTabs.delete(tab.key);
    tab._inflightReqId = '';
    scheduleSaveWorkspace();
    if(activeTab() === tab){
      const btn = q('restSendBtn');
      const arr = q('restSendArr');
      if(btn){ btn.textContent = '发送'; btn.classList.remove('busy'); }
      if(arr) arr.classList.remove('busy');
      renderRespPane(tab);
    }
  }
}

async function cancelApiTab(tab){
  if(!tab || !tab._inflightReqId) return;
  await apiFetch('/api/rest/cancel', {
    method: 'POST',
    body: JSON.stringify({ reqId: tab._inflightReqId }),
  }).catch(()=>{});
}

function sendAllTabs(){
  const apiTabs = restState.tabs.filter(t => t.kind === 'api');
  if(!apiTabs.length) return;
  apiTabs.forEach(t => {
    if(!restState.busyTabs.has(t.key)) sendApiTab(t);
  });
  toast(`已并发发送 ${apiTabs.length} 个请求`);
}

function cancelAllTabs(){
  const busy = restState.tabs.filter(t => t.kind === 'api' && restState.busyTabs.has(t.key));
  busy.forEach(t => cancelApiTab(t));
  if(busy.length) toast(`已取消 ${busy.length} 个在途请求`);
}

// ---------- KV 通用工具与末行幽灵行 ----------
function findCollectionNode(nodes, id){
  for(const n of (nodes || [])){
    if(n.id === id) return n;
    if(n.items){
      const hit = findCollectionNode(n.items, id);
      if(hit) return hit;
    }
  }
  return null;
}

function getInheritedForAPI(api){
  if(!api || !api.collectionId) return { query: [], headers: [] };
  const root = findCollectionNode(restState.collections, api.collectionId);
  if(!root) return { query: [], headers: [] };
  return { query: root.query || [], headers: root.headers || [] };
}

function kvToText(list){
  return (list || []).filter(x => !x.internal).map(x => (x.disabled ? '// ' : '') + (x.key || '') + ': ' + (x.value || '')).join('\n');
}

function textToKv(txt){
  const out = [];
  String(txt || '').replace(/\r\n/g, '\n').split('\n').forEach(line => {
    const t = line.trim();
    if(!t) return;
    let disabled = false;
    let raw = t;
    if(raw.startsWith('//')){ disabled = true; raw = raw.slice(2).trim(); }
    const idx = raw.indexOf(':');
    if(idx > 0) out.push({ key: raw.slice(0, idx).trim(), value: raw.slice(idx + 1).trim(), disabled });
    else if(raw) out.push({ key: raw, value: '', disabled });
  });
  return out;
}

function toggleTextAreaComments(ta, onSync){
  const val = ta.value;
  const s = ta.selectionStart || 0;
  const e = ta.selectionEnd || 0;
  const lineStart = val.lastIndexOf('\n', Math.max(0, s - 1)) + 1;
  let lineEnd = val.indexOf('\n', e);
  if(lineEnd < 0) lineEnd = val.length;
  const block = val.slice(lineStart, lineEnd);
  const lines = block.split('\n');
  const allCommented = lines.every(l => l.trim() === '' || l.trimStart().startsWith('//'));
  const nextLines = lines.map(l => {
    if(l.trim() === '') return l;
    if(allCommented) return l.replace(/^(\s*)\/\/\s?/, '$1');
    return '// ' + l;
  });
  const replaced = nextLines.join('\n');
  ta.value = val.slice(0, lineStart) + replaced + val.slice(lineEnd);
  ta.setSelectionRange(lineStart, lineStart + replaced.length);
  if(onSync) onSync(ta.value);
}

function renderKVEditor(host, list, opts){
  opts = opts || {};
  const modeKey = opts.modeKey || '';
  const isText = !!restState.kvTextMode[modeKey];
  const inherited = opts.inherited || [];
  const rows = list || [];
  const visibleRows = rows.map((r, i) => ({ r, i })).filter(x => !x.r.internal);
  const allChecked = visibleRows.length > 0 && visibleRows.every(x => !x.r.disabled);

  const renderRowHtml = (r, idx, ghostNum) => {
    const isGhost = idx == null;
    return `<tr class="${isGhost ? 'ghost' : (r.disabled ? 'disabled' : '')}" ${isGhost ? 'data-ghost="1"' : `data-idx="${idx}"`}>
      <td><input type="checkbox" class="kv-en"${isGhost ? ' disabled' : (r.disabled ? '' : ' checked')}></td>
      <td><input class="rest-kv-in kv-k" value="${esc(r.key || '')}" placeholder="${isGhost ? `键 ${ghostNum}` : 'Key'}"${opts.keyDatalist ? ` data-qhdr-suggest="1"` : ''}></td>
      <td><input class="rest-kv-in kv-v" value="${esc(r.value || '')}" placeholder="${isGhost ? `值 ${ghostNum}` : 'Value'}"></td>
      <td><input class="rest-kv-in kv-d" value="${esc(r.desc || '')}" placeholder="${isGhost ? '说明' : '说明'}"></td>
      <td>${isGhost ? '' : `<button class="rest-kv-del" type="button" data-del="${idx}" data-tip="删除此行">×</button>`}</td>
    </tr>`;
  };

  host.innerHTML = `
    <div class="rest-kv-bar">
      <button class="btn sm" id="restKvAdd" type="button">+ 添加</button>
      <button class="btn sm" id="restKvMode" type="button">${isText ? '表格模式' : '文本模式'}</button>
      <button class="btn sm" id="restKvClear" type="button">清空</button>
      ${opts.extraBtnHtml || ''}
      <span class="rest-form-hint u-mla">${isText ? (window.QPLAT && QPLAT.formatShortcutText ? QPLAT.formatShortcutText('每行 key: value，Ctrl+/ 注释禁用') : '每行 key: value，Ctrl+/ 注释禁用') : '支持 <<变量>> 引用'}</span>
    </div>
    ${isText
      ? `<textarea class="rest-text-ta" id="restKvTa" spellcheck="false" placeholder="key: value">${esc(kvToText(rows))}</textarea>`
      : `<table class="rest-kv-table">
          <thead><tr>
            <th class="rest-col-chk"><input type="checkbox" id="restKvAll"${allChecked ? ' checked' : ''}${visibleRows.length ? '' : ' disabled'} data-tip="全选 / 取消全选"></th>
            <th>键</th><th>值</th><th class="rest-col-desc">说明</th><th class="rest-col-del"></th>
          </tr></thead>
          <tbody id="restKvTbody">
            ${inherited.map(ih => `<tr class="inherited${ih.disabled ? ' disabled' : ''}" data-ih-key="${esc(ih.key)}">
              <td><input type="checkbox" class="ih-en"${ih.toggleable ? '' : ' disabled'}${ih.disabled ? '' : ' checked'}></td>
              <td><input class="rest-kv-in" value="${esc(ih.key)}" readonly></td>
              <td><input class="rest-kv-in" value="${esc(ih.value)}" readonly></td>
              <td><span class="rest-kv-tag${ih.overridden ? ' ovr' : ''}">${esc(ih.tag || '继承')}</span></td>
              <td></td>
            </tr>`).join('')}
            ${visibleRows.map(({ r, i }) => renderRowHtml(r, i, 0)).join('')}
            ${renderRowHtml({}, null, visibleRows.length + 1)}
          </tbody>
        </table>`}`;

  q('restKvMode').onclick = () => {
    restState.kvTextMode[modeKey] = !isText;
    renderKVEditor(host, list, opts);
  };
  q('restKvClear').onclick = () => {
    const keepInternal = rows.filter(x => x.internal);
    rows.length = 0;
    keepInternal.forEach(x => rows.push(x));
    opts.onChange();
    renderKVEditor(host, rows, opts);
  };
  q('restKvAdd').onclick = () => {
    if(isText){
      const ta = q('restKvTa');
      ta.value = (ta.value ? ta.value + '\n' : '') + 'key: value';
      opts.onReplace(textToKv(ta.value));
      return;
    }
    rows.push({ key: '', value: '', disabled: false });
    opts.onChange();
    renderKVEditor(host, rows, opts);
  };
  if(opts.bindExtra) opts.bindExtra();

  if(isText){
    const ta = q('restKvTa');
    const syncText = (v) => {
      const keepInternal = rows.filter(x => x.internal);
      opts.onReplace([...textToKv(v), ...keepInternal]);
    };
    ta.oninput = () => syncText(ta.value);
    ta.addEventListener('keydown', (e) => {
      if((e.ctrlKey || e.metaKey) && e.key === '/'){
        e.preventDefault();
        toggleTextAreaComments(ta, syncText);
      }
    });
    attachVarAutocomplete(ta, () => syncText(ta.value));
    return;
  }

  if(opts.keyDatalist && window.QCOMBO){
    host.querySelectorAll('input[data-qhdr-suggest="1"]').forEach(inp => QCOMBO.suggest(inp, COMMON_HEADERS));
  }

  const allChk = q('restKvAll');
  if(allChk){
    allChk.onchange = () => {
      const en = allChk.checked;
      visibleRows.forEach(({ r }) => { r.disabled = !en; });
      opts.onChange();
      renderKVEditor(host, rows, opts);
    };
  }

  const tbody = q('restKvTbody');
  if(!tbody) return;

  tbody.querySelectorAll('tr.inherited .ih-en').forEach(chk => {
    chk.onchange = () => {
      const tr = chk.closest('tr');
      const ihKey = tr ? tr.dataset.ihKey : '';
      if(opts.onToggleInherited && ihKey) opts.onToggleInherited(ihKey, chk.checked);
    };
  });

  const bindDataRow = (tr) => {
    const i = Number(tr.dataset.idx);
    const en = tr.querySelector('.kv-en');
    const k = tr.querySelector('.kv-k');
    const v = tr.querySelector('.kv-v');
    const d = tr.querySelector('.kv-d');
    const del = tr.querySelector('[data-del]');
    if(en) en.onchange = () => { rows[i].disabled = !en.checked; tr.classList.toggle('disabled', !en.checked); opts.onChange(); };
    if(k) k.oninput = () => { rows[i].key = k.value; opts.onChange(); };
    if(v){
      v.oninput = () => { rows[i].value = v.value; opts.onChange(); };
      attachVarAutocomplete(v, () => { rows[i].value = v.value; opts.onChange(); });
    }
    if(d) d.oninput = () => { rows[i].desc = d.value; opts.onChange(); };
    if(del) del.onclick = () => { rows.splice(i, 1); opts.onChange(); renderKVEditor(host, rows, opts); };
  };
  tbody.querySelectorAll('tr[data-idx]').forEach(bindDataRow);

  const bindGhostRow = (gtr) => {
    if(!gtr) return;
    const promote = (ev) => {
      const kEl = gtr.querySelector('.kv-k');
      const vEl = gtr.querySelector('.kv-v');
      const dEl = gtr.querySelector('.kv-d');
      if(!kEl.value && !vEl.value && !dEl.value) return;
      const newRow = { key: kEl.value, value: vEl.value, desc: dEl.value, disabled: false };
      const idx = rows.length;
      rows.push(newRow);
      gtr.removeAttribute('data-ghost');
      gtr.classList.remove('ghost');
      gtr.dataset.idx = String(idx);
      const en = gtr.querySelector('.kv-en');
      if(en){ en.disabled = false; en.checked = true; }
      kEl.placeholder = 'Key';
      vEl.placeholder = 'Value';
      gtr.lastElementChild.innerHTML = `<button class="rest-kv-del" type="button" data-del="${idx}" data-tip="删除此行">×</button>`;
      kEl.oninput = null; vEl.oninput = null; dEl.oninput = null;
      bindDataRow(gtr);
      opts.onChange();

      const nextNum = rows.filter(x => !x.internal).length + 1;
      const tmp = document.createElement('tbody');
      tmp.innerHTML = renderRowHtml({}, null, nextNum);
      const nextGhost = tmp.firstElementChild;
      tbody.appendChild(nextGhost);
      bindGhostRow(nextGhost);
    };
    gtr.querySelector('.kv-k').oninput = promote;
    gtr.querySelector('.kv-v').oninput = promote;
    gtr.querySelector('.kv-d').oninput = promote;
  };
  bindGhostRow(tbody.querySelector('tr[data-ghost="1"]'));
}

// ---------- 请求子面板 ----------
function buildInternalHeaderRows(api, inhHeaders){
  const urlSpec = api.url || {};
  let hostVal = '';
  try{
    const base = resolveVarsInText(urlSpec.base || '');
    if(base) hostVal = new URL(base.includes('://') ? base : 'http://' + base).host;
  }catch(_){}

  const userKeys = new Set((api.headers || []).filter(h => !h.internal && !h.disabled).map(h => (h.key || '').toLowerCase()));
  const disabledInt = new Set((api.headers || []).filter(h => h.internal && h.disabled).map(h => (h.key || '').toLowerCase()));

  const list = [];
  if(api.settings && api.settings.autoId){
    list.push({ key: 'Qing-Id', value: '自动生成 qing-id-{UUID}', toggleable: true });
  }
  if(hostVal){
    list.push({ key: 'Host', value: hostVal, toggleable: false });
  }
  list.push(
    { key: 'User-Agent', value: 'qing/1.2', toggleable: true },
    { key: 'Accept', value: '*/*', toggleable: true },
    { key: 'Accept-Encoding', value: 'gzip, deflate, br', toggleable: true },
    { key: 'Connection', value: (api.settings && api.settings.protocol === 'http2') ? 'HTTP/2 多路复用' : 'keep-alive', toggleable: false }
  );
  if(api.body && api.body.mode && api.body.mode !== 'none'){
    const ct = autoContentTypeHint(api.body);
    if(ct && api.body.mode !== 'raw'){
      list.push({ key: 'Content-Type', value: ct, toggleable: true });
    }
    list.push({ key: 'Content-Length', value: '默认自动计算', toggleable: false });
  }
  if(api.settings && api.settings.autoCookie && urlSpec.base){
    const matched = (restState.cookies || []).filter(c => hostVal && hostVal.toLowerCase().endsWith((c.domain || '').replace(/^\./, '').toLowerCase()));
    if(matched.length){
      list.push({ key: 'Cookie', value: matched.map(c => `${c.name}=${c.value}`).join('; '), toggleable: true });
    }
  }
  if(api.auth && api.auth.mode && api.auth.mode !== 'none'){
    list.push({ key: 'Authorization', value: `来自授权 (${api.auth.mode})`, toggleable: false });
  }

  return list.map(ih => {
    const low = ih.key.toLowerCase();
    const ovr = userKeys.has(low);
    const dis = disabledInt.has(low);
    return {
      key: ih.key,
      value: ih.value,
      toggleable: ih.toggleable,
      disabled: dis,
      overridden: ovr,
      tag: ovr ? '已被覆盖' : '内置',
    };
  });
}

function renderReqSubPane(tab){
  const body = q('restReqBody');
  if(!body || !tab || !tab.api) return;
  const api = tab.api;
  const inh = getInheritedForAPI(api);

  if(tab.requestTab === 'params'){
    api.url.query = api.url.query || [];
    const syncUrl = () => {
      const urlIn = q('restUrlIn');
      if(urlIn) urlIn.value = buildUrlFromSpec(api.url, api.settings.omitEqualSign);
    };
    renderKVEditor(body, api.url.query, {
      modeKey: tab.key + ':params',
      inherited: inh.query.map(x => Object.assign({}, x, { tag: '继承' })),
      onChange: () => { syncUrl(); markDirty(tab); },
      onReplace: (arr) => { api.url.query = arr; syncUrl(); markDirty(tab); },
    });
    return;
  }

  if(tab.requestTab === 'headers'){
    ensureHeaderDatalist();
    api.headers = api.headers || [];
    const internalRows = buildInternalHeaderRows(api, inh.headers);
    const showInt = !!api.showInternalHeaders;
    const inhRows = inh.headers.map(x => Object.assign({}, x, { tag: '继承' }));
    const cookieRows = api.headers.filter(h => !h.internal && !h.disabled && /^cookie$/i.test(h.key || ''));
    const canMerge = cookieRows.length > 1;
    const canSplit = cookieRows.some(c => (c.value || '').includes(';'));

    renderKVEditor(body, api.headers, {
      modeKey: tab.key + ':headers',
      keyDatalist: 'restCommonHeadersList',
      inherited: showInt ? [...internalRows, ...inhRows] : inhRows,
      extraBtnHtml: `
        <button class="btn sm" id="restToggleInternalHdr" type="button" data-tip="切换显示/隐藏内置自动请求头">${showInt ? '隐藏内置头' : `显示内置头 (已隐藏${internalRows.length}项)`}</button>
        ${canSplit ? `<button class="btn sm" id="restSplitCookieBtn" type="button" data-tip="将多段 Cookie 拆分为独立行以便逐项禁用">拆分 Cookie</button>` : ''}
        ${canMerge ? `<button class="btn sm" id="restMergeCookieBtn" type="button" data-tip="将多条 Cookie 请求头合并为一条">合并 Cookies</button>` : ''}`,
      bindExtra: () => {
        const b = q('restToggleInternalHdr');
        if(b) b.onclick = () => { api.showInternalHeaders = !api.showInternalHeaders; renderReqSubPane(tab); };
        const sp = q('restSplitCookieBtn');
        if(sp) sp.onclick = async () => {
          if(!(await confirmAction('拆分 Cookie', '确定将 Cookie 请求头拆分成多行以便单独勾选控制吗？'))) return;
          const next = [];
          api.headers.forEach(h => {
            if(!h.internal && !h.disabled && /^cookie$/i.test(h.key || '') && (h.value || '').includes(';')){
              h.value.split(';').map(x => x.trim()).filter(Boolean).forEach(part => {
                next.push({ key: 'Cookie', value: part, disabled: false });
              });
            } else {
              next.push(h);
            }
          });
          api.headers = next;
          markDirty(tab);
          renderReqSubPane(tab);
        };
        const mg = q('restMergeCookieBtn');
        if(mg) mg.onclick = async () => {
          if(!(await confirmAction('合并 Cookies', '是否合并全部启用的自定义 Cookie 请求头为单行？'))) return;
          const vals = [];
          let insertIdx = -1;
          const next = [];
          api.headers.forEach(h => {
            if(!h.internal && !h.disabled && /^cookie$/i.test(h.key || '')){
              if(insertIdx < 0) insertIdx = next.length;
              if((h.value || '').trim()) vals.push(h.value.trim());
            } else {
              next.push(h);
            }
          });
          if(vals.length){
            next.splice(Math.max(0, insertIdx), 0, { key: 'Cookie', value: vals.join('; '), disabled: false });
          }
          api.headers = next;
          markDirty(tab);
          renderReqSubPane(tab);
        };
      },
      onToggleInherited: (ihKey, enabled) => {
        const low = ihKey.toLowerCase();
        api.headers = api.headers.filter(h => !(h.internal && (h.key || '').toLowerCase() === low));
        if(!enabled){
          api.headers.push({ key: ihKey, value: '', internal: true, disabled: true });
        }
        markDirty(tab);
        renderReqSubPane(tab);
      },
      onChange: () => markDirty(tab),
      onReplace: (arr) => { api.headers = arr; markDirty(tab); },
    });
    return;
  }

  if(tab.requestTab === 'body'){
    renderReqBodyPane(body, tab);
    return;
  }
  if(tab.requestTab === 'auth'){
    renderReqAuthPane(body, tab);
    return;
  }
  if(tab.requestTab === 'script'){
    renderReqScriptPane(body, tab);
    return;
  }
  if(tab.requestTab === 'doc'){
    api.documentation = api.documentation || { content: '' };
    const isPrev = !!restState.docPreview[tab.key];
    body.innerHTML = `<div class="rest-kv-bar">
        <span>接口文档 (Markdown)</span>
        <button class="btn sm u-mla" id="restDocModeBtn" type="button">${isPrev ? '编辑模式' : '预览 Markdown'}</button>
      </div>
      ${isPrev
        ? `<div class="rest-md-preview">${renderMarkdownSafe(api.documentation.content || '')}</div>`
        : `<textarea class="rest-text-ta" id="restDocTa" placeholder="在此编写接口说明、示例或注意事项…">${esc(api.documentation.content || '')}</textarea>`}`;
    q('restDocModeBtn').onclick = () => { restState.docPreview[tab.key] = !isPrev; renderReqSubPane(tab); };
    if(!isPrev){
      q('restDocTa').oninput = () => { api.documentation.content = q('restDocTa').value; api.documentation.updatedAt = Date.now(); markDirty(tab); };
    }
    return;
  }
  if(tab.requestTab === 'settings'){
    renderReqSettingsPane(body, tab);
  }
}

function renderMarkdownSafe(md){
  const lines = String(md || '').replace(/\r\n/g, '\n').split('\n');
  let html = '';
  let inCode = false;
  let codeBuf = [];
  const inline = (s) => esc(s)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/\[([^\]]+)\]\((https?:\/\/[^)]+)\)/g, '<a href="$2" target="_blank" rel="noopener">$1</a>');

  for(const ln of lines){
    if(ln.startsWith('```')){
      if(inCode){
        html += `<pre><code>${esc(codeBuf.join('\n'))}</code></pre>`;
        codeBuf = [];
        inCode = false;
      } else {
        inCode = true;
      }
      continue;
    }
    if(inCode){ codeBuf.push(ln); continue; }
    if(/^###\s+/.test(ln)) html += `<h3>${inline(ln.replace(/^###\s+/, ''))}</h3>`;
    else if(/^##\s+/.test(ln)) html += `<h2>${inline(ln.replace(/^##\s+/, ''))}</h2>`;
    else if(/^#\s+/.test(ln)) html += `<h1>${inline(ln.replace(/^#\s+/, ''))}</h1>`;
    else if(/^[-*]\s+/.test(ln)) html += `<div class="rest-md-li">• ${inline(ln.replace(/^[-*]\s+/, ''))}</div>`;
    else if(ln.trim() === '') html += '<div class="rest-md-gap"></div>';
    else html += `<div>${inline(ln)}</div>`;
  }
  if(inCode && codeBuf.length) html += `<pre><code>${esc(codeBuf.join('\n'))}</code></pre>`;
  return html || '<span class="rest-form-hint">暂无文档内容</span>';
}

function ensureHeaderDatalist(){
  // 统一改为 QCOMBO.suggest 浮层，不再创建原生 <datalist>
}

function autoContentTypeHint(b){
  if(!b) return '';
  switch(b.mode){
    case 'json': return 'application/json; charset=utf-8';
    case 'text': return 'text/plain; charset=utf-8';
    case 'xml': return 'application/xml; charset=utf-8';
    case 'urlencode': return 'application/x-www-form-urlencoded';
    case 'multipart': return 'multipart/form-data; boundary=…';
    case 'binary': return '自动按文件扩展名推导';
    default: return '';
  }
}

function renderReqBodyPane(body, tab){
  const api = tab.api;
  const b = api.body = api.body || { mode: 'none' };
  const modes = [
    ['none','none'], ['json','JSON'], ['text','Text'], ['xml','XML'],
    ['raw','Raw'], ['urlencode','Urlencode'], ['multipart','Form-data'], ['binary','文件']
  ];
  body.innerHTML = `
    <div class="rest-body-modes">
      ${modes.map(([m, lbl]) => `<button class="rest-mode-pill${b.mode === m ? ' active' : ''}" data-bmode="${m}" type="button">${lbl}</button>`).join('')}
    </div>
    <div id="restBodyContent" class="u-col-fill"></div>`;

  body.querySelectorAll('[data-bmode]').forEach(btn => {
    btn.onclick = () => { b.mode = btn.dataset.bmode; markDirty(tab); renderReqBodyPane(body, tab); };
  });

  const box = q('restBodyContent');
  if(b.mode === 'none'){
    box.innerHTML = `<div class="rest-empty">当前请求无请求体（支持 GET 切换为其它模式携带 Body）</div>`;
    return;
  }
  if(b.mode === 'urlencode'){
    b.urlencodes = b.urlencodes || [];
    renderKVEditor(box, b.urlencodes, {
      modeKey: tab.key + ':urlencode',
      onChange: () => markDirty(tab),
      onReplace: (arr) => { b.urlencodes = arr; markDirty(tab); },
    });
    return;
  }
  if(b.mode === 'multipart'){
    b.multiparts = b.multiparts || [];
    const mpKey = tab.key + ':mp';
    const isMpText = !!restState.kvTextMode[mpKey];
    if(isMpText){
      const mpAsText = b.multiparts.filter(p => p.type !== 2).map(p => (p.disabled ? '// ' : '') + (p.name || '') + ': ' + (p.payload || '')).join('\n');
      box.innerHTML = `
        <div class="rest-kv-bar">
          <button class="btn sm" id="restMpMode" type="button">表格模式</button>
          <span class="rest-form-hint u-mla">每行 name: value（文件分片仅在表格模式编辑）</span>
        </div>
        <textarea class="rest-text-ta" id="restMpTa" spellcheck="false" placeholder="field: value">${esc(mpAsText)}</textarea>`;
      q('restMpMode').onclick = () => { restState.kvTextMode[mpKey] = false; renderReqBodyPane(body, tab); };
      const ta = q('restMpTa');
      const syncMp = (v) => {
        const files = b.multiparts.filter(p => p.type === 2);
        const texts = textToKv(v).map(kv => ({ type: kv.value.includes('\n') ? 1 : 0, name: kv.key, payload: kv.value, disabled: kv.disabled }));
        b.multiparts = [...texts, ...files];
        markDirty(tab);
      };
      ta.oninput = () => syncMp(ta.value);
      ta.addEventListener('keydown', (e) => {
        if((e.ctrlKey || e.metaKey) && e.key === '/'){
          e.preventDefault();
          toggleTextAreaComments(ta, syncMp);
        }
      });
      return;
    }

    box.innerHTML = `
      <div class="rest-kv-bar">
        <button class="btn sm" id="restMpAddText" type="button">+ 文本字段</button>
        <button class="btn sm" id="restMpAddFile" type="button">+ 文件字段</button>
        <button class="btn sm" id="restMpMode" type="button">文本模式</button>
      </div>
      <table class="rest-kv-table">
        <thead><tr><th class="rest-col-chk"></th><th class="rest-col-type">类型</th><th class="rest-col-desc">字段名</th><th>值 / 文件</th><th class="rest-col-hdr">头部</th><th class="rest-col-del"></th></tr></thead>
        <tbody id="restMpBody">
          ${b.multiparts.map((p, i) => {
            const hCnt = (p.headers || []).filter(h => !h.disabled && h.key).length;
            const expKey = mpKey + ':' + i;
            const expanded = !!restState.mpExpanded[expKey];
            return `<tr class="${p.disabled ? 'disabled' : ''}" data-mp="${i}">
              <td><input type="checkbox" class="mp-en"${p.disabled ? '' : ' checked'}></td>
              <td><select data-qsel class="finput mp-type rest-kv-sel"><option value="0"${p.type===0?' selected':''}>单行文本</option><option value="1"${p.type===1?' selected':''}>多行文本</option><option value="2"${p.type===2?' selected':''}>文件</option></select></td>
              <td><input class="rest-kv-in mp-name" value="${esc(p.name || '')}" placeholder="name"></td>
              <td>${p.type === 2
                ? `<div class="qfile"><input type="file" class="mp-file"><button class="btn sm qfile-btn mp-fpick" type="button">选择文件</button><span class="qfile-name${(p.fileName || p.payload) ? ' has-file' : ''}">${esc(p.fileName || p.payload || '未选文件')}</span>${p.contentBase64 ? `<button class="btn sm mp-fclr" type="button">清除</button>` : ''}</div>`
                : (p.type === 1
                  ? `<textarea class="rest-kv-ta mp-val" placeholder="多行文本值">${esc(p.payload || '')}</textarea>`
                  : `<input class="rest-kv-in mp-val" value="${esc(p.payload || '')}" placeholder="value">`)}</td>
              <td><button class="btn sm mp-hdr-btn" type="button" data-mphdr="${i}">头部${hCnt ? `(${hCnt})` : ''}</button></td>
              <td><button class="rest-kv-del" data-mpdel="${i}" type="button" data-tip="删除此分片">×</button></td>
            </tr>${expanded ? `<tr class="rest-mp-hdr-row"><td colspan="6"><div id="mpHdrHost_${i}"></div></td></tr>` : ''}`;
          }).join('')}
        </tbody>
      </table>`;

    q('restMpMode').onclick = () => { restState.kvTextMode[mpKey] = true; renderReqBodyPane(body, tab); };
    q('restMpAddText').onclick = () => { b.multiparts.push({ type: 0, name: '', payload: '', headers: [], disabled: false }); markDirty(tab); renderReqBodyPane(body, tab); };
    q('restMpAddFile').onclick = () => { b.multiparts.push({ type: 2, name: 'file', payload: '', fileName: '', headers: [], disabled: false }); markDirty(tab); renderReqBodyPane(body, tab); };

    box.querySelectorAll('tr[data-mp]').forEach(tr => {
      const i = Number(tr.dataset.mp);
      const part = b.multiparts[i];
      const en = tr.querySelector('.mp-en');
      const tp = tr.querySelector('.mp-type');
      const nm = tr.querySelector('.mp-name');
      const vl = tr.querySelector('.mp-val');
      const fl = tr.querySelector('.mp-file');
      const fclr = tr.querySelector('.mp-fclr');
      const fpick = tr.querySelector('.mp-fpick');
      const hb = tr.querySelector('[data-mphdr]');
      const dl = tr.querySelector('[data-mpdel]');

      if(en) en.onchange = () => { part.disabled = !en.checked; tr.classList.toggle('disabled', !en.checked); markDirty(tab); };
      if(tp) tp.onchange = () => { part.type = Number(tp.value); markDirty(tab); renderReqBodyPane(body, tab); };
      if(nm) nm.oninput = () => { part.name = nm.value; markDirty(tab); };
      if(vl) vl.oninput = () => { part.payload = vl.value; markDirty(tab); };
      if(fpick && fl) fpick.onclick = () => fl.click();
      if(fclr) fclr.onclick = () => { part.fileName = ''; part.contentBase64 = ''; part.payload = ''; markDirty(tab); renderReqBodyPane(body, tab); };
      if(fl) fl.onchange = () => {
        const f = fl.files && fl.files[0];
        if(!f) return;
        const rd = new FileReader();
        rd.onload = () => {
          part.fileName = f.name;
          part.contentBase64 = String(rd.result || '').split(',')[1] || '';
          markDirty(tab);
          renderReqBodyPane(body, tab);
        };
        rd.readAsDataURL(f);
      };
      if(hb) hb.onclick = () => {
        const k = mpKey + ':' + i;
        restState.mpExpanded[k] = !restState.mpExpanded[k];
        renderReqBodyPane(body, tab);
      };
      if(dl) dl.onclick = () => { b.multiparts.splice(i, 1); markDirty(tab); renderReqBodyPane(body, tab); };

      const hdrHost = q('mpHdrHost_' + i);
      if(hdrHost){
        part.headers = part.headers || [];
        renderKVEditor(hdrHost, part.headers, {
          modeKey: mpKey + ':h:' + i,
          keyDatalist: 'restCommonHeadersList',
          onChange: () => markDirty(tab),
          onReplace: (arr) => { part.headers = arr; markDirty(tab); },
        });
      }
    });
    enhanceSelects(box);
    return;
  }
  if(b.mode === 'binary'){
    const approxBytes = b.contentBase64 ? Math.floor(b.contentBase64.length * 0.75) : 0;
    box.innerHTML = `<div class="rest-form">
      <div class="rest-form-row"><span class="rest-form-lbl">选择上传文件</span>
        <div class="rest-form-ctrl">
          <div class="qfile">
            <input type="file" id="restBinFile">
            <button class="btn sm qfile-btn" id="restBinPick" type="button">选择文件</button>
            <span class="qfile-name${(b.fileName || b.path) ? ' has-file' : ''}">${esc(b.fileName || b.path || '未选择文件')}${approxBytes ? ` (${fmtBytes(approxBytes)})` : ''}</span>
            ${(b.contentBase64 || b.fileName) ? `<button class="btn sm" id="restBinClr" type="button">清除</button>` : ''}
          </div>
        </div>
      </div>
      <div class="rest-form-row"><span class="rest-form-lbl">或本地路径</span>
        <div class="rest-form-ctrl"><input class="finput u-flex1" id="restBinPath" value="${esc(b.path || '')}" placeholder="C:\\path\\to\\file.bin"></div>
      </div>
    </div>`;
    if(q('restBinPick') && q('restBinFile')) q('restBinPick').onclick = () => q('restBinFile').click();
    q('restBinFile').onchange = (e) => {
      const f = e.target.files && e.target.files[0];
      if(!f) return;
      const rd = new FileReader();
      rd.onload = () => {
        b.fileName = f.name;
        b.contentBase64 = String(rd.result || '').split(',')[1] || '';
        markDirty(tab);
        renderReqBodyPane(body, tab);
      };
      rd.readAsDataURL(f);
    };
    if(q('restBinClr')) q('restBinClr').onclick = () => { b.fileName = ''; b.contentBase64 = ''; markDirty(tab); renderReqBodyPane(body, tab); };
    q('restBinPath').oninput = () => { b.path = q('restBinPath').value; markDirty(tab); };
    return;
  }

  // text / json / xml / raw
  box.innerHTML = `<div class="rest-cm-wrap">
    <div class="edx-head">
      <span class="rest-form-hint">${window.QPLAT && QPLAT.formatShortcutText ? QPLAT.formatShortcutText('支持 Ctrl+F 查找替换') : '支持 Ctrl+F 查找替换'}${b.mode === 'json' ? ' · 支持 // 与 /* */ 注释（发送时自动剥离）' : ''}</span>
      ${b.mode === 'json' ? `<button class="btn sm" id="restJsonFmt" type="button">格式化</button><button class="btn sm" id="restJsonMin" type="button">压缩</button>` : ''}
      <span class="edx-acts u-mla" id="restBodyEdxActs"></span>
    </div>
    <textarea class="rest-text-ta" id="restBodyTa" spellcheck="false">${esc(b.text || '')}</textarea>
  </div>`;
  const ta = q('restBodyTa');
  ta.oninput = () => { b.text = ta.value; markDirty(tab); };
  if(b.mode === 'json'){
    const hasComments = (s) => /(^|\s)\/\/|\/\*/.test(s);
    const applyJson = (pretty) => {
      const raw = ta.value || '';
      if(hasComments(raw)){ toast('包含注释的 JSON 暂不支持格式化或压缩'); return; }
      try{
        const obj = JSON.parse(raw);
        b.text = pretty ? JSON.stringify(obj, null, 2) : JSON.stringify(obj);
        markDirty(tab);
        renderReqBodyPane(body, tab);
      }catch(_){ toast('JSON 语法无效，无法格式化'); }
    };
    q('restJsonFmt').onclick = () => applyJson(true);
    q('restJsonMin').onclick = () => applyJson(false);
  }
  if(app().EDX){
    app().EDX.attach(ta, {
      acts: '#restBodyEdxActs',
      gutter: true,
      wrap: true,
      type: () => (b.mode === 'json' || b.mode === 'xml') ? b.mode : 'text',
    });
  }
}

function renderReqAuthPane(body, tab, targetApi){
  const api = targetApi || tab.api;
  const auth = api.auth = api.auth || { mode: 'none' };
  const modes = [
    ['inherit','继承集合'], ['none','无授权'], ['basic','Basic Auth'],
    ['bearer','Bearer Token'], ['apikey','API Key'], ['digest','Digest Auth']
  ];
  body.innerHTML = `<div class="rest-form">
    <div class="rest-form-row"><span class="rest-form-lbl">授权方式</span>
      <div class="rest-form-ctrl">
        <select data-qsel class="finput" id="restAuthMode">${modes.map(([v,l]) => `<option value="${v}"${auth.mode===v?' selected':''}>${l}</option>`).join('')}</select>
      </div>
    </div>
    <div id="restAuthFields"></div>
  </div>`;
  q('restAuthMode').onchange = () => { auth.mode = q('restAuthMode').value; markDirty(tab); renderReqAuthPane(body, tab, targetApi); };
  const fbox = q('restAuthFields');
  if(auth.mode === 'inherit'){
    fbox.innerHTML = `<div class="rest-form-hint">将从所属集合或父文件夹继承授权配置（未入集合时等效无授权）。</div>`;
  } else if(auth.mode === 'basic'){
    auth.basic = auth.basic || { key: '', value: '' };
    fbox.innerHTML = `
      <div class="rest-form-row"><span class="rest-form-lbl">Username</span><input class="finput rest-form-ctrl" id="authBk" value="${esc(auth.basic.key || '')}"></div>
      <div class="rest-form-row"><span class="rest-form-lbl">Password</span><input class="finput rest-form-ctrl" id="authBv" value="${esc(auth.basic.value || '')}"></div>`;
    q('authBk').oninput = () => { auth.basic.key = q('authBk').value; markDirty(tab); };
    q('authBv').oninput = () => { auth.basic.value = q('authBv').value; markDirty(tab); };
    attachVarAutocomplete(q('authBk'), ()=>{ auth.basic.key = q('authBk').value; markDirty(tab); });
    attachVarAutocomplete(q('authBv'), ()=>{ auth.basic.value = q('authBv').value; markDirty(tab); });
  } else if(auth.mode === 'bearer'){
    auth.bearer = auth.bearer || { token: '' };
    fbox.innerHTML = `<div class="rest-form-row"><span class="rest-form-lbl">Token</span><input class="finput rest-form-ctrl" id="authTok" value="${esc(auth.bearer.token || '')}" placeholder="支持 <<token>> 变量"></div>`;
    q('authTok').oninput = () => { auth.bearer.token = q('authTok').value; markDirty(tab); };
    attachVarAutocomplete(q('authTok'), ()=>{ auth.bearer.token = q('authTok').value; markDirty(tab); });
  } else if(auth.mode === 'apikey'){
    auth.apikey = auth.apikey || { key: '', value: '', type: 0 };
    fbox.innerHTML = `
      <div class="rest-form-row"><span class="rest-form-lbl">Key</span><input class="finput rest-form-ctrl" id="authAk" value="${esc(auth.apikey.key || '')}"></div>
      <div class="rest-form-row"><span class="rest-form-lbl">Value</span><input class="finput rest-form-ctrl" id="authAv" value="${esc(auth.apikey.value || '')}"></div>
      <div class="rest-form-row"><span class="rest-form-lbl">添加到</span>
        <select data-qsel class="finput rest-form-ctrl" id="authAt"><option value="0"${auth.apikey.type===0?' selected':''}>Header</option><option value="1"${auth.apikey.type===1?' selected':''}>Query 参数</option></select>
      </div>`;
    q('authAk').oninput = () => { auth.apikey.key = q('authAk').value; markDirty(tab); };
    q('authAv').oninput = () => { auth.apikey.value = q('authAv').value; markDirty(tab); };
    q('authAt').onchange = () => { auth.apikey.type = Number(q('authAt').value); markDirty(tab); };
    attachVarAutocomplete(q('authAv'), ()=>{ auth.apikey.value = q('authAv').value; markDirty(tab); });
  } else if(auth.mode === 'digest'){
    auth.digest = auth.digest || { username: '', password: '', resend: true };
    const d = auth.digest;
    fbox.innerHTML = `
      <div class="rest-form-row"><span class="rest-form-lbl">Username</span><input class="finput rest-form-ctrl" id="authDu" value="${esc(d.username || '')}"></div>
      <div class="rest-form-row"><span class="rest-form-lbl">Password</span><input class="finput rest-form-ctrl" id="authDp" value="${esc(d.password || '')}"></div>
      <div class="rest-form-row"><span class="rest-form-lbl">Algorithm</span>
        <select data-qsel class="finput rest-form-ctrl" id="authDa">
          ${['','md5','md5-sess','sha256','sha256-sess','sha512','sha512-sess','sha512-256','sha512-256-sess'].map(a => `<option value="${a}"${(d.algorithm||'')===a?' selected':''}>${a || '自动（按服务端质询）'}</option>`).join('')}
        </select>
      </div>
      <div class="rest-form-row"><span class="rest-form-lbl">自动质询重发</span><label class="rest-form-ctrl"><input type="checkbox" id="authDr"${d.resend !== false ? ' checked' : ''}><span>收到 401 Digest 质询后自动计算并重发</span></label></div>`;
    q('authDu').oninput = () => { d.username = q('authDu').value; markDirty(tab); };
    q('authDp').oninput = () => { d.password = q('authDp').value; markDirty(tab); };
    q('authDa').onchange = () => { d.algorithm = q('authDa').value; markDirty(tab); };
    q('authDr').onchange = () => { d.resend = q('authDr').checked; markDirty(tab); };
  }
  enhanceSelects(body);
}

function renderReqScriptPane(body, tab){
  const api = tab.api;
  const sc = api.script = api.script || { isEnabled: false, code: '', extracts: [] };
  sc.extracts = sc.extracts || [];

  body.innerHTML = `
    <div class="rest-kv-bar">
      <strong>后置变量提取</strong>
      <button class="btn sm" id="restExtAdd" type="button">+ 添加提取规则</button>
      <span class="rest-form-hint u-mla">自动从响应提取值写入当前激活环境变量</span>
    </div>
    <table class="rest-kv-table">
      <thead><tr><th class="rest-col-chk"></th><th class="rest-col-src">来源</th><th>表达式 / 字段名</th><th class="rest-col-var">写入变量名</th><th class="rest-col-del"></th></tr></thead>
      <tbody id="restExtBody">
        ${sc.extracts.map((ex, i) => `<tr class="${ex.enabled ? '' : 'disabled'}" data-ex="${i}">
          <td><input type="checkbox" class="ex-en"${ex.enabled ? ' checked' : ''}></td>
          <td><select data-qsel class="finput ex-src rest-kv-sel">
            <option value="jsonpath"${ex.source==='jsonpath'?' selected':''}>JSONPath</option>
            <option value="header"${ex.source==='header'?' selected':''}>响应头</option>
            <option value="cookie"${ex.source==='cookie'?' selected':''}>Set-Cookie</option>
            <option value="regex"${ex.source==='regex'?' selected':''}>正则</option>
          </select></td>
          <td><input class="rest-kv-in ex-expr" value="${esc(ex.expr || '')}" placeholder="如 $.data.token"></td>
          <td><input class="rest-kv-in ex-var" value="${esc(ex.varName || '')}" placeholder="如 token"></td>
          <td><button class="rest-kv-del" data-exdel="${i}" type="button" data-tip="删除此规则">×</button></td>
        </tr>`).join('')}
      </tbody>
    </table>
    <div class="rest-kv-bar u-mt4">
      <label><input type="checkbox" id="restScEn"${sc.isEnabled ? ' checked' : ''}><strong>启用 Python 前置/后置脚本</strong></label>
      <button class="btn sm" id="restScTpl" type="button">插入模板</button>
      <span class="edx-acts u-mla" id="restScEdxActs"></span>
    </div>
    <textarea class="rest-text-ta" id="restScTa" spellcheck="false" placeholder="def onRequest(context, request):&#10;  return request&#10;&#10;def onResponse(context, response):&#10;  return response">${esc(sc.code || '')}</textarea>`;

  q('restExtAdd').onclick = () => { sc.extracts.push({ enabled: true, source: 'jsonpath', expr: '$.data.token', varName: 'token', targetEnv: '' }); markDirty(tab); renderReqScriptPane(body, tab); };
  body.querySelectorAll('tr[data-ex]').forEach(tr => {
    const i = Number(tr.dataset.ex);
    const en = tr.querySelector('.ex-en');
    const src = tr.querySelector('.ex-src');
    const expr = tr.querySelector('.ex-expr');
    const vname = tr.querySelector('.ex-var');
    const del = tr.querySelector('[data-exdel]');
    en.onchange = () => { sc.extracts[i].enabled = en.checked; tr.classList.toggle('disabled', !en.checked); markDirty(tab); };
    src.onchange = () => { sc.extracts[i].source = src.value; markDirty(tab); };
    expr.oninput = () => { sc.extracts[i].expr = expr.value; markDirty(tab); };
    vname.oninput = () => { sc.extracts[i].varName = vname.value; markDirty(tab); };
    del.onclick = () => { sc.extracts.splice(i, 1); markDirty(tab); renderReqScriptPane(body, tab); };
  });
  q('restScEn').onchange = () => { sc.isEnabled = q('restScEn').checked; markDirty(tab); };
  q('restScTpl').onclick = () => {
    const tpl = `def onRequest(context, request):\n  # request.headers['X-Ts'] = context.env.get('$timestamp', '')\n  return request\n\ndef onResponse(context, response):\n  # context.env['last_code'] = response.code\n  return response\n`;
    sc.code = tpl;
    sc.isEnabled = true;
    markDirty(tab);
    renderReqScriptPane(body, tab);
  };
  const ta = q('restScTa');
  ta.oninput = () => { sc.code = ta.value; markDirty(tab); };
  if(app().EDX){
    app().EDX.attach(ta, { acts: '#restScEdxActs', gutter: true, wrap: true, type: () => 'python' });
  }
  enhanceSelects(body);
}

function renderReqSettingsPane(body, tab){
  const api = tab.api;
  const s = api.settings = Object.assign(defaultSettings(), api.settings || {});
  if(s.urlAutocomplete == null) s.urlAutocomplete = true;
  body.innerHTML = `<div class="rest-form">
    <div class="rest-form-row"><span class="rest-form-lbl">HTTP 协议</span>
      <select data-qsel class="finput rest-form-ctrl" id="rsProto">
        <option value="auto"${s.protocol==='auto'?' selected':''}>Auto（自动协商 H2 / H1.1）</option>
        <option value="http1"${s.protocol==='http1'?' selected':''}>HTTP/1.1</option>
        <option value="http2"${s.protocol==='http2'?' selected':''}>HTTP/2</option>
      </select>
    </div>
    <div class="rest-form-row"><span class="rest-form-lbl">代理模式</span>
      <select data-qsel class="finput rest-form-ctrl" id="rsProxyType">
        <option value="system"${s.proxy.type==='system'?' selected':''}>跟随系统 / 二级代理</option>
        <option value="debug"${s.proxy.type==='debug'?' selected':''}>跟随调试（联动抓包与拦截器）</option>
        <option value="none"${s.proxy.type==='none'?' selected':''}>不使用代理（直连）</option>
        <option value="custom"${s.proxy.type==='custom'?' selected':''}>自定义代理</option>
      </select>
    </div>
    ${s.proxy.type === 'custom' ? `<div class="rest-form-row"><span class="rest-form-lbl">代理地址</span><input class="finput rest-form-ctrl" id="rsProxyVal" value="${esc(s.proxy.value || '')}" placeholder="http://127.0.0.1:8888"></div>` : ''}
    <div class="rest-form-row"><span class="rest-form-lbl">最大重定向次数</span><input class="finput rest-form-ctrl" id="rsMaxRedir" type="number" min="0" max="50" value="${s.maxRedirect}"></div>
    <div class="rest-form-row"><span class="rest-form-lbl">超时时间 (ms)</span><input class="finput rest-form-ctrl" id="rsTimeout" type="number" min="1000" value="${s.timeoutMs}"></div>
    <div class="rest-form-row"><span class="rest-form-lbl">SSL 证书校验</span><label class="rest-form-ctrl"><input type="checkbox" id="rsSsl"${s.sslVerify ? ' checked' : ''}><span>严格校验证书（默认关闭以兼容自签名）</span></label></div>
    <div class="rest-form-row"><span class="rest-form-lbl">自动 Cookie</span><label class="rest-form-ctrl"><input type="checkbox" id="rsCookie"${s.autoCookie ? ' checked' : ''}><span>自动保存 Set-Cookie 并携带 Cookie Jar</span></label></div>
    <div class="rest-form-row"><span class="rest-form-lbl">自动保存历史</span><label class="rest-form-ctrl"><input type="checkbox" id="rsAutoSave"${s.autoSave ? ' checked' : ''}><span>发包结果写入接口历史</span></label></div>
    <div class="rest-form-row"><span class="rest-form-lbl">Request ID</span><label class="rest-form-ctrl"><input type="checkbox" id="rsAutoId"${s.autoId ? ' checked' : ''}><span>自动注入 Qing-Id 追踪头</span></label></div>
    <div class="rest-form-row"><span class="rest-form-lbl">空值参数省等号</span><label class="rest-form-ctrl"><input type="checkbox" id="rsOmitEq"${s.omitEqualSign ? ' checked' : ''}><span>空值 Query 参数省略 =</span></label></div>
    <div class="rest-form-row"><span class="rest-form-lbl">URL 输入提示</span><label class="rest-form-ctrl"><input type="checkbox" id="rsUrlAc"${s.urlAutocomplete !== false ? ' checked' : ''}><span>URL 输入框下拉显示剪贴板、历史与集合 URL</span></label></div>
    <div class="rest-form-row u-mt6">
      <button class="btn sm" id="rsReset" type="button">恢复默认</button>
      <button class="btn sm pri" id="rsAsGlobal" type="button">设为全局</button>
    </div>
  </div>`;

  q('rsProto').onchange = () => { s.protocol = q('rsProto').value; markDirty(tab); renderApiTab(q('restStage'), tab); };
  q('rsProxyType').onchange = () => { s.proxy.type = q('rsProxyType').value; markDirty(tab); renderApiTab(q('restStage'), tab); };
  if(q('rsProxyVal')) q('rsProxyVal').oninput = () => { s.proxy.value = q('rsProxyVal').value; markDirty(tab); };
  q('rsMaxRedir').onchange = () => { s.maxRedirect = Number(q('rsMaxRedir').value) || 0; markDirty(tab); };
  q('rsTimeout').onchange = () => { s.timeoutMs = Number(q('rsTimeout').value) || 60000; markDirty(tab); };
  q('rsSsl').onchange = () => { s.sslVerify = q('rsSsl').checked; markDirty(tab); };
  q('rsCookie').onchange = () => { s.autoCookie = q('rsCookie').checked; markDirty(tab); };
  q('rsAutoSave').onchange = () => { s.autoSave = q('rsAutoSave').checked; markDirty(tab); };
  q('rsAutoId').onchange = () => { s.autoId = q('rsAutoId').checked; markDirty(tab); };
  q('rsOmitEq').onchange = () => { s.omitEqualSign = q('rsOmitEq').checked; markDirty(tab); renderApiTab(q('restStage'), tab); };
  q('rsUrlAc').onchange = () => { s.urlAutocomplete = q('rsUrlAc').checked; markDirty(tab); };
  q('rsReset').onclick = () => { api.settings = defaultSettings(); markDirty(tab); renderApiTab(q('restStage'), tab); };
  q('rsAsGlobal').onclick = async () => {
    restState.defaults = cloneObj(s);
    scheduleSaveWorkspace();
    const applyAll = await confirmAction('应用到全部会话', '是否将此全局设置同步应用到已打开的全部 API 标签页？');
    if(applyAll){
      restState.tabs.forEach(t => {
        if(t.kind === 'api' && t.api){
          t.api.settings = cloneObj(s);
        }
      });
      renderApiTab(q('restStage'), tab);
      toast('已设为全局默认并应用到所有已打开会话');
    } else {
      syncReqTabBadges(tab);
      toast('已设为新请求的默认设置');
    }
  };
  enhanceSelects(body);
}

Object.assign(_QR, {
  renderApiTab, sendApiTab, cancelApiTab, sendAllTabs, cancelAllTabs,
  findCollectionNode, textToKv, toggleTextAreaComments, renderKVEditor,
  renderReqSubPane, renderReqAuthPane
});
})();
