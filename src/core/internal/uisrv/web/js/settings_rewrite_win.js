// ---------- 独立设置窗口（需求：设置改为独立窗口，不影响主页面）----------
//
// 窗口本体由 Go 侧创建（core/cmd/desktop/settingswindow_windows.go），加载 /settings；
// 本页在该路径下切换为「设置窗口模式」：只渲染设置面板（样式见 CSS 的 body.setwin）。
// 两个窗口共享同一个 WebView2 用户目录，localStorage 是同一份，可跨窗口同步。

// openSettingsWindowIfSupported 打开独立设置窗口。
//
// 设计约定（删抽屉 + 只留独立窗口）：
// 返回 true = 已交给独立窗口；
// 返回 false = 当前环境不支持 —— **调用方不再回退页内抽屉**，
// 由这里统一 toast，避免每个调用点各写一份提示。
// #setDrawer 这个 DOM 仍保留，但它只在 /settings 独立窗口里铺满整窗使用。
async function openSettingsWindowIfSupported(){
  if(SETTINGS_WIN) return false;   // 设置窗口自身不再开窗
  if(typeof window.openSettingsWindow !== 'function'){
    toast(t('settings.desktop_only'));
    return false;
  }
  try{
    const ok = await window.openSettingsWindow();
    if(!ok) toast(t('settings.open_failed'));
    return !!ok;
  }catch(e){ toast(t('settings.open_failed_msg', { msg: (e.message || e) })); return false; }
}

// signalCrossWindowSync 写一个同步信号，让同一用户目录下的其它窗口（主窗口）
// 通过 storage 事件收到通知并刷新界面。
// storage 事件不会在写入方本窗口触发 —— 正是需要的行为。
function signalCrossWindowSync(){
  try{ localStorage.setItem(SYNC_KEY, String(Date.now())); }catch(e){}
}

// refreshUIFromServer 重新拉取内核配置并刷新界面（供跨窗口同步使用）。
async function refreshUIFromServer(){
  try{
    const cr = await fetch(CORE + '/api/proxy/config');
    if(cr.ok){
      const cfg = await cr.json();
      const actual = typeof cfg.systemProxyActual === 'boolean' ? cfg.systemProxyActual : !!(cfg.config || cfg).systemProxy;
      const c = cfg.config || cfg;
      if(typeof _menuCfg !== 'undefined' && _menuCfg) _menuCfg = Object.assign({}, _menuCfg, c);
      // 前端内存上限跟随配置 maxFlows（0 = 不限制；>0 = 上限；缺省保持兜底）
      applyConfigLimits(c);
      updateCaptureUI(c.capturing === true, c.listenIP + ':' + c.port);
      // 不再回填设置面板的 checkbox（已移除），只更新模块变量 + 顶栏图标
      sysProxyOn = !!actual;
      if(typeof applyUpstreamFromCfg === 'function') applyUpstreamFromCfg(cfg);
      if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      if(typeof loadLayoutFromServer === 'function') loadLayoutFromServer(c);
      // （需求3）：重写总开关 / 单条规则的启用态可能在别的窗口被改过 —— 一并重载。
      if(typeof rwReloadAll === 'function') await rwReloadAll();
    }
    try{
      const adr = await fetch(CORE + '/api/autodecrypt', { cache:'no-store' });
      if(adr.ok){
        const aj = await adr.json();
        if(typeof sslEnabled !== 'undefined') sslEnabled = !!aj.autoDecrypt;
        if(typeof aj.certInstalled === 'boolean') certInstalled = aj.certInstalled;
        if(typeof aj.certVerified === 'boolean') certVerified = aj.certVerified;
        if(typeof aj.certStore === 'string') certStore = aj.certStore;
        const box = $('#setAutoDecrypt');
        if(box) box.checked = !!aj.autoDecrypt;
      }
    }catch(e){}
    const cap = await fetch(CORE + '/api/capturing');
    if(cap.ok){
      const cj = await cap.json();
      updateCaptureUI(!!cj.capturing, $('#captureAddr') ? $('#captureAddr').textContent : '');
    }
    // 独立重写窗口改动规则后同步本窗口的规则列表/计数/图标
    try{
      const rwr = await fetch(CORE + '/api/rules');
      if(rwr.ok){
        const rd = await rwr.json();
        state.rules = Array.isArray(rd) ? rd : [];
        state.rulesLoaded = true;
        if(typeof renderRules === 'function') renderRules();
        // 断点配置同样要跟着刷新 —— 否则主界面顶栏的断点图标会永远停在
        // 打开界面那一刻的旧状态（用户在断点窗口开了总开关，首页仍写「已禁用」）。
        if(typeof bpLoad === 'function') await bpLoad();
      }
    }catch(e){}
    // ：网关总开关也要跟着同步 —— 用户在网关窗口里开/关，
    // 主界面顶栏图标必须立刻变色（此前这里只刷重写与断点）。
    try{
      const gwr = await fetch(CORE + '/api/gateway', { cache:'no-store' });
      if(gwr.ok){ const gj = await gwr.json(); state.gwQuickOn = gj.enabled === true; }
    }catch(e){}
    if(typeof syncMainAutoBypassStatus === 'function') await syncMainAutoBypassStatus({ notify: true });
    if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
  }catch(e){}
}

