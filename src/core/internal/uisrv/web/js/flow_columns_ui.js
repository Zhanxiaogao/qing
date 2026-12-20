function fmtDur(ms){
  if(ms === null || ms === undefined || ms === '') return '—';
  const n = Number(ms);
  if(!isFinite(n) || n < 0) return '—';
  if(n < 1000) return Math.round(n) + 'ms';
  return (n / 1000).toFixed(1) + 's';
}
function fmtSize(n){
  if(n==null) return '';
  if(n < 1024) return n + ' B';
  if(n < 1024*1024) return (n/1024).toFixed(1) + ' KB';
  return (n/1024/1024).toFixed(2) + ' MB';
}

// 见 SPEC/ref §10
// （方法在 URL 之前、服务器IP 在时长之前 ✓）
// 见 SPEC/ref §10
// 下面两个常量**只列「默认列 / 顶层菜单项」的顺序**；其余（分组子菜单、置灰项、后续新增列）按 `COLUMNS` 原序兜底 ✓。
const COL_RENDER_FIRST = ['result','id','icon','method','url','status','serverIP','duration','size','reqStart'];
const COL_MENU_ORDER = ['id','icon','name','path','url','method','status','protocol','host','duration',
  'streamId','connId','source','proxy','interceptor','devLabel','device','app','remark'];

// 当前可见列（按 COLUMNS 顺序）
function visibleColumns(){
  const cols = COLUMNS.filter(c => colState.visible.has(c.key));
  const ord = colState.order;
  // 见 SPEC/ref §10
  const basePos = (c) => {
    const i = COL_RENDER_FIRST.indexOf(c.key);
    return i >= 0 ? i : 1000 + COLUMNS.findIndex(x => x.key === c.key);
  };
  if(!ord || !ord.length) return cols.slice().sort((a, b) => ((b.pinned ? 1 : 0) - (a.pinned ? 1 : 0)) || (basePos(a) - basePos(b)));
  // 用户拖出来的顺序优先；顺序表里没有的列（例如之后新加的列）按 COLUMNS 原顺序接在后面，
  // 免得「新列不知道跑哪去了」。固定列（pinned）恒排最前，与 COLUMNS 定义一致。
  const pos = (c) => {
    const i = ord.indexOf(c.key);
    return i >= 0 ? i : 10000 + COLUMNS.findIndex(x => x.key === c.key);
  };
  return cols.slice().sort((a, b) => ((b.pinned ? 1 : 0) - (a.pinned ? 1 : 0)) || (pos(a) - pos(b)));
}

// 渲染表头（支持：列宽拖拽 + 点击排序 + 右键菜单）
//
// - 弹性列（默认 URL）未被用户手动拖过时：自动吸收富余/缺口铺满容器，
// 空间不足时最多压缩到 FLEX_MIN，仍超出则如实超出（横向滚动条）；
// - 弹性列一旦被用户拖动过（colState.widths 中有记录）：视为固定宽度，
// 不再自动铺满——总宽小于容器则右侧留白，大于容器则横向滚动；
// - 用户拖动其他列时，该列宽度固定，差额在松手后由仍自由的弹性列吸收。
// 主列表的最小列宽（与 QLIST 同一口径）：固定列取定义宽，其余列 = 列名实测宽 + 32。
// 定板：列名保底优先 —— 拖到最窄也必须看得见列名。
function colMinWidth(c){
  if(!c) return 40;
  if(c.pinned) return Math.max(1, Math.round(c.width || 28));
  if(window.QLIST) return QLIST.minWidth({ label:c.label, width:c.width, role:'key' });
  return 40;
}
function renderHead(){
  const cols = visibleColumns();
  // 定板：彻底取消弹性列 —— 所有列始终按各自固定 px 宽度显示，
  // 拖哪列只改哪列，窗口缩放与松手后绝不改变其余任何列的宽度（变窄横滚、变宽留白）。
  const final = {};
  cols.forEach(c => {
    final[c.key] = c.pinned ? Math.round(c.width || 28) : Math.max(colMinWidth(c), Math.round(colState.widths[c.key] || c.width || 120));
  });

  $('#colHead').innerHTML = cols.map(c => {
    const w = final[c.key];
    // 排序箭头：仅当前排序列显示
    const arrow = sortState.key === c.key ? (sortState.dir === 'asc' ? ' ↑' : ' ↓') : '';
    const sortable = c.sort ? ' sortable' : '';
    const pinned = c.pinned ? ' pinned-col' : '';
    const resizer = c.pinned ? '' : `<span class="col-resizer" data-resize="${c.key}"></span>`;
    return `<th class="${sortable}${pinned}" style="width:${w}px;min-width:${w}px;max-width:${w}px" data-key="${c.key}" data-sortable="${c.sort?1:0}"${c.pinned ? '' : ' draggable="true"'}>` + // ssot-allow: 动态列宽
             (c.label ? `<span class="th-label">${esc(c.label)}</span>` : '') +
             (arrow ? `<span class="sort-arrow">${arrow.trim()}</span>` : '') +
             resizer +
           `</th>`;
  }).join('') + '<th class="qlist-filler" aria-hidden="true"></th>';

  // 表格总宽 = Σ各可见列固定宽（不铺满拉伸，也不压缩），剩余宽度交给填充列
  const total = cols.reduce((s, c) => s + final[c.key], 0);
  const t = $('#flowTable');
  t.style.width = total + 'px';
  t.style.minWidth = '0';
  bindColDrag();   // R4-a/B1：拖拽调列序（表头重绘后必须重新绑定，同列宽拖拽）
  bindHeadEvents();
  syncFlowFillerWidth();
}

// 尾随填充列宽度（主列表）：
// 列宽一律由各列自己决定，这里只把「容器剩余宽度」写进填充列 —— 于是表格恰好与容器等宽，
// 行底色（tr 的 background-image）才能一直铺到右边界。total 由调用方传入可省一次逐列读数。
function applyFlowFillerWidth(total){
  const table = $('#flowTable'), head = $('#colHead');
  if(!table || !head) return;
  const fill = head.querySelector('th.qlist-filler');
  if(!fill) return;
  const wrap = table.closest('.tablewrap');
  const wrapW = wrap ? (wrap.clientWidth || 0) : 0;
  const fillerW = (wrapW > 0 && total < wrapW) ? (wrapW - total) : 0;
  const px = fillerW + 'px';
  if(fill.style.width !== px){
    fill.style.width = px;
  }
  const tw = (total + fillerW) + 'px';
  if(table.style.width !== tw) table.style.width = tw;
  table.classList.toggle('qlist-has-filler', fillerW > 0);
}
function syncFlowFillerWidth(){
  const head = $('#colHead');
  if(!head) return;
  let total = 0;
  head.querySelectorAll('th[data-key]').forEach(th => {
    total += (parseInt(th.style.width, 10) || th.offsetWidth || 0);
  });
  applyFlowFillerWidth(total);
}
let _flowFillerRO = null;
// 容器宽度变化的唯一来源：列表让位给详情 / 拖详情边 / 窗口缩放 / 侧栏收起。
function watchFlowFiller(){
  if(_flowFillerRO || typeof ResizeObserver !== 'function') return;
  const wrap = document.querySelector('.tablewrap');
  if(!wrap) return;
  _flowFillerRO = new ResizeObserver(() => syncFlowFillerWidth());
  _flowFillerRO.observe(wrap);
}


