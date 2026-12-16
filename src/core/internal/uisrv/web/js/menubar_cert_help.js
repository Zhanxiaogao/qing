// ---------- 证书菜单 ----------
function openCertDrawer(){
  openCertModal({ tab:'local' });
}

function installCertLocal(){
  fetch(CORE + '/api/cert/install', { method:'POST', headers:{'Content-Type':'application/json'}, body:'{}' })
    .then(async r => { const j = await r.json(); if(!r.ok) throw new Error(j.error || ('HTTP ' + r.status)); return j; })
    .then(j => {
      if(typeof j.installed === 'boolean') certInstalled = j.installed;
      if(typeof j.verified === 'boolean') certVerified = j.verified;
      if(typeof j.store === 'string') certStore = j.store;
      if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
      toast(j && j.ok ? ((j.message || '证书已安装到本机') + '，请重启浏览器生效') : (j && j.error || '安装失败'));
    })
    .catch(e=>toast('安装失败：' + (e.message || e)));
}

function closeAndroidCertDialog(){
  document.getElementById('androidCertDlg').classList.remove('show');
  document.getElementById('androidCertOverlay').classList.remove('show');
}
let androidCertCandidate = null, androidCertRequest = 0;
let androidCertMode = 'module';      // 'module'（默认推荐） | 'direct'
let androidCertModAction = 'add';    // 已安装模块时：'add' | 'overwrite'
let androidCertView = 'main';        // 'main'（安装页） | 'manager'（模块证书管理二级视图）
let androidCertDelSet = new Set();   // 用户勾选要删除的模块证书文件名
let androidCertBusy = false;
let androidCertNeedsReboot = false;
let androidCertActionNotice = '';    // 最近一次操作结果文案（切换 Tab 或重新检测后清空）

function _acSetBtn(btn, disabled, reason){
  if(!btn) return;
  if(typeof setBtnDisabled === 'function') setBtnDisabled(btn, disabled, reason);
  else { btn.disabled = !!disabled; if(reason) btn.title = reason; }
}

function applyAndroidCertView(view, animate){
  androidCertView = (view === 'manager') ? 'manager' : 'main';
  const mainEl = document.getElementById('androidCertMainView');
  const mgrEl = document.getElementById('androidCertMgrView');
  const backBtn = document.getElementById('androidCertBackBtn');
  const titleEl = document.getElementById('androidCertDlgTitle');
  const installBtn = document.getElementById('androidCertInstall');
  const rebootBtn = document.getElementById('androidCertRebootBtn');
  const isMgr = androidCertView === 'manager';

  if(mainEl){
    mainEl.classList.remove('ac-view-fwd', 'ac-view-back');
    mainEl.hidden = isMgr;
    if(!isMgr && animate) mainEl.classList.add('ac-view-back');
  }
  if(mgrEl){
    mgrEl.classList.remove('ac-view-fwd', 'ac-view-back');
    mgrEl.hidden = !isMgr;
    if(isMgr && animate) mgrEl.classList.add('ac-view-fwd');
  }
  if(backBtn) backBtn.hidden = !isMgr;
  if(titleEl) titleEl.textContent = isMgr ? '模块证书管理' : '安装 CA 证书到 Android 设备';
  if(installBtn) installBtn.hidden = isMgr;
  if(rebootBtn) rebootBtn.hidden = isMgr || !androidCertNeedsReboot;
}

function openAndroidCertManager(){
  if(!androidCertCandidate || !androidCertCandidate.moduleInstalled){
    toast('当前设备尚未安装证书模块');
    return;
  }
  renderAndroidCertManager(androidCertCandidate);
  applyAndroidCertView('manager', true);
}

function closeAndroidCertManager(){
  applyAndroidCertView('main', true);
  requestAnimationFrame(() => syncAndroidCertModeTabs(false));
}

async function refreshAndroidCertView(){
  const select = document.getElementById('androidCertDevice');
  if(select && select.value){
    await checkAndroidCertDevice();
  }else{
    await loadAndroidCertDevices();
  }
}

async function installCertAndroid(){
  androidCertMode = 'module';
  androidCertModAction = 'add';
  androidCertDelSet = new Set();
  androidCertNeedsReboot = false;
  androidCertActionNotice = '';
  applyAndroidCertView('main', false);
  document.getElementById('androidCertDlg').classList.add('show');
  document.getElementById('androidCertOverlay').classList.add('show');
  document.getElementById('androidCertOverlay').onclick = closeAndroidCertDialog;
  syncAndroidCertModeTabs(false);
  requestAnimationFrame(() => syncAndroidCertModeTabs(false));
  await loadAndroidCertDevices();
}

