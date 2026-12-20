// ---------- 行节点复用----------
// 列布局签名：列增删 / 换序 ⇒ 行内单元格结构对不上，旧节点不能复用（宁可整体重建）。
function virtColSig(cols){
  const cl = cols || visibleColumns();
  const a = [];
  for(let i=0;i<cl.length;i++) a.push(cl[i].key || cl[i].cls || '');
  return a.join('|');
}
// 一行 = 一个 <tr>。只用于「窗口重建」；增量插入那几条路径仍走 flowRowHTML 的 HTML 片段。
function flowRowNode(f, cols){
  const cl = cols || visibleColumns();
  const tr = document.createElement('tr');
  tr.dataset.id = String(f.id);
  const cls = flowRowClass(f);
  if(cls) tr.className = cls;
  for(let i=0;i<cl.length;i++){
    const c = cl[i], td = document.createElement('td');
    if(c.cls) td.className = c.cls;
    if(c.title) td.title = c.title(f);
    if(c.key === 'app' && typeof syncAppCellInPlace === 'function'){
      syncAppCellInPlace(td, f);
    }else{
      const v = c.val ? c.val(f) : '';
      if(v) td.innerHTML = v;   // 列值可能带标记（如 <span class="m m-GET">），不能当纯文本写
      td._v = String(v);        // 与 refreshFlowRow 的比较缓存同源
    }
    tr.appendChild(td);
  }
  const filler = document.createElement('td');
  filler.className = 'qlist-filler';
  filler.setAttribute('aria-hidden', 'true');
  tr.appendChild(filler);
  tr._flow = f;               // 记住「这个节点画的是哪份数据」：引用相等就跳过所有单元格重写
  return tr;
}
// 行级 class 同步：flowRowClass 是唯一来源，但 row-hover 是持久 class（不归它管），要保住。
function syncRowClass(tr, f){
  let cls = flowRowClass(f);
  if(tr.classList.contains('row-hover')) cls = cls ? (cls + ' row-hover') : 'row-hover';
  if(tr.className !== cls) tr.className = cls;
}
// 占位行元素（只撑高度）。td 数与可见列一致 —— 与 virtPadHTML 同一口径。
function virtPadNode(rowCount, cols){
  const tr = document.createElement('tr');
  tr.className = 'vpad';
  tr.style.height = Math.round(rowCount * _virt.step) + 'px';
  const n = Math.max(1, (cols || visibleColumns()).length);
  for(let i=0;i<n;i++) tr.appendChild(document.createElement('td'));
  const fill = document.createElement('td');
  fill.className = 'qlist-filler';
  tr.appendChild(fill);
  return tr;
}
// 渲染窗口。force=true 强制重建（数据/排序/筛选/列变化）；
// 否则只在视口滚出窗口时才重建。
// batchDetailPending：当前停在历史批次 tab、而该批次的会话明细还没拉回来。
// （复核 G2）：这时表格里只有一行「正在加载历史详情…」占位，虚拟滚动若照着
// 旧的 _virt.rows/start 重画，会把上一个 tab 的行画进来、甚至顶掉失败重试提示。
function batchDetailPending(){
  try{
    if(typeof isBatchTab !== 'function' || !isBatchTab()) return false;
    const b = (typeof activeBatch === 'function') ? activeBatch() : null;
    return !!(b && !isFavTabId(b.id) && !Array.isArray(b.flows));
  }catch(e){ return false; }
}
function virtRender(force, targetST){
  const body = $('#flowBody');
  if(!body) return;
  if(batchDetailPending()) return;
  const rows = _virt.rows;
  const total = rows.length;
  const vis = virtVisRows();
  const span = virtWindowSpan();   // 窗口 = 视口 + 1.5 屏缓冲（公式见 virtWindowSpan）
  const wrap = $('.tablewrap');
  const hasTargetST = (typeof targetST === 'number' && isFinite(targetST));
  const applyTargetST = () => {
    if(!hasTargetST || !wrap) return;
    const maxST = Math.max(0, (wrap.scrollHeight || 0) - (wrap.clientHeight || 0));
    const nextST = Math.max(0, Math.min(Math.round(targetST), maxST));
    _virt.lastScrollAt = performance.now();
    _virt.suppressScrollTop = nextST;
    _virt.lastSt = nextST;
    wrap.scrollTop = nextST;
  };

  // 列表不够长（不足一屏半）→ 全量渲染；列结构未变时复用既有行节点，避免重绘销毁图标引起闪烁
  if(total <= span){
    const cols = visibleColumns();
    const sig = virtColSig(cols);
    const hasPad = !!((body.firstElementChild && body.firstElementChild.classList.contains('vpad')) ||
      (body.lastElementChild && body.lastElementChild.classList.contains('vpad')));
    // 已全量铺好且列未变、无残留占位行时直接早退，避免缩放/滚动帧重复整表重写 DOM
    if(!force && !hasTargetST && !_virt.on && !hasPad && _virt.start === 0 && _virt.end === total && body.children.length === total && _virt.colSig === sig) return;
    const canReuse = (sig === _virt.colSig) && body.children.length > 0;
    _virt.on = false;
    _virt.start = 0; _virt.end = total;
    _virt.colSig = sig;
    if(canReuse && total > 0){
      const live = new Map();
      const kids = body.children;
      for(let i=0;i<kids.length;i++){
        const tr = kids[i];
        if(tr.dataset && tr.dataset.id) live.set(String(tr.dataset.id), tr);
      }
      const frag = document.createDocumentFragment();
      for(let i=0;i<total;i++){
        const f = rows[i];
        const tr = live.get(String(f.id));
        if(tr){
          if(tr._flow !== f){
            refreshFlowRow(tr, f, cols);
            tr._flow = f;
          }else{
            syncRowClass(tr, f);
          }
          frag.appendChild(tr);
        }else{
          frag.appendChild(flowRowNode(f, cols));
        }
      }
      body.replaceChildren(frag);
    }else{
      let html = '';
      for(let i=0;i<total;i++) html += flowRowHTML(rows[i], cols);
      body.innerHTML = html;
      const kids0 = body.children;
      for(let i=0;i<kids0.length && i<total;i++) kids0[i]._flow = rows[i];
    }
    scheduleHoverFix();   // 节点排布可能变化：下一帧按落点校正一次高亮条
    virtMeasureStep();
    applyTargetST();
    return;
  }
  _virt.on = true;

  const st = hasTargetST ? Math.max(0, targetST) : ((wrap && wrap.scrollTop) ? wrap.scrollTop : 0);
  const first = Math.floor(st / _virt.step);
  const needStart = first, needEnd = Math.min(total, first + vis);

  // （快滚露白）：方向 / 速度由 virtOnScroll 记录；只认 200ms 内的（其余调用方走老口径）。
  const moving = !force && _virt.dir !== 0 && (performance.now() - _virt.velAt) < 200;
  const vRows = moving ? _virt.vel : 0;   // 最近每次滚动事件约跨多少行
  const Q = Math.max(4, Math.round(vis / 2));
  const firstEl = body.firstElementChild, lastEl = body.lastElementChild;
  const hasTopPad = !!(firstEl && firstEl.classList.contains('vpad'));
  const hasBotPad = !!(lastEl && lastEl !== firstEl && lastEl.classList.contains('vpad'));
  const domRows = Math.max(0, body.children.length - (hasTopPad ? 1 : 0) - (hasBotPad ? 1 : 0));
  const wantRows = Math.max(0, _virt.end - _virt.start);
  const domSynced = (domRows === wantRows) &&
    (hasTopPad === (_virt.start > 0)) &&
    (hasBotPad === (total - _virt.end > 0)) &&
    (wantRows >= Math.min(total - _virt.start, vis));
  const covered = domSynced && _virt.start <= needStart && _virt.end >= needEnd;

  // 路径 A：窗口仍完整覆盖视口 → 一个 DOM 都不碰（滚动时的常态）
  // ：滚动中再看「前方还剩几行」。旧逻辑要等视口**已经滚出**窗口才重建 ⇒
  // 快滚时那一帧就是整屏空白（探针实测 600px/帧 22/30 帧露白）。现在前方余量
  // 不够下 1.5 次滚动时就提前重建（超前缓冲）。
  if(!force && covered){
    if(!moving) return;
    const remain = _virt.dir > 0
      ? (_virt.end >= total ? Infinity : _virt.end - needEnd)
      : (_virt.start <= 0 ? Infinity : needStart - _virt.start);
    if(remain >= Math.ceil(vRows * 1.5) + 2) return;
  }

  let start, end;
  if(moving && !covered && vRows > span - vis){
    // 大跨度跳跃（拖滚动条 / 猛甩）：一次越过整个缓冲区，缓冲铺多少都来不及 ——
    // 先只铺视口（成本减半以上），停下 120ms 后由 virtFillLater 补齐缓冲。
    start = Math.max(0, needStart - 1);
    end = Math.min(total, needEnd + 1);
    if(end - start < vis + 2) start = Math.max(0, end - vis - 2);
    _virt.thin = true;
    virtFillLater();
  }else if(moving){
    // 方向感知：缓冲往滚动方向铺。快滚时身后只留 2 行、其余全给前方；慢滚身后留半屏。
    // 总跨度仍是 span（virtInsertTop / virtTrimWindow 的不变式不受影响）。
    const back = vRows >= Q / 2 ? 2 : Q;
    if(_virt.dir > 0){
      start = Math.max(0, needStart - back);
      end = Math.min(total, start + span);
      if(end - start < span) start = Math.max(0, end - span);
    }else{
      end = Math.min(total, needEnd + back);
      start = Math.max(0, end - span);
      if(end - start < span) end = Math.min(total, start + span);
    }
    _virt.thin = false;
  }else{
    // 路径 B（老口径，非滚动触发）：按「半屏」量化起点 —— 量化能让窗口在固定位置间跳，
    // 避免每滚几行就重建一次（不量化会退化成"每帧重建"）。
    start = Math.max(0, Math.floor((needStart - Q) / Q) * Q);
    end = Math.min(total, start + span);
    if(end - start < span) start = Math.max(0, end - span);
    _virt.thin = false;
  }
  _virt.start = start; _virt.end = end;

  // （批1）：**行节点复用**重建。
  // 旧实现是 `body.innerHTML = 占位 + N 行 HTML + 占位` —— N=54 行 × 10 列全部重新解析、
  // 重建样式（无头实测 2.03ms/次），抓包高峰期与「新会话上屏」抢主线程 ⇒ 滚动粘手。
  // 新实现：把已在 DOM 里的行节点按 id 捞出来**原地复用**，只给「新进入窗口的行」建节点；
  // 数据对象没变（引用相等）的行一个单元格都不重写 —— 同口径实测 0.27ms/次。
  const cols = visibleColumns();
  const sig = virtColSig(cols);
  const canReuse = (sig === _virt.colSig);   // 列布局变了就不能复用（单元格数/顺序对不上）
  _virt.colSig = sig;

  const live = new Map();
  if(canReuse){
    const kids = body.children;
    for(let i=0;i<kids.length;i++){
      const tr = kids[i];
      if(tr.dataset && tr.dataset.id) live.set(String(tr.dataset.id), tr);
    }
  }
  const firstKid = body.firstElementChild, lastKid = body.lastElementChild;
  const topPadEl = (firstKid && firstKid.classList.contains('vpad')) ? firstKid : null;
  const botPadEl = (lastKid && lastKid !== topPadEl && lastKid.classList.contains('vpad')) ? lastKid : null;

  // ：滚出窗口的旧行进回收池，给「新进入窗口的行」改写复用（见 virtRecycleRow）
  let pool = null;
  if(canReuse && live.size){
    const keep = new Set();
    for(let i=start;i<end;i++) keep.add(String(rows[i].id));
    pool = [];
    for(const [id, tr] of live) if(!keep.has(id)) pool.push(tr);
  }
  const frag = document.createDocumentFragment();
  if(start > 0){
    const p = topPadEl || virtPadNode(0, cols);
    p.style.height = Math.round(start * _virt.step) + 'px';
    frag.appendChild(p);
  }
  for(let i=start;i<end;i++){
    const f = rows[i];
    const tr = canReuse ? live.get(String(f.id)) : null;
    if(tr){
      if(tr._flow !== f){
        refreshFlowRow(tr, f);   // 只写「值真的变了」的单元格；顺带同步行级 class
        tr._flow = f;
      }else{
        syncRowClass(tr, f);     // 数据没变，但选中 / 已读 / 高亮可能变了
      }
      frag.appendChild(tr);
    }else{
      const old = (pool && pool.length) ? pool.pop() : null;
      frag.appendChild(old ? virtRecycleRow(old, f, cols) : flowRowNode(f, cols));
    }
  }
  const botRows = total - end;
  if(botRows > 0){
    const p = botPadEl || virtPadNode(0, cols);
    p.style.height = Math.round(botRows * _virt.step) + 'px';
    frag.appendChild(p);
  }
  body.replaceChildren(frag);
  scheduleHoverFix();   // 窗口重建后按落点校正一次高亮条
  virtMeasureStep();
  applyTargetST();
}
// 行节点回收：把滚出窗口的旧 <tr> 改写成新行，免掉「createElement × 列数 + 解析」
// （探针实测窗口重建耗时 44–70% 花在 flowRowNode）。只在列签名一致（canReuse）时被调用 ⇒ 单元格结构对得上。
function virtRecycleRow(tr, f, cols){
  tr.dataset.id = String(f.id);
  const tds = tr.children;
  for(let i=0;i<cols.length && i<tds.length;i++){
    const c = cols[i], td = tds[i];
    if(c.key === 'app' && typeof syncAppCellInPlace === 'function'){
      syncAppCellInPlace(td, f);
      continue;
    }
    const v = c.val ? String(c.val(f)) : '';
    if(td._v !== v){ td.innerHTML = v; td._v = v; }
    if(c.title){ const t = String(c.title(f)); if(td.title !== t) td.title = t; }
  }
  const cls = flowRowClass(f) || '';
  const hov = !!(_hoverRowId && String(f.id) === String(_hoverRowId));
  tr.className = hov ? (cls ? cls + ' row-hover' : 'row-hover') : cls;
  tr._flow = f;
  return tr;
}
// 瘦窗口补齐：滚动停下 ≥110ms 后按老口径重建一次完整窗口（行节点复用，成本低）。
function virtFillLater(){
  if(_virt.fillT) clearTimeout(_virt.fillT);
  _virt.fillT = setTimeout(function fill(){
    _virt.fillT = 0;
    if(!_virt.thin || !_virt.on) return;
    if(performance.now() - _virt.velAt < 110){ _virt.fillT = setTimeout(fill, 120); return; }
    _virt.thin = false;
    virtRender(true);
  }, 120);
}
// 滚动监听（挂一次）。节流到 rAF，窗口没变时内部直接返回。
function virtOnScroll(){
  _virt.lastScrollAt = performance.now();
  // ：程序性补偿 scrollTop 产生的那一次 scroll 事件直接吞掉（该字段原来只写不读）
  if(_virt.suppressScrollTop != null){
    const st = ($('.tablewrap') || {}).scrollTop;
    if(st == null || Math.abs(st - _virt.suppressScrollTop) < 2){
      _virt.suppressScrollTop = null;
      _virt.lastSt = st || 0;   // 程序性补偿不算用户滚动：只同步基准，不计速度
      return;
    }
  }
  // （快滚露白）：记录滚动方向与速度（行/次滚动事件），供 virtRender 做超前缓冲
  {
    const st = ($('.tablewrap') || {}).scrollTop || 0;
    const d = (st - _virt.lastSt) / (_virt.step || VIRT_DEFAULT_STEP);
    if(d){
      const now = performance.now();
      _virt.vel = (now - _virt.velAt) < 150 ? Math.max(Math.abs(d), _virt.vel * 0.6) : Math.abs(d);
      _virt.dir = d > 0 ? 1 : -1;
      _virt.velAt = now;
    }
    _virt.lastSt = st;
  }
  if(batchDetailPending()) return;   // 明细未加载：占位行不能被虚拟滚动重画（复核 G2）
  if(!_virt.on) return;
  if(_virt.raf) return;
  _virt.raf = requestAnimationFrame(()=>{ _virt.raf = 0; virtRender(false); });
}