// bindCrossWindowSync 监听其它窗口写入的偏好，把主界面同步过来。
// （设置窗口里改主题/代码配色/布局写的是同一份 localStorage；改代理配置则靠 SYNC_KEY 信号。）
function bindCrossWindowSync(){
  window.addEventListener('storage', (e)=>{
    if(!e || !e.key || e.key.indexOf('qing.') !== 0) return;
    try{
      // 外观类 key（THEME_KEY / THEME_EFF_KEY / ACCENT_KEY / SURFACE_KEY / GLASS_ALPHA_KEY）
      // 已统一由 child_shared.js 的 bindKernelThemeSync 接管；CODE_THEME_KEY / UI_FONT_KEY 由 caption_theme.js 接管。
      if(e.key === HIST_RETAIN_KEY) return;   // 时钟菜单每次打开时现读，无需回填控件
      if(e.key === HIST_PANE_KEY){ if(typeof restoreSidePane === 'function') restoreSidePane(); return; }
      if(e.key === DETAIL_TAB_HIDDEN_KEY && typeof loadDetailTabHidden === 'function'){
        const th = loadDetailTabHidden();
        state.reqTabHidden = th.req;
        state.respTabHidden = th.resp;
        if(typeof applyTabVisibility === 'function') applyTabVisibility();
        if(state._detailCache && typeof renderDetailBody === 'function') renderDetailBody(state._detailCache);
        return;
      }
      if(e.key === DETAIL_WRAP_KEY && typeof loadDetailWrap === 'function'){
        const w = loadDetailWrap();
        state.reqWrapDet = w.req;
        state.respWrapDet = w.resp;
        state.wrapDet = w.resp;
        if(state._detailCache && typeof renderDetailBody === 'function') renderDetailBody(state._detailCache);
        return;
      }
      if(e.key === LAYOUT_KEY){
        if((e.newValue === 'vertical' || e.newValue === 'horizontal') && typeof applyLayout === 'function'){
          applyLayout(e.newValue, false);
          if(typeof syncLayoutBtn === 'function') syncLayoutBtn();
        }
        return;
      }
      if(e.key === SYNC_KEY || e.key === COL_STORE_KEY ||
         e.key === DETAILGEOM_KEY || e.key === DETSPLIT_KEY){
        refreshUIFromServer();
      }
    }catch(err){}
  });
  // 窗口重新获得焦点时校准一次系统代理状态：用户可能在设置窗口里改过，
  // 或系统代理被其它程序（Clash 等）改动过。带节流，不会频繁请求。
  window.addEventListener('focus', ()=>{ syncSysProxyState(false); });
}

// hideBootMask 淡出启动遮罩（见页面顶部的 #bootMask 说明）。
//
// 窗口是立刻显示的，所以这一层此时正盖在界面上 —— 用透明度过渡淡出，
// 内容「渐显」出来，而不是硬切。
let _childWinReadyNotified = false;
function notifyChildWinReady(){
  if(_childWinReadyNotified) return;
  _childWinReadyNotified = true;
  try{
    if(typeof window.childWinReady === 'function') window.childWinReady();
  }catch(e){}
}

function hideBootMask(){
  // 子窗口骨架屏的**唯一**结束点：
  // 9 个子窗口各自的 initXxxWindow 收尾都会走到这里，
  // 复用它做「这个窗口画完了」的信号，避免再引入第二套判据
  // （两套判据必然漂移：要么骨架还在内容已出，要么骨架永不消失）。
  childSkeletonDone();
  const m = document.getElementById('bootMask');
  if(!m){
    try{ document.body.classList.remove('booting'); }catch(e){}
    notifyChildWinReady();
    return;
  }
  // 独立设置窗口在桌面壳下原本处于隐藏状态，等待 childWinReady() 才显示原生窗口：
  // 露窗前直接撤掉遮罩并解除 booting，避免 180ms 遮罩淡出与窗口显示重叠造成「闪一下」。
  const instantReveal = document.body.classList.contains('setwin') && typeof window.childWinReady === 'function';
  m.classList.add('hide');
  if(instantReveal){
    m.style.display = 'none';
    try{ document.body.classList.remove('booting'); }catch(e){}
    try{
      requestAnimationFrame(()=>{ notifyChildWinReady(); });
    }catch(e){
      notifyChildWinReady();
    }
    return;
  }
  // 过渡结束后彻底移出渲染树，避免透明层残留影响后续交互
  setTimeout(()=>{ m.style.display = 'none'; }, 240);
  // ：启动阶段的动画抑制到此为止 —— 淡出**已开始**，下一帧就解除，
  // 后面的正常交互动画不受影响。（遮罩自身已用 :not(#bootMask) 排除，淡出照常播。）
  try{
    requestAnimationFrame(()=>{
      try{ document.body.classList.remove('booting'); }catch(e){}
      notifyChildWinReady();
    });
  }catch(e){
    try{ document.body.classList.remove('booting'); }catch(e2){}
    notifyChildWinReady();
  }
}