function syncAndroidCertModeTabs(animate){
  const seg = document.getElementById('androidCertModeSeg');
  document.querySelectorAll('#androidCertModeSeg .qseg-btn').forEach(b => {
    const on = b.dataset.acMode === androidCertMode;
    b.classList.toggle('on', on);
    b.setAttribute('aria-selected', on ? 'true' : 'false');
  });
  const mb = document.getElementById('androidCertModuleBox');
  const db = document.getElementById('androidCertDirectBox');
  if(mb) mb.hidden = androidCertMode !== 'module';
  if(db) db.hidden = androidCertMode !== 'direct';
  if(seg && typeof syncTabIndicator === 'function'){
    syncTabIndicator(seg, {
      variant: 'seg',
      activeSel: '.qseg-btn.on',
      keyAttr: 'data-ac-mode',
      animate: !!animate,
    });
  }
}

function syncAndroidCertStatusCard(j){
  const statusEl = document.getElementById('androidCertStatus');
  if(!statusEl || !j) return;
  if(androidCertActionNotice){
    statusEl.textContent = androidCertActionNotice;
    return;
  }
  if(androidCertMode === 'module'){
    if(!j.moduleCanInstall){
      statusEl.textContent = j.moduleReason || j.status || '当前设备不支持证书模块安装';
    }else if(!j.moduleInstalled){
      statusEl.textContent = '尚未安装证书模块，可一键刷入并内置当前本机 CA';
    }else if(j.currentCAInstalledInModule){
      statusEl.textContent = j.moduleNeedsUpgrade
        ? '证书模块已包含当前本机 CA，可选择覆盖并升级模块版本'
        : '证书模块已就绪，且已包含当前本机 CA';
    }else{
      statusEl.textContent = '已安装证书模块，但尚未包含当前本机 CA';
    }
  }else{
    if(j.directCanInstall){
      statusEl.textContent = j.directNeedsRemount
        ? '系统分区当前只读，直写时将尝试安全 remount 后写入当前 CA'
        : '系统证书目录可写，可直接写入当前本机 CA';
    }else{
      statusEl.textContent = j.directReason || j.status || '当前设备不支持直写系统分区';
    }
  }
}

function syncAndroidCertPrimaryBtn(j){
  const installBtn = document.getElementById('androidCertInstall');
  if(!installBtn) return;
  if(!j){
    installBtn.textContent = androidCertMode === 'module' ? '安装模块' : '安装';
    _acSetBtn(installBtn, true, '请先连接并选择一台已授权的 Android 设备');
    return;
  }
  if(androidCertBusy){
    _acSetBtn(installBtn, true, '正在执行操作，请稍候');
    return;
  }
  if(androidCertMode === 'module'){
    if(!j.moduleCanInstall){
      installBtn.textContent = '安装模块';
      _acSetBtn(installBtn, true, j.moduleReason || '当前设备不满足证书模块安装条件');
    }else if(!j.moduleInstalled){
      installBtn.textContent = '刷入证书模块';
      _acSetBtn(installBtn, false, '');
    }else if(androidCertModAction === 'overwrite'){
      installBtn.textContent = j.moduleNeedsUpgrade ? '覆盖并升级模块' : '覆盖证书';
      _acSetBtn(installBtn, false, '');
    }else{
      installBtn.textContent = '新增证书';
      if(j.currentCAInstalledInModule){
        _acSetBtn(installBtn, true, '当前本机 CA 已在模块中，无需重复添加；如需清理旧证书请进入「模块证书管理」，或改选「覆盖安装」');
      }else{
        _acSetBtn(installBtn, false, '');
      }
    }
  }else{
    installBtn.textContent = '直写安装';
    if(j.directCanInstall){
      _acSetBtn(installBtn, false, '');
    }else{
      _acSetBtn(installBtn, true, j.directReason || '当前设备不支持直写系统分区');
    }
  }
}

function switchAndroidCertMode(mode){
  const next = (mode === 'direct') ? 'direct' : 'module';
  const changed = next !== androidCertMode;
  androidCertMode = next;
  if(changed) androidCertActionNotice = '';
  syncAndroidCertModeTabs(changed);
  syncAndroidCertStatusCard(androidCertCandidate);
  syncAndroidCertPrimaryBtn(androidCertCandidate);
}

