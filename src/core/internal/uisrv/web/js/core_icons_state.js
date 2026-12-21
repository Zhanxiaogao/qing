// ============================================================
// qing — 可交互原型
// 数据源优先级：Go 内核 API → 失败则回退到内置模拟数据
// ============================================================

// 内嵌模式下，UI 由内核同源提供（同一端口），使用相对路径即可，无需跨域。
// 独立调试模式（file:// 或独立 http 服务）时回退到内核固定地址。
const CORE = (location.protocol === 'http:' && location.port && location.port !== '8080')
  ? location.origin
  : 'http://127.0.0.1:9001';

// 启动分段计时（boot instrumentation）：纯只读打点，绝不影响启动流程。
// __T0 = 脚本解析到此处的时间原点；bootMark(k) 记录相对 __T0 的毫秒。
// bootFlush 把 marks 上报内核 /api/boot-mark（fire-and-forget，绝不阻塞、绝不抛错）。
const __T0 = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
window.__boot = { t0: __T0, marks: {} };
function bootMark(k){ try{ window.__boot.marks[k] = Math.round(((typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now()) - __T0); }catch(e){} }
function bootFlush(){ try{ fetch(CORE + '/api/boot-mark', {method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({tag:'web', marks: window.__boot.marks}), keepalive:true}).catch(function(){}); }catch(e){} }
bootMark('scriptStart');
// ---------- 图标系统（外置 SVG Sprite）----------
// 全站图标统一由 assets/icons/*.svg 构建合成单一 SVG Sprite（/web/icons/sprite.svg），
// 由服务端 versionHTML 注入带内容哈希的 URL 到 <meta name="qing-icon-sprite">。
const QING_ICON_SPRITE = (function(){
  try{
    const m = document.querySelector('meta[name="qing-icon-sprite"]');
    const v = m && m.getAttribute('content');
    if(v) return v;
  }catch(e){}
  return '/web/icons/sprite.svg';
})();
function qIconHref(name){
  return name ? (QING_ICON_SPRITE + '#' + name) : '';
}
// 按 glyph 名生成 <use> 片段（供已有 <svg viewBox="0 0 24 24"> 容器内使用，如 flow_columns.js）
function qIcon(name, extra){
  if(!name) return '';
  return `<use href="${qIconHref(name)}"${extra || ''}/>`;
}
// 全站统一 SVG 渲染入口（24x24 viewBox / fill="currentColor" / 外链单文件 Sprite 强缓存）
function qSvg(name, cls, extra){
  if(!name) return '';
  const c = (cls === undefined ? 'qi' : cls);
  const ca = c ? ` class="${c}"` : '';
  const ex = extra ? (' ' + String(extra).trim()) : '';
  return `<svg${ca} viewBox="0 0 24 24" fill="currentColor"${ex}><use href="${qIconHref(name)}"/></svg>`;
}
// 动态切换已有 <svg> 或 <use> 元素的图标（替代旧的 path.setAttribute('d', ...)）
function qSetIcon(el, name){
  if(!el || !name) return;
  const useEl = (el.tagName && el.tagName.toLowerCase() === 'use') ? el : (el.querySelector ? el.querySelector('use') : null);
  if(useEl) useEl.setAttribute('href', qIconHref(name));
}
window.QING_ICON_SPRITE = QING_ICON_SPRITE;
window.qIconHref = qIconHref;
window.qIcon = qIcon;
window.qSvg = qSvg;
window.qSetIcon = qSetIcon;
// 首帧已画（boot 遮罩已在 DOM、下一帧即上屏）→ 立即上报 firstPaint，
// 让 Go 侧此刻才关掉启动 splash —— splash 与页面遮罩无缝交接，不露空底。
try{ requestAnimationFrame(function(){ try{ bootMark('firstPaint'); bootFlush(); }catch(e){} }); }catch(e){}

// 独立设置窗口模式：Go 侧创建的第二个窗口加载 /settings（复用本页）。
// 该模式下只初始化设置面板，主界面逻辑（列表 / SSE / 快捷键 / 历史批次）全部跳过，
// 避免两个窗口各自跑一套流量逻辑。详见 initSettingsWindow。
const SETTINGS_WIN = location.pathname.replace(/\/+$/, '') === '/settings';

// 独立重写窗口模式：Go 侧第二个窗口加载 /rewrite（复用本页）。
// 该模式下只初始化规则编辑器，主界面逻辑全部跳过。详见 initRewriteWindow。
const REWRITE_WIN = location.pathname.replace(/\/+$/, '') === '/rewrite';
// 独立「重写详情」窗口：?id=<ruleId> 交接；空 id = 新建意图。
const REWRITE_EDIT_WIN = location.pathname.replace(/\/+$/, '') === '/rewriteedit';
const REWRITE_EDIT_ID = (()=>{ try{ return new URLSearchParams(location.search).get('id') || ''; }catch(e){ return ''; } })();
// 独立「变量助手」窗口：?sid=<sessionId> 关联对应重写详情窗。
const DYN_ASSIST_WIN = location.pathname.replace(/\/+$/, '') === '/dynassist';
const DYN_ASSIST_SID = (()=>{ try{ return new URLSearchParams(location.search).get('sid') || ''; }catch(e){ return ''; } })();
// 独立「修改助手」窗口：?sid=<sessionId> 关联对应重写详情窗。
const MOD_ASSIST_WIN = location.pathname.replace(/\/+$/, '') === '/modassist';
const MOD_ASSIST_SID = (()=>{ try{ return new URLSearchParams(location.search).get('sid') || ''; }catch(e){ return ''; } })();
const RE_DRAFT_KEY = (k)=> 'qing.rewrite.draft.' + (k || 'new');
const RE_PRESET_FOLDER_KEY = 'qing.rewrite.presetFolder';
const RE_PRESET_NEW_KEY = 'qing.rewrite.presetNew';

// 独立会话详情窗口模式：Go 侧第二个窗口加载 /detail（复用本页）。
// 该模式下面板铺满整个窗口，跟随 localStorage 里的选中会话（主窗口写入）。
const DETAIL_WIN = location.pathname.replace(/\/+$/, '') === '/detail';
const AI_WIN = location.pathname.replace(/\/+$/, '') === '/ai';
const MCP_WIN_PAGE = location.pathname.replace(/\/+$/, '') === '/mcpwin';
const THROTTLE_WIN_PAGE = location.pathname.replace(/\/+$/, '') === '/throttlewin';

// SSL / 证书共享状态：必须在全窗口必载的 core_icons_state.js 声明，
// 避免 /ssl、/settings 等被 childlibs.go 裁剪 rules_filter_cert_proxy.js 的子窗报 ReferenceError。
let sslEnabled = true;    // SSL 自动解密当前状态，启动后由 /api/autodecrypt 或 /api/sslproxying 校准
let certInstalled = null; // null=未检测, true=已信任, false=未安装
let certVerified = false;
let certStore = '';
const HOSTS_WIN_PAGE = location.pathname.replace(/\/+$/, '') === '/hostswin';
const TOOL_WIN_KEYS = {
  '/terminal':     'terminal',
  '/codec':        'codec',
  '/devtools':     'devtools',
  '/ipquery':      'ipquery',
  '/curlopt':      'curlopt',
  '/reverseproxy': 'reverseproxy',
  '/shortcuts':    'shortcuts',
  '/grpc':         'grpc',
  '/protobuf':     'protobuf',
};
const TOOL_WIN_KIND = (() => {
  const p = location.pathname.replace(/\/+$/, '') || '/';
  return TOOL_WIN_KEYS[p] || '';
})();
const DETAIL_FLOW_KEY = 'qing.detail.flowId';
const DETAIL_REF_KEY = 'qing.detail.flowRef';

// 跨窗口同步信号键：设置窗口改完偏好写一下，主窗口靠 storage 事件收到通知。
const SYNC_KEY = 'qing.sync';


// 头部「表格 / 文本」视图偏好（全局持久化，重启保持）
const HDR_VIEW_KEY = 'qing.hdrview';
const DETAIL_TAB_HIDDEN_KEY = 'qing.detail.tabHidden';
const DETAIL_WRAP_KEY = 'qing.detail.wrap';
function loadDetailTabHidden(){
  const out = { req: new Set(), resp: new Set() };
  try{
    const raw = JSON.parse(localStorage.getItem(DETAIL_TAB_HIDDEN_KEY) || 'null');
    if(raw && typeof raw === 'object'){
      if(Array.isArray(raw.req)) raw.req.forEach(k => { if(typeof k === 'string' && k) out.req.add(k); });
      if(Array.isArray(raw.resp)) raw.resp.forEach(k => { if(typeof k === 'string' && k) out.resp.add(k); });
    }
  }catch(e){}
  return out;
}
function saveDetailTabHidden(){
  try{
    localStorage.setItem(DETAIL_TAB_HIDDEN_KEY, JSON.stringify({
      req: Array.from(state.reqTabHidden || []),
      resp: Array.from(state.respTabHidden || []),
    }));
  }catch(e){}
}
function loadDetailWrap(){
  const out = { req: false, resp: false };
  try{
    const raw = JSON.parse(localStorage.getItem(DETAIL_WRAP_KEY) || 'null');
    if(raw && typeof raw === 'object' && raw.v === 2){
      if(typeof raw.req === 'boolean') out.req = raw.req;
      if(typeof raw.resp === 'boolean') out.resp = raw.resp;
    }
  }catch(e){}
  return out;
}
function saveDetailWrap(){
  try{
    localStorage.setItem(DETAIL_WRAP_KEY, JSON.stringify({
      v: 2,
      req: !!state.reqWrapDet,
      resp: !!state.respWrapDet,
    }));
  }catch(e){}
}
const _initDetailTabHidden = loadDetailTabHidden();
const _initDetailWrap = loadDetailWrap();
function isSideWrapped(side){
  const key = side === 'req' ? 'reqWrapDet' : 'respWrapDet';
  if(typeof state[key] === 'boolean') return state[key];
  return !!state.wrapDet;
}

function hdrViewPref(){
  try{ return localStorage.getItem(HDR_VIEW_KEY) === 'text' ? 'text' : 'table'; }catch(e){ return 'table'; }
}
function saveHdrViewPref(v){
  try{ localStorage.setItem(HDR_VIEW_KEY, v === 'text' ? 'text' : 'table'); }catch(e){}
}

const state = {
  flows: [],
  rules: [],
  selectedId: null,
  detailOpen: false,      // 需求2：会话详情浮窗是否展开（双击行打开，X/Esc 关闭）
  // ---- 双面板独立子标签状态（请求面板 / 响应面板）----
  reqTab: 'overview',     // overview | raw | headers | body | cookies
  respTab: 'body',        // raw | headers | body
  reqTabPref: 'overview', // 用户主动选中的请求页签偏好（临时兜底不覆写）
  respTabPref: 'body',    // 用户主动选中的响应页签偏好（临时兜底不覆写）
  layout: 'horizontal',   // horizontal | vertical（布局模式；j版起仅影响会话详情）
  detSplit: 0.5,          // 请求面板占比（0-1），用于拖拽分隔条
  splitHorizontal: 58,    // （旧字段，主分隔条已隐藏；保留仅为兼容旧配置）
  splitVertical: 52,
  detailW: 40,            // j版：详情浮窗宽度占主区百分比（默认 2/5）
  detailH: 40,            // j版：垂直布局下详情浮窗高度占比（默认 2/5）
  listTab: 'flows',       // j版：会话区子标签 flows | history
  filter: { host:'', method:'', status:'', keyword:'' },
  coreOnline: false,
  // 响应区多视图状态（本轮 UI 优化）
  respSub: 'body',        // body | headers | raw（保留兼容）
  respView: 'json',       // json | raw | hex
  respRawView: 'text',    // 响应「原始」子视图：text | hex（与响应体独立）
  reqWrapDet: _initDetailWrap.req,       // 请求侧自动折行
  respWrapDet: _initDetailWrap.resp,     // 响应侧自动折行
  wrapDet: _initDetailWrap.resp,         // 兼容字段：最近一次切换的折行状态
  _detailCache: null,     // 当前详情完整对象（供视图切换复用）
  // ---- 请求区多视图状态（本轮）----
  reqSub: 'overview',     // overview | raw | headers | body | cookies（保留兼容）
  reqBodyView: 'text',      // multiparts | urlencode | text | hex（实际可用集合见 reqBodyTabs）
  reqRawView: 'text',       // 「原始」子视图：text | hex
  reqSubViewPrefs: { raw:'text', json:'json', form:'urlencode', image:'image', previewText:'text', previewMedia:'preview', decoded:'decoded', binary:'hex', text:'text' },
  respSubViewPrefs: { raw:'text', json:'json', form:'urlencode', image:'image', previewText:'raw', previewMedia:'preview', decoded:'decoded', binary:'hex', text:'text' },
  // 见 SPEC/ref §10
  reqHdrView: hdrViewPref(),
  respHdrView: hdrViewPref(),      // table | text（表格视图 / 文本视图）
  reqHdrSorted: false,      // 表格视图 ⇅：请求头是否按名称排序
  formSorted: false,        // Urlencode 表单区 ⇅：是否按参数名排序
  reBodyWrap: true,         // 重写「响应体」编辑器：自动换行默认开启
  reqHdrWrap: false,        // 文本视图 ⇅：是否自动换行
  reqHdrFind: '',           // 文本视图 🔍：查找串（空=未开启查找）
  reqHdrFindOpen: false,    // 文本视图查找框是否展开
  // ：头表内嵌查找与详情其它查找同一套控件（Aa / .* / ↑↓ / 计数）
  reqHdrFindCs: false, reqHdrFindRe: false, reqHdrFindCur: 0,
  respHdrFindCs: false, respHdrFindRe: false, respHdrFindCur: 0,
  // ---- 视图内搜索（Text/Hex）----
  reqFindOpen: false,       // 搜索条是否展开
  reqFindQ: '',             // 查询串
  reqFindCs: false,         // 区分大小写
  reqFindRe: false,         // 正则表达式（.*）
  reqFindCur: 0,            // 当前命中序号（0 基）
  // ---- 详情操作栏----
  reqFindOnly: false,       // 请求栏临时「只放查找条」：该页签本无可操作项时按 Ctrl+F 打开
  respFindOpen: false,      // 响应侧查找条
  respFindQ: '',
  respFindCs: false,
  respFindRe: false,
  respFindCur: 0,
  // ---- 列表区：资源类型筛选 + 结构化搜索 + tab ----
  // kind 保留但不再由界面写入（停在 all），只作旧引用的兼容位。
  qf: { proto: new Set(), mime: new Set(), status: new Set() },
  kind: 'all',              // 选中的资源类型（all/http/https/ws/sse/h1/h2/json/…/1xx~5xx）
  findRules: [],            // 结构化搜索条件：[{enabled, field, op, value, cs}]
  findOrMode: false,        // 「或」模式：多行条件任一命中即可；不持久化
  // 服务端全量搜索：命中集合由内核 /api/flows/search 给出，
  // 覆盖**未加载的旧会话**（列表行只是最近 800 条 Summary，搜不到头/体，见 SPEC §0 R1/R2）。
  // ids=null 表示「尚无服务端结果 / 无服务端规则」⇒ 不过滤。
  srvFind: { q:'', ids:null, total:0, scanned:0, fileScanned:0, truncated:false, pending:false, err:'', limit:0, budget:0, searchGen:0 },
  workRules: [],            // 工作台的筛选条件（与 findRules 分开；同一字段可多值，value 为数组=或）
  findRowsOpen: false,      // 搜索行是否展开（Ctrl+F）
  savedFilters: [],
  // 需求：当前选中的已保存条件（只高亮这一条；空 = 无选中）。
  // 存的是保存项的内存 id（不进 PUT 载荷、不持久化 —— 与「高亮不跨重启」一致）。
  activeSavedFilterId: '',
  listuiLoaded: false,      // B2-2/B2-3：列表视图配置是否已从内核读回（读回前不回写，免得用空值覆盖配置文件）
  listTab: 'live',          // 列表区 tab：'live'（调试）或 'batch:<批次id>'
  openTabs: [],             // 已打开的批次 tab（只在用户从历史列表里点开时才加入，内存态）
  findByTab: {},            // 每个列表 tab 各自的搜索条件
  detailMem: {},            // 每个列表 tab 各自的会话详情：{id, detailOpen, reqTab, respTab}；切 tab 时恢复
  // ---- 详情区右键菜单 ----
  detailMax: false,         // 详情最大化
  reqTabHidden: _initDetailTabHidden.req,  // 「自定义选项卡」里被取消勾选的请求侧标签
  respTabHidden: _initDetailTabHidden.resp, // 同上（响应侧）
  // ---- 会话列表多选（本轮）----
  selectedIds: new Set(), // 多选集合（含 selectedId）
  selAnchor: null,        // shift 区间选择的锚点 id
  selDimmed: false,       // 选中行是否已失焦（点击列表外任意区域/输入聚焦/窗口失焦时降为高亮+淡化）
  lastArea: 'list',       // 最后一次交互区域：list | detail（用于 Ctrl+A 判定）
};

// ---------- 统一请求层（主窗与各子窗共用） ----------
// 写请求必须自带 Content-Type: application/json —— 内核 csrfGuard 只认这个头，
// 而浏览器不会替无 body 或字符串 body 的 fetch 自动补，漏一次就是 415。
// /qing/* 是手机端推送通道，不走浏览器写接口，故豁免。
function coreFetch(path, opts){
  const base = (typeof CORE === 'string') ? CORE : '';
  const url = /^https?:/i.test(path) ? path : (base + path);
  const o = Object.assign({}, opts || {});
  const method = String(o.method || 'GET').toUpperCase();
  const isWrite = method === 'POST' || method === 'PUT' || method === 'DELETE' || method === 'PATCH';
  const isForm = (typeof FormData !== 'undefined') && (o.body instanceof FormData);
  if(isWrite && !isForm && !/\/qing\//.test(path)){
    const h = Object.assign({}, o.headers || {});
    // 显式设过就不覆盖（大小写不敏感）。
    if(!Object.keys(h).some(k => k.toLowerCase() === 'content-type')){
      h['Content-Type'] = 'application/json';
    }
    o.headers = h;
  }
  // fetch 只在网络层失败（连接拒绝 / DNS / 断网）时抛 TypeError。
  // 归一化成带 isNetworkError 的 Error，上层才能把「内核未连接」与业务错误分开提示。
  return fetch(url, o).catch(err => {
    const e = new Error(t('common.core_offline'));
    e.isNetworkError = true;
    e.cause = err;
    throw e;
  });
}

// coreRequestJson 解析 JSON 响应：
// - 网络级失败 → 抛 isNetworkError（文案「内核未连接」）；
// - HTTP 非 2xx → 抛带 status 的 Error，消息优先取后端的 error/message。
//   这类是业务错误，绝不能标成 isNetworkError —— 否则界面会谎报「内核未连接」。
async function coreRequestJson(path, opts){
  const r = await coreFetch(path, opts);
  // 先一次性读取文本，避免先 r.json() 消费掉流后再 r.text() 抛 body stream already read。
  let rawText = '';
  try{ rawText = await r.text(); }catch(e){}
  let parsed = null;
  if(rawText){
    try{ parsed = JSON.parse(rawText); }catch(e){}
  }
  if(!r.ok){
    let detail = '';
    if(parsed && typeof parsed === 'object') detail = parsed.error || parsed.message || '';
    if(!detail) detail = String(rawText || '').trim().slice(0, 200);
    const err = new Error(detail || ('HTTP ' + r.status));
    err.status = r.status;
    throw err;
  }
  return parsed;
}

// coreErrText 把 catch 到的异常转成一句用户可读文案。
function coreErrText(e){
  if(e && e.isNetworkError) return t('common.core_offline');
  if(e && e.message) return e.message;
  return String(e);
}

// ensureCoreOnline 轻量健康探测（2s 节流、失败静默）。
//
// 各独立子窗每次打开都是一个新页面，此前没有任何地方探测过内核 ⇒
// state.coreOnline 恒为 false，菜单项按「内核未连接」整片禁用。
// 主界面不调用它：主界面有自己的 probeOnline 自愈循环，在线标志与离线重连
// 是一套状态机（见 rules_rewrite_list.js probeOnline 的 _wasOffline 分支），
// 在这里改标志会绕过那条重连路径。
// 统一缓存 /api/health 下发的应用版本、仓库地址与运行环境，并同步设置页与关于弹窗版本号。
function syncAppMetaFromHealth(hj){
  if(!hj || typeof hj !== 'object') return;
  const meta = (window.__qingMeta && typeof window.__qingMeta === 'object') ? window.__qingMeta : {};
  if(typeof hj.version === 'string' && hj.version){
    window.QING_VERSION = hj.version;
    meta.version = hj.version;
  }
  if(typeof hj.repoUrl === 'string' && hj.repoUrl){
    window.__qingRepoUrl = hj.repoUrl;
    meta.repoUrl = hj.repoUrl;
  }
  if(typeof hj.releasesUrl === 'string' && hj.releasesUrl){
    window.__qingReleasesUrl = hj.releasesUrl;
    meta.releasesUrl = hj.releasesUrl;
  }
  if(typeof hj.issuesUrl === 'string' && hj.issuesUrl){
    window.__qingIssuesUrl = hj.issuesUrl;
    meta.issuesUrl = hj.issuesUrl;
  }
  if(typeof hj.deviceLabel === 'string' && hj.deviceLabel) meta.deviceLabel = hj.deviceLabel;
  if(typeof hj.goVersion === 'string' && hj.goVersion) meta.goVersion = hj.goVersion;
  if(typeof hj.license === 'string' && hj.license) meta.license = hj.license;
  window.__qingMeta = meta;
  if(meta.version){
    document.querySelectorAll('#setDrawer .set-about-ver').forEach(el => {
      if(el.textContent !== meta.version) el.textContent = meta.version;
    });
  }
  if(typeof renderAboutDialog === 'function' && document.getElementById('aboutVer')){
    renderAboutDialog();
  }
}

let _coreHealthAt = 0;
let _coreHealthReq = null;
function ensureCoreOnline(){
  if(_coreHealthReq) return _coreHealthReq;
  const now = Date.now();
  if(now - _coreHealthAt < 2000) return Promise.resolve(!!state.coreOnline);
  _coreHealthAt = now;
  _coreHealthReq = (async () => {
    try{
      const opt = { cache:'no-store' };
      // 内核假死（进程在但 accept 不返回）时不能把子窗启动卡住，2s 上限。
      if(typeof AbortSignal !== 'undefined' && typeof AbortSignal.timeout === 'function'){
        opt.signal = AbortSignal.timeout(2000);
      }
      const r = await fetch(CORE + '/api/health', opt);
      state.coreOnline = !!r.ok;
      if(r.ok){
        // 独立子窗借此同步原生文件对话框能力，避免在桌面壳子窗内误判为无原生对话框。
        const hj = await r.json().catch(() => null);
        if(hj && hj.os && window.QPLAT) QPLAT.setOS(hj.os);
        syncAppMetaFromHealth(hj);
        if(hj && typeof hj.nativeDialogs === 'boolean'){
          const nd = !!hj.nativeDialogs;
          if(nd !== !!window.__nativeDialogs){
            window.__nativeDialogs = nd;
            if(typeof refreshNativeDialogButtons === 'function') refreshNativeDialogButtons();
            if(typeof setAiSyncNativeDirButtons === 'function') setAiSyncNativeDirButtons();
          }
        }
      }
    }catch(e){
      state.coreOnline = false;
    }finally{
      _coreHealthReq = null;
    }
    return !!state.coreOnline;
  })();
  return _coreHealthReq;
}

// ---------- 工具 ----------
const $ = s => document.querySelector(s);
const esc = s => String(s ?? '').replace(/[&<>"]/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
const methodClass = m => ['GET','POST','PUT','DELETE','PATCH','OPTIONS','HEAD','CONNECT','TRACE'].includes(m) ? m : 'GET';
const statusClass = c => c >= 500 ? 's5' : c >= 400 ? 's4' : c >= 300 ? 's3' : 's2';
// ：按「整条会话」取状态码配色，而不是只看状态码数字。
// 断点中止（断连）后 statusCode=0 且 f.error 非空 ⇒ 必须显示灰色「无响应」，
// 不能落 statusClass(0) 的 s2（绿色）。其余情况与 statusClass 完全一致。
const statusClassFor = f => {
  const c = (f && f.statusCode) || 0;
  if(!c && f && f.error) return 's0';
  return statusClass(c);
};

// CONNECT/隧道为空心灰环；2xx 绿；3xx 蓝；4xx/5xx/失败 红；进行中 灰；带提示 琥珀橙。
function resultDot(f){
  let cls = 'rdot-wait', tip = t('flow.status_pending');
  if(f.method === 'CONNECT' || f.tunnel || f.scheme === 'socks5'){
    cls = 'rdot-tunnel'; tip = t('flow.status_tunnel');
  } else if(f.error){
    cls = 'rdot-err'; tip = f.error || t('flow.status_failed');
  } else {
    const c = f.statusCode || 0;
    if(c >= 200 && c < 300){ cls = 'rdot-ok'; tip = t('flow.status_ok', { code: c }); }
    else if(c >= 300 && c < 400){ cls = 'rdot-redir'; tip = t('flow.status_redir', { code: c }); }
    else if(c >= 400){ cls = 'rdot-err'; tip = t('flow.status_err', { code: c }); }
    else { tip = c ? t('flow.status_code', { code: c }) : t('flow.status_pending'); }
  }
  if(cls !== 'rdot-err' && f.notes && f.notes.length){ cls = 'rdot-warn'; tip = f.notes[0]; }
  return `<span class="rdot ${cls}" data-tip="${esc(tip)}" data-tip-always="1" aria-label="${esc(tip)}"></span>`;
}

/* ==================== QCore 通用纯工具原语真源（M7）====================
   统一收口 HTML 转义、剪贴板复制（含 execCommand 降级）、字节/耗时格式化与 Blob 下载；
 * 业务模块禁止再直调 navigator.clipboard.writeText / document.execCommand('copy') 或手写 HTML 转义链。 */

function qEsc(s){
  return String(s == null ? '' : s)
    .replace(/&/g, '&amp;') // ssot-allow: QCore 唯一 HTML 转义真源
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function _qCopyFallback(s){
  try{
    const ta = document.createElement('textarea');
    ta.value = s;
    ta.className = 're-copy-probe';
    ta.setAttribute('aria-hidden', 'true');
    document.body.appendChild(ta);
    ta.select();
    let ok = false;
    try{ ok = !!document.execCommand('copy'); } // ssot-allow: QCore 剪贴板降级真源
    finally { ta.remove(); }
    return ok;
  }catch(_e){
    return false;
  }
}

// _qCopyNative 通过内核接口写入系统剪贴板。
// WKWebView 等环境在异步 fetch 后会丢失用户手势，浏览器 Clipboard API 与 execCommand 均会失败，此处走原生通道兜底。
function _qCopyNative(s){
  if(typeof fetch !== 'function' || typeof CORE !== 'string') return Promise.resolve(false);
  return fetch(CORE + '/api/clipboard/text', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ text: s })
  }).then(
    function(r){ return !!(r && r.ok); },
    function(){ return false; }
  );
}

function qCopyText(text, opts){
  const s = String(text == null ? '' : text);
  const o = typeof opts === 'string' ? { okMsg: opts } : (opts && typeof opts === 'object' ? opts : {});
  const silent = !!o.silent;
  const okMsg = o.okMsg !== undefined ? o.okMsg : t('common.copied');
  const errMsg = o.errMsg !== undefined ? o.errMsg : t('common.copy_failed');
  const notify = function(msg){
    if(silent || !msg) return;
    if(typeof o.toastFn === 'function'){ o.toastFn(msg); return; }
    if(typeof toast === 'function') toast(msg);
  };
  const finish = function(ok){
    notify(ok ? okMsg : errMsg);
    return ok;
  };
  const fallback = function(){
    if(_qCopyFallback(s)) return Promise.resolve(finish(true));
    return _qCopyNative(s).then(function(ok){ return finish(ok); });
  };
  if(typeof navigator !== 'undefined' && navigator.clipboard && typeof navigator.clipboard.writeText === 'function'){ // ssot-allow: QCore 唯一剪贴板真源
    return navigator.clipboard.writeText(s).then( // ssot-allow: QCore 唯一剪贴板真源
      function(){ return finish(true); },
      fallback
    );
  }
  return fallback();
}

function qFmtBytes(n, opts){
  const o = opts && typeof opts === 'object' ? opts : {};
  const v = Number(n);
  if(!isFinite(v) || v <= 0) return o.empty !== undefined ? o.empty : '0 B';
  const sp = o.space === false ? '' : ' ';
  const d = typeof o.digits === 'number' ? o.digits : 1;
  if(v < 1024) return Math.round(v) + sp + 'B';
  if(v < 1024 * 1024) return (v / 1024).toFixed(d) + sp + 'KB';
  if(v < 1024 * 1024 * 1024) return (v / (1024 * 1024)).toFixed(d) + sp + 'MB';
  return (v / (1024 * 1024 * 1024)).toFixed(d) + sp + 'GB';
}

function qFmtDuration(ms, opts){
  const o = opts && typeof opts === 'object' ? opts : {};
  const v = Number(ms);
  if(!isFinite(v) || v < 0) return o.empty !== undefined ? o.empty : '-';
  if(v === 0) return o.zeroAsSubMs ? '<1ms' : '0ms';
  if(v < 1) return '<1ms';
  if(v < 1000) return Math.round(v) + 'ms';
  if(v < 60000) return (v / 1000).toFixed(2) + 's';
  const m = Math.floor(v / 60000);
  const s = ((v % 60000) / 1000).toFixed(1);
  return m + 'm ' + s + 's';
}

function qDownloadBlob(blobOrText, filename, mime){
  const blob = blobOrText instanceof Blob
    ? blobOrText
    : new Blob([String(blobOrText == null ? '' : blobOrText)], { type: mime || 'application/octet-stream' });
  const url = URL.createObjectURL(blob);
  try{
    const a = document.createElement('a');
    a.href = url;
    a.download = filename || 'download.bin';
    document.body.appendChild(a);
    a.click();
    a.remove();
  }finally{
    setTimeout(function(){ try{ URL.revokeObjectURL(url); }catch(_e){} }, 1000);
  }
}

window.QCore = {
  esc: qEsc,
  copyText: qCopyText,
  fmtBytes: qFmtBytes,
  fmtDuration: qFmtDuration,
  downloadBlob: qDownloadBlob
};
