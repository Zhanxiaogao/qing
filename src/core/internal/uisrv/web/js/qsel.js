// ══════════════════════════════════════════════════════════════════════
// 统一下拉（QSEL）
// 为什么这么做：44 个原生 <select> 分属 11 种 class（高度 22~30 / 圆角 4~6 /
// 底色 bg·bg2·bg3 / 边框 line·hb），且原生弹层在 WebView2 里是系统面板，
// 暗色主题压不住。统一方案 = 原生 select 留 DOM 当真源（隐藏），触发器与浮层
// 全部自绘：option 增删 / selected / .value / onchange 全部照旧，60 多处既有
// 读写点一行都不用改。
// 挂载：静态位点在 init 里统一挂一次；动态重渲染的位点由渲染函数末尾调
// qsEnhance(root) 重新挂 —— 位点仍然显式可数，不靠 MutationObserver 魔法。
// 键盘：↑↓ / Home / End / Enter / Esc / Tab / 首字母定位。
// 搜索过滤：能力已内置（QSEL_SEARCH=false 时不渲染输入框），本轮按需求不展示。
// 视觉：浮层复用 D60 的 --qm-* 令牌；紧凑变体 .qsel-sm（24 高）。
// ══════════════════════════════════════════════════════════════════════
var QSEL_SEARCH = false;   // true 才渲染搜索框（本轮不显示）
var QSEL_CARET = qSvg('ui_chevron_down', 'qsel-car');
var _qsPop = null, _qsOpenSt = null, _qsRows = [], _qsHi = -1, _qsHookDone = false;
var _qsRenderedSel = null, _qsRenderedSig = '';
var _qsReg = new WeakMap();   // select → { btn, lbl }

function qsPopEl(){
  if(_qsPop && document.body.contains(_qsPop)) return _qsPop;
  var d = document.createElement('div');
  d.className = 'qsel-pop';
  d.id = 'qselPop';
  d.setAttribute('role', 'listbox');
  d.innerHTML = '<div class="qsel-scroll"><div class="qsel-items"></div></div>';
  document.body.appendChild(d);
  _qsPop = d;
  return d;
}

// 挂载入口：root 内所有 [data-qsel] 的原生 select 换成自绘壳（幂等）
function qsEnhance(root){
  var scope = root || document;
  if(!scope.querySelectorAll) return;
  var list = scope.querySelectorAll('select[data-qsel]');
  for(var i = 0; i < list.length; i++) qsMount(list[i]);
  qsHookValue();
}
window.qsEnhance = qsEnhance;

function qsMount(sel){
  if(!sel || _qsReg.has(sel) || !sel.parentNode) return;
  var btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'qsel-btn' + (sel.className ? ' ' + sel.className : '');
  if(sel.hasAttribute('data-qsel-sm')) btn.classList.add('qsel-sm');
  btn.setAttribute('role', 'combobox');
  btn.setAttribute('aria-haspopup', 'listbox');
  btn.setAttribute('aria-expanded', 'false');
  btn.setAttribute('aria-controls', 'qselPop');
  btn.innerHTML = '<span class="qsel-lbl"></span>' + QSEL_CARET;
  // 原 select 的内联样式（宽度 / min-width 等）原样带到触发器，布局不重排
  var st0 = sel.getAttribute('style');
  if(st0) btn.setAttribute('style', st0);
  sel.classList.add('qsel-hidden');
  sel.setAttribute('tabindex', '-1');
  sel.parentNode.insertBefore(btn, sel.nextSibling);
  // ：原生 select 已 display:none，`<label for="原id">` 点不动它了 ⇒ 触发器接管这个 id
  if(sel.id){
    btn.id = sel.id + '-qsel';
    Array.prototype.forEach.call(sel.labels || [], function(label){ if(label.htmlFor === sel.id) label.htmlFor = btn.id; });
  }
  if(sel.getAttribute('aria-label')) btn.setAttribute('aria-label', sel.getAttribute('aria-label'));
  if(sel.getAttribute('aria-labelledby')) btn.setAttribute('aria-labelledby', sel.getAttribute('aria-labelledby'));
  if(sel.title) btn.title = sel.title;
  var st = { sel: sel, btn: btn, lbl: btn.firstChild };
  _qsReg.set(sel, st);
  qsSync(st);
  btn.addEventListener('click', function(e){ e.stopPropagation(); qsToggle(st); });
  btn.addEventListener('keydown', function(e){ qsKey(e, st); });
  sel.addEventListener('change', function(){ qsSync(st); });
  // 选项被整体重建 / disabled / 语义 class 变化（值变化由 qsHookValue 里的 setter 兜）
  var mo = new MutationObserver(function(){
    if(_qsRenderedSel === sel) _qsRenderedSig = '';
    qsSync(st);
    if(_qsOpenSt === st) qsRender(st);
  });
  mo.observe(sel, { childList: true, subtree: true, attributes: true, attributeFilter: ['disabled', 'class'] });
  st.mo = mo;
}

var QSEL_METHOD_SET = { get:1, post:1, put:1, patch:1, delete:1, head:1, options:1, connect:1, trace:1 };
function qsMethodClassOf(val){
  var v = String(val || '').trim().toLowerCase();
  return QSEL_METHOD_SET[v] ? ('m-' + v) : '';
}
function qsIsMethodSel(sel){
  return !!(sel && (sel.hasAttribute('data-qsel-method') || sel.classList.contains('rest-method-sel')));
}

function qsSync(st){
  if(!st) return;
  if(st.tagName === 'SELECT') return qsSyncEl(st);
  var sel = st.sel;
  if(!sel) return;
  var o = sel.selectedOptions && sel.selectedOptions[0];
  var txt = (o ? String(o.textContent || '') : '') || t('qsel.empty');
  if(st.lbl.textContent !== txt) st.lbl.textContent = txt;
  var dis = !!sel.disabled;
  st.btn.disabled = dis;
  st.btn.classList.toggle('is-dis', dis);
  st.btn.classList.toggle('is-ph', !sel.value && !dis);
  var aria = sel.getAttribute('aria-label');
  if(aria) st.btn.setAttribute('aria-label', aria);
  var tip = sel.getAttribute('data-tip');
  if(tip) st.btn.setAttribute('data-tip', tip);
  // 同步原生 select 上的动态语义类（如方法配色 m-get / m-post 等），保留按钮自有状态类
  var keep = { 'qsel-btn':1, 'qsel-sm':1, 'on':1, 'is-dis':1, 'is-ph':1 };
  var next = {};
  if(sel.classList){
    for(var i = 0; i < sel.classList.length; i++){
      var c = sel.classList[i];
      if(c && c !== 'qsel-hidden') next[c] = 1;
    }
  }
  // 5 处共用 HTTP 方法下拉：根据当前选中值自动推导触发器方法配色类
  if(qsIsMethodSel(sel)){
    next['qsel-method'] = 1;
    for(var ck in next){ if(/^m-/.test(ck)) delete next[ck]; }
    var mc = qsMethodClassOf(o ? (o.value || o.textContent) : sel.value);
    if(mc) next[mc] = 1;
  }
  var cur = Array.prototype.slice.call(st.btn.classList);
  for(var j = 0; j < cur.length; j++){
    if(!keep[cur[j]] && !next[cur[j]]) st.btn.classList.remove(cur[j]);
  }
  for(var k in next){
    if(!st.btn.classList.contains(k)) st.btn.classList.add(k);
  }
}

