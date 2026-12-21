// ============================================================
// 顶部菜单栏（需求8）：文件 / 工具 / 视图 / 调试 / 代理 / 证书 / 帮助
// 每个菜单项点击后弹出下拉，条目复用页面已有能力；点击空白关闭。
// ============================================================
// 工具菜单 7 个二级的算法清单（SPEC §1.2）。
// 内置常用编码、摘要（Hash/HMAC）与格式化开发工具。
// ⚠ 必须定义在 MENU_DEFS **之前**：MENU_DEFS 是脚本加载时立即求值的对象字面量，
// 后置 const 会撞 TDZ（ReferenceError），整份菜单脚本会直接挂掉。
const CODEC_SUB = {
  decode: [
    { id:'base64', t:'Base64' }, { id:'url', t:'URL' }, { id:'hex', t:'Hex' },
    { id:'html', get t(){ return t('codec.html_entity'); } }, { id:'unicode', get t(){ return t('codec.unicode_esc'); } },
    { id:'jwt', t:'JWT' }, { id:'qrcode', get t(){ return t('codec.qrcode'); } },
  ],
  encode: [
    { id:'base64', t:'Base64' }, { id:'url', t:'URL' }, { id:'hex', t:'Hex' },
    { id:'html', get t(){ return t('codec.html_entity'); } }, { id:'unicode', get t(){ return t('codec.unicode_esc'); } },
  ],
  hash: [
    { id:'md5', t:'MD5' }, { id:'sha1', t:'SHA-1' }, { id:'sha224', t:'SHA-224' },
    { id:'sha256', t:'SHA-256' }, { id:'sha384', t:'SHA-384' }, { id:'sha512', t:'SHA-512' },
    { id:'sha512_224', t:'SHA-512/224' }, { id:'sha512_256', t:'SHA-512/256' },
  ],
  hmac: [
    { id:'md5', t:'MD5' }, { id:'sha1', t:'SHA-1' }, { id:'sha224', t:'SHA-224' },
    { id:'sha256', t:'SHA-256' }, { id:'sha384', t:'SHA-384' }, { id:'sha512', t:'SHA-512' },
    { id:'sha512_224', t:'SHA-512/224' }, { id:'sha512_256', t:'SHA-512/256' },
  ],
  // （复核 P1#8）：RSA 暂时不摆。它不是「实现一下」那么简单 ——
  // 加解密必须有密钥对，而密钥从哪来（内置 qing 根 CA？用户粘贴 PEM？）
  // 是产品决策，没定之前摆上去就是假开关。等定了再与密钥管理一起做。
  encrypt: [ { id:'aes', t:'AES' }, { id:'des', t:'DES' }, { id:'3des', t:'3DES' } ],
  decrypt: [ { id:'aes', t:'AES' }, { id:'des', t:'DES' }, { id:'3des', t:'3DES' } ],
  view: [
    { id:'json_fmt', get t(){ return t('codec.json_fmt'); } }, { id:'json_esc', get t(){ return t('codec.json_esc'); } },
    { id:'json_unesc', get t(){ return t('codec.json_unesc'); } }, { id:'xml_fmt', get t(){ return t('codec.xml_fmt'); } },
    { id:'url_params', get t(){ return t('codec.url_params'); } }, { id:'ts', get t(){ return t('codec.timestamp'); } },
  ],
};

