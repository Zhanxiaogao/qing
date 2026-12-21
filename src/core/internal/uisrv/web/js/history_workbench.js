// ============================================================================
// 左侧工具列表 + 历史记录（需求4）
// 交互：点击左侧「历史记录」图标 →
// 1) 展开历史记录面板（图4样式，细线可拖动）
// 2) 会话列表上方出现「会话列表 / 历史记录」子标签（图5样式）
// 历史条目来源：会话列表中被选中的请求（记录 URL/方法/时间），可点击回看。
// ============================================================================
const HIST_KEY = 'qing.history';            // 旧版 localStorage 键（现在只作一次性迁移来源）
const HIST_SPLIT_KEY = 'qing.histsplit';
// HIST_PANE_KEY / HIST_RETAIN_KEY 已迁至常驻脚本 child_shared.js。
const HIST_LAST_PANE_KEY = 'qing.sidepane.last'; // 最近一次打开的非空面板名（供 Shift+Ctrl+[ 展开恢复）
const OPEN_TABS_KEY = 'qing.opentabs';    // 列表区已打开 tab 的顺序
const FILE_TABS_KEY = 'qing.file.tabs';  // 文件标签（打开/拖入的 HAR、.flow）的路径清单，重启后据此重建
const fileTabs = new Map();              // 文件标签 id → 内存状态（flows 懒加载，绝不回写原文件）
// HIST_RETAIN_KEY 已迁至常驻脚本 child_shared.js。
// 历史存储：
// · 存储层 localStorage → **IndexedDB**。localStorage 只有 5~10MB，装不下"无限制条数"的
// 完整会话（每条都带头部与 body）；IndexedDB 没有这个硬上限。
// · 单批次条数**不再截断**（原 300 条上限已移除）。批次容量不设上限（历史库改为 Go 权威存储）。
// · 单条 body 保留 128KB 截断 —— 这是"单条保护"，防止一条超大响应把一次写入撑爆，
// 与"总条数无限制"不冲突。
// · 渲染层用**虚拟滚动**（见 virtRebuildRows / virtRender）：几万条也只渲染视口内的几十行。
// · 旧 localStorage 数据在首次启动时自动搬到 IndexedDB，搬完即删（一次性迁移）。
// ：历史库改为 Go 权威存储，批次容量不设上限（原 HIST_MAX=12 淘汰逻辑已移除）。
const HIST_BODY_MAX = 128 * 1024;       // 单条 body 存档上限（超出截断并标记 histBodyClipped）
const HIST_BUDGET = 512 * 1024 * 1024;  // 磁盘软上限（约 512MB）：超出才丢最旧批次，正常用不到
const HIST_UNSAVED_KEY = 'qing.hist.unsaved';
const HIST_DB_NAME = 'qing-hist';
const HIST_DB_STORE = 'batches';
const HIST_IDB_FLAG = 'qing.hist.idb';  // 已启用 IndexedDB 的标记（启用后不再读 localStorage）
let _histDB = null;                     // IndexedDB 连接（懒开；打不开则退回 localStorage）
let histState = {
  batches: [],     // 批次：{ id, startedAt, endedAt, count, reason, flows:[完整 Flow…] }
  open: false,     // 历史面板是否展开
  activeId: null,  // 当前选中批次
  expanded: {},    // 展开的批次 id -> true
  sessionStart: Date.now(), // 当前批次开始时间（启动抓包时重置）
  savedCount: 0,   // 当前批次已保存条数（用于提示）
  // 懒加载状态：启动不再读历史，首次打开历史面板才拉一次。
  loaded: false,   // 已成功拉过批次列表
  loading: false,  // 正在拉
  loadErr: '',     // 拉取失败原因（空 = 无错）；界面给「点击重试」
};

// 旧版摘要条目 → 一条「只有基本字段」的 flow（能显示/排序，但没有 body 可看）
function legacyItemToFlow(h){
  return {
    id: 'legacy-' + (h.ts || Date.now()) + '-' + Math.random().toString(36).slice(2, 7),
    method: h.method || '', url: h.url || '', host: h.host || '',
    path: (function(){ try{ return new URL(h.url).pathname; }catch(e){ return ''; } })(),
    statusCode: h.status || 0, reqStartMs: h.ts || Date.now(),
    scheme: String(h.url || '').indexOf('https:') === 0 ? 'https' : 'http',
    reqHeaders: [], respHeaders: [], reqBody: '', respBody: '',
    legacySummary: true,   // 标记：这条来自旧版摘要，没有完整数据
  };
}

// sanitizeBatches 净化批次数组 —— 需求 ：
// 「历史记录在保存时没有流量就不需要保存」
// 因此这里做三件事：
// ① 丢掉 **没有任何会话** 的批次（含旧版残留的"进行中 / 0 条"空批次）；
// ② count 一律以真实会话数重算，避免头部显示的条数与内容不符；
// ③ 不再限制批次数。
// 迁移、落盘、保存三条路径都过这道口，空批次进不来也留不下。
function sanitizeBatches(list){
  const out = [];
  (Array.isArray(list) ? list : []).forEach(b => {
    if(!b || typeof b !== 'object') return;
    // ：历史列表只带元信息（**没有 flows**）—— 先按 count 收下，
    // 会话明细等用户点开这个批次时再拉（见 ensureBatchFlows）。
    // 只有「已经加载过且确实为空」的批次才按老规矩丢掉。
    if(Array.isArray(b.flows)){
      const flows = b.flows.filter(f => f && (f.url || f.path));
      if(!flows.length) return;
      b.flows = flows;
      // 分块渐进加载或后台静默同步期间保留服务端总条数，避免显示计数回退到旧快照条数。
      b.count = ((b._partialLoading || b._needsRefresh) && Number(b._totalCount) > flows.length) ? Number(b._totalCount) : flows.length;
    }else if(!(Number(b.count) > 0)){
      return;
    }else{
      b.count = Number(b.count) || 0;
    }
    out.push(b);
  });
  // ：**一律按创建时间倒序**（新→旧）。
  // 为什么必须在这里排：本函数是所有路径的**咽喉点**（载入 / 落盘 / 导入 / 保存当前批次 / 迁移），
  // 而 histState.batches 原先只靠 unshift 维持顺序 —— 载入走 IndexedDB getAll（key='b'+Date.now，
  // 字典序 = 时间升序）**且从不排序** ⇒ 重启后列表变「最旧在上」（用户报的就是这个）。
  // 在此一处排序，顺带修正同源的三处顺序假设：HIST_MAX 淘汰方向、trimHistoryToQuota 从尾删最旧、
  // saveCurrentBatch 的 batches[0]=上一次批次。排序键 = startedAt（无 createdAt；与 fmtBatchLabel 同源）。
  // 稳定排序（同值保序）以减小既有断言抖动。
  out.sort((a, b) => (+b.startedAt || 0) - (+a.startedAt || 0));
  // 定案：历史批次容量不设上限（存储改由 Go 历史库负责），全部保留。
  return out;
}

// ---------- 历史批次「缓存时间」----------
// 语义：批次的保留时长。超过 N 天的历史批次在**应用启动（历史载入后）**自动清理；
// N=0 表示「永远」不清理。选择存 localStorage（qing.histretain），并经 SYNC_KEY 跨窗口同步。
function histRetentionDays(){
  try{
    const v = localStorage.getItem(HIST_RETAIN_KEY);
    if(v === null) return 3;                       // 默认 3 天
    const n = parseInt(v, 10);
    return (n >= 0) ? n : 3;
  }catch(e){ return 3; }
}
// 清理超期批次，返回被删除的批次数。时间戳缺失的批次一律保留（宁可留，不误删）。
function purgeExpiredBatches(days){
  if(!(days > 0)) return 0;                        // 0 / 永远：不清理
  const cutoff = Date.now() - days * 24 * 3600 * 1000;
  const before = (histState.batches || []).length;
  histState.batches = (histState.batches || []).filter(b => {
    const t = b && (b.endedAt || b.startedAt);
    return !!(b && b.star) || !t || t >= cutoff;   // 星标批次豁免到期清理
  });
  return before - histState.batches.length;
}