// childSkeletonDone 关掉子窗口骨架屏（幂等）。
// 由 hideBootMask 调用 ⇒ 与「这个窗口画完了」是同一个时刻。
// cbarInitMenus：给三个子窗口的「…」更多菜单接上交互。
// 菜单用 position:fixed 按触发按钮定位，所以窗口滚动/缩放时不需要跟随重排
// （菜单一开就关掉；真要跟随会引出「滚动时不跟着动」的老问题）。
const CBAR_MENUS = [
  { btn: 'bpMore',    menu: 'bpMoreMenu'    },
  { btn: 'gwMore',    menu: 'gwMoreMenu'    },
  { btn: 'itcMore',   menu: 'itcMoreMenu'   },
  { btn: 'rwMore',    menu: 'rwMoreMenu'    },
  { btn: 'hostsMore', menu: 'hostsMoreMenu' },
  { btn: 'sslMore',   menu: 'sslMoreMenu'   },
];

let _cbarMenuOpen = false;
function cbarCloseAllMenus(){
  // ：这个函数挂在 window 的 scroll（捕获）上，每次滚动都跑；
  // 没有菜单打开时直接早退（原来是 4 次 getElementById + 8 次 class/aria 写）。
  if(!_cbarMenuOpen) return;
  _cbarMenuOpen = false;
  for(const m of CBAR_MENUS){
    const el = document.getElementById(m.menu);
    if(el) el.classList.remove('show');
    const b = document.getElementById(m.btn);
    if(b) b.setAttribute('aria-expanded', 'false');
  }
}

function cbarToggleMenu(btnId, menuId){
  const btn = document.getElementById(btnId);
  const menu = document.getElementById(menuId);
  if(!btn || !menu) return;
  const wasOpen = menu.classList.contains('show');
  cbarCloseAllMenus();
  if(wasOpen) return;
  menu.classList.add('show');
  _cbarMenuOpen = true;
  btn.setAttribute('aria-expanded', 'true');
  // 定位：菜单右边缘对齐按钮右边缘，垂直贴在按钮下方 4px
  const r = btn.getBoundingClientRect();
  // 先显示才能量到尺寸
  const mw = menu.offsetWidth || 150;
  const mh = menu.offsetHeight || 0;
  let left = r.right - mw;
  if(left < 8) left = 8;
  let top = r.bottom + 4;
  // 下方空间不够就翻到按钮上方
  if(top + mh > window.innerHeight - 8 && r.top - mh - 4 > 8){
    top = r.top - mh - 4;
  }
  menu.style.left = left + 'px';
  menu.style.top = top + 'px';
}

function cbarInitMenus(){
  for(const m of CBAR_MENUS){
    const btn = document.getElementById(m.btn);
    if(!btn || btn._cbarBound) continue;
    btn._cbarBound = true;
    btn.addEventListener('click', function(e){
      e.stopPropagation();
      cbarToggleMenu(m.btn, m.menu);
    });
  }
  if(!window._cbarGlobalBound){
    window._cbarGlobalBound = true;
    // 点菜单外任何地方关闭（菜单项自己处理关闭）
    document.addEventListener('click', function(e){
      // 点菜单内部：不关（菜单项自己会关）
      if(e.target.closest && e.target.closest('.cmenu')) return;
      // 点触发按钮：不关（按钮自己的 handler 负责开关）
      // ⚠ 用「事件源」判断，不要用时间窗：时间窗会误挡紧随其后的正常关闭
      if(e.target.closest && e.target.closest('[id$="More"]')) return;
      cbarCloseAllMenus();
    });
    // Esc / 滚动 / 失焦 / resize 均已由 LAYER.reg('cbarMenus') 统一接管，避免重复挂裸 scroll 绕过用户手势护栏
    if(!window.LAYER){
      window.addEventListener('resize', cbarCloseAllMenus);
    }
    // 点菜单项：先执行原逻辑（由各窗口 init 绑的 onclick），随后关闭
    document.addEventListener('click', function(e){
      const it = e.target.closest && e.target.closest('.cmenu .cmi');
      if(it) cbarCloseAllMenus();
    });
  }
}

// 独立启动：
// ⚠ 不能挂在 childTitleBarInit 里 —— 那个函数在**非子窗口**下会提前 return
// （主窗口 body 没有 bpwin 之类的 class），菜单按钮就永远绑不上，表现为
// 「点了没反应」。实测确认：手动跑一次 cbarInitMenus 后点击即正常。
// 菜单属于外壳栏，与「这是哪个子窗口」无关 ⇒ 独立启动、自己轮询等按钮出现。
(function(){
  let tries = 0;
  const t = setInterval(function(){
    // 四个窗口任一存在即可（重写窗与拦截器也要覆盖）
    const btn = document.getElementById('bpMore')
             || document.getElementById('gwMore')
             || document.getElementById('itcMore')
             || document.getElementById('rwMore')
             || document.getElementById('hostsMore')
             || document.getElementById('sslMore');
    if(btn){
      clearInterval(t);
      try{ cbarInitMenus(); }catch(e){}
    } else if(++tries > 60){
      clearInterval(t);   // 约 6s：非子窗口页面，本来就没有这些按钮
    }
  }, 100);
})();

function childSkeletonDone(){
  if(typeof document === 'undefined' || !document.body) return;
  document.body.classList.add('child-loaded');
}

