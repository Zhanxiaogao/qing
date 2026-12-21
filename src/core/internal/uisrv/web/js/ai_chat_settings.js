/* ==================== 独立「AI 助手」窗口====================
   后端契约（已实现并自测）：GET /api/ai/config；POST /api/ai/chat（SSE）/
   /api/ai/approve / /api/ai/stop / /api/ai/ping —— 全部写操作带
   `Content-Type: application/json`。
   三条硬规则：
     ① /api/ai/chat 是 POST ⇒ SSE **不能用 EventSource**（只支持 GET），
        改用 fetch + response.body.getReader 手工按 \n\n 切帧、去掉 data: 前缀再 JSON.parse；
     ② #aiPage 的 DOM 在主 script 块**之后**解析 ⇒ 本函数首行等 DOMContentLoaded；
     ③ 权限档 = readonly/approve/full，默认取 config.defaultPermission。 */
// AI_WIN 已上移至常驻脚本 core_icons_state.js，避免裁剪该脚本的子路由报 ReferenceError。
/* ==================== Markdown 轻量渲染====================
   为什么自写：qing 是纯本地工具，CDN 不可靠；也避免长期背一个三方库版本。
   安全纪律：**所有文本先 HTML 转义，再拼结构** —— 绝不把模型/用户原文直接 innerHTML。
   支持：ATX 标题 / 有序·无序列表 / 围栏代码块 / 表格 / 粗体·斜体·行内码 / 引用 /
        链接 / 水平线 / 段落。刻意**不支持** HTML 内联与图片（避免 XSS 与 base64 膨胀）。 */
function aiMdEscape(s){ return qEsc(s); }
// 行内：先转义，再做 **粗体** *斜体* `行内码` [文本](链接)
function aiMdInline(t){
  let s = aiMdEscape(t);
  s = s.replace(/`([^`]+)`/g, function(m, c){ return '<code class="ai-md-code">' + c + '</code>'; });
  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  s = s.replace(/(^|[^*])\*([^*\n]+)\*/g, '$1<em>$2</em>');
  s = s.replace(/\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)/g,
    '<a class="ai-md-a" href="$2" target="_blank" rel="noopener noreferrer">$1</a>');
  return s;
}
function aiMdRender(text){
  const lines = String(text == null ? '' : text).replace(/\r\n?/g, '\n').split('\n');
  const out = [];
  let i = 0;
  // ⚠ cls 是 **class 名**，不能当标签名用：`<' + cls + '>` 会产出
  // `<ai-md-ul>` 这种非法标签（浏览器按未知元素渲染 ⇒ 没有项目符号、没有缩进）。
  // 必须还原成 `<ul class="ai-md-ul">` / `<ol class="ai-md-ol">`。
  const flushList = function(cls, items){
    if(!items.length) return;
    const tag = (cls === 'ai-md-ol') ? 'ol' : 'ul';
    out.push('<' + tag + ' class="' + cls + '">' + items.map(function(x){
      return '<li>' + aiMdInline(x) + '</li>';
    }).join('') + '</' + tag + '>');
    items.length = 0;
  };
  let listCls = '', listItems = [];
  while(i < lines.length){
    const ln = lines[i];
    // 围栏代码块
    const fence = ln.match(/^\s*```+\s*(\S*)\s*$/);
    if(fence){
      flushList(listCls, listItems); listCls = '';
      const lang = fence[1] || '';
      const buf = [];
      i++;
      while(i < lines.length && !/^\s*```+\s*$/.test(lines[i])){ buf.push(lines[i]); i++; }
      // 跳过收尾围栏
      i++;
      out.push('<pre class="ai-md-pre"' + (lang ? ' data-lang="' + aiMdEscape(lang) + '"' : '') +
        '><code>' + qhl(buf.join('\n'), lang || 'plain') + '</code></pre>');
      continue;
    }
    // 水平线
    if(/^\s*([-*_])\s*(\1\s*){2,}$/.test(ln)){ flushList(listCls, listItems); listCls = ''; out.push('<hr class="ai-md-hr">'); i++; continue; }
    // 标题
    const hd = ln.match(/^(#{1,6})\s+(.*)$/);
    if(hd){ flushList(listCls, listItems); listCls = '';
      const lv = Math.min(6, hd[1].length);
      out.push('<h' + lv + ' class="ai-md-h ai-md-h' + lv + '">' + aiMdInline(hd[2]) + '</h' + lv + '>');
      i++; continue;
    }
    // 表格：必须有表头分隔行（|---|---）
    if(ln.indexOf('|') >= 0 && i + 1 < lines.length && /^\s*\|?[\s:-]*\|[\s:|-]*$/.test(lines[i + 1]) && lines[i + 1].indexOf('-') >= 0){
      flushList(listCls, listItems); listCls = '';
      const cells = function(row){
        return row.replace(/^\s*\|/, '').replace(/\|\s*$/, '').split('|').map(function(c){ return c.trim(); });
      };
      const head = cells(ln);
      i += 2;
      const body = [];
      while(i < lines.length && lines[i].indexOf('|') >= 0 && lines[i].trim() !== ''){ body.push(cells(lines[i])); i++; }
      out.push('<div class="ai-md-tw"><table class="ai-md-table"><thead><tr>' +
        head.map(function(c){ return '<th>' + aiMdInline(c) + '</th>'; }).join('') +
        '</tr></thead><tbody>' +
        body.map(function(r){ return '<tr>' + head.map(function(_, k){ return '<td>' + aiMdInline(r[k] || '') + '</td>'; }).join('') + '</tr>'; }).join('') +
        '</tbody></table></div>');
      continue;
    }
    // 引用
    const qt = ln.match(/^\s*>\s?(.*)$/);
    if(qt){ flushList(listCls, listItems); listCls = '';
      const buf = [qt[1]];
      i++;
      while(i < lines.length){ const q2 = lines[i].match(/^\s*>\s?(.*)$/); if(!q2) break; buf.push(q2[1]); i++; }
      out.push('<blockquote class="ai-md-q">' + buf.map(function(x){ return '<p>' + aiMdInline(x) + '</p>'; }).join('') + '</blockquote>');
      continue;
    }
    // 列表（有序 / 无序）
    const ul = ln.match(/^\s*[-*+]\s+(.*)$/);
    const ol = ln.match(/^\s*\d+[.)]\s+(.*)$/);
    if(ul || ol){
      const want = (ul ? 'ai-md-ul' : 'ai-md-ol');
      if(listCls !== want){ flushList(listCls, listItems); listCls = want; }
      listItems.push((ul || ol)[1]);
      i++; continue;
    }
    // 空行 / 段落
    if(ln.trim() === ''){ flushList(listCls, listItems); listCls = ''; i++; continue; }
    flushList(listCls, listItems); listCls = '';
    const buf = [ln];
    i++;
    while(i < lines.length && lines[i].trim() !== '' &&
          !/^\s*([-*+]\s|\d+[.)]\s|#{1,6}\s|>\s?|```)/.test(lines[i]) &&
          !(lines[i].indexOf('|') >= 0 && i + 1 < lines.length && /^\s*\|?[\s:-]*\|[\s:|-]*$/.test(lines[i + 1]) && lines[i + 1].indexOf('-') >= 0)){
      buf.push(lines[i]); i++;
    }
    out.push('<p class="ai-md-p">' + aiMdInline(buf.join('\n')).replace(/\n/g, '<br>') + '</p>');
  }
  flushList(listCls, listItems);
  return out.join('');
}

