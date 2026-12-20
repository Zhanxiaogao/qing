// ---------- 断点正文：按 kind 分派----------
// 旧实现一律用 <textarea> 装正文：二进制被后端转义成 \xNN（体积 4×），
// 600ms 轮询还整份重发 + 每次重绘全文高亮 ⇒ 一开断点窗口就卡；
// 图片更是完全看不见，追论替换。现在按后端给的 kind 分派，字节按需拉取。

const _bpImgUrls = [];   // 本轮渲染出的 blob URL，重绘前统一 revoke（否则图片内存不释放）

function bpSideOf(p){ return p && p.phase === 'response' ? 'resp' : 'req'; }
function bpKindOf(p){ return p.phase === 'response' ? (p.respBodyKind || 'none') : (p.reqBodyKind || 'none'); }
function bpPartsOf(p){ return (p.phase === 'response' ? p.respParts : p.reqParts) || []; }
function bpBodySizeOf(p){ return Number(p.phase === 'response' ? p.respBodySize : p.reqBodySize) || 0; }
function bpBodyCTOf(p){ return p.phase === 'response' ? (p.respContentType || '') : (p.reqContentType || ''); }
function bpHasRepl(p){ return !!(p.phase === 'response' ? p.respHasReplacement : p.reqHasReplacement); }
function bpBodyURL(id, side, part){ return CORE + '/api/breakpoints/body?id=' + encodeURIComponent(id) + '&side=' + side + '&part=' + part; }

// FileReader 读成 data URL 再切掉前缀：比 btoa(Array.from(u8)) 稳（后者大文件会爆栈）。
function bpReadFileB64(file){
  return new Promise((resolve, reject) => {
    const fr = new FileReader();
    fr.onload = () => {
      const s = String(fr.result || '');
      const i = s.indexOf(',');
      resolve(i >= 0 ? s.slice(i + 1) : '');
    };
    fr.onerror = () => reject(fr.error || new Error(QI18N.t('be.read_file_fail')));
    fr.readAsDataURL(file);
  });
}

function bpFmtSize(n){
  n = Number(n) || 0;
  if(n >= 1048576) return (n / 1048576).toFixed(1) + ' MB';
  if(n >= 1024) return (n / 1024).toFixed(1) + ' KB';
  return n + ' B';
}

function bpKindLabel(kind){
  const m = {multipart:QI18N.t('be.kind_multipart'), image:QI18N.t('fl.mime_image'), binary:QI18N.t('fl.mime_binary'), json:'JSON', form:QI18N.t('be.kind_form'), text:QI18N.t('fl.mime_text'), none:QI18N.t('be.kind_none')};
  return m[kind] || kind || QI18N.t('ma.scope_body');
}

function bpRevokeImages(){
  while(_bpImgUrls.length){
    try{ URL.revokeObjectURL(_bpImgUrls.pop()); }catch(e){}
  }
}

// 图片不是同步就能显示的：按需拉字节 → blob URL → 挂到 <img> 上。
async function bpFillImages(root){
  if(!root) return;
  const els = Array.from(root.querySelectorAll('[data-bpimg]'));
  for(const el of els){
    const key = el.getAttribute('data-bpimg') || '';
    const seg = key.split('|');
    if(seg.length < 3) continue;
    try{
      const r = await fetch(bpBodyURL(seg[0], seg[1], seg[2]));
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const blob = await r.blob();
      const url = URL.createObjectURL(blob);
      _bpImgUrls.push(url);
      el.src = url;
      el.classList.add('ok');
    }catch(e){
      el.classList.add('fail');
      const box = el.closest('.bpimgwrap');
      if(box) box.setAttribute('data-err', QI18N.t('be.img_load_fail', { msg: e && e.message ? e.message : e }));
    }
  }
}

function bpPartRowHTML(p, pt){
  const side = bpSideOf(p);
  const key = p.id + '|' + side + '|' + pt.index;
  const name = pt.name ? pt.name : QI18N.t('be.part_n', { n: pt.index + 1 });
  const meta = [pt.contentType || '', bpFmtSize(pt.size)].filter(Boolean).join(' · ');
  const file = pt.filename ? `<span class="bpfn">${bpEsc(pt.filename)}</span>` : '';
  const badge = pt.replaced ? `<span class="bprepl">${esc(QI18N.t('be.replaced'))}${pt.replacedName ? ': ' + bpEsc(pt.replacedName) : ''}</span>` : '';
  const acts = `<span class="bppacts">`
    + `<button class="bpbtn mini" data-bpact="replace" data-part="${pt.index}">${pt.isImage ? QI18N.t('be.change_img') : QI18N.t('be.change_file')}</button>`
    + `<button class="bpbtn mini" data-bpact="download" data-part="${pt.index}">${esc(QI18N.t('be.download'))}</button>`
    + (pt.replaced ? `<button class="bpbtn mini" data-bpact="revert" data-part="${pt.index}">${esc(QI18N.t('fa.restore'))}</button>` : '')
    + `</span>`;
  const hd = `<div class="bppart-hd"><span class="bpn">${bpEsc(name)}</span>${file}<span class="bpm">${bpEsc(meta)}</span>${badge}${acts}</div>`;
  if(pt.isImage){
    return `<div class="bppart img">${hd}<div class="bpimgwrap small"><img class="bpimg-el" data-bpimg="${bpEsc(key)}" alt=""></div></div>`;
  }
  return `<div class="bppart">${hd}</div>`;
}

