/* ---------- 卡顿诊断日志采集器 ----------
   后端接收与落盘实现见 src/core/internal/uisrv/janklog.go。
   原则：只在超阈值时发一条；客户端先限速 20 条/秒；任何异常静默，绝不影响主流程。 */
(function(){
  'use strict';
  try{
    var P = (typeof CORE === 'string' && CORE) ? CORE : '';
    var API = P + '/api/jank';
    var S = {
      level: 'light', probe: false, path: '', seg: 0, sent: 0,
      crumbs: [], snapAt: 0, memHi: false
    };
    function now(){ return performance.now(); }
    function round(n){ return Math.round(n || 0); }
    function win(){
      var p = (location.pathname || '/').replace(/^\/+/, '');
      return p || 'main';
    }
    function uaVer(){
      var m = /Edg\/([\d.]+)/.exec(navigator.userAgent || '');
      return m ? m[1] : '';
    }
    function fmtBytes(n){
      n = Number(n) || 0;
      if(n >= 1048576) return (n / 1048576).toFixed(1) + ' MB';
      if(n >= 1024) return Math.round(n / 1024) + ' KB';
      return n + ' B';
    }

    function send(o){
      var t = now();
      if(t - S.seg >= 1000){ S.seg = t; S.sent = 0; }
      if(S.sent >= 20) return;          // 网络侧也挡一道，避免刷爆请求栈
      S.sent++;
      try{
        fetch(API, { method:'POST', headers:{ 'Content-Type':'application/json' },
          body: JSON.stringify(o) }).catch(function(){});
      }catch(e){}
    }

    function snapshot(){
      var o = { vis: document.visibilityState || '' };
      try{
        o.tab = String((typeof state !== 'undefined' && state.listTab) || '');
        o.rows = (typeof state !== 'undefined' && state.flows) ? state.flows.length : 0;
        o.vrows = (typeof _virt !== 'undefined' && _virt.rows) ? _virt.rows.length : 0;
        o.span = (typeof _virt !== 'undefined') ? (_virt.end - _virt.start) : 0;
      }catch(e){}
      try{ o.dom = document.getElementsByTagName('*').length; }catch(e){}
      try{ o.scr = screen.width + 'x' + screen.height; }catch(e){}
      return o;
    }

    function crumbs(){ return S.crumbs.length ? S.crumbs.slice(-5) : null; }

    function report(ev, kv, d){
      try{
        kv = kv || {};
        kv.ev = ev; kv.w = win();
        if(typeof d === 'number' && isFinite(d)) kv.d = round(d);
        var cr = crumbs(); if(cr) kv.crumb = cr;
        if(typeof d === 'number' && d > 200 && now() - S.snapAt > 10000){
          S.snapAt = now(); kv.ctx = snapshot();
        }
        send(kv);
      }catch(e){}
    }
    window.__jankReport = report;

    function crumb(s){
      s = String(s || '').slice(0, 60);
      if(!s) return;
      S.crumbs.push(s);
      if(S.crumbs.length > 30) S.crumbs.shift();
    }
    document.addEventListener('click', function(e){
      try{
        var t = e.target;
        if(!t || t.nodeType !== 1) return;
        var tag = (t.tagName || '').toLowerCase();
        var id = t.id ? '#' + t.id : '';
        var cls = (typeof t.className === 'string' && t.className) ? '.' + t.className.split(/\s+/)[0] : '';
        var txt = (t.textContent || '').slice(0, 40).replace(/\s+/g, ' ').trim();
        crumb('click ' + tag + id + cls + (txt ? ' ' + txt : ''));
      }catch(err){}
    }, true);

    // ---- LoAF（首选）：帧级耗时 + 脚本级归因 ----
    var hasLoaf = false;
    try{
      var loafOb = new PerformanceObserver(function(list){
        var thr = S.level === 'detail' ? 30 : 100;
        list.getEntries().forEach(function(e){
          if(e.duration < thr) return;
          var fns = [];
          try{
            var sc = (e.scripts || []).slice().sort(function(a, b){ return (b.duration || 0) - (a.duration || 0); });
            for(var i = 0; i < sc.length && i < 3; i++){
              var s = sc[i];
              fns.push((s.sourceFunctionName || '?') + '@' + (s.sourceCharPosition || 0) +
                       '|' + round(s.duration) + '|' + round(s.forcedStyleAndLayoutDuration));
            }
          }catch(err){}
          report('loaf', {
            blk: round(e.blockingDuration),
            sl: round((e.styleAndLayoutStart || 0) - (e.renderStart || 0)),
            paint: round((e.paintTime || 0) - (e.styleAndLayoutStart || 0)),
            fn: fns,
            sig: fns.length ? fns[0].split('|')[0] : 'loaf'
          }, e.duration);
        });
      });
      loafOb.observe({ type: 'long-animation-frame', buffered: true });
      hasLoaf = true;
    }catch(e){ hasLoaf = false; }

    // ---- longtask：LoAF 不可用时的兜底 ----
    if(!hasLoaf){
      try{
        var ltOb = new PerformanceObserver(function(list){
          var thr = S.level === 'detail' ? 30 : 100;
          list.getEntries().forEach(function(e){
            if(e.duration >= thr) report('longtask', { sig: 'longtask' }, e.duration);
          });
        });
        ltOb.observe({ type: 'longtask', buffered: true });
      }catch(e){}
    }

    // ---- 帧间隔：按需采样，避免空闲时 60/120Hz 常驻 rAF 持续唤醒 CPU/GPU ----
    // 轻量档仅依赖浏览器原生事件驱动的 PerformanceObserver（空闲零唤醒）；
    // 详细档仅在真实交互后的 3 秒活动窗内启用 rAF 采样，静默或窗口隐藏后自动停表。
    var rafId = 0, lastFrame = 0, activeUntil = 0;
    function stopFrameWatch(){
      if(rafId){ cancelAnimationFrame(rafId); rafId = 0; }
      lastFrame = 0;
    }
    function tick(t){
      rafId = 0;
      if(S.level !== 'detail' || document.hidden || window.__qingWinHidden || t > activeUntil){
        lastFrame = 0;
        return;
      }
      if(lastFrame){
        var gap = t - lastFrame;
        if(gap >= 30 && gap < 5000) report('frame-gap', { sig: 'frame' }, gap);
      }
      lastFrame = t;
      rafId = requestAnimationFrame(tick);
    }
    function armFrameWatch(){
      if(S.level !== 'detail' || document.hidden || window.__qingWinHidden) return;
      activeUntil = now() + 3000;
      if(!rafId){
        lastFrame = now();
        rafId = requestAnimationFrame(tick);
      }
    }
    ['pointerdown', 'keydown', 'wheel'].forEach(function(evName){
      window.addEventListener(evName, armFrameWatch, { passive: true, capture: true });
    });
    document.addEventListener('visibilitychange', function(){
      if(document.hidden) stopFrameWatch();
    });
    window.addEventListener('qing:win-vis', function(e){
      if(e && e.detail && e.detail.visible === false) stopFrameWatch();
    });

    // ---- 输入延迟（Event Timing）：点下去半天没反应 ----
    // 轻量档跳过高频悬停边界事件（pointerover/out/enter/leave、mouse*），
    // 避免一次移鼠瞬间触发 6~10 条并发 POST /api/jank 洪峰。
    var hoverNoiseEv = {
      pointerover:1, pointerout:1, pointerenter:1, pointerleave:1,
      mouseover:1, mouseout:1, mouseenter:1, mouseleave:1
    };
    try{
      var evOb = new PerformanceObserver(function(list){
        var thr = S.level === 'detail' ? 16 : 104;
        var detail = S.level === 'detail';
        list.getEntries().forEach(function(e){
          if(!detail && hoverNoiseEv[e.name]) return;
          if(e.duration >= thr) report('input-lag', { type: e.name, sig: 'input-' + e.name }, e.duration);
        });
      });
      evOb.observe({ type: 'event', durationThreshold: 16, buffered: true });
    }catch(e){}

    // ---- JS 堆：越用越卡时能对上号 ----
    setInterval(function(){
      if(document.hidden || window.__qingWinHidden) return;
      try{
        var m = performance.memory;
        if(!m) return;
        var hi = m.usedJSHeapSize > 512 * 1048576;
        if(hi && !S.memHi){
          report('mem', { used: Math.round(m.usedJSHeapSize / 1048576),
                          limit: Math.round(m.jsHeapSizeLimit / 1048576), sig: 'mem' }, 0);
        }
        S.memHi = hi;
      }catch(e){}
    }, 30000);

    // ---- 异常：卡完就没反应的最常见真因 ----
    window.addEventListener('error', function(ev){
      try{
        if(ev && ev.target && ev.target !== window) return;   // 资源加载失败不算
        var msg = String((ev && ev.message) || '').slice(0, 200);
        if(!msg) return;
        report('error', { msg: msg, src: String(ev.filename || '').slice(0, 160),
                          line: ev.lineno || 0, sig: 'error' }, 0);
      }catch(e){}
    });
    window.addEventListener('unhandledrejection', function(ev){
      try{
        var r = ev && ev.reason;
        var msg = String((r && (r.stack || r.message)) || r || '').slice(0, 200);
        if(msg) report('error', { msg: msg, kind: 'rejection', sig: 'rejection' }, 0);
      }catch(e){}
    });

    // ---- 验收探针：只有后端 QING_JANK_PROBE=1 时才存在 ----
    function probe(ms){
      ms = Math.min(5000, Math.max(1, Number(ms) || 200));
      var t0 = performance.now();
      while(performance.now() - t0 < ms){}
      return ms;
    }

    // ---- 渲染耗时：包几个「已知可能很贵」的顶层函数（不改它们的实现）----
    function wrapCost(name, label){
      try{
        var fn = window[name];
        if(typeof fn !== 'function' || fn.__jankWrap) return false;
        var w = function(){
          var t0 = performance.now();
          try{ return fn.apply(this, arguments); }
          finally{
            var d = performance.now() - t0;
            var thr = S.level === 'detail' ? 50 : 200;
            if(d >= thr) report('render-cost', { act: label, sig: 'cost-' + label }, d);
          }
        };
        w.__jankWrap = true;
        window[name] = w;
        return true;
      }catch(e){ return false; }
    }
    wrapCost('openDetail', 'detail-open');
    wrapCost('renderPlainTextHTML', 'body-render');
    wrapCost('renderLines', 'syntax-color');

    function applyUI(j){
      var cb = document.getElementById('setJankLevel');
      if(cb) cb.checked = j.level === 'detail';
      var hint = document.getElementById('jankHint');
      if(hint){
        hint.textContent = j.level === 'detail'
          ? t('jank.level_detail')
          : t('jank.level_lite');
        hint.style.color = j.level === 'detail' ? 'var(--yellow)' : '';
      }
      var meta = document.getElementById('jankMeta');
      if(meta) meta.textContent = t('jank.meta', { used: fmtBytes(j.bytes), limit: fmtBytes(j.limit), files: (j.files || 0) });
    }

    function fetchStatus(){
      try{
        fetch(P + '/api/jank/status', { cache:'no-store' }).then(function(r){ return r.json(); }).then(function(j){
          if(!j || !j.ok) return;
          S.level = j.level === 'detail' ? 'detail' : 'light';
          if(S.level !== 'detail') stopFrameWatch();
          S.probe = !!j.probe;
          S.path = j.path || '';
          if(j.probe){
            window.__qingJankProbe = probe;
            // 验收用：让 probe 由**页面脚本自己的**事件处理函数触发，
            // 这样 LoAF 的 scripts[] 才能归因到具体函数（CDP 直接调用会归到无名的 eval 脚本）。
            if(!document.getElementById('__jankProbeBtn')){
              var pb = document.createElement('button');
              pb.id = '__jankProbeBtn'; pb.style.display = 'none'; pb.textContent = 'probe';
              pb.onclick = function __jankProbeClick(){ probe(220); };
              document.body.appendChild(pb);
            }
          }
          applyUI(j);
          send({ ev:'session', w: win(), ver: j.ver || '', wv: uaVer(),
                 ua: (navigator.userAgent || '').slice(0, 180), wup: round(now()) });
        }).catch(function(){});
      }catch(e){}
    }

    function initUI(){
      var cb = document.getElementById('setJankLevel');
      if(!cb) return;
      cb.addEventListener('change', function(){
        var lv = cb.checked ? 'detail' : 'light';
        fetch(P + '/api/proxy/config', {
          method:'POST', headers:{ 'Content-Type':'application/json' },
          body: JSON.stringify({ jankLevel: lv })
        }).then(function(r){
          if(r.status === 204) return { ok: r.ok, status: r.status, j: null };
          return r.json().catch(function(){ return null; }).then(function(j){ return { ok: r.ok, status: r.status, j: j }; });
        }).then(function(res){
          var ok = !!(res && res.ok && (
            res.status === 204 ||
            (res.j && typeof res.j === 'object' && !Array.isArray(res.j) && res.j.ok !== false && !res.j.error)
          ));
          if(ok){
            S.level = lv;
            try{ localStorage.setItem('qing.jank.sync', lv + ':' + Date.now()); }catch(e){}
            if(typeof toast === 'function') toast(t(lv === 'detail' ? 'jank.switched_detail' : 'jank.switched_lite'));
          }
          fetchStatus();
        }).catch(function(){ fetchStatus(); });
      });
      var bOpen = document.getElementById('btnJankOpen');
      if(bOpen) bOpen.addEventListener('click', function(){
        if(!S.path) return;
        fetch(P + '/api/reveal', {
          method:'POST', headers:{ 'Content-Type':'application/json' },
          body: JSON.stringify({ path: S.path })
        }).then(function(r){ return r.json(); }).then(function(j){
          if(!j || !j.ok) { if(typeof toast === 'function') toast(t('jank.open_dir_desktop_only')); }
        }).catch(function(){});
      });
      var bClear = document.getElementById('btnJankClear');
      if(bClear) bClear.addEventListener('click', function(){
        if(typeof reConfirm !== 'function') return;
        reConfirm(t('jank.clear_confirm'), function(){
          fetch(P + '/api/jank/clear', { method:'POST', headers:{'Content-Type':'application/json'}, body:'{}' }).then(function(r){ return r.json(); }).then(function(j){
            if(j && j.ok && typeof toast === 'function'){
              toast(t('jank.cleared_msg', { size: fmtBytes(j.bytes || 0), lines: (j.lines || 0) }));
            }
            fetchStatus();
          }).catch(function(){});
        }, t('jank.clear_btn'));
      });
    }

    window.__jankStatus = S;
    window.addEventListener('storage', function(e){
      if(e && e.key === 'qing.jank.sync') fetchStatus();
    });
    function boot(){ initUI(); fetchStatus(); }
    if(document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot);
    else boot();
  }catch(e){ /* 采集器自身绝不把页面带崩 */ }
})();
// # sourceURL=qing-jank.js
