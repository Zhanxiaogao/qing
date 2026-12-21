var LAYER = (function(){
  var L = [];         // { id, els:[fn], anchors:[fn], close }
  var stack = [];     // 打开顺序（栈顶 = 最后打开）
  var lockSaved = null;        // 模态锁定：[[el, 原 inline pointer-events], …]
  var swallowCtxUntil = 0;     // 关闭后 700ms 内不再让右键开新菜单（第二次右键 = 只关）
  var swallowClickOnce = false;
  var swallowT = 0;
  var closeHooks = [];
  var hadOpen = false;
  var escList = [];
  var escSeq = 0;
  var wheelInMenuUntil = 0;
  var USER_SCROLL_WINDOW_MS = 160;
  var BLUR_DEBOUNCE_MS = 80;
  var CLOSE_LOG_MAX = 20;
  var userScrollUntil = 0;
  var blurT = 0;
  var closeLog = [];

  function descTarget(t){
    if(!t) return '';
    if(t === window) return 'window';
    if(t === document) return 'document';
    if(t.nodeType === 1){
      var tag = String(t.tagName || '').toLowerCase();
      var id = t.id ? ('#' + t.id) : '';
      var cls = (typeof t.className === 'string' && t.className.trim())
        ? ('.' + t.className.trim().split(/\s+/).slice(0, 2).join('.'))
        : '';
      return tag + id + cls;
    }
    return '';
  }
  function recordClose(reason, ids, target){
    if(!ids || !ids.length) return;
    closeLog.push({
      at: Date.now(),
      reason: reason || 'api',
      ids: ids.slice(),
      target: descTarget(target)
    });
    if(closeLog.length > CLOSE_LOG_MAX) closeLog.splice(0, closeLog.length - CLOSE_LOG_MAX);
  }
  function clearBlurTimer(){
    if(blurT){ clearTimeout(blurT); blurT = 0; }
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

  function elOf(f){ try{ return f ? f() : null; }catch(e){ return null; } }
  // 「算不算开着」= 不是脚本正在收起的（.qm-leaving）+ 业务态没关 + 有布局盒。
  // 业务态要先于布局盒判断（2026-12-05 第二批）：菜单 / 下拉 / 弹窗的关闭改成了 CSS 过渡，
  // 淡出期间（≤ 0.17 s）元素还有布局盒，但业务上已经关了 —— 不先判的话它会继续留在浮层栈里，
  // 内容一直被锁、用户的下一次点击还会被当成「点外面关菜单」吞掉。
  function shown(f){
    var el = elOf(f);
    if(!el || (el.classList && el.classList.contains('qm-leaving'))) return false;
    if(window.QMOTION && QMOTION.closedByState(el)) return false;
    return !!(el.getClientRects && el.getClientRects().length);
  }
  function byId(id){ for(var i = 0; i < L.length; i++) if(L[i].id === id) return L[i]; return null; }
  function isOpen(o){
    if(!o) return false;
    for(var i = 0; i < o.els.length; i++) if(shown(o.els[i])) return true;
    return false;
  }
  function reg(o){ L.push(o); return o; }
  function regEsc(o){
    if(!o || !o.id) return function(){};
    var entry = {
      id: String(o.id),
      priority: typeof o.priority === 'number' ? o.priority : 50,
      isOpen: o.isOpen,
      onEscape: o.onEscape,
      seq: ++escSeq
    };
    escList = escList.filter(function(x){ return x.id !== entry.id; });
    escList.push(entry);
    return function(){
      escList = escList.filter(function(x){ return x.id !== entry.id || x.seq !== entry.seq; });
    };
  }
  function dispatchEsc(e, capturePhase){
    if(!e || e.key !== 'Escape' || e.isComposing || e.keyCode === 229) return false;
    if(e.defaultPrevented) return false;
    if(capturePhase){
      try{ sync(); }catch(_){}
      if(hasOpen()) return false;
    }
    var cands = escList.filter(function(x){
      return capturePhase ? (x.priority >= 90) : (x.priority < 90);
    });
    if(!cands.length) return false;
    cands.sort(function(a, b){ return (b.priority - a.priority) || (b.seq - a.seq); });
    for(var i = 0; i < cands.length; i++){
      var c = cands[i];
      var open = false;
      try{ open = !!(c.isOpen ? c.isOpen() : true); }catch(_){ open = false; }
      if(!open) continue;
      var res;
      try{ res = c.onEscape && c.onEscape(e); }catch(_){ res = undefined; }
      if(res === false) continue;
      e.preventDefault();
      if(e.stopImmediatePropagation) e.stopImmediatePropagation();
      return true;
    }
    return false;
  }
  function closeByIdInternal(id, reason, target, record){
    if(stack.indexOf(id) < 0) return false;
    var closed = [];
    if(id === 'aiModelPop' && stack.indexOf('qselPop') >= 0){
      if(closeByIdInternal('qselPop', reason, target, false)) closed.push('qselPop');
    }
    var o = byId(id);
    stack = stack.filter(function(x){ return x !== id; });
    closed.push(id);
    if(!stack.length) clearBlurTimer();
    try{ if(window.SUBHOVER && SUBHOVER.isOpen && SUBHOVER.isOpen()) SUBHOVER.close(); }catch(e){}
    if(o){ try{ o.close(); }catch(e){} }
    if(record) recordClose(reason || 'api', closed, target);
    afterState();
    return true;
  }
  function closeById(id){
    return closeByIdInternal(id, 'api', null, true);
  }
  function closeAllInternal(reason, target){
    clearBlurTimer();
    if(!stack.length) return false;
    var ids = stack.slice().reverse();
    stack = [];
    try{ if(window.SUBHOVER && SUBHOVER.isOpen && SUBHOVER.isOpen()) SUBHOVER.close(); }catch(e){}
    ids.forEach(function(id){ var o = byId(id); if(o){ try{ o.close(); }catch(e){} } });
    recordClose(reason || 'api', ids, target);
    afterState();
    return true;
  }
  function closeAll(){
    return closeAllInternal('api', null);
  }
  function closeAboveInternal(i, reason, target){
    if(i >= stack.length - 1) return false;
    var ids = stack.slice(i + 1).reverse();
    var closed = [];
    ids.forEach(function(id){
      if(closeByIdInternal(id, reason, target, false)) closed.push(id);
    });
    recordClose(reason || 'api', closed, target);
    return closed.length > 0;
  }
  function closeAbove(i){
    return closeAboveInternal(i, 'api', null);
  }
  function closeTopInternal(reason, target){
    if(!stack.length) return false;
    return closeByIdInternal(stack[stack.length - 1], reason || 'api', target, true);
  }
  function closeTop(){
    return closeTopInternal('api', null);
  }
  function hasOpen(){
    if(stack.length) return true;
    try{ return !!(window.SUBHOVER && SUBHOVER.isOpen && SUBHOVER.isOpen()); }catch(e){ return false; }
  }
  // Esc 的层序：最内层优先（先二级菜单、再菜单本身）——原来是按 DOM 顺序取"最后一个可见菜单"，
  // 两张菜单同屏时会关错对象。
  function escape(){
    var had = false;
    try{ had = !!(window.SUBHOVER && SUBHOVER.isOpen && SUBHOVER.isOpen()); }catch(e){ had = false; }
    if(had){
      // 先记下“刚收起的是哪个父项”（指针还停在它上面时不重开），再收二级菜单
      try{ if(SUBHOVER.lock) SUBHOVER.lock(); }catch(e){}
      try{ SUBHOVER.close(); }catch(e){}
      recordClose('escape', ['subhover'], null);
      return true;
    }
    return closeTopInternal('escape', null);
  }
  // —— 模态锁定——
  // 用 pointer-events 而不是蒙版：底层既收不到点击，也不会亮 hover / 按下态；
  // 菜单自身与触发按钮再单独设回 auto —— pointer-events 允许后代覆盖祖先的 none，
  // 所以不必维护「哪些容器要放行」的白名单（QSEL 弹层挂在正文容器里也能点）。
  function unlockContent(){
    if(!lockSaved) return;
    for(var i = lockSaved.length - 1; i >= 0; i--){
      try{ lockSaved[i][0].style.pointerEvents = lockSaved[i][1]; }catch(e){}
    }
    lockSaved = null;
  }
  // 触发按钮「还算不算浮层内」：默认算（左键打开的下拉 / 菜单栏 / 拾取单元格，按下时不该误关，
  // 否则会出现「按下就关、看着像没反应」）。右键打开的菜单登记 `triggerCloses:true` ⇒ 触发按钮
  // 按「点外面」处理：点它只关菜单，这一次点击被吞掉、不落到功能上（用户 定板
  // 「右键后当前功能仍可点，一视同仁都不可点」）。顺带，它也不再被锁内容放行，连按下态都不会亮。
  function anchorsOf(o){ return (o && o.triggerCloses) ? [] : ((o && o.anchors) || []); }
  function lockContent(){
    unlockContent();
    var els = [], saved = [];
    stack.forEach(function(id){
      var o = byId(id); if(!o) return;
      (o.els || []).forEach(function(f){ var el = elOf(f); if(el) els.push(el); });
      anchorsOf(o).forEach(function(f){
        var el = elOf(f);
        var arr = (el && el.nodeType === 1) ? [el] : Array.prototype.slice.call(el || []);
        arr.forEach(function(a){ if(a && a.nodeType === 1) els.push(a); });
      });
    });
    Array.prototype.forEach.call(document.body.children, function(ch){
      if(!ch || ch.nodeType !== 1) return;
      saved.push([ch, ch.style.pointerEvents]);
      ch.style.pointerEvents = 'none';
    });
    els.forEach(function(el){ saved.push([el, el.style.pointerEvents]); el.style.pointerEvents = 'auto'; });
    lockSaved = saved;
  }
  // 每次层状态变化后统一收口：有菜单 ⇒ 锁内容；全关 ⇒ 解锁 + 通知（键盘焦点归位）
  function afterState(){
    if(stack.length){ lockContent(); hadOpen = true; return; }
    unlockContent();
    if(hadOpen){
      hadOpen = false;
      closeHooks.forEach(function(f){ try{ f(); }catch(e){} });
    }
  }
  // btn = 触发关闭的那次按下的 buttons：只有**右键**才需要压住「同一手的 contextmenu」，
  // 左键/中键点掉菜单后不可能再跟出同一个手势的右键菜单（压着会误吞下一次真右键）。
  function armSwallow(btn){
    swallowClickOnce = true;
    swallowCtxUntil = (btn === 2) ? (Date.now() + 700) : 0;
    if(swallowT) clearTimeout(swallowT);
    swallowT = setTimeout(function(){ swallowT = 0; swallowClickOnce = false; }, 700);
  }
  // 关闭菜单的那一次按下/右键只用于「关」，不许穿透到下面的控件
  function onSwallow(e){
    var now = Date.now();
    if(e.type === 'contextmenu'){
      if(now > swallowCtxUntil) return;
      swallowClickOnce = false;
    } else if(swallowClickOnce){
      swallowClickOnce = false;
    } else return;
    e.preventDefault();
    e.stopPropagation();
    if(e.stopImmediatePropagation) e.stopImmediatePropagation();
  }
  function sync(){
    var now = [], added = [], i;
    for(i = 0; i < L.length; i++) if(isOpen(L[i])) now.push(L[i].id);
    for(i = 0; i < now.length; i++) if(stack.indexOf(now[i]) < 0) added.push(now[i]);
    stack = stack.filter(function(id){ return now.indexOf(id) >= 0; });
    for(i = 0; i < added.length; i++) stack.push(added[i]);
    // 全局互斥：只留最后打开的那一个
    if(stack.length > 1){
      var keep = stack[stack.length - 1];
      var nestedAI = keep === 'qselPop' && _qsOpenSt && _qsOpenSt.btn.closest('#aiModelPop');
      stack.slice(0, -1).forEach(function(id){ if(!(nestedAI && id === 'aiModelPop')) closeByIdInternal(id, 'mutex', null, true); });
      if(stack.indexOf(keep) < 0) stack.push(keep);
    }
    afterState();
  }
  // 判定「这次按下是否落在这个浮层（含它的触发按钮 / 子菜单）里」
  function hit(list, target, path){
    for(var i = 0; i < list.length; i++){
      var el = elOf(list[i]);
      if(!el) continue;
      var arr = (el.nodeType === 1) ? [el] : Array.prototype.slice.call(el);
      for(var k = 0; k < arr.length; k++){
        var one = arr[k];
        if(!one) continue;
        if(path && path.indexOf(one) >= 0) return true;
        if(one === target || (one.contains && one.contains(target))) return true;
      }
    }
    return false;
  }
  function inAnyLayer(target, path){
    for(var i = 0; i < stack.length; i++){
      var o = byId(stack[i]);
      if(o && hit(o.els, target, path)) return true;
    }
    return false;
  }
  function onDown(e){
    if(!stack.length) return;
    var path = [];
    try{ path = e.composedPath ? e.composedPath() : []; }catch(err){ path = []; }
    // 从栈顶往下找第一个「包含这次点击」的层：点它上面的层就关掉上面的，保留它
    for(var i = stack.length - 1; i >= 0; i--){
      var o = byId(stack[i]); if(!o) continue;
      if(hit(o.els, e.target, path) || hit(anchorsOf(o), e.target, path)){
        if(i < stack.length - 1) closeAboveInternal(i, 'above', e.target);
        return;
      }
    }
    closeAllInternal('outside', e.target);
    armSwallow(e.button);
  }
  function onWheel(e){
    if(!stack.length) return;
    var path = [];
    try{ path = e.composedPath ? e.composedPath() : []; }catch(err){ path = []; }
    if(inAnyLayer(e.target, path)){
      wheelInMenuUntil = Date.now() + 200;
      return;
    }
    userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
  }
  function onTouchMove(e){
    if(!stack.length) return;
    var path = [];
    try{ path = e.composedPath ? e.composedPath() : []; }catch(err){ path = []; }
    if(inAnyLayer(e.target, path)) return;
    userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
  }
  function onScrollKey(e){
    if(!stack.length || !e || e.defaultPrevented || e.isComposing || e.keyCode === 229) return;
    if(!isScrollKey(e.key) || isTypingTarget(e.target)) return;
    var path = [];
    try{ path = e.composedPath ? e.composedPath() : []; }catch(err){ path = []; }
    if(inAnyLayer(e.target, path)) return;
    userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
  }
  function onScroll(e){
    if(!stack.length) return;
    var path = [];
    try{ path = e.composedPath ? e.composedPath() : []; }catch(err){ path = []; }
    if(inAnyLayer(e.target, path)) return;   // 菜单自己内部滚动不算"滚动页面"
    var now = Date.now();
    // 刚在菜单内部滚动滚轮时，忽略可能伴随的底层滚轮穿透事件，避免长菜单滚到顶/底意外关闭
    if(now < wheelInMenuUntil) return;
    // 非用户手势引发的程序化滚动（如实时列表视口补偿、统计面板重建 DOM）一律放行
    if(now > userScrollUntil) return;
    closeAllInternal('scroll', e.target);
  }
  function onBlur(){
    clearBlurTimer();
    if(!stack.length) return;
    blurT = setTimeout(function(){
      blurT = 0;
      if(!stack.length) return;
      try{ if(document.hasFocus && document.hasFocus()) return; }catch(e){}
      closeAllInternal('blur', window);
    }, BLUR_DEBOUNCE_MS);
  }
  function onFocus(){
    clearBlurTimer();
  }
  function isUserScrollActive(){
    return Date.now() <= userScrollUntil;
  }
  // 供非模态轻浮窗复用与 LAYER 一致的真实滚动手势窗、浮层内滚轮防穿透与失焦防抖，
  // 屏蔽实时列表视口补偿、面板重绘等程序化滚动及瞬间失焦抖动引发的误收起。
  function bindTransientGuard(opts){
    if(!opts || typeof opts.isOpen !== 'function' || typeof opts.onDismiss !== 'function'){
      return function(){};
    }
    var closeOnScroll = opts.closeOnScroll !== false;
    var closeOnBlur = opts.closeOnBlur !== false;
    var closeOnResize = opts.closeOnResize !== false;
    var localUserScrollUntil = 0;
    var localWheelInUntil = 0;
    var localBlurT = 0;
    var inTarget = function(target, path){
      try{ return !!(opts.contains && opts.contains(target, path)); }catch(e){ return false; }
    };
    var clearLocalBlur = function(){
      if(localBlurT){ clearTimeout(localBlurT); localBlurT = 0; }
    };
    var onLocalWheel = function(e){
      if(!opts.isOpen()) return;
      var path = [];
      try{ path = e.composedPath ? e.composedPath() : []; }catch(err){ path = []; }
      if(inTarget(e.target, path)){
        localWheelInUntil = Date.now() + 200;
        return;
      }
      localUserScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    };
    var onLocalTouchMove = function(e){
      if(!opts.isOpen()) return;
      var path = [];
      try{ path = e.composedPath ? e.composedPath() : []; }catch(err){ path = []; }
      if(inTarget(e.target, path)) return;
      localUserScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    };
    var onLocalScrollKey = function(e){
      if(!opts.isOpen() || !e || e.defaultPrevented || e.isComposing || e.keyCode === 229) return;
      if(!isScrollKey(e.key) || isTypingTarget(e.target)) return;
      var path = [];
      try{ path = e.composedPath ? e.composedPath() : []; }catch(err){ path = []; }
      if(inTarget(e.target, path)) return;
      localUserScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    };
    var onLocalScroll = function(e){
      if(!opts.isOpen()) return;
      var path = [];
      try{ path = e.composedPath ? e.composedPath() : []; }catch(err){ path = []; }
      if(inTarget(e.target, path)) return;
      var now = Date.now();
      if(now < localWheelInUntil) return;
      if(now > localUserScrollUntil) return;
      opts.onDismiss('scroll', e.target);
    };
    var onLocalResize = function(){
      if(!opts.isOpen()) return;
      clearLocalBlur();
      opts.onDismiss('resize', window);
    };
    var onLocalBlur = function(){
      clearLocalBlur();
      if(!opts.isOpen()) return;
      localBlurT = setTimeout(function(){
        localBlurT = 0;
        if(!opts.isOpen()) return;
        try{ if(document.hasFocus && document.hasFocus()) return; }catch(e){}
        opts.onDismiss('blur', window);
      }, BLUR_DEBOUNCE_MS);
    };
    if(closeOnScroll){
      window.addEventListener('wheel', onLocalWheel, { capture: true, passive: true });
      window.addEventListener('touchmove', onLocalTouchMove, { capture: true, passive: true });
      document.addEventListener('keydown', onLocalScrollKey, false);
      window.addEventListener('scroll', onLocalScroll, true);
    }
    if(closeOnResize) window.addEventListener('resize', onLocalResize);
    if(closeOnBlur){
      window.addEventListener('blur', onLocalBlur);
      window.addEventListener('focus', clearLocalBlur);
    }
    return function(){
      clearLocalBlur();
      if(closeOnScroll){
        window.removeEventListener('wheel', onLocalWheel, true);
        window.removeEventListener('touchmove', onLocalTouchMove, true);
        document.removeEventListener('keydown', onLocalScrollKey, false);
        window.removeEventListener('scroll', onLocalScroll, true);
      }
      if(closeOnResize) window.removeEventListener('resize', onLocalResize);
      if(closeOnBlur){
        window.removeEventListener('blur', onLocalBlur);
        window.removeEventListener('focus', clearLocalBlur);
      }
    };
  }
  function boot(){
    if(window._layerBooted) return;
    window._layerBooted = true;
    // 先清掉上一手留下的「关闭后吞事件」状态：新手势一律从干净状态开始（否则点掉菜单后
    // 700ms 内的下一次右键会被误吞）。必须是独立监听且注册在 onDown 之前。
    document.addEventListener('pointerdown', function(){ swallowCtxUntil = 0; swallowClickOnce = false; }, true);
    document.addEventListener('pointerdown', onDown, true);
    // 关闭后吞掉「同一手」的 click / 右键 / 双击，避免穿透触发底层控件或再开一张菜单
    document.addEventListener('click', onSwallow, true);
    document.addEventListener('auxclick', onSwallow, true);
    document.addEventListener('contextmenu', onSwallow, true);
    document.addEventListener('dblclick', onSwallow, true);
    // 打开动作常常 stopPropagation（#qsel-btn、菜单项、SUBHOVER 的"转正"）⇒ 只能在捕获阶段
    // 记一笔、等这一手落地后再同步（否则拿不到"新菜单已经出现在 DOM 里"的状态）。
var syncT = 0;
    function schedSync(){
      if(syncT) return;
      syncT = setTimeout(function(){ syncT = 0; sync(); }, 0);
    }
    document.addEventListener('pointerdown', schedSync, true);
    document.addEventListener('contextmenu', schedSync, true);
    document.addEventListener('click', schedSync, true);
    // 键盘只在“可能开/关菜单”的键上同步（否则编辑器里每敲一个字都要量 26 个元素）
    document.addEventListener('keydown', function(e){
      if(e.key === 'Escape' || e.key === 'ContextMenu' || e.key === 'F10' ||
         e.key === 'Enter' || e.key === ' ') schedSync();
    }, true);
    window.addEventListener('wheel', onWheel, { capture: true, passive: true });
    window.addEventListener('touchmove', onTouchMove, { capture: true, passive: true });
    document.addEventListener('keydown', onScrollKey, false);
    window.addEventListener('scroll', onScroll, true);
    window.addEventListener('resize', function(){ closeAllInternal('resize', window); });
    document.addEventListener('keydown', function(e){ dispatchEsc(e, true); }, true);
    document.addEventListener('keydown', function(e){ dispatchEsc(e, false); }, false);
    window.addEventListener('blur', onBlur);
    window.addEventListener('focus', onFocus);
  }
  return { reg: reg, regEsc: regEsc, boot: boot, sync: sync, closeById: closeById, closeAll: closeAll,
           closeAbove: closeAbove, closeTop: closeTop, escape: escape, hasOpen: hasOpen,
           bindTransientGuard: bindTransientGuard, isUserScrollActive: isUserScrollActive,
           onClose: function(fn){ if(typeof fn === 'function') closeHooks.push(fn); },
           locked: function(){ return !!lockSaved; },
           ids: function(){ return stack.slice(); },
           lastClose: function(){
             return closeLog.map(function(x){
               return { at: x.at, reason: x.reason, ids: x.ids.slice(), target: x.target };
             });
           } };
})();

// —— 登记表：只收「点外面就该关」的弹出式菜单 / 下拉 ——
// 子菜单元素一并写进 els，这样「点子菜单里的项」不会被当成点外面（父菜单保持打开）；
// anchors = 触发按钮，点它时不算点外面（否则会先关后开、看着像没反应）。
(function(){
  var g = function(id){ return function(){ return document.getElementById(id); }; };
  var q1 = function(sel){ return function(){ return document.querySelector(sel); }; };
  var qa = function(sel){ return function(){ return document.querySelectorAll(sel); }; };
  var offShow = function(id){ return function(){ var m = document.getElementById(id); if(m) m.classList.remove('show'); }; };
  var offOn = function(id){ return function(){ var m = document.getElementById(id); if(m) m.classList.remove('on'); }; };
  var R = LAYER.reg;

  R({ id:'flowMenu',      els:[g('flowMenu'), g('flowSub')],           close:function(){ hideFlowMenu(); } });
  R({ id:'colMenu',       els:[g('colMenu'), g('colSub')],             close:function(){ closeColMenu(); } });
  R({ id:'detMenu',       els:[g('detMenu'), g('detMenuSub')],         close:function(){ closeDetMenu(); } });
  R({ id:'tabMenu',       els:[g('tabMenu')],                          close:function(){ hideTabMenu(); } });
  R({ id:'quickBarMenu',  els:[g('quickBarMenu')],                     close:function(){ if(typeof qbCloseMenu === 'function') qbCloseMenu(); } });
  R({ id:'pickMenu',      els:[g('pickMenu')], anchors:[qa('[data-pick]')], close:function(){ pickClosed(); } });
  R({ id:'histMenu',      els:[g('histMenu')],                         close:function(){ hideHistMenu(); } });
  R({ id:'histRetMenu',   els:[g('histRetMenu')], anchors:[g('btnHistRet')], close:function(){ hideHistRetMenu(); } });
  R({ id:'ipMenu',        els:[g('ipMenu')], anchors:[g('btnRefreshAddr')], close:function(){ ipMenuClose(); } });
  R({ id:'workMenu',      els:[g('workMenu')],                         close:function(){ hideWorkMenu(); } });
  R({ id:'sysProxyMenu',  els:[g('sysProxyMenu'), g('sysProxySub')], anchors:[g('tbSysproxy')], triggerCloses:true,
        close:function(){ spmClose(); } });
  R({ id:'mcpIconMenu',   els:[g('mcpIconMenu')],                      close:function(){ mcpIconMenuClose(); } });
  R({ id:'gwMenu',        els:[g('gwMenu'), g('gwMenuSub')],           close:function(){ gwRowMenuClose(); } });
  R({ id:'gwQMenu',       els:[g('gwQMenu')], anchors:[g('tbGateway')], triggerCloses:true,
        close:function(){ var m = document.getElementById('gwQMenu'); if(m){ if(window.QMOTION) QMOTION.leaveAndRemove(m, 'menu'); else m.remove(); } } });
  R({ id:'bpMenu',        els:[g('bpMenu'), g('bpMenuSub')],           close:function(){ bpMenuClose(); } });
  R({ id:'rwMenu',        els:[g('rwMenu'), g('rwMenuSub')],           close:function(){ rwMenuClose(); } });
  R({ id:'itcMenu',       els:[g('itcMenu'), g('itcMenuSub')],         close:function(){ itcMenuClose(); } });
  // ：补两张漏登记的静态菜单（SSL 列表行 / 顶栏 SSL 图标）。
  // 顶栏镜像那张是动态建的，由 bindMirrorScriptEntries 建菜单时 LAYER.reg（见 msMenuClose 下方）。
  R({ id:'sslMenu',       els:[g('sslMenu')],                          close:function(){ sslMenuClose(); } });
  R({ id:'sslQuickMenu',  els:[g('sslQuickMenu')], anchors:[g('tbSsl')], triggerCloses:true,
        close:function(){ sslQuickMenuClose(); } });
  R({ id:'upIconMenu', els:[g('upIconMenu')], anchors:[g('tbUpstream')], triggerCloses:true,
        close:function(){ upstreamQuickMenuClose(); } });
  R({ id:'upMenu', els:[g('upMenu')], close:function(){ upRowMenuClose(); } });
  R({ id:'rpMenu', els:[g('rpMenu')], close:offShow('rpMenu') });
  R({ id:'bpCtx',         els:[g('bpCtx'), g('bpCtxSub')],             close:function(){ bpCtxClose(); } });
  R({ id:'thIconMenu',
      els:[g('thIconMenu')],
      anchors:[g('tbThrottle')], triggerCloses:true,
      close:function(){ thIconMenuClose(); } });
  R({ id:'thRowMenu',     els:[g('thRowMenu')],                        close:offShow('thRowMenu') });
  R({ id:'qsRowMenu',     els:[g('qsRowMenu'), g('qsRowMenuSub')],     close:function(){ offOn('qsRowMenu')(); qsRowMenuSubClose(); } });
  R({ id:'qsTopMenu',     els:[g('qsTopMenu')],                        close:offOn('qsTopMenu') });
  R({ id:'menuDrop',      els:[g('menuDrop'), g('menuSub'), g('menuSub3')], anchors:[qa('#menuBar .menuitem[data-menu]')],
        close:function(){ if(window.__menuBarClose) window.__menuBarClose(); else { var m = document.getElementById('menuDrop'); if(m) m.hidden = true; } } });
  R({ id:'aiModelPop', els:[g('aiModelPop')], anchors:[g('aiModelBtn')], close:function(){ aiModelClosed(); } });
  R({ id:'aiPlusMenu',    els:[g('aiPlusMenu')], anchors:[g('aiPlusBtn')],
        close:function(){ var m = document.getElementById('aiPlusMenu'); if(m) m.hidden = true; var b = document.getElementById('aiPlusBtn'); if(b) b.setAttribute('aria-expanded', 'false'); } });
  R({ id:'aiCtxList',     els:[g('aiCtxList')],  anchors:[g('aiCtxBtn')],
        close:function(){ if(typeof aiCtxToggle === 'function') aiCtxToggle(false); else { var m = document.getElementById('aiCtxList'); if(m) m.hidden = true; } } });
  R({ id:'qselPop',       els:[q1('.qsel-pop')], anchors:[q1('.qsel-btn.on')], close:function(){ qsClosePop(); } });
  R({ id:'qmselPop',      els:[g('qmselPop')], anchors:[qa('.kind-filter-btn')], close:function(){ if(window.QMSEL) QMSEL.close(); } });
  R({ id:'qcomboPop',     els:[q1('#qcomboPop')], anchors:[q1('.qcombo.on, .qcombo-anchor.on')], close:function(){ if(window.QCOMBO) QCOMBO.close(); } });
  R({ id:'qtimePop',      els:[q1('#qtimePop')], anchors:[q1('.qtime-btn.on')], close:function(){ if(window.QTIME) QTIME.close(); } });
  R({ id:'qcolorPop',     els:[q1('#qcolorPop')], anchors:[q1('.acc-custom.on')], close:function(){ if(window.QCOLOR) QCOLOR.close(); } });
  // 子窗口标题栏的「…」菜单：由 cbarCloseAllMenus 一把关，这里并进同一个层栈
  R({ id:'cbarMenus',     els:[g('rwMoreMenu'), g('gwMoreMenu'), g('bpMoreMenu'), g('itcMoreMenu'), g('hostsMoreMenu'), g('sslMoreMenu')],
        anchors:[qa('[id$="More"]')], close:function(){ cbarCloseAllMenus(); } });
  // 正文区右键菜单
  R({ id:'bodyMenu',      els:[g('bodyMenu')],                          close:function(){ var m = document.getElementById('bodyMenu'); if(m) m.classList.remove('show'); } });
})();
LAYER.boot();

// 脚本列表浮出子菜单的清理壳：真实实现在脚本窗口模块里（qsMoveSubHide），
// 这里留一个空实现兜底，避免主窗口没有该模块时关闭流程报错。
function qsRowMenuSubClose(){ try{ var s = document.getElementById('qsRowMenuSub'); if(s){ if(window.QMOTION) QMOTION.leaveAndRemove(s, 'menu'); else s.remove(); } }catch(e){} }

// ======================================================================
// QMOTION · 全局统一开合动效引擎（澎湃流体 · 缓出快收）
// 2026-12-06 第三批起分工如下（已彻底移除 MutationObserver / onMut / startLeave）：
// 1) 浮层（菜单 / 下拉 / 弹窗 / 遮罩）与折叠条 / 抽屉 / 详情浮窗：开合**全部是纯 CSS 过渡**
//    （dialogs_extra.css），打开态一摘浏览器就从当前值接着退场，被打断不跳；
//    这里只留一张「打开态靠什么表示」的表（cssState），供 LAYER.shown() 判断「业务上是否已关」。
// 2) 脚本驱动的两种关闭（元素没有 CSS 状态类可摘）仍走 .qm-leaving，但视觉已是过渡：
//    leaveAndRemove(el, kind)  动态建的菜单 / 遮罩：摘 .show 等状态类 + 挂 .qm-leaving（= 关闭态），
//                              过渡结束（transitionend，定时器兜底）再 remove()
//    leaveStyle(el, kind, fn)  行内 display 控制的浮层：挂 .qm-leaving 过渡完再由 hideFn 真正隐藏
// 3) animateHeight(el, expand, opts)：常规折叠区/树/查找区真实高度平滑推开与收起，
//    大体量节点(>40 项或 >1800px) 与减弱档自动降级零卡顿；
// 4) 统一增强 <details class="cert-fold"> 的平滑展开与收起。
// ======================================================================
var QMOTION = (function(){
  var _leaveTimers = new WeakMap();
  var _heightAnims = new WeakMap();
  var _booted = false;
  // 浮层的过渡版开合（dialogs_extra.css「浮层开合 · 过渡版」）整段包在 @supports (transition-behavior:allow-discrete) 里；
  // 旧内核不认识 ⇒ 开合退回瞬间开关。那时下面两种「脚本驱动的关闭」也没有淡出可等，必须立刻完成，
  // 否则关闭的浮层会原样留到定时器到期（≈ 0.17 s），期间没有 pointer-events:none 保护，还会吃到点击。
  var _cssLeave = false;
  try{ _cssLeave = !!(window.CSS && CSS.supports && CSS.supports('transition-behavior', 'allow-discrete')); }catch(e){}

  function isReduced(){
    var b = document.body;
    return !!(b && b.classList.contains('motion-reduced'));
  }
  function isBooting(){
    var b = document.body;
    return !!(b && b.classList.contains('booting'));
  }
  function dur(varName, fallback){
    try{
      var raw = getComputedStyle(document.body || document.documentElement).getPropertyValue(varName).trim();
      if(raw){
        var n = parseFloat(raw);
        if(isFinite(n) && n >= 0) return raw.indexOf('ms') >= 0 ? n : (raw.indexOf('s') >= 0 ? n * 1000 : n);
      }
    }catch(e){}
    return fallback;
  }

  function cancelLeave(el){
    if(!el) return;
    var st = _leaveTimers.get(el);
    if(st){
      clearTimeout(st.t);
      if(st.onEnd) el.removeEventListener('transitionend', st.onEnd);
      _leaveTimers.delete(el);
    }
    if(el.classList && el.classList.contains('qm-leaving')) el.classList.remove('qm-leaving');
  }

  // —— 已改成纯 CSS 过渡的浮层与层叠折叠条（dialogs_extra.css）——
  // 返回该元素的「打开态」靠什么表示：'show' / 'on' / 'open' / 'hidden'；不是这类元素返回 ''。
  // 这张表要与那段样式的选择器清单保持一致：新增由 LAYER 管理的浮层时两边都要加。
  function cssState(el){
    if(!el || el.nodeType !== 1 || !el.classList) return '';
    var cl = el.classList;
    // 弹窗 & 遮罩（.show 控制）
    if(el.id === 'gwDlg' || el.id === 'gwDlgOv' ||
       cl.contains('rpd') || cl.contains('redlg') || cl.contains('cgdlg') || cl.contains('namedlg') ||
       cl.contains('qr-dialog') || cl.contains('bpdlgmask') || cl.contains('thdlgmask') || cl.contains('overlay')){
      return 'show';
    }
    // 菜单（.show 控制）
    if(cl.contains('colmenu') || cl.contains('bpmenu') || cl.contains('cmenu')) return 'show';
    // 脚本弹窗 / 菜单与下拉（.on 控制）
    if(el.id === 'qsMask' || cl.contains('qsel-pop') || cl.contains('qmsel-pop') || cl.contains('qcombo-pop') || cl.contains('qtime-pop') || cl.contains('qcolor-pop') || cl.contains('qsmenu')) return 'on';
    // 请求头小浮层（.open 控制）
    if(el.id === 'qkvOverlay') return 'open';
    // 命令面板 / AI 遮罩与上下文折叠条 / 顶栏菜单 / 二级菜单 / 字体与模型浮层 / AI 加号菜单 / 响应区遮罩（hidden 控制）
    if(cl.contains('cp-overlay') || cl.contains('ai-hist-back') || cl.contains('ai-ctxlist') ||
       cl.contains('menu-drop') || cl.contains('md-sub') ||
       cl.contains('fontpick-pop') || cl.contains('ai-modelpop') || cl.contains('ai-plusmenu') ||
       cl.contains('resp-overlay')){
      return 'hidden';
    }
    return '';
  }

  // 业务态是否已关：.show / .on / .open 已摘、hidden 已加。与退场过渡无关 —— 过渡期间元素还显示着，但已经关了。
  function closedByState(el){
    var st = cssState(el);
    if(!st) return false;
    if(st === 'hidden') return el.hasAttribute('hidden');
    return !el.classList.contains(st);
  }

  // 通用平滑高度展开/收起（支持打断 + 大体量自动降级）
  function animateHeight(el, expand, opts){
    opts = opts || {};
    if(!el) return;
    var prev = _heightAnims.get(el);
    if(prev){
      clearTimeout(prev.t);
      if(prev.onEnd) el.removeEventListener('transitionend', prev.onEnd);
      _heightAnims.delete(el);
    }
    var cleanup = function(){
      el.style.height = '';
      el.style.overflow = '';
      el.style.transition = '';
      el.style.opacity = '';
      el.style.transform = '';
      el.classList.remove('qm-h-anim');
    };
    var count = typeof opts.itemCount === 'number' ? opts.itemCount : el.childElementCount;
    var reduced = isReduced() || isBooting() || !!opts.instant;
    var heavy = count > (opts.maxItems || 40);

    if(expand){
      if(opts.onBeforeExpand) opts.onBeforeExpand();
      if(el.hasAttribute('hidden')) el.hidden = false;
      if(el.style.display === 'none') el.style.display = '';
      var targetH = el.scrollHeight;
      if(reduced || heavy || targetH <= 0 || targetH > (opts.maxHeight || 1800)){
        cleanup();
        if(!reduced && !opts.instant){
          el.classList.remove('qm-soft-in');
          void el.offsetWidth;
          el.classList.add('qm-soft-in');
          setTimeout(function(){ el.classList.remove('qm-soft-in'); }, dur('--m-fast', 180) + 40);
        }
        if(opts.onAfterExpand) opts.onAfterExpand();
        return;
      }
      var fromH = prev ? el.getBoundingClientRect().height : 0;
      var ms = dur('--m-fast', 180);
      el.classList.add('qm-h-anim');
      el.style.overflow = 'hidden';
      el.style.height = fromH + 'px';
      if(!prev){ el.style.opacity = '0'; el.style.transform = 'translate3d(0,-4px,0)'; }
      void el.offsetHeight;
      el.style.transition = 'height ' + ms + 'ms var(--ease-enter), opacity ' + ms + 'ms var(--ease-enter), transform ' + ms + 'ms var(--ease-enter)';
      el.style.height = targetH + 'px';
      el.style.opacity = '1';
      el.style.transform = 'translate3d(0,0,0)';
      var doneIn = function(){
        var cur = _heightAnims.get(el);
        if(!cur || cur.done) return;
        cur.done = true;
        clearTimeout(cur.t);
        el.removeEventListener('transitionend', cur.onEnd);
        _heightAnims.delete(el);
        cleanup();
        if(opts.onAfterExpand) opts.onAfterExpand();
      };
      var onEndIn = function(ev){ if(ev && ev.target === el && ev.propertyName === 'height') doneIn(); };
      el.addEventListener('transitionend', onEndIn);
      _heightAnims.set(el, { t: setTimeout(doneIn, ms + 55), onEnd: onEndIn, done: false });
    }else{
      var startH = el.getBoundingClientRect().height || el.scrollHeight;
      if(reduced || heavy || startH <= 0 || startH > (opts.maxHeight || 1800)){
        cleanup();
        if(opts.onAfterCollapse) opts.onAfterCollapse();
        else if(opts.useHidden) el.hidden = true;
        else el.style.display = 'none';
        return;
      }
      var msOut = dur('--m-exit-fold', 165);
      el.classList.add('qm-h-anim');
      el.style.overflow = 'hidden';
      el.style.height = startH + 'px';
      el.style.opacity = '1';
      el.style.transform = 'translate3d(0,0,0)';
      void el.offsetHeight;
      el.style.transition = 'height ' + msOut + 'ms var(--ease-exit), opacity ' + msOut + 'ms var(--ease-exit), transform ' + msOut + 'ms var(--ease-exit)';
      el.style.height = '0px';
      el.style.opacity = '0';
      el.style.transform = 'translate3d(0,-4px,0)';
      var doneOut = function(){
        var cur = _heightAnims.get(el);
        if(!cur || cur.done) return;
        cur.done = true;
        clearTimeout(cur.t);
        el.removeEventListener('transitionend', cur.onEnd);
        _heightAnims.delete(el);
        cleanup();
        if(opts.onAfterCollapse) opts.onAfterCollapse();
        else if(opts.useHidden) el.hidden = true;
        else el.style.display = 'none';
      };
      var onEndOut = function(ev){ if(ev && ev.target === el && ev.propertyName === 'height') doneOut(); };
      el.addEventListener('transitionend', onEndOut);
      _heightAnims.set(el, { t: setTimeout(doneOut, msOut + 55), onEnd: onEndOut, done: false });
    }
  }

  // 增强 <details class="cert-fold"> 与 <details class="qfold"> 平滑展开/收起
  function bindDetailsFold(){
    document.addEventListener('click', function(ev){
      var sum = ev.target && ev.target.closest ? ev.target.closest('details.cert-fold > summary, details.qfold > summary') : null;
      if(!sum) return;
      var det = sum.parentElement;
      if(!det || det.tagName !== 'DETAILS') return;
      var body = det.querySelector('.cert-fold-body, .qfold-body');
      if(!body) return;
      ev.preventDefault();
      if(det.open){
        det.classList.add('is-closing');
        animateHeight(body, false, {
          onAfterCollapse: function(){
            det.classList.remove('is-closing');
            det.open = false;
            body.style.display = '';
          }
        });
      }else{
        det.classList.remove('is-closing');
        det.open = true;
        animateHeight(body, true);
      }
    });
  }

  function boot(){
    if(_booted || !document.body) return;
    _booted = true;
    bindDetailsFold();
  }

  if(document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot);
  else boot();


  // 动态插入 DOM 的浮层/菜单/灯箱关闭退场：立刻让出 id 避免与新开实例冲突，摘掉状态类 + 挂 .qm-leaving（= 关闭态），
  // 等退场过渡播完再 remove()。视觉由 dialogs_extra.css「浮层开合 · 过渡版」负责（透明度与姿态从当前值过渡到关闭）；
  // 这里只听 opacity 的 transitionend，定时器兜底（过渡被关掉 / 元素本来就不透明为 0 时不会有事件）。
  function leaveAndRemove(el, kind){
    if(!el) return;
    if(el.dataset && el.dataset.qmRemoving === '1') return;
    if(el.id){
      if(el.dataset) el.dataset.qmOldId = el.id;
      el.removeAttribute('id');
    }
    if(!el.isConnected || isBooting() || !_cssLeave){
      try{ el.remove(); }catch(e){}
      return;
    }
    var ms = kind === 'menu' ? dur('--m-exit-menu', 120)
           : (kind === 'fold' ? dur('--m-exit-fold', 165) : dur('--m-exit-dlg', 155));
    if(ms <= 0){
      try{ el.remove(); }catch(e){}
      return;
    }
    if(el.dataset) el.dataset.qmRemoving = '1';
    cancelLeave(el);
    el.classList.remove('show', 'on', 'open');
    el.classList.add('qm-leaving');
    var done = function(){
      var cur = _leaveTimers.get(el);
      if(!cur || cur.done) return;
      cur.done = true;
      clearTimeout(cur.t);
      el.removeEventListener('transitionend', cur.onEnd);
      _leaveTimers.delete(el);
      try{ el.remove(); }catch(e){}
    };
    var onEnd = function(ev){ if(ev && ev.target === el && ev.propertyName === 'opacity') done(); };
    el.addEventListener('transitionend', onEnd);
    _leaveTimers.set(el, { t: setTimeout(done, ms + 45), onEnd: onEnd, done: false });
  }

  // style.display='none' 控制的浮层退场（如 REST 变量预览 / 自动补全菜单、请求头小浮层）：
  // 挂 .qm-leaving（= 关闭态）播退场过渡，过渡结束（transitionend，定时器兜底）再由 hideFn 真正隐藏。
  // 中途要重开：调用方先 cancelLeave(el) 摘掉 .qm-leaving，过渡会从当前值接着回到打开态。
  function leaveStyle(el, kind, hideFn){
    if(!el) return;
    if(isBooting() || el.style.display === 'none' || !_cssLeave){
      cancelLeave(el);
      if(hideFn) hideFn(); else el.style.display = 'none';
      return;
    }
    cancelLeave(el);
    var ms = kind === 'menu' ? dur('--m-exit-menu', 120)
           : (kind === 'fold' ? dur('--m-exit-fold', 165) : dur('--m-exit-dlg', 155));
    if(ms <= 0){
      if(hideFn) hideFn(); else el.style.display = 'none';
      return;
    }
    el.classList.add('qm-leaving');
    var done = function(){
      var cur = _leaveTimers.get(el);
      if(!cur || cur.done) return;
      cur.done = true;
      clearTimeout(cur.t);
      el.removeEventListener('transitionend', cur.onEnd);
      _leaveTimers.delete(el);
      el.classList.remove('qm-leaving');
      if(hideFn) hideFn(); else el.style.display = 'none';
    };
    var onEnd = function(ev){ if(ev && ev.target === el && ev.propertyName === 'opacity') done(); };
    el.addEventListener('transitionend', onEnd);
    _leaveTimers.set(el, { t: setTimeout(done, ms + 45), onEnd: onEnd, done: false });
  }

  // 规则文件夹展开/收起子行微动效（>40 条或减弱档自动降级零卡顿）
  function collectFolderChildren(folderTr){
    var out = [];
    if(!folderTr) return out;
    var gids = (folderTr.getAttribute('data-gids') || '').split(',').filter(Boolean);
    var gidSet = gids.length ? new Set(gids) : null;
    var cur = folderTr.nextElementSibling;
    while(cur && !cur.classList.contains('folder')){
      var id = cur.getAttribute('data-id') || '';
      if(gidSet){
        if(!gidSet.has(id)) break;
      }else if(!cur.classList.contains('in-folder') && !cur.classList.contains('child') && !cur.hasAttribute('data-in-folder')){
        break;
      }
      out.push(cur);
      cur = cur.nextElementSibling;
    }
    return out;
  }

  function revealRows(tbody, folderName, maxItems){
    if(!tbody || isReduced() || isBooting()) return;
    var ftr = null;
    var trs = tbody.querySelectorAll('tr.folder');
    for(var i = 0; i < trs.length; i++){
      if((trs[i].getAttribute('data-folder') || '') === folderName){ ftr = trs[i]; break; }
    }
    if(!ftr) return;
    var rows = collectFolderChildren(ftr);
    if(!rows.length || rows.length > (maxItems || 40)) return;
    var ms = dur('--m-fast', 180);
    rows.forEach(function(r){ r.classList.add('qm-row-in'); });
    setTimeout(function(){ rows.forEach(function(r){ r.classList.remove('qm-row-in'); }); }, ms + 50);
  }

  function collapseRows(tbody, folderTr, onDone, maxItems){
    var rows = collectFolderChildren(folderTr);
    if(!rows.length || rows.length > (maxItems || 40) || isReduced() || isBooting()){
      if(onDone) onDone();
      return;
    }
    var ms = dur('--m-exit-menu', 120);
    rows.forEach(function(r){ r.classList.add('qm-row-out'); });
    setTimeout(function(){ if(onDone) onDone(); }, ms);
  }
  // 等待指定元素的单个 CSS 属性过渡完成（避免短时属性提前触发 transitionend 截断长时动画）。
  // 返回幂等 cancel() 句柄，供打断/重入场景安全清理监听与兜底定时器。
  function waitTransition(el, propName, fallbackMs, onDone){
    var settled = false;
    var timer = 0;
    var onEnd = null;
    var cancel = function(){
      if(settled) return;
      settled = true;
      if(timer){ clearTimeout(timer); timer = 0; }
      if(onEnd && el){ el.removeEventListener('transitionend', onEnd); onEnd = null; }
    };
    if(!el){
      return cancel;
    }
    var ms = (typeof fallbackMs === 'number' && isFinite(fallbackMs) && fallbackMs >= 0)
      ? fallbackMs
      : (dur('--m-base', 220) + 60);
    var finish = function(){
      if(settled) return;
      cancel();
      if(onDone) onDone();
    };
    onEnd = function(ev){
      if(ev && ev.target === el && (!propName || ev.propertyName === propName)) finish();
    };
    el.addEventListener('transitionend', onEnd);
    timer = setTimeout(finish, ms);
    return cancel;
  }

  return {
    boot: boot,
    isReduced: isReduced,
    dur: dur,
    cancelLeave: cancelLeave,
    closedByState: closedByState,
    leaveAndRemove: leaveAndRemove,
    leaveStyle: leaveStyle,
    animateHeight: animateHeight,
    waitTransition: waitTransition,
    revealRows: revealRows,
    collapseRows: collapseRows
  };
})();
window.QMOTION = QMOTION;

