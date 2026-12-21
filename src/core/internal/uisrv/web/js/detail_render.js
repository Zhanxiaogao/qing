(function(){
  'use strict';
  const _QD = window._QDetail;
  const {
    VIEW_LABEL, $id, clickCopy, detectSmartDecodes, closeDecodePopover, closePopovers,
    closeIpPopover, openIpPopover, renderOverviewNew, bindOverviewEvents,
    parseSetCookieMeta, renderStructuredTable, bindStructuredTable,
    mountJsonTree, base64ToBytes, toByteArray, mountHexViewer,
    cleanupPreviewResources, detectPreviewKind, mountXmlTree,
    mountPreviewViewer, mountImageViewer
  } = _QD;
  // ==================== 9. 统一防抖查找引擎（请求/响应 100% 同构） ====================
  const FIND_DEBOUNCE_MS = 120;
  const FIND_MAX_MARKS = 2000;
  const _findTimers = { req: 0, resp: 0 };

  function findStateOf(side){
    if(side === 'req'){
      return {
        get open(){ return !!state.reqFindOpen; }, set open(v){ state.reqFindOpen = !!v; },
        get q(){ return state.reqFindQ || ''; }, set q(v){ state.reqFindQ = v; },
        get cs(){ return !!state.reqFindCs; }, set cs(v){ state.reqFindCs = !!v; },
        get re(){ return !!state.reqFindRe; }, set re(v){ state.reqFindRe = !!v; },
        get cur(){ return state.reqFindCur || 0; }, set cur(v){ state.reqFindCur = v; },
        get virt(){ return state._vfindReq || null; }, set virt(v){ state._vfindReq = v; },
        barId: 'reqFindBar', inputId: 'reqFindInput', countId: 'reqFindCount',
        aaId: 'reqFindAa', reId: 'reqFindRe', prevId: 'reqFindPrev', nextId: 'reqFindNext', closeId: 'reqFindClose',
        bodyId: 'reqBody', btnId: 'reqFind',
      };
    }
    return {
      get open(){ return !!state.respFindOpen; }, set open(v){ state.respFindOpen = !!v; },
      get q(){ return state.respFindQ || ''; }, set q(v){ state.respFindQ = v; },
      get cs(){ return !!state.respFindCs; }, set cs(v){ state.respFindCs = !!v; },
      get re(){ return !!state.respFindRe; }, set re(v){ state.respFindRe = !!v; },
      get cur(){ return state.respFindCur || 0; }, set cur(v){ state.respFindCur = v; },
      get virt(){ return state._vfindResp || null; }, set virt(v){ state._vfindResp = v; },
      barId: 'respFindBar', inputId: 'respVSearch', countId: 'respFindCount',
      aaId: 'respFindAa', reId: 'respFindRe', prevId: 'respFindPrev', nextId: 'respFindNext', closeId: 'respFindClose',
      bodyId: 'respBody', btnId: 'respFind',
    };
  }

  function clearMarksIn(root){
    if(!root) return;
    root.querySelectorAll('mark.search-mark').forEach(m => {
      const p = m.parentNode;
      if(p){ p.replaceChild(document.createTextNode(m.textContent), m); p.normalize(); }
    });
  }

  function buildSearchRx(q, cs, isRe){
    if(!q) return null;
    try{
      const pat = isRe ? q : q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
      return new RegExp(pat, cs ? 'g' : 'gi');
    }catch(_e){
      return null;
    }
  }

  function markTextMatches(root, rx){
    clearMarksIn(root);
    if(!root || !rx) return [];
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
      acceptNode(n){
        const p = n.parentElement;
        if(!p) return NodeFilter.FILTER_REJECT;
        if(p.closest('.rawln,.jln,.jfold,.rh-no,.det-note,.qd-row-acts,.qd-jn-acts,.qd-tbl-bar,.qd-jtree-bar,.qd-hex-bar,.qd-hex-inspector')) return NodeFilter.FILTER_REJECT;
        return n.nodeValue && n.nodeValue.trim() ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT;
      }
    });
    const nodes = [];
    let cur;
    while((cur = walker.nextNode())) nodes.push(cur);

    let totalMarks = 0;
    for(let ni = 0; ni < nodes.length && totalMarks < FIND_MAX_MARKS; ni++){
      const node = nodes[ni];
      const s = node.nodeValue;
      rx.lastIndex = 0;
      let m, last = 0;
      let frag = null;
      while((m = rx.exec(s)) && totalMarks < FIND_MAX_MARKS){
        if(!m[0].length){ rx.lastIndex++; continue; }
        if(!frag) frag = document.createDocumentFragment();
        if(m.index > last) frag.appendChild(document.createTextNode(s.slice(last, m.index)));
        const mk = document.createElement('mark');
        mk.className = 'search-mark';
        mk.textContent = m[0];
        frag.appendChild(mk);
        last = m.index + m[0].length;
        totalMarks++;
      }
      if(frag){
        if(last < s.length) frag.appendChild(document.createTextNode(s.slice(last)));
        if(node.parentNode) node.parentNode.replaceChild(frag, node);
      }
    }
    return Array.from(root.querySelectorAll('mark.search-mark'));
  }

  function setFindBarStatus(fs, text, bad, hasHits, boxBad){
    const bar = $id(fs.barId);
    if(window.QFINDBAR && typeof QFINDBAR.setStatus === 'function' && bar){
      QFINDBAR.setStatus(bar, { text, bad: !!bad, hasHits: !!hasHits, boxBad: !!boxBad });
      return;
    }
    const cntEl = $id(fs.countId);
    if(cntEl){
      cntEl.textContent = text || '';
      cntEl.classList.toggle('err', !!bad);
      cntEl.classList.toggle('bad', !!bad);
    }
  }

  function applySideFind(side){
    const fs = findStateOf(side);
    const root = $id(fs.bodyId);
    if(!root) return;

    const q = fs.open ? fs.q : '';
    if(typeof kvSetFindExpand === 'function') kvSetFindExpand(!!q, side);
    fs.virt = null;

    if(!q){
      clearMarksIn(root);
      setFindBarStatus(fs, '', false, false, false);
      return;
    }

    const rx = buildSearchRx(q, fs.cs, fs.re);
    if(!rx){
      clearMarksIn(root);
      setFindBarStatus(fs, QI18N.t('ex.regex_invalid'), true, false, true);
      return;
    }

    // 若当前在大正文虚拟化视图内，优先全文行数组检索
    if(typeof findVirtualMatches === 'function'){
      const vst = findVirtualMatches(root, q, fs.cs, fs.re);
      if(vst && vst.idxs && vst.idxs.length){
        vst.q = q;
        vst.cur = Math.min(fs.cur, vst.idxs.length - 1);
        fs.virt = vst;
        setFindBarStatus(fs, `${vst.cur + 1}/${vst.idxs.length}`, false, true, false);
        if(typeof jumpVirtualMatch === 'function') jumpVirtualMatch(vst, root);
        setTimeout(() => {
          const hits = markTextMatches(root, buildSearchRx(q, fs.cs, fs.re));
          if(hits[0]) hits[0].classList.add('cur');
        }, 50);
        return;
      }
    }

    const hits = markTextMatches(root, rx);
    if(!hits.length){
      fs.cur = 0;
      setFindBarStatus(fs, QI18N.t('common.no_results'), true, false, false);
      return;
    }
    if(fs.cur >= hits.length) fs.cur = 0;
    hits.forEach((h, i) => h.classList.toggle('cur', i === fs.cur));
    setFindBarStatus(fs, `${fs.cur + 1}/${hits.length}${hits.length >= FIND_MAX_MARKS ? '+' : ''}`, false, true, false);
    const target = hits[fs.cur];
    if(target && typeof target.scrollIntoView === 'function'){
      target.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }
  }

  function stepSideFind(side, delta){
    const fs = findStateOf(side);
    const root = $id(fs.bodyId);
    if(!root || !fs.open || !fs.q) return;

    if(fs.virt && fs.virt.idxs && fs.virt.idxs.length){
      const n = fs.virt.idxs.length;
      fs.virt.cur = ((fs.virt.cur || 0) + delta + n) % n;
      fs.cur = fs.virt.cur;
      setFindBarStatus(fs, `${fs.virt.cur + 1}/${n}`, false, true, false);
      if(typeof jumpVirtualMatch === 'function') jumpVirtualMatch(fs.virt, root);
      setTimeout(() => {
        const hits = markTextMatches(root, buildSearchRx(fs.q, fs.cs, fs.re));
        if(hits[0]) hits[0].classList.add('cur');
      }, 50);
      return;
    }

    const hits = root.querySelectorAll('mark.search-mark');
    if(!hits.length) return;
    fs.cur = (fs.cur + delta + hits.length) % hits.length;
    hits.forEach((h, i) => h.classList.toggle('cur', i === fs.cur));
    setFindBarStatus(fs, `${fs.cur + 1}/${hits.length}`, false, true, false);
    hits[fs.cur].scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }

  function toggleSideFind(side, forceOpen){
    const fs = findStateOf(side);
    const next = typeof forceOpen === 'boolean' ? forceOpen : !fs.open;
    fs.open = next;
    const bar = $id(fs.barId);
    const btn = $id(fs.btnId);
    if(bar) bar.classList.toggle('show', next);
    if(btn) btn.classList.toggle('on', next);
    if(next){
      const inp = $id(fs.inputId);
      if(inp){
        inp.value = fs.q;
        if(window.QFINDBAR && typeof QFINDBAR.focusSelect === 'function') QFINDBAR.focusSelect(inp);
        else { inp.focus(); try{ inp.select(); }catch(_e){} }
      }
      applySideFind(side);
    } else {
      clearTimeout(_findTimers[side]);
      clearMarksIn($id(fs.bodyId));
      fs.virt = null;
      setFindBarStatus(fs, '', false, false, false);
      if(typeof kvSetFindExpand === 'function') kvSetFindExpand(false, side);
    }
  }

  function bindSideFindBar(side){
    const fs = findStateOf(side);
    const inp = $id(fs.inputId);
    if(inp && !inp.dataset.qdBound){
      inp.dataset.qdBound = '1';
      inp.addEventListener('input', () => {
        fs.q = inp.value;
        fs.cur = 0;
        clearTimeout(_findTimers[side]);
        _findTimers[side] = setTimeout(() => applySideFind(side), FIND_DEBOUNCE_MS);
      });
      inp.addEventListener('keydown', (e) => {
        if(e.key === 'Enter'){ e.preventDefault(); stepSideFind(side, e.shiftKey ? -1 : 1); }
        else if(e.key === 'Escape'){ e.preventDefault(); e.stopPropagation(); toggleSideFind(side, false); }
      });
    }
    const wire = (id, fn) => {
      const el = $id(id);
      if(el && !el.dataset.qdBound){ el.dataset.qdBound = '1'; el.onclick = fn; }
    };
    wire(fs.aaId, () => {
      fs.cs = !fs.cs;
      $id(fs.aaId)?.classList.toggle('on', fs.cs);
      fs.cur = 0;
      applySideFind(side);
    });
    wire(fs.reId, () => {
      fs.re = !fs.re;
      $id(fs.reId)?.classList.toggle('on', fs.re);
      fs.cur = 0;
      applySideFind(side);
    });
    wire(fs.prevId, () => stepSideFind(side, -1));
    wire(fs.nextId, () => stepSideFind(side, 1));
    wire(fs.closeId, () => toggleSideFind(side, false));
    $id(fs.aaId)?.classList.toggle('on', fs.cs);
    $id(fs.reId)?.classList.toggle('on', fs.re);
  }

  // ==================== 10. 统一双侧子视图规划与单侧独立渲染引擎 ====================
  function sideBodyPlan(side, f){
    if(side === 'req'){
      const reqLite = typeof isReqBodyLite === 'function' && isReqBodyLite(f);
      const cacheKey = ((f.reqBody || '').length) + ':' + ((f._reqBytes && f._reqBytes.length) || 0) + ':' + ((f.reqBodyBase64 || '').length) + ':' + ((f.reqBodyRaw || '').length) + ':' + (reqLite ? 1 : 0);
      if(f._qdPlanReq && f._qdPlanReqKey === cacheKey) return f._qdPlanReq;
      const saveReq = (plan) => { f._qdPlanReqKey = cacheKey; f._qdPlanReq = plan; return plan; };
      const ct = f.reqContentType || (typeof headerVal === 'function' ? (headerVal(f.reqHeaders, 'content-type') || '') : '');
      const cs = typeof kvCharset === 'function' ? kvCharset(ct) : '';
      const body = f.reqBody || '';
      const pvKind = detectPreviewKind('req', f);
      if(pvKind === 'svg') return saveReq({ views: ['text', 'hex', 'preview'], spec: null });
      if(typeof hasReqImage === 'function' && hasReqImage(f)) return saveReq({ views: ['image', 'hex'], spec: null });
      if(/multipart\/form-data/i.test(ct)){
        if(reqLite) return saveReq({ views: ['multiparts', 'text', 'hex'], spec: null });
        const parts = typeof multipartParts === 'function' ? multipartParts(f) : [];
        if(parts.length) return saveReq({ views: ['multiparts', 'text', 'hex'], spec: { kind: 'multipart', title: QI18N.t('df.form_fields'), rows: multipartRowsFrom(parts) } });
      }
      if(reqLite && /x-www-form-urlencoded/i.test(ct)){
        return saveReq({ views: ['urlencode', 'text', 'hex'], spec: null });
      }
      const pairs = (/x-www-form-urlencoded/i.test(ct) && typeof parseFormCharset === 'function') ? parseFormCharset(body, cs) : [];
      if(pairs.length) return saveReq({ views: ['urlencode', 'text', 'hex'], spec: { kind: 'form', title: QI18N.t('df.form_params'), rows: kvPairsRows(pairs) } });
      if((!ct || /^text\/plain/i.test(ct)) && typeof looksLikeForm === 'function' && looksLikeForm(body)){
        return saveReq({ views: ['urlencode', 'text', 'hex'], spec: { kind: 'form', title: QI18N.t('df.form_guessed'), guessed: true, rows: kvPairsRows(parseFormCharset(body, cs)) } });
      }
      const needReqBytes = typeof bodyCodecNeedsBytes === 'function' ? bodyCodecNeedsBytes(ct) : true;
      if(typeof bodyCodecOf === 'function' && bodyCodecOf(ct, body, (needReqBytes && typeof decBodyBytes === 'function') ? decBodyBytes(f._reqBytes || f.reqBodyRaw || f.reqBodyBase64, body) : null, f, 'req')){
        return saveReq({ views: ['decoded', 'text', 'hex'], spec: null });
      }
      if(typeof isJsonText === 'function' && isJsonText(ct, body)){
        return saveReq({ views: ['json', 'tree', 'text', 'hex'], spec: null });
      }
      if(pvKind === 'pdf' || pvKind === 'audio' || pvKind === 'video' || pvKind === 'font'){
        return saveReq({ views: ['hex', 'preview'], spec: null });
      }
      if(pvKind === 'html' || pvKind === 'markdown' || pvKind === 'xml'){
        return saveReq({ views: ['text', 'hex', 'preview'], spec: null });
      }
      if((typeof isBinaryReqBody === 'function' && isBinaryReqBody(f)) || (!body && (f.reqBodyBase64 || f.reqBodyRaw || f.reqBodyFile))) return saveReq({ views: ['hex', 'text'], spec: null });
      return saveReq({ views: ['text', 'hex'], spec: null });
    }

    // resp
    const respLite = typeof isRespBodyLite === 'function' && isRespBodyLite(f);
    const cacheKey = ((f.respBody || '').length) + ':' + ((f._respBytes && f._respBytes.length) || 0) + ':' + ((f.respBodyBase64 || '').length) + ':' + (respLite ? 1 : 0);
    if(f._qdPlanResp && f._qdPlanRespKey === cacheKey) return f._qdPlanResp;
    const saveResp = (plan) => { f._qdPlanRespKey = cacheKey; f._qdPlanResp = plan; return plan; };
    const ct = f.respContentType || (typeof headerVal === 'function' ? headerVal(f.respHeaders, 'content-type') : '') || '';
    const cs = typeof kvCharset === 'function' ? kvCharset(ct) : '';
    const body = f.respBody || '';
    const pvKind = detectPreviewKind('resp', f);
    // 先判图片（SVG 除外）—— 避免图片响应白跑 decBodyBytes 全量解码
    if(pvKind !== 'svg' && typeof hasRespImage === 'function' && hasRespImage(f)){
      return saveResp({ views: ['image', 'hex'], spec: null });
    }
    const needRespBytes = typeof bodyCodecNeedsBytes === 'function' ? bodyCodecNeedsBytes(ct) : true;
    const hasCodec = typeof bodyCodecOf === 'function' && bodyCodecOf(ct, body, (needRespBytes && typeof decBodyBytes === 'function') ? decBodyBytes(f._respBytes || f.respBodyBase64, body) : null, f, 'resp');
    if(pvKind === 'svg'){
      const vs = ['raw', 'hex', 'preview'];
      return saveResp({ views: hasCodec ? ['decoded'].concat(vs) : vs, spec: null });
    }
    if(/multipart\/form-data/i.test(ct)){
      if(respLite) return saveResp({ views: ['multiparts', 'raw', 'hex'], spec: null });
      const parts = typeof multipartPartsOf === 'function' ? multipartPartsOf(f.respHeaders, body, f._respBytes || f.respBodyBase64) : [];
      if(parts.length) return saveResp({ views: ['multiparts', 'raw', 'hex'], spec: { kind: 'multipart', title: QI18N.t('df.form_fields'), rows: multipartRowsFrom(parts) } });
    }
    if(respLite && /x-www-form-urlencoded/i.test(ct)){
      return saveResp({ views: ['urlencode', 'raw', 'hex'], spec: null });
    }
    const pairs = (/x-www-form-urlencoded/i.test(ct) && typeof parseFormCharset === 'function') ? parseFormCharset(body, cs) : [];
    if(pairs.length) return saveResp({ views: ['urlencode', 'raw', 'hex'], spec: { kind: 'form', title: QI18N.t('df.form_params'), rows: kvPairsRows(pairs) } });
    if((!ct || /^text\/plain/i.test(ct)) && typeof looksLikeForm === 'function' && looksLikeForm(body)){
      return saveResp({ views: ['urlencode', 'raw', 'hex'], spec: { kind: 'form', title: QI18N.t('df.form_guessed'), guessed: true, rows: kvPairsRows(parseFormCharset(body, cs)) } });
    }
    const isJsonBody = /json/i.test(ct) || (typeof bodySniffHead === 'function' && /^[[{]/.test(bodySniffHead(body)));
    let views;
    if(isJsonBody) views = ['json', 'tree', 'raw', 'hex'];
    else if(pvKind === 'pdf' || pvKind === 'audio' || pvKind === 'video' || pvKind === 'font') views = ['hex', 'preview'];
    else if(pvKind === 'html' || pvKind === 'markdown' || pvKind === 'xml') views = ['raw', 'hex', 'preview'];
    else if(!body && (f.respBodyBase64 || f._respBytes || f.respBodyFile || f.respBodyOmitted === 'binary_type')) views = ['hex', 'raw'];
    else views = ['raw', 'hex'];
    if(hasCodec){
      views = ['decoded'].concat(views);
    }
    return saveResp({ views, spec: null });
  }

  function currentViewsOf(side, f){
    const tab = side === 'req' ? state.reqTab : state.respTab;
    if(tab === 'raw') return ['text', 'hex'];
    if(tab === 'body') return sideBodyPlan(side, f).views;
    return [];
  }

  // 按页签与内容类别独立记录子视图偏好，避免切到不同内容类型的会话时互相污染。
  const _lastSyncedView = { reqBody: null, reqRaw: null, respBody: null, respRaw: null };
  // 一次性标记「这次子视图重绘来自用户点击」：syncToolbar 消费后立刻清零，
  // 这样数据刷新/程序化切换只瞬时落位，不会跟着播滑动。
  let _subViewAnimSide = '';

  function viewCategoryOf(side, tab, views){
    if(tab === 'raw') return 'raw';
    if(!views || !views.length) return 'text';
    if(views.includes('decoded')) return 'decoded';
    if(views.includes('image')) return 'image';
    if(views.includes('multiparts') || views.includes('urlencode')) return 'form';
    if(views.includes('json') || views.includes('tree')) return 'json';
    if(views.includes('preview')){
      return (views.includes('raw') || views.includes('text')) ? 'previewText' : 'previewMedia';
    }
    if(views[0] === 'hex') return 'binary';
    return 'text';
  }

  function getSubViewPref(side, cat){
    const map = side === 'req' ? state.reqSubViewPrefs : state.respSubViewPrefs;
    return (map && map[cat]) || '';
  }

  function setSubViewPref(side, cat, view){
    if(side === 'req'){
      if(!state.reqSubViewPrefs) state.reqSubViewPrefs = {};
      state.reqSubViewPrefs[cat] = view;
    } else {
      if(!state.respSubViewPrefs) state.respSubViewPrefs = {};
      state.respSubViewPrefs[cat] = view;
    }
  }

  function currentViewKeyOf(side, f){
    const views = currentViewsOf(side, f);
    if(!views.length) return '';
    const tab = side === 'req' ? state.reqTab : state.respTab;
    const cat = viewCategoryOf(side, tab, views);
    const slot = side + (tab === 'raw' ? 'Raw' : 'Body');
    const stateProp = side === 'req'
      ? (tab === 'raw' ? 'reqRawView' : 'reqBodyView')
      : (tab === 'raw' ? 'respRawView' : 'respView');
    const rawVal = state[stateProp];

    // 兼容外部调用方直接改写 state.respView / state.reqBodyView 等字段切子视图
    if(rawVal && rawVal !== _lastSyncedView[slot] && views.includes(rawVal)){
      setSubViewPref(side, cat, rawVal);
      _lastSyncedView[slot] = rawVal;
      return rawVal;
    }

    const pref = getSubViewPref(side, cat);
    const resolved = (pref && views.includes(pref)) ? pref : views[0];
    state[stateProp] = resolved;
    _lastSyncedView[slot] = resolved;
    return resolved;
  }

  function syncToolbar(side, f){
    const barId = side === 'req' ? 'reqToolbar' : 'respToolbar';
    const subId = side === 'req' ? 'reqSubTabs' : 'respSubTabs';
    const findBtnId = side === 'req' ? 'reqFind' : 'respFind';
    const wrapBtnId = side === 'req' ? 'reqWrapBtn' : 'respWrapBtn';
    const copyBtnId = side === 'req' ? 'reqCopy' : 'respCopy';
    const downBtnId = side === 'req' ? 'reqDown' : 'respDown';

    const toolbar = $id(barId);
    const subTabs = $id(subId);
    // 响应侧的子视图容器是 display:contents，滑块只能挂在带背景的那条工具行上。
    const host = side === 'req' ? subTabs : toolbar;
    const viewSel = side === 'req' ? '.det-tab.active' : '.viewtab.active';
    const indAttr = side === 'req' ? 'data-rv' : 'data-view';
    const tab = side === 'req' ? state.reqTab : state.respTab;
    const views = currentViewsOf(side, f);
    const curView = currentViewKeyOf(side, f);

    if(typeof syncLabelBadges === 'function') syncLabelBadges(side, f);

    const showBar = views.length > 0;
    const wasShown = !toolbar || toolbar.style.display !== 'none';
    if(toolbar) toolbar.style.display = showBar ? 'flex' : 'none';
    if(!showBar){
      toggleSideFind(side, false);
      // 整行退场时子视图页签也是隐藏态：经 rAF 同步一次让滑块淡出，避免写后立刻读布局。
      const _syncInd0 = typeof scheduleTabIndicator === 'function' ? scheduleTabIndicator : syncTabIndicator;
      if(typeof _syncInd0 === 'function') _syncInd0(host, { variant: 'pill', activeSel: viewSel, keyAttr: indAttr, animate: false });
      return;
    }

    // 渲染子视图胶囊（视图列表与选中态未变化、工具栏原本可见且无滑动动画时跳过 innerHTML 重建与回流测量）
    if(subTabs){
      const cls = side === 'req' ? 'qd-subtab det-tab' : 'qd-subtab viewtab';
      const attr = side === 'req' ? 'data-rv' : 'data-view';
      const wantAnim = _subViewAnimSide === side;
      if(_subViewAnimSide) _subViewAnimSide = '';
      const viewsKey = views.join('|');
      const sameSubTabs = wasShown && !wantAnim && subTabs._qdViewsKey === viewsKey && subTabs._qdCurView === curView
        && subTabs.childElementCount === views.length;
      if(!sameSubTabs){
        // 重绘前仅在确实需要滑动时量旧激活项，避免非交互刷新触发强制同步布局。
        const prevEl = (wantAnim && host) ? host.querySelector(viewSel) : null;
        const prevKey = prevEl ? prevEl.getAttribute(indAttr) : null;
        const prevRect = prevEl ? { x: prevEl.offsetLeft, y: prevEl.offsetTop, w: prevEl.offsetWidth, h: prevEl.offsetHeight } : null;
        subTabs.innerHTML = views.map(v =>
          `<span class="${cls}${curView === v ? ' active' : ''}" ${attr}="${v}" role="tab" aria-selected="${curView === v ? 'true' : 'false'}" tabindex="${curView === v ? '0' : '-1'}">${esc(VIEW_LABEL[v] || v)}</span>`
        ).join('');
        subTabs._qdViewsKey = viewsKey;
        subTabs._qdCurView = curView;
        subTabs.querySelectorAll('.qd-subtab').forEach(el => {
          el.onclick = () => {
            const curF = state._detailCache;
            if(!curF) return;
            const curTab = side === 'req' ? state.reqTab : state.respTab;
            const curViews = currentViewsOf(side, curF);
            const nextV = el.getAttribute(attr);
            const cat = viewCategoryOf(side, curTab, curViews);
            const slot = side + (curTab === 'raw' ? 'Raw' : 'Body');
            setSubViewPref(side, cat, nextV);
            if(side === 'req'){
              if(curTab === 'body') state.reqBodyView = nextV;
              else state.reqRawView = nextV;
            } else {
              if(curTab === 'raw') state.respRawView = nextV;
              else state.respView = nextV;
            }
            _lastSyncedView[slot] = nextV;
            state.lastDetailPane = side;
            _subViewAnimSide = side;
            scheduleRenderSide(side, curF, nextV === 'hex' || nextV === 'tree' || nextV === 'multiparts' || sideMayBeHeavy(side, curF));
          };
        });
        const _syncInd1 = (!wantAnim && typeof scheduleTabIndicator === 'function') ? scheduleTabIndicator : syncTabIndicator;
        if(typeof _syncInd1 === 'function') _syncInd1(host, { variant: 'pill', activeSel: viewSel, keyAttr: indAttr, prevKey: prevKey, prevRect: prevRect, animate: wantAnim });
      }
    }

    // 工具按钮按当前子视图智能显隐
    const isCode = curView === 'json' || curView === 'text' || curView === 'raw' || curView === 'decoded';
    const isImg = curView === 'image';
    const findBtn = $id(findBtnId);
    const wrapBtn = $id(wrapBtnId);
    const copyBtn = $id(copyBtnId);
    const downBtn = $id(downBtnId);
    const fs = findStateOf(side);

    if(findBtn){
      findBtn.style.display = isCode ? '' : 'none';
      findBtn.classList.toggle('on', fs.open && isCode);
      findBtn.onclick = () => toggleSideFind(side);
    }
    if(!isCode && fs.open) toggleSideFind(side, false);

    const wrapKey = side === 'req' ? 'reqWrapDet' : 'respWrapDet';
    const isWrapped = typeof isSideWrapped === 'function' ? isSideWrapped(side) : !!state.wrapDet;
    if(wrapBtn){
      wrapBtn.style.display = isCode ? '' : 'none';
      wrapBtn.classList.toggle('on', isWrapped);
      wrapBtn.setAttribute('aria-pressed', isWrapped ? 'true' : 'false');
      wrapBtn.onclick = () => {
        const next = !isWrapped;
        state[wrapKey] = next;
        state.wrapDet = next;
        if(typeof saveDetailWrap === 'function') saveDetailWrap();
        renderSide(side, f);
      };
    }
    if(copyBtn){
      copyBtn.style.display = '';
      copyBtn.onclick = () => {
        if(isImg){
          if(side === 'req' && typeof copyReqImage === 'function'){ copyReqImage(f); copyBtn.blur(); return; }
          if(side === 'resp' && typeof copyRespImage === 'function'){ copyRespImage(f); copyBtn.blur(); return; }
        }
        if(typeof copyCurrentWithFullBody === 'function'){
          copyCurrentWithFullBody(f, side).then(t => clickCopy(copyBtn, t, QI18N.t('common.copied')));
        }
      };
    }
    if(downBtn){
      downBtn.style.display = (tab === 'raw' || tab === 'body') ? '' : 'none';
      downBtn.onclick = () => {
        if(isImg){
          if(side === 'req' && typeof reqImgSave === 'function'){ reqImgSave(f); return; }
          if(side === 'resp' && typeof imgSave === 'function'){ imgSave(f); return; }
        }
        if(typeof copyCurrentWithFullBody === 'function' && typeof downloadText === 'function'){
          copyCurrentWithFullBody(f, side).then(t => downloadText(t, f));
        }
      };
    }

    const imgActs = $id(side === 'req' ? 'reqImgActs' : 'respImgActs');
    if(imgActs){
      if(!isImg){ imgActs.innerHTML = ''; imgActs.style.display = 'none'; }
      else {
        if(!imgActs.innerHTML && typeof IMG_ACTS_HTML !== 'undefined') imgActs.innerHTML = IMG_ACTS_HTML;
        imgActs.style.display = 'inline-flex';
      }
    }

    bindSideFindBar(side);
  }

  // ==================== 11. 单侧渲染器（彻底告别双侧连坐重绘） ====================
  function getRawBytesForHex(side, f, isFullRaw){
    if(side === 'req'){
      if(isFullRaw && typeof buildReqRawText === 'function'){
        return toByteArray(buildReqRawText(f));
      }
      if(typeof reqBodyBytes === 'function'){
        const b = reqBodyBytes(f);
        if(b && b.length) return b;
      }
      return toByteArray(f.reqBody || '');
    }
    if(isFullRaw && typeof buildRespRawText === 'function'){
      return toByteArray(buildRespRawText(f));
    }
    if(f._respBytes instanceof Uint8Array){
      return f._respBytes;
    }
    if(f.respBodyBase64 && typeof bytesFromBase64 === 'function'){
      return bytesFromBase64(f.respBodyBase64);
    }
    return toByteArray(f.respBody || '');
  }

  function renderSide(side, f){
    if(!f) return;
    cleanupPreviewResources(side);
    const bodyEl = $id(side === 'req' ? 'reqBody' : 'respBody');
    if(!bodyEl) return;
    // 仅关闭锚点位于当前重绘侧（或已脱离文档）的浮窗，避免响应侧分帧渲染/异步补全误关请求侧已打开的 IP 预览等浮窗。
    closePopovers(bodyEl);
    if(window.QKVOverlay){
      const kvAnchor = typeof window.QKVOverlay.anchor === 'function' ? window.QKVOverlay.anchor() : null;
      if(!kvAnchor || !kvAnchor.isConnected || bodyEl.contains(kvAnchor)){
        window.QKVOverlay.close(true);
      }
    }
    const tab = side === 'req' ? state.reqTab : state.respTab;
    const wrapCls = (typeof isSideWrapped === 'function' ? isSideWrapped(side) : !!state.wrapDet) ? ' wrap' : '';

    if(side === 'resp'){
      if(typeof renderRespOverlay === 'function') renderRespOverlay(f);
      if(tab !== 'sse' && typeof stopSsePoll === 'function') stopSsePoll();
      if(tab !== 'tcp' && typeof stopTcpPoll === 'function') stopTcpPoll();
      if(typeof wsPanel !== 'undefined' && wsPanel){
        if(wsPanel.id !== f.id || wsPanel.source !== (typeof flowSource === 'function' ? flowSource(f) : '')){
          if(typeof wsStopPolling === 'function') wsStopPolling();
          wsPanel = null;
        } else if(tab !== 'ws'){
          if(typeof wsStopPolling === 'function') wsStopPolling();
        }
      }
    }

    syncToolbar(side, f);
    const curView = currentViewKeyOf(side, f);

    // ---------- 11.1 请求侧 ----------
    if(side === 'req'){
      if(tab === 'overview'){
        bodyEl.innerHTML = renderOverviewNew(f);
        bindOverviewEvents(bodyEl, f);
        return;
      }
      if(tab === 'headers'){
        const hs = (f.reqHeaders || []).map(h => [h[0], h[1]]);
        const cfg = { key: 'reqHeaders', title: QI18N.t('dr.req_hdr_list'), emptyText: QI18N.t('dr.no_req_hdr'), pairs: hs, allowTextMode: true, side: 'req' };
        const res = renderStructuredTable(cfg);
        bodyEl.innerHTML = res.html;
        bindStructuredTable(bodyEl, cfg, res.filtered, () => renderSide('req', f));
        return;
      }
      if(tab === 'query'){
        const url = typeof flowURL === 'function' ? flowURL(f) : (f.url || '');
        const qi = url.indexOf('?');
        const qs = qi >= 0 ? url.slice(qi + 1).split('#')[0] : '';
        const pairs = (qs && typeof parseForm === 'function') ? parseForm(qs) : [];
        const cfg = { key: 'reqQuery', title: QI18N.t('dbt.query_params'), emptyText: QI18N.t('dbt.no_query_params'), pairs, allowTextMode: false, side: 'req' };
        const res = renderStructuredTable(cfg);
        bodyEl.innerHTML = res.html;
        bindStructuredTable(bodyEl, cfg, res.filtered, () => renderSide('req', f));
        return;
      }
      if(tab === 'cookies'){
        const pairs = typeof parseCookies === 'function' ? parseCookies(f) : [];
        const cfg = { key: 'reqCookies', title: QI18N.t('dr.req_cookies'), emptyText: QI18N.t('dr.no_cookie'), pairs, allowTextMode: false, side: 'req' };
        const res = renderStructuredTable(cfg);
        bodyEl.innerHTML = res.html;
        bindStructuredTable(bodyEl, cfg, res.filtered, () => renderSide('req', f));
        return;
      }
      if(tab === 'trailers'){
        const ts = (f.reqTrailers || []).map(h => [h[0], h[1]]);
        const cfg = { key: 'reqTrailers', title: QI18N.t('dr.req_trailers'), emptyText: QI18N.t('dr.no_req_trailers'), pairs: ts, allowTextMode: false, side: 'req' };
        const res = renderStructuredTable(cfg);
        bodyEl.innerHTML = res.html;
        bindStructuredTable(bodyEl, cfg, res.filtered, () => renderSide('req', f));
        return;
      }
      if(tab === 'console'){
        bodyEl.innerHTML = typeof renderConsoleTab === 'function' ? renderConsoleTab(f) : '<div class="qd-empty">' + esc(QI18N.t('dr.no_console_yet')) + '</div>';
        return;
      }
      if(tab === 'intercept'){
        bodyEl.innerHTML = typeof renderInterceptorPanel === 'function' ? renderInterceptorPanel(f, 'req') : '<div class="qd-empty">' + esc(QI18N.t('dr.no_itc_hit')) + '</div>';
        return;
      }
      if(tab === 'raw'){
        const reqLite = typeof isReqBodyLite === 'function' && isReqBodyLite(f);
        if(curView === 'hex'){
          if(reqLite && typeof ensureReqBodyRaw === 'function'){
            if(f._reqBodyLoadErr){
              bodyEl.innerHTML = `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('df.load_req_body_fail', { msg: f._reqBodyLoadErr }))}</div></div>`;
              return;
            }
            bodyEl.innerHTML = `<div class="det-scroll"><div class="img-loading" aria-busy="true">${esc(QI18N.t('df.loading_req_body'))}</div></div>`;
            ensureReqBodyRaw(f).then(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'req') : (state._detailCache === f ? f : null); if(cur) renderSide('req', cur); })
              .catch(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'req') : (state._detailCache === f ? f : null); if(cur) renderSide('req', cur); });
            return;
          }
          mountHexViewer(bodyEl, getRawBytesForHex('req', f, true));
        } else {
          if(reqLite && typeof ensureReqBodyRaw === 'function' && !(typeof isBinaryReqBody === 'function' && isBinaryReqBody(f)) && !(typeof reqBodyOver === 'function' && reqBodyOver(f, LARGE_RAW_MAX))){
            if(!f._reqBodyLoadErr){
              bodyEl.innerHTML = `<div class="det-scroll"><div class="img-loading" aria-busy="true">${esc(QI18N.t('df.loading_req_body'))}</div></div>`;
              ensureReqBodyRaw(f).then(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'req') : (state._detailCache === f ? f : null); if(cur) renderSide('req', cur); })
                .catch(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'req') : (state._detailCache === f ? f : null); if(cur) renderSide('req', cur); });
              return;
            }
          }
          bodyEl.innerHTML = typeof renderReqRawText === 'function'
            ? renderReqRawText(f)
            : `<div class="qd-empty">${esc(QI18N.t('dr.no_raw_req'))}</div>`;
          postBindTextViews(bodyEl, 'req', f);
        }
        return;
      }
      // tab === 'body'
      const body = f.reqBody || '';
      const ct = f.reqContentType || (typeof headerVal === 'function' ? (headerVal(f.reqHeaders, 'content-type') || '') : '');
      if(curView === 'preview'){
        mountPreviewViewer(bodyEl, 'req', f);
        return;
      }
      if(curView === 'image'){
        bodyEl.innerHTML = typeof renderReqImageView === 'function' ? renderReqImageView(f) : '<div class="qd-empty">' + esc(QI18N.t('dr.no_image')) + '</div>';
        if(typeof bindReqImageView === 'function') bindReqImageView();
        return;
      }
      if(typeof isReqBodyLite === 'function' && isReqBodyLite(f) && typeof ensureReqBodyRaw === 'function'){
        if(f._reqBodyLoadErr){
          bodyEl.innerHTML = `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('df.load_req_body_fail', { msg: f._reqBodyLoadErr }))}</div></div>`;
          return;
        }
        bodyEl.innerHTML = `<div class="det-scroll"><div class="img-loading" aria-busy="true">${esc(QI18N.t('df.loading_req_body'))}</div></div>`;
        ensureReqBodyRaw(f).then(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'req') : (state._detailCache === f ? f : null); if(cur) renderSide('req', cur); })
          .catch(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'req') : (state._detailCache === f ? f : null); if(cur) renderSide('req', cur); });
        return;
      }
      if(curView === 'tree'){
        mountJsonTree(bodyEl, body);
        return;
      }
      if(curView === 'hex'){
        mountHexViewer(bodyEl, getRawBytesForHex('req', f, false));
        return;
      }
      // 其余（json / text / urlencode / multiparts / decoded）沿用稳健基础渲染器并补挂折叠与查找
      bodyEl.innerHTML = typeof _origRenderReqBody === 'function' ? _origRenderReqBody(f) : `<div class="det-scroll${wrapCls}">${esc(body)}</div>`;
      postBindTextViews(bodyEl, 'req', f);
      return;
    }

    // ---------- 11.2 响应侧 ----------
    if(tab === 'headers'){
      const hs = (f.respHeaders || []).map(h => [h[0], h[1]]);
      const cfg = { key: 'respHeaders', title: QI18N.t('dr.resp_hdr_list'), emptyText: QI18N.t('dbt.no_resp_headers'), pairs: hs, allowTextMode: true, side: 'resp' };
      const res = renderStructuredTable(cfg);
      bodyEl.innerHTML = res.html;
      bindStructuredTable(bodyEl, cfg, res.filtered, () => renderSide('resp', f));
      return;
    }
    if(tab === 'setCookie'){
      const hs = (f.respHeaders || []).filter(h => String(h[0] || '').toLowerCase() === 'set-cookie');
      const pairs = hs.map(h => {
        const m = parseSetCookieMeta(h[1]);
        return [m.name || 'Set-Cookie', m.value, m.attrs];
      });
      const cfg = { key: 'respSetCookie', title: QI18N.t('dr.set_cookie_list'), emptyText: QI18N.t('dbt.no_set_cookie'), pairs, allowTextMode: false, side: 'resp' };
      const res = renderStructuredTable(cfg);
      bodyEl.innerHTML = res.html;
      bindStructuredTable(bodyEl, cfg, res.filtered, () => renderSide('resp', f));
      return;
    }
    if(tab === 'earlyHint'){
      const hs = (f && Array.isArray(f.earlyHints)) ? f.earlyHints : [];
      if(!hs.length){
        bodyEl.innerHTML = '<div class="qd-empty">' + esc(QI18N.t('dbt.no_early_hints')) + '</div>';
        return;
      }
      const cfgs = hs.map((h, i) => {
        const status = String((h && h.status) || QI18N.t('dbt.status_code_n', { code: (h && h.code) || '?' }));
        const title = (hs.length > 1 ? QI18N.t('dbt.item_seq_prefix', { i: i + 1 }) : '') + status;
        const pairs = ((h && h.headers) || []).map(p => [p[0], p[1]]);
        return { key: 'respEarlyHint_' + i, title, emptyText: QI18N.t('dbt.early_hint_empty'), pairs, allowTextMode: false, side: 'resp' };
      });
      const rendered = cfgs.map(cfg => ({ cfg, res: renderStructuredTable(cfg) }));
      bodyEl.innerHTML = `<div class="det-scroll">${rendered.map(item => item.res.html).join('')}</div>`;
      rendered.forEach(item => bindStructuredTable(bodyEl, item.cfg, item.res.filtered, () => renderSide('resp', f)));
      return;
    }
    if(tab === 'trailers'){
      const ts = (f.respTrailers || []).map(h => [h[0], h[1]]);
      const cfg = { key: 'respTrailers', title: QI18N.t('dr.resp_trailers'), emptyText: QI18N.t('dr.no_resp_trailers'), pairs: ts, allowTextMode: false, side: 'resp' };
      const res = renderStructuredTable(cfg);
      bodyEl.innerHTML = res.html;
      bindStructuredTable(bodyEl, cfg, res.filtered, () => renderSide('resp', f));
      return;
    }
    if(tab === 'ws'){
      bodyEl.innerHTML = typeof renderWSPanel === 'function' ? renderWSPanel(f) : '<div class="qd-empty">' + esc(QI18N.t('dr.not_ws')) + '</div>';
      if(typeof bindWSPanelEvents === 'function') bindWSPanelEvents();
      return;
    }
    if(tab === 'sse'){
      bodyEl.innerHTML = typeof renderSseTab === 'function' ? renderSseTab(f) : '<div class="qd-empty">' + esc(QI18N.t('dr.not_sse')) + '</div>';
      postBindTextViews(bodyEl, 'resp', f);
      return;
    }
    if(tab === 'tcp'){
      bodyEl.innerHTML = typeof renderTcpTab === 'function' ? renderTcpTab(f) : '<div class="qd-empty">' + esc(QI18N.t('dr.not_tcp')) + '</div>';
      postBindTextViews(bodyEl, 'resp', f);
      return;
    }
    if(tab === 'intercept'){
      bodyEl.innerHTML = typeof renderInterceptorPanel === 'function' ? renderInterceptorPanel(f, 'resp') : '<div class="qd-empty">' + esc(QI18N.t('dr.no_itc_hit')) + '</div>';
      return;
    }
    if(tab === 'console'){
      bodyEl.innerHTML = typeof renderConsoleTab === 'function' ? renderConsoleTab(f) : '<div class="qd-empty">' + esc(QI18N.t('dr.no_console_yet')) + '</div>';
      return;
    }
    if(tab === 'raw'){
      const respLite = typeof isRespBodyLite === 'function' && isRespBodyLite(f);
      const respCtRaw = f.respContentType || (typeof headerVal === 'function' ? headerVal(f.respHeaders, 'content-type') : '') || '';
      if(curView === 'hex'){
        if(respLite && typeof ensureRespBodyLoaded === 'function'){
          if(f._respBodyLoadErr){
            bodyEl.innerHTML = `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('dr.load_resp_body_fail', { msg: f._respBodyLoadErr }))}</div></div>`;
            return;
          }
          bodyEl.innerHTML = `<div class="det-scroll"><div class="img-loading" aria-busy="true">${esc(QI18N.t('dr.loading_resp_body'))}</div></div>`;
          ensureRespBodyLoaded(f, { needBytes: true }).then(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'resp') : (state._detailCache === f ? f : null); if(cur) renderSide('resp', cur); })
            .catch(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'resp') : (state._detailCache === f ? f : null); if(cur) renderSide('resp', cur); });
          return;
        }
        mountHexViewer(bodyEl, getRawBytesForHex('resp', f, true));
      } else {
        if(respLite && typeof ensureRespBodyLoaded === 'function' && !(typeof BINARY_CT_RE !== 'undefined' && BINARY_CT_RE.test(respCtRaw)) && !(typeof respBodyOver === 'function' && respBodyOver(f, LARGE_RAW_MAX))){
          if(!f._respBodyLoadErr){
            bodyEl.innerHTML = `<div class="det-scroll"><div class="img-loading" aria-busy="true">${esc(QI18N.t('dr.loading_resp_body'))}</div></div>`;
            ensureRespBodyLoaded(f, { needBytes: false }).then(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'resp') : (state._detailCache === f ? f : null); if(cur) renderSide('resp', cur); })
              .catch(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'resp') : (state._detailCache === f ? f : null); if(cur) renderSide('resp', cur); });
            return;
          }
        }
        bodyEl.innerHTML = typeof renderRespRawText === 'function'
          ? renderRespRawText(f)
          : '<div class="qd-empty">' + esc(QI18N.t('dr.no_raw_resp')) + '</div>';
        postBindTextViews(bodyEl, 'resp', f);
      }
      return;
    }

    // tab === 'body'
    const respBody = f.respBody || '';
    const respCt = f.respContentType || (typeof headerVal === 'function' ? headerVal(f.respHeaders, 'content-type') : '') || '';
    if(curView === 'preview'){
      mountPreviewViewer(bodyEl, 'resp', f);
      return;
    }
    if(curView === 'image'){
      bodyEl.innerHTML = typeof renderImageView === 'function' ? renderImageView(f) : '<div class="qd-empty">' + esc(QI18N.t('dr.no_image')) + '</div>';
      if(typeof bindImageView === 'function') bindImageView();
      return;
    }
    const _ctRespSide = f.respContentType || (typeof headerVal === 'function' ? headerVal(f.respHeaders, 'content-type') : '') || '';
    const _skipLiteServerDec = curView === 'decoded' && typeof isServerDecodedCT === 'function' && isServerDecodedCT(_ctRespSide, f, 'resp');
    if(typeof isRespBodyLite === 'function' && isRespBodyLite(f) && !_skipLiteServerDec && typeof ensureRespBodyLoaded === 'function'){
      const isTextLike = curView === 'json' || curView === 'tree' || curView === 'raw';
      if(!(isTextLike && !f._largeBodyLoaded && typeof respBodyOver === 'function' && respBodyOver(f, LARGE_BODY_MAX))){
        if(f._respBodyLoadErr){
          bodyEl.innerHTML = `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('dr.load_resp_body_fail', { msg: f._respBodyLoadErr }))}</div></div>`;
          return;
        }
        bodyEl.innerHTML = `<div class="det-scroll"><div class="img-loading" aria-busy="true">${esc(QI18N.t('dr.loading_resp_body'))}</div></div>`;
        ensureRespBodyLoaded(f, { needBytes: curView === 'hex' || curView === 'multiparts' || curView === 'decoded' })
          .then(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'resp') : (state._detailCache === f ? f : null); if(cur) renderSide('resp', cur); })
          .catch(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'resp') : (state._detailCache === f ? f : null); if(cur) renderSide('resp', cur); });
        return;
      }
    }
    if(curView === 'tree'){
      mountJsonTree(bodyEl, respBody);
      return;
    }
    if(curView === 'hex'){
      if(!respBody && !f._respBytes && !f.respBodyBase64 && f.respBodyFile){
        bodyEl.innerHTML = `<div class="det-scroll"><div class="hex-view-inner" data-bodyfile-hex="${esc(f.id)}"></div><div class="u-muted-pad6">${esc(QI18N.t('dr.raw_file_256k'))}</div></div>`;
        return;
      }
      mountHexViewer(bodyEl, getRawBytesForHex('resp', f, false));
      return;
    }
    bodyEl.innerHTML = typeof _origRenderResponseBody === 'function' ? _origRenderResponseBody(f) : `<div class="det-scroll${wrapCls}">${esc(respBody)}</div>`;
    postBindTextViews(bodyEl, 'resp', f);
  }

  const _sideRenderRaf = { req: 0, resp: 0 };
  const _sideRenderGen = { req: 0, resp: 0 };
  function sideMayBeHeavy(side, f){
    if(!f) return false;
    const tab = side === 'req' ? state.reqTab : state.respTab;
    if(tab !== 'body' && tab !== 'raw') return false;
    const sz = side === 'req'
      ? Math.max((f.reqBody || '').length, (f._reqBytes && f._reqBytes.length) || 0, Number(f.reqBodySize) || 0)
      : Math.max((f.respBody || '').length, (f._respBytes && f._respBytes.length) || 0, Number(f.respBodySize) || 0);
    return sz >= 8 * 1024;
  }
  // 重负载切页签/子视图时让点击当帧先完成选中高亮与指示条启动，正文渲染放到紧随其后的下一帧避免 600ms 输入延迟。
  function scheduleRenderSide(side, f, defer){
    if(_sideRenderRaf[side]){ cancelAnimationFrame(_sideRenderRaf[side]); _sideRenderRaf[side] = 0; }
    const gen = ++_sideRenderGen[side];
    if(defer && typeof requestAnimationFrame === 'function'){
      _sideRenderRaf[side] = requestAnimationFrame(() => {
        _sideRenderRaf[side] = 0;
        const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, side) : (state._detailCache === f ? f : null);
        if(gen !== _sideRenderGen[side] || !cur) return;
        renderSide(side, cur);
      });
      return;
    }
    renderSide(side, f);
  }

  function postBindTextViews(bodyEl, side, f){
    if(typeof bindVirtualBodies === 'function') bindVirtualBodies();
    if(typeof bindPlainTextHL === 'function') bindPlainTextHL();
    if(typeof flushAsyncHLJobs === 'function') flushAsyncHLJobs(bodyEl);
    if(typeof qhlBindLongLineExpand === 'function') qhlBindLongLineExpand(bodyEl);
    if(typeof kvMountAll === 'function') kvMountAll();
    if(typeof foldJSONRow === 'function' && !bodyEl._qdFoldDelegated){
      bodyEl._qdFoldDelegated = true;
      bodyEl.addEventListener('click', (e) => {
        const fb = e.target && e.target.closest ? e.target.closest('.jfold:not(.leaf)') : null;
        if(fb && bodyEl.contains(fb) && !fb.closest('.vbody')) foldJSONRow(fb);
      });
    }
    const lgBody = bodyEl.querySelector('#respLargeBody');
    if(lgBody && typeof loadLargeRespText === 'function') lgBody.ondblclick = () => loadLargeRespText(f, 'body');
    const lgRaw = bodyEl.querySelector('#respRawLarge');
    if(lgRaw && typeof loadLargeRespText === 'function') lgRaw.ondblclick = () => loadLargeRespText(f, 'raw');
    const lgReqRaw = bodyEl.querySelector('#reqRawLarge');
    if(lgReqRaw && typeof loadLargeRespText === 'function') lgReqRaw.ondblclick = () => loadLargeRespText(f, 'raw', 'req');

    const fs = findStateOf(side);
    if(fs.open && fs.q) applySideFind(side);
  }

  // ==================== 12. 挂载与全局桥接 ====================
  const _origRenderReqBody = typeof window.renderReqBody === 'function' ? window.renderReqBody : null;
  const _origRenderResponseBody = typeof window.renderResponseBody === 'function' ? window.renderResponseBody : null;

  // 追踪用户当前关注的详情面板（用于 Ctrl+F 自动定位请求或响应）
  function bindPaneFocusTrack(){
    const reqP = $id('reqPane'), respP = $id('respPane');
    if(reqP && !reqP.dataset.qdFocus){
      reqP.dataset.qdFocus = '1';
      reqP.addEventListener('pointerdown', () => { state.lastDetailPane = 'req'; state.lastArea = 'detail'; }, true);
      reqP.addEventListener('focusin', () => { state.lastDetailPane = 'req'; state.lastArea = 'detail'; });
    }
    if(respP && !respP.dataset.qdFocus){
      respP.dataset.qdFocus = '1';
      respP.addEventListener('pointerdown', () => { state.lastDetailPane = 'resp'; state.lastArea = 'detail'; }, true);
      respP.addEventListener('focusin', () => { state.lastDetailPane = 'resp'; state.lastArea = 'detail'; });
    }
  }

  // 重新接管顶层页签点击：单侧切换绝不重绘另一侧
  function bindSubTabsNew(){
    if(typeof bindDetailTabList === 'function'){
      bindDetailTabList('reqTabs', 'rtab', 'reqWrap');
      bindDetailTabList('respTabs', 'stab', 'respWrap');
    }
    const rt = $id('reqTabs');
    if(rt){
      rt.querySelectorAll('.subtab').forEach(t => {
        t.onclick = () => {
          state.reqTab = t.dataset.rtab;
          state.reqTabPref = state.reqTab;
          state.lastArea = 'detail';
          state.lastDetailPane = 'req';
          if(typeof detMarkTabSeen === 'function') detMarkTabSeen('req', t.dataset.rtab);
          if(state._detailCache){
            if(typeof syncSubTabCounts === 'function') syncSubTabCounts(state._detailCache, 'req');
            scheduleRenderSide('req', state._detailCache, sideMayBeHeavy('req', state._detailCache));
          } else if(typeof renderDetail === 'function'){
            renderDetail();
          }
        };
      });
    }
    const st = $id('respTabs');
    if(st){
      st.querySelectorAll('.subtab').forEach(t => {
        t.onclick = () => {
          if(t.dataset.stab !== 'ws' && typeof wsStopPolling === 'function') wsStopPolling();
          state.respTab = t.dataset.stab;
          state.respTabPref = state.respTab;
          state.lastArea = 'detail';
          state.lastDetailPane = 'resp';
          if(typeof detMarkTabSeen === 'function') detMarkTabSeen('resp', t.dataset.stab);
          if(state._detailCache){
            if(typeof syncSubTabCounts === 'function') syncSubTabCounts(state._detailCache, 'resp');
            scheduleRenderSide('resp', state._detailCache, sideMayBeHeavy('resp', state._detailCache));
          } else if(typeof renderDetail === 'function'){
            renderDetail();
          }
        };
      });
    }
    const bindItc = (el, side) => {
      if(!el || el._itcBound) return;
      el._itcBound = true;
      el.onclick = (e) => {
        if(!e.target.closest('[data-itc-badge]')) return;
        e.stopPropagation();
        if(side === 'resp'){
          if(typeof wsStopPolling === 'function') wsStopPolling();
          state.respTab = 'intercept';
          state.respTabPref = 'intercept';
          if(typeof detMarkTabSeen === 'function') detMarkTabSeen('resp', 'intercept');
        } else {
          state.reqTab = 'intercept';
          state.reqTabPref = 'intercept';
          if(typeof detMarkTabSeen === 'function') detMarkTabSeen('req', 'intercept');
        }
        state.lastArea = 'detail';
        state.lastDetailPane = side;
        if(state._detailCache){
          if(typeof syncSubTabCounts === 'function') syncSubTabCounts(state._detailCache);
          renderSide(side, state._detailCache);
        } else if(typeof renderDetail === 'function'){
          renderDetail();
        }
      };
    };
    bindItc($id('reqItcBadges'), 'req');
    bindItc($id('respItcBadges'), 'resp');
    bindPaneFocusTrack();
  }

  window.setDetailEmpty = function(msg){
    cleanupPreviewResources();
    closePopovers();
    if(window.QKVOverlay) window.QKVOverlay.close(true);
    if(typeof wsStopPolling === 'function') wsStopPolling();
    const rt = $id('reqTabs'), st = $id('respTabs');
    if(rt) rt.style.display = 'none';
    if(st) st.style.display = 'none';
    const rb1 = $id('reqToolbar'), rb2 = $id('respToolbar');
    if(rb1) rb1.style.display = 'none';
    if(rb2) rb2.style.display = 'none';
    const ov = $id('respOverlay');
    if(ov) ov.hidden = true;
    const html = `<div class="qd-empty empty">${esc(msg || QI18N.t('dr.select_flow_hint'))}</div>`;
    const b1 = $id('reqBody'), b2 = $id('respBody');
    if(b1) b1.innerHTML = html;
    if(b2) b2.innerHTML = html;
  };
  window.updateReqBarVis = () => { if(state._detailCache) syncToolbar('req', state._detailCache); };
  window.updateRespBarVis = () => { if(state._detailCache) syncToolbar('resp', state._detailCache); };

  // 覆盖全局桥接入口，使所有旧调用点透明升级到全新单侧增量引擎
  window.reqBodyPlan = (f) => sideBodyPlan('req', f);
  window.respBodyPlan = (f) => sideBodyPlan('resp', f);
  window.currentReqViews = (f) => currentViewsOf('req', f);
  window.currentRespViews = (f) => currentViewsOf('resp', f);
  window.currentReqViewKey = (f) => currentViewKeyOf('req', f);
  window.currentRespViewKey = (f) => currentViewKeyOf('resp', f);
  window.renderReqViewTabs = (f) => syncToolbar('req', f);
  window.renderRespViewTabs = (f) => syncToolbar('resp', f);
  window.syncReqChrome = (f) => syncToolbar('req', f);
  window.syncRespChrome = (f) => syncToolbar('resp', f);
  window.renderOverview = renderOverviewNew;
  let _detRespRaf = 0;
  let _detBodyGen = 0;
  window.renderDetailBody = function(f){
    bindPaneFocusTrack();
    if(_detRespRaf){ cancelAnimationFrame(_detRespRaf); _detRespRaf = 0; }
    const gen = ++_detBodyGen;
    renderSide('req', f);
    // 面板刚展开、原始页签或中大响应体分帧渲染：先完成请求侧绘制，再于下一帧渲染响应侧避免双侧重任务叠加掉帧。
    // 按 flowRefKey 校验而非对象引用相等，避免同指纹新快照替换 state._detailCache 后导致响应侧静默跳过。
    const targetKey = f ? flowRefKey(f.id, flowSource(f)) : '';
    const respLen = f ? Math.max((f.respBody || '').length, (f._respBytes && f._respBytes.length) || 0, Number(f.respBodySize) || 0) : 0;
    const justOpened = !!(window._detJustOpenedAt && (performance.now() - window._detJustOpenedAt) < 160);
    if((justOpened || respLen >= 16 * 1024 || state.respTab === 'raw') && typeof requestAnimationFrame === 'function'){
      _detRespRaf = requestAnimationFrame(() => {
        _detRespRaf = 0;
        const cur = state._detailCache;
        if(gen !== _detBodyGen || !state.detailOpen || !cur || flowRefKey(cur.id, flowSource(cur)) !== targetKey) return;
        renderSide('resp', cur);
      });
      return;
    }
    renderSide('resp', f);
  };
  window.bindSubTabs = bindSubTabsNew;
  window.toggleFind = (side) => toggleSideFind(side === 'req' ? 'req' : 'resp');
  window.openFind = (side) => toggleSideFind(side === 'req' ? 'req' : 'resp', true);
  window.applyReqFind = () => applySideFind('req');
  window.applyRespFind = () => applySideFind('resp');
  window.highlightSearch = (q, which) => {
    const side = which === 'req' ? 'req' : 'resp';
    const fs = findStateOf(side);
    fs.q = q || '';
    fs.cur = 0;
    toggleSideFind(side, true);
  };
  window.clearSearchHighlight = () => {
    clearMarksIn($id('reqBody'));
    clearMarksIn($id('respBody'));
    state._vfindReq = null;
    state._vfindResp = null;
  };
  window.refreshReqHdr = () => { if(state._detailCache && state.reqTab === 'headers') renderSide('req', state._detailCache); };
  window.refreshRespHdr = () => { if(state._detailCache && state.respTab === 'headers') renderSide('resp', state._detailCache); };

  // 导出清晰命名空间，便于调试、扩展与定向断言
  window.QDetail = {
    version: '2.1.0',
    VIEW_LABEL,
    renderSide,
    sideBodyPlan,
    detectPreviewKind,
    detectSmartDecodes,
    mountJsonTree,
    mountHexViewer,
    mountPreviewViewer,
    mountImageViewer,
    cleanupPreviewResources,
    buildSearchRx,
    markTextMatches,
    clearMarksIn,
    toByteArray,
    base64ToBytes,
    openIpPopover,
    closeIpPopover,
    closeDecodePopover,
    closePopovers,
    toggleSideFind,
    applySideFind,
    stepSideFind,
    bindSubTabs: bindSubTabsNew,
    renderOverviewNew,
    bindOverviewEvents,
    renderStructuredTable,
    bindStructuredTable,
    parseSetCookieMeta,
    mountXmlTree,
  };

  // DOM 就绪后自动接管页签、焦点追踪（兼容主窗口与 /detail 独立窗口）
  _QD.currentViewKeyOf = currentViewKeyOf;
  function bootDetailModule(){
    bindSubTabsNew();
    bindPaneFocusTrack();
  }
  if(document.readyState === 'loading'){
    document.addEventListener('DOMContentLoaded', bootDetailModule);
  } else {
    bootDetailModule();
  }
})();
// # sourceURL=qing-detail.js
