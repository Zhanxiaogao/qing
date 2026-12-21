// ============================================================
// 资源类型分类（列表区「All / HTTP / HTTPS / WebSocket / … / 1xx~5xx」那一行）
// ============================================================
Object.defineProperty(window, 'KIND_LIST', {
  get(){
    return [
      ['all','All'], ['http','HTTP'], ['https','HTTPS'], ['ws','WebSocket'], ['sse','SSE'], ['grpc','gRPC'],
      ['h1','HTTP1'], ['h2','HTTP2'],
      ['json','JSON'], ['xml','XML'], ['text', QI18N.t('fl.mime_text')], ['html','HTML'], ['js','JS'],
      ['image', QI18N.t('fl.mime_image')], ['media', QI18N.t('fl.mime_media')], ['binary', QI18N.t('fl.mime_binary')],
      ['1xx','1xx'], ['2xx','2xx'], ['3xx','3xx'], ['4xx','4xx'], ['5xx','5xx'],
    ];
  },
  configurable: true,
});
const KIND_SEP_AFTER = { all:1, grpc:1, h2:1, binary:1 };

// flowKindSet 给一条会话打上它所属的资源类型标签（可多个）
// ---------- B2-1：快捷筛选三段 ----------
// 分组用谓词从 KIND_LIST 推，不硬编码 key 清单（以后加 kind 也不会漏）。
const QF_PROTO_KEYS = ['http', 'https', 'ws', 'sse', 'grpc', 'h1', 'h2'];
function qfGroupOf(key){
  if(key === 'all') return null;
  if(QF_PROTO_KEYS.indexOf(key) >= 0) return 'proto';
  if(/^[1-5]xx$/.test(key)) return 'status';
  return 'mime';
}
function qfHas(g, k){ const s = state.qf && state.qf[g]; return !!(s && s.has(k)); }
function qfIsEmpty(){
  const q = state.qf || {};
  return !((q.proto && q.proto.size) || (q.mime && q.mime.size) || (q.status && q.status.size));
}
// 段内「或」、段间「与」 —— 与现有的搜索行 / 工作台条件在 passFilter 里再串联
function qfMatch(f){
  const q = state.qf || {};
  let ks = null;
  for(const g of ['proto', 'mime', 'status']){
    // （用户定板 · 回退了「进行中行免筛选」）：**进行中的行照样受筛选** ——
    // 状态码/内容类型未知时无法预判它最终属于哪个筛选项，先显示就等于「可能显示一条本
    // 该被筛掉的会话」，与筛选语义矛盾。勾了 2xx 时，进行中的行不显示，结束后命中了才出现。
    const s = q[g];
    if(!s || !s.size) continue;
    if(!ks) ks = flowKindSet(f);
    let hit = false;
    for(const k of s){ if(ks.has(k)){ hit = true; break; } }
    if(!hit) return false;
  }
  return true;
}
function flowKindSet(f){
  const out = new Set();
  const scheme = String(f.scheme || '').toLowerCase();
  if(scheme === 'https') out.add('https');
  else if(scheme === 'http') out.add('http');
  const proto = String(f.protocol || '').toLowerCase();
  out.add(proto.indexOf('http/2') >= 0 ? 'h2' : 'h1');
  const ct = String(f.respContentType || '').toLowerCase();
  // WebSocket 分类：**优先用后端标记**（isWebSocket 随摘要下发）。
  // 摘要里 reqHeaders 是空的，靠 upgrade 头判断永远落空 —— 那条路径只对
  // 历史批次里存了完整头的旧数据还有效。
  if(f.isWebSocket) out.add('ws');
  else {
    const up = (headerVal(f.reqHeaders, 'upgrade') || '').toLowerCase();
    if(up.indexOf('websocket') >= 0 || ct.indexOf('websocket') >= 0) out.add('ws');
  }
  if(ct.indexOf('event-stream') >= 0) out.add('sse');
  const reqCT = String(f.reqContentType || '').toLowerCase();
  if(f.isGrpc || ct.indexOf('grpc') >= 0 || reqCT.indexOf('grpc') >= 0) out.add('grpc');
  if(ct.indexOf('json') >= 0) out.add('json');
  else if(ct.indexOf('xml') >= 0) out.add('xml');
  else if(ct.indexOf('html') >= 0) out.add('html');
  else if(/javascript|ecmascript/.test(ct)) out.add('js');
  else if(ct.indexOf('text/') === 0) out.add('text');
  if(ct.indexOf('image/') === 0) out.add('image');
  if(/^(video|audio)\//.test(ct)) out.add('media');
  if(/octet-stream|protobuf|zip|gzip|pdf/.test(ct)) out.add('binary');
  const sc = Number(f.statusCode || 0);
  if(sc >= 100 && sc < 600) out.add(Math.floor(sc / 100) + 'xx');
  return out;
}

// ============================================================
// 结构化搜索规则（Ctrl+F 唤出的一行行条件）
// 每项：{ enabled, field, op, value, cs }
// · enabled=false 或 value 为空 → 该项不生效
// · field 为「方法/状态码/高亮/拦截器」时 value 是数组（点击添加值），条件也只有包含/不包含
// ============================================================
Object.defineProperty(window, 'FIND_FIELDS', {
  get(){
    return [
      ['all', QI18N.t('common.all')], ['url','URL'], ['method', QI18N.t('fl.find_method')], ['reqType', QI18N.t('fl.find_req_type')],
      ['reqHeader', QI18N.t('fl.find_req_header')], ['reqBody', QI18N.t('fl.find_req_body')], ['respType', QI18N.t('fl.find_resp_type')],
      ['respHeader', QI18N.t('fl.find_resp_header')], ['respBody', QI18N.t('fl.find_resp_body')], ['status', QI18N.t('fl.find_status')],
      ['server', QI18N.t('fl.find_server')], ['client', QI18N.t('fl.find_client')], ['highlight', QI18N.t('fl.find_highlight')],
      ['interceptor', QI18N.t('fl.find_interceptor')], ['note', QI18N.t('fl.find_note')], ['console', QI18N.t('fl.find_console')],
    ];
  },
  configurable: true,
});
Object.defineProperty(window, 'FIND_OPS', {
  get(){
    return [
      ['contains', QI18N.t('fl.op_contains')], ['ncontains', QI18N.t('fl.op_ncontains')], ['eq', QI18N.t('fl.op_eq')], ['neq', QI18N.t('fl.op_neq')],
      ['startsWith', QI18N.t('fl.op_starts_with')], ['endsWith', QI18N.t('fl.op_ends_with')],
      ['wildcard', QI18N.t('fl.op_wildcard')], ['nwildcard', QI18N.t('fl.op_nwildcard')],
      ['regex', QI18N.t('fl.op_regex')], ['nregex', QI18N.t('fl.op_nregex')],
    ];
  },
  configurable: true,
});
Object.defineProperty(window, 'FIND_OPS_TWO', {
  get(){ return [['contains', QI18N.t('fl.op_contains')], ['ncontains', QI18N.t('fl.op_ncontains')]]; },
  configurable: true,
});
const FIND_METHODS = ['GET','POST','PUT','PATCH','DELETE','HEAD','OPTIONS','CONNECT','TRACE'];
const FIND_STATUS = ['100','101','200','201','202','204','206','301','302','303','304','307','308',
  '400','401','403','404','405','406','408','409','410','412','413','415','418','422','429',
  '500','501','502','503','504','505'];
// 高亮：内核机器值 → 中文标签（与 proxy/flowmeta.go 的 Highlight* 常量一一对应）。
const HL_LABELS = { get ''(){ return QI18N.t('fl.hl_none'); }, get red(){ return QI18N.t('fl.hl_red'); }, get yellow(){ return QI18N.t('fl.hl_yellow'); }, get green(){ return QI18N.t('fl.hl_green'); }, get blue(){ return QI18N.t('fl.hl_blue'); }, get teal(){ return QI18N.t('fl.hl_teal'); }, get strike(){ return QI18N.t('fl.hl_strike'); } };
const HL_COLORS = { '':'transparent', red:'#f44336', yellow:'#ffeb3b', green:'#4caf50', blue:'#2196f3', teal:'#009688', strike:'#878689' };
const HL_ORDER = ['','red','yellow','green','blue','teal','strike'];
const HL_HOTKEY = { '1':'red', '2':'yellow', '3':'green', '4':'blue', '5':'teal', '-':'strike', '0':'' };
Object.defineProperty(window, 'FIND_HIGHLIGHTS', {
  get(){ return HL_ORDER.map(k => HL_LABELS[k]); },
  configurable: true,
});

// 拦截器：内核下发的机器值 → 中文标签。
//
// 本内核**没有**「镜像」与「脚本」功能（脚本 = 要内嵌 Python 引擎，见修复说明第十五节），
// 留着就是"配了永远搜不出结果"的死条件，与「每个搜索条件都能生效」直接冲突 ——
// 故暂时移除；两个功能落地后加回只需在这里补两行。
// 镜像与脚本**已经落地**（见 internal/proxy/ext.go），所以这里补齐为
// 少一项 = 用户搜不到；多一项 = 「配了永远搜不出结果」的死条件。
const ITC_LABELS = { get gate(){ return QI18N.t('fl.itc_gate'); }, get rewrite(){ return QI18N.t('fl.itc_rewrite'); }, get mapLocal(){ return QI18N.t('fl.itc_rewrite'); }, get breakpoint(){ return QI18N.t('fl.itc_breakpoint'); }, get mirror(){ return QI18N.t('fl.itc_mirror'); }, get script(){ return QI18N.t('fl.itc_script'); } };
Object.defineProperty(window, 'FIND_INTERCEPTORS', {
  get(){ return [QI18N.t('fl.itc_mirror'), QI18N.t('fl.itc_gate'), QI18N.t('fl.itc_rewrite'), QI18N.t('fl.itc_breakpoint'), QI18N.t('fl.itc_script')]; },
  configurable: true,
});
// 这些字段的值用「点击添加值」选择框，且条件只有 包含/不包含
const FIND_PICK_FIELDS = { method:1, status:1, highlight:1, interceptor:1 };
const FIND_PICK_VALUES = {
  method: FIND_METHODS, status: FIND_STATUS,
  get highlight(){ return FIND_HIGHLIGHTS; },
  get interceptor(){ return FIND_INTERCEPTORS; },
};
// 搜索条件组上限 10 条。
// 所有「整组替换」的入口（＋、应用已存条件、切 tab 回填）都在这里收口。
const FIND_MAX_RULES = 10;
// 服务端字段：需要**内核内部全量数据**才能判定的字段 —— 列表行是
// Summary（头/体被清空），本地过滤对它们无效，必须回内核 /api/flows/search 取命中集合。
// appName / domain / device 不在其中（工作台派生字段，纯客户端；SPEC Q10）。
const SRV_FIND_FIELDS = { all:1,url:1,method:1,status:1,reqType:1,reqHeader:1,reqBody:1,respType:1,respHeader:1,respBody:1,highlight:1,interceptor:1,remark:1,note:1,console:1,server:1,client:1,host:1 };
function findRuleIsServer(r){ return !!(r && SRV_FIND_FIELDS[r.field]); }
// （数据同构）：历史批次索引已含「摘要+请求/响应头」⇒ 批次 tab 下 URL/方法/
// 状态码/头类字段本地即时判（与实时列表同口径）；只有**正文类**字段仍需读 flow.json
// （= 服务端字段）。findRuleIsServer(r) 保持原语义不变（实时路径零改动）。
const FIND_BODY_FIELDS = { all:1, reqBody:1, respBody:1 };
const FIND_HEADER_FIELDS = { all:1, reqType:1, reqHeader:1, respType:1, respHeader:1 };
// batchIndexHasHeaders：当前批次索引是否已带请求/响应头。
// 旧批次首轮回填前为 false ⇒ 头类条件暂走服务端深搜（读 flow.json 补判），
// 回填完成后自动变本地快判。空批次/非批次 tab 一律 true（不产生「暂走服务端」分支）。
function batchIndexHasHeaders(){
  if(typeof isBatchTab !== 'function' || !isBatchTab()) return true;
  const b = (typeof activeBatch === 'function') ? activeBatch() : null;
  if(!b || isFavTabId(b.id)) return true;
  // 复核 P1-5：明细未拉回时**不能**假设「已带头」—— 首开旧批次时这个误判会让头类条件
  // 跳过深搜，等明细落地（无头索引）后闸门等一个永远不会来的 ids ⇒ 整表筛空。
  // 返回 false（暂走服务端深搜）与 Go 端点 indexHasHeaders 兜底同语义，判定结果一致。
  if(!Array.isArray(b.flows) || b._lite) return false;
  // 复核 N3：本函数在 passFilter 热路径上（每行都调）——线性扫全表在迁移窗口期是
  // O(n²)（2 万条 × 2 万行）。结果缓存到批次对象，失效点 = ensureBatchFlows 落地 /
  // 回填完成重 GET（见两处 delete b._hdrCache）。
  if(b._hdrCache !== undefined) return b._hdrCache === '1';
  // 复核判据与 N5 四处统一 ——「存在无头条目 ⇒ false（未完成迁移）」，
  // 不能用「任一有头 ⇒ true」（混合索引下无头条目恒不命中且深搜兜底不触发）。
  // 初始 true：空批次 / 全有头批次语义不变（已迁移，本地快判）。
  let has = true;
  for(const f of b.flows){
    if(!f || (!(f.reqHeaders && f.reqHeaders.length) && !(f.respHeaders && f.respHeaders.length))){ has = false; break; }
  }
  b._hdrCache = has ? '1' : '0';
  return has;
}
// findRuleIsServerBatch：批次 tab 下该条件是否必须由服务端判定。
// 正文类：恒 true（索引永远无正文）；
// 头类：仅当索引还没头（迁移窗口）时 true；索引已带头 ⇒ false（本地即时判）。
// 其余（URL/方法/状态码/主机/备注…）：false（索引/摘要即全量）。
// 非批次 tab：正文类 true、头类 true（实时列表行是 Summary 无头）——与旧 findRuleIsServer 等价。
function findRuleIsServerBatch(r){
  if(!findRuleIsServer(r)) return false;
  if(FIND_BODY_FIELDS[r.field]) return true;
  if(!isBatchTab()) return true;                 // 实时：头类字段必须走服务端（列表行无头）
  return !batchIndexHasHeaders();
}

function newFindRule(){
  return { enabled:true, field:'all', op:'contains', value:'', cs:false, deep:false };
}
function findRuleActive(r){
  if(!r || !r.enabled) return false;
  if(Array.isArray(r.value)) return r.value.length > 0;
  return String(r.value || '').trim().length > 0;
}

// ---------- 字段取值：返回该会话在某个字段上的全部可比较字符串 ----------
//
// 两条**硬约定**（本轮修「搜索条件不生效」的核心）：
//
// 1. **每个字段都返回至少一个值**（无数据时是空串 ""），绝不再返回空数组。
// 老实现里 highlight / console 直接 return []，而 matchFindRule 开头就
// `if(!vals.length) return false` —— 于是这两个字段连「不包含」都永远不命中。
// 返回空串后语义才自洽：没有响应体的会话，"响应体 不包含 abc" 判定为真。
//
// 2. **取值口径必须与列表列一致**。用户是在列表里看到某个值、才拿它去搜的；
// 两处口径不同就会出现"明明看见这个值却搜不到"。服务器/客户端地址就是这类
// （列上是「纯 IP」与「端口」两列，而老实现只认 IP:端口，导致"等于 IP"永不命中）。
//
// deep=true（⚡ 深度搜索）时：正文取完整内容，并额外给出 \uXXXX 解码后的副本 ——
// 见 SPEC/ref §10
function unEscapeUnicode(s){
  if(!s || s.indexOf('\\u') < 0) return s;
  return s.replace(/\\u([0-9a-fA-F]{4})/g, (m, h) => String.fromCharCode(parseInt(h, 16)));
}
// bodyOpaqueForSearch 判断一段正文是不是「不该参与搜索」的二进制大内容。
//
// ⚠ 名字不能叫 isBinaryBody：页面里**已经有一个同名函数**（签名不同，接的是 Flow），
// 而函数声明会被提升、后定义的覆盖先定义的 —— 重名会让本判据**完全失效**，
// 而且不报任何错。这是本轮真踩过的坑（自验里「图片正文仍被搜到」才暴露）。
//
// 为什么必须排除：图片、音视频、protobuf、以及把文件塞进 JSON 的
// base64 字段，动辄几百 KB。把它们原样丢进比较有两个坏处：
// ① 慢 —— 每敲一个字符都要在几百 KB 上跑一次 indexOf；
// ② **更糟的是它会让「全部字段」变成「命中一切」** —— base64 字母表只有
// 64 个字符，任何两三个字符的关键字几乎必然能在里面撞到，真正的命中被淹没。
// 所以这类正文一律返回「不参与搜索」，其余字段（URL / 头 / 状态码…）照常搜。
//
// 三条判据，任一成立即判定为二进制：
// ① Content-Type 属二进制大类（图片 / 音视频 / 字体 / octet-stream / protobuf…）；
// ② 文本里出现 U+FFFD（替换符）——说明原始字节不是合法 UTF-8；
// ③ 可打印字符占比过低（< 85%）——典型是 base64、十六进制转储、压缩数据。
// 注意判据 ③ 的阈值给得宽松：正常 HTML/JS/JSON 的可打印占比远高于 95%，
// 中文（CJK）在白名单里也算可打印，所以不会误伤正文。
const BINARY_CT_RE = /^(image\/|audio\/|video\/|font\/|application\/(octet-stream|x-protobuf|protobuf|grpc|zip|gzip|x-7z-compressed|x-rar-compressed|x-tar|pdf|wasm|vnd\.ms-|x-msdownload|x-font-))/i;
function bodyOpaqueForSearch(text, contentType){
  if(!text) return false;                       // 空正文无需排除
  if(BINARY_CT_RE.test(String(contentType || ''))) return true;
  const probe = text.length > 4096 ? text.slice(0, 4096) : text;
  if(probe.indexOf('\uFFFD') >= 0) return true;
  let printable = 0;
  for(let i = 0; i < probe.length; i++){
    const c = probe.charCodeAt(i);
    // 可打印：制表/换行/回车 + 空格以上可打印 ASCII + CJK 及以下扩展区 + 常用符号
    if(c === 9 || c === 10 || c === 13 || (c >= 32 && c !== 127) || c >= 0x2E80) printable++;
  }
  return printable / probe.length < 0.85;
}
// stripLargeBase64 摘掉正文里的大段 base64 / hex 串，其余内容原样保留。
//
// 为什么不直接「整段正文都不搜」：把文件塞进 JSON（`{"data":"iVBORw0KG..."}`）
// 是很常见的形态，而这段 JSON 的**其他字段仍然值得搜**。整段丢弃等于把
// 一条本来能搜到的会话变成搜不到 —— 那是另一种「条件不生效」。
// 所以这里只把 base64 那一段挖掉，剩下的正常字符继续参与搜索。
//
// 两类模式：
// · 标准 base64：`[A-Za-z0-9+/]` 连成 64 字符以上。自然文本里几乎不可能（`+` `/` 少见）；
// · JWT：固定以 `eyJ` 开头（`{"` 的 base64），三段点分。**不**用泛化的
// `[A-Za-z0-9\-_]{80,}` —— 那会把长 snake_case 标识符、连字符列表一起摘掉，
// 而 `-` `_` 在正常文本里太常见，是最大的误伤源。
// 这里**不做长度闸门**：base64 段本身就有 64 字符的下限，短正文根本匹配不到，
// 而 replace 在无匹配时返回原字符串（V8 不额外分配），代价可以忽略。
// 上一版加了「>512 字符才处理」，结果一段含 416 字符 base64、总长 468 的 JSON
// 正好漏在闸门下面 —— 闸门设在这种「不多不少」的位置最容易出错。
const B64_RUN_RE = /[A-Za-z0-9+/]{64,}={0,2}|eyJ[A-Za-z0-9\-_]{20,}(?:\.[A-Za-z0-9\-_]{20,}){1,2}/g;
// looksLikeBase64 判断一段匹配到的串**真的像** base64：至少要跨两个字符类
// （小写 / 大写 / 数字 / `+` 或 `/`）。
//
// 为什么必须再加这一层：只凭「长且字符合法」会把 `'A'.repeat(5000)` 这种单字符重复、
// 或一长串大写常量当成 base64 摘掉 —— 那既不是 base64，还会把「深搜能搜到正文尾部」
// 这类正常场景一起弄坏（本轮自验的 D.bigDeepHit 就是这么挂的）。
// 真实 base64（尤其二进制转出来的）几乎必然混有大小写与数字。
function looksLikeBase64(run){
  let cls = 0;
  if(/[a-z]/.test(run)) cls++;
  if(/[A-Z]/.test(run)) cls++;
  if(/[0-9]/.test(run)) cls++;
  if(/[+\/]/.test(run)) cls++;
  return cls >= 2;
}
function stripLargeBase64(text){
  if(!text) return text;
  return text.replace(B64_RUN_RE, function(m){ return looksLikeBase64(m) ? '' : m; });
}
// bodyValues：取某个方向（req / resp）的正文用于搜索。
//
// **硬约定**：即使是二进制正文也返回 ['']（空串这一个值），而不是空数组 ——
// 空数组会让「不包含 / 不等于」这类否定算子失去求值对象，退化成「恒不匹配」
// 。返回 [''] 的语义是「这个字段确实没有可比的文本」。
//
// 三层处理，顺序不能变：
// ① 整段是二进制（图片/音视频/非 UTF-8/可打印占比过低）→ 整个字段不参与搜索；
// ② 文本正文里的大段 base64 → 只摘掉那一段，其余照常搜；
// ③ 浅搜仍只取前 4000 字符（大正文逐键比较会很慢），⚡ 深度搜索才用全文。
function bodyValues(f, side, deep){
  const isReq = side === 'req';
  const text = (isReq ? (f.reqBody || '') : (f.respBody || ''));
  if(!text) return [''];
  const ct = isReq ? headerVal(f.reqHeaders, 'content-type') : (f.respContentType || headerVal(f.respHeaders, 'content-type'));
  if(bodyOpaqueForSearch(text, ct)) return [''];   // ① 整段二进制：不参与搜索
  const clean = stripLargeBase64(text);     // ② 摘掉内嵌的大段 base64
  if(!deep) return [clean.slice(0, 4000)];  // ③ 浅搜只取前 4000 字符
  const out = [clean];
  const u = unEscapeUnicode(clean);
  if(u !== clean) out.push(u);
  return out;
}
function headerValues(list){
  const arr = [];
  (list || []).forEach(h => {
    arr.push(`${h[0]}: ${h[1]}`);
    arr.push(`${h[0]}:${h[1]}`);
  });
  return arr.length ? arr : [''];
}
// hostPortValues：同时给出「纯 IP」与「IP:端口」两个候选值，
// 这样用户写「等于 10.1.2.3」或「包含 :443」都能命中。
function hostPortValues(ip, port){
  if(!ip) return [''];
  return port ? [ip, ip + ':' + port] : [ip];
}
// interceptorValues：内核机器值 → 中文标签，并去重
// （一条会话可能同时命中 rewrite 与 mapLocal，两者在界面上都是「重写」）
function interceptorValues(f){
  const out = [];
  (f.interceptors || []).forEach(k => {
    const label = ITC_LABELS[k];
    if(label && out.indexOf(label) < 0) out.push(label);
  });
  return out.length ? out : [''];
}
function findFieldValues(f, field, deep){
  switch(field){
    case 'all': {
      // 与内核 proxy/search.go all 分支 1:1 对齐：完整覆盖搜索下拉全部 16 项字段。
      // 未高亮会话不往 all 注入「无」，避免搜「无」字命中所有未高亮流量。
      const parts = [
        flowURL(f) || f.url || '',
        f.host || '',
        f.method || '',
        String(f.statusCode || ''),
        headerVal(f.reqHeaders, 'content-type') || f.reqContentType || '',
        f.respContentType || '',
        f.remark || '',
      ];
      if(f.highlight) parts.push(HL_LABELS[f.highlight] || '');
      parts.push(...interceptorValues(f));
      parts.push(...hostPortValues(f.serverIP, f.serverPort));
      parts.push(...hostPortValues(f.clientIP, f.clientPort));
      if(Array.isArray(f.notes) && f.notes.length) parts.push(...f.notes);
      if(f.error) parts.push(f.error);
      parts.push(...headerValues(f.reqHeaders), ...headerValues(f.respHeaders));
      parts.push(...bodyValues(f, 'req', deep), ...bodyValues(f, 'resp', deep));
      const out = parts.filter(Boolean);
      return out.length ? out : [''];
    }
    case 'url':        return [flowURL(f) || f.url || ''];
    case 'method':     return [f.method || ''];
    case 'reqType':    return [headerVal(f.reqHeaders, 'content-type') || ''];
    case 'reqHeader':  return headerValues(f.reqHeaders);
    case 'reqBody':    return bodyValues(f, 'req', deep);
    case 'respType':   return [f.respContentType || ''];
    case 'respHeader': return headerValues(f.respHeaders);
    case 'respBody':   return bodyValues(f, 'resp', deep);
    case 'status':     return [String(f.statusCode || '')];
    // 服务器 / 客户端地址：与列表列口径对齐（纯 IP 与 IP:端口 都给）
    case 'server':     return hostPortValues(f.serverIP, f.serverPort);
    case 'client':     return hostPortValues(f.clientIP, f.clientPort);
    case 'host':        return [f.host || ''];
    case 'appName':     return [flowApp(f).value];
    case 'clientIP':    return [f.clientIP || ''];
    // 高亮：没有高亮时返回「无」，这样「高亮 包含 无」能筛出未标记的会话
    case 'highlight':   return [HL_LABELS[f.highlight || ''] || QI18N.t('fl.hl_none')];
    // 拦截器：读真实字段 f.interceptors
    // （老实现读的是 f.injected —— 后端 Flow 里根本没有这个字段，所以永远搜不出来）
    case 'interceptor': return interceptorValues(f);
    // 备注：老实现读 f.note（后端没有），实际字段是 f.remark（列表「备注」列就是它）
    case 'note':        return [f.remark || ''];
    // 控制台：本内核没有脚本调试控制台，等价物是**会话自己的日志** ——
    // Notes（转发受限提示，如"响应体超过记录上限未保存"）与 Error（失败原因）。
    case 'console': {
      const lines = (f.notes || []).slice();
      if(f.error) lines.push(f.error);
      return lines.length ? lines : [''];
    }
    // 工作台用到的字段：取值口径必须与 WORK_GROUPS 里那个分组的显示值**逐字一致**，
    // 否则点条目会筛出 0 条（域名的 host/port、设备的「本机」兜底尤其容易踩）。
    case 'domain':      return [flowHost(f)];
    // 书签多选使用独立字段键，与「域名」分组解耦，使选中书签时下方「域名」候选与计数同步收敛。
    case 'bmDomain':    return [flowHost(f)];
    case 'struct':      return [typeof flowStructPath === 'function' ? flowStructPath(f) : ''];
    // （批二）：筛选按**真实设备名**（别名只是展示层）—— 否则选中设备条目会筛出 0 条
    case 'device':      return [flowDeviceRaw(f)];
    // ：来源（工作台「来源」分组用稳定键 user/ai-local/ai-driven；同时保留本地化显示名供 Ctrl+F 搜索）
    case 'origin':      return typeof flowOriginKey === 'function' ? [flowOriginKey(f), flowOriginLabel(f)] : [flowOriginLabel(f)];
    // remark / bookmark 现在只作兼容保留：工作台的收藏与书签已改为文件夹树，
    // 不再按这两个字段做 facet 筛选，但 Ctrl+F 的结构化搜索仍可用到。
    case 'remark':      return [f.remark || ''];
    case 'bookmark':    return [f.bookmark ? (f.bookmarkName || QI18N.t('fl.bookmarked')) : ''];
    case 'keyword':     return [flowURL(f) || f.url || '', f.host || '', f.method || ''];
    default:           return [''];
  }
}
// 通配符 → 正则（* 任意串、? 单字符），整串匹配
function wildcardToRegExp(pat){
  const s = String(pat).replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '.*').replace(/\?/g, '.');
  return new RegExp('^' + s + '$');
}
// 单条规则匹配（字段可能多值，任一值命中即算命中）
function matchFindRule(f, r){
  const op = r.op || 'contains';
  const raw = Array.isArray(r.value) ? r.value : [String(r.value || '')];
  const vals = findFieldValues(f, r.field, !!r.deep);
  // 这里刻意**不**再写 `if(!vals.length) return false`：
  // findFieldValues 现在保证每个字段至少返回一个值（可能为空串），
  // 空串参与比较才是自洽的 —— 否则「不包含」这类否定条件在空字段上永远不命中。
  const cs = !!r.cs;
  const negate = (op === 'ncontains' || op === 'neq' || op === 'nwildcard' || op === 'nregex');
  const hit = vals.some(v => {
    const s = String(v);
    return raw.some(rv => {
      const t = String(rv);
      let m = false;
      switch(op){
        case 'contains': case 'ncontains':
          m = cs ? s.indexOf(t) >= 0 : s.toLowerCase().indexOf(t.toLowerCase()) >= 0; break;
        case 'eq': case 'neq':
          m = cs ? s === t : s.toLowerCase() === t.toLowerCase(); break;
        case 'startsWith': case 'endsWith': {
          const a = cs ? s : s.toLowerCase(), b = cs ? t : t.toLowerCase();
          m = op === 'startsWith' ? a.indexOf(b) === 0 : a.slice(-b.length) === b;
          break;
        }
        case 'wildcard': case 'nwildcard':
          try{ m = wildcardToRegExp(t).test(s); }catch(e){ m = false; } break;
        case 'regex': case 'nregex':
          try{ m = new RegExp(t, cs ? '' : 'i').test(s); }catch(e){ m = false; } break;
        case 'structPrefix': {
          const a = cs ? s : s.toLowerCase(), b = cs ? t : t.toLowerCase();
          m = !!b && (a === b || a.indexOf(b + '/') === 0);
          break;
        }
        default: m = false;
      }
      return m;
    });
  });
  return negate ? !hit : hit;
}

