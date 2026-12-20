// ---------- 过滤表达式（A9）：校验与提示 ----------
// 语法**只在 Go 侧实现一份**（proxy/filter.go），前端不复制一套：
// 两边各写一份，迟早出现"界面说合法、内核说不合法"这种最难排查的分歧。
// 这里只负责把内核的结论（含位置信息）画到输入框下面。
//
// filterValidate 返回 Promise<boolean>。内核不可达时**放行**（返回 true）：
// 界面与内核的连通性不该成为"能不能保存规则"的前提，真有问题还有保存时的 400 兜底。
// filterValidate / filterShowErr 已迁至常驻脚本 child_shared.js。

// 清空编辑区内容（保留当前类型；三部分回到「未启用」）
function resetDraft(){
  reDraft = blankReDraft();
  $('#reName').value = '';
  $('#reUrl').value = '';
  $('#reMethodSel').value = '';
  $('#reWildcard').checked = true;
  if($('#reFilter')) $('#reFilter').value = '';
  syncWildText();
  filterShowErr('reFilterErr', '');
  setEditorTabs(isModifyType(reType) ? defaultModifyTab() : 'url');
  renderRePane();
}

// 需求7：通配符开关旁边那行字要跟着开关走（原来写死「通配符已启用」，关掉也不变）。
function syncWildText(){
  const box = $('#reWildcard'), txt = $('#reWildText');
  if(!txt) return;
  txt.textContent = (box && !box.checked) ? '通配符已禁用' : '通配符已启用';
}

// 需求9：编辑既有规则时默认停在**第一个已启用的部分**（有响应体就停在响应体）。
function defaultEditorTab(){
  if(isModifyType(reType)) return defaultModifyTab();
  if(reDraft.bodyOn) return 'body';
  if(reDraft.headersOn) return 'header';
  return 'url';
}

// 需求6：「条件表达式」输入框已注释掉。老规则里填过的表达式必须**原样保留** ——
// 界面上读不到就退回草稿里暂存的那份，绝不能让一次保存把匹配条件清空。
function currentRuleFilter(){
  const el = $('#reFilter');
  return String((el ? el.value : (reDraft.filter || '')) || '').trim();
}
function resetRuleEditor(){ resetDraft(); toast('表单已清空'); }

// 既有规则的「启用状态」：显式标志优先；旧数据没有标志时按「内容非空即启用」推断
function rulePartOnFromRule(flag, value){
  return (flag === undefined || flag === null) ? String(value || '').trim() !== '' : !!flag;
}

// 把既有规则载入编辑器（编辑模式）
function loadRuleToEditor(id){
  const r = state.rules.find(x => x.id === id);
  if(!r) return;
  editingRuleId = id;
  reType = r.type || 'replaceResponse';
  const T = reTypeOf(reType);
  $('#reTitle').innerHTML = `<span class="re-type-tag"><span class="rt-ico">${T.ico}</span><span>编辑：${esc(r.name || T.name)}</span></span>`;
  $('#btnAddRule').textContent = '保存';
  if(typeof syncReBackTypeBtn === 'function') syncReBackTypeBtn();
  $('#reName').value = r.name || '';
  $('#reUrl').value = r.urlPattern || '';
  $('#reMethodSel').value = r.method || '';
  $('#reWildcard').checked = r.wildcardEnabled !== false;
  if($('#reFilter')) $('#reFilter').value = r.filter || '';
  syncWildText();
  filterShowErr('reFilterErr', '');
  const isMod = isModifyType(reType);
  if(typeof resetReHdrFormCache === 'function') resetReHdrFormCache();
  const modList = (r.mods || []).map(x => Object.assign({}, x));
  const modPartOn = (flag, scope) => (flag === undefined || flag === null)
    ? modList.some(m => m && m.scope === scope)
    : !!flag;
  reDraft = {
    filter: r.filter || '',
    statusOn:  rulePartOnFromRule(r.statusOn,  r.statusValue),
    queryOn:   isMod ? modPartOn(r.queryOn, 'query') : false,
    status:    r.statusValue || '',
    headersOn: isMod ? modPartOn(r.headersOn, 'header') : rulePartOnFromRule(r.headersOn, r.headersValue),
    headers:   r.headersValue || '',
    bodyOn:    isMod ? modPartOn(r.bodyOn, 'body') : rulePartOnFromRule(r.bodyOn,    r.bodyValue),
    body:      r.bodyValue || '',
    bodyType:  normReBodyType(r.bodyType),
    reqMethod: r.reqMethod || '',
    reqPath:   r.reqPath || '',
    redirectTo:      r.redirectTo || '',
    redirectExclude: r.redirectExclude || '',
    preserveHost:    !!r.preserveHost,
    mods: modList,
  };
  setEditorTabs(defaultEditorTab());   // 需求9：停在第一个已启用的部分
  renderRePane();
  openRulesEditor();
  // ：页内模态同样要记基线（否则关闭时 rewriteEditDirty 恒 false ⇒ 改动静默丢失）
  markRewriteBaseline();
}