// 顶部插入 n 行后的窗口维护（路径 C）：
// 用户不在顶部时，新行落在窗口之外 —— 只需把「顶部占位」加高 n 行、
// 并把 scrollTop 同步 +n 行，视口内容保持不动，无需重建任何行。
// 确保 DOM 顶部存在占位行并返回它（窗口从第 0 行起时原本没有占位）。
// 为什么要它：用户滚下去看历史时，「新行插在视口之上」必须由**占位高度**吸收 ——
// 只有「占位加高 + scrollTop 同步」才能让可见内容一动不动；缺占位时若只把下标往前推，
// 窗口与 DOM 会静默错位（行数对不上，virtRender 的「路径 A」还会一直判它够用）。
function virtEnsureTopPad(){
  const body = $('#flowBody');
  const first = body.firstElementChild;
  if(first && first.classList.contains('vpad')) return first;
  const n = Math.max(1, visibleColumns().length);
  let tds = '';
  for(let i=0;i<n;i++) tds += '<td></td>';
  tds += '<td class="qlist-filler"></td>';
  body.insertAdjacentHTML('afterbegin', `<tr class="vpad vpad-zero">${tds}</tr>`);
  return body.firstElementChild;
}

// 窗口内**就地**插入一行（不重建整窗）—— 「有序插入」路径的落点。
// 为什么必须就地：整窗重建会把既有行节点全部换新，鼠标悬停时浏览器要重新应用 `:hover`
// ⇒ 用户可见的闪烁。
// 行在 DOM 里的位置 = 该行在窗口内的序号（idx − _virt.start）。
function virtInsertRowAt(idx, f){
  const body = $('#flowBody');
  const html = flowRowHTML(f);
  // 同 id 旧行先摘掉：数据层（_virt.rows）已按 id 去重，但 DOM 里可能还留着上一条同 id 的行
  // ⇒ 直接插入会出现「同一条会话两行」（实测 dup=3）。摘掉后同步窗口下标，
  // 由调用方的 _virt.end += 1 抵消回原值。
  // ⚠ 必须先摘旧行再查 trs，否则 trs[0]/trs[pos] 可能恰好指向已被移除的脱离节点。
  const _dupRow = body.querySelector(`tr[data-id="${CSS.escape(f.id)}"]`);
  if(_dupRow){ _dupRow.remove(); _virt.end -= 1; }
  const trs = body.querySelectorAll('tr:not(.vpad)');
  if(!trs.length){
    const first = body.firstElementChild;
    if(first && first.classList.contains('vpad')) first.insertAdjacentHTML('afterend', html);
    else body.insertAdjacentHTML('afterbegin', html);
    return;
  }
  const pos = idx - _virt.start;
  if(pos <= 0) trs[0].insertAdjacentHTML('beforebegin', html);
  else if(pos >= trs.length) trs[trs.length-1].insertAdjacentHTML('afterend', html);
  else trs[pos].insertAdjacentHTML('beforebegin', html);
}
// 守窗口跨度不变式：超出 virtWindowSpan 时从**末尾**摘行
// （末尾在视口之下，摘掉不影响可见内容；这与 virtInsertTop 的收口同源）
// 窗口裁剪的「候选人」：摘掉尾部那一行，但**尾部是选中行时本轮不摘**。
// ⚠ DOM 行的位置 = 该行在窗口内的序号（idx − _virt.start）⇒ **只能摘尾部连续段**：
// 摘中间行会让「序号↔下标」的映射错位（virtInsertRowAt / virtSyncPads 都依赖它）。
// 选中行是用户可见的高亮对象，摘掉它的 DOM 节点 = 「选中高亮丢」（用户报过）
// ⇒ 一旦尾部是选中行就停：窗口跨度暂时超一点无害，mouseleave / 下次 virtRender 自然收敛。
// 返回 false = 本轮无法再摘（调用方 break，避免死循环）。
function virtTrimCandidate(trs){
  const last = trs[trs.length-1];
  const id = last && last.dataset ? last.dataset.id : null;
  if(id && (state.selectedIds.has(id) || state.selectedId === id)) return false;
  last.remove();
  return true;
}