function qsSyncEl(sel){ var st = _qsReg.get(sel); if(st) qsSync(st); }
window.qsSyncEl = qsSyncEl;

// 真源同步的最后一块拼图：代码里 `$('#x').value = v` 不会触发任何事件，
// 也不会改动 option 的 selected 属性（实测：MutationObserver 抓不到），
// 所以只包一层 setter。全仓只有这一个入口被赋值（没有 selectedIndex= 写法）。
function qsHookValue(){
  if(_qsHookDone) return;
  _qsHookDone = true;
  try{
    var proto = window.HTMLSelectElement && HTMLSelectElement.prototype;
    if(!proto) return;
    var d = Object.getOwnPropertyDescriptor(proto, 'value');
    if(d && d.set && d.configurable){
      Object.defineProperty(proto, 'value', {
        configurable: true, enumerable: d.enumerable, get: d.get,
        set: function(v){ var r = d.set.call(this, v); qsSyncEl(this); return r; }
      });
    }
  }catch(e){}
}

function qsOptionsSig(sel){
  var opts = sel.options;
  var isMethod = qsIsMethodSel(sel) ? 'M:' : 'N:';
  var parts = [isMethod, opts.length];
  for(var i = 0; i < opts.length; i++){
    var o = opts[i];
    var dis = o.disabled || (o.parentElement && o.parentElement.tagName === 'OPTGROUP' && o.parentElement.disabled);
    parts.push(o.hidden ? 'H' : ((dis ? 'D' : 'E') + '\x1f' + o.value + '\x1f' + o.textContent + '\x1f' + (o.className || '')));
  }
  return parts.join('\x1e');
}

function qsRender(st){
  var pop = qsPopEl();
  var box = pop.querySelector('.qsel-items');
  var opts = st.sel.options;
  var sig = qsOptionsSig(st.sel);
  st.btn.removeAttribute('aria-activedescendant');
  if(_qsRenderedSel === st.sel && _qsRenderedSig === sig && _qsRows.length){
    for(var r = 0; r < _qsRows.length; r++){
      var row = _qsRows[r];
      var roi = parseInt(row.getAttribute('data-oi'), 10);
      var ro = opts[roi];
      var isSel = !!(ro && ro.selected);
      row.classList.toggle('sel', isSel);
      row.setAttribute('aria-selected', isSel ? 'true' : 'false');
      var ckEl = row.firstChild;
      if(ckEl && ckEl.textContent !== (isSel ? '✓' : '')) ckEl.textContent = isSel ? '✓' : '';
    }
  } else {
    box.innerHTML = '';
    _qsRows = [];
    var frag = document.createDocumentFragment();
    var isMethod = qsIsMethodSel(st.sel);
    for(var i = 0; i < opts.length; i++){
      var o = opts[i];
      if(o.hidden) continue;
      var disabled = o.disabled || (o.parentElement && o.parentElement.tagName === 'OPTGROUP' && o.parentElement.disabled);
      var d = document.createElement('div');
      var extraCls = o.className ? (' ' + o.className) : '';
      if(isMethod){
        var omc = qsMethodClassOf(o.value || o.textContent);
        if(omc) extraCls += ' ' + omc;
      }
      d.className = 'qsel-item' + (o.selected ? ' sel' : '') + (disabled ? ' dis' : '') + extraCls;
      d.setAttribute('role', 'option');
      d.id = 'qsel-option-' + i;
      d.setAttribute('aria-disabled', disabled ? 'true' : 'false');
      d.setAttribute('aria-selected', o.selected ? 'true' : 'false');
      var ck = document.createElement('span'); ck.className = 'ck'; ck.textContent = o.selected ? '✓' : '';
      var tx = document.createElement('span'); tx.className = 'tx'; tx.textContent = o.textContent;
      d.appendChild(ck); d.appendChild(tx);
      d.setAttribute('data-oi', String(i));
      d.addEventListener('mouseenter', function(){ qsHiRow(_qsRows.indexOf(this), false); });
      d.addEventListener('click', function(e){
        var oi = parseInt(this.getAttribute('data-oi'), 10);
        var opt = st.sel.options[oi];
        if(opt && !opt.disabled && !(opt.parentElement && opt.parentElement.tagName === 'OPTGROUP' && opt.parentElement.disabled)) qsCommit(st, oi, e && e.detail === 0);
      });
      frag.appendChild(d);
      _qsRows.push(d);
    }
    box.appendChild(frag);
    _qsRenderedSel = st.sel;
    _qsRenderedSig = sig;
  }
  var start = 0;
  for(var k = 0; k < _qsRows.length; k++){ if(_qsRows[k].classList.contains('sel')){ start = k; break; } }
  var usable = qsUsableRows();
  qsHiRow(usable.indexOf(start) >= 0 ? start : (usable.length ? usable[0] : -1), true);
  qsSync(st);   // 防御：外部改了真源却没走 setter 时，打开这一刻也对一次
}

function qsHiRow(row, scroll){
  if(!_qsRows.length || row < 0){ _qsHi = -1; if(_qsOpenSt) _qsOpenSt.btn.removeAttribute('aria-activedescendant'); return; }
  for(var i = 0; i < _qsRows.length; i++) _qsRows[i].classList.remove('hi');
  _qsHi = Math.max(0, Math.min(row, _qsRows.length - 1));
  var el = _qsRows[_qsHi];
  el.classList.add('hi');
  if(_qsOpenSt) _qsOpenSt.btn.setAttribute('aria-activedescendant', el.id);
  if(scroll) el.scrollIntoView({ block: 'nearest' });
}

function qsOpenPop(st){
  if(st.sel.disabled) return;
  qsClosePop();
  _qsOpenSt = st;
  qsRender(st);
  var pop = qsPopEl();
  var r = st.btn.getBoundingClientRect();
  pop.style.minWidth = Math.max(120, Math.round(r.width)) + 'px';
  pop.style.visibility = 'hidden';
  pop.classList.add('on');
  qpickPlace(pop, st.btn);
  pop.style.visibility = '';
  st.btn.classList.add('on');
  st.btn.setAttribute('aria-expanded', 'true');
  if(window.LAYER) LAYER.sync();
}

