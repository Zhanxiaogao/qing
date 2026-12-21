(function(){
  // 共享 SSE 配置变更订阅通道：桌面端由主窗 /api/flows/stream 复用推送并经 BroadcastChannel 广播，
  // 避免多子窗各开一条 /api/config/stream 耗尽 HTTP/1.1 同源 6 连接池。
  (function initConfigStreamHub(){
    var CH_NAME = 'qing.config.stream';
    var LS_KEY = 'qing.config.stream.msg';
    var subs = new Set();
    var es = null;
    var reconnectTimer = null;
    var probeTimer = null;
    var retryDelay = 1500;
    var bc = null;
    var flowStreamActive = false;
    var mainAliveAt = 0;
    var lockRelease = null;
    var lockClaimed = false;
    var lastRevByDomain = new Map();
    var senderId = Math.random().toString(36).slice(2) + ':' + Date.now();

    function isMainRoute(){
      var p = (location.pathname || '/').replace(/\/+$/, '');
      return p === '' || p === '/index.html';
    }

    function isHiddenNow(){
      return !!(document.hidden || window.__qingWinHidden);
    }

    function postBus(msg){
      msg = Object.assign({ from: senderId, ts: Date.now() }, msg);
      if(bc){
        try{ bc.postMessage(msg); }catch(_e){}
        return;
      }
      try{
        localStorage.setItem(LS_KEY, JSON.stringify(msg));
      }catch(_e){}
    }

    function releaseLeaderLock(){
      lockClaimed = false;
      if(lockRelease){
        var fn = lockRelease;
        lockRelease = null;
        try{ fn(); }catch(_e){}
      }
    }

    function closeFallbackStream(){
      if(probeTimer){ clearTimeout(probeTimer); probeTimer = null; }
      if(reconnectTimer){ clearTimeout(reconnectTimer); reconnectTimer = null; }
      if(es){
        try{ es.close(); }catch(_e){}
        es = null;
      }
      releaseLeaderLock();
    }

    function scheduleFallbackReconnect(){
      if(reconnectTimer || subs.size === 0 || isMainRoute() || flowStreamActive || isHiddenNow()) return;
      if(Date.now() - mainAliveAt < 4000) return;
      var delay = retryDelay;
      retryDelay = Math.min(delay * 2, 10000);
      reconnectTimer = setTimeout(function(){
        reconnectTimer = null;
        ensureFallbackLeader();
      }, delay);
    }

    function dispatchPayload(payload, shouldBroadcast){
      if(!payload || typeof payload !== 'object') return;
      if(payload.type && payload.type !== 'config_changed') return;
      var domain = String(payload.domain || '').trim().toLowerCase();
      if(!domain) return;
      var rev = Number(payload.rev) || 0;
      if(rev > 0){
        var prevRev = lastRevByDomain.get(domain) || 0;
        if(rev <= prevRev) return;
        lastRevByDomain.set(domain, rev);
      }
      if(shouldBroadcast){
        postBus({ kind: 'cfg', payload: payload });
      }
      subs.forEach(function(sub){
        if(!sub.all && !sub.domains.has(domain)) return;
        if(sub.timer) clearTimeout(sub.timer);
        sub.timer = setTimeout(function(){
          sub.timer = null;
          try{
            var res = sub.fn(payload);
            if(res && typeof res.catch === 'function') res.catch(function(){});
          }catch(_e){}
        }, 100);
      });
    }

    function openFallbackStream(){
      if(es || subs.size === 0 || isMainRoute() || flowStreamActive || isHiddenNow()) return;
      if(Date.now() - mainAliveAt < 4000) return;
      if(typeof EventSource === 'undefined' || typeof CORE === 'undefined') return;
      try{
        var stream = new EventSource(CORE + '/api/config/stream');
        es = stream;
        stream.onopen = function(){ retryDelay = 1500; };
        var onEvent = function(ev){
          if(!ev || !ev.data) return;
          var payload = null;
          try{ payload = JSON.parse(ev.data); }catch(_e){ return; }
          dispatchPayload(payload, true);
        };
        stream.addEventListener('message', onEvent);
        stream.addEventListener('config_changed', onEvent);
        stream.onerror = function(){
          if(es === stream && stream.readyState === 2){
            closeFallbackStream();
            scheduleFallbackReconnect();
          }
        };
      }catch(_e){
        es = null;
        scheduleFallbackReconnect();
      }
    }

    function ensureFallbackLeader(){
      if(es || subs.size === 0 || isMainRoute() || flowStreamActive || isHiddenNow()) return;
      if(Date.now() - mainAliveAt < 4000) return;
      if(navigator.locks && typeof navigator.locks.request === 'function'){
        if(lockClaimed) return;
        lockClaimed = true;
        navigator.locks.request('qing.config.stream.leader', { ifAvailable: true }, function(lock){
          if(!lock){
            lockClaimed = false;
            return;
          }
          if(subs.size === 0 || isMainRoute() || flowStreamActive || isHiddenNow() || (Date.now() - mainAliveAt < 4000)){
            lockClaimed = false;
            return;
          }
          return new Promise(function(resolve){
            lockRelease = resolve;
            openFallbackStream();
          });
        }).catch(function(){
          lockClaimed = false;
        });
        return;
      }
      openFallbackStream();
    }

    function probeMainOrFallback(){
      if(subs.size === 0 || isMainRoute() || flowStreamActive || isHiddenNow()) return;
      if(Date.now() - mainAliveAt < 4000) return;
      postBus({ kind: 'ping_main' });
      if(probeTimer) return;
      probeTimer = setTimeout(function(){
        probeTimer = null;
        ensureFallbackLeader();
      }, 400);
    }

    function handleBusMessage(msg){
      if(!msg || typeof msg !== 'object' || msg.from === senderId) return;
      if(msg.kind === 'cfg'){
        mainAliveAt = Date.now();
        dispatchPayload(msg.payload, false);
        return;
      }
      if(msg.kind === 'main_alive'){
        mainAliveAt = Date.now();
        closeFallbackStream();
        return;
      }
      if(msg.kind === 'ping_main'){
        if(isMainRoute() && flowStreamActive){
          postBus({ kind: 'main_alive' });
        }
      }
    }

    try{
      if(typeof BroadcastChannel === 'function'){
        bc = new BroadcastChannel(CH_NAME);
        bc.onmessage = function(ev){ handleBusMessage(ev && ev.data); };
      }
    }catch(_e){ bc = null; }

    if(!bc){
      window.addEventListener('storage', function(ev){
        if(!ev || ev.key !== LS_KEY || !ev.newValue) return;
        try{ handleBusMessage(JSON.parse(ev.newValue)); }catch(_e){}
      });
    }

    window.__qingEmitConfigChange = function(payload, shouldBroadcast){
      dispatchPayload(payload, shouldBroadcast !== false);
    };

    window.__qingSetFlowStreamActive = function(active){
      flowStreamActive = !!active;
      if(flowStreamActive){
        mainAliveAt = Date.now();
        closeFallbackStream();
        postBus({ kind: 'main_alive' });
      }
    };

    function onVisibilityMaybeChanged(){
      if(isHiddenNow()){
        closeFallbackStream();
      }else if(subs.size > 0 && !isMainRoute()){
        probeMainOrFallback();
      }
    }

    document.addEventListener('visibilitychange', onVisibilityMaybeChanged);
    window.addEventListener('qing:win-vis', onVisibilityMaybeChanged);
    window.addEventListener('pagehide', function(){
      closeFallbackStream();
      if(bc){ try{ bc.close(); }catch(_e){} bc = null; }
    });
    window.addEventListener('beforeunload', function(){
      closeFallbackStream();
      if(bc){ try{ bc.close(); }catch(_e){} bc = null; }
    });

    window.subscribeConfigChanges = function(domains, reloadFn){
      if(typeof reloadFn !== 'function') return function(){};
      var arr = Array.isArray(domains) ? domains : [domains];
      var set = new Set();
      var all = false;
      arr.forEach(function(d){
        var s = String(d || '').trim().toLowerCase();
        if(!s) return;
        if(s === '*') all = true;
        else set.add(s);
      });
      if(!all && set.size === 0) return function(){};
      var sub = { domains: set, all: all, fn: reloadFn, timer: null };
      subs.add(sub);
      if(!isMainRoute()) probeMainOrFallback();
      return function unsubscribe(){
        if(sub.timer){ clearTimeout(sub.timer); sub.timer = null; }
        subs.delete(sub);
        if(subs.size === 0) closeFallbackStream();
      };
    };

    // 统一打开 AI 设置分区：已完整迁入设置独立窗口，按分组直达对应分类
    window.openAISettingsModal = function(section){
      var map = {
        models: '#setAiPaneModels',
        chat:   '#setAiPaneChat',
        guard:  '#setAiPaneGuard',
        search: '#setAiPaneSearch',
        tasks:  '#setAiPaneTasks',
        mcp:    '#setAiPaneMcp'
      };
      var key = (typeof section === 'string' && map[section]) ? section : 'models';
      if(typeof SETTINGS_WIN !== 'undefined' && SETTINGS_WIN && typeof setNavSwitch === 'function'){
        setNavSwitch('ai-' + key);
        return true;
      }
      try{
        if(typeof pushSettingsGoto === 'function') pushSettingsGoto(map[key]);
        else localStorage.setItem('qing.settings.goto', map[key]);
      }catch(_e){}
      if(typeof openSettingsWindowIfSupported === 'function'){
        openSettingsWindowIfSupported();
        return true;
      }
      if(typeof window.openSettingsWindow === 'function'){
        try{
          if(window.openSettingsWindow() !== false) return true;
        }catch(_e){}
      }
      if(typeof toast === 'function') toast(t('boot.settings_unsupported'));
      return false;
    };
  })();

  function reportBootFailure(step, err){
    try{ console.error('[qing boot]', step, err); }catch(_e){}
    if(step === 'init' || step === 'bindMcpWin' || step === 'thInit' || step === 'hostsInit'){
      try{ if(typeof hideBootMask === 'function') hideBootMask(); }catch(_e){}
    }
    try{ if(typeof toast === 'function') toast(t('boot.init_error')); }catch(_e){}
    var msg = String((err && (err.stack || err.message)) || err || '').slice(0, 200);
    if(!msg) return;
    try{
      if(typeof window.__jankReport === 'function'){
        window.__jankReport('error', { msg: msg, kind: 'boot', sig: 'boot-' + step }, 0);
        return;
      }
      var prefix = (typeof CORE === 'string' && CORE) ? CORE : '';
      var route = (location.pathname || '/').replace(/^\/+/, '') || 'main';
      fetch(prefix + '/api/jank', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ev: 'error', w: route, kind: 'boot', sig: 'boot-' + step, msg: msg }),
        keepalive: true
      }).catch(function(){});
    }catch(_e){}
  }

  function runBootStep(step, fn){
    if(typeof fn !== 'function') return;
    try{
      var res = fn();
      if(res && typeof res.catch === 'function'){
        res.catch(function(err){ reportBootFailure(step, err); });
      }
    }catch(err){
      reportBootFailure(step, err);
    }
  }

  // 全局引导与各可选业务模块的启动调用统一收口于此，避免子路由按需裁剪业务脚本时误删 init()。
  runBootStep('init', typeof init === 'function' ? init : null);
  runBootStep('bindMcpIcon', typeof bindMcpIcon === 'function' ? bindMcpIcon : null);
  runBootStep('bindMcpWin', typeof bindMcpWin === 'function' ? bindMcpWin : null);
  runBootStep('thInit', typeof thInit === 'function' ? thInit : null);
  runBootStep('hostsInit', typeof hostsInit === 'function' ? hostsInit : null);
  runBootStep('bindTokenSettings', typeof bindTokenSettings === 'function' ? bindTokenSettings : null);

  function qlistBootAll(){
    if(typeof initTableResizers === 'function') initTableResizers();
    if(window.QLIST) QLIST.boot();
  }
  function afterDomReady(){
    try{ if(typeof qsEnhance === 'function') qsEnhance(document); }catch(e){}
    qlistBootAll();
    if(window.QI18N && typeof window.QI18N.syncSelectControl === 'function'){
      try{ window.QI18N.syncSelectControl(); }catch(e){}
    }
  }
  if(typeof window.subscribeConfigChanges === 'function'){
    window.subscribeConfigChanges('locale', function(){
      if(window.QI18N && typeof window.QI18N.syncFromServer === 'function'){
        window.QI18N.syncFromServer();
      }
    });
  }
  // 语言切换后原地重绘各动态区域（主窗与已开子窗零重载生效）
  if(window.QI18N && typeof window.QI18N.onChange === 'function'){
    window.QI18N.onChange(function(){
      var safe = function(fn){ if(typeof fn === 'function'){ try{ fn(); }catch(_e){} } };
      safe(typeof renderKindBar === 'function' ? renderKindBar : null);
      safe(typeof renderWorkbench === 'function' ? renderWorkbench : null);
      safe(typeof renderListTabs === 'function' ? renderListTabs : null);
      safe(typeof renderFindRows === 'function' ? renderFindRows : null);
      safe(typeof renderChips === 'function' ? renderChips : null);
      safe(typeof refreshQuickIcons === 'function' ? refreshQuickIcons : null);
      safe(typeof renderHead === 'function' ? renderHead : null);
      safe(typeof renderList === 'function' ? renderList : null);
      safe(typeof renderDetail === 'function' ? renderDetail : null);
      safe(typeof updateListStats === 'function' ? function(){ updateListStats(null); } : null);
      safe(typeof renderHistory === 'function' ? renderHistory : null);
      safe(typeof renderStats === 'function' ? renderStats : null);
      safe(typeof initCodeTheme === 'function' ? initCodeTheme : null);
      safe(typeof syncUiFontBtn === 'function' && typeof uiFontSavedVal === 'function' ? function(){ syncUiFontBtn(uiFontSavedVal()); } : null);
      safe(typeof syncThemeButtons === 'function' ? function(){ syncThemeButtons(false); } : null);
      safe(typeof syncAccentRow === 'function' ? syncAccentRow : null);
      safe(typeof syncSurfaceRow === 'function' ? function(){ syncSurfaceRow(document.body.getAttribute('data-surface') || 'glass', false); } : null);
      safe(typeof syncMotionButtons === 'function' ? syncMotionButtons : null);
      safe(typeof syncOlderBtn === 'function' ? syncOlderBtn : null);
      safe(typeof window.syncSettingsDynamicLocale === 'function' ? window.syncSettingsDynamicLocale : null);
      safe(typeof window.setAiRefreshLocale === 'function' ? window.setAiRefreshLocale : null);
      safe(typeof window.setAiTaskRefreshLocale === 'function' ? window.setAiTaskRefreshLocale : null);
      safe(typeof window.tokRefreshLocale === 'function' ? window.tokRefreshLocale : null);
      safe(typeof window.setSyncNavIndicator === 'function' ? function(){
        var nav = document.getElementById('setNav');
        if(nav) window.setSyncNavIndicator(nav, 'data-setnav', false);
      } : null);
      safe(typeof window.setSyncNarrowNavTips === 'function' ? function(){
        var nav = document.getElementById('setNav');
        if(nav) window.setSyncNarrowNavTips(nav);
      } : null);
      safe(typeof renderRules === 'function' ? renderRules : null);
      safe(typeof window.rewriteEditRefreshLocale === 'function' ? window.rewriteEditRefreshLocale : null);
      safe(typeof gwRender === 'function' ? gwRender : null);
      safe(typeof bpRender === 'function' ? bpRender : null);
      safe(typeof window.bpEditRefreshLocale === 'function' ? window.bpEditRefreshLocale : null);
      safe(typeof window.bpExecRefreshLocale === 'function' ? window.bpExecRefreshLocale : null);
      safe(typeof sslRender === 'function' ? sslRender : null);
      safe(typeof sslAutoBypassRender === 'function' ? sslAutoBypassRender : null);
      safe(typeof hostsRender === 'function' ? hostsRender : null);
      safe(typeof thRender === 'function' ? thRender : null);
      safe(typeof window.thRefreshDlgLocale === 'function' ? window.thRefreshDlgLocale : null);
      safe(typeof window.mcpRefreshLocale === 'function' ? window.mcpRefreshLocale : null);
      safe(typeof itcRender === 'function' ? itcRender : null);
      safe(typeof upRenderPage === 'function' ? upRenderPage : null);
      safe(typeof window.qingScript === 'object' && window.qingScript && typeof window.qingScript.refreshLocale === 'function' ? window.qingScript.refreshLocale : null);
      safe(typeof renderCodecSelectors === 'function' ? renderCodecSelectors : null);
      safe(typeof syncCodecUI === 'function' ? syncCodecUI : null);
      safe(typeof rpRender === 'function' ? rpRender : null);
      safe(typeof qrPaint === 'function' ? qrPaint : null);
      safe(typeof renderScTable === 'function' ? renderScTable : null);
      safe(typeof menuCfgRefresh === 'function' ? menuCfgRefresh : null);
      safe(typeof renderCertModalOsDocs === 'function' ? renderCertModalOsDocs : null);
      safe(typeof renderCertModalDataUI === 'function' ? renderCertModalDataUI : null);
      safe(typeof syncCertModalUI === 'function' ? syncCertModalUI : null);
      safe(typeof window.refreshUpdateDialogLocale === 'function' ? window.refreshUpdateDialogLocale : null);
      safe(typeof renderAndroidCertState === 'function' && typeof androidCertCandidate !== 'undefined' ? function(){
        var dlg = document.getElementById('androidCertDlg');
        if(dlg && dlg.classList.contains('show')) renderAndroidCertState(androidCertCandidate);
      } : null);
      safe(typeof window.aiRefreshLocale === 'function' ? window.aiRefreshLocale : null);
      if(window.QDetail && typeof window.QDetail.closePopovers === 'function'){
        try{ window.QDetail.closePopovers(); }catch(_e){}
      }
      if(window.QLIST && typeof QLIST.refreshHeaders === 'function'){
        try{ QLIST.refreshHeaders(); }catch(_e){}
      }
    });
  }
  if(document.readyState === 'loading'){
    document.addEventListener('DOMContentLoaded', afterDomReady, { once: true });
  }else{
    afterDomReady();
  }
})();