function virtTrimWindow(){
  const body = $('#flowBody');
  const wrap = $('.tablewrap');
  const st = (wrap && wrap.scrollTop) ? wrap.scrollTop : 0;
  const first = Math.floor(st / (_virt.step || VIRT_DEFAULT_STEP));
  const vis = virtVisRows();
  const span = virtWindowSpan();
  // 裁剪下界必须高于当前可视区底边：垂直布局打开详情收缩 span 时，
  // 绝不能把可视区内的尾部行（甚至裁到选中行为止、导致选中行下方整片变空）删除。
  const minEnd = Math.min(_virt.rows.length, first + vis + 2);
  while(_virt.end - _virt.start > span && _virt.end > minEnd){
    const trs = body.querySelectorAll('tr:not(.vpad)');
    if(!trs.length) break;
    if(!virtTrimCandidate(trs)) break;
    _virt.end -= 1;
  }
  // 若因窗口起点偏高导致无法仅靠删尾收敛，或当前 DOM 窗口已无法覆盖视口，立刻以当前视口重建对齐。
  const needEnd = Math.min(_virt.rows.length, first + vis);
  if(_virt.end < needEnd || _virt.start > first){
    virtRender(true);
  }
}
// 占位高度与窗口下标对齐：顶部 = _virt.start 行，底部 = 总数 − _virt.end 行。
// 就地插入 / 摘行之后**必须**调用，否则滚动条总高度会与实际内容对不上。
function virtSyncPads(){
  const body = $('#flowBody');
  const total = _virt.rows.length;
  let first = body.firstElementChild;
  if(_virt.start > 0){
    const pad = (first && first.classList.contains('vpad')) ? first : virtEnsureTopPad();
    pad.style.height = Math.round(_virt.start * _virt.step) + 'px';
  }else if(first && first.classList.contains('vpad')){
    first.remove();
  }
  const botRows = Math.max(0, total - _virt.end);
  let last = body.lastElementChild;
  if(botRows > 0){
    if(!last || !last.classList.contains('vpad')){
      const n = Math.max(1, visibleColumns().length);
      let tds = '';
      for(let i=0;i<n;i++) tds += '<td></td>';
      tds += '<td class="qlist-filler"></td>';
      body.insertAdjacentHTML('beforeend', `<tr class="vpad vpad-zero">${tds}</tr>`);
      last = body.lastElementChild;
    }
    last.style.height = Math.round(botRows * _virt.step) + 'px';
  }else if(last && last.classList.contains('vpad')){
    last.remove();
  }
}