function bpBodyPaneHTML(p, d){
  const side = bpSideOf(p);
  const kind = bpKindOf(p);
  const size = bpBodySizeOf(p);
  const ct = bpBodyCTOf(p);
  const hasRepl = bpHasRepl(p);
  const head = `<div class="bpbodyhead">`
    + `<span class="bpkind">${bpEsc(bpKindLabel(kind))}</span>`
    + `<span class="bpsize">${bpFmtSize(size)}${ct ? ' · ' + bpEsc(ct) : ''}</span>`
    + (hasRepl ? `<span class="bprepl">${esc(QI18N.t('be.replaced_pending_hint'))}</span>` : '')
    + (hasRepl ? `<button class="bpbtn mini" data-bpact="revert-all">${esc(QI18N.t('be.revert_all'))}</button>` : '')
    + `</div>`;

  if(kind === 'multipart'){
    return head + `<div class="bpparts">` + bpPartsOf(p).map(pt => bpPartRowHTML(p, pt)).join('') + `</div>`
      + `<div class="bpexec-hint">${esc(QI18N.t('be.multipart_hint'))}</div>`;
  }
  if(kind === 'image'){
    return head + `<div class="bpimgbox">`
      + `<div class="bpimgwrap"><img class="bpimg-el" data-bpimg="${bpEsc(p.id + '|' + side + '|-1')}" alt=""></div>`
      + `<div class="bpimgacts"><button class="bpbtn mini" data-bpact="replace" data-part="-1">${esc(QI18N.t('be.change_img'))}</button>`
      + `<button class="bpbtn mini" data-bpact="download" data-part="-1">${esc(QI18N.t('be.download_orig'))}</button>`
      + (hasRepl ? `<button class="bpbtn mini" data-bpact="revert" data-part="-1">${esc(QI18N.t('be.revert_orig'))}</button>` : '')
      + `</div></div>`;
  }
  if(kind === 'binary'){
    return head + `<div class="bpexec-hint">${esc(QI18N.t('be.bin_hint'))}</div>`
      + `<div class="bpimgacts"><button class="bpbtn mini" data-bpact="replace" data-part="-1">${esc(QI18N.t('be.change_file'))}</button>`
      + `<button class="bpbtn mini" data-bpact="download" data-part="-1">${esc(QI18N.t('be.download'))}</button>`
      + (hasRepl ? `<button class="bpbtn mini" data-bpact="revert" data-part="-1">${esc(QI18N.t('fa.restore'))}</button>` : '')
      + `</div>`;
  }

  // 文本类：保留原来的类型下拉 + textarea
  const types = p.phase === 'request'
    ? [['none', QI18N.t('be.none_short')],['text','Text'],['json','JSON'],['form','Form data']]
    : [['text','Text'],['json','JSON'],['html','HTML'],['xml','XML'],['none', QI18N.t('be.none_short')]];
  const cur = d.phase === 'response' ? (d.respBodyType || 'text') : (d.reqBodyType || 'text');
  const sel = `<div class="edx-head u-mb8"><select data-qsel class="bpsel" id="bpBodyType">`
    + types.map(t => `<option value="${t[0]}"${cur === t[0] ? ' selected' : ''}>${t[1]}</option>`).join('')
    + `</select><span class="edx-acts" id="bpBodyActs"></span></div>`;
  if(!d.bodyLoaded){
    return head + sel + `<div class="bpbodyload"><button class="bpbtn" data-bpact="load">${esc(QI18N.t('be.load_body_btn', { size: bpFmtSize(size) }))}</button>`
      + `<span class="bpexec-hint">${esc(QI18N.t('be.big_body_hint'))}</span></div>`;
  }
  if(p.phase === 'request' && cur === 'form'){
    return head + sel + bpFormHTML(d.reqBody, 'reqform');
  }
  const txt = d.phase === 'response' ? (d.respBody || '') : (d.reqBody || '');
  return head + sel + `<textarea class="bpedit" id="bpBodyEdit" spellcheck="false">${bpEsc(txt)}</textarea>`;
}

// 「原文」页签：文本类可编辑；二进制/表单给只读转义文本（前 64KB），避免又回到「20MB 文本塞 DOM」。
function bpRawPaneHTML(p, d){
  const kind = bpKindOf(p);
  const size = bpBodySizeOf(p);
  if(kind === 'multipart' || kind === 'binary' || kind === 'image'){
    const note = `<div class="bpexec-hint">${esc(QI18N.t('be.raw_ro_hint'))}</div>`;
    if(!d.rawLoaded){
      return note + `<div class="bpbodyload"><button class="bpbtn" data-bpact="load-raw">${esc(QI18N.t('be.load_raw_btn', { size: bpFmtSize(size) }))}</button></div>`;
    }
    const raw = d.rawText || '';
    let rawHtml = bpEsc(raw);
    if(raw && raw.length <= 64 * 1024 && typeof qhl === 'function'){
      const lang = (typeof pickLang === 'function')
        ? (pickLang(bpBodyCTOf(p), raw, p.url || '') || 'auto')
        : 'auto';
      rawHtml = qhl(raw, lang);
    }
    return note + `<pre class="bpedit bpraw" id="bpRawView">${rawHtml}</pre>`;
  }
  if(!d.bodyLoaded){
    return `<div class="bpbodyload"><button class="bpbtn" data-bpact="load">${esc(QI18N.t('be.load_body_btn', { size: bpFmtSize(size) }))}</button></div>`;
  }
  const txt = d.phase === 'response' ? (d.respBody || '') : (d.reqBody || '');
  return `<textarea class="bpedit" id="bpBodyEdit" spellcheck="false">${bpEsc(txt)}</textarea>`;
}

function bpDraftBodyOf(d){ return d.phase === 'response' ? (d.respBody || '') : (d.reqBody || ''); }
function bpSetDraftBody(d, v){
  if(d.phase === 'response') d.respBody = v; else d.reqBody = v;
  d.bodyLoaded = true;
  d.bodyDirty = String(v) !== String(d.bodyOrig == null ? '' : d.bodyOrig);
}

async function bpLoadBodyText(p){
  const side = bpSideOf(p);
  try{
    const r = await fetch(bpBodyURL(p.id, side, -1));
    if(r.status === 409){ toast(QI18N.t('be.auto_forwarded')); await bpPollPending(); return; }
    if(!r.ok){ toast(QI18N.t('be.load_body_http', { status: r.status })); return; }
    const txt = await r.text();
    const d = state.bpExec.drafts[p.id];
    if(!d) return;
    d.bodyOrig = txt;
    bpSetDraftBody(d, txt);
    d.bodyDirty = false;
    state.bpExec.fp = '';
    bpExecRender();
  }catch(e){ toast(QI18N.t('be.load_body_msg', { msg: e && e.message ? e.message : e })); }
}

async function bpLoadRawText(p){
  const side = bpSideOf(p);
  try{
    const r = await fetch(bpBodyURL(p.id, side, -1) + '&as=text');
    if(!r.ok){ toast(QI18N.t('be.load_raw_http', { status: r.status })); return; }
    const d = state.bpExec.drafts[p.id];
    if(!d) return;
    d.rawText = await r.text();
    d.rawLoaded = true;
    state.bpExec.fp = '';
    bpExecRender();
  }catch(e){ toast(QI18N.t('be.load_raw_msg', { msg: e && e.message ? e.message : e })); }
}

