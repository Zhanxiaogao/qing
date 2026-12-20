


// ---------- 状态码匹配（支持 2xx / 404） ----------
function statusMatch(code, pattern){
  if(!pattern) return true;
  if(/^\dxx$/.test(pattern)) return Math.floor(code/100) === +pattern[0];
  return String(code) === pattern;
}

// ---------- 渲染列表 ----------
// 性能核心：增量渲染。新流量只追加对应 DOM 行，绝不重建整个表格。
// PAGE_SIZE：首屏拉取 / 「载入更早」的分页大小（不再是显示上限）。
// MAX_STATE：前端内存中最多保留的会话数（兜底 3000，由配置 maxFlows 覆盖；0 = 不限制）。

const PAGE_SIZE = 800;
let MAX_STATE = 3000;

// applyConfigLimits：据配置 maxFlows 统一设置前端内存上限 MAX_STATE。
// 0 = 不限制 → Infinity；>0 = 该值；缺省 / 非法 → 保留当前兜底（3000）。
// 启动 / refreshUIFromServer / 设置抽屉三处共用同一份逻辑，避免再次漂移（D-MF-1）。
function applyConfigLimits(cfg){
  const mf = cfg && cfg.maxFlows;
  MAX_STATE = (mf === 0) ? Infinity : (mf > 0 ? mf : MAX_STATE);
}

// ---------- 列表列定义（支持右键自定义）----------
// 每个列：key 唯一标识；label 列名；width 可选宽度；val 取值函数；cls 单元格样式；
// group 所属分组（有分组则出现在子菜单，多选）；default 是否默认展示。
// 说明：需求要求"地址/时间/大小"为分组多选，故它们各自成组；其余为独立勾选项。
const COLUMNS = [
  // 绿=2xx 成功；黄=3xx 重定向 / CONNECT 隧道；红=4xx/5xx/失败；灰=进行中。
  { key:'result',   label:'',          width:28,  def:true,  cls:'cell-result', pinned:true, val:f=>resultDot(f) },
  { key:'id',       label:'ID',        width:81,  def:true,  cls:'cell-id',   sort:f=>numId(f.id), val:f=>String(numId(f.id)) },
  { key:'icon',     get label(){ return QI18N.t('fc.icon'); },      width:133,  def:true,  cls:'cell-ico',  val:f=>flowIcon(f) },
  { key:'name',     get label(){ return QI18N.t('col.name'); },      width:150, def:false, cls:'path',      sort:f=>flowName(f), val:f=>esc(flowName(f)) },
  { key:'path',     get label(){ return QI18N.t('fc.path'); },      width:220, def:false, cls:'path',      sort:f=>flowPath(f), val:f=>esc(flowPath(f)) },
  { key:'url',      label:'URL',       width:483, def:true,  cls:'path',      sort:f=>flowURL(f), val:f=>replayMark(f)+esc(flowURL(f)) },
  { key:'method',   get label(){ return QI18N.t('fl.find_method'); },      width:79,  def:true,  cls:'',          sort:f=>f.method||'', val:f=>`<span class="m ${methodClass(f.method)}">${esc(f.method)}</span>` },
  // ：断点「中止」改为断连后，服务端**没回任何状态码**（statusCode=0）。
  // 直接走 statusClass(0) 会落进 s2（绿色）—— 看起来像「请求成功」，与事实相反。
  // 所以「有错误且无状态码」时一律用灰色 s0（新增的「无响应」档）。
  { key:'status',   get label(){ return QI18N.t('fl.find_status'); },    width:67,  def:true,  cls:'',          sort:f=>f.statusCode||0, val:f=>`<span class="${statusClassFor(f)}">${f.statusCode||'—'}</span>` },
  { key:'protocol', get label(){ return QI18N.t('col.proto'); },      width:80,  def:false, cls:'',          sort:f=>f.protocol||'', val:f=>esc(f.protocol||'') },
  { key:'host',     get label(){ return QI18N.t('col.host'); },      width:160, def:false, cls:'',          sort:f=>f.host||'', val:f=>esc(f.host||'') },
  // 进行中：还没有时长，用占位符而不是 0ms
  { key:'duration', get label(){ return QI18N.t('fc.duration'); },      width:67,  def:true,  cls:'dur',       sort:f=>f.durationMs||0, val:f=>f.pending?'—':fmtDur(f.durationMs) },
  { key:'streamId', get label(){ return QI18N.t('fc.stream_id'); },      width:64,  def:false, cls:'cell-id',   sort:f=>f.streamId||0, val:f=>f.streamId||'' },
  { key:'connId',   get label(){ return QI18N.t('fc.conn_id'); },    width:72,  def:false, cls:'cell-id',   sort:f=>f.connId||0, val:f=>f.connId||'' },
  { key:'source',   get label(){ return QI18N.t('fc.source'); },    width:100, def:false, cls:'',          sort:f=>f.source||'', val:f=>esc(f.source||'') },
  // ：来源 = 这条请求是谁发出的（用户 / AI·本机 / AI·操控）
  { key:'origin',   get label(){ return QI18N.t('fc.origin'); },      width:104, def:false, cls:'cell-origin', sort:f=>flowOriginLabel(f), val:f=>flowOriginBadge(f) },
  { key:'proxy',    get label(){ return QI18N.t('fc.proxy'); },      width:80,  def:false, cls:'',          sort:f=>f.proxyProto||'', val:f=>esc(f.proxyProto||'') },
  { key:'interceptor', get label(){ return QI18N.t('fl.find_interceptor'); },  width:96,  def:false, cls:'cell-interceptor', sort:f=>(f.interceptors||[]).join(','), val:f=>flowInterceptors(f) },
  // 见 SPEC/ref §10
  // 本机 → 「本机 <IP>」、局域网设备 → 「手机 <IP>」。⚠ 与下面「设备型号」（UA 解析的机型）**语义不同**，两者并存。
  { key:'devLabel', get label(){ return QI18N.t('col.device'); }, width:120, def:false, cls:'', sort:f=>flowDevice(f), val:f=>esc(flowDevice(f)) },
  { key:'remark',   get label(){ return QI18N.t('fl.find_note'); },      width:160, def:false, cls:'',          sort:f=>f.remark||'', val:f=>esc(f.remark||'') },
  // 设备型号：后端从请求头 User-Agent 里「尽力」解析（协议本身没有该字段，抠不到就为空）
  { key:'device',   get label(){ return QI18N.t('fc.device_model'); },  width:110, def:false, cls:'',          sort:f=>f.clientModel||'', val:f=>esc(f.clientModel||'') },

  // 地址（分组多选）
  // （需求1）：没有真实上游 IP 的会话（进行中 / 未解密的 CONNECT）显示 "-"，
  // 不再把域名当 IP 展示（后端 openTunnelFlow 已不再拿 host 冒充 ServerIP）。
  { key:'serverIP',   get label(){ return QI18N.t('fc.server_ip'); },   group:'addr', width:112, def:true,  cls:'cell-ip', sort:f=>f.serverIP||'', val:f=>esc(f.serverIP||'-') },
  { key:'serverPort', get label(){ return QI18N.t('fc.server_port'); }, group:'addr', width:90,  def:false, cls:'cell-ip', sort:f=>f.serverPort||0, val:f=>f.serverPort||'' },
  { key:'clientIP',   get label(){ return QI18N.t('fc.client_ip'); },     group:'addr', width:120, def:false, cls:'cell-ip', sort:f=>f.clientIP||'', val:f=>esc(f.clientIP||'') },
  { key:'clientPort', get label(){ return QI18N.t('fc.client_port'); },   group:'addr', width:90,  def:false, cls:'cell-ip', sort:f=>f.clientPort||0, val:f=>f.clientPort||'' },

  // 时间（分组多选）
  { key:'reqStart',  get label(){ return QI18N.t('fc.req_start'); }, group:'time', width:130, def:true,  cls:'cell-time', sort:f=>f.reqStartMs||0, val:f=>fmtTimeB(f.reqStartMs) },
  { key:'reqEnd',    get label(){ return QI18N.t('fc.req_end'); }, group:'time', width:96,  def:false, cls:'cell-time', sort:f=>f.reqEndMs||0, val:f=>fmtTimeB(f.reqEndMs) },
  { key:'respStart', get label(){ return QI18N.t('fc.resp_start'); }, group:'time', width:110, def:false, cls:'cell-time', sort:f=>f.respStartMs||0, val:f=>fmtTimeB(f.respStartMs) },
  { key:'respEnd',   get label(){ return QI18N.t('fc.resp_end'); }, group:'time', width:110, def:false, cls:'cell-time', sort:f=>f.respEndMs||0, val:f=>fmtTimeB(f.respEndMs) },

  // 大小（分组多选）
  { key:'size',         get label(){ return QI18N.t('fc.size'); },       group:'size', width:140, def:true,  cls:'cell-size', sort:f=>flowTotalSize(f), val:f=>f.pending?'—':fmtSize(flowTotalSize(f)) },
  { key:'reqBodySize',  get label(){ return QI18N.t('fc.req_body_size'); }, group:'size', width:104, def:false, cls:'cell-size', sort:f=>f.reqBodySize||f.reqSize||0, val:f=>fmtSize(f.reqBodySize||f.reqSize||0) },
  { key:'respBodySize', get label(){ return QI18N.t('fc.resp_body_size'); }, group:'size', width:104, def:false, cls:'cell-size', sort:f=>f.respBodySize||f.respSize||0, val:f=>fmtSize(f.respBodySize||f.respSize||0) },

  // 头部信息（可展示指定请求头/响应头的值；分组多选）
  { key:'hdrContentType', label:'Content-Type', group:'header', width:160, def:false, cls:'', sort:f=>headerVal(f.respHeaders,'content-type')||headerVal(f.reqHeaders,'content-type')||f.respContentType||f.reqContentType||'', val:f=>esc(headerVal(f.respHeaders,'content-type')||headerVal(f.reqHeaders,'content-type')||f.respContentType||f.reqContentType||'') },
  { key:'hdrHost',        label:'Host',         group:'header', width:160, def:false, cls:'', sort:f=>headerVal(f.reqHeaders,'host')||f.host||'', val:f=>esc(headerVal(f.reqHeaders,'host')||f.host||'') },
  { key:'hdrCookie',      label:'Cookie',       group:'header', width:200, def:false, cls:'', sort:f=>headerVal(f.reqHeaders,'cookie')||f.reqCookie||'', val:f=>esc(headerVal(f.reqHeaders,'cookie')||f.reqCookie||'') },
  { key:'hdrServer',      label:'Server',       group:'header', width:140, def:false, cls:'', sort:f=>headerVal(f.respHeaders,'server')||f.respServer||'', val:f=>esc(headerVal(f.respHeaders,'server')||f.respServer||'') },

  // appPackage（手机经 CMFA 自报）；展示名/图标口径与工作台「应用程序」分组完全同源（flowApp）。
  { key:'app',   get label(){ return QI18N.t('fc.app'); }, width:170, def:false, cls:'cell-app',
    sort:f=>flowApp(f).value||'', val:f=>flowAppCellHTML(f) },

  // 暂不支持（置灰显示）
  // ⇒ 本工具是 Windows 应用，**对齐即不提供**（是按要求隐藏，不是没做）。
  { key:'appId', get label(){ return QI18N.t('fc.app_id'); }, group:'unsupported', disabled:true, get note(){ return QI18N.t('fc.app_id_win_note'); } },
];

