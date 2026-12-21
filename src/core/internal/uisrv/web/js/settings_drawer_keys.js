function bindSettingsDrawer(){
  const open=async()=>{
    $('#setDrawer').classList.add('show');
    try{
      const res=await coreFetch(CORE+'/api/network');
      if(!res.ok) throw new Error('HTTP ' + res.status);
      const d=await res.json();
      state.coreOnline = true;
      // （需求1）：网卡 / 端口两项已从设置面板移除（改到抓包首页的
      // 「切换IP」「修改端口」），这里不再填充下拉，只取配置供后面各开关回填。
      const cfg=d.config||{};
      try{
        const lv = localStorage.getItem(LAYOUT_KEY);
        if(lv === 'vertical' || lv === 'horizontal') state.layout = lv;
        else if(cfg.layout === 'vertical' || cfg.layout === 'horizontal') state.layout = cfg.layout;
      }catch(e){}
      // 前端内存上限跟随配置 maxFlows（0 = 不限制；>0 = 上限；缺省保持兜底）
      applyConfigLimits(cfg);
      // 新增：代理认证 / 来源白名单回填
      if($('#setProxyAuthUser')) $('#setProxyAuthUser').value = cfg.proxyAuthUser || '';
      if($('#setProxyAuthPass')) $('#setProxyAuthPass').value = cfg.proxyAuthPass || '';
      if($('#setAllowClients')) $('#setAllowClients').value = cfg.proxyAllowClients || '';
      // H4：模式缺省 allow（与后端口径一致）
      if($('#setAccessMode')) $('#setAccessMode').value = cfg.proxyAccessMode || 'allow';
      // 本轮：开关状态由「是否配了认证或白名单」推导；两者都空 = 未启用（旧版行为）
      if($('#setProxyAuthEnabled')) $('#setProxyAuthEnabled').checked =
        !!(String(cfg.proxyAuthUser || '').trim() || String(cfg.proxyAllowClients || '').trim());
      if(typeof syncProxyAuthBody === 'function') syncProxyAuthBody();
      // HTTP/2：配置里没有该字段时视为开启（后端出厂默认 true）
      if($('#setH2')) $('#setH2').checked = (cfg.h2Enabled === undefined) ? true : !!cfg.h2Enabled;
      // A24：断点超时（秒）；0 / 缺省都显示为空 = 用默认 60 秒
      if($('#setBpTimeout')) $('#setBpTimeout').value = cfg.breakpointTimeoutSec ? cfg.breakpointTimeoutSec : '';
      // 最大保留会话数：0 要显示成 '0'（不能被 || 吞掉）；缺省留空 = 用默认
      if($('#setMaxFlows')) $('#setMaxFlows').value = (cfg.maxFlows === 0) ? '0' : (cfg.maxFlows || '');
      // ：记录正文体积上限 / 落盘开关已移除；保存路径统一管 bodies/ + history/
      if($('#setStoragePath')) $('#setStoragePath').value = (cfg && cfg.storagePath) || '';
      if($('#setBodySpoolFileMB')) $('#setBodySpoolFileMB').value = (cfg && cfg.bodySpoolMaxFileMB) ? String(cfg.bodySpoolMaxFileMB) : '';
      if($('#setBodySpoolTotalMB')) $('#setBodySpoolTotalMB').value = (cfg && cfg.bodySpoolMaxTotalMB) ? String(cfg.bodySpoolMaxTotalMB) : '';
      if($('#setFlowBytesMB')){ const _fb = (cfg && cfg.flowBytesBudget) || 0; $('#setFlowBytesMB').value = _fb > 0 ? String(Math.max(1, Math.round(_fb/1048576))) : ''; }
      // A12：会话粘性（布尔缺省 = 关；hosts 缺省 = 空 = 全部域名生效）
      if($('#setStickyCookie')) $('#setStickyCookie').checked = !!cfg.stickyCookie;
      if($('#setStickyAuth')) $('#setStickyAuth').checked = !!cfg.stickyAuth;
      if($('#setStickyHosts')) $('#setStickyHosts').value = cfg.stickyHosts || '';
      const _subTasks = [];
      if(typeof refreshStickyHint === 'function') _subTasks.push(Promise.resolve().then(() => refreshStickyHint()));
      if(typeof refreshMaxFlowsWarn === 'function') refreshMaxFlowsWarn();
      if(typeof refreshFlowBytesWarn === 'function') refreshFlowBytesWarn();
      // TLS 与上游策略回填
      if($('#setSSLInsecure')) $('#setSSLInsecure').checked = !!cfg.sslInsecure;
      if($('#setUpstreamCA')) $('#setUpstreamCA').value = cfg.upstreamCaFile || '';
      if(typeof applyUpstreamFromCfg === 'function') applyUpstreamFromCfg(d);
      if($('#setClientCert')) $('#setClientCert').value = cfg.clientCertFile || '';
      if($('#setClientKey')) $('#setClientKey').value = cfg.clientKeyFile || '';
      if($('#setClientCertPass')) $('#setClientCertPass').value = cfg.clientCertPassword || '';
      renderHostClientCertList(cfg.hostClientCerts || []);
      if($('#setAllowLegacyTLS')) $('#setAllowLegacyTLS').checked = !!cfg.allowLegacyTls;
      if($('#setSkipLocalhost')) $('#setSkipLocalhost').checked = !!cfg.skipLocalhost;
      if($('#setStripAltSvc')) $('#setStripAltSvc').checked = !!cfg.stripAltSvc;
      if($('#setQuicMode')){
        $('#setQuicMode').value = cfg.quicMode || 'block';
        if(typeof qsSyncEl === 'function') qsSyncEl($('#setQuicMode'));
      }
      if(typeof refreshTunPanel === 'function') _subTasks.push(Promise.resolve().then(() => refreshTunPanel()));
      if($('#setAntiCache')) $('#setAntiCache').checked = !!cfg.anticache;
      if($('#setAntiComp')) $('#setAntiComp').checked = !!cfg.anticomp;
      if(cfg.proxyType){
        const ptSel = $('#setProxyType');
        if(ptSel){
          ptSel.value = cfg.proxyType === 'socks5' ? 'socks5' : 'http';
          if(typeof qsSyncEl === 'function') qsSyncEl(ptSel);
        }
      }
      // 系统代理是「状态」不是「设置」：以注册表真实值为准，配置里的值只作兜底。
      // （需求1）：本面板不再放该开关，真实值只记到模块变量 sysProxyOn
      // （顶栏地球图标 / 菜单项都读它），并顺带刷新一次图标。
      sysProxyOn = (typeof d.systemProxyActual === 'boolean') ? d.systemProxyActual : !!cfg.systemProxy;
      if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      // 布局 / 主题回填（都改成按钮后统一走 syncLayoutBtn / syncThemeButtons）
      if(typeof syncLayoutBtn === 'function') syncLayoutBtn();
      if(typeof syncThemeButtons === 'function') syncThemeButtons();
      // 需求3：自动调试回填
      const adBox = $('#setAutoDebug');
      if(adBox) adBox.checked = !!cfg.autoDebug;
      // 代码配色下拉回填
      const ctSel = $('#setCodeTheme');
      if(ctSel){
        let saved = null; try{ saved = localStorage.getItem(CODE_THEME_KEY); }catch(e){}
        ctSel.value = CODE_THEMES.includes(saved) ? saved : CODE_THEME_DEFAULT;
      }
      // 本轮：「当前配置」JSON 展示已下线（设置项改完即时生效，不再需要回显配置）
      // 读取自动解密当前状态（与 TUN / 粘性 / 实际生效路径并行等待，带短超时兜底防卡死）
      _subTasks.push((async ()=>{
        try{
          const ad = await fetch(CORE+'/api/autodecrypt');
          if(ad.ok){
            const aj = await ad.json();
            $('#setAutoDecrypt').checked = !!aj.autoDecrypt;
            if(typeof sslEnabled !== 'undefined') sslEnabled = !!aj.autoDecrypt;
            if(typeof aj.certInstalled === 'boolean') certInstalled = aj.certInstalled;
            if(typeof aj.certVerified === 'boolean') certVerified = aj.certVerified;
            if(typeof aj.certStore === 'string') certStore = aj.certStore;
            if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
          }
        }catch(e){}
      })());
      // ：历史目录已并入「保存路径」（见 setStoragePath），不再单独读写
      // ：回填完成后刷新「当前实际生效」—— 否则抽屉一打开就先显示 800ms 定时器
      // 在空输入时算出的那行，输入框有值了它还挂着（复核 R1）。
      if(typeof refreshStoragePathEffective === 'function') _subTasks.push(Promise.resolve().then(() => refreshStoragePathEffective()));
      await Promise.race([Promise.allSettled(_subTasks), new Promise(r => setTimeout(r, 220))]);
    }catch(e){
      toast(t('settings.read_failed', { msg: coreErrText(e) }));
    }
  };
  const close=()=>{
    // 独立设置窗口模式：这里的「关闭」应该关掉整个窗口（走 Go 侧的 WM_CLOSE，
    // 让 webview 的窗口引用计数正确递减），而不是只藏起面板。
    if(SETTINGS_WIN){
      try{ if(typeof window.settingsWinClose === 'function') window.settingsWinClose(); }catch(e){}
      return;
    }
  };
  // 暴露给左下角工具列的「设置」入口调用（同步当前值后再展示）。
  // 返回 Promise，供独立设置窗口 await 到「配置确实填好了」再显示窗口。
  window.syncSettingsDrawer = ()=>{ return open(); };
  window.closeSettingsDrawer = close;
  const openBtn = $('#btnSettings'); if(openBtn) openBtn.onclick = open;
  // 设置内「打开快捷键设置」
  const scBtn = $('#setBtnShortcut');
  if(scBtn) scBtn.onclick = ()=>{ if(typeof openShortcutDrawer==='function') openShortcutDrawer(); };
  // 设置内「打开 SSL 设置…」
  const openSslBtn = $('#btnOpenSslSettings');
  if(openSslBtn) openSslBtn.onclick = ()=>{ if(typeof openSSLWindowIfSupported === 'function') openSSLWindowIfSupported(); };


  // 布局切换（QSEL 下拉框）：即时生效 + 自动保存（设置窗只写 layout 字段，避免覆盖主窗详情栏尺寸）
  const layoutSel = $('#setLayout');
  if(layoutSel) layoutSel.addEventListener('change', ()=>{
    const next = layoutSel.value === 'vertical' ? 'vertical' : 'horizontal';
    if(SETTINGS_WIN){
      state.layout = next;
      try{ localStorage.setItem(LAYOUT_KEY, next); }catch(e){}
      saveLayoutToServer(true);
      syncLayoutBtn();
      return;
    }
    applyLayout(next, true);
    syncLayoutBtn();
  });

  // 主题切换（三个图标按钮）：深色 / 浅色 / 跟随系统，点击坐标圆形扩散 + 即时生效 + 自动保存
  const tr = $('#themeRow');
  if(tr) tr.addEventListener('click', (e)=>{
    const b = e.target.closest('.theme-btn'); if(!b) return;
    const mode = b.dataset.theme;
    if(typeof applyThemeInteractive === 'function') applyThemeInteractive(mode, e, b);
    else applyTheme(mode, true);
  });

  // ==================== 本轮：设置项「改完即时生效」====================
  // 用户要求：面板里改任何一项都立刻落到内核，不再需要点「应用设置」。
  // 做法：把原「应用设置」的 body 构造抽成 collectSettingsBody，在任意控件 change
  // 时整表提交（与旧按钮完全同源，不会漏字段；后端本就支持部分字段更新）。

  // collectSettingsBody 收集面板上全部设置项（字段口径与原「应用设置」逐字一致）。
  function collectSettingsBody(){
    const val = (sel, dft)=>{ const el=$(sel); return el ? el.value : (dft===undefined?'':dft); };
    const chk = (sel)=>{ const el=$(sel); return el ? el.checked : false; };
    const ptVal = String(val('#setProxyType', 'http') || 'http').trim();
    return {
      proxyType: ptVal === 'socks5' ? 'socks5' : 'http',
      // （需求1）：监听网卡 / 监听端口 / 系统代理 三项已移出设置面板，
      // 因此**不进本 body** —— 否则每次改任何设置都会把端口打回 9000、
      // 把 systemProxy 写成 false（等于顺手把系统代理关掉）。
      // TLS 与上游策略（A2/A3/A6/A11）
      // （定板 Q1）：**不再**提交 ignoreHosts。它曾经是自催化循环的源头 ——
      // 设置抽屉里任何控件 change 都会整表 POST，把这个框里的「当前策略规则」当成
      // 「跳过解密的域名」写回，后端据此新建 exclude 策略并选中 ⇒ 策略被推成
      // exclude "*"（全部域名都不解密）。现在 SSL 策略只走 /api/sslproxying。
      sslInsecure: chk('#setSSLInsecure'),
      upstreamCaFile: String(val('#setUpstreamCA')||'').trim(),
      // 二级代理已独立为 /upstream 窗口管理，设置面板不再提交其字段，避免互相覆盖。
      clientCertFile: String(val('#setClientCert')||'').trim(),
      clientKeyFile: String(val('#setClientKey')||'').trim(),
      clientCertPassword: val('#setClientCertPass') || '',
      hostClientCerts: collectHostClientCerts(),
      allowLegacyTls: chk('#setAllowLegacyTLS'),
      skipLocalhost: chk('#setSkipLocalhost'),
      stripAltSvc: chk('#setStripAltSvc'),
      quicMode: String(val('#setQuicMode')||'block').trim() || 'block',
      anticache: chk('#setAntiCache'),
      anticomp: chk('#setAntiComp'),
      h2Enabled: chk('#setH2'),
      // A24：断点超时（秒）。空 / 非法 → 0 = 用默认；后端只接受 0 或 5~600。
      breakpointTimeoutSec:(function(){ const n = parseInt(val('#setBpTimeout'),10); return (isFinite(n) && n > 0) ? n : 0; })(),
      stickyCookie: chk('#setStickyCookie'),
      stickyAuth: chk('#setStickyAuth'),
      stickyHosts: String(val('#setStickyHosts')||'').trim(),
      proxyAuthUser: String(val('#setProxyAuthUser')||'').trim(),
      proxyAuthPass: val('#setProxyAuthPass') || '',
      proxyAllowClients: String(val('#setAllowClients')||'').trim(),
      // H4：**恒定下发**（空串也发）—— 后端「缺键则保留现值」，只有显式发才能清回默认
      proxyAccessMode: (String(val('#setAccessMode')||'').trim() || 'allow'),
      autoDebug: chk('#setAutoDebug'),
      // 最大保留会话数：仅当输入非空才带上（空则不下发）；解析 parseInt；非法/负 → 0
      ...(function(){ const s = String(val('#setMaxFlows')||'').trim(); if(s === '') return {}; const n = parseInt(s,10); return { maxFlows: (isFinite(n) && n >= 0) ? n : 0 }; })(),
      // ：保存路径统一根目录（空串 = 默认目录；后端「缺键保留现值」，所以恒定下发）
      storagePath: String(val('#setStoragePath')||'').trim(),
      // 正文落盘恒开：只保留磁盘上限；留空则不下发（后端保持现值 / 默认值）
      ...(function(){ const s = String(val('#setBodySpoolFileMB')||'').trim(); if(s === '') return {}; const n = parseInt(s,10); return { bodySpoolMaxFileMB: (isFinite(n) && n > 0) ? Math.round(n) : 0 }; })(),
      ...(function(){ const s = String(val('#setBodySpoolTotalMB')||'').trim(); if(s === '') return {}; const n = parseInt(s,10); return { bodySpoolMaxTotalMB: (isFinite(n) && n > 0) ? Math.round(n) : 0 }; })(),
      // 会话内存预算（输入单位 MB → 字节）：留空 → 不下发（后端闸门保留现值）；0 → 显式关闭；非法 → 0
      ...(function(){ const s = String(val('#setFlowBytesMB')||'').trim(); if(s === '') return {}; const n = parseInt(s,10); return { flowBytesBudget: (isFinite(n) && n > 0) ? Math.round(n)*1048576 : 0 }; })(),
    };
  }

  // applySettingsNow 把当前面板值立即写回内核。失败用 toast 报错（不静默吞掉）。
  async function applySettingsNow(opts){
    const o = opts || {};
    const hint = $('#setHint');
    if(hint){ hint.textContent = t('settings.saving'); hint.style.color = 'var(--fg3)'; }
    try{
      const res = await coreFetch(CORE+'/api/proxy/config',{
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify(collectSettingsBody())
      });
      const d = await res.json().catch(()=>({}));
      if(d.ok){
        if(hint){ hint.textContent = t('settings.saved'); hint.style.color = 'var(--green)'; }
        const ptEl = $('#setProxyType');
        updateProxyPill(d.listen, (ptEl && ptEl.value === 'socks5') ? 'socks5' : 'http');
        if(o.label) toast(t('settings.label_saved', { label: o.label }));
        // 设置窗口场景：通知主窗口重新拉配置刷新界面
        if(typeof applyUpstreamFromCfg === 'function') applyUpstreamFromCfg(d);
        signalCrossWindowSync();
        if(typeof refreshStoragePathEffective === 'function') refreshStoragePathEffective();
        if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      }else{
        const msg = d.error || t('settings.save_failed');
        if(hint){ hint.textContent = msg; hint.style.color = 'var(--red)'; }
        toast(t('settings.save_failed_msg', { msg: msg }));
        refillSettingsFromCore();   // 回填服务端真实当前值
      }
    }catch(e){
      const msg = coreErrText(e);
      if(hint){ hint.textContent = msg; hint.style.color = 'var(--red)'; }
      toast(t('settings.save_failed_msg', { msg: msg }));
    }
  }
  window.applySettingsNow = applySettingsNow;   // 设置窗口的实时同步逻辑也要用
  window.collectSettingsBody = collectSettingsBody;   // 供自验断言直接读取（maxFlows 设置项）

  // 校验失败时后端会整条回滚到旧值，但界面还显示着错值 —— 用户会以为生效了。
  // 失败分支重新拉一次配置，把**会参与校验的输入框**回填成服务端真实当前值
  // 。开关类不会校验失败，不动，避免把用户的浏览状态跳掉。
  async function refillSettingsFromCore(){
    try{
      const r = await fetch(CORE+'/api/proxy/config', {cache:'no-store'});
      const cfg = await r.json();
      const setV = (id, v)=>{ const el = document.getElementById(id); if(el) el.value = (v == null ? '' : String(v)); };
      setV('setUpstreamCA', cfg.upstreamCaFile || '');

      setV('setClientCert', cfg.clientCertFile || '');
      setV('setClientKey', cfg.clientKeyFile || '');
      setV('setClientCertPass', cfg.clientCertPassword || '');
      renderHostClientCertList(cfg.hostClientCerts || []);
      setV('setQuicMode', cfg.quicMode || 'block');
      if(typeof qsSyncEl === 'function' && $('#setQuicMode')) qsSyncEl($('#setQuicMode'));
      setV('setProxyAuthUser', cfg.proxyAuthUser || '');
      setV('setProxyAuthPass', cfg.proxyAuthPass || '');
      setV('setAllowClients', cfg.proxyAllowClients || '');
      setV('setStickyHosts', cfg.stickyHosts || '');
      setV('setStoragePath', cfg.storagePath || '');
      setV('setMaxFlows', (cfg.maxFlows === 0) ? '0' : (cfg.maxFlows || ''));
      setV('setBpTimeout', cfg.breakpointTimeoutSec || '');
      setV('setBodySpoolFileMB', cfg.bodySpoolMaxFileMB || '');
      setV('setBodySpoolTotalMB', cfg.bodySpoolMaxTotalMB || '');
      const fb = (cfg && cfg.flowBytesBudget) || 0;
      setV('setFlowBytesMB', fb > 0 ? Math.max(1, Math.round(fb/1048576)) : '');
      if(typeof refreshStoragePathEffective === 'function') refreshStoragePathEffective();
      if(typeof refreshTunPanel === 'function') refreshTunPanel();
    }catch(e){ /* 回填失败不叠加报错：原来的校验错误提示已经给出 */ }
  }

  // Phase 5 E1/E2：Windows Wintun TUN 状态加载与启停绑定
  var _tunPanelBound = false;
  var _lastTunData = null;
  var _lastStorageEff = '';
  var _lastStickyData = null;
  function renderTunPanelState(d){
    if(!d) return;
    const stEl = document.getElementById('setTunStatus');
    const btnToggle = document.getElementById('setTunToggleBtn');
    const incEl = document.getElementById('setTunInc');
    const excEl = document.getElementById('setTunExc');
    const ipv6El = document.getElementById('setTunIPv6');
    const cidrEl = document.getElementById('setTunBypassCidrs');
    const dnsEl = document.getElementById('setTunDNS');
    const staleBar = document.getElementById('setTunStaleBar');
    const tunBox = document.getElementById('setTunBox');
    if(!stEl || !btnToggle) return;
    const st = d.status || {};
    if(tunBox && st.supported === false){
      tunBox.hidden = true;
      return;
    }
    if(tunBox) tunBox.hidden = false;
    if(staleBar) staleBar.hidden = !st.staleRoutes;
    const cfg = d.config || {};
    btnToggle.dataset.running = st.running ? '1' : '0';
    btnToggle.textContent = t(st.running ? 'tun.btn_stop' : 'tun.btn_start');
    btnToggle.classList.toggle('on', !!st.running);
    const bits = [];
    bits.push(st.running ? t('tun.status_running', { active: st.activeConns || 0, total: st.totalConns || 0 }) : t('tun.status_stopped'));
    if(st.admin){
      bits.push(t('tun.admin'));
    } else if(st.helperActive || st.elevationMode === 'helper'){
      bits.push(t('tun.helper_active'));
    } else {
      bits.push(t('tun.uac_on_demand'));
    }
    if(st.wintunEmbedded){
      bits.push(t('tun.wintun_embedded'));
    } else {
      bits.push(t(st.wintunFound ? 'tun.wintun_ready' : 'tun.wintun_missing'));
    }
    if(st.outboundIface && st.outboundIface !== 'virtual'){
      bits.push(t('tun.outbound_iface', { name: st.outboundIface }));
    }
    if(st.routeWarning) bits.push(st.routeWarning);
    if(st.error) bits.push(t('tun.error_prefix', { msg: st.error }));
    stEl.textContent = bits.join(' · ');
    stEl.style.color = st.running ? 'var(--green)' : (st.staleRoutes ? 'var(--red)' : 'var(--fg3)');
    if(incEl && document.activeElement !== incEl) incEl.value = (cfg.includeProcesses || []).join(', ');
    if(excEl && document.activeElement !== excEl) excEl.value = (cfg.excludeProcesses || []).join(', ');
    if(ipv6El && document.activeElement !== ipv6El) ipv6El.checked = cfg.ipv6Enabled !== false;
    if(cidrEl && document.activeElement !== cidrEl) cidrEl.value = (cfg.bypassCidrs || []).join(', ');
    if(dnsEl && document.activeElement !== dnsEl) dnsEl.value = cfg.dnsUpstream || '';
  }
  async function refreshTunPanel(){
    const stEl = document.getElementById('setTunStatus');
    const btnToggle = document.getElementById('setTunToggleBtn');
    const btnSave = document.getElementById('setTunSaveBtn');
    const btnRecover = document.getElementById('setTunRecoverBtn');
    const incEl = document.getElementById('setTunInc');
    const excEl = document.getElementById('setTunExc');
    const ipv6El = document.getElementById('setTunIPv6');
    const cidrEl = document.getElementById('setTunBypassCidrs');
    const dnsEl = document.getElementById('setTunDNS');
    const tunBox = document.getElementById('setTunBox');
    if(!stEl || !btnToggle) return;
    if(tunBox && window.QPLAT && QPLAT.isMac){
      tunBox.hidden = true;
      return;
    }
    if(!_tunPanelBound){
      _tunPanelBound = true;
      btnToggle.addEventListener('click', async () => {
        const running = btnToggle.dataset.running === '1';
        btnToggle.disabled = true;
        try{
          // 无 body 的写请求同样必须带 application/json（csrfGuard 只看头），
          // 且响应不一定是 JSON：交给统一层判断，避免 r.json() 抛 SyntaxError。
          const d = await coreRequestJson(running ? '/api/tun/stop' : '/api/tun/start', { method: 'POST' });
          if(d && d.cancelled){
            if(typeof toast === 'function') toast(t('tun.elevation_cancelled'));
          } else if(d && d.ok === false && d.error){
            if(typeof toast === 'function') toast(t('tun.op_failed', { msg: d.error }));
          } else {
            if(typeof toast === 'function') toast(t(running ? 'tun.stopped' : 'tun.started'));
          }
        }catch(e){
          if(typeof toast === 'function') toast(t('tun.op_failed', { msg: coreErrText(e) }));
        } finally {
          btnToggle.disabled = false;
          refreshTunPanel();
        }
      });
      if(btnRecover){
        btnRecover.addEventListener('click', async () => {
          btnRecover.disabled = true;
          try{
            const d = await coreRequestJson('/api/tun/recover', { method: 'POST' });
            if(d && d.cancelled){
              if(typeof toast === 'function') toast(t('tun.elevation_cancelled'));
            } else if(d && d.ok === false && d.error){
              if(typeof toast === 'function') toast(t('tun.op_failed', { msg: d.error }));
            } else {
              if(typeof toast === 'function') toast(t(d && d.recovered ? 'tun.recovered' : 'tun.recover_none'));
            }
          }catch(e){
            if(typeof toast === 'function') toast(t('tun.op_failed', { msg: coreErrText(e) }));
          } finally {
            btnRecover.disabled = false;
            refreshTunPanel();
          }
        });
      }
      if(btnSave){
        btnSave.addEventListener('click', async () => {
          const splitCSV = (v) => String(v || '').split(/[,，\r\n]+/).map(s => s.trim()).filter(Boolean);
          const payload = {
            includeProcesses: splitCSV(incEl ? incEl.value : ''),
            excludeProcesses: splitCSV(excEl ? excEl.value : ''),
          };
          if(ipv6El) payload.ipv6Enabled = !!ipv6El.checked;
          if(cidrEl) payload.bypassCidrs = splitCSV(cidrEl.value);
          if(dnsEl) payload.dnsUpstream = String(dnsEl.value || '').trim();
          try{
            const r = await fetch(CORE + '/api/tun/config', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(payload),
            });
            const d = await r.json();
            if(typeof toast === 'function') toast(d.ok ? t('tun.filter_saved') : t('settings.save_failed_msg', { msg: (d.error || '') }));
            refreshTunPanel();
          }catch(e){
            if(typeof toast === 'function') toast(t('tun.filter_save_failed', { msg: String(e) }));
          }
        });
      }
    }
    try{
      const r = await fetch(CORE + '/api/tun/status', { cache: 'no-store' });
      if(!r.ok) return;
      const d = await r.json();
      _lastTunData = d;
      renderTunPanelState(d);
    }catch(_){}
  }


  // P1：按域名 mTLS 客户端证书列表渲染与收集
  function renderHostClientCertList(items){
    const box = document.getElementById('hostClientCertList');
    if(!box) return;
    const list = Array.isArray(items) ? items : [];
    if(!list.length){
      box.innerHTML = '<div class="u-muted-sm">' + esc(t('settings.hcc_empty')) + '</div>';
      return;
    }
    box.innerHTML = list.map((it, idx) =>
      '<div class="set-row set-hcc-row" data-hcc-row="' + idx + '">'
      + '<input class="finput set-hcc-host" data-hcc="host" type="text" placeholder="' + esc(t('settings.hcc_host_ph')) + '" value="' + esc(it.host || '') + '" spellcheck="false">'
      + '<input class="finput set-hcc-cert" data-hcc="certFile" type="text" placeholder="' + esc(t('settings.hcc_cert_ph')) + '" value="' + esc(it.certFile || '') + '" spellcheck="false">'
      + '<input class="finput set-hcc-key" data-hcc="keyFile" type="text" placeholder="' + esc(t('settings.hcc_key_ph')) + '" value="' + esc(it.keyFile || '') + '" spellcheck="false">'
      + '<input class="finput set-hcc-pwd" data-hcc="password" type="password" placeholder="' + esc(t('settings.hcc_pwd_ph')) + '" value="' + esc(it.password || '') + '" autocomplete="new-password">'
      + '<button class="btn sm" type="button" data-hcc-del="' + idx + '">' + esc(t('common.delete')) + '</button>'
      + '</div>'
    ).join('');
  }
  function refreshHostClientCertLocale(){
    const box = document.getElementById('hostClientCertList');
    if(!box) return;
    const rows = box.querySelectorAll('[data-hcc-row]');
    if(!rows.length){
      if(box.querySelector('.u-muted-sm')){
        box.innerHTML = '<div class="u-muted-sm">' + esc(t('settings.hcc_empty')) + '</div>';
      }
      return;
    }
    rows.forEach(row => {
      const setPh = (k, key) => { const el = row.querySelector('[data-hcc="' + k + '"]'); if(el) el.placeholder = t(key); };
      setPh('host', 'settings.hcc_host_ph');
      setPh('certFile', 'settings.hcc_cert_ph');
      setPh('keyFile', 'settings.hcc_key_ph');
      setPh('password', 'settings.hcc_pwd_ph');
      const del = row.querySelector('[data-hcc-del]');
      if(del) del.textContent = t('common.delete');
    });
  }
  function collectHostClientCerts(){
    const box = document.getElementById('hostClientCertList');
    if(!box) return [];
    const out = [];
    box.querySelectorAll('[data-hcc-row]').forEach(row => {
      const get = (k) => { const el = row.querySelector('[data-hcc="' + k + '"]'); return el ? el.value : ''; };
      const host = String(get('host') || '').trim();
      const certFile = String(get('certFile') || '').trim();
      const keyFile = String(get('keyFile') || '').trim();
      const password = get('password') || '';
      if(host || certFile || keyFile){
        out.push({ host, certFile, keyFile, password });
      }
    });
    return out;
  }
  const addHccBtn = document.getElementById('btnAddHostCert');
  if(addHccBtn){
    addHccBtn.onclick = ()=>{
      const cur = collectHostClientCerts();
      cur.push({ host:'', certFile:'', keyFile:'', password:'' });
      renderHostClientCertList(cur);
    };
  }
  const hccListEl = document.getElementById('hostClientCertList');
  if(hccListEl){
    hccListEl.addEventListener('click', (e)=>{
      const del = e.target.closest && e.target.closest('[data-hcc-del]');
      if(!del) return;
      const idx = parseInt(del.dataset.hccDel, 10);
      const cur = collectHostClientCerts();
      if(isFinite(idx) && idx >= 0 && idx < cur.length){
        cur.splice(idx, 1);
        renderHostClientCertList(cur);
        applySettingsNow({ label: t('settings.hcc_label') });
      }
    });
    hccListEl.addEventListener('change', (e)=>{
      if(e.target && e.target.dataset && e.target.dataset.hcc){
        const cur = collectHostClientCerts();
        // 仅当每条已填写的规则都包含域名和证书路径时再自动保存，避免用户刚填第一格就弹校验错
        if(cur.every(it => it.host && it.certFile)){
          applySettingsNow({ label: t('settings.hcc_label') });
        }
      }
    });
  }

  // syncProxyAuthBody 开关联动：关闭时收起输入区（关闭 = 不限制）。
  function syncProxyAuthBody(animate){
    const on = $('#setProxyAuthEnabled') ? $('#setProxyAuthEnabled').checked : false;
    const body = $('#proxyAuthBody');
    if(!body) return;
    if(window.QMOTION && typeof QMOTION.animateHeight === 'function'){
      QMOTION.animateHeight(body, on, { useHidden: true, instant: !animate });
    }else{
      body.hidden = !on;
    }
  }
  window.syncProxyAuthBody = syncProxyAuthBody;

  // 代理认证总开关：关闭时**清空**认证与白名单（两处都空 = 不限制，即旧版行为）。
  const paeEl = $('#setProxyAuthEnabled');
  if(paeEl){
    paeEl.onchange = async ()=>{
      syncProxyAuthBody(true);
      if(!paeEl.checked){
        if($('#setProxyAuthUser')) $('#setProxyAuthUser').value = '';
        if($('#setProxyAuthPass')) $('#setProxyAuthPass').value = '';
        if($('#setAllowClients'))  $('#setAllowClients').value  = '';
      }
      await applySettingsNow({ label: t(paeEl.checked ? 'settings.proxy_auth_label' : 'settings.proxy_auth_off') });
    };
  }

  // 其余设置项统一「改完即刻保存」：用事件委托覆盖整个面板。
  // 排除项 = 已有专门即时处理的开关（自动解密 / 自动调试 / 代理认证总开关）
  // 与纯前端项（代码配色走 localStorage，不发后端）。
  // ：setFontSearch（界面字体下拉的搜索框）同为纯前端项，一并排除。
  const _skipIds = { setAutoDecrypt:1, setAutoDebug:1, setProxyAuthEnabled:1, setCodeTheme:1, setLocale:1, setFontSearch:1, setJankLevel:1, setHistoryDir:1, btnHistoryDir:1, setLayout:1, setMotion:1, setTokenEnabled:1, aiTokName:1 };
  const setDrawerEl = $('#setDrawer');
  if(setDrawerEl){
    setDrawerEl.addEventListener('change', (e)=>{
      const el = e.target;
      if(!el) return;
      // AI 与 MCP 令牌分区走各自的 /api/ai/config 与 /api/mcp/tokens，绝不串写 /api/proxy/config
      if(el.closest && el.closest('[data-setpane^="ai-"]')) return;
      const id = el.id || '';
      if(id && (id.indexOf('setAi') === 0 || id.indexOf('aiTok') === 0)) return;
      // 只认设置面板自己的控件：无 id / 无 name 的（如主题、布局按钮触发的事件）跳过
      if(id){
        if(_skipIds[id]) return;
      }else if(!el.name){
        return;
      }
      if(id === 'setBpTimeout'){
        const n = parseInt(el.value, 10);
        if(el.value !== '' && (!isFinite(n) || n <= 0)){ toast(t('settings.invalid_number')); return; }
      }
      if(id === 'setMaxFlows'){
        const n = parseInt(el.value, 10);
        if(el.value !== '' && (!isFinite(n) || n < 0)){ toast(t('settings.invalid_number')); return; }
      }
      if(id === 'setBodySizeKB'){
        const n = parseInt(el.value, 10);
        if(el.value !== '' && (!isFinite(n) || n < 0)){ toast(t('settings.invalid_number')); return; }
      }
      if(id === 'setBodySpoolFileMB' || id === 'setBodySpoolTotalMB'){
        const n = parseInt(el.value, 10);
        if(el.value !== '' && (!isFinite(n) || n < 0)){ toast(t('settings.invalid_number')); return; }
      }
      if(id === 'setFlowBytesMB'){
        const n = parseInt(el.value, 10);
        if(el.value !== '' && (!isFinite(n) || n < 0)){ toast(t('settings.invalid_number')); return; }
      }
      applySettingsNow({});
    });
  }

  // A12：会话粘性的「已记住 N 条」提示 + 清空按钮。
  // 计数走 /api/sticky（GET），清空走 DELETE —— 粘性数据只在内存里，
  // 清空后不会自己长回来，用户能立刻看到变化（不必重启工具、不丢抓包现场）。
  // 注意写成 function 声明而不是 const 箭头函数：本块前面（配置回填处）会调用它，
  // const 处在暂时性死区里，连 typeof 都会抛 ReferenceError；函数声明才会提升。
  // 内存风险提示：`maxFlows` 填 0 = 不限制 ⇒ 会话与其正文长期驻留、无界增长。
  // 为什么用**函数声明**而非 const 箭头：本块之前（配置回填处）会先调用，
  // const 处在暂时性死区里连 typeof 都会抛 ReferenceError（同 refreshStickyHint 的理由）。
  function refreshMaxFlowsWarn(){
    const inp = document.getElementById('setMaxFlows');
    const warn = document.getElementById('setMaxFlowsWarn');
    if(!inp || !warn) return;
    if(!inp.dataset.warnBound){
      inp.dataset.warnBound = '1';
      inp.addEventListener('input', refreshMaxFlowsWarn);
    }
    warn.style.display = (String(inp.value || '').trim() === '0') ? '' : 'none';
  }
  window.refreshMaxFlowsWarn = refreshMaxFlowsWarn;   // 供自验断言直接调用（同 collectSettingsBody 的做法）


  // 「会话内存预算」= 0 / 留空（关闭）时的说明性提示（不是错误态，用弱色）。理由同上（函数声明可提升）。
  function refreshFlowBytesWarn(){
    const inp = document.getElementById('setFlowBytesMB');
    const warn = document.getElementById('setFlowBytesWarn');
    if(!inp || !warn) return;
    if(!inp.dataset.warnBound){
      inp.dataset.warnBound = '1';
      inp.addEventListener('input', refreshFlowBytesWarn);
    }
    const s = String(inp.value || '').trim();
    warn.style.display = (s === '' || s === '0') ? '' : 'none';
  }
  window.refreshFlowBytesWarn = refreshFlowBytesWarn;

  // ==================== 路径选择 / 打开====================
  // 只有桌面壳有原生对话框：能力由 /api/health 的 nativeDialogs 下发（probeOnline 搭车），
  // 没有能力时按钮保持 display:none —— 不画「点了没反应」的控件。
  function fmtBytesHuman(n){
    const v = Number(n) || 0;
    if(v < 1024) return Math.round(v) + ' B';
    const u = ['KB','MB','GB','TB'];
    let x = v / 1024, i = 0;
    while(x >= 1024 && i < u.length - 1){ x /= 1024; i++; }
    return (x >= 100 ? Math.round(x) : x.toFixed(1)) + ' ' + u[i];
  }

  // 规整用户给的路径：只做三件事，**不碰文件夹名中间的空格**。
  // ① 去首尾空白；② 只去**成对**的首尾引号（资源管理器「复制为路径」会带）；
  // ③ 去末尾多余反斜杠 —— 盘符根 C:\ 与 UNC 根保留。
  function normPickedPath(v){
    let s = String(v == null ? '' : v).trim();
    if(s.length >= 2){
      const a = s[0], b = s[s.length - 1];
      if((a === '"' && b === '"') || (a === "'" && b === "'")) s = s.slice(1, -1).trim();
    }
    // 盘符根 C:\ 与 UNC 根 \\server\share\ 保留；其余去掉末尾多余的斜杠。
    const isRoot = (x) => /^[A-Za-z]:[\\/]$/.test(x) || /^\\\\[^\\/]+[\\/][^\\/]+[\\/]?$/.test(x);
    while(s.length > 3 && /[\\/]$/.test(s) && !isRoot(s)) s = s.slice(0, -1);
    return s;
  }
  window.normPickedPath = normPickedPath;   // 供自验断言直接调用

  function refreshNativeDialogButtons(){
    const on = !!window.__nativeDialogs;
    const list = document.querySelectorAll('[data-np-pick],[data-np-open]');
    for(let i = 0; i < list.length; i++) list[i].style.display = on ? '' : 'none';
  }
  window.refreshNativeDialogButtons = refreshNativeDialogButtons;

  function renderStoragePathEffective(eff){
    const box = document.getElementById('setStoragePathEffective');
    if(!box) return;
    const el = document.getElementById('setStoragePath');
    const blank = !normPickedPath(el && el.value);
    // 需求：只在**输入为空**时显示「实际生效」—— 有值时这句话只是重复输入内容。
    if(!eff || !blank){
      box.style.display = 'none';
      box.dataset.effectivePath = '';
      return;
    }
    box.dataset.effectivePath = eff;
    box.style.display = '';
    box.textContent = t('settings.effective_dir', { dir: eff });
  }

  async function refreshStoragePathEffective(){
    const box = document.getElementById('setStoragePathEffective');
    if(!box) return;
    try{
      const r = await fetch(CORE + '/api/proxy/config', { cache:'no-store' });
      const d = await r.json();
      const eff = (d && d.effectiveStoragePath) || '';
      _lastStorageEff = eff;
      renderStoragePathEffective(eff);
    }catch(e){ box.style.display = 'none'; box.dataset.effectivePath = ''; }
  }

  // 保存路径会立刻搬运 bodies/history：先确认，体量异步填（目录大时统计要几百毫秒到几秒）。
  async function confirmStorageMove(cur, next){
    const p = openConfirm({
      html: t('settings.move_confirm_html', { cur: esc(cur || t('settings.default_dir')), next: esc(next) }),
      okText: t('settings.move_btn')
    });
    fetch(CORE + '/api/storage/stats', { cache:'no-store' }).then(r => r.json()).then(d => {
      const box = document.getElementById('cfmMoveSize');
      if(!box) return;
      if(!d || !d.ok){ box.textContent = t('settings.move_stat_fail'); return; }
      const files = ((d.bodies && d.bodies.files) || 0) + ((d.history && d.history.files) || 0);
      const trunc = (d.bodies && d.bodies.truncated) || (d.history && d.history.truncated);
      box.textContent = t('settings.move_stat_val', { size: (trunc ? '≥ ' : '') + fmtBytesHuman(d.totalBytes), files: files + (trunc ? '+' : '') });
    }).catch(() => {
      const box = document.getElementById('cfmMoveSize');
      if(box) box.textContent = t('settings.move_stat_fail');
    });
    return await p;
  }

  async function pickInto(targetId, mode, title, exts){
    const el = document.getElementById(targetId);
    if(!el) return;
    const isDir = mode === 'dir';
    let r;
    try{
      r = await fetch(CORE + (isDir ? '/api/pickdir' : '/api/pickfile'), {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({
          title: title || t(isDir ? 'settings.pick_folder' : 'settings.pick_file'),
          initial: normPickedPath(el.value),
          exts: exts || []
        })
      });
    }catch(e){ toast(t('settings.dialog_err')); return; }
    if(r.status === 501){
      window.__nativeDialogs = false; refreshNativeDialogButtons();
      toast(t('settings.pick_desktop_only'));
      return;
    }
    let d = null;
    try{ d = await r.json(); }catch(e){}
    if(!d || !d.ok){ toast((d && d.error) || t('settings.pick_failed')); return; }
    if(d.canceled) return;
    const next = normPickedPath(d.path);
    if(!next) return;
    if(targetId === 'setStoragePath' && next !== normPickedPath(el.value)){
      const ok = await confirmStorageMove(normPickedPath(el.value), next);
      if(!ok) return;
    }
    el.value = next;
    // 设置面板：change 事件由设置抽屉的事件委托接住 → applySettingsNow（即时生效）。
    if(typeof applySettingsNow === 'function'){
      // 直接调（能 await），而不是 dispatch 给事件委托 —— 保存路径要搬完文件才刷新「实际生效」。
      await applySettingsNow({});
    } else {
      el.dispatchEvent(new Event('change', { bubbles:true }));
    }
    if(targetId === 'setStoragePath') await refreshStoragePathEffective();
  }

  async function openPathFrom(targetId){
    const el = document.getElementById(targetId);
    let p = normPickedPath(el && el.value);
    if(!p){
      // 空值时打开「实际生效」的那个目录（保存路径 / AI 工作目录）。
      const box = document.getElementById(targetId + 'Effective');
      if(box){
        p = normPickedPath(box.dataset && box.dataset.effectivePath);
        if(!p && box.textContent){
          const m = /[：:]\s*(.+)$/.exec(box.textContent);
          if(m) p = normPickedPath(m[1]);
        }
      }
    }
    if(!p){ toast(t('settings.no_open_dir')); return; }
    try{
      const r = await fetch(CORE + '/api/reveal', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ path: p })
      });
      if(r.status === 501){ toast(t('jank.open_dir_desktop_only')); return; }
      if(!r.ok){ toast(t('settings.open_failed_plain')); }
    }catch(e){ toast(t('settings.open_failed_plain')); }
  }

  document.addEventListener('click', function(e){
    const pb = e.target.closest('[data-np-pick]');
    if(pb){
      e.preventDefault();
      const exts = String(pb.getAttribute('data-np-exts') || '').split(',').map(s => s.trim()).filter(Boolean);
      pickInto(pb.getAttribute('data-np-target'), pb.getAttribute('data-np-pick'), pb.getAttribute('data-np-title'), exts);
      return;
    }
    const ob = e.target.closest('[data-np-open]');
    if(ob){ e.preventDefault(); openPathFrom(ob.getAttribute('data-np-open')); }
  });

  // 手动编辑/清空路径时同步「实际生效」那一行的显隐（它只在空值时才该出现）。
  [
    { id:'setStoragePath', fn: refreshStoragePathEffective }
  ].forEach(function(it){
    const el = document.getElementById(it.id);
    if(!el) return;
    el.addEventListener('input', function(){
      const box = document.getElementById(it.id + 'Effective');
      if(!box) return;
      if(normPickedPath(el.value)) box.style.display = 'none';
      else it.fn();
    });
  });

  // 首屏补一次「实际生效目录」（不依赖用户打开设置抽屉）。
  setTimeout(function(){ refreshStoragePathEffective(); }, 800);
   // 供自验断言直接调用
  function renderStickyHint(d){
    const el=$('#stickyHint'); if(!el) return;
    if(!d){ el.textContent = t('settings.sticky_empty'); return; }
    el.textContent = t('settings.sticky_val', { cookies: d.cookies, auths: d.auths });
  }
  async function refreshStickyHint(){
    const el=$('#stickyHint'); if(!el) return;
    try{
      const res=await fetch(CORE+'/api/sticky');
      if(!res.ok){ _lastStickyData = null; renderStickyHint(null); return; }
      const d=await res.json();
      _lastStickyData = d;
      renderStickyHint(d);
    }catch(e){ _lastStickyData = null; renderStickyHint(null); }
  }
  if($('#btnStickyClear')) $('#btnStickyClear').onclick=async()=>{
    try{
      const res=await coreFetch(CORE+'/api/sticky',{method:'DELETE',headers:{'Content-Type':'application/json'}});
      const d=await res.json().catch(()=>({}));
      if(d.ok){ toast(t('settings.sticky_cleared')); refreshStickyHint(); }
      else toast(t('settings.clear_failed_msg', { msg: (d.error || t('io.unknown_error')) }));
    }catch(e){ toast(t('settings.clear_failed_msg', { msg: coreErrText(e) })); }
  };

  // 自动解密开关（即时生效，未装证书时拦截并弹窗引导）
  $('#setAutoDecrypt').onchange=async(e)=>{
    const enable = e.target.checked;
    const ok = await toggleAutoDecrypt(enable);
    if(!ok) e.target.checked = !!sslEnabled;
  };

  // 需求3：自动调试开关（持久化到内核配置，下次启动生效）
  const autoDebugBox = $('#setAutoDebug');
  if(autoDebugBox){
    autoDebugBox.onchange = async (e)=>{
      const enable = e.target.checked;
      try{
        const res = await coreFetch(CORE + '/api/proxy/config', {
          method:'POST', headers:{'Content-Type':'application/json'},
          body: JSON.stringify({ autoDebug: enable })
        });
        const d = await res.json().catch(()=>({}));
        if(d.ok){
          if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
          toast(t(enable ? 'settings.auto_debug_on' : 'settings.auto_debug_off'));
        } else {
          e.target.checked = !enable;
          toast(t('settings.save_failed_msg', { msg: (d.error || t('io.unknown_error')) }));
        }
      }catch(err){ e.target.checked = !enable; toast(t('settings.save_failed_msg', { msg: coreErrText(err) })); }
    };
  }

  // 语言切换时同步原地刷新设置面板所有动态文案（避免 applyDom 覆写回初始占位文案）
  window.syncSettingsDynamicLocale = function(){
    if(_lastStorageEff) renderStoragePathEffective(_lastStorageEff);
    if(_lastTunData) renderTunPanelState(_lastTunData);
    if(_lastStickyData) renderStickyHint(_lastStickyData);
    if(typeof refreshFlowBytesWarn === 'function') refreshFlowBytesWarn();
    refreshHostClientCertLocale();
    const conflictBar = $('#scConflictBar');
    if(conflictBar && !conflictBar.hidden && scPendingConflict){
      scShowConflictBar(scPendingConflict.id, scPendingConflict.sc, scPendingConflict.conflictIds);
    }
  };
}