// ：Ctrl+S 已收敛到全局唯一的 QSAVE 分派器（见文件上方的 QSAVE 模块）。
// 各弹窗自行 QSAVE.register；「编辑并重发」窗**不注册**（定板：Ctrl+S 无效、不拦截）。
function bindAddRule(){
  $('#rwNew').onclick = () => { if(!openRewriteRuleWindow('', '')) openTypePicker(); };

  // 重写列表新增控件：总开关 / 搜索 / 新建文件夹 / 导入 / 导出 / 帮助
  rwEnsureState();
  const rwEn = $('#rwEnabled');
  if(rwEn) rwEn.onchange = async () => {
    state.rwEnabled = rwEn.checked;
    await rwSaveConfig();
    renderRules();
    toast(state.rwEnabled ? '重写已启用' : '重写已禁用');
  };
  const rwS = $('#rwSearch');
  if(rwS) rwS.oninput = () => { state.rwSearch = rwS.value; renderRules(); };
  const rwNF = $('#rwNewFolder'); if(rwNF) rwNF.onclick = rwAddFolder;
  const rwI  = $('#rwImport');    if(rwI)  rwI.onclick  = rwImport;
  const rwE  = $('#rwExport');    if(rwE)  rwE.onclick  = rwExport;
  const rwH  = $('#rwHelp');      if(rwH)  rwH.onclick  = () => toast('右键规则可编辑 / 重命名 / 移动到文件夹；右键文件夹行可新建文件夹');
  rwLoadConfig();   // 异步拉总开关与文件夹，回来后自行 renderRules
  if(typeof bpLoad === 'function') bpLoad();   // 断点总开关也要进首页顶栏图标
  // （批二）：必须包一层箭头函数 —— 直接绑会把事件对象当 keepPreset（真值），取消时清不掉预置夹
  $('#rtCancel').onclick = cancelTypePicker;
  $('#rtOverlay').onclick = cancelTypePicker;
  $('#btnReReset').onclick = ()=> resetRuleEditor();
  // 条件表达式：点「语法说明」展开速查表；失焦即校验（把内核的结论直接画在输入框下）
  const rfHelp = $('#reFilterHelp');
  if(rfHelp) rfHelp.onclick = ()=>{
    const d = $('#reFilterDoc'); if(!d) return;
    d.style.display = (d.style.display === 'none' ? 'block' : 'none');
  };
  const rfInput = $('#reFilter');
  if(rfInput) rfInput.onblur = ()=> filterValidate(rfInput.value, 'reFilterErr');
  const wc = $('#reWildcard');
  if(wc) wc.onchange = syncWildText;      // 需求7：开关一动就更新右侧文案

  // 编辑窗的关闭途径：右上角 ✕ / 底部「取消」/ 点遮罩 / Esc —— 统一走脏确认
  $('#reClose').onclick = requestCloseRewriteEdit;
  $('#reCancel').onclick = requestCloseRewriteEdit;
  $('#reOverlay').onclick = requestCloseRewriteEdit;
  document.addEventListener('keydown', (e)=>{
    if(e.key !== 'Escape') return;
    if(REWRITE_EDIT_WIN) return;   // 独立详情窗：Esc 由 bindRewriteEditClose 统一处理（含脏确认）
    if(typeof REWRITE_WIN !== 'undefined' && REWRITE_WIN) return;   // /rewrite 列表窗由 bindRewriteKeys 处理（避免双弹确认）
    if(!rulesEditorOpen()) return;
    if(document.querySelector('#rtDlg.show')) return;    // 类型选择器自己处理 Esc
    if(document.querySelector('#reDynAssistDlg.show')) return; // 变量助手自己处理 Esc
    if(document.querySelector('#reModAssistDlg.show')) return; // 修改助手自己处理 Esc
    if(typeof LAYER !== 'undefined' && LAYER.hasOpen && LAYER.hasOpen()) return;  // 下拉 / 菜单先关（最内层优先）
    e.preventDefault();
    requestCloseRewriteEdit();
  });

  // （定板）：Ctrl+S 全应用唯一入口 = QSAVE。规则编辑器只保存、不关窗。
  // 顶层拿不到这里嵌套的 saveRewriteRule ⇒ 用 window 入口交给分派器调用。
  window.__qingSaveRewriteHotkey = function(){ return saveRewriteRule({ close: false }); };
  QSAVE.register('reDlg', rulesEditorOpen, function(){ window.__qingSaveRewriteHotkey(); });
  async function saveRewriteRule(opts){
    opts = opts || {};
    const url = $('#reUrl').value.trim();
    const filter = currentRuleFilter();
    // 条件表达式非空时它**完全取代**「方法 + URL」，此时 URL 可以不填。
    // 语法校验交给内核（filterValidate → /api/filter/validate），前端不重复实现一套，
    // 否则迟早出现「界面说合法、内核说不合法」这种最难排查的分歧。
    if(filter && !(await filterValidate(filter, 'reFilterErr'))) return;
    if(!url && !filter){ toast('请填写 URL 匹配'); return; }
    // 「三部分至少启用一项」只对替换类成立；重定向没有这三部分。
    if(isReplaceType(reType)){
      if(!reDraft.statusOn && !reDraft.headersOn && !reDraft.bodyOn){
        toast('请至少启用一项：' + reSideLabel() + '行 / ' + reSideLabel() + '头 / ' + reSideLabel() + '体'); return;
      }
      // 状态码是响应侧的概念：替换请求的「行」是方法+路径，不能拿状态码去卡它。
      if(reDraft.statusOn && reType !== 'replaceRequest' && String(reDraft.status).trim() === ''){
        toast('已启用「响应行」，请选择一个状态码'); return;
      }
      // ：动态模板只允许 JSON。占位符先替换成 null（引号内/外都合法）再校验语法。
      if(reDraft.bodyOn && reDraft.bodyType === 'dynamic'){
        const side = reType === 'replaceRequest' ? '动态请求' : '动态响应';
        const tpl = String(reDraft.body || '').trim();
        if(!tpl){ toast(side + '模板不能为空'); return; }
        const probe = tpl.replace(/\{\{[^{}]*\}\}/g, 'null');
        let ok = true;
        try{ JSON.parse(probe); }catch(e){ ok = false; }
        if(!ok){ toast(side + '模板不是合法 JSON（占位符 {{req.xxx}} 除外）'); return; }
      }
    }
    // 修改类：至少启用一个页签；仅对已启用页签的修改项做严格校验，停用页签草稿原样保留但不参与运行
    let cleanedMods = [];
    if(isModifyType(reType)){
      const hasEnabledScope = reType === 'modifyRequest'
        ? (reDraft.queryOn || reDraft.headersOn || reDraft.bodyOn)
        : (reDraft.headersOn || reDraft.bodyOn);
      if(!hasEnabledScope){
        toast('请至少启用一项：' + (reType === 'modifyRequest' ? '参数 / 请求头 / 请求体' : '响应头 / 响应体'));
        return;
      }
      const allMods = reDraft.mods || [];
      const enabledMods = [];
      const disabledDrafts = [];
      const enabledIndexMap = [];
      for(let i = 0; i < allMods.length; i++){
        const m = allMods[i];
        if(!m) continue;
        if(rePartOn(m.scope)){
          enabledMods.push(m);
          enabledIndexMap.push(i);
        } else if(!isModOpBlank(m)){
          disabledDrafts.push(m);
        }
      }
      const vr = validateAndCleanMods(enabledMods, reType);
      if(!vr.ok){
        const globalIdx = enabledIndexMap[vr.index] !== undefined ? enabledIndexMap[vr.index] : vr.index;
        if(vr.scope && currentEditorTarget() !== vr.scope){
          setEditorTabs(vr.scope);
          renderRePane(true);
        }
        highlightInvalidModRow(globalIdx, vr.message);
        toast(vr.message);
        return;
      }
      if(!vr.mods.length){
        toast('请至少在已启用的页签中添加一条有效的修改规则'); return;
      }
      cleanedMods = vr.mods.concat(disabledDrafts);
    }
    // 重定向的「重定向到」是必填（官方界面标了 *）
    if(reType === 'redirect' && String(reDraft.redirectTo || '').trim() === ''){
      toast('请填写「重定向到」地址'); return;
    }
    // （多实例）：PUT /api/rules 是全量数组 ⇒ 先取最新全量（别的窗口可能刚存过别的规则）
    try{
      const rr = await fetch(CORE + '/api/rules', { cache: 'no-store' });
      if(rr.ok){ const rd = await rr.json(); if(Array.isArray(rd)){ state.rules = rd; state.rulesLoaded = true; } }
    }catch(e){}
    const rulesBackup = JSON.parse(JSON.stringify(state.rules || []));
    const prevFolder = state.rwNewFolder;
    const existingRule = editingRuleId ? state.rules.find(x => x.id === editingRuleId) : null;
    const payload = {
      type: reType,                    // 重写类型；后端按 type 分派（空 = 旧版单目标规则）
      // 编辑态保留原规则启停状态，避免保存时把停用中的规则隐式重新启用；新建默认启用。
      enabled: editingRuleId ? (existingRule ? existingRule.enabled !== false : true) : true,
      // 作用阶段：重定向/替换请求/修改请求在**请求侧**，替换响应/修改响应在响应侧。
      // 内核按 kind 过滤规则 —— 写错就成了「规则存了却不生效」（最难查的一类）。
      kind: (reType === 'redirect' || reType === 'replaceRequest' || reType === 'modifyRequest') ? 'request' : 'response',
      method: $('#reMethodSel').value,
      urlPattern: url,
      matchType: 'any',
      wildcardEnabled: $('#reWildcard').checked,
      filter: filter,                     // A9：非空时后端优先用它，上面两行仅作回退
      // 旧字段保留默认值：新路径不看它们，但旧版读到时语义安全
      target: 'body',
      op: 'set',
      headerName: '',
      value: '',
      name: $('#reName').value.trim(),
      // 三部分：启用标志 + 内容（内容即使在停用状态下也保留，便于来回切换不丢草稿；
      // 后端以启用标志为准，停用的部分一律不参与替换）
      statusOn:  !!reDraft.statusOn,
      queryOn:   !!reDraft.queryOn,
      statusValue:  String(reDraft.status).trim(),
      headersOn: !!reDraft.headersOn,
      headersValue: reDraft.headers,
      bodyOn:    !!reDraft.bodyOn,
      bodyValue:    reDraft.body,
      bodyType:     reDraft.bodyType,
      // R3：类型专属字段（与内核 proxy.Rule 的 json 键一一对应）
      redirectTo:      reDraft.redirectTo,
      redirectExclude: reDraft.redirectExclude,
      preserveHost:    !!reDraft.preserveHost,
      reqMethod:       reDraft.reqMethod,
      reqPath:         reDraft.reqPath,
      mods: isModifyType(reType) ? cleanedMods : [],
    };
    // （批二）：从「文件夹右键 → 新建规则」进来的，新建的规则落到该夹
    if(!editingRuleId) payload.folder = state.rwNewFolder || '';
    const keepOpen = (opts.close === false);
    const wasEdit = !!editingRuleId;
    if(wasEdit){
      const r = state.rules.find(x => x.id === editingRuleId);
      if(r) Object.assign(r, payload);
    } else {
      payload.id = 'r-' + Date.now();
      state.rules.push(payload);
      state.rwNewFolder = '';          // 一次性：下一条新规则不再落进该夹
    }
    // 必须等内核落盘成功后再更新基线、提示并关闭窗口，避免失败时丢失表单草稿。
    const ok = await syncRules();
    if(!ok){
      state.rules = rulesBackup;
      state.rwNewFolder = prevFolder;
      renderRules();
      return;
    }
    if(wasEdit){
      // （定板）：保存后**保留 editingRuleId** —— 清空它会让「重开这条规则再保存」
      // 变成新增一条重复规则。保存即更新基线，脏标记归零。
      markRewriteBaseline();
      toast('规则已保存');
      if(!keepOpen) closeAfterSave();
    } else {
      if(keepOpen){
        // 继续编辑刚添加的规则：转成编辑态，后续保存走更新
        editingRuleId = payload.id;
        const T = reTypeOf(reType);
        $('#reTitle').innerHTML = `<span class="re-type-tag"><span class="rt-ico">${T.ico}</span><span>编辑：${esc($('#reName').value.trim() || T.name)}</span></span>`;
        $('#btnAddRule').textContent = '保存';
        if(typeof syncReBackTypeBtn === 'function') syncReBackTypeBtn();
        markRewriteBaseline();
        toast('规则已添加');
      } else {
        markRewriteBaseline();
        toast('规则已添加');
        closeAfterSave();              // 独立窗：加完即关，回到规则列表页
      }
    }
    renderRules();
  }
  if(!$('#btnAddRule').dataset.reEditBound){
    $('#btnAddRule').dataset.reEditBound = '1';
    $('#btnAddRule').onclick = () => saveRewriteRule({ close: true });
  }
}

