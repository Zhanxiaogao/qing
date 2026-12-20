let _vbodyAllSel = null;
let _vbodyOffEsc = null;
function _vbodyAllSelDismiss(){ restoreVirtualBodyAll(); }
function _vbodyAllSelSelChange(){
  const sel = getSelection();
  if(!sel || sel.rangeCount === 0 || sel.isCollapsed) restoreVirtualBodyAll();
}
function restoreVirtualBodyAll(){
  const st = _vbodyAllSel;
  if(!st) return;
  _vbodyAllSel = null;
  document.removeEventListener('mousedown', _vbodyAllSelDismiss, true);
  if(_vbodyOffEsc){ _vbodyOffEsc(); _vbodyOffEsc = null; }
  document.removeEventListener('selectionchange', _vbodyAllSelSelChange);
  try{ st.pre.remove(); }catch(e){}
  try{ st.view.style.display = ''; }catch(e){}
  try{ getSelection().removeAllRanges(); }catch(e){}
}
const VBODY_ALLSEL_DOM_MAX = 2 * 1024 * 1024;
function selectVirtualBodyAll(view){
  const rec = VBODY_SRC.get(view.getAttribute('data-vid'));
  if(!rec) return false;
  restoreVirtualBodyAll();
  // 极端超大正文（> 2 MB）避免整段塞进单个 <pre> 引发同步布局卡死，直接写入剪贴板。
  if(rec.text.length > VBODY_ALLSEL_DOM_MAX){
    qCopyText(rec.text, {
      okMsg: QI18N.t('dbt.copied_big_mb', { mb: (rec.text.length / (1024 * 1024)).toFixed(2) }),
      errMsg: QI18N.t('dbt.copy_big_fail')
    });
    return true;
  }
  const scroller = view.parentElement || view;
  const pre = document.createElement('pre');
  pre.className = 'vbody-allsel-plain';
  // ：Chrome 的 Range.toString 会吞掉 <pre> 末尾一个 \n（SSE 正文以 \n\n 结尾 ⇒ 少 1 字节）。
  // 追加零宽哨兵并把 range 收在原文长度处：尾部换行照常渲染，选区仍精确等于原文。
  pre.textContent = rec.text + '\u200b';
  view.style.display = 'none';
  scroller.appendChild(pre);
  const r = document.createRange();
  r.setStart(pre.firstChild, 0);
  r.setEnd(pre.firstChild, rec.text.length);
  const sel = getSelection();
  sel.removeAllRanges();
  sel.addRange(r);
  _vbodyAllSel = { view: view, pre: pre };
  // 自己的 range 设置会触发一次 selectionchange；推迟一轮再挂监听
  setTimeout(function(){
    if(!_vbodyAllSel) return;
    document.addEventListener('mousedown', _vbodyAllSelDismiss, true);
    if(window.LAYER && LAYER.regEsc) _vbodyOffEsc = LAYER.regEsc({ id: 'vbodyAllSel', priority: 80, isOpen: () => !!_vbodyAllSel, onEscape: restoreVirtualBodyAll });
    document.addEventListener('selectionchange', _vbodyAllSelSelChange);
  }, 0);
  return true;
}

// 大正文的「整段纯文本」视图（原始报文等）：不截断，滚动时视口着色。
function bindPlainTextHL(){
  [$('#reqBody'), $('#respBody')].forEach((host) => {
    if(!host) return;
    if(host._qhlAbort){ try{ host._qhlAbort.abort(); }catch(e){} host._qhlAbort = null; }
    const pre = host.querySelector('.plain-pre');
    if(!pre) return;
    const src = pre.textContent || '';
    if(src.length <= QHL_WINDOW_MAX) return;
    const lang = pre.getAttribute('data-qhlang') || 'plain';
    let raf = 0;
    const paint = () => {
      raf = 0;
      qhlPaintPreWindowed(pre, src, lang, { scrollTop: host.scrollTop, clientHeight: host.clientHeight });
    };
    const ac = new AbortController();
    host._qhlAbort = ac;
    host.addEventListener('scroll', () => { if(!raf) raf = requestAnimationFrame(paint); }, { passive: true, signal: ac.signal });
    // 首帧纯文本已可读，将视口着色延至 rAF，避免刚写完 innerHTML 就读 getComputedStyle/clientHeight 触发强制布局。
    raf = requestAnimationFrame(() => { if(!ac.signal.aborted) paint(); });
  });
}

// 语言判定：Content-Type → 内容嗅探 → URL 后缀 → 'auto'（交给 hljs.highlightAuto）
// 返回 QHL_LANG 的键，或 'auto' / 'plain'
// bodySniffHead 已收口至 web/js/detail_hl_core.js（M6）。

