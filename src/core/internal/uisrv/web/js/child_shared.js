// ============================================================================
// child_shared.js — 全站与 27 个子窗口共用的常驻核心工具
//
// 为什么独立成常驻脚本：
// childlibs.go 会按子路由裁剪 rules_rewrite_editor.js / tool_windows.js /
// history_workbench.js 等重型业务脚本；过去这些文件里混放了主题、tooltip、
// 过滤器校验、代码着色叠层、跨窗新建意图监听、以及会话批次引用工具，导致
// 裁剪后多个子窗在初始化或交互时抛出 ReferenceError。
// 统一收敛到此常驻脚本后，所有子窗都能稳定拿到这些公共能力，同时保留裁剪提速。
// ============================================================================

// ---------- 通用：给裸 textarea 挂一层着色叠层 ----------
// 为什么运行时挂而不是改模板：断点/WS 的编辑器是**动态重建**的，模板里改一次只在首渲染生效。
// 做法：用 computedStyle 把 textarea 的字体/内边距/行高逐字抄到 <pre>，保证光标与文字不错位；
// 外层 wrapper 复制 textarea 的边框/背景/尺寸，textarea 自身变透明只留光标。
const CODE_HL_BOUND = new WeakMap();
function codeHL(ta, langFn){
  if(ta && ta.dataset && ta.dataset.cm === '1') return;   // ：CM6 接管着色
  if(!ta || CODE_HL_BOUND.has(ta)) return;
  const cs = getComputedStyle(ta);
  const wrap = document.createElement('div');
  wrap.className = 'code-hlwrap';
  wrap.style.position = 'relative';
  wrap.style.display = 'block';
  wrap.style.boxSizing = cs.boxSizing;
  // 边框与背景交由 CSS 语义类驱动，避免把初始化瞬间的旧主题色值内联冻结。
  wrap.style.borderRadius = cs.borderRadius;
  wrap.style.overflow = 'hidden';
  if(cs.height && cs.height !== 'auto') wrap.style.height = cs.height;
  if(cs.minHeight && cs.minHeight !== '0px') wrap.style.minHeight = cs.minHeight;
  if(cs.flex && cs.flex !== '0 1 auto') wrap.style.flex = cs.flex;

  const pre = document.createElement('pre');
  pre.className = 'code-hl';
  pre.setAttribute('aria-hidden', 'true');
  // 逐字抄排版（这四项错一个都会错位）
  pre.style.margin = '0';
  pre.style.padding = cs.padding;
  pre.style.font = cs.font;
  pre.style.lineHeight = cs.lineHeight;
  pre.style.letterSpacing = cs.letterSpacing;
  pre.style.tabSize = cs.tabSize;
  pre.style.whiteSpace = 'pre';
  pre.style.overflow = 'auto';
  pre.style.pointerEvents = 'none';
  pre.style.background = 'transparent';
  pre.style.color = 'var(--k-codefg)';
  pre.style.border = '0';
  pre.style.outline = '0';

  ta.parentNode.insertBefore(wrap, ta);
  wrap.appendChild(pre);
  wrap.appendChild(ta);
  ta.classList.add('code-area-hl');
  ta.style.position = 'absolute';
  ta.style.inset = '0';
  ta.style.width = '100%';
  ta.style.height = '100%';
  ta.style.resize = 'none';
  ta.style.background = 'transparent';
  ta.style.border = '0';
  ta.style.outline = '0';

  const MAX = 64 * 1024;
  let raf = 0;
  const paint = function(){
    raf = 0;
    const src = String(ta.value || '');
    const lang = langFn();
    // ：>64KB 只给可视窗口上色（原先整段纯文本）
    if(!qhlPaintPreWindowed(pre, src, lang, { scrollTop: ta.scrollTop, clientHeight: ta.clientHeight })){
      if(src.length > MAX) pre.textContent = src;
      else pre.innerHTML = qhlLines(src, lang).join('\n');
    }
    pre.scrollTop = ta.scrollTop;
    pre.scrollLeft = ta.scrollLeft;
  };
  const onInput = function(){ if(!raf) raf = requestAnimationFrame(paint); };
  const onScroll = function(){
    pre.scrollTop = ta.scrollTop; pre.scrollLeft = ta.scrollLeft;
    if(String(ta.value || '').length > QHL_WINDOW_MAX) onInput();
  };
  ta.addEventListener('input', onInput);
  ta.addEventListener('scroll', onScroll);
  CODE_HL_BOUND.set(ta, { wrap: wrap, pre: pre, paint: paint, onInput: onInput, onScroll: onScroll });
  paint();
  return null;
}
function codeHLFor(ta, langFn){
  if(ta && ta.dataset && ta.dataset.cm === '1') return;   // ：CM6 接管着色
  if(!ta) return;
  if(CODE_HL_BOUND.has(ta)){ CODE_HL_BOUND.get(ta).paint(); return; }
  codeHL(ta, langFn);
}

// ---------- 过滤表达式（A9）：校验与提示 ----------
// 语法**只在 Go 侧实现一份**（proxy/filter.go），前端不复制一套：
// 两边各写一份，迟早出现"界面说合法、内核说不合法"这种最难排查的分歧。
// 这里只负责把内核的结论（含位置信息）画到输入框下面。
//
// filterValidate 返回 Promise<boolean>。内核不可达时**放行**（返回 true）：
// 界面与内核的连通性不该成为"能不能保存规则"的前提，真有问题还有保存时的 400 兜底。
async function filterValidate(expr, errElId){
  const s = String(expr || '').trim();
  if(!s){ filterShowErr(errElId, ''); return true; }
  try{
    const r = await fetch(CORE + '/api/filter/validate', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({filter: s}),
    });
    if(!r.ok){ filterShowErr(errElId, ''); return true; }
    const j = await r.json();
    if(j && j.ok){ filterShowErr(errElId, ''); return true; }
    filterShowErr(errElId, (j && j.error) || t('filter.expr_invalid'));
    return false;
  }catch(e){ filterShowErr(errElId, ''); return true; }
}

function filterShowErr(errElId, msg){
  if(!errElId) return;
  const el = document.getElementById(errElId);
  if(!el) return;
  if(msg){ el.innerHTML = qSvg('ic_warning') + ' ' + esc(msg); el.style.display = ''; }
  else { el.textContent = ''; el.style.display = 'none'; }
}