function bindTopActions(){
  // 右上角主按钮（对齐官方）：暂停态显示「▶ 调试」→ 开始抓包；抓包态显示「⏸ 暂停」→ 暂停抓包
  $('#btnSim').onclick = async ()=>{
    const pill = $('#capturePill');
    const isPaused = !pill || pill.classList.contains('paused');
    await setCapturing(isPaused);
  };
  $('#btnClear').onclick = doClearFlows;
}

// ---------- i版：证书二维码（手机扫码 → /cert 安装引导页） ----------
let qrIPs = [];
// 网段优先级：192.168 > 10.x > 172.16-31 > 其他私网；保证默认选中最常见的 Wi-Fi 网卡
function ipPrefScore(ip){
  const m = /^(\d+)\.(\d+)\.(\d+)\.(\d+)$/.exec(ip || '');
  if(!m) return 0;
  const a = +m[1], b = +m[2];
  if(a === 192 && b === 168) return 100;
  if(a === 10) return 80;
  if(a === 172 && b >= 16 && b <= 31) return 60;
  return 10;
}
async function openCertQR(){
  const dlg = $('#qrDialog'), ov = $('#qrOverlay');
  const stage = $('#qrStage'), warn = $('#qrWarn');
  dlg.classList.add('show'); ov.classList.add('show');
  stage.setAttribute('aria-busy','true');
  stage.innerHTML = '<span class="qr-loading">生成中…</span>';
  $('#qrUrl').value = '';
  $('#qrIfaceWrap').hidden = true;
  warn.classList.remove('show');
  warn.innerHTML = '';
  try{
    const _nr = await coreFetch(CORE + '/api/network');
    if(!_nr.ok) throw new Error('HTTP ' + _nr.status);
    const data = await _nr.json();
    // 仅保留非回环 IPv4，按网段优先级排序并去重
    qrIPs = (data.ips || [])
      .filter(x => x && x.ip && !x.isLoopback)
      .sort((a,b) => ipPrefScore(b.ip) - ipPrefScore(a.ip));
    const seen = new Set(); qrIPs = qrIPs.filter(x => seen.has(x.ip) ? false : seen.add(x.ip));
    const cfg = data.config || {};
    const pairToken = String(data.pairToken || '').trim();
    const lip = (cfg.listenIP || '').trim();
    const low = lip.toLowerCase();
    const isLoop = !lip || low === '127.0.0.1' || low === '::1';

    // 网卡下拉始终显示（只要存在局域网 IP）：默认选中与设置中「监听网卡」
    // 一致的项；在下拉中切换网卡会同步修改监听网卡，保证
    // 二维码地址 / 手机页面 / 实际代理监听三者严格一致。
    if(!qrIPs.length){
      stage.innerHTML = '<span class="qr-err">未检测到局域网 IP<br>请确认电脑已连接 Wi-Fi / 有线网络</span>';
      stage.setAttribute('aria-busy','false');
      return;
    }
    let cur = qrIPs.findIndex(x => x.ip.toLowerCase() === low);
    if(cur < 0) cur = 0;

    const sel = $('#qrIface');
    sel.innerHTML = qrIPs.map((x,i) =>
      `<option value="${i}">${x.ip}${x.iface ? '（'+x.iface+'）' : ''}</option>`).join('');
    sel.value = String(cur);
    sel.onchange = async () => {
      const ip = qrIPs[+sel.value].ip;
      renderCertQR(ip, cfg.port, pairToken);
      try{
        const res = await coreFetch(CORE + '/api/proxy/config', {
          method:'POST', headers:{'Content-Type':'application/json'},
          body: JSON.stringify({ listenIP: ip })
        });
        const d = await res.json().catch(()=>({}));
        if(res.ok && d.ok !== false){
          toast('监听网卡已切换为 ' + ip);
          // 用新配置重建弹窗（警告条/选中态都以最新配置为准）
          await openCertQR();
        }else{
          toast(d.error || '切换监听网卡失败');
        }
      }catch(e){ toast('切换监听网卡失败：' + coreErrText(e)); }
    };
    $('#qrIfaceWrap').hidden = false;

    if(isLoop){
      // 当前监听为回环：二维码可先生成，但手机访问会被服务端拦截；
      // 在下拉里选一块局域网网卡即会自动切换监听并刷新本弹窗。
      warn.innerHTML =
        qSvg('ic_warning') + ' 当前抓包监听为 <b>' + esc(lip || '127.0.0.1') + '（仅本机）</b>，' +
        '手机扫码后将被服务端拦截。<br>请直接在上方网卡下拉中选择电脑的局域网 IP（会自动切换监听）。';
      warn.classList.add('show');
    }
    renderCertQR(qrIPs[cur].ip, cfg.port, pairToken);
  }catch(e){
    stage.innerHTML = '<span class="qr-err">' + esc('加载失败：' + coreErrText(e)) + '</span>';
    stage.setAttribute('aria-busy','false');
  }
}
function renderCertQR(ip, port, _pairToken){
  // 地址 = 抓包监听 IP + 抓包端口，附带常驻控制端口 ui：
  // 浏览器打开时访问代理端口证书页；qing 安卓端扫码时解析 ui 即可直接协同，无需令牌。
  const uiPort = (location.port && /^\d+$/.test(location.port)) ? location.port : '9001';
  const url = location.protocol + '//' + ip + ':' + port + '/?ui=' + uiPort;
  $('#qrUrl').value = url;
  // qrcode-generator：type 0 = 自动选版本，M 级容错
  const qr = qrcode(0, 'M');
  qr.addData(url);
  qr.make();
  $('#qrStage').innerHTML = qr.createSvgTag({cellSize:6, margin:2});
  $('#qrStage').setAttribute('aria-busy','false');
}
function closeCertQR(){
  $('#qrDialog').classList.remove('show');
  $('#qrOverlay').classList.remove('show');
}

