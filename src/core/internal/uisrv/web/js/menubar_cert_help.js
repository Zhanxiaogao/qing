// ---------- 证书菜单 ----------
function openCertDrawer(){
  openCertModal({ tab:'local' });
}

let _localCertBusy = false;
let _javaCertBusy = false;

function certStoreDisplayText(store){
  return t(
    store === 'machine' ? 'cert.store_machine'
      : (store === 'user' ? 'cert.store_user'
        : ((store === 'keychain' || store === 'login') ? 'cert.store_keychain' : 'cert.store_system'))
  );
}

async function installCertLocal(){
  if(_localCertBusy){
    toast(t('cert.local_busy'));
    return;
  }
  _localCertBusy = true;
  try{
    const stRes = await fetch(CORE + '/api/cert?refresh=1', { cache:'no-store' });
    const st = await stRes.json().catch(()=>({}));
    if(!stRes.ok) throw new Error((st && st.error) || ('HTTP ' + stRes.status));
    if(typeof st.installed === 'boolean') certInstalled = st.installed;
    if(typeof st.verified === 'boolean') certVerified = st.verified;
    if(typeof st.store === 'string') certStore = st.store;
    if(typeof refreshQuickIcons === 'function') refreshQuickIcons();

    let force = false;
    if(st.verified && st.installed === true){
      const storeText = certStoreDisplayText(st.store);
      const staleCount = Array.isArray(st.staleCerts) ? st.staleCerts.length : 0;
      let msg = t('cert.local_already_confirm', { store: storeText });
      if(staleCount > 0) msg += t('cert.local_already_stale_suffix', { n: staleCount });
      const ans = await openConfirm({
        text: msg,
        okText: t('cert.btn_reinstall'),
        altText: t('cert.btn_open_manage'),
        okVariant: 'primary',
      });
      if(ans === 'alt'){ openCertDrawer(); return; }
      if(ans !== 'ok') return;
      force = true;
    }else if(!st.verified){
      const ans = await openConfirm({
        text: t('cert.local_unverified_confirm'),
        okText: t('cert.btn_try_install'),
        altText: t('cert.btn_open_manage'),
        okVariant: 'primary',
      });
      if(ans === 'alt'){ openCertDrawer(); return; }
      if(ans !== 'ok') return;
      force = true;
    }

    const r = await fetch(CORE + '/api/cert/install', {
      method:'POST',
      headers:{'Content-Type':'application/json'},
      body: JSON.stringify(force ? { force: true } : {}),
    });
    const j = await r.json().catch(()=>({}));
    if(typeof j.installed === 'boolean') certInstalled = j.installed;
    if(typeof j.verified === 'boolean') certVerified = j.verified;
    if(typeof j.store === 'string') certStore = j.store;
    if(!r.ok || !j.ok) throw new Error((j && j.error) || ('HTTP ' + r.status));
    if(j.alreadyInstalled){
      if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
      toast(j.message || t('cert.recheck_ok'));
      return;
    }
    let autoSslEnabled = false;
    if(certInstalled === true && typeof sslEnabled !== 'undefined' && !sslEnabled && typeof toggleAutoDecrypt === 'function'){
      autoSslEnabled = !!(await toggleAutoDecrypt(true, { silent: true }));
    }
    if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
    if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
    toast(autoSslEnabled
      ? t('cert.install_toast_ssl')
      : t('cert.local_installed_restart', { msg: (j.message || t('cert.local_installed_default')) }));
  }catch(e){
    toast(t('cert.install_fail_msg', { msg: (e.message || e) }));
  }finally{
    _localCertBusy = false;
  }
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
  if(titleEl) titleEl.textContent = t(isMgr ? 'acert.title_mgr' : 'acert.title_install');
  if(installBtn) installBtn.hidden = isMgr;
  if(rebootBtn) rebootBtn.hidden = isMgr || !androidCertNeedsReboot;
}

function openAndroidCertManager(){
  if(!androidCertCandidate || !androidCertCandidate.moduleInstalled){
    toast(t('acert.no_module'));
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
      statusEl.textContent = j.moduleReason || j.status || t('acert.module_unsupported');
    }else if(!j.moduleInstalled){
      statusEl.textContent = t('acert.module_not_installed_tip');
    }else if(j.currentCAInstalledInModule){
      statusEl.textContent = j.moduleNeedsUpgrade
        ? t('acert.module_has_ca_upgrade')
        : t('acert.module_ready_has_ca');
    }else{
      statusEl.textContent = t('acert.module_missing_ca');
    }
  }else{
    if(j.directAlreadyInstalled){
      statusEl.textContent = t('acert.direct_already_tip');
    }else if(j.directCanInstall){
      statusEl.textContent = j.directNeedsRemount
        ? t('acert.direct_ro_tip')
        : t('acert.direct_rw_tip');
    }else{
      statusEl.textContent = j.directReason || j.status || t('acert.direct_unsupported');
    }
  }
}

