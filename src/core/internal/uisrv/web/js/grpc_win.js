// ============================================================
// gRPC 独立多标签调试客户端窗口 (/grpc)
// 复用全局 .listtabs、syncTabIndicator、QMOTION、LAYER、QUI.placeMenu、
// QCore、QHLCore、qSvg、.cmenu、.rpd、QSAVE 与 #rcTip。
// ============================================================
(function(){
  'use strict';

  const GRPC_INTENT_KEY = 'qing.tool.intent.grpc';
  const LS_SIDE_W = 'qing.grpc.sideW';
  const LS_SIDE_COLLAPSED = 'qing.grpc.sideCollapsed';
  const LS_LAYOUT = 'qing.grpc.layout';
  const LS_SPLIT_RATIO = 'qing.grpc.splitRatio';
  const GLOBAL_ENV_ID = 'environment-global';

  const GRPC_T = (k, p) => (window.QI18N && QI18N.t) ? QI18N.t(k, p) : k;
  const GRPC_ESC = (s) => (window.QCore && typeof QCore.esc === 'function')
    ? QCore.esc(s)
    : String(s == null ? '' : s);
  const GRPC_TOAST = (m) => { if(typeof toast === 'function') toast(m); };
  const GRPC_ICO = (name, cls) => (typeof window.qSvg === 'function') ? window.qSvg(name, cls || 'qi') : '';
  const GRPC_FMT_BYTES = (n) => (window.QCore && typeof QCore.fmtBytes === 'function')
    ? QCore.fmtBytes(n || 0)
    : ((n || 0) + ' B');
  const GRPC_FMT_DUR = (ms) => (window.QCore && typeof QCore.fmtDuration === 'function')
    ? QCore.fmtDuration(ms || 0)
    : ((ms || 0) + 'ms');

  const CALL_BADGE = { unary:'U', server_stream:'SS', client_stream:'CS', bidi_stream:'BD' };
  const ACTIVE_STATES = new Set(['connecting', 'streaming', 'half_closed']);
  const GRPC_STATE_KEYS = {
    idle: 'grpc.state_idle',
    connecting: 'grpc.state_connecting',
    streaming: 'grpc.state_streaming',
    half_closed: 'grpc.state_half_closed',
    completed: 'grpc.state_completed',
    error: 'grpc.state_error',
    cancelled: 'grpc.state_cancelled',
  };

  function lsGet(k, def){
    try{
      const v = localStorage.getItem(k);
      return v === null ? def : v;
    }catch(_e){ return def; }
  }
  function lsSet(k, v){
    try{ localStorage.setItem(k, String(v)); }catch(_e){}
  }

  function clamp(n, min, max){
    if(!isFinite(n)) return min;
    return Math.max(min, Math.min(max, n));
  }

  function gFmtTimestamp(ts){
    if(!ts) return '';
    try{
      const d = new Date(ts);
      const pad = (n, w) => String(n).padStart(w || 2, '0');
      return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${pad(d.getMilliseconds(), 3)}`;
    }catch(_e){ return ''; }
  }

  function gFormatHexDump(hexStr){
    let clean = String(hexStr || '').replace(/\s+/g, '').toUpperCase();
    if(!clean) return '';
    const maxHexChars = 64 * 1024 * 2;
    let truncated = false;
    if(clean.length > maxHexChars){
      clean = clean.slice(0, maxHexChars);
      truncated = true;
    }
    const len = clean.length - (clean.length % 2);
    const lines = [];
    for(let off = 0; off < len; off += 32){
      const hexParts = [];
      let ascii = '';
      for(let j = off; j < off + 32 && j < len; j += 2){
        const pair = clean.slice(j, j + 2);
        hexParts.push(pair);
        const c = parseInt(pair, 16);
        ascii += (c >= 0x20 && c <= 0x7e) ? String.fromCharCode(c) : '.';
      }
      const addr = (off >> 1).toString(16).padStart(4, '0');
      lines.push(`${addr}  ${hexParts.join(' ').padEnd(47, ' ')}  ${ascii}`);
    }
    if(truncated) lines.push('… (Hex preview truncated at 64 KB)');
    return lines.join('\n');
  }

  function gShQuote(s){
    return "'" + String(s == null ? '' : s).replace(/'/g, "'\"'\"'") + "'";
  }

  const gState = {
    inited: false,
    layersRegistered: false,
    nativeDialogs: false,
    sideTab: 'tree', // tree | history
    histSub: 'history', // history | presets
    sideFilter: '',
    sideW: clamp(parseInt(lsGet(LS_SIDE_W, '268'), 10) || 268, 200, 440),
    sideCollapsed: lsGet(LS_SIDE_COLLAPSED, '0') === '1',
    layout: lsGet(LS_LAYOUT, 'vertical') === 'horizontal' ? 'horizontal' : 'vertical',
    splitRatio: clamp(parseFloat(lsGet(LS_SPLIT_RATIO, '0.48')) || 0.48, 0.22, 0.78),
    collapsedSvcs: new Set(),
    services: [],
    methodsByPath: Object.create(null),
    reflections: [],
    protoCfg: { importPaths: [], sources: [], inline: [], descriptors: [] },
    envs: { activatedId: '', environments: [] },
    history: [],
    presets: [],
    tabs: [],
    activeTabId: '',
    tabSeq: 1,
    streams: new Map(), // tabId -> { es, gen }
    streamGen: 1,
    closePresetDlg: null,
    histOpenSeq: 0,
  };

  function gStateLabel(status){
    const key = GRPC_STATE_KEYS[status] || GRPC_STATE_KEYS.idle;
    return GRPC_T(key);
  }

  function gDefaultAuth(init){
    return Object.assign({
      mode: 'none',
      token: '',
      username: '',
      password: '',
      key: 'x-api-key',
      value: '',
    }, init || {});
  }

  function gIsCustomAuth(tab){
    return !!(tab && tab.auth && tab.auth.mode && tab.auth.mode !== 'none');
  }

  function gIsCustomTransport(tab){
    if(!tab || !tab.transport) return false;
    const t = tab.transport;
    return t.insecureSkipVerify === false
      || !!t.useLocalProxy
      || !!t.useTlsForWeb
      || t.compression === 'gzip'
      || (t.timeoutMs !== undefined && t.timeoutMs !== 30000)
      || !!(t.caCertPath || '').trim()
      || !!(t.clientCertPath || '').trim()
      || !!(t.clientKeyPath || '').trim();
  }

  function gValidMetaCount(tab){
    return (tab && Array.isArray(tab.metadata))
      ? tab.metadata.filter(r => r && r.on !== false && String(r.k || '').trim()).length
      : 0;
  }

  function newTabData(init){
    const id = 'gt-' + (gState.tabSeq++) + '-' + Date.now().toString(36);
    const o = init || {};
    const initAuth = o.auth || (o.transport && o.transport.auth) || null;
    const metaRows = Array.isArray(o.metadata) && o.metadata.length
      ? o.metadata.map(x => Object.assign({}, x))
      : [];
    if(!metaRows.length || (metaRows[metaRows.length - 1].k || metaRows[metaRows.length - 1].v)){
      metaRows.push({ on: true, k: '', v: '' });
    }
    return {
      id,
      title: o.title || (o.fullPath ? o.fullPath.split('/').pop() : GRPC_T('grpc.new_tab')),
      target: o.target || 'localhost:50051',
      fullPath: o.fullPath || '',
      protocol: o.protocol || 'grpc',
      callType: o.callType || 'unary',
      payloadMode: o.payloadMode || 'json', // json | raw-hex | raw-b64
      payload: o.payload !== undefined ? o.payload : '{}',
      reqMessage: o.reqMessage || '',
      respMessage: o.respMessage || '',
      reqTab: 'body', // body | metadata | auth | conn
      respTab: 'timeline', // timeline | headers | trailers
      msgFilter: 'all', // all | in | out
      msgSearch: '',
      msgViews: Object.create(null), // seq -> 'json' | 'hex'
      autoScroll: true,
      metadata: metaRows,
      auth: gDefaultAuth(initAuth),
      transport: Object.assign({
        insecureSkipVerify: true,
        useLocalProxy: false,
        useTlsForWeb: false,
        compression: '',
        timeoutMs: 30000,
        caCertPath: '',
        clientCertPath: '',
        clientKeyPath: '',
      }, o.transport || {}),
      snap: {
        status: 'idle',
        httpStatus: 0,
        grpcStatus: '',
        grpcStatusName: '',
        grpcMessage: '',
        error: '',
        headers: [],
        trailers: [],
        messages: [],
        elapsedMs: 0,
      },
      expandedSeqs: new Set(),
      msgSeqSet: new Set(),
      runGen: 0,
      sampleSeq: 0,
    };
  }

  function activeTab(){
    return gState.tabs.find(t => t.id === gState.activeTabId) || gState.tabs[0] || null;
  }

  function gMsgText(m){
    const obj = (m.json !== undefined && m.json !== null) ? m.json : (m.wire !== undefined ? m.wire : null);
    if(obj !== null) return { text: JSON.stringify(obj, null, 2), isJson: true };
    return { text: m.rawHex || '', isJson: false };
  }

  function gHighlightJSON(text){
    if(window.QHLCore && typeof QHLCore.qhl === 'function'){
      try{ return QHLCore.qhl(text, 'json'); }catch(_e){}
    }
    return GRPC_ESC(text);
  }

  function gCopy(text, label){
    if(!String(text == null ? '' : text)){
      GRPC_TOAST(GRPC_T('common.nothing_to_copy'));
      return;
    }
    if(!window.QCore || typeof QCore.copyText !== 'function') return;
    QCore.copyText(text, {
      okMsg: label ? (GRPC_T('common.copied') + ': ' + label) : GRPC_T('common.copied'),
      emptyMsg: GRPC_T('common.nothing_to_copy'),
    });
  }

  function gReadEditorValue(ta, fallback){
    if(!ta) return fallback;
    if(window.EDX && typeof EDX.getValue === 'function'){
      try{ return String(EDX.getValue(ta)); }catch(_e){}
    }
    return ta.value;
  }

  function gAttachEditor(ta, langFn, onChange){
    if(!ta) return;
    if(onChange) ta.addEventListener('input', () => onChange(ta.value));
    if(window.EDX && typeof EDX.attach === 'function'){
      try{
        EDX.attach(ta, { gutter: true, wrap: true, type: langFn || (() => 'json') });
        const sib = ta.nextElementSibling;
        if(sib && sib.classList && sib.classList.contains('edx-cm')){
          sib.style.height = '';
        }
        return;
      }catch(_e){}
    }
    if(typeof codeHLFor === 'function' && ta.dataset.cm !== '1'){
      try{ codeHLFor(ta, langFn || (() => 'json')); }catch(_e){}
    }
  }

  function gSyncTabInd(box, opts){
    if(!box || typeof syncTabIndicator !== 'function') return;
    try{ syncTabIndicator(box, opts); }catch(_e){}
  }

  async function gFetchJSON(url, opts){
    const o = Object.assign({ cache: 'no-store' }, opts || {});
    const method = String(o.method || 'GET').toUpperCase();
    const headers = Object.assign({}, o.headers || {});
    if(o.body && typeof o.body !== 'string'){
      if(!Object.keys(headers).some(k => k.toLowerCase() === 'content-type')){
        headers['Content-Type'] = 'application/json';
      }
      o.body = JSON.stringify(o.body);
    } else if(method !== 'GET' && method !== 'HEAD' && method !== 'OPTIONS'){
      if(!Object.keys(headers).some(k => k.toLowerCase() === 'content-type')){
        headers['Content-Type'] = 'application/json';
      }
    }
    o.headers = headers;
    const fn = (typeof coreFetch === 'function') ? coreFetch : fetch;
    const r = await fn(url, o);
    const txt = await r.text();
    let data = null;
    if(txt){
      try{ data = JSON.parse(txt); }catch(_e){ data = null; }
    }
    if(!r.ok){
      const msg = (data && data.error) || txt || ('HTTP ' + r.status);
      throw new Error(msg);
    }
    return data !== null ? data : {};
  }

  async function gLoadCatalog(){
    try{
      const [hRes, tRes, cfgRes, reflRes, histRes, pRes, envRes] = await Promise.all([
        gFetchJSON('/api/health').catch(() => ({})),
        gFetchJSON('/api/proto/tree').catch(() => ({})),
        gFetchJSON('/api/proto/config').catch(() => ({})),
        gFetchJSON('/api/proto/reflection').catch(() => ({})),
        gFetchJSON('/api/grpc/history').catch(() => ({})),
        gFetchJSON('/api/grpc/presets').catch(() => ({})),
        gFetchJSON('/api/rest/environments').catch(() => ({})),
      ]);
      gState.nativeDialogs = !!hRes.nativeDialogs;
      gState.services = (tRes.tree && Array.isArray(tRes.tree.services)) ? tRes.tree.services : [];
      gState.methodsByPath = Object.create(null);
      gState.services.forEach(s => {
        (s.methods || []).forEach(m => { gState.methodsByPath[m.fullPath] = m; });
      });
      if(cfgRes && cfgRes.config) gState.protoCfg = cfgRes.config;
      gState.reflections = Array.isArray(reflRes.items) ? reflRes.items : [];
      gState.history = Array.isArray(histRes.items) ? histRes.items : [];
      gState.presets = Array.isArray(pRes.items) ? pRes.items : [];
      if(envRes && Array.isArray(envRes.environments)){
        gState.envs = {
          activatedId: envRes.activatedId || '',
          environments: envRes.environments,
        };
      }
    }catch(_e){}
  }

  function gCloseStream(tabId){
    const rec = gState.streams.get(tabId);
    if(rec){
      try{ if(rec.es) rec.es.close(); }catch(_e){}
      gState.streams.delete(tabId);
    }
  }

  function gApplySnap(tab, snap){
    if(!snap) return;
    Object.assign(tab.snap, {
      status: snap.status || tab.snap.status,
      httpStatus: snap.httpStatus !== undefined ? snap.httpStatus : tab.snap.httpStatus,
      grpcStatus: snap.grpcStatus !== undefined ? snap.grpcStatus : tab.snap.grpcStatus,
      grpcStatusName: snap.grpcStatusName !== undefined ? snap.grpcStatusName : tab.snap.grpcStatusName,
      grpcMessage: snap.grpcMessage !== undefined ? snap.grpcMessage : tab.snap.grpcMessage,
      error: snap.error !== undefined ? snap.error : tab.snap.error,
      elapsedMs: snap.elapsedMs !== undefined ? snap.elapsedMs : tab.snap.elapsedMs,
    });
    if(Array.isArray(snap.headers)) tab.snap.headers = snap.headers;
    if(Array.isArray(snap.trailers)) tab.snap.trailers = snap.trailers;
    if(Array.isArray(snap.messages)){
      tab.snap.messages = snap.messages;
      tab.msgSeqSet = new Set(snap.messages.map(x => x.seq));
    }
  }

  function gOpenStream(tab, expectNewRun){
    gCloseStream(tab.id);
    if(typeof EventSource === 'undefined') return null;
    const gen = gState.streamGen++;
    let seenRun = !expectNewRun;
    const es = new EventSource('/api/grpc/session/stream?sessionId=' + encodeURIComponent(tab.id));
    const rec = { es, gen, get seenRun(){ return seenRun; } };
    gState.streams.set(tab.id, rec);

    const isStale = () => {
      const cur = gState.streams.get(tab.id);
      return !cur || cur.gen !== gen;
    };

    const handleState = (snap) => {
      if(isStale() || !snap) return;
      gApplySnap(tab, snap);
      if(seenRun && !ACTIVE_STATES.has(tab.snap.status)){
        gCloseStream(tab.id);
        gRefreshHistorySoon();
      }
      if(tab.id === gState.activeTabId) gUpdateRespStatusAndActs();
      else gSyncTabDot(tab);
    };

    es.addEventListener('snapshot', e => {
      if(isStale()) return;
      try{
        const snap = JSON.parse(e.data);
        if(!snap) return;
        if(expectNewRun && !seenRun && !ACTIVE_STATES.has(snap.status)) return;
        if(ACTIVE_STATES.has(snap.status)) seenRun = true;
        handleState(snap);
        if(tab.snap.messages.length){
          const last = tab.snap.messages[tab.snap.messages.length - 1];
          tab.expandedSeqs.add(last.seq);
        }
        if(tab.id === gState.activeTabId) gRenderRespBody();
      }catch(_e){}
    });
    es.addEventListener('cleared', e => {
      if(isStale()) return;
      seenRun = true;
      try{
        const snap = JSON.parse(e.data);
        tab.snap.messages = [];
        tab.msgSeqSet = new Set();
        tab.expandedSeqs.clear();
        tab.snap.headers = [];
        tab.snap.trailers = [];
        tab.snap.error = '';
        handleState(snap);
        if(tab.id === gState.activeTabId) gRenderRespBody();
      }catch(_e){}
    });
    es.addEventListener('state', e => {
      if(isStale()) return;
      seenRun = true;
      try{
        const snap = JSON.parse(e.data);
        const prevErr = tab.snap.error;
        handleState(snap);
        if(tab.id === gState.activeTabId && tab.snap.error !== prevErr) gRenderRespBody();
      }catch(_e){}
    });
    es.addEventListener('headers', e => {
      if(isStale()) return;
      seenRun = true;
      try{
        tab.snap.headers = JSON.parse(e.data) || [];
        if(tab.id === gState.activeTabId){
          gUpdateRespTabCounts();
          if(tab.respTab === 'headers') gRenderRespBody();
        }
      }catch(_e){}
    });
    es.addEventListener('trailers', e => {
      if(isStale()) return;
      seenRun = true;
      try{
        tab.snap.trailers = JSON.parse(e.data) || [];
        if(tab.id === gState.activeTabId){
          gUpdateRespTabCounts();
          if(tab.respTab === 'trailers') gRenderRespBody();
        }
      }catch(_e){}
    });
    es.addEventListener('dropped', () => {
      if(isStale()) return;
      gFetchJSON('/api/grpc/session/state?sessionId=' + encodeURIComponent(tab.id))
        .then(r => {
          if(isStale() || !r || !r.ok || !r.state) return;
          gApplySnap(tab, r.state);
          if(tab.id === gState.activeTabId){
            gUpdateRespStatusAndActs();
            if(tab.respTab === 'timeline') gRenderTimelineList(tab);
          }
        })
        .catch(() => {});
    });
    es.addEventListener('message', e => {
      if(isStale()) return;
      seenRun = true;
      try{
        const m = JSON.parse(e.data);
        if(m && !tab.msgSeqSet.has(m.seq)){
          tab.msgSeqSet.add(m.seq);
          tab.snap.messages.push(m);
          if(tab.snap.messages.length > 1000){
            const drop = tab.snap.messages.length - 1000;
            for(let i = 0; i < drop; i++) tab.msgSeqSet.delete(tab.snap.messages[i].seq);
            tab.snap.messages.splice(0, drop);
          }
          if(tab.snap.messages.length <= 4) tab.expandedSeqs.add(m.seq);
          if(tab.id === gState.activeTabId){
            gUpdateRespStatusAndActs();
            if(tab.respTab === 'timeline') gAppendTimelineMsg(tab, m);
          }
        }
      }catch(_e){}
    });
    es.onerror = () => {
      if(!isStale() && es.readyState === 2) gCloseStream(tab.id);
    };
    return rec;
  }

  let _histTimer = null;
  function gRefreshHistorySoon(delayMs){
    if(_histTimer) clearTimeout(_histTimer);
    const ms = delayMs !== undefined ? delayMs : 300;
    _histTimer = setTimeout(async () => {
      const r = await gFetchJSON('/api/grpc/history').catch(() => ({}));
      if(Array.isArray(r.items)){
        gState.history = r.items;
        if(gState.sideTab === 'history' && gState.histSub === 'history'){
          gUpdateSideTabsUI(false);
          gRenderSideList();
        }
      }
    }, ms);
  }

  function gSyncPayloadFromDOM(tab){
    if(!tab || tab.id !== gState.activeTabId) return;
    const ta = document.getElementById('gPayloadTa');
    if(ta) tab.payload = gReadEditorValue(ta, tab.payload);
  }

  function gBuildStartReq(tab){
    gSyncPayloadFromDOM(tab);
    const meta = (tab.metadata || [])
      .filter(r => r && r.on !== false && String(r.k || '').trim())
      .map(r => [String(r.k).trim(), String(r.v || '')]);
    const authPayload = gIsCustomAuth(tab) ? Object.assign({}, tab.auth) : undefined;
    return {
      sessionId: tab.id,
      fullPath: tab.fullPath.trim(),
      callType: tab.callType,
      payloadMode: tab.payloadMode,
      payload: tab.payload || '',
      reqMessage: tab.reqMessage || '',
      respMessage: tab.respMessage || '',
      transport: Object.assign({}, tab.transport, {
        target: tab.target.trim(),
        protocol: tab.protocol,
        metadata: meta,
        auth: authPayload,
      }),
    };
  }

  function gBuildGrpcurlCmd(tab){
    const req = gBuildStartReq(tab);
    const tr = req.transport;
    const parts = ['grpcurl'];
    if(tr.protocol === 'grpc-h2c'){
      parts.push('-plaintext');
    } else if(tr.protocol === 'grpc-web' || tr.protocol === 'grpc-web-text'){
      if(!tr.useTlsForWeb && !String(tr.target || '').startsWith('https://')) parts.push('-plaintext');
      else if(tr.insecureSkipVerify) parts.push('-insecure');
    } else {
      if(tr.insecureSkipVerify) parts.push('-insecure');
      if((tr.caCertPath || '').trim()) parts.push('-cacert', gShQuote(tr.caCertPath.trim()));
      if((tr.clientCertPath || '').trim()) parts.push('-cert', gShQuote(tr.clientCertPath.trim()));
      if((tr.clientKeyPath || '').trim()) parts.push('-key', gShQuote(tr.clientKeyPath.trim()));
    }
    if(tr.timeoutMs > 0){
      parts.push('-max-time', String(Math.max(1, Math.round(tr.timeoutMs / 1000))));
    }
    const headers = (tr.metadata || []).slice();
    const setH = (k, v) => {
      const idx = headers.findIndex(x => String(x[0]).toLowerCase() === k.toLowerCase());
      if(idx >= 0) headers[idx] = [k, v];
      else headers.push([k, v]);
    };
    if(tr.auth && tr.auth.mode === 'bearer' && (tr.auth.token || '').trim()){
      setH('authorization', 'Bearer ' + tr.auth.token.trim());
    } else if(tr.auth && tr.auth.mode === 'basic' && (tr.auth.username || tr.auth.password)){
      try{
        setH('authorization', 'Basic ' + btoa(unescape(encodeURIComponent((tr.auth.username || '') + ':' + (tr.auth.password || '')))));
      }catch(_e){
        setH('authorization', 'Basic <base64>');
      }
    } else if(tr.auth && tr.auth.mode === 'apikey' && (tr.auth.key || '').trim()){
      setH(tr.auth.key.trim(), tr.auth.value || '');
    }
    if(tr.compression === 'gzip'){
      setH('grpc-encoding', 'gzip');
    }
    headers.forEach(kv => {
      parts.push('-H', gShQuote(`${kv[0]}: ${kv[1]}`));
    });
    const meth = gState.methodsByPath[req.fullPath];
    const isRefl = !!(meth && meth.source && meth.source.startsWith('reflection:'));
    if(!isRefl && gState.protoCfg){
      (gState.protoCfg.importPaths || []).forEach(ip => {
        if(ip) parts.push('-import-path', gShQuote(ip));
      });
      (gState.protoCfg.sources || []).forEach(src => {
        if(!src) return;
        const low = src.toLowerCase();
        if(low.endsWith('.desc') || low.endsWith('.binpb') || low.endsWith('.protoset')){
          parts.push('-protoset', gShQuote(src));
        } else if(low.endsWith('.proto')){
          parts.push('-proto', gShQuote(src));
        }
      });
    }
    if(req.payloadMode === 'json' && String(req.payload || '').trim()){
      let compact = String(req.payload).trim();
      try{ compact = JSON.stringify(JSON.parse(compact)); }catch(_e){}
      parts.push('-d', gShQuote(compact));
    }
    const target = String(tr.target || 'localhost:50051').replace(/^https?:\/\//i, '').replace(/\/+$/, '');
    const methodArg = String(req.fullPath || '').replace(/^\/+/, '');
    parts.push(gShQuote(target));
    if(methodArg) parts.push(gShQuote(methodArg));
    return parts.join(' ');
  }

  async function gStartCall(tab){
    if(!tab) return;
    if(!tab.target.trim()){ GRPC_TOAST(GRPC_T('grpc.need_target')); return; }
    if(!tab.fullPath.trim()){ GRPC_TOAST(GRPC_T('grpc.method_ph')); return; }
    gSyncPayloadFromDOM(tab);
    const runGen = ++tab.runGen;
    tab.snap.status = 'connecting';
    tab.snap.httpStatus = 0;
    tab.snap.grpcStatus = '';
    tab.snap.grpcStatusName = '';
    tab.snap.grpcMessage = '';
    tab.snap.error = '';
    tab.snap.messages = [];
    tab.msgSeqSet = new Set();
    tab.snap.headers = [];
    tab.snap.trailers = [];
    tab.snap.elapsedMs = 0;
    tab.expandedSeqs.clear();
    tab.msgViews = Object.create(null);
    if(tab.id === gState.activeTabId){
      gUpdateRespStatusAndActs();
      gRenderRespBody();
    } else {
      gSyncTabDot(tab);
    }

    const streamRec = gOpenStream(tab, true);
    const res = await gFetchJSON('/api/grpc/session/start', {
      method: 'POST',
      body: gBuildStartReq(tab),
    }).catch(e => ({ ok: false, error: (e && e.message) || GRPC_T('grpc.err_start_failed') }));

    if(tab.runGen !== runGen) return;
    if(!res || !res.ok){
      gCloseStream(tab.id);
      tab.snap.status = 'error';
      tab.snap.error = (res && res.error) || GRPC_T('grpc.err_start_failed');
      if(tab.id === gState.activeTabId){
        gUpdateRespStatusAndActs();
        gRenderRespBody();
      } else {
        gSyncTabDot(tab);
      }
      return;
    }
    if(res.state){
      gApplySnap(tab, res.state);
      if(tab.snap.messages.length){
        tab.expandedSeqs.add(tab.snap.messages[tab.snap.messages.length - 1].seq);
      }
      if(!ACTIVE_STATES.has(tab.snap.status)){
        gCloseStream(tab.id);
        gRefreshHistorySoon();
      } else {
        setTimeout(async () => {
          if(tab.runGen !== runGen) return;
          if(streamRec && streamRec.seenRun) return;
          const stRes = await gFetchJSON('/api/grpc/session/state?sessionId=' + encodeURIComponent(tab.id)).catch(() => null);
          if(tab.runGen !== runGen || !stRes || !stRes.ok || !stRes.state) return;
          gApplySnap(tab, stRes.state);
          if(tab.snap.messages.length){
            tab.expandedSeqs.add(tab.snap.messages[tab.snap.messages.length - 1].seq);
          }
          if(!ACTIVE_STATES.has(tab.snap.status)){
            gCloseStream(tab.id);
            gRefreshHistorySoon();
          }
          if(tab.id === gState.activeTabId){
            gUpdateRespStatusAndActs();
            gRenderRespBody();
          } else {
            gSyncTabDot(tab);
          }
        }, 400);
      }
    }
    if(tab.id === gState.activeTabId){
      gUpdateRespStatusAndActs();
      gRenderRespBody();
    } else {
      gSyncTabDot(tab);
    }
  }

  async function gSendStreamMsg(tab){
    if(!tab) return;
    gSyncPayloadFromDOM(tab);
    const res = await gFetchJSON('/api/grpc/session/send', {
      method: 'POST',
      body: { sessionId: tab.id, payloadMode: tab.payloadMode, payload: tab.payload || '' },
    }).catch(e => ({ ok: false, error: (e && e.message) || GRPC_T('grpc.err_send_failed') }));
    if(!res || !res.ok) GRPC_TOAST((res && res.error) || GRPC_T('grpc.err_send_failed'));
  }

  async function gHalfClose(tab){
    if(!tab) return;
    const res = await gFetchJSON('/api/grpc/session/halfclose', {
      method: 'POST',
      body: { sessionId: tab.id },
    }).catch(() => ({}));
    if(res.state) gApplySnap(tab, res.state);
    if(tab.id === gState.activeTabId) gUpdateRespStatusAndActs();
    else gSyncTabDot(tab);
  }

  async function gCancel(tab){
    if(!tab) return;
    const res = await gFetchJSON('/api/grpc/session/cancel', {
      method: 'POST',
      body: { sessionId: tab.id },
    }).catch(() => ({}));
    if(res.state) gApplySnap(tab, res.state);
    gCloseStream(tab.id);
    if(tab.id === gState.activeTabId) gUpdateRespStatusAndActs();
    else gSyncTabDot(tab);
  }

  function gApplyMethod(meth, openNew){
    const cur = activeTab();
    if(cur) gSyncPayloadFromDOM(cur);
    let tab = openNew ? null : cur;
    if(!tab){
      tab = newTabData();
      gState.tabs.push(tab);
    }
    tab.fullPath = meth.fullPath;
    tab.title = meth.method || meth.fullPath.split('/').pop();
    tab.callType = meth.callType || 'unary';
    tab.reqMessage = meth.input || '';
    tab.respMessage = meth.output || '';
    // Reflection 来源的方法：自动填回目标地址与协议
    if(meth.source && String(meth.source).startsWith('reflection:')){
      const reflTarget = String(meth.source).slice('reflection:'.length).trim();
      const knownTargets = new Set(gState.reflections.map(r => r.target));
      if(reflTarget && (!tab.target || tab.target === 'localhost:50051' || knownTargets.has(tab.target))){
        tab.target = reflTarget;
        const hit = gState.reflections.find(r => r.target === reflTarget);
        if(hit && hit.protocol) tab.protocol = hit.protocol;
      }
    }
    gState.activeTabId = tab.id;
    gRenderTabBar(true);
    gRenderReqBar();
    gRenderReqPane(false);
    gRenderRespPane(false);
    gHighlightActiveMethodInTree();
    if(tab.payloadMode === 'json' && meth.input){
      const sampleSeq = ++tab.sampleSeq;
      const expectPath = tab.fullPath;
      gFetchJSON('/api/proto/sample', { method: 'POST', body: { message: meth.input } })
        .then(r => {
          if(r && r.ok && tab.sampleSeq === sampleSeq && tab.fullPath === expectPath){
            tab.payload = r.sample;
            if(tab.id === gState.activeTabId && tab.reqTab === 'body') gRenderReqBody();
          }
        })
        .catch(() => {});
    }
  }

  function gDefaultTransport(init){
    return Object.assign({
      insecureSkipVerify: true,
      useLocalProxy: false,
      useTlsForWeb: false,
      compression: '',
      timeoutMs: 30000,
      caCertPath: '',
      clientCertPath: '',
      clientKeyPath: '',
    }, init || {});
  }

  function gApplyRecord(rec, openNew){
    const cur = activeTab();
    if(cur) gSyncPayloadFromDOM(cur);
    let tab = openNew ? null : cur;
    if(!tab){
      tab = newTabData();
      gState.tabs.push(tab);
    } else {
      // 复用标签页时必须关闭旧流并彻底重置响应与请求敏感状态，避免 omitempty 缺省字段残留
      gCloseStream(tab.id);
      tab.runGen++;
      tab.sampleSeq++;
      tab.snap = {
        status: 'idle',
        httpStatus: 0,
        grpcStatus: '',
        grpcStatusName: '',
        grpcMessage: '',
        error: '',
        headers: [],
        trailers: [],
        messages: [],
        elapsedMs: 0,
      };
      tab.expandedSeqs.clear();
      tab.msgSeqSet = new Set();
      tab.msgViews = Object.create(null);
      tab.metadata = [{ on: true, k: '', v: '' }];
      tab.auth = gDefaultAuth(null);
      tab.transport = gDefaultTransport(null);
    }
    tab.target = rec.target || (rec.transport && rec.transport.target) || 'localhost:50051';
    tab.fullPath = rec.fullPath || '';
    tab.title = rec.name || (tab.fullPath ? tab.fullPath.split('/').pop() : GRPC_T('grpc.new_tab'));
    tab.protocol = rec.protocol || (rec.transport && rec.transport.protocol) || 'grpc';
    tab.callType = rec.callType || 'unary';
    tab.payloadMode = rec.payloadMode || 'json';
    tab.payload = rec.payload !== undefined ? rec.payload : '';
    tab.reqMessage = rec.reqMessage || '';
    tab.respMessage = rec.respMessage || '';
    if(rec.transport){
      const trClean = Object.assign({}, rec.transport);
      const trMeta = trClean.metadata;
      const trAuth = trClean.auth;
      delete trClean.metadata;
      delete trClean.auth;
      tab.transport = gDefaultTransport(trClean);
      if(Array.isArray(trMeta) && trMeta.length){
        tab.metadata = trMeta.map(kv => ({ on: true, k: kv[0] || '', v: kv[1] || '' }));
        tab.metadata.push({ on: true, k: '', v: '' });
      }
      if(trAuth) tab.auth = gDefaultAuth(trAuth);
    }
    if(rec.auth) tab.auth = gDefaultAuth(rec.auth);
    gState.activeTabId = tab.id;
    gRenderTabBar(true);
    gRenderReqBar();
    gRenderReqPane(false);
    gRenderRespPane(false);
    gHighlightActiveMethodInTree();
    if(rec.payloadTruncated){
      GRPC_TOAST(`Payload truncated (${GRPC_FMT_BYTES(rec.payloadSize || 0)})`);
    }
  }

  async function gOpenHistoryById(id, openNew){
    const seq = ++gState.histOpenSeq;
    try{
      const r = await gFetchJSON('/api/grpc/history?id=' + encodeURIComponent(id));
      if(seq !== gState.histOpenSeq) return;
      if(r && r.ok && r.item){
        gApplyRecord(r.item, openNew);
      } else {
        GRPC_TOAST((r && r.error) || GRPC_T('grpc.empty_history'));
      }
    }catch(e){
      if(seq !== gState.histOpenSeq) return;
      GRPC_TOAST((e && e.message) || GRPC_T('grpc.empty_history'));
    }
  }

  function gConsumeIntent(){
    let raw = '';
    try{
      raw = localStorage.getItem(GRPC_INTENT_KEY) || '';
      if(raw) localStorage.removeItem(GRPC_INTENT_KEY);
    }catch(_e){ return false; }
    if(!raw) return false;
    let obj = null;
    try{ obj = JSON.parse(raw); }catch(_e){ return false; }
    if(!obj || typeof obj !== 'object') return false;
    gApplyRecord(obj, obj.newTab !== false);
    if(obj.autoSample && activeTab() && activeTab().reqMessage){
      const t = activeTab();
      const sampleSeq = ++t.sampleSeq;
      const expectPath = t.fullPath;
      gFetchJSON('/api/proto/sample', { method: 'POST', body: { message: t.reqMessage } })
        .then(r => {
          if(r && r.ok && t.sampleSeq === sampleSeq && t.fullPath === expectPath){
            t.payload = r.sample;
            if(t.id === gState.activeTabId && t.reqTab === 'body') gRenderReqBody();
          }
        })
        .catch(() => {});
    }
    return true;
  }

  async function gCloseTab(tabId){
    const idx = gState.tabs.findIndex(t => t.id === tabId);
    if(idx < 0) return;
    const tab = gState.tabs[idx];
    if(ACTIVE_STATES.has(tab.snap.status)){
      const ok = (typeof openConfirm === 'function')
        ? await openConfirm({ text: GRPC_T('grpc.confirm_close_active'), okText: GRPC_T('common.close'), okVariant: 'danger' })
        : true;
      if(!ok) return;
      await gFetchJSON('/api/grpc/session/close', { method: 'POST', body: { sessionId: tab.id } }).catch(() => {});
    }
    gCloseStream(tab.id);
    gState.tabs.splice(idx, 1);
    if(!gState.tabs.length) gState.tabs.push(newTabData());
    if(gState.activeTabId === tabId) gState.activeTabId = gState.tabs[Math.max(0, idx - 1)].id;
    gRenderTabBar(true);
    gRenderReqBar();
    gRenderReqPane(false);
    gRenderRespPane(false);
    gHighlightActiveMethodInTree();
  }

  function gDuplicateTab(tabId){
    const src = gState.tabs.find(t => t.id === tabId);
    if(!src) return;
    if(src.id === gState.activeTabId) gSyncPayloadFromDOM(src);
    const copy = newTabData({
      title: src.title,
      target: src.target,
      fullPath: src.fullPath,
      protocol: src.protocol,
      callType: src.callType,
      payloadMode: src.payloadMode,
      payload: src.payload,
      reqMessage: src.reqMessage,
      respMessage: src.respMessage,
      metadata: src.metadata,
      auth: src.auth,
      transport: src.transport,
    });
    gState.tabs.push(copy);
    gState.activeTabId = copy.id;
    gRenderTabBar(true);
    gRenderReqBar();
    gRenderReqPane(false);
    gRenderRespPane(false);
  }

  // ---------------- 自定义分组方法选择器 (.grpc-method-pop + LAYER) ----------------
  function gCloseMethodPicker(){
    const pop = document.getElementById('gMethodPop');
    if(pop && !(pop.classList && pop.classList.contains('qm-leaving'))){
      if(window.QMOTION && typeof QMOTION.leaveAndRemove === 'function'){
        QMOTION.leaveAndRemove(pop, 'menu');
      } else {
        pop.remove();
      }
    }
    if(window.LAYER && typeof LAYER.closeById === 'function'){
      try{ LAYER.closeById('gMethodPop'); }catch(_e){}
    }
  }

  function gOpenMethodPicker(anchorEl, queryText){
    const tab = activeTab();
    const curPath = tab ? tab.fullPath : '';
    const q = String(queryText || '').trim().toLowerCase();
    let pop = document.getElementById('gMethodPop');
    const isNew = !pop;
    if(!pop){
      pop = document.createElement('div');
      pop.className = 'grpc-method-pop';
      pop.id = 'gMethodPop';
      document.body.appendChild(pop);
    }
    const groups = gState.services
      .map(s => ({
        svc: s,
        methods: (s.methods || []).filter(m => !q || m.fullPath.toLowerCase().includes(q) || s.fullName.toLowerCase().includes(q)),
      }))
      .filter(g => g.methods.length > 0);

    pop.innerHTML = groups.length ? groups.map(g => `
      <div class="grpc-mp-svc">
        <span class="grpc-mp-svc-name">${GRPC_ESC(g.svc.fullName)}</span>
        <span class="gp-badge src">${GRPC_ESC(g.svc.source || 'local')}</span>
      </div>
      ${g.methods.map(m => `
        <button class="grpc-mp-row${curPath === m.fullPath ? ' active' : ''}" type="button" data-gmp-path="${GRPC_ESC(m.fullPath)}">
          <span class="gp-badge ${GRPC_ESC(m.callType)}">${GRPC_ESC(CALL_BADGE[m.callType] || 'U')}</span>
          <span class="grpc-mp-name">${GRPC_ESC(m.method)}</span>
        </button>`).join('')}`).join('')
      : `<div class="gp-empty"><span>${GRPC_ESC(GRPC_T('grpc.method_picker_empty'))}</span></div>`;

    if(anchorEl){
      const r = anchorEl.getBoundingClientRect();
      const w = Math.max(300, Math.min(460, r.width));
      pop.style.width = w + 'px';
      const x = Math.min(window.innerWidth - w - 8, Math.max(8, r.left));
      const y = Math.min(window.innerHeight - 160, r.bottom + 4);
      pop.style.left = x + 'px';
      pop.style.top = y + 'px';
    }
    if(isNew && window.LAYER && typeof LAYER.sync === 'function') LAYER.sync();
    pop.querySelectorAll('[data-gmp-path]').forEach(btn => {
      btn.onmousedown = (e) => {
        e.preventDefault();
        const m = gState.methodsByPath[btn.dataset.gmpPath];
        gCloseMethodPicker();
        if(m) gApplyMethod(m, false);
      };
    });
  }

  // ---------------- 右键菜单 (.cmenu + QUI.placeMenu + LAYER) ----------------
  function gCloseCtxMenu(){
    const m = document.getElementById('gpCtxMenu');
    if(m && !(m.classList && m.classList.contains('qm-leaving'))){
      if(window.QMOTION && typeof QMOTION.leaveAndRemove === 'function'){
        QMOTION.leaveAndRemove(m, 'menu');
      } else {
        m.remove();
      }
    }
    if(window.LAYER && typeof LAYER.closeById === 'function'){
      try{ LAYER.closeById('gpCtxMenu'); }catch(_e){}
    }
  }

  function gOpenCtxMenu(x, y, items){
    gCloseCtxMenu();
    const m = document.createElement('div');
    m.className = 'cmenu show';
    m.id = 'gpCtxMenu';
    m.innerHTML = items.map((it, idx) => {
      if(it.sep) return '<div class="sep"></div>';
      const cls = 'cmi' + (it.danger ? ' danger' : '') + (it.disabled ? ' dis' : '');
      return `<button class="${cls}" type="button" data-gp-cmi="${idx}"${it.disabled ? ' disabled' : ''}>${it.icon ? GRPC_ICO(it.icon) : ''}<span>${GRPC_ESC(it.label)}</span></button>`;
    }).join('');
    document.body.appendChild(m);
    if(window.QUI && typeof QUI.placeMenu === 'function') QUI.placeMenu(m, x, y, 8);
    if(window.LAYER && typeof LAYER.sync === 'function') LAYER.sync();
    m.querySelectorAll('[data-gp-cmi]').forEach(btn => {
      btn.onclick = () => {
        const item = items[+btn.dataset.gpCmi];
        gCloseCtxMenu();
        if(item && !item.disabled && typeof item.act === 'function') item.act();
      };
    });
  }

  // ---------------- 预设命名弹窗 (.rpd + QSAVE + LAYER + QMOTION) ----------------
  function gOpenPresetNameDialog(defaultName){
    return new Promise((resolve) => {
      if(typeof gState.closePresetDlg === 'function') gState.closePresetDlg(null);

      const ov = document.createElement('div');
      ov.className = 'overlay show';
      ov.id = 'gPresetOv';
      const dlg = document.createElement('div');
      dlg.className = 'rpd gp-modal-rpd show';
      dlg.id = 'gPresetDlg';
      dlg.innerHTML = `<div class="rpd-head">
          <span>${GRPC_ESC(GRPC_T('grpc.save_preset_title'))}</span>
          <span class="spacer"></span>
          <button class="qicon sm" type="button" id="gpDlgClose" data-tip="${GRPC_ESC(GRPC_T('common.close'))}">${GRPC_ICO('ic_close')}</button>
        </div>
        <div class="rpd-body">
          <div class="rpd-row">
            <label class="rp-lbl" for="gpDlgName">${GRPC_ESC(GRPC_T('grpc.preset_name_lbl'))}</label>
            <input class="finput rpd-in" id="gpDlgName" type="text" value="${GRPC_ESC(defaultName || '')}">
          </div>
        </div>
        <div class="rpd-foot">
          <span class="spacer"></span>
          <button class="btn sm" type="button" id="gpDlgCancel">${GRPC_ESC(GRPC_T('common.cancel'))}</button>
          <button class="btn sm primary" type="button" id="gpDlgOk">${GRPC_ESC(GRPC_T('common.save'))}</button>
        </div>`;
      document.body.appendChild(ov);
      document.body.appendChild(dlg);

      let settled = false;
      const finish = (val) => {
        if(settled) return;
        settled = true;
        gState.closePresetDlg = null;
        if(window.QSAVE && typeof QSAVE.unregister === 'function'){
          try{ QSAVE.unregister('gPresetDlg'); }catch(_e){}
        }
        if(window.QMOTION && typeof QMOTION.leaveAndRemove === 'function'){
          QMOTION.leaveAndRemove(ov, 'dlg');
          QMOTION.leaveAndRemove(dlg, 'dlg');
        } else {
          ov.remove();
          dlg.remove();
        }
        if(window.LAYER && typeof LAYER.closeById === 'function'){
          try{ LAYER.closeById('gPresetDlg'); }catch(_e){}
        }
        resolve(val);
      };
      gState.closePresetDlg = finish;
      const submit = () => {
        const inp = dlg.querySelector('#gpDlgName');
        const v = inp ? String(inp.value || '').trim() : '';
        finish(v || defaultName || '');
      };
      const cancel = () => finish(null);

      if(window.LAYER && typeof LAYER.sync === 'function'){
        try{ LAYER.sync(); }catch(_e){}
      }
      if(window.QSAVE && typeof QSAVE.register === 'function'){
        try{ QSAVE.register('gPresetDlg', () => !!document.getElementById('gPresetDlg'), submit); }catch(_e){}
      }
      ov.onclick = cancel;
      dlg.querySelector('#gpDlgClose').onclick = cancel;
      dlg.querySelector('#gpDlgCancel').onclick = cancel;
      dlg.querySelector('#gpDlgOk').onclick = submit;
      const inp = dlg.querySelector('#gpDlgName');
      if(inp){
        inp.addEventListener('keydown', (e) => {
          if(e.key === 'Enter'){ e.preventDefault(); submit(); }
        });
        setTimeout(() => { try{ inp.focus(); inp.select(); }catch(_e){} }, 0);
      }
    });
  }

  // ---------------- 一次性骨架渲染 ----------------
  function gApplyLayoutAttrs(){
    const shell = document.getElementById('gShell');
    const side = document.getElementById('gSideHost');
    const panes = document.getElementById('gPanes');
    const paneSplit = document.getElementById('gPaneSplit');
    const paneLeft = document.getElementById('gPaneLeft');
    if(shell) shell.classList.toggle('side-collapsed', gState.sideCollapsed);
    if(side){
      side.classList.toggle('collapsed', gState.sideCollapsed);
      side.style.width = gState.sideW + 'px';
    }
    if(panes) panes.setAttribute('data-layout', gState.layout);
    if(paneSplit){
      paneSplit.className = gState.layout === 'horizontal' ? 'gp-split-h' : 'gp-split-v';
    }
    if(paneLeft){
      paneLeft.style.flex = '0 0 ' + (gState.splitRatio * 100).toFixed(2) + '%';
    }
  }

  function gRenderShell(){
    const root = document.getElementById('grpcPage');
    if(!root) return;
    if(!gState.tabs.length){
      const t = newTabData();
      gState.tabs.push(t);
      gState.activeTabId = t.id;
    }
    root.innerHTML = `<div class="grpc-shell" id="gShell">
      <aside class="grpc-side" id="gSideHost">
        <div class="grpc-side-tabs" id="gSideTabs">
          <button class="grpc-side-tab" type="button" data-gs-tab="tree">${GRPC_ESC(GRPC_T('grpc.tab_tree'))}</button>
          <button class="grpc-side-tab" type="button" data-gs-tab="history">${GRPC_ESC(GRPC_T('grpc.tab_history'))}</button>
        </div>
        <div class="grpc-side-bar">
          <div class="csearch">
            ${GRPC_ICO('ui_search')}
            <input id="gSideFilter" placeholder="${GRPC_ESC(GRPC_T('grpc.search_ph'))}" value="${GRPC_ESC(gState.sideFilter)}">
            <button class="qicon sm" type="button" id="gSideFilterClr" data-tip="${GRPC_ESC(GRPC_T('common.clear_search'))}" hidden>${GRPC_ICO('ic_close')}</button>
          </div>
          <div class="grpc-side-actions">
            <button class="btn sm" type="button" id="gQuickReflBtn">${GRPC_ICO('ui_refresh')}<span>${GRPC_ESC(GRPC_T('grpc.fetch_refl'))}</span></button>
            <button class="btn sm" type="button" id="gOpenProtoBtn">${GRPC_ICO('ic_file_protobuf')}<span>${GRPC_ESC(GRPC_T('grpc.manage_schema'))}</span></button>
          </div>
        </div>
        <div class="grpc-subbar" id="gHistSubbar" hidden>
          <div class="qseg" id="gHistSeg">
            <button class="qseg-btn" type="button" data-gh-sub="history">${GRPC_ESC(GRPC_T('grpc.sub_history'))}</button>
            <button class="qseg-btn" type="button" data-gh-sub="presets">${GRPC_ESC(GRPC_T('grpc.sub_presets'))}</button>
          </div>
          <span class="gp-spacer"></span>
          <button class="qicon sm" type="button" id="gClearHistBtn" data-tip="${GRPC_ESC(GRPC_T('grpc.clear_history'))}" hidden>${GRPC_ICO('ic_action_clean')}</button>
        </div>
        <div class="grpc-side-list" id="gSideList"></div>
      </aside>
      <div class="gp-split-v grpc-side-split" id="gSideSplit"></div>
      <main class="grpc-main" id="gMainHost">
        <div class="grpc-tabbar-wrap">
          <div class="listtabs grpc-tabbar" id="gTabBar"></div>
          <div class="grpc-tab-tools">
            <button class="qicon sm" type="button" id="gAddTabBtn" data-tip="${GRPC_ESC(GRPC_T('grpc.new_tab'))}">${GRPC_ICO('ic_action_add')}</button>
            <button class="qicon sm" type="button" id="gToggleSideBtn" data-tip="${GRPC_ESC(GRPC_T('grpc.toggle_sidebar'))}">${GRPC_ICO('ic_state_list_table')}</button>
            <button class="qicon sm" type="button" id="gToggleLayoutBtn" data-tip="${GRPC_ESC(GRPC_T('grpc.toggle_layout'))}">${GRPC_ICO('ic_bar_state_layout')}</button>
          </div>
        </div>
        <div class="grpc-reqbar" id="gReqBar"></div>
        <div class="grpc-subreqbar" id="gSubReqBar"></div>
        <div class="grpc-panes" id="gPanes" data-layout="${gState.layout}">
          <section class="grpc-pane grpc-pane-left" id="gPaneLeft"></section>
          <div class="gp-split-v" id="gPaneSplit"></div>
          <section class="grpc-pane grpc-pane-right" id="gRespHost"></section>
        </div>
      </main>
    </div>`;

    gBindShellEvents();
    gApplyLayoutAttrs();
    gUpdateSideTabsUI(false);
    gRenderSideList();
    gRenderTabBar(false);
    gRenderReqBar();
    gRenderReqPane(false);
    gRenderRespPane(false);
  }

  function gBindShellEvents(){
    const sideTabs = document.getElementById('gSideTabs');
    if(sideTabs){
      sideTabs.querySelectorAll('[data-gs-tab]').forEach(btn => {
        btn.onclick = () => {
          if(gState.sideTab === btn.dataset.gsTab) return;
          gState.sideTab = btn.dataset.gsTab;
          gUpdateSideTabsUI(true);
          gRenderSideList();
          if(gState.sideTab === 'history' && gState.histSub === 'history'){
            gRefreshHistorySoon(0);
          }
        };
      });
    }
    const flt = document.getElementById('gSideFilter');
    const fltClr = document.getElementById('gSideFilterClr');
    if(flt){
      flt.oninput = () => {
        gState.sideFilter = flt.value;
        if(fltClr) fltClr.hidden = !flt.value;
        gRenderSideList();
      };
    }
    if(fltClr){
      fltClr.onclick = () => {
        gState.sideFilter = '';
        if(flt){ flt.value = ''; flt.focus(); }
        fltClr.hidden = true;
        gRenderSideList();
      };
    }
    const histSeg = document.getElementById('gHistSeg');
    if(histSeg){
      histSeg.querySelectorAll('[data-gh-sub]').forEach(btn => {
        btn.onclick = () => {
          if(gState.histSub === btn.dataset.ghSub) return;
          gState.histSub = btn.dataset.ghSub;
          gUpdateSideTabsUI(true);
          gRenderSideList();
        };
      });
    }
    const clrHist = document.getElementById('gClearHistBtn');
    if(clrHist){
      clrHist.onclick = async () => {
        const ok = (typeof openConfirm === 'function')
          ? await openConfirm({ text: GRPC_T('grpc.confirm_clear_history'), okText: GRPC_T('grpc.clear_history'), okVariant: 'danger' })
          : true;
        if(!ok) return;
        try{
          const r = await gFetchJSON('/api/grpc/history?id=*', { method: 'DELETE' });
          gState.history = (r && Array.isArray(r.items)) ? r.items : [];
          gUpdateSideTabsUI(false);
          gRenderSideList();
        }catch(e){
          GRPC_TOAST((e && e.message) || GRPC_T('grpc.empty_history'));
        }
      };
    }
    const qRefl = document.getElementById('gQuickReflBtn');
    if(qRefl){
      qRefl.onclick = async () => {
        const tab = activeTab();
        const target = tab ? tab.target.trim() : '';
        if(!target){ GRPC_TOAST(GRPC_T('grpc.need_target')); return; }
        qRefl.disabled = true;
        try{
          const req = gBuildStartReq(tab);
          const proto = (tab && tab.protocol === 'grpc-h2c') ? 'grpc-h2c' : 'grpc';
          const res = await gFetchJSON('/api/proto/reflection/fetch', {
            method: 'POST',
            body: { transport: Object.assign({}, req.transport, { target, protocol: proto }) },
          }).catch(e => ({ ok: false, error: (e && e.message) || GRPC_T('grpc.err_refl_failed') }));
          if(!res || !res.ok){ GRPC_TOAST((res && res.error) || GRPC_T('grpc.err_refl_failed')); return; }
          GRPC_TOAST(GRPC_T('grpc.refl_ok', { target: res.item.target, n: (res.item.services || []).length }));
          await gLoadCatalog();
          gRenderSideList();
        } finally {
          qRefl.disabled = false;
        }
      };
    }
    const openPb = document.getElementById('gOpenProtoBtn');
    if(openPb){
      openPb.onclick = () => {
        if(typeof openToolWindow === 'function') openToolWindow('protobuf');
        else window.open('/protobuf', '_blank');
      };
    }
    const addTab = document.getElementById('gAddTabBtn');
    if(addTab){
      addTab.onclick = () => {
        const cur = activeTab();
        if(cur) gSyncPayloadFromDOM(cur);
        const nt = newTabData();
        gState.tabs.push(nt);
        gState.activeTabId = nt.id;
        gRenderTabBar(true);
        gRenderReqBar();
        gRenderReqPane(false);
        gRenderRespPane(false);
      };
    }
    const toggleSide = document.getElementById('gToggleSideBtn');
    if(toggleSide){
      toggleSide.onclick = () => {
        gState.sideCollapsed = !gState.sideCollapsed;
        lsSet(LS_SIDE_COLLAPSED, gState.sideCollapsed ? '1' : '0');
        gApplyLayoutAttrs();
      };
    }
    const toggleLayout = document.getElementById('gToggleLayoutBtn');
    if(toggleLayout){
      toggleLayout.onclick = () => {
        gState.layout = gState.layout === 'horizontal' ? 'vertical' : 'horizontal';
        lsSet(LS_LAYOUT, gState.layout);
        gApplyLayoutAttrs();
      };
    }

    gBindSideSplit();
    gBindPaneSplit();
  }

  function gBindSideSplit(){
    const bar = document.getElementById('gSideSplit');
    const side = document.getElementById('gSideHost');
    if(!bar || !side) return;
    bar.onmousedown = (e) => {
      e.preventDefault();
      const startX = e.clientX;
      const startW = side.getBoundingClientRect().width;
      bar.classList.add('drag');
      document.body.classList.add('col-resizing');
      const onMove = (ev) => {
        const w = clamp(startW + (ev.clientX - startX), 200, 440);
        gState.sideW = Math.round(w);
        side.style.width = gState.sideW + 'px';
      };
      const onUp = () => {
        bar.classList.remove('drag');
        document.body.classList.remove('col-resizing');
        lsSet(LS_SIDE_W, gState.sideW);
        document.removeEventListener('mousemove', onMove);
        document.removeEventListener('mouseup', onUp);
      };
      document.addEventListener('mousemove', onMove);
      document.addEventListener('mouseup', onUp);
    };
  }

  function gBindPaneSplit(){
    const bar = document.getElementById('gPaneSplit');
    const panes = document.getElementById('gPanes');
    const left = document.getElementById('gPaneLeft');
    if(!bar || !panes || !left) return;
    bar.onmousedown = (e) => {
      e.preventDefault();
      const horiz = gState.layout === 'horizontal';
      const rect = panes.getBoundingClientRect();
      const total = horiz ? rect.height : rect.width;
      const startPos = horiz ? e.clientY : e.clientX;
      const leftRect = left.getBoundingClientRect();
      const startSz = horiz ? leftRect.height : leftRect.width;
      bar.classList.add('drag');
      document.body.classList.add(horiz ? 'row-resizing' : 'col-resizing');
      const onMove = (ev) => {
        const pos = horiz ? ev.clientY : ev.clientX;
        const ratio = clamp((startSz + (pos - startPos)) / Math.max(1, total), 0.22, 0.78);
        gState.splitRatio = ratio;
        left.style.flex = '0 0 ' + (ratio * 100).toFixed(2) + '%';
      };
      const onUp = () => {
        bar.classList.remove('drag');
        document.body.classList.remove('col-resizing', 'row-resizing');
        lsSet(LS_SPLIT_RATIO, gState.splitRatio.toFixed(4));
        document.removeEventListener('mousemove', onMove);
        document.removeEventListener('mouseup', onUp);
      };
      document.addEventListener('mousemove', onMove);
      document.addEventListener('mouseup', onUp);
    };
  }

  // ---------------- 侧栏刷新 ----------------
  function gUpdateSideTabsUI(animate){
    const sideTabs = document.getElementById('gSideTabs');
    if(sideTabs){
      sideTabs.querySelectorAll('[data-gs-tab]').forEach(btn => {
        btn.classList.toggle('active', btn.dataset.gsTab === gState.sideTab);
      });
      gSyncTabInd(sideTabs, {
        variant: 'bar',
        activeSel: '.grpc-side-tab.active',
        keyAttr: 'data-gs-tab',
        insetX: 12,
        barH: 2,
        animate: !!animate,
      });
    }
    const subbar = document.getElementById('gHistSubbar');
    if(subbar) subbar.hidden = gState.sideTab !== 'history';
    const histSeg = document.getElementById('gHistSeg');
    if(histSeg){
      histSeg.querySelectorAll('[data-gh-sub]').forEach(btn => {
        btn.classList.toggle('on', btn.dataset.ghSub === gState.histSub);
      });
      if(gState.sideTab === 'history'){
        gSyncTabInd(histSeg, {
          variant: 'seg',
          activeSel: '.qseg-btn.on',
          keyAttr: 'data-gh-sub',
          animate: !!animate,
        });
      }
    }
    const clrHist = document.getElementById('gClearHistBtn');
    if(clrHist) clrHist.hidden = !(gState.sideTab === 'history' && gState.histSub === 'history' && gState.history.length);
  }

  function gHighlightActiveMethodInTree(){
    const tab = activeTab();
    const curPath = tab ? tab.fullPath : '';
    document.querySelectorAll('#gSideList .grpc-meth-row').forEach(row => {
      row.classList.toggle('active', !!curPath && row.dataset.gmPath === curPath);
    });
  }

  function gRenderSideList(){
    const listEl = document.getElementById('gSideList');
    if(!listEl) return;
    const clrHist = document.getElementById('gClearHistBtn');
    if(clrHist) clrHist.hidden = !(gState.sideTab === 'history' && gState.histSub === 'history' && gState.history.length);
    const q = gState.sideFilter.trim().toLowerCase();
    const curTab = activeTab();
    const curPath = curTab ? curTab.fullPath : '';

    if(gState.sideTab === 'tree'){
      const svcs = gState.services.filter(s =>
        !q || s.fullName.toLowerCase().includes(q) || (s.methods || []).some(m => m.fullPath.toLowerCase().includes(q)));
      listEl.innerHTML = svcs.length ? svcs.map(s => {
        const collapsed = !q && gState.collapsedSvcs.has(s.fullName);
        const methods = (s.methods || []).filter(m => !q || m.fullPath.toLowerCase().includes(q));
        return `<div class="grpc-svc-group" data-gsvc="${GRPC_ESC(s.fullName)}">
          <div class="grpc-svc-head" data-gsvc-toggle="${GRPC_ESC(s.fullName)}">
            <span class="gp-caret${collapsed ? ' closed' : ''}">${GRPC_ICO('ui_chevron_down')}</span>
            <span class="grpc-svc-name">${GRPC_ESC(s.fullName)}</span>
            <span class="gp-badge src">${GRPC_ESC(s.source || 'local')}</span>
          </div>
          <div class="grpc-svc-body"${collapsed ? ' hidden' : ''}>
            ${methods.map(m => `
              <div class="grpc-meth-row${curPath === m.fullPath ? ' active' : ''}" data-gm-path="${GRPC_ESC(m.fullPath)}">
                <span class="gp-badge ${GRPC_ESC(m.callType)}">${GRPC_ESC(CALL_BADGE[m.callType] || 'U')}</span>
                <span class="grpc-meth-name">${GRPC_ESC(m.method)}</span>
                <button class="qicon sm grpc-meth-add" type="button" data-gm-new="${GRPC_ESC(m.fullPath)}" data-tip="${GRPC_ESC(GRPC_T('grpc.new_tab'))}">${GRPC_ICO('ic_action_add')}</button>
              </div>`).join('')}
          </div>
        </div>`;
      }).join('') : `<div class="gp-empty"><span class="gp-empty-ico">${GRPC_ICO('ic_page_empty')}</span><span>${GRPC_ESC(GRPC_T('grpc.empty_services'))}</span></div>`;
    } else if(gState.histSub === 'history'){
      const items = gState.history.filter(h => !q || (h.fullPath + ' ' + h.target).toLowerCase().includes(q));
      listEl.innerHTML = items.length ? items.map(h => {
        const hasGS = h.grpcStatus !== undefined && h.grpcStatus !== null && String(h.grpcStatus) !== '';
        const badgeText = hasGS ? String(h.grpcStatus) : (h.status || '');
        const badgeCls = h.status === 'completed' || (hasGS && String(h.grpcStatus) === '0') ? 'ok' : (h.status === 'error' ? 'err' : '');
        return `<div class="grpc-hist-item" data-gh-id="${GRPC_ESC(h.id)}">
          <div class="grpc-hist-top">
            <span class="gp-badge ${badgeCls}">${GRPC_ESC(badgeText)}</span>
            <span class="grpc-hist-path mono">${GRPC_ESC(h.fullPath)}</span>
            <button class="qicon sm grpc-row-del" type="button" data-gh-del="${GRPC_ESC(h.id)}" data-tip="${GRPC_ESC(GRPC_T('common.delete'))}">${GRPC_ICO('ic_close')}</button>
          </div>
          <div class="grpc-hist-sub"><span class="target">${GRPC_ESC(h.target)}</span><span class="gp-num">${GRPC_ESC(GRPC_FMT_DUR(h.elapsedMs || 0))}</span></div>
        </div>`;
      }).join('') : `<div class="gp-empty"><span class="gp-empty-ico">${GRPC_ICO('ic_history')}</span><span>${GRPC_ESC(GRPC_T('grpc.empty_history'))}</span></div>`;
    } else {
      const items = gState.presets.filter(p => !q || (p.name + ' ' + p.fullPath + ' ' + p.target).toLowerCase().includes(q));
      listEl.innerHTML = items.length ? items.map(p => `
        <div class="grpc-hist-item" data-gp-id="${GRPC_ESC(p.id)}">
          <div class="grpc-hist-top">
            <span class="gp-badge ${GRPC_ESC(p.callType)}">${GRPC_ESC(CALL_BADGE[p.callType] || 'U')}</span>
            <span class="grpc-hist-path">${GRPC_ESC(p.name)}</span>
            <button class="qicon sm grpc-row-del" type="button" data-gp-del="${GRPC_ESC(p.id)}" data-tip="${GRPC_ESC(GRPC_T('common.delete'))}">${GRPC_ICO('ic_close')}</button>
          </div>
          <div class="grpc-hist-sub"><span class="target mono">${GRPC_ESC(p.fullPath)}</span><span>${GRPC_ESC(p.target)}</span></div>
        </div>`).join('') : `<div class="gp-empty"><span class="gp-empty-ico">${GRPC_ICO('ic_tab_favorite')}</span><span>${GRPC_ESC(GRPC_T('grpc.empty_presets'))}</span></div>`;
    }

    listEl.querySelectorAll('[data-gsvc-toggle]').forEach(head => {
      head.onclick = () => {
        const nm = head.dataset.gsvcToggle;
        const body = head.nextElementSibling;
        const caret = head.querySelector('.gp-caret');
        const willCollapse = !gState.collapsedSvcs.has(nm);
        if(willCollapse) gState.collapsedSvcs.add(nm);
        else gState.collapsedSvcs.delete(nm);
        if(caret) caret.classList.toggle('closed', willCollapse);
        if(body){
          if(window.QMOTION && typeof QMOTION.animateHeight === 'function'){
            QMOTION.animateHeight(body, !willCollapse, { useHidden: true });
          } else {
            body.hidden = willCollapse;
          }
        }
      };
    });
    listEl.querySelectorAll('[data-gm-path]').forEach(row => {
      row.onclick = (e) => {
        const p = row.dataset.gmPath;
        const m = gState.methodsByPath[p];
        if(!m) return;
        gApplyMethod(m, !!e.target.closest('[data-gm-new]'));
      };
      row.oncontextmenu = (e) => {
        e.preventDefault();
        const p = row.dataset.gmPath;
        const m = gState.methodsByPath[p];
        if(!m) return;
        gOpenCtxMenu(e.clientX, e.clientY, [
          { label: GRPC_T('grpc.ctx_open_cur'), icon: 'ic_action_send', act: () => gApplyMethod(m, false) },
          { label: GRPC_T('grpc.ctx_open_new'), icon: 'ic_action_add', act: () => gApplyMethod(m, true) },
          { sep: true },
          { label: GRPC_T('grpc.ctx_copy_path'), icon: 'ic_action_copy', act: () => gCopy(m.fullPath, m.method) },
        ]);
      };
    });
    listEl.querySelectorAll('[data-gh-id]').forEach(row => {
      row.onclick = (e) => {
        if(e.target.closest('[data-gh-del]')) return;
        gOpenHistoryById(row.dataset.ghId, false);
      };
    });
    listEl.querySelectorAll('[data-gh-del]').forEach(btn => {
      btn.onclick = async (e) => {
        e.stopPropagation();
        try{
          const r = await gFetchJSON('/api/grpc/history?id=' + encodeURIComponent(btn.dataset.ghDel), { method: 'DELETE' });
          if(r && Array.isArray(r.items)) gState.history = r.items;
          gUpdateSideTabsUI(false);
          gRenderSideList();
        }catch(err){
          GRPC_TOAST((err && err.message) || GRPC_T('grpc.empty_history'));
        }
      };
    });
    listEl.querySelectorAll('[data-gp-id]').forEach(row => {
      row.onclick = (e) => {
        if(e.target.closest('[data-gp-del]')) return;
        const item = gState.presets.find(p => p.id === row.dataset.gpId);
        if(item) gApplyRecord(item, false);
      };
    });
    listEl.querySelectorAll('[data-gp-del]').forEach(btn => {
      btn.onclick = async (e) => {
        e.stopPropagation();
        try{
          const r = await gFetchJSON('/api/grpc/presets?id=' + encodeURIComponent(btn.dataset.gpDel), { method: 'DELETE' });
          if(r && Array.isArray(r.items)) gState.presets = r.items;
          gRenderSideList();
        }catch(err){
          GRPC_TOAST((err && err.message) || GRPC_T('grpc.empty_presets'));
        }
      };
    });
  }

  // ---------------- 标签栏刷新 ----------------
  function gRenderTabBar(animate){
    const bar = document.getElementById('gTabBar');
    if(!bar) return;
    const active = activeTab();
    bar.innerHTML = gState.tabs.map(t => `
      <div class="ltab${active && t.id === active.id ? ' active' : ''}" data-gt-sel="${GRPC_ESC(t.id)}">
        ${ACTIVE_STATES.has(t.snap.status) ? '<span class="grpc-tab-dot"></span>' : ''}
        <span class="gp-badge ${GRPC_ESC(t.callType)}">${GRPC_ESC(CALL_BADGE[t.callType] || 'U')}</span>
        <span class="grpc-tab-title">${GRPC_ESC(t.title)}</span>
        <button class="qicon sm grpc-tab-x" type="button" data-gt-close="${GRPC_ESC(t.id)}" data-tip="${GRPC_ESC(GRPC_T('grpc.ctx_close_tab'))}">${GRPC_ICO('ic_close')}</button>
      </div>`).join('');

    bar.querySelectorAll('[data-gt-sel]').forEach(d => {
      d.onclick = (e) => {
        if(e.target.closest('[data-gt-close]')) return;
        const cur = activeTab();
        if(cur && cur.id === d.dataset.gtSel) return;
        if(cur) gSyncPayloadFromDOM(cur);
        gState.activeTabId = d.dataset.gtSel;
        gRenderTabBar(true);
        gRenderReqBar();
        gRenderReqPane(false);
        gRenderRespPane(false);
        gHighlightActiveMethodInTree();
      };
      d.oncontextmenu = (e) => {
        e.preventDefault();
        const tid = d.dataset.gtSel;
        gOpenCtxMenu(e.clientX, e.clientY, [
          { label: GRPC_T('grpc.ctx_dup_tab'), icon: 'ic_action_copy', act: () => gDuplicateTab(tid) },
          { sep: true },
          { label: GRPC_T('grpc.ctx_close_tab'), act: () => gCloseTab(tid) },
          {
            label: GRPC_T('grpc.ctx_close_others'),
            disabled: gState.tabs.length <= 1,
            act: async () => {
              const others = gState.tabs.filter(t => t.id !== tid).map(t => t.id);
              for(const id of others) await gCloseTab(id);
            },
          },
          {
            label: GRPC_T('grpc.ctx_close_all'),
            danger: true,
            act: async () => {
              const ids = gState.tabs.map(t => t.id);
              for(const id of ids) await gCloseTab(id);
            },
          },
        ]);
      };
    });
    bar.querySelectorAll('[data-gt-close]').forEach(b => {
      b.onclick = (e) => { e.stopPropagation(); gCloseTab(b.dataset.gtClose); };
    });
    gSyncTabInd(bar, {
      variant: 'list',
      activeSel: '.ltab.active',
      keyAttr: 'data-gt-sel',
      animate: !!animate,
    });
  }

  function gSyncTabDot(tab){
    const selId = (window.CSS && CSS.escape) ? CSS.escape(tab.id) : tab.id;
    const tabEl = document.querySelector(`.ltab[data-gt-sel="${selId}"]`);
    if(!tabEl) return;
    const active = ACTIVE_STATES.has(tab.snap.status);
    let dot = tabEl.querySelector('.grpc-tab-dot');
    if(active && !dot){
      dot = document.createElement('span');
      dot.className = 'grpc-tab-dot';
      tabEl.insertBefore(dot, tabEl.firstChild);
    } else if(!active && dot){
      dot.remove();
    }
  }

  function gSyncTabTitle(tab){
    const selId = (window.CSS && CSS.escape) ? CSS.escape(tab.id) : tab.id;
    const el = document.querySelector(`.ltab[data-gt-sel="${selId}"] .grpc-tab-title`);
    if(el) el.textContent = tab.title;
  }

  // ---------------- 双行紧凑请求栏刷新 ----------------
  function gActionBtnsHTML(tab){
    const isRunning = ACTIVE_STATES.has(tab.snap.status);
    const isStreamClient = tab.callType === 'client_stream' || tab.callType === 'bidi_stream';
    if(!isRunning){
      return `<button class="btn primary" type="button" id="gStartBtn">${GRPC_ICO('ic_action_send')}<span>${GRPC_ESC(tab.callType === 'unary' ? GRPC_T('grpc.btn_send') : GRPC_T('grpc.btn_start_stream'))}</span></button>`;
    }
    if(isStreamClient){
      return `<button class="btn primary" type="button" id="gSendMsgBtn"${tab.snap.status === 'half_closed' ? ' disabled' : ''}>${GRPC_ICO('ic_action_send')}<span>${GRPC_ESC(GRPC_T('grpc.btn_send_msg'))}</span></button>
        <button class="btn" type="button" id="gHalfCloseBtn"${tab.snap.status === 'half_closed' ? ' disabled' : ''}>${GRPC_ESC(GRPC_T('grpc.btn_half_close'))}</button>
        <button class="btn danger" type="button" id="gCancelBtn">${GRPC_ESC(GRPC_T('grpc.btn_cancel'))}</button>`;
    }
    return `<button class="btn danger" type="button" id="gCancelBtn">${GRPC_ESC(GRPC_T('grpc.btn_cancel'))}</button>`;
  }

  function gBindActionBtns(container, tab){
    if(!container || !tab) return;
    const startBtn = container.querySelector('#gStartBtn');
    if(startBtn) startBtn.onclick = () => gStartCall(tab);
    const sendMsgBtn = container.querySelector('#gSendMsgBtn');
    if(sendMsgBtn) sendMsgBtn.onclick = () => gSendStreamMsg(tab);
    const hcBtn = container.querySelector('#gHalfCloseBtn');
    if(hcBtn) hcBtn.onclick = () => gHalfClose(tab);
    const cxlBtn = container.querySelector('#gCancelBtn');
    if(cxlBtn) cxlBtn.onclick = () => gCancel(tab);
  }

  function gSyncSubReqBar(){
    const sub = document.getElementById('gSubReqBar');
    const tab = activeTab();
    if(!sub || !tab) return;
    const isWeb = tab.protocol === 'grpc-web' || tab.protocol === 'grpc-web-text';
    const envList = (gState.envs.environments || []).filter(e => e && e.id !== GLOBAL_ENV_ID);
    const activeEnv = gState.envs.activatedId && gState.envs.activatedId !== GLOBAL_ENV_ID ? gState.envs.activatedId : '';
    const proxyOn = !!tab.transport.useLocalProxy;
    sub.innerHTML = `
      <button class="btn sm${proxyOn ? ' on' : ''}" type="button" id="gQuickProxyBtn" data-tip="${GRPC_ESC(GRPC_T(proxyOn ? 'grpc.proxy_on_tip' : 'grpc.proxy_off_tip'))}">${GRPC_ICO('ic_tab_capture')}<span>${GRPC_ESC(GRPC_T('grpc.opt_proxy'))}</span></button>
      <label class="grpc-web-tls" id="gWebTlsWrap"${isWeb ? '' : ' hidden'}>
        <input type="checkbox" id="gWebTlsChk"${tab.transport.useTlsForWeb ? ' checked' : ''}>
        <span>${GRPC_ESC(GRPC_T('grpc.web_tls'))}</span>
      </label>
      <select data-qsel data-qsel-sm id="gEnvSel" class="grpc-env-sel" data-tip="${GRPC_ESC(GRPC_T('grpc.env_tip'))}">
        <option value="">${GRPC_ESC(GRPC_T('grpc.env_none'))}</option>
        ${envList.map(ev => `<option value="${GRPC_ESC(ev.id)}"${ev.id === activeEnv ? ' selected' : ''}>${GRPC_ESC(ev.name || ev.id)}</option>`).join('')}
      </select>
      <span class="gp-spacer"></span>
      <button class="btn sm" type="button" id="gCopyGrpcurlBtn">${GRPC_ICO('ic_action_copy')}<span>${GRPC_ESC(GRPC_T('grpc.copy_grpcurl'))}</span></button>
      <button class="btn sm" type="button" id="gSavePresetBtn" data-tip="${GRPC_ESC(GRPC_T('grpc.btn_save_preset'))}">${GRPC_ICO('ui_star_fill')}<span>${GRPC_ESC(GRPC_T('grpc.btn_save_preset'))}</span></button>`;

    if(typeof qsEnhance === 'function') qsEnhance(sub);
    const envBtn = sub.querySelector('.grpc-env-sel.qsel-btn');
    if(envBtn) envBtn.setAttribute('data-tip', GRPC_T('grpc.env_tip'));

    const pBtn = sub.querySelector('#gQuickProxyBtn');
    if(pBtn){
      pBtn.onclick = () => {
        tab.transport.useLocalProxy = !tab.transport.useLocalProxy;
        gSyncSubReqBar();
        gUpdateReqTabIndicators(false);
        if(tab.reqTab === 'conn') gRenderReqBody();
      };
    }
    const tlsChk = sub.querySelector('#gWebTlsChk');
    if(tlsChk){
      tlsChk.onchange = () => {
        tab.transport.useTlsForWeb = tlsChk.checked;
        gUpdateReqTabIndicators(false);
      };
    }
    const envSel = sub.querySelector('#gEnvSel');
    if(envSel){
      envSel.onchange = async () => {
        const nextId = envSel.value || '';
        const r = await gFetchJSON('/api/rest/environments/activate', {
          method: 'POST',
          body: { id: nextId },
        }).catch(() => null);
        if(r && r.ok && r.data){
          gState.envs = r.data;
        } else {
          gState.envs.activatedId = nextId;
        }
      };
    }
    const curlBtn = sub.querySelector('#gCopyGrpcurlBtn');
    if(curlBtn){
      curlBtn.onclick = () => {
        const cmd = gBuildGrpcurlCmd(tab);
        if(window.QCore && typeof QCore.copyText === 'function'){
          QCore.copyText(cmd, { okMsg: GRPC_T('grpc.grpcurl_copied'), emptyMsg: GRPC_T('common.nothing_to_copy') });
        }
      };
    }
    const savePreset = sub.querySelector('#gSavePresetBtn');
    if(savePreset){
      savePreset.onclick = async () => {
        const d = await gOpenPresetNameDialog(tab.title || tab.fullPath);
        if(d === null) return;
        const name = d.trim() || tab.title || tab.fullPath;
        const req = gBuildStartReq(tab);
        const r = await gFetchJSON('/api/grpc/presets', {
          method: 'POST',
          body: {
            name,
            target: req.transport.target,
            fullPath: req.fullPath,
            callType: req.callType,
            protocol: req.transport.protocol,
            payloadMode: req.payloadMode,
            payload: req.payload,
            reqMessage: req.reqMessage,
            respMessage: req.respMessage,
            transport: req.transport,
          },
        }).catch(err => { GRPC_TOAST((err && err.message) || ''); return null; });
        if(!r) return;
        GRPC_TOAST(GRPC_T('grpc.preset_saved'));
        if(Array.isArray(r.items)) gState.presets = r.items;
        gRenderSideList();
      };
    }
  }

  function gRenderReqBar(){
    const bar = document.getElementById('gReqBar');
    const tab = activeTab();
    if(!bar || !tab) return;
    bar.innerHTML = `
      <select data-qsel id="gProtoSel" class="grpc-proto-sel">
        <option value="grpc"${tab.protocol === 'grpc' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.proto_tls'))}</option>
        <option value="grpc-h2c"${tab.protocol === 'grpc-h2c' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.proto_h2c'))}</option>
        <option value="grpc-web"${tab.protocol === 'grpc-web' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.proto_web'))}</option>
        <option value="grpc-web-text"${tab.protocol === 'grpc-web-text' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.proto_web_text'))}</option>
      </select>
      <div class="grpc-addr-box" id="gAddrBox">
        <input class="grpc-addr-in grpc-target" id="gTargetIn" placeholder="${GRPC_ESC(GRPC_T('grpc.target_ph'))}" value="${GRPC_ESC(tab.target)}">
        <span class="grpc-addr-sep"></span>
        <input class="grpc-addr-in grpc-method" id="gMethodIn" placeholder="${GRPC_ESC(GRPC_T('grpc.method_ph'))}" value="${GRPC_ESC(tab.fullPath)}" autocomplete="off">
        <button class="qicon sm grpc-method-pick" type="button" id="gMethodPickBtn" data-tip="${GRPC_ESC(GRPC_T('grpc.method_picker_tip'))}">${GRPC_ICO('ui_chevron_down')}</button>
      </div>
      <select data-qsel id="gCallTypeSel" class="grpc-mode-sel">
        <option value="unary"${tab.callType === 'unary' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.mode_unary'))}</option>
        <option value="server_stream"${tab.callType === 'server_stream' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.mode_server'))}</option>
        <option value="client_stream"${tab.callType === 'client_stream' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.mode_client'))}</option>
        <option value="bidi_stream"${tab.callType === 'bidi_stream' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.mode_bidi'))}</option>
      </select>
      <div class="grpc-req-acts">
        <span id="gActionBtns">${gActionBtnsHTML(tab)}</span>
      </div>`;

    if(typeof qsEnhance === 'function') qsEnhance(bar);

    const protoSel = bar.querySelector('#gProtoSel');
    if(protoSel) protoSel.onchange = () => {
      tab.protocol = protoSel.value;
      gSyncSubReqBar();
    };
    const targetIn = bar.querySelector('#gTargetIn');
    if(targetIn) targetIn.oninput = () => { tab.target = targetIn.value; };
    const addrBox = bar.querySelector('#gAddrBox');
    const methodIn = bar.querySelector('#gMethodIn');
    const pickBtn = bar.querySelector('#gMethodPickBtn');
    if(methodIn){
      methodIn.oninput = () => {
        tab.fullPath = methodIn.value;
        const m = gState.methodsByPath[methodIn.value.trim()];
        if(m){
          tab.callType = m.callType;
          tab.reqMessage = m.input;
          tab.respMessage = m.output;
          tab.title = m.method;
          gSyncTabTitle(tab);
          const ctSel = bar.querySelector('#gCallTypeSel');
          if(ctSel && ctSel.value !== m.callType){
            ctSel.value = m.callType;
            if(typeof qsRefresh === 'function') qsRefresh(ctSel);
          }
          gUpdateRespStatusAndActs();
          gHighlightActiveMethodInTree();
        } else if(methodIn.value.trim()){
          tab.title = methodIn.value.trim().split('/').pop() || tab.title;
          gSyncTabTitle(tab);
        }
        if(document.getElementById('gMethodPop')) gOpenMethodPicker(addrBox, methodIn.value);
      };
      methodIn.onfocus = () => {
        if(gState.services.length) gOpenMethodPicker(addrBox, '');
      };
    }
    if(pickBtn){
      pickBtn.onclick = (e) => {
        e.stopPropagation();
        if(document.getElementById('gMethodPop')) gCloseMethodPicker();
        else gOpenMethodPicker(addrBox, '');
      };
    }
    const callSel = bar.querySelector('#gCallTypeSel');
    if(callSel){
      callSel.onchange = () => {
        tab.callType = callSel.value;
        gUpdateRespStatusAndActs();
        gRenderTabBar(false);
      };
    }
    gBindActionBtns(bar.querySelector('#gActionBtns'), tab);
    gSyncSubReqBar();
  }

  // ---------------- 请求区（请求体 / Metadata / 鉴权 / 连接与 TLS） ----------------
  function gUpdateReqTabIndicators(animate){
    const tab = activeTab();
    const tabsEl = document.getElementById('gReqTabs');
    if(!tabsEl || !tab) return;
    tabsEl.querySelectorAll('[data-gr-tab]').forEach(b => {
      b.classList.toggle('active', b.dataset.grTab === tab.reqTab);
    });
    const metaCnt = tabsEl.querySelector('#gMetaCnt');
    const mc = gValidMetaCount(tab);
    if(metaCnt) metaCnt.textContent = mc ? `(${mc})` : '';
    const authDot = tabsEl.querySelector('#gAuthDot');
    if(authDot) authDot.hidden = !gIsCustomAuth(tab);
    const connDot = tabsEl.querySelector('#gConnDot');
    if(connDot) connDot.hidden = !gIsCustomTransport(tab);
    gSyncTabInd(tabsEl, {
      variant: 'bar',
      activeSel: '.grpc-pane-tab.active',
      keyAttr: 'data-gr-tab',
      insetX: 8,
      barH: 2.5,
      animate: !!animate,
    });
  }

  function gRenderReqPane(animate){
    const host = document.getElementById('gPaneLeft');
    const tab = activeTab();
    if(!host || !tab) return;
    host.innerHTML = `
      <div class="grpc-pane-top">
        <div class="grpc-pane-tabs" id="gReqTabs">
          <button class="grpc-pane-tab${tab.reqTab === 'body' ? ' active' : ''}" type="button" data-gr-tab="body">${GRPC_ESC(GRPC_T('grpc.req_body'))}</button>
          <button class="grpc-pane-tab${tab.reqTab === 'metadata' ? ' active' : ''}" type="button" data-gr-tab="metadata">${GRPC_ESC(GRPC_T('grpc.req_metadata'))}<span class="cnt" id="gMetaCnt"></span></button>
          <button class="grpc-pane-tab${tab.reqTab === 'auth' ? ' active' : ''}" type="button" data-gr-tab="auth">${GRPC_ESC(GRPC_T('grpc.req_auth'))}<span class="gp-dot" id="gAuthDot" hidden></span></button>
          <button class="grpc-pane-tab${tab.reqTab === 'conn' ? ' active' : ''}" type="button" data-gr-tab="conn">${GRPC_ESC(GRPC_T('grpc.req_connection'))}<span class="gp-dot" id="gConnDot" hidden></span></button>
        </div>
        <div class="grpc-pane-tools" id="gReqTools"></div>
      </div>
      <div class="grpc-pane-body" id="gReqBodyHost"></div>`;

    host.querySelectorAll('[data-gr-tab]').forEach(b => {
      b.onclick = () => {
        if(tab.reqTab === b.dataset.grTab) return;
        gSyncPayloadFromDOM(tab);
        tab.reqTab = b.dataset.grTab;
        gUpdateReqTabIndicators(true);
        gRenderReqBody();
      };
    });
    gUpdateReqTabIndicators(animate);
    gRenderReqBody();
  }

  function gMetaRowHTML(row, i){
    return `<tr data-gm-row="${i}">
      <td class="col-chk"><input type="checkbox" data-gm-on="${i}"${row.on !== false ? ' checked' : ''}></td>
      <td><input class="grpc-kv-in" data-gm-k="${i}" placeholder="key" value="${GRPC_ESC(row.k || '')}"></td>
      <td><input class="grpc-kv-in" data-gm-v="${i}" placeholder="value" value="${GRPC_ESC(row.v || '')}"></td>
      <td class="col-del"><button class="qicon sm" type="button" data-gm-del="${i}" data-tip="${GRPC_ESC(GRPC_T('common.delete'))}">${GRPC_ICO('ic_close')}</button></td>
    </tr>`;
  }

  function gBindMetaRow(tr, tab, tbody){
    const idx = () => +tr.dataset.gmRow;
    const ensureTrailingEmpty = () => {
      const last = tab.metadata[tab.metadata.length - 1];
      if(!last || String(last.k || '').trim() || String(last.v || '').trim()){
        const newIdx = tab.metadata.length;
        const fresh = { on: true, k: '', v: '' };
        tab.metadata.push(fresh);
        tbody.insertAdjacentHTML('beforeend', gMetaRowHTML(fresh, newIdx));
        gBindMetaRow(tbody.lastElementChild, tab, tbody);
      }
    };
    const cb = tr.querySelector('[data-gm-on]');
    const kIn = tr.querySelector('[data-gm-k]');
    const vIn = tr.querySelector('[data-gm-v]');
    const del = tr.querySelector('[data-gm-del]');
    if(cb) cb.onchange = () => {
      const i = idx();
      if(tab.metadata[i]) tab.metadata[i].on = cb.checked;
      gUpdateReqTabIndicators(false);
    };
    if(kIn) kIn.oninput = () => {
      const i = idx();
      if(tab.metadata[i]) tab.metadata[i].k = kIn.value;
      if(i === tab.metadata.length - 1 && kIn.value) ensureTrailingEmpty();
      gUpdateReqTabIndicators(false);
    };
    if(vIn) vIn.oninput = () => {
      const i = idx();
      if(tab.metadata[i]) tab.metadata[i].v = vIn.value;
      if(i === tab.metadata.length - 1 && vIn.value) ensureTrailingEmpty();
    };
    if(del) del.onclick = () => {
      const i = idx();
      tab.metadata.splice(i, 1);
      if(!tab.metadata.length) tab.metadata.push({ on: true, k: '', v: '' });
      gRenderReqBody();
      gUpdateReqTabIndicators(false);
    };
  }

  function gRenderReqBody(){
    const tab = activeTab();
    const tools = document.getElementById('gReqTools');
    const body = document.getElementById('gReqBodyHost');
    if(!tab || !tools || !body) return;

    if(tab.reqTab === 'body'){
      body.classList.remove('flush');
      tools.innerHTML = `
        <select data-qsel data-qsel-sm id="gPayloadMode">
          <option value="json"${tab.payloadMode === 'json' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.payload_json'))}</option>
          <option value="raw-hex"${tab.payloadMode === 'raw-hex' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.payload_hex'))}</option>
          <option value="raw-b64"${tab.payloadMode === 'raw-b64' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.payload_b64'))}</option>
        </select>
        <button class="btn sm" type="button" id="gSampleBtn">${GRPC_ESC(GRPC_T('grpc.btn_sample'))}</button>
        <button class="btn sm" type="button" id="gFmtBtn">${GRPC_ESC(GRPC_T('grpc.btn_format'))}</button>`;
      body.innerHTML = `<div class="gp-editor-host"><textarea id="gPayloadTa" spellcheck="false">${GRPC_ESC(tab.payload)}</textarea></div>`;
      if(typeof qsEnhance === 'function') qsEnhance(tools);

      const modeSel = tools.querySelector('#gPayloadMode');
      if(modeSel){
        modeSel.onchange = () => {
          gSyncPayloadFromDOM(tab);
          tab.payloadMode = modeSel.value;
          gRenderReqBody();
        };
      }
      const smp = tools.querySelector('#gSampleBtn');
      if(smp){
        smp.onclick = async () => {
          const msgName = tab.reqMessage || (gState.methodsByPath[tab.fullPath.trim()] || {}).input || '';
          if(!msgName){ GRPC_TOAST(GRPC_T('grpc.err_no_sample_schema')); return; }
          const sampleSeq = ++tab.sampleSeq;
          const res = await gFetchJSON('/api/proto/sample', { method: 'POST', body: { message: msgName } }).catch(() => ({}));
          if(tab.sampleSeq !== sampleSeq) return;
          if(res && res.ok){
            tab.payloadMode = 'json';
            tab.payload = res.sample;
            if(tab.id === gState.activeTabId && tab.reqTab === 'body') gRenderReqBody();
          } else {
            GRPC_TOAST((res && res.error) || GRPC_T('grpc.err_no_sample_schema'));
          }
        };
      }
      const fmt = tools.querySelector('#gFmtBtn');
      if(fmt){
        fmt.onclick = () => {
          if(tab.payloadMode !== 'json') return;
          gSyncPayloadFromDOM(tab);
          try{
            tab.payload = JSON.stringify(JSON.parse(tab.payload || '{}'), null, 2);
            gRenderReqBody();
          }catch(e){ GRPC_TOAST(String(e)); }
        };
      }
      const ta = body.querySelector('#gPayloadTa');
      if(ta) gAttachEditor(ta, () => tab.payloadMode === 'json' ? 'json' : 'text', v => { tab.payload = v; });
      return;
    }

    if(tab.reqTab === 'metadata'){
      body.classList.add('flush');
      if(!tab.metadata.length || String(tab.metadata[tab.metadata.length - 1].k || '').trim() || String(tab.metadata[tab.metadata.length - 1].v || '').trim()){
        tab.metadata.push({ on: true, k: '', v: '' });
      }
      tools.innerHTML = `<button class="btn sm" type="button" id="gAddMetaBtnTop">${GRPC_ICO('ic_action_add')}<span>${GRPC_ESC(GRPC_T('grpc.add_meta'))}</span></button>`;
      body.innerHTML = `
        <div class="grpc-kv-wrap">
          <table class="grpc-kv-table">
            <thead><tr>
              <th class="col-chk"></th>
              <th>Key</th>
              <th>Value</th>
              <th class="col-del"></th>
            </tr></thead>
            <tbody id="gMetaTbody">
              ${tab.metadata.map((row, i) => gMetaRowHTML(row, i)).join('')}
            </tbody>
          </table>
        </div>
        <div class="grpc-kv-foot">
          <button class="btn sm" type="button" id="gAddMetaBtn">${GRPC_ICO('ic_action_add')}<span>${GRPC_ESC(GRPC_T('grpc.add_meta'))}</span></button>
          <span class="grpc-kv-hint">${GRPC_ESC(GRPC_T('grpc.meta_bin_hint'))}</span>
        </div>`;
      const tbody = body.querySelector('#gMetaTbody');
      tbody.querySelectorAll('tr').forEach(tr => gBindMetaRow(tr, tab, tbody));
      const addMeta = () => {
        const newIdx = tab.metadata.length;
        const fresh = { on: true, k: '', v: '' };
        tab.metadata.push(fresh);
        tbody.insertAdjacentHTML('beforeend', gMetaRowHTML(fresh, newIdx));
        const rowEl = tbody.lastElementChild;
        gBindMetaRow(rowEl, tab, tbody);
        const inp = rowEl.querySelector('[data-gm-k]');
        if(inp) inp.focus();
      };
      const tAdd = tools.querySelector('#gAddMetaBtnTop');
      const fAdd = body.querySelector('#gAddMetaBtn');
      if(tAdd) tAdd.onclick = addMeta;
      if(fAdd) fAdd.onclick = addMeta;
      return;
    }

    if(tab.reqTab === 'auth'){
      body.classList.add('flush');
      tools.innerHTML = '';
      const auth = tab.auth = gDefaultAuth(tab.auth);
      let fieldsHtml = '';
      if(auth.mode === 'bearer'){
        fieldsHtml = `<div class="grpc-conn-row">
          <label class="grpc-conn-lbl" for="gAuthTok">Token</label>
          <div class="grpc-conn-ctrl"><input class="finput mono" id="gAuthTok" value="${GRPC_ESC(auth.token || '')}" placeholder="{{token}}"></div>
        </div>`;
      } else if(auth.mode === 'basic'){
        fieldsHtml = `
          <div class="grpc-conn-row">
            <label class="grpc-conn-lbl" for="gAuthUser">${GRPC_ESC(GRPC_T('grpc.auth_username'))}</label>
            <div class="grpc-conn-ctrl"><input class="finput mono" id="gAuthUser" value="${GRPC_ESC(auth.username || '')}"></div>
          </div>
          <div class="grpc-conn-row">
            <label class="grpc-conn-lbl" for="gAuthPass">${GRPC_ESC(GRPC_T('grpc.auth_password'))}</label>
            <div class="grpc-conn-ctrl"><input class="finput mono" type="password" id="gAuthPass" value="${GRPC_ESC(auth.password || '')}"></div>
          </div>`;
      } else if(auth.mode === 'apikey'){
        fieldsHtml = `
          <div class="grpc-conn-row">
            <label class="grpc-conn-lbl" for="gAuthKey">${GRPC_ESC(GRPC_T('grpc.auth_key'))}</label>
            <div class="grpc-conn-ctrl"><input class="finput mono" id="gAuthKey" value="${GRPC_ESC(auth.key || 'x-api-key')}" placeholder="x-api-key"></div>
          </div>
          <div class="grpc-conn-row">
            <label class="grpc-conn-lbl" for="gAuthVal">${GRPC_ESC(GRPC_T('grpc.auth_val'))}</label>
            <div class="grpc-conn-ctrl"><input class="finput mono" id="gAuthVal" value="${GRPC_ESC(auth.value || '')}" placeholder="{{api_key}}"></div>
          </div>`;
      }
      body.innerHTML = `<div class="grpc-conn-scroll">
        <div class="grpc-conn-sec">
          <div class="grpc-conn-row">
            <label class="grpc-conn-lbl" for="gAuthMode">${GRPC_ESC(GRPC_T('grpc.auth_type'))}</label>
            <div class="grpc-conn-ctrl">
              <select data-qsel id="gAuthMode" class="grpc-auth-sel">
                <option value="none"${auth.mode === 'none' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.auth_none'))}</option>
                <option value="bearer"${auth.mode === 'bearer' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.auth_bearer'))}</option>
                <option value="basic"${auth.mode === 'basic' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.auth_basic'))}</option>
                <option value="apikey"${auth.mode === 'apikey' ? ' selected' : ''}>${GRPC_ESC(GRPC_T('grpc.auth_apikey'))}</option>
              </select>
            </div>
          </div>
          ${fieldsHtml}
          <div class="grpc-auth-hint">${GRPC_ESC(GRPC_T('grpc.auth_env_hint'))}</div>
        </div>
      </div>`;
      if(typeof qsEnhance === 'function') qsEnhance(body);
      const modeEl = body.querySelector('#gAuthMode');
      if(modeEl) modeEl.onchange = () => {
        auth.mode = modeEl.value;
        gUpdateReqTabIndicators(false);
        gRenderReqBody();
      };
      const bindA = (sel, key) => {
        const el = body.querySelector(sel);
        if(el) el.oninput = () => { auth[key] = el.value; gUpdateReqTabIndicators(false); };
      };
      bindA('#gAuthTok', 'token');
      bindA('#gAuthUser', 'username');
      bindA('#gAuthPass', 'password');
      bindA('#gAuthKey', 'key');
      bindA('#gAuthVal', 'value');
      return;
    }

    // reqTab === 'conn'
    body.classList.add('flush');
    tools.innerHTML = '';
    const tr = tab.transport;
    const pickBtn = (kind) => gState.nativeDialogs
      ? `<button class="btn sm" type="button" data-gpick="${kind}">${GRPC_ESC(GRPC_T('grpc.pick_file'))}</button>`
      : '';
    body.innerHTML = `<div class="grpc-conn-scroll">
      <div class="grpc-conn-sec">
        <div class="grpc-conn-title">${GRPC_ESC(GRPC_T('grpc.conn_tls_section'))}</div>
        <div class="grpc-conn-grid">
          <label><input type="checkbox" id="gOptInsecure"${tr.insecureSkipVerify ? ' checked' : ''}><span>${GRPC_ESC(GRPC_T('grpc.opt_insecure'))}</span></label>
          <label><input type="checkbox" id="gOptProxy"${tr.useLocalProxy ? ' checked' : ''}><span>${GRPC_ESC(GRPC_T('grpc.opt_proxy'))}</span></label>
          <label><input type="checkbox" id="gOptGzip"${tr.compression === 'gzip' ? ' checked' : ''}><span>${GRPC_ESC(GRPC_T('grpc.opt_gzip'))}</span></label>
        </div>
        <div class="grpc-conn-row">
          <label class="grpc-conn-lbl" for="gOptTimeout">${GRPC_ESC(GRPC_T('grpc.opt_timeout'))}</label>
          <div class="grpc-conn-ctrl">
            <input class="finput grpc-timeout-in" type="number" id="gOptTimeout" min="0" value="${tr.timeoutMs || 0}">
          </div>
        </div>
      </div>
      <div class="grpc-conn-sec">
        <div class="grpc-conn-title">${GRPC_ESC(GRPC_T('grpc.conn_mtls_section'))}</div>
        <div class="grpc-conn-row">
          <label class="grpc-conn-lbl" for="gOptCA">${GRPC_ESC(GRPC_T('grpc.opt_ca'))}</label>
          <div class="grpc-conn-ctrl"><input class="finput mono" id="gOptCA" value="${GRPC_ESC(tr.caCertPath || '')}">${pickBtn('ca')}</div>
        </div>
        <div class="grpc-conn-row">
          <label class="grpc-conn-lbl" for="gOptCert">${GRPC_ESC(GRPC_T('grpc.opt_client_cert'))}</label>
          <div class="grpc-conn-ctrl"><input class="finput mono" id="gOptCert" value="${GRPC_ESC(tr.clientCertPath || '')}">${pickBtn('cert')}</div>
        </div>
        <div class="grpc-conn-row">
          <label class="grpc-conn-lbl" for="gOptKey">${GRPC_ESC(GRPC_T('grpc.opt_client_key'))}</label>
          <div class="grpc-conn-ctrl"><input class="finput mono" id="gOptKey" value="${GRPC_ESC(tr.clientKeyPath || '')}">${pickBtn('key')}</div>
        </div>
      </div>
    </div>`;
    const onConnChg = () => {
      gUpdateReqTabIndicators(false);
      gSyncSubReqBar();
    };
    const bindChk = (id, fn) => { const n = body.querySelector(id); if(n) n.onchange = () => { fn(n.checked); onConnChg(); }; };
    const bindIn = (id, fn) => { const n = body.querySelector(id); if(n) n.oninput = () => { fn(n.value); gUpdateReqTabIndicators(false); }; };
    bindChk('#gOptInsecure', c => { tr.insecureSkipVerify = c; });
    bindChk('#gOptProxy', c => { tr.useLocalProxy = c; });
    bindChk('#gOptGzip', c => { tr.compression = c ? 'gzip' : ''; });
    bindIn('#gOptTimeout', v => { tr.timeoutMs = Math.max(0, parseInt(v, 10) || 0); });
    bindIn('#gOptCA', v => { tr.caCertPath = v; });
    bindIn('#gOptCert', v => { tr.clientCertPath = v; });
    bindIn('#gOptKey', v => { tr.clientKeyPath = v; });
    body.querySelectorAll('[data-gpick]').forEach(btn => {
      btn.onclick = async () => {
        const res = await gFetchJSON('/api/pickfile', { method: 'POST', body: { exts: ['pem', 'crt', 'cer', 'key'] } }).catch(() => ({}));
        if(res && res.path && !res.canceled){
          if(btn.dataset.gpick === 'ca') tr.caCertPath = res.path;
          else if(btn.dataset.gpick === 'cert') tr.clientCertPath = res.path;
          else tr.clientKeyPath = res.path;
          gRenderReqBody();
          gUpdateReqTabIndicators(false);
        }
      };
    });
  }

  // ---------------- 响应区（增强型时间线 / 时间戳 / 过滤 / JSON-Hex 切换） ----------------
  function gStatusBadgeInfo(tab){
    const s = tab.snap;
    const stateLabel = gStateLabel(s.status || 'idle');
    const cls = s.grpcStatus === '0' ? 'ok'
      : (s.grpcStatus ? 'err' : (s.status === 'error' ? 'err' : (s.status === 'completed' ? 'ok' : '')));
    const text = s.grpcStatus !== ''
      ? ('gRPC ' + s.grpcStatus + (s.grpcStatusName ? ' ' + s.grpcStatusName : ''))
      : stateLabel;
    return { cls, text };
  }

  function gRenderRespMetaHTML(tab){
    const s = tab.snap;
    const badge = gStatusBadgeInfo(tab);
    return `
      <span class="gp-badge ${badge.cls}">${GRPC_ESC(badge.text)}</span>
      ${s.grpcMessage ? `<span class="grpc-status-msg" data-tip="${GRPC_ESC(s.grpcMessage)}">${GRPC_ESC(s.grpcMessage)}</span>` : ''}
      ${s.httpStatus ? `<span class="gp-num">HTTP ${s.httpStatus}</span>` : ''}
      ${s.elapsedMs ? `<span class="gp-num">${GRPC_ESC(GRPC_FMT_DUR(s.elapsedMs))}</span>` : ''}
      <span class="gp-num">${GRPC_ESC(GRPC_T('grpc.timeline_count', { n: (s.messages || []).length }))}</span>`;
  }

  function gUpdateRespTabCounts(){
    const tab = activeTab();
    const hdr = document.getElementById('gRespHdrCnt');
    const trl = document.getElementById('gRespTrlCnt');
    if(!tab) return;
    if(hdr) hdr.textContent = `(${(tab.snap.headers || []).length})`;
    if(trl) trl.textContent = `(${(tab.snap.trailers || []).length})`;
  }

  function gUpdateRespStatusAndActs(){
    const tab = activeTab();
    if(!tab) return;
    gSyncTabDot(tab);
    const actEl = document.getElementById('gActionBtns');
    if(actEl){
      actEl.innerHTML = gActionBtnsHTML(tab);
      gBindActionBtns(actEl, tab);
    }
    const meta = document.getElementById('gRespMeta');
    if(meta) meta.innerHTML = gRenderRespMetaHTML(tab);
    gUpdateRespTabCounts();
  }

  function gRenderRespPane(animate){
    const host = document.getElementById('gRespHost');
    const tab = activeTab();
    if(!host || !tab) return;
    host.innerHTML = `
      <div class="grpc-pane-top">
        <div class="grpc-pane-tabs" id="gRespTabs">
          <button class="grpc-pane-tab${tab.respTab === 'timeline' ? ' active' : ''}" type="button" data-gp-tab="timeline">${GRPC_ESC(GRPC_T('grpc.resp_timeline'))}</button>
          <button class="grpc-pane-tab${tab.respTab === 'headers' ? ' active' : ''}" type="button" data-gp-tab="headers">${GRPC_ESC(GRPC_T('grpc.resp_headers'))} <span class="cnt" id="gRespHdrCnt">(${(tab.snap.headers || []).length})</span></button>
          <button class="grpc-pane-tab${tab.respTab === 'trailers' ? ' active' : ''}" type="button" data-gp-tab="trailers">${GRPC_ESC(GRPC_T('grpc.resp_trailers'))} <span class="cnt" id="gRespTrlCnt">(${(tab.snap.trailers || []).length})</span></button>
        </div>
        <div class="grpc-resp-meta" id="gRespMeta">${gRenderRespMetaHTML(tab)}</div>
      </div>
      <div class="grpc-pane-body flush" id="gRespBodyHost"></div>`;

    const tabsEl = host.querySelector('#gRespTabs');
    host.querySelectorAll('[data-gp-tab]').forEach(b => {
      b.onclick = () => {
        if(tab.respTab === b.dataset.gpTab) return;
        tab.respTab = b.dataset.gpTab;
        host.querySelectorAll('[data-gp-tab]').forEach(x => x.classList.toggle('active', x.dataset.gpTab === tab.respTab));
        gSyncTabInd(tabsEl, {
          variant: 'bar',
          activeSel: '.grpc-pane-tab.active',
          keyAttr: 'data-gp-tab',
          insetX: 8,
          barH: 2.5,
          animate: true,
        });
        gRenderRespBody();
      };
    });
    gSyncTabInd(tabsEl, {
      variant: 'bar',
      activeSel: '.grpc-pane-tab.active',
      keyAttr: 'data-gp-tab',
      insetX: 8,
      barH: 2.5,
      animate: !!animate,
    });
    gRenderRespBody();
  }

  function gMsgMatchesSearch(m, q){
    if(!q) return true;
    const low = q.toLowerCase();
    if(m.messageType && m.messageType.toLowerCase().includes(low)) return true;
    if(m.rawHex && m.rawHex.toLowerCase().includes(low)) return true;
    const info = gMsgText(m);
    return info.text.toLowerCase().includes(low);
  }

  function gMsgBodyContent(tab, m){
    const info = gMsgText(m);
    const viewMode = (tab.msgViews && tab.msgViews[m.seq]) || (info.isJson ? 'json' : 'hex');
    if(viewMode === 'hex'){
      const dump = gFormatHexDump(m.rawHex || '');
      return { mode: 'hex', copyText: dump || (m.rawHex || ''), html: GRPC_ESC(dump || (m.rawHex || '')) };
    }
    return {
      mode: 'json',
      copyText: info.text,
      html: info.isJson ? gHighlightJSON(info.text) : GRPC_ESC(info.text),
    };
  }

  function gMsgCardHTML(tab, m, animateIn){
    const msgs = tab.snap.messages || [];
    const lastSeq = msgs.length ? msgs[msgs.length - 1].seq : -1;
    const isOpen = msgs.length <= 4 || m.seq === lastSeq || tab.expandedSeqs.has(m.seq);
    const hasJsonObj = (m.json !== undefined && m.json !== null) || m.wire !== undefined;
    const curMode = (tab.msgViews && tab.msgViews[m.seq]) || (hasJsonObj ? 'json' : 'hex');
    const renderedHtml = isOpen ? gMsgBodyContent(tab, m).html : '';
    const hasHex = !!(m.rawHex);
    const tsStr = gFmtTimestamp(m.timestamp);
    return `<div class="grpc-msg-card ${m.dir === 'out' ? 'out' : 'in'}${animateIn ? ' gp-msg-in' : ''}" data-gmsg-seq="${m.seq}">
      <div class="grpc-msg-head" data-gmsg-toggle="${m.seq}">
        <span class="gp-caret${isOpen ? '' : ' closed'}">${GRPC_ICO('ui_chevron_down')}</span>
        <span class="gp-badge ${m.dir === 'out' ? 'unary' : 'ok'}">${GRPC_ESC(m.dir === 'out' ? GRPC_T('grpc.dir_out') : GRPC_T('grpc.dir_in'))}</span>
        <span class="gp-num">#${(m.seq || 0) + 1}</span>
        ${tsStr ? `<span class="grpc-msg-time">${GRPC_ESC(tsStr)}</span>` : ''}
        <span class="gp-num">${GRPC_ESC(GRPC_FMT_BYTES(m.decodedSize || m.rawSize || 0))}</span>
        ${m.compressed ? '<span class="gp-badge src">gzip</span>' : ''}
        ${m.rawTruncated ? '<span class="gp-badge warn">TRUNC</span>' : ''}
        ${m.messageType ? `<span class="msg-type">${GRPC_ESC(m.messageType)}</span>` : ''}
        ${m.error ? `<span class="grpc-msg-err" data-tip="${GRPC_ESC(m.error)}">${GRPC_ESC(m.error)}</span>` : ''}
        ${hasHex ? `<button class="grpc-msg-mode-btn${curMode === 'hex' ? ' on' : ''}" type="button" data-gmsg-view="${m.seq}">${curMode === 'hex' ? 'HEX' : 'JSON'}</button>` : ''}
        <button class="qicon sm grpc-msg-copy" type="button" data-gmsg-copy="${m.seq}" data-tip="${GRPC_ESC(GRPC_T('grpc.copy_msg'))}">${GRPC_ICO('ic_action_copy')}</button>
      </div>
      <div class="grpc-msg-body-wrap"${isOpen ? '' : ' hidden'}>
        <pre class="grpc-msg-body" data-rendered="${isOpen ? '1' : '0'}">${renderedHtml}</pre>
      </div>
    </div>`;
  }

  function gBindMsgCardEvents(card, tab){
    if(!card) return;
    const seq = +card.dataset.gmsgSeq;
    const head = card.querySelector('[data-gmsg-toggle]');
    const viewBtn = card.querySelector('[data-gmsg-view]');
    const copyBtn = card.querySelector('[data-gmsg-copy]');
    if(viewBtn){
      viewBtn.onclick = (e) => {
        e.stopPropagation();
        const m = (tab.snap.messages || []).find(x => x.seq === seq);
        if(!m) return;
        const cur = gMsgBodyContent(tab, m).mode;
        tab.msgViews[seq] = cur === 'hex' ? 'json' : 'hex';
        const next = gMsgBodyContent(tab, m);
        viewBtn.textContent = next.mode === 'hex' ? 'HEX' : 'JSON';
        viewBtn.classList.toggle('on', next.mode === 'hex');
        const bodyEl = card.querySelector('.grpc-msg-body');
        if(bodyEl){
          bodyEl.innerHTML = next.html;
          bodyEl.dataset.rendered = '1';
        }
      };
    }
    if(copyBtn){
      copyBtn.onclick = (e) => {
        e.stopPropagation();
        const m = (tab.snap.messages || []).find(x => x.seq === seq);
        if(m) gCopy(gMsgBodyContent(tab, m).copyText, '#' + ((m.seq || 0) + 1));
      };
    }
    if(head){
      head.onclick = (e) => {
        if(e.target.closest('[data-gmsg-copy],[data-gmsg-view]')) return;
        const wrap = card.querySelector('.grpc-msg-body-wrap');
        const caret = head.querySelector('.gp-caret');
        const isOpen = wrap && !wrap.hidden;
        if(isOpen) tab.expandedSeqs.delete(seq);
        else {
          tab.expandedSeqs.add(seq);
          const bodyEl = card.querySelector('.grpc-msg-body');
          if(bodyEl && bodyEl.dataset.rendered !== '1'){
            const m = (tab.snap.messages || []).find(x => x.seq === seq);
            if(m){
              bodyEl.innerHTML = gMsgBodyContent(tab, m).html;
              bodyEl.dataset.rendered = '1';
            }
          }
        }
        if(caret) caret.classList.toggle('closed', isOpen);
        if(wrap){
          if(window.QMOTION && typeof QMOTION.animateHeight === 'function'){
            QMOTION.animateHeight(wrap, !isOpen, { useHidden: true });
          } else {
            wrap.hidden = isOpen;
          }
        }
      };
    }
  }

  function gFilteredMessages(tab){
    let msgs = tab.snap.messages || [];
    if(tab.msgFilter === 'in') msgs = msgs.filter(m => m.dir !== 'out');
    else if(tab.msgFilter === 'out') msgs = msgs.filter(m => m.dir === 'out');
    const q = (tab.msgSearch || '').trim();
    if(q) msgs = msgs.filter(m => gMsgMatchesSearch(m, q));
    return msgs;
  }

  function gAppendTimelineMsg(tab, m){
    const tl = document.getElementById('gTimeline');
    if(!tl) return;
    if(tab.msgFilter === 'in' && m.dir === 'out') return;
    if(tab.msgFilter === 'out' && m.dir !== 'out') return;
    if(!gMsgMatchesSearch(m, (tab.msgSearch || '').trim())) return;
    const empty = tl.querySelector('.gp-empty');
    if(empty) empty.remove();
    const nearBottom = (tl.scrollHeight - tl.scrollTop - tl.clientHeight) < 80;
    tl.insertAdjacentHTML('beforeend', gMsgCardHTML(tab, m, true));
    const card = tl.lastElementChild;
    if(card && card.dataset && card.dataset.gmsgSeq !== undefined){
      gBindMsgCardEvents(card, tab);
    }
    while(tl.children.length > 1000 && tl.firstElementChild && tl.firstElementChild.classList.contains('grpc-msg-card')){
      tl.firstElementChild.remove();
    }
    if(tab.autoScroll && nearBottom){
      tl.scrollTop = tl.scrollHeight;
    }
  }

  function gRenderTimelineList(tab){
    const tl = document.getElementById('gTimeline');
    if(!tl || !tab) return;
    const msgs = gFilteredMessages(tab);
    tl.innerHTML = `
      ${tab.snap.error ? `<div class="pb-err-box">${GRPC_ESC(tab.snap.error)}</div>` : ''}
      ${msgs.length ? msgs.map(m => gMsgCardHTML(tab, m, false)).join('') : `<div class="gp-empty"><span class="gp-empty-ico">${GRPC_ICO('ic_page_empty2')}</span><span>${GRPC_ESC(GRPC_T('grpc.empty_timeline'))}</span></div>`}`;
    tl.querySelectorAll('.grpc-msg-card').forEach(card => gBindMsgCardEvents(card, tab));
  }

  function gRenderRespBody(){
    const host = document.getElementById('gRespBodyHost');
    const tab = activeTab();
    if(!host || !tab) return;

    if(tab.respTab === 'headers' || tab.respTab === 'trailers'){
      const list = tab.respTab === 'headers' ? (tab.snap.headers || []) : (tab.snap.trailers || []);
      host.innerHTML = `<div class="grpc-kv-list">${list.length
        ? list.map(kv => `<div class="grpc-kv-line"><span class="k">${GRPC_ESC(kv[0])}</span><span class="v">${GRPC_ESC(kv[1])}</span></div>`).join('')
        : `<div class="gp-empty"><span>—</span></div>`}</div>`;
      return;
    }

    host.innerHTML = `
      <div class="grpc-tl-bar">
        <div class="qseg" id="gMsgFilterSeg">
          <button class="qseg-btn${tab.msgFilter === 'all' ? ' on' : ''}" type="button" data-gf="all">${GRPC_ESC(GRPC_T('common.all'))}</button>
          <button class="qseg-btn${tab.msgFilter === 'in' ? ' on' : ''}" type="button" data-gf="in">${GRPC_ESC(GRPC_T('grpc.dir_in'))}</button>
          <button class="qseg-btn${tab.msgFilter === 'out' ? ' on' : ''}" type="button" data-gf="out">${GRPC_ESC(GRPC_T('grpc.dir_out'))}</button>
        </div>
        <div class="csearch grpc-tl-search">
          ${GRPC_ICO('ui_search')}
          <input id="gTlSearch" placeholder="${GRPC_ESC(GRPC_T('grpc.tl_search_ph'))}" value="${GRPC_ESC(tab.msgSearch || '')}">
          <button class="qicon sm" type="button" id="gTlSearchClr" data-tip="${GRPC_ESC(GRPC_T('common.clear_search'))}"${tab.msgSearch ? '' : ' hidden'}>${GRPC_ICO('ic_close')}</button>
        </div>
        <span class="gp-spacer"></span>
        <button class="qicon sm${tab.autoScroll ? ' active' : ''}" type="button" id="gAutoScrollBtn" data-tip="${GRPC_ESC(GRPC_T('grpc.auto_scroll'))}">${GRPC_ICO('ui_auto_scroll')}</button>
        <button class="qicon sm" type="button" id="gExpandAllBtn" data-tip="${GRPC_ESC(GRPC_T('grpc.expand_all'))}">${GRPC_ICO('ic_action_folder_expand_all')}</button>
        <button class="qicon sm" type="button" id="gCollapseAllBtn" data-tip="${GRPC_ESC(GRPC_T('grpc.collapse_all'))}">${GRPC_ICO('ic_action_folder_collapse_all')}</button>
        <button class="qicon sm" type="button" id="gClearTlBtn" data-tip="${GRPC_ESC(GRPC_T('grpc.clear_timeline'))}">${GRPC_ICO('ic_action_clean')}</button>
      </div>
      <div class="grpc-timeline" id="gTimeline"></div>`;

    const seg = host.querySelector('#gMsgFilterSeg');
    if(seg){
      gSyncTabInd(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-gf', animate: false });
      seg.querySelectorAll('[data-gf]').forEach(btn => {
        btn.onclick = () => {
          if(tab.msgFilter === btn.dataset.gf) return;
          tab.msgFilter = btn.dataset.gf;
          seg.querySelectorAll('[data-gf]').forEach(x => x.classList.toggle('on', x.dataset.gf === tab.msgFilter));
          gSyncTabInd(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-gf', animate: true });
          gRenderTimelineList(tab);
        };
      });
    }
    const tlSearch = host.querySelector('#gTlSearch');
    const tlClr = host.querySelector('#gTlSearchClr');
    let tlSearchTimer = null;
    if(tlSearch){
      tlSearch.oninput = () => {
        tab.msgSearch = tlSearch.value;
        if(tlClr) tlClr.hidden = !tlSearch.value;
        if(tlSearchTimer) clearTimeout(tlSearchTimer);
        tlSearchTimer = setTimeout(() => gRenderTimelineList(tab), 150);
      };
    }
    if(tlClr){
      tlClr.onclick = () => {
        if(tlSearchTimer) clearTimeout(tlSearchTimer);
        tab.msgSearch = '';
        if(tlSearch){ tlSearch.value = ''; tlSearch.focus(); }
        tlClr.hidden = true;
        gRenderTimelineList(tab);
      };
    }
    const autoBtn = host.querySelector('#gAutoScrollBtn');
    if(autoBtn){
      autoBtn.onclick = () => {
        tab.autoScroll = !tab.autoScroll;
        autoBtn.classList.toggle('active', tab.autoScroll);
      };
    }
    const expBtn = host.querySelector('#gExpandAllBtn');
    if(expBtn){
      expBtn.onclick = () => {
        (tab.snap.messages || []).forEach(m => tab.expandedSeqs.add(m.seq));
        host.querySelectorAll('.grpc-msg-card').forEach(card => {
          const wrap = card.querySelector('.grpc-msg-body-wrap');
          const caret = card.querySelector('.gp-caret');
          const bodyEl = card.querySelector('.grpc-msg-body');
          if(bodyEl && bodyEl.dataset.rendered !== '1'){
            const m = (tab.snap.messages || []).find(x => x.seq === +card.dataset.gmsgSeq);
            if(m){
              bodyEl.innerHTML = gMsgBodyContent(tab, m).html;
              bodyEl.dataset.rendered = '1';
            }
          }
          if(wrap) wrap.hidden = false;
          if(caret) caret.classList.remove('closed');
        });
      };
    }
    const colBtn = host.querySelector('#gCollapseAllBtn');
    if(colBtn){
      colBtn.onclick = () => {
        tab.expandedSeqs.clear();
        host.querySelectorAll('.grpc-msg-card').forEach(card => {
          const wrap = card.querySelector('.grpc-msg-body-wrap');
          const caret = card.querySelector('.gp-caret');
          if(wrap) wrap.hidden = true;
          if(caret) caret.classList.add('closed');
        });
      };
    }
    const clrBtn = host.querySelector('#gClearTlBtn');
    if(clrBtn){
      clrBtn.onclick = () => {
        tab.snap.messages = [];
        tab.msgSeqSet = new Set();
        tab.snap.error = '';
        tab.expandedSeqs.clear();
        gUpdateRespStatusAndActs();
        gRenderTimelineList(tab);
        gFetchJSON('/api/grpc/session/clear', { method: 'POST', body: { sessionId: tab.id } }).catch(() => {});
      };
    }
    gRenderTimelineList(tab);
  }

  // ---------------- 全局注册与快捷键 ----------------
  function gRegisterLayersOnce(){
    if(gState.layersRegistered || !window.LAYER || typeof LAYER.reg !== 'function') return;
    gState.layersRegistered = true;
    LAYER.reg({
      id: 'gPresetDlg',
      els: [() => document.getElementById('gPresetDlg'), () => document.getElementById('gPresetOv')],
      close: () => { if(typeof gState.closePresetDlg === 'function') gState.closePresetDlg(null); },
    });
    LAYER.reg({
      id: 'gpCtxMenu',
      els: [() => document.getElementById('gpCtxMenu')],
      close: () => gCloseCtxMenu(),
    });
    LAYER.reg({
      id: 'gMethodPop',
      els: [() => document.getElementById('gMethodPop')],
      anchors: [() => document.getElementById('gAddrBox')],
      close: () => gCloseMethodPicker(),
    });
  }

  function gBindShortcuts(){
    document.addEventListener('keydown', (e) => {
      if(!document.body.classList.contains('grpcwin')) return;
      if(window.LAYER && typeof LAYER.hasOpen === 'function' && LAYER.hasOpen()) return;
      const mod = e.ctrlKey || e.metaKey;
      if(!mod || e.altKey || e.shiftKey) return;
      const tab = activeTab();
      if(!tab) return;
      if(e.key === 'Enter'){
        e.preventDefault();
        if(ACTIVE_STATES.has(tab.snap.status)){
          if(tab.callType === 'client_stream' || tab.callType === 'bidi_stream'){
            gSendStreamMsg(tab);
          }
        } else {
          gStartCall(tab);
        }
      } else if(e.key === 't' || e.key === 'T'){
        e.preventDefault();
        gSyncPayloadFromDOM(tab);
        const nt = newTabData();
        gState.tabs.push(nt);
        gState.activeTabId = nt.id;
        gRenderTabBar(true);
        gRenderReqBar();
        gRenderReqPane(false);
        gRenderRespPane(false);
      } else if(e.key === 'w' || e.key === 'W'){
        e.preventDefault();
        gCloseTab(tab.id);
      }
    });
  }

  window.initGrpcWindow = async function(){
    if(gState.inited) return;
    gState.inited = true;
    document.body.classList.add('grpcwin');
    gRegisterLayersOnce();
    await gLoadCatalog();
    gRenderShell();
    gConsumeIntent();
    gBindShortcuts();
    window.addEventListener('storage', (e) => {
      if(e && e.key === GRPC_INTENT_KEY && e.newValue) gConsumeIntent();
    });
    window.addEventListener('beforeunload', () => {
      gState.streams.forEach((_, id) => gCloseStream(id));
    });
    if(typeof window.subscribeConfigChanges === 'function'){
      window.subscribeConfigChanges('proto', async () => {
        await gLoadCatalog();
        if(gState.sideTab === 'tree') gRenderSideList();
      });
    }
    if(window.QI18N && typeof window.QI18N.onChange === 'function'){
      window.QI18N.onChange(() => {
        if(!gState.inited) return;
        const cur = activeTab();
        if(cur) gSyncPayloadFromDOM(cur);
        gRenderShell();
      });
    }
  };
})();
