// ============================================================
// 工具窗口前端
//
// 六个独立窗口共用同一份 index.html，按 location.pathname 切模式：
// /terminal 代理终端（curl 子集执行）
// /codec 编解码（工具菜单 7 个二级共用，按入口预置算法）
// /devtools 开发小工具（时间戳 / UUID / 正则）
// /ipquery IP 查询
// /curlopt cURL 生成选项
// /reverseproxy 反向代理规则列表
//
// 纪律（与项目既有独立窗口一致）：
// ① 不做第二套皮肤：输入框用 .finput、按钮用 .btn、表格用 .qlist-table；
// ② 保存类操作用 QSAVE 注册，关闭走 requestCloseXxx + #cfmDlg；
// ③ 窗口内不跑主界面逻辑（SSE / 列表 / 快捷键全部跳过）；
// ④ 一切失败都把后端原文回显，不吞错。
// ============================================================

// TOOL_WIN_KEYS / TOOL_WIN_KIND 已统一上提至常驻脚本 core_icons_state.js，
// 供非工具子窗口裁剪本文件后仍可安全读取。

// ---------------- 编解码窗口 ----------------
// 7 个菜单二级（解码/编码/Hash/HMAC/加密/解密/视图）都打开这一个窗口，
// 通过 localStorage 意图把「哪个操作 + 哪个算法」带进来。
const CODEC_OP_LABEL = {
  get decode(){ return QI18N.t('tw2.cat_decode'); }, get encode(){ return QI18N.t('tw2.cat_encode'); }, get hash(){ return QI18N.t('tw2.cat_hash'); }, get hmac(){ return QI18N.t('tw2.cat_hmac'); },
  get encrypt(){ return QI18N.t('tw2.cat_encrypt'); }, get decrypt(){ return QI18N.t('tw2.cat_decrypt'); }, get view(){ return QI18N.t('tw2.cat_view'); },
};
const CODEC_ALGO_BY_OP = {
  decode: ['base64','url','hex','html','unicode','jwt','qrcode'],
  encode: ['base64','url','hex','html','unicode'],
  hash:   ['md5','sha1','sha224','sha256','sha384','sha512','sha512_224','sha512_256'],
  hmac:   ['md5','sha1','sha224','sha256','sha384','sha512','sha512_224','sha512_256'],
  // （复核 P1#8）：RSA 与 CODEC_SUB 保持一致，不摆（等定密钥方案）。
  encrypt:['aes','des','3des'],
  decrypt:['aes','des','3des'],
  view:   ['json_fmt','json_esc','json_unesc','xml_fmt','url_params','ts'],
};
const CODEC_ALGO_LABEL = {
  base64:'Base64', url:'URL', hex:'Hex', get html(){ return QI18N.t('tw2.algo_html'); }, get unicode(){ return QI18N.t('tw2.algo_unicode'); },
  jwt:'JWT', get qrcode(){ return QI18N.t('tw2.algo_qrcode'); },
  md5:'MD5', sha1:'SHA-1', sha224:'SHA-224', sha256:'SHA-256', sha384:'SHA-384',
  sha512:'SHA-512', sha512_224:'SHA-512/224', sha512_256:'SHA-512/256',
  aes:'AES', des:'DES', '3des':'3DES',
  get json_fmt(){ return QI18N.t('tw2.algo_json_fmt'); }, get json_esc(){ return QI18N.t('tw2.algo_json_esc'); }, get json_unesc(){ return QI18N.t('tw2.algo_json_unesc'); },
  get xml_fmt(){ return QI18N.t('tw2.algo_xml_fmt'); }, get url_params(){ return QI18N.t('tw2.algo_url_params'); }, get ts(){ return QI18N.t('tw2.algo_ts'); },
};
let codecState = { op:'encode', algo:'base64' };

function applyCodecTabIntent(){
  const opSel = document.getElementById('codecOp');
  const algoSel = document.getElementById('codecAlgo');
  if(!opSel || !algoSel) return false;
  let raw = '';
  try{
    raw = localStorage.getItem('qing.tool.tab.codec') || '';
    if(raw) localStorage.removeItem('qing.tool.tab.codec');
  }catch(e){ return false; }
  if(!raw) return false;
  const clean = raw.split('@')[0];
  const parts = clean.split(':');
  const wantOp = CODEC_OP_LABEL[parts[0]] ? parts[0] : codecState.op;
  const wantAlgo = parts[1] || '';
  opSel.value = wantOp;
  codecState.op = wantOp;
  fillCodecAlgo(wantAlgo);
  syncCodecUI();
  return true;
}

function initCodecWindow(){
  document.body.classList.add('codecwin');
  const opSel = document.getElementById('codecOp');
  const algoSel = document.getElementById('codecAlgo');
  if(!opSel || !algoSel) return;

  opSel.innerHTML = Object.keys(CODEC_OP_LABEL)
    .map(k => `<option value="${k}">${CODEC_OP_LABEL[k]}</option>`).join('');
  if(!applyCodecTabIntent()){
    opSel.value = 'encode';
    codecState.op = 'encode';
    fillCodecAlgo('');
  }

  opSel.onchange = () => { codecState.op = opSel.value; fillCodecAlgo(''); syncCodecUI(); };
  algoSel.onchange = () => { codecState.algo = algoSel.value; syncCodecUI(); };

  const runBtn = document.getElementById('codecRun');
  if(runBtn) runBtn.onclick = runCodecNow;
  const copyBtn = document.getElementById('codecCopyOut');
  if(copyBtn) copyBtn.onclick = () => copyText(document.getElementById('codecOut').value || '', QI18N.t('tw2.copied_out'));

  // 解密/加密模式单选组
  document.querySelectorAll('input[name=codecDir]').forEach(r => {
    r.onchange = () => { codecState.op = r.value; opSel.value = r.value; syncCodecUI(); };
  });

  // 窗口已打开时，主窗口从「工具」菜单切算法通过 storage 事件实时联动
  if(!window.__codecStorageBound){
    window.__codecStorageBound = true;
    window.addEventListener('storage', (e) => {
      if(e && e.key === 'qing.tool.tab.codec' && e.newValue) applyCodecTabIntent();
    });
  }

  syncCodecUI();
  const inp = document.getElementById('codecIn');
  if(inp) inp.focus();
}