function bpPickReplace(p, part){
  const inp = document.createElement('input');
  inp.type = 'file';
  if(part === -1 && bpKindOf(p) === 'image') inp.accept = 'image/*';
  inp.style.display = 'none';
  document.body.appendChild(inp);
  inp.onchange = async () => {
    const f = inp.files && inp.files[0];
    if(!f){ inp.remove(); return; }
    const side = bpSideOf(p);
    try{
      const b64 = await bpReadFileB64(f);
      // 写接口受 csrfGuard 约束：必须 application/json（见 uisrv.go），故 base64 传输
      const r = await fetch(bpBodyURL(p.id, side, part), {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({data: b64, filename: f.name, contentType: f.type || ''}),
      });
      if(r.status === 409){ toast(QI18N.t('be.auto_forwarded')); await bpPollPending(); return; }
      if(!r.ok){ toast(QI18N.t('be.replace_http', { status: r.status })); return; }
      const j = await r.json().catch(() => null);
      if(j && j.part) bpPatchPart(p, j.part);
      const d = state.bpExec.drafts[p.id];
      if(d) d.bodyDirty = true;
      state.bpExec.fp = '';
      bpExecRender();
      toast(QI18N.t('be.replaced_apply_hint'));
    }catch(e){ toast(QI18N.t('be.replace_msg', { msg: e && e.message ? e.message : e })); }
    finally{ inp.remove(); }
  };
  inp.click();
}

// 把服务端返回的段摘要合并回 pending（不重拉整份 pending，避免白等一个轮询周期）
function bpPatchPart(p, meta){
  const arrKey = p.phase === 'response' ? 'respParts' : 'reqParts';
  const flagKey = p.phase === 'response' ? 'respHasReplacement' : 'reqHasReplacement';
  let arr = p[arrKey] || [];
  if(meta.index >= 0){
    const i = arr.findIndex(x => x.index === meta.index);
    if(i >= 0) arr[i] = Object.assign({}, arr[i], meta);
    else arr = arr.concat([meta]);
    p[arrKey] = arr;
  }
  p[flagKey] = true;
}

async function bpRevertBody(p, part){
  const side = bpSideOf(p);
  try{
    const list = part === -2 ? bpPartsOf(p).filter(x => x.replaced).map(x => x.index) : [part];
    if(part === -2 && !list.length) list.push(-1);
    for(const one of list){
      const r = await fetch(bpBodyURL(p.id, side, one), {method:'DELETE', headers:{'Content-Type':'application/json'}});
      if(r.status === 409){ toast(QI18N.t('be.auto_forwarded')); await bpPollPending(); return; }
      if(!r.ok && r.status !== 400){ toast(QI18N.t('be.revert_http', { status: r.status })); return; }
    }
    const arrKey = p.phase === 'response' ? 'respParts' : 'reqParts';
    const flagKey = p.phase === 'response' ? 'respHasReplacement' : 'reqHasReplacement';
    if(Array.isArray(p[arrKey])){
      p[arrKey] = p[arrKey].map(x => {
        if(part === -2 || x.index === part) return Object.assign({}, x, {replaced:false, replacedSize:0, replacedName:'', size:(x.origSize||x.size)});
        return x;
      });
    }
    p[flagKey] = (p[arrKey] || []).some(x => x.replaced);
    const d = state.bpExec.drafts[p.id];
    if(d) d.bodyDirty = !!p[flagKey];
    state.bpExec.fp = '';
    bpExecRender();
    toast(QI18N.t('be.reverted'));
  }catch(e){ toast(QI18N.t('be.revert_msg', { msg: e && e.message ? e.message : e })); }
}

async function bpDownloadBody(p, part){
  const side = bpSideOf(p);
  try{
    const r = await fetch(bpBodyURL(p.id, side, part));
    if(!r.ok){ toast(QI18N.t('be.dl_http', { status: r.status })); return; }
    const blob = await r.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    let name = 'body.bin';
    if(part >= 0){
      const pt = bpPartsOf(p).find(x => x.index === part);
      if(pt && pt.filename) name = pt.filename;
    }
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => { try{ URL.revokeObjectURL(url); }catch(e){} }, 4000);
  }catch(e){ toast(QI18N.t('be.dl_msg', { msg: e && e.message ? e.message : e })); }
}
// ---------- 执行器事件 ----------