// R4-a/B1：拖拽调列序。
// 固定列（pinned）不给 draggable；拖到 .col-resizer 上不算拖列。
function bindColDrag(){
  const head = $('#colHead'); if(!head) return;
  let dragKey = null;
  let dropAfter = false;
  const clearDropCls = () => {
    head.querySelectorAll('th').forEach(x => x.classList.remove('col-drop-left', 'col-drop-right'));
  };
  head.querySelectorAll('th[data-key][draggable="true"]').forEach(th => {
    th.addEventListener('dragstart', (e) => {
      if(e.target && e.target.classList && e.target.classList.contains('col-resizer')){ e.preventDefault(); return; }
      dragKey = th.dataset.key;
      th.classList.add('col-dragging');
      try{ e.dataTransfer.setData('text/plain', dragKey); e.dataTransfer.effectAllowed = 'move'; }catch(err){}
    });
    th.addEventListener('dragend', () => {
      th.classList.remove('col-dragging');
      clearDropCls();
      dragKey = null;
    });
    th.addEventListener('dragover', (e) => {
      if(!dragKey || th.dataset.key === dragKey) return;
      e.preventDefault();
      try{ e.dataTransfer.dropEffect = 'move'; }catch(err){}
      const r = th.getBoundingClientRect();
      dropAfter = (e.clientX - r.left) >= (r.width / 2);
      clearDropCls();
      th.classList.add(dropAfter ? 'col-drop-right' : 'col-drop-left');
    });
    th.addEventListener('dragleave', () => {
      th.classList.remove('col-drop-left', 'col-drop-right');
    });
    th.addEventListener('drop', (e) => {
      e.preventDefault();
      const src = dragKey, dst = th.dataset.key;
      const r = th.getBoundingClientRect();
      const after = (r.width > 0) ? ((e.clientX - r.left) >= (r.width / 2)) : dropAfter;
      clearDropCls();
      dragKey = null;
      if(!src || !dst || src === dst) return;
      reorderColumn(src, dst, after);
    });
  });
}
// reorderColumn：把 src 列挪到 dst 列的左侧或右侧。固定列恒在最前（不参与排序），
// 隐藏列也一并写进 order（重新勾选时还能回到原位）。
function reorderColumn(src, dst, placeAfter){
  const movable = visibleColumns().map(c => c.key).filter(k => {
    const c = COLUMNS.find(x => x.key === k);
    return c && !c.pinned;
  });
  const si = movable.indexOf(src), di = movable.indexOf(dst);
  if(si < 0 || di < 0) return;
  if(typeof placeAfter === 'boolean'){
    const item = movable.splice(si, 1)[0];
    const targetIdx = movable.indexOf(dst);
    movable.splice(placeAfter ? targetIdx + 1 : targetIdx, 0, item);
  } else {
    movable.splice(di, 0, movable.splice(si, 1)[0]);
  }
  const pinnedKeys = COLUMNS.filter(c => c.pinned && colState.visible.has(c.key)).map(c => c.key);
  const hiddenKeys = COLUMNS.filter(c => !colState.visible.has(c.key)).map(c => c.key);
  colState.order = pinnedKeys.concat(movable).concat(hiddenKeys);
  refreshColumns();
}
// pickFlexColumn 选出"吸收宽度变化"的弹性列。
// 优先 URL（内容最需要空间），其次路径/地址等长文本列。
function pickFlexColumn(cols){
  const pref = ['url', 'path', 'host', 'serverIP', 'addr'];
  for(const k of pref){
    const c = cols.find(x => x.key === k);
    if(c) return c.key;
  }
  return cols.length ? cols[cols.length-1].key : null;
}

// 表头交互：左键点排序 / 拖拽列宽（右键仍由 colmenu 处理）
function bindHeadEvents(){
  const head = $('#colHead');
  head.querySelectorAll('th[data-key]').forEach(th => {
    th.addEventListener('click', (e) => {
      // 点在拖拽柄上不触发排序
      if(e.target.classList.contains('col-resizer')) return;
      const col = COLUMNS.find(c => c.key === th.dataset.key);
      if(!col || !col.sort) return;
      applySort(col.key);
    });
  });
  // 列宽拖拽
  head.querySelectorAll('.col-resizer').forEach(handle => {
    handle.addEventListener('mousedown', (e) => startColResize(e, handle.dataset.resize));
  });
}

// 切换排序：同一列 → 反转方向；不同列 → 默认降序（id 除外，数字列默认降序）
function applySort(key){
  if(sortState.key === key){
    sortState.dir = sortState.dir === 'asc' ? 'desc' : 'asc';
  } else {
    sortState.key = key;
    sortState.dir = 'desc';
  }
  saveColPrefs();
  renderHead();
  renderList();
}

// 排序比较器：按当前 sortState 对 flows 排序（返回新数组，不改原数组顺序）
// activeFlows 返回「当前 tab 对应的数据集」：
// 调试 tab → 实时会话（state.flows，随 SSE 增长）
// 批次 tab → 该批次保存下来的**完整会话数据**（与抓包时无异）
// 列表渲染、排序、筛选、详情取值一律走这里，因此历史记录与主页面行为完全一致。
function isBatchTab(){
  return String(state.listTab || 'live').indexOf('batch:') === 0;
}
function activeBatch(){
  if(!isBatchTab()) return null;
  const id = String(state.listTab).slice(6);
  if(isFileTabId(id)) return fileTabById(id);
  // 「我的收藏」做成**虚拟批次** ——
  // isBatchTab 只看 listTab 前缀、activeBatch 按 id 查、activeFlows 拿它当数据源，
  // 于是列表渲染 / 排序 / 筛选 / 详情 / 右键菜单 / 多选 / 导出 **整套白拿**，
  // 用户要的「可操作项与调试列表一致」自动满足，不用另写一套列表。
  if(isFavTabId(id)){
    const fo = favFolderByTabId(id);
    return fo ? { id, name: fo.name, flows: favFlows(fo.id) } : null;
  }
  return (histState.batches || []).find(x => x.id === id) || null;
}
function activeFlows(){
  if(isBatchTab()){
    const b = activeBatch();
    return (b && Array.isArray(b.flows)) ? b.flows : [];
  }
  return state.flows || [];
}

