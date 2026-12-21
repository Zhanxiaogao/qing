// ============================================================
//  自定义标题栏（仅桌面壳内生效）
//  Go 侧通过 webview.Bind 注入 5 个全局函数：
//    winMinimize / winToggleMaximize / winClose /
//    winIsMaximized / winStartDrag
//  用普通浏览器打开本页时这些函数不存在：窗口按钮保持隐藏，
//  菜单栏行为与之前完全一致（安全降级）。
// ============================================================
function bindCaptionGestures(bar, maxButton, syncMaxState){
  const controls = 'button,a,input,select,textarea,.menu-drop,.md-sub,.ctb-win,.menubar-right';
  let start = null;
  const cancel = ()=>{ start = null; };
  bar.addEventListener('mousedown', e=>{
    start = e.button === 0 && !e.target.closest(controls) ? [e.screenX, e.screenY] : null;
  });
  window.addEventListener('mousemove', e=>{
    if(!start) return;
    if(!(e.buttons & 1)){ cancel(); return; }
    if(Math.hypot(e.screenX - start[0], e.screenY - start[1]) <= 4) return;
    cancel();
    window.winStartDrag();
  });
  window.addEventListener('mouseup', cancel, true);
  window.addEventListener('blur', cancel);
  bar.addEventListener('dblclick', e=>{
    if(e.button !== 0 || e.target.closest(controls)) return;
    Promise.resolve(window.winToggleMaximize()).then(syncMaxState).catch(()=>{});
  });
  bar.addEventListener('contextmenu', e=>{
    if(e.target.closest(controls) || typeof window.winShowSystemMenu !== 'function') return;
    e.preventDefault();
    const scale = window.devicePixelRatio;
    window.winShowSystemMenu(Math.round(e.clientX * scale), Math.round(e.clientY * scale));
  });
  if(!maxButton || typeof window.winArmSnap !== 'function') return;
  const arm = e=>{
    if(e.buttons) return;
    const r = maxButton.getBoundingClientRect(), scale = window.devicePixelRatio;
    window.winArmSnap(...[r.left, r.top, r.right, r.bottom].map(n=>Math.round(n * scale)));
  };
  maxButton.addEventListener('mouseenter', arm);
  maxButton.addEventListener('mouseup', arm);
}

function setCaptionSnapHover(active){
  const btn = document.getElementById(whichChildWin() ? 'ctbMax' : 'winMax');
  btn.classList.toggle('snap-hover', active);
  if(active){
    const r = btn.getBoundingClientRect();
    RCTIP.show(btn, r.left + r.width / 2, r.bottom);
  }else{ RCTIP.hide(); }
}

function mountTitleBar(){
  const bar = $('#menuBar');
  const box = $('#winControls');
  if(!bar || !box) return;
  box.hidden = false;

  const btnMin = $('#winMin'), btnMax = $('#winMax'), btnClose = $('#winClose');
  const icMax = btnMax.querySelector('.ic-max');
  const icRest = btnMax.querySelector('.ic-restore');

  const applyMaxIcon = (z)=>{
    btnMax.dataset.tip = t(z ? 'win.restore' : 'win.maximize');
    btnMax.setAttribute('aria-label', btnMax.dataset.tip);
    icMax.toggleAttribute('hidden', !!z);
    icRest.toggleAttribute('hidden', !z);
  };
  const syncMaxState = async ()=>{
    try{
      const z = await window.winIsMaximized();
      applyMaxIcon(!!z);
    }catch(e){}
  };

  window.__qingOnMaxState = applyMaxIcon;
  btnMin.addEventListener('click', ()=>{ try{ window.winMinimize(); }catch(e){} });
  btnClose.addEventListener('click', ()=>{ try{ window.winClose(); }catch(e){} });
  btnMax.addEventListener('click', async ()=>{
    try{ await window.winToggleMaximize(); }catch(e){}
    setTimeout(syncMaxState, 0);
  });
  syncMaxState();
  // 最大化状态由 Win32 WM_SIZE 主动推送，窗口尺寸或可见性变化时做事件兜底校对，取代 600ms 轮询。
  window.addEventListener('resize', syncMaxState);
  document.addEventListener('visibilitychange', ()=>{ if(!document.hidden) syncMaxState(); });
  window.addEventListener('qing:win-vis', (e)=>{ if(!e || !e.detail || e.detail.visible !== false) syncMaxState(); });

  bindCaptionGestures(bar, btnMax, syncMaxState);
}

// 统一窗口可见态通知入口：供桌面壳在最小化/隐藏缓存/恢复显示时同步给各模块暂停或恢复后台任务。
window.__qingWinHidden = false;
window.__qingOnWinVis = function(visible){
  const hidden = !visible;
  if(window.__qingWinHidden === hidden) return;
  window.__qingWinHidden = hidden;
  try{ window.dispatchEvent(new CustomEvent('qing:win-vis', { detail: { visible: !hidden } })); }catch(e){}
};

function bindMacCaptionGestures(bar){
  if(!bar || bar._macCaptionBound) return;
  bar._macCaptionBound = true;
  const controls = 'button,a,input,select,textarea,.menu-drop,.md-sub,.ctb-win,.menubar-right';
  let start = null;
  const cancel = ()=>{ start = null; };
  bar.addEventListener('mousedown', e=>{
    start = e.button === 0 && !e.target.closest(controls) ? [e.screenX, e.screenY] : null;
  });
  window.addEventListener('mousemove', e=>{
    if(!start) return;
    if(!(e.buttons & 1)){ cancel(); return; }
    if(Math.hypot(e.screenX - start[0], e.screenY - start[1]) <= 4) return;
    cancel();
    if(window.__qingMacShell && typeof window.__qingMacShell.drag === 'function'){
      window.__qingMacShell.drag();
    }
  });
  window.addEventListener('mouseup', cancel, true);
  window.addEventListener('blur', cancel);
  bar.addEventListener('dblclick', e=>{
    if(e.button !== 0 || e.target.closest(controls)) return;
    if(window.__qingMacShell && typeof window.__qingMacShell.zoom === 'function'){
      window.__qingMacShell.zoom();
    }
  });
}

