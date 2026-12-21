// ---------- 会话右键菜单：收藏 / 新建书签 / 取消书签 ----------
// 书签数据落在「工作台 → 书签」的文件夹里（只存域名）；「取消书签」按当前会话的域名摘除。
// 新建书签改用**页内命名弹窗**（原来是 window.prompt —— WebView2 是否支持无法自验，见 SKILL 第 9 节）。
// ==================== 右键菜单：能力判定（CAP）与统一渲染====================
// 用户定板口径：
// · 对象维度（这一行/这一项现在能不能做）不成立 -> 整项不渲染
// · 环境维度（内核离线 / 无桌面壳 / 总开关关闭）不成立 -> 渲染为置灰 + data-why，点击 toast 原因
// · 永久不支持（产品没做 / 平台限制） -> 置灰 + data-why + toast
// · 过滤后一项都不剩 -> 整个菜单不弹
// CAP 在右键瞬间算一次；**禁止在 CAP 里发任何网络请求**（flowWithBody / gwQuickLoad 之类一律不进）。
function menuShellCaps(){
  const has = (n) => { try{ return typeof window[n] === 'function'; }catch(e){ return false; } };
  return {
    intercept: has('openMirrorWindow') || has('openScriptWindow'), // 镜像 / 脚本
    mirror:    has('openMirrorWindow'),
    script:    has('openScriptWindow'),
    gateway:   has('openGatewayWindow'),
    qr:        has('openQRWindow'),
    ai:        has('openAIWindow'),
    detail:    has('openDetailWindow'),
  };
}
function menuEsc(s){ return qEsc(s); }
// 单项：when 决定「是否出现」（对象维度），env 决定「是否置灰」（环境维度），disabled 表示永久不支持。
function menuItemVisible(it, cap){
  if(it.sep) return false;
  return it.always ? true : (it.when ? !!it.when(cap) : false);
}
function menuItemDisabled(it, cap){
  if(it.disabled) return true;
  if(it.env) return !it.env(cap);
  return false;
}
function menuHasVisible(items, cap){
  return (items || []).some(it => menuItemVisible(it, cap));
}
var MENU_SEP = '<div class="sep"></div>';
function menuRender(items, cap, opt){
  opt = opt || {};
  const cls = opt.cls || 'item';
  const scCls = opt.scClass || 'arrow';
  const disCls = opt.disClass || 'disabled';
  const rows = [];
  let any = false, anyDis = false;
  (items || []).forEach(it => {
    if(!it) return;                        // spec 里用 null 表示「本状态不出现」
    if(it.sep){ rows.push(MENU_SEP); return; }
    // ：每项必须声明 when（对象维度）或 always（与上下文无关）。
    // 漏写的项会被记进 __menuUndeclared，assert_menu_when_1106 会把它判红 —— 防「新增菜单又忘了条件」。
    if(it.always !== true && typeof it.when !== 'function'){
      (window.__menuUndeclared = window.__menuUndeclared || []).push(String(it.label || it.act || '?'));
    }
    if(!menuItemVisible(it, cap)) return;
    any = true;
    const dis = menuItemDisabled(it, cap);
    if(dis) anyDis = true;
    let attrs = '';
    const a = it.attr || {};
    Object.keys(a).forEach(k => { attrs += ' ' + k + '="' + menuEsc(a[k]) + '"'; });
    if(it.style) attrs += ' style="' + menuEsc(it.style) + '"'; // ssot-allow: 菜单项动态属性透传
    if(dis){
      const _w = it.why || it.title || '';
      if(_w){
        attrs += ' data-why="' + menuEsc(_w) + '"';
        attrs += ' title="' + menuEsc(_w) + '"';
      }
    } else if(it.title){
      attrs += ' title="' + menuEsc(it.title) + '"';
    }
    let inner = '';
    if(!opt.noTick && !it.noTick) inner += '<span class="tick">' + menuEsc(it.tick || '') + '</span>';
    inner += opt.rawLabel ? menuEsc(it.label) : ('<span>' + menuEsc(it.label) + '</span>');
    // ：二级菜单父项的行尾箭头 —— 全项目只此一种写法：
    // 有快捷键时输出 `Ctrl+M ›`，没有就只输出 `›`；旧的三种写法（快捷键槽里塞 ▶ / 塞 › / 把 › 拼进 label）已统一到这里。
    // ：箭头 span 的 class 从 `sub` 改成 `chev` —— `sub` 会被 `.colmenu .sub{display:none}`（子菜单面板规则）连带隐藏。
    const scText = it.sc ? (window.QPLAT ? QPLAT.formatShortcut(it.sc) : it.sc) : '';
    if(it.sub){
      inner += '<span class="tail">'
        + (scText ? '<span class="' + scCls + '">' + menuEsc(scText) + '</span>' : '')
        + '<span class="chev">›</span></span>';
    } else if(scText){
      inner += '<span class="' + scCls + '">' + menuEsc(scText) + '</span>';
    }
    rows.push('<div class="' + cls + (it.cls ? ' ' + it.cls : '') + (dis ? ' ' + disCls : '') + '"' + attrs + '>' + inner + '</div>');
  });
  const out = [];
  rows.forEach(h => {
    if(h === MENU_SEP){ if(out.length && out[out.length-1] !== MENU_SEP) out.push(h); return; }
    out.push(h);
  });
  while(out.length && out[out.length-1] === MENU_SEP) out.pop();
  return { html: out.join(''), any: any, anyDisabled: anyDis };
}
// 复制 › 子菜单：字段没值就不出现（对象维度），备注为空也隐藏。
function flowCopyField(f, k){
  if(!f) return '';
  if(k === 'url') return flowURL(f) || f.url || '';
  if(k === 'domain') return flowHost(f) || '';
  if(k === 'path') return flowPath(f) || '';
  if(k === 'serverIp') return f.serverIP || '';
  if(k === 'clientIp') return f.clientIP || '';
  if(k === 'serverAddr') return f.serverIP ? (f.serverIP + (f.serverPort ? ':' + f.serverPort : '')) : '';
  if(k === 'clientAddr') return f.clientAddr || (f.clientIP ? (f.clientIP + (f.clientPort ? ':' + f.clientPort : '')) : '');
  if(k === 'line') return flowRowText(f) || '';
  if(k === 'remark') return f.remark || '';
  return '';
}
// 按当前可见列表顺序返回已选中的会话；无多选或不可见时兜底当前右键会话。
function selectedVisibleFlows(){
  let rows = [];
  try{ rows = (typeof sortedFlows === 'function' ? sortedFlows() : (state.flows || [])); }catch(e){ rows = []; }
  try{ rows = rows.filter(typeof passFilter === 'function' ? passFilter : function(){ return true; }); }catch(e){}
  const sel = state.selectedIds || new Set();
  const bid = currentBatchId();
  const list = [];
  for(const x of rows){
    if(sel.has(x.id)) list.push(rememberFlowSource(x, bid));
  }
  if(!list.length){
    const cur = curFlow();
    if(cur) list.push(cur);
  }
  return list;
}
function uniqueFlowHosts(flows){
  const seen = new Set();
  const hosts = [];
  (flows || []).forEach(function(x){
    const h = flowHost(x);
    if(h && !seen.has(h)){ seen.add(h); hosts.push(h); }
  });
  return hosts;
}
function isHostBookmarked(host){
  const d = normDomain(host);
  return !!d && workFolders('bm').some(fo => fo.items.some(it => it.domain === d));
}
function flowMenuCap(f){
  let flows = selectedVisibleFlows();
  if(!flows.length && f) flows = [f];
  const primary = f || flows[0] || null;
  const multi = flows.length;
  const isMulti = multi > 1;
  const url = primary ? (flowURL(primary) || primary.url || '') : '';
  const hosts = uniqueFlowHosts(flows);
  const http = flows.some(function(x){ return /^https?:\/\//i.test(flowURL(x) || x.url || ''); });
  const replayable = flows.some(function(x){ return replayBlockReason(x) === ''; });
  const isWebSocket = !!(f && f.isWebSocket);
  const fReqCT = String((primary && (primary.reqContentType || headerVal(primary.reqHeaders, 'Content-Type'))) || '').toLowerCase();
  const fRespCT = String((primary && (primary.respContentType || headerVal(primary.respHeaders, 'Content-Type'))) || '').toLowerCase();
  const isGrpc = !!(primary && (primary.isGrpc || fReqCT.indexOf('grpc') >= 0 || fRespCT.indexOf('grpc') >= 0));
  const isProtobuf = !!(primary && (fReqCT.indexOf('protobuf') >= 0 || fRespCT.indexOf('protobuf') >= 0));
  const bookmarked = isMulti
    ? (hosts.length > 0 && hosts.every(isHostBookmarked))
    : (primary ? isBookmarked(primary) : false);
  return {
    f: primary,
    flows: flows,
    env: { coreOnline: !!state.coreOnline, shell: menuShellCaps() },
    flow: primary ? {
      http: http, url: url, host: hosts[0] || '', hosts: hosts,
      replayable: replayable,
      isWebSocket: isWebSocket,
      isGrpc: isGrpc,
      isProtobuf: isProtobuf,
      collected: isCollected(primary),
      bookmarked: bookmarked,
    } : null,
    multi: multi,
    isMulti: isMulti,
  };
}
// —— 子菜单 spec ——
function flowSubSpec(mode, cap){
  const flows = (cap && cap.flows) || (cap && cap.f ? [cap.f] : []);
  const isMulti = !!(cap && cap.isMulti);
  if(mode === 'copy'){
    const rows = [['url','URL'],['domain',QI18N.t('fx.domain')],['path',QI18N.t('fc.path')],['serverIp',QI18N.t('fc.server_ip')],['clientIp',QI18N.t('fl.find_client')],
                  ['serverAddr',QI18N.t('fx.server_addr')],['clientAddr',QI18N.t('fx.client_addr')],['line',QI18N.t('fx.line')],['remark',QI18N.t('fl.find_note')],['summary',QI18N.t('fx.summary')]];
    return rows.map(function(p){
      const k = p[0], label = p[1];
      return {
        label: label,
        attr: { 'data-cp': k },
        when: (k === 'summary')
          ? function(c){ return !!(c.flows && c.flows.length); }
          : function(c){ return (c.flows || []).some(function(x){ return !!flowCopyField(x, k); }); }
      };
    });
  }
  if(mode === 'select'){
    return [{ label:QI18N.t('fx.select_all'), attr:{'data-sl':'all'}, always:true },
            { label:QI18N.t('fx.select_invert'), attr:{'data-sl':'invert'}, always:true },
            { label:QI18N.t('fx.select_same_host'), attr:{'data-sl':'samehost'}, always:true }];
  }
  if(mode === 'export'){
    return [
      { label:'HAR', attr:{'data-ex':'har'}, always:true, env:function(c){ return c.env.coreOnline; }, why:QI18N.t('fx.core_offline_export') },
      { label:QI18N.t('fx.flow_archive'), attr:{'data-ex':'flow'}, always:true, env:function(c){ return c.env.coreOnline; }, why:QI18N.t('fx.core_offline_export') },
      { label: isMulti ? QI18N.t('fx.batch_json_body') : QI18N.t('fx.single_json_body'), attr:{'data-ex':'one'}, always:true },
    ];
  }
  if(mode === 'addto'){
    // 每个收藏夹各自判重：多选时仅当全部选中会话都已在夹内才勾选置灰，混合态允许一键补全未收藏项。
    const favItems = workFolders('fav').map(function(fo){
      const on = flows.length > 0 && flows.every(function(x){ return isCollectedIn(x, fo.id); });
      return { label: fo.name, attr:{ 'data-at': fo.id === 'fav:my' ? 'fav' : fo.id, 'data-favfolder': fo.id },
               always:true, tick: on ? '✓' : '', disabled: on,
               why: isMulti ? QI18N.t('fx.all_in_fav', { name: fo.name }) : QI18N.t('fx.already_in_fav', { name: fo.name }) };
    });
    favItems.push({ sep:true });
    favItems.push({ label:QI18N.t('fx.api_collection'), attr:{ 'data-at':'rest-coll' }, always:true });
    return favItems;
  }
  if(mode === 'view'){
    const qrOk = !!(cap && cap.flow && cap.flow.http && cap.env.shell.qr);
    return [
      { label:'URL', attr:{'data-fa':'viewurl'}, sc:'Ctrl+U', always:true, disabled:true, why:QI18N.t('fx.view_url_todo') },
      { label:QI18N.t('fx.codegen'), attr:{'data-fa':'codegen'}, sc:'Alt+S', always:true },
      { label:QI18N.t('fx.qr'), attr:{'data-fa':'qrview'}, sc:'Alt+U', always:true, disabled: !qrOk, why:QI18N.t('fx.no_qr_win') },
    ];
  }
  if(mode === 'sslproxy'){
    const ok = !!(cap && cap.flow && cap.flow.hosts && cap.flow.hosts.length);
    return [{
      label: isMulti ? QI18N.t('fx.bypass_hosts') : QI18N.t('fx.bypass_host'),
      attr:{'data-fa':'sslskip'}, always:true, disabled: !ok,
      why: isMulti ? QI18N.t('fx.no_hosts_multi') : QI18N.t('fx.no_host_single')
    }];
  }
  if(mode === 'gateway'){
    const ok = !!(cap && cap.env.shell.gateway);
    return [
      { label:QI18N.t('fx.new_rule'), attr:{'data-fa':'gwnew'}, sc:(window.QSC ? QSC.getTextPlain('rule.gateway.add') : 'Shift+Alt+G'), always:true, disabled: !ok, why:QI18N.t('fx.no_gw_win') },
      { label:QI18N.t('fx.manage_rules'), attr:{'data-fa':'gwmanage'}, sc:(window.QSC ? QSC.getTextPlain('rule.gateway.manage') : 'Alt+G'), always:true, disabled: !ok, why:QI18N.t('fx.no_gw_win') },
    ];
  }
  if(mode === 'rewrite'){
    return (typeof RE_TYPES !== 'undefined' ? RE_TYPES : []).map(function(t){
      return { label: t.name, attr:{'data-fa':'rw:'+t.id}, always:true,
               disabled: t.ready === false, why:QI18N.t('fx.rewrite_not_ready') };
    });
  }
  return [];
}
// —— 一级菜单 spec ——
function flowMenuSpec(cap){
  const S = (mode) => function(c){ return menuHasVisible(flowSubSpec(mode, c), c); };
  const isMulti = !!(cap && cap.isMulti);
  const singleWhy = QI18N.t('fx.single_only');
  const hasHosts = !!(cap && cap.flow && cap.flow.hosts && cap.flow.hosts.length);
  return [
    { label:QI18N.t('fx.copy_curl'), attr:{'data-flowact':'curl'}, sc:(window.QSC ? QSC.getTextPlain('flow.copyCurl') : 'Ctrl+Shift+C'), when:function(c){ return !!(c.flow && c.flow.http); } },
    { label:QI18N.t('common.copy'), attr:{'data-flowact':'copy'}, sub:true, when:S('copy') },
    { label:QI18N.t('fx.select'), attr:{'data-flowact':'select'}, sub:true, when:S('select') },
    { label:QI18N.t('fx.view'), attr:{'data-flowact':'view'}, sub:true,
      when:function(c){ return c.isMulti ? !!(c.flows && c.flows.length) : S('view')(c); },
      disabled: isMulti, why: isMulti ? singleWhy : '' },
    { label:QI18N.t('fx.diff'), attr:{'data-flowact':'diff'}, sub:true, always:true, disabled:true, why:QI18N.t('fx.diff_todo') },
    { label:QI18N.t('fx.export'), attr:{'data-flowact':'export'}, sub:true, when:S('export') },
    { sep:true },
    { label: (cap && !cap.isMulti && cap.flow && cap.flow.isWebSocket && !cap.flow.replayable) ? QI18N.t('rws.open_ws_in_wb') : QI18N.t('fx.edit'), attr:{'data-flowact':'replayedit'}, sc:(window.QSC ? QSC.getTextPlain('flow.editResend') : 'Ctrl+Shift+Enter'),
      when:function(c){ return c.isMulti ? !!(c.flows && c.flows.length) : !!(c.flow && (c.flow.replayable || c.flow.isWebSocket)); },
      disabled: isMulti,
      env:function(c){ return c.env.coreOnline; },
      why: isMulti ? singleWhy : QI18N.t('fx.core_offline_resend') },
    { label:QI18N.t('fa.resend'), attr:{'data-flowact':'replay'}, sub:true, when:function(c){ return !!(c.flow && c.flow.replayable); },
      env:function(c){ return c.env.coreOnline; }, why:QI18N.t('fx.core_offline_resend') },
    { label:QI18N.t('fx.replay_grpc'), attr:{'data-flowact':'replaygrpc'},
      when:function(c){ return !c.isMulti && !!(c.flow && c.flow.isGrpc); } },
    { label:QI18N.t('fx.send_proto_lab'), attr:{'data-flowact':'protolab'},
      when:function(c){ return !c.isMulti && !!(c.flow && (c.flow.isGrpc || c.flow.isProtobuf)); } },
    { label:QI18N.t('fx.add_remark'), attr:{'data-flowact':'remark'}, when:function(c){ return !!(c.flows && c.flows.length); } },
    { sep:true },
    { label:QI18N.t('fx.ssl_proxy'), attr:{'data-flowact':'sslproxy'}, sub:true, when:S('sslproxy') },
    { label:QI18N.t('fl.itc_mirror'), attr:{'data-flowact':'mirror'}, always:true, disabled: isMulti,
      env:function(c){ return c.env.shell.intercept; },
      why: isMulti ? singleWhy : QI18N.t('fx.no_itc_win') },
    { label:QI18N.t('fl.itc_gate'), attr:{'data-flowact':'gateway'}, sub:true,
      when:S('gateway') },
    { label:QI18N.t('fl.itc_script'), attr:{'data-flowact':'script'}, always:true, disabled: isMulti,
      env:function(c){ return c.env.shell.intercept; },
      why: isMulti ? singleWhy : QI18N.t('fx.no_itc_win') },
    { label:QI18N.t('fl.itc_rewrite'), attr:{'data-flowact':'rewrite'}, sub:true,
      when:function(c){ return c.isMulti ? !!(c.flows && c.flows.length) : S('rewrite')(c); },
      disabled: isMulti, why: isMulti ? singleWhy : '' },
    { label:QI18N.t('fl.itc_breakpoint'), attr:{'data-flowact':'breakpoint'},
      when:function(c){ return !!(c.flows && c.flows.length); },
      disabled: isMulti, why: isMulti ? singleWhy : '' },
    { label:QI18N.t('fx.ai_action'), attr:{'data-flowact':'ai'}, sc:(window.QSC ? QSC.getTextPlain('flow.ai') : 'Ctrl+Shift+I'), always:true, env:function(c){ return c.env.shell.ai; }, why:QI18N.t('fx.no_ai_win') },
    { sep:true },
    { label:QI18N.t('fl.find_highlight'), attr:{'data-flowact':'highlight'}, sub:true, always:true },
    { label: (cap && cap.flow && cap.flow.bookmarked) ? QI18N.t('fx.remove_bookmark') : QI18N.t('fx.add_bookmark'),
      attr:{'data-flowact':'bookmark','data-mode':(cap && cap.flow && cap.flow.bookmarked) ? 'clear' : 'add'},
      always:true, disabled: isMulti && !hasHosts, why: (isMulti && !hasHosts) ? QI18N.t('fx.no_hosts_multi') : '' },
    { label:QI18N.t('fx.add_to'), attr:{'data-flowact':'addto'}, sub:true, always:true },
    { sep:true },
    { label:QI18N.t('common.delete'), attr:{'data-flowact':'del'}, sc:'Delete', always:true },
  ];
}
function updateFlowMenu(){
  // ：旧的「先渲染静态项、再逐项 toggle disabled」已废弃。
  // 现在由 showFlowMenu 用 CAP + flowMenuSpec 重建（见下）。
}

// syncThemeButtons 把「当前主题模式」反映到设置面板的外观模式分段控件（接入 syncTabIndicator）。
// 主题状态被多处写入（顶栏按钮、菜单、内核配置回填），所以同步只保留这一个出口。
function syncThemeButtons(animate){
  const row = $('#themeRow'); if(!row) return;
  row.querySelectorAll('.theme-btn').forEach(b => {
    const on = b.dataset.theme === themeMode;
    b.classList.toggle('on', on);
    b.setAttribute('aria-pressed', on ? 'true' : 'false');
  });
  if(typeof syncTabIndicator === 'function'){
    syncTabIndicator(row, { variant: 'seg', activeSel: '.theme-btn.on', keyAttr: 'data-theme', animate: !!animate });
  }
}
// syncLayoutBtn 同步设置面板的「界面布局」下拉框。
function syncLayoutBtn(){
  const sel = $('#setLayout');
  if(!sel) return;
  const val = state.layout === 'vertical' ? 'vertical' : 'horizontal';
  if(sel.value !== val) sel.value = val;
  if(typeof qsSyncEl === 'function') qsSyncEl(sel);
}

// 动效档位（跟随系统 / 完整 / 节能 / 减弱）只改写 --m-* 令牌，不复制第二套关键帧。
const MOTION_KEY = 'qing.motion';
const _motionMQ = (typeof window !== 'undefined' && window.matchMedia) ? window.matchMedia('(prefers-reduced-motion: reduce)') : null;
function sysPrefersReducedMotion(){
  return !!(_motionMQ && _motionMQ.matches);
}
function syncMotionButtons(){
  const sel = $('#setMotion');
  const cur = document.body.dataset.motion || 'system';
  if(sel){
    if(sel.value !== cur) sel.value = cur;
    if(typeof qsSyncEl === 'function') qsSyncEl(sel);
  }
  const hint = $('#motionSysHint');
  if(hint){
    const sysOff = (cur === 'system') && sysPrefersReducedMotion();
    hint.textContent = sysOff ? QI18N.t('fx.motion_sys_off_hint') : '';
    hint.hidden = !sysOff;
  }
}
// applyMotionMode 把档位落到 body 并（可选）持久化：独立子窗靠 storage 事件重放同一入口，
// 不各自解析 localStorage，避免两处判定分叉。
function applyMotionMode(mode, persist){
  if(mode !== 'full' && mode !== 'eco' && mode !== 'reduced') mode = 'system';
  const eff = mode === 'system' ? (sysPrefersReducedMotion() ? 'reduced' : 'full') : mode;
  document.body.dataset.motion = mode;
  document.body.classList.toggle('motion-eco', eff === 'eco');
  document.body.classList.toggle('motion-reduced', eff === 'reduced');
  if(persist){ try{ localStorage.setItem(MOTION_KEY, mode); }catch(e){} }
  syncMotionButtons();
  return mode;
}
(function(){
  const sel = $('#setMotion');
  if(sel) sel.addEventListener('change', ()=>{
    const mode = applyMotionMode(sel.value, true);
    const label = mode === 'system' ? QI18N.t('fx.motion_system') : (mode === 'eco' ? QI18N.t('fx.motion_eco') : (mode === 'reduced' ? QI18N.t('fx.motion_reduced') : QI18N.t('fx.motion_full')));
    if(typeof toast === 'function') toast(label);
  });
  window.addEventListener('storage', (e)=>{ if(e && e.key === MOTION_KEY) applyMotionMode(e.newValue || 'system', false); });
  if(_motionMQ){
    const onSysChange = ()=>{ if((document.body.dataset.motion || 'system') === 'system') applyMotionMode('system', false); };
    if(typeof _motionMQ.addEventListener === 'function') _motionMQ.addEventListener('change', onSysChange);
    else if(typeof _motionMQ.addListener === 'function') _motionMQ.addListener(onSysChange);
  }
  let saved = 'system';
  try{ saved = localStorage.getItem(MOTION_KEY) || 'system'; }catch(e){}
  applyMotionMode(saved, false);
})();
// 调试页「AI 操作」入口：把当前选中的会话（单条也可）交给独立 AI 助手窗口。
// 跨窗口 handoff 沿用详情窗口的范式：主窗口把选中列表写进 localStorage
// （qing.ai.flowIds），AI 窗口首次加载 / storage 事件读取 —— 无需额外 IPC。
// 宿主函数 window.openAIWindow 由桌面壳提供；headless / 普通浏览器里不存在 ⇒ 明确提示。
// 工具栏入口用：**不要求选中会话**（无选中也能开，上下文为空）。
function openAIWindowAny(){ openAIOperation(true); }
function openAIOperation(allowEmpty){
  let ids = [];
  try{
    ids = (typeof visibleSelectedIds === 'function') ? visibleSelectedIds() : [];
    if(!ids.length && typeof curFlow === 'function'){
      const cur = curFlow();
      if(cur && cur.id) ids = [cur.id];
    }
  }catch(e){ ids = []; }
  if((!ids || !ids.length) && !allowEmpty){
    if(typeof toast === 'function') toast(QI18N.t('fx.select_one_first'));
    return;
  }
  // 交接载荷只带**引用**（id + 来源批次 + 摘要）：正文由 AI 窗口按来源回内核取，
  // 不再把每条 64KB 正文塞进 localStorage（历史批次、文件标签也因此可用）。
  const srcBatch = (typeof currentBatchId === 'function') ? currentBatchId() : '';
  const payload = { at: Date.now(), flows: ids.map(function(id){
    let f = null;
    try{ f = (typeof findFlowById === 'function') ? findFlowById(id) : null; }catch(e){ f = null; }
    if(!f){ f = (activeFlows() || []).find(function(x){ return x.id === id; }) || {}; }
    return { id: id, batch: srcBatch, method: f.method || '',
      url: (typeof flowURL === 'function' ? flowURL(f) : '') || f.url || '',
      statusCode: f.statusCode || 0, statusText: f.statusText || '',
      protocol: f.protocol || '', reqSize: f.reqSize, respSize: f.respSize, durationMs: f.durationMs };
  }) };
  try{ localStorage.setItem('qing.ai.flowIds', JSON.stringify(payload)); }catch(e){}
  const open = window.openAIWindow;
  if(typeof open !== 'function'){ if(typeof toast === 'function') toast(QI18N.t('fx.no_ai_win')); return; }
  if(!open()){ if(typeof toast === 'function') toast(QI18N.t('fx.no_ai_win')); }
}
// ---------- 右键菜单统一定位----------
// 统一口径：右键菜单按**真实尺寸**摆位，右边/下边越界先夹进视口；
// 下方放不下就翻到点击点上方；二级菜单贴父项右缘，右侧放不下翻到父项左边。
// ⚠ 量尺寸前菜单必须可见（.colmenu / .bpmenu 默认 display:none，硬量 rect 全是 0）——
// 调用方还没加 .show 时，这里「隐形显示」一次再量，量完恢复，避免 0 尺寸算出 0 坐标。
function ctxPlace(el, x, y, gap){
  if(!el) return;
  gap = (gap == null) ? 8 : gap;
  const shown = el.classList.contains('show');
  if(!shown){ el.style.visibility = 'hidden'; el.classList.add('show'); }
  const ew = el.offsetWidth, eh = el.offsetHeight;
  if(!shown){ el.classList.remove('show'); el.style.visibility = ''; }
  let left = x, top = y;
  if(left + ew > innerWidth - gap) left = innerWidth - ew - gap;  // 右边越界 → 夹进视口
  if(top + eh > innerHeight - gap){                               // 下方放不下 → 翻到点击点上方
    top = y - eh - 2;
    if(top < gap) top = innerHeight - eh - gap;                   // 翻上去也放不下 → 夹进视口
  }
  el.style.left = Math.max(gap, left) + 'px';
  el.style.top  = Math.max(gap, top) + 'px';
}
// ctxSubPlace：二级菜单贴 anchorEl 右缘展开；右侧放不下翻到父项左边；下方放不下向上夹。
function ctxSubPlace(sub, anchorEl, gap){
  if(!sub || !anchorEl) return;
  gap = (gap == null) ? -2 : gap;   // ：默认改为 -2（重叠 2px 桥接），指针不再落进父子之间的死区
  const shown = sub.classList.contains('show');
  if(!shown){ sub.style.visibility = 'hidden'; sub.classList.add('show'); }
  const sw = sub.offsetWidth, sh = sub.offsetHeight;
  if(!shown){ sub.classList.remove('show'); sub.style.visibility = ''; }
  const r = anchorEl.getBoundingClientRect();
  let left = r.right + gap;
  if(left + sw > innerWidth - 4) left = r.left - sw - gap;        // 右侧放不下 → 翻到父项左边
  let top = r.top;
  if(top + sh > innerHeight - 4) top = innerHeight - sh - 4;      // 下方放不下 → 向上夹
  sub.style.left = Math.max(4, left) + 'px';
  sub.style.top  = Math.max(4, top) + 'px';
}


// 旧列宽拖拽已于 全部统一收口至 QLIST 共享层，保留空壳兼容既有调用。
const TABLE_COLW_KEY = (id) => 'qing.colw.' + id;
function initTableResizers(){}
function showFlowMenu(x,y){
  const m=$('#flowMenu'); if(!m)return;
  const cap = flowMenuCap(curFlow());
  const out = menuRender(flowMenuSpec(cap), cap, { cls:'item' });
  if(!out.any){ hideFlowMenu(); return; }   // ：一项都不剩就不弹
  m.innerHTML = out.html;
  m.classList.add('show');
  ctxPlace(m, x, y, 8);
}
function hideFlowMenu(){ $('#flowMenu')?.classList.remove('show'); const _s=$('#flowSub'); if(_s){ _s.classList.remove('show'); _s.dataset.sub=''; } }
function bindFlowMenu(){
  const m=$('#flowMenu'); if(!m)return;
  m.addEventListener('click', async (e)=>{
    const it=e.target.closest('[data-flowact]'); if(!it) return;
    if(it.classList.contains('disabled')){ if(it.dataset.why) toast(it.dataset.why); return; }
    const flows = selectedVisibleFlows();
    const f = flows[0] || curFlow(); if(!f) return;
    const a=it.dataset.flowact;
    // 带二级菜单的一级项点击保持展开，统一交由 SUBHOVER 记账，避免悬停与点击状态分叉。
    if(a==='highlight' || a==='replay' || a==='view' || a==='sslproxy' || a==='gateway' ||
       a==='rewrite' || a==='copy' || a==='select' || a==='export' || a==='addto'){
      e.stopPropagation();
      SUBHOVER.press(it);
      return;
    }
    if(a==='mirror' || a==='script'){ hideFlowMenu(); flowPrefillRequest(a, flowHost(f)); openInterceptWin(a); return; }
    if(a==='breakpoint'){ hideFlowMenu(); flowPrefillRequest('breakpoint', flowHost(f) + (f.path || '')); bpCtxOpenNew(); return; }
    if(a==='ai'){ hideFlowMenu(); openAIOperation(); return; }
    hideFlowMenu();
    if(a==='curl'){
      copyAsCurl(flows); return;
    } else if(a==='del'){
      deleteSelectedFlows(); return;
    } else if(a==='replay'){
      replayFlowsN(flows, 1, 0, 0, false); return;
    } else if(a==='replayedit'){
      if(window.QRest && typeof window.QRest.composeFromFlow === 'function'){ window.QRest.composeFromFlow(f); } else { rpdOpen(f); }
      return;
    } else if(a==='replaygrpc'){
      if(typeof replayFlowInGrpc === 'function') replayFlowInGrpc(f);
      return;
    } else if(a==='protolab'){
      if(typeof sendFlowToProtoLab === 'function') sendFlowToProtoLab(f, 'resp');
      return;
    } else if(a==='bookmark'){
      if(flows.length > 1){
        const hosts = uniqueFlowHosts(flows);
        if(!hosts.length){ toast(QI18N.t('fx.no_hosts_multi')); return; }
        if(it.dataset.mode === 'clear'){
          let removed = 0;
          hosts.forEach(h => { if(removeBookmark(h)) removed++; });
          renderList(); renderWorkbench();
          if(!removed) toast(QI18N.t('fx.bookmark_none_to_remove'));
          return;
        }
        let added = 0;
        hosts.forEach(h => {
          if(isHostBookmarked(h)) return;
          if(addBookmark(h, workTree.active.bm)) added++;
        });
        renderList(); renderWorkbench();
        if(!added) toast(QI18N.t('fx.bookmark_all_exist'));
        return;
      }
      if(it.dataset.mode === 'clear'){
        removeBookmark(flowHost(f));
        renderList(); renderWorkbench();
        return;
      }
      const d = await openNameDialog({ title:QI18N.t('fx.add_bookmark'), label:QI18N.t('fx.bookmark_label'), placeholder:'qing.com', value: flowHost(f) });
      if(!d) return;
      addBookmark(d, workTree.active.bm);
    } else if(a==='remark'){
      const metaTarget = flowMetaTarget();
      const isMulti = metaTarget.flows.length > 1;
      const sameRemark = isMulti && metaTarget.flows.every(x => (x.remark || '') === (metaTarget.flows[0].remark || ''));
      const v = await openNameDialog({
        title: isMulti ? QI18N.t('fx.batch_note_title') : QI18N.t('fl.find_note'),
        label: QI18N.t('fl.find_note'),
        optional: true,
        placeholder: isMulti ? QI18N.t('fx.batch_note_ph', { n: metaTarget.flows.length }) : QI18N.t('fx.single_note_ph'),
        value: isMulti ? (sameRemark ? (metaTarget.flows[0].remark || '') : '') : (f.remark || ''),
      });
      if(v === null) return;
      const ok = await applyFlowMeta({ remark: v }, metaTarget);
      if(ok && isMulti) toast(v ? QI18N.t('fx.batch_note_set', { n: metaTarget.flows.length }) : QI18N.t('fx.batch_note_cleared', { n: metaTarget.flows.length }));
      return;
    }
    renderList(); renderWorkbench();
  });
  const sub = $('#flowSub');
  if(sub){
    sub.addEventListener('click', (e)=>{
      const _dis = e.target.closest('.item.disabled');
      if(_dis && sub.contains(_dis)){ e.stopPropagation(); if(_dis.dataset.why) toast(_dis.dataset.why); return; }
      const hl = e.target.closest('[data-hl]');
      if(hl){
        e.stopPropagation();
        applyFlowMeta({ highlight: hl.dataset.hl });
        hideFlowMenu();
        return;
      }
      const rp = e.target.closest('[data-rp]');
      if(rp){
        e.stopPropagation();
        const flows = selectedVisibleFlows();
        hideFlowMenu();
        if(!flows.length) return;
        if(rp.dataset.rp === 'custom'){ rpDlgOpen(); return; }
        replayFlowsN(flows, parseInt(rp.dataset.rp, 10) || 1, 0, 0, false);
        return;
      }
      const cp = e.target.closest('[data-cp]');
      if(cp){
        e.stopPropagation();
        if(cp.classList.contains('disabled')) return;
        const flows = selectedVisibleFlows(); hideFlowMenu(); copyFlowPart(flows, cp.dataset.cp); return;
      }
      const sl = e.target.closest('[data-sl]');
      if(sl){ e.stopPropagation(); hideFlowMenu(); runSelectAction(sl.dataset.sl); return; }
      const ex = e.target.closest('[data-ex]');
      if(ex){ e.stopPropagation(); hideFlowMenu();
        if(ex.dataset.ex === 'one') exportFlowJSONFull(); else exportFlowsFile(ex.dataset.ex); return; }
      const rd = e.target.closest('[data-hlread]');
      if(rd){
        e.stopPropagation();
        const flows = selectedVisibleFlows();
        hideFlowMenu();
        if(!flows.length) return;
        const allRead = flows.every(x => !!x.read);
        setFlowRead(!allRead);
        return;
      }
      const rs = e.target.closest('[data-hlreset]');
      if(rs){ e.stopPropagation(); hideFlowMenu(); applyFlowMeta({ highlight: '' }); return; }
      const au = e.target.closest('[data-hlauto]');
      if(au){ e.stopPropagation(); hideFlowMenu(); ahOpen(); return; }
      const fa = e.target.closest('[data-fa]');
      if(fa){ e.stopPropagation(); const flows = selectedVisibleFlows(); hideFlowMenu(); flowActRun(fa.dataset.fa, flows[0] || curFlow(), flows); return; }
      const at = e.target.closest('[data-at]');
      if(at){
        e.stopPropagation(); const flows = selectedVisibleFlows(); const f = flows[0] || curFlow(); hideFlowMenu();
        if(!f) return;
        if(at.dataset.at === 'rest-coll'){
          if(flows.length > 1 && window.QRest && typeof window.QRest.saveFlowsToCollection === 'function'){
            window.QRest.saveFlowsToCollection(flows);
          } else if(window.QRest && typeof window.QRest.saveFlowToCollection === 'function'){
            window.QRest.saveFlowToCollection(f);
          }
          return;
        }
        const fid = at.dataset.favfolder || (at.dataset.at === 'fav' ? 'fav:my' : at.dataset.at);
        const tf = findWorkFolder('fav', fid);
        const fname = tf ? tf.name : QI18N.t('fx.my_favorites');
        if(flows.length > 1){
          const toAdd = flows.filter(x => !isCollectedIn(x, fid));
          const skipped = flows.length - toAdd.length;
          if(!toAdd.length){ toast(QI18N.t('fx.all_in_fav', { name: fname })); return; }
          if(typeof collectFlows === 'function'){
            collectFlows(toAdd, fid);
          } else {
            toAdd.forEach(x => collectFlow(x, true, fid));
          }
          renderList(); renderWorkbench();
          toast(QI18N.t('fx.added_to_fav_multi', { n: toAdd.length, name: fname, skipPart: skipped ? QI18N.t('fx.bookmark_skipped', { n: skipped }) : '' }));
          return;
        }
        if(isCollectedIn(f, fid)){ toast(QI18N.t('fx.already_in_fav', { name: fname })); return; }
        collectFlow(f, true, fid);
        renderList(); renderWorkbench();
        toast(QI18N.t('fx.added_to_fav_one', { name: fname }));
        return;
      }
    });
  }
  // ：一级项的子菜单统一改为「点击展开 / 再点同一项收起」；
  // 「点击仍可切换开关」的 toggleSub 逻辑保留在上面（不再有任何 hover 自动开）。
  // ：hover 自动收的 document mouseover 委托已删除；
  // 点菜单外面关闭仍由上面的 document click 负责。
}

// ============================================================
// 见 SPEC/ref §10
//
// 三条约定（与内核 proxy/flowmeta.go、uisrv/flowmeta.go 对应）：
// 1. 高亮值是**机器枚举**（red/yellow/…），中文标签只在界面用；
// 3. 先改本地（列表立刻有反馈）再写内核，失败**回滚**并提示 ——
// 不能让用户看到"颜色出来了，其实没存上"。
//
// 为什么要写内核而不是只留本地：高亮/备注本身就是搜索条件，而搜索是在
// /api/flows 下来的数据上做的；只存前端的话刷新即丢，用户会当成"搜索不生效"。

// apiPost 是写接口的语义化别名（replayPost 本来就是通用封装，见它的注释）。
function apiPost(path, body){ return replayPost(path, body); }

// 当前应当被操作的会话 id：优先多选集合，没有多选就用"当前行"。
function selectedFlowIds(){
  const ids = Array.from(state.selectedIds || []);
  if(!ids.length && state.selectedId) ids.push(state.selectedId);
  return ids;
}

// （问题4 定板：批量操作只算可见）：
// 行被筛选摘掉 / 被内存上限裁掉时，selectedIds 里会留下「幽灵选中项」——
// 用户看不见它们，却会被复制 / 导出 / 删除带上，状态栏计数也会大于列表总数。
// 这里给出「当前可见行 ∩ 选中集合」的唯一口径，所有批量操作都走它。
function visibleSelectedIds(){
  let rows = [];
  try{ rows = (typeof sortedFlows === 'function' ? sortedFlows() : (state.flows || [])); }catch(e){ rows = []; }
  try{ rows = rows.filter(typeof passFilter === 'function' ? passFilter : function(){ return true; }); }catch(e){}
  const sel = state.selectedIds || new Set();
  const out = [];
  for(const f of rows){ if(sel.has(f.id)) out.push(f.id); }
  return out;
}
// 可见行的 id 集合（用于判断「全选是否覆盖了全部可见行」）
function visibleFlowIds(){
  let rows = [];
  try{ rows = (typeof sortedFlows === 'function' ? sortedFlows() : (state.flows || [])); }catch(e){ rows = []; }
  try{ rows = rows.filter(typeof passFilter === 'function' ? passFilter : function(){ return true; }); }catch(e){}
  return rows.map(function(f){ return f.id; });
}

// 在当前视图（实时列表 / 历史批次）里按 id 找会话。
function findFlowById(id){
  return (activeFlows() || []).find(x => x.id === id) || (!isBatchTab() ? (state.flows || []).find(x => x.id === id) : null) || null;
}

// applyFlowMeta 统一的元数据写入口，传 highlight / remark 之一或两者。
function flowMetaTarget(){
  const flows = selectedVisibleFlows();
  return { ids: flows.map(f => f.id), flows: flows, batch: currentBatchId() };
}
async function applyFlowMeta(patch, target){
  target = target || flowMetaTarget();
  const ids = target.ids, flows = target.flows;
  if(!ids.length || !flows.length) return false;
  const backup = flows.map(f => [f, f.highlight || '', f.remark || '']);
  flows.forEach(f => {
    if('highlight' in patch) f.highlight = patch.highlight;
    if('remark' in patch) f.remark = patch.remark;
  });
  renderList();
  // 历史批次的会话不在内核实时会话表里，靠 IndexedDB 落盘
  if(!state.coreOnline) return true;
  try{
    // 收藏页签里改的是前端快照，内核没有对应 id，只落 localStorage。
    if(target.batch && isFavTabId(target.batch)){ saveWorkTree(); return true; }
    if(target.batch){ await saveBatchFlowMeta(flows, patch, target.batch); return true; }
    if('highlight' in patch) await apiPost('/api/flows/highlight', { ids, value: patch.highlight });
    if('remark' in patch) await apiPost('/api/flows/remark', { ids, value: patch.remark });
    return true;
  }catch(err){
    backup.forEach(([f, hl, rm]) => { f.highlight = hl; f.remark = rm; });
    renderList();
    toast(QI18N.t('common.save_failed', { msg: err && err.message ? err.message : err }));
    return false;
  }
}

// 见 SPEC/ref §10
function openFlowHighlightSub(anchorEl){
  const sub = $('#flowSub');
  if(!sub) return;
  const flows = selectedVisibleFlows();
  const cur = (flows.length && flows.every(x => (x.highlight || '') === (flows[0].highlight || '')))
    ? (flows[0].highlight || '')
    : '';
  const isRead = flows.length > 0 && flows.every(x => !!x.read);
  // 颜色（Alt+1..5 / Alt+-）→ 标记已阅 → 重置（Alt+0）→ 自动高亮规则。
  const colors = HL_ORDER.filter(k => k !== '');
  const hlKey = (k) => (typeof scHLText === 'function' ? scHLText(k) : (window.QPLAT ? QPLAT.formatShortcut('Alt+' + k) : 'Alt+' + k));
  const hot = { red: hlKey('1'), yellow: hlKey('2'), green: hlKey('3'), blue: hlKey('4'), teal: hlKey('5'), strike: hlKey('-') };
  const rowHtml = (attr, tick, label, dot, extra) =>
    `<div class="item" ${attr}><span class="tick">${tick}</span>` +
    `<span>${dot ? `<span class="hldot" style="background:${dot}"></span>` : ''}${label}</span>` + // ssot-allow: 动态高亮色点
    `<span class="arrow">${extra || ''}</span></div>`;
  sub.innerHTML = colors.map(k =>
      rowHtml(`data-hl="${k}"`, k === cur ? '✓' : '', HL_LABELS[k], '', hot[k])   // 无颜色方块（外部工具 实测 ✓）
    ).join('')
    + '<div class="sep"></div>'
    + rowHtml('data-hlread="1"', isRead ? '✓' : '', QI18N.t('fx.mark_read'), '', '')
    + '<div class="sep"></div>'
    + rowHtml('data-hlreset="1"', '', QI18N.t('fx.reset'), '', hlKey('0'))
    // 见 SPEC/ref §10
    // ⚠ 这里不能写成 rowHtml('… class="disabled"')：rowHtml 内部已经产出一个 class="item"，
    // 同一个标签出现两个 class 属性时**第二个会被 HTML 解析器直接忽略**，置灰就静默失效了
    // （自验 assert_r20 的 A.autoGreyedForNow 抓到过）。所以单独拼这一项。
    + '<div class="item" data-hlauto="1"><span class="tick"></span>'
    + '<span>' + esc(QI18N.t('fx.auto')) + '</span>'
    + '<span class="arrow"></span></div>';
  const m = $('#flowMenu');
  if(m) m.classList.add('show');
  sub.classList.add('show');
  sub.dataset.sub = 'highlight';
  const r = anchorEl.getBoundingClientRect();
  const mw = sub.offsetWidth || 150, mh = sub.offsetHeight || 220;
  // 第十七轮：位置计算统一走 placeSubMenu（右侧放不下会翻到左侧，不再硬挤）
  placeSubMenu(sub, m, anchorEl);
}

// ==================== 第十七轮：重发 / 切换IP / 修改端口号 ====================

// openFlowReplaySub 展开「重发」子菜单（1~5 次 + 自定义）。
//
// 位置规则（用户要求「根据右键区域往左、往右显示」）：默认贴在主菜单右侧；
// **右边放不下就翻到主菜单左侧**，而不是像以前那样硬往左挤 ——
// 挤进去的菜单会盖住主菜单本身，用户看不出这两块是主从关系。
function openFlowReplaySub(anchorEl){
  const sub = $('#flowSub'); if(!sub) return;
  const m = $('#flowMenu'); if(!m) return;
  const items = [1,2,3,4,5].map(n =>
    `<div class="item" data-rp="${n}"><span class="tick"></span><span>${esc(QI18N.t('fx.times_n', { n: n }))}</span></div>`
  ).join('');
  sub.innerHTML = items + '<div class="sep"></div>' +
    '<div class="item" data-rp="custom"><span class="tick"></span><span>' + esc(QI18N.t('common.custom')) + '…</span></div>';
  m.classList.add('show');
  sub.classList.add('show');
  sub.dataset.sub = 'replay';
  placeSubMenu(sub, m, anchorEl);
}

// placeSubMenu 把子菜单放到主菜单右侧；右侧空间不足则翻到左侧（上下同理夹紧）。
// placeSubMenu 保留为兼容壳：统一走 ctxSubPlace（贴父项右缘；右侧放不下翻到左边）。
function placeSubMenu(sub, menu, anchorEl){
  ctxSubPlace(sub, anchorEl || menu, -2);
}


// ==================== 第十七轮第二批：会话右键菜单的子菜单与动作 ====================


// ==================== 配置自动高亮（第十七轮第六批） ====================
//
// 与 internal/proxy/autohl.go 一一对应：
//   · 六个颜色 tab = 匹配优先级顺序（红 > 黄 > 绿 > 蓝 > 青 > 划线），命中即停；
//   · 每个颜色下四类条件（方法/状态码/类型/拦截器）：**类间「与」、类内「或」**；
//   · 左下角是总开关，关掉则所有规则不生效。
//
// 编辑的是**草稿**（ahS.cfg），点「完成」才 PUT 上去 —— 直接在原对象上改会让
// 「取消」变得做不到，也会把半成品条件写进内核（内核保存时会做整包校验，半成品会被拒）。
Object.defineProperty(window, 'AH_COLORS', {
  get(){ return [['red',QI18N.t('fl.hl_red')],['yellow',QI18N.t('fl.hl_yellow')],['green',QI18N.t('fl.hl_green')],['blue',QI18N.t('fl.hl_blue')],['teal',QI18N.t('fl.hl_teal')],['strike',QI18N.t('fl.hl_strike')]]; },
  configurable: true,
});
Object.defineProperty(window, 'AH_CATS', {
  get(){ return [['method',QI18N.t('fl.find_method')],['status',QI18N.t('fl.find_status')],['type',QI18N.t('fx.ah_type')],['interceptor',QI18N.t('fl.find_interceptor')]]; },
  configurable: true,
});
// 方法与状态码是协议层面的固定值，放前端；类型/拦截器标签由内核下发（见 ahOpen 的注释）。
const AH_METHODS = ['GET','POST','PUT','PATCH','DELETE','HEAD','OPTIONS'];
const AH_STATUSES = ['2xx','3xx','4xx','5xx','200','201','204','301','302','304','400','401','403','404','405','500','502','503','504'];
let ahS = null;      // { cfg, color, labels }

function ahEmptyRule(){ return { method:[], status:[], type:[], interceptor:[] }; }

// ahCurrentList 取当前颜色下某一类已选的值。
function ahCurrentList(cat){
  if(!ahS) return [];
  const r = ahS.cfg.colors[ahS.color] || ahEmptyRule();
  return (r[cat] || []).slice();
}
function ahSetList(cat, list){
  if(!ahS) return;
  if(!ahS.cfg.colors[ahS.color]) ahS.cfg.colors[ahS.color] = ahEmptyRule();
  ahS.cfg.colors[ahS.color][cat] = list.slice();
}

// ahValues 某一类的**全部候选值**。
// 类型/拦截器用内核下发的标签 —— 它们是后端定义的（typeMatchers 映射到 Content-Type 片段），
// 前端写死迟早与后端不匹配。
function ahValues(cat){
  if(cat === 'method') return AH_METHODS.slice();
  if(cat === 'status') return AH_STATUSES.slice();
  if(cat === 'type')   return (ahS && ahS.labels.type) || [];
  if(cat === 'interceptor') return (ahS && ahS.labels.itc) || [];
  return [];
}

async function ahOpen(){
  const d = $('#ahDlg'); if(!d) return;
  let data = null, loadErr = null;
  try{
    const r = await coreFetch(CORE + '/api/autohighlight', { cache: 'no-store' });
    if(!r.ok) throw new Error('HTTP ' + r.status);
    data = await r.json();
  }catch(e){ loadErr = e; }
  if(!data){ toast(QI18N.t('fx.ah_load_fail', { msg: loadErr ? coreErrText(loadErr) : QI18N.t('fx.empty_resp') })); return; }
  const cfg = data.config || {};
  const colors = {};
  // 六个颜色都补成完整形状，界面渲染时不必到处判空
  AH_COLORS.forEach(([k]) => {
    const r = (cfg.colors || {})[k] || {};
    colors[k] = {
      method: (r.method || []).slice(),
      status: (r.status || []).slice(),
      type: (r.type || []).slice(),
      interceptor: (r.interceptor || []).slice(),
    };
  });
  ahS = { cfg: { enabled: !!cfg.enabled, colors: colors }, color: 'red',
          labels: { type: data.typeLabels || [], itc: data.itcLabels || [] } };
  const box = $('#ahEnabled'); if(box) box.checked = ahS.cfg.enabled;
  const w = $('#ahWarn'); if(w) w.textContent = '';
  ahRender(false);
  ahBase = JSON.stringify(ahS.cfg);
  $('#ahOverlay').classList.add('show');
  d.classList.add('show');
}

function ahClose(){
  const d = $('#ahDlg'); if(d) d.classList.remove('show');
  const o = $('#ahOverlay'); if(o) o.classList.remove('show');
  ahBase = '';
}

// ahRender 重画 tab 与当前颜色的四类条件。animate=true 时给条件区加一次入场动画。
function ahRender(animate){
  if(!ahS) return;
  const tabs = $('#ahTabs');
  if(tabs){
    tabs.innerHTML = AH_COLORS.map(([k, label]) => {
      const r = ahS.cfg.colors[k] || ahEmptyRule();
      const n = (r.method.length + r.status.length + r.type.length + r.interceptor.length);
      return `<div class="ah-tab${k === ahS.color ? ' on' : ''}" data-ahc="${k}">` +
        `<span class="hldot" style="background:${HL_COLORS[k]}"></span>${label}` + // ssot-allow: 动态高亮色点
        (n ? `<span class="u-op6">(${n})</span>` : '') + `</div>`;
    }).join('');
  }
  const box = $('#ahFields');
  if(box){
    box.innerHTML = AH_CATS.map(([cat, label]) => {
      const sel = ahCurrentList(cat);
      const all = ahValues(cat);
      const remain = all.filter(v => sel.indexOf(v) < 0);
      let inner;
      if(!sel.length){
        // 空态：占位文本（与搜索里的「点击添加值」同一观感）
        // ⚠ 必须同时带 data-pick：页面里已有一个 document 级监听器负责「点别处就关掉 #pickMenu」，
        // 它的判据是 `!e.target.closest('[data-pick]')`。不带这个属性的话，
        // 点开的同一次点击冒泡到 document 就被它关掉了 —— 下拉会「闪一下」就没了
        // （自验 assert_r21 的 C.pickShown 抓到过：菜单确实被填充了，但 show 已被摘掉）。
        inner = `<span class="ah-add" data-pick="1" data-ahopen="${cat}" tabindex="0" role="button" aria-label="${esc(QI18N.t('fx.add_label_aria', { label: label }))}">${esc(QI18N.t('fx.click_add_val'))}</span>`;
      } else {
        inner = sel.map(v =>
          `<span class="ah-chip" data-ahdel="${cat}" data-v="${esc(v)}">${esc(v)}<span class="x">×</span></span>`
        ).join('');
        // 「全部添加后加号消失」：没有剩余可选项时不显示 +
        // data-pick 的理由同上面的 .ah-add
        if(remain.length) inner += `<span class="ah-plus" data-pick="1" data-ahopen="${cat}" tabindex="0" role="button" aria-label="${esc(QI18N.t('fx.add_label_aria', { label: label }))}" data-tip="${esc(QI18N.t('fx.add'))}">+</span>`;
      }
      return `<div class="ah-row"><span class="ah-lbl">${label}</span><div class="ah-chips">${inner}</div></div>`;
    }).join('');
    if(animate){
      box.classList.remove('ah-anim');
      void box.offsetWidth;          // 强制重排，否则同一个 class 反复加不会重放动画
      box.classList.add('ah-anim');
    }
  }
}

// ahOpenPicker 展开某一类的「剩余可选值」下拉（复用 #pickMenu 这个通用浮层）。
function ahOpenPicker(cat, anchorEl){
  const m = $('#pickMenu'); if(!m) return;
  const sel = ahCurrentList(cat);
  const remain = ahValues(cat).filter(v => sel.indexOf(v) < 0);
  m.innerHTML = remain.length
    ? remain.map(v => `<div class="item" data-ahpick="${cat}" data-v="${esc(v)}"><span class="tick"></span><span>${esc(v)}</span></div>`).join('')
    : '<div class="item disabled"><span class="tick"></span><span>' + esc(QI18N.t('fx.no_more_options')) + '</span></div>';
  pickOpen(anchorEl, function(){ const next = document.querySelector('[data-ahopen="' + cat + '"]'); if(next) next.focus(); });
}

let ahBase = '';
function ahDirty(){
  const d = $('#ahDlg');
  if(!d || !d.classList.contains('show') || !ahS || !ahBase) return false;
  return JSON.stringify(ahS.cfg) !== ahBase;
}
async function requestCloseAh(){
  if(!ahDirty()){ ahClose(); return; }
  const ok = await openConfirm({ text: QI18N.t('common.unsaved_confirm'), okText: QI18N.t('common.discard_and_close') });
  if(ok) ahClose();
}
async function ahSubmit(opts){
  const keepOpen = !!(opts && opts.close === false);
  if(!ahS) return;
  const w = $('#ahWarn');
  ahS.cfg.enabled = !!($('#ahEnabled') || {}).checked;
  // 至少有一条非空规则才允许打开总开关 —— 否则「启用了但什么规则都没有」是个空设置，
  // 用户会以为是功能坏了。
  const total = AH_COLORS.reduce((n, [k]) => {
    const r = ahS.cfg.colors[k] || ahEmptyRule();
    return n + r.method.length + r.status.length + r.type.length + r.interceptor.length;
  }, 0);
  if(ahS.cfg.enabled && total === 0){ if(w) w.innerHTML = qSvg('ic_warning') + ' ' + esc(QI18N.t('fx.no_cond_configured')); return; }
  try{
    const r = await coreFetch(CORE + '/api/autohighlight', {
      method: 'PUT', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ config: ahS.cfg }),
    });
    const d = await r.json();
    if(!r.ok || (d && d.ok === false)){
      if(w) w.innerHTML = qSvg('ic_warning') + ' ' + esc((d && d.error) || ('HTTP ' + r.status));
      return;
    }
    // 回溯在**内核侧**做，并且内核会把改动的会话重新上屏（见 RetroApplyAutoHL），
    // 所以这里不需要（也没有）「重新拉整份列表」这一步 —— 只重画一次本地列表即可。
    toast(QI18N.t('fx.saved'));
    renderList();
    ahBase = JSON.stringify(ahS.cfg);
    if(!keepOpen) ahClose();
  }catch(e){ if(w) w.innerHTML = qSvg('ic_warning') + ' ' + esc(QI18N.t('common.save_failed', { msg: coreErrText(e) })); }
}

