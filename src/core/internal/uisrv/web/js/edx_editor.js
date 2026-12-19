// ============================================================
//  编辑器增强 EDX（2026-11-04 创建；2026-11-11 内核换装 CodeMirror 6）
//  需求：所有编辑器页面 Ctrl+F 查找 / Ctrl+H 替换（同一浮层）+ 压缩 / 美化。
//
//  设计要点（2026-11-11 重写）
//  --------------------------
//  · **内核 = CodeMirror 6**（vendored `editor.bundle.js` → `window.QCM`）：
//    文本存放/撤销栈/视口渲染/命中计算/替换事务全部交给 CM6；
//    「第 N/M 项」计数与面板皮肤仍由本模块自绘（CM6 官方面板没有计数，且会占编辑器布局）。
//  · **textarea 退化为「值镜像」**：隐藏的原 textarea 保留在 DOM（`.value` 读写兼容既有
//    业务代码），CM6 每次 doc 变化回写 `ta.value` 并派发 input 事件；外部写 `ta.value`
//    后派发 input 也会同步进 CM6（双向桥）。
//  · **命中高亮 = CM6 Decoration**（只装饰可视区，天然增量），不再用 fixed 叠层重绘。
//  · **替换 = CM6 单事务**：单次替换 / 全部替换都进 CM6 undo 栈（全部替换 = 一步撤销）。
//  · **Esc 分层**：面板开着时 Esc 只关面板并 stopPropagation。
//  · Ctrl+F 不收起已展开的替换行；Ctrl+H 直接进替换模式（定板 2026-11-11）。
//  · 快捷键：Ctrl+F / Ctrl+H / Enter（下一个）/ Shift+Enter（上一个）/ F3 / Shift+F3 /
//    Esc（关面板）/ Ctrl+Alt+Enter（全部替换）。
// ============================================================
var EDX = (function(){
  var ALL = [];                              // 存活状态
  var LAST = { cs: false, re: false };       // 跨编辑器只记「开关」；查找词随编辑器走
  var wired = false;
  var Q = null;                              // window.QCM（惰性取：editor.bundle.js 先于本脚本加载）
  var HIT_EFFECT = null;                     // CM6 StateEffect：设置命中集合

  function el(tag, cls, text){
    var e = document.createElement(tag);
    if(cls) e.className = cls;
    if(text != null) e.textContent = text;
    return e;
  }
  function q1(sel){ return sel ? document.querySelector(sel) : null; }
  function core(){
    if(!Q){ Q = window.QCM || null; }
    if(Q && !HIT_EFFECT){ HIT_EFFECT = Q.StateEffect.define(); }
    return Q;
  }

  // ---------- 生命周期 ----------
  function alive(){
    for(var i = ALL.length - 1; i >= 0; i--){
      var st = ALL[i];
      var ok = st.el && st.el.isConnected;
      if(ok) continue;
      try{ if(st.h) st.h.destroy(); }catch(e){}
      if(st.w && st.w.parentNode) st.w.parentNode.removeChild(st.w);
      if(st.timer) clearInterval(st.timer);
      ALL.splice(i, 1);
    }
  }

  function wire(){
    if(wired) return;
    wired = true;
    var _geomRaf = 0;
    function syncAllOpen(){
      if(_geomRaf) return;
      _geomRaf = requestAnimationFrame(function(){
        _geomRaf = 0;
        for(var i = 0; i < ALL.length; i++) if(ALL[i].open) syncGeom(ALL[i]);
      });
    }
    document.addEventListener('scroll', syncAllOpen, true);
    window.addEventListener('resize', syncAllOpen);
    document.addEventListener('change', function(){
      setTimeout(function(){
        alive();
        for(var i = 0; i < ALL.length; i++) if(ALL[i].bMin) updActs(ALL[i]);
      }, 0);
    }, true);
  }

  // ---------- 查询构造（对齐 EDX 旧口径） ----------
  // 非正则模式：`\n \t \r \\` 反转义成真实字符；其余按字面（CM6 literal 查询不做正则元字符解释）
  function unescapeQ(q){
    return q.replace(/\\(n|t|r|\\)/g, function(_, c){
      return c === 'n' ? '\n' : c === 't' ? '\t' : c === 'r' ? '\r' : '\\';
    });
  }

  // ---------- 命中计算（CM6 SearchQuery，文档顺序） ----------
  function compute(st, keepCur){
    var oldHit = null, oldText = '';
    if(keepCur && st.hits.length && st.cur >= 0){
      oldHit = st.hits[st.cur];
      try{ oldText = st.h.view.state.sliceDoc(oldHit[0], oldHit[1]); }catch(e){ oldText = ''; }
    }
    st.err = ''; st.capped = false; st.hits = [];
    if(!st.q){ st.cur = -1; paintHits(st); return; }
    var view = st.h.view, doc = view.state.doc;
    var qq = null;
    try{
      if(st.re){
        qq = new Q.SearchQuery({ search: st.q, caseSensitive: st.cs, regexp: true });
      } else {
        qq = new Q.SearchQuery({ search: unescapeQ(st.q), caseSensitive: st.cs, literal: true });
      }
      var cur = qq.getCursor(view.state, 0, doc.length), m, guard = 0;
      while(!(m = cur.next()).done){
        st.hits.push([m.value.from, m.value.to]);
        if(++guard > 20000){ st.capped = true; break; }   // 防病态正则拖死界面
      }
    }catch(e){
      st.err = '正则无效'; st.hits = []; st.cur = -1; paintHits(st); return;
    }
    if(!st.hits.length){ st.cur = -1; paintHits(st); return; }
    if(oldHit){
      // 尽量「跟随同一处文本」：先找同偏移同文本；再找 >= 原偏移的同文本；否则按原偏移
      var idx = -1;
      for(var i = 0; i < st.hits.length; i++){
        if(st.hits[i][0] === oldHit[0] && doc.sliceString(st.hits[i][0], st.hits[i][1]) === oldText){ idx = i; break; }
      }
      if(idx < 0){
        for(var j = 0; j < st.hits.length; j++){
          if(st.hits[j][0] >= oldHit[0] && doc.sliceString(st.hits[j][0], st.hits[j][1]) === oldText){ idx = j; break; }
        }
      }
      if(idx < 0){
        idx = st.hits.length - 1;
        for(var k = 0; k < st.hits.length; k++){ if(st.hits[k][0] >= oldHit[0]){ idx = k; break; } }
      }
      st.cur = idx;
    } else if(st.cur < 0 || st.cur >= st.hits.length){
      // 首次搜索：从光标之后的第一处开始（VS Code 口径）；N 始终等于它在文档里的序号
      var pos = view.state.selection.main.head || 0, k2 = 0;
      for(k2 = 0; k2 < st.hits.length; k2++){ if(st.hits[k2][0] >= pos) break; }
      st.cur = k2 >= st.hits.length ? 0 : k2;
    }
    paintHits(st);
  }

  // ---------- 命中高亮（CM6 Decoration，只画可视区） ----------
  function paintHits(st){
    if(!st.h || !st.h.view) return;
    st.h.view.dispatch({ effects: HIT_EFFECT.of({ hits: st.hits, cur: st.cur, open: st.open }) });
  }

  function hitExtensions(){
    var field = Q.StateField.define({
      create: function(){ return { hits: [], cur: -1, open: false }; },
      update: function(val, tr){
        for(var i = 0; i < tr.effects.length; i++){
          if(tr.effects[i].is(HIT_EFFECT)) return tr.effects[i].value;
        }
        return val;
      }
    });
    function HitsPlugin(view){ this.deco = buildDeco(view); }
    HitsPlugin.prototype.update = function(u){
      var changed = u.docChanged || u.viewportChanged;
      for(var i = 0; !changed && i < u.transactions.length; i++){
        if(u.transactions[i].effects.some(function(e){ return e.is(HIT_EFFECT); })) changed = true;
      }
      if(changed) this.deco = buildDeco(u.view);
    };
    var plugin = Q.ViewPlugin.fromClass(HitsPlugin, {
      decorations: function(v){ return v.deco; }
    });
    function buildDeco(view){
      var s = view.state.field(field), marks = [];
      if(!s.open || !s.hits.length) return Q.Decoration.none;
      var vis = view.visibleRanges || [];
      for(var i = 0; i < s.hits.length; i++){
        var h = s.hits[i];
        if(h[1] <= h[0]) continue;                       // 零宽命中不装饰（无法 mark 空区间）
        var seen = false;
        for(var v = 0; v < vis.length; v++){ if(h[1] >= vis[v].from && h[0] <= vis[v].to){ seen = true; break; } }
        if(!seen) continue;
        marks.push(Q.Decoration.mark({ class: 'edx-hit' + (i === s.cur ? ' cur' : '') }).range(h[0], h[1]));
      }
      return marks.length ? Q.Decoration.set(marks, true) : Q.Decoration.none;
    }
    return [field, plugin];
  }

  // ---------- 面板定位 ----------
  function rectOf(st){
    if(st.h && st.h.view) return st.h.view.dom.getBoundingClientRect();
    var t = st.el; if(!t || !t.isConnected) return null;
    return t.getBoundingClientRect();
  }

  function syncGeom(st){
    var r = rectOf(st);
    if(!r || r.width <= 0 || r.height <= 0){ close(st); return; }
    if(st.w && !st.w.hidden) placeWidget(st, r);
  }

  function placeWidget(st, r){
    var w = st.w, ww = w.offsetWidth || 340;
    var left = r.right - ww - 8;
    if(left < 6) left = 6;
    w.style.left = left + 'px';
    w.style.top = (r.top + 6) + 'px';
  }

  function updCount(st){
    if(!st.w) return;
    if(st.err){
      QFINDBAR.setStatus(st.w, { text: st.err, bad: true, hasHits: false, boxBad: true });
      st.qin.classList.add('edx-bad');
      return;
    }
    st.qin.classList.remove('edx-bad');
    if(!st.q){
      QFINDBAR.setStatus(st.w, { text: '', bad: false, hasHits: false, boxBad: false });
      return;
    }
    if(!st.hits.length){
      QFINDBAR.setStatus(st.w, { text: '无结果', bad: true, hasHits: false, boxBad: false });
      return;
    }
    QFINDBAR.setStatus(st.w, {
      text: '第 ' + (st.cur + 1) + '/' + st.hits.length + (st.capped ? '+' : '') + ' 项',
      bad: false,
      hasHits: true,
      boxBad: false
    });
  }

  // ---------- 定位当前命中（只设选区+滚动，不抢焦点） ----------
  function reveal(st){
    if(st.cur < 0 || !st.hits.length){ paintHits(st); updCount(st); return; }
    var h = st.hits[st.cur], view = st.h.view;
    view.dispatch({
      selection: { anchor: h[0], head: h[1] },
      effects: Q.EditorView.scrollIntoView(h[0], { y: 'nearest' })
    });
    paintHits(st);
    syncGeom(st);
    updCount(st);
  }

  function step(st, d){
    if(!st.hits.length) return;
    st.cur = (st.cur + d + st.hits.length) % st.hits.length;
    reveal(st);
  }

  // ---------- 写回 ----------
  function isReadOnly(st){
    return !!(st.readOnly || st.h.readOnly);
  }
  function applyText(st, start, end, text){
    if(isReadOnly(st)) return false;
    st.h.view.dispatch({ changes: { from: start, to: end, insert: text } });
    return true;
  }

  // 正则模式：按该处匹配展开 $& / $1..$99 / $$ / $` / $'（与旧实现一致）
  function expandRep(st, rep, start, end, docText){
    if(!st.re) return rep;
    var re;
    try{ re = new RegExp(st.q, st.cs ? 'g' : 'gi'); }catch(e){ return rep; }
    re.lastIndex = start;
    var m = re.exec(docText);
    if(!m || m.index !== start) return rep;
    return rep.replace(/\$(\$|&|`|'|\d{1,2})/g, function(_, t){
      if(t === '$') return '$';
      if(t === '&') return m[0];
      if(t === '`') return docText.slice(0, start);
      if(t === "'") return docText.slice(end);
      var i = parseInt(t, 10);
      if(!i) return '$' + t;
      return (i < m.length && m[i] != null) ? m[i] : '';
    });
  }

  function replaceOne(st){
    if(!st.hits.length){ if(st.q){ compute(st); paintHits(st); } reveal(st); return; }
    if(st.cur < 0) st.cur = 0;
    var h = st.hits[st.cur], view = st.h.view;
    var rep = expandRep(st, st.rin.value, h[0], h[1], view.state.doc.toString());
    if(!applyText(st, h[0], h[1], rep)) return;
    compute(st);
    var at = h[0] + rep.length, k = 0;
    for(k = 0; k < st.hits.length; k++){ if(st.hits[k][0] >= at) break; }
    st.cur = k >= st.hits.length ? (st.hits.length ? 0 : -1) : k;
    reveal(st);
  }

  function replaceAll(st){
    if(!st.hits.length) return;
    var view = st.h.view, docText = view.state.doc.toString(), rep = st.rin.value;
    var changes = [], i;
    if(st.re){
      for(i = 0; i < st.hits.length; i++){
        var h = st.hits[i];
        changes.push({ from: h[0], to: h[1], insert: expandRep(st, rep, h[0], h[1], docText) });
      }
    } else {
      for(i = 0; i < st.hits.length; i++){
        changes.push({ from: st.hits[i][0], to: st.hits[i][1], insert: rep });
      }
    }
    var n = st.hits.length;
    if(isReadOnly(st)) return;
    view.dispatch({ changes: changes });           // 单事务 ⇒ 一步撤销
    compute(st);
    paintHits(st);
    updCount(st);
    toast('已替换 ' + n + (st.capped ? '+' : '') + ' 处');
  }

  // ---------- 压缩 / 美化 ----------
  // 类型判定：
  // · 声明 json / xml / html ⇒ 按声明走；
  // · 声明 text（或空）⇒ **嗅探内容**。以前只要有声明就照用，于是「类型=文本」的 JSON
  // 点美化只会弹「非 JSON，不处理」（用户截图那个 bug）。
  // · 嗅探口径与详情视图同一个入口 bodySniffHead（去 BOM / )]}' / for(;;); / while(1);）。
  function sniff(v){
    var s = bodySniffHead(String(v || '').slice(0, 256));
    if(!s) return 'text';
    if(s[0] === '{' || s[0] === '[') return 'json';
    if(s[0] === '<') return 'xml';
    return 'text';
  }
  function detectType(st){
    var declared = '';
    try{ if(typeof st.opts.type === 'function') declared = String(st.opts.type() || '').toLowerCase(); }catch(e){}
    if(declared === 'json' || declared === 'xml' || declared === 'html') return declared;
    // 只取前 256 字符做嗅探：CM6 的 doc.toString 是整篇复制（2.5MB 正文 × 每次 attach 太多）
    var head = '';
    try{
      var view = st.h && st.h.view;
      head = view ? view.state.doc.sliceString(0, 256) : String(st.h.get() || '').slice(0, 256);
    }catch(e){ head = ''; }
    return sniff(head);                            // 'json' / 'xml' / 'text'
  }

  // 剥 BOM / 反 XSSI 前缀。offset = 被剥掉的字符数，用来把 JSON.parse 的 position
  // 换算回**编辑器原文**偏移（不换算的话报错光标会差几个字）。
  function stripJsonPrefix(s){
    var raw = String(s || ''), i = 0;
    if(raw.charCodeAt(0) === 0xFEFF) i = 1;
    var rest = raw.slice(i);
    var m = rest.match(/^\s*(?:\)\]\}'\s*|for\s*\(\s*;\s*;\s*\)\s*;|while\s*\(\s*1\s*\)\s*;)/);
    if(m) i += m[0].length;
    return { text: raw.slice(i), offset: i };
  }

  // JSON.parse 报错 ⇒ 行列。不同 WebView2 / V8 给的字段不一样（position 或 line+column），
  // 统一自己数一遍，保证「第 X 行第 Y 列」在任何版本上都指同一个字符。
  function jsonErrPos(text, e){
    var msg = String((e && e.message) || 'JSON 语法错误');
    var pos = -1, m = /position\s+(\d+)/i.exec(msg);
    if(m) pos = Number(m[1]);
    else {
      var ml = /line\s+(\d+)\s+column\s+(\d+)/i.exec(msg);
      if(ml){
        var ln = Math.max(1, Number(ml[1])), col = Math.max(1, Number(ml[2])), p = 0, cur = 1;
        while(cur < ln && p < text.length){ if(text[p] === '\n') cur++; p++; }
        pos = p + col - 1;
      }
    }
    if(!(pos >= 0)) pos = 0;
    if(pos > text.length) pos = text.length;
    var line = 1, lineStart = 0;
    for(var i = 0; i < pos; i++){ if(text[i] === '\n'){ line++; lineStart = i + 1; } }
    return { pos: pos, line: line, column: pos - lineStart + 1,
             msg: msg.replace(/\s*\(line\s+\d+\s+column\s+\d+\)\s*$/i, '').trim() };
  }

  // 扫描字符串外的**数字 token**：>=16 位整数或 >=3 位指数 ⇒ 重排会丢精度。
  function jsonNumberRisk(text){
    var s = String(text || ''), i = 0, n = s.length, inStr = false;
    while(i < n){
      var c = s[i];
      if(inStr){
        if(c === '\\'){ i += 2; continue; }
        if(c === '"') inStr = false;
        i++; continue;
      }
      if(c === '"'){ inStr = true; i++; continue; }
      if(c === '-' || (c >= '0' && c <= '9')){
        var j = i;
        while(j < n && /[-+0-9.eE]/.test(s[j])) j++;
        var tok = s.slice(i, j);
        if(/^-?\d{16,}$/.test(tok) || /^[-+]?\d*\.?\d+[eE][-+]?\d{3,}$/.test(tok)) return tok.slice(0, 24);
        i = j; continue;
      }
      i++;
    }
    return '';
  }

  // 把光标/选区挪到出错字符（并滚动到可见），让「定位」真的落到编辑器里。
  function selectRange(st, from, to){
    try{
      var view = st.h && st.h.view;
      if(!view) return;
      view.dispatch({ selection: { anchor: from, head: to },
                      effects: Q.EditorView.scrollIntoView(from, { y: 'center' }) });
      view.focus();
    }catch(e){}
  }

  function transform(st, kind){
    var type = detectType(st);
    var v = st.h.get();
    if(type === 'text'){
      toast('不是 JSON/XML 文本，未处理');          // 定板：非可处理内容只提示、内容不动
      return;
    }
    if(type === 'xml' || type === 'html'){
      if(kind === 'min'){ toast('XML/HTML 不支持压缩'); return; }
      var px = xmlPretty(v);
      if(px === v){ toast('已是美化格式'); return; }
      if(!applyText(st, 0, v.length, px)) return;
      if(st.open){ compute(st, true); paintHits(st); syncGeom(st); }
      updCount(st);
      toast('已美化');
      return;
    }
    // JSON（剥掉 BOM / 反 XSSI 前缀再解析，避免合法内容被挡）
    var pre = stripJsonPrefix(v), obj;
    // ：美化/压缩是 parse→stringify（重排 token，不是只重排空白），会**静默改值**：
    // {"id":1234567890123456789} → …800、1e400 → null。这是要重发出去的请求体 ⇒ 先拦。
    var risky = jsonNumberRisk(pre.text);
    if(risky){ toast('含超长数字/超大指数（' + risky + '），重排会改值，已取消'); return; }
    try{ obj = JSON.parse(pre.text); }
    catch(e){
      var p = jsonErrPos(pre.text, e);
      var at = Math.min(v.length, p.pos + pre.offset);
      selectRange(st, at, Math.min(v.length, at + 1));
      toast('JSON 格式错误：第 ' + p.line + ' 行第 ' + p.column + ' 列 · ' + p.msg);
      return;
    }
    var out = (kind === 'min') ? JSON.stringify(obj) : JSON.stringify(obj, null, 2);
    if(out == null) return;
    if(out === v){ toast(kind === 'min' ? '已是压缩格式' : '已是美化格式'); return; }
    if(!applyText(st, 0, v.length, out)) return;
    if(st.open){ compute(st, true); paintHits(st); syncGeom(st); }
    updCount(st);
    toast(kind === 'min' ? '已压缩' : '已美化');
  }

  function updActs(st){
    if(!st.bMin) return;
    var type = detectType(st);
    var on = (type === 'json' || type === 'xml' || type === 'html');
    st.bMin.disabled = false;                       // 定板：不禁用，点了给 toast 反馈
    st.bMax.disabled = false;
    st.bMin.title = on ? '压缩成一行（解析后重排）' : '当前正文不是 JSON/XML';
    st.bMax.title = on ? '美化（2 空格缩进）' : '当前正文不是 JSON/XML';
  }

  // ---------- 面板 ----------
  function buildWidget(st){
    var w = el('div', 'edx-find qfind qfind-float');
    w.hidden = true;
    w._edxSt = st;

    var chev = el('button', 'qfind-btn edx-ico edx-chev', '\u203a'); chev.type = 'button'; chev.title = '展开/收起替换';
    var ui = QFINDBAR.createFindRow({
      leadingEl: chev,
      rowClass: 'edx-frow',
      inputClass: 'edx-q',
      optClass: 'edx-tog',
      countClass: 'edx-cnt',
      btnClass: 'edx-ico',
      placeholder: '查找…'
    });
    var frow = ui.row, qin = ui.qin, tCs = ui.tCs, tRe = ui.tRe, cnt = ui.cnt,
        bPrev = ui.bPrev, bNext = ui.bNext, bClose = ui.bClose;

    var rrow = el('div', 'edx-rrow');
    rrow.hidden = true;
    var rin = el('input', 'edx-r'); rin.type = 'text'; rin.spellcheck = false; rin.placeholder = '替换';
    var bOne = el('button', 'edx-rep', '替换'); bOne.type = 'button'; bOne.title = '替换当前命中';
    var bAll = el('button', 'edx-rep', '全部替换'); bAll.type = 'button'; bAll.title = '替换全部命中（可一次撤销）';
    [rin, bOne, bAll].forEach(function(n){ rrow.appendChild(n); });

    w.appendChild(frow);
    w.appendChild(rrow);
    document.body.appendChild(w);
    st.w = w; st.qin = qin; st.rin = rin; st.cnt = cnt; st.rrow = rrow;
    st.tCs = tCs; st.tRe = tRe; st.chev = chev;

    function onQuery(){
      st.q = qin.value;
      if(st.composing) return;
      compute(st, true);
      reveal(st);
    }
    qin.addEventListener('input', onQuery);
    qin.addEventListener('compositionstart', function(){ st.composing = true; });
    qin.addEventListener('compositionend', function(){ st.composing = false; onQuery(); });
    rin.addEventListener('input', function(){ st.rep = rin.value; });
    tCs.addEventListener('click', function(){ st.cs = !st.cs; LAST.cs = st.cs; tCs.classList.toggle('on', st.cs); onQuery(); });
    tRe.addEventListener('click', function(){ st.re = !st.re; LAST.re = st.re; tRe.classList.toggle('on', st.re); onQuery(); });
    chev.addEventListener('click', function(){ setReplace(st, rrow.hidden, true); });
    bPrev.addEventListener('click', function(){ step(st, -1); });
    bNext.addEventListener('click', function(){ step(st, 1); });
    bClose.addEventListener('click', function(){ close(st); });
    bOne.addEventListener('click', function(){ replaceOne(st); });
    bAll.addEventListener('click', function(){ replaceAll(st); });
    w.addEventListener('keydown', function(e){
      if(e.isComposing || e.keyCode === 229) return;
      if(e.key === 'Escape'){ e.preventDefault(); e.stopPropagation(); close(st); return; }
      if(e.key === 'Enter' && (e.ctrlKey || e.metaKey) && e.altKey){ e.preventDefault(); replaceAll(st); return; }
      if(e.key === 'Enter'){
        e.preventDefault();
        if(e.target === rin){ replaceOne(st); return; }
        step(st, e.shiftKey ? -1 : 1);
        return;
      }
      if((e.ctrlKey || e.metaKey) && !e.altKey && (e.key === 'f' || e.key === 'F')){ e.preventDefault(); open(st, false); return; }
      if((e.ctrlKey || e.metaKey) && !e.altKey && (e.key === 'h' || e.key === 'H')){ e.preventDefault(); open(st, true); return; }
      if(e.key === 'F3'){ e.preventDefault(); step(st, e.shiftKey ? -1 : 1); return; }
    });
  }

  function setReplace(st, on, focusIt){
    st.rrow.hidden = !on;
    st.chev.classList.toggle('on', on);
    if(on && focusIt){ try{ st.rin.focus(); st.rin.select(); }catch(e){} }
  }

  function selRange(st){
    try{
      var r = st.h.view.state.selection.main;
      return [r.from, r.to];
    }catch(e){ return [0, 0]; }
  }

  function open(st, withReplace){
    if(!st.h) return;
    if(!st.w) buildWidget(st);
    alive();
    st.open = true;
    if(!st.q){
      var sel = selRange(st), s = Math.min(sel[0], sel[1]), e2 = Math.max(sel[0], sel[1]);
      if(e2 > s){
        var selText = st.h.view.state.sliceDoc(s, e2);
        if(selText.indexOf('\n') < 0) st.q = selText;
      }
    }
    st.qin.value = st.q;
    st.tCs.classList.toggle('on', st.cs);
    st.tRe.classList.toggle('on', st.re);
    setReplace(st, !!withReplace || !st.rrow.hidden, false);
    st.w.hidden = false;
    compute(st, true);
    syncGeom(st);
    reveal(st);
    try{ st.qin.focus(); st.qin.select(); }catch(e){}
    if(st.timer) clearInterval(st.timer);
    st.timer = setInterval(function(){
      if(!st.el || !st.el.isConnected){ close(st); return; }
      if(st.open) syncGeom(st);
    }, 350);
  }

  function close(st){
    st.open = false;
    st.hits = [];
    st.cur = -1;
    if(st.w) st.w.hidden = true;
    paintHits(st);
    if(st.timer){ clearInterval(st.timer); st.timer = 0; }
    if(st.qin) st.qin.classList.remove('edx-bad');
    if(st.h){ try{ st.h.view.focus(); }catch(e){} }
  }

  // ---------- CM6 handle（textarea ↔ CM6 双向桥） ----------
  // 语言扩展：JSON → lezer-json；XML / HTML → lezer-xml。
  // HTML 复用 xml 词法**是故意的**：详情视图（QHL_LANG.html → 'xml'）走同一套 hljs xml 词法，
  // 两处颜色才对得上；也免去为 HTML 引入 lang-html（会拖进 autocomplete / css / js 三包）。
  function pickLangExt(opts, head){
    var t = '';
    try{ t = (typeof opts.type === 'function') ? String(opts.type() || '') : ''; }catch(e){}
    t = String(t || '').toLowerCase();
    // ：未声明 / 声明 text 时按内容嗅探（与 detectType 同口径）。
    // 以前只认声明 ⇒「类型=文本」的重写正文、断点执行器正文、WS 消息、重发正文全无色，
    // 而同一份 JSON 在详情视图有色 —— 旧的上色兜底（codeHL / paintReBodyHL）已被 CM6 短路。
    if(t !== 'json' && t !== 'xml' && t !== 'html'){
      var sn = sniff(String(head == null ? '' : head));
      if(sn === 'json') t = 'json';
      else if(sn === 'xml') t = 'xml';
    }
    try{
      if(t === 'json') return Q.json();
      if((t === 'xml' || t === 'html') && typeof Q.xml === 'function') return Q.xml();
    }catch(e){}
    return [];
  }

  function isDarkNow(){
    return !document.documentElement.classList.contains('light');
  }
  var _cmThemeEntries = [];
  var _cmThemeObsBound = false;
  var _cmLastDark = null;
  function ensureCmThemeObserver(){
    if(_cmThemeObsBound || typeof MutationObserver !== 'function') return;
    _cmThemeObsBound = true;
    _cmLastDark = isDarkNow();
    var obs = new MutationObserver(function(){
      var dark = isDarkNow();
      if(dark === _cmLastDark) return;
      _cmLastDark = dark;
      for(var i = _cmThemeEntries.length - 1; i >= 0; i--){
        var ent = _cmThemeEntries[i];
        if(!ent || !ent.view || !ent.el || !ent.el.isConnected){
          _cmThemeEntries.splice(i, 1);
          continue;
        }
        try{
          ent.view.dispatch({ effects: ent.comp.reconfigure(mkTheme(ent.el, dark)) });
        }catch(e){}
      }
    });
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] });
  }

  function mkTheme(t, dark){
    var cs = getComputedStyle(t);
    var pad = cs.padding || '10px 12px';
    var useDark = (typeof dark === 'boolean') ? dark : isDarkNow();
    return Q.EditorView.theme({
      '&': { height: '100%', backgroundColor: 'transparent', color: 'inherit' },
      '&.cm-focused': { outline: 'none' },
      '.cm-scroller': { overflow: 'auto', fontFamily: cs.fontFamily, fontSize: cs.fontSize, lineHeight: cs.lineHeight },
      '.cm-content': { padding: pad, caretColor: 'var(--k-codefg, var(--fg))', minHeight: '100%' },
      '.cm-cursor, .cm-dropCursor': { borderLeftColor: 'var(--k-codefg, var(--fg))', borderLeftWidth: '1.5px' },
      '.cm-gutters': { backgroundColor: 'transparent', border: 'none', color: 'var(--k-ln)', fontFamily: cs.fontFamily, fontSize: cs.fontSize, lineHeight: cs.lineHeight },
      '.cm-lineNumbers .cm-gutterElement': { padding: '0 10px 0 8px' },
      '.cm-activeLine': { backgroundColor: 'transparent' },
      '.cm-activeLineGutter': { backgroundColor: 'transparent' },
      '.cm-selectionBackground': { backgroundColor: 'var(--accent-a15) !important' },
      '&.cm-focused .cm-selectionBackground': { backgroundColor: 'var(--accent-a15) !important' },
      '.edx-hit': { backgroundColor: 'var(--accent-a15)', borderRadius: '2px' },
      '.edx-hit.cur': { boxShadow: 'inset 0 0 0 1px var(--accent)' }
    }, { dark: useDark });
  }

  function mkHandle(st){
    var t = st.el;
    var Qc = core();
    if(!Qc || !Qc.EditorView) return null;
    var cs = getComputedStyle(t);
    var wrap = el('div', 'edx-cm');
    var parent = t.parentNode;
    if(parent && parent.classList && parent.classList.contains('code-hlwrap')){
      wrap.style.position = 'absolute';
      wrap.style.inset = '0';
    } else {
      wrap.style.flex = '1 1 auto';
      wrap.style.minWidth = '0';
      wrap.style.minHeight = '0';
    }
    var h0 = t.offsetHeight || 0;
    if(h0 > 0) wrap.style.height = h0 + 'px';
    if(/\bresize:\s*vertical/i.test(t.getAttribute('style') || '') || cs.resize === 'vertical'){ wrap.classList.add('rs'); }
    wrap._edxSt = st;
    parent.insertBefore(wrap, t.nextSibling);
    t.style.display = 'none';
    t.dataset.cm = '1';
    // 旧的高亮/行号层在迁移后不再使用，直接藏掉（功能由 CM6 接管）
    try{
      var sib = parent.querySelector(':scope > pre');
      if(sib) sib.style.display = 'none';
      var ed = t.closest('.code-editor');
      if(ed){ var g = ed.querySelector('.code-gutter'); if(g) g.style.display = 'none'; }
      var qg = t.parentNode && t.parentNode.parentNode && t.parentNode.parentNode.querySelector('.qs-gutter');
      if(qg) qg.style.display = 'none';
    }catch(e){}

    var langC = new Qc.Compartment(), roC = new Qc.Compartment(), wrC = new Qc.Compartment(), themeC = new Qc.Compartment();
    var roExt = function(on){ return on ? [Qc.EditorState.readOnly.of(true), Qc.EditorView.editable.of(false)] : []; };

    var view = new Qc.EditorView({
      state: Qc.EditorState.create({
        doc: t.value,
        extensions: [
          Qc.history(),
          Qc.keymap.of([].concat(Qc.defaultKeymap, Qc.historyKeymap, [
            Qc.indentWithTab,
            { key: 'Mod-f', run: function(v){ var s = v._edxSt; if(s){ open(s, false); return true; } return false; } },
            { key: 'Mod-h', run: function(v){ var s = v._edxSt; if(s){ open(s, true); return true; } return false; } },
            { key: 'F3', run: function(v){ var s = v._edxSt; if(s && s.open){ step(s, 1); return true; } return false; } },
            { key: 'Shift-F3', run: function(v){ var s = v._edxSt; if(s && s.open){ step(s, -1); return true; } return false; } },
            { key: 'Escape', run: function(v){ var s = v._edxSt; if(s && s.open){ close(s); return true; } return false; } },
            { key: 'Ctrl-Alt-Enter', run: function(v){ var s = v._edxSt; if(s && s.open){ replaceAll(s); return true; } return false; } },
            { key: 'Mod-Alt-Enter', run: function(v){ var s = v._edxSt; if(s && s.open){ replaceAll(s); return true; } return false; } }
          ])),
          st.gutter ? Qc.lineNumbers() : [],
          Qc.drawSelection(),
          Qc.highlightSelectionMatches(),
          Qc.bracketMatching(),
          wrC.of(st.wrap === false ? [] : Qc.EditorView.lineWrapping),
          roC.of(roExt(st.readOnly)),
          langC.of(pickLangExt(st.opts, t.value)),
          Qc.EditorView.updateListener.of(function(u){
            if(u.docChanged){
              mirrorOut();
              // 只在「判定结果变了」时才重配语言，避免每敲一个键都重排词法
              try{
                var _k = langKeyOf();
                if(_k !== curLang){
                  curLang = _k;
                  view.dispatch({ effects: langC.reconfigure(pickLangExt(st.opts, view.state.doc.sliceString(0, 256))) });
                }
              }catch(e){}
            }
            if((u.docChanged || u.selectionSet) && typeof st.opts.onSel === 'function'){
              try{ var r = u.view.state.selection.main; st.opts.onSel(r.from, r.to); }catch(e){}
            }
          }),
          hitExtensions(),
          Qc.syntaxHighlighting(Qc.HighlightStyle.define([
            // ：token → CSS 变量按 **hljs 同名 scope** 映射。
            // 详情视图走 highlight.js（.hljs-* → --hl-*），两处必须同色：
            // JSON 键以前误用 --hl-name（atom-one 下红 #e06c75），详情是 --hl-attr（橙 #d19a66）。
            { tag: Qc.tags.propertyName, color: 'var(--hl-attr, inherit)' },
            { tag: Qc.tags.attributeName, color: 'var(--hl-attr, inherit)' },
            { tag: [Qc.tags.string, Qc.tags.attributeValue, Qc.tags.docString], color: 'var(--hl-string, inherit)' },
            { tag: [Qc.tags.number, Qc.tags.integer, Qc.tags.float], color: 'var(--hl-number, inherit)' },
            { tag: [Qc.tags.bool, Qc.tags.null, Qc.tags.atom, Qc.tags.literal], color: 'var(--hl-literal, inherit)' },
            { tag: [Qc.tags.punctuation, Qc.tags.separator, Qc.tags.bracket, Qc.tags.squareBracket, Qc.tags.paren, Qc.tags.brace], color: 'var(--hl-punctuation, inherit)' },
            // XML / HTML：hljs 的 xml 语法把标签名给 hljs-name、尖括号给 hljs-tag
            { tag: Qc.tags.tagName, color: 'var(--hl-name, inherit)' },
            { tag: Qc.tags.angleBracket, color: 'var(--hl-tag, inherit)' },
            { tag: [Qc.tags.meta, Qc.tags.documentMeta, Qc.tags.processingInstruction, Qc.tags.annotation], color: 'var(--hl-meta, inherit)' },
            // 其余通用 scope：以后给编辑器加语言就自动有色，不用再来改这里
            { tag: [Qc.tags.comment, Qc.tags.lineComment, Qc.tags.blockComment, Qc.tags.docComment], color: 'var(--hl-comment, inherit)', fontStyle: 'var(--hl-comment-fs, normal)' },
            { tag: [Qc.tags.keyword, Qc.tags.controlKeyword, Qc.tags.definitionKeyword, Qc.tags.moduleKeyword, Qc.tags.operatorKeyword, Qc.tags.self], color: 'var(--hl-keyword, inherit)' },
            { tag: Qc.tags.operator, color: 'var(--hl-operator, inherit)' },
            { tag: Qc.tags.variableName, color: 'var(--hl-variable, inherit)' },
            { tag: Qc.tags.typeName, color: 'var(--hl-type, inherit)' },
            { tag: Qc.tags.className, color: 'var(--hl-title-class, var(--hl-type, inherit))' },
            { tag: Qc.tags.regexp, color: 'var(--hl-regexp, inherit)' },
            { tag: Qc.tags.escape, color: 'var(--hl-char-escape, inherit)' },
            { tag: [Qc.tags.link, Qc.tags.url], color: 'var(--hl-link, inherit)' },
            { tag: Qc.tags.heading, color: 'var(--hl-section, inherit)' },
            { tag: Qc.tags.strong, color: 'var(--hl-strong, inherit)' },
            { tag: Qc.tags.emphasis, color: 'var(--hl-emphasis, inherit)' },
            { tag: Qc.tags.invalid, color: 'var(--hl-deletion, inherit)' }
          ])),
          themeC.of(mkTheme(t, isDarkNow()))
        ]
      }),
      parent: wrap
    });
    _cmThemeEntries.push({ view: view, el: t, comp: themeC });
    ensureCmThemeObserver();

    // ：语言要跟着正文走。以前只在 attach 那一刻算一次 —— 新建规则时正文为空
    // （判定成 text），之后粘贴 JSON 永远不会上色；重写响应「写入 json 后没有配色」就是这条。
    // 这里做成全局能力（EDX 层），所有 CM6 编辑器一起生效，不为主窗/某个窗口单独开小门。
    var curLang = '';
    function langKeyOf(){
      var t = '';
      try{ t = (typeof st.opts.type === 'function') ? String(st.opts.type() || '') : ''; }catch(e){}
      t = String(t || '').toLowerCase();
      if(t === 'json' || t === 'xml' || t === 'html') return (t === 'html') ? 'xml' : t;
      try{
        var sn = sniff(view.state.doc.sliceString(0, 256));
        return (sn === 'json' || sn === 'xml') ? sn : 'text';
      }catch(e){ return 'text'; }
    }
    try{ curLang = langKeyOf(); }catch(e){ curLang = 'text'; }

    var mirroring = false;
    function mirrorOut(){
      if(mirroring || !t.isConnected) return;
      mirroring = true;
      try{
        t.value = view.state.doc.toString();
        t.dispatchEvent(new Event('input', { bubbles: true }));
      } finally { mirroring = false; }
    }
    function taInput(){
      if(mirroring) return;
      var v = view.state.doc.toString();
      if(t.value !== v){ view.dispatch({ changes: { from: 0, to: v.length, insert: t.value } }); }
    }
    t.addEventListener('input', taInput);
    t.addEventListener('change', taInput);

    st.h = {
      view: view,
      get: function(){ return view.state.doc.toString(); },
      set: function(v){
        if(view.state.doc.toString() === v) return;
        view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: v } });
      },
      sel: function(){ var r = view.state.selection.main; return [r.from, r.to]; },
      insert: function(txt){
        var r = view.state.selection.main;
        var s = String(txt == null ? '' : txt);
        view.dispatch({
          changes: { from: r.from, to: r.to, insert: s },
          selection: { anchor: r.from + s.length }
        });
      },
      focus: function(){ try{ view.focus(); }catch(e){} },
      setWrap: function(on){ view.dispatch({ effects: wrC.reconfigure(on ? Qc.EditorView.lineWrapping : []) }); },
      setReadOnly: function(on){ st.readOnly = !!on; view.dispatch({ effects: roC.reconfigure(roExt(on)) }); },
      setLang: function(){
        try{ curLang = langKeyOf(); }catch(e){}
        view.dispatch({ effects: langC.reconfigure(pickLangExt(st.opts, st.h ? st.h.get() : '')) });
      },
      destroy: function(){ try{ t.removeEventListener('input', taInput); t.removeEventListener('change', taInput); view.destroy(); }catch(e){} if(wrap.parentNode) wrap.parentNode.removeChild(wrap); }
    };
    view._edxSt = st;
    return st.h;
  }

  // ---------- 接线 ----------
  // 外部直接写`.value`（不派发 input）后手动同步进 CM6（重发窗口重开这类路径用）
  function sync(el){
    if(el && el._edx && el._edx.h && el._edx.h.set){ try{ el._edx.h.set(el.value); }catch(e){} }
  }
  function attach(t, opts){
    if(!t) return null;
    if(t.dataset.edx){
      // ：兼容「先写 value 再调 autoX」的既有代码（如 rpdOpen 重开）——先同步值再刷按钮
      if(t._edx && t._edx.h){ try{ t._edx.h.set(t.value); }catch(e){} }
      if(t._edx) updActs(t._edx);
      return null;
    }
    if(!core() || !core().EditorView){ return null; }   // editor.bundle.js 未加载：保持原状
    t.dataset.edx = '1';
    opts = opts || {};
    wire();
    var st = { el: t, opts: opts, q: '', cs: !!LAST.cs, re: !!LAST.re,
               hits: [], cur: -1, open: false, timer: 0, rep: '',
               gutter: !!opts.gutter, wrap: opts.wrap, readOnly: !!opts.readOnly };
    ALL.push(st);
    if(!mkHandle(st)) return null;

    var bar = q1(opts.acts);
    if(bar){
      var bMin = el('button', 'edx-act re-link', '压缩'); bMin.type = 'button';
      var bMax = el('button', 'edx-act re-link', '美化'); bMax.type = 'button';
      bMin.addEventListener('click', function(){ transform(st, 'min'); });
      bMax.addEventListener('click', function(){ transform(st, 'max'); });
      bar.appendChild(bMin); bar.appendChild(bMax);
      st.bMin = bMin; st.bMax = bMax;
    }
    updActs(st);
    t._edx = st;
    return st;
  }

  function refresh(el){ if(el && el._edx) updActs(el._edx); }
  function setWrap(el, on){ if(el && el._edx && el._edx.h) el._edx.h.setWrap(!!on); }
  function setReadOnly(el, on){ if(el && el._edx && el._edx.h) el._edx.h.setReadOnly(!!on); }
  function setLang(el){ if(el && el._edx && el._edx.h && el._edx.h.setLang) el._edx.h.setLang(); }
  function getValue(el){ return (el && el._edx && el._edx.h) ? el._edx.h.get() : (el ? el.value : ''); }
  function setValue(el, v){ if(el && el._edx && el._edx.h) el._edx.h.set(v); else if(el) el.value = v; }
  function getSelection(el){
    if(el && el._edx && el._edx.h && el._edx.h.sel) return el._edx.h.sel();
    if(el && typeof el.selectionStart === 'number') return [el.selectionStart, el.selectionEnd || el.selectionStart];
    return [0, 0];
  }
  function insertAtCursor(el, text){
    var s = String(text == null ? '' : text);
    if(el && el._edx && el._edx.h && el._edx.h.insert){
      el._edx.h.insert(s);
      return;
    }
    if(!el) return;
    var start = (typeof el.selectionStart === 'number') ? el.selectionStart : el.value.length;
    var end = (typeof el.selectionEnd === 'number') ? el.selectionEnd : start;
    el.value = el.value.slice(0, start) + s + el.value.slice(end);
    try{ el.selectionStart = el.selectionEnd = start + s.length; }catch(e){}
    el.dispatchEvent(new Event('input', { bubbles: true }));
  }
  function focus(el){ if(el && el._edx && el._edx.h) el._edx.h.focus(); }

  // ---- 各编辑区接线（渲染后调用；同一元素重复调用无副作用）----
  function autoRpd(){
    alive();
    var h = document.getElementById('rpdHeaders');
    var b = document.getElementById('rpdBody');
    if(b) attach(b, { acts: '#rpdBodyActs' });
    if(h) attach(h, { acts: '#rpdHdrActs', type: function(){ return 'text'; } });
  }
  function autoRe(){
    alive();
    var b = document.getElementById('reBodyVal');
    var p = document.getElementById('reReqPath');
    if(b) attach(b, { acts: '#reBodyActs', gutter: true, wrap: state.reBodyWrap !== false,
      type: function(){ return normReBodyType(reDraft.bodyType); } });
    if(p) attach(p, { acts: '#reReqActs', gutter: true, wrap: false, type: function(){ return 'text'; } });
  }
  function autoBp(){
    alive();
    var b = document.getElementById('bpBodyEdit');
    if(!b) return;
    attach(b, { acts: '#bpBodyActs', wrap: false, type: function(){
      var s = document.getElementById('bpBodyType');
      var v = s ? String(s.value || '').toLowerCase() : '';
      if(v === 'json' || v === 'xml') return v;
      if(v) return 'text';
      return '';
    } });
  }
  function autoWs(){
    alive();
    var t = document.getElementById('wsEText');
    if(t) attach(t, { acts: '#wsEdActs', wrap: false });
  }
  function autoQs(){
    alive();
    var t = document.getElementById('qsCode');
    if(t) attach(t, { acts: '#qsActs', gutter: true, wrap: false, type: function(){ return 'text'; },
      onSel: function(from){
        try{
          var p = document.getElementById('qsPos');
          if(p && typeof E === 'object' && E && typeof E.code === 'string'){
            var before = E.code.slice(0, from);
            var lines = before.split('\n');
            p.textContent = '行 ' + lines.length + ', 列 ' + (lines[lines.length - 1].length + 1);
          }
        }catch(e){}
      } });
  }

  function openForElement(el){
    if(!el || !el.closest) return false;
    var box = el.closest('.edx-cm, .edx-find');
    var st = box && box._edxSt;
    if(!st){
      var ed = el.closest('.cm-editor');
      if(ed && ed.parentElement && ed.parentElement._edxSt) st = ed.parentElement._edxSt;
    }
    if(!st && el.tagName === 'TEXTAREA'){
      for(var i = 0; i < ALL.length; i++){
        if(ALL[i].el === el){ st = ALL[i]; break; }
      }
    }
    if(!st) return false;
    open(st, false);
    return true;
  }

  return { attach: attach, refresh: refresh, sync: sync, openForElement: openForElement,
           setWrap: setWrap, setReadOnly: setReadOnly, setLang: setLang,
           getValue: getValue, setValue: setValue, getSelection: getSelection, insertAtCursor: insertAtCursor, focus: focus,
           autoRpd: autoRpd, autoRe: autoRe, autoBp: autoBp, autoWs: autoWs, autoQs: autoQs };
})();

