// ==================== （A17）：WebSocket 挂起 / 改写 / 主动发送 ====================
// 与 WebSocketMessageInjected（用户注入消息）。这里是它们的界面形态。

// wsApplyState 把后端下发的挂起项与会话压缩状态收进面板状态；有变化就重画列表。
function wsApplyState(data){
  if(!wsPanel) return;
  const holds = data.holds || [];
  const prev = wsPanel.holds || [];
  const changed = holds.length !== prev.length ||
    holds.some((h, k) => !prev[k] || prev[k].id !== h.id || prev[k].seq !== h.seq);
  wsPanel.holds = holds;
  wsPanel.state = data.state || wsPanel.state;
  wsSyncHoldBtn();
  if(changed) wsRenderList();
}

// wsSyncHoldBtn 「挂起」按钮的开关态直接反映后端配置（而不是本地点击态），
// 否则超时/别的窗口改过之后按钮会显示成错的。
function wsSyncHoldBtn(){
  const b = document.getElementById('wsHold');
  if(!b || !wsPanel) return;
  const h = wsPanel.state && wsPanel.state.hold;
  b.classList.toggle('on', !!(h && h.on));
}

// wsSyncPanels 把编辑器/挂起配置两个面板按开关状态画进宿主节点，并绑定其控件。
// 为什么不整页重渲染：重渲染会丢掉正在输入的正文，也让轮询期间白白重建 DOM。
function wsSyncPanels(){
  const host = document.getElementById('wsPanels');
  if(!host || !wsPanel) return;
  let html = '';
  if(wsPanel.editorOpen) html += wsEditorHTML();
  if(wsPanel.holdOpen) html += wsHoldHTML();
  host.innerHTML = html;
  qsEnhance(host);            // 统一下拉：WS 编辑器里的方向/类型下拉
  wsBindPanelControls();
  if(typeof EDX === 'object') EDX.autoWs();
  const wsTa = document.getElementById('wsEText');
  if(wsTa && wsTa.dataset.cm !== '1') codeHLFor(wsTa, () => pickLang('', wsTa.value, ''));
}

function wsEditorHTML(){
  const dir = wsPanel.editDir === 'down' ? 'down' : 'up';
  const kind = wsPanel.editKind === 'binary' ? 'binary' : 'text';
  const isModify = wsPanel.editMode === 'modify';
  const title = isModify
    ? QI18N.t('dw.modify_title', { n: wsPanel.editSeq + 1 })
    : (wsPanel.editSeq >= 0 ? QI18N.t('dw.edit_title', { n: wsPanel.editSeq + 1 }) : QI18N.t('dw.new_msg_title'));
  return `<div class="ws-editor" id="wsEditor">
    <div class="ws-ed-head">
      <span class="ws-ed-title" id="wsEdTitle">${title}</span>
      <span class="spacer"></span>
      <span class="edx-acts" id="wsEdActs"></span>
      <select data-qsel id="wsEDir" data-tip="${esc(QI18N.t('dw.send_dir_tip'))}"${isModify ? ' disabled' : ''}><option value="up"${dir === 'up' ? ' selected' : ''}>${esc(QI18N.t('dw.c2s'))}</option><option value="down"${dir === 'down' ? ' selected' : ''}>${esc(QI18N.t('dw.s2c'))}</option></select>
      <select data-qsel id="wsEKind" data-tip="${esc(QI18N.t('dw.msg_type_tip'))}"><option value="text"${kind === 'text' ? ' selected' : ''}>${esc(QI18N.t('fl.mime_text'))}</option><option value="binary"${kind === 'binary' ? ' selected' : ''}>${esc(QI18N.t('dw.bin_b64'))}</option></select>
      <button type="button" class="btn sm" id="wsECancel" data-tip="${esc(QI18N.t('dw.close_editor'))}">${esc(QI18N.t('common.cancel'))}</button>
      <button type="button" class="btn sm primary" id="wsESend" data-tip="${esc(isModify ? QI18N.t('dw.send_modified_tip') : QI18N.t('dw.send_now_tip'))}">${esc(isModify ? QI18N.t('dw.modify_forward') : QI18N.t('fa.send'))}</button>
    </div>
    <textarea id="wsEText" spellcheck="false" placeholder="${esc(kind === 'binary' ? QI18N.t('dw.msg_b64_ph') : QI18N.t('dw.msg_ph'))}">${esc(wsPanel.editText || '')}</textarea>
  </div>`;
}

function wsHoldHTML(){
  const h = (wsPanel.state && wsPanel.state.hold) || {};
  const to = Math.max(1, Math.round((h.timeoutMs || 30000) / 1000));
  return `<div class="ws-holdbar" id="wsHoldBar">
    <label><input type="checkbox" id="wsHOn"${h.on ? ' checked' : ''}> ${esc(QI18N.t('dw.hold_msg'))}</label>
    <label><input type="checkbox" id="wsHUp"${h.up ? ' checked' : ''}> ${esc(QI18N.t('dw.c2s'))}</label>
    <label><input type="checkbox" id="wsHDown"${h.down ? ' checked' : ''}> ${esc(QI18N.t('dw.s2c'))}</label>
    <input id="wsHPat" class="finput grow" placeholder="${esc(QI18N.t('dw.hold_pat_ph'))}" value="${esc(h.pattern || '')}">
    <label>${esc(QI18N.t('dw.timeout_prefix'))}<input class="finput ws-hto-in" type="number" id="wsHTo" min="1" max="600" value="${to}">${esc(QI18N.t('dw.timeout_suffix'))}</label>
    <button type="button" class="btn sm" id="wsHCancel" data-tip="${esc(QI18N.t('dw.close_hold_cfg'))}">${esc(QI18N.t('common.cancel'))}</button>
    <button type="button" class="btn sm primary" id="wsHSave" data-tip="${esc(QI18N.t('dw.save_hold_cfg'))}">${esc(QI18N.t('common.save'))}</button>
  </div>`;
}

function wsBindPanelControls(){
  const $id = (x) => document.getElementById(x);
  const ta = $id('wsEText');
  if(ta){
    ta.addEventListener('input', () => { wsPanel.editText = ta.value; });
  }
  const dir = $id('wsEDir');
  if(dir) dir.addEventListener('change', () => { wsPanel.editDir = dir.value; });
  const kind = $id('wsEKind');
  if(kind) kind.addEventListener('change', () => {
    wsPanel.editKind = kind.value;
    if(ta) ta.placeholder = (kind.value === 'binary') ? QI18N.t('dw.msg_b64_ph') : QI18N.t('dw.msg_ph');
  });
  const snd = $id('wsESend');
  if(snd) snd.addEventListener('click', wsSendNow);
  const c1 = $id('wsECancel');
  if(c1) c1.addEventListener('click', () => { wsPanel.editorOpen = false; wsSyncPanels(); });
  const sv = $id('wsHSave');
  if(sv) sv.addEventListener('click', wsSaveHold);
  const c2 = $id('wsHCancel');
  if(c2) c2.addEventListener('click', () => { wsPanel.holdOpen = false; wsSyncPanels(); });
}

// wsOpenEditor 打开编辑器。mode='send' 发新消息（含基于某条编辑），'modify' 是改写放行挂起项。
function wsOpenEditor(seq, dir, kind, text, mode, holdId){
  if(!wsPanel) return;
  wsPanel.editorOpen = true;
  wsPanel.editMode = (mode === 'modify') ? 'modify' : 'send';
  wsPanel.editHoldId = holdId || 0;
  wsPanel.editSeq = (typeof seq === 'number') ? seq : -1;
  wsPanel.editDir = (dir === 'down') ? 'down' : 'up';
  wsPanel.editKind = (kind === 'binary') ? 'binary' : 'text';
  wsPanel.editText = text || '';
  wsSyncPanels();
  const ta = document.getElementById('wsEText');
  if(ta) ta.focus();
}

// wsReloadAll 丢掉本地缓存、按完整列表重取一次。
// 为什么必须有：挂起动作（放行 / 改写放行 / 丢弃）改的是**已经取回来的那条消息**的
// 状态（Dropped / 正文 / Opcode），而 wsFetch 走的是 `?after=N` 增量通道 —— 增量通道
// 永远不会把旧消息的字段变化带回来，于是界面会一直显示改动前的状态（实测：丢弃后
// 列表里看不到「已丢弃」角标、被改写的正文还是原文）。
function wsReloadAll(){
  if(!wsPanel || wsPanel.reloading) return;
  wsPanel.reloading = true;
  fetch(flowApiBase(wsPanel.id, wsPanel.source) + '/ws')
    .then(r => r.ok ? r.json() : Promise.reject(r.status))
    .then(d => {
      if(!wsPanel) return;
      wsPanel.msgs = d.messages || [];
      wsPanel.count = (typeof d.total === 'number') ? d.total : wsPanel.msgs.length;
      wsPanel.dropped = (typeof d.dropped === 'number') ? d.dropped : 0;
      wsPanel.open = !!d.open;
      wsPanel.loaded = true;
      wsPanel.loadErr = '';
      wsApplyState(d);
      wsUpdateStat();
      wsSyncActionButtons();
      wsRenderList();
      wsPanel.reloading = false;
    })
    .catch(() => { if(wsPanel) wsPanel.reloading = false; });
}

// wsPost 所有 ws 写操作走这一条：csrfGuard 要求 Content-Type: application/json，
// 少写这一行内核会直接 415，而且报错信息不会指出是这里的问题。
function wsPost(suffix, body, onOk){
  if(!wsPanel) return;
  if(isBatchTab()){ toast(QI18N.t('dw.hist_ws_ro')); return; }
  fetch(flowApiBase(wsPanel.id, wsPanel.source) + '/ws' + suffix, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body || {}),
  })
    .then(r => r.json().then(d => ({ ok: r.ok, d: d })).catch(() => ({ ok: r.ok, d: {} })))
    .then(res => {
      if(!res.ok){ toast((res.d && res.d.error) || QI18N.t('cap.op_failed')); return; }
      if(onOk) onOk(res.d || {});
      wsFetch();
      // /act（放行 / 改写 / 丢弃）会改动**已取回**那条消息的字段，增量通道带不回来
      if(suffix === '/act') wsReloadAll();
    })
    .catch(() => toast(QI18N.t('dw.op_fail_offline')));
}

function wsSendNow(){
  if(!wsPanel) return;
  const $id = (x) => document.getElementById(x);
  const ta = $id('wsEText');
  const raw = ta ? ta.value : (wsPanel.editText || '');
  const dirEl = $id('wsEDir'), kindEl = $id('wsEKind');
  const dir = (dirEl && dirEl.value) || wsPanel.editDir;
  const kind = (kindEl && kindEl.value) || wsPanel.editKind;
  const body = {};
  if(kind === 'binary') body.b64 = raw.replace(/\s+/g, '');
  else body.text = raw;

  if(wsPanel.editMode === 'modify'){
    body.id = wsPanel.editHoldId;
    body.action = 'modify';
    body.opcode = (kind === 'binary') ? 2 : 1;
    wsPost('/act', body, (d) => {
      wsPanel.editorOpen = false;
      wsSyncPanels();
      toast(d.gone ? QI18N.t('dw.hold_expired') : QI18N.t('dw.forwarded_modified'));
    });
    return;
  }
  body.dir = dir;
  body.kind = kind;
  wsPost('/send', body, (d) => {
    // 发送成功即收掉编辑器，把刚发出去的那条露出来（与「改写放行」一致）
    wsPanel.editorOpen = false;
    wsSyncPanels();
    toast(QI18N.t('dw.sent_seq', { n: (d.seq === undefined ? 0 : d.seq) + 1 }));
  });
}

