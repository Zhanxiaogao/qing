// ---------- 流量同步 ----------
// 初始拉一次历史（限最近 N 条），之后靠 SSE 增量接收，不再轮询。

// 服务端命中集合的适用范围：
// 只对**内核确实下发过**的会话（首屏 /api/flows、载入更早、SSE 收条）应用 state.srvFind.ids。
// 为什么：服务端搜索的 ids 来自内核全量数据；对**不在内核里**的会话（如断言注入的 mock）无从
// 判定，硬套 ids 会把它们全筛掉 ⇒ 这类会话退回本地过滤（见 passFilter / passRules）。
const _kernelIds = new Set();
function markKernelFlows(list){ for(const f of (list || [])){ if(f && f.id != null) _kernelIds.add(f.id); } }
function clearKernelFlows(){ _kernelIds.clear(); }
function isKernelFlow(id){ return _kernelIds.has(id); }
// state.flows 的 O(1) id→序号 增量索引（用逻辑偏移量 _stateFlowBase 吸收头部裁剪，避免迟到帧回退全表线性扫描）
let _stateFlowIdx = null;
let _stateFlowBase = 0;
function _stateFlowIdxReset(){
  _stateFlowBase = 0;
  const m = new Map();
  const arr = state.flows || [];
  for(let i = 0; i < arr.length; i++){
    if(arr[i] && arr[i].id != null) m.set(arr[i].id, i);
  }
  _stateFlowIdx = m;
}
function _stateFlowFindIndex(id){
  const arr = state.flows || [];
  if(!_stateFlowIdx) _stateFlowIdxReset();
  const v = _stateFlowIdx.get(id);
  if(v !== undefined){
    const idx = v - _stateFlowBase;
    if(idx >= 0 && idx < arr.length && arr[idx] && arr[idx].id === id) return idx;
    // 外部直接改动了 state.flows（删除/重排）导致偏移失效，按需重建一次即可自愈。
    _stateFlowIdxReset();
    const v2 = _stateFlowIdx.get(id);
    if(v2 !== undefined){
      const i2 = v2 - _stateFlowBase;
      if(i2 >= 0 && i2 < arr.length && arr[i2] && arr[i2].id === id) return i2;
    }
    return -1;
  }
  if(_stateFlowIdx.size !== arr.length){
    _stateFlowIdxReset();
    const v3 = _stateFlowIdx.get(id);
    if(v3 !== undefined){
      const i3 = v3 - _stateFlowBase;
      if(i3 >= 0 && i3 < arr.length && arr[i3] && arr[i3].id === id) return i3;
    }
  }
  return -1;
}
function trimStateFlows(){
  const cap = stateCap();
  if(state.flows.length <= cap) return;
  const drop = state.flows.length - cap;
  const removed = state.flows.splice(0, drop);
  _stateFlowBase += drop;
  for(let i = 0; i < removed.length; i++){
    if(removed[i] && removed[i].id != null){
      _kernelIds.delete(removed[i].id);
      if(_stateFlowIdx) _stateFlowIdx.delete(removed[i].id);
    }
  }
}
async function loadInitialFlows(){
  try{
    // ：**不再传 limit** ⇒ 一次取回内核已保留的**全部**摘要
    // （上限仍由内核 maxFlows 兜着，默认 50000，属性能护栏、不是分页）。
    // 分页（「载入更早」按钮 + 哨兵自动续拉）已随本需求移除；resetOlder 仍调以复位游标状态。
    const res = await fetch(CORE + '/api/flows');
    if(res.ok){
      state.coreOnline = true;
      const data = await res.json();
      // 防御：内核在无数据时可能返回 null，统一归一化为数组
      state.flows = Array.isArray(data) ? data : [];
      // ：与 SSE 增量路径**同口径**夹紧内存上限 ——
      // 配置若没拉到（MAX_STATE 兜底 3000），首屏一次取全量可能越界 ⇒ 从头（最旧）裁掉。
      if(state.flows.length > stateCap()) state.flows.splice(0, state.flows.length - stateCap());
      _stateFlowIdxReset();
      _kernelIds.clear();
      markKernelFlows(state.flows);   // 内核下发的会话：服务端命中集合对它们生效
      resetOlder();
      // 以 REST 快照校准最大 id 与乱序标记（SSE 可能已先到几条）
      _maxFlowNum = state.flows.reduce((m,f)=>Math.max(m,numId(f.id)),0);
      // 若内核重启导致序号重新从 1 开始，重置清空水位免得误拦新会话
      if(_clearedFlowSeq > 0 && (_maxFlowNum === 0 || _maxFlowNum < _clearedFlowSeq)){
        _clearedFlowSeq = 0;
      }
      _orderDirty = false;
      renderList();
      return true;
    }
  }catch(e){}
  state.coreOnline = false;
  return false;
}

