// ---------- 重写规则编辑器----------
let editingRuleId = null;   // null=新增；非空=编辑既有规则

// 重写动作类型清单（按展示顺序排列）：
// 第一排 Replace Request / Replace Response / Redirect URL，第二排 Modify Request / Modify Response。
// ready=false 的会在选择器里置灰并标「即将支持」（modify* 的编辑器属 R3-b2；引擎已就绪）。
const RE_TYPES = [
  { id:'replaceRequest',  ico:qSvg('ic_action_replace_request'), get name(){ return QI18N.t('re.type_replace_req_n'); }, get desc(){ return QI18N.t('re.type_replace_req_d'); }, ready:true },
  { id:'replaceResponse', ico:qSvg('ic_action_replace_response'), get name(){ return QI18N.t('re.type_replace_resp_n'); }, get desc(){ return QI18N.t('re.type_replace_resp_d'); }, ready:true },
  { id:'redirect',        ico:qSvg('ic_action_redirect'), get name(){ return QI18N.t('rw.type_redirect'); }, get desc(){ return QI18N.t('re.type_redirect_d'); }, ready:true },
  { id:'modifyRequest', ico:qSvg('ic_action_modify_request'), get name(){ return QI18N.t('re.type_mod_req_n'); }, get desc(){ return QI18N.t('re.type_mod_req_d'); }, ready:true },
  { id:'modifyResponse', ico:qSvg('ic_action_modify_response'), get name(){ return QI18N.t('re.type_mod_resp_n'); }, get desc(){ return QI18N.t('re.type_mod_resp_d'); }, ready:true },
];
function reTypeOf(id){
  // 兜底取「替换响应」（数组第 2 项）—— 类型值异常时至少给一个已实现的编辑器。
  return RE_TYPES.find(t => t.id === id) || RE_TYPES[1];
}

let reType = 'replaceResponse';   // 当前编辑器的规则类型
// 三部分草稿：*On = 该部分是否**启用**。
// 新建时全部为 false —— 页签里显示「此项重写未启用 + 启用」，点「启用」才出现编辑区
// 见 SPEC/ref §10
// （响应头整体替换语义下 = 清空全部响应头），所以启用状态必须与内容分开存。
// 替换请求 / 响应头表单缓存（需在 blankReDraft() 首次调用前声明，避免 TDZ ReferenceError）
let _reHdrRows = null;
let _reHdrRowsSrc = null;
// 修改项列表按部位记忆筛选关键字（切换规则时随 blankReDraft 重置）
let _reModFilter = { query: '', header: '', body: '' };

let reDraft = blankReDraft();
// 唯一定义处是 blankReDraft（下面新增字段只改那一处，避免"重置漏字段"这类 bug）。

// 见 SPEC/ref §10
const RE_STATUS_TEXT = {
  100:'Continue',101:'Switching Protocols',102:'Processing',103:'Early Hints',
  200:'OK',201:'Created',202:'Accepted',204:'No Content',206:'Partial Content',
  301:'Moved Permanently',302:'Found',303:'See Other',304:'Not Modified',307:'Temporary Redirect',308:'Permanent Redirect',
  400:'Bad Request',401:'Unauthorized',402:'Payment Required',403:'Forbidden',404:'Not Found',
  405:'Method Not Allowed',406:'Not Acceptable',408:'Request Timeout',409:'Conflict',410:'Gone',
  412:'Precondition Failed',415:'Unsupported Media Type',418:"I'm a teapot",422:'Unprocessable Entity',429:'Too Many Requests',
  500:'Internal Server Error',501:'Not Implemented',502:'Bad Gateway',503:'Service Unavailable',
  504:'Gateway Timeout',505:'HTTP Version Not Supported',508:'Loop Detected',510:'Not Extended',
};
const RE_STATUS_CODES = Object.keys(RE_STATUS_TEXT).map(Number).sort((a,b)=>a-b);

// 代码编辑器行号（重写的 响应头 / 响应体 / 请求行 三个编辑器共用）
// （需求）：换行模式下**行号栏不再隐藏**，改成按「视觉行」排版 ——
// 一个逻辑行被自动换行拆成 k 个视觉行时，行号只打在该逻辑行的**第一视觉行**，
// 后面的 k-1 个续行留空，直到下一个逻辑行再出数字（与详情页 .rawrow / .jrow 的口径一致）。
// k 用**离屏镜像**量：同字体 / 行高 / 字距 / 宽度 / white-space / word-break，
// 一次布局后用 Range.getClientRects 数该行占几个行盒 —— 比按字符宽度估算准，边界不会差一行。
// ⚠ 响应体编辑器是「透明 textarea + .code-hl 配色层」，**用户眼睛看到的是 .code-hl**，
// 所以有配色层时按配色层的宽度/内边距量（两层右内边距不同，按 textarea 量会和看到的断行差一行）。
let _gutMirror = null;
function gutterMeasureSource(ta){
  const hl = ta.parentElement && ta.parentElement.querySelector && ta.parentElement.querySelector('.code-hl');
  return hl || ta;
}
function gutterMirror(src){
  const cs = getComputedStyle(src);
  if(!_gutMirror){
    _gutMirror = document.createElement('div');
    _gutMirror.setAttribute('aria-hidden', 'true');
    _gutMirror.style.cssText = 'position:absolute;left:-9999px;top:0;visibility:hidden;pointer-events:none;'
      + 'padding:0;margin:0;border:0;';
    document.body.appendChild(_gutMirror);
  }
  _gutMirror.style.whiteSpace = 'pre-wrap';
  _gutMirror.style.wordBreak = 'break-all';
  _gutMirror.style.fontFamily = cs.fontFamily;
  _gutMirror.style.fontSize = cs.fontSize;
  _gutMirror.style.lineHeight = cs.lineHeight;
  _gutMirror.style.letterSpacing = cs.letterSpacing;
  const w = (src.clientWidth || 0) - (parseFloat(cs.paddingLeft) || 0) - (parseFloat(cs.paddingRight) || 0);
  _gutMirror.style.width = Math.max(w, 1) + 'px';
  return _gutMirror;
}
// 每个逻辑行占几个视觉行（不换行 → 恒为 1）
// ⚠ 二次修正：**不要再按 rect 数行**。
// 同一视觉行里中文/英文分属不同字体段，getClientRects 会给出多个 rect，
// 且在不同字体回退/DPI 组合下 top 可能相等、也可能差几像素 —— 用「精确去重」或「±几像素聚类」
// 都是在猜。改成**逐行块高度**口径：把每个逻辑行放进一个独立 div（同字体/行高/宽度/换行规则），
// 块高 = 视觉行数 × 行高，与字体段、DPI 全无关（等价于 CodeMirror 6 的 line block 高度）。
function visualLineCounts(ta){
  const lines = ta.value.split('\n');
  const src = gutterMeasureSource(ta);
  const _cs = getComputedStyle(src);
  if(String(_cs.whiteSpace).indexOf('pre-wrap') < 0) return lines.map(() => 1);
  // ：编辑窗是 display:none 时渲染的那一次**没有布局**（clientWidth=0），
  // 硬量会把镜像宽兜成 1px ⇒ 一行被数成十几二十个视觉行，行号栏写出一堆空行
  // （用户报的「开启换行后默认行号错位」）。对齐 CodeMirror 的口径：
  // 没有布局时先**估算**（一行一号），等真正画出来再由 ResizeObserver 触发重算。
  const _contentW = (src.clientWidth || 0) - (parseFloat(_cs.paddingLeft) || 0) - (parseFloat(_cs.paddingRight) || 0);
  if(!(_contentW >= 8)) return lines.map(() => 1);
  if(lines.length > 5000) return lines.map(() => 1);   // 超大正文不量：每次按键都跑，宁可退化成一行一号也不卡输入
  const m = gutterMirror(src);
  m.textContent = '';
  const frag = document.createDocumentFragment();
  const divs = new Array(lines.length);
  for(let i = 0; i < lines.length; i++){
    const d = document.createElement('div');
    d.style.cssText = 'white-space:pre-wrap;word-break:break-all;margin:0;padding:0;border:0;';
    d.textContent = lines[i].length ? lines[i] : '\u00a0';   // 空行也要占一个视觉行
    divs[i] = d;
    frag.appendChild(d);
  }
  m.appendChild(frag);
  const lh = parseFloat(getComputedStyle(m).lineHeight) || 20;
  const counts = divs.map(d => Math.max(1, Math.round(d.getBoundingClientRect().height / lh)));
  m.textContent = '';
  return counts;
}
// 每个逻辑行的顶端 y（编辑器内容坐标，含 padding-top）—— 换行开关保持视口位置要用
function gutterLineTops(ta, counts){
  const cs = getComputedStyle(gutterMeasureSource(ta));
  const lh = parseFloat(cs.lineHeight) || 20;
  const padTop = parseFloat(cs.paddingTop) || 0;
  const tops = new Array(counts.length);
  let y = padTop;
  for(let i = 0; i < counts.length; i++){ tops[i] = y; y += counts[i] * lh; }
  return tops;
}
// 视口顶部锚点 = 「第几个逻辑行 + 行内偏移」
function captureScrollAnchor(ta){
  const tops = gutterLineTops(ta, visualLineCounts(ta));
  const st = ta.scrollTop;
  let i = 0;
  while(i + 1 < tops.length && tops[i + 1] <= st) i++;
  return { line: i, offset: st - tops[i] };
}
// （需求）：切完换行按新排版还原锚点；超出内容底部就贴底（clamp 自然完成）
function restoreScrollAnchor(ta, a){
  if(!a) return;
  const counts = visualLineCounts(ta);
  const tops = gutterLineTops(ta, counts);
  const i = Math.min(a.line, Math.max(tops.length - 1, 0));
  const cs = getComputedStyle(gutterMeasureSource(ta));
  const lh = parseFloat(cs.lineHeight) || 20;
  const lineH = (counts[i] || 1) * lh;
  // 行内偏移只能落在**这一行自己的高度**内：换行开时该行可能占 17 个视觉行、关时只有 1 行，
  // 直接沿用原偏移会滑到下面的第 N 行（实测 240px 会落到第 11 行）⇒ 钳到本行末尾之前。
  const off = Math.min(a.offset, Math.max(0, lineH - 1));
  const max = Math.max(0, ta.scrollHeight - ta.clientHeight);
  ta.scrollTop = Math.min(max, Math.max(0, (tops[i] || 0) + off));
}
function syncGutter(ta, gutter){
  if(!ta || !gutter) return;
  if(ta.dataset && ta.dataset.cm === '1') return;   // ：CM6 接管行号
  const counts = visualLineCounts(ta);
  let g = '';
  for(let i = 0; i < counts.length; i++){
    g += (i + 1) + '\n';
    for(let k = 1; k < counts[i]; k++) g += '\n';     // 该逻辑行的续视觉行：留空
  }
  gutter.textContent = g;
  gutter.scrollTop = ta.scrollTop;
}
// 行号重算的触发器：只在**真的有布局**（宽度可用）时重算。
// 背景：编辑窗是 display:none 时渲染的（loadRuleToEditor 先 renderRePane 再 openRulesEditor），
// 那一次量不到宽度，visualLineCounts 只能估算；等面板显示出来、元素拿到真实尺寸时，
// ResizeObserver 会回调一次 ⇒ 在这里补算。拖窗口 / 切页签同样走这条。
// （MDN：RO 回调里直接改布局会报 'ResizeObserver loop'，所以推迟一拍到 rAF 里做。）
function ensureGutterResizeObserver(){
  if(window.__reGutterRO) return window.__reGutterRO;
  const syncAll = () => {
    if(window.__reGutterRAF) return;
    window.__reGutterRAF = requestAnimationFrame(() => {
      window.__reGutterRAF = 0;
      [['#reBodyVal', '#reBodyGutter'], ['#reReqPath', '#reReqPathGutter']]
        .forEach(([a, b]) => {
          const t = $(a), gt = $(b);
          if(t && gt && (t.clientWidth || 0) >= 8) syncGutter(t, gt);
        });
    });
  };
  window.__reGutterRO = new ResizeObserver(syncAll);
  return window.__reGutterRO;
}