function wsSaveHold(){
  const $id = (x) => document.getElementById(x);
  const on = $id('wsHOn'), up = $id('wsHUp'), down = $id('wsHDown'), pat = $id('wsHPat'), to = $id('wsHTo');
  wsPost('/hold', {
    on: !!(on && on.checked),
    up: !!(up && up.checked),
    down: !!(down && down.checked),
    pattern: pat ? pat.value : '',
    timeoutMs: Math.max(1, parseInt(to && to.value, 10) || 30) * 1000,
  }, (state) => {
    wsPanel.state = wsPanel.state || {};
    wsPanel.state.hold = state;
    wsPanel.holdOpen = false;
    wsSyncPanels();
    wsSyncHoldBtn();
    toast(state.on ? QI18N.t('dw.hold_on') : QI18N.t('dw.hold_off'));
  });
}

// wsHoldAct 对挂起项下动作。gone=true 表示它已经超时自动放行了 —— 必须如实提示，
// 否则用户会以为"我放行的就是我改的那条"。
function wsHoldAct(id, action){
  const h = (wsPanel.holds || []).find(x => x.id === id);
  if(action === 'modify'){
    // 去截断：挂起视图里的 text/rawB64 只是预览，改写前先拉全文
    const _m = h ? (wsPanel.msgs || []).find(x => x.seq === h.seq) : null;
    const isBin = !!(h && h.kind === 'binary');
    if(_m && _m.fileLen > 0){
      wsFullEditPayload(_m).then(t => wsOpenEditor(h.seq, h.dir, isBin ? 'binary' : 'text', t, 'modify', id));
      return;
    }
    const initText = isBin
      ? ((h && h.rawB64) || (_m && wsMsgBase64(_m)) || '')
      : (h ? h.text : '');
    wsOpenEditor(h ? h.seq : -1, h ? h.dir : 'up', isBin ? 'binary' : 'text', initText, 'modify', id);
    return;
  }
  wsPost('/act', { id: id, action: action }, (d) => {
    toast(d.gone ? QI18N.t('dw.hold_action_expired') : (action === 'drop' ? QI18N.t('dw.dropped_msg') : QI18N.t('dw.forwarded_msg')));
  });
}

// bindWSAddedEvents 新增控件的绑定（ws 面板每次重渲染后调用）。
function bindWSAddedEvents(){
  const view = document.getElementById('wsView');
  if(!view || !wsPanel) return;
  const send = document.getElementById('wsSend');
  if(send) send.addEventListener('click', () => {
    wsOpenEditor(-1, 'up', 'text', '', 'send', 0);
  });
  const hold = document.getElementById('wsHold');
  if(hold) hold.addEventListener('click', () => {
    wsPanel.holdOpen = !wsPanel.holdOpen;
    wsSyncPanels();
  });
  const list = document.getElementById('wsList');
  if(list && !list.dataset.wsAddedBound){
    list.dataset.wsAddedBound = '1';
    const findMsgByItem = (item) => {
      if(!item || !wsPanel) return null;
      const seq = parseInt(item.dataset.seq, 10);
      if(!Number.isNaN(seq)){
        const hit = wsPanel.msgs.find(x => x.seq === seq);
        if(hit) return hit;
      }
      return wsVisibleMsgs()[parseInt(item.dataset.wsidx, 10)] || null;
    };
    // 行内动作按钮：放行 / 改写放行 / 丢弃 / 编辑并发送 / 二进制视图切换 / 复制 / JSON 格式化 / 气泡展开
    list.addEventListener('click', (e) => {
      const copyBtn = e.target.closest('[data-wscopy]');
      if(copyBtn){
        e.stopPropagation();
        const m = findMsgByItem(e.target.closest('.ws-item'));
        if(m){
          const key = wsMsgKey(m, -1);
          const doCopy = (txt) => {
            if(typeof copyText === 'function') copyText(txt, QI18N.t('dw.copied_msg'));
          };
          if(wsIsBinaryLike(m)){
            const mode = wsBinModeOf(m);
            if(mode === 'pb' && wsPanel && wsPanel.pbCache){
              const cached = wsPanel.pbCache.get(key);
              if(cached && cached.text){
                doCopy(cached.text);
                return;
              }
            }
            const load = (m.trunc && m.fileLen > 0) ? wsFullBytes(m) : Promise.resolve(wsMsgBytes(m));
            load.then(u8 => {
              if(mode === 'b64') doCopy(u8.length ? bytesToBase64(u8) : wsMsgBase64(m));
              else if(mode === 'utf8') doCopy(m._fullText !== undefined ? m._fullText : utf8FromBytes(u8));
              else doCopy(wsBytesToHexDump(u8, u8.length || 16384));
            });
          } else {
            const load = (m.trunc && m.fileLen > 0) ? wsFullText(m) : Promise.resolve(m.text || '');
            load.then(t => {
              if(wsPanel && wsPanel.prettyJson && wsPanel.prettyJson.has(key)){
                try{ doCopy(JSON.stringify(JSON.parse(t), null, 2)); return; }catch(err){}
              }
              doCopy(t);
            });
          }
        }
        return;
      }
      const jsonBtn = e.target.closest('[data-wsfmt-json]');
      if(jsonBtn){
        e.stopPropagation();
        e.stopImmediatePropagation();
        const seq = parseInt(jsonBtn.dataset.wsfmtJson, 10);
        if(!Number.isNaN(seq) && wsPanel){
          if(!wsPanel.prettyJson) wsPanel.prettyJson = new Set();
          if(wsPanel.prettyJson.has(seq)){
            wsPanel.prettyJson.delete(seq);
          } else {
            wsPanel.prettyJson.add(seq);
            wsPanel.expanded.add(seq);
          }
          if(!(typeof wsPatchMsgItem === 'function' && wsPatchMsgItem(seq))) wsRenderList();
        }
        return;
      }
      const toggleBtn = e.target.closest('[data-wstoggle]');
      if(toggleBtn){
        e.stopPropagation();
        e.stopImmediatePropagation();
        const seq = parseInt(toggleBtn.dataset.wstoggle, 10);
        if(!Number.isNaN(seq) && wsPanel){
          if(wsPanel.expanded.has(seq)) wsPanel.expanded.delete(seq);
          else wsPanel.expanded.add(seq);
          if(!(typeof wsPatchMsgItem === 'function' && wsPatchMsgItem(seq))) wsRenderList();
        }
        return;
      }
      const fmtSet = e.target.closest('[data-wsfmt-set]');
      if(fmtSet){
        e.stopPropagation();
        e.stopImmediatePropagation();
        const seq = parseInt(fmtSet.dataset.wsfmtSeq, 10);
        if(!Number.isNaN(seq) && wsPanel){
          wsPanel.binModes.set(seq, fmtSet.dataset.wsfmtSet);
          if(!(typeof wsPatchMsgItem === 'function' && wsPatchMsgItem(seq))) wsRenderList();
        }
        return;
      }
      const fmtPill = e.target.closest('[data-wsfmt]');
      if(fmtPill){
        e.stopPropagation();
        e.stopImmediatePropagation();
        const seq = parseInt(fmtPill.dataset.wsfmt, 10);
        if(!Number.isNaN(seq) && wsPanel){
          const m = findMsgByItem(e.target.closest('.ws-item'));
          const cur = m ? wsBinModeOf(m) : (wsPanel.binModes.get(seq) || 'hex');
          const next = WS_BIN_MODES[(WS_BIN_MODES.indexOf(cur) + 1) % WS_BIN_MODES.length];
          wsPanel.binModes.set(seq, next);
          if(!(typeof wsPatchMsgItem === 'function' && wsPatchMsgItem(seq))) wsRenderList();
        }
        return;
      }
      const act = e.target.closest('[data-wsact]');
      if(act){ e.stopPropagation(); wsHoldAct(parseInt(act.dataset.hold, 10), act.dataset.wsact); return; }
      // 去截断：加载全文按钮
      const fullBtn = e.target.closest('[data-wsfull]');
      if(fullBtn){
        e.stopPropagation();
        e.stopImmediatePropagation();
        const fullSeq = parseInt(fullBtn.dataset.wsfull, 10);
        const _m = findMsgByItem(e.target.closest('.ws-item'));
        if(_m){
          wsFullBytes(_m).then(() => {
            if(_m._fullText !== undefined) _m.text = _m._fullText;
            if(_m._fullB64 !== undefined) _m.rawB64 = _m._fullB64;
            _m.trunc = false;
            _m._hl = undefined;
            _m._isJson = undefined;
            _m._prettyText = undefined;
            _m._hlPretty = undefined;
            if(fullBtn.isConnected) fullBtn.remove();
            if(!(typeof wsPatchMsgItem === 'function' && !Number.isNaN(fullSeq) && wsPatchMsgItem(fullSeq))) wsRenderList();
          });
        }
        return;
      }
      if(!e.target.closest('[data-wsedit]')) return;
      e.stopPropagation();
      const m = findMsgByItem(e.target.closest('.ws-item'));
      // 编辑前先取全文（预览文本编辑并发送会把正文发残；二进制取无损 Base64）
      if(m) wsFullEditPayload(m).then(t => wsOpenEditor(m.seq, m.dir, m.kind === 'binary' ? 'binary' : 'text', t, 'send', 0));
    });
    // 双击整行/气泡也是"编辑并发送"（与行内按钮等价，给习惯双击的人）
    list.addEventListener('dblclick', (e) => {
      if(e.target.closest('.ws-acts,.ws-chat-acts,.ws-fmt-pill,.ws-fmt-bar,.ws-chat-toggle')) return;
      if(isBatchTab() || !wsPanel.open) return;
      const m = findMsgByItem(e.target.closest('.ws-item'));
      // 去截断：先取全文再进编辑器（m.text 只是 8KB 预览，直接发出去就是残体）
      if(m && m.editable && !WS_OP_LABEL[m.kind]){
        wsFullEditPayload(m).then(t => wsOpenEditor(m.seq, m.dir, m.kind === 'binary' ? 'binary' : 'text', t, 'send', 0));
      }
    });
  }
  wsSyncHoldBtn();
  wsSyncActionButtons();
}