// 绑定一次：tab 切换 / 删除 chip / 打开下拉 / 选值 / 总开关 / 完成 / 蒙版关闭
(function bindAutoHLOnce(){
  const dlg = $('#ahDlg'); if(!dlg) return;
  const tabs = $('#ahTabs');
  if(tabs) tabs.addEventListener('click', (e)=>{
    const t = e.target.closest('[data-ahc]'); if(!t) return;
    if(t.dataset.ahc === ahS.color) return;
    ahS.color = t.dataset.ahc;
    ahRender(true);                      // ← 切 tab 的入场动画
  });
  const fields = $('#ahFields');
  if(fields) fields.addEventListener('click', (e)=>{
    const del = e.target.closest('[data-ahdel]');
    if(del){                            // 点已选中的 chip = 取消选中（用户定板）
      const cat = del.dataset.ahdel, v = del.dataset.v;
      ahSetList(cat, ahCurrentList(cat).filter(x => x !== v));
      ahRender(false);
      return;
    }
    const op = e.target.closest('[data-ahopen]');
    if(op){ ahOpenPicker(op.dataset.ahopen, op); return; }
  });
  if(fields) fields.addEventListener('keydown', (e)=>{
    const op = e.target.closest('[data-ahopen]');
    if(op && (e.key === 'Enter' || e.key === ' ' || e.key === 'ArrowDown')){ e.preventDefault(); e.stopPropagation(); ahOpenPicker(op.dataset.ahopen, op); }
  });
  const pm = $('#pickMenu');
  if(pm) pm.addEventListener('click', (e)=>{
    const it = e.target.closest('[data-ahpick]'); if(!it) return;
    const cat = it.dataset.ahpick, v = it.dataset.v;
    const list = ahCurrentList(cat);
    if(list.indexOf(v) < 0) list.push(v);
    ahSetList(cat, list);
    pickClose(false);
    ahRender(false);
    const next = document.querySelector('[data-ahopen="' + cat + '"]'); if(next) next.focus();
  });
  const ok = $('#ahOk'); if(ok) ok.addEventListener('click', ()=> ahSubmit({ close: true }));
  const chk = $('#ahEnabled');
  if(chk) chk.addEventListener('change', ()=>{ if(ahS) ahS.cfg.enabled = !!chk.checked; });
  const ov = $('#ahOverlay'); if(ov) ov.addEventListener('click', requestCloseAh);
  QSAVE.register('ahDlg', function(){
    const d = $('#ahDlg');
    return !!(d && d.classList.contains('show'));
  }, function(){ ahSubmit({ close: false }); });
  if(window.LAYER && LAYER.regEsc){
    LAYER.regEsc({
      id: 'ahDlg',
      priority: 50,
      isOpen: () => !!($('#ahDlg') && $('#ahDlg').classList.contains('show')),
      onEscape: () => requestCloseAh()
    });
  }
})();