// 一组规则的「与」判定（同一字段的多个值由 matchFindRule 内部按「或」处理）
// ：服务端命中集合只收口**正文类**条件（批次索引已含头，头/URL/状态码本地判）；
// 正文类条件在批次 tab 仍走批次搜索端点（cursor 分块续拉，见 runSrvFindChunked）。
function srvFindTarget(f){
  if(isBatchTab()){
    const b = activeBatch();
    return !!b && !isFavTabId(b.id);   // 收藏是虚拟批次，没有磁盘数据
  }
  return isKernelFlow(f.id);
}

function passRules(f, rules, skipServer){
  for(let i = 0; i < (rules || []).length; i++){
    const r = rules[i];
    if(!findRuleActive(r)) continue;
    // ：批次 tab 下只有正文类字段才交给 ids 收口（头/URL/状态码本地已可判）；
    // 实时 tab 语义不变（findRuleIsServerBatch 对正文类字段口径与原 findRuleIsServer 一致）。
    if(skipServer && findRuleIsServerBatch(r)){
      // 服务端字段：Ctrl+F 条件下由 state.srvFind.ids 统一收口（见 passFilter）。
      // · 内核会话 + 结果就绪 → 本地不再判，交给 ids；
      // · 否则（结果未到 / 非内核会话）→ 本地兜底：能本地判定的字段即时生效；头/体类字段
      // 本地拿不到数据（列表行是 Summary）→ 暂不命中，等 ids 回来收口（与改动前一致，不更差）。
      if(state.srvFind && state.srvFind.ids && srvFindTarget(f)) continue;
      if(!matchFindRule(f, r)) return false;
      continue;
    }
    if(!matchFindRule(f, r)) return false;
  }
  return true;
}
// 判断某条流量是否满足当前过滤条件。
// ：工作台的筛选**独立**放在 state.workRules 里 —— 与 Ctrl+F 的 state.findRules 分开，
// 原因有两条：① 工作台多选需要 `value` 是数组，塞进 Ctrl+F 的规则行会渲染成乱码；
// ② 原先 applyWorkbenchFilter 会把用户正在用的 Ctrl+F 条件整个清掉，属于误伤。
function passFindRulesOnly(f){
  // （需求4）：搜索行支持「或」—— 多行条件任一命中即可。
  // 「或」只在**两条以上**生效条件时才有意义；单条时按「与」走同一条路径（结果等价）。
  const orMode = !!state.findOrMode &&
    (state.findRules || []).filter(findRuleActive).length > 1;
  if(orMode) return passFindRulesAny(f);
  // 服务端全量搜索的命中集合：只收口**正文类**条件（ 数据同构 —— 批次索引已含头，
  // 头/URL/状态码类条件本地即时判，不再被服务端结果覆盖清空）。正文类条件的批次深搜
  // 分块续拉：块到即并入 ids（增量追加、全程不清空，见 runSrvFindChunked）。
  if(hasActiveSrvBatchRule() && state.srvFind && state.srvFind.ids && srvFindTarget(f) && !state.srvFind.ids.has(String(f.id))) return false;
  return passRules(f, state.findRules, true);
}
function passFilter(f){
  if(!qfMatch(f)) return false;   // B2-1：快捷筛选三段（段间「与」、段内「或」）
  return passFindRulesOnly(f) && passRules(f, state.workRules);
}