// ---------- 的「定位 + 高亮 + 引导」链路已按用户要求**整体下线**----------
//
// 下线原因：
// ① 首页那条「配置代理认证」提示条（#lanWarn）在已删除 —— 这条链路**再无触发点**；
// ② 更要紧的是它留下了**副作用**：设置窗口启动时会读 localStorage 里的历史残留标记
// （SET_FOCUS_KEY）并调用 focusSettingsTarget，而后者会把「代理认证与来源限制」总开关
// **强制勾上**（paeEl.checked = true）并展开输入区 —— 用户看到的
// 「该功能默认为关闭，现在是开启状态」「一进设置就滚动 + 高亮」正是它造成的
// （实测 config.json 里根本没有 proxyAuthUser / proxyAllowClients 字段）。
// 因此这里把常量、两个函数与 storage 订阅一并删除；initSettingsWindow 里那段恢复调用同时移除，
// 并顺手清掉用户机器上残留的标记。**不要把它"补回来"**——除非首页重新有了触发入口。
// syncSettingsFromConfig 设置窗口专用：只同步「状态型」监听项（系统代理在 startSettingsLiveSync
// 里单独处理）。关键约束：**绝不覆盖用户正在编辑的控件** —— 光标落在哪个框就不动哪个框。
function syncSettingsFromConfig(cfg){
  if(!cfg) return;
  const busy = (el)=> !!el && document.activeElement === el;
  if(cfg.proxyType){
    const ptSel = document.getElementById('setProxyType');
    const ptVal = cfg.proxyType === 'socks5' ? 'socks5' : 'http';
    if(ptSel && !busy(ptSel) && ptSel.value !== ptVal){
      ptSel.value = ptVal;
      if(typeof qsSyncEl === 'function') qsSyncEl(ptSel);
    }
  }
  const syncChk = (id, val)=>{
    const el = document.getElementById(id);
    if(el && !busy(el) && el.checked !== !!val) el.checked = !!val;
  };
  syncChk('setAutoDebug', cfg.autoDebug);
  syncChk('setSSLInsecure', cfg.sslInsecure);
  syncChk('setAllowLegacyTLS', cfg.allowLegacyTls);
  syncChk('setSkipLocalhost', cfg.skipLocalhost);
  syncChk('setStripAltSvc', cfg.stripAltSvc);
  syncChk('setAntiCache', cfg.anticache);
  syncChk('setAntiComp', cfg.anticomp);
  syncChk('setH2', cfg.h2Enabled === undefined ? true : cfg.h2Enabled);
  const qm = document.getElementById('setQuicMode');
  if(qm && !busy(qm) && cfg.quicMode && qm.value !== cfg.quicMode){
    qm.value = cfg.quicMode;
    if(typeof qsSyncEl === 'function') qsSyncEl(qm);
  }
  syncChk('setStickyCookie', cfg.stickyCookie);
  syncChk('setStickyAuth', cfg.stickyAuth);
}

// startSettingsLiveSync 设置窗口专用轮询（需求5）。
// 起因：设置窗口要跟随主窗口 / 注册表的真实状态变化。系统代理是注册表状态、不是本地偏好，
// 主窗口改了不会写 localStorage，storage 事件指望不上，所以用轻量轮询（1.5s）；
// 只同步状态型控件，不打断用户输入。
// （需求1）：设置面板里的「系统代理」开关已移除 —— 轮询只剩「代理类型」与
// 「自动解密」两项要同步，系统代理真实值只写进模块变量 sysProxyOn。
let _setSyncTimer = 0;
function startSettingsLiveSync(opts){
  if(_setSyncTimer) return;
  const tick = async ()=>{
    if(document.hidden) return;
    try{
      const r = await fetch(CORE + '/api/proxy/config', {cache:'no-store'});
      if(r.ok){
        const payload = await r.json();
        const cfg = payload.config || payload;
        // 设置面板已无系统代理开关，这里只把真实值刷进模块变量，
        // 其余状态型项交给 syncSettingsFromConfig。
        sysProxyOn = (typeof payload.systemProxyActual === 'boolean') ? payload.systemProxyActual : !!cfg.systemProxy;
        syncSettingsFromConfig(cfg);
      }
    }catch(e){}
    try{
      const ad = await fetch(CORE + '/api/autodecrypt');
      if(ad.ok){
        const aj = await ad.json();
        const box = $('#setAutoDecrypt');
        if(box && box.checked !== !!aj.autoDecrypt) box.checked = !!aj.autoDecrypt;
        if(typeof sslEnabled !== 'undefined') sslEnabled = !!aj.autoDecrypt;
        if(typeof aj.certInstalled === 'boolean') certInstalled = aj.certInstalled;
        if(typeof aj.certVerified === 'boolean') certVerified = aj.certVerified;
        if(typeof aj.certStore === 'string') certStore = aj.certStore;
      }
    }catch(e){}
  };
  if(!opts || !opts.skipImmediate) tick();
  _setSyncTimer = setInterval(()=>{ if(!document.hidden && !window.__qingWinHidden) tick(); }, 5000);
  document.addEventListener('visibilitychange', ()=>{ if(document.visibilityState === 'visible' && !window.__qingWinHidden) tick(); });
  window.addEventListener('qing:win-vis', (e)=>{ if(!e || !e.detail || e.detail.visible !== false) tick(); });
}