// sslEnabled / certInstalled / certVerified / certStore 已迁至 core_icons_state.js（全窗口共享）

// 根据各功能实际状态刷新图标颜色 / 角标 / tooltip
function refreshQuickIcons(){
  // 重写： 起以「启用重写」总开关为准（原先靠"有没有启用中的规则"推导，
  // 有了真总开关后那个推导会给出误导性的图标状态）。
  const rw = $('#tbRewrite');
  if(rw){
    const on = state.rwEnabled !== false;
    rw.classList.toggle('on', on);
    rw.dataset.tip = on ? '重写已启用' : '重写已禁用';
  }
  // 断点：状态取自内核的「启用断点」总开关。
  // 之前这里没有断点分支 ⇒ 主界面顶栏**永远**显示「断点已禁用」，用户以为总开关没打开。
  // 网关：顶栏图标状态取自内核的「启用网关」总开关。
  // 之前没有这一段 ⇒ 打开网关后图标永远显示「已禁用」。
  const gw = $('#tbGateway');
  if(gw){
    const on = !!(state.gwQuickOn === true);
    gw.classList.toggle('on', on);
    gw.dataset.tip = on ? '网关已启用' : '网关已禁用';
  }
  // 网速限制：状态取自内核的「启用网络限制」总开关 + 当前生效模式
  const th = $('#tbThrottle');
  if(th){
    const on = !!(state.thEnabled === true);
    th.classList.toggle('on', on);
    th.dataset.tip = on ? ('网速限制：' + (state.thModeLabel || '已启用')) : '网速限制已禁用';
  }
  const bp = $('#tbBreakpoint');
  if(bp){
    const on = !!(state.bp && state.bp.enabled === true);
    bp.classList.toggle('on', on);
    bp.dataset.tip = on ? '断点已启用' : '断点已禁用';
  }
  // 二级代理：统一纯飞机字形（无斜杠），仅通过四态配色区分（灰/绿/橙黄/红）
  const upBtn = $('#tbUpstream');
  if(upBtn){
    const st = (state && state.upstreamStatus) ? state.upstreamStatus : { state:'disabled', enabled:false, url:'', fallbackDirect:true, fallbackCount:0, lastError:'' };
    const mode = st.state || (st.enabled ? 'ok' : 'disabled');
    const pathEl = document.getElementById('tbUpstreamPath');
    if(pathEl && typeof qSetIcon === 'function'){
      qSetIcon(pathEl, 'ic_upstream_plane_on');
    }
    upBtn.classList.toggle('on', mode === 'ok');
    upBtn.classList.toggle('warn', mode === 'degraded');
    upBtn.classList.toggle('err', mode === 'failed');
    const urlText = st.url ? (' ' + st.url) : '';
    if(mode === 'ok'){
      upBtn.dataset.tip = '二级代理正常：' + (st.url || '已启用') + '（左键关闭 / 右键菜单）';
    }else if(mode === 'degraded'){
      const n = st.fallbackCount > 0 ? ('，已回退 ' + st.fallbackCount + ' 次') : '';
      upBtn.dataset.tip = '二级代理不可达·已自动降级直连' + urlText + n + (st.lastError ? ('｜' + st.lastError) : '');
    }else if(mode === 'failed'){
      upBtn.dataset.tip = '二级代理不可达（严格模式未降级）' + urlText + (st.lastError ? ('｜' + st.lastError) : '');
    }else{
      upBtn.dataset.tip = st.url ? ('二级代理已禁用（保留：' + st.url + '，左键启用 / 右键菜单）') : '二级代理未启用（左键设置 / 右键菜单）';
    }
  }
  // 系统代理：未设置时地球带小叉角标；已设置时变绿无角标
  const sp = $('#tbSysproxy');
  if(sp){
    const on = !!sysProxyOn;
    sp.classList.toggle('on', on);
    sp.classList.toggle('badge-x', !on);
    const spPath = document.getElementById('tbSysproxyPath');
    if(spPath && typeof qSetIcon === 'function') qSetIcon(spPath, on ? 'ic_state_network_on' : 'ic_state_network_off');
    sp.dataset.tip = on ? '系统代理已设置' : '系统代理未设置';
  }
  // SSL 自动解密（兼顾未安装根证书警示与当前自动绕行域名数量角标）
  const ss = $('#tbSsl');
  if(ss){
    const missingCert = !!(certVerified && certInstalled === false);
    const abCount = (typeof sslMainAbWatch !== 'undefined' && sslMainAbWatch) ? Number(sslMainAbWatch.count || 0) : 0;
    ss.classList.toggle('on', !!sslEnabled && !missingCert);
    ss.classList.toggle('warn', missingCert);
    const badge = document.getElementById('tbSslAbBadge');
    if(badge){
      badge.hidden = !(abCount > 0);
      if(abCount > 0) badge.textContent = abCount > 99 ? '99+' : String(abCount);
    }
    const abSuffix = abCount > 0 ? ('｜当前自动绕行 ' + abCount + ' 个域名（右键可查看）') : '';
    if(missingCert){
      ss.dataset.tip = (sslEnabled
        ? 'SSL 已启用但本机未安装根证书（本机 HTTPS 抓包会报错，点击管理证书）'
        : '未安装根证书，SSL 解密未启用（点击安装证书）') + abSuffix;
    }else{
      ss.dataset.tip = (sslEnabled ? 'SSL已启用（点击关闭自动解密）' : 'SSL已禁用（点击开启自动解密）') + abSuffix;
    }
  }
}