function qsClosePop(){
  var st = _qsOpenSt;
  _qsOpenSt = null;
  _qsHi = -1;
  if(_qsPop) _qsPop.classList.remove('on');
  if(st){ st.btn.classList.remove('on'); st.btn.setAttribute('aria-expanded', 'false'); st.btn.removeAttribute('aria-activedescendant'); }
}

function qsDismiss(){ if(!window.LAYER || !LAYER.closeById('qselPop')) qsClosePop(); }
function qsToggle(st){ if(_qsOpenSt === st) qsDismiss(); else qsOpenPop(st); }

function qsCommit(st, oi, restoreFocus){
  st.sel.selectedIndex = oi;
  // 与用户手动选一致：派发 change，既有 onchange 逻辑照常执行
  st.sel.dispatchEvent(new Event('change', { bubbles: true }));
  qsSync(st);
  qsDismiss();
  if(restoreFocus !== false){
    try{ st.btn.focus(); }catch(e){}
  }
}

function qsUsableRows(){
  var out = [];
  for(var i = 0; i < _qsRows.length; i++){ if(!_qsRows[i].classList.contains('dis')) out.push(i); }
  return out;
}

function qsKey(e, st){
  var k = e.key, open = (_qsOpenSt === st);
  if(k === 'ArrowDown' || k === 'ArrowUp'){
    e.preventDefault(); e.stopPropagation();
    if(!open){ qsOpenPop(st); return; }
    var rows = qsUsableRows();
    if(!rows.length) return;
    qsHiRow(qpickMove(rows, _qsHi, k), true);
    return;
  }
  if(k === 'Home' || k === 'End'){
    if(!open) return;
    e.preventDefault(); e.stopPropagation();
    var r2 = qsUsableRows();
    if(r2.length) qsHiRow(k === 'Home' ? r2[0] : r2[r2.length - 1], true);
    return;
  }
  if(k === 'Enter' || k === ' '){
    e.preventDefault(); e.stopPropagation();
    if(!open){ qsOpenPop(st); return; }
    if(_qsHi >= 0 && _qsRows[_qsHi] && !_qsRows[_qsHi].classList.contains('dis')){
      var oi = parseInt(_qsRows[_qsHi].getAttribute('data-oi'), 10);
      qsCommit(st, oi);
    }
    return;
  }
  if(k === 'Escape'){ if(open){ e.preventDefault(); e.stopPropagation(); qsDismiss(); } return; }
  if(k === 'Tab'){ if(open) qsDismiss(); return; }
  if(k.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey){
    var ch = k.toLowerCase();
    var opts = st.sel.options, order = [];
    for(var i = 0; i < opts.length; i++){ if(!opts[i].disabled && !opts[i].hidden && !(opts[i].parentElement && opts[i].parentElement.tagName === 'OPTGROUP' && opts[i].parentElement.disabled)) order.push(i); }
    var from = 0;
    if(open && _qsHi >= 0){
      var curOi = parseInt(_qsRows[_qsHi].getAttribute('data-oi'), 10);
      from = order.indexOf(curOi) + 1;
    }
    var hit = -1;
    for(var j = 0; j < order.length; j++){
      var idx = order[(from + j) % order.length];
      if(String(opts[idx].textContent).toLowerCase().indexOf(ch) === 0){ hit = idx; break; }
    }
    if(hit >= 0){
      e.preventDefault();
      if(open){
        for(var m = 0; m < _qsRows.length; m++){
          if(parseInt(_qsRows[m].getAttribute('data-oi'), 10) === hit){ qsHiRow(m, true); break; }
        }
      }else{
        qsCommit(st, hit);
      }
    }
  }
}

function qpickMove(rows, current, key){
  if(!rows.length) return -1;
  if(key === 'Home') return rows[0];
  if(key === 'End') return rows[rows.length - 1];
  var pos = rows.indexOf(current);
  return rows[key === 'ArrowUp' ? (pos <= 0 ? rows.length - 1 : pos - 1) : (pos + 1) % rows.length];
}
function qpickPlace(pop, anchor){
  var r = anchor.getBoundingClientRect(), w = pop.offsetWidth, h = pop.offsetHeight;
  var y = r.bottom + 4;
  if(y + h > innerHeight - 8 && r.top - h - 4 > 8) y = r.top - h - 4;
  pop.style.left = Math.max(8, Math.min(r.left, innerWidth - w - 8)) + 'px';
  pop.style.top = Math.max(8, Math.min(y, innerHeight - h - 8)) + 'px';
}

