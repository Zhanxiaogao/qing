// ---------- 统一「保存文件」 ----------
// 行为：桌面壳里弹系统「另存为」（默认系统「下载」文件夹，记住上次目录）；
// 没有系统框（无窗口内核 + 普通浏览器）→ 回退到原来的浏览器下载，行为不倒退。
// 返回 true = 已处理（保存 / 用户取消）；false = 当前环境没有系统框（调用方回退）。
let _qingSavedir = null;
function qingSavedir(){
  if(_qingSavedir === null){
    try{ _qingSavedir = localStorage.getItem('qing.savedir') || ''; }catch(e){ _qingSavedir = ''; }
  }
  return _qingSavedir;
}
function qingSetSavedir(dir){
  if(!dir) return;
  _qingSavedir = dir;
  try{ localStorage.setItem('qing.savedir', dir); }catch(e){}
}
// Blob → base64：分块拼，别用 String.fromCharCode(...arr)（大文件会爆栈）
async function qingBlobB64(blob){
  const buf = new Uint8Array(await blob.arrayBuffer());
  let s = '';
  const CH = 0x8000;
  for(let i = 0; i < buf.length; i += CH){
    s += String.fromCharCode.apply(null, buf.subarray(i, i + CH));
  }
  return btoa(s);
}
// ══════════════════════════════════════════════════════════════════════
// 导出
// 只走 POST /api/savefile（桌面壳注册的系统「另存为」对话框）；没有桌面壳
// （内核自验 / 普通浏览器）时后端回 501 ⇒ 统一提示「仅桌面版支持导出」。
// 为什么不再回退 <a download>：那正是 WebView2 里下载不可控、还会冒出浏览器
// 下载条的根源，且用户明确要求「全部走导出」。
// 保存成功后 toast 带「打开文件夹」（3 秒，单条）。
// ══════════════════════════════════════════════════════════════════════
var _qingLastSaved = '';

// 在资源管理器中定位刚保存的文件（桌面壳钩子，见 internal/uisrv/reveal.go）
async function qingReveal(path){
  if(!path) return;
  try{
    const r = await fetch(CORE + '/api/reveal', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path: path }),
    });
    if(!r.ok) throw new Error('HTTP ' + r.status);
  }catch(e){ toast(t('common.open_folder_failed', { msg: (e && e.message || e) })); }
}

// 返回：'ok' | 'cancel' | 'unsupported' | 'error'
// opts 可选：{ okMsg, ms } —— 覆盖默认「已保存到…」文案与停留时长，仍保留「打开文件夹」动作，避免二次弹窗互相顶掉。
async function qingSaveFile(name, blob, opts){
  let r;
  try{
    r = await fetch(CORE + '/api/savefile', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name, dir: qingSavedir(), b64: await qingBlobB64(blob) }),
    });
  }catch(e){ return 'error'; }
  if(r.status === 501) return 'unsupported';    // 无桌面壳
  let j = null; try{ j = await r.json(); }catch(e){}
  if(!r.ok){ toast(t('settings.save_failed_msg', { msg: ((j && j.error) || ('HTTP ' + r.status)) })); return 'error'; }
  if(j && j.canceled) return 'cancel';          // 用户取消：静默
  if(j && j.dir) qingSetSavedir(j.dir);
  _qingLastSaved = (j && j.path) || '';
  if(_qingLastSaved){
    const label = t((window.QPLAT && QPLAT.isMac) ? 'io.reveal_finder' : 'io.open_folder');
    const msg = (opts && opts.okMsg) ? opts.okMsg : t('common.saved_to', { path: _qingLastSaved });
    const toastOpts = {
      act: { label: label, onClick: function(){ qingReveal(_qingLastSaved); } }
    };
    if(opts && opts.ms) toastOpts.ms = opts.ms;
    toast(msg, toastOpts);
  }
  return 'ok';
}
// 统一入口：导出 / 另存为都走它
async function qingDownload(name, blob, opts){
  if(!(blob instanceof Blob)) blob = new Blob([blob]);
  const st = await qingSaveFile(name, blob, opts);
  if(st === 'unsupported') toast(t('io.export_desktop_only'));
  return st;
}

function downloadText(text, f, suffix){
  const blob = new Blob([text || ''], {type:'text/plain;charset=utf-8'});
  qingDownload('flow-' + (f && f.id || 'x') + (suffix ? '-' + suffix : '') + '.txt', blob);
}

// 请求面板当前子标签的纯文本（供复制 / 下载）
// ---------- 复制/下载内容 = 「当前子视图显示的那份文本」----------
//
// 原则：**所见即所得**。复制/下载取当前子视图渲染出来的那份文本，而不是永远取原始值。
// 响应体停在 JSON 视图 → 复制格式化并解码 unicode 后的 JSON；
// 停在 Raw 视图 → 复制原始文本（`\u6362\u7ed1…` 保持不动的样子）。
// 图片视图不参与复制（用户定板：图片不可复制、只留保存）—— 调用方判空后自然提示。