// ws 面板的事件绑定：在 bindDetailViewEvents 里调用（面板每次重渲染后重建 DOM）
function bindWSPanelEvents(){
  const view = document.getElementById('wsView');
  if(!view || !wsPanel) return;
  const list = document.getElementById('wsList');
  const $id = (x) => document.getElementById(x);
  const rerender = () => { wsRenderList(); };
  wsSyncPanels();
  bindWSAddedEvents();

  $id('wsFilter').addEventListener('input', (e) => {
    wsPanel.filter = e.target.value; wsRenderList({ filterChanged: true });
  });
  const modeBtn = $id('wsMode');
  if(modeBtn) modeBtn.addEventListener('click', () => {
    wsPanel.viewMode = (wsPanel.viewMode === 'chat') ? 'list' : 'chat';
    wsSavePrefs();
    wsSyncActionButtons();
    rerender();
  });
  const hbBtn = $id('wsHeartbeat');
  if(hbBtn) hbBtn.addEventListener('click', () => {
    wsPanel.hideHeartbeat = !wsPanel.hideHeartbeat;
    wsSavePrefs();
    wsSyncActionButtons();
    wsUpdateStat();
    rerender();
  });
  $id('wsAuto').addEventListener('click', (e) => {
    wsPanel.autoScroll = !wsPanel.autoScroll;
    e.currentTarget.classList.toggle('on', wsPanel.autoScroll);
    if(wsPanel.autoScroll) list.scrollTop = list.scrollHeight;
  });
  $id('wsTop').addEventListener('click', () => { list.scrollTop = 0; });
  $id('wsBot').addEventListener('click', () => { list.scrollTop = list.scrollHeight; });
  $id('wsWrap').addEventListener('click', (e) => {
    wsPanel.wrap = !wsPanel.wrap;
    e.currentTarget.classList.toggle('on', wsPanel.wrap);
    rerender();
  });
  $id('wsClear').addEventListener('click', () => {
    // 清空显示与 1s 轮询存在竞态：用 clearing 标记挡住校正期间的轮询，
    // 校正完成后 count 已对齐为后端累计 total（nextSeq），轮询只会拉新增量。
    wsPanel.clearing = true;
    wsPanel.msgs = [];
    wsPanel.expanded.clear();
    if(wsPanel.prettyJson) wsPanel.prettyJson.clear();
    wsPanel.binModes.clear();
    rerender();
    wsUpdateStat();
    fetch(flowApiBase(wsPanel.id, wsPanel.source) + '/ws')
      .then(r => r.ok ? r.json() : Promise.reject(r.status))
      .then(d => {
        if(!wsPanel) return;
        wsPanel.count = typeof d.total === 'number' ? d.total : wsPanel.count;
        wsPanel.dropped = typeof d.dropped === 'number' ? d.dropped : wsPanel.dropped;
        wsPanel.open = !!d.open;
        wsPanel.loaded = true;
        wsPanel.clearing = false;
        wsUpdateStat();
        wsSyncActionButtons();
      })
      .catch(() => { if(wsPanel) wsPanel.clearing = false; });
  });
  // 点击消息行/气泡：按稳定序号 seq 展开/收起完整内容（筛选或追加新帧后不发生错位）
  list.addEventListener('click', (e) => {
    if(e.target.closest('.ws-acts,.ws-chat-acts,.ws-fmt-pill,.ws-fmt-bar,.ws-chat-toggle')) return;
    if(window.getSelection && String(window.getSelection())) return;
    if(wsPanel.viewMode === 'chat' && !e.target.closest('.ws-bubble')) return;
    const item = e.target.closest('.ws-item');
    if(!item) return;
    const seq = parseInt(item.dataset.seq, 10);
    const idx = parseInt(item.dataset.wsidx, 10);
    const m = (!Number.isNaN(seq) ? wsPanel.msgs.find(x => x.seq === seq) : null) || wsVisibleMsgs()[idx];
    if(!m || WS_OP_LABEL[m.kind]) return;   // PING/PONG/CLOSE 没有可展开的正文
    const key = wsMsgKey(m, idx);
    if(wsPanel.expanded.has(key)) wsPanel.expanded.delete(key);
    else wsPanel.expanded.add(key);
    if(!(typeof wsPatchMsgItem === 'function' && wsPatchMsgItem(key))) rerender();
  });
}

// ==================== A18：protobuf / msgpack / GraphQL 解码 ====================
//
// 这三类是移动端 API 的主力格式，而界面原先只有「原始 / Hex」——十六进制对排错几乎没用。
// 这里给一个结构化的「解码」子视图（响应体 / 请求体两侧都有）。
//
// 字节来源（必须拿**原始字节**：展示文本是 \xNN 转义、或有损）：
// · 响应：f.respBodyBase64 —— 后端在 Content-Type 命中 protobuf/msgpack/grpc（或图片）时下发
// · 请求：f.reqBodyRaw —— 后端在「展示文本无法无损还原原始字节」时下发（本来就有）
// · 兜底：把展示文本里的 \xNN 反转义回字节（后端 escapeBinary 就是这么转的）
//
// 为什么纯前端：解码是一次纯计算，正文已经随详情一起下来了，不必让内核参与。
//
// ⚠️ protobuf 只有 **wire format**，没有 .proto 模式 —— 所以给的是「字段树」
// （字段号 / wire type / 值），字段名一律拿不到。这一点在界面上有明确提示，
// 免得用户以为「名字丢了是解码器写坏了」。

function unescapeBinaryText(s){
  const t = String(s == null ? '' : s);
  const out = [];
  for(let i = 0; i < t.length; i++){
    if(t[i] === '\\' && t[i+1] === 'x' && /^[0-9a-fA-F]{2}$/.test(t.substr(i+2, 2))){
      out.push(parseInt(t.substr(i+2, 2), 16)); i += 3;
    } else {
      out.push(t.charCodeAt(i) & 0xff);
    }
  }
  return Uint8Array.from(out);
}
function utf8FromBytes(u8){
  try{ return new TextDecoder('utf-8', { fatal:false }).decode(u8); }catch(e){ return ''; }
}
function hexOfBytes(u8){
  let s = '';
  for(let i = 0; i < u8.length; i++) s += (u8[i] < 16 ? '0' : '') + u8[i].toString(16);
  return s;
}
function decBodyBytes(b64, text){
  if(b64 instanceof Uint8Array) return b64;
  try{ if(b64) return bytesFromBase64(b64); }catch(e){}
  return unescapeBinaryText(text);
}

// ---------- msgpack ----------
// msgpack 自带类型信息，可以完整还原成 JS 值。
// 返回 { value, consumed }：consumed 用于判断「是不是真的 msgpack」（必须吃满所有字节）。
function mpDecode(u8){
  let p = 0;
  const n = u8.length;
  const dv = (off, len, fn) => { const d = new DataView(u8.buffer, u8.byteOffset + off, len); return fn(d); };
  function need(k){ if(p + k > n) throw new Error(QI18N.t('dw.msgpack_incomplete')); }
  function rd(depth){
    if(depth > 64) throw new Error(QI18N.t('dw.msgpack_bad_pfx', { hex: 'depth' }));
    need(1); const b = u8[p++];
    if(b <= 0x7f) return b;                                  // positive fixint
    if(b >= 0xe0) return b - 256;                            // negative fixint
    if(b >= 0x80 && b <= 0x8f) return rdMap(b & 0x0f, depth + 1);        // fixmap
    if(b >= 0x90 && b <= 0x9f) return rdArr(b & 0x0f, depth + 1);        // fixarray
    if(b >= 0xa0 && b <= 0xbf) return rdStr(b & 0x1f);        // fixstr
    switch(b){
      case 0xc0: return null;
      case 0xc2: return false;
      case 0xc3: return true;
      case 0xc4: need(1); { const l = u8[p++]; return rdBin(l); }
      case 0xc5: need(3); { const l = (u8[p] << 8) | u8[p+1]; p += 2; return rdBin(l); }
      case 0xc6: need(5); { const l = ((u8[p] << 24 >>> 0) | (u8[p+1] << 16) | (u8[p+2] << 8) | u8[p+3]); p += 4; return rdBin(l); }
      case 0xca: need(4); { const v = dv(p, 4, d => d.getFloat32(0, false)); p += 4; return v; }
      case 0xcb: need(8); { const v = dv(p, 8, d => d.getFloat64(0, false)); p += 8; return v; }
      case 0xcc: need(1); return u8[p++];
      case 0xcd: need(2); { const v = (u8[p] << 8) | u8[p+1]; p += 2; return v; }
      case 0xce: need(4); { const v = ((u8[p] << 24 >>> 0) | (u8[p+1] << 16) | (u8[p+2] << 8) | u8[p+3]); p += 4; return v; }
      case 0xcf: need(8); { const v = dv(p, 8, d => d.getBigUint64(0, false)); p += 8; return bigToNum(v); }
      case 0xd0: need(1); { const v = u8[p++]; return v > 127 ? v - 256 : v; }
      case 0xd1: need(2); { const v = (u8[p] << 8) | u8[p+1]; p += 2; return v > 32767 ? v - 65536 : v; }
      case 0xd2: need(4); { const v = ((u8[p] << 24) | (u8[p+1] << 16) | (u8[p+2] << 8) | u8[p+3]); p += 4; return v; }
      case 0xd3: need(8); { const v = dv(p, 8, d => d.getBigInt64(0, false)); p += 8; return bigToNum(v); }
      case 0xd9: need(1); { const l = u8[p++]; return rdStr(l); }
      case 0xda: need(3); { const l = (u8[p] << 8) | u8[p+1]; p += 2; return rdStr(l); }
      case 0xdb: need(5); { const l = ((u8[p] << 24 >>> 0) | (u8[p+1] << 16) | (u8[p+2] << 8) | u8[p+3]); p += 4; return rdStr(l); }
      case 0xdc: need(3); { const l = (u8[p] << 8) | u8[p+1]; p += 2; return rdArr(l, depth + 1); }
      case 0xdd: need(5); { const l = ((u8[p] << 24 >>> 0) | (u8[p+1] << 16) | (u8[p+2] << 8) | u8[p+3]); p += 4; return rdArr(l, depth + 1); }
      case 0xde: need(3); { const l = (u8[p] << 8) | u8[p+1]; p += 2; return rdMap(l, depth + 1); }
      case 0xdf: need(5); { const l = ((u8[p] << 24 >>> 0) | (u8[p+1] << 16) | (u8[p+2] << 8) | u8[p+3]); p += 4; return rdMap(l, depth + 1); }
      default: throw new Error(QI18N.t('dw.msgpack_bad_pfx', { hex: b.toString(16) }));
    }
  }
  function bigToNum(v){
    if(v <= BigInt(Number.MAX_SAFE_INTEGER) && v >= BigInt(Number.MIN_SAFE_INTEGER)) return Number(v);
    return v.toString();
  }
  function rdStr(len){
    need(len);
    const s = utf8FromBytes(u8.subarray(p, p + len));
    p += len;
    return s;
  }
  function rdBin(len){
    need(len);
    const b = u8.subarray(p, p + len);
    p += len;
    return { '$bin': len, '$hex': hexOfBytes(b) };
  }
  function rdArr(len, depth){ const a = []; for(let i = 0; i < len; i++) a.push(rd(depth)); return a; }
  function rdMap(len, depth){
    const o = {};
    for(let i = 0; i < len; i++){ const k = rd(depth); const v = rd(depth); o[typeof k === 'string' ? k : String(k)] = v; }
    return o;
  }
  const value = rd(0);
  return { value: value, consumed: p };
}