function syncAndroidCertPrimaryBtn(j){
  const installBtn = document.getElementById('androidCertInstall');
  if(!installBtn) return;
  if(!j){
    installBtn.textContent = t(androidCertMode === 'module' ? 'acert.btn_install_module' : 'acert.btn_install');
    _acSetBtn(installBtn, true, t('acert.need_auth_device'));
    return;
  }
  if(androidCertBusy){
    _acSetBtn(installBtn, true, t('acert.busy_wait'));
    return;
  }
  if(androidCertMode === 'module'){
    if(!j.moduleCanInstall){
      installBtn.textContent = t('acert.btn_install_module');
      _acSetBtn(installBtn, true, j.moduleReason || t('acert.module_cond_fail'));
    }else if(!j.moduleInstalled){
      installBtn.textContent = t('acert.btn_flash_module');
      _acSetBtn(installBtn, false, '');
    }else if(androidCertModAction === 'overwrite'){
      installBtn.textContent = t(j.moduleNeedsUpgrade ? 'acert.btn_overwrite_upgrade' : 'acert.btn_overwrite_cert');
      _acSetBtn(installBtn, false, '');
    }else{
      installBtn.textContent = t('acert.btn_add_cert');
      if(j.currentCAInstalledInModule){
        _acSetBtn(installBtn, true, t('acert.already_in_module_why'));
      }else{
        _acSetBtn(installBtn, false, '');
      }
    }
  }else{
    if(j.directAlreadyInstalled){
      installBtn.textContent = t('acert.btn_installed');
      _acSetBtn(installBtn, true, j.directReason || t('acert.direct_already_tip'));
    }else{
      installBtn.textContent = t('acert.btn_direct_install');
      if(j.directCanInstall){
        _acSetBtn(installBtn, false, '');
      }else{
        _acSetBtn(installBtn, true, j.directReason || t('acert.direct_unsupported'));
      }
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
  if(metaEl) metaEl.textContent = t('acert.sel_meta', { n: n, total: total });

  const othersBtn = document.getElementById('androidCertPickOthersBtn');
  if(othersBtn){
    _acSetBtn(othersBtn, androidCertBusy || otherCnt === 0,
      androidCertBusy ? t('acert.busy_wait') : (otherCnt === 0 ? t('acert.no_other_certs') : ''));
  }
  const clearBtn = document.getElementById('androidCertClearSelBtn');
  if(clearBtn){
    _acSetBtn(clearBtn, androidCertBusy || n === 0,
      androidCertBusy ? t('acert.busy_wait') : (n === 0 ? t('acert.none_checked') : ''));
  }
  const delBtn = document.getElementById('androidCertDelBtn');
  if(delBtn){
    _acSetBtn(delBtn, androidCertBusy || n === 0,
      androidCertBusy ? t('acert.busy_wait') : (n === 0 ? t('acert.check_to_delete') : ''));
  }
}

function renderAndroidCertManager(j){
  const mgrEl = document.getElementById('androidCertMgrView');
  if(!mgrEl) return;
  if(!j || !j.moduleInstalled){
    mgrEl.innerHTML = '<div class="ac-banner warn"><span>' + esc(t('acert.no_module_period')) + '</span></div>';
    return;
  }
  const certs = Array.isArray(j.moduleCerts) ? j.moduleCerts : [];
  const verText = j.moduleVersion || t('acert.unknown_ver');
  const listHtml = certs.length
    ? certs.map(c => {
        const isChecked = androidCertDelSet.has(c.fileName);
        const checked = isChecked ? ' checked' : '';
        let tag = '';
        if(c.isCurrentCA){
          tag = '<span class="ac-cert-tag">' + esc(t('acert.tag_current_ca')) + '</span>';
        }else if(c.expired){
          tag = '<span class="ac-cert-tag err">' + esc(t('cert.tag_expired')) + '</span>';
        }else if(c.stale){
          tag = '<span class="ac-cert-tag warn">' + esc(t('acert.tag_old_invalid')) + '</span>';
        }
        const exp = c.notAfter ? t('acert.valid_until', { date: c.notAfter }) : '';
        return '<label class="ac-cert-row' + (isChecked ? ' checked' : '') + '">' +
          '<input type="checkbox" data-ac-cert="' + esc(c.fileName) + '"' + checked + ' onchange="toggleAndroidCertDel(this.dataset.acCert, this.checked, this)">' +
          '<div class="ac-cert-info">' +
            '<div class="ac-cert-top"><span>' + esc(c.subjectCN || t('acert.unknown_cert')) + '</span><span class="ac-cert-fn">' + esc(c.fileName) + '</span>' + tag + '</div>' +
            '<div class="ac-cert-sub">' + esc([exp, c.sha256 ? ('SHA-256: ' + c.sha256.slice(0, 16) + '…') : ''].filter(Boolean).join(' · ')) + '</div>' +
          '</div></label>';
      }).join('')
    : '<div class="ac-cert-empty">' + esc(t('acert.module_empty')) + '</div>';

  mgrEl.innerHTML =
    '<div class="ac-banner ok"><span>' + t('acert.mgr_banner_html', { ver: esc(verText), cnt: certs.length, has: t(j.currentCAInstalledInModule ? 'acert.has_current_ca' : 'acert.missing_current_ca') }) + '</span></div>' +
    '<div class="ac-mgr-bar">' +
      '<label class="ac-chk-all"><input type="checkbox" id="androidCertSelectAll" onchange="toggleSelectAllAndroidCerts(this.checked)"><span>' + esc(t('acert.select_all')) + '</span></label>' +
      '<span class="ac-sel-meta" id="androidCertSelMeta">' + esc(t('acert.sel_meta', { n: 0, total: certs.length })) + '</span>' +
      '<span class="spacer"></span>' +
      '<div class="ac-mgr-acts">' +
        '<button class="btn sm" id="androidCertPickOthersBtn" type="button" onclick="selectAndroidCertOthers(true)">' + esc(t('acert.pick_others')) + '</button>' +
        '<button class="btn sm" id="androidCertClearSelBtn" type="button" onclick="selectAndroidCertOthers(false)">' + esc(t('acert.clear_sel')) + '</button>' +
        '<button class="btn sm danger" id="androidCertDelBtn" type="button" onclick="deleteSelectedAndroidModuleCerts()">' + esc(t('acert.del_selected')) + '</button>' +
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
    rootEl.textContent = t('acert.device_line', { model: (j.model || t('acert.unknown')), rel: (j.release || t('acert.unknown')), sdk: (j.sdk || t('acert.unknown')), root: (j.root || t('acert.root_unknown')) });
    rootEl.className = j.hasRoot ? 'ac-ok' : 'ac-warn';
  }
  if(reasonEl){
    reasonEl.textContent = t('acert.fp_line', { fn: (j.currentCertFileName || '-'), fp: (j.fingerprint || t('acert.unknown')), dfp: (j.deviceFingerprint || t('acert.unknown')) });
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
      modBox.innerHTML = '<div class="ac-banner warn"><span>' + esc(j.moduleReason || t('acert.module_unsupported')) + '</span></div>';
    }else if(!j.moduleInstalled){
      modBox.innerHTML =
        '<div class="ac-banner"><span>' + t('acert.flash_banner_html', { fn: esc(j.currentCertFileName || ''), ver: esc(j.moduleTargetVersion || 'v1.0.0'), root: esc(j.rootType || 'Root') }) + '</span></div>';
    }else{
      const certs = Array.isArray(j.moduleCerts) ? j.moduleCerts : [];
      const verText = (j.moduleVersion || t('acert.unknown_ver')) + (j.moduleNeedsUpgrade ? t('acert.upgrade_suffix', { ver: (j.moduleTargetVersion || 'v1.0.0') }) : '');
      const hasCurrent = !!j.currentCAInstalledInModule;
      const addDesc = hasCurrent
        ? t('acert.add_exists_desc')
        : t('acert.add_new_desc');
      const ovDesc = j.moduleNeedsUpgrade
        ? t('acert.overwrite_upg_desc', { ver: (j.moduleTargetVersion || 'v1.0.0') })
        : t('acert.overwrite_desc');

      modBox.innerHTML =
        '<div class="ac-banner ok"><span>' + t('acert.detected_banner_html', { ver: esc(verText), cnt: certs.length, has: t(hasCurrent ? 'acert.has_current_ca' : 'acert.missing_current_ca') }) + '</span></div>' +
        '<div class="ac-radios">' +
          '<label class="ac-radio' + (androidCertModAction === 'add' ? ' on' : '') + (hasCurrent ? ' dis' : '') + '" data-ac-act="add">' +
            '<input type="radio" name="acModAct" value="add"' + (androidCertModAction === 'add' ? ' checked' : '') + ' onchange="setAndroidCertModAction(\'add\')">' +
            '<span class="ac-radio-body">' +
              '<span class="ac-radio-title">' + t('acert.radio_add_html') + '' + (hasCurrent ? '<span class="ac-cert-tag">' + esc(t('acert.tag_exists')) + '</span>' : '') + '</span>' +
              '<span class="ac-radio-sub">' + esc(addDesc) + '</span>' +
            '</span>' +
          '</label>' +
          '<label class="ac-radio' + (androidCertModAction === 'overwrite' ? ' on' : '') + '" data-ac-act="overwrite">' +
            '<input type="radio" name="acModAct" value="overwrite"' + (androidCertModAction === 'overwrite' ? ' checked' : '') + ' onchange="setAndroidCertModAction(\'overwrite\')">' +
            '<span class="ac-radio-body">' +
              '<span class="ac-radio-title">' + t('acert.radio_overwrite_html') + '</span>' +
              '<span class="ac-radio-sub">' + esc(ovDesc) + '</span>' +
            '</span>' +
          '</label>' +
        '</div>' +
        '<div class="ac-mgr-entry" role="button" tabindex="0" onclick="openAndroidCertManager()" onkeydown="if(event.key===\'Enter\'||event.key===\' \'){event.preventDefault();openAndroidCertManager();}">' +
          '<div class="ac-mgr-entry-info">' +
            '<div class="ac-mgr-entry-title"><span>' + esc(t('acert.title_mgr')) + '</span><span class="ac-mgr-count">' + esc(t('acert.count_unit', { n: certs.length })) + '</span></div>' +
            '<div class="ac-mgr-entry-sub">' + esc(t('acert.mgr_entry_sub')) + '</div>' +
          '</div>' +
          '<button class="btn sm" type="button" onclick="event.stopPropagation();openAndroidCertManager()">' + esc(t('acert.btn_manage_certs')) + '</button>' +
        '</div>';
    }
  }

  // 同步刷新二级视图「模块证书管理」
  if(j.moduleInstalled){
    renderAndroidCertManager(j);
  }

  // 渲染「直写系统分区」区域
  if(dirBox){
    if(j.directAlreadyInstalled){
      const msg = t('acert.direct_already_long', { fn: (j.currentCertFileName || '') });
      dirBox.innerHTML = '<div class="ac-banner ok"><span>' + esc(msg) + '</span></div>';
    }else if(j.directCanInstall){
      const msg = j.directNeedsRemount
        ? t('acert.direct_ro_long', { fn: (j.currentCertFileName || '') })
        : t('acert.direct_rw_long', { fn: (j.currentCertFileName || '') });
      dirBox.innerHTML = '<div class="ac-banner' + (j.directNeedsRemount ? ' warn' : ' ok') + '"><span>' + esc(msg) + '</span></div>';
    }else{
      const canSwitch = !!j.moduleCanInstall;
      dirBox.innerHTML =
        '<div class="ac-banner warn">' +
          '<span>' + esc(j.directReason || t('acert.direct_unsupported')) + '</span>' +
          (canSwitch ? '<button class="btn sm" type="button" onclick="switchAndroidCertMode(\'module\')">' + esc(t('acert.btn_switch_module')) + '</button>' : '') +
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
  status.textContent = t('acert.finding_devices');
  renderAndroidCertState(null);
  try{
    const r = await fetch(CORE + '/api/cert/android-devices', {cache:'no-store'}), j = await r.json();
    if(!r.ok || !j.ok) throw new Error(j.error || ('HTTP ' + r.status));
    if(!j.devices || !j.devices.length){
      const emptyOpt = document.createElement('option'); emptyOpt.value = ''; emptyOpt.textContent = t('acert.no_auth_device_opt'); select.appendChild(emptyOpt);
      if(typeof qsSyncEl === 'function') qsSyncEl(select);
      status.textContent = t('acert.no_adb_device');
      renderAndroidCertState(null);
      return;
    }
    j.devices.forEach(d=>{
      const option = document.createElement('option');
      option.value = d.serial;
      const tag = d.conn === 'wifi' ? t('acert.tag_wifi') : '';
      option.textContent = (d.model || t('acert.unknown_model')) + ' (' + d.serial + ')' + tag;
      select.appendChild(option);
    });
    // 有设备时默认选中第一台设备（若之前已选设备仍在线则保持）
    const keep = prevSerial && j.devices.some(d => d.serial === prevSerial);
    select.value = keep ? prevSerial : j.devices[0].serial;
    if(typeof qsSyncEl === 'function') qsSyncEl(select);
    await checkAndroidCertDevice();
  }catch(e){
    status.textContent = t('acert.query_fail', { msg: (e.message || e) });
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
    status.textContent = t('acert.pick_device_check');
    renderAndroidCertState(null);
    return;
  }
  status.textContent = t('acert.checking_status');
  syncAndroidCertPrimaryBtn(null);
  try{
    const r = await fetch(CORE + '/api/cert/android-devices?serial=' + encodeURIComponent(serial), {cache:'no-store'}), j = await r.json();
    if(requestId !== androidCertRequest || document.getElementById('androidCertDevice').value !== serial) return;
    if(!r.ok || !j.ok) throw new Error(j.error || ('HTTP ' + r.status));
    androidCertCandidate = j;
    renderAndroidCertState(j);
  }catch(e){
    if(requestId === androidCertRequest){
      status.textContent = t('acert.check_fail', { msg: (e.message || e) });
      renderAndroidCertState(null);
    }
  }
}

async function submitAndroidCert(){
  const candidate = androidCertCandidate;
  const select = document.getElementById('androidCertDevice');
  if(!candidate || !select || select.value !== candidate.serial){
    toast(t('acert.pick_passed_device'));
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
        toast(t('acert.already_in_module_toast'), { ms: 2600 });
        return;
      }
      payload.action = 'add';
    }
  }
  androidCertBusy = true;
  const requestId = ++androidCertRequest;
  syncAndroidCertPrimaryBtn(candidate);
  document.getElementById('androidCertStatus').textContent = t('acert.busy_wait_ellipsis');
  try{
    const r = await fetch(CORE + '/api/cert/android-devices', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(payload)}), j = await r.json();
    if(requestId !== androidCertRequest) return;
    androidCertBusy = false;
    if(!r.ok || !j.ok){
      const msg = (j && j.error) || ('HTTP ' + r.status);
      androidCertActionNotice = t('acert.op_incomplete', { msg: msg });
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
      androidCertActionNotice = t('acert.op_failed', { msg: msg });
      toast(t('acert.op_failed', { msg: msg }), { ms: 3200 });
      renderAndroidCertState(candidate);
    }
  }
}