// 建立 SSE 连接，实时增量接收新流量（替代轮询，大幅降低开销）
// 性能：高频流量下不逐条操作 DOM，而是攒到一帧内批量插入，避免频繁重排卡死。
let _pendingFlows = [];
let _flushScheduled = false;
// _maxFlowNum：当前已见会话的最大数字 id。新会话只有比它大才允许增量置顶。
// _orderDirty：收到了「补到的旧会话」（隧道建立事件被内核丢弃、关闭事件
// 才到达，id 小于当前最大），增量置顶会把它按完成顺序插到顶部、打乱 id
// 倒序 —— 此时必须走全量重绘恢复顺序（实测突发 60 并发：58/60 行错位）。
let _maxFlowNum = 0;
let _clearedFlowSeq = 0;
let _orderDirty = false;
// _deferNeedReorder：**跨「延后上屏」保留**的「本批需按有序插入落位」信号。
// 为什么单独一个标志、不复用 `_orderDirty`：`flushPending` 开头就会把 `_orderDirty` 清 false，
// 守卫若再置回 true，该标志就同时表示两件事（本批要重排 / 曾有延后待重放）⇒ 语义混浊、
// 断言探针（`_orderDirty === false` ⟺ 本批已被 flush 消费）随之失真。
let _deferNeedReorder = false;

// 上屏节流。
// 为什么：往表格顶部插行会触发整表重排，实测 800 行时一次 11ms、且与插入条数
// 无关；原来每帧都插 → 抓包时每帧都在重排，这正是「滚动卡顿」的主要来源之一。
// 攒够 maxPending 条则立刻上屏，避免高流量下延迟累积。
//
// （需求4）：把这两个数值改成「抓包性能」档位（调试菜单 → 抓包性能）可调 ——
// 高 = 实时（0ms，每帧即刷，**默认**）/ 中 = 100ms / 低 = 500ms。
// 见 SPEC/ref §10
// 状态点为 green/yellow/**gray** 三色、gray = in progress，且其「进行中」图标是「已收到请求、
// 尚未连上远程服务器」—— 即它的常态就是**实时逐条上屏**，没有「×ms 一批」这种概念；
// 它对高流量的解法是 Turbo 模式（列表干脆不更新），也不是攒批。
// 「中 / 低」是 qing 自研的省 CPU 折中，保留可手动切，但不再做默认。
// 阈值同步缩放：否则「低」档一遇突发流量就被阈值立刻刷屏，档位形同虚设。
const CAPTURE_PERF_KEY = 'qing.capture.perf';
const CAPTURE_PERF_LEVELS = [
  { id:'high', get label(){ return QI18N.t('fr.perf_high'); }, get hint(){ return QI18N.t('fr.perf_high_hint'); }, interval:0,   maxPending:8   },
  { id:'mid',  get label(){ return QI18N.t('fr.perf_mid'); },  get hint(){ return QI18N.t('fr.perf_mid_hint'); },  interval:100, maxPending:40  },
  { id:'low',  get label(){ return QI18N.t('fr.perf_low'); },  get hint(){ return QI18N.t('fr.perf_low_hint'); },  interval:500, maxPending:200 },
];
// 读取必须容错：localStorage 在个别环境会抛（隐私模式 / 配额），退化成默认「高」。
let capturePerf = (function(){
  try{
    const v = localStorage.getItem(CAPTURE_PERF_KEY);
    return CAPTURE_PERF_LEVELS.some(l => l.id === v) ? v : 'high';
  }catch(e){ return 'high'; }
})();
function capturePerfLevel(){
  return CAPTURE_PERF_LEVELS.find(l => l.id === capturePerf) || CAPTURE_PERF_LEVELS[0];
}
// 切换档位（菜单调用）。只改本窗口的节流参数 + 落 localStorage，不碰内核。
function setCapturePerf(id){
  const lv = CAPTURE_PERF_LEVELS.find(l => l.id === id);
  if(!lv) return false;
  capturePerf = id;
  try{ localStorage.setItem(CAPTURE_PERF_KEY, id); }catch(e){}
  if(typeof window.__qingScheduleMacMenuStateSync === 'function') window.__qingScheduleMacMenuStateSync();
  toast(QI18N.t('fr.perf_toast', { label: lv.label, hint: lv.hint }));
  return true;
}
// ---------- 「高」档实时上屏：有序插入 + 极端流量安全阀----------
//
// 背景（用户反馈）：抓包性能=高 时列表仍不是实时 —— 短时间内完成的请求**一次冒出好几条**
// （用户原话：页面不卡，就是突然同步出现好几条请求）。
//
// 实测定位（tools/ui-verify/assert_perf_realtime.js 的修复前基线）：
// · 后端**无辜**：SSE 每条即 Flush，无攒批、无定时器（uisrv.go handleStream）；
// · 元凶在前端 flushPending 的**全量重绘退路**：自定义排序 / _orderDirty 两条都把整批增量
// **丢掉**，改交 scheduleFullRender（120ms 防抖 + 180ms 滚动顺延）整表 innerHTML 重建
// —— 突发下 120ms 防抖被反复重置（基线实测 1.7s 内触发 100 次），行要等整段突发结束
// 才一起出现（实测入列表 med 998ms / p95 1779ms）。
// · 其中 _orderDirty 在突发下**几乎必然触发**：SOCKS5/CONNECT 隧道只在 open/close 两次推送，
// 而 close 的 id 由并发抢锁顺序决定，常小于已见最大 id（旧注释自证：突发 60 并发 58/60 行错位）。
//
// 改法：这些退路不再做全量重绘 —— 会话**按当前排序就地插到正确下标**（_virt.rows 有序插入），
// 然后只重建虚拟窗口（O(窗口跨度)、无防抖、当帧生效）。默认排序下绝大多数新会话 idx=0，
// 仍走原置顶快路径（一个 DOM 都不重排）。历史批次 tab 保持原样（那时列表本来就不该动）。
//
// 安全阀（静默、只写日志）：极端流量（持续上千 req/s）下每帧上屏条数封顶，优先保住界面可用；
// 进出降级写 %APPDATA%\qing\startup.log（TAG=perf，见 uisrv handlePerfLog）。
const PERF_DEGRADE_ENTER_PER_SEC = 500;   // 1s 内入列条数超它 → 进入降级
const PERF_DEGRADE_EXIT_PER_SEC  = 250;   // 连续 2s 低于它 → 退出降级
const PERF_DEGRADE_PER_FRAME     = 40;    // 降级时每帧最多上屏条数（其余顺延到下一帧）
const FLUSH_PER_FRAME_MAX        = 200;   // 常开的单帧上屏上限
let _perfDegraded = false;
let _perfWinStart = performance.now();
let _perfWinCount = 0;
let _perfLowSecs = 0;
let _perfDeferred = 0;
function perfLog(msg, kv){
  try{
    fetch(CORE + '/api/perf-log', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ tag: 'perf', kv: Object.assign({ msg: msg }, kv || {}) }),
      keepalive: true,
    }).catch(function(){});
  }catch(e){}
}
// 按秒结算入列速率，决定进/出降级。滞回（进 500、出 250 且连续 2s）避免临界抖动。
function perfTick(){
  const now = performance.now();
  const span = now - _perfWinStart;
  if(span < 1000) return;
  const rate = Math.round(_perfWinCount * 1000 / span);
  _perfWinStart = now; _perfWinCount = 0;
  if(!_perfDegraded){
    if(rate > PERF_DEGRADE_ENTER_PER_SEC){
      _perfDegraded = true; _perfLowSecs = 0;
      perfLog('degrade-on', { rate: rate, pending: _pendingFlows.length });
    }
    return;
  }
  if(rate < PERF_DEGRADE_EXIT_PER_SEC){
    if(++_perfLowSecs >= 2){
      _perfDegraded = false; _perfLowSecs = 0;
      perfLog('degrade-off', { rate: rate, deferredTotal: _perfDeferred });
      _perfDeferred = 0;
    }
  }else if(_perfLowSecs){ _perfLowSecs = 0; }
}