// 当前展示的列 key 集合（默认取各列 def）
const colState = {
  visible: new Set(COLUMNS.filter(c=>c.def).map(c=>c.key)),
  order: [],    // R4-a/B1：用户拖出来的列序（key 数组）；空 = 按 COLUMNS 原顺序
  widths: {},  // 用户拖拽后的列宽覆盖：key -> px
};

// 排序状态（需求2）：默认按 id 倒序（新在前）
const sortState = { key: 'id', dir: 'desc' };

const REQ_ICONS = {
  'binary': qIcon('ic_editor_binary', ' fill="currentColor"'),
  'certificate': qIcon('ic_editor_certificate', ' fill="currentColor"'),
  'chat': qIcon('ic_editor_chat', ' fill="currentColor"'),
  'css': qIcon('ic_editor_css', ' fill="currentColor"'),
  'event': qIcon('ic_editor_event', ' fill="currentColor"'),
  'image': qIcon('ic_editor_image', ' fill="currentColor"'),
  'js': qIcon('ic_editor_js', ' fill="currentColor"'),
  'json': qIcon('ic_editor_json', ' fill="currentColor"'),
  'link': qIcon('ic_state_link_on', ' fill="currentColor"'),
  'locked': qIcon('ic_editor_locked', ' fill="currentColor"'),
  'music': qIcon('ic_editor_music', ' fill="currentColor"'),
  'protobuf': qIcon('ic_file_protobuf', ' fill="currentColor"'),
  'raw': qIcon('ic_editor_raw', ' fill="currentColor"'),
  'unknown': qIcon('ic_editor_unknown', ' fill="currentColor"'),
  'video': qIcon('ic_editor_video', ' fill="currentColor"'),
  'web': qIcon('ic_editor_web', ' fill="currentColor"'),
  'xml': qIcon('ic_editor_xml', ' fill="currentColor"'),
  'zero': qIcon('ic_editor_zero', ' fill="currentColor"'),
  'zip': qIcon('ic_editor_zip', ' fill="currentColor"'),
  'state_breakpoint': qIcon('ic_capture_breakpoint', ' fill="currentColor"'),
  'state_mirror': qIcon('ic_capture_mirror', ' fill="currentColor"'),
  'state_rewrite': qIcon('ic_capture_rewrite', ' fill="currentColor"'),
  'state_script': qIcon('ic_capture_script', ' fill="currentColor"'),
};