// ---------- protobuf（wire format，无 schema） ----------
// 返回 [{ field, wt, val }]，val.kind ∈ varint / fixed32 / fixed64 / bytes。
// length-delimited 会尝试递归解码（能解成合法 protobuf 就展开成 nested）。
function pbDecode(u8, depth, budget){
  depth = depth || 0;
  budget = budget || { nodes: 0, maxNodes: 5000 };
  const out = [];
  let p = 0;
  const maxSafeBig = BigInt(Number.MAX_SAFE_INTEGER);
  function rvBig(){
    let r = 0n, s = 0n;
    while(p < u8.length){
      const b = u8[p++];
      if(s === 63n && (b & 0xfe) !== 0) throw new Error(QI18N.t('dw.varint_too_long'));
      r |= BigInt(b & 0x7f) << s;
      if(!(b & 0x80)) return r;
      s += 7n;
      if(s > 63n) throw new Error(QI18N.t('dw.varint_too_long'));
    }
    throw new Error(QI18N.t('dw.varint_unterminated'));
  }
  function fmtBig(v){
    return v <= maxSafeBig ? Number(v) : v.toString();
  }
  while(p < u8.length){
    if(budget.nodes >= budget.maxNodes) break;
    budget.nodes++;
    const key = rvBig();
    const field = Number(key >> 3n);
    const wt = Number(key & 7n);
    if(field <= 0) throw new Error(QI18N.t('dw.pb_field_zero'));
    let val;
    if(wt === 0){
      val = { kind:'varint', value: fmtBig(rvBig()) };
    } else if(wt === 5){
      if(p + 4 > u8.length) throw new Error(QI18N.t('dw.pb_fixed32_oob'));
      val = { kind:'fixed32', value: ((u8[p] | (u8[p+1] << 8) | (u8[p+2] << 16) | (u8[p+3] << 24)) >>> 0) };
      p += 4;
    } else if(wt === 1){
      if(p + 8 > u8.length) throw new Error(QI18N.t('dw.pb_fixed64_oob'));
      val = { kind:'fixed64', value: new DataView(u8.buffer, u8.byteOffset + p, 8).getBigUint64(0, true).toString() };
      p += 8;
    } else if(wt === 2){
      const lenBig = rvBig();
      if(lenBig > BigInt(u8.length - p)) throw new Error(QI18N.t('dw.pb_ld_oob'));
      const len = Number(lenBig);
      const sub = u8.subarray(p, p + len);
      p += len;
      const asText = utf8FromBytes(sub);
      const printableOk = /^[\t\n\r\x20-\x7e\u00a0-\uffff]*$/.test(asText);
      let nested = null;
      if(depth < 4 && len > 0 && !printableOk && budget.nodes < budget.maxNodes){
        try{ nested = pbDecode(sub, depth + 1, budget); }catch(e){ nested = null; }
      }
      const hexPreview = len > 4096 ? hexOfBytes(sub.subarray(0, 4096)) + '...' : hexOfBytes(sub);
      val = { kind:'bytes', len: len, text: printableOk ? asText : '', hex: hexPreview, nested: nested };
    } else {
      throw new Error(QI18N.t('dw.pb_bad_wt', { wt: wt }));
    }
    out.push({ field: field, wt: wt, val: val });
  }
  return out;
}