// passFindRulesAny 是「或」模式的判定：任一条件命中即通过。
//
// · 服务端字段（请求头 / 正文深搜）：命中集合 state.srvFind.ids 已由 runSrvFind 按**并集**算好，
// 这里只看 id 是否在集合里；结果未就绪或非内核会话 ⇒ 退化为本地能判的那部分（与「与」模式同款兜底）。
// · 本地字段：直接 matchFindRule。
//
// 注意：这里**不能**再套 passFilter 顶部那个「id 不在集合里就直接 false」的闸门 ——
// 那条是「与」模式的收口（集合=交集），套到「或」上会把本地命中的会话一起误杀。
function passFindRulesAny(f){
  const sf = state.srvFind;
  const useIds = !!(sf && sf.ids && srvFindTarget(f));
  for(const r of (state.findRules || [])){
    if(!findRuleActive(r)) continue;
    if(useIds && findRuleIsServerBatch(r)){
      if(sf.ids.has(String(f.id))) return true;
      continue;   // 正文类字段本地拿不到正文，不能再用 matchFindRule 误判
    }
    if(matchFindRule(f, r)) return true;
  }
  return false;
}
// hasActiveSrvBatchRule：当前是否还有**激活的、须由服务端收口**的条件（passFilter 闸门判据）。
// 批次 tab = 正文类 +（迁移窗口期的）头类；实时 tab = 全部服务端字段（原口径）。
// 闸门只在这些条件上按 ids 收口 —— 其余条件（本地已判完的）不再被服务端空结果清空。
function hasActiveSrvBatchRule(){
  return (state.findRules || []).some(r => findRuleActive(r) && findRuleIsServerBatch(r));
}
// 分面计数用：算某个分组自己的候选值时，**忽略该分组已选的条件** ——
// 否则选中一项后其它候选项会被自己筛掉，就没法多选了。
function passFilterExcept(f, skipField){
  if(!qfMatch(f)) return false;   // B2-1：快捷筛选三段（段间「与」、段内「或」）
  if(!passFindRulesOnly(f)) return false;
  for(const r of (state.workRules || [])){
    if(!findRuleActive(r)) continue;
    if(skipField && r.field === skipField) continue;
    if(!matchFindRule(f, r)) return false;
  }
  return true;
}

