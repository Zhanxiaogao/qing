// ---------- 渲染详情 ----------
// 详情按需从内核拉完整内容（含 Body），列表里只有摘要。
// 性能：超大 Body 只渲染前 DETAIL_MAX 字节，避免一次性塞入超长文本导致页面卡死。
const DETAIL_MAX = 200 * 1024; // 详情面板单段最多渲染 200KB

function clipBody(s){
  if(!s) return { text:QI18N.t('db.empty_paren'), clipped:false, total:0 };
  if(s.length <= DETAIL_MAX) return { text:s, clipped:false, total:s.length };
  return { text:s.slice(0, DETAIL_MAX), clipped:true, total:s.length };
}

function bodyBlock(title, raw){
  const c = clipBody(raw);
  const tip = c.clipped
    ? `<div class="u-warn-tip">${esc(QI18N.t('db.oversize_kb', { shown: (DETAIL_MAX/1024)|0, total: (c.total/1024)|0 }))}</div>`
    : '';
  return `<div class="section"><h4>${title}</h4>${tip}<pre class="code">${esc(c.text)}</pre></div>`;
}

// ==================== 响应体多视图渲染（本轮 UI 优化） ====================
// 渲染上限：避免超大响应把 DOM 撑爆导致卡死。
// ：单视图上限 256KB → 64KB。实测 256KB 乱码要 1.03s、生成 1.5 万节点。
const VIEW_MAX = 64 * 1024;
const HEX_MAX  = 16 * 1024;    // Hex 视图最多渲染 16KB（每行 16 字节，行数很多）
const HL_MAX_JSON  = 64 * 1024;   // JSON/XML 着色上限
const HL_MAX_OTHER = 64 * 1024;   // : 32KB -> 64KB（实测 js 64KB 仅 180ms）
const HL_BUDGET_MS = 30;          // 单次着色时间预算（超出则后续不再着色）
const QHL_SYNC_MAX = 12 * 1024;   // 超过该体积且未命中缓存时交由 Web Worker 异步着色，避免阻塞主线程

let _qhlWorker = null;
let _qhlWorkerFailed = false;
let _qhlJobSeq = 0;
const _qhlPendingJobs = new Map(); // jobId -> task spec
const _qhlInFlight = new Map();    // jobId -> resolve/reject

function qhlCanUseWorker(){
  if(_qhlWorkerFailed || typeof Worker !== 'function') return false;
  if(typeof location === 'object' && location.protocol === 'file:') return false;
  return true;
}

function getHLWorker(){
  if(!qhlCanUseWorker()) return null;
  if(_qhlWorker) return _qhlWorker;
  try{
    const base = (typeof CORE === 'string' && CORE) ? CORE : '';
    const w = new Worker(base + '/web/js/detail_hl_worker.js');
    w.onmessage = function(ev){
      const msg = ev && ev.data;
      if(!msg || !msg.id) return;
      const cb = _qhlInFlight.get(msg.id);
      if(!cb) return;
      _qhlInFlight.delete(msg.id);
      cb.resolve(msg);
    };
    w.onerror = function(){
      _qhlWorkerFailed = true;
      try{ w.terminate(); }catch(_e){}
      _qhlWorker = null;
      _qhlInFlight.forEach(cb => cb.reject(new Error('worker error')));
      _qhlInFlight.clear();
    };
    _qhlWorker = w;
    return w;
  }catch(_e){
    _qhlWorkerFailed = true;
    return null;
  }
}

function qhlRunWorker(payload){
  const w = getHLWorker();
  if(!w) return Promise.reject(new Error('worker unavailable'));
  const id = ++_qhlJobSeq;
  return new Promise((resolve, reject) => {
    _qhlInFlight.set(id, { resolve, reject });
    try{
      w.postMessage(Object.assign({}, payload, { id }));
    }catch(err){
      _qhlInFlight.delete(id);
      reject(err);
    }
  });
}

function qhlRegisterAsyncJob(spec){
  const jid = 'qhl-' + (++_qhlJobSeq);
  _qhlPendingJobs.set(jid, spec);
  if(_qhlPendingJobs.size > 16){
    const first = _qhlPendingJobs.keys().next().value;
    _qhlPendingJobs.delete(first);
  }
  return jid;
}

// 单行展示上限：压缩成一行的 JS/JSON/Base64 动辄几百 KB，整行塞进单行 DOM 会让 Skia 文本塑形与绘制阻塞 500ms+；
// 首帧展示前 12KB（已覆盖十余屏宽度）并附按需展开徽标，复制 / 下载 / Ctrl+A / 搜索仍完整使用原文。
const QHL_LINE_RENDER_CAP = 12 * 1024;
const RAW_VIRT_MIN_LINES = 300;
const QHL_LONG_LINES = new Map();
const QHL_LONG_LINES_MAX = 128;
let _qhlLongLineSeq = 0;

function qhlRememberLongLine(raw){
  const id = 'ql' + (++_qhlLongLineSeq);
  QHL_LONG_LINES.set(id, raw);
  while(QHL_LONG_LINES.size > QHL_LONG_LINES_MAX){
    const first = QHL_LONG_LINES.keys().next().value;
    if(first === undefined) break;
    QHL_LONG_LINES.delete(first);
  }
  return id;
}

function qhlLineSizeLabel(n){
  if(n >= 1024 * 1024) return (n / (1024 * 1024)).toFixed(2) + ' MB';
  if(n >= 1024) return (n / 1024).toFixed(1) + ' KB';
  return n + ' B';
}

function qhlLineHtmlWithCap(raw, hlHtml, lang){
  const s = String(raw == null ? '' : raw);
  if(s.length <= QHL_LINE_RENDER_CAP){
    return (hlHtml != null) ? hlHtml : esc(s);
  }
  const head = s.slice(0, QHL_LINE_RENDER_CAP);
  const headHtml = (!qhlGiantToken(head) && lang && lang !== 'plain')
    ? qhlLines(head, lang).join('')
    : esc(head);
  const lid = qhlRememberLongLine(s);
  return headHtml + ` <span class="vbody-foldsum qhl-line-more" role="button" tabindex="0" data-qhl-full="${lid}" data-tip="${esc(QI18N.t('db.click_expand_line'))}">${esc(QI18N.t('db.line_more', { size: qhlLineSizeLabel(s.length) }))}</span>`;
}