// initSettingsWindow 独立设置窗口的启动入口。
// 只做设置面板需要的初始化，不跑列表/SSE/快捷键/历史批次等主界面逻辑。
async function initSettingsWindow(){
  document.body.classList.add('setwin');
  document.title = t('settings.doc_title');

  initCodeTheme();       // 代码配色下拉（设置面板内）
  initUiFont();          // 界面字体下拉
  bindSettingsDrawer();  // 设置面板全部绑定（网卡/端口/主题/自动调试/应用按钮等）
  bindCertModal();       // 设置窗口内切换自动解密被拦截时，同样可弹出根证书向导弹窗
  loadShortcut(); bindShortcutDrawer();

  // 主题：优先尊重 SSR，再并行拉取内核主题、设置配置与原生对话框能力，
  // 确保首屏在 childWinShowFallbackMS(350ms) 内一步到位就绪，不发生分批跳变。
  applyThemeFromLocalOrSSR();
  try{ if(typeof initAccent === 'function') initAccent(); }catch(e){}
  try{ if(typeof initSurface === 'function') initSurface(); }catch(e){}
  try{ if(typeof setZoneInit === 'function') setZoneInit(); }catch(e){}
  try{ if(typeof initSettingsToolbar === 'function') initSettingsToolbar(); }catch(e){}
  try{ if(typeof initSettingsAbout === 'function') initSettingsAbout(); }catch(e){}
  try{ if(typeof setAiBindOnce === 'function') setAiBindOnce(); }catch(e){}
  try{ if(typeof bindTokenSettings === 'function') bindTokenSettings(); }catch(e){}

  const themeTask = (async ()=>{
    try{ await syncThemeFromKernel(); }catch(e){}
  })();
  const drawerTask = (typeof window.syncSettingsDrawer === 'function')
    ? window.syncSettingsDrawer()
    : Promise.resolve();
  const aiTask = (async ()=>{
    try{ if(typeof setAiLoad === 'function') await setAiLoad(); }catch(e){}
    try{ if(typeof tokRender === 'function') await tokRender(); }catch(e){}
  })();
  const healthTask = (async ()=>{
    // 原生对话框能力：设置窗口**不跑 probeOnline**（那是主窗口的轮询），
    // 必须在这里单独探一次，否则「选择…」「打开」按钮永远是 display:none（复核 G2）。
    try{
      const hr = await fetch(CORE + '/api/health', { cache:'no-store' });
      if(hr.ok){
        const hj = await hr.json();
        if(typeof syncAppMetaFromHealth === 'function') syncAppMetaFromHealth(hj);
        window.__nativeDialogs = !!hj.nativeDialogs;
        if(typeof refreshNativeDialogButtons === 'function') refreshNativeDialogButtons();
        if(typeof setAiSyncNativeDirButtons === 'function') setAiSyncNativeDirButtons();
      }
    }catch(e){ /* 探测失败保持隐藏：宁可不显示，也不画点了没反应的按钮 */ }
  })();
  const fontReadyTask = (document.fonts && document.fonts.ready)
    ? Promise.race([document.fonts.ready, new Promise(r => setTimeout(r, 120))])
    : Promise.resolve();
  await Promise.allSettled([
    themeTask,
    drawerTask,
    Promise.race([aiTask, new Promise(r => setTimeout(r, 250))]),
    healthTask,
    fontReadyTask
  ]);

  // 原「读 SET_FOCUS_KEY → 定位 + 高亮」逻辑已整体下线（见上方说明）。
  // 这里只保留一次**残留标记清理** —— 历史版本可能已在 localStorage 里留下标记，
  // 不清掉的话，将来若有人重新启用该链路会立刻复发同一个 bug。
  try{ localStorage.removeItem('qing.settings.focus'); }catch(e){}

  // 需求5：主窗口里改动的状态（典型是系统代理开关）要实时反映到本窗口
  try{
    const lv = localStorage.getItem(LAYOUT_KEY);
    if((lv === 'vertical' || lv === 'horizontal') && typeof state !== 'undefined'){
      state.layout = lv;
      if(typeof syncLayoutBtn === 'function') syncLayoutBtn();
    }
    window.addEventListener('storage', (e)=>{
      if(!e || e.key !== LAYOUT_KEY) return;
      if(e.newValue === 'vertical' || e.newValue === 'horizontal'){
        state.layout = e.newValue;
        if(typeof syncLayoutBtn === 'function') syncLayoutBtn();
      }
    });
  }catch(e){}
  startSettingsLiveSync({ skipImmediate: true });

  // 配置已填好 → 对齐外观模式、浮层质感与左栏导航滑块位置，再淡出启动遮罩露出设置面板。
  try{
    if(typeof syncThemeButtons === 'function') syncThemeButtons(false);
    if(typeof syncSurfaceRow === 'function') syncSurfaceRow(document.body.getAttribute('data-surface') || 'glass', false);
    const setNavEl = document.getElementById('setNav');
    if(setNavEl && typeof window.setSyncNavIndicator === 'function') window.setSyncNavIndicator(setNavEl, 'data-setnav', false);
  }catch(e){}

  hideBootMask();
}