function bindListKeyboard(){
  // 记录最后交互区域（供 Ctrl+A 判定）
  $('#detailPane').addEventListener('mousedown', () => { state.lastArea = 'detail'; }, true);
  $('#reqPane').addEventListener('mousedown', () => { state.lastArea = 'detail'; state.lastDetailPane = 'req'; }, true);
  $('#respPane').addEventListener('mousedown', () => { state.lastArea = 'detail'; state.lastDetailPane = 'resp'; }, true);
  $('#listPane').addEventListener('mousedown', () => { state.lastArea = 'list'; }, true);

  document.addEventListener('keydown', (e)=>{
    if(e.defaultPrevented) return;
    // 输入框/编辑器内不拦截（保留原生 Ctrl+A 等）
    if(isTypingEl(document.activeElement)) return;
    // 只读字段（.ro-field）自行处理 Ctrl+A 全选，不参与列表/详情区全选
    if(document.activeElement && document.activeElement.classList && document.activeElement.classList.contains('ro-field')) return;
    // 录制快捷键态由其它监听负责，这里跳过
    if(document.querySelector('#scDisplay.rec')) return;

    const key = e.key;



    // 结构化搜索行打开时，Esc 关闭（由 bindFindRowsOnce 统一处理）

    // Ctrl+Shift+C = 复制 cURL。必须排在 Ctrl+C 之前：按住 Shift 时 key 是 'C'。
    if((e.ctrlKey || e.metaKey) && e.shiftKey && (key === 'c' || key === 'C')){
      e.preventDefault();
      const fs = (typeof selectedVisibleFlows === 'function') ? selectedVisibleFlows() : (curFlow() ? [curFlow()] : []);
      if(fs.length) copyAsCurl(fs);
      return;
    }
    // **更正**：**不要在这里绑 Ctrl+Shift+R**（清空会话）——
    // 它由**可配置快捷键系统**负责：`SC_DEFAULT = {ctrl:true,shift:true,alt:false,key:'r'}`（`:12734`）
    // + 匹配 `scMatch(e)`（`:12837`）+ **文档捕获阶段**的监听（`:12870-12895`，末尾 `, true`）→ `doClearFlows`。
    // 误判「此前根本没绑」（当时只在同一行 grep `shiftKey`+`'r'`，漏了 `scMatch` 这层间接）
    // 而在此补了一份 ⇒ **一次按键触发两次清空**（断言实测 `clearCalled=2`）⇒ 撤除。
    // Ctrl+Shift+I = 对选中会话打开 AI 助手。
    if((e.ctrlKey || e.metaKey) && e.shiftKey && !e.altKey && (key === 'i' || key === 'I')){
      e.preventDefault();
      openAIOperation();
      return;
    }
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (key === 'l' || key === 'L')){
      if(state.selectedId){
        e.preventDefault();
        if(virtEnsureVisible(state.selectedId)) paintSelection();
      }
      return;
    }
    // 复用既有 openDetailInWindow（详情区右键「新窗口打开」同款，函数声明 ⇒ 已提升）：
    // 写 localStorage 的 qing.detail.flowId → 请 Go 侧开独立窗口；宿主函数不存在时只 toast，不抛错。
    // 见 SPEC/ref §10
    // 原文：`Control+1/2/…/9` 按索引 / `Control+0` 右侧 / `Control+[` 向左 / `Control+]` 向右 / `Control+-` 上一次的Tab。
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (key === '[' || key === ']')){
      e.preventDefault();
      listTabStep(key === ']' ? 1 : -1);
      return;
    }
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (key === '-' || key === '_')){
      e.preventDefault();
      listTabBack();
      return;
    }
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && /^[0-9]$/.test(key)
       && (typeof scHLMod === 'undefined' || scHLMod !== 'ctrl')){
      // ⚠ 高亮修饰键若被用户改成 Ctrl（scHLMod==='ctrl'），Ctrl+1..5 属于「高亮」，这里让位。
      e.preventDefault();
      listTabByIndex(key === '0' ? -1 : Number(key) - 1);
      return;
    }
    // 见 SPEC/ref §10
    // 复用既有 `replayFlow(f)`（会话右键「重发」同一条链，`:7427`）；`replayBlockReason` 会负责不可重发的提示。
    // 无选中会话时**放行**（不吞按键）；输入框由本处理器开头的 isTypingEl 守卫保护。
    if((e.ctrlKey || e.metaKey) && e.shiftKey && !e.altKey && key === 'Enter'){
      const _fs = (typeof selectedVisibleFlows === 'function') ? selectedVisibleFlows() : [];
      if(_fs.length > 1){ e.preventDefault(); toast('仅支持单条会话操作'); return; }
      const _f = _fs[0] || curFlow();
      if(_f && window.QRest && typeof window.QRest.composeFromFlow === 'function'){ e.preventDefault(); window.QRest.composeFromFlow(_f); return; }
      if(_f){ e.preventDefault(); rpdOpen(_f); return; }
    }
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && key === 'Enter'){
      const _fs = (typeof selectedVisibleFlows === 'function') ? selectedVisibleFlows() : [];
      if(_fs.length > 1){ e.preventDefault(); replayFlowsN(_fs, 1, 0, 0, false); return; }
      const _f = _fs[0] || curFlow();
      if(_f){ e.preventDefault(); replayFlow(_f); return; }
    }
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (key === 'n' || key === 'N')){
      e.preventDefault();
      openDetailInWindow();
      return;
    }
    // Ctrl+C = 复制 URL，**上下文感知**：只在「列表区且没有文本选区」时接手，其余一律放行 ——
    // · 输入框 / 只读字段：上面的守卫已经 return（保留原生复制）
    // · 有文本选区：放行（保住详情区与列表里选中文本的复制）
    // · 焦点/最后交互在详情区：放行
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && (key === 'c' || key === 'C')){
      if(hasTextSelection()) return;
      const ae = document.activeElement;
      const inList = !!($('#listPane') && $('#listPane').contains(ae)) || state.lastArea === 'list';
      const inDetail = !!($('#detailPane') && $('#detailPane').contains(ae)) || state.lastArea === 'detail';
      if(!inList || inDetail) return;
      e.preventDefault();
      const _fs2 = (typeof selectedVisibleFlows === 'function') ? selectedVisibleFlows() : [];
      if(_fs2.length > 1 && typeof copyFlowPart === 'function'){ copyFlowPart(_fs2, 'url'); return; }
      const fc2 = _fs2[0] || curFlow(); if(fc2) copyText(flowURL(fc2), '已复制 URL');
      return;
    }
    // Enter = 打开详情。只在焦点确实落在列表（或 body）上时触发，避免在弹窗/按钮上误触；
    // 输入框内的 Enter 已由上面的守卫放行（搜索框、命名框要用它）。
    if(key === 'Enter' && !e.ctrlKey && !e.metaKey && !e.altKey){
      const ae = document.activeElement;
      if(state.lastArea === 'list' && (ae === document.body || ($('#listPane') && $('#listPane').contains(ae)))){
        e.preventDefault();
        openDetail(); renderDetail();
      }
      return;
    }
    // Ctrl+O = 打开 HAR（Chromium 默认是「打开文件」，必须 preventDefault）
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && (key === 'o' || key === 'O')){
      e.preventDefault();
      importFlowsFile('har');
      return;
    }
    if((e.ctrlKey || e.metaKey) && !e.shiftKey && (key === 'u' || key === 'U')){
      e.preventDefault();
      toast('查看 URL 弹窗暂未实现，敬请期待');
      return;
    }
    const ek = window.QPLAT ? QPLAT.eventKey(e) : String(key || '').toLowerCase();
    if(e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && ek === 's'){
      e.preventDefault();
      const _fscg = (typeof selectedVisibleFlows === 'function') ? selectedVisibleFlows() : [];
      if(_fscg.length > 1){ toast('仅支持单条会话操作'); return; }
      const fcg = _fscg[0] || curFlow(); if(fcg) codegenOpen(fcg);
      return;
    }
    if(e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && ek === 'u'){
      e.preventDefault();
      const _fsqr = (typeof selectedVisibleFlows === 'function') ? selectedVisibleFlows() : [];
      if(_fsqr.length > 1){ toast('仅支持单条会话操作'); return; }
      const fc4 = _fsqr[0] || curFlow(); if(fc4) openFlowQR(fc4);
      return;
    }
    // 区域感知 Ctrl/Cmd+A
    if((e.ctrlKey || e.metaKey) && (key === 'a' || key === 'A')){
      // 判定当前位于哪个区域：优先看活动元素，其次看选区，最后看最后交互区域
      let area = state.lastArea;
      if($('#detailPane').contains(document.activeElement)) area = 'detail';
      else if($('#listPane').contains(document.activeElement)) area = 'list';
      else {
        const sel = window.getSelection();
        if(sel && sel.anchorNode){
          if($('#detailPane').contains(sel.anchorNode)) area = 'detail';
          else if($('#listPane').contains(sel.anchorNode)) area = 'list';
        }
      }
      if(area === 'list'){
        e.preventDefault();
        selectAllFlows();
        return;
      }
      if(area === 'detail'){
        e.preventDefault();
        // 依据当前激活/悬停的面板，仅在该面板内全选文本（请求面板 / 响应面板）
        let root = $('#reqBody');
        if($('#respPane').contains(document.activeElement) ||
           ($('#respBody').contains(document.activeElement))) root = $('#respBody');
        else {
          const sel = window.getSelection();
          if(sel && sel.anchorNode && $('#respBody').contains(sel.anchorNode)) root = $('#respBody');
          else if(state.lastDetailPane === 'resp') root = $('#respBody');
        }
        // **先找正文元素，再退回滚动容器**。
        // 顺序很关键：正文元素与提示条（「非 JSON 内容，已按原文展示」/「内容过大…」）
        // 是同级兄弟，而 .det-scroll 把两者一起包住 —— 先取 .det-scroll 会把提示条
        // 也圈进选区。用户要的是「只选中响应体正文」。
        const vb = root.querySelector('.vbody');
        if(vb && selectVirtualBodyAll(vb)){ e.preventDefault(); return; }
        const scope = root.querySelector('.json-view, .raw-view, .raw-view-inner, .hex-view, .hex-view-inner, .hdr-table, .kv-table, .ov-table, .multipart-table') ||
                      root.querySelector('.det-scroll') ||
                      root;
        selectTextWithin(scope);
        // 兜底：即使 scope 内没有可选文本也吞掉，避免整页全选
        e.preventDefault();
        return;
      }
      // ：其它区域**主动吞掉** Ctrl+A —— 绝不落到浏览器默认的「选中整个页面」
      e.preventDefault();
    }

    // Shift+A：从锚点到“当前最后一条选中”的区间全选（需求2）
    if(e.shiftKey && !e.ctrlKey && !e.metaKey && (key === 'A' || key === 'a')){
      if(state.selAnchor && state.selectedId){
        e.preventDefault();
        selectRange(state.selAnchor, state.selectedId);
        return;
      }
    }

    // 删除选中会话（Del / Backspace）
    if(key === 'Delete' || key === 'Backspace'){
      if(state.selectedIds.size){
        e.preventDefault();
        deleteSelectedFlows();
        return;
      }
    }

    // 上下方向键：在当前排序的可见列表中移动选中。
    // （UI 交互对齐 `capture/list`）：
    // · 裸 ↑/↓ = 移动一位（单选，原有行为）
    // · **Shift+↑/↓ = 上下连续选择**（从锚点扩到新目标，复用 selectRange）
    if(key === 'ArrowDown' || key === 'ArrowUp'){
      const order = sortedFlows().filter(passFilter).map(f => f.id);
      if(!order.length) return;
      e.preventDefault();
      const mod = (e.ctrlKey || e.metaKey);
      if(e.altKey && !e.shiftKey && !mod){
        const endId = (key === 'ArrowDown') ? order[order.length - 1] : order[0];
        selectOne(endId);
        if(virtEnsureVisible(endId)) paintSelection();
        return;
      }
      let idx = order.indexOf(state.selectedId);
      if(idx < 0) idx = key === 'ArrowDown' ? -1 : order.length;
      idx = key === 'ArrowDown' ? Math.min(idx + 1, order.length - 1) : Math.max(idx - 1, 0);
      const target = order[idx];
      if(e.shiftKey && !mod){
        // 连续选择：锚点不动，把区间扩到新目标（selectRange 会同步 selectedIds / selectedId 并重绘）
        const anchor = state.selAnchor || state.selectedId || target;
        state.selAnchor = anchor;
        selectRange(anchor, target);
        if(virtEnsureVisible(target)) paintSelection();
        return;
      }
      selectOne(target);                                  // 同步：state + 旧 DOM 蓝条
      // 虚拟化后目标行可能不在 DOM 里。virtEnsureVisible 内部会重建 #flowBody.innerHTML，
      // 新建的 tr 是干净的、**没有 .sel class**——所以重建后必须再 paintSelection 一次。
      // selectOne 里那次 paint 只对旧 DOM 有效，对重建后的 tr 没作用。
      if(virtEnsureVisible(target)) paintSelection();
      return;
    }

    // Esc：详情浮窗打开时先关浮窗（保留选中，与官方"退出 Esc"一致）；
    // 再次 Esc 才清空选中
    if(key === 'Escape'){
      if(state.detailOpen){
        closeDetail();
        return;
      }
      if(state.selectedIds.size){
        state.selectedIds = new Set();
        state.selectedId = null;
        state.selAnchor = null;
        state.selDimmed = false;
        paintSelection(); renderDetail();
      }
      return;
    }
  });
}

// 仅选中某个容器内的文本（模拟“区域内 Ctrl+A”）
function selectTextWithin(container){
  try{
    const range = document.createRange();
    range.selectNodeContents(container);
    const sel = window.getSelection();
    sel.removeAllRanges();
    sel.addRange(range);
  }catch(e){}
}

