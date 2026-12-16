// ---------- 重写规则编辑器----------
let editingRuleId = null;   // null=新增；非空=编辑既有规则

// 重写动作类型清单（按展示顺序排列）：
// 第一排 Replace Request / Replace Response / Redirect URL，第二排 Modify Request / Modify Response。
// ready=false 的会在选择器里置灰并标「即将支持」（modify* 的编辑器属 R3-b2；引擎已就绪）。
const RE_TYPES = [
  { id:'replaceRequest',  ico:qSvg('ic_action_replace_request'), name:'替换请求', desc:'整体替换请求方法 / 路径 / 请求头 / 请求体', ready:true },
  { id:'replaceResponse', ico:qSvg('ic_action_replace_response'), name:'替换响应', desc:'整体替换响应状态码 / 响应头 / 响应体', ready:true },
  { id:'redirect',        ico:qSvg('ic_action_redirect'), name:'重定向', desc:'把匹配到的请求转发到另一个地址', ready:true },
  { id:'modifyRequest', ico:qSvg('ic_action_modify_request'), name:'修改请求', desc:'局部修改请求（增删改、正则替换），保留其余内容', ready:true },
  { id:'modifyResponse', ico:qSvg('ic_action_modify_response'), name:'修改响应', desc:'局部修改响应（增删改、正则替换），保留其余内容', ready:true },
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
      ? [['query', '参数'], ['header', '请求头'], ['body', '请求体']]
      : [['header', '响应头'], ['body', '响应体']];
    if(!defs.some(([t]) => t === activeTarget)) activeTarget = defs[0][0];
  } else {
    const side = reSideLabel();
    defs = [['url', side + '行'], ['header', side + '头'], ['body', side + '体']];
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
    <div class="re-off-t">此项重写未启用</div>
    <button class="re-link" data-enable="${part}">启用</button>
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
  return `<div class="re-pane-title">状态<button class="re-link" data-disable="url" title="停用后本项不参与替换">停用</button></div>
    <div class="re-status-list">
      ${rows}
      <div class="re-custom ${isCustom?'on':''}">
        <input type="radio" name="reSt" value="__custom" ${isCustom?'checked':''}>
        <span>自定义</span>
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
    + `<input class="re-input re-mod-in re-hdr-k" data-hf="name" placeholder="Header 名称（如 Content-Type）" value="${esc(row.name || '')}" spellcheck="false">`
    + `<input class="re-input re-mod-in re-hdr-v" data-hf="value" placeholder="Header 值（如 application/json）" value="${esc(row.value || '')}" spellcheck="false">`
    + `<button class="re-mod-ibtn del" type="button" data-hact="del" title="删除此行">${delSvg}</button>`
    + `</div>`;
}

function reHeadersPaneHTML(){
  const side = reSideLabel();
  const rows = ensureReHdrRows();
  const listHTML = rows.length
    ? rows.map((r, i) => reHdrRowHTML(r, i)).join('')
    : `<div class="re-hdr-empty">当前列表为空，保存后将清空全部${side}头；可点击右上角「＋ 添加${side}头」或「粘贴」录入</div>`;
  return `<div class="re-pane-title">${side}头列表<span class="re-pane-note">整体替换：原${side}头全部丢弃，只保留下方这些（Content-Length 自动重算）</span></div>
    <div class="re-toolbar re-toolbar-mb">
      <div class="spacer"></div>
      <button class="btn sm" id="reHdrAdd" type="button">＋ 添加${side}头</button>
      <button class="btn sm" id="reHdrPaste" type="button" title="从剪贴板粘贴（支持 Name: Value 多行文本与 JSON 对象）">粘贴</button>
      <button class="btn sm" id="reHdrCopy" type="button" title="一键复制全部头部（Name: Value 格式）">复制</button>
      <button class="re-link" data-disable="header" title="停用后本项不参与替换">停用</button>
    </div>
    <div class="re-hdr-form" id="reHdrForm">${listHTML}</div>`;
}

async function copyPlainText(text){
  const ok = await qCopyText(text, { silent: true });
  if(!ok) throw new Error('复制失败');
}

function reBodyPaneHTML(){
  const opts = [['text','文本'],['json','JSON'],['xml','XML'],['html','HTML']];
  // ：动态模板（JSON + 请求变量）。请求侧叫「动态请求」，响应侧叫「动态响应」。
  opts.push(['dynamic', reType === 'replaceRequest' ? '动态请求' : '动态响应']);
  const sel = opts.map(([v,l]) =>
    `<option value="${v}" ${reDraft.bodyType===v?'selected':''}>${l}</option>`).join('');
  const isDyn = reDraft.bodyType === 'dynamic';
  return `<div class="re-toolbar u-mb8">
      <label class="u-muted-md">类型</label>
      <select data-qsel class="re-type" id="reBodyType">${sel}</select>
      <button class="btn sm re-dyn-btn" id="reDynAssistBtn" type="button"
              title="从原始请求自动生成可直接使用的 {{req.xxx}} 动态参数"${isDyn ? '' : ' hidden'}>变量助手</button>
      <div class="spacer"></div>
      <span class="edx-acts" id="reBodyActs"></span>
      <button class="re-link${state.reBodyWrap === false ? ' off' : ''}" id="reBodyWrap" type="button"
              title="自动换行（默认开启）">自动换行</button>
      <button class="re-link" data-disable="body" title="停用后本项不参与替换">停用</button>
    </div>
    <div class="code-editor">
      <div class="code-gutter" id="reBodyGutter">1</div>
      <div class="code-hlwrap${state.reBodyWrap === false ? '' : ' wrap'}" id="reBodyHLWrap">
        <pre class="code-hl" id="reBodyHL" aria-hidden="true"></pre>
        <textarea class="code-area code-area-hl" id="reBodyVal" spellcheck="false" placeholder="要整体替换成的${reSideLabel()}体内容（留空 = 置空${reSideLabel()}体）">${esc(reDraft.body)}</textarea>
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
function reSideLabel(){ return reType === 'replaceRequest' ? '请求' : '响应'; }
// 替换类（三部分模型）与其余的判别：重定向/修改类不走「三部分至少启用一项」那套校验。
function isReplaceType(t){ return t === 'replaceRequest' || t === 'replaceResponse'; }
function isModifyType(t){ return t === 'modifyRequest' || t === 'modifyResponse'; }

// 修改操作摘要（供规则列表与修改助手展示）。
function modOpSummary(m){
  if(!m) return '';
  const flags = (m.regex ? ' .*' : '') + (m.caseSensitive ? ' Aa' : '');
  if(m.scope === 'query'){
    if(m.action === 'set') return `设置参数 ${m.key || ''}=${m.value || ''}`;
    if(m.action === 'replace') return `替换参数 ${m.key ? (m.key + ': ') : ''}${m.pattern || ''} -> ${m.replace || ''}${flags}`;
    if(m.action === 'remove') return `删除参数 ${m.key || ''}${m.value ? ('=' + m.value) : ''}`;
  } else if(m.scope === 'header'){
    if(m.action === 'set') return `设置头部 ${m.key || ''}: ${m.value || ''}`;
    if(m.action === 'replace') return `替换头部 ${m.key || ''}: ${m.pattern || ''} -> ${m.replace || ''}${flags}`;
    if(m.action === 'remove') return `删除头部 ${m.key || ''}${m.value ? (': ' + m.value) : ''}`;
  } else if(m.scope === 'body'){
    if(m.action === 'jsonSet') return `JSON ${m.key || ''} = ${m.valueType === 'null' ? 'null' : (m.value || '')}`;
    if(m.action === 'jsonRemove') return `删除 JSON ${m.key || ''}`;
    if(m.action === 'textReplace') return `替换正文 ${m.pattern || ''} -> ${m.replace || ''}${flags}`;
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
  return { statusOn:false, queryOn:false, status:'', headersOn:false, headers:'', bodyOn:false, body:'',
           filter:'', bodyType:'text', reqMethod:'', reqPath:'',
           redirectTo:'', redirectExclude:'', preserveHost:false, mods: [] };
}

// 「请求行」面板（替换请求专用：Method + Path）。
function reReqLinePaneHTML(){
  const cur = String(reDraft.reqMethod || '').toUpperCase();
  const opts = ['', 'GET', 'POST', 'PUT', 'DELETE', 'PATCH', 'HEAD', 'OPTIONS']
    .map(m => `<option value="${m}" ${m === cur ? 'selected' : ''}>${m || '不替换'}</option>`).join('');
  // 「请求行」页签布局：「方法」选择行 + 带行号的路径编辑器，
  // 不是两个并排输入框。
  return `<div class="re-pane-title">请求行<span class="re-pane-note">整体替换请求方法与路径（留空 = 该项不替换）</span><button class="re-link" data-disable="url" title="停用后本项不参与替换">停用</button></div>
    <div class="re-toolbar u-mb8">
      <label class="u-muted-md">方法</label>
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
  return `<div class="re-pane-title">重定向到<span class="re-pane-note">把匹配到的请求转发到目标地址（属于请求转发 Map Remote，与 HTTP 3xx 重定向不同）</span></div>
    <div class="re-redir-form">
      <div class="re-field"><label>重定向到 <span class="req">*</span></label>
        <input class="re-input" id="reRedirectTo" placeholder="https://localhost:3000/*" value="${esc(reDraft.redirectTo || '')}">
        <div class="re-pane-note">目录匹配：新 URL 地址以 <b>/*</b> 结尾时，表示匹配原地址的子目录（原 <b>/foo/bar</b> → 目标 <b>/new/*</b> ⇒ <b>/new/foo/bar</b>）</div>
      </div>
      <div class="re-field"><label>排除URL<span class="re-opt">（可选）</span></label>
        <input class="re-input" id="reRedirectExclude" placeholder="https://example.com/api/*" value="${esc(reDraft.redirectExclude || '')}">
      </div>
      <div class="re-field">
        <label class="re-chk"><input type="checkbox" id="rePreserveHost" ${reDraft.preserveHost ? 'checked' : ''}>保留Host头部</label>
        <div class="re-pane-note">HTTP请求头中的 <b>Host</b> 值将不会变化。（一般不建议开启：不同服务端框架对 Host 的处理逻辑不同，可能导致请求失败）</div>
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
      key: '',
      value: act === 'jsonSet' ? '' : '',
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
  const k = String(m.key || '').trim();
  const v = String(m.value || '').trim();
  const p = String(m.pattern || '').trim();
  const r = String(m.replace || '').trim();
  if(m.scope === 'body' && m.action === 'jsonSet'){
    return !k && !v && (m.valueType === '' || m.valueType === 'string');
  }
  return !k && !v && !p && !r;
}

function validateAndCleanMods(mods, typeId){
  const allowedScopes = typeId === 'modifyRequest' ? { query: 1, header: 1, body: 1 } : { header: 1, body: 1 };
  const cleaned = [];
  for(let i = 0; i < mods.length; i++){
    const m = mods[i];
    if(!m || !allowedScopes[m.scope]) continue;
    if(isModOpBlank(m)) continue; // 自动忽略全空占位行
    const key = String(m.key || '').trim();
    const pat = String(m.pattern || '');
    const val = String(m.value || '');
    const rep = String(m.replace || '');
    if(m.scope === 'query' || m.scope === 'header'){
      const sideName = m.scope === 'query' ? '参数' : '头部';
      if(m.action === 'set' || m.action === 'remove'){
        if(!key) return { ok: false, index: i, scope: m.scope, message: `请填写${sideName}名称` };
      } else if(m.action === 'replace'){
        if(m.scope === 'header' && !key) return { ok: false, index: i, scope: m.scope, message: '请填写要局部替换的头部名称' };
        if(!pat) return { ok: false, index: i, scope: m.scope, message: `请填写${sideName}「匹配」内容` };
      }
    } else if(m.scope === 'body'){
      if(m.action === 'jsonSet' || m.action === 'jsonRemove'){
        if(!key) return { ok: false, index: i, scope: 'body', message: '请填写 JSON 字段路径（如 data.user.isVip）' };
        if(m.action === 'jsonSet'){
          const vt = m.valueType || 'string';
          if(vt === 'number' && (val.trim() === '' || isNaN(Number(val.trim())))){
            return { ok: false, index: i, scope: 'body', message: `JSON 路径「${key}」的数字值不合法` };
          }
          if(vt === 'json'){
            try{ JSON.parse(val); }catch(e){
              return { ok: false, index: i, scope: 'body', message: `JSON 路径「${key}」的 JSON 值语法有误` };
            }
          }
        }
      } else if(m.action === 'textReplace'){
        if(!pat) return { ok: false, index: i, scope: 'body', message: '请填写正文替换的「查找」内容' };
      }
    }
    const item = {
      scope: m.scope,
      action: m.action,
      key: key,
      value: val,
      enabled: m.enabled !== false,
    };
    if(m.action === 'replace' || m.action === 'textReplace'){
      item.pattern = pat;
      item.replace = rep;
      item.regex = !!m.regex;
      item.caseSensitive = !!m.caseSensitive;
    }
    if(m.action === 'jsonSet'){
      item.valueType = m.valueType || 'string';
      item.createMissing = m.createMissing !== false;
      if(item.valueType === 'null') item.value = '';
    }
    cleaned.push(item);
  }
  return { ok: true, mods: cleaned };
}

function highlightInvalidModRow(globalIdx, msg){
  const row = document.querySelector(`#rePane .re-mod-row[data-gi="${globalIdx}"]`);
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
}

function modRowActionsHTML(posInScope, scopeLen){
  const upDis = posInScope === 0 ? ' disabled' : '';
  const dnDis = posInScope >= scopeLen - 1 ? ' disabled' : '';
  const copySvg = qSvg('ic_action_copy', 'qi', 'aria-hidden="true"');
  const delSvg = qSvg('ic_close', 'qi', 'aria-hidden="true"');
  return `<div class="re-mod-ops">`
    + `<button class="re-mod-ibtn" type="button" data-act="up" title="上移"${upDis}>↑</button>`
    + `<button class="re-mod-ibtn" type="button" data-act="down" title="下移"${dnDis}>↓</button>`
    + `<button class="re-mod-ibtn" type="button" data-act="dup" title="复制一行">${copySvg}</button>`
    + `<button class="re-mod-ibtn del" type="button" data-act="del" title="删除这一条">${delSvg}</button>`
    + `</div>`;
}

function renderKVModRowHTML(m, gi, posInScope, scopeLen){
  const isQuery = m.scope === 'query';
  const act = m.action || 'set';
  const acts = [['set', '设置'], ['replace', '局部替换'], ['remove', '删除']]
    .map(([v, l]) => `<option value="${v}"${act === v ? ' selected' : ''}>${l}</option>`).join('');
  let fieldsHTML = '';
  if(act === 'set'){
    const kPh = isQuery ? '参数名（如 env）' : '头部名（如 Authorization）';
    const vPh = isQuery ? '目标值（存在即覆盖，不存在即新增）' : '目标值（存在即覆盖，不存在即新增）';
    fieldsHTML = `<input class="re-input re-mod-in re-mod-k" data-f="key" placeholder="${kPh}" value="${esc(m.key || '')}" spellcheck="false">`
      + `<input class="re-input re-mod-in re-mod-v" data-f="value" placeholder="${vPh}" value="${esc(m.value || '')}" spellcheck="false">`;
  } else if(act === 'replace'){
    const kPh = isQuery ? '参数名（留空=整串）' : '头部名（必填）';
    fieldsHTML = `<input class="re-input re-mod-in re-mod-k-sm" data-f="key" placeholder="${kPh}" value="${esc(m.key || '')}" spellcheck="false">`
      + `<div class="re-mod-patwrap">`
      + `<input class="re-input re-mod-in" data-f="pattern" placeholder="匹配文本 / 正则" value="${esc(m.pattern || '')}" spellcheck="false">`
      + `<button class="re-mod-flag${m.caseSensitive ? ' on' : ''}" type="button" data-act="cs" title="区分大小写">Aa</button>`
      + `<button class="re-mod-flag${m.regex ? ' on' : ''}" type="button" data-act="rx" title="正则表达式">.*</button>`
      + `</div>`
      + `<input class="re-input re-mod-in re-mod-rep" data-f="replace" placeholder="替换为（正则支持 $1）" value="${esc(m.replace || '')}" spellcheck="false">`;
  } else {
    const kPh = isQuery ? '要删除的参数名' : '要删除的头部名';
    fieldsHTML = `<input class="re-input re-mod-in re-mod-k" data-f="key" placeholder="${kPh}" value="${esc(m.key || '')}" spellcheck="false">`
      + `<input class="re-input re-mod-in re-mod-v" data-f="value" placeholder="条件值（留空 = 无条件删除）" value="${esc(m.value || '')}" spellcheck="false">`;
  }
  return `<div class="re-mod-row${m.enabled === false ? ' off' : ''}" data-gi="${gi}" data-scope="${m.scope}" draggable="true">`
    + `<div class="re-mod-main">`
    + `<span class="re-mod-grip" title="拖拽调整执行顺序">⋮⋮</span>`
    + `<input type="checkbox" class="rwchk" data-act="en"${m.enabled === false ? '' : ' checked'} title="启用/停用">`
    + `<select data-qsel class="re-type re-mod-act" data-f="action">${acts}</select>`
    + fieldsHTML
    + modRowActionsHTML(posInScope, scopeLen)
    + `</div>`
    + `<div class="re-mod-err" hidden></div>`
    + `</div>`;
}

function renderBodyModRowHTML(m, gi, posInScope, scopeLen){
  const act = m.action || 'jsonSet';
  const acts = [['jsonSet', 'JSON 设置值'], ['jsonRemove', 'JSON 删除'], ['textReplace', '文本/正则替换']]
    .map(([v, l]) => `<option value="${v}"${act === v ? ' selected' : ''}>${l}</option>`).join('');
  let bodyFields = '';
  let hdMid = '<span class="spacer"></span>';
  let hdExtra = '';
  if(act === 'jsonSet'){
    const vt = m.valueType || 'string';
    const vtOpts = [['string', '字符串'], ['number', '数字'], ['boolean', '布尔'], ['null', 'null'], ['json', 'JSON']]
      .map(([v, l]) => `<option value="${v}"${vt === v ? ' selected' : ''}>${l}</option>`).join('');
    let valCtrl = '';
    if(vt === 'boolean'){
      const bv = String(m.value || 'true').toLowerCase() === 'false' ? 'false' : 'true';
      valCtrl = `<select data-qsel class="re-type re-mod-vbool" data-f="value">`
        + `<option value="true"${bv === 'true' ? ' selected' : ''}>true</option>`
        + `<option value="false"${bv === 'false' ? ' selected' : ''}>false</option></select>`;
    } else if(vt === 'null'){
      valCtrl = `<input class="re-input re-mod-in re-mod-vnull" value="null" disabled>`;
    } else if(vt === 'number'){
      valCtrl = `<input class="re-input re-mod-in re-mod-v" data-f="value" placeholder="数字（如 100 或 9.9）" value="${esc(m.value || '')}" spellcheck="false">`;
    } else {
      const ph = vt === 'json' ? '合法 JSON（如 {"a":1} 或 [1,2]）' : '目标字符串值';
      valCtrl = `<textarea class="re-input re-mod-ta re-mod-v" rows="1" data-f="value" placeholder="${ph}" spellcheck="false">${esc(m.value || '')}</textarea>`;
    }
    const cmOn = m.createMissing !== false;
    hdExtra = `<label class="re-mod-cm-inline" title="字段不存在时自动新增；关闭则仅修改已有字段"><input type="checkbox" data-act="cm"${cmOn ? ' checked' : ''}>自动新增</label>`;
    bodyFields = `<div class="re-mod-bgrid">`
      + `<input class="re-input re-mod-in re-mod-path" data-f="key" placeholder="JSON 路径（如 data.user.isVip 或 data.list[*].status）" value="${esc(m.key || '')}" spellcheck="false">`
      + `<select data-qsel class="re-type re-mod-vt" data-f="valueType">${vtOpts}</select>`
      + valCtrl
      + `</div>`;
  } else if(act === 'jsonRemove'){
    hdMid = `<input class="re-input re-mod-in re-mod-path-full" data-f="key" placeholder="要删除的 JSON 路径（如 data.debug 或 data.list[*].secret）" value="${esc(m.key || '')}" spellcheck="false">`;
  } else {
    bodyFields = `<div class="re-mod-tgrid">`
      + `<div class="re-mod-tcol">`
      + `<div class="re-mod-tlbl"><span>查找</span>`
      + `<div class="re-mod-tflags">`
      + `<button class="re-mod-flag sm${m.caseSensitive ? ' on' : ''}" type="button" data-act="cs" title="区分大小写">Aa</button>`
      + `<button class="re-mod-flag sm${m.regex ? ' on' : ''}" type="button" data-act="rx" title="正则表达式">.*</button>`
      + `</div></div>`
      + `<textarea class="re-input re-mod-ta" rows="2" data-f="pattern" placeholder="要查找的文本或正则表达式（支持多行）" spellcheck="false">${esc(m.pattern || '')}</textarea>`
      + `</div>`
      + `<div class="re-mod-tcol">`
      + `<div class="re-mod-tlbl"><span>替换为</span><span class="re-mod-thint">正则模式支持 $1 分组</span></div>`
      + `<textarea class="re-input re-mod-ta" rows="2" data-f="replace" placeholder="替换后的内容（留空 = 删除匹配文本）" spellcheck="false">${esc(m.replace || '')}</textarea>`
      + `</div>`
      + `</div>`;
  }
  return `<div class="re-mod-row re-mod-body-card${m.enabled === false ? ' off' : ''}" data-gi="${gi}" data-scope="body" draggable="true">`
    + `<div class="re-mod-main re-mod-card-hd">`
    + `<span class="re-mod-grip" title="按住拖拽调整执行顺序">⋮⋮</span>`
    + `<input type="checkbox" class="rwchk" data-act="en"${m.enabled === false ? '' : ' checked'} title="启用/停用">`
    + `<select data-qsel class="re-type re-mod-act-body" data-f="action">${acts}</select>`
    + hdMid
    + hdExtra
    + modRowActionsHTML(posInScope, scopeLen)
    + `</div>`
    + bodyFields
    + `<div class="re-mod-err" hidden></div>`
    + `</div>`;
}

function reModifyPaneHTML(scope){
  const mods = reDraft.mods || [];
  const scoped = [];
  for(let i = 0; i < mods.length; i++){
    if(mods[i] && mods[i].scope === scope) scoped.push({ op: mods[i], gi: i });
  }
  const sideLabel = reType === 'modifyRequest' ? '请求' : '响应';
  let title = '', helpEl = '', addBtns = '';
  if(scope === 'query'){
    title = 'URL 查询参数';
    helpEl = `<span class="re-mod-help" title="按行序依次执行；「设置」自动覆盖已有参数或新增缺失参数" tabindex="0">?</span>`;
    addBtns = `<button class="btn sm" type="button" id="reModAddRow">＋ 添加参数</button>`;
  } else if(scope === 'header'){
    title = sideLabel + '头';
    helpEl = `<span class="re-mod-help" title="按行序依次执行；头部名不区分大小写，Content-Length 自动重算" tabindex="0">?</span>`;
    addBtns = `<button class="btn sm" type="button" id="reModAddRow">＋ 添加${sideLabel}头</button>`;
  } else {
    title = sideLabel + '体';
    helpEl = `<span class="re-mod-help" title="JSON 字段修改与文本/正则替换按列表顺序混排执行；非 JSON 正文自动跳过 JSON 项" tabindex="0">?</span>`;
    addBtns = `<button class="btn sm" type="button" id="reModAddJson">＋ 添加 JSON 字段</button>`
      + `<button class="btn sm" type="button" id="reModAddText">＋ 添加文本/正则替换</button>`;
  }

  let listHTML = '';
  if(scoped.length){
    listHTML = scoped.map((item, idx) =>
      scope === 'body'
        ? renderBodyModRowHTML(item.op, item.gi, idx, scoped.length)
        : renderKVModRowHTML(item.op, item.gi, idx, scoped.length)
    ).join('');
  } else {
    const emptyHint = scope === 'body'
      ? '暂无正文修改项，可点击右上角添加或左侧「修改助手」从抓包 JSON 树一键点选'
      : `暂无${title}修改项，可点击右上角添加或左侧「修改助手」从抓包一键点选`;
    listHTML = `<div class="re-off re-mod-empty">`
      + `${qSvg('ic_page_empty2', 're-off-ico', 'width="46" height="46" aria-hidden="true"')}`
      + `<div class="re-off-t">${emptyHint}</div>`
      + `</div>`;
  }

  return `<div class="re-toolbar re-toolbar-mb re-mod-toolbar">`
    + `<button class="btn sm re-dyn-btn" id="reModAssistBtn" type="button" title="打开修改助手：载入抓包点选字段生成规则并实时 Diff 试算">修改助手</button>`
    + helpEl
    + `<div class="spacer"></div>`
    + `<div class="re-mod-hd-acts">${addBtns}</div>`
    + `<button class="re-link" data-disable="${scope}" title="停用后本项不参与修改">停用</button>`
    + `</div>`
    + `<div class="re-mods" id="reModsList" data-scope="${scope}">${listHTML}</div>`;
}

function bindModifyPane(scope){
  const en = document.querySelector('#rePane .re-link[data-enable]');
  if(en) en.onclick = () => { setRePartOn(en.dataset.enable, true); renderRePane(); notifyModChanged(); };
  const dis = document.querySelector('#rePane .re-link[data-disable]');
  if(dis) dis.onclick = () => { setRePartOn(dis.dataset.disable, false); renderRePane(); notifyModChanged(); };
  const maBtn = $('#reModAssistBtn');
  if(maBtn) maBtn.onclick = () => { if(typeof openModifyAssist === 'function') openModifyAssist(); };

  const addAndRender = (action) => {
    if(!Array.isArray(reDraft.mods)) reDraft.mods = [];
    reDraft.mods.push(createBlankModOp(scope, action));
    renderRePane();
    notifyModChanged();
    const rows = document.querySelectorAll('#reModsList .re-mod-row');
    const last = rows[rows.length - 1];
    if(last){
      last.scrollIntoView({ block: 'nearest' });
      const inp = last.querySelector('input.re-mod-in, textarea.re-mod-ta');
      if(inp) inp.focus();
    }
  };
  const bAdd = $('#reModAddRow'); if(bAdd) bAdd.onclick = () => addAndRender('set');
  const bJson = $('#reModAddJson'); if(bJson) bJson.onclick = () => addAndRender('jsonSet');
  const bText = $('#reModAddText'); if(bText) bText.onclick = () => addAndRender('textReplace');

  const list = $('#reModsList');
  if(!list) return;

  let dragGi = -1;
  const scopedIndices = () => {
    const arr = [];
    (reDraft.mods || []).forEach((m, i) => { if(m && m.scope === scope) arr.push(i); });
    return arr;
  };
  const swapByGlobal = (giA, giB) => {
    if(giA < 0 || giB < 0 || giA === giB) return;
    const tmp = reDraft.mods[giA];
    reDraft.mods[giA] = reDraft.mods[giB];
    reDraft.mods[giB] = tmp;
    renderRePane();
    notifyModChanged();
  };

  list.querySelectorAll('.re-mod-row').forEach(rowEl => {
    const gi = +rowEl.dataset.gi;
    const op = reDraft.mods[gi];
    if(!op) return;

    const clearErr = () => {
      rowEl.classList.remove('invalid');
      const errEl = rowEl.querySelector('.re-mod-err');
      if(errEl){ errEl.textContent = ''; errEl.hidden = true; }
    };

    rowEl.querySelectorAll('textarea.re-mod-ta').forEach(ta => {
      autoResizeModTa(ta);
      ta.addEventListener('input', () => autoResizeModTa(ta));
    });

    rowEl.querySelectorAll('[data-f]').forEach(ctrl => {
      const f = ctrl.dataset.f;
      const ev = ctrl.tagName === 'SELECT' ? 'change' : 'input';
      ctrl.addEventListener(ev, () => {
        clearErr();
        const prev = op[f];
        op[f] = ctrl.value;
        if(f === 'action' || f === 'valueType'){
          if(f === 'valueType' && op.valueType === 'boolean' && op.value !== 'true' && op.value !== 'false'){
            op.value = 'true';
          }
          if(prev !== op[f]){
            renderRePane();
            notifyModChanged();
            return;
          }
        }
        notifyModChanged();
      });
    });

    const en = rowEl.querySelector('[data-act="en"]');
    if(en) en.onchange = () => {
      op.enabled = en.checked;
      rowEl.classList.toggle('off', !en.checked);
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
      const idxs = scopedIndices();
      const p = idxs.indexOf(gi);
      if(p > 0) swapByGlobal(gi, idxs[p - 1]);
    };
    const dn = rowEl.querySelector('[data-act="down"]');
    if(dn) dn.onclick = () => {
      const idxs = scopedIndices();
      const p = idxs.indexOf(gi);
      if(p >= 0 && p < idxs.length - 1) swapByGlobal(gi, idxs[p + 1]);
    };
    const dup = rowEl.querySelector('[data-act="dup"]');
    if(dup) dup.onclick = () => {
      const cp = Object.assign({}, op);
      reDraft.mods.splice(gi + 1, 0, cp);
      renderRePane();
      notifyModChanged();
    };
    const del = rowEl.querySelector('[data-act="del"]');
    if(del) del.onclick = () => {
      reDraft.mods.splice(gi, 1);
      renderRePane();
      notifyModChanged();
    };

    // HTML5 拖拽同部位调序（仅允许按住左侧 ⋮⋮ 把手触发，避免误拖与置灰卡死）
    let dragFromGrip = false;
    const grip = rowEl.querySelector('.re-mod-grip');
    if(grip){
      grip.addEventListener('pointerdown', () => { dragFromGrip = true; });
    }
    const resetGrip = () => { dragFromGrip = false; };
    rowEl.addEventListener('pointerup', resetGrip);
    rowEl.addEventListener('pointercancel', resetGrip);
    rowEl.addEventListener('dragstart', (e) => {
      if(!dragFromGrip || e.defaultPrevented){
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
      renderRePane();
      notifyModChanged();
    });
  });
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
            form.innerHTML = `<div class="re-hdr-empty">当前列表为空，保存后将清空全部${side}头；可点击右上角「＋ 添加${side}头」或「粘贴」录入</div>`;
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
          toast('当前环境不支持读取剪贴板');
          return;
        }
        clip = await navigator.clipboard.readText();
      }catch(e){
        toast('无法读取剪贴板，请检查权限');
        return;
      }
      const parsed = parseClipboardHeaders(clip);
      if(!parsed.length){
        toast('剪贴板中未识别到有效的 Header（支持 Name: Value 或 JSON）');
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
      toast(`已粘贴 ${parsed.length} 条${side}头`);
    };

    const btnCopy = $('#reHdrCopy');
    if(btnCopy) btnCopy.onclick = async () => {
      const rows = ensureReHdrRows();
      const nonEmpty = rows.filter(r => r && String(r.name || '').trim() !== '');
      if(!nonEmpty.length){
        toast(`当前没有可复制的${side}头`);
        return;
      }
      const text = serializeHeaderRows(nonEmpty);
      try{
        await copyPlainText(text);
        toast(`已复制 ${nonEmpty.length} 条${side}头`);
      }catch(e){
        toast('复制失败');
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
function openTypePicker(){
  const list = $('#rtList');
  list.innerHTML = RE_TYPES.map(t => `
    <div class="rt-item" data-type="${t.id}">
      <span class="rt-ico">${t.ico}</span>
      <span class="rt-main">
        <span class="rt-name">${t.name}</span>
        <span class="rt-desc">${t.desc}</span>
      </span>
    </div>`).join('');
  list.querySelectorAll('[data-type]').forEach(el=>{
    el.onclick = ()=>{
      const t = reTypeOf(el.dataset.type);
      closeTypePicker(true);   // 选中类型：保留预置夹
      startNewRule(t.id);
    };
  });
  $('#rtDlg').classList.add('show');
  $('#rtOverlay').classList.add('show');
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
  reEditBaseline = '';
  setRewriteEditDirty(false);
}

// 进入「新增」：设定类型 + 从默认值重建表单（三部分默认全部未启用）+ 展开编辑窗。
// （定板）：新建**永远**先经过类型选择器；这里只负责「选定类型之后」的初始化。
function startNewRule(typeId){
  editingRuleId = null;
  reType = typeId || 'replaceResponse';
  const T = reTypeOf(reType);
  $('#reTitle').innerHTML = `<span class="re-type-tag"><span class="rt-ico">${T.ico}</span><span>${T.name}</span></span>`;
  $('#btnAddRule').textContent = '添加';
  $('#reHint').textContent = '';
  resetDraft();          // 每个字段都回到默认值
  markRewriteBaseline(); // 空表单 = 干净基线
  openRulesEditor();
  setTimeout(()=>{ const el = $('#reName'); if(el) el.focus(); }, 120);
}