function virtPrepend(n){
  if(!_virt.on || n <= 0) return false;
  const wrap = $('.tablewrap');
  // ：补偿量改**名义**推算（n × 实测步进），并在写完占位高度后直接设 scrollTop。
  // 旧实现是「量参照行 rect → 写 pad 高度 → 再量参照行 rect → 写 scrollTop」，
  // read→write→read 在同一批里强制两次同步布局；抓包高峰期每秒十几批 ⇒ 滚动粘手。
  // 误差：step 是实测值（含边框），名义量与实际位移的差 < 1px/批，下一帧由 virtRender 收敛。
  const top = virtEnsureTopPad();
  const grow = Math.round(n * _virt.step);
  _virt.start += n; _virt.end += n;
  top.style.height = Math.round(_virt.start * _virt.step) + 'px';
  if(wrap && wrap.scrollTop > 0 && grow){
    _virt.lastScrollAt = performance.now();
    _virt.suppressScrollTop = (wrap.scrollTop || 0) + grow;
    wrap.scrollTop = _virt.suppressScrollTop;
  }
  return true;
}
function virtInsertTop(incoming){
  const body = $('#flowBody');
  if(!body || !incoming || !incoming.length) return false;

  // ---- 情形 ①②：未虚拟化 ----
  if(!_virt.on){
    // 超跨度就先升级（一次重建把 DOM 收敛到窗口大小）；必须在重建后写 scrollTop，避免被旧 scrollHeight 夹断
    if(_virt.rows.length > virtWindowSpan()){
      const wrap0 = $('.tablewrap');
      const stPre = wrap0 ? (wrap0.scrollTop || 0) : 0;
      if(wrap0 && stPre > 0){
        const targetST = stPre + Math.round(incoming.length * (_virt.step || VIRT_DEFAULT_STEP));
        virtRender(true, targetST);
      } else {
        virtRender(true);
      }
      return true;
    }

    // 未虚拟化也可能滚得动（virtWindowSpan ≈ 2.5 屏）。仅当用户不在顶部（st0 > 0）时才量参照行，
    // 停在顶部直接插入，避免每次实时刷屏触发 read→write→read 强制同步布局。
    const wrap = $('.tablewrap');
    const st0 = wrap ? (wrap.scrollTop || 0) : 0;
    let refEl = null, refTop = null;
    if(st0 > 0){
      const fv = Math.floor(st0 / _virt.step);
      const refFlow = (fv >= 0 && fv < _virt.rows.length) ? _virt.rows[fv] : null;
      refEl = refFlow ? body.querySelector('tr[data-id="' + CSS.escape(String(refFlow.id)) + '"]') : null;
      refTop = refEl ? refEl.getBoundingClientRect().top : null;
    }

    let html = '';
    for(let i=0;i<incoming.length;i++) html += flowRowHTML(incoming[i]);
    body.insertAdjacentHTML('afterbegin', html);
    _virt.start = 0;
    _virt.end = _virt.rows.length;

    // 只看「用户是否在顶部」：在顶部就该跟随（内容下移是期望行为），不补偿。
    if(wrap && st0 > 0){
      _virt.lastScrollAt = performance.now();
      const grow = (refEl && refTop != null && refEl.isConnected)
        ? (refEl.getBoundingClientRect().top - refTop)
        : incoming.length * _virt.step;
      if(grow){
        _virt.suppressScrollTop = (wrap.scrollTop || 0) + grow;
        wrap.scrollTop = _virt.suppressScrollTop;
      }
    }
    return true;
  }

  // ---- 情形 ④：已虚拟化但用户上滚了 ⇒ 不插 ----
  // 判据必须看**真实 scrollTop**，不能只看 start：virtRender 的「窗口已盖住视口
  // 就直接返回」路径不会更新 start ⇒ start===0 不等于用户在顶部。
  const wrap = $('.tablewrap');
  if(!listAtLatest()) return false;

  // ---- 情形 ③：已虚拟化 + 停在最新 ⇒ 置顶插入并 clamp ----
  // 若窗口起点尚未回到 0（如快滚回顶尚未触发 rAF），直接走整窗重建，避免把新行插到顶部占位行之前造成下半屏空白。
  if(_virt.start > 0){
    virtRender(true);
    return true;
  }
  // 读写分离：先读容器尺寸与滚动位再写 DOM，避免 insertAdjacentHTML 后读 clientHeight 触发强制同步布局。
  const vis = virtVisRows();
  const span = virtWindowSpan();
  const stNow = (wrap && wrap.scrollTop) ? wrap.scrollTop : 0;
  let html = '';
  for(let i=0;i<incoming.length;i++) html += flowRowHTML(incoming[i]);
  body.insertAdjacentHTML('afterbegin', html);

  const firstNow = Math.floor(stNow / (_virt.step || VIRT_DEFAULT_STEP));
  const minEnd = Math.min(_virt.rows.length, firstNow + vis + 2);
  _virt.end = Math.min(_virt.rows.length, _virt.end + incoming.length);
  if(_virt.end - _virt.start > span){
    _virt.end = Math.max(minEnd, _virt.start + span);
  }

  // 摘掉超出窗口的尾行（虚拟化的意义所在：DOM 行数恒定，且不裁掉当前可视区）
  const want = Math.max(0, _virt.end - _virt.start);
  const trs = body.querySelectorAll('tr:not(.vpad)');
  for(let i=trs.length-1;i>=want;i--) trs[i].remove();
  // 若实有 DOM 行数不足以铺满当前视口，立刻重建补齐。
  if(Math.min(trs.length, want) < Math.min(_virt.rows.length, firstNow + vis) - _virt.start){
    virtRender(true);
    return true;
  }
  virtSyncPads();
  return true;
}



// 让指定会话进入可视区（键盘上下移动用）。虚拟化后目标行可能不在 DOM 里，
// 不能再用 scrollIntoView（它只认已渲染的节点）。
//
// 注意：这里**不能**「设完 scrollTop 再调 virtRender(false)」——scrollTop 的赋值
// 要等浏览器下一帧才真正生效，virtRender 此刻读到的是旧值，会误判"窗口还覆盖"
// 而提前返回（实测：目标行卡在视口上方 592px 不动）。所以直接按目标下标算出
// 窗口、force 重建，再设 scrollTop，两步都基于同一份目标值。
function virtEnsureVisible(id){
  const wrap = $('.tablewrap');
  if(!wrap) return false;
  // 重建 DOM 前记录当前滚动位置（padHTML 保证总高度不变，scrollTop 不会被 innerHTML 重置）。
  // 下方 nearest 语义要用它判断目标行相对视口的位置。
  const oldST = wrap.scrollTop;
  if(!_virt.on){
    const tr = $(`#flowBody tr[data-id="${CSS.escape(String(id))}"]`);
    if(tr) tr.scrollIntoView({ block:'nearest' });
    return false; // 非虚拟滚动分支，原生 scrollIntoView、不重建 DOM
  }
  let idx = -1;
  for(let i=0;i<_virt.rows.length;i++){ if(_virt.rows[i].id === id){ idx = i; break; } }
  if(idx < 0) return false;
  // 可视高度：详情让位（applyListDock 加 paddingBottom）会压缩列表的实际可视区，
  // clientHeight 不含 padding，直接用会把目标行滚到「被详情挡住」的位置。
  const padB = parseFloat(getComputedStyle(wrap).paddingBottom) || 0;
  const visH = Math.max(24, wrap.clientHeight - padB);
  // 行真正能露出来的高度 = 可视高 − 表头高。
  // ⚠️ 表头是 sticky（`thead th{position:sticky;top:0}`），它**常驻视口顶部**、不随内容滚走，
  // 于是行的可见带其实是 [headH, clientHeight]，比 visH 矮整整一个表头。
  // 早期版本拿 visH 当可见带算 nearest，贴底后目标行会落在「表头正下方再往下 headH 像素」
  // 处 —— 看似贴底、其实被挤出容器（ 自验实测：行底超出容器底 30px、
  // `assert_listvirt.js` 的 kbRowVisible=false）。必须按可见带算。
  const headH = (() => {
    const h = wrap.querySelector('thead');
    return h ? Math.round(h.getBoundingClientRect().height) : 0;
  })();
  const band = Math.max(24, visH - headH);
  const vis = Math.max(4, Math.ceil(visH / _virt.step) + 1);
  const total = _virt.rows.length;

  // 窗口跨度：用与 virtRender 完全一致的公式重算，**不**依赖 _virt.end/_virt.start
  // （连续键盘移动时这两个值是上一轮的状态，用它会导致窗口起点漂移、占位高度错位）。
  const span = vis + Math.max(4, Math.round(vis / 2)) * 3;
  const Q = Math.max(4, Math.round(vis / 2));

  // 目标行应落在窗口内，并尽量居中。先算「理想起点」：让 idx 位于窗口约 1/3 处，
  // 这样向上/向下继续移动都有缓冲，不会每按一下都重建。
  let start = Math.max(0, Math.floor((idx - Q) / Q) * Q);
  let end = Math.min(total, start + span);
  if(end - start < span) start = Math.max(0, end - span);
  _virt.start = start; _virt.end = end;

  const cols = visibleColumns();
  let html = virtPadHTML(start);
  for(let i=start;i<end;i++) html += flowRowHTML(_virt.rows[i], cols);
  html += virtPadHTML(total - end);
  $('#flowBody').innerHTML = html;

  // nearest 语义：
  // 目标已在视口内 → 完全不动；在视口下方 → 让它**贴底**；在上方 → 贴顶。
  // 原实现 `(idx < total - vis) ? idx*step : 贴底` 只要还没到最后一页就把目标顶到视口最上方，
  // 于是往下按一下列表就跳一大截、目标行永远出现在顶部。
  // 贴底/贴顶都用 **band（可见带）** 而不是 visH —— 见上面 headH 的说明。
  const top = idx * _virt.step, bot = top + _virt.step;
  const maxST = Math.max(0, wrap.scrollHeight - visH);
  let newST = oldST;
  if(bot > oldST + band)      newST = Math.min(bot - band, maxST);  // 在视口下方 → 贴底
  else if(top < oldST)        newST = Math.max(0, top);             // 在视口上方 → 贴顶
  _virt.lastScrollAt = performance.now();
  wrap.scrollTop = newST;

  // 已重建 #flowBody.innerHTML —— 调用方需要重新 paintSelection 把选中状态画到新 tr 上。
  return true;
}