// initRewriteWindow 独立重写窗口的启动入口。
// 只初始化规则列表与编辑器，不跑列表/SSE/快捷键等主界面逻辑。
async function initRewriteWindow(){
  document.body.classList.add('rewritewin');
  document.title = t('rewrite.doc_title');

  bindAddRule(); // 编辑器、添加/保存按钮（内部会 renderRules + syncRules）

  // 头部「关闭」按钮 → 关闭原生窗口
  const btn = $('#btnCloseDrawer');
  if(btn) btn.onclick = ()=>{ try{ if(typeof window.rewriteWinClose === 'function') window.rewriteWinClose(); }catch(e){} };

  // 主题：优先尊重 SSR，再用内核配置校正
  applyThemeFromLocalOrSSR();
  try{ await syncThemeFromKernel(); }catch(e){}

  // 拉取规则
  try{
    const rr = await fetch(CORE + '/api/rules');
    if(rr.ok){
      const rd = await rr.json();
      state.rules = Array.isArray(rd) ? rd : [];
      state.rulesLoaded = true; // 载入成功才允许 syncRules 写回（见 syncRules 注释）
      state.coreOnline = true;  // syncRules 依赖此标志
    }
  }catch(e){}
  // 重写总开关与文件夹：必须等 coreOnline=true 之后再拉。
  // 上面 bindAddRule 里那次 rwLoadConfig 发生在 coreOnline=false 时会被整体跳过，
  // 不补这一次的话本窗口的 rwFolders 恒为空，新建文件夹/移动规则都会把已有文件夹覆盖掉。
  await rwLoadConfig();
  renderRules();
  bindRewriteKeys();      // 菜单里标的快捷键以前全是死的（全局键在 bindQuickBar，本窗口提前 return 走不到）

  // （需求2）：从详情「拦截器」页签跳过来 → 展开文件夹 + 选中 + 打开编辑器
  {
    const hit = interceptorOpenTake('rewrite');
    if(hit && !rwFocusRule(hit.id)) toast(t('rewrite.rule_not_found'));
  }

  // （需求3）：跨窗口同步 —— 本窗口是独立的 /rewrite
  // ，有自己的 state，不监听的话主窗口改了总开关这边永远不变。
  // 只盯 SYNC_KEY，别把主窗口那套 refreshUIFromServer 搬过来
  // （它会去刷主窗口的抓包状态 —— 本窗口没有那些 DOM）。
    window.addEventListener('storage', (e)=>{
      if(!e) return;
      // 需求2：主窗口点「打开」→ 本窗口已经开着时靠这条定位（新开窗走 init 那条）
      if(e.key === ITC_OPEN_KEY){
        const hit = interceptorOpenTake('rewrite');
        if(hit && !rwFocusRule(hit.id)) toast(t('rewrite.rule_not_found'));
        return;
      }
      if(e.key !== SYNC_KEY) return;
      rwReloadAll();
    });

  hideBootMask();
}

/* ==================== 重写详情独立窗====================
   每条规则一个窗（Go 侧 map[string]*childWin，?id= 交接）；空 id = 新建意图。
   保存语义（定板）：Ctrl+S 只保存不关窗；点「保存/添加规则」按钮 = 保存并关窗；
   X / Esc 有未保存改动先确认；标题脏标记 *；草稿 800ms 防抖落 localStorage 并支持重开恢复。 */

let reEditDirty = false;
let reEditTitle = '';
let reEditBaseline = '';   // 打开/保存那一刻的表单指纹

// 打开重写详情窗（桌面壳可用时）；返回 false 表示当前环境不支持 → 调用方回退页内模态。
function openRewriteRuleWindow(id, name){
  try{
    if(typeof window.openRewriteEditWindow !== 'function') return false;
    if(!id){
      try{ localStorage.setItem(RE_PRESET_FOLDER_KEY, state.rwNewFolder || ''); }catch(e){}
    }
    return !!window.openRewriteEditWindow(id || '', name || '');
  }catch(e){ return false; }
}

// ---- 窗口标题（自绘标题栏 + 任务栏）----
function setRewriteEditTitle(txt, dirty){
  reEditTitle = txt || t('win.title.rewriteeditwin');
  const bar = document.querySelector('#childTitleBar .ctb-title');
  const titleTxt = (dirty ? reEditTitle + ' *' : reEditTitle);
  window.__reTitleDynamic = titleTxt;
  if(bar) bar.textContent = titleTxt;
  // ：只有独立详情窗才动 document.title —— 主窗口的页内模态不能把整窗标题改掉
  if(REWRITE_EDIT_WIN){ try{ document.title = titleTxt + ' — qing'; }catch(e){} }
}
function syncRewriteEditTitle(ruleName){
  setRewriteEditTitle(t('rewrite.edit_title_prefix', { name: (ruleName || t('rewrite.unnamed')) }), reEditDirty);
}
function setRewriteEditDirty(on){
  reEditDirty = !!on;
  setRewriteEditTitle(reEditTitle, reEditDirty);
}
function rewriteEditRefreshLocale(){
  if(typeof REWRITE_EDIT_WIN === 'undefined' || !REWRITE_EDIT_WIN) return;
  if(typeof editingRuleId !== 'undefined' && editingRuleId){
    const nm = String((($('#reName') || {}).value) || '').trim();
    syncRewriteEditTitle(nm);
  }else if(typeof reType !== 'undefined' && typeof reTypeOf === 'function'){
    const tp = reTypeOf(reType);
    setRewriteEditTitle(t('rewrite.new_title_prefix', { name: (tp ? tp.name : t('rewrite.rule_fallback_name')) }), reEditDirty);
  }else{
    setRewriteEditTitle(t('win.title.rewriteeditwin'), reEditDirty);
  }
  if(typeof syncReBackTypeBtn === 'function') syncReBackTypeBtn();
}
window.rewriteEditRefreshLocale = rewriteEditRefreshLocale;