function bindBpExec(){
  const tabs = document.getElementById('bpExecTabs');
  const panes = document.getElementById('bpExecPanes');
  const body = document.getElementById('bpExecBody');
  if(!tabs || !panes || !body) return;

  // 切 tab
  tabs.onclick = (e) => {
    // ：先处理「还原」—— 必须排在取 .bptab 之前，
    // 否则点「还原」也会被当成切 tab 而丢掉
    const rst = e.target.closest('.bpreset');
    if(rst){
      const tt = rst.closest('.bptab');
      const _id = tt ? (tt.getAttribute('data-id') || '') : '';
      const src = (state.bpExec.list || []).find(x => x.id === _id);
      if(src){
        closeBpJsonDlg();
        state.bpExec.drafts[_id] = bpDraftFrom(src);
        delete (state.bpExec.done || {})[_id];
        state.bpExec.fp = '';          // 强制重绘（草稿已回原值）
        bpExecRender();
        toast(QI18N.t('be.restored_orig'));
      }
      return;
    }
    const t = e.target.closest('.bptab');
    if(!t) return;
    closeBpJsonDlg();
    if(window.QKVOverlay) window.QKVOverlay.close(true);
    bpSyncBodyToDraft();        // 切走之前先把当前 body 编辑写进草稿
    state.bpExec.curId = t.getAttribute('data-id') || '';
    state.bpExec.pane = 'hdr';
    bpExecRender();
  };

  // 切分页签
  panes.onclick = (e) => {
    const p = e.target.closest('.bppane');
    if(!p) return;
    closeBpJsonDlg();
    if(window.QKVOverlay) window.QKVOverlay.close(true);
    bpSyncBodyToDraft();       // 切走之前先把当前编辑内容落进草稿
    state.bpExec.pane = p.getAttribute('data-p') || 'hdr';
    bpExecRender();
  };

  // 断点参数/头单元格点击与 Tab 切换：统一走共享覆盖展开浮层（支持换行编辑与全选）。
  function openBpKvCell(td){
    if(!td || !window.QKVOverlay) return;
    if(td.classList.contains('d')) return;
    const inp = td.querySelector('input[data-kv-k], input[data-kv-v]');
    if(!inp) return;
    const tbl = td.closest('table.kvt');
    const kind = tbl ? tbl.getAttribute('data-kv') : '';
    const isVal = inp.hasAttribute('data-kv-v');
    const tr = td.closest('tr');
    const isJson = kind === 'reqform' && isVal && typeof bpTryParseJSON === 'function' && !!bpTryParseJSON(inp.value);
    window.QKVOverlay.openEditable(td, inp, {
      isJson: isJson,
      onOpenJson: isJson && tr ? (() => openBpJsonDlg(tr)) : null,
      onTab(shift){
        if(!tbl) return;
        const inputs = Array.from(tbl.querySelectorAll('input[data-kv-k], input[data-kv-v]'));
        const idx = inputs.indexOf(inp);
        const nextInp = inputs[idx + (shift ? -1 : 1)];
        const nextTd = nextInp ? nextInp.closest('td') : null;
        if(nextTd){
          nextTd.scrollIntoView({ block: 'nearest' });
          openBpKvCell(nextTd);
        }
      }
    });
  }
  body.addEventListener('mousedown', (e) => {
    if(e.target.closest('.del') || e.target.closest('td.d') || e.target.closest('.kvt-json-btn')) return;
    const td = e.target.closest('table.kvt td');
    if(!td) return;
    const inp = td.querySelector('input[data-kv-k], input[data-kv-v]');
    if(!inp) return;
    e.preventDefault();
    openBpKvCell(td);
  });

  // 头/表单的输入（委托）+ 增行
  body.addEventListener('input', (e) => {
    const inp = e.target;
    if(!inp) return;
    const tbl = inp.closest('table.kvt');
    if(!tbl) return;
    const kind = tbl.getAttribute('data-kv');
    const tr = inp.closest('tr');
    if(kind === 'reqform' && tr) bpSyncRowJsonBtn(tr);
    const rows = Array.from(tbl.querySelectorAll('tr'));
    // 见 SPEC/ref §10
    const last = rows[rows.length - 1];
    if(tr === last && (inp.value || '').trim() !== ''){
      const idx = rows.length;
      const tb = tbl.querySelector('tbody');
      const tmp = document.createElement('tbody');
      tmp.innerHTML = bpKvRowHTML(['',''], idx, kind);
      tb.appendChild(tmp.firstChild);
    }
    bpCollectKv(tbl, kind);
    bpScheduleDraftSync();
  });

  body.addEventListener('click', (e) => {
    const jbtn = e.target.closest('.kvt-json-btn');
    if(jbtn){
      e.preventDefault();
      e.stopPropagation();
      const tr = jbtn.closest('tr');
      if(tr) openBpJsonDlg(tr);
      return;
    }
    const del = e.target.closest('.del');
    if(del){
      if(window.QKVOverlay) window.QKVOverlay.close(false);
    }
    if(!del) return;
    const tbl = del.closest('table.kvt');
    const tr = del.closest('tr');
    if(!tbl || !tr) return;
    const kind = tbl.getAttribute('data-kv');
    const rows = Array.from(tbl.querySelectorAll('tr'));
    if(rows.length <= 1){ // 只留一行时不清数据，只清输入框
      tr.querySelectorAll('input').forEach(i => { i.value = ''; });
    }else{
      tr.remove();
    }
    bpCollectKv(tbl, kind);
  });

  body.addEventListener('change', (e) => {
    const t = e.target;
    if(!t) return;
    if(t.id === 'bpBodyType'){
      state.bpExec.fp = '';
      bpSyncBodyToDraft();
      const d = bpCurDraft();
      if(d){
        if(t.value === 'form'){ d.reqBodyType = 'form'; d.reqBody = bpBuildForm(bpParseForm(d.reqBody)); }
        else { d.reqBodyType = t.value; }
      }
      bpExecRender();
      return;
    }
    if(t.id === 'bpStatSel'){
      state.bpExec.fp = '';
      const d = bpCurDraft();
      if(d){
        if(t.value === 'custom'){ d.statusCode = parseInt((document.getElementById('bpStatCustom') || {}).value, 10) || 200; }
        else { d.statusCode = parseInt(t.value, 10) || 200; }
      }
      bpExecRender();
      return;
    }
    if(t.id === 'bpStatCustom'){
      const d = bpCurDraft();
      const n = parseInt(t.value, 10);
      if(d && n >= 100 && n <= 599) d.statusCode = n;
      return;
    }
  });

  body.addEventListener('input', (e) => {
    if(e.target && e.target.id === 'bpBodyEdit'){
      const d = bpCurDraft();
      if(d){
        bpSetDraftBody(d, e.target.value);
        // 大正文不做草稿上行：一次就是几 MB，而它只影响「超时后还能不能看到草稿」
        if((e.target.value || '').length <= 65536) bpScheduleDraftSync();
      }
    }
  });

  // 正文区里的图片/文件动作（换图 / 还原 / 加载正文 / 下载）
  body.addEventListener('click', (e) => {
    const btn = e.target.closest('[data-bpact]');
    if(!btn) return;
    const p = bpCurPending();
    if(!p) return;
    const act = btn.getAttribute('data-bpact');
    const part = parseInt(btn.getAttribute('data-part') || '-1', 10);
    if(act === 'load'){ bpLoadBodyText(p); return; }
    if(act === 'load-raw'){ bpLoadRawText(p); return; }
    if(act === 'replace'){ bpPickReplace(p, part); return; }
    if(act === 'revert'){ bpRevertBody(p, part); return; }
    if(act === 'revert-all'){ bpRevertBody(p, -2); return; }
    if(act === 'download'){ bpDownloadBody(p, part); return; }
  });

  const run = document.getElementById('bpExecRun');
  if(run) run.onclick = () => bpResolve('resume');
  const ab = document.getElementById('bpExecAbort');
  if(ab) ab.onclick = () => bpResolve('abort');
  const cont = document.getElementById('bpExecContinue');
  if(cont) cont.onclick = () => bpContinue();
  const ext = document.getElementById('bpExecExtend');
  if(ext) ext.onclick = () => bpExtend();
  // ：这三个按钮必须在这里绑 —— 本函数在 DOM 就绪后调用；
  // 写在脚本解析期会取不到 #bpexecPage 里的元素（旧实现一直没绑上）。
  const ra = document.getElementById('bpExecRunAll');
  if(ra) ra.onclick = () => bpResolveAll('resume');
  const aa = document.getElementById('bpExecAbortAll');
  if(aa) aa.onclick = () => bpResolveAll('abort');
  const ca = document.getElementById('bpExecContinueAll');
  if(ca) ca.onclick = () => bpContinueAll();
  document.addEventListener('keydown', (e) => {
    if(!document.body.classList.contains('bpexecwin')) return;
    if(!(e.altKey && e.shiftKey && !e.ctrlKey && !e.metaKey)) return;
    if(e.key === 'Enter'){ e.preventDefault(); bpResolveAll('resume'); return; }
    if(e.key === 'Escape'){ e.preventDefault(); bpResolveAll('abort'); return; }
  });
}