const MENU_DEFS = {
  // 顶栏菜单定义表。
  // 三条硬规则：
  // ① 条目/层级/快捷键以录屏取证为准；qing 独有的旧项按用户定板「只从菜单删除、能力保留」，
  // 落点见 SPEC §5（右键菜单 / 设置 / 拖文件 / 快捷键），不在这里出现。
  // ② 缺底层能力的项一律 disabled:true + why（点了弹原因，不用 pointer-events:none）。
  // ③ 动态规则二级用 subSource（异步返回 [{id,t,on,dis}]），见 renderSub 的扩展。
  file: { get label(){ return t('menu.file'); }, items:[
    { scId:'file.newHttp', get t(){ return t('menu.file.new_http'); }, k:'Ctrl+T', act:()=>openNewRequest('http') },
    { scId:'file.newRaw', get t(){ return t('menu.file.new_raw'); }, act:()=>openNewRequest('raw') },
    { scId:'file.newWs', get t(){ return t('menu.file.new_ws'); }, k:'Shift+Ctrl+T', act:()=>openNewRequest('ws') },
    { sep:true },
    { scId:'file.open', get t(){ return t('menu.file.open'); }, k:'Ctrl+O', act:()=>openFileDialog() },
    { get t(){ return t('menu.file.open_recent'); }, subSource:()=>recentFileItems(), onSub:(id)=>openRecentFile(id) },
    { scId:'file.openClipboard', get t(){ return t('menu.file.open_clip'); }, k:'Shift+Ctrl+O', act:()=>openFromClipboard() },
    { sep:true },
    { scId:'file.closeTab', get t(){ return t('menu.file.close_tab'); }, k:'Ctrl+W', act:()=>closeCurrentTab() },
    { scId:'file.closeAllTabs', get t(){ return t('menu.file.close_all_tabs'); }, k:'Shift+Ctrl+W', act:()=>closeAllTabs() },
    { sep:true },
    { id:'file_quit', scId:'app.quit', get t(){ return t('menu.file.quit'); }, act:()=>{ if(typeof window.winClose !== 'function'){ toast(t('menu.file.quit_manual')); return; } try{ window.winClose(); }catch(e){ toast(t('menu.file.quit_fail', { msg: (e.message || e) })); } } },
  ]},
  tools: { get label(){ return t('menu.tools'); }, items:[
    { scId:'tools.palette', get t(){ return t('menu.tools.cmd_palette'); }, k:'Shift+Ctrl+P', act:()=>openCommandPalette() },
    { sep:true },
    { scId:'tools.terminal', get t(){ return t('menu.tools.terminal'); }, k:'Alt+T', act:()=>openToolWindow('terminal') },
    { scId:'tools.scriptEnv', get t(){ return t('menu.tools.script_env'); }, act:()=>openScriptEnvDialog() },
    { scId:'tools.mcp', t:'MCP', act:()=>openMcpWin() },
    { scId:'tools.curlOpt', get t(){ return t('menu.tools.curl_opt'); }, act:()=>openToolWindow('curlopt') },
    { sep:true },
    { scId:'tools.grpc', t:'gRPC', act:()=>openToolWindow('grpc') },
    { scId:'tools.protobuf', t:'Protobuf', act:()=>openToolWindow('protobuf') },
    { sep:true },
    { scId:'tools.tokens', get t(){ return t('menu.tools.token'); }, act:()=>{ if(typeof window.openAISettingsModal==='function') window.openAISettingsModal('mcp'); else toast(t('menu.tools.token_unsupported')); } },
    { sep:true },
    { get t(){ return t('menu.tools.decode'); }, get alias(){ return t('menu.tools.decode'); }, sub:CODEC_SUB.decode, onSub:(id)=>openCodec('decode', id) },
    { get t(){ return t('menu.tools.encode'); }, get alias(){ return t('menu.tools.encode'); }, sub:CODEC_SUB.encode, onSub:(id)=>openCodec('encode', id) },
    { t:'Hash', get alias(){ return 'Hash'; }, sub:CODEC_SUB.hash, onSub:(id)=>openCodec('hash', id) },
    { t:'HMAC', get alias(){ return 'HMAC'; }, sub:CODEC_SUB.hmac, onSub:(id)=>openCodec('hmac', id) },
    { get t(){ return t('menu.tools.encrypt'); }, get alias(){ return t('menu.tools.encrypt'); }, sub:CODEC_SUB.encrypt, onSub:(id)=>openCodec('encrypt', id) },
    { get t(){ return t('menu.tools.decrypt'); }, get alias(){ return t('menu.tools.decrypt'); }, sub:CODEC_SUB.decrypt, onSub:(id)=>openCodec('decrypt', id) },
    { get t(){ return t('menu.tools.view'); }, get alias(){ return t('menu.tools.view'); }, sub:CODEC_SUB.view, onSub:(id)=>openCodec('view', id) },
    { sep:true },
    { scId:'tools.timestamp', get t(){ return t('menu.tools.ts'); }, act:()=>openToolWindow('devtools', 'ts') },
    { scId:'tools.uuid', t:'UUID', act:()=>openToolWindow('devtools', 'uuid') },
    { scId:'tools.regex', get t(){ return t('menu.tools.regex'); }, act:()=>openToolWindow('devtools', 'regex') },
    { scId:'tools.qrcode', get t(){ return t('menu.tools.qr'); }, act:()=>openQRWindow() },
    { scId:'tools.ipquery', get t(){ return t('menu.tools.ipquery'); }, act:()=>openToolWindow('ipquery') },
  ]},
  view: { get label(){ return t('menu.view'); }, items:[
    { scId:'view.workbench', get t(){ return t('menu.view.workbench'); }, k:'F1', act:()=>switchToolRail('workbench') },
    { scId:'view.collections', get t(){ return t('menu.view.collections'); }, k:'F2', act:()=>toggleCollectionsPane() },
    { scId:'view.envs', get t(){ return t('menu.view.envs'); }, k:'F3', act:()=>toggleEnvsPane() },
    { scId:'view.history', get t(){ return t('menu.view.history'); }, k:'F4', act:()=>toggleHistoryPane() },
    { scId:'view.devices', get t(){ return t('menu.view.devices'); }, k:'F5', disabled:true, get why(){ return t('menu.view.devices_why'); } },
    { scId:'view.toolbox', get t(){ return t('menu.view.toolbox'); }, k:'F6', act:()=>openToolWindow('codec') },
    { sep:true },
    // 文案随侧栏状态变化并真正展开/收起
    { scId:'view.sidebar', get t(){ return t(sideBarOpenName() ? 'menu.view.collapse_sidebar' : 'menu.view.expand_sidebar'); },
      k:'Shift+Ctrl+[', act:()=>toggleSideBar() },
    { scId:'view.layout', get t(){ return t(state.layout === 'horizontal' ? 'menu.view.layout_v' : 'menu.view.layout_h'); },
      k:'Shift+Ctrl+]', act:()=>applyLayout(state.layout === 'horizontal' ? 'vertical' : 'horizontal', true) },
    { scId:'view.zen', get t(){ return t('menu.view.zen'); }, k:'F11', tick:()=>!!(typeof zenOn !== 'undefined' && zenOn), act:()=>toggleZenMode() },
    { sep:true },
    { scId:'view.quickbar', get t(){ return t('menu.view.quickbar'); }, act:()=>{ if(typeof openQuickBarDlg==='function') openQuickBarDlg(); } },
    { scId:'view.shortcuts', get t(){ return t('menu.view.shortcuts'); }, act:()=>{ if(typeof openShortcutDrawer==='function') openShortcutDrawer(); } },
    { sep:true },
    { scId:'view.zoomIn', get t(){ return t('menu.view.zoom_in'); }, k:'Ctrl+=', act:()=>zoomStep(1) },
    { scId:'view.zoomOut', get t(){ return t('menu.view.zoom_out'); }, k:'Ctrl+-', act:()=>zoomStep(-1) },
    { scId:'view.zoomReset', get t(){ return t('menu.view.zoom_reset'); }, k:'Ctrl+0', act:()=>zoomReset() },
  ]},
  debug: { get label(){ return t('menu.debug'); }, items:[
    // ：原来 act 直接用 menuCfg.capturing 取反，
    // 但该值在首次点开菜单前可能是 undefined ⇒ !undefined = true ⇒ 永远只能「开始」，
    // 抓包中再点也不会暂停。改成**点的时候现取**（/api/proxy/config），拿不到才退回缓存。
    { scId:'debug.capture', get t(){ return t('menu.debug.run'); }, k:'Ctrl+G', tick:()=>!!menuCfg().capturing, keepOpen:true,
      act:()=>toggleCapturingFresh() },
    { scId:'debug.sslWin', get t(){ return t('menu.debug.ssl'); }, k:'Ctrl+Alt+P', act:()=>openSSLWindowIfSupported() },
    { sep:true },
    { get t(){ return ruleSubTitle('mirror'); }, dot:()=>ruleEngineEnabled('mirror'), subSource:()=>ruleSubItems('mirror'), onSub:(id)=>ruleSubAction('mirror', id) },
    { get t(){ return ruleSubTitle('gateway'); }, dot:()=>ruleEngineEnabled('gateway'), subSource:()=>ruleSubItems('gateway'), onSub:(id)=>ruleSubAction('gateway', id) },
    { get t(){ return ruleSubTitle('rewrite'); }, dot:()=>ruleEngineEnabled('rewrite'), subSource:()=>ruleSubItems('rewrite'), onSub:(id)=>ruleSubAction('rewrite', id) },
    { get t(){ return ruleSubTitle('breakpoint'); }, dot:()=>ruleEngineEnabled('breakpoint'), subSource:()=>ruleSubItems('breakpoint'), onSub:(id)=>ruleSubAction('breakpoint', id) },
    { get t(){ return ruleSubTitle('script'); }, dot:()=>ruleEngineEnabled('script'), subSource:()=>ruleSubItems('script'), onSub:(id)=>ruleSubAction('script', id) },
    { sep:true },
    { get t(){ return ruleSubTitle('reverseproxy'); }, dot:()=>ruleEngineEnabled('reverseproxy'), subSource:()=>ruleSubItems('reverseproxy'), onSub:(id)=>ruleSubAction('reverseproxy', id) },
    { get t(){ return t('menu.debug.access_ctrl'); }, subSource:()=>accessControlItems(), onSub:(id)=>accessControlAction(id) },
    { get t(){ return ruleSubTitle('throttle'); }, dot:()=>ruleEngineEnabled('throttle'), subSource:()=>ruleSubItems('throttle'), onSub:(id)=>ruleSubAction('throttle', id) },
    { get t(){ return ruleSubTitle('hosts'); }, dot:()=>ruleEngineEnabled('hosts'), subSource:()=>ruleSubItems('hosts'), onSub:(id)=>ruleSubAction('hosts', id) },
    // （复核 P1#10）：SPEC §1.4 #11 与 §9.2 定板是**置灰**，
    // 不做成可点二级（可点会让人以为能用）。
    { get t(){ return t('menu.debug.report_srv'); }, disabled:true, get why(){ return t('menu.debug.report_srv_why'); } },
    { sep:true },
    { get t(){ return t('menu.view.devices'); }, subSource:()=>deviceSubItems(), onSub:(id)=>deviceSubAction(id) },
    { get t(){ return t('menu.debug.dns_cache'); }, disabled:true, get why(){ return t('menu.debug.dns_cache_why'); } },
    { scId:'debug.turbo', get t(){ return t('menu.debug.turbo'); }, k:'F9', tick:()=>capturePerf === 'low', keepOpen:true, act:()=>toggleTurboMode() },
    { scId:'debug.incognito', get t(){ return t('menu.debug.incognito'); }, k:'F10', tick:()=>!!menuCfg().incognito, keepOpen:true, act:()=>toggleIncognito() },
  ]},
  proxy: { get label(){ return t('menu.proxy'); }, items:[
    { scId:'proxy.sysproxy', get t(){ return t('menu.proxy.system'); }, k:'F12', tick:()=>!!sysProxyOn, act:()=>setSystemProxy(!sysProxyOn) },
    { scId:'proxy.autoDebug', get t(){ return t('menu.proxy.auto_enable'); }, tick:()=>!!menuCfg().autoDebug, act:()=>toggleAutoDebug() },
    { sep:true },
    { scId:'proxy.port', get t(){ return t('menu.proxy.edit_port'); }, act:()=>openPortEditor() },
    { sep:true },
    { get t(){ return t('menu.proxy.web'); }, tick:()=>menuCfg().proxyType !== 'socks5', act:()=>setProxyType('http') },
    { get t(){ return t('menu.proxy.socks'); }, tick:()=>menuCfg().proxyType === 'socks5', act:()=>setProxyType('socks5') },
    { sep:true },
    { id:'proxy_rules', get t(){ return t('menu.proxy.rules'); }, sub:[
        { id:'r1', t:'ip:port' },
        { id:'r2', t:'http=http://ip:port;https=http://ip:port' },
        { id:'r3', t:'http=ip:port;https=ip:port' },
      ], subActive:()=>'r' + (menuCfg().sysProxyRule || 1),
      onSub:(id)=>proxyRuleAction(id) },
    { get t(){ return t('menu.proxy.loopback'); }, tick:()=>menuCfg().sysProxyLoopback !== false, act:()=>toggleSysProxyLoopback() },
    { sep:true },
    { get t(){ return t('menu.proxy.upstream'); }, subSource:()=>upstreamProxyItems(), onSub:(id)=>upstreamProxyAction(id) },
  ]},
  cert: { get label(){ return t('menu.cert'); }, items:[
    // （用户验收 #3 / 定板）：原来「查看CA证书」和「管理CA证书」
    // 都调 openCertDrawer，是同一个入口的两个名字。合并成一项「管理CA证书」，
    // 位置放到「安装」分组之前（先管理再看/装，符合从总到分的顺序）。
    { scId:'cert.manage', get t(){ return t('menu.cert.manage'); }, act:()=>openCertDrawer() },
    { sep:true },
    { id:'cert_local', get t(){ return t('menu.cert.install_local'); }, act:()=>installCertLocal() },
    { id:'cert_android', get t(){ return t('menu.cert.install_android'); }, act:()=>installCertAndroid() },
    { id:'cert_ios', get t(){ return t('menu.cert.install_ios'); }, act:()=>installCertIOS() },
    { id:'cert_ff', get t(){ return t('menu.cert.install_firefox'); }, act:()=>installCertFirefox() },
    { id:'cert_java', get t(){ return t('menu.cert.install_java'); }, act:()=>installCertJavaVM() },
    { sep:true },
    { id:'cert_export', get t(){ return t('menu.cert.export'); }, sub:[
        { id:'mobileconfig', get t(){ return t('menu.cert.exp_mobileconfig'); } },
        { id:'crt', get t(){ return t('menu.cert.exp_crt'); } },
        { id:'pem', get t(){ return t('menu.cert.exp_pem'); } },
        { id:'zero', get t(){ return t('menu.cert.exp_zero'); } },
        { sep:true },
        { id:'p12', get t(){ return t('menu.cert.exp_p12'); } },
      ], onSub:(id)=>exportCACert(id) },
    { sep:true },
    { get t(){ return t('menu.cert.ssl'); }, act:()=>openSSLWindowIfSupported() },
  ]},
  help: { get label(){ return t('menu.help'); }, items:[
    { scId:'view.shortcuts', get t(){ return t('menu.help.shortcuts'); }, act:()=>{ if(typeof openShortcutDrawer==='function') openShortcutDrawer(); } },
    { id:'help_docs', get t(){ return t('menu.help.docs'); }, disabled:true, get why(){ return t('help.docs_checking'); }, act:()=>openDocsFolder() },
    { scId:'help.feedback', get t(){ return t('menu.help.feedback'); }, act:()=>openFeedbackPage() },
    { sep:true },
    { scId:'help.about', get t(){ return t('menu.help.about'); }, act:()=>openAboutDialog() },
    { scId:'help.update', get t(){ return t('menu.help.check_update'); }, act:()=>openUpdateCheckDialog() },
  ]},
};

function ensureRulesDrawerOpen(){ openRewriteWindowIfSupported(); }
function openRulesDrawer(){ ensureRulesDrawerOpen(); }

// ============================================================
// 菜单辅助
//
// 这一整块是 MENU_DEFS 里各项 act / subSource 的实现。
// 为什么集中在这里：菜单条目一多，若把每个动作散落到各自模块，
// 以后改菜单就得满文件找；集中成一块便于对照 SPEC 逐条核。
//
// 三条纪律：
// ① 一律**复用既有能力**（openXxxWindow / setXxx / doXxx），不新写第二套；
// ② 缺底层能力的项在 MENU_DEFS 里就 disabled + why，这里不出现「假实现」；
// ③ 所有窗口打开都先判 typeof window.openXxxWindow === 'function'，
// 内核/浏览器模式下给明确 toast，不静默失败。
// ============================================================

// ---------- 独立工具窗（terminal / codec / devtools / ipquery / curlopt / reverseproxy）----------
// 桌面壳 Bind 的函数名 → 路由。新增窗口时同步改 core/cmd/desktop/main.go 与 shellapi.Specs。
const TOOL_WIN_BIND = {
  terminal:    { fn:'openTerminalWindow',     route:'/terminal',     get title(){ return t('win.title.terminalwin'); } },
  codec:       { fn:'openCodecWindow',        route:'/codec',        get title(){ return t('win.title.codecwin'); } },
  devtools:    { fn:'openDevToolsWindow',     route:'/devtools',     get title(){ return t('win.title.devtoolswin'); } },
  ipquery:     { fn:'openIPQueryWindow',      route:'/ipquery',      get title(){ return t('win.title.ipquerywin'); } },
  curlopt:     { fn:'openCurlOptWindow',      route:'/curlopt',      get title(){ return t('win.title.curloptwin'); } },
  reverseproxy:{ fn:'openReverseProxyWindow', route:'/reverseproxy', get title(){ return t('win.title.reverseproxywin'); } },
  upstream:    { fn:'openUpstreamWindow',     route:'/upstream',     get title(){ return t('win.title.upstreamwin'); } },
  shortcuts:   { fn:'openShortcutsWindow',    route:'/shortcuts',    get title(){ return t('win.title.shortcutswin'); } },
  grpc:        { fn:'openGrpcWindow',         route:'/grpc',         get title(){ return t('win.title.grpcwin'); }, browserFallback:true },
  protobuf:    { fn:'openProtobufWindow',     route:'/protobuf',     get title(){ return t('win.title.protobufwin'); }, browserFallback:true },
};