// 状态文案随抓包态在「代理监听 / 已暂停」间切换；状态点绿=抓包中、灰=暂停；
// 右上角主按钮随状态在「▶ 调试 / ⏸ 暂停」之间切换。
function updateCaptureUI(capturing, addr){
  const pill = $('#capturePill');
  if(pill) pill.classList.toggle('paused', !capturing);
  const capEl = $('#captureText');
  if(capEl) capEl.textContent = t(capturing ? 'cap.listening' : 'cap.paused');
  const a = $('#captureAddr');
  if(a && addr) a.textContent = String(addr).replace(/^https?:\/\//,'');
  const play = document.querySelector('#btnSim .ic-play');
  const pause = document.querySelector('#btnSim .ic-pause');
  const label = $('#btnSimLabel');
  // 注意：Chromium 的 SVG 元素没有 hidden IDL setter，必须用 toggleAttribute 操作 HTML 特性
  if(play) play.toggleAttribute('hidden', !!capturing);
  if(pause) pause.toggleAttribute('hidden', !capturing);
  if(label) label.textContent = t(capturing ? 'cap.btn_pause' : 'cap.btn_debug');
  const sim = $('#btnSim');
  if(sim) sim.dataset.tip = t(capturing ? 'cap.tip_pause' : 'cap.tip_start');
}

// 系统代理状态校准：界面显示的是「Windows 实际状态」，而不是配置里"本程序自认为持有"的值。
//
// 为什么必须校准：「自动启用」在开始抓包时会先把系统代理写进注册表、再回写配置，
// 而前端只在初始化时拉过一次配置 —— 用户点「调试」后界面不会自己刷新，
// 于是注册表已经生效、开关却仍是关闭态（用户报障的正是这个）。
// 触发时机：抓包开关切换后、打开设置面板时、窗口重新获得焦点时。
// （需求1）：系统代理的**当前开关状态**。
// 原先这个状态只存在设置面板的那个 checkbox 里（顶栏地球图标、菜单项都去读它）；
// 该开关已随设置面板「系统代理」一节一并移除，于是把状态提到模块变量。
// 写入点 = /api/proxy/config 的三处回填、setSystemProxy 的乐观更新，以及紧接着用注册表真实值做的一次校准。
let sysProxyOn = false;
let _sysProxySyncAt = 0;
async function syncSysProxyState(force){
  const now = Date.now();
  if(!force && now - _sysProxySyncAt < 1200) return undefined; // 节流，避免频繁请求
  _sysProxySyncAt = now;
  try{
    const r = await fetch(CORE + '/api/proxy/config', {cache:'no-store'});
    if(!r.ok) return undefined;
    const payload = await r.json();
    const cfg = payload.config || payload;
    const actual = typeof payload.systemProxyActual === 'boolean' ? payload.systemProxyActual : !!cfg.systemProxy;
    // （需求1A）：设置面板的「系统代理」整节已移除，原「被其他程序改写」的
    // 漂移提示条随之下线（它原先只在设置面板里显示）。真实开关状态改存模块变量 sysProxyOn ——
    // 顶栏地球图标、「代理」菜单都从这里取，不再依赖设置里的 checkbox。
    // 注：后端仍会返回 systemProxyDrift，只是界面不再呈现。
    sysProxyOn = !!actual;
    if(typeof window.__qingScheduleMacMenuStateSync === 'function') window.__qingScheduleMacMenuStateSync();
    if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
    return actual;
  }catch(e){ return undefined; }
}

// setCapturing 统一的抓包启停入口（顶栏胶囊 / 右上角「▶ 调试」/ 设置「自动调试」都走这里）
async function setCapturing(enable, opts){
  const silent = opts && opts.silent;
  // ：先切 UI 再发请求；历史保存改到「暂停成功之后」后台静默进行。
  // 以前先 await saveCurrentBatch（逐条 fsync + 复制正文文件），几千条会话会让暂停卡好几秒。
  updateCaptureUI(enable, $('#captureAddr') ? $('#captureAddr').textContent : '');
  if(!enable) setListTab('flows');
  try{
    const res = await fetch(CORE + '/api/capturing', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({enable})
    });
    const d = await res.json();
    if(d.ok){
      // 暂停成功后再后台补存历史（静默：成功失败都不弹，失败下一轮自动重试）
      if(!enable) saveCurrentBatch(t('cap.autosave_reason'), true);
      updateCaptureUI(enable, d.listen);
      if(!silent){
        if(enable && sslEnabled && certVerified && certInstalled === false){
          toast(t('cap.started_no_cert'));
        }else{
          toast(enable ? t('cap.started_listen', { addr: (d.listen || '') }) : t('cap.paused_released'));
        }
      }
      // 恢复抓包：开启新批次，后续数据归入新批次
      if(enable){
        histState.sessionStart = Date.now();
        histState.savedCount = 0;
      }
      // 开关抓包会联动系统代理（自动启用 / 恢复上次设置 / 暂停时清理），
      // ：把新状态回写进菜单缓存。
      // 不回写的后果：「点菜单『运行』→ 再开菜单」看到的还是旧勾 ——
      // 因为 menuCfgRefresh 只在开菜单时拉，而重绘用的还是 _menuCfg 的旧值。
      try{ if(_menuCfg) _menuCfg.capturing = !!enable; }catch(e){}
      try{ state.capturing = !!enable; }catch(e){}
      // 这里立刻按注册表真实状态校准界面，否则开关会停在旧状态。
      syncSysProxyState(true);
      // 状态切换后立刻探测一次，恢复可能被系统代理中断的连接
      setTimeout(probeOnline, 600);
      return true;
    }
    updateCaptureUI(!enable, $('#captureAddr') ? $('#captureAddr').textContent : ''); // 回滚
    syncSysProxyState(true);
    if(!silent) toast(d.error || t('cap.op_failed'));
    return false;
  }catch(e){
    updateCaptureUI(!enable, $('#captureAddr') ? $('#captureAddr').textContent : ''); // 回滚
    syncSysProxyState(true);
    if(!silent) toast(t('cap.toggle_retrying'));
    setTimeout(probeOnline, 800);
    return false;
  }
}