// 是否「默认排序」（id 倒序）。默认排序下新会话几乎总在最前 ⇒ 可走 O(1) 置顶快路径。
function isDefaultSort(){ return sortState.key === 'id' && sortState.dir === 'desc'; }
// 当前排序键的取值函数（与 sortedFlows 同源：都取 COLUMNS 里的 sort）。null = 无排序。
function sortKeyFn(){
  const col = COLUMNS.find(c => c.key === sortState.key);
  return (col && col.sort) ? col.sort : null;
}
// 在有序的 _virt.rows 里二分找 f 的插入下标。比较器与 sortedFlows **逐字一致**
// （数值走减法、字符串走 localeCompare，再乘方向），否则顺序会与全量重排不一致。
function virtLowerBound(f){
  const key = sortKeyFn();
  const rows = _virt.rows;
  if(!key) return rows.length;
  const dir = sortState.dir === 'asc' ? 1 : -1;
  const vf = key(f);
  let lo = 0, hi = rows.length;
  while(lo < hi){
    const mid = (lo + hi) >> 1;
    const vm = key(rows[mid]);
    const cmp = (typeof vm === 'number' && typeof vf === 'number')
      ? (vm - vf) * dir
      : String(vm).localeCompare(String(vf)) * dir;
    if(cmp <= 0) lo = mid + 1; else hi = mid;
  }
  return lo;
}
// 把 f 按当前排序放进 _virt.rows，返回插入下标（0 = 落在最前）。
// 已在列表里则先摘后插（自定义排序下排序键变了要搬位）。
function virtPlaceOrdered(f){
  const old = _virt.rows.findIndex(x => x.id === f.id);
  if(old >= 0) _virt.rows.splice(old, 1);
  const idx = virtLowerBound(f);
  _virt.rows.splice(idx, 0, f);
  virtIdsSync().add(String(f.id));
  while(_virt.rows.length > rowCap()) virtIdDrop();
  return idx;
}

// 性能优化（突发上屏）：默认 id 倒序下，若整批候选都是「正的唯一数字 id、且严格大于当前首行 id」，
// 它们必然全部落在列表最前，彼此按 id 倒序即可 ⇒ 一次排序 + 一次批量置顶（virtInsertTop），免去逐行
// virtPlaceOrdered 的 O(窗口) DOM 操作。自定义排序 / 旧会话补推 / 乱序 / 同分 / 非数字 id 一律返回 false，
// 仍走原 needReorder 逐行落位路径，保证完成乱序时顺序与终态正确。
function batchPrependSafe(list){
  if(!list.length || !isDefaultSort()) return false;
  const rows = _virt.rows;
  const firstId = rows.length ? numId(rows[0].id) : 0;
  const seen = new Set();
  for(const f of list){
    const n = numId(f.id);
    if(!(n > 0) || n <= firstId || seen.has(n)) return false;
    seen.add(n);
  }
  return true;
}

