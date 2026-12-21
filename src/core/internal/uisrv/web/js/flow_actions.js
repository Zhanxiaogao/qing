// ---------- 重发自定义弹窗 ----------
function rpDlgOpen(){
  const d = $('#rpDlg'); if(!d) return;
  const flows = (typeof selectedVisibleFlows === 'function') ? selectedVisibleFlows() : (curFlow() ? [curFlow()] : []);
  const titleEl = d.querySelector('.rpd-head > span:not(.spacer)');
  if(titleEl) titleEl.textContent = flows.length > 1 ? QI18N.t('fa.batch_resend_title', { n: flows.length }) : QI18N.t('fa.resend');
  $('#rpCount').value = '1';
  $('#rpDelay').value = '0';
  $('#rpInterval').value = '0';
  $('#rpProxy').value = '';
  $('#rpPool').checked = true;
  const w = $('#rpWarn'); if(w) w.textContent = '';
  $('#rpOverlay').classList.add('show');
  d.classList.add('show');
  setTimeout(()=>{ const c = $('#rpCount'); if(c){ c.focus(); c.select(); } }, 30);
}
function rpDlgClose(){
  const d = $('#rpDlg'); if(d) d.classList.remove('show');
  const o = $('#rpOverlay'); if(o) o.classList.remove('show');
}
async function rpDlgSubmit(){
  const flows = (typeof selectedVisibleFlows === 'function') ? selectedVisibleFlows() : (curFlow() ? [curFlow()] : []);
  const w = $('#rpWarn');
  if(!flows.length){ rpDlgClose(); return; }
  const cnt = parseInt($('#rpCount').value, 10);
  if(!(cnt >= 1)){ if(w) w.innerHTML = qSvg('ic_warning') + ' ' + esc(QI18N.t('fa.count_min_1')); return; }
  if(cnt > 100){ if(w) w.innerHTML = qSvg('ic_warning') + ' ' + esc(QI18N.t('fa.count_max_100')); return; }
  if(flows.length > 1){
    const playableCount = flows.filter(x => replayBlockReason(x) === '').length;
    if(playableCount * cnt > 100){
      if(w) w.innerHTML = qSvg('ic_warning') + ' ' + esc(QI18N.t('fa.total_max_100', { a: playableCount, b: cnt, total: playableCount * cnt }));
      return;
    }
  }
  const serial = !$('#rpPool').checked;
  rpDlgClose();
  await replayFlowsN(flows, cnt, parseInt($('#rpDelay').value, 10) || 0,
                     parseInt($('#rpInterval').value, 10) || 0,
                     $('#rpProxy').value === 'direct', !serial);
}

// ---------- 切换IP ----------
// 只列**真实网卡**地址：回环 127.0.0.1 不再出现在列表里（用户要求去掉「仅本机代理」），
// 因为「切到 127.0.0.1」对手机抓包场景毫无意义，而列在最上面会让人误以为是默认值。
let _ipCache = [];
async function ipMenuOpen(anchorEl){
  const menu = $('#ipMenu'); if(!menu) return;
  let d = null;
  try{ const r = await fetch(CORE + '/api/network', {cache:'no-store'}); if(r.ok) d = await r.json(); }catch(e){}
  const cfg = (d && d.config) || {};
  const cur = String(cfg.listenIP || '');
  const all = (d && d.ips) || [];
  const list = all.filter(x => x && x.ip && !x.isLoopback);
  _ipCache = list;
  if(!list.length){
    menu.innerHTML = '<div class="item disabled"><span class="tick"></span><span>' + esc(QI18N.t('fa.no_nic_ip')) + '</span></div>';
  } else {
    // 「默认选中第一个」：当前监听不在列表里（典型是 127.0.0.1）时，
    // 把第一项标成选中态 —— 提示用户现在其实没在任何一个网卡上监听。
    const idx0 = list.findIndex(x => x.ip === cur);
    const mark = idx0 >= 0 ? idx0 : 0;
    menu.innerHTML = list.map((x, i) =>
      `<div class="item" data-ip="${x.ip}"><span class="tick">${i === mark ? '✓' : ''}</span>` +
      `<span>${x.ip}${x.iface ? ('  (' + x.iface + ')') : ''}` +
      `${x.isPrivate ? esc(QI18N.t('fa.lan_suffix')) : ''}${(idx0 < 0 && i === 0) ? esc(QI18N.t('fa.not_listening_nic')) : ''}</span></div>`
    ).join('');
  }
  menu.classList.add('show');
  const r2 = anchorEl.getBoundingClientRect();
  const mw = menu.offsetWidth || 220, mh = menu.offsetHeight || 120;
  menu.style.left = Math.max(4, Math.min(r2.left, innerWidth - mw - 8)) + 'px';
  menu.style.top  = Math.min(r2.bottom + 2, innerHeight - mh - 8) + 'px';
}
function ipMenuClose(){ const m = $('#ipMenu'); if(m) m.classList.remove('show'); }
async function ipMenuApply(ip){
  ipMenuClose();
  if(!ip) return;
  try{
    const cr = await coreFetch(CORE + '/api/proxy/config', {cache:'no-store'});
    const cj = cr.ok ? await cr.json() : null;
    const c = (cj && (cj.config || cj)) || {};
    const r = await coreFetch(CORE + '/api/proxy/config', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ listenIP: ip, port: c.port || 9000 }),
    });
    const d = await r.json().catch(()=>({}));
    if(d && d.ok !== false){
      updateCaptureUI(true, ip + ':' + (c.port || 9000));
      toast(QI18N.t('fa.switched_ip', { ip: ip }));
    } else {
      toast((d && d.error) || QI18N.t('fa.switch_failed'));
    }
  }catch(e){ toast(QI18N.t('fa.switch_failed_msg', { msg: coreErrText(e) })); }
}

// ---------- 修改端口号 ----------
let portDlgBase = '';
function portDlgOpen(){
  const d = $('#portDlg'); if(!d) return;
  const cur = ($('#captureAddr') && $('#captureAddr').textContent || '').split(':').pop();
  $('#portInput').value = /^\d+$/.test(cur) ? cur : '9000';
  portDlgBase = String($('#portInput').value || '');
  const w = $('#portWarn'); if(w) w.textContent = '';
  $('#portOverlay').classList.add('show');
  d.classList.add('show');
  setTimeout(()=>{ const i = $('#portInput'); if(i){ i.focus(); i.select(); } }, 30);
}
function portDlgClose(){
  const d = $('#portDlg'); if(d) d.classList.remove('show');
  const o = $('#portOverlay'); if(o) o.classList.remove('show');
  portDlgBase = '';
}
function portDlgDirty(){
  const d = $('#portDlg');
  if(!d || !d.classList.contains('show') || !portDlgBase) return false;
  return String($('#portInput').value || '') !== portDlgBase;
}
async function requestClosePortDlg(){
  if(!portDlgDirty()){ portDlgClose(); return; }
  const ok = await openConfirm({ text: QI18N.t('fa.port_unsaved_confirm'), okText: QI18N.t('common.discard_and_close') });
  if(ok) portDlgClose();
}
function portRandomFill(){
  // 8000~9999 的四位随机端口（用户指定的范围）
  const p = 8000 + Math.floor(Math.random() * 2000);
  $('#portInput').value = String(p);
  const w = $('#portWarn'); if(w) w.textContent = '';
}
async function portDlgSubmit(opts){
  const keepOpen = !!(opts && opts.close === false);
  const w = $('#portWarn');
  const v = String($('#portInput').value || '').trim();
  if(!/^\d+$/.test(v)){ if(w) w.innerHTML = qSvg('ic_warning') + ' ' + esc(QI18N.t('fa.port_must_number')); return; }
  const p = parseInt(v, 10);
  if(!(p >= 1 && p <= 65535)){ if(w) w.innerHTML = qSvg('ic_warning') + ' ' + esc(QI18N.t('fa.port_range')); return; }
  try{
    const cr = await coreFetch(CORE + '/api/proxy/config', {cache:'no-store'});
    const cj = cr.ok ? await cr.json() : null;
    const c = (cj && (cj.config || cj)) || {};
    const r = await coreFetch(CORE + '/api/proxy/config', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ listenIP: c.listenIP || '127.0.0.1', port: p }),
    });
    const d = await r.json().catch(()=>({}));
    if(d && d.ok !== false){
      updateCaptureUI(true, (c.listenIP || '127.0.0.1') + ':' + p);
      toast(QI18N.t('fa.port_changed', { port: p }));
      portDlgBase = String($('#portInput').value || '');
      if(!keepOpen) portDlgClose();
    } else if(w){ w.innerHTML = qSvg('ic_warning') + ' ' + esc((d && d.error) || QI18N.t('fa.modify_failed')); }
  }catch(e){ if(w) w.innerHTML = qSvg('ic_warning') + ' ' + esc(coreErrText(e)); }
}