// ══════════════════════════════════════════════════════════════════════
// 多选下拉（QMSEL）
// 复用 QSEL 的触发器与浮层视觉，只负责勾选交互；浮层由 LAYER 统一管理
// 点外关闭 / Esc / 互斥，避免业务侧自建 document 监听。
// ══════════════════════════════════════════════════════════════════════
var QMSEL = (function(){
  var _pop = null, _st = null, _rows = [], _hi = -1;
  function popEl(){
    if(_pop && document.body.contains(_pop)) return _pop;
    var d = document.createElement('div');
    d.id = 'qmselPop';
    d.className = 'qmsel-pop';
    d.setAttribute('role', 'listbox');
    d.setAttribute('aria-multiselectable', 'true');
    d.innerHTML = '<div class="qsel-scroll"><div class="qsel-items"></div></div>';
    document.body.appendChild(d);
    _pop = d;
    return d;
  }
  function selectedSet(st){
    try{ return (st && typeof st.selected === 'function' && st.selected()) || new Set(); }catch(e){ return new Set(); }
  }
  function setHi(idx, scroll){
    _rows = _pop ? Array.prototype.slice.call(_pop.querySelectorAll('.qsel-item')) : [];
    if(!_rows.length || idx < 0){
      _hi = -1;
      if(_st) _st.trigger.removeAttribute('aria-activedescendant');
      return;
    }
    for(var i = 0; i < _rows.length; i++) _rows[i].classList.remove('hi');
    _hi = Math.max(0, Math.min(idx, _rows.length - 1));
    var el = _rows[_hi];
    el.classList.add('hi');
    if(_st) _st.trigger.setAttribute('aria-activedescendant', el.id);
    if(scroll) el.scrollIntoView({ block: 'nearest' });
  }
  function render(){
    if(!_st) return;
    var p = popEl();
    p.setAttribute('aria-multiselectable', _st.singleSelect ? 'false' : 'true');
    var sc = p.querySelector('.qsel-scroll');
    var box = p.querySelector('.qsel-items');
    var top = sc ? sc.scrollTop : 0;
    box.innerHTML = '';
    _rows = [];
    var sel = selectedSet(_st);
    if(_st.items.length === 0 && _st.emptyText){
      var emp = document.createElement('div');
      emp.className = 'qsel-item dis qmsel-empty';
      emp.setAttribute('role', 'option');
      emp.setAttribute('aria-disabled', 'true');
      emp.textContent = _st.emptyText;
      box.appendChild(emp);
      if(sc) sc.scrollTop = 0;
      setHi(-1, false);
      return;
    }
    function addAll(){
      var d = document.createElement('div');
      d.className = 'qsel-item qmsel-all' + (sel.size === 0 ? ' sel' : '');
      d.id = 'qmsel-option-all';
      d.setAttribute('role', 'option');
      d.setAttribute('aria-selected', sel.size === 0 ? 'true' : 'false');
      var ck = document.createElement('span'); ck.className = 'ck'; ck.textContent = sel.size === 0 ? '✓' : '';
      var tx = document.createElement('span'); tx.className = 'tx'; tx.textContent = _st.allLabel || t('common.all');
      d.appendChild(ck); d.appendChild(tx);
      d.addEventListener('mouseenter', function(){ setHi(_rows.indexOf(d), false); });
      d.addEventListener('click', function(e){
        e.stopPropagation();
        if(!_st) return;
        if(typeof _st.onClearAll === 'function') _st.onClearAll();
        render();
        if(_st && _st.trigger){ try{ _st.trigger.focus(); }catch(err){} }
      });
      box.appendChild(d);
      _rows.push(d);
    }
    if(_st.allLabel){
      addAll();
      var sep = document.createElement('div');
      sep.className = 'qmsel-sep';
      box.appendChild(sep);
    }
    for(var i = 0; i < _st.items.length; i++){
      (function(item){
        var d = document.createElement('div');
        var on = sel.has(item.key);
        d.className = 'qsel-item' + (on ? ' sel' : '');
        d.id = 'qmsel-option-' + i;
        d.setAttribute('data-key', item.key);
        d.setAttribute('role', 'option');
        d.setAttribute('aria-selected', on ? 'true' : 'false');
        var ck = document.createElement('span'); ck.className = 'ck'; ck.textContent = on ? '✓' : '';
        var tx = document.createElement('span'); tx.className = 'tx'; tx.textContent = item.label;
        d.appendChild(ck); d.appendChild(tx);
        if(typeof _st.onDelete === 'function'){
          var del = document.createElement('button');
          del.type = 'button';
          del.className = 'qmsel-del';
          del.setAttribute('data-tip', t('common.delete'));
          del.setAttribute('aria-label', t('common.delete'));
          del.innerHTML = '<svg viewBox="0 0 24 24" fill="currentColor" width="12" height="12" aria-hidden="true"><use href="/web/icons/sprite.svg#ic_close"/></svg>';
          del.addEventListener('click', function(e){
            e.stopPropagation();
            e.preventDefault();
            if(_st && typeof _st.onDelete === 'function') _st.onDelete(item.key, item);
          });
          d.appendChild(del);
          d.addEventListener('contextmenu', function(e){
            e.preventDefault();
            e.stopPropagation();
            if(_st && typeof _st.onDelete === 'function') _st.onDelete(item.key, item);
          });
        }
        d.addEventListener('mouseenter', function(){ setHi(_rows.indexOf(d), false); });
        d.addEventListener('click', function(e){
          e.stopPropagation();
          if(!_st) return;
          if(typeof _st.onToggle === 'function') _st.onToggle(item.key);
          render();
          if(_st && _st.trigger){ try{ _st.trigger.focus(); }catch(err){} }
        });
        box.appendChild(d);
        _rows.push(d);
      })(_st.items[i]);
    }
    if(sc) sc.scrollTop = top;
    var start = -1;
    for(var k = 0; k < _rows.length; k++){
      if(_rows[k].classList.contains('sel') && !_rows[k].classList.contains('qmsel-all')){ start = k; break; }
    }
    if(start < 0){
      for(var j = 0; j < _rows.length; j++){
        if(_rows[j].classList.contains('sel')){ start = j; break; }
      }
    }
    setHi(start >= 0 ? start : (_rows.length ? 0 : -1), false);
  }
  function close(restoreFocus){
    var st = _st;
    _st = null; _hi = -1; _rows = [];
    if(_pop) _pop.classList.remove('on');
    if(st && st.trigger){
      st.trigger.classList.remove('on');
      st.trigger.setAttribute('aria-expanded', 'false');
      st.trigger.removeAttribute('aria-activedescendant');
      if(restoreFocus){ try{ st.trigger.focus(); }catch(e){} }
    }
  }
  function dismiss(restoreFocus){
    var st = _st;
    if(window.LAYER && LAYER.closeById('qmselPop')){
      if(restoreFocus && st && st.trigger){ try{ st.trigger.focus(); }catch(e){} }
      return;
    }
    close(restoreFocus);
  }
  function open(trigger, cfg){
    if(!trigger || !cfg) return;
    if(_st && !(window.LAYER && LAYER.closeById('qmselPop'))) close(false);
    _st = cfg;
    _st.trigger = trigger;
    var p = popEl();
    render();
    p.style.minWidth = Math.max(140, Math.round(trigger.getBoundingClientRect().width)) + 'px';
    p.classList.add('on');
    trigger.classList.add('on');
    trigger.setAttribute('aria-expanded', 'true');
    qpickPlace(p, trigger);
    if(window.LAYER) LAYER.sync();
  }
  function toggle(trigger, cfg){
    if(_st && _st.trigger === trigger){ dismiss(true); return; }
    open(trigger, cfg);
  }
  function key(e){
    if(!_st) return;
    var k = e.key;
    _rows = _pop ? Array.prototype.slice.call(_pop.querySelectorAll('.qsel-item')) : [];
    if(k === 'ArrowDown' || k === 'ArrowUp'){
      e.preventDefault(); e.stopPropagation();
      if(!_rows.length) return;
      var next = k === 'ArrowDown' ? (_hi + 1) % _rows.length : (_hi <= 0 ? _rows.length - 1 : _hi - 1);
      setHi(next, true);
      return;
    }
    if(k === 'Home' || k === 'End'){
      e.preventDefault(); e.stopPropagation();
      if(_rows.length) setHi(k === 'Home' ? 0 : _rows.length - 1, true);
      return;
    }
    if(k === 'Enter' || k === ' '){
      e.preventDefault(); e.stopPropagation();
      if(_hi >= 0 && _rows[_hi]) _rows[_hi].click();
      return;
    }
    if(k === 'Tab'){ dismiss(false); return; }
    if(k.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey){
      var ch = k.toLowerCase();
      var start = _hi >= 0 ? _hi + 1 : 0;
      for(var i = 0; i < _rows.length; i++){
        var row = _rows[(start + i) % _rows.length];
        var tx = row.querySelector('.tx');
        var text = tx ? String(tx.textContent || '') : '';
        if(text.toLowerCase().indexOf(ch) === 0){
          e.preventDefault();
          setHi(_rows.indexOf(row), true);
          break;
        }
      }
    }
  }
  return {
    open: open,
    close: close,
    toggle: toggle,
    refresh: render,
    key: key,
    isOpen: function(){ return !!_st; },
    trigger: function(){ return _st ? _st.trigger : null; }
  };
})();
window.QMSEL = QMSEL;