// openNativeWin 打开 Go 侧裸 Bind 的独立窗口（window.openXxxWindow）。
// 统一做三件事：判存在 / 调 / 失败给明确 toast —— 不要每处重复写。
function openNativeWin(bindName, label){
  const fn = window[bindName];
  if(typeof fn !== 'function'){
    toast(t('win.open_desktop_only', { label: (label || t('win.this_prefix')) }));
    return false;
  }
  try{
    const ok = !!fn();
    if(!ok) toast(t('win.no_standalone'));
    return ok;
  }catch(e){ toast(t('win.open_failed_msg', { label: (label || ''), msg: (e.message || e) })); return false; }
}

// openToolWindow 打开一个工具窗口；tab 用于「一个窗口多个页签」（devtools）。
// 传参走 localStorage 意图（与 qing 现有的 qing.*.add 意图同一套范式），窗口 mount 时消费。
// openCodec 打开「编解码」工具窗并把「操作 + 算法」意图带过去。
// （用户验收 #2）：MENU_DEFS 的 7 个二级都调它，但上一轮只写了
// openToolWindow，这个包装漏了 ⇒ 点任何编解码项都报 openCodec is not defined。
//
// 意图通过 localStorage 交接（与 devtools 的 tab 意图同一套机制）：
// 窗口打开后 initCodecWindow 读 'qing.tool.tab.codec'，格式 'op:algo'。
function openCodec(op, algo){
  const tab = (algo ? (op + ':' + algo) : op);
  return openToolWindow('codec', tab);
}

function openToolWindow(kind, tab){
  const spec = TOOL_WIN_BIND[kind];
  if(!spec){ toast(t('win.unknown_tool', { kind: kind })); return false; }
  if(tab){
    // 追加时间戳确保连续两次选择同一算法也能触发已开子窗的 storage 事件
    try{ localStorage.setItem('qing.tool.tab.' + kind, String(tab) + '@' + Date.now()); }catch(e){}
  }
  const fn = window[spec.fn];
  if(typeof fn !== 'function'){
    if(spec.browserFallback){
      window.open(spec.route, '_blank');
      return true;
    }
    toast(t('win.open_desktop_only', { label: spec.title }));
    return false;
  }
  try{
    const ok = !!fn();
    if(!ok) toast(t('win.no_standalone'));
    return ok;
  }catch(e){ toast(t('win.open_failed_msg', { label: spec.title, msg: (e.message || e) })); return false; }
}

// 跨窗口携带预填意图打开 gRPC 调试客户端 / Protobuf 编解码实验室（桌面原生窗与浏览器标签页通用）。
window.openGrpcWithIntent = function(intent){
  try{
    localStorage.setItem('qing.tool.intent.grpc', JSON.stringify(Object.assign({ ts: Date.now() }, intent || {})));
  }catch(e){}
  return openToolWindow('grpc');
};
window.openProtobufWithIntent = function(intent){
  try{
    localStorage.setItem('qing.tool.intent.protobuf', JSON.stringify(Object.assign({ ts: Date.now() }, intent || {})));
  }catch(e){}
  return openToolWindow('protobuf');
};

// ---------- 文件菜单：新建请求 / 打开 / 最近 ----------

// openNewRequest 复用「编辑并重发」编辑器（rpdOpen），只是初始值不同。
// http：空白 GET
// raw ：左侧给「原始报文」文本区，粘贴整段请求报文后自动拆分
// ws ：URL 必填 ws:// / wss://，隐藏体与响应区
function openNewRequest(mode){
  if(mode === 'ws' && window.QRest && typeof window.QRest.newWsTab === 'function'){ window.QRest.newWsTab(); return; }
  if(window.QRest && typeof window.QRest.newApiTab === 'function'){ window.QRest.newApiTab(mode || 'http'); return; }
  rpdOpenBlank(mode || 'http');
}

// rpdOpenBlank 复用「编辑并重发」编辑器（#rpdDlg），只是不依赖任何已有会话。
// http：空白 GET
// raw ：额外露出「原始报文」输入区（粘贴整段请求报文自动拆分）
// ws ：URL 必须 ws:// / wss://，体与响应区禁用
// 三个入口共用同一套 DOM，避免维护第二个编辑器（与 rpdOpen 的字段完全一致）。
function rpdOpenBlank(mode){
  const dlg = document.getElementById('rpdDlg');
  if(!dlg){ toast(t('req.editor_unavailable')); return; }
  mode = mode || 'http';
  const isRaw = mode === 'raw';
  const isWs = mode === 'ws';

  // 原始报文预填（从剪贴板打开时写过）
  let rawText = '';
  if(isRaw){
    try{ rawText = localStorage.getItem('qing.newreq.raw') || ''; }catch(e){}
    try{ localStorage.removeItem('qing.newreq.raw'); }catch(e){}
  }

  rpdState = { rawB64:'', binary:false, dirty:false, busy:false, blank:true };
  document.getElementById('rpdMethod').value = 'GET';
  document.getElementById('rpdUrl').value = isWs ? 'ws://' : '';
  document.getElementById('rpdHeaders').value = '';
  const bt = document.getElementById('rpdBody');
  bt.value = '';
  bt.disabled = isWs;
  bt.placeholder = t(isWs ? 'req.ws_no_body' : 'req.no_body');
  document.getElementById('rpdBodyHint').textContent = isWs
    ? t('req.body_ws_label')
    : t('req.body_text_label');
  document.getElementById('rpdWarn').textContent = isWs
    ? t('req.ws_note')
    : '';

  // 原始报文区：只在 raw 模式显示（DOM 里没有就临时插一个，避免动 HTML 结构）
  let rawBox = document.getElementById('rpdRawBox');
  if(isRaw){
    if(!rawBox){
      rawBox = document.createElement('div');
      rawBox.id = 'rpdRawBox';
      rawBox.className = 'rpd-row';
      rawBox.innerHTML = '<textarea class="rpd-ta" id="rpdRawText" spellcheck="false" '
        + 'placeholder="' + esc(t('req.raw_ph')) + '"></textarea>';
      const body = dlg.querySelector('.rpd-body');
      if(body) body.insertBefore(rawBox, body.firstChild);
    }
    rawBox.hidden = false;
    const rt = document.getElementById('rpdRawText');
    if(rt){
      rt.value = rawText;
      rt.oninput = ()=> rpdParseRaw(rt.value);
    }
    if(rawText) rpdParseRaw(rawText);
  } else if(rawBox){
    rawBox.hidden = true;
  }

  if(typeof EDX === 'object' && EDX.autoRpd) EDX.autoRpd();
  // 空白新建也要记基线：这样「什么都没填就关」不算脏，不会弹确认
  rpdState.base = rpdSnapshot();
  document.getElementById('rpdOverlay').classList.add('show');
  dlg.classList.add('show');
  setTimeout(()=>{ try{ document.getElementById('rpdUrl').focus(); }catch(e){} }, 0);
}

// rpdParseRaw 把整段原始 HTTP 报文拆成 方法 / URL / 头 / 体。
// 只做最常见的形态（METHOD SP target SP HTTP/x.y CRLF headers CRLF CRLF body）；
// 拆不出来就静默不动（用户还在输入中）。
function rpdParseRaw(text){
  const s = String(text || '');
  if(!s.trim()) return;
  const headEnd = s.indexOf('\r\n\r\n') >= 0 ? s.indexOf('\r\n\r\n') : s.indexOf('\n\n');
  const headPart = headEnd >= 0 ? s.slice(0, headEnd) : s;
  const bodyPart = headEnd >= 0 ? s.slice(headEnd).replace(/^(\r\n\r\n|\n\n)/, '') : '';
  const lines = headPart.split(/\r?\n/);
  const m = /^([A-Z]{3,7})\s+(\S+)\s+HTTP\/\d(\.\d)?$/.exec(lines[0] || '');
  if(!m) return;
  const method = m[1];
  let target = m[2];
  const hdrs = [];
  for(let i = 1; i < lines.length; i++){
    const ln = lines[i];
    if(!ln.trim()) continue;
    const c = ln.indexOf(':');
    if(c > 0) hdrs.push([ln.slice(0, c).trim(), ln.slice(c + 1).trim()]);
  }
  // Host 头存在且 target 是相对路径 → 拼成完整 URL
  let url = target;
  if(!/^[a-z]+:\/\//i.test(target)){
    const host = (hdrs.find(h => h[0].toLowerCase() === 'host') || [])[1] || '';
    if(host) url = 'http://' + host + (target[0] === '/' ? target : '/' + target);
  }
  const md = document.getElementById('rpdMethod');
  const uf = document.getElementById('rpdUrl');
  const hf = document.getElementById('rpdHeaders');
  const bf = document.getElementById('rpdBody');
  if(md) md.value = method;
  if(uf) uf.value = url;
  if(hf) hf.value = hdrs.filter(h => h[0].toLowerCase() !== 'host')
    .map(h => h[0] + ': ' + h[1]).join('\n');
  if(bf) bf.value = bodyPart;
}

// openFileDialog 打开文件选择框（HAR / .flow 自动识别）。
function openFileDialog(){
  if(typeof importFlowsFile !== 'function'){ toast(t('io.import_unsupported')); return; }
  try{ importFlowsFile('auto'); }
  catch(e){ toast(t('io.open_failed', { msg: (e.message || e) })); }
}

// ---------- 最近打开的文件（localStorage，最多 10 条）----------
const RECENT_FILES_KEY = 'qing.recent.files';
const RECENT_FILES_MAX = 10;