// 记录当前视口锚点（顶部若干可见行相对视口顶缘的偏移），供增量重筛或切回前台时保住浏览位置。
function virtCaptureAnchor(){
  const wrap = $('.tablewrap');
  if(!wrap || listAtLatest() || !_virt.rows.length) return null;
  const st = wrap.scrollTop || 0;
  const step = _virt.step || VIRT_DEFAULT_STEP;
  const firstVis = Math.max(0, Math.min(_virt.rows.length - 1, Math.floor(st / step)));
  const subPx = st - firstVis * step;
  const ids = [];
  for(let k = 0; k < 8 && (firstVis + k) < _virt.rows.length; k++){
    const row = _virt.rows[firstVis + k];
    if(row && row.id != null) ids.push({ id: String(row.id), off: k });
  }
  return ids.length ? { st, step, firstVis, subPx, ids } : null;
}

function virtResolveAnchorST(anchor){
  if(!anchor || !anchor.ids || !anchor.ids.length) return null;
  for(let i = 0; i < anchor.ids.length; i++){
    const item = anchor.ids[i];
    const idx = (typeof virtIdxOf === 'function')
      ? virtIdxOf(item.id)
      : _virt.rows.findIndex(r => r && String(r.id) === item.id);
    if(idx >= 0){
      return Math.max(0, Math.round((idx - item.off) * anchor.step + anchor.subPx));
    }
  }
  return null;
}

// 全量重绘（过滤条件变化 / 排序变化时调用）。按当前 sortState 排序后渲染。
// 性能：改为「重建应展示列表 + 渲染窗口」，DOM 中只保留可视区 ± 缓冲。
function renderList(opts){
  // ：重建 tbody 会把被 hover 的 td 从文档拿走，截断浮层收不到 mouseout；
  // 这里只收浮层（不动右键菜单，避免实时流量刷新把用户正开的菜单关掉）。
  try{ if(window.QLIST && QLIST.hideTip) QLIST.hideTip(); }catch(e){}
  trackHoverRow();   // 悬停跟踪（只挂一次，供 virtRender 重建后恢复高亮）
  const body = $('#flowBody');
  if(!body) return;
  // 历史批次明细懒加载：元信息到了、会话还没拉回来 ⇒ 表格区先给提示，
  // 表头与工具条保留。失败时可点击重试（委托见 bindListEvents 的 tbody click）。
  if(typeof isBatchTab === 'function' && isBatchTab()){
    const _lb = (typeof activeBatch === 'function') ? activeBatch() : null;
    if(_lb && isFileTabId(_lb.id) && _lb._missing){
      const cols = (typeof visibleColumns === 'function' ? (visibleColumns() || []).length : 0) || 1;
      body.innerHTML = '<tr class="hist-lazy-row"><td colspan="' + cols + '">' +
        '<div class="hist-empty file-missing">' + esc(QI18N.t('fv.file_missing', { path: _lb._missingPath || _lb.path || '' })) +
        ' <button type="button" class="btn sm file-retry">' + esc(QI18N.t('fv.retry')) + '</button></div></td></tr>';
      updateListStats(0);
      updateSelCount();
      return;
    }
    if(_lb && isFileTabId(_lb.id) && !Array.isArray(_lb.flows)){
      const cols = (typeof visibleColumns === 'function' ? (visibleColumns() || []).length : 0) || 1;
      const msg = _lb._loadErr
        ? '<div class="hist-empty file-retry" role="button" tabindex="0">' + esc(QI18N.t('fv.load_fail_retry')) + '</div>'
        : '<div class="hist-empty">' + esc(QI18N.t('fv.loading_file')) + '</div>';
      body.innerHTML = '<tr class="hist-lazy-row"><td colspan="' + cols + '">' + msg + '</td></tr>';
      updateListStats(0);
      updateSelCount();
      return;
    }
    if(_lb && !isFavTabId(_lb.id) && !Array.isArray(_lb.flows)){
      // 任何路径导致当前激活批次缺失 flows 且无在途请求时自动补触发加载，防止永久停在加载占位态。
      if(!_lb._loading && !_lb._loadP && !_lb._loadErr && typeof ensureBatchFlows === 'function'){
        const _retryBid = _lb.id;
        setTimeout(() => {
          if(state.listTab === 'batch:' + _retryBid) ensureBatchFlows(_retryBid);
        }, 0);
      }
      const cols = (typeof visibleColumns === 'function' ? (visibleColumns() || []).length : 0) || 1;
      const msg = _lb._loadErr
        ? '<div class="hist-empty hist-retry" role="button" tabindex="0" data-tip="' + esc(QI18N.t('fv.click_reload')) + '">' + esc(QI18N.t('fv.load_fail_retry')) + '</div>'
        : '<div class="hist-empty">' + esc(QI18N.t('fv.loading_history')) + '</div>';
      body.innerHTML = '<tr class="hist-lazy-row"><td colspan="' + cols + '">' + msg + '</td></tr>';
      updateListStats(0);
      updateSelCount();
      return;
    }
  }
  // ：筛选/搜索条件变了 ⇒ **先回顶部再重建**（见 listFilterSig 上方注释）。
  // 必须在 virtRebuildRows 之前：异步时间片路径会先拿旧 rows 渲染一帧。
  const _fsig = listFilterSig();
  const filterChanged = (_listFilterSig !== _fsig);
  if(filterChanged){ _listFilterSig = _fsig; virtScrollTop(); }
  const anchor = (!filterChanged && opts && opts.preserveAnchor) ? virtCaptureAnchor() : null;
  const rebuilt = virtRebuildRows(anchor ? (() => virtResolveAnchorST(anchor)) : null);
  if(rebuilt !== null){
    const targetST = anchor ? virtResolveAnchorST(anchor) : null;
    if(typeof targetST === 'number' && isFinite(targetST)){
      virtRender(true, targetST);
    }else{
      // 若行集变短且当前 scrollTop 超出新内容总高，先夹回有效范围再渲染窗口，避免首帧落在底部空白区
      const w = $('.tablewrap');
      if(w){
        const estMax = Math.max(0, Math.round(_virt.rows.length * _virt.step) - (w.clientHeight || 0));
        if(w.scrollTop > estMax) w.scrollTop = estMax;
      }
      virtRender(true);
    }
  }
  // 空态：
  // 无论「一条会话都没有」还是「被筛选条件筛掉了」，一律不给任何占位提示行 ——
  // 列表直接空白（用户要求：筛到空不提醒、展示空白即可；底部状态栏本来就有「显示: N」）。
  updateListStats(_virt.rows.length);
  updateSelCount();
  // 全量重排后 DOM 与 sortedFlows 一致，乱序标记清除
  _orderDirty = false;
  if(rebuilt !== null) virtClampListScroll();   // ：行集变短后把越界的 scrollTop 夹回有效范围
}
function appendFlow(f){
  if(isBatchTab()) return;          // 看历史批次时实时数据只进 state.flows
  if(!passFilter(f)) return;

  if(!isDefaultSort()){
    // 修（问题3）：原先无条件 virtRender(true) ⇒ body.innerHTML 整体重写
    // ⇒ 自定义排序下新流量一来照样闪。改成：先算出它该落在第几位，
    // 若该位置落在当前窗口内就**就地插一行**（virtInsertRowAt 专为此而写），
    // 只有落在窗口外才重建（那种情况用户看不到那一行，重建不产生可见闪烁）。
    const idx = virtPlaceOrdered(f);
    const inWin = _virt.on ? (idx >= _virt.start && idx < _virt.end) : true;
    if(inWin){
      const rowBody = $('#flowBody');
      if(_virt.on){
        virtInsertRowAt(idx, f); _virt.end += 1;
        virtTrimWindow(); virtSyncPads();
      } else if(rowBody){
        // 未虚拟化：按 DOM 序号插到对应位置（同样不碰已有行）
        const trs = rowBody.querySelectorAll('tr[data-id]');
        const at = Math.max(0, Math.min(idx, trs.length));
        const html = flowRowHTML(f, visibleColumns());
        if(at >= trs.length) rowBody.insertAdjacentHTML('beforeend', html);
        else trs[at].insertAdjacentHTML('beforebegin', html);
        _virt.end = rowBody.querySelectorAll('tr[data-id]').length;
      }
    } else {
      virtRender(true);
    }
    updateListStats(_virt.rows.length);
    return;
  }

  _virt.rows.unshift(f);
  virtIdxAdd(f.id, 0, _virt.rows.length);
  virtIdsSync().add(String(f.id));
  while(_virt.rows.length > rowCap()) virtIdDrop();

  // 上滚了：数据已进 rows，但不碰 DOM（避免把用户正在看的内容推走）。
  // 滚回顶部时由 flushPending / virtRender 自然补上。
  if(!listAtLatest()) return;

  // 修（B）：**不要再退回 virtRender**。
  // 原先 'if(!virtInsertTop([f])) virtPrepend(1)' 有两条路会重建整窗 DOM
  // （列表超跨度、或用户在下方且 virtPrepend 失败）⇒ body.innerHTML 整体重写
  // ⇒ 鼠标下那行 :hover 断掉 = 闪。现在改成：
  // · 未虚拟化（短列表）⇒ 就地插到最前，不重建
  // · 已虚拟化（长列表）⇒ 走 virtInsertRowAt(0) 就地插一行（该函数专为此而写）
  // 两条路都不碰已有行节点。
  const body = $('#flowBody');
  if(!body) return;
  if(!_virt.on){
    if(_virt.rows.length > virtWindowSpan()){
      virtRender(true);
      return;
    }
    body.insertAdjacentHTML('afterbegin', flowRowHTML(f, visibleColumns()));
    // 不硬设 end：以「DOM 里实际有几行」为准（上滚过 / 刚切过筛选时 rows 与 DOM 可能不等长）。
    _virt.start = 0;
    _virt.end = body.querySelectorAll('tr[data-id]').length;
    virtMeasureStep();
  } else if(_virt.start > 0){
    virtRender(true);
  } else {
    virtInsertRowAt(0, f); _virt.end += 1;
    virtTrimWindow(); virtSyncPads();
    if((_virt.end - _virt.start) < Math.min(_virt.rows.length, virtVisRows())) virtRender(true);
  }
}