function sortedFlows(){
  const src = activeFlows();
  const col = COLUMNS.find(c => c.key === sortState.key);
  if(!col || !col.sort) return src;
  const dir = sortState.dir === 'asc' ? 1 : -1;
  const n = src.length;
  // 默认按 id 排序时，实时流几乎总是严格单调递增；O(n) 单遍快检可跳过大数组 O(n log n) 排序。
  if(sortState.key === 'id' && n > 1){
    let monoAsc = true;
    let prev = numId(src[0] && src[0].id);
    for(let i = 1; i < n; i++){
      const cur = numId(src[i] && src[i].id);
      if(cur < prev){ monoAsc = false; break; }
      prev = cur;
    }
    if(monoAsc){
      if(dir === 1) return src.slice();
      const rev = new Array(n);
      for(let i = 0; i < n; i++) rev[i] = src[n - 1 - i];
      return rev;
    }
  }
  const key = col.sort;
  // 复制后排序，避免影响 SSE 到达顺序（state.flows 仍按时间追加）
  return src.slice().sort((a,b) => {
    const va = key(a), vb = key(b);
    if(typeof va === 'number' && typeof vb === 'number') return (va - vb) * dir;
    return String(va).localeCompare(String(vb)) * dir;
  });
}

// 契约（保证两种布局/弹性列状态下都稳定）：
// 1) 起点唯一：只能从 th 内的 .col-resizer（6px 拖拽柄）按下发起；
// 2) 按下时对各列"当前实际渲染宽度"拍快照——弹性列可能正处于被铺满的宽度，
// 既不等于默认值也不等于用户值，绝不能用 120/默认值猜测；
// 3) 拖动中仅被拖列宽度变化，其余列冻结为快照宽度，表格总宽 = Σ列宽，
// 因此被拖列右侧的列整体实时平移，td 由 table-layout:fixed 跟随 th，无需重绘；
// 4) 松手才把最终宽度写入 colState.widths 并 renderHead 正式重算：
// 弹性列仍自由 → 吸收差额铺满；被拖的是弹性列本身 → 从此固定（留白/横滚）。
function startColResize(e, key){
  e.preventDefault();
  e.stopPropagation();
  const colDef = COLUMNS.find(c=>c.key===key);
  if(colDef && colDef.pinned) return;   // 固定列（结果点列）不可调宽
  const head = $('#colHead');
  const dragTh = e.target.closest('th');
  const startX = e.clientX;
  const startW = dragTh.offsetWidth;
  const snapshot = {};
  head.querySelectorAll('th[data-key]').forEach(th => { snapshot[th.dataset.key] = th.offsetWidth; });
  document.body.classList.add('col-resizing');

  const applyLive = (dragW) => {
    let total = 0;
    head.querySelectorAll('th[data-key]').forEach(th => {
      const w = (th.dataset.key === key) ? dragW : snapshot[th.dataset.key];
      th.style.width = w + 'px';
      th.style.minWidth = w + 'px';
      th.style.maxWidth = w + 'px';
      total += w;
    });
    applyFlowFillerWidth(total);   // 拖动中剩余宽度实时重算，行底色不会中途断开
  };

  const minW = colMinWidth(colDef);
  const cap = Math.min(4000, Math.max(900, startW > 900 ? startW * 2 : 900));
  const onMove = (ev) => {
    let w = startW + (ev.clientX - startX);
    if(w < minW) w = minW;   // 最小列宽 = 列名宽（列名永远看得见）
    if(w > cap) w = cap;     // 动态上限，避免超宽列一拖就缩回
    applyLive(Math.round(w));
  };
  const onUp = () => {
    document.body.classList.remove('col-resizing');
    document.removeEventListener('mousemove', onMove);
    document.removeEventListener('mouseup', onUp);
    // 以 DOM 上最终生效的宽度（经过 列名最小宽/900 钳制）为准写入用户固定值
    const finalTh = head.querySelector(`th[data-key="${CSS.escape(key)}"]`);
    colState.widths[key] = finalTh ? finalTh.offsetWidth : startW;
    saveColPrefs();
    renderHead();  // 正式重算：弹性列自由则铺满，被拖列为弹性列则保持用户宽度
  };
  document.addEventListener('mousemove', onMove);
  document.addEventListener('mouseup', onUp);
}

// cols 可传入复用：整屏渲染时避免每行都重算一次 visibleColumns（每行一次 filter）。
// 行级 class 的**唯一来源**：整行重绘与增量刷新必须算得一模一样 ——
// 否则「完成时刷新」会把选中 / 高亮 / 已阅的样式抹掉（与「详情与列表不同步」同族的病）。
function flowRowClass(f){
  const inSel = state.selectedIds.has(f.id);
  const isCur = f.id === state.selectedId;
  const cls = [];
  if(isCur) cls.push('sel');
  else if(inSel) cls.push('multi');
  // 高亮：值是内核校验过的固定枚举，直接拼进 class 名，与 CSS 的 tr.hl-* 对应
  if(f.highlight) cls.push('hl-' + f.highlight);
  // 已阅：整行变暗，表示「这条我看过了」；与高亮并存（高亮管色彩，已阅管看过没有）。
  if(f.read) cls.push('row-read');
  return cls.join(' ');
}

function flowRowHTML(f, cols){
  // ⚠ 行级 class **只由 flowRowClass 算**（它是唯一来源，见它上面的注释）。
  // 这里原来又把「高亮 / 已阅」往 cls 上 push 了一遍 —— 而 flowRowClass 返回的是**字符串**，
  // 于是只要会话带 highlight 或 read，这一行就抛 `cls.push is not a function`，
  // 整屏虚拟渲染当场中断（列表空白、ResizeObserver 还会反复重抛）。 修：删掉这段重复逻辑。
  const cls = flowRowClass(f);
  const c = cls ? ` class="${cls}"` : '';
  const cl = cols || visibleColumns();
  const tds = cl.map(c2=>{
    const v = c2.val ? c2.val(f) : '';
    const title = c2.title ? ` title="${esc(c2.title(f))}"` : '';
    return `<td class="${c2.cls||''}"${title}>${v}</td>`;
  }).join('');
  return `<tr data-id="${f.id}"${c}>${tds}<td class="qlist-filler" aria-hidden="true"></td></tr>`;
}

// 只刷新「值真的变了」的单元格。
//
// 为什么不能用 row.outerHTML = flowRowHTML(f) 一把换：
// · 换行 = 销毁 + 重建整行 DOM，图标（`<img src="/api/appicon?...">`）会重新创建、
// 重新解码，行内选中态与滚动锚点也会抖一下；而「请求开始就上屏」之后完成事件成规模出现，
// 观感就是列表在闪（用户原话：「不要让页面闪烁，只刷新需要刷新的」）；
// · 完成时真正变的通常只有几列：状态 / 时长 / 大小 / 服务器IP / 图标 / 结果点。
function refreshFlowRow(row, f, cols){
  // cols 可由调用方传入（同一批更新共用一次 column 计算，原来每行都算一遍）。
  const cl = cols || visibleColumns();
  const tds = row.children;
  for(let i=0;i<cl.length && i<tds.length;i++){
    const c = cl[i], td = tds[i];
    if(c.key === 'app'){
      syncAppCellInPlace(td, f);
      continue;
    }
    const v = c.val ? String(c.val(f)) : '';
    // 优先比缓存值 td._v，避免为比较去读 td.innerHTML（读它会做一次序列化）。
    if(td._v === v) continue;
    if(td._v === undefined && td.innerHTML === v){ td._v = v; }
    else { td.innerHTML = v; td._v = v; }
    if(c.title){
      const t = String(c.title(f));
      if(td.title !== t) td.title = t;
    }
  }
  const cls = flowRowClass(f);
  if(row.className !== cls) row.className = cls;
  // 上面是**整体覆盖** className ⇒ 会把悬停高亮抹掉（每来一次更新闪一下）。
  // row-hover 是持久 class、不靠 :hover ⇒ 这里必须补回去。
  // 行位置在「原地更新」时不变 ⇒ 直接按 _hoverRowId 判，不必 elementFromPoint。
  if(_hoverRowId && String(f.id) === String(_hoverRowId)) row.classList.add('row-hover');
}