// ---------- 深色 Tooltip（全站与所有子窗口共用）----------
var RCTIP = (function(){
  var DECOR = '.qlist-badge,.rp-mark,.org-badge,.gw-tag,.rw-ind,.rw-foldind,.qs-cnt,svg,img,input,button';
  var DELAY = 300;
  var USER_SCROLL_WINDOW_MS = 160;
  var BLUR_DEBOUNCE_MS = 80;
  var tip = null, timer = 0, closeTimer = 0, blurTimer = 0, cur = null, pending = null;
  var lastX = 0, lastY = 0, track = false, userScrollUntil = 0;

  function tipEl(){
    if(tip && tip.isConnected) return tip;
    tip = document.createElement('div');
    tip.id = 'rcTip';
    tip.hidden = true;
    tip.addEventListener('mouseenter', function(){
      if(closeTimer){ clearTimeout(closeTimer); closeTimer = 0; }
      if(timer){ clearTimeout(timer); timer = 0; }
      pending = null;
    });
    tip.addEventListener('mouseleave', function(e){
      if(e.relatedTarget && cur && cur.contains(e.relatedTarget)) return;
      hide();
    });
    document.body.appendChild(tip);
    return tip;
  }
  function textOf(node){
    if(!node) return '';
    var c = node.cloneNode(true);
    var dec = c.querySelectorAll ? c.querySelectorAll(DECOR) : [];
    for(var i = 0; i < dec.length; i++){ if(dec[i].parentNode) dec[i].parentNode.removeChild(dec[i]); }
    return String(c.textContent || '').replace(/\s+/g, ' ').trim();
  }
  var TRUNC_STOP = 'table,tbody,thead,tr';
  function truncBox(node){
    var e = node;
    while(e && e.nodeType === 1 && e !== document.body && e !== document.documentElement){
      var cs = getComputedStyle(e);
      var ox = cs.overflowX;
      if((ox === 'hidden' || ox === 'clip') && String(e.textContent || '').trim()) return e;
      if(ox === 'auto' || ox === 'scroll') return null;
      if(e.matches && e.matches(TRUNC_STOP)) return null;
      e = e.parentElement;
    }
    return null;
  }
  function isTrunc(e){ return !!e && e.scrollWidth > e.clientWidth + 1; }

  function adoptTitle(node){
    var e = node.closest ? node.closest('[title]') : null;
    if(!e) return;
    var txt = String(e.getAttribute('title') || '');
    if(!txt){ e.removeAttribute('title'); return; }
    if(!e.hasAttribute('data-tip')){
      e.setAttribute('data-tip', txt);
      if(!e.hasAttribute('aria-label')) e.setAttribute('aria-label', txt);
    }
    e.removeAttribute('title');
  }

  function resolve(node){
    var hit = node.closest ? node.closest('[data-tip]') : null;
    if(hit) return hit;
    return truncBox(node);
  }
  function hide(){
    if(timer){ clearTimeout(timer); timer = 0; }
    if(closeTimer){ clearTimeout(closeTimer); closeTimer = 0; }
    if(blurTimer){ clearTimeout(blurTimer); blurTimer = 0; }
    cur = null;
    pending = null;
    track = false;
    if(tip){ tip.classList.remove('show'); tip.classList.remove('scrollable'); tip.hidden = true; }
  }
  function show(node, x, y){
    var txt = '';
    var hasTip = !!(node.getAttribute && node.getAttribute('data-tip'));
    var tipTxt = hasTip ? String(node.getAttribute('data-tip') || '').trim() : '';
    var box = truncBox(node);
    if(hasTip && node.getAttribute('data-tip-always') === '1'){
      txt = tipTxt;
    } else if(box && isTrunc(box)){
      txt = textOf(box);
    } else if(hasTip){
      txt = tipTxt;
    }
    if(!txt.trim()) return;
    var t = tipEl();
    t.textContent = '';
    var span = document.createElement('span');
    span.className = 'tt-txt';
    var urlPattern = /https?:\/\/[^\s]+/gi, match, start = 0;
    while((match = urlPattern.exec(txt))){
      span.appendChild(document.createTextNode(txt.slice(start, match.index)));
      var parts = match[0].split(/([\/?&=#])/);
      for(var i = 0; i < parts.length; i++){
        span.appendChild(document.createTextNode(parts[i]));
        if(/^[\/?&=#]$/.test(parts[i])) span.appendChild(document.createElement('wbr'));
      }
      start = match.index + match[0].length;
    }
    span.appendChild(document.createTextNode(txt.slice(start)));
    if(window.QPLAT && typeof QPLAT.formatShortcutText === 'function' && span.childNodes.length === 1 && span.childNodes[0].nodeType === 3){
      span.textContent = QPLAT.formatShortcutText(span.textContent);
    }
    t.appendChild(span);
    if(node.getAttribute && node.getAttribute('data-tip-k')){
      var k = document.createElement('span');
      k.className = 'tt-k';
      var rawK = node.getAttribute('data-tip-k');
      k.textContent = window.QPLAT ? QPLAT.formatShortcut(rawK) : rawK;
      t.appendChild(k);
    }
    t.classList.remove('scrollable');
    t.hidden = false;
    t.classList.add('show');
    if(t.scrollHeight > t.clientHeight + 1) t.classList.add('scrollable');
    var w = t.offsetWidth, h = t.offsetHeight;
    var left = x + 12, top = y + 16;
    if(left + w > window.innerWidth - 8){
      left = Math.max(8, x - w - 12);
      left = Math.min(left, window.innerWidth - w - 8);
      left = Math.max(8, left);
    }
    if(top + h > window.innerHeight - 8){
      top = Math.max(8, y - h - 16);
      top = Math.min(top, window.innerHeight - h - 8);
      top = Math.max(8, top);
    }
    t.style.left = Math.round(left) + 'px';
    t.style.top = Math.round(top) + 'px';
  }
  function schedule(node, x, y){
    if(timer){ clearTimeout(timer); timer = 0; }
    cur = node;
    lastX = x; lastY = y;
    var hasPtr = !(x === 0 && y === 0);
    track = hasPtr;
    timer = setTimeout(function(){
      timer = 0;
      track = false;
      if(cur !== node || !node.isConnected) return;
      var px = lastX, py = lastY;
      if(!hasPtr){
        var rr = node.getBoundingClientRect();
        px = rr.left + Math.min(24, rr.width / 2);
        py = rr.top + Math.min(16, rr.height / 2);
      }
      show(node, px, py);
    }, DELAY);
  }
  function mount(){
    tipEl();
    document.addEventListener('pointermove', function(e){
      if(closeTimer && pending){ pending.x = e.clientX; pending.y = e.clientY; }
      if(!track) return;
      lastX = e.clientX; lastY = e.clientY;
    }, true);
    document.addEventListener('mouseover', function(e){
      var target = e.target;
      if(!target || target.nodeType !== 1) return;
      if(tip && tip.contains(target)){
        if(closeTimer){ clearTimeout(closeTimer); closeTimer = 0; }
        if(timer){ clearTimeout(timer); timer = 0; }
        pending = null;
        return;
      }
      if(closeTimer){
        if(cur && cur.contains(target)){
          clearTimeout(closeTimer); closeTimer = 0; pending = null;
        } else {
          adoptTitle(target);
          var next = resolve(target);
          pending = next ? {node:next, x:e.clientX, y:e.clientY} : null;
        }
        return;
      }
      adoptTitle(target);
      var node = resolve(target);
      if(!node || node === cur) return;
      schedule(node, e.clientX, e.clientY);
    }, true);
    document.addEventListener('mouseout', function(e){
      if(pending && pending.node.contains(e.target) &&
         !(e.relatedTarget && e.relatedTarget.nodeType && pending.node.contains(e.relatedTarget))) pending = null;
      if(!cur || (tip && tip.contains(e.target)) || !cur.contains(e.target)) return;
      var to = e.relatedTarget;
      if(to && tip && tip.contains(to)) return;
      if(to && cur.contains(to)) return;
      if(tip && tip.classList.contains('show') && tip.classList.contains('scrollable')){
        if(closeTimer) clearTimeout(closeTimer);
        closeTimer = setTimeout(function(){
          var next = pending;
          hide();
          if(next && next.node.isConnected) schedule(next.node, next.x, next.y);
        }, 150);
      } else hide();
    }, true);
    function inTip(t){
      return !!(tip && t && t.nodeType === 1 && (t === tip || tip.contains(t)));
    }
    function isActive(){
      return !!(cur || timer || (tip && tip.classList.contains('show')));
    }
    function isTypingTarget(el){
      if(!el || el.nodeType !== 1) return false;
      var tag = el.tagName;
      return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || !!el.isContentEditable;
    }
    function isScrollKey(key){
      return key === 'PageUp' || key === 'PageDown' || key === 'Home' || key === 'End' ||
             key === 'ArrowUp' || key === 'ArrowDown' || key === ' ';
    }
    document.addEventListener('pointerdown', function(e){
      if(tip && tip.classList.contains('scrollable') && tip.contains(e.target)) return;
      hide();
    }, true);
    window.addEventListener('wheel', function(e){
      if(!isActive() || inTip(e.target)) return;
      userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    }, { capture: true, passive: true });
    window.addEventListener('touchmove', function(e){
      if(!isActive() || inTip(e.target)) return;
      userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    }, { capture: true, passive: true });
    document.addEventListener('keydown', function(e){
      if(!isActive() || !e || e.defaultPrevented || e.isComposing || e.keyCode === 229) return;
      if(!isScrollKey(e.key) || isTypingTarget(e.target) || inTip(e.target)) return;
      userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    }, false);
    window.addEventListener('scroll', function(e){
      if(inTip(e.target)) return;
      if(Date.now() > userScrollUntil) return;
      hide();
    }, true);
    window.addEventListener('blur', function(){
      if(blurTimer){ clearTimeout(blurTimer); blurTimer = 0; }
      if(!isActive()) return;
      blurTimer = setTimeout(function(){
        blurTimer = 0;
        if(!isActive()) return;
        try{ if(document.hasFocus && document.hasFocus()) return; }catch(e){}
        hide();
      }, BLUR_DEBOUNCE_MS);
    });
    window.addEventListener('focus', function(){
      if(blurTimer){ clearTimeout(blurTimer); blurTimer = 0; }
    });
    window.addEventListener('resize', hide);
    document.addEventListener('keydown', function(e){
      if(e.key !== 'Escape') return;
      if(tip && tip.classList.contains('show')){
        hide();
        e.preventDefault();
        e.stopImmediatePropagation();
      }
    }, true);
  }
  return { mount:mount, hide:hide, show:show, textOf:textOf };
})();

function mountTooltips(){ RCTIP.mount(); }

// ---------- 主题 / 强调色 / 浮层质感（深色 / 浅色 / 跟随系统）----------
const THEME_KEY = 'qing.theme';
const THEME_EFF_KEY = 'qing.theme.effective';
let themeMode = 'dark';
let themeSeq = 0;
let _themeWritePending = 0;
let _sysThemeMQ = null;
let _activeThemeVT = null;
let _themeAnimToken = 0;
let _themeGuardRaf1 = 0;
let _themeGuardRaf2 = 0;

function _cancelThemeGuardRaf(){
  if(_themeGuardRaf1){ cancelAnimationFrame(_themeGuardRaf1); _themeGuardRaf1 = 0; }
  if(_themeGuardRaf2){ cancelAnimationFrame(_themeGuardRaf2); _themeGuardRaf2 = 0; }
}

// 切主题瞬间临时屏蔽子控件独立 transition（如按钮/列表行 130ms 色值过渡），
// 强制一帧内所有元素同步落定到新主题色，根治色块错拍与中途灰闪。
function _withThemeSwitchGuard(fn){
  const root = document.documentElement;
  if(!root){ fn(); return; }
  _cancelThemeGuardRaf();
  root.classList.add('theme-switching');
  try{ fn(); } finally {
    try{ void root.offsetHeight; }catch(e){}
    if(typeof requestAnimationFrame === 'function'){
      _themeGuardRaf1 = requestAnimationFrame(() => {
        _themeGuardRaf1 = 0;
        _themeGuardRaf2 = requestAnimationFrame(() => {
          _themeGuardRaf2 = 0;
          if(!_activeThemeVT) root.classList.remove('theme-switching');
        });
      });
    }else{
      if(!_activeThemeVT) root.classList.remove('theme-switching');
    }
  }
}

function _themeTransitionDurationMs(){
  const b = document.body;
  if(!b) return 0;
  if(b.classList.contains('motion-reduced')) return 0;
  try{
    if((b.dataset.motion === 'system' || !b.dataset.motion) &&
       window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches){
      return 0;
    }
  }catch(e){}
  try{
    const raw = getComputedStyle(b).getPropertyValue('--m-theme').trim();
    if(raw){
      const n = raw.endsWith('ms') ? parseFloat(raw) : (raw.endsWith('s') ? parseFloat(raw) * 1000 : parseFloat(raw));
      if(Number.isFinite(n)) return Math.max(0, n);
    }
  }catch(e){}
  return b.classList.contains('motion-eco') ? 240 : 420;
}

function _themeClickOrigin(evt, anchor){
  if(evt && typeof evt.clientX === 'number' && typeof evt.clientY === 'number' && (evt.clientX !== 0 || evt.clientY !== 0)){
    return { x: evt.clientX, y: evt.clientY };
  }
  const el = anchor || (evt && evt.currentTarget && typeof evt.currentTarget.getBoundingClientRect === 'function' ? evt.currentTarget : null);
  if(el && typeof el.getBoundingClientRect === 'function'){
    const r = el.getBoundingClientRect();
    if(r.width > 0 || r.height > 0){
      return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
    }
  }
  return { x: window.innerWidth / 2, y: window.innerHeight / 2 };
}

// GPU 合成层圆形扩散过渡（View Transitions API + clip-path: circle）：
// - 双向均从点击坐标向外扩散至覆盖最远视口角；
// - 快速连点时立即 skipTransition() 打断旧过渡，从新点击点重启；
// - 减弱档 / 不可见 / 不支持 API 时静默退化为无闪烁瞬切。
function _runThemeCircleTransition(x, y, commitDomFn){
  const root = document.documentElement;
  if(_activeThemeVT){
    try{ _activeThemeVT.skipTransition(); }catch(e){}
    _activeThemeVT = null;
  }
  const dur = _themeTransitionDurationMs();
  const canVT = dur > 0 &&
    typeof document.startViewTransition === 'function' &&
    document.visibilityState === 'visible' &&
    !window.__qingWinHidden;
  if(!canVT){
    _withThemeSwitchGuard(commitDomFn);
    return;
  }
  const vw = Math.max(1, window.innerWidth || (root ? root.clientWidth : 1));
  const vh = Math.max(1, window.innerHeight || (root ? root.clientHeight : 1));
  const cx = Math.max(0, Math.min(vw, Number.isFinite(x) ? x : vw / 2));
  const cy = Math.max(0, Math.min(vh, Number.isFinite(y) ? y : vh / 2));
  const endRadius = Math.hypot(Math.max(cx, vw - cx), Math.max(cy, vh - cy));
  const myToken = ++_themeAnimToken;
  _cancelThemeGuardRaf();
  let vt = null;
  try{
    vt = document.startViewTransition(() => {
      if(root) root.classList.add('theme-switching');
      commitDomFn();
      try{ if(root) void root.offsetHeight; }catch(e){}
    });
  }catch(e){
    _withThemeSwitchGuard(commitDomFn);
    return;
  }
  _activeThemeVT = vt;
  if(vt && vt.ready && typeof vt.ready.then === 'function'){
    vt.ready.then(() => {
      if(myToken !== _themeAnimToken) return;
      try{
        root.animate(
          {
            clipPath: [
              'circle(0px at ' + cx + 'px ' + cy + 'px)',
              'circle(' + endRadius + 'px at ' + cx + 'px ' + cy + 'px)'
            ]
          },
          {
            duration: dur,
            easing: 'cubic-bezier(0.22, 1, 0.36, 1)',
            fill: 'both',
            pseudoElement: '::view-transition-new(root)'
          }
        );
      }catch(e){}
    }).catch(() => {});
  }
  if(vt && vt.finished && typeof vt.finished.finally === 'function'){
    vt.finished.catch(() => {}).finally(() => {
      if(_activeThemeVT === vt) _activeThemeVT = null;
      if(myToken === _themeAnimToken && root) root.classList.remove('theme-switching');
    });
  }else{
    _activeThemeVT = null;
    if(root) root.classList.remove('theme-switching');
  }
}

function resolveTheme(mode){
  if(mode === 'system'){
    try{
      const eff = localStorage.getItem(THEME_EFF_KEY);
      if(eff === 'light' || eff === 'dark') return eff;
    }catch(e){}
    try{
      const ssr = document.documentElement && document.documentElement.dataset ? document.documentElement.dataset.ssrTheme : '';
      if(ssr === 'light' || ssr === 'dark') return ssr;
    }catch(e){}
    try{
      return window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
    }catch(e){ return 'dark'; }
  }
  return mode === 'light' ? 'light' : 'dark';
}

function _sysThemeMedia(){
  try{
    return window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
  }catch(e){ return 'dark'; }
}

function _currentEffectiveTheme(){
  return (document.documentElement && document.documentElement.classList.contains('light')) ? 'light' : 'dark';
}

function applyThemeEffective(effective, mode, persist, opts){
  if(mode !== 'dark' && mode !== 'light' && mode !== 'system') mode = 'dark';
  const light = effective === 'light';
  const root = document.documentElement;
  const curLight = !!(root && root.classList.contains('light'));
  const bodyLight = !!(document.body && document.body.classList.contains('light'));
  const prevMode = themeMode;
  const prevEff = curLight ? 'light' : 'dark';
  let prevStoredMode = null;
  try{ prevStoredMode = localStorage.getItem(THEME_KEY); }catch(e){}
  const alreadySame = (curLight === light) && (bodyLight === light) &&
    (themeMode === mode) && (document.body && document.body.dataset.themeMode === mode);
  if(alreadySame && !persist){
    bindKernelThemeSync();
    return;
  }
  themeMode = mode;
  const mySeq = ++themeSeq;
  const doDom = () => {
    try{ if(root) root.classList.toggle('light', light); }catch(e){}
    if(document.body) document.body.classList.toggle('light', light);
    const eff = light ? 'light' : 'dark';
    if(mode === 'light' || mode === 'dark'){
      try{ if(root) root.dataset.ssrTheme = eff; }catch(e){}
      try{ localStorage.setItem(THEME_EFF_KEY, eff); }catch(e){}
    }else if(opts && opts.syncEff){
      try{ if(root) root.dataset.ssrTheme = eff; }catch(e){}
      try{ localStorage.setItem(THEME_EFF_KEY, eff); }catch(e){}
    }
    if(typeof initAccent === 'function') initAccent();
    else if(typeof applyAccent === 'function') applyAccent(accentNow, false);
    if(document.body) document.body.dataset.themeMode = mode;
    if(typeof syncThemeButtons === 'function') syncThemeButtons(!!(opts && opts.animateButtons));
  };
  if(opts && opts.skipGuard){
    doDom();
  }else if(curLight !== light || bodyLight !== light){
    _withThemeSwitchGuard(doDom);
  }else{
    doDom();
  }
  bindKernelThemeSync();
  if(persist){
    _themeWritePending++;
    const rollback = () => {
      if(mySeq !== themeSeq) return;
      try{
        if(prevStoredMode === null) localStorage.removeItem(THEME_KEY);
        else localStorage.setItem(THEME_KEY, prevStoredMode);
      }catch(e){}
      applyThemeEffective(prevEff, prevMode, false, { syncEff: prevMode !== 'system' });
      if(typeof toast === 'function') toast(t('theme.save_failed_revert'));
    };
    try{ localStorage.setItem(THEME_KEY, mode); }catch(e){}
    try{
      fetch(CORE + '/api/theme', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ mode: mode })
      }).then(r => r.ok ? r.json() : null).then(j => {
        if(!j){ rollback(); return; }
        if(mySeq !== themeSeq) return;
        applyThemeKernel(j);
      }).catch(() => { rollback(); }).finally(() => {
        _themeWritePending = Math.max(0, _themeWritePending - 1);
      });
    }catch(e){
      _themeWritePending = Math.max(0, _themeWritePending - 1);
      rollback();
    }
  }
}

// 手动点击切换主题入口：支持点击坐标圆形扩散 + 「跟随系统」先取后端真实明暗再一次性扩散防二次跳变。
function applyThemeInteractive(mode, evt, anchor){
  if(mode !== 'dark' && mode !== 'light' && mode !== 'system') mode = 'dark';
  const origin = _themeClickOrigin(evt, anchor);
  const root = document.documentElement;
  const curLight = !!(root && root.classList.contains('light'));

  if(mode === 'system'){
    const prevMode = themeMode;
    const prevEff = _currentEffectiveTheme();
    let prevStoredMode = null;
    try{ prevStoredMode = localStorage.getItem(THEME_KEY); }catch(e){}
    themeMode = 'system';
    const mySeq = ++themeSeq;
    _themeWritePending++;
    if(document.body) document.body.dataset.themeMode = 'system';
    if(typeof syncThemeButtons === 'function') syncThemeButtons(true);
    bindKernelThemeSync();
    const finishSystem = (eff) => {
      if(mySeq !== themeSeq) return;
      eff = eff === 'light' ? 'light' : 'dark';
      const targetLight = eff === 'light';
      try{ if(root) root.dataset.ssrTheme = eff; }catch(e){}
      try{ localStorage.setItem(THEME_EFF_KEY, eff); }catch(e){}
      try{ localStorage.setItem(THEME_KEY, 'system'); }catch(e){}
      const nowLight = !!(root && root.classList.contains('light'));
      if(nowLight !== targetLight){
        _runThemeCircleTransition(origin.x, origin.y, () => {
          applyThemeEffective(eff, 'system', false, { skipGuard: true, syncEff: true });
        });
      }else{
        applyThemeEffective(eff, 'system', false, { syncEff: true });
      }
    };
    const rollbackSystem = () => {
      if(mySeq !== themeSeq) return;
      try{
        if(prevStoredMode === null) localStorage.removeItem(THEME_KEY);
        else localStorage.setItem(THEME_KEY, prevStoredMode);
      }catch(e){}
      applyThemeEffective(prevEff, prevMode, false, { syncEff: true });
      if(typeof toast === 'function') toast(t('theme.save_failed_revert'));
    };
    try{
      fetch(CORE + '/api/theme', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ mode: 'system' })
      }).then(r => r.ok ? r.json() : null).then(j => {
        if(mySeq !== themeSeq) return;
        if(!j){ rollbackSystem(); return; }
        finishSystem(j.theme ? j.theme : _sysThemeMedia());
      }).catch(() => {
        rollbackSystem();
      }).finally(() => {
        _themeWritePending = Math.max(0, _themeWritePending - 1);
      });
    }catch(e){
      _themeWritePending = Math.max(0, _themeWritePending - 1);
      rollbackSystem();
    }
    return;
  }

  const targetLight = mode === 'light';
  if(curLight === targetLight){
    applyThemeEffective(mode, mode, true, { animateButtons: true });
    return;
  }
  _runThemeCircleTransition(origin.x, origin.y, () => {
    applyThemeEffective(mode, mode, true, { skipGuard: true });
  });
}