function recentFilesLoad(){
  try{
    const raw = localStorage.getItem(RECENT_FILES_KEY);
    if(!raw) return [];
    const arr = JSON.parse(raw);
    return Array.isArray(arr) ? arr.filter(x => x && x.path) : [];
  }catch(e){ return []; }
}
function recentFilesSave(arr){
  try{ localStorage.setItem(RECENT_FILES_KEY, JSON.stringify(arr.slice(0, RECENT_FILES_MAX))); }catch(e){}
  scheduleMacMenuStateSync();
}
// recentFilesPush 在导入成功后调用（path 是用户选的绝对路径）。
function recentFilesPush(path, name){
  if(!path) return;
  const arr = recentFilesLoad().filter(x => x.path !== path);
  arr.unshift({ path, name: name || path, at: Date.now() });
  recentFilesSave(arr);
}
async function recentFilesClear(){
  const arr = recentFilesLoad();
  if(!arr.length){ toast(t('recent.empty_to_clear')); return; }
  const ok = await openConfirm({
    text: t('recent.clear_confirm', { n: arr.length }),
    okText: t('jank.clear_btn'),
    okVariant: 'danger',
  });
  if(!ok) return;
  try{ localStorage.removeItem(RECENT_FILES_KEY); }catch(e){}
  scheduleMacMenuStateSync();
  toast(t('recent.cleared'));
}
function isAbsPath(p){ return /^(?:[a-zA-Z]:[\\/]|\\\\|\/)/.test(String(p || '')); }

// recentFileItems 给「打开最近」二级菜单供数据。
// 有真实路径的记录直接可点（按路径重开文件标签）；旧版只有文件名的记录置灰。
function recentFileItems(){
  const arr = recentFilesLoad();
  if(!arr.length) return [{ id:'__empty', t:t('recent.empty'), dis:true }, { id:'__clear', t:t('jank.clear_btn') }];
  const items = arr.map((x, i) => isAbsPath(x.path)
    ? ({ id:'f' + i, t: x.name || x.path })
    : ({ id:'f' + i, t: x.name || x.path, dis:true, why:t('recent.no_path_why') }));
  items.push({ sep:true });
  items.push({ id:'__clear', t:t('jank.clear_btn') });
  return items;
}
function openRecentFile(id){
  if(id === '__clear'){ recentFilesClear(); return; }
  if(id === '__empty' || id === '__sep') return;
  const idx = parseInt(String(id).replace('f', ''), 10);
  const arr = recentFilesLoad();
  const rec = arr[idx];
  if(!rec){ toast(t('recent.invalid')); return; }
  if(isAbsPath(rec.path)){ openFileTabByPath(rec.path); return; }
  toast(t('recent.no_path_why'));
}

// ---------- 从剪贴板打开 ----------
// 读剪贴板文本 → 自动判 HAR / .flow / 原始 HTTP 报文：
// ① JSON 且含 log.entries → 按 HAR 导入
// ② JSON 且含 qing flow 字段 → 按 .flow 导入
// ③ 以 METHOD 空格 路径 开头 → 填进「新建HTTP报文」编辑器
// ④ 其它 → 提示无法识别
function openFromClipboard(){
  const done = (text)=>{
    const s = String(text || '').trim();
    if(!s){ toast(t('clip.empty')); return; }
    let obj = null;
    if(s[0] === '{' || s[0] === '['){
      try{ obj = JSON.parse(s); }catch(e){ obj = null; }
    }
    if(obj){
      if(obj.log && Array.isArray(obj.log.entries)){ openMemoryFileTab(s, t('clip.import_name'), 'har'); return; }
      if(obj.format === 'qing.flow/1' || (obj.id && obj.method && obj.url)){ openMemoryFileTab(s, t('clip.import_name'), 'flow'); return; }
    }
    if(/^curl(\.exe)?\s+/i.test(s) && window.QRest && typeof window.QRest.importCurlText === 'function'){
      window.QRest.importCurlText(s);
      return;
    }
    if(/^[A-Z]{3,7}\s+\S+\s+HTTP\/\d/.test(s)){
      try{ localStorage.setItem('qing.newreq.raw', s); }catch(e){}
      openNewRequest('raw');
      return;
    }
    toast(t('clip.unrecognized'));
  };
  try{
    if(navigator.clipboard && navigator.clipboard.readText){
      navigator.clipboard.readText().then(done, ()=>toast(t('clip.read_fail')));
      return;
    }
  }catch(e){}
  toast(t('clip.unsupported'));
}

// ---------- 关闭 Tab（映射到列表标签）----------
function closeCurrentTab(){
  const key = state.listTab;
  if(!key || (String(key).indexOf('batch:') !== 0 && !/^(api|ws|coll|env):/.test(String(key)))){ toast(t('tab.cannot_close')); return; }
  if(typeof closeListTab === 'function') closeListTab(key);
}
async function closeAllTabs(){
  const batchKeys = (state.openTabs || []).slice();
  const restTabs = (window.QRest && typeof window.QRest.getTabs === 'function') ? window.QRest.getTabs().slice() : [];
  const total = batchKeys.length + restTabs.length;
  if(!total){ toast(t('tab.none_to_close')); return; }
  const dirtyCount = restTabs.filter(rt => rt && rt.dirty).length;
  const wsActiveCount = restTabs.filter(rt => rt && rt.wsActive).length;
  let msg = '';
  if(wsActiveCount > 0 && dirtyCount > 0){
    msg = t('tab.close_all_confirm_ws_dirty', { n: total, ws: wsActiveCount, dirty: dirtyCount });
  } else if(wsActiveCount > 0){
    msg = t('tab.close_all_confirm_ws', { n: total, ws: wsActiveCount });
  } else if(dirtyCount > 0){
    msg = t('tab.close_all_confirm_dirty', { n: total, dirty: dirtyCount });
  } else {
    msg = t('tab.close_all_confirm', { n: total });
  }
  const ok = await openConfirm({
    text: msg,
    okText: t('tab.close_all_btn'),
    okVariant: (dirtyCount > 0 || wsActiveCount > 0) ? 'danger' : 'primary',
  });
  if(!ok) return;
  batchKeys.forEach(id => { if(typeof closeListTab === 'function') closeListTab('batch:' + id); });
  for(const rt of restTabs){
    if(rt && rt.key && window.QRest && typeof window.QRest.closeTab === 'function'){
      await window.QRest.closeTab(rt.key, true);
    }
  }
}

// ---------- 命令面板（主窗覆盖层）----------
// 数据源 = MENU_DEFS 全量动作 + 设置入口。不搜会话正文（那是 Ctrl+F 的职责）。
function commandPaletteItems(){
  const out = [];
  // （用户验收 #3）：命令面板里**不列**会立刻生效的破坏性项。
  // 理由：面板是「打一半关键字回车」的高频入口，误命中「退出 qing」代价太大；
  // 这些项在菜单里照旧保留，只是不进面板。
  // ：命令面板是「打一半关键字回车」的高频入口，
  // 会立刻生效或有外部副作用的项不能进面板：
  // · 退出 / 关闭全部 Tab —— 丢工作现场；
  // · 导出 CA 证书 —— 会弹系统保存对话框 + 写文件，误触很烦；
  // · 安装证书到各平台 —— 会改系统/设备信任库。
  // 这些在菜单里照旧保留，只是不进面板。
  const PALETTE_DENY = new Set([
    '退出 qing', '关闭全部Tab', '关闭全部 Tab', // i18n-ignore: legacy menu title match
    '导出CA证书', // i18n-ignore: legacy menu title match
    '安装CA证书到本机', '安装CA证书到Android设备', '安装CA证书到iOS设备', // i18n-ignore: legacy menu title match
    '安装CA证书到Firefox浏览器', '安装CA证书到Java VM', // i18n-ignore: legacy menu title match
  ]);
  Object.keys(MENU_DEFS).forEach(key => {
    const def = MENU_DEFS[key];
    (def.items || []).forEach(it => {
      if(!it || it.sep || !it.t) return;
      // 父项（带 sub / subSource）本身若在拒绝表里，整条不进面板
      const itTitle = String(it.t || '').trim();
      if(PALETTE_DENY.has(itTitle)) return;
      // ：「代理规则」有**静态 sub** + 破坏性 onSub
      // （proxyRuleAction('r1') 会静默 PUT sysProxyRule=1，改系统代理的 ProxyServer 写法）。
      // 用户只是打关键字回车，不该被改系统代理配置。整条不进面板。
      if(itTitle === '代理规则' || it.id === 'proxy_rules') return; // i18n-ignore: legacy menu title match
      // （用户验收 #3 实测）：光靠 label 会漏掉用户直觉词 ——
      // 「编解码」是分组名，而条目叫「解码」「编码」，搜「编解码」0 命中；
      // 同理搜「base64」「sha256」也搜不到（那些是二级里的算法名）。
      // 这里补一层 aliases：二级项的中文名 + 父项自带的 alias 都进搜索域。
      const aliases = [];
      if(Array.isArray(it.sub)){
        it.sub.forEach(s => {
          if(!s) return;
          if(s.t) aliases.push(s.t);     // 展示名（SHA-256）
          if(s.id) aliases.push(s.id);   // 算法 id（sha256）—— 用户更常直接敲这个
        });
      }
      if(it.alias) aliases.push(it.alias);
      out.push({
        label: def.label + ' › ' + it.t,
        key: (window.QSC && typeof QSC.menuShortcut === 'function') ? QSC.menuShortcut(key, it) : (it.k || ''),
        aliases: aliases,
        disabled: !!it.disabled,
        why: it.why || '',
        run: () => {
          if(it.disabled){ toast(it.why || t('io.unsupported_version')); return; }
          if(typeof it.act === 'function'){ it.act(); return; }
          // ：带二级的项（解码/编码/Hash/HMAC/加密/解密/视图）
          // 只有 sub + onSub、**没有 act** ⇒ 原来直接 toast「需要在菜单里展开」，
          // 等于面板里搜到了却点了没效果（与用户 #3 同源）。
          // 现在：有 onSub 就执行它（进二级的第一个算法），有 subSource 就提示去菜单。
          if(typeof it.onSub === 'function'){
            const first = (Array.isArray(it.sub) && it.sub.length) ? it.sub[0] : null;
            if(first && first.id) it.onSub(first.id);
            else toast(t('cp.expand_in_menu'));
            return;
          }
          if(typeof it.subSource === 'function'){ toast(t('cp.expand_in_menu')); return; }
          toast(t('cp.expand_in_menu'));
        },
      });
    });
  });
  out.push({ label:t('cp.open_settings'), key:(window.QSC ? QSC.getTextPlain('app.settings') : ''), run:()=>openSettingsWindowIfSupported() });
  out.push({ label:t('cp.quickbar'), key:(window.QSC ? QSC.getTextPlain('view.quickbar') : ''), run:()=>{ if(typeof openQuickBarDlg==='function') openQuickBarDlg(); } });
  out.push({ label:t('cp.shortcuts'), key:(window.QSC ? QSC.getTextPlain('view.shortcuts') : ''), run:()=>{ if(typeof openShortcutDrawer==='function') openShortcutDrawer(); } });
  return out;
}