// hexDumpText 生成与 Hex 视图**同格式**的纯文本（8 位偏移 + 16 字节 + ASCII 竖线框）。
function hexDumpText(input){
  let bytes;
  if(input instanceof Uint8Array){ bytes = input; }
  else {
    const t = String(input == null ? '' : input);
    try{ bytes = new TextEncoder().encode(t); }
    catch(e){ bytes = Uint8Array.from(Array.from(t).map(c => c.charCodeAt(0) & 0xff)); }
  }
  const total = bytes.length;
  const view = total > HEX_MAX ? bytes.subarray(0, HEX_MAX) : bytes;
  const out = [];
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
    out.push(off.toString(16).padStart(8, '0') + '  ' + hex.trimEnd() + '  |' + ascii + '|');
  }
  if(total > HEX_MAX) out.push(t('detail.hex_truncated', { shown: ((HEX_MAX / 1024) | 0), total: ((total / 1024) | 0) }));
  return out.join('\n');
}

// jsonViewText 与 renderJSONView 显示的文本同源（能格式化就格式化，否则原文）。
function jsonViewText(text){
  const p = tryPrettyJSON(text);
  return p ? p.pretty : String(text == null ? '' : text);
}

// multipartText 把 multipart 各段拍成文本，信息与 Multiparts 表格一致。
function multipartText(f){
  const parts = multipartParts(f);
  if(!parts.length) return '';
  return parts.map(p => {
    if(!p.filename) return (p.name || '') + ': ' + (partText(p) == null ? '' : partText(p));
    const meta = [p.filename, p.contentType, fmtSize(p.size)].filter(Boolean).join(', ');
    return (p.name || '') + ': <' + meta + '>';
  }).join('\n');
}

// decodedBodyText 解码视图的文本（与 renderDecodedBody 同源，渲染与复制共用一段逻辑）。
// 返回 { ok:true, codec, text } 或 { ok:false, msg }。
function decodedBodyText(b64, text, ct){
  const bytes = decBodyBytes(b64, text);
  const codec = bodyCodecOf(ct, text, bytes);
  if(!codec) return { ok:false, msg:t('detail.decode_no_format') };
  try{
    if(codec === 'graphql'){
      const g = graphqlParse(text);
      if(!g) throw new Error(t('detail.graphql_parse_fail'));
      const obj = { operationName: g.operationName, query: g.query };
      if(g.variables !== null) obj.variables = g.variables;
      return { ok:true, codec, text: JSON.stringify(obj, null, 2) };
    }
    const decoded = (codec === 'msgpack') ? mpDecode(bytes).value : pbToPlain(pbDecode(bytes, 0));
    return { ok:true, codec, text: JSON.stringify(decoded, null, 2) };
  }catch(err){
    return { ok:false, msg:t('detail.decode_failed_msg', { msg: String((err && err.message) || err) }) };
  }
}
function currentReqText(f){
  if(!f) return '';
  switch(state.reqTab){
    case 'raw': {
      // 「原始」的子视图：Text（带行号的报文）| Hex（整份报文的字节）
      if(currentReqViewKey(f) === 'hex') return hexDumpText(reqRawBytes(f));
      return buildRawText(f, true);
    }
    case 'headers': return (f.reqHeaders||[]).map(h=>`${h[0]}: ${h[1]}`).join('\n');
    case 'body': {
      // 「请求体」的子视图：Multiparts / Urlencode / 解码 / Text / Hex
      const view = currentReqViewKey(f);
      if(view === 'multiparts') return multipartText(f);
      if(view === 'hex')        return hexDumpText(reqBodyBytes(f));
      if(view === 'decoded'){
        if(f._lastDecodedText && f._lastDecodedText.req) return f._lastDecodedText.req;
        const r = decodedBodyText(f.reqBodyRaw, f.reqBody || '', headerVal(f.reqHeaders, 'content-type') || '');
        return r.ok ? r.text : '';
      }
      if(view === 'urlencode'){
        const spec = reqBodyPlan(f).spec;
        return (spec ? spec.rows : []).map(r => r.k + '=' + kvRowText(r)).join('&');
      }
      if(view === 'json') return jsonViewText(f.reqBody || '');
      return f.reqBody || '';
    }
    case 'trailers':return (f.reqTrailers||[]).map(h=>`${h[0]}: ${h[1]}`).join('\n');
    case 'cookies': return parseCookies(f).map(([k,v])=>`${k}=${v}`).join('\n');
    default:        return buildRawText(f, true);
  }
}