// ---- 脏标记----
// 背景：原先每 800ms 把整张表单写进 localStorage，键还在定时器回调里**现算**
// （editingRuleId || 'new'）。保存并关窗时键已被清 / 编辑态已置空 ⇒ 定时器随后
// 把旧内容写回 qing.rewrite.draft.new，下次「新建」静默恢复上一次的数据与规则类型。
// 现在：草稿功能整体删除；脏 = 当前表单指纹 ≠ 打开/保存时的指纹。
function rewriteFormSnapshot(){
  return JSON.stringify({
    type: reType,
    name: String((($('#reName') || {}).value) || ''),
    url: String((($('#reUrl') || {}).value) || ''),
    method: String((($('#reMethodSel') || {}).value) || ''),
    wildcard: !!($('#reWildcard') && $('#reWildcard').checked),
    filter: currentRuleFilter(),
    draft: reDraft,
  });
}
function markRewriteBaseline(){
  reEditBaseline = rewriteFormSnapshot();
  setRewriteEditDirty(false);
}
function rewriteEditDirty(){
  if(!reEditBaseline) return false;
  return rewriteFormSnapshot() !== reEditBaseline;
}
function syncRewriteDirtyTitle(){
  const d = rulesEditorOpen() && rewriteEditDirty();
  if(d !== reEditDirty) setRewriteEditDirty(d);
}

// 升级清理： 起不再使用跨会话草稿，把旧版本留下的键删掉，
// 免得以后有人把 RE_DRAFT_KEY 恢复回来时又被旧数据污染。
(function purgeLegacyFormDrafts(){
  try{
    const kill = [];
    for(let i = 0; i < localStorage.length; i++){
      const k = localStorage.key(i);
      if(k && (k.indexOf('qing.rewrite.draft.') === 0 || k.indexOf('qing.bp.draft.') === 0)) kill.push(k);
    }
    for(let i = 0; i < kill.length; i++) localStorage.removeItem(kill[i]);
  }catch(e){}
})();

// ---- 关闭语义----
function closeAfterSave(){
  if(REWRITE_EDIT_WIN){ doCloseRewriteEdit(); return; }
  closeRulesEditor();
}
function doCloseRewriteEdit(){
  try{ if(typeof window.winFinishClose === 'function'){ window.winFinishClose(); return; } }catch(e){}
  try{ if(typeof window.winClose === 'function'){ window.winClose(); return; } }catch(e){}
  try{ if(typeof window.childWinClose === 'function'){ window.childWinClose(); return; } }catch(e){}
  try{ if(typeof window.rewriteWinClose === 'function'){ window.rewriteWinClose(); return; } }catch(e){}
  if(!REWRITE_EDIT_WIN){ closeRulesEditor(); return; }
  try{ window.close(); }catch(e){}
}
// 兼容入口：断点详情仍在用 reConfirm(msg, onOk, okText)。实现统一到 #cfmDlg 那套。
function reConfirm(msg, onOk, okText){
  openConfirm({ text: msg || t('common.unsaved_confirm'), okText: okText || t('common.discard_and_close') })
    .then(ok => { if(ok && onOk) onOk(); });
}
async function requestCloseRewriteEdit(){
  if(!REWRITE_EDIT_WIN && !rulesEditorOpen()) return;
  if(!rewriteEditDirty()){
    if(REWRITE_EDIT_WIN) doCloseRewriteEdit(); else closeRulesEditor();
    return;
  }
  if(REWRITE_EDIT_WIN){
    try{ if(typeof window.winClosePromptShown === 'function') window.winClosePromptShown(); }catch(e){}
  }
  const ok = await openConfirm({ text: t('common.unsaved_confirm'), okText: t('common.discard_and_close') });
  if(!ok){
    if(REWRITE_EDIT_WIN){
      try{ if(typeof window.winCancelClose === 'function') window.winCancelClose(); }catch(e){}
    }
    return;
  }
  if(REWRITE_EDIT_WIN) doCloseRewriteEdit(); else closeRulesEditor();
}

// 绑定：自绘标题栏 ✕（capture 先于 childTitleBarInit 的默认 winClose）+ Esc 同语义
function bindRewriteEditClose(){
  if(!REWRITE_EDIT_WIN) return;
  // 原生 WM_CLOSE（Alt+F4 / 系统菜单 / 任务栏关闭）统一复用同一份脏确认逻辑
  window.__qingBeforeChildClose = () => {
    if(document.querySelector('#cfmDlg.show')) return;
    requestCloseRewriteEdit();
  };
  const btn = document.getElementById('ctbClose');
  if(btn && !btn.dataset.reDirtyClose){
    btn.dataset.reDirtyClose = '1';
    btn.addEventListener('click', (e)=>{
      if(!rewriteEditDirty()) return;        // 无改动：交给默认 winClose（实时快照，防止标志滞后）
      e.preventDefault(); e.stopImmediatePropagation();
      requestCloseRewriteEdit();
    }, true);
  }
  if(!document.body.dataset.reEscBound){
    document.body.dataset.reEscBound = '1';
    document.addEventListener('keydown', (e)=>{
      if(!REWRITE_EDIT_WIN) return;
      if(e.key !== 'Escape') return;
      if(document.querySelector('#rtDlg.show')) return;   // 类型选择窗自己处理
      if(document.querySelector('#reDynAssistDlg.show')) return; // 变量助手自己处理
      if(document.querySelector('#reModDlg.show')) return;       // 修改规则子弹窗自己处理
      if(document.querySelector('#cfmDlg.show')) return;
      e.preventDefault(); e.stopPropagation();
      requestCloseRewriteEdit();
    }, true);
  }
}