// 把输入框里的 key-value 收集回草稿
function bpCollectKv(tbl, kind){
  const d = bpCurDraft();
  if(!d) return;
  const pairs = Array.from(tbl.querySelectorAll('tr')).map(tr => {
    const k = tr.querySelector('[data-kv-k]');
    const v = tr.querySelector('[data-kv-v]');
    return [k ? k.value : '', v ? v.value : ''];
  }).filter(kv => String(kv[0]).trim() !== '');
  if(kind === 'query'){
    const { base } = bpParseQuery(d.url || '');
    d.url = bpBuildQuery(base, pairs);
  }else if(kind === 'reqhdr'){
    d.reqHeaders = pairs;
  }else if(kind === 'resphdr'){
    d.respHeaders = pairs;
  }else if(kind === 'reqform'){
    d.reqBody = bpBuildForm(pairs);
    // dirty 提交上线后必须在这里标记：表单视图不走 textarea 的 input 事件
    d.bodyLoaded = true;
    d.bodyDirty = String(d.reqBody) !== String(d.bodyOrig == null ? '' : d.bodyOrig);
  }
}

// 切页签/提交前，把文本域里的内容同步进草稿
function bpSyncBodyToDraft(){
  const ta = document.getElementById('bpBodyEdit');
  if(!ta) return;
  const d = bpCurDraft();
  if(!d) return;
  // ：正文按草稿自己的 phase 归位（旧实现靠 bpCurPending，切窗时空指针会抛错）
  if(state.bpExec.pane === 'body' || state.bpExec.pane === 'raw') bpSetDraftBody(d, ta.value);
}

// ---------- 执行 / 中止 ----------

async function bpResolve(action, opts){
  closeBpJsonDlg();
  if(window.QKVOverlay) window.QKVOverlay.close(true);
  const applyEdits = !(opts && opts.applyEdits === false);
  const p = bpCurPending();
  const d = bpCurDraft();
  if(!p || !d){ toast(QI18N.t('be.no_pending')); return; }
  bpSyncBodyToDraft();

  const payload = bpResolvePayload(action, p, d, applyEdits);

  bpSetActionsEnabled(false, null);
  try{
    const r = await fetch(CORE + '/api/breakpoints/resolve?id=' + encodeURIComponent(p.id), {
      method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(payload),
    });
    if(r.status === 409){
      toast(QI18N.t('be.auto_forwarded_60'));
    }else if(!r.ok){
      toast(QI18N.t('be.exec_http', { status: r.status }));
    }else{
      toast(action === 'abort' ? QI18N.t('be.aborted') : (applyEdits ? QI18N.t('dw.forwarded_msg') : QI18N.t('be.forwarded_orig')));
    }
  }catch(e){
    toast(QI18N.t('be.exec_msg', { msg: e && e.message ? e.message : e }));
  }
  { const cur = bpCurPending(); bpSetActionsEnabled(!!cur, cur); }

  // 立刻刷新一次，不等下一个轮询周期（用户点了「执行」就该马上看到它消失）
  await bpPollPending();
}

// ---------- 全部执行 / 全部中止 ----------
// 全部执行 = 按**各自草稿**提交（用户明确：修改要原样发出去）；全部中止 = 丢弃草稿并中止。
// ：只提交**用户真的改过**的字段。
// 旧实现无条件全量回传正文 —— 而断点里的「正文」是转义文本，回传后图片直接变成
// `\x89PNG...` 字面量发给上游（这就是「有时正常、有时破图」的根因）。
// 「继续」用 noEdits 标记：连替换过的字节也不应用（语义就是原样放行）。
function bpResolvePayload(action, p, d, applyEdits){
  const payload = { action: action };
  if(action !== 'resume') return payload;
  if(applyEdits === false){ payload.noEdits = true; return payload; }
  const n = (v) => String(v == null ? '' : v);
  const hx = (arr) => (arr || []).map(kv => n(kv[0]) + '=' + n(kv[1])).join('\u0001');
  if(p.phase === 'request'){
    if(n(d.method) !== n(p.method)) payload.method = d.method || '';
    if(n(d.url) !== n(p.url)) payload.url = d.url || '';
    if(hx(d.reqHeaders) !== hx(p.reqHeaders)) payload.reqHeaders = d.reqHeaders || [];
    if(d.bodyDirty && d.bodyLoaded) payload.reqBody = d.reqBody == null ? '' : String(d.reqBody);
  }else{
    if(n(d.statusCode) !== n(p.statusCode)) payload.statusCode = d.statusCode || 200;
    if(n(d.statusText) !== n(p.statusText)) payload.statusText = d.statusText || '';
    if(hx(d.respHeaders) !== hx(p.respHeaders)) payload.respHeaders = d.respHeaders || [];
    if(d.bodyDirty && d.bodyLoaded) payload.respBody = d.respBody == null ? '' : String(d.respBody);
  }
  return payload;
}