// 兼容三种历史格式，避免老用户数据丢失：
// v1 扁平条目数组 → 包成一个批次（每条只有摘要字段）
// v2 批次 + items 摘要 → 转成 flows（同样只有摘要字段）
// v3 批次 + flows 完整数据 → 直接用
function migrateHistory(raw){
  if(!Array.isArray(raw) || !raw.length) return [];
  // v3：批次带 flows
  if(raw[0] && Array.isArray(raw[0].flows)) return sanitizeBatches(raw);
  // v2：批次带 items 摘要
  if(raw[0] && Array.isArray(raw[0].items)){
    return sanitizeBatches(raw.map(b => ({
      id: b.id, startedAt: b.startedAt, endedAt: b.endedAt,
      count: (b.items || []).length, reason: b.reason,
      flows: (b.items || []).map(legacyItemToFlow),
    })));
  }
  // v1：扁平条目
  const flows = raw.map(legacyItemToFlow).filter(f => f.url);
  if(!flows.length) return [];
  const ts = flows.map(f => f.reqStartMs);
  return sanitizeBatches([{ id:'legacy', startedAt:Math.min(...ts), endedAt:Math.max(...ts),
            count:flows.length, reason:QI18N.t('hw.legacy_reason'), flows }]);
}

// ---------- 历史存储层：IndexedDB ----------
// 为什么换成 IndexedDB：历史存的是「完整会话（含 body）」且条数不设上限，
// localStorage 只有 5~10MB，早就撑不住；IndexedDB 容量按磁盘剩余空间给。
// 另一个好处：IDB 用结构化克隆直接存对象，省掉 localStorage 每次保存都要做的
// 全量 JSON.stringify（几万条时这一步本身就要几百毫秒）。
function histDBOpen(){
  return new Promise((resolve, reject)=>{
    if(_histDB) return resolve(_histDB);
    if(typeof indexedDB === 'undefined') return reject(new Error('no indexedDB'));
    let req;
    try{ req = indexedDB.open(HIST_DB_NAME, 1); }catch(e){ return reject(e); }
    req.onupgradeneeded = ()=>{
      const db = req.result;
      if(!db.objectStoreNames.contains(HIST_DB_STORE)){
        db.createObjectStore(HIST_DB_STORE, { keyPath:'id' });
      }
    };
    req.onsuccess = ()=>{ _histDB = req.result; resolve(_histDB); };
    req.onerror = ()=>reject(req.error || new Error('idb open failed'));
    req.onblocked = ()=>reject(new Error('idb blocked'));
  });
}
function histGetAll(){
  return histDBOpen().then(db => new Promise((resolve, reject)=>{
    const tx = db.transaction(HIST_DB_STORE, 'readonly');
    const r = tx.objectStore(HIST_DB_STORE).getAll();
    r.onsuccess = ()=>resolve(r.result || []);
    r.onerror = ()=>reject(r.error);
  }));
}
// 全量覆盖写：先删掉已不在内存里的批次记录，再 put 全部（批次数 ≤ 12，开销很小）
function histPutAll(batches){
  return histDBOpen().then(db => new Promise((resolve, reject)=>{
    const tx = db.transaction(HIST_DB_STORE, 'readwrite');
    const st = tx.objectStore(HIST_DB_STORE);
    const keys = st.getAllKeys();
    keys.onsuccess = ()=>{
      const keep = new Set((batches || []).map(b => b.id));
      (keys.result || []).forEach(k => { if(!keep.has(k)) st.delete(k); });
      (batches || []).forEach(b => st.put(b));
    };
    tx.oncomplete = ()=>resolve(true);
    tx.onerror = ()=>reject(tx.error);
    tx.onabort = ()=>reject(tx.error);
  }));
}

// 旧版 localStorage 历史读取（仅一次性迁移用；IDB 启用后不再走这里）
function readLegacyHistory(){
  try{
    const raw = localStorage.getItem(HIST_KEY);
    if(!raw) return [];
    return migrateHistory(JSON.parse(raw));
  }catch(e){ return []; }
}
// ==================== 历史记录 · Go 权威库前端桥 ====================
const APP_RUN_ID = 'run-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 8);
// currentBatchId / _flowSources / rememberFlowSource / flowSource / flowRefKey / flowApiBase 已迁至常驻脚本 child_shared.js。
async function histApi(path, opts){
  opts = opts || {};
  const _m = String(opts.method || 'GET').toUpperCase();
  if(_m !== 'GET' && _m !== 'HEAD' && _m !== 'OPTIONS' && !(opts.headers && opts.headers['Content-Type'])){
    opts.headers = Object.assign({}, opts.headers || {}, {'Content-Type': 'application/json'});
  }
  const res = await fetch(CORE + '/api/history' + path, opts);
  const txt = await res.text();
  let d = {};
  try{ d = txt ? JSON.parse(txt) : {}; }catch(e){}
  if(!res.ok) throw new Error((d && d.error) || ('HTTP ' + res.status));
  return d;
}
function histPost(path, body){
  return histApi(path, { method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(body || {}) });
}
// 仅原地同步服务端批次元信息，不替换批次对象引用也不覆盖已加载的 flows 与在途加载状态，
// 防止自动保存或列表刷新把当前浏览中的批次清空成「正在加载历史详情…」或遗留孤儿 _loadP。
function histApplyBatchMeta(target, meta){
  if(!target || !meta || typeof meta !== 'object') return target;
  const keys = ['appRunId', 'startedAt', 'endedAt', 'reason', 'star', 'name', 'legacySummary'];
  for(let i = 0; i < keys.length; i++){
    const k = keys[i];
    if(meta[k] !== undefined) target[k] = meta[k];
  }
  if(meta.count !== undefined && meta.count !== null){
    const n = Number(meta.count) || 0;
    target.count = n;
    if(n > (Number(target._totalCount) || 0) || !Array.isArray(target.flows)){
      target._totalCount = n;
    }
  }
  return target;
}

async function histReloadBatches(){
  try{
    const d = await histApi('/batches');
    histState.batches = sanitizeBatches(d.batches || []);
    histState.loaded = true; histState.loadErr = '';   // 主动刷新过后不再算「未加载」
    if(histState.open) renderHistory();
    if(typeof renderListTabs === 'function') renderListTabs();
    // 列表回来只带元信息 ⇒ 当前打开的批次要重新拉一次明细
    try{
      const _cb = (typeof currentBatchId === 'function') ? currentBatchId() : '';
      if(_cb && !isFavTabId(_cb)) ensureBatchFlows(_cb);
    }catch(e){}
  }catch(e){}
}
function saveBatchFlowMeta(flows, patch, source){
  const bid = source == null ? currentBatchId() : source;
  if(bid && isFileTabId(bid)){
    return Promise.all((flows || []).filter(f => f && f.id).map(f =>
      fetch(CORE + '/api/import/tab/' + encodeURIComponent(bid) + '/flow/' + encodeURIComponent(f.id) + '/meta', {
        method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(patch || {}),
      }).catch(()=>{})));
  }
  if(!bid || isFavTabId(bid)) return Promise.resolve();
  return Promise.all((flows || []).filter(f => f && f.id).map(f =>
    histPost('/batch/' + encodeURIComponent(bid) + '/flow/' + encodeURIComponent(f.id) + '/meta', patch)));
}