// 脏标记：捕获阶段监听表单输入，按「快照对比」更新标题上的 *（不写盘）
function bindRewriteEditDirty(){
  const dlg = $('#reDlg');
  if(!dlg || dlg.dataset.reDirtyBound) return;
  dlg.dataset.reDirtyBound = '1';
  dlg.addEventListener('input', syncRewriteDirtyTitle, true);
  dlg.addEventListener('change', syncRewriteDirtyTitle, true);
}

function takeRewritePresetNew(){
  try{
    const raw = localStorage.getItem(RE_PRESET_NEW_KEY);
    if(!raw) return null;
    localStorage.removeItem(RE_PRESET_NEW_KEY);
    const o = JSON.parse(raw);
    if(!o || !o.type) return null;
    if(Date.now() - (o.ts || 0) > 5000) return null;
    return o;
  }catch(e){ return null; }
}
function applyRewritePresetNew(preset){
  if(!preset || !preset.type) return;
  const rtDlg = $('#rtDlg');
  if(rtDlg && rtDlg.classList.contains('show') && typeof closeTypePicker === 'function'){
    closeTypePicker(true);
  }
  editingRuleId = null;
  window.__rePresetFlowId = String(preset.flowId || '');
  startNewRule(preset.type);
  const urlEl = $('#reUrl');
  if(urlEl && preset.url) urlEl.value = String(preset.url);
  const T = reTypeOf(preset.type);
  setRewriteEditTitle(t('rewrite.new_title_prefix', { name: (T ? T.name : t('rewrite.rule_fallback_name')) }), false);
  markRewriteBaseline();
}

// initRewriteEditWindow 独立重写详情窗口的启动入口。
async function initRewriteEditWindow(){
  document.body.classList.add('rewriteeditwin');
  setRewriteEditTitle(t('win.title.rewriteeditwin'), false);
  bindAddRule();   // 编辑器 + 保存按钮绑定（内部也会 renderRules/syncRules，无害）
  bindRewriteEditDirty();
  bindRewriteEditClose();

  // 主题：优先尊重 SSR，再用内核配置校正
  applyThemeFromLocalOrSSR();
  try{ await syncThemeFromKernel(); }catch(e){}

  // 拉规则（与 /rewrite 窗口同一口径）
  try{
    const rr = await fetch(CORE + '/api/rules');
    if(rr.ok){
      const rd = await rr.json();
      state.rules = Array.isArray(rd) ? rd : [];
      state.rulesLoaded = true;
      state.coreOnline = true;
    }
  }catch(e){}

  const rid = REWRITE_EDIT_ID;
  const preset = (()=>{ try{ return localStorage.getItem(RE_PRESET_FOLDER_KEY) || ''; }catch(e){ return ''; } })();
  try{ localStorage.removeItem(RE_PRESET_FOLDER_KEY); }catch(e){}

  if(rid){
    window.__rePresetFlowId = '';
    const r = state.rules.find(x => x.id === rid);
    if(!r){
      toast(t('rewrite.rule_not_found_short'));
      setRewriteEditTitle(t('win.title.rewriteeditwin'), false);
    } else {
      // （定板）：只按规则本体载入；不消费任何历史草稿。
      loadRuleToEditor(rid);
      syncRewriteEditTitle(r.name || '');
      markRewriteBaseline();
    }
  } else {
    state.rwNewFolder = preset || '';
    editingRuleId = null;
    const presetNew = takeRewritePresetNew();
    if(presetNew){
      applyRewritePresetNew(presetNew);
    } else {
      window.__rePresetFlowId = '';
      openTypePicker();   // 新建：**永远**先选类型（不恢复上一次的类型 / 表单）
      setRewriteEditTitle(t('rewrite.new_rule_title'), false);
    }
  }
  hideBootMask();
}

// 详情区右键「新窗口打开」：把选中的会话 id 写进 localStorage，再请 Go 侧开独立窗口。
// 注意函数名：Go 侧 Bind 出来的是 window.openDetailWindow（宿主函数），JS 这里不能同名。
function openDetailInWindow(){
  const id = state.selectedId || ((state._detailCache && state._detailCache.id) || '');
  if(!id){ toast(t('detail.select_flow_first')); return; }
  try{
    localStorage.setItem(DETAIL_REF_KEY, JSON.stringify({id:String(id), batch:currentBatchId()}));
    localStorage.setItem(DETAIL_FLOW_KEY, String(id));
  }catch(e){}
  let ok = false;
  try{
    if(typeof window.openDetailWindow === 'function') ok = !!window.openDetailWindow();
  }catch(e){}
  if(!ok) toast(t('detail.window_unsupported'));
}