var _pickAnchor = null, _pickHi = -1, _pickRestore = null;
function pickClosed(){
  var m = document.getElementById('pickMenu'); if(m) m.classList.remove('show');
  if(_pickAnchor){ _pickAnchor.setAttribute('aria-expanded', 'false'); _pickAnchor.removeAttribute('aria-activedescendant'); }
  _pickAnchor = null; _pickHi = -1; _pickRestore = null;
}
function pickClose(restore){
  var focus = restore && _pickRestore;
  if(!window.LAYER || !LAYER.closeById('pickMenu')) pickClosed();
  if(focus) focus();
}
function pickHi(i){
  var m = document.getElementById('pickMenu'), rows = m ? Array.from(m.querySelectorAll('[role="option"]')) : [];
  rows.forEach(function(row){ row.classList.remove('hi'); });
  _pickHi = i;
  if(i >= 0 && rows[i]){ rows[i].classList.add('hi'); _pickAnchor.setAttribute('aria-activedescendant', rows[i].id); rows[i].scrollIntoView({block:'nearest'}); }
}
function pickOpen(anchor, restore){
  var m = document.getElementById('pickMenu');
  if(!m || !anchor) return;
  if(window.LAYER) LAYER.closeById('pickMenu');
  _pickAnchor = anchor; _pickRestore = restore;
  m.setAttribute('role','listbox'); m.setAttribute('aria-multiselectable','true');
  anchor.setAttribute('role','combobox'); anchor.setAttribute('aria-haspopup','listbox'); anchor.setAttribute('aria-controls','pickMenu'); anchor.setAttribute('aria-expanded','true');
  Array.from(m.querySelectorAll('.item')).forEach(function(row,i){
    row.id = 'pick-option-' + i; row.setAttribute('role','option');
    row.setAttribute('aria-selected', row.querySelector('.tick') && row.querySelector('.tick').textContent.trim() === '✓' ? 'true' : 'false');
    if(row.classList.contains('disabled')) row.setAttribute('aria-disabled','true');
    row.onmouseenter = function(){ if(!row.classList.contains('disabled')) pickHi(i); };
  });
  m.classList.add('show'); qpickPlace(m, anchor);
  var rows = Array.from(m.querySelectorAll('[role="option"]'));
  var first = rows.findIndex(function(row){ return !row.classList.contains('disabled'); });
  pickHi(first); anchor.focus();
  if(window.LAYER) LAYER.sync();
}
function pickKey(e){
  var m = document.getElementById('pickMenu'); if(!m || !m.classList.contains('show')) return false;
  var rows = Array.from(m.querySelectorAll('[role="option"]')), usable = [];
  rows.forEach(function(row,i){ if(!row.classList.contains('disabled')) usable.push(i); });
  if(['ArrowDown','ArrowUp','Home','End'].indexOf(e.key) >= 0){ e.preventDefault(); pickHi(qpickMove(usable, _pickHi, e.key)); return true; }
  if(e.key === 'Enter' || e.key === ' '){ e.preventDefault(); if(_pickHi >= 0 && rows[_pickHi] && !rows[_pickHi].classList.contains('disabled')) rows[_pickHi].click(); return true; }
  if(e.key === 'Tab'){ pickClose(false); return true; }
  return false;
}

// ══════════════════════════════════════════════════════════════════════
// 全站统一基础控件扩展（QRANGE / QCOMBO / QTIME / QCOLOR）
//
// ══════════════════════════════════════════════════════════════════════

// 1) QRANGE：同步任意 input[type=range] 的已滑进度百分比 --qrange-pct
var QRANGE = (function(){
  function sync(el){
    if(!el || el.tagName !== 'INPUT' || el.type !== 'range') return;
    var min = parseFloat(el.min); if(!isFinite(min)) min = 0;
    var max = parseFloat(el.max); if(!isFinite(max)) max = 100;
    var val = parseFloat(el.value); if(!isFinite(val)) val = min;
    var pct = max > min ? Math.max(0, Math.min(100, ((val - min) / (max - min)) * 100)) : 0;
    el.style.setProperty('--qrange-pct', pct.toFixed(2) + '%');
  }
  function scan(root){
    var sc = root || document;
    if(!sc.querySelectorAll) return;
    var list = sc.querySelectorAll('input[type="range"]');
    for(var i = 0; i < list.length; i++) sync(list[i]);
  }
  document.addEventListener('input', function(e){
    if(e.target && e.target.tagName === 'INPUT' && e.target.type === 'range') sync(e.target);
  }, true);
  return { sync: sync, scan: scan };
})();
window.QRANGE = QRANGE;