function applyThemeKernel(tj){
  if(!tj) return false;
  const eff = tj.theme === 'light' ? 'light' : 'dark';
  const mode = (tj.mode === 'light' || tj.mode === 'dark' || tj.mode === 'system') ? tj.mode : eff;
  try{ document.documentElement.dataset.ssrTheme = eff; }catch(e){}
  try{ localStorage.setItem(THEME_EFF_KEY, eff); }catch(e){}
  try{ if(localStorage.getItem(THEME_KEY) !== mode) localStorage.setItem(THEME_KEY, mode); }catch(e){}
  applyThemeEffective(eff, mode, false, { syncEff: true });
  return true;
}

async function syncThemeFromKernel(){
  if(_themeWritePending > 0) return false;
  const seq = themeSeq;
  try{
    const r = await fetch(CORE + '/api/theme');
    if(!r.ok) return false;
    const tj = await r.json();
    if(seq !== themeSeq || _themeWritePending > 0) return false;
    return applyThemeKernel(tj);
  }catch(e){ return false; }
}

function onThemeStorage(v){
  const mode = (v === 'light' || v === 'dark' || v === 'system') ? v : 'dark';
  applyTheme(mode, false);
  if(mode === 'system') syncThemeFromKernel();
}

function applyThemeFromLocalOrSSR(){
  const root = document.documentElement;
  const ssr = (root && root.dataset && (root.dataset.ssrTheme === 'light' || root.dataset.ssrTheme === 'dark'))
    ? root.dataset.ssrTheme : '';
  if(ssr){
    let mode = '';
    try{ mode = localStorage.getItem(THEME_KEY) || ''; }catch(e){}
    if(mode !== 'light' && mode !== 'dark' && mode !== 'system') mode = ssr;
    // 已有 SSR 有效明暗时首帧保持 SSR 结果，避免用陈旧 localStorage 翻色闪烁，交由 syncThemeFromKernel 校准。
    themeMode = mode;
    if(document.body) document.body.dataset.themeMode = mode;
    if(typeof syncThemeButtons === 'function') syncThemeButtons(false);
    bindKernelThemeSync();
    return;
  }
  try{
    const t = localStorage.getItem(THEME_KEY);
    if(t) applyTheme(t, false);
    else applyTheme('dark', false);
  }catch(e){}
}