let _cmdPaletteItems = null;
let _cmdPaletteSel = 0;
let _cmdPaletteQuery = '';

function cmdPaletteFiltered(){
  const q = _cmdPaletteQuery.trim().toLowerCase();
  const all = _cmdPaletteItems || [];
  // （用户验收 #3）：空查询**不列全量**。
  // 之前空查询返回全部 60+ 项，看着像一份静态清单，用户以为面板坏了。
  // 现在空查询返回空数组，由 cmdPaletteRender 画一行提示语。
  if(!q) return [];
  // 搜索域 = label + 快捷键（原始与平台格式化后）+ 别名（二级算法名 / 分组同义词）
  return all.filter(it => {
    if(it.label.toLowerCase().indexOf(q) >= 0) return true;
    const rawKey = it.key || '';
    if(rawKey.toLowerCase().indexOf(q) >= 0) return true;
    const fmtKey = rawKey && window.QPLAT ? QPLAT.formatShortcut(rawKey) : rawKey;
    if(fmtKey.toLowerCase().indexOf(q) >= 0) return true;
    if(Array.isArray(it.aliases) && it.aliases.some(a => String(a).toLowerCase().indexOf(q) >= 0)) return true;
    return false;
  });
}
function cmdPaletteRender(){
  const box = document.getElementById('cmdPaletteList');
  if(!box) return;
  const list = cmdPaletteFiltered();
  if(_cmdPaletteSel >= list.length) _cmdPaletteSel = Math.max(0, list.length - 1);
  if(!list.length){
    // 空查询与「搜了但没命中」给不同提示，否则用户分不清是没输入还是没结果
    const q = _cmdPaletteQuery.trim();
    box.innerHTML = q
      ? '<div class="cp-empty">' + esc(t('cp.no_match')) + '</div>'
      : '<div class="cp-empty">' + esc(t('cp.hint')) + '</div>';
    return;
  }
  box.innerHTML = list.map((it, i) => {
    const cls = 'cp-item' + (i === _cmdPaletteSel ? ' on' : '') + (it.disabled ? ' dis' : '');
    const keyText = it.key ? (window.QPLAT ? QPLAT.formatShortcut(it.key) : it.key) : '';
    const k = keyText ? `<span class="cp-key">${esc(keyText)}</span>` : '';
    return `<button class="${cls}" data-cpi="${i}"><span class="cp-label">${esc(it.label)}</span>${k}</button>`;
  }).join('');
  const on = box.querySelector('.cp-item.on');
  if(on && on.scrollIntoView) on.scrollIntoView({ block:'nearest' });
}
function cmdPaletteRun(){
  const list = cmdPaletteFiltered();
  const it = list[_cmdPaletteSel];
  if(!it) return;
  closeCommandPalette();
  try{ it.run(); }catch(e){ toast(t('cp.exec_fail', { msg: (e.message || e) })); }
}
function openCommandPalette(){
  const ov = document.getElementById('cmdPalette');
  if(!ov) return;
  _cmdPaletteItems = commandPaletteItems();
  _cmdPaletteQuery = '';
  _cmdPaletteSel = 0;
  const inp = document.getElementById('cmdPaletteInput');
  if(inp) inp.value = '';
  cmdPaletteRender();
  ov.hidden = false;
  if(inp) inp.focus();
  // 统一浮层：点外关闭 / Esc 层序由 LAYER 管（不自建关闭逻辑）。
  if(window.LAYER && !ov.dataset.reg){
    ov.dataset.reg = '1';
    LAYER.reg({
      id: 'cmdPalette',
      els: [() => document.getElementById('cmdPalette')],
      close: () => closeCommandPalette(),
    });
  }
  if(window.LAYER) LAYER.sync();
}
function closeCommandPalette(){
  const ov = document.getElementById('cmdPalette');
  if(ov) ov.hidden = true;
}
function bindCommandPalette(){
  const ov = document.getElementById('cmdPalette');
  if(!ov || ov.dataset.bound) return;
  ov.dataset.bound = '1';
  const inp = document.getElementById('cmdPaletteInput');
  if(inp){
    inp.addEventListener('input', () => { _cmdPaletteQuery = inp.value; _cmdPaletteSel = 0; cmdPaletteRender(); });
    inp.addEventListener('keydown', (e) => {
      const list = cmdPaletteFiltered();
      if(e.key === 'ArrowDown'){ e.preventDefault(); _cmdPaletteSel = Math.min(_cmdPaletteSel + 1, list.length - 1); cmdPaletteRender(); }
      else if(e.key === 'ArrowUp'){ e.preventDefault(); _cmdPaletteSel = Math.max(_cmdPaletteSel - 1, 0); cmdPaletteRender(); }
      else if(e.key === 'Enter'){ e.preventDefault(); cmdPaletteRun(); }
      else if(e.key === 'Escape'){ e.preventDefault(); closeCommandPalette(); }
    });
  }
  ov.addEventListener('click', (e) => {
    if(e.target === ov){ closeCommandPalette(); return; }
    const it = e.target.closest('[data-cpi]');
    if(!it) return;
    _cmdPaletteSel = +it.dataset.cpi;
    cmdPaletteRun();
  });
}

// ---------- 视图菜单：缩放 / 侧栏 ----------
// 页面缩放用 WebView2 的 zoomFactor（宿主函数）；内核/浏览器模式退化为 CSS zoom。
const ZOOM_KEY = 'qing.zoom.factor';
const ZOOM_MIN = 0.5, ZOOM_MAX = 2.0, ZOOM_STEP = 0.1;
function zoomCurrent(){
  const v = parseFloat(localStorage.getItem(ZOOM_KEY) || '1');
  return isFinite(v) ? v : 1;
}
function zoomApply(v, silent){
  const z = Math.max(ZOOM_MIN, Math.min(ZOOM_MAX, Math.round(v * 100) / 100));
  try{ localStorage.setItem(ZOOM_KEY, String(z)); }catch(e){}
  if(typeof window.setZoomFactor === 'function'){
    try{ window.setZoomFactor(z); }catch(e){}
  }
  // 兜底：宿主不支持时用 CSS zoom（WebView2 与 Chromium 都认）
  try{ document.documentElement.style.zoom = (z === 1) ? '' : String(z); }catch(e){}
}
function restoreZoom(){
  const z = zoomCurrent();
  if(z !== 1) zoomApply(z, true);
}
function zoomStep(dir){ zoomApply(zoomCurrent() + dir * ZOOM_STEP); }
function zoomReset(){ zoomApply(1); }

// sideBarOpenName 返回当前开着的侧栏面板名（'' = 全关）。
// （用户验收 #4）：菜单「展开/收起侧边栏」与快捷键都靠它判状态。
function sideBarOpenName(){
  return sidePaneNow();
}

// toggleSideBar 是「视图 › 展开/收起侧边栏」的实现。
//
// 语义：
// 有任一面板开着 → 全部收起（记住当前面板到 HIST_LAST_PANE_KEY，同时把 HIST_PANE_KEY 置空，
//   这样重启后保持收起状态，不会把用户收起的侧边栏重新弹开）；
// 全关着 → 恢复 HIST_LAST_PANE_KEY 记录的面板，无记录则打开工作台。
function toggleSideBar(){
  const cur = sideBarOpenName();
  if(cur){
    const remember = cur;
    const map = {
      workbench: ['#workPane', '#toolWorkbench'],
      collections: ['#collPane', '#toolCollections'],
      envs: ['#envPane', '#toolEnvs'],
      stats: ['#statsPane', '#toolStats'],
      history: ['#histPane', '#toolHistory'],
    };
    const pair = map[cur];
    const activePane = pair ? $(pair[0]) : null;
    if(cur === 'history') histState.open = false;
    if(cur === 'stats'){ statsState.open = false; if(statsState.timer){ clearInterval(statsState.timer); statsState.timer = null; } }
    if(pair && pair[1]) $(pair[1])?.classList.remove('active');
    closeAllSidePanes(cur);
    if(activePane && typeof hideSidePaneAnimated === 'function') hideSidePaneAnimated(activePane);
    else{
      closeAllSidePanes('');
      const hs = $('#histSplitter'); if(hs) hs.hidden = true;
    }
    if(typeof syncToolRailIndicator === 'function') syncToolRailIndicator(true);
    // 区分「最近打开的面板」（供同会话再展开）与「当前开关态」（重启恢复真源：收起即空串）
    if(typeof HIST_LAST_PANE_KEY === 'string'){
      try{ localStorage.setItem(HIST_LAST_PANE_KEY, remember); }catch(e){}
    }
    try{ localStorage.setItem(HIST_PANE_KEY, ''); }catch(e){}
    try{ localStorage.setItem(SYNC_KEY, String(Date.now())); }catch(e){}
    scheduleMacMenuStateSync();
    return;
  }
  // 全关着：优先恢复最近打开过的面板，无记录给工作台
  let v = '';
  try{
    v = (typeof HIST_LAST_PANE_KEY === 'string' ? localStorage.getItem(HIST_LAST_PANE_KEY) : '') || localStorage.getItem(HIST_PANE_KEY) || '';
  }catch(e){}
  if(v === 'history'){ toggleHistoryPane(true); scheduleMacMenuStateSync(); return; }
  if(v === 'collections'){ toggleCollectionsPane(true); scheduleMacMenuStateSync(); return; }
  if(v === 'envs'){ toggleEnvsPane(true); scheduleMacMenuStateSync(); return; }
  if(v === 'stats'){ toggleStatsPane(true); scheduleMacMenuStateSync(); return; }
  toggleWorkbench(true);
  scheduleMacMenuStateSync();
}

// switchToolRail 切换左侧工具轨面板。
function switchToolRail(which){
  if(which === 'workbench'){
    if(typeof toggleWorkbench === 'function') toggleWorkbench();
    return;
  }
}

// ---------- 运行态缓存（菜单勾选态的真实来源）----------
// 为什么不用 state.xxx：proxyType / sysProxyRule / sysProxyLoopback / autoDebug / incognito
// 都是**内核配置**，前端 state 里没有副本（历史代码一律现拉 /api/proxy/config）。
// 菜单是同步渲染的，所以这里做一层缓存：打开菜单时同步读缓存，同时后台刷新再重绘。
let _menuCfg = null;
function toggleCapturingFresh(){
  const cached = menuCfg().capturing;
  return fetch(CORE + '/api/proxy/config', { cache:'no-store' })
    .then(r => r.ok ? r.json() : null)
    .then(j => {
      const cur = (j && typeof j.capturing === 'boolean') ? j.capturing : !!cached;
      return setCapturing(!cur);
    })
    .catch(()=> setCapturing(!cached));
}