// ---------- GraphQL ----------
// 两种形态：裸查询串（以 query/mutation/subscription/{ 开头），
// 或 JSON 包一层 { query, variables, operationName }。
function graphqlParse(text){
  const t = String(text == null ? '' : text).trim();
  if(!t) return null;
  if(/^(query|mutation|subscription)\b/i.test(t)){
    const m = /^(?:query|mutation|subscription)\s+([A-Za-z_][A-Za-z0-9_]*)/i.exec(t);
    return { operationName: m ? m[1] : '', query: t, variables: null };
  }
  if(t.charAt(0) === '{'){
    try{
      const j = JSON.parse(t);
      if(j && typeof j.query === 'string'){
        return { operationName: j.operationName || '', query: j.query, variables: (j.variables === undefined ? null : j.variables) };
      }
      return null;   // 合法 JSON 但不是 GraphQL 信封 → 明确否掉（别让普通 JSON 响应长出「解码」页签）
    }catch(e){}
    // 不是 JSON：可能是**匿名查询**（selection set）。要求形如 `{ name { … } }` 才认，
    // 避免把任意以 { 开头的非 JSON 文本误判成 GraphQL。
    if(/^\{\s*[A-Za-z_][A-Za-z0-9_]*\s*[({:]/.test(t)) return { operationName: '', query: t, variables: null };
  }
  return null;
}

// ---------- 识别 ----------
// 判据顺序：显式 Content-Type 优先；CT 不明时才用「能整段解出来」的保守启发。
// 刻意不做激进猜测 —— 猜错会让普通响应多出一个空的「解码」页签。
// 只有 Content-Type 为空或泛二进制时，bodyCodecOf 才需要原始字节做 msgpack/protobuf 探测；
// 其他明确类型（image/*、json、html、pdf 等）直接跳过 decBodyBytes，避免白解码大图/大正文。
function isServerDecodedCT(ct, flow, side){
  const c = String(ct || '').toLowerCase();
  return c.indexOf('grpc') >= 0 || c.indexOf('protobuf') >= 0 || c.indexOf('cbor') >= 0 || c.indexOf('dns-message') >= 0 || isDnsFlow(flow, side);
}
function bodyCodecNeedsBytes(ct){
  const c = String(ct || '').toLowerCase().trim();
  return c === '' || c.indexOf('octet-stream') >= 0 || c.indexOf('application/binary') >= 0;
}
function isDnsFlow(flow, side){
  if(!flow) return false;
  const proto = String(flow.protocol || '').toUpperCase();
  const scheme = String(flow.scheme || '').toLowerCase();
  if(proto === 'DNS' || scheme === 'dns' || Number(flow.serverPort) === 53) return true;
  if(side === 'req'){
    const u = String(flow.url || '');
    if(/[?&]dns=[A-Za-z0-9_-]+/i.test(u)) return true;
  }
  return false;
}
function bodyCodecOf(ct, text, bytes, flow, side){
  const c = String(ct || '').toLowerCase();
  // 显式 Content-Type 优先 —— 它比任何「猜文本」都可靠（例如一条 msgpack 响应的
  // 展示文本恰好长得像 GraphQL 时，绝不能被文本启发抢走）
  if(c.indexOf('msgpack') >= 0) return 'msgpack';
  if(c.indexOf('cbor') >= 0) return 'cbor';
  if(c.indexOf('dns-message') >= 0 || isDnsFlow(flow, side)) return 'dns';
  if(c.indexOf('protobuf') >= 0 || c.indexOf('grpc') >= 0) return 'protobuf';
  if(c.indexOf('graphql') >= 0) return graphqlParse(text) ? 'graphql' : '';
  if(graphqlParse(text)) return 'graphql';
  const vague = (c === '' || c.indexOf('octet-stream') >= 0 || c.indexOf('application/binary') >= 0);
  if(vague && bytes && bytes.length >= 2 && bytes.length <= 16384){
    // 仅在小体积泛二进制上做完整试解，避免大二进制切换历史行时阻塞主线程
    try{ if(mpDecode(bytes).consumed === bytes.length) return 'msgpack'; }catch(e){}
    try{ pbDecode(bytes, 0); return 'protobuf'; }catch(e){}
  }
  return '';
}

// renderDecodedBody：响应 / 请求两侧共用。
// Phase 3 A4/A5：对于 gRPC / gRPC-Web / Protobuf 走服务端 `/api/proto/decode`（支持 5B 解帧、grpc-encoding 解压、.proto Schema 自动匹配与临时选择 Message）。
function renderDecodedBody(b64, text, ct, side, flow){
  const cLower = String(ct || '').toLowerCase();
  const isProtoOrGrpc = cLower.indexOf('grpc') >= 0 || cLower.indexOf('protobuf') >= 0;
  if(isProtoOrGrpc && flow && flow.id){
    const boxId = 'protoDec_' + (side || 'resp') + '_' + Math.random().toString(36).slice(2, 8);
    setTimeout(() => loadServerProtoDecode(boxId, flow, side || 'resp', ''), 0);
    return `<div class="det-scroll" id="${boxId}"><div class="det-note u-muted-pad8">${esc(QI18N.t('dw.decoding_pb'))}</div></div>`;
  }
  if(cLower.indexOf('cbor') >= 0 && flow && flow.id){
    const boxId = 'cborDec_' + (side || 'resp') + '_' + Math.random().toString(36).slice(2, 8);
    setTimeout(() => loadServerCBORDecode(boxId, flow, side || 'resp'), 0);
    return `<div class="det-scroll" id="${boxId}"><div class="det-note u-muted-pad8">${esc(QI18N.t('dw.decoding_cbor'))}</div></div>`;
  }
  const isDNSFlow = cLower.indexOf('dns-message') >= 0 || isDnsFlow(flow, side);
  if(isDNSFlow && flow && flow.id){
    const boxId = 'dnsDec_' + (side || 'resp') + '_' + Math.random().toString(36).slice(2, 8);
    setTimeout(() => loadServerDNSDecode(boxId, flow), 0);
    return `<div class="det-scroll" id="${boxId}"><div class="det-note u-muted-pad8">${esc(QI18N.t('dw.decoding_dns'))}</div></div>`;
  }
  // 文本生成抽到 decodedBodyText，与「复制当前子视图」共用一段逻辑（保证所见即所得一致）
  const r = decodedBodyText(b64, text, ct);
  const wrapped = isSideWrapped(side || 'resp');
  const wrap = wrapped ? ' wrap' : '';
  if(!r.ok) return '<div class="det-scroll"><div class="empty-hdr">' + esc(r.msg) + '</div></div>';
  const codec = r.codec;
  const head = '<div class="det-note u-muted-pad6">' + QI18N.t('dw.decoded_by_html', { codec: esc(codec) })
    + (codec === 'protobuf' ? QI18N.t('dw.pb_wire_note')
                            : codec === 'msgpack' ? QI18N.t('dw.msgpack_note')
                            : QI18N.t('dw.graphql_note'))
    + '</div>';
  return '<div class="det-scroll' + wrap + '">' + head + renderJSONView(r.text, { wrap: wrapped }) + '</div>';
}

const _protoDecodeInflight = Object.create(null);
async function loadServerProtoDecode(boxId, flow, side, explicitMsg){
  const el = document.getElementById(boxId);
  if(!el) return;
  const sideKey = side || 'resp';
  const prev = _protoDecodeInflight[sideKey];
  if(prev && prev.ctrl){
    try{ prev.ctrl.abort(); }catch(_e){}
  }
  const ctrl = (typeof AbortController === 'function') ? new AbortController() : null;
  const seq = ((prev && prev.seq) || 0) + 1;
  _protoDecodeInflight[sideKey] = { ctrl, seq };
  try{
    const resp = await fetch('/api/proto/decode', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      signal: ctrl ? ctrl.signal : undefined,
      body: JSON.stringify({ flowId: flow.id, batchId: typeof flowSource === 'function' ? (flowSource(flow) || '') : '', side: sideKey, message: explicitMsg || '' })
    });
    const d = await resp.json();
    const curReq = _protoDecodeInflight[sideKey];
    if(!curReq || curReq.seq !== seq || !document.body.contains(el)) return;
    const msgs = Array.isArray(d.availableMessages) ? d.availableMessages : [];
    const optHtml = '<option value="">' + esc(QI18N.t('dw.proto_auto')) + '</option>' +
      msgs.map(m => `<option value="${esc(m)}"${m === explicitMsg ? ' selected' : ''}>${esc(m)}</option>`).join('');
    const protoTag = d.isGrpcWebText ? 'gRPC-Web-Text' : (d.isGrpcWeb ? 'gRPC-Web' : (d.isGrpc ? 'gRPC' : 'Protobuf'));
    const matchLabel = { explicit: QI18N.t('dw.match_explicit'), rule: QI18N.t('dw.match_rule'), service: QI18N.t('dw.match_service'), wire: QI18N.t('dw.match_wire') }[d.matchedBy] || 'Wire-Format';
    const encTag = d.grpcEncoding ? QI18N.t('dw.enc_tag', { enc: d.grpcEncoding }) : '';
    const gsTag = (d.grpcStatus !== undefined && d.grpcStatus !== null && String(d.grpcStatus) !== '')
      ? `<span class="det-grpc-badge ${String(d.grpcStatus) === '0' ? 'ok' : 'err'}"${d.grpcMessage ? ` data-tip="${esc(d.grpcMessage)}"` : ''}>gRPC ${esc(d.grpcStatus)}${d.grpcStatusName ? ' ' + esc(d.grpcStatusName) : ''}</span>`
      : '';
    let html = `<div class="qdec-bar">
      <div class="qdec-bar-info"><b>${protoTag}</b>${gsTag}<span class="qdec-meta">${matchLabel}${encTag}</span></div>
      <div class="qdec-bar-acts">
        <select data-qsel data-qsel-sm class="qdec-sel" id="${boxId}_sel">${optHtml}</select>
        <button class="btn sm" type="button" id="${boxId}_bind">${esc(QI18N.t('dw.bind_rule'))}</button>
        ${d.isGrpc ? `<button class="btn sm" type="button" id="${boxId}_refl">${esc(QI18N.t('dw.fetch_refl'))}</button>` : ''}
        ${d.isGrpc ? `<button class="btn sm" type="button" id="${boxId}_replay">${esc(QI18N.t('dw.replay_grpc'))}</button>` : ''}
        <button class="btn sm" type="button" id="${boxId}_lab">${esc(QI18N.t('dw.send_proto_lab'))}</button>
        <button class="btn sm" type="button" id="${boxId}_mgr">${esc(QI18N.t('dw.manage_proto'))}</button>
      </div>
    </div>`;
    if(d.warning){
      html += `<div class="qdec-warn">⚠ ${esc(d.warning)}</div>`;
    }
    const frames = Array.isArray(d.frames) ? d.frames : [];
    const copyParts = [];
    const renderFrameHTML = (fr, idx, wrapped) => {
      const fMeta = QI18N.t('dw.frame_meta', { idx: (fr.index || idx) + 1, size: fr.decodedSize || fr.rawSize || 0 }) +
        (fr.compressed ? QI18N.t('dw.decompressed', { enc: fr.encoding || 'gzip' }) : '') +
        (fr.messageType ? ` · ${esc(fr.messageType)}` : '');
      let fh = `<div class="qdec-frame"><div class="qdec-frame-hd">${fMeta}</div>`;
      if(fr.error){
        fh += `<div class="qdec-err">${esc(fr.error)}</div>`;
      }
      const payloadObj = (fr.json !== undefined && fr.json !== null) ? fr.json : fr.wire;
      if(payloadObj !== undefined && payloadObj !== null){
        const rawSizeHint = fr.decodedSize || fr.rawSize || 0;
        if(idx >= 3 && rawSizeHint > 128 * 1024){
          fh += `<div class="det-note u-muted-pad6"><button class="btn sm" type="button" data-qdec-expand="${idx}">Show frame #${(fr.index || idx) + 1} (${rawSizeHint} B)</button></div>`;
        } else {
          const pretty = JSON.stringify(payloadObj, null, 2);
          fh += renderJSONView(pretty, { wrap: wrapped });
        }
      }
      fh += `</div>`;
      return fh;
    };
    const PAGE_FRAMES = 10;
    let shownCount = Math.min(frames.length, PAGE_FRAMES);
    if(!d.ok){
      html += `<div class="empty-hdr">${esc(d.error || QI18N.t('dw.decode_failed'))}</div>`;
    } else {
      const wrapped = isSideWrapped(sideKey);
      if(!frames.length){
        html += `<div class="empty-hdr">${esc(QI18N.t('dw.no_msg_frames'))}</div>`;
      } else {
        frames.slice(0, shownCount).forEach((fr, idx) => {
          html += renderFrameHTML(fr, idx, wrapped);
        });
        if(frames.length > shownCount){
          html += `<div class="det-note u-muted-pad6" id="${boxId}_moreWrap"><button class="btn sm" type="button" id="${boxId}_more">Load more frames (${shownCount}/${frames.length})</button></div>`;
        }
        // 缓存文本副本供快捷键复制使用（限制前 50 帧避免占满内存）
        frames.slice(0, 50).forEach(fr => {
          const p = (fr.json !== undefined && fr.json !== null) ? fr.json : fr.wire;
          if(p !== undefined && p !== null) copyParts.push(JSON.stringify(p, null, 2));
        });
      }
      if(Array.isArray(d.trailers) && d.trailers.length){
        html += `<div class="qdec-sec-hd">${esc(QI18N.t('dw.trailers_title'))}</div>` +
          `<div class="qdec-trailers">` +
          d.trailers.map(kv => `<div><span class="k">${esc(kv[0])}</span>: ${esc(kv[1])}</div>`).join('') + `</div>`;
      }
    }
    if(flow){
      flow._lastDecodedText = flow._lastDecodedText || {};
      flow._lastDecodedText[sideKey] = copyParts.join('\n---\n');
    }
    el.innerHTML = html;
    if(window.qsEnhance) qsEnhance(el);
    const bindExpandBtns = (root) => {
      root.querySelectorAll('[data-qdec-expand]').forEach(btn => {
        btn.onclick = () => {
          const i = +btn.dataset.qdecExpand;
          const fr = frames[i];
          if(!fr) return;
          const p = (fr.json !== undefined && fr.json !== null) ? fr.json : fr.wire;
          if(p === undefined || p === null) return;
          const wrap = btn.closest('.det-note');
          if(wrap) wrap.outerHTML = renderJSONView(JSON.stringify(p, null, 2), { wrap: isSideWrapped(sideKey) });
        };
      });
    };
    bindExpandBtns(el);
    const moreBtn = document.getElementById(boxId + '_more');
    if(moreBtn){
      moreBtn.onclick = () => {
        const nextEnd = Math.min(frames.length, shownCount + PAGE_FRAMES);
        const frag = frames.slice(shownCount, nextEnd).map((fr, k) => renderFrameHTML(fr, shownCount + k, isSideWrapped(sideKey))).join('');
        shownCount = nextEnd;
        const wrap = document.getElementById(boxId + '_moreWrap');
        if(wrap){
          wrap.insertAdjacentHTML('beforebegin', frag);
          bindExpandBtns(el);
          if(shownCount >= frames.length) wrap.remove();
          else moreBtn.textContent = `Load more frames (${shownCount}/${frames.length})`;
        }
      };
    }
    const sel = document.getElementById(boxId + '_sel');
    if(sel) sel.addEventListener('change', () => loadServerProtoDecode(boxId, flow, sideKey, sel.value));
    const bindBtn = document.getElementById(boxId + '_bind');
    if(bindBtn) bindBtn.addEventListener('click', () => {
      const fr0 = frames.length ? frames[0] : null;
      const curMsg = (sel && sel.value) || (fr0 && fr0.messageType) || '';
      openQuickProtoBindDialog(flow, sideKey, curMsg, msgs, () => loadServerProtoDecode(boxId, flow, sideKey, ''));
    });
    const reflBtn = document.getElementById(boxId + '_refl');
    if(reflBtn) reflBtn.addEventListener('click', () => openQuickProtoReflDialog(flow, () => loadServerProtoDecode(boxId, flow, sideKey, sel ? sel.value : '')));
    const replayBtn = document.getElementById(boxId + '_replay');
    if(replayBtn) replayBtn.addEventListener('click', () => replayFlowInGrpc(flow));
    const labBtn = document.getElementById(boxId + '_lab');
    if(labBtn) labBtn.addEventListener('click', () => sendFlowToProtoLab(flow, sideKey));
    const mgr = document.getElementById(boxId + '_mgr');
    if(mgr) mgr.addEventListener('click', () => {
      if(typeof openToolWindow === 'function') openToolWindow('protobuf');
      else openProtoSchemaManager(() => loadServerProtoDecode(boxId, flow, sideKey, sel ? sel.value : ''));
    });
    window.__lastProtoDecodeCtx = { boxId, flow, side: sideKey };
    if(!window.__protoCfgSubBound && typeof window.subscribeConfigChanges === 'function'){
      window.__protoCfgSubBound = true;
      window.subscribeConfigChanges('proto', () => {
        const ctx = window.__lastProtoDecodeCtx;
        if(!ctx) return;
        const box = document.getElementById(ctx.boxId);
        if(!box || !document.body.contains(box)) return;
        const s = document.getElementById(ctx.boxId + '_sel');
        loadServerProtoDecode(ctx.boxId, ctx.flow, ctx.side, s ? s.value : '');
      });
    }
  }catch(e){
    if(e && e.name === 'AbortError') return;
    if(document.body.contains(el)){
      el.innerHTML = `<div class="empty-hdr">${esc(QI18N.t('dw.decode_api_fail', { msg: e && e.message || String(e) }))}</div>`;
    }
  }
}

function _gpStripHeader(headers, skip){
  const out = [];
  (headers || []).forEach(kv => {
    const k = String(kv[0] || '').trim();
    const kl = k.toLowerCase();
    if(!k || kl.startsWith(':') || skip.has(kl)) return;
    out.push([k, String(kv[1] || '')]);
  });
  return out;
}

function _gpProtoFromCT(ct, scheme){
  const c = String(ct || '').toLowerCase();
  if(c.indexOf('grpc-web-text') >= 0) return 'grpc-web-text';
  if(c.indexOf('grpc-web') >= 0) return 'grpc-web';
  return String(scheme || '').toLowerCase() === 'http' ? 'grpc-h2c' : 'grpc';
}

window.replayFlowInGrpc = async function(flow){
  if(!flow || !flow.id) return;
  const bid = typeof flowSource === 'function' ? (flowSource(flow) || '') : '';
  let full = flow;
  try{
    const base = typeof flowApiBase === 'function' ? flowApiBase(flow.id, bid) : `/api/flow/${encodeURIComponent(flow.id)}`;
    const r = await fetch(base, { cache:'no-store' });
    if(r.ok) full = await r.json();
  }catch(_e){}
  const reqCT = full.reqContentType || (typeof headerVal === 'function' ? headerVal(full.reqHeaders, 'Content-Type') : '') || '';
  const proto = _gpProtoFromCT(reqCT, full.scheme);
  const target = (full.host || '') + (full.serverPort && String(full.host || '').indexOf(':') < 0 && full.serverPort !== 443 && full.serverPort !== 80 ? ':' + full.serverPort : '');
  const skip = new Set(['host','content-length','content-type','te','connection','transfer-encoding','accept-encoding','grpc-accept-encoding','grpc-encoding']);
  const metadata = _gpStripHeader(full.reqHeaders, skip);

  let payloadMode = 'raw-b64';
  let payload = full.reqBodyRawB64 || full.reqBodyBase64 || '';
  let reqMessage = '';
  try{
    const dr = await fetch('/api/proto/decode', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ flowId: flow.id, batchId: bid, side: 'req' }),
    });
    if(dr.ok){
      const d = await dr.json();
      if(d.ok && Array.isArray(d.frames) && d.frames.length && d.frames[0].schemaMatched && d.frames[0].json !== undefined){
        payloadMode = 'json';
        payload = JSON.stringify(d.frames[0].json, null, 2);
        reqMessage = d.frames[0].messageType || '';
      }
    }
  }catch(_e){}

  if(typeof window.openGrpcWithIntent === 'function'){
    window.openGrpcWithIntent({
      newTab: true,
      target: target,
      fullPath: full.path || '',
      protocol: proto,
      payloadMode: payloadMode,
      payload: payload,
      reqMessage: reqMessage,
      transport: {
        target: target,
        protocol: proto,
        insecureSkipVerify: true,
        metadata: metadata,
      },
    });
  }
};