function setAndroidCertModAction(act){
  androidCertModAction = (act === 'overwrite') ? 'overwrite' : 'add';
  const modBox = document.getElementById('androidCertModuleBox');
  if(modBox){
    modBox.querySelectorAll('.ac-radio[data-ac-act]').forEach(lab => {
      const on = lab.dataset.acAct === androidCertModAction;
      lab.classList.toggle('on', on);
      const inp = lab.querySelector('input[type="radio"]');
      if(inp && inp.checked !== on) inp.checked = on;
    });
  }
  syncAndroidCertPrimaryBtn(androidCertCandidate);
}

function toggleAndroidCertDel(name, checked, inputEl){
  if(checked) androidCertDelSet.add(name);
  else androidCertDelSet.delete(name);
  const row = inputEl && inputEl.closest ? inputEl.closest('.ac-cert-row') : null;
  if(row) row.classList.toggle('checked', !!checked);
  syncAndroidCertDelActions();
}

function toggleSelectAllAndroidCerts(checked){
  androidCertDelSet.clear();
  if(checked && androidCertCandidate && Array.isArray(androidCertCandidate.moduleCerts)){
    androidCertCandidate.moduleCerts.forEach(c => androidCertDelSet.add(c.fileName));
  }
  document.querySelectorAll('#androidCertMgrView input[data-ac-cert]').forEach(cb => {
    const on = androidCertDelSet.has(cb.dataset.acCert);
    cb.checked = on;
    const row = cb.closest('.ac-cert-row');
    if(row) row.classList.toggle('checked', on);
  });
  syncAndroidCertDelActions();
}

function selectAndroidCertOthers(onlyOthers){
  androidCertDelSet.clear();
  if(onlyOthers && androidCertCandidate && Array.isArray(androidCertCandidate.moduleCerts)){
    androidCertCandidate.moduleCerts.forEach(c => { if(!c.isCurrentCA) androidCertDelSet.add(c.fileName); });
  }
  document.querySelectorAll('#androidCertMgrView input[data-ac-cert]').forEach(cb => {
    const on = androidCertDelSet.has(cb.dataset.acCert);
    cb.checked = on;
    const row = cb.closest('.ac-cert-row');
    if(row) row.classList.toggle('checked', on);
  });
  syncAndroidCertDelActions();
}

function syncAndroidCertDelActions(){
  const certs = (androidCertCandidate && Array.isArray(androidCertCandidate.moduleCerts)) ? androidCertCandidate.moduleCerts : [];
  const total = certs.length;
  const otherCnt = certs.filter(c => !c.isCurrentCA).length;
  const n = androidCertDelSet.size;

  const allCb = document.getElementById('androidCertSelectAll');
  if(allCb){
    allCb.disabled = androidCertBusy || total === 0;
    allCb.checked = total > 0 && n === total;
    allCb.indeterminate = n > 0 && n < total;
  }
  const metaEl = document.getElementById('androidCertSelMeta');
  if(metaEl) metaEl.textContent = '已选 ' + n + ' / ' + total;

  const othersBtn = document.getElementById('androidCertPickOthersBtn');
  if(othersBtn){
    _acSetBtn(othersBtn, androidCertBusy || otherCnt === 0,
      androidCertBusy ? '正在执行操作，请稍候' : (otherCnt === 0 ? '模块内暂无其他非当前本机 CA 的证书' : ''));
  }
  const clearBtn = document.getElementById('androidCertClearSelBtn');
  if(clearBtn){
    _acSetBtn(clearBtn, androidCertBusy || n === 0,
      androidCertBusy ? '正在执行操作，请稍候' : (n === 0 ? '当前未勾选任何证书' : ''));
  }
  const delBtn = document.getElementById('androidCertDelBtn');
  if(delBtn){
    _acSetBtn(delBtn, androidCertBusy || n === 0,
      androidCertBusy ? '正在执行操作，请稍候' : (n === 0 ? '请先在下方列表勾选要删除的证书' : ''));
  }
}