// ---------- 列自定义右键菜单 ----------
// 菜单结构：顶级可勾选项 + 分组子菜单（地址/时间/大小）+ 置灰项（请求/响应头部）+ 重置全部。
const COL_GROUPS = {
  addr:   { get label(){ return QI18N.t('fcu.grp_addr'); },   items:['serverIP','serverPort','clientIP','clientPort'] },
  time:   { get label(){ return QI18N.t('fcu.grp_time'); },   items:['reqStart','reqEnd','respStart','respEnd'] },
  size:   { get label(){ return QI18N.t('fc.size'); },   items:['size','reqBodySize','respBodySize'] },
  header: { get label(){ return QI18N.t('fcu.grp_headers'); }, items:['hdrContentType','hdrHost','hdrCookie','hdrServer'] },
};

let menuOpen = false;
let colSubGroup = '';          // 当前展开的列分组（#colSub）；供「再点同一项收起」判断
let colMenuCtxKey = '';        // 右键触发点所在的列 key，供「重置本列宽度」使用

function openColMenu(x, y, ctxKey){
  const menu = $('#colMenu');
  if(typeof ctxKey === 'string') colMenuCtxKey = ctxKey;
  menuOpen = true;
  menu.innerHTML = buildMenuHTML(colMenuCtxKey);
  menu.classList.add('show');
  // 边界修正，避免超出视口
  // ：定位统一走 ctxPlace（真实尺寸 + 下方放不下向上翻）
  ctxPlace(menu, x, y, 8);
  bindMenuEvents();
}

function buildMenuHTML(ctxKey){
  const k = typeof ctxKey === 'string' ? ctxKey : colMenuCtxKey;
  const ctxCol = k ? COLUMNS.find(c => c.key === k) : null;
  const menuPos = (c) => { const i = COL_MENU_ORDER.indexOf(c.key); return i >= 0 ? i : 1000 + COLUMNS.findIndex(x => x.key === c.key); };
  const top = COLUMNS.filter(c=>!c.group && !c.disabled && !c.pinned).slice().sort((a,b)=> menuPos(a) - menuPos(b));
  const items = [];
  top.forEach(c => items.push({ label:c.label, tick: colState.visible.has(c.key) ? '✓' : '',
                                attr:{'data-toggle':c.key}, always:true }));
  items.push({sep:true});
  Object.entries(COL_GROUPS).forEach(([g,def]) => {
    const allOn = def.items.every(k2 => colState.visible.has(k2));
    items.push({ label:def.label, tick: allOn ? '✓' : '', sub:true, attr:{'data-group':g}, always:true });
  });
  items.push({sep:true});
  // 平台/产品限制：保留置灰 + title（用户定板：永久不支持保留可发现性）
  COLUMNS.filter(c=>c.disabled).forEach(c => items.push({
    label:c.label, noTick:true, sub:true, always:true, disabled:true, why:(c.note || QI18N.t('fcu.unsupported')) }));
  items.push({sep:true});
  items.push({ label: QI18N.t('fcu.reset_one'), noTick:true, attr:{'data-reset-one': k || ''}, always:true,
               disabled: !ctxCol || !!ctxCol.pinned,
               why: (ctxCol && ctxCol.pinned) ? QI18N.t('fcu.pinned_no_resize') : QI18N.t('fcu.ctx_col_hint') });
  items.push({ label: QI18N.t('fcu.reset_all'), noTick:true, cls:'reset', attr:{'data-reset':'1'}, always:true });
  return menuRender(items, {}, { cls:'item', rawLabel:true }).html;
}

// 打开分组子菜单
function openGroupSub(groupKey, anchorEl){
  const sub = $('#colSub');
  const def = COL_GROUPS[groupKey];
  sub.innerHTML = def.items.map(k=>{
    const col = COLUMNS.find(c=>c.key===k);
    return `<div class="item" data-toggle="${k}"><span class="tick">${colState.visible.has(k)?'✓':''}</span>${esc(col.label)}</div>`;
  }).join('');
  const r = anchorEl.getBoundingClientRect();
  sub.classList.add('show');
  colSubGroup = groupKey;
  // ：贴父项右缘展开（右侧放不下翻到父项左边）
  ctxSubPlace(sub, anchorEl, -2);
  sub.querySelectorAll('[data-toggle]').forEach(el=>{
    el.onclick = (e)=>{ e.stopPropagation(); toggleCol(el.dataset.toggle); openGroupSub(groupKey, anchorEl); };
  });
}

function toggleCol(key){
  const col = COLUMNS.find(c=>c.key===key);
  if(!col || col.disabled || col.pinned) return;
  if(colState.visible.has(key)){
    // 至少保留一列（固定列 result 不计入可关列）
    const movable = COLUMNS.filter(c=>colState.visible.has(c.key) && !c.pinned).length;
    if(movable <= 1){ toast(QI18N.t('fcu.keep_one')); return; }
    colState.visible.delete(key);
  } else {
    colState.visible.add(key);
  }
  refreshColumns();
}

function resetCols(){
  colState.visible = new Set(COLUMNS.filter(c=>c.def).map(c=>c.key));
  colState.order = [];                  // R4-a/B1：列序一并恢复默认
  colState.widths = {};                 // 同时恢复默认列宽
  sortState.key = 'id'; sortState.dir = 'desc'; // 恢复默认排序
  refreshColumns();
  toast(QI18N.t('fcu.reset_done'));
}

// 列变化后：重绘表头 + 全量重绘列表 + 持久化
function refreshColumns(){
  renderHead();
  renderList();
  saveColPrefs();
}