// 页签栏（替换类：行/头/体；修改请求：参数/请求头/请求体；修改响应：响应头/响应体）
function setEditorTabs(activeTarget){
  const tabs = $('#reTabs');
  if(reType === 'redirect'){ tabs.innerHTML = ''; tabs.style.display = 'none'; return; }
  tabs.style.display = '';
  let defs;
  if(isModifyType(reType)){
    defs = reType === 'modifyRequest'
      ? [['query', QI18N.t('fa.tab_query')], ['header', QI18N.t('fl.find_req_header')], ['body', QI18N.t('fl.find_req_body')]]
      : [['header', QI18N.t('fl.find_resp_header')], ['body', QI18N.t('fl.find_resp_body')]];
    if(!defs.some(([t]) => t === activeTarget)) activeTarget = defs[0][0];
  } else {
    const side = reSideLabel();
    defs = [['url', QI18N.t('re.part_line', { side: side })], ['header', QI18N.t('re.part_hdr', { side: side })], ['body', QI18N.t('re.part_body', { side: side })]];
    if(!defs.some(([t]) => t === activeTarget)) activeTarget = defs[0][0];
  }
  tabs.innerHTML = defs.map(([t, label]) => {
    const badge = isModifyType(reType)
      ? `<span class="re-dot" data-dot="${t}"></span><span class="re-tab-cnt tabular-nums" data-mod-cnt="${t}" hidden>0</span>`
      : `<span class="re-dot" data-dot="${t}"></span>`;
    return `<div class="re-tab ${t===activeTarget?'active':''}" data-target="${t}">${label}${badge}</div>`;
  }).join('');
  const syncReInd = (animate) => {
    if(typeof syncTabIndicator === 'function'){
      syncTabIndicator(tabs, { variant:'bar', activeSel:'.re-tab.active', keyAttr:'data-target', barH:2, animate:!!animate });
    }
  };
  syncReInd(false);
  requestAnimationFrame(() => syncReInd(false));
  tabs.querySelectorAll('.re-tab').forEach(el => {
    el.onclick = () => {
      if(el.classList.contains('active')) return;
      tabs.querySelectorAll('.re-tab').forEach(x => x.classList.remove('active'));
      el.classList.add('active');
      syncReInd(true);
      renderRePane(true);
    };
  });
  updateReDots();
}

function currentEditorTarget(){
  const act = $('#reTabs').querySelector('.re-tab.active');
  if(act) return act.dataset.target;
  if(isModifyType(reType)) return reType === 'modifyRequest' ? 'query' : 'header';
  return 'url';
}

// 该部分是否已启用（键名映射：页签 target → 草稿字段）
function rePartOn(t){
  if(t === 'query') return !!reDraft.queryOn;
  if(t === 'header') return !!reDraft.headersOn;
  if(t === 'body') return !!reDraft.bodyOn;
  return !!reDraft.statusOn;
}
function setRePartOn(t, on){
  if(t === 'query') reDraft.queryOn = on;
  else if(t === 'header') reDraft.headersOn = on;
  else if(t === 'body') reDraft.bodyOn = on;
  else reDraft.statusOn = on;
}

function updateReDots(){
  document.querySelectorAll('#reTabs .re-dot').forEach(d => d.classList.toggle('on', rePartOn(d.dataset.dot)));
  if(isModifyType(reType)){
    const counts = { query: 0, header: 0, body: 0 };
    (reDraft.mods || []).forEach(m => {
      if(m && m.enabled !== false && !isModOpBlank(m) && counts[m.scope] !== undefined){
        counts[m.scope]++;
      }
    });
    document.querySelectorAll('#reTabs [data-mod-cnt]').forEach(el => {
      const sc = el.dataset.modCnt;
      const n = counts[sc] || 0;
      el.textContent = String(n);
      el.hidden = !rePartOn(sc) || n === 0;
    });
  }
}

function reOffHTML(part){
  return `<div class="re-off">
    ${qSvg('ic_page_empty2', 're-off-ico', 'width="54" height="54" aria-hidden="true"')}
    <div class="re-off-t">${esc(QI18N.t('re.part_off'))}</div>
    <button class="re-link" data-enable="${part}">${esc(QI18N.t('rl.enable'))}</button>
  </div>`;
}

// ---- 三个页签各自的内容（仅在该部分已启用时渲染）----
function reStatusPaneHTML(){
  const cur = String(reDraft.status || '');
  const isStd = RE_STATUS_CODES.some(c => String(c) === cur);
  const isCustom = cur !== '' && !isStd;
  const rows = RE_STATUS_CODES.map(c => {
    const v = String(c);
    return `<label class="re-status-item ${v===cur?'on':''}">` +
      `<input type="radio" name="reSt" value="${c}" ${v===cur?'checked':''}>` +
      `<span class="re-status-code">${c}</span><span>${RE_STATUS_TEXT[c]}</span></label>`;
  }).join('');
  return `<div class="re-pane-title">${esc(QI18N.t('col.status'))}<button class="re-link" data-disable="url" data-tip="${esc(QI18N.t('re.disable_part_tip'))}">${esc(QI18N.t('rl.stop'))}</button></div>
    <div class="re-status-list">
      ${rows}
      <div class="re-custom ${isCustom?'on':''}">
        <input type="radio" name="reSt" value="__custom" ${isCustom?'checked':''}>
        <span>${esc(QI18N.t('common.custom'))}</span>
        <input class="re-custom-in" id="reCustomStatus" placeholder="403" value="${isCustom?esc(cur):''}">
      </div>
    </div>`;
}

// ---------- 替换请求 / 响应头：表单编辑 + 剪贴板粘贴/复制 ----------
function resetReHdrFormCache(){
  _reHdrRows = null;
  _reHdrRowsSrc = null;
}

function parseHeadersToRows(str){
  const out = [];
  String(str || '').split(/\r?\n/).forEach(line => {
    const trimmed = line.trim();
    if(!trimmed) return;
    const idx = line.indexOf(':');
    if(idx > 0){
      out.push({ name: line.slice(0, idx).trim(), value: line.slice(idx + 1).trim() });
    } else {
      out.push({ name: trimmed, value: '' });
    }
  });
  return out;
}

function serializeHeaderRows(rows){
  return (rows || [])
    .filter(r => r && String(r.name || '').trim() !== '')
    .map(r => String(r.name || '').trim() + ': ' + String(r.value || '').trim())
    .join('\n');
}

function parseClipboardHeaders(text){
  const raw = String(text || '').trim();
  if(!raw) return [];
  if(raw.startsWith('{')){
    try{
      const obj = JSON.parse(raw);
      if(obj && typeof obj === 'object' && !Array.isArray(obj)){
        const out = [];
        Object.keys(obj).forEach(k => {
          const name = String(k || '').trim();
          if(!name) return;
          const v = obj[k];
          if(Array.isArray(v)){
            v.forEach(item => out.push({ name, value: item == null ? '' : String(item) }));
          } else {
            out.push({ name, value: v == null ? '' : String(v) });
          }
        });
        if(out.length) return out;
      }
    }catch(e){}
  }
  const out = [];
  raw.split(/\r?\n/).forEach(line => {
    const t = line.trim();
    if(!t) return;
    if(/^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS|CONNECT|TRACE)\s+\S+\s+HTTP\/\d/i.test(t)) return;
    if(/^HTTP\/\d(?:\.\d)?\s+\d{3}/i.test(t)) return;
    const idx = line.indexOf(':');
    if(idx > 0){
      const name = line.slice(0, idx).trim();
      if(name) out.push({ name, value: line.slice(idx + 1).trim() });
    }
  });
  return out;
}

function ensureReHdrRows(){
  const src = String(reDraft.headers || '');
  if(!Array.isArray(_reHdrRows) || _reHdrRowsSrc !== src){
    _reHdrRows = parseHeadersToRows(src);
    _reHdrRowsSrc = src;
  }
  if(reDraft.headersOn && _reHdrRows.length === 0){
    _reHdrRows.push({ name: '', value: '' });
  }
  return _reHdrRows;
}

function syncReHdrDraft(){
  reDraft.headers = serializeHeaderRows(_reHdrRows || []);
  _reHdrRowsSrc = reDraft.headers;
  if(typeof syncRewriteDirtyTitle === 'function') syncRewriteDirtyTitle();
}

function reHdrRowHTML(row, idx){
  const delSvg = qSvg('ic_close', 'qi', 'aria-hidden="true"');
  return `<div class="re-hdr-row" data-hi="${idx}">`
    + `<input class="re-input re-mod-in re-hdr-k" data-hf="name" placeholder="${esc(QI18N.t('re.hdr_name_ph'))}" value="${esc(row.name || '')}" spellcheck="false">`
    + `<input class="re-input re-mod-in re-hdr-v" data-hf="value" placeholder="${esc(QI18N.t('re.hdr_val_ph'))}" value="${esc(row.value || '')}" spellcheck="false">`
    + `<button class="re-mod-ibtn del" type="button" data-hact="del" data-tip="${esc(QI18N.t('re.del_row'))}">${delSvg}</button>`
    + `</div>`;
}

function reHeadersPaneHTML(){
  const side = reSideLabel();
  const rows = ensureReHdrRows();
  const listHTML = rows.length
    ? rows.map((r, i) => reHdrRowHTML(r, i)).join('')
    : `<div class="re-hdr-empty">${esc(QI18N.t('re.hdr_empty', { side: side }))}</div>`;
  return `<div class="re-pane-title">${esc(QI18N.t('re.hdr_list_title', { side: side }))}<span class="re-pane-note">${esc(QI18N.t('re.hdr_replace_note', { side: side }))}</span></div>
    <div class="re-toolbar re-toolbar-mb">
      <div class="spacer"></div>
      <button class="btn sm" id="reHdrAdd" type="button">${esc(QI18N.t('re.add_side_hdr', { side: side }))}</button>
      <button class="btn sm" id="reHdrPaste" type="button" data-tip="${esc(QI18N.t('re.paste_hdr_tip'))}">${esc(QI18N.t('re.paste'))}</button>
      <button class="btn sm" id="reHdrCopy" type="button" data-tip="${esc(QI18N.t('re.copy_hdr_tip'))}">${esc(QI18N.t('common.copy'))}</button>
      <button class="re-link" data-disable="header" data-tip="${esc(QI18N.t('re.disable_part_tip'))}">${esc(QI18N.t('rl.stop'))}</button>
    </div>
    <div class="re-hdr-form" id="reHdrForm">${listHTML}</div>`;
}

async function copyPlainText(text){
  const ok = await qCopyText(text, { silent: true });
  if(!ok) throw new Error(QI18N.t('common.copy_failed'));
}

function reBodyPaneHTML(){
  const opts = [['text', QI18N.t('fl.mime_text')],['json','JSON'],['xml','XML'],['html','HTML']];
  // ：动态模板（JSON + 请求变量）。请求侧叫「动态请求」，响应侧叫「动态响应」。
  opts.push(['dynamic', reType === 'replaceRequest' ? QI18N.t('re.dyn_req') : QI18N.t('re.dyn_resp')]);
  const sel = opts.map(([v,l]) =>
    `<option value="${v}" ${reDraft.bodyType===v?'selected':''}>${l}</option>`).join('');
  const isDyn = reDraft.bodyType === 'dynamic';
  return `<div class="re-toolbar u-mb8">
      <label class="u-muted-md">${esc(QI18N.t('fx.ah_type'))}</label>
      <select data-qsel class="re-type" id="reBodyType">${sel}</select>
      <button class="btn sm re-dyn-btn" id="reDynAssistBtn" type="button"
              data-tip="${esc(QI18N.t('re.var_assist_tip'))}"${isDyn ? '' : ' hidden'}>${esc(QI18N.t('re.var_assist'))}</button>
      <div class="spacer"></div>
      <span class="edx-acts" id="reBodyActs"></span>
      <button class="re-link${state.reBodyWrap === false ? ' off' : ''}" id="reBodyWrap" type="button"
              data-tip="${esc(QI18N.t('re.wrap_default_tip'))}">${esc(QI18N.t('ds.word_wrap'))}</button>
      <button class="re-link" data-disable="body" data-tip="${esc(QI18N.t('re.disable_part_tip'))}">${esc(QI18N.t('rl.stop'))}</button>
    </div>
    <div class="code-editor">
      <div class="code-gutter" id="reBodyGutter">1</div>
      <div class="code-hlwrap${state.reBodyWrap === false ? '' : ' wrap'}" id="reBodyHLWrap">
        <pre class="code-hl" id="reBodyHL" aria-hidden="true"></pre>
        <textarea class="code-area code-area-hl" id="reBodyVal" spellcheck="false" placeholder="${esc(QI18N.t('re.body_ph', { side: reSideLabel() }))}">${esc(reDraft.body)}</textarea>
      </div>
    </div>`;
}

// 重绘当前页签：未启用 → 空态；已启用 → 对应编辑器
function renderRePane(animateSwitch){
  const pane = $('#rePane');
  if(!pane) return;
  const noTabs = reType === 'redirect';
  pane.classList.toggle('re-pane-sep', noTabs);
  if(reType === 'redirect'){ pane.innerHTML = reRedirectPaneHTML(); bindRedirectPane(); updateReDots(); return; }
  if(isModifyType(reType)){
    const sc = currentEditorTarget();
    pane.innerHTML = rePartOn(sc) ? reModifyPaneHTML(sc) : reOffHTML(sc);
    if(animateSwitch){
      pane.classList.remove('re-pane-fade');
      void pane.offsetWidth;
      pane.classList.add('re-pane-fade');
    }
    bindModifyPane(sc);
    qsEnhance(pane);
    updateReDots();
    return;
  }
  const t = currentEditorTarget();
  pane.innerHTML = rePartOn(t)
    ? (t === 'url' ? (reType === 'replaceRequest' ? reReqLinePaneHTML() : reStatusPaneHTML())
       : t === 'header' ? reHeadersPaneHTML() : reBodyPaneHTML())
    : reOffHTML(t);
  if(animateSwitch){
    pane.classList.remove('re-pane-fade');
    void pane.offsetWidth;
    pane.classList.add('re-pane-fade');
  }
  bindRePane();
  qsEnhance(pane);            // 统一下拉：重写编辑器里的方法/正文类型下拉
  if(typeof EDX === 'object') EDX.autoRe();
  if(t === 'url' && reType === 'replaceRequest') bindReqLinePane();
  updateReDots();
}