// setFlowRead 标记/取消「已阅」（整行变暗）。
//
// 走独立的 /api/flows/read 端点而不是塞进高亮接口：两者是**互相独立**的标记
//（一条会话可以既高亮又已阅），混在一个 value 里迟早会表达不清楚。
// 2026-11-04：本地先行 + 只重绘该行（同自动已阅），写库 = 一次立即请求。
async function setFlowRead(on){
  const flows = selectedVisibleFlows();
  if(!flows.length) return;
  const v = !!on;
  const bid = currentBatchId();
  const ids = [];
  flows.forEach(f => {
    const k = String(f.id);
    ids.push(k);
    const fbid = flowSource(f) || bid;
    const seenKey = flowRefKey(k, fbid);
    if(v) READ_SEEN.add(seenKey); else READ_SEEN.delete(seenKey);
    setReadLocal(k, v, fbid);
    try{ refreshReadRow(k); }catch(e){}
  });
  try{
    if(bid && isFavTabId(bid)){ saveWorkTree(); return; }
    if(bid){ await saveBatchFlowMeta(flows, {read:v}, bid); return; }
    const r = await coreFetch(CORE + '/api/flows/read', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ids: ids, value: v }),
    });
    if(!r.ok){ toast(QI18N.t('fx.mark_failed_http', { status: r.status })); return; }
    if(!v) persistBatchRead();
  }catch(e){ toast(QI18N.t('fx.mark_failed_msg', { msg: coreErrText(e) })); }
}