async function deleteSelectedAndroidModuleCerts(){
  const candidate = androidCertCandidate;
  const names = Array.from(androidCertDelSet);
  if(!candidate || !names.length){
    toast(t('acert.check_to_delete'));
    return;
  }
  if(!await openConfirm({ text: t('acert.del_confirm', { n: names.length }), okText: t('common.delete') })) return;
  androidCertBusy = true;
  const requestId = ++androidCertRequest;
  syncAndroidCertDelActions();
  syncAndroidCertPrimaryBtn(candidate);
  document.getElementById('androidCertStatus').textContent = t('acert.deleting');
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
      toast(t('acert.del_fail', { msg: (e.message || e) }), { ms: 3000 });
      renderAndroidCertState(candidate);
    }
  }
}

async function rebootAndroidCertDevice(){
  const candidate = androidCertCandidate;
  if(!candidate) return;
  if(!await openConfirm({ text: t('acert.reboot_confirm', { dev: (candidate.model || candidate.serial) }), okText: t('acert.reboot_now') })) return;
  try{
    const r = await fetch(CORE + '/api/cert/android-devices', {
      method:'POST',
      headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ serial: candidate.serial, transport: candidate.transport, mode: 'module', action: 'reboot' }),
    });
    const j = await r.json();
    if(!r.ok || !j.ok) throw new Error((j && j.error) || ('HTTP ' + r.status));
    androidCertNeedsReboot = false;
    androidCertActionNotice = j.status || t('acert.reboot_sent');
    toast(androidCertActionNotice, { ms: 3000 });
    renderAndroidCertState(candidate);
  }catch(e){
    toast(t('acert.reboot_fail', { msg: (e.message || e) }), { ms: 3000 });
  }
}

async function installCertIOS(){
  if(typeof openCertModal === 'function'){
    openCertModal({ tab:'mobile', focus:'ios' });
    return;
  }
  await exportCACert('mobileconfig', { okMsg: t('cert.ios_export_toast'), ms: 6000 });
}

async function installCertFirefox(){
  if(typeof openCertModal === 'function'){
    openCertModal({ tab:'mobile', focus:'firefox' });
    return;
  }
  await exportCACert('crt', { okMsg: t('cert.ff_export_toast'), ms: 6000 });
}

async function installCertJavaVM(){
  if(_javaCertBusy){
    toast(t('cert.java_busy'));
    return;
  }
  _javaCertBusy = true;
  try{
    const infoResponse = await fetch(CORE + '/api/cert/install-java', {cache:'no-store'});
    const info = await infoResponse.json();
    if(!infoResponse.ok || !info.ok) throw new Error(info.error || ('HTTP ' + infoResponse.status));
    if(info.status === 'installed' || info.installed === true){
      toast(t('cert.java_already_installed', { path: info.cacerts }), { ms: 3600 });
      return;
    }
    let replace = false;
    if(info.status === 'alias_conflict' || info.conflict === true){
      const ok = await openConfirm({
        text: t('cert.java_conflict_confirm', { path: info.cacerts }),
        okText: t('cert.java_btn_replace'),
        okVariant: 'primary',
      });
      if(!ok) return;
      replace = true;
    }else{
      const ok = await openConfirm({
        text: t('cert.java_confirm', { path: info.cacerts }),
        okText: t('cert.java_btn_import'),
        okVariant: 'primary',
      });
      if(!ok) return;
    }
    toast(t('cert.java_importing'), { ms: 2400 });
    const response = await fetch(CORE + '/api/cert/install-java', {
      method:'POST',
      headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ cacerts: info.cacerts, replace }),
    });
    const result = await response.json();
    if(!response.ok || !result.ok) throw new Error(result.error || result.stderr || ('HTTP ' + response.status));
    toast(result.message || t('cert.java_done'));
  }catch(e){
    toast(t('cert.java_fail', { msg: (e.message || e) }));
  }finally{
    _javaCertBusy = false;
  }
}

async function exportCACert(kind, opts){
  const map = {
    mobileconfig: { url:'/api/cert/download?format=mobileconfig', name:'qing-ca.mobileconfig' },
    crt:  { url:'/api/cert/download?format=crt', name:'qing-ca.crt' },
    pem:  { url:'/api/cert/download?format=pem', name:'qing-ca.pem' },
    zero: { url:'/api/cert/system', name:'qing-ca.0' },
    p12:  { url:'/api/cert/p12', name:'qing-ca.p12' },
  };
  const m = map[kind];
  if(!m){ toast(t('cert.export_unknown_fmt')); return 'error'; }
  try{
    const r = await fetch(CORE + m.url);
    if(!r.ok) throw new Error('HTTP ' + r.status);
    const cd = r.headers.get('Content-Disposition') || '';
    const match = kind === 'zero' && /filename=\"([0-9a-fA-F]{8}\.0)\"/i.exec(cd);
    if(kind === 'zero' && !match) throw new Error(t('cert.export_no_android_name'));
    return await qingDownload(match ? match[1] : m.name, await r.blob(), opts);
  }catch(e){ toast(t('cert.export_fail_msg', { msg: (e.message || e) })); return 'error'; }
}

