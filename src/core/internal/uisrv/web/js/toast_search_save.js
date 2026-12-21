// 统一轻提示；动作期间暂停消失，替换后的提示不受旧回调影响。
function hideToast(){
  var t = $('#toast'); if(!t) return;
  clearTimeout(t._t); t._t = null; t._toast = null;
  var action = t.querySelector('.t-act'); if(action) action.disabled = true;
  t.classList.remove('show');
}
function toast(msg, opts){
  var t = $('#toast'); if(!t) return;
  var act = opts && opts.act, label = act && act.label ? String(act.label) : '';
  var callback = act && act.onClick, text = String(msg == null ? '' : msg);
  var ms = (opts && opts.ms) || (label ? 3000 : 1800);
  function arm(){
    clearTimeout(t._t);
    t._t = setTimeout(function(){
      var b = t.querySelector('.t-act');
      if(b && (document.activeElement === b || b.matches(':hover'))){ arm(); return; }
      hideToast();
    }, ms);
  }
  if(t._toast && t.classList.contains('show') && t._toast.text === text && t._toast.label === label){
    t._toast.callback = callback;
    var active = t.querySelector('.t-act');
    if(!active || (document.activeElement !== active && !active.matches(':hover'))) arm();
    return;
  }
  clearTimeout(t._t);
  var token = { text:text, label:label, callback:callback, fired:false };
  t._toast = token;
  t.textContent = '';
  var sp = document.createElement('span'); sp.textContent = text; t.appendChild(sp);
  if(label){
    var b = document.createElement('button');
    b.type = 'button'; b.className = 't-act'; b.textContent = label;
    b.onclick = function(){
      if(token.fired || t._toast !== token) return;
      token.fired = true; b.disabled = true;
      hideToast();
      try{ if(typeof token.callback === 'function') token.callback(); }catch(e){}
    };
    b.onmouseenter = b.onfocus = function(){ if(t._toast === token) clearTimeout(t._t); };
    b.onmouseleave = b.onblur = function(){ if(t._toast === token && document.activeElement !== b && !b.matches(':hover')) arm(); };
    t.appendChild(b);
  }
  t.classList.add('show');
  arm();
}

// 统一逻辑禁用：需要向用户告知「为何不可点」的按钮，使用 aria-disabled="true" 保留点击事件，
// 配合捕获阶段拦截统一弹出简短专业 toast，彻底消除“灰按钮点了没任何反应”的问题。
function setBtnDisabled(btn, disabled, reason){
  if(!btn) return;
  if(disabled){
    if(reason){
      btn.disabled = false;
      btn.setAttribute('aria-disabled', 'true');
      btn.dataset.disReason = String(reason);
      btn.dataset.disTitlePrev = btn.getAttribute('title') || '';
      btn.title = String(reason);
    }else{
      btn.disabled = true;
      btn.removeAttribute('aria-disabled');
      delete btn.dataset.disReason;
    }
  }else{
    btn.disabled = false;
    btn.removeAttribute('aria-disabled');
    if(btn.dataset.disReason !== undefined){
      if(btn.title === btn.dataset.disReason){
        if(btn.dataset.disTitlePrev) btn.title = btn.dataset.disTitlePrev;
        else btn.removeAttribute('title');
      }
      delete btn.dataset.disReason;
      delete btn.dataset.disTitlePrev;
    }
  }
}
window.setBtnDisabled = setBtnDisabled;
if(typeof document !== 'undefined' && !window.__qingAriaDisGuard){
  window.__qingAriaDisGuard = true;
  document.addEventListener('click', function(e){
    var b = e.target && e.target.closest ? e.target.closest('button[aria-disabled="true"], [role="button"][aria-disabled="true"]') : null;
    if(!b) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    var why = (b.dataset && b.dataset.disReason) || b.getAttribute('title') || t('common.action_unavailable');
    if(typeof toast === 'function') toast(why, { ms: 2600 });
  }, true);
}

