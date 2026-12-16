// ---------------- 统一入口 ----------------
// ============================================================
// 菜单快捷键绑定
//
// 为什么单独一块：MENU_DEFS 里的 k:'Ctrl+T' 只是**菜单上显示的文字**，
// 仅在菜单上展示文本不会自动响应按键，因此在此集中绑定全局快捷键。
//
// 与既有监听的关系（重要）：
// · 主 keydown（27300 附近）已占用 Ctrl+F / Ctrl+Shift+C / Ctrl+Shift+I /
// Ctrl+L / Ctrl+[ ] / Ctrl+- / Ctrl+0 / Ctrl+1..9 / Ctrl+Enter / Ctrl+N /
// Ctrl+C / Ctrl+O / Ctrl+U / Alt+S / Alt+U / Ctrl+A / Shift+A / Del / ↑↓ / Esc。
// · 所以这里**必须避开**上面这些，或者显式改写（见 Ctrl+- / Ctrl+0 的迁移说明）。
// · 本块用捕获阶段 + 只处理自己认识的键，其余一律放行，避免与既有处理器打架。
// ============================================================

const MENU_KEYS = [
  // ---- 文件 ----
  { key:'t', ctrl:true,  shift:false, alt:false, run:()=>openNewRequest('http') },
  { key:'o', ctrl:true,  shift:true,  alt:false, run:()=>openFromClipboard() },
  { key:'w', ctrl:true,  shift:false, alt:false, run:()=>closeCurrentTab() },
  { key:'w', ctrl:true,  shift:true,  alt:false, run:()=>closeAllTabs() },
  // ---- 工具 ----
  { key:'p', ctrl:true,  shift:true,  alt:false, run:()=>openCommandPalette() },
  { key:'t', ctrl:false, shift:false, alt:true,  run:()=>openToolWindow('terminal') },
  // ---- 调试 ----
  { key:'p', ctrl:true,  shift:false, alt:true,  run:()=>openSSLWindowIfSupported() },
  // ---- 视图：缩放（Ctrl+= / Ctrl+- / Ctrl+0）----
  // 视图：侧边栏开关
  { key:'[', ctrl:true,  shift:true,  alt:false, run:()=>toggleSideBar() },
  { key:'=', ctrl:true,  shift:false, alt:false, run:()=>zoomStep(1) },
  { key:'+', ctrl:true,  shift:true,  alt:false, run:()=>zoomStep(1) },
  { key:'-', ctrl:true,  shift:false, alt:false, run:()=>zoomStep(-1) },
  { key:'0', ctrl:true,  shift:false, alt:false, run:()=>zoomReset() },
  // ---- 视图：F1-F6（F2/F3/F5 是置灰项，按了给原因）----
  { key:'F1', ctrl:false, shift:false, alt:false, run:()=>switchToolRail('workbench') },
  { key:'F2', ctrl:false, shift:false, alt:false, run:()=>toggleCollectionsPane() },
  { key:'F3', ctrl:false, shift:false, alt:false, run:()=>toggleEnvsPane() },
  { key:'F4', ctrl:false, shift:false, alt:false, run:()=>toggleHistoryPane() },
  { key:'F5', ctrl:false, shift:false, alt:false, run:()=>toast('当前版本只有只读设备列表，没有独立设备面板') },
  { key:'F6', ctrl:false, shift:false, alt:false, run:()=>toast('当前版本没有独立工具箱面板，工具可从工具菜单打开') },
  // ---- 调试：极速模式 / 无痕模式 ----
  { key:'F9',  ctrl:false, shift:false, alt:false, run:()=>toggleTurboMode() },
  { key:'F10', ctrl:false, shift:false, alt:false, run:()=>toggleIncognito() },

  // ：SPEC §2 里这两个迁移键**一直没绑**。
  // Shift+Ctrl+Alt+P —— 脚本总开关。原先它挂在 Ctrl+Shift+P 上，
  // 本轮把 Ctrl+Shift+P 让给了命令面板（SPEC §2 定板），所以必须补这个新家，
  // 否则脚本总开关**没有任何键盘入口**了。
  // Shift+Ctrl+J —— 网络限制（原本就写在 RULE_META.shortcut 里但从未绑定）。
  { key:'p', ctrl:true,  shift:true,  alt:true,  run:()=>toggleScriptMaster() },
  { key:'j', ctrl:true,  shift:true,  alt:false, run:()=>ruleSubAction('throttle', '__toggle') },
];

// toggleScriptMaster 切换脚本总开关（Shift+Ctrl+Alt+P 的实现）。
// 走既有的 /api/interceptors 局部更新契约（只发 config.scriptEnabled，不动规则）。
// bindPendingNewIntents 让「菜单 → 添加规则」在**窗口已经开着**时也能生效。
//
// ：网关 / 断点的 pending-new key 只在各自窗口的
// initXxxWindow 里消费一次。窗口已经开着时，主窗口再写 key 就没人读 ——
// 表现为「点添加规则只把窗口置前，不弹新建框」。
// 这里补一条 storage 监听：主窗口写 key ⇒ 已开的窗口立刻消费。
// 注意只在**子窗口侧**注册（main 窗口不需要消费自己写的意图）。
// bindPendingNewIntents 已迁至常驻脚本 child_shared.js（供 /breakpoint 与 /gateway 等子窗共用）。