// 去截断：复制 / 下载前确保拿到全文（内存副本不完整时先按需拉取）。
async function copyCurrentWithFullBody(f, side){
  try{
    const partial = side === 'resp' ? respPartial(f) : reqPartial(f);
    if(partial){
      const r = await fetch(flowApiBase(f.id, flowSource(f)) + '/body/decoded' + (side === 'req' ? '?side=req' : ''));
      if(r.ok){
        const txt = new TextDecoder('utf-8').decode(new Uint8Array(await r.arrayBuffer()));
        if(side === 'resp') f.respBody = txt; else f.reqBody = txt;
      }
    }
  }catch(e){}
  return side === 'resp' ? currentRespText(f) : currentReqText(f);
}
// 响应面板当前子标签的纯文本（供复制 / 下载）
function currentRespText(f){
  if(!f) return '';
  switch(state.respTab){
    case 'headers': return (f.respHeaders||[]).map(h=>`${h[0]}: ${h[1]}`).join('\n');
    case 'trailers':return (f.respTrailers||[]).map(h=>`${h[0]}: ${h[1]}`).join('\n');
    case 'raw': {
      // 响应「原始」的 Hex 子视图（复制 / 下载要跟着走）
      if(currentRespViewKey(f) === 'hex') return hexDumpText(respRawBytesDecoded(f));
      return buildRawText(f, false);
    }
    default: {
      // 「响应体」的子视图：JSON / Raw / Hex / 解码 / Image
      const view = currentRespViewKey(f);
      if(view === 'image') return '';                  // 图片不可复制（用户定板：只留保存）
      const body = f.respBody || '';
      const hasB64 = !!f.respBodyBase64;
      if(view === 'hex') return hexDumpText(hasB64 ? bytesFromBase64(f.respBodyBase64) : body);
      if(view === 'raw') return body;
      if(view === 'urlencode' || view === 'multiparts'){
        const spec = respBodyPlan(f).spec;
        return (spec ? spec.rows : []).map(r => r.k + '=' + kvRowText(r)).join('&');
      }
      if(view === 'decoded'){
        if(f._lastDecodedText && f._lastDecodedText.resp) return f._lastDecodedText.resp;
        const r = decodedBodyText(f.respBodyBase64, body, f.respContentType);
        return r.ok ? r.text : '';
      }
      return jsonViewText(body);
    }
  }
}

// 兼容旧调用
function currentSubText(f){ return currentReqText(f); }


// 简化折叠：把该行开始到同级缩进结束的行隐藏/显示
function foldJSONRow(arrow){
  const row = arrow.closest('.jrow');
  if(!row) return;
  const rows = Array.from(row.parentNode.children);
  const startIdx = rows.indexOf(row);
  const curIndent = leadingSpace(row.querySelector('.jcontent')?.textContent || '');
  let end = startIdx + 1;
  for(; end < rows.length; end++){
    const txt = rows[end].querySelector('.jcontent')?.textContent || '';
    const ind = leadingSpace(txt);
    if(txt.trim() === '') continue;
    if(ind <= curIndent) break;
  }
  const collapsed = arrow.dataset.collapsed === '1';
  for(let i = startIdx + 1; i < end; i++) rows[i].style.display = collapsed ? '' : 'none';
  arrow.dataset.collapsed = collapsed ? '0' : '1';
  arrow.textContent = collapsed ? '▾' : '▸';
}
function leadingSpace(s){ const m = /^(\s*)/.exec(s); return m ? m[1].length : 0; }

// ：虚拟化正文（>64KB）只渲染可视窗口，DOM 里搜不到窗口外内容。
// 这里直接在**完整源文本**（VBODY_SRC）里找：返回命中位置数组，供计数与跳转使用。
function findVirtualMatches(root, q, cs, re){
  const v = root ? root.querySelector('.vbody') : null;
  if(!v || !q) return null;
  const rec = VBODY_SRC.get(v.getAttribute('data-vid'));
  if(!rec) return null;
  const rx = findRx(q, cs, re);
  if(!rx) return null;
  const idxs = [];
  let m;
  while((m = rx.exec(rec.text)) !== null){
    if(m[0] === ''){ rx.lastIndex++; continue; }
    idxs.push(m.index);
    if(idxs.length >= 5000) break;
  }
  return { v: v, rec: rec, idxs: idxs, cur: 0 };
}
// 把第 cur 个命中滚到可视区中央（虚拟化会随后重绘该窗口）。
function jumpVirtualMatch(st, host){
  if(!st || !st.idxs.length || !host) return;
  const idx = st.idxs[st.cur] || 0;
  const line = st.rec.text.slice(0, idx).split('\n').length - 1;
  const vTop = st.v.getBoundingClientRect().top - host.getBoundingClientRect().top + host.scrollTop;
  const rowH = (typeof qhlLineHeight === 'function' ? qhlLineHeight(st.v) : 21) || 21;
  host.scrollTop = Math.max(0, vTop + line * rowH - host.clientHeight / 2);
}
// ：响应侧查找与请求侧同构（Aa / .* / ↑↓ / 计数 / × 同一套控件）。
function respFindStep(delta){
  const root = $('#respBody');
  if(!root) return;
  const st = state._vfindResp;
  if(st && st.idxs.length){
    st.cur = (st.cur + delta + st.idxs.length) % st.idxs.length;
    const c = document.getElementById('respFindCount');
    if(c) c.textContent = (st.cur + 1) + '/' + st.idxs.length + t('common.fulltext_suffix');
    jumpVirtualMatch(st, root);
    setTimeout(() => markWindowHits(root, state.respFindQ, state.respFindCs, state.respFindRe), 60);
    return;
  }
  const hits = root.querySelectorAll('mark.search-mark');
  if(!hits.length) return;
  state.respFindCur = (state.respFindCur + delta + hits.length) % hits.length;
  hits.forEach((h, i) => h.classList.toggle('cur', i === state.respFindCur));
  const c = document.getElementById('respFindCount');
  if(c) c.textContent = (state.respFindCur + 1) + '/' + hits.length;
  ensureHitVisible(hits[state.respFindCur]);
}

