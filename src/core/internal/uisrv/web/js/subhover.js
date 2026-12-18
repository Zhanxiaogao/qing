// ==================== 二级菜单「悬停即展开」驱动====================
// 口径：
// · 指针进入一级项立即展开（openMs=0）；离开「一级项 + 二级菜单」300ms 后收起；
// 这 300ms 内落在「一级项靠子菜单那条边 → 子菜单靠一级项那条边」围成的**安全三角**里
// （Amazon mega menu / Radix 同一套，见 Ben Kamens 2013），视为正在移向子菜单、继续保持。
// · 点击「带二级的一级项」= **保持展开**（原生 Windows 语义，不再 toggle）；展开只由本驱动
// 记账 ⇒ 悬停 / 点击 / 键盘 Enter（F10、菜单键）三条路共用同一份状态（原先点击那条路
// 不进 active，移开后收不掉 —— 用户 报的「二级菜单残留」根因之一）。
// ：拦截器 #itcMenu、脚本 #qsRowMenu 的「移动到」由**钻取式**（原地换内容 +
// 「← 返回」）改成右侧浮出二级菜单，与其余菜单同手感；文件夹组（data-gsub / data-bpgsub）
// 照旧登记（复选槽在 CSS 里固定留位，悬停不会误改选择）。
// · 兜底：① 一级菜单内部滚动 ⇒ 收起二级（位置已对不上）；② 每次鼠标移动核对已登记的
// 二级菜单，指针既不在父项、不在子菜单、也不在安全三角 ⇒ 宽限后收起（盖住漏登记）。
// 内部配置项（**对用户不可见**：不进设置页、不做开关）—— 以后调手感只改这三个数。
// openMs 一级项展开延迟（默认 0 = 立即；Radix 用 100）
// folderOpenMs 文件夹组（「规则1/2/3: 文件夹」）展开延迟（默认 0；嫌扫过时连开连闪可设 100）
// graceMs 移出后的收起宽限（默认 300）
var SUBHOVER_CFG = { openMs: 0, folderOpenMs: 0, graceMs: 300 };
var SUBHOVER = (function(){
  var REGS = [];
  var active = null;        // { reg, item, area:{item,sub} | null }
  var pending = null;       // 延迟展开中的 { reg, item }
  var openTimer = 0, closeTimer = 0;
  var blockItem = null;     // 被 Esc 收起的那一项——指针还停在它上面时不因 hover 重开
  var draggingSub = false;  // 拖动子/三级菜单滚动条期间保持展开
  var scrollGuardUntil = 0; // 子/三级菜单滚动或滚轮操作后的短暂保活窗
  var lastPt = null;        // 上一次指针坐标，用于方向性安全三角判定

  function reg(o){ REGS.push(o); return o; }
  function elVisFast(el){
    if(!el || !el.isConnected || el.hidden) return false;
    if(el.style && el.style.display === 'none') return false;
    var cl = el.classList;
    if(!cl) return true;
    if(cl.contains('colmenu') || cl.contains('bpmenu') || cl.contains('cmenu')) return cl.contains('show');
    if(cl.contains('qsmenu')) return cl.contains('on');
    return true;
  }
  function rootOf(r){
    if(r.root === '*') return null;          // '*' = 任意打开的菜单，见 rootsOf
    var el = document.getElementById(r.root);
    if(!el || !elVisFast(el)) return null;
    return el;
  }
  // 注册项对应的「当前可见菜单根」（root:'*' 扫全部打开着的浮层）
  function rootsOf(r){
    if(r.root !== '*'){ var one = rootOf(r); return one ? [one] : []; }
    return Array.prototype.slice.call(document.querySelectorAll('.colmenu.show,.bpmenu.show'));
  }
  // 一级项所在的菜单是否还开着：热路径用轻量属性/类名判定，避免每次 mousemove 调 getClientRects 触发强制同步布局。
  function menuStillOpen(item){
    if(!item || !item.isConnected) return false;
    var menu = item.closest ? item.closest('.colmenu,.bpmenu,.cmenu,.qsmenu,.menu-drop,.md-sub,.ai-plusmenu') : null;
    if(menu) return elVisFast(menu);
    return !item.hidden;
  }
  function disabled(el){
    return !!(el && el.classList && (el.classList.contains('dis') || el.classList.contains('disabled')));
  }
  function cancelClose(){ if(closeTimer){ clearTimeout(closeTimer); closeTimer = 0; } }
  function cancelOpen(){ if(openTimer){ clearTimeout(openTimer); openTimer = 0; } }
  function inRect(r, x, y){ return x >= r.left && x <= r.right && y >= r.top && y <= r.bottom; }
  function inRectPad(r, x, y, pad){ return x >= r.left - pad && x <= r.right + pad && y >= r.top - pad && y <= r.bottom + pad; }
  function extrasOf(reg){
    if(!reg || !reg.extraEls) return [];
    var raw = typeof reg.extraEls === 'function' ? reg.extraEls() : reg.extraEls;
    if(!Array.isArray(raw)) return [];
    var out = [];
    for(var i = 0; i < raw.length; i++){
      var ex = typeof raw[i] === 'string' ? document.getElementById(raw[i]) : raw[i];
      if(ex && elVisFast(ex)) out.push(ex);
    }
    return out;
  }
  function isInSubOrExtras(reg, item, target){
    if(!reg || !target) return false;
    var sub = subOf(reg, item);
    if(sub && (sub === target || (sub.contains && sub.contains(target)))) return true;
    var extras = extrasOf(reg);
    for(var i = 0; i < extras.length; i++){
      if(extras[i] === target || (extras[i].contains && extras[i].contains(target))) return true;
    }
    return false;
  }
  // 方向性安全三角：指针朝子菜单方向斜向移动时，落在「上次坐标 → 子菜单近侧上下顶点」三角内则保活
  function inMoveTri(prev, subRect, x, y, itemRect){
    if(!prev || !subRect || !itemRect) return false;
    var subOnRight = subRect.left >= itemRect.left;
    if(subOnRight){
      if(x <= prev.x) return false;
      var rx = Math.max(subRect.left, prev.x + 1);
      return inPoly([[prev.x, prev.y], [rx, subRect.top - 8], [rx, subRect.bottom + 8]], x, y);
    }
    if(x >= prev.x) return false;
    var lx = Math.min(subRect.right, prev.x - 1);
    return inPoly([[prev.x, prev.y], [lx, subRect.top - 8], [lx, subRect.bottom + 8]], x, y);
  }
  // 安全三角：一级项靠子菜单的那条边 ↔ 子菜单靠一级项的那条边（左右两侧各一半）
  function bridge(a, b){
    if(b.left >= a.right - 4) return [[a.right, a.top], [a.right, a.bottom], [b.left, b.bottom], [b.left, b.top]];
    if(b.right <= a.left + 4) return [[a.left, a.top], [a.left, a.bottom], [b.right, b.bottom], [b.right, b.top]];
    return null;   // 上下重叠这类边角情形退回「只认两个矩形」
  }
  function inPoly(pts, x, y){
    var hit = false;
    for(var i = 0, j = pts.length - 1; i < pts.length; j = i++){
      var xi = pts[i][0], yi = pts[i][1], xj = pts[j][0], yj = pts[j][1];
      if(((yi > y) !== (yj > y)) && (x < (xj - xi) * (y - yi) / (yj - yi) + xi)) hit = !hit;
    }
    return hit;
  }
  function subOf(r, item){
    return typeof r.sub === 'function' ? r.sub(item) : document.getElementById(r.sub);
  }
  function measure(r, item){
    var sub = subOf(r, item);
    if(!sub || sub.getClientRects().length === 0) return null;   // ：兼容用 hidden 属性的顶栏子菜单
    return { item: item.getBoundingClientRect(), sub: sub.getBoundingClientRect() };
  }
  function doOpen(r, item){
    cancelOpen(); cancelClose();
    try{ r.open(item); }catch(e){ return; }
    active = { reg: r, item: item, area: measure(r, item) };
  }
  function closeSub(){
    draggingSub = false;
    if(!active) return;
    var a = active; active = null;
    try{ a.reg.close(a.item); }catch(e){}
  }
  function scheduleClose(){
    if(closeTimer || !active) return;
    closeTimer = setTimeout(function(){ closeTimer = 0; closeSub(); }, SUBHOVER_CFG.graceMs);
  }
  function findParent(t){
    for(var i = 0; i < REGS.length; i++){
      var r = REGS[i];
      var roots = rootsOf(r);
      for(var k = 0; k < roots.length; k++){
        var root = roots[k];
        if(!root.contains(t)) continue;
        var item = t.closest(r.sel);
        if(item && root.contains(item) && !disabled(item)) return { reg: r, item: item };
      }
    }
    return null;
  }
  function onMove(e){
    if(e.pointerType && e.pointerType !== 'mouse') return;
    // 无任何菜单打开且无活跃二级菜单时直接早退，避免高频 mousemove 触发全文档选择器查询与强制布局。
    if(!active && !blockItem && !anyMenuVisible()) return;
    if(active && (!active.item.isConnected || !menuStillOpen(active.item))){ closeSub(); cancelClose(); }
    if(!active && anyMenuVisible()) sweepOrphans();
    var t = e.target;
    // ：被 Esc 收起的那个父项，指针还停在它上面就不再弹开（会显得 Esc 没反应）；
    // 一旦指针移到别的项上立刻解锁 —— 比固定时间窗更符合直觉，也不会误挡紧随其后的正常悬停。
    if(blockItem){
      if(!blockItem.isConnected || !(blockItem === t || blockItem.contains(t))) blockItem = null;
      else { pending = null; cancelOpen(); return; }
    }
    // （用户验收 #6）：这里必须包含**子菜单自身**。
    // 原选择器只列了根菜单（.colmenu/.bpmenu/.menu-drop/.qsmenu），
    // 指针从父项移进 #menuSub 时命中不到任何根 → 直接 return，
    // 不走下面的 cancelClose → graceMs(300ms) 到点就 closeSub，
    // 表现为「二级菜单悬停 300ms 后自动消失」。
    if(!active && !(t && t.closest && t.closest('.colmenu,.bpmenu,.menu-drop,.qsmenu,.md-sub,.colmenu .sub,.ai-plusmenu'))) return;
    var x = e.clientX, y = e.clientY;
    var prevPt = lastPt;
    lastPt = { x: x, y: y };
    // 正在拖动子/三级菜单滚动条或刚在子菜单内滚动时，保持当前展开态不误关
    if(active && (draggingSub || Date.now() < scrollGuardUntil)){
      cancelClose();
      return;
    }
    var hit = findParent(t);
    if(active){
      // 异步内容加载或窗口边界重排后，若缓存区域缺失或过扁则自动重测
      if(!active.area || !active.area.sub || active.area.sub.height < 20){
        active.area = measure(active.reg, active.item);
      }
      var ar = active.area;
      if(ar && (inRect(ar.item, x, y) || inRectPad(ar.sub, x, y, 4))){ cancelClose(); return; }
      // 二级菜单自身展开的三级浮层（如顶栏菜单 #menuSub3）同样视为保活区，避免移向三级时误关二级
      var extras = extrasOf(active.reg);
      for(var ei = 0; ei < extras.length; ei++){
        var ex = extras[ei];
        if(ex.getClientRects().length > 0){
          var exr = ex.getBoundingClientRect();
          if(inRectPad(exr, x, y, 4)){ cancelClose(); return; }
          var exq = ar ? bridge(ar.sub, exr) : null;
          if(exq && inPoly(exq, x, y)){ cancelClose(); return; }
          if(ar && inMoveTri(prevPt, exr, x, y, ar.sub)){ cancelClose(); return; }
        }
      }
      var q = ar ? bridge(ar.item, ar.sub) : null;
      if(q && inPoly(q, x, y)){ cancelClose(); return; }
      if(ar && inMoveTri(prevPt, ar.sub, x, y, ar.item)){ cancelClose(); return; }
      if(!ar && active.item.contains(t)){ cancelClose(); return; }
    }
    if(hit && !(active && hit.item === active.item && measure(hit.reg, hit.item))){
      var delay = (hit.reg.openMs != null ? hit.reg.openMs : SUBHOVER_CFG.openMs);
      if(delay > 0){
        cancelClose();
        if(pending && pending.item === hit.item) return;
        cancelOpen(); pending = hit;
        openTimer = setTimeout(function(){
          openTimer = 0;
          if(pending === hit){ pending = null; doOpen(hit.reg, hit.item); }
        }, delay);
        return;
      }
      doOpen(hit.reg, hit.item);
      return;
    }
    if(hit){ cancelClose(); return; }
    pending = null; cancelOpen();
    if(active) scheduleClose();
  }
  // press：点击 / 键盘 Enter 落到「带二级的一级项」时调用 —— 已展开就保持（原生语义），
  // 没展开就按登记表展开。返回 false 表示这一项根本不带二级。
  // 按选择器直接认领条目（不要求它所在的菜单当前可见）——
  // 程序化点击（断言 / 内部复用）会在菜单已关掉之后点条目，这时 open 本身会把菜单重新显示出来；
  // 但若只按可见性找父项就会找不到，于是「点了没反应」。
  function findOwner(item){
    if(!item || !item.closest) return null;
    for(var i = 0; i < REGS.length; i++){
      var r = REGS[i];
      var m = item.closest(r.sel);
      if(m && m === item) return { reg: r, item: item };
    }
    return null;
  }
  function press(item){
    var hit = findParent(item) || findOwner(item);
    if(!hit) return false;
    // 只有「记的还是这一项」且「子菜单确实还开着」才算保持展开 ——
    // 否则（点子项后菜单被别处关掉、或 active 是陈旧状态）必须重新展开。
    if(active && active.item === hit.item && measure(hit.reg, hit.item)){
      cancelClose(); cancelOpen(); pending = null; return true;
    }
    doOpen(hit.reg, hit.item);
    return true;
  }
  var _staticMenuIds = ['flowMenu','flowSub','colMenu','colSub','detMenu','detMenuSub','rwMenu','rwMenuSub','bpMenu','bpMenuSub','bpCtxSub','gwMenu','gwMenuSub','sysProxyMenu','sysProxySub','menuDrop','menuSub','menuSub3','itcMenu','itcMenuSub','workMenu','qsRowMenu','aiPlusMenu'];
  var _dynMenuScanAt = 0;
  var _dynMenuCache = false;
  function anyMenuVisible(){
    for(var i = 0; i < _staticMenuIds.length; i++){
      var el = document.getElementById(_staticMenuIds[i]);
      if(el && elVisFast(el)) return true;
    }
    var now = performance.now();
    if(now - _dynMenuScanAt < 250) return _dynMenuCache;
    _dynMenuScanAt = now;
    _dynMenuCache = !!document.querySelector('.colmenu.show,.bpmenu.show,.cmenu.show,.qsmenu.on');
    return _dynMenuCache;
  }
  // 兜底：有二级菜单可见却没被记账（点击/脚本/旧路径打开的）⇒ 收掉，交回悬停驱动。
  // 性能：mousemove 很密，固定容器的注册项先用一条廉价判定跳过（常见情形 = 没有子菜单可见）。
  function sweepOrphans(){
    for(var i = 0; i < REGS.length; i++){
      var r = REGS[i];
      if(typeof r.sub === 'string'){
        var one = document.getElementById(r.sub);
        if(!menuStillOpen(one)) continue;
        var roots1 = rootsOf(r);
        for(var k1 = 0; k1 < roots1.length; k1++){
          var its1 = roots1[k1].querySelectorAll(r.sel);
          for(var j1 = 0; j1 < its1.length; j1++){
            if(subOf(r, its1[j1]) === one){ try{ r.close(its1[j1]); }catch(e){} }
          }
        }
        continue;
      }
      var roots = rootsOf(r);
      for(var k = 0; k < roots.length; k++){
        var its = roots[k].querySelectorAll(r.sel);
        for(var j = 0; j < its.length; j++){
          if(menuStillOpen(subOf(r, its[j]))){ try{ r.close(its[j]); }catch(e){} }
        }
      }
    }
  }
  // 一级菜单内部滚动或外部真实用户滚动 ⇒ 二级菜单已错位，收起；放行实时列表等外部程序化滚动
  function isInParentRoot(r, target){
    if(!r || !target) return false;
    var roots = rootsOf(r);
    for(var i = 0; i < roots.length; i++){
      if(roots[i] && (roots[i] === target || (roots[i].contains && roots[i].contains(target)))) return true;
    }
    return false;
  }
  function onMenuScroll(e){
    if(!active) return;
    if(isInSubOrExtras(active.reg, active.item, e.target)){
      scrollGuardUntil = Date.now() + 280;
      cancelClose();
      return;
    }
    if(!isInParentRoot(active.reg, e.target) && window.LAYER && typeof LAYER.isUserScrollActive === 'function' && !LAYER.isUserScrollActive()){
      return;
    }
    closeSub();
  }
  function onSubWheel(e){
    if(!active) return;
    if(isInSubOrExtras(active.reg, active.item, e.target)){
      scrollGuardUntil = Date.now() + 280;
      cancelClose();
    }
  }
  function onSubPointerDown(e){
    if(!active) return;
    if(isInSubOrExtras(active.reg, active.item, e.target)){
      draggingSub = true;
      cancelClose();
    }
  }
  function onSubPointerUp(){
    draggingSub = false;
  }
  function boot(){
    document.addEventListener('mousemove', onMove, true);
    document.addEventListener('scroll', onMenuScroll, true);
    document.addEventListener('wheel', onSubWheel, { capture: true, passive: true });
    document.addEventListener('pointerdown', onSubPointerDown, true);
    document.addEventListener('pointerup', onSubPointerUp, true);
    document.addEventListener('pointercancel', onSubPointerUp, true);
    window.addEventListener('blur', onSubPointerUp);
// ：删掉 SUBHOVER 自己那条 Esc 监听 —— 它注册在 QMENU 之前（同为 document 捕获），
    // 会先把 active 清空，导致 QMENU 里的 LAYER.escape 以为“没有展开的二级菜单”，
    // 于是一次 Esc 直接把整张菜单关掉。Esc 的层序现在只由 QMENU → LAYER 这一条路径负责。
    // 自验/排障入口（断言用）：只读，不改变行为
    window.__subHoverState = function(){
      return { open: !!active, item: active ? (active.item.getAttribute('data-flowact') || active.item.id || active.item.getAttribute('data-m') || '') : '' };
    };
    window.__subHoverRegs = function(){ return REGS.map(function(r){ return { root: r.root, sel: r.sel, sub: typeof r.sub === 'function' ? '(fn)' : r.sub }; }); };
    window.__subHoverCfg = function(){ return { openMs: SUBHOVER_CFG.openMs, folderOpenMs: SUBHOVER_CFG.folderOpenMs, graceMs: SUBHOVER_CFG.graceMs }; };
  }
  // remeasure：动态二级（subSource）专用。
  // 异步数据到位后子菜单从空变有，必须重新量一次并挂回 active —— 否则
  // active.area 仍是 null，指针一移就判「在菜单外」把子菜单关掉。
  // remeasure 重新测量「已展开的二级菜单」区域。
  //
  // 入参可以是两种：
  // · **DOM 元素** —— 一级父项按钮（active.item 就是这种）
  // · **定义对象** —— MENU_DEFS 里的那一条（旧调用点传的是这个）
  //
  // 为什么必须兼容两种：active.item 来自 doOpen(r, item)，而 item 来自
  // __menuBarSub.open(rowEl) 的 rowEl ⇒ 是 DOM。而 renderSub / __menuBarRedraw
  // 里的三处调用传的是定义对象 ⇒ `active.item !== item` 恒成立 ⇒ 直接 return ⇒
  // active.area.sub 永远是 null（子菜单首次为空时 measure 返回 null）⇒
  // 指针一进二级主体就 scheduleClose。复核实测：9 个动态二级只有顶部 4px 能停留。
  //
  // 映射方式：定义对象 → 在 active.reg 的根容器里找「文本与它一致、且带 data-misub」的
  // 父项按钮。找不到就不动（安全降级）。
  function resolveItem(item){
    if(!item) return null;
    // 已是 DOM 元素（active.item 就是这种）
    if(item.nodeType === 1) return item;
    if(!active) return null;
    try{
      // ① 首选：**按定义对象的 index 反查**。
      // 菜单项 DOM 上的 data-misub 就是 MENU_DEFS 里的原始下标（含 sep，不重排），
      // 所以只要拿到 index 就能精确对上，不受文案变化 / getter / 重复文案影响。
      // 自查：原来按文案反查有两个坑 ——
      // · ruleSubTitle(kind) 这类 getter 的文案会随状态变（「启用」↔「禁用」）；
      // · 不同菜单可能有同文案项。
      var idx = -1;
      try{
        var menuKey = null;
        // 从「当前打开的那张菜单」反查它属于 MENU_DEFS 的哪个 key
        var openBtn = document.querySelector('#menuBar .menuitem.open');
        if(openBtn) menuKey = openBtn.dataset.menu;
        if(menuKey && MENU_DEFS[menuKey] && MENU_DEFS[menuKey].items){
          idx = MENU_DEFS[menuKey].items.indexOf(item);
        }
      }catch(e){ idx = -1; }
      if(idx >= 0){
        var rootEl0 = rootsOf(active.reg)[0];
        var byIdx = rootEl0 ? rootEl0.querySelector('[data-misub="' + idx + '"]') : null;
        if(byIdx) return byIdx;
      }
      // ② 退回：当前已高亮的那一个（openSub 里加的 .on）
      var rootEl = rootsOf(active.reg)[0];
      if(rootEl){
        var onRow = rootEl.querySelector('.md-item.has-sub.on');
        if(onRow) return onRow;
      }
      // ③ 最后退回：文案匹配（保留作为兜底，不删）
      if(rootEl){
        var rows = rootEl.querySelectorAll('[data-misub]');
        var want = String(item.t == null ? '' : item.t);
        for(var i = 0; i < rows.length; i++){
          var lead = rows[i].querySelector('.md-lead');
          var label = lead ? lead.querySelector(':scope > span:last-child') : null;
          var txt = label ? String(label.textContent || '').trim() : '';
          if(txt && txt === want) return rows[i];
        }
      }
    }catch(e){}
    return null;
  }

  function remeasure(item){
    if(!active) return;
    var el = resolveItem(item);
    if(!el) return;
    // 允许传「同一定义对象的另一个 DOM」：只要它属于当前 active 的菜单即可，
    // 不能要求 === active.item（否则定义对象入参永远不成立）。
    if(el !== active.item){
      // 若传的是另一个父项，说明用户已切走 —— 不重测（避免把 area 挂错）
      var sameRow = false;
      try{
        sameRow = (el.dataset.misub === active.item.dataset.misub);
      }catch(e){ sameRow = false; }
      if(!sameRow) return;
    }
    cancelClose();
    active.area = measure(active.reg, active.item);
  }
  return { reg: reg, boot: boot, close: closeSub, openNow: doOpen, press: press,
           remeasure: remeasure,
           isOpen: function(){ return !!active; },
           lock: function(){ blockItem = active ? active.item : null; } };
})();