function toggleScriptMaster(){ return toggleRuleEngine('script'); }

function bindMenuShortcuts(){
  if(window.__menuKeysBound) return;
  window.__menuKeysBound = true;

  document.addEventListener('keydown', (e) => {
    // 输入框 / 编辑器内一律放行（保留原生编辑键）
    const ae = document.activeElement;
    if(ae && (ae.tagName === 'INPUT' || ae.tagName === 'TEXTAREA' || ae.isContentEditable)) return;
    // 快捷键录制态由快捷键设置抽屉负责，这里让位
    if(document.querySelector('#scDisplay.rec')) return;
    // 弹窗打开时不抢键（Esc / Enter 归弹窗自己）
    const dlgOpen = document.querySelector('.rpd.show, .overlay.show, #cfmDlg.show');
    const isFunc = /^F\d+$/.test(e.key);

    const ctrl = e.ctrlKey || e.metaKey;
    // ：**不能**用 e.key !== b.key 严格比较。
    // Chromium/WebView2 在 Windows 上，Shift 按下时 e.key 返回 **shifted 值**：
    // Shift+p → 'P'，Shift+w → 'W'，Shift+o → 'O'，Shift+[ → '{'，Shift+= → '+'
    // 所以原来 4 条带 Shift 的键全部匹配不上：
    // Ctrl+Shift+P（命令面板）、Ctrl+Shift+W（关闭全部Tab）、
    // Shift+Ctrl+O（从剪贴板打开）、Shift+Ctrl+[（侧边栏）
    // 更糟的是 Ctrl+Shift+P 被既有脚本总开关（用 toLowerCase 比较）抢走，
    // 于是按「命令面板」实际切了脚本开关 —— 与 SPEC §2 直接冲突。
    //
    // 修法：字母统一 toLowerCase 比较；符号补 shifted 别名（[ ↔ {、= ↔ +）。
    // 只映射「MENU_KEYS 里真实存在」的符号键的 shifted 形态。
    // 自查：原表把 ')' → '0'、'!' → '1' 等一并映射，
    // 导致 Ctrl+Shift+0（e.key=')'）归一成 '0'，命中 {key:'0'} 的「重置缩放」——
    // 用户按的是 Shift 组合，却触发了非 Shift 的命令。误伤比少支持一个符号严重得多。
    // 现在只保留：[ { ] } = + - _ 这四组（都是 MENU_KEYS 实际用到的）。
    const SHIFTED_ALIAS = { '{': '[', '}': ']', '+': '=', '_': '-' };
    const normKey = (k) => {
      if(k == null) return '';
      const s = String(k);
      const base = SHIFTED_ALIAS[s] || s;
      // 单字符字母统一小写（F1 / F10 这类功能键原样保留）
      return base.length === 1 ? base.toLowerCase() : base;
    };
    const evKey = normKey(e.key);
    for(const b of MENU_KEYS){
      if(evKey !== normKey(b.key)) continue;
      if(!!b.ctrl !== ctrl) continue;
      if(!!b.shift !== e.shiftKey) continue;
      if(!!b.alt !== e.altKey) continue;
      // 弹窗打开时只放行 F 键（缩放 / 模式切换仍可用），其它让给弹窗
      if(dlgOpen && !isFunc && !(ctrl && (normKey(b.key) === '=' || normKey(b.key) === '-' || normKey(b.key) === '0'))) continue;
      e.preventDefault();
      e.stopPropagation();
      try{ b.run(); }catch(err){ toast('快捷键执行失败：' + (err.message || err)); }
      return;
    }
  }, true);   // 捕获阶段：要先于主 keydown 拿到 Ctrl+- / Ctrl+0
}