window.sendFlowToProtoLab = async function(flow, preferSide){
  if(!flow || !flow.id) return;
  const side = preferSide === 'req' ? 'req' : 'resp';
  const bid = typeof flowSource === 'function' ? (flowSource(flow) || '') : '';
  let full = flow;
  try{
    const base = typeof flowApiBase === 'function' ? flowApiBase(flow.id, bid) : `/api/flow/${encodeURIComponent(flow.id)}`;
    const r = await fetch(base, { cache:'no-store' });
    if(r.ok) full = await r.json();
  }catch(_e){}
  let useSide = side;
  let b64 = side === 'req' ? (full.reqBodyRawB64 || full.reqBodyBase64 || '') : (full.respBodyBase64 || '');
  if(!b64 && side === 'resp' && (full.reqBodyRawB64 || full.reqBodyBase64)){
    useSide = 'req';
    b64 = full.reqBodyRawB64 || full.reqBodyBase64 || '';
  }
  const ct = useSide === 'req'
    ? (full.reqContentType || (typeof headerVal === 'function' ? headerVal(full.reqHeaders, 'Content-Type') : '') || '')
    : (full.respContentType || (typeof headerVal === 'function' ? headerVal(full.respHeaders, 'Content-Type') : '') || '');
  const enc = (typeof headerVal === 'function' ? headerVal(useSide === 'req' ? full.reqHeaders : full.respHeaders, 'Grpc-Encoding') : '') || '';
  const cl = String(ct).toLowerCase();
  const format = cl.indexOf('grpc-web-text') >= 0 ? 'grpc-web-text' : (cl.indexOf('grpc-web') >= 0 ? 'grpc-web' : (cl.indexOf('grpc') >= 0 ? 'grpc' : 'raw'));
  let labInput = b64;
  if(format === 'grpc-web-text' && b64){
    try{ labInput = atob(b64); }catch(_e){ labInput = b64; }
  }

  if(typeof window.openProtobufWithIntent === 'function'){
    window.openProtobufWithIntent({
      dir: 'dec',
      format: format,
      encoding: 'b64',
      compression: String(enc).toLowerCase() === 'gzip' ? 'gzip' : '',
      input: labInput,
      autoRun: !!labInput,
    });
  }
};

function _qpbSyncLayerDialog(id, dlgId, ovId, closeFn){
  window.__qpbLayerClosers = window.__qpbLayerClosers || Object.create(null);
  window.__qpbLayerClosers[id] = closeFn;
  if(!window.LAYER || typeof LAYER.reg !== 'function') return;
  window.__qpbLayerRegged = window.__qpbLayerRegged || Object.create(null);
  if(!window.__qpbLayerRegged[id]){
    window.__qpbLayerRegged[id] = true;
    LAYER.reg({
      id: id,
      els: [() => document.getElementById(dlgId), () => document.getElementById(ovId)],
      close: () => {
        const fn = window.__qpbLayerClosers && window.__qpbLayerClosers[id];
        if(typeof fn === 'function') fn();
      },
    });
  }
  if(typeof LAYER.sync === 'function') LAYER.sync();
}

function openQuickProtoBindDialog(flow, side, curMsg, availableMsgs, onSaved){
  const prevOv = document.getElementById('qpbBindOv');
  const prevDlg = document.getElementById('qpbBindDlg');
  if(prevOv) prevOv.remove();
  if(prevDlg) prevDlg.remove();

  const rawHost = String((flow && flow.host) || '').replace(/:\d+$/, '');
  const rawPath = String((flow && flow.path) || '').split('?')[0];
  const msgs = Array.isArray(availableMsgs) ? availableMsgs : [];
  const initReq = side === 'req' ? (curMsg || '') : '';
  const initResp = side !== 'req' ? (curMsg || '') : '';

  const ov = document.createElement('div');
  ov.className = 'overlay show';
  ov.id = 'qpbBindOv';
  const dlg = document.createElement('div');
  dlg.className = 'rpd qdec-modal show';
  dlg.id = 'qpbBindDlg';
  dlg.innerHTML = `<div class="rpd-head">
      <span>${esc(QI18N.t('dw.bind_rule_title'))}</span>
      <span class="spacer"></span>
      <button class="qicon sm" type="button" id="qpbClose" data-tip="${esc(QI18N.t('common.close'))}">${qSvg('ic_close')}</button>
    </div>
    <div class="rpd-body">
      <div class="rpd-row">
        <label class="rp-lbl" for="qpbHost">${esc(QI18N.t('pb.rule_host'))}</label>
        <div class="qdec-in-grp">
          <input class="finput mono" id="qpbHost" value="${esc(rawHost)}" placeholder="*.example.com">
          <button class="btn sm" type="button" id="qpbHostWild">${esc(QI18N.t('dw.bind_wildcard_host'))}</button>
        </div>
      </div>
      <div class="rpd-row">
        <label class="rp-lbl" for="qpbPath">${esc(QI18N.t('pb.rule_path'))}</label>
        <div class="qdec-in-grp">
          <input class="finput mono" id="qpbPath" value="${esc(rawPath)}" placeholder="/pkg.Service/*">
          <button class="btn sm" type="button" id="qpbPathWild">${esc(QI18N.t('dw.bind_wildcard_path'))}</button>
        </div>
      </div>
      <div class="rpd-row">
        <label class="rp-lbl" for="qpbReq">${esc(QI18N.t('pb.rule_req_msg'))}</label>
        <input class="finput rpd-in mono" id="qpbReq" list="qpbMsgDL" value="${esc(initReq)}">
      </div>
      <div class="rpd-row">
        <label class="rp-lbl" for="qpbResp">${esc(QI18N.t('pb.rule_resp_msg'))}</label>
        <input class="finput rpd-in mono" id="qpbResp" list="qpbMsgDL" value="${esc(initResp)}">
      </div>
      <datalist id="qpbMsgDL">${msgs.map(m => `<option value="${esc(m)}">`).join('')}</datalist>
    </div>
    <div class="rpd-foot">
      <span class="spacer"></span>
      <button class="btn sm" type="button" id="qpbCancel">${esc(QI18N.t('common.cancel'))}</button>
      <button class="btn sm primary" type="button" id="qpbOk">${esc(QI18N.t('common.save'))}</button>
    </div>`;
  document.body.appendChild(ov);
  document.body.appendChild(dlg);

  const close = () => {
    if(window.QSAVE && typeof QSAVE.unregister === 'function'){
      try{ QSAVE.unregister('qpbBindDlg'); }catch(_e){}
    }
    if(window.QMOTION && typeof QMOTION.leaveAndRemove === 'function'){
      QMOTION.leaveAndRemove(ov, 'dlg');
      QMOTION.leaveAndRemove(dlg, 'dlg');
    } else {
      ov.remove();
      dlg.remove();
    }
  };
  const save = async () => {
    const host = dlg.querySelector('#qpbHost').value.trim();
    const path = dlg.querySelector('#qpbPath').value.trim();
    const reqMsg = dlg.querySelector('#qpbReq').value.trim();
    const respMsg = dlg.querySelector('#qpbResp').value.trim();
    if((!host && !path) || (!reqMsg && !respMsg)){
      if(typeof toast === 'function') toast(QI18N.t('pb.err_rule_required'));
      return;
    }
    const okBtn = dlg.querySelector('#qpbOk');
    if(okBtn) okBtn.disabled = true;
    try{
      const r0 = await fetch('/api/proto/config', { cache: 'no-store' });
      const d0 = await r0.json();
      const cfg = Object.assign({ importPaths: [], sources: [], inline: [], descriptors: [], rules: [] }, d0.config || {});
      cfg.rules = Array.isArray(cfg.rules) ? cfg.rules.slice() : [];
      const hitIdx = cfg.rules.findIndex(x => x && (x.hostPattern || '') === host && (x.pathPattern || '') === path);
      if(hitIdx >= 0){
        const cur = Object.assign({}, cfg.rules[hitIdx], { enabled: true });
        if(reqMsg) cur.reqMessage = reqMsg;
        if(respMsg) cur.respMessage = respMsg;
        cfg.rules[hitIdx] = cur;
      } else {
        cfg.rules.push({
          id: 'pr-' + Date.now(),
          enabled: true,
          hostPattern: host,
          pathPattern: path,
          reqMessage: reqMsg,
          respMessage: respMsg,
        });
      }
      const r1 = await fetch('/api/proto/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(cfg),
      });
      const d1 = await r1.json();
      if(d1 && d1.error){
        if(typeof toast === 'function') toast(d1.error);
        return;
      }
      if(typeof toast === 'function') toast(QI18N.t('dw.bind_rule_saved'));
      if(window.LAYER) LAYER.closeById('qpbBindDlg'); else close();
      if(typeof onSaved === 'function') onSaved();
    }catch(e){
      if(typeof toast === 'function') toast(String(e && e.message || e));
    } finally {
      if(okBtn) okBtn.disabled = false;
    }
  };

  _qpbSyncLayerDialog('qpbBindDlg', 'qpbBindDlg', 'qpbBindOv', close);
  if(window.QSAVE && typeof QSAVE.register === 'function'){
    try{ QSAVE.register('qpbBindDlg', () => !!document.getElementById('qpbBindDlg'), save); }catch(_e){}
  }
  ov.onclick = () => { if(window.LAYER) LAYER.closeById('qpbBindDlg'); else close(); };
  dlg.querySelector('#qpbClose').onclick = ov.onclick;
  dlg.querySelector('#qpbCancel').onclick = ov.onclick;
  dlg.querySelector('#qpbOk').onclick = save;
  dlg.querySelector('#qpbHostWild').onclick = () => {
    const inp = dlg.querySelector('#qpbHost');
    const v = inp.value.trim().replace(/^\*\./, '');
    const parts = v.split('.').filter(Boolean);
    inp.value = parts.length >= 2 ? ('*.' + parts.slice(-2).join('.')) : '*';
  };
  dlg.querySelector('#qpbPathWild').onclick = () => {
    const inp = dlg.querySelector('#qpbPath');
    const v = inp.value.trim();
    const idx = v.lastIndexOf('/');
    inp.value = idx > 0 ? (v.slice(0, idx + 1) + '*') : '/*';
  };
  const focusEl = side === 'req' ? dlg.querySelector('#qpbReq') : dlg.querySelector('#qpbResp');
  if(focusEl) setTimeout(() => { try{ focusEl.focus(); }catch(_e){} }, 0);
}