function bindMenuEvents(){
  const menu = $('#colMenu');
  // ：永久不支持的列（如应用ID）保留置灰；点击给出原因，不再静默。
  menu.querySelectorAll('.item.disabled').forEach(el => {
    el.onclick = (e) => { e.stopPropagation(); if(el.dataset.why) toast(el.dataset.why); };
  });
  menu.querySelectorAll('[data-toggle]').forEach(el=>{
    el.onclick = (e)=>{ e.stopPropagation(); toggleCol(el.dataset.toggle); openColMenu(parseInt(menu.style.left), parseInt(menu.style.top)); };
  });
  menu.querySelectorAll('[data-group]').forEach(el=>{
    // ：点击父项 = 保持展开（展开/收起统一交给 SUBHOVER；原先这里会 toggle，
    // 而悬停已经把子菜单打开了 ⇒ 用户看到「点一下就没了」）
    el.onclick = (e)=>{
      e.stopPropagation();
      if(window.SUBHOVER && SUBHOVER.press) SUBHOVER.press(el);
    };
  });
  menu.querySelectorAll('[data-reset-one]').forEach(el=>{
    el.onclick = (e)=>{
      e.stopPropagation();
      if(el.classList.contains('disabled')){ if(el.dataset.why) toast(el.dataset.why); return; }
      const k = el.getAttribute('data-reset-one');
      if(k){ delete colState.widths[k]; refreshColumns(); toast(QI18N.t('fcu.reset_one_done')); }
      closeColMenu();
    };
  });
  menu.querySelectorAll('[data-reset]').forEach(el=>{
    el.onclick = (e)=>{ e.stopPropagation(); resetCols(); closeColMenu(); };
  });
}

function closeColMenu(){
  menuOpen = false;
  $('#colMenu').classList.remove('show');
  $('#colSub').classList.remove('show');
  colSubGroup = '';
}

// 列偏好持久化
//
// （B2-3 / D17）：**真源从 localStorage 挪到内核配置文件**
// （<配置目录>\listui.json，见 internal/uisrv/listui.go），localStorage 降级为「首屏缓存」
// —— 它同步可读，能让重开窗口时列宽不闪一下默认值，仅此而已。
// 优先级就一句话：**启动时以内核为准，运行期每次改动同时写两边**。
//
// 保存内容：可见列 / 列宽 / 列序 / 排序状态。
// ⚠ order 是 B1-4 才加的字段，它**包含隐藏列**、不能由 visible 推出来 ——
// 缓存与后端必须搬同一份 doc，漏掉它用户的列序会静默退回默认顺序。
const COL_STORE_KEY = 'qing.columns';
function colPrefsDoc(){
  return {
    visible: [...colState.visible],
    widths: colState.widths,
    order: colState.order,
    sort: { key: sortState.key, dir: sortState.dir },
  };
}
function saveColPrefs(){
  const doc = colPrefsDoc();
  try{ localStorage.setItem(COL_STORE_KEY, JSON.stringify(doc)); }catch(e){}
  listuiPush({ columns: doc });
}
// 把一份列配置贴到当前 colState / sortState 上。
// 「缓存读回」与「后端读回」共用这一段 —— 两条路径各写一遍的话迟早会漂开
// （B1-4 的 order 就是这么差点漏在一条路径上的）。
function applyColPrefsObj(obj){
  if(!obj || typeof obj !== 'object') return;
  if(Array.isArray(obj.visible) && obj.visible.length){
    colState.visible = new Set(obj.visible.filter(k=>COLUMNS.some(c=>c.key===k && !c.disabled)));
  }
  if(obj.widths && typeof obj.widths === 'object'){
    Object.keys(obj.widths).forEach(k=>{
      if(COLUMNS.some(c=>c.key===k) && typeof obj.widths[k]==='number') colState.widths[k] = obj.widths[k];
    });
  }
  const st = obj.sort || {};
  if(st.key && COLUMNS.some(c=>c.key===st.key)) sortState.key = st.key;
  // 顺手修一处既有小 bug：原来 sortState.dir 写在 `if(Array.isArray(obj.order))` 里面，
  // 于是「有排序、没有列序」的旧配置会丢掉升降序。
  if(st.dir === 'asc' || st.dir === 'desc') sortState.dir = st.dir;
  // R4-a/B1：列序（只保留现在还有的列，旧配置没有这个字段也不影响）
  if(Array.isArray(obj.order)) colState.order = obj.order.filter(k => COLUMNS.some(c => c.key === k));
  // g 版迁移：最左结果点列恒定可见（旧版本本地配置中没有该列）
  colState.visible.add('result');
}
function loadColPrefs(){
  try{
    const raw = localStorage.getItem(COL_STORE_KEY);
    if(raw) applyColPrefsObj(JSON.parse(raw));
  }catch(e){}
  colState.visible.add('result');   // g 版迁移（与原来一致：解析失败也要保住这一列）
}

// ---------- 列表视图配置落后端（B2-2 保存筛选 / B2-3 列配置）----------
// 真源 = 内核的 listui.json；localStorage 只当首屏缓存，理由与优先级见上面那段注释。
// 读回之前**一律不回写**（state.listuiLoaded）—— 否则启动瞬间的一次 render / refresh
// 就会用出厂值把用户存在内核里的配置覆盖掉（与断点列表的 state.gwLoaded 是同一道闸门）。
const LISTUI_API = '/api/listui';
let _listuiTimer = 0;
let _listuiPending = null;
function listuiPush(patch){
  if(!state.listuiLoaded || !patch) return;
  _listuiPending = Object.assign(_listuiPending || {}, patch);
  clearTimeout(_listuiTimer);
  _listuiTimer = setTimeout(async () => {
    const body = _listuiPending;
    _listuiPending = null;
    if(!body) return;
    try{
      const r = await fetch(CORE + LISTUI_API, {
        method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
      });
      if(!r.ok) console.warn('[listui] save failed', r.status, await r.text());
    }catch(e){ console.warn('[listui] save failed', e); }
  }, 400);
}
async function listuiLoad(){
  let doc = null;
  try{
    const r = await fetch(CORE + LISTUI_API);
    if(r.ok) doc = await r.json();
    else console.warn('[listui] load failed', r.status);
  }catch(e){ console.warn('[listui] load failed', e); }
  if(!doc) return;                      // 读不到 → 保持「不回写」，缓存与出厂默认继续生效
  state.listuiLoaded = true;
  if(Array.isArray(doc.filters)){
    // 需求：老数据没有 id ⇒ 加载时补发（id 只用于本次会话内的高亮，不持久化）
    state.savedFilters = doc.filters.map(f => (f && f.id) ? f : Object.assign({}, f, { id: savedFilterNewId() }));
    // ：activeSavedFilterId 已废弃（chip 高亮改为实时推导）
    renderKindBar();
  }
  if(doc.columns){
    // （启动无跳变）：**本地已有列偏好时不再用内核覆盖**。
    // 本地那份已在首屏（loadColPrefs，mask 之前）用于渲染；此处再覆盖 + 重绘
    // ⇒ 用户会在遮罩淡出后看到列宽/列序「跳一下」。内核仅在**本机没存过**时生效。
    // 注意：本函数只在启动时调用一次（21244），故不影响其它路径。
    let localCols = null;
    try{ localCols = localStorage.getItem(COL_STORE_KEY); }catch(e){ localCols = null; }
    if(localCols){
      // 本地为准：仅保留内核那份作为存档（回写闸门 state.listuiLoaded 已在上面置位）
    }else{
      applyColPrefsObj(doc.columns);
      try{ localStorage.setItem(COL_STORE_KEY, JSON.stringify(doc.columns)); }catch(e){}
      renderHead(); renderList();        // 重绘；不回写（刚读回来的东西没必要再写一遍）
    }
  } else {
    // 一次性迁移：老版本的列配置只存在 localStorage 里（D17 的老形态）。
    // 不顶上去的话，用户升级后会看到「列设置被打回默认」—— 与历史上
    // 「改名后配置目录没搬、设置全被打回出厂值」是同一类事故。
    try{
      const raw = localStorage.getItem(COL_STORE_KEY);
      if(raw) listuiPush({ columns: JSON.parse(raw) });
    }catch(e){}
  }
  if(typeof qbApplyFromServer === 'function'){
    try{ qbApplyFromServer(doc.quickbar || null); }catch(e){}
  }
  if(window.QSC && typeof QSC.applyFromServer === 'function'){
    try{ QSC.applyFromServer(doc.shortcuts || null); }catch(e){}
  }
}

