// ---------- 事件绑定 ----------
// 防抖：过滤输入时若每次都全量重绘，快速打字会连续卡顿。改为停输入 180ms 后统一渲染。
let _filterTimer = null;
function scheduleFilterRender(){
  clearTimeout(_filterTimer);
  _filterTimer = setTimeout(()=>{ renderList(); renderChips(); }, 180);
}

function bindFilter(){
  const map = {fHost:'host', fMethod:'method', fStatus:'status', fKeyword:'keyword'};
  Object.entries(map).forEach(([id,key])=>{
    const el = document.getElementById(id);
    if(!el) return;
    el.addEventListener('input', ()=>{ state.filter[key]=el.value.trim(); scheduleFilterRender(); });
    el.addEventListener('change', ()=>{ state.filter[key]=el.value.trim(); renderList(); renderChips(); });
  });
  const resetBtn = $('#btnResetFilter');
  if(resetBtn) resetBtn.onclick = ()=>{
    state.filter={host:'',method:'',status:'',keyword:''};
    ['fHost','fMethod','fStatus','fKeyword'].forEach(id=>{ const el=document.getElementById(id); if(el) el.value=''; });
    renderList(); renderChips();
  };
}

function renderChips(){
  if(typeof syncKindBar === 'function') syncKindBar(false);
  const box = $('#activeFilters');
  if(!box) return;
  const labels={host:QI18N.t('fx.domain'),method:QI18N.t('fl.find_method'),status:QI18N.t('col.status'),keyword:QI18N.t('ms.keyword')};
  const chips=Object.entries(state.filter).filter(([,v])=>v)
    .map(([k,v])=>`<span class="chip">${labels[k]}: ${esc(v)} <span class="x" data-k="${k}">×</span></span>`).join('');
  box.innerHTML = chips;
  box.querySelectorAll('.x').forEach(x=>{
    x.onclick=()=>{
      const k=x.dataset.k; state.filter[k]='';
      const el = document.getElementById({host:'fHost',method:'fMethod',status:'fStatus',keyword:'fKeyword'}[k]);
      if(el) el.value='';
      renderList(); renderChips();
    };
  });
}

// ：等待态覆盖整个响应面板后，右上角 ✕ 仍然可关（Esc 走全局键位）
document.addEventListener('click', function(e){
  const t = e.target;
  if(!t || typeof t.closest !== 'function') return;
  if(t.closest('#respOverlayClose')){ e.preventDefault(); if(DETAIL_WIN) closeDetailWindow(); else closeDetail(); }
});