const AI_FLOWS_KEY = 'qing.ai.flowIds';

const aiS = {
  conversationId: 'conv-' + Date.now(),
  profileId: '',
  model: '',            // 当前模型（接入点 × 模型里的 model 部分）
  permission: 'approve',
  flowIds: [],
  flows: {},            // 「批次 + id」→ 完整 Flow（本窗口内存缓存；文件/历史/实时都往里放）
  images: [], imageSupport: null, cfgProfiles: [],
  // ：模型条目 = 接入点 × 模型；meta 按接入点缓存上游清单。
  entries: [], modelsMeta: {}, templates: [],
  sending: false,
  abort: null,
  sendMode: 'queue',
  queue: [],
  overrideMode: '',
  stopReason: '',
  pendingInterrupt: null,
  // 本轮之后新增：选中集是否变化过 ⇒ 下一轮发送前重建上下文；
  // lastHandoffSig 用于 storage 事件去重；ctxDirty 由 chips 手动编辑置位。
  ctxDirty: false,
  lastHandoffSig: ''
};

function aiEl(tag, cls, txt){
  const e = document.createElement(tag);
  if(cls) e.className = cls;
  if(txt != null) e.textContent = txt;
  return e;
}
function aiWhenReady(){
  if(document.readyState === 'loading'){
    return new Promise(function(res){ document.addEventListener('DOMContentLoaded', res, {once:true}); });
  }
  return Promise.resolve();
}
// 「贴底跟随」状态：_aiFollow = 用户是否处于跟随态。
// 只有两处会把它置 true：① 用户滚回底部（scroll 监听）② 用户主动发送（见 aiSendMessage 里的 aiScroll(true)）。
// 不在跟随态时 `aiScroll` **一律不碰 scrollTop** ⇒ 看历史时流式刷新不会把视口拉走（对齐主列表的做法）。
let _aiFollow = true;
let _aiScrollBound = false;
// 判「贴底」的容差：8px（主列表用 1px、WS 面板用 4px；32px 太松 —— 用户只往上滚≈1.5 行就会被判成
// 「在底部」而拽回，正是本次要修的观感）
function aiAtBottom(c, slack){ return (c.scrollTop + c.clientHeight) >= (c.scrollHeight - (slack == null ? 8 : slack)); }
function aiScroll(force){
  const c = document.getElementById('aiChat'); if(!c) return;
  if(!_aiScrollBound){                     // 懒挂监听（#aiChat 由页面 HTML 提供，随第一次调用绑定最稳）
    _aiScrollBound = true;
    c.addEventListener('scroll', function(){ _aiFollow = aiAtBottom(c); }, { passive: true });
  }
  if(force === true) _aiFollow = true;
  if(_aiFollow) c.scrollTop = c.scrollHeight;   // 跟随态才贴底；否则一动不动
}
function aiSetStatus(t){ const e = document.getElementById('aiStatus'); if(e) e.textContent = t; }
function aiEffectiveSendMode(){
  const m = aiS.overrideMode || aiS.sendMode || 'queue';
  return m === 'interrupt' ? 'interrupt' : 'queue';
}
function aiHasDraftContent(){
  const inp = document.getElementById('aiInput');
  const txt = inp ? inp.value.trim() : '';
  return !!txt || !!((aiS.images || []).length);
}
function aiSyncSendControls(){
  const wrap = document.getElementById('aiSendModeWrap');
  const modeBtn = document.getElementById('aiSendModeBtn');
  const sendBtn = document.getElementById('aiSendBtn');
  const stopBtn = document.getElementById('aiStopBtn');
  const busy = !!aiS.sending;
  const hasDraft = aiHasDraftContent();
  const mode = aiEffectiveSendMode();
  if(modeBtn){
    modeBtn.textContent = QI18N.t((mode === 'interrupt') ? 'aih.mode_interrupt' : 'aih.mode_queue');
    modeBtn.classList.toggle('is-interrupt', mode === 'interrupt');
  }
  if(stopBtn) stopBtn.disabled = !busy;
  if(busy){
    if(wrap) wrap.hidden = !hasDraft;
    if(sendBtn){
      sendBtn.hidden = !hasDraft;
      sendBtn.disabled = !hasDraft;
      if(hasDraft) sendBtn.textContent = QI18N.t((mode === 'interrupt') ? 'aih.send_interrupt' : 'aih.send_queue');
    }
  }else{
    if(wrap) wrap.hidden = true;
    if(sendBtn){
      sendBtn.hidden = false;
      sendBtn.disabled = !hasDraft;
      sendBtn.textContent = QI18N.t('re2.send_btn');
    }
  }
}
function aiSyncSendModeUI(){
  aiSyncSendControls();
}
function aiRenderQueue(){
  const bar = document.getElementById('aiQueueBar');
  const title = document.getElementById('aiQueueTitle');
  const list = document.getElementById('aiQueueList');
  if(!bar || !list) return;
  const q = aiS.queue || [];
  if(!q.length){
    bar.hidden = true;
    list.innerHTML = '';
    if(title) title.textContent = QI18N.t('aih.queue_title', { n: 0 });
    return;
  }
  bar.hidden = false;
  if(title) title.textContent = QI18N.t('aih.queue_title', { n: q.length });
  list.innerHTML = '';
  q.forEach(function(it, idx){
    const row = aiEl('div', 'ai-queue-item');
    row.dataset.qid = it.id || '';
    row.appendChild(aiEl('span', 'ai-queue-idx', (idx + 1) + '.'));
    const brief = String(it.message || '').replace(/\s+/g, ' ').trim() || QI18N.t('aih.img_msg_paren');
    row.appendChild(aiEl('span', 'ai-queue-txt', brief));
    if(it.images && it.images.length){
      row.appendChild(aiEl('span', 'ai-queue-imgbadge', QI18N.t('aih.img_badge_n', { n: it.images.length })));
    }
    const sendNow = aiEl('button', 'btn sm ai-queue-act', QI18N.t('aih.send_now'));
    sendNow.type = 'button';
    sendNow.onclick = function(){
      const i = (aiS.queue || []).indexOf(it);
      if(i >= 0) aiS.queue.splice(i, 1);
      aiRenderQueue();
      if(aiS.sending) aiInterruptWith(it);
      else aiDispatchItem(it);
    };
    const delBtn = aiEl('button', 'btn sm danger ai-queue-act', QI18N.t('common.delete'));
    delBtn.type = 'button';
    delBtn.onclick = function(){
      const i = (aiS.queue || []).indexOf(it);
      if(i >= 0) aiS.queue.splice(i, 1);
      aiRenderQueue();
      if(!aiS.sending && !aiS.queue.length) aiSetStatus(QI18N.t('aic.ready'));
    };
    row.appendChild(sendNow);
    row.appendChild(delBtn);
    list.appendChild(row);
  });
}
function aiInterruptWith(item){
  if(!item) return;
  aiS.stopReason = 'interrupt';
  aiS.pendingInterrupt = item;
  aiAddMsg('system', QI18N.t('aih.interrupted_msg'));
  aiStopCurrent('interrupt');
}
function aiSetBusy(b){
  const comp = document.getElementById('aiComposer');
  if(comp) comp.classList.toggle('generating', !!b);
  // 生成中禁切模型：本轮用的是发送那一刻的快照，中途换会让按钮与回复来源不一致。
  const mb = document.getElementById('aiModelBtn');
  if(mb) mb.disabled = !!b;
  if(b) aiModelPopOpen(false);
  aiSyncSendControls();
}
function aiAddMsg(role, text){
  const chat = document.getElementById('aiChat'); if(!chat) return null;
  const el = aiEl('div', 'ai-msg ' + role, text || '');
  chat.appendChild(el); aiScroll(); aiMaybeEmpty();
  return el;
}
function aiImageDataUrl(img){
  if(!img) return '';
  if(img.dataUrl) return String(img.dataUrl);
  if(img.dataBase64) return 'data:' + (img.mime || 'image/png') + ';base64,' + img.dataBase64;
  return '';
}
function aiAddUserMsg(item){
  const chat = document.getElementById('aiChat'); if(!chat || !item) return null;
  const el = aiEl('div', 'ai-msg user');
  const imgs = (Array.isArray(item.imagePreviews) && item.imagePreviews.length)
    ? item.imagePreviews
    : (Array.isArray(item.images) ? item.images : []);
  const text = String(item.message || '');
  if(imgs.length){
    const iw = aiEl('div', 'ai-user-imgs');
    imgs.forEach(function(x){
      const url = aiImageDataUrl(x);
      if(!url) return;
      const im = document.createElement('img');
      im.src = url;
      im.className = 'ai-user-thumb';
      im.alt = (x && x.name) || '';
      im.onclick = function(e){ if(e) e.stopPropagation(); aiImageLightbox(url); };
      iw.appendChild(im);
    });
    if(iw.childNodes.length) el.appendChild(iw);
    if(text.trim()){
      el.appendChild(aiEl('div', 'ai-user-txt', text));
    }
  }else{
    el.textContent = text;
  }
  chat.appendChild(el); aiScroll(); aiMaybeEmpty();
  return el;
}
async function aiRetryDraft(item){
  if(!item) return;
  const inp = document.getElementById('aiInput');
  if(!inp) return;
  if(aiHasDraftContent()){
    const ok = await openConfirm({
      text: QI18N.t('aih.overwrite_draft_cfm'),
      okText: QI18N.t('aih.overwrite_btn')
    });
    if(!ok) return;
  }
  inp.value = item.message || '';
  const imgs = (Array.isArray(item.imagePreviews) && item.imagePreviews.length)
    ? item.imagePreviews
    : (Array.isArray(item.images) ? item.images : []);
  aiS.images = imgs.map(function(x){
    const url = aiImageDataUrl(x);
    return {
      mime: (x && x.mime) || 'image/png',
      dataBase64: (x && x.dataBase64) || '',
      dataUrl: url,
      name: (x && x.name) || ''
    };
  }).filter(function(x){ return !!x.dataBase64; });
  aiImageRender();
  aiAutoGrow();
  aiSyncSendControls();
  try{
    inp.focus();
    inp.setSelectionRange(inp.value.length, inp.value.length);
  }catch(e){}
}
function aiAddErrorMsg(text, retryItem){
  const chat = document.getElementById('aiChat'); if(!chat) return null;
  const el = aiEl('div', 'ai-msg err');
  el.appendChild(aiEl('div', 'ai-err-txt', text || QI18N.t('aih.error_generic')));
  if(retryItem){
    const acts = aiEl('div', 'ai-err-acts');
    const btn = aiEl('button', 'btn sm ai-err-retry', QI18N.t('aih.edit_retry'));
    btn.type = 'button';
    btn.onclick = function(){ aiRetryDraft(retryItem); };
    acts.appendChild(btn);
    el.appendChild(acts);
  }
  chat.appendChild(el); aiScroll(); aiMaybeEmpty();
  return el;
}
/* 见 SPEC/ref §1 */
function aiTurnEnsure(live){
  const chat = document.getElementById('aiChat'); if(!chat) return null;
  if(live.turn && live.turn.parentNode) return live.turn;
  const turn = aiEl('div', 'ai-turn');
  // 轮次容器本身不额外加气泡样式；段各自带 ai-seg
  chat.appendChild(turn);
  live.turn = turn;
  aiMaybeEmpty();
  return turn;
}
// 正文段：同一段里**增量追加**，段满（再出现新的思考/工具）时才另起一段
function aiTurnText(live){
  const turn = aiTurnEnsure(live);
  if(!turn) return live.bubble;
  if(live.segText && live.segText.parentNode === turn) return live.segText;
  // ⚠ 段切换前先把**在途**的渲染冲到旧段：同一批 SSE 帧里 delta → 思考/工具 → delta
  // 会挤在同一个 macrotask（rAF 还没跑），直接清零就会把上一段最后一帧连同文字一起丢掉。
  if(live.mdRaf || live.mdDirty) aiFlushMarkdown(live);
  const seg = aiEl('div', 'ai-msg assistant ai-seg');
  seg.textContent = '';
  turn.appendChild(seg);
  live.segText = seg;
  live.bubble = seg;          // 兼容旧引用（aiReasoningBody 等）
  // ⚠ 新段必须从空 md 源开始：mdText 是「本段」的源，不是整轮的。
  // 漏了这两行 ⇒ 第 2 段渲染「第1段+第2段」、第 3 段渲染 1+2+3，
  // 用户看到同一个结论被重复 2~N 次。
  live.mdText = '';
  live.mdDirty = false;
  live.mdTarget = seg;        // 落盘目标锁在本段（切段后残留的 rAF 不许写到别的段）
  return seg;
}
// 思考段：每次「从文本切到思考」都另起一个 ai-rsn（多段思考 = 多段展示）
function aiTurnReasoning(live){
  const turn = aiTurnEnsure(live);
  if(!turn) return null;
  const st = aiReasoningCreateIn(turn);
  // 记下本轮所有思考段：收尾时要逐个结束（见 aiReasoningFinalize）
  if(st){ if(!Array.isArray(live.rsnAll)) live.rsnAll = []; live.rsnAll.push(st); }
  return st;
}
// 载荷解析的**纯函数**（不碰 localStorage ⇒ 可在断言里直接喂数据测兼容性）。
// 两种形态都要认：**旧**的裸数组（历史遗留）、**新**的 {at, flows}。
// 不认旧形态的后果：升级后用户第一次进 AI 窗口会拿不到之前选的会话。
function aiHandoffFlows(raw){
  if(Array.isArray(raw)) return raw;
  if(raw && Array.isArray(raw.flows)) return raw.flows;
  return [];
}
function aiHandoffAt(raw){
  return (raw && !Array.isArray(raw)) ? (Number(raw.at) || 0) : 0;
}
function aiReadHandoff(){
  try{
    const raw = JSON.parse(localStorage.getItem(AI_FLOWS_KEY) || 'null');
    return { at: aiHandoffAt(raw), flows: aiHandoffFlows(raw) };
  }catch(e){ return { at: 0, flows: [] }; }
}
function aiReadFlows(){
  return aiReadHandoff().flows;
}
function aiSaveFlows(){
  // 只回写选中清单（保持旧形态的「本窗口编辑」语义），不把正文再塞回 localStorage。
  try{ localStorage.setItem(AI_FLOWS_KEY + '.sel', JSON.stringify(aiS.flowIds)); }catch(e){}
}