// R3：请求侧（替换请求）用「请求」措辞，响应侧用「响应」—— 同一套面板两种叫法。
function reSideLabel(){ return reType === 'replaceRequest' ? QI18N.t('col.req') : QI18N.t('col.resp'); }
// 替换类（三部分模型）与其余的判别：重定向/修改类不走「三部分至少启用一项」那套校验。
function isReplaceType(t){ return t === 'replaceRequest' || t === 'replaceResponse'; }
function isModifyType(t){ return t === 'modifyRequest' || t === 'modifyResponse'; }

// 修改操作摘要（供规则列表与修改助手展示）。
function modOpSummary(m){
  if(!m) return '';
  const flags = (m.regex ? ' .*' : '') + (m.caseSensitive ? ' Aa' : '');
  if(m.scope === 'query'){
    if(m.action === 'set') return QI18N.t('re.sum_set_param', { k: m.key || '', v: m.value || '' });
    if(m.action === 'replace') return QI18N.t('re.sum_rep_param', { k: m.key ? (m.key + ': ') : '', p: m.pattern || '', r: m.replace || '', f: flags });
    if(m.action === 'remove') return QI18N.t('re.sum_del_param', { k: m.key || '', v: m.value ? ('=' + m.value) : '' });
  } else if(m.scope === 'header'){
    if(m.action === 'set') return QI18N.t('re.sum_set_hdr', { k: m.key || '', v: m.value || '' });
    if(m.action === 'replace') return QI18N.t('re.sum_rep_hdr', { k: m.key || '', p: m.pattern || '', r: m.replace || '', f: flags });
    if(m.action === 'remove') return QI18N.t('re.sum_del_hdr', { k: m.key || '', v: m.value ? (': ' + m.value) : '' });
  } else if(m.scope === 'body'){
    if(m.action === 'jsonSet') return `JSON ${m.key || ''} = ${m.valueType === 'null' ? 'null' : (m.value || '')}`;
    if(m.action === 'jsonRemove') return QI18N.t('re.sum_del_json', { k: m.key || '' });
    if(m.action === 'textReplace') return QI18N.t('re.sum_rep_body', { p: m.pattern || '', r: m.replace || '', f: flags });
    if(m.action === 'formSet') return QI18N.t('re.sum_form_set', { k: m.key || '', v: m.value || '' });
    if(m.action === 'formReplace') return QI18N.t('re.sum_form_rep', { k: m.key ? (m.key + ': ') : '', p: m.pattern || '', r: m.replace || '', f: flags });
    if(m.action === 'formRemove') return QI18N.t('re.sum_form_del', { k: m.key || '', v: m.value ? ('=' + m.value) : '' });
    if(m.action === 'formJsonSet') return QI18N.t('re.sum_form_jset', { fd: m.field || '', k: m.key || '', v: m.valueType === 'null' ? 'null' : (m.value || '') });
    if(m.action === 'formJsonRemove') return QI18N.t('re.sum_form_jdel', { fd: m.field || '', k: m.key || '' });
  }
  return `${m.scope || ''}/${m.action || ''}`;
}

// 替换体类型归一化（与内核 normBodyType 同一口径：none/empty = 清空，file = 本地文件，其余按文本）。
function normReBodyType(v){
  const t = String(v || '').toLowerCase();
  if(t === 'none' || t === 'empty') return 'empty';
  if(t === 'file') return 'file';
  // ：动态模板必须原样保留，否则编辑既有规则会被归成 text、模板失效。
  if(t === 'dynamic') return 'dynamic';
  // ⚠ 原来只留 text/empty，把 json / xml / html 一起归成了 text ——
  // 于是「编辑既有规则」会把用户选过的正文类型悄悄改掉（回归断言 editLoadedBodyType 抓到的）。
  if(t === 'json' || t === 'xml' || t === 'html') return t;
  return 'text';
}

// 空白草稿：**唯一定义处**（新字段只加在这里，resetDraft 与初始化都从它来）。
function blankReDraft(){
  _reHdrRows = null;
  _reHdrRowsSrc = null;
  _reModFilter = { query: '', header: '', body: '' };
  return { statusOn:false, queryOn:false, status:'', headersOn:false, headers:'', bodyOn:false, body:'',
           filter:'', bodyType:'text', reqMethod:'', reqPath:'',
           redirectTo:'', redirectExclude:'', preserveHost:false, mods: [] };
}

// 「请求行」面板（替换请求专用：Method + Path）。
function reReqLinePaneHTML(){
  const cur = String(reDraft.reqMethod || '').toUpperCase();
  const opts = ['', 'GET', 'POST', 'PUT', 'DELETE', 'PATCH', 'HEAD', 'OPTIONS']
    .map(m => `<option value="${m}" ${m === cur ? 'selected' : ''}>${esc(m || QI18N.t('re.no_replace'))}</option>`).join('');
  // 「请求行」页签布局：「方法」选择行 + 带行号的路径编辑器，
  // 不是两个并排输入框。
  return `<div class="re-pane-title">${esc(QI18N.t('re.req_line_title'))}<span class="re-pane-note">${esc(QI18N.t('re.req_line_note'))}</span><button class="re-link" data-disable="url" data-tip="${esc(QI18N.t('re.disable_part_tip'))}">${esc(QI18N.t('rl.stop'))}</button></div>
    <div class="re-toolbar u-mb8">
      <label class="u-muted-md">${esc(QI18N.t('fl.find_method'))}</label>
      <select data-qsel data-qsel-method class="re-type" id="reReqMethod">${opts}</select>
      <span class="edx-acts" id="reReqActs"></span>
      <div class="spacer"></div>
    </div>
    <div class="code-editor">
      <div class="code-gutter" id="reReqPathGutter">1</div>
      <textarea class="code-area" id="reReqPath" spellcheck="false" placeholder="/foo/bar?hello=world">${esc(reDraft.reqPath || '')}</textarea>
    </div>`;
}
function bindReqLinePane(){
  const m = $('#reReqMethod'); if(m) m.onchange = () => { reDraft.reqMethod = m.value; };
  const p = $('#reReqPath');
  if(p){
    p.oninput  = () => { reDraft.reqPath = p.value; syncGutter(p, $('#reReqPathGutter')); };
    p.onscroll = () => syncGutter(p, $('#reReqPathGutter'));
    syncGutter(p, $('#reReqPathGutter'));
  }
}


// 重定向面板（窗口标题「重定向到」）：
// 名称* / URL*（通配符已启用）/ 重定向到* / 排除URL（可选）/ ☐保留Host头部；
// 帮助文案原文：HTTP请求头中的 Host 值将不会变化。
// 注意：界面**没有**「目录匹配」这个控件 —— 它是靠目标以 /* 结尾隐含的，官方只写在文档说明里，
// 所以这里也只给一句说明提示，不造假控件。
function reRedirectPaneHTML(){
  return `<div class="re-pane-title">${esc(QI18N.t('re.redirect_to'))}<span class="re-pane-note">${esc(QI18N.t('re.redirect_note'))}</span></div>
    <div class="re-redir-form">
      <div class="re-field"><label>${esc(QI18N.t('re.redirect_to'))} <span class="req">*</span></label>
        <input class="re-input" id="reRedirectTo" placeholder="https://localhost:3000/*" value="${esc(reDraft.redirectTo || '')}">
        <div class="re-pane-note">${QI18N.t('re.redirect_dir_html')}</div>
      </div>
      <div class="re-field"><label>${esc(QI18N.t('re.exclude_url'))}<span class="re-opt">${esc(QI18N.t('re.optional'))}</span></label>
        <input class="re-input" id="reRedirectExclude" placeholder="https://example.com/api/*" value="${esc(reDraft.redirectExclude || '')}">
      </div>
      <div class="re-field">
        <label class="re-chk"><input type="checkbox" id="rePreserveHost" ${reDraft.preserveHost ? 'checked' : ''}>${esc(QI18N.t('re.preserve_host_lbl'))}</label>
        <div class="re-pane-note">${QI18N.t('re.preserve_host_note')}</div>
      </div>
    </div>`;
}
function bindRedirectPane(){
  const a = $('#reRedirectTo');      if(a) a.oninput = () => { reDraft.redirectTo = a.value; };
  const b = $('#reRedirectExclude'); if(b) b.oninput = () => { reDraft.redirectExclude = b.value; };
  const c = $('#rePreserveHost');    if(c) c.onchange = () => { reDraft.preserveHost = c.checked; };
}

// ---------- 修改类编辑器：按「参数 / 头部 / 正文」分标签页 + 页内行内表格/卡片编辑 ----------
function defaultModifyTab(){
  const allowed = reType === 'modifyRequest' ? ['query', 'header', 'body'] : ['header', 'body'];
  for(const sc of allowed){
    if(rePartOn(sc)) return sc;
  }
  const mods = reDraft.mods || [];
  for(const sc of allowed){
    if(mods.some(m => m && m.scope === sc && !isModOpBlank(m))) return sc;
  }
  return allowed[0];
}

function createBlankModOp(scope, action){
  if(scope === 'body'){
    const act = action || 'jsonSet';
    return {
      scope: 'body',
      action: act,
      field: '',
      key: '',
      value: '',
      valueType: 'string',
      createMissing: true,
      pattern: '',
      replace: '',
      regex: false,
      caseSensitive: false,
      enabled: true,
    };
  }
  return {
    scope: scope || 'header',
    action: action || 'set',
    field: '',
    key: '',
    value: '',
    valueType: '',
    createMissing: true,
    pattern: '',
    replace: '',
    regex: false,
    caseSensitive: false,
    enabled: true,
  };
}

function isModOpBlank(m){
  if(!m) return true;
  const f = String(m.field || '').trim();
  const k = String(m.key || '').trim();
  const v = String(m.value || '').trim();
  const p = String(m.pattern || '').trim();
  const r = String(m.replace || '').trim();
  if(m.scope === 'body' && (m.action === 'jsonSet' || m.action === 'formJsonSet')){
    return !f && !k && !v && (m.valueType === '' || m.valueType === 'string');
  }
  return !f && !k && !v && !p && !r;
}

function validateAndCleanMods(mods, typeId){
  const allowedScopes = typeId === 'modifyRequest' ? { query: 1, header: 1, body: 1 } : { header: 1, body: 1 };
  const cleaned = [];
  for(let i = 0; i < mods.length; i++){
    const m = mods[i];
    if(!m || !allowedScopes[m.scope]) continue;
    if(isModOpBlank(m)) continue; // 自动忽略全空占位行
    const field = String(m.field || '').trim();
    const key = String(m.key || '').trim();
    const pat = String(m.pattern || '');
    const val = String(m.value || '');
    const rep = String(m.replace || '');
    if(m.scope === 'query' || m.scope === 'header'){
      const sideName = m.scope === 'query' ? QI18N.t('fa.tab_query') : 'Header';
      if(m.action === 'set' || m.action === 'remove'){
        if(!key) return { ok: false, index: i, scope: m.scope, message: QI18N.t('re.val_fill_name', { side: sideName }) };
      } else if(m.action === 'replace'){
        if(m.scope === 'header' && !key) return { ok: false, index: i, scope: m.scope, message: QI18N.t('re.val_fill_hdr_rep') };
        if(!pat) return { ok: false, index: i, scope: m.scope, message: QI18N.t('re.val_fill_pat', { side: sideName }) };
      }
    } else if(m.scope === 'body'){
      if(m.action === 'jsonSet' || m.action === 'jsonRemove'){
        if(!key) return { ok: false, index: i, scope: 'body', message: QI18N.t('re.val_fill_jpath') };
        if(m.action === 'jsonSet'){
          const vt = m.valueType || 'string';
          if(vt === 'number' && (val.trim() === '' || isNaN(Number(val.trim())))){
            return { ok: false, index: i, scope: 'body', message: QI18N.t('re.val_bad_num', { k: key }) };
          }
          if(vt === 'json'){
            try{ JSON.parse(val); }catch(e){
              return { ok: false, index: i, scope: 'body', message: QI18N.t('re.val_bad_json', { k: key }) };
            }
          }
        }
      } else if(m.action === 'formSet' || m.action === 'formRemove'){
        if(!key) return { ok: false, index: i, scope: 'body', message: QI18N.t('re.val_fill_fkey') };
      } else if(m.action === 'formReplace'){
        if(!pat) return { ok: false, index: i, scope: 'body', message: QI18N.t('re.val_fill_fpat') };
      } else if(m.action === 'formJsonSet' || m.action === 'formJsonRemove'){
        if(!field) return { ok: false, index: i, scope: 'body', message: QI18N.t('re.val_fill_field') };
        if(!key) return { ok: false, index: i, scope: 'body', message: QI18N.t('re.val_fill_fjpath', { fd: field }) };
        if(m.action === 'formJsonSet'){
          const vt = m.valueType || 'string';
          if(vt === 'number' && (val.trim() === '' || isNaN(Number(val.trim())))){
            return { ok: false, index: i, scope: 'body', message: QI18N.t('re.val_bad_fnum', { fd: field, k: key }) };
          }
          if(vt === 'json'){
            try{ JSON.parse(val); }catch(e){
              return { ok: false, index: i, scope: 'body', message: QI18N.t('re.val_bad_fjson', { fd: field, k: key }) };
            }
          }
        }
      } else if(m.action === 'textReplace'){
        if(!pat) return { ok: false, index: i, scope: 'body', message: QI18N.t('re.val_fill_bpat') };
      }
    }
    const item = {
      scope: m.scope,
      action: m.action,
      key: key,
      value: val,
      enabled: m.enabled !== false,
    };
    if(m.action === 'formJsonSet' || m.action === 'formJsonRemove'){
      item.field = field;
    }
    if(m.action === 'replace' || m.action === 'textReplace' || m.action === 'formReplace'){
      item.pattern = pat;
      item.replace = rep;
      item.regex = !!m.regex;
      item.caseSensitive = !!m.caseSensitive;
    }
    if(m.action === 'jsonSet' || m.action === 'formJsonSet'){
      item.valueType = m.valueType || 'string';
      item.createMissing = m.createMissing !== false;
      if(item.valueType === 'null') item.value = '';
    }
    cleaned.push(item);
  }
  return { ok: true, mods: cleaned };
}