function bindKernelThemeSync(){
  if(window.__qingThemeSyncBound) return;
  window.__qingThemeSyncBound = true;
  window.addEventListener('storage', (e) => {
    if(!e || !e.key) return;
    if(e.key === THEME_KEY){ onThemeStorage(e.newValue); return; }
    if(e.key === THEME_EFF_KEY){
      if(themeMode === 'system' && (e.newValue === 'light' || e.newValue === 'dark')){
        try{ if(document.documentElement) document.documentElement.dataset.ssrTheme = e.newValue; }catch(err){}
        applyThemeEffective(e.newValue, 'system', false, { syncEff: true });
      }
      return;
    }
    if(e.key === ACCENT_KEY){ if(typeof initAccent === 'function') initAccent(); return; }
    if(e.key === SURFACE_KEY){ applySurface(e.newValue || 'glass', false); return; }
    if(e.key === GLASS_ALPHA_KEY){
      const raw = e.newValue;
      applyGlassAlpha((raw !== null && raw !== '') ? raw : GLASS_ALPHA_DEFAULT, false);
    }
  });
  watchSystemTheme();
  const syncIfVisible = () => {
    if(document.visibilityState !== 'visible' || window.__qingWinHidden) return;
    syncThemeFromKernel();
    if(typeof initSurface === 'function') initSurface();
  };
  window.addEventListener('focus', syncIfVisible);
  document.addEventListener('visibilitychange', syncIfVisible);
  window.addEventListener('qing:win-vis', (e) => { if(!e || !e.detail || e.detail.visible !== false) syncIfVisible(); });
}
bindKernelThemeSync();