function renderAndroidCertManager(j){
  const mgrEl = document.getElementById('androidCertMgrView');
  if(!mgrEl) return;
  if(!j || !j.moduleInstalled){
    mgrEl.innerHTML = '<div class="ac-banner warn"><span>当前设备尚未安装证书模块。</span></div>';
    return;
  }
  const certs = Array.isArray(j.moduleCerts) ? j.moduleCerts : [];
  const verText = j.moduleVersion || '未知版本';
  const listHtml = certs.length
    ? certs.map(c => {
        const isChecked = androidCertDelSet.has(c.fileName);
        const checked = isChecked ? ' checked' : '';
        let tag = '';
        if(c.isCurrentCA){
          tag = '<span class="ac-cert-tag">当前本机 CA</span>';
        }else if(c.expired){
          tag = '<span class="ac-cert-tag err">已过期</span>';
        }else if(c.stale){
          tag = '<span class="ac-cert-tag warn">旧版失效</span>';
        }
        const exp = c.notAfter ? ('有效期至 ' + c.notAfter) : '';
        return '<label class="ac-cert-row' + (isChecked ? ' checked' : '') + '">' +
          '<input type="checkbox" data-ac-cert="' + esc(c.fileName) + '"' + checked + ' onchange="toggleAndroidCertDel(this.dataset.acCert, this.checked, this)">' +
          '<div class="ac-cert-info">' +
            '<div class="ac-cert-top"><span>' + esc(c.subjectCN || '未知证书') + '</span><span class="ac-cert-fn">' + esc(c.fileName) + '</span>' + tag + '</div>' +
            '<div class="ac-cert-sub">' + esc([exp, c.sha256 ? ('SHA-256: ' + c.sha256.slice(0, 16) + '…') : ''].filter(Boolean).join(' · ')) + '</div>' +
          '</div></label>';
      }).join('')
    : '<div class="ac-cert-empty">模块目录中暂无证书</div>';

  mgrEl.innerHTML =
    '<div class="ac-banner ok"><span>证书模块（<b>' + esc(verText) + '</b>）当前管理 <b>' + certs.length + '</b> 张证书' + (j.currentCAInstalledInModule ? '，已包含当前本机 CA' : '，未包含当前本机 CA') + '。勾选后可直接删除并热生效（免重启）。</span></div>' +
    '<div class="ac-mgr-bar">' +
      '<label class="ac-chk-all"><input type="checkbox" id="androidCertSelectAll" onchange="toggleSelectAllAndroidCerts(this.checked)"><span>全选</span></label>' +
      '<span class="ac-sel-meta" id="androidCertSelMeta">已选 0 / ' + certs.length + '</span>' +
      '<span class="spacer"></span>' +
      '<div class="ac-mgr-acts">' +
        '<button class="btn sm" id="androidCertPickOthersBtn" type="button" onclick="selectAndroidCertOthers(true)">选其他</button>' +
        '<button class="btn sm" id="androidCertClearSelBtn" type="button" onclick="selectAndroidCertOthers(false)">清空勾选</button>' +
        '<button class="btn sm danger" id="androidCertDelBtn" type="button" onclick="deleteSelectedAndroidModuleCerts()">删除所选证书</button>' +
      '</div>' +
    '</div>' +
    '<div class="ac-cert-list">' + listHtml + '</div>';
  syncAndroidCertDelActions();
}