// 2) QCOMBO：可编辑下拉组合框（替代原生 <datalist>，保留自由输入并走 LAYER）
var QCOMBO = (function(){
  var _pop = null, _st = null, _rows = [], _hi = -1, _picking = false;
  function popEl(){
    if(_pop && document.body.contains(_pop)) return _pop;
    var d = document.createElement('div');
    d.id = 'qcomboPop';
    d.className = 'qcombo-pop';
    d.setAttribute('role', 'listbox');
    d.innerHTML = '<div class="qsel-scroll"><div class="qsel-items"></div></div>';
    document.body.appendChild(d);
    _pop = d;
    return d;
  }
  function hi(i){
    for(var k = 0; k < _rows.length; k++) _rows[k].classList.remove('hi');
    _hi = i;
    if(i >= 0 && _rows[i]){
      _rows[i].classList.add('hi');
      _rows[i].scrollIntoView({ block: 'nearest' });
    }
  }
  function close(){
    if(_pop){
      _pop.classList.remove('on');
      _pop.classList.remove('wide');
    }
    if(_st){
      _st.wrap.classList.remove('on');
      _st.btn.setAttribute('aria-expanded', 'false');
    }
    _st = null; _rows = []; _hi = -1;
  }
  function optValOf(opt){
    return (opt && typeof opt === 'object') ? String(opt.value || '') : String(opt || '');
  }
  function render(st){
    var p = popEl();
    p.classList.toggle('wide', !!st.wide);
    var box = p.querySelector('.qsel-items');
    box.innerHTML = '';
    _rows = [];
    var cur = String(st.input.value || '').trim().toUpperCase();
    for(var i = 0; i < st.options.length; i++){
      (function(opt){
        var isObj = !!(opt && typeof opt === 'object');
        var r = document.createElement('div');
        r.className = 'qsel-item';
        if(isObj && opt.empty){
          r.className = 'qsel-item gw-app-empty';
          r.setAttribute('aria-disabled', 'true');
          r.textContent = String(opt.label || '');
          box.appendChild(r);
          return;
        }
        var val = optValOf(opt);
        var label = isObj ? String(opt.label || val) : val;
        var sub = isObj ? String(opt.sub || '') : '';
        var mc = qsMethodClassOf(val);
        if(st.isMethod && mc) r.classList.add(mc);
        if(isObj && (opt.iconHtml || sub)) r.classList.add('gw-app-opt');
        var isSel = cur !== '' && cur === val.toUpperCase();
        if(isSel) r.classList.add('sel');
        r.setAttribute('role', 'option');
        r.setAttribute('aria-selected', isSel ? 'true' : 'false');
        r.innerHTML = '<span class="ck">' + (isSel ? '✓' : '') + '</span>'
          + (isObj && opt.iconHtml ? opt.iconHtml : '')
          + '<span class="tx"></span>'
          + (sub ? '<span class="gw-app-sub"></span>' : '');
        r.querySelector('.tx').textContent = label;
        if(sub) r.querySelector('.gw-app-sub').textContent = sub;
        r.addEventListener('mousedown', function(e){ e.preventDefault(); });
        r.addEventListener('mouseenter', function(){ hi(_rows.indexOf(r)); });
        r.addEventListener('click', function(){
          _picking = true;
          try{
            st.input.value = val;
            st.input.dispatchEvent(new Event('input', { bubbles: true }));
            st.input.dispatchEvent(new Event('change', { bubbles: true }));
            if(window.LAYER) LAYER.closeById('qcomboPop'); else close();
            st.input.focus();
          } finally {
            _picking = false;
          }
        });
        box.appendChild(r);
        _rows.push(r);
      })(st.options[i]);
    }
    var selIdx = -1;
    for(var j = 0; j < _rows.length; j++){ if(_rows[j].classList.contains('sel')){ selIdx = j; break; } }
    hi(selIdx >= 0 ? selIdx : (_rows.length ? 0 : -1));
  }
  function open(st){
    var p = popEl();
    if(_st === st && p.classList.contains('on')) return;
    if(window.LAYER) LAYER.closeById('qcomboPop');
    _st = st;
    st.wrap.classList.add('on');
    st.btn.setAttribute('aria-expanded', 'true');
    render(st);
    p.style.minWidth = Math.max(104, Math.round(st.wrap.getBoundingClientRect().width)) + 'px';
    p.classList.add('on');
    qpickPlace(p, st.wrap);
    if(window.LAYER) LAYER.sync();
  }
  function mount(input, options, cfg){
    if(!input || input.dataset.qcomboMounted === '1' || !input.parentNode) return;
    input.dataset.qcomboMounted = '1';
    input.removeAttribute('list');
    var wrap = document.createElement('span');
    wrap.className = 'qcombo';
    input.parentNode.insertBefore(wrap, input);
    wrap.appendChild(input);
    var btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'qcombo-car';
    btn.tabIndex = -1;
    btn.setAttribute('aria-label', t('qsel.expand_options'));
    btn.setAttribute('aria-expanded', 'false');
    btn.innerHTML = qSvg('ui_chevron_down');
    wrap.appendChild(btn);
    var st = { input: input, wrap: wrap, btn: btn, options: options || [], isMethod: !!(cfg && cfg.isMethod), wide: !!(cfg && cfg.wide) };
    btn.addEventListener('click', function(e){
      e.stopPropagation();
      if(_st === st && _pop && _pop.classList.contains('on')){
        if(window.LAYER) LAYER.closeById('qcomboPop'); else close();
      }else{
        open(st);
        input.focus();
      }
    });
    input.addEventListener('keydown', function(e){
      var isOpen = _st === st && _pop && _pop.classList.contains('on');
      if(e.key === 'ArrowDown'){
        e.preventDefault();
        if(!isOpen){ open(st); return; }
        if(_rows.length) hi((_hi + 1) % _rows.length);
      }else if(e.key === 'ArrowUp'){
        if(!isOpen) return;
        e.preventDefault();
        if(_rows.length) hi(_hi <= 0 ? _rows.length - 1 : _hi - 1);
      }else if(e.key === 'Enter' && isOpen && _hi >= 0 && _rows[_hi]){
        e.preventDefault();
        _rows[_hi].click();
      }else if(e.key === 'Tab' && isOpen){
        if(window.LAYER) LAYER.closeById('qcomboPop'); else close();
      }
    });
  }
  function suggest(input, optionsOrFn, cfg){
    if(!input || input.dataset.qsuggestBound === '1') return;
    input.dataset.qsuggestBound = '1';
    input.classList.add('qcombo-anchor');
    cfg = cfg || {};
    var st = { input: input, wrap: input, btn: { setAttribute: function(){} }, options: [], isMethod: false, wide: !!cfg.wide };
    function getRaw(){
      var raw = (typeof optionsOrFn === 'function') ? optionsOrFn() : optionsOrFn;
      return Array.isArray(raw) ? raw : [];
    }
    function refresh(){
      if(_picking) return;
      var q = String(input.value || '').trim().toLowerCase();
      var raw = getRaw();
      var list = q ? raw.filter(function(x){
        if(x && typeof x === 'object'){
          var hay = String(x.search || ((x.label || '') + ' ' + (x.value || '') + ' ' + (x.sub || ''))).toLowerCase();
          return hay.indexOf(q) >= 0;
        }
        return String(x).toLowerCase().indexOf(q) >= 0;
      }) : raw.slice();
      if(!list.length){
        var emptyTxt = (typeof cfg.emptyText === 'function') ? cfg.emptyText() : (cfg.emptyText || '');
        if(emptyTxt){
          st.options = [{ empty: true, label: emptyTxt }];
        } else {
          st.options = [];
          if(_st === st){ if(window.LAYER) LAYER.closeById('qcomboPop'); else close(); }
          return;
        }
      } else {
        st.options = list;
      }
      if(_st === st && _pop && _pop.classList.contains('on')){
        render(st);
        qpickPlace(_pop, input);
      }else{
        open(st);
      }
    }
    input._qsuggestRefresh = refresh;
    input.addEventListener('focus', refresh);
    input.addEventListener('click', refresh);
    input.addEventListener('input', refresh);
    input.addEventListener('keydown', function(e){
      var isOpen = _st === st && _pop && _pop.classList.contains('on');
      if(e.key === 'ArrowDown'){
        e.preventDefault();
        if(!isOpen){ refresh(); return; }
        if(_rows.length) hi((_hi + 1) % _rows.length);
      }else if(e.key === 'ArrowUp'){
        if(!isOpen) return;
        e.preventDefault();
        if(_rows.length) hi(_hi <= 0 ? _rows.length - 1 : _hi - 1);
      }else if(e.key === 'Enter' && isOpen && _hi >= 0 && _rows[_hi]){
        e.preventDefault();
        _rows[_hi].click();
      }else if(e.key === 'Tab' && isOpen){
        if(window.LAYER) LAYER.closeById('qcomboPop'); else close();
      }
    });
  }
  function refreshOpen(){
    if(_st && _pop && _pop.classList.contains('on') && _st.input && typeof _st.input._qsuggestRefresh === 'function'){
      _st.input._qsuggestRefresh();
    }
  }
  return { mount: mount, suggest: suggest, close: close, refreshOpen: refreshOpen };
})();
window.QCOMBO = QCOMBO;