// 搜索输入共享行为：保留原输入及业务事件，统一清空与输入法提交。
var QSEARCH = (function(){
  var entries = new WeakMap();
  var valueDescriptor = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value');
  function refresh(input){
    var st = entries.get(input); if(!st) return;
    st.button.hidden = !input.value || input.disabled;
    st.button.disabled = input.disabled;
  }
  function mount(input){
    if(!input || entries.has(input) || !input.parentNode) return;
    var button = document.createElement('button');
    button.type = 'button'; button.className = 'qsearch-clear'; button.textContent = '×';
    button.setAttribute('aria-label', t('common.clear_search'));
    if(!input.hasAttribute('aria-label') && !input.hasAttribute('aria-labelledby') && !input.labels?.length)
      input.setAttribute('aria-label', input.getAttribute('placeholder') || input.title || t('common.search'));
    var st = { button:button, composing:false, last:input.value, timer:0 };
    entries.set(input, st);
    if(valueDescriptor && valueDescriptor.get && valueDescriptor.set){
      Object.defineProperty(input, 'value', {
        configurable:true, enumerable:valueDescriptor.enumerable, get:valueDescriptor.get,
        set:function(v){
          var result = valueDescriptor.set.call(this, v), input = this, st = entries.get(input);
          refresh(input); clearTimeout(st.programTimer);
          var value = input.value;
          st.programTimer = setTimeout(function(){ if(!st.composing && input.value === value) st.last = value; }, 0);
          return result;
        }
      });
    }
    input.insertAdjacentElement('afterend', button);
    button.addEventListener('mousedown', function(e){ e.preventDefault(); });
    button.addEventListener('click', function(){
      if(!input.value || input.disabled) return;
      st.composing = false; clearTimeout(st.timer);
      input.value = '';
      st.force = true;
      input.dispatchEvent(new Event('input', {bubbles:true}));
      if(input.isConnected) input.focus();
    });
    new MutationObserver(function(){ refresh(input); }).observe(input, {attributes:true, attributeFilter:['disabled']});
    refresh(input);
  }
  function shouldSkipMutation(record){
    var tgt = record && record.target;
    if(!tgt || tgt.nodeType !== 1) return false;
    var id = tgt.id;
    if(id === 'flowBody' || id === 'workList') return true;
    var cl = tgt.classList;
    if(cl && (cl.contains('vbody-win') || cl.contains('qd-hex-window') || cl.contains('rawcode') ||
      cl.contains('json-view') || cl.contains('raw-view') || cl.contains('hex-view') ||
      cl.contains('qd-jtree-scroll') || cl.contains('qd-tbl-scroll'))) return true;
    var tag = tgt.tagName;
    if(tag === 'PRE' || tag === 'CODE' || tag === 'TR' || tag === 'TD' || tag === 'SPAN' || tag === 'SVG') return true;
    return false;
  }
  function scan(root){
    if(!root || root.nodeType !== 1) return;
    if(root.id === 'flowBody' || root.id === 'workList') return;
    var tag = root.tagName;
    if(tag === 'PRE' || tag === 'CODE' || tag === 'SVG' || tag === 'PATH' || tag === 'USE' ||
       tag === 'SPAN' || tag === 'IMG' || tag === 'BR' || tag === 'HR' || tag === 'TD' || tag === 'TH') return;
    if(tag === 'TR' && root.parentElement && root.parentElement.id === 'flowBody') return;
    var cl = root.classList;
    if(cl && (cl.contains('json-view') || cl.contains('raw-view') || cl.contains('hex-view') ||
      cl.contains('vbody') || cl.contains('jrow') || cl.contains('rawrow') ||
      cl.contains('qd-jn-wrap') || cl.contains('qd-jtree-scroll') || cl.contains('qd-tbl-scroll') ||
      cl.contains('ov-table') || cl.contains('work-group') || cl.contains('work-item'))) return;
    if(root.matches('input[data-qsearch]')) mount(root);
    if(root.firstElementChild && root.querySelectorAll) root.querySelectorAll('input[data-qsearch]').forEach(mount);
  }
  function boot(){
    scan(document);
    document.addEventListener('keydown', function(e){
      var input = e.target; if(!input.matches || !input.matches('input[data-qsearch]')) return;
      var st = entries.get(input);
      if(((st && st.composing) || e.isComposing || e.keyCode === 229) &&
        (['Enter','Escape','ArrowUp','ArrowDown','ArrowLeft','ArrowRight','Home','End','PageUp','PageDown'].indexOf(e.key) >= 0 || e.keyCode === 229)) e.stopImmediatePropagation();
    }, true);
    document.addEventListener('compositionstart', function(e){
      var input = e.target; if(!input.matches || !input.matches('input[data-qsearch]')) return;
      mount(input); var st = entries.get(input); clearTimeout(st.timer); st.composing = true;
    }, true);
    document.addEventListener('compositionend', function(e){
      var input = e.target; if(!input.matches || !input.matches('input[data-qsearch]')) return;
      var st = entries.get(input); if(!st) return;
      st.composing = false; refresh(input);
      clearTimeout(st.timer);
      st.timer = setTimeout(function(){
        if(input.isConnected && !st.composing && input.value !== st.last) input.dispatchEvent(new Event('input', {bubbles:true}));
      }, 0);
    }, true);
    document.addEventListener('input', function(e){
      var input = e.target; if(!input.matches || !input.matches('input[data-qsearch]')) return;
      mount(input); var st = entries.get(input); refresh(input);
      if(st.composing || e.isComposing){ e.stopImmediatePropagation(); return; }
      clearTimeout(st.timer);
      if(!st.force && st.last === input.value && !input.closest('.qfind-box')){ e.stopImmediatePropagation(); return; }
      st.force = false; st.last = input.value;
    }, true);
    new MutationObserver(function(changes){
      for(var i = 0; i < changes.length; i++){
        var change = changes[i];
        if(shouldSkipMutation(change)) continue;
        var added = change.addedNodes;
        for(var j = 0; j < added.length; j++){
          if(added[j].nodeType === 1) scan(added[j]);
        }
      }
    }).observe(document.documentElement, {childList:true, subtree:true});
  }
  boot();
  return { mount:mount, refresh:refresh };
})();