function mountMacShell(){
  document.documentElement.classList.add('mac-shell');
  bindMacCaptionGestures($('#menuBar'));
  bindMacCaptionGestures($('#childTitleBar'));
  if(!window.__qingMacCtxGuard){
    window.__qingMacCtxGuard = true;
    document.addEventListener('contextmenu', function(e){
      if(e.defaultPrevented) return;
      const t = e.target;
      if(t && t.closest && t.closest('input,textarea,[contenteditable="true"],[contenteditable=""],.cm-content')) return;
      const sel = window.getSelection ? String(window.getSelection() || '') : '';
      if(sel) return;
      e.preventDefault();
    });
  }
}

function initTitleBar(){
  if(typeof window.winMinimize === 'function'){
    mountTitleBar();
    return;
  }
  if(window.QPLAT && QPLAT.isMacShell()){
    mountMacShell();
    return;
  }
  // 兜底：极少数时序下绑定脚本晚于页面脚本注入，短暂轮询等待
  let tries = 0;
  const timer = setInterval(()=>{
    if(typeof window.winMinimize === 'function'){
      clearInterval(timer);
      mountTitleBar();
    }else if(window.QPLAT && QPLAT.isMacShell()){
      clearInterval(timer);
      mountMacShell();
    }else if(++tries > 25){ // 约 5s 仍不可用则判定为浏览器环境
      clearInterval(timer);
    }
  }, 200);
}


// ============================================================
//  子窗口自绘标题栏（2026-10-20）
//
//  Go 侧把所有子窗口改成 WS_POPUP 无边框（setupChildWindowControls），
//  系统标题栏没了 ⇒ 这里负责：
//    ① 按 body class 填标题（9 个窗口共用一份 index.html）
//    ② 绑定最小化 / 最大化 / 关闭
//    ③ 空白处拖拽、双击最大化（与主窗口同一套做法）
//
//  普通浏览器打开时 window.winMinimize 不存在 ⇒ 整个初始化安全跳过。
// ============================================================