// 3) QTIME：自绘时:分浮层（替代原生 input[type=time]，保持原 input.value 为真源）
var QTIME = (function(){
  var _pop = null, _st = null, _map = new WeakMap();
  var CLOCK_SVG = '<svg class="qtime-ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3.2 2"/></svg>';
  function pad2(n){ return n < 10 ? ('0' + n) : String(n); }
  function parseHM(v){
    var m = /^(\d{1,2}):(\d{1,2})/.exec(String(v || '').trim());
    if(!m) return { h: -1, m: -1 };
    var hh = Math.max(0, Math.min(23, parseInt(m[1], 10)));
    var mm = Math.max(0, Math.min(59, parseInt(m[2], 10)));
    return { h: hh, m: mm };
  }
  function popEl(){
    if(_pop && document.body.contains(_pop)) return _pop;
    var d = document.createElement('div');
    d.id = 'qtimePop';
    d.className = 'qtime-pop';
    d.innerHTML =
      '<div class="qtime-cols">' +
        '<div><div class="qtime-col-hd">' + t('qsel.hour') + '</div><div class="qtime-col" data-qt-col="h"></div></div>' +
        '<div><div class="qtime-col-hd">' + t('qsel.minute') + '</div><div class="qtime-col" data-qt-col="m"></div></div>' +
      '</div>';
    document.body.appendChild(d);
    _pop = d;
    return d;
  }
  function sync(input){
    var st = _map.get(input);
    if(!st) return;
    var hm = parseHM(input.value);
    var txt = (hm.h >= 0 && hm.m >= 0) ? (pad2(hm.h) + ':' + pad2(hm.m)) : t('qsel.pick_time');
    st.lbl.textContent = txt;
    st.btn.classList.toggle('is-ph', hm.h < 0);
    st.btn.disabled = !!input.disabled;
    st.btn.classList.toggle('is-dis', !!input.disabled);
  }
  function close(){
    if(_pop) _pop.classList.remove('on');
    if(_st){
      _st.btn.classList.remove('on');
      _st.btn.setAttribute('aria-expanded', 'false');
    }
    _st = null;
  }
  function render(st){
    var p = popEl();
    var hCol = p.querySelector('[data-qt-col="h"]');
    var mCol = p.querySelector('[data-qt-col="m"]');
    var hm = parseHM(st.input.value);
    var curH = hm.h >= 0 ? hm.h : 9;
    var curM = hm.m >= 0 ? hm.m : 0;
    function commit(nh, nm){
      st.input.value = pad2(nh) + ':' + pad2(nm);
      sync(st.input);
      st.input.dispatchEvent(new Event('input', { bubbles: true }));
      st.input.dispatchEvent(new Event('change', { bubbles: true }));
    }
    hCol.innerHTML = '';
    for(var h = 0; h < 24; h++){
      (function(hh){
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'qtime-item' + (hm.h === hh ? ' sel' : '');
        b.textContent = pad2(hh);
        b.addEventListener('click', function(){
          var latest = parseHM(st.input.value);
          commit(hh, latest.m >= 0 ? latest.m : curM);
          render(st);
        });
        hCol.appendChild(b);
      })(h);
    }
    mCol.innerHTML = '';
    for(var m = 0; m < 60; m++){
      (function(mm){
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'qtime-item' + (hm.m === mm ? ' sel' : '');
        b.textContent = pad2(mm);
        b.addEventListener('click', function(e){
          var latest = parseHM(st.input.value);
          commit(latest.h >= 0 ? latest.h : curH, mm);
          if(window.LAYER) LAYER.closeById('qtimePop'); else close();
          if(e && e.detail === 0){ try{ st.btn.focus(); }catch(err){} }
        });
        mCol.appendChild(b);
      })(m);
    }
    var selH = hCol.querySelector('.sel'), selM = mCol.querySelector('.sel');
    if(selH) selH.scrollIntoView({ block: 'center' });
    if(selM) selM.scrollIntoView({ block: 'center' });
  }
  function open(st){
    var p = popEl();
    if(_st === st && p.classList.contains('on')){
      if(window.LAYER) LAYER.closeById('qtimePop'); else close();
      return;
    }
    if(window.LAYER) LAYER.closeById('qtimePop');
    _st = st;
    st.btn.classList.add('on');
    st.btn.setAttribute('aria-expanded', 'true');
    p.classList.add('on');
    render(st);
    qpickPlace(p, st.btn);
    if(window.LAYER) LAYER.sync();
  }
  function mount(input){
    if(!input || _map.has(input) || !input.parentNode) return;
    if(input.type === 'time') input.type = 'text';
    input.classList.add('qtime-hidden');
    input.setAttribute('tabindex', '-1');
    var btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'qsel-btn qtime-btn';
    btn.setAttribute('aria-haspopup', 'dialog');
    btn.setAttribute('aria-expanded', 'false');
    btn.innerHTML = CLOCK_SVG + '<span class="qsel-lbl"></span>' + QSEL_CARET;
    input.parentNode.insertBefore(btn, input.nextSibling);
    var st = { input: input, btn: btn, lbl: btn.querySelector('.qsel-lbl') };
    _map.set(input, st);
    sync(input);
    btn.addEventListener('click', function(e){ e.stopPropagation(); open(st); });
    btn.addEventListener('keydown', function(e){
      if(e.key === 'Enter' || e.key === ' ' || e.key === 'ArrowDown'){
        e.preventDefault(); open(st);
      }
    });
    input.addEventListener('change', function(){ sync(input); });
    var desc = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value');
    if(desc && desc.set && desc.get){
      Object.defineProperty(input, 'value', {
        configurable: true,
        get: function(){ return desc.get.call(this); },
        set: function(v){ desc.set.call(this, v); sync(this); }
      });
    }
  }
  return { mount: mount, sync: sync, close: close };
})();
window.QTIME = QTIME;