// setSystemProxy 统一的系统代理开关（顶栏地球按钮 / 「代理」菜单都走这里）
// （需求1）：设置面板里的系统代理开关已移除，状态存模块变量 sysProxyOn。
async function setSystemProxy(enable){
  // （需求1）：系统代理开关已不在设置面板里，状态改由模块变量 sysProxyOn 承载。
  const prev = sysProxyOn;
  sysProxyOn = !!enable;
  if(typeof window.__qingScheduleMacMenuStateSync === 'function') window.__qingScheduleMacMenuStateSync();
  try{
    const res = await coreFetch(CORE + '/api/systemproxy', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ enable })
    });
    const d = await res.json().catch(()=>({}));
    if(d.ok){
      toast(enable ? t(d.autoSwitchedWeb ? 'cap.sysproxy_auto_web' : 'cap.sysproxy_on') : t('cap.sysproxy_off'));
    } else {
      sysProxyOn = prev;
      if(typeof window.__qingScheduleMacMenuStateSync === 'function') window.__qingScheduleMacMenuStateSync();
      toast(d.error || t('cap.sysproxy_fail'));
    }
  }catch(e){
    sysProxyOn = prev;
    if(typeof window.__qingScheduleMacMenuStateSync === 'function') window.__qingScheduleMacMenuStateSync();
    toast(t('cap.sysproxy_fail_msg', { msg: coreErrText(e) }));
  }
  if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
  // （需求1）：批31③ 原先把「改完立刻按注册表真实值校准 + 通知其它窗口」挂在
  // 设置面板那个已被删除的系统代理开关上。开关没了，但这套动作的**目的**与控件在哪无关 ——
  // 顶栏地球按钮 / 「代理」菜单现在是唯二入口，把口径搬到这里。
  // 而且现在更需要：设置面板不再显示系统代理，地球图标是全应用**唯一**的指示，
  // 只靠乐观更新的话，被别的程序改写注册表后界面不会自愈（要等失焦再聚焦）。
  if(typeof syncSysProxyState === 'function') await syncSysProxyState(true);
  if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
}