function highlightInvalidModRow(globalIdx, msg){
  let row = document.querySelector(`#rePane .re-mod-row[data-gi="${globalIdx}"]`);
  if(!row){
    // 校验命中的行可能被当前筛选词隐藏，清空该部位筛选并重绘后再定位。
    const targetMod = (reDraft.mods || [])[globalIdx];
    const sc = (targetMod && targetMod.scope) || (typeof currentEditorTarget === 'function' ? currentEditorTarget() : '');
    if(sc && _reModFilter && String(_reModFilter[sc] || '').trim()){
      _reModFilter[sc] = '';
      renderRePane();
      row = document.querySelector(`#rePane .re-mod-row[data-gi="${globalIdx}"]`);
    }
  }
  if(!row) return;
  row.classList.add('invalid');
  const errEl = row.querySelector('.re-mod-err');
  if(errEl){ errEl.textContent = msg || ''; errEl.hidden = !msg; }
  row.scrollIntoView({ block: 'nearest' });
  const firstIn = row.querySelector('input.re-mod-in, textarea.re-mod-ta');
  if(firstIn) firstIn.focus();
}

function notifyModChanged(){
  updateReDots();
  if(typeof syncRewriteDirtyTitle === 'function') syncRewriteDirtyTitle();
  if(typeof window.__qingModAssistHostSync === 'function') window.__qingModAssistHostSync();
}

function autoResizeModTa(ta){
  if(!ta) return;
  const lines = String(ta.value || '').split('\n').length;
  ta.rows = Math.min(Math.max(lines, 1), 6);
  if(ta.rows <= 1){
    ta.style.height = '';
  }
}

// ---------- JSON 路径代码配色与 JSON 值校验/格式化（行内列表与修改助手共用） ----------
function renderJsonPathHLHTML(path){
  const raw = String(path == null ? '' : path);
  if(!raw) return '';
  const parts = raw.split('.');
  let lastIdentIdx = -1;
  for(let i = parts.length - 1; i >= 0; i--){
    if(parts[i] !== ''){ lastIdentIdx = i; break; }
  }
  const hasTrailingDot = parts.length > 1 && parts[parts.length - 1] === '';
  let out = '';
  for(let i = 0; i < parts.length; i++){
    if(i > 0) out += '<span class="jp-dot">.</span>';
    const seg = parts[i];
    if(!seg) continue;
    const isLeaf = (i === lastIdentIdx) && !hasTrailingDot;
    const segCls = isLeaf ? 'jp-seg-leaf' : 'jp-seg-parent';
    const re = /(\[[^\]]*\])/g;
    let last = 0;
    let m;
    while((m = re.exec(seg)) !== null){
      if(m.index > last){
        out += `<span class="${segCls}">${esc(seg.slice(last, m.index))}</span>`;
      }
      const token = m[1];
      const inner = token.slice(1, -1);
      let innerHtml = '';
      if(inner === '*'){
        innerHtml = '<span class="jp-wild">*</span>';
      } else if(/^\d+$/.test(inner)){
        innerHtml = `<span class="jp-idx">${esc(inner)}</span>`;
      } else if(inner){
        innerHtml = `<span class="jp-seg-leaf">${esc(inner)}</span>`;
      }
      out += `<span class="jp-br">[</span>${innerHtml}<span class="jp-br">]</span>`;
      last = m.index + token.length;
    }
    if(last < seg.length){
      out += `<span class="${segCls}">${esc(seg.slice(last))}</span>`;
    }
  }
  return out;
}

// 只读规则摘要里把 JSON 路径片段着色，其余文本严格转义
function renderModSummaryHLHTML(summary){
  const s = String(summary || '');
  if(!s) return '';
  const patterns = [
    /^(表单\[[^\]]*\]\s+JSON\s+)([^\s=]+)(\s*=\s*[\s\S]*)$/, // i18n-ignore: legacy summary regex
    /^(删除表单\[[^\]]*\]\s+JSON\s+)(\S+)([\s\S]*)$/, // i18n-ignore: legacy summary regex
    /^(JSON\s+)([^\s=]+)(\s*=\s*[\s\S]*)$/,
    /^(删除\s+JSON\s+)(\S+)([\s\S]*)$/, // i18n-ignore: legacy summary regex
  ];
  for(let i = 0; i < patterns.length; i++){
    const m = s.match(patterns[i]);
    if(m){
      return `${esc(m[1])}${renderJsonPathHLHTML(m[2])}${esc(m[3])}`;
    }
  }
  return esc(s);
}

function jsonPathInputHTML(opts){
  opts = opts || {};
  const wrapCls = ['jp-in-wrap', opts.wrapClass || ''].filter(Boolean).join(' ');
  const inCls = ['re-input', 're-mod-in', 'jp-in', opts.inputClass || ''].filter(Boolean).join(' ');
  const idAttr = opts.id ? ` id="${esc(opts.id)}"` : '';
  const dataFAttr = opts.dataF ? ` data-f="${esc(opts.dataF)}"` : '';
  const val = String(opts.value || '');
  const ph = String(opts.placeholder || '');
  return `<div class="${wrapCls}" data-jp-wrap="1">`
    + `<div class="jp-hl-layer" aria-hidden="true"><span class="jp-hl-inner">${renderJsonPathHLHTML(val)}</span></div>`
    + `<input class="${inCls}"${idAttr}${dataFAttr} placeholder="${esc(ph)}" value="${esc(val)}" spellcheck="false">`
    + `</div>`;
}

function syncJsonPathInputHL(wrap){
  if(!wrap) return;
  const inp = wrap.querySelector('.jp-in');
  const layer = wrap.querySelector('.jp-hl-layer');
  const inner = wrap.querySelector('.jp-hl-inner');
  if(!inp || !layer || !inner) return;
  inner.innerHTML = renderJsonPathHLHTML(inp.value);
  layer.scrollLeft = inp.scrollLeft;
}

function bindJsonPathInputs(root){
  if(!root) return;
  root.querySelectorAll('[data-jp-wrap="1"]').forEach(wrap => {
    if(wrap.dataset.jpBound === '1') return;
    wrap.dataset.jpBound = '1';
    const inp = wrap.querySelector('.jp-in');
    const layer = wrap.querySelector('.jp-hl-layer');
    if(!inp || !layer) return;
    const syncScroll = () => { layer.scrollLeft = inp.scrollLeft; };
    const syncAll = () => {
      syncJsonPathInputHL(wrap);
      requestAnimationFrame(syncScroll);
    };
    inp.addEventListener('input', syncAll);
    inp.addEventListener('scroll', syncScroll);
    inp.addEventListener('keyup', () => requestAnimationFrame(syncScroll));
    inp.addEventListener('mouseup', () => requestAnimationFrame(syncScroll));
    inp.addEventListener('focus', () => requestAnimationFrame(syncScroll));
    syncJsonPathInputHL(wrap);
  });
}

function validateJsonValueText(raw){
  const s = String(raw == null ? '' : raw);
  if(!s.trim()) return { empty: true, ok: true, error: '' };
  try{
    JSON.parse(s);
    return { empty: false, ok: true, error: '' };
  }catch(e){
    return { empty: false, ok: false, error: (e && e.message) ? String(e.message) : QI18N.t('re.syntax_invalid') };
  }
}

function formatJsonValueText(raw, compact){
  const s = String(raw == null ? '' : raw);
  if(!s.trim()) return { ok: false, empty: true, error: QI18N.t('re.enter_json_first') };
  try{
    const parsed = JSON.parse(s);
    return { ok: true, text: compact ? JSON.stringify(parsed) : JSON.stringify(parsed, null, 2) };
  }catch(e){
    return { ok: false, empty: false, error: (e && e.message) ? String(e.message) : QI18N.t('re.syntax_invalid') };
  }
}

function bindJsonValWidget(wrapEl, opts){
  if(!wrapEl) return;
  opts = opts || {};
  const ta = wrapEl.querySelector('textarea');
  const errEl = opts.errEl || (wrapEl.parentElement && wrapEl.parentElement.querySelector('.re-json-err-tip'));
  if(!ta) return;

  let timer = 0;
  const applyCheck = () => {
    const res = validateJsonValueText(ta.value);
    const bad = !res.ok;
    wrapEl.classList.toggle('is-json-err', bad);
    if(errEl){
      errEl.textContent = bad ? QI18N.t('re.json_err_prefix', { err: res.error }) : '';
      errEl.hidden = !bad;
    }
    return res;
  };
  const scheduleCheck = () => {
    clearTimeout(timer);
    timer = setTimeout(applyCheck, 200);
  };

  ta.addEventListener('input', () => {
    autoResizeModTa(ta);
    scheduleCheck();
  });
  wrapEl.querySelectorAll('[data-json-fmt]').forEach(btn => {
    btn.onclick = () => {
      const compact = btn.dataset.jsonFmt === 'min';
      const res = formatJsonValueText(ta.value, compact);
      if(!res.ok){
        if(res.empty){
          toast(res.error);
        } else {
          wrapEl.classList.add('is-json-err');
          if(errEl){
            errEl.textContent = QI18N.t('re.json_err_prefix', { err: res.error });
            errEl.hidden = false;
          }
          toast(QI18N.t('re.json_err_fmt', { act: compact ? QI18N.t('re.act_minify') : QI18N.t('re.act_format') }));
        }
        return;
      }
      ta.value = res.text;
      autoResizeModTa(ta);
      wrapEl.classList.remove('is-json-err');
      if(errEl){ errEl.textContent = ''; errEl.hidden = true; }
      if(typeof opts.onValue === 'function') opts.onValue(res.text);
      toast(compact ? QI18N.t('re.minified_json') : QI18N.t('re.formatted_json'));
    };
  });
  autoResizeModTa(ta);
  if(String(ta.value || '').trim()) applyCheck();
}

function modRowActionsHTML(posInScope, scopeLen, isFiltered){
  const filtTip = QI18N.t('re.filt_no_reorder');
  const upDis = (isFiltered || posInScope === 0) ? ' disabled' : '';
  const dnDis = (isFiltered || posInScope >= scopeLen - 1) ? ' disabled' : '';
  const upTitle = isFiltered ? filtTip : QI18N.t('rl.move_up');
  const dnTitle = isFiltered ? filtTip : QI18N.t('rl.move_down');
  const copySvg = qSvg('ic_action_copy', 'qi', 'aria-hidden="true"');
  const delSvg = qSvg('ic_close', 'qi', 'aria-hidden="true"');
  return `<div class="re-mod-ops">`
    + `<button class="re-mod-ibtn" type="button" data-act="up" title="${upTitle}"${upDis}>↑</button>`
    + `<button class="re-mod-ibtn" type="button" data-act="down" title="${dnTitle}"${dnDis}>↓</button>`
    + `<button class="re-mod-ibtn" type="button" data-act="dup" data-tip="${esc(QI18N.t('re.dup_row'))}">${copySvg}</button>`
    + `<button class="re-mod-ibtn del" type="button" data-act="del" data-tip="${esc(QI18N.t('re.del_item'))}">${delSvg}</button>`
    + `</div>`;
}