const ACCENT_KEY = 'qing.accent';
const SURFACE_KEY = 'qing.surface';
const GLASS_ALPHA_KEY = 'qing.glass.alpha';
const GLASS_ALPHA_DEFAULT = 55;
const ACCENT_DEFAULT = '#fcb334';
let accentNow = ACCENT_DEFAULT;

function _hex2rgb(hex){
  hex = String(hex || '').trim().replace('#','');
  if(hex.length === 3) hex = hex[0]+hex[0]+hex[1]+hex[1]+hex[2]+hex[2];
  if(!/^[0-9a-fA-F]{6}$/.test(hex)) return null;
  return [parseInt(hex.slice(0,2),16), parseInt(hex.slice(2,4),16), parseInt(hex.slice(4,6),16)];
}
function _rgb2hex(r){ return '#' + r.map(v => Math.max(0,Math.min(255,Math.round(v))).toString(16).padStart(2,'0')).join(''); }
function _mixRgb(top, base, alpha){
  const t = _hex2rgb(top), b = _hex2rgb(base);
  if(!t || !b) return top;
  return _rgb2hex(t.map((v,i) => v*alpha + b[i]*(1-alpha)));
}
function _shade(hex, k){
  const c = _hex2rgb(hex); if(!c) return hex;
  return _rgb2hex(c.map(v => k >= 0 ? v + (255-v)*k : v*(1+k)));
}
function _relLum(rgb){
  const ch = v => { const s = v / 255; return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4); };
  return 0.2126 * ch(rgb[0]) + 0.7152 * ch(rgb[1]) + 0.0722 * ch(rgb[2]);
}
function _contrastRatio(a, b){
  const la = _relLum(a), lb = _relLum(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}
function _rgb2hsl(rgb){
  const r = rgb[0]/255, g = rgb[1]/255, b = rgb[2]/255;
  const mx = Math.max(r, g, b), mn = Math.min(r, g, b), l = (mx + mn) / 2;
  if(mx === mn) return [0, 0, l];
  const d = mx - mn, s = l > 0.5 ? d / (2 - mx - mn) : d / (mx + mn);
  let h = mx === r ? (g - b) / d + (g < b ? 6 : 0) : (mx === g ? (b - r) / d + 2 : (r - g) / d + 4);
  return [h / 6, s, l];
}
function _hsl2rgb(h, s, l){
  if(s === 0){ const v = l * 255; return [v, v, v]; }
  const q = l < 0.5 ? l * (1 + s) : l + s - l * s, p = 2 * l - q;
  const f = t => {
    if(t < 0) t += 1; if(t > 1) t -= 1;
    if(t < 1/6) return p + (q - p) * 6 * t;
    if(t < 1/2) return q;
    if(t < 2/3) return p + (q - p) * (2/3 - t) * 6;
    return p;
  };
  return [f(h + 1/3) * 255, f(h) * 255, f(h - 1/3) * 255];
}
function _adaptiveAccentText(hex, dark){
  const c = _hex2rgb(hex); if(!c) return hex;
  const bg = dark ? [43, 43, 43] : [255, 255, 255];
  const target = 2.55;
  if(_contrastRatio(c, bg) >= target) return hex;
  const hsl = _rgb2hsl(c);
  const s2 = hsl[1] > 0.08 ? Math.min(1, hsl[1] * 1.08) : hsl[1];
  let lo = dark ? hsl[2] : 0.18, hi = dark ? 0.92 : hsl[2];
  let best = _hsl2rgb(hsl[0], s2, dark ? hi : lo);
  for(let i = 0; i < 14; i++){
    const mid = (lo + hi) / 2;
    const cand = _hsl2rgb(hsl[0], s2, mid);
    if(_contrastRatio(cand, bg) >= target){
      best = cand;
      if(dark) hi = mid; else lo = mid;
    }else{
      if(dark) lo = mid; else hi = mid;
    }
  }
  return _rgb2hex(best);
}
function _inkOn(hex, dark){ return _adaptiveAccentText(hex, dark); }
function _inkTextOn(hex){
  const c = _hex2rgb(hex); if(!c) return '#1c1c1c';
  const lum = 0.299*c[0] + 0.587*c[1] + 0.114*c[2];
  return lum > 150 ? '#1c1c1c' : '#ffffff';
}

function applyAccent(hex, persist){
  const c = _hex2rgb(hex) ? ('#' + String(hex).replace('#','').toLowerCase()) : ACCENT_DEFAULT;
  const dark = !document.body.classList.contains('light');
  const bg = dark ? '#2b2b2b' : '#ffffff';
  const accText = _adaptiveAccentText(c, dark);
  const st = document.body.style;
  st.setProperty('--accent', c);
  st.setProperty('--accent2', dark ? _shade(c, 0.08) : _shade(c, -0.07));
  st.setProperty('--accent-text', accText);
  st.setProperty('--sel', dark ? _mixRgb(c, '#2b2b2b', 0.26) : _mixRgb(c, '#ffffff', 0.22));
  st.setProperty('--chipbg', _mixRgb(c, bg, 0.16));
  st.setProperty('--chipbd', _mixRgb(c, bg, 0.42));
  st.setProperty('--chipfg', accText);
  st.setProperty('--chipfg-deep', accText);
  st.setProperty('--hitbg', _mixRgb(c, bg, 0.40));
  st.setProperty('--hitfg', dark ? '#dfdfe0' : '#575859');
  const _rgb = _hex2rgb(c) || [252, 179, 52];
  st.setProperty('--accent-a15', 'rgba(' + _rgb.join(',') + ',.15)');
  st.setProperty('--accent-a10', 'rgba(' + _rgb.join(',') + ',.10)');
  const _ink = _inkTextOn(c);
  st.setProperty('--accent-ink', _ink);
  // 主按钮实底与高亮控件直接沿用原主题高亮色并配自动反色字，避免浅色主题强压暗产生色偏。
  st.setProperty('--btn-pri-solid', c);
  st.setProperty('--btn-pri-solid-hover', dark ? _shade(c, 0.12) : _shade(c, -0.07));
  st.setProperty('--btn-pri-solid-active', dark ? _shade(c, -0.09) : _shade(c, -0.14));
  st.setProperty('--btn-pri-ink', _ink);
  st.setProperty('--list-sel', dark ? _mixRgb(c, '#2b2b2b', 0.20) : _mixRgb(c, '#ffffff', 0.13));
  st.setProperty('--list-sel-press', dark ? _mixRgb(c, '#2b2b2b', 0.24) : _mixRgb(c, '#ffffff', 0.16));
  st.setProperty('--list-sel-solid-press', _shade(c, -0.065));
  st.setProperty('--list-sel-ink', dark ? '#f0f0f2' : '#24272c');
  st.setProperty('--list-sel-ink-muted', dark ? 'rgba(240,240,242,.60)' : 'rgba(36,39,44,.58)');
  accentNow = c;
  if(persist){ try{ localStorage.setItem(ACCENT_KEY, c); }catch(e){} }
  syncAccentRow();
}

function syncAccentRow(){
  const row = document.getElementById('accRow'); if(!row) return;
  row.querySelectorAll('.acc-sw').forEach(b => {
    b.classList.toggle('on', String(b.dataset.acc).toLowerCase() === String(accentNow).toLowerCase());
  });
  const now = document.getElementById('accNow');
  if(now){
    let nm = '';
    row.querySelectorAll('.acc-sw.on').forEach(b => { nm = b.getAttribute('data-tip') || b.getAttribute('title') || ''; });
    now.textContent = (nm ? nm + '  ' : t('common.custom') + '  ') + String(accentNow).toUpperCase();
  }
  const cu = document.getElementById('accCustom');
  if(cu){
    const isPreset = !!row.querySelector('.acc-sw.on');
    cu.dataset.val = String(accentNow || ACCENT_DEFAULT);
    if(!cu.classList.contains('on')) cu.classList.toggle('on-custom', !isPreset);
  }
}

function initAccent(){
  let saved = null;
  try{ saved = localStorage.getItem(ACCENT_KEY); }catch(e){}
  applyAccent(saved || ACCENT_DEFAULT, false);
  const row = document.getElementById('accRow');
  if(row && !row.dataset.bound){
    row.dataset.bound = '1';
    row.addEventListener('click', (e) => {
      const b = e.target.closest('.acc-sw');
      if(b && b.dataset.acc) applyAccent(b.dataset.acc, true);
    });
    const cu = document.getElementById('accCustom');
    if(cu){
      cu.addEventListener('click', (e) => {
        e.stopPropagation();
        if(window.QCOLOR) QCOLOR.open(cu, accentNow || ACCENT_DEFAULT, (hex) => applyAccent(hex, true));
      });
    }
  }
  syncAccentRow();
}

function clampGlassAlpha(v){
  const n = Number(v);
  if(!Number.isFinite(n)) return GLASS_ALPHA_DEFAULT;
  return Math.max(0, Math.min(100, Math.round(n)));
}
function syncGlassAlphaUI(pct){
  const v = clampGlassAlpha(pct);
  const range = document.getElementById('surfaceAlphaRange');
  const val = document.getElementById('surfaceAlphaVal');
  const rst = document.getElementById('surfaceAlphaReset');
  if(range && Number(range.value) !== v) range.value = String(v);
  if(range && window.QRANGE && typeof window.QRANGE.sync === 'function') window.QRANGE.sync(range);
  if(val) val.textContent = v + '%';
  if(rst) rst.disabled = (v === GLASS_ALPHA_DEFAULT);
}
function applyGlassAlpha(pct, persist){
  const v = clampGlassAlpha(pct);
  document.documentElement.style.setProperty('--glass-t', (v / 100).toFixed(2));
  if(persist){ try{ localStorage.setItem(GLASS_ALPHA_KEY, String(v)); }catch(e){} }
  syncGlassAlphaUI(v);
}
let _surfaceTransTimer = 0;
function _surfaceMotionReduced(){
  if(document.body && document.body.classList.contains('motion-reduced')) return true;
  try{
    if(document.body && (document.body.dataset.motion || 'system') === 'system' &&
       window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches){
      return true;
    }
  }catch(e){}
  return false;
}
function syncSurfaceRow(mode, animate){
  const m = (mode === 'solid') ? 'solid' : 'glass';
  const row = document.getElementById('surfaceRow');
  if(row){
    row.querySelectorAll('.surface-btn').forEach(b => {
      const on = b.dataset.surface === m;
      b.classList.toggle('on', on);
      b.setAttribute('aria-pressed', on ? 'true' : 'false');
    });
    if(typeof syncTabIndicator === 'function'){
      syncTabIndicator(row, { variant: 'seg', activeSel: '.surface-btn.on', keyAttr: 'data-surface', animate: !!animate });
    }
  }
  const preview = document.getElementById('surfacePreviewCard');
  if(preview){
    preview.textContent = (m === 'solid')
      ? t('theme.preview_solid')
      : t('theme.preview_glass');
  }
  const alphaRow = document.getElementById('surfaceAlphaRow');
  if(alphaRow){
    const hide = (m === 'solid');
    alphaRow.classList.toggle('is-hidden', hide);
    alphaRow.setAttribute('aria-hidden', hide ? 'true' : 'false');
    alphaRow.inert = hide;
  }
}
function applySurface(mode, persist, opts){
  const m = (mode === 'solid') ? 'solid' : 'glass';
  const prev = document.body.getAttribute('data-surface') || '';
  const wantAnim = !!(opts && opts.animate) && prev !== '' && prev !== m && !_surfaceMotionReduced();
  if(wantAnim){
    if(_surfaceTransTimer){ clearTimeout(_surfaceTransTimer); _surfaceTransTimer = 0; }
    // 从 solid 切回 glass 时先挂过渡类并强制落帧，使 backdrop-filter 从 blur(0px) 起点平滑插值。
    document.body.classList.add('surface-transitioning');
    if(prev === 'solid'){
      try{ void document.body.offsetWidth; }catch(e){}
    }
    document.body.setAttribute('data-surface', m);
    const dur = document.body.classList.contains('motion-eco') ? 200 : 280;
    _surfaceTransTimer = setTimeout(() => {
      _surfaceTransTimer = 0;
      document.body.classList.remove('surface-transitioning');
    }, dur);
  }else{
    document.body.setAttribute('data-surface', m);
  }
  if(persist){ try{ localStorage.setItem(SURFACE_KEY, m); }catch(e){} }
  syncSurfaceRow(m, wantAnim);
}
function initSurface(){
  let saved = 'glass';
  try{ saved = localStorage.getItem(SURFACE_KEY) || 'glass'; }catch(e){}
  applySurface(saved, false);
  let savedAlpha = GLASS_ALPHA_DEFAULT;
  try{
    const raw = localStorage.getItem(GLASS_ALPHA_KEY);
    if(raw !== null && raw !== '') savedAlpha = clampGlassAlpha(raw);
  }catch(e){}
  applyGlassAlpha(savedAlpha, false);
  const row = document.getElementById('surfaceRow');
  if(row && !row.dataset.bound){
    row.dataset.bound = '1';
    row.addEventListener('click', (e) => {
      const b = e.target.closest('.surface-btn');
      if(b && b.dataset.surface) applySurface(b.dataset.surface, true, { animate: true });
    });
  }
  const range = document.getElementById('surfaceAlphaRange');
  if(range && !range.dataset.bound){
    range.dataset.bound = '1';
    range.addEventListener('input', () => applyGlassAlpha(range.value, false));
    range.addEventListener('change', () => applyGlassAlpha(range.value, true));
  }
  const rst = document.getElementById('surfaceAlphaReset');
  if(rst && !rst.dataset.bound){
    rst.dataset.bound = '1';
    rst.addEventListener('click', () => applyGlassAlpha(GLASS_ALPHA_DEFAULT, true));
  }
}

function applyTheme(mode, persist){
  if(mode !== 'dark' && mode !== 'light' && mode !== 'system') mode = 'dark';
  applyThemeEffective(resolveTheme(mode), mode, persist);
}

function watchSystemTheme(){
  if(window.__qingSysThemeWatched) return;
  window.__qingSysThemeWatched = true;
  try{
    if(!_sysThemeMQ) _sysThemeMQ = window.matchMedia('(prefers-color-scheme: light)');
    const handler = () => {
      if(themeMode !== 'system' || _themeWritePending > 0) return;
      const mySeq = themeSeq;
      try{
        fetch(CORE + '/api/theme', {
          method:'POST', headers:{'Content-Type':'application/json'},
          body: JSON.stringify({ mode: 'system' })
        }).then(r => r.ok ? r.json() : null).then(j => {
          if(!j || mySeq !== themeSeq || themeMode !== 'system' || _themeWritePending > 0) return;
          applyThemeKernel(j);
        }).catch(()=>{});
      }catch(e){}
    };
    if(_sysThemeMQ.addEventListener) _sysThemeMQ.addEventListener('change', handler);
    else if(_sysThemeMQ.addListener) _sysThemeMQ.addListener(handler);
  }catch(e){}
}

function bindTheme(){
  watchSystemTheme();
}

// ---------- 跨窗口「添加规则」待消费意图监听（网关 / 断点子窗共用）----------
function bindPendingNewIntents(){
  if(window.__pendingNewBound) return;
  window.__pendingNewBound = true;
  const isGw = document.body.classList.contains('gatewaywin');
  const isBp = document.body.classList.contains('bpwin');
  if(!isGw && !isBp) return;
  window.addEventListener('storage', (e)=>{
    try{
      if(isGw && e.key === 'qing.gw.new'){
        if(typeof gwTakePendingNew === 'function' && gwTakePendingNew()){
          if(typeof gwHandlePendingNew === 'function') gwHandlePendingNew();
          else if(typeof gwDlgOpen === 'function') gwDlgOpen('');
        } else {
          try{ localStorage.removeItem('qing.gw.new'); }catch(err){}
        }
      }
      if(isBp && e.key === 'qing.bp.new'){
        let v = '';
        try{ v = localStorage.getItem('qing.bp.new') || ''; }catch(err){}
        try{ localStorage.removeItem('qing.bp.new'); }catch(err){}
        if(v && Date.now() - Number(v) < 5000 && typeof openBreakpointEditor === 'function'){
          openBreakpointEditor('');
        }
      }
    }catch(err){}
  });
}

// ---------- 历史 / 收藏 / 会话来源公共桥（/detail 与 /settings 等子窗共用）----------
const HIST_PANE_KEY = 'qing.sidepane';       // 左侧当前打开的面板（重启恢复真源，收起时为空串）
const HIST_RETAIN_KEY = 'qing.histretain';   // 历史批次保留时长（天），0=永远
const FAV_TAB_ID = 'fav';
function isFavTabId(id){ return id === FAV_TAB_ID || String(id || '').indexOf('fav:') === 0; }
function currentBatchId(){ const t = String(state.listTab || ''); return t.indexOf('batch:') === 0 ? t.slice(6) : ''; }
const _flowSources = new WeakMap();
function rememberFlowSource(f, bid){ if(f && typeof f === 'object' && (bid != null || !_flowSources.has(f))) _flowSources.set(f, bid == null ? currentBatchId() : bid); return f; }
function flowSource(f){ return f && _flowSources.has(f) ? _flowSources.get(f) : currentBatchId(); }
function flowRefKey(id, source){ return JSON.stringify([source == null ? currentBatchId() : source, String(id || '')]); }
function flowApiBase(id, source){
  const bid = source == null ? currentBatchId() : source;
  if(bid && typeof isFileTabId === 'function' && isFileTabId(bid)) return CORE + '/api/import/tab/' + encodeURIComponent(bid) + '/flow/' + encodeURIComponent(id);
  if(bid && !isFavTabId(bid)) return CORE + '/api/history/batch/' + encodeURIComponent(bid) + '/flow/' + encodeURIComponent(id);
  return CORE + '/api/flow/' + encodeURIComponent(id);
}