// 绑定一次
(function bindRound17Once(){
  // 注意：#btnRefreshAddr 的点击**不在这里绑** —— 它的处理器在 bindCaptureToggle 里
  // 就地改掉了（onclick 是单值属性，两处都赋值只会互相覆盖）。
  const portBtn = $('#btnEditPort');
  if(portBtn) portBtn.onclick = (e)=>{ e.stopPropagation(); portDlgOpen(); };
  const ipMenu = $('#ipMenu');
  if(ipMenu) ipMenu.addEventListener('click', (e)=>{
    const it = e.target.closest('[data-ip]'); if(!it) return;
    ipMenuApply(it.dataset.ip);
  });
  document.addEventListener('click', (e)=>{
    if(!e.target.closest('#ipMenu') && !(e.target.closest('#btnRefreshAddr'))) ipMenuClose();
  });
  const set = (id, ev, fn)=>{ const el = $(id); if(el) el.addEventListener(ev, fn); };
  set('#rpCancel', 'click', rpDlgClose);
  set('#rpOk', 'click', rpDlgSubmit);
  set('#rpOverlay', 'click', rpDlgClose);
  set('#portOk', 'click', () => portDlgSubmit({ close: true }));
  set('#portOverlay', 'click', requestClosePortDlg);
  QSAVE.register('portDlg', function(){
    const d = $('#portDlg');
    return !!(d && d.classList.contains('show'));
  }, function(){ portDlgSubmit({ close: false }); });
  set('#portRandom', 'click', portRandomFill);
  const q = $('#portQuick');
  if(q) q.addEventListener('click', (e)=>{
    const b = e.target.closest('[data-port]'); if(!b) return;
    $('#portInput').value = b.dataset.port;
    const w = $('#portWarn'); if(w) w.textContent = '';
  });
  document.addEventListener('keydown', (e)=>{
    if(e.key !== 'Escape') return;
    if($('#rpDlg') && $('#rpDlg').classList.contains('show')){ rpDlgClose(); return; }
    if($('#portDlg') && $('#portDlg').classList.contains('show')){ requestClosePortDlg(); return; }
    ipMenuClose();
  });
})();


// 见 SPEC/ref §10
//
// 三条契约（用户定板 + 内核实现，见 proxy/replay.go 文件头）：
// 1. 重放**不经过**重写规则与断点 —— 「看到什么就发什么」；
// 2. 每一次重发都会**新产生一条会话**进列表（带 replay 标记），失败也会上屏；
// 3. 抓包暂停时也能重发（重放自己发请求，不依赖系统代理）。
//
// 取数据的两条路径：
// - **调试 tab**：会话在内核里，直接把 id 交给内核（`{ids:[..]}`）——
// 内核那份连「展示文本无法还原的原始字节」都在，比界面回传更准；
// - **历史批次 tab**：内核里早就没有这条会话了，只能由界面把本地存档
// 拼成 spec（`{spec:{...}}`）发上去。因此存档必须留下原始字节：
// HIST_BIG_FIELDS 里带上了 reqBodyRaw（否则 gzip/二进制正文会发错且不报错）。
// ============================================================