// 全站共用查找跳转条：统一停靠查找条与编辑器浮层的组件结构、状态提示和聚焦全选。
var QFINDBAR = (function(){
  var ICONS = {
    prev: qSvg('ui_arrow_up'),
    next: qSvg('ui_arrow_down'),
    close: qSvg('ic_close')
  };

  function focusSelect(input){
    if(!input || !input.isConnected) return false;
    try{ input.focus(); }catch(_e){}
    var v = String(input.value || '');
    try{
      if(v.length) input.select();
      else input.setSelectionRange(0, 0);
    }catch(_e){}
    return true;
  }

  function createFindRow(opts){
    var o = opts || {};
    var row = document.createElement('div');
    row.className = 'qfind-row' + (o.rowClass ? ' ' + o.rowClass : '');
    if(o.leadingEl) row.appendChild(o.leadingEl);

    var box = document.createElement('div');
    box.className = 'qfind-box';

    var qin = document.createElement('input');
    qin.type = 'text';
    qin.spellcheck = false;
    qin.autocomplete = 'off';
    qin.setAttribute('data-qsearch', '');
    qin.placeholder = o.placeholder || t('common.find_placeholder');
    if(o.inputClass) qin.className = o.inputClass;

    var tCs = document.createElement('button');
    tCs.type = 'button';
    tCs.className = 'qfind-opt' + (o.optClass ? ' ' + o.optClass : '');
    tCs.textContent = 'Aa';
    tCs.setAttribute('data-tip', t('common.case_sensitive'));

    var tRe = document.createElement('button');
    tRe.type = 'button';
    tRe.className = 'qfind-opt' + (o.optClass ? ' ' + o.optClass : '');
    tRe.textContent = '.*';
    tRe.setAttribute('data-tip', t('common.regex'));

    box.appendChild(qin);
    box.appendChild(tCs);
    box.appendChild(tRe);

    var cnt = document.createElement('span');
    cnt.className = 'qfind-count' + (o.countClass ? ' ' + o.countClass : '');

    var nav = document.createElement('div');
    nav.className = 'qfind-nav';

    function makeNavBtn(html, title){
      var b = document.createElement('button');
      b.type = 'button';
      b.className = 'qicon sm qfind-btn' + (o.btnClass ? ' ' + o.btnClass : '');
      b.innerHTML = html;
      if(title) b.title = title;
      return b;
    }
    var _fmtTip = function(s){ return (window.QPLAT && QPLAT.formatShortcutText) ? QPLAT.formatShortcutText(s) : s; };
    var bPrev = makeNavBtn(ICONS.prev, _fmtTip(t('common.prev_match')));
    var bNext = makeNavBtn(ICONS.next, _fmtTip(t('common.next_match')));
    var bClose = makeNavBtn(ICONS.close, _fmtTip(t('common.close_esc')));
    nav.appendChild(bPrev);
    nav.appendChild(bNext);
    nav.appendChild(bClose);

    row.appendChild(box);
    row.appendChild(cnt);
    row.appendChild(nav);
    return { row: row, box: box, qin: qin, tCs: tCs, tRe: tRe, cnt: cnt, nav: nav, bPrev: bPrev, bNext: bNext, bClose: bClose };
  }

  function setStatus(barEl, info){
    if(!barEl) return;
    var o = info || {};
    var cnt = barEl.querySelector('.qfind-count');
    var box = barEl.querySelector('.qfind-box');
    var navBtns = barEl.querySelectorAll('.qfind-nav .qfind-btn');
    if(cnt){
      cnt.textContent = o.text || '';
      cnt.classList.toggle('bad', !!o.bad);
      cnt.classList.toggle('err', !!o.bad);
    }
    if(box) box.classList.toggle('bad', !!o.boxBad);
    // 前两个按钮是上一个/下一个，无结果或空查询时禁用以给出明确反馈；关闭按钮保持可用。
    if(navBtns.length >= 2){
      var dis = !o.hasHits;
      navBtns[0].disabled = dis;
      navBtns[1].disabled = dis;
    }
  }

  function mountInto(barEl, opts){
    var ui = createFindRow(opts);
    barEl.innerHTML = '';
    barEl.appendChild(ui.row);
    return ui;
  }

  return { ICONS: ICONS, focusSelect: focusSelect, createFindRow: createFindRow, setStatus: setStatus, mountInto: mountInto };
})();