// ---------- _virt.rows 的 id → 下标索引----------
// 为什么需要：`flushPending` 每条更新都要知道它在 _virt.rows 里的位置。原来用
// `rows.findIndex(x => x.id === id)`——5 万条实测**单次 0.43ms**，一批 15 条更新 ≈ 6.4ms，
// 正好吃掉一帧预算。这是「流量越多越卡」的主要来源（与滚动无关）。
// 做法：缓存 `id → 尾距`（尾距 = rows.length-1-i）：
// · 顶部插入（unshift，每个新会话都走）与尾部淘汰（pop）**不改变尾距** ⇒ 不需要重建；
// · 中间摘行 / 有序落位 / 全量重建 ⇒ `virtIdxInvalidate`（只把缓存置空，下次用时重建）；
// · 命中后再用 id 复核一次，失配就重建 —— 就算漏标某个改动点也不会更新错行。
function virtIdxInvalidate(){ _virt.idxTail = null; }
function virtIdxAdd(id, i, n){
  const m = _virt.idxTail;
  if(m) m.set(String(id), n - 1 - i);   // 顶部插入：老条目的尾距不变，只补新条目
}
function virtIdxOf(id){
  const k = String(id);
  const rows = _virt.rows;
  let m = _virt.idxTail;
  if(!m){
    const n = rows.length, map = new Map();
    for(let i=0;i<n;i++) map.set(String(rows[i].id), n - 1 - i);
    m = _virt.idxTail = map;
  }
  const td = m.get(k);
  if(td === undefined) return -1;
  const i = rows.length - 1 - td;
  if(i < 0 || i >= rows.length || String(rows[i].id) !== k){
    _virt.idxTail = null;                // 尾距假设失效 ⇒ 重建一次（最多多花一次 O(n)）
    return virtIdxOf(id);
  }
  return i;
}

// ：flush 由「rAF + 定时器」双保险驱动。
// 为什么：rAF 只在页面可见且合成器在跑时触发；窗口被遮挡 / WebView2 判定不可见 /
// 渲染被降频时它会停或降到 1Hz —— SSE 里的完成帧会全部积压，恢复可见时一次性放出来，
// 表现成「接口 0.1s 就完了、列表却晚半秒才显示完成态」。
// 正常路径仍是 rAF 先到（≤1 帧），定时器只是保险（rAF 与定时器双保险）。
const FLUSH_FALLBACK_MS = 33;        // rAF 兜底上限：约 2 帧
let _flushRafId = 0, _flushTimerId = 0;
function _flushNow(){
  if(_flushRafId){ cancelAnimationFrame(_flushRafId); _flushRafId = 0; }
  if(_flushTimerId){ clearTimeout(_flushTimerId); _flushTimerId = 0; }
  flushPending();
}
// 上屏延迟埋点：记录每帧到达时刻，flush 末尾只在「慢」时落一行日志。
// 目的：下次再出现「完成态晚半拍」时，startup.log 里 TAG=perf 能直接说是哪一段慢。
const _lagAt = new WeakMap();         // flow 对象 → 该帧到达页面时刻（performance.now）
const UI_LAG_LOG_MS = 150;           // 超过它才记（正常 1 帧内，不写日志）
let _uiLagLoggedAt = 0;
let _lastFlushAt = 0;
let _bgListDirty = false;
function scheduleFlush(){
  if(document.hidden || window.__qingWinHidden){
    // 窗口不可见时新流量已安全进入 state.flows，跳过后台 DOM 刷新与定时器唤醒；切回前台再一次性重绘。
    _bgListDirty = true;
    return;
  }
  if(_flushScheduled) return;
  _flushScheduled = true;
  const lv = capturePerfLevel();
  const wait = _pendingFlows.length >= lv.maxPending
    ? 0
    : Math.max(0, lv.interval - (performance.now() - _lastFlushAt));
  if(wait > 0){ _flushTimerId = setTimeout(_flushNow, wait); return; }
  _flushRafId = requestAnimationFrame(_flushNow);
  _flushTimerId = setTimeout(_flushNow, FLUSH_FALLBACK_MS);
}

(function bindStreamVisResume(){
  const onShow = () => {
    if(document.hidden || window.__qingWinHidden) return;
    if(!_bgListDirty) return;
    _bgListDirty = false;
    const droppedPending = _pendingFlows;
    _pendingFlows = [];
    if(!isBatchTab() && typeof srvRescanCollect === 'function' && state.srvFind && state.srvFind.ids !== null && !state.srvFind.pending && !state.srvFind.err){
      for(let i = 0; i < droppedPending.length; i++){
        const it = droppedPending[i];
        if(it && it.flow && it.flow.id != null){
          srvRescanCollect(it.flow.id, !!(it.update && !it.flow.pending));
        }
      }
    }
    if(!isBatchTab() && typeof renderList === 'function') renderList({ preserveAnchor: true });
    if(typeof updateLiveTabLabel === 'function') updateLiveTabLabel();
  };
  // 兜底：窗口获得焦点且文档可见时复位可能残留的隐藏态，避免个别唤回路径漏发可见通知导致列表永久停刷。
  const onFocus = () => {
    if(!document.hidden && window.__qingWinHidden && typeof window.__qingOnWinVis === 'function'){
      window.__qingOnWinVis(true);
      return;
    }
    onShow();
  };
  document.addEventListener('visibilitychange', onShow);
  window.addEventListener('qing:win-vis', onShow);
  window.addEventListener('focus', onFocus);
})();