function bindQuickBar(){
  bindThrottleIcon();   // 需求5：单击=总开关；右键=启用/添加规则/管理规则/解除固定
  $('#tbQr').onclick = openCertQR;
  $('#btnQrClose').onclick = closeCertQR;
  $('#qrOverlay').onclick = closeCertQR;
  $('#btnQrCopy').onclick = ()=>{
    const v = $('#qrUrl').value;
    if(!v){ toast('二维码尚未生成'); return; }
    qCopyText(v, '证书页链接已复制');
  };
  // 见 SPEC/ref §12
  // （启用/禁用 + 按顺序列出的各级规则、勾选态即该条 enabled + 添加规则 / 管理规则）。
  // 上一条实现是 notYet('网关') 占位 —— 用户点了只弹一句"暂不支持"。
  $('#tbGateway').onclick = () => { if(typeof gwQuickToggle === 'function') gwQuickToggle(); };
  $('#tbGateway').oncontextmenu = (ev) => { ev.preventDefault(); gwQuickMenu(ev.clientX, ev.clientY); };
  document.addEventListener('keydown', (e) => {
    const k = window.QPLAT ? QPLAT.eventKey(e) : String(e.key).toLowerCase();
    if(k !== 'g') return;
    const tag = (document.activeElement && document.activeElement.tagName) || '';
    if(tag === 'INPUT' || tag === 'TEXTAREA') return;
    const mod = window.QPLAT ? QPLAT.modKey(e) : e.ctrlKey;
    if(mod && e.shiftKey && !e.altKey){
      e.preventDefault();
      if(typeof gwQuickToggle === 'function') gwQuickToggle();
      return;
    }
    if(e.altKey && e.shiftKey && !mod){
      e.preventDefault();
      if(typeof openGatewayWindow === 'function'){ openGatewayWindow(); gwSetPendingNew(); }
      return;
    }
    if(e.altKey && !e.shiftKey && !mod){
      e.preventDefault();
      if(typeof openGatewayWindow === 'function') openGatewayWindow();
      else toast('当前环境不支持独立网关窗口');
    }
  });
  // 见 SPEC/ref §9
  // 右键 = 快捷菜单，打开列表窗口走右键菜单或 Ctrl+Shift+B。
  // 原实现是左键直接开窗口 —— 总开关只能进窗口里点，首页图标又永远显示「已禁用」，
  // 于是"断点功能无法开启"。Ctrl+Shift+B 的提示一直写在按钮上，但从来没绑定过，一并补上。
  $('#tbBreakpoint').onclick = ()=>{ if(typeof bpToggleEnabled === 'function') bpToggleEnabled(); };
  $('#tbBreakpoint').oncontextmenu = (e)=>{ e.preventDefault(); bpCtxOpen(e.clientX, e.clientY); };
  // AI 助手（最左，**纯入口**：无选中也能开；有选中则照旧先写 handoff）
  const tbAIEl = $('#tbAI');
  if(tbAIEl) tbAIEl.onclick = ()=>{ if(typeof openAIWindowAny === 'function') openAIWindowAny(); };
  // 重写：已实现 → 打开重写规则面板
  // 打开重写列表改走右键菜单的「管理规则」或 Alt+K。
  $('#tbRewrite').onclick = ()=>{ if(typeof rwToggleEnabled === 'function') rwToggleEnabled(); };
  // 单条重写（悬停文件夹展开该组规则、点一下开关该规则）、添加规则、管理规则。
  $('#tbRewrite').oncontextmenu = (e)=>{
    e.preventDefault();
    rwCtxOpen(e.clientX, e.clientY);
  };
  // 快捷键与**重写同一套语义**（也与他给的图一致）：
  // Ctrl+Shift+B = 切「启用断点」总开关 ；Alt+B = 管理（打开列表）；Shift+Alt+B = 添加（开列表 + 新建对话框）
  // 原先按钮提示里写着 Ctrl+Shift+B，但从未绑定——
  // 按图对齐后语义改成"切总开关"，打开列表交给 Alt+B。
  document.addEventListener('keydown', (e)=>{
    const k = window.QPLAT ? QPLAT.eventKey(e) : String(e.key).toLowerCase();
    if(k !== 'b') return;
    if(document.body.classList.contains('bpwin') || document.body.classList.contains('bpexecwin')) return;
    const mod = window.QPLAT ? QPLAT.modKey(e) : e.ctrlKey;
    if(mod && e.shiftKey && !e.altKey){ e.preventDefault(); bpToggleEnabled(); return; }
    if(e.altKey && e.shiftKey && !mod){ e.preventDefault(); bpCtxOpenNew(); return; }
    if(e.altKey && !e.shiftKey && !mod){ e.preventDefault(); openBreakpointWin(); return; }
  });
  // 系统代理（F12）
  $('#tbSysproxy').onclick = async ()=>{
    // （需求1）：状态读模块变量（设置面板里的那个 checkbox 已移除）
    await setSystemProxy(!sysProxyOn);
  };
  // SSL 自动解密开关
  // ：SSL 也走「左键=总开关、右键=菜单」这套（与网关 / 断点 / 重写 / 网速一致）。
  // 右键两项：禁用（启用）、SSL 设置…（打开独立 SSL 代理窗口）。
  $('#tbSsl').oncontextmenu = (ev) => { ev.preventDefault(); sslQuickMenu(ev.clientX, ev.clientY); };
  // 左键 = 总开关（真值以 /api/autodecrypt 为准，见 sslQuickToggle —— 与右键菜单同一个入口）
  $('#tbSsl').onclick = function(){ sslQuickToggle(); };
  (function(){
    const m = $('#sslQuickMenu');
    if(!m || m._bound) return;
    m._bound = true;
    m.addEventListener('click', async (ev) => {
      const it = ev.target.closest('[data-ssl]'); if(!it) return;
      const act = it.dataset.ssl;
      if(act === 'toggle'){
        await sslQuickToggle();
        if(m.classList.contains('show')){
          const lbl = m.querySelector('[data-ssl="toggle"] .lbl');
          if(lbl) lbl.textContent = sslEnabled ? '禁用 SSL 解密' : '启用 SSL 解密';
        }
        return;
      }
      sslQuickMenuClose();
      if(act === 'autobypass'){
        if(typeof openSSLWindowOnTab === 'function') openSSLWindowOnTab('autobypass');
        else openSSLWindowIfSupported();
      }
      else if(act === 'settings') openSSLWindowIfSupported();
    });
  })();
  // 快捷键：F12 切换系统代理；Ctrl+Shift+K 打开重写规则
  document.addEventListener('keydown', (e)=>{
    if(isTypingEl(document.activeElement)) return;
    if(e.key === 'F12'){
      e.preventDefault();
      const sp = $('#tbSysproxy');
      if(sp) sp.click();
    } else if((e.ctrlKey || e.metaKey) && e.shiftKey && (e.key === 'K' || e.key === 'k')){
      // 见 SPEC/ref §14
      // （原先绑的是「打开重写列表」，现由 Alt+K 承担，见下两个分支。）
      e.preventDefault();
      rwToggleEnabled();
    } else if(e.altKey && !e.ctrlKey && !e.metaKey && e.shiftKey && (e.key === 'K' || e.key === 'k')){
      // Shift+Alt+K = 添加规则
      e.preventDefault();
      if(!(typeof openRewriteRuleWindow === 'function' && openRewriteRuleWindow('', ''))){
        if(typeof openTypePicker === 'function') openTypePicker();
      }
    } else if(e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && (e.key === 'K' || e.key === 'k')){
      // Alt+K = 管理规则（打开重写列表窗口）
      e.preventDefault();
      openRulesDrawer();
    // 见 SPEC/ref §10
    // 复用既有统一入口 setCapturing（:12608）；判据与顶栏「▶ 调试/⏸ 暂停」按钮一致（:13653-13655）。
    // 要求 !shiftKey && !altKey ⇒ 与 Ctrl+Shift+G（网关总开关，:13823）互不干扰。
    } else if((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (e.key === 'G' || e.key === 'g')){
      e.preventDefault();
      const _pill = $('#capturePill');
      const _isPaused = !_pill || _pill.classList.contains('paused');
      if(typeof setCapturing === 'function') setCapturing(_isPaused);
    } else if(hlHotkeyMatches(e)){
      // 换成 Alt 还有个实际好处：Control+1..5 在浏览器/系统里是抢手货，容易不生效。
      // 修饰键改为**可配**（Alt / Ctrl），判定收敛到 hlHotkeyMatches。
      // 见 SPEC/ref §10
      // Control+1/2/3/4/5 = 五种颜色、Control+- = 划线、Control+0 = 取消高亮。
      e.preventDefault();
      applyFlowMeta({ highlight: HL_HOTKEY[e.key] });
    }
  });
  refreshQuickIcons();
}

// ---------- j版：系统代理右键菜单（自动启用 / Web·Socks / 代理规则 / 配置回环） ----------
let _spmCfg = null; // 菜单打开时缓存的代理配置
async function spmFetchCfg(){
  try{
    const r = await fetch(CORE + '/api/proxy/config');
    if(r.ok) return await r.json();
  }catch(e){}
  return null;
}
async function spmPost(body){
  try{
    const r = await coreFetch(CORE + '/api/proxy/config', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify(body)
    });
    const d = await r.json();
    if(d && d.ok && d.config){ _spmCfg = d.config; spmRepaint(); return d.config; }
    if(d && d.error) toast(d.error);
  }catch(e){ toast('设置失败：' + coreErrText(e)); }
  _spmCfg = await spmFetchCfg(); spmRepaint();
  return null;
}
function spmRepaint(){
  const menu = $('#sysProxyMenu'), sub = $('#sysProxySub');
  const c = _spmCfg || {};
  const setTick = (sel, on)=>{ const el=menu.querySelector(sel); if(el) el.querySelector('.tick').textContent = on?'✓':''; };
  setTick('[data-spm="auto"]', !!c.sysProxyAuto);
  const isSocks = c.proxyType === 'socks5';
  setTick('[data-spm="http"]', !isSocks);
  setTick('[data-spm="socks"]', isSocks);
  // 开启代理认证时禁用 Socks（SOCKS4 没有认证字段，写 socks= 会整机断网）
  const socksItem = menu.querySelector('[data-spm="socks"]');
  if(socksItem){
    const authOn = !!(c.proxyAuthUser && String(c.proxyAuthUser).trim());
    socksItem.classList.toggle('disabled', authOn);
    socksItem.title = authOn ? '开启代理认证时不可用' : '';
  }
  setTick('[data-spm="loopback"]', c.sysProxyLoopback !== false);
  const rule = c.sysProxyRule || 1;
  const addr = (c.listenIP && c.port) ? (c.listenIP + ':' + c.port) : 'ip:port';
  const ruleLabels = {
    1: {t:'ip:port', title: addr},
    2: {t:'http=http://ip:port;https=http://ip:port', title:'http=http://'+addr+';https=http://'+addr},
    3: {t:'http=ip:port;https=ip:port', title:'http='+addr+';https='+addr},
  };
  sub.querySelectorAll('.item').forEach(it=>{
    const n = +it.dataset.rule;
    it.querySelector('.tick').textContent = (n === rule) ? '✓' : '';
    const lbl = it.querySelector('.lbl');
    lbl.textContent = ruleLabels[n].t;
    it.title = ruleLabels[n].title;
  });
  // Socks 代理下「代理规则」无意义，置灰；**三类规则均可用**
  // 见 SPEC/ref §10
  const ruleItem = $('#spRuleItem');
  const isMacPlat = !!(window.QPLAT && QPLAT.isMac);
  if(ruleItem){
    ruleItem.hidden = isMacPlat;
    if(ruleItem.previousElementSibling && ruleItem.previousElementSibling.classList.contains('sep')){
      ruleItem.previousElementSibling.hidden = isMacPlat;
    }
    ruleItem.classList.toggle('disabled', isSocks);
  }
  sub.querySelectorAll('.item').forEach(it=>{
    it.classList.toggle('disabled', isSocks);
  });
  if(isSocks || isMacPlat) sub.classList.remove('show');
}
function spmClose(){
  $('#sysProxyMenu').classList.remove('show');
  $('#sysProxySub').classList.remove('show');
}
function bindSysProxyMenu(){
  const tb = $('#tbSysproxy'), menu = $('#sysProxyMenu'), sub = $('#sysProxySub');
  if(!tb || !menu || !sub) return;
  // 右键呼出（左键仍是原有的开/关系统代理）
  tb.addEventListener('contextmenu', (e)=>{
    e.preventDefault();
    // 本轮（性能）：原先 `await spmFetchCfg` 之后才 show —— 网络往返期间菜单完全不见，
    // 用户感知为「右键弹窗有延迟」。改为：先用已有缓存立即渲染并显示，刷新丢到后台，
    // 拿到新配置后再重绘一次（首次打开无缓存时先显示空勾，随后补齐，不影响手感）。
    spmRepaint();
    sub.classList.remove('show');
    menu.classList.add('show');
    // ：定位统一走 ctxPlace（真实尺寸 + 下方放不下向上翻）
    ctxPlace(menu, e.clientX, e.clientY, 6);
    // ⚠ 必须把结果存进 _spmCfg：原先丢弃返回值 ⇒ 重启后第一次打开菜单所有勾选都是空的
    // （用户看到「自动启用又变回关闭」）。见 修复。
    Promise.resolve(spmFetchCfg()).then((cfg)=>{ if(cfg) _spmCfg = cfg; spmRepaint(); }).catch(()=>{});
  });
  // ：带二级的一级项「点击 = 保持展开」—— 展开/收起统一交给 SUBHOVER。
  const ruleItem = $('#spRuleItem');
  ruleItem.addEventListener('click', (e)=>{
    e.stopPropagation();
    if(ruleItem.classList.contains('disabled')) return;
    SUBHOVER.press(ruleItem);
  });
  // 代理规则子项：1=ip:port / 2=http=…;https=… / 3=http=ip:port;https=ip:port
  // ⚠ `#sysProxySub` 是 `#sysProxyMenu` 的**兄弟**（不是子节点）⇒ 点它**不会**冒泡到上面 menu 的监听，
  // 必须单独绑。 这些项原来写死置灰、且**没有任何点击处理** ⇒ 解灰 + 在此接上。
  sub.addEventListener('click', async (e)=>{
    const it = e.target.closest('.item');
    if(!it || !it.dataset.rule) return;
    if(it.classList.contains('disabled')) return;
    const n = +it.dataset.rule;
    const c = _spmCfg || {};
    const lbl = sub.querySelector('[data-rulelbl="' + n + '"]');
    const txt = lbl ? lbl.textContent : String(n);
    if(c.sysProxyRule === n) return;          // 已经是这个写法，不重复下发
    await spmPost({sysProxyRule: n});
    toast('已切换代理规则：' + txt);
    if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
  });
  // 菜单项动作
  menu.addEventListener('click', async (e)=>{
    const it = e.target.closest('.item');
    if(!it || it.id === 'spRuleItem') return;
    if(it.classList.contains('disabled')) return;
    const c = _spmCfg || {};
    switch(it.dataset.spm){
      case 'auto': {
        const v = !c.sysProxyAuto;
        await spmPost({sysProxyAuto: v});
        toast(v ? '已开启自动启用（开始抓包时自动设置系统代理）' : '已关闭自动启用');
        break;
      }
      case 'http':
        if(c.proxyType !== 'http'){ await spmPost({proxyType:'http'}); toast('已切换为 Web 代理'); }
        break;
      case 'socks':
        if(c.proxyType !== 'socks5'){ await spmPost({proxyType:'socks5'}); toast('已切换为 Socks 系统代理'); }
        break;
      case 'loopback': {
        // 后端始终回传布尔（jfix：去掉 omitempty）；直接取反最稳妥
        const v = !c.sysProxyLoopback;
        await spmPost({sysProxyLoopback: v});
        toast(v ? '已开启配置回环（回环流量也走代理）' : '已关闭配置回环（本机地址绕过代理）');
        break;
      }
    }
    if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
    // ⚠ 这里**绝不能**无条件调 syncSettingsDrawer。
    // 它在 8622 行是 `window.syncSettingsDrawer = => open`，而 open = 「显示设置面板」——
    // 于是点这个菜单里的**任何一项**都会把设置弹出来（用户报的「点自动启用会弹出设置」就是它）。
    // 正确语义是「面板已经开着就刷新一下」，所以必须先判可视状态。
    const setPanel = document.getElementById('setDrawer');
    if(setPanel && setPanel.classList.contains('show') && typeof window.syncSettingsDrawer === 'function'){
      window.syncSettingsDrawer();
    }
  });
  // ：删掉这里的**第二条** sub.click 处理器。
  // 原先它与上面 20941 那条并存，点「代理规则 2/3」会先弹「该代理规则功能开发中」、
  // 随后第一条继续执行并再弹「已切换代理规则」—— 自相矛盾。
  // 后端 uisrv.go 的 sysProxyRule 合法域就是 1~3（:2106 校验 / :2496 生成 ProxyServer），早就支持。
}