// ---------- 列表虚拟滚动 ----------
// 为什么要做：800 行 × 10 列时，一次全量重绘要 236ms，其中**布局占 171ms**
// （约 0.3ms/行）；每帧插入 1 行也要 11ms（整表重排，且与插入几条无关）。
// 根因是 DOM 里同时存在 800 行 —— 让 DOM 只保留「可视区 + 缓冲」，成本就与总量脱钩。
//
// 做法：上下各放一个占位行（tr.vpad）撑出「未渲染部分」的高度，中间只渲染窗口内的行。
// 三条路径的成本差很多：
// A. 滚动但视口仍在窗口内 → **一个 DOM 都不碰**（绝大多数帧走这条，零重绘）
// B. 视口滚出窗口 → 重建窗口（约 1.5 屏，~20ms），且只在跨屏时发生
// C. 顶部插入新会话且用户不在顶部 → 只改占位高度，不重建任何行
//
// 行高：依赖「每行等高」这一实测事实（自验实测 800 行的行高唯一值只有 30px）。
// 占位高度用**运行时实测的行步进**算，不硬编码，避免字体/缩放变化后对不上。
const VIRT_DEFAULT_STEP = 28;   // 行步进兜底值（与固定行高 28px 对齐）
const _virt = {
  rows: [],        // 应展示的完整列表（排序 + 筛选后）
  start: 0,        // 窗口首行在 rows 中的下标
  end: 0,          // 窗口末行下标（不含）
  step: VIRT_DEFAULT_STEP,
  on: false,       // 是否处于虚拟化模式（列表不够长时直接全量渲染）
  raf: 0,
  lastScrollAt: 0, // 最近一次滚动的时间戳（供「滚动期间暂缓全量重绘」判断）
  suppressScrollTop: null, // 我们刚程序性设成的 scrollTop（压掉该次 scroll 事件，别误判成用户滚动）
  colSig: '',        // 上次渲染的列布局签名（列变了就不能复用行节点，见 virtColSig）
  ids: new Set(),     // 会话 id 索引（增量维护；见 virtIdsReset 上方注释）
  // （快滚露白）：滚动方向 / 速度（行/次滚动事件），由 virtOnScroll 记录、virtRender 读
  dir: 0, vel: 0, velAt: 0, lastSt: 0,
  thin: false,       // 当前窗口是「只铺视口」的瘦窗口（大跨度跳跃时），停下后由 virtFillLater 补齐
  fillT: 0,
};
// （用户报「工作台筛选后列表看不到数据」）：
// 根因不是筛选算错（状态栏「显示: N」一直是对的），而是**行集变了、滚动位置没归位**：
// 3000 条滚到底再筛成 1000 条时 scrollTop 只会被浏览器夹到「新高度附近」，
// 夹不到位时视口就落在空白区 ⇒ 看起来「列表变空，得往上滚才能看到」。
// 这里用**输入签名**判定「筛选/搜索条件是否变了」，而不是在每个入口各加一行：
// 入口有 8+ 处（工作台 facet / Ctrl+F / 快捷筛选 chips / 只看命中 / 保存条件 / 清除…），
// 漏一处就会在那一处复现。数据增长（SSE 新会话）不改变签名 ⇒ 不会把用户拽回顶部。
// ⚠ 切 tab 与列排序按用户 定板**不**归位（只做筛选/搜索入口）。
let _listFilterSig = null;
function _setPack(s){ try{ return s ? Array.from(s).sort().join('|') : ''; }catch(e){ return ''; } }
function listFilterSig(){
  try{
    const qf = state.qf || {};
    return [
      _setPack(qf.proto), _setPack(qf.mime), _setPack(qf.status),
      state.findOrMode ? 'or' : 'and',
      JSON.stringify(state.findRules || []),
      JSON.stringify(state.workRules || []),
      JSON.stringify(state.filter || null),
      // 只认新发起的服务端搜索代次，不认动态增删的 ids.size，避免增量补搜或分块续拉误触回顶。
      String((state.srvFind && state.srvFind.searchGen) || 0)
    ].join('\u0001');
  }catch(e){ return ''; }
}
// 回到列表顶部（顺手作废在途的滚动窗口重算，避免旧 rAF 把窗口又拉回底部）
function virtScrollTop(){
  const w = $('.tablewrap');
  if(w) w.scrollTop = 0;
  _virt.start = 0; _virt.end = 0;
  _virt.suppressScrollTop = null;
  if(_virt.raf){ try{ cancelAnimationFrame(_virt.raf); }catch(e){} _virt.raf = 0; }
}
// 兜底：任何路径把 scrollTop 写越界（数据被裁短 / 切 tab 换数据集）时夹回有效范围。
// 不做这一步时，「越界后浏览器还没夹」的那一帧就是用户看到的空白列表。
function virtClampListScroll(){
  const w = $('.tablewrap');
  if(!w) return;
  const max = Math.max(0, (w.scrollHeight || 0) - (w.clientHeight || 0));
  if(w.scrollTop > max) w.scrollTop = max;
}
function listAtLatest(){
  const wrap = $('.tablewrap');
  if(!wrap) return true;
  const st = wrap.scrollTop || 0;
  return st <= Math.max(1, _virt.step * 0.5);
}