// ============================================================
// 已阅
//
// 语义：与手动「标记已阅」共用 /api/flows/read；区别只是不弹 toast。
// 三条历史缺陷必须自己兜住：
// ① 内核 publish 的「完成帧」是**新对象**，不接力 Read/Remark 就会把
// 「进行中时标的已阅」抹掉（proxy.go:publish 已修；前端再兜一层 SSE 覆盖）。
// ② 历史批次 / 收藏是纯前端对象，内核里没有这些 id ⇒ 本地标记 + 落 IndexedDB。
// ③ 独立详情窗口标记后，主窗口必须能知道 ⇒ localStorage 信号（同已有 storage 模式）。
//
// 性能：本地先变（同一帧内只重绘那一行），写库走 200ms 合并窗口。
// 旧实现是「POST 成功 → renderList」⇒ 整表重建 + 每个副本线性查找，连点多行会排队、闪、慢。
// ============================================================
var READ_SEEN = new Set();       // 本次运行已标记已阅的 id（抗 SSE 覆盖 / 跨批次 / 去重写库）
var READ_SEEN_MAX = 60000;
function readSeenAdd(key){
  if(!key) return;
  if(READ_SEEN.has(key)) return;
  if(READ_SEEN.size >= READ_SEEN_MAX){
    var oldest = READ_SEEN.values().next().value;
    if(oldest !== undefined) READ_SEEN.delete(oldest);
  }
  READ_SEEN.add(key);
}
var READ_PENDING = new Set();    // 待写内核的 id（合并窗口内累积）
var _readTimer = 0;
var READ_BEACON_KEY = 'qing.read.beacon';

// 把「已阅」同步到前端所有同 id 的副本（state / 虚拟窗口 / 历史批次 / 详情缓存）
function setReadLocal(id, val, source){
  var bid = source == null ? currentBatchId() : source;
  var k = String(id || ''); if(!k) return;
  var v = !!val;
  var hit = function(arr){
    if(!Array.isArray(arr)) return;
    for(var i=0;i<arr.length;i++){
      var o = arr[i];
      if(o && String(o.id) === k){ o.read = v; return; }
    }
  };
  try{ if(!bid || isFavTabId(bid)) hit(state.flows); }catch(e){}
  try{ if(currentBatchId() === bid){ hit(activeFlows()); hit(_virt.rows); } }catch(e){}
  // 收藏条目里的会话是快照对象（与 state.flows 里的是两个副本），必须一起改，
  // 否则收藏页签里点开一条、回到列表行还是「未读」。
  try{
    if(bid && isFavTabId(bid)){
      var _fo = favFolderByTabId(bid);
      if(_fo) (_fo.items || []).forEach(function(it){ if(it && it.flow && String(it.flow.id) === k) it.flow.read = v; });
    }
  }catch(e){}
  try{ if(bid && !isFavTabId(bid)){ var b = (histState.batches || []).find(function(x){ return x.id === bid; }); if(b) hit(b.flows); } }catch(e){}
  try{ if(currentBatchId() === bid && state._detailCache && String(state._detailCache.id) === k) state._detailCache.read = v; }catch(e){}
}

// 只重绘这一行（不整表 renderList）：已阅的唯一可见变化就是行级 class
function refreshReadRow(id){
  var k = String(id || ''); if(!k) return;
  var row = document.querySelector('#flowBody tr[data-id="' + CSS.escape(k) + '"]');
  if(!row) return;
  var f = null;
  try{ f = _virt.rows.find(function(x){ return x && String(x.id) === k; }); }catch(e){}
  if(f && typeof syncRowClass === 'function') syncRowClass(row, f);
  else if(f && f.read) row.classList.add('row-read');
}

// 写库：200ms 合并窗口 —— 连点 20 条也只发 1 个请求（接口本来就收 ids 数组）
function scheduleReadWrite(id){
  var k = String(id || ''); if(!k) return;
  READ_PENDING.add(k);
  if(_readTimer) return;
  _readTimer = setTimeout(function(){ _readTimer = 0; flushReadWrites(false); }, 200);
}
async function flushReadWrites(isRetry){
  var ids = [];
  READ_PENDING.forEach(function(x){ ids.push(x); });
  READ_PENDING.clear();
  if(!ids.length) return;
  try{
    var r = await fetch(CORE + '/api/flows/read', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ids: ids, value: true }),
    });
    if(!r.ok) throw new Error('HTTP ' + r.status);
  }catch(e){
    if(!isRetry){
      // 失败保留本地已阅（用户意图优先），后台重试一次
      ids.forEach(function(x){ READ_PENDING.add(x); });
      if(!_readTimer){
        _readTimer = setTimeout(function(){ _readTimer = 0; flushReadWrites(true); }, 800);
      }
      return;
    }
    console.warn('[read] persist failed (applied locally)', e);
  }
}

// 历史批次 / 收藏：内核里没有这些 id ⇒ 只落本地（saveHistory 自带去抖）
function persistBatchRead(f){
  try{
    const bid = currentBatchId();
    if(f && bid && isFileTabId(bid)){
      fetch(CORE + '/api/import/tab/' + encodeURIComponent(bid) + '/flow/' + encodeURIComponent(f.id) + '/meta', {
        method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({ read: true }),
      }).catch(()=>{});
    } else if(f && bid && !isFavTabId(bid)){
      histPost('/batch/' + encodeURIComponent(bid) + '/flow/' + encodeURIComponent(f.id) + '/meta', { read: true }).catch(()=>{});
    } else if(f && bid && isFavTabId(bid)){
      saveWorkTree();   // 收藏没有内核存档，已阅态只能落在工作台的 localStorage 里
    }
    // ：历史真源已是 Go 权威库，已阅状态走 /meta 落盘；
    // 这里不再写 IndexedDB（否则会在下次启动被当成旧版数据重新导入）。
  }catch(e){}
}