async function bpResolveAll(action, opts){
  closeBpJsonDlg();
  if(window.QKVOverlay) window.QKVOverlay.close(true);
  const applyEdits = !(opts && opts.applyEdits === false);
  // 拆窗：只处置**本窗 phase** 的待办，不会误伤另一个窗口的。
  const list = bpListForPhase().slice();
  if(!list.length){ toast(QI18N.t('be.no_pending')); return; }
  bpSyncBodyToDraft();
  bpSetActionsEnabled(false, null);
  let okc = 0, failc = 0;
  for(const p of list){
    const d = state.bpExec.drafts[p.id];
    if(!d) continue;
    try{
      const r = await fetch(CORE + '/api/breakpoints/resolve?id=' + encodeURIComponent(p.id), {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify(bpResolvePayload(action, p, d, applyEdits)),
      });
      if(r.status === 409) continue;      // 已超时自动放行：不算失败
      if(!r.ok){ failc++; continue; }
      okc++;
      state.bpExec.done[p.id] = { action: action, at: Date.now(), dirty: bpDraftDirty(p, d) };
    }catch(e){ failc++; }
  }
  { const cur = bpCurPending(); bpSetActionsEnabled(!!cur, cur); }
  toast(action === 'abort'
    ? QI18N.t('be.aborted_n', { ok: okc, fail: failc ? QI18N.t('be.fail_count_part', { n: failc }) : '' })
    : (applyEdits ? QI18N.t('be.executed_n', { ok: okc, fail: failc ? QI18N.t('be.fail_count_part', { n: failc }) : '' }) : QI18N.t('be.forwarded_n', { ok: okc, fail: failc ? QI18N.t('be.fail_count_part', { n: failc }) : '' })));
  state.bpExec.fp = '';                  // 强制重绘（列表已清空）
  await bpPollPending();
}

// 草稿防抖写回内核：让「改过的内容」在超时后仍能在调试列表里查看/复制
function bpSyncDraftToKernel(){
  const p = bpCurPending();
  const d = bpCurDraft();
  if(!p || !d || !bpDraftDirty(p, d)) return;
  const payload = bpResolvePayload('resume', p, d);
  payload.draftOnly = true;   // 内核只写调试视图字段，不改客户端已放行的响应
  try{
    fetch(CORE + '/api/breakpoints/draft-sync?id=' + encodeURIComponent(p.id), {
      method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(payload),
    }).catch(()=>{});
  }catch(e){}
}
function bpScheduleDraftSync(){
  if(state.bpExec.syncTimer) clearTimeout(state.bpExec.syncTimer);
  state.bpExec.syncTimer = setTimeout(bpSyncDraftToKernel, 400);
}

// ---------- 倒计时 ----------

function bpTickTimer(){
  const el = document.getElementById('bpExecTimer');
  if(!el) return;
  const p = bpCurPending();
  if(!p){ el.textContent = ''; el.classList.remove('warn'); el.style.display = 'none'; return; }
  el.style.display = '';
  const left = Math.max(0, Math.round(((p.deadlineMs || 0) - Date.now()) / 1000));
  el.textContent = QI18N.t('be.countdown', { n: left });
  el.classList.toggle('warn', left <= 10);
}

// ：动作按钮统一启停（7 个按钮共用一个入口，避免漏掉新增项）。
// p 为当前待办；延长已达 5 分钟上限时单独置灰。
function bpSetActionsEnabled(on, p){
  ['bpExecRun','bpExecAbort','bpExecContinue','bpExecRunAll','bpExecAbortAll','bpExecContinueAll','bpExecExtend']
    .forEach(id => { const b = document.getElementById(id); if(b) b.disabled = !on; });
  const ex = document.getElementById('bpExecExtend');
  if(ex && on && p){
    const cap = Number(p.createdMs || 0) + Number(p.timeoutSec || 60) * 1000 + 5 * 60 * 1000;
    ex.disabled = Number(p.deadlineMs || 0) >= cap;
  }
}

// 「继续」表示直接放行原始报文，不应用草稿修改。
function bpContinue(){ return bpResolve('resume', { applyEdits: false }); }
function bpContinueAll(){ return bpResolveAll('resume', { applyEdits: false }); }

// 「延长」= 让内核真的把这条的定时器往后推 60s（上限 5 分钟）。
async function bpExtend(){
  const p = bpCurPending();
  if(!p){ toast(QI18N.t('be.no_pending')); return; }
  try{
    const r = await fetch(CORE + '/api/breakpoints/extend?id=' + encodeURIComponent(p.id), {
      method:'POST', headers:{'Content-Type':'application/json'}, body:'{}',
    });
    if(r.status === 409){ toast(QI18N.t('be.auto_forwarded')); await bpPollPending(); return; }
    if(!r.ok){ toast(QI18N.t('be.extend_http', { status: r.status })); return; }
    const j = await r.json().catch(() => ({}));
    const it = (state.bpExec.list || []).find(x => x.id === p.id);
    if(it && j && j.deadlineMs) it.deadlineMs = Number(j.deadlineMs);
    bpTickTimer();
    bpSetActionsEnabled(true, it || p);
    toast((j && j.capped) ? QI18N.t('be.extend_capped') : QI18N.t('be.extended_60'));
  }catch(e){
    toast(QI18N.t('be.extend_msg', { msg: e && e.message ? e.message : e }));
  }
}

// ---------- 执行器窗口启动入口 ----------

// ---------- Ctrl+A 全局兜底（所有窗口通用） ----------
// 用户报：「ctrl+a 全选时只选择输入框内的内容，不要选中页面所有文字」。
//
// 为什么主窗口的 bindListKeyboard 不够：那个处理器只挂在**主窗口**的
// Ctrl+A 分支上，且只在「列表区 / 详情区」两种位置有定义行为；
// /bpexec、/rewrite、/intercept、/gateway、/qr、/settings、/detail、/ai
// 这些独立窗口**根本没有** Ctrl+A 处理 —— 事件直接落到浏览器默认行为
// ⇒ 选中整个文档（用户看到的就是「页面所有文字都变蓝了」）。
//
// 规则（与主窗口那条保持一致，不打架）：
// ① 焦点在 input/textarea/select/contenteditable ⇒ **不碰**，交回浏览器做原生框内全选
// ② 其余位置 ⇒ **吞掉**（preventDefault），绝不选中整页
// 注：主窗口 bindListKeyboard 里的「详情预览区只选该区」在 capture 阶段先跑完，
// 随后这里只在 defaultPrevented 为 false 时才补吞，两者不冲突。
function bindCtrlAGuard(){
  if(window.__ctrlAGuardBound) return;
  window.__ctrlAGuardBound = true;
  document.addEventListener('keydown', (e) => {
    if(!(e.ctrlKey || e.metaKey)) return;
    if(e.altKey) return;
    const k = String(e.key || '').toLowerCase();
    if(k !== 'a') return;
    // ① 输入类控件：原生框内全选，不能拦
    const el = document.activeElement;
    if(isTypingEl(el)) return;
    // ② 只读字段（.ro-field）是可复制字段，按已选内容处理，同样交回浏览器
    if(el && el.classList && el.classList.contains('ro-field')) return;
    // ③ 其它位置：一律吞掉，浏览器不会再「选中整个页面」
    if(!e.defaultPrevented) e.preventDefault();
  }, false);
}