// 可视区能放下多少行（多算 1 行，避免边界处露白）
function virtVisRows(){
  const wrap = $('.tablewrap');
  const h = (wrap && wrap.clientHeight) ? wrap.clientHeight : 420;
  return Math.max(4, Math.ceil(h / _virt.step) + 1);
}

// 窗口跨度（视口 + 1.5 屏缓冲）。**唯一公式来源**：virtRender 与 virtInsertTop 都取这里。
// 为什么必须收敛到一个函数：virtRender 的「路径 A」判据是「窗口是否仍盖住视口」，
// 而增量插入只负责把 end 往前推 —— 两处一旦用不同的跨度，就会出现
// 「窗口早就该重建、却因为 end 太大而被判成仍然够用」的静默错位（见 virtInsertTop）。
function virtWindowSpan(){
  const vis = virtVisRows();
  return vis + Math.max(4, Math.round(vis / 2)) * 3;
}

// 实测行步进：取相邻两行的 top 差（含行边框，比量单行高度准）。
// 行高在列签名不变时恒定，仅在首次或列签名变更/force 时测量，避免高频重建后每 800ms 强制同步布局。
let _measuredStepSig = '';
function virtMeasureStep(force){
  const curSig = _virt.colSig || '';
  if(!force && _measuredStepSig === curSig && _virt.step > 4) return;
  try{
    const trs = $('#flowBody').querySelectorAll('tr[data-id]');
    if(trs.length >= 2){
      const d = trs[1].getBoundingClientRect().top - trs[0].getBoundingClientRect().top;
      if(d > 4){ _virt.step = d; _measuredStepSig = curSig; }
    } else if(trs.length === 1){
      const d = trs[0].getBoundingClientRect().height;
      if(d > 4){ _virt.step = d; _measuredStepSig = curSig; }
    }
  }catch(e){}
}