function openQuickProtoReflDialog(flow, onFetched){
  const prevOv = document.getElementById('qpbReflOv');
  const prevDlg = document.getElementById('qpbReflDlg');
  if(prevOv) prevOv.remove();
  if(prevDlg) prevDlg.remove();

  const target = String((flow && flow.host) || '') +
    (flow && flow.serverPort && String(flow.host || '').indexOf(':') < 0 && flow.serverPort !== 443 && flow.serverPort !== 80 ? ':' + flow.serverPort : '');
  const initProto = String((flow && flow.scheme) || '').toLowerCase() === 'http' ? 'grpc-h2c' : 'grpc';

  const ov = document.createElement('div');
  ov.className = 'overlay show';
  ov.id = 'qpbReflOv';
  const dlg = document.createElement('div');
  dlg.className = 'rpd qdec-modal show';
  dlg.id = 'qpbReflDlg';
  dlg.innerHTML = `<div class="rpd-head">
      <span>${esc(QI18N.t('dw.refl_dlg_title'))}</span>
      <span class="spacer"></span>
      <button class="qicon sm" type="button" id="qprClose" data-tip="${esc(QI18N.t('common.close'))}">${qSvg('ic_close')}</button>
    </div>
    <div class="rpd-body">
      <div class="rpd-row">
        <label class="rp-lbl" for="qprTarget">Target</label>
        <input class="finput rpd-in mono" id="qprTarget" value="${esc(target)}" placeholder="${esc(QI18N.t('grpc.target_ph'))}">
      </div>
      <div class="rpd-row">
        <label class="rp-lbl" for="qprProto">Protocol</label>
        <select data-qsel id="qprProto" class="rpd-in">
          <option value="grpc"${initProto === 'grpc' ? ' selected' : ''}>${esc(QI18N.t('grpc.proto_tls'))}</option>
          <option value="grpc-h2c"${initProto === 'grpc-h2c' ? ' selected' : ''}>${esc(QI18N.t('grpc.proto_h2c'))}</option>
        </select>
      </div>
      <div class="rpd-row qdec-chk-row">
        <label><input type="checkbox" id="qprInsecure" checked><span>${esc(QI18N.t('grpc.opt_insecure'))}</span></label>
        <label><input type="checkbox" id="qprProxy"><span>${esc(QI18N.t('grpc.opt_proxy'))}</span></label>
      </div>
      <div id="qprErr" class="qdec-err qdec-err-inline"></div>
    </div>
    <div class="rpd-foot">
      <span class="spacer"></span>
      <button class="btn sm" type="button" id="qprCancel">${esc(QI18N.t('common.cancel'))}</button>
      <button class="btn sm primary" type="button" id="qprOk">${esc(QI18N.t('dw.fetch_refl'))}</button>
    </div>`;
  document.body.appendChild(ov);
  document.body.appendChild(dlg);
  if(window.qsEnhance) qsEnhance(dlg);

  const close = () => {
    if(window.QMOTION && typeof QMOTION.leaveAndRemove === 'function'){
      QMOTION.leaveAndRemove(ov, 'dlg');
      QMOTION.leaveAndRemove(dlg, 'dlg');
    } else {
      ov.remove();
      dlg.remove();
    }
  };
  _qpbSyncLayerDialog('qpbReflDlg', 'qpbReflDlg', 'qpbReflOv', close);
  ov.onclick = () => { if(window.LAYER) LAYER.closeById('qpbReflDlg'); else close(); };
  dlg.querySelector('#qprClose').onclick = ov.onclick;
  dlg.querySelector('#qprCancel').onclick = ov.onclick;
  dlg.querySelector('#qprOk').onclick = async () => {
    const t = dlg.querySelector('#qprTarget').value.trim();
    if(!t){
      if(typeof toast === 'function') toast(QI18N.t('grpc.need_target'));
      return;
    }
    const okBtn = dlg.querySelector('#qprOk');
    const errEl = dlg.querySelector('#qprErr');
    if(errEl) errEl.textContent = '';
    if(okBtn){ okBtn.disabled = true; okBtn.textContent = QI18N.t('dw.refl_fetching'); }
    try{
      const r = await fetch('/api/proto/reflection/fetch', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          transport: {
            target: t,
            protocol: dlg.querySelector('#qprProto').value,
            insecureSkipVerify: !!dlg.querySelector('#qprInsecure').checked,
            useLocalProxy: !!dlg.querySelector('#qprProxy').checked,
            timeoutMs: 15000,
          },
        }),
      });
      const res = await r.json();
      if(!res || !res.ok){
        if(errEl) errEl.textContent = (res && res.error) || QI18N.t('pb.err_refl_failed');
        return;
      }
      if(typeof toast === 'function') toast(QI18N.t('grpc.refl_ok', { target: res.item.target, n: (res.item.services || []).length }));
      if(window.LAYER) LAYER.closeById('qpbReflDlg'); else close();
      if(typeof onFetched === 'function') onFetched();
    }catch(e){
      if(errEl) errEl.textContent = String(e && e.message || e);
    } finally {
      if(okBtn){ okBtn.disabled = false; okBtn.textContent = QI18N.t('dw.fetch_refl'); }
    }
  };
}

async function openProtoSchemaManager(onSaved){
  let data = { config: { importPaths: [], sources: [], rules: [] }, status: { fileCount: 0, messages: [], methods: [], errors: [] } };
  try{
    const r = await fetch('/api/proto/config');
    if(r.ok) data = await r.json();
  }catch(_){}
  const cfg = data.config || {};
  const st = data.status || {};
  const prevOv = document.getElementById('protoMgrOv');
  const prevDlg = document.getElementById('protoMgrDlg');
  if(prevOv) prevOv.remove();
  if(prevDlg) prevDlg.remove();

  const overlay = document.createElement('div');
  overlay.className = 'overlay show';
  overlay.id = 'protoMgrOv';
  const dlg = document.createElement('div');
  dlg.className = 'rpd show';
  dlg.id = 'protoMgrDlg';
  dlg.innerHTML = `<div class="rpd-head">
      <span>${esc(QI18N.t('dw.proto_mgr_title'))}</span>
      <span class="spacer"></span>
      <button class="btn sm" id="pmClose" type="button">${esc(QI18N.t('common.close'))}</button>
    </div>
    <div class="rpd-body">
      <div class="rpd-hint">
        ${esc(QI18N.t('dw.proto_status', { files: st.fileCount || 0, msgs: (st.messages||[]).length, methods: (st.methods||[]).length }))}
      </div>
      <div>
        <div class="rpd-hint u-mb4">${esc(QI18N.t('dw.proto_paths_lbl'))}</div>
        <textarea class="rpd-ta" id="pmSources" rows="4" spellcheck="false">${esc((cfg.sources || []).join('\n'))}</textarea>
      </div>
      <div>
        <div class="rpd-hint u-mb4">${esc(QI18N.t('dw.proto_imports_lbl'))}</div>
        <textarea class="rpd-ta" id="pmImports" rows="2" spellcheck="false">${esc((cfg.importPaths || []).join('\n'))}</textarea>
      </div>
      <div id="pmErr" class="qdec-err qdec-err-inline">${esc((st.errors || []).join('\n'))}</div>
    </div>
    <div class="rpd-foot">
      <span class="spacer"></span>
      <button class="btn sm" id="pmCancel" type="button">${esc(QI18N.t('common.cancel'))}</button>
      <button class="btn sm primary" id="pmSave" type="button">${esc(QI18N.t('dw.save_compile'))}</button>
    </div>`;
  document.body.appendChild(overlay);
  document.body.appendChild(dlg);
  const close = () => {
    if(window.QMOTION){
      QMOTION.leaveAndRemove(overlay, 'overlay');
      QMOTION.leaveAndRemove(dlg, 'dialog');
    }else{
      overlay.remove();
      dlg.remove();
    }
  };
  _qpbSyncLayerDialog('protoMgrDlg', 'protoMgrDlg', 'protoMgrOv', close);
  overlay.onclick = () => { if(window.LAYER) LAYER.closeById('protoMgrDlg'); else close(); };
  dlg.querySelector('#pmClose').onclick = () => { if(window.LAYER) LAYER.closeById('protoMgrDlg'); else close(); };
  dlg.querySelector('#pmCancel').onclick = () => { if(window.LAYER) LAYER.closeById('protoMgrDlg'); else close(); };
  dlg.querySelector('#pmSave').onclick = async () => {
    const splitLines = (v) => String(v || '').split(/\r?\n/).map(s => s.trim()).filter(Boolean);
    const nextCfg = Object.assign({}, cfg, {
      sources: splitLines(dlg.querySelector('#pmSources').value),
      importPaths: splitLines(dlg.querySelector('#pmImports').value),
    });
    const r = await fetch('/api/proto/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(nextCfg),
    });
    const res = await r.json();
    if(res.status && res.status.errors && res.status.errors.length){
      dlg.querySelector('#pmErr').textContent = res.status.errors.join('\n');
    } else {
      if(typeof toast === 'function') toast(QI18N.t('dw.compiled_n_proto', { n: (res.status && res.status.fileCount) || 0 }));
      if(window.LAYER) LAYER.closeById('protoMgrDlg'); else close();
      if(typeof onSaved === 'function') onSaved();
    }
  };
}

// Phase 4 F3：CBOR 服务端解码渲染
async function loadServerCBORDecode(boxId, flow, side){
  const el = document.getElementById(boxId);
  if(!el) return;
  try{
    const base = typeof flowApiBase === 'function' ? flowApiBase(flow.id, typeof flowSource === 'function' ? flowSource(flow) : '') : `/api/flow/${encodeURIComponent(flow.id)}`;
    const r = await fetch(`${base}/cbor?side=${encodeURIComponent(side || 'resp')}`);
    const d = await r.json();
    if(!document.body.contains(el)) return;
    if(!d.ok){
      el.innerHTML = `<div class="empty-hdr">${esc(QI18N.t('dw.cbor_fail', { msg: d.error || QI18N.t('fa.unknown_error') }))}</div>`;
      return;
    }
    const wrapped = isSideWrapped(side || 'resp');
    el.innerHTML = `<div class="det-note u-muted-pad6">${QI18N.t('dw.cbor_head_html')}</div>` +
      renderJSONView(JSON.stringify(d.value, null, 2), { wrap: wrapped });
  }catch(e){
    if(document.body.contains(el)) el.innerHTML = `<div class="empty-hdr">${esc(QI18N.t('dw.cbor_req_fail', { msg: String(e) }))}</div>`;
  }
}

// Phase 4 F1：DNS 结构化表格渲染（UDP:53 / TCP:53 / DoH）
async function loadServerDNSDecode(boxId, flow){
  const el = document.getElementById(boxId);
  if(!el) return;
  try{
    const base = typeof flowApiBase === 'function' ? flowApiBase(flow.id, typeof flowSource === 'function' ? flowSource(flow) : '') : `/api/flow/${encodeURIComponent(flow.id)}`;
    const r = await fetch(`${base}/dns`);
    const d = await r.json();
    if(!document.body.contains(el)) return;
    if(d.error && !d.query && !d.response){
      el.innerHTML = `<div class="empty-hdr">${esc(QI18N.t('dw.dns_fail', { msg: d.error }))}</div>`;
      return;
    }
    const renderSection = (title, rows) => {
      if(!rows || !rows.length) return '';
      const trs = rows.map(rec => `<tr>
        <td class="mono">${esc(rec.name)}</td>
        <td class="acc">${esc(rec.type)}</td>
        <td class="m">${esc(rec.class || 'IN')}</td>
        <td class="m">${rec.ttl != null ? rec.ttl + 's' : '-'}</td>
        <td class="mono">${esc(rec.data || '')}</td>
      </tr>`).join('');
      return `<div class="qdec-sec-hd">${esc(title)} (${rows.length})</div>
        <table class="qdec-table">
          <thead><tr>
            <th>Name</th><th>Type</th><th>Class</th><th>TTL</th><th>Data</th>
          </tr></thead><tbody>${trs}</tbody></table>`;
    };
    let html = `<div class="qdec-bar"><b>${esc(QI18N.t('dw.dns_packet'))}</b>${d.summary ? '<span class="qdec-meta">' + esc(d.summary) + '</span>' : ''}</div>`;
    const pkt = d.response || d.query;
    if(pkt){
      html += `<div class="qdec-frame-hd">ID: 0x${(pkt.id||0).toString(16)} · OpCode: ${esc(pkt.opCode||'QUERY')} · RCode: <b>${esc(pkt.rCode||'NOERROR')}</b></div>`;
      if(pkt.questions && pkt.questions.length){
        html += renderSection('Questions', pkt.questions.map(q => ({ name: q.name, type: q.type, class: q.class, ttl: null, data: '' })));
      }
      html += renderSection('Answers', pkt.answers);
      html += renderSection('Authorities', pkt.authorities);
      html += renderSection('Additionals', pkt.additionals);
    }
    el.innerHTML = html;
  }catch(e){
    if(document.body.contains(el)) el.innerHTML = `<div class="empty-hdr">${esc(QI18N.t('dw.dns_req_fail', { msg: String(e) }))}</div>`;
  }
}