// 支持字面串 / 正则 + 区分大小写；每次重新标注前先还原上一次的 mark。
function markWindowHits(root, q, cs, re){
  if(!root) return [];
  root.querySelectorAll('mark.search-mark').forEach(m => {
    const p = m.parentNode; p.replaceChild(document.createTextNode(m.textContent), m); if(p.normalize) p.normalize();
  });
  if(!q) return [];
  const rx = findRx(q, cs, re);
  if(!rx) return [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const targets = [];
  let n;
  while((n = walker.nextNode())) if(n.nodeValue) targets.push(n);
  targets.forEach(node => {
    const s = node.nodeValue;
    rx.lastIndex = 0;
    if(!rx.test(s)) return;
    rx.lastIndex = 0;
    const frag = document.createDocumentFragment();
    let last = 0, m;
    while((m = rx.exec(s)) !== null){
      if(m[0] === ''){ rx.lastIndex++; continue; }
      if(m.index > last) frag.appendChild(document.createTextNode(s.slice(last, m.index)));
      const mk = document.createElement('mark');
      mk.className = 'search-mark'; mk.textContent = m[0];
      frag.appendChild(mk);
      last = m.index + m[0].length;
    }
    if(last < s.length) frag.appendChild(document.createTextNode(s.slice(last)));
    node.parentNode.replaceChild(frag, node);
  });
  const hits = root.querySelectorAll('mark.search-mark');
  hits.forEach((h, i) => h.classList.toggle('cur', i === (state.respFindCur || 0)));
  return hits;
}

function applyRespFind(){
  const root = $('#respBody');
  if(!root) return;
  const q = state.respFindOpen ? (state.respFindQ || '') : '';
  const cntEl = document.getElementById('respFindCount');
  kvSetFindExpand(!!q, 'resp');
  state._vfindResp = null;
  if(q){
    if(!findRx(q, state.respFindCs, state.respFindRe)){
      markWindowHits(root, '', state.respFindCs, state.respFindRe);   // 复原上一次的高亮
      if(cntEl) cntEl.textContent = t('common.regex_error');
      return;
    }
    const st = findVirtualMatches(root, q, state.respFindCs, state.respFindRe);
    if(st && st.idxs.length){
      st.q = q; state._vfindResp = st;
      if(cntEl) cntEl.textContent = '1/' + st.idxs.length + t('common.fulltext_suffix');
      jumpVirtualMatch(st, root);
      setTimeout(() => markWindowHits(root, q, state.respFindCs, state.respFindRe), 60);
      return;
    }
  }
  const hits = markWindowHits(root, q, state.respFindCs, state.respFindRe);
  if(state.respFindCur >= hits.length) state.respFindCur = 0;
  hits.forEach((h, i) => h.classList.toggle('cur', i === state.respFindCur));
  if(cntEl) cntEl.textContent = hits.length ? (state.respFindCur + 1) + '/' + hits.length : (q ? t('common.no_results') : '');
  ensureHitVisible(hits[state.respFindCur]);
}

function bindRespFindEvents(){
  const inp = $('#respVSearch');
  if(inp && !inp.dataset.bound){
    inp.dataset.bound = '1';
    inp.addEventListener('input', () => { state.respFindQ = inp.value; state.respFindCur = 0; applyRespFind(); });
    inp.addEventListener('keydown', (e) => {
      if(e.key === 'Enter'){ e.preventDefault(); respFindStep(e.shiftKey ? -1 : 1); }
      else if(e.key === 'Escape'){ e.preventDefault(); toggleFind('resp'); }
    });
  }
  const bindBtn = (id, fn) => {
    const el = document.getElementById(id);
    if(el && !el.dataset.bound){ el.dataset.bound = '1'; el.onclick = fn; }
  };
  bindBtn('respFindAa', () => {
    state.respFindCs = !state.respFindCs;
    document.getElementById('respFindAa').classList.toggle('on', state.respFindCs);
    state.respFindCur = 0; applyRespFind();
  });
  bindBtn('respFindRe', () => {
    state.respFindRe = !state.respFindRe;
    document.getElementById('respFindRe').classList.toggle('on', state.respFindRe);
    state.respFindCur = 0; applyRespFind();
  });
  bindBtn('respFindPrev', () => respFindStep(-1));
  bindBtn('respFindNext', () => respFindStep(1));
  bindBtn('respFindClose', () => toggleFind('resp'));
  const aa = document.getElementById('respFindAa');
  if(aa) aa.classList.toggle('on', !!state.respFindCs);
  const re = document.getElementById('respFindRe');
  if(re) re.classList.toggle('on', !!state.respFindRe);
}

function clearSearchHighlight(){
  state._vfindResp = null;
  const _rc = document.getElementById('respFindCount'); if(_rc) _rc.textContent = '';
  kvSetFindExpand(false, 'resp');   // 收起查找后只把**响应侧**虚拟表收回到窗口（请求侧不动）
  ['#reqBody','#respBody'].forEach(sel => {
    const r = document.querySelector(sel);
    if(!r) return;
    r.querySelectorAll('mark.search-mark').forEach(m => {
      const p = m.parentNode; p.replaceChild(document.createTextNode(m.textContent), m); p.normalize();
    });
  });
}
// 兼容旧调用点：语义是「执行一次搜索」⇒ 必须把查找条一并打开，
// 否则 applyRespFind 会因 respFindOpen=false 把 q 当空串（自验实测）。
function highlightSearch(q, which){
  if(which === 'req'){
    state.reqFindOpen = true;
    state.reqFindQ = q || '';
    state.reqFindCur = 0;
    updateReqBarVis();
    applyReqFind();
    return;
  }
  state.respFindOpen = true;
  const bar = $('#respFindBar');
  if(bar) bar.classList.add('show');
  const inp = $('#respVSearch');
  if(inp) inp.value = q || '';
  state.respFindQ = q || '';
  state.respFindCur = 0;
  updateRespBarVis();
  applyRespFind();
}

let certModalFromGate = false;
function renderCertModalOsDocs(){
  const isMac = /Mac/i.test(navigator.userAgent || '');
  const osSteps = $('#certOsSteps');
  if(osSteps){
    osSteps.innerHTML = isMac
      ? t('cert.guide_mac_html')
      : t('cert.guide_win_html');
  }
  const trustSteps = $('#certTrustSteps');
  if(trustSteps){
    trustSteps.innerHTML = isMac
      ? t('cert.ts_mac_html')
      : t('cert.ts_win_html');
  }
}

function syncCertModalUI(){
  const badge = $('#certStateBadge');
  const title = $('#certTrustTitle');
  const sub = $('#certTrustSub');
  const installBtn = $('#btnAutoInstall');
  const enableBtn = $('#btnCertEnableSsl');
  const forceBtn = $('#btnCertForceEnable');
  const banner = $('#certGateBanner');
  const footClose = $('#btnCloseCertFoot');

  const storeText = typeof certStoreDisplayText === 'function'
    ? certStoreDisplayText(certStore)
    : t(certStore === 'machine' ? 'cert.store_machine' : (certStore === 'user' ? 'cert.store_user' : ((certStore === 'keychain' || certStore === 'login') ? 'cert.store_keychain' : 'cert.store_system')));
  if(certVerified && certInstalled === true){
    if(badge){ badge.className = 'cert-badge ok'; badge.textContent = t('cert.badge_ok'); }
    if(title) title.textContent = t('cert.title_ok');
    if(sub) sub.textContent = t('cert.sub_ok', { store: storeText });
    if(installBtn) installBtn.innerHTML = qSvg('ic_bar_shortcut') + ' ' + esc(t('cert.btn_reinstall'));
  }else if(certVerified && certInstalled === false){
    if(badge){ badge.className = 'cert-badge warn'; badge.textContent = t('cert.badge_warn'); }
    if(title) title.textContent = t('cert.title_warn');
    if(sub) sub.textContent = t('cert.sub_warn');
    if(installBtn) installBtn.innerHTML = qSvg('ic_bar_shortcut') + ' ' + esc(t('cert.btn_install'));
  }else{
    if(badge){ badge.className = 'cert-badge unk'; badge.textContent = t('cert.badge_unk'); }
    if(title) title.textContent = t('cert.title_unk');
    if(sub) sub.textContent = t('cert.sub_unk');
  }

  if(enableBtn) enableBtn.hidden = !(certInstalled === true && !sslEnabled);
  if(banner) banner.hidden = !(certModalFromGate && certVerified && certInstalled === false);
  if(forceBtn) forceBtn.hidden = !(certModalFromGate && certVerified && certInstalled === false && !sslEnabled);
  if(footClose) footClose.textContent = t((certInstalled === true && sslEnabled) ? 'common.done' : 'common.close');
}

function switchCertTab(name, animate){
  const tabs = $('#certTabs');
  document.querySelectorAll('#certTabs .cert-tab').forEach(b=>{
    const on = b.dataset.certTab === name;
    b.classList.toggle('on', on);
    b.setAttribute('aria-selected', on ? 'true' : 'false');
  });
  document.querySelectorAll('#certDlg .cert-pane').forEach(p=>{
    p.classList.toggle('on', p.dataset.certPane === name);
  });
  if(tabs && typeof syncTabIndicator === 'function'){
    syncTabIndicator(tabs, { variant:'seg', activeSel:'.qseg-btn.on', keyAttr:'data-cert-tab', animate: !!animate });
  }
}

let _lastCertModalData = null;
let _lastCertProxyCfg = null;

function renderCertModalDataUI(){
  const d = _lastCertModalData;
  if(d){
    const storeText = typeof certStoreDisplayText === 'function'
      ? certStoreDisplayText(certStore)
      : t(certStore === 'machine' ? 'cert.store_machine' : (certStore === 'user' ? 'cert.store_user' : ((certStore === 'keychain' || certStore === 'login') ? 'cert.store_keychain' : 'cert.store_system')));
    if($('#certPath')) $('#certPath').textContent = d.path || '-';
    if($('#certPem')) $('#certPem').textContent = d.pem || '';
    if($('#certMetaSubject')) $('#certMetaSubject').textContent = d.subject || 'qing Root CA';
    if($('#certMetaTrust')) $('#certMetaTrust').textContent = certVerified ? (certInstalled ? t('cert.meta_trusted', { store: storeText }) : t('cert.meta_not_installed')) : t('cert.meta_unknown');
    if($('#certMetaValid')) $('#certMetaValid').textContent = (d.notBefore && d.notAfter) ? (d.notBefore + ' ~ ' + d.notAfter + (d.expired ? t('cert.meta_expired_suffix') : '')) : '-';
    if($('#certMetaSha1')) $('#certMetaSha1').textContent = d.sha1 || '-';
    if($('#certMetaSha256')) $('#certMetaSha256').textContent = d.sha256 || '-';
    renderDesktopStaleCertBanner(Array.isArray(d.staleCerts) ? d.staleCerts : []);
  }
  const c = _lastCertProxyCfg;
  if(c){
    const ip = c.listenIP && c.listenIP !== '127.0.0.1' ? c.listenIP : t('cert.lan_ip_placeholder');
    if($('#lanProxyHint')) $('#lanProxyHint').textContent = ip + ':' + (c.port || 9000);
    const host = (!c.listenIP || c.listenIP === '0.0.0.0') ? '127.0.0.1' : c.listenIP;
    if($('#certProxyHint')) $('#certProxyHint').textContent = host + ':' + (c.port || 9000);
  }
}

async function refreshCertModalData(refreshTrust){
  try{
    const res = await coreFetch(CORE + '/api/cert' + (refreshTrust ? '?refresh=1' : ''), { cache:'no-store' });
    if(res.ok){
      const d = await res.json();
      _lastCertModalData = d;
      if(typeof d.installed === 'boolean') certInstalled = d.installed;
      if(typeof d.verified === 'boolean') certVerified = d.verified;
      if(typeof d.store === 'string') certStore = d.store;
      renderCertModalDataUI();
    }else{ throw new Error('HTTP ' + res.status); }
  }catch(e){
    _lastCertModalData = null;
    if($('#certPath')) $('#certPath').textContent = t('cert.info_unavailable_paren', { msg: coreErrText(e) });
    if($('#certPem')) $('#certPem').textContent = t('cert.info_unavailable', { msg: coreErrText(e) });
  }
  try{
    const nr = await fetch(CORE + '/api/proxy/config', { cache:'no-store' });
    if(nr.ok){
      _lastCertProxyCfg = await nr.json();
      renderCertModalDataUI();
    }
  }catch(e){}
  syncCertModalUI();
  if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
}

let _certFocusTimer = null;
function focusCertGuideTarget(target){
  if(_certFocusTimer){ clearTimeout(_certFocusTimer); _certFocusTimer = null; }
  document.querySelectorAll('#certDlg .cert-focus-hl').forEach(el => el.classList.remove('cert-focus-hl'));
  if(!target) return;
  const map = {
    ios: ['#certGuideIos', '#btnDlMobileconfig'],
    firefox: ['#certGuideFirefox', '#btnDlCrt'],
  };
  const sels = map[target];
  if(!sels) return;
  const els = sels.map(s => $(s)).filter(Boolean);
  if(!els.length) return;
  els.forEach(el => el.classList.add('cert-focus-hl'));
  try{ els[0].scrollIntoView({ behavior: isMotionReduced() ? 'auto' : 'smooth', block: 'nearest' }); }catch(e){}
  _certFocusTimer = setTimeout(()=>{
    els.forEach(el => el.classList.remove('cert-focus-hl'));
    _certFocusTimer = null;
  }, 2800);
}

async function openCertModal(opts){
  const dlg = $('#certDlg'), ov = $('#certOverlay');
  if(!dlg || !ov) return;
  certModalFromGate = !!(opts && opts.reason === 'enable-ssl');
  const tab = (opts && opts.tab) || 'local';
  const focus = opts && opts.focus;
  renderCertModalOsDocs();
  switchCertTab(tab, false);
  if(!_lastCertModalData){
    if($('#certPath')) $('#certPath').textContent = t('htmlui.loading_ascii');
    if($('#certPem')) $('#certPem').textContent = t('htmlui.loading_ascii');
  }
  if($('#installHint')) $('#installHint').textContent = '';
  if($('#dlHint')) $('#dlHint').textContent = '';
  dlg.classList.add('show');
  ov.classList.add('show');
  // 弹窗显形后重对齐 .qseg 滑块，避免隐藏态零尺寸测量导致指示条缺位。
  requestAnimationFrame(() => {
    switchCertTab(tab, false);
    if(focus) focusCertGuideTarget(focus);
  });
  syncCertModalUI();
  await refreshCertModalData(true);
}

function closeCertModal(){
  const dlg = $('#certDlg'), ov = $('#certOverlay');
  if(dlg) dlg.classList.remove('show');
  if(ov) ov.classList.remove('show');
  certModalFromGate = false;
}

function renderDesktopStaleCertBanner(staleCerts){
  const anchor = $('#installHint');
  if(!anchor || !anchor.parentElement) return;
  let box = $('#certStaleBanner');
  if(!staleCerts || !staleCerts.length){
    if(box) box.remove();
    return;
  }
  if(!box){
    box = document.createElement('div');
    box.id = 'certStaleBanner';
    box.className = 'cert-banner';
    box.style.cssText = 'margin-top:10px;flex-direction:column;gap:4px;font-size:12px;line-height:1.5;';
    anchor.insertAdjacentElement('afterend', box);
  }
  const rows = staleCerts.map(c => {
    const tag = t(c.expired ? 'cert.tag_expired' : 'cert.tag_legacy');
    return '<div class="set-stale-cert-row">'
      + '<span class="u-ellip-nw">' + esc(c.subject || 'qing Root CA') + t('cert.until_prefix') + esc(c.notAfter || '-') + ' (' + tag + ')</span>'
      + '<span class="u-op75">' + esc((c.thumbprint || '').slice(0, 12)) + '…</span>'
      + '</div>';
  }).join('');
  box.innerHTML =
    '<div class="u-row-between">'
    + '<strong class="u-orange">' + esc(t('cert.stale_detected', { n: staleCerts.length })) + '</strong>'
    + '<button class="btn sm danger" id="btnCertCleanupStale" type="button">' + esc(t('cert.btn_cleanup_stale')) + '</button>'
    + '</div>' + rows;
  const btn = $('#btnCertCleanupStale');
  if(btn){
    btn.onclick = async () => {
      const ok = await openConfirm({
        text: t('cert.stale_clean_confirm', { n: staleCerts.length }),
        okText: t('common.delete'),
        okVariant: 'danger',
      });
      if(!ok) return;
      btn.disabled = true;
      btn.textContent = t('cert.cleaning');
      try{
        const r = await coreFetch(CORE + '/api/cert/cleanup', {
          method:'POST',
          headers:{'Content-Type':'application/json'},
          body: JSON.stringify({ thumbprints: staleCerts.map(x => x.thumbprint) })
        });
        const j = await r.json().catch(()=>({}));
        if(r.ok && j.ok){
          toast(j.message || t('cert.stale_cleaned'));
          await refreshCertModalData(true);
        }else{
          toast(j.error || t('cert.stale_clean_failed'));
        }
      }catch(e){
        toast(t('cert.stale_clean_failed_msg', { msg: coreErrText(e) }));
      }finally{
        if(btn){ btn.disabled = false; btn.textContent = t('cert.btn_cleanup_stale'); }
      }
    };
  }
}

function bindCertModal(){
  const dlg = $('#certDlg');
  if(!dlg || dlg._bound) return;
  dlg._bound = true;
  renderCertModalOsDocs();

  const c1 = $('#btnCloseCert'), c2 = $('#btnCloseCertFoot'), ov = $('#certOverlay');
  if(c1) c1.onclick = closeCertModal;
  if(c2) c2.onclick = closeCertModal;
  if(ov) ov.onclick = closeCertModal;

  const tabs = $('#certTabs');
  if(tabs) tabs.addEventListener('click', (e)=>{
    const b = e.target.closest('[data-cert-tab]');
    if(b) switchCertTab(b.dataset.certTab, true);
  });

  const recheck = $('#btnCertRecheck');
  if(recheck) recheck.onclick = async ()=>{
    const hint = $('#installHint');
    if(hint){ hint.textContent = t('cert.rechecking'); hint.style.color = 'var(--fg3)'; }
    await refreshCertModalData(true);
    if(hint){
      if(certVerified && certInstalled){
        hint.textContent = t('cert.recheck_ok'); hint.style.color = 'var(--green)';
      }else if(certVerified && !certInstalled){
        hint.textContent = t('cert.recheck_missing'); hint.style.color = 'var(--orange)';
      }else{
        hint.textContent = t('cert.recheck_unsupported'); hint.style.color = 'var(--fg3)';
      }
    }
  };

  const autoBtn = $('#btnAutoInstall');
  let certModalInstallBusy = false;
  if(autoBtn) autoBtn.onclick = async ()=>{
    if(certModalInstallBusy) return;
    let force = false;
    if(certVerified && certInstalled === true){
      const storeText = typeof certStoreDisplayText === 'function'
        ? certStoreDisplayText(certStore)
        : t(certStore === 'machine' ? 'cert.store_machine' : (certStore === 'user' ? 'cert.store_user' : ((certStore === 'keychain' || certStore === 'login') ? 'cert.store_keychain' : 'cert.store_system')));
      const ok = await openConfirm({
        text: t('cert.reinstall_confirm', { store: storeText }),
        okText: t('cert.btn_reinstall'),
        okVariant: 'primary',
      });
      if(!ok) return;
      force = true;
    }else if(!certVerified){
      force = true;
    }
    certModalInstallBusy = true;
    autoBtn.disabled = true;
    const hint = $('#installHint');
    if(hint){ hint.textContent = t('cert.installing'); hint.style.color = 'var(--fg3)'; }
    try{
      const res = await fetch(CORE + '/api/cert/install', {
        method:'POST',
        headers:{'Content-Type':'application/json'},
        body: JSON.stringify(force ? { force: true } : {}),
      });
      const d = await res.json();
      if(typeof d.installed === 'boolean') certInstalled = d.installed;
      if(typeof d.verified === 'boolean') certVerified = d.verified;
      if(typeof d.store === 'string') certStore = d.store;
      if(d.ok){
        await refreshCertModalData(true);
        if(certInstalled === true && !sslEnabled){
          await toggleAutoDecrypt(true, { silent: true });
        }
        syncCertModalUI();
        if(hint){
          const msg = sslEnabled
            ? t('cert.install_ok_ssl')
            : t('cert.install_ok_msg', { msg: esc(d.message || t('cert.install_success')) });
          hint.innerHTML = qSvg('ic_state_done') + ' ' + msg;
          hint.style.color = 'var(--green)';
        }
        toast(t(sslEnabled ? 'cert.install_toast_ssl' : 'cert.install_toast'));
      }else{
        if(hint){
          hint.innerHTML = qSvg('ic_state_error') + ' ' + esc(d.error || t('cert.install_fail'));
          hint.style.color = 'var(--red)';
        }
        syncCertModalUI();
      }
    }catch(e){
      if(hint){
        hint.innerHTML = qSvg('ic_state_error') + ' ' + t('cert.core_unresponsive');
        hint.style.color = 'var(--red)';
      }
      if(typeof probeOnline === 'function') probeOnline();
    }finally{
      certModalInstallBusy = false;
      autoBtn.disabled = false;
    }
  };

  const enableBtn = $('#btnCertEnableSsl');
  if(enableBtn) enableBtn.onclick = async ()=>{
    const ok = await toggleAutoDecrypt(true);
    if(ok) syncCertModalUI();
  };

  const forceBtn = $('#btnCertForceEnable');
  if(forceBtn) forceBtn.onclick = async ()=>{
    const ok = await toggleAutoDecrypt(true, { force: true });
    if(ok) closeCertModal();
  };

  const copyPath = $('#btnCertCopyPath');
  if(copyPath) copyPath.onclick = ()=>{
    const txt = ($('#certPath') && $('#certPath').textContent) || '';
    if(!txt || txt.startsWith('加载')) return; // i18n-ignore: legacy loading sentinel
    qCopyText(txt, t('cert.path_copied'));
  };
  const copyPem = $('#btnCertCopyPem');
  if(copyPem) copyPem.onclick = ()=>{
    const txt = ($('#certPem') && $('#certPem').textContent) || '';
    if(!txt || txt.startsWith('加载')) return; // i18n-ignore: legacy loading sentinel
    qCopyText(txt, t('cert.pem_copied'));
  };

  const qrBtn = $('#btnCertOpenQR');
  if(qrBtn) qrBtn.onclick = ()=>{ closeCertModal(); if(typeof openCertQR === 'function') openCertQR(); };
  const andBtn = $('#btnCertOpenAndroid');
  if(andBtn) andBtn.onclick = ()=>{ closeCertModal(); if(typeof installCertAndroid === 'function') installCertAndroid(); };
  const javaBtn = $('#btnCertOpenJava');
  if(javaBtn) javaBtn.onclick = ()=>{ if(typeof installCertJavaVM === 'function') installCertJavaVM(); };

  const dlHint = $('#dlHint');
  const dl = async (kind)=>{
    const st = await exportCACert(kind);
    if(dlHint){
      if(st === 'ok'){ dlHint.textContent = t('cert.exported'); dlHint.style.color = 'var(--green)'; }
      else if(st === 'cancel'){ dlHint.textContent = ''; dlHint.style.removeProperty('color'); }
    }
  };
  if($('#btnDlMobileconfig')) $('#btnDlMobileconfig').onclick = ()=> dl('mobileconfig');
  if($('#btnDlCrt')) $('#btnDlCrt').onclick = ()=> dl('crt');
  if($('#btnDlPem')) $('#btnDlPem').onclick = ()=> dl('pem');
  if($('#btnDlZero')) $('#btnDlZero').onclick = ()=> dl('zero');
  if($('#btnDlP12')) $('#btnDlP12').onclick = ()=> dl('p12');
}

// 设置弹窗：代理类型 / 网卡 / 端口 / 系统代理