function flushPending(){
  _flushScheduled = false;
  _lastFlushAt = performance.now();
  const _flushT0 = _lastFlushAt;
  if(document.hidden || window.__qingWinHidden){
    _bgListDirty = true;
    _pendingFlows = [];
    return;
  }
  const _lagA = _pendingFlows[0] && _pendingFlows[0].flow;
  const _lagB = _pendingFlows[_pendingFlows.length - 1] && _pendingFlows[_pendingFlows.length - 1].flow;
  if(!_pendingFlows.length) return;

  // 在看历史批次：实时数据只进 state.flows（onmessage 已做），不动当前表格
  if(isBatchTab()){
    _pendingFlows = [];
    updateLiveTabLabel();
    return;
  }

  // 安全阀：极端流量下本帧只处理前 N 条，其余顺延（不丢数据）。
  let carry = null;
  const capPerFrame = _perfDegraded ? PERF_DEGRADE_PER_FRAME : FLUSH_PER_FRAME_MAX;
  if(_pendingFlows.length > capPerFrame){
    carry = _pendingFlows.slice(capPerFrame);
    _pendingFlows.length = capPerFrame;
    _perfDeferred += carry.length;
  }

  const body = $('#flowBody');
  const batchCols = visibleColumns();
  const customSort = !isDefaultSort();
  const colKey = customSort ? sortKeyFn() : null;
  const incoming = [];
  let needReorder = customSort || _orderDirty;
  let rebuildAfter = false;
  let removedAny = false;
  _orderDirty = false;

  // 一次 O(可见行数) 构建可见 DOM 行映射，消除循环体内上百次 body.querySelector 扫描。
  const rowMap = new Map();
  if(body && body.children){
    for(let r = 0; r < body.children.length; r++){
      const tr = body.children[r];
      const rid = tr && tr.dataset && tr.dataset.id;
      if(rid) rowMap.set(rid, tr);
    }
  }

  // 第一遍：完成 / 更新推送 —— 原地只刷变了的格子；待剔除与重排项延后统一处理，
  // 彻底避免循环体内反复 virtIdxInvalidate 触发每轮重建数万条索引（O(K*N) 退化）。
  const removedIds = new Set();
  const reorderUpdated = [];
  for(let i=_pendingFlows.length-1;i>=0;i--){
    const item = _pendingFlows[i];
    const f = item.flow;
    if(!item.update) srvRescanCollect(f.id, false);
    else if(!f.pending) srvRescanCollect(f.id, true);
    if(!item.update){ if(passFilter(f)) incoming.push(f); continue; }

    const fid = String(f.id);
    const idx = virtIdxOf(f.id);
    if(!passFilter(f)){
      if(idx >= 0){
        removedIds.add(fid);
        _virt.ids.delete(fid);
        removedAny = true;
      }
      const row = rowMap.get(fid);
      if(row){
        row.remove();
        rowMap.delete(fid);
        if(_virt.on) _virt.end = Math.max(_virt.start, _virt.end - 1);
        else _virt.end = _virt.rows.length;
        removedAny = true;
      }
      continue;
    }
    if(idx < 0){
      needReorder = true;
      incoming.push(f);
      continue;
    }
    if(customSort && colKey && colKey(_virt.rows[idx]) !== colKey(f)){
      needReorder = true; rebuildAfter = true;
      _virt.rows[idx] = f;
      reorderUpdated.push(f);
    }else{
      _virt.rows[idx] = f;
    }
    const row = rowMap.get(fid);
    if(row) refreshFlowRow(row, f, batchCols);
  }
  if(removedIds.size > 0){
    const wrap = $('.tablewrap');
    const stBefore = wrap ? (wrap.scrollTop || 0) : 0;
    const stepPx = _virt.step || VIRT_DEFAULT_STEP;
    const firstVis = Math.floor(stBefore / stepPx);
    let removedBeforeStart = 0;
    let removedBeforeVis = 0;
    const kept = [];
    for(let k = 0; k < _virt.rows.length; k++){
      const rf = _virt.rows[k];
      if(rf && removedIds.has(String(rf.id))){
        if(_virt.on && k < _virt.start) removedBeforeStart++;
        if(k < firstVis) removedBeforeVis++;
        continue;
      }
      kept.push(rf);
    }
    _virt.rows = kept;
    if(_virt.on && removedBeforeStart > 0){
      _virt.start = Math.max(0, _virt.start - removedBeforeStart);
      _virt.end = Math.max(_virt.start, _virt.end - removedBeforeStart);
    }
    virtIdxInvalidate();
    if(wrap && stBefore > 0 && removedBeforeVis > 0){
      if(_virt.on) virtSyncPads();
      const nextST = Math.max(0, stBefore - Math.round(removedBeforeVis * stepPx));
      _virt.lastScrollAt = performance.now();
      _virt.suppressScrollTop = nextST;
      _virt.lastSt = nextST;
      wrap.scrollTop = nextST;
    }
  }
  if(reorderUpdated.length > 0){
    for(let k = 0; k < reorderUpdated.length; k++) virtPlaceOrdered(reorderUpdated[k]);
    virtIdxInvalidate();
  }

  // 同 id 只留「终态」帧（内核为一个请求推两次：进行中 + 完成）
  if(incoming.length){
    const _arrival = new Map();
    for(let i=0;i<_pendingFlows.length;i++){
      _arrival.set(String(_pendingFlows[i].flow.id), i);
    }
    const _best = new Map();
    for(const f of incoming){
      const _k = String(f.id);
      const _score = f.pending ? 1 : 2;          // 非 pending = 终态，胜出
      const _order = _arrival.has(_k) ? _arrival.get(_k) : -1;
      const cur = _best.get(_k);
      if(!cur || _score > cur.score || (_score === cur.score && _order > cur.order)){
        _best.set(_k, {flow: f, score: _score, order: _order});
      }
    }
    // 已在 _virt.rows 里的不再进 incoming（跨批去重，否则同 id 两行）
    const _seenIds = virtIdsSync();   // 增量索引（原来每批重建 Set ⇒ O(n)）
    incoming.length = 0;
    for(const [, v] of _best){
      if(_seenIds.has(String(v.flow.id))) continue;
      incoming.push(v.flow);
    }
  }

  // 性能优化：这批新会话若满足「默认排序 + 数字 id 唯一且全部大于当前首行」，
  // 一次按 id 倒序排好后并入批量置顶快路径；否则保留原 needReorder 逐行有序落位。
  // 关键：必须在 dedup 拿到终态之后判定，且必须显式排序 —— 只删 needReorder 会在完成乱序/同分时排错。
  if(incoming.length && needReorder && batchPrependSafe(incoming)){
    incoming.sort((a, b) => numId(b.id) - numId(a.id));
    needReorder = false;
  }

  // 第二遍：本批新会话上屏
  if(incoming.length && !needReorder){    // 原地 unshift（原来 incoming.concat(rows) 每批复制整表数组）
    _virt.rows.unshift.apply(_virt.rows, incoming);
    { const _n2 = _virt.rows.length; for(let _i=0;_i<incoming.length;_i++) virtIdxAdd(incoming[_i].id, _i, _n2); }
    const _ids = virtIdsSync();
    for(let i=0;i<incoming.length;i++) _ids.add(String(incoming[i].id));
    while(_virt.rows.length > rowCap()) virtIdDrop();
    if(!virtInsertTop(incoming)){
      // 用户在下方：新行落在窗口之外，只加高占位（O(1)）
      if(!virtPrepend(incoming.length)) virtRender(true);
    }
  } else if(needReorder){
    // 有序落位：逐条放到正确下标，就地维护 DOM；按名义步进补偿 scrollTop，避免 read→write→read 强制同步布局。
    const wrap = $('.tablewrap');
    const anchorOn = !!wrap;
    const firstVis = anchorOn ? Math.floor((wrap.scrollTop || 0) / _virt.step) : 0;

    let above = 0;
    for(let i=incoming.length-1;i>=0;i--){       // 由旧到新落位，保证同批内相对次序
      const idx = virtPlaceOrdered(incoming[i]);
      if(!_virt.on){ if(idx < firstVis) above++; continue; }
      if(idx < firstVis) above++;
      if(idx < _virt.start){ _virt.start += 1; _virt.end += 1; continue; }
      if(idx >= _virt.end) continue;
      virtInsertRowAt(idx, incoming[i]); _virt.end += 1;
    }
    if(_virt.on){ virtTrimWindow(); virtSyncPads(); }
    else virtRender(true);

    // 停在顶部（firstVis=0）时新行本该插到最前、跟随最新，不补偿；在下方时按名义行步进补偿。
    if(anchorOn && firstVis > 0 && above > 0){
      const _grow = Math.round(above * _virt.step);
      if(_grow){
        _virt.lastScrollAt = performance.now();
        _virt.suppressScrollTop = (wrap.scrollTop || 0) + _grow;
        wrap.scrollTop = _virt.suppressScrollTop;
      }
    }
    if(rebuildAfter) virtRender(true);
  }
  if(removedAny){
    if(_virt.on) virtSyncPads();
    virtRender(false);
  }

  // ：上屏延迟埋点 —— 只记「慢」的样本（≥150ms，且距上次记录 >2s）。
  // 取值：本批最早/最晚到达的那两条，谁的「到达 → 本帧写完」更久就记谁。
  if(_lagA || _lagB){
    const _nw = performance.now();
    let _lag = 0;
    const _a = _lagA ? _lagAt.get(_lagA) : 0;
    const _b = _lagB ? _lagAt.get(_lagB) : 0;
    if(_a) _lag = Math.max(_lag, _nw - _a);
    if(_b) _lag = Math.max(_lag, _nw - _b);
    if(_lag >= UI_LAG_LOG_MS && _nw - _uiLagLoggedAt > 2000){
      _uiLagLoggedAt = _nw;
      if(window.__jankReport) window.__jankReport('ui-lag', { ms: Math.round(_lag), flushMs: Math.round(_nw - _flushT0),
        n: _pendingFlows.length + _perfDeferred, rows: _virt.rows.length, vis: String(document.visibilityState || '') }, _lag);
    }
  }
  _pendingFlows = carry || [];
  if(carry) scheduleFlush();
  updateListStats(_virt.rows.length);
}