function renderAndroidCertState(j){
  syncAndroidCertModeTabs(false);
  const rootEl = document.getElementById('androidCertRoot');
  const reasonEl = document.getElementById('androidCertReason');
  const modBox = document.getElementById('androidCertModuleBox');
  const dirBox = document.getElementById('androidCertDirectBox');
  const rebootBtn = document.getElementById('androidCertRebootBtn');
  if(rebootBtn) rebootBtn.hidden = androidCertView === 'manager' || !androidCertNeedsReboot;

  if(!j){
    if(modBox) modBox.innerHTML = '';
    if(dirBox) dirBox.innerHTML = '';
    if(androidCertView === 'manager') applyAndroidCertView('main', false);
    syncAndroidCertPrimaryBtn(null);
    return;
  }

  syncAndroidCertStatusCard(j);
  if(rootEl){
    rootEl.textContent = '设备：' + (j.model || '未知') + ' · Android ' + (j.release || '未知') + '（SDK ' + (j.sdk || '未知') + '） · ' + (j.root || '无法确定 Root 权限');
    rootEl.className = j.hasRoot ? 'ac-ok' : 'ac-warn';
  }
  if(reasonEl){
    reasonEl.textContent = '当前 CA (' + (j.currentCertFileName || '-') + ') SHA-256: ' + (j.fingerprint || '未知') + ' · 构建指纹: ' + (j.deviceFingerprint || '未知');
  }

  // 清理已不存在的勾选证书
  const validNames = new Set((j.moduleCerts || []).map(c => c.fileName));
  Array.from(androidCertDelSet).forEach(n => { if(!validNames.has(n)) androidCertDelSet.delete(n); });

  if(!j.moduleInstalled && androidCertView === 'manager'){
    applyAndroidCertView('main', false);
  }

  // 渲染「证书模块」区域
  if(modBox){
    if(!j.moduleCanInstall){
      modBox.innerHTML = '<div class="ac-banner warn"><span>' + esc(j.moduleReason || '当前设备不支持证书模块安装') + '</span></div>';
    }else if(!j.moduleInstalled){
      modBox.innerHTML =
        '<div class="ac-banner"><span>设备尚未安装证书模块。将自动打包当前本机 CA（' + esc(j.currentCertFileName || '') + '）到 <b>qing-cert-magisk ' + esc(j.moduleTargetVersion || 'v1.0.0') + '</b> 并通过 ' + esc(j.rootType || 'Root') + ' 刷入（支持 Android 8–17、WebView 与新老 Flutter，零后台常驻）。</span></div>';
    }else{
      const certs = Array.isArray(j.moduleCerts) ? j.moduleCerts : [];
      const verText = (j.moduleVersion || '未知版本') + (j.moduleNeedsUpgrade ? (' → 可升级至 ' + (j.moduleTargetVersion || 'v1.0.0')) : '');
      const hasCurrent = !!j.currentCAInstalledInModule;
      const addDesc = hasCurrent
        ? '当前本机 CA 已存在于模块中，无需重复添加；如需清理旧证书请进入下方「模块证书管理」。'
        : '保留模块内其他证书，追加当前本机 CA 并通过 ctl.sh 热生效（免重启）。';
      const ovDesc = j.moduleNeedsUpgrade
        ? '清空模块内其他证书仅保留当前 CA，并同步升级模块包至 ' + (j.moduleTargetVersion || 'v1.0.0') + '（升级后需重启）。'
        : '清空模块内所有其他证书，仅保留当前本机 CA 并热生效（免重启）。';

      modBox.innerHTML =
        '<div class="ac-banner ok"><span>已检测到证书模块（<b>' + esc(verText) + '</b>，当前管理 <b>' + certs.length + '</b> 张证书' + (hasCurrent ? '，已包含当前 CA' : '，未包含当前 CA') + '）。请选择处理方式：</span></div>' +
        '<div class="ac-radios">' +
          '<label class="ac-radio' + (androidCertModAction === 'add' ? ' on' : '') + (hasCurrent ? ' dis' : '') + '" data-ac-act="add">' +
            '<input type="radio" name="acModAct" value="add"' + (androidCertModAction === 'add' ? ' checked' : '') + ' onchange="setAndroidCertModAction(\'add\')">' +
            '<span class="ac-radio-body">' +
              '<span class="ac-radio-title"><b>新增证书（保留其他证书 · 免重启）</b>' + (hasCurrent ? '<span class="ac-cert-tag">已存在</span>' : '') + '</span>' +
              '<span class="ac-radio-sub">' + esc(addDesc) + '</span>' +
            '</span>' +
          '</label>' +
          '<label class="ac-radio' + (androidCertModAction === 'overwrite' ? ' on' : '') + '" data-ac-act="overwrite">' +
            '<input type="radio" name="acModAct" value="overwrite"' + (androidCertModAction === 'overwrite' ? ' checked' : '') + ' onchange="setAndroidCertModAction(\'overwrite\')">' +
            '<span class="ac-radio-body">' +
              '<span class="ac-radio-title"><b>覆盖安装（清空其他证书，仅保留当前 CA）</b></span>' +
              '<span class="ac-radio-sub">' + esc(ovDesc) + '</span>' +
            '</span>' +
          '</label>' +
        '</div>' +
        '<div class="ac-mgr-entry" role="button" tabindex="0" onclick="openAndroidCertManager()" onkeydown="if(event.key===\'Enter\'||event.key===\' \'){event.preventDefault();openAndroidCertManager();}">' +
          '<div class="ac-mgr-entry-info">' +
            '<div class="ac-mgr-entry-title"><span>模块证书管理</span><span class="ac-mgr-count">' + certs.length + ' 张</span></div>' +
            '<div class="ac-mgr-entry-sub">查看模块内全部证书，支持批量多选删除并热生效（免重启）</div>' +
          '</div>' +
          '<button class="btn sm" type="button" onclick="event.stopPropagation();openAndroidCertManager()">管理证书 ›</button>' +
        '</div>';
    }
  }

  // 同步刷新二级视图「模块证书管理」
  if(j.moduleInstalled){
    renderAndroidCertManager(j);
  }

  // 渲染「直写系统分区」区域
  if(dirBox){
    if(j.directCanInstall){
      const msg = j.directNeedsRemount
        ? '系统分区当前只读，点击安装将先尝试安全 remount，再直接写入 /system/etc/security/cacerts/' + (j.currentCertFileName || '') + '。若分区为只读动态分区，建议切换至「证书模块」方式。'
        : '系统证书目录可写，点击安装将直接写入 /system/etc/security/cacerts/' + (j.currentCertFileName || '') + ' 并回读校验。';
      dirBox.innerHTML = '<div class="ac-banner' + (j.directNeedsRemount ? ' warn' : ' ok') + '"><span>' + esc(msg) + '</span></div>';
    }else{
      const canSwitch = !!j.moduleCanInstall;
      dirBox.innerHTML =
        '<div class="ac-banner warn">' +
          '<span>' + esc(j.directReason || '当前设备不支持直写系统分区') + '</span>' +
          (canSwitch ? '<button class="btn sm" type="button" onclick="switchAndroidCertMode(\'module\')">切换至证书模块</button>' : '') +
        '</div>';
    }
  }

  // 更新主按钮文案与逻辑禁用态
  syncAndroidCertPrimaryBtn(j);
}