// 迁移说明（写进代码而不是只在汇报里说）：
// Ctrl+- 原来是「上一个 Tab」、Ctrl+0 是「右侧 Tab」、Ctrl+[ / Ctrl+] 是左右切 Tab。
// 本轮按 SPEC §2 把 Ctrl+- / Ctrl+0 让给缩放，Tab 导航迁到 Alt+← / Alt+→。
// Ctrl+[ / Ctrl+] 保持原有导航快捷键不变。
function bindTabNavAltArrows(){
  if(window.__tabNavBound) return;
  window.__tabNavBound = true;
  document.addEventListener('keydown', (e) => {
    if(!e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    if(e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    const ae = document.activeElement;
    if(ae && (ae.tagName === 'INPUT' || ae.tagName === 'TEXTAREA' || ae.isContentEditable)) return;
    e.preventDefault();
    e.stopPropagation();
    try{ listTabStep(e.key === 'ArrowRight' ? 1 : -1); }catch(err){}
  }, true);
}

async function initToolWindows(){
  // 顺序很重要：
  // ① 显示面板 → ② 同步主题（只读 localStorage，不阻塞）
  // → ③ **立刻隐藏遮罩** → ④ 初始化窗口 → ⑤ 异步用内核值校准主题
  //
  // 为什么不能先 await /api/theme 再隐藏遮罩：内核刚启动时这个请求可能耗时 1~3 秒，
  // 实测 2.8s 时遮罩 opacity 还有 0.53（正在淡出）—— 用户看到的就是几秒钟「正在启动…」。
  // 主题校准是**视觉微调**，不该挡住「窗口已经可用」这个事实。
  const pageMap = { terminal:'termPage', codec:'codecPage', devtools:'dtPage',
                    ipquery:'ipqPage', curlopt:'coPage', reverseproxy:'rpPage',
                    shortcuts:'scPage' };
  const pid = pageMap[TOOL_WIN_KIND];
  if(pid){ const el = document.getElementById(pid); if(el) el.hidden = false; }

  // ② 主题（用户验收 #1）：原先六个工具窗完全没同步主题 ⇒ body 上没有 light class
  // ⇒ #bootMask 落到 background:var(--bg,#16181d) 的深色兜底，浅色模式下是一块黑底。
  //
  // ⚠ 关键：**不能只在 localStorage 有值时才应用主题**。
  // --bg 的默认值是深色 #2b2b2b，浅色值写在 body.light{} 作用域里（index.html:88）。
  // 新装/清过缓存的 profile 里 THEME_KEY 是空的 ⇒ applyTheme 不被调用 ⇒
  // body.light 永远不加 ⇒ 背景一直是深色。所以这里必须有**兜底**。
  //
  // 三层策略：
  // ① 有用户偏好 → 立刻用（同步，不闪）
  // ② 没有偏好 → 先按 matchMedia 猜一个（保证首帧有底色）
  // ③ 再等内核主题**最多 350ms**：拿到就用真值覆盖；超时就不等了，
  // 由后面的异步校准补上（这时遮罩已经淡出，用户看不到中间态）。
  // 为什么是 350ms：WebView2 的 prefers-color-scheme 不保证等于 Windows 应用外观
  // （实测系统浅色、子窗口仍按深色渲染），猜错时用户会先看到深底。
  // 复核实测最坏情况是「深色可见 2813ms」—— 加了这段等待后最坏降到 ~350ms。
  try{
    const t = localStorage.getItem(THEME_KEY);
    if(t){
      applyTheme(t, false);
    } else {
      // 没有用户偏好 = 跟随系统。优先尊重服务端直出或缓存有效明暗，再回退 matchMedia。
      let sysLight = false;
      try{
        const ssr = document.documentElement && document.documentElement.dataset ? document.documentElement.dataset.ssrTheme : '';
        const eff = (ssr === 'light' || ssr === 'dark') ? ssr : localStorage.getItem('qing.theme.effective');
        if(eff === 'light' || eff === 'dark') sysLight = (eff === 'light');
        else sysLight = !!(window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches);
      }catch(e){}
      if(typeof applyThemeEffective === 'function'){
        applyThemeEffective(sysLight ? 'light' : 'dark', 'system', false);
      }
      // ③ 带超时地等内核主题（350ms）。用 Promise.race 而不是 AbortController：
      // fetch 的 abort 在某些 WebView2 版本上会抛未捕获异常，race 更稳。
      try{
        const timeout = new Promise(resolve => setTimeout(() => resolve(null), 350));
        const req = fetch(CORE + '/api/theme').then(r => r.ok ? r.json() : null).catch(() => null);
        const tj = await Promise.race([req, timeout]);
        if(tj && typeof applyThemeKernel === 'function') applyThemeKernel(tj);
      }catch(e){}
    }
  }catch(e){}

  // ③ 遮罩立即淡出：其它子窗口（QR/AI/SSL/settings…）各自收尾都会调它，
  // 六个工具窗原先漏了 —— 窗口其实已打开，却被 #bootMask 整块盖住。
  hideBootMask();

  // ④ 各窗口自己的初始化
  switch(TOOL_WIN_KIND){
    case 'terminal': initTerminalWindow(); break;
    case 'codec': initCodecWindow(); break;
    case 'devtools': initDevToolsWindow(); break;
    case 'ipquery': initIPQueryWindow(); break;
    case 'curlopt': initCurlOptWindow(); break;
    case 'reverseproxy': initReverseProxyWindow(); bindReverseProxyDlg(); break;
    case 'shortcuts': if(typeof initShortcutsWindow === 'function') initShortcutsWindow(); break;
  }

  // ⑤ 用内核的有效值校准（跨窗口改过主题 / system 模式下以内核为准）。
  // 放在最后且失败无副作用：界面已可用，校准只是让配色更准。
  try{
    const tr = await fetch(CORE + '/api/theme');
    if(tr.ok) applyThemeKernel(await tr.json());
  }catch(e){}
}

// bindMenuBarCfgRefresh 在菜单打开时后台刷新一次内核配置，让 tick 尽快正确。
// 挂在 document 捕获阶段（菜单是动态渲染的，无法在渲染前拿到元素）。
// menuCfgRedrawOpen 重绘「当前开着的」菜单（供 bindMenuBarCfgRefresh 在拉到新配置后调用）。
//
// ：原来只更新缓存、**不重绘**，而本函数注册在
// document 的**捕获**阶段，bindMenuBar 的按钮 click 在目标/冒泡阶段 ——
// 捕获必然先于冒泡 ⇒ menuCfgRefresh 的 fetch 一定晚于 renderDrop。
// 结果是「每次打开菜单都慢一帧，用上一次的值」，且菜单开着也不会自愈。
// 复核实测：Ctrl+G 切抓包后立刻点开「调试」，tick 仍显示旧值，等 1.2s 也不变，
// 必须关掉再开才对 —— 这正是用户验收 #8「没获取实时数据」的残留路径。
function menuCfgRedrawOpen(){
  try{
    const drop = document.getElementById('menuDrop');
    if(!drop || drop.hidden) return;            // 菜单没开，不用重绘
    const openBtn = document.querySelector('#menuBar .menuitem.open');
    if(!openBtn) return;
    const key = openBtn.dataset.menu;
    if(!key) return;
    // 优先用 bindMenuBar 暴露的重绘入口（它持有 curKey 与 renderDrop 的闭包）
    if(typeof window.__menuBarRedraw === 'function'){ window.__menuBarRedraw(key); return; }
  }catch(e){}
}

function bindMenuBarCfgRefresh(){
  if(window.__menuCfgBound) return;
  window.__menuCfgBound = true;
  document.addEventListener('click', (e)=>{
    const btn = e.target.closest('#menuBar .menuitem');
    if(!btn) return;
    // 点开菜单 → 拉一次配置；拉到后若菜单还开着就**重绘**（原来只更新缓存）。
    menuCfgRefresh().then(()=>{ menuCfgRedrawOpen(); }).catch(()=>{});
  }, true);
  // 菜单项被点击（在 #menuDrop 里）也可能改变状态（如「运行」），
  // 关掉菜单后顺手刷一次缓存，保证下次打开是对的。
  document.addEventListener('click', (e)=>{
    const item = e.target.closest('#menuDrop .md-item');
    if(!item) return;
    // 延后一拍：让 act 先跑完（很多 act 是异步 fetch）
    setTimeout(()=>{ menuCfgRefresh().catch(()=>{}); }, 350);
  }, true);
  menuCfgRefresh();   // 首屏先拉一次
}

// openRewriteWindowIfSupported 打开 Go 侧的独立重写窗口。
// 页内抽屉已废弃：主窗口所有「重写」入口统一走独立窗口。
async function openRewriteWindowIfSupported(){
  if(REWRITE_WIN) return false;
  if(typeof window.openRewriteWindow !== 'function'){
    toast('重写规则窗口需要在桌面端打开');
    return false;
  }
  try{
    const ok = await window.openRewriteWindow();
    if(!ok) toast('当前环境不支持独立窗口');
    return !!ok;
  }catch(e){ toast('打开重写窗口失败'); return false; }
}
// ：单条会话导出「含正文」的 JSON。
// 列表接口不带正文（历史批次更是只有摘要），所以按 id 拉一次 /api/flow/{id}；
// 大响应正文在服务端已落盘时（respBodyOmitted）只导出标记与文件路径，不假装有内容。
async function buildFullFlowExportObj(f, exportedAt){
  let full = f;
  try{
    const r = await fetch(flowApiBase(f.id, flowSource(f)), {headers: {Accept: 'application/json'}});
    if(r.ok) full = await r.json();
  }catch(e){}
  return {
    format: 'qing.flow/1',
    exportedAt: exportedAt,
    id: full.id || f.id,
    method: full.method || f.method,
    url: flowURL(full) || full.url || f.url,
    status: full.statusCode != null ? full.statusCode : f.statusCode,
    statusText: full.statusText || '',
    reqStartMs: full.reqStartMs, durationMs: full.durationMs,
    serverIP: full.serverIP || '', clientIP: full.clientIP || '',
    reqHeaders: full.reqHeaders || [], reqBody: full.reqBody || '',
    respHeaders: full.respHeaders || [], respBody: full.respBody || '',
    reqBodyOmitted: !!full.reqBodyOmitted, respBodyOmitted: !!full.respBodyOmitted,
    respBodyFile: full.respBodyFile || ''
  };
}

// 导出含正文 JSON：单选导出单个对象，多选按当前可见顺序拉取完整正文并导出 JSON 数组。
async function exportFlowJSONFull(){
  const list = (typeof selectedVisibleFlows === 'function') ? selectedVisibleFlows() : (curFlow() ? [curFlow()] : []);
  if(!list.length){ toast('请先选中一条会话'); return; }
  const nowIso = new Date().toISOString();
  if(list.length === 1){
    const obj = await buildFullFlowExportObj(list[0], nowIso);
    try{
      qingDownload('qing-flow-' + String(obj.id || Date.now()).replace(/[^\w.-]/g, '_') + '.json',
        new Blob([JSON.stringify(obj, null, 2)], {type: 'application/json'}));
      toast('已导出（含正文）');
    }catch(e){ toast('导出失败'); }
    return;
  }
  const arr = [];
  const concurrency = 6;
  for(let i = 0; i < list.length; i += concurrency){
    const chunk = await Promise.all(list.slice(i, i + concurrency).map(f => buildFullFlowExportObj(f, nowIso)));
    arr.push(...chunk);
  }
  try{
    qingDownload('qing-flows-' + arr.length + '-' + Date.now() + '.json',
      new Blob([JSON.stringify(arr, null, 2)], {type: 'application/json'}));
    toast('已导出 ' + arr.length + ' 条 JSON（含正文）');
  }catch(e){ toast('导出失败'); }
}

function exportFlowsJSON(){
  try{
    const arr = sortedFlows().map(f => ({
      id:f.id, method:f.method, url:flowURL(f)||f.url, status:f.statusCode,
      durationMs:f.durationMs, serverIP:f.serverIP, reqStartMs:f.reqStartMs,
    }));
    const blob = new Blob([JSON.stringify(arr, null, 2)], {type:'application/json'});
    qingDownload('qing-flow-' + Date.now() + '.json', blob);
    toast('已导出 ' + arr.length + ' 条会话');
  }catch(e){ toast('导出失败'); }
}
// ============================================================
// HAR / .flow 导入导出
//
// 导出：HAR 1.2（跨工具交换，有损）与 .flow（本工具的完整存档，无损）。
// 数据来源按当前 tab 分两路 —— 调试 tab 把 id 交给内核（内核那份最全）；
// 历史批次 tab 把本地存档直接送上去（那些会话内核里早没了，只认 id 会导出空文档）。
// 选中优先，没选中就是全部。
//
// 导入：解析交给内核（HAR 的坑都在 Go 里用单测钉住），界面只负责**落成一个历史批次**。
// 为什么不进实时列表：导入的流量不是「刚抓到的」，混进去会被「暂停时存批次」一起存走，
// 而且去重键（方法+URL+请求时间）跟真实流量撞车时会互相吃掉。
// ============================================================

// exportFlowsFile kind = 'har' | 'flow'
async function exportFlowsFile(kind){
  if(!state.coreOnline){ toast('内核未连接，无法导出'); return; }
  // 调试 tab：只送 id，完整数据在内核里。
  if(!isBatchTab()){
    // ：导出只算当前可见的选中项（幽灵选中项导不出去，也不该计入条数）
    const ids = visibleSelectedIds();
    await exportPayload(kind, { ids }, ids.length ? ('选中 ' + ids.length + ' 条') : '全部');
    return;
  }
  // 历史批次 tab：界面手里这批是**摘要**（头与正文在历史库里，列表不下发）。
  // 直接导出列表摘要会丢失请求头与正文，导致 HAR 文件不完整，
  // 所以只送 id + batchId，让内核回历史库逐条取完整件。
  const rows = activeFlows() || [];
  if(!rows.length){ toast('这个历史批次里没有可导出的会话'); return; }
  // ：同上，只算可见的选中项
  const _visSel = new Set(visibleSelectedIds());
  const picked = _visSel.size
    ? rows.filter(f => _visSel.has(f.id))
    : rows;
  const ids = picked.map(f => String(f.id || '')).filter(id => id && id.indexOf('url:') !== 0);
  if(!ids.length){ toast('选中的会话没有可导出的完整数据'); return; }
  const bid = currentBatchId();
  const payload = (bid && !isFavTabId(bid)) ? { batchId: bid, ids } : { ids };
  const tip = (picked.length === rows.length) ? ('本批 ' + ids.length + ' 条')
                                             : ('选中 ' + ids.length + ' 条');
  await exportPayload(kind, payload, tip);
}

// exportPayload：把一份导出请求发给内核，并把返回的文档存成文件。
// 抽出来是为了让「菜单栏导出」与「Tab 右键 → 保存全部」共用同一条实现（否则两处会慢慢分叉）。
async function exportPayload(kind, payload, tip){
  try{
    const res = await coreFetch(CORE + '/api/export/' + kind, {
      method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(payload),
    });
    if(!res.ok){ toast('导出失败：内核返回 ' + res.status); return; }
    const text = await res.text();
    // 条数从返回的文档里数 —— 内核按 id 取不到的会话会被跳过，条数可能少于所选
    let n = 0;
    try{
      const doc = JSON.parse(text);
      n = (kind === 'har') ? (((doc.log || {}).entries) || []).length : ((doc.flows) || []).length;
    }catch(e){}
    const blob = new Blob([text], {type:'application/json'});
    qingDownload('qing-' + Date.now() + (kind === 'har' ? '.har' : '.flow'), blob);
    toast('已导出 ' + n + ' 条会话（' + tip + '）');
  }catch(e){ toast('导出失败：' + coreErrText(e)); }
}

// 见 SPEC/ref §10
// 「保存全部」= 把**被右键那个 tab** 的全部会话导出成 HAR —— 与菜单栏「导出 HAR」的区别是
// 后者只认「当前正在看的 tab + 选中项」，这里按 tab 认人（右键哪个就导哪个）。
function openTabMenu(key, x, y){
  const m = $('#tabMenu'); if(!m) return;
  const isBatch = String(key).indexOf('batch:') === 0;
  const n = isBatch ? tabFlowCount(key) : listedCount();
  const cap = { coreOnline: !!state.coreOnline, batch: isBatch };
  // ：① 内核离线 -> 导出置灰 + 原因；② 批次 tab 下不渲染「清除」
  // （原先会清掉调试会话并强制切回 —— 数据丢失风险，用户定板一并修）。
  const items = [
    { label:'保存全部（导出 HAR，' + n + ' 条）', attr:{'data-tabact':'saveall'}, always:true,
      env:c=>c.coreOnline, why:'内核未连接，无法导出' },
    { label:'清除', attr:{'data-tabact':'clear'}, when:c=>!c.batch, env:c=>c.coreOnline, why:'内核未连接，无法清除' },
  ];
  const out = menuRender(items, cap, { cls:'item' });
  if(!out.any){ hideTabMenu(); return; }
  let _tabMenuHtml = out.html;
  if(isBatch && isFileTabId(String(key).slice(6))){
    const _mi = menuRender([{ label:'合并 HAR…', attr:{'data-tabact':'merge'}, always:true, env:c=>c.coreOnline, why:'内核未连接，无法导出' }], cap, { cls:'item' });
    if(_mi.html) _tabMenuHtml += MENU_SEP + _mi.html;
  }
  m.innerHTML = _tabMenuHtml;
  m.dataset.key = key;
  ctxPlace(m, x, y, 8);
  m.classList.add('show');
  m.querySelectorAll('[data-tabact]').forEach(it => {
    it.onclick = () => {
      if(it.classList.contains('disabled')){ if(it.dataset.why) toast(it.dataset.why); return; }
      const a = it.dataset.tabact; hideTabMenu(); if(a === 'clear') doClearFlows(); else if(a === 'merge') openMergeHarDlg(m.dataset.key); else exportTabHar(m.dataset.key);
    };
  });
}
function hideTabMenu(){ const m = $('#tabMenu'); if(m) m.classList.remove('show'); }

// ---------- 合并 HAR（只针对文件标签） ----------
// 先按标签栏顺序读每个标签的全部 entries，再生成一个 HAR 另存；不受当前筛选影响。
let _mergeHarBusy = false;
let _mergeHarCounts = {};

function mergeHarStamp(){
  const d = new Date(), p = n => String(n).padStart(2, '0');
  return d.getFullYear() + p(d.getMonth() + 1) + p(d.getDate()) + '-'
    + p(d.getHours()) + p(d.getMinutes()) + p(d.getSeconds());
}
function mergeHarCandidates(){
  const out = [];
  (state.openTabs || []).forEach(id => {
    if(!isFileTabId(id)) return;
    const t = fileTabById(id);
    if(!t) return;
    const loaded = Array.isArray(t.flows);
    const count = loaded ? t.flows.length : (Number(t.count) || 0);
    out.push({ id, name: t.name || t.path || id, path: t.path || '', count, known: loaded || count > 0 });
  });
  return out;
}
function mergeHarChecked(){
  return Array.from(document.querySelectorAll('#mergeHarList input[type=checkbox]:checked'))
    .map(el => el.dataset.mid);
}
function updateMergeHarState(){
  const boxes = Array.from(document.querySelectorAll('#mergeHarList input[type=checkbox]'));
  const on = boxes.filter(b => b.checked);
  const all = document.getElementById('mergeHarAll');
  if(all){
    all.checked = boxes.length > 0 && on.length === boxes.length;
    all.indeterminate = on.length > 0 && on.length < boxes.length;
  }
  const ok = document.getElementById('mergeHarOk');
  if(ok && !_mergeHarBusy){
    if(typeof setBtnDisabled === 'function') setBtnDisabled(ok, on.length === 0, on.length === 0 ? '请先至少勾选一个要合并的文件' : '');
    else ok.disabled = on.length === 0;
  }
  const hint = document.getElementById('mergeHarHint');
  if(hint){
    let unknown = 0;
    const total = on.reduce((n, b) => {
      const v = _mergeHarCounts[b.dataset.mid];
      if(v == null){ unknown++; return n; }
      return n + v;
    }, 0);
    hint.textContent = on.length
      ? ('已选 ' + on.length + ' 个文件 · ' + (unknown ? '条数读取中…' : total + ' 条'))
      : '请至少选择一个文件';
  }
}
// 旧版清单可能没存条数：只在弹窗开着时按顺序补读，读到就立刻刷新那一行。
function mergeHarFillCounts(cands){
  (async function(){
    for(const c of cands){
      if(c.known) continue;
      const dlg = $('#mergeHarDlg');
      if(!dlg || !dlg.classList.contains('show')) return;
      const t = await ensureFileTabLoaded(c.id);
      if(!t) continue;
      const n = tabFlowCount('batch:' + c.id);
      if(t._loadErr) delete _mergeHarCounts[c.id]; else _mergeHarCounts[c.id] = n;
      const rows = Array.from(document.querySelectorAll('#mergeHarList .merge-har-row'));
      const row = rows.find(r => r.dataset.mid === c.id);
      if(row){
        const el = row.querySelector('.merge-har-count');
        if(el) el.textContent = t._loadErr ? '读取失败' : (n + ' 条');
      }
      updateMergeHarState();
    }
  })();
}
function openMergeHarDlg(key){
  const dlg = $('#mergeHarDlg'), ovl = $('#mergeHarOverlay'), list = $('#mergeHarList');
  if(!dlg || !ovl || !list) return;
  const cands = mergeHarCandidates();
  if(!cands.length){ toast('没有可合并的文件标签'); return; }
  const curId = String(key || '').indexOf('batch:') === 0 ? String(key).slice(6) : '';
  _mergeHarCounts = {};
  list.innerHTML = cands.map(c => {
    if(c.known) _mergeHarCounts[c.id] = c.count;
    const tip = c.path ? ' data-tip="' + esc(c.path) + '" data-tip-always="1"' : '';
    return '<label class="merge-har-row" data-mid="' + esc(c.id) + '">'
      + '<input type="checkbox" data-mid="' + esc(c.id) + '"' + (c.id === curId ? ' checked' : '') + '>'
      + '<span class="merge-har-name"' + tip + '>' + esc(c.name) + '</span>'
      + '<span class="merge-har-count">' + (c.known ? c.count + ' 条' : '读取中…') + '</span>'
      + '</label>';
  }).join('');
  const all = document.getElementById('mergeHarAll');
  if(all) all.onchange = () => {
    list.querySelectorAll('input[type=checkbox]').forEach(b => { b.checked = all.checked; });
    updateMergeHarState();
  };
  list.onchange = updateMergeHarState;
  const cancel = document.getElementById('mergeHarCancel');
  const ok = document.getElementById('mergeHarOk');
  if(cancel) cancel.onclick = closeMergeHarDlg;
  if(ok) ok.onclick = mergeHarRun;
  ovl.onclick = closeMergeHarDlg;
  if(!window.__mergeHarKeysBound){
    window.__mergeHarKeysBound = true;
    if(window.LAYER && LAYER.regEsc){
      LAYER.regEsc({
        id: 'mergeHarDlg',
        priority: 95,
        isOpen: function(){
          const d = document.getElementById('mergeHarDlg');
          return !!(d && d.classList.contains('show'));
        },
        onEscape: function(){ closeMergeHarDlg(); }
      });
    }
    document.addEventListener('keydown', function(e){
      const d = document.getElementById('mergeHarDlg');
      if(!d || !d.classList.contains('show')) return;
      if((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && String(e.key || '').toLowerCase() === 's'){
        e.preventDefault(); e.stopImmediatePropagation();
      }
    }, true);
  }
  _mergeHarBusy = false;
  if(ok){ ok.disabled = false; ok.textContent = '合并'; }
  dlg.classList.add('show');
  ovl.classList.add('show');
  updateMergeHarState();
  try{ if(typeof LAYER !== 'undefined' && LAYER && typeof LAYER.sync === 'function') LAYER.sync(); }catch(e){}
  mergeHarFillCounts(cands);
  setTimeout(() => {
    const first = list.querySelector('input:checked') || list.querySelector('input');
    if(first){ try{ first.focus(); }catch(e){} }
  }, 0);
}
function hideMergeHarDlg(){
  const dlg = $('#mergeHarDlg'), ovl = $('#mergeHarOverlay');
  if(dlg) dlg.classList.remove('show');
  if(ovl) ovl.classList.remove('show');
}
function closeMergeHarDlg(){
  if(_mergeHarBusy) return;
  hideMergeHarDlg();
}
async function mergeHarRun(){
  if(_mergeHarBusy) return;
  const ids = mergeHarChecked();
  if(!ids.length){ toast('请至少选择一个文件'); return; }
  const byId = {};
  mergeHarCandidates().forEach(c => { byId[c.id] = c; });
  const ok = document.getElementById('mergeHarOk');
  const hint = document.getElementById('mergeHarHint');
  const oldText = ok ? ok.textContent : '';
  _mergeHarBusy = true;
  if(ok){ ok.disabled = true; ok.textContent = '合并中…'; }
  if(hint) hint.textContent = '正在读取 ' + ids.length + ' 个文件…';
  try{
    const docs = [];
    for(const id of ids){
      const c = byId[id] || { name: id };
      const t = await ensureFileTabLoaded(id);
      if(!t) throw new Error('「' + c.name + '」不存在');
      if(t._loadErr) throw new Error('「' + c.name + '」' + t._loadErr);
      if(t._missing) throw new Error('「' + c.name + '」文件已不存在');
      if(!Array.isArray(t.flows) || !t.flows.length) throw new Error('「' + c.name + '」没有可导出的会话');
      const res = await fetch(CORE + '/api/export/har', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ batchId:id, ids:[] }),
      });
      if(!res.ok) throw new Error('「' + c.name + '」导出失败（HTTP ' + res.status + '）');
      let doc = null;
      try{ doc = await res.json(); }catch(e){ doc = null; }
      const rows = (doc && doc.log && Array.isArray(doc.log.entries)) ? doc.log.entries : [];
      if(!rows.length) throw new Error('「' + c.name + '」没有可导出的会话');
      docs.push(doc);
    }
    const entries = [];
    docs.forEach(doc => {
      const rows = doc.log.entries;
      for(let i = 0; i < rows.length; i++) entries.push(rows[i]);
    });
    const head = docs[0].log;
    const merged = { log: {
      version: head.version || '1.2',
      creator: head.creator || { name:'qing', version:'1.0.0' },
      entries: entries,
    } };
    const blob = new Blob([JSON.stringify(merged)], { type:'application/json' });
    const st = await qingSaveFile('qing-merge-' + mergeHarStamp() + '.har', blob);
    if(st === 'ok'){
      _mergeHarBusy = false;
      hideMergeHarDlg();
      toast('已合并 ' + entries.length + ' 条会话（' + ids.length + ' 个文件）');
    } else if(st === 'unsupported'){
      toast('仅桌面版支持导出');
    }
  }catch(e){
    toast((e && e.message) || '合并失败');
  }finally{
    _mergeHarBusy = false;
    if(ok){ ok.disabled = false; ok.textContent = oldText || '合并'; }
    updateMergeHarState();
  }
}
// ==================== 历史记录：星标 / 右键菜单 / 确认弹窗====================
// 历史批次右键菜单项：导出 / 重命名 / 添加星标 / 分隔 / 删除。
// 星标 = 用户标记，**豁免全部自动淘汰**（到期清理 / 512MB 磁盘预算；批次容量已不设上限）。
const HIST_STAR_FILL = qSvg('ui_star_fill', '');
const HIST_STAR_LINE = qSvg('ic_tab_favorite', '');

