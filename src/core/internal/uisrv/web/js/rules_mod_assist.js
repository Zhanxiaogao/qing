// ---------- 局部修改「修改助手」（修改请求 / 修改响应共用）----------
// 设计要点：
// 1. 解析与试算 100% 走后端同源 API（/api/rewrite/modify/inspect、/preview、/recent），
//    直接复用 Go 内核 rewrite_modes.go 的修改引擎，保证所见即所得；
// 2. 支持独立桌面子窗（/modassist）与页内兜底弹窗双形态，通过 BroadcastChannel + localStorage
//    与重写详情窗实时双向联动；
// 3. 左栏「抓包源 + 分部位浏览（参数 / 头部 / 正文 JSON 树）」，右栏「快捷生成规则 + 实时前后 Diff 试算」。
(function(){
  const MA_CTX_KEY = 'qing.modassist.ctx';
  const MA_CMD_KEY = 'qing.modassist.cmd';
  const MA_ACK_KEY = 'qing.modassist.ack';
  const MA_LAYOUT_KEY = 'qing.modassist.layout';
  const MA_CH_NAME = 'qing-mod-assist';
  const MA_HOST_SID = 'ma-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 7);

  const MA_FMT_LABEL = {
    flow: '抓包样本',
    http: 'HTTP 报文',
    json: 'JSON 正文',
    form: '表单正文',
    query: 'URL 参数',
    headers: '头部列表',
    text: '纯文本',
    empty: '未载入样本',
  };

  function maIco(name, fb){
    return typeof qSvg === 'function' ? qSvg(name) : (fb || '');
  }
  const MA_ICONS = {
    search: () => maIco('ui_search', ''),
    sortNone: () => maIco('ic_action_sort', ''),
    sortAsc: () => maIco('ic_action_sort_up', ''),
    sortDesc: () => maIco('ic_action_sort_down', ''),
    copy: () => maIco('ic_action_copy', ''),
    json: () => maIco('ic_code_json', ''),
    text: () => maIco('ic_editor_text', ''),
    wrap: () => maIco('ic_action_word_wrap', ''),
    path: () => maIco('ic_action_locate', ''),
    chevronDown: () => maIco('ui_chevron_down', '▾'),
  };

  function maCopyText(text, okMsg){ return qCopyText(text, okMsg || '已复制'); }

  let maChannel = null;
  function getMaChannel(){
    if(maChannel) return maChannel;
    try{ if(typeof BroadcastChannel === 'function') maChannel = new BroadcastChannel(MA_CH_NAME); }catch(e){}
    return maChannel;
  }
  function postMaMsg(msg){
    try{ const ch = getMaChannel(); if(ch) ch.postMessage(msg); }catch(e){}
    try{
      if(msg.type === 'ctx') localStorage.setItem(MA_CTX_KEY, JSON.stringify(msg));
      else if(msg.type === 'cmd') localStorage.setItem(MA_CMD_KEY, JSON.stringify(msg));
      else if(msg.type === 'ack') localStorage.setItem(MA_ACK_KEY, JSON.stringify(msg));
    }catch(e){}
  }
  function readStoredCtx(){
    try{
      const raw = localStorage.getItem(MA_CTX_KEY);
      if(raw) return JSON.parse(raw);
    }catch(e){}
    return null;
  }
  function readLayoutPref(){
    try{
      const raw = localStorage.getItem(MA_LAYOUT_KEY);
      if(raw){
        const obj = JSON.parse(raw);
        if(obj && typeof obj === 'object') return obj;
      }
    }catch(e){}
    return {};
  }
  function saveLayoutPref(patch){
    try{
      const cur = readLayoutPref();
      localStorage.setItem(MA_LAYOUT_KEY, JSON.stringify(Object.assign(cur, patch || {})));
    }catch(e){}
  }

  const st = {
    open: false,
    standalone: false,
    hostSid: '',
    remoteCtx: null,    // { sid, reType, ruleName, ruleUrl, ruleMethod, wildcard, mods }
    flowId: '',
    rawMode: false,
    raw: '',
    rawType: 'auto',
    recentFlows: [],
    recentKw: '',
    searchByTab: { query: '', header: '', body: '' },
    kvSort: { query: 'none', header: 'none' },
    activeTab: 'query', // query | header | body
    bodyView: 'tree',   // tree | json
    formView: 'group',  // group | raw
    bodyWrap: true,
    treeDefaultDepth: 2,
    inspectData: null,
    previewData: null,
    selected: null,     // { scope, key, field, path, wildPath, useWild, value, valueType, isForm, isFormJSON }
    builder: {
      action: 'set',
      field: '',
      key: '',
      value: '',
      valueType: 'string',
      createMissing: true,
      pattern: '',
      replace: '',
      regex: false,
      caseSensitive: false,
    },
    appliedCount: 0,
    collapsedNodes: {},
    collapsedFormGroups: {},
    diffContext: false,
    hitsExpanded: false,
    inspectTimer: 0,
    previewTimer: 0,
    recentTimer: 0,
    reqSeq: 0,
    prevSeq: 0,
    pendingAcks: {},
    hostBridgeBound: false,
    hostSyncTimer: 0,
    handledCmdIds: {},
  };

  function isStandaloneWin(){
    return st.standalone || (typeof MOD_ASSIST_WIN !== 'undefined' && MOD_ASSIST_WIN);
  }
  function getRuleCtx(){
    if(isStandaloneWin() && st.remoteCtx){
      return {
        reType: st.remoteCtx.reType || 'modifyRequest',
        ruleName: String(st.remoteCtx.ruleName || '').trim(),
        ruleUrl: String(st.remoteCtx.ruleUrl || '').trim(),
        ruleMethod: String(st.remoteCtx.ruleMethod || '').trim(),
        wildcard: st.remoteCtx.wildcard !== false,
        preferredFlowId: String(st.remoteCtx.preferredFlowId || '').trim(),
        mods: Array.isArray(st.remoteCtx.mods) ? st.remoteCtx.mods : [],
      };
    }
    return {
      reType: (typeof reType === 'string' && isModifyType(reType)) ? reType : 'modifyRequest',
      ruleName: String(($('#reName') && $('#reName').value) || '').trim(),
      ruleUrl: String(($('#reUrl') && $('#reUrl').value) || '').trim(),
      ruleMethod: String(($('#reMethodSel') && $('#reMethodSel').value) || '').trim(),
      wildcard: !($('#reWildcard') && !$('#reWildcard').checked),
      preferredFlowId: String(window.__rePresetFlowId || '').trim(),
      mods: (typeof reDraft === 'object' && Array.isArray(reDraft.mods))
        ? reDraft.mods.filter(m => m && (typeof rePartOn !== 'function' || rePartOn(m.scope))) : [],
    };
  }
  function currentSide(){
    return getRuleCtx().reType === 'modifyResponse' ? 'response' : 'request';
  }
  function allowedTabs(){
    return currentSide() === 'request'
      ? [['query', '参数'], ['header', '请求头'], ['body', '请求体']]
      : [['header', '响应头'], ['body', '响应体']];
  }

  // ---- 宿主与独立窗桥接 ----
  function buildHostCtxMsg(){
    return {
      type: 'ctx',
      ts: Date.now(),
      sid: MA_HOST_SID,
      reType: (typeof reType === 'string' && isModifyType(reType)) ? reType : 'modifyRequest',
      ruleName: String(($('#reName') && $('#reName').value) || '').trim(),
      ruleUrl: String(($('#reUrl') && $('#reUrl').value) || '').trim(),
      ruleMethod: String(($('#reMethodSel') && $('#reMethodSel').value) || '').trim(),
      wildcard: !($('#reWildcard') && !$('#reWildcard').checked),
      preferredFlowId: String(window.__rePresetFlowId || '').trim(),
      mods: (typeof reDraft === 'object' && Array.isArray(reDraft.mods))
        ? reDraft.mods
            .filter(m => m && (typeof rePartOn !== 'function' || rePartOn(m.scope)))
            .map(m => Object.assign({}, m))
        : [],
    };
  }
  function pushHostCtx(){
    if(isStandaloneWin()) return;
    postMaMsg(buildHostCtxMsg());
  }
  function scheduleHostCtxPush(){
    if(isStandaloneWin()) return;
    clearTimeout(st.hostSyncTimer);
    st.hostSyncTimer = setTimeout(() => {
      pushHostCtx();
      if(st.open) schedulePreview();
    }, 100);
  }
  function applyOpToHost(op){
    if(!op || !op.scope || !op.action) return { ok: false, msg: '无效的修改操作' };
    if(typeof isModifyType === 'function' && !isModifyType(reType)){
      return { ok: false, msg: '当前重写详情窗不处于修改请求/修改响应模式' };
    }
    if(!Array.isArray(reDraft.mods)) reDraft.mods = [];
    let autoEnabled = false;
    if(typeof rePartOn === 'function' && typeof setRePartOn === 'function' && !rePartOn(op.scope)){
      setRePartOn(op.scope, true);
      autoEnabled = true;
    }
    reDraft.mods.push(Object.assign({ enabled: true }, op));
    if(typeof currentEditorTarget === 'function' && currentEditorTarget() !== op.scope){
      if(typeof setEditorTabs === 'function') setEditorTabs(op.scope);
    }
    if(typeof renderRePane === 'function') renderRePane();
    if(typeof notifyModChanged === 'function') notifyModChanged();
    const summary = typeof modOpSummary === 'function' ? modOpSummary(op) : (op.scope + '/' + op.action);
    if(autoEnabled){
      const sideLabel = reType === 'modifyResponse' ? '响应' : '请求';
      const scopeName = op.scope === 'query' ? '参数' : op.scope === 'header' ? (sideLabel + '头') : (sideLabel + '体');
      return { ok: true, msg: '已自动启用「' + scopeName + '」并推送：' + summary };
    }
    return { ok: true, msg: '已推送：' + summary };
  }
  function handleHostIncomingCmd(msg){
    if(!msg || msg.type !== 'cmd' || msg.sid !== MA_HOST_SID || !msg.reqId) return;
    if(st.handledCmdIds[msg.reqId]) return;
    st.handledCmdIds[msg.reqId] = 1;
    if(msg.action === 'ping'){
      pushHostCtx();
      return;
    }
    let res = { ok: false, msg: '' };
    if(msg.action === 'addOp'){
      res = applyOpToHost(msg.op);
    }
    const latest = buildHostCtxMsg();
    postMaMsg({
      type: 'ack',
      ts: Date.now(),
      sid: MA_HOST_SID,
      reqId: msg.reqId,
      ok: res.ok,
      msg: res.msg,
      mods: latest.mods,
    });
    if(res.ok) toast(res.msg);
  }
  function ensureHostBridge(){
    if(st.hostBridgeBound || isStandaloneWin()) return;
    st.hostBridgeBound = true;
    const ch = getMaChannel();
    if(ch) ch.addEventListener('message', (e) => handleHostIncomingCmd(e.data));
    window.addEventListener('storage', (e) => {
      if(e.key !== MA_CMD_KEY || !e.newValue) return;
      try{ handleHostIncomingCmd(JSON.parse(e.newValue)); }catch(err){}
    });
    const dlg = $('#reDlg');
    if(dlg){
      dlg.addEventListener('input', scheduleHostCtxPush, true);
      dlg.addEventListener('change', scheduleHostCtxPush, true);
    }
  }
  function sendRemoteCmd(action, payload, onAck, onTimeout){
    const sid = st.hostSid || (st.remoteCtx && st.remoteCtx.sid) || '';
    if(!sid){ if(onTimeout) onTimeout(); return; }
    const reqId = 'ma-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 7);
    const timer = setTimeout(() => {
      delete st.pendingAcks[reqId];
      if(onTimeout) onTimeout();
    }, 650);
    st.pendingAcks[reqId] = { timer, onAck, onTimeout };
    postMaMsg(Object.assign({ type: 'cmd', ts: Date.now(), sid, reqId, action }, payload || {}));
  }
  function handleStandaloneMsg(msg){
    if(!msg || !isStandaloneWin()) return;
    if(msg.type === 'ctx'){
      const prevSid = st.hostSid;
      const prevUrl = st.remoteCtx ? st.remoteCtx.ruleUrl : '';
      const prevType = st.remoteCtx ? st.remoteCtx.reType : '';
      const prevPref = st.remoteCtx ? (st.remoteCtx.preferredFlowId || '') : '';
      st.hostSid = msg.sid || st.hostSid;
      st.remoteCtx = msg;
      syncHeaderMeta();
      if(prevType !== msg.reType){
        const tabs = allowedTabs();
        if(!tabs.some(([t]) => t === st.activeTab)) st.activeTab = tabs[0][0];
        renderTabsSeg(false);
        runInspect();
      }
      if(msg.preferredFlowId && msg.preferredFlowId !== prevPref && !st.raw){
        st.flowId = msg.preferredFlowId;
        loadRecentFlows(false);
        runInspect();
      } else if(prevSid !== st.hostSid || prevUrl !== msg.ruleUrl){
        loadRecentFlows(!st.raw && !st.flowId);
      }
      schedulePreview();
      return;
    }
    if(msg.type === 'ack' && msg.reqId && st.pendingAcks[msg.reqId]){
      const p = st.pendingAcks[msg.reqId];
      clearTimeout(p.timer);
      delete st.pendingAcks[msg.reqId];
      if(Array.isArray(msg.mods)){
        if(!st.remoteCtx) st.remoteCtx = { sid: msg.sid || st.hostSid };
        st.remoteCtx.mods = msg.mods;
        schedulePreview();
      }
      if(p.onAck) p.onAck(msg);
    }
  }

  function syncHeaderMeta(){
    const ctx = getRuleCtx();
    const sideText = ctx.reType === 'modifyResponse' ? '修改响应' : '修改请求';
    const side = $('#maSideTag');
    if(side) side.textContent = sideText;
    if(isStandaloneWin()){
      const rn = ctx.ruleName ? (' · ' + ctx.ruleName) : '';
      const titleEl = document.querySelector('#childTitleBar .ctb-title');
      if(titleEl) titleEl.textContent = '修改助手（' + sideText + '）' + rn;
    }
  }

  function bumpApplied(delta){
    st.appliedCount = Math.max(0, st.appliedCount + (delta || 0));
    const b = $('#maAppliedBadge');
    if(b){
      b.textContent = '已推送 ' + st.appliedCount + ' 条';
      b.hidden = st.appliedCount === 0;
    }
  }

  // ---- DOM 构建（复用 .rpd / .da-dlg / .qseg / .btn / QSEL / QSEARCH） ----
  function ensureModAssistDlg(){
    if($('#reModAssistDlg')) return;
    const ov = document.createElement('div');
    ov.id = 'reModAssistOv';
    ov.className = 'overlay';
    ov.onclick = closeModifyAssist;

    const d = document.createElement('div');
    d.id = 'reModAssistDlg';
    d.className = 'rpd da-dlg ma-dlg';
    d.innerHTML = ''
      + '<div class="rpd-head da-head">'
      +   '<span class="da-title">修改助手</span>'
      +   '<span class="da-side-tag" id="maSideTag">修改请求</span>'
      +   '<span class="da-applied-badge" id="maAppliedBadge" hidden>已推送 0 条</span>'
      +   '<span class="spacer"></span>'
      +   '<button class="btn sm" id="maCloseX" type="button">关闭</button>'
      + '</div>'
      + '<div class="da-topbar ma-topbar">'
      +   '<div class="da-flow-pick">'
      +     '<label class="da-lbl">抓包样本</label>'
      +     '<select data-qsel class="re-type da-flow-sel" id="maFlowSel"></select>'
      +     '<div class="da-kw-wrap">'
      +       '<input class="re-input da-flow-kw" id="maFlowKw" data-qsearch placeholder="筛选最近抓包..." spellcheck="false">'
      +     '</div>'
      +     '<button class="btn sm da-btn-nowrap" id="maRefreshBtn" type="button" title="刷新最近抓包列表">刷新</button>'
      +     '<button class="btn sm da-btn-nowrap" id="maRawToggle" type="button" title="粘贴原始 HTTP / JSON / Query / Headers 样本">粘贴报文</button>'
      +   '</div>'
      +   '<div class="ma-raw-box" id="maRawBox" hidden>'
      +     '<div class="ma-raw-hd">'
      +       '<span>粘贴原始报文（自动识别 HTTP、JSON、表单正文、Query、Headers）</span>'
      +       '<div class="ma-raw-hd-acts">'
      +         '<select data-qsel class="re-type ma-raw-type" id="maRawType">'
      +           '<option value="auto" selected>自动识别</option>'
      +           '<option value="form">表单正文</option>'
      +           '<option value="http">HTTP 报文</option>'
      +           '<option value="json">JSON 正文</option>'
      +           '<option value="query">URL 参数</option>'
      +           '<option value="headers">请求/响应头</option>'
      +           '<option value="text">纯文本</option>'
      +         '</select>'
      +         '<button class="btn sm" id="maRawClear" type="button">清空</button>'
      +       '</div>'
      +     '</div>'
      +     '<textarea class="re-input ma-raw-ta" id="maRawTa" rows="4" placeholder="粘贴 HTTP 报文、JSON 正文、app_id=10002&data=%7B... 或 Header: Value ..." spellcheck="false"></textarea>'
      +   '</div>'
      + '</div>'
      + '<div class="da-main ma-main" id="maMain">'
      +   '<div class="da-left ma-left" id="maLeftPane">'
      +     '<div class="det-head ma-det-head">'
      +       '<div class="det-tabs" id="maTabSeg"></div>'
      +       '<div class="det-badges ma-head-tools" id="maHeadTools">'
      +         '<span class="da-fmt-tag" id="maFmtTag">未载入样本</span>'
      +       '</div>'
      +     '</div>'
      +     '<div class="ma-browser" id="maBrowser"></div>'
      +   '</div>'
      +   '<div class="ma-split-x" id="maSplitX" title="拖拽调整左右分栏宽度，双击恢复默认"></div>'
      +   '<div class="da-right ma-right" id="maRightPane">'
      +     '<div class="da-sec ma-builder-sec" id="maBuilderSec">'
      +       '<div class="da-sec-h">'
      +         '<span>快捷生成修改规则</span>'
      +         '<span class="da-type-tag" id="maSelTag">点选左侧字段自动填入</span>'
      +       '</div>'
      +       '<div class="ma-builder-body" id="maBuilderBody"></div>'
      +       '<div class="ma-builder-foot">'
      +         '<div class="ma-builder-foot-left" id="maBuilderFootLeft"><span class="ma-builder-hint">点选左侧字段后推送，自动刷新下方 Diff</span></div>'
      +         '<span class="spacer"></span>'
      +         '<button class="btn sm primary da-btn-nowrap" id="maPushBtn" type="button" title="推送后自动写入重写详情并刷新下方 Diff">推送到重写详情</button>'
      +       '</div>'
      +     '</div>'
      +     '<div class="ma-split-y" id="maSplitY" title="拖拽调整上下区域高度，双击恢复自适应"></div>'
      +     '<div class="da-sec ma-diff-sec" id="maDiffSec">'
      +       '<div class="da-sec-h ma-diff-head">'
      +         '<span>实时 Diff 试算</span>'
      +         '<div class="ma-diff-tools">'
      +           '<button type="button" class="ma-diff-tbtn" id="maDiffCtxBtn" title="切换仅看变更 / 带 2 行上下文">带上下文</button>'
      +           '<button type="button" class="ma-diff-tbtn" id="maDiffCopyBtn" title="复制修改后的报文" hidden>复制修改后</button>'
      +           '<button type="button" class="ma-hit-pill tabular-nums" id="maHitPill" title="点击展开或收起各条规则命中明细">等待试算</button>'
      +         '</div>'
      +       '</div>'
      +       '<div class="ma-hits-panel" id="maHitsPanel" hidden></div>'
      +       '<div class="ma-diff-body" id="maDiffBody"></div>'
      +     '</div>'
      +   '</div>'
      + '</div>';

    document.body.appendChild(ov);
    document.body.appendChild(d);
    if(typeof qsEnhance === 'function') qsEnhance(d);
    if(typeof QSEARCH !== 'undefined' && QSEARCH.enhance) QSEARCH.enhance(d);

    d.querySelector('#maCloseX').onclick = closeModifyAssist;
    d.querySelector('#maRefreshBtn').onclick = () => loadRecentFlows(false);
    d.querySelector('#maRawToggle').onclick = () => {
      st.rawMode = !st.rawMode;
      const box = $('#maRawBox');
      if(box) box.hidden = !st.rawMode;
      const btn = $('#maRawToggle');
      if(btn) btn.classList.toggle('primary', st.rawMode);
      if(st.rawMode){
        st.flowId = '';
        const sel = $('#maFlowSel'); if(sel) sel.value = '';
        const ta = $('#maRawTa'); if(ta) ta.focus();
      }
      scheduleInspect();
    };
    d.querySelector('#maRawClear').onclick = () => {
      st.raw = '';
      const ta = $('#maRawTa'); if(ta) ta.value = '';
      scheduleInspect();
    };
    d.querySelector('#maRawTa').oninput = (e) => {
      st.raw = e.target.value;
      st.flowId = '';
      scheduleInspect();
    };
    const rawTypeSel = d.querySelector('#maRawType');
    if(rawTypeSel){
      rawTypeSel.onchange = (e) => {
        st.rawType = e.target.value || 'auto';
        if(st.rawMode) scheduleInspect();
      };
    }
    d.querySelector('#maFlowSel').onchange = (e) => {
      st.flowId = e.target.value;
      if(st.flowId){
        st.rawMode = false;
        const box = $('#maRawBox'); if(box) box.hidden = true;
        const btn = $('#maRawToggle'); if(btn) btn.classList.remove('primary');
      }
      runInspect();
    };
    d.querySelector('#maFlowKw').oninput = (e) => {
      st.recentKw = e.target.value;
      clearTimeout(st.recentTimer);
      st.recentTimer = setTimeout(() => loadRecentFlows(false), 200);
    };
    d.querySelector('#maPushBtn').onclick = pushBuiltOp;
    d.querySelector('#maDiffCtxBtn').onclick = () => {
      st.diffContext = !st.diffContext;
      saveLayoutPref({ diffContext: st.diffContext });
      renderPreviewDiff();
    };
    d.querySelector('#maDiffCopyBtn').onclick = copyPreviewAfter;
    d.querySelector('#maHitPill').onclick = () => {
      const p = st.previewData;
      if(!p || !p.ok || !Array.isArray(p.opHits) || !p.opHits.length) return;
      st.hitsExpanded = !st.hitsExpanded;
      renderHitsPanel();
    };
    initSplitters(d);

    document.addEventListener('keydown', (e) => {
      if(e.key !== 'Escape') return;
      if(isStandaloneWin()) return;
      const dlg = $('#reModAssistDlg');
      if(!dlg || !dlg.classList.contains('show')) return;
      if(typeof LAYER !== 'undefined' && LAYER.hasOpen && LAYER.hasOpen()) return;
      e.preventDefault();
      e.stopPropagation();
      closeModifyAssist();
    }, true);
  }

  function initSplitters(d){
    const main = d.querySelector('#maMain');
    const leftPane = d.querySelector('#maLeftPane');
    const splitX = d.querySelector('#maSplitX');
    const rightPane = d.querySelector('#maRightPane');
    const builderSec = d.querySelector('#maBuilderSec');
    const splitY = d.querySelector('#maSplitY');
    const pref = readLayoutPref();

    if(typeof pref.diffContext === 'boolean') st.diffContext = pref.diffContext;

    const applyLeftPct = (pct) => {
      if(!main) return 50;
      const clamped = Math.max(28, Math.min(72, Number(pct) || 50));
      main.style.setProperty('--ma-left-pct', clamped + '%');
      return clamped;
    };
    const applyBuilderH = (h) => {
      if(!builderSec || !rightPane) return;
      const n = Number(h) || 0;
      if(n > 0){
        rightPane.style.setProperty('--ma-builder-h', Math.round(n) + 'px');
        builderSec.classList.add('is-sized');
      } else {
        rightPane.style.removeProperty('--ma-builder-h');
        builderSec.classList.remove('is-sized');
      }
    };

    if(pref.leftPct) applyLeftPct(pref.leftPct);
    if(pref.builderH) applyBuilderH(pref.builderH);

    if(splitX && main && leftPane){
      splitX.addEventListener('pointerdown', (e) => {
        if(e.button !== 0) return;
        e.preventDefault();
        splitX.classList.add('dragging');
        document.body.classList.add('ma-resizing-x');
        const rect = main.getBoundingClientRect();
        let lastPct = pref.leftPct || 50;
        const onMove = (ev) => {
          if(rect.width <= 0) return;
          const pct = ((ev.clientX - rect.left) / rect.width) * 100;
          lastPct = applyLeftPct(pct);
        };
        const onUp = () => {
          splitX.classList.remove('dragging');
          document.body.classList.remove('ma-resizing-x');
          window.removeEventListener('pointermove', onMove);
          window.removeEventListener('pointerup', onUp);
          saveLayoutPref({ leftPct: Math.round(lastPct * 10) / 10 });
        };
        window.addEventListener('pointermove', onMove);
        window.addEventListener('pointerup', onUp);
      });
      splitX.addEventListener('dblclick', () => {
        applyLeftPct(50);
        saveLayoutPref({ leftPct: 50 });
      });
    }

    if(splitY && rightPane && builderSec){
      splitY.addEventListener('pointerdown', (e) => {
        if(e.button !== 0) return;
        e.preventDefault();
        splitY.classList.add('dragging');
        document.body.classList.add('ma-resizing-y');
        const rect = rightPane.getBoundingClientRect();
        let lastH = builderSec.getBoundingClientRect().height;
        const onMove = (ev) => {
          const maxH = Math.max(140, rect.height - 150);
          const h = Math.max(108, Math.min(maxH, ev.clientY - rect.top));
          lastH = h;
          applyBuilderH(h);
        };
        const onUp = () => {
          splitY.classList.remove('dragging');
          document.body.classList.remove('ma-resizing-y');
          window.removeEventListener('pointermove', onMove);
          window.removeEventListener('pointerup', onUp);
          saveLayoutPref({ builderH: Math.round(lastH) });
        };
        window.addEventListener('pointermove', onMove);
        window.addEventListener('pointerup', onUp);
      });
      splitY.addEventListener('dblclick', () => {
        applyBuilderH(0);
        saveLayoutPref({ builderH: 0 });
      });
    }
  }

  function tabCountOf(tab){
    const d = st.inspectData;
    if(!d || !d.ok || d.detectedFormat === 'empty') return null;
    if(tab === 'query') return Array.isArray(d.query) ? d.query.length : 0;
    if(tab === 'header') return Array.isArray(d.headers) ? d.headers.length : 0;
    return null;
  }

  function renderTabsSeg(animate){
    const seg = $('#maTabSeg');
    if(!seg) return;
    const tabs = allowedTabs();
    if(!tabs.some(([t]) => t === st.activeTab)) st.activeTab = tabs[0][0];
    seg.innerHTML = tabs.map(([t, l]) => {
      const cnt = tabCountOf(t);
      const cntHtml = cnt != null ? `<span class="ma-tab-cnt">${cnt}</span>` : '';
      return `<button class="det-tab${st.activeTab === t ? ' active' : ''}" type="button" data-tab="${t}">${l}${cntHtml}</button>`;
    }).join('');
    seg.querySelectorAll('.det-tab').forEach(btn => {
      btn.onclick = () => {
        const next = btn.dataset.tab;
        if(next === st.activeTab) return;
        st.activeTab = next;
        seg.querySelectorAll('.det-tab').forEach(b => b.classList.toggle('active', b.dataset.tab === next));
        if(typeof syncTabIndicator === 'function'){
          syncTabIndicator(seg, { variant: 'det', activeSel: '.det-tab.active', keyAttr: 'data-tab', animate: true });
        }
        renderBrowser();
      };
    });
    if(typeof syncTabIndicator === 'function'){
      syncTabIndicator(seg, { variant: 'det', activeSel: '.det-tab.active', keyAttr: 'data-tab', animate: !!animate });
    }
  }

  // ---- 最近抓包加载 ----
  async function loadRecentFlows(autoPick){
    const ctx = getRuleCtx();
    const qs = new URLSearchParams();
    if(ctx.ruleUrl) qs.set('url', ctx.ruleUrl);
    if(ctx.ruleMethod) qs.set('method', ctx.ruleMethod);
    qs.set('wildcard', ctx.wildcard ? '1' : '0');
    if(st.recentKw) qs.set('q', st.recentKw);
    qs.set('limit', '25');
    try{
      const r = await fetch(CORE + '/api/rewrite/modify/recent?' + qs.toString(), { cache: 'no-store' });
      if(!r.ok) return;
      const data = await r.json();
      st.recentFlows = Array.isArray(data.items) ? data.items : [];
      renderFlowSelect();
      if(autoPick && !st.flowId && !st.raw){
        if(ctx.preferredFlowId){
          st.flowId = ctx.preferredFlowId;
          renderFlowSelect();
          await runInspect();
          if(st.inspectData && st.inspectData.ok && st.inspectData.detectedFormat === 'flow') return;
          st.flowId = '';
        }
        if(st.recentFlows.length){
          st.flowId = st.recentFlows[0].id;
          const sel = $('#maFlowSel');
          if(sel) sel.value = st.flowId;
          await runInspect();
        }
      }
    }catch(e){}
  }

  function renderFlowSelect(){
    const sel = $('#maFlowSel');
    if(!sel) return;
    const opts = ['<option value="">选择最近抓包…</option>'];
    const ctx = getRuleCtx();
    const hasCurInList = st.flowId && st.recentFlows.some(it => it.id === st.flowId);
    if(st.flowId && !hasCurInList){
      const lbl = '[当前会话] ' + (ctx.ruleUrl || st.flowId);
      opts.push(`<option value="${esc(st.flowId)}" selected>${esc(lbl)}</option>`);
    }
    st.recentFlows.forEach(it => {
      const tag = it.matched ? '[命中] ' : '';
      const sc = it.statusCode ? (' ' + it.statusCode) : '';
      const label = `${tag}${it.method || 'GET'}${sc} ${it.url || it.path || it.id}`;
      opts.push(`<option value="${esc(it.id)}"${st.flowId === it.id ? ' selected' : ''}>${esc(label)}</option>`);
    });
    sel.innerHTML = opts.join('');
    if(typeof qsEnhance === 'function') qsEnhance(sel.parentElement);
  }

  // ---- 后端同源解析 & 试算 ----
  function scheduleInspect(){
    clearTimeout(st.inspectTimer);
    st.inspectTimer = setTimeout(runInspect, 160);
  }
  async function runInspect(){
    const seq = ++st.reqSeq;
    const body = {
      flowId: st.rawMode ? '' : st.flowId,
      side: currentSide(),
      raw: st.rawMode ? st.raw : '',
      rawType: st.rawMode ? (st.rawType || 'auto') : 'auto',
    };
    try{
      const r = await fetch(CORE + '/api/rewrite/modify/inspect', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      if(!r.ok || seq !== st.reqSeq) return;
      st.inspectData = await r.json();
      if(st.inspectData && st.inspectData.ok && st.inspectData.bodyIsForm && st.activeTab === 'query' && !(st.inspectData.query || []).length){
        st.activeTab = 'body';
      }
      renderTabsSeg(false);
      renderBrowser();
      await runPreview();
    }catch(e){}
  }

  function schedulePreview(){
    clearTimeout(st.previewTimer);
    st.previewTimer = setTimeout(runPreview, 120);
  }
  async function runPreview(){
    const seq = ++st.prevSeq;
    const ctx = getRuleCtx();
    const body = {
      flowId: st.rawMode ? '' : st.flowId,
      side: currentSide(),
      raw: st.rawMode ? st.raw : '',
      rawType: st.rawMode ? (st.rawType || 'auto') : 'auto',
      mods: ctx.mods || [],
    };
    try{
      const r = await fetch(CORE + '/api/rewrite/modify/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      if(!r.ok || seq !== st.prevSeq) return;
      st.previewData = await r.json();
      renderPreviewDiff();
    }catch(e){}
  }

  // ---- 左侧字段浏览器 ----
  function selectField(info){
    st.selected = info;
    if(info.scope === 'query' || info.scope === 'header'){
      st.builder = {
        action: 'set',
        field: '',
        key: info.key || '',
        value: info.value || '',
        valueType: 'string',
        createMissing: true,
        pattern: info.value || '',
        replace: info.value || '',
        regex: false,
        caseSensitive: false,
      };
    } else if(info.scope === 'body' && info.isForm && info.isFormJSON && !info.forceTextReplace){
      const vt = (info.valueType === 'object' || info.valueType === 'array') ? 'json' : (info.valueType || 'string');
      st.builder = {
        action: 'formJsonSet',
        field: info.field || '',
        key: (info.useWild && info.wildPath) ? info.wildPath : (info.path || ''),
        value: vt === 'null' ? '' : String(info.value || ''),
        valueType: vt,
        createMissing: true,
        pattern: String(info.value || ''),
        replace: String(info.value || ''),
        regex: false,
        caseSensitive: false,
      };
    } else if(info.scope === 'body' && info.isForm && !info.forceTextReplace){
      st.builder = {
        action: 'formSet',
        field: info.field || info.key || '',
        key: info.key || '',
        value: String(info.value || ''),
        valueType: 'string',
        createMissing: true,
        pattern: String(info.value || ''),
        replace: String(info.value || ''),
        regex: false,
        caseSensitive: false,
      };
    } else if(info.scope === 'body' && info.isJSON && !info.forceTextReplace){
      const vt = (info.valueType === 'object' || info.valueType === 'array') ? 'json' : (info.valueType || 'string');
      st.builder = {
        action: 'jsonSet',
        field: '',
        key: (info.useWild && info.wildPath) ? info.wildPath : (info.path || ''),
        value: vt === 'null' ? '' : String(info.value || ''),
        valueType: vt,
        createMissing: true,
        pattern: String(info.value || ''),
        replace: String(info.value || ''),
        regex: false,
        caseSensitive: false,
      };
    } else {
      st.builder = {
        action: 'textReplace',
        field: '',
        key: '',
        value: '',
        valueType: 'string',
        createMissing: true,
        pattern: String(info.value || ''),
        replace: String(info.value || ''),
        regex: false,
        caseSensitive: false,
      };
    }
    renderBuilder();
    updateBrowserSelectionClass();
  }

  function maSelKeyOf(info){
    if(!info) return '';
    if(info.scope === 'body' && info.isForm && info.isFormJSON){
      return 'body::formjson::' + (info.field || '') + '::' + (info.path || info.key || '');
    }
    if(info.scope === 'body' && info.isForm){
      return 'body::form::' + (info.key || '');
    }
    return info.scope + '::' + (info.path || info.key || '');
  }

  function updateBrowserSelectionClass(){
    const box = $('#maBrowser');
    if(!box) return;
    const selKey = maSelKeyOf(st.selected);
    box.querySelectorAll('[data-selkey]').forEach(el => {
      el.classList.toggle('sel', el.dataset.selkey === selKey);
    });
  }

  function maHeaderVal(headers, name){
    const low = String(name || '').toLowerCase();
    for(const it of (headers || [])){
      if(String(it.key || '').toLowerCase() === low) return String(it.value || '');
    }
    return '';
  }

  function maDetectBodyLang(d){
    if(!d) return 'plain';
    if(d.bodyIsJSON) return 'json';
    const ct = maHeaderVal(d.headers, 'content-type');
    if(typeof pickLang === 'function'){
      const l = pickLang(ct, d.body || '', d.url || '');
      return l || 'plain';
    }
    return 'plain';
  }

  function maHighlightLines(src, lang){
    const text = String(src == null ? '' : src);
    if(typeof qhlLines === 'function'){
      try{ return qhlLines(text, lang || 'plain'); }catch(e){}
    }
    if(lang === 'json' && typeof syntaxLine === 'function'){
      return text.split('\n').map(syntaxLine);
    }
    return text.split('\n').map(esc);
  }

  function maCountTreeNodes(nodes){
    let n = 0;
    for(const item of (nodes || [])){
      n++;
      if(Array.isArray(item.children) && item.children.length){
        n += maCountTreeNodes(item.children);
      }
    }
    return n;
  }

  function maRenderKvBrowser(box, d){
    const tab = st.activeTab;
    const isHdr = tab === 'header';
    const rawItems = (tab === 'query' ? (d.query || []) : (d.headers || [])).map((it, idx) => ({
      key: String(it.key || ''),
      value: String(it.value || ''),
      idx,
    }));
    const total = rawItems.length;
    const sortDir = st.kvSort[tab] || 'none';
    const title = tab === 'query' ? 'URL 参数' : (currentSide() === 'response' ? '响应头' : '请求头');
    const sortIcon = sortDir === 'asc' ? MA_ICONS.sortAsc() : (sortDir === 'desc' ? MA_ICONS.sortDesc() : MA_ICONS.sortNone());
    const sortTip = sortDir === 'asc' ? '排序：按名称升序' : (sortDir === 'desc' ? '排序：按名称降序' : '排序：默认顺序');

    const filterHtml = total > 0
      ? `<div class="qd-filter-box">${MA_ICONS.search()}`
        + `<input type="text" data-ma-filter="1" data-qsearch placeholder="筛选名称或值…" spellcheck="false" value="${esc(st.searchByTab[tab] || '')}">`
        + `<span class="qd-filter-count" id="maKvFilterCnt"></span>`
        + `</div>`
      : '';
    const toolsHtml = ''
      + `<button type="button" class="tb" data-ma-qt="json" data-tip="复制为 JSON">${MA_ICONS.json()}</button>`
      + `<button type="button" class="tb${sortDir !== 'none' ? ' on' : ' is-muted'}" data-ma-qt="sort" data-tip="${sortTip}">${sortIcon}</button>`
      + `<button type="button" class="tb" data-ma-qt="copy" data-tip="复制全部">${MA_ICONS.copy()}</button>`;

    box.innerHTML = ''
      + `<div class="reqhdr qd-tbl-wrap ma-kv-wrap">`
      +   `<div class="reqhdr-bar">`
      +     `<span class="reqhdr-title qd-tbl-title">${esc(title)}（${total}）</span>`
      +     `<div class="qd-bar-right">${filterHtml}<div class="reqhdr-tools qd-tbl-tools">${toolsHtml}</div></div>`
      +   `</div>`
      +   `<div class="qd-tbl-scroll" id="maKvScroll"></div>`
      + `</div>`;

    if(typeof QSEARCH !== 'undefined' && QSEARCH.enhance) QSEARCH.enhance(box);

    let currentFiltered = [];

    const renderRows = () => {
      const scroll = $('#maKvScroll');
      const cntEl = $('#maKvFilterCnt');
      if(!scroll) return;
      let list = rawItems.slice();
      const dir = st.kvSort[tab] || 'none';
      if(dir === 'asc'){
        list.sort((a, b) => a.key.toLowerCase().localeCompare(b.key.toLowerCase()) || (a.idx - b.idx));
      } else if(dir === 'desc'){
        list.sort((a, b) => b.key.toLowerCase().localeCompare(a.key.toLowerCase()) || (a.idx - b.idx));
      }
      const qLow = String(st.searchByTab[tab] || '').trim().toLowerCase();
      currentFiltered = qLow
        ? list.filter(r => r.key.toLowerCase().includes(qLow) || r.value.toLowerCase().includes(qLow))
        : list;
      if(cntEl) cntEl.textContent = qLow ? `${currentFiltered.length}/${total}` : '';

      if(!total){
        scroll.innerHTML = `<div class="qd-empty empty-hdr">当前样本暂无${tab === 'query' ? '查询参数' : '头部'}</div>`;
        return;
      }
      if(!currentFiltered.length){
        scroll.innerHTML = `<div class="qd-empty">无匹配项（共 ${total} 条）</div>`;
        return;
      }

      scroll.innerHTML = `<table class="qd-table reqhdr-table hdr-table kv-table ma-kv-table${isHdr ? ' is-hdr' : ''}"><tbody>`
        + currentFiltered.map((it, i) => {
          const sk = tab + '::' + it.key;
          return `<tr data-selkey="${esc(sk)}" data-idx="${i}">`
            + `<td class="qd-k rhk hk rh-cell" data-ma-col="k"><span class="qd-k-txt">${esc(it.key)}</span></td>`
            + `<td class="qd-v rhv hv rh-cell" data-ma-col="v">`
            +   `<div class="qd-v-line"><span class="qd-v-txt">${esc(it.value)}</span></div>`
            +   `<span class="qd-row-acts">`
            +     `<button type="button" class="qd-mini-btn" data-ma-cpv="${i}" data-tip="复制值">${MA_ICONS.copy()}</button>`
            +     `<button type="button" class="qd-mini-btn" data-ma-cpl="${i}" data-tip="复制整行">${MA_ICONS.text()}</button>`
            +   `</span>`
            + `</td></tr>`;
        }).join('') + `</tbody></table>`;

      scroll.querySelectorAll('tbody tr').forEach(tr => {
        const it = currentFiltered[Number(tr.dataset.idx)];
        if(!it) return;
        tr.addEventListener('click', (e) => {
          if(e.target.closest('.qd-mini-btn')) return;
          selectField({ scope: tab, key: it.key, value: it.value });
        });
        tr.addEventListener('dblclick', (e) => {
          if(e.target.closest('.qd-mini-btn')) return;
          const td = e.target.closest('td.rh-cell');
          if(!td || !window.QKVOverlay || typeof window.QKVOverlay.openReadonly !== 'function') return;
          const isKey = td.getAttribute('data-ma-col') === 'k';
          window.QKVOverlay.openReadonly(td, isKey ? it.key : it.value);
        });
      });
      scroll.querySelectorAll('[data-ma-cpv]').forEach(btn => {
        btn.onclick = (e) => {
          e.stopPropagation();
          const it = currentFiltered[Number(btn.getAttribute('data-ma-cpv'))];
          if(it) maCopyText(it.value, '已复制值');
        };
      });
      scroll.querySelectorAll('[data-ma-cpl]').forEach(btn => {
        btn.onclick = (e) => {
          e.stopPropagation();
          const it = currentFiltered[Number(btn.getAttribute('data-ma-cpl'))];
          if(it) maCopyText(tab === 'query' ? `${it.key}=${it.value}` : `${it.key}: ${it.value}`, '已复制整行');
        };
      });
      updateBrowserSelectionClass();
    };

    const filterInp = box.querySelector('[data-ma-filter]');
    if(filterInp){
      let ft = 0;
      filterInp.addEventListener('input', () => {
        st.searchByTab[tab] = filterInp.value;
        clearTimeout(ft);
        ft = setTimeout(renderRows, 80);
      });
      filterInp.addEventListener('keydown', (e) => {
        if(e.key === 'Escape' && filterInp.value){
          e.stopPropagation();
          filterInp.value = '';
          st.searchByTab[tab] = '';
          renderRows();
        }
      });
    }

    box.querySelectorAll('[data-ma-qt]').forEach(btn => {
      btn.onclick = () => {
        const act = btn.getAttribute('data-ma-qt');
        if(act === 'sort'){
          const cur = st.kvSort[tab] || 'none';
          const next = cur === 'none' ? 'asc' : (cur === 'asc' ? 'desc' : 'none');
          st.kvSort[tab] = next;
          btn.classList.toggle('on', next !== 'none');
          btn.classList.toggle('is-muted', next === 'none');
          btn.innerHTML = next === 'asc' ? MA_ICONS.sortAsc() : (next === 'desc' ? MA_ICONS.sortDesc() : MA_ICONS.sortNone());
          btn.setAttribute('data-tip', next === 'asc' ? '排序：按名称升序' : (next === 'desc' ? '排序：按名称降序' : '排序：默认顺序'));
          renderRows();
        } else if(act === 'copy'){
          const sep = tab === 'query' ? '=' : ': ';
          const joiner = tab === 'query' ? '&' : '\n';
          maCopyText(currentFiltered.map(r => `${r.key}${sep}${r.value}`).join(joiner), `已复制 ${currentFiltered.length} 项`);
        } else if(act === 'json'){
          const obj = {};
          currentFiltered.forEach(r => {
            if(Object.prototype.hasOwnProperty.call(obj, r.key)){
              obj[r.key] = Array.isArray(obj[r.key]) ? obj[r.key].concat(r.value) : [obj[r.key], r.value];
            } else {
              obj[r.key] = r.value;
            }
          });
          maCopyText(JSON.stringify(obj, null, 2), '已复制为 JSON');
        }
      };
    });

    renderRows();
  }

  function renderHeadTools(d){
    const slot = $('#maHeadTools');
    if(!slot) return;
    if(!d || !d.ok || d.detectedFormat === 'empty'){
      slot.innerHTML = `<span class="da-fmt-tag" id="maFmtTag">${esc(MA_FMT_LABEL.empty)}</span>`;
      return;
    }
    if(st.activeTab === 'body' && d.bodyIsJSON && Array.isArray(d.jsonTree) && d.jsonTree.length){
      const isTree = st.bodyView !== 'json';
      const pretty = prettyMaybeJSON(d.body);
      const prevSeg = slot.querySelector('#maBodyViewSeg');
      const prevKey = prevSeg ? prevSeg._indKey : undefined;
      const prevRect = prevSeg ? prevSeg._indRect : undefined;
      slot.innerHTML = ''
        + `<div class="qseg ma-hseg" id="maBodyViewSeg">`
        +   `<button type="button" class="qseg-btn ma-hseg-btn${isTree ? ' on' : ''}" data-bview="tree">树形</button>`
        +   `<button type="button" class="qseg-btn ma-hseg-btn${!isTree ? ' on' : ''}" data-bview="json">JSON</button>`
        + `</div>`
        + (!isTree ? `<button type="button" class="tb${st.bodyWrap ? ' on' : ''}" data-ma-bt="wrap" data-tip="自动折行">${MA_ICONS.wrap()}</button>` : '')
        + `<button type="button" class="tb" data-ma-bt="copy" data-tip="复制格式化 JSON">${MA_ICONS.copy()}</button>`;
      const seg = slot.querySelector('#maBodyViewSeg');
      if(seg && typeof syncTabIndicator === 'function'){
        const wantAnim = !!st._bodyViewAnim;
        st._bodyViewAnim = false;
        syncTabIndicator(seg, {
          variant: 'seg',
          activeSel: '.qseg-btn.on',
          keyAttr: 'data-bview',
          prevKey: prevKey,
          prevRect: prevRect,
          animate: wantAnim,
        });
      }
      slot.querySelectorAll('[data-bview]').forEach(btn => {
        btn.onclick = () => {
          const next = btn.getAttribute('data-bview');
          if(next === st.bodyView) return;
          st.bodyView = next;
          st._bodyViewAnim = true;
          renderBrowser();
        };
      });
      slot.querySelectorAll('[data-ma-bt]').forEach(btn => {
        btn.onclick = () => {
          const act = btn.getAttribute('data-ma-bt');
          if(act === 'copy'){
            maCopyText(pretty, '已复制格式化 JSON');
          } else if(act === 'wrap'){
            st.bodyWrap = !st.bodyWrap;
            btn.classList.toggle('on', st.bodyWrap);
            const sc = $('#maCodeScroll');
            if(sc) sc.classList.toggle('wrap', st.bodyWrap);
          }
        };
      });
      return;
    }
    if(st.activeTab === 'body' && d.bodyIsForm && Array.isArray(d.formFields) && d.formFields.length){
      const isGroup = st.formView !== 'raw';
      const bodyText = String(d.body || '');
      const prevSeg = slot.querySelector('#maFormViewSeg');
      const prevKey = prevSeg ? prevSeg._indKey : undefined;
      const prevRect = prevSeg ? prevSeg._indRect : undefined;
      slot.innerHTML = ''
        + `<div class="qseg ma-hseg" id="maFormViewSeg">`
        +   `<button type="button" class="qseg-btn ma-hseg-btn${isGroup ? ' on' : ''}" data-fview="group">分组</button>`
        +   `<button type="button" class="qseg-btn ma-hseg-btn${!isGroup ? ' on' : ''}" data-fview="raw">原文</button>`
        + `</div>`
        + (!isGroup ? `<button type="button" class="tb${st.bodyWrap ? ' on' : ''}" data-ma-ft="wrap" data-tip="自动折行">${MA_ICONS.wrap()}</button>` : '')
        + `<button type="button" class="tb" data-ma-ft="copy" data-tip="复制原始表单">${MA_ICONS.copy()}</button>`;
      const seg = slot.querySelector('#maFormViewSeg');
      if(seg && typeof syncTabIndicator === 'function'){
        const wantAnim = !!st._formViewAnim;
        st._formViewAnim = false;
        syncTabIndicator(seg, {
          variant: 'seg',
          activeSel: '.qseg-btn.on',
          keyAttr: 'data-fview',
          prevKey: prevKey,
          prevRect: prevRect,
          animate: wantAnim,
        });
      }
      slot.querySelectorAll('[data-fview]').forEach(btn => {
        btn.onclick = () => {
          const next = btn.getAttribute('data-fview');
          if(next === st.formView) return;
          st.formView = next;
          st._formViewAnim = true;
          renderBrowser();
        };
      });
      slot.querySelectorAll('[data-ma-ft]').forEach(btn => {
        btn.onclick = () => {
          const act = btn.getAttribute('data-ma-ft');
          if(act === 'copy'){
            maCopyText(bodyText, '已复制表单正文');
          } else if(act === 'wrap'){
            st.bodyWrap = !st.bodyWrap;
            btn.classList.toggle('on', st.bodyWrap);
            const sc = $('#maCodeScroll');
            if(sc) sc.classList.toggle('wrap', st.bodyWrap);
          }
        };
      });
      return;
    }
    if(st.activeTab === 'body' && d.body){
      const lang = maDetectBodyLang(d);
      const langLabel = lang && lang !== 'plain' && lang !== 'auto' ? lang : 'TEXT';
      const bodyText = String(d.body || '');
      slot.innerHTML = ''
        + `<span class="ma-lang-pill">${esc(langLabel)}</span>`
        + `<button type="button" class="tb${st.bodyWrap ? ' on' : ''}" data-ma-rt="wrap" data-tip="自动折行">${MA_ICONS.wrap()}</button>`
        + `<button type="button" class="tb" data-ma-rt="copy" data-tip="复制正文">${MA_ICONS.copy()}</button>`;
      slot.querySelectorAll('[data-ma-rt]').forEach(btn => {
        btn.onclick = () => {
          const act = btn.getAttribute('data-ma-rt');
          if(act === 'copy'){
            maCopyText(bodyText, '已复制正文');
          } else if(act === 'wrap'){
            st.bodyWrap = !st.bodyWrap;
            btn.classList.toggle('on', st.bodyWrap);
            const sc = $('#maCodeScroll');
            if(sc) sc.classList.toggle('wrap', st.bodyWrap);
          }
        };
      });
      return;
    }
    const fmtLabel = d.detectedFormat && d.detectedFormat !== 'flow'
      ? (MA_FMT_LABEL[d.detectedFormat] || d.detectedFormat)
      : '';
    slot.innerHTML = fmtLabel ? `<span class="da-fmt-tag" id="maFmtTag">${esc(fmtLabel)}</span>` : '';
  }

  function maRenderJsonTreeInto(scroll, nodes, opts){
    if(!scroll) return 0;
    opts = opts || {};
    const kw = String(opts.kw != null ? opts.kw : (st.searchByTab.body || '')).trim().toLowerCase();
    const statePrefix = opts.statePrefix || '';
    const selPrefix = opts.selPrefix || 'body::';
    const nodeMap = {};
    let renderedCount = 0;

    const isNodeCollapsed = (path, depth) => {
      if(kw) return false;
      const ck = statePrefix + path;
      if(Object.prototype.hasOwnProperty.call(st.collapsedNodes, ck)){
        return !!st.collapsedNodes[ck];
      }
      return depth >= st.treeDefaultDepth;
    };

    const renderNodes = (list, depth) => {
      let html = '';
      for(const n of list){
        const hay = (String(n.key || '') + ' ' + String(n.path || '') + ' ' + String(n.rawValue || '')).toLowerCase();
        const hasKids = Array.isArray(n.children) && n.children.length > 0;
        const kidsHTML = hasKids ? renderNodes(n.children, depth + 1) : '';
        const selfHit = !!kw && hay.includes(kw);
        if(kw && !selfHit && !kidsHTML) continue;
        renderedCount++;
        nodeMap[n.path] = n;
        const collapsed = hasKids && isNodeCollapsed(n.path, depth);
        const sk = selPrefix + n.path;
        const isArrItem = /^\[\d+\]$/.test(String(n.key || ''));
        const dispKey = isArrItem ? String(n.key) : `"${n.key}"`;
        const wildTag = n.wildPath ? '<span class="ma-wild-tag" title="支持数组通配 [*]">[*]</span>' : '';

        let valHtml = '';
        if(n.valueType === 'object' || n.valueType === 'array'){
          const isArr = n.valueType === 'array';
          const cnt = hasKids ? n.children.length : 0;
          valHtml = `<span class="qd-jn-brace">${isArr ? '[' : '{'}</span>`
            + `<span class="qd-jn-badge">${cnt}${isArr ? ' 项' : ' 键'}</span>`
            + (!cnt ? `<span class="qd-jn-brace">${isArr ? ']' : '}'}</span>` : '')
            + wildTag;
        } else {
          const tCls = n.valueType === 'string' ? 't-str'
            : n.valueType === 'number' ? 't-num'
            : n.valueType === 'boolean' ? 't-bool' : 't-null';
          valHtml = `<span class="qd-jn-val ${tCls}">${esc(n.preview || n.rawValue || '')}</span>${wildTag}`;
        }

        html += `<div class="qd-jn-wrap">`
          + `<div class="qd-jn-row${selfHit ? ' hit' : ''}" data-selkey="${esc(sk)}" data-path="${esc(n.path)}">`
          +   `<span class="qd-jn-toggle${!hasKids ? ' leaf' : (collapsed ? ' collapsed' : '')}" data-exp="${esc(n.path)}">${MA_ICONS.chevronDown()}</span>`
          +   `<span class="qd-jn-key">${esc(dispKey)}</span>`
          +   `<span class="qd-jn-colon">:</span>`
          +   valHtml
          +   `<span class="qd-jn-acts">`
          +     `<button type="button" class="qd-mini-btn" data-ma-jp="${esc(n.path)}" data-tip="复制路径 (${esc(n.path)})">${MA_ICONS.path()}</button>`
          +     `<button type="button" class="qd-mini-btn" data-ma-jv="${esc(n.path)}" data-tip="复制值">${MA_ICONS.copy()}</button>`
          +   `</span>`
          + `</div>`
          + (hasKids ? `<div class="qd-jn-children" data-kids="${esc(n.path)}"${collapsed ? ' hidden' : ''}>${kidsHTML}</div>` : '')
          + `</div>`;
      }
      return html;
    };

    const treeHTML = renderNodes(nodes || [], 0);
    scroll.innerHTML = treeHTML || '<div class="qd-empty">没有匹配筛选条件的 JSON 字段</div>';

    const toggleNode = (path) => {
      const kids = scroll.querySelector(`.qd-jn-children[data-kids="${CSS.escape(path)}"]`);
      const tog = scroll.querySelector(`.qd-jn-toggle[data-exp="${CSS.escape(path)}"]`);
      if(!kids || !tog) return;
      const nextCol = !tog.classList.contains('collapsed');
      st.collapsedNodes[statePrefix + path] = nextCol;
      tog.classList.toggle('collapsed', nextCol);
      kids.hidden = nextCol;
    };

    scroll.querySelectorAll('.qd-jn-toggle:not(.leaf)').forEach(tog => {
      tog.onclick = (e) => {
        e.stopPropagation();
        toggleNode(tog.dataset.exp);
      };
    });
    scroll.querySelectorAll('.qd-jn-row').forEach(row => {
      const n = nodeMap[row.dataset.path];
      if(!n) return;
      row.addEventListener('click', (e) => {
        if(e.target.closest('button, .qd-jn-toggle')) return;
        if(typeof opts.onSelectNode === 'function'){
          opts.onSelectNode(n);
          return;
        }
        selectField({
          scope: 'body',
          isJSON: true,
          key: n.key,
          path: n.path,
          wildPath: n.wildPath || '',
          useWild: false,
          value: n.rawValue,
          valueType: n.valueType,
        });
      });
      row.addEventListener('dblclick', (e) => {
        if(e.target.closest('button')) return;
        if(Array.isArray(n.children) && n.children.length) toggleNode(n.path);
      });
    });
    scroll.querySelectorAll('[data-ma-jp]').forEach(btn => {
      btn.onclick = (e) => {
        e.stopPropagation();
        maCopyText(btn.getAttribute('data-ma-jp') || '', '已复制 JSON 路径');
      };
    });
    scroll.querySelectorAll('[data-ma-jv]').forEach(btn => {
      btn.onclick = (e) => {
        e.stopPropagation();
        const n = nodeMap[btn.getAttribute('data-ma-jv')];
        if(n) maCopyText(n.rawValue != null ? n.rawValue : n.preview, '已复制值');
      };
    });
    return renderedCount;
  }

  function maRenderJsonBody(box, d){
    const isTree = st.bodyView !== 'json';
    const pretty = prettyMaybeJSON(d.body);

    if(isTree){
      const totalNodes = maCountTreeNodes(d.jsonTree);
      box.innerHTML = ''
        + `<div class="qd-jtree-wrap ma-jtree-wrap">`
        +   `<div class="qd-jtree-bar">`
        +     `<div class="qd-filter-box">${MA_ICONS.search()}`
        +       `<input type="text" data-ma-jt-filter="1" data-qsearch placeholder="筛选键名或值…" spellcheck="false" value="${esc(st.searchByTab.body || '')}">`
        +     `</div>`
        +     `<button type="button" class="btn sm" data-ma-jt="expand2">展开 2 层</button>`
        +     `<button type="button" class="btn sm" data-ma-jt="expandAll">展开全部</button>`
        +     `<button type="button" class="btn sm" data-ma-jt="collapseAll">折叠全部</button>`
        +     `<span class="qd-jtree-meta">${totalNodes} 节点</span>`
        +   `</div>`
        +   `<div class="qd-jtree-scroll" id="maTreeScroll"></div>`
        + `</div>`;

      if(typeof QSEARCH !== 'undefined' && QSEARCH.enhance) QSEARCH.enhance(box);

      const renderTreeScroll = () => {
        const scroll = $('#maTreeScroll');
        if(!scroll) return;
        maRenderJsonTreeInto(scroll, d.jsonTree, { selPrefix: 'body::' });
        updateBrowserSelectionClass();
      };

      const filterInp = box.querySelector('[data-ma-jt-filter]');
      if(filterInp){
        let ft = 0;
        filterInp.addEventListener('input', () => {
          st.searchByTab.body = filterInp.value;
          clearTimeout(ft);
          ft = setTimeout(renderTreeScroll, 80);
        });
        filterInp.addEventListener('keydown', (e) => {
          if(e.key === 'Escape' && filterInp.value){
            e.stopPropagation();
            filterInp.value = '';
            st.searchByTab.body = '';
            renderTreeScroll();
          }
        });
      }
      box.querySelectorAll('[data-ma-jt]').forEach(btn => {
        btn.onclick = () => {
          const act = btn.getAttribute('data-ma-jt');
          st.collapsedNodes = {};
          if(act === 'expand2') st.treeDefaultDepth = 2;
          else if(act === 'expandAll') st.treeDefaultDepth = 999;
          else if(act === 'collapseAll') st.treeDefaultDepth = 0;
          renderTreeScroll();
        };
      });
      renderTreeScroll();
    } else {
      const cap = 64 * 1024;
      const clipped = pretty.length > cap;
      const shown = clipped ? pretty.slice(0, cap) : pretty;
      const rawLines = shown.split('\n');
      const hlLines = maHighlightLines(shown, 'json');
      const rowsHtml = typeof buildJsonRowsHTML === 'function'
        ? buildJsonRowsHTML(rawLines, hlLines)
        : rawLines.map((ln, idx) => `<div class="jrow"><span class="jln">${idx + 1}</span><span class="jcontent">${hlLines[idx] || esc(ln) || ' '}</span></div>`).join('');
      const clipNote = clipped ? `<div class="det-note muted">内容过大，仅高亮显示前 64KB（共 ${Math.round(pretty.length / 1024)}KB）</div>` : '';

      box.innerHTML = ''
        + `<div class="ma-code-tip"><span>划选文本自动填入「文本/正则替换」；按 JSON 路径精准修改请</span><button type="button" class="ma-switch-tree" id="maSwitchTreeBtn">切回树形视图</button></div>`
        + `<div class="ma-code-scroll det-scroll${st.bodyWrap ? ' wrap' : ''}" id="maCodeScroll">${clipNote}<div class="json-view" id="maJsonCodeView">${rowsHtml}</div></div>`;

      const swBtn = $('#maSwitchTreeBtn');
      if(swBtn){
        swBtn.onclick = () => { st.bodyView = 'tree'; renderBrowser(); };
      }
      const codeEl = $('#maJsonCodeView');
      if(codeEl){
        codeEl.addEventListener('mouseup', () => {
          const sel = String(window.getSelection ? window.getSelection() : '').trim();
          if(sel){
            selectField({ scope: 'body', isJSON: true, forceTextReplace: true, key: '', value: sel });
          }
        });
      }
    }
  }

  function maRenderRawBody(box, d){
    const lang = maDetectBodyLang(d);
    const bodyText = String(d.body || '');
    const cap = 64 * 1024;
    const clipped = bodyText.length > cap;
    const shown = clipped ? bodyText.slice(0, cap) : bodyText;
    const rawLines = shown.split('\n');
    const hlLines = maHighlightLines(shown, lang);
    const rowsHtml = typeof buildRawRowsHTML === 'function'
      ? buildRawRowsHTML(rawLines, hlLines)
      : rawLines.map((ln, idx) => `<div class="rawrow"><span class="rawln">${idx + 1}</span><span class="rawtext">${hlLines[idx] || esc(ln) || ' '}</span></div>`).join('');
    const clipNote = clipped ? `<div class="det-note muted">内容过大，仅高亮显示前 64KB（共 ${Math.round(bodyText.length / 1024)}KB）</div>` : '';

    box.innerHTML = ''
      + `<div class="ma-code-tip"><span>非 JSON 正文：划选任意文本自动填入右侧「文本/正则替换」</span></div>`
      + `<div class="ma-code-scroll det-scroll${st.bodyWrap ? ' wrap' : ''}" id="maCodeScroll">${clipNote}<div class="raw-view" id="maRawCodeView">${rowsHtml}</div></div>`;

    const rawEl = $('#maRawCodeView');
    if(rawEl){
      rawEl.addEventListener('mouseup', () => {
        const sel = String(window.getSelection ? window.getSelection() : '').trim();
        if(sel){
          selectField({ scope: 'body', isJSON: false, key: '', value: sel });
        }
      });
    }
  }

  function maFormJsonMatchesFilter(nodes, kw){
    if(!kw) return true;
    for(const n of (nodes || [])){
      const hay = (String(n.key || '') + ' ' + String(n.path || '') + ' ' + String(n.rawValue || '')).toLowerCase();
      if(hay.includes(kw)) return true;
      if(Array.isArray(n.children) && n.children.length && maFormJsonMatchesFilter(n.children, kw)) return true;
    }
    return false;
  }

  function maRenderFormBody(box, d){
    if(st.formView === 'raw'){
      maRenderRawBody(box, d);
      return;
    }
    const fields = Array.isArray(d.formFields) ? d.formFields : [];
    const plainFields = fields.filter(f => !f.isJSON);
    const jsonFields = fields.filter(f => f.isJSON && Array.isArray(f.jsonTree) && f.jsonTree.length);
    const metaText = `${fields.length} 字段` + (jsonFields.length ? ` · ${jsonFields.length} JSON 组` : '');

    box.innerHTML = ''
      + `<div class="qd-jtree-wrap ma-jtree-wrap ma-form-wrap">`
      +   `<div class="qd-jtree-bar">`
      +     `<div class="qd-filter-box">${MA_ICONS.search()}`
      +       `<input type="text" data-ma-ft-filter="1" data-qsearch placeholder="筛选表单字段或 JSON 键名/值…" spellcheck="false" value="${esc(st.searchByTab.body || '')}">`
      +     `</div>`
      +     `<button type="button" class="btn sm" data-ma-fg="expandAll">展开全部</button>`
      +     `<button type="button" class="btn sm" data-ma-fg="collapseAll">折叠全部</button>`
      +     `<span class="qd-jtree-meta">${esc(metaText)}</span>`
      +   `</div>`
      +   `<div class="ma-form-scroll" id="maFormScroll"></div>`
      + `</div>`;

    if(typeof QSEARCH !== 'undefined' && QSEARCH.enhance) QSEARCH.enhance(box);

    const renderGroups = () => {
      const scroll = $('#maFormScroll');
      if(!scroll) return;
      const kw = String(st.searchByTab.body || '').trim().toLowerCase();
      const filteredPlain = kw
        ? plainFields.filter(f => String(f.key || '').toLowerCase().includes(kw) || String(f.value || '').toLowerCase().includes(kw))
        : plainFields;
      const filteredJson = kw
        ? jsonFields.filter(f => String(f.key || '').toLowerCase().includes(kw) || maFormJsonMatchesFilter(f.jsonTree, kw))
        : jsonFields;

      let html = '';
      if(filteredPlain.length){
        const grpKey = '__plain__';
        const col = !kw && !!st.collapsedFormGroups[grpKey];
        html += `<div class="ma-fgrp${col ? ' collapsed' : ''}" data-fgrp="${grpKey}">`
          + `<div class="ma-fgrp-hd" data-fgrp-tog="${grpKey}">`
          +   `<span class="qd-jn-toggle${col ? ' collapsed' : ''}">${MA_ICONS.chevronDown()}</span>`
          +   `<span class="ma-fgrp-title">基础表单字段</span>`
          +   `<span class="qd-jn-badge">${filteredPlain.length} 项</span>`
          + `</div>`
          + `<div class="ma-fgrp-bd"${col ? ' hidden' : ''}>`
          +   `<table class="qd-table reqhdr-table hdr-table kv-table ma-kv-table"><tbody>`
          +   filteredPlain.map((f, i) => {
                const sk = 'body::form::' + f.key;
                return `<tr data-selkey="${esc(sk)}" data-fplain-idx="${i}">`
                  + `<td class="qd-k rhk hk rh-cell" data-ma-col="k"><span class="qd-k-txt">${esc(f.key)}</span></td>`
                  + `<td class="qd-v rhv hv rh-cell" data-ma-col="v">`
                  +   `<div class="qd-v-line"><span class="qd-v-txt">${esc(f.value)}</span></div>`
                  +   `<span class="qd-row-acts">`
                  +     `<button type="button" class="qd-mini-btn" data-ma-fcpv="${i}" data-tip="复制值">${MA_ICONS.copy()}</button>`
                  +     `<button type="button" class="qd-mini-btn" data-ma-fcpl="${i}" data-tip="复制整行">${MA_ICONS.text()}</button>`
                  +   `</span>`
                  + `</td></tr>`;
              }).join('')
          +   `</tbody></table>`
          + `</div></div>`;
      }

      filteredJson.forEach((f, ji) => {
        const grpKey = 'json:' + f.key;
        const col = !kw && !!st.collapsedFormGroups[grpKey];
        const nodeCnt = maCountTreeNodes(f.jsonTree);
        html += `<div class="ma-fgrp${col ? ' collapsed' : ''}" data-fgrp="${esc(grpKey)}">`
          + `<div class="ma-fgrp-hd" data-fgrp-tog="${esc(grpKey)}">`
          +   `<span class="qd-jn-toggle${col ? ' collapsed' : ''}">${MA_ICONS.chevronDown()}</span>`
          +   `<span class="ma-fgrp-title">${esc(f.key)}</span>`
          +   `<span class="ma-fgrp-tag">JSON</span>`
          +   `<span class="qd-jn-badge">${nodeCnt} 节点</span>`
          +   `<span class="spacer"></span>`
          +   `<button type="button" class="btn sm ma-fgrp-act" data-ma-fwhole="${ji}" title="把整个 ${esc(f.key)} 字段作为普通表单项修改">改整个字段</button>`
          +   `<button type="button" class="qd-mini-btn ma-fgrp-copy" data-ma-fjcp="${ji}" data-tip="复制格式化 JSON">${MA_ICONS.copy()}</button>`
          + `</div>`
          + `<div class="ma-fgrp-bd ma-fgrp-tree" id="maFormTree_${ji}"${col ? ' hidden' : ''}></div>`
          + `</div>`;
      });

      if(!html){
        scroll.innerHTML = '<div class="qd-empty">没有匹配筛选条件的表单字段或 JSON 节点</div>';
        return;
      }
      scroll.innerHTML = html;

      scroll.querySelectorAll('[data-fgrp-tog]').forEach(hd => {
        hd.addEventListener('click', (e) => {
          if(e.target.closest('button')) return;
          const gk = hd.getAttribute('data-fgrp-tog');
          const grp = hd.closest('.ma-fgrp');
          const bd = grp ? grp.querySelector('.ma-fgrp-bd') : null;
          const tog = hd.querySelector('.qd-jn-toggle');
          if(!bd || !tog) return;
          const nextCol = !tog.classList.contains('collapsed');
          st.collapsedFormGroups[gk] = nextCol;
          tog.classList.toggle('collapsed', nextCol);
          if(grp) grp.classList.toggle('collapsed', nextCol);
          bd.hidden = nextCol;
        });
      });

      scroll.querySelectorAll('tr[data-fplain-idx]').forEach(tr => {
        const f = filteredPlain[Number(tr.getAttribute('data-fplain-idx'))];
        if(!f) return;
        tr.addEventListener('click', (e) => {
          if(e.target.closest('.qd-mini-btn')) return;
          selectField({ scope: 'body', isForm: true, isFormJSON: false, field: f.key, key: f.key, value: f.value });
        });
        tr.addEventListener('dblclick', (e) => {
          if(e.target.closest('.qd-mini-btn')) return;
          const td = e.target.closest('td.rh-cell');
          if(!td || !window.QKVOverlay || typeof window.QKVOverlay.openReadonly !== 'function') return;
          const isKey = td.getAttribute('data-ma-col') === 'k';
          window.QKVOverlay.openReadonly(td, isKey ? f.key : f.value);
        });
      });
      scroll.querySelectorAll('[data-ma-fcpv]').forEach(btn => {
        btn.onclick = (e) => {
          e.stopPropagation();
          const f = filteredPlain[Number(btn.getAttribute('data-ma-fcpv'))];
          if(f) maCopyText(f.value, '已复制值');
        };
      });
      scroll.querySelectorAll('[data-ma-fcpl]').forEach(btn => {
        btn.onclick = (e) => {
          e.stopPropagation();
          const f = filteredPlain[Number(btn.getAttribute('data-ma-fcpl'))];
          if(f) maCopyText(`${f.key}=${f.value}`, '已复制整行');
        };
      });
      scroll.querySelectorAll('[data-ma-fwhole]').forEach(btn => {
        btn.onclick = (e) => {
          e.stopPropagation();
          const f = filteredJson[Number(btn.getAttribute('data-ma-fwhole'))];
          if(f) selectField({ scope: 'body', isForm: true, isFormJSON: false, field: f.key, key: f.key, value: f.value });
        };
      });
      scroll.querySelectorAll('[data-ma-fjcp]').forEach(btn => {
        btn.onclick = (e) => {
          e.stopPropagation();
          const f = filteredJson[Number(btn.getAttribute('data-ma-fjcp'))];
          if(f) maCopyText(prettyMaybeJSON(f.value), `已复制 ${f.key} 的格式化 JSON`);
        };
      });

      filteredJson.forEach((f, ji) => {
        const treeEl = document.getElementById('maFormTree_' + ji);
        if(!treeEl) return;
        const treeKw = (kw && String(f.key || '').toLowerCase().includes(kw) && !maFormJsonMatchesFilter(f.jsonTree, kw)) ? '' : kw;
        maRenderJsonTreeInto(treeEl, f.jsonTree, {
          kw: treeKw,
          statePrefix: 'form:' + f.key + ':',
          selPrefix: 'body::formjson::' + f.key + '::',
          onSelectNode: (n) => {
            selectField({
              scope: 'body',
              isForm: true,
              isFormJSON: true,
              field: f.key,
              isJSON: true,
              key: n.key,
              path: n.path,
              wildPath: n.wildPath || '',
              useWild: false,
              value: n.rawValue,
              valueType: n.valueType,
            });
          },
        });
      });

      updateBrowserSelectionClass();
    };

    const filterInp = box.querySelector('[data-ma-ft-filter]');
    if(filterInp){
      let ft = 0;
      filterInp.addEventListener('input', () => {
        st.searchByTab.body = filterInp.value;
        clearTimeout(ft);
        ft = setTimeout(renderGroups, 80);
      });
    }
    box.querySelectorAll('[data-ma-fg]').forEach(btn => {
      btn.onclick = () => {
        const act = btn.getAttribute('data-ma-fg');
        st.collapsedNodes = {};
        if(act === 'expandAll'){
          st.treeDefaultDepth = 999;
          st.collapsedFormGroups = {};
        } else if(act === 'collapseAll'){
          st.treeDefaultDepth = 0;
          st.collapsedFormGroups = { __plain__: true };
          jsonFields.forEach(f => { st.collapsedFormGroups['json:' + f.key] = true; });
        }
        renderGroups();
      };
    });
    renderGroups();
  }

  function renderBrowser(){
    const box = $('#maBrowser');
    if(!box) return;
    const d = st.inspectData;
    renderHeadTools(d);
    if(!d || !d.ok || d.detectedFormat === 'empty'){
      box.innerHTML = '<div class="da-empty">请先在上方选择一条最近抓包，或点击「粘贴报文」输入样本</div>';
      return;
    }
    if(st.activeTab === 'query' || st.activeTab === 'header'){
      maRenderKvBrowser(box, d);
      return;
    }
    if(d.bodyIsJSON && Array.isArray(d.jsonTree) && d.jsonTree.length){
      maRenderJsonBody(box, d);
    } else if(d.bodyIsForm && Array.isArray(d.formFields) && d.formFields.length){
      maRenderFormBody(box, d);
    } else if(d.body){
      maRenderRawBody(box, d);
    } else {
      box.innerHTML = '<div class="da-empty">当前样本正文为空</div>';
    }
  }

  // ---- 右上：快捷生成规则 ----
  function maRenderBuilderValCtrl(b){
    if(b.valueType === 'boolean'){
      const bv = String(b.value || 'true').toLowerCase() === 'false' ? 'false' : 'true';
      return `<select data-qsel class="re-type ma-bval-sel" id="maBVal"><option value="true"${bv === 'true' ? ' selected' : ''}>true</option><option value="false"${bv === 'false' ? ' selected' : ''}>false</option></select>`;
    }
    if(b.valueType === 'null'){
      return `<input class="re-input" value="null" disabled>`;
    }
    if(b.valueType === 'json'){
      return `<div class="re-mod-valcell"><div class="re-json-valwrap" data-json-wrap="1">`
        + `<textarea class="re-input ma-json-ta" id="maBVal" rows="2" placeholder='合法 JSON（如 {"a":1} 或 [1,2]）' spellcheck="false">${esc(b.value)}</textarea>`
        + `<div class="re-json-acts">`
        + `<button class="re-json-btn" type="button" data-json-fmt="pretty" title="按 2 空格缩进格式化 JSON">格式化</button>`
        + `<button class="re-json-btn" type="button" data-json-fmt="min" title="压缩为单行紧凑 JSON">压缩</button>`
        + `</div></div><div class="re-json-err-tip" hidden></div></div>`;
    }
    const ph = b.valueType === 'number' ? '数字（如 100 或 9.9）' : '目标值';
    return `<input class="re-input" id="maBVal" value="${esc(b.value)}" placeholder="${ph}" spellcheck="false">`;
  }

  function maPathInputHTML(val, ph){
    if(typeof jsonPathInputHTML === 'function'){
      return jsonPathInputHTML({ id: 'maBKey', value: val, placeholder: ph || 'JSON 路径' });
    }
    return `<input class="re-input" id="maBKey" value="${esc(val)}" placeholder="${esc(ph || '')}" spellcheck="false">`;
  }

  function renderBuilder(){
    const sec = $('#maBuilderSec');
    const savedScroll = sec ? sec.scrollTop : 0;
    const body = $('#maBuilderBody');
    const tag = $('#maSelTag');
    const pushBtn = $('#maPushBtn');
    const footLeft = $('#maBuilderFootLeft');
    if(!body) return;

    const sel = st.selected;
    if(!sel){
      if(tag) tag.textContent = '点选左侧字段自动填入';
      body.innerHTML = '<div class="da-empty">点击左侧任意参数、头部或 JSON 节点，即可在此快捷生成并推送修改规则</div>';
      if(footLeft) footLeft.innerHTML = '<span class="ma-builder-hint">点选左侧字段后推送，自动刷新下方 Diff</span>';
      if(typeof setBtnDisabled === 'function') setBtnDisabled(pushBtn, true, '请先在左侧点选字段');
      return;
    }
    if(typeof setBtnDisabled === 'function') setBtnDisabled(pushBtn, false, '');

    const b = st.builder;
    const scopeLabel = sel.scope === 'query' ? '参数' : sel.scope === 'header' ? '头部' : '正文';
    const pathHL = (p) => (typeof renderJsonPathHLHTML === 'function' ? renderJsonPathHLHTML(p) : esc(p));
    if(tag){
      if(sel.scope === 'body' && sel.isForm && sel.isFormJSON){
        tag.innerHTML = `正文 · 表单[${esc(sel.field || '')}] → <span class="ma-sel-path">${pathHL(sel.path || sel.key || '')}</span>`;
      } else if(sel.scope === 'body' && sel.isForm){
        tag.textContent = `正文 · 表单字段 ${sel.key}`;
      } else if(sel.scope === 'body' && sel.isJSON && (sel.path || sel.key)){
        tag.innerHTML = `正文 · <span class="ma-sel-path">${pathHL(sel.path || sel.key)}</span>`;
      } else {
        tag.textContent = `${scopeLabel} · ${sel.path || sel.key || '文本'}`;
      }
    }
    let showCreateMissing = false;

    if(sel.scope === 'query' || sel.scope === 'header'){
      const acts = [['set', '设置（覆盖/新增）'], ['replace', '局部替换'], ['remove', '删除']]
        .map(([v, l]) => `<option value="${v}"${b.action === v ? ' selected' : ''}>${l}</option>`).join('');
      let extra = '';
      if(b.action === 'set'){
        extra = `<div class="ma-bf"><label>名称</label><input class="re-input" id="maBKey" value="${esc(b.key)}" spellcheck="false"></div>`
          + `<div class="ma-bf"><label>目标值</label><input class="re-input" id="maBVal" value="${esc(b.value)}" placeholder="要改成的目标值" spellcheck="false"></div>`;
      } else if(b.action === 'replace'){
        extra = `<div class="ma-bf"><label>名称</label><input class="re-input" id="maBKey" value="${esc(b.key)}" spellcheck="false"></div>`
          + `<div class="ma-bf"><label>匹配</label><div class="re-mod-patwrap"><input class="re-input" id="maBPat" value="${esc(b.pattern)}" spellcheck="false">`
          + `<button class="re-mod-flag${b.caseSensitive ? ' on' : ''}" id="maBCs" type="button" title="区分大小写">Aa</button>`
          + `<button class="re-mod-flag${b.regex ? ' on' : ''}" id="maBRx" type="button" title="正则表达式">.*</button></div></div>`
          + `<div class="ma-bf"><label>替换为</label><input class="re-input" id="maBRep" value="${esc(b.replace)}" placeholder="正则支持 $1" spellcheck="false"></div>`;
      } else {
        extra = `<div class="ma-bf"><label>名称</label><input class="re-input" id="maBKey" value="${esc(b.key)}" spellcheck="false"></div>`
          + `<div class="ma-bf"><label>条件值</label><input class="re-input" id="maBVal" value="" placeholder="留空 = 无条件删除该键" spellcheck="false"></div>`;
      }
      body.innerHTML = `<div class="ma-bf"><label>动作</label><select data-qsel class="re-type" id="maBAct">${acts}</select></div>` + extra;
    } else if(sel.isForm){
      const acts = sel.isFormJSON
        ? [['formJsonSet', '表单 JSON 设置值'], ['formJsonRemove', '表单 JSON 删除'], ['formSet', '表单设置'], ['textReplace', '文本/正则替换']]
        : [['formSet', '表单设置'], ['formReplace', '表单局部替换'], ['formRemove', '表单删除'], ['textReplace', '文本/正则替换']];
      const actOpts = acts.map(([v, l]) => `<option value="${v}"${b.action === v ? ' selected' : ''}>${l}</option>`).join('');
      let extra = '';
      if(b.action === 'formJsonSet' || b.action === 'formJsonRemove'){
        const wildBtn = sel.wildPath
          ? `<button class="btn sm${sel.useWild ? ' primary' : ''}" id="maBWild" type="button" title="批量修改数组所有元素">通配 [*]</button>`
          : '';
        extra += `<div class="ma-bf"><label>表单字段</label><input class="re-input" id="maBField" value="${esc(b.field)}" placeholder="如 data 或 devDetail" spellcheck="false"></div>`;
        extra += `<div class="ma-bf"><label>JSON 路径</label><div class="ma-bf-row">${maPathInputHTML(b.key, 'JSON 路径（如 wayBillDatas[*].scan_type）')}${wildBtn}</div></div>`;
        if(b.action === 'formJsonSet'){
          showCreateMissing = true;
          const vtOpts = [['string', '字符串'], ['number', '数字'], ['boolean', '布尔'], ['null', 'null'], ['json', 'JSON']]
            .map(([v, l]) => `<option value="${v}"${b.valueType === v ? ' selected' : ''}>${l}</option>`).join('');
          const isJson = b.valueType === 'json';
          extra += `<div class="ma-bf${isJson ? ' ma-bf-top' : ''}"><label>类型</label><div class="ma-bf-row${isJson ? ' ma-bf-row-top' : ''}"><select data-qsel class="re-type ma-bvt" id="maBVt">${vtOpts}</select>${maRenderBuilderValCtrl(b)}</div></div>`;
        }
      } else if(b.action === 'formSet'){
        const fk = b.key || b.field || '';
        b.key = fk;
        extra = `<div class="ma-bf"><label>表单字段</label><input class="re-input" id="maBKey" value="${esc(fk)}" spellcheck="false"></div>`
          + `<div class="ma-bf"><label>目标值</label><input class="re-input" id="maBVal" value="${esc(b.value)}" placeholder="自动 URL 编码回写" spellcheck="false"></div>`;
      } else if(b.action === 'formReplace'){
        extra = `<div class="ma-bf"><label>表单字段</label><input class="re-input" id="maBKey" value="${esc(b.key)}" placeholder="留空 = 全部表单字段" spellcheck="false"></div>`
          + `<div class="ma-bf"><label>匹配</label><div class="re-mod-patwrap"><input class="re-input" id="maBPat" value="${esc(b.pattern)}" spellcheck="false">`
          + `<button class="re-mod-flag${b.caseSensitive ? ' on' : ''}" id="maBCs" type="button" title="区分大小写">Aa</button>`
          + `<button class="re-mod-flag${b.regex ? ' on' : ''}" id="maBRx" type="button" title="正则表达式">.*</button></div></div>`
          + `<div class="ma-bf"><label>替换为</label><input class="re-input" id="maBRep" value="${esc(b.replace)}" placeholder="正则支持 $1" spellcheck="false"></div>`;
      } else if(b.action === 'formRemove'){
        extra = `<div class="ma-bf"><label>表单字段</label><input class="re-input" id="maBKey" value="${esc(b.key)}" spellcheck="false"></div>`
          + `<div class="ma-bf"><label>条件值</label><input class="re-input" id="maBVal" value="" placeholder="留空 = 无条件删除该字段" spellcheck="false"></div>`;
      } else {
        extra += `<div class="ma-bf"><label>查找</label><div class="re-mod-patwrap"><input class="re-input" id="maBPat" value="${esc(b.pattern)}" spellcheck="false">`
          + `<button class="re-mod-flag${b.caseSensitive ? ' on' : ''}" id="maBCs" type="button" title="区分大小写">Aa</button>`
          + `<button class="re-mod-flag${b.regex ? ' on' : ''}" id="maBRx" type="button" title="正则表达式">.*</button></div></div>`
          + `<div class="ma-bf"><label>替换为</label><input class="re-input" id="maBRep" value="${esc(b.replace)}" placeholder="正则支持 $1" spellcheck="false"></div>`;
      }
      body.innerHTML = `<div class="ma-bf"><label>动作</label><select data-qsel class="re-type" id="maBAct">${actOpts}</select></div>` + extra;
    } else {
      const acts = sel.isJSON
        ? [['jsonSet', 'JSON 设置值'], ['jsonRemove', 'JSON 删除字段'], ['textReplace', '文本/正则替换']]
        : [['textReplace', '文本/正则替换']];
      const actOpts = acts.map(([v, l]) => `<option value="${v}"${b.action === v ? ' selected' : ''}>${l}</option>`).join('');
      let extra = '';
      if(b.action === 'jsonSet' || b.action === 'jsonRemove'){
        const wildBtn = sel.wildPath
          ? `<button class="btn sm${sel.useWild ? ' primary' : ''}" id="maBWild" type="button" title="批量修改数组所有元素">通配 [*]</button>`
          : '';
        extra += `<div class="ma-bf"><label>路径</label><div class="ma-bf-row">${maPathInputHTML(b.key, 'JSON 路径（如 data.ocr_config.address）')}${wildBtn}</div></div>`;
        if(b.action === 'jsonSet'){
          showCreateMissing = true;
          const vtOpts = [['string', '字符串'], ['number', '数字'], ['boolean', '布尔'], ['null', 'null'], ['json', 'JSON']]
            .map(([v, l]) => `<option value="${v}"${b.valueType === v ? ' selected' : ''}>${l}</option>`).join('');
          const isJson = b.valueType === 'json';
          extra += `<div class="ma-bf${isJson ? ' ma-bf-top' : ''}"><label>类型</label><div class="ma-bf-row${isJson ? ' ma-bf-row-top' : ''}"><select data-qsel class="re-type ma-bvt" id="maBVt">${vtOpts}</select>${maRenderBuilderValCtrl(b)}</div></div>`;
        }
      } else {
        extra += `<div class="ma-bf"><label>查找</label><div class="re-mod-patwrap"><input class="re-input" id="maBPat" value="${esc(b.pattern)}" spellcheck="false">`
          + `<button class="re-mod-flag${b.caseSensitive ? ' on' : ''}" id="maBCs" type="button" title="区分大小写">Aa</button>`
          + `<button class="re-mod-flag${b.regex ? ' on' : ''}" id="maBRx" type="button" title="正则表达式">.*</button></div></div>`
          + `<div class="ma-bf"><label>替换为</label><input class="re-input" id="maBRep" value="${esc(b.replace)}" placeholder="正则支持 $1" spellcheck="false"></div>`;
      }
      body.innerHTML = `<div class="ma-bf"><label>动作</label><select data-qsel class="re-type" id="maBAct">${actOpts}</select></div>` + extra;
    }

    if(footLeft){
      if(showCreateMissing){
        footLeft.innerHTML = `<label class="ma-foot-chk" title="字段不存在时自动新增；关闭则仅修改已有字段"><input type="checkbox" id="maBCm"${b.createMissing ? ' checked' : ''}>自动新增</label>`;
      } else {
        footLeft.innerHTML = '<span class="ma-builder-hint">推送后自动写入重写详情并刷新 Diff</span>';
      }
    }

    if(typeof qsEnhance === 'function') qsEnhance(body);
    if(typeof bindJsonPathInputs === 'function') bindJsonPathInputs(body);
    const jwrap = body.querySelector('[data-json-wrap="1"]');
    if(jwrap && typeof bindJsonValWidget === 'function'){
      bindJsonValWidget(jwrap, {
        onValue: (next) => { b.value = next; },
      });
    }

    const bind = (id, ev, fn) => { const el = $(id); if(el) el.addEventListener(ev, fn); };
    bind('#maBAct', 'change', (e) => {
      b.action = e.target.value;
      if(b.action === 'remove' || b.action === 'formRemove') b.value = '';
      if((b.action === 'formJsonSet' || b.action === 'formJsonRemove') && sel.isFormJSON){
        b.field = sel.field || b.field || '';
        b.key = (sel.useWild && sel.wildPath) ? sel.wildPath : (sel.path || '');
      } else if(b.action === 'formSet' && sel.isForm){
        b.key = sel.field || sel.key || '';
      }
      renderBuilder();
    });
    bind('#maBField', 'input', (e) => { b.field = e.target.value; });
    bind('#maBKey', 'input', (e) => { b.key = e.target.value; });
    bind('#maBVal', 'input', (e) => { b.value = e.target.value; });
    bind('#maBVal', 'change', (e) => { b.value = e.target.value; });
    bind('#maBVt', 'change', (e) => {
      b.valueType = e.target.value;
      if(b.valueType === 'boolean' && b.value !== 'true' && b.value !== 'false') b.value = 'true';
      renderBuilder();
    });
    bind('#maBCm', 'change', (e) => { b.createMissing = e.target.checked; });
    bind('#maBPat', 'input', (e) => { b.pattern = e.target.value; });
    bind('#maBRep', 'input', (e) => { b.replace = e.target.value; });
    bind('#maBCs', 'click', () => { b.caseSensitive = !b.caseSensitive; $('#maBCs').classList.toggle('on', b.caseSensitive); });
    bind('#maBRx', 'click', () => { b.regex = !b.regex; $('#maBRx').classList.toggle('on', b.regex); });
    bind('#maBWild', 'click', () => {
      sel.useWild = !sel.useWild;
      b.key = sel.useWild ? sel.wildPath : sel.path;
      renderBuilder();
    });

    if(sec){
      sec.scrollTop = savedScroll;
      requestAnimationFrame(() => { sec.scrollTop = savedScroll; });
    }
  }

  function pushBuiltOp(){
    if(!st.selected) return;
    const b = st.builder;
    const op = {
      scope: st.selected.scope,
      action: b.action,
      key: String(b.key || '').trim(),
      value: String(b.value || ''),
      enabled: true,
    };
    if(b.action === 'replace' || b.action === 'textReplace' || b.action === 'formReplace'){
      if(!b.pattern){ toast('请填写匹配/查找内容'); return; }
      op.pattern = b.pattern;
      op.replace = b.replace;
      op.regex = !!b.regex;
      op.caseSensitive = !!b.caseSensitive;
    } else if(b.action === 'jsonSet' || b.action === 'formJsonSet'){
      if(b.action === 'formJsonSet'){
        op.field = String(b.field || '').trim();
        if(!op.field){ toast('请填写表单字段名'); return; }
      }
      if(!op.key){ toast('请填写 JSON 路径'); return; }
      op.valueType = b.valueType || 'string';
      op.createMissing = !!b.createMissing;
      if(op.valueType === 'null') op.value = '';
    } else if(b.action === 'formJsonRemove'){
      op.field = String(b.field || '').trim();
      if(!op.field){ toast('请填写表单字段名'); return; }
      if(!op.key){ toast('请填写 JSON 路径'); return; }
    } else {
      if(!op.key){ toast('请填写名称/路径'); return; }
    }

    if(isStandaloneWin()){
      sendRemoteCmd('addOp', { op }, (ack) => {
        if(ack && ack.ok){
          bumpApplied(1);
          toast(ack.msg || '已推送到重写详情');
        } else {
          toast((ack && ack.msg) || '推送失败');
        }
      }, () => {
        toast('未检测到已打开的重写详情窗，请确认重写详情窗未关闭');
      });
    } else {
      const res = applyOpToHost(op);
      if(res.ok){
        bumpApplied(1);
        toast(res.msg);
        schedulePreview();
      } else {
        toast(res.msg);
      }
    }
  }

  // ---- 右下：后端同源实时 Diff 试算 ----
  function diffKVLists(before, after){
    const bMap = new Map();
    const aMap = new Map();
    (before || []).forEach(x => {
      const k = x.key.toLowerCase();
      bMap.set(k, (bMap.get(k) || []).concat([x]));
    });
    (after || []).forEach(x => {
      const k = x.key.toLowerCase();
      aMap.set(k, (aMap.get(k) || []).concat([x]));
    });
    const rows = [];
    const seen = new Set();
    const allKeys = [];
    (before || []).forEach(x => { const k = x.key.toLowerCase(); if(!seen.has(k)){ seen.add(k); allKeys.push(k); } });
    (after || []).forEach(x => { const k = x.key.toLowerCase(); if(!seen.has(k)){ seen.add(k); allKeys.push(k); } });

    for(const k of allKeys){
      const bs = bMap.get(k) || [];
      const as = aMap.get(k) || [];
      const bStr = bs.map(x => x.value).join(', ');
      const aStr = as.map(x => x.value).join(', ');
      const dispKey = (as[0] && as[0].key) || (bs[0] && bs[0].key) || k;
      if(!bs.length && as.length){
        rows.push({ kind: 'add', key: dispKey, after: aStr });
      } else if(bs.length && !as.length){
        rows.push({ kind: 'del', key: dispKey, before: bStr });
      } else if(bStr !== aStr){
        rows.push({ kind: 'mod', key: dispKey, before: bStr, after: aStr });
      }
    }
    return rows;
  }

  function prettyMaybeJSON(s){
    const t = String(s || '').trim();
    if(!t) return '';
    if(t[0] === '{' || t[0] === '['){
      try{ return JSON.stringify(JSON.parse(t), null, 2); }catch(e){}
    }
    return String(s || '');
  }

  function canonicalizeJSONValue(val){
    if(Array.isArray(val)) return val.map(canonicalizeJSONValue);
    if(val && typeof val === 'object'){
      const out = {};
      const keys = Object.keys(val).sort();
      for(let i = 0; i < keys.length; i++){
        out[keys[i]] = canonicalizeJSONValue(val[keys[i]]);
      }
      return out;
    }
    return val;
  }

  function prepareDiffTextPair(beforeText, afterText){
    const bt = String(beforeText == null ? '' : beforeText).replace(/\r\n/g, '\n');
    const at = String(afterText == null ? '' : afterText).replace(/\r\n/g, '\n');
    const bTrim = bt.trim();
    const aTrim = at.trim();
    if((bTrim[0] === '{' || bTrim[0] === '[') && (aTrim[0] === '{' || aTrim[0] === '[')){
      try{
        const bObj = canonicalizeJSONValue(JSON.parse(bTrim));
        const aObj = canonicalizeJSONValue(JSON.parse(aTrim));
        return {
          isJSON: true,
          before: JSON.stringify(bObj, null, 2),
          after: JSON.stringify(aObj, null, 2),
        };
      }catch(e){}
    }
    return { isJSON: false, before: bt, after: at };
  }

  function lcsDiffSegment(a, b, offA, offB){
    const m = a.length, n = b.length;
    if(!m && !n) return [];
    if(!m) return b.map((t, j) => ({ kind: 'add', text: t, lineB: offB + j + 1 }));
    if(!n) return a.map((t, i) => ({ kind: 'del', text: t, lineA: offA + i + 1 }));

    // 精确 DP LCS（小中规模直接精确求解；超大规模回退锚点分段避免阻塞）
    if(m * n <= 400000){
      const cols = n + 1;
      const dp = new Int32Array((m + 1) * cols);
      for(let i = m - 1; i >= 0; i--){
        const row = i * cols;
        const nextRow = (i + 1) * cols;
        for(let j = n - 1; j >= 0; j--){
          if(a[i] === b[j]){
            dp[row + j] = dp[nextRow + j + 1] + 1;
          } else {
            const down = dp[nextRow + j];
            const right = dp[row + j + 1];
            dp[row + j] = down >= right ? down : right;
          }
        }
      }
      const ops = [];
      let i = 0, j = 0;
      while(i < m && j < n){
        if(a[i] === b[j]){
          ops.push({ kind: 'eq', text: a[i], lineA: offA + i + 1, lineB: offB + j + 1 });
          i++; j++;
        } else if(dp[(i + 1) * cols + j] >= dp[i * cols + j + 1]){
          ops.push({ kind: 'del', text: a[i], lineA: offA + i + 1 });
          i++;
        } else {
          ops.push({ kind: 'add', text: b[j], lineB: offB + j + 1 });
          j++;
        }
      }
      while(i < m){ ops.push({ kind: 'del', text: a[i], lineA: offA + i + 1 }); i++; }
      while(j < n){ ops.push({ kind: 'add', text: b[j], lineB: offB + j + 1 }); j++; }
      return ops;
    }

    // 超大文本保护：用唯一行作为锚点切分后逐段比较
    const countA = new Map();
    const countB = new Map();
    for(let i = 0; i < m; i++) countA.set(a[i], (countA.get(a[i]) || 0) + 1);
    for(let j = 0; j < n; j++) countB.set(b[j], (countB.get(b[j]) || 0) + 1);
    const posB = new Map();
    for(let j = 0; j < n; j++){
      if(countB.get(b[j]) === 1 && countA.get(b[j]) === 1) posB.set(b[j], j);
    }
    const anchors = [];
    let lastJ = -1;
    for(let i = 0; i < m; i++){
      const j = posB.get(a[i]);
      if(j !== undefined && j > lastJ){
        anchors.push([i, j]);
        lastJ = j;
      }
    }
    const ops = [];
    let prevI = 0, prevJ = 0;
    for(let k = 0; k < anchors.length; k++){
      const [ai, aj] = anchors[k];
      if(ai > prevI || aj > prevJ){
        const subA = a.slice(prevI, ai);
        const subB = b.slice(prevJ, aj);
        if(subA.length * subB.length <= 400000){
          ops.push(...lcsDiffSegment(subA, subB, offA + prevI, offB + prevJ));
        } else {
          for(let x = 0; x < subA.length; x++) ops.push({ kind: 'del', text: subA[x], lineA: offA + prevI + x + 1 });
          for(let y = 0; y < subB.length; y++) ops.push({ kind: 'add', text: subB[y], lineB: offB + prevJ + y + 1 });
        }
      }
      ops.push({ kind: 'eq', text: a[ai], lineA: offA + ai + 1, lineB: offB + aj + 1 });
      prevI = ai + 1;
      prevJ = aj + 1;
    }
    if(prevI < m || prevJ < n){
      const subA = a.slice(prevI);
      const subB = b.slice(prevJ);
      if(subA.length * subB.length <= 400000){
        ops.push(...lcsDiffSegment(subA, subB, offA + prevI, offB + prevJ));
      } else {
        for(let x = 0; x < subA.length; x++) ops.push({ kind: 'del', text: subA[x], lineA: offA + prevI + x + 1 });
        for(let y = 0; y < subB.length; y++) ops.push({ kind: 'add', text: subB[y], lineB: offB + prevJ + y + 1 });
      }
    }
    return ops;
  }

  function computeLineDiffOps(beforeText, afterText){
    const pair = prepareDiffTextPair(beforeText, afterText);
    const a = pair.before.split('\n');
    const b = pair.after.split('\n');
    let start = 0;
    while(start < a.length && start < b.length && a[start] === b[start]) start++;
    let endA = a.length - 1;
    let endB = b.length - 1;
    while(endA >= start && endB >= start && a[endA] === b[endB]){
      endA--; endB--;
    }

    const ops = [];
    for(let i = 0; i < start; i++){
      ops.push({ kind: 'eq', text: a[i], lineA: i + 1, lineB: i + 1 });
    }
    if(start <= endA || start <= endB){
      ops.push(...lcsDiffSegment(a.slice(start, endA + 1), b.slice(start, endB + 1), start, start));
    }
    for(let i = endA + 1, j = endB + 1; i < a.length; i++, j++){
      ops.push({ kind: 'eq', text: a[i], lineA: i + 1, lineB: j + 1 });
    }

    return { isJSON: pair.isJSON, ops: normalizeJSONCommaNoise(ops, pair.isJSON) };
  }

  function normalizeJSONCommaNoise(ops, isJSON){
    if(!isJSON || !ops.length) return ops;
    const out = [];
    let i = 0;
    while(i < ops.length){
      if(ops[i].kind === 'eq'){
        out.push(ops[i++]);
        continue;
      }
      const dels = [];
      const adds = [];
      while(i < ops.length && ops[i].kind !== 'eq'){
        if(ops[i].kind === 'del') dels.push(ops[i]);
        else adds.push(ops[i]);
        i++;
      }
      if(!dels.length || !adds.length){
        out.push(...dels, ...adds);
        continue;
      }
      // 过滤因 JSON 末项增删导致前一行仅多/少一个末尾逗号的纯噪点
      const usedAdd = new Set();
      const matched = [];
      const remDels = [];
      for(let d = 0; d < dels.length; d++){
        const dCore = dels[d].text.replace(/,\s*$/, '');
        let hit = -1;
        for(let a = 0; a < adds.length; a++){
          if(usedAdd.has(a)) continue;
          if(adds[a].text.replace(/,\s*$/, '') === dCore){
            hit = a;
            break;
          }
        }
        if(hit >= 0){
          usedAdd.add(hit);
          matched.push({ kind: 'eq', text: adds[hit].text, lineA: dels[d].lineA, lineB: adds[hit].lineB });
        } else {
          remDels.push(dels[d]);
        }
      }
      const remAdds = adds.filter((_, idx) => !usedAdd.has(idx));
      out.push(...matched, ...remDels, ...remAdds);
    }
    return out;
  }

  function computeInlineCharDiff(beforeStr, afterStr){
    const a = String(beforeStr == null ? '' : beforeStr);
    const b = String(afterStr == null ? '' : afterStr);
    if(a === b) return { delHtml: esc(a), addHtml: esc(b) };
    let pre = 0;
    const minLen = Math.min(a.length, b.length);
    while(pre < minLen && a.charCodeAt(pre) === b.charCodeAt(pre)) pre++;
    let suf = 0;
    while(suf < (minLen - pre) && a.charCodeAt(a.length - 1 - suf) === b.charCodeAt(b.length - 1 - suf)) suf++;
    const aMid = a.slice(pre, a.length - suf);
    const bMid = b.slice(pre, b.length - suf);
    const preEsc = esc(a.slice(0, pre));
    const sufEsc = esc(suf > 0 ? a.slice(a.length - suf) : '');
    const delHtml = preEsc + (aMid ? `<mark class="ma-dl-chg">${esc(aMid)}</mark>` : '') + sufEsc;
    const addHtml = preEsc + (bMid ? `<mark class="ma-dl-chg">${esc(bMid)}</mark>` : '') + sufEsc;
    return { delHtml, addHtml };
  }

  function buildDiffRows(ops, showContext, hlDiffLine){
    const maxRows = 260;
    const ctxRadius = 2;
    const n = ops.length;
    const isChanged = ops.map(o => o.kind !== 'eq');
    let changedTotal = 0;
    for(let i = 0; i < n; i++) if(isChanged[i]) changedTotal++;
    if(!changedTotal) return [];

    // 为相邻成对的 del/add 块生成行内字符级高亮 HTML
    const inlineHtml = new Array(n);
    let idx = 0;
    while(idx < n){
      if(ops[idx].kind === 'eq'){ idx++; continue; }
      const delIdx = [];
      const addIdx = [];
      while(idx < n && ops[idx].kind !== 'eq'){
        if(ops[idx].kind === 'del') delIdx.push(idx);
        else addIdx.push(idx);
        idx++;
      }
      const pairLen = Math.min(delIdx.length, addIdx.length);
      if(pairLen > 0 && delIdx.length === addIdx.length){
        for(let k = 0; k < pairLen; k++){
          const di = delIdx[k], ai = addIdx[k];
          const cd = computeInlineCharDiff(ops[di].text, ops[ai].text);
          inlineHtml[di] = cd.delHtml;
          inlineHtml[ai] = cd.addHtml;
        }
      }
    }

    const keep = new Uint8Array(n);
    for(let i = 0; i < n; i++){
      if(!isChanged[i]) continue;
      keep[i] = 1;
      if(showContext){
        for(let d = 1; d <= ctxRadius; d++){
          if(i - d >= 0) keep[i - d] = 1;
          if(i + d < n) keep[i + d] = 1;
        }
      }
    }

    const rows = [];
    let skipped = 0;
    let seenAny = false;
    for(let i = 0; i < n && rows.length < maxRows; i++){
      if(!keep[i]){
        skipped++;
        continue;
      }
      if(skipped > 0 && seenAny){
        rows.push({ kind: 'gap', count: skipped });
      }
      skipped = 0;
      seenAny = true;
      const op = ops[i];
      if(op.kind === 'eq'){
        rows.push({ kind: 'ctx', line: op.lineB || op.lineA || '', html: hlDiffLine(op.text) || ' ' });
      } else {
        const html = inlineHtml[i] != null ? inlineHtml[i] : (hlDiffLine(op.text) || ' ');
        rows.push({ kind: op.kind, line: op.kind === 'del' ? op.lineA : op.lineB, html });
      }
    }
    if(rows.length >= maxRows){
      rows.push({ kind: 'gap', text: '差异过多，仅展示前 ' + maxRows + ' 行' });
    }
    return rows;
  }

  function copyPreviewAfter(){
    const p = st.previewData;
    if(!p || !p.ok) return;
    if(p.bodyChanged){
      const pretty = prettyMaybeJSON(p.afterBody);
      maCopyText(pretty, '已复制修改后的正文');
    } else if(p.headerChanged){
      const txt = (p.afterHeaders || []).map(x => `${x.key}: ${x.value}`).join('\n');
      maCopyText(txt, '已复制修改后的头部');
    } else if(p.queryChanged){
      maCopyText(p.afterQuery || '', '已复制修改后的参数');
    }
  }

  function renderHitsPanel(){
    const panel = $('#maHitsPanel');
    const pill = $('#maHitPill');
    const p = st.previewData;
    const hits = (p && p.ok && Array.isArray(p.opHits)) ? p.opHits : [];
    if(pill) pill.classList.toggle('open', !!(st.hitsExpanded && hits.length));
    if(!panel) return;
    if(!st.hitsExpanded || !hits.length){
      panel.hidden = true;
      panel.innerHTML = '';
      return;
    }
    panel.hidden = false;
    panel.innerHTML = hits.map((h, i) => {
      let badgeCls = 'miss';
      let badgeTxt = '未命中';
      if(h.error){ badgeCls = 'err'; badgeTxt = '报错'; }
      else if(!h.enabled){ badgeCls = 'off'; badgeTxt = '已禁用'; }
      else if(h.changed){ badgeCls = 'ok'; badgeTxt = '已命中'; }
      const errHtml = h.error ? `<span class="ma-hit-err">${esc(h.error)}</span>` : '';
      const sumHtml = typeof renderModSummaryHLHTML === 'function'
        ? renderModSummaryHLHTML(h.summary || '')
        : esc(h.summary || '');
      return `<div class="ma-hit-row">`
        + `<span class="ma-hit-idx tabular-nums">#${i + 1}</span>`
        + `<span class="ma-hit-st ${badgeCls}">${badgeTxt}</span>`
        + `<span class="ma-hit-sum" data-tip="${esc(h.summary || '')}">${sumHtml}</span>`
        + errHtml
        + `</div>`;
    }).join('');
  }

  function renderPreviewDiff(){
    const body = $('#maDiffBody');
    const pill = $('#maHitPill');
    const ctxBtn = $('#maDiffCtxBtn');
    const copyBtn = $('#maDiffCopyBtn');
    if(!body) return;
    const p = st.previewData;
    const ctx = getRuleCtx();
    const totalMods = (ctx.mods || []).filter(m => m && m.enabled !== false && (typeof isModOpBlank !== 'function' || !isModOpBlank(m))).length;

    if(ctxBtn){
      ctxBtn.classList.toggle('on', !!st.diffContext);
      ctxBtn.textContent = st.diffContext ? '带上下文' : '仅看变更';
    }

    if(!p || !p.ok){
      if(pill){ pill.textContent = '等待样本'; pill.className = 'ma-hit-pill tabular-nums'; }
      if(copyBtn) copyBtn.hidden = true;
      st.hitsExpanded = false;
      renderHitsPanel();
      body.innerHTML = '<div class="da-empty">载入抓包或粘贴报文后，此处实时展示所有修改规则的前后 Diff</div>';
      return;
    }

    const errs = (p.opHits || []).filter(h => h.error);
    const hasHits = Array.isArray(p.opHits) && p.opHits.length > 0;
    if(pill){
      if(errs.length){
        pill.textContent = `语法错误 ${errs.length} 条`;
        pill.className = 'ma-hit-pill err tabular-nums' + (hasHits ? ' clickable' : '');
      } else if(p.changedCount > 0){
        pill.textContent = `命中 ${p.changedCount} / ${totalMods} 条`;
        pill.className = 'ma-hit-pill ok tabular-nums' + (hasHits ? ' clickable' : '');
      } else {
        pill.textContent = `命中 0 / ${totalMods} 条`;
        pill.className = 'ma-hit-pill tabular-nums' + (hasHits ? ' clickable' : '');
      }
    }
    if(copyBtn){
      copyBtn.hidden = !(p.queryChanged || p.headerChanged || p.bodyChanged);
    }
    renderHitsPanel();

    let html = '';
    if(errs.length){
      html += '<div class="ma-diff-errs">' + errs.map(e =>
        `<div class="ma-diff-err">规则「${esc(e.summary)}」报错：${esc(e.error)}</div>`
      ).join('') + '</div>';
    }

    if(!p.queryChanged && !p.headerChanged && !p.bodyChanged){
      html += `<div class="da-empty">${totalMods ? '当前修改规则对本样本未产生任何变更' : '重写详情中暂无修改规则，请在左侧点选字段推送或直接在重写详情中添加'}</div>`;
      body.innerHTML = html;
      return;
    }

    const renderKVBlock = (title, diffs, isHdr) => {
      if(!diffs.length) return '';
      const kCls = isHdr ? 'ma-dl-k is-hdr' : 'ma-dl-k';
      const mkLine = (kind, key, valHtml) =>
        `<div class="ma-dl ${kind}">`
        + `<span class="ma-dl-sign">${kind === 'add' ? '+' : '-'}</span>`
        + `<span class="ma-dl-code"><span class="${kCls}">${esc(key)}</span><span class="ma-dl-sep">: </span><span class="ma-dl-v">${valHtml}</span></span>`
        + `</div>`;
      return `<div class="ma-diff-blk"><div class="ma-diff-title">${title}</div>`
        + diffs.map(r => {
          if(r.kind === 'add') return mkLine('add', r.key, esc(r.after));
          if(r.kind === 'del') return mkLine('del', r.key, esc(r.before));
          const cd = computeInlineCharDiff(r.before, r.after);
          return mkLine('del', r.key, cd.delHtml) + mkLine('add', r.key, cd.addHtml);
        }).join('') + `</div>`;
    };

    if(p.queryChanged){
      html += renderKVBlock('URL 参数变更', diffKVLists(p.beforeQItems, p.afterQItems), false);
    }
    if(p.headerChanged){
      html += renderKVBlock(p.side === 'response' ? '响应头变更' : '请求头变更', diffKVLists(p.beforeHeaders, p.afterHeaders), true);
    }
    const renderFormBodyDiff = (blkTitle) => {
      const bf = Array.isArray(p.beforeFormFields) ? p.beforeFormFields : [];
      const af = Array.isArray(p.afterFormFields) ? p.afterFormFields : [];
      const usedAfter = new Set();
      const plainDiffs = [];
      const jsonDiffs = [];
      let unchangedCount = 0;

      bf.forEach(bItem => {
        const matchIdx = af.findIndex((aItem, idx) => !usedAfter.has(idx) && aItem.key === bItem.key);
        if(matchIdx < 0){
          if(bItem.isJSON) jsonDiffs.push({ kind: 'del', key: bItem.key, before: bItem.value, after: '' });
          else plainDiffs.push({ kind: 'del', key: bItem.key, before: bItem.value, after: '' });
          return;
        }
        usedAfter.add(matchIdx);
        const aItem = af[matchIdx];
        if(bItem.value === aItem.value){
          unchangedCount++;
          return;
        }
        if(bItem.isJSON || aItem.isJSON){
          jsonDiffs.push({ kind: 'mod', key: bItem.key, before: bItem.value, after: aItem.value });
        } else {
          plainDiffs.push({ kind: 'mod', key: bItem.key, before: bItem.value, after: aItem.value });
        }
      });
      af.forEach((aItem, idx) => {
        if(usedAfter.has(idx)) return;
        if(aItem.isJSON) jsonDiffs.push({ kind: 'add', key: aItem.key, before: '', after: aItem.value });
        else plainDiffs.push({ kind: 'add', key: aItem.key, before: '', after: aItem.value });
      });

      if(!plainDiffs.length && !jsonDiffs.length) return '';

      let out = '';
      if(plainDiffs.length){
        out += renderKVBlock(blkTitle + ' · 表单字段', plainDiffs, false);
      }
      const hlJsonLine = (text) => {
        if(typeof syntaxLine === 'function') return syntaxLine(text);
        const lines = maHighlightLines(text, 'json');
        return lines[0] != null ? lines[0] : esc(text);
      };
      jsonDiffs.forEach(jd => {
        const tag = jd.kind === 'add' ? '（新增）' : (jd.kind === 'del' ? '（删除）' : '');
        const title = `${blkTitle} · 表单 JSON「${esc(jd.key)}」${tag}`;
        const bPretty = jd.before ? prettyMaybeJSON(jd.before) : '';
        const aPretty = jd.after ? prettyMaybeJSON(jd.after) : '';
        const bLines = bPretty ? bPretty.split('\n') : [];
        const aLines = aPretty ? aPretty.split('\n') : [];
        const { ops } = computeLineDiffOps(bPretty, aPretty);
        const rows = jd.kind === 'add'
          ? aLines.map((ln, idx) => ({ kind: 'add', line: idx + 1, html: hlJsonLine(ln) }))
          : jd.kind === 'del'
            ? bLines.map((ln, idx) => ({ kind: 'del', line: idx + 1, html: hlJsonLine(ln) }))
            : buildDiffRows(ops, st.diffContext, hlJsonLine);
        out += `<div class="ma-diff-blk"><div class="ma-diff-title">${title}</div>`
          + (rows.length ? rows.map(r => {
              if(r.kind === 'gap'){
                const msg = r.text || `··· 省略 ${r.count} 行未变更内容 ···`;
                return `<div class="ma-dl-gap">${esc(msg)}</div>`;
              }
              const sign = r.kind === 'add' ? '+' : (r.kind === 'del' ? '-' : ' ');
              const ln = r.line ? `<span class="ma-dl-ln tabular-nums">${r.line}</span>` : '';
              return `<div class="ma-dl ${r.kind}">`
                + ln
                + `<span class="ma-dl-sign">${sign}</span>`
                + `<span class="ma-dl-code">${r.html}</span>`
                + `</div>`;
            }).join('') : '<div class="da-empty">JSON 内容无实质变更</div>')
          + `</div>`;
      });
      if(unchangedCount > 0){
        out += `<div class="ma-dl-gap ma-form-diff-unchanged">其余 ${unchangedCount} 个表单字段未变更</div>`;
      }
      return out;
    };

    if(p.bodyChanged){
      const blkTitle = p.side === 'response' ? '响应体变更' : '请求体变更';
      const formDiffHtml = (p.beforeBodyIsForm || p.afterBodyIsForm) ? renderFormBodyDiff(blkTitle) : '';
      if(formDiffHtml){
        html += formDiffHtml;
      } else {
        const { ops } = computeLineDiffOps(p.beforeBody, p.afterBody);
        const bodyLang = maDetectBodyLang(st.inspectData);
        const hlDiffLine = (text) => {
          if(bodyLang === 'json' && typeof syntaxLine === 'function'){
            return syntaxLine(text);
          }
          const lines = maHighlightLines(text, bodyLang);
          return lines[0] != null ? lines[0] : esc(text);
        };
        const rows = buildDiffRows(ops, st.diffContext, hlDiffLine);
        if(!rows.length){
          html += `<div class="ma-diff-blk"><div class="ma-diff-title">${blkTitle}</div><div class="da-empty">正文内容无实质变更（仅格式或键序差异）</div></div>`;
        } else {
          html += `<div class="ma-diff-blk"><div class="ma-diff-title">${blkTitle}</div>`
            + rows.map(r => {
              if(r.kind === 'gap'){
                const msg = r.text || `··· 省略 ${r.count} 行未变更内容 ···`;
                return `<div class="ma-dl-gap">${esc(msg)}</div>`;
              }
              const sign = r.kind === 'add' ? '+' : (r.kind === 'del' ? '-' : ' ');
              const ln = r.line ? `<span class="ma-dl-ln tabular-nums">${r.line}</span>` : '';
              return `<div class="ma-dl ${r.kind}">`
                + ln
                + `<span class="ma-dl-sign">${sign}</span>`
                + `<span class="ma-dl-code">${r.html}</span>`
                + `</div>`;
            }).join('') + `</div>`;
        }
      }
    }
    body.innerHTML = html;
  }

  // ---- 打开 / 关闭 / 独立窗初始化 ----
  function openModifyAssist(){
    ensureHostBridge();
    const ctxMsg = buildHostCtxMsg();
    postMaMsg(ctxMsg);
    if(typeof window.openModifyAssistWindow === 'function'){
      const sideText = ctxMsg.reType === 'modifyResponse' ? '修改响应' : '修改请求';
      const title = '修改助手（' + sideText + '） — qing';
      let opened = false;
      try{ opened = !!window.openModifyAssistWindow(MA_HOST_SID, title); }catch(e){}
      if(opened) return;
    }

    // 浏览器兜底：页内模态弹窗
    st.standalone = false;
    ensureModAssistDlg();
    st.open = true;
    st.appliedCount = 0;
    bumpApplied(0);
    syncHeaderMeta();
    const tabs = allowedTabs();
    if(!tabs.some(([t]) => t === st.activeTab)) st.activeTab = tabs[0][0];
    $('#reModAssistOv').classList.add('show');
    $('#reModAssistDlg').classList.add('show');
    requestAnimationFrame(() => renderTabsSeg(false));
    renderBuilder();
    loadRecentFlows(true);
    if(st.flowId || st.raw) runInspect();
    else renderPreviewDiff();
  }

  function closeModifyAssist(){
    if(isStandaloneWin()){
      try{
        if(typeof window.winClose === 'function'){ window.winClose(); return; }
        if(typeof window.childWinClose === 'function'){ window.childWinClose(); return; }
      }catch(e){}
      window.close();
      return;
    }
    st.open = false;
    const ov = $('#reModAssistOv'), d = $('#reModAssistDlg');
    if(ov) ov.classList.remove('show');
    if(d) d.classList.remove('show');
  }

  async function initModifyAssistWindow(){
    st.standalone = true;
    st.open = true;
    document.body.classList.add('modassistwin');

    try{ const t = localStorage.getItem(THEME_KEY); if(t) applyTheme(t, false); }catch(e){}
    if(typeof applyMotionMode === 'function'){
      try{ applyMotionMode(localStorage.getItem(MOTION_KEY) || 'system', false); }catch(e){}
    }
    if(typeof initAccent === 'function') initAccent();
    if(typeof initSurface === 'function') initSurface();
    try{
      const tr = await fetch(CORE + '/api/theme');
      if(tr.ok) applyThemeKernel(await tr.json());
    }catch(e){}

    const stored = readStoredCtx();
    st.hostSid = (typeof MOD_ASSIST_SID === 'string' && MOD_ASSIST_SID) ? MOD_ASSIST_SID : (stored && stored.sid) || '';
    if(stored && (!st.hostSid || stored.sid === st.hostSid)){
      st.remoteCtx = stored;
    }

    const ch = getMaChannel();
    if(ch) ch.addEventListener('message', (e) => handleStandaloneMsg(e.data));
    window.addEventListener('storage', (e) => {
      if(e.key === THEME_KEY && e.newValue){ applyTheme(e.newValue, false); return; }
      if(typeof MOTION_KEY !== 'undefined' && e.key === MOTION_KEY && typeof applyMotionMode === 'function'){
        applyMotionMode(e.newValue || 'system', false); return;
      }
      if(e.key === ACCENT_KEY){ if(typeof initAccent === 'function') initAccent(); return; }
      if(e.key === SURFACE_KEY || e.key === GLASS_ALPHA_KEY){ if(typeof initSurface === 'function') initSurface(); return; }
      if((e.key === MA_CTX_KEY || e.key === MA_ACK_KEY) && e.newValue){
        try{ handleStandaloneMsg(JSON.parse(e.newValue)); }catch(err){}
      }
    });

    ensureModAssistDlg();
    $('#reModAssistDlg').classList.add('show');
    st.appliedCount = 0;
    bumpApplied(0);
    syncHeaderMeta();

    if(st.hostSid){
      postMaMsg({ type: 'cmd', ts: Date.now(), sid: st.hostSid, reqId: 'ping-' + Date.now(), action: 'ping' });
    }

    requestAnimationFrame(() => renderTabsSeg(false));
    renderBuilder();
    await loadRecentFlows(true);
    if(!st.inspectData) renderBrowser();
    if(!st.previewData) renderPreviewDiff();
    if(typeof hideBootMask === 'function') hideBootMask();
  }

  window.openModifyAssist = openModifyAssist;
  window.closeModifyAssist = closeModifyAssist;
  window.initModifyAssistWindow = initModifyAssistWindow;
  window.__qingModAssistHostSync = scheduleHostCtxPush;
})();