async function loadAndroidCertDevices(){
  const select = document.getElementById('androidCertDevice');
  const prevSerial = select ? select.value : '';
  select.replaceChildren();
  ++androidCertRequest; androidCertCandidate = null; androidCertBusy = false; androidCertNeedsReboot = false;
  androidCertActionNotice = '';
  androidCertDelSet.clear();
  document.getElementById('androidCertRoot').textContent = '';
  document.getElementById('androidCertReason').textContent = '';
  const status = document.getElementById('androidCertStatus');
  status.textContent = '正在查找设备…';
  renderAndroidCertState(null);
  try{
    const r = await fetch(CORE + '/api/cert/android-devices', {cache:'no-store'}), j = await r.json();
    if(!r.ok || !j.ok) throw new Error(j.error || ('HTTP ' + r.status));
    if(!j.devices || !j.devices.length){
      const emptyOpt = document.createElement('option'); emptyOpt.value = ''; emptyOpt.textContent = '未检测到已授权设备'; select.appendChild(emptyOpt);
      if(typeof qsSyncEl === 'function') qsSyncEl(select);
      status.textContent = '未发现已授权 ADB 设备；请连接设备并授权 USB / 无线调试。';
      renderAndroidCertState(null);
      return;
    }
    j.devices.forEach(d=>{
      const option = document.createElement('option');
      option.value = d.serial;
      const tag = d.conn === 'wifi' ? ' [无线]' : '';
      option.textContent = (d.model || '未知型号') + ' (' + d.serial + ')' + tag;
      select.appendChild(option);
    });
    // 有设备时默认选中第一台设备（若之前已选设备仍在线则保持）
    const keep = prevSerial && j.devices.some(d => d.serial === prevSerial);
    select.value = keep ? prevSerial : j.devices[0].serial;
    if(typeof qsSyncEl === 'function') qsSyncEl(select);
    await checkAndroidCertDevice();
  }catch(e){
    status.textContent = '设备查询失败：' + (e.message || e);
    renderAndroidCertState(null);
  }
}

async function checkAndroidCertDevice(){
  const select = document.getElementById('androidCertDevice');
  const serial = select ? select.value : '';
  const requestId = ++androidCertRequest; androidCertCandidate = null; androidCertBusy = false;
  androidCertActionNotice = '';
  const status = document.getElementById('androidCertStatus');
  document.getElementById('androidCertRoot').textContent = '';
  document.getElementById('androidCertReason').textContent = '';
  if(!serial){
    status.textContent = '请选择一台设备检查系统证书。';
    renderAndroidCertState(null);
    return;
  }
  status.textContent = '正在检查设备权限与证书状态…';
  syncAndroidCertPrimaryBtn(null);
  try{
    const r = await fetch(CORE + '/api/cert/android-devices?serial=' + encodeURIComponent(serial), {cache:'no-store'}), j = await r.json();
    if(requestId !== androidCertRequest || document.getElementById('androidCertDevice').value !== serial) return;
    if(!r.ok || !j.ok) throw new Error(j.error || ('HTTP ' + r.status));
    androidCertCandidate = j;
    renderAndroidCertState(j);
  }catch(e){
    if(requestId === androidCertRequest){
      status.textContent = '检查失败：' + (e.message || e);
      renderAndroidCertState(null);
    }
  }
}