function histFindBatch(id){ return (histState.batches || []).find(b => b.id === id) || null; }
function histBatchName(b){ return String((b && b.name) || '').trim() || fmtBatchLabel(b); }

function histToggleStar(id){
  const b = histFindBatch(id); if(!b) return;
  b.star = !b.star;
  renderHistory();
  histPost('/batch/' + encodeURIComponent(id) + '/star', { star: !!b.star }).then(()=>{
    toast(b.star ? '已添加星标（不会被自动清理）' : '已移除星标');
  }).catch(()=>{ toast('星标保存失败'); });
}

// ---------- 右键菜单 ----------
function openHistMenu(bid, x, y){
  const m = $('#histMenu'); const b = histFindBatch(bid);
  if(!m || !b) return;
  const cap = { coreOnline: !!state.coreOnline };
  const items = [
    { label:'导出', attr:{'data-hact':'export'}, always:true, env:c=>c.coreOnline, why:'内核未连接，无法导出' },
    { sep:true },
    { label:'重命名', attr:{'data-hact':'rename'}, always:true },
    { label: b.star ? '移除星标' : '添加星标', attr:{'data-hact':'star'}, always:true },
    { sep:true },
    { label:'删除', attr:{'data-hact':'del'}, always:true },
  ];
  const out = menuRender(items, cap, { cls:'item' });
  if(!out.any){ hideHistMenu(); return; }
  m.innerHTML = out.html;
  m.dataset.bid = bid;
  m.classList.add('show');
  ctxPlace(m, x, y, 8);
  m.querySelectorAll('[data-hact]').forEach(el => el.addEventListener('click', (e)=>{
    e.stopPropagation();
    if(el.classList.contains('disabled')){ if(el.dataset.why) toast(el.dataset.why); return; }
    histMenuAct(el.dataset.hact, m.dataset.bid);
  }));
}
function hideHistMenu(){ const m = $('#histMenu'); if(m) m.classList.remove('show'); }
async function histMenuAct(act, bid){
  hideHistMenu();
  if(!histFindBatch(bid)) return;
  if(act === 'export'){ exportTabHar('batch:' + bid); return; }
  if(act === 'star'){ histToggleStar(bid); return; }
  if(act === 'rename'){ await histRename(bid); return; }
  if(act === 'del'){ await histDeleteOne(bid); return; }
}