// 「打开详情即已阅」的唯一入口：主窗口详情 / 独立详情窗口 / 双击 / ↑↓ / 右键查看
function markViewedReadIfAuto(f){
  if(!f || !f.id) return;
  var k = String(f.id);
  // 本地副本先标上（详情拿到的可能是 /api/flow/<id> 单独 fetch 出的**新对象**，
  // 只改它不改列表副本 ⇒ 行不变暗）。写库 / 发信号只在本次运行第一次命中时做。
  if(!f.read){
    f.read = true;
    setReadLocal(k, true);
  }
  try{ refreshReadRow(k); }catch(e){}
  var bid = flowSource(f), seenKey = flowRefKey(k, bid);
  if(READ_SEEN.has(seenKey)) return;
  readSeenAdd(seenKey);
  var inBatch = false;
  try{ inBatch = (typeof isBatchTab === 'function') && isBatchTab(); }catch(e){}
  if(inBatch) persistBatchRead(f);
  else scheduleReadWrite(k);
  // 跨窗口：让主窗口 / 独立详情窗口把同一行也变暗（storage 事件只有别的窗口收得到）
  try{ localStorage.setItem(READ_BEACON_KEY, JSON.stringify({ id: k, batch: bid, ts: Date.now() })); }catch(e){}
}

// 跨窗口同步：收到信号只做本地标记（不回发信号，避免回声）
try{
  window.addEventListener('storage', function(e){
    if(!e || e.key !== READ_BEACON_KEY || !e.newValue) return;
    try{
      var d = JSON.parse(e.newValue);
      if(!d || !d.id) return;
      var k = String(d.id);
      var bid = typeof d.batch === 'string' ? d.batch : '';
      readSeenAdd(flowRefKey(k, bid));
      setReadLocal(k, true, bid);
      if(currentBatchId() === bid) refreshReadRow(k);
    }catch(err){}
  });
}catch(e){}

function bindColMenu(){
  $('#colHead').addEventListener('contextmenu', (e)=>{
    e.preventDefault();
    const th = e.target && e.target.closest ? e.target.closest('th[data-key]') : null;
    openColMenu(e.clientX, e.clientY, th ? (th.dataset.key || '') : '');
  });
  // 点击其他区域关闭
  document.addEventListener('click', (e)=>{
    if(menuOpen && !e.target.closest('#colMenu') && !e.target.closest('#colSub')) closeColMenu();
  });
  // 菜单内hover离开分组时隐藏子菜单（避免残留）
  // ：删掉「菜单内 mouseleave 立即隐藏 #colSub」——#colSub 是 #colMenu 的兄弟节点，
  // 指针移进子菜单时浏览器必然给父菜单发 mouseleave（mouseleave 判 DOM 位置、不看视觉），
  // 于是列头菜单的二级项一移过去就消失、永远选不中。收起改由 SUBHOVER 的 300ms 宽限 + 安全三角统一处理。
}

// ---------- 布局切换（水平 / 垂直）----------
const LAYOUT_KEY = 'qing.layout';
const DETSPLIT_KEY = 'qing.detsplit';

// 应用布局：j版起 data-layout 只影响会话详情浮窗（停靠位置 + 内部 请求/响应 方向）；
// 工具轨 / 历史面板 / 会话列表在两种布局下完全一致，不再变向。
function applyLayout(layout, persist){
  state.layout = (layout === 'vertical') ? 'vertical' : 'horizontal';
  const main = $('#mainArea');
  main.dataset.layout = state.layout;
  // 同步设置弹窗里的单选
  document.querySelectorAll('input[name="layoutMode"]').forEach(r=>{
    r.checked = (r.value === state.layout);
  });
  // 请求↔响应 分隔条恢复比例
  applyDetSplit(state.detSplit);
  // 详情浮窗按新布局重新停靠（水平=右侧 / 垂直=右下）
  syncDetailGeom();
  // 左侧历史面板宽度（两种布局下方向相同）
  if(typeof applyHistSplit === 'function') applyHistSplit();
  // 布局/尺寸变化后重算列宽（弹性列需按新容器宽重新分配空间）
  if(typeof renderHead === 'function') renderHead();
  if(window.QRest && typeof window.QRest.onLayoutChange === 'function') window.QRest.onLayoutChange(state.layout);
  if(persist){
    try{ localStorage.setItem(LAYOUT_KEY, state.layout); }catch(e){}
    saveLayoutToServer();
  }
}

// 容器尺寸变化时重算列宽：窗口缩放、拖动分栏条、切换布局都会改变
// .tablewrap 的可用宽度，若不重算，弹性列会残留旧的宽度导致空白或溢出。
let _colResizeTimer = null;
function scheduleColRelayout(){
  if(_colResizeTimer) clearTimeout(_colResizeTimer);
  _colResizeTimer = setTimeout(()=>{
    _colResizeTimer = null;
    if(state.flows && state.flows.length >= 0 && $('#colHead')){
      renderHead();
    }
  }, 60);
}

function bindGlobalRelayout(){
  // F2：ResizeObserver 的基线 lastW 是**绑定时**取的；若此前已发生过宽度变化
  // （典型：init 里先 renderHead 后分栏），基线就落在「变化后」⇒ 检测不到 ⇒ 弹性列残留旧宽。
  // 这里补一次重算兜底（内部 60ms 防抖，代价可忽略）。
  scheduleColRelayout();
  window.addEventListener('resize', ()=>{
    syncFlowFillerWidth();
    virtRender(false);   // 视口高度变化 → 按需补齐虚拟窗口（已在缓冲内则零 DOM 操作）
    // j版：垂直布局详情停靠在右下，left 为像素值，窗口尺寸变化后需重算
    if(state.detailOpen) syncDetailGeom();
  });
  // ResizeObserver 比 window.resize 更准确：可捕获分栏条拖拽/面板开合导致的面板宽度变化
  const wrap = $('.tablewrap');
  if(wrap){
    // 虚拟滚动：滚动时按 rAF 重算窗口。
    // 窗口仍完整覆盖视口时 virtRender 内部直接返回 —— 滚动过程中的绝大多数帧
    // 不碰任何 DOM，这正是它比「每次滚动都重排 800 行」快得多的原因。
    wrap.addEventListener('scroll', virtOnScroll, { passive: true });
  }
  if(wrap && typeof ResizeObserver !== 'undefined'){
    let lastW = wrap.clientWidth, lastH = wrap.clientHeight;
    const ro = new ResizeObserver(()=>{
      const w = wrap.clientWidth, h = wrap.clientHeight;
      if(w !== lastW){
        lastW = w;
        syncFlowFillerWidth();
        // 历史面板开合/宽视图切换改变列表左缘时，垂直详情的 left 也要跟上
        if(state.detailOpen && state.layout === 'vertical') syncDetailGeom();
      }
      if(h !== lastH){
        const grewFromHidden = (lastH === 0 && h > 0);
        lastH = h;
        if(h > 0){
          virtRender(false);
          if(grewFromHidden) requestAnimationFrame(() => virtRender(false));
        }
      }   // 高度变化 → 仅在超出缓冲时补行，不无谓重绘
    });
    ro.observe(wrap);
  }
}