function revealHorizontalItem(root, item, rightInset){
  if(!root || !item) return;
  const r = root.getBoundingClientRect(), t = item.getBoundingClientRect();
  const left = r.left + root.clientLeft, right = left + root.clientWidth - (rightInset || 0);
  if(t.left < left) root.scrollLeft += t.left - left;
  else if(t.right > right) root.scrollLeft += t.right - right;
}
function bindHorizontalWheel(root){
  if(!root || root._qHorizontalWheel) return;
  root._qHorizontalWheel = true;
  root.addEventListener('wheel', function(e){
    if(e.ctrlKey || e.metaKey || e.altKey || root.scrollWidth <= root.clientWidth) return;
    const delta = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY;
    if(!delta) return;
    const before = root.scrollLeft, scale = e.deltaMode === 1 ? 16 : (e.deltaMode === 2 ? root.clientWidth : 1);
    root.scrollLeft += delta * scale;
    if(root.scrollLeft !== before){ e.preventDefault(); e.stopPropagation(); }
  }, {passive:false});
}
function bindTabKeys(root, selector){
  if(!root || root._qtabKeys) return;
  root._qtabKeys = true; root.setAttribute('role','tablist');
  root.addEventListener('keydown', e => {
    const t = e.target.closest(selector); if(!t || !root.contains(t)) return;
    const tabs = Array.from(root.querySelectorAll(selector)).filter(x => !x.hidden && x.getClientRects().length);
    const n = tabs.indexOf(t); if(n < 0) return;
    if(e.key === 'ArrowRight' || e.key === 'ArrowLeft'){
      e.preventDefault(); tabs[(n + (e.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length].focus();
    } else if(e.key === 'Enter' || e.key === ' '){ e.preventDefault(); t.click(); }
  });
}
function syncViewTabList(root, selector, label, panelId){
  bindTabKeys(root, selector); root.setAttribute('aria-label',label);
  root.querySelectorAll(selector).forEach(t => {
    const active = t.classList.contains('active');
    t.setAttribute('role','tab'); t.setAttribute('aria-selected',String(active));
    t.setAttribute('aria-controls',panelId); t.tabIndex = active ? 0 : -1;
  });
}
function bindClassTabList(root, selector, attr, panels, label){
  if(!root) return;
  bindTabKeys(root, selector); root.setAttribute('aria-label',label);
  const tabs = Array.from(root.querySelectorAll(selector));
  function sync(){
    tabs.forEach(t => {
      const on = t.classList.contains('on'); t.setAttribute('aria-selected',String(on)); t.tabIndex = on ? 0 : -1;
    });
  }
  tabs.forEach(t => {
    const value = t.dataset[attr], panel = Array.from(document.querySelectorAll(panels)).find(p=>(attr === 'mcpTab' ? p.dataset.mcpPane : p.dataset[attr]) === value);
    t.setAttribute('role','tab'); t.id = root.id + '-' + value;
    if(panel){ panel.id = root.id + '-panel-' + value; t.setAttribute('aria-controls',panel.id); panel.setAttribute('role','tabpanel'); panel.setAttribute('aria-labelledby',t.id); }
  });
  root.addEventListener('click',sync); sync();
}
function bindDetailTabList(id, key, panelId){
  const root = document.getElementById(id), panel = document.getElementById(panelId);
  if(!root || root._qtabBound) return;
  root._qtabBound = true; root.setAttribute('role','tablist');
  root.setAttribute('aria-label', key === 'rtab' ? QI18N.t('ms.req_detail_aria') : QI18N.t('ms.resp_detail_aria'));
  root.querySelectorAll('.subtab').forEach(t => {
    t.id = id + '-' + t.dataset[key]; t.setAttribute('role','tab');
    t.setAttribute('aria-controls',panelId); t.tabIndex = -1;
  });
  if(panel) panel.setAttribute('role','tabpanel');
  bindTabKeys(root, '.subtab');
  bindHorizontalWheel(root);
  bindHorizontalWheel(root.querySelector('.det-badge-values'));
  root.addEventListener('focusin', function(e){
    const tab = e.target.closest('.subtab');
    if(!tab || !root.contains(tab)) return;
    const badges = root.querySelector('.det-badges');
    revealHorizontalItem(root, tab, badges ? badges.getBoundingClientRect().width : 0);
  });
}
function syncDetailTabAria(root, selected, key, panelId){
  if(!root) return;
  root.querySelectorAll('.subtab').forEach(t => {
    const active = !t.hidden && t.dataset[key] === selected;
    t.setAttribute('aria-selected', String(active)); t.tabIndex = active ? 0 : -1;
  });
  const panel = document.getElementById(panelId), tab = root.querySelector('.subtab[aria-selected="true"]');
  if(panel && tab) panel.setAttribute('aria-labelledby', tab.id);
}
function bindSubTabs(){
  bindDetailTabList('reqTabs','rtab','reqWrap');
  bindDetailTabList('respTabs','stab','respWrap');
  // 请求面板子标签
  $('#reqTabs').querySelectorAll('.subtab').forEach(t=>{
    t.onclick=()=>{
      state.reqTab = t.dataset.rtab;
      state.reqTabPref = state.reqTab;
      state.lastArea = 'detail';
      detMarkTabSeen('req', t.dataset.rtab);
      if(state._detailCache){ syncSubTabCounts(state._detailCache); renderDetailBody(state._detailCache); }
      else { renderDetail(); }
    };
  });
  // 响应面板子标签
  $('#respTabs').querySelectorAll('.subtab').forEach(t=>{
    t.onclick=()=>{
      // 切走 WebSocket 页签时停掉消息轮询（回到该页签时 renderWSPanel 会重启）
      if(t.dataset.stab !== 'ws') wsStopPolling();
      state.respTab = t.dataset.stab;
      state.respTabPref = state.respTab;
      state.lastArea = 'detail';
      detMarkTabSeen('resp', t.dataset.stab);
      if(state._detailCache){ syncSubTabCounts(state._detailCache); renderDetailBody(state._detailCache); }
      else { renderDetail(); }
    };
  });
  // 需求4：页签行的「重写/断点/…」徽章 → 切到**本侧**的「拦截器」页签
  const bindItcBadges = (el, side) => {
    if(!el || el._itcBound) return;
    el._itcBound = true;
    el.onclick = (e) => {
      if(!e.target.closest('[data-itc-badge]')) return;
      e.stopPropagation();
      if(side === 'resp'){
        if(typeof wsStopPolling === 'function') wsStopPolling();
        state.respTab = 'intercept';
        detMarkTabSeen('resp', 'intercept');
      } else {
        state.reqTab = 'intercept';
        detMarkTabSeen('req', 'intercept');
      }
      state.lastArea = 'detail';
      if(state._detailCache){ syncSubTabCounts(state._detailCache); renderDetailBody(state._detailCache); }
      else { renderDetail(); }
    };
  };
  bindItcBadges(document.getElementById('reqItcBadges'), 'req');
  bindItcBadges(document.getElementById('respItcBadges'), 'resp');
}

// 详情区交互（请求/响应面板各自独立）：子视图切换 / 工具按钮 / 折叠 / URL 复制
function bindDetailViewEvents(){
  const f = state._detailCache;
  const rerender = () => { if(f){ renderDetailBody(f); } };

  // 请求区子视图：请求体（Multiparts/Urlencode/Text/Hex）与「原始」（Text/Hex）共用一个标签条
  $('#reqSubTabs').querySelectorAll('.det-tab').forEach(t => {
    t.onclick = () => {
      const restore = document.activeElement === t && t.matches(':focus-visible');
      const rv = t.dataset.rv;
      if(state.reqTab === 'body') state.reqBodyView = rv;
      else state.reqRawView = rv;
      rerender();
      if(restore) $('#reqSubTabs .det-tab.active')?.focus();
      applyReqFind();   // 换视图后重新套用搜索高亮
    };
  });
  // 响应体视图标签的事件在 renderRespViewTabs 里绑定（标签是按内容动态生成的）
  // 图片视图的缩放/旋转/拖拽/保存在这里挂上
  bindImageView();
  bindReqImageView();
  // 大文本闸门：双击加载
  const lgBody = $('#respLargeBody');
  if(lgBody) lgBody.ondblclick = () => loadLargeRespText(f, 'body');
  const lgRaw = $('#respRawLarge');
  if(lgRaw) lgRaw.ondblclick = () => loadLargeRespText(f, 'raw');
  const lgReqRaw = $('#reqRawLarge');
  if(lgReqRaw) lgReqRaw.ondblclick = () => loadLargeRespText(f, 'raw', 'req');
  // 连接分组折叠
  const ch = $('#connHead');
  if(ch) ch.onclick = () => {
    const body = $('#connBody');
    const col = ch.classList.toggle('collapsed');
    body.style.display = col ? 'none' : '';
  };
  // TLS 分组折叠（与「连接」同构）
  const th = $('#tlsHead');
  if(th) th.onclick = () => {
    const tb = $('#tlsBody');
    const col = th.classList.toggle('collapsed');
    if(tb) tb.style.display = col ? 'none' : '';
  };
  // URL 复制
  const cu = $('#ovCopyUrl');
  if(cu) cu.onclick = () => {
    qCopyText(f ? f.url : '', QI18N.t('fg.copied_label', { label: 'URL' }));
  };
  // 只读字段（Cookies / Urlencode 的键与值）：
  // 点击 → 聚焦并「全选」内容，方便查看/复制；但不可修改或输入字符。
  // 只读字段（Cookies / Multipart 文本段）：三态与表格单元格同构
  // （单击全选 → 再击光标 → 三击全选，双击选词），不可修改或输入字符。
  $('#reqBody').querySelectorAll('.ro-field').forEach(el => {
    bindReadonlyTextCell(el, { stopMousedown: true, focusOnClick: true, selectAllOnCtrlA: true });
  });
  // JSON 折叠箭头（两个面板都要绑定）
  $('#reqBody').querySelectorAll('.jfold').forEach(fb => { fb.onclick = () => foldJSONRow(fb); });
  $('#respBody').querySelectorAll('.jfold').forEach(fb => { fb.onclick = () => foldJSONRow(fb); });

  // ---- 请求面板工具条 ----
  const reqFind = $('#reqFind'), reqWrap = $('#reqWrapBtn'), reqCopy = $('#reqCopy'), reqDown = $('#reqDown');
  if(reqFind) reqFind.onclick = () => toggleFind('req');
  if(reqWrap) reqWrap.onclick = () => { const next = !isSideWrapped('req'); state.reqWrapDet = next; state.wrapDet = next; if(typeof saveDetailWrap === 'function') saveDetailWrap(); rerender(); };
  if(reqCopy) reqCopy.onclick = () => {
    if(state.reqTab === 'body' && currentReqViewKey(f) === 'image'){ copyReqImage(f); return; }
    copyCurrentWithFullBody(f, 'req').then(t => qCopyText(t, QI18N.t('common.copied')));
  };
  if(reqDown) reqDown.onclick = () => { copyCurrentWithFullBody(f, 'req').then(t => downloadText(t, f)); };

  // ---- 响应面板工具条 ----
  const respFind = $('#respFind'), respWrap = $('#respWrapBtn'), respCopy = $('#respCopy'), respDown = $('#respDown');
  if(respFind) respFind.onclick = () => toggleFind('resp');
  if(respWrap) respWrap.onclick = () => { const next = !isSideWrapped('resp'); state.respWrapDet = next; state.wrapDet = next; if(typeof saveDetailWrap === 'function') saveDetailWrap(); rerender(); };
  if(respCopy) respCopy.onclick = () => {
    // 图片视图：走「复制图片」通路（写 image/png 到剪贴板），而不是复制 base64 文本
    if(state.respTab === 'body' && currentRespViewKey(f) === 'image'){ copyRespImage(f); return; }
    copyCurrentWithFullBody(f, 'resp').then(t => qCopyText(t, QI18N.t('common.copied')));
  };
  if(respDown) respDown.onclick = () => { copyCurrentWithFullBody(f, 'resp').then(t => downloadText(t, f)); };

  // 视图内搜索：绑定一次控件；每次渲染后重新套用高亮（正文已被替换）
  bindReqFindEvents();
  applyReqFind();
  bindRespFindEvents();
  applyRespFind();
  bindReqHeader(f);
  bindRespHdr(f);       // ：响应头工具条（与请求头同构）
  kvMountAll();       // 统一参数表（表单/表单字段/查询参数）挂载与虚拟滚动
  kvFillFileHex();    // 响应体内存副本为空但已落盘时，Hex 直接读文件
  // 「自定义选项卡」的显示状态每次渲染保持
  applyTabVisibility();
}


// applyReqFind 在 #reqBody 的文本节点里标注命中并定位当前项。
// 做法：先把上一次的 .hit 还原成纯文本，再重新包裹，保证与渲染结果一致。
// ：详情内搜索统一用这两个小工具。
// findRx：字面串 / 正则（.* 开关）+ 区分大小写；正则非法返回 null，调用方显示「正则错误」。
function findRx(q, cs, re){
  const flags = cs ? 'g' : 'gi';
  if(re){ try{ return new RegExp(q, flags); }catch(e){ return null; } }
  return new RegExp(String(q).replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), flags);
}
// 命中在「单行截断」的调试格子里时，高亮会被 overflow:hidden 裁掉（用户图2）
// ⇒ 先展开该格，再滚到可见区。
function ensureHitVisible(el){
  if(!el) return;
  const fold = el.closest ? el.closest('.kv-scroll.kv-fold') : null;
  if(fold){ fold.classList.remove('kv-fold'); fold.classList.add('kv-open'); }
  try{ el.scrollIntoView({ block:'center', inline:'nearest' }); }
  catch(e){ try{ el.scrollIntoView(); }catch(e2){} }
}
function markReqWindowHits(root, q, cs, cur, re){
  root.querySelectorAll('.hit').forEach(el => {
    el.parentNode.replaceChild(document.createTextNode(el.textContent), el);
  });
  if(root.normalize) root.normalize();
  if(!q) return [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
  const nodes = [];
  let node;
  while((node = walker.nextNode())) if(node.nodeValue && node.nodeValue.trim()) nodes.push(node);
  const rx = findRx(q, cs, re);
  if(!rx) return [];
  nodes.forEach(nd => {
    const s = nd.nodeValue;
    rx.lastIndex = 0;
    if(!rx.test(s)) return;
    rx.lastIndex = 0;
    const frag = document.createDocumentFragment();
    let last = 0, m;
    while((m = rx.exec(s)) !== null){
      if(m[0] === ''){ rx.lastIndex++; continue; }
      if(m.index > last) frag.appendChild(document.createTextNode(s.slice(last, m.index)));
      const span = document.createElement('span');
      span.className = 'hit';
      span.textContent = m[0];
      frag.appendChild(span);
      last = m.index + m[0].length;
    }
    if(last < s.length) frag.appendChild(document.createTextNode(s.slice(last)));
    nd.parentNode.replaceChild(frag, nd);
  });
  const hits = root.querySelectorAll('.hit');
  hits.forEach((h, i) => h.classList.toggle('cur', i === (cur || 0)));
  ensureHitVisible(hits[cur || 0]);
  return hits;
}
function applyReqFind(){
  const root = $('#reqBody');
  if(!root) return;
  const cntEl = $('#reqFindCount');
  const q = state.reqFindOpen ? state.reqFindQ : '';
  // ：虚拟滚动只在「没在查找」时生效，否则只搜得到已渲染的几十行
  kvSetFindExpand(!!q, 'req');
  // ：虚拟化正文改为在完整源文本里找（窗口外也能搜到）
  state._vfindReq = null;
  if(q){
    const st = findVirtualMatches(root, q, state.reqFindCs, state.reqFindRe);
    if(st && st.idxs.length){
      st.q = q; state._vfindReq = st;
      if(cntEl) cntEl.textContent = '1/' + st.idxs.length + QI18N.t('common.fulltext_suffix');
      jumpVirtualMatch(st, root);
      setTimeout(() => markReqWindowHits(root, q, state.reqFindCs, 0, state.reqFindRe), 60);
      return;
    }
  }
  if(q && !findRx(q, state.reqFindCs, state.reqFindRe)){
    markReqWindowHits(root, '', state.reqFindCs, 0, state.reqFindRe);   // 复原上一次的高亮
    if(cntEl) cntEl.textContent = QI18N.t('common.regex_error');
    return;
  }
  const hits = markReqWindowHits(root, q, state.reqFindCs, state.reqFindCur, state.reqFindRe);
  if(state.reqFindCur >= hits.length) state.reqFindCur = 0;
  hits.forEach((h, i) => h.classList.toggle('cur', i === state.reqFindCur));
  if(cntEl) cntEl.textContent = hits.length ? `${state.reqFindCur + 1}/${hits.length}` : (q ? QI18N.t('common.no_results') : '');
  if(hits[state.reqFindCur]) hits[state.reqFindCur].scrollIntoView({ block:'center' });
}

// 命中项前后跳转（循环）
function reqFindStep(delta){
  const root = $('#reqBody');
  if(!root) return;
  const st = state._vfindReq;
  if(st && st.idxs.length){
    st.cur = (st.cur + delta + st.idxs.length) % st.idxs.length;
    const cntEl = $('#reqFindCount');
    if(cntEl) cntEl.textContent = (st.cur + 1) + '/' + st.idxs.length + QI18N.t('common.fulltext_suffix');
    jumpVirtualMatch(st, root);
    setTimeout(() => markReqWindowHits(root, state.reqFindQ, state.reqFindCs, 0, state.reqFindRe), 60);
    return;
  }
  const hits = root.querySelectorAll('.hit');
  if(!hits.length) return;
  state.reqFindCur = (state.reqFindCur + delta + hits.length) % hits.length;
  hits.forEach((h, i) => h.classList.toggle('cur', i === state.reqFindCur));
  const cntEl = $('#reqFindCount');
  if(cntEl) cntEl.textContent = `${state.reqFindCur + 1}/${hits.length}`;
  ensureHitVisible(hits[state.reqFindCur]);
}

function bindReqFindEvents(){
  const inp = $('#reqFindInput');
  if(inp && !inp.dataset.bound){
    inp.dataset.bound = '1';
    inp.addEventListener('input', () => {
      state.reqFindQ = inp.value; state.reqFindCur = 0; applyReqFind();
    });
    inp.addEventListener('keydown', (e) => {
      if(e.key === 'Enter'){ e.preventDefault(); reqFindStep(e.shiftKey ? -1 : 1); }
      else if(e.key === 'Escape'){ e.preventDefault(); toggleFind('req'); }
    });
  }
  const aa = $('#reqFindAa');
  if(aa && !aa.dataset.bound){
    aa.dataset.bound = '1';
    aa.onclick = () => {
      state.reqFindCs = !state.reqFindCs;
      aa.classList.toggle('on', state.reqFindCs);
      state.reqFindCur = 0;
      applyReqFind();
    };
  }
  const reBtn = $('#reqFindRe');
  if(reBtn && !reBtn.dataset.bound){
    reBtn.dataset.bound = '1';
    reBtn.onclick = () => {
      state.reqFindRe = !state.reqFindRe;
      reBtn.classList.toggle('on', state.reqFindRe);
      state.reqFindCur = 0;
      applyReqFind();
    };
  }
  const pv = $('#reqFindPrev');
  if(pv && !pv.dataset.bound){ pv.dataset.bound = '1'; pv.onclick = () => reqFindStep(-1); }
  const nx = $('#reqFindNext');
  if(nx && !nx.dataset.bound){ nx.dataset.bound = '1'; nx.onclick = () => reqFindStep(1); }
  const cl = $('#reqFindClose');
  if(cl && !cl.dataset.bound){ cl.dataset.bound = '1'; cl.onclick = () => toggleFind('req'); }
  const aaState = $('#reqFindAa');
  if(aaState) aaState.classList.toggle('on', !!state.reqFindCs);
  const reState = $('#reqFindRe');
  if(reState) reState.classList.toggle('on', !!state.reqFindRe);
}

// 查找框开关（按面板）
function toggleFind(which){
  if(which === 'req'){
    // 「请求头」页签：外层栏整条隐藏（见 updateReqBarVis）⇒ Ctrl+F 走它内层标题行的查找
    if(state.reqTab === 'headers'){
      const f = state._detailCache;
      if(!f) return;
      // 已在查找中 ⇒ 再按 Ctrl+F 收起（与其它页签同语义；否则只能靠鼠标点标题行的找键退出）
      if(state.reqHdrFindOpen && state.reqHdrView === 'text'){ reqHdrTool('find', f); return; }
      if(state.reqHdrView !== 'text') reqHdrTool('text', f);   // 表格视图没有查找键，先切文本视图
      if(!state.reqHdrFindOpen) reqHdrTool('find', f);
      const hin = document.getElementById('reqHdrFindInput');
      if(hin){ hin.focus(); hin.select(); }
      return;
    }
    // 取反的基准是「当前页签上真正可见的查找态」：从「请求体（查找开着）」切到「参数」时
    // state.reqFindOpen 仍是 true 但栏已隐藏，若直接取反会让**第一次 Ctrl+F 无效**。
    const codeView = (state.reqTab === 'raw' || state.reqTab === 'body');
    const effOpen = codeView ? !!state.reqFindOpen : !!state.reqFindOnly;
    state.reqFindOpen = !effOpen;
    // 当前页签本无可操作项（栏会被隐藏）⇒ 临时只放出查找条；关查找即退场（切页签另在 syncReqChrome 里退场）
    if(state.reqFindOpen){
      const hasTabs = !!document.querySelector('#reqSubTabs .det-tab');
      state.reqFindOnly = !codeView && !hasTabs;
    } else {
      state.reqFindOnly = false;
    }
    updateReqBarVis();
    const inp = $('#reqFindInput');
    if(state.reqFindOpen && inp){
      inp.value = state.reqFindQ;
      inp.focus();
      inp.select();
    }
    state.reqFindCur = 0;
    applyReqFind();
    return;
  }
  // ：响应侧与请求侧同构（Aa / .* / ↑↓ / 计数 / ×）
  const bar = $('#respFindBar');
  if(!bar) return;
  state.respFindOpen = !state.respFindOpen;
  bar.classList.toggle('show', state.respFindOpen);
  updateRespBarVis();      // 非三档页签下 → 临时只放查找框
  if(state.respFindOpen){
    const inp = $('#respVSearch');
    if(inp){ inp.value = state.respFindQ || ''; inp.focus(); inp.select(); }
    state.respFindCur = 0;
    applyRespFind();
  } else { clearSearchHighlight(); }
}

// ============================================================
// 需求6：Ctrl+F 区域感知搜索
// 焦点在会话列表 → 呼出列表搜索条（在 URL/方法/状态等列里查并高亮跳转）
// 焦点在请求面板 → 打开请求面板查找条
// 焦点在响应面板 → 打开响应面板查找条
// 作用域判定复用 bindListKeyboard 中维护的 state.lastArea / lastDetailPane。
// ============================================================

// Ctrl+F 主入口：按区域分发
function onFindShortcut(){
  if(state.lastArea === 'list'){
    toggleListFind();
  } else {
    toggleFind(state.lastDetailPane === 'req' ? 'req' : 'resp');
  }
}

// 统一 tab 滑动指示器：list / bar / pill / rail 四种形态共用几何与动效。
// 只在「用户切 tab」时滑动；首次渲染、数据刷新、容器尺寸变化一律瞬时落位（.still），
// 否则滑块会从左上角飞出或跟着重排漂移。几何全部走 --ind-* 自定义属性，不写内联样式。
function syncTabIndicator(box, opts){
  if(!box) return;
  opts = opts || {};
  const variant = opts.variant || 'list';
  const activeSel = opts.activeSel || '.active';
  let ind = box.querySelector(':scope > .qtab-ind');
  if(!ind){
    ind = document.createElement('span');
    ind.setAttribute('aria-hidden', 'true');
    box.insertBefore(ind, box.firstChild);
  } else if(ind !== box.firstChild){
    box.insertBefore(ind, box.firstChild);
  }
  if(!ind.classList.contains('qtab-ind')) ind.className = 'qtab-ind qtab-ind-' + variant;
  const active = box.querySelector(activeSel);
  if(!active || (active.offsetWidth === 0 && active.offsetHeight === 0)){
    ind.classList.remove('on');
    box.classList.remove('has-ind');
    box._indKey = null;
    box._indRect = null;
    return;
  }
  // 读写分离：与 active 几何同批次读取容器尺寸，避免写入 --ind-* 后再次读 clientWidth 触发二次强制布局。
  const boxSz = box.clientWidth + 'x' + box.clientHeight;
  let target;
  if(variant === 'bar'){
    const ix = opts.insetX || 0;
    const bh = opts.barH || 3;
    target = {
      x: active.offsetLeft + ix,
      y: active.offsetTop + active.offsetHeight - bh,
      w: Math.max(0, active.offsetWidth - ix * 2),
      h: bh,
    };
  } else {
    target = { x: active.offsetLeft, y: active.offsetTop, w: active.offsetWidth, h: active.offsetHeight };
  }
  const curKey = (opts.keyAttr && active.getAttribute(opts.keyAttr)) || active.id || active.textContent;
  const oldKey = opts.prevKey !== undefined ? opts.prevKey : box._indKey;
  const oldRect = opts.prevRect !== undefined ? opts.prevRect : box._indRect;
  const shouldSlide = !!opts.animate && !!oldKey && oldKey !== curKey && !!oldRect &&
    (oldRect.w > 0 || oldRect.h > 0);
  const sameRect = !!oldRect && oldRect.x === target.x && oldRect.y === target.y
    && oldRect.w === target.w && oldRect.h === target.h;
  if(!shouldSlide && oldKey === curKey && sameRect && ind.classList.contains('on') && box.classList.contains('has-ind')){
    box._indOpts = opts;
    box._indSize = boxSz;
    return;
  }
  const put = (r) => {
    ind.style.setProperty('--ind-x', r.x + 'px');
    ind.style.setProperty('--ind-y', r.y + 'px');
    ind.style.setProperty('--ind-w', r.w + 'px');
    ind.style.setProperty('--ind-h', r.h + 'px');
  };
  if(shouldSlide){
    // 先瞬定在旧位置，撤掉 .still 后再写目标：位移与宽度才会走同一条过渡。
    ind.classList.add('still', 'on');
    put(oldRect);
    void ind.offsetWidth;
    ind.classList.remove('still');
    box.classList.add('has-ind');
    put(target);
  } else {
    // 首次 / 同 key / 非交互刷新：保持 .still 瞬时落位，省去强制同步布局（下次滑动时会自行撤 .still）。
    ind.classList.add('still');
    put(target);
    box.classList.add('has-ind');
    ind.classList.add('on');
  }
  box._indKey = curKey;
  box._indRect = target;
  box._indOpts = opts;
  box._indSize = boxSz;
  if(!box._indRO && typeof ResizeObserver === 'function'){
    box._indRO = new ResizeObserver(function(){
      if(!box._indOpts) return;
      const sz = box.clientWidth + 'x' + box.clientHeight;
      if(sz === box._indSize) return;
      box._indSize = sz;
      // 容器尺寸变化只做瞬时重对齐，不播滑动，避免和用户操作抢动画。
      syncTabIndicator(box, Object.assign({}, box._indOpts, { animate: false, prevRect: undefined, prevKey: undefined }));
    });
    box._indRO.observe(box);
  }
}
// 非动画的程序化滑块对齐合并到 rAF，避免在 DOM 写入流中间同步读 offsetLeft/offsetWidth 引发整树强制布局。
function scheduleTabIndicator(box, opts){
  if(!box) return;
  if((opts && opts.animate) || typeof requestAnimationFrame !== 'function'){
    if(box._indSyncRaf){ cancelAnimationFrame(box._indSyncRaf); box._indSyncRaf = 0; }
    syncTabIndicator(box, opts);
    return;
  }
  box._indPendingOpts = opts;
  if(box._indSyncRaf) return;
  box._indSyncRaf = requestAnimationFrame(() => {
    box._indSyncRaf = 0;
    const o = box._indPendingOpts;
    box._indPendingOpts = null;
    if(o && box.isConnected) syncTabIndicator(box, o);
  });
}
window.syncTabIndicator = syncTabIndicator;
window.scheduleTabIndicator = scheduleTabIndicator;

// ---------- 资源类型筛选行（协议 / 内容类型 / 状态码 三个多选下拉） ----------
function getKindQfGroups(){
  return [['proto', QI18N.t('col.proto')], ['mime', QI18N.t('ms.content_type')], ['status', QI18N.t('fl.find_status')]];
}
Object.defineProperty(window, 'KIND_QF_GROUPS', { get: getKindQfGroups, configurable: true });

function kindFilterConfig(g){
  const items = KIND_LIST.filter(([k]) => qfGroupOf(k) === g).map(([k, label]) => ({ key: k, label }));
  const ensure = () => {
    if(!state.qf) state.qf = { proto: new Set(), mime: new Set(), status: new Set() };
    if(!state.qf[g]) state.qf[g] = new Set();
    return state.qf[g];
  };
  return {
    allLabel: QI18N.t('common.all'),
    items,
    selected: () => (state.qf && state.qf[g]) || new Set(),
    onClearAll: () => { ensure().clear(); onKindFilterChange(); },
    onToggle: (key) => {
      const s = ensure();
      if(s.has(key)) s.delete(key); else s.add(key);
      onKindFilterChange();
    },
  };
}

function onKindFilterChange(){
  syncKindBar(true);
  renderList();
  updateListStats(null);
}

function clearKindFilters(){
  state.qf = { proto: new Set(), mime: new Set(), status: new Set() };
  if(window.LAYER) LAYER.closeById('qmselPop');
  if(window.QMSEL) QMSEL.close();
  syncKindBar(true);
  renderList();
  updateListStats(null);
}

function kindFilterKeydown(ev, btn, g){
  const open = !!(window.QMSEL && QMSEL.isOpen() && QMSEL.trigger() === btn);
  if(ev.key === 'ArrowDown' || ev.key === 'ArrowUp'){
    ev.preventDefault(); ev.stopPropagation();
    if(!open && window.QMSEL) QMSEL.open(btn, kindFilterConfig(g));
    else if(window.QMSEL) QMSEL.key(ev);
    return;
  }
  if(ev.key === 'Home' || ev.key === 'End'){
    if(open && window.QMSEL) QMSEL.key(ev);
    return;
  }
  if(ev.key === 'Enter' || ev.key === ' '){
    ev.preventDefault(); ev.stopPropagation();
    if(open && window.QMSEL) QMSEL.key(ev);
    else if(window.QMSEL) QMSEL.open(btn, kindFilterConfig(g));
    return;
  }
  if(ev.key === 'Tab'){
    if(open && window.QMSEL) QMSEL.key(ev);
    return;
  }
  if(open && ev.key.length === 1 && window.QMSEL) QMSEL.key(ev);
}

function kindMotionReduced(){
  if(document.body && document.body.classList.contains('motion-reduced')) return true;
  try{
    return !!(document.body && document.body.dataset.motion === 'system' &&
      window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches);
  }catch(e){ return false; }
}

function cancelKindWidthWatch(btn){
  if(!btn) return;
  if(btn._kwRaf){ cancelAnimationFrame(btn._kwRaf); btn._kwRaf = 0; }
  if(btn._kwCancel){ btn._kwCancel(); btn._kwCancel = null; }
  btn.classList.remove('is-width-anim', 'kf-val-enter');
}

function kindBtnValText(btn){
  if(!btn || !btn.classList.contains('has-val')) return '';
  const el = btn.querySelector('[data-qfval], [data-qfsaved-val]');
  return el ? (el.textContent || '') : '';
}

function animateKindWidths(btns, before, apply){
  const prevVals = before ? btns.map(kindBtnValText) : null;
  btns.forEach(btn => {
    cancelKindWidthWatch(btn);
    btn.style.transition = 'none';
    btn.style.width = '';
  });
  apply();
  const reduced = kindMotionReduced();
  btns.forEach((btn, i) => {
    if(!before || reduced){
      btn.style.width = '';
      btn.style.transition = '';
      return;
    }
    const target = btn.getBoundingClientRect().width;
    const from = before[i];
    if(!from || Math.abs(target - from) < 0.5){
      btn.style.width = '';
      btn.style.transition = '';
      return;
    }
    const nextVal = kindBtnValText(btn);
    const valChanged = !!nextVal && nextVal !== (prevVals ? prevVals[i] : '');
    btn.classList.add('is-width-anim');
    if(valChanged) btn.classList.add('kf-val-enter');
    btn.style.width = from + 'px';
    void btn.offsetWidth;
    btn.style.transition = '';
    btn._kwRaf = requestAnimationFrame(() => {
      btn._kwRaf = 0;
      btn.style.width = target + 'px';
      const finish = () => {
        btn._kwCancel = null;
        btn.classList.remove('is-width-anim', 'kf-val-enter');
        btn.style.width = '';
        btn.style.transition = '';
      };
      if(window.QMOTION && typeof QMOTION.waitTransition === 'function'){
        btn._kwCancel = QMOTION.waitTransition(btn, 'width', QMOTION.dur('--m-base', 220) + 140, finish);
      } else {
        let done = false;
        const onEnd = (ev) => {
          if(ev && (ev.target !== btn || ev.propertyName !== 'width')) return;
          if(done) return;
          done = true;
          clearTimeout(t);
          btn.removeEventListener('transitionend', onEnd);
          finish();
        };
        const t = setTimeout(() => onEnd(null), 360);
        btn.addEventListener('transitionend', onEnd);
        btn._kwCancel = () => {
          if(done) return;
          done = true;
          clearTimeout(t);
          btn.removeEventListener('transitionend', onEnd);
        };
      }
    });
  });
}

function savedFilterConfig(){
  const list = state.savedFilters || [];
  return {
    singleSelect: true,
    emptyText: QI18N.t('ms.no_saved_cond'),
    allLabel: list.length ? QI18N.t('ms.any') : '',
    items: list.map((f, i) => ({ key: String(i), label: f.name || '' })),
    selected: () => {
      const idx = list.findIndex(f => isSavedFilterActive(f));
      return idx >= 0 ? new Set([String(idx)]) : new Set();
    },
    onClearAll: () => {
      const hit = list.find(f => isSavedFilterActive(f));
      if(hit){
        (state.findRules || []).forEach(r => { r.enabled = false; });
        renderFindRows();
        syncKindBar(true);
        renderList();
        updateListStats(null);
        scheduleSrvFind();
      }
    },
    onToggle: (key) => {
      const idx = parseInt(key, 10);
      if(!Number.isNaN(idx)) applySavedFilter(idx);
    },
    onDelete: (key) => {
      const idx = parseInt(key, 10);
      if(window.LAYER) LAYER.closeById('qmselPop');
      if(window.QMSEL) QMSEL.close();
      if(!Number.isNaN(idx)) deleteSavedFilter(idx);
    },
  };
}

function savedFilterKeydown(ev, btn){
  const open = !!(window.QMSEL && QMSEL.isOpen() && QMSEL.trigger() === btn);
  if(ev.key === 'ArrowDown' || ev.key === 'ArrowUp'){
    ev.preventDefault(); ev.stopPropagation();
    if(!open && window.QMSEL) QMSEL.open(btn, savedFilterConfig());
    else if(window.QMSEL) QMSEL.key(ev);
    return;
  }
  if(ev.key === 'Home' || ev.key === 'End'){
    if(open && window.QMSEL) QMSEL.key(ev);
    return;
  }
  if(ev.key === 'Enter' || ev.key === ' '){
    ev.preventDefault(); ev.stopPropagation();
    if(open && window.QMSEL) QMSEL.key(ev);
    else if(window.QMSEL) QMSEL.open(btn, savedFilterConfig());
    return;
  }
  if(ev.key === 'Tab'){
    if(open && window.QMSEL) QMSEL.key(ev);
    return;
  }
  if(open && ev.key.length === 1 && window.QMSEL) QMSEL.key(ev);
}

function syncKindBar(animate){
  const bar = $('#kindBar');
  if(!bar) return;
  const btns = Array.from(bar.querySelectorAll('.kind-filter-btn'));
  if(!btns.length) return;
  const before = animate ? btns.map(btn => btn.getBoundingClientRect().width) : null;
  animateKindWidths(btns, before, () => {
    btns.forEach(btn => {
      if(btn.dataset.qfsavedBtn){
        const hit = (state.savedFilters || []).find(f => isSavedFilterActive(f));
        const has = !!hit;
        const val = btn.querySelector('[data-qfsaved-val]');
        btn.classList.toggle('has-val', has);
        if(val) val.textContent = has ? (hit.name || '') : '';
        btn.setAttribute('aria-label', QI18N.t('ms.saved_cond_aria', { name: has ? (hit.name || '') : QI18N.t('ms.not_selected') }));
        return;
      }
      const g = btn.dataset.qfgroup;
      const title = (KIND_QF_GROUPS.find(x => x[0] === g) || ['', ''])[1];
      const s = (state.qf && state.qf[g]) || new Set();
      const labels = [];
      s.forEach(k => {
        const item = KIND_LIST.find(([key]) => key === k);
        if(item) labels.push(item[1]);
      });
      const has = labels.length > 0;
      const val = btn.querySelector('[data-qfval]');
      btn.classList.toggle('has-val', has);
      if(val) val.textContent = has ? (labels.length === 1 ? labels[0] : QI18N.t('ms.n_items', { n: labels.length })) : '';
      btn.setAttribute('aria-label', QI18N.t('ms.filter_aria_val', { title: title, val: has ? labels.join(', ') : QI18N.t('common.all') }));
    });
    const clearBtn = bar.querySelector('[data-qfclear]');
    if(clearBtn) clearBtn.disabled = qfIsEmpty();
  });
}

function renderKindBar(){
  const bar = $('#kindBar');
  if(!bar) return;
  if(window.LAYER) LAYER.closeById('qmselPop');
  if(window.QMSEL) QMSEL.close();
  // 原地更新分支：结构已存在时直接更新标签文案与提示，避免切语言/切 Tab 时整栏销毁重建闪烁，
  // 且字数变化时复用 animateKindWidths 平滑伸缩宽度（对齐全局 --m-base / --ease-move 动效）。
  const existingGroupBtns = Array.from(bar.querySelectorAll('.kind-filter-btn[data-qfgroup]'));
  const existingClearBtn = bar.querySelector('[data-qfclear]');
  const existingSavedBtn = bar.querySelector('[data-qfsaved-btn]');
  const existingSaveBtn = bar.querySelector('[data-qfsave]');
  if(existingGroupBtns.length === KIND_QF_GROUPS.length && existingClearBtn && existingSavedBtn && existingSaveBtn){
    const allBtns = Array.from(bar.querySelectorAll('.kind-filter-btn'));
    const animateResize = !!window.__qingLangSwitching && !kindMotionReduced();
    const beforeW = animateResize ? allBtns.map(b => b.getBoundingClientRect().width) : null;
    animateKindWidths(allBtns, beforeW, () => {
      KIND_QF_GROUPS.forEach(([g, title], idx) => {
        const btn = existingGroupBtns[idx];
        if(!btn || btn.dataset.qfgroup !== g) return;
        const nm = btn.querySelector('.kf-name');
        if(nm && nm.textContent !== title) nm.textContent = title;
      });
      existingClearBtn.textContent = QI18N.t('ms.clear_filter');
      existingClearBtn.setAttribute('data-tip', QI18N.t('ms.clear_all_filters_tip'));
      const savedNm = existingSavedBtn.querySelector('.kf-name');
      const savedTitle = QI18N.t('ms.saved_cond');
      if(savedNm && savedNm.textContent !== savedTitle) savedNm.textContent = savedTitle;
      existingSaveBtn.textContent = QI18N.t('ms.save_cond');
      existingSaveBtn.setAttribute('data-tip', QI18N.t('ms.save_cond_tip'));
      syncKindBar(false);
    });
    return;
  }
  if(!bar._qFilterKeys){
    bar._qFilterKeys = true;
    bar.addEventListener('focusin', function(e){
      const leftBox = bar.querySelector('.kindbar-left');
      if(leftBox && e.target && e.target.matches && e.target.matches('.kindbar-left .kind-filter-btn, [data-qfclear]')){
        revealHorizontalItem(leftBox, e.target, 0);
      }
    });
  }
  const focused = (bar.contains(document.activeElement) && document.activeElement.matches && document.activeElement.matches('.kind-filter-btn')) ? document.activeElement : null;
  const focusGroup = focused ? focused.dataset.qfgroup : null;
  const focusSaved = !!(focused && focused.dataset.qfsavedBtn);
  const prevLeft = bar.querySelector('.kindbar-left');
  const scroll = prevLeft ? prevLeft.scrollLeft : 0;
  let html = '<div class="kindbar-left">';
  KIND_QF_GROUPS.forEach(([g, title]) => {
    html += `<span class="kind-dd-anchor">`
      + `<button type="button" class="qsel-btn kind-filter-btn" data-qfgroup="${g}" aria-haspopup="listbox" aria-expanded="false" aria-controls="qmselPop" aria-label="${esc(QI18N.t('ms.filter_aria', { title: title }))}">`
      + `<span class="qsel-lbl kind-filter-lbl"><span class="kf-name">${title}</span><span class="kf-sep">·</span><span class="kf-val" data-qfval="${g}"></span></span>`
      + `<svg class="qsel-car" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><use href="/web/icons/sprite.svg#ui_chevron_down"/></svg>`
      + `</button></span>`;
  });
  html += '<button type="button" class="btn sm kind-clear-btn" data-qfclear="1" data-tip="' + esc(QI18N.t('ms.clear_all_filters_tip')) + '">' + esc(QI18N.t('ms.clear_filter')) + '</button>';
  html += '</div>';
  html += '<div class="kindbar-right">';
  html += '<span class="ksep"></span>';
  html += `<span class="kind-dd-anchor">`
    + `<button type="button" class="qsel-btn kind-filter-btn kind-saved-btn" data-qfsaved-btn="1" aria-haspopup="listbox" aria-expanded="false" aria-controls="qmselPop" aria-label="${esc(QI18N.t('ms.saved_cond'))}">`
    + `<span class="qsel-lbl kind-filter-lbl"><span class="kf-name">${esc(QI18N.t('ms.saved_cond'))}</span><span class="kf-sep">·</span><span class="kf-val" data-qfsaved-val="1"></span></span>`
    + `<svg class="qsel-car" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><use href="/web/icons/sprite.svg#ui_chevron_down"/></svg>`
    + `</button></span>`;
  html += '<button type="button" class="btn sm kind-save-btn" data-qfsave="1" data-tip="' + esc(window.QPLAT && QPLAT.formatShortcutText ? QPLAT.formatShortcutText(QI18N.t('ms.save_cond_tip')) : QI18N.t('ms.save_cond_tip')) + '">' + esc(QI18N.t('ms.save_cond')) + '</button>';
  html += '</div>';
  bar.innerHTML = html;
  const leftBox = bar.querySelector('.kindbar-left');
  if(leftBox){
    bindHorizontalWheel(leftBox);
    leftBox.scrollLeft = scroll;
  }
  const clearBtn = bar.querySelector('[data-qfclear]');
  if(clearBtn) clearBtn.onclick = clearKindFilters;
  const saveBtn = bar.querySelector('[data-qfsave]');
  if(saveBtn) saveBtn.onclick = () => saveSearchFilter();
  bar.querySelectorAll('.kind-filter-btn[data-qfgroup]').forEach(btn => {
    const g = btn.dataset.qfgroup;
    btn.onclick = (ev) => {
      ev.stopPropagation();
      if(window.QMSEL) QMSEL.toggle(btn, kindFilterConfig(g));
    };
    btn.onkeydown = (ev) => kindFilterKeydown(ev, btn, g);
  });
  const savedBtn = bar.querySelector('[data-qfsaved-btn]');
  if(savedBtn){
    savedBtn.onclick = (ev) => {
      ev.stopPropagation();
      if(window.QMSEL) QMSEL.toggle(savedBtn, savedFilterConfig());
    };
    savedBtn.onkeydown = (ev) => savedFilterKeydown(ev, savedBtn);
  }
  syncKindBar(false);
  if(focusGroup){
    const next = bar.querySelector(`.kind-filter-btn[data-qfgroup="${focusGroup}"]`);
    if(next) next.focus({ preventScroll: true });
  } else if(focusSaved && savedBtn){
    savedBtn.focus({ preventScroll: true });
  }
}

// ---------- B2-2：保存条件（保存的搜索条件落在快捷筛选栏）----------
// {name, options:{options:[{type, payload:{keyword,caseSensitive,deepSearch,matchType}, isEnabled}], logic}}
//
// ⚠ 取值表里只有 type:"url" 与 matchType:"contains" 是**实测值**（本机 94 份备份里唯一一条样本）。
// 其余标识符按两面夹逼【推断】补齐：
// 见 SPEC/ref §10
// （shared_preferences.json → flutter.captureSearchOptions：all/url/reqBody/resBody/resHeader/
// reqMime/reqHeader/resMime/remoteAddress/localAddress/comment/console）——
// 它正好不含方法/状态码/高亮/拦截器四项，而那四项是选择型、不缓存关键词，互补得严丝合缝；
// server/client/reqType/respType/note 与 remoteAddress/localAddress/reqMime/resMime/comment 一一对应。
// · 那四个选择型字段（方法/状态码/高亮/拦截器）与 10 种 matchType 的否定形式没有观测值，按同名风格补。
// 编码与解码共用下面这两张表 ⇒ 本工具「保存→应用」的往返永远精确；
const FIND_TO_RQ = {
  all:'all', url:'url', method:'method', status:'status',
  reqType:'reqMime', respType:'resMime', reqHeader:'reqHeader', reqBody:'reqBody',
  respHeader:'resHeader', respBody:'resBody', server:'remoteAddress', client:'localAddress',
  highlight:'highlight', interceptor:'interceptor', note:'comment', console:'console',
};
const FIND_OP_TO_RQ = {
  contains:'contains', ncontains:'notContains', eq:'equals', neq:'notEquals',
  startsWith:'startsWith', endsWith:'endsWith',
  wildcard:'wildcard', nwildcard:'notWildcard', regex:'regex', nregex:'notRegex',
};
const RQ_TO_FIND = (() => { const m = {}; for(const k in FIND_TO_RQ) m[FIND_TO_RQ[k]] = k; return m; })();
const RQ_OP_TO_FIND = (() => { const m = {}; for(const k in FIND_OP_TO_RQ) m[FIND_OP_TO_RQ[k]] = k; return m; })();
// 这里用逗号拼起来【推断】—— 这几类的取值都出自固定列表、本身不含逗号，往返不会歧义。
const RQ_MULTI_SEP = ',';

function rqOptFromRule(r){
  const multi = !!FIND_PICK_FIELDS[r.field];
  const kw = multi ? (Array.isArray(r.value) ? r.value.join(RQ_MULTI_SEP) : String(r.value || ''))
                   : String(r.value || '');
  return {
    type: FIND_TO_RQ[r.field] || 'all',
    payload: { keyword: kw, caseSensitive: !!r.cs, deepSearch: !!r.deep, matchType: FIND_OP_TO_RQ[r.op] || 'contains' },
    isEnabled: !!r.enabled,
  };
}
function rqRuleFromOpt(o){
  const p = (o && o.payload) || {};
  const field = RQ_TO_FIND[o && o.type] || 'all';
  const kw = String(p.keyword == null ? '' : p.keyword);
  return {
    enabled: !o || o.isEnabled !== false,
    field,
    op: RQ_OP_TO_FIND[p.matchType] || 'contains',
    value: FIND_PICK_FIELDS[field] ? kw.split(RQ_MULTI_SEP).filter(v => v !== '') : kw,
    cs: !!p.caseSensitive,
    deep: !!p.deepSearch,
  };
}
// logic:0 = 与【推断】（全库只观测到 0，文档也说每组默认「与」；qing 的搜索行本来就全是「与」）。
function findOptionsNow(){
  const rules = (state.findRules || []).filter(findRuleActive);
  // logic：0 = 与（默认），1 = 或。
  // 数据结构与前端筛选器状态同构，确保「保存条件 → 应用」无损往返。
  return { options: rules.map(rqOptFromRule), logic: state.findOrMode ? 1 : 0 };
}
// 需求：已保存条件带**唯一 id**（内存态）—— 高亮认 id，不再按内容比较
// （内容相同的两条以前会同时亮）。id 不进 PUT 载荷（savedFiltersWire 会剥掉），
// 加载时给老数据补发，所以每次会话内的 id 稳定、跨重启重新生成（与高亮不持久化一致）。
function savedFilterNewId(){
  return 'sf' + Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
}
// savedFiltersWire 落盘与上送前剥离仅用于内存索引的临时 id，保持存储 schema 精简稳定。
function savedFiltersWire(){
  return (state.savedFilters || []).map(f => ({ name: f.name, options: f.options }));
}
// 「这条保存条件当前是否被选中」= id 命中 **且** 内容仍在生效。
// 带内容判断是必要的：用户改了搜索内容后高亮必须熄灭（onFindRuleChange 会清 id，这里再兜一层）。
// 定板：**纯实时推导**，不再靠 activeSavedFilterId 记忆。
// 旧实现是双条件（id 命中 + 内容一致），两个方向都错：
// ① 改一下条件就清 id（onFindRuleChange），改回原值也不会重新点亮；
// ② 「＋」新增空行不调 onFindRuleChange，于是旧高亮一直留着。
// 现在高亮完全由「当前条件 == 这条保存内容」算出：改了不匹配就灭，改回去又亮。
// 代价（已定板接受）：内容相同的两条会同时亮 —— 那本就是同一个条件。
function isSavedFilterActive(f){
  if(!f) return false;
  return savedFilterIsCurrent(f);
}
// ：比较前先**归一化** —— 多值排序、字符串去首尾空白。
// 否则 [a,b] 与 [b,a]、"abc" 与 "abc " 会被判成不同条件，高亮无意义地熄灭。
//
// ⚠ 判据必须是**字段类型**，不能看「值里有没有逗号」：
// url / reqBody 这类**单值**字段的内容本身就可以含逗号，
// 例如 `url contains "b,a"` 与 `"a,b"` 是两个不同条件，
// 若按「含逗号就拆开排序」会被归一化成同一个 ⇒ chip 误保持高亮。
// 多值字段的权威定义见 FIND_PICK_FIELDS（method/status/highlight/interceptor），
// 编码侧 rqOptFromRule 也是按它 join 的，两边必须同源。
const RQ_MULTI_TYPES = (() => {
  const m = {};
  for(const k in FIND_PICK_FIELDS){ if(FIND_TO_RQ[k]) m[FIND_TO_RQ[k]] = 1; }
  return m;
})();
function normFindOpts(list){
  return (list || []).map(function(o){
    const p = (o && o.payload) || {};
    const type = String((o && o.type) || '');
    let kw = String(p.keyword == null ? '' : p.keyword);
    if(RQ_MULTI_TYPES[type]){
      // 多值字段：逗号是分隔符 ⇒ 排序后比较，顺序不影响「是不是同一个条件」
      kw = kw.split(RQ_MULTI_SEP).map(function(v){ return v.trim(); })
             .filter(function(v){ return v !== ''; }).sort().join(RQ_MULTI_SEP);
    } else {
      // 单值字段：整体 trim，绝不按逗号拆分
      kw = kw.trim();
    }
    return {
      type: type,
      isEnabled: !o || o.isEnabled !== false,
      payload: {
        keyword: kw,
        caseSensitive: !!p.caseSensitive,
        deepSearch: !!p.deepSearch,
        matchType: String(p.matchType || ''),
      },
    };
  });
}
function savedFilterIsCurrent(f){
  const now = findOptionsNow();
  if(!now.options.length) return false;
  try{
    const fo = (f && f.options) || {};
    // 需求4：logic（与/或）也要一起比，否则「已应用」标记会在切模式后仍亮着
    return JSON.stringify(normFindOpts(fo.options || [])) === JSON.stringify(normFindOpts(now.options))
      && (fo.logic === 1) === (now.logic === 1);
  }catch(e){ return false; }
}
async function saveSearchFilter(){
  const now = findOptionsNow();
  if(!now.options.length){ toast(QI18N.t('ms.config_cond_first')); return; }
  const name = await openNameDialog({ title:QI18N.t('ms.save_cond'), label:QI18N.t('ms.cond_name'), placeholder:QI18N.t('ms.cond_name_ph') });
  if(!name) return;
  state.savedFilters = (state.savedFilters || []).filter(f => f.name !== name);
  const id = savedFilterNewId();
  state.savedFilters.push({ id, name, options: now });
  // ：刚保存 = 内容与当前条件一致 ⇒ chip 会由 isSavedFilterActive 自动点亮。
  renderKindBar();
  listuiPush({ filters: savedFiltersWire() });
  toast(QI18N.t('ms.cond_saved_bar'));
}
// 应用一条已存条件：**替换**当前搜索条件，并把搜索行展开 ——
// 展开是为了让用户看得见到底应用了什么（条件永远可见可改，不做黑盒筛选）。
// ：chip 是否高亮由 isSavedFilterActive 按内容实时算出，这里不再维护任何 id。
function applySavedFilter(i){
  const f = (state.savedFilters || [])[i];
  if(!f) return;
  // 再点一次已选中的条件 = 取消选中：禁用全部条件（内容保留在搜索行里，可见可改可再启用），
  // chip 高亮由 isSavedFilterActive 判定，取消后自然熄灭。
  if(isSavedFilterActive(f)){
    // ：不再清 activeSavedFilterId（该字段已废弃）；禁用全部条件后
    // isSavedFilterActive 自然算出 false，chip 自动熄灭。
    (state.findRules || []).forEach(r => { r.enabled = false; });
    renderFindRows();
    syncKindBar(true);
    renderList(); updateListStats(null);
    scheduleSrvFind();   // 无 active 服务端规则 ⇒ runSrvFind 内部走 clearSrvFind，恢复纯本地
    return;
  }
  const items = ((f.options || {}).options) || [];
  const allRules = items.map(rqRuleFromOpt).filter(r => findRuleActive(r));
  // 需求：搜索条件上限 10 条 —— 已存条件可能更多（历史快照 / 手改 / 跨机），
  // 截断并如实告知，绝不静默丢条件。
  const rules = allRules.slice(0, FIND_MAX_RULES);
  state.findRules = rules.length ? rules : [newFindRule()];
  // ：不再写 activeSavedFilterId —— 应用后 chip 是否亮由内容比较实时算出。
  // 需求4：保存的条件带着「与/或」（logic）一起取回 —— 直接置位而不是走 toggleListFind，
  // 那个函数在「关→开」时会复位「或」，会把刚取回的 logic 抹掉。
  state.findOrMode = !!(f.options && f.options.logic === 1);
  state.findRowsOpen = true;
  renderFindRows();
  syncKindBar(true);
  renderList(); updateListStats(null);
  scheduleSrvFind();   // 已存条件里可能有头/体类服务端字段
  if(allRules.length > FIND_MAX_RULES) toast(QI18N.t('ms.cond_truncated', { n: allRules.length, max: FIND_MAX_RULES }));
}
async function deleteSavedFilter(i){
  const f = (state.savedFilters || [])[i];
  if(!f) return;
  const _okDel = await openConfirm({ text: QI18N.t('ms.cond_del_confirm', { name: f.name || '' }), okText: QI18N.t('common.delete') });
  if(!_okDel) return;
  state.savedFilters.splice(i, 1);
  renderKindBar();
  listuiPush({ filters: savedFiltersWire() });
  toast(QI18N.t('ms.cond_deleted'));
}
// ---------- 结构化搜索行（Ctrl+F 唤出） ----------
let listFindQuery = '';   // 兼容旧引用（新版不再使用高亮跳转）

// 仅原地刷新已保存条件触发器的选中态与文案，避免每次输入/勾选都重建整条 #kindBar。
function syncSavedFilterHighlights(){
  const bar = $('#kindBar');
  if(!bar) return;
  const savedBtn = bar.querySelector('[data-qfsaved-btn]');
  if(!savedBtn){ renderKindBar(); return; }
  syncKindBar(false);
}

function toggleListFind(){
  state.findRowsOpen = !state.findRowsOpen;
  if(state.findRowsOpen && !(state.findRules || []).length){
    state.findRules = [newFindRule()];
  }
  if(!state.findRowsOpen){
    const hadActiveRule = (state.findRules || []).some(findRuleActive);
    const sf = state.srvFind;
    const hadSrvState = !!(sf && (sf.ids !== null || sf.pending || sf.err));
    const hadOr = !!state.findOrMode;
    // 关闭时让所有条件失效（保留已填内容，下次打开还在）
    (state.findRules || []).forEach(r => { r.enabled = false; });
    state.findOrMode = false;   // 「或」不持久化，关掉搜索行就回到「且」
    clearTimeout(_findApplyTimer);
    clearTimeout(_srvFindTimer);
    if(hadActiveRule || hadSrvState || hadOr){
      clearSrvFind({ skipRender: true });   // 合并到下方唯一一次重渲染，避免双重全量 renderList
      renderList(); updateListStats(null);
      syncSavedFilterHighlights();
    } else {
      clearSrvFind({ skipRender: true });
    }
  }
  renderFindRows();
  if(state.findRowsOpen){
    const inp = $('#findRows .fr-input');
    if(inp) inp.focus();
    const hasSrv = (state.findRules || []).some(r => findRuleActive(r) && findRuleIsServerBatch(r));
    if(hasSrv) scheduleSrvFind();   // 打开时仅当已有生效的服务端条件才触发远端搜索
  }
}
// openListFind 是 Ctrl+F 的专用入口：
// 语义 = 「确保搜索行开着 + 聚焦 + **全选已有内容**」，**不 toggle**。
// 为什么需要它：原先 Ctrl+F 直接调 toggleListFind，那是 toggle ——
// · 搜索行已开时按 Ctrl+F 会把它**关掉**（用户想的是「回到搜索框继续改」）
// · 打开时只 focus 不 select ⇒ 光标落在最前面，继续输入会把原条件**接在前面**
// 现在：已有内容就全选（直接打字即替换，符合桌面应用惯例）；空的话聚焦即可。
function openListFind(){
  if(!state.findRowsOpen) toggleListFind();   // 没开就打开（内部会渲染 + 聚焦）
  const inp = $('#findRows .fr-input');
  if(!inp) return;
  inp.focus();
  const v = inp.value || '';
  if(v.length){
    // 全选：下一次输入直接替换整个条件（而不是插到最前面）
    try { inp.select(); } catch(e) {}
  } else {
    // 空内容：把光标放到末尾，等价于「准备开始写」
    try { const n = v.length; inp.setSelectionRange(n, n); } catch(e) {}
  }
}
function closeListFind(){ if(state.findRowsOpen) toggleListFind(); }
// 兼容旧调用点
function clearListFind(){}
function applyListFind(){}

function renderFindRows(){
  const box = $('#findRows');
  if(!box) return;
  if(!state.findRowsOpen){
    // 收起交由 CSS .findrows[hidden] 的真实高度 + allow-discrete 过渡平滑收拢（不立刻清空 innerHTML，避免退场变空闪）
    box.hidden = true;
    return;
  }
  box.hidden = false;
  // （需求③）：开着就必须**至少一条**条件行，否则会留下一段只有 padding 的空白条；
  // 而 Ctrl+F（openListFind）见「已打开」就不会重建它 ⇒ 搜索框唤不出来。
  if(!(state.findRules || []).length) state.findRules = [newFindRule()];
  box.innerHTML = (state.findRules || []).map(renderFindRow).join('');
  qsEnhance(box);             // 统一下拉：搜索行的字段/运算下拉
  // （数据同构）：批次索引已含头、正文走分块深搜，旧「此存档不含正文/头，
  // 这类条件对历史无效」提示已过期，删除（用户定板）。
  bindFindRowEvents();
}
function renderFindRow(r, i){
  const pick = !!FIND_PICK_FIELDS[r.field];
  const ops = pick ? FIND_OPS_TWO : FIND_OPS;
  const atMax = (state.findRules || []).length >= FIND_MAX_RULES;
  const fieldHtml = FIND_FIELDS.map(([v, label]) =>
    `<option value="${v}"${r.field === v ? ' selected' : ''}>${label}</option>`).join('');
  const opHtml = ops.map(([v, label]) =>
    `<option value="${v}"${r.op === v ? ' selected' : ''}>${label}</option>`).join('');
  let valHtml;
  if(pick){
    const tags = (Array.isArray(r.value) ? r.value : []).map(v =>
      `<span class="fr-tag">${esc(v)}<span class="x" data-rmv="${esc(v)}">×</span></span>`).join('');
    const trigger = '<span class="fr-pick" data-pick="1" tabindex="0" role="button" aria-label="' + esc(QI18N.t('ms.add_filter_val_aria')) + '">' + (tags ? '+' : esc(QI18N.t('fx.click_add_val'))) + '</span>';
    valHtml = tags + trigger;
  } else {
    valHtml = `<input data-qsearch class="fr-input" placeholder="${esc(QI18N.t('ms.search_content_ph'))}" spellcheck="false" autocomplete="off" value="${esc(r.value || '')}">`;
  }
  return `<div class="findrow" data-i="${i}">
    <input type="checkbox" class="fr-enable"${r.enabled ? ' checked' : ''} data-tip="${esc(QI18N.t('ms.enable_cond_tip'))}">
    <select data-qsel class="fr-field" data-tip="${esc(QI18N.t('ms.filter_field_tip'))}">${fieldHtml}</select>
    <select data-qsel class="fr-op" data-tip="${esc(QI18N.t('ms.cond_op_tip'))}">${opHtml}</select>
    <div class="fr-val">${valHtml}</div>
    <div class="fr-acts">
      <button class="fr-btn${r.deep ? ' on' : ''}" type="button" data-deep="1" data-tip="${esc(QI18N.t('ms.deep_search_tip'))}">${qSvg('ic_action_dig')}</button>
      <button class="fr-btn${r.cs ? ' on' : ''}" type="button" data-case="1" data-tip="${esc(QI18N.t('ms.match_case_tip'))}">Aa</button>
      <button class="fr-btn" type="button" data-del="1" data-tip="${esc(QI18N.t('ms.del_item_tip'))}">${qSvg('ic_action_remove')}</button>
      ${(i === 0 && (state.findRules || []).length > 1)
        // 2026-10-30（需求4）：有 2 条以上条件时，**第一行**的「＋」换成「或」开关；
        // 打开后条件之间改成「任一命中」（见 passFindRulesAny），其余行仍保留「＋」继续加条件。
        ? `<button class="fr-btn${state.findOrMode ? ' on' : ''}" type="button" data-or="1" data-tip="${esc(QI18N.t('ms.or_mode_tip'))}">${qSvg('ic_editor_or')}</button>`
        : `<button class="fr-btn" type="button" data-add="1"${atMax ? ' disabled' : ''} data-tip="${esc(atMax ? QI18N.t('ms.max_rules_tip', { max: FIND_MAX_RULES }) : QI18N.t('ms.add_cond_tip'))}">＋</button>`}
    </div>
  </div>`;
}
// 条件变化 → 延时重筛（不重绘搜索行，避免输入框失焦）
let _findApplyTimer = null;
function onFindRuleChange(opts){
  clearTimeout(_findApplyTimer);
  syncSavedFilterHighlights();
  const hasSrv = (state.findRules || []).some(r => findRuleActive(r) && findRuleIsServerBatch(r))
    && (!isBatchTab() || (!!activeBatch() && !isFavTabId(activeBatch().id)));
  if(!hasSrv){
    clearTimeout(_srvFindTimer);
    const hadSrv = !!(state.srvFind && (state.srvFind.ids !== null || state.srvFind.pending || state.srvFind.err));
    // 清空服务端命中集时跳过其内部 renderList，统一由下方单次调度完成重绘，避免双重全量重排。
    clearSrvFind({ skipRender: true });
    const immediate = !!(opts && opts.immediate);
    if(immediate || hadSrv){
      _findApplyTimer = setTimeout(() => { renderList(); updateListStats(null); updateFindStats(); }, immediate ? 0 : 150);
    } else {
      _findApplyTimer = setTimeout(() => { renderList(); updateListStats(null); updateFindStats(); }, 150);
    }
  } else {
    const sf = state.srvFind || (state.srvFind = { q:'', ids:null, total:0, scanned:0, fileScanned:0,
      truncated:false, pending:false, err:'', limit:0, budget:0, searchGen:0 });
    sf.pending = true; sf.err = '';
    updateFindStats();
    scheduleSrvFind();  // 等待服务端结果再渲染，避免 150ms 先按无头/无体摘要过滤把列表闪空
  }
}

// ---------- 服务端全量搜索 ----------
// 触发：搜索行任一输入/选择变化 → onFindRuleChange → scheduleSrvFind（防抖 250ms）。
// 语义：对**每条激活的服务端规则**打一次 /api/flows/search（AbortController 取消在途）——
// · 多值规则（点击添加值）：值之间按「或」（正向取并集；否定取「各值否定集」的交集）；
// · 多条规则之间按「与」（取交集）→ 写入 state.srvFind.ids。
// ⚡ 深搜（r.deep）：Ctrl+F 的头/体条件现在**只由服务端参与**判定（内核按「头 + 前 64KB
// 正文」全量比对），前端「浅搜只取前 4000 字符」那条上限对 Ctrl+F 不再相关
// （bodyValues 的 4000 字符截断只服务于仍走本地取值的路径）。
let _srvFindAbort = null;
let _srvFindToken = 0;
let _srvFindTimer = null;
function scheduleSrvFind(){
  clearTimeout(_srvFindTimer);
  _srvFindTimer = setTimeout(() => { runSrvFind(); }, 180);
}
function srvOpMap(op){
  switch(op){
    case 'ncontains': return { op:'contains', negate:true };
    case 'neq':       return { op:'eq',       negate:true };
    case 'nwildcard': return { op:'wildcard', negate:true };
    case 'nregex':    return { op:'regex',    negate:true };
    case 'eq': case 'startsWith': case 'endsWith': case 'wildcard': case 'regex':
      return { op, negate:false };
    default:          return { op:'contains', negate:false };
  }
}
function srvFindURL(value, field, op, negate, cs, base, deep){
  const prefix = base || (CORE + '/api/flows/search?');
  const sf = state.srvFind || {};
  const p = ['q=' + encodeURIComponent(value), 'fields=' + encodeURIComponent(field),
    'op=' + encodeURIComponent(op), 'cs=' + (cs ? 1 : 0),
    'deep=' + (deep ? 1 : 0),
    'negate=' + (negate ? 1 : 0)];
  if(sf.limit > 0) p.push('limit=' + sf.limit);
  if(sf.budget > 0) p.push('budget=' + sf.budget);
  return prefix + p.join('&');
}
async function srvFindRuleOnce(r, signal, base){
  const vals = Array.isArray(r.value) ? r.value : [String(r.value == null ? '' : r.value)];
  const m = srvOpMap(r.op || 'contains');
  const acc = { ids:null, truncated:false, scanned:0, fileScanned:0 };
  for(const v of vals){
    const resp = await fetch(srvFindURL(v, r.field, m.op, m.negate, !!r.cs, base, !!r.deep), { signal, cache:'no-store' });
    if(!resp.ok) throw new Error('HTTP ' + resp.status);
    const j = await resp.json();
    const set = new Set(Array.isArray(j.ids) ? j.ids : []);
    if(acc.ids === null) acc.ids = set;
    else if(m.negate){ for(const id of Array.from(acc.ids)) if(!set.has(id)) acc.ids.delete(id); }
    else { for(const id of set) acc.ids.add(id); }
    acc.truncated = acc.truncated || !!j.truncated;
    acc.scanned = Math.max(acc.scanned, (+j.scanned || 0));
    acc.fileScanned = Math.max(acc.fileScanned, (+j.fileScanned || 0));
  }
  return acc;
}
// ---------- 增量补搜----------
//
// 为什么需要：服务端搜索把命中结果存成**快照**（state.srvFind.ids）。
// 新流量的 id 永远不在快照里 ⇒ passFilter 把它们全过滤掉 ⇒ **永不上屏**
// （用户 报：「筛选状态下流量列表不会自动刷新，还要手动切换
// 搜索条件触发刷新后才能刷新」—— 因为切换条件会重新全量搜一遍）。
//
// 做法：拿新流量的 id **增量**问内核「这些 id 命中吗」（内核 ids= 参数，
// 按 id 限定扫描，不扫全库），命中就补进快照 ⇒ 它就能通过 passFilter 上屏。
//
// 语义边界（刻意不做过头）：
// · 只补判**本批新流量**，不回溯历史 ⇒ 不改变「命中 N 条」的既有含义；
// · 补搜后仍不命中 ⇒ 仍不上屏（不为「刷新」把不命中的也显示出来）；
// · 没有服务端规则 ⇒ 零额外请求；
// · 服务端搜索**进行中**（sf.pending）⇒ 不补搜（等它自己出结果）；
// · 一批多条**合并成一次**请求（防抖 250ms），不在抓包热路径上打请求风暴。
let _srvRescanTimer = null;
let _srvRescanIds = new Set();
function srvRescanCollect(id, force){
  const sf = state.srvFind;
  if(!sf || sf.ids === null || sf.pending || sf.err) return;   // 无服务端搜索 / 搜索中 / 出错
  if(!isKernelFlow(id)) return;                                // 非内核会话不参与
  if(!force && sf.ids.has(String(id))) return;                 // 已在快照里且非完成态复核
  _srvRescanIds.add(String(id));
  clearTimeout(_srvRescanTimer);
  _srvRescanTimer = setTimeout(()=>{ srvRescanIds(Array.from(_srvRescanIds)); }, 250);
}
async function srvRescanIds(ids){
  _srvRescanIds = new Set();
  if(!ids || !ids.length || isBatchTab()) return;
  const sf = state.srvFind;
  if(!sf || sf.ids === null || sf.pending || sf.err) return;
  const token = _srvFindToken;
  const origIds = sf.ids;
  // 搜索条件在这期间可能变了（用户改了条件）⇒ 用当前规则重新组查询
  const active = (state.findRules || []).filter(r => findRuleActive(r) && findRuleIsServer(r));
  if(!active.length) return;
  const rules = active.map(r => {
    const vals = Array.isArray(r.value) ? r.value : [String(r.value == null ? '' : r.value)];
    return { vals, m: srvOpMap(r.op || 'contains'), field: r.field, cs: !!r.cs, deep: !!r.deep };
  });
  const idParam = ids.join(',');
  // 每条规则先各自算命中集合（规则内多值：正向取并集 / 否定取交集），
  // 再按整组的「与 / 或」合并。
  const perRule = [];
  try{
    for(const rule of rules){
      let acc = null;
      for(const v of rule.vals){
        const p = ['q=' + encodeURIComponent(v),
                   'fields=' + encodeURIComponent(rule.field),
                   'op=' + encodeURIComponent(rule.m.op),
                   'cs=' + (rule.cs ? 1 : 0),
                   'deep=' + (rule.deep ? 1 : 0),
                   'negate=' + (rule.m.negate ? 1 : 0),
                   'ids=' + encodeURIComponent(idParam)];
        const resp = await fetch(CORE + '/api/flows/search?' + p.join('&'), { cache:'no-store' });
        if(!resp.ok) throw new Error('HTTP ' + resp.status);
        const j = await resp.json();
        const set = new Set(Array.isArray(j.ids) ? j.ids : []);
        if(acc === null) acc = new Set(set);
        else if(rule.m.negate){ for(const id of Array.from(acc)) if(!set.has(id)) acc.delete(id); }
        else { for(const id of set) acc.add(id); }
      }
      perRule.push(acc || new Set());
    }
  }catch(e){
    return;   // 补搜失败不打扰用户（下次新流量会再试）
  }
  // 异步请求在途期间若条件已变更、已清搜或已切换标签，直接丢弃过期回包。
  if(token !== _srvFindToken || isBatchTab() || !state.srvFind || state.srvFind.ids !== origIds || state.srvFind.pending || state.srvFind.err) return;
  let got = null;
  for(const s of perRule){
    if(got === null){ got = new Set(s); continue; }
    if(state.findOrMode){ for(const id of s) got.add(id); }
    else for(const id of Array.from(got)) if(!s.has(id)) got.delete(id);
  }
  if(!got) got = new Set();
  const addedIds = [];
  const removedIds = [];
  for(const rawId of ids){
    const id = String(rawId);
    if(got.has(id)){
      if(!sf.ids.has(id)){ sf.ids.add(id); addedIds.push(id); }
    } else {
      if(sf.ids.has(id)){ sf.ids.delete(id); removedIds.push(id); }
    }
  }
  sf.total = sf.ids.size;
  if(!addedIds.length && !removedIds.length) return;
  applySrvRescanDelta(addedIds, removedIds);
}

function applySrvRescanDelta(addedIds, removedIds){
  if(_findBusy){
    renderList({ preserveAnchor: true }); updateFindStats();
    if(typeof scheduleWorkbenchRefresh === 'function') scheduleWorkbenchRefresh();
    return;
  }
  const curIds = virtIdsSync();
  const toRemove = new Set();
  for(let i = 0; i < removedIds.length; i++){
    const id = String(removedIds[i]);
    if(!curIds.has(id)) continue;
    const idx = virtIdxOf(id);
    const f = idx >= 0 ? _virt.rows[idx] : null;
    if(f && !passFilter(f)) toRemove.add(id);
  }
  const toAdd = [];
  const seenAdd = new Set();
  for(let i = 0; i < addedIds.length; i++){
    const id = String(addedIds[i]);
    if(curIds.has(id) || seenAdd.has(id)) continue;
    let fi = (typeof _stateFlowFindIndex === 'function') ? _stateFlowFindIndex(id) : -1;
    if(fi < 0 && /^\d+$/.test(id) && typeof _stateFlowFindIndex === 'function'){
      fi = _stateFlowFindIndex(Number(id));
    }
    const f = fi >= 0 ? state.flows[fi] : null;
    if(f && passFilter(f)){
      seenAdd.add(id);
      toAdd.push(f);
    }
  }
  if(!toRemove.size && !toAdd.length){
    updateFindStats();
    return;
  }
  // 仅增量置顶且满足默认倒序安全前提时，复用虚拟列表 O(1) 置顶/占位加高路径，免于整表重筛。
  if(!toRemove.size && toAdd.length > 0 && typeof batchPrependSafe === 'function' && batchPrependSafe(toAdd)){
    toAdd.sort((a, b) => numId(b.id) - numId(a.id));
    _virt.rows.unshift.apply(_virt.rows, toAdd);
    const n2 = _virt.rows.length;
    for(let i = 0; i < toAdd.length; i++) virtIdxAdd(toAdd[i].id, i, n2);
    const vIds = virtIdsSync();
    for(let i = 0; i < toAdd.length; i++) vIds.add(String(toAdd[i].id));
    while(_virt.rows.length > rowCap()) virtIdDrop();
    if(!virtInsertTop(toAdd)){
      if(!virtPrepend(toAdd.length)) virtRender(true);
    }
  } else {
    const anchor = virtCaptureAnchor();
    if(toRemove.size > 0){
      const kept = [];
      for(let i = 0; i < _virt.rows.length; i++){
        const rf = _virt.rows[i];
        if(rf && toRemove.has(String(rf.id))) continue;
        kept.push(rf);
      }
      _virt.rows = kept;
      virtIdsReset();
    }
    if(toAdd.length > 0){
      for(let i = toAdd.length - 1; i >= 0; i--){
        if(typeof virtPlaceOrdered === 'function') virtPlaceOrdered(toAdd[i]);
      }
    }
    virtIdxInvalidate();
    const targetST = virtResolveAnchorST(anchor);
    if(typeof targetST === 'number' && isFinite(targetST)){
      virtRender(true, targetST);
    } else {
      virtRender(true);
      virtClampListScroll();
    }
  }
  updateListStats(_virt.rows.length);
  if(typeof updateSelCount === 'function') updateSelCount();
  updateFindStats();
  if(typeof scheduleWorkbenchRefresh === 'function') scheduleWorkbenchRefresh();
}

function clearSrvFind(opts){
  const skipRender = !!(opts && opts.skipRender);
  if(_srvFindAbort){ try{ _srvFindAbort.abort(); }catch(e){} _srvFindAbort = null; }
  _srvFindToken++;
  const sf = state.srvFind;
  if(!sf) return;
  if(sf.ids === null && !sf.pending && !sf.err){ updateFindStats(); return; }
  sf.ids = null; sf.total = 0; sf.scanned = 0; sf.fileScanned = 0; sf.truncated = false; sf.totalFlows = 0;
  sf.pending = false; sf.err = ''; sf.q = '';
  if(!skipRender) renderList();
  updateFindStats();
  if(typeof scheduleWorkbenchRefresh === 'function') scheduleWorkbenchRefresh();
}
// 批次深搜的续拉循环：cursor 分块请求，块到即并入命中集 +
// renderList（增量追加、全程不清空）；条件指纹变了/被取消/切走批次 ⇒ 停止续拉。
// 返回 true = 全部块拉完。
async function runSrvFindChunked(active, base, sf, token, ctrl, sig){
  // 续拉继续条件 = **纯条件指纹**（不含 srvFind 状态）：listFilterSig 含 ids.size，
  // 每块合并都会改变它 —— 拿它当续拉判据会在第一块后掐死自己。
  const condSig0 = JSON.stringify([state.qf, state.findOrMode, state.findRules, state.workRules, state.filter]);
  const sigChk = () => JSON.stringify([state.qf, state.findOrMode, state.findRules, state.workRules, state.filter]) === condSig0;
  let cursor = 0, totalFlows = 0, scannedSum = 0, fileSum = 0, anyTrunc = false;
  sf.ids = new Set(); sf.scanned = 0; sf.fileScanned = 0; sf.truncated = false; sf.totalFlows = 0;
  const first = await srvFindChunkOnce(active, base, cursor, ctrl.signal);
  if(token !== _srvFindToken || ctrl.signal.aborted) return false;
  // 复核 P1-2：首块失败时 sf.ids 必须回到 null（不过滤）—— 空 Set 会配合闸门把整表筛空，
  // 与状态栏「未按该条件过滤」的文案矛盾。与实时路径 catch 分支同口径。
  if(first.err){
    sf.err = first.err; sf.pending = false;
    sf.ids = null; sf.total = 0; sf.totalFlows = 0;
    renderList(); updateListStats(null); updateFindStats();
    return false;
  }
  cursor = first.nextCursor; totalFlows = first.totalFlows;
  scannedSum += first.scanned; fileSum += first.fileScanned; anyTrunc = anyTrunc || first.truncated;
  mergeChunkIntoSrvFind(sf, first.ids);
  sf.scanned = scannedSum; sf.fileScanned = fileSum; sf.totalFlows = totalFlows;
  sf.total = sf.ids.size; sf.pending = cursor < totalFlows;
  sf.searchGen = (sf.searchGen || 0) + 1;
  renderList(); updateListStats(null); updateFindStats();
  while(cursor < totalFlows){
    // 复核 P1-3：条件指纹变化（工作台 facet / 快捷筛选）会走这里，但这些入口不触发
    // scheduleSrvFind —— 不复位 pending 的话状态栏永久「搜索中…」。token 被取代的
    // 场景由新一轮 runSrvFind 接管，无需复位（return 前判断即可）。
    if(token !== _srvFindToken) return false;
    if(ctrl.signal.aborted) return false;
    if(!sigChk()){
      sf.pending = false;
      sf.scanned = scannedSum; sf.fileScanned = fileSum; sf.totalFlows = totalFlows;
      sf.total = sf.ids ? sf.ids.size : 0;
      updateFindStats();
      return false;
    }
    const part = await srvFindChunkOnce(active, base, cursor, ctrl.signal);
    if(token !== _srvFindToken || ctrl.signal.aborted || !sigChk()) return false;
    // 复核 P2-1：中途块失败同样放弃过滤（部分命中集不作收口依据，避免「已过滤却报未过滤」）
    if(part.err){
      sf.err = part.err; sf.pending = false;
      sf.ids = null; sf.total = 0; sf.totalFlows = 0;
      renderList(); updateListStats(null); updateFindStats();
      return false;
    }
    cursor = part.nextCursor; totalFlows = part.totalFlows;
    scannedSum += part.scanned; fileSum += part.fileScanned; anyTrunc = anyTrunc || part.truncated;
    mergeChunkIntoSrvFind(sf, part.ids);
    sf.scanned = scannedSum; sf.fileScanned = fileSum; sf.totalFlows = totalFlows;
    sf.total = sf.ids.size; sf.pending = cursor < totalFlows;
    renderList({ preserveAnchor: true }); updateListStats(null); updateFindStats();
  }
  sf.pending = false;
  sf.scanned = scannedSum; sf.fileScanned = fileSum; sf.totalFlows = totalFlows;
  sf.total = sf.ids.size; sf.truncated = anyTrunc;
  renderList({ preserveAnchor: true }); updateListStats(null); updateFindStats();
  return true;
}
function mergeChunkIntoSrvFind(sf, ids){
  if(!sf.ids) sf.ids = new Set();
  for(const id of (ids || [])) sf.ids.add(String(id));
}
// 单块请求（cursor 分块）。失败返回 {err}；成功返回块结果（ids/nextCursor/totalFlows/...）。
// 与实时路径同语义：多值规则内「或」（正向并集/否定交集），多条规则间按 findOrMode 合并。
async function srvFindChunkOnce(active, base, cursor, signal){
  const perRule = [];
  try{
    for(const r of active){
      const vals = Array.isArray(r.value) ? r.value : [String(r.value == null ? '' : r.value)];
      const m = srvOpMap(r.op || 'contains');
      let acc = null, meta = null;
      for(const v of vals){
        const p = ['q=' + encodeURIComponent(v),
          'fields=' + encodeURIComponent(r.field),
          'op=' + encodeURIComponent(m.op),
          'cs=' + (r.cs ? 1 : 0),
          'deep=' + (r.deep ? 1 : 0),
          'negate=' + (m.negate ? 1 : 0),
          'cursor=' + cursor, 'chunk=' + 1500];
        const resp = await fetch(base + p.join('&'), { signal, cache:'no-store' });
        if(!resp.ok) throw new Error('HTTP ' + resp.status);
        const j = await resp.json();
        const set = new Set((Array.isArray(j.ids) ? j.ids : []).map(String));
        if(acc === null) acc = set;
        else if(m.negate){ for(const id of Array.from(acc)) if(!set.has(id)) acc.delete(id); }
        else { for(const id of set) acc.add(id); }
        if(meta === null) meta = { totalFlows: (+j.totalFlows || 0), truncated: !!j.truncated,
          scanned: (+j.scanned || 0), fileScanned: (+j.fileScanned || 0), nextCursor: (+j.nextCursor || 0) };
      }
      perRule.push({ set: acc || new Set(), meta });
    }
  }catch(e){
    if(e && e.name === 'AbortError') return { err:null, aborted:true };
    return { err: (e && e.message) ? e.message : String(e) };
  }
  let ids = null, meta = null;
  for(const pr of perRule){
    if(ids === null){ ids = pr.set; meta = pr.meta; continue; }
    if(state.findOrMode){ for(const id of pr.set) ids.add(id); }
    else { for(const id of Array.from(ids)) if(!pr.set.has(id)) ids.delete(id); }
    if(pr.meta && meta){ meta.scanned = Math.max(meta.scanned, pr.meta.scanned);
      meta.fileScanned = Math.max(meta.fileScanned, pr.meta.fileScanned);
      meta.truncated = meta.truncated || pr.meta.truncated; }
  }
  return Object.assign({ ids: Array.from(ids || []) }, meta || { totalFlows: 0, truncated: false, scanned: 0, fileScanned: 0, nextCursor: cursor });
}
async function runSrvFind(){
  const activeAll = (state.findRules || []).filter(r => findRuleActive(r) && findRuleIsServer(r));
  if(!activeAll.length){ clearSrvFind(); return; }
  // ：批次 tab 下只有「须由服务端判定」的条件走深搜端点（正文类恒走；
  // 头类仅在索引未回填的迁移窗口走）——其余本地已判完。实时 tab 语义不变。
  let active = activeAll;
  let base = CORE + '/api/flows/search?';
  let chunked = false;
  if(isBatchTab()){
    const b = activeBatch();
    if(!b || isFavTabId(b.id)){ clearSrvFind(); return; }
    active = activeAll.filter(r => findRuleIsServerBatch(r));
    if(!active.length){
      // 复核 N4：早返回也要取消上一轮续拉循环（它还拿着旧批次的 base 在拉块、
      // 白扫磁盘、反复重建列表、状态栏残留旧数字）。clearSrvFind 内部会 abort + token++。
      clearSrvFind();
      return;   // 批次下没有须服务端判定的条件：本地已判完，无需深搜
    }
    // 文件标签的搜索由内存托管服务负责；历史批次走历史库，两者协议一致（cursor 分块）。
    base = isFileTabId(b.id)
      ? (CORE + '/api/import/tab/' + encodeURIComponent(b.id) + '/search?')
      : (CORE + '/api/history/batch/' + encodeURIComponent(b.id) + '/search?');
    chunked = true;
  }
  if(_srvFindAbort) _srvFindAbort.abort();   // 取消在途请求
  const ctrl = new AbortController();
  _srvFindAbort = ctrl;
  const token = ++_srvFindToken;
  // （需求③）：不再假定 srvFind 一定非空 —— 旧代码有把它置 null 的路径，
  // 之后再搜就会在 sf.pending 上抛 TypeError（搜索静默失效，与「搜索框唤不出来」同类的假死）。
  const sf = state.srvFind || (state.srvFind = { q:'', ids:null, total:0, scanned:0, fileScanned:0,
    truncated:false, pending:false, err:'', limit:0, budget:0, searchGen:0 });
  sf.pending = true; sf.err = '';
  // 复核 P1-4：totalFlows 是存档分支的进度分母，跨 tab 残留会让实时搜索误入存档文案
  // 分支（进度分母是别的批次的条数，且「已达上限」提示被旁路）。实时分支恒复位。
  if(!chunked) sf.totalFlows = 0;
  updateFindStats();
  if(chunked){
    // 批次深搜：cursor 分块续拉，块到即并入命中集并上屏（增量追加、全程不清空）。
    // 条件指纹快照：续拉途中用户改了条件（指纹变化）⇒ 停止续拉，由新一轮 runSrvFind 接管。
    const sig = listFilterSig();
    await runSrvFindChunked(active, base, sf, token, ctrl, sig);
    return;
  }
  try{
    const parts = await Promise.all(active.map(r => srvFindRuleOnce(r, ctrl.signal, base)));
    if(token !== _srvFindToken) return;   // 已被更新的搜索取代
    let ids = null;
    let truncated = false, scanned = 0, fileScanned = 0;
    for(const p of parts){
      if(ids === null) ids = new Set(p.ids || []);
      else if(state.findOrMode){ for(const id of (p.ids || [])) ids.add(id); }   // 需求4：或 = 并集
      else for(const id of Array.from(ids)) if(!p.ids.has(id)) ids.delete(id);
      truncated = truncated || p.truncated;
      scanned = Math.max(scanned, p.scanned);
      fileScanned = Math.max(fileScanned, p.fileScanned || 0);
    }
    sf.ids = ids; sf.truncated = truncated; sf.scanned = scanned; sf.fileScanned = fileScanned;

    sf.total = ids ? ids.size : 0; sf.pending = false; sf.err = '';
    sf.searchGen = (sf.searchGen || 0) + 1;
    renderList(); updateListStats(null); updateFindStats();
    if(typeof scheduleWorkbenchRefresh === 'function') scheduleWorkbenchRefresh();
  }catch(e){
    if(e && e.name === 'AbortError') return;
    if(token !== _srvFindToken) return;
    sf.pending = false; sf.err = (e && e.message ? e.message : String(e));
    sf.ids = null; sf.total = 0;   // 失败：如实报错，且不误按该条件过滤
    renderList(); updateListStats(null); updateFindStats();
    if(typeof scheduleWorkbenchRefresh === 'function') scheduleWorkbenchRefresh();
  }
}
function updateFindStats(){
  const el = $('#stFind');
  if(!el) return;
  const sf = state.srvFind || {};
  const hasSrv = (state.findRules || []).some(r => findRuleActive(r) && findRuleIsServer(r))
    && (!isBatchTab() || (!!activeBatch() && !isFavTabId(activeBatch().id)));
  const show = hasSrv && (sf.pending || sf.ids !== null || !!sf.err);
  if(!show){ el.style.display = 'none'; return; }
  let txt;
  if(sf.err) txt = QI18N.t('ms.server_search_err', { err: sf.err });
  else if(sf.ids === null) txt = QI18N.t('fl.searching');
  else {
    // ：批次深搜分块续拉 —— 显示「已扫描 X / 共 N」进度；删「已达上限」（无上限了）。
    if(sf.totalFlows > 0){
      txt = QI18N.t('ms.scan_progress_total', { hits: sf.ids.size, scanned: sf.scanned || 0, total: sf.totalFlows });
      if(sf.fileScanned) txt += QI18N.t('ms.scan_file_part', { n: sf.fileScanned });
      if(sf.pending) txt += ' · ' + QI18N.t('fl.searching');
    } else {
      txt = QI18N.t('ms.scan_progress', { hits: sf.ids.size, scanned: sf.scanned || 0 });
      if(sf.fileScanned) txt += QI18N.t('ms.scan_file_part', { n: sf.fileScanned });
      // 实时路径仍有预算/命中上限（1500ms / 5000，本轮未动）⇒ 截断提示保留；
      // 存档路径（上方 totalFlows>0 分支）已去上限，不再提示。
      if(sf.truncated) txt += QI18N.t('ms.scan_truncated');
      if(sf.pending) txt += ' ' + QI18N.t('fl.searching');
    }
  }
  el.textContent = txt; el.style.display = '';
}
function bindFindRowEvents(){
  const box = $('#findRows');
  if(!box) return;
  box.querySelectorAll('.findrow').forEach(row => {
    const i = Number(row.dataset.i);
    const r = (state.findRules || [])[i];
    if(!r) return;
    const en = row.querySelector('.fr-enable');
    if(en) en.onchange = () => { r.enabled = en.checked; onFindRuleChange({ immediate: true }); };
    const fld = row.querySelector('.fr-field');
    if(fld) fld.onchange = () => {
      r.field = fld.value;
      // 选择型字段只有 包含/不包含；换字段时清空值
      if(FIND_PICK_FIELDS[r.field]){
        if(r.op !== 'contains' && r.op !== 'ncontains') r.op = 'contains';
        r.value = [];
      } else if(Array.isArray(r.value)){
        r.value = '';
      }
      renderFindRows(); onFindRuleChange();
    };
    const op = row.querySelector('.fr-op');
    if(op) op.onchange = () => { r.op = op.value; onFindRuleChange(); };
    const inp = row.querySelector('.fr-input');
    if(inp) inp.oninput = () => { r.value = inp.value; onFindRuleChange(); };
    const pick = row.querySelector('[data-pick]');
    if(pick){
      pick.onclick = (e) => { e.stopPropagation(); openFindPicker(pick, r); };
      pick.onkeydown = (e) => { if(e.key === 'Enter' || e.key === ' ' || e.key === 'ArrowDown'){ e.preventDefault(); e.stopPropagation(); openFindPicker(pick, r); } };
    }
    row.querySelectorAll('.fr-tag .x').forEach(x => {
      x.onclick = (e) => {
        e.stopPropagation();
        const v = x.dataset.rmv;
        r.value = (Array.isArray(r.value) ? r.value : []).filter(t => t !== v);
        renderFindRows(); onFindRuleChange();
      };
    });
    const deep = row.querySelector('[data-deep]');
    if(deep) deep.onclick = () => { r.deep = !r.deep; renderFindRows(); onFindRuleChange(); };
    const cs = row.querySelector('[data-case]');
    if(cs) cs.onclick = () => { r.cs = !r.cs; renderFindRows(); onFindRuleChange(); };
    const del = row.querySelector('[data-del]');
    if(del) del.onclick = () => {
      state.findRules.splice(i, 1);
      // 需求：删掉最后一条 = 取消搜索（收起搜索行 + 清空内容），
      // 不再是「补一条空规则、行还开着」那种看起来仍在搜索的状态。
      if(!state.findRules.length){
        state.findRules = [];
        closeListFind();
        return;
      }
      renderFindRows(); onFindRuleChange();
    };
    const add = row.querySelector('[data-add]');
    if(add) add.onclick = () => {
      if((state.findRules || []).length >= FIND_MAX_RULES) return;   // disabled 之外的兜底
      state.findRules.push(newFindRule());
      renderFindRows();
      // ：新增行同样改变了「当前条件集合」⇒ 必须走统一收口，
      // 否则 chip 高亮会停留在旧状态（旧实现漏了这一步）。
      onFindRuleChange();
    };
    // 需求4：「或」开关 —— 切换后立刻重筛（onFindRuleChange 会重跑服务端并集）
    const orBtn = row.querySelector('[data-or]');
    if(orBtn) orBtn.onclick = () => {
      state.findOrMode = !state.findOrMode;
      renderFindRows(); onFindRuleChange();
    };
  });
}
// 「点击添加值」的下拉（复用 colmenu 浮层）
function openFindPicker(anchor, rule){
  const m = $('#pickMenu');
  if(!m) return;
  const opts = FIND_PICK_VALUES[rule.field] || [];
  const cur = Array.isArray(rule.value) ? rule.value : [];
  m.innerHTML = opts.map(v =>
    `<div class="item" data-v="${esc(v)}"><span class="tick">${cur.indexOf(v) >= 0 ? '✓' : ''}</span><span>${esc(v)}</span></div>`).join('');
  const restore = () => { const i = (state.findRules || []).indexOf(rule); const next = i < 0 ? null : document.querySelector('#findRows .findrow[data-i="' + i + '"] [data-pick]'); if(next) next.focus(); };
  pickOpen(anchor, restore);
  m.querySelectorAll('.item').forEach(el => {
    el.onclick = (e) => {
      e.stopPropagation();
      const v = el.dataset.v;
      const arr = Array.isArray(rule.value) ? rule.value : (rule.value = []);
      const k = arr.indexOf(v);
      if(k >= 0) arr.splice(k, 1); else arr.push(v);
      pickClose(false);
      renderFindRows(); onFindRuleChange();
      const i = (state.findRules || []).indexOf(rule), next = i < 0 ? null : document.querySelector('#findRows .findrow[data-i="' + i + '"] [data-pick]');
      if(next) next.focus();
    };
  });
}
function bindFindRowsOnce(){
  if(window.LAYER && LAYER.regEsc){
    LAYER.regEsc({
      id: 'listFind',
      priority: 20,
      isOpen: () => {
        const m = $('#pickMenu');
        if(m && m.classList.contains('show')) return false;
        return !!state.findRowsOpen;
      },
      onEscape: () => toggleListFind()
    });
  }
}