function fillCodecAlgo(prefer){
  const algoSel = document.getElementById('codecAlgo');
  if(!algoSel) return;
  const list = CODEC_ALGO_BY_OP[codecState.op] || [];
  algoSel.innerHTML = list.map(a => `<option value="${a}">${CODEC_ALGO_LABEL[a] || a}</option>`).join('');
  const pick = (prefer && list.indexOf(prefer) >= 0) ? prefer : list[0];
  algoSel.value = pick || '';
  codecState.algo = pick || '';
  if(typeof qsSyncEl === 'function') qsSyncEl(algoSel);
}

function renderCodecSelectors(){
  const opSel = document.getElementById('codecOp');
  if(!opSel) return;
  const curOp = codecState.op || opSel.value || 'encode';
  const curAlgo = codecState.algo || '';
  opSel.innerHTML = Object.keys(CODEC_OP_LABEL)
    .map(k => `<option value="${k}">${CODEC_OP_LABEL[k]}</option>`).join('');
  opSel.value = CODEC_OP_LABEL[curOp] ? curOp : 'encode';
  codecState.op = opSel.value;
  if(typeof qsSyncEl === 'function') qsSyncEl(opSel);
  fillCodecAlgo(curAlgo);
  syncCodecUI();
}

// syncCodecUI 按当前 op/algo 显隐参数区（密钥 / IV / 模式 / 编码）。
function syncCodecUI(){
  const op = codecState.op, algo = codecState.algo;
  const isHash = op === 'hash';
  const isHmac = op === 'hmac';
  const isCipher = op === 'encrypt' || op === 'decrypt';
  const isView = op === 'view';

  show('codecKeyRow', isHmac || isCipher);
  show('codecIvRow', isCipher);
  show('codecModeRow', isCipher);
  show('codecDirRow', isCipher);
  show('codecCharsetRow', !isHash && !isView);
  show('codecRun', true);
  // 输入框提示随操作变化：编码填明文、解码填密文、Hash/HMAC 填待摘要内容
  const inEl = document.getElementById('codecIn');
  if(inEl){
    inEl.placeholder = (op === 'decode') ? QI18N.t('tw2.ph_decode')
      : (op === 'hash' || op === 'hmac') ? QI18N.t('tw2.ph_hash')
      : (op === 'encrypt') ? QI18N.t('tw2.ph_encrypt')
      : (op === 'decrypt') ? QI18N.t('tw2.ph_decrypt')
      : (op === 'view') ? QI18N.t('tw2.ph_view')
      : QI18N.t('tw2.ph_encode');
  }
  const hint = document.getElementById('codecHint');
  if(hint){
    hint.textContent = isHash ? QI18N.t('tw2.hint_hash')
      : isHmac ? QI18N.t('tw2.hint_hmac')
      : isCipher ? QI18N.t('tw2.hint_cipher')
      : isView ? QI18N.t('tw2.hint_view')
      : QI18N.t('tw2.hint_codec');
  }
  // 加密/解密方向与单选同步
  if(isCipher){
    document.querySelectorAll('input[name=codecDir]').forEach(r => {
      r.checked = (r.value === (op === 'decrypt' ? 'decrypt' : 'encrypt'));
    });
  }
}
function show(id, on){
  const el = document.getElementById(id);
  if(el) el.hidden = !on;
}

async function runCodecNow(){
  const op = codecState.op;
  const algo = codecState.algo;
  const input = (document.getElementById('codecIn').value || '');
  const out = document.getElementById('codecOut');
  if(!input){ toast(QI18N.t('tw2.err_empty_in')); return; }
  if(out) out.value = QI18N.t('tw2.processing');

  // JWT / 二维码内容 也走前端本地实现（后端 codecText 不含这两个算法，
  // 复核 P1#7：原来点了必报「不支持的编解码算法」）。
  if(algo === 'jwt' || algo === 'qrcode'){
    try{
      const r = (algo === 'jwt') ? decodeJwtParts(input)
        : (QI18N.t('tw2.qr_raw_prefix') + '\n' + input);
      if(out) out.value = r;
    }catch(e){ if(out) out.value = QI18N.t('tw2.fail_prefix', { msg: e.message || e }); }
    return;
  }

  // 视图类走前端本地实现（纯格式转换，不需要后端）
  if(op === 'view'){
    try{
      const r = runCodecView(algo, input);
      if(out) out.value = r;
    }catch(e){ if(out) out.value = QI18N.t('tw2.fail_prefix', { msg: e.message || e }); }
    return;
  }

  const body = {
    op,
    algo,
    input,
    key: (document.getElementById('codecKey') || {}).value || '',
    iv: (document.getElementById('codecIv') || {}).value || '',
    mode: (document.getElementById('codecMode') || {}).value || 'cbc',
    padding: 'pkcs7',
    charset: (document.getElementById('codecCharset') || {}).value || 'utf-8',
  };
  // 解密时输入是 Base64 密文 → 走 inputB64
  if(body.op === 'decrypt'){
    body.inputB64 = b64Normalize(input);
    body.input = '';
  }
  try{
    const r = await coreFetch(CORE + '/api/codec', {
      method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(body),
    });
    const j = await r.json().catch(()=>({}));
    if(out) out.value = (j && j.ok) ? String(j.output || '') : (QI18N.t('tw2.fail_prefix', { msg: (j && j.error) || QI18N.t('tw2.unknown_err') }));
  }catch(e){
    if(out) out.value = QI18N.t('tw2.fail_prefix', { msg: coreErrText(e) });
  }
}