// ---------- 请求↔响应 面板分隔条拖拽 ----------
function applyDetSplit(ratio){
  const r = Math.max(0.15, Math.min(0.85, ratio)); // 两侧都留出可用空间
  state.detSplit = r;
  const pct = (r * 100).toFixed(2) + '%';
  if(state.layout === 'vertical'){
    // 垂直布局：请求在左、响应在右 → 用宽度
    $('#reqPane').style.flex = `0 0 ${pct}`;
    $('#respPane').style.flex = '1';
  } else {
    // 水平布局：请求在上、响应在下 → 用高度
    $('#reqPane').style.flex = `0 0 ${pct}`;
    $('#respPane').style.flex = '1';
  }
  const sp = $('#detSplitter');
  if(sp){ sp.setAttribute('aria-valuenow', String(Math.round(r * 100))); sp.setAttribute('aria-orientation', state.layout === 'vertical' ? 'vertical' : 'horizontal'); }
  return r;
}
function initDetSplitter(){
  const sp = $('#detSplitter');
  if(!sp || sp._qsplitBound) return; sp._qsplitBound = true;
  sp.setAttribute('role','separator'); sp.setAttribute('tabindex','0');
  sp.setAttribute('aria-label', QI18N.t('fcu.req_panel_aria')); sp.setAttribute('aria-controls','reqPane');
  sp.setAttribute('aria-valuemin','15'); sp.setAttribute('aria-valuemax','85');
  // 先恢复比例再应用
  try{
    const saved = parseFloat(localStorage.getItem(DETSPLIT_KEY));
    if(saved >= 0.15 && saved <= 0.85) state.detSplit = saved;
  }catch(e){}
  applyDetSplit(state.detSplit);
  sp.addEventListener('keydown', e => {
    const vertical = state.layout === 'vertical';
    const delta = (e.key === (vertical ? 'ArrowRight' : 'ArrowDown')) ? 0.02 : (e.key === (vertical ? 'ArrowLeft' : 'ArrowUp')) ? -0.02 : 0;
    if(!delta) return; e.preventDefault(); applyDetSplit(state.detSplit + delta);
    try{ localStorage.setItem(DETSPLIT_KEY, String(state.detSplit)); }catch(e){}
    saveLayoutToServer();
  });
  let dragging = false;
  sp.addEventListener('mousedown', (e)=>{
    e.preventDefault();
    dragging = true;
    sp.classList.add('drag');
    document.body.classList.add(state.layout === 'vertical' ? 'col-resizing' : 'row-resizing');
  });
  document.addEventListener('mousemove', (e)=>{
    if(!dragging) return;
    const dp = $('#detailPane');
    const rect = dp.getBoundingClientRect();
    if(state.layout === 'vertical'){
      if(rect.width <= 0) return;
      applyDetSplit((e.clientX - rect.left) / rect.width);
    } else {
      if(rect.height <= 0) return;
      applyDetSplit((e.clientY - rect.top) / rect.height);
    }
  });
  const endDrag = ()=>{
    if(!dragging) return;
    dragging = false;
    sp.classList.remove('drag');
    document.body.classList.remove('row-resizing');
    document.body.classList.remove('col-resizing');
    try{ localStorage.setItem(DETSPLIT_KEY, String(state.detSplit)); }catch(e){}
    saveLayoutToServer();
  };
  document.addEventListener('mouseup', endDrag);
  window.addEventListener('blur', endDrag);
}

// 布局偏好持久化到内核配置文件（certs/config.json），跨设备/重启保持
function saveLayoutToServer(layoutOnly){
  if(!state.coreOnline && !SETTINGS_WIN && !layoutOnly) return;
  try{
    const body = layoutOnly
      ? { layout: state.layout }
      : {
          layout: state.layout,
          detSplit: state.detSplit,
          splitHorizontal: state.splitHorizontal,
          splitVertical: state.splitVertical,
          detailW: Math.round(state.detailW * 10) / 10,
          detailH: Math.round(state.detailH * 10) / 10,
        };
    fetch(CORE + '/api/proxy/config', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify(body)
    }).then(r => {
      if(r && r.ok && typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
    }).catch((e)=>{ if(typeof console !== 'undefined') console.warn('layout save failed', e); });
  }catch(e){}
}

// 从内核配置恢复布局（在拉取配置时调用）
// 本机是否已存过布局（三把钥匙任一）。用于「启动无跳变」：本地已存过就不再用内核覆盖。
function bootHasLocalLayout(){
  // ⚠ 判据必须与 init 里「本地布局恢复」段**完全一致**（含范围校验）：
  // 那边对 layout∈{vertical,horizontal}、detsplit∈[0.15,0.85]、detailgeom.w/h∈[20,80] 才认；
  // 若这里只判「键存在」，本地存了越界/损坏值时就会出现「启动忽略它 + 内核被拦住」
  // ⇒ 用户拿到硬编码默认而不是自己的值。
  try{
    const lv = localStorage.getItem(LAYOUT_KEY);
    if(lv === 'vertical' || lv === 'horizontal') return true;
    const ds = parseFloat(localStorage.getItem(DETSPLIT_KEY));
    if(ds >= 0.15 && ds <= 0.85) return true;
    const dg = JSON.parse(localStorage.getItem(DETAILGEOM_KEY) || 'null');
    if(dg && typeof dg === 'object'
       && ((dg.w >= 20 && dg.w <= 80) || (dg.h >= 20 && dg.h <= 80))) return true;
    return false;
  }catch(e){ return false; }
}
function loadLayoutFromServer(cfg){
  if(!cfg) return;
  if(cfg.layout === 'vertical' || cfg.layout === 'horizontal') state.layout = cfg.layout;
  if(typeof cfg.detSplit === 'number' && cfg.detSplit >= 0.15 && cfg.detSplit <= 0.85) state.detSplit = cfg.detSplit;
  if(typeof cfg.splitHorizontal === 'number' && cfg.splitHorizontal >= 18 && cfg.splitHorizontal <= 82) state.splitHorizontal = cfg.splitHorizontal;
  if(typeof cfg.splitVertical === 'number' && cfg.splitVertical >= 18 && cfg.splitVertical <= 82) state.splitVertical = cfg.splitVertical;
  // j版：详情浮窗尺寸（全局配置跨版本共享）
  if(typeof cfg.detailW === 'number' && cfg.detailW >= 20 && cfg.detailW <= 80) state.detailW = cfg.detailW;
  if(typeof cfg.detailH === 'number' && cfg.detailH >= 20 && cfg.detailH <= 80) state.detailH = cfg.detailH;
  applyLayout(state.layout, false);
}



if (window.QI18N && window.QI18N.onChange) {
  window.QI18N.onChange(function () {
    try { renderHead(); } catch (_) {}
    try { if (typeof renderStats === 'function') renderStats(); } catch (_) {}
  });
}