// 高频轻活 / 低频重活分离：
// 「高」档是**每帧**调本函数，而 activeFlows.length 与 hasUnknownAppPackage 都是
// **O(状态条数) 的全表扫描**（5 万条会话时每帧几十万次比较），长列表下这笔钱会吃掉帧预算。
// 因此：条数标签照旧即时更新（O(1)），总流量 / 已过滤 / 应用名补拉降频到 ~250ms。
let _statsHeavyAt = 0;
let _statsHeavyTimer = 0;
function updateListStats(shown){
  if(_findBusy) return;   // 分块重筛进行中：状态栏保持「搜索中…」，别被覆盖（见 virtRebuildRows）
  // 行数口径：虚拟化后 DOM 里只有窗口内的行，不能再用 body.children.length
  // （它还含上下两个占位行）。统一以「应展示列表」长度为准。
  const rows = (typeof shown === 'number') ? shown : _virt.rows.length;
  $('#stShown').textContent = QI18N.t('fv.shown', { n: rows });
  updateStatusSelCount();
  updateLiveTabLabel(rows);
  scheduleWorkbenchRefresh();   // 工作台面板开着时，条目右侧的计数跟着实时刷新
  // 重活降频：最多晚 ~250ms 追上（界面上只是状态栏那两个数字稍后一拍）
  const wait = 250 - (performance.now() - _statsHeavyAt);
  if(wait > 0){
    if(!_statsHeavyTimer) _statsHeavyTimer = setTimeout(()=>{ _statsHeavyTimer = 0; updateListStatsHeavy(); }, wait);
    return;
  }
  updateListStatsHeavy();
}
function updateListStatsHeavy(){
  _statsHeavyAt = performance.now();
  const total = activeFlows().length;
  const rows = _virt.rows.length;
  $('#stTotal').textContent = QI18N.t('fv.total', { n: total });
  const fc = $('#filterCount');
  if(fc) fc.textContent = (rows !== total) ? QI18N.t('fv.filtered', { n: total - rows }) : '';
  // 手机流量的应用名来自后端缓存（CMFA 推送），还没拿到时补拉一次（内部有 5s 最短间隔）
  if(hasUnknownAppPackage()) scheduleAppMetaRefresh();
  updateFindStats();   // 命中 N 条（其中 K 条未加载）在重活里算，避免每帧扫命中集合
}
// 「调试(N)」里 N 的口径：**当前列表实际显示的条数**（有筛选时即筛选后的条数）。
// 改了筛选条件后必须同步刷新，否则标签会一直停在上一次的数字。
// 停在历史批次 tab 时「调试」仍代表实时会话，用实时总数，免得被批次行数带偏。
function listedCount(){
  try {
    const list = activeFlows() || [];
    let n = 0;
    for(let i = 0; i < list.length; i++){ if(passFilter(list[i])) n++; }
    return n;
  } catch(e){ return (state.flows || []).length; }
}
// 只改标签文本，不重建 tab，避免闪烁。
// 注意要改 .lt-label 子元素：直接写 tab.textContent 会把里面的图标/关闭按钮一起清掉。
// 「调试(N)」的 N：**唯一口径**。批次 tab 下恒用实时会话数，否则用当前列表实际显示条数。
// ：renderListTabs 与 updateLiveTabLabel 以前各写一套 —— 切到批次 tab 时
// renderListTabs 用 listedCount（此时拿到的是批次行数），标签先被画成历史条数、
// 随后 updateLiveTabLabel 再改回来，用户看到的就是「调试数量短暂变成历史数量」。
function liveTabCount(shown){
  if(typeof isBatchTab === 'function' && isBatchTab()){
    try { return (state.flows || []).filter(passFilter).length; } catch(e){ return (state.flows || []).length; }
  }
  return (typeof shown === 'number') ? shown : listedCount();
}
let _liveTabIndRaf = 0;
function updateLiveTabLabel(shown){
  const el = document.querySelector('#listTabs .ltab[data-key="live"] .lt-label');
  if(!el) return;
  const txt = QI18N.t('fv.debug_tab', { n: liveTabCount(shown) });
  if(el.textContent === txt) return;   // 文本没变就没有宽度变化，不必再量一次布局
  el.textContent = txt;
  // 将滑块宽度的布局测量延至下一帧 rAF，避免在每次 SSE 刷屏写完表格与标签文本后立即触发强制同步布局。
  if(typeof requestAnimationFrame === 'function'){
    if(!_liveTabIndRaf){
      _liveTabIndRaf = requestAnimationFrame(() => {
        _liveTabIndRaf = 0;
        syncTabIndicator($('#listTabs'), { variant:'list', activeSel:'.ltab.active', keyAttr:'data-key', animate:false });
      });
    }
  } else {
    syncTabIndicator($('#listTabs'), { variant:'list', activeSel:'.ltab.active', keyAttr:'data-key', animate:false });
  }
}