function b64Normalize(s){
  const t = String(s || '').replace(/[\r\n\t ]/g, '').replace(/-/g, '+').replace(/_/g, '/');
  return t + '='.repeat((4 - t.length % 4) % 4);
}

// decodeJwtParts 解 JWT 的三段（header / payload / signature）。
// 只做**解码展示**，不校验签名 —— 校验需要密钥，那是另一个功能，
// 输出里明确写「未校验签名」，避免让人误以为已验证。
function decodeJwtParts(tok){
  const s = String(tok || '').trim();
  const parts = s.split('.');
  if(parts.length < 2) throw new Error(QI18N.t('tw2.err_bad_jwt'));
  const b64u = (v) => {
    const t = v.replace(/-/g, '+').replace(/_/g, '/');
    return t + '='.repeat((4 - t.length % 4) % 4);
  };
  const dec = (v) => {
    const bin = atob(b64u(v));
    const bytes = new Uint8Array(bin.length);
    for(let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    return new TextDecoder('utf-8').decode(bytes);
  };
  const out = [];
  out.push('=== Header ===');
  try{ out.push(JSON.stringify(JSON.parse(dec(parts[0])), null, 2)); }
  catch(e){ out.push(QI18N.t('tw2.parse_fail', { msg: e.message })); }
  out.push('');
  out.push('=== Payload ===');
  try{ out.push(JSON.stringify(JSON.parse(dec(parts[1])), null, 2)); }
  catch(e){ out.push(QI18N.t('tw2.parse_fail', { msg: e.message })); }
  out.push('');
  out.push('=== Signature ===');
  out.push(parts[2] || QI18N.t('tw2.none_paren'));
  out.push('');
  out.push(QI18N.t('tw2.jwt_warn'));
  return out.join('\n');
}

// runCodecView 是「视图」二级的本地实现（JSON/XML 格式化、转义、URL 参数、时间戳）。
function runCodecView(algo, input){
  switch(algo){
    case 'json_fmt': {
      const o = JSON.parse(input);
      return JSON.stringify(o, null, 2);
    }
    case 'json_esc':
      return JSON.stringify(input).slice(1, -1);
    case 'json_unesc':
      return JSON.parse('"' + input.replace(/"/g, '\\"') + '"');
    case 'xml_fmt': {
      // 极简 XML 缩进：按标签切分后重排，不引入解析器（XML 太宽松，解析器容易直接抛错）
      let depth = 0;
      return String(input).replace(/>\s*</g, '><').replace(/></g, '>\n<').split('\n').map(line => {
        if(/^<\//.test(line)) depth = Math.max(0, depth - 1);
        const pad = '  '.repeat(depth);
        if(/^<[^/!?]/.test(line) && !/\/>$/.test(line) && !/<\/[^>]+>$/.test(line)) depth++;
        return pad + line;
      }).join('\n');
    }
    case 'url_params': {
      const u = new URL(input, 'http://placeholder.local');
      const rows = [];
      u.searchParams.forEach((v, k) => rows.push(k + ' = ' + v));
      return rows.length ? rows.join('\n') : QI18N.t('tw2.no_query_params');
    }
    case 'ts': {
      // 时间戳 ⇄ 时间：纯数字按时间戳解析（秒/毫秒自动判），否则按日期解析
      const t = input.trim();
      if(/^\d{9,13}$/.test(t)){
        const ms = t.length <= 10 ? Number(t) * 1000 : Number(t);
        const d2 = new Date(ms);
        return QI18N.t('tw2.local_time', { val: d2.toLocaleString() }) + '\nISO: ' + d2.toISOString() + '\nUTC: ' + d2.toUTCString();
      }
      const d3 = new Date(t);
      if(isNaN(d3.getTime())) return QI18N.t('tw2.unparseable', { val: t });
      return QI18N.t('tw2.sec_val', { val: Math.floor(d3.getTime() / 1000) }) + '\n' + QI18N.t('tw2.ms_val', { val: d3.getTime() });
    }
    default:
      return QI18N.t('tw2.unknown_view', { algo });
  }
}

// ---------------- 代理终端窗口 ----------------
function initTerminalWindow(){
  document.body.classList.add('terminalwin');
  const run = document.getElementById('termRun');
  const inp = document.getElementById('termCmd');
  if(run) run.onclick = runTerminalCmd;
  if(inp){
    inp.addEventListener('keydown', e => {
      if(e.key === 'Enter' && (e.ctrlKey || e.metaKey)){ e.preventDefault(); runTerminalCmd(); }
    });
    inp.focus();
  }
  const clear = document.getElementById('termClear');
  if(clear) clear.onclick = () => {
    const o = document.getElementById('termOut');
    if(o) o.textContent = '';
  };
}

async function runTerminalCmd(){
  const cmd = (document.getElementById('termCmd').value || '').trim();
  const out = document.getElementById('termOut');
  if(!cmd){ toast(QI18N.t('tw2.err_enter_curl')); return; }
  if(!/^curl(\s|$)/.test(cmd)){ toast(QI18N.t('tw2.err_curl_only')); return; }
  if(out) out.textContent = QI18N.t('tw2.executing');
  try{
    const r = await coreFetch(CORE + '/api/terminal/curl', {
      method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({ cmd }),
    });
    const j = await r.json().catch(()=>({}));
    if(!j || !j.ok){
      if(out) out.textContent = QI18N.t('tw2.fail_prefix', { msg: (j && j.error) || QI18N.t('tw2.unknown_err') });
      return;
    }
    const res = j.result || {};
    const lines = [];
    lines.push(res.method + ' ' + res.url);
    lines.push('→ ' + res.status + ' ' + (res.statusText || '') + '   ' + res.durationMs + 'ms   ' + res.size + 'B'
      + (res.truncated ? QI18N.t('tw2.truncated_paren') : ''));
    lines.push('');
    (res.headers || []).forEach(h => lines.push(h[0] + ': ' + h[1]));
    lines.push('');
    lines.push(res.bodyB64 ? QI18N.t('tw2.bin_resp_omitted', { n: res.size }) : (res.body || QI18N.t('tw2.empty_body_paren')));
    if(out) out.textContent = lines.join('\n');
  }catch(e){
    if(out) out.textContent = QI18N.t('tw2.fail_prefix', { msg: coreErrText(e) });
  }
}

// ---------------- 开发小工具窗口 ----------------
function initDevToolsWindow(){
  document.body.classList.add('devtoolswin');
  let want = 'ts';
  try{
    want = localStorage.getItem('qing.tool.tab.devtools') || 'ts';
    localStorage.removeItem('qing.tool.tab.devtools');
  }catch(e){}
  const tabs = document.querySelectorAll('#dtTabs .dt-tab');
  tabs.forEach(t => {
    t.classList.toggle('on', t.dataset.dt === want);
    t.onclick = () => {
      tabs.forEach(x => x.classList.toggle('on', x === t));
      document.querySelectorAll('#dtBody .dt-pane').forEach(p => {
        p.hidden = p.dataset.dt !== t.dataset.dt;
      });
    };
  });
  tabs.forEach(t => {
    const on = t.dataset.dt === want;
    t.classList.toggle('on', on);
  });
  document.querySelectorAll('#dtBody .dt-pane').forEach(p => { p.hidden = p.dataset.dt !== want; });
  bindClassTabList(document.getElementById('dtTabs'),'.dt-tab','dt','#dtBody .dt-pane',QI18N.t('tw2.devtools_aria'));

  // 时间戳
  const tsBtn = document.getElementById('dtTsRun');
  if(tsBtn) tsBtn.onclick = () => {
    const v = (document.getElementById('dtTsIn').value || '').trim();
    const o = document.getElementById('dtTsOut');
    if(!o) return;
    if(!v){ o.value = QI18N.t('tw2.err_enter_ts'); return; }
    o.value = runCodecView('ts', v);
  };
  const tsNow = document.getElementById('dtTsNow');
  if(tsNow) tsNow.onclick = () => {
    const o = document.getElementById('dtTsOut');
    const d2 = new Date();
    if(o) o.value = QI18N.t('tw2.cur_sec', { val: Math.floor(d2.getTime() / 1000) })
      + '\n' + QI18N.t('tw2.cur_ms', { val: d2.getTime() })
      + '\n' + QI18N.t('tw2.local_time', { val: d2.toLocaleString() });
  };

  // UUID
  const uuidBtn = document.getElementById('dtUuidRun');
  if(uuidBtn) uuidBtn.onclick = () => {
    const n = Math.max(1, Math.min(50, parseInt((document.getElementById('dtUuidCount') || {}).value, 10) || 1));
    const out = [];
    for(let i = 0; i < n; i++) out.push(newUuidV4());
    const o = document.getElementById('dtUuidOut');
    if(o) o.value = out.join('\n');
  };

  // 正则
  const reBtn = document.getElementById('dtReRun');
  if(reBtn) reBtn.onclick = () => {
    const pat = (document.getElementById('dtRePat').value || '');
    const flags = (document.getElementById('dtReFlags').value || 'g');
    const text = (document.getElementById('dtReText').value || '');
    const o = document.getElementById('dtReOut');
    if(!o) return;
    if(!pat){ o.value = QI18N.t('tw2.err_enter_regex'); return; }
    let re;
    try{ re = new RegExp(pat, flags); }
    catch(e){ o.value = QI18N.t('tw2.err_regex_syntax', { msg: e.message }); return; }
    const hits = [];
    if(flags.indexOf('g') >= 0){
      let m2, guard = 0;
      while((m2 = re.exec(text)) !== null){
        hits.push(QI18N.t('tw2.regex_hit', { val: m2[0], idx: m2.index }) + (m2.length > 1 ? QI18N.t('tw2.regex_groups', { val: m2.slice(1).join(' | ') }) : ''));
        if(m2[0] === '') re.lastIndex++;
        if(++guard > 10000) break;
      }
    } else {
      const m2 = re.exec(text);
      if(m2) hits.push(QI18N.t('tw2.regex_hit', { val: m2[0], idx: m2.index }) + (m2.length > 1 ? QI18N.t('tw2.regex_groups', { val: m2.slice(1).join(' | ') }) : ''));
    }
    o.value = hits.length ? (QI18N.t('tw2.regex_hits_n', { n: hits.length }) + '\n\n' + hits.join('\n')) : QI18N.t('tw2.regex_no_hit');
  };
}

function newUuidV4(){
  if(window.crypto && crypto.randomUUID) return crypto.randomUUID();
  const b = new Uint8Array(16);
  (window.crypto || {}).getRandomValues ? crypto.getRandomValues(b) : b.forEach((_, i) => b[i] = Math.floor(Math.random() * 256));
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  const h = Array.from(b).map(x => x.toString(16).padStart(2, '0')).join('');
  return h.slice(0, 8) + '-' + h.slice(8, 12) + '-' + h.slice(12, 16) + '-' + h.slice(16, 20) + '-' + h.slice(20);
}

// ---------------- IP 查询窗口 ----------------
function initIPQueryWindow(){
  document.body.classList.add('ipquerywin');
  const btn = document.getElementById('ipqRun');
  if(btn) btn.onclick = () => runIPQuery(false);
  const localBtn = document.getElementById('ipqLocal');
  if(localBtn) localBtn.onclick = () => runIPQuery(true);
  const inp = document.getElementById('ipqInput');
  if(inp){
    inp.addEventListener('keydown', (e) => {
      if(e.key === 'Enter'){ e.preventDefault(); runIPQuery(false); }
    });
  }
  const consumePrefill = () => {
    let pre = '';
    try{
      pre = localStorage.getItem('qing.tool.tab.ipquery') || '';
      if(pre) localStorage.removeItem('qing.tool.tab.ipquery');
    }catch(_e){}
    if(pre && inp){
      inp.value = pre;
      runIPQuery(false);
      return true;
    }
    return false;
  };
  window.addEventListener('storage', (ev) => {
    if(ev.key === 'qing.tool.tab.ipquery' && ev.newValue) consumePrefill();
  });
  if(!consumePrefill()) runIPQuery(true);
}

async function runIPQuery(localOnly){
  const out = document.getElementById('ipqOut');
  const q = localOnly ? '' : ((document.getElementById('ipqInput') || {}).value || '').trim();
  if(out) out.textContent = QI18N.t('tw2.querying');
  try{
    const url = CORE + '/api/ipquery' + (q ? ('?q=' + encodeURIComponent(q)) : '');
    const r = await coreFetch(url, { cache:'no-store' });
    if(!r.ok) throw new Error('HTTP ' + r.status);
    const j = await r.json();
    if(!j || !j.ok){ if(out) out.textContent = QI18N.t('tw2.fail_prefix', { msg: (j && j.error) || QI18N.t('tw2.unknown_err') }); return; }
    const lines = [];
    if(j.query){
      const info = j.info || {};
      lines.push(QI18N.t('tw2.ip_res_title', { q: j.query }));
      if(info.ip && info.ip !== j.query) lines.push(QI18N.t('tw2.ip_resolved', { val: info.ip }));
      if(info.version || info.scope) lines.push(QI18N.t('tw2.ip_type', { val: [info.version, info.scope].filter(Boolean).join(' · ') }));
      if(info.location) lines.push(QI18N.t('tw2.ip_loc', { val: info.location }));
      if(info.isp) lines.push(QI18N.t('tw2.ip_isp', { val: info.isp }));
      if(info.org && info.org !== info.isp) lines.push(QI18N.t('tw2.ip_org', { val: info.org }));
      if(info.asn) lines.push('    ASN：' + info.asn);
      if((info.ptr || []).length) lines.push(QI18N.t('tw2.ip_ptr', { val: info.ptr.join(', ') }));
      if((j.resolved || []).length > 1) lines.push(QI18N.t('tw2.ip_all_res', { val: j.resolved.join(', ') }));
      if(j.lookupError) lines.push(QI18N.t('tw2.ip_lookup_err', { val: j.lookupError }));
      if(j.note) lines.push(QI18N.t('tw2.ip_note', { val: j.note }));
      lines.push('');
    }
    lines.push(QI18N.t('tw2.ip_local_ifaces'));
    (j.interfaces || []).forEach(it => {
      lines.push('[' + (it.flags || []).join(',') + '] ' + it.name);
      (it.addrs || []).forEach(a => lines.push('    ' + a));
    });
    if(out) out.textContent = lines.join('\n');
  }catch(e){
    if(out) out.textContent = QI18N.t('tw2.fail_prefix', { msg: coreErrText(e) });
  }
}

// ---------------- cURL 选项窗口 ----------------
const CURL_OPT_KEY = 'qing.curl.opts';
const CURL_OPT_DEFAULT = { cookie:true, compressed:true, escape:true, longForm:false, includeHeaders:true };
function curlOptLoad(){
  try{
    const raw = localStorage.getItem(CURL_OPT_KEY);
    if(!raw) return { ...CURL_OPT_DEFAULT };
    const o = JSON.parse(raw);
    return { ...CURL_OPT_DEFAULT, ...(o && typeof o === 'object' ? o : {}) };
  }catch(e){ return { ...CURL_OPT_DEFAULT }; }
}
function curlOptSave(o){
  try{ localStorage.setItem(CURL_OPT_KEY, JSON.stringify(o)); }catch(e){}
}
function initCurlOptWindow(){
  document.body.classList.add('curloptwin');
  const cur = curlOptLoad();
  document.querySelectorAll('#coBody input[type=checkbox]').forEach(cb => {
    const k = cb.dataset.k;
    cb.checked = !!cur[k];
    cb.onchange = () => {
      const o = curlOptLoad();
      o[k] = cb.checked;
      curlOptSave(o);
      toast(cb.checked ? QI18N.t('tw2.rp_saved_on', { label: cb.dataset.label }) : QI18N.t('tw2.rp_saved_off', { label: cb.dataset.label }));
    };
  });
  const reset = document.getElementById('coReset');
  if(reset) reset.onclick = () => {
    curlOptSave({ ...CURL_OPT_DEFAULT });
    document.querySelectorAll('#coBody input[type=checkbox]').forEach(cb => {
      cb.checked = !!CURL_OPT_DEFAULT[cb.dataset.k];
    });
    toast(QI18N.t('tw2.rp_reset_done'));
  };
}

// ---------------- 反向代理窗口 ----------------
let rpState = { cfg: { enabled:false, rules:[] }, dirty:false };

async function rpDeleteRules(ids){
  const uniq = Array.from(new Set((ids || []).filter(Boolean)));
  if(!uniq.length) return;
  const msg = uniq.length === 1
    ? (QI18N.t('tw2.rp_del_one_cfm', { name: ((rpState.cfg.rules.find(x => x.id === uniq[0]) || {}).name) || '' }))
    : (QI18N.t('tw2.rp_del_n_cfm', { n: uniq.length }));
  const ok = await openConfirm({ text: msg, okText:QI18N.t('common.delete') });
  if(!ok) return;
  const set = new Set(uniq);
  rpState.cfg.rules = rpState.cfg.rules.filter(x => !set.has(x.id));
  await rpSave(uniq.length === 1 ? QI18N.t('tw2.rp_deleted') : QI18N.t('tw2.rp_deleted_n', { n: uniq.length }));
  if(window.QLIST && QLIST.clearSelected) QLIST.clearSelected('rpBody');
}

function rpVisibleSelectedIds(fallbackId){
  const list = (window.QLIST && QLIST.getVisibleSelected) ? QLIST.getVisibleSelected('rpBody') : [];
  if(list.length) return list;
  return fallbackId ? [fallbackId] : [];
}

async function rpToggleRules(ids, want){
  const set = new Set((ids || []).filter(Boolean));
  if(!set.size) return;
  let count = 0;
  rpState.cfg.rules.forEach(r => { if(r && set.has(r.id)){ r.enabled = !!want; count++; } });
  if(!count) return;
  await rpSave(want ? QI18N.t('tw2.rp_enabled_n', { n: count }) : QI18N.t('tw2.rp_disabled_n', { n: count }));
}

function rpOpenRowMenu(id, x, y){
  const m = document.getElementById('rpMenu');
  const rule = rpState.cfg.rules.find(r => r.id === id);
  if(!m || !rule) return;
  const selIds = rpVisibleSelectedIds(id);
  const multi = selIds.length > 1;
  const targets = rpState.cfg.rules.filter(r => selIds.indexOf(r.id) >= 0);
  const allOn = targets.length > 0 && targets.every(r => !!r.enabled);
  const I = (act, label, sc, opt) => Object.assign({ label, sc: sc || '', attr:{ 'data-act': act }, always: true }, opt || {});
  m.innerHTML = menuRender([
    I('toggle', QI18N.t(allOn ? 'rl.disable' : 'rl.enable'), 'Space'),
    { sep: true },
    I('edit', QI18N.t('fx.edit'), 'Enter', { disabled: multi, why: QI18N.t('ssl.why_multi_edit') }),
    I('dup', QI18N.t('ssl.menu_dup'), 'Ctrl+D', { disabled: multi, why: QI18N.t('ssl.why_multi_dup') }),
    { sep: true },
    I('del', QI18N.t('common.delete'), 'Delete'),
  ], {}, { cls:'mi', noTick:true, scClass:'sc', disClass:'dis' }).html;
  m.dataset.rid = id;
  m.classList.add('show');
  ctxPlace(m, x, y, 8);
  if(window.LAYER && LAYER.sync) LAYER.sync();
}

async function initReverseProxyWindow(){
  document.body.classList.add('reverseproxywin');
  qlistAttach('rpBody');
  if(window.QLIST && QLIST.bindRows){
    QLIST.bindRows('rpBody', {
      multi: true,
      getId: tr => tr.getAttribute('data-rid') || '',
      onEnter: id => rpOpenEdit(id),
      onDelete: ids => rpDeleteRules(ids)
    });
  }
  await rpLoad();
  rpRender();
  const add = document.getElementById('rpAdd');
  if(add) add.onclick = () => rpOpenEdit(null);
  const on = document.getElementById('rpEnabled');
  if(on) on.onchange = async () => {
    rpState.cfg.enabled = !!on.checked;
    await rpSave(QI18N.t(on.checked ? 'tw2.rp_on' : 'tw2.rp_off'));
  };
  const search = document.getElementById('rpSearch');
  if(search) search.oninput = () => rpRender();
  const tbody = document.getElementById('rpBody');
  if(tbody){
    tbody.addEventListener('dblclick', e => {
      if(e.target.closest('input,button')) return;
      const tr = e.target.closest('tr[data-rid]');
      if(tr) rpOpenEdit(tr.dataset.rid);
    });
    tbody.addEventListener('contextmenu', e => {
      const tr = e.target.closest('tr[data-rid]');
      if(!tr) return;
      e.preventDefault();
      rpOpenRowMenu(tr.dataset.rid, e.clientX, e.clientY);
    });
  }
  const menu = document.getElementById('rpMenu');
  if(menu && !menu._bound){
    menu._bound = true;
    menu.addEventListener('click', async e => {
      const mi = e.target.closest('.mi[data-act]');
      if(!mi) return;
      if(mi.classList.contains('dis')){ if(mi.dataset.why) toast(mi.dataset.why); return; }
      const act = mi.dataset.act;
      const id = menu.dataset.rid || '';
      const selIds = rpVisibleSelectedIds(id);
      menu.classList.remove('show');
      if(window.LAYER && LAYER.closeById) LAYER.closeById('rpMenu');
      if(act === 'del' || act === 'delSel'){
        await rpDeleteRules(selIds.length ? selIds : [id]);
        return;
      }
      if(act === 'toggle'){
        const targets = rpState.cfg.rules.filter(r => selIds.indexOf(r.id) >= 0);
        if(!targets.length) return;
        const allOn = targets.every(r => !!r.enabled);
        await rpToggleRules(selIds, !allOn);
        return;
      }
      const rule = rpState.cfg.rules.find(x => x.id === id);
      if(!rule) return;
      if(act === 'edit'){
        rpOpenEdit(id);
      } else if(act === 'dup'){
        const cp = Object.assign({}, rule, {
          id: 'rp_' + Date.now().toString(36) + Math.random().toString(36).slice(2, 5),
          name: QI18N.t('ssl.copy_suffix', { name: rule.name || QI18N.t('ssl.unnamed') }),
          runtimePort: 0,
          runtimeErr: ''
        });
        rpState.cfg.rules.push(cp);
        await rpSave(QI18N.t('up.duplicated'));
      }
    });
  }
  if(!window._rpKeysBound){
    window._rpKeysBound = true;
    document.addEventListener('keydown', async e => {
      if(!document.body.classList.contains('reverseproxywin')) return;
      const dlg = document.getElementById('rpDlg');
      if(dlg && dlg.classList.contains('show')) return;
      const ae = document.activeElement;
      const tag = (ae && ae.tagName) || '';
      if(tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || (ae && ae.isContentEditable)) return;
      const selIds = rpVisibleSelectedIds('');
      if(!selIds.length) return;
      const ctrl = e.ctrlKey || e.metaKey;
      const kl = String(e.key || '').toLowerCase();
      if(e.key === ' ' || e.key === 'Spacebar'){
        e.preventDefault();
        const targets = rpState.cfg.rules.filter(r => selIds.indexOf(r.id) >= 0);
        if(!targets.length) return;
        await rpToggleRules(selIds, !targets.every(r => !!r.enabled));
        return;
      }
      if(ctrl && !e.shiftKey && kl === 'd'){
        e.preventDefault();
        if(selIds.length > 1){ toast(QI18N.t('ssl.why_multi_dup')); return; }
        const rule = rpState.cfg.rules.find(x => x.id === selIds[0]);
        if(!rule) return;
        const cp = Object.assign({}, rule, {
          id: 'rp_' + Date.now().toString(36) + Math.random().toString(36).slice(2, 5),
          name: QI18N.t('ssl.copy_suffix', { name: rule.name || QI18N.t('ssl.unnamed') }),
          runtimePort: 0,
          runtimeErr: ''
        });
        rpState.cfg.rules.push(cp);
        await rpSave(QI18N.t('up.duplicated'));
      }
    });
  }
}

async function rpLoad(){
  try{
    const r = await fetch(CORE + '/api/reverseproxy', { cache:'no-store' });
    if(r.ok){
      const j = await r.json();
      rpState.cfg = { enabled: !!j.enabled, rules: Array.isArray(j.rules) ? j.rules : [] };
      rpState.dirty = false;
    }
  }catch(e){ toast(QI18N.t('tw2.rp_read_fail', { msg: e.message || e })); }
}

function rpRender(){
  qlistAttach('rpBody');
  const cfg = rpState.cfg;
  const on = document.getElementById('rpEnabled');
  if(on) on.checked = !!cfg.enabled;
  const tbody = document.getElementById('rpBody');
  const empty = document.getElementById('rpEmpty');
  const stat = document.getElementById('rpStat');
  const searchEl = document.getElementById('rpSearch');
  const q = searchEl ? String(searchEl.value || '').trim().toLowerCase() : '';
  if(!tbody) return;
  const total = cfg.rules.length;
  const list = q ? cfg.rules.filter(r => {
    const port = String(r.runtimePort || r.listenPort || '');
    const hay = ((r.name || '') + ' ' + (r.protocol || '') + ' ' + port + ' ' + (r.remote || '')).toLowerCase();
    return hay.indexOf(q) >= 0;
  }) : cfg.rules;
  if(stat){
    stat.textContent = q ? QI18N.t('tw2.rp_stat_filt', { shown: list.length, total }) : QI18N.t('tw2.rp_stat_all', { total });
  }
  if(!list.length){
    tbody.innerHTML = '';
    if(empty){
      empty.textContent = QI18N.t(q ? 'tw2.rp_empty_filt' : 'tw2.rp_empty_none');
      empty.classList.add('show');
    }
    return;
  }
  if(empty) empty.classList.remove('show');
  tbody.innerHTML = list.map((r, i) => {
    const port = r.runtimePort || r.listenPort || QI18N.t('tw2.rp_port_auto');
    const err = r.runtimeErr ? `<span class="rp-err" data-tip="${esc(r.runtimeErr)}">${esc(QI18N.t('tw2.rp_start_fail'))}</span>` : '';
    return `<tr data-rid="${esc(r.id)}" class="${r.enabled ? '' : 'off'}">`
      + `<td class="qlist-chk"><input type="checkbox" data-rchk="${esc(r.id)}" ${r.enabled ? 'checked' : ''}></td>`
      + `<td>${esc(r.name || QI18N.t('ssl.unnamed'))}</td>`
      + `<td>${esc(r.protocol || 'http')}</td>`
      + `<td>${esc(String(port))}</td>`
      + `<td>${esc(r.remote || '')} ${err}</td>`
      + `<td class="rp-act"><button class="qlist-act-btn" data-redit="${esc(r.id)}" type="button">${esc(QI18N.t('fx.edit'))}</button>`
      + ` <button class="qlist-act-btn danger" data-rdel="${esc(r.id)}" type="button">${esc(QI18N.t('common.delete'))}</button></td>`
      + `</tr>`;
  }).join('');
  if(window.QLIST && QLIST.syncRows) QLIST.syncRows('rpBody');

  tbody.querySelectorAll('[data-rchk]').forEach(cb => {
    cb.onchange = async () => {
      const rule = rpState.cfg.rules.find(x => x.id === cb.dataset.rchk);
      if(!rule) return;
      rule.enabled = cb.checked;
      await rpSave(cb.checked ? QI18N.t('tw2.rp_rule_on', { name: rule.name || '' }) : QI18N.t('tw2.rp_rule_off', { name: rule.name || '' }));
    };
  });
  tbody.querySelectorAll('[data-redit]').forEach(b => {
    b.onclick = () => rpOpenEdit(b.dataset.redit);
  });
  tbody.querySelectorAll('[data-rdel]').forEach(b => {
    b.onclick = async () => {
      const id = b.dataset.rdel;
      const rule = rpState.cfg.rules.find(x => x.id === id);
      const ok = await openConfirm({ text: QI18N.t('tw2.rp_del_one_cfm', { name: (rule && rule.name) || '' }), okText:QI18N.t('common.delete') });
      if(!ok) return;
      rpState.cfg.rules = rpState.cfg.rules.filter(x => x.id !== id);
      await rpSave(QI18N.t('tw2.rp_deleted'));
    };
  });
}

async function rpSave(okMsg){
  try{
    const r = await coreFetch(CORE + '/api/reverseproxy', {
      method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(rpState.cfg),
    });
    const j = await r.json().catch(()=>({}));
    if(j && j.config) rpState.cfg = { enabled: !!j.config.enabled, rules: j.config.rules || [] };
    if(j && j.ok === false){
      // 监听失败：配置已存盘但某条起不来，必须明确告知
      toast(QI18N.t('tw2.rp_partial_fail', { msg: (j.error || '').slice(0, 160) }));
    } else if(okMsg){
      toast(okMsg);
    }
    rpRender();
    return !!(j && j.ok !== false);
  }catch(e){
    toast(QI18N.t('up.save_fail', { msg: coreErrText(e) }));
    return false;
  }
}

// rpOpenEdit 打开规则编辑弹窗（新建传 null）。
function rpOpenEdit(id){
  const rule = id ? rpState.cfg.rules.find(x => x.id === id) : null;
  const isNew = !rule;
  const dlg = document.getElementById('rpRuleDlg');
  if(!dlg) return;
  document.getElementById('rpRuleDlgTitle').textContent = QI18N.t(isNew ? 'tw2.rp_dlg_new' : 'tw2.rp_dlg_edit');
  document.getElementById('rpRuleName').value = rule ? (rule.name || '') : '';
  document.getElementById('rpRuleProto').value = rule ? (rule.protocol || 'http') : 'http';
  document.getElementById('rpRulePort').value = rule ? (rule.listenPort || '') : '';
  document.getElementById('rpRuleRemote').value = rule ? (rule.remote || '') : '';
  document.getElementById('rpRulePreserveHost').checked = !!(rule && rule.preserveHost);
  document.getElementById('rpRuleDlgErr').textContent = '';
  dlg.dataset.rid = id || '';
  // ：记一份原始值，关闭时判「有没有改动」（用户定板：✕ 要未保存确认）
  rpState.dirty = false;
  rpState.snapshot = rpFormSnapshot();
  document.getElementById('rpRuleOverlay').classList.add('show');
  dlg.classList.add('show');
  setTimeout(()=>{ try{ document.getElementById('rpRuleName').focus(); }catch(e){} }, 0);
}

// rpFormSnapshot 取当前表单的「可比较快照」，用于脏判定。
function rpFormSnapshot(){
  const g = (id)=>{ const el = document.getElementById(id); return el ? String(el.value || '').trim() : ''; };
  const c = (id)=>{ const el = document.getElementById(id); return !!(el && el.checked); };
  return [g('rpRuleName'), g('rpRuleProto'), g('rpRulePort'), g('rpRuleRemote'),
          c('rpRulePreserveHost') ? '1' : '0'].join('\u0001');
}

function rpIsDirty(){
  const dlg = document.getElementById('rpRuleDlg');
  if(!dlg || !dlg.classList.contains('show')) return false;
  return rpFormSnapshot() !== (rpState.snapshot || '');
}

function rpCloseDlg(){
  document.getElementById('rpRuleOverlay').classList.remove('show');
  const dlg = document.getElementById('rpRuleDlg');
  if(dlg) dlg.classList.remove('show');
  rpState.dirty = false;
  rpState.snapshot = '';
}

// requestCloseRpRule 是「✕ / Esc / 点遮罩」的统一入口：有改动先确认（四件套口径）。
async function requestCloseRpRule(){
  if(!rpIsDirty()){ rpCloseDlg(); return; }
  const ok = await openConfirm({ text:QI18N.t('tw2.rp_discard_cfm'), okText:QI18N.t('up.discard_btn') });
  if(ok) rpCloseDlg();
}

async function rpSubmit(){
  const id = document.getElementById('rpRuleDlg').dataset.rid || '';
  const name = (document.getElementById('rpRuleName').value || '').trim();
  const protocol = document.getElementById('rpRuleProto').value || 'http';
  const portRaw = (document.getElementById('rpRulePort').value || '').trim();
  const remote = (document.getElementById('rpRuleRemote').value || '').trim();
  const preserveHost = !!document.getElementById('rpRulePreserveHost').checked;
  const errEl = document.getElementById('rpRuleDlgErr');

  if(!name){ if(errEl) errEl.textContent = QI18N.t('tw2.rp_err_name'); return; }
  if(!remote){ if(errEl) errEl.textContent = QI18N.t('tw2.rp_err_remote'); return; }
  let listenPort = 0;
  if(portRaw){
    listenPort = parseInt(portRaw, 10);
    if(!(listenPort > 0 && listenPort <= 65535)){ if(errEl) errEl.textContent = QI18N.t('tw2.rp_err_port'); return; }
  }

  const next = {
    id: id || '',
    name, protocol, listenPort, remote, preserveHost,
    enabled: true,
  };
  if(id){
    const i = rpState.cfg.rules.findIndex(x => x.id === id);
    if(i >= 0) rpState.cfg.rules[i] = { ...rpState.cfg.rules[i], ...next };
  } else {
    rpState.cfg.rules.push(next);
  }
  const ok = await rpSave(QI18N.t(id ? 'fx.saved' : 'tw2.rp_created'));
  if(ok) rpCloseDlg();
  else if(errEl) errEl.textContent = QI18N.t('tw2.rp_save_fail_hint');
}

function bindReverseProxyDlg(){
  const dlg = document.getElementById('rpRuleDlg');
  if(!dlg || dlg.dataset.bound) return;
  dlg.dataset.bound = '1';
  // 四件套关闭：底部取消 / 右上角✕ / 点遮罩 / Esc
  document.getElementById('rpRuleCancel').onclick = requestCloseRpRule;
  document.getElementById('rpRuleCloseX').onclick = requestCloseRpRule;
  document.getElementById('rpRuleOk').onclick = rpSubmit;
  document.getElementById('rpRuleOverlay').onclick = requestCloseRpRule;
  // Esc：只在弹窗打开时接管，且让位给更上层的确认框
  document.addEventListener('keydown', (e)=>{
    if(e.key !== 'Escape') return;
    if(!dlg.classList.contains('show')) return;
    if(document.getElementById('cfmDlg')?.classList.contains('show')) return;
    e.preventDefault();
    e.stopPropagation();
    requestCloseRpRule();
  }, true);
  if(window.QSAVE) QSAVE.register('rpRuleDlg', () => dlg.classList.contains('show'), rpSubmit);
}