// 占位行：只撑高度。td 数量与可见列一致，**不用 colspan** ——
// table-layout:fixed 下首行的单元格结构会影响列宽推导，保持与普通行同构最安全。

// ---------- B7：载入更早的会话 ----------
//
// 背景：内核侧 maxFlows 上限（默认 50000），实时列表首屏只拉 /api/flows?limit=800（PAGE_SIZE）；
// MAX_STATE（默认由 maxFlows 定）又是**故意设的性能护栏**。
// 于是「最早那 800 条之前」还有最多 ~4200 条，界面上原本完全取不到。
//
// 形态（已与用户确认）：**显式按钮**，不做无声的无限滚动 —— 滚动加载要额外处理
// 「加载中 / 没有更多 / 加载后滚动位置不跳」三件事，且会与 renderList 的整体重建打架
// （它每次都从 state.flows 重算 _virt.rows，往 _virt.rows 追加的数据会被冲掉）。
//
// ⚠️ 载入后必须抬高内存上限，否则刚拉回来的旧数据会立刻被丢掉：
// · 内存上限 stateCap = MAX_STATE + 已载入条数（connectStream 追加时的裁剪用它）
// · 显示上限 rowCap = Infinity（不截断；virtRebuildRows 不再按上限裁剪）
const PAGE_OLDER = PAGE_SIZE;
let _older = { loaded: 0, done: false, busy: false };
function stateCap(){ return MAX_STATE + _older.loaded; }
function rowCap(){ return Infinity; }   // 不截断显示：实时与批次 tab 均不设显示上限（内存由 stateCap 管）
function resetOlder(){ _older = { loaded: 0, done: false, busy: false }; syncOlderBtn(); }
function syncOlderBtn(){
  const b = $('#btnLoadOlder'); if(!b) return;
  const batch = (typeof isBatchTab === 'function' && isBatchTab());
  // 到底后直接隐藏整个按钮，不再显示「没有更早的了」
  b.style.display = (batch || _older.done) ? 'none' : '';
  b.disabled = !!(_older.busy || _older.done);
  b.textContent = _older.busy ? QI18N.t('fl.loading') : QI18N.t('fl.load_older', { n: PAGE_OLDER });
}
// loadOlderFlows：用 state.flows[0].id 当游标（state.flows 是**旧→新**，见 connectStream），
// 向后端要「它之前的一页」。返回不足一页即认为到底了；空数组 = 没有更早的。
async function loadOlderFlows(){
  if(_older.busy || _older.done) return;
  if(typeof isBatchTab === 'function' && isBatchTab()) return;
  if(!state.coreOnline){ toast(QI18N.t('common.core_offline')); return; }
  const oldest = state.flows[0];
  if(!oldest){ toast(QI18N.t('fl.list_empty')); return; }
  _older.busy = true; syncOlderBtn();
  try{
    const url = CORE + '/api/flows?limit=' + PAGE_OLDER + '&before=' + encodeURIComponent(oldest.id);
    const r = await fetch(url, { cache: 'no-store' });
    if(!r.ok) throw new Error('HTTP ' + r.status);
    const arr = await r.json();
    const list = Array.isArray(arr) ? arr : [];
    if(!list.length){ _older.done = true; toast(QI18N.t('fl.no_older')); }
    else{
      // 后端返回的也是「旧→新」，整段前插即可保持顺序
      markKernelFlows(list);
      state.flows = list.concat(state.flows);
      _older.loaded += list.length;
      if(list.length < PAGE_OLDER) _older.done = true;
      renderList();
    }
  }catch(e){
    toast(QI18N.t('fl.load_failed', { msg: (e && e.message ? e.message : e) }));
  }finally{
    _older.busy = false; syncOlderBtn();
    // 滚动到底自动续拉（SPEC §3-7）：重挂观察者 —— 哨兵若仍在视口内会立刻再触发，
    // 由它决定是否继续拉下一页（_older.done 时不再重挂，避免空转）。
    if(_olderIO && _olderSentinel && !_older.done){
      try{ _olderIO.unobserve(_olderSentinel); _olderIO.observe(_olderSentinel); }catch(e){}
    }
  }
}
// 滚动到底自动续拉（SPEC §3-7）：在 .tablewrap 末尾放一个 1px 哨兵，用 IntersectionObserver
// 观察它 —— 哨兵进入视口（滚动到底附近）即触发 loadOlderFlows；保留原「载入更早」按钮。
// 防重入/到底：_older.busy / _older.done（哨兵本身不阻塞，回调里判）。加载完在 finally 里重挂
// 观察者，使「仍贴底」时能连续拉下一页。
let _olderIO = null, _olderSentinel = null;
function setupOlderAutoLoad(){
  // ：分页已移除 ⇒ 不再挂「滚动到底自动续拉」哨兵。
  // 保留本函数名（init 里有调用），改为 no-op，避免动 init 那一行。
}
function virtPadHTML(count){
  const h = Math.round(count * _virt.step);
  if(h <= 0) return '';
  const n = Math.max(1, visibleColumns().length);
  let tds = '';
  for(let i=0;i<n;i++) tds += '<td></td>';
  tds += '<td class="qlist-filler"></td>';   // 列数与表头对齐，否则整行会少一列
  return `<tr class="vpad" style="height:${h}px">${tds}</tr>`; // ssot-allow: 虚拟滚动动态占位高
}