function renderKVModRowHTML(m, gi, posInScope, scopeLen, isFiltered){
  const isQuery = m.scope === 'query';
  const act = m.action || 'set';
  const acts = [['set', QI18N.t('re.act_set')], ['replace', QI18N.t('re.act_replace')], ['remove', QI18N.t('common.delete')]]
    .map(([v, l]) => `<option value="${v}"${act === v ? ' selected' : ''}>${l}</option>`).join('');
  const gripTip = isFiltered ? QI18N.t('re.filt_no_drag') : QI18N.t('re.drag_reorder');
  if(act === 'replace'){
    const kPh = isQuery ? QI18N.t('re.param_name_ph') : QI18N.t('re.hdr_name_req_ph');
    return `<div class="re-mod-row is-kv-replace${m.enabled === false ? ' off' : ''}" data-gi="${gi}" data-scope="${m.scope}" draggable="${isFiltered ? 'false' : 'true'}">`
      + `<div class="re-mod-kv-main is-replace">`
      + `<span class="re-mod-grip${isFiltered ? ' disabled' : ''}" title="${gripTip}">⋮⋮</span>`
      + `<input type="checkbox" class="rwchk" data-act="en"${m.enabled === false ? '' : ' checked'} data-tip="${esc(QI18N.t('re.enable_toggle'))}">`
      + `<select data-qsel class="re-type re-mod-act" data-f="action">${acts}</select>`
      + `<input class="re-input re-mod-in re-mod-k-sm" data-f="key" placeholder="${kPh}" value="${esc(m.key || '')}" spellcheck="false">`
      + modRowActionsHTML(posInScope, scopeLen, isFiltered)
      + `</div>`
      + `<div class="re-mod-kv-sub">`
      + `<div class="re-mod-kv-repgrid">`
      + `<div class="re-mod-patwrap">`
      + `<input class="re-input re-mod-in" data-f="pattern" placeholder="${esc(QI18N.t('re.match_pat_ph'))}" value="${esc(m.pattern || '')}" spellcheck="false">`
      + `<button class="re-mod-flag${m.caseSensitive ? ' on' : ''}" type="button" data-act="cs" data-tip="${esc(QI18N.t('common.case_sensitive'))}">Aa</button>`
      + `<button class="re-mod-flag${m.regex ? ' on' : ''}" type="button" data-act="rx" data-tip="${esc(QI18N.t('common.regex'))}">.*</button>`
      + `</div>`
      + `<input class="re-input re-mod-in re-mod-rep" data-f="replace" placeholder="${esc(QI18N.t('re.replace_with_ph'))}" value="${esc(m.replace || '')}" spellcheck="false">`
      + `</div>`
      + `</div>`
      + `<div class="re-mod-err" hidden></div>`
      + `</div>`;
  }
  let fieldsHTML = '';
  if(act === 'set'){
    const kPh = isQuery ? QI18N.t('re.param_eg_ph') : QI18N.t('re.hdr_eg_ph');
    const vPh = QI18N.t('re.target_val_ph');
    fieldsHTML = `<input class="re-input re-mod-in re-mod-k" data-f="key" placeholder="${kPh}" value="${esc(m.key || '')}" spellcheck="false">`
      + `<input class="re-input re-mod-in re-mod-v" data-f="value" placeholder="${vPh}" value="${esc(m.value || '')}" spellcheck="false">`;
  } else {
    const kPh = isQuery ? QI18N.t('re.del_param_ph') : QI18N.t('re.del_hdr_ph');
    fieldsHTML = `<input class="re-input re-mod-in re-mod-k" data-f="key" placeholder="${kPh}" value="${esc(m.key || '')}" spellcheck="false">`
      + `<input class="re-input re-mod-in re-mod-v" data-f="value" placeholder="${esc(QI18N.t('re.cond_val_ph'))}" value="${esc(m.value || '')}" spellcheck="false">`;
  }
  return `<div class="re-mod-row${m.enabled === false ? ' off' : ''}" data-gi="${gi}" data-scope="${m.scope}" draggable="${isFiltered ? 'false' : 'true'}">`
    + `<div class="re-mod-kv-main">`
    + `<span class="re-mod-grip${isFiltered ? ' disabled' : ''}" title="${gripTip}">⋮⋮</span>`
    + `<input type="checkbox" class="rwchk" data-act="en"${m.enabled === false ? '' : ' checked'} data-tip="${esc(QI18N.t('re.enable_toggle'))}">`
    + `<select data-qsel class="re-type re-mod-act" data-f="action">${acts}</select>`
    + fieldsHTML
    + modRowActionsHTML(posInScope, scopeLen, isFiltered)
    + `</div>`
    + `<div class="re-mod-err" hidden></div>`
    + `</div>`;
}

function renderJsonValCellInnerHTML(m){
  const vt = m.valueType || 'string';
  if(vt === 'boolean'){
    const bv = String(m.value || 'true').toLowerCase() === 'false' ? 'false' : 'true';
    return `<select data-qsel class="re-type re-mod-vbool" data-f="value">`
      + `<option value="true"${bv === 'true' ? ' selected' : ''}>true</option>`
      + `<option value="false"${bv === 'false' ? ' selected' : ''}>false</option></select>`;
  }
  if(vt === 'null'){
    return `<input class="re-input re-mod-in re-mod-vnull" value="null" disabled>`;
  }
  if(vt === 'number'){
    return `<input class="re-input re-mod-in re-mod-v" data-f="value" placeholder="${esc(QI18N.t('re.num_ph'))}" value="${esc(m.value || '')}" spellcheck="false">`;
  }
  if(vt === 'json'){
    return `<div class="re-json-valwrap" data-json-wrap="1">`
      + `<textarea class="re-input re-mod-ta re-mod-v" rows="1" data-f="value" placeholder="${esc(QI18N.t('re.json_eg_ph'))}" spellcheck="false">${esc(m.value || '')}</textarea>`
      + `<div class="re-json-acts">`
      + `<button class="re-json-btn" type="button" data-json-fmt="pretty" data-tip="${esc(QI18N.t('re.fmt_json_tip'))}">${esc(QI18N.t('re.act_format'))}</button>`
      + `<button class="re-json-btn" type="button" data-json-fmt="min" data-tip="${esc(QI18N.t('re.min_json_tip'))}">${esc(QI18N.t('re.act_minify'))}</button>`
      + `</div></div>`
      + `<div class="re-json-err-tip" hidden></div>`;
  }
  return `<textarea class="re-input re-mod-ta re-mod-v" rows="1" data-f="value" placeholder="${esc(QI18N.t('re.target_str_ph'))}" spellcheck="false">${esc(m.value || '')}</textarea>`;
}

function renderBodyModRowHTML(m, gi, posInScope, scopeLen, isFiltered){
  const act = m.action || 'jsonSet';
  const acts = [
    ['jsonSet', QI18N.t('re.act_json_set')],
    ['jsonRemove', QI18N.t('re.act_json_del')],
    ['formSet', QI18N.t('re.act_form_set')],
    ['formReplace', QI18N.t('re.act_form_rep')],
    ['formRemove', QI18N.t('re.act_form_del')],
    ['formJsonSet', QI18N.t('re.act_form_jset')],
    ['formJsonRemove', QI18N.t('re.act_form_jdel')],
    ['textReplace', QI18N.t('re.act_text_rep')],
  ].map(([v, l]) => `<option value="${v}"${act === v ? ' selected' : ''}>${l}</option>`).join('');
  let bodyFields = '';
  let hdField = '';
  let hdExtra = '';
  if(act === 'jsonSet' || act === 'formJsonSet'){
    const isFormJson = act === 'formJsonSet';
    const vt = m.valueType || 'string';
    const vtOpts = [['string', QI18N.t('re.vt_string')], ['number', QI18N.t('re.vt_number')], ['boolean', QI18N.t('re.vt_boolean')], ['null', 'null'], ['json', 'JSON']]
      .map(([v, l]) => `<option value="${v}"${vt === v ? ' selected' : ''}>${l}</option>`).join('');
    const cmOn = m.createMissing !== false;
    hdExtra = `<label class="re-mod-cm-inline" data-tip="${esc(QI18N.t('re.auto_add_tip'))}"><input type="checkbox" data-act="cm"${cmOn ? ' checked' : ''}>${esc(QI18N.t('re.auto_add'))}</label>`;
    if(isFormJson){
      hdField = `<div class="re-mod-hd-field"><span class="re-mod-hd-flbl">${esc(QI18N.t('re.form_field'))}</span>`
        + `<input class="re-input re-mod-in re-mod-field" data-f="field" placeholder="${esc(QI18N.t('re.eg_data'))}" value="${esc(m.field || '')}" spellcheck="false"></div>`;
    }
    const pathPh = isFormJson ? QI18N.t('re.jpath_form_ph') : QI18N.t('re.jpath_ph');
    bodyFields = `<div class="re-mod-bgrid">`
      + jsonPathInputHTML({ dataF: 'key', value: m.key || '', placeholder: pathPh, wrapClass: 're-mod-path' })
      + `<select data-qsel class="re-type re-mod-vt" data-f="valueType">${vtOpts}</select>`
      + `<div class="re-mod-valcell" data-valcell="1">${renderJsonValCellInnerHTML(m)}</div>`
      + `</div>`;
  } else if(act === 'jsonRemove'){
    bodyFields = `<div class="re-mod-bgrid">`
      + jsonPathInputHTML({
          dataF: 'key',
          value: m.key || '',
          placeholder: QI18N.t('re.del_jpath_ph'),
          wrapClass: 're-mod-path-full re-mod-span-all',
        })
      + `</div>`;
  } else if(act === 'formJsonRemove'){
    hdField = `<div class="re-mod-hd-field"><span class="re-mod-hd-flbl">${esc(QI18N.t('re.form_field'))}</span>`
      + `<input class="re-input re-mod-in re-mod-field" data-f="field" placeholder="${esc(QI18N.t('re.eg_data'))}" value="${esc(m.field || '')}" spellcheck="false"></div>`;
    bodyFields = `<div class="re-mod-bgrid">`
      + jsonPathInputHTML({
          dataF: 'key',
          value: m.key || '',
          placeholder: QI18N.t('re.del_fjpath_ph'),
          wrapClass: 're-mod-path-full re-mod-span-all',
        })
      + `</div>`;
  } else if(act === 'formSet'){
    bodyFields = `<div class="re-mod-bgrid-2">`
      + `<input class="re-input re-mod-in re-mod-k" data-f="key" placeholder="${esc(QI18N.t('re.val_fill_fkey'))}" value="${esc(m.key || '')}" spellcheck="false">`
      + `<textarea class="re-input re-mod-ta re-mod-v" rows="1" data-f="value" placeholder="${esc(QI18N.t('re.form_val_ph'))}" spellcheck="false">${esc(m.value || '')}</textarea>`
      + `</div>`;
  } else if(act === 'formReplace'){
    hdField = `<div class="re-mod-hd-field"><span class="re-mod-hd-flbl">${esc(QI18N.t('re.form_field'))}</span>`
      + `<input class="re-input re-mod-in re-mod-field" data-f="key" placeholder="${esc(QI18N.t('re.empty_all_fields'))}" value="${esc(m.key || '')}" spellcheck="false"></div>`;
    bodyFields = `<div class="re-mod-kv-repgrid">`
      + `<div class="re-mod-patwrap">`
      + `<input class="re-input re-mod-in" data-f="pattern" placeholder="${esc(QI18N.t('re.match_pat_ph'))}" value="${esc(m.pattern || '')}" spellcheck="false">`
      + `<button class="re-mod-flag${m.caseSensitive ? ' on' : ''}" type="button" data-act="cs" data-tip="${esc(QI18N.t('common.case_sensitive'))}">Aa</button>`
      + `<button class="re-mod-flag${m.regex ? ' on' : ''}" type="button" data-act="rx" data-tip="${esc(QI18N.t('common.regex'))}">.*</button>`
      + `</div>`
      + `<input class="re-input re-mod-in re-mod-rep" data-f="replace" placeholder="${esc(QI18N.t('re.replace_with_ph'))}" value="${esc(m.replace || '')}" spellcheck="false">`
      + `</div>`;
  } else if(act === 'formRemove'){
    bodyFields = `<div class="re-mod-bgrid-2">`
      + `<input class="re-input re-mod-in re-mod-k" data-f="key" placeholder="${esc(QI18N.t('re.del_form_key_ph'))}" value="${esc(m.key || '')}" spellcheck="false">`
      + `<input class="re-input re-mod-in re-mod-v" data-f="value" placeholder="${esc(QI18N.t('re.cond_val_ph'))}" value="${esc(m.value || '')}" spellcheck="false">`
      + `</div>`;
  } else {
    bodyFields = `<div class="re-mod-tgrid">`
      + `<div class="re-mod-tcol">`
      + `<div class="re-mod-tlbl"><span>${esc(QI18N.t('re.find_lbl'))}</span>`
      + `<div class="re-mod-tflags">`
      + `<button class="re-mod-flag sm${m.caseSensitive ? ' on' : ''}" type="button" data-act="cs" data-tip="${esc(QI18N.t('common.case_sensitive'))}">Aa</button>`
      + `<button class="re-mod-flag sm${m.regex ? ' on' : ''}" type="button" data-act="rx" data-tip="${esc(QI18N.t('common.regex'))}">.*</button>`
      + `</div></div>`
      + `<textarea class="re-input re-mod-ta" rows="2" data-f="pattern" placeholder="${esc(QI18N.t('re.find_ta_ph'))}" spellcheck="false">${esc(m.pattern || '')}</textarea>`
      + `</div>`
      + `<div class="re-mod-tcol">`
      + `<div class="re-mod-tlbl"><span>${esc(QI18N.t('re.rep_with_lbl'))}</span><span class="re-mod-thint">${esc(QI18N.t('re.group_hint'))}</span></div>`
      + `<textarea class="re-input re-mod-ta" rows="2" data-f="replace" placeholder="${esc(QI18N.t('re.rep_ta_ph'))}" spellcheck="false">${esc(m.replace || '')}</textarea>`
      + `</div>`
      + `</div>`;
  }
  const gripTip = isFiltered ? QI18N.t('re.filt_no_drag') : QI18N.t('re.drag_reorder');
  return `<div class="re-mod-row re-mod-body-card${m.enabled === false ? ' off' : ''}" data-gi="${gi}" data-scope="body" draggable="${isFiltered ? 'false' : 'true'}">`
    + `<div class="re-mod-main re-mod-card-hd">`
    + `<span class="re-mod-grip${isFiltered ? ' disabled' : ''}" title="${gripTip}">⋮⋮</span>`
    + `<input type="checkbox" class="rwchk" data-act="en"${m.enabled === false ? '' : ' checked'} data-tip="${esc(QI18N.t('re.enable_toggle'))}">`
    + `<select data-qsel class="re-type re-mod-act-body" data-f="action">${acts}</select>`
    + hdField
    + `<span class="spacer"></span>`
    + hdExtra
    + modRowActionsHTML(posInScope, scopeLen, isFiltered)
    + `</div>`
    + bodyFields
    + `<div class="re-mod-err" hidden></div>`
    + `</div>`;
}