function pickLang(ct, body, url){
  const t = String(ct || '').toLowerCase();
  const s = String(body || '');
  const u = String(url || '').toLowerCase().split('?')[0].split('#')[0];
  const head = bodySniffHead(s.slice(0, 8192));

  // 1) Content-Type：明确写了 JSON 直接判
  if(/json/.test(t)) return 'json';
  // 2) 正文优先：以 { / [ 开头就按 JSON。有些接口把 JSON 标成 text/html，
  // 以前会被下面的 html 分支抢走 ⇒ Raw 子视图按 HTML 着色（实测 2 个 span vs 30 个）。
  if(/^[\[{]/.test(head)) return 'json';
  // 3) 其余 Content-Type
  if(/graphql/.test(t)) return 'graphql';
  if(/yaml|yml/.test(t)) return 'yaml';
  if(/html/.test(t)) return 'html';
  if(/xml/.test(t)) return 'xml';
  if(/css/.test(t)) return 'css';
  if(/typescript/.test(t)) return 'ts';
  if(/javascript|ecmascript/.test(t)) return 'js';
  // 表单走键值表，不逐行上色
  if(/x-www-form-urlencoded/.test(t)) return 'plain';

  // 4) 其余内容嗅探
  if(!head) return 'plain';
  if(/^<\?xml/i.test(head) || /^<[a-z_][\w:.-]*[\s>]/i.test(head)) return 'xml';
  if(/^<!doctype html/i.test(head) || /^<html[\s>]/i.test(head)) return 'html';
  if(/^\s*(query|mutation|subscription)\b[\s{(]/i.test(head) || /^\s*\{\s*\w+\s*(\(|\{)/.test(head)) return 'graphql';
  // YAML：至少一行 `key:`，且没有 `;`/`{}`（放在 markdown 之前，否则 `- item` 会被误判成列表）
  if(/^[A-Za-z_][\w.-]*\s*:/m.test(head) && !/[;{}]/.test(head.slice(0, 200))) return 'yaml';
  if(/^(#{1,6}\s|```)/m.test(head)) return 'markdown';
  if(/^[A-Z]+\s+\S+\s+HTTP\/\d/i.test(head) || /^HTTP\/\d/i.test(head)) return 'http';
  if(/^[.#@]?[^{}\n]+\{[\s\S]*[a-z-]+\s*:/i.test(head) && /\}/.test(head)) return 'css';

  // 3) URL 后缀
  const ext = (u.match(/\.([a-z0-9]{1,8})$/) || [])[1] || '';
  const BY_EXT = {
    json:'json', xml:'xml', html:'html', htm:'html', css:'css',
    js:'js', mjs:'js', cjs:'js', ts:'ts', jsx:'jsx',
    yaml:'yaml', yml:'yaml', graphql:'graphql', gql:'graphql',
    py:'python', go:'go', java:'java', php:'php', rb:'ruby',
    sql:'sql', ini:'ini', toml:'toml', md:'markdown', proto:'protobuf'
  };
  return BY_EXT[ext] || 'auto';
}

/* ==== QING-CODE-COLOR-END ==== */

// 用正则对一行内的 JSON token 上色（key / string / number / bool / null / 标点）。
function syntaxLine(line){
  let out = '', i = 0, n = line.length;
  while(i < n){
    const ch = line[i];
    if(ch === '"'){
      // 读取完整字符串（含转义）
      let j = i + 1, closed = false;
      while(j < n){
        if(line[j] === '\\'){ j += 2; continue; }
        if(line[j] === '"'){ closed = true; break; }
        j++;
      }
      const raw = line.slice(i, (closed ? j + 1 : n));
      // 判断其后是否为 key：跳过空白后是冒号
      let k = closed ? j + 1 : n;
      while(k < n && line[k] === ' ') k++;
      const isKey = line[k] === ':';
      out += `<span class="${isKey ? 'jk' : 'js'}">${esc(raw)}</span>`;
      i = closed ? j + 1 : n;
      continue;
    }
    if(/[-\d]/.test(ch)){
      const m = /^-?\d+(\.\d+)?([eE][+-]?\d+)?/.exec(line.slice(i));
      if(m){
        const before = i === 0 ? '' : line[i-1];
        // 避免把字符串内的内容误配（此时前一个非空白是冒号或逗号或括号才算数字）
        if(/[\s:,\[{]/.test(before) || i === 0){
          out += `<span class="jn">${esc(m[0])}</span>`;
          i += m[0].length; continue;
        }
      }
    }
    if(line.startsWith('true', i) || line.startsWith('false', i) || line.startsWith('null', i)){
      const word = line.startsWith('true', i) ? 'true' : line.startsWith('false', i) ? 'false' : 'null';
      out += `<span class="jb">${word}</span>`;
      i += word.length; continue;
    }
    if('{}[],:'.includes(ch)){ out += `<span class="jp">${esc(ch)}</span>`; i++; continue; }
    out += esc(ch); i++;
  }
  return out;
}

function renderJSONView(text, opts){
  const o = opts || {};
  const cls = classifyBody(text, o.bytes || null, o.ct || '', o.url || '');
  if(cls.kind === 'binary') return binPlaceholder(cls.reason);
  const wantWrap = o.wrap !== undefined ? !!o.wrap : !!state.wrapDet;
  const rawStr = String(text == null ? '' : text);
  if(rawStr.length > VIEW_MAX){
    if(!wantWrap) return renderVirtualBodyView(rawStr, 'json', 'json', o);
    if(rawStr.length > QHL_RAW_COLOR_MAX || qhlRawLineCount(rawStr) > QHL_RAW_MAX_LINES){
      return renderPlainTextHTML(rawStr, 'json');
    }
    const bigKey = o.id ? codeCacheKey(o.id, (o.part || 'json') + ':big', rawStr) : '';
    const bigHit = bigKey ? codeCacheGet(bigKey) : null;
    if(bigHit && Array.isArray(bigHit.rawLines)){
      const notJsonBig = bigHit.isJson ? '' : `<div class="det-note muted">${esc(QI18N.t('db.not_json_raw'))}</div>`;
      return notJsonBig + `<div class="json-view">${buildJsonRowsHTML(bigHit.rawLines, bigHit.lines)}</div>`;
    }
    if(qhlCanUseWorker()){
      const jid = qhlRegisterAsyncJob({ kind: 'json', text: rawStr, maxLen: 0, doHl: true, cacheKey: bigKey });
      const previewLines = rawStr.slice(0, VIEW_MAX).split('\n');
      return `<div class="qhl-async-wrap" data-qhl-job="${jid}"><div class="json-view">${buildJsonRowsHTML(previewLines, null)}</div></div>`;
    }
    const prettyBig = tryPrettyJSON(rawStr);
    const srcBig = prettyBig ? prettyBig.pretty : rawStr;
    const notJsonBig = prettyBig ? '' : `<div class="det-note muted">${esc(QI18N.t('db.not_json_raw'))}</div>`;
    if(srcBig.length > QHL_RAW_COLOR_MAX || qhlRawLineCount(srcBig) > QHL_RAW_MAX_LINES){
      return notJsonBig + renderPlainTextHTML(srcBig, 'json');
    }
    const rawLinesBig = srcBig.split('\n');
    const linesBig = qhlLines(srcBig, 'json');
    return notJsonBig + `<div class="json-view">${buildJsonRowsHTML(rawLinesBig, linesBig)}</div>`;
  }
  // 中等体积 JSON（>12KB）：优先命中缓存，否则先瞬时出纯文本并交由 Worker 异步格式化与着色。
  if(rawStr.length > QHL_SYNC_MAX && qhlCanUseWorker()){
    const cKey = o.id ? codeCacheKey(o.id, (o.part || 'json') + ':w', rawStr) : '';
    const cHit = cKey ? codeCacheGet(cKey) : null;
    if(cHit && Array.isArray(cHit.rawLines)){
      const tip = cHit.clipped
        ? `<div class="det-note muted">${esc(QI18N.t('db.oversize_kb', { shown: (VIEW_MAX/1024)|0, total: ((cHit.prettyLen || rawStr.length)/1024)|0 }))}</div>`
        : '';
      const notJson = cHit.isJson ? '' : `<div class="det-note muted">${esc(QI18N.t('db.not_json_raw'))}</div>`;
      return tip + notJson + `<div class="json-view">${buildJsonRowsHTML(cHit.rawLines, cHit.lines)}</div>`;
    }
    const jid = qhlRegisterAsyncJob({ kind: 'json', text: rawStr, maxLen: VIEW_MAX, doHl: true, cacheKey: cKey });
    const rawLines = rawStr.split('\n');
    return `<div class="qhl-async-wrap" data-qhl-job="${jid}"><div class="json-view">${buildJsonRowsHTML(rawLines, null)}</div></div>`;
  }
  const pretty = tryPrettyJSON(text);
  const src = pretty ? pretty.pretty : text;
  const _rz = renderLines(src, 'json', o.id ? codeCacheKey(o.id, o.part, src) : '');
  const clipped = _rz.capped;
  const body = clipped ? src.slice(0, VIEW_MAX) : src;
  const rawLines = body.split('\n');
  const lines = _rz.lines;
  const rows = buildJsonRowsHTML(rawLines, lines);
  const tip = clipped
    ? `<div class="det-note muted">${esc(QI18N.t('db.oversize_kb', { shown: (VIEW_MAX/1024)|0, total: (src.length/1024)|0 }))}</div>`
    : '';
  const notJson = pretty ? '' : `<div class="det-note muted">${esc(QI18N.t('db.not_json_raw'))}</div>`;
  return tip + notJson + `<div class="json-view">${rows}</div>`;
}

// isJson = true 时按 JSON 词法逐行着色。
function renderRawView(text, lang, opts){
  const o = opts || {};
  const cls = classifyBody(text, o.bytes || null, o.ct || '', o.url || '');
  if(cls.kind === 'binary') return binPlaceholder(cls.reason);
  const wantWrap = o.wrap !== undefined ? !!o.wrap : !!state.wrapDet;
  const rawStr = String(text == null ? '' : text);
  if(rawStr.length > VIEW_MAX){
    if(!wantWrap) return renderVirtualBodyView(rawStr, 'raw', lang, o);
    if(rawStr.length > QHL_RAW_COLOR_MAX || qhlRawLineCount(rawStr) > QHL_RAW_MAX_LINES){
      return renderPlainTextHTML(rawStr, lang || 'plain');
    }
    const bigKey = o.id ? codeCacheKey(o.id, (o.part || 'raw') + ':big', rawStr) : '';
    const bigHit = bigKey ? codeCacheGet(bigKey) : null;
    const rawLinesBig = rawStr.split('\n');
    if(bigHit && Array.isArray(bigHit.lines)){
      return `<div class="raw-view">${buildRawRowsHTML(rawLinesBig, bigHit.lines)}</div>`;
    }
    if(qhlCanUseWorker()){
      const jid = qhlRegisterAsyncJob({ kind: 'raw', text: rawStr, rawLines: rawLinesBig, lang: lang || 'plain', capped: false, cacheKey: bigKey });
      return `<div class="raw-view" data-qhl-job="${jid}">${buildRawRowsHTML(rawLinesBig, null)}</div>`;
    }
    const linesBig = qhlLines(rawStr, lang);
    return `<div class="raw-view">${buildRawRowsHTML(rawLinesBig, linesBig)}</div>`;
  }
  const cKey = o.id ? codeCacheKey(o.id, o.part, rawStr) : '';
  const cHit = cKey ? codeCacheGet(cKey) : null;
  if(!cHit && rawStr.length > QHL_SYNC_MAX && qhlCanUseWorker()){
    const capped = rawStr.length > VIEW_MAX;
    const body = capped ? rawStr.slice(0, VIEW_MAX) : rawStr;
    const rawLines = body.split('\n');
    const jid = qhlRegisterAsyncJob({ kind: 'raw', text: body, rawLines: rawLines, lang: lang || 'plain', capped: capped, cacheKey: cKey });
    const tip = capped
      ? `<div class="det-note muted">${esc(QI18N.t('db.oversize_kb', { shown: (VIEW_MAX/1024)|0, total: (rawStr.length/1024)|0 }))}</div>`
      : '';
    return tip + `<div class="raw-view" data-qhl-job="${jid}">${buildRawRowsHTML(rawLines, null)}</div>`;
  }
  const _rz = renderLines(rawStr, lang, cKey);
  const clipped = _rz.capped;
  const body = clipped ? rawStr.slice(0, VIEW_MAX) : rawStr;
  const rawLines = body.split('\n');
  const tip = clipped
    ? `<div class="det-note muted">${esc(QI18N.t('db.oversize_kb', { shown: (VIEW_MAX/1024)|0, total: (rawStr.length/1024)|0 }))}</div>`
    : '';
  return tip + `<div class="raw-view">${buildRawRowsHTML(rawLines, _rz.lines)}</div>`;
}

// 见 SPEC/ref §10
// input 可以是字符串（按 UTF-8 编码）或原始字节（请求体的 reqBodyBase64 通道），
// 后者能保证二进制内容（如图片）在 Hex 里与真实报文逐字节一致。
function renderHexView(input){
  let bytes;
  if(input instanceof Uint8Array){
    bytes = input;
  } else {
    const text = String(input || '');
    try{ bytes = new TextEncoder().encode(text); }
    catch(e){ bytes = Uint8Array.from(Array.from(text).map(c => c.charCodeAt(0) & 0xff)); }
  }
  const clipped = bytes.length > HEX_MAX;
  const total = bytes.length;
  const view = clipped ? bytes.subarray(0, HEX_MAX) : bytes;
  let rows = '';
  for(let off = 0; off < view.length; off += 16){
    const chunk = view.subarray(off, off + 16);
    let hex = '';
    for(let i = 0; i < 16; i++){
      hex += (i < chunk.length ? chunk[i].toString(16).padStart(2, '0') : '  ') + ' ';
      if(i === 7) hex += ' ';
    }
    let ascii = '';
    for(let i = 0; i < chunk.length; i++){
      const b = chunk[i];
      ascii += (b >= 0x20 && b <= 0x7e) ? String.fromCharCode(b) : '.';
    }
    rows += `<div class="hxrow"><span class="hxoff">${off.toString(16).padStart(8, '0')}</span><span class="hxbytes">${hex.trimEnd()}</span><span class="hxascii">|${ascii}|</span></div>`;
  }
  const tip = clipped
    ? `<div class="u-warn-tip-pad">${esc(QI18N.t('db.oversize_kb', { shown: (HEX_MAX/1024)|0, total: (total/1024)|0 }))}</div>`
    : '';
  const empty = view.length ? '' : `<div class="empty-hdr">${esc(QI18N.t('db.empty_paren'))}</div>`;
  return tip + empty + `<div class="hex-view">${rows}</div>`;
}

// 响应头：表格视图（左列名 34% 粗体，右值等宽，行分隔）
function renderHeaderTable(headers){
  if(!headers || !headers.length) return `<div class="empty-hdr">${esc(QI18N.t('dbt.no_resp_headers'))}</div>`;
  const rows = headers.map(h => `<tr><td class="hk" tabindex="0">${esc(h[0])}</td><td class="hv" tabindex="0">${kvCell(esc(h[1]))}</td></tr>`).join('');
  return `<table class="hdr-table"><tbody>${rows}</tbody></table>`;
}

// 尾部（trailers）页签：与响应头同样的键值表，只是数据源不同。
// 勾出来而会话没数据时，这里给一句明确说明而不是空白。
// 常显档 checked：`备注` —— 勾选即始终显示，没内容也显示
// 内容档 content：其余 —— 本会话有这份数据才显示
const TAB_TIER = {
  // 备注页签移除，改走列表右键 + 备注列
  req:  { headers:'fixed', body:'fixed',
          overview:'content', raw:'content', query:'content', trailers:'content',
          cookies:'content', console:'content', intercept:'content' },
  // 同上
  resp: { headers:'fixed', body:'fixed',
          raw:'content', trailers:'content', ws:'content', sse:'content', tcp:'content',
          earlyHint:'content', setCookie:'content', console:'content', intercept:'content' }
};
function tabTierOf(side, key){ return (TAB_TIER[side] || {})[key] || 'content'; }
function tabHasContentFor(side, key, f){
  // 总览 / 原始 恒有内容 —— **不依赖会话**。必须排在 !f 之前：init 时 state._detailCache 还是空的，
  // 若先判 !f 把它们也算成「无内容」，applyTabVisibility 的兜底就会把 state.reqTab 从 overview
  // 改成第一个可见档（头部），详情区不再默认显示总览。
  if(key === 'overview' || key === 'raw') return true;
  // 没有会话（init）⇒ 其余内容档一律不可见；同时**不要去读** f.url / f.reqHeaders（会抛异常拖垮整页）。
  if(!f) return false;
  if(key === 'query'){ return String(flowURL(f) || '').indexOf('?') >= 0; }
  if(key === 'setCookie'){ return !!(f && (f.respHeaders || []).some(h => String(h[0] || '').toLowerCase() === 'set-cookie')); }
  if(key === 'console'){ return !!(f && Array.isArray(f.notes) && f.notes.length); }
  if(key === 'trailers'){ return side === 'req' ? hasReqTrailers(f) : hasRespTrailers(f); }
  if(key === 'ws'){ return !!(f && f.isWebSocket); }
  if(key === 'sse'){ return !!(f && f.isSSE); }
  if(key === 'tcp'){ return !!(f && (Number(f.tcpChunkCount || 0) > 0 || String(f.protocol || '').toUpperCase() === 'TCP')); }
  if(key === 'intercept'){
    // 按方向分侧
    if(interceptorSideHits(f, side).length) return true;
    // ：脚本失败等 notes 已改到「控制台」页签，不再让拦截器页签因它现身。
    return false;
  }
  if(key === 'cookies'){ return parseCookies(f).length > 0; }
  if(key === 'earlyHint'){ return !!(f && Array.isArray(f.earlyHints) && f.earlyHints.length); }
  return true;
}
function tabTierVisible(side, key, f){
  const tier = tabTierOf(side, key);
  if(tier === 'fixed') return true;
  const hiddenSet = side === 'req' ? state.reqTabHidden : state.respTabHidden;
  if(hiddenSet.has(key)) return false;
  if(tier === 'checked') return true;
  return tabHasContentFor(side, key, f);
}

// ---------- R4-a/B1：三个新页签的内容（都用现有组件，不新造样式） ----------
// 参数：从 URL 里解析 query（复用 parseForm —— 它带 try/catch，href 里有畸形 % 也不会炸）
function renderReqQuery(f){
  const u = String(flowURL(f) || '');
  const i = u.indexOf('?');
  const pairs = i < 0 ? [] : parseForm(u.slice(i + 1));
  if(!pairs.length) return `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('dbt.no_query_params'))}</div></div>`;
  return kvRenderTable({ kind:'query', title:QI18N.t('dbt.query_params'), rows: kvPairsRows(pairs) }, f, 'req');
}

// Set-Cookie：一条响应头一行，值保留原文（含 Path/HttpOnly 等属性），不做二次解析
// 早期提示：1xx 中间响应（RFC 8297 的 103 Early Hints 最常见）—— 上游在**最终响应之前**
// 单独发的那几段头（通常是 Link: rel=preload，让客户端提前预热资源）。
// 这里按「全部列出」做【推断】；数据侧本来就一条不丢，改展示形态不用重抓）。
function renderEarlyHintTab(f){
  const hs = (f && Array.isArray(f.earlyHints)) ? f.earlyHints : [];
  if(!hs.length) return renderTrailerTab([], QI18N.t('dbt.no_early_hints'));
  return `<div class="det-scroll">` + hs.map(function(h, i){
    const status = String((h && h.status) || QI18N.t('dbt.status_code_n', { code: (h && h.code) || '?' }));
    const title = (hs.length > 1 ? QI18N.t('dbt.item_seq_prefix', { i: i + 1 }) : '') + status;
    const rows = (h && h.headers) || [];
    return `<div class="empty-hdr empty-hdr-1xx">${esc(title)}</div>`
         + (rows.length ? renderHeaderTable(rows)
                         : '<div class="mut small mut-1xx-empty">' + esc(QI18N.t('dbt.early_hint_empty')) + '</div>');
  }).join('') + '</div>';
}
function renderRespSetCookie(f){
  const hs = (f && f.respHeaders ? f.respHeaders : []).filter(h => String(h[0] || '').toLowerCase() === 'set-cookie');
  if(!hs.length) return renderTrailerTab([], QI18N.t('dbt.no_set_cookie'));
  const rows = hs.map(function(h){
    const raw = String(h[1] || '');
    const j = raw.indexOf(';');
    const nv = j < 0 ? raw : raw.slice(0, j);
    const k = nv.indexOf('=');
    return [k < 0 ? nv : nv.slice(0, k), raw];
  });
  return `<div class="det-scroll">${renderHeaderTable(rows)}</div>`;
}
// 控制台：本会话的 notes（脚本失败也在这里 —— ext.go 走的是 AddNote 通道）
function renderConsoleTab(f){
  const ns = (f && Array.isArray(f.notes)) ? f.notes : [];
  if(!ns.length) return renderTrailerTab([], QI18N.t('dbt.no_console'));
  const rows = ns.map(function(n){
    return `<div class="dn-r"><span class="dn-i">!</span><span>${esc(n)}</span></div>`;
  }).join('');
  return `<div class="det-scroll">${rows}</div>`;
}
// ：备注页签已从请求/响应面板移除 —— 写/改备注只走列表右键「添加备注」与「备注」列。
function renderTrailerTab(list, emptyText){
  if(!list || !list.length) return `<div class="det-scroll"><div class="empty-hdr">${esc(emptyText)}</div></div>`;
  return `<div class="det-scroll">${renderHeaderTable(list)}</div>`;
}

// 组装「原始」视图文本：状态行 + 头 + 空行 + body
// 组装「原始」视图文本：默认响应报文；isReq=true 时组装请求报文
function statusReasonText(code, text){
  const s = String(text || '').trim();
  if(!s) return '';
  const n = Number(code);
  if(n > 0){
    const p = String(n);
    if(s === p) return '';
    if(s.startsWith(p) && /\s/.test(s.charAt(p.length))){
      return s.slice(p.length).trim();
    }
  }
  return s;
}
function buildRawText(f, isReq){
  if(isReq){
    const proto = f.protocol || 'HTTP/1.1';
    const first = `${f.method} ${f.path || pathOf(f.url)} ${proto}`;
    const hdrs = (f.reqHeaders || []).map(h => `${h[0]}: ${h[1]}`).join('\n');
    const body = f.reqBody || '';
    return first + '\n' + (hdrs ? hdrs + '\n' : '') + '\n' + body;
  }
  const proto = f.protocol || 'HTTP/1.1';
  const head = `${proto} ${f.statusCode} ${statusReasonText(f.statusCode, f.statusText)}`.trimEnd();
  const hdrs = (f.respHeaders || []).map(h => `${h[0]}: ${h[1]}`).join('\n');
  const body = f.respBody || '';
  return head + '\n' + (hdrs ? hdrs + '\n' : '') + '\n' + body;
}

// 原始页逐行渲染的行数闸门：10MB 级正文退回单 <pre>（否则几十万 DOM 节点）。
function qhlRawLineCount(body){
  const s = String(body == null ? '' : body);
  if(s.length === 0) return 0;
  const m = s.match(/\n/g);
  return (m ? m.length : 0) + 1;
}

// 渲染响应区主体：respTab=headers → 响应头表格；respTab=raw → 原始；respTab=body → JSON/Raw/Hex
// ==================== 响应体「图片」视图 ====================
// 为什么单独一个视图：图片是二进制，塞进 JSON/Raw 只有乱码。
// 数据来自后端额外下发的 respBodyBase64 —— RespBody 走 JSON 序列化时
// 无效 UTF-8 会被替换成 U+FFFD，直接用会把像素改坏。
// 见 SPEC/ref §10
// `JSON | Tree | Raw | Hex`（**有 `Raw`** ✓），图片响应为 `Image | Hex` ✓；只**请求体**才是 `Text | Hex` —— **两侧本就不同**，不该统一 ✗。
const RESP_VIEW_LABEL = { image:'Image', text:'Text', json:'JSON', tree:'Tree', raw:'Raw', hex:'Hex', get decoded(){ return QI18N.t('dbt.view_decoded'); }, urlencode:'Urlencode', multiparts:'Multiparts' };

// 是否是可预览的图片响应：**按 Content-Type 判定**。
// 为什么不要求 respBodyBase64：304 / 正文被裁 / 未落盘时也要保留 Image 页签，
// 由查看器给出「为什么没有字节」的可执行说明，而不是让页签凭空消失。
function hasRespImage(f){
  if(!f || f.pending) return false;
  const ct = f.respContentType || headerVal(f.respHeaders, 'content-type') || '';
  return /^\s*image\//i.test(ct);
}

// 只取请求体前 n 字节用于魔数嗅探，避免全量解码 base64 / UTF-8。
function reqFirstBytes(f, n){
  if(!f) return null;
  if(f._reqBytes instanceof Uint8Array) return f._reqBytes.subarray(0, n || 16);
  const b64 = f.reqBodyBase64 || f.reqBodyRaw;
  if(b64) return firstBytes(b64, n || 16);
  const txt = f.reqBody || '';
  if(!txt) return null;
  try{ return new TextEncoder().encode(txt.slice(0, n || 16)); }catch(e){ return null; }
}
// 请求体是否是图片：优先 Content-Type；缺失/错误时按前 16 字节魔数嗅探。
function hasReqImage(f){
  if(!f || f.pending) return false;
  const ct = String(f.reqContentType || headerVal(f.reqHeaders, 'content-type') || '');
  if(/^\s*image\//i.test(ct)) return true;
  return looksLikeImageBytes(reqFirstBytes(f, 16));
}
function looksLikeImageBytes(b){
  if(!b || b.length < 4) return false;
  if(b[0] === 0x89 && b[1] === 0x50 && b[2] === 0x4e && b[3] === 0x47) return true; // PNG
  if(b[0] === 0xff && b[1] === 0xd8 && b[2] === 0xff) return true;                 // JPEG
  if(b[0] === 0x47 && b[1] === 0x49 && b[2] === 0x46 && b[3] === 0x38) return true; // GIF
  if(b.length > 12 && b[0] === 0x52 && b[1] === 0x49 && b[2] === 0x46 && b[3] === 0x46 &&
     b[8] === 0x57 && b[9] === 0x45 && b[10] === 0x42 && b[11] === 0x50) return true; // WEBP
  if(b[0] === 0x42 && b[1] === 0x4d) return true;                                  // BMP
  if(b[0] === 0x00 && b[1] === 0x00 && b[2] === 0x01 && b[3] === 0x00) return true; // ICO
  return false;
}
function reqImageSub(f){
  const ct = String(headerVal(f.reqHeaders, 'content-type') || '');
  return (ct.split('/')[1] || '').split(';')[0].trim().toLowerCase();
}
function reqImageMime(f){
  const ct = String(f.reqContentType || headerVal(f.reqHeaders, 'content-type') || '').split(';')[0].trim();
  if(/^image\//i.test(ct)) return ct;
  const b = reqFirstBytes(f, 16);
  if(b && b.length > 3){
    if(b[0] === 0x89 && b[1] === 0x50) return 'image/png';
    if(b[0] === 0xff && b[1] === 0xd8) return 'image/jpeg';
    if(b[0] === 0x47 && b[1] === 0x49) return 'image/gif';
    if(b[0] === 0x42 && b[1] === 0x4d) return 'image/bmp';
    if(b.length > 12 && b[8] === 0x57 && b[9] === 0x45 && b[10] === 0x42 && b[11] === 0x50) return 'image/webp';
  }
  return 'image/png';
}
function isBinaryReqBody(f){
  const ct = headerVal(f.reqHeaders, 'content-type') || '';
  const sample = (f && f._reqBytes instanceof Uint8Array) ? f._reqBytes.subarray(0, 8192) : firstBytes(f.reqBodyRaw || f.reqBodyBase64, 8192);
  const cls = classifyBody(f.reqBody || '', sample, ct, f.url);
  return cls.kind === 'binary';
}
// 请求体或响应体任一侧 ≥ 64KB（含图片/二进制/multipart/大正文）：详情只拿元数据，
// 正文按当前激活视图按需走 /body/decoded；实时列表、历史批次、导入文件标签统一生效。
const REQ_LITE_MIN = 64 * 1024;
function bodyLiteWanted(f){
  if(!f) return false;
  const reqSz = Math.max(Number(f.reqBodySize || 0), Number(f.reqSize || 0));
  const respSz = Math.max(Number(f.respBodySize || 0), Number(f.respSize || 0), Number(f.respBodyFileSize || 0));
  return reqSz >= REQ_LITE_MIN || respSz >= REQ_LITE_MIN;
}
function isReqBodyLite(f){
  if(!f || f._reqBodyLoaded) return false;
  if(typeof f.reqBodyLite === 'boolean') return f.reqBodyLite;
  return !!(f.bodyLite && !f.reqBody && !f._reqBytes && !f.reqBodyBase64 && !f.reqBodyRaw && Number(f.reqBodySize || 0) > 0);
}
function isRespBodyLite(f){
  if(!f || f._respBodyLoaded) return false;
  if(typeof f.respBodyLite === 'boolean') return f.respBodyLite;
  return !!(f.bodyLite && !f.respBody && !f._respBytes && !f.respBodyBase64 && Number(f.respBodySize || 0) > 0);
}
// 把被 ?lite=1 剥离的请求体按需拉回来；原始字节直接以 Uint8Array 存入 _reqBytes，避免主线程 Base64 往返卡顿。
async function ensureReqBodyRaw(f){
  if(!f || !isReqBodyLite(f)) return f;
  if(f._reqBodyPromise) return f._reqBodyPromise;
  f._reqBodyLoading = true;
  f._reqBodyLoadErr = '';
  const p = (async () => {
    try{
      const r = await fetch(flowApiBase(f.id, flowSource(f)) + '/body/decoded?side=req');
      if(!r.ok){ const d = await r.json().catch(()=>({})); throw new Error((d && d.error) || ('HTTP ' + r.status)); }
      const buf = new Uint8Array(await r.arrayBuffer());
      const ct = String(r.headers.get('Content-Type') || f.reqContentType || headerVal(f.reqHeaders, 'content-type') || '').toLowerCase();
      const isMp = /multipart\//i.test(ct);
      const isBin = BINARY_CT_RE.test(ct) || looksLikeImageBytes(buf.subarray(0, 16)) || !!binReasonFromBytes(buf);
      f._reqBytes = buf;
      if(!isMp && !isBin){
        f.reqBody = new TextDecoder('utf-8').decode(buf);
      }
      if(!f.reqBodySize) f.reqBodySize = buf.length;
      f._reqBodyLoaded = true;
      f._planReq = null; f._qdPlanReq = null; f._mpPartsReq = null;
      return f;
    } catch(e){
      f._reqBodyLoadErr = (e && e.message) ? e.message : String(e);
      throw e;
    } finally {
      f._reqBodyLoading = false;
      f._reqBodyPromise = null;
      if(typeof syncLoadedBodyToCache === 'function') syncLoadedBodyToCache(f, 'req');
    }
  })();
  f._reqBodyPromise = p;
  return p;
}
// 把被 ?lite=1 剥离的响应体按需拉回来；原始字节直接存 _respBytes（Uint8Array），消除大响应切 Hex 时的 Base64 往返阻塞。
async function ensureRespBodyLoaded(f, opts){
  opts = opts || {};
  if(!f) return f;
  const needBytes = !!opts.needBytes;
  if(!isRespBodyLite(f) && (!needBytes || f._respBytes || f.respBodyBase64 || f._respBytesLoaded)) return f;
  if(f._respBodyPromise) return f._respBodyPromise;
  f._respBodyLoading = true;
  f._respBodyLoadErr = '';
  const p = (async () => {
    try{
      const r = await fetch(flowApiBase(f.id, flowSource(f)) + '/body/decoded');
      if(!r.ok){ const d = await r.json().catch(()=>({})); throw new Error((d && d.error) || ('HTTP ' + r.status)); }
      const buf = new Uint8Array(await r.arrayBuffer());
      const ct = String(r.headers.get('Content-Type') || f.respContentType || headerVal(f.respHeaders, 'content-type') || '').toLowerCase();
      const isMp = /multipart\//i.test(ct);
      const isBin = BINARY_CT_RE.test(ct) || !!binReasonFromBytes(buf);
      if(needBytes || isMp || isBin){
        f._respBytes = buf;
        f._respBytesLoaded = true;
      }
      if(!isBin){
        f.respBody = new TextDecoder('utf-8').decode(buf);
      }
      if(!f.respBodySize) f.respBodySize = buf.length;
      f._respBodyLoaded = true;
      f._planResp = null; f._qdPlanResp = null;
      return f;
    } catch(e){
      f._respBodyLoadErr = (e && e.message) ? e.message : String(e);
      throw e;
    } finally {
      f._respBodyLoading = false;
      f._respBodyPromise = null;
      if(typeof syncLoadedBodyToCache === 'function') syncLoadedBodyToCache(f, 'resp');
    }
  })();
  f._respBodyPromise = p;
  return p;
}
// 响应体可用的子视图：图片只给 Image + Hex（对齐参考实现）
function respBodyViews(f){ return respBodyPlan(f).views; }
function currentRespViews(f){
  // 见 SPEC/ref §10
  if(state.respTab === 'raw') return ['text','hex'];
  return (state.respTab === 'body') ? respBodyViews(f) : [];
}
// 当前生效的子视图键（越界时回退到第一个，避免切到图片会话后停在 json）
function currentRespViewKey(f){
  const views = currentRespViews(f);
  if(!views.length) return '';
  if(views.includes(state.respView)) return state.respView;
  state.respView = views[0];
  return views[0];
}
function renderRespViewTabs(f){
  const bar = $('#respSubTabs');
  if(!bar) return;
  bar.querySelectorAll('.viewtab').forEach(el => el.remove());
  const views = currentRespViews(f);
  if(!views.length){
    state.respFindOpen = false;
    const fb0 = $('#respFindBar');
    if(fb0) fb0.classList.remove('show');
    return;
  }
  const cur = currentRespViewKey(f);
  bar.insertAdjacentHTML('afterbegin', views.map(v =>
    `<span class="viewtab ${cur===v?'active':''}" data-view="${v}">${RESP_VIEW_LABEL[v] || v}</span>`).join(''));
  syncViewTabList(bar, '.viewtab', QI18N.t('dbt.resp_content_view'), 'respBody');
  // 注意：这里**不能**沿用旧代码里的 rerender —— 它是 bindDetailViewEvents 的局部函数，
  // 而本函数是全局的（由 syncRespChrome 调用），取不到它（自验实测 ReferenceError）。
  // 用 state._detailCache + renderDetailBody 达到同样效果（后者会重绑所有详情事件）。
  bar.querySelectorAll('.viewtab').forEach(v => {
    v.onclick = () => {
      const restore = document.activeElement === v && v.matches(':focus-visible');
      state.respView = v.dataset.view;
      const cur = state._detailCache;
      if(cur) renderDetailBody(cur);
      if(restore) $('#respSubTabs .viewtab.active')?.focus();
    };
  });
  // ：不再用 inline display 控制输入框——查找条由 #respFindBar.show 统一管；
  // 旧逻辑只在 Hex 下显示，导致「原始/Text」里点查找看不到输入框。
}