function aiFlowCacheKey(f){ const id = (f && f.id) || ''; const b = (f && f.batch) || ''; return b ? (b + '\u0000' + id) : id; }
// 把交接载荷套用到本窗口：chips 同步为最新选择，正文进 aiS.flows 缓存。
// 返回 true = 选中集真的变了（调用方据此置 ctxDirty，让下一轮重建上下文）。
function aiApplyHandoff(h){
  const flows = (h && Array.isArray(h.flows)) ? h.flows : [];
  const before = aiS.flowIds.map(aiFlowCacheKey).join(',');
  const after = flows.map(aiFlowCacheKey).join(',');
  const changed = (before !== after);
  aiS.flowIds = flows.slice();
  // 正文缓存按「批次 + id」认人：不同批次可能有同 id，单用 id 会串缓存。
  // 交接只带引用，真正正文由 aiCollectFlows 按 batch 回源取。
  const keep = {};
  flows.forEach(function(f){
    if(!f || !f.id) return;
    const key = aiFlowCacheKey(f);
    if(f.reqBody || f.respBody || (f.reqHeaders && f.reqHeaders.length)){
      aiS.flows[key] = f;
    }
    keep[key] = true;
  });
  Object.keys(aiS.flows).forEach(function(key){ if(!keep[key]) delete aiS.flows[key]; });
  aiRenderChips();
  return changed;
}
function aiRenderChips(){
  const box = document.getElementById('aiChips');
  const n = aiS.flowIds.length;
  const cnt = document.getElementById('aiCtxCount');
  if(cnt) cnt.textContent = n ? QI18N.t('aic.selected_n_flows', { n }) : QI18N.t('aih.no_flows_sel');
  const btn = document.getElementById('aiCtxBtn');
  if(btn) btn.classList.toggle('none', !n);
  if(box){
    box.innerHTML = '';
    aiS.flowIds.forEach(function(f){
      const chip = aiEl('span', 'ai-chip');
      chip.appendChild(aiEl('span', 'm', String((f && f.method) || '').toUpperCase()));
      const sc = Number((f && f.statusCode) || 0);
      if(sc) chip.appendChild(aiEl('span', 'st', String(sc)));
      const u = aiEl('span', 'u', String((f && (f.url || f.id)) || ''));
      // P3-a：内容值不许挂 title。.ai-chip .u 自带 ellipsis，
      // 真截断时共享层给全文；挂 title 只会「内容完整可见也弹」。
      chip.appendChild(u);
      const x = aiEl('button', 'x', '×'); x.type = 'button'; x.dataset.tip = QI18N.t('ssl.btn_remove');
      x.onclick = function(){
        const key = aiFlowCacheKey(f);
        const k = aiS.flowIds.findIndex(function(y){ return aiFlowCacheKey(y) === key; });
        if(k >= 0) aiS.flowIds.splice(k, 1);
        if(f) delete aiS.flows[aiFlowCacheKey(f)];
        aiSaveFlows();
        aiRenderChips();
        aiS.ctxDirty = true;
      };
      chip.appendChild(x);
      box.appendChild(chip);
    });
  }
  if(!n){
    const l = document.getElementById('aiCtxList'); if(l) l.hidden = true;
    if(btn) btn.setAttribute('aria-expanded', 'false');
  }
  aiMaybeEmpty();
}
// 模型条目 = 接入点 × 模型。恢复顺序：上次使用 → 设置里的 activeProfile → 第一个。
// opts.keep = 刷新清单时保持当前选择（添加/删除模型后不跳走）。
function aiFillModels(cfg, opts){
  opts = opts || {};
  const list = ((cfg && cfg.profiles) || []);
  const entries = [];
  list.forEach(function(p){
    const ms = (p.models && p.models.length) ? p.models : (p.model ? [p.model] : []);
    ms.forEach(function(m){
      entries.push({key: aiModelKey(p.id, m), profileId: p.id, profileName: p.name || p.id,
                    baseUrl: p.baseUrl || '', model: m, hasKey: !!p.hasKey});
    });
  });
  aiS.entries = entries;
  let pick = null;
  if(opts.keep){
    pick = entries.filter(function(e){ return e.profileId === aiS.profileId && e.model === aiS.model; })[0] || null;
  }
  if(!pick){
    const last = aiLSGet(AI_LAST_MODEL_KEY, null);
    if(last && last.profileId){
      pick = entries.filter(function(e){ return e.profileId === last.profileId && e.model === last.model; })[0] || null;
    }
  }
  if(!pick){
    const ap = (cfg && cfg.activeProfile) || '';
    pick = entries.filter(function(e){ return e.profileId === ap; })[0] || entries[0] || null;
  }
  if(pick) aiApplyEntry(pick);
  else { aiS.profileId = ''; aiS.model = ''; aiSyncModelBtn(); }
  aiFillAddProfileSel(cfg);
  aiFillEfforts();
}
// 思考档位：选项来自上游元数据；按「接入点|模型」分别记住，没记过 = 跟随上游。
// 不支持思考 / 没有档位元数据 ⇒ 整块隐藏（不占位）。
async function aiFillEfforts(){
  const sel = document.getElementById('aiEffort');
  const lbl = document.getElementById('aiEffortLbl');
  const grp = document.getElementById('aiEffortGrp');
  const show = function(on){
    if(grp) grp.hidden = !on;
    if(lbl) lbl.hidden = !on;
    if(!sel) return;
    sel.hidden = !on;
    sel.disabled = !on;
    // qsel 是自绘壳：触发器是 select 的下一个兄弟节点，必须一起隐藏
    const b = sel.nextElementSibling;
    if(b && b.classList && b.classList.contains('qsel-btn')) b.hidden = !on;
  };
  if(!sel) return;
  const pid = aiS.profileId || '', model = aiS.model || '';
  if(!pid || !model){ show(false); return; }
  await aiModelFetchUpstream(pid, false);
  // 拉取期间用户可能又切了模型 ⇒ 旧响应直接丢弃（否则 A 的档位会画到 B 上）。
  if(aiS.profileId !== pid || aiS.model !== model) return;
  const meta = (aiS.modelsMeta[pid] || []).filter(function(m){ return m && m.id === model; })[0] || null;
  if(meta && meta.supportsReasoning === false){ show(false); return; }
  const opts = (meta && meta.reasoningSupportedEfforts) || [];
  if(!opts.length){ show(false); return; }
  sel.innerHTML = '';
  const def = (meta && meta.reasoningDefaultEffort) || '';
  const none = document.createElement('option'); none.value = '';
  none.textContent = def ? QI18N.t('ais.follow_upstream_def', { eff: def }) : QI18N.t('ais.follow_upstream');
  sel.appendChild(none);
  opts.forEach(function(v){ const o = document.createElement('option'); o.value = v; o.textContent = v; sel.appendChild(o); });
  const saved = aiEffortGet(pid, model);
  if(saved && opts.indexOf(saved) < 0){ const o = document.createElement('option'); o.value = saved; o.textContent = saved; sel.appendChild(o); }
  sel.value = saved || '';
  show(true);
}
function aiFillPerms(cfg){
  const sel = document.getElementById('aiPerm'); if(!sel) return;
  const dp = (cfg && cfg.defaultPermission) || 'approve';
  sel.value = dp;
  if(!sel.value) sel.value = 'approve';
  aiS.permission = sel.value;
}
// 模板：主界面不常驻（收进「+」菜单），空态露前 3 个。
function aiFillTemplates(tpls){
  aiS.templates = (tpls || []).slice();
  const menu = document.getElementById('aiPlusTpls'), sep = document.getElementById('aiPlusSep');
  if(menu){
    menu.innerHTML = '';
    const has = !!aiS.templates.length;
    menu.hidden = !has;
    if(sep) sep.hidden = !has;
    aiS.templates.forEach(function(t){
      const b = aiEl('button', 'ai-plusitem');
      b.type = 'button';
      b.appendChild(aiEl('span', 'tx', t.label || t.id));
      b.onclick = function(){ aiTemplateApply(t); };
      menu.appendChild(b);
    });
  }
  aiMaybeEmpty();
}
function aiSetUsage(u){
  aiS.lastUsage = u || null;
  const el = document.getElementById('aiUsage'); if(!el || !u) return;
  const p = u.prompt_tokens || 0, c = u.completion_tokens || 0;
  const total = u.total_tokens || (p + c);
  el.textContent = QI18N.t('aih.tokens_summary', { t: total, p, c });
}
function aiRefreshLocale(){
  if(!document.getElementById('aiChat')) return;
  if(document.body && document.body.classList.contains('aiwin')){
    document.title = QI18N.t('aih.win_title');
  }
  if(typeof aiSyncModelBtn === 'function') aiSyncModelBtn();
  if(typeof aiMaybeEmpty === 'function') aiMaybeEmpty();
  if(typeof aiSyncSendControls === 'function') aiSyncSendControls();
  if(typeof aiRenderQueue === 'function') aiRenderQueue();
  if(typeof aiRenderChips === 'function') aiRenderChips();
  if(aiS.lastUsage) aiSetUsage(aiS.lastUsage);
  if(typeof aiFillEfforts === 'function') aiFillEfforts();
  if(typeof aiHistS !== 'undefined' && aiHistS && aiHistS.open && typeof aiHistRender === 'function'){
    aiHistRender();
  }
  const pop = document.getElementById('aiModelPop');
  if(pop && !pop.hidden && typeof aiModelPopRender === 'function') aiModelPopRender();
}
window.aiRefreshLocale = aiRefreshLocale;
function aiApprovalCard(ev, container){
  const card = aiEl('div', 'ai-appr ai-seg');
  if(ev && ev.requestId) card.dataset.requestId = ev.requestId;
  const apHd = aiEl('div', 't'); apHd.appendChild(aiIconSpan('ai-appr-ico', aiToolIcon(ev.tool))); apHd.appendChild(aiEl('span', '', QI18N.t('aih.need_approval', { tool: ev.tool || '' }))); card.appendChild(apHd);
  if(ev.scope) card.appendChild(aiEl('div', 's', QI18N.t('aih.scope_lbl', { scope: ev.scope })));
  // preview 是给人看的预览：write_file/edit_file 为紧凑 diff，shell 为「$ 命令」
  if(ev.preview){
    const pv = aiEl('pre', 'ai-appr-prev', '');
    const pvLines = String(ev.preview).split('\n');
    pvLines.forEach(function(ln, i){
      const cls = /^\+/.test(ln) ? 'ai-dv-add' : (/^-/.test(ln) ? 'ai-dv-del' : '');
      const sp = aiEl('span', cls, '');
      sp.textContent = (i < pvLines.length - 1) ? (ln + '\n') : ln;
      pv.appendChild(sp);
    });
    card.appendChild(pv);
  }
  const btns = aiEl('div', 'btns');
  const bAllow = aiEl('button', 'btn sm primary', QI18N.t('aih.allow')); bAllow.type = 'button';
  const bDeny = aiEl('button', 'btn sm danger', QI18N.t('aih.deny')); bDeny.type = 'button';
  const bAlways = aiEl('button', 'btn sm', QI18N.t('aih.always_allow')); bAlways.type = 'button';
  btns.appendChild(bAllow); btns.appendChild(bDeny); btns.appendChild(bAlways);
  card.appendChild(btns);
  const chat = container || document.getElementById('aiChat');
  // ⚠ 审批卡是**阻塞式**交互（后端等答复，默认 180s 超时 ⇒ 超时即自动取消该操作）⇒
  // 必须确保用户看得到：**强制跟随一次**（`aiScroll(true)`）。「需要用户动手的阻塞提示」优先于
  // 「不打断阅读」；且修前本来就是无条件滚底 ⇒ 这里不构成行为回退。（计划卡是纯信息，不强制。）
  if(chat){ chat.appendChild(card); aiScroll(true); }
  const markDone = function(labelText, isExpired){
    if(card.classList.contains('done')) return false;
    card.classList.add('done');
    if(isExpired) card.classList.add('expired');
    [bAllow, bDeny, bAlways].forEach(function(b){ b.disabled = true; });
    btns.appendChild(aiEl('span', 'ai-appr-note', labelText));
    return true;
  };
  card.__expire = function(){
    markDone(QI18N.t('aih.expired_invalid'), true);
  };
  const settle = function(approved, always){
    if(!markDone(QI18N.t(approved ? 'aih.allowed' : 'aih.denied') + (always ? QI18N.t('aih.always_paren') : ''), false)) return;
    fetch(CORE + '/api/ai/approve', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({conversationId: aiS.conversationId, requestId: ev.requestId,
                            approved: !!approved, always: !!always})
    }).catch(function(e){ aiAddMsg('err', QI18N.t('aih.appr_fail', { msg: (e && e.message) || e })); });
  };
  bAllow.onclick = function(){ settle(true, false); };
  bDeny.onclick = function(){ settle(false, false); };
  bAlways.onclick = function(){ settle(true, true); };
}
function aiApplyEvent(ev, live){
  switch(ev.type){
    case 'meta':
      if(ev.message) aiS.conversationId = ev.message;
      break;
    case 'phase':
      if(ev.phase) aiPendingSetPhase(live, ev.phase);
      break;
    case 'delta':
      if(ev.content){
        aiPendingClear(live);
        // 正文开始输出 ⇒ 当前思考段已完毕，立刻收起并定格思考耗时
        if(live.rsn && !live.rsn.done) aiReasoningFinalizeOne(live.rsn);
        // 出现正文 ⇒ 置位「后面再来思考就要另起一段」的标记。
        // ⚠ 这个置位是 Unit C 漏写的：没有它，rsnAfterText 恒为 false ⇒ 多段展示失效。
        live.rsnAfterText = true;
        const seg = aiTurnText(live);
        if(seg){
          // 追加纯文本到段内的 md 源，节流重渲（流式下每帧都重渲太贵）
          live.mdText = (live.mdText || '') + ev.content;
          live.mdDirty = true;
          aiScheduleMarkdown(live, seg);
        }
        aiScroll();
      }
      break;
    case 'tool_start':
      aiPendingClear(live);
      // 进入工具调用 ⇒ 当前思考段已完毕，立刻收起并定格思考耗时
      if(live.rsn && !live.rsn.done) aiReasoningFinalizeOne(live.rsn);
      // 工具卡插到**当轮容器**里（用户第 ② 条：不再堆到整体会话底部）
      live.lastTool = aiToolCard(ev, aiTurnEnsure(live));
      // 工具调用同样打断文本 ⇒ 其后的思考另起一段（Unit C 这里写成了 false，方向反了）
      live.rsnAfterText = true;
      // 没有 reasoning 的模型（或关掉思考显示）下，工具之后的正文也必须另起一段，
      // 否则会追加到**工具卡之前**那一段里，屏幕上的顺序与生成顺序相反。
      live.segText = null;
      break;
    case 'tool_end': {
      const card = live.lastTool;
      if(card && card.__setResult) card.__setResult(ev);
      live.lastTool = null;
      aiPendingShow(live, 'calling_model');
      break;
    }
    case 'approval':
      aiPendingClear(live);
      if(live.rsn && !live.rsn.done) aiReasoningFinalizeOne(live.rsn);
      // 授权卡插到**当轮容器**里 ⇒ 落在「该轮提问之下」，后续内容接着往下
      aiApprovalCard(ev, aiTurnEnsure(live));
      break;
    case 'approval_expired': {
      const rid = ev.requestId || '';
      const host = (live && live.turn) || document.getElementById('aiChat');
      if(host && rid){
        host.querySelectorAll('.ai-appr').forEach(function(c){
          if(c.dataset && c.dataset.requestId === rid && c.__expire) c.__expire();
        });
      }
      break;
    }
    case 'plan':
      aiPendingClear(live);
      if(live.rsn && !live.rsn.done) aiReasoningFinalizeOne(live.rsn);
      aiPlanCard(ev, live);
      // 与 tool_start 同口径：计划卡同样打断正文，其后的正文另起一段（否则会跑到卡上方）
      live.segText = null;
      break;
    case 'compact':
      if(ev.message) aiAddMsg('system', ev.message);   // 系统提示样式（不是错误红字）
      break;
    case 'reasoning':
      aiReasoningEvent(ev, live);
      break;
    case 'usage':
      aiSetUsage(ev.usage);
      break;
    case 'done':
      aiPendingClear(live);
      aiReasoningFinalize(live);
      if(ev.message) aiS.conversationId = ev.message;
      aiSetStatus(QI18N.t('rs.done_btn'));
      break;
    case 'end':
      aiPendingClear(live);
      aiReasoningFinalize(live);
      break;
    case 'error': {
      aiPendingClear(live);
      aiReasoningFinalize(live);
      const errMsg = ev.error || QI18N.t('aih.error_generic');
      // 后端 Runner 与 handleAIChat 可能先后上报同一条错误，本轮内去重避免出现双错误框。
      if(!live.hadError || live.lastErrText !== errMsg){
        live.hadError = true;
        live.lastErrText = errMsg;
        aiAddErrorMsg(errMsg, live.item);
      }
      break;
    }
    default:
      break;
  }
}
function aiHandleFrame(frame, live){
  let data = '';
  frame.split('\n').forEach(function(ln){
    if(ln.indexOf('data:') === 0) data += ln.slice(5).replace(/^ /, '');
  });
  if(!data) return;
  let ev = null;
  try{ ev = JSON.parse(data); }catch(e){ return; }
  if(ev && ev.type) aiApplyEvent(ev, live);
}
function aiCaptureDraftItem(){
  const inp = document.getElementById('aiInput');
  const permEl = document.getElementById('aiPerm');
  const effEl = document.getElementById('aiEffort');
  const message = inp ? inp.value.trim() : '';
  const flowEntries = (aiS.flowIds || []).slice();
  const flowIds = flowEntries.map(function(f){ return f && f.id; }).filter(Boolean);
  const flowRefs = flowEntries.map(function(f){ return { id:(f && f.id) || '', batch:(f && f.batch) || '' }; });
  const imagePreviews = (aiS.images || []).map(function(x){
    return { mime: x.mime, dataBase64: x.dataBase64, dataUrl: aiImageDataUrl(x), name: x.name };
  });
  return {
    id: 'q-' + Date.now() + '-' + Math.random().toString(36).slice(2, 6),
    message: message,
    images: aiImagesPayload(),
    imagePreviews: imagePreviews,
    flowIds: flowIds,
    flowRefs: flowRefs,
    flows: [],
    flowEntries: flowEntries,
    model: aiS.model || '',
    profileId: aiS.profileId || '',
    reasoningEffort: effEl ? effEl.value : '',
    permission: permEl ? permEl.value : aiS.permission,
    createdAt: Date.now()
  };
}
async function aiSendMessage(){
  const inp = document.getElementById('aiInput');
  if(!inp) return;
  const message = inp.value.trim();
  if(!message && !(aiS.images || []).length) return;
  const item = aiCaptureDraftItem();
  inp.value = '';
  aiAutoGrow();
  aiImageClear();
  if(aiS.sending){
    const mode = aiEffectiveSendMode();
    aiS.overrideMode = '';
    if(mode === 'interrupt'){
      aiInterruptWith(item);
    }else{
      aiS.queue.push(item);
      aiRenderQueue();
    }
    aiSyncSendControls();
    return;
  }
  aiS.overrideMode = '';
  aiSyncSendControls();
  await aiDispatchItem(item);
}
async function aiDispatchItem(item){
  if(!item) return;
  const profileId = item.profileId || aiS.profileId || '';
  const model = item.model || aiS.model || '';
  const permission = item.permission || aiS.permission;
  aiS.profileId = profileId; aiS.permission = permission;
  aiS.stopReason = '';
  // 先抢在 await 之前置 busy 并挂好 AbortController，确保收集阶段点「停止」或插队能立刻中断本轮发送。
  const ctrl = new AbortController();
  aiS.abort = ctrl;
  aiS.sending = true; aiSetBusy(true);
  const flowEntries = Array.isArray(item.flowEntries) ? item.flowEntries : (aiS.flowIds || []).slice();
  const flowIds = item.flowIds || flowEntries.map(function(f){ return f && f.id; }).filter(Boolean);
  const flowRefs = item.flowRefs || flowEntries.map(function(f){ return { id:(f && f.id) || '', batch:(f && f.batch) || '' }; });
  // 用户主动发送后立即上屏气泡与等待状态行，不等会话正文拉取结束。
  aiScroll(true);
  aiAddUserMsg(item);
  const live = {item: item, bubble: null, lastTool: null, turn: null, segText: null,
                mdText: '', mdDirty: false, mdRaf: 0, mdTarget: null, rsn: null, rsnAfterText: false,
                pend: null, hadError: false, lastErrText: ''};
  aiTurnEnsure(live);
  aiPendingShow(live, flowEntries.length ? 'reading_flows' : 'calling_model');
  try{
    let got = {flows: [], missing: [], aborted: false};
    if(flowEntries.length){
      try{ got = await aiCollectFlows(flowEntries, ctrl.signal); }
      catch(e){ got = {flows: [], missing: [], aborted: ctrl.signal.aborted}; }   // 兜底：绝不因取数失败卡住发送
      if(ctrl.signal.aborted || (got && got.aborted)){
        const ae = new Error('aborted'); ae.name = 'AbortError'; throw ae;
      }
      aiPendingSetPhase(live, 'assembling_context');
    }
    // 本轮选中的正文与后端已缓存的不一致（用户在窗口里换过选中集）⇒ 后端会按
    // 「上下文已更新」插入新上下文（internal/uisrv/ai.go 的 ctxKey 比较）。
    aiS.ctxDirty = false;
    if(got.missing.length){
      const chat = document.getElementById('aiChat');
      const warn = aiEl('div', 'ai-msg system', QI18N.t('aih.missing_flows_warn', { n: got.missing.length, ids: got.missing.join('、') }));
      if(chat && live.turn && live.turn.parentNode === chat) chat.insertBefore(warn, live.turn);
      else if(chat) chat.appendChild(warn);
    }

    const resp = await fetch(CORE + '/api/ai/chat', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({
        conversationId: aiS.conversationId,
        flowIds: flowIds, flowRefs: flowRefs, flows: got.flows,
        message: item.message,
        permission: permission,
        profileId: profileId, model: model, images: item.images || [],
        // 本轮思考档位覆盖（后端只改这次请求的副本，**不回写 profile**）
        reasoningEffort: item.reasoningEffort || ''
      }),
      signal: ctrl.signal
    });
    if(!resp.ok){
      let msg = '';
      try{ msg = (await resp.text()) || ''; }catch(e){}
      throw new Error(String(msg).trim() || ('HTTP ' + resp.status));
    }
    if(!resp.body) throw new Error('HTTP ' + resp.status);
    const reader = resp.body.getReader();
    const dec = new TextDecoder();
    let buf = '';
    while(true){
      const r = await reader.read();
      if(r.done) break;
      buf += dec.decode(r.value, {stream: true});
      let idx;
      while((idx = buf.indexOf('\n\n')) >= 0){
        const frame = buf.slice(0, idx);
        buf = buf.slice(idx + 2);
        aiHandleFrame(frame, live);
      }
    }
  }catch(err){
    aiPendingClear(live);
    if(err && err.name === 'AbortError'){
      if(aiS.stopReason !== 'interrupt'){ aiAddMsg('system', QI18N.t('aih.stopped')); }
    }else{
      const msg = QI18N.t('aih.req_fail_msg', { msg: (err && err.message) || err });
      if(!live.hadError){
        live.hadError = true;
        live.lastErrText = msg;
        aiAddErrorMsg(msg, item);
      }
    }
  }finally{
    if(live){
      aiPendingClear(live, false);
      if(live.turn){
        live.turn.querySelectorAll('.ai-appr:not(.done)').forEach(function(c){
          if(c.__expire) c.__expire();
        });
      }
      aiReasoningFinalize(live);  // 手动停止或流意外结束时同样立刻收起并定格思考耗时
      aiFlushMarkdown(live);      // 最后一帧务必落盘（节流可能还挂着一个 raf）
    }
    const reason = aiS.stopReason;
    aiS.sending = false;
    if(aiS.abort === ctrl) aiS.abort = null;
    aiS.stopReason = '';
    aiSetBusy(false);
    if(aiS.pendingInterrupt){
      const next = aiS.pendingInterrupt;
      aiS.pendingInterrupt = null;
      setTimeout(function(){ aiDispatchItem(next); }, 0);
    }else if(reason === 'user'){
      aiSetStatus(aiS.queue.length ? QI18N.t('aih.stopped_queue_n', { n: aiS.queue.length }) : QI18N.t('aih.stopped'));
    }else if(aiS.queue.length){
      const next = aiS.queue.shift();
      aiRenderQueue();
      setTimeout(function(){ aiDispatchItem(next); }, 0);
    }else{
      aiSetStatus(QI18N.t('aic.ready'));
    }
  }
}
async function aiStopCurrent(reason){
  if(reason !== 'interrupt'){
    aiS.stopReason = 'user';
    aiS.pendingInterrupt = null;
  }
  if(aiS.abort){ try{ aiS.abort.abort(); }catch(e){} }
  try{
    await fetch(CORE + '/api/ai/stop', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({conversationId: aiS.conversationId})
    });
  }catch(e){}
  if(reason !== 'interrupt'){
    aiSetStatus(aiS.queue.length ? QI18N.t('aih.stopped_queue_n', { n: aiS.queue.length }) : QI18N.t('aih.stopped'));
  }
}
async function initAIWindow(){
  await aiWhenReady();
  document.body.classList.add('aiwin');
  document.title = QI18N.t('aih.win_title');
  applyThemeFromLocalOrSSR();
  // 以内核的有效值为准（system 模式下 WebView2 的 prefers-color-scheme 不等于 Windows 应用外观）
  try{ await syncThemeFromKernel(); }catch(e){}

  const initH = aiReadHandoff();
  aiS.lastHandoffSig = (initH.at || 0) + '|' + initH.flows.map(aiFlowCacheKey).join(',');
  aiApplyHandoff(initH);

  // 「再次点 AI 操作…」时窗口**不重载**（单实例，只 bringToTop）⇒ 必须靠 storage 事件
  // 才能拿到主窗口刚写的新选择；同时监听 AI 配置变更同步信号。
  let _aiCfgLastSync = 0;
  async function aiReloadConfigFromServer(){
    try{
      const r = await fetch(CORE + '/api/ai/config', { cache:'no-store', headers: {'Accept': 'application/json'} });
      if(!r.ok) return;
      const j = await r.json();
      const cfg = (j && j.config) || {};
      aiS.cfgProfiles = (cfg.profiles || []).slice();
      aiS.showReasoning = (cfg.showReasoning !== false);
      aiS.sendMode = (cfg.sendMode === 'interrupt') ? 'interrupt' : 'queue';
      aiSyncSendModeUI();
      const chatEl = document.getElementById('aiChat');
      if(chatEl) chatEl.classList.toggle('hide-reasoning', !aiS.showReasoning);
      aiFillModels(cfg, { keep: true });
      aiFillPerms(cfg);
      const permEl = document.getElementById('aiPerm');
      if(permEl && typeof qsSyncEl === 'function') qsSyncEl(permEl);
      if(typeof aiHistS !== 'undefined' && aiHistS.open && typeof aiHistLoad === 'function'){
        aiHistLoad(aiHistS.date || aiHistTodayISO());
      }
      _aiCfgLastSync = Date.now();
    }catch(e){}
  }
  window.aiReloadConfigFromServer = aiReloadConfigFromServer;
  window.addEventListener('storage', function(e){
    if(!e) return;
    if(e.key === AI_CFG_SYNC_KEY){ aiReloadConfigFromServer(); return; }
    if(e.key !== AI_FLOWS_KEY) return;
    const h = aiReadHandoff();
    const sig = (h.at || 0) + '|' + h.flows.map(aiFlowCacheKey).join(',');
    if(sig === aiS.lastHandoffSig) return;
    aiS.lastHandoffSig = sig;
    if(aiApplyHandoff(h)) aiS.ctxDirty = true;
  });
  window.addEventListener('focus', function(){
    if(Date.now() - _aiCfgLastSync < 1500) return;
    aiReloadConfigFromServer();
  });

  const send = document.getElementById('aiSendBtn'); if(send) send.onclick = aiSendMessage;
  const stop = document.getElementById('aiStopBtn'); if(stop) stop.onclick = function(){ aiStopCurrent('user'); };
  const modeBtn = document.getElementById('aiSendModeBtn');
  if(modeBtn){
    modeBtn.onclick = function(){
      aiS.overrideMode = (aiEffectiveSendMode() === 'queue') ? 'interrupt' : 'queue';
      aiSyncSendModeUI();
    };
  }
  const qClr = document.getElementById('aiQueueClear');
  if(qClr){
    qClr.onclick = function(){
      aiS.queue = [];
      aiRenderQueue();
      if(!aiS.sending) aiSetStatus(QI18N.t('aic.ready'));
    };
  }

  // 图片附件：按钮选文件 / Ctrl+V 粘贴 / 拖拽到窗口
  const atBtn = document.getElementById('aiAttachBtn'), fileEl = document.getElementById('aiFile');
  if(atBtn && fileEl) atBtn.onclick = function(){ fileEl.click(); };
  if(fileEl) fileEl.onchange = function(){ aiImageAddFiles(fileEl.files); fileEl.value = ''; };
  const aiPageEl = document.getElementById('aiPage');
  if(aiPageEl){
    aiPageEl.addEventListener('paste', function(e){
      const fs = (e.clipboardData && e.clipboardData.files) || [];
      if(fs && fs.length){ e.preventDefault(); aiImageAddFiles(fs); }
    });
    aiPageEl.addEventListener('dragover', function(e){
      if(window.__qingIsInternalDrag && window.__qingIsInternalDrag(e)) return;
      const dt = e.dataTransfer;
      if(dt && Array.from(dt.types || []).indexOf('Files') >= 0){
        e.preventDefault();
        try{ dt.dropEffect = 'copy'; }catch(err){}
      }
    });
    aiPageEl.addEventListener('drop', function(e){
      if(window.__qingIsInternalDrag && window.__qingIsInternalDrag(e)){ e.preventDefault(); return; }
      const fs = (e.dataTransfer && e.dataTransfer.files) || [];
      if(fs && fs.length){ e.preventDefault(); aiImageAddFiles(fs); }
    });
  }

  const eff = document.getElementById('aiEffort');
  if(eff) eff.addEventListener('change', function(){ aiEffortSet(aiS.profileId, aiS.model, eff.value); });

  // 模型浮层
  const mbtn = document.getElementById('aiModelBtn');
  if(mbtn) mbtn.onclick = function(ev){ ev.stopPropagation(); aiModelPopOpen(); };
  const mpop = document.getElementById('aiModelPop');
  if(mpop) mpop.addEventListener('click', function(ev){ ev.stopPropagation(); });
  const msearch = document.getElementById('aiModelSearch');
  if(msearch){
    msearch.addEventListener('input', aiModelPopRender);
    msearch.addEventListener('keydown', aiModelSearchKey);
  }
  const mrefresh = document.getElementById('aiModelRefresh');
  if(mrefresh) mrefresh.onclick = aiModelRefreshAll;
  const madd = document.getElementById('aiModelAddBtn'); if(madd) madd.onclick = aiModelAddManual;
  const maddin = document.getElementById('aiModelAddInput');
  if(maddin) maddin.addEventListener('keydown', function(ev){
    if(ev.key === 'Enter' || ev.keyCode === 13){ ev.preventDefault(); aiModelAddManual(); }
  });

  // 顶栏：新建对话 / 历史 / 设置 / 摘要展开
  const nbtn = document.getElementById('aiNewChatBtn'); if(nbtn) nbtn.onclick = aiNewChat;
  const sbtn = document.getElementById('aiSettingsBtn'); if(sbtn) sbtn.onclick = function(){ aiSettingsOpen('models'); };
  const cbtn = document.getElementById('aiCtxBtn');
  if(cbtn) cbtn.onclick = function(ev){ ev.stopPropagation(); aiCtxToggle(); };
  const cclr = document.getElementById('aiCtxClear');
  if(cclr) cclr.onclick = function(){
    aiS.flowIds = []; aiS.flows = {};
    aiSaveFlows(); aiRenderChips(); aiS.ctxDirty = true;
  };

  // 历史抽屉
  const hbtn = document.getElementById('aiHistoryBtn'); if(hbtn) hbtn.onclick = function(){ aiHistToggle(); };
  const hcls = document.getElementById('aiHistClose'); if(hcls) hcls.onclick = function(){ aiHistToggle(false); };
  const hclr = document.getElementById('aiHistClear'); if(hclr) hclr.onclick = function(){ aiHistClear(false); };
  const hcla = document.getElementById('aiHistClearAll'); if(hcla) hcla.onclick = function(){ aiHistClear(true); };
  const hback = document.getElementById('aiHistBack'); if(hback) hback.onclick = function(){ aiHistToggle(false); };

  const inp = document.getElementById('aiInput');
  if(inp){
    let _aiComposing = false;
    let _aiLastCompEnd = 0;
    inp.addEventListener('compositionstart', function(){ _aiComposing = true; });
    inp.addEventListener('compositionend', function(){
      _aiComposing = false;
      _aiLastCompEnd = Date.now();
    });
    inp.addEventListener('keydown', function(e){
      const isEnter = (e.key === 'Enter' || e.keyCode === 13);
      if(!isEnter) return;
      // 仅回车发送；Shift/⌘/Ctrl/Alt + 回车 一律换行。
      if(e.shiftKey || e.ctrlKey || e.metaKey || e.altKey){ return; }
      // Windows WebView2 上部分输入法会在 compositionend 后同拍补发确认 Enter，加短时窗口防误发。
      if(_aiComposing || e.isComposing || e.keyCode === 229 || (Date.now() - _aiLastCompEnd < 80)){
        return;
      }
      e.preventDefault();
      aiSendMessage();
    });
    inp.addEventListener('input', function(){
      aiAutoGrow();
      aiSyncSendControls();
    });
  }

  // 左侧「+」菜单（图片 / 模板）
  const plusBtn = document.getElementById('aiPlusBtn'), plusMenu = document.getElementById('aiPlusMenu');
  if(plusBtn && plusMenu){
    const closeMenu = function(){
      plusMenu.hidden = true;
      plusBtn.setAttribute('aria-expanded', 'false');
    };
    plusBtn.onclick = function(e){
      e.stopPropagation();
      const open = plusMenu.hidden;
      plusMenu.hidden = !open;
      plusBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
    };
    plusMenu.onclick = function(e){ e.stopPropagation(); closeMenu(); };
    inp && inp.addEventListener('focus', closeMenu);
  }

  // Esc 依次收历史 → 停止生成
  document.addEventListener('keydown', function(ev){
    if(ev.defaultPrevented || ev.key !== 'Escape') return;
    const hp = document.getElementById('aiHistoryPanel');
    if(hp && !hp.hidden){ aiHistToggle(false); return; }
    if(aiS.sending) aiStopCurrent('user');
  });

  try{
    const hr = await fetch(CORE + '/api/health', { cache: 'no-store' });
    if(hr.ok){
      const hj = await hr.json();
      window.__nativeDialogs = !!(hj && hj.nativeDialogs);
    }
  }catch(e){}

  try{
    const r = await fetch(CORE + '/api/ai/config', {headers: {'Accept': 'application/json'}});
    if(r.ok){
      const j = await r.json();
      const cfg = (j && j.config) || {};
      aiS.cfgProfiles = (cfg.profiles || []).slice();
      aiS.showReasoning = (cfg.showReasoning !== false);
      aiS.sendMode = (cfg.sendMode === 'interrupt') ? 'interrupt' : 'queue';
      aiSyncSendModeUI();
      const _chat0 = document.getElementById('aiChat');
      if(_chat0) _chat0.classList.toggle('hide-reasoning', !aiS.showReasoning);
      aiFillModels(cfg);
      aiFillPerms(cfg);
      aiFillTemplates((j && j.templates) || []);
    }else{
      aiAddMsg('err', QI18N.t('ais.load_fail', { msg: 'HTTP ' + r.status }));
    }
  }catch(e){
    aiAddMsg('err', QI18N.t('ais.load_fail', { msg: (e && e.message) || e }));
  }
  aiMaybeEmpty();
  aiAutoGrow();
  aiSyncSendControls();
  try{ if(typeof qsEnhance === 'function') qsEnhance(document.getElementById('aiPage')); }catch(e){}
  aiFillEfforts();
  hideBootMask();
}
