/* 隐式滚动条（需求：所有滚动条不滚动时不可见、停止滚动后透明）
   触发：用户主动滚动(wheel/触摸/键盘/拖动滚动条) 或 鼠标悬停滚动条窄区(纵向右侧/横向底部约10px)
   隐去：停止后 600ms 开始 320ms 渐变透明（显示 180ms 淡入；Chromium 不支持滚动条伪元素自身过渡，改走注册颜色属性）
   程序化滚动(AI 流式自动跟随/虚拟列表校正)不触发显示（Q12 定案）
   颜色：基线 thumb 用 var(--sb-thumb)(恒未设置⇒恒透明)；.sb-fade 元素由注册属性 --sb-fade 控制，.sb-shown 时淡入到 var(--hb)，移出后淡出到 transparent */
(function(){
  if(window.__qingImplicitSB) return; window.__qingImplicitSB = true;
  var HIDE_MS = 600, INTENT_MS = 1000, OV_TTL_MS = 1200;
  var hideTimers = new WeakMap(), intentUntil = new WeakMap(), intentAxis = new WeakMap(), hoverEl = null, hoverAxis = null;
  var ovCache = new WeakMap();
  // 纯行内/单元格/图形叶节点不会拥有独立滚动条，直接跳过避免每次鼠标移动触发 getComputedStyle。
  var SKIP_TAGS = { SPAN:1, TD:1, TR:1, TH:1, SVG:1, PATH:1, USE:1, IMG:1, BR:1, HR:1, B:1, I:1, STRONG:1, EM:1, CODE:1, OPTION:1, LABEL:1, BUTTON:1, INPUT:1 };
  function overflowFlags(node){
    if(!node || node.nodeType !== 1) return null;
    if(SKIP_TAGS[node.tagName]) return null;
    var now = performance.now();
    var c = ovCache.get(node);
    if(c && (now - c.at) < OV_TTL_MS) return c;
    var cs = getComputedStyle(node), oy = cs.overflowY, ox = cs.overflowX;
    c = {
      my: (oy === 'auto' || oy === 'scroll' || oy === 'overlay'),
      mx: (ox === 'auto' || ox === 'scroll' || ox === 'overlay'),
      at: now
    };
    ovCache.set(node, c);
    return c;
  }
  function isScrollable(node, axis){
    var fl = overflowFlags(node);
    if(!fl || (!fl.my && !fl.mx)) return false;
    if(axis==='y') return fl.my && node.scrollHeight > node.clientHeight + 1;
    if(axis==='x') return fl.mx && node.scrollWidth  > node.clientWidth  + 1;
    return (fl.my && node.scrollHeight > node.clientHeight + 1) || (fl.mx && node.scrollWidth > node.clientWidth + 1);
  }
  function nearestScroller(node, axis){
    while(node && node.nodeType === 1){ if(isScrollable(node, axis || 'any')) return node; node = node.parentElement; }
    return null;
  }
  function stripAxis(node, e){
    var fl = overflowFlags(node);
    if(!fl || (!fl.my && !fl.mx)) return null;
    var canY = fl.my && node.scrollHeight > node.clientHeight + 1;
    var canX = fl.mx && node.scrollWidth  > node.clientWidth  + 1;
    if(!canY && !canX) return null;
    var r = node.getBoundingClientRect(), x = e.clientX - r.left, y = e.clientY - r.top;
    if(canY && (r.width  - node.clientWidth ) > 0 && x > node.clientWidth ) return 'y';
    if(canX && (r.height - node.clientHeight) > 0 && y > node.clientHeight) return 'x';
    return null;
  }
  function stripOwner(target, e){
    var node = target;
    while(node && node.nodeType === 1){ var a = stripAxis(node, e); if(a) return {el:node, axis:a}; node = node.parentElement; }
    return null;
  }
  function bump(el, axis){
    if(!el || el.nodeType !== 1) return;
    if(!el.classList.contains('sb-fade')) el.classList.add('sb-fade');
    var axes = axis ? [axis] : ['y','x'];
    var timers = hideTimers.get(el) || {};
    axes.forEach(function(a){
      el.classList.add(a==='y' ? 'sb-shown-y' : 'sb-shown-x');
      if(timers[a]) clearTimeout(timers[a]);
      timers[a] = setTimeout(function(){
        timers[a] = null;
        if(!(hoverEl === el && hoverAxis === a)) el.classList.remove(a==='y' ? 'sb-shown-y' : 'sb-shown-x');
      }, HIDE_MS);
    });
    hideTimers.set(el, timers);
  }
  function scheduleHide(el, a){
    var timers = hideTimers.get(el) || {};
    var cls = a==='y' ? 'sb-shown-y' : 'sb-shown-x';
    if(!el.classList.contains(cls)) return;
    if(timers[a]) clearTimeout(timers[a]);
    timers[a] = setTimeout(function(){ timers[a]=null; if(!(hoverEl===el && hoverAxis===a)) el.classList.remove(cls); }, HIDE_MS);
    hideTimers.set(el, timers);
  }
  function markIntent(el, axis){ if(el){ intentUntil.set(el, Date.now() + INTENT_MS); if(axis) intentAxis.set(el, axis); } }
  function evTargetEl(t){ if(!t) return null; if(t.nodeType === 1) return t; if(t.nodeType === 9) return t.documentElement; return t.parentElement || null; }
  document.addEventListener('wheel', function(e){
    var t = evTargetEl(e.target); if(!t) return;
    var axis = Math.abs(e.deltaY) >= Math.abs(e.deltaX) ? 'y' : 'x';
    var sc = nearestScroller(t, axis) || nearestScroller(t, 'any');
    markIntent(sc, (sc && isScrollable(sc, axis)) ? axis : null);
  }, { capture: true, passive: true });
  document.addEventListener('touchmove', function(e){
    var t = evTargetEl(e.target); if(!t) return;
    markIntent(nearestScroller(t, 'any'), null);
  }, { capture: true, passive: true });
  var SCROLL_KEYS = { ArrowUp:1, ArrowDown:1, ArrowLeft:1, ArrowRight:1, PageUp:1, PageDown:1, Home:1, End:1, ' ':1, Spacebar:1 };
  document.addEventListener('keydown', function(e){
    if(!SCROLL_KEYS[e.key]) return;
    var src = document.activeElement || evTargetEl(e.target);
    var axis = (e.key==='ArrowLeft'||e.key==='ArrowRight') ? 'x' : 'y';
    var sc = nearestScroller(src, axis) || nearestScroller(src, 'any');
    markIntent(sc, (sc && isScrollable(sc, axis)) ? axis : null);
  }, true);
  function leaveHover(){
    if(!hoverEl) return;
    var el = hoverEl; hoverEl = null; hoverAxis = null;
    scheduleHide(el,'y'); scheduleHide(el,'x');
  }
  var _lastMove = 0, _moveRaf = 0, _pendingMove = null;
  function flushMove(){
    _moveRaf = 0;
    var m = _pendingMove;
    _pendingMove = null;
    if(!m) return;
    if(hoverEl){
      if(!hoverEl.isConnected){ leaveHover(); }
      else {
        var a = stripAxis(hoverEl, m);
        if(a){ hoverAxis = a; markIntent(hoverEl, a); bump(hoverEl, a); return; }
        leaveHover();
      }
    }
    var now = performance.now();
    if(now - _lastMove < 60) return;
    _lastMove = now;
    if(!m.target || !m.target.isConnected) return;
    var owner = stripOwner(m.target, m);
    if(owner){ hoverEl = owner.el; hoverAxis = owner.axis; markIntent(owner.el, owner.axis); bump(owner.el, owner.axis); }
  }
  document.addEventListener('mousemove', function(e){
    // 合并高频 mousemove 到 rAF 中读取布局，避免同步阻塞指针与点击事件。
    _pendingMove = { target: evTargetEl(e.target), clientX: e.clientX, clientY: e.clientY };
    if(!_moveRaf) _moveRaf = requestAnimationFrame(flushMove);
  }, { capture: true, passive: true });
  document.addEventListener('mouseleave', function(e){ if(hoverEl && !stripAxis(hoverEl, e)) leaveHover(); }, true);
  document.addEventListener('pointercancel', leaveHover, true);
  document.addEventListener('mouseout', function(e){ if(!e.relatedTarget && hoverEl && !stripAxis(hoverEl, e)) leaveHover(); }, true);
  document.addEventListener('pointerdown', function(e){
    // 拖拽原生滚动条时事件目标必为滚动容器自身；仅检查目标本身，避免每次点击列表行或按钮遍历祖先强制布局。
    var t = evTargetEl(e.target);
    if(!t) return;
    var a = stripAxis(t, e);
    if(a){ hoverEl = t; hoverAxis = a; markIntent(t, a); bump(t, a); }
  }, { capture: true, passive: true });
  document.addEventListener('pointerup', function(e){
    if(!hoverEl) return;
    var at = document.elementFromPoint ? document.elementFromPoint(e.clientX, e.clientY) : null;
    if(!stripOwner(at, e)) leaveHover();
  }, true);
  window.addEventListener('blur', leaveHover);
  window.addEventListener('visibilitychange', function(){ if(document.hidden) leaveHover(); });
  window.addEventListener('scroll', function(e){
    var el = evTargetEl(e.target); if(!el) return;
    if(el === document.documentElement) el = document.scrollingElement || el;
    var au = intentUntil.get(el) || 0;
    if(Date.now() <= au){ var ax = intentAxis.get(el); bump(el, ax); intentUntil.delete(el); intentAxis.delete(el); }
  }, true);
})();
