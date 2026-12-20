// ==================== 正文区右键菜单 ====================
var BODYCTX = (function(){
  var keyboardFocus = null;
  function menuEl(){ return document.getElementById('bodyMenu'); }
  function paneOf(t){
    if(!t || !t.closest) return null;
    var r = t.closest('#reqBody'); if(r) return { side:'req', el:r };
    var s = t.closest('#respBody'); if(s) return { side:'resp', el:s };
    return null;
  }
  function viewOf(side, f){ return side === 'req' ? currentReqViewKey(f) : currentRespViewKey(f); }
  function stillCurrent(ctx){
    var current = state._detailCache;
    return !!current && String(current.id) === String(ctx.flow.id) &&
      String(state.selectedId || '') === ctx.selectedId && String(state.listTab || 'live') === ctx.listTab &&
      (ctx.side === 'req' ? state.reqTab : state.respTab) === ctx.tab &&
      viewOf(ctx.side, current) === ctx.view;
  }
  function textHit(e, pane, field){
    if(!document.caretRangeFromPoint) return null;
    var caret = document.caretRangeFromPoint(e.clientX, e.clientY);
    if(!caret || caret.startContainer.nodeType !== Node.TEXT_NODE) return null;
    var node = caret.startContainer, host = node.parentElement;
    if(!field && (!e.target || !e.target.closest || !e.target.closest('.rawtext, .jcontent, .hxbytes, .hxascii, .plain-pre, .vbody-allsel-plain'))) return null;
    if(!host || !pane.contains(host) || (!field && !host.closest('.rawtext, .jcontent, .hxbytes, .hxascii, .plain-pre, .vbody-allsel-plain'))) return null;
    if(host.closest('.rh-binary, .rh-oversize, .vbody-foldsum')) return null;
    var text = node.data, positions = [caret.startOffset, caret.startOffset - 1];
    for(var i = 0; i < positions.length; i++){
      var at = positions[i];
      if(at < 0 || at >= text.length || (!field && /\s/.test(text.charAt(at)))) continue;
      if(host.closest('.hxascii') && text.charAt(at) === '|' && (at === 0 || at === text.length - 1)) continue;
      var r = document.createRange();
      r.setStart(node, at); r.setEnd(node, at + 1);
      var rects = r.getClientRects();
      for(var j = 0; j < rects.length; j++){
        var q = rects[j];
        if(e.clientX >= q.left && e.clientX < q.right && e.clientY >= q.top && e.clientY < q.bottom)
          return { node:node, offset:at };
      }
    }
    return null;
  }
  function selectedAt(pane, hit){
    try{
      var sel = window.getSelection();
      if(!sel || sel.isCollapsed || !sel.rangeCount) return '';
      var r = sel.getRangeAt(0);
      if(!pane.contains(r.startContainer) || !pane.contains(r.endContainer)) return '';
      if(r.comparePoint(hit.node, hit.offset) !== 0 || r.comparePoint(hit.node, hit.offset + 1) !== 0) return '';
      return String(sel);
    }catch(e){ return ''; }
  }
  function fieldAt(e, p, f, tab){
    var target = e.target;
    if(!target || !target.closest || target.closest('button, input, textarea, select, a, [role="button"], .tb')) return null;
    var cell = target.closest('td');
    var line = !cell && target.closest('.rh-ln');
    if(line && (!target.closest('.rh-k, .rh-v, .rh-c') || tab !== 'headers')) return null;
    var row = cell ? cell.closest('tr') : line;
    if(!row || !p.el.contains(row)) return null;
    var table = cell && cell.closest('table');
    if(cell && (!table || !table.matches('.reqhdr-table, .hdr-table, .kv-table') || row.classList.contains('kvpad') || row.cells.length !== 2)) return null;
    var pair = null, item = null;
    var kv = cell && cell.closest('[data-kvid]');
    if(kv){
      var entry = KV_TABLES[kv.dataset.kvid];
      var index = Number(row.dataset.kvi);
      if(!row.hasAttribute('data-kvi') || !entry || entry.flow !== f || entry.side !== p.side || !Number.isInteger(index) || !entry.rows[index]) return null;
      var record = entry.rows[index];
      pair = [String(record.k == null ? '' : record.k), kvRowText(record)];
      item = pair[0] + '=' + pair[1];
    }else{
      var idx = Array.prototype.indexOf.call(row.parentElement.children, row);
      if(tab === 'headers' && (line || (table && table.classList.contains('reqhdr-table')))){
        pair = (p.side === 'req' ? reqHeaderPairs(f) : respHeaderPairs(f))[idx];
      }else if(tab === 'trailers' && table && table.classList.contains('hdr-table')){
        pair = (p.side === 'req' ? (f.reqTrailers || []) : (f.respTrailers || []))[idx];
      }else if(tab === 'cookies' && p.side === 'req' && table && table.classList.contains('kv-table')){
        pair = parseCookies(f)[idx];
        if(pair) item = pair[0] + '=' + pair[1];
      }else if(tab === 'setCookie' && p.side === 'resp' && table && table.classList.contains('hdr-table')){
        var headers = (f.respHeaders || []).filter(function(h){ return String(h[0] || '').toLowerCase() === 'set-cookie'; });
        var header = headers[idx];
        if(header){
          var raw = String(header[1] == null ? '' : header[1]);
          var semi = raw.indexOf(';'), nv = semi < 0 ? raw : raw.slice(0, semi), eq = nv.indexOf('=');
          pair = [eq < 0 ? nv : nv.slice(0, eq), raw];
          item = raw;
        }
      }
    }
    if(!pair) return null;
    var name = String(pair[0] == null ? '' : pair[0]), value = String(pair[1] == null ? '' : pair[1]);
    if(!name && !value) return null;
    var hit = textHit(e, cell || line, true);
    return { name:name, value:value, item:item == null ? name + ': ' + value : item,
      selected:hit ? selectedAt(row, hit) : '' };
  }
  function open(x, y, ctx){
    var m = menuEl(); if(!m) return;
    ctx.selectedId = String(state.selectedId || '');
    ctx.listTab = String(state.listTab || 'live');
    var out = menuRender([
      { label:QI18N.t('bc.copy_sel'), attr:{'data-b':'sel'}, when:function(c){ return !!c.selected; } },
      { label:QI18N.t('wp.copy_name'), attr:{'data-b':'name'}, when:function(c){ return !!(c.field && c.field.name); } },
      { label:QI18N.t('bc.copy_value'), attr:{'data-b':'value'}, when:function(c){ return !!(c.field && c.field.value); } },
      { label:QI18N.t('bc.copy_item'), attr:{'data-b':'item'}, when:function(c){ return !!c.field; } },
      { label:QI18N.t('bc.copy_all'), attr:{'data-b':'all'}, when:function(c){ return !c.image && !c.field; } },
      { label:QI18N.t('bc.save_as'), attr:{'data-b':'save'}, when:function(c){ return !c.field; } }
    ], ctx, { cls:'item' });
    if(!out.any) return;
    m.innerHTML = out.html;
    m.classList.add('show');
    ctxPlace(m, x, y, 8);
    m.querySelectorAll('[data-b]').forEach(function(el){
      el.onclick = function(ev){
        ev.stopPropagation();
        var act = el.dataset.b;
        if(window.LAYER) LAYER.closeById('bodyMenu'); else m.classList.remove('show');
        if(!stillCurrent(ctx)) return;
        if(act === 'sel'){ copyText(ctx.selected, QI18N.t('bc.copied_sel')); return; }
        if(ctx.field){
          if(act === 'name' || act === 'value' || act === 'item') copyText(ctx.field[act], QI18N.t('common.copied'));
          return;
        }
        if(ctx.image){
          if(act === 'save') { if(ctx.side === 'req') reqImgSave(ctx.flow); else imgSave(ctx.flow); }
          return;
        }
        copyCurrentWithFullBody(ctx.flow, ctx.side).then(function(text){
          if(!stillCurrent(ctx)) return;
          if(act === 'all') copyText(text, QI18N.t('common.copied'));
          else if(act === 'save') downloadText(text, ctx.flow);
        });
      };
    });
    if(window.LAYER) LAYER.sync();
  }
  function keyboard(target){
    if(target && target.closest && target.closest('#reqMore, #respMore')){
      var anchor = target.closest('#reqMore, #respMore'), rect = anchor.getBoundingClientRect();
      openDetMenu(rect.left, rect.bottom + 4);
      if(window.LAYER) LAYER.sync();
      return true;
    }
    var focusedPane = paneOf(target), sel = window.getSelection(), range = null;
    if(sel && !sel.isCollapsed && sel.rangeCount) range = sel.getRangeAt(0);
    var startEl = range && (range.startContainer.nodeType === Node.ELEMENT_NODE ? range.startContainer : range.startContainer.parentElement);
    var selectedPane = paneOf(startEl);
    if(selectedPane && (!selectedPane.el.contains(range.endContainer) || (focusedPane && focusedPane.el !== selectedPane.el))) selectedPane = null;
    if(!focusedPane && target !== document.body && target !== document.documentElement) selectedPane = null;
    var p = focusedPane || selectedPane;
    if(!p) return null;
    var f = state._detailCache, tab = p.side === 'req' ? state.reqTab : state.respTab;
    if(!f) return false;
    var view = viewOf(p.side, f), field = null, image = false, hit = null, selected = '', point = null;
    if(focusedPane && target.closest && target.closest('td, .rh-ln')){
      var rect = target.getBoundingClientRect();
      point = { target:target, clientX:rect.left + rect.width / 2, clientY:rect.top + rect.height / 2 };
      field = fieldAt(point, p, f, tab);
      if(field && range){
        var row = target.closest('tr, .rh-ln');
        if(row && row.contains(range.startContainer) && row.contains(range.endContainer)) field.selected = String(sel);
      }
    }
    if(!field && range && selectedPane && selectedPane.el === p.el){
      var root = range.commonAncestorContainer;
      var walker = document.createTreeWalker(root.nodeType === Node.TEXT_NODE ? root.parentNode : root, NodeFilter.SHOW_TEXT);
      var node;
      while((node = walker.nextNode())){
        if(!range.intersectsNode(node) || !p.el.contains(node) || !node.parentElement) continue;
        var from = node === range.startContainer ? range.startOffset : 0;
        var to = node === range.endContainer ? range.endOffset : node.length;
        var match = /\S/.exec(node.data.slice(from, to));
        if(!match) continue;
        var pos = from + match.index, charRange = document.createRange();
        charRange.setStart(node, pos); charRange.setEnd(node, pos + 1);
        var charRect = charRange.getBoundingClientRect();
        if(!charRect.width || !charRect.height) continue;
        point = { target:node.parentElement, clientX:charRect.left + charRect.width / 2, clientY:charRect.top + charRect.height / 2 };
        field = fieldAt(point, p, f, tab);
        if(field){ field.selected = String(sel); break; }
        if(tab === 'body' || tab === 'raw'){
          hit = textHit(point, p.el);
          if(hit && selectedAt(p.el, hit)){ selected = String(sel); break; }
        }
      }
    }
    if(!field && !hit && focusedPane && target.matches && target.matches('img.img-el') && tab === 'body' && view === 'image' && target.complete && target.naturalWidth){
      image = true;
      var ir = target.getBoundingClientRect();
      point = { clientX:ir.left, clientY:ir.bottom };
    }
    if(!field && !hit && !image) return false;
    var ctx = { side:p.side, tab:tab, view:view, flow:f,
      image:image, field:field, selected:field ? field.selected : selected };
    var cell = target && target.closest && target.closest('td');
    var row = cell && cell.closest('tr'), table = cell && cell.closest('table');
    keyboardFocus = { opener:target, ctx:ctx, rowIndex:row ? Array.prototype.indexOf.call(row.parentElement.children, row) : -1,
      colIndex:cell ? cell.cellIndex : -1, tableClass:table ? table.className : '', kvIndex:row && row.dataset.kvi };
    open(point.clientX, point.clientY, ctx);
    return true;
  }
  function captureRepaintFocus(nextFlow){
    var opener = document.activeElement, p = paneOf(opener), current = state._detailCache;
    if(!p || !current || !nextFlow || String(current.id) !== String(nextFlow.id)) return null;
    var cell = opener.closest('td'), row = cell && cell.closest('tr'), table = cell && cell.closest('table');
    if(!row || !table) return null;
    var tab = p.side === 'req' ? state.reqTab : state.respTab, rect = cell.getBoundingClientRect();
    var field = fieldAt({ target:cell, clientX:rect.left, clientY:rect.top }, p, current, tab);
    if(!field) return null;
    var ctx = { side:p.side, tab:tab, view:viewOf(p.side, current), flow:current,
      selectedId:String(state.selectedId || ''), listTab:String(state.listTab || 'live'), field:field };
    var saved = { opener:opener, ctx:ctx, rowIndex:Array.prototype.indexOf.call(row.parentElement.children, row),
      colIndex:cell.cellIndex, tableClass:table.className, kvIndex:row.dataset.kvi };
    return function(){ if(!keyboardFocus){ keyboardFocus = saved; restoreFocus(opener); } };
  }
  function restoreFocus(opener){
    var saved = keyboardFocus; keyboardFocus = null;
    if(!saved || saved.opener !== opener) return false;
    if(!stillCurrent(saved.ctx)) return true;
    if(opener && opener.isConnected){ opener.focus(); return true; }
    var pane = document.getElementById(saved.ctx.side === 'req' ? 'reqBody' : 'respBody');
    if(!pane) return true;
    if(saved.ctx.field && saved.rowIndex >= 0){
      var tables = pane.querySelectorAll('table');
      for(var i = 0; i < tables.length; i++){
        var table = tables[i];
        if(table.className !== saved.tableClass || !table.tBodies.length) continue;
        var row = saved.kvIndex != null ? table.querySelector('tr[data-kvi="' + saved.kvIndex + '"]') : table.tBodies[0].rows[saved.rowIndex];
        var cell = row && row.cells[saved.colIndex];
        if(!cell) continue;
        var rect = cell.getBoundingClientRect();
        var field = fieldAt({ target:cell, clientX:rect.left, clientY:rect.top }, { side:saved.ctx.side, el:pane }, state._detailCache, saved.ctx.tab);
        if(field && field.name === saved.ctx.field.name && field.value === saved.ctx.field.value && cell.getClientRects().length){ cell.focus(); return true; }
      }
    }
    if(pane.getClientRects().length) pane.focus();
    return true;
  }
  document.addEventListener('contextmenu', function(e){
    var p = paneOf(e.target);
    if(!p) return;
    var tab = p.side === 'req' ? state.reqTab : state.respTab;
    var f = state._detailCache;
    if(!f) return;
    var field = fieldAt(e, p, f, tab);
    if(!field && tab !== 'body' && tab !== 'raw') return;
    var view = viewOf(p.side, f), image = !field && tab === 'body' && view === 'image';
    var hit = null;
    if(field){
      // 字段表优先于正文子视图。
    }else if(image){
      var img = e.target.closest('img.img-el');
      if(!img || !p.el.contains(img) || !img.complete || !img.naturalWidth) return;
    }else{
      hit = textHit(e, p.el);
      if(!hit) return;
    }
    e.preventDefault();
    e.stopPropagation();
    open(e.clientX, e.clientY, { side:p.side, tab:tab, view:view, flow:f,
      image:image, field:field, selected:field ? field.selected : (hit ? selectedAt(p.el, hit) : '') });
  }, true);
  return { open:open, keyboard:keyboard, restoreFocus:restoreFocus, captureRepaintFocus:captureRepaintFocus, isOpen:function(){ var m = menuEl(); return !!(m && m.classList.contains('show')); } };
})();

