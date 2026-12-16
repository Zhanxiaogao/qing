// ==================== 菜单统一交互驱动====================
// 只补「所有菜单共用」的能力：键盘导航（W3C APG，去字母跳转）、ARIA 语义、
// 键盘高亮、Esc 关闭。各菜单的数据 / 开关 / 点击处理一律不动。
var QMENU = (function(){
  var OPEN = '.colmenu.show,.bpmenu.show,.cmenu.show,.qsmenu.on,' +
             '.menu-drop:not([hidden]),.md-sub:not([hidden]),.ai-plusmenu:not([hidden])';
  var ITEM = '.item,.mi,.cmi,.ai-plusitem,.md-item';
  // ：原来的关闭映射表已删除 —— 里面 hideBpMenu / hideRwMenu / hideItcMenu /
  // thRowMenuClose / closeMenus 五个名字全仓都不存在，按 Esc 时这些菜单只被摘掉 class、
  // 组件状态（_open 标记等）不复位。现在统一交给 LAYER.closeById，按 id 找真正的 close。
  var hi = null;          // 当前键盘高亮项
  var kbIntent = false;   // 下一次菜单出现时是否自动高亮第一项
  var kbOpener = null;    // 键盘发起时的触发元素（关闭后把焦点还回去）
  var scanT = 0;

  function visible(){
    return Array.prototype.slice.call(document.querySelectorAll(OPEN)).filter(function(m){
      return m.getClientRects().length > 0;
    });
  }
  // 取 DOM 里最后出现的可见菜单（动态追加的子菜单排在后）
  function topMenu(){
    var v = visible();
    return v.length ? v[v.length - 1] : null;
  }
  function items(m){
    return Array.prototype.slice.call(m.querySelectorAll(ITEM)).filter(function(el){
      return el.parentElement === m;
    });
  }
  function isDis(el){
    return el.classList.contains('dis') || el.classList.contains('disabled') ||
           el.getAttribute('aria-disabled') === 'true';
  }
  function ensureAria(m){
    if(!m.id) m.id = 'qmenu-auto-' + (Math.random().toString(36).slice(2, 8));
    if(m.getAttribute('data-qm-aria') !== '1'){
      m.setAttribute('data-qm-aria', '1');
      m.setAttribute('role', 'menu');
      if(!m.hasAttribute('tabindex')) m.setAttribute('tabindex', '-1');
    }
    items(m).forEach(function(el, i){
      if(!el.hasAttribute('role')){
        el.setAttribute('role', el.getAttribute('aria-checked') != null ? 'menuitemcheckbox' : 'menuitem');
      }
      el.setAttribute('aria-disabled', isDis(el) ? 'true' : 'false');
      if(!el.id) el.id = 'qm-' + m.id + '-' + i;
    });
  }
  function paint(i){
    var m = topMenu(); if(!m) return;
    var its = items(m);
    if(hi) hi.classList.remove('qm-hi');
    if(i == null || i < 0 || i >= its.length){ hi = null; return; }
    hi = its[i];
    hi.classList.add('qm-hi');
    try{ hi.scrollIntoView({ block: 'nearest' }); }catch(e){}
    if(hi.id) m.setAttribute('aria-activedescendant', hi.id);
  }
  function idx(){
    if(!hi) return -1;
    var m = topMenu(); if(!m) return -1;
    return items(m).indexOf(hi);
  }
  function hideOne(m){
    // ：优先走浮层注册表（它会调各菜单真正的 close，状态标记一并复位）
    if(m && m.id){ try{ if(window.LAYER && LAYER.closeById(m.id)) return; }catch(e){} }
    if(m.classList.contains('show')) m.classList.remove('show');
    if(m.classList.contains('on')) m.classList.remove('on');
    if(m.hasAttribute('hidden')) m.setAttribute('hidden', '');
    if(m.parentElement && m.parentElement.id === 'menuBar') m.setAttribute('hidden', '');
  }
  function closeTop(){
    var m = topMenu(); if(!m) return;
    hideOne(m);
    if(hi){ hi.classList.remove('qm-hi'); hi = null; }
  }
  function activate(){
    if(!hi || isDis(hi)) return;
    try{ hi.click(); }catch(e){}
  }
  // 每次点击 / 右键后扫一遍：新出现的菜单补 ARIA（键盘发起的那种顺手高亮第一项）
  function scan(){
    if(scanT) clearTimeout(scanT);
    scanT = setTimeout(function(){
      scanT = 0;
      var v = visible();
      v.forEach(function(m){ if(m.id !== 'pickMenu') ensureAria(m); });
      if(kbIntent && v.length){
        var m = v[v.length - 1];
        kbIntent = false;
        if(!kbOpener) kbOpener = document.activeElement;
        try{ m.focus(); }catch(e){}
        var its = items(m);
        if(its.length) paint(0);
      }
    }, 0);
  }
  document.addEventListener('mousedown', scan, true);
  document.addEventListener('contextmenu', scan, true);
  document.addEventListener('click', scan, true);
  document.addEventListener('focusin', function(){ scan(); }, true);

  document.addEventListener('keydown', function(e){
    var t = e.target;
    // ：Esc 移到「输入框早退」之前 —— 菜单开着时，即使焦点在搜索框里也该能关；
    // 没有浮层时（hasOpen=false）直接放行，不影响编辑器 / 查找面板自己的 Esc。
    if(e.key === 'Escape'){
      if(e.isComposing || e.keyCode === 229) return;
      // 程序化打开的菜单（openColMenu / showFlowMenu 直接调用）没有指针事件，栈可能还是空的 →
      // 先按「当前可见」同步一次，否则 Esc 会被误判成“没有浮层”而放行。
      try{ if(window.LAYER) LAYER.sync(); }catch(_){}
      var anyOpen = false;
      try{ anyOpen = !!(window.LAYER && LAYER.hasOpen()); }catch(_){ anyOpen = false; }
      if(!anyOpen) return;
      e.preventDefault();
      e.stopImmediatePropagation();   // 挡住各菜单早年自己挂的 Esc，避免一次关两层
      try{ if(window.LAYER){ if(topMenu() && topMenu().id === 'pickMenu') pickClose(true); else if(LAYER.ids().slice(-1)[0] === 'aiModelPop') aiModelPopOpen(false, true); else LAYER.escape(); } }catch(_){}
      // 关掉菜单后把键盘高亮状态也清掉（原来由本模块的 closeTop 负责，现在关闭动作交给了 LAYER）
      if(hi){ hi.classList.remove('qm-hi'); hi = null; }
      return;
    }
    if((e.key === 'F10' && e.shiftKey) || e.key === 'ContextMenu'){
      var detailHandled = BODYCTX.keyboard(t);
      if(detailHandled !== null){
        e.preventDefault();
        if(detailHandled){ kbIntent = true; kbOpener = document.activeElement; scan(); }
        else { kbIntent = false; kbOpener = null; }
        return;
      }
    }
    // ：菜单开着时键盘的模态范围 = **输入框**（用户定板 Q9 原话）。
    // · 输入框不再收字符（原先这里直接 return，搜索框有焦点时菜单开着还能继续打字）；
    // · 带 Ctrl/Alt/Cmd 的组合照旧放行 —— 菜单上标着 Alt+S / Ctrl+Shift+I / Alt+U 这类加速键，
    // 连同它们一起吞掉会把「菜单里注明的快捷键」变成坏功能。
    var anyMenu = visible().length > 0;
    if(t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable)){
      if(!anyMenu || e.ctrlKey || e.metaKey || e.altKey) return;
      e.preventDefault();
    }
    // Shift+F10 / 菜单键：下一次弹出的菜单按「键盘发起」处理
    if((e.key === 'F10' && e.shiftKey) || e.key === 'ContextMenu'){ kbIntent = true; return; }

    var m = topMenu(); if(!m) return;
    if(m.id === 'pickMenu'){ pickKey(e); return; }
    ensureAria(m);
    var its = items(m);

    if(!its.length) return;

    var i = idx();
    if(e.key === 'ArrowDown' || e.key === 'ArrowUp'){
      e.preventDefault();
      var next = i < 0 ? (e.key === 'ArrowDown' ? 0 : its.length - 1)
                       : (i + (e.key === 'ArrowDown' ? 1 : -1) + its.length) % its.length;
      paint(next);
      return;
    }
    if(e.key === 'Home'){ e.preventDefault(); paint(0); return; }
    if(e.key === 'End'){ e.preventDefault(); paint(its.length - 1); return; }
    if(e.key === 'Enter' || e.key === ' '){ e.preventDefault(); activate(); return; }
    if(e.key === 'ArrowRight'){
      if(!hi) return;
      e.preventDefault();
      // 交给已有的悬停展开逻辑（SUBHOVER 监听 document 的 mousemove）
      var r = hi.getBoundingClientRect();
      hi.dispatchEvent(new MouseEvent('mousemove', {
        bubbles: true, clientX: r.left + 8, clientY: r.top + r.height / 2
      }));
      return;
    }
    if(e.key === 'ArrowLeft'){
      e.preventDefault();
      try{ SUBHOVER.close(); }catch(_){}
      return;
    }
    if(e.key === 'Tab'){ closeTop(); }
  }, true);

  // 菜单关掉后清掉残留高亮
  document.addEventListener('mousedown', function(){
    if(!topMenu() && hi){ hi.classList.remove('qm-hi'); hi = null; }
  }, true);

  // 键盘发起（Shift+F10 / 菜单键）的菜单关闭后，把焦点还给触发控件（鼠标发起不动焦点）
  try{
    if(window.LAYER && LAYER.onClose){
      LAYER.onClose(function(){
        if(!kbOpener) return;
        var o = kbOpener; kbOpener = null;
        if(BODYCTX.restoreFocus(o)) return;
        if(o && o.isConnected && o.focus){ try{ o.focus(); }catch(e){} }
      });
    }
  }catch(e){}

  // 公共浮层定位原语：QUI.placeMenu(menu, x, y, pad)
  window.QUI = window.QUI || {};
  window.QUI.placeMenu = function(menu, x, y, pad){
    if(!menu) return;
    var p = (pad == null) ? 8 : pad;
    if(typeof window.ctxPlace === 'function'){
      window.ctxPlace(menu, x, y, p);
      return;
    }
    menu.style.left = '0px';
    menu.style.top = '0px';
    var r = menu.getBoundingClientRect();
    var w = r.width || 200;
    var h = r.height || 240;
    menu.style.left = Math.max(p, Math.min(x, window.innerWidth - w - p)) + 'px';
    menu.style.top = Math.max(p, Math.min(y, window.innerHeight - h - p)) + 'px';
  };
  // 自验入口（只读）
  window.__qmenu = {
    topId: function(){ var m = topMenu(); return m ? (m.id || '') : ''; },
    itemCount: function(){ var m = topMenu(); return m ? items(m).length : 0; },
    hiIndex: function(){ return idx(); },
    closeTop: closeTop,
    ariaOf: function(id){ var m = document.getElementById(id); return m ? { role: m.getAttribute('role'), items: items(m).length } : null; }
  };
})();