// curFlow 取当前右键（= 选中）的那条会话。菜单里的动作几乎都要它，收敛成一个入口。
function curFlow(){
  const sid = state.selectedId;
  if(!sid) return null;
  let hit = null;
  if(typeof virtIdxOf === 'function'){
    const vi = virtIdxOf(sid);
    if(vi >= 0 && _virt && _virt.rows && _virt.rows[vi] && _virt.rows[vi].id === sid) hit = _virt.rows[vi];
  }
  if(!hit) hit = (activeFlows() || []).find(x => x.id === sid) || null;
  if(!hit && !isBatchTab()) hit = (state.flows || []).find(x => x.id === sid) || null;
  return rememberFlowSource(hit, currentBatchId());
}

// openFlowSub 展开「复制 / 选择 / 导出 / 添加到」四种子菜单。
// 位置统一交给 placeSubMenu（贴右侧，放不下自动翻到左侧）。
// R4-a/B1：会话右键里新接线功能的动作分发。
// ⚠ 编辑器（网关 / 断点 / 重写 / 拦截器）都是**独立顶层窗口**，跨窗口「预填」要走 localStorage 信号；
//   本轮先做「开对应窗口 + 新建」，「按当前会话预填」见 PLAN §6 K7。
// K7：重写编辑器有两条打开路径（页内抽屉 / 独立窗口）。页内路径下 #reUrl 立刻在 DOM 里 → 直接填；
// 独立窗口路径下这里没有 #reUrl → 静默跳过（那一路要另建 handoff，见 PLAN §6 K7）。只填不覆盖已有值。
function rwPrefillBestEffort(v){
  try{
    if(!v) return;
    const el = $('#reUrl');
    if(el && !el.value){ el.value = v; }
  }catch(e){}
}
// openFlowQR 打开「二维码」独立窗口：先把 URL 写进 localStorage 信号，再请 Go 侧开窗。
// 窗口已存在时 Go 只激活不重载 → storage 事件会把新 URL 顶过去（见 initQRWindow）。
function openFlowQR(f){
  const url = flowURL(f) || f.url || '';
  if(!url){ toast(QI18N.t('fx.no_url')); return; }
  try{ localStorage.setItem(QR_URL_KEY, url); }catch(e){}
  if(typeof openQRWindow === 'function'){
    if(!openQRWindow()) toast(QI18N.t('fx.no_qr_win'));
    return;
  }
  toast(QI18N.t('fx.no_qr_win'));
}