// ---------- 帮助菜单 ----------
let docsMenuRequest = 0;
async function refreshDocsAvailability(){
  const request = ++docsMenuRequest, item = MENU_DEFS.help.items.find(it=>it.id === 'help_docs' || it.t === t('menu.help.docs'));
  item.disabled = true; item.why = t('help.docs_checking');
  try{
    const r = await fetch(CORE + '/api/apppath?what=docs', {cache:'no-store'}), j = await r.json();
    if(request !== docsMenuRequest) return;
    if(!r.ok || !j.ok) throw new Error(t('help.docs_check_fail'));
    item.disabled = !j.available; item.why = j.available ? '' : (j.reason || t('help.docs_check_fail'));
  }catch(e){ if(request === docsMenuRequest){ item.disabled = true; item.why = t('help.docs_check_fail'); } }
}
async function openDocsFolder(){
  try{
    const r = await fetch(CORE + '/api/apppath?what=docs', {method:'POST', headers:{'Content-Type':'application/json'}, body:'{}'}), j = await r.json();
    if(!r.ok || !j.ok || !j.available) throw new Error(j.reason || j.error || t('help.docs_open_fail'));
  }catch(e){ toast(e.message || t('help.docs_open_fail')); }
}
refreshDocsAvailability();

const QING_GH_BASE = 'https://' + 'github.com/qover12/qing';

function openExternalHelpUrl(rawUrl){
  const url = String(rawUrl || '').trim();
  if(!url || !/^https?:\/\//i.test(url)) return;
  fetch(CORE + '/api/open-url', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ url }),
  }).then(r => r.json()).then(j => {
    if(!j || !j.ok) window.open(url, '_blank', 'noopener,noreferrer');
  }).catch(() => {
    window.open(url, '_blank', 'noopener,noreferrer');
  });
}

function openFeedbackPage(){
  const url = window.__qingIssuesUrl || (QING_GH_BASE + '/issues/new/choose');
  openExternalHelpUrl(url);
}

// ---------- 设置页「关于 qing」区块（原独立关于弹窗已完整迁入设置 → 关于） ----------
let _aboutBound = false;

function _aboutMetaSnapshot(){
  const m = (window.__qingMeta && typeof window.__qingMeta === 'object') ? window.__qingMeta : {};
  const version = String(m.version || window.QING_VERSION || '').trim() || 'dev';
  const repoUrl = String(m.repoUrl || window.__qingRepoUrl || '').trim() || QING_GH_BASE;
  const issuesUrl = String(m.issuesUrl || window.__qingIssuesUrl || '').trim() || (QING_GH_BASE + '/issues/new/choose');
  const deviceLabel = String(m.deviceLabel || '').trim() || '-';
  const goVersion = String(m.goVersion || '').trim() || '-';
  const license = String(m.license || '').trim() || 'MIT License';
  return { version, repoUrl, issuesUrl, deviceLabel, goVersion, license };
}

function renderAboutDialog(){
  const info = _aboutMetaSnapshot();
  const setText = (id, val) => {
    const el = document.getElementById(id);
    if(el) el.textContent = val;
  };
  setText('aboutVer', info.version);
  setText('aboutMetaVer', info.version);
  setText('aboutMetaPlatform', info.deviceLabel);
  setText('aboutMetaRuntime', info.goVersion);
  setText('aboutMetaLicense', info.license);
}

function _copyAboutEnvInfo(){
  const info = _aboutMetaSnapshot();
  const lines = [
    'qing: ' + info.version,
    'Platform: ' + info.deviceLabel,
    'Runtime: ' + info.goVersion,
    'License: ' + info.license,
    'Repo: ' + info.repoUrl,
  ];
  qCopyText(lines.join('\n'), t('help.env_copied'));
}

function _bindAboutDialog(){
  if(_aboutBound) return;
  const repoBtn = document.getElementById('aboutRepoBtn');
  const issuesBtn = document.getElementById('aboutIssuesBtn');
  const copyBtn = document.getElementById('aboutCopyBtn');
  const updBtn = document.getElementById('aboutCheckUpdate');
  if(!repoBtn && !issuesBtn && !copyBtn && !updBtn) return;
  _aboutBound = true;
  if(repoBtn) repoBtn.addEventListener('click', () => openExternalHelpUrl(_aboutMetaSnapshot().repoUrl));
  if(issuesBtn) issuesBtn.addEventListener('click', () => openFeedbackPage());
  if(copyBtn) copyBtn.addEventListener('click', _copyAboutEnvInfo);
  if(updBtn) updBtn.addEventListener('click', () => openUpdateCheckDialog());
}

function initSettingsAbout(){
  _bindAboutDialog();
  renderAboutDialog();
}
window.initSettingsAbout = initSettingsAbout;

async function openAboutDialog(){
  // 设置窗口内直接切到「关于」分类；主窗口点击菜单项则打开设置窗口并自动定位到「关于」。
  if(typeof SETTINGS_WIN !== 'undefined' && SETTINGS_WIN){
    if(typeof setNavSwitch === 'function') setNavSwitch('about');
    initSettingsAbout();
    return;
  }
  try{
    if(typeof pushSettingsGoto === 'function') pushSettingsGoto('#setAboutPane');
  }catch(e){}
  if(typeof openSettingsWindowIfSupported === 'function'){
    const ok = await openSettingsWindowIfSupported();
    if(ok) return;
  }
  const info = _aboutMetaSnapshot();
  toast(t('help.about_toast', { ver: info.version }));
}

// ---------- 检查更新弹窗（复用 .rpd 外壳与 LAYER.regEsc） ----------
let _updBound = false;
let _updReleasesUrl = QING_GH_BASE + '/releases';
let _updCnReleasesUrl = '';
let _updSourceMode = 'auto';
let _updCustomMirror = '';
let _updNativeReveal = false;
let _updDlPollTimer = null;
let _updLastDlState = null;

function _updFormatSize(bytes){
  const n = Number(bytes || 0);
  if(!(n > 0)) return '';
  if(n >= 1024 * 1024) return (n / (1024 * 1024)).toFixed(1) + ' MB';
  if(n >= 1024) return (n / 1024).toFixed(1) + ' KB';
  return n + ' B';
}

function _updFormatSpeed(bps){
  const n = Number(bps || 0);
  if(!(n > 0)) return '0 B/s';
  if(n >= 1024 * 1024) return (n / (1024 * 1024)).toFixed(1) + ' MB/s';
  if(n >= 1024) return (n / 1024).toFixed(1) + ' KB/s';
  return n + ' B/s';
}

function _updSourceDisplayName(id){
  const keyMap = {
    jsdelivr_fastly: 'upd.src_name_jsdelivr_fastly',
    jsdelivr_cdn: 'upd.src_name_jsdelivr_cdn',
    cnb: 'upd.src_name_cnb',
    pages: 'upd.src_name_pages',
    github_raw: 'upd.src_name_github_raw',
    github_api: 'upd.src_name_github_api',
    custom: 'upd.src_name_custom',
    mirror: 'upd.src_name_mirror',
    github: 'upd.src_name_github',
  };
  const k = keyMap[String(id || '').toLowerCase()];
  return k ? t(k) : String(id || '');
}

function _updSafeUrl(raw){
  const s = String(raw || '').trim();
  if(/^(https?:\/\/|mailto:)/i.test(s)) return s;
  return '';
}

