// ============================================================
// 统一参数表
// ------------------------------------------------------------
// 为什么单做一套：改前「表单参数 / 参数(query) / Multiparts」各用一套表
// （.reqhdr-table / .hdr-table / .kv-table，列宽 38%/34%/40%、字重 400/600/400、
// 内边距 7/12 与 8/12 混用，标题行与工具组也只有表单参数有），而且只有
// 「multipart 里带图片」才出表格 ⇒ 纯文本 multipart / 响应体表单直接看不到结构。
// 这里把「解析 → 视图集合 → 表格渲染 → 交互」收成一条通路，请求/响应共用。
//
// 数据模型：spec = { kind, title, guessed?, rows: [{ k, v, file? }] }
// file = { name, type, size, idx, img, hasBytes }（idx 指向 multipartParts 的下标）
// 虚拟滚动：>200 行才启用；≤200 行仍一次性渲染，行为与旧实现一致。
// ============================================================
const KV_TABLES = Object.create(null);
let _kvSeq = 0;
const KV_VIRT_THRESHOLD = 200;
const KV_ROW_H = 33;
// 正文内查找需要真实 DOM ⇒ 查找时展开全部行；超大表设上限，避免把主线程卡住
const KV_FIND_MAX = 20000;

// Content-Type 里的 charset（没有就空串）
function kvCharset(ct){
  const m = String(ct || '').match(/charset\s*=\s*"?([\w.-]+)/i);
  return m ? m[1].toLowerCase() : '';
}
// 按 charset 解码 %XX 与 +：decodeURIComponent 只认 UTF-8，
// GBK/GB18030 表单会整段解码失败并把原串留给用户（实测 name=%C4%E3%BA%C3）。
function decodeFormComponent(s, charset){
  const base = String(s == null ? '' : s);
  const enc = (charset && charset !== 'utf-8' && charset !== 'utf8') ? charset : 'utf-8';
  const bytes = [];
  for(let i = 0; i < base.length; i++){
    const ch = base[i];
    if(ch === '%' && /^[0-9a-fA-F]{2}$/.test(base.substr(i + 1, 2))){
      bytes.push(parseInt(base.substr(i + 1, 2), 16)); i += 2; continue;
    }
    if(ch === '+'){ bytes.push(0x20); continue; }
    const one = new TextEncoder().encode(ch);
    for(let j = 0; j < one.length; j++) bytes.push(one[j]);
  }
  try{ return new TextDecoder(enc).decode(new Uint8Array(bytes)); }
  catch(e){
    try{ return new TextDecoder('utf-8').decode(new Uint8Array(bytes)); }
    catch(e2){ return base; }
  }
}
function parseFormCharset(s, charset){
  if(!s) return [];
  return String(s).split('&').filter(p => p !== '').map(p => {
    const i = p.indexOf('=');
    const k = i < 0 ? p : p.slice(0, i);
    const v = i < 0 ? '' : p.slice(i + 1);
    return [decodeFormComponent(k, charset), decodeFormComponent(v, charset)];
  });
}
// 解析函数对外的唯一入口由调用方（index.html 原 parseForm）转调本函数

// 保守猜型：只在「没有 Content-Type 或 text/plain」时用，避免把正文误判成表单。
// 判据刻意收窄：≤4KB、无换行、不含 { [ <、每段都有 =、键名无空白。
function looksLikeForm(body){
  const s = String(body || '');
  if(!s || s.length > 4096) return false;
  if(/[\r\n]/.test(s)) return false;
  if(/[<{\[]/.test(s)) return false;
  const pairs = s.split('&').filter(Boolean);
  if(!pairs.length) return false;
  for(const p of pairs){
    const i = p.indexOf('=');
    if(i <= 0) return false;
    if(/\s/.test(p.slice(0, i))) return false;
  }
  return true;
}

// multipart 段 → 表格行（文件/图片字段用 file 对象，文本字段直接给值）
function multipartRowsFrom(parts){
  return (parts || []).map((p, i) => {
    const name = p.name || QI18N.t('df.unnamed_field');
    if(p.filename){
      const size = Number(p.bytes ? p.bytes.length : (p.size || 0));
      return { k: name, v: '', file: {
        name: p.filename, type: p.contentType || '', size: size,
        idx: i, img: isImagePart(p), hasBytes: !!p.bytes,
      } };
    }
    return { k: name, v: partText(p) };
  });
}
// 响应侧也走同一套：multipartParts 读的是 req* 字段，这里按通用入参切
function multipartPartsOf(headers, body, b64){
  const ct = headerVal(headers, 'content-type');
  const boundary = multipartBoundary(ct);
  if(!boundary) return [];
  if(b64){
    try{
      const raw = (b64 instanceof Uint8Array) ? b64 : bytesFromBase64(b64);
      const parts = parseMultipartFromBytes(raw, boundary);
      if(parts.length) return parts;
    }catch(e){ /* 落到文本退化分支 */ }
  }
  return parseMultipartParts(body || '', boundary)
    .map(p => ({ name:p.name, filename:p.filename, contentType:p.contentType, bytes:null, size:(p.body||'').length, text:p.body }));
}
function kvPairsRows(pairs){
  return (pairs || []).map(p => ({ k: p[0], v: p[1] }));
}

// 请求体：视图集合 + 表格数据（同一次解析，按正文长度与 lite 状态缓存）
function reqBodyPlan(f){
  const n = (f.reqBody || '').length + (f._reqBytes ? f._reqBytes.length : 0) + (f.reqBodyBase64 || '').length + (f.reqBodyRaw || '').length + (isReqBodyLite(f) ? -1 : 0);
  if(f._planReq && f._planReqN === n) return f._planReq;
  const ct = f.reqContentType || headerVal(f.reqHeaders, 'content-type') || '';
  const cs = kvCharset(ct);
  const body = f.reqBody || '';
  const lite = isReqBodyLite(f);
  let views, spec = null;
  // 图片请求体：Image | Hex，默认 Image。不要走 Text —— 125KB 二进制文本布局实测 2.4s。
  if(hasReqImage(f)){
    const plan = { views:['image','hex'], spec:null };
    f._planReq = plan; f._planReqN = n;
    return plan;
  }
  if(/multipart\/form-data/i.test(ct)){
    if(lite){
      const plan = { views:['multiparts','text','hex'], spec:null };
      f._planReq = plan; f._planReqN = n;
      return plan;
    }
    const parts = multipartParts(f);
    if(parts.length){
      spec = { kind:'multipart', title:QI18N.t('df.form_fields'), rows: multipartRowsFrom(parts) };
      views = ['multiparts','text','hex'];
    }
  }
  if(!views){
    if(lite && /x-www-form-urlencoded/i.test(ct)){
      views = ['urlencode','text','hex'];
    } else {
      const pairs = /x-www-form-urlencoded/i.test(ct) ? parseFormCharset(body, cs) : [];
      if(pairs.length){
        spec = { kind:'form', title:QI18N.t('df.form_params'), rows: kvPairsRows(pairs) };
        views = ['urlencode','text','hex'];
      } else if((!ct || /^text\/plain/i.test(ct)) && looksLikeForm(body)){
        spec = { kind:'form', title:QI18N.t('df.form_guessed_full'), guessed:true, rows: kvPairsRows(parseFormCharset(body, cs)) };
        views = ['urlencode','text','hex'];
      } else if(bodyCodecOf(ct, body, bodyCodecNeedsBytes(ct) ? decBodyBytes(f._reqBytes || f.reqBodyRaw || f.reqBodyBase64, body) : null, f, 'req')){
        views = ['decoded','text','hex'];
      } else if(isJsonText(ct, body)){
        views = ['json','text','hex'];
      } else if(isBinaryReqBody(f)){
        views = ['hex','text'];
      } else {
        views = ['text','hex'];
      }
    }
  }
  const plan = { views, spec };
  f._planReq = plan; f._planReqN = n;
  return plan;
}
// 响应体：同上（标签用 Raw 而不是 Text，沿用响应侧既有命名）
function respBodyPlan(f){
  const n = (f.respBody || '').length + (f._respBytes ? f._respBytes.length : 0) + (f.respBodyBase64 || '').length + (isRespBodyLite(f) ? -1 : 0);
  if(f._planResp && f._planRespN === n) return f._planResp;
  const ct = f.respContentType || headerVal(f.respHeaders, 'content-type') || '';
  const cs = kvCharset(ct);
  const body = f.respBody || '';
  const lite = isRespBodyLite(f);
  let views, spec = null;
  if(hasRespImage(f)){
    views = ['image','hex'];
  } else if(lite && /multipart\/form-data/i.test(ct)){
    views = ['multiparts','raw','hex'];
  } else if(lite && /x-www-form-urlencoded/i.test(ct)){
    views = ['urlencode','raw','hex'];
  } else {
    const parts = /multipart\/form-data/i.test(ct) ? multipartPartsOf(f.respHeaders, body, f._respBytes || f.respBodyBase64) : [];
    const pairs = /x-www-form-urlencoded/i.test(ct) ? parseFormCharset(body, cs) : [];
    if(parts.length){
      spec = { kind:'multipart', title:QI18N.t('df.form_fields'), rows: multipartRowsFrom(parts) };
      views = ['multiparts','raw','hex'];
    } else if(pairs.length){
      spec = { kind:'form', title:QI18N.t('df.form_params'), rows: kvPairsRows(pairs) };
      views = ['urlencode','raw','hex'];
    } else if((!ct || /^text\/plain/i.test(ct)) && looksLikeForm(body)){
      spec = { kind:'form', title:QI18N.t('df.form_guessed_full'), guessed:true, rows: kvPairsRows(parseFormCharset(body, cs)) };
      views = ['urlencode','raw','hex'];
    } else {
      const isJsonBody = /json/i.test(ct) || /^[[{]/.test(bodySniffHead(body));
      views = isJsonBody ? ['json','tree','raw','hex'] : ['raw','hex'];
      if(bodyCodecOf(ct, body, bodyCodecNeedsBytes(ct) ? decBodyBytes(f._respBytes || f.respBodyBase64, body) : null, f, 'resp')) views.unshift('decoded');
    }
  }
  const plan = { views, spec };
  f._planResp = plan; f._planRespN = n;
  return plan;
}

// ---------- 表格渲染 ----------
const KV_ICON = {
  search: qSvg('ui_search'),
  sortNone: qSvg('ic_action_sort'),
  sortAsc: qSvg('ic_action_sort_up'),
  sortDesc: qSvg('ic_action_sort_down'),
  copy: qSvg('ic_action_copy'),
  json: qSvg('ic_code_json'),
  save: qSvg('ic_action_download'),
  text: qSvg('ic_editor_text'),
};
function kvToolBtn(act, title, icon, extraCls){
  return `<button type="button" class="tb${extraCls ? ' ' + extraCls : ''}" data-kvact="${act}" data-tip="${esc(title)}">${icon}</button>`;
}
function kvRowHTML(row, i){
  const key = `<td class="rhk rh-cell" data-kvcol="k"><span class="kv-k-txt">${esc(row.k)}</span></td>`;
  let val;
  if(row.file){
    const fl = row.file;
    const tip = fl.img ? (fl.hasBytes ? QI18N.t('df.click_preview_img') : QI18N.t('df.no_bytes_preview')) : (fl.hasBytes ? QI18N.t('df.click_save_file') : QI18N.t('df.no_bytes_save'));
    val = `<td class="rhv rht-file"><span class="mp-file${fl.img && fl.hasBytes ? ' mp-img' : ''}${fl.hasBytes ? '' : ' mp-nobytes'}" data-kvfile="${i}"`
        + ` tabindex="0" role="button" data-tip="${esc(tip)}">`
        + `<span class="mp-fname">${esc(fl.name)}</span>`
        + (fl.type ? `<span class="mp-ftype">${esc(String(fl.type).split(';')[0])}</span>` : '')
        + `<span class="mp-fsize">${esc(fmtSize(fl.size))}</span>`
        + `</span>`
        + `<span class="qd-row-acts"><button type="button" class="qd-mini-btn" data-kv-cpv="${i}" data-tip="${esc(QI18N.t('df.copy_filename'))}">${KV_ICON.copy}</button><button type="button" class="qd-mini-btn" data-kv-cpl="${i}" data-tip="${esc(QI18N.t('df.copy_line'))}">${KV_ICON.text}</button></span>`
        + `</td>`;
  } else {
    const vRaw = row.v || '';
    const vHtml = (typeof isDisplayUrl === 'function' && isDisplayUrl(String(vRaw)) && typeof renderHighlightUrlHtml === 'function')
      ? renderHighlightUrlHtml(vRaw) : esc(vRaw);
    val = `<td class="rhv rh-cell" data-kvcol="v"><span class="kv-v-txt">${vHtml}</span>`
        + `<span class="qd-row-acts"><button type="button" class="qd-mini-btn" data-kv-cpv="${i}" data-tip="${esc(QI18N.t('bc.copy_value'))}">${KV_ICON.copy}</button><button type="button" class="qd-mini-btn" data-kv-cpl="${i}" data-tip="${esc(QI18N.t('df.copy_line'))}">${KV_ICON.text}</button></span>`
        + `</td>`;
  }
  return `<tr data-kvi="${i}">${key}${val}</tr>`;
}
// 渲染表格外壳；数据挂在 KV_TABLES 里，insert 后由 kvMountAll 建窗。
function kvRenderTable(spec, f, side){
  const id = 'kv' + (++_kvSeq);
  const rows = (spec.rows || []).map((r, idx) => Object.assign({}, r, { _idx: idx }));
  KV_TABLES[id] = { spec: spec, flow: f, side: side || 'req', rows: rows.slice(), allRows: rows, sortDir: 'none', q: '', mounted: false };
  const tools = kvToolBtn('sort', QI18N.t('df.sort_default'), KV_ICON.sortNone, 'is-muted')
    + kvToolBtn('copy', QI18N.t('common.copy'), KV_ICON.copy)
    + kvToolBtn('json', QI18N.t('df.copy_as_json'), KV_ICON.json)
    + kvToolBtn('save', QI18N.t('df.save_as_txt'), KV_ICON.save);
  const filterHtml = rows.length > 0
    ? `<div class="qd-filter-box">${KV_ICON.search}`
      + `<input type="text" data-kv-filter="1" data-qsearch placeholder="${esc(QI18N.t('df.filter_kv_ph'))}" spellcheck="false" value="">`
      + `<span class="qd-filter-count" data-kv-cnt="1"></span></div>`
    : '';
  return `<div class="reqhdr kvtable" data-kvid="${id}">`
    + `<div class="reqhdr-bar"><span class="reqhdr-title">${esc(spec.title)}</span>`
    + `<div class="qd-bar-right">${filterHtml}<div class="reqhdr-tools">${tools}</div></div></div>`
    + `<div class="reqhdr-body" data-kvbody="1"><table class="reqhdr-table"><tbody></tbody></table></div>`
    + `</div>`;
}
function kvApplyFilterAndSort(entry){
  let list = entry.allRows.slice();
  if(entry.sortDir === 'asc'){
    list.sort((a, b) => String(a.k).toLowerCase().localeCompare(String(b.k).toLowerCase()) || (a._idx - b._idx));
  } else if(entry.sortDir === 'desc'){
    list.sort((a, b) => String(b.k).toLowerCase().localeCompare(String(a.k).toLowerCase()) || (a._idx - b._idx));
  }
  const qLow = (entry.q || '').trim().toLowerCase();
  entry.rows = qLow
    ? list.filter(r => String(r.k || '').toLowerCase().includes(qLow) || kvRowText(r).toLowerCase().includes(qLow))
    : list;
  const cnt = entry.host ? entry.host.querySelector('[data-kv-cnt]') : null;
  if(cnt){
    cnt.textContent = qLow ? `${entry.rows.length}/${entry.allRows.length}` : '';
  }
}
function kvRowHeight(entry){
  if(entry.rowH) return entry.rowH;
  const tr = entry.body.querySelector('tr[data-kvi]');
  entry.rowH = (tr && tr.offsetHeight) || KV_ROW_H;
  return entry.rowH;
}
function kvRenderWindow(entry, reset){
  const body = entry.body, tbody = body ? body.querySelector('tbody') : null;
  if(!tbody) return;
  const rows = entry.rows, total = rows.length;
  if(!total && entry.allRows.length > 0){
    entry.virtual = false;
    tbody.innerHTML = `<tr class="kvpad kvmore"><td colspan="2">${esc(QI18N.t('df.no_match_total', { total: entry.allRows.length }))}</td></tr>`;
    return;
  }
  const virtual = total > KV_VIRT_THRESHOLD && !entry.expandAll;
  entry.virtual = virtual;
  if(!virtual){
    const shown = entry.expandAll ? Math.min(total, KV_FIND_MAX) : total;
    let html = rows.slice(0, shown).map((r, i) => kvRowHTML(r, i)).join('');
    if(shown < total){
      html += `<tr class="kvpad kvmore"><td colspan="2">${esc(QI18N.t('df.kv_find_limit', { total: total, shown: shown }))}</td></tr>`;
    }
    tbody.innerHTML = html;
    return;
  }
  const isInit = !!(reset && !entry.rowH);
  const h = isInit ? KV_ROW_H : kvRowHeight(entry);
  const viewH = isInit ? 420 : (body.clientHeight || 420);
  const per = Math.max(12, Math.ceil(viewH / h) + 4);
  if(reset && !isInit) body.scrollTop = 0;
  const st = reset ? 0 : (body.scrollTop || 0);
  let start = Math.max(0, Math.floor(st / h) - 2);
  let end = Math.min(total, start + per);
  entry.start = start; entry.end = end;
  let html = '';
  if(start > 0) html += `<tr class="kvpad"><td colspan="2" style="height:${start * h}px"></td></tr>`; // ssot-allow: 虚拟滚动动态占位高
  for(let i = start; i < end; i++) html += kvRowHTML(rows[i], i);
  const bottom = (total - end) * h;
  if(bottom > 0) html += `<tr class="kvpad" data-kvbot="1"><td colspan="2" style="height:${bottom}px"></td></tr>`; // ssot-allow: 虚拟滚动动态占位高
  tbody.innerHTML = html;
  if(!entry.rowH && !isInit) kvRowHeight(entry);
}
// 正文内查找依赖真实 DOM：查找态把虚拟表展开成静态表，关闭查找后收回窗口。
// 只有「当前文档里还挂着」的表才处理（切走会话后 KV_TABLES 里会有陈旧条目）。
function kvSetFindExpand(on, side){
  Object.keys(KV_TABLES).forEach(k => {
    const e = KV_TABLES[k];
    if(!e || !e.mounted || !e.body || !e.body.isConnected) return;
    if(side && e.side !== side) return;
    const want = !!on && e.rows.length > KV_VIRT_THRESHOLD;
    if(!!e.expandAll === want) return;
    e.expandAll = want;
    kvRenderWindow(e, true);
  });
}
function kvAdjustPad(){}
function kvRowText(row){
  return row.file ? row.file.name : String(row.v == null ? '' : row.v);
}
function kvTool(entry, act){
  const rows = entry.rows;
  if(act === 'sort'){
    entry.sortDir = entry.sortDir === 'none' ? 'asc' : (entry.sortDir === 'asc' ? 'desc' : 'none');
    kvApplyFilterAndSort(entry);
    kvRenderWindow(entry, true);
    const btn = entry.host.querySelector('[data-kvact="sort"]');
    if(btn){
      btn.classList.toggle('on', entry.sortDir !== 'none');
      btn.classList.toggle('is-muted', entry.sortDir === 'none');
      btn.innerHTML = entry.sortDir === 'asc' ? KV_ICON.sortAsc : (entry.sortDir === 'desc' ? KV_ICON.sortDesc : KV_ICON.sortNone);
      btn.setAttribute('data-tip', entry.sortDir === 'asc' ? QI18N.t('df.sort_asc') : (entry.sortDir === 'desc' ? QI18N.t('df.sort_desc') : QI18N.t('df.sort_default')));
    }
    return;
  }
  if(act === 'copy'){
    qCopyText(rows.map(r => r.k + '=' + kvRowText(r)).join('&'), QI18N.t('common.copied'));
    return;
  }
  if(act === 'json'){
    const o = {};
    rows.forEach(r => {
      const v = kvRowText(r);
      if(o[r.k] === undefined) o[r.k] = v;
      else if(Array.isArray(o[r.k])) o[r.k].push(v);
      else o[r.k] = [o[r.k], v];
    });
    qCopyText(JSON.stringify(o, null, 2), QI18N.t('df.copied_json'));
    return;
  }
  if(act === 'save'){
    downloadText(rows.map(r => r.k + '=' + kvRowText(r)).join('\n'), entry.flow, 'form');
  }
}
// 文件/图片字段：图片点开预览，其它文件点开保存（与旧 Multiparts 行为一致）
function kvOpenFile(flow, idx, side){
  const parts = (side === 'resp')
    ? multipartPartsOf((flow || {}).respHeaders, (flow || {}).respBody, (flow || {})._respBytes || (flow || {}).respBodyBase64)
    : multipartParts(flow || {});
  const p = parts[idx];
  if(!p){ toast(QI18N.t('df.file_missing')); return; }
  if(isImagePart(p)){
    const src = partImageDataURL(p);
    if(!src){ toast(QI18N.t('df.preview_no_bytes')); return; }
    const full = document.createElement('div');
    full.className = 'multipart-lightbox';
    full.innerHTML = `<img src="${src}" alt="${esc(p.filename || 'image')}">`
      + `<button class="mp-copy" type="button" data-tip="${esc(QI18N.t('df.copy_image'))}">${esc(QI18N.t('df.copy_image'))}</button>`;
    document.body.appendChild(full);
    let offEsc = null;
    const close = () => {
      if(offEsc){ offEsc(); offEsc = null; }
      if(window.QMOTION) QMOTION.leaveAndRemove(full, 'dlg');
      else full.remove();
    };
    if(window.LAYER && LAYER.regEsc){
      offEsc = LAYER.regEsc({
        id: 'mpLightbox',
        priority: 91,
        isOpen: () => full.isConnected,
        onEscape: close
      });
    }
    const cbtn = full.querySelector('.mp-copy');
    if(cbtn) cbtn.onclick = (e) => { e.stopPropagation(); copyMultipartImage(p); };
    full.onclick = close;
    return;
  }
  if(!p.bytes || !p.bytes.length){ toast(QI18N.t('df.save_no_bytes')); return; }
  qingDownload(p.filename || ('part-' + idx + '.bin'), new Blob([p.bytes], { type: p.contentType || 'application/octet-stream' }));
}
// 展开的单元格在「点其它任何区域」时收起回一行（与旧表单区同一套交互）。
// 旧实现挂的是 `#reqFormBody .kv-scroll.kv-open`，统一表格后改挂 `.kvtable`。
let _kvOutsideBound = false;
function kvBindOutsideCollapse(){
  if(_kvOutsideBound) return;
  _kvOutsideBound = true;
  document.addEventListener('mousedown', (ev) => {
    document.querySelectorAll('.kvtable .kv-scroll.kv-open').forEach(sc => {
      const td = sc.closest('td');
      if(td && td.contains(ev.target)) return;
      sc.classList.remove('kv-open');
      sc.classList.add('kv-fold');
      const host = sc.closest('[data-kvid]');
      const e = host ? KV_TABLES[host.getAttribute('data-kvid')] : null;
      if(e) requestAnimationFrame(() => kvAdjustPad(e));
    });
  }, true);
}
// 重新渲染会整块替换 #reqBody/#respBody，旧表 DOM 随之脱离文档；缓存若一直持有
// 这些条目，100 次详情切换就留下 100 份断开的表（连带整份 flow，内存泄漏）。
// 挂载完成后统一回收。判据用 body.isConnected：仍在文档里的（请求/响应双侧、
// 关闭详情仅隐藏的情况）一律保留；查找展开/排序复制/附件/虚拟滚动只作用于在文档中的表。
function kvPruneDetached(){
  Object.keys(KV_TABLES).forEach(k => {
    const e = KV_TABLES[k];
    if(e && (!e.body || !e.body.isConnected)){
      if(e._ro){ try{ e._ro.disconnect(); }catch(_e){} e._ro = null; }
      delete KV_TABLES[k];
    }
  });
}
function kvMountAll(){
  kvBindOutsideCollapse();
  document.querySelectorAll('[data-kvid]').forEach(host => {
    const entry = KV_TABLES[host.getAttribute('data-kvid')];
    if(!entry || entry.mounted) return;
    entry.mounted = true;
    entry.host = host;
    entry.body = host.querySelector('[data-kvbody]');
    if(entry.body){
      entry.body.addEventListener('scroll', () => {
        if(!entry.virtual || entry.raf) return;
        entry.raf = requestAnimationFrame(() => { entry.raf = 0; kvRenderWindow(entry, false); });
      }, { passive: true });
      if(typeof ResizeObserver === 'function'){
        let lastH = 0;
        entry._ro = new ResizeObserver(() => {
          if(!entry.body || !entry.body.isConnected){
            if(entry._ro){ try{ entry._ro.disconnect(); }catch(_e){} entry._ro = null; }
            return;
          }
          const nh = entry.body.clientHeight;
          if(nh > 0 && nh !== lastH){
            lastH = nh;
            if(entry.virtual) kvRenderWindow(entry, false);
          }
        });
        entry._ro.observe(entry.body);
      }
      entry.body.addEventListener('click', (e) => {
        const t = e.target;
        if(!t || typeof t.closest !== 'function') return;
        const cpv = t.closest('[data-kv-cpv]');
        if(cpv){
          e.preventDefault(); e.stopPropagation();
          const row = entry.rows[Number(cpv.getAttribute('data-kv-cpv'))];
          if(row){
            const val = row.file ? String(row.file.name || '') : String(row.v || '');
            copyText(val, row.file ? QI18N.t('df.copied_filename') : QI18N.t('df.copied_value'));
          }
          return;
        }
        const cpl = t.closest('[data-kv-cpl]');
        if(cpl){
          e.preventDefault(); e.stopPropagation();
          const row = entry.rows[Number(cpl.getAttribute('data-kv-cpl'))];
          if(row){
            const val = row.file ? String(row.file.name || '') : String(row.v || '');
            copyText(`${row.k || ''}: ${val}`, QI18N.t('df.copied_line'));
          }
          return;
        }
        const fl = t.closest('[data-kvfile]');
        if(fl){ e.preventDefault(); e.stopPropagation(); kvOpenFile(entry.flow, Number(fl.getAttribute('data-kvfile')), entry.side); return; }
        const td = t.closest('td.rh-cell');
        if(td && window.QKVOverlay){
          const tr = td.closest('tr');
          const idx = tr ? Number(tr.getAttribute('data-kvi')) : -1;
          const row = idx >= 0 ? entry.rows[idx] : null;
          if(row){
            const txt = td.getAttribute('data-kvcol') === 'k' ? String(row.k || '') : kvRowText(row);
            window.QKVOverlay.openReadonly(td, txt);
          }
        }
      });
      entry.body.addEventListener('keydown', (e) => {
        const t = e.target;
        if(!t || typeof t.closest !== 'function') return;
        const fl = t.closest('[data-kvfile]');
        if(fl && (e.key === 'Enter' || e.key === ' ')){ e.preventDefault(); kvOpenFile(entry.flow, Number(fl.getAttribute('data-kvfile')), entry.side); }
      });
    }
    const finp = host.querySelector('[data-kv-filter]');
    if(finp){
      let kvt = 0;
      finp.addEventListener('input', () => {
        entry.q = finp.value;
        clearTimeout(kvt);
        kvt = setTimeout(() => { kvApplyFilterAndSort(entry); kvRenderWindow(entry, true); }, 90);
      });
      finp.addEventListener('keydown', (e) => {
        if(e.key === 'Escape' && finp.value){
          e.stopPropagation();
          finp.value = '';
          entry.q = '';
          kvApplyFilterAndSort(entry);
          kvRenderWindow(entry, true);
        }
      });
    }
    const tools = host.querySelector('.reqhdr-tools');
    if(tools) tools.addEventListener('click', (e) => {
      const t = e.target;
      if(!t || typeof t.closest !== 'function') return;
      const btn = t.closest('[data-kvact]');
      if(btn) kvTool(entry, btn.getAttribute('data-kvact'));
    });
    kvRenderWindow(entry, true);
  });
  kvPruneDetached();
}
// 响应体「内存副本为空但已落盘」时，Hex 视图直接从文件读前 256KB（与状态条按钮同源）
async function kvFillFileHex(){
  const hosts = document.querySelectorAll('[data-bodyfile-hex]');
  for(const host of hosts){
    const id = host.getAttribute('data-bodyfile-hex');
    if(!id || host.getAttribute('data-filled') === '1') continue;
    host.setAttribute('data-filled', '1');
    try{
      const res = await fetch(flowApiBase(id) + '/body', { headers: { Range: 'bytes=0-262143' } });
      if(!res.ok){ host.innerHTML = '<div class="empty-hdr">' + esc(QI18N.t('df.read_raw_fail_cleaned')) + '</div>'; continue; }
      const buf = new Uint8Array(await res.arrayBuffer());
      host.innerHTML = renderHexView(buf);
    }catch(e){
      host.innerHTML = '<div class="empty-hdr">' + esc(QI18N.t('df.read_raw_fail')) + '</div>';
    }
  }
}

// ---------- Urlencode 表单区----------
// ---------- Urlencode 表单区----------
// 布局与请求头区同构：标题行（左标题 + 右工具组）+ 表格（单元格三态，共用 bindKVCells）。
// 与请求头区的**唯一差别**在工具组：不放「文本模式 / 表格模式」切换，改为「保存」——把当前内容导出为 .txt。
// 请求头区工具组动作（表格：复制为JSON / 排序 / 复制 / 文本模式；文本：查找 / 自动换行 / 文本模式 / 表格模式）
function reqHdrTool(tool, f, persist){
  const pairs = reqHeaderPairs(f);
  switch(tool){
    case 'text': case 'textmode': state.reqHdrView = 'text'; if(persist) saveHdrViewPref('text'); clearHdrSel(); refreshReqHdr(); break;
    case 'table': state.reqHdrView = 'table'; if(persist) saveHdrViewPref('table'); state.reqHdrFindOpen = false; clearHdrSel(); refreshReqHdr(); break;
    case 'sort': state.reqHdrSorted = !state.reqHdrSorted; refreshReqHdr(); break;
    case 'wrap': state.reqHdrWrap = !state.reqHdrWrap; refreshReqHdr(); break;
    case 'find': state.reqHdrFindOpen = !state.reqHdrFindOpen; refreshReqHdr(); break;
    case 'copy':
      qCopyText(pairs.map(p => p[0] + ': ' + p[1]).join('\n'), QI18N.t('common.copied'));
      break;
    case 'json': {
      const o = {};
      pairs.forEach(p => { o[p[0]] = p[1]; });
      qCopyText(JSON.stringify(o, null, 2), QI18N.t('df.copied_json'));
      break;
    }
  }
}

// 全站共享键值单元格覆盖展开浮层（只读详情表与断点可编辑表共用）。
// 用 fixed 浮层原地覆盖单元格向下展开，避免改变原行高而挤走下方行。
window.QKVOverlay = (function(){
  let ov = null;
  let anchorTd = null;
  let mode = '';
  let curInput = null;
  let curOpts = null;
  let boundGlobal = false;

  function ensureEl(){
    if(ov && ov.isConnected) return ov;
    ov = document.createElement('div');
    ov.id = 'qkvOverlay';
    ov.setAttribute('role', 'dialog');
    document.body.appendChild(ov);
    return ov;
  }

  function hideTip(){
    if(window.RCTIP && typeof window.RCTIP.hide === 'function'){
      try{ window.RCTIP.hide(); }catch(_e){}
    }
    const tip = document.getElementById('rcTip');
    if(tip) tip.classList.remove('show');
  }

  function bindGlobal(){
    if(boundGlobal) return;
    boundGlobal = true;
    document.addEventListener('mousedown', (ev) => {
      if(!ov || !ov.classList.contains('open')) return;
      if(ov.contains(ev.target)) return;
      close(true);
    }, true);
    const isOvOpen = () => !!(ov && ov.classList.contains('open'));
    if(window.LAYER && typeof LAYER.bindTransientGuard === 'function'){
      LAYER.bindTransientGuard({
        isOpen: isOvOpen,
        contains: (target, path) => !!(ov && ((path && path.indexOf(ov) >= 0) || (target && ov.contains(target)))),
        onDismiss: () => close(true),
        closeOnBlur: false
      });
    } else {
      window.addEventListener('resize', () => {
        if(isOvOpen()) close(true);
      });
    }
    if(window.LAYER && typeof LAYER.regEsc === 'function'){
      LAYER.regEsc({
        id: 'qkvOverlay',
        priority: 96,
        isOpen: isOvOpen,
        onEscape: () => close(true)
      });
    } else {
      document.addEventListener('keydown', (ev) => {
        if(!isOvOpen()) return;
        if(ev.key === 'Escape'){
          ev.preventDefault();
          ev.stopImmediatePropagation();
          close(true);
        }
      }, true);
    }
  }

  function positionBox(td, contentEl, extraH){
    const rect = td.getBoundingClientRect();
    const w = Math.max(Math.round(rect.width), 80);
    const left = Math.max(4, Math.min(rect.left, window.innerWidth - w - 4));
    let top = Math.max(4, rect.top);
    const avail = Math.max(120, window.innerHeight - top - 8 - (extraH || 0));
    const maxH = Math.min(260, avail);
    // 单行单元格覆盖保底不超过 40px：防止同行另一列（或多行换行）把 <tr> 拉高后，
    // 在展开框底部留下大片空白；多行内容仍按自身文本自然撑高到 maxH。
    const minH = Math.max(28, Math.min(Math.round(rect.height), 40));
    ov.style.setProperty('left', left + 'px');
    ov.style.setProperty('top', top + 'px');
    ov.style.setProperty('width', w + 'px');
    ov.style.setProperty('min-height', minH + 'px');
    if(contentEl){
      contentEl.style.setProperty('max-height', maxH + 'px');
    }
    requestAnimationFrame(() => {
      if(!ov || !ov.classList.contains('open')) return;
      const r2 = ov.getBoundingClientRect();
      if(r2.bottom > window.innerHeight - 6){
        const shift = Math.min(r2.top - 6, r2.bottom - (window.innerHeight - 6));
        if(shift > 0) ov.style.setProperty('top', Math.max(4, r2.top - shift) + 'px');
      }
    });
  }

  function close(commit, instant){
    if(mode === 'edit' && commit && curInput && ov){
      const ta = ov.querySelector('.qkv-ta');
      if(ta){
        const cleaned = ta.value.replace(/[\r\n]+/g, ' ');
        if(curInput.value !== cleaned){
          curInput.value = cleaned;
          curInput.dispatchEvent(new Event('input', { bubbles: true }));
        }
      }
      if(curOpts && typeof curOpts.onCommit === 'function'){
        try{ curOpts.onCommit(); }catch(_e){}
      }
    }
    if(ov){
      const ae = document.activeElement;
      if(ae && ov.contains(ae) && typeof ae.blur === 'function'){
        try{ ae.blur(); }catch(_e){}
      }
      const sel = window.getSelection && window.getSelection();
      if(sel && sel.rangeCount && ov.contains(sel.anchorNode)){
        try{ sel.removeAllRanges(); }catch(_e){}
      }
      const wasOpen = ov.classList.contains('open');
      ov.classList.remove('open');
      if(wasOpen && !instant && window.QMOTION && typeof QMOTION.leaveStyle === 'function'){
        const elRef = ov;
        QMOTION.leaveStyle(elRef, 'menu', () => {
          if(!elRef.classList.contains('open')) elRef.innerHTML = '';
        });
      }else{
        if(window.QMOTION && typeof QMOTION.cancelLeave === 'function') QMOTION.cancelLeave(ov);
        ov.innerHTML = '';
      }
    }
    if(anchorTd){
      anchorTd.classList.remove('rh-sel', 'rh-edit');
      anchorTd = null;
    }
    mode = '';
    curInput = null;
    curOpts = null;
  }

  function selectAllInside(el){
    try{
      const r = document.createRange();
      r.selectNodeContents(el);
      const s = window.getSelection();
      s.removeAllRanges();
      s.addRange(r);
    }catch(_e){}
  }

  function openReadonly(td, text, opts){
    if(!td || !td.isConnected) return;
    bindGlobal();
    try{ if(window.QDetail && typeof QDetail.closePopovers === 'function') QDetail.closePopovers(); }catch(_e){}
    close(true, true);
    hideTip();
    const el = ensureEl();
    if(window.QMOTION && typeof QMOTION.cancelLeave === 'function') QMOTION.cancelLeave(el);
    el.style.display = '';
    anchorTd = td;
    mode = 'ro';
    curOpts = opts || null;
    td.classList.add('rh-sel');

    const ro = document.createElement('div');
    ro.className = 'qkv-ro';
    ro.setAttribute('tabindex', '0');
    ro.setAttribute('contenteditable', 'true');
    ro.setAttribute('spellcheck', 'false');
    const rawStr = String(text == null ? '' : text);
    const hlHtml = (opts && opts.html)
      ? opts.html
      : (typeof window.isDisplayUrl === 'function' && window.isDisplayUrl(rawStr) && typeof window.renderHighlightUrlHtml === 'function'
          ? window.renderHighlightUrlHtml(rawStr) : '');
    if(hlHtml){
      ro.innerHTML = hlHtml;
      ro.addEventListener('copy', (e) => {
        try{
          const sel = window.getSelection();
          const txt = sel ? sel.toString() : '';
          if(txt && e.clipboardData){
            e.preventDefault();
            e.clipboardData.setData('text/plain', txt);
          }
        }catch(_e){}
      });
    } else {
      ro.textContent = rawStr;
    }
    el.appendChild(ro);

    let metaH = 0;
    if(opts && opts.flagsHtml){
      const meta = document.createElement('div');
      meta.className = 'qkv-meta';
      meta.innerHTML = opts.flagsHtml;
      el.appendChild(meta);
      metaH = 32;
    }
    el.classList.add('open');
    positionBox(td, ro, metaH);
    ro.focus({ preventScroll: true });
    selectAllInside(ro);

    // 已选中状态下完全交由浏览器原生处理文本选择（单击落光标、拖选部分、双击选词），仅三击兜底整格全选。
    ro.addEventListener('click', (e) => {
      if(e.detail >= 3){
        e.preventDefault();
        selectAllInside(ro);
      }
    });
    ro.addEventListener('beforeinput', e => e.preventDefault());
    ro.addEventListener('paste', e => e.preventDefault());
    ro.addEventListener('drop', e => e.preventDefault());
    ro.addEventListener('cut', e => e.preventDefault());
    ro.addEventListener('keydown', (e) => {
      if((e.ctrlKey || e.metaKey) && (e.key === 'a' || e.key === 'A')){
        e.preventDefault();
        selectAllInside(ro);
        allSelected = true;
        return;
      }
      if(e.key === 'Enter'){ e.preventDefault(); return; }
      if((e.ctrlKey || e.metaKey) && !['c', 'a', 'insert'].includes(e.key.toLowerCase())) e.preventDefault();
    });
  }

  function openEditable(td, inputEl, opts){
    if(!td || !td.isConnected || !inputEl) return;
    bindGlobal();
    try{ if(window.QDetail && typeof QDetail.closePopovers === 'function') QDetail.closePopovers(); }catch(_e){}
    close(true, true);
    hideTip();
    const el = ensureEl();
    if(window.QMOTION && typeof QMOTION.cancelLeave === 'function') QMOTION.cancelLeave(el);
    el.style.display = '';
    anchorTd = td;
    mode = 'edit';
    curInput = inputEl;
    curOpts = opts || null;
    td.classList.add('rh-sel');

    const ta = document.createElement('textarea');
    ta.className = 'qkv-ta';
    ta.setAttribute('spellcheck', 'false');
    ta.rows = 1;
    ta.value = inputEl.value || '';
    el.appendChild(ta);

    let metaH = 0;
    if(opts && opts.isJson && typeof opts.onOpenJson === 'function'){
      const meta = document.createElement('div');
      meta.className = 'qkv-meta';
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'bpbtn mini qkv-json-act';
      btn.textContent = QI18N.t('df.json_fmt_edit');
      btn.addEventListener('mousedown', (ev) => { ev.preventDefault(); ev.stopPropagation(); });
      btn.addEventListener('click', (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const fn = opts.onOpenJson;
        close(true, true);
        fn();
      });
      meta.appendChild(btn);
      el.appendChild(meta);
      metaH = 32;
    }
    el.classList.add('open');

    const rect = td.getBoundingClientRect();
    const minEditH = Math.max(26, Math.min(Math.round(rect.height) - 2, 38));
    function autoGrow(){
      const maxH = Math.min(260, Math.max(120, window.innerHeight - rect.top - 12 - metaH));
      ta.style.setProperty('height', 'auto');
      const h = Math.max(minEditH, Math.min(maxH, ta.scrollHeight));
      ta.style.setProperty('height', h + 'px');
    }
    positionBox(td, ta, metaH);
    autoGrow();
    ta.focus({ preventScroll: true });
    ta.select();

    ta.addEventListener('input', () => {
      const cleaned = ta.value.replace(/[\r\n]+/g, ' ');
      if(cleaned !== ta.value){
        const pos = ta.selectionStart;
        ta.value = cleaned;
        try{ ta.setSelectionRange(pos, pos); }catch(_e){}
      }
      autoGrow();
      if(inputEl.value !== ta.value){
        inputEl.value = ta.value;
        inputEl.dispatchEvent(new Event('input', { bubbles: true }));
      }
    });
    ta.addEventListener('keydown', (e) => {
      if(e.key === 'Enter'){
        e.preventDefault();
        close(true);
        return;
      }
      if(e.key === 'Escape'){
        e.preventDefault();
        e.stopPropagation();
        close(true);
        return;
      }
      if(e.key === 'Tab'){
        e.preventDefault();
        const shift = e.shiftKey;
        const onTab = curOpts && curOpts.onTab;
        close(true);
        if(typeof onTab === 'function') onTab(shift);
      }
    });
  }

  return {
    openReadonly,
    openEditable,
    close,
    isOpen: () => !!(ov && ov.classList.contains('open')),
    anchor: () => anchorTd,
  };
})();

// 单元格三态：普通 → 单击（橙框 + 整格文字选中）→ 再击（输入框式光标，只读可自由选字）
function clearHdrSel(){
  if(window.QKVOverlay) window.QKVOverlay.close(true);
  // 单元格三态复位：请求头表格 / Urlencode 表单的 td 与 Cookies 的 .ro-field 共用同一套状态类
  document.querySelectorAll('td.rh-cell, .ro-field').forEach(el => {
    el.classList.remove('rh-sel', 'rh-edit');
    if(el.hasAttribute('contenteditable')) el.removeAttribute('contenteditable');
  });
}
function selectHdrCell(td){
  clearHdrSel();
  td.classList.add('rh-sel');
  try {
    const r = document.createRange(); r.selectNodeContents(td);
    const s = window.getSelection(); s.removeAllRanges(); s.addRange(r);
  } catch(e){}
}
// placeCaretAtPoint：把只读光标落在鼠标点击的位置（Chromium 的 caretRangeFromPoint）。
// 用于「已选中状态再点同格」——不再整格全选；输入仍被 beforeinput 挡住（只读）。
function placeCaretAtPoint(e){
  try{
    if(!document.caretRangeFromPoint) return;
    const r = document.caretRangeFromPoint(e.clientX, e.clientY);
    if(!r) return;
    const s = window.getSelection();
    s.removeAllRanges(); s.addRange(r); s.collapseToStart();
  }catch(err){ /* 落点失败保持原选区，不影响只读 */ }
}
function enterHdrEdit(td){
  td.classList.remove('rh-sel');
  td.classList.add('rh-edit');
  td.setAttribute('contenteditable', 'true');
  td.focus();
  try {
    const s = window.getSelection();
    if(!s.rangeCount || !td.contains(s.anchorNode)){
      const r = document.createRange(); r.selectNodeContents(td);
      s.removeAllRanges(); s.addRange(r); s.collapseToEnd();
    }
  } catch(e){}
}
// ：头表内嵌查找与详情其它查找同一套控件。
// side='req' | 'resp'。计数与↑↓都在当前头表的 .rh-hit 上做。
function hdrFindStep(side, delta){
  const root = document.getElementById(side === 'req' ? 'reqHdrBody' : 'respHdrBody');
  if(!root) return;
  const hits = root.querySelectorAll('.rh-hit');
  if(!hits.length) return;
  const k = side === 'req' ? 'reqHdrFindCur' : 'respHdrFindCur';
  state[k] = ((state[k] || 0) + delta + hits.length) % hits.length;
  hits.forEach((h, i) => h.classList.toggle('cur', i === state[k]));
  const bar = document.getElementById(side === 'req' ? 'reqHdrFindBar' : 'respHdrFindBar');
  const cnt = bar ? bar.querySelector('[data-hf="count"]') : null;
  if(cnt) cnt.textContent = (state[k] + 1) + '/' + hits.length;
  ensureHitVisible(hits[state[k]]);
}
function bindHdrFindBar(side, f){
  const bar = document.getElementById(side === 'req' ? 'reqHdrFindBar' : 'respHdrFindBar');
  if(!bar) return;
  bar.querySelectorAll('[data-hf]').forEach(el => {
    const act = el.getAttribute('data-hf');
    if(act === 'count') return;
    el.onclick = () => {
      const csKey = side === 'req' ? 'reqHdrFindCs' : 'respHdrFindCs';
      const reKey = side === 'req' ? 'reqHdrFindRe' : 'respHdrFindRe';
      const curKey = side === 'req' ? 'reqHdrFindCur' : 'respHdrFindCur';
      if(act === 'cs' || act === 're'){
        state[act === 'cs' ? csKey : reKey] = !state[act === 'cs' ? csKey : reKey];
        el.classList.toggle('on', !!state[act === 'cs' ? csKey : reKey]);
        state[curKey] = 0;
        side === 'req' ? refreshReqHdr() : refreshRespHdr();
        return;
      }
      if(act === 'prev'){ hdrFindStep(side, -1); return; }
      if(act === 'next'){ hdrFindStep(side, 1); return; }
      if(act === 'close'){
        if(side === 'req'){ state.reqHdrFindOpen = false; refreshReqHdr(); }
        else { state.respHdrFindOpen = false; refreshRespHdr(); }
      }
    };
  });
  const root = document.getElementById(side === 'req' ? 'reqHdrBody' : 'respHdrBody');
  const hits = root ? root.querySelectorAll('.rh-hit') : [];
  // ：第 1 项必须真的标为当前，且 state 与显示同步（
  // 否则打字后按 ↓ 会从开始就显示 2/N，第 1 项永远高亮不到）。
  const curKey = side === 'req' ? 'reqHdrFindCur' : 'respHdrFindCur';
  state[curKey] = 0;
  hits.forEach((h, i) => h.classList.toggle('cur', i === 0));
  const cnt = bar.querySelector('[data-hf="count"]');
  if(cnt) cnt.textContent = hits.length ? ('1/' + hits.length) : ((side === 'req' ? state.reqHdrFind : state.respHdrFind) ? QI18N.t('common.no_results') : '');
  if(hits.length) ensureHitVisible(hits[0]);
}
function bindReqHeader(f){
  const tools = document.querySelector('#reqHdrRoot .reqhdr-tools');
  if(tools) tools.querySelectorAll('[data-rh]').forEach(btn => { btn.onclick = () => reqHdrTool(btn.dataset.rh, f, true); });
  const inp = document.getElementById('reqHdrFindInput');
  if(inp){
    inp.oninput = () => {
      state.reqHdrFind = inp.value;
      // 只重渲染内容区（保留输入框自身与焦点），避免整块重建导致打字丢焦点
      const body = document.getElementById('reqHdrBody');
      if(body){
        const tmp = document.createElement('div');
        tmp.innerHTML = renderReqHeaders(f);
        const nb = tmp.querySelector('#reqHdrBody');
        if(nb) body.innerHTML = nb.innerHTML;
      }
      inp.focus();
      try { inp.setSelectionRange(inp.value.length, inp.value.length); } catch(e){}
      // ：内容区重画后必须重算计数并把当前项归零，
      // 否则输入完计数还是空白、↑↓ 从上一次序号起跳。
      state.reqHdrFindCur = 0;
      bindHdrFindBar('req', f);
    };
    // ：Esc 收起查找（全局 keydown 对 INPUT 直接 return，焦点在框里时没有其它出口）
    inp.onkeydown = (e) => {
      if(e.key === 'Escape'){ e.preventDefault(); state.reqHdrFindOpen = false; refreshReqHdr(); return; }
      if(e.key === 'Enter'){ e.preventDefault(); hdrFindStep('req', e.shiftKey ? -1 : 1); }
    };
  }
  bindHdrFindBar('req', f);
  bindKVCells(document.getElementById('reqHdrBody'));
}

// 单元格三态绑定（请求头表格 / Urlencode 表单共用）：
// 单击 → 选中整格文字（橙框，可直接 Ctrl+C）；再击 → 只读光标态（可自由移动/拖选，但改不了内容）。
// 只读靠拦 beforeinput/paste/drop/cut + keydown 只放行光标移动与复制（与请求头区同一套）。
// 点击是否落在**滚动条**上。
// 为什么需要：单元格改成可滚后，拖滚动条会先触发 click ⇒ 误触「全选 / 进入编辑态」。
// 判据：指针超出内容盒（clientWidth/Height 不含滚动条）但仍在边框盒内 ⇒ 就是滚动条区域。
// 值单元格内容包一层可滚块（见 CSS 注释：td 上 max-height 无效，必须内层 div）。
// fold=true 时先按一行显示（.kv-fold），点单元格展开（见 bindKVCells）。
function kvCell(html, fold){
  return '<div class="kv-scroll' + (fold ? ' kv-fold' : '') + '">' + html + '</div>';
}
function hitScrollbar(el, e){
  if(!el || !e) return false;
  // 真正的滚动容器可能是**内层** `.kv-scroll`（td 上 max-height 无效，见 CSS 注释）
  // ⇒ 从事件目标向上走到 el，逐个判「指针是否落在它的滚动条上」。
  let node = (e.target && e.target.nodeType === 1 && el.contains(e.target)) ? e.target : el;
  while(node){
    const canY = node.scrollHeight > node.clientHeight + 1;
    const canX = node.scrollWidth  > node.clientWidth  + 1;
    if(canY || canX){
      const r = node.getBoundingClientRect();
      const x = e.clientX - r.left, y = e.clientY - r.top;
      if(canY && x > node.clientWidth) return true;    // 右侧竖直滚动条
      if(canX && y > node.clientHeight) return true;   // 底部横向滚动条
    }
    if(node === el) break;
    node = node.parentElement;
  }
  return false;
}
// （需求2 修订）：展开的单元格在**点其它任何区域**时收起回一行。
// 只在 document 上挂一次（capture 阶段先于业务点击），点在本格内部不收起。
let _kvOpenOutsideBound = false;
// ：双击选词。Chromium 在**已有选区**上双击不会重新选词
// （实测：只在 click 里跳过 detail===2，结果仍是整格全选），
// 所以在双击第二下按下时先清掉上一次「整格全选」的选区，
// 词边界（中文 / 标点 / 邮箱地址）全部交给浏览器原生决定。
function clearTextSelection(){
  try { const s = window.getSelection(); if(s) s.removeAllRanges(); } catch(e){}
}

// 只读三态绑定（请求头表格 / Urlencode 表单 / Cookies 只读框共用）：
// 单击 → 整格全选（.rh-sel）；再击 → 只读光标态（.rh-edit）；三击 → 整格全选；
// 双击 → 词交给浏览器选（不塌光标、不重复全选），橙框保持。
// 只读靠拦 beforeinput/paste/drop/cut + keydown 只放行光标移动与复制。
function bindReadonlyTextCell(el, opts){
  const o = opts || {};
  if(el.closest('#reqBody, #respBody') && !el.hasAttribute('tabindex')) el.setAttribute('tabindex', '0');
  el.addEventListener('mousedown', (e) => {
    if(o.stopMousedown) e.stopPropagation();
    el._kvDownX = e.clientX; el._kvDownY = e.clientY;
    // 已选中状态进入只读编辑态，使浏览器原生处理单击落光标、拖选与双击选词。
    if(el.classList.contains('rh-sel') && !el.hasAttribute('contenteditable')){
      el.classList.remove('rh-sel');
      el.classList.add('rh-edit');
      el.setAttribute('contenteditable', 'true');
    }
  });
  el.addEventListener('click', (e) => {
    if(o.stopMousedown) e.stopPropagation();
    if(o.focusOnClick) el.focus();
    if(hitScrollbar(el, e)) return;
    if(el._kvDownX != null &&
       (Math.abs(e.clientX - el._kvDownX) > 3 || Math.abs(e.clientY - el._kvDownY) > 3)) return;
    if(e.detail >= 3){ selectHdrCell(el); return; }
    const folded = el.querySelector('.kv-scroll.kv-fold');
    if(folded){ folded.classList.remove('kv-fold'); folded.classList.add('kv-open'); }
    if(el.classList.contains('rh-sel') || el.classList.contains('rh-edit')) return;
    selectHdrCell(el);
  });
  // 只读：拦截一切会改内容的输入（保留光标移动/选区/复制）
  el.addEventListener('beforeinput', e => e.preventDefault());
  el.addEventListener('paste', e => e.preventDefault());
  el.addEventListener('drop', e => e.preventDefault());
  el.addEventListener('cut', e => e.preventDefault());
  el.addEventListener('keydown', (e) => {
    // Ctrl+A：.ro-field 原来是自己整格全选（表格交给全局的区域全选），保持原样。
    if(o.selectAllOnCtrlA && (e.ctrlKey || e.metaKey) && (e.key === 'a' || e.key === 'A')){
      e.preventDefault(); selectHdrCell(el); return;
    }
    if(e.key === 'Escape'){ e.preventDefault(); clearHdrSel(); el.blur(); return; }
    if(e.key === 'Enter'){ e.preventDefault(); return; }
    if((e.ctrlKey || e.metaKey) && !['c', 'a', 'insert'].includes(e.key.toLowerCase())) e.preventDefault();
  });
}

// （用户报）：点参数表空白处、表头、别的行，橙框都留着 ⇒ 点外一律清选中。
// 只在 document 上挂一次；点在单元格/只读框内不清（它们自己的 click 会重新选中）。
let _kvSelOutsideBound = false;
function bindKvSelOutside(){
  if(_kvSelOutsideBound) return;
  _kvSelOutsideBound = true;
  document.addEventListener('mousedown', (ev) => {
    const t = ev.target;
    if(t && t.closest && (t.closest('td.rh-cell') || t.closest('.ro-field'))) return;
    clearHdrSel();
  }, true);
}
function bindKVCells(root){
  if(!root) return;
  bindKvSelOutside();
  if(!_kvOpenOutsideBound){
    _kvOpenOutsideBound = true;
    document.addEventListener('mousedown', (ev) => {
      document.querySelectorAll('#reqFormBody .kv-scroll.kv-open').forEach(sc => {
        const td = sc.closest('td');
        if(td && td.contains(ev.target)) return;   // 点自己：保持展开（含拖选）
        sc.classList.remove('kv-open');
        sc.classList.add('kv-fold');
      });
    }, true);
  }
  root.querySelectorAll('td.rh-cell').forEach(td => bindReadonlyTextCell(td));
}

// multipart/form-data 图片字段识别：仅图片字段进入固定 Multiparts 视图。
function multipartBoundary(contentType){
  const m = String(contentType || '').match(/boundary=(?:"([^"]+)"|([^;\s]+))/i);
  return m ? (m[1] || m[2]) : '';
}
function parseMultipartParts(raw, boundary){
  if(!raw || !boundary) return [];
  const marker = '--' + boundary;
  return raw.split(marker).slice(1).map(part => {
    part = part.replace(/^\r?\n/, '');
    if(part === '--' || part.trim() === '--') return null;
    const cut = part.indexOf('\r\n\r\n');
    if(cut < 0) return null;
    const hs = part.slice(0, cut).split(/\r?\n/);
    // 段正文末尾的 CRLF 属于分隔符（RFC 2046），不属于字段数据，须剥掉。
    const body = part.slice(cut + 4).replace(/\r?\n$/, '');
    const headers = {};
    hs.forEach(line => { const i=line.indexOf(':'); if(i>0) headers[line.slice(0,i).toLowerCase().trim()] = line.slice(i+1).trim(); });
    const cd = headers['content-disposition'] || '';
    const name = (cd.match(/(?:^|;)\s*name="([^"]*)"/i)||[])[1] || '';
    const filename = (cd.match(/(?:^|;)\s*filename="([^"]*)"/i)||[])[1] || '';
    return {name, filename, contentType: headers['content-type'] || '', body, headers};
  }).filter(Boolean);
}
// ---------- 字节级解析（图片必须走这条通道）----------
// 为什么不能只解析 reqBody 文本：图片等二进制字段会被 JSON 序列化损坏
// （无效 UTF-8 字节变成 U+FFFD），前端再也还原不回来。
// 所以后端额外下发 reqBodyBase64（原始字节），这里按字节切分 boundary。
function bytesFromBase64(b64){
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for(let i=0;i<bin.length;i++) out[i] = bin.charCodeAt(i);
  return out;
}
function bytesToBase64(bytes){
  let bin = '';
  for(let i=0;i<bytes.length;i+=0x8000) bin += String.fromCharCode.apply(null, bytes.subarray(i, i+0x8000));
  return btoa(bin);
}
// latin1 与字节 1:1 映射：既能当字节串搜 boundary，又能安全读 ASCII 头
function bytesToLatin1(bytes){
  let s = '';
  for(let i=0;i<bytes.length;i+=0x8000) s += String.fromCharCode.apply(null, bytes.subarray(i, i+0x8000));
  return s;
}
function parseMultipartFromBytes(bytes, boundary){
  if(!bytes || !bytes.length || !boundary) return [];
  const text = bytesToLatin1(bytes);
  const marker = '--' + boundary;
  const parts = [];
  let pos = text.indexOf(marker);
  if(pos < 0) return [];
  pos += marker.length;
  while(pos < text.length){
    if(text.startsWith('--', pos)) break;      // 结束标记 --boundary--
    if(text.startsWith('\r\n', pos)) pos += 2; // 分隔符后的 CRLF
    const headEnd = text.indexOf('\r\n\r\n', pos);
    if(headEnd < 0) break;
    // 段正文结束于「CRLF + 分隔符」，那个 CRLF 不属于数据
    let next = text.indexOf('\r\n' + marker, headEnd + 4);
    if(next < 0) next = text.length;
    const headers = {};
    text.slice(pos, headEnd).split(/\r?\n/).forEach(line => {
      const i = line.indexOf(':');
      if(i > 0) headers[line.slice(0,i).toLowerCase().trim()] = line.slice(i+1).trim();
    });
    const cd = headers['content-disposition'] || '';
    const name = (cd.match(/(?:^|;)\s*name="([^"]*)"/i)||[])[1] || '';
    const filename = (cd.match(/(?:^|;)\s*filename="([^"]*)"/i)||[])[1] || '';
    const bodyStart = headEnd + 4;
    parts.push({
      name, filename,
      contentType: headers['content-type'] || '',
      bytes: bytes.subarray(bodyStart, next),
      size: next - bodyStart,
    });
    if(next >= text.length) break;   // 已到末尾
    pos = next + 2 + marker.length;  // 跳过 CRLF + 分隔符，指向下一段的起始
  }
  return parts;
}
// multipartParts 统一入口：优先原始字节通道，退化时用可读文本（老数据/未捕获 base64），按正文长度缓存避免重复解码。
function multipartParts(f){
  const ct = headerVal(f && f.reqHeaders, 'content-type');
  const boundary = multipartBoundary(ct);
  if(!boundary) return [];
  const cacheKey = ((f && f._reqBytes) ? f._reqBytes.length : 0) + ':' + ((f && f.reqBodyBase64) ? f.reqBodyBase64.length : 0) + ':' + ((f && f.reqBody) ? f.reqBody.length : 0) + ':' + boundary;
  if(f && f._mpPartsReqKey === cacheKey && Array.isArray(f._mpPartsReq)) return f._mpPartsReq;
  let res = null;
  if(f && f._reqBytes instanceof Uint8Array){
    try{
      const parts = parseMultipartFromBytes(f._reqBytes, boundary);
      if(parts.length) res = parts;
    }catch(e){ /* 落到退化分支 */ }
  }
  if(!res && f && f.reqBodyBase64){
    try{
      const parts = parseMultipartFromBytes(bytesFromBase64(f.reqBodyBase64), boundary);
      if(parts.length) res = parts;
    }catch(e){ /* 落到退化分支 */ }
  }
  if(!res){
    res = parseMultipartParts(f ? (f.reqBody || '') : '', boundary)
      .map(p => ({name:p.name, filename:p.filename, contentType:p.contentType, bytes:null, size:(p.body||'').length, text:p.body}));
  }
  if(f){ f._mpPartsReqKey = cacheKey; f._mpPartsReq = res; }
  return res;
}
function isImagePart(p){
  return /^image\//i.test(p.contentType) || /\.(png|jpe?g|gif|webp|bmp|svg)$/i.test(p.filename || '');
}
function partText(p){
  if(typeof p.text === 'string') return p.text;
  if(!p.bytes) return '';
  try{ return new TextDecoder('utf-8').decode(p.bytes); }catch(e){ return ''; }
}
function hasMultipartImage(f){
  const ct = headerVal(f.reqHeaders, 'content-type');
  if(!/multipart\/form-data/i.test(ct)) return false;
  return multipartParts(f).some(isImagePart);
}
// 缩略图/大图按需生成：不在渲染时解码，点击那一刻才做
function partImageDataURL(p){
  if(!p || !p.bytes || !p.bytes.length) return '';
  return `data:${p.contentType || 'image/png'};base64,${bytesToBase64(p.bytes)}`;
}
// 文件字段只显示「文件名 + 大小」，图片再附一行「点击预览」——
// 不渲染缩略图：多图/大图时列表更干净，也避免每行都解码图片。
function renderMultipartField(p, i){
  if(!p.filename) return roField(partText(p), 'v');
  const img = isImagePart(p);
  const title = img ? (p.bytes ? QI18N.t('df.click_preview_img') : QI18N.t('df.no_bytes_preview')) : (p.contentType || QI18N.t('df.file_word'));
  return `<div class="mp-file${img && p.bytes ? ' mp-img' : ''}" data-mp-idx="${i}" tabindex="0" role="button" title="${esc(title)}">
      <span class="mp-fname">${esc(p.filename)}</span>
      <span class="mp-fsize">${fmtSize(p.size)}</span>
    </div>`;
}
function renderMultipartBody(f){
  const parts = multipartParts(f);
  const rows = parts.map((p, i) =>
    `<tr><td class="cookie-k">${roField(p.name || '—','k')}</td><td class="cookie-v">${renderMultipartField(p, i)}</td></tr>`).join('');
  return `<div class="det-scroll"><table class="kv-table multipart-table"><tbody>${rows}</tbody></table></div>`;
}

// 请求体子视图：Multiparts / Urlencode / Text / Hex
// （可用集合由 currentReqViews 决定：含图片只有 Multiparts；表单 Urlencode+Text+Hex；其余 Text+Hex）
function renderReqBody(f){
  const plan = reqBodyPlan(f);
  const view = currentReqViewKey(f);
  // 去截断：请求体内存副本不完整（有落盘全文）时自动拉全文
  if(!isReqBodyLite(f) && reqPartial(f) && !f._largeReqRawLoaded && !f._largeLoading && !f._reqPartialTried && !reqBodyOver(f, LARGE_BODY_MAX)){ f._reqPartialTried = true; setTimeout(() => loadLargeRespText(f, 'body', 'req', { silent: true }), 0); }
  if(view === 'image') return renderReqImageView(f);
  // lite：请求体被 ?lite=1 剥离，非图片视图按需拉回正文。
  if(isReqBodyLite(f)){
    if(f._reqBodyLoadErr){
      return `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('df.load_req_body_fail', { msg: f._reqBodyLoadErr }))}</div></div>`;
    }
    ensureReqBodyRaw(f).then(()=>{ const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'req') : (state._detailCache === f ? f : null); if(cur) renderDetailBody(cur); })
      .catch(()=>{ const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'req') : (state._detailCache === f ? f : null); if(cur) renderDetailBody(cur); });
    return `<div class="det-scroll"><div class="img-loading" aria-busy="true">${esc(QI18N.t('df.loading_req_body'))}</div></div>`;
  }
  if(view === 'multiparts' || view === 'urlencode'){
    if(plan.spec) return kvRenderTable(plan.spec, f, 'req');
    return `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('df.no_form_fields'))}</div></div>`;
  }
  if(view === 'hex'){
    return `<div class="det-scroll"><div class="hex-view-inner">${renderHexView(reqBodyBytes(f))}</div></div>`;
  }
  // A18：请求体的「解码」视图（protobuf / msgpack / GraphQL）
  const wrapped = isSideWrapped('req');
  if(view === 'decoded') return renderDecodedBody(f._reqBytes || f.reqBodyRaw || f.reqBodyBase64, f.reqBody || '', headerVal(f.reqHeaders, 'content-type') || '', 'req', f);
  const _ctReqV = headerVal(f.reqHeaders, 'content-type') || '';
  const _bytesReqV = (f._reqBytes instanceof Uint8Array) ? f._reqBytes.subarray(0, 8192) : firstBytes(f.reqBodyRaw || f.reqBodyBase64, 8192);
  const _clsReqV = classifyBody(f.reqBody || '', _bytesReqV, _ctReqV, f.url);
  if(view === 'json'){
    const jb = f.reqBody || '';
    if(!jb.trim()) return `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('fa.no_req_body'))}</div></div>`;
    if(_clsReqV.kind === 'binary') return binPlaceholder(_clsReqV.reason);
    return `<div class="det-scroll${wrapped?' wrap':''}">${renderJSONView(jb, { bytes: _bytesReqV, ct: _ctReqV, url: f.url, id: f.id, part: 'reqjson', wrap: wrapped })}</div>`;
  }
  if(isBinaryReqBody(f)) return binPlaceholder(_clsReqV.reason || QI18N.t('df.bin_content'));
  const raw = f.reqBody || '';
  if(!raw && raw !== '0'){
    if(f.isWebSocket) return `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('df.ws_req_hint'))}</div></div>`;
    if(f.tunnel && !f.reqBodyBase64 && !f.reqBodyFile) return `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('df.tunnel_req_hint'))}</div></div>`;
    return `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('fa.no_req_body'))}</div></div>`;
  }
  return `<div class="det-scroll${wrapped?' wrap':''}"><div class="raw-view-inner">${renderRawViewInline(raw, _clsReqV.lang, { bytes: _bytesReqV, ct: _ctReqV, url: f.url, id: f.id, part: 'reqtext', wrap: wrapped })}</div></div>`;
}

// 只读字段：渲染为「像输入框」的可选中容器（点击聚焦并全选，便于查看/复制，但不可编辑）
// 复用为 Cookies / Urlencode 表单的键与值
function roField(text, kind){
  const cls = kind === 'k' ? 'ro-key' : 'ro-val';
  // A-3：.ro-field 是「换行 + 限高 + 纵向滚动」，横向永不溢出，
  // 挂 title 只会造成「内容全可见也弹提示」。值本身可选中复制，滚动即可看全。
  return `<div class="ro-field ${cls}" tabindex="0" role="textbox" aria-readonly="true">${esc(text)}</div>`;
}

// Cookies：两列只读键值表
function renderReqCookies(f){
  const cookies = parseCookies(f);
  if(!cookies.length) return `<div class="det-scroll"><div class="empty-hdr">${esc(QI18N.t('df.no_cookies'))}</div></div>`;
  const rows = cookies.map(([k,v]) =>
    `<tr><td class="cookie-k">${roField(k,'k')}</td><td class="cookie-v">${roField(v,'v')}</td></tr>`
  ).join('');
  return `<div class="det-scroll">
    <div class="table-title">Cookies</div>
    <table class="kv-table"><tbody>${rows}</tbody></table>
  </div>`;
}

// ---------- 请求区辅助函数 ----------
function headerVal(hs, name){
  if(!Array.isArray(hs)) return '';
  const n = name.toLowerCase();
  for(const h of hs){ if(String(h[0]).toLowerCase() === n) return h[1]; }
  return '';
}
function parseCookies(f){
  const c = headerVal(f.reqHeaders, 'cookie');
  if(!c) return [];
  return c.split(';').map(s => s.trim()).filter(Boolean).map(s => {
    const i = s.indexOf('=');
    return i < 0 ? [s, ''] : [s.slice(0, i), s.slice(i + 1)];
  });
}
function parseForm(s){ return parseFormCharset(s, ''); }
function pathOf(url){
  try{ return new URL(url).pathname + new URL(url).search; }catch(e){ return url || '/'; }
}
function fmtTimeMs(ms){
  if(!ms) return '—';
  const d = new Date(ms);
  const p = n => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth()+1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}.${String(d.getMilliseconds()).padStart(3,'0')}`;
}
// XML 体：判断是否按 XML 处理（content-type 含 xml，或正文首个非空字符是 `<标签`）。
function isXmlBody(ct, body){
  if(/xml/i.test(String(ct || ''))) return true;
  return /^\s*<\?xml|^\s*<[a-zA-Z_][\w:.-]*[\s>]/.test(String(body || '').slice(0, 200));
}

// JSON 体：判断是否按 JSON 着色（content-type 含 json，或正文首个非空字符是 `{` / `[`）。
// 与 isXmlBody 同口径；「原始 / Text / Raw」这类 raw 视图用它决定是否走 syntaxLine
// 。
function isJsonText(ct, body){
  if(/json/i.test(String(ct || ''))) return true;
  return /^[[{]/.test(bodySniffHead(String(body || '')));
}

// XML 体：把挤在一行的标签重排成缩进层级（对已格式化的文本是**幂等**的）。
function xmlPretty(src){
  const s = String(src || '').replace(/\r\n?/g, '\n');
  if(!s.trim()) return '';
  const toks = s.replace(/>\s*</g, '>\n<').split('\n');
  let depth = 0; const out = [];
  for(const rawTok of toks){
    const line = rawTok.trim();
    if(!line) continue;
    const isClose = /^<\//.test(line);
    const isDecl = /^<[?!]/.test(line);
    const selfClose = /\/>$/.test(line) || isDecl;
    const hasInline = /^<[^>]+>[\s\S]*<\/[^>]+>$/.test(line);   // <a>x</a> 同一行
    if(isClose) depth = Math.max(0, depth - 1);
    out.push('  '.repeat(depth) + line);
    if(!isClose && !selfClose && !hasInline && /^<[^/]/.test(line)) depth++;
  }
  return out.join('\n');
}

// XML 体：按 **XML 词法**逐行着色，与 hljs xml / CM6 / XML Tree 保持一致：
// 注释 → .kc（--hl-comment）、声明 → .hljs-meta（--hl-meta）、尖括号 → .hljs-tag（--hl-tag）、
// 标签名 → .kg（--hl-name）、属性名 → .ka（--hl-attr）、等号 → .jp（--hl-punctuation）、属性值 → .js（--hl-string）。
function syntaxLineXml(line){
  let out = '', i = 0; const n = line.length;
  while(i < n){
    if(line.startsWith('<!--', i)){
      const j = line.indexOf('-->', i + 4);
      const end = j < 0 ? n : j + 3;
      out += `<span class="kc">${esc(line.slice(i, end))}</span>`;
      i = end; continue;
    }
    if(line[i] === '<'){
      const j = line.indexOf('>', i);
      const end = j < 0 ? n : j + 1;
      const seg = line.slice(i, end);
      if(/^<[?!]/.test(seg)){
        out += `<span class="hljs-meta">${esc(seg)}</span>`;
        i = end; continue;
      }
      const m = /^(<\/?)([A-Za-z_][\w:.-]*)([\s\S]*?)(\/?>)?$/.exec(seg);
      if(m){
        const open = m[1], tagName = m[2], rest = m[3] || '', close = m[4] || '';
        const attrHtml = rest.replace(/([A-Za-z_][\w:.-]*)(\s*)(=)(\s*)("[^"]*"|'[^']*')/g,
          (_all, k, s1, eq, s2, v) => `<span class="ka">${esc(k)}</span>${esc(s1)}<span class="jp">${eq}</span>${esc(s2)}<span class="js">${esc(v)}</span>`
        );
        out += `<span class="hljs-tag">${esc(open)}</span><span class="kg">${esc(tagName)}</span>${attrHtml}${close ? `<span class="hljs-tag">${esc(close)}</span>` : ''}`;
      } else {
        out += `<span class="hljs-tag">${esc(seg)}</span>`;
      }
      i = end; continue;
    }
    const j = line.indexOf('<', i);
    const end = j < 0 ? n : j;
    if(end > i) out += esc(line.slice(i, end));   // 标签之间的文本：不上色
    i = end;
  }
  return out;
}

// 行内 Raw 渲染（不含外层滚动容器，供请求体 Raw 视图复用）
// isXml = true 时先格式化再按 XML 词法着色。
// isJson = true 时按 JSON 词法逐行着色。
function renderRawViewInline(text, lang, opts){
  const o = opts || {};
  const cls = classifyBody(text, o.bytes || null, o.ct || '', o.url || '');
  if(cls.kind === 'binary') return binPlaceholder(cls.reason);
  const wantWrap = o.wrap !== undefined ? !!o.wrap : !!state.wrapDet;
  const rawStr = String(text == null ? '' : text);
  if(rawStr.length > VIEW_MAX){
    if(!wantWrap) return renderVirtualBodyView(rawStr, 'raw', lang, o);
    const srcBig = (lang === 'xml' || lang === 'html') ? xmlPretty(rawStr) : rawStr;
    if(srcBig.length > QHL_RAW_COLOR_MAX || qhlRawLineCount(srcBig) > QHL_RAW_MAX_LINES){
      return renderPlainTextHTML(srcBig, lang || 'plain');
    }
    const linesBig = qhlLines(srcBig, lang);
    let rowsBig = '';
    for(let idx = 0; idx < linesBig.length; idx++){
      const inner = linesBig[idx];
      rowsBig += `<div class="rawrow"><span class="rawln">${idx + 1}</span><span class="rawtext">${inner || ' '}</span></div>`;
    }
    return `<div class="raw-view">${rowsBig}</div>`;
  }
  const src = (lang === 'xml' || lang === 'html') ? xmlPretty(text) : String(text || '');
  const _rz = renderLines(src, lang, o.id ? codeCacheKey(o.id, o.part, src) : '');
  const lines = _rz.lines;
  let rows = '';
  for(let idx = 0; idx < lines.length; idx++){
    const inner = lines[idx];
    rows += `<div class="rawrow"><span class="rawln">${idx + 1}</span><span class="rawtext">${inner || ' '}</span></div>`;
  }
  return `<div class="raw-view">${rows}</div>`;
}

// 响应「原始」：带行号的响应报文，按代码配色。
// 状态行：协议青(rh-proto) / 状态码橙(rh-code) / 原因文本正文色
// 头：名绿(rh-hname) 值(rh-hval) —— 复用请求侧已有的配色类，零新增 CSS
// 分隔空行：hl-sep
// body：是 JSON（content-type 或首字符判定）→ 逐行 syntaxLine 着色（jk/js/jn…），
// 否则退回纯文本。syntaxLine 内部已做 esc，可直接拼 HTML。
function renderRespRawText(f, opts){
  const wantWrap = (opts && opts.wrap !== undefined) ? !!opts.wrap : isSideWrapped('resp');
  const proto = f.protocol || 'HTTP/1.1';
  const reason = statusReasonText(f.statusCode, f.statusText);
  const headHtml = [];
  const headRawLines = [];
  headHtml.push(`<span class="rh-proto">${esc(proto)}</span> <span class="rh-code">${esc(String(f.statusCode ?? ''))}</span> ` +
    `<span class="rh-hval">${esc(reason)}</span>`);
  headRawLines.push(`${proto} ${f.statusCode ?? ''} ${reason}`.trimEnd());
  (f.respHeaders || []).forEach(([k, v]) => {
    const vHtml = (typeof isDisplayUrl === 'function' && isDisplayUrl(String(v || '')) && typeof renderHighlightUrlHtml === 'function')
      ? renderHighlightUrlHtml(v) : esc(v);
    headHtml.push(`<span class="rh-hname">${esc(k)}</span><span class="rh-hval">: ${vHtml}</span>`);
    headRawLines.push(`${k}: ${v}`);
  });
  headHtml.push(' ');
  headRawLines.push('');

  const bodyFull = f.respBody || '';
  const _ctResp = f.respContentType || headerVal(f.respHeaders, 'content-type') || '';
  const _bytesResp = (f._respBytes instanceof Uint8Array) ? f._respBytes.subarray(0, 8192) : firstBytes(f.respBodyBase64, 8192);
  const _clsResp = classifyBody(bodyFull, _bytesResp, _ctResp, f.url);
  if(_clsResp.kind === 'binary'){
    const rows = headHtml.map((inner, i) => `<div class="rawrow"><span class="rawln">${i + 1}</span><span class="rawtext${i === headHtml.length - 1 ? ' hl-sep' : ''}">${inner}</span></div>`);
    rows.push(`<div class="rawrow"><span class="rawln">${headHtml.length + 1}</span><span class="rawtext rh-binary">&lt;binary body&gt; ${esc(_clsResp.reason)}</span></div>`);
    return `<div class="det-scroll${wantWrap ? ' wrap' : ''}"><div class="raw-view">${rows.join('')}</div></div>`;
  }
  if(!f._largeRawLoaded && respBodyOver(f, LARGE_RAW_MAX)){
    const rows = headHtml.map((inner, i) => `<div class="rawrow"><span class="rawln">${i + 1}</span><span class="rawtext${i === headHtml.length - 1 ? ' hl-sep' : ''}">${inner}</span></div>`);
    rows.push(`<div class="rawrow"><span class="rawln"></span><span class="rawtext rh-oversize" id="respRawLarge" data-tip="${esc(QI18N.t('df.dblclick_big_text'))}">&lt;...&gt;</span></div>`);
    return `<div class="det-scroll${wantWrap ? ' wrap' : ''}"><div class="raw-view">${rows.join('')}</div></div>`;
  }
  const lineCnt = qhlRawLineCount(bodyFull);
  // 非折行大原始响应走行虚拟化（保留彩色状态行与头部），彻底消除切大响应时全量 flex 行与超长单行的数百毫秒 paint 卡顿。
  if(!wantWrap && lineCnt <= QHL_RAW_MAX_LINES && (bodyFull.length > VIEW_MAX || lineCnt > RAW_VIRT_MIN_LINES)){
    const fullText = headRawLines.join('\n') + '\n' + bodyFull;
    return `<div class="det-scroll">${renderVirtualBodyView(fullText, 'raw', _clsResp.lang, { headHtml })}</div>`;
  }
  if(lineCnt > QHL_RAW_MAX_LINES || bodyFull.length > QHL_RAW_COLOR_MAX){
    const _rawRes = buildRawText(f, false);
    return `<div class="det-scroll${wantWrap ? ' wrap' : ''}">${renderPlainTextHTML(_rawRes, 'http',
      bodyFull ? _rawRes.length - bodyFull.length : 0, _clsResp.lang)}</div>`;
  }
  const rows = headHtml.map((inner, i) => `<div class="rawrow"><span class="rawln">${i + 1}</span><span class="rawtext${i === headHtml.length - 1 ? ' hl-sep' : ''}">${inner}</span></div>`);
  const n = headHtml.length + 1;
  const _langResp = _clsResp.lang;
  const srcFull = (_langResp === 'xml' || _langResp === 'html') ? xmlPretty(bodyFull) : bodyFull;
  const rawBodyLines = srcFull.split('\n');
  const cKey = codeCacheKey(f.id, 'rawresp', srcFull);
  const cHit = cKey ? codeCacheGet(cKey) : null;
  // 折行态中大原始响应未命中缓存时交 Worker 异步高亮并分片挂载，首帧仅铺前 300 行避免绘制阻塞。
  if(!cHit && (srcFull.length > QHL_SYNC_MAX || rawBodyLines.length > RAW_VIRT_MIN_LINES) && qhlCanUseWorker()){
    const jid = qhlRegisterAsyncJob({ kind: 'raw', text: srcFull, rawLines: rawBodyLines, lang: _langResp || 'plain', capped: false, cacheKey: cKey, lineOffset: n - 1 });
    const firstEnd = Math.min(rawBodyLines.length, QHL_MOUNT_FIRST);
    const previewRows = buildRawRowsHTML(rawBodyLines, null, 0, firstEnd, 'plain', n - 1);
    return `<div class="det-scroll${wantWrap ? ' wrap' : ''}"><div class="raw-view">${rows.join('')}<div class="qhl-async-wrap" data-qhl-job="${jid}">${previewRows}</div></div></div>`;
  }
  const _cappedBig = srcFull.length > QHL_RAW_COLOR_MAX;
  const _lines = cHit
    ? cHit.lines
    : ((srcFull.length > VIEW_MAX)
        ? (_cappedBig ? rawBodyLines.map(esc) : qhlLines(srcFull, _langResp))
        : renderLines(srcFull, _langResp, cKey).lines);
  for(let i = 0; i < rawBodyLines.length; i++){
    const inner = qhlLineHtmlWithCap(rawBodyLines[i], _lines[i], _langResp);
    rows.push(`<div class="rawrow"><span class="rawln">${n + i}</span><span class="rawtext">${inner || ' '}</span></div>`);
  }
  return `<div class="det-scroll${wantWrap ? ' wrap' : ''}"><div class="raw-view">${rows.join('')}</div></div>`;
}