// ---------- 会话 id 索引----------
// 为什么要它：flushPending 每批都要判断「这条新会话是否已在 _virt.rows 里」，
// 原实现每批 `new Set(_virt.rows.map(x => String(x.id)))` —— 5 万条时实测单批 19.2ms，
// 400 条/秒（20 批/秒）就把主线程吃掉 ~380ms/秒，滚动自然「粘」。
// 改成增量维护：rows 的每个写入点同步增删，查询 O(1)、每批 O(批大小)。
// 自愈：virtIdsSync 用 size 对账，一旦发现漏同步（!= rows.length）就整体重建。
function virtIdsReset(){
  virtIdxInvalidate();   // 行集合换了 ⇒ 尾距索引作废
  _virt.ids = new Set();
  const rs = _virt.rows;
  for(let i=0;i<rs.length;i++) _virt.ids.add(String(rs[i].id));
}
function virtIdsSync(){
  if(!_virt.ids || _virt.ids.size !== _virt.rows.length) virtIdsReset();
  return _virt.ids;
}
// 丢掉表尾一行（cap 截断），同步 id 索引
function virtIdDrop(){
  const f = _virt.rows.pop();
  if(f) _virt.ids.delete(String(f.id));
  return f;
}
// 重建「应展示列表」：排序 + 筛选。
// 显示条数上限：
// · 实时会话 tab：同样**不截断**（内存侧由 MAX_STATE 兜底），
// 避免一次性往 _virt.rows 里塞过多对象；
// · 历史批次 tab：**不截断**。历史条数不设上限，靠虚拟滚动只渲染视口内的几十行，
// 所以几万条也只是 _virt.rows 里多个数组引用，不产生 DOM 压力。
// 大集合的过滤走**时间片**（SPEC §3-5 / §3-10）：每块最多跑 ~8ms 就交还主线程
// （setTimeout(0) 续跑），期间状态栏显示「搜索中…」。5000 条同步扫描会阻塞输入事件，
// 切片后单次占用有界，输入保持跟手；小集合（<= VIRT_SLICE_MIN）保持同步快路径（行为不变）。
const VIRT_SLICE_MIN = 4000;
let _virtRebuildToken = 0;
let _findBusy = false;
function setFindBusy(b){
  _findBusy = !!b;
  const el = $('#stShown');
  if(el && _findBusy) el.textContent = QI18N.t('fl.searching');
}
function virtRebuildRows(resolveTargetST){
  const arr = sortedFlows();
  const cap = rowCap();   // B7：载入更早后会抬高（见 rowCap 注释）
  if(arr.length <= VIRT_SLICE_MIN){
    _virtRebuildToken++;            // 作废在途的分块任务
    if(_findBusy) setFindBusy(false);
    const out = [];
    for(let i=0;i<arr.length && out.length<cap;i++){
      if(passFilter(arr[i])) out.push(arr[i]);
    }
    _virt.rows = out;
    virtIdsReset();
    return out;
  }
  // 大集合：先快照（避免迭代途中 SSE 追加打乱下标），再分块过滤。
  const snap = arr.slice();
  const token = ++_virtRebuildToken;
  setFindBusy(true);
  const out = [];
  let i = 0;
  const step = () => {
    if(token !== _virtRebuildToken) return;   // 已被更新的重建取代
    const t0 = performance.now();
    while(i < snap.length && out.length < cap){
      if(passFilter(snap[i])) out.push(snap[i]);
      i++;
      if((i & 63) === 0 && performance.now() - t0 > 8) break;   // 每 64 条量一次时间
    }
    if(i < snap.length && out.length < cap){ setTimeout(step, 0); return; }
    _virt.rows = out;
    virtIdsReset();
    setFindBusy(false);
    const targetST = (typeof resolveTargetST === 'function') ? resolveTargetST() : null;
    if(typeof targetST === 'number' && isFinite(targetST)){
      virtRender(true, targetST);
    }else{
      const w = $('.tablewrap');
      if(w){
        const estMax = Math.max(0, Math.round(out.length * (_virt.step || VIRT_DEFAULT_STEP)) - (w.clientHeight || 0));
        if(w.scrollTop > estMax) w.scrollTop = estMax;
      }
      virtRender(true);
    }
    virtClampListScroll();
    updateListStats(out.length);
    if(typeof updateSelCount === 'function') updateSelCount();
  };
  setTimeout(step, 0);
  return null;
}