// 4) QCOLOR：自绘 HSV 2D 色板 + 色相滑条 + HEX 输入浮层（替代原生 input[type=color]）
var QCOLOR = (function(){
  var _pop = null, _anchor = null, _onChange = null;
  var _h = 38, _s = 0.8, _v = 0.99;

  function clamp(n, a, b){ return Math.max(a, Math.min(b, n)); }
  function hex2rgb(hex){
    var m = /^#?([0-9a-f]{6})$/i.exec(String(hex || '').trim());
    if(!m) return null;
    var n = parseInt(m[1], 16);
    return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
  }
  function rgb2hex(r, g, b){
    function h2(x){ var s = clamp(Math.round(x), 0, 255).toString(16); return s.length < 2 ? ('0' + s) : s; }
    return '#' + h2(r) + h2(g) + h2(b);
  }
  function rgb2hsv(r, g, b){
    r /= 255; g /= 255; b /= 255;
    var mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn;
    var h = 0;
    if(d > 0){
      if(mx === r) h = ((g - b) / d + (g < b ? 6 : 0)) * 60;
      else if(mx === g) h = ((b - r) / d + 2) * 60;
      else h = ((r - g) / d + 4) * 60;
    }
    var s = mx === 0 ? 0 : d / mx;
    return { h: h, s: s, v: mx };
  }
  function hsv2rgb(h, s, v){
    var c = v * s, x = c * (1 - Math.abs(((h / 60) % 2) - 1)), m = v - c;
    var r = 0, g = 0, b = 0;
    if(h < 60){ r = c; g = x; }
    else if(h < 120){ r = x; g = c; }
    else if(h < 180){ g = c; b = x; }
    else if(h < 240){ g = x; b = c; }
    else if(h < 300){ r = x; b = c; }
    else { r = c; b = x; }
    return { r: (r + m) * 255, g: (g + m) * 255, b: (b + m) * 255 };
  }
  function curHex(){
    var rgb = hsv2rgb(_h, _s, _v);
    return rgb2hex(rgb.r, rgb.g, rgb.b);
  }
  function updateUI(skipHexInput){
    if(!_pop) return;
    var inp = _pop.querySelector('.qcolor-hex');
    var pure = hsv2rgb(_h, 1, 1);
    var hx = curHex();
    _pop.style.setProperty('--qc-pure', rgb2hex(pure.r, pure.g, pure.b));
    _pop.style.setProperty('--qc-x', (_s * 100).toFixed(2) + '%');
    _pop.style.setProperty('--qc-y', ((1 - _v) * 100).toFixed(2) + '%');
    _pop.style.setProperty('--qc-hx', ((_h / 360) * 100).toFixed(2) + '%');
    _pop.style.setProperty('--qc-hex', hx);
    if(!skipHexInput) inp.value = hx.toUpperCase();
  }
  function emit(){
    var hx = curHex();
    if(typeof _onChange === 'function') _onChange(hx);
  }
  function popEl(){
    if(_pop && document.body.contains(_pop)) return _pop;
    var d = document.createElement('div');
    d.id = 'qcolorPop';
    d.className = 'qcolor-pop';
    d.innerHTML =
      '<div class="qcolor-sv"><div class="qcolor-dot"></div></div>' +
      '<div class="qcolor-hue"><div class="qcolor-hdot"></div></div>' +
      '<div class="qcolor-foot">' +
        '<span class="qcolor-sw"></span>' +
        '<input class="finput qcolor-hex" type="text" maxlength="7" spellcheck="false" placeholder="#FCB334" aria-label="' + t('qsel.hex_color') + '">' +
      '</div>';
    document.body.appendChild(d);
    var sv = d.querySelector('.qcolor-sv');
    var hue = d.querySelector('.qcolor-hue');
    var inp = d.querySelector('.qcolor-hex');

    function dragSV(ev){
      var r = sv.getBoundingClientRect();
      _s = clamp((ev.clientX - r.left) / r.width, 0, 1);
      _v = clamp(1 - (ev.clientY - r.top) / r.height, 0, 1);
      updateUI(false); emit();
    }
    sv.addEventListener('pointerdown', function(ev){
      ev.preventDefault();
      if(sv.setPointerCapture) sv.setPointerCapture(ev.pointerId);
      dragSV(ev);
      function onMove(e){ dragSV(e); }
      function onUp(){
        sv.removeEventListener('pointermove', onMove);
        sv.removeEventListener('pointerup', onUp);
        sv.removeEventListener('pointercancel', onUp);
      }
      sv.addEventListener('pointermove', onMove);
      sv.addEventListener('pointerup', onUp);
      sv.addEventListener('pointercancel', onUp);
    });

    function dragHue(ev){
      var r = hue.getBoundingClientRect();
      _h = clamp((ev.clientX - r.left) / r.width, 0, 1) * 360;
      if(_h >= 360) _h = 359.9;
      updateUI(false); emit();
    }
    hue.addEventListener('pointerdown', function(ev){
      ev.preventDefault();
      if(hue.setPointerCapture) hue.setPointerCapture(ev.pointerId);
      dragHue(ev);
      function onMove(e){ dragHue(e); }
      function onUp(){
        hue.removeEventListener('pointermove', onMove);
        hue.removeEventListener('pointerup', onUp);
        hue.removeEventListener('pointercancel', onUp);
      }
      hue.addEventListener('pointermove', onMove);
      hue.addEventListener('pointerup', onUp);
      hue.addEventListener('pointercancel', onUp);
    });

    inp.addEventListener('input', function(){
      var raw = String(inp.value || '').trim();
      if(raw && raw[0] !== '#') raw = '#' + raw;
      var rgb = hex2rgb(raw);
      if(!rgb) return;
      var hsv = rgb2hsv(rgb.r, rgb.g, rgb.b);
      _h = hsv.h; _s = hsv.s; _v = hsv.v;
      updateUI(true); emit();
    });
    _pop = d;
    return d;
  }
  function close(){
    if(_pop) _pop.classList.remove('on');
    if(_anchor){
      _anchor.classList.remove('on');
      _anchor.setAttribute('aria-expanded', 'false');
    }
    _anchor = null;
  }
  function open(anchor, initialHex, onChange){
    var p = popEl();
    if(_anchor === anchor && p.classList.contains('on')){
      if(window.LAYER) LAYER.closeById('qcolorPop'); else close();
      return;
    }
    if(window.LAYER) LAYER.closeById('qcolorPop');
    _anchor = anchor;
    _onChange = onChange;
    var rgb = hex2rgb(initialHex) || { r: 252, g: 179, b: 52 };
    var hsv = rgb2hsv(rgb.r, rgb.g, rgb.b);
    _h = hsv.h; _s = hsv.s; _v = hsv.v;
    anchor.classList.add('on');
    anchor.setAttribute('aria-expanded', 'true');
    p.classList.add('on');
    updateUI(false);
    qpickPlace(p, anchor);
    if(window.LAYER) LAYER.sync();
  }
  return { open: open, close: close };
})();
window.QCOLOR = QCOLOR;

// 5) 自动挂载全站固定位点（#rpdMethod 组合框、#setAiTaskDailyAt 时间选择器）
(function bootUnifiedNativeControls(){
  function run(){
    var rpdM = document.getElementById('rpdMethod');
    if(rpdM) QCOMBO.mount(rpdM, ['GET','POST','PUT','PATCH','DELETE','HEAD','OPTIONS'], { isMethod: true });
    var dailyAt = document.getElementById('setAiTaskDailyAt');
    if(dailyAt) QTIME.mount(dailyAt);
    QRANGE.scan(document);
  }
  if(document.readyState === 'loading') document.addEventListener('DOMContentLoaded', run);
  else run();
})();