// 载入历史（跨会话保留）。异步：先开 IndexedDB，打不开才退回 localStorage。
async function loadHistory(){
  // （启动慢）：历史批次早已迁进 Go 权威库，浏览器 IndexedDB 里那份只是旧的重复副本
  // （实测 8.8MB / 6800+ 条会话）。迁移标记 HIST_IDB_FLAG 以前只写不读 => 每次启动都把整包读出来、
  // 再整包 POST 回 /import-legacy（有一次建了 3000+ 个 flow 目录、耗 83 秒）。
  // 这里补上闸门：迁移过就彻底跳过旧库，只走 /api/history/batches。
  let migrated = false;
  try{ migrated = localStorage.getItem(HIST_IDB_FLAG) === '1'; }catch(e){}
  let idbOk = false;
  let legacy = [];
  if(!migrated){
    try{ legacy = sanitizeBatches(await histGetAll()); idbOk = true; }catch(e){ legacy = []; }
  }

  // 一次性把旧 IndexedDB 历史导入 Go 权威库（幂等：已存在的批次 id 会跳过）。
  try{
    if(legacy.length){
      await histApi('/import-legacy', { method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({ batches: legacy }) });
      // 导入成功后清掉旧的浏览器缓存，避免下次启动重复导入 / 已删批次被回灌。
      if(typeof indexedDB !== 'undefined') histPutAll([]).catch(()=>{});
    }
    // 没有可迁移内容也要置位（否则每次启动都白读一次空 IDB）；IDB 打不开则不置位，留给下次。
    if(!migrated && idbOk){ try{ localStorage.setItem(HIST_IDB_FLAG, '1'); localStorage.removeItem(HIST_KEY); }catch(e){} }
  }catch(e){}

  try{
    const d = await histApi('/batches');
    const prevById = new Map();
    (histState.batches || []).forEach(b => { if(b && b.id) prevById.set(b.id, b); });
    const srv = sanitizeBatches(d.batches || []).map(b => {
      const old = b && b.id ? prevById.get(b.id) : null;
      if(!old) return b;
      const oldLen = Array.isArray(old.flows) ? old.flows.length : Number(old.count || 0);
      histApplyBatchMeta(old, b);
      if(Array.isArray(old.flows) && Number(b.count || 0) > oldLen){
        old._needsRefresh = true;
      }
      return old;
    });
    const srvIds = new Set(srv.map(b => b && b.id));
    const localOnly = (histState.batches || []).filter(b => b && b.id && !srvIds.has(b.id));
    histState.batches = sanitizeBatches(srv.concat(localOnly));
  }catch(e){
    // 没有本地兜底时如实抛错（界面给「点击重试」），不把「读取失败」伪装成「没有历史」
    if(!legacy.length) throw e;
    histState.batches = legacy;
  }
  // ⚠ 不在这里重置 sessionStart（复核 G4）：本函数现在只会在「首次打开历史」时执行，
  // 重置会把本次运行批次的 startedAt 一起推迟，历史上显示的持续时长会偏短。
  if(histState.open && typeof renderHistory === 'function') renderHistory();
  if(typeof renderListTabs === 'function') renderListTabs();
}

// ensureHistoryLoaded：首次打开历史才拉批次列表。
// 为什么：本机历史库 45,127 个文件 / 3.2GB，后端为它走整棵树会把窗口拖住（实测启动 55s）。
// 策略：只拉一次、本次运行复用；失败给「点击重试」，不当成空态。
// force=true 用于「点击重试」。
let _histLoadP = null;
function ensureHistoryLoaded(force){
  if(histState.loaded && !force) return Promise.resolve();
  if(_histLoadP && !force) return _histLoadP;
  histState.loading = true;
  histState.loadErr = '';
  if(histState.open && typeof renderHistory === 'function') renderHistory();
  _histLoadP = loadHistory().then(function(){
    histState.loaded = true;
  }).catch(function(e){
    histState.loadErr = (e && e.message) || QI18N.t('hw.load_failed');
  }).then(function(){
    histState.loading = false;
    _histLoadP = null;
    if(histState.open && typeof renderHistory === 'function') renderHistory();
    if(typeof renderListTabs === 'function') renderListTabs();
    try{ bootMark('historyLoaded'); }catch(e){}
  });
  return _histLoadP;
}

// ensureBatchFlows：批次会话明细懒加载（首屏 1000 条秒开 + 后台空闲切片补齐）。
// 失败置 _loadErr，表格区给「加载失败，点击重试」（复用 .hist-empty.hist-retry）。
const HIST_FIRST_PAGE_LIMIT = 1000;
const HIST_CHUNK_LIMIT = 4000;
let _histBatchGen = 0;

function histYieldIdle(){
  return new Promise(resolve => {
    if(typeof requestIdleCallback === 'function'){
      requestIdleCallback(() => resolve(), { timeout: 60 });
    } else {
      setTimeout(resolve, 16);
    }
  });
}

function histRefreshBatchTabUI(bid, runSearch, renderOpts){
  if(state.listTab !== 'batch:' + bid) return;
  renderList(renderOpts);
  if(typeof renderListTabs === 'function') renderListTabs();
  if(typeof updateSelCount === 'function') updateSelCount();
  if(typeof renderKindBar === 'function') renderKindBar();
  if(runSearch){
    if(typeof scheduleSrvFind === 'function') scheduleSrvFind();
    if(typeof updateFindStats === 'function') updateFindStats();
  }
}

// 后台静默同步增量落盘的新会话：先在临时数组里拉齐瘦身列表，再一次性替换 b.flows，
// 保持当前浏览与搜索结果不清空、不闪烁加载占位，也不打断滚动位置。
async function refreshBatchFlowsSilent(bid){
  const b = histFindBatch(bid);
  if(!b || isFavTabId(bid) || !Array.isArray(b.flows)) return b;
  if(b._loading || b._chunkRunning || b._silentSyncing){
    b._needsRefresh = true;
    return b;
  }
  if(state.listTab !== 'batch:' + bid || document.hidden || window.__qingWinHidden){
    b._needsRefresh = true;
    return b;
  }
  const gen = b._loadGen || (++_histBatchGen);
  b._loadGen = gen;
  b._silentSyncing = true;
  b._needsRefresh = false;
  let needFollowup = false;
  try{
    const nextFlows = [];
    let offset = 0;
    let total = Number(b.count || b._totalCount || b.flows.length) || 0;
    while(true){
      if(b._loadGen !== gen || histFindBatch(bid) !== b) return b;
      if(state.listTab !== 'batch:' + bid || document.hidden || window.__qingWinHidden){
        b._needsRefresh = true;
        return b;
      }
      if(offset > 0) await histYieldIdle();
      if(b._loadGen !== gen || histFindBatch(bid) !== b) return b;
      if(state.listTab !== 'batch:' + bid || document.hidden || window.__qingWinHidden){
        b._needsRefresh = true;
        return b;
      }
      const d = await histApi('/batch/' + encodeURIComponent(bid) + '?lite=1&offset=' + offset + '&limit=' + HIST_CHUNK_LIMIT + '&order=desc');
      if(b._loadGen !== gen || histFindBatch(bid) !== b) return b;
      const rawFlows = (d && Array.isArray(d.flows)) ? d.flows : [];
      for(let i = 0; i < rawFlows.length; i++){
        const f = rawFlows[i];
        if(f && (f.url || f.path)) nextFlows.push(f);
      }
      total = (d && Number(d.total || d.count)) || total || nextFlows.length;
      offset += rawFlows.length;
      if(!d || !d.hasMore || !rawFlows.length) break;
    }
    b.flows = nextFlows;
    b._lite = true;
    b._totalCount = total;
    b.count = total;
    b._nextOffset = offset;
    b._partialLoading = false;
    b._fullyLoaded = true;
    b._loadErr = '';
    delete b._hdrCache;
    histRefreshBatchTabUI(bid, true, { preserveAnchor: true });
    needFollowup = !!b._needsRefresh;
  }catch(e){
    // 静默刷新偶发失败时保留现有快照，标记待下次重试。
    b._needsRefresh = true;
  }finally{
    b._silentSyncing = false;
  }
  if(needFollowup && state.listTab === 'batch:' + bid && !document.hidden && !window.__qingWinHidden){
    setTimeout(() => { refreshBatchFlowsSilent(bid); }, 120);
  }
  return b;
}

async function histPumpRemainingChunks(b, bid, gen){
  if(!b || b._chunkRunning) return;
  b._chunkRunning = true;
  let needSilentRefresh = false;
  try{
    while(b._partialLoading && b._loadGen === gen){
      // 切离该批次标签或窗口后台隐藏时暂停续拉，切回时从 _nextOffset 无缝接续。
      if(state.listTab !== 'batch:' + bid || document.hidden || window.__qingWinHidden){
        return;
      }
      await histYieldIdle();
      if(b._loadGen !== gen || state.listTab !== 'batch:' + bid) return;
      const offset = Number(b._nextOffset) || (Array.isArray(b.flows) ? b.flows.length : 0);
      const d = await histApi('/batch/' + encodeURIComponent(bid) + '?lite=1&offset=' + offset + '&limit=' + HIST_CHUNK_LIMIT + '&order=desc');
      if(b._loadGen !== gen) return;
      const chunk = (d && Array.isArray(d.flows)) ? d.flows.filter(f => f && (f.url || f.path)) : [];
      if(chunk.length){
        if(!Array.isArray(b.flows)) b.flows = [];
        for(let i = 0; i < chunk.length; i++) b.flows.push(chunk[i]);
      }
      const total = (d && Number(d.total || d.count)) || b._totalCount || b.flows.length;
      b._totalCount = total;
      b.count = total;
      b._nextOffset = offset + ((d && Array.isArray(d.flows)) ? d.flows.length : 0);
      if(!d || !d.hasMore || !(d.flows && d.flows.length)){
        b._partialLoading = false;
        b._fullyLoaded = true;
        delete b._hdrCache;
        histRefreshBatchTabUI(bid, true, { preserveAnchor: true });
        needSilentRefresh = !!b._needsRefresh;
        return;
      }
      // 每补完一块温和刷新当前可视区与计数，不阻塞交互。
      if(state.listTab === 'batch:' + bid){
        renderList({ preserveAnchor: true });
        if(typeof updateSelCount === 'function') updateSelCount();
      }
    }
  }catch(e){
    // 后台补齐偶发异常时保留已载入首屏，允许下次切回重试续拉。
  }finally{
    b._chunkRunning = false;
  }
  if(needSilentRefresh && state.listTab === 'batch:' + bid && !document.hidden && !window.__qingWinHidden){
    refreshBatchFlowsSilent(bid);
  }
}