// 全量重绘防抖：高频流量 + 自定义排序时，避免每帧都全表重排。
// 性能：用户正在滚动时再往后推 —— 全量重绘是 20ms 级的动作，
// 落在滚动中会明显掉帧；滚动停下来再画，视觉上反而更顺。
let _fullTimer = null;
function scheduleFullRender(){
  clearTimeout(_fullTimer);
  _fullTimer = setTimeout(()=>{
    if(performance.now() - _virt.lastScrollAt < 180){ scheduleFullRender(); return; }
    renderList();
  }, 120);
}

let _es = null;
// 把一条 SSE 会话并入 state.flows（按 id upsert + 顺序判定的记账），返回是否命中已有条目。
// 性能：常见路径改 O(1) —— 同一条会话的「建立/完成」两次推送**相邻**，目标几乎总在表尾近处，
// 故只回看表尾 _UPSERT_WINDOW 条；窗口外才回退全表扫描（迟到的补推等罕见情形）。
// 原先每条消息都倒序扫满全表 ⇒ O(n)/条、O(n²)/N 条（5 万会话约 10 万次扫描）。
const _UPSERT_WINDOW = 256;
function ingestStreamFlow(f, deferTrim){
  // 本地已读优先：完成帧是新对象且 read=false（omitempty），不拦一下会把进行中时标的已阅在本帧抹掉。
  if(f && f.id && READ_SEEN.has(flowRefKey(f.id, ''))) f.read = true;
  _kernelIds.add(f.id);   // 内核下发的会话（服务端命中集合对它们生效）
  let update = false;
  if(!f.pending){
    const hitIdx = _stateFlowFindIndex(f.id);
    if(hitIdx >= 0){
      state.flows[hitIdx] = f;
      update = true;
    }
  }
  if(!update){
    const pos = state.flows.length;
    state.flows.push(f);
    if(_stateFlowIdx) _stateFlowIdx.set(f.id, pos + _stateFlowBase);
    if(!deferTrim && state.flows.length > stateCap()){
      trimStateFlows();
    }
    // 顺序判定（默认 id 倒序下）：新 id 必须比已知最大 id 大才允许置顶。
    // 更小的 id 说明「建立」事件丢了、这是迟到的补推，标记后由
    // flushPending 走有序落位，避免它被插到顶部打乱列表顺序。
    const ni = numId(f.id);
    if(ni > _maxFlowNum){ _maxFlowNum = ni; }
    else if(ni > 0){ _orderDirty = true; }
  }
  return update;
}
// ：详情打开且该会话仍在「等待响应」时，SSE 完成帧（含失败帧）到达就重画详情。
// 只认「pending → 完成」这一跳；同 id 100ms 合并，避免高频帧把详情刷爆。
let _detStreamTimer = 0;
let _detStreamId = '';
function refreshDetailOnFlowFrame(f){
  if(!state.detailOpen || !f || !f.id || currentBatchId()) return;
  if(String(state.selectedId || '') !== String(f.id)) return;
  const cur = state._detailCache;
  if(!cur || !cur.pending) return;
  _detStreamId = String(f.id);
  if(_detStreamTimer) return;
  _detStreamTimer = setTimeout(function(){
    _detStreamTimer = 0;
    if(!state.detailOpen || currentBatchId() || String(state.selectedId || '') !== _detStreamId) return;
    const cur2 = state._detailCache;
    if(!cur2 || !cur2.pending) return;
    // 作废旧的 pending 摘要，避免又画回等待态（Map 的键可能是字符串也可能是数字）
    _detCache.delete(flowRefKey(_detStreamId, ''));
    renderDetail();
  }, 100);
}