function _updMdInline(text){
  const codeSpans = [];
  const linkSpans = [];
  // 先抽出行内代码并转义，避免代码里的 `*` / `_` 破坏外层粗体或斜体匹配。
  let s = String(text || '').replace(/`([^`\n]+)`/g, (_m, c) => {
    const idx = codeSpans.length;
    codeSpans.push('<code class="upd-md-code">' + esc(c) + '</code>');
    return '\x00UC' + idx + '\x00';
  });
  s = esc(s);
  // 出于安全与弹窗体积约束，不内联渲染远程图片，仅保留替代文案。
  s = s.replace(/!\[([^\]]*)\]\(([^)\s]+)\)/g, '$1');
  s = s.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (_m, label, url) => {
    const u = _updSafeUrl(url);
    if(!u) return label;
    const idx = linkSpans.length;
    const styledLabel = label
      .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
      .replace(/__([^_]+)__/g, '<strong>$1</strong>')
      .replace(/~~([^~]+)~~/g, '<del>$1</del>');
    linkSpans.push(
      '<a class="upd-md-a" href="' + esc(u) + '" data-upd-link="' + esc(u) + '">' + styledLabel + '</a>'
    );
    return '\x00UA' + idx + '\x00';
  });
  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  s = s.replace(/__([^_]+)__/g, '<strong>$1</strong>');
  s = s.replace(/(^|[^*])\*([^*\n]+)\*/g, '$1<em>$2</em>');
  s = s.replace(/~~([^~]+)~~/g, '<del>$1</del>');
  s = s.replace(/\bhttps?:\/\/[^\s<>"'\x00]+/gi, (rawUrl) => {
    let clean = rawUrl;
    let trail = '';
    while(clean.length > 8 && /[.,;:!?)\]）。，；！？）】]$/.test(clean)){
      trail = clean.slice(-1) + trail;
      clean = clean.slice(0, -1);
    }
    const u = _updSafeUrl(clean);
    if(!u) return rawUrl;
    return '<a class="upd-md-a" href="' + esc(u) + '" data-upd-link="' + esc(u) + '">' + clean + '</a>' + trail;
  });
  s = s.replace(/\x00UA(\d+)\x00/g, (_m, n) => linkSpans[Number(n)] || '');
  s = s.replace(/\x00UC(\d+)\x00/g, (_m, n) => codeSpans[Number(n)] || '');
  return s;
}

function _updIndentWidth(line){
  let n = 0;
  for(let k = 0; k < line.length; k++){
    if(line[k] === ' ') n += 1;
    else if(line[k] === '\t') n += 2;
    else break;
  }
  return n;
}

function _updStripIndent(line, count){
  let removed = 0;
  let idx = 0;
  while(idx < line.length && removed < count){
    if(line[idx] === ' '){ removed += 1; idx += 1; }
    else if(line[idx] === '\t'){ removed += 2; idx += 1; }
    else break;
  }
  return line.slice(idx);
}

function _updParseList(lines, startIdx, baseIndent, isOrdered){
  const listRe = isOrdered ? /^([ \t]*)\d+\.\s+(.*)$/ : /^([ \t]*)[-*+]\s+(.*)$/;
  const anyListRe = /^([ \t]*)(?:[-*+]|\d+\.)\s+(.*)$/;
  const items = [];
  let i = startIdx;

  while(i < lines.length){
    const m = lines[i].match(listRe);
    if(!m || _updIndentWidth(m[1]) !== baseIndent) break;

    let lead = m[2];
    const chk = lead.match(/^\[( |x|X)\]\s+(.*)$/);
    let itemHtml = chk
      ? ('<input class="upd-md-chk" type="checkbox" disabled' + (chk[1].toLowerCase() === 'x' ? ' checked' : '') + '> ' + _updMdInline(chk[2]))
      : _updMdInline(lead);
    i += 1;

    while(i < lines.length){
      const cur = lines[i];
      if(!cur.trim()){
        // 若空行后仍是更深缩进的续行/代码块/子列表，则归属当前列表项，否则结束当前列表。
        let peek = i + 1;
        while(peek < lines.length && !lines[peek].trim()) peek += 1;
        if(peek < lines.length && _updIndentWidth(lines[peek]) > baseIndent){
          i = peek;
          continue;
        }
        break;
      }
      const curIndent = _updIndentWidth(cur);
      if(curIndent <= baseIndent) break;

      const fenceM = cur.match(/^[ \t]*```+[ \t]*(\S*)[ \t]*$/);
      if(fenceM){
        const lang = fenceM[1] || '';
        const codeLines = [];
        i += 1;
        while(i < lines.length && !/^[ \t]*```+[ \t]*$/.test(lines[i])){
          codeLines.push(_updStripIndent(lines[i], curIndent));
          i += 1;
        }
        if(i < lines.length) i += 1;
        itemHtml += '<pre class="upd-md-pre"' + (lang ? ' data-lang="' + esc(lang) + '"' : '') +
          '><code>' + esc(codeLines.join('\n')) + '</code></pre>';
        continue;
      }

      const subListM = cur.match(anyListRe);
      if(subListM){
        const subOrdered = /^[ \t]*\d+\.\s+/.test(cur);
        const subRes = _updParseList(lines, i, curIndent, subOrdered);
        itemHtml += subRes.html;
        i = subRes.nextIdx;
        continue;
      }

      itemHtml += '<div class="upd-md-cont">' + _updMdInline(cur.trim()) + '</div>';
      i += 1;
    }

    items.push('<li>' + itemHtml + '</li>');
  }

  const tag = isOrdered ? 'ol' : 'ul';
  return {
    html: '<' + tag + ' class="upd-md-' + tag + '">' + items.join('') + '</' + tag + '>',
    nextIdx: i,
  };
}

function _updRenderMarkdown(src){
  const lines = String(src || '').replace(/\r\n?/g, '\n').split('\n');
  const out = [];
  let i = 0;

  while(i < lines.length){
    const ln = lines[i];
    if(!ln.trim()){ i += 1; continue; }

    const fence = ln.match(/^[ \t]*```+[ \t]*(\S*)[ \t]*$/);
    if(fence){
      const lang = fence[1] || '';
      const baseInd = _updIndentWidth(ln);
      const buf = [];
      i += 1;
      while(i < lines.length && !/^[ \t]*```+[ \t]*$/.test(lines[i])){
        buf.push(_updStripIndent(lines[i], baseInd));
        i += 1;
      }
      if(i < lines.length) i += 1;
      out.push(
        '<pre class="upd-md-pre"' + (lang ? ' data-lang="' + esc(lang) + '"' : '') +
        '><code>' + esc(buf.join('\n')) + '</code></pre>'
      );
      continue;
    }

    const hm = ln.match(/^(#{1,6})\s+(.+?)\s*#*$/);
    if(hm){
      const lv = Math.min(6, hm[1].length);
      out.push('<h' + lv + ' class="upd-md-h upd-md-h' + lv + '">' + _updMdInline(hm[2]) + '</h' + lv + '>');
      i += 1;
      continue;
    }

    if(/^\s*([-*_])(?:\s*\1){2,}\s*$/.test(ln)){
      out.push('<hr class="upd-md-hr">');
      i += 1;
      continue;
    }

    if(/^\s*>\s?/.test(ln)){
      const qLines = [];
      while(i < lines.length && /^\s*>\s?/.test(lines[i])){
        qLines.push(lines[i].replace(/^\s*>\s?/, ''));
        i += 1;
      }
      out.push('<blockquote class="upd-md-q"><p>' + qLines.map(_updMdInline).join('<br>') + '</p></blockquote>');
      continue;
    }

    if(ln.includes('|') && i + 1 < lines.length && /^\s*\|?[\s:-]+\|[\s|:-]*$/.test(lines[i + 1]) && lines[i + 1].includes('-')){
      const splitCells = (row) => row.trim().replace(/^\|/, '').replace(/\|$/, '').split('|').map(c => c.trim());
      const ths = splitCells(ln);
      i += 2;
      const bodyRows = [];
      while(i < lines.length && lines[i].includes('|') && lines[i].trim()){
        bodyRows.push(splitCells(lines[i]));
        i += 1;
      }
      out.push(
        '<div class="upd-md-tw"><table class="upd-md-table"><thead><tr>' +
        ths.map(c => '<th>' + _updMdInline(c) + '</th>').join('') +
        '</tr></thead><tbody>' +
        bodyRows.map(r => '<tr>' + ths.map((_h, ci) => '<td>' + _updMdInline(r[ci] || '') + '</td>').join('') + '</tr>').join('') +
        '</tbody></table></div>'
      );
      continue;
    }

    const ulM = ln.match(/^([ \t]*)[-*+]\s+(.*)$/);
    if(ulM){
      const res = _updParseList(lines, i, _updIndentWidth(ulM[1]), false);
      out.push(res.html);
      i = res.nextIdx;
      continue;
    }

    const olM = ln.match(/^([ \t]*)\d+\.\s+(.*)$/);
    if(olM){
      const res = _updParseList(lines, i, _updIndentWidth(olM[1]), true);
      out.push(res.html);
      i = res.nextIdx;
      continue;
    }

    const pLines = [];
    while(
      i < lines.length &&
      lines[i].trim() &&
      !/^(#{1,6}\s|[ \t]*```|[ \t]*>|[ \t]*[-*+]\s|[ \t]*\d+\.\s|\s*([-*_])(?:\s*\1){2,}\s*$)/.test(lines[i])
    ){
      pLines.push(lines[i]);
      i += 1;
    }
    out.push('<p class="upd-md-p">' + pLines.map(_updMdInline).join('<br>') + '</p>');
  }

  return out.join('');
}