async function ensureBatchFlows(bid, force){
  const b = histFindBatch(bid);
  if(!b || isFavTabId(bid)) return b;
  if(Array.isArray(b.flows) && !force){
    if(b._partialLoading && !b._chunkRunning){
      histPumpRemainingChunks(b, bid, b._loadGen);
    }else if(b._needsRefresh && !b._silentSyncing){
      refreshBatchFlowsSilent(bid);
    }
    return b;
  }
  if(b._loadP && !force) return b._loadP;
  const gen = ++_histBatchGen;
  b._loadGen = gen;
  b._loading = true; b._loadErr = ''; b._partialLoading = false; b._fullyLoaded = false; b._nextOffset = 0;
  if(state.listTab === 'batch:' + bid) renderList();
  b._loadP = histApi('/batch/' + encodeURIComponent(bid) + '?lite=1&offset=0&limit=' + HIST_FIRST_PAGE_LIMIT + '&order=desc').then(function(d){
    if(b._loadGen !== gen) return;
    const rawFlows = (d && Array.isArray(d.flows)) ? d.flows : [];
    const flows = rawFlows.filter(f => f && (f.url || f.path));
    const total = (d && Number(d.total || d.count)) || flows.length;
    b.flows = flows;
    b._lite = true;
    b._totalCount = total;
    b.count = total;
    b._nextOffset = rawFlows.length;
    delete b._hdrCache;
    if(d && d.hasMore){
      b._partialLoading = true;
      b._fullyLoaded = false;
    }else{
      b._partialLoading = false;
      b._fullyLoaded = true;
    }
  }).catch(function(e){
    if(b._loadGen === gen) b._loadErr = (e && e.message) || QI18N.t('hw.load_failed');
  }).then(function(){
    if(b._loadGen === gen){
      b._loading = false; b._loadP = null;
      histRefreshBatchTabUI(bid, !b._partialLoading);
      if(b._partialLoading){
        histPumpRemainingChunks(b, bid, gen);
      }
    }
    return b;
  });
  return b._loadP;
}

(function bindHistVisResume(){
  const onVis = () => {
    if(document.hidden || window.__qingWinHidden) return;
    if(state && typeof state.listTab === 'string' && state.listTab.indexOf('batch:') === 0){
      const bid = state.listTab.slice(6);
      const b = histFindBatch(bid);
      if(b && b._partialLoading && !b._chunkRunning){
        histPumpRemainingChunks(b, bid, b._loadGen);
      }else if(b && b._needsRefresh && !b._silentSyncing && Array.isArray(b.flows)){
        refreshBatchFlowsSilent(bid);
      }
    }
    if(typeof statsState !== 'undefined' && statsState && statsState.open) loadStats();
  };
  document.addEventListener('visibilitychange', onVis);
  window.addEventListener('qing:win-vis', onVis);
})();

// 保存历史。落盘是异步的，但调用方（暂停 / 退出 / 删除批次）都不需要等结果，
// 因此这里保持同步函数签名、内部异步写入 —— 免得改动所有调用点。
// 防抖 120ms：一次操作可能连续触发多次（如批量删除），合并成一次写入。
let _histSaveTimer = 0;
function saveHistory(){
  histState.batches = sanitizeBatches(histState.batches);   // 没流量的批次不落盘
  if(_histSaveTimer) clearTimeout(_histSaveTimer);
  _histSaveTimer = setTimeout(()=>{
    _histSaveTimer = 0;
    histPutAll(histState.batches).catch(()=>{
      // IndexedDB 写失败 → 退回 localStorage（尽力而为，超配额就放弃，不打扰用户）
      try{ localStorage.setItem(HIST_KEY, JSON.stringify(histState.batches)); }catch(e){}
    });
  }, 120);
}

// 立即落盘：退出/卸载路径专用（防抖定时器来不及触发）。
// 正常路径走 IDB；IDB 不可用时才用 localStorage 同步写兜底。
function saveHistoryNow(){
  histState.batches = sanitizeBatches(histState.batches);
  if(_histSaveTimer){ clearTimeout(_histSaveTimer); _histSaveTimer = 0; }
  if(typeof indexedDB !== 'undefined'){
    histPutAll(histState.batches).catch(()=>{});
    return;
  }
  try{ localStorage.setItem(HIST_KEY, JSON.stringify(histState.batches)); }catch(e){}
}

// saveCurrentBatch 把「当前这一批」抓包数据存成一个历史批次。
//
// 触发时机（需求4）：
// - 用户点击「暂停」停止抓包时
// - 用户关闭/退出应用时（beforeunload / pagehide）
// reason 用于在界面上说明这批数据是怎么来的。
//
// 返回保存的条数；**没有真实流量时不产生任何批次**。
// cloneFlowForHistory 复制一条会话用于存档。
// 目标：**与抓包时获取的数据无异** —— 头部、请求/响应体、时间、地址全部保留，
// 所以历史 tab 里能像实时会话一样看详情、排序、筛选。
// 只有单条 body 超过 HIST_BODY_MAX 时才截断（防止 localStorage 被撑爆），并打标记。
// reqBodyRaw 也在这里：历史批次里的会话要能「原样重发」，而 gzip / 二进制正文
// 只有原始字节能逐字节还原（拿 reqBody 展示文本重发会带着原 Content-Encoding 头发错）。
const HIST_BIG_FIELDS = { reqBody:1, respBody:1, reqBodyBase64:1, respBodyBase64:1, reqBodyRaw:1 };
function cloneFlowForHistory(f){
  const out = {};
  let clipped = false;
  for(const k of Object.keys(f)){
    const v = f[k];
    // 去截断：存档不再按 HIST_BODY_MAX 裁剪（整段保留；
    // 真正的磁盘保护是 HIST_BUDGET 的「超预算才精简」兜底）。
    out[k] = v;
  }
  if(clipped) out.histBodyClipped = true;   // 标记：该条在存档时被截断过
  return out;
}

// flowDedupKey 会话去重键：方法 + URL + 请求开始时间。
// 为什么带上请求开始时间：同一 URL 在两个时刻各发一次是不同的会话，
// 只按「方法+URL」会把它误判成重复而丢掉。
function flowDedupKey(f){
  return (f.method || '') + '\u0000' + (flowURL(f) || f.url || '') + '\u0000' + (f.reqStartMs || 0);
}