// pbToPlain 把字段树压成普通对象，好交给 renderJSONView 复用现成的 JSON 折叠视图。
// 同字段号重复出现（repeated）时聚成数组 —— 与 protobuf 的实际语义一致。
function pbToPlain(fields){
  const o = {};
  fields.forEach(f => {
    let v;
    if(f.val.kind === 'bytes'){
      v = f.val.nested ? pbToPlain(f.val.nested)
        : (f.val.text !== '' ? f.val.text : { '$bytes': f.val.len, '$hex': f.val.hex });
    } else {
      v = f.val.value;
    }
    const k = String(f.field);
    if(o[k] === undefined) o[k] = v;
    else if(Array.isArray(o[k])) o[k].push(v);
    else o[k] = [o[k], v];
  });
  return o;
}

const REQ_VIEW_LABEL = { image:'Image', multiparts:'Multiparts', urlencode:'Urlencode', text:'Text', json:'JSON', hex:'Hex', get decoded(){ return QI18N.t('dbt.view_decoded'); } };

// 请求体可用的子视图
function reqBodyTabs(f){ return reqBodyPlan(f).views; }
// 当前应显示的子视图列表
function currentReqViews(f){
  if(state.reqTab === 'body') return reqBodyTabs(f);
  if(state.reqTab === 'raw')  return ['text','hex'];
  return [];
}
// 当前生效的子视图键（越界时回退到第一个）
function currentReqViewKey(f){
  const views = currentReqViews(f);
  if(!views.length) return '';
  const want = (state.reqTab === 'body') ? state.reqBodyView : state.reqRawView;
  if(views.includes(want)) return want;
  if(state.reqTab === 'body') state.reqBodyView = views[0];
  else state.reqRawView = views[0];
  return views[0];
}
function renderReqViewTabs(f){
  const dt = $('#reqSubTabs');
  if(!dt) return;
  const views = currentReqViews(f);
  const cur = currentReqViewKey(f);
  if(!views.length){ dt.innerHTML = ''; dt.style.display = 'none'; return; }
  dt.innerHTML = views.map(v =>
    `<div class="det-tab ${cur===v?'active':''}" data-rv="${v}">${REQ_VIEW_LABEL[v] || v}</div>`).join('');
  dt.style.display = 'flex';
  syncViewTabList(dt, '.det-tab', QI18N.t('dw.req_content_view'), 'reqBody');
}

// 同步「请求面板」头部（子标签、方法徽章、子视图条、工具按钮）
function syncReqChrome(f){
  const head = $('#reqHead');
  syncLabelBadges('req', f);
  // 「请求体」→ 含图片 multipart 只有 Multiparts；可解析表单 Urlencode+Text+Hex；其余 Text+Hex
  // 「原始」 → 只有 Text + Hex
  renderReqViewTabs(f);
  // 工具条显隐：
  // 复制 —— 「原始 / 请求头 / 请求体」都可用（内容按当前 tab 走）
  // 下载 —— **只在「原始」**（原先也在「请求体」，本轮收窄）
  // 查找 / 折行 —— 只在代码类视图（「原始」「请求体」）；请求头页签有自己的标题行工具组
  const rt = state.reqTab;
  const rImg = (rt === 'body' && currentReqViewKey(f) === 'image');
  const reqToolDisp = (id, on) => { const el = $(id); if(el) el.style.display = on ? '' : 'none'; };
  const codeView = (rt === 'raw' || rt === 'body');
  const ia = $('#reqImgActs');
  if(ia) ia.innerHTML = rImg ? IMG_ACTS_HTML : '';
  reqToolDisp('#reqFind', codeView && !rImg);
  reqToolDisp('#reqWrapBtn', codeView && !rImg);
  reqToolDisp('#reqCopy', rImg || rt === 'raw' || rt === 'headers' || rt === 'body');
  const cpBtn = $('#reqCopy');
  if(cpBtn) { if(rImg) QI18N.setTip(cpBtn, 'df.copy_image'); else QI18N.setTip(cpBtn, 'common.copy'); }
  reqToolDisp('#reqDown', rt === 'raw');
  const detTools = head.querySelector('.det-tools');
  if(detTools) detTools.style.display = (rt === 'raw' || rt === 'headers' || rt === 'body') ? '' : 'none';
  // （需求）：换会话/切页签时，临时「只放查找条」态一律退场（见 toggleFind）
  state.reqFindOnly = false;
  // 整栏显隐 + 查找条显隐统一在这里算（原来无条件 display:flex，空页签会留一条空灰栏）
  updateReqBarVis();
  // ：正文状态条只在「请求体」页签露脸（内容由 renderDetailStatus 填好）
  const _rbs = $('#reqBodyStatus');
  if(_rbs) _rbs.classList.toggle('show', state.reqTab === 'body' && _rbs.getAttribute('data-on') === '1');
  $('#reqWrapBtn').classList.toggle('on', isSideWrapped('req'));
}

// （需求1/需求2）：请求面板操作栏整栏显隐 + 临时「只放查找条」形态。
// 显隐判据 = 该页签有子视图页签（Text/Hex…）或查找条展开中；
// 「请求头」页签整条隐藏 —— 内容区自带的「请求头列表」标题行才是它的操作行
// （查找/换行/表格模式/JSON/排序/复制，见 renderReqHeaders）。
// 临时形态只在「本无可操作项」的页签上由 Ctrl+F 或查找键触发（toggleFind 置 state.reqFindOnly）。
function updateReqBarVis(){
  const head = $('#reqHead');
  if(!head) return;
  const rt = state.reqTab;
  const codeView = (rt === 'raw' || rt === 'body');
  const hideByTab = (rt === 'headers');
  const findShow = codeView ? !!state.reqFindOpen : !!state.reqFindOnly;
  const findBar = $('#reqFindBar');
  if(findBar) findBar.classList.toggle('show', findShow && !hideByTab);
  const hasTabs = !!head.querySelector('#reqSubTabs .det-tab');
  head.classList.toggle('find-only', !hideByTab && !hasTabs && findShow);
  head.style.display = (!hideByTab && (hasTabs || findShow)) ? 'flex' : 'none';
}

// 同步「响应面板」头部（子标签、协议+状态徽章、JSON/Raw/Hex 视图条、工具按钮）
function syncRespChrome(f){
  syncLabelBadges('resp', f);
  // 子视图行 = 工具行：原始 / 响应头 / 响应体 时显示（承载查找·折行·复制·下载 + 图片操作）；
  // 子视图标签只在「响应体」页签渲染 —— 其余页签 currentRespViews 为空，renderRespViewTabs 只负责清空。
  const viewBar = $('#respViewBar');
  const showViewBar = (state.respTab === 'raw' || state.respTab === 'body');   // ：响应头与请求头同口径，工具只用内容行那一套
  // （需求）：切到非三档页签时查找框随栏一起退场（否则会留下一条只有输入框的栏）
  // ：退场时连状态一起重置，否则下一次 Ctrl+F 会被当成「关闭」而失效。
  if(!showViewBar && state.respFindOpen){
    state.respFindOpen = false;
    const rb0 = $('#respFindBar');
    if(rb0) rb0.classList.remove('show');
    clearSearchHighlight();
  }
  renderRespViewTabs(f);
  updateRespBarVis();
  // 工具条显隐：
  // 复制 —— 「原始 / 响应头 / 响应体」可用，但**图片视图不给复制**（图片没有文本形式，
  // 用户定板「不可复制，只有保存功能」）
  // 下载 —— 只在「原始」；图片视图是例外（保存图片是它唯一的出口）
  const rTab = state.respTab;   // 注意：本函数上面已有 const st = $('#respStatus')，别重名
  const rView = (rTab === 'body') ? currentRespViewKey(f) : '';
  const rImg = (rView === 'image');
  const ia = $('#respImgActs');
  if(ia) ia.innerHTML = rImg ? IMG_ACTS_HTML : '';
  const respToolDisp = (id, on) => { const el = $(id); if(el) el.style.display = on ? '' : 'none'; };
  const rCodeView = (rTab === 'raw' || rTab === 'body');
  respToolDisp('#respFind', rCodeView);
  respToolDisp('#respWrapBtn', rCodeView);
  // 图片视图也显示复制键—— 它复制的是**图片本身**，不是文本
  respToolDisp('#respCopy', rTab === 'raw' || rTab === 'headers' || rTab === 'body');
  const cpBtn = $('#respCopy');
  if(cpBtn) { if(rImg) QI18N.setTip(cpBtn, 'df.copy_image'); else QI18N.setTip(cpBtn, 'common.copy'); }
  // 本轮：图片视图的「保存」已在图片查看器内（.img-bar），这里不再重复给下载键。
  respToolDisp('#respDown', rTab === 'raw');
  // ：正文状态条只在「响应体」页签露脸（内容由 renderDetailStatus 填好）
  const _rbs = $('#respBodyStatus');
  if(_rbs) _rbs.classList.toggle('show', state.respTab === 'body' && _rbs.getAttribute('data-on') === '1');
  $('#respWrapBtn').classList.toggle('on', isSideWrapped('resp'));
}

// （需求1/需求2）：响应栏整栏显隐 + 临时「只放查找框」形态。
// 显隐判据 = 三档页签（原始/响应头/响应体）或查找框展开；
// 非三档页签（控制台/备注/拦截器/Set-Cookie/尾部/WS/SSE/早期提示）上按 Ctrl+F 时临时只放查找框。
function updateRespBarVis(){
  const bar = $('#respViewBar');
  if(!bar) return;
  const rt = state.respTab;
  const baseShow = (rt === 'raw' || rt === 'body');   // ：响应头页签不再有上方重复工具行
  const fb = $('#respFindBar');
  const searchOn = !!(fb && fb.classList.contains('show'));
  bar.classList.toggle('find-only', !baseShow && searchOn);
  bar.style.display = (baseShow || searchOn) ? 'flex' : 'none';
}

// （需求5）：记住「当前详情展示的是哪一条会话」，用于在**换会话**时
// 重置请求体子视图（见下方 state.reqBodyView = '' 处）。
let _detailViewFlowId = null;