function _updFormatDeviceFallback(data){
  if(data && data.deviceLabel) return data.deviceLabel;
  const rawOs = String((data && data.os) || '').toLowerCase();
  const osMap = { windows: 'Windows', darwin: 'macOS', linux: 'Linux', android: 'Android' };
  const osLabel = osMap[rawOs] || rawOs;
  const arch = String((data && (data.hostArch || data.arch)) || '');
  if(!osLabel && !arch) return '';
  return arch ? (osLabel + ' · ' + arch) : osLabel;
}

function _updClassifyAssetFallback(a){
  if(a && a.kind) return a.kind;
  const low = String((a && a.name) || '').toLowerCase();
  if(/sha256|sha512|checksum|\.md5$/.test(low)) return 'checksum';
  if(/\.(txt|md|asc|sig|json)$/.test(low) || /^(license|copying|notice|readme)/.test(low)) return 'meta';
  return 'package';
}

function _updRenderSourceBar(){
  const modes = [
    { id: 'auto', label: t('upd.src_auto') },
    { id: 'cn', label: t('upd.src_cn') },
    { id: 'github', label: t('upd.src_github') },
    { id: 'custom', label: t('upd.src_custom') },
  ];
  let html = '<div class="upd-src-bar">' +
    '<span class="upd-src-lbl">' + esc(t('upd.source_label')) + '</span>' +
    '<div class="upd-src-tabs" role="tablist">';
  for(const m of modes){
    const on = _updSourceMode === m.id;
    html += '<button class="upd-src-btn' + (on ? ' on' : '') + '" type="button" data-upd-src="' + esc(m.id) + '" aria-selected="' + (on ? 'true' : 'false') + '">' + esc(m.label) + '</button>';
  }
  html += '</div><span class="upd-src-spacer"></span>' +
    '<button class="btn sm" type="button" data-upd-recheck="1">' + esc(t('upd.recheck')) + '</button>';
  if(_updSourceMode === 'custom'){
    html += '<div class="upd-custom-row">' +
      '<input class="upd-custom-inp" id="updCustomMirrorInp" type="url" value="' + esc(_updCustomMirror) + '" placeholder="' + esc(t('upd.custom_ph')) + '">' +
      '<button class="btn sm primary" type="button" data-upd-apply-custom="1">' + esc(t('upd.apply_recheck')) + '</button>' +
      '</div>';
  }
  html += '</div>';
  return html;
}

function _updRenderAssetRow(a, emphasizeRec){
  const rec = !!(emphasizeRec && a.recommended);
  const sz = _updFormatSize(a.size);
  const browserUrl = a.browserUrl || a.downloadUrl || a.githubUrl || '';
  return '<div class="upd-asset' + (rec ? ' is-rec' : '') + '">' +
    '<span class="upd-asset-name">' + esc(a.name) + '</span>' +
    (rec ? '<span class="upd-rec-tag">' + esc(t('upd.rec')) + '</span>' : '') +
    (sz ? '<span class="upd-asset-size">' + esc(sz) + '</span>' : '') +
    '<div class="upd-asset-acts">' +
    '<button class="btn sm' + (rec ? ' primary' : '') + '" type="button" data-upd-inapp-dl="' + esc(a.name) + '">' + esc(t('upd.download')) + '</button>' +
    '<button class="btn sm" type="button" data-upd-dl="' + esc(browserUrl) + '">' + esc(t('upd.browser_dl')) + '</button>' +
    '<button class="btn sm" type="button" data-upd-copy="' + esc(browserUrl) + '">' + esc(t('upd.copy_link')) + '</button>' +
    '</div></div>';
}

function _updRenderDownloadPanel(st){
  if(!st || !st.state || st.state === 'idle') return '';
  const active = st.state === 'starting' || st.state === 'downloading' || st.state === 'verifying';
  const isDone = st.state === 'done';
  const isErr = st.state === 'error';
  let pct = 0;
  if(isDone){
    pct = 100;
  } else if(st.bytesTotal > 0 && st.bytesDone > 0){
    pct = Math.min(99, Math.max(1, Math.round((st.bytesDone * 100) / st.bytesTotal)));
  }

  let msg = '';
  if(st.state === 'starting'){
    msg = t('upd.dl_starting');
  } else if(st.state === 'downloading'){
    if(st.bytesTotal > 0){
      msg = t('upd.dl_downloading', {
        pct: String(pct),
        done: _updFormatSize(st.bytesDone) || '0 B',
        total: _updFormatSize(st.bytesTotal),
        speed: _updFormatSpeed(st.speedBps),
      });
    } else {
      msg = t('upd.dl_downloading_nosize', {
        done: _updFormatSize(st.bytesDone) || '0 B',
        speed: _updFormatSpeed(st.speedBps),
      });
    }
  } else if(st.state === 'verifying'){
    msg = t('upd.dl_verifying');
  } else if(isDone){
    msg = st.reused ? t('upd.dl_reused') : t('upd.dl_done');
  } else if(st.state === 'cancelled'){
    msg = t('upd.dl_cancelled');
  } else if(isErr){
    msg = t('upd.dl_fail', { msg: st.error || t('upd.net_err') });
  }

  const attemptText = (active && st.totalAttempts > 0 && st.currentSource)
    ? t('upd.attempt_info', {
        cur: String(st.attempt || 1),
        total: String(st.totalAttempts),
        src: _updSourceDisplayName(st.currentSource),
      })
    : '';

  let html = '<div class="upd-dl-box' + (isDone ? ' is-done' : (isErr ? ' is-err' : '')) + '">';
  html += '<div class="upd-dl-head">' +
    '<span class="upd-dl-name">' + esc(st.assetName || '') + '</span>' +
    (st.verified ? '<span class="upd-dl-tag is-ok">' + esc(t('upd.sha_verified')) + '</span>' : (attemptText ? '<span class="upd-dl-tag">' + esc(attemptText) + '</span>' : '')) +
    '</div>';
  if(active || isDone){
    html += '<progress class="upd-dl-prog" max="100" value="' + pct + '"></progress>';
  }
  html += '<div class="upd-dl-meta"><span>' + esc(msg) + '</span></div>';
  if(isDone && st.filePath){
    html += '<div class="upd-dl-path">' + esc(st.filePath) + '</div>';
  }
  html += '<div class="upd-dl-foot">';
  if(active){
    html += '<button class="btn sm" type="button" data-upd-cancel-dl="1">' + esc(t('upd.dl_cancel')) + '</button>';
  }
  if(isDone && st.filePath && _updNativeReveal){
    html += '<button class="btn sm primary" type="button" data-upd-reveal="' + esc(st.filePath) + '">' + esc(t('upd.open_folder')) + '</button>';
  }
  if(isErr && st.officialUrl){
    html += '<button class="btn sm primary" type="button" data-upd-dl="' + esc(st.officialUrl) + '">' + esc(t('upd.open_official')) + '</button>';
  }
  html += '</div></div>';
  return html;
}

function _updUpdateDownloadPanelDOM(st){
  _updLastDlState = st || null;
  const host = document.getElementById('updDlHost');
  if(!host) return;
  host.innerHTML = _updRenderDownloadPanel(st);
}

function _updStopDownloadPoll(){
  if(_updDlPollTimer){
    clearInterval(_updDlPollTimer);
    _updDlPollTimer = null;
  }
}

function _updStartDownloadPoll(){
  _updStopDownloadPoll();
  _updDlPollTimer = setInterval(async () => {
    const dlg = document.getElementById('updDlg');
    if(!dlg || !dlg.classList.contains('show')){
      _updStopDownloadPoll();
      return;
    }
    try{
      const r = await fetch(CORE + '/api/update/download/status', { cache: 'no-store' });
      const st = await r.json().catch(() => null);
      if(!st) return;
      _updUpdateDownloadPanelDOM(st);
      if(st.state !== 'starting' && st.state !== 'downloading' && st.state !== 'verifying'){
        _updStopDownloadPoll();
      }
    }catch(_){
      _updStopDownloadPoll();
    }
  }, 250);
}

async function _updSaveSourceAndRecheck(mode, customMirror){
  try{
    const r = await fetch(CORE + '/api/update/config', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ source: mode, customMirror: customMirror || '' }),
    });
    const j = await r.json().catch(() => ({}));
    if(!r.ok || !j.ok){
      toast(t('upd.save_src_fail', { msg: (j && j.error) || ('HTTP ' + r.status) }));
      return;
    }
    _updSourceMode = j.source || mode;
    _updCustomMirror = j.customMirror || '';
    await _runUpdateCheckRequest();
  }catch(e){
    toast(t('upd.save_src_fail', { msg: (e && e.message) || String(e) }));
  }
}