// replayBlockReason 返回「这条会话为什么不能重发」，空串表示可以。
function replayBlockReason(f){
  if(!f) return QI18N.t('fa.no_flow_selected');
  if(f.isWebSocket) return QI18N.t('fa.ws_no_resend');
  if(f.method === 'CONNECT' || f.tunnel || f.scheme === 'socks5') return QI18N.t('fa.tunnel_no_resend');
  const url = (typeof flowURL === 'function' ? flowURL(f) : '') || f.url || '';
  if(!/^https?:\/\//i.test(url)) return '该会话没有可重发的 http(s) URL';
  return '';
}

// specFromLocalFlow 用本地存档拼出重发请求（历史批次 / 导入数据走这条）。
function specFromLocalFlow(f){
  const raw = f.reqBodyRaw || f.reqBodyBase64 || '';
  const spec = {
    method: f.method || 'GET',
    url: (typeof flowURL === 'function' ? flowURL(f) : '') || f.url || '',
    headers: Array.isArray(f.reqHeaders) ? f.reqHeaders : [],
  };
  if(f.protocol) spec.protocol = f.protocol;
  // 原始字节优先：gzip 过的正文、二进制正文只有它能逐字节还原（见 proxy/replay.go）
  if(raw) spec.bodyBase64 = raw; else spec.body = f.reqBody || '';
  return spec;
}

async function archiveReplayFlow(f){
  const r = await fetch(flowApiBase(f.id, flowSource(f)), {cache:'no-store'});
  if(!r.ok) throw new Error(QI18N.t('fa.archive_read_fail', { status: r.status }));
  const full = await r.json();
  if(!full || !full.id) throw new Error(QI18N.t('fa.archive_incomplete'));
  if(full.reqTruncated || (full.reqBodyOmitted && !full.reqBodyRaw && !full.reqBodyBase64)) throw new Error(QI18N.t('fa.archive_body_incomplete'));
  return rememberFlowSource(full, flowSource(f));
}

// replayPost 统一的写接口调用（csrfGuard 要求 Content-Type: application/json）。
async function replayPost(path, body){
  const res = await coreFetch(CORE + path, {
    method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(body),
  });
  if(!res.ok) throw new Error(QI18N.t('fa.core_http_status', { status: res.status }));
  return res.json();
}

// replayFlow 重发一条会话（原样）。
async function replayFlow(f){
  const why = replayBlockReason(f); if(why){ toast(why); return; }
  try{
    const source = flowSource(f);
    const full = source && !isFavTabId(source) ? await archiveReplayFlow(f) : f;
    const body = source ? { spec: specFromLocalFlow(full) } : { ids:[f.id] };
    const d = await replayPost('/api/replay', body);
    if(!d || !d.ok){ toast(QI18N.t('fa.resend_failed_msg', { msg: (d && d.error) || QI18N.t('fa.unknown_error') })); return; }
    const nid = d.flow && d.flow.id;
    if(nid){ selectOne(nid); openDetail(); }
    toast(QI18N.t('fa.resent_one_id', { idPart: nid ? ' (' + nid + ')' : '' }));
  }catch(e){ toast(QI18N.t('fa.resend_failed_msg', { msg: coreErrText(e) })); }
}

// replaySelectedFlows 多选批量重发。逐条汇报成功/失败 —— 批量里「部分失败」是常态
// （某条会话已被新流量挤出内核），只说「完成」等于把失败藏起来。
async function replaySelectedFlows(){
  const ids = (typeof visibleSelectedIds === 'function') ? visibleSelectedIds() : Array.from(state.selectedIds || []);
  if(!ids.length){ toast(QI18N.t('flow.none_selected')); return; }
  const inBatch = isBatchTab();
  const flows = ids.map(id => (activeFlows() || []).find(x => x.id === id)).filter(Boolean);
  if(!flows.length){ toast(QI18N.t('fa.selected_gone')); return; }
  const source = currentBatchId();
  let payload;
  try{
    const full = source && !isFavTabId(source) ? await Promise.all(flows.map(f => archiveReplayFlow(rememberFlowSource(f, source)))) : flows;
    payload = inBatch ? { specs: full.map(specFromLocalFlow), concurrency: 4 } : { ids, concurrency: 4 };
  }catch(e){ toast(QI18N.t('fa.batch_resend_failed', { msg: e.message })); return; }
  const btn = $('#btnReplaySel'); const old = btn ? btn.textContent : '';
  if(btn){ btn.disabled = true; btn.textContent = QI18N.t('fa.resending'); }
  try{
    const d = await replayPost('/api/replay-batch', payload);
    const ok = (d && d.ok) || 0, failed = (d && d.failed) || 0;
    if(!failed){ toast(QI18N.t('fa.batch_resend_ok', { ok: ok })); return; }
    // 失败原因可能各不相同，取前两条拼成一条提示（toast 只有一行）
    const reason = ((d && d.results) || [])
      .filter(r => r.error).slice(0, 2)
      .map(r => r.error).join('；');
    toast(QI18N.t('fa.batch_resend_partial', { ok: ok, failed: failed, reason: reason }));
  }catch(e){
    toast(QI18N.t('fa.batch_resend_failed', { msg: coreErrText(e) }));
  }finally{
    if(btn){ btn.disabled = false; btn.textContent = old || QI18N.t('fa.resend_selected'); }
  }
}

// ---------- 编辑并重发（请求编辑器）----------
//
// 正文的两种来源：
// - **文本正文**：直接放进 textarea 让用户改；没改过就仍然按原始 base64 发（字节精确），
// 改过就按用户输入的 UTF-8 发。
// - **二进制正文**（含 NUL 或非法 UTF-8）：textarea 放不下原始字节，显示成只读提示，
// 重发时原样带上 base64 —— 宁可不能改，也不能把二进制拆坏后静默发出去。
let rpdState = { rawB64:'', binary:false, dirty:false, busy:false };

function b64ToBytes(b64){
  const s = atob(String(b64).replace(/\s+/g,''));
  const out = new Uint8Array(s.length);
  for(let i=0;i<s.length;i++) out[i] = s.charCodeAt(i);
  return out;
}
// decodeUtf8Strict 严格解码：只要有一个字节序列不是合法 UTF-8 就返回 null（判二进制）。
function decodeUtf8Strict(bytes){
  try{ return new TextDecoder('utf-8', { fatal:true }).decode(bytes); }
  catch(e){ return null; }
}

// headersToText / textToHeaders 头与文本互转（每行 `Name: Value`，忽略空行与无冒号行）。
function headersToText(hdrs){
  return (hdrs || []).map(kv => (kv && kv.length >= 2) ? (kv[0] + ': ' + kv[1]) : '').filter(Boolean).join('\n');
}
function textToHeaders(text){
  const out = [];
  String(text || '').split(/\r?\n/).forEach(line => {
    if(!line.trim()) return;
    const i = line.indexOf(':');
    if(i <= 0) return;                     // 没有冒号 / 冒号在开头：不是一条合法头，忽略
    const name = line.slice(0, i).trim();
    if(!name) return;
    out.push([name, line.slice(i + 1).trim()]);
  });
  return out;
}

// rpdOpen 打开编辑器。f 可以是列表摘要，也可以是内核/批次里的完整会话。
async function rpdOpen(f){
  const why = replayBlockReason(f); if(why){ toast(why); return; }
  // 调试 tab 下摘要里没有头与体 → 先按 id 取完整会话；批次 tab 用的是本地存档，直接用。
  let full = f;
  if(state.coreOnline){
    try{
      const res = await fetch(flowApiBase(f.id, flowSource(f)));
      if(res.ok) full = await res.json();
    }catch(e){}
  }
  const rawB64 = full.reqBodyRaw || full.reqBodyBase64 || '';
  let bodyText = full.reqBody || '';
  let binary = false;
  if(rawB64){
    const bytes = b64ToBytes(rawB64);
    const txt = decodeUtf8Strict(bytes);
    if(txt === null){ binary = true; bodyText = ''; }
    else bodyText = txt;
  }
  rpdState = { rawB64, binary, dirty:false, busy:false };
  $('#rpdMethod').value = full.method || 'GET';
  $('#rpdUrl').value = (typeof flowURL === 'function' ? flowURL(full) : '') || full.url || '';
  $('#rpdHeaders').value = headersToText(full.reqHeaders);
  const bt = $('#rpdBody');
  bt.value = bodyText;
  bt.disabled = binary;
  bt.placeholder = binary ? QI18N.t('fa.bin_body_ph') : QI18N.t('fa.no_req_body');
  $('#rpdBodyHint').textContent = binary
    ? QI18N.t('fa.req_body_bin_lbl', { n: b64ToBytes(rawB64).length })
    : QI18N.t('fa.req_body_text_lbl');
  $('#rpdWarn').textContent = full.reqTruncated
    ? QI18N.t('fa.req_body_truncated_warn')
    : '';
  if(typeof EDX === 'object') EDX.autoRpd();
  // ：打开即记基线，关闭时按「快照对比」判断有没有未保存改动
  rpdState.base = rpdSnapshot();
  $('#rpdOverlay').classList.add('show');
  $('#rpdDlg').classList.add('show');
  setTimeout(()=>{ try{ $('#rpdUrl').focus(); }catch(e){} }, 0);
}
function rpdSnapshot(){
  return JSON.stringify({
    method: String((($('#rpdMethod') || {}).value) || ''),
    url: String((($('#rpdUrl') || {}).value) || ''),
    headers: String((($('#rpdHeaders') || {}).value) || ''),
    body: String((($('#rpdBody') || {}).value) || ''),
  });
}
function rpdDirty(){
  if('base' in rpdState && !rpdState.base) return false;
  return rpdSnapshot() !== (rpdState.base || '');
}
function rpdClose(){
  $('#rpdOverlay').classList.remove('show');
  $('#rpdDlg').classList.remove('show');
  rpdState = { rawB64:'', binary:false, dirty:false, busy:false };
}
// 关闭入口统一走脏确认
async function requestCloseRpd(){
  const dlg = $('#rpdDlg');
  if(!dlg || !dlg.classList.contains('show')) return;
  if(!rpdDirty()){ rpdClose(); return; }
  const ok = await openConfirm({ text: QI18N.t('common.unsaved_confirm'), okText: QI18N.t('common.discard_and_close') });
  if(ok) rpdClose();
}
async function rpdSend(){
  if(rpdState.busy) return;
  const url = String($('#rpdUrl').value || '').trim();
  if(!/^https?:\/\//i.test(url)){ toast('URL 必须是 http:// 或 https:// 开头'); return; }
  const spec = {
    method: String($('#rpdMethod').value || '').trim() || 'GET',
    url,
    headers: textToHeaders($('#rpdHeaders').value),
  };
  if(rpdState.binary){
    spec.bodyBase64 = rpdState.rawB64;     // 二进制：原样，不给改
  } else if(rpdState.rawB64 && !rpdState.dirty){
    spec.bodyBase64 = rpdState.rawB64;     // 文本但没动过：仍按原始字节发，字节精确
  } else {
    const t = $('#rpdBody').value;
    if(t) spec.body = t;
  }
  rpdState.busy = true;
  const btn = $('#rpdSend'); const old = btn ? btn.textContent : '';
  if(btn){ btn.disabled = true; btn.textContent = QI18N.t('fa.sending'); }
  try{
    const d = await replayPost('/api/replay', { spec });
    if(d && d.ok){
      rpdClose();
      const nid = d.flow && d.flow.id;
      if(nid){ selectOne(nid); openDetail(); }
      toast(QI18N.t('fa.resent_one_id', { idPart: '' }));
    } else {
      toast(QI18N.t('fa.resend_failed_msg', { msg: (d && d.error) || QI18N.t('fa.unknown_error') }));
    }
  }catch(e){
    toast(QI18N.t('fa.resend_failed_msg', { msg: coreErrText(e) }));
  }finally{
    rpdState.busy = false;
    if(btn){ btn.disabled = false; btn.textContent = old || QI18N.t('fa.send'); }
  }
}
function bindReplayDialog(){
  const send = $('#rpdSend'); if(send) send.onclick = () => rpdSend();
  const cancel = $('#rpdCancel'); if(cancel) cancel.onclick = requestCloseRpd;
  const closeX = $('#rpdCloseX'); if(closeX) closeX.onclick = requestCloseRpd;
  const ov = $('#rpdOverlay'); if(ov) ov.onclick = requestCloseRpd;
  const ta = $('#rpdBody'); if(ta) ta.addEventListener('input', () => { rpdState.dirty = true; });
  const dlg = $('#rpdDlg');
  if(dlg) dlg.addEventListener('keydown', (e) => {
    // 编辑器里 Esc 关闭（走脏确认）；Ctrl/Cmd+Enter 直接发送（编辑器里回车是换行，不能占用）。
    // 定板：Ctrl+S 在本窗**无效**（不发送、不拦截），见 QSAVE 注释。
    if(e.key === 'Escape'){ e.preventDefault(); requestCloseRpd(); }
    else if(e.key === 'Enter' && (e.ctrlKey || e.metaKey)){ e.preventDefault(); rpdSend(); }
  });
}


// ---------- 会话详情浮窗（需求2 / j版尺寸） ----------
// 打开：浮窗展开并停靠（水平=右侧 2/5 宽；垂直=右下 2/5 宽 × 2/5 高）
function isMotionReduced(){
  return document.body.classList.contains('motion-reduced');
}
let _detailCloseTimer = 0;
let _detailCloseCleanup = null;
function clearDetailClosePending(){
  if(_detailCloseTimer){ clearTimeout(_detailCloseTimer); _detailCloseTimer = 0; }
  if(_detailCloseCleanup){ try{ _detailCloseCleanup(); }catch(e){} _detailCloseCleanup = null; }
  const dp = $('#detailPane');
  if(dp){
    if(dp._maxAnimT){ clearTimeout(dp._maxAnimT); dp._maxAnimT = 0; }
    if(dp._maxAnimEnd){ dp.removeEventListener('transitionend', dp._maxAnimEnd); dp._maxAnimEnd = null; }
    dp.style.transition = '';
    dp.style.transformOrigin = '';
    dp.style.transform = '';
  }
  const lp = $('#listPane');
  if(lp) lp.classList.remove('det-closing');
  const fb = $('#flowBody');
  if(fb){
    fb.classList.remove('det-sink-prep', 'det-sink-anim');
    fb.style.removeProperty('--sink-y');
  }
}
let _detailOpenSyncTimer = 0;
function openDetail(){
  clearDetailClosePending();
  if(_detailOpenSyncTimer){ clearTimeout(_detailOpenSyncTimer); _detailOpenSyncTimer = 0; }
  const wasClosed = !state.detailOpen;
  state.detailOpen = true;
  state.selDimmed = false;
  if(wasClosed) window._detJustOpenedAt = performance.now();
  const dp = $('#detailPane');
  if(dp){ dp.classList.remove('closing'); dp.classList.add('open'); }
  markViewedReadIfAuto(curFlow());
  syncDetailGeom();
  // 垂直布局打开详情时 #listPane 通过 padding-bottom 过渡让位，
  // 过渡首帧与落稳后各校验一次虚拟窗口，确保可视区下方条目完整绘制不丢失。
  requestAnimationFrame(() => {
    if(state.detailOpen && typeof virtRender === 'function') virtRender(false);
  });
  const waitMs = Math.max(180, ((window.QMOTION && QMOTION.dur) ? QMOTION.dur('--m-base', 220) : 220) + 40);
  _detailOpenSyncTimer = setTimeout(() => {
    _detailOpenSyncTimer = 0;
    if(state.detailOpen && typeof virtRender === 'function') virtRender(false);
  }, waitMs);
}
// 关闭：保留列表选中高亮；立即摘 .open 由纯 CSS allow-discrete 过渡平滑滑出（支持打断反向重开无缝衔接），
// 同时立即收回让位内边距并用 GPU transform FLIP 驱动列表平滑下沉。
function closeDetail(){
  state.detailOpen = false;
  wsStopPolling();
  clearDetailClosePending();
  try{ if(window.QDetail && typeof QDetail.closePopovers === 'function') QDetail.closePopovers(); else if(window.QDetail && typeof QDetail.closeIpPopover === 'function') QDetail.closeIpPopover(); }catch(_e){}
  try{ if(window.QKVOverlay) window.QKVOverlay.close(true); }catch(_e){}
  const dp = $('#detailPane');
  const lp = $('#listPane');
  const solo = (typeof DETAIL_WIN !== "undefined") && DETAIL_WIN;
  const cssDiscrete = !!(window.CSS && CSS.supports && CSS.supports('transition-behavior', 'allow-discrete'));
  if(!dp || solo || isMotionReduced() || !cssDiscrete || !dp.classList.contains('open')){
    if(dp) dp.classList.remove('open','closing');
    applyListDock();
    virtRender(false);
    return;
  }
  const wrap = $('.tablewrap');
  const fb = $('#flowBody');
  const stBefore = wrap ? (wrap.scrollTop || 0) : 0;
  const padB = (lp && state.layout === 'vertical') ? (parseFloat(getComputedStyle(lp).paddingBottom) || 0) : 0;

  if(lp) lp.classList.add('det-closing');
  applyListDock();
  if(lp) void lp.offsetHeight;

  const stAfter = wrap ? (wrap.scrollTop || 0) : 0;
  const deltaY = (state.layout === 'vertical' && padB > 0) ? Math.round(stBefore - stAfter) : 0;
  if(deltaY > 0){
    _virt.suppressScrollTop = stAfter;
    _virt.lastSt = stAfter;
    _virt.dir = 0;
  }
  // 无论是否发生 scrollTop 回夹，关闭详情释放出的下半部分可视区都需立即补齐虚拟行
  virtRender(false);
  if(fb && deltaY > 0){
    fb.style.setProperty('--sink-y', (-deltaY) + 'px');
    fb.classList.add('det-sink-prep');
    void fb.offsetHeight;
    fb.classList.remove('det-sink-prep');
    fb.classList.add('det-sink-anim');
  }

  dp.classList.remove('open', 'closing');
  const durMs = Math.max(120, (window.QMOTION && QMOTION.dur) ? QMOTION.dur('--m-det-close', 360) : 360);
  const finish = () => {
    clearDetailClosePending();
    if(state.detailOpen) return;
    syncFlowFillerWidth();
    virtRender(false);
  };
  const onEnd = (e) => {
    if(e.target !== dp) return;
    if(e.propertyName === 'transform' || e.propertyName === 'opacity') finish();
  };
  dp.addEventListener('transitionend', onEnd);
  _detailCloseCleanup = () => dp.removeEventListener('transitionend', onEnd);
  _detailCloseTimer = setTimeout(finish, durMs + 100);
}
// （#4）：删除 / 清空后，如果当前详情那条已经不存在，必须收起面板。
// renderDetail 对「取消选中」是刻意早退的，
// 所以「列表侧删除」这种场景要在这里显式关，不能指望 renderDetail 兜底。
function closeDetailForRemoved(ids){
  if(!state.selectedId || !ids || !ids.has(String(state.selectedId))) return false;
  state.selectedId = null;
  state.selAnchor = null;
  state.selDimmed = false;
  state._detailCache = null;
  _detailViewFlowId = '';
  closeDetail();
  return true;
}

// 需求：详情打开后**不遮挡列表**，而是让列表让位 ——
// 垂直布局：列表长度 = 主区高 - 详情高（详情停靠右下）
// 水平布局：列表长度 = 详情左边界（详情停靠右侧）
// 于是「会话超过一页」时也能滚到底、完整看到被详情挡住的那几行。
//
// 二次修正（用户原话「往上滑动时，列表不需要跟随，但是列表长度要实时更改」）：
// **长度实时贴合详情（跟随），但列表内容不被带着滚动（不跟随）** ——
// 即拖动详情边缘时列表可视区立刻伸缩，而滚动位置保持不动（本函数只改内边距，
// 不碰 scrollTop，浏览器在容器尺寸变化时也不会主动滚动，除非滚动位置越界被 clamp）。
// 早期版本试过「让位量只减不增」（列表长度不跟随拖动），用户否掉了。
//
// 做法：给 **#listPane** 加动态内边距。详情是 absolute 定位的浮层，内边距不会挪动它，
// 只会把列表可视区（.tablewrap）从对应一侧收窄。
// 为什么加在 #listPane 而不是 #mainArea：详情只覆盖列表区，
// 左侧历史面板不在覆盖范围内，加在 mainArea 上会把历史面板一起压短。
function applyListDock(mrect, opts){
  const lp = $('#listPane'), m = $('#mainArea');
  const skipFiller = !!(opts && opts.skipFiller);
  if(!lp || !m){ if(!skipFiller) syncFlowFillerWidth(); return; }
  const solo = (typeof DETAIL_WIN !== 'undefined') && DETAIL_WIN;   // 独立详情窗口：本窗口不再停靠
  // 最大化时详情本就铺满主区 —— 此时不能让位，否则列表宽度会被压到 0
  const docked = state.detailOpen && !solo && !state.detailMax;
  if(!docked){
    if(lp.style.paddingRight) lp.style.paddingRight = '';
    if(lp.style.paddingBottom) lp.style.paddingBottom = '';
    if(!skipFiller) syncFlowFillerWidth();
    return;
  }
  const r = mrect || m.getBoundingClientRect();
  const vertical = state.layout === 'vertical';
  // 详情尺寸 = 主区尺寸 × 百分比（与 syncDetailGeom 写入的 % 同源），
  // 所以内边距取同一个值，列表边界就正好贴在详情边缘。
  const pct = vertical ? state.detailH : state.detailW;
  const px = Math.max(0, Math.round((vertical ? r.height : r.width) * pct / 100));
  const padRight  = vertical ? '0px' : px + 'px';
  const padBottom = vertical ? px + 'px' : '0px';
  // 只在值变化时写，避免每帧无谓触发 ResizeObserver
  if(lp.style.paddingRight !== padRight) lp.style.paddingRight = padRight;
  if(lp.style.paddingBottom !== padBottom) lp.style.paddingBottom = padBottom;
  if(!skipFiller) syncFlowFillerWidth();   // 列表可视宽度变了，填充列要跟着重算
}

// 按当前布局同步浮窗停靠几何：
// 水平 → 右停靠，宽 = detailW%（左缘竖拖线调整）；
// 垂直 → 右下停靠：左缘对齐会话列表左缘（不横跨工具轨/历史面板），
// 高 = detailH%（上缘横拖线调整），宽由 left+right 自动撑满。
function syncDetailGeom(){
  const m = $('#mainArea');
  const lp = $('#listPane');
  // 读写分离：先一次性读取几何再批量写样式，避免 applyListDock 写内边距后再次读取触发强制同步布局。
  const mrect = m ? m.getBoundingClientRect() : null;
  const lpRect = (state.detailOpen && state.layout === 'vertical' && lp) ? lp.getBoundingClientRect() : null;
  applyListDock(mrect, { skipFiller: true });
  if(!state.detailOpen){ syncFlowFillerWidth(); return; }
  // 独立详情窗口里面板铺满整个窗口，不参与停靠几何计算
  if(typeof DETAIL_WIN !== 'undefined' && DETAIL_WIN){ syncFlowFillerWidth(); return; }
  const dp = $('#detailPane');
  if(!dp || !mrect){ syncFlowFillerWidth(); return; }
  if(state.layout === 'vertical'){
    const left = lpRect ? Math.max(0, Math.min(mrect.width - 160, lpRect.left - mrect.left)) : 0;
    dp.style.top = 'auto';
    // 左侧栏同步滑移过渡期间，dp.style.left 由侧栏过渡一次性驱动，避免 ResizeObserver 每帧覆写目标值重启 transition
    if(!dp.classList.contains('side-sliding') && !dp.classList.contains('side-sliding-close')){
      dp.style.left = left + 'px';
    }
    dp.style.right = '0px';
    dp.style.bottom = '0px';
    dp.style.width = 'auto';
    dp.style.height = state.detailH + '%';
  }else{
    dp.style.top = '0px';
    dp.style.left = 'auto';
    dp.style.right = '0px';
    dp.style.bottom = '0px';
    dp.style.width = state.detailW + '%';
    dp.style.height = '100%';
  }
  syncFlowFillerWidth();
}

Object.defineProperty(window, 'REQ_TAB_ITEMS', {
  get(){ return [['overview',QI18N.t('fa.tab_overview')],['raw',QI18N.t('fa.tab_raw')],['query',QI18N.t('fa.tab_query')],['headers',QI18N.t('fl.find_req_header')],['trailers',QI18N.t('fa.tab_trailers')],['body',QI18N.t('fl.find_req_body')],['cookies','Cookie'],['console',QI18N.t('fl.find_console')],['intercept',QI18N.t('fl.find_interceptor')]]; },
  configurable: true,
});
// 「拦截器」页签登记在这两张表里，
// 只为让右键「自定义选项卡」菜单能勾选/取消它；它**默认不出现**，按会话内容决定 ——
// 统一走 tabTierVisible/tabHasContentFor 的 `key === 'intercept'` → hasInterceptorHits(f)。
Object.defineProperty(window, 'RESP_TAB_ITEMS', {
  get(){ return [['raw',QI18N.t('fa.tab_raw')],['earlyHint',QI18N.t('fa.tab_early_hint')],['headers',QI18N.t('fl.find_resp_header')],['body',QI18N.t('fl.find_resp_body')],['setCookie','Set-Cookie'],['trailers',QI18N.t('fa.tab_trailers')],['ws','WebSocket'],['sse','SSE'],['tcp','TCP'],['intercept',QI18N.t('fl.find_interceptor')],['console',QI18N.t('fl.find_console')]]; },
  configurable: true,
});

function hasReqTrailers(f){ return !!(f && (f.reqTrailers || []).length); }
function hasRespTrailers(f){ return !!(f && (f.respTrailers || []).length); }

function reqHasRealBody(f){
  return !!(f && (f.reqBody || f.reqBodyBase64 || f.reqBodyRaw || Number(f.reqBodySize || 0) > 0 || f.reqBodyFile));
}

let _lastSyncedReqTab = null;
let _lastSyncedRespTab = null;

// 「自定义选项卡」生效：同步页签显隐，并按目标偏好 + 常用度智能兜底解析当前生效页签（不覆写用户偏好）
function applyTabVisibility(opts){
  const skipToolbar = !!(opts && opts.skipToolbar);
  const skipIndicator = !!(opts && opts.skipIndicator);
  const req = $('#reqTabs'), resp = $('#respTabs');
  const cache = state._detailCache;
  if(req) req.querySelectorAll('.subtab').forEach(t => {
    const show = tabTierVisible('req', t.dataset.rtab, cache);
    const wantDisplay = show ? '' : 'none';
    if(t.style.display !== wantDisplay) t.style.display = wantDisplay;
    if(t.hidden !== !show) t.hidden = !show;
  });
  if(resp) resp.querySelectorAll('.subtab').forEach(t => {
    const show = tabTierVisible('resp', t.dataset.stab, cache);
    const wantDisplay = show ? '' : 'none';
    if(t.style.display !== wantDisplay) t.style.display = wantDisplay;
    if(t.hidden !== !show) t.hidden = !show;
  });
  const shown = (root) => Array.from(root ? root.querySelectorAll('.subtab') : []).filter(t => t.style.display !== 'none');
  const rv = shown(req);
  if(rv.length){
    const rKeys = rv.map(t => t.dataset.rtab);
    if(state.reqTab && _lastSyncedReqTab !== null && state.reqTab !== _lastSyncedReqTab){
      state.reqTabPref = state.reqTab;
    }
    const rPref = state.reqTabPref || state.reqTab;
    if(rKeys.includes(rPref)){
      state.reqTab = rPref;
    } else {
      const order = reqHasRealBody(cache) ? ['body', 'headers', 'overview'] : ['headers', 'overview', 'body'];
      state.reqTab = order.find(k => rKeys.includes(k)) || rKeys[0];
    }
    _lastSyncedReqTab = state.reqTab;
  }
  const sv = shown(resp);
  if(sv.length){
    const sKeys = sv.map(t => t.dataset.stab);
    if(state.respTab && _lastSyncedRespTab !== null && state.respTab !== _lastSyncedRespTab){
      state.respTabPref = state.respTab;
    }
    const sPref = state.respTabPref || state.respTab;
    if(sKeys.includes(sPref)){
      state.respTab = sPref;
    } else {
      const order = ['body', 'headers'];
      state.respTab = order.find(k => sKeys.includes(k)) || sKeys[0];
    }
    _lastSyncedRespTab = state.respTab;
  }
  if(!skipToolbar){
    updateReqBarVis();
    updateRespBarVis();
  }
  if(!skipIndicator){
    // 页签被隐藏/显示后位置会变，这里只做瞬时重对齐（用户切页签的滑动由点击处触发）。
    syncTabIndicator($('#reqTabs'), { variant:'bar', activeSel:'.subtab.active', keyAttr:'data-rtab', barH:3, animate:false });
    syncTabIndicator($('#respTabs'), { variant:'bar', activeSel:'.subtab.active', keyAttr:'data-stab', barH:3, animate:false });
  }
}

let detMenuOpen = false;
function closeDetMenu(){
  const m = $('#detMenu'), s = $('#detMenuSub');
  if(m) m.classList.remove('show');
  if(s) s.classList.remove('show');
  detMenuOpen = false;
}
// ==================== G12：HTTP 标签配置 ====================
// 详情页签右上角的徽标（方法 / 协议 / 状态 / 用时 / 请求大小 / 响应大小）可勾选显示哪些。
// 偏好存 localStorage 全局键，重启保持，默认全开。
// 请求侧展示「方法 + 请求大小」，响应侧展示「协议 + 状态 + 用时 + 响应大小」。
const HTTPLABEL_KEY = 'qing.httplabel';
Object.defineProperty(window, 'HTTPLABEL_OPTS', {
  get(){
    return [
      ['method', QI18N.t('fl.find_method')], ['proto', QI18N.t('col.proto')], ['status', QI18N.t('col.status')],
      ['time', QI18N.t('fa.tab_time')], ['reqSize', QI18N.t('fa.tab_req_size')], ['respSize', QI18N.t('fa.tab_resp_size')],
    ];
  },
  configurable: true,
});
function httpLabelDefaults(){
  const o = {};
  HTTPLABEL_OPTS.forEach(([k]) => { o[k] = true; });
  return o;
}
let _httpLabelCfgCache = null;
function httpLabelCfg(){
  if(_httpLabelCfgCache) return Object.assign({}, _httpLabelCfgCache);
  const o = httpLabelDefaults();
  try{
    const raw = localStorage.getItem(HTTPLABEL_KEY);
    if(raw){
      const v = JSON.parse(raw);
      if(v && typeof v === 'object'){
        HTTPLABEL_OPTS.forEach(([k]) => { if(typeof v[k] === 'boolean') o[k] = v[k]; });
      }
    }
  }catch(e){}
  _httpLabelCfgCache = o;
  return Object.assign({}, o);
}
function saveHttpLabelCfg(cfg){
  const next = Object.assign(httpLabelDefaults(), cfg || {});
  _httpLabelCfgCache = next;
  try{ localStorage.setItem(HTTPLABEL_KEY, JSON.stringify(next)); }catch(e){}
}
if(typeof window !== 'undefined' && !window.__qingHttpLabelStorageBound){
  window.__qingHttpLabelStorageBound = true;
  window.addEventListener('storage', (e) => { if(e && e.key === HTTPLABEL_KEY) _httpLabelCfgCache = null; });
}
function fmtByteSize(n){
  const v = Number(n) || 0;
  if(v < 1024) return v + ' B';
  const units = ['KB', 'MB', 'GB'];
  let x = v / 1024, i = 0;
  while(x >= 1024 && i < units.length - 1){ x /= 1024; i++; }
  const s = (Math.round(x * 100) / 100).toFixed(2).replace(/\.?0+$/, '');
  return s + ' ' + units[i];
}
function fmtDuration(ms){
  return (Number(ms) || 0) + ' ms';
}
// 按当前偏好刷新某一侧的徽标（req: 方法/请求大小；resp: 协议/状态/用时/响应大小）
function syncLabelBadges(side, f){
  const cfg = httpLabelCfg();
  // hidden 属性优先级高于内联 display —— 两个都要动，否则首次显示不出来
  const show = (el, on) => { if(!el) return; el.hidden = !on; el.style.display = on ? '' : 'none'; };
  if(!f) return;
  if(side === 'req'){
    const m = $('#reqMethod');
    if(m){
      const mv = String(f.method || 'GET').toUpperCase();
      m.textContent = mv;
      m.className = 'badge-method ' + methodClass(mv);
      show(m, cfg.method);
    }
    const sz = $('#reqSizeBadge');
    if(sz){ sz.textContent = fmtByteSize(f.reqSize); show(sz, cfg.reqSize); }
    return;
  }
  const pr = $('#respProto');
  if(pr){ pr.textContent = String(f.protocol || 'HTTP/1.1').toLowerCase(); show(pr, cfg.proto); }
  const st = $('#respStatus');
  if(st){
    st.textContent = f.statusCode ?? '—';
    // ：断点中止（断连）后没有状态码，裸 statusClass(0) 会显示成绿色 s2，
    // 看起来像「请求成功」。改走 statusClassFor：无状态码 + 有 error ⇒ 灰色 s0。
    st.className = 'badge-status ' + statusClassFor(f);
    show(st, cfg.status);
  }
  if(st && st.parentElement){
    let gb = document.getElementById('respGrpcBadge');
    const gst = (f.grpcStatus !== undefined && f.grpcStatus !== null && String(f.grpcStatus) !== '')
      ? String(f.grpcStatus)
      : '';
    if(gst !== ''){
      if(!gb){
        gb = document.createElement('span');
        gb.id = 'respGrpcBadge';
        st.parentElement.insertBefore(gb, st.nextSibling);
      }
      const gNames = {'0':'OK','1':'CANCELLED','2':'UNKNOWN','3':'INVALID_ARGUMENT','4':'DEADLINE_EXCEEDED','5':'NOT_FOUND','6':'ALREADY_EXISTS','7':'PERMISSION_DENIED','8':'RESOURCE_EXHAUSTED','9':'FAILED_PRECONDITION','10':'ABORTED','11':'OUT_OF_RANGE','12':'UNIMPLEMENTED','13':'INTERNAL','14':'UNAVAILABLE','15':'DATA_LOSS','16':'UNAUTHENTICATED'};
      const nm = gNames[gst] || '';
      gb.textContent = 'gRPC ' + gst + (nm ? ' ' + nm : '');
      gb.className = 'det-grpc-badge ' + (gst === '0' ? 'ok' : 'err');
      if(f.grpcMessage) gb.setAttribute('data-tip', String(f.grpcMessage));
      else gb.removeAttribute('data-tip');
      gb.hidden = false;
    } else if(gb){
      gb.hidden = true;
    }
  }
  const tm = $('#respTimeBadge');
  if(tm){ tm.textContent = fmtDuration(f.durationMs); show(tm, cfg.time); }
  const sy = $('#respSizeBadge');
  if(sy){ sy.textContent = fmtByteSize(f.respSize); show(sy, cfg.respSize); }
}
let hlDraft = null;
function renderHttpLabelDlg(){
  const cfg = hlDraft || httpLabelCfg();
  const pv = $('#hlPreview');
  if(pv){
    const s = [];
    if(cfg.method) s.push('<span class="badge-method GET">GET</span>');
    if(cfg.proto) s.push('<span class="badge-proto">http/1.1</span>');
    if(cfg.status) s.push('<span class="badge-status s2">200</span>');
    if(cfg.time) s.push('<span class="badge-meta">123 ms</span>');
    if(cfg.reqSize) s.push('<span class="badge-meta">1.2 MB</span>');
    if(cfg.respSize) s.push('<span class="badge-meta">1.2 MB</span>');
    pv.innerHTML = s.length ? s.join('') : '<span class="hl-none">' + esc(QI18N.t('fa.no_tabs_selected')) + '</span>';
  }
  const list = $('#hlList');
  if(list){
    list.innerHTML = HTTPLABEL_OPTS.map(([k, label]) =>
      '<div class="hl-item' + (cfg[k] ? ' on' : '') + '" data-hlk="' + k + '">' +
      '<span class="hl-box" aria-hidden="true"></span><span>' + label + '</span></div>').join('');
    list.querySelectorAll('.hl-item').forEach(el => {
      el.onclick = () => {
        if(!hlDraft) hlDraft = httpLabelCfg();
        hlDraft[el.dataset.hlk] = !hlDraft[el.dataset.hlk];
        renderHttpLabelDlg();
      };
    });
  }
}
function openHttpLabelDlg(){
  hlDraft = httpLabelCfg();
  renderHttpLabelDlg();
  const ov = $('#hlOverlay'), dlg = $('#hlDlg');
  if(ov) ov.classList.add('show');
  if(dlg) dlg.classList.add('show');
  if(ov) ov.onclick = () => closeHttpLabelDlg();
  const cl = $('#hlClose'); if(cl) cl.onclick = () => closeHttpLabelDlg();
  const ok = $('#hlDone');
  if(ok) ok.onclick = () => {
    saveHttpLabelCfg(hlDraft || httpLabelCfg());
    const f = state._detailCache;
    if(f){ syncLabelBadges('req', f); syncLabelBadges('resp', f); }
    closeHttpLabelDlg();
  };
}
function closeHttpLabelDlg(){
  hlDraft = null;
  const ov = $('#hlOverlay'), dlg = $('#hlDlg');
  if(ov){ ov.classList.remove('show'); ov.onclick = null; }
  if(dlg) dlg.classList.remove('show');
}

function detMenuCap(){
  return { open: !!state.detailOpen, max: !!state.detailMax, standalone: document.body.classList.contains('detailwin'), shell: menuShellCaps(), f: state._detailCache || curFlow() };
}
// ：子菜单的勾选态改由 tabTierVisible 同源判定 ——
// 固定档置灰 + 原因；内容档本会话没数据就整项不出现（原先 tick 只看「用户有没有取消」，
// 于是 WebSocket/SSE/Set-Cookie 在普通 HTTP 会话上显示为已勾选、页签却不存在）。
function detTabItems(side, f){
  const list = side === 'req' ? REQ_TAB_ITEMS : RESP_TAB_ITEMS;
  const hidden = side === 'req' ? state.reqTabHidden : state.respTabHidden;
  const out = [];
  list.forEach(([k, label]) => {
    const tier = tabTierOf(side, k);
    const act = side + ':' + k;
    if(tier === 'fixed'){
      out.push({ label: label, tick: '✓', attr: { 'data-det-act': act }, always: true,
                 disabled: true, why: QI18N.t('fa.pinned_cannot_hide') });
      return;
    }
    if(tier === 'content' && !tabHasContentFor(side, k, f)) return;
    out.push({ label: label, tick: hidden.has(k) ? '' : '✓', attr: { 'data-det-act': act }, always: true });
  });
  return out;
}
function openDetMenu(x, y){
  const m = $('#detMenu'), sub = $('#detMenuSub');
  if(!m) return;
  const cap = detMenuCap();
  const mainOut = menuRender([
    { label: QI18N.t('fa.collapse'), attr:{'data-det-act':'collapse'}, when:function(c){ return !c.standalone && c.open; } },
    { label: QI18N.t('fa.expand'), attr:{'data-det-act':'expand'}, when:function(c){ return !c.standalone && !c.open; } },
    { label: state.detailMax ? QI18N.t('fa.restore') : QI18N.t('fa.maximize'), attr:{'data-det-act':'togglemax'}, when:function(c){ return !c.standalone && c.open; } },
    { label: QI18N.t('fa.open_new_win'), attr:{'data-det-act':'newwin'}, when:function(c){ return !c.standalone && c.open; },
      env:function(c){ return c.shell.detail; }, why: QI18N.t('fa.no_standalone_detail') },
    { label: QI18N.t('fa.http_label_cfg'), attr:{'data-det-act':'httplabel'}, always:true },
    { sep:true },
    { label: QI18N.t('fa.custom_tabs'), attr:{'data-det-act':'sub'}, sub:true, always:true },
  ], cap, { cls:'item' });
  if(!mainOut.any){ closeDetMenu(); return; }
  m.innerHTML = mainOut.html;
  if(sub){
    const gStyle = 'font-size:var(--fs-1);color:var(--fg3)';
    const subItems = [{ label: QI18N.t('col.req'), noTick:true, always:true, disabled:true, style:gStyle }]
      .concat(detTabItems('req', cap.f))
      .concat([{ sep:true }, { label: QI18N.t('col.resp'), noTick:true, always:true, disabled:true, style:gStyle }])
      .concat(detTabItems('resp', cap.f));
    sub.innerHTML = menuRender(subItems, cap, { cls:'item' }).html;
  }
  m.classList.add('show');
  detMenuOpen = true;

  // ：主菜单走 ctxPlace；子菜单贴「自定义选项卡」那一项展开
  ctxPlace(m, x, y, 8);
  if(sub){
    const anchor2 = m.querySelector('[data-det-act="sub"]') || m;
    ctxSubPlace(sub, anchor2, -2);
  }

  const bindOne = (el) => {
    const act = el.dataset.detAct;
    el.onclick = (e) => {
      e.stopPropagation();
      if(el.classList.contains('disabled')){ if(el.dataset.why) toast(el.dataset.why); return; }
      // ：点击父项 = 保持展开（键盘 Enter 也走这条 → 必须让驱动记账，否则会被当孤儿收掉）
      if(act === 'sub'){ if(window.SUBHOVER && SUBHOVER.press) SUBHOVER.press(el); return; }
      detMenuAction(act);
    };
  };
  m.querySelectorAll('.item[data-det-act]').forEach(bindOne);
  if(sub) sub.querySelectorAll('.item[data-det-act]').forEach(bindOne);
}
function closeDetMenuLayer(){
  if(!window.LAYER || !LAYER.closeById('detMenu')) closeDetMenu();
}
function detMenuAction(act){
  if(act.indexOf('req:') === 0){
    const k = act.slice(4);
    if(tabTierOf('req', k) === 'fixed'){ toast(QI18N.t('fa.req_tabs_fixed')); return; }
    if(state.reqTabHidden.has(k)) state.reqTabHidden.delete(k); else state.reqTabHidden.add(k);
    if(typeof saveDetailTabHidden === 'function') saveDetailTabHidden();
    applyTabVisibility();
    closeDetMenuLayer();
    if(state._detailCache) renderDetailBody(state._detailCache);
    return;
  }
  if(act.indexOf('resp:') === 0){
    const k = act.slice(5);
    if(tabTierOf('resp', k) === 'fixed'){ toast(QI18N.t('fa.resp_tabs_fixed')); return; }
    if(state.respTabHidden.has(k)) state.respTabHidden.delete(k); else state.respTabHidden.add(k);
    if(typeof saveDetailTabHidden === 'function') saveDetailTabHidden();
    applyTabVisibility();
    closeDetMenuLayer();
    if(state._detailCache) renderDetailBody(state._detailCache);
    return;
  }
  if(act === 'httplabel'){ closeDetMenuLayer(); openHttpLabelDlg(); return; }
  if(act === 'collapse'){ closeDetail(); }
  else if(act === 'expand'){ openDetail(); }
  else if(act === 'togglemax'){
    const dp = $('#detailPane');
    const r0 = (dp && !isMotionReduced()) ? dp.getBoundingClientRect() : null;
    if(dp){
      if(dp._maxAnimT){ clearTimeout(dp._maxAnimT); dp._maxAnimT = 0; }
      if(dp._maxAnimEnd){ dp.removeEventListener('transitionend', dp._maxAnimEnd); dp._maxAnimEnd = null; }
      dp.style.transition = 'none';
      dp.style.transform = '';
      dp.style.transformOrigin = '';
    }
    state.detailMax = !state.detailMax;
    if(dp) dp.classList.toggle('max', state.detailMax);
    syncDetailGeom();
    if(dp && r0 && r0.width > 0 && r0.height > 0 && !isMotionReduced()){
      const r1 = dp.getBoundingClientRect();
      if(r1.width > 0 && r1.height > 0){
        const dx = r0.left - r1.left;
        const dy = r0.top - r1.top;
        const sx = r0.width / r1.width;
        const sy = r0.height / r1.height;
        const ms = (window.QMOTION && QMOTION.dur) ? QMOTION.dur('--m-base', 220) : 220;
        dp.style.transition = 'none';
        dp.style.transformOrigin = '0 0';
        dp.style.transform = `translate3d(${dx}px, ${dy}px, 0) scale(${sx}, ${sy})`;
        void dp.offsetWidth;
        dp.style.transition = `transform ${ms}ms var(--ease-move)`;
        dp.style.transform = 'none';
        const cleanup = () => {
          if(dp._maxAnimT){ clearTimeout(dp._maxAnimT); dp._maxAnimT = 0; }
          if(dp._maxAnimEnd){ dp.removeEventListener('transitionend', dp._maxAnimEnd); dp._maxAnimEnd = null; }
          dp.style.transition = '';
          dp.style.transformOrigin = '';
          dp.style.transform = '';
        };
        const onEnd = (ev) => { if(ev && ev.target === dp && ev.propertyName === 'transform') cleanup(); };
        dp._maxAnimEnd = onEnd;
        dp.addEventListener('transitionend', onEnd);
        dp._maxAnimT = setTimeout(cleanup, ms + 70);
      }else{
        dp.style.transition = '';
      }
    }else if(dp){
      dp.style.transition = '';
    }
  }
  else if(act === 'newwin'){ openDetailInWindow(); }
  closeDetMenuLayer();
}
function bindDetMenu(){
  ['reqMore', 'respMore'].forEach(function(id){
    const more = document.getElementById(id);
    if(more) more.onclick = function(e){
      e.stopPropagation();
      const r = more.getBoundingClientRect();
      openDetMenu(r.left - 40, r.bottom + 4);
      if(window.LAYER) LAYER.sync();
    };
  });
  const pane = $('#detailPane');
  if(pane) pane.addEventListener('contextmenu', (e) => {
    if(!e.target.closest('#reqTabs, #respTabs')) return;
    e.preventDefault();
    openDetMenu(e.clientX, e.clientY);
  });
}

// j版：浮窗边缘拖线（水平布局左缘调宽 / 垂直布局上缘调高）
const DETAILGEOM_KEY = 'qing.detailgeom';
function initDetailEdges(){
  const bind = (sel, dir) => {
    const edge = $(sel);
    if(!edge) return;
    let dragging = false;
    edge.addEventListener('mousedown', (e)=>{
      if(!state.detailOpen) return;
      e.preventDefault();
      dragging = true;
      edge.classList.add('drag');
      document.body.classList.add(dir === 'h' ? 'col-resizing' : 'row-resizing');
    });
    document.addEventListener('mousemove', (e)=>{
      if(!dragging) return;
      const r = $('#mainArea').getBoundingClientRect();
      if(dir === 'h'){
        if(r.width <= 0) return;
        state.detailW = Math.max(20, Math.min(80, (r.right - e.clientX) / r.width * 100));
      }else{
        if(r.height <= 0) return;
        state.detailH = Math.max(20, Math.min(80, (r.bottom - e.clientY) / r.height * 100));
      }
      syncDetailGeom();
    });
    const endDrag = ()=>{
      if(!dragging) return;
      dragging = false;
      edge.classList.remove('drag');
      document.body.classList.remove('row-resizing','col-resizing');
      try{
        localStorage.setItem(DETAILGEOM_KEY, JSON.stringify({w:state.detailW, h:state.detailH}));
      }catch(e){}
      saveLayoutToServer();
    };
    document.addEventListener('mouseup', endDrag);
    window.addEventListener('blur', endDrag);
  };
  bind('#detEdgeL', 'h');
  bind('#detEdgeT', 'v');
}

// 单选：清空多选，仅选该条，并把该条设为 Shift 区间选择的锚点。
//
// 需求4 变更：历史记录不再"选中即入历史"，改为在「点击暂停抓包」或
// 「退出应用」时把当前批次整体存档（见 saveCurrentBatch）。
function selectOne(id){
  state.selectedIds = new Set([id]);
  state.selectedId = id;
  state.selAnchor = id;
  state.selDimmed = false;
  paintSelection();
  renderDetail();
}
// 加选/取消：Ctrl+点击
function toggleMulti(id){
  if(state.selectedIds.has(id)){
    state.selectedIds.delete(id);
    if(state.selAnchor === id){
      const arr = Array.from(state.selectedIds);
      state.selAnchor = arr.length ? arr[arr.length - 1] : null;
    }
    if(!state.selectedIds.has(state.selectedId)){
      const arr = Array.from(state.selectedIds);
      state.selectedId = arr.length ? arr[arr.length - 1] : null;
    }
  } else {
    state.selectedIds.add(id);
    state.selAnchor = id;
    state.selectedId = id;
  }
  state.selDimmed = false;
  paintSelection();
  if(state.selectedIds.size === 0) return;
  renderDetail();
}
// 区间选：锚点 → 目标（按当前排序后的可见顺序）
function selectRange(fromId, toId, additive){
  const order = sortedFlows().filter(passFilter).map(f => f.id);
  let a = order.indexOf(fromId), b = order.indexOf(toId);
  if(b < 0) return;
  if(a < 0){
    if(!additive) state.selectedIds = new Set([toId]);
    else state.selectedIds.add(toId);
    state.selAnchor = toId;
    state.selectedId = toId;
    state.selDimmed = false;
    paintSelection();
    renderDetail();
    return;
  }
  if(a > b){ const t = a; a = b; b = t; }
  const slice = order.slice(a, b + 1);
  if(additive){
    slice.forEach(x => state.selectedIds.add(x));
  } else {
    state.selectedIds = new Set(slice);
  }
  state.selectedId = toId;
  state.selDimmed = false;
  paintSelection();
  renderDetail();
}
// 仅重绘选中态（不重建整表，性能友好）
function paintSelection(){
  const tbody = $('#flowBody');
  tbody.querySelectorAll('tr').forEach(tr => {
    const id = tr.dataset.id;
    const inSel = state.selectedIds.has(id);
    const isCur = inSel && id === state.selectedId;
    tr.classList.toggle('sel', isCur);
    tr.classList.toggle('multi', inSel && !isCur);
  });
  tbody.classList.toggle('sel-dimmed', !!(state.selDimmed && state.selectedIds.size));
  updateSelCount();
  updateStatusSelCount();
}
// 全选当前列表（区内 Ctrl+A 用）
function selectAllFlows(){
  const order = sortedFlows().filter(passFilter).map(f => f.id);
  if(!order.length) return;
  state.selectedIds = new Set(order);
  if(!state.selectedId || !state.selectedIds.has(state.selectedId)) state.selectedId = order[0];
  state.selAnchor = order[0];
  state.selDimmed = false;
  paintSelection();
  renderDetail();
}
function updateSelCount(){
  // ：`#selCount`（右上角已选计数）与三个批量按钮均已移除 ——
  // 只保留底部状态栏的计数（updateStatusSelCount），故本函数收缩为空操作，
  // 仍保留调用点（paintSelection / 各处刷新都会调它），避免动一大片调用方。
}

// 状态栏中间项：当前列表（调试 / 历史批次）的总项数与选中数。
// 口径跟 tab 走 —— 总数取 activeFlows（与「总流量」同一口径），选中数取选中集合大小。
function updateStatusSelCount(){
  const el = $('#stSelCount');
  if(!el) return;
  let total = 0;
  try { total = activeFlows().length; } catch(e){ total = (state.flows || []).length; }
  // ：选中数只算**当前可见**的（与复制/导出/删除的实际作用范围一致）。
  // 旧写法用 selectedIds.size，过滤后会出现「选择 M 项 > 共 N 项」。
  const sel = visibleSelectedIds().length;
  el.innerHTML = QI18N.t('fa.total_selected_html', { total: total, sel: sel });
}