// 图标：按官方文档语义选择（未解密/进行中/内容类型/证书/WS/SSE/空/未知）
function reqIcon(name, title, cls){
  const inner = REQ_ICONS[name] || REQ_ICONS.unknown;
  return `<svg class="fico ${cls||''}" viewBox="0 0 24 24" fill="currentColor" width="15" height="15" title="${esc(title||'')}" aria-label="${esc(title||'')}">${inner}</svg>`;
}
function flowIcon(f){
  const ct = (f.respContentType||'').toLowerCase();
  // 1) 隧道/未解密：CONNECT 或 SSL 绕行（无解密明文）
  if(f.method === 'CONNECT' || f.tunnel || f.scheme === 'socks5'){
    return reqIcon('locked', QI18N.t('fc.ico_locked'), 'ico-locked');
  }
  // 2) 进行中：尚未收到响应
  if(f.pending || (f.statusCode == null && !f.error)){
    return reqIcon('link', QI18N.t('flow.status_pending'), 'ico-pending');
  }
  // 3) 证书请求
  if(ct.includes('application/x-x509') || ct.includes('application/pkix') || ct.includes('application/pkcs')){
    return reqIcon('certificate', QI18N.t('fc.ico_cert'), 'ico-cert');
  }
  // 4) WebSocket / SSE（ws 优先用后端标记 —— 摘要里没有 upgrade 头可查）
  if(f.isWebSocket) return reqIcon('chat', 'WebSocket', 'ico-ws');
  const upg = headerVal(f.reqHeaders, 'upgrade').toLowerCase();
  if(upg.includes('websocket') || ct.includes('websocket')) return reqIcon('chat', 'WebSocket', 'ico-ws');
  if(ct.includes('text/event-stream')) return reqIcon('event', 'SSE (Server-Sent Events)', 'ico-sse');
  // 5) 按内容类型
  if(ct.includes('json')) return reqIcon('json', 'JSON', 'ico-json');
  if(ct.includes('xml'))  return reqIcon('xml', 'XML', 'ico-xml');
  if(ct.includes('html') || ct.includes('xhtml')) return reqIcon('web', 'HTML', 'ico-html');
  if(ct.includes('javascript')||ct.includes('ecmascript')) return reqIcon('js', 'JavaScript', 'ico-js');
  if(ct.includes('css'))   return reqIcon('css', 'CSS', 'ico-css');
  if(ct.includes('image') || ct.includes('svg')) return reqIcon('image', QI18N.t('fl.mime_image'), 'ico-image');
  if(ct.includes('audio')) return reqIcon('music', QI18N.t('fc.ico_audio'), 'ico-audio');
  if(ct.includes('video')) return reqIcon('video', QI18N.t('fc.ico_video'), 'ico-video');
  if(ct.includes('zip')||ct.includes('gzip')||ct.includes('compressed')||ct.includes('tar')) return reqIcon('zip', QI18N.t('fc.ico_zip'), 'ico-zip');
  if(ct.includes('protobuf')||ct.includes('x-protobuf')) return reqIcon('protobuf', 'ProtoBuf', 'ico-pb');
  if(ct.includes('octet-stream')||ct.includes('binary')) return reqIcon('binary', QI18N.t('fc.ico_bin'), 'ico-bin');
  // 6) 文本
  if(ct.startsWith('text/') || ct.includes('plain')) return reqIcon('raw', QI18N.t('fl.mime_text'), 'ico-raw');
  // 7) 未识别：空响应 / 非空响应
  const hasBody = (f.respSize||f.respBodySize||f.respBody||'').length || f.respSize || f.respBodySize;
  return hasBody ? reqIcon('unknown', QI18N.t('fc.ico_unknown'), 'ico-unknown')
                 : reqIcon('zero', QI18N.t('fc.ico_zero'), 'ico-zero');
}