let _macMenuSyncTimer = null;
let _macMenuStateObserver = null;

function _hasMacMenuSyncBridge(){
  return !!(window.__qingMacShell && typeof window.__qingMacShell.syncMenuState === 'function');
}

function scheduleMacMenuStateSync(){
  if(!_hasMacMenuSyncBridge()) return;
  if(_macMenuSyncTimer) clearTimeout(_macMenuSyncTimer);
  _macMenuSyncTimer = setTimeout(()=>{
    _macMenuSyncTimer = null;
    if(!_hasMacMenuSyncBridge()) return;
    try{
      window.__qingMacShell.syncMenuState({
        sidebarOpen: !!(typeof sideBarOpenName === 'function' && sideBarOpenName()),
        layout: (typeof state === 'object' && state && state.layout) ? state.layout : 'horizontal',
        zen: !!(typeof zenOn !== 'undefined' && zenOn),
        turbo: (typeof capturePerf !== 'undefined' && capturePerf === 'low'),
        sysProxyOn: (typeof sysProxyOn !== 'undefined') ? !!sysProxyOn : undefined,
        recentFiles: recentFilesLoad().map(x => ({
          path: String(x.path || ''),
          name: String(x.name || x.path || ''),
          abs: isAbsPath(x.path),
        })),
      });
    }catch(e){}
  }, 50);
}
window.__qingScheduleMacMenuStateSync = scheduleMacMenuStateSync;

function installMacMenuStateObserver(){
  if(_macMenuStateObserver || !_hasMacMenuSyncBridge() || typeof MutationObserver !== 'function') return;
  const obs = new MutationObserver(()=>{ scheduleMacMenuStateSync(); });
  ['workPane', 'collPane', 'envPane', 'statsPane', 'histPane'].forEach(id => {
    const el = document.getElementById(id);
    if(el) obs.observe(el, { attributes: true, attributeFilter: ['hidden', 'class'] });
  });
  const mainArea = document.getElementById('mainArea');
  if(mainArea) obs.observe(mainArea, { attributes: true, attributeFilter: ['data-layout'] });
  if(document.body) obs.observe(document.body, { attributes: true, attributeFilter: ['class'] });
  _macMenuStateObserver = obs;
}
window.__qingInstallMacMenuStateObserver = installMacMenuStateObserver;

window.__qingRunNativeMenuAction = function(actionId, arg){
  const id = String(actionId || '');
  if(id !== 'tools.palette'){
    if(typeof closeCommandPalette === 'function') closeCommandPalette();
    if(typeof hideTransientOverlays === 'function') hideTransientOverlays();
  }
  const run = ()=>{
    switch(id){
      case 'help.about': return openAboutDialog();
      case 'help.checkUpdate': return openUpdateCheckDialog();
      case 'help.docs': return openDocsFolder();
      case 'help.feedback': return openFeedbackPage();
      case 'file.newHttp': return openNewRequest('http');
      case 'file.newRaw': return openNewRequest('raw');
      case 'file.open': return openFileDialog();
      case 'file.openRecent': return openRecentFile(arg);
      case 'file.openClipboard': return openFromClipboard();
      case 'file.closeTab': return closeCurrentTab();
      case 'file.closeAllTabs': return closeAllTabs();
      case 'view.workbench': return switchToolRail('workbench');
      case 'view.collections': return toggleCollectionsPane();
      case 'view.envs': return toggleEnvsPane();
      case 'view.history': return toggleHistoryPane();
      case 'view.toggleSidebar': return toggleSideBar();
      case 'view.toggleLayout': return applyLayout(state.layout === 'horizontal' ? 'vertical' : 'horizontal', true);
      case 'view.toggleZen': return toggleZenMode();
      case 'view.quickbar': return (typeof openQuickBarDlg === 'function') ? openQuickBarDlg() : undefined;
      case 'view.shortcuts': return (typeof openShortcutDrawer === 'function') ? openShortcutDrawer() : undefined;
      case 'view.zoomIn': return zoomStep(1);
      case 'view.zoomOut': return zoomStep(-1);
      case 'view.zoomReset': return zoomReset();
      case 'tools.palette': return openCommandPalette();
      case 'tools.scriptEnv': return openScriptEnvDialog();
      case 'tools.accessToken':
        if(typeof window.openAISettingsModal === 'function') return window.openAISettingsModal('mcp');
        toast(t('menu.tools.token_unsupported'));
        return undefined;
      case 'tools.codec': {
        const s = String(arg || '');
        const idx = s.indexOf(':');
        const op = idx >= 0 ? s.slice(0, idx) : s;
        const algo = idx >= 0 ? s.slice(idx + 1) : '';
        return openCodec(op, algo);
      }
      case 'tools.devtools': return openToolWindow('devtools', arg);
      case 'debug.run': return toggleCapturingFresh();
      case 'debug.rule': {
        const s = String(arg || '');
        const idx = s.indexOf('|');
        const kind = idx >= 0 ? s.slice(0, idx) : s;
        const subId = idx >= 0 ? s.slice(idx + 1) : '';
        return ruleSubAction(kind, subId);
      }
      case 'debug.accessControl': return accessControlAction(arg || '__goto');
      case 'debug.device': return deviceSubAction(arg || '__qr');
      case 'debug.turbo': return toggleTurboMode();
      case 'debug.incognito': return toggleIncognito();
      case 'proxy.sysProxy': return setSystemProxy(!sysProxyOn);
      case 'proxy.autoDebug': return toggleAutoDebug();
      case 'proxy.editPort': return openPortEditor();
      case 'proxy.type': return setProxyType(arg);
      case 'proxy.rule': return proxyRuleAction(arg);
      case 'proxy.loopback': return toggleSysProxyLoopback();
      case 'proxy.upstream': return upstreamProxyAction(arg);
      case 'cert.manage': return openCertDrawer();
      case 'cert.installLocal': return installCertLocal();
      case 'cert.installAndroid': return installCertAndroid();
      case 'cert.installIOS': return installCertIOS();
      case 'cert.installFirefox': return installCertFirefox();
      case 'cert.installJavaVM': return installCertJavaVM();
      case 'cert.export': return exportCACert(arg);
      case 'cert.ssl': return openSSLWindowIfSupported();
      default: return undefined;
    }
  };
  try{
    const ret = run();
    if(ret && typeof ret.then === 'function'){
      return ret.catch(err => {
        toast(t('menu.action_fail', { msg: (err && err.message ? err.message : err) }));
      }).finally(()=>{
        scheduleMacMenuStateSync();
      });
    }
    scheduleMacMenuStateSync();
    return ret;
  }catch(err){
    toast(t('menu.action_fail', { msg: (err && err.message ? err.message : err) }));
    scheduleMacMenuStateSync();
    return undefined;
  }
};

function menuCfg(){ return _menuCfg || {}; }
function menuCfgRefresh(){
  return fetch(CORE + '/api/proxy/config', { cache:'no-store' })
    .then(r => r.ok ? r.json() : null)
    .then(j => {
      if(!j) return null;
      _menuCfg = j;
      // 顺手把「抓包中」同步到 state，供 tick 使用
      if(typeof j.capturing === 'boolean') state.capturing = j.capturing;
      if(typeof j.incognito === 'boolean') state.incognito = j.incognito;
      return j;
    })
    .catch(()=>null);
}

// ---------- 调试菜单：规则引擎二级（动态）----------
// 五个规则引擎的形状完全一致：启用/禁用 + 规则清单（带✓）+ 添加规则 + 管理规则。
// 父项文案随启用状态动态切换（已启用时显示「禁用」），使用 getter 实时计算。
const RULE_META = {
  mirror:       { get label(){ return t('rule.label.mirror'); },       win:'/mirror',       addKey:'qing.mirror.add',   shortcut:'Ctrl+Shift+M',     addShortcut:'',            manageShortcut:'' },
  gateway:      { get label(){ return t('rule.label.gateway'); },       win:'/gateway',      addKey:'qing.gw.new',       shortcut:'Ctrl+Shift+G',     addShortcut:'Shift+Alt+G', manageShortcut:'Alt+G' },
  rewrite:      { get label(){ return t('rule.label.rewrite'); },       win:'/rewrite',      addKey:'qing.rewrite.add',  shortcut:'Ctrl+Shift+K',     addShortcut:'Shift+Alt+K', manageShortcut:'Alt+K' },
  breakpoint:   { get label(){ return t('rule.label.breakpoint'); },       win:'/breakpoint',   addKey:'qing.bp.new',       shortcut:'Ctrl+Shift+B',     addShortcut:'Shift+Alt+B', manageShortcut:'Alt+B' },
  script:       { get label(){ return t('rule.label.script'); },       win:'/script',       addKey:'qing.script.add',   shortcut:'Shift+Ctrl+Alt+P', addShortcut:'',            manageShortcut:'' },
  throttle:     { get label(){ return t('rule.label.throttle'); },   win:'/throttlewin',  addKey:'qing.throttle.add', shortcut:'Alt+J',            addShortcut:'',            manageShortcut:'' },
  hosts:        { get label(){ return t('rule.label.hosts'); }, win:'/hostswin',     addKey:'qing.hosts.add',    shortcut:'',                 addShortcut:'',            manageShortcut:'' },
  reverseproxy: { get label(){ return t('rule.label.reverseproxy'); },   win:'/reverseproxy', addKey:'qing.rp.add',       shortcut:'',                 addShortcut:'',            manageShortcut:'' },
};

