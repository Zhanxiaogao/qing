// ============================================================
// Protobuf 独立工具窗 (/protobuf)
// 左侧导航 (.set-nav + syncTabIndicator) + 右侧单层 .cbar + 主工作区：
// Schema 源（本地文件与描述符 / 内联源码 / Reflection 三子页签 + 拖拽导入） /
// 绑定规则 (QLIST) / 结构浏览（可点击下钻与返回） / 编解码实验室（防闪烁 + 智能识别）。
// 复用 QCore、QHLCore、qSvg、QMOTION、LAYER、QUI.placeMenu、.cmenu、.rpd、QSAVE 与 #cfmDlg。
// ============================================================
(function(){
  'use strict';

  const PB_INTENT_KEY = 'qing.tool.intent.protobuf';
  const LS_TREE_W = 'qing.pb.treeW';
  const LS_LAB_RATIO = 'qing.pb.labRatio';

  const PB_T = (k, p) => (window.QI18N && QI18N.t) ? QI18N.t(k, p) : k;
  const PB_ESC = (s) => (window.QCore && typeof QCore.esc === 'function')
    ? QCore.esc(s)
    : String(s == null ? '' : s);
  const PB_TOAST = (m) => { if(typeof toast === 'function') toast(m); };
  const PB_ICO = (name, cls) => (typeof window.qSvg === 'function') ? window.qSvg(name, cls || 'qi') : '';
  const PB_FMT_BYTES = (n) => (window.QCore && typeof QCore.fmtBytes === 'function')
    ? QCore.fmtBytes(n || 0)
    : ((n || 0) + ' B');

  const CALL_BADGE = { unary:'U', server_stream:'SS', client_stream:'CS', bidi_stream:'BD' };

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

  function pbHighlightJSON(text){
    if(window.QHLCore && typeof QHLCore.qhl === 'function'){
      try{ return QHLCore.qhl(text, 'json'); }catch(_e){}
    }
    return PB_ESC(text);
  }

  function pbCopy(text, label){
    if(!window.QCore || typeof QCore.copyText !== 'function') return;
    QCore.copyText(text || '', {
      okMsg: label ? (PB_T('common.copied') + ': ' + label) : PB_T('common.copied'),
      emptyMsg: PB_T('common.nothing_to_copy'),
    });
  }

  function pbSyncTabInd(box, opts){
    if(!box || typeof syncTabIndicator !== 'function') return;
    try{ syncTabIndicator(box, opts); }catch(_e){}
  }

  function pbArrayBufToBase64(buf){
    const bytes = new Uint8Array(buf);
    const chunk = 0x8000;
    let bin = '';
    for(let i = 0; i < bytes.length; i += chunk){
      bin += String.fromCharCode.apply(null, bytes.subarray(i, i + chunk));
    }
    return btoa(bin);
  }

  function pbDetectPayload(raw){
    const s = String(raw || '').trim();
    if(!s) return null;
    if(s.startsWith('{') || s.startsWith('[')){
      try{
        JSON.parse(s);
        return { dir: 'enc', label: 'JSON' };
      }catch(_e){}
    }
    const hexClean = s.replace(/[\s:-]+/g, '');
    if(/^[0-9a-fA-F]+$/.test(hexClean) && hexClean.length >= 2 && hexClean.length % 2 === 0){
      const bytes = new Uint8Array(hexClean.length / 2);
      for(let i = 0; i < bytes.length; i++) bytes[i] = parseInt(hexClean.slice(i * 2, i * 2 + 2), 16);
      if(bytes.length >= 5){
        const flag = bytes[0];
        const len = ((bytes[1] << 24) | (bytes[2] << 16) | (bytes[3] << 8) | bytes[4]) >>> 0;
        if((flag === 0 || flag === 1 || flag === 0x80 || flag === 0x81) && 5 + len <= bytes.length){
          const comp = (flag & 1) ? 'gzip' : '';
          return { dir: 'dec', format: 'grpc', encoding: 'hex', compression: comp, label: comp ? 'gRPC Frame (Hex, gzip)' : 'gRPC Frame (Hex)' };
        }
      }
      return { dir: 'dec', format: 'raw', encoding: 'hex', compression: '', label: 'Raw Protobuf (Hex)' };
    }
    const b64Clean = s.replace(/\s+/g, '');
    if(/^[A-Za-z0-9+/=]+$/.test(b64Clean) && b64Clean.length >= 4){
      try{
        let bin = '';
        try{
          bin = atob(b64Clean);
        }catch(_e1){
          // 支持多个带 '=' 填充的连续 Base64 块拼接（grpc-web-text）
          let rem = b64Clean;
          while(rem.length > 0){
            const eq = rem.indexOf('=');
            if(eq < 0){ bin += atob(rem); break; }
            let end = eq + 1;
            while(end < rem.length && rem[end] === '=') end++;
            bin += atob(rem.slice(0, end));
            rem = rem.slice(end);
          }
        }
        const bytes = new Uint8Array(bin.length);
        for(let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
        if(bytes.length >= 5){
          const flag = bytes[0];
          const len = ((bytes[1] << 24) | (bytes[2] << 16) | (bytes[3] << 8) | bytes[4]) >>> 0;
          if((flag === 0 || flag === 1 || flag === 0x80 || flag === 0x81) && 5 + len <= bytes.length){
            const comp = (flag & 1) ? 'gzip' : '';
            if((flag & 0x80) && (5 + len === bytes.length)){
              return { dir: 'dec', format: 'grpc-web-text', encoding: 'b64', compression: comp, label: 'gRPC-Web-Text' };
            }
            if(5 + len < bytes.length && ((bytes[5 + len] & 0x80) === 0x80)){
              return { dir: 'dec', format: 'grpc-web-text', encoding: 'b64', compression: comp, label: 'gRPC-Web-Text' };
            }
            if((flag === 0 || flag === 1) && 5 + len === bytes.length){
              return { dir: 'dec', format: 'grpc', encoding: 'b64', compression: comp, label: comp ? 'gRPC Frame (Base64, gzip)' : 'gRPC Frame (Base64)' };
            }
          }
        }
        return { dir: 'dec', format: 'raw', encoding: 'b64', compression: '', label: 'Raw Protobuf (Base64)' };
      }catch(_e){}
    }
    return null;
  }

  const pbState = {
    inited: false,
    layersRegistered: false,
    nav: 'sources', // sources | rules | tree | lab
    srcTab: 'local', // local | inline | refl
    nativeDialogs: false,
    cfg: { importPaths: [], sources: [], inline: [], descriptors: [], rules: [] },
    status: { fileCount: 0, messages: [], methods: [], errors: [] },
    tree: { services: [], messages: [] },
    reflections: [],
    dirty: false,
    inlineIdx: -1,
    ruleFilter: '',
    selectedRuleIdx: -1,
    explorerFilter: '',
    explorerStack: [], // [{ kind, key }]
    collapsedSvcs: new Set(),
    treeW: clamp(parseInt(lsGet(LS_TREE_W, '280'), 10) || 280, 200, 460),
    labRatio: clamp(parseFloat(lsGet(LS_LAB_RATIO, '0.49')) || 0.49, 0.22, 0.78),
    selectedKind: '', // method | message
    selectedKey: '',
    sampleText: '',
    sampleReqSeq: 0,
    labReqSeq: 0,
    closeRuleDlg: null,
    lab: {
      dir: 'dec', // enc | dec
      message: '',
      format: 'grpc', // raw | grpc | grpc-web | grpc-web-text
      encoding: 'hex', // hex | b64
      compression: '', // '' | 'gzip'
      input: '',
      output: '',
      outputIsJson: false,
      error: '',
      warning: '',
      trailers: [],
      matchedBy: '',
      frames: [],
    },
    reflForm: {
      target: '',
      protocol: 'grpc',
      insecureSkipVerify: true,
      useLocalProxy: false,
      caCertPath: '',
      clientCertPath: '',
      clientKeyPath: '',
      timeoutMs: 15000,
    },
  };

  async function pbFetchJSON(url, opts){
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

  function pbReadEditorValue(ta, fallback){
    if(!ta) return fallback;
    if(window.EDX && typeof EDX.getValue === 'function'){
      try{ return String(EDX.getValue(ta)); }catch(_e){}
    }
    return ta.value;
  }

  function pbWriteEditorValue(ta, val){
    if(!ta) return;
    if(window.EDX && typeof EDX.setValue === 'function'){
      try{ EDX.setValue(ta, val); return; }catch(_e){}
    }
    ta.value = val;
  }

  function pbAttachCM(ta, langFn, onChange){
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

  function pbSyncDirtyUI(){
    const dot = document.getElementById('pbDirtyDot');
    const pill = document.getElementById('pbDirtyPill');
    const navDot = document.getElementById('pbNavDirtyDot');
    if(dot) dot.hidden = !pbState.dirty;
    if(pill) pill.hidden = !pbState.dirty;
    if(navDot) navDot.hidden = !pbState.dirty;
  }

  function pbSetDirty(dirty){
    pbState.dirty = !!dirty;
    pbSyncDirtyUI();
  }

  function pbSyncNavFoot(){
    const foot = document.getElementById('pbNavFoot');
    if(!foot) return;
    const st = pbState.status || {};
    foot.textContent = PB_T('pb.status_summary', {
      files: st.fileCount || 0,
      msgs: (st.messages || []).length,
      methods: (st.methods || []).length,
    });
  }

  function pbSyncEditorsToState(){
    const inlName = document.getElementById('pbInlineName');
    const inlContent = document.getElementById('pbInlineContent');
    if(pbState.inlineIdx >= 0 && pbState.cfg.inline[pbState.inlineIdx]){
      if(inlName) pbState.cfg.inline[pbState.inlineIdx].name = inlName.value;
      if(inlContent) pbState.cfg.inline[pbState.inlineIdx].content = pbReadEditorValue(inlContent, pbState.cfg.inline[pbState.inlineIdx].content);
    }
    const labInput = document.getElementById('pbLabInput');
    if(labInput) pbState.lab.input = pbReadEditorValue(labInput, pbState.lab.input);
  }

  async function pbLoadAll(){
    try{
      const [hRes, cfgRes, treeRes, reflRes] = await Promise.all([
        pbFetchJSON('/api/health').catch(() => ({})),
        pbFetchJSON('/api/proto/config').catch(() => ({})),
        pbFetchJSON('/api/proto/tree').catch(() => ({})),
        pbFetchJSON('/api/proto/reflection').catch(() => ({})),
      ]);
      pbState.nativeDialogs = !!hRes.nativeDialogs;
      if(cfgRes.config){
        pbState.cfg = {
          importPaths: Array.isArray(cfgRes.config.importPaths) ? cfgRes.config.importPaths.slice() : [],
          sources: Array.isArray(cfgRes.config.sources) ? cfgRes.config.sources.slice() : [],
          inline: Array.isArray(cfgRes.config.inline) ? cfgRes.config.inline.map(x => Object.assign({}, x)) : [],
          descriptors: Array.isArray(cfgRes.config.descriptors) ? cfgRes.config.descriptors.map(x => Object.assign({}, x)) : [],
          rules: Array.isArray(cfgRes.config.rules) ? cfgRes.config.rules.map(x => Object.assign({}, x)) : [],
        };
      }
      if(cfgRes.status) pbState.status = cfgRes.status;
      if(treeRes.tree) pbState.tree = treeRes.tree;
      if(Array.isArray(reflRes.items)) pbState.reflections = reflRes.items;
      if(pbState.inlineIdx < 0 && pbState.cfg.inline.length > 0) pbState.inlineIdx = 0;
      else if(pbState.inlineIdx >= pbState.cfg.inline.length) pbState.inlineIdx = pbState.cfg.inline.length - 1;
      pbSetDirty(false);
      pbSyncNavFoot();
    }catch(e){
      PB_TOAST(String(e && e.message || e));
    }
  }

  async function pbSaveConfig(silent){
    pbSyncEditorsToState();
    try{
      const res = await pbFetchJSON('/api/proto/config', {
        method: 'POST',
        body: pbState.cfg,
      });
      if(res.config){
        pbState.cfg = Object.assign({ importPaths: [], sources: [], inline: [], descriptors: [], rules: [] }, res.config);
      }
      if(res.status) pbState.status = res.status;
      pbSetDirty(false);
      const treeRes = await pbFetchJSON('/api/proto/tree').catch(() => ({}));
      if(treeRes.tree) pbState.tree = treeRes.tree;
      pbSyncNavFoot();
      if(!silent){
        if(pbState.status.errors && pbState.status.errors.length){
          PB_TOAST(pbState.status.errors[0]);
        } else {
          PB_TOAST(PB_T('pb.compiled_ok', { n: pbState.status.fileCount || 0 }));
        }
      }
      if(pbState.nav === 'sources'){
        pbUpdateCompileErrBanner();
      } else if(pbState.nav === 'rules'){
        pbRenderRulesBody();
      } else if(pbState.nav === 'tree'){
        pbRenderTreeList();
        pbRenderTreeDetail();
      }
    }catch(e){
      PB_TOAST(String(e && e.message || e));
    }
  }

  async function pbPickPath(kind, exts){
    try{
      const url = kind === 'dir' ? '/api/pickdir' : '/api/pickfile';
      const body = kind === 'dir' ? {} : { exts: exts || [] };
      const r = await pbFetchJSON(url, { method: 'POST', body });
      if(r && r.path && !r.canceled) return r.path;
    }catch(e){
      PB_TOAST(String(e && e.message || e));
    }
    return '';
  }

  // ---------------- 右键菜单 (.cmenu + QUI.placeMenu + LAYER) ----------------
  function pbCloseCtxMenu(){
    const m = document.getElementById('pbCtxMenu');
    if(m){
      if(window.QMOTION && typeof QMOTION.leaveAndRemove === 'function'){
        QMOTION.leaveAndRemove(m, 'menu');
      } else {
        m.remove();
      }
    }
    if(window.LAYER && typeof LAYER.closeById === 'function'){
      try{ LAYER.closeById('pbCtxMenu'); }catch(_e){}
    }
  }

  function pbOpenCtxMenu(x, y, items){
    pbCloseCtxMenu();
    const m = document.createElement('div');
    m.className = 'cmenu show';
    m.id = 'pbCtxMenu';
    m.innerHTML = items.map((it, idx) => {
      if(it.sep) return '<div class="sep"></div>';
      const cls = 'cmi' + (it.danger ? ' danger' : '');
      return `<button class="${cls}" type="button" data-pb-cmi="${idx}">${it.icon ? PB_ICO(it.icon) : ''}<span>${PB_ESC(it.label)}</span></button>`;
    }).join('');
    document.body.appendChild(m);
    if(window.QUI && typeof QUI.placeMenu === 'function') QUI.placeMenu(m, x, y, 8);
    if(window.LAYER && typeof LAYER.sync === 'function') LAYER.sync();
    m.querySelectorAll('[data-pb-cmi]').forEach(btn => {
      btn.onclick = () => {
        const it = items[+btn.dataset.pbCmi];
        pbCloseCtxMenu();
        if(it && typeof it.act === 'function') it.act();
      };
    });
  }

  // ---------------- 一次性外壳渲染 ----------------
  function pbRenderShell(){
    const root = document.getElementById('protoPage');
    if(!root) return;
    const navItems = [
      { id: 'sources', icon: 'ic_tab_file', label: PB_T('pb.nav_sources') },
      { id: 'rules', icon: 'ic_capture_rewrite', label: PB_T('pb.nav_rules') },
      { id: 'tree', icon: 'ic_tab_collection', label: PB_T('pb.nav_tree') },
      { id: 'lab', icon: 'ic_editor_binary', label: PB_T('pb.nav_lab') },
    ];
    root.innerHTML = `<div class="pb-shell">
      <nav class="set-nav" id="pbNav">
        ${navItems.map(n => `
          <button class="set-nav-item${pbState.nav === n.id ? ' active' : ''}" type="button" data-pb-nav="${n.id}">
            ${PB_ICO(n.icon, 'set-nav-ico')}
            <span>${PB_ESC(n.label)}</span>
            ${n.id === 'sources' ? `<span class="gp-dot" id="pbNavDirtyDot"${pbState.dirty ? '' : ' hidden'}></span>` : ''}
          </button>`).join('')}
        <div class="pb-nav-foot" id="pbNavFoot"></div>
      </nav>
      <div class="pb-main">
        <div class="cbar pb-cbar" id="pbCbar"></div>
        <main class="pb-content" id="pbContent"></main>
      </div>
    </div>`;

    const navEl = root.querySelector('#pbNav');
    navEl.querySelectorAll('[data-pb-nav]').forEach(btn => {
      btn.onclick = () => {
        if(pbState.nav === btn.dataset.pbNav) return;
        pbSyncEditorsToState();
        pbState.nav = btn.dataset.pbNav;
        pbUpdateNavUI(true);
        pbRenderActiveView();
      };
    });
    pbSyncNavFoot();
    pbUpdateNavUI(false);
    pbRenderActiveView();
  }

  function pbUpdateNavUI(animate){
    const navEl = document.getElementById('pbNav');
    if(!navEl) return;
    navEl.querySelectorAll('[data-pb-nav]').forEach(btn => {
      btn.classList.toggle('active', btn.dataset.pbNav === pbState.nav);
    });
    pbSyncTabInd(navEl, {
      variant: 'rail',
      activeSel: '.set-nav-item.active',
      keyAttr: 'data-pb-nav',
      animate: !!animate,
    });
  }

  function pbRenderActiveView(){
    const content = document.getElementById('pbContent');
    if(content){
      content.classList.remove('pb-view-in');
      void content.offsetWidth;
      content.classList.add('pb-view-in');
    }
    if(pbState.nav === 'rules') pbMountRules();
    else if(pbState.nav === 'tree') pbMountTree();
    else if(pbState.nav === 'lab') pbMountLab();
    else pbMountSources();
  }

  // ---------------- 1. Schema 源页（三子页签 + 拖拽导入） ----------------
  function pbUpdateCompileErrBanner(){
    const host = document.getElementById('pbErrBanner');
    if(!host) return;
    const errs = Array.isArray((pbState.status || {}).errors) ? pbState.status.errors : [];
    host.innerHTML = errs.length ? `<div class="pb-err-box pb-err-banner">${PB_ESC(errs.join('\n'))}</div>` : '';
  }

  function pbRenderPathList(kind){
    const list = kind === 'sources' ? (pbState.cfg.sources || []) : (pbState.cfg.importPaths || []);
    const containerId = kind === 'sources' ? 'pbSourcesList' : 'pbImportsList';
    const el = document.getElementById(containerId);
    if(!el) return;
    const emptyKey = kind === 'sources' ? 'pb.sources_empty' : 'pb.imports_empty';
    el.innerHTML = list.length ? list.map((p, idx) => `
      <div class="pb-path-item">
        <span class="pb-path-text" data-tip="${PB_ESC(p)}">${PB_ESC(p)}</span>
        <button class="qicon sm" type="button" data-pb-path-del="${kind}:${idx}" data-tip="${PB_ESC(PB_T('common.delete'))}">${PB_ICO('ic_close')}</button>
      </div>`).join('') : `<div class="pb-path-empty">${PB_ESC(PB_T(emptyKey))}</div>`;
    el.querySelectorAll('[data-pb-path-del]').forEach(btn => {
      btn.onclick = () => {
        const parts = btn.dataset.pbPathDel.split(':');
        const arr = parts[0] === 'sources' ? pbState.cfg.sources : pbState.cfg.importPaths;
        arr.splice(+parts[1], 1);
        pbSetDirty(true);
        pbRenderPathList(parts[0]);
      };
    });
  }

  function pbRenderDescList(){
    const el = document.getElementById('pbDescList');
    if(!el) return;
    const list = pbState.cfg.descriptors || [];
    el.innerHTML = list.length ? list.map((d, idx) => {
      const approxBytes = Math.floor(String(d.dataB64 || '').length * 3 / 4);
      return `<div class="pb-path-item">
        <span class="gp-badge src">desc</span>
        <span class="pb-path-text" data-tip="${PB_ESC(d.name)}">${PB_ESC(d.name)}</span>
        <span class="pb-cbar-meta">${PB_ESC(PB_FMT_BYTES(approxBytes))}</span>
        <button class="qicon sm" type="button" data-pb-desc-del="${idx}" data-tip="${PB_ESC(PB_T('common.delete'))}">${PB_ICO('ic_close')}</button>
      </div>`;
    }).join('') : `<div class="pb-path-empty">—</div>`;
    el.querySelectorAll('[data-pb-desc-del]').forEach(btn => {
      btn.onclick = () => {
        pbState.cfg.descriptors.splice(+btn.dataset.pbDescDel, 1);
        pbSetDirty(true);
        pbRenderDescList();
      };
    });
  }

  async function pbImportDroppedFiles(fileList){
    const files = Array.from(fileList || []);
    if(!files.length) return;
    let imported = 0;
    let rejected = 0;
    const maxDropBytes = 20 * 1024 * 1024;
    for(const f of files){
      const name = String(f.name || '');
      const low = name.toLowerCase();
      if(f.size > maxDropBytes){
        PB_TOAST(`${name}: file exceeds 20 MB limit`);
        rejected++;
        continue;
      }
      if(low.endsWith('.proto')){
        const text = await f.text();
        pbState.cfg.inline = pbState.cfg.inline || [];
        const hit = pbState.cfg.inline.findIndex(x => x && x.name === name);
        if(hit >= 0) pbState.cfg.inline[hit].content = text;
        else pbState.cfg.inline.push({ name, content: text });
        pbState.inlineIdx = hit >= 0 ? hit : pbState.cfg.inline.length - 1;
        imported++;
      } else if(low.endsWith('.desc') || low.endsWith('.binpb') || low.endsWith('.pb') || low.endsWith('.protoset')){
        const buf = await f.arrayBuffer();
        const dataB64 = pbArrayBufToBase64(buf);
        pbState.cfg.descriptors = pbState.cfg.descriptors || [];
        const hit = pbState.cfg.descriptors.findIndex(x => x && x.name === name);
        if(hit >= 0) pbState.cfg.descriptors[hit].dataB64 = dataB64;
        else pbState.cfg.descriptors.push({ name, dataB64 });
        imported++;
      } else {
        rejected++;
      }
    }
    if(imported > 0){
      pbSetDirty(true);
      PB_TOAST(PB_T('pb.drop_imported', { n: imported }));
      if(pbState.nav === 'sources') pbRenderSourcesBody();
    } else if(rejected > 0){
      PB_TOAST(PB_T('pb.drop_unsupported'));
    }
  }

  function pbRenderInlineArea(){
    const listEl = document.getElementById('pbInlineList');
    const editEl = document.getElementById('pbInlineEdit');
    if(!listEl || !editEl) return;
    const inlineList = pbState.cfg.inline || [];
    const curInline = (pbState.inlineIdx >= 0 && pbState.inlineIdx < inlineList.length) ? inlineList[pbState.inlineIdx] : null;
    listEl.innerHTML = inlineList.length ? inlineList.map((it, idx) => `
      <div class="pb-inline-row${idx === pbState.inlineIdx ? ' active' : ''}" data-pb-inl="${idx}">
        <span class="name">${PB_ESC(it.name || ('inline_' + (idx + 1) + '.proto'))}</span>
        <button class="qicon sm" type="button" data-pb-inl-del="${idx}" data-tip="${PB_ESC(PB_T('common.delete'))}">${PB_ICO('ic_close')}</button>
      </div>`).join('') : `<div class="pb-path-empty">—</div>`;
    listEl.querySelectorAll('[data-pb-inl]').forEach(row => {
      row.onclick = (e) => {
        if(e.target.closest('[data-pb-inl-del]')) return;
        pbSyncEditorsToState();
        pbState.inlineIdx = +row.dataset.pbInl;
        pbRenderInlineArea();
      };
    });
    listEl.querySelectorAll('[data-pb-inl-del]').forEach(btn => {
      btn.onclick = (e) => {
        e.stopPropagation();
        pbSyncEditorsToState();
        const idx = +btn.dataset.pbInlDel;
        pbState.cfg.inline.splice(idx, 1);
        pbState.inlineIdx = Math.min(pbState.inlineIdx, pbState.cfg.inline.length - 1);
        pbSetDirty(true);
        pbRenderInlineArea();
      };
    });
    editEl.innerHTML = curInline ? `
      <input class="finput mono" id="pbInlineName" value="${PB_ESC(curInline.name || '')}" placeholder="example.proto">
      <div class="gp-editor-host">
        <textarea id="pbInlineContent" spellcheck="false">${PB_ESC(curInline.content || '')}</textarea>
      </div>` : `<div class="gp-empty"><span>${PB_ESC(PB_T('pb.inline_new'))}</span></div>`;
    const inlName = editEl.querySelector('#pbInlineName');
    if(inlName){
      inlName.oninput = () => {
        if(pbState.cfg.inline[pbState.inlineIdx]){
          pbState.cfg.inline[pbState.inlineIdx].name = inlName.value;
          const nmEl = listEl.querySelector(`.pb-inline-row[data-pb-inl="${pbState.inlineIdx}"] .name`);
          if(nmEl) nmEl.textContent = inlName.value || ('inline_' + (pbState.inlineIdx + 1) + '.proto');
          pbSetDirty(true);
        }
      };
    }
    const inlContent = editEl.querySelector('#pbInlineContent');
    if(inlContent){
      pbAttachCM(inlContent, () => 'protobuf', v => {
        if(pbState.cfg.inline[pbState.inlineIdx]){
          pbState.cfg.inline[pbState.inlineIdx].content = v;
          pbSetDirty(true);
        }
      });
    }
  }

  function pbRenderReflList(){
    const el = document.getElementById('pbReflList');
    if(!el) return;
    if(!pbState.reflections.length){
      el.innerHTML = `<div class="gp-empty"><span>${PB_ESC(PB_T('pb.refl_empty'))}</span></div>`;
      return;
    }
    el.innerHTML = `<div class="pb-refl-list">${pbState.reflections.map(it => `
      <div class="pb-refl-row">
        <div class="info">
          <div>
            <b>${PB_ESC(it.target)}</b>
            <span class="gp-badge src">${PB_ESC(it.protocol)}</span>
            ${it.version ? `<span class="gp-badge src">${PB_ESC(it.version)}</span>` : ''}
          </div>
          <div class="meta">${PB_ESC((it.services || []).join(', ') || '-')} · ${it.fileCount || 0} files</div>
        </div>
        <button class="btn sm" type="button" data-pb-refl-refresh="${PB_ESC(it.target)}" data-pb-refl-proto="${PB_ESC(it.protocol)}">${PB_ICO('ui_refresh')}<span>${PB_ESC(PB_T('pb.refl_refresh'))}</span></button>
        <button class="btn sm danger" type="button" data-pb-refl-del="${PB_ESC(it.target)}">${PB_ESC(PB_T('common.delete'))}</button>
      </div>`).join('')}</div>`;
    el.querySelectorAll('[data-pb-refl-refresh]').forEach(btn => {
      btn.onclick = () => pbDoFetchRefl(btn.dataset.pbReflRefresh, btn.dataset.pbReflProto || 'grpc', btn);
    });
    el.querySelectorAll('[data-pb-refl-del]').forEach(btn => {
      btn.onclick = async () => {
        await pbFetchJSON('/api/proto/reflection/delete', { method: 'POST', body: { target: btn.dataset.pbReflDel } });
        await pbLoadAll();
        pbUpdateCompileErrBanner();
        pbRenderReflList();
      };
    });
  }

  async function pbDoFetchRefl(target, protocol, triggerBtn){
    if(!target){ PB_TOAST(PB_T('grpc.need_target')); return; }
    if(triggerBtn) triggerBtn.disabled = true;
    try{
      const res = await pbFetchJSON('/api/proto/reflection/fetch', {
        method: 'POST',
        body: { transport: Object.assign({}, pbState.reflForm, { target, protocol }) },
      }).catch(e => ({ ok: false, error: (e && e.message) || PB_T('pb.err_refl_failed') }));
      if(!res || !res.ok){ PB_TOAST((res && res.error) || PB_T('pb.err_refl_failed')); return; }
      PB_TOAST(PB_T('grpc.refl_ok', { target: res.item.target, n: (res.item.services || []).length }));
      await pbLoadAll();
      pbUpdateCompileErrBanner();
      pbRenderReflList();
    } finally {
      if(triggerBtn) triggerBtn.disabled = false;
    }
  }

  function pbRenderSourcesBody(){
    const content = document.getElementById('pbContent');
    if(!content) return;

    if(pbState.srcTab === 'inline'){
      content.innerHTML = `<div class="pb-inline-full">
        <div id="pbErrBanner"></div>
        <div class="pb-sec-head">
          <span class="pb-sec-title">${PB_ESC(PB_T('pb.inline_protos'))}</span>
          <span class="gp-spacer"></span>
          <button class="btn sm" type="button" id="pbInlineNewBtn">${PB_ICO('ic_action_add')}<span>${PB_ESC(PB_T('pb.inline_new'))}</span></button>
        </div>
        <div class="pb-inline-split">
          <div class="pb-inline-list" id="pbInlineList"></div>
          <div class="pb-inline-edit" id="pbInlineEdit"></div>
        </div>
      </div>`;
      pbUpdateCompileErrBanner();
      pbRenderInlineArea();
      const newBtn = content.querySelector('#pbInlineNewBtn');
      if(newBtn) newBtn.onclick = () => {
        pbSyncEditorsToState();
        pbState.cfg.inline = pbState.cfg.inline || [];
        pbState.cfg.inline.push({
          name: 'service_' + (pbState.cfg.inline.length + 1) + '.proto',
          content: 'syntax = "proto3";\npackage demo;\n\nmessage HelloRequest {\n  string name = 1;\n}\n',
        });
        pbState.inlineIdx = pbState.cfg.inline.length - 1;
        pbSetDirty(true);
        pbRenderInlineArea();
      };
      return;
    }

    if(pbState.srcTab === 'refl'){
      const refl = pbState.reflForm;
      content.innerHTML = `<div class="pb-scroll">
        <div id="pbErrBanner"></div>
        <section class="pb-section">
          <div class="pb-sec-head">
            <span class="pb-sec-title">${PB_ESC(PB_T('pb.refl_title'))}</span>
          </div>
          <div class="pb-refl-bar">
            <input class="finput pb-refl-target mono" id="pbReflTarget" placeholder="${PB_ESC(PB_T('grpc.target_ph'))}" value="${PB_ESC(refl.target)}">
            <select data-qsel id="pbReflProto" class="pb-cbar-sel">
              <option value="grpc"${refl.protocol === 'grpc' ? ' selected' : ''}>${PB_ESC(PB_T('grpc.proto_tls'))}</option>
              <option value="grpc-h2c"${refl.protocol === 'grpc-h2c' ? ' selected' : ''}>${PB_ESC(PB_T('grpc.proto_h2c'))}</option>
            </select>
            <label class="pb-refl-chk"><input type="checkbox" id="pbReflInsecure"${refl.insecureSkipVerify ? ' checked' : ''}><span>${PB_ESC(PB_T('grpc.opt_insecure'))}</span></label>
            <label class="pb-refl-chk"><input type="checkbox" id="pbReflProxy"${refl.useLocalProxy ? ' checked' : ''}><span>${PB_ESC(PB_T('grpc.opt_proxy'))}</span></label>
            <button class="btn sm primary" type="button" id="pbReflFetchBtn">${PB_ICO('ui_refresh')}<span>${PB_ESC(PB_T('pb.refl_fetch'))}</span></button>
          </div>
          <div id="pbReflList"></div>
        </section>
      </div>`;
      if(typeof qsEnhance === 'function') qsEnhance(content);
      pbUpdateCompileErrBanner();
      pbRenderReflList();
      const rt = content.querySelector('#pbReflTarget');
      const rp = content.querySelector('#pbReflProto');
      const ri = content.querySelector('#pbReflInsecure');
      const rx = content.querySelector('#pbReflProxy');
      if(rt) rt.oninput = () => { pbState.reflForm.target = rt.value; };
      if(rp) rp.onchange = () => { pbState.reflForm.protocol = rp.value; };
      if(ri) ri.onchange = () => { pbState.reflForm.insecureSkipVerify = ri.checked; };
      if(rx) rx.onchange = () => { pbState.reflForm.useLocalProxy = rx.checked; };
      const rfBtn = content.querySelector('#pbReflFetchBtn');
      if(rfBtn) rfBtn.onclick = () => pbDoFetchRefl(pbState.reflForm.target.trim(), pbState.reflForm.protocol, rfBtn);
      return;
    }

    // srcTab === 'local'
    content.innerHTML = `<div class="pb-scroll">
      <div id="pbErrBanner"></div>
      <section class="pb-section">
        <div class="pb-dropzone" id="pbDropZone">
          ${PB_ICO('ic_action_import')}
          <span>${PB_ESC(PB_T('pb.drop_hint'))}</span>
          <input type="file" id="pbDropFileIn" multiple accept=".proto,.desc,.binpb,.pb,.protoset" hidden>
        </div>
      </section>
      <section class="pb-section">
        <div class="pb-path-grid">
          <div class="pb-path-col">
            <div class="pb-sec-head">
              <span class="pb-sec-title">${PB_ESC(PB_T('pb.local_sources'))}</span>
              <span class="gp-spacer"></span>
              ${pbState.nativeDialogs ? `<button class="btn sm" type="button" id="pbAddFileBtn">${PB_ESC(PB_T('pb.pick_file_ext'))}</button>
              <button class="btn sm" type="button" id="pbAddDirBtn">${PB_ESC(PB_T('pb.pick_dir'))}</button>` : ''}
            </div>
            <div class="pb-path-add">
              <input class="finput mono" id="pbSrcInput" placeholder="${PB_ESC(PB_T('pb.path_placeholder'))}">
              <button class="btn sm" type="button" id="pbSrcAddBtn">${PB_ESC(PB_T('fx.add'))}</button>
            </div>
            <div class="pb-path-list" id="pbSourcesList"></div>
          </div>
          <div class="pb-path-col">
            <div class="pb-sec-head">
              <span class="pb-sec-title">${PB_ESC(PB_T('pb.import_paths'))}</span>
              <span class="gp-spacer"></span>
              ${pbState.nativeDialogs ? `<button class="btn sm" type="button" id="pbAddImpBtn">${PB_ESC(PB_T('pb.pick_dir'))}</button>` : ''}
            </div>
            <div class="pb-path-add">
              <input class="finput mono" id="pbImpInput" placeholder="${PB_ESC(PB_T('pb.import_placeholder'))}">
              <button class="btn sm" type="button" id="pbImpAddBtn">${PB_ESC(PB_T('fx.add'))}</button>
            </div>
            <div class="pb-path-list" id="pbImportsList"></div>
          </div>
        </div>
      </section>
      <section class="pb-section">
        <div class="pb-sec-head">
          <span class="pb-sec-title">${PB_ESC(PB_T('pb.inline_descs'))}</span>
        </div>
        <div class="pb-path-list" id="pbDescList"></div>
      </section>
    </div>`;

    pbUpdateCompileErrBanner();
    pbRenderPathList('sources');
    pbRenderPathList('imports');
    pbRenderDescList();

    const dz = content.querySelector('#pbDropZone');
    const fi = content.querySelector('#pbDropFileIn');
    if(dz && fi){
      dz.onclick = () => fi.click();
      fi.onchange = async () => {
        await pbImportDroppedFiles(fi.files);
        fi.value = '';
      };
      dz.ondragover = (e) => { e.preventDefault(); dz.classList.add('over'); };
      dz.ondragleave = () => { dz.classList.remove('over'); };
      dz.ondrop = async (e) => {
        e.preventDefault();
        dz.classList.remove('over');
        if(e.dataTransfer && e.dataTransfer.files) await pbImportDroppedFiles(e.dataTransfer.files);
      };
    }

    const addPath = (kind, inputEl) => {
      const val = inputEl ? inputEl.value.trim() : '';
      if(!val) return;
      const arr = kind === 'sources' ? pbState.cfg.sources : pbState.cfg.importPaths;
      if(!arr.includes(val)){
        arr.push(val);
        pbSetDirty(true);
        pbRenderPathList(kind);
      }
      if(inputEl) inputEl.value = '';
    };
    const srcIn = content.querySelector('#pbSrcInput');
    const impIn = content.querySelector('#pbImpInput');
    content.querySelector('#pbSrcAddBtn').onclick = () => addPath('sources', srcIn);
    content.querySelector('#pbImpAddBtn').onclick = () => addPath('imports', impIn);
    if(srcIn) srcIn.addEventListener('keydown', e => { if(e.key === 'Enter'){ e.preventDefault(); addPath('sources', srcIn); } });
    if(impIn) impIn.addEventListener('keydown', e => { if(e.key === 'Enter'){ e.preventDefault(); addPath('imports', impIn); } });

    const addF = content.querySelector('#pbAddFileBtn');
    if(addF) addF.onclick = async () => {
      const p = await pbPickPath('file', ['proto', 'desc', 'binpb', 'pb', 'protoset']);
      if(p && !pbState.cfg.sources.includes(p)){ pbState.cfg.sources.push(p); pbSetDirty(true); pbRenderPathList('sources'); }
    };
    const addD = content.querySelector('#pbAddDirBtn');
    if(addD) addD.onclick = async () => {
      const p = await pbPickPath('dir');
      if(p && !pbState.cfg.sources.includes(p)){ pbState.cfg.sources.push(p); pbSetDirty(true); pbRenderPathList('sources'); }
    };
    const addImp = content.querySelector('#pbAddImpBtn');
    if(addImp) addImp.onclick = async () => {
      const p = await pbPickPath('dir');
      if(p && !pbState.cfg.importPaths.includes(p)){ pbState.cfg.importPaths.push(p); pbSetDirty(true); pbRenderPathList('imports'); }
    };
  }

  function pbMountSources(){
    const cbar = document.getElementById('pbCbar');
    if(!cbar) return;
    cbar.innerHTML = `
      <div class="qseg pb-src-seg" id="pbSrcSeg">
        <button class="qseg-btn${pbState.srcTab === 'local' ? ' on' : ''}" type="button" data-pb-src-tab="local">${PB_ESC(PB_T('pb.src_tab_local'))}</button>
        <button class="qseg-btn${pbState.srcTab === 'inline' ? ' on' : ''}" type="button" data-pb-src-tab="inline">${PB_ESC(PB_T('pb.src_tab_inline'))}</button>
        <button class="qseg-btn${pbState.srcTab === 'refl' ? ' on' : ''}" type="button" data-pb-src-tab="refl">${PB_ESC(PB_T('pb.src_tab_refl'))}</button>
      </div>
      <span class="gp-badge dirty" id="pbDirtyPill"${pbState.dirty ? '' : ' hidden'}>${PB_ESC(PB_T('pb.unsaved_hint'))}</span>
      <span class="csp"></span>
      <button class="btn primary" type="button" id="pbSaveBtn">${PB_ICO('ic_action_save')}<span>${PB_ESC(PB_T('pb.save_compile'))}</span><span class="gp-dot" id="pbDirtyDot"${pbState.dirty ? '' : ' hidden'}></span></button>`;

    const seg = cbar.querySelector('#pbSrcSeg');
    if(seg){
      pbSyncTabInd(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-pb-src-tab', animate: false });
      seg.querySelectorAll('[data-pb-src-tab]').forEach(btn => {
        btn.onclick = () => {
          if(pbState.srcTab === btn.dataset.pbSrcTab) return;
          pbSyncEditorsToState();
          pbState.srcTab = btn.dataset.pbSrcTab;
          seg.querySelectorAll('[data-pb-src-tab]').forEach(x => x.classList.toggle('on', x.dataset.pbSrcTab === pbState.srcTab));
          pbSyncTabInd(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-pb-src-tab', animate: true });
          pbRenderSourcesBody();
        };
      });
    }
    cbar.querySelector('#pbSaveBtn').onclick = () => pbSaveConfig(false);
    pbRenderSourcesBody();
  }

  // ---------------- 2. 绑定规则页 (QLIST) ----------------
  function pbRenderRulesBody(){
    const tbody = document.getElementById('pbRulesTbody');
    const emptyEl = document.getElementById('pbRulesEmpty');
    const footEl = document.getElementById('pbRulesFoot');
    if(!tbody) return;
    const all = pbState.cfg.rules || [];
    const q = pbState.ruleFilter.trim().toLowerCase();
    const filtered = all
      .map((r, i) => ({ r, i }))
      .filter(({ r }) => !q || ((r.hostPattern || '') + ' ' + (r.pathPattern || '') + ' ' + (r.reqMessage || '') + ' ' + (r.respMessage || '')).toLowerCase().includes(q));
    const enabledCount = all.filter(r => r.enabled).length;
    if(footEl){
      footEl.innerHTML = `<span>${PB_ESC(PB_T('pb.rules_count', { n: all.length, on: enabledCount }))}</span><span class="sp"></span>`;
    }
    if(!filtered.length){
      tbody.innerHTML = '';
      if(emptyEl) emptyEl.classList.add('show');
      return;
    }
    if(emptyEl) emptyEl.classList.remove('show');
    tbody.innerHTML = filtered.map(({ r, i }) => `
      <tr class="${r.enabled ? '' : 'off'}${pbState.selectedRuleIdx === i ? ' sel' : ''}" data-pb-rule-row="${i}">
        <td class="qlist-chk"><input type="checkbox" data-pb-rule-toggle="${i}"${r.enabled ? ' checked' : ''}></td>
        <td class="mono">${PB_ESC(r.hostPattern || '*')}</td>
        <td class="mono">${PB_ESC(r.pathPattern || '*')}</td>
        <td class="mono">${PB_ESC(r.reqMessage || '-')}</td>
        <td class="mono">${PB_ESC(r.respMessage || '-')}</td>
        <td class="qlist-pin-right">
          <button class="qlist-act-btn" type="button" data-pb-rule-edit="${i}">${PB_ESC(PB_T('fx.edit'))}</button>
          <button class="qlist-act-btn danger" type="button" data-pb-rule-del="${i}">${PB_ESC(PB_T('common.delete'))}</button>
        </td>
      </tr>`).join('');

    const delRule = async (idx) => {
      const ok = (typeof openConfirm === 'function')
        ? await openConfirm({ text: PB_T('common.delete') + '?', okText: PB_T('common.delete'), okVariant: 'danger' })
        : true;
      if(!ok) return;
      pbState.cfg.rules.splice(idx, 1);
      if(pbState.selectedRuleIdx === idx) pbState.selectedRuleIdx = -1;
      await pbSaveConfig(false);
    };

    tbody.querySelectorAll('[data-pb-rule-row]').forEach(tr => {
      const idx = +tr.dataset.pbRuleRow;
      tr.onclick = (e) => {
        if(e.target.closest('button, input')) return;
        tbody.classList.remove('sel-dimmed');
        pbState.selectedRuleIdx = idx;
        tbody.querySelectorAll('tr').forEach(x => x.classList.toggle('sel', +x.dataset.pbRuleRow === idx));
      };
      tr.ondblclick = (e) => {
        if(e.target.closest('button, input')) return;
        pbOpenRuleDialog(idx);
      };
      tr.oncontextmenu = (e) => {
        e.preventDefault();
        tbody.classList.remove('sel-dimmed');
        pbState.selectedRuleIdx = idx;
        tbody.querySelectorAll('tr').forEach(x => x.classList.toggle('sel', +x.dataset.pbRuleRow === idx));
        const r = pbState.cfg.rules[idx];
        pbOpenCtxMenu(e.clientX, e.clientY, [
          { label: PB_T('fx.edit'), icon: 'ui_edit', act: () => pbOpenRuleDialog(idx) },
          {
            label: r && r.enabled ? PB_T('rule.disable') : PB_T('rule.enable'),
            icon: r && r.enabled ? 'ui_pause' : 'ui_play',
            act: async () => { if(r){ r.enabled = !r.enabled; await pbSaveConfig(true); } },
          },
          { sep: true },
          { label: PB_T('common.delete'), icon: 'ic_action_delete', danger: true, act: () => delRule(idx) },
        ]);
      };
    });
    tbody.querySelectorAll('[data-pb-rule-toggle]').forEach(cb => {
      cb.onchange = async () => {
        const i = +cb.dataset.pbRuleToggle;
        if(pbState.cfg.rules[i]) pbState.cfg.rules[i].enabled = cb.checked;
        await pbSaveConfig(true);
      };
    });
    tbody.querySelectorAll('[data-pb-rule-edit]').forEach(btn => {
      btn.onclick = () => pbOpenRuleDialog(+btn.dataset.pbRuleEdit);
    });
    tbody.querySelectorAll('[data-pb-rule-del]').forEach(btn => {
      btn.onclick = () => delRule(+btn.dataset.pbRuleDel);
    });
  }

  function pbMountRules(){
    const cbar = document.getElementById('pbCbar');
    const content = document.getElementById('pbContent');
    if(!cbar || !content) return;
    cbar.innerHTML = `
      <div class="csearch">
        ${PB_ICO('ui_search')}
        <input id="pbRuleSearch" placeholder="${PB_ESC(PB_T('pb.rules_search_ph'))}" value="${PB_ESC(pbState.ruleFilter)}">
        <button class="qicon sm" type="button" id="pbRuleSearchClr" data-tip="${PB_ESC(PB_T('common.clear_search'))}"${pbState.ruleFilter ? '' : ' hidden'}>${PB_ICO('ic_close')}</button>
      </div>
      <span class="csp"></span>
      <button class="btn primary" type="button" id="pbRuleAddBtn">${PB_ICO('ic_action_add')}<span>${PB_ESC(PB_T('pb.rule_add'))}</span></button>`;
    content.innerHTML = `<div class="qlist">
      <div class="qlist-wrap" id="pbRulesWrap">
        <table class="qlist-table pb-qlist-table">
          <thead><tr>
            <th class="qlist-chk pb-col-on"></th>
            <th class="pb-col-host">${PB_ESC(PB_T('pb.rule_host'))}</th>
            <th class="pb-col-path">${PB_ESC(PB_T('pb.rule_path'))}</th>
            <th>${PB_ESC(PB_T('pb.rule_req_msg'))}</th>
            <th>${PB_ESC(PB_T('pb.rule_resp_msg'))}</th>
            <th class="qlist-pin-right pb-col-act"></th>
          </tr></thead>
          <tbody id="pbRulesTbody"></tbody>
        </table>
        <div class="qlist-empty" id="pbRulesEmpty">${PB_ESC(PB_T('pb.rule_empty'))}</div>
      </div>
      <div class="qlist-foot" id="pbRulesFoot"></div>
    </div>`;

    const srch = cbar.querySelector('#pbRuleSearch');
    const clr = cbar.querySelector('#pbRuleSearchClr');
    if(srch){
      srch.oninput = () => {
        pbState.ruleFilter = srch.value;
        if(clr) clr.hidden = !srch.value;
        pbRenderRulesBody();
      };
    }
    if(clr){
      clr.onclick = () => {
        pbState.ruleFilter = '';
        if(srch){ srch.value = ''; srch.focus(); }
        clr.hidden = true;
        pbRenderRulesBody();
      };
    }
    cbar.querySelector('#pbRuleAddBtn').onclick = () => pbOpenRuleDialog(-1);
    const wrap = content.querySelector('#pbRulesWrap');
    if(wrap){
      wrap.onmousedown = (e) => {
        if(!e.target.closest('tr[data-pb-rule-row]')){
          const tb = document.getElementById('pbRulesTbody');
          if(tb) tb.classList.add('sel-dimmed');
        }
      };
    }
    pbRenderRulesBody();
  }

  // ---------------- 3. 结构浏览页（可点击下钻 + 返回 + 快捷联动） ----------------
  function pbHasMessage(name){
    return !!(name && (pbState.tree.messages || []).some(m => m.fullName === name));
  }

  function pbJumpToNode(kind, key, pushHistory){
    if(pushHistory && pbState.selectedKind && pbState.selectedKey &&
      (pbState.selectedKind !== kind || pbState.selectedKey !== key)){
      pbState.explorerStack.push({ kind: pbState.selectedKind, key: pbState.selectedKey });
      if(pbState.explorerStack.length > 20) pbState.explorerStack.shift();
    }
    pbState.selectedKind = kind;
    pbState.selectedKey = key;
    pbState.sampleText = '';
    const listEl = document.getElementById('pbTreeList');
    if(listEl){
      listEl.querySelectorAll('[data-pb-tree-kind]').forEach(x => {
        const hit = x.dataset.pbTreeKind === kind && x.dataset.pbTreeKey === key;
        x.classList.toggle('active', hit);
        if(hit) x.scrollIntoView({ block: 'nearest' });
      });
    }
    pbRenderTreeDetail();
  }

  function pbFieldTypeHTML(f){
    if(f.isMap && f.mapValue && pbHasMessage(f.mapValue)){
      return `map&lt;${PB_ESC(f.mapKey || 'string')}, <button class="pb-type-link" type="button" data-pb-jump-msg="${PB_ESC(f.mapValue)}">${PB_ESC(f.mapValue)}</button>&gt;`;
    }
    if(pbHasMessage(f.type)){
      return `<button class="pb-type-link" type="button" data-pb-jump-msg="${PB_ESC(f.type)}">${PB_ESC(f.type)}</button>`;
    }
    return PB_ESC(f.type);
  }

  function pbRenderTreeList(){
    const listEl = document.getElementById('pbTreeList');
    if(!listEl) return;
    const q = pbState.explorerFilter.trim().toLowerCase();
    const svcs = (pbState.tree.services || []).filter(s =>
      !q || s.fullName.toLowerCase().includes(q) || (s.methods || []).some(m => m.fullPath.toLowerCase().includes(q)));
    const msgs = (pbState.tree.messages || []).filter(m => !q || m.fullName.toLowerCase().includes(q));
    if(!svcs.length && !msgs.length){
      listEl.innerHTML = `<div class="gp-empty"><span class="gp-empty-ico">${PB_ICO('ic_page_empty')}</span><span>${PB_ESC(PB_T('pb.tree_empty'))}</span></div>`;
      return;
    }
    listEl.innerHTML = `
      ${svcs.map(s => {
        const collapsed = !q && pbState.collapsedSvcs.has(s.fullName);
        const methods = (s.methods || []).filter(m => !q || m.fullPath.toLowerCase().includes(q));
        return `<div class="grpc-svc-group">
          <div class="grpc-svc-head" data-pb-svc-toggle="${PB_ESC(s.fullName)}">
            <span class="gp-caret${collapsed ? ' closed' : ''}">${PB_ICO('ui_chevron_down')}</span>
            <span class="grpc-svc-name">${PB_ESC(s.fullName)}</span>
            <span class="gp-badge src">${PB_ESC(s.source || 'local')}</span>
          </div>
          <div class="grpc-svc-body"${collapsed ? ' hidden' : ''}>
            ${methods.map(m => `
              <div class="pb-tree-item${pbState.selectedKind === 'method' && pbState.selectedKey === m.fullPath ? ' active' : ''}" data-pb-tree-kind="method" data-pb-tree-key="${PB_ESC(m.fullPath)}">
                <span class="gp-badge ${PB_ESC(m.callType)}">${PB_ESC(CALL_BADGE[m.callType] || 'U')}</span>
                <span class="nm">${PB_ESC(m.method)}</span>
              </div>`).join('')}
          </div>
        </div>`;
      }).join('')}
      ${msgs.length ? `<div class="grpc-svc-head mt"><span class="grpc-svc-name">Messages (${msgs.length})</span></div>` : ''}
      ${msgs.map(m => `
        <div class="pb-tree-item root${pbState.selectedKind === 'message' && pbState.selectedKey === m.fullName ? ' active' : ''}" data-pb-tree-kind="message" data-pb-tree-key="${PB_ESC(m.fullName)}">
          <span class="nm mono">${PB_ESC(m.fullName)}</span>
        </div>`).join('')}`;

    listEl.querySelectorAll('[data-pb-svc-toggle]').forEach(head => {
      head.onclick = () => {
        const nm = head.dataset.pbSvcToggle;
        const body = head.nextElementSibling;
        const caret = head.querySelector('.gp-caret');
        const willCollapse = !pbState.collapsedSvcs.has(nm);
        if(willCollapse) pbState.collapsedSvcs.add(nm);
        else pbState.collapsedSvcs.delete(nm);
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
    listEl.querySelectorAll('[data-pb-tree-kind]').forEach(el => {
      el.onclick = () => {
        pbState.explorerStack = [];
        pbJumpToNode(el.dataset.pbTreeKind, el.dataset.pbTreeKey, false);
      };
    });
  }

  function pbRenderTreeDetail(){
    const host = document.getElementById('pbExpDetail');
    if(!host) return;
    const backBtnHTML = pbState.explorerStack.length
      ? `<button class="btn sm" type="button" id="pbExpBackBtn">${PB_ESC(PB_T('pb.nav_back'))}</button>`
      : '';

    if(pbState.selectedKind === 'method'){
      for(const s of (pbState.tree.services || [])){
        const m = (s.methods || []).find(x => x.fullPath === pbState.selectedKey);
        if(m){
          const inHTML = pbHasMessage(m.input)
            ? `<button class="pb-io-link" type="button" data-pb-jump-msg="${PB_ESC(m.input)}">${PB_ESC(m.input)}</button>`
            : `<span class="mono">${PB_ESC(m.input)}</span>`;
          const outHTML = pbHasMessage(m.output)
            ? `<button class="pb-io-link" type="button" data-pb-jump-msg="${PB_ESC(m.output)}">${PB_ESC(m.output)}</button>`
            : `<span class="mono">${PB_ESC(m.output)}</span>`;
          host.innerHTML = `
            <div class="pb-exp-head">
              ${backBtnHTML}
              <span class="gp-badge ${PB_ESC(m.callType)}">${PB_ESC(m.callType)}</span>
              <span class="pb-exp-name">${PB_ESC(m.fullPath)}</span>
              <span class="gp-badge src">${PB_ESC(m.source || 'local')}</span>
              <span class="gp-spacer"></span>
              <button class="btn sm" type="button" id="pbCopyKeyBtn">${PB_ICO('ic_action_copy')}<span>${PB_ESC(PB_T('pb.copy_name'))}</span></button>
              <button class="btn sm" type="button" id="pbBindRuleBtn">${PB_ESC(PB_T('pb.create_rule'))}</button>
              <button class="btn sm primary" type="button" id="pbDebugInGrpcBtn">${PB_ICO('ic_action_send')}<span>${PB_ESC(PB_T('pb.open_in_grpc'))}</span></button>
            </div>
            <div class="pb-exp-io">
              <span>Input: ${inHTML}</span>
              <span>Output: ${outHTML}</span>
            </div>`;
          const bk = host.querySelector('#pbExpBackBtn');
          if(bk) bk.onclick = () => {
            const prev = pbState.explorerStack.pop();
            if(prev) pbJumpToNode(prev.kind, prev.key, false);
          };
          host.querySelectorAll('[data-pb-jump-msg]').forEach(btn => {
            btn.onclick = () => pbJumpToNode('message', btn.dataset.pbJumpMsg, true);
          });
          host.querySelector('#pbCopyKeyBtn').onclick = () => pbCopy(m.fullPath, m.method);
          host.querySelector('#pbBindRuleBtn').onclick = () => pbOpenRuleDialog(-1, {
            pathPattern: m.fullPath,
            reqMessage: m.input,
            respMessage: m.output,
          });
          host.querySelector('#pbDebugInGrpcBtn').onclick = () => {
            if(typeof window.openGrpcWithIntent === 'function'){
              const intent = {
                fullPath: m.fullPath,
                callType: m.callType,
                reqMessage: m.input,
                respMessage: m.output,
                newTab: true,
                autoSample: true,
              };
              if(m.source && String(m.source).startsWith('reflection:')){
                intent.target = String(m.source).slice('reflection:'.length).trim();
              }
              window.openGrpcWithIntent(intent);
            }
          };
          return;
        }
      }
    } else if(pbState.selectedKind === 'message'){
      const msg = (pbState.tree.messages || []).find(x => x.fullName === pbState.selectedKey);
      if(msg){
        host.innerHTML = `
          <div class="pb-exp-head">
            ${backBtnHTML}
            <span class="pb-exp-name">${PB_ESC(msg.fullName)}</span>
            <span class="gp-badge src">${PB_ESC(msg.source || 'local')}</span>
            <span class="gp-spacer"></span>
            <button class="btn sm" type="button" id="pbCopyKeyBtn">${PB_ICO('ic_action_copy')}<span>${PB_ESC(PB_T('pb.copy_name'))}</span></button>
            <button class="btn sm" type="button" id="pbOpenLabBtn">${PB_ESC(PB_T('pb.open_in_lab'))}</button>
            <button class="btn sm" type="button" id="pbBindRuleBtn">${PB_ESC(PB_T('pb.create_rule'))}</button>
            <button class="btn sm primary" type="button" id="pbGenSampleBtn">${PB_ESC(PB_T('pb.gen_sample'))}</button>
          </div>
          <div class="qlist-dlg-wrap">
            <table class="qlist-table pb-qlist-table">
              <thead><tr>
                <th class="pb-col-num">${PB_ESC(PB_T('pb.field_num'))}</th>
                <th>${PB_ESC(PB_T('pb.field_name'))}</th>
                <th>${PB_ESC(PB_T('pb.field_type'))}</th>
                <th>${PB_ESC(PB_T('pb.field_attr'))}</th>
              </tr></thead>
              <tbody>
                ${(msg.fields || []).map(f => `<tr>
                  <td class="mono gp-num">${f.number}</td>
                  <td class="mono">${PB_ESC(f.name)}</td>
                  <td class="mono">${pbFieldTypeHTML(f)}</td>
                  <td>${PB_ESC([f.cardinality !== 'optional' ? f.cardinality : '', f.oneof ? ('oneof ' + f.oneof) : '', f.enumValues ? f.enumValues.join('|') : ''].filter(Boolean).join(' · ') || '-')}</td>
                </tr>`).join('')}
              </tbody>
            </table>
          </div>
          <div id="pbSampleHost">${pbState.sampleText ? `
            <div class="pb-sec-head">
              <span class="pb-sec-title">JSON</span>
              <span class="gp-spacer"></span>
              <button class="btn sm" type="button" id="pbCopySampleBtn">${PB_ICO('ic_action_copy')}<span>${PB_ESC(PB_T('common.copy'))}</span></button>
            </div>
            <pre class="pb-exp-code">${pbHighlightJSON(pbState.sampleText)}</pre>` : ''}</div>`;
        const bk = host.querySelector('#pbExpBackBtn');
        if(bk) bk.onclick = () => {
          const prev = pbState.explorerStack.pop();
          if(prev) pbJumpToNode(prev.kind, prev.key, false);
        };
        host.querySelectorAll('[data-pb-jump-msg]').forEach(btn => {
          btn.onclick = () => pbJumpToNode('message', btn.dataset.pbJumpMsg, true);
        });
        host.querySelector('#pbCopyKeyBtn').onclick = () => pbCopy(msg.fullName, msg.fullName);
        host.querySelector('#pbBindRuleBtn').onclick = () => pbOpenRuleDialog(-1, { respMessage: msg.fullName });
        host.querySelector('#pbOpenLabBtn').onclick = async () => {
          const seq = ++pbState.sampleReqSeq;
          pbState.lab.message = msg.fullName;
          pbState.lab.dir = 'enc';
          pbState.lab.input = '{}';
          const res = await pbFetchJSON('/api/proto/sample', { method: 'POST', body: { message: msg.fullName } }).catch(() => ({}));
          if(seq !== pbState.sampleReqSeq) return;
          if(res && res.ok) pbState.lab.input = res.sample || '{}';
          pbState.nav = 'lab';
          pbUpdateNavUI(true);
          pbRenderActiveView();
        };
        host.querySelector('#pbGenSampleBtn').onclick = async () => {
          const seq = ++pbState.sampleReqSeq;
          const res = await pbFetchJSON('/api/proto/sample', { method: 'POST', body: { message: msg.fullName } }).catch(() => ({}));
          if(seq !== pbState.sampleReqSeq) return;
          if(res && res.ok){
            pbState.sampleText = res.sample;
            pbRenderTreeDetail();
          } else {
            PB_TOAST((res && res.error) || PB_T('pb.err_encode_failed'));
          }
        };
        const cpSmp = host.querySelector('#pbCopySampleBtn');
        if(cpSmp) cpSmp.onclick = () => pbCopy(pbState.sampleText, 'JSON');
        return;
      }
    }
    host.innerHTML = `<div class="gp-empty"><span class="gp-empty-ico">${PB_ICO('ic_tab_collection')}</span><span>${PB_ESC(PB_T('pb.tree_select_hint'))}</span></div>`;
  }

  function pbMountTree(){
    const cbar = document.getElementById('pbCbar');
    const content = document.getElementById('pbContent');
    if(!cbar || !content) return;
    cbar.innerHTML = `
      <div class="csearch">
        ${PB_ICO('ui_search')}
        <input id="pbTreeFilter" placeholder="${PB_ESC(PB_T('pb.explorer_filter'))}" value="${PB_ESC(pbState.explorerFilter)}">
        <button class="qicon sm" type="button" id="pbTreeFilterClr" data-tip="${PB_ESC(PB_T('common.clear_search'))}"${pbState.explorerFilter ? '' : ' hidden'}>${PB_ICO('ic_close')}</button>
      </div>
      <button class="qicon sm" type="button" id="pbTreeExpAll" data-tip="${PB_ESC(PB_T('grpc.expand_all'))}">${PB_ICO('ic_action_folder_expand_all')}</button>
      <button class="qicon sm" type="button" id="pbTreeColAll" data-tip="${PB_ESC(PB_T('grpc.collapse_all'))}">${PB_ICO('ic_action_folder_collapse_all')}</button>
      <span class="csp"></span>
      <span class="pb-cbar-meta">${PB_ESC(PB_T('pb.status_summary', { files: pbState.status.fileCount || 0, msgs: (pbState.tree.messages || []).length, methods: (pbState.status.methods || []).length }))}</span>`;
    content.innerHTML = `<div class="pb-explorer">
      <div class="pb-explorer-left" id="pbTreeLeft">
        <div class="grpc-side-list" id="pbTreeList"></div>
      </div>
      <div class="gp-split-v" id="pbTreeSplit"></div>
      <div class="pb-explorer-right" id="pbExpDetail"></div>
    </div>`;

    const left = content.querySelector('#pbTreeLeft');
    const split = content.querySelector('#pbTreeSplit');
    if(left) left.style.width = pbState.treeW + 'px';
    if(split && left){
      split.onmousedown = (e) => {
        e.preventDefault();
        const startX = e.clientX;
        const startW = left.getBoundingClientRect().width;
        split.classList.add('drag');
        document.body.classList.add('col-resizing');
        const onMove = (ev) => {
          pbState.treeW = Math.round(clamp(startW + (ev.clientX - startX), 200, 460));
          left.style.width = pbState.treeW + 'px';
        };
        const onUp = () => {
          split.classList.remove('drag');
          document.body.classList.remove('col-resizing');
          lsSet(LS_TREE_W, pbState.treeW);
          document.removeEventListener('mousemove', onMove);
          document.removeEventListener('mouseup', onUp);
        };
        document.addEventListener('mousemove', onMove);
        document.addEventListener('mouseup', onUp);
      };
    }

    const flt = cbar.querySelector('#pbTreeFilter');
    const clr = cbar.querySelector('#pbTreeFilterClr');
    if(flt) flt.oninput = () => {
      pbState.explorerFilter = flt.value;
      if(clr) clr.hidden = !flt.value;
      pbRenderTreeList();
    };
    if(clr) clr.onclick = () => {
      pbState.explorerFilter = '';
      if(flt){ flt.value = ''; flt.focus(); }
      clr.hidden = true;
      pbRenderTreeList();
    };
    cbar.querySelector('#pbTreeExpAll').onclick = () => {
      pbState.collapsedSvcs.clear();
      pbRenderTreeList();
    };
    cbar.querySelector('#pbTreeColAll').onclick = () => {
      (pbState.tree.services || []).forEach(s => pbState.collapsedSvcs.add(s.fullName));
      pbRenderTreeList();
    };
    pbRenderTreeList();
    pbRenderTreeDetail();
  }

  // ---------------- 4. 编解码实验室（零闪烁原地刷新 + 智能识别） ----------------
  async function pbRunLab(){
    pbSyncEditorsToState();
    const seq = ++pbState.labReqSeq;
    const lab = pbState.lab;
    lab.error = '';
    lab.warning = '';
    lab.trailers = [];
    lab.frames = [];
    lab.matchedBy = '';
    lab.outputIsJson = false;
    if(lab.dir === 'enc'){
      if(!lab.message){
        lab.error = PB_T('pb.err_select_msg');
        pbUpdateLabOutput();
        return;
      }
      const res = await pbFetchJSON('/api/proto/encode', {
        method: 'POST',
        body: {
          message: lab.message,
          json: lab.input || '{}',
          format: lab.format,
          grpcEncoding: lab.compression,
        },
      }).catch(e => ({ ok: false, error: (e && e.message) || PB_T('pb.err_encode_failed') }));
      if(seq !== pbState.labReqSeq) return;
      if(!res || !res.ok){
        lab.error = (res && res.error) || PB_T('pb.err_encode_failed');
      } else if(lab.format === 'grpc-web-text'){
        lab.output = res.rawText || '';
      } else {
        lab.output = lab.encoding === 'b64' ? (res.rawB64 || '') : (res.rawHex || '');
      }
    } else {
      const payload = {
        format: lab.format,
        grpcEncoding: lab.compression,
        message: lab.message || '',
      };
      if(lab.format === 'grpc-web-text') payload.rawText = lab.input || '';
      else if(lab.encoding === 'b64') payload.rawB64 = lab.input || '';
      else payload.rawHex = lab.input || '';
      const res = await pbFetchJSON('/api/proto/decode', {
        method: 'POST',
        body: payload,
      }).catch(e => ({ ok: false, error: (e && e.message) || PB_T('pb.err_decode_failed') }));
      if(seq !== pbState.labReqSeq) return;
      if(!res || !res.ok){
        lab.error = (res && res.error) || PB_T('pb.err_decode_failed');
        lab.output = '';
      } else {
        lab.matchedBy = res.matchedBy || '';
        lab.warning = res.warning || '';
        lab.trailers = Array.isArray(res.trailers) ? res.trailers : [];
        lab.frames = Array.isArray(res.frames) ? res.frames : [];
        const outArr = lab.frames.map(fr => ({
          index: (fr.index || 0) + 1,
          compressed: !!fr.compressed,
          messageType: fr.messageType || undefined,
          data: (fr.json !== undefined && fr.json !== null) ? fr.json : fr.wire,
          error: fr.error || undefined,
        }));
        if(outArr.length === 1 && !outArr[0].error && outArr[0].data !== undefined){
          lab.output = JSON.stringify(outArr[0].data, null, 2);
        } else if(outArr.length === 1){
          if(outArr[0].error) lab.error = outArr[0].error;
          lab.output = JSON.stringify(outArr[0], null, 2);
        } else {
          lab.output = JSON.stringify(outArr, null, 2);
        }
        lab.outputIsJson = true;
      }
    }
    pbUpdateLabOutput();
  }

  function pbSyncLabControls(animateSeg){
    const lab = pbState.lab;
    const isWebText = lab.format === 'grpc-web-text';
    const wireLbl = isWebText ? PB_T('pb.lab_text_lbl') : (lab.encoding === 'b64' ? 'Base64' : 'Hex');
    const inLbl = document.getElementById('pbLabInLbl');
    const outLbl = document.getElementById('pbLabOutLbl');
    const encWrap = document.getElementById('pbLabEncWrap');
    if(inLbl) inLbl.textContent = lab.dir === 'enc' ? 'JSON' : wireLbl;
    if(outLbl) outLbl.textContent = lab.dir === 'enc' ? wireLbl : 'JSON';
    if(encWrap) encWrap.hidden = isWebText;
    const seg = document.getElementById('pbLabDirSeg');
    if(seg){
      seg.querySelectorAll('[data-pb-dir]').forEach(x => x.classList.toggle('on', x.dataset.pbDir === lab.dir));
      pbSyncTabInd(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-pb-dir', animate: !!animateSeg });
    }
    const syncSel = (id, val) => {
      const el = document.getElementById(id);
      if(el && el.value !== val){
        el.value = val;
        if(typeof qsRefresh === 'function') qsRefresh(el);
      }
    };
    syncSel('pbLabMsg', lab.message || '');
    syncSel('pbLabFmt', lab.format);
    syncSel('pbLabEnc', lab.encoding);
    syncSel('pbLabComp', lab.compression);
  }

  function pbUpdateLabOutput(){
    const banners = document.getElementById('pbLabBanners');
    const outEl = document.getElementById('pbLabOutput');
    const matchedEl = document.getElementById('pbLabMatched');
    const trlHost = document.getElementById('pbLabTrailersHost');
    const lab = pbState.lab;
    if(banners){
      banners.innerHTML = [
        lab.error ? `<div class="pb-err-box">${PB_ESC(lab.error)}</div>` : '',
        lab.warning ? `<span class="gp-badge warn gp-badge-start">${PB_ESC(lab.warning)}</span>` : '',
      ].filter(Boolean).join('');
    }
    if(matchedEl){
      matchedEl.hidden = !lab.matchedBy;
      matchedEl.textContent = lab.matchedBy || '';
    }
    if(outEl){
      if(!lab.output){
        outEl.classList.add('is-empty');
        outEl.textContent = PB_T('pb.lab_output_empty');
      } else {
        outEl.classList.remove('is-empty');
        if(lab.outputIsJson) outEl.innerHTML = pbHighlightJSON(lab.output);
        else outEl.textContent = lab.output;
      }
    }
    if(trlHost){
      trlHost.innerHTML = (lab.trailers && lab.trailers.length)
        ? `<div class="grpc-kv-list pb-lab-trailers">${lab.trailers.map(kv => `<div class="grpc-kv-line"><span class="k">${PB_ESC(kv[0])}</span><span class="v">${PB_ESC(kv[1])}</span></div>`).join('')}</div>`
        : '';
    }
  }

  function pbMountLab(){
    const cbar = document.getElementById('pbCbar');
    const content = document.getElementById('pbContent');
    if(!cbar || !content) return;
    const lab = pbState.lab;
    const msgs = pbState.status.messages || [];
    const isWebText = lab.format === 'grpc-web-text';
    const wireLbl = isWebText ? PB_T('pb.lab_text_lbl') : (lab.encoding === 'b64' ? 'Base64' : 'Hex');

    cbar.innerHTML = `
      <div class="qseg" id="pbLabDirSeg">
        <button class="qseg-btn${lab.dir === 'dec' ? ' on' : ''}" type="button" data-pb-dir="dec">${PB_ESC(PB_T('pb.lab_dir_dec'))}</button>
        <button class="qseg-btn${lab.dir === 'enc' ? ' on' : ''}" type="button" data-pb-dir="enc">${PB_ESC(PB_T('pb.lab_dir_enc'))}</button>
      </div>
      <span class="csp"></span>
      <button class="btn sm" type="button" id="pbLabDetectBtn">${PB_ESC(PB_T('pb.lab_detect'))}</button>
      <button class="btn sm" type="button" id="pbLabSampleBtn">${PB_ESC(PB_T('pb.gen_sample'))}</button>
      <button class="btn sm" type="button" id="pbLabSwapBtn">${PB_ESC(PB_T('pb.lab_swap'))}</button>
      <button class="btn sm" type="button" id="pbLabClearBtn">${PB_ESC(PB_T('pb.lab_clear'))}</button>
      <button class="btn primary" type="button" id="pbLabRunBtn">${PB_ICO('ui_play')}<span>${PB_ESC(PB_T('pb.lab_run'))}</span></button>`;

    content.innerHTML = `<div class="pb-lab-wrap">
      <div class="pb-lab-subbar" id="pbLabSubbar">
        <select data-qsel id="pbLabMsg" class="pb-cbar-sel pb-cbar-msg">
          <option value="">${PB_ESC(PB_T('pb.lab_auto_msg'))}</option>
          ${msgs.map(m => `<option value="${PB_ESC(m)}"${m === lab.message ? ' selected' : ''}>${PB_ESC(m)}</option>`).join('')}
        </select>
        <select data-qsel id="pbLabFmt" class="pb-cbar-sel">
          <option value="raw"${lab.format === 'raw' ? ' selected' : ''}>${PB_ESC(PB_T('pb.lab_fmt_raw'))}</option>
          <option value="grpc"${lab.format === 'grpc' ? ' selected' : ''}>${PB_ESC(PB_T('pb.lab_fmt_grpc'))}</option>
          <option value="grpc-web"${lab.format === 'grpc-web' ? ' selected' : ''}>${PB_ESC(PB_T('pb.lab_fmt_web'))}</option>
          <option value="grpc-web-text"${lab.format === 'grpc-web-text' ? ' selected' : ''}>${PB_ESC(PB_T('pb.lab_fmt_web_text'))}</option>
        </select>
        <span class="pb-lab-enc-wrap" id="pbLabEncWrap"${isWebText ? ' hidden' : ''}>
          <select data-qsel id="pbLabEnc" class="pb-cbar-sel">
            <option value="hex"${lab.encoding === 'hex' ? ' selected' : ''}>Hex</option>
            <option value="b64"${lab.encoding === 'b64' ? ' selected' : ''}>Base64</option>
          </select>
        </span>
        <select data-qsel id="pbLabComp" class="pb-cbar-sel">
          <option value=""${lab.compression === '' ? ' selected' : ''}>${PB_ESC(PB_T('pb.lab_comp_none'))}</option>
          <option value="gzip"${lab.compression === 'gzip' ? ' selected' : ''}>${PB_ESC(PB_T('pb.lab_comp_gzip'))}</option>
        </select>
      </div>
      <div class="pb-lab-banners" id="pbLabBanners"></div>
      <div class="pb-lab-panes" id="pbLabPanes">
        <div class="pb-lab-col pb-lab-left" id="pbLabLeftCol">
          <div class="pb-lab-lbl" id="pbLabInLbl">${PB_ESC(lab.dir === 'enc' ? 'JSON' : wireLbl)}</div>
          <div class="gp-editor-host">
            <textarea id="pbLabInput" spellcheck="false">${PB_ESC(lab.input)}</textarea>
          </div>
        </div>
        <div class="gp-split-v" id="pbLabSplit"></div>
        <div class="pb-lab-col pb-lab-right">
          <div class="pb-lab-lbl">
            <span id="pbLabOutLbl">${PB_ESC(lab.dir === 'enc' ? wireLbl : 'JSON')}</span>
            <span class="gp-badge src" id="pbLabMatched" hidden></span>
            <span class="gp-spacer"></span>
            <button class="btn sm" type="button" id="pbLabCopyBtn">${PB_ICO('ic_action_copy')}<span>${PB_ESC(PB_T('pb.lab_copy_out'))}</span></button>
          </div>
          <pre class="pb-lab-out" id="pbLabOutput"></pre>
          <div id="pbLabTrailersHost"></div>
        </div>
      </div>
    </div>`;

    if(typeof qsEnhance === 'function') qsEnhance(content);
    const leftCol = content.querySelector('#pbLabLeftCol');
    if(leftCol) leftCol.style.flex = '0 0 ' + (pbState.labRatio * 100).toFixed(2) + '%';

    const seg = cbar.querySelector('#pbLabDirSeg');
    if(seg){
      pbSyncTabInd(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-pb-dir', animate: false });
      seg.querySelectorAll('[data-pb-dir]').forEach(btn => {
        btn.onclick = () => {
          if(lab.dir === btn.dataset.pbDir) return;
          pbSyncEditorsToState();
          lab.dir = btn.dataset.pbDir;
          pbSyncLabControls(true);
        };
      });
    }

    const bindSel = (id, key) => {
      const el = content.querySelector(id);
      if(el) el.onchange = () => {
        pbSyncEditorsToState();
        lab[key] = el.value;
        pbSyncLabControls(false);
      };
    };
    bindSel('#pbLabMsg', 'message');
    bindSel('#pbLabFmt', 'format');
    bindSel('#pbLabEnc', 'encoding');
    bindSel('#pbLabComp', 'compression');

    const inp = content.querySelector('#pbLabInput');
    if(inp) pbAttachCM(inp, () => lab.dir === 'enc' ? 'json' : 'text', v => { lab.input = v; });

    cbar.querySelector('#pbLabRunBtn').onclick = pbRunLab;
    cbar.querySelector('#pbLabDetectBtn').onclick = () => {
      pbSyncEditorsToState();
      const det = pbDetectPayload(lab.input);
      if(!det){
        PB_TOAST(PB_T('pb.err_decode_failed'));
        return;
      }
      lab.dir = det.dir;
      if(det.format) lab.format = det.format;
      if(det.encoding) lab.encoding = det.encoding;
      if(det.compression !== undefined) lab.compression = det.compression;
      pbSyncLabControls(true);
      PB_TOAST(PB_T('pb.lab_detected', { kind: det.label }));
    };
    cbar.querySelector('#pbLabSampleBtn').onclick = async () => {
      if(!lab.message){ PB_TOAST(PB_T('pb.err_select_msg')); return; }
      const res = await pbFetchJSON('/api/proto/sample', { method: 'POST', body: { message: lab.message } }).catch(() => ({}));
      if(res && res.ok){
        lab.dir = 'enc';
        lab.input = res.sample || '{}';
        pbWriteEditorValue(document.getElementById('pbLabInput'), lab.input);
        pbSyncLabControls(true);
      } else {
        PB_TOAST((res && res.error) || PB_T('pb.err_encode_failed'));
      }
    };
    cbar.querySelector('#pbLabSwapBtn').onclick = () => {
      pbSyncEditorsToState();
      if(!String(lab.output || '').trim()){
        PB_TOAST(PB_T('common.nothing_to_copy'));
        return;
      }
      lab.dir = lab.dir === 'enc' ? 'dec' : 'enc';
      let nextIn = lab.output;
      if(lab.dir === 'enc' && Array.isArray(lab.frames) && lab.frames.length > 1){
        const first = lab.frames[0];
        const firstData = (first.json !== undefined && first.json !== null) ? first.json : first.wire;
        if(firstData !== undefined) nextIn = JSON.stringify(firstData, null, 2);
      }
      const tmp = lab.input;
      lab.input = nextIn;
      lab.output = tmp;
      lab.outputIsJson = lab.dir === 'dec' && !!lab.output;
      pbWriteEditorValue(document.getElementById('pbLabInput'), lab.input);
      pbSyncLabControls(true);
      pbUpdateLabOutput();
    };
    cbar.querySelector('#pbLabClearBtn').onclick = () => {
      lab.input = '';
      lab.output = '';
      lab.error = '';
      lab.warning = '';
      lab.matchedBy = '';
      lab.trailers = [];
      pbWriteEditorValue(document.getElementById('pbLabInput'), '');
      pbUpdateLabOutput();
    };
    content.querySelector('#pbLabCopyBtn').onclick = () => pbCopy(lab.output || '');

    const labSplit = content.querySelector('#pbLabSplit');
    const labPanes = content.querySelector('#pbLabPanes');
    if(labSplit && leftCol && labPanes){
      labSplit.onmousedown = (e) => {
        e.preventDefault();
        const total = Math.max(1, labPanes.getBoundingClientRect().width);
        const startX = e.clientX;
        const startW = leftCol.getBoundingClientRect().width;
        labSplit.classList.add('drag');
        document.body.classList.add('col-resizing');
        const onMove = (ev) => {
          const ratio = clamp((startW + (ev.clientX - startX)) / total, 0.22, 0.78);
          pbState.labRatio = ratio;
          leftCol.style.flex = '0 0 ' + (ratio * 100).toFixed(2) + '%';
        };
        const onUp = () => {
          labSplit.classList.remove('drag');
          document.body.classList.remove('col-resizing');
          lsSet(LS_LAB_RATIO, pbState.labRatio.toFixed(4));
          document.removeEventListener('mousemove', onMove);
          document.removeEventListener('mouseup', onUp);
        };
        document.addEventListener('mousemove', onMove);
        document.addEventListener('mouseup', onUp);
      };
    }

    pbUpdateLabOutput();
  }

  // ---------------- 绑定规则弹窗 (.rpd + QSAVE + LAYER + QMOTION) ----------------
  function pbOpenRuleDialog(idx, preset){
    if(typeof pbState.closeRuleDlg === 'function') pbState.closeRuleDlg();
    const isEdit = idx >= 0;
    const rule = isEdit ? Object.assign({}, pbState.cfg.rules[idx]) : Object.assign({
      id: 'pr-' + Date.now(), enabled: true, hostPattern: '', pathPattern: '', reqMessage: '', respMessage: '',
    }, preset || {});
    const msgs = pbState.status.messages || [];
    const ov = document.createElement('div');
    ov.className = 'overlay show';
    ov.id = 'pbRuleOv';
    const dlg = document.createElement('div');
    dlg.className = 'rpd gp-modal-rpd show';
    dlg.id = 'pbRuleDlg';
    dlg.innerHTML = `<div class="rpd-head">
        <span>${PB_ESC(PB_T('pb.rule_edit'))}</span>
        <span class="spacer"></span>
        <button class="qicon sm" type="button" id="prClose" data-tip="${PB_ESC(PB_T('common.close'))}">${PB_ICO('ic_close')}</button>
      </div>
      <div class="rpd-body">
        <div class="rpd-row"><label class="rp-lbl" for="prHost">${PB_ESC(PB_T('pb.rule_host'))}</label><input class="finput rpd-in mono" id="prHost" value="${PB_ESC(rule.hostPattern || '')}" placeholder="*.example.com"></div>
        <div class="rpd-row"><label class="rp-lbl" for="prPath">${PB_ESC(PB_T('pb.rule_path'))}</label><input class="finput rpd-in mono" id="prPath" value="${PB_ESC(rule.pathPattern || '')}" placeholder="/pkg.Service/*"></div>
        <div class="rpd-row"><label class="rp-lbl" for="prReq">${PB_ESC(PB_T('pb.rule_req_msg'))}</label><input class="finput rpd-in mono" id="prReq" list="pbMsgDL" value="${PB_ESC(rule.reqMessage || '')}"></div>
        <div class="rpd-row"><label class="rp-lbl" for="prResp">${PB_ESC(PB_T('pb.rule_resp_msg'))}</label><input class="finput rpd-in mono" id="prResp" list="pbMsgDL" value="${PB_ESC(rule.respMessage || '')}"></div>
        <datalist id="pbMsgDL">${msgs.map(m => `<option value="${PB_ESC(m)}">`).join('')}</datalist>
      </div>
      <div class="rpd-foot">
        <span class="spacer"></span>
        <button class="btn sm" type="button" id="prCancel">${PB_ESC(PB_T('common.cancel'))}</button>
        <button class="btn sm primary" type="button" id="prOk">${PB_ESC(PB_T('common.save'))}</button>
      </div>`;
    document.body.appendChild(ov);
    document.body.appendChild(dlg);

    const close = () => {
      pbState.closeRuleDlg = null;
      if(window.QSAVE && typeof QSAVE.unregister === 'function'){
        try{ QSAVE.unregister('pbRuleDlg'); }catch(_e){}
      }
      if(window.QMOTION && typeof QMOTION.leaveAndRemove === 'function'){
        QMOTION.leaveAndRemove(ov, 'dlg');
        QMOTION.leaveAndRemove(dlg, 'dlg');
      } else {
        ov.remove();
        dlg.remove();
      }
      if(window.LAYER && typeof LAYER.closeById === 'function'){
        try{ LAYER.closeById('pbRuleDlg'); }catch(_e){}
      }
    };
    pbState.closeRuleDlg = close;

    const save = async () => {
      const host = dlg.querySelector('#prHost').value.trim();
      const path = dlg.querySelector('#prPath').value.trim();
      const req = dlg.querySelector('#prReq').value.trim();
      const resp = dlg.querySelector('#prResp').value.trim();
      if((!host && !path) || (!req && !resp)){
        PB_TOAST(PB_T('pb.err_rule_required'));
        return;
      }
      rule.hostPattern = host;
      rule.pathPattern = path;
      rule.reqMessage = req;
      rule.respMessage = resp;
      if(isEdit) pbState.cfg.rules[idx] = rule;
      else pbState.cfg.rules.push(rule);
      close();
      await pbSaveConfig(false);
    };

    if(window.LAYER && typeof LAYER.sync === 'function'){
      try{ LAYER.sync(); }catch(_e){}
    }
    if(window.QSAVE && typeof QSAVE.register === 'function'){
      try{ QSAVE.register('pbRuleDlg', () => !!document.getElementById('pbRuleDlg'), save); }catch(_e){}
    }

    ov.onclick = close;
    dlg.querySelector('#prClose').onclick = close;
    dlg.querySelector('#prCancel').onclick = close;
    dlg.querySelector('#prOk').onclick = save;
    const first = dlg.querySelector('#prHost');
    if(first) setTimeout(() => { try{ first.focus(); }catch(_e){} }, 0);
  }

  function pbConsumeIntent(){
    let raw = '';
    try{
      raw = localStorage.getItem(PB_INTENT_KEY) || '';
      if(raw) localStorage.removeItem(PB_INTENT_KEY);
    }catch(_e){ return false; }
    if(!raw) return false;
    let obj = null;
    try{ obj = JSON.parse(raw); }catch(_e){ return false; }
    if(!obj || typeof obj !== 'object') return false;
    pbState.nav = 'lab';
    pbState.lab.dir = obj.dir === 'enc' ? 'enc' : 'dec';
    if(obj.format) pbState.lab.format = obj.format;
    if(obj.encoding) pbState.lab.encoding = obj.encoding;
    if(obj.compression !== undefined) pbState.lab.compression = obj.compression || '';
    if(obj.message !== undefined) pbState.lab.message = obj.message || '';
    if(obj.input !== undefined) pbState.lab.input = obj.input || '';
    pbUpdateNavUI(false);
    pbRenderActiveView();
    if(obj.autoRun && pbState.lab.input) pbRunLab();
    return true;
  }

  function pbRegisterLayersOnce(){
    if(pbState.layersRegistered || !window.LAYER || typeof LAYER.reg !== 'function') return;
    pbState.layersRegistered = true;
    LAYER.reg({
      id: 'pbRuleDlg',
      els: [() => document.getElementById('pbRuleDlg'), () => document.getElementById('pbRuleOv')],
      close: () => { if(typeof pbState.closeRuleDlg === 'function') pbState.closeRuleDlg(); },
    });
    LAYER.reg({
      id: 'pbCtxMenu',
      els: [() => document.getElementById('pbCtxMenu')],
      close: () => pbCloseCtxMenu(),
    });
  }

  function pbBindShortcuts(){
    document.addEventListener('keydown', (e) => {
      if(!document.body.classList.contains('protobufwin')) return;
      if(window.LAYER && typeof LAYER.hasOpen === 'function' && LAYER.hasOpen()) return;
      if((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key === 'Enter'){
        if(pbState.nav === 'lab'){
          e.preventDefault();
          pbRunLab();
        }
      }
    });
  }

  window.initProtobufWindow = async function(){
    if(pbState.inited) return;
    pbState.inited = true;
    document.body.classList.add('protobufwin');
    pbRegisterLayersOnce();
    await pbLoadAll();
    pbRenderShell();
    pbConsumeIntent();
    pbBindShortcuts();
    if(window.QSAVE && typeof QSAVE.register === 'function'){
      try{
        QSAVE.register('protobufSources', () => pbState.nav === 'sources' && !document.getElementById('pbRuleDlg'), () => pbSaveConfig(false));
      }catch(_e){}
    }
    window.addEventListener('storage', (e) => {
      if(e && e.key === PB_INTENT_KEY && e.newValue) pbConsumeIntent();
    });
    if(typeof window.subscribeConfigChanges === 'function'){
      window.subscribeConfigChanges('proto', async () => {
        if(pbState.dirty) return;
        await pbLoadAll();
        if(pbState.nav === 'sources'){
          pbUpdateCompileErrBanner();
          pbRenderReflList();
        } else if(pbState.nav === 'rules'){
          pbRenderRulesBody();
        } else if(pbState.nav === 'tree'){
          pbRenderTreeList();
          pbRenderTreeDetail();
        }
      });
    }
    if(window.QI18N && typeof window.QI18N.onChange === 'function'){
      window.QI18N.onChange(() => {
        if(!pbState.inited) return;
        pbSyncEditorsToState();
        pbRenderShell();
      });
    }
  };
})();