// 抓包开关交互
function bindCaptureToggle(){
  // 需求3：状态胶囊（#capturePill）仅作状态展示，不再绑定点击开关；
  // 抓包启停统一由右上角「调试/暂停」主按钮（#btnSim）控制。
  // 「刷新监听地址」改为「切换IP」。
  // 原来只是把同一个值再读一遍，没有任何实际作用；现在展开本机网卡 IP 列表供切换。
  //
  // ⚠ 必须改在**这一处**，不能另加一个 onclick —— `onclick` 是**单值属性**，
  // 后赋值的会整体覆盖前面的。本轮就是这么踩的：新代码里又绑了一次，
  // 结果被这里的旧处理器顶掉，按钮看着「绑上了」（typeof 是 function），
  // 点下去却执行的是旧的刷新逻辑（菜单永远不弹）。
  $('#btnRefreshAddr').onclick = async (e)=>{
    if(e && e.stopPropagation) e.stopPropagation();
    // 缺陷修复：再点一次 = 收起。以前只开不关，而 stopPropagation
    // 又挡住了 document 的「点外面关」，于是打开后再点「切换IP」只会重开、关不掉。
    const _im = $('#ipMenu');
    if(_im && _im.classList.contains('show')){ ipMenuClose(); return; }
    await ipMenuOpen($('#btnRefreshAddr'));
  };
}