function _consumeOneStreamFlow(f, nowTs, deferTrim){
  const _nid = numId(f && f.id);
  if(_clearedFlowSeq > 0 && _nid > 0 && _nid <= _clearedFlowSeq) return false;
  const update = ingestStreamFlow(f, deferTrim);
  refreshDetailOnFlowFrame(f);
  _lagAt.set(f, nowTs);
  _pendingFlows.push({flow:f, update});
  _perfWinCount++;
  return true;
}

let _streamUnloadBound = false;
function closeFlowStream(){
  if(_es){
    try{ _es.close(); }catch(_e){}
    _es = null;
  }
  if(typeof window.__qingSetFlowStreamActive === 'function'){
    window.__qingSetFlowStreamActive(false);
  }
}

function connectStream(){
  if(!state.coreOnline) return;
  if(_es) return; // 已连接则复用，避免重复建连
  if(!_streamUnloadBound){
    _streamUnloadBound = true;
    window.addEventListener('pagehide', closeFlowStream);
    window.addEventListener('beforeunload', closeFlowStream);
  }
  const es = new EventSource(CORE + '/api/flows/stream?batch=1');
  _es = es;
  es.onopen = ()=>{
    if(es === _es && typeof window.__qingSetFlowStreamActive === 'function'){
      window.__qingSetFlowStreamActive(true);
    }
  };
  es.onmessage = (ev)=>{
    try{
      const f = JSON.parse(ev.data);
      if(_consumeOneStreamFlow(f, performance.now())){
        perfTick();
        scheduleFlush();
      }
    }catch(e){}
  };
  es.addEventListener('batch', (ev)=>{
    try{
      const arr = JSON.parse(ev.data);
      if(!Array.isArray(arr) || !arr.length) return;
      const nowTs = performance.now();
      let any = false;
      for(let i = 0; i < arr.length; i++){
        if(_consumeOneStreamFlow(arr[i], nowTs, true)) any = true;
      }
      if(any){
        trimStateFlows();
        perfTick();
        scheduleFlush();
      }
    }catch(e){}
  });
  es.addEventListener('appmeta', ()=>{
    if(typeof scheduleAppMetaRefresh === 'function') scheduleAppMetaRefresh(true);
  });
  es.addEventListener('config_changed', (ev)=>{
    try{
      const payload = JSON.parse(ev.data);
      if(typeof window.__qingEmitConfigChange === 'function'){
        window.__qingEmitConfigChange(payload, true);
      }
    }catch(e){}
  });
  es.onerror = ()=>{
    if(es === _es && es.readyState === 2){
      closeFlowStream();
    }
    /* 其余断线态自动重连由 EventSource 处理 */
  };
}