function qhlBindLongLineExpand(rootEl){
  if(!rootEl || rootEl._qhlLongLineBound) return;
  rootEl._qhlLongLineBound = true;
  const expand = (badge) => {
    const lid = badge.getAttribute('data-qhl-full');
    if(!lid) return;
    const full = QHL_LONG_LINES.get(lid);
    if(full == null) return;
    const host = badge.closest('.rawtext, .jcontent');
    if(host) host.textContent = full;
  };
  rootEl.addEventListener('click', (e) => {
    const b = e.target && e.target.closest ? e.target.closest('.qhl-line-more[data-qhl-full]') : null;
    if(b && rootEl.contains(b)){ e.stopPropagation(); expand(b); }
  });
  rootEl.addEventListener('keydown', (e) => {
    if(e.key !== 'Enter' && e.key !== ' ') return;
    const b = e.target && e.target.closest ? e.target.closest('.qhl-line-more[data-qhl-full]') : null;
    if(b && rootEl.contains(b)){ e.preventDefault(); e.stopPropagation(); expand(b); }
  });
}
window.qhlLineHtmlWithCap = qhlLineHtmlWithCap;
window.qhlBindLongLineExpand = qhlBindLongLineExpand;

function buildJsonRowsHTML(rawLines, hlLines, fromIdx, toIdx){
  const start = Math.max(0, fromIdx || 0);
  const end = Math.min(rawLines.length, toIdx == null ? rawLines.length : toIdx);
  let rows = '';
  for(let idx = start; idx < end; idx++){
    const ln = qhlLineHtmlWithCap(rawLines[idx], hlLines ? hlLines[idx] : null, 'json');
    const trimmed = rawLines[idx].trim();
    const isOpen = /[{[]\s*$/.test(trimmed);
    const fold = isOpen ? '<span class="jfold" data-ln="'+idx+'">▾</span>' : '<span class="jfold leaf">▾</span>';
    rows += `<div class="jrow"><span class="jln">${idx + 1}</span>${fold}<span class="jcontent">${ln || ' '}</span></div>`;
  }
  return rows;
}

function buildRawRowsHTML(rawLines, hlLines, fromIdx, toIdx, lang, lineOffset){
  const start = Math.max(0, fromIdx || 0);
  const end = Math.min(rawLines.length, toIdx == null ? rawLines.length : toIdx);
  const off = Number(lineOffset) || 0;
  let rows = '';
  for(let idx = start; idx < end; idx++){
    const ln = rawLines[idx];
    let cls = 'rawtext';
    if(!off){
      if(idx === 0 && /^HTTP\//.test(ln)) cls += ' hl-head';
      else if(ln.indexOf(':') > 0 && /^[A-Za-z0-9-]+:/.test(ln)) cls += ' hl-head';
      else if(ln.trim() === '') cls += ' hl-sep';
    }
    const inner = qhlLineHtmlWithCap(ln, hlLines ? hlLines[idx] : null, lang);
    rows += `<div class="rawrow"><span class="rawln">${off + idx + 1}</span><span class="${cls}">${inner || ' '}</span></div>`;
  }
  return rows;
}

// 将大量语法高亮行分片挂载到容器：首帧先铺 300 行覆盖首屏，剩余按帧增量追加，消除千行一次性回写引发的数百毫秒强制布局。
const QHL_MOUNT_FIRST = 300;
const QHL_MOUNT_CHUNK = 400;
function qhlBindFoldDelegation(el){
  if(!el || el._qhlFoldDelegated) return;
  el._qhlFoldDelegated = true;
  el.addEventListener('click', (e) => {
    const fb = e.target && e.target.closest ? e.target.closest('.jfold:not(.leaf)') : null;
    if(fb && el.contains(fb) && typeof foldJSONRow === 'function') foldJSONRow(fb);
  });
}
function qhlAppendChunked(container, el, gen, rawLines, hlLines, buildFn, startIdx, lang, lineOffset){
  let cursor = startIdx;
  const total = rawLines.length;
  const step = () => {
    if(!el.isConnected || !container.isConnected || el._qhlMountGen !== gen) return;
    const next = Math.min(total, cursor + QHL_MOUNT_CHUNK);
    const tpl = document.createElement('template');
    tpl.innerHTML = buildFn(rawLines, hlLines, cursor, next, lang, lineOffset);
    container.appendChild(tpl.content);
    cursor = next;
    if(cursor < total){
      requestAnimationFrame(step);
    }
  };
  requestAnimationFrame(step);
}

function flushAsyncHLJobs(rootEl){
  const scope = rootEl || document;
  const targets = scope.querySelectorAll ? scope.querySelectorAll('[data-qhl-job]') : [];
  if(!targets.length) return;
  targets.forEach((el) => {
    const jid = el.getAttribute('data-qhl-job');
    if(!jid) return;
    const spec = _qhlPendingJobs.get(jid);
    if(!spec) return;
    _qhlPendingJobs.delete(jid);
    const run = (spec.kind === 'json')
      ? qhlRunWorker({ op: 'jsonPrettyHl', text: spec.text, maxLen: spec.maxLen || 0, doHl: spec.doHl !== false })
      : qhlRunWorker({ op: 'hl', code: spec.text, lang: spec.lang || 'plain' });
    run.then((res) => {
      if(!res || !res.ok || !el.isConnected || el.getAttribute('data-qhl-job') !== jid) return;
      el.removeAttribute('data-qhl-job');
      const gen = (el._qhlMountGen || 0) + 1;
      el._qhlMountGen = gen;
      const host = el.closest('#reqBody, #respBody') || el.parentElement;
      const prevTop = host ? host.scrollTop : 0;
      if(spec.kind === 'json'){
        const rawLines = res.rawLines || [];
        const hlLines = res.lines || [];
        if(spec.cacheKey){
          codeCachePut(spec.cacheKey, {
            isJson: !!res.isJson,
            prettyLen: res.prettyLen || 0,
            clipped: !!res.clipped,
            rawLines: rawLines,
            lines: hlLines,
            size: spec.text.length
          });
        }
        const tip = res.clipped
          ? `<div class="det-note muted">${esc(QI18N.t('db.oversize_kb', { shown: (VIEW_MAX/1024)|0, total: ((res.prettyLen || spec.text.length)/1024)|0 }))}</div>`
          : '';
        const notJson = res.isJson ? '' : `<div class="det-note muted">${esc(QI18N.t('db.not_json_raw'))}</div>`;
        const firstEnd = rawLines.length > QHL_MOUNT_FIRST + 100 ? QHL_MOUNT_FIRST : rawLines.length;
        const rows = buildJsonRowsHTML(rawLines, hlLines, 0, firstEnd);
        el.innerHTML = tip + notJson + `<div class="json-view">${rows}</div>`;
        qhlBindFoldDelegation(el);
        if(firstEnd < rawLines.length){
          const jv = el.querySelector('.json-view');
          if(jv) qhlAppendChunked(jv, el, gen, rawLines, hlLines, buildJsonRowsHTML, firstEnd);
        }
      } else {
        const hlLines = res.lines || [];
        const rawLines = spec.rawLines || spec.text.split('\n');
        if(spec.cacheKey){
          codeCachePut(spec.cacheKey, { lines: hlLines, capped: !!spec.capped, colored: true, size: spec.text.length });
        }
        const firstEnd = rawLines.length > QHL_MOUNT_FIRST + 100 ? QHL_MOUNT_FIRST : rawLines.length;
        const lineOff = Number(spec.lineOffset) || 0;
        el.innerHTML = buildRawRowsHTML(rawLines, hlLines, 0, firstEnd, spec.lang, lineOff);
        if(firstEnd < rawLines.length){
          qhlAppendChunked(el, el, gen, rawLines, hlLines, buildRawRowsHTML, firstEnd, spec.lang, lineOff);
        }
      }
      // prevTop 为 0 时跳过写回，避免在刚插入大量 DOM 后同步写 scrollTop 强制触发布局重算。
      if(host && prevTop > 0){
        requestAnimationFrame(() => {
          if(el.isConnected && el._qhlMountGen === gen) host.scrollTop = prevTop;
        });
      }
    }).catch(() => {
      // Worker 不可用时保持首帧已渲染的纯文本可读态，不阻塞主线程。
    });
  });
}
window.flushAsyncHLJobs = flushAsyncHLJobs;
// ===== 大文本闸门 / 纯文本降级=====
// 性能保护：对超大原始内容启用分段/虚拟渲染避免主线程卡顿
// · 响应体：>10MiB 需双击才加载（实测落在
// · 原始页：>16MiB 报文体变 <...>（实测 16MiB 可渲染 / +1B 变占位）
// 第二档「数据过大，请下载后查看」（i18n editorPayloadOversize）阈值未知，本轮不实现。
const LARGE_BODY_MAX = 10 * 1024 * 1024;   // 10,485,760 B
const LARGE_RAW_MAX  = 16 * 1024 * 1024;   // 16,777,216 B
// 纯文本降级：超过 VIEW_MAX（64KB）不再截断，改为整段 <pre>（无行号/无着色/无折叠）。
// 实测：10MB <pre> 首次布局 ~858ms；逐行 DOM 64KB ≈ 33ms 且
// 节点数随行数线性增长（10MB ≈ 40 万节点）⇒ 大文本必须收敛到单节点。
function bodyTextLen(f, text){
  return Math.max(Number((f && f.respBodySize) || 0), String(text == null ? '' : text).length);
}
function respBodyOver(f, limit){ return bodyTextLen(f, (f && f.respBody) || '') > limit; }
// 去截断：服务端还有可补读的正文 = 被 ?lite=1 剥离，或有落盘文件。
// 若既非 lite 又无落盘文件，说明内存副本已是全部可用内容，无需再请求 /body/decoded。
function respPartial(f){
  if(!f || f.pending || f.isWebSocket) return false;
  if(isRespBodyLite(f)) return true;
  return !!f.respBodyFile;
}
function autoRespBodyReadable(f){
  if(!f) return false;
  if(f.tunnel === true && !f.respBodyFile) return false;
  return true;
}

function reqPartial(f){
  if(!f || f.pending) return false;
  if(isReqBodyLite(f)) return true;
  return !!f.reqBodyFile;
}
function reqBodyOver(f, limit){
  return Math.max(Number((f && f.reqBodySize) || 0), String((f && f.reqBody) || '').length) > limit;
}
function renderPlainTextHTML(text, lang, split, bodyLang){
  // ：带语言标记，>64KB 时由 bindPlainTextHL 做视口着色（此前整段无颜色）。
  // ：原文页是「头 + 空行 + 体」，体拼在最后 ⇒ split = 体的起点（字符偏移）。
  // 有了 split，视口着色就能**分段**：头用 http 语法、体用 Content-Type 判出的真语言
  // （以前整份报文都用 http ⇒ 大正文只能纯文本，用户报的「原始页没配色」）。
  const sp = Number(split) || 0;
  const extra = sp > 0 ? ` data-qhlsplit="${sp}" data-qhlbody="${esc(bodyLang || '')}"` : '';
  return `<div class="plain-view"><pre class="plain-pre" data-qhlang="${esc(lang || 'plain')}"${extra}>${esc(String(text == null ? '' : text))}</pre></div>`;
}
function largeTextGateHTML(id, hint){
  return `<div class="largetext-gate" id="${id}" title="${esc(hint)}"><span>${esc(hint)}</span></div>`;
}
// 加载完整正文：优先取落盘的完整正文（/body/decoded，已按 Content-Encoding 解码）；
// 读取失败时：自动补读（opts.silent）静默退回内存副本/空态，不弹 toast；手动双击才提示。
async function loadLargeRespText(f, which, side, opts){
  if(!f || f._largeLoading) return;
  const isReq = side === 'req';
  const silent = !!(opts && opts.silent);
  const flag = isReq ? '_largeReqRawLoaded' : (which === 'raw' ? '_largeRawLoaded' : '_largeBodyLoaded');
  f._largeLoading = true;
  try{
    const kept = Number((isReq ? f.reqBodyKept : f.respBodyKept) || 0), total = Number((isReq ? f.reqBodySize : f.respBodySize) || 0);
    const partial = (isReq ? !!f.reqBodyFile : !!f.respBodyFile) || (isReq ? isReqBodyLite(f) : isRespBodyLite(f)) || (kept > 0 && total > 0 && kept < total);
    if(!(isReq ? f.reqBody : f.respBody) || partial){
      const r = await fetch(flowApiBase(f.id, flowSource(f)) + '/body/decoded' + (isReq ? '?side=req' : ''));
      if(!r.ok){
        const d = await r.json().catch(() => ({}));
        throw new Error((d && d.error) || ('HTTP ' + r.status));
      }
      const buf = new Uint8Array(await r.arrayBuffer());
      const _txt = new TextDecoder('utf-8').decode(buf);
      if(isReq) f.reqBody = _txt; else f.respBody = _txt;
    }
    f[flag] = true;
  }catch(e){
    const msg = (e && e.message) || String(e);
    if(isReq ? f.reqBody : f.respBody){
      f[flag] = true;
      if(!silent) toast(QI18N.t('db.full_body_unavail', { msg: msg }));
    } else if(!silent){
      toast(QI18N.t('db.load_fail_msg', { msg: msg }));
    }
  }finally{
    f._largeLoading = false;
    if(typeof syncLoadedBodyToCache === 'function') syncLoadedBodyToCache(f, isReq ? 'req' : 'resp');
    const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, isReq ? 'req' : 'resp') : (state._detailCache === f ? f : null);
    if(cur) renderDetailBody(cur);
  }
}

// ===== 二进制/乱码判定=====
// 口径参考：isBinaryFile（VS Code 系，前 512B 不可打印 >10%）/ git（前 8000B 有 NUL）。
// 有原始字节就优先按字节判；没有时退化为字符启发。
function binReasonFromBytes(bytes){
  if(!bytes || !bytes.length) return '';
  const b = bytes;
  if(b.length >= 3 && b[0] === 0xEF && b[1] === 0xBB && b[2] === 0xBF) return '';
  if(b.length >= 2 && ((b[0] === 0xFF && b[1] === 0xFE) || (b[0] === 0xFE && b[1] === 0xFF))) return '';
  const head = b.subarray(0, Math.min(b.length, 8000));
  try{ new TextDecoder('utf-8', { fatal: true }).decode(head); }
  catch(e){ return QI18N.t('db.invalid_utf8'); }
  for(let i = 0; i < head.length; i++){ if(head[i] === 0) return QI18N.t('db.nul_byte'); }
  const scan = Math.min(b.length, 512);
  let bad = 0;
  for(let i = 0; i < scan; i++){ const c = b[i]; if(c < 7 || (c > 14 && c < 32)) bad++; }
  if(scan && bad * 100 / scan > 10) return QI18N.t('db.unprintable_pct', { pct: Math.round(bad * 100 / scan) });
  return '';
}

function binReasonFromText(text){
  const s = String(text || '');
  if(!s) return '';
  if(s.indexOf('\u0000') >= 0) return QI18N.t('db.nul_char');
  const n = Math.min(s.length, 8000);
  let ctrl = 0, fffd = 0;
  for(let i = 0; i < n; i++){
    const c = s.charCodeAt(i);
    if(c === 0xFFFD) fffd++;
    else if(c < 9 || (c > 13 && c < 32)) ctrl++;
  }
  if(fffd * 1000 / n > 5) return QI18N.t('db.repl_char_pct', { pct: Math.round(fffd * 1000 / n) / 10 });
  if(ctrl * 1000 / n > 50) return QI18N.t('db.ctrl_char_pct', { pct: Math.round(ctrl * 1000 / n) / 10 });
  return '';
}

// 只解前 n 字节（base64 4 字符 → 3 字节），避免为嗅探把几十 MB 全解一遍
function firstBytes(b64, n){
  try{
    if(!b64 || typeof b64 !== 'string') return null;
    const need = Math.ceil((n || 8192) * 4 / 3);
    let s = b64.slice(0, need);
    s = s.slice(0, s.length - (s.length % 4));
    return s ? bytesFromBase64(s) : null;
  }catch(e){ return null; }
}

function classifyBody(text, bytes, ct, url){
  const t = String(ct || '').toLowerCase();
  if(BINARY_CT_RE.test(t)) return { kind: 'binary', reason: QI18N.t('db.ct_binary'), lang: 'plain' };
  const r = binReasonFromBytes(bytes) || binReasonFromText(text);
  if(r) return { kind: 'binary', reason: r, lang: 'plain' };
  return { kind: 'text', reason: '', lang: pickLang(ct, text, url) };
}

function binPlaceholder(reason){
  return '<div class="det-scroll"><div class="empty-hdr empty-hdr-bin">'
    + QI18N.t('db.bin_detected_html', { reason: reason ? ' (' + esc(reason) + ')' : '' }) + '</div></div>';
}

// ===== 着色结果缓存（每流 16 条 LRU / 总量 8MB）=====
const CODE_CACHE = new Map();
const CODE_CACHE_MAX = 16;
const CODE_CACHE_TOTAL = 8 * 1024 * 1024;
const CODE_SLOW = new Set();
const CODE_SLOW_MAX = 256;
function codeSlowAdd(key){
  if(!key || CODE_SLOW.has(key)) return;
  if(CODE_SLOW.size >= CODE_SLOW_MAX){
    const oldest = CODE_SLOW.values().next().value;
    if(oldest !== undefined) CODE_SLOW.delete(oldest);
  }
  CODE_SLOW.add(key);
}
function codeSlowClear(){ CODE_SLOW.clear(); }
let codeCacheBytes = 0;

function codeCacheKey(flowId, part, text){
  const s = String(text || '');
  return (flowId || '') + '|' + (part || '') + '|' + s.length + '|' + s.slice(0, 32) + '|' + s.slice(-32);
}
function codeCacheGet(key){
  const hit = CODE_CACHE.get(key);
  if(!hit) return null;
  CODE_CACHE.delete(key); CODE_CACHE.set(key, hit);   // 命中挪到末尾（LRU）
  return hit;
}
function codeCachePut(key, val){
  if(CODE_CACHE.has(key)){ codeCacheBytes -= (CODE_CACHE.get(key).size || 0); CODE_CACHE.delete(key); }
  CODE_CACHE.set(key, val); codeCacheBytes += (val.size || 0);
  while(CODE_CACHE.size > CODE_CACHE_MAX || codeCacheBytes > CODE_CACHE_TOTAL){
    const k0 = CODE_CACHE.keys().next().value;
    codeCacheBytes -= ((CODE_CACHE.get(k0) || {}).size || 0);
    CODE_CACHE.delete(k0);
  }
}

// 统一「按行渲染」入口：截断 → 超限/超时降级 → 缓存
function renderLines(text, lang, key){
  const src = String(text || '');
  const capped = src.length > VIEW_MAX;
  const body = capped ? src.slice(0, VIEW_MAX) : src;
  const hit = key ? codeCacheGet(key) : null;
  if(hit) return hit;
  const limit = (lang === 'json' || lang === 'xml' || lang === 'html') ? HL_MAX_JSON : HL_MAX_OTHER;
  // ：单行/极少行的大正文（压成一行的 JS / CSS / JSON）放宽到 QHL_DENSE_MAX。
  // 以前非 json 语言一律 32KB 一刀切 ⇒ 39KB 的压缩 JS 整段无色（用户报的就是这条）。
  // 实测 js 64KB 180ms / 256KB ~600ms；多行正文仍按原分档（逐行 DOM 才是瓶颈）。
  const dense = body.split('\n').length <= QHL_DENSE_LINES
    && !QHL_NO_DENSE_LANG[String(lang == null ? '' : lang).toLowerCase()]
    && !qhlGiantToken(body);
  const lim = dense ? Math.max(limit, QHL_DENSE_MAX) : limit;
  let lines, colored = false;
  if(body.length > lim || (key && CODE_SLOW.has(key))){
    lines = body.split('\n').map(esc);
  } else {
    const t0 = performance.now();
    lines = qhlLines(body, lang);
    colored = true;
    if(performance.now() - t0 > HL_BUDGET_MS && key) codeSlowAdd(key);
  }
  const val = { lines: lines, capped: capped, colored: colored, size: body.length };
  if(key) codeCachePut(key, val);
  return val;
}

function tryPrettyJSON(text){
  // ：顶层标量（"x" / 123 / true / null）也是合法 JSON，不再只认 { 与 [
  const t = bodySniffHead(String(text || '')).trim();
  if(!t) return null;
  try{
    const o = JSON.parse(t);
    return { obj: o, pretty: JSON.stringify(o, null, 2) };
  }catch(e){ return null; }
}

/* ==== QING-CODE-COLOR-BEGIN ====
   统一代码着色层
   配色基于 highlight.js v11.9 标准主题表，支持深浅双色自适应切换。
   设计：
     · 词法交给 hljs.highlight（整段）；
     · 输出直接用它自己的 .hljs-* 类名，CSS 按 scope 变量生成，不再维护映射表；
     · 按行切分时补未闭合 span，保证行数恒等（详情/原始视图的行号依赖这点）；
     · 未知/超限/出错 ⇒ 只转义，不加任何 span（零回归）。
   ==== */

// 语法高亮核心纯函数（QHL_LANG / QHL_AUTO / qhlLines / qhl / qhlHdrLine 等）已收口至 web/js/detail_hl_core.js（M6）。

/* ==== QING-VIEWPORT-COLOR  ====
   大正文只对**可视窗口**分词/渲染，其余行输出转义纯文本或等高占位：
     · 编辑器叠层（重写正文 / 断点正文 / WS 输入）：窗口外纯文本，行数/高度不变；
     · 详情正文（>64KB）：行虚拟化 —— 只渲染窗口行，上下占位撑高度（带行号/折叠）。
   为什么：本机实测 hljs 全量 64KB 317ms / 128KB 386ms / 256KB 899ms / 512KB 2517ms，
   整段着色会把输入与滚动拖死；highlight.js 官方 README 也建议由调用方自行控制
   「着哪些、何时着」（Custom Usage: highlightElement / configure）。
   ==== */
const QHL_WINDOW_MAX = 64 * 1024;     // ≤ 此值保持原有全量着色
const QHL_WINDOW_BUFFER = 80;         // 窗口上下各多着色的行数（滚动时减少重绘）
/* （用户报「原始页卡几十秒」）：
   ① 单行超过 2 万字符不 tokenize —— 等价 VS Code/Monaco 的 maxTokenizationLineLength=20000；
      实测 300KB 单行混淆 JS 会生成 ~4 万 span，且 white-space:pre 下是一行 30 万像素的行盒，
      一次布局卡几十秒。整段纯文本既保住可读性也不丢性能。
   ② 原始页 >64KB 改走**逐行 DOM**（有行号、折行生效）；行数太多（10MB 级）才退回单 <pre>。 */
const QHL_RAW_MAX_LINES = 50000;          // 原始页逐行渲染的行数上限（超过退回单 <pre>）
const QHL_RAW_COLOR_MAX = 512 * 1024;     // 逐行视图里单次着色上限（512KB ≈ 700ms）
function qhlHasLongLine(src){
  const parts = String(src == null ? '' : src).split('\n');
  for(let i = 0; i < parts.length; i++) if(parts[i].length > QHL_LINE_MAX) return true;
  return false;
}
// 单行巨长正文（压缩 JS/CSS/JSON）专用：窗口行数 ≤ 8 时允许着色到 256KB。
// ⚠ 实测：这个放宽**不能给 http 语法**（详见下面 QHL_NO_DENSE_LANG）。
const QHL_DENSE_LINES = 8;
const QHL_DENSE_MAX = 256 * 1024;

/* 巨型无分隔 token（一行里 ≥4096 个非空白字符）：**一律不着色**。
   实测（hljs 11.9.0，同一份语法）：`GET …` + `k=xxx…` 单行
     4KB 632ms / 8KB 1754ms / 16KB 7.0s / 32KB 30.7s / 65KB 118s —— O(n²)；
   以前 >64KB 直接纯文本， 放宽单行着色后，150KB 请求体实测 471 秒。
   4096 是「最坏 ~0.6s」的上界；正常压缩产物（标识符/标点密集）远小于它。 */
// 口径 = **长「标识符型」连续串**（字母/数字/_/$/非 ASCII），不是「整行无空白」：
// 压缩 JS/JSON 整行也没有空白，但标点密集 ⇒ 安全（实测 74KB 461ms / 200KB 441ms）；
// 真正病态的是长标识符串（`k=xxxx…`），两种口径都命中它。
// ⚠ 复核实测：中文不慢（8192 字 29ms），不能算巨型 ⇒ 去掉 CJK 区段；
// 而 `xxxxxxxx.` 形态**是**二次的（8K 200ms / 32K 2.8s / 64K 11.5s）⇒ `.` `-` 要计入连续串。
// QHL_LINE_MAX / QHL_GIANT_TOKEN_RE / qhlGiantToken 已由 web/js/detail_hl_core.js 提供。

// 「单行放宽到 256KB」只给真语言。http 在 >64KB 上是线性但很贵
// （8KB 646ms / 65KB 3.3s / 131KB 6.9s）；auto/plain/hdr 本来就没必要放宽。
const QHL_NO_DENSE_LANG = { http: 1, auto: 1, plain: 1, text: 1, hdr: 1, '': 1 };

function qhlLineHeight(el){
  try{
    const cs = getComputedStyle(el);
    const lh = parseFloat(cs.lineHeight);
    if(lh > 0) return lh;
    const fs = parseFloat(cs.fontSize) || 13;
    return fs * 1.55;
  }catch(e){ return 18; }
}

// [a,b) 行区间按护栏渲染；render(text, lang) 返回 Promise<html>
// ：worker 已按定板删除，这里残留的 QHL_WORKER_MAX 判断会让**每次 >64KB 视口着色**
// 抛 ReferenceError（/rewriteedit 大正文初始化中断、启动遮罩不消失）。去掉该判断，
// 保留 cap / qhlGiantToken 两道护栏；分词异常由唯一的共用边界 qhlPaintPreWindowed 统一回退。
function qhlRangeHTML(lines, a, b, lang, render){
  if(b <= a) return Promise.resolve('');
  const t = lines.slice(a, b).join('\n');
  const lk = String(lang == null ? '' : lang).toLowerCase();
  const dense = (b - a <= QHL_DENSE_LINES) && !QHL_NO_DENSE_LANG[lk];
  const cap = dense ? QHL_DENSE_MAX : QHL_WINDOW_MAX;
  if(t.length > cap || qhlGiantToken(t)) return Promise.resolve(esc(t));
  return render(t, lk).catch(function(){ return qhlLines(t, lk).join('\n'); });
}

// 把 src 的 [start,end) 行着色，其余行纯文本；返回完整 HTML（行数与原文恒等）。
// splitLine >= 0 时线段分两段：头（headLang）+ 体（bodyLang）。返回 Promise。
function qhlWindowHTML(src, start, end, headLang, splitLine, bodyLang){
  const lines = String(src == null ? '' : src).split('\n');
  const n = lines.length;
  start = Math.max(0, Math.min(start, n));
  end = Math.max(start, Math.min(end, n));
  // ：worker 已按用户定板删除（原始页改逐行后每帧只着几十行，同步足够快）。
  const render = function(t, lk){ return Promise.resolve(qhlLines(t, lk).join('\n')); };
  const tailHTML = function(){ return (end < n) ? ((end > start ? '\n' : '') + esc(lines.slice(end).join('\n'))) : ''; };
  let html = '';
  if(start > 0) html += esc(lines.slice(0, start).join('\n')) + '\n';
  if(end > start){
    const sl = Number(splitLine);
    if(sl > start && sl < end){
      return Promise.all([qhlRangeHTML(lines, start, sl, headLang, render),
                          qhlRangeHTML(lines, sl, end, bodyLang, render)]).then(function(parts){
        return html + parts[0] + '\n' + parts[1] + tailHTML();
      });
    }
    const one = (sl > 0 && sl <= start) ? bodyLang : headLang;
    return qhlRangeHTML(lines, start, end, one, render).then(function(mid){
      return html + mid + tailHTML();
    });
  }
  return Promise.resolve(html + tailHTML());
    // 压缩成一行的 JSON（>64KB）整窗口仍是一行：照样全量分词就没意义了 ⇒ 纯文本。
    // 正常格式化的正文窗口只有几 KB，照常着色。
}

// 共用视口着色的**唯一**失败出口：详情纯文本 / 重写编辑窗 / 断点·WS 编辑器
// 都走 qhlPaintPreWindowed。失败只降级成「完整原文」，并把**固定文案 + 阶段 + 异常类型**
// 记进 window.__qhlFail —— 不记 message / 堆栈 / 正文派生内容（语法引擎可能把正文片段
// 塞进异常文本）。用 err.name 而不是 err.message 就是为了不把正文带出去。
function qhlNoteFallback(where, err){
  try{
    // err.name 是可变字符串（可能被塞进正文片段）⇒ 只映射成固定标签，不原样透出
    const n = (err && err.name);
    const type = (n === 'ReferenceError' || n === 'TypeError' || n === 'RangeError' || n === 'SyntaxError') ? n : 'Error';
    window.__qhlFail = { count: ((window.__qhlFail && window.__qhlFail.count) || 0) + 1, where: String(where || ''), type: type };
    if(window.console && console.warn) console.warn('[qhl] highlight failed, fallback to plain @' + window.__qhlFail.where + ' (' + type + ')');
  }catch(e){}
}

// 给一个 <pre> 画视口着色。viewport = {scrollTop, clientHeight}。
// 返回 true = 走了视口模式；false = 文本较短，调用方按原逻辑全量处理。
function qhlPaintPreWindowed(pre, src, lang, viewport){
  if(!pre) return false;
  const text = String(src == null ? '' : src);
  if(text.length <= QHL_WINDOW_MAX){
    // （复核竞态）：同一 pre 从大正文转小正文时，调用方会**同步**改写覆盖层；
    // 这里必须作废在飞的一代（tok 前进 ⇒ 旧 promise 被丢弃；清 busy/text ⇒ 不阻塞、
    // 也不会让下次同文本大正文误判“已画过”）。
    const st = pre._qhlWin;
    if(st){ st.tok = (st.tok || 0) + 1; st.busy = false; st.text = null; }
    return false;
  }
  const lh = qhlLineHeight(pre);
  const vis = Math.max(1, Math.ceil((viewport.clientHeight || 300) / lh) + 1);
  const first = Math.max(0, Math.floor((viewport.scrollTop || 0) / lh));
  const start = Math.max(0, first - QHL_WINDOW_BUFFER);
  const end = first + vis + QHL_WINDOW_BUFFER;
  const splitChar = Number(pre.getAttribute('data-qhlsplit') || 0);
  const bodyLang = pre.getAttribute('data-qhlbody') || lang;
  const st = pre._qhlWin || (pre._qhlWin = {});
  if(st.text === text && st.lang === lang && st.start === start && st.end === end
     && st.split === splitChar && st.bodyLang === bodyLang && !st.busy) return true;
  st.text = text; st.lang = lang; st.start = start; st.end = end;
  st.split = splitChar; st.bodyLang = bodyLang;
  const splitLine = splitChar > 0 ? (text.slice(0, splitChar).match(/\n/g) || []).length : -1;
  const tok = st.tok = (st.tok || 0) + 1;
  st.busy = true;
  // 降级 = 覆盖层写回**完整转义原文**（<pre> 保留换行；textarea / 编辑器本体一律不碰 ⇒
  // 仍可编辑，也不会把着色结果当成正文提交）。tok 已前进的结果一律丢弃，不覆盖新一代异步结果。
  const fail = function(e){
    qhlNoteFallback('paint', e);
    if(st.tok !== tok) return;
    st.busy = false;
    try{
      pre.textContent = text;
      pre.setAttribute('data-qhl-fallback', 'paint');
    }catch(e2){}
  };
  // 先保持原有 esc 全文（renderPlainTextHTML 已经写好），着色结果回来再整体替换 ⇒ 无闪白。
  try{
    qhlWindowHTML(text, start, end, lang, splitLine, bodyLang).then(function(html){
      if(st.tok !== tok) return;            // 过期结果丢弃（滚动中可能连发）
      st.busy = false;
      try{
        pre.innerHTML = html;
        pre.removeAttribute('data-qhl-fallback');
      }catch(e){ fail(e); }
    }).catch(fail);
  }catch(e){ fail(e); }
  return true;
}

/* ---- 详情大正文：行虚拟化（>64KB） ---- */
const VBODY_SRC = new Map();          // vid -> { text, lang }（Ctrl+A 复制全部用）
const VBODY_MAX_ITEMS = 6;
const VBODY_MAX_BYTES = 16 * 1024 * 1024;
let _vbodySeq = 0;

function vbodyTotalBytes(){
  let total = 0;
  for(const rec of VBODY_SRC.values()) total += (rec && rec.text) ? rec.text.length : 0;
  return total;
}

function vbodyRemember(text, lang, extra){
  const vid = 'vb' + (++_vbodySeq);
  const str = String(text == null ? '' : text);
  const rec = { text: str, lang: lang || 'plain' };
  if(extra && Array.isArray(extra.headHtml) && extra.headHtml.length){
    rec.headHtml = extra.headHtml;
  }
  VBODY_SRC.set(vid, rec);
  while(VBODY_SRC.size > 1 && (VBODY_SRC.size > VBODY_MAX_ITEMS || vbodyTotalBytes() > VBODY_MAX_BYTES)){
    const k0 = VBODY_SRC.keys().next().value;
    if(k0 === vid) break;
    VBODY_SRC.delete(k0);
  }
  return vid;
}

// JSON 折叠区间：按花括号/方括号配对（忽略字符串内的括号）。只在用户第一次折叠时计算。
function vbodyJsonFoldRanges(lines){
  const ranges = new Map();
  const stack = [];
  let depth = 0, inStr = false, escChar = false;
  for(let i = 0; i < lines.length; i++){
    const s = lines[i];
    for(let j = 0; j < s.length; j++){
      const c = s[j];
      if(inStr){
        if(escChar) escChar = false;
        else if(c === '\\') escChar = true;
        else if(c === '"') inStr = false;
        continue;
      }
      if(c === '"'){ inStr = true; continue; }
      if(c === '{' || c === '['){ depth++; stack.push({ line:i, depth }); }
      else if(c === '}' || c === ']'){
        if(depth > 0) depth--;
        const o = stack.pop();
        if(o && i > o.line) ranges.set(o.line, i);
      }
    }
  }
  return ranges;
}

// 折叠后的「可见行」表：[{i, end}]，end > i 表示该行折叠了 i..end。
function vbodyBuildRows(lines, fold, collapsed){
  const rows = [];
  for(let i = 0; i < lines.length; i++){
    let end = i;
    if(collapsed.has(i) && fold && fold.has(i)) end = Math.max(i, fold.get(i));
    rows.push({ i, end });
    i = end;
  }
  return rows;
}

function vbodyRowHTML(lines, row, isJson, lang, headHtml, expandedLines){
  const n = row.i + 1;
  // 原始报文页签前段（状态行/请求行 + 头部 + 空行）沿用既有着色 HTML，保证与非虚拟态外观完全一致。
  if(headHtml && row.i < headHtml.length){
    const sepCls = (row.i === headHtml.length - 1) ? ' hl-sep' : '';
    return `<div class="rawrow" data-line="${row.i}"><span class="rawln">${n}</span><span class="rawtext${sepCls}">${headHtml[row.i] || ' '}</span></div>`;
  }
  const raw = lines[row.i] || '';
  const folded = row.end > row.i;
  const isExpanded = !!(expandedLines && expandedLines.has(row.i));
  const overCap = !isExpanded && raw.length > QHL_LINE_RENDER_CAP;
  const visRaw = overCap ? raw.slice(0, QHL_LINE_RENDER_CAP) : raw;
  const expandBadge = overCap
    ? ` <span class="vbody-foldsum qhl-line-more" role="button" tabindex="0" data-vbody-expand="${row.i}" data-tip="${esc(QI18N.t('db.click_expand_line'))}">${esc(QI18N.t('db.line_more', { size: qhlLineSizeLabel(raw.length) }))}</span>`
    : '';
  // 超长单行首帧仅对前 12KB 着色并附展开按钮，避免单行 256KB 生成数万 span 阻塞主线程与 Skia 绘制。
  const canColor = !overCap
    ? (raw.length <= QHL_LINE_RENDER_CAP && !qhlGiantToken(raw))
    : !qhlGiantToken(visRaw);
  if(isJson){
    const inner = canColor ? qhlLines(visRaw, 'json').join('') : esc(visRaw);
    let fold;
    if(folded) fold = `<span class="jfold on" data-line="${row.i}" data-tip="${esc(QI18N.t('db.fold_expand'))}">▸</span>`;
    else if(/[{[]\s*$/.test(visRaw.trim())) fold = `<span class="jfold" data-line="${row.i}" data-tip="${esc(QI18N.t('db.fold_collapse'))}">▾</span>`;
    else fold = '<span class="jfold u-vhide">▾</span>';
    const more = folded ? `<span class="vbody-foldsum"> … (${esc(QI18N.t('db.n_lines', { n: row.end - row.i }))})</span>` : '';
    return `<div class="jrow" data-line="${row.i}"><span class="jln">${n}</span>${fold}<span class="jcontent">${inner || ' '}${expandBadge}${more}</span></div>`;
  }
  let cls = 'rawtext';
  if(!headHtml && lang !== 'sse'){
    if(/^HTTP\//.test(raw)) cls += ' hl-head';
    else if(raw.indexOf(':') > 0 && /^[A-Za-z0-9-]+:/.test(raw)) cls += ' hl-head';
    else if(!raw.trim()) cls += ' hl-sep';
  }
  const inner = (canColor && lang && lang !== 'plain' && lang !== 'sse')
    ? qhlLines(visRaw, lang).join('')
    : esc(visRaw);
  return `<div class="rawrow" data-line="${row.i}"><span class="rawln">${n}</span><span class="${cls}">${inner || ' '}${expandBadge}</span></div>`;
}

function renderVirtualBodyView(text, mode, lang, opts){
  const src = String(text == null ? '' : text);
  const vid = vbodyRemember(src, mode === 'json' ? 'json' : (lang || 'plain'), opts);
  const cls = (mode === 'json') ? 'json-view' : 'raw-view';
  return `<div class="${cls} vbody" data-vid="${vid}">`
    + '<div class="vbody-pad" data-pad="top"></div><div class="vbody-win"></div><div class="vbody-pad" data-pad="bot"></div>'
    + '</div>';
}

// 给当前详情里的 .vbody 挂上滚动重绘（宿主 = #reqBody / #respBody / #restRespBody / #restRawHost）。
function vbodyAttach(host, view, rec){
  const isJson = view.classList.contains('json-view');
  const lines = rec.text.split('\n');
  const headHtml = rec.headHtml || null;
  const win = view.querySelector('.vbody-win');
  const padTop = view.querySelector('[data-pad="top"]');
  const padBot = view.querySelector('[data-pad="bot"]');
  if(!win || !padTop || !padBot) return;
  const collapsed = new Set();
  const expandedLines = new Set();
  let fold = null;
  const getFold = () => { if(!fold) fold = vbodyJsonFoldRanges(lines); return fold; };
  let rows = vbodyBuildRows(lines, null, collapsed);
  // 首帧挂载跳过 getComputedStyle / getBoundingClientRect 强制同步布局，使用默认行高 20.8px 铺满首屏，再于下一帧校准。
  let padT = 0;
  let rowH = 20.8;
  let start = -1, end = -1, raf = 0;

  const viewTop = () => {
    const r = view.getBoundingClientRect(), h = host.getBoundingClientRect();
    return (r.top - h.top) + host.scrollTop + padT;
  };
  const paint = (force, initMode) => {
    const vtop = initMode ? 0 : viewTop();
    const viewH = initMode ? 520 : (host.clientHeight || 400);
    const vis = Math.max(1, Math.ceil(viewH / rowH) + 2);
    const st = initMode ? 0 : (host.scrollTop || 0);
    const first = Math.max(0, Math.floor((st - vtop) / rowH));
    const s = Math.max(0, first - 6);
    const e = Math.min(rows.length, first + vis + 10);
    if(!force && s === start && e === end) return;
    start = s; end = e;
    padTop.style.height = Math.round(s * rowH) + 'px';
    padBot.style.height = Math.round((rows.length - e) * rowH) + 'px';
    let html = '';
    for(let k = s; k < e; k++) html += vbodyRowHTML(lines, rows[k], isJson, rec.lang, headHtml, expandedLines);
    win.innerHTML = html;
  };

  const ac = new AbortController();
  host._vbodyAbort = ac;
  host.addEventListener('scroll', () => {
    if(!raf) raf = requestAnimationFrame(() => { raf = 0; paint(false, false); });
  }, { passive: true, signal: ac.signal });
  window.addEventListener('resize', () => { start = -1; paint(false, false); }, { signal: ac.signal });
  if(typeof ResizeObserver === 'function'){
    let lastH = 0;
    const ro = new ResizeObserver(() => {
      if(!host.isConnected || !view.isConnected){ ro.disconnect(); return; }
      const nh = host.clientHeight;
      if(nh > 0 && nh !== lastH){ lastH = nh; start = -1; paint(false, false); }
    });
    ro.observe(host);
    ac.signal.addEventListener('abort', () => { try{ ro.disconnect(); }catch(_e){} }, { once: true });
  }
  const onExpandLongLine = (btn) => {
    const li = Number(btn.getAttribute('data-vbody-expand'));
    if(!isFinite(li) || li < 0) return;
    expandedLines.add(li);
    start = -1;
    paint(true, false);
  };
  win.addEventListener('click', (e) => {
    const exp = e.target && e.target.closest ? e.target.closest('[data-vbody-expand]') : null;
    if(exp){ e.stopPropagation(); onExpandLongLine(exp); return; }
    const f = e.target.closest('.jfold[data-line]');
    if(!f || !isJson) return;
    const i = Number(f.getAttribute('data-line'));
    const fm = getFold();
    if(!fm.has(i)) return;
    if(collapsed.has(i)) collapsed.delete(i); else collapsed.add(i);
    rows = vbodyBuildRows(lines, fm, collapsed);
    const idx = Math.max(0, rows.findIndex(r => r.i === i));
    start = -1;
    paint(true, false);
    host.scrollTop = viewTop() + idx * rowH - 8;
    start = -1; paint(true, false);
  });
  win.addEventListener('keydown', (e) => {
    if(e.key !== 'Enter' && e.key !== ' ') return;
    const exp = e.target && e.target.closest ? e.target.closest('[data-vbody-expand]') : null;
    if(exp){ e.preventDefault(); e.stopPropagation(); onExpandLongLine(exp); }
  });

  paint(true, true);
  if(typeof requestAnimationFrame === 'function'){
    requestAnimationFrame(() => {
      if(ac.signal.aborted || !host.isConnected || !view.isConnected) return;
      const cs = getComputedStyle(view);
      padT = parseFloat(cs.paddingTop) || 0;
      const el0 = win.firstElementChild;
      let changed = false;
      if(el0){
        const h = el0.getBoundingClientRect().height;
        if(h > 4 && Math.abs(h - rowH) > 0.5){ rowH = h; changed = true; }
      }
      const needEnd = Math.min(rows.length, Math.ceil((host.clientHeight || 400) / rowH) + 12);
      if(changed || needEnd > end){ start = -1; paint(true, false); }
    });
  }
}

function bindVirtualBodies(){
  [$('#reqBody'), $('#respBody'), $('#restRespBody'), $('#restRawHost')].forEach((host) => {
    if(!host) return;
    if(host._vbodyAbort){ try{ host._vbodyAbort.abort(); }catch(e){} host._vbodyAbort = null; }
    const view = host.querySelector('.vbody');
    if(!view) return;
    const rec = VBODY_SRC.get(view.getAttribute('data-vid'));
    if(!rec) return;
    vbodyAttach(host, view, rec);
  });
}

// Ctrl+A：虚拟视图里只有窗口行，直接选 DOM 只能选到几十行。
// ：旧实现把全文塞进隐藏 textarea 再 select —— 2.5MB 实测 9223ms（真因）；
// 改成「临时铺一层可见全文 <pre> + Range 全选」：实测 315ms，用户能看到全选高亮，
// Ctrl+C 由浏览器原生复制。点别处 / Esc / 选区塌陷即恢复虚拟视图。