function modOpMatchesFilter(m, kw){
  const q = String(kw || '').trim().toLowerCase();
  if(!q) return true;
  const hay = [
    m.field, m.key, m.value, m.pattern, m.replace, m.action, m.valueType, modOpSummary(m),
  ].map(x => String(x || '')).join(' ').toLowerCase();
  return hay.includes(q);
}

function collectScopedMods(scope){
  const mods = reDraft.mods || [];
  const all = [];
  for(let i = 0; i < mods.length; i++){
    if(mods[i] && mods[i].scope === scope) all.push({ op: mods[i], gi: i });
  }
  const kw = String(_reModFilter[scope] || '').trim();
  const visible = kw ? all.filter(it => modOpMatchesFilter(it.op, kw)) : all;
  return { all, visible, kw, isFiltered: kw.length > 0 };
}

function renderModListInnerHTML(scope, state){
  const { all, visible, kw, isFiltered } = state || collectScopedMods(scope);
  const sideLabel = reType === 'modifyRequest' ? QI18N.t('col.req') : QI18N.t('col.resp');
  const title = scope === 'query' ? QI18N.t('re.url_query') : (scope === 'header' ? QI18N.t('re.part_hdr', { side: sideLabel }) : QI18N.t('re.part_body', { side: sideLabel }));
  if(visible.length){
    return visible.map((item, idx) =>
      scope === 'body'
        ? renderBodyModRowHTML(item.op, item.gi, idx, visible.length, isFiltered)
        : renderKVModRowHTML(item.op, item.gi, idx, visible.length, isFiltered)
    ).join('');
  }
  if(isFiltered && all.length){
    return `<div class="re-off re-mod-empty">`
      + `<div class="re-off-t">${esc(QI18N.t('re.no_match_mod', { kw: kw }))}</div>`
      + `<div class="re-mod-empty-acts"><button class="btn sm" type="button" id="reModClearFilter">${esc(QI18N.t('ms.clear_filter'))}</button></div>`
      + `</div>`;
  }
  const emptyHint = scope === 'body'
    ? QI18N.t('re.empty_body_mod')
    : QI18N.t('re.empty_side_mod', { title: title });
  return `<div class="re-off re-mod-empty">`
    + `${qSvg('ic_page_empty2', 're-off-ico', 'width="46" height="46" aria-hidden="true"')}`
    + `<div class="re-off-t">${emptyHint}</div>`
    + `</div>`;
}

function modColHeadHTML(scope, hasVisible){
  if(scope === 'body') return '';
  const nameLbl = scope === 'query' ? QI18N.t('fa.tab_query') : 'Header';
  return `<div class="re-mod-colhead is-kv" id="reModColHead"${hasVisible ? '' : ' hidden'}>`
    + `<span></span><span></span><span>${esc(QI18N.t('re.col_action'))}</span><span>${esc(nameLbl)}</span><span>${esc(QI18N.t('re.col_val_rep'))}</span><span class="re-mod-colhead-op">${esc(QI18N.t('col.ops'))}</span>`
    + `</div>`;
}

function syncModFilterControls(scope, state){
  const st = state || collectScopedMods(scope);
  const stat = $('#reModFilterStat');
  const enBtn = $('#reModEnableAll');
  const disBtn = $('#reModDisableAll');
  const head = $('#reModColHead');
  const total = st.all.length;
  const vis = st.visible.length;
  const enVis = st.visible.filter(it => it.op.enabled !== false).length;
  const disVis = vis - enVis;
  if(stat){
    if(st.isFiltered){
      stat.textContent = QI18N.t('re.stat_matched', { vis: vis, total: total });
    } else if(total > 0){
      stat.textContent = QI18N.t('re.stat_total', { total: total, en: enVis });
    } else {
      stat.textContent = QI18N.t('re.stat_zero');
    }
  }
  if(head) head.hidden = vis === 0;
  if(enBtn){
    enBtn.textContent = st.isFiltered ? QI18N.t('re.en_matched', { n: vis }) : QI18N.t('re.en_all');
    if(typeof setBtnDisabled === 'function'){
      setBtnDisabled(enBtn, vis === 0 || disVis === 0, vis === 0 ? QI18N.t('re.no_en_items') : QI18N.t('re.all_already_en'));
    } else {
      enBtn.disabled = vis === 0 || disVis === 0;
    }
  }
  if(disBtn){
    disBtn.textContent = st.isFiltered ? QI18N.t('re.dis_matched', { n: vis }) : QI18N.t('re.dis_all');
    if(typeof setBtnDisabled === 'function'){
      setBtnDisabled(disBtn, vis === 0 || enVis === 0, vis === 0 ? QI18N.t('re.no_dis_items') : QI18N.t('re.all_already_dis'));
    } else {
      disBtn.disabled = vis === 0 || enVis === 0;
    }
  }
}

function reModifyPaneHTML(scope){
  const st = collectScopedMods(scope);
  const sideLabel = reType === 'modifyRequest' ? QI18N.t('col.req') : QI18N.t('col.resp');
  let helpEl = '', addBtns = '';
  if(scope === 'query'){
    helpEl = `<span class="re-mod-help" data-tip="${esc(QI18N.t('re.help_query'))}" tabindex="0">?</span>`;
    addBtns = `<button class="btn sm" type="button" id="reModAddRow">${esc(QI18N.t('re.add_param'))}</button>`;
  } else if(scope === 'header'){
    helpEl = `<span class="re-mod-help" data-tip="${esc(QI18N.t('re.help_hdr'))}" tabindex="0">?</span>`;
    addBtns = `<button class="btn sm" type="button" id="reModAddRow">${esc(QI18N.t('re.add_side_hdr', { side: sideLabel }))}</button>`;
  } else {
    helpEl = `<span class="re-mod-help" data-tip="${esc(QI18N.t('re.help_body'))}" tabindex="0">?</span>`;
    addBtns = `<button class="btn sm" type="button" id="reModAddJson">${esc(QI18N.t('re.add_json_field'))}</button>`
      + `<button class="btn sm" type="button" id="reModAddForm">${esc(QI18N.t('re.add_form_field'))}</button>`
      + `<button class="btn sm" type="button" id="reModAddText">${esc(QI18N.t('re.add_text_rep'))}</button>`;
  }
  const kwVal = String(_reModFilter[scope] || '');
  const listHTML = renderModListInnerHTML(scope, st);
  return `<div class="re-toolbar re-toolbar-mb re-mod-toolbar">`
    + `<button class="btn sm re-dyn-btn" id="reModAssistBtn" type="button" data-tip="${esc(QI18N.t('re.mod_assist_tip'))}">${esc(QI18N.t('re.mod_assist'))}</button>`
    + helpEl
    + `<div class="spacer"></div>`
    + `<div class="re-mod-hd-acts">${addBtns}</div>`
    + `<button class="re-link" data-disable="${scope}" data-tip="${esc(QI18N.t('re.disable_mod_tip'))}">${esc(QI18N.t('rl.stop'))}</button>`
    + `</div>`
    + `<div class="re-mod-filterbar">`
    + `<div class="re-mod-search-wrap"><input data-qsearch class="re-input re-mod-search" id="reModSearch" placeholder="${esc(QI18N.t('re.search_mod_ph'))}" value="${esc(kwVal)}" spellcheck="false"></div>`
    + `<span class="re-mod-fstat" id="reModFilterStat"></span>`
    + `<div class="spacer"></div>`
    + `<div class="re-mod-batch-acts">`
    + `<button class="btn sm" type="button" id="reModEnableAll" data-tip="${esc(QI18N.t('re.en_all_tip'))}">${esc(QI18N.t('re.en_all'))}</button>`
    + `<button class="btn sm" type="button" id="reModDisableAll" data-tip="${esc(QI18N.t('re.dis_all_tip'))}">${esc(QI18N.t('re.dis_all'))}</button>`
    + `</div>`
    + `</div>`
    + modColHeadHTML(scope, st.visible.length > 0)
    + `<div class="re-mods" id="reModsList" data-scope="${scope}">${listHTML}</div>`;
}