const _ruleEnabledCache = {};
function ruleEngineEnabled(kind){
  if(Object.prototype.hasOwnProperty.call(_ruleEnabledCache, kind)) return !!_ruleEnabledCache[kind];
  if(kind === 'rewrite') return typeof state !== 'undefined' && state.rwEnabled !== false;
  if(kind === 'breakpoint') return !!(typeof state !== 'undefined' && state.bp && state.bp.enabled === true);
  if(kind === 'gateway') return !!(typeof state !== 'undefined' && state.gwQuickOn === true);
  if(kind === 'throttle') return !!(typeof state !== 'undefined' && state.thEnabled === true);
  if(kind === 'mirror'){ const b = document.getElementById('tbMirror'); return !!(b && b.classList.contains('on')); }
  if(kind === 'script'){ const b = document.getElementById('tbScript'); return !!(b && b.classList.contains('on')); }
  return false;
}
function refreshDebugRuleDots(){
  const fetchJson = (url) => fetch(CORE + url, { cache:'no-store' }).then(r => r.ok ? r.json() : null).catch(() => null);
  return Promise.all([
    fetchJson('/api/interceptors').then(j => {
      if(!j || !j.config) return;
      _ruleEnabledCache.mirror = !!j.config.mirrorEnabled;
      _ruleEnabledCache.script = !!j.config.scriptEnabled;
    }),
    fetchJson('/api/gateway').then(j => { if(j) _ruleEnabledCache.gateway = !!j.enabled; }),
    fetchJson('/api/rewrite/config').then(j => { if(j && typeof j.enabled === 'boolean') _ruleEnabledCache.rewrite = j.enabled; }),
    fetchJson('/api/breakpoints').then(j => { if(j) _ruleEnabledCache.breakpoint = !!j.enabled; }),
    fetchJson('/api/throttle').then(j => { if(j) _ruleEnabledCache.throttle = !!j.enabled; }),
    fetchJson('/api/hosts').then(j => { if(j) _ruleEnabledCache.hosts = !!j.enabled; }),
    fetchJson('/api/reverseproxy').then(j => { if(j) _ruleEnabledCache.reverseproxy = !!j.enabled; }),
  ]).then(() => {
    if(typeof window.__menuBarRedraw === 'function') window.__menuBarRedraw('debug', { skipSub: true });
  }).catch(() => {});
}

function ruleSubTitle(kind){
  const meta = RULE_META[kind];
  return meta ? meta.label : kind;
}

function ruleDisplayName(rl, idx){
  return (rl && (rl.name || rl.host || rl.urlPattern || rl.pattern || rl.url)) || t('rule.fallback_n', { n: (idx + 1) });
}

// ruleSubItems 现读服务端，结构对齐顶栏图标右键菜单：
// 总开关（含快捷键）｜ 分隔线 ｜ 文件夹分组（三级展开）+ 根目录规则 ｜ 分隔线 ｜ 添加规则 / 管理规则。
async function ruleSubItems(kind){
  const meta = RULE_META[kind];
  if(!meta) return [];
  let enabled = false;
  let rules = [];
  let folders = [];
  let activeIndex = -1;
  const folderKinds = { mirror:true, script:true, rewrite:true, breakpoint:true };
  try{
    if(kind === 'gateway'){
      const r = await fetch(CORE + '/api/gateway', { cache:'no-store' });
      if(r.ok){ const j = await r.json(); enabled = !!j.enabled; rules = (j.gateways || []); }
    }else if(kind === 'mirror' || kind === 'script'){
      const r = await fetch(CORE + '/api/interceptors', { cache:'no-store' });
      if(r.ok){
        const j = await r.json();
        const cfg = j.config || {};
        enabled = kind === 'mirror' ? !!cfg.mirrorEnabled : !!cfg.scriptEnabled;
        folders = (kind === 'mirror' ? cfg.mirrorFolders : cfg.scriptFolders) || [];
        rules = (j.rules || []).filter(x => x && x.kind === kind);
      }
    }else if(kind === 'rewrite'){
      const r = await fetch(CORE + '/api/rules', { cache:'no-store' });
      if(r.ok){ const j = await r.json(); rules = Array.isArray(j) ? j : []; }
      try{
        const cr = await fetch(CORE + '/api/rewrite/config', { cache:'no-store' });
        if(cr.ok){
          const cj = await cr.json();
          enabled = (typeof cj.enabled === 'boolean') ? cj.enabled : (rules.length > 0);
          folders = Array.isArray(cj.folders) ? cj.folders : [];
        } else {
          enabled = rules.length > 0;
        }
      }catch(e){ enabled = rules.length > 0; }
    }else if(kind === 'breakpoint'){
      const r = await fetch(CORE + '/api/breakpoints', { cache:'no-store' });
      if(r.ok){
        const j = await r.json();
        enabled = !!j.enabled;
        folders = Array.isArray(j.folders) ? j.folders : [];
        rules = (j.items || []);
      }
    }else if(kind === 'throttle'){
      const r = await fetch(CORE + '/api/throttle', { cache:'no-store' });
      if(r.ok){
        const j = await r.json();
        enabled = !!j.enabled;
        rules = (j.profiles || []);
        activeIndex = (typeof j.index === 'number') ? j.index : -1;
      }
    }else if(kind === 'hosts'){
      const r = await fetch(CORE + '/api/hosts', { cache:'no-store' });
      if(r.ok){
        const j = await r.json();
        enabled = !!j.enabled;
        rules = Array.isArray(j.profiles) ? j.profiles : [];
      }
    }else if(kind === 'reverseproxy'){
      const r = await fetch(CORE + '/api/reverseproxy', { cache:'no-store' });
      if(r.ok){ const j = await r.json(); enabled = !!j.enabled; rules = (j.rules || []); }
    }
  }catch(e){ /* 内核未连接时按空清单渲染 */ }

  _ruleEnabledCache[kind] = !!enabled;
  const out = [];
  const locked = !enabled;
  const lockedWhy = t('rule.master_disabled', { label: meta.label });
  // 总开关纯文字切换（不打勾），与右上角快捷菜单口径一致
  out.push({ id:'__toggle', t: t(enabled ? 'rule.disable' : 'rule.enable'), k: meta.shortcut || '', keepOpen: true });
  out.push({ sep:true });

  let n = 0;
  if(folderKinds[kind]){
    const folderSet = new Set(folders);
    folders.forEach((f, fi) => {
      n++;
      const subRules = rules.filter(rl => rl && rl.folder === f);
      const subItems = subRules.length
        ? subRules.map((rl, ri) => ({
            id: rl.id ? ('rule:' + rl.id) : ('idx:' + rules.indexOf(rl)),
            t: ruleDisplayName(rl, ri),
            on: rl.enabled !== false,
            dis: locked,
            why: lockedWhy,
            keepOpen: true,
          }))
        : [{ id:'__empty_f', t:t('rule.empty_folder'), dis:true }];
      out.push({ id:'__folder:' + fi, t:t('rule.fallback_n', { n: n }) + ': ' + f, dis:locked, why:lockedWhy, sub:subItems });
    });
    rules.forEach((rl, i) => {
      if(rl && rl.folder && folderSet.has(rl.folder)) return;
      n++;
      out.push({
        id: rl.id ? ('rule:' + rl.id) : ('idx:' + i),
        t: t('rule.fallback_n', { n: n }) + ': ' + ruleDisplayName(rl, i),
        on: rl.enabled !== false,
        dis: locked,
        why: lockedWhy,
        keepOpen: true,
      });
    });
  } else {
    rules.forEach((rl, i) => {
      n++;
      const on = (kind === 'throttle') ? (i === activeIndex) : (rl.enabled !== false);
      out.push({
        id: (kind !== 'throttle' && rl && rl.id) ? ('rule:' + rl.id) : ('idx:' + i),
        t: t('rule.fallback_n', { n: n }) + ': ' + ruleDisplayName(rl, i),
        on: on,
        dis: locked,
        why: lockedWhy,
        keepOpen: true,
      });
    });
  }
  if(!n) out.push({ id:'__empty', t:t('rule.empty_list'), dis:true });

  out.push({ sep:true });
  out.push({ id:'__add', t:t('rule.add_rule'), k: meta.addShortcut || '' });
  out.push({ id:'__manage', t:t('rule.manage_rules'), k: meta.manageShortcut || '' });
  return out;
}

function notifyRuleMenuChanged(){
  try{ if(typeof refreshQuickIcons === 'function') refreshQuickIcons(); }catch(e){}
  if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
}

async function toggleRuleItem(kind, id){
  const isRuleId = id.startsWith('rule:');
  const targetId = isRuleId ? id.slice(5) : '';
  const targetIdx = id.startsWith('idx:') ? parseInt(id.slice(4), 10) : -1;
  const findTarget = (arr) => {
    if(!Array.isArray(arr)) return null;
    if(isRuleId) return arr.find(x => x && String(x.id) === targetId) || null;
    return (targetIdx >= 0 && targetIdx < arr.length) ? arr[targetIdx] : null;
  };
  try{
    if(kind === 'gateway'){
      const r = await fetch(CORE + '/api/gateway', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      const target = findTarget(j.gateways);
      if(!target) return;
      target.enabled = !target.enabled;
      const pr = await fetch(CORE + '/api/gateway', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j) });
      if(!pr.ok) throw new Error('HTTP ' + pr.status);
      notifyRuleMenuChanged();
      toast(t(target.enabled ? 'rule.enabled_item' : 'rule.disabled_item', { name: ruleDisplayName(target, 0) }));
      return;
    }
    if(kind === 'mirror' || kind === 'script'){
      const r = await fetch(CORE + '/api/interceptors', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      const allRules = Array.isArray(j.rules) ? j.rules : [];
      const kindRules = allRules.filter(x => x && x.kind === kind);
      const target = isRuleId ? findTarget(allRules) : findTarget(kindRules);
      if(!target) return;
      target.enabled = (target.enabled === false);
      const pr = await fetch(CORE + '/api/interceptors', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify({ rules: allRules }) });
      if(!pr.ok) throw new Error('HTTP ' + pr.status);
      notifyRuleMenuChanged();
      toast(t(target.enabled ? 'rule.enabled_item' : 'rule.disabled_item', { name: ruleDisplayName(target, 0) }));
      return;
    }
    if(kind === 'rewrite'){
      const r = await fetch(CORE + '/api/rules', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const rules = await r.json();
      const target = findTarget(rules);
      if(!target) return;
      target.enabled = (target.enabled === false);
      const pr = await fetch(CORE + '/api/rules', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(rules) });
      if(!pr.ok) throw new Error('HTTP ' + pr.status);
      if(typeof state === 'object' && state && Array.isArray(state.rules)){
        state.rules = rules;
        if(typeof renderRules === 'function') try{ renderRules(); }catch(e){}
      }
      notifyRuleMenuChanged();
      toast(t(target.enabled ? 'rule.enabled_item' : 'rule.disabled_item', { name: ruleDisplayName(target, 0) }));
      return;
    }
    if(kind === 'breakpoint'){
      const r = await fetch(CORE + '/api/breakpoints', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      const target = findTarget(j.items);
      if(!target) return;
      target.enabled = (target.enabled === false);
      const pr = await fetch(CORE + '/api/breakpoints', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j) });
      if(!pr.ok) throw new Error('HTTP ' + pr.status);
      if(typeof state === 'object' && state && state.bp){
        state.bp.items = j.items;
      }
      notifyRuleMenuChanged();
      toast(t(target.enabled ? 'rule.enabled_item' : 'rule.disabled_item', { name: ruleDisplayName(target, 0) }));
      return;
    }
    if(kind === 'throttle'){
      const r = await fetch(CORE + '/api/throttle', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      const profiles = Array.isArray(j.profiles) ? j.profiles : [];
      if(targetIdx < 0 || targetIdx >= profiles.length) return;
      const want = j.index !== targetIdx;
      j.index = want ? targetIdx : -1;
      const pr = await fetch(CORE + '/api/throttle', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j) });
      if(!pr.ok) throw new Error('HTTP ' + pr.status);
      notifyRuleMenuChanged();
      toast(t(want ? 'rule.enabled_item' : 'rule.disabled_item', { name: ruleDisplayName(profiles[targetIdx], targetIdx) }));
      return;
    }
    if(kind === 'hosts'){
      const r = await fetch(CORE + '/api/hosts', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      const target = findTarget(j.profiles);
      if(!target) return;
      target.enabled = (target.enabled === false);
      const pr = await fetch(CORE + '/api/hosts', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j) });
      if(!pr.ok) throw new Error('HTTP ' + pr.status);
      notifyRuleMenuChanged();
      toast(t(target.enabled ? 'rule.enabled_item' : 'rule.disabled_item', { name: ruleDisplayName(target, 0) }));
      return;
    }
    if(kind === 'reverseproxy'){
      const r = await fetch(CORE + '/api/reverseproxy', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      const target = findTarget(j.rules);
      if(!target) return;
      target.enabled = (target.enabled === false);
      const pr = await fetch(CORE + '/api/reverseproxy', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j) });
      if(!pr.ok) throw new Error('HTTP ' + pr.status);
      notifyRuleMenuChanged();
      toast(t(target.enabled ? 'rule.enabled_item' : 'rule.disabled_item', { name: ruleDisplayName(target, 0) }));
      return;
    }
  }catch(err){
    toast(t('rule.toggle_fail_msg', { msg: (err && err.message || err) }));
  }
}