async function _updStartInAppDownload(assetName){
  if(!assetName) return;
  try{
    const r = await fetch(CORE + '/api/update/download/start', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        name: assetName,
        source: _updSourceMode,
        customMirror: _updCustomMirror,
      }),
    });
    const st = await r.json().catch(() => null);
    if(!st){
      toast(t('upd.dl_fail', { msg: t('upd.invalid_resp') }));
      return;
    }
    if(r.status === 409){
      toast(st.error || t('upd.dl_fail', { msg: 'HTTP 409' }));
      _updStartDownloadPoll();
      return;
    }
    _updUpdateDownloadPanelDOM(st);
    if(st.state === 'starting' || st.state === 'downloading' || st.state === 'verifying'){
      _updStartDownloadPoll();
    }
  }catch(e){
    toast(t('upd.dl_fail', { msg: (e && e.message) || String(e) }));
  }
}

async function _updCancelInAppDownload(){
  try{
    const r = await fetch(CORE + '/api/update/download/cancel', { method: 'POST' });
    const st = await r.json().catch(() => null);
    _updStopDownloadPoll();
    if(st) _updUpdateDownloadPanelDOM(st);
  }catch(_){
    _updStopDownloadPoll();
  }
}

async function _updRevealDownloadedFile(filePath){
  if(!filePath) return;
  try{
    const r = await fetch(CORE + '/api/reveal', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path: filePath }),
    });
    const j = await r.json().catch(() => ({}));
    if(!r.ok || !j.ok){
      toast((j && j.error) || filePath);
    }
  }catch(_){
    toast(filePath);
  }
}

function closeUpdateCheckDialog(){
  _updStopDownloadPoll();
  const dlg = document.getElementById('updDlg');
  const ovl = document.getElementById('updOverlay');
  if(dlg) dlg.classList.remove('show');
  if(ovl) ovl.classList.remove('show');
}

function _bindUpdateCheckDialog(){
  if(_updBound) return;
  _updBound = true;
  const ovl = document.getElementById('updOverlay');
  const closeBtn = document.getElementById('updClose');
  const openBtn = document.getElementById('updOpenReleases');
  const openCnBtn = document.getElementById('updOpenCnReleases');
  const body = document.getElementById('updBody');
  if(ovl) ovl.addEventListener('click', closeUpdateCheckDialog);
  if(closeBtn) closeBtn.addEventListener('click', closeUpdateCheckDialog);
  if(openBtn) openBtn.addEventListener('click', () => openExternalHelpUrl(_updReleasesUrl));
  if(openCnBtn) openCnBtn.addEventListener('click', () => { if(_updCnReleasesUrl) openExternalHelpUrl(_updCnReleasesUrl); });
  if(body){
    body.addEventListener('keydown', (e) => {
      if(e.key !== 'Enter') return;
      const inp = e.target && e.target.id === 'updCustomMirrorInp' ? e.target : null;
      if(!inp) return;
      e.preventDefault();
      _updSaveSourceAndRecheck('custom', String(inp.value || '').trim());
    });
    body.addEventListener('click', (e) => {
      const srcBtn = e.target && e.target.closest ? e.target.closest('[data-upd-src]') : null;
      if(srcBtn){
        const nextMode = srcBtn.getAttribute('data-upd-src') || 'auto';
        _updSourceMode = nextMode;
        if(nextMode === 'custom'){
          if(_lastUpdateResultData){
            _renderUpdateResult(_lastUpdateResultData);
          } else {
            const inp = document.getElementById('updCustomMirrorInp');
            if(!inp) _renderUpdateLoading();
          }
          const inp = document.getElementById('updCustomMirrorInp');
          if(inp) inp.focus();
          return;
        }
        _updSaveSourceAndRecheck(nextMode, _updCustomMirror);
        return;
      }
      const applyBtn = e.target && e.target.closest ? e.target.closest('[data-upd-apply-custom]') : null;
      if(applyBtn){
        const inp = document.getElementById('updCustomMirrorInp');
        const val = inp ? String(inp.value || '').trim() : _updCustomMirror;
        _updSaveSourceAndRecheck('custom', val);
        return;
      }
      const recheckBtn = e.target && e.target.closest ? e.target.closest('[data-upd-recheck]') : null;
      if(recheckBtn){
        _runUpdateCheckRequest();
        return;
      }
      const inappBtn = e.target && e.target.closest ? e.target.closest('[data-upd-inapp-dl]') : null;
      if(inappBtn){
        const name = inappBtn.getAttribute('data-upd-inapp-dl') || '';
        if(name) _updStartInAppDownload(name);
        return;
      }
      const cancelBtn = e.target && e.target.closest ? e.target.closest('[data-upd-cancel-dl]') : null;
      if(cancelBtn){
        _updCancelInAppDownload();
        return;
      }
      const revealBtn = e.target && e.target.closest ? e.target.closest('[data-upd-reveal]') : null;
      if(revealBtn){
        const fp = revealBtn.getAttribute('data-upd-reveal') || '';
        if(fp) _updRevealDownloadedFile(fp);
        return;
      }
      const copyBtn = e.target && e.target.closest ? e.target.closest('[data-upd-copy]') : null;
      if(copyBtn){
        const url = copyBtn.getAttribute('data-upd-copy') || '';
        if(url && typeof copyText === 'function'){
          copyText(url, t('upd.copied_link'));
        }
        return;
      }
      const link = e.target && e.target.closest ? e.target.closest('a[data-upd-link]') : null;
      if(link){
        e.preventDefault();
        const href = link.getAttribute('data-upd-link') || '';
        if(href) openExternalHelpUrl(href);
        return;
      }
      const btn = e.target && e.target.closest ? e.target.closest('[data-upd-dl]') : null;
      if(!btn) return;
      const dl = btn.getAttribute('data-upd-dl') || '';
      if(dl) openExternalHelpUrl(dl);
    });
  }
  if(window.LAYER && LAYER.regEsc){
    LAYER.regEsc({
      id: 'updDlg',
      priority: 92,
      isOpen: () => {
        const d = document.getElementById('updDlg');
        return !!(d && d.classList.contains('show'));
      },
      onEscape: closeUpdateCheckDialog,
    });
  }
}

let _lastUpdateResultData = null;

function _updSyncFooterPrimary(isUpToDate){
  const dlg = document.getElementById('updDlg');
  const closeBtn = document.getElementById('updClose');
  const openBtn = document.getElementById('updOpenReleases');
  if(dlg) dlg.classList.toggle('is-uptodate', !!isUpToDate);
  if(closeBtn) closeBtn.classList.toggle('primary', !!isUpToDate);
  if(openBtn) openBtn.classList.toggle('primary', !isUpToDate);
}

function _renderUpdateLoading(){
  const body = document.getElementById('updBody');
  if(!body) return;
  _updSyncFooterPrimary(false);
  const curVer = esc(window.QING_VERSION || 'dev');
  body.innerHTML =
    _updRenderSourceBar() +
    '<div class="upd-status">' + esc(t('upd.checking')) + '</div>' +
    '<div class="upd-ver-row"><span class="upd-ver-item">' + esc(t('upd.cur_ver_label')) + ' <code>' + curVer + '</code></span></div>' +
    '<div id="updDlHost">' + _updRenderDownloadPanel(_updLastDlState) + '</div>';
}

