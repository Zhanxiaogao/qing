/* ================= QLIST：列表共享层 =================
   全站列表统一共享层。
   列宽 / 拖拽 / 持久化 / 截断浮层 / 空态，全部走这里；任何列表不许再自己写一套。
   用法：
     <table class="qlist-table" data-qlist="thRows">
     QLIST.attach(table, { id:'thRows', cols:[{key,label,role,width,flex}] })
   role: mark(勾选/状态点) | key(名称) | text(长文本) | short(短值) | time(时间)
====================================================================== */
var QLIST = (function(){
  var PAD = 24, GAP = 8, MIN_ABS = 34, MAX_W = 900, ABS_MAX = 4000;
  var FONT = '400 13px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "PingFang SC", "Microsoft YaHei", sans-serif';
  var _ctx = null;
  try { _ctx = document.createElement('canvas').getContext('2d'); if(_ctx) _ctx.font = FONT; } catch(e){}
  var _mcache = Object.create(null);
  var _tables = [];
  var _srvTables = null, _pushTimer = 0, _pushBuf = {};
  var _kbBound = false;

  function measure(label){
    var s = String(label == null ? '' : label);
    if(!s) return 0;
    if(_mcache[s] != null) return _mcache[s];
    var w = _ctx ? Math.ceil(_ctx.measureText(s).width) : s.length * 13;
    _mcache[s] = w;
    return w;
  }
  function minWidth(col){
    if(col.role === 'mark' || !col.label) return Math.max(MIN_ABS, Math.round(+col.width || 0));
    return Math.max(MIN_ABS, measure(col.label) + PAD + GAP);
  }
  // setFont：界面字体变化后跟随测量字体并作废量宽缓存。
  // 缓存按「文本→px」存，字体变了必须清空，否则列宽用的是旧字体量出的宽；
  // 已挂接的表按新字体重算「列名实测宽」下限并重排（用户拖过的列宽持久化值不动，
  // 只影响 minWidth 的地板与未手动调过的默认宽）。
  function setFont(stack){
    FONT = '400 13px ' + String(stack || '-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif');
    if(_ctx) _ctx.font = FONT;
    _mcache = Object.create(null);
    _tables.forEach(function(entry){
      if(!entry || !entry.cols) return;
      entry.cols.forEach(function(c){ c._min = minWidth(c); });
      if(entry.table && entry.table.isConnected) apply(entry);
    });
  }
  function storeKey(id){ return 'qing.qlist.' + id; }
  function getMeta(id){ return (typeof QLIST_META !== 'undefined' && QLIST_META[id]) || {}; }
  function isLeftPin(c){ return c && (c.pinned === 'left' || c.pinned === true); }
  function isRightPin(c){ return c && c.pinned === 'right'; }
  function isPinned(c){ return isLeftPin(c) || isRightPin(c); }
  function canResize(c){ return !!(c && !isLeftPin(c) && c.role !== 'mark'); }

  function srvState(id){
    return (_srvTables && _srvTables[id]) ? _srvTables[id] : null;
  }
  function serializeState(entry){
    var widths = {};
    if(entry._userResized){
      entry.cols.forEach(function(c){
        widths[c.key] = Math.round(+c._w || 0) || Math.round(+c.width || 0) || 120;
      });
    }
    var vis = [];
    orderedCols(entry).forEach(function(c){
      if(entry.visible.has(c.key) || isPinned(c)) vis.push(c.key);
    });
    var doc = {
      widths: widths,
      order: entry.order.slice(),
      visible: vis
    };
    if(entry.sort && entry.sort.key && (entry.sort.dir === 'asc' || entry.sort.dir === 'desc')){
      doc.sort = { key: entry.sort.key, dir: entry.sort.dir };
    }
    return doc;
  }
  function pushState(entry){
    var id = entry.id;
    if(!id) return;
    var doc = serializeState(entry);
    if(!_srvTables) _srvTables = {};
    _srvTables[id] = JSON.parse(JSON.stringify(doc));
    _pushBuf[id] = doc;
    if(_pushTimer) clearTimeout(_pushTimer);
    _pushTimer = setTimeout(function(){
      var body = { tables: _pushBuf };
      _pushBuf = {}; _pushTimer = 0;
      try{
        fetch(CORE + '/api/listui', {
          method:'PUT',
          headers:{ 'Content-Type':'application/json' },
          body: JSON.stringify(body)
        });
      }catch(e){}
    }, 350);
  }
  function saveState(entry){
    if(!entry || !entry.id) return;
    var doc = serializeState(entry);
    try{
      localStorage.setItem(storeKey(entry.id), JSON.stringify(Object.assign({ v:3, userResized: !!entry._userResized }, doc)));
    }catch(e){}
    pushState(entry);
  }
  function widthsDifferFromSpec(widths, cols){
    if(!widths || typeof widths !== 'object') return false;
    for(var i = 0; i < cols.length; i++){
      var c = cols[i];
      if(isPinned(c) || c.role === 'mark') continue;
      var w = widths[c.key];
      if(typeof w === 'number' && w > 0 && Math.abs(Math.round(w) - Math.round(+c.width || 120)) > 2) return true;
    }
    return false;
  }
  function loadRawState(id, cols){
    var local = null;
    try{ local = JSON.parse(localStorage.getItem(storeKey(id)) || 'null'); }catch(e){}
    var srv = srvState(id);
    if(srv && typeof srv === 'object'){
      var wSrv = (srv.widths && typeof srv.widths === 'object') ? srv.widths : ((local && local.widths) || {});
      var urSrv = (local && typeof local.userResized === 'boolean') ? local.userResized : widthsDifferFromSpec(wSrv, cols);
      return {
        widths: wSrv,
        userResized: urSrv,
        order: Array.isArray(srv.order) ? srv.order : ((local && Array.isArray(local.order)) ? local.order : []),
        visible: Array.isArray(srv.visible) && srv.visible.length ? srv.visible : ((local && Array.isArray(local.visible) && local.visible.length) ? local.visible : null),
        sort: (srv.sort && srv.sort.key) ? srv.sort : ((local && local.sort && local.sort.key) ? local.sort : null)
      };
    }
    if(local && typeof local === 'object' && (local.widths || local.order || local.visible || local.sort)){
      var urLoc = (typeof local.userResized === 'boolean') ? local.userResized : widthsDifferFromSpec(local.widths, cols);
      return {
        widths: local.widths || {},
        userResized: urLoc,
        order: Array.isArray(local.order) ? local.order : [],
        visible: Array.isArray(local.visible) && local.visible.length ? local.visible : null,
        sort: (local.sort && local.sort.key) ? local.sort : null
      };
    }
    try{
      var old = JSON.parse(localStorage.getItem('qing.colw.' + id) || 'null');
      if(Array.isArray(old) && old.length === cols.length){
        var w = {};
        cols.forEach(function(c, i){ if(old[i] > 0) w[c.key] = old[i]; });
        var urOld = widthsDifferFromSpec(w, cols);
        try{ localStorage.setItem(storeKey(id), JSON.stringify({ v:3, userResized:urOld, widths:w, order:[], visible:[] })); }catch(e){}
        return { widths:w, userResized:urOld, order:[], visible:null, sort:null };
      }
    }catch(e){}
    return null;
  }

  function orderedCols(entry){
    var left = [], mid = [], right = [];
    entry.cols.forEach(function(c){
      if(isLeftPin(c)) left.push(c);
      else if(isRightPin(c)) right.push(c);
      else mid.push(c);
    });
    if(entry.order && entry.order.length){
      var ord = entry.order;
      var origIdx = {};
      entry.cols.forEach(function(c, idx){ origIdx[c.key] = idx; });
      mid.sort(function(a, b){
        var ia = ord.indexOf(a.key), ib = ord.indexOf(b.key);
        var pa = ia >= 0 ? ia : 10000 + origIdx[a.key];
        var pb = ib >= 0 ? ib : 10000 + origIdx[b.key];
        return pa - pb;
      });
    }
    return left.concat(mid).concat(right);
  }
  function visibleCols(entry){
    return orderedCols(entry).filter(function(c){
      return isPinned(c) || entry.visible.has(c.key);
    });
  }
  function thLabelText(th){
    if(!th) return '';
    var txt = '';
    for(var i = 0; i < th.childNodes.length; i++){
      var n = th.childNodes[i];
      if(n.nodeType === 3) txt += n.nodeValue;
      else if(n.nodeType === 1 && !n.classList.contains('qlist-resizer') && !n.classList.contains('qlist-sort-arrow')) txt += n.textContent;
    }
    return txt.trim();
  }
  function ensureThMap(entry){
    var table = entry.table;
    var tr = table.querySelector('thead tr');
    if(!tr) return null;
    var ths = Array.prototype.slice.call(tr.children).filter(function(th){ return !th.classList.contains('qlist-filler'); });
    var map = Object.create(null);
    var already = ths.length > 0 && ths.every(function(th){ return !!th.dataset.qcol; });
    if(already){
      ths.forEach(function(th){ map[th.dataset.qcol] = th; });
      entry.cols.forEach(function(c){
        var th = map[c.key];
        if(th){
          var live = thLabelText(th);
          if(live) { c.label = live; c._min = minWidth(c); }
        }
      });
      return map;
    }
    entry.cols.forEach(function(c, i){
      var th = ths[i];
      if(!th) return;
      th.dataset.qcol = c.key;
      var live = thLabelText(th);
      if(live){ c.label = live; c._min = minWidth(c); }
      map[c.key] = th;
    });
    return map;
  }

  // 表头尾随填充列：位置必须与表体一致（有右锁定列时插在它前面），
  // 否则最后几列的表头与表体会错位一格。
  function ensureHeaderFiller(entry){
    var tr = entry.table.querySelector('thead tr');
    if(!tr) return null;
    var filler = tr.querySelector('th.qlist-filler');
    if(!filler){
      filler = document.createElement('th');
      filler.className = 'qlist-filler';
      filler.setAttribute('aria-hidden', 'true');
    }
    var firstPin = null;
    var kids = tr.children;
    for(var i = 0; i < kids.length; i++){
      if(kids[i] !== filler && kids[i].classList.contains('qlist-pin-right')){ firstPin = kids[i]; break; }
    }
    // 已在正确位置就不要重插：appendChild/insertBefore 即使位置不变也会产生
    // 一条 childList 变更，syncRows 的观察者会因此自激。
    if(firstPin){
      if(filler.parentNode !== tr || filler.nextElementSibling !== firstPin) tr.insertBefore(filler, firstPin);
    } else if(filler.parentNode !== tr || tr.lastElementChild !== filler){
      tr.appendChild(filler);
    }
    return filler;
  }
  // 行尾填充格定位：贴在第一个右锁定列之前，没有右锁定列就放行末。
  // 位置已正确时绝不碰 DOM —— 重复 append/insert 即使结果相同也会产生
  // childList 变更，让 syncRows 的观察者反复回调。
  function placeRowFiller(tr, filler){
    var firstPin = null;
    var kids = tr.children;
    for(var i = 0; i < kids.length; i++){
      if(kids[i] !== filler && kids[i].classList.contains('qlist-pin-right')){ firstPin = kids[i]; break; }
    }
    if(firstPin){
      if(filler.parentNode !== tr || filler.nextElementSibling !== firstPin) tr.insertBefore(filler, firstPin);
    } else if(filler.parentNode !== tr || tr.lastElementChild !== filler){
      tr.appendChild(filler);
    }
  }
  function getScrollWrap(entry){
    if(!entry || !entry.table) return null;
    return entry.table.closest('.qlist-wrap,.bpbody,.rp-wrap,.qlist-dlg-wrap,.bpdlg-b') || entry.table.parentElement;
  }
  function updateRightShadow(entry){
    if(!entry || !entry.table) return;
    var hasRightPin = entry.cols.some(function(c){ return isRightPin(c); });
    if(!hasRightPin){ entry.table.classList.remove('qlist-rshadow'); return; }
    var wrap = getScrollWrap(entry);
    if(!wrap){ entry.table.classList.remove('qlist-rshadow'); return; }
    var remain = wrap.scrollWidth - wrap.clientWidth - wrap.scrollLeft;
    entry.table.classList.toggle('qlist-rshadow', remain > 1);
  }
  function ensureWrapWatchers(entry){
    var wrap = getScrollWrap(entry);
    if(!wrap || entry._wrapWatched === wrap) return;
    entry._wrapWatched = wrap;
    wrap.addEventListener('scroll', function(){ updateRightShadow(entry); }, { passive:true });
    if(typeof ResizeObserver === 'function'){
      if(entry._ro){ try{ entry._ro.disconnect(); }catch(e){} }
      entry._ro = new ResizeObserver(function(){
        var w = wrap.clientWidth || 0;
        if(w > 0 && !entry._userResized && entry._autoFitLevel < 2){
          autoFitInitialWidths(entry, false);
        }
        writeColWidths(entry);
        updateRightShadow(entry);
      });
      entry._ro.observe(wrap);
    }
  }
  // 实测右侧操作列（pinned:'right'）所有行里按钮/内容的真实需求宽，确保按钮永不被单元格裁切
  function measurePinRightWidth(entry, col){
    var base = col.label ? (measure(col.label) + 16 + 8) : 44;
    var tbody = entry.table.tBodies && entry.table.tBodies[0];
    if(!tbody) return Math.max(base, Math.round(+col.width || 0));
    var tds = tbody.querySelectorAll('td[data-qcol="' + CSS.escape(col.key) + '"]');
    if(!tds.length) return Math.max(base, Math.round(+col.width || 0));
    var maxW = 0, hasInteractive = false;
    var limit = Math.min(tds.length, 60);
    for(var i = 0; i < limit; i++){
      var td = tds[i];
      var ctrls = td.querySelectorAll('button,a,input,select');
      if(ctrls.length){
        hasInteractive = true;
        var sum = 0;
        for(var j = 0; j < ctrls.length; j++){
          var el = ctrls[j];
          var ew = Math.ceil(Math.max(el.offsetWidth || 0, el.scrollWidth || 0, el.getBoundingClientRect ? el.getBoundingClientRect().width : 0));
          if(ew <= 0){
            var txt = String(el.textContent || '').trim();
            ew = measure(txt) + 26;
          }
          sum += ew;
        }
        if(ctrls.length > 1) sum += (ctrls.length - 1) * 6;
        if(sum + 16 + 8 > maxW) maxW = sum + 16 + 8;
      } else {
        var t = String(td.textContent || '').trim();
        if(t){
          var tw = measure(t) + 16 + 8;
          if(tw > maxW) maxW = tw;
        }
      }
    }
    if(hasInteractive) return Math.max(base, maxW);
    return maxW > 0 ? Math.max(base, maxW) : Math.max(base, 44);
  }
  function measureContentColIdeal(entry, col, rows){
    var floor = col._min || minWidth(col);
    if(!rows || !rows.length) return Math.max(floor, Math.round(+col.width || 120));
    var maxW = floor;
    var limit = Math.min(rows.length, 80);
    for(var i = 0; i < limit; i++){
      var td = rows[i].querySelector('td[data-qcol="' + CSS.escape(col.key) + '"]');
      if(!td) continue;
      var txt = String(td.textContent || '').replace(/\s+/g, ' ').trim();
      var extra = 0;
      if(td.querySelector('.qlist-badge')) extra += 22;
      if(td.querySelector('svg')) extra += 20;
      if(td.querySelector('input')) extra += 24;
      var cw = measure(txt) + PAD + 12 + extra;
      if(cw > maxW) maxW = cw;
    }
    var cap = col.role === 'text' ? 420 : (col.role === 'key' ? 280 : 220);
    return Math.min(Math.max(floor, cap), maxW);
  }
  function writeColWidths(entry){
    var table = entry.table;
    var vis = visibleCols(entry);
    var beforePin = [], afterPin = [];
    vis.forEach(function(c){ (isRightPin(c) ? afterPin : beforePin).push(c); });
    var cg = table.querySelector('colgroup');
    if(!cg){ cg = document.createElement('colgroup'); table.insertBefore(cg, table.firstChild); }
    while(cg.firstChild) cg.removeChild(cg.firstChild);
    var total = 0;
    // col 的顺序必须与 th / td 一致：[普通列..., 填充列, 右锁定列...]
    function addCol(c){
      var w = Math.round(+c._w || 0) || Math.round(+c.width || 0) || 120;
      if(c._min && w < c._min) w = c._min;
      if(w > ABS_MAX) w = ABS_MAX;
      c._w = w;
      total += w;
      var col = document.createElement('col');
      col.style.width = w + 'px';
      cg.appendChild(col);
    }
    beforePin.forEach(addCol);
    var fillerCol = document.createElement('col');
    fillerCol.className = 'qlist-filler';
    cg.appendChild(fillerCol);
    afterPin.forEach(addCol);
    var wrap = getScrollWrap(entry);
    var wrapW = wrap ? Math.floor(wrap.clientWidth || 0) : 0;
    var fillerW = (wrapW > 0 && total < wrapW) ? (wrapW - total) : 0;
    fillerCol.style.width = fillerW + 'px';
    ensureHeaderFiller(entry);
    table.classList.toggle('qlist-has-filler', fillerW > 0);
    table.style.width = (total + fillerW) + 'px';
    table.style.minWidth = '0';
    updateRightShadow(entry);
  }
  // 首载按当前内容 + 当前进入时的窗口宽自动算出合理列宽并平齐窗口：
  // - 列内容较少时，多余宽度按 text > key > short 分配，精准平齐窗口宽（无留白无横滚）；
  // - 列内容略超时，仅在列名底线之上收缩长文本列以平齐窗口，按钮列与列名绝不裁切；
  // - 列名过多（连保底宽都超窗口）时，按合理内容宽自然展开出横向滚动，右侧操作列仍 sticky 吸顶常驻。
  function autoFitInitialWidths(entry, force){
    if(!entry || !entry.table) return false;
    if(!force && entry._userResized) return false;
    var wrap = getScrollWrap(entry);
    var wrapW = wrap ? Math.floor(wrap.clientWidth || 0) : 0;
    if(wrapW <= 0) return false;
    var tbody = entry.table.tBodies && entry.table.tBodies[0];
    var rows = tbody ? Array.prototype.slice.call(tbody.children).filter(function(tr){ return tr.tagName === 'TR'; }) : [];
    var targetLevel = rows.length > 0 ? 2 : 1;
    if(!force && entry._autoFitLevel >= targetLevel) return false;

    var vis = visibleCols(entry);
    if(!vis.length) return false;
    var floors = [], ideals = [];
    vis.forEach(function(c){
      if(isLeftPin(c)){
        var lw = Math.max(MIN_ABS, Math.round(+c.width || 34));
        c._min = lw;
        floors.push(lw); ideals.push(lw);
      } else if(isRightPin(c)){
        var rw = measurePinRightWidth(entry, c);
        c._min = Math.max(MIN_ABS, rw);
        floors.push(c._min); ideals.push(c._min);
      } else if(c.role === 'mark'){
        var mw = Math.max(c._min || MIN_ABS, Math.round(+c.width || 52));
        c._min = mw;
        floors.push(mw); ideals.push(mw);
      } else {
        var fl = c._min || minWidth(c);
        floors.push(fl);
        ideals.push(measureContentColIdeal(entry, c, rows));
      }
    });

    var sumFloor = floors.reduce(function(a, b){ return a + b; }, 0);
    var sumIdeal = ideals.reduce(function(a, b){ return a + b; }, 0);
    var finalW = ideals.slice();

    if(sumIdeal <= wrapW){
      // 窗口够宽：富余空间优先给 text / key 列，使表格精准平齐窗口
      var extra = wrapW - sumIdeal;
      var growIdx = [];
      vis.forEach(function(c, i){
        if(!isPinned(c) && c.role !== 'mark'){
          var wt = c.role === 'text' ? 3 : (c.role === 'key' ? 2 : 1);
          growIdx.push({ i:i, wt:wt });
        }
      });
      var sumWt = growIdx.reduce(function(s, x){ return s + x.wt; }, 0);
      if(sumWt > 0 && extra > 0){
        var used = 0;
        growIdx.forEach(function(x, idx){
          var add = (idx === growIdx.length - 1) ? (extra - used) : Math.floor(extra * x.wt / sumWt);
          finalW[x.i] += add;
          used += add;
        });
      }
    } else if(sumFloor <= wrapW){
      // 内容略超窗口宽：在底线之上按可压缩余量收缩，平齐窗口且绝不截断列名与按钮
      var over = sumIdeal - wrapW;
      var slacks = [];
      vis.forEach(function(c, i){
        if(!isPinned(c) && c.role !== 'mark' && finalW[i] > floors[i]){
          var wt = c.role === 'text' ? 2 : 1;
          slacks.push({ i:i, slack: finalW[i] - floors[i], wt: wt });
        }
      });
      var guard = 0;
      while(over > 0 && slacks.length && guard++ < 8){
        var totWt = slacks.reduce(function(s, x){ return s + x.slack * x.wt; }, 0);
        if(totWt <= 0) break;
        var reduced = 0;
        slacks.forEach(function(x){
          var cut = Math.min(x.slack, Math.ceil(over * (x.slack * x.wt) / totWt));
          if(cut > over - reduced) cut = over - reduced;
          finalW[x.i] -= cut;
          x.slack -= cut;
          reduced += cut;
        });
        over -= reduced;
        slacks = slacks.filter(function(x){ return x.slack > 0; });
        if(reduced <= 0) break;
      }
    }
    // 若 sumFloor > wrapW（列实在过多）：保留合理内容宽 finalW = ideals，允许横向滚动，右侧按钮列 sticky 常驻

    vis.forEach(function(c, i){ c._w = Math.max(floors[i], Math.round(finalW[i])); });
    entry._autoFitLevel = targetLevel;
    writeColWidths(entry);
    return true;
  }

  function apply(entry){
    var table = entry.table;
    if(!table) return;
    ensureWrapWatchers(entry);
    var thMap = ensureThMap(entry);
    var theadTr = table.querySelector('thead tr');
    var ord = orderedCols(entry);
    var vis = visibleCols(entry);
    var visSet = new Set(vis.map(function(c){ return c.key; }));

    // 1) 重排 thead th 并控制显隐（保留原 th 节点以保住内部复选框/id）
    if(theadTr && thMap){
      ord.forEach(function(c){
        var th = thMap[c.key];
        if(!th) return;
        theadTr.appendChild(th);
        th.style.display = visSet.has(c.key) ? '' : 'none';
        th.classList.toggle('qlist-pin-right', isRightPin(c));
      });
    }

    // 2) 重建 colgroup（只给可见列，严格固定 px）
    writeColWidths(entry);

    // 3) 绑定表头交互（列宽拖拽 / 列序拖拽 / 点击排序 / 右键菜单）
    bindHeaders(entry, ord, thMap);
    // 4) 同步表体列序、显隐、排序与选中态（内部会按需触发首载平齐与按钮列实测保底）
    syncRows(entry);
  }

  function sortCellVal(td, col){
    var txt = td ? String(td.textContent || '').trim() : '';
    if(col && col.sortType === 'num'){
      var m = txt.match(/-?\d+(\.\d+)?/);
      return m ? parseFloat(m[0]) : Number.POSITIVE_INFINITY;
    }
    return txt;
  }

  function syncRows(entry){
    if(!entry || !entry.table) return;
    var tbody = entry.table.tBodies && entry.table.tBodies[0];
    if(!tbody) return;
    if(entry._syncing) return;
    entry._syncing = true;
    try{
      var spec = entry.cols;
      var ord = orderedCols(entry);
      var visSet = new Set(visibleCols(entry).map(function(c){ return c.key; }));
      var trs = Array.prototype.slice.call(tbody.children);
      var origCounter = 0;
      trs.forEach(function(tr){
        if(tr.tagName !== 'TR') return;
        if(tr._qOrigIdx === undefined) tr._qOrigIdx = origCounter++;
        var filler = null;
        var tds = [];
        Array.prototype.slice.call(tr.children).forEach(function(td){
          if(td.classList.contains('qlist-filler')){ if(!filler) filler = td; return; }
          tds.push(td);
        });
        if(!tds.length) return;
        var hasColspan = tds.some(function(td){ return (td.colSpan || 1) > 1; });
        if(hasColspan) return;   // 空态 / 占位行只跨真实列，不补填充格
        if(tds.length === spec.length && !tds[0].dataset.qcol){
          for(var i = 0; i < spec.length; i++) tds[i].dataset.qcol = spec[i].key;
        }
        var map = Object.create(null);
        for(var j = 0; j < tds.length; j++){
          var k = tds[j].dataset.qcol;
          if(k) map[k] = tds[j];
        }
        var orderedTds = [];
        for(var m = 0; m < ord.length; m++){
          var td = map[ord[m].key];
          if(td) orderedTds.push(td);
        }
        // 只比「已知列之间的相对顺序」，把填充格排除在外：它会在下面重新定位，
        // 若把它算进位置比较，每轮都会判成「顺序不对」而反复重排。
        var curOrder = tds.filter(function(x){ return x.dataset.qcol && map[x.dataset.qcol]; });
        var needMove = curOrder.length !== orderedTds.length;
        if(!needMove){
          for(var q = 0; q < orderedTds.length; q++){
            if(curOrder[q] !== orderedTds[q]){ needMove = true; break; }
          }
        }
        if(needMove){
          orderedTds.forEach(function(td){ tr.appendChild(td); });
        }
        for(var m2 = 0; m2 < ord.length; m2++){
          var td2 = map[ord[m2].key];
          if(td2){
            var wantDisp = visSet.has(ord[m2].key) ? '' : 'none';
            if(td2.style.display !== wantDisp) td2.style.display = wantDisp;
            td2.classList.toggle('qlist-pin-right', isRightPin(ord[m2]));
          }
        }
        if(!filler){
          filler = document.createElement('td');
          filler.className = 'qlist-filler';
          filler.setAttribute('aria-hidden', 'true');
        }
        placeRowFiller(tr, filler);
      });

      // 表头排序（仅开放排序的 6 张扁平表）
      var meta = getMeta(entry.id);
      if(meta.sortable && trs.length > 1){
        var sortKey = entry.sort && entry.sort.key;
        var sortDir = entry.sort && entry.sort.dir;
        var sortableRows = trs.filter(function(tr){ return tr.tagName === 'TR' && !tr.classList.contains('folder'); });
        if(sortableRows.length === trs.length){
          if(sortKey && (sortDir === 'asc' || sortDir === 'desc')){
            var sortCol = spec.find(function(c){ return c.key === sortKey; });
            var dirMul = sortDir === 'asc' ? 1 : -1;
            var sorted = sortableRows.slice().sort(function(a, b){
              var ta = a.querySelector('td[data-qcol="' + CSS.escape(sortKey) + '"]');
              var tb = b.querySelector('td[data-qcol="' + CSS.escape(sortKey) + '"]');
              var va = sortCellVal(ta, sortCol), vb = sortCellVal(tb, sortCol);
              var cmp = 0;
              if(typeof va === 'number' && typeof vb === 'number') cmp = va - vb;
              else cmp = String(va).localeCompare(String(vb), 'zh-CN', { numeric:true, sensitivity:'base' });
              return cmp !== 0 ? (cmp * dirMul) : ((a._qOrigIdx || 0) - (b._qOrigIdx || 0));
            });
            var diff = false;
            for(var s = 0; s < sorted.length; s++){ if(tbody.children[s] !== sorted[s]){ diff = true; break; } }
            if(diff) sorted.forEach(function(tr){ tbody.appendChild(tr); });
            entry._wasSorted = true;
          } else if(entry._wasSorted){
            var restored = sortableRows.slice().sort(function(a, b){ return (a._qOrigIdx || 0) - (b._qOrigIdx || 0); });
            restored.forEach(function(tr){ tbody.appendChild(tr); });
            entry._wasSorted = false;
          }
        }
      }

      // 恢复托管行选中态（如业务重绘 tbody 后保持高亮）
      if(entry._rowCtrl && entry._rowCtrl.paint){
        entry._rowCtrl.paint();
      }
      // 按钮列实测保底（即使已手动拖过其他列，也要保证右锁定操作按钮永不被裁）
      var rightCol = entry.cols.find(function(c){ return isRightPin(c); });
      if(rightCol){
        var needBtnW = measurePinRightWidth(entry, rightCol);
        if(needBtnW > (rightCol._min || 0)) rightCol._min = needBtnW;
        if(!entry._userResized || (rightCol._w || 0) < rightCol._min){
          if((rightCol._w || 0) < rightCol._min){
            rightCol._w = rightCol._min;
            writeColWidths(entry);
          }
        }
      }
      // 未手动拖过列宽时，按当前数据内容 + 进入时的窗口宽自动计算并平齐
      if(!entry._userResized && entry._autoFitLevel < (trs.length > 0 ? 2 : 1)){
        autoFitInitialWidths(entry, false);
      } else {
        updateRightShadow(entry);
      }
    }finally{
      entry._syncing = false;
    }
  }

  function ensureObserver(entry){
    var tbody = entry.table.tBodies && entry.table.tBodies[0];
    if(!tbody || entry._obsTarget === tbody) return;
    if(entry._obs){ try{ entry._obs.disconnect(); }catch(e){} }
    entry._obsTarget = tbody;
    entry._obs = new MutationObserver(function(){
      if(!entry._syncing) syncRows(entry);
    });
    entry._obs.observe(tbody, { childList: true });
  }

  function bindHeaders(entry, ord, thMap){
    if(!thMap) return;
    var meta = getMeta(entry.id);
    var table = entry.table;
    var clearDrop = function(){
      table.querySelectorAll('thead th').forEach(function(x){
        x.classList.remove('col-drop-left', 'col-drop-right');
      });
    };

    ord.forEach(function(c){
      var th = thMap[c.key];
      if(!th) return;

      // 1) 右键菜单（全列均绑，含列显隐 / 重置本列宽度 / 重置全部）
      th.oncontextmenu = function(e){ openColMenu(e, entry, c); };

      // 2) 列宽拖拽柄（末列也给柄；左固定勾选列与 mark 列不给）
      var oldH = th.querySelector('.qlist-resizer');
      if(canResize(c)){
        var h = oldH;
        if(!h){
          h = document.createElement('span');
          h.className = 'qlist-resizer';
          h.setAttribute('data-tip', t('qlist.drag_resize'));
          th.appendChild(h);
        }
        h.onmousedown = function(e){ startResize(e, entry, c, th); };
      } else if(oldH){
        oldH.remove();
      }

      // 3) 表头点击排序（仅开放排序的表 + 非固定列）
      var canSort = !!(meta.sortable && !isPinned(c) && c.role !== 'mark' && c.label);
      th.classList.toggle('qlist-sortable', canSort);
      var arrowEl = th.querySelector('.qlist-sort-arrow');
      if(canSort && entry.sort && entry.sort.key === c.key && (entry.sort.dir === 'asc' || entry.sort.dir === 'desc')){
        if(!arrowEl){
          arrowEl = document.createElement('span');
          arrowEl.className = 'qlist-sort-arrow';
          var resEl = th.querySelector('.qlist-resizer');
          if(resEl) th.insertBefore(arrowEl, resEl);
          else th.appendChild(arrowEl);
        }
        arrowEl.textContent = entry.sort.dir === 'asc' ? '↑' : '↓';
      } else if(arrowEl){
        arrowEl.remove();
      }
      th.onclick = canSort ? function(e){
        if(e.target && e.target.closest && e.target.closest('.qlist-resizer')) return;
        toggleSort(entry, c);
      } : null;

      // 4) 表头拖拽换列序（非固定列可拖，2px 落点插入线）
      var movable = !isPinned(c);
      if(movable){
        th.setAttribute('draggable', 'true');
        th.setAttribute('data-qdrag', 'col');
        th.ondragstart = function(e){
          if(e.target && e.target.classList && e.target.classList.contains('qlist-resizer')){ e.preventDefault(); return; }
          entry._dragKey = c.key;
          th.classList.add('col-dragging');
          try{ e.dataTransfer.setData('text/plain', c.key); e.dataTransfer.effectAllowed = 'move'; }catch(err){}
        };
        th.ondragend = function(){
          th.classList.remove('col-dragging');
          clearDrop();
          entry._dragKey = null;
        };
        th.ondragover = function(e){
          if(!entry._dragKey || entry._dragKey === c.key) return;
          e.preventDefault();
          try{ e.dataTransfer.dropEffect = 'move'; }catch(err){}
          var r = th.getBoundingClientRect();
          entry._dropAfter = (e.clientX - r.left) >= (r.width / 2);
          clearDrop();
          th.classList.add(entry._dropAfter ? 'col-drop-right' : 'col-drop-left');
        };
        th.ondragleave = function(){
          th.classList.remove('col-drop-left', 'col-drop-right');
        };
        th.ondrop = function(e){
          e.preventDefault();
          var src = entry._dragKey, dst = c.key;
          var r = th.getBoundingClientRect();
          var after = (r.width > 0) ? ((e.clientX - r.left) >= (r.width / 2)) : !!entry._dropAfter;
          clearDrop();
          entry._dragKey = null;
          if(!src || !dst || src === dst) return;
          reorderCol(entry, src, dst, after);
        };
      } else {
        th.removeAttribute('draggable');
        th.removeAttribute('data-qdrag');
        th.ondragstart = th.ondragend = th.ondragover = th.ondragleave = th.ondrop = null;
      }
    });
  }

  function reorderCol(entry, src, dst, placeAfter){
    var mid = orderedCols(entry).filter(function(c){ return !isPinned(c); }).map(function(c){ return c.key; });
    var si = mid.indexOf(src), di = mid.indexOf(dst);
    if(si < 0 || di < 0) return;
    var item = mid.splice(si, 1)[0];
    var ti = mid.indexOf(dst);
    mid.splice(placeAfter ? ti + 1 : ti, 0, item);
    entry.order = mid;
    apply(entry);
    saveState(entry);
    if(typeof toast === 'function') toast(t('qlist.order_saved'));
  }

  function toggleSort(entry, col){
    var cur = entry.sort || { key:'', dir:'' };
    var next;
    if(cur.key !== col.key){
      next = { key: col.key, dir: 'asc' };
    } else if(cur.dir === 'asc'){
      next = { key: col.key, dir: 'desc' };
    } else {
      next = { key: '', dir: '' };
    }
    entry.sort = next;
    apply(entry);
    saveState(entry);
    if(typeof toast === 'function'){
      if(!next.key) toast(t('qlist.order_reset'));
      else toast(t(next.dir === 'asc' ? 'qlist.sorted_asc' : 'qlist.sorted_desc', { col: (col.label || col.key) }));
    }
  }

  function toggleColVisible(entry, col){
    if(isPinned(col)) return;
    if(entry.visible.has(col.key)){
      var remain = entry.cols.filter(function(c){ return !isPinned(c) && entry.visible.has(c.key); }).length;
      if(remain <= 1){
        if(typeof toast === 'function') toast(t('qlist.keep_one_col'));
        return;
      }
      entry.visible.delete(col.key);
    } else {
      entry.visible.add(col.key);
    }
    apply(entry);
    saveState(entry);
  }

  function startResize(e, entry, c, th){
    e.preventDefault(); e.stopPropagation();
    var startX = e.clientX;
    var startW = Math.round(th.getBoundingClientRect().width) || Math.round(+c._w || +c.width || 120);
    var cap = Math.min(ABS_MAX, Math.max(MAX_W, startW > MAX_W ? startW * 2 : MAX_W));
    var h = e.currentTarget;
    h.classList.add('drag');
    document.body.classList.add('col-resizing');
    function move(ev){
      var w = Math.max(c._min || MIN_ABS, Math.min(cap, startW + (ev.clientX - startX)));
      c._w = Math.round(w);
      // 仅改当前列宽度：writeColWidths 会顺带把填充列宽度按总宽重算
      writeColWidths(entry);
    }
    function up(){
      document.removeEventListener('mousemove', move);
      document.removeEventListener('mouseup', up);
      document.body.classList.remove('col-resizing');
      h.classList.remove('drag');
      entry._userResized = true;
      updateRightShadow(entry);
      saveState(entry);
    }
    document.addEventListener('mousemove', move);
    document.addEventListener('mouseup', up);
  }

  function findEntry(tableOrId){
    if(!tableOrId) return null;
    if(typeof tableOrId === 'string'){
      for(var i = 0; i < _tables.length; i++){
        if(_tables[i].id === tableOrId && _tables[i].table.isConnected) return _tables[i];
      }
      return null;
    }
    return tableOrId._qlistEntry || null;
  }

  function attach(table, spec){
    if(!table) return null;
    var id = (spec && spec.id) || table.getAttribute('data-qlist') || '';
    var src = (spec && spec.cols) || (typeof QLIST_SPECS !== 'undefined' && QLIST_SPECS[id]) || [];
    if(!id || !src.length) return null;
    for(var i = _tables.length - 1; i >= 0; i--){
      if(_tables[i].id === id && !_tables[i].table.isConnected) _tables.splice(i, 1);
    }
    var entry = table._qlistEntry;
    if(!entry){
      var cols = src.map(function(c){ return Object.assign({}, c); });
      cols.forEach(function(c){ c._min = minWidth(c); c._w = Math.max(c._min, Math.round(+c.width || 120)); });
      var vis = new Set(cols.map(function(c){ return c.key; }));
      entry = {
        id: id, table: table, cols: cols,
        order: [], visible: vis, sort: { key:'', dir:'' },
        _userResized: false, _autoFitLevel: 0,
        _wasSorted: false, _syncing: false, _obs: null, _obsTarget: null, _rowCtrl: null,
        _wrapWatched: null, _ro: null
      };
      table._qlistEntry = entry;
      _tables.push(entry);
    } else {
      // 保留内存里的列序/显隐/排序/已调宽，同步可能更新过的 label/width
      entry.cols.forEach(function(c, idx){
        if(src[idx]){
          if(!c._w) c._w = Math.round(+src[idx].width || 120);
          c._min = minWidth(c);
        }
      });
    }
    var st = loadRawState(id, entry.cols);
    if(st){
      if(st.userResized){
        entry._userResized = true;
        entry.cols.forEach(function(c){
          if(st.widths && st.widths[c.key] > 0) c._w = Math.max(c._min, Math.round(st.widths[c.key]));
        });
      }
      if(Array.isArray(st.order) && st.order.length){
        entry.order = st.order.filter(function(k){ return entry.cols.some(function(c){ return c.key === k && !isPinned(c); }); });
      }
      if(Array.isArray(st.visible) && st.visible.length){
        var nextVis = new Set();
        entry.cols.forEach(function(c){
          if(isPinned(c) || st.visible.indexOf(c.key) >= 0) nextVis.add(c.key);
        });
        if(entry.cols.some(function(c){ return !isPinned(c) && nextVis.has(c.key); })){
          entry.visible = nextVis;
        }
      }
      var meta = getMeta(id);
      if(meta.sortable && st.sort && st.sort.key && entry.cols.some(function(c){ return c.key === st.sort.key && !isPinned(c); })){
        entry.sort = { key: st.sort.key, dir: st.sort.dir === 'desc' ? 'desc' : 'asc' };
      }
    }
    table.setAttribute('data-qlist', id);
    ensureObserver(entry);
    apply(entry);
    table._qlist = {
      id: id,
      cols: entry.cols,
      apply: function(){ apply(entry); },
      syncRows: function(){ syncRows(entry); }
    };
    return table._qlist;
  }

  // ---------- 表头右键菜单（全站统一：列显隐勾选 + 重置本列宽度 + 重置全部）----------
  var _menuEl = null;
  function colMenuEl(){
    if(_menuEl && _menuEl.isConnected) return _menuEl;
    _menuEl = document.createElement('div');
    _menuEl.id = 'qlistColMenu';
    _menuEl.className = 'colmenu';
    _menuEl.setAttribute('role', 'menu');
    document.body.appendChild(_menuEl);
    try{
      if(window.LAYER) LAYER.reg({ id:'qlistColMenu', els:[function(){ return _menuEl; }],
        close:function(){ if(_menuEl) _menuEl.classList.remove('show'); } });
    }catch(e){}
    return _menuEl;
  }
  function resetOneWidth(entry, col){
    if(!col || !canResize(col)) return;
    col._w = Math.max(col._min || MIN_ABS, Math.round(+col.width || 120));
    entry._userResized = true;
    apply(entry);
    saveState(entry);
    if(typeof toast === 'function') toast(t('qlist.col_width_reset'));
  }
  function resetAllCols(entry){
    entry.cols.forEach(function(c){
      c._w = Math.max(c._min || MIN_ABS, Math.round(+c.width || 120));
    });
    entry.order = [];
    entry.visible = new Set(entry.cols.map(function(c){ return c.key; }));
    entry.sort = { key:'', dir:'' };
    entry._userResized = false;
    entry._autoFitLevel = 0;
    apply(entry);
    autoFitInitialWidths(entry, true);
    saveState(entry);
    if(typeof toast === 'function') toast(t('qlist.cols_reset_default'));
  }
  function renderColMenu(m, entry, ctxCol, posX, posY){
    var items = [];
    entry.cols.forEach(function(c){
      if(isPinned(c)) return;
      items.push({
        label: c.label || c.key,
        tick: entry.visible.has(c.key) ? '✓' : '',
        attr: { 'data-qtoggle': c.key },
        always: true
      });
    });
    if(items.length) items.push({ sep:true });
    items.push({
      label: t('qlist.reset_col_width'),
      noTick: true,
      attr: { 'data-q': 'one' },
      always: true,
      disabled: !canResize(ctxCol),
      why: t('qlist.fixed_col_no_resize')
    });
    items.push({
      label: t('qlist.reset_all'),
      noTick: true,
      cls: 'reset',
      attr: { 'data-q': 'all' },
      always: true
    });
    m.innerHTML = menuRender(items, {}, { cls:'item', rawLabel:true }).html;
    m.querySelectorAll('[data-qtoggle]').forEach(function(el){
      el.onclick = function(e2){
        e2.stopPropagation();
        var k = el.getAttribute('data-qtoggle');
        var target = entry.cols.find(function(x){ return x.key === k; });
        if(target) toggleColVisible(entry, target);
        renderColMenu(m, entry, ctxCol, posX, posY);
      };
    });
    m.querySelectorAll('[data-q]').forEach(function(el){
      el.onclick = function(e2){
        e2.stopPropagation();
        if(el.classList.contains('disabled')){
          if(el.dataset.why && typeof toast === 'function') toast(el.dataset.why);
          return;
        }
        if(el.getAttribute('data-q') === 'one') resetOneWidth(entry, ctxCol);
        else resetAllCols(entry);
        if(window.LAYER) LAYER.closeById('qlistColMenu'); else m.classList.remove('show');
      };
    });
    m.classList.add('show');
    try{ ctxPlace(m, posX, posY, 8); }
    catch(e){ m.style.left = posX + 'px'; m.style.top = posY + 'px'; }
    if(window.LAYER && LAYER.sync) LAYER.sync();
  }
  function openColMenu(ev, entry, col){
    if(!window.menuRender) return;
    ev.preventDefault(); ev.stopPropagation();
    var m = colMenuEl();
    renderColMenu(m, entry, col, ev.clientX, ev.clientY);
  }

  // ---------- 统一行交互管理（单击/Ctrl/Shift多选、点空白清空、↑↓/Enter/Ctrl+A/Delete）----------
  function isVisibleBox(el){
    if(!el || !el.isConnected) return false;
    var r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  }
  function isEditableFocused(){
    var ae = document.activeElement;
    if(!ae) return false;
    var tag = ae.tagName;
    if(tag === 'TEXTAREA' || tag === 'SELECT') return true;
    if(tag === 'INPUT'){
      var t = String(ae.type || '').toLowerCase();
      if(t !== 'checkbox' && t !== 'radio' && t !== 'button' && t !== 'submit') return true;
    }
    return !!ae.isContentEditable;
  }
  function hasBlockingModalFor(table){
    var masks = document.querySelectorAll('.bpdlgmask.show, .thdlgmask.show, .rpd.show, .overlay.show, .modal.show, .dlg-mask.show');
    for(var i = 0; i < masks.length; i++){
      var m = masks[i];
      if(!isVisibleBox(m)) continue;
      if(m.contains(table)) continue;
      return true;
    }
    return false;
  }
  function ensureGlobalRowKeys(){
    if(_kbBound) return;
    _kbBound = true;
    document.addEventListener('keydown', function(e){
      if(isEditableFocused()) return;
      if(window.LAYER && LAYER.hasOpen && LAYER.hasOpen()) return;
      // 选出当前最上层可见的 QLIST 表（主窗口无弹窗时不抢 #flowTable 焦点）
      var mainFlow = document.getElementById('flowTable');
      var mainVisible = mainFlow && isVisibleBox(mainFlow);
      var active = null;
      for(var i = _tables.length - 1; i >= 0; i--){
        var ent = _tables[i];
        if(!isVisibleBox(ent.table)) continue;
        if(hasBlockingModalFor(ent.table)) continue;
        // 主窗口可见且此表不在浮层弹窗内，不抢占主窗口调试列表快捷键
        if(mainVisible && !ent.table.closest('.bpdlgmask.show,.thdlgmask.show,.rpd.show,.overlay.show,#settingsDrawer.show,#drawer.open')) continue;
        if(ent._rowCtrl && ent._rowCtrl.isActive && !ent._rowCtrl.isActive()) continue;
        active = ent;
        break;
      }
      if(!active) return;
      var tbody = active.table.tBodies && active.table.tBodies[0];
      if(!tbody) return;
      var ctrl = active._rowCtrl;
      if(!ctrl){
        // 自管多选的规则表（重写/断点/网关/拦截器/脚本）：补齐裸 ↑/↓ 与 Enter 导航
        var plainRows = Array.prototype.slice.call(tbody.querySelectorAll('tr'));
        if(!plainRows.length) return;
        if(!e.ctrlKey && !e.metaKey && !e.altKey && (e.key === 'ArrowDown' || e.key === 'ArrowUp')){
          e.preventDefault();
          tbody.classList.remove('sel-dimmed');
          var curIdx = plainRows.findIndex(function(r){ return r.classList.contains('sel') || r.classList.contains('focus'); });
          var step0 = e.key === 'ArrowDown' ? 1 : -1;
          var next0 = curIdx < 0 ? (step0 > 0 ? 0 : plainRows.length - 1) : Math.max(0, Math.min(plainRows.length - 1, curIdx + step0));
          var targetTr = plainRows[next0];
          if(targetTr){
            var td = targetTr.querySelector('td:not(.c-chk):not(.qlist-chk)') || targetTr;
            td.dispatchEvent(new MouseEvent('click', { bubbles:true, cancelable:true, shiftKey: !!e.shiftKey }));
            if(targetTr.scrollIntoView) targetTr.scrollIntoView({ block:'nearest' });
          }
          return;
        }
        if(!e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey && e.key === 'Enter'){
          var curRow = plainRows.find(function(r){ return r.classList.contains('sel') || r.classList.contains('focus'); });
          if(curRow){
            e.preventDefault();
            var td2 = curRow.querySelector('td:not(.c-chk):not(.qlist-chk)') || curRow;
            td2.dispatchEvent(new MouseEvent('dblclick', { bubbles:true, cancelable:true }));
          }
        }
        return;
      }
      var rows = Array.prototype.slice.call(tbody.querySelectorAll('tr')).filter(function(tr){ return ctrl.getId(tr) !== ''; });
      if(!rows.length) return;
      var ids = rows.map(function(tr){ return ctrl.getId(tr); });

      if((e.ctrlKey || e.metaKey) && !e.altKey && (e.key === 'a' || e.key === 'A')){
        if(!ctrl.multi) return;
        e.preventDefault();
        tbody.classList.remove('sel-dimmed');
        ctrl.sel.clear();
        ids.forEach(function(id){ ctrl.sel.add(id); });
        ctrl.primary = ids[0] || '';
        ctrl.anchor = ctrl.primary;
        ctrl.paint();
        if(ctrl.onChange) ctrl.onChange(ctrl.sel, ctrl.primary);
        return;
      }
      if(!e.ctrlKey && !e.metaKey && !e.altKey && (e.key === 'ArrowDown' || e.key === 'ArrowUp')){
        e.preventDefault();
        tbody.classList.remove('sel-dimmed');
        var step = e.key === 'ArrowDown' ? 1 : -1;
        var idx = ctrl.primary ? ids.indexOf(ctrl.primary) : -1;
        var nextIdx = idx < 0 ? (step > 0 ? 0 : ids.length - 1) : Math.max(0, Math.min(ids.length - 1, idx + step));
        var nextId = ids[nextIdx];
        if(e.shiftKey && ctrl.multi && ctrl.anchor){
          var aIdx = ids.indexOf(ctrl.anchor);
          if(aIdx >= 0){
            ctrl.sel.clear();
            var lo = Math.min(aIdx, nextIdx), hi = Math.max(aIdx, nextIdx);
            for(var k = lo; k <= hi; k++) ctrl.sel.add(ids[k]);
          } else {
            ctrl.sel.clear(); ctrl.sel.add(nextId); ctrl.anchor = nextId;
          }
        } else {
          ctrl.sel.clear(); ctrl.sel.add(nextId); ctrl.anchor = nextId;
        }
        ctrl.primary = nextId;
        ctrl.paint();
        if(rows[nextIdx] && rows[nextIdx].scrollIntoView) rows[nextIdx].scrollIntoView({ block:'nearest' });
        if(ctrl.onChange) ctrl.onChange(ctrl.sel, ctrl.primary);
        return;
      }
      if(!e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey && e.key === 'Enter'){
        if(!ctrl.onEnter) return;
        var visEnter = ids.filter(function(id){ return ctrl.sel.has(id); });
        if(visEnter.length > 1){
          e.preventDefault();
          if(typeof toast === 'function') toast(t('qlist.no_multi_edit'));
          return;
        }
        var targetId = visEnter.length === 1 ? visEnter[0] : (ids.indexOf(ctrl.primary) >= 0 ? ctrl.primary : '');
        if(!targetId) return;
        var tr = rows[ids.indexOf(targetId)];
        if(!tr) return;
        e.preventDefault();
        ctrl.onEnter(targetId, tr);
        return;
      }
      if(!e.ctrlKey && !e.metaKey && !e.altKey && (window.QPLAT ? QPLAT.isDeleteKey(e) : e.key === 'Delete')){
        if(!ctrl.sel.size || !ctrl.onDelete) return;
        var visDel = ids.filter(function(id){ return ctrl.sel.has(id); });
        if(!visDel.length) return;
        e.preventDefault();
        ctrl.onDelete(visDel);
      }
    });
  }

  function bindRows(tableOrId, opts){
    var entry = findEntry(tableOrId);
    if(!entry){
      if(typeof tableOrId === 'string'){
        qlistAttach(tableOrId);
        entry = findEntry(tableOrId);
      }
    }
    if(!entry) return null;
    if(entry._rowCtrl) return entry._rowCtrl;
    var o = opts || {};
    var meta = getMeta(entry.id);
    var multi = (o.multi !== undefined) ? !!o.multi : !!meta.multiSelect;
    var getId = o.getId || function(tr){
      return tr.getAttribute('data-id') || tr.getAttribute('data-upid') || tr.getAttribute('data-rid') || tr.getAttribute('data-i') || '';
    };
    var ctrl = {
      multi: multi,
      sel: new Set(),
      primary: '',
      anchor: '',
      getId: getId,
      onChange: o.onChange || null,
      onEnter: o.onEnter || null,
      onDelete: o.onDelete || null,
      isActive: o.isActive || null,
      paint: function(){
        var tbody = entry.table.tBodies && entry.table.tBodies[0];
        if(!tbody) return;
        Array.prototype.forEach.call(tbody.querySelectorAll('tr'), function(tr){
          var id = getId(tr);
          if(!id) return;
          var isCur = id === ctrl.primary && ctrl.sel.has(id);
          var isMulti = !isCur && ctrl.sel.has(id);
          tr.classList.toggle('sel', isCur);
          tr.classList.toggle('multi', isMulti);
        });
      },
      selectOnly: function(id){
        var tb0 = entry.table.tBodies && entry.table.tBodies[0];
        if(tb0) tb0.classList.remove('sel-dimmed');
        ctrl.sel.clear();
        if(id){ ctrl.sel.add(String(id)); ctrl.primary = String(id); ctrl.anchor = String(id); }
        else { ctrl.primary = ''; ctrl.anchor = ''; }
        ctrl.paint();
        if(ctrl.onChange) ctrl.onChange(ctrl.sel, ctrl.primary);
      },
      clear: function(){
        if(!ctrl.sel.size && !ctrl.primary) return;
        ctrl.sel.clear(); ctrl.primary = ''; ctrl.anchor = '';
        ctrl.paint();
        if(ctrl.onChange) ctrl.onChange(ctrl.sel, ctrl.primary);
      }
    };
    entry._rowCtrl = ctrl;

    var tbody = entry.table.tBodies && entry.table.tBodies[0];
    if(tbody){
      tbody.addEventListener('click', function(e){
        if(e.target && e.target.closest && e.target.closest('input,button,a,select,.sslradio,.qlist-chk')) return;
        var tr = e.target && e.target.closest ? e.target.closest('tr') : null;
        if(!tr || !tbody.contains(tr)) return;
        var id = getId(tr);
        if(!id) return;
        var allIds = Array.prototype.slice.call(tbody.querySelectorAll('tr')).map(getId).filter(Boolean);
        if(multi && e.shiftKey && ctrl.anchor){
          var a = allIds.indexOf(ctrl.anchor), b = allIds.indexOf(id);
          if(a >= 0 && b >= 0){
            if(!(e.ctrlKey || e.metaKey)) ctrl.sel.clear();
            var lo = Math.min(a, b), hi = Math.max(a, b);
            for(var i = lo; i <= hi; i++) ctrl.sel.add(allIds[i]);
            ctrl.primary = id;
          } else {
            ctrl.sel.clear(); ctrl.sel.add(id); ctrl.primary = id; ctrl.anchor = id;
          }
        } else if(multi && (e.ctrlKey || e.metaKey)){
          if(ctrl.sel.has(id)){
            ctrl.sel.delete(id);
            if(ctrl.anchor === id){
              ctrl.anchor = ctrl.sel.size ? Array.from(ctrl.sel)[ctrl.sel.size - 1] : '';
            }
            if(ctrl.primary === id) ctrl.primary = ctrl.sel.size ? Array.from(ctrl.sel)[ctrl.sel.size - 1] : '';
          } else {
            ctrl.sel.add(id);
            ctrl.primary = id;
            ctrl.anchor = id;
          }
        } else {
          ctrl.sel.clear();
          ctrl.sel.add(id);
          ctrl.primary = id;
          ctrl.anchor = id;
        }
        ctrl.paint();
        if(ctrl.onChange) ctrl.onChange(ctrl.sel, ctrl.primary);
      });
      // 右键点击未选中行时自动单选该行；若已在多选集内则保留多选集
      tbody.addEventListener('contextmenu', function(e){
        var tr = e.target && e.target.closest ? e.target.closest('tr') : null;
        if(!tr || !tbody.contains(tr)) return;
        var id = getId(tr);
        if(!id) return;
        if(!ctrl.sel.has(id)){
          ctrl.sel.clear();
          ctrl.sel.add(id);
          ctrl.primary = id;
          ctrl.anchor = id;
          ctrl.paint();
          if(ctrl.onChange) ctrl.onChange(ctrl.sel, ctrl.primary);
        }
      }, true);
    }

    var box = o.blankContainer || entry.table.closest('.bpbody,.qlist-wrap,.rp-wrap,.bpdlg-b') || entry.table.parentElement;
    if(box){
      box.addEventListener('click', function(e){
        if(e.target && e.target.closest && e.target.closest('tr,thead,button,input,a,.bpmenu,.colmenu')) return;
        ctrl.clear();
      });
    }
    ensureGlobalRowKeys();
    return ctrl;
  }

// qing 原生化：把原生 title 提示统一收进自绘深色 tooltip。
// 捕获阶段先于 mountTooltips 的 data-tip 监听 ⇒ 系统黄条出现前 title 已被移除。
(function bindNativeTitleTip(){
  document.addEventListener('mouseover', function(e){
    const raw = e.target;
    if(!raw || raw.nodeType !== 1) return;
    // 大正文视图内不存在需要转换的原生 title，跳过祖先链 closest 扫描降低高频悬停开销。
    var cl = raw.classList;
    if(cl && (cl.contains('rawtext') || cl.contains('jcontent') || cl.contains('rawln') || cl.contains('jln'))) return;
    const t = raw.hasAttribute('title') ? raw : (raw.closest ? raw.closest('[title]') : null);
    if(!t) return;
    const txt = String(t.getAttribute('title') || '');
    if(!txt){ t.removeAttribute('title'); return; }
    // 已有 data-tip 优先（可能带快捷键后缀），不覆盖；补 aria-label 避免图标丢无障碍名
    if(!t.hasAttribute('data-tip')){
      t.setAttribute('data-tip', txt);
      if(!t.hasAttribute('aria-label')) t.setAttribute('aria-label', txt);
    }
    t.removeAttribute('title');
  }, true);
  // 动态改写 title 的站点（复制/保存/help 等）在首次悬停后 title 已被移除；
  // 一个共享 MutationObserver 把新文案同步进 data-tip，避免停留在首次文案。
  var tipObserver = new MutationObserver(function(records){
    records.forEach(function(r){
      if(r.type !== 'attributes' || r.attributeName !== 'title') return;
      var el = r.target;
      if(!el || !el.hasAttribute('data-tip')) return;
      var t = el.getAttribute('title');
      if(t === null) return;      // 自己 removeAttribute 引发的回环
      el.setAttribute('data-tip', t);
      el.removeAttribute('title');
    });
  });
  tipObserver.observe(document, { subtree:true, attributes:true, attributeFilter:['title'] });
  // 全站统一拖拽保护：禁止图片/图标/链接拖动；禁止内部或跨窗数据触发打开/导航/导入提醒；
  // 结构化拖拽统一通过 QDRAG 令牌协议（data-qdrag + draggable="true"）放行，并保留表头与选中纯文本拖入输入框。
  const QDRAG = Object.freeze({
    ATTR: 'data-qdrag',
    IGNORE: 'data-qdrag-ignore',
    SELECTOR: '[data-qdrag][draggable="true"]',
    IGNORE_SELECTOR: '[data-qdrag-ignore], button, input, select, textarea, label.sw'
  });
  window.QDRAG = QDRAG;
  const INTERNAL_MIME = 'application/x-qing-internal';
  const INTERNAL_LS_KEY = 'qing.internalDrag';
  let _internalDrag = false;
  let _internalColDrag = false;
  const markInternalDrag = function(kind, dt){
    _internalDrag = true;
    _internalColDrag = (kind !== 'text');
    try{ localStorage.setItem(INTERNAL_LS_KEY, JSON.stringify({ k: kind || 'text', ts: Date.now() })); }catch(err){}
    if(dt && dt.setData){ try{ dt.setData(INTERNAL_MIME, kind || 'text'); }catch(err){} }
  };
  const clearInternalDrag = function(){
    _internalDrag = false;
    _internalColDrag = false;
    try{ localStorage.removeItem(INTERNAL_LS_KEY); }catch(err){}
    try{ document.body.classList.remove('dragging-file'); }catch(err){}
  };
  const readCrossWinInternal = function(){
    try{
      const raw = localStorage.getItem(INTERNAL_LS_KEY);
      if(!raw) return null;
      const d = JSON.parse(raw);
      if(d && (Date.now() - Number(d.ts || 0)) < 15000) return d;
    }catch(err){}
    return null;
  };
  window.__qingIsInternalDrag = function(e){
    if(_internalDrag) return true;
    const dt = e && e.dataTransfer;
    const types = (dt && dt.types) ? Array.from(dt.types) : [];
    if(types.indexOf(INTERNAL_MIME) >= 0) return true;
    const cw = readCrossWinInternal();
    if(cw && !(types.length === 1 && types[0] === 'Files')) return true;
    return false;
  };
  const isEditableDropTarget = function(t){
    const el = (t && t.nodeType === 3) ? t.parentElement : t;
    if(!el || !el.closest) return false;
    if(el.closest('.ro-field, .kv-table, .hdr-table, .reqhdr-table, .ov-table')) return false;
    if(el.closest('textarea:not([readonly]):not([disabled]), .cm-content')) return true;
    const inp = el.closest('input:not([readonly]):not([disabled])');
    if(inp){
      const tp = String(inp.type || 'text').toLowerCase();
      if(['checkbox','radio','button','submit','reset','file','range','color','hidden','image'].indexOf(tp) < 0) return true;
    }
    return !!el.closest('[contenteditable="true"]');
  };
  const isPlainTextDrag = function(e){
    const dt = e && e.dataTransfer;
    if(!dt || !dt.types) return false;
    const types = Array.from(dt.types);
    if(types.indexOf('Files') >= 0) return false;
    return types.indexOf('text/plain') >= 0;
  };
  const isFileDrag = function(e){
    const dt = e.dataTransfer;
    return !!(dt && Array.from(dt.types || []).indexOf('Files') >= 0);
  };
  document.addEventListener('dragstart', function(e){
    const raw = e.target;
    const el = (raw && raw.nodeType === 3) ? raw.parentElement : raw;
    const dragHost = (el && el.closest)
      ? (el.closest(QDRAG.SELECTOR) || el.closest('th[draggable="true"]') || el.closest('.re-mod-row[draggable="true"]'))
      : null;
    if(dragHost){
      if(el.closest && el.closest(QDRAG.IGNORE_SELECTOR)){
        e.preventDefault();
        return;
      }
      const kind = dragHost.getAttribute(QDRAG.ATTR) || 'col';
      markInternalDrag(kind === 'text' ? 'col' : kind, e.dataTransfer);
      return;
    }
    if(!el || (el.closest && el.closest('img, a, svg, button, [draggable="false"]'))){
      e.preventDefault();
      return;
    }
    const sel = window.getSelection ? window.getSelection() : null;
    const hasSel = !!(sel && !sel.isCollapsed && String(sel).length > 0);
    if(!(raw && raw.nodeType === 3) && !hasSel){
      e.preventDefault();
      return;
    }
    markInternalDrag('text', e.dataTransfer);
  }, true);
  document.addEventListener('dragend', clearInternalDrag, true);
  window.addEventListener('blur', function(){ _internalDrag = false; _internalColDrag = false; });
  document.addEventListener('pointerdown', function(){
    if(_internalDrag) clearInternalDrag();
    else {
      // 仅当确实残留跨窗拖拽标记时才写 localStorage，避免每次普通点击触发无谓存储写入。
      try{ if(localStorage.getItem(INTERNAL_LS_KEY) !== null) localStorage.removeItem(INTERNAL_LS_KEY); }catch(err){}
    }
  }, true);
  document.addEventListener('dragover', function(e){ if(isFileDrag(e)){ e.preventDefault(); try{ if(e.dataTransfer) e.dataTransfer.dropEffect = 'none'; }catch(err){} } }, true);
  document.addEventListener('drop', function(e){ if(isFileDrag(e)) e.preventDefault(); }, true);
  document.addEventListener('dragover', function(e){
    if(e.defaultPrevented) return;
    if(!_internalColDrag && isEditableDropTarget(e.target) && isPlainTextDrag(e)) return;
    e.preventDefault();
    try{ if(e.dataTransfer) e.dataTransfer.dropEffect = 'none'; }catch(err){}
  }, false);
  document.addEventListener('drop', function(e){
    const col = _internalColDrag;
    clearInternalDrag();
    if(e.defaultPrevented) return;
    if(!col && isEditableDropTarget(e.target) && isPlainTextDrag(e)) return;
    e.preventDefault();
  }, false);
})();

  function empty(el, text){
    if(!el) return;
    el.classList.add('qlist-empty');
    if(text != null) el.textContent = text;
    el.classList.add('show');
  }
  // 全站可选数据表格（.qlist-table / .bptable / .rwtable / #qsRoot）统一四态失焦联动：
  // 点击表外任意区域（滚动条除外）、输入框聚焦或窗口失焦时挂 .sel-dimmed；点回行或键盘切行恢复聚焦。
  var _tableFocusBound = false;
  function ensureGlobalTableFocus(){
    if(_tableFocusBound) return;
    _tableFocusBound = true;
    var SEL = 'table.qlist-table tbody, .bptable tbody, .rwtable tbody, #qsRoot tbody';
    function syncFocus(activeTbody){
      var tbs = document.querySelectorAll(SEL);
      for(var i = 0; i < tbs.length; i++){
        var tb = tbs[i];
        if(tb.id === 'flowBody') continue;
        if(tb === activeTbody){
          tb.classList.remove('sel-dimmed');
        } else if(!tb.classList.contains('sel-dimmed') && tb.childElementCount > 0 && tb.querySelector('tr.sel, tr.multi, tr.focus')){
          tb.classList.add('sel-dimmed');
        }
      }
    }
    window.addEventListener('pointerdown', function(e){
      var t = e.target;
      var tr = (t && t.closest) ? t.closest('tr') : null;
      var tb = (tr && tr.closest) ? tr.closest(SEL) : null;
      if(tb && tb.id !== 'flowBody'){
        syncFocus(tb);
        return;
      }
      // 拖动列表外层滚动条时不触发失焦
      var wrap = (t && t.matches && t.matches('.qlist-wrap, .bpbody, .qs-body')) ? t : null;
      if(wrap){
        var r = wrap.getBoundingClientRect();
        var onBar = e.clientX < r.left + wrap.clientLeft || e.clientY < r.top + wrap.clientTop ||
          e.clientX >= r.left + wrap.clientLeft + wrap.clientWidth || e.clientY >= r.top + wrap.clientTop + wrap.clientHeight;
        if(onBar) return;
      }
      syncFocus(null);
    }, true);
    window.addEventListener('blur', function(){ syncFocus(null); });
    document.addEventListener('focusin', function(e){
      var t = e.target;
      if(!t || !t.closest) return;
      var tb = t.closest(SEL);
      if(tb && tb.id !== 'flowBody'){
        syncFocus(tb);
        return;
      }
      if(t.matches('input,textarea,select,[contenteditable]')){
        syncFocus(null);
      }
    });
  }
  function boot(){
    ensureGlobalRowKeys();
    ensureGlobalTableFocus();
    // 首屏先按本地缓存挂载，不等 GET /api/listui 返回，避免首屏无拖拽柄或闪烁
    var specs = (typeof QLIST_SPECS !== 'undefined') ? QLIST_SPECS : {};
    Object.keys(specs).forEach(function(id){
      var t = document.querySelector('table.qlist-table[data-qlist="' + id + '"]');
      if(t) attach(t, { id:id, cols:specs[id] });
    });
    try{
      fetch(CORE + '/api/listui', { cache:'no-store' }).then(function(r){ return r.ok ? r.json() : null; }).then(function(j){
        if(j && j.tables){
          var merged = Object.assign({}, j.tables);
          if(_srvTables) Object.keys(_srvTables).forEach(function(k){ merged[k] = _srvTables[k]; });
          _srvTables = merged;
        }
        Object.keys(specs).forEach(function(id){
          var t = document.querySelector('table.qlist-table[data-qlist="' + id + '"]');
          if(t) attach(t, { id:id, cols:specs[id] });
        });
      }).catch(function(){});
    }catch(e){}
  }
  function getVisibleSelected(tableOrId){
    var ent = findEntry(tableOrId);
    if(!ent || !ent._rowCtrl) return [];
    var ctrl = ent._rowCtrl;
    var tbody = ent.table && ent.table.tBodies && ent.table.tBodies[0];
    if(!tbody) return Array.from(ctrl.sel);
    var out = [];
    Array.prototype.forEach.call(tbody.querySelectorAll('tr'), function(tr){
      var id = ctrl.getId(tr);
      if(id && ctrl.sel.has(id)) out.push(id);
    });
    return out;
  }
  function refreshHeaders(){
    _mcache = Object.create(null);
    var specs = (typeof QLIST_SPECS !== 'undefined') ? QLIST_SPECS : {};
    _tables.forEach(function(entry){
      if(!entry || !entry.table || !entry.table.isConnected) return;
      var spec = specs[entry.id];
      var tr = entry.table.querySelector('thead tr');
      if(tr){
        var ths = Array.prototype.slice.call(tr.children).filter(function(th){ return !th.classList.contains('qlist-filler'); });
        var thMap = Object.create(null);
        ths.forEach(function(th){ if(th.dataset && th.dataset.qcol) thMap[th.dataset.qcol] = th; });
        entry.cols.forEach(function(c, i){
          var th = thMap[c.key] || ths[i];
          var sc = spec && spec.find ? spec.find(function(x){ return x.key === c.key; }) : null;
          var nextLabel = (th && th.hasAttribute && th.hasAttribute('data-i18n'))
            ? thLabelText(th)
            : ((sc && sc.label) || (th ? thLabelText(th) : '') || c.label);
          if(th && nextLabel && !(th.hasAttribute && th.hasAttribute('data-i18n')) && c.role !== 'mark'){
            // 仅替换纯文本节点，保留排序箭头与拖拽柄
            var textNode = null;
            for(var k = 0; k < th.childNodes.length; k++){
              if(th.childNodes[k].nodeType === 3 && th.childNodes[k].nodeValue.trim()){
                textNode = th.childNodes[k];
                break;
              }
            }
            if(textNode) textNode.nodeValue = nextLabel;
          }
          if(nextLabel) c.label = nextLabel;
          c._min = minWidth(c);
        });
      }
      apply(entry);
    });
  }
  function hideTip(){ if(window.RCTIP) RCTIP.hide(); }
  return {
    attach: attach,
    measure: measure,
    minWidth: minWidth,
    empty: empty,
    hideTip: hideTip,
    setFont: setFont,
    refreshHeaders: refreshHeaders,
    boot: boot,
    syncRows: function(tableOrId){ var ent = findEntry(tableOrId); if(ent) syncRows(ent); },
    autoFit: function(tableOrId, force){ var ent = findEntry(tableOrId); if(ent) autoFitInitialWidths(ent, !!force); },
    bindRows: bindRows,
    getSelected: function(tableOrId){ var ent = findEntry(tableOrId); return (ent && ent._rowCtrl) ? Array.from(ent._rowCtrl.sel) : []; },
    getVisibleSelected: getVisibleSelected,
    setSelected: function(tableOrId, id){ var ent = findEntry(tableOrId); if(ent && ent._rowCtrl) ent._rowCtrl.selectOnly(id); },
    clearSelected: function(tableOrId){ var ent = findEntry(tableOrId); if(ent && ent._rowCtrl) ent._rowCtrl.clear(); },
    meta: getMeta
  };
})();