// 增量自动保存：本次运行里**已经成功提交过**的会话 id。
// 抓包过程中每 30 秒把新完成的会话悄悄写进历史，退出时就只剩最后几十条要写，
// 关闭应用从 20 秒降到亚秒级；顺带把「崩溃/断电丢整场会话」一起修掉。
// 只记「提交成功」的 id，失败不记 ⇒ 下一轮自动重试。
let _histSavedIds = new Set();
// 活跃 WebSocket 会话可能跨多次 30 秒自动保存持续产生新消息：
// 仅当 f.wsClosed=true 且该终态签名已成功落盘后才锁定跳过。
let _histSavedWS = new Map();
let _histSaving = false;
let _histLast = null;      // 正在进行的保存 Promise（退出时可以等它）
let _histAutoTimer = 0;
// 历史被清空 / 批次被删除 / 抓包列表被清空时调用：这些 id 盘上已经不存在了，
// 留着会让它们永远不再保存（而且会丢数据）。
function histResetSavedIds(){ _histSavedIds = new Set(); _histSavedWS = new Map(); }
function histWSSig(f){
  return (f.wsClosed ? '1' : '0') + ':' + (f.totalSize || 0) + ':' + (f.durationMs || 0);
}
function startHistAutoSave(){
  if(_histAutoTimer) return;
  _histAutoTimer = setInterval(()=>{
    if(_histSaving) return;
    if(!state.flows || !state.flows.length) return;
    try{ saveCurrentBatch(QI18N.t('hw.autosave'), true); }catch(e){}
  }, 30000);
}
function saveCurrentBatch(reason, silent){
  if(_histSaving){
    // 关窗时可能正巧有一次自动保存在写：**不能直接丢掉**（那几十条就丢了），
    // 等它写完后补一次增量。自动保存自己撞上就跳过，等下一轮。
    if(silent) return 0;
    return Promise.resolve(_histLast).catch(()=>{}).then(()=>saveCurrentBatch(reason, false));
  }
  const flows = Array.isArray(state.flows) ? state.flows : [];
  const candidates = flows.filter(f => {
    if(!f || f.pending || !(f.url || f.path) || !f.id) return false;
    if(f.isWebSocket){
      // 活跃 WS 持续提交由后端按 ws.json/ws.bin 差量更新；关闭后落盘一次终态即锁定
      return !(f.wsClosed && _histSavedWS.get(f.id) === histWSSig(f));
    }
    return !_histSavedIds.has(f.id);
  });
  const ids = candidates.map(f => f.id);
  const wsSnap = candidates.filter(f => f.isWebSocket).map(f => [f.id, !!f.wsClosed, histWSSig(f)]);
  if(!ids.length){
    // 没有流量 → 不保存；顺带清理历史里可能残留的空批次（保持旧行为，同步返回 0）。
    const before = histState.batches.length;
    histState.batches = sanitizeBatches(histState.batches);
    if(histState.batches.length !== before){
      if(histState.open) renderHistory();
      if(typeof renderListTabs === 'function') renderListTabs();
    }
    return 0;
  }
  // 有流量 → 交给 Go 权威库按 appRunId + flow.ID 去重合并（同一次应用运行只有一个批次）。
  _histSaving = true;
  const _job = (async ()=>{
    try{
      const d = await histApi('/save', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ appRunId: APP_RUN_ID, startedAt: histState.sessionStart || Date.now(), reason: reason || QI18N.t('hw.manual_save'), ids }),
      });
      // 记账：普通会话落盘后跳过；WS 仅在终态（wsClosed）成功落盘后按终态签名锁定。
      const wsMap = new Map(wsSnap.map(([id, closed, sig]) => [id, { closed, sig }]));
      for(let k = 0; k < ids.length; k++){
        const id = ids[k];
        const ws = wsMap.get(id);
        if(ws){
          if(ws.closed) _histSavedWS.set(id, ws.sig);
        } else {
          _histSavedIds.add(id);
        }
      }
      const batch = d.batch;
      if(batch){
        const prev = (histState.batches || []).find(b => b && b.id === batch.id);
        if(prev){
          const prevCount = Array.isArray(prev.flows) ? prev.flows.length : Number(prev.count || 0);
          const nextCount = Number(batch.count || 0);
          const grew = nextCount > prevCount || (d.added || 0) > 0 || (d.updated || 0) > 0;
          // 原地更新元信息并保留已加载 flows 与在途状态，避免自动保存把浏览中的历史批次清空回加载占位态。
          histApplyBatchMeta(prev, batch);
          if(Array.isArray(prev.flows) && grew){
            prev._needsRefresh = true;
            if(state.listTab === 'batch:' + prev.id){
              refreshBatchFlowsSilent(prev.id);
            }
          }
        } else {
          histState.batches = (histState.batches || []).filter(b => b.id !== batch.id);
          histState.batches.unshift(batch);
        }
        histState.batches = sanitizeBatches(histState.batches);
        if(!silent) histState.activeId = batch.id;
      }
      if(!silent) histState.savedCount = d.added || 0;
      // 自动保存不重绘历史面板（每 30 秒重建一次会打断用户滚动/展开）；
      // 数据已写进 histState.batches，用户下次打开面板或退出保存时自然刷新。
      if(!silent && histState.open) renderHistory();
      if(!silent && typeof renderListTabs === 'function') renderListTabs();
      return d.added || 0;
    }catch(e){
      // 自动保存失败不打扰用户（下一轮会重试）；手动保存照旧提示。
      if(!silent) toast(QI18N.t('hw.save_failed', { msg: (e && e.message ? e.message : e) }));
      return 0;
    }finally{
      _histSaving = false;
      _histLast = null;
    }
  })();
  _histLast = _job;
  return _job;
}

startHistAutoSave();

// 估算一批历史占用的字节数（不序列化，按 body 长度累加；O(n) 很快）
function batchBytes(b){
  let n = 0;
  const flows = (b && b.flows) || [];
  for(let i=0;i<flows.length;i++){
    const f = flows[i];
    n += 320;   // 单条头部 / URL / 时间等字段的粗略固定开销
    if(typeof f.reqBody === 'string') n += f.reqBody.length;
    if(typeof f.respBody === 'string') n += f.respBody.length;
  }
  return n;
}

// trimHistoryToQuota 磁盘保护（软上限 HIST_BUDGET，约 512MB，正常用不到）。
// 策略：先丢最旧的批次；若只剩最新批次还超限，则把该批次里最大的 body 逐步截半。
// 说明：改用估算而非 JSON.stringify —— 几万条时 stringify 本身就要几百毫秒；
// 而且换成 IndexedDB 后已经没有 localStorage 那个 4MB 硬墙，不需要精确到字节。
function trimHistoryToQuota(newestId){
  const size = () => histState.batches.reduce((s,b)=> s + batchBytes(b), 0);
  let guard = 0;
  while(size() > HIST_BUDGET && histState.batches.length > 1 && guard++ < 200){
    // 星标批次豁免磁盘预算淘汰：只丢最旧的**非星标**批次
    let vi = -1;
    for(let j = histState.batches.length - 1; j >= 0; j--){
      if(!histState.batches[j].star){ vi = j; break; }
    }
    if(vi < 0) break;
    histState.batches.splice(vi, 1);
  }
  let shrink = 0;
  while(size() > HIST_BUDGET && shrink++ < 8){
    const b = histState.batches.find(x => x.id === newestId) || histState.batches[0];
    if(!b || !Array.isArray(b.flows)) break;
    b.flows.forEach(f => {
      ['reqBody','respBody'].forEach(k => {
        if(typeof f[k] === 'string' && f[k].length > 2048){
          f[k] = f[k].slice(0, Math.floor(f[k].length / 2));
          f.histBodyClipped = true;
        }
      });
    });
  }
  if(size() > HIST_BUDGET) toast(QI18N.t('hw.pruned_toast'));
}

// 新增一条历史（去重：同 URL+方法 只保留最近一条）
//
// 变更说明（需求4）：历史记录改为「按批次保存」——点击暂停或退出应用时
// 把当前批次整体存档。此函数保留用于「手动收藏单条」场景（如快捷键），
// 会归入当前进行中的批次（若不存在则创建一个"进行中"批次）。
function pushHistory(f){
  if(!f) return;
  const url = flowURL(f);
  if(!url) return;
  let cur = histState.batches.find(b => b.reason === '进行中' || b.reason === QI18N.t('flow.status_pending')); // i18n-ignore: legacy sentinel
  if(!cur){
    cur = { id:'b'+Date.now(), startedAt:Date.now(), endedAt:0, count:0,
            reason:QI18N.t('flow.status_pending'), flows:[] };
    histState.batches.unshift(cur);
  }
  const rec = cloneFlowForHistory(f);   // 同样存完整数据
  const idx = cur.flows.findIndex(x => x.method === rec.method && (flowURL(x) || x.url) === url);
  if(idx >= 0) cur.flows.splice(idx, 1);
  cur.flows.unshift(rec);
  cur.count = cur.flows.length;   // 条数不设上限
  cur.endedAt = Date.now();
  trimHistoryToQuota(cur.id);
  saveHistory();
  if(histState.open) renderHistory();
  if(typeof renderListTabs === 'function') renderListTabs();
}

// 把当前批次标记为「已结束」，避免退出时被重复保存
function sealCurrentBatch(){
  const b = histState.batches.find(x => x.reason === '进行中' || x.reason === QI18N.t('flow.status_pending')); // i18n-ignore: legacy sentinel
  if(b) b.reason = QI18N.t('hw.manual_fav');
}