async function submitAndroidCert(){
  const candidate = androidCertCandidate;
  const select = document.getElementById('androidCertDevice');
  if(!candidate || !select || select.value !== candidate.serial){
    toast('请先选择一台已检测通过的 Android 设备');
    return;
  }
  const payload = {
    serial: candidate.serial,
    transport: candidate.transport,
    fingerprint: candidate.fingerprint,
    deviceFingerprint: candidate.deviceFingerprint,
    user: candidate.user || '0',
    mode: androidCertMode,
  };
  if(androidCertMode === 'module'){
    if(!candidate.moduleInstalled){
      payload.action = 'install';
    }else if(androidCertModAction === 'overwrite'){
      payload.action = 'overwrite';
    }else{
      if(candidate.currentCAInstalledInModule){
        toast('当前本机 CA 已在模块中，无需重复添加', { ms: 2600 });
        return;
      }
      payload.action = 'add';
    }
  }
  androidCertBusy = true;
  const requestId = ++androidCertRequest;
  syncAndroidCertPrimaryBtn(candidate);
  document.getElementById('androidCertStatus').textContent = '正在执行操作，请稍候…';
  try{
    const r = await fetch(CORE + '/api/cert/android-devices', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(payload)}), j = await r.json();
    if(requestId !== androidCertRequest) return;
    androidCertBusy = false;
    if(!r.ok || !j.ok){
      const msg = (j && j.error) || ('HTTP ' + r.status);
      androidCertActionNotice = '操作未完成：' + msg;
      toast(msg, { ms: 3200 });
      renderAndroidCertState(candidate);
      return;
    }
    if(j.needsReboot) androidCertNeedsReboot = true;
    if(j.inspect){
      androidCertCandidate = j.inspect;
      androidCertDelSet.clear();
    }
    androidCertActionNotice = j.status || '';
    renderAndroidCertState(androidCertCandidate);
    if(j.status){
      toast(j.status, { ms: 3200 });
    }
  }catch(e){
    if(requestId === androidCertRequest){
      androidCertBusy = false;
      const msg = e.message || String(e);
      androidCertActionNotice = '操作失败：' + msg;
      toast('操作失败：' + msg, { ms: 3200 });
      renderAndroidCertState(candidate);
    }
  }
}

async function deleteSelectedAndroidModuleCerts(){
  const candidate = androidCertCandidate;
  const names = Array.from(androidCertDelSet);
  if(!candidate || !names.length){
    toast('请先在下方列表勾选要删除的证书');
    return;
  }
  if(!await openConfirm({ text: '确认从证书模块删除所选 ' + names.length + ' 张证书？删除后将立即热生效。', okText: '删除' })) return;
  androidCertBusy = true;
  const requestId = ++androidCertRequest;
  syncAndroidCertDelActions();
  syncAndroidCertPrimaryBtn(candidate);
  document.getElementById('androidCertStatus').textContent = '正在删除所选证书…';
  try{
    const r = await fetch(CORE + '/api/cert/android-devices', {
      method:'POST',
      headers:{'Content-Type':'application/json'},
      body: JSON.stringify({
        serial: candidate.serial,
        transport: candidate.transport,
        fingerprint: candidate.fingerprint,
        deviceFingerprint: candidate.deviceFingerprint,
        mode: 'module',
        action: 'delete_certs',
        deleteNames: names,
      }),
    });
    const j = await r.json();
    if(requestId !== androidCertRequest) return;
    androidCertBusy = false;
    if(!r.ok || !j.ok){
      const msg = (j && j.error) || ('HTTP ' + r.status);
      toast(msg, { ms: 3200 });
      renderAndroidCertState(candidate);
      return;
    }
    androidCertDelSet.clear();
    if(j.inspect) androidCertCandidate = j.inspect;
    androidCertActionNotice = j.status || '';
    renderAndroidCertState(androidCertCandidate);
    if(j.status){
      toast(j.status, { ms: 2600 });
    }
  }catch(e){
    if(requestId === androidCertRequest){
      androidCertBusy = false;
      toast('删除失败：' + (e.message || e), { ms: 3000 });
      renderAndroidCertState(candidate);
    }
  }
}