// 全局捕获 Ctrl/Cmd+F：无论焦点在输入框、代码编辑器还是面板空白处，都路由到最近容器搜索框并全选内容。
(function bindGlobalCtrlF(){
  if(window.__qingGlobalCtrlFBound) return;
  window.__qingGlobalCtrlFBound = true;

  function isVisibleEl(el){
    if(!el || !el.isConnected) return false;
    var s = window.getComputedStyle(el);
    if(s.display === 'none' || s.visibility === 'hidden') return false;
    var r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  }

  function pickVisibleInput(selectors){
    for(var i = 0; i < selectors.length; i++){
      var el = document.querySelector(selectors[i]);
      if(isVisibleEl(el)) return el;
    }
    return null;
  }

  document.addEventListener('keydown', function(e){
    if(window.QSC && QSC.isRecording && QSC.isRecording()) return;
    var isMain = (typeof isMainWinPage === 'function') ? isMainWinPage() : (location.pathname.replace(/\/+$/, '') === '' || location.pathname === '/index.html');
    if(isMain && window.QSC && typeof QSC.matchesId === 'function'){
      if(!QSC.matchesId('edit.find', e)) return;
    }else{
      if(!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
      if(String(e.key || '').toLowerCase() !== 'f') return;
    }

    e.preventDefault();
    e.stopPropagation();

    var ae = document.activeElement;
    var tgt = (ae && ae !== document.body && ae !== document.documentElement) ? ae : e.target;

    // 1. 已在搜索/筛选框内：原地全选；若在编辑器替换框内则跳回同面板查找框全选
    if(tgt && tgt.matches){
      if(tgt.matches('.edx-r')){
        var ef = tgt.closest('.edx-find');
        var eq = ef && ef.querySelector('.edx-q');
        if(eq){ QFINDBAR.focusSelect(eq); return; }
      }
      if(tgt.matches('input[data-qsearch], .edx-q, .fr-input, [data-qt-filter], [data-jt-filter]')){
        QFINDBAR.focusSelect(tgt);
        return;
      }
    }

    // 2. 在代码编辑器内：唤醒该编辑器的查找条并全选（同时兼容直接向编辑器节点派发按键）
    if(window.EDX && typeof EDX.openForElement === 'function' && (EDX.openForElement(e.target) || (ae && EDX.openForElement(ae)))){
      return;
    }

    // 3. 当前打开的命令面板 / 快捷搜索 / 模态弹窗内含搜索框
    var modalInp = pickVisibleInput([
      '#cmdPalette.show #cmdPaletteInput',
      '#qsModal.show #qsSearchInput',
      '.rpd.show input[data-qsearch]',
      '.bpdlgmask.show input[data-qsearch]'
    ]);
    if(modalInp){ QFINDBAR.focusSelect(modalInp); return; }

    // 4. 独立规则或统计面板内可见主搜索框
    var subWinInp = pickVisibleInput([
      'body.rewritewin #rwSearch',
      'body.bpwin #bpSearch',
      'body.gatewaywin #gwSearch',
      'body.interceptwin #itcSearch',
      'body.sslwin #sslSearch',
      'body.upstreamwin #upSearch',
      'body.aiwin #aiModelSearch',
      '#statsPane:not([hidden]) #statsKw'
    ]);
    if(subWinInp){ QFINDBAR.focusSelect(subWinInp); return; }

    // 5. 会话详情区（独立详情窗或主窗口详情已展开且当前交互在详情区）
    var reqPane = document.getElementById('reqPane');
    var respPane = document.getElementById('respPane');
    var inReq = !!(ae && reqPane && reqPane.contains(ae));
    var inResp = !!(ae && respPane && respPane.contains(ae));
    var inDetail = (typeof DETAIL_WIN !== 'undefined' && DETAIL_WIN)
      || (typeof state !== 'undefined' && state.detailOpen && (inReq || inResp || state.lastArea === 'detail'));
    if(inDetail){
      var side = inReq ? 'req' : (inResp ? 'resp' : (state.lastDetailPane === 'req' ? 'req' : 'resp'));
      var paneEl = side === 'req' ? reqPane : respPane;
      var paneFilter = paneEl && paneEl.querySelector('[data-qt-filter], [data-jt-filter], #wsFilter');
      if(isVisibleEl(paneFilter)){ QFINDBAR.focusSelect(paneFilter); return; }
      var findBtn = document.getElementById(side === 'req' ? 'reqFind' : 'respFind');
      if(isVisibleEl(findBtn) && typeof window.openFind === 'function'){
        window.openFind(side);
        return;
      }
    }

    // 6. 列表区或兜底：确保列表搜索行展开并全选输入框
    if(typeof openListFind === 'function') openListFind();
  }, true);
})();

// 保留原生 checkbox 的点击和键盘行为，按可见标签补充开关语义，并统一挂载左右跟手拖动交互。
(function(){
  const DRAG_DEADZONE = 4;
  let suppressClickTarget = null;
  let suppressClickTimer = 0;

  // 拖动结束后浏览器会在同一次手势内补发 click（落在开关本身或外层 <label>），必须精准拦掉防二次翻转。
  document.addEventListener('click', function(e){
    if(!suppressClickTarget) return;
    const t = e.target;
    const rec = suppressClickTarget;
    if(t === rec.input || rec.wrap.contains(t) || (rec.outerLabel && rec.outerLabel.contains(t))){
      e.preventDefault();
      e.stopImmediatePropagation();
      suppressClickTarget = null;
      if(suppressClickTimer){ clearTimeout(suppressClickTimer); suppressClickTimer = 0; }
    }
  }, true);

  function armClickSuppress(wrap, input){
    const outerLabel = wrap.tagName === 'LABEL' ? wrap : wrap.closest('label');
    suppressClickTarget = { wrap, input, outerLabel };
    if(suppressClickTimer) clearTimeout(suppressClickTimer);
    suppressClickTimer = setTimeout(function(){
      suppressClickTarget = null;
      suppressClickTimer = 0;
    }, 300);
  }

  function hideGlobalTip(){
    const tip = document.getElementById('rcTip');
    if(tip) tip.classList.remove('show');
  }

  function bindSwitchDrag(input){
    const wrap = input && input.closest ? input.closest('.switch, .sw') : null;
    if(!wrap || wrap.__qswDragBound) return;
    wrap.__qswDragBound = true;

    wrap.addEventListener('pointerdown', function(e){
      if(e.pointerType === 'mouse' && e.button !== 0) return;
      if(input.disabled) return;
      const rect = wrap.getBoundingClientRect();
      if(!rect || rect.width <= 0) return;

      const isSm = wrap.classList.contains('sm');
      const baseW = isSm ? 28 : 34;
      const travel = isSm ? 12 : 15;
      const scale = rect.width / baseW;
      const startX = e.clientX;
      const startChecked = !!input.checked;
      const startPos = startChecked ? travel : 0;
      const pointerId = e.pointerId;
      let dragging = false;
      let curPos = startPos;
      let finished = false;

      function onMove(ev){
        if(finished || ev.pointerId !== pointerId) return;
        const dx = (ev.clientX - startX) / (scale || 1);
        if(!dragging){
          if(Math.abs(dx) < DRAG_DEADZONE) return;
          dragging = true;
          try{ if(wrap.setPointerCapture) wrap.setPointerCapture(pointerId); }catch(_){}
          wrap.classList.add('sw-dragging');
          if(document.body) document.body.classList.add('sw-dragging-active');
          hideGlobalTip();
        }
        if(ev.cancelable) ev.preventDefault();
        curPos = Math.max(0, Math.min(travel, startPos + dx));
        wrap.style.setProperty('--sw-x', curPos.toFixed(2) + 'px');
        const previewOn = curPos >= travel / 2;
        wrap.classList.toggle('sw-preview-on', previewOn);
        wrap.classList.toggle('sw-preview-off', !previewOn);
      }

      function onKeyDown(ev){
        if(ev.key === 'Escape' && dragging){
          ev.preventDefault();
          ev.stopPropagation();
          finish(false);
        }
      }

      function onUp(ev){
        if(ev.pointerId !== pointerId) return;
        finish(true);
      }

      function onCancel(ev){
        if(ev.pointerId !== pointerId) return;
        finish(false);
      }

      function finish(commit){
        if(finished) return;
        finished = true;
        window.removeEventListener('pointermove', onMove);
        window.removeEventListener('pointerup', onUp);
        window.removeEventListener('pointercancel', onCancel);
        window.removeEventListener('keydown', onKeyDown, true);
        try{
          if(wrap.hasPointerCapture && wrap.hasPointerCapture(pointerId)){
            wrap.releasePointerCapture(pointerId);
          }
        }catch(_){}
        const wasDragging = dragging;
        wrap.classList.remove('sw-dragging', 'sw-preview-on', 'sw-preview-off');
        wrap.style.removeProperty('--sw-x');
        if(document.body) document.body.classList.remove('sw-dragging-active');
        if(!wasDragging) return;
        armClickSuppress(wrap, input);
        if(!commit) return;
        const nextChecked = curPos >= travel / 2;
        if(nextChecked !== startChecked){
          input.checked = nextChecked;
          input.dispatchEvent(new Event('input', { bubbles: true }));
          input.dispatchEvent(new Event('change', { bubbles: true }));
        }
      }

      window.addEventListener('pointermove', onMove);
      window.addEventListener('pointerup', onUp);
      window.addEventListener('pointercancel', onCancel);
      window.addEventListener('keydown', onKeyDown, true);
    });
  }

  function shouldSkipSwitchMutation(record){
    var tgt = record && record.target;
    if(!tgt || tgt.nodeType !== 1) return false;
    var id = tgt.id;
    if(id === 'flowBody' || id === 'workList' || id === 'reqBody' || id === 'respBody' || id === 'findRows') return true;
    var cl = tgt.classList;
    if(cl && (cl.contains('vbody-win') || cl.contains('qd-hex-window') || cl.contains('rawcode') ||
      cl.contains('json-view') || cl.contains('raw-view') || cl.contains('hex-view') ||
      cl.contains('qd-jtree-scroll') || cl.contains('qd-tbl-scroll'))) return true;
    var tag = tgt.tagName;
    if(tag === 'PRE' || tag === 'CODE' || tag === 'TR' || tag === 'TD' || tag === 'SPAN' || tag === 'SVG') return true;
    return false;
  }
  function mount(root){
    if(!root || (root.nodeType !== 1 && root.nodeType !== 9)) return;
    if(root.nodeType === 1){
      var rid = root.id;
      if(rid === 'flowBody' || rid === 'workList' || rid === 'reqBody' || rid === 'respBody' || rid === 'findRows') return;
      var tag = root.tagName;
      if(tag === 'PRE' || tag === 'CODE' || tag === 'SVG' || tag === 'PATH' || tag === 'USE' ||
         tag === 'SPAN' || tag === 'IMG' || tag === 'BR' || tag === 'HR' || tag === 'TD' || tag === 'TH') return;
      if(tag === 'TR' && root.parentElement && root.parentElement.id === 'flowBody') return;
      var cl = root.classList;
      if(cl && (cl.contains('json-view') || cl.contains('raw-view') || cl.contains('hex-view') ||
        cl.contains('vbody') || cl.contains('jrow') || cl.contains('rawrow') ||
        cl.contains('qd-jn-wrap') || cl.contains('qd-jtree-scroll') || cl.contains('qd-tbl-scroll') ||
        cl.contains('ov-table') || cl.contains('work-group') || cl.contains('work-item'))) return;
    }
    const inputs = [];
    if(root.matches && root.matches('.switch input[type=checkbox],.sw input[type=checkbox]')) inputs.push(root);
    if((root.nodeType === 9 || root.firstElementChild) && root.querySelectorAll) root.querySelectorAll('.switch input[type=checkbox],.sw input[type=checkbox]').forEach(x=>inputs.push(x));
    inputs.forEach(input=>{
      input.setAttribute('role','switch');
      bindSwitchDrag(input);
      if((input.labels && Array.from(input.labels).some(label => label.textContent.trim() || label.getAttribute('aria-label') || label.getAttribute('aria-labelledby'))) || input.hasAttribute('aria-label') || input.hasAttribute('aria-labelledby')) return;
      const wrap = input.parentElement, section = input.closest('.section');
      const sibling = wrap && wrap.nextElementSibling;
      const text = (sibling && sibling.textContent.trim()) || (wrap && wrap.getAttribute('title')) || (section && section.querySelector('h4')?.textContent.trim()) || t('common.switch_label');
      input.setAttribute('aria-label',text);
    });
  }
  mount(document);
  new MutationObserver(function(records){
    for(var i = 0; i < records.length; i++){
      var record = records[i];
      if(shouldSkipSwitchMutation(record)) continue;
      var added = record.addedNodes;
      for(var j = 0; j < added.length; j++){
        if(added[j].nodeType === 1) mount(added[j]);
      }
    }
  }).observe(document.documentElement,{childList:true,subtree:true});
})();

// ---- 表单保存分派----
// 全应用**唯一**的 Ctrl+S 入口：按「后注册 = 更上层」的顺序找第一个可见的弹窗，
// 只调用它自己的保存动作，其余按键一律不碰（浏览器默认行为保留）。
// 为什么不塞进可配置快捷键表（SC_DEFAULT）：那张表只覆盖「清空列表」，且这里要的是
// 「哪个弹窗在最上面」的作用域语义，不是全局命令。
const QSAVE = (function(){
  const regs = [];
  let bound = false;
  function bind(){
    if(bound) return;
    bound = true;
    document.addEventListener('keydown', function(e){
      if(e.defaultPrevented) return;                 // 代码编辑器等已自行处理
      if(!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
      if(String(e.key || '').toLowerCase() !== 's') return;
      for(let i = regs.length - 1; i >= 0; i--){
        const r = regs[i];
        let open = false;
        try{ open = !!(r.isOpen && r.isOpen()); }catch(err){ open = false; }
        if(!open) continue;
        e.preventDefault();
        // 按住不放的自动重复：默认动作照样拦（不弹浏览器保存框），但只保存一次
        if(e.repeat) return;
        try{ r.save(); }catch(err){ console.error('[QSAVE]', r.id, err); }
        return;
      }
    });
  }
  function register(id, isOpen, save){
    const i = regs.findIndex(r => r.id === id);
    const item = { id, isOpen, save };
    if(i >= 0) regs[i] = item; else regs.push(item);
    bind();
  }
  function unregister(id){
    const i = regs.findIndex(r => r.id === id);
    if(i >= 0) regs.splice(i, 1);
  }
  return { register, unregister };
})();
window.QSAVE = QSAVE;