// 渲染历史列表（图4样式：主标题 + 右侧方法/状态 + 时间，条目间细线）
// j版：同一份 HTML 同时渲染到左侧窄面板与会话区宽视图，状态（展开/选中）共享。
function renderHistory(){
  if(window.QRest && typeof window.QRest.isApiHistoryMode === 'function' && window.QRest.isApiHistoryMode()){ window.QRest.renderApiHistory(); return; }
  const batches = histState.batches;
  const totalItems = batches.reduce((s,b)=> s + (b.count||0), 0);
  const cnt = $('#histCount');
  // 只有加载完成后才显示计数：未加载时顶部已经有「正在加载历史…」，
  // 这时再报「1 批 · 1 条」会让人以为历史只剩这一批（复核 G4'）。
  if(cnt) cnt.textContent = histState.loaded ? QI18N.t('hw.batch_cnt', { batches: batches.length, items: totalItems }) : '';
  const html = buildHistoryHTML(batches);
  // 只渲染左侧窄面板；#histViewList 归「批次 tab」的 renderBatchView 管，两者不要互相覆盖
  const box = $('#histList');
  if(!box) return;
  const hp = $('#histPane');
  const canAnim = hp && !hp.hidden && !window.__qingLangSwitching && !isMotionReduced() && box.__histReady;
  let prevIds = null, prevClones = null;
  if(canAnim){
    prevIds = []; prevClones = new Map();
    box.querySelectorAll('.hist-batch[data-bid]:not(.wb-ghost)').forEach(el => {
      const id = el.dataset.bid;
      prevIds.push(id);
      const c = el.cloneNode(true);
      c.removeAttribute('data-bid'); c.classList.add('wb-ghost');
      prevClones.set(id, c);
    });
  }
  box.innerHTML = html;
  box.__histReady = true;
  if(canAnim && prevIds){
    const prevSet = new Set(prevIds);
    const curEls = Array.from(box.querySelectorAll('.hist-batch[data-bid]'));
    const curSet = new Set(curEls.map(el => el.dataset.bid));
    const added = curEls.filter(el => !prevSet.has(el.dataset.bid));
    if(added.length && added.length <= 6){
      added.forEach(el => {
        el.classList.add('wb-enter');
        const done = () => el.classList.remove('wb-enter');
        el.addEventListener('animationend', done, { once: true });
        setTimeout(done, 280);
      });
    }
    const removed = prevIds.filter(id => !curSet.has(id));
    if(removed.length && removed.length <= 6 && curEls.length){
      removed.forEach(id => {
        const g = prevClones.get(id); if(!g) return;
        const idx = prevIds.indexOf(id);
        let anchor = null;
        for(let j = idx + 1; j < prevIds.length; j++){
          if(curSet.has(prevIds[j])){ anchor = curEls.find(el => el.dataset.bid === prevIds[j]); break; }
        }
        if(anchor) anchor.before(g); else box.appendChild(g);
        g.classList.add('wb-leave');
        const rm = () => g.remove();
        g.addEventListener('animationend', rm, { once: true });
        setTimeout(rm, 240);
      });
    }
  }
}

function buildHistoryHTML(batches){
  // 全量历史批次未加载完成前，统一仅展示加载态或重试入口，
  // 避免后台自动保存先写入当前批次后造成「上方加载中 + 下方只露一条」的割裂观感。
  if(!histState.loaded){
    if(histState.loadErr) return '<div class="hist-empty hist-retry" role="button" tabindex="0" data-tip="' + esc(QI18N.t('fv.click_reload')) + '">' + esc(QI18N.t('fv.load_fail_retry')) + '</div>';
    return '<div class="hist-empty">' + esc(QI18N.t('hw.loading')) + '</div>';
  }
  if(!batches.length){
    return '<div class="hist-empty">' + QI18N.t('hw.empty_html') + '</div>';
  }
  // 批次卡片：头部显示时间范围 / 条数 / 来源，展开后列出该批会话
  const durTxt = (b) => {
    const sec = b.endedAt ? Math.max(0, (b.endedAt - b.startedAt) / 1000) : 0;
    if(sec >= 3600) return (sec / 3600).toFixed(2) + ' h';
    if(sec >= 60)   return (sec / 60).toFixed(2) + ' m';
    return sec.toFixed(2) + ' s';
  };
  return batches.map(b => {
    const active = b.id === histState.activeId ? ' active' : '';
    const timeTxt = fmtBatchLabel(b);
    const nameTxt = histBatchName(b);            // 重命名后第一行显示自定义名
    const star = !!b.star;
    // 历史面板只列批次头，不渲染会话行；记录在「调试」区看。
    return `<div class="hist-batch${active}" data-bid="${esc(b.id)}">` +
             `<div class="hist-bhead">` +
               `<div class="hb-lines">` +
                 `<div class="hb-title">${esc(nameTxt)}</div>` +
                 // GAP-3：重命名后 .hist-bhead 的 title 已删，时间会彻底丢失 ⇒ 并进副行。
                 // 未命名批次的标题本身就是时间，不重复。
                 `<div class="hb-meta">${esc(QI18N.t('hw.meta_line', { count: String(b.count||0), dur: durTxt(b) }))}` +
                 (nameTxt === timeTxt ? '' : ` · ${esc(timeTxt)}`) + `</div>` +
               `</div>` +
               `<button class="hb-star${star ? ' on' : ''}" type="button" data-star="${esc(b.id)}" data-tip="${esc(star ? QI18N.t('hw.unstar') : QI18N.t('hw.star'))}" aria-label="${esc(star ? QI18N.t('hw.unstar') : QI18N.t('hw.star'))}">${star ? HIST_STAR_FILL : HIST_STAR_LINE}</button>` +
             `</div>` +
           `</div>`;
  }).join('');
}

// 展开/收起 左侧窄历史面板（工具轨图标）。
// 问题3：工作台与历史记录是两个互斥的侧边 tab，切换一个时干净地收起另一个，
// 且**不触碰会话区子标签**（setListTab 那段跨层副作用是死代码，已移除）。
function toggleHistoryPane(force){
  const hp = $('#histPane');
  const want = (force == null) ? (!hp || hp.hidden || hp.classList.contains('pane-closing')) : !!force;
  histState.open = want;
  $('#toolHistory')?.classList.toggle('active', want);
  if(want){
    const prev = captureSideOpenContext(hp);
    closeAllSidePanes('history');
    openSidePaneAnimated(hp, prev);
    if(typeof ensureHistoryLoaded === 'function') ensureHistoryLoaded();
    renderHistory();
  } else {
    hideSidePaneAnimated(hp);
  }
  saveSidePane();   // 需求1：面板开合落盘
  syncToolRailIndicator(true);
}