// 各子窗口的标题文案（key = body 上的 class）
const CHILD_TITLES = {
  bpwin:        { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.bpwin') : 'bpwin'; } },
  bpexecwin:    { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.bpexecwin') : 'bpexecwin'; } },
  gatewaywin:   { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.gatewaywin') : 'gatewaywin'; } },
  // ⚠ mirrorwin 必须排在 interceptwin 前面：/mirror 同时加这两个 class，
  // whichChildWin 按对象顺序取第一个，否则标题栏会显示「拦截器」。
  mirrorwin:    { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.mirrorwin') : 'mirrorwin'; } },
  interceptwin: { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.interceptwin') : 'interceptwin'; } },
  aiwin:        { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.aiwin') : 'aiwin'; } },
  qrwin:        { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.qrwin') : 'qrwin'; } },
  detailwin:    { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.detailwin') : 'detailwin'; } },
  setwin:       { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.setwin') : 'setwin'; } },
  rewritewin:   { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.rewritewin') : 'rewritewin'; } },
  mcpwin:        { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.mcpwin') : 'mcpwin'; } },
  throttlewin:   { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.throttlewin') : 'throttlewin'; } },
  hostswin:      { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.hostswin') : 'hostswin'; } },
  sslwin:        { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.sslwin') : 'sslwin'; } },
  rewriteeditwin: { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.rewriteeditwin') : 'rewriteeditwin'; } },
  dynassistwin:  { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.dynassistwin') : 'dynassistwin'; } },
  modassistwin:  { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.modassistwin') : 'modassistwin'; } },
  bpeditwin:     { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.bpeditwin') : 'bpeditwin'; } },
  scriptwin:     { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.scriptwin') : 'scriptwin'; } },
  scripteditwin: { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.scripteditwin') : 'scripteditwin'; } },
  scripttplwin:  { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.scripttplwin') : 'scripttplwin'; } },

  // 2026-11-24（用户验收 #4 定板）：六个工具窗也走同一套自绘标题栏。
  // Go 侧 childWin.create 已经装了 setupChildWindowControls（去系统标题栏 +
  // 注入 winMinimize/winToggleMaximize/winClose/winStartDrag），
  // 这里只补「哪个 body class 对应哪个标题」。
  terminalwin:    { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.terminalwin') : 'terminalwin'; } },
  codecwin:       { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.codecwin') : 'codecwin'; } },
  devtoolswin:    { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.devtoolswin') : 'devtoolswin'; } },
  ipquerywin:     { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.ipquerywin') : 'ipquerywin'; } },
  curloptwin:     { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.curloptwin') : 'curloptwin'; } },
  upstreamwin:    { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.upstreamwin') : 'upstreamwin'; } },
  reverseproxywin:{ get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.reverseproxywin') : 'reverseproxywin'; } },
  shortcutswin:   { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.shortcutswin') : 'shortcutswin'; } },
  grpcwin:        { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.grpcwin') : 'grpcwin'; } },
  protobufwin:    { get title(){ return (window.QI18N && window.QI18N.t) ? window.QI18N.t('win.title.protobufwin') : 'protobufwin'; } },
};

// whichChildWin 返回当前 body 上是哪个子窗口 class（没有则返回空串）。
function whichChildWin(){
  const cl = document.body.classList;
  for(const k of Object.keys(CHILD_TITLES)){
    if(cl.contains(k)) return k;
  }
  return '';
}

// 2026-11-02: keep :hover suppressed until a real mouse move, so a hidden/shown
// window never flashes the close button red. The class is already on <html> at parse
// time; Go re-adds it before hiding, and any real mousemove clears it for good.
(function(){
  const root = document.documentElement;
  function clear(){ if(root.classList.contains('stale-hover')) root.classList.remove('stale-hover'); }
  window.__qingStaleHover = function(){ root.classList.add('stale-hover'); };
  // Ignore the synthetic movement=0 mousemove Windows may send when a window appears
  // under a stationary cursor: only a real mouse move should restore hover.
  window.addEventListener('mousemove', function(e){
    if(!e || (e.movementX === 0 && e.movementY === 0)) return;
    clear();
  }, {passive:true});
  // Belt: hidden/visible transitions both keep the suppression until a real move.
  document.addEventListener('visibilitychange', function(){ root.classList.add('stale-hover'); });
})();
function childTitleBarInit(){
  const bar = document.getElementById('childTitleBar');
  if(!bar) return;
  const which = whichChildWin();
  if(!which) return;            // 主窗口 / 普通浏览器：不接管

  // ① 填标题
  // ⚠ 填标题是**纯展示**，必须在「有没有桌面壳」的判断**之前**做，
  //   否则浏览器里标题永远空白。
  const cfg = CHILD_TITLES[which] || {};
  const tEl = bar.querySelector('.ctb-title');
  // 2026-11-11：重写详情窗的标题是动态的（编辑：规则名 / 新建规则 + 脏标记）——
  // 自绘标题栏的轮询初始化晚于页面 init，不能用静态表把它盖掉。
  if(tEl) tEl.textContent = window.__reTitleDynamic || cfg.title || '';
  // 副标题：AI 窗口显示当前模型（取页面里已有的选择框），其余留空
  const subEl = bar.querySelector('.ctb-sub');
  if(subEl){
    if(which === 'aiwin'){
      // 2026-11-15：AI 窗口不再用原生 select 选模型（改成自绘浮层）⇒ 副标题读按钮文本。
      const nameEl = document.getElementById('aiModelName');
      const sync = ()=>{
        try{ subEl.textContent = nameEl ? String(nameEl.textContent || '').trim() : ''; }catch(e){ subEl.textContent = ''; }
      };
      sync();
    } else {
      subEl.textContent = '';
    }
  }

  // ② 窗口按钮（仅桌面壳；mac 壳用原生红绿灯，绑定一体标题栏拖拽/缩放）
  if(window.QPLAT && QPLAT.isMacShell()){
    mountMacShell();
    return;
  }
  if(typeof window.winMinimize !== 'function') return;
  const btnMin = document.getElementById('ctbMin');
  const btnMax = document.getElementById('ctbMax');
  const btnClose = document.getElementById('ctbClose');
  const icMax = btnMax ? btnMax.querySelectorAll('svg')[0] : null;
  const icRest = btnMax ? btnMax.querySelectorAll('svg')[1] : null;

  const applyChildMaxIcon = (z)=>{
    if(btnMax){
      btnMax.dataset.tip = t(z ? 'win.restore' : 'win.maximize');
      btnMax.setAttribute('aria-label', btnMax.dataset.tip);
    }
    if(icMax) icMax.toggleAttribute('hidden', !!z);
    if(icRest) icRest.toggleAttribute('hidden', !z);
  };
  const syncMaxState = async ()=>{
    try{
      const z = await window.winIsMaximized();
      applyChildMaxIcon(!!z);
    }catch(e){}
  };

  window.__qingOnMaxState = applyChildMaxIcon;
  if(btnMin) btnMin.addEventListener('click', ()=>{ try{ window.winMinimize(); }catch(e){} });
  if(btnClose) btnClose.addEventListener('click', ()=>{ try{ window.winClose(); }catch(e){} });
  if(btnMax) btnMax.addEventListener('click', async ()=>{
    try{ await window.winToggleMaximize(); }catch(e){}
    setTimeout(syncMaxState, 0);
  });
  syncMaxState();
  // 由 Win32 WM_SIZE 事件推送更新图标，配合 resize/可见性事件兜底，取代 600ms 轮询。
  window.addEventListener('resize', syncMaxState);
  document.addEventListener('visibilitychange', ()=>{ if(!document.hidden) syncMaxState(); });
  window.addEventListener('qing:win-vis', (e)=>{ if(!e || !e.detail || e.detail.visible !== false) syncMaxState(); });

  bindCaptionGestures(bar, btnMax, syncMaxState);
}

// 启动：body class 是解析时或脚本运行中加的；已就绪时立即初始化，避免 100ms 轮询导致首帧标题栏空白。
(function(){
  if(whichChildWin()){
    childTitleBarInit();
    return;
  }
  let tries = 0;
  const t = setInterval(()=>{
    if(whichChildWin()){
      clearInterval(t);
      childTitleBarInit();
    } else if(++tries > 50){
      clearInterval(t);   // 约 5s：主窗口或浏览器环境，不需要接管
    }
  }, 100);
})();
// ============================================================
//  代码配色（默认 Atom One）
//  15 种方案与图3/图4 一致；切换只改 body[data-codetheme]，
//  token 颜色由 CSS 变量 --k-* 驱动，无需重绘 DOM。
// ============================================================
const CODE_THEMES = [
  'Atom One', 'Classic', 'Edge', 'Equilibrium', 'Github', 'Google',
  'Harmonic16', 'Humanoid', 'Paper Color', 'Silk', 'Stack Overflow',
  'Summer Fruit', 'Tokyo Night', 'Unikitty', 'VS Code',
];
const CODE_THEME_KEY = 'qing.codetheme';
const CODE_THEME_DEFAULT = 'Atom One';
// 2026-11-11：所有窗口统一落代码配色（此前只有主窗 / 设置窗 / 详情窗调用 initCodeTheme）。
// 重写 / 脚本 / 断点 / 网关 / 镜像 / AI 等独立窗口从不设置 body[data-codetheme]
// ⇒ --hl-* 变量全为空，hljs 生成的 span 全部回退成正文色，看起来就是「没有高亮」。
(function bootCodeTheme(){
  const apply = (nm) => { try{ if(typeof applyCodeTheme === 'function') applyCodeTheme(nm || CODE_THEME_DEFAULT, false); }catch(e){} };
  let saved = null;
  try{ saved = localStorage.getItem(CODE_THEME_KEY); }catch(e){ saved = null; }
  apply(saved);
  try{
    window.addEventListener('storage', (e) => {
      if(!e || e.key !== CODE_THEME_KEY) return;
      apply(e.newValue);
    });
  }catch(e){}
})();

// 显示名 → CSS 属性值（小写、空格换连字符）
function codeThemeSlug(name){
  return String(name || '').toLowerCase().replace(/\s+/g, '-');
}

function applyCodeTheme(name, persist){
  const norm = name === 'StackOverflow' ? 'Stack Overflow' : name;
  const nm = CODE_THEMES.includes(norm) ? norm : CODE_THEME_DEFAULT;
  document.body.setAttribute('data-codetheme', codeThemeSlug(nm));
  const sel = document.getElementById('setCodeTheme');
  if(sel && sel.value !== nm) sel.value = nm;
  if(persist !== false){
    try{ localStorage.setItem(CODE_THEME_KEY, nm); }catch(e){}
  }
  return nm;
}

// 构建设置里的下拉选项（原地更新文案，避免切换语言时清空重建引发 QSEL 闪动）
function buildCodeThemeSelect(){
  const sel = document.getElementById('setCodeTheme');
  if(!sel) return;
  const suffix = t('theme.default_suffix');
  const same = sel.options.length === CODE_THEMES.length && CODE_THEMES.every((n, i) => sel.options[i].value === n);
  if(same){
    let changed = false;
    for(let i = 0; i < CODE_THEMES.length; i++){
      const want = CODE_THEMES[i] + (CODE_THEMES[i] === CODE_THEME_DEFAULT ? suffix : '');
      if(sel.options[i].textContent !== want){
        sel.options[i].textContent = want;
        changed = true;
      }
    }
    if(changed && typeof window.qsSyncEl === 'function'){
      try{ window.qsSyncEl(sel); }catch(e){}
    }
  } else {
    sel.innerHTML = CODE_THEMES.map(n => `<option value="${n}">${n}${n===CODE_THEME_DEFAULT?suffix:''}</option>`).join('');
  }
  sel.onchange = () => { applyCodeTheme(sel.value, true); };
}

// 读取本地偏好（首屏立即生效，避免闪烁）
function initCodeTheme(){
  let saved = null;
  try{ saved = localStorage.getItem(CODE_THEME_KEY); }catch(e){}
  buildCodeThemeSelect();
  applyCodeTheme(saved || CODE_THEME_DEFAULT, false);
}

// ============================================================
//  界面字体
//  三选一：''（当前默认 = 系统无衬线字体栈）/ 'system'（跟随系统 = system-ui
//  栈）/ 字体族名（从本机字体列表选）。只改 --font-ui 一个变量 —— body 全局继承
//  （含 CM6 编辑器）；代码区 --font-mono 等宽栈不动；字号不在范围。
//  生效栈把所选字体插到默认栈最前：所选字体缺字形（含中文）时由系统 CJK 字体
//  回退兜底；字体日后被卸载同样靠回退链，不做启动校验。
//  持久化 localStorage（纯前端项，与代码配色同款；面板统一 POST 的 _skipIds 里
//  排除搜索框）；跨窗口跟随走 storage 事件（bootUiFont 监听 + 文档末尾顶层兜底）。
//  系统字体列表走 GET /api/fonts（桌面壳注册枚举，内核/浏览器 501 ⇒ 精选回退，
//  契约见 uisrv/fonts.go）。控件不能用原生 <select>（option 无法按字体自渲染、
//  挂不了搜索框），做成与面板风格一致的自定义下拉；位置与行为对齐「代码配色」。
// ============================================================
const UI_FONT_KEY = 'qing.uifont';
const UI_FONT_DEFAULT_STACK = '-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif';
const UI_FONT_SYSTEM_STACK = 'system-ui,-apple-system,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif';
// 枚举不可用（web 壳 / 壳枚举失败 / 空表）时的精选回退（2026-11-21 定板清单）。
// family 是 CSS 值（本平台没有该字体时回退链兜底），name 用于展示。
const UI_FONT_FALLBACKS = [
  { family:'PingFang SC', name:'苹方-简' }, // i18n-ignore: font family name
  { family:'Hiragino Sans GB', name:'冬青黑体' }, // i18n-ignore: font family name
  { family:'Microsoft YaHei', name:'微软雅黑' }, // i18n-ignore: font family name
  { family:'Noto Sans CJK SC', name:'思源黑体' }, // i18n-ignore: font family name
  { family:'Source Han Serif SC', name:'思源宋体' }, // i18n-ignore: font family name
  { family:'Songti SC', name:'宋体-简' }, // i18n-ignore: font family name
  { family:'Kaiti SC', name:'楷体-简' }, // i18n-ignore: font family name
  { family:'Georgia', name:'Georgia' },
  { family:'Helvetica', name:'Helvetica' },
  { family:'Times New Roman', name:'Times New Roman' },
];
var uiFontCache = null;   // [{family,name}]；null = 尚未拉取（每次设置面板会话首开现拉，不做缓存）
var uiFontLoadPromise = null; // 并发去重：后台预热与首次点击共享同一次 /api/fonts 请求
var uiFontBound = false;  // 下拉控件一次性绑定标记（initUiFont 幂等）
var _uiFontRenderedSig = ''; // 同会话复用 DOM 签名（列表版本 + 搜索词 + 界面语言）
var _uiFontCacheVer = 0;
var _uiFontIO = null;
var _uiFontPendingStacks = new WeakMap();

// 字体名包成 CSS 字符串字面量（族名可能带引号/反斜杠，禁止拼接裸串）。
function uiFontCssName(f){
  return '"' + String(f).replace(/\\/g, '\\\\').replace(/"/g, '\\"') + '"';
}
function uiFontStackFor(v){
  if(v === 'system') return UI_FONT_SYSTEM_STACK;
  if(v) return uiFontCssName(v) + ',' + UI_FONT_DEFAULT_STACK;
  return null;  // 当前默认：移除内联覆盖，回归 CSS 现状（:root 的 --font-ui）
}

// 应用 + 可选持久化。persist=false 只生效不落盘（启动恢复 / 跨窗口跟随用）。
function applyUiFont(v, persist){
  const val = (v == null) ? '' : String(v);
  const stack = uiFontStackFor(val);
  if(stack) document.documentElement.style.setProperty('--font-ui', stack);
  else document.documentElement.style.removeProperty('--font-ui');
  // QLIST 列宽测量跟随（canvas 量宽字体串 + 量宽缓存作废重测）；boot 期 QLIST
  // 可能还没初始化（定义在本文档更后面的脚本段），置空保护，init 时会再走一遍。
  try{ if(window.QLIST && typeof QLIST.setFont === 'function') QLIST.setFont(stack || UI_FONT_DEFAULT_STACK); }catch(e){}
  syncUiFontBtn(val);
  if(persist !== false){ try{ localStorage.setItem(UI_FONT_KEY, val); }catch(e){} }
  return val;
}

// 按钮当前值展示：显示名按其字体渲染（「当前默认」永远按默认栈渲染，不随生效值）。
function syncUiFontBtn(v){
  const cur = document.getElementById('setFontCur');
  if(!cur) return;
  const fonts = uiFontCache || UI_FONT_FALLBACKS;
  if(v === 'system'){
    cur.textContent = t('font.follow_system');
    cur.style.setProperty('font-family', UI_FONT_SYSTEM_STACK);
  }else if(v){
    const hit = fonts.find(f => f.family === v);
    cur.textContent = (hit && hit.name) ? hit.name : v;
    cur.style.setProperty('font-family', uiFontCssName(v));
  }else{
    cur.textContent = t('font.default_sans');
    cur.style.setProperty('font-family', UI_FONT_DEFAULT_STACK);
  }
}

// 列表来源：桌面壳 200 用真实表；501 / 非 200 / 空表 / 网络错 ⇒ 精选回退。
// 首次打开下拉时现拉（2026-11-21 定板：不做缓存，新装字体重开面板即见）。
async function uiFontLoadList(){
  if(uiFontCache) return uiFontCache;
  if(uiFontLoadPromise) return uiFontLoadPromise;
  uiFontLoadPromise = (async () => {
    let list = null;
    try{
      const res = await fetch(CORE + '/api/fonts', { cache:'no-store' });
      if(res.ok){
        const d = await res.json();
        const arr = Array.isArray(d && d.fonts) ? d.fonts.filter(f => f && f.family) : [];
        if(arr.length) list = arr;
      }
    }catch(e){}
    if(!list) list = UI_FONT_FALLBACKS.map(f => ({ family:f.family, name:f.name }));
    uiFontCache = list;
    _uiFontCacheVer++;
    return list;
  })();
  try{
    return await uiFontLoadPromise;
  } finally {
    uiFontLoadPromise = null;
  }
}

function uiFontSavedVal(){
  try{ return localStorage.getItem(UI_FONT_KEY) || ''; }catch(e){ return ''; }
}

function uiFontEnsureObserver(list){
  if(_uiFontIO){
    try{ _uiFontIO.disconnect(); }catch(e){}
    _uiFontIO = null;
  }
  if(typeof IntersectionObserver !== 'function') return null;
  _uiFontIO = new IntersectionObserver((entries) => {
    for(const ent of entries){
      if(!ent.isIntersecting) continue;
      const el = ent.target;
      const stack = _uiFontPendingStacks.get(el);
      if(stack){
        el.style.setProperty('font-family', stack);
        _uiFontPendingStacks.delete(el);
      }
      _uiFontIO.unobserve(el);
    }
  }, { root: list, rootMargin: '120px 0px', threshold: 0 });
  return _uiFontIO;
}

function uiFontSyncSelected(list, cur){
  if(!list) return;
  list.querySelectorAll('.fontpick-opt').forEach((el) => {
    el.classList.toggle('on', (el.getAttribute('data-val') || '') === cur);
  });
}

// 渲染下拉（kw = 搜索词，匹配本地化名与族名、大小写不敏感；置顶两项不参与过滤）。
// 性能优化：同会话复用未变更列表 DOM；仅首屏可视前 16 条即时挂 font-family，其余条目经
// IntersectionObserver 进入视口附近时再按需挂载，避免打开下拉瞬间同步光栅化数百款系统字体。
function renderUiFontList(kw){
  const list = document.getElementById('setFontList');
  if(!list) return;
  const cur = uiFontSavedVal();
  const k = String(kw || '').trim().toLowerCase();
  const loc = (window.QI18N && typeof QI18N.getLocale === 'function') ? QI18N.getLocale() : '';
  const sig = _uiFontCacheVer + '|' + loc + '|' + k;
  if(_uiFontRenderedSig === sig && list.childElementCount > 0){
    uiFontSyncSelected(list, cur);
    return;
  }
  const fonts = uiFontCache || [];
  const rows = [];
  const stacks = [];
  const pinned = (val, label, sub, stack) => {
    stacks.push(stack);
    return `<div class="fontpick-opt${cur === val ? ' on' : ''}" role="option" data-val="${val}">${esc(label)}<span class="fontpick-sub">${esc(sub)}</span></div>`;
  };
  rows.push(pinned('', t('font.current_default'), t('font.system_sans'), UI_FONT_DEFAULT_STACK));
  rows.push(pinned('system', t('font.follow_system'), 'system-ui', UI_FONT_SYSTEM_STACK));
  let shown = 0;
  for(const f of fonts){
    if(k && String(f.name || '').toLowerCase().indexOf(k) < 0 && String(f.family).toLowerCase().indexOf(k) < 0) continue;
    shown++;
    const sub = (f.name && f.name !== f.family) ? `<span class="fontpick-sub">${esc(f.family)}</span>` : '';
    stacks.push(uiFontCssName(f.family));
    rows.push(`<div class="fontpick-opt${cur === f.family ? ' on' : ''}" role="option" data-val="${esc(f.family)}">${esc(f.name || f.family)}${sub}</div>`);
  }
  if(!shown && k) rows.push('<div class="fontpick-empty">' + esc(t('font.no_match')) + '</div>');
  list.innerHTML = rows.join('');
  _uiFontRenderedSig = sig;
  const EAGER_COUNT = 16;
  const io = uiFontEnsureObserver(list);
  list.querySelectorAll('.fontpick-opt').forEach((el, idx) => {
    const st = stacks[idx];
    if(!st) return;
    if(idx < EAGER_COUNT || !io){
      el.style.setProperty('font-family', st);
    } else {
      _uiFontPendingStacks.set(el, st);
      io.observe(el);
    }
  });
}

function uiFontPopOpen(){
  const pop = document.getElementById('setFontPop');
  return !!(pop && !pop.hidden);
}
function closeUiFontPop(){
  const pop = document.getElementById('setFontPop');
  if(!pop || pop.hidden) return;
  pop.hidden = true;
  const btn = document.getElementById('setFontBtn');
  if(btn) btn.setAttribute('aria-expanded', 'false');
}
var _uiFontOpenSeq = 0;
async function openUiFontPop(){
  const pop = document.getElementById('setFontPop');
  const btn = document.getElementById('setFontBtn');
  if(!pop || !btn) return;
  const seq = ++_uiFontOpenSeq;
  // ⚠ .fontpick 在 .set-zone（overflow:hidden）里，弹层原地 absolute 会被分区底边
  // 裁剪 —— 沿用本仓弹层惯例（qlistColMenu 同款）：门户进 document.body，fixed
  // 定位贴按钮。#setDrawer 自带 transform（scale 过渡），原地 fixed 也逃不出裁剪。
  if(pop.parentElement !== document.body) document.body.appendChild(pop);
  btn.setAttribute('aria-expanded', 'true');
  const search = document.getElementById('setFontSearch');
  if(search) search.value = '';
  // 先渲染当前已有内容（若未就绪先用置顶两项占位），再用 .measuring 隐藏完成同步落位，
  // 杜绝 await fetch 期间 pop 以 top:auto/left:auto 落在视口左上角 (0,0) 的闪跳。
  renderUiFontList('');
  pop.classList.add('measuring');
  pop.hidden = false;
  placeUiFontPop();
  if(search) search.focus();
  if(!uiFontCache){
    await uiFontLoadList();
    if(seq !== _uiFontOpenSeq || pop.hidden) return;
    syncUiFontBtn(uiFontSavedVal());
    renderUiFontList(search ? search.value : '');
    placeUiFontPop();
  }
}
// 弹层落位：贴按钮下缘；下方放不下且上方更宽裕时翻到上方。先测高再落位防闪烁。
function placeUiFontPop(){
  const pop = document.getElementById('setFontPop');
  const btn = document.getElementById('setFontBtn');
  if(!pop || pop.hidden || !btn || pop.parentElement !== document.body) return;
  const r = btn.getBoundingClientRect();
  pop.classList.add('measuring');
  const ph = pop.offsetHeight;
  const below = window.innerHeight - r.bottom - 8;
  let top = (below >= ph || below >= r.top) ? (r.bottom + 4) : (r.top - ph - 4);
  top = Math.max(8, Math.min(top, window.innerHeight - ph - 8));
  pop.style.setProperty('left', Math.round(r.left) + 'px');
  pop.style.setProperty('width', Math.round(r.width) + 'px');
  pop.style.setProperty('top', Math.round(top) + 'px');
  pop.classList.remove('measuring');
}

function bindUiFontPicker(){
  if(uiFontBound) return;
  uiFontBound = true;
  const btn = document.getElementById('setFontBtn');
  const pop = document.getElementById('setFontPop');
  const search = document.getElementById('setFontSearch');
  const list = document.getElementById('setFontList');
  if(!btn || !pop || !search || !list) return;
  btn.addEventListener('click', () => { if(uiFontPopOpen()) closeUiFontPop(); else openUiFontPop(); });
  search.addEventListener('input', () => renderUiFontList(search.value));
  // 搜索框失焦触发的 change 会被设置面板的统一 POST 委托接住误发整表保存；
  // 双保险：这里拦冒泡，_skipIds 里再排一层（见 bindSettingsDrawer）。
  search.addEventListener('change', (e) => e.stopPropagation());
  list.addEventListener('click', (e) => {
    const opt = e.target.closest('.fontpick-opt');
    if(!opt) return;
    const val = opt.getAttribute('data-val') || '';
    closeUiFontPop();
    applyUiFont(val, true);
  });
  // 点外关闭 + Esc + 滚动/resize 关（弹层已门户到 body，浮层互斥管理器（LAYER）
  // 不登记：有明确开关按钮的控件，与查找条 / 设置抽屉同一口径）。
  document.addEventListener('mousedown', (e) => {
    if(!uiFontPopOpen()) return;
    const t = e.target;
    const pick = document.getElementById('setFontPick');
    const pop = document.getElementById('setFontPop');
    if((pick && pick.contains(t)) || (pop && pop.contains(t))) return;
    closeUiFontPop();
  });
  if(window.LAYER && LAYER.regEsc){
    LAYER.regEsc({ id: 'uiFontPop', priority: 60, isOpen: uiFontPopOpen, onEscape: closeUiFontPop });
  }
  if(window.LAYER && typeof LAYER.bindTransientGuard === 'function'){
    LAYER.bindTransientGuard({
      isOpen: uiFontPopOpen,
      contains: (target, path) => !!(pop && ((path && path.indexOf(pop) >= 0) || (target && pop.contains(target)))),
      onDismiss: closeUiFontPop,
      closeOnBlur: false
    });
  } else {
    const closeOnMove = () => { if(uiFontPopOpen()) closeUiFontPop(); };
    const drawerBody = document.querySelector('#setDrawer .drawer-body');
    if(drawerBody) drawerBody.addEventListener('scroll', closeOnMove, { passive:true });
    window.addEventListener('resize', closeOnMove);
  }
}

// 读取本地偏好 + 绑定下拉。主窗口 init 与设置窗口 initSettingsWindow 各调一次；
// 其它窗口（重写/脚本/断点等）靠下面 bootUiFont 生效，不走这里。
function initUiFont(){
  bindUiFontPicker();
  applyUiFont(uiFontSavedVal(), false);
  // 后台静默预热字体列表（不阻塞设置窗口首屏露窗），首次点击即刻命中缓存。
  if(!uiFontCache && document.getElementById('setFontBtn')){
    setTimeout(() => {
      uiFontLoadList().then(() => {
        try{ syncUiFontBtn(uiFontSavedVal()); }catch(e){}
      });
    }, 0);
  }
}

// 所有窗口统一落界面字体（对齐 bootCodeTheme 口径：2026-11-21）。
// boot 期可能先于 QLIST 脚本段执行 —— applyUiFont 内部已有置空保护。
(function bootUiFont(){
  const apply = (v) => { try{ if(typeof applyUiFont === 'function') applyUiFont(v == null ? '' : v, false); }catch(e){} };
  apply(uiFontSavedVal());
  try{
    window.addEventListener('storage', (e) => {
      if(!e || e.key !== UI_FONT_KEY) return;
      apply(e.newValue);
    });
  }catch(e){}
}());

// ---------- 初始化 ----------
// ---------- 会话列表键盘 & 区域感知 Ctrl+A（需求1/2）----------
// R4-a/B1：是否有非空文本选区。Ctrl+C 靠它决定「接手复制 URL」还是「放行原生复制」。
function hasTextSelection(){
  try{
    const sel = window.getSelection();
    return !!(sel && !sel.isCollapsed && String(sel).length > 0);
  }catch(err){ return false; }
}
function isTypingEl(el){
  if(!el) return false;
  const tag = el.tagName;
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable;
}

// 删除选中的会话
async function deleteSelectedFlows(){
  // 2026-11-23：只删**当前可见**的选中项 —— 用户看不见的会话不该被 Del 带走
  const ids = visibleSelectedIds();
  if(!ids.length){ toast(t('flow.none_selected')); return; }
  await deleteFlowIds(ids);
}
// 2026-11-01（批二）：工作台右键「删除 / 删除其他」复用同一条删除路径。
// ids 由调用方给（已按 facet 取值筛好）；实时列表 → 逐条内核 DELETE，历史批次 → 改存档。
async function deleteFlowIds(ids){
  hideTransientOverlays();
  if(!Array.isArray(ids) || !ids.length) return;
  // 第十七轮第八批：在「我的收藏」列表里删除 = **只从收藏移除**（不动调试列表、不动历史批次）。
  // 必须放在 isBatchTab() 之前分流 —— 收藏是虚拟批次，走进下面那条分支只会改到临时对象，
  // 界面看着「删掉了」其实存储没变（下次进 tab 又回来）。
  if(isBatchTab() && isFavTabId(String(state.listTab).slice(6))){
    return removeFavoritesConfirm(ids, favFolderIdOfTab(String(state.listTab).slice(6)));
  }
  // 本地移除：批次 tab 下删的是该批次存档里的会话（与实时会话各删各的）
  const idSet = new Set(ids);
  if(isBatchTab()){
    const b = activeBatch();
    if(b && isFileTabId(b.id)){
      if(state.coreOnline){
        try{
          for(const id of ids){
            await fetch(CORE + '/api/import/tab/' + encodeURIComponent(b.id) + '/flow/' + encodeURIComponent(id), { method:'DELETE', headers:{'Content-Type':'application/json'} });
          }
        }catch(e){ /* 内核不可用：本地视图仍移除；原文件永远不动 */ }
      }
      b.flows = (b.flows || []).filter(f => !idSet.has(f.id));
      b.count = b.flows.length;
      state.selectedIds = new Set();
      closeDetailForRemoved(idSet);
      state.selectedId = null;
      state.selAnchor = null;
      renderList(); updateSelCount(); renderDetail(); renderListTabs();
      toast(t('flow.deleted_from_file', { n: ids.length }));
      return;
    }
    if(b && Array.isArray(b.flows)){
      if(state.coreOnline && !isFavTabId(b.id)){
        try{
          for(const id of ids){
            await fetch(CORE + '/api/history/batch/' + encodeURIComponent(b.id) + '/flow/' + encodeURIComponent(id), { method:'DELETE', headers:{'Content-Type':'application/json'} });
          }
          await histReloadBatches();
          // 2026-11-19（复核 G1）：列表接口只回元信息 ⇒ 不补回明细的话，下面的 renderList 会落到
          // 「正在加载历史详情…」，而 maybeResetFiltersForEmptyList 会把「未加载」当成「列表被删空」，
          // 把用户当轮设的筛选/点选静默清掉。这里先把明细拉回来。
          await ensureBatchFlows(b.id);   // histReloadBatches 内部已对当前批次起了一次，这里只是等它
          const still = histFindBatch(b.id);
          state.selectedIds = new Set();
          closeDetailForRemoved(idSet);   // #4
          state.selectedId = null;
          state.selAnchor = null;
          if(!still){
            setActiveListTab('live');
            toast(t('history.batch_emptied'));
          } else {
            renderList(); updateSelCount(); renderDetail(); renderListTabs();
            maybeResetFiltersForEmptyList();   // #6（批次未被删空时才会走到这里；空则已切回调试）
            toast(t('history.deleted_from_batch', { n: ids.length }));
          }
          return;
        }catch(e){ /* 内核不可用 → 退回本地删除 */ }
      }
      b.flows = b.flows.filter(f => !idSet.has(f.id));
      b.count = b.flows.length;
      const emptied = b.flows.length === 0;
      if(emptied){
        const bi = histState.batches.findIndex(x => x.id === b.id);
        if(bi >= 0) histState.batches.splice(bi, 1);
        if(histState.activeId === b.id) histState.activeId = null;
        delete histState.expanded[b.id];
      }
      renderHistory();
      state.selectedIds = new Set();
      closeDetailForRemoved(idSet);   // #4
      state.selectedId = null;
      state.selAnchor = null;
      if(emptied){
        setActiveListTab('live');
        toast(t('history.batch_emptied'));
      } else {
        renderList(); updateSelCount(); renderDetail(); renderListTabs();
        toast(t('history.deleted_from_batch', { n: ids.length }));
      }
      return;
    }
  }
  state.flows = state.flows.filter(f => !idSet.has(f.id));
  _pendingFlows = _pendingFlows.filter(item => !idSet.has(item.flow.id));
  state.selectedIds = new Set();
  // #4：被删的正好是当前详情那条 ⇒ 面板一起收起（先判再清，别让 renderDetail 的早退兜住）
  if(!closeDetailForRemoved(idSet) && idSet.has(state.selectedId)) state.selectedId = null;
  state.selAnchor = null;
  // 重绘（保持选中集合清空）
  renderList(); renderDetail();
  maybeResetFiltersForEmptyList();   // #6：删空后重置临时筛选（固定项保留）
  // 通知内核删除（内核支持按 id 删除则逐条删；否则忽略错误）
  if(state.coreOnline){
    for(const id of ids){
      try{ await fetch(CORE + '/api/flow/' + encodeURIComponent(id), { method:'DELETE', headers:{'Content-Type':'application/json'} }); }catch(e){}
    }
  }
  toast(t('flow.deleted_count', { n: ids.length }));
}

// 语言切换时原地刷新动态标题栏、最大化/还原提示、抓包状态与界面字体下拉
if (window.QI18N && typeof window.QI18N.onChange === 'function') {
  window.QI18N.onChange(function () {
    try {
      var which = (typeof whichChildWin === 'function') ? whichChildWin() : '';
      if (which && typeof CHILD_TITLES === 'object' && CHILD_TITLES[which]) {
        var tt = CHILD_TITLES[which].title;
        var el = document.querySelector('#childTitleBar .ctb-title');
        // 独立编辑窗/助手窗拥有动态标题（规则名/脏标记），由各窗口专属刷新逻辑维护，不以静态名覆盖
        var dynamicWin = (which === 'rewriteeditwin' || which === 'bpeditwin' || which === 'dynassistwin' || which === 'modassistwin');
        if (!dynamicWin) {
          if (el && tt) el.textContent = tt;
          if (tt) document.title = tt + ' — qing';
        }
      }
      var maxBtn = document.getElementById('winMax');
      if (maxBtn) {
        var icMax = maxBtn.querySelector('.ic-max');
        var isMax = !!(icMax ? icMax.hasAttribute('hidden') : maxBtn.classList.contains('is-max'));
        var tip = t(isMax ? 'win.restore' : 'win.maximize');
        maxBtn.dataset.tip = tip;
        maxBtn.setAttribute('aria-label', tip);
      }
      var ctbMax = document.getElementById('ctbMax');
      if (ctbMax) {
        var cIcMax = ctbMax.querySelectorAll('svg')[0];
        var cIsMax = !!(cIcMax && cIcMax.hasAttribute('hidden'));
        var cTip = t(cIsMax ? 'win.restore' : 'win.maximize');
        ctbMax.dataset.tip = cTip;
        ctbMax.setAttribute('aria-label', cTip);
      }
      if (typeof updateCaptureUI === 'function' && typeof state !== 'undefined') {
        updateCaptureUI(!!state.capturing, '');
      }
      if (typeof syncUiFontBtn === 'function' && typeof uiFontSavedVal === 'function') {
        syncUiFontBtn(uiFontSavedVal());
      }
      if (typeof uiFontPopOpen === 'function' && uiFontPopOpen() && typeof renderUiFontList === 'function') {
        var sIn = document.getElementById('setFontSearch');
        renderUiFontList(sIn ? sIn.value : '');
      }
    } catch (_e) {}
  });
}