// 请求窗 /bpexec 与响应窗 /bpresp 共用本函数，只靠 state.bpExec.phase 区分。
// ⚠ 必须在 initBpexecWindow 之前设定：首绘就按 phase 取待办，晚了第一帧会空。
if(BPEXEC_WIN){ state.bpExec.phase = 'request'; }

async function initBpexecWindow(){
  document.body.classList.add('bpexecwin');
  // 拆窗：两个窗口加不同的 body class / 标题（CSS 与窗口标题都靠它区分）
  const isResp = state.bpExec.phase === 'response';
  document.body.classList.add(isResp ? 'bpreswin' : 'bpexreqwin');
  document.title = isResp ? QI18N.t('be.win_title_resp') : QI18N.t('be.win_title_req');

  applyThemeFromLocalOrSSR();
  try{ await syncThemeFromKernel(); }catch(e){}

  bindBpExec();
  await bpPollPending();
  bpExecRender();
  hideBootMask();

  // 断点必须在「被拦下的那一刻」尽快被看到，所以窗口内用较快的轮询（600ms）
  // 隐藏态（含预热挂起）跳过轮询；恢复可见时立即拉取并重绘。
  state.bpExec.pollTimer = setInterval(async () => {
    if(document.hidden || window.__qingWinHidden) return;
    await bpPollPending();
    bpTickTimer();
  }, 600);
  const onBpVisible = () => {
    bpPollPending().then(()=>bpExecRender()).catch(()=>{});
  };
  const onBpHidden = () => {
    // 预热窗隐藏挂起前释放滞留的大正文 DOM 与已处置缓存，压低常驻内存。
    try{
      state.bpExec.fp = '';
      state.bpExec.done = {};
      const list = bpListForPhase();
      if(!list.length){
        state.bpExec.drafts = {};
        const body = document.getElementById('bpExecBody');
        if(body) body.innerHTML = '';
      }
    }catch(e){}
  };
  document.addEventListener('visibilitychange', ()=>{
    if(document.visibilityState === 'visible') onBpVisible();
    else onBpHidden();
  });
  window.addEventListener('qing:win-vis', (e)=>{
    if(e && e.detail && e.detail.visible === false) onBpHidden();
    else onBpVisible();
  });
  // 通知桌面壳：预热页初始化已收尾，若当前仍处于后台隐藏态可安全执行 SetVisible(false)+TrySuspend。
  try{ if(typeof window.bpPrewarmReady === 'function') window.bpPrewarmReady(); }catch(e){}
}

// ---------- 断点表单 JSON 格式化与上色弹窗 ----------
let _bpJsonTargetTr = null;
let _bpJsonBaseline = '';

function bpSyncRowJsonBtn(tr){
  if(!tr) return;
  const inp = tr.querySelector('input[data-kv-v]');
  const btn = tr.querySelector('.kvt-json-btn');
  if(!inp || !btn) return;
  btn.hidden = !(typeof bpTryParseJSON === 'function' && bpTryParseJSON(inp.value));
}

function bpJsonVal(){
  const ta = document.getElementById('bpJsonTa');
  if(!ta) return '';
  if(window.EDX && typeof EDX.getValue === 'function') return String(EDX.getValue(ta) || '');
  return String(ta.value || '');
}

function bpSetJsonVal(v){
  const ta = document.getElementById('bpJsonTa');
  if(!ta) return;
  if(window.EDX && typeof EDX.setValue === 'function'){
    EDX.setValue(ta, v);
  } else {
    ta.value = v;
    ta.dispatchEvent(new Event('input', { bubbles: true }));
  }
}

function bpValidateJsonStatus(){
  const stEl = document.getElementById('bpJsonStatus');
  if(!stEl) return null;
  const raw = bpJsonVal().trim();
  if(!raw){
    stEl.textContent = QI18N.t('be.content_empty');
    stEl.className = 'bp-json-status err';
    return null;
  }
  try{
    const parsed = JSON.parse(raw);
    const kind = Array.isArray(parsed) ? QI18N.t('be.kind_arr', { n: parsed.length }) : (parsed && typeof parsed === 'object' ? QI18N.t('be.kind_obj', { n: Object.keys(parsed).length }) : typeof parsed);
    stEl.textContent = QI18N.t('be.json_valid', { kind: kind });
    stEl.className = 'bp-json-status ok';
    return parsed;
  }catch(e){
    stEl.textContent = QI18N.t('be.syntax_err', { msg: e && e.message ? e.message : String(e) });
    stEl.className = 'bp-json-status err';
    return null;
  }
}