// 侧边面板（工作台 + 历史记录）统一尺寸（百分比，可拖动）。
// 问题4：两者共用同一个百分比与同一个持久化 key，拖动任一面板另一面同步，
// 保证「工作台与历史记录占比一致」。
function applySideSplit(){
  let p = 22;
  try{
    const v = parseFloat(localStorage.getItem(HIST_SPLIT_KEY));
    if(v >= 8 && v <= 60) p = v;
  }catch(e){}
  // 需求2：四个面板共享同一左侧宽度（动画滑移期间保持锁定像素宽，避免外部重排覆写）
  ['#workPane','#collPane','#envPane','#histPane','#statsPane'].forEach(sel => {
    const el = $(sel);
    if(!el) return;
    if(el.classList.contains('pane-anim-prep') || el.classList.contains('pane-opening') || el.classList.contains('pane-closing')) return;
    el.style.flex = `0 0 ${p}%`;
  });
  syncHistSplitter();
}
function histSplitPane(){ return ['#workPane','#collPane','#envPane','#histPane','#statsPane'].map(s => $(s)).find(el => el && !el.hidden && !el.classList.contains('pane-closing')); }
function histSplitBounds(el, total){
  const cssMin = parseFloat(getComputedStyle(el).minWidth) || 0;
  const min = Math.max(170, cssMin, total * 0.08);
  return { min:min, max:Math.max(min, total * 0.60) };
}
function syncHistSplitter(){
  const sp = $('#histSplitter'), el = histSplitPane(), col = $('#listCol');
  if(!sp || !el || !col || !el.getClientRects().length) return;
  const total = col.getBoundingClientRect().width, bounds = histSplitBounds(el,total), now = el.getBoundingClientRect().width;
  sp.setAttribute('aria-controls',el.id);
  sp.setAttribute('aria-valuemin',String(Math.round(Math.min(bounds.min,now))));
  sp.setAttribute('aria-valuemax',String(Math.round(Math.max(bounds.max,now))));
  sp.setAttribute('aria-valuenow',String(Math.round(now)));
}
// 兼容旧调用名（历史面板尺寸），内部走统一实现。
function applyHistSplit(){ applySideSplit(); }
function bindHistSplitter(){
  const sp = $('#histSplitter');
  if(!sp || sp._qsplitBound) return; sp._qsplitBound = true;
  sp.setAttribute('role','separator'); sp.setAttribute('tabindex','0'); sp.setAttribute('aria-orientation','vertical');
  sp.setAttribute('aria-label', QI18N.t('hw.sidebar_aria'));
  const pane = histSplitPane, sync = syncHistSplitter;
  if(typeof ResizeObserver !== 'undefined') new ResizeObserver(sync).observe($('#listCol'));
  sync();
  sp.addEventListener('focus',sync);
  sp.addEventListener('keydown', e => {
    if(e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    const el = pane(), col = $('#listCol'); if(!el || !col) return;
    const total = col.getBoundingClientRect().width; if(!total) return;
    const bounds = histSplitBounds(el,total);
    const size = Math.min(bounds.max, Math.max(bounds.min, el.getBoundingClientRect().width + (e.key === 'ArrowRight' ? 10 : -10)));
    e.preventDefault();
    try{ localStorage.setItem(HIST_SPLIT_KEY,String(Math.min(60, Math.round(size / total * 100)))); }catch(e){}
    applySideSplit(); sync();
  });
  sp.addEventListener('mousedown', (e)=>{
    e.preventDefault();
    cancelAllSidePaneAnims();
    const start = e.clientX;
    const colRect = $('#listCol').getBoundingClientRect();
    // 拖动的是「当前显示的那个侧边面板」（所有侧边面板互斥，同一时刻只有一个可见）
    const visiblePane = histSplitPane() || $('#histPane');
    const size0 = visiblePane.getBoundingClientRect().width;
    sp.classList.add('drag');
    document.body.classList.add('col-resizing');
    const onMove = (ev)=>{
      let s = size0 + (ev.clientX - start);
      const total = colRect.width;
      const bounds = histSplitBounds(visiblePane,total), min = bounds.min, max = bounds.max;
      if(s < min) s = min;
      if(s > max) s = max;
      // 四个面板同步设置，保证切换时宽度一致（需求2）
      const f = `0 0 ${s}px`;
      ['#workPane','#collPane','#envPane','#histPane','#statsPane'].forEach(sel => { const el = $(sel); if(el) el.style.flex = f; });
      if(state.detailOpen && state.layout === 'vertical' && typeof syncDetailGeom === 'function') syncDetailGeom();
      sync();
    };
    const onUp = ()=>{
      sp.classList.remove('drag');
      document.body.classList.remove('col-resizing');
      document.removeEventListener('mousemove', onMove);
      document.removeEventListener('mouseup', onUp);
      window.removeEventListener('blur', onUp);
      // 折算为百分比持久化（两个面板同宽，取任意一个即可）
      const r = $('#listCol').getBoundingClientRect();
      const pr = visiblePane.getBoundingClientRect();
      try{ if(r.width>0) localStorage.setItem(HIST_SPLIT_KEY, String(Math.min(60, Math.max(8, Math.round(pr.width / r.width * 10000) / 100)))); }catch(e){}
      applySideSplit(); sync();
      if(state.detailOpen && state.layout === 'vertical' && typeof syncDetailGeom === 'function') syncDetailGeom();
    };
    document.addEventListener('mousemove', onMove);
    document.addEventListener('mouseup', onUp);
    window.addEventListener('blur', onUp);
  });
}

// ---------- 列表区 tab：调试(N) + 每个历史批次一个 tab ----------
// 选中态由 .active 决定（橙色下划线，见 CSS .listtabs .ltab.active）。
// 只有一个 tab 时点击也走同一条路径 —— 不会切换内容，但没有副作用。
function fmtBatchLabel(b){
  const d = new Date(b.startedAt || Date.now());
  const p = n => String(n).padStart(2, '0');
  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}
const TAB_CLOCK_SVG = qSvg('ic_history', '', 'width="12" height="12"');
const TAB_FILE_SVG = qSvg('ic_tab_file', '', 'width="12" height="12"');

let _listTabAnim = false;

// renderListTabs 重建 tab 条。
// 批次 tab **不是常驻的**：只有用户从历史列表里点开某个批次，它才会出现在「调试」右侧
// （见 state.openTabs）。关掉 tab 只是收起视图，不会删除历史数据。
let _ltLabelMaxWCache = 0, _ltLabelMaxWDpr = 0;
function renderListTabs(){
  // 按设备像素比缓存时间名探针宽度，避免每次重绘标签都插入临时 DOM 触发强制同步布局。
  const dpr = window.devicePixelRatio || 1;
  if(!_ltLabelMaxWCache || _ltLabelMaxWDpr !== dpr){
    try{
      const probe = document.createElement('span');
      const labFont = 13;
      probe.style.cssText = 'position:absolute;visibility:hidden;white-space:nowrap;left:-9999px;font-weight:400;font-size:' + labFont + 'px';
      probe.textContent = '00-00 00:00:00';
      document.body.appendChild(probe);
      _ltLabelMaxWCache = Math.ceil(probe.getBoundingClientRect().width);
      _ltLabelMaxWDpr = dpr;
      probe.remove();
    }catch(e){}
  }
  const _ltLabelMaxW = _ltLabelMaxWCache;
  const _cap = (it) => (!it || it.live || !_ltLabelMaxW) ? '' : (' style="max-width:' + _ltLabelMaxW + 'px"'); // ssot-allow: 动态测宽截断上限
  // ：批次标签名过长由 CSS 截断为 `...`（最长 = 时间名宽度，见 .lt-label 规则）；
  // 每个 `.ltab` 模板已带 full-name 的 `title`，悬停即可看全名，不额外占宽度。
  const box = $('#listTabs');
  if(!box) return;
  // 历史被清空/批次被删后，同步剔除已失效的 tab（收藏是虚拟批次，不受批次表影响）
  // ⚠ 懒加载闸门：批次还没拉回来时不能筛 —— 否则上次开着的历史 tab
  // 会被当成「批次已删」永久剔掉（本函数最后会 saveOpenTabs 落盘）。
  if(histState.loaded){
    state.openTabs = (state.openTabs || []).filter(id =>
      isFileTabId(id) ? !!fileTabById(id)
        : (isFavTabId(id) ? !!favFolderByTabId(id) : (histState.batches || []).some(b => b.id === id)));
  } else {
    // 历史还没拉回来时无法判断批次是否已删，但收藏夹与文件标签是本地状态 ——
    // 夹/标签被删了页签就该立刻消失，未加载的历史批次 tab 则必须原样留着。
    state.openTabs = (state.openTabs || []).filter(id =>
      isFileTabId(id) ? !!fileTabById(id)
        : (!isFavTabId(id) || !!favFolderByTabId(id)));
  }
  // 批次被删除 / 文件标签被关掉后，别把它的详情记忆留在表里（否则会一直挂着旧 id）。
  if(state.detailMem){
    const _keepMemo = new Set((state.openTabs || []).map(_id => 'batch:' + _id));
    _keepMemo.add('live');
    Object.keys(state.detailMem).forEach(_k => { if(!_keepMemo.has(_k)) delete state.detailMem[_k]; });
  }
  if(String(state.listTab || '').indexOf('batch:') === 0
     && state.openTabs.indexOf(String(state.listTab).slice(6)) < 0){
    state.listTab = 'live';
  }

  // 标签数与列表实际显示条数保持一致（口径见 updateLiveTabLabel）
  const items = [{ key:'live', label:QI18N.t('fv.debug_tab', { n: liveTabCount() }), title:QI18N.t('hw.cur_debug_tip'), live:true }];
  // 收藏夹与历史批次按 state.openTabs 的既有顺序一起排：每个收藏夹一个虚拟批次页签，
  // 标签里带条数，与历史批次同一套观感。
  state.openTabs.forEach(id => {
    if(isFileTabId(id)){
      const t = fileTabById(id);
      if(!t) return;
      items.push({ key:'batch:' + t.id, label:t.name || t.path || t.id, file:true });
      return;
    }
    if(isFavTabId(id)){
      const fo = favFolderByTabId(id);
      if(!fo) return;
      items.push({ key:'batch:' + id, label:`${fo.name}(${favFlows(fo.id).length})`,
        title:QI18N.t('hw.fav_session_tip', { name: fo.name }), fav:true });
      return;
    }
    const b = (histState.batches || []).find(x => x.id === id);
    // 时间不塞进 title（内容值不许挂 title），改为标签内的可见小字
    if(b) items.push({ key:'batch:' + b.id, label:histBatchName(b),
      time:fmtBatchLabel(b), count:b.count });
  });

  const restTabs = (window.QRest && typeof window.QRest.getTabs === 'function') ? window.QRest.getTabs() : [];
  restTabs.forEach(rt => items.push(rt));

  // 重绘前量下旧激活页签：新页签落位后滑块从旧位置滑过去，而不是凭空跳。
  const _prevTabEl = box.querySelector('.ltab.active');
  const _prevTabKey = _prevTabEl ? _prevTabEl.dataset.key : null;
  const _prevTabRect = _prevTabEl ? { x: _prevTabEl.offsetLeft, y: _prevTabEl.offsetTop, w: _prevTabEl.offsetWidth, h: _prevTabEl.offsetHeight } : null;
  const _hadTabs = !!box.__tabsReady;
  const _oldTabKeys = _hadTabs ? new Set(Array.from(box.querySelectorAll('.ltab')).map(el => el.dataset.key)) : null;
  box.querySelectorAll('.ltab, .rest-tab-add, .rest-env-switch').forEach(el => el.remove());
  box.insertAdjacentHTML('afterbegin', items.map(it =>
    `<div class="ltab${state.listTab === it.key ? ' active' : ''}${it.rest ? ' rest-ltab' : ''}" data-key="${esc(it.key)}">` +
      (it.rest
        ? (it.badge ? `<span class="rest-lt-method m-${esc(String(it.badge).toLowerCase())}">${esc(it.badge)}</span>` : `<span class="lt-ico">${it.ico || ''}</span>`)
        : (it.live ? '' : `<span class="lt-ico">${it.fav ? TAB_STAR_SVG : (it.file ? TAB_FILE_SVG : TAB_CLOCK_SVG)}</span>`)) +
      `<span class="lt-label"${_cap(it)}>${esc(it.label)}</span>` +
      (it.kind === 'ws' && it.wsStatus ? `<span class="ws-tab-dot st-${esc(it.wsStatus)}" aria-hidden="true"></span>` : '') +
      (it.kind === 'ws' && it.unread > 0 ? `<span class="ws-tab-unread">${it.unread > 99 ? '99+' : it.unread}</span>` : '') +
      (it.dirty ? '<span class="rest-lt-dirty" aria-label="' + esc(QI18N.t('fa.unsaved_label')) + '"></span>' : '') +
      (it.time && it.time !== it.label ? `<span class="lt-time">${esc(it.time)}</span>` : '') +
      (it.live ? '' : `<span class="lt-x" data-close="1" data-tip="${esc(QI18N.t('hw.close_tab'))}">${qSvg('ic_close')}</span>`) +
    `</div>`
  ).join('') +
  `<button class="rest-tab-add" id="btnNewApiTab" type="button" data-tip="${esc(window.QPLAT && QPLAT.formatShortcutText ? QPLAT.formatShortcutText(QI18N.t('hw.new_api_tab')) : QI18N.t('hw.new_api_tab'))}">+</button>` +
  (/^(api|ws|coll|env):/.test(String(state.listTab || '')) ? `<div class="rest-env-switch" id="restEnvSwitch"></div>` : ''));

  box.querySelectorAll('.ltab').forEach(el => {
    el.onclick = () => setActiveListTab(el.dataset.key, true);
    el.oncontextmenu = (e) => {
      e.preventDefault(); e.stopPropagation();
      if(/^(api|ws|coll|env):/.test(el.dataset.key) && window.QRest && typeof window.QRest.openTabMenu === 'function'){
        window.QRest.openTabMenu(el.dataset.key, e.clientX, e.clientY, el);
        return;
      }
      openTabMenu(el.dataset.key, e.clientX, e.clientY);
    };
    const x = el.querySelector('.lt-x');
    if(x) x.onclick = (e) => { e.stopPropagation(); closeListTab(el.dataset.key); };
  });
  if(window.QRest && typeof window.QRest.bindTabBarExtras === 'function') window.QRest.bindTabBarExtras();
  box.__tabsReady = true;
  if(_oldTabKeys && !window.__qingLangSwitching && !isMotionReduced()){
    box.querySelectorAll('.ltab').forEach(el => {
      if(el.dataset.key !== 'live' && !_oldTabKeys.has(el.dataset.key)){
        el.classList.add('ltab-enter');
        const done = () => el.classList.remove('ltab-enter');
        el.addEventListener('animationend', done, { once: true });
        setTimeout(done, 240);
      }
    });
  }
  syncTabIndicator(box, { variant:'list', activeSel:'.ltab.active', keyAttr:'data-key', prevKey:_prevTabKey, prevRect:_prevTabRect, animate:!!_listTabAnim });
  saveOpenTabs();   // 需求1：tab 顺序/开关落盘（启动只恢复顺序，仍落「调试」）
}

// 关闭一个批次 tab：从 openTabs 移除；若关的是当前 tab，切到相邻/调试
function closeListTab(key){
  if(/^(api|ws|coll|env):/.test(String(key))){
    if(window.QRest && typeof window.QRest.closeTab === 'function') window.QRest.closeTab(key);
    return;
  }
  const isBatch = String(key).indexOf('batch:') === 0;
  if(!isBatch) return;                       // 「调试」tab 不可关闭
  const tabEl = Array.from(document.querySelectorAll('#listTabs .ltab')).find(el => el.dataset.key === key);
  if(tabEl && tabEl.classList.contains('ltab-leave')) return;
  if(tabEl && !isMotionReduced()){
    tabEl.classList.add('ltab-leave');
    let doneFlag = false;
    const finish = () => { if(doneFlag) return; doneFlag = true; _commitCloseListTab(key); };
    tabEl.addEventListener('animationend', finish, { once: true });
    setTimeout(finish, 160);
    return;
  }
  _commitCloseListTab(key);
}
function _commitCloseListTab(key){
  const id = String(key).slice(6);
  if(isFileTabId(id)){
    fileTabs.delete(id);
    saveFileTabs();
    fetch(CORE + '/api/import/tab/' + encodeURIComponent(id), { method:'DELETE', headers:{'Content-Type':'application/json'} }).catch(()=>{});
  }
  const i = state.openTabs.indexOf(id);
  if(i >= 0) state.openTabs.splice(i, 1);
  if(state.listTab === key){
    const nextId = state.openTabs[i] || state.openTabs[i - 1];
    setActiveListTab(nextId ? 'batch:' + nextId : 'live');
  } else {
    renderListTabs();
  }
  // 需求1：关掉的 tab 不再留着条件。必须排在 setActiveListTab **之后** ——
  // 切走时会把当前 tab 的条件写回存档，先删后切等于白删。
  if(state.detailMem) delete state.detailMem[key];
  if(state.findByTab) delete state.findByTab[key];
}

// 从历史列表点开一个批次 → 加入 tab（若尚未打开）并切过去
function openBatchTab(id){
  if(!id) return;
  if(!(histState.batches || []).some(b => b.id === id)) return;
  state.openTabs = state.openTabs || [];
  if(state.openTabs.indexOf(id) < 0) state.openTabs.push(id);
  setActiveListTab('batch:' + id);
  ensureBatchFlows(id);   // 点开才拉明细
}

// 见 SPEC/ref §10
// qing 的「Tab」= **列表标签**（调试 / 我的收藏 / 各历史批次）。标签顺序**以 DOM 为准**（与 renderListTabs 同序）。
function listTabKeys(){
  return Array.from(document.querySelectorAll('#listTabs .ltab')).map(el => el.dataset.key).filter(Boolean);
}
function listTabByIndex(i){
  const keys = listTabKeys();
  if(!keys.length) return;
  const k = (i < 0) ? keys[keys.length - 1] : keys[Math.max(0, Math.min(i, keys.length - 1))];
  if(k && k !== state.listTab) setActiveListTab(k);
}
function listTabStep(d){
  const keys = listTabKeys();
  if(!keys.length) return;
  let i = keys.indexOf(state.listTab);
  if(i < 0) i = 0;
  const j = Math.max(0, Math.min(i + d, keys.length - 1));
  if(keys[j] !== state.listTab) setActiveListTab(keys[j]);
}
function listTabBack(){
  const k = state._prevListTab;
  if(k && k !== state.listTab) setActiveListTab(k);
}