// ---------- 在线状态自愈 ----------
// 关键修复：内核"抓包开关关闭 → 系统代理指向死端口"时，界面自身请求会短暂失败。
// 这里周期性探测健康接口：一旦恢复就自动重连 SSE，避免界面永久停留在"离线"状态。
let _wasOffline = false;
async function probeOnline(){
  try{
    const res = await fetch(CORE + '/api/health', { cache:'no-store' });
    if(res.ok){
      // 未捕获连接徽标 + 原生对话框能力：搭这次请求的车，不另起轮询（probeOnline 本来就 3 秒一次）。
      let hj = null;
      try{ hj = await res.json(); }catch(_e){}
      if(typeof syncAppMetaFromHealth === 'function') syncAppMetaFromHealth(hj);
      try{ updateUncapBadge((hj && hj.uncaptured)|0); }catch(_e){}
      try{
        const nd = !!(hj && hj.nativeDialogs);
        if(nd !== !!window.__nativeDialogs){
          window.__nativeDialogs = nd;
          if(typeof refreshNativeDialogButtons === 'function') refreshNativeDialogButtons();
        }
      }catch(_e){}
      if(!state.coreOnline || _wasOffline){
        state.coreOnline = true;
        if(_wasOffline){
          _wasOffline = false;
          // 重新拉一次列表并建立 SSE
          if(_es && _es.readyState === 2) closeFlowStream();
          await loadInitialFlows();
          connectStream();
          renderList({ preserveAnchor: true });
          toast(QI18N.t('fr.reconnected'));
        }
      } else if(!_es || _es.readyState === 2){
        // SSE 单独断连进入 CLOSED 而 /api/health 未中断时，自动重建连接并补齐断流期间遗漏的会话。
        closeFlowStream();
        await loadInitialFlows();
        connectStream();
        renderList({ preserveAnchor: true });
      }
    } else {
      throw 0;
    }
  }catch(e){
    if(state.coreOnline){ _wasOffline = true; }
    state.coreOnline = false;
  }
}

// ---------- 未捕获连接徽标----------
// 工具栏日志图标上那个数字 = 「qing 看到了但没进抓包列表」的连接条数。
// 一亮就代表确实有东西被藏起来了（silent 静音 / 上游连不上 / 本地直连），
// 点开日志面板能看到具体原因。与「界面日志」开关无关 —— 徽标要默认可见。
function updateUncapBadge(n){
  const el = $('#uncapBadge'); if(!el) return;
  n = n|0; state.uncaptured = n;
  if(n > 0){ el.hidden = false; el.textContent = n > 999 ? '999+' : String(n);
             QI18N.setTip(el, 'fr.dropped_tip', { n: n }); }
  else { el.hidden = true; el.textContent = ''; }
}

// ---------- 模拟数据（内核离线时演示用） ----------
function genMockFlow(){
  const samples = [
    ['GET','api.github.com','/user/repos',200, ['{"repos":["a","b"]}'],false],
    ['POST','httpbin.org','/post',200, ['{"ok":true,"data":"hello"}'],false],
    ['GET','httpbin.org','/status/404',404, ['{"error":"not found"}'],false],
    ['PUT','api.example.com','/v1/users/42',200, ['{"updated":true}'],false],
    ['DELETE','api.example.com','/v1/users/7',204, [''],false],
    ['POST','api.example.com','/v1/demo/order/query',200,
      ['{"code":200,"msg":"ok"}'],false,
      'app_id=demo&client=mobile&device=DemoPhone&token=demo_token_placeholder&ts=1700000000000',
      'session_id=demo_session_placeholder',
      'application/x-www-form-urlencoded'],
    ['GET','cdn.static.io','/assets/app.js',200, ['console.log("app")'],false],
    ['GET','httpbin.org','/get?debug=1',200, ['{"args":{"debug":"1"}}'],true],
    ['POST','api.example.com','/v1/login',401, ['{"msg":"unauthorized"}'],false],
    ['OPTIONS','api.example.com','/v1/users',200, [''],false],
    ['GET','httpbin.org','/headers',200, ['{"headers":{"X-Debug":"injected"}}'],true],
  ];
  const s = samples[Math.floor(Math.random()*samples.length)];
  const id = 'f-' + (++genMockFlow.n);
  const now = Date.now();
  return {
    id, method:s[0], scheme:'https', host:s[1], path:s[2], url:'https://'+s[1]+s[2],
    statusCode:s[3], statusText:s[3]+' OK',
    reqHeaders:[
      ['Host', s[1]],
      ['Content-Type', s[7] || 'application/json'],
      ['Cookie', s[6] || 'sid=demo123'],
      ['User-Agent','qing/1.0'],
      ['Accept','*/*'],
    ],
    respHeaders:[['Content-Type','application/json'],['Server','nginx'],['Content-Length',String(s[4][0].length)]],
    reqBody: s[5] || (s[0]==='POST'||s[0]==='PUT' ? '{"demo":true}' : ''),
    respBody:s[4][0], reqSize:32, respSize:s[4][0].length,
    durationMs: 20+Math.floor(Math.random()*300),
    protocol:'HTTP/1.1', clientAddr:'127.0.0.1:51234',
    serverIP:'203.0.113.10', serverPort:80,
    clientIP:'127.0.0.1', clientPort:51234,
    reqStartMs: now, reqEndMs: now+2, respStartMs: now+30, respEndMs: now+40,
    respContentType: 'application/json',
    injected:s[8]
  };
}
genMockFlow.n = 0;