// —— 注册：会话右键（10 个带 ▶ 的一级项，共用 #flowSub）——
SUBHOVER.reg({
  root: 'flowMenu', sub: 'flowSub', sel: '[data-flowact]',
  open: function(it){
    var a = it.getAttribute('data-flowact');
    if(a === 'highlight') return openFlowHighlightSub(it);
    if(a === 'replay') return openFlowReplaySub(it);
    if(a === 'view' || a === 'sslproxy' || a === 'gateway' || a === 'rewrite' ||
       a === 'copy' || a === 'select' || a === 'export' || a === 'addto') return openFlowSub(a, it);
  },
  close: function(){ var s = document.getElementById('flowSub'); if(s){ s.classList.remove('show'); s.dataset.sub = ''; } }
});
// —— 注册：列名菜单 ——
SUBHOVER.reg({
  root: 'colMenu', sub: 'colSub', sel: '[data-group]',
  open: function(it){ openGroupSub(it.getAttribute('data-group'), it); },
  close: function(){ var s = document.getElementById('colSub'); if(s) s.classList.remove('show'); colSubGroup = ''; }
});
// —— 注册：详情菜单「自定义选项卡」——
SUBHOVER.reg({
  root: 'detMenu', sub: 'detMenuSub', sel: '[data-det-act="sub"]',
  open: function(it){ var s = document.getElementById('detMenuSub'); if(!s) return; s.classList.add('show'); ctxSubPlace(s, it, -2); },
  close: function(){ var s = document.getElementById('detMenuSub'); if(s) s.classList.remove('show'); }
});
// —— 注册：重写（列表行 + 顶栏右键共用 #rwMenu）「移动到」——
SUBHOVER.reg({
  root: 'rwMenu', sub: 'rwMenuSub', sel: '.mi[data-m="move"]',
  open: function(it){ rwMoveMenu(it); },
  close: function(){ hideRwMenuSub(); }
});
// 关闭即淡出：三张动态建的二级菜单原先直接 remove()（入场有、退场无），2026-12-05 改走 QMOTION.leaveAndRemove ——
// id 立刻让出（下一次 getElementById 拿不到它，重建逻辑不变），元素播完退场过渡再移除。
// 兼容写法与 rules_breakpoint.js / rules_gateway_qr.js 里现有的关闭路径一致（没有 QMOTION 时直接 remove）。
function subFadeRemove(s){ if(!s) return; if(window.QMOTION) QMOTION.leaveAndRemove(s, 'menu'); else s.remove(); }
// —— 注册：断点列表「移动到」——
SUBHOVER.reg({
  root: 'bpMenu', sub: 'bpMenuSub', sel: '.mi[data-m="move"]',
  open: function(it){ bpMoveMenu(it); },
  close: function(){ subFadeRemove(document.getElementById('bpMenuSub')); }
});
// —— 注册：网关列表「移动到」——
SUBHOVER.reg({
  root: 'gwMenu', sub: 'gwMenuSub', sel: '.item[data-c="move"]',
  open: function(){ showGwMoveMenu(); },
  close: function(){ subFadeRemove(document.getElementById('gwMenuSub')); }
});
// —— 注册：系统代理「代理规则」——
SUBHOVER.reg({
  root: 'sysProxyMenu', sub: 'sysProxySub', sel: '#spRuleItem',
  open: function(it){ var s = document.getElementById('sysProxySub'); if(!s) return; s.classList.add('show'); ctxSubPlace(s, it, -2); },
  close: function(){ var s = document.getElementById('sysProxySub'); if(s) s.classList.remove('show'); }
});
// —— 注册：顶栏菜单（.md-item.has-sub；子菜单 #menuSub 用 hidden 属性）——
// ：九组二级菜单里最后一套自写的 mouseenter/mouseleave 也并到这里。
SUBHOVER.reg({
  root: 'menuDrop', sub: 'menuSub', sel: '.md-item.has-sub',
  extraEls: ['menuSub3'],
  open: function(it){ if(window.__menuBarSub) window.__menuBarSub.open(it); },
  close: function(){ if(window.__menuBarSub) window.__menuBarSub.close(); }
});
// —— 注册：文件夹组（重写/断点**顶栏右键**里的「规则N: 文件夹」）——
// root:'*' = 任意打开的菜单 ⇒ 以后哪张菜单再加文件夹类二级项（带 data-gsub / data-bpgsub）
// 也自动沿用悬停，不需要再登记一次。置灰项（总开关关闭）由驱动统一跳过（.dis/.disabled）。
// 注意 bpCtxFolderSub 是**切换**语义（再点同一夹 = 收起），悬停这里必须先判「是否已展开同一夹」。
SUBHOVER.reg({
  root: '*',
  sel: '.mi[data-gsub],.mi[data-bpgsub],.item[data-gsub],.item[data-bpgsub]',
  openMs: SUBHOVER_CFG.folderOpenMs,
  sub: function(it){
    return document.getElementById(it.hasAttribute('data-gsub') ? 'rwMenuSub' : 'bpCtxSub');
  },
  open: function(it){
    if(it.hasAttribute('data-gsub')){ rwFolderSubMenu(it.getAttribute('data-gsub') || '', it); return; }
    var f = it.getAttribute('data-bpgsub') || '';
    var old = document.getElementById('bpCtxSub');
    if(old && old.getAttribute('data-folder') === f) return;
    bpCtxFolderSub(it);
  },
  close: function(it){
    if(it && it.hasAttribute('data-bpgsub')){ subFadeRemove(document.getElementById('bpCtxSub')); return; }
    hideRwMenuSub();
  }
});
// —— 注册：拦截器列表「移动到」——
SUBHOVER.reg({
  root: 'itcMenu', sub: 'itcMenuSub', sel: '.mi[data-act="move"]',
  open: function(it){ itcMoveSubShow(it); },
  close: function(){ itcMoveSubHide(); }
});
SUBHOVER.boot();