function ensureBpJsonDlg(){
  if(document.getElementById('bpJsonDlg')) return;
  const ov = document.createElement('div');
  ov.id = 'bpJsonOv';
  ov.className = 'overlay';
  ov.onclick = () => requestCloseBpJsonDlg();

  const dlg = document.createElement('div');
  dlg.id = 'bpJsonDlg';
  dlg.className = 'rpd bp-json-dlg';
  dlg.setAttribute('role', 'dialog');
  dlg.setAttribute('aria-modal', 'true');
  dlg.innerHTML = ''
    + '<div class="rpd-head bp-json-head">'
    +   '<span class="bp-json-title" id="bpJsonTitle">' + esc(QI18N.t('be.json_editor_title')) + '</span>'
    +   '<span class="bp-json-key" id="bpJsonKeyTag"></span>'
    +   '<span class="spacer"></span>'
    +   '<button type="button" class="btn sm" id="bpJsonFmtBtn">' + esc(QI18N.t('re.act_format')) + '</button>'
    +   '<button type="button" class="btn sm" id="bpJsonMinBtn">' + esc(QI18N.t('re.act_minify')) + '</button>'
    +   '<button type="button" class="btn sm" id="bpJsonCopyBtn">' + esc(QI18N.t('common.copy')) + '</button>'
    +   '<span class="edx-acts" id="bpJsonActs"></span>'
    + '</div>'
    + '<div class="rpd-body bp-json-body">'
    +   '<textarea class="bpedit bp-json-ta" id="bpJsonTa" spellcheck="false"></textarea>'
    +   '<div class="bp-json-status" id="bpJsonStatus"></div>'
    + '</div>'
    + '<div class="rpd-foot">'
    +   '<span class="bp-json-hint">' + esc(QI18N.t('be.json_apply_hint')) + '</span>'
    +   '<span class="spacer"></span>'
    +   '<button type="button" class="bpbtn" id="bpJsonCancel">' + esc(QI18N.t('common.cancel')) + '</button>'
    +   '<button type="button" class="bpbtn pri" id="bpJsonApply">' + esc(QI18N.t('common.apply')) + '</button>'
    + '</div>';

  document.body.appendChild(ov);
  document.body.appendChild(dlg);

  const ta = document.getElementById('bpJsonTa');
  if(ta){
    ta.addEventListener('input', bpValidateJsonStatus);
  }
  document.getElementById('bpJsonFmtBtn').onclick = () => {
    const parsed = bpValidateJsonStatus();
    if(parsed === null){ toast(QI18N.t('be.json_err_no_fmt')); return; }
    bpSetJsonVal(JSON.stringify(parsed, null, 2));
    bpValidateJsonStatus();
  };
  document.getElementById('bpJsonMinBtn').onclick = () => {
    const parsed = bpValidateJsonStatus();
    if(parsed === null){ toast(QI18N.t('be.json_err_no_min')); return; }
    bpSetJsonVal(JSON.stringify(parsed));
    bpValidateJsonStatus();
  };
  document.getElementById('bpJsonCopyBtn').onclick = () => {
    if(typeof qCopyText === 'function') qCopyText(bpJsonVal(), QI18N.t('be.copied_json_ok'));
  };
  document.getElementById('bpJsonCancel').onclick = () => requestCloseBpJsonDlg();
  document.getElementById('bpJsonApply').onclick = () => applyBpJsonDlg(true);

  const isDlgOpen = () => {
    const el = document.getElementById('bpJsonDlg');
    return !!(el && el.classList.contains('show'));
  };
  if(window.LAYER && typeof LAYER.regEsc === 'function'){
    LAYER.regEsc({
      id: 'bpJsonDlg',
      priority: 92,
      isOpen: isDlgOpen,
      onEscape: () => requestCloseBpJsonDlg(),
    });
  }
  if(window.QSAVE && typeof QSAVE.register === 'function'){
    QSAVE.register('bpJsonDlg', isDlgOpen, () => applyBpJsonDlg(false));
  }
}

function openBpJsonDlg(tr){
  if(!tr) return;
  const kInp = tr.querySelector('input[data-kv-k]');
  const vInp = tr.querySelector('input[data-kv-v]');
  if(!vInp) return;
  const raw = String(vInp.value || '');
  const parsed = typeof bpTryParseJSON === 'function' ? bpTryParseJSON(raw) : null;
  if(!parsed){
    toast(QI18N.t('be.not_json_obj_arr'));
    return;
  }
  ensureBpJsonDlg();
  _bpJsonTargetTr = tr;
  const keyTag = document.getElementById('bpJsonKeyTag');
  if(keyTag) keyTag.textContent = (kInp && kInp.value) ? kInp.value : QI18N.t('df.unnamed_field');

  const ov = document.getElementById('bpJsonOv');
  const dlg = document.getElementById('bpJsonDlg');
  if(ov) ov.classList.add('show');
  if(dlg) dlg.classList.add('show');

  const pretty = JSON.stringify(parsed, null, 2);
  _bpJsonBaseline = pretty;

  requestAnimationFrame(() => {
    const ta = document.getElementById('bpJsonTa');
    if(!ta) return;
    if(window.EDX && typeof EDX.attach === 'function'){
      EDX.attach(ta, { acts: '#bpJsonActs', gutter: true, wrap: true, type: () => 'json' });
    }
    if(ta.dataset.cm !== '1' && typeof codeHLFor === 'function'){
      codeHLFor(ta, () => 'json');
    }
    bpSetJsonVal(pretty);
    bpValidateJsonStatus();
    if(window.EDX && typeof EDX.focus === 'function') EDX.focus(ta);
    else ta.focus();
  });
}

function applyBpJsonDlg(closeAfter){
  const parsed = bpValidateJsonStatus();
  if(parsed === null){
    toast(QI18N.t('be.json_fix_first'));
    return false;
  }
  if(_bpJsonTargetTr && _bpJsonTargetTr.isConnected){
    const vInp = _bpJsonTargetTr.querySelector('input[data-kv-v]');
    if(vInp){
      const compact = JSON.stringify(parsed);
      if(vInp.value !== compact){
        vInp.value = compact;
        vInp.dispatchEvent(new Event('input', { bubbles: true }));
      }
      bpSyncRowJsonBtn(_bpJsonTargetTr);
    }
  }
  _bpJsonBaseline = bpJsonVal();
  toast(QI18N.t('be.updated_json_field'));
  if(closeAfter) closeBpJsonDlg();
  return true;
}

function closeBpJsonDlg(){
  const ov = document.getElementById('bpJsonOv');
  const dlg = document.getElementById('bpJsonDlg');
  if(ov) ov.classList.remove('show');
  if(dlg) dlg.classList.remove('show');
  _bpJsonTargetTr = null;
  _bpJsonBaseline = '';
}

async function requestCloseBpJsonDlg(){
  const dlg = document.getElementById('bpJsonDlg');
  if(!dlg || !dlg.classList.contains('show')) return;
  if(bpJsonVal() !== _bpJsonBaseline){
    const ok = await openConfirm({ text: QI18N.t('be.json_discard_confirm'), okText: QI18N.t('common.discard_and_close') });
    if(!ok) return;
  }
  closeBpJsonDlg();
}

// 打开响应执行器窗口（主界面「暂停」角标点击时调用）。
// 晚修复：原先它被误嵌套在 openBpExecWin 体内 ⇒ 全局不可见、全文件 0 调用（坑 #278 同类）。
function openBpRespWin(){
  let ok = false;
  try{ if(typeof window.openBreakpointRespWindow === 'function') ok = !!window.openBreakpointRespWindow(); }catch(e){}
  if(!ok) toast(QI18N.t('be.no_resp_exec'));
  return ok;
}

// 打开执行器窗口（主界面「暂停」标记点击时调用）
function openBpExecWin(){
  let ok = false;
  try{ if(typeof window.openBreakpointExecWindow === 'function') ok = !!window.openBreakpointExecWindow(); }catch(e){}
  if(!ok) toast(QI18N.t('be.no_exec_win'));
  return ok;
}