function flowActRun(act, f, flows){
  const list = Array.isArray(flows) && flows.length ? flows : (f ? [f] : []);
  if(!list.length) return;
  const first = f || list[0];
  const host = flowHost(first);
  if(act === 'viewurl'){ toast(QI18N.t('fx.view_url_todo')); return; }
  if(act === 'qrview'){ openFlowQR(first); return; }
  if(act === 'codegen'){ codegenOpen(first); return; }
  if(act === 'sslskip'){
    if(list.length > 1 && typeof sslSkipDomains === 'function'){
      sslSkipDomains(uniqueFlowHosts(list));
    } else {
      sslSkipDomain(host);
    }
    return;
  }
  if(act === 'gwnew'){
    const hosts = uniqueFlowHosts(list);
    const vals = hosts.length ? hosts : (host ? [host] : []);
    const defName = vals.length === 1
      ? QI18N.t('gw.default_name_bypass', { target: vals[0] })
      : (vals.length > 1 ? QI18N.t('gw.default_name_bypass', { target: vals[0] + '…' }) : '');
    const prefill = vals.length ? { ruleType: 'domain', action: 'bypass', name: defName, values: vals } : null;
    if(typeof openNewGatewayWithPrefill === 'function'){
      openNewGatewayWithPrefill(prefill);
    } else if(typeof openGatewayWindow === 'function'){
      if(prefill) flowPrefillRequest('gateway', prefill);
      gwSetPendingNew();
      openGatewayWindow();
    } else {
      toast(QI18N.t('fx.no_gw_win'));
    }
    return;
  }
  if(act === 'gwmanage'){
    if(typeof openGatewayWindow === 'function') openGatewayWindow();
    else toast(QI18N.t('fx.no_gw_win'));
    return;
  }
  if(act.indexOf('rw:') === 0){
    const rwType = act.slice(3);
    const preUrl = flowURL(first) || first.url || '';
    const preFlowId = first.id || '';
    try{
      localStorage.setItem(RE_PRESET_NEW_KEY, JSON.stringify({
        type: rwType,
        url: preUrl,
        flowId: preFlowId,
        ts: Date.now(),
      }));
    }catch(e){}
    if(typeof openRewriteRuleWindow === 'function' && openRewriteRuleWindow('', '')) return;
    try{ localStorage.removeItem(RE_PRESET_NEW_KEY); }catch(e){}
    window.__rePresetFlowId = preFlowId;
    startNewRule(rwType);
    rwPrefillBestEffort(preUrl);
    markRewriteBaseline();
    return;
  }
}