// 事件委托：整个 tbody 只绑一次点击，避免为每行绑事件（性能关键）
// 支持多选：普通点击单选；Ctrl/Cmd+点击加选；Shift+点击区间选。
function bindListEvents(){
  // B7：状态栏「载入更早」入口（历史批次 tab 下由 syncOlderBtn 隐藏）
  const _blo = $('#btnLoadOlder');
  if(_blo) _blo.onclick = ()=> loadOlderFlows();
  // 滚动到底自动续拉：观察列表底部哨兵（保留原按钮，SPEC §3-7）
  if(typeof setupOlderAutoLoad === 'function') setupOlderAutoLoad();
  const tbody = $('#flowBody');
  const wrap = document.querySelector('.tablewrap');
  watchFlowFiller();
  const dimSelection = ()=>{
    if(state.selectedIds.size > 0 && !state.selDimmed){
      state.selDimmed = true;
      paintSelection();
    }
  };
  let blankPress = null;
  window.addEventListener('pointerdown', (e)=>{
    blankPress = null;
    const inFlowRow = !!(e.target && e.target.closest && e.target.closest('#flowBody tr[data-id]'));
    let onWrapScrollbar = false;
    if(wrap && e.target === wrap){
      const r = wrap.getBoundingClientRect();
      onWrapScrollbar = e.clientX < r.left + wrap.clientLeft || e.clientY < r.top + wrap.clientTop ||
        e.clientX >= r.left + wrap.clientLeft + wrap.clientWidth || e.clientY >= r.top + wrap.clientTop + wrap.clientHeight;
    }
    // 点击列表行以外任意区域（详情面板、搜索框、顶栏/侧栏、列表空白等，滚动条除外）立即切失焦态
    if(!inFlowRow && !onWrapScrollbar){
      dimSelection();
    }
    if(!wrap || e.target !== wrap || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey || onWrapScrollbar) return;
    if(document.querySelector('.rpd.show, .redlg.show, .cgdlg.show, .namedlg.show, .bpdlgmask.show')) return;
    try{ if(window.LAYER){ LAYER.sync(); if(LAYER.hasOpen()) return; } }catch(_e){ return; }
    blankPress = {id:e.pointerId, x:e.clientX, y:e.clientY, top:wrap.scrollTop, left:wrap.scrollLeft,
      selection:String(window.getSelection() || ''), moved:false};
  }, true);
  window.addEventListener('pointermove', (e)=>{
    if(blankPress && e.pointerId === blankPress.id &&
       (Math.abs(e.clientX - blankPress.x) > 4 || Math.abs(e.clientY - blankPress.y) > 4)) blankPress.moved = true;
  }, true);
  window.addEventListener('pointercancel', ()=>{ blankPress = null; }, true);
  window.addEventListener('pointerup', (e)=>{
    const press = blankPress; blankPress = null;
    if(!press || e.pointerId !== press.id || e.target !== wrap || e.button !== 0 || e.defaultPrevented ||
       e.ctrlKey || e.metaKey || e.shiftKey || e.altKey || press.moved ||
       Math.abs(e.clientX - press.x) > 4 || Math.abs(e.clientY - press.y) > 4 ||
       wrap.scrollTop !== press.top || wrap.scrollLeft !== press.left) return;
    const selection = String(window.getSelection() || '');
    if(selection && selection !== press.selection) return;
    if(window.LAYER && LAYER.hasOpen()) return;
    lastPress = null;
    dimSelection();
  }, true);
  // 窗口失焦或焦点切到输入框/详情区（如 Ctrl+F 聚焦搜索框）时，选中行同步切为失焦态
  window.addEventListener('blur', dimSelection);
  document.addEventListener('focusin', (e)=>{
    const t = e.target;
    if(!t || !t.closest || t.closest('#flowBody')) return;
    if(t.matches('input,textarea,select,[contenteditable]') || t.closest('#detailPane')){
      dimSelection();
    }
  });
  /* ：一次点击 = mousedown → mouseup → click。抓包上屏会在这两个事件之间
     把行整体下移或替换（顶部插行 / 同 id 行 remove 后重插 / 尾部修剪），此时 mouseup
     命中的已不是同一 <tr>，浏览器就把 click 派发到两者的最近公共祖先（也就是 tbody）
     ⇒ e.target.closest('tr') 为 null，整次点击被静默丢弃。用户报「切换会话点好几下
     才切得过去」，流量越大命中率越高（已用 headless Edge + CDP 复现）。修法：按下时
     记住行 id，click 认不到行就用它兜底（限 1.5s 内、指针位移 ≤12px，避免误选）。 */
  // 手势目标以 pointerdown 那一刻为准；用虚拟行下标替代逐行 getBoundingClientRect 快照，
  // 消除每次单击时的整表强制同步布局，仍能准确识别实时顶部插行导致的下推。
  let pressRowId = null, pressAt = 0, pressX = 0, pressY = 0, pressRowIdx = -1;
  // 最近一次「已提交」的手势：自建双击判定用（原生 dblclick 只作兜底，见下方）
  let lastPress = null;              // { id, at, x, y, rowIdx, mod, wasOpen }
  let gestureHandledAt = 0;          // 自建路径刚处理过 ⇒ 紧随其后的原生 dblclick 让位
  const DOUBLETAP_MS = 500;          // 与 Windows 默认双击间隔同量级（更慢的用户由原生 dblclick 兜底）
  const DOUBLETAP_PX = 12;
  const rowIndexOf = (id)=>{
    if(!id) return -1;
    if(typeof virtIdxOf === 'function') return virtIdxOf(id);
    return -1;
  };
  // 第二次按下：目标是同一行 ⇒ 同一手势；换了行，但上次那一行在列表中的下标增大了
  // （顶部新插行将其向下推走）且当前行位于其上方 ⇒ 同样视为同一手势。
  const sameGesture = (prev, idNow, idxNow)=>{
    if(String(prev.id) === String(idNow)) return true;
    if(prev.rowIdx < 0) return false;
    const prevIdxNow = rowIndexOf(prev.id);
    if(prevIdxNow > prev.rowIdx && (idxNow < 0 || idxNow < prevIdxNow)) return true;
    return false;
  };
  // 双击语义：本次手势开始前**详情就开在这一条** ⇒ 关；否则选中并打开（只渲染一次）。
  // ⚠ wasOpen 必须取「第一次点击提交选中之前」的快照：否则「详情开着 A → 双击 B」时，
  // 第一次点击已把选中改成 B，第二次就会被误判成「同一项」而关掉面板（实测复现）。
  const toggleDetailFor = (id, wasOpen)=>{
    if(!id) return;
    if(wasOpen){
      if(state.detailOpen){ closeDetail(); return; }
      openDetail(); renderDetail(); return;
    }
    const same = (String(state.selectedId) === String(id) && state.selectedIds.size === 1);
    openDetail();
    if(same){ renderDetail(); } else { selectOne(id); }   // selectOne 内部已含 paintSelection + renderDetail
  };
  tbody.addEventListener('pointerdown', (e)=>{
    if(e.button !== 0){ pressRowId = null; pressRowIdx = -1; return; }
    const tr = e.target && e.target.closest ? e.target.closest('tr') : null;
    if(tr && tr.dataset.id){
      pressRowId = tr.dataset.id; pressAt = performance.now();
      pressX = e.clientX; pressY = e.clientY;
      pressRowIdx = rowIndexOf(pressRowId);
    } else { pressRowId = null; pressRowIdx = -1; }
  }, true);
  tbody.addEventListener('pointercancel', ()=>{ pressRowId = null; pressRowIdx = -1; }, true);
  // 单击 = 选中/切换（详情面板关闭时**只选中不打开**，这是设计如此：打开/关闭走双击、X、Esc）。
  // ：选中改为 **pointerup 当场提交**（不再等 click / 220ms 兜底）；
  // click 只在「没有 pointer 事件」的环境里兜底。
  const pickRow = (id, e)=>{
    if(!id) return;
    state.lastArea = 'list';
    if(e.shiftKey && state.selAnchor){
      selectRange(state.selAnchor, id, !!(e.ctrlKey || e.metaKey));
    } else if(e.ctrlKey || e.metaKey){
      toggleMulti(id);
    } else {
      // 普通点击：单选并把锚点移到本行。
      // 锚点必须跟随普通点击移动 —— 用户心智里「上次点的那行」就是 Shift
      // （为支持“A→B→Shift+A”扩展选区），结果用户点 A 后滚动到别处普通点 B
      // 查看、再 Shift+C，选区却仍从 A 起算（实测：期望 165..152 共 14 条，
      // 实际按更早的 148 起算只选了 5 条）。该冷门手法弃用。
      selectOne(id);
    }
  };
  let lastUpAt = 0;   // 最近一次 pointerup 提交时刻：紧随其后的 click 让位（只认指针手势）
  tbody.addEventListener('click', (e)=>{
    // 文件标签 / 历史批次明细加载失败时的重试
    const _fr = e.target.closest ? e.target.closest('.file-retry') : null;
    if(_fr){
      e.stopPropagation();
      const _fb = (typeof activeBatch === 'function') ? activeBatch() : null;
      if(_fb && isFileTabId(_fb.id)) ensureFileTabLoaded(_fb.id, true);
      return;
    }
    const _lr = e.target.closest ? e.target.closest('.hist-retry') : null;
    if(_lr){
      e.stopPropagation();
      const _lb = (typeof activeBatch === 'function') ? activeBatch() : null;
      if(_lb) ensureBatchFlows(_lb.id, true);
      return;
    }
    // ：pointerup 已当场提交过这次点击（含自建双击）⇒ click 让位，
    // 否则 Ctrl 多选会被 toggle 两次、双击会「开了又关」。
    if(performance.now() - lastUpAt < 500) return;
    let tr = e.target.closest ? e.target.closest('tr') : null;
    if((!tr || !tr.dataset.id) && pressRowId && (performance.now() - pressAt) < 1500
       && Math.abs(e.clientX - pressX) <= 12 && Math.abs(e.clientY - pressY) <= 12){
      const row = document.querySelector('#flowBody tr[data-id="' + CSS.escape(pressRowId) + '"]');
      tr = row || { dataset: { id: pressRowId } };   // 行已被裁掉也照样切到那条会话
    }
    pressRowId = null;
    if(!tr || !tr.dataset.id) return;
    pickRow(tr.dataset.id, e);
  });
  tbody.addEventListener('pointerup', (e)=>{
    if(e.button !== 0 || !pressRowId) return;
    if(Math.abs(e.clientX - pressX) > 12 || Math.abs(e.clientY - pressY) > 12){
      pressRowId = null; pressRowIdx = -1;
      return;                                    // 拖拽/滚动：不算点击
    }
    const id = pressRowId, upAt = performance.now(), idx0 = pressRowIdx;
    pressRowId = null; pressRowIdx = -1;
    // 自建双击：与上一次手势「同点、同目标（或被列表推走）」⇒ 开/关详情，不再改选中。
    // 原生 dblclick 要求两次点击命中同一元素，实时插行时经常**根本不派发**。
    const noMod = !e.ctrlKey && !e.metaKey && !e.shiftKey;
    if(noMod && lastPress && !lastPress.mod && (upAt - lastPress.at) <= DOUBLETAP_MS
       && Math.abs(e.clientX - lastPress.x) <= DOUBLETAP_PX
       && Math.abs(e.clientY - lastPress.y) <= DOUBLETAP_PX
       && sameGesture(lastPress, id, idx0)){
      const gid = lastPress.id, wasOpen = !!lastPress.wasOpen;
      lastPress = null;
      gestureHandledAt = upAt;
      lastUpAt = upAt;         // 紧随其后的 click 让位（否则会「开了又关」/多选 toggle 两次）
      toggleDetailFor(gid, wasOpen);
      return;
    }
    // 普通单击/多选：**当场提交**（旧实现靠 220ms 定时器等 click，单击要慢半拍且易与 click 打架）
    // 先快照「这一次点击之前详情是否正开在本行」——pickRow 会改选中，晚了就测不出来
    const wasOpen = !!(state.detailOpen && String(state.selectedId) === String(id)
                       && state.selectedIds.size === 1);
    lastPress = { id, at: upAt, x: e.clientX, y: e.clientY, rowIdx: idx0,
                  mod: !!(e.ctrlKey || e.metaKey || e.shiftKey), wasOpen };
    lastUpAt = upAt;
    pickRow(id, e);
  }, true);
  // 双击：单选该行并弹出会话详情浮窗（对齐参考视频：浮窗不可拖动，X/Esc 关闭；
  // 浮窗已打开时单击其他行即联动切换内容，无需再次双击）
  tbody.addEventListener('contextmenu', (e)=>{
    const tr=e.target.closest('tr'); if(!tr || !tr.dataset.id) return;
    e.preventDefault();
    // ：右键的若不是已选中项 -> 单选它；若在已选中的多选集合里 -> 保留多选
    // （原先无条件 selectOne 会把多选收敛成 1，导致「复制选中的 N 条 URL」永远不出现）。
    if(state.selectedIds && state.selectedIds.has(tr.dataset.id)){
      state.selectedId = tr.dataset.id;
      state.selDimmed = false;
      if(typeof paintSelection === 'function') paintSelection();
    } else {
      selectOne(tr.dataset.id);
    }
    showFlowMenu(e.clientX,e.clientY);
  });
  // 原生 dblclick 只作兜底：自建双击会先一步处理；这里再兜一次「极快双击」等边界。
  tbody.addEventListener('dblclick', (e)=>{
    const tr = e.target.closest('tr');
    if(!tr || !tr.dataset.id) return;   // 空态占位行忽略
    e.preventDefault();
    // 见 SPEC/ref §10
    // **再次双击同一项 = 关闭详情**；判据收紧为「双击的正是当前唯一选中项、且详情已开」。
    if(performance.now() - gestureHandledAt < 400) return;   // 自建路径刚处理过 ⇒ 让位，避免开了又关
    const wasOpen = !!(lastPress && String(lastPress.id) === String(tr.dataset.id) && lastPress.wasOpen);
    toggleDetailFor(tr.dataset.id, wasOpen);
  });
// 见 SPEC/ref §10
  const cc = $('#respTabClose');
  if(cc) cc.onclick = () => closeDetail();
  // ：`#btnReplaySel / #btnDeleteSel / #btnAISel` 三个按钮已移除
  // （功能保留在右键菜单与快捷键），故此处不再绑定。
}