// ---------- 缓存时间菜单（3/7/30天/永远）----------
function openHistRetMenu(x, y){
  const m = $('#histRetMenu'); if(!m) return;
  const cur = histRetentionDays();
  const opts = [[3,'3天'],[7,'7天'],[30,'30天'],[0,'永远']];
  const out = menuRender(opts.map(([v,label]) => ({
    label: label, tick: v === cur ? '✓' : '', attr: { 'data-hret': v }, always: true,
  })), {}, { cls:'item' });
  m.innerHTML = out.html;
  m.classList.add('show');
  // ：定位统一走 ctxPlace（原先写死 200 / 170 估算）
  ctxPlace(m, x, y, 8);
  m.querySelectorAll('[data-hret]').forEach(el => el.addEventListener('click', (e)=>{
    e.stopPropagation();
    hideHistRetMenu();
    const parsed = parseInt(el.dataset.hret, 10); const days = isNaN(parsed) ? 3 : parsed;
    try{ localStorage.setItem(HIST_RETAIN_KEY, String(days)); }catch(err){}
    try{ localStorage.setItem(SYNC_KEY, String(Date.now())); }catch(err){}
    histPost('/config', { retentionDays: days }).catch(()=>{});
    const removed = purgeExpiredBatches(days);
    if(removed > 0){
      renderHistory();
      if(typeof renderListTabs === 'function') renderListTabs();
      toast('已清理 ' + removed + ' 个历史批次');
    } else {
      toast('历史缓存时间：' + (days > 0 ? (days + '天') : '永远'));
    }
  }));
}
function hideHistRetMenu(){ const m = $('#histRetMenu'); if(m) m.classList.remove('show'); }