function _renderUpdateResult(data){
  _lastUpdateResultData = data || null;
  const body = document.getElementById('updBody');
  const openBtn = document.getElementById('updOpenReleases');
  const openCnBtn = document.getElementById('updOpenCnReleases');
  if(!body) return;
  // 仅在非编辑 custom 态下同步后端返回的 sourceMode，避免点击「自定义」后立即跳回原选项。
  if(data && data.sourceMode && _updSourceMode !== 'custom') _updSourceMode = data.sourceMode;
  if(data && typeof data.customMirror === 'string' && _updSourceMode !== 'custom') _updCustomMirror = data.customMirror;
  if(data && typeof data.nativeReveal === 'boolean') _updNativeReveal = data.nativeReveal;
  const isUpToDate = !!(data && data.ok && !data.hasUpdate && !data.currentIsDev);
  _updSyncFooterPrimary(isUpToDate);
  _updReleasesUrl = (data && (data.htmlUrl || data.releasesUrl)) || window.__qingReleasesUrl || (QING_GH_BASE + '/releases');
  _updCnReleasesUrl = (data && data.cnReleasesUrl) ? String(data.cnReleasesUrl).trim() : '';
  if(openBtn) openBtn.textContent = (data && data.ok && data.hasUpdate) ? t('upd.open_release') : t('upd.open_releases');
  if(openCnBtn) openCnBtn.hidden = !_updCnReleasesUrl;

  const curVer = esc((data && data.currentVersion) || window.QING_VERSION || 'dev');
  const devLabel = _updFormatDeviceFallback(data);
  const proxyLabel = data && data.proxyMode === 'upstream'
    ? t('upd.via_upstream')
    : (data && data.proxyMode === 'system'
      ? t('upd.via_sysproxy')
      : (data && data.usedUpstreamProxy ? t('upd.via_upstream') : t('upd.via_direct')));

  if(!data || !data.ok){
    const errMsg = esc((data && data.error) || t('upd.check_fail'));
    body.innerHTML =
      _updRenderSourceBar() +
      '<div class="upd-status is-err">' + errMsg + '</div>' +
      '<div class="upd-ver-row">' +
      '<span class="upd-ver-item">' + esc(t('upd.cur_ver_label')) + ' <code>' + curVer + '</code></span>' +
      (devLabel ? '<span class="upd-ver-item">' + esc(t('upd.cur_dev_label')) + ' <code>' + esc(devLabel) + '</code></span>' : '') +
      '<span class="upd-ver-item">' + esc(proxyLabel) + '</span>' +
      '</div>' +
      '<div id="updDlHost">' + _updRenderDownloadPanel(_updLastDlState) + '</div>';
    return;
  }

  const latestVer = esc(data.latestVersion || '-');
  let statusCls = 'is-ok';
  let statusText = t('upd.up_to_date');
  if(data.hasUpdate){
    statusCls = 'is-new';
    statusText = t('upd.found_new', { ver: latestVer });
  } else if(data.currentIsDev){
    statusCls = 'is-new';
    statusText = t('upd.dev_build', { ver: latestVer });
  }

  const hitLabel = data.hitSource ? t('upd.hit_source', { src: _updSourceDisplayName(data.hitSource) }) : '';
  let html = _updRenderSourceBar();
  html += '<div class="upd-status ' + statusCls + '">' + statusText + '</div>';
  html += '<div class="upd-ver-row">' +
    '<span class="upd-ver-item">' + esc(t('upd.cur_ver_label')) + ' <code>' + curVer + '</code></span>' +
    '<span class="upd-ver-item">' + esc(t('upd.latest_ver_label')) + ' <code>' + latestVer + '</code></span>' +
    (devLabel ? '<span class="upd-ver-item">' + esc(t('upd.cur_dev_label')) + ' <code>' + esc(devLabel) + '</code></span>' : '') +
    (hitLabel ? '<span class="upd-ver-item">' + esc(hitLabel) + '</span>' : '') +
    '<span class="upd-ver-item">' + esc(proxyLabel) + '</span>' +
    '</div>';

  html += '<div id="updDlHost">' + _updRenderDownloadPanel(_updLastDlState) + '</div>';

  const assets = Array.isArray(data.assets) ? data.assets : [];
  const pkgs = [];
  const checksums = [];
  for(const a of assets){
    const kind = _updClassifyAssetFallback(a);
    if(kind === 'checksum') checksums.push(a);
    else if(kind === 'package') pkgs.push(a);
  }
  const recPkgs = pkgs.filter(a => !!a.recommended);
  const otherPkgs = pkgs.filter(a => !a.recommended);

  const renderChecksumsHtml = () => {
    if(!checksums.length) return '';
    let out = '<div class="upd-checksum-row"><span class="upd-checksum-lbl">' + esc(t('upd.checksum_label')) + '</span>';
    for(const c of checksums){
      const sz = _updFormatSize(c.size);
      const cUrl = c.browserUrl || c.downloadUrl || '';
      out += '<button class="upd-checksum-btn" type="button" data-upd-dl="' + esc(cUrl) + '">' +
        esc(c.name) + (sz ? '（' + esc(sz) + '）' : '') + '</button>';
    }
    out += '</div>';
    return out;
  };

  if(isUpToDate){
    // 已是最新版本：默认收敛为确认态，把更新说明与安装包放入可展开抽屉，不主动引导下载更新。
    if(data.notes){
      html += '<details class="upd-other upd-fold"><summary class="upd-other-sum">' +
        esc(t('upd.view_cur_notes')) + '</summary><div class="upd-notes">' +
        _updRenderMarkdown(data.notes) + '</div></details>';
    }
    if(pkgs.length || checksums.length){
      const ordered = recPkgs.concat(otherPkgs);
      html += '<details class="upd-other upd-fold"><summary class="upd-other-sum">' +
        esc(t('upd.view_cur_pkgs', { n: pkgs.length })) + '</summary>';
      if(ordered.length){
        html += '<div class="upd-assets">';
        for(const a of ordered) html += _updRenderAssetRow(a, false);
        html += '</div>';
      }
      html += renderChecksumsHtml();
      html += '</details>';
    }
  } else {
    if(data.notes){
      html += '<div class="upd-notes-lbl">' + esc(t('upd.notes_label')) + '</div><div class="upd-notes">' + _updRenderMarkdown(data.notes) + '</div>';
    }
    if(recPkgs.length){
      html += '<div class="upd-notes-lbl">' + esc(t('upd.rec_dl_label')) + '</div><div class="upd-assets">';
      for(const a of recPkgs) html += _updRenderAssetRow(a, true);
      html += '</div>';
      if(otherPkgs.length){
        html += '<details class="upd-other"><summary class="upd-other-sum">' + esc(t('upd.other_pkgs', { n: otherPkgs.length })) + '</summary><div class="upd-assets">';
        for(const a of otherPkgs) html += _updRenderAssetRow(a, false);
        html += '</div></details>';
      }
    } else if(pkgs.length){
      html += '<div class="upd-notes-lbl">' + esc(t('upd.all_pkgs_label')) + '</div><div class="upd-assets">';
      for(const a of pkgs) html += _updRenderAssetRow(a, false);
      html += '</div>';
    }
    html += renderChecksumsHtml();
  }
  body.innerHTML = html;
}

async function _runUpdateCheckRequest(){
  _renderUpdateLoading();
  try{
    const r = await fetch(CORE + '/api/update/check', { cache: 'no-store' });
    const j = await r.json().catch(() => null);
    if(!j) throw new Error(t('upd.invalid_resp'));
    _renderUpdateResult(j);
  }catch(e){
    _renderUpdateResult({
      ok: false,
      currentVersion: window.QING_VERSION || 'dev',
      releasesUrl: _updReleasesUrl,
      sourceMode: _updSourceMode,
      customMirror: _updCustomMirror,
      error: t('upd.check_fail_msg', { msg: (e && e.message ? e.message : String(e || t('upd.net_err'))) }),
    });
  }
}

async function openUpdateCheckDialog(){
  _bindUpdateCheckDialog();
  const dlg = document.getElementById('updDlg');
  const ovl = document.getElementById('updOverlay');
  const body = document.getElementById('updBody');
  if(!dlg || !body){
    openExternalHelpUrl(window.__qingReleasesUrl || (QING_GH_BASE + '/releases'));
    return;
  }
  _updReleasesUrl = window.__qingReleasesUrl || (QING_GH_BASE + '/releases');
  if(ovl) ovl.classList.add('show');
  dlg.classList.add('show');

  try{
    const [cfgRes, dlRes] = await Promise.all([
      fetch(CORE + '/api/update/config', { cache: 'no-store' }).then(r => r.json()).catch(() => null),
      fetch(CORE + '/api/update/download/status', { cache: 'no-store' }).then(r => r.json()).catch(() => null),
    ]);
    if(cfgRes && cfgRes.ok){
      _updSourceMode = cfgRes.source || 'auto';
      _updCustomMirror = cfgRes.customMirror || '';
    }
    if(dlRes && dlRes.ok){
      _updLastDlState = dlRes;
      if(dlRes.state === 'starting' || dlRes.state === 'downloading' || dlRes.state === 'verifying'){
        _updStartDownloadPoll();
      }
    }
  }catch(_){}

  await _runUpdateCheckRequest();
}

window.refreshUpdateDialogLocale = function(){
  const dlg = document.getElementById('updDlg');
  if(dlg && dlg.classList.contains('show') && _lastUpdateResultData){
    _renderUpdateResult(_lastUpdateResultData);
  }
};