// ---------- 列表行悬停----------
// 旧实现（10-22 / 10-23 / 11-01 三代累积）的三个代价：
// ① 每次 mousemove 都 elementFromPoint + tr.offsetParent（两次布局读），
// 且「没换行」的短路写在这两次读**之后** ⇒ 每次移鼠标都可能强制一次同步布局；
// ② 靠给 <tr> 换 background 触发**整行重绘**（一行 10 个格子、含 2~3 个内联 SVG 图标），
// 鼠标跨行扫过 = 每秒几十次整行重绘 ⇒ 用户感受到的「粘手」；
// ③ 为了保住 :hover 而在重建时 replaceWith 换节点（grabHoverRow/restoreHoverRow）。
// 新实现：
// ① 事件委派：mouseover 只在**换行**时做事，直接读 e.target.closest('tr')，零 hit-test；
// ② 视觉：一条绝对定位的 #rowHoverBar 用 transform 移位（合成层，零行内重绘）；
// ③ 只有「渲染/批量插入可能让整行位移」时才用一次 elementFromPoint 校正，
// 且经 rAF 合并（≤1 次/帧，而不是 ≤1 次/事件）；
// ④ 滚动期间隐藏高亮条（滚动时指针下的行本来就在变；主流大表格同做法）。
// `.row-hover` class 保留：它只是「哪一行正被悬停」的状态标记，不再参与上色。
let _hoverRowId = null;
let _hoverX = -1, _hoverY = -1;
let _hoverFixRaf = 0;
let _hoverBarHidden = false;

function hoverBarEl(){
  let bar = document.getElementById('rowHoverBar');
  if(bar) return bar;
  const sc = document.querySelector('.tablewrap');
  if(!sc) return null;
  bar = document.createElement('div');
  bar.id = 'rowHoverBar';
  sc.insertBefore(bar, sc.firstChild);
  return bar;
}
function hoverRowById(id){
  const body = document.getElementById('flowBody');
  if(!body || !id) return null;
  return body.querySelector('tr[data-id="' + CSS.escape(String(id)) + '"]');
}
function moveHoverBar(tr){
  hideHoverBar(); return;
  const bar = hoverBarEl();
  const table = document.getElementById('flowTable');
  if(!bar || !table || !tr || !tr.isConnected){ hideHoverBar(); return; }
  const rb = table.getBoundingClientRect();
  const rt = tr.getBoundingClientRect();
  if(!rt.height){ hideHoverBar(); return; }
  bar.style.width  = Math.round(rb.width) + 'px';
  bar.style.height = Math.round(rt.height) + 'px';
  bar.style.transform = 'translate3d(' + Math.round(rt.left - rb.left) + 'px,' + Math.round(rt.top - rb.top) + 'px,0)';
  bar.style.opacity = '1';
  _hoverBarHidden = false;
}
function hideHoverBar(){
  _hoverBarHidden = true;
  const bar = document.getElementById('rowHoverBar');
  // ：隐藏时必须把位置/高度一并复位 —— 它是 .tablewrap 里的绝对定位元素，
  // 只设透明时 transform 还停在旧行位置，会把滚动区撑高（清空 / 筛短后下面一大片空白）。
  if(bar){ bar.style.opacity = '0'; bar.style.removeProperty('transform'); bar.style.removeProperty('height'); }
}
// 设定当前悬停行（tr 为 null ⇒ 清除）。force=false 且 id 未变时直接返回（行内移动不写 DOM）。
function setHoverRow(tr, force){
  const id = tr ? String(tr.dataset.id) : '';
  if(!force && id === String(_hoverRowId || '')){
    if(id && _hoverBarHidden) moveHoverBar(tr);   // 滚动后回到同一行：把条子补出来
    return;
  }
  const prev = _hoverRowId ? hoverRowById(_hoverRowId) : null;
  if(prev) prev.classList.remove('row-hover');
  _hoverRowId = id || null;
  if(id){ tr.classList.add('row-hover'); moveHoverBar(tr); }
  else hideHoverBar();
}
// 按鼠标最后落点校正一次（渲染/批量插入后由 scheduleHoverFix 调用）。
function applyHoverClass(){
  if(_hoverX < 0){ if(_hoverRowId) setHoverRow(null, true); else hideHoverBar(); return; }
  const el = document.elementFromPoint(_hoverX, _hoverY);
  const tr = el && el.closest ? el.closest('tr[data-id]') : null;
  setHoverRow((tr && tr.offsetParent !== null) ? tr : null, true);
}
function scheduleHoverFix(){
  if(_hoverFixRaf) return;
  _hoverFixRaf = requestAnimationFrame(()=>{ _hoverFixRaf = 0; applyHoverClass(); });
}
function trackHoverRow(){
  const body = document.getElementById('flowBody');
  if(!body || body.dataset.hoverTracked) return;
  body.dataset.hoverTracked = '1';
  hoverBarEl();
  body.addEventListener('mouseover', (e)=>{
    _hoverX = e.clientX; _hoverY = e.clientY;
    const tr = (e.target && e.target.closest) ? e.target.closest('tr[data-id]') : null;
    if(tr) setHoverRow(tr);
  }, { passive: true });
  body.addEventListener('mouseleave', ()=>{
    _hoverX = -1; _hoverY = -1;
    setHoverRow(null, true);
  }, { passive: true });
  // 滚动时指针下的行会变：先隐藏条子（一帧一次），停下后由 mouseover / scheduleHoverFix 恢复。
  const sc = document.querySelector('.tablewrap');
  if(sc && !sc.dataset.hoverScrollBound){
    sc.dataset.hoverScrollBound = '1';
    let pend = false;
    sc.addEventListener('scroll', ()=>{
      if(pend) return;
      pend = true;
      requestAnimationFrame(()=>{
        pend = false;
        // 滚动期间指针下的行本来就在变：按「隐藏」口径同时清掉标记，
        // 避免留下一个看不见却很「旧」的 row-hover 让别的逻辑误判。
        if(_hoverRowId) setHoverRow(null, true);
      });
    }, { passive: true });
  }
}