// ruleSubAction 处理二级/三级子菜单点击。
async function ruleSubAction(kind, id){
  const meta = RULE_META[kind];
  if(!meta) return;
  if(id === '__manage'){ openRuleWindow(kind); return; }
  if(id === '__add'){
    const stampKeys = ['qing.gw.new', 'qing.bp.new', 'qing.mirror.add'];
    const useStamp = stampKeys.indexOf(meta.addKey) >= 0;
    const noIntentKeys = ['qing.rewrite.add', 'qing.rp.add'];
    if(noIntentKeys.indexOf(meta.addKey) < 0){
      try{
        localStorage.setItem(meta.addKey, useStamp ? String(Date.now()) : '1');
      }catch(e){}
    }
    openRuleWindow(kind);
    return;
  }
  if(id === '__toggle'){
    await toggleRuleEngine(kind);
    return;
  }
  if(id.startsWith('rule:') || id.startsWith('idx:')){
    await toggleRuleItem(kind, id);
  }
}

function openRuleWindow(kind){
  const meta = RULE_META[kind];
  if(!meta) return;
  if(kind === 'reverseproxy'){ openToolWindow('reverseproxy'); return; }
  if(kind === 'hosts'){
    if(typeof window.openHostsWindow === 'function'){
      try{ if(window.openHostsWindow()) return; }catch(e){}
    }
    toast(t('win.open_desktop_only', { label: t('rule.label.hosts') }));
    return;
  }
  // 断点有既有包装函数；其余规则窗口都是 Go 侧裸 Bind（window.openXxxWindow），
  // 统一走 openNativeWin 守卫，避免调用不存在的名字。
  if(kind === 'breakpoint'){ if(typeof openBreakpointWin === 'function') openBreakpointWin(); return; }
  const bind = {
    mirror: 'openMirrorWindow',
    script: 'openScriptWindow',
    gateway: 'openGatewayWindow',
    rewrite: 'openRewriteWindow',
    throttle: 'openThrottleWindow',
  }[kind];
  if(!bind){ toast(t('rule.unknown_kind', { kind: kind })); return; }
  openNativeWin(bind, meta.label);
}

async function toggleRuleEngine(kind){
  try{
    if(kind === 'gateway'){
      const r = await fetch(CORE + '/api/gateway', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      j.enabled = !j.enabled;
      const pr = await fetch(CORE + '/api/gateway', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j) });
      if(!pr.ok){ toast(t('io.switch_failed_msg', { msg: 'HTTP ' + pr.status })); return; }
      state.gwQuickOn = !!j.enabled;
      _ruleEnabledCache.gateway = !!j.enabled;
      // ：同步顶栏（同上，开关类状态必须收敛到图标）
      try{ if(typeof refreshQuickIcons === 'function') refreshQuickIcons(); }catch(e){}
      if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
      toast(t(j.enabled ? 'rule.state_enabled' : 'rule.state_disabled', { label: t('rule.label.gateway') }));
      return;
    }
    if(kind === 'mirror' || kind === 'script'){
      const r = await fetch(CORE + '/api/interceptors', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      const cfg = j.config || {};
      const field = kind === 'mirror' ? 'mirrorEnabled' : 'scriptEnabled';
      cfg[field] = !cfg[field];
      const pr = await fetch(CORE + '/api/interceptors', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify({ config: cfg }) });
      if(!pr.ok){ toast(t('io.switch_failed_msg', { msg: 'HTTP ' + pr.status })); return; }
      _ruleEnabledCache[kind] = !!cfg[field];
      try{
        if(kind === 'mirror'){
          const tbM = document.getElementById('tbMirror');
          if(tbM){
            tbM.classList.toggle('on', !!cfg[field]);
            tbM.dataset.tip = t(cfg[field] ? 'rule.state_enabled' : 'rule.state_disabled', { label: t('rule.label.mirror') });
          }
        } else {
          const tbS = document.getElementById('tbScript');
          if(tbS){
            tbS.classList.toggle('on', !!cfg[field]);
            tbS.dataset.tip = t(cfg[field] ? 'rule.state_enabled' : 'rule.state_disabled', { label: t('rule.label.script') });
          }
        }
        if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      }catch(e){}
      if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
      toast(t(cfg[field] ? 'rule.state_enabled' : 'rule.state_disabled', { label: t(kind === 'mirror' ? 'rule.label.mirror' : 'rule.label.script') }));
      return;
    }
    if(kind === 'breakpoint'){
      const r = await fetch(CORE + '/api/breakpoints', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      j.enabled = !j.enabled;
      const pr = await fetch(CORE + '/api/breakpoints', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j) });
      if(!pr.ok){ toast(t('io.switch_failed_msg', { msg: 'HTTP ' + pr.status })); return; }
      try{
        state.bp = state.bp || {};
        state.bp.enabled = !!j.enabled;
        _ruleEnabledCache.breakpoint = !!j.enabled;
        const tbB = document.getElementById('tbBreakpoint');
        if(tbB){
          tbB.classList.toggle('on', !!j.enabled);
          tbB.dataset.tip = t(j.enabled ? 'rule.state_enabled' : 'rule.state_disabled', { label: t('rule.label.breakpoint') });
        }
        if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      }catch(e){}
      if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
      toast(t(j.enabled ? 'rule.state_enabled' : 'rule.state_disabled', { label: t('rule.label.breakpoint') }));
      return;
    }
    if(kind === 'throttle'){
      const r = await fetch(CORE + '/api/throttle', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      j.enabled = !j.enabled;
      const pr = await fetch(CORE + '/api/throttle', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j) });
      if(!pr.ok){ toast(t('io.switch_failed_msg', { msg: 'HTTP ' + pr.status })); return; }
      try{
        state.thEnabled = !!j.enabled;
        _ruleEnabledCache.throttle = !!j.enabled;
        const tbTh = document.getElementById('tbThrottle');
        if(tbTh){
          tbTh.classList.toggle('on', !!j.enabled);
          tbTh.dataset.tip = t(j.enabled ? 'rule.speed_enabled' : 'rule.speed_disabled');
        }
        if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      }catch(e){}
      if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
      toast(t(j.enabled ? 'rule.state_enabled' : 'rule.state_disabled', { label: t('rule.label.throttle') }));
      return;
    }
    if(kind === 'hosts'){
      const r = await fetch(CORE + '/api/hosts', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      j.enabled = !j.enabled;
      const pr = await fetch(CORE + '/api/hosts', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j) });
      if(!pr.ok){
        let em = 'HTTP ' + pr.status;
        try{ const ej = await pr.json(); if(ej && (ej.error || ej.message)) em = ej.error || ej.message; }catch(e){}
        toast(t('io.switch_failed_msg', { msg: em }));
        return;
      }
      _ruleEnabledCache.hosts = !!j.enabled;
      if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
      toast(t(j.enabled ? 'rule.state_enabled' : 'rule.state_disabled', { label: t('rule.label.hosts') }));
      return;
    }
    if(kind === 'reverseproxy'){
      const r = await fetch(CORE + '/api/reverseproxy', { cache:'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const j = await r.json();
      j.enabled = !j.enabled;
      const pr = await fetch(CORE + '/api/reverseproxy', { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(j) });
      if(!pr.ok) throw new Error('HTTP ' + pr.status);
      const d = await pr.json();
      if(d && d.ok === false){ toast(d.error || t('io.switch_failed')); return; }
      _ruleEnabledCache.reverseproxy = !!j.enabled;
      try{
        if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      }catch(e){}
      if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
      toast(t(j.enabled ? 'rule.state_enabled' : 'rule.state_disabled', { label: t('rule.label.reverseproxy') }));
      return;
    }
    if(kind === 'rewrite'){
      const cr = await fetch(CORE + '/api/rewrite/config', { cache:'no-store' });
      if(!cr.ok) throw new Error('HTTP ' + cr.status);
      const cj = await cr.json();
      const next = !(cj && cj.enabled);
      const pr = await fetch(CORE + '/api/rewrite/config', {
        method:'PUT', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ enabled: next }),
      });
      if(!pr.ok){ toast(t('io.switch_failed_msg', { msg: 'HTTP ' + pr.status })); return; }
      try{
        state.rwEnabled = !!next;
        _ruleEnabledCache.rewrite = !!next;
        const tbR = document.getElementById('tbRewrite');
        if(tbR){
          tbR.classList.toggle('on', !!next);
          tbR.dataset.tip = t(next ? 'rule.state_enabled' : 'rule.state_disabled', { label: t('rule.label.rewrite') });
        }
        if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      }catch(e){}
      if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
      toast(t(next ? 'rule.state_enabled' : 'rule.state_disabled', { label: t('win.title.rewritewin') }));
      return;
    }
  }catch(e){ toast(t('io.switch_failed_msg', { msg: (e.message || e) })); }
}