// 时间格式化：HH:MM:SS.mmm
function fmtTime(ms){
  if(!ms) return '';
  const d = new Date(ms);
  const p = (n,l=2)=>String(n).padStart(l,'0');
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}.${p(d.getMilliseconds(),3)}`;
}
// 列表用时间格式（别名，保持调用清晰）
function fmtTimeB(ms){ return fmtTime(ms); }

// ---- 列取值辅助（对齐官方文档语义）----
// 数值 ID（去掉 f- 前缀）
function numId(id){
  if(typeof id === 'number') return id | 0;
  if(!id) return 0;
  const s = String(id);
  const start = (s.charCodeAt(0) === 102 && s.charCodeAt(1) === 45) ? 2 : 0;
  let n = 0;
  let digits = 0;
  for(let i = start; i < s.length; i++){
    const d = s.charCodeAt(i) - 48;
    if(d < 0 || d > 9) return parseInt(start ? s.slice(start) : s, 10) || 0;
    n = n * 10 + d;
    digits++;
  }
  return digits ? n : 0;
}
// 完整 URL（解码后，官方“URL”列）
function flowURL(f){ return f.url || ((f.scheme||'https')+'://'+(f.host||'')+(f.path||'')); }
// 客户端设备标签（工作台「设备」分组用）：优先用后端算好的 deviceName
// （本机 → 「本机 <IP>」，局域网设备 → 「手机 <IP>」）；旧历史数据没有该字段，
// 退回 clientIP 并给回环地址补上「本机」前缀，与后端口径保持一致。
// 注意：**本机也要带 IP** —— 只写「本机」会把 IP 丢掉。
// （批二）：设备**别名**只在展示层生效 ——
// flowDeviceRaw 给「真实设备名」（工作台分组值、筛选口径、别名键都用它），
// flowDevice 在它之上套一层用户设的别名（空则回落原名），凡是显示设备名的地方都走它。
function flowDeviceRaw(f){
  if(!f) return '本机'; // i18n-ignore: internal device key
  if(f.deviceName) return f.deviceName;
  const ip = f.clientIP || '';
  if(!ip) return '本机'; // i18n-ignore: internal device key
  return /^(127\.|::1$|0\.0\.0\.0$)/.test(ip) ? ('本机 ' + ip) : ip; // i18n-ignore: internal device key
}
function flowDeviceDisplay(raw){
  const s = String(raw || '').trim();
  if(!s) return QI18N.t('fc.local');
  const a = (typeof workAliasOf === 'function') ? workAliasOf(s) : '';
  if(a) return a;
  if(s === '本机') return QI18N.t('fc.local'); // i18n-ignore: internal device key
  if(s.indexOf('本机 ') === 0) return QI18N.t('fc.local_ip', { ip: s.slice(3) }); // i18n-ignore: internal device key
  if(s === '手机') return QI18N.t('fc.mobile'); // i18n-ignore: internal device key
  if(s.indexOf('手机 ') === 0) return QI18N.t('fc.mobile_ip', { ip: s.slice(3) }); // i18n-ignore: internal device key
  return s;
}
// ：请求来源（谁发出的）。空串 = 用户自己的流量（历史数据不带该字段）。
// 取值见后端 internal/proxy/ai_independent.go：ai-local（AI 自己发的）/ ai-driven（AI 操控设备）。
function flowOrigin(f){ return (f && f.origin) ? String(f.origin) : ''; }
function flowOriginKey(f){
  const o = flowOrigin(f);
  if(o === 'ai-local' || o === 'ai-driven') return o;
  return 'user';
}
function flowOriginLabelByKey(k){
  if(k === 'ai-local') return QI18N.t('fc.origin_ai_local');
  if(k === 'ai-driven') return QI18N.t('fc.origin_ai_driven');
  if(k === 'user' || k === '') return QI18N.t('fc.origin_user');
  return String(k);
}
function flowOriginLabel(f){
  return flowOriginLabelByKey(flowOriginKey(f));
}
function flowOriginBadge(f){
  const o = flowOrigin(f);
  const cls = o ? ' ai' : '';
  let out = '<span class="org-badge' + cls + '">' + flowOriginLabel(f) + '</span>';
  if(f && f.aiRuleHit) out += '<span class="org-badge hit" data-tip="' + esc(QI18N.t('fc.ai_rule_tip')) + '">' + esc(QI18N.t('fc.ai_rule')) + '</span>';
  return out;
}

function flowDevice(f){
  return flowDeviceDisplay(flowDeviceRaw(f));
}

// ---- 手机应用信息----
// 手机经 CMFA 把出口指到本机时，每条 CONNECT 会带 X-Qing-App-Package 头（后端已写进
// flow.appPackage）；应用名与图标由 CMFA 一次性推送到**代理端口**，后端缓存在内存里。
// 这里拉一份「包名 → 应用名」用于展示；**图标不在此表内**，按需走 /api/appicon?pkg= 懒加载。
// 为什么不把应用名由后端塞进 flow：qing 重启后缓存为空，前端每次渲染都重新查一次，
// 这样等 CMFA 重推到达后，**已经抓到的会话也能立刻显示应用名**，不必等新流量。
let APP_META = {};
let _appMetaIcons = new Set();
let _appMetaVer = 0;
let _appMetaServerRev = 0;
let _appMetaTimer = 0, _appMetaLastAt = 0;
// 图标加载态内存缓存（key -> { status: 'ok'|'miss', ver, url }），
// 避免列表增量刷新或短列表重绘时重复退回 is-fb 占位导致一闪一闪。
const _appIconState = new Map();
// 曾经 404 的手机包名集合：即使本地磁盘已有应用名，只要图标未到齐仍持续等待补刷。
const _missingPkgIcons = new Set();

function appIconKey(value, isPkg){
  return (isPkg ? 'p:' : 'n:') + String(value || '').trim();
}

window._onAppIconLoad = function(img){
  if(!img) return;
  const slot = img.parentElement;
  if(slot){
    slot.classList.remove('is-fb');
    const key = slot.dataset ? slot.dataset.icoKey : '';
    const isPkg = !!(slot.dataset && slot.dataset.icoPkg === '1');
    const val = slot.dataset ? slot.dataset.icoVal : '';
    if(key){
      _appIconState.set(key, { status: 'ok', ver: isPkg ? _appMetaVer : 0, url: img.getAttribute('src') || '' });
    }
    if(isPkg && val) _missingPkgIcons.delete(val);
  }
};

window._onAppIconErr = function(img){
  if(!img) return;
  const slot = img.parentElement;
  if(slot){
    slot.classList.add('is-fb');
    const key = slot.dataset ? slot.dataset.icoKey : '';
    const isPkg = !!(slot.dataset && slot.dataset.icoPkg === '1');
    const val = slot.dataset ? slot.dataset.icoVal : '';
    if(key){
      _appIconState.set(key, { status: 'miss', ver: isPkg ? _appMetaVer : 0, url: img.getAttribute('src') || '' });
    }
    if(isPkg && val){
      _missingPkgIcons.add(val);
      scheduleAppMetaRefresh(false);
    }
  }
  img.remove();
};

// 原地热更新手机应用名与图标槽位：只动确实有新图标或名称变更的节点，
// 避免调用整表 renderList() 重建 DOM 引起所有行图标集体闪烁。
function refreshAppIconSlotsInPlace(){
  const slots = document.querySelectorAll('.ci-islot[data-ico-pkg="1"], .wi-islot[data-ico-pkg="1"]');
  for(let i = 0; i < slots.length; i++){
    const slot = slots[i];
    const pkg = slot.dataset ? slot.dataset.icoVal : '';
    if(!pkg) continue;
    const key = appIconKey(pkg, true);
    const url = appIconURL(pkg, true);
    const imgCls = (slot.dataset && slot.dataset.icoImg) || (slot.classList.contains('wi-islot') ? 'wi-ico' : 'ci-ico');
    const td = slot.closest ? slot.closest('td.cell-app') : null;
    if(td){
      const labelEl = slot.nextElementSibling;
      const newLabel = APP_META[pkg] || pkg;
      if(labelEl && labelEl.textContent !== newLabel) labelEl.textContent = newLabel;
      td._appSig = pkg + '\u00011\u0001' + newLabel + '\u0001' + _appMetaVer;
    }
    const existingImg = slot.querySelector('img');
    const st = _appIconState.get(key);
    const serverHasIcon = _appMetaIcons.size === 0 || _appMetaIcons.has(pkg);
    // 已成功加载且服务端版本号未触发该包图标更新时保留现有 <img>，零重绘零闪烁
    if(existingImg && !slot.classList.contains('is-fb') && st && st.status === 'ok' && st.ver === _appMetaVer){
      continue;
    }
    if(!serverHasIcon) continue;
    if(existingImg){
      if(existingImg.getAttribute('src') !== url){
        existingImg.setAttribute('src', url);
      }
      continue;
    }
    const img = document.createElement('img');
    img.className = imgCls;
    img.alt = '';
    img.decoding = 'async';
    img.onload = function(){ window._onAppIconLoad(this); };
    img.onerror = function(){ window._onAppIconErr(this); };
    img.src = url;
    slot.appendChild(img);
  }
}

function refreshAppMeta(){
  _appMetaLastAt = Date.now();
  fetch(CORE + '/api/appmeta', {cache:'no-store'}).then(r => r.ok ? r.json() : null).then(d => {
    if(!d || !d.apps || typeof d.apps !== 'object') return;
    // 深比较：应用名变化、图标集合变化或后端版本号 rev 递增时都要刷新，
    // 彻底消除先开启手机抓包再开启电脑抓包导致图标迟到后不补刷的问题。
    const prev = APP_META, next = d.apps;
    let changed = Object.keys(next).length !== Object.keys(prev).length;
    if(!changed){
      for(const k in next){ if(prev[k] !== next[k]){ changed = true; break; } }
      if(!changed){ for(const k in prev){ if(!(k in next)){ changed = true; break; } } }
    }
    const nextIcons = new Set(Array.isArray(d.icons) ? d.icons : []);
    let iconsChanged = nextIcons.size !== _appMetaIcons.size;
    if(!iconsChanged){
      for(const p of nextIcons){ if(!_appMetaIcons.has(p)){ iconsChanged = true; break; } }
    }
    const serverRev = Number(d.rev || 0);
    const revChanged = serverRev > 0 && serverRev !== _appMetaServerRev;
    if(serverRev > 0) _appMetaServerRev = serverRev;
    APP_META = next;
    _appMetaIcons = nextIcons;
    if(changed || revChanged || iconsChanged){
      _appMetaVer++;
      // 清除已补齐图标的旧失败态，允许原地热补拉
      for(const p of nextIcons){
        const k = appIconKey(p, true);
        const st = _appIconState.get(k);
        if(st && st.status === 'miss') _appIconState.delete(k);
        _missingPkgIcons.delete(p);
      }
      refreshAppIconSlotsInPlace();
      if(typeof scheduleWorkbenchRefresh === 'function') scheduleWorkbenchRefresh();
      if(typeof renderDetail === 'function' && state && state.selectedId) renderDetail();
    }
  }).catch(()=>{});
}
// 发现列表（含历史批次）里有「还没查到应用名」或「图标尚未到齐」的包名时补拉；
// 收到后端 SSE event: appmeta 实时广播时传入 immediate=true，合批 200ms 后立即热刷新。
function scheduleAppMetaRefresh(immediate){
  if(immediate){
    if(_appMetaTimer){ clearTimeout(_appMetaTimer); _appMetaTimer = 0; }
    _appMetaTimer = setTimeout(() => { _appMetaTimer = 0; refreshAppMeta(); }, 200);
    return;
  }
  if(_appMetaTimer) return;
  const interval = _missingPkgIcons.size > 0 ? 2000 : 5000;
  const wait = Math.max(0, interval - (Date.now() - _appMetaLastAt));
  _appMetaTimer = setTimeout(() => { _appMetaTimer = 0; refreshAppMeta(); }, wait);
}
function hasUnknownAppPackage(){
  let arr = [];
  try{ arr = (typeof activeFlows === 'function' ? activeFlows() : state.flows) || []; }
  catch(e){ arr = Array.isArray(state.flows) ? state.flows : []; }
  for(let i=0;i<arr.length;i++){
    const p = arr[i] && arr[i].appPackage;
    if(p && (!APP_META[p] || _missingPkgIcons.has(p))) return true;
  }
  return false;
}

// 全站统一的应用兜底占位 SVG 图标（本机无图 / 手机无图 / 未知应用共用同一图标）。
function appFallbackIconHTML(){
  if(typeof qSvg === 'function') return qSvg('ic_editor_unknown', 'app-ico-fb');
  return '';
}
function appIconURL(value, isPkg){
  const q = (isPkg ? 'pkg=' : 'name=') + encodeURIComponent(value);
  const ver = isPkg ? (_appMetaVer > 0 ? _appMetaVer : (_appMetaServerRev > 0 ? _appMetaServerRev : 0)) : 0;
  return '/api/appicon?' + q + (ver > 0 ? '&_v=' + ver : '');
}
// 统一渲染应用图标槽位（工作台 / 会话列表 / 详情概览共用）：
// - 「未知应用」直接渲染通用占位图标，不再发必然 404 的请求；
// - 已命中的图标直接无 is-fb 渲染 + decoding="sync"，避免重绘闪回占位 SVG；
// - 未命中或首次加载的图标先显示通用占位，加载成功后切换真实图标并记入缓存，失败保留占位等待后续热补刷。
function appIconSlotHTML(value, isPkg, slotCls, imgCls){
  const v = String(value || '').trim();
  const fb = `<span class="app-ico-fb-wrap" aria-hidden="true">${appFallbackIconHTML()}</span>`;
  if(!v || v === QI18N.t('fc.unknown_app')){
    return `<span class="${slotCls} is-fb">${fb}</span>`;
  }
  const key = appIconKey(v, !!isPkg);
  const url = appIconURL(v, !!isPkg);
  const st = _appIconState.get(key);
  const curVer = isPkg ? _appMetaVer : 0;
  const attrs = `data-ico-key="${esc(key)}" data-ico-pkg="${isPkg ? '1' : '0'}" data-ico-val="${esc(v)}" data-ico-img="${esc(imgCls)}"`;
  if(st && st.status === 'ok' && (!isPkg || st.ver === curVer)){
    return `<span class="${slotCls}" ${attrs}>${fb}<img class="${imgCls}" alt="" decoding="sync" src="${st.url || url}" onerror="window._onAppIconErr&&window._onAppIconErr(this)"></span>`;
  }
  if(st && st.status === 'miss' && st.ver === curVer){
    return `<span class="${slotCls} is-fb" ${attrs}>${fb}</span>`;
  }
  return `<span class="${slotCls} is-fb" ${attrs}>${fb}<img class="${imgCls}" alt="" decoding="async" src="${url}" onload="window._onAppIconLoad&&window._onAppIconLoad(this)" onerror="window._onAppIconErr&&window._onAppIconErr(this)"></span>`;
}

// 原地同步「应用程序」单元格：语义未变时绝不覆盖 innerHTML，彻底消除 onload 移除 is-fb 造成的首刷必闪。
function syncAppCellInPlace(td, f){
  const a = flowApp(f);
  const key = appIconKey(a.value, a.pkg);
  const sig = a.value + '\u0001' + (a.pkg ? 1 : 0) + '\u0001' + a.label + '\u0001' + (a.pkg ? _appMetaVer : 0);
  if(td._appSig === sig) return true;
  const slot = td.firstElementChild;
  if(slot && slot.classList && slot.classList.contains('ci-islot')){
    const curKey = slot.dataset ? slot.dataset.icoKey : '';
    const isUnknown = (!a.value || a.value === QI18N.t('fc.unknown_app'));
    if((isUnknown && !curKey) || (!isUnknown && curKey === key)){
      const labelEl = slot.nextElementSibling;
      if(labelEl && labelEl.textContent !== a.label) labelEl.textContent = a.label;
      // 若图标已成功显示且版本未变化，只记录签名直接返回，不重建 <img>
      if(!a.pkg || !slot.classList.contains('is-fb')){
        td._appSig = sig;
        return true;
      }
    }
  }
  td.innerHTML = flowAppCellHTML(f);
  td._appSig = sig;
  td._v = undefined;
  return true;
}

// 应用标签（工作台「应用程序」分组 + Ctrl+F 的 appName 字段）。
// 优先级：手机流量（后端写入了 appPackage）→ **分组值用包名**、显示名查 APP_META；
// 否则沿用本机进程反查的 appName；都拿不到 → 「未知应用」。
// 分组值为什么用包名而不是应用名：不同应用可能重名（或都叫「未知应用」），
// 用包名才能保证不串组；显示名单独查表。
function flowApp(f){
  if(!f) return { value: QI18N.t('fc.unknown_app'), label: QI18N.t('fc.unknown_app'), pkg:false };
  const pkg = String(f.appPackage || '').trim();
  if(pkg) return { value: pkg, label: APP_META[pkg] || pkg, pkg: true };
  const name = String(f.appName || '').trim();
  if(name) {
    // 本机进程反查出来的名字带 .exe 后缀（如 SwitchHosts.exe）。
    // value 保留原始名 —— 它是分组值，且 /api/appicon?name= 按这个名字查图标；
    // 只有展示用 label 去掉 .exe。
    const label = /\.exe$/i.test(name) ? name.slice(0, -4) : name;
    return { value: name, label: label, pkg: false };
  }
  return { value: QI18N.t('fc.unknown_app'), label: QI18N.t('fc.unknown_app'), pkg: false };
}
// 列表「应用程序」列的单元格：图标 + 展示名。口径同 flowApp（工作台分组），
// 图标走 /api/appicon（本机进程 ?name= / 手机应用 ?pkg=）；无图与未知应用统一显示通用占位图标。
function flowAppCellHTML(f){
  const a = flowApp(f);
  const ico = appIconSlotHTML(a.value, a.pkg, 'ci-islot', 'ci-ico');
  return ico + `<span>${esc(a.label)}</span>`;
}
// 路径（官方“路径”列：URL 的 path + query）
function flowPath(f){
  if(f.path) return f.path;
  try{ const u=new URL(flowURL(f)); return u.pathname + u.search; }catch(e){ return '/'; }
}
// 名称（官方“名称”列：URL 路径的最后一项，如 /zh-CN/img/logo.svg -> logo.svg）
// 根路径 / 无最后一项，返回空串（与官方一致，避免展示误导性的 "/"）。
function flowName(f){
  const p = flowPath(f).split('?')[0];
  const seg = p.split('/').filter(Boolean); // 去掉空段
  return seg.length ? seg[seg.length-1] : '';
}
// 大小（官方“大小”列：请求头+请求体+响应头+响应体，解码前）
function flowTotalSize(f){
  if(f.totalSize != null && f.totalSize > 0) return f.totalSize;
  const reqH = f.reqHeadersSize || 0;
  const respH = f.respHeadersSize || 0;
  const reqB = f.reqBodySize != null ? f.reqBodySize : (f.reqSize||0);
  const respB = f.respBodySize != null ? f.respBodySize : (f.respSize||0);
  const sum = reqH + respH + reqB + respB;
  return sum || f.respSize || 0;
}
// replayMark 列表里的「重放」标记：该会话由重发/重放产生，不是被抓到的流量
// （内核 Flow.Replay，随摘要下发；与「重写」标记不会同时出现 —— 重放不过规则）。
function replayMark(f){
  return (f && f.replay) ? '<span class="rp-mark" data-tip="' + esc(QI18N.t('fc.replay_tip')) + '">' + esc(QI18N.t('fc.replay')) + '</span>' : '';
}
// 拦截器图标（官方：镜像/重写/断点/脚本）
function flowInterceptors(f){
  const list = f.interceptors || [];
  if(!list.length) return '';
  const map = { mirror:'state_mirror', rewrite:'state_rewrite', breakpoint:'state_breakpoint', script:'state_script' };
  const title = { get mirror(){ return QI18N.t('fl.itc_mirror'); }, get rewrite(){ return QI18N.t('fl.itc_rewrite'); }, get breakpoint(){ return QI18N.t('fl.itc_breakpoint'); }, get script(){ return QI18N.t('fl.itc_script'); } };
  return list.map(k => k in map ? `<svg class="fico" viewBox="0 0 24 24" fill="currentColor" width="12" height="12" title="${title[k]}">${REQ_ICONS[map[k]]}</svg>` : '').join('');
}

// ============================================================
// 「拦截器(N次)」页签
// ============================================================
// 数据来自内核 Flow.InterceptorHits（**精确到规则** + 实际命中次数，
// 见 internal/proxy/interceptor.go）。与老字段 f.interceptors 的分工：
// f.interceptors → 列表「拦截器」列的图标（一行要塞几个图标，不该带次数）
// f.interceptorHits → 详情页签（要规则名、要次数、要能点「打开」定位到那条规则）
function interceptorHits(f){
  return (f && Array.isArray(f.interceptorHits)) ? f.interceptorHits.filter(h => h && h.count > 0) : [];
}
function interceptorHitTotal(f){
  return interceptorHits(f).reduce((a, h) => a + (h.count || 0), 0);
}
function hasInterceptorHits(f){
  return interceptorHits(f).length > 0;
}
// ---- 方向计数----
// 老存档没有 reqCount/respCount（都是 0）⇒ 视为「方向未知」，两侧都算命中，
// 保证升级前的历史会话标记不会凭空消失（宁可多显示，也不静默丢掉标记）。
function interceptorHitSideCount(h, side){
  if(!h) return 0;
  const req = h.reqCount || 0, resp = h.respCount || 0;
  if(!req && !resp) return h.count || 0;
  return side === 'resp' ? resp : req;
}
function interceptorSideHits(f, side){
  return interceptorHits(f).filter(h => interceptorHitSideCount(h, side) > 0);
}
function interceptorSideTotal(f, side){
  return interceptorSideHits(f, side).reduce((a, h) => a + interceptorHitSideCount(h, side), 0);
}
// 页签行徽章：按类别合并（mapLocal 与 rewrite 都显示「重写」），只显示本侧命中的类别。
function interceptorBadgesHTML(f, side){
  const hits = interceptorSideHits(f, side);
  if(!hits.length) return '';
  const counts = {};
  hits.forEach(h => {
    const label = interceptorKindLabel(h.kind) || String(h.kind || '');
    if(!label) return;
    counts[label] = (counts[label] || 0) + interceptorHitSideCount(h, side);
  });
  const sideName = side === 'resp' ? QI18N.t('col.resp') : QI18N.t('col.req');
  return Object.keys(counts).map(label =>
    `<span class="badge-itc" data-itc-badge="1" data-tip="${esc(QI18N.t('fc.itc_badge_tip', { side: sideName, label: label, count: counts[label] }))}">${esc(label)}</span>`
  ).join('');
}
// 类别中文标签：**复用搜索条件那张表**（ITC_LABELS），不另起一份 ——
// 两份对照表迟早出现「同一个 kind 在搜索里叫重写、在页签里叫本地映射」的错位。
// 注意 ITC_LABELS 刻意把 mapLocal 归到「重写」（Map Local 本就是重写的一种模式）。
function interceptorKindLabel(kind){
  return (typeof ITC_LABELS !== 'undefined' && ITC_LABELS[kind]) || kind || '';
}
// 没有独立编辑入口的类别 → 「打开」置灰。
// 网关（gate）在前端只有占位按钮（#tbGateway = notYet('网关')），本地映射（mapLocal）
// 连字面量都没有、只能走设置 API。按钮能点却什么都不发生，比明说「没有入口」更糟。
const INTERCEPTOR_NO_EDITOR = { gate: 1, mapLocal: 1 };

function renderInterceptorPanel(f, side){
  // ：按方向分侧 —— 只列本侧命中的规则（老存档无方向时 interceptorHitSideCount 会兜底两侧都算）
  const hits = interceptorSideHits(f, side === 'resp' ? 'resp' : 'req');
  if(!hits.length) return '<div class="det-scroll"><div class="empty-hdr">' + esc(QI18N.t('fc.itc_none_hit')) + '</div></div>';
  const rows = hits.map(h => {
    const label = interceptorKindLabel(h.kind);
    const name = h.name || label || QI18N.t('fc.unnamed');
    const kind = String(h.kind || '');
    const id = String(h.id || '');
    let btn;
    if(INTERCEPTOR_NO_EDITOR[kind]){
      btn = `<button class="itc-open dis" disabled data-tip="${esc(QI18N.t('fc.itc_no_ui_tip', { label: label }))}">${esc(QI18N.t('fc.open'))}</button>`;
    }else if(!id){
      btn = '<button class="itc-open dis" disabled data-tip="' + esc(QI18N.t('fc.itc_no_id_tip')) + '">' + esc(QI18N.t('fc.open')) + '</button>';
    }else{
      btn = `<button class="itc-open" data-ih-open="1" data-ih-kind="${esc(kind)}" data-ih-id="${esc(id)}" data-ih-name="${esc(name)}" data-tip="${esc(QI18N.t('fc.itc_open_tip'))}">${esc(QI18N.t('fc.open'))}</button>`;
    }
    return `<div class="itc-hit">
      <span class="itc-hit-kind" data-tip="${esc(QI18N.t('fc.itc_kind_tip'))}">${esc(label)}</span>
      <span class="itc-hit-name">${esc(name)}</span>
      <span class="itc-hit-cnt">${esc(QI18N.t('fc.itc_hits_cnt', { count: interceptorHitSideCount(h, side === 'resp' ? 'resp' : 'req') }))}</span>
      <span class="itc-hit-sp"></span>
      ${btn}
    </div>`;
  }).join('');
  return `<div class="det-scroll"><div class="itc-hits">${rows}</div></div>`;
}

// ---------- 「打开」→ 管理窗口并定位到该条 ----------
// 为什么用 localStorage 中继而不是函数参数：这些管理窗口是 Go 侧的**独立 WebView2 窗口**，
// 主窗口只能调 window.openXxxWindow（无参），没有传参通道。
// 与「重写总开关跨窗口同步」同一套 relay 思路：写 key → 目标窗口在
// init / focus / storage 时消费。消费即删，避免下次纯手动开窗被莫名其妙地「跳」到某条规则。
const ITC_OPEN_KEY = 'qing.open.interceptor';
// ---- K7：跨窗口「按当前会话预填」信号 ----
// 主窗口写 `qing.prefill`，目标窗口在「待新建」读取点消费掉（读后即删 + 5 秒 TTL，同 GW_NEW_KEY 的做法）。
// 为什么不改 BP_NEW_KEY / GW_NEW_KEY / ITC_OPEN_KEY 的格式：那三套正在用、改格式要同步改读取端，风险更大。
const PRE_KEY = 'qing.prefill';
function flowPrefillRequest(kind, value){
  if(!kind || value == null || value === '') return;
  const payload = (typeof value === 'object')
    ? Object.assign({ kind: kind, ts: Date.now() }, value)
    : { kind: kind, value: String(value), ts: Date.now() };
  try{ localStorage.setItem(PRE_KEY, JSON.stringify(payload)); }catch(e){}
}
function flowPrefillApplyObj(kind){
  try{
    const raw = localStorage.getItem(PRE_KEY);
    if(!raw) return null;
    const o = JSON.parse(raw);
    // 先看清是不是给我的 —— **不是给我的就别动它**：拦截器窗口要连问 mirror / script 两个 kind，
    // 先吃掉一个的话另一个就取不到了。
    if(!o || o.kind !== kind) return null;
    if(Date.now() - (o.ts || 0) > 5000) return null;          // 陈旧信号丢弃（TTL 到期自然失效）
    localStorage.removeItem(PRE_KEY);                       // 确认是给我的才消费 → 只生效一次
    return o;
  }catch(e){ return null; }
}
function flowPrefillApply(kind){
  const o = flowPrefillApplyObj(kind);
  if(!o) return '';
  if(typeof o.value === 'string') return o.value;
  if(Array.isArray(o.values) && o.values.length) return String(o.values[0] || '');
  return '';
}
const ITC_OPEN_TTL_MS = 5000;

function interceptorOpenRequest(kind, id){
  try{ localStorage.setItem(ITC_OPEN_KEY, JSON.stringify({kind:kind, id:id, ts:Date.now()})); }catch(e){}
}
// kind 可以传字符串或数组（拦截器窗口一个窗口管 mirror + script 两类）。
// 返回整个对象（含 kind），调用方按需取 id / kind。
function interceptorOpenTake(kind){
  let d = null;
  try{
    const raw = localStorage.getItem(ITC_OPEN_KEY);
    if(!raw) return null;
    d = JSON.parse(raw);
  }catch(e){ return null; }
  if(!d || !d.id) return null;
  const want = Array.isArray(kind) ? kind : [kind];
  if(want.indexOf(d.kind) < 0) return null;
  // TTL：过期的请求直接丢弃（否则用户几小时前点过一次「打开」，之后每次开窗都会被劫持）
  if(Date.now() - (d.ts || 0) > ITC_OPEN_TTL_MS) return null;
  try{ localStorage.removeItem(ITC_OPEN_KEY); }catch(e){}
  return d;
}
// 断点详情窗宿主函数（Go 侧 Bind）；浏览器 / 无桌面壳时返回 false。
function openBreakpointEditWindowHost(id, name){
  try{
    if(typeof window.openBreakpointEditWindow !== 'function') return false;
    return !!window.openBreakpointEditWindow(id || '', name || '');
  }catch(e){ return false; }
}
function openInterceptorTarget(kind, id, name){
  // （用户定板）：从会话详情「打开」直接进对应独立详情窗，
  // 不再先弹管理列表窗；桌面壳不支持时回退旧路径（列表窗 + 定位 + 窗内编辑器）。
  if(kind === 'rewrite' && typeof openRewriteRuleWindow === 'function'
     && openRewriteRuleWindow(id, name || '')) return;
  if(kind === 'breakpoint' && openBreakpointEditWindowHost(id, name || '')) return;
  interceptorOpenRequest(kind, id);
  if(kind === 'rewrite'){ openRewriteWindowIfSupported(); return; }
  if(kind === 'breakpoint'){ openBreakpointWin(); return; }
  if(kind === 'mirror' || kind === 'script'){ openInterceptWin(kind); return; }
  toast(QI18N.t('fc.itc_no_win'));
}
// 委托绑定一次即可（页签内容每次渲染都是新的 DOM）
document.addEventListener('click', (e)=>{
  const b = e.target && e.target.closest ? e.target.closest('[data-ih-open]') : null;
  if(!b) return;
  e.preventDefault();
  e.stopPropagation();
  openInterceptorTarget(b.dataset.ihKind, b.dataset.ihId, b.dataset.ihName || '');
});

// ---------- 目标窗口侧的定位实现 ----------
function pickRowByDataId(rootSel, id){
  const all = document.querySelectorAll(rootSel + ' tr[data-id]');
  for(let i = 0; i < all.length; i++){
    if(all[i].getAttribute('data-id') === id) return all[i];
  }
  return null;
}
// 一闪而过的背景高亮：让用户一眼看到「跳过来的那条」在哪（不改状态、1.2s 后自动还原）
function flashTargetRow(el){
  if(!el || !el.style) return;
  el.style.transition = 'background-color .25s';
  el.style.backgroundColor = 'var(--ok-bg-strong)';
  setTimeout(()=>{ try{ el.style.backgroundColor = ''; }catch(e){} }, 1200);
}
// 重写：展开所在文件夹（折叠组里的行根本没渲染）→ 选中 → 滚到可见 → 打开编辑器
function rwFocusRule(id){
  if(typeof state === 'undefined' || !Array.isArray(state.rules)) return false;
  const r = state.rules.find(x => x.id === id);
  if(!r) return false;
  if(typeof rwEnsureState === 'function') rwEnsureState();
  const folder = rwFolderOf(r);
  if(folder && state.rwOpen) state.rwOpen.add(folder);
  state.rwSel = new Set([id]);
  renderRules();
  const tr = pickRowByDataId('#ruleRows', id);
  if(tr && tr.scrollIntoView) tr.scrollIntoView({block:'center'});
  flashTargetRow(tr);
  loadRuleToEditor(id);
  return true;
}
// 断点：同类（展开文件夹 → 选中 → 滚到可见 → 打开编辑对话框）
function bpFocusItem(id){
  if(typeof state === 'undefined' || !state.bp) return false;
  const b = bpFind(id);
  if(!b) return false;
  if(state.bpOpen) state.bpOpen.add(bpFolderOf(b));
  bpSelectOnly(id);
  const tr = pickRowByDataId('#bpRows', id);
  if(tr && tr.scrollIntoView) tr.scrollIntoView({block:'center'});
  flashTargetRow(tr);
  bpDlgOpen(id);
  return true;
}
// 拦截器（镜像 / 脚本）：一个窗口管两类，先切到目标所在的类型再定位
function itcFocusRule(kind, id){
  if(typeof itcS === 'undefined') return false;
  const r = itcFind(id);
  if(!r) return false;
  if(r.kind && r.kind !== itcS.kind){ itcS.kind = r.kind; itcRender(); }
  itcS.sel = new Set([id]);
  itcRender();
  const tr = pickRowByDataId('#itcRows', id);
  if(tr && tr.scrollIntoView) tr.scrollIntoView({block:'center'});
  flashTargetRow(tr);
  itcDlgOpen(r);
  return true;
}

// 大小格式化：B / KB / MB
// （用户需求）：时长统一格式 —— <1s 用毫秒，≥1s 用秒（1 位小数，一直用秒不换算分钟）。
// 例：856ms / 1.0s / 1.6s / 65.4s；没有值（进行中 / 未知）显示「—」。