// 兼容旧调用名：更新顶部代理状态胶囊
function updateProxyPill(addr, proxyType){
  updateCaptureUI(true, addr);
}

// ---------- 快捷键：全量配置与双栏 /shortcuts 窗口 ----------
const SC_KEY = 'qing.shortcut';
const SC_DEFAULT = { ctrl:true, shift:true, alt:false, key:'r' };
let scCurrent = { ...SC_DEFAULT };

const SC_HL_KEY = 'qing.shortcut.highlight';
const SC_HL_DEFAULT = 'alt';            // alt | ctrl
let scHLMod = SC_HL_DEFAULT;
let scRecording = false;                // 兼容标志：是否正在录制快捷键
let scActiveCat = 'all';
let scFilterMode = 'all';               // all | modified | conflict | unbound
let scPendingConflict = null;           // { id, sc, conflictIds }

function scHLLoad(){
  if(window.QSC && typeof QSC.getHlMod === 'function'){
    scHLMod = QSC.getHlMod();
    return;
  }
  try{ const v = localStorage.getItem(SC_HL_KEY); if(v === 'alt' || v === 'ctrl') scHLMod = v; }catch(e){}
}
function scHLSave(){
  if(window.QSC && typeof QSC.setHlMod === 'function'){
    QSC.setHlMod(scHLMod);
    return;
  }
  try{ localStorage.setItem(SC_HL_KEY, scHLMod); }catch(e){}
}
function scHLText(key){
  return (scHLMod === 'ctrl' ? 'Ctrl+' : 'Alt+') + key;
}
function hlHotkeyMatches(e){
  if(window.QSC){
    return QSC.ENTRIES.some(it => it.cat === 'highlight' && QSC.matchesId(it.id, e));
  }
  if(HL_HOTKEY[e.key] === undefined) return false;
  if(scHLMod === 'ctrl') return (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey;
  return e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey;
}

function scSetRecordingId(id){
  scRecording = !!id;
  if(window.QSC && typeof QSC.setRecording === 'function') QSC.setRecording(id || '');
}

function scHideConflictBar(){
  scPendingConflict = null;
  const bar = $('#scConflictBar');
  if(bar) bar.hidden = true;
}

function scShowConflictBar(id, sc, conflictIds){
  scPendingConflict = { id, sc, conflictIds };
  const bar = $('#scConflictBar');
  const txt = $('#scConflictText');
  if(!bar || !txt || !window.QSC) return;
  const names = conflictIds.map(cid => {
    const it = QSC.ENTRY_BY_ID[cid];
    return '「' + (it ? it.label : cid) + '」';
  }).join('、');
  const curIt = QSC.ENTRY_BY_ID[id];
  txt.textContent = t('sc.conflict_confirm', { key: QSC.formatBind(sc), names: names, label: (curIt ? curIt.label : id) });
  bar.hidden = false;
}

function scMatchesFilter(it, conflicts){
  if(scFilterMode === 'all') return true;
  if(it.readonly) return false;
  if(scFilterMode === 'modified') return QSC.isModified(it.id);
  if(scFilterMode === 'conflict') return !!(conflicts[it.id] && conflicts[it.id].length);
  if(scFilterMode === 'unbound') return QSC.isUnbound(it.id);
  return true;
}

function scCanAnimate(){
  const b = document.body;
  if(b && (b.classList.contains('booting') || b.classList.contains('motion-reduced'))) return false;
  if(b && b.getAttribute('data-motion') === 'system' && window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return false;
  return true;
}

function scSyncNavInd(nav, animate){
  if(!nav) return;
  if(typeof window.setSyncNavIndicator === 'function'){
    window.setSyncNavIndicator(nav, 'data-sccat', !!animate);
  }else if(typeof syncTabIndicator === 'function'){
    syncTabIndicator(nav, {
      variant: 'setnav',
      activeSel: '.set-nav-item.active',
      keyAttr: 'data-sccat',
      animate: !!animate && scCanAnimate()
    });
  }
}

function scRenderNav(conflicts, animate){
  const nav = $('#scNav');
  if(!nav || !window.QSC) return;
  const cats = QSC.CATEGORIES || [];
  const existing = Array.from(nav.querySelectorAll('button.set-nav-item[data-sccat]'));
  const canReuse = existing.length === cats.length
    && existing.every((b, idx) => b.getAttribute('data-sccat') === cats[idx].id);

  if(!canReuse){
    nav.innerHTML = cats.map(c => {
      const items = c.id === 'all' ? QSC.ENTRIES : QSC.ENTRIES.filter(it => it.cat === c.id);
      const hasConflict = items.some(it => conflicts[it.id] && conflicts[it.id].length);
      const active = scActiveCat === c.id;
      const aria = c.label + ' (' + items.length + ')';
      return '<button type="button" class="set-nav-item' + (active ? ' active' : '') + '" role="tab" aria-selected="' + (active ? 'true' : 'false') + '" aria-label="' + esc(aria) + '" data-sccat="' + esc(c.id) + '">'
        + (typeof qSvg === 'function' ? qSvg(c.icon, 'set-nav-ico') : '')
        + '<span class="sc-nav-lbl">' + esc(c.label) + '</span>'
        + '<span class="sc-nav-cnt' + (hasConflict ? ' warn' : '') + '">' + items.length + '</span>'
        + '</button>';
    }).join('');
    if(typeof window.setSyncNarrowNavTips === 'function') window.setSyncNarrowNavTips(nav);
  }else{
    // 原地更新选中态、文案与徽章，保留 .qtab-ind-setnav 节点以维持滑动过渡。
    const isNarrow = !!(window.matchMedia && window.matchMedia('(max-width: 559px)').matches);
    cats.forEach((c, idx) => {
      const btn = existing[idx];
      const items = c.id === 'all' ? QSC.ENTRIES : QSC.ENTRIES.filter(it => it.cat === c.id);
      const hasConflict = items.some(it => conflicts[it.id] && conflicts[it.id].length);
      const active = scActiveCat === c.id;
      const aria = c.label + ' (' + items.length + ')';
      btn.classList.toggle('active', active);
      btn.setAttribute('aria-selected', active ? 'true' : 'false');
      btn.setAttribute('aria-label', aria);
      if(isNarrow) btn.setAttribute('data-tip', aria);
      else btn.removeAttribute('data-tip');
      const lbl = btn.querySelector('.sc-nav-lbl');
      if(lbl && lbl.textContent !== c.label) lbl.textContent = c.label;
      const cnt = btn.querySelector('.sc-nav-cnt');
      if(cnt){
        const nStr = String(items.length);
        if(cnt.textContent !== nStr) cnt.textContent = nStr;
        cnt.classList.toggle('warn', hasConflict);
      }
    });
  }
  scSyncNavInd(nav, !!animate && canReuse);
}

function scRowHTML(it, conflicts, recId){
  const isRec = recId === it.id;
  if(it.readonly){
    const txt = QSC.getText(it.id);
    return '<div class="sc-row" data-scid="' + esc(it.id) + '">'
      + '<div class="sc-row-info">'
      +   '<div class="sc-row-title">' + esc(it.label) + ' <span class="sc-badge fixed">' + esc(t('sc.system_fixed')) + '</span></div>'
      +   (it.desc ? '<div class="sc-row-desc">' + esc(it.desc) + '</div>' : '')
      + '</div>'
      + '<div class="sc-row-key"><span class="kbd">' + esc(txt) + '</span></div>'
      + '<div class="sc-row-acts"></div>'
      + '</div>';
  }
  const cIds = conflicts[it.id] || [];
  const hasConflict = cIds.length > 0;
  const mod = QSC.isModified(it.id);
  const unbound = QSC.isUnbound(it.id);
  const keyText = isRec ? t('sc.press_key') : (unbound ? t('sc.unset') : QSC.getText(it.id));
  const kbdCls = 'kbd' + (isRec ? ' rec' : (hasConflict ? ' conflict' : (unbound ? ' empty' : (mod ? ' mod' : ''))));
  const cNames = hasConflict ? cIds.map(cid => (QSC.ENTRY_BY_ID[cid] || {}).label || cid).join('、') : '';
  const badges = (mod ? '<span class="sc-badge mod">' + esc(t('sc.modified')) + '</span>' : '')
    + (hasConflict ? '<span class="sc-badge conflict" data-tip="' + esc(t('sc.conflict_tip', { names: cNames })) + '">' + esc(t('sc.conflict')) + '</span>' : '');
  const rowCls = 'sc-row' + (isRec ? ' is-recording' : '') + (hasConflict ? ' is-conflict' : '');
  return '<div class="' + rowCls + '" data-scid="' + esc(it.id) + '">'
    + '<div class="sc-row-info">'
    +   '<div class="sc-row-title">' + esc(it.label) + ' ' + badges + '</div>'
    +   (it.desc ? '<div class="sc-row-desc">' + esc(it.desc) + '</div>' : '')
    + '</div>'
    + '<div class="sc-row-key"><span class="' + kbdCls + '">' + esc(keyText) + '</span></div>'
    + '<div class="sc-row-acts">'
    +   (mod ? '<button type="button" class="btn sm ghost sc-act-btn sc-act-reset" data-scact="reset" data-tip="' + esc(t('sc.reset_tip')) + '">' + esc(t('sc.reset')) + '</button>' : '')
    +   '<button type="button" class="btn sm sc-act-btn sc-act-edit' + (isRec ? ' on' : '') + '" data-scact="edit">' + esc(isRec ? t('common.cancel') : t('sc.edit')) + '</button>'
    +   '<button type="button" class="btn sm ghost sc-act-btn sc-act-clear" data-scact="clear"' + (unbound ? ' disabled' : ' data-tip="' + esc(t('sc.unbind_tip')) + '"') + '>' + esc(t('sc.unbind')) + '</button>'
    + '</div>'
    + '</div>';
}

function startScCapture(id){
  const targetId = id || 'flows.clear';
  scHideConflictBar();
  scSetRecordingId(targetId);
  renderScTable();
  const it = window.QSC && QSC.ENTRY_BY_ID[targetId];
  toast(t('sc.press_new_toast', { label: (it ? it.label : '') }));
}

function renderScTable(opts){
  opts = opts || {};
  const listEl = $('#scList');
  if(!listEl || !window.QSC) return;
  const conflicts = QSC.computeConflicts();
  scRenderNav(conflicts, !!opts.navAnim);

  const searchEl = $('#scSearch');
  const q = searchEl ? String(searchEl.value || '').trim().toLowerCase() : '';
  const recId = QSC.getRecording();

  const pool = scActiveCat === 'all'
    ? QSC.ENTRIES
    : QSC.ENTRIES.filter(it => it.cat === scActiveCat);

  const filtered = pool.filter(it => {
    if(!scMatchesFilter(it, conflicts)) return false;
    if(!q) return true;
    const keyTxt = QSC.getText(it.id) + ' ' + QSC.getTextPlain(it.id);
    const hay = (it.label + ' ' + (it.desc || '') + ' ' + keyTxt + (it.readonly ? ' ' + t('sc.system_fixed') : '')).toLowerCase();
    return hay.indexOf(q) >= 0;
  });

  // 状态筛选分段高亮
  document.querySelectorAll('#scFilterSeg .qseg-btn').forEach(b => {
    const on = b.dataset.scfilter === scFilterMode;
    b.classList.toggle('on', on);
    b.setAttribute('aria-selected', on ? 'true' : 'false');
  });
  const segEl = document.getElementById('scFilterSeg');
  if(segEl && typeof syncTabIndicator === 'function'){
    syncTabIndicator(segEl, {
      variant:'seg',
      activeSel:'.qseg-btn.on',
      keyAttr:'data-scfilter',
      animate: !!opts.filterAnim && scCanAnimate()
    });
  }

  // 底部统计
  const stat = $('#scStat');
  if(stat){
    const conflictCount = Object.keys(conflicts).length;
    const modCount = QSC.ENTRIES.filter(it => !it.readonly && QSC.isModified(it.id)).length;
    const parts = [];
    parts.push((q || scFilterMode !== 'all' || scActiveCat !== 'all')
      ? t('sc.stat_filtered', { shown: filtered.length, total: QSC.ENTRIES.length })
      : t('sc.stat_total', { total: QSC.ENTRIES.length }));
    if(modCount) parts.push(t('sc.stat_mod', { n: modCount }));
    if(conflictCount) parts.push(t('sc.stat_conflict', { n: conflictCount }));
    stat.textContent = parts.join(' · ');
  }

  const emp = $('#scEmpty');
  if(!filtered.length){
    listEl.innerHTML = '';
    if(emp) emp.classList.add('show');
    return;
  }
  if(emp) emp.classList.remove('show');

  // 重建列表前记录高亮分段滑块的旧几何，使切换 Alt/Ctrl 时可平滑滑动。
  const oldHlSeg = document.getElementById('scHlModSeg');
  const prevHlKey = oldHlSeg ? oldHlSeg._indKey : undefined;
  const prevHlRect = oldHlSeg ? oldHlSeg._indRect : undefined;

  // 高亮分组顶部保留批量切换修饰键快捷分段
  let html = '';
  const showHlBanner = (scActiveCat === 'highlight' || (scActiveCat === 'all' && !q && scFilterMode === 'all'));
  const groups = QSC.CATEGORIES.filter(c => c.id !== 'all' && (scActiveCat === 'all' || c.id === scActiveCat));
  groups.forEach(g => {
    const gItems = filtered.filter(it => it.cat === g.id);
    if(!gItems.length) return;
    if(g.id === 'highlight' && showHlBanner){
      const curMod = QSC.getHlMod();
      html += '<div class="sc-hl-banner">'
        + '<span class="sc-hl-banner-txt">' + esc(t('sc.hl_batch_tip')) + '</span>'
        + '<div class="qseg sc-hl-seg" id="scHlModSeg" role="tablist">'
        +   '<button type="button" class="qseg-btn' + (curMod === 'alt' ? ' on' : '') + '" data-schlmod="alt" role="tab" aria-selected="' + (curMod === 'alt' ? 'true' : 'false') + '">' + esc(t('sc.hl_all_alt')) + '</button>'
        +   '<button type="button" class="qseg-btn' + (curMod === 'ctrl' ? ' on' : '') + '" data-schlmod="ctrl" role="tab" aria-selected="' + (curMod === 'ctrl' ? 'true' : 'false') + '">' + esc(t('sc.hl_all_ctrl')) + '</button>'
        + '</div>'
        + '</div>';
    }
    html += '<section class="sc-group">'
      + '<div class="sc-group-head"><span>' + esc(g.label) + '</span><span class="sc-group-cnt">' + esc(t('sc.group_cnt', { n: gItems.length })) + '</span></div>'
      + gItems.map(it => scRowHTML(it, conflicts, recId)).join('')
      + '</section>';
  });
  listEl.innerHTML = html;

  const newHlSeg = document.getElementById('scHlModSeg');
  if(newHlSeg && typeof syncTabIndicator === 'function'){
    syncTabIndicator(newHlSeg, {
      variant:'seg',
      activeSel:'.qseg-btn.on',
      keyAttr:'data-schlmod',
      prevKey: opts.hlAnim ? prevHlKey : undefined,
      prevRect: opts.hlAnim ? prevHlRect : undefined,
      animate: !!opts.hlAnim && scCanAnimate()
    });
  }
  if(opts.paneDir !== undefined && opts.paneDir !== null && typeof window.setApplyPaneMotion === 'function'){
    window.setApplyPaneMotion(listEl, opts.paneDir, true);
  }
}

function bindScTable(){
  const page = $('#scPage');
  if(!page || page._scBound) return;
  page._scBound = true;

  const nav = $('#scNav');
  if(nav){
    nav.addEventListener('click', (e) => {
      const b = e.target.closest('[data-sccat]');
      if(!b) return;
      const nextCat = b.dataset.sccat || 'all';
      if(nextCat === scActiveCat) return;
      const cats = (window.QSC && QSC.CATEGORIES) || [];
      const oldIdx = cats.findIndex(c => c.id === scActiveCat);
      const newIdx = cats.findIndex(c => c.id === nextCat);
      const dir = (oldIdx >= 0 && newIdx >= 0 && newIdx !== oldIdx) ? (newIdx > oldIdx ? 1 : -1) : 0;
      scActiveCat = nextCat;
      scSetRecordingId('');
      scHideConflictBar();
      renderScTable({ navAnim: true, paneDir: dir });
      const scr = $('#scScroll');
      if(scr) scr.scrollTop = 0;
    });
  }

  const seg = $('#scFilterSeg');
  if(seg){
    seg.addEventListener('click', (e) => {
      const b = e.target.closest('[data-scfilter]');
      if(!b) return;
      const nextMode = b.dataset.scfilter || 'all';
      if(nextMode === scFilterMode) return;
      scFilterMode = nextMode;
      scSetRecordingId('');
      scHideConflictBar();
      renderScTable({ filterAnim: true, paneDir: 0 });
    });
  }

  const listEl = $('#scList');
  if(listEl){
    listEl.addEventListener('click', (e) => {
      const hlBtn = e.target.closest('[data-schlmod]');
      if(hlBtn){
        const mod = hlBtn.dataset.schlmod === 'ctrl' ? 'ctrl' : 'alt';
        scSetRecordingId('');
        scHideConflictBar();
        scHLMod = mod;
        QSC.setHlMod(mod);
        renderScTable({ hlAnim: true });
        const conflicts = QSC.computeConflicts();
        const hasC = Object.keys(conflicts).length > 0;
        toast(t('sc.hl_switched', { mod: (mod === 'ctrl' ? 'Ctrl' : 'Alt'), warn: (hasC ? t('sc.hl_conflict_warn') : '') }));
        return;
      }
      const actBtn = e.target.closest('[data-scact]');
      if(!actBtn || actBtn.disabled) return;
      const row = actBtn.closest('.sc-row');
      const id = row ? row.getAttribute('data-scid') : '';
      if(!id) return;
      const act = actBtn.dataset.scact;
      if(act === 'edit'){
        if(QSC.getRecording() === id){
          scSetRecordingId('');
          renderScTable();
        }else{
          startScCapture(id);
        }
        return;
      }
      if(act === 'reset'){
        scSetRecordingId('');
        scHideConflictBar();
        QSC.resetOne(id);
        loadShortcut();
        renderScTable();
        toast(t('sc.reset_done'));
        return;
      }
      if(act === 'clear'){
        scSetRecordingId('');
        scHideConflictBar();
        QSC.setBinding(id, { ctrl:false, shift:false, alt:false, meta:false, key:'' });
        loadShortcut();
        renderScTable();
        toast(t('sc.unbound'));
      }
    });
  }

  const cRep = $('#scConflictReplace');
  if(cRep){
    cRep.onclick = () => {
      const pc = scPendingConflict;
      scHideConflictBar();
      if(!pc || !window.QSC) return;
      QSC.setBinding(pc.id, pc.sc, { clearIds: pc.conflictIds });
      loadShortcut();
      renderScTable();
      toast(t('sc.replaced', { key: QSC.formatBind(pc.sc) }));
    };
  }
  const cCancel = $('#scConflictCancel');
  if(cCancel){
    cCancel.onclick = () => {
      scHideConflictBar();
    };
  }
}

// 把快捷键对象格式化成可读文本，如 Ctrl+Shift+R（macOS 下为 ⇧⌘R）
function scText(sc){
  if(window.QSC && typeof QSC.formatBind === 'function') return QSC.formatBind(sc) || t('sc.unset_paren');
  const parts = [];
  if(sc.ctrl) parts.push('Ctrl');
  if(sc.alt) parts.push('Alt');
  if(sc.shift) parts.push('Shift');
  if(sc.meta) parts.push('Win');
  if(sc.key) parts.push(String(sc.key).toUpperCase());
  return parts.join('+') || t('sc.unset_paren');
}

function scFromEvent(e){
  if(window.QSC && typeof QSC.bindFromEvent === 'function') return QSC.bindFromEvent(e);
  const k = e.key;
  if(['Control','Shift','Alt','Meta'].includes(k)) return null;
  let key = k;
  if(key === ' ') key = 'Space';
  else if(key.length === 1) key = key.toLowerCase();
  return { ctrl:e.ctrlKey, shift:e.shiftKey, alt:e.altKey, meta:e.metaKey, key };
}

function scMatch(e){
  if(window.QSC && typeof QSC.matchesId === 'function') return QSC.matchesId('flows.clear', e);
  return false;
}

function loadShortcut(){
  if(window.QSC){
    if(typeof QSC.loadLocal === 'function') QSC.loadLocal();
    const cb = QSC.effectiveBind('flows.clear');
    if(cb) scCurrent = { ...cb };
    scHLMod = QSC.getHlMod();
    return;
  }
  try{
    const raw = localStorage.getItem(SC_KEY);
    if(raw){ const o = JSON.parse(raw); if(o && o.key) scCurrent = o; }
  }catch(e){}
}
function saveShortcut(){
  if(window.QSC){
    QSC.setBinding('flows.clear', scCurrent);
    return;
  }
  try{ localStorage.setItem(SC_KEY, JSON.stringify(scCurrent)); }catch(e){}
}

function openShortcutDrawer(){
  if(typeof window.openShortcutsWindow === 'function'){
    try{
      const ok = window.openShortcutsWindow();
      if(ok === false) toast(t('sc.win_open_failed'));
    }catch(e){
      toast(t('sc.win_open_failed_msg', { msg: (e && e.message ? e.message : e) }));
    }
    return;
  }
  toast(t('sc.win_desktop_only'));
}
window.openShortcutDrawer = openShortcutDrawer;

function initShortcutsWindow(){
  document.body.classList.add('shortcutswin');
  if(window.QSC && typeof QSC.init === 'function') QSC.init();
  loadShortcut();
  scHLLoad();
  renderScTable();
  bindScTable();
  if(typeof requestAnimationFrame === 'function'){
    requestAnimationFrame(() => {
      scSyncNavInd($('#scNav'), false);
      const segEl = document.getElementById('scFilterSeg');
      if(segEl && typeof syncTabIndicator === 'function'){
        syncTabIndicator(segEl, { variant:'seg', activeSel:'.qseg-btn.on', keyAttr:'data-scfilter', animate:false });
      }
      const hlSeg = document.getElementById('scHlModSeg');
      if(hlSeg && typeof syncTabIndicator === 'function'){
        syncTabIndicator(hlSeg, { variant:'seg', activeSel:'.qseg-btn.on', keyAttr:'data-schlmod', animate:false });
      }
    });
  }
  // 子窗打开时从内核 listui 拉最新配置（不覆盖已有本地缓存）
  if(typeof fetch === 'function' && typeof CORE === 'string'){
    fetch(CORE + '/api/listui').then(r => r.ok ? r.json() : null).then(doc => {
      if(window.QSC){
        if(typeof QSC.markServerReady === 'function') QSC.markServerReady();
        if(doc) QSC.applyFromServer(doc.shortcuts || null);
        loadShortcut();
        renderScTable();
      }
    }).catch(()=>{});
  }
  const search = $('#scSearch');
  if(search) search.oninput = () => renderScTable();
  const resetBtn = $('#btnResetSc');
  if(resetBtn) resetBtn.onclick = () => {
    scSetRecordingId('');
    scHideConflictBar();
    if(window.QSC) QSC.resetAll();
    scCurrent = { ...SC_DEFAULT };
    scHLMod = SC_HL_DEFAULT;
    renderScTable();
    toast(t('sc.reset_all_done'));
  };
  window.__onQSCChange = () => {
    loadShortcut();
    renderScTable();
  };
  document.addEventListener('keydown', (e) => {
    const recId = window.QSC ? QSC.getRecording() : '';
    if(!recId) return;
    e.preventDefault();
    e.stopPropagation();
    if(e.key === 'Escape'){
      scSetRecordingId('');
      renderScTable();
      return;
    }
    if(['Control','Shift','Alt','Meta'].includes(e.key)) return;
    const sc = scFromEvent(e);
    if(!sc) return;
    const isF = window.QSC && QSC.isFuncKey(sc.key);
    if(!isF && !sc.ctrl && !sc.alt && !sc.shift && !sc.meta){
      toast(t((window.QPLAT && QPLAT.isMac) ? 'sc.need_modifier_mac' : 'sc.need_modifier'));
      return;
    }
    const sig = QSC.bindSig(sc);
    const conflictIds = QSC.ENTRIES
      .filter(it => !it.readonly && it.id !== recId && QSC.bindSig(QSC.effectiveBind(it.id)) === sig)
      .map(it => it.id);
    scSetRecordingId('');
    if(conflictIds.length){
      renderScTable();
      scShowConflictBar(recId, sc, conflictIds);
      return;
    }
    QSC.setBinding(recId, sc);
    loadShortcut();
    renderScTable();
    const it = QSC.ENTRY_BY_ID[recId];
    toast(t('sc.updated_item', { label: (it ? it.label : ''), key: QSC.formatBind(sc) }));
  }, true);
}

function bindShortcutDrawer(){
  window.openShortcutDrawer = openShortcutDrawer;
  if(window.QSC && typeof QSC.init === 'function') QSC.init();
}

let zenOn = false;
function toggleZenMode(on){
  const next = (on === undefined) ? !zenOn : !!on;
  if(next === zenOn && on !== undefined) return;
  zenOn = next;
  if(zenOn && window.LAYER && typeof LAYER.closeAll === 'function'){
    try{ LAYER.closeAll(); }catch(e){}
  }
  document.body.classList.toggle('zen', zenOn);
  try{ window.dispatchEvent(new Event('resize')); }catch(e){}
}
async function doClearFlows(){
  hideTransientOverlays();
  if(isBatchTab()){ setActiveListTab('live'); toast(t('sc.clear_live_only')); }
  // 先抬高清空水位，拦截 DELETE 往返窗口里到达的清空前 SSE 旧帧
  if(typeof _clearedFlowSeq === 'number'){
    const curMax = Math.max(
      typeof _maxFlowNum === 'number' ? _maxFlowNum : 0,
      (state.flows || []).reduce((m, f) => Math.max(m, numId(f && f.id)), 0)
    );
    if(curMax > _clearedFlowSeq) _clearedFlowSeq = curMax;
  }
  state.flows = [];
  if(typeof _stateFlowIdxReset === 'function') _stateFlowIdxReset();
  resetOlder();
  state.selectedId = null;
  state.selectedIds = new Set();
  state.selAnchor = null;
  state.selDimmed = false;
  // 清空会话后详情必须一起收起。
  // renderDetail 对「取消到空」是刻意早退的，
  // 所以「列表被清空」这种场景必须在这里显式关面板 + 丢缓存。
  closeDetail();
  detCacheClear();
  if(typeof detSeenClear === 'function') detSeenClear();
  if(typeof codeSlowClear === 'function') codeSlowClear();
  if(typeof clearKernelFlows === 'function') clearKernelFlows();
  state._detailCache = null;
  _detailViewFlowId = '';
  histResetSavedIds();
  _pendingFlows = [];
  if(typeof _maxFlowNum === 'number') _maxFlowNum = 0;
  _orderDirty = false;
  _deferNeedReorder = false;
  _perfDeferred = 0;
  _virt.start = 0;
  _virt.end = 0;
  const wrap = $('.tablewrap');
  if(wrap) wrap.scrollTop = 0;
  renderList(); renderDetail();
  if(state.detailMem) delete state.detailMem['live'];
  maybeResetFiltersForEmptyList();   // #6：清空列表后重置临时筛选（固定项保留）
  if(state.coreOnline){
    try{
      const r = await fetch(CORE + '/api/flows', { method:'DELETE', headers:{'Content-Type':'application/json'} });
      if(r && r.ok){
        const j = await r.json().catch(()=>null);
        const srvSeq = Number(j && j.clearedSeq || 0);
        if(typeof _clearedFlowSeq === 'number' && srvSeq > _clearedFlowSeq){
          _clearedFlowSeq = srvSeq;
          // 剔除在 DELETE 往返期间误进本地缓冲的旧会话（id <= clearedSeq）
          const before = state.flows.length;
          state.flows = state.flows.filter(f => { const n = numId(f && f.id); return !(n > 0 && n <= _clearedFlowSeq); });
          if(typeof _stateFlowIdxReset === 'function') _stateFlowIdxReset();
          _pendingFlows = _pendingFlows.filter(it => { const n = numId(it && it.flow && it.flow.id); return !(n > 0 && n <= _clearedFlowSeq); });
          if(state.flows.length !== before){
            _maxFlowNum = state.flows.reduce((m, f) => Math.max(m, numId(f && f.id)), 0);
            renderList();
          }
        }
      }
    }catch(e){}
  }
  toast(t('sc.list_cleared'));
}