async function rebootAndroidCertDevice(){
  const candidate = androidCertCandidate;
  if(!candidate) return;
  if(!await openConfirm({ text: '确认立即重启设备 ' + (candidate.model || candidate.serial) + '？重启后证书模块将正式生效。', okText: '立即重启' })) return;
  try{
    const r = await fetch(CORE + '/api/cert/android-devices', {
      method:'POST',
      headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ serial: candidate.serial, transport: candidate.transport, mode: 'module', action: 'reboot' }),
    });
    const j = await r.json();
    if(!r.ok || !j.ok) throw new Error((j && j.error) || ('HTTP ' + r.status));
    androidCertNeedsReboot = false;
    androidCertActionNotice = j.status || '已发送重启指令';
    toast(androidCertActionNotice, { ms: 3000 });
    renderAndroidCertState(candidate);
  }catch(e){
    toast('重启失败：' + (e.message || e), { ms: 3000 });
  }
}

async function installCertIOS(){
  const st = await exportCACert('crt');
  if(st === 'ok') toast('请将导出的证书传到 iOS，安装后在「证书信任设置」中启用');
}

async function installCertFirefox(){
  const st = await exportCACert('crt');
  if(st === 'ok') toast('请在 Firefox 设置 → 隐私与安全 → 证书 → 查看证书 → 证书颁发机构中导入并信任该证书');
}

async function installCertJavaVM(){
  try{
    const infoResponse = await fetch(CORE + '/api/cert/install-java', {cache:'no-store'});
    const info = await infoResponse.json();
    if(!infoResponse.ok || !info.ok) throw new Error(info.error || ('HTTP ' + infoResponse.status));
    if(!await openConfirm({text:'将当前 qing 根证书导入 Java 信任库：\n' + info.cacerts, okText:'导入'})) return;
    const response = await fetch(CORE + '/api/cert/install-java', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({cacerts:info.cacerts})});
    const result = await response.json();
    if(!response.ok || !result.ok) throw new Error(result.error || result.stderr || ('HTTP ' + response.status));
    toast(result.message || '已导入 Java 信任库');
  }catch(e){ toast('Java 信任库操作失败：' + (e.message || e)); }
}

async function exportCACert(kind){
  const map = {
    crt:  { url:'/api/cert/download?format=crt', name:'qing-ca.crt' },
    pem:  { url:'/api/cert/download?format=pem', name:'qing-ca.pem' },
    zero: { url:'/api/cert/system', name:'qing-ca.0' },
    p12:  { url:'/api/cert/p12', name:'qing-ca.p12' },
  };
  const m = map[kind];
  if(!m){ toast('未知导出格式'); return 'error'; }
  try{
    const r = await fetch(CORE + m.url);
    if(!r.ok) throw new Error('HTTP ' + r.status);
    const cd = r.headers.get('Content-Disposition') || '';
    const match = kind === 'zero' && /filename=\"([0-9a-fA-F]{8}\.0)\"/i.exec(cd);
    if(kind === 'zero' && !match) throw new Error('服务器没有返回有效的 Android 证书文件名');
    return await qingDownload(match ? match[1] : m.name, await r.blob());
  }catch(e){ toast('导出证书失败：' + (e.message || e)); return 'error'; }
}

// ---------- 帮助菜单 ----------
let docsMenuRequest = 0;
async function refreshDocsAvailability(){
  const request = ++docsMenuRequest, item = MENU_DEFS.help.items.find(it=>it.t === '文档');
  item.disabled = true; item.why = '正在检查文档目录';
  try{
    const r = await fetch(CORE + '/api/apppath?what=docs', {cache:'no-store'}), j = await r.json();
    if(request !== docsMenuRequest) return;
    if(!r.ok || !j.ok) throw new Error('检查失败');
    item.disabled = !j.available; item.why = j.available ? '' : (j.reason || '无法检查文档目录');
  }catch(e){ if(request === docsMenuRequest){ item.disabled = true; item.why = '无法检查文档目录'; } }
}
async function openDocsFolder(){
  try{
    const r = await fetch(CORE + '/api/apppath?what=docs', {method:'POST', headers:{'Content-Type':'application/json'}, body:'{}'}), j = await r.json();
    if(!r.ok || !j.ok || !j.available) throw new Error(j.reason || j.error || '打开文档目录失败');
  }catch(e){ toast(e.message || '打开文档目录失败'); }
}
refreshDocsAvailability();

function copyDiagnostics(){
  const lines = [
    'qing 诊断信息',
    '时间：' + new Date().toISOString(),
    '版本：' + (window.QING_VERSION || '未知'),
    '内核：' + (state.coreOnline ? '已连接' : '未连接'),
    '地址：' + (document.getElementById('captureAddr') ? document.getElementById('captureAddr').textContent : '-'),
    '会话数：' + ((state.flows || []).length),
    'UA：' + navigator.userAgent,
  ];
  const text = lines.join('\n');
  qCopyText(text, '诊断信息已复制');
}
