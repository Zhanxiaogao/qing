// ---------- 悬停提示（全站唯一浮层 #rcTip）----------
// 悬停提示行为约定。要点：
// ① 内容型（有文本）：只有「真的显示不全」（scrollWidth > clientWidth）才提示，未截断不弹。
// ② 操作型（图标/按钮，无文本）：一律提示 —— 图标没有文字，截断判据套不上。
// ③ 显式 data-tip 优先；data-tip-always="1" 表示「真值不在可见文本里」（如网关匹配格），也一律提示。
// ④ 长文本换行，超出高度时可进入提示并纵向滚动。
// ⑤ 指针锚定：位置 = 显示时的指针坐标，显示后不跟随。
// ⑥ 300ms 统一延迟；Esc 只收提示（stopImmediatePropagation），不连带关菜单。
// RCTIP / mountTooltips / THEME_KEY / applyTheme* / syncThemeFromKernel / ACCENT_KEY / SURFACE_KEY / initAccent / initSurface / bindTheme 已迁至常驻脚本 child_shared.js。

// ---------- 动态替换「变量助手」（替换请求·动态请求 / 替换响应·动态响应共用）----------
// 设计要点：
// 1. 解析、反查与模板试算 100% 走后端同源 API（/api/rewrite/dynamic/inspect & /recent），
//    直接复用 Go 内核 dynamic_response.go 的 newReqContext / renderExpr / renderDynamicResponse；
// 2. 支持「最近抓包一键载入」「粘贴原始请求 + 取值前缀切换」「目标值反查 + 解析树点选」双模式；
// 3. 正文替换采用 JSON 词法扫描（绝不误伤键名、跳过已有 {{...}}、智能处理 ["原值"] 与引号），
//    替换前展示前后对比与后端同源试算结果；操作后保持弹窗打开以便连续处理多个字段。
(function(){
  function getDaScopes(){
    return [
      ['auto', QI18N.t('da.auto_lbl')],
      ['data', 'req.data'],
      ['json', 'req.json'],
      ['form', 'req.form'],
      ['query', 'req.query'],
      ['headers', 'req.headers'],
    ];
  }
  const DA_FMT_LABEL = {
    get flow(){ return QI18N.t('da.fmt_flow'); },
    get http(){ return QI18N.t('da.fmt_http'); },
    get json(){ return QI18N.t('ma.fmt_json'); },
    get data(){ return QI18N.t('da.fmt_data'); },
    get form(){ return QI18N.t('da.fmt_form'); },
    get multipart(){ return QI18N.t('da.fmt_multipart'); },
    get query(){ return QI18N.t('re.url_query'); },
    get headers(){ return QI18N.t('fl.find_req_header'); },
    get text(){ return QI18N.t('ma.fmt_text'); },
    get empty(){ return QI18N.t('da.fmt_empty'); },
  };
  const DA_MATCH_LABEL = {
    get exact_value(){ return QI18N.t('da.match_exact_val'); },
    get list_item(){ return QI18N.t('da.match_list_item'); },
    get exact_key(){ return QI18N.t('da.match_exact_key'); },
    get contains_value(){ return QI18N.t('da.match_contains_val'); },
    get contains_key(){ return QI18N.t('da.match_contains_key'); },
  };

  const DA_CTX_KEY = 'qing.dynassist.ctx';
  const DA_CMD_KEY = 'qing.dynassist.cmd';
  const DA_ACK_KEY = 'qing.dynassist.ack';
  const DA_CH_NAME = 'qing-dyn-assist';
  const DA_HOST_SID = 're-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 7);

  let daChannel = null;
  function getDaChannel(){
    if(daChannel) return daChannel;
    try{ if(typeof BroadcastChannel === 'function') daChannel = new BroadcastChannel(DA_CH_NAME); }catch(e){}
    return daChannel;
  }
  function postDaMsg(msg){
    try{ const ch = getDaChannel(); if(ch) ch.postMessage(msg); }catch(e){}
    try{
      if(msg.type === 'ctx') localStorage.setItem(DA_CTX_KEY, JSON.stringify(msg));
      else if(msg.type === 'cmd') localStorage.setItem(DA_CMD_KEY, JSON.stringify(msg));
      else if(msg.type === 'ack') localStorage.setItem(DA_ACK_KEY, JSON.stringify(msg));
    }catch(e){}
  }
  function readStoredCtx(){
    try{
      const raw = localStorage.getItem(DA_CTX_KEY);
      if(raw) return JSON.parse(raw);
    }catch(e){}
    return null;
  }

  const st = {
    open: false,
    standalone: false,
    hostSid: '',
    remoteCtx: null,      // 独立窗模式下的宿主上下文 { sid, reType, ruleUrl, ruleMethod, wildcard, body }
    scope: 'auto',
    flowId: '',
    raw: '',
    target: '',
    recentFlows: [],
    recentKw: '',
    inspectData: null,
    selected: null,       // { path, expr, listExpr, scope, valueType, preview, rawValue, rendered, renderedList }
    useList: false,
    appliedCount: 0,
    collapsedGroups: {},  // scope -> bool
    collapsedNodes: {},   // path -> bool
    inspectTimer: 0,
    recentTimer: 0,
    tplTimer: 0,
    reqSeq: 0,
    tplSeq: 0,
    tplResult: null,      // { ok, preview, error, isReplaced }
    plan: null,           // dynPlanBodyReplace 结果
    lastSelectionText: '',
    pendingAcks: {},      // reqId -> { timer, onAck, onTimeout }
    hostBridgeBound: false,
    hostSyncTimer: 0,
    handledCmdIds: {},
  };

  function isStandaloneWin(){
    return st.standalone || (typeof DYN_ASSIST_WIN !== 'undefined' && DYN_ASSIST_WIN);
  }
  function getEditorTa(){ return $('#reBodyVal'); }
  function getBodyText(){
    if(isStandaloneWin()){
      return String((st.remoteCtx && st.remoteCtx.body) || '');
    }
    const ta = getEditorTa();
    if(!ta) return String(reDraft.body || '');
    return (window.EDX && EDX.getValue) ? String(EDX.getValue(ta) || '') : String(ta.value || '');
  }
  function setBodyText(next){
    if(isStandaloneWin()){
      if(!st.remoteCtx) st.remoteCtx = { sid: st.hostSid };
      st.remoteCtx.body = next;
      return;
    }
    const ta = getEditorTa();
    reDraft.body = next;
    if(ta){
      if(window.EDX && EDX.setValue){
        EDX.setValue(ta, next);
      } else {
        ta.value = next;
        ta.dispatchEvent(new Event('input', { bubbles: true }));
      }
    }
    if(typeof syncRewriteDirtyTitle === 'function') syncRewriteDirtyTitle();
  }
  function getRuleContextForAssist(){
    if(isStandaloneWin() && st.remoteCtx){
      return {
        reType: st.remoteCtx.reType || 'replaceResponse',
        ruleUrl: String(st.remoteCtx.ruleUrl || '').trim(),
        ruleMethod: String(st.remoteCtx.ruleMethod || '').trim(),
        wildcard: st.remoteCtx.wildcard !== false,
        preferredFlowId: String(st.remoteCtx.preferredFlowId || '').trim(),
      };
    }
    return {
      reType: (typeof reType === 'string' && reType) ? reType : 'replaceResponse',
      ruleUrl: String(($('#reUrl') && $('#reUrl').value) || '').trim(),
      ruleMethod: String(($('#reMethodSel') && $('#reMethodSel').value) || '').trim(),
      wildcard: !($('#reWildcard') && !$('#reWildcard').checked),
      preferredFlowId: String(window.__rePresetFlowId || '').trim(),
    };
  }
  function buildHostCtxMsg(){
    const ta = getEditorTa();
    const body = ta
      ? ((window.EDX && EDX.getValue) ? String(EDX.getValue(ta) || '') : String(ta.value || ''))
      : String(reDraft.body || '');
    return {
      type: 'ctx',
      ts: Date.now(),
      sid: DA_HOST_SID,
      reType: (typeof reType === 'string' && reType) ? reType : 'replaceResponse',
      ruleName: String(($('#reName') && $('#reName').value) || '').trim(),
      ruleUrl: String(($('#reUrl') && $('#reUrl').value) || '').trim(),
      ruleMethod: String(($('#reMethodSel') && $('#reMethodSel').value) || '').trim(),
      wildcard: !($('#reWildcard') && !$('#reWildcard').checked),
      preferredFlowId: String(window.__rePresetFlowId || '').trim(),
      body: body,
    };
  }
  function pushHostCtx(){
    if(isStandaloneWin()) return;
    postDaMsg(buildHostCtxMsg());
  }
  function scheduleHostCtxPush(){
    if(isStandaloneWin()) return;
    clearTimeout(st.hostSyncTimer);
    st.hostSyncTimer = setTimeout(pushHostCtx, 120);
  }
  function handleHostIncomingCmd(msg){
    if(!msg || msg.type !== 'cmd' || msg.sid !== DA_HOST_SID || !msg.reqId) return;
    if(st.handledCmdIds[msg.reqId]) return;
    st.handledCmdIds[msg.reqId] = 1;
    let ok = false, textMsg = '', count = 0;
    if(msg.action === 'insert'){
      const inserted = dynSmartInsertExpr(String(msg.expr || ''), String(msg.valueType || 'string'), !!msg.useList);
      ok = !!inserted;
      count = ok ? 1 : 0;
      textMsg = ok ? QI18N.t('da.inserted_at', { expr: inserted }) : QI18N.t('da.not_body_tab');
    } else if(msg.action === 'replace'){
      if(typeof msg.nextText === 'string'){
        setBodyText(msg.nextText);
        ok = true;
        count = Number(msg.count || 0) || 1;
        textMsg = QI18N.t('da.replaced_n_body', { n: count });
      }
    } else if(msg.action === 'ping'){
      pushHostCtx();
      return;
    }
    const latestBody = buildHostCtxMsg().body;
    postDaMsg({
      type: 'ack',
      ts: Date.now(),
      sid: DA_HOST_SID,
      reqId: msg.reqId,
      ok: ok,
      count: count,
      msg: textMsg,
      body: latestBody,
    });
    if(ok) toast(textMsg);
  }
  function ensureHostBridge(){
    if(st.hostBridgeBound || isStandaloneWin()) return;
    st.hostBridgeBound = true;
    const ch = getDaChannel();
    if(ch){
      ch.addEventListener('message', (e) => handleHostIncomingCmd(e.data));
    }
    window.addEventListener('storage', (e) => {
      if(e.key !== DA_CMD_KEY || !e.newValue) return;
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
    const reqId = 'da-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 7);
    const timer = setTimeout(() => {
      delete st.pendingAcks[reqId];
      if(onTimeout) onTimeout();
    }, 650);
    st.pendingAcks[reqId] = { timer: timer, onAck: onAck, onTimeout: onTimeout };
    postDaMsg(Object.assign({ type: 'cmd', ts: Date.now(), sid: sid, reqId: reqId, action: action }, payload || {}));
  }
  function handleStandaloneMsg(msg){
    if(!msg || !isStandaloneWin()) return;
    if(msg.type === 'ctx'){
      const prevSid = st.hostSid;
      const prevUrl = st.remoteCtx ? st.remoteCtx.ruleUrl : '';
      const prevBody = st.remoteCtx ? st.remoteCtx.body : '';
      const prevPref = st.remoteCtx ? (st.remoteCtx.preferredFlowId || '') : '';
      st.hostSid = msg.sid || st.hostSid;
      st.remoteCtx = msg;
      syncStandaloneHeaderMeta();
      if(msg.preferredFlowId && msg.preferredFlowId !== prevPref && !st.raw){
        st.flowId = msg.preferredFlowId;
        loadRecentFlows(false);
        runInspect({ fillSampleRaw: true });
      } else if(prevSid !== st.hostSid || prevUrl !== msg.ruleUrl){
        loadRecentFlows(!st.raw && !st.flowId);
      }
      if(prevBody !== msg.body){
        renderSelectionPanel();
        scheduleTemplateCheck();
      }
      return;
    }
    if(msg.type === 'ack' && msg.reqId && st.pendingAcks[msg.reqId]){
      const p = st.pendingAcks[msg.reqId];
      clearTimeout(p.timer);
      delete st.pendingAcks[msg.reqId];
      if(typeof msg.body === 'string'){
        if(!st.remoteCtx) st.remoteCtx = { sid: msg.sid || st.hostSid };
        st.remoteCtx.body = msg.body;
      }
      if(p.onAck) p.onAck(msg);
    }
  }
  function syncStandaloneHeaderMeta(){
    const ctx = getRuleContextForAssist();
    const sideText = (ctx.reType === 'replaceRequest') ? QI18N.t('re.dyn_req') : QI18N.t('re.dyn_resp');
    const side = $('#daSideTag');
    if(side) side.textContent = sideText;
    const topSide = $('#daTopSideTag');
    if(topSide){
      topSide.textContent = sideText;
      topSide.hidden = !isStandaloneWin();
    }
    if(isStandaloneWin()){
      const rn = (st.remoteCtx && st.remoteCtx.ruleName) ? (' · ' + st.remoteCtx.ruleName) : '';
      const titleEl = document.querySelector('#childTitleBar .ctb-title');
      if(titleEl) titleEl.textContent = QI18N.t('da.title_side', { side: sideText }) + rn;
    }
  }

  function currentExpr(){
    if(!st.selected) return '';
    return st.useList ? (st.selected.listExpr || ('{{' + st.selected.path + ' | list}}'))
                      : (st.selected.expr || ('{{' + st.selected.path + '}}'));
  }

  function currentNeedle(){
    const t = String(st.target || '').trim();
    if(st.selected && st.selected.rawValue !== undefined && st.selected.rawValue !== ''){
      // 如果用户输入的是字段名而非值本身，替换正文时优先用该字段对应的真实样例值
      if(t && st.selected.rawValue.indexOf(t) >= 0 && t.length < st.selected.rawValue.length && st.selected.valueType === 'string'){
        return t;
      }
      return st.selected.rawValue;
    }
    return t;
  }

  // ---- JSON 词法级智能替换引擎 ----
  // 返回 { nextText, count, arrayWrappedHits, previews: [{ line, before, after }] }
  function dynPlanBodyReplace(bodyText, needle, opts){
    const src = String(bodyText || '');
    const rawNeedle = String(needle == null ? '' : needle);
    if(!src || !rawNeedle || !opts || !opts.expr){
      return { nextText: src, count: 0, arrayWrappedHits: 0, previews: [] };
    }
    const expr = String(opts.expr);
    const useList = !!opts.useList;
    const valueType = String(opts.valueType || 'string');
    const unquoted = (rawNeedle.length >= 2 && ((rawNeedle[0] === '"' && rawNeedle[rawNeedle.length - 1] === '"') || (rawNeedle[0] === "'" && rawNeedle[rawNeedle.length - 1] === "'")))
      ? rawNeedle.slice(1, -1) : rawNeedle;
    if(!unquoted){
      return { nextText: src, count: 0, arrayWrappedHits: 0, previews: [] };
    }

    // 解析出所有不可触碰的 {{...}} 区间
    const phRanges = [];
    const phRe = /\{\{[^{}]*\}\}/g;
    let pm;
    while((pm = phRe.exec(src)) !== null){
      phRanges.push([pm.index, pm.index + pm[0].length]);
    }
    function overlapsPlaceholder(a, b){
      for(let i = 0; i < phRanges.length; i++){
        if(a < phRanges[i][1] && b > phRanges[i][0]) return true;
      }
      return false;
    }

    // 扫描 JSON 字符串字面量，返回字符串内容及结束下标（闭引号后一位）
    function readJSONString(s, start){
      let i = start + 1;
      while(i < s.length){
        const ch = s[i];
        if(ch === '\\'){ i += 2; continue; }
        if(ch === '"'){
          const rawLit = s.slice(start, i + 1);
          let val = s.slice(start + 1, i);
          try{ val = JSON.parse(rawLit); }catch(e){}
          return { end: i + 1, raw: rawLit, value: String(val) };
        }
        i++;
      }
      return null;
    }

    function skipWS(s, pos){
      while(pos < s.length && (s[pos] === ' ' || s[pos] === '\t' || s[pos] === '\r' || s[pos] === '\n')) pos++;
      return pos;
    }

    function isKeyPosition(s, strEnd){
      const next = skipWS(s, strEnd);
      return next < s.length && s[next] === ':';
    }

    function isBareDelim(ch){
      return !ch || /[\s,:\[\]{}]/.test(ch);
    }

    const edits = []; // { from, to, repl, isArrWrap }
    let arrayWrappedHits = 0;
    let i = 0;
    while(i < src.length){
      // 跳过已有占位符
      if(src[i] === '{' && src[i + 1] === '{'){
        const close = src.indexOf('}}', i + 2);
        if(close >= 0){ i = close + 2; continue; }
      }

      // 1) 优先识别单元素数组 [ "needle" ] / [ needle ]（或整段数组匹配）
      if(src[i] === '['){
        const innerStart = skipWS(src, i + 1);
        let matchedArr = false;
        if(innerStart < src.length && src[innerStart] === '"'){
          const strTok = readJSONString(src, innerStart);
          if(strTok){
            const afterVal = skipWS(src, strTok.end);
            if(afterVal < src.length && src[afterVal] === ']'){
              if(strTok.value === unquoted && !overlapsPlaceholder(i, afterVal + 1)){
                arrayWrappedHits++;
                if(useList){
                  edits.push({ from: i, to: afterVal + 1, repl: expr, isArrWrap: true });
                  i = afterVal + 1;
                  matchedArr = true;
                }
              }
            }
          }
        } else if(innerStart < src.length && src[innerStart] !== '{' && src[innerStart] !== '['){
          let j = innerStart;
          while(j < src.length && !/[\s,\]]/.test(src[j])) j++;
          const lit = src.slice(innerStart, j);
          const afterVal = skipWS(src, j);
          if(lit && afterVal < src.length && src[afterVal] === ']' && lit === unquoted && !overlapsPlaceholder(i, afterVal + 1)){
            arrayWrappedHits++;
            if(useList){
              edits.push({ from: i, to: afterVal + 1, repl: expr, isArrWrap: true });
              i = afterVal + 1;
              matchedArr = true;
            }
          }
        }
        // 整段数组值匹配（例如 rawValue 本身是 ["A","B"]）
        if(!matchedArr && valueType === 'array' && unquoted.startsWith('[')){
          let depth = 0, inS = false, escCh = false, endIdx = -1;
          for(let k = i; k < src.length; k++){
            const c = src[k];
            if(inS){
              if(escCh) escCh = false;
              else if(c === '\\') escCh = true;
              else if(c === '"') inS = false;
            } else {
              if(c === '"') inS = true;
              else if(c === '[') depth++;
              else if(c === ']'){ depth--; if(depth === 0){ endIdx = k + 1; break; } }
            }
          }
          if(endIdx > i && !overlapsPlaceholder(i, endIdx)){
            const cand = src.slice(i, endIdx);
            let same = false;
            try{ same = JSON.stringify(JSON.parse(cand)) === JSON.stringify(JSON.parse(unquoted)); }catch(e){}
            if(same){
              edits.push({ from: i, to: endIdx, repl: expr, isArrWrap: true });
              i = endIdx;
              matchedArr = true;
            }
          }
        }
        if(matchedArr) continue;
        i++;
        continue;
      }

      // 2) JSON 字符串 token
      if(src[i] === '"'){
        const tok = readJSONString(src, i);
        if(!tok){ i++; continue; }
        if(!isKeyPosition(src, tok.end) && !overlapsPlaceholder(i, tok.end)){
          if(tok.value === unquoted){
            if(useList || valueType !== 'string'){
              // | list 或非字符串类型：去掉外层引号，让运行态输出合法 JSON 值/数组
              edits.push({ from: i, to: tok.end, repl: expr });
            } else {
              // 字符串类型：保留外层双引号
              edits.push({ from: i, to: tok.end, repl: '"' + expr + '"' });
            }
          } else if(!useList && valueType === 'string' && unquoted.length >= 2 && tok.value.indexOf(unquoted) >= 0){
            // 字符串内部子串替换（如 "order_ORD123_ok" → "order_{{req.data.order_no}}_ok"）
            const escNeedle = JSON.stringify(unquoted).slice(1, -1);
            const inner = tok.raw.slice(1, -1);
            if(escNeedle && inner.indexOf(escNeedle) >= 0){
              const replacedInner = inner.split(escNeedle).join(expr);
              edits.push({ from: i, to: tok.end, repl: '"' + replacedInner + '"' });
            }
          }
        }
        i = tok.end;
        continue;
      }

      // 3) 裸 JSON 值（数字 / 布尔 / null）
      if(!useList || valueType !== 'string'){
        if(src.slice(i, i + unquoted.length) === unquoted){
          const prevCh = i > 0 ? src[i - 1] : '';
          const nextCh = (i + unquoted.length < src.length) ? src[i + unquoted.length] : '';
          if(isBareDelim(prevCh) && isBareDelim(nextCh) && !overlapsPlaceholder(i, i + unquoted.length)){
            // 只在值位（前面非对象右括号/字符串结束）替换
            if(/^(true|false|null|-?\d+(\.\d+)?([eE][+-]?\d+)?)$/.test(unquoted)){
              edits.push({ from: i, to: i + unquoted.length, repl: expr });
              i += unquoted.length;
              continue;
            }
          }
        }
      }

      i++;
    }

    if(!edits.length){
      return { nextText: src, count: 0, arrayWrappedHits: arrayWrappedHits, previews: [] };
    }

    // 拼装结果与差异预览片段
    let out = '';
    let cur = 0;
    const previews = [];
    for(let idx = 0; idx < edits.length; idx++){
      const e = edits[idx];
      out += src.slice(cur, e.from) + e.repl;
      cur = e.to;
      if(previews.length < 6){
        const line = src.slice(0, e.from).split('\n').length;
        const ctxStart = Math.max(0, e.from - 24);
        const ctxEnd = Math.min(src.length, e.to + 24);
        const before = (ctxStart > 0 ? '…' : '') + src.slice(ctxStart, ctxEnd).replace(/\s+/g, ' ') + (ctxEnd < src.length ? '…' : '');
        const after = (ctxStart > 0 ? '…' : '')
          + (src.slice(ctxStart, e.from) + e.repl + src.slice(e.to, ctxEnd)).replace(/\s+/g, ' ')
          + (ctxEnd < src.length ? '…' : '');
        previews.push({ line: line, before: before, after: after, isArrWrap: !!e.isArrWrap });
      }
    }
    out += src.slice(cur);
    return { nextText: out, count: edits.length, arrayWrappedHits: arrayWrappedHits, previews: previews };
  }

  // 检查光标位置是否已在双引号字符串内，决定是否自动补引号
  function dynSmartInsertExpr(expr, valueType, useList){
    const ta = getEditorTa();
    if(!ta) return '';
    const txt = getBodyText();
    const sel = (window.EDX && EDX.getSelection) ? EDX.getSelection(ta) : [ta.selectionStart || 0, ta.selectionEnd || 0];
    const from = Math.max(0, Math.min(txt.length, sel[0] || 0));
    let inStr = false, escCh = false;
    for(let i = 0; i < from; i++){
      const c = txt[i];
      if(inStr){
        if(escCh) escCh = false;
        else if(c === '\\') escCh = true;
        else if(c === '"') inStr = false;
      } else if(c === '"'){
        inStr = true;
      }
    }
    let toInsert = expr;
    let autoQuoted = false;
    if(!inStr && !useList && valueType === 'string'){
      const before = txt.slice(0, from).replace(/\s+$/, '');
      const lastCh = before ? before[before.length - 1] : '';
      if(lastCh === ':' || lastCh === '[' || lastCh === ','){
        toInsert = '"' + expr + '"';
        autoQuoted = true;
      }
    }
    if(window.EDX && EDX.insertAtCursor){
      EDX.insertAtCursor(ta, toInsert);
    } else {
      const end = Math.max(from, Math.min(txt.length, sel[1] || from));
      const next = txt.slice(0, from) + toInsert + txt.slice(end);
      setBodyText(next);
    }
    reDraft.body = getBodyText();
    if(typeof syncRewriteDirtyTitle === 'function') syncRewriteDirtyTitle();
    return autoQuoted ? QI18N.t('da.auto_quoted', { expr: toInsert }) : toInsert;
  }

  function ensureDynAssistDlg(){
    if($('#reDynAssistDlg')) return;
    const ov = document.createElement('div');
    ov.id = 'reDynAssistOv';
    ov.className = 'overlay';
    ov.style.zIndex = 'calc(var(--z-panel) + 2)';
    ov.onclick = closeDynamicAssist;

    const d = document.createElement('div');
    d.id = 'reDynAssistDlg';
    d.className = 'rpd da-dlg';
    d.style.zIndex = 'calc(var(--z-panel) + 2)';
    const segBtns = getDaScopes().map(([v, l]) =>
      `<button class="qseg-btn${v === 'auto' ? ' on' : ''}" type="button" data-scope="${v}">${l}</button>`
    ).join('');

    d.innerHTML =
      '<div class="rpd-head da-head">'
      + '<span class="da-title">' + esc(QI18N.t('re.var_assist')) + '</span>'
      + '<span class="da-side-tag" id="daSideTag">' + esc(QI18N.t('re.dyn_resp')) + '</span>'
      + '<span class="da-applied-badge" id="daAppliedBadge" hidden></span>'
      + '<span class="spacer"></span>'
      + '<button class="redlg-x" id="daCloseX" type="button" data-tip="' + esc(window.QPLAT && QPLAT.formatShortcutText ? QPLAT.formatShortcutText(QI18N.t('common.close_esc')) : QI18N.t('common.close_esc')) + '">✕</button>'
      + '</div>'
      + '<div class="da-topbar">'
      + '<div class="da-flow-pick">'
      + '<span class="da-lbl">' + esc(QI18N.t('da.recent_flows')) + '</span>'
      + '<select data-qsel class="re-type da-flow-sel" id="daFlowSel"><option value="">' + esc(QI18N.t('da.manual_paste_opt')) + '</option></select>'
      + '<div class="da-kw-wrap"><input data-qsearch class="re-input da-flow-kw" id="daFlowKw" placeholder="' + esc(QI18N.t('da.filter_url_ph')) + '" spellcheck="false"></div>'
      + '<button class="btn sm da-btn-nowrap" id="daFlowRefresh" type="button" data-tip="' + esc(QI18N.t('ma.refresh_flow_tip')) + '">' + esc(QI18N.t('dp.refresh')) + '</button>'
      + '<span class="da-side-tag" id="daTopSideTag" hidden>' + esc(QI18N.t('re.dyn_resp')) + '</span>'
      + '<span class="da-applied-badge" id="daTopAppliedBadge" hidden></span>'
      + '</div>'
      + '<div class="da-scope-row">'
      + '<span class="da-lbl">' + esc(QI18N.t('da.val_prefix')) + '</span>'
      + '<div class="qseg da-scope-seg" id="daScopeSeg">' + segBtns + '</div>'
      + '</div>'
      + '</div>'
      + '<div class="da-main">'
      + '<div class="da-left">'
      + '<div class="da-sec">'
      + '<div class="da-sec-h"><label for="daTargetIn">' + esc(QI18N.t('da.target_lbl')) + '</label>'
      + '<button class="btn sm da-sel-fill" id="daFillSel" type="button" hidden>' + esc(QI18N.t('da.fill_sel')) + '</button></div>'
      + '<div class="da-in-wrap"><input data-qsearch class="re-input da-target-in" id="daTargetIn" placeholder="' + esc(QI18N.t('da.target_ph')) + '" spellcheck="false"></div>'
      + '</div>'
      + '<div class="da-sec da-raw-sec">'
      + '<div class="da-sec-h"><label for="daRawIn">' + esc(QI18N.t('da.raw_req_lbl')) + '</label>'
      + '<span class="da-fmt-tag" id="daFmtTag">' + esc(QI18N.t('da.fmt_empty')) + '</span>'
      + '<button class="btn sm da-raw-clear" id="daRawClear" type="button">' + esc(QI18N.t('jank.clear_btn')) + '</button></div>'
      + '<textarea class="da-raw-ta" id="daRawIn" spellcheck="false" placeholder="' + esc(QI18N.t('da.raw_ph')) + '"></textarea>'
      + '</div>'
      + '<div class="da-sec da-tree-sec">'
      + '<div class="da-sec-h"><span>' + esc(QI18N.t('da.tree_lbl')) + '</span><span class="da-count" id="daTreeCount">' + esc(QI18N.t('ms.n_items', { n: 0 })) + '</span></div>'
      + '<div class="da-tree" id="daTree"></div>'
      + '</div>'
      + '</div>'
      + '<div class="da-right">'
      + '<div class="da-sec da-match-sec">'
      + '<div class="da-sec-h"><span>' + esc(QI18N.t('da.match_lbl')) + '</span><span class="da-count" id="daMatchCount"></span></div>'
      + '<div class="da-matches" id="daMatches"></div>'
      + '</div>'
      + '<div class="da-sec da-gen-sec">'
      + '<div class="da-sec-h"><span>' + esc(QI18N.t('da.expr_lbl')) + '</span><span class="da-type-tag" id="daSelMeta"></span></div>'
      + '<div class="da-expr-box">'
      + '<code class="da-expr-code" id="daExprCode">' + esc(QI18N.t('da.expr_empty')) + '</code>'
      + '<button class="btn sm" id="daCopyBtn" type="button">' + esc(QI18N.t('common.copy')) + '</button>'
      + '</div>'
      + '<div class="da-opts-row">'
      + '<label class="da-list-chk"><input type="checkbox" id="daListChk"><span>' + QI18N.t('da.list_chk_html') + '</span></label>'
      + '<button class="btn sm da-list-tip" id="daListTip" type="button" hidden>' + esc(QI18N.t('da.list_tip')) + '</button>'
      + '</div>'
      + '<div class="da-preview-line">'
      + '<span class="da-preview-lbl">' + esc(QI18N.t('da.runtime_preview')) + '</span>'
      + '<code class="da-preview-val" id="daRenderVal">—</code>'
      + '</div>'
      + '</div>'
      + '<div class="da-sec da-rep-sec">'
      + '<div class="da-sec-h"><span>' + esc(QI18N.t('da.rep_preview')) + '</span><span class="da-count" id="daRepCount"></span></div>'
      + '<div class="da-rep-box" id="daRepBox"></div>'
      + '<div class="da-tpl-status" id="daTplStatus"></div>'
      + '<div class="da-act-row">'
      + '<button class="btn sm" id="daInsertBtn" type="button">' + esc(QI18N.t('da.insert_cursor')) + '</button>'
      + '<button class="btn sm primary" id="daReplaceBtn" type="button">' + esc(QI18N.t('da.replace_body_btn')) + '</button>'
      + '</div>'
      + '</div>'
      + '</div>'
      + '</div>'
      + '<div class="rpd-foot da-foot">'
      + '<span class="da-foot-note">' + esc(QI18N.t('da.foot_note')) + '</span>'
      + '<span class="spacer"></span>'
      + '<button class="btn" id="daDoneBtn" type="button">' + esc(QI18N.t('da.done')) + '</button>'
      + '</div>';

    document.body.appendChild(ov);
    document.body.appendChild(d);
    qsEnhance(d);
    if(typeof QSEARCH !== 'undefined' && QSEARCH.mount) d.querySelectorAll('input[data-qsearch]').forEach(QSEARCH.mount);

    // 绑定关闭
    $('#daCloseX').onclick = closeDynamicAssist;
    $('#daDoneBtn').onclick = closeDynamicAssist;

    // 捕获阶段 Esc：变量助手打开时最优先消耗
    if(!window.__reDynAssistEscBound){
      window.__reDynAssistEscBound = true;
      document.addEventListener('keydown', function(e){
        if(e.key !== 'Escape') return;
        const dlg = $('#reDynAssistDlg');
        if(!dlg || !dlg.classList.contains('show')) return;
        if(typeof LAYER !== 'undefined' && LAYER.hasOpen && LAYER.hasOpen()) return;
        e.preventDefault(); e.stopPropagation();
        closeDynamicAssist();
      }, true);
    }

    // 作用域分段切换（接入全站 syncTabIndicator）
    const seg = $('#daScopeSeg');
    if(seg){
      seg.addEventListener('click', function(e){
        const btn = e.target.closest('.qseg-btn');
        if(!btn || !btn.dataset.scope) return;
        setScope(btn.dataset.scope, true);
      });
    }

    // 最近抓包选择与搜索
    const flowSel = $('#daFlowSel');
    if(flowSel){
      flowSel.onchange = function(){
        st.flowId = flowSel.value || '';
        if(st.flowId){
          st.raw = '';
          runInspect({ fillSampleRaw: true });
        } else {
          runInspect({ fillSampleRaw: false });
        }
      };
    }
    const flowKw = $('#daFlowKw');
    if(flowKw){
      flowKw.oninput = function(){
        st.recentKw = flowKw.value;
        clearTimeout(st.recentTimer);
        st.recentTimer = setTimeout(() => loadRecentFlows(false), 180);
      };
    }
    $('#daFlowRefresh').onclick = () => loadRecentFlows(false);

    // 目标值输入（实时防抖反查）
    const targetIn = $('#daTargetIn');
    targetIn.oninput = function(){
      st.target = targetIn.value;
      scheduleInspect();
    };

    // 原始请求输入（手工编辑后解除 flowId 绑定，改为按粘贴内容同源解析）
    const rawIn = $('#daRawIn');
    rawIn.oninput = function(){
      st.flowId = '';
      if(flowSel && flowSel.value){
        flowSel.value = '';
        if(typeof qsSyncEl === 'function') qsSyncEl(flowSel);
      }
      st.raw = rawIn.value;
      scheduleInspect();
    };
    const updateSelFill = function(){
      const s = rawIn.selectionStart || 0, e = rawIn.selectionEnd || 0;
      const picked = (e > s) ? rawIn.value.slice(s, e).trim() : '';
      const btn = $('#daFillSel');
      if(picked && picked.length <= 200 && picked.indexOf('\n') < 0){
        st.lastSelectionText = picked;
        if(btn) btn.hidden = false;
      } else {
        st.lastSelectionText = '';
        if(btn) btn.hidden = true;
      }
    };
    rawIn.addEventListener('mouseup', updateSelFill);
    rawIn.addEventListener('keyup', updateSelFill);
    $('#daFillSel').onclick = function(){
      if(!st.lastSelectionText) return;
      st.target = st.lastSelectionText;
      targetIn.value = st.target;
      $('#daFillSel').hidden = true;
      runInspect({ fillSampleRaw: false });
    };
    $('#daRawClear').onclick = function(){
      st.flowId = '';
      st.raw = '';
      st.selected = null;
      st.inspectData = null;
      rawIn.value = '';
      if(flowSel){ flowSel.value = ''; if(typeof qsSyncEl === 'function') qsSyncEl(flowSel); }
      renderAll();
    };

    // | list 开关与推荐快捷按钮
    $('#daListChk').onchange = function(){
      st.useList = !!$('#daListChk').checked;
      renderSelectionPanel();
      scheduleTemplateCheck();
    };
    $('#daListTip').onclick = function(){
      st.useList = true;
      $('#daListChk').checked = true;
      renderSelectionPanel();
      scheduleTemplateCheck();
    };

    // 三个动作按钮：复制 / 插入光标处 / 一键替换正文
    $('#daCopyBtn').onclick = function(){
      const ex = currentExpr();
      if(!ex) return;
      qCopyText(ex, QI18N.t('da.copied_expr', { expr: ex }));
    };
    $('#daInsertBtn').onclick = function(){
      const ex = currentExpr();
      if(!ex || !st.selected) return;
      if(isStandaloneWin()){
        sendRemoteCmd('insert', { expr: ex, valueType: st.selected.valueType, useList: st.useList }, (ack) => {
          if(ack.ok){
            bumpApplied(ack.count || 1);
            toast(ack.msg || QI18N.t('da.inserted_at', { expr: ex }));
            renderSelectionPanel();
            scheduleTemplateCheck();
          } else {
            toast(ack.msg || QI18N.t('da.insert_fail'));
          }
        }, () => {
          if(typeof copyText === 'function') copyText(ex, QI18N.t('da.win_closed_copied', { expr: ex }));
        });
        return;
      }
      const inserted = dynSmartInsertExpr(ex, st.selected.valueType, st.useList);
      bumpApplied(1);
      toast(QI18N.t('da.inserted_at', { expr: inserted }));
      renderSelectionPanel();
      scheduleTemplateCheck();
    };
    $('#daReplaceBtn').onclick = function(){
      if(!st.plan || !st.plan.count) return;
      const n = st.plan.count;
      const nextText = st.plan.nextText;
      if(isStandaloneWin()){
        sendRemoteCmd('replace', { nextText: nextText, count: n }, (ack) => {
          if(ack.ok){
            bumpApplied(ack.count || n);
            toast(ack.msg || QI18N.t('da.replaced_n_body', { n: n }));
            renderSelectionPanel();
            scheduleTemplateCheck();
          } else {
            toast(ack.msg || QI18N.t('da.replace_fail'));
          }
        }, () => {
          const ex = currentExpr();
          if(typeof copyText === 'function') copyText(ex, QI18N.t('da.win_closed_copied', { expr: ex }));
        });
        return;
      }
      setBodyText(nextText);
      bumpApplied(n);
      toast(QI18N.t('da.replaced_n_body', { n: n }));
      renderSelectionPanel();
      scheduleTemplateCheck();
    };
  }

  function bumpApplied(delta){
    st.appliedCount += (delta || 0);
    const txt = st.appliedCount > 0 ? QI18N.t('da.applied_n', { n: st.appliedCount }) : '';
    const b1 = $('#daAppliedBadge');
    const b2 = $('#daTopAppliedBadge');
    if(b1){ b1.textContent = txt; b1.hidden = !txt || isStandaloneWin(); }
    if(b2){ b2.textContent = txt; b2.hidden = !txt || !isStandaloneWin(); }
  }

  function setScope(scope, animate){
    st.scope = scope || 'auto';
    const seg = $('#daScopeSeg');
    if(seg){
      seg.querySelectorAll('.qseg-btn').forEach(b => b.classList.toggle('on', b.dataset.scope === st.scope));
      if(typeof syncTabIndicator === 'function'){
        syncTabIndicator(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-scope', animate: !!animate });
      }
    }
    if(st.raw || st.flowId) runInspect({ fillSampleRaw: false });
  }

  function scheduleInspect(){
    clearTimeout(st.inspectTimer);
    st.inspectTimer = setTimeout(() => runInspect({ fillSampleRaw: false }), 160);
  }

  async function loadRecentFlows(autoPick){
    const sel = $('#daFlowSel');
    if(!sel) return;
    const rc = getRuleContextForAssist();
    const qs = new URLSearchParams({
      url: rc.ruleUrl,
      method: rc.ruleMethod,
      wildcard: rc.wildcard ? '1' : '0',
      limit: '20',
      q: String(st.recentKw || '').trim(),
    });
    try{
      const r = await fetch(CORE + '/api/rewrite/dynamic/recent?' + qs.toString(), { cache: 'no-store' });
      if(!r.ok) return;
      const j = await r.json();
      const items = (j && Array.isArray(j.items)) ? j.items : [];
      st.recentFlows = items;
      const opts = ['<option value="">' + esc(QI18N.t('da.manual_paste_opt')) + '</option>'];
      items.forEach(it => {
        const tag = it.matched ? QI18N.t('da.match_tag') : '';
        const label = tag + (it.method || 'GET') + ' ' + (it.path || it.url || it.id) + (it.statusCode ? (' (' + it.statusCode + ')') : '');
        opts.push(`<option value="${esc(it.id)}"${st.flowId === it.id ? ' selected' : ''}>${esc(label)}</option>`);
      });
      sel.innerHTML = opts.join('');
      if(autoPick && !st.raw && !st.flowId){
        if(rc.preferredFlowId){
          st.flowId = rc.preferredFlowId;
          if(!items.some(x => x.id === st.flowId)){
            const opt = document.createElement('option');
            opt.value = st.flowId;
            opt.textContent = QI18N.t('ma.cur_session_tag') + (rc.ruleUrl || st.flowId);
            sel.insertBefore(opt, sel.children[1] || null);
          }
          sel.value = st.flowId;
          if(typeof qsSyncEl === 'function') qsSyncEl(sel);
          runInspect({ fillSampleRaw: true });
          return;
        }
        const firstMatch = items.find(x => x.matched);
        if(firstMatch){
          st.flowId = firstMatch.id;
          sel.value = firstMatch.id;
          if(typeof qsSyncEl === 'function') qsSyncEl(sel);
          runInspect({ fillSampleRaw: true });
          return;
        }
      }
      if(typeof qsSyncEl === 'function') qsSyncEl(sel);
    }catch(e){}
  }

  async function runInspect(opts){
    opts = opts || {};
    const seq = ++st.reqSeq;
    const hasSample = !!(st.flowId || String(st.raw || '').trim());
    if(!hasSample){
      st.inspectData = null;
      st.selected = null;
      renderAll();
      return;
    }
    const payload = {
      flowId: st.flowId || '',
      raw: st.flowId ? '' : st.raw,
      scope: st.scope,
      target: st.target,
      expr: currentExpr(),
      template: '',
    };
    try{
      const r = await fetch(CORE + '/api/rewrite/dynamic/inspect', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      if(seq !== st.reqSeq) return;
      if(!r.ok) return;
      const data = await r.json();
      if(seq !== st.reqSeq) return;
      if(!data || !data.ok){
        toast((data && data.error) || QI18N.t('da.parse_fail'));
        return;
      }
      st.inspectData = data;
      if(opts.fillSampleRaw && data.sampleRaw){
        st.raw = data.sampleRaw;
        const rawIn = $('#daRawIn');
        if(rawIn) rawIn.value = data.sampleRaw;
      }
      // 优先自动选中最高分反查命中项；若无反查词但之前已选中某路径，保留选中
      const matches = Array.isArray(data.matches) ? data.matches : [];
      if(String(st.target || '').trim()){
        if(matches.length){
          const keep = st.selected && matches.find(m => m.path === st.selected.path);
          selectItem(keep || matches[0], { keepListChoice: !!keep });
        } else {
          st.selected = null;
        }
      } else if(st.selected){
        const found = findNodeByPath(data.groups || [], st.selected.path);
        if(found) selectItem(found, { keepListChoice: true });
        else st.selected = null;
      }
      renderAll();
      scheduleTemplateCheck();
    }catch(e){}
  }

  function findNodeByPath(groups, path){
    for(let i = 0; i < groups.length; i++){
      const hit = walkFind(groups[i].nodes || [], path);
      if(hit) return hit;
    }
    return null;
  }
  function walkFind(nodes, path){
    for(let i = 0; i < nodes.length; i++){
      if(nodes[i].path === path) return nodes[i];
      if(nodes[i].children && nodes[i].children.length){
        const h = walkFind(nodes[i].children, path);
        if(h) return h;
      }
    }
    return null;
  }

  function selectItem(item, opts){
    opts = opts || {};
    st.selected = item ? {
      key: item.key || '',
      path: item.path,
      expr: item.expr || ('{{' + item.path + '}}'),
      listExpr: item.listExpr || ('{{' + item.path + ' | list}}'),
      scope: item.scope || '',
      valueType: item.valueType || 'string',
      preview: item.preview || '',
      rawValue: item.rawValue != null ? String(item.rawValue) : '',
      rendered: item.rendered != null ? String(item.rendered) : '',
      renderedList: item.renderedList != null ? String(item.renderedList) : '',
    } : null;
    if(!opts.keepListChoice){
      // 默认检测正文里是否把目标值包在单元素数组 ["原值"] 中，若是则自动开启 | list 让替换一步到位
      let autoList = false;
      if(st.selected){
        const probe = dynPlanBodyReplace(getBodyText(), currentNeedle(), {
          expr: st.selected.listExpr,
          useList: true,
          valueType: st.selected.valueType,
        });
        if(probe.arrayWrappedHits > 0) autoList = true;
      }
      st.useList = autoList;
      const chk = $('#daListChk');
      if(chk) chk.checked = st.useList;
    }
  }

  function scheduleTemplateCheck(){
    clearTimeout(st.tplTimer);
    st.tplTimer = setTimeout(runTemplateCheck, 160);
  }

  async function runTemplateCheck(){
    const seq = ++st.tplSeq;
    const hasSample = !!(st.flowId || String(st.raw || '').trim());
    const body = getBodyText().trim();
    const tpl = (st.plan && st.plan.count > 0) ? st.plan.nextText : body;
    if(!hasSample || !tpl){
      st.tplResult = null;
      renderTplStatus();
      return;
    }
    try{
      const r = await fetch(CORE + '/api/rewrite/dynamic/inspect', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          flowId: st.flowId || '',
          raw: st.flowId ? '' : st.raw,
          scope: st.scope,
          template: tpl,
        }),
      });
      if(seq !== st.tplSeq) return;
      if(!r.ok) return;
      const d = await r.json();
      if(seq !== st.tplSeq) return;
      st.tplResult = {
        ok: !d.templateError && !!d.templatePreview,
        preview: d.templatePreview || '',
        error: d.templateError || '',
        isReplaced: !!(st.plan && st.plan.count > 0),
      };
      renderTplStatus();
    }catch(e){}
  }

  function renderAll(){
    renderMetaFmt();
    renderTree();
    renderMatches();
    renderSelectionPanel();
  }

  function renderMetaFmt(){
    const tag = $('#daFmtTag');
    if(!tag) return;
    if(!st.inspectData){
      tag.textContent = QI18N.t('da.fmt_empty');
      return;
    }
    const fmt = DA_FMT_LABEL[st.inspectData.detectedFormat] || st.inspectData.detectedFormat || QI18N.t('da.parsed_word');
    tag.textContent = QI18N.t('da.detected_fmt', { fmt: fmt });
  }

  function syncDynSelectionHighlight(){
    const selPath = st.selected ? st.selected.path : '';
    const tree = $('#daTree');
    if(tree){
      tree.querySelectorAll('[data-node-path]').forEach(el => {
        el.classList.toggle('sel', el.dataset.nodePath === selPath);
      });
    }
    const mbox = $('#daMatches');
    if(mbox){
      const matches = (st.inspectData && st.inspectData.matches) ? st.inspectData.matches : [];
      mbox.querySelectorAll('[data-mi]').forEach(el => {
        const m = matches[+el.dataset.mi];
        el.classList.toggle('on', !!(m && m.path === selPath));
      });
    }
  }

  function pulseDynExpr(){
    const box = document.querySelector('#reDynAssistDlg .da-expr-box');
    if(!box) return;
    box.classList.remove('da-expr-pulse');
    void box.offsetWidth;
    box.classList.add('da-expr-pulse');
  }

  function renderTree(){
    const box = $('#daTree');
    const cnt = $('#daTreeCount');
    if(!box) return;
    const groups = (st.inspectData && st.inspectData.groups) ? st.inspectData.groups : [];
    const total = (st.inspectData && st.inspectData.totalVars) || 0;
    if(cnt) cnt.textContent = QI18N.t('ms.n_items', { n: total + (st.inspectData && st.inspectData.truncated ? '+' : '') });
    if(!groups.length){
      box.innerHTML = '<div class="da-empty">' + esc(QI18N.t('da.empty_tree')) + '</div>';
      return;
    }
    const matchSet = new Set(((st.inspectData && st.inspectData.matches) || []).map(m => m.path));
    const selPath = st.selected ? st.selected.path : '';
    const html = groups.map(g => {
      const closed = !!st.collapsedGroups[g.scope];
      return `<div class="da-grp${closed ? ' closed' : ''}" data-grp="${esc(g.scope)}">`
        + `<div class="da-grp-h" data-toggle-grp="${esc(g.scope)}">`
        + `<span class="da-caret">›</span>`
        + `<span class="da-grp-lbl">${esc(g.label)}</span>`
        + `<span class="da-grp-cnt">${(g.nodes || []).length}</span>`
        + `</div>`
        + `<div class="da-grp-body"${closed ? ' hidden' : ''}>${renderNodes(g.nodes || [], 0, matchSet, selPath)}</div>`
        + `</div>`;
    }).join('');
    box.innerHTML = html;

    box.querySelectorAll('[data-toggle-grp]').forEach(el => {
      el.onclick = () => {
        const sc = el.dataset.toggleGrp;
        const closed = !st.collapsedGroups[sc];
        st.collapsedGroups[sc] = closed;
        const grp = el.closest('.da-grp');
        if(grp){
          grp.classList.toggle('closed', closed);
          const bodyEl = grp.querySelector(':scope > .da-grp-body');
          if(bodyEl) bodyEl.hidden = closed;
        }
      };
    });
    box.querySelectorAll('[data-toggle-node]').forEach(el => {
      el.onclick = (e) => {
        e.stopPropagation();
        const p = el.dataset.toggleNode;
        const closed = !st.collapsedNodes[p];
        st.collapsedNodes[p] = closed;
        el.classList.toggle('closed', closed);
        const row = el.closest('.da-node');
        const kids = row && row.nextElementSibling;
        if(kids && kids.classList.contains('da-kids')) kids.hidden = closed;
      };
    });
    box.querySelectorAll('[data-node-path]').forEach(el => {
      el.onclick = () => {
        const node = findNodeByPath(groups, el.dataset.nodePath);
        if(!node || !node.selectable) return;
        selectItem(node, { keepListChoice: false });
        syncDynSelectionHighlight();
        renderSelectionPanel();
        pulseDynExpr();
        scheduleTemplateCheck();
      };
    });
  }

  function renderNodes(nodes, depth, matchSet, selPath){
    let out = '';
    for(let i = 0; i < nodes.length; i++){
      const n = nodes[i];
      const hasKids = !!(n.children && n.children.length);
      const closed = !!st.collapsedNodes[n.path];
      const isSel = n.path === selPath;
      const isHit = matchSet.has(n.path);
      out += `<div class="da-node${isSel ? ' sel' : ''}${isHit ? ' hit' : ''}${n.selectable ? '' : ' dis'}" `
        + `style="padding-left:${8 + depth * 14}px" data-node-path="${esc(n.path)}" title="${esc(n.path)}">` // ssot-allow: 动态树层级缩进
        + (hasKids
            ? `<span class="da-caret da-ncaret${closed ? ' closed' : ''}" data-toggle-node="${esc(n.path)}">›</span>`
            : `<span class="da-caret da-ncaret-sp"></span>`)
        + `<span class="da-nk">${esc(n.key)}</span>`
        + `<span class="da-nt da-nt-${esc(n.valueType)}">${esc(n.valueType)}</span>`
        + `<span class="da-nv">${esc(n.preview || '')}</span>`
        + `</div>`;
      if(hasKids){
        out += `<div class="da-kids"${closed ? ' hidden' : ''}>${renderNodes(n.children, depth + 1, matchSet, selPath)}</div>`;
      }
    }
    return out;
  }

  function renderMatches(){
    const box = $('#daMatches');
    const cnt = $('#daMatchCount');
    if(!box) return;
    const tq = String(st.target || '').trim();
    const matches = (st.inspectData && st.inspectData.matches) ? st.inspectData.matches : [];
    if(!tq){
      if(cnt) cnt.textContent = '';
      box.innerHTML = '<div class="da-empty">' + esc(QI18N.t('da.empty_matches')) + '</div>';
      return;
    }
    if(cnt) cnt.textContent = matches.length ? QI18N.t('da.matched_n', { n: matches.length }) : QI18N.t('da.no_match');
    if(!matches.length){
      box.innerHTML = '<div class="da-empty">' + esc(QI18N.t('da.not_found_tpl', { q: tq })) + '</div>';
      return;
    }
    const selPath = st.selected ? st.selected.path : '';
    box.innerHTML = matches.map((m, idx) => {
      const active = m.path === selPath;
      const kindLbl = DA_MATCH_LABEL[m.matchKind] || m.matchKind;
      return `<div class="da-mitem${active ? ' on' : ''}" data-mi="${idx}">`
        + `<div class="da-mitem-top">`
        + `<code class="da-mitem-path">${esc(m.path)}</code>`
        + `<span class="da-mbadge">${esc(kindLbl)}</span>`
        + `</div>`
        + `<div class="da-mitem-val">${esc(m.preview || '')}</div>`
        + `</div>`;
    }).join('');
    box.querySelectorAll('[data-mi]').forEach(el => {
      el.onclick = () => {
        const m = matches[+el.dataset.mi];
        if(!m) return;
        selectItem(m, { keepListChoice: false });
        syncDynSelectionHighlight();
        renderSelectionPanel();
        pulseDynExpr();
        scheduleTemplateCheck();
      };
    });
  }

  function renderSelectionPanel(){
    const exprEl = $('#daExprCode');
    const metaEl = $('#daSelMeta');
    const renEl = $('#daRenderVal');
    const chk = $('#daListChk');
    const tipBtn = $('#daListTip');
    const copyBtn = $('#daCopyBtn');
    const insBtn = $('#daInsertBtn');
    const repBtn = $('#daReplaceBtn');
    const repBox = $('#daRepBox');
    const repCnt = $('#daRepCount');

    if(!st.selected){
      if(exprEl) exprEl.textContent = QI18N.t('da.expr_empty');
      if(metaEl) metaEl.textContent = '';
      if(renEl) renEl.textContent = '—';
      if(chk){ chk.checked = false; chk.disabled = true; }
      if(tipBtn) tipBtn.hidden = true;
      if(typeof setBtnDisabled === 'function'){
        setBtnDisabled(copyBtn, true, QI18N.t('da.pick_var_first'));
        setBtnDisabled(insBtn, true, QI18N.t('da.pick_var_first'));
        setBtnDisabled(repBtn, true, QI18N.t('da.pick_var_first'));
      }
      st.plan = null;
      if(repCnt) repCnt.textContent = '';
      if(repBox) repBox.innerHTML = '<div class="da-empty">' + esc(QI18N.t('da.empty_rep_box')) + '</div>';
      renderTplStatus();
      return;
    }

    if(chk){ chk.disabled = false; chk.checked = st.useList; }
    const ex = currentExpr();
    if(exprEl) exprEl.textContent = ex;
    if(metaEl) metaEl.textContent = st.selected.valueType + ' · ' + st.selected.scope;
    const rendered = st.useList ? st.selected.renderedList : st.selected.rendered;
    if(renEl) renEl.textContent = rendered !== '' ? rendered : QI18N.t('da.empty_str');

    const bodyText = getBodyText();
    const needle = currentNeedle();
    const plan = dynPlanBodyReplace(bodyText, needle, {
      expr: ex,
      useList: st.useList,
      valueType: st.selected.valueType,
    });
    st.plan = plan;

    if(tipBtn){
      tipBtn.hidden = !(plan.arrayWrappedHits > 0 && !st.useList);
    }

    if(typeof setBtnDisabled === 'function'){
      setBtnDisabled(copyBtn, false, '');
      setBtnDisabled(insBtn, false, '');
      setBtnDisabled(repBtn, plan.count === 0, bodyText.trim() ? QI18N.t('da.no_needle_in_body') : QI18N.t('da.body_empty_ins_hint'));
    }

    if(repCnt) repCnt.textContent = plan.count > 0 ? QI18N.t('da.matched_places', { n: plan.count }) : QI18N.t('ma.badge_miss');
    if(repBox){
      if(!bodyText.trim()){
        repBox.innerHTML = '<div class="da-empty">' + esc(QI18N.t('da.rep_box_empty')) + '</div>';
      } else if(plan.count === 0){
        repBox.innerHTML = '<div class="da-empty">' + esc(QI18N.t('da.rep_box_nomatch', { q: needle })) + '</div>';
      } else {
        repBox.innerHTML = plan.previews.map(p =>
          `<div class="da-diff-item">`
          + `<div class="da-diff-line">${esc(QI18N.t('da.line_n', { n: p.line }))}${p.isArrWrap ? esc(QI18N.t('da.arr_wrap')) : ''}</div>`
          + `<div class="da-diff-old">- ${esc(p.before)}</div>`
          + `<div class="da-diff-new">+ ${esc(p.after)}</div>`
          + `</div>`
        ).join('') + (plan.count > plan.previews.length ? `<div class="da-diff-more">${esc(QI18N.t('da.more_omitted', { n: plan.count - plan.previews.length }))}</div>` : '');
      }
    }
    renderTplStatus();
  }

  function renderTplStatus(){
    const el = $('#daTplStatus');
    if(!el) return;
    if(!st.tplResult){
      el.className = 'da-tpl-status';
      el.textContent = '';
      return;
    }
    if(st.tplResult.ok){
      el.className = 'da-tpl-status ok';
      const prefix = st.tplResult.isReplaced ? QI18N.t('da.tpl_ok_rep') : QI18N.t('da.tpl_ok_cur');
      const prev = st.tplResult.preview.length > 140 ? (st.tplResult.preview.slice(0, 140) + '…') : st.tplResult.preview;
      el.textContent = prefix + prev;
    } else if(st.tplResult.error){
      el.className = 'da-tpl-status err';
      el.textContent = QI18N.t('da.tpl_err_pfx') + st.tplResult.error;
    } else {
      el.className = 'da-tpl-status';
      el.textContent = '';
    }
  }

  function openDynamicAssist(){
    ensureHostBridge();
    const ctxMsg = buildHostCtxMsg();
    postDaMsg(ctxMsg);
    // 桌面壳环境：优先打开真正的独立桌面窗口（支持拖拽并排对照编辑）
    if(typeof window.openDynamicAssistWindow === 'function'){
      const sideText = (ctxMsg.reType === 'replaceRequest') ? QI18N.t('re.dyn_req') : QI18N.t('re.dyn_resp');
      const title = QI18N.t('da.title_side', { side: sideText }) + ' — qing';
      let opened = false;
      try{ opened = !!window.openDynamicAssistWindow(DA_HOST_SID, title); }catch(e){}
      if(opened) return;
    }

    // 浏览器兜底：无桌面壳时回退到页内模态弹窗
    st.standalone = false;
    ensureDynAssistDlg();
    st.open = true;
    st.appliedCount = 0;
    bumpApplied(0);
    syncStandaloneHeaderMeta();

    $('#reDynAssistOv').classList.add('show');
    $('#reDynAssistDlg').classList.add('show');
    requestAnimationFrame(() => {
      const seg = $('#daScopeSeg');
      if(seg && typeof syncTabIndicator === 'function'){
        syncTabIndicator(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-scope', animate: false });
      }
    });

    loadRecentFlows(true);
    if(st.raw || st.flowId){
      runInspect({ fillSampleRaw: false });
    } else {
      renderAll();
    }
    setTimeout(() => {
      const tin = $('#daTargetIn');
      if(tin) tin.focus();
    }, 40);
  }

  function closeDynamicAssist(){
    if(isStandaloneWin()){
      try{
        if(typeof window.winClose === 'function'){ window.winClose(); return; }
        if(typeof window.childWinClose === 'function'){ window.childWinClose(); return; }
      }catch(e){}
      window.close();
      return;
    }
    st.open = false;
    const ov = $('#reDynAssistOv'), d = $('#reDynAssistDlg');
    if(ov) ov.classList.remove('show');
    if(d) d.classList.remove('show');
  }

  // 独立「变量助手」窗口（/dynassist）启动入口
  async function initDynamicAssistWindow(){
    st.standalone = true;
    st.open = true;
    document.body.classList.add('dynassistwin');

    // 主题、强调色、动效档位与浮层质感同步
    applyThemeFromLocalOrSSR();
    if(typeof applyMotionMode === 'function'){
      try{ applyMotionMode(localStorage.getItem(MOTION_KEY) || 'system', false); }catch(e){}
    }
    if(typeof initAccent === 'function') initAccent();
    if(typeof initSurface === 'function') initSurface();
    try{ await syncThemeFromKernel(); }catch(e){}

    // 读初始上下文
    const stored = readStoredCtx();
    st.hostSid = (typeof DYN_ASSIST_SID === 'string' && DYN_ASSIST_SID) ? DYN_ASSIST_SID : (stored && stored.sid) || '';
    if(stored && (!st.hostSid || stored.sid === st.hostSid)){
      st.remoteCtx = stored;
    }

    // 建立跨窗双向监听（同时兼容 BroadcastChannel 与 storage）
    const ch = getDaChannel();
    if(ch){
      ch.addEventListener('message', (e) => handleStandaloneMsg(e.data));
    }
    window.addEventListener('storage', (e) => {
      if((e.key === DA_CTX_KEY || e.key === DA_ACK_KEY) && e.newValue){
        try{ handleStandaloneMsg(JSON.parse(e.newValue)); }catch(err){}
      }
    });

    ensureDynAssistDlg();
    $('#reDynAssistDlg').classList.add('show');
    st.appliedCount = 0;
    bumpApplied(0);
    syncStandaloneHeaderMeta();

    // 若窗口是从缓存复用激活的，主动向当前宿主 ping 一次拿最新上下文
    if(st.hostSid){
      postDaMsg({ type: 'cmd', ts: Date.now(), sid: st.hostSid, reqId: 'ping-' + Date.now(), action: 'ping' });
    }

    requestAnimationFrame(() => {
      const seg = $('#daScopeSeg');
      if(seg && typeof syncTabIndicator === 'function'){
        syncTabIndicator(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-scope', animate: false });
      }
    });

    await loadRecentFlows(true);
    renderAll();
    if(typeof hideBootMask === 'function') hideBootMask();
    setTimeout(() => {
      const tin = $('#daTargetIn');
      if(tin) tin.focus();
    }, 60);
  }

  if(window.QI18N && typeof window.QI18N.onChange === 'function'){
    window.QI18N.onChange(() => {
      try{
        if(!st.open && !isStandaloneWin()) return;
        syncStandaloneHeaderMeta();
        bumpApplied(0);
        const fIn = $('#daFlowFilter'); if(fIn) fIn.placeholder = QI18N.t('da.filter_url_ph');
        const rIn = $('#daRawTa'); if(rIn) rIn.placeholder = QI18N.t('da.raw_ph');
        const tIn = $('#daTargetIn'); if(tIn) tIn.placeholder = QI18N.t('da.target_ph');
        renderAll();
      }catch(_e){}
    });
  }

  window.openDynamicAssist = openDynamicAssist;
  window.closeDynamicAssist = closeDynamicAssist;
  window.initDynamicAssistWindow = initDynamicAssistWindow;
  window.__qingDynAssist = { planBodyReplace: dynPlanBodyReplace };
})();