function bindModifyPane(scope){
  const pane = $('#rePane');
  if(pane && typeof QSEARCH !== 'undefined' && QSEARCH.mount){
    pane.querySelectorAll('input[data-qsearch]').forEach(QSEARCH.mount);
  }
  const en = document.querySelector('#rePane .re-link[data-enable]');
  if(en) en.onclick = () => { setRePartOn(en.dataset.enable, true); renderRePane(); notifyModChanged(); };
  const dis = document.querySelector('#rePane .re-link[data-disable]');
  if(dis) dis.onclick = () => { setRePartOn(dis.dataset.disable, false); renderRePane(); notifyModChanged(); };
  const maBtn = $('#reModAssistBtn');
  if(maBtn) maBtn.onclick = () => { if(typeof openModifyAssist === 'function') openModifyAssist(); };

  const list = $('#reModsList');
  if(!list) return;

  let dragGi = -1;
  const scopedIndices = () => {
    const arr = [];
    (reDraft.mods || []).forEach((m, i) => { if(m && m.scope === scope) arr.push(i); });
    return arr;
  };

  const restoreListScroll = (savedScroll) => {
    list.scrollTop = savedScroll;
    requestAnimationFrame(() => { list.scrollTop = savedScroll; });
  };

  const refreshModListOnly = (opts) => {
    opts = opts || {};
    const savedScroll = list.scrollTop;
    const st = collectScopedMods(scope);
    list.innerHTML = renderModListInnerHTML(scope, st);
    if(typeof qsEnhance === 'function') qsEnhance(list);
    bindAllModRows();
    syncModFilterControls(scope, st);
    const clr = $('#reModClearFilter');
    if(clr) clr.onclick = clearSearchFilter;
    if(!opts.skipScrollRestore) restoreListScroll(savedScroll);
  };

  const clearSearchFilter = () => {
    _reModFilter[scope] = '';
    const inp = $('#reModSearch');
    if(inp){
      inp.value = '';
      if(typeof QSEARCH !== 'undefined' && QSEARCH.refresh) QSEARCH.refresh(inp);
    }
    refreshModListOnly({ skipScrollRestore: true });
    list.scrollTop = 0;
  };

  const swapByGlobal = (giA, giB) => {
    if(giA < 0 || giB < 0 || giA === giB) return;
    const tmp = reDraft.mods[giA];
    reDraft.mods[giA] = reDraft.mods[giB];
    reDraft.mods[giB] = tmp;
    refreshModListOnly();
    notifyModChanged();
  };

  const bindValueControl = (rowEl, op, clearErr) => {
    const valCell = rowEl.querySelector('[data-valcell="1"]');
    if(!valCell) return;
    valCell.querySelectorAll('textarea.re-mod-ta').forEach(ta => {
      autoResizeModTa(ta);
      ta.addEventListener('input', () => autoResizeModTa(ta));
    });
    valCell.querySelectorAll('[data-f="value"]').forEach(ctrl => {
      const ev = ctrl.tagName === 'SELECT' ? 'change' : 'input';
      ctrl.addEventListener(ev, () => {
        clearErr();
        op.value = ctrl.value;
        notifyModChanged();
      });
    });
    const jwrap = valCell.querySelector('[data-json-wrap="1"]');
    if(jwrap){
      bindJsonValWidget(jwrap, {
        onValue: (next) => {
          clearErr();
          op.value = next;
          notifyModChanged();
        },
      });
    }
  };

  const replaceSingleRowInPlace = (rowEl, gi) => {
    const savedScroll = list.scrollTop;
    const st = collectScopedMods(scope);
    const idx = st.visible.findIndex(it => it.gi === gi);
    if(idx < 0){
      refreshModListOnly();
      return;
    }
    const item = st.visible[idx];
    const tmp = document.createElement('div');
    tmp.innerHTML = scope === 'body'
      ? renderBodyModRowHTML(item.op, item.gi, idx, st.visible.length, st.isFiltered)
      : renderKVModRowHTML(item.op, item.gi, idx, st.visible.length, st.isFiltered);
    const nextRow = tmp.firstElementChild;
    if(!nextRow){
      refreshModListOnly();
      return;
    }
    rowEl.replaceWith(nextRow);
    if(typeof qsEnhance === 'function') qsEnhance(nextRow);
    bindSingleModRow(nextRow);
    syncModFilterControls(scope, st);
    restoreListScroll(savedScroll);
  };

  const bindSingleModRow = (rowEl) => {
    const gi = +rowEl.dataset.gi;
    const op = reDraft.mods[gi];
    if(!op) return;

    const clearErr = () => {
      rowEl.classList.remove('invalid');
      const errEl = rowEl.querySelector('.re-mod-err');
      if(errEl){ errEl.textContent = ''; errEl.hidden = true; }
    };

    bindJsonPathInputs(rowEl);

    rowEl.querySelectorAll('textarea.re-mod-ta').forEach(ta => {
      if(ta.closest('[data-valcell="1"]')) return;
      autoResizeModTa(ta);
      ta.addEventListener('input', () => autoResizeModTa(ta));
    });

    bindValueControl(rowEl, op, clearErr);

    rowEl.querySelectorAll('[data-f]').forEach(ctrl => {
      const f = ctrl.dataset.f;
      if(f === 'value' && ctrl.closest('[data-valcell="1"]')) return;
      const ev = ctrl.tagName === 'SELECT' ? 'change' : 'input';
      ctrl.addEventListener(ev, () => {
        clearErr();
        const prev = op[f];
        op[f] = ctrl.value;
        if(f === 'valueType'){
          if(op.valueType === 'boolean' && op.value !== 'true' && op.value !== 'false'){
            op.value = 'true';
          }
          if(prev !== op.valueType){
            const valCell = rowEl.querySelector('[data-valcell="1"]');
            if(valCell){
              const savedScroll = list.scrollTop;
              valCell.innerHTML = renderJsonValCellInnerHTML(op);
              if(typeof qsEnhance === 'function') qsEnhance(valCell);
              bindValueControl(rowEl, op, clearErr);
              restoreListScroll(savedScroll);
            } else {
              replaceSingleRowInPlace(rowEl, gi);
            }
            notifyModChanged();
            return;
          }
        }
        if(f === 'action' && prev !== op.action){
          replaceSingleRowInPlace(rowEl, gi);
          notifyModChanged();
          return;
        }
        notifyModChanged();
      });
    });

    const enChk = rowEl.querySelector('[data-act="en"]');
    if(enChk) enChk.onchange = () => {
      op.enabled = enChk.checked;
      rowEl.classList.toggle('off', !enChk.checked);
      syncModFilterControls(scope);
      notifyModChanged();
    };
    const cm = rowEl.querySelector('[data-act="cm"]');
    if(cm) cm.onchange = () => {
      op.createMissing = cm.checked;
      notifyModChanged();
    };
    const cs = rowEl.querySelector('[data-act="cs"]');
    if(cs) cs.onclick = () => {
      op.caseSensitive = !op.caseSensitive;
      cs.classList.toggle('on', op.caseSensitive);
      notifyModChanged();
    };
    const rx = rowEl.querySelector('[data-act="rx"]');
    if(rx) rx.onclick = () => {
      op.regex = !op.regex;
      rx.classList.toggle('on', op.regex);
      notifyModChanged();
    };
    const up = rowEl.querySelector('[data-act="up"]');
    if(up) up.onclick = () => {
      if(String(_reModFilter[scope] || '').trim()) return;
      const idxs = scopedIndices();
      const p = idxs.indexOf(gi);
      if(p > 0) swapByGlobal(gi, idxs[p - 1]);
    };
    const dn = rowEl.querySelector('[data-act="down"]');
    if(dn) dn.onclick = () => {
      if(String(_reModFilter[scope] || '').trim()) return;
      const idxs = scopedIndices();
      const p = idxs.indexOf(gi);
      if(p >= 0 && p < idxs.length - 1) swapByGlobal(gi, idxs[p + 1]);
    };
    const dup = rowEl.querySelector('[data-act="dup"]');
    if(dup) dup.onclick = () => {
      const cp = Object.assign({}, op);
      reDraft.mods.splice(gi + 1, 0, cp);
      refreshModListOnly();
      notifyModChanged();
    };
    const del = rowEl.querySelector('[data-act="del"]');
    if(del) del.onclick = () => {
      reDraft.mods.splice(gi, 1);
      refreshModListOnly();
      notifyModChanged();
    };

    // HTML5 拖拽同部位调序（仅允许按住左侧 ⋮⋮ 把手触发；筛选中禁止拖拽避免跨隐藏项乱序）
    let dragFromGrip = false;
    const grip = rowEl.querySelector('.re-mod-grip');
    if(grip){
      grip.addEventListener('pointerdown', () => {
        if(String(_reModFilter[scope] || '').trim()) return;
        dragFromGrip = true;
      });
    }
    const resetGrip = () => { dragFromGrip = false; };
    rowEl.addEventListener('pointerup', resetGrip);
    rowEl.addEventListener('pointercancel', resetGrip);
    rowEl.addEventListener('dragstart', (e) => {
      if(!dragFromGrip || e.defaultPrevented || String(_reModFilter[scope] || '').trim()){
        e.preventDefault();
        dragFromGrip = false;
        return;
      }
      dragGi = gi;
      rowEl.classList.add('dragging');
      try{ e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', String(gi)); }catch(err){}
    });
    rowEl.addEventListener('dragend', () => {
      dragFromGrip = false;
      dragGi = -1;
      list.querySelectorAll('.re-mod-row').forEach(r => r.classList.remove('dragging', 'drag-over'));
    });
    rowEl.addEventListener('dragover', (e) => {
      if(dragGi < 0 || dragGi === gi) return;
      e.preventDefault();
      try{ if(e.dataTransfer) e.dataTransfer.dropEffect = 'move'; }catch(err){}
      rowEl.classList.add('drag-over');
    });
    rowEl.addEventListener('dragleave', () => {
      rowEl.classList.remove('drag-over');
    });
    rowEl.addEventListener('drop', (e) => {
      e.preventDefault();
      dragFromGrip = false;
      rowEl.classList.remove('drag-over');
      if(dragGi < 0 || dragGi === gi) return;
      const item = reDraft.mods.splice(dragGi, 1)[0];
      const targetIdx = dragGi < gi ? gi - 1 : gi;
      reDraft.mods.splice(targetIdx, 0, item);
      dragGi = -1;
      refreshModListOnly();
      notifyModChanged();
    });
  };

  const bindAllModRows = () => {
    list.querySelectorAll('.re-mod-row').forEach(bindSingleModRow);
  };

  const addAndRender = (action) => {
    if(!Array.isArray(reDraft.mods)) reDraft.mods = [];
    reDraft.mods.push(createBlankModOp(scope, action));
    if(String(_reModFilter[scope] || '').trim()){
      _reModFilter[scope] = '';
      const sin = $('#reModSearch');
      if(sin){
        sin.value = '';
        if(typeof QSEARCH !== 'undefined' && QSEARCH.refresh) QSEARCH.refresh(sin);
      }
      toast(QI18N.t('re.cleared_added'));
    }
    refreshModListOnly({ skipScrollRestore: true });
    notifyModChanged();
    const rows = list.querySelectorAll('.re-mod-row');
    const last = rows[rows.length - 1];
    if(last){
      last.scrollIntoView({ block: 'nearest' });
      const inp = last.querySelector('input.re-mod-in, textarea.re-mod-ta');
      if(inp) inp.focus();
    }
  };
  const bAdd = $('#reModAddRow'); if(bAdd) bAdd.onclick = () => addAndRender('set');
  const bJson = $('#reModAddJson'); if(bJson) bJson.onclick = () => addAndRender('jsonSet');
  const bForm = $('#reModAddForm'); if(bForm) bForm.onclick = () => addAndRender('formSet');
  const bText = $('#reModAddText'); if(bText) bText.onclick = () => addAndRender('textReplace');

  const searchIn = $('#reModSearch');
  if(searchIn){
    let ft = 0;
    searchIn.addEventListener('input', () => {
      _reModFilter[scope] = searchIn.value;
      clearTimeout(ft);
      ft = setTimeout(() => refreshModListOnly({ skipScrollRestore: true }), 80);
    });
    if(window.LAYER && LAYER.regEsc){
      LAYER.regEsc({
        id: 'reModSearchClear',
        priority: 95,
        isOpen: () => document.activeElement === searchIn && !!searchIn.value,
        onEscape: () => { clearSearchFilter(); },
      });
    }
  }

  const batchToggle = (enable) => {
    const st = collectScopedMods(scope);
    let changed = 0;
    st.visible.forEach(it => {
      const cur = it.op.enabled !== false;
      if(cur !== enable){
        it.op.enabled = enable;
        changed++;
      }
    });
    if(!changed) return;
    refreshModListOnly();
    notifyModChanged();
    toast(QI18N.t('re.toggled_n', { act: enable ? QI18N.t('rl.enable') : QI18N.t('rl.stop'), n: changed, kind: st.isFiltered ? QI18N.t('re.matched_mods') : QI18N.t('re.mods_word') }));
  };
  const enAllBtn = $('#reModEnableAll');
  if(enAllBtn) enAllBtn.onclick = () => batchToggle(true);
  const disAllBtn = $('#reModDisableAll');
  if(disAllBtn) disAllBtn.onclick = () => batchToggle(false);

  bindAllModRows();
  syncModFilterControls(scope);
  const clr = $('#reModClearFilter');
  if(clr) clr.onclick = clearSearchFilter;
}

// 状态高亮只在「响应行」页签内切换
function markStatusOn(el){
  document.querySelectorAll('#rePane .re-status-item, #rePane .re-custom')
    .forEach(x=>x.classList.remove('on'));
  if(el) el.classList.add('on');
}

function bindRePane(){
  // 「启用 / 停用」开关（每页签一个，先绑了两者都直接重绘）
  const en = document.querySelector('#rePane .re-link[data-enable]');
  if(en) en.onclick = ()=>{ setRePartOn(en.dataset.enable, true); renderRePane(); };
  const dis = document.querySelector('#rePane .re-link[data-disable]');
  if(dis) dis.onclick = ()=>{ setRePartOn(dis.dataset.disable, false); renderRePane(); };

  const t = currentEditorTarget();
  // ：面板每次重建 ⇒ 重新观察当前存在的编辑器，尺寸就绪/变化时重算行号
  {
    const ro = ensureGutterResizeObserver();
    ro.disconnect();
    ['#reBodyVal', '#reReqPath'].forEach(sel => { const el = $(sel); if(el) ro.observe(el); });
  }
  if(t === 'url'){
    document.querySelectorAll('#rePane input[name=reSt]').forEach(r=>{
      r.onchange = ()=>{
        const box = r.closest('.re-status-item') || r.closest('.re-custom');
        if(r.value === '__custom'){
          const ci = $('#reCustomStatus');
          reDraft.status = String((ci && ci.value) || '').replace(/[^0-9]/g,'');
          if(ci){ ci.value = reDraft.status; ci.focus(); }
        } else {
          reDraft.status = r.value;
        }
        markStatusOn(box);
        updateReDots();
      };
    });
    const ci = $('#reCustomStatus');
    if(ci){
      ci.oninput = ()=>{
        reDraft.status = ci.value.replace(/[^0-9]/g,'');
        if(ci.value !== reDraft.status) ci.value = reDraft.status;
        const r = document.querySelector('#rePane input[value="__custom"]');
        if(r && !r.checked) r.checked = true;
        markStatusOn(ci.closest('.re-custom'));
        updateReDots();
      };
    }
    return;
  }
  if(t === 'header'){
    const side = reSideLabel();
    const form = $('#reHdrForm');
    const bindHdrRows = () => {
      if(!form) return;
      const rows = ensureReHdrRows();
      form.querySelectorAll('.re-hdr-row').forEach(rowEl => {
        const idx = +rowEl.dataset.hi;
        const row = rows[idx];
        if(!row) return;
        rowEl.querySelectorAll('[data-hf]').forEach(inp => {
          inp.oninput = () => {
            row[inp.dataset.hf] = inp.value;
            syncReHdrDraft();
          };
        });
        const del = rowEl.querySelector('[data-hact="del"]');
        if(del) del.onclick = () => {
          rows.splice(idx, 1);
          syncReHdrDraft();
          if(rows.length === 0){
            form.innerHTML = `<div class="re-hdr-empty">${esc(QI18N.t('re.hdr_empty', { side: side }))}</div>`;
          } else {
            form.innerHTML = rows.map((r, i) => reHdrRowHTML(r, i)).join('');
            bindHdrRows();
          }
        };
      });
    };
    bindHdrRows();

    const btnAdd = $('#reHdrAdd');
    if(btnAdd) btnAdd.onclick = () => {
      const rows = ensureReHdrRows();
      rows.push({ name: '', value: '' });
      if(form){
        form.innerHTML = rows.map((r, i) => reHdrRowHTML(r, i)).join('');
        bindHdrRows();
        const all = form.querySelectorAll('.re-hdr-row');
        const last = all[all.length - 1];
        if(last){
          last.scrollIntoView({ block: 'nearest' });
          const inp = last.querySelector('[data-hf="name"]');
          if(inp) inp.focus();
        }
      }
    };

    const btnPaste = $('#reHdrPaste');
    if(btnPaste) btnPaste.onclick = async () => {
      let clip = '';
      try{
        if(!navigator.clipboard || typeof navigator.clipboard.readText !== 'function'){
          toast(QI18N.t('re.clip_unavail'));
          return;
        }
        clip = await navigator.clipboard.readText();
      }catch(e){
        toast(QI18N.t('re.clip_perm_err'));
        return;
      }
      const parsed = parseClipboardHeaders(clip);
      if(!parsed.length){
        toast(QI18N.t('re.no_valid_hdr_clip'));
        return;
      }
      const rows = ensureReHdrRows();
      if(rows.length === 1 && !String(rows[0].name || '').trim() && !String(rows[0].value || '').trim()){
        rows.splice(0, 1);
      }
      parsed.forEach(item => rows.push(item));
      syncReHdrDraft();
      if(form){
        form.innerHTML = rows.map((r, i) => reHdrRowHTML(r, i)).join('');
        bindHdrRows();
        const all = form.querySelectorAll('.re-hdr-row');
        const last = all[all.length - 1];
        if(last) last.scrollIntoView({ block: 'nearest' });
      }
      toast(QI18N.t('re.pasted_n_hdr', { n: parsed.length, side: side }));
    };

    const btnCopy = $('#reHdrCopy');
    if(btnCopy) btnCopy.onclick = async () => {
      const rows = ensureReHdrRows();
      const nonEmpty = rows.filter(r => r && String(r.name || '').trim() !== '');
      if(!nonEmpty.length){
        toast(QI18N.t('re.no_hdr_copy', { side: side }));
        return;
      }
      const text = serializeHeaderRows(nonEmpty);
      try{
        await copyPlainText(text);
        toast(QI18N.t('re.copied_n_hdr', { n: nonEmpty.length, side: side }));
      }catch(e){
        toast(QI18N.t('common.copy_failed'));
      }
    };
    return;
  }
  const sel = $('#reBodyType');
  const dynBtn = $('#reDynAssistBtn');
  if(dynBtn){
    dynBtn.hidden = !(sel && sel.value === 'dynamic');
    dynBtn.onclick = () => { if(typeof openDynamicAssist === 'function') openDynamicAssist(); };
  }
  if(sel) sel.onchange = ()=>{
    reDraft.bodyType = sel.value;
    if(dynBtn) dynBtn.hidden = (sel.value !== 'dynamic');
    // 类型改了要重配语言：选 json/xml 立刻上色，不用等下一次输入
    try{ if(window.EDX && EDX.setLang) EDX.setLang($('#reBodyVal')); }catch(e){}
  };
  const ta = $('#reBodyVal'), g = $('#reBodyGutter');
  if(ta){
    const hl = $('#reBodyHL'), hlWrap = $('#reBodyHLWrap');
    ta.oninput = ()=>{ reDraft.body = ta.value; syncGutter(ta, g); paintReBodyHL(); };
    let _hlRaf = 0;
    ta.onscroll = ()=>{
      if(g) g.scrollTop = ta.scrollTop;
      // 配色层与输入层同步滚动（两层内容完全一致，位置才对得上）
      if(hl){ hl.scrollTop = ta.scrollTop; hl.scrollLeft = ta.scrollLeft; }
      // 大正文：滚到新窗口才重绘（rAF 合并，避免每个 scroll 事件都分词）
      if(hl && String(ta.value || '').length > QHL_WINDOW_MAX && !_hlRaf){
        _hlRaf = requestAnimationFrame(()=>{ _hlRaf = 0; paintReBodyHL(); });
      }
    };
    syncGutter(ta, g);
    paintReBodyHL();
    const wb = $('#reBodyWrap');
    if(wb) wb.onclick = ()=>{
      const anchor = captureScrollAnchor(ta);          // 切换前先记住视口位置
      state.reBodyWrap = !(state.reBodyWrap !== false);
      if(hlWrap) hlWrap.classList.toggle('wrap', state.reBodyWrap);
      if(window.EDX && ta) EDX.setWrap(ta, state.reBodyWrap);
      wb.classList.toggle('off', !state.reBodyWrap);
      // （需求）：换行开也保留行号栏（长行续行留空），并**保持视口位置**：
      // 记下「视口顶部是第几行的什么位置」，切完按新排版还原；若已超出底部则自然贴底。
      syncGutter(ta, g);
      restoreScrollAnchor(ta, anchor);
      // 原来的 ta.focus 会把光标滚进视野 ⇒ 用户看到的是「切换后直接跳到底部」
      if(window.EDX) EDX.focus(ta); else ta.focus({ preventScroll: true });
    };
  }
}

// 需求8：把响应体文本画进配色层（与详情页 JSON 视图共用 syntaxLine）。
// 超过 64KB 只做转义、不做词法着色 —— 每次按键都要整段重排，太长的正文会把输入拖卡。
const RE_HL_MAX = 64 * 1024;
function paintReBodyHL(){
  const ta = $('#reBodyVal'), hl = $('#reBodyHL');
  if(!ta || !hl) return;
  if(ta.dataset && ta.dataset.cm === '1') return;   // ：CM6 接管着色
  const src = String(ta.value || '');
  const lang = pickLang('', src, '');
  // ：>64KB 改视口着色（原先整段退化成纯文本 ⇒ 大 JSON 完全没颜色）
  if(!qhlPaintPreWindowed(hl, src, lang, { scrollTop: ta.scrollTop, clientHeight: ta.clientHeight })){
    if(src.length > RE_HL_MAX){ hl.textContent = src; }
    else {
      // ：不再只认 JSON —— 按内容自动判语言（XML/JS/YAML… 同样上色）
      hl.innerHTML = qhlLines(src, lang).join('\n');
    }
  }
  hl.scrollTop = ta.scrollTop;
  hl.scrollLeft = ta.scrollLeft;
}

// ---------- 通用：给裸 textarea 挂一层着色叠层 ----------
// 为什么运行时挂而不是改模板：断点/WS 的编辑器是**动态重建**的，模板里改一次只在首渲染生效。
// 做法：用 computedStyle 把 textarea 的字体/内边距/行高逐字抄到 <pre>，保证光标与文字不错位；
// 外层 wrapper 复制 textarea 的边框/背景/尺寸，textarea 自身变透明只留光标。
// CODE_HL_BOUND / codeHL / codeHLFor 已迁至常驻脚本 child_shared.js。

// ---- 重写类型选择面板 ----
function renderTypeCardHTML(t){
  return `<div class="rt-item" data-type="${t.id}">
    <span class="rt-ico">${t.ico}</span>
    <span class="rt-main">
      <span class="rt-name">${t.name}</span>
      <span class="rt-desc">${t.desc}</span>
    </span>
  </div>`;
}
function openTypePicker(){
  const list = $('#rtList');
  if(REWRITE_EDIT_WIN){
    const replaceIds = ['replaceRequest', 'replaceResponse', 'redirect'];
    const modifyIds = ['modifyRequest', 'modifyResponse'];
    const replaceCards = replaceIds.map(id => RE_TYPES.find(t => t.id === id)).filter(Boolean).map(renderTypeCardHTML).join('');
    const modifyCards = modifyIds.map(id => RE_TYPES.find(t => t.id === id)).filter(Boolean).map(renderTypeCardHTML).join('');
    list.innerHTML = `<div class="rt-win-intro">`
      + `<div class="rt-win-title">${esc(QI18N.t('re.pick_type_title'))}</div>`
      + `<div class="rt-win-sub">${esc(QI18N.t('re.pick_type_sub'))}</div>`
      + `</div>`
      + `<div class="rt-win-group"><div class="rt-win-grp-hd">${esc(QI18N.t('re.grp_replace'))}</div><div class="rt-win-grid cols-3">${replaceCards}</div></div>`
      + `<div class="rt-win-group"><div class="rt-win-grp-hd">${esc(QI18N.t('re.grp_modify'))}</div><div class="rt-win-grid cols-2">${modifyCards}</div></div>`;
  } else {
    list.innerHTML = RE_TYPES.map(renderTypeCardHTML).join('');
  }
  list.querySelectorAll('[data-type]').forEach(el=>{
    el.onclick = ()=>{
      const t = reTypeOf(el.dataset.type);
      closeTypePicker(true);   // 选中类型：保留预置夹
      startNewRule(t.id);
    };
  });
  $('#rtDlg').classList.add('show');
  if(!REWRITE_EDIT_WIN) $('#rtOverlay').classList.add('show');
  // Esc 关闭（捕获阶段，先于编辑窗自己的 Esc 处理）—— ：最内层优先
  if(!window.__rtEscBound){
    window.__rtEscBound = true;
    document.addEventListener('keydown', function(e){
      if(e.key !== 'Escape') return;
      const d = $('#rtDlg');
      if(!d || !d.classList.contains('show')) return;
      e.preventDefault(); e.stopPropagation();
      cancelTypePicker();
    }, true);
  }
}
function closeTypePicker(keepPreset){
  $('#rtDlg').classList.remove('show');
  $('#rtOverlay').classList.remove('show');
  // （批二）：「在此文件夹新建」的预置夹一次性 —— **取消**选类型就清掉；
  // 选中类型时保留（keepPreset），由编辑窗保存时消费掉。
  if(!keepPreset) state.rwNewFolder = '';
}
// 取消选类型（按钮 / Esc）：独立详情窗的「新建」没有可编辑内容 ⇒ 直接关窗，
// 不能留一个空白详情窗。
function cancelTypePicker(){
  closeTypePicker();
  if(REWRITE_EDIT_WIN && !rulesEditorOpen()) doCloseRewriteEdit();
}

// ---- 重写规则编辑窗（独立小窗口：新增与编辑都在这里做，规则列表页不受影响）----
function rulesEditorOpen(){
  const d = $('#reDlg');
  return !!d && d.classList.contains('show');
}
function openRulesEditor(){
  $('#reDlg').classList.add('show');
  $('#reOverlay').classList.add('show');
  const body = $('#reDlg').querySelector('.redlg-body');
  if(body) body.scrollTop = 0;
}
// 关闭（不询问）：调用方负责先做脏确认（见 requestCloseRewriteEdit）。
function closeRulesEditor(){
  $('#reDlg').classList.remove('show');
  $('#reOverlay').classList.remove('show');
  // （批二）：「在此文件夹新建」的预置夹是**一次性**的 —— 取消编辑器也要清，
  // 否则下一次从工具栏新建的规则会静默落进上次那个文件夹。
  state.rwNewFolder = '';
  // （定板）：关闭编辑器 = 本次编辑结束。编辑态与基线一起清掉，
  // 下次打开一律由「传入的数据 + 默认值」重建，绝不复用上一次的表单。
  editingRuleId = null;
  window.__rePresetFlowId = '';
  reEditBaseline = '';
  setRewriteEditDirty(false);
}

function syncReBackTypeBtn(){
  const foot = document.querySelector('#reDlg .redlg-foot');
  if(!foot) return;
  let btn = document.getElementById('btnReBackType');
  if(!btn){
    btn = document.createElement('button');
    btn.type = 'button';
    btn.id = 'btnReBackType';
    btn.className = 'btn re-back-type';
    btn.textContent = QI18N.t('re.back_pick_type');
    btn.onclick = () => { reBackToTypePicker(); };
    foot.insertBefore(btn, foot.firstChild);
  }
  btn.hidden = !!editingRuleId;
}
async function reBackToTypePicker(){
  if(editingRuleId) return;
  if(typeof rewriteEditDirty === 'function' && rewriteEditDirty()){
    const ok = await openConfirm({
      text: QI18N.t('re.discard_repick_confirm'),
      okText: QI18N.t('re.discard_repick_ok'),
    });
    if(!ok) return;
  }
  const keepFolder = state.rwNewFolder || '';
  closeRulesEditor();
  state.rwNewFolder = keepFolder;
  openTypePicker();
  if(REWRITE_EDIT_WIN && typeof setRewriteEditTitle === 'function'){
    setRewriteEditTitle(QI18N.t('rl.new_rule'), false);
  }
}

// 进入「新增」：设定类型 + 从默认值重建表单（三部分默认全部未启用）+ 展开编辑窗。
// （定板）：新建**永远**先经过类型选择器；这里只负责「选定类型之后」的初始化。
function startNewRule(typeId){
  editingRuleId = null;
  reType = typeId || 'replaceResponse';
  const T = reTypeOf(reType);
  $('#reTitle').innerHTML = `<span class="re-type-tag"><span class="rt-ico">${T.ico}</span><span>${T.name}</span></span>`;
  if(REWRITE_EDIT_WIN && typeof setRewriteEditTitle === 'function'){
    setRewriteEditTitle(QI18N.t('re.new_typed_title', { name: T.name }), false);
  }
  $('#btnAddRule').textContent = QI18N.t('fx.add');
  $('#reHint').textContent = '';
  syncReBackTypeBtn();
  resetDraft();          // 每个字段都回到默认值
  markRewriteBaseline(); // 空表单 = 干净基线
  openRulesEditor();
  setTimeout(()=>{ const el = $('#reName'); if(el) el.focus(); }, 120);
}
