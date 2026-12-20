// ==================== Hosts 管理（/hostswin 及页内视图）====================
// 复用 THDEV 设备多选器、QLIST 列表共享层、QSEARCH、LAYER、QSAVE、openConfirm 与 #rcTip。
(function(){
  if(typeof HOSTS_WIN_PAGE !== 'undefined' && HOSTS_WIN_PAGE && document.body){
    document.body.classList.add('hostswin');
  }

  const hostsState = {
    enabled: false,
    deviceScope: 'all', // 'all' | 'whitelist' | 'blacklist'
    deviceIds: [],
    profiles: [],
    loaded: false,
    search: '',
    selId: '',
    // 编辑弹窗态
    dlgId: '', // 空字符串表示新建
    dlgBase: '',
    dlgSaving: false,
    // 全局设备浮层草稿态
    devPopScope: 'all',
    devPopIds: [],
    devPopSaving: false,
    // 窗口初始化与事件防重
    bound: false,
    inited: false,
    pollTimer: 0,
  };

  function isHostsVisible(){
    return typeof HOSTS_WIN_PAGE !== 'undefined' && HOSTS_WIN_PAGE;
  }

  function normGlobalScope(s){
    return (s === 'whitelist' || s === 'blacklist') ? s : 'all';
  }

  function normProfileScope(s){
    return (s === 'all' || s === 'whitelist' || s === 'blacklist') ? s : 'inherit';
  }

  function newHostsId(){
    return 'hs' + Date.now().toString(36) + Math.random().toString(36).slice(2, 7);
  }

  function normalizeProfile(p){
    const o = p && typeof p === 'object' ? p : {};
    const scope = normProfileScope(o.deviceScope);
    const ids = (scope === 'whitelist' || scope === 'blacklist') && Array.isArray(o.deviceIds)
      ? o.deviceIds.filter(Boolean)
      : [];
    return {
      id: String(o.id || newHostsId()),
      name: String(o.name || ''),
      enabled: !!o.enabled,
      deviceScope: scope,
      deviceIds: ids,
      rules: typeof o.rules === 'string' ? o.rules : '',
      updatedAt: ((v) => {
        if(typeof v === 'number') return (Number.isFinite(v) && v > 0 && v <= Number.MAX_SAFE_INTEGER) ? Math.trunc(v) : 0;
        if(typeof v === 'string'){
          const s = v.trim();
          if(!s) return 0;
          const n = Number(s);
          if(Number.isFinite(n) && n > 0 && n <= Number.MAX_SAFE_INTEGER) return Math.trunc(n);
          const t = Date.parse(s);
          return (Number.isFinite(t) && t > 0 && t <= Number.MAX_SAFE_INTEGER) ? Math.trunc(t) : 0;
        }
        return 0;
      })(o.updatedAt),
    };
  }

  function applyConfigPayload(j){
    if(!j || typeof j !== 'object') return;
    hostsState.enabled = !!j.enabled;
    hostsState.deviceScope = normGlobalScope(j.deviceScope);
    hostsState.deviceIds = (hostsState.deviceScope === 'all')
      ? []
      : (Array.isArray(j.deviceIds) ? j.deviceIds.filter(Boolean) : []);
    hostsState.profiles = Array.isArray(j.profiles) ? j.profiles.map(normalizeProfile) : [];
    hostsState.loaded = true;
  }

  function buildConfigPayload(){
    const gScope = normGlobalScope(hostsState.deviceScope);
    return {
      enabled: !!hostsState.enabled,
      deviceScope: gScope,
      deviceIds: gScope === 'all' ? [] : (hostsState.deviceIds || []).slice(),
      profiles: (hostsState.profiles || []).map(p => {
        const sc = normProfileScope(p.deviceScope);
        return {
          id: p.id || newHostsId(),
          name: String(p.name || '').trim() || QI18N.t('ho.unnamed_profile'),
          enabled: !!p.enabled,
          deviceScope: sc,
          deviceIds: (sc === 'whitelist' || sc === 'blacklist') ? (p.deviceIds || []).slice() : [],
          rules: typeof p.rules === 'string' ? p.rules : '',
          updatedAt: ((v) => {
            if(typeof v === 'number') return (Number.isFinite(v) && v > 0 && v <= Number.MAX_SAFE_INTEGER) ? Math.trunc(v) : 0;
            if(typeof v === 'string'){
              const s = v.trim();
              if(!s) return 0;
              const n = Number(s);
              if(Number.isFinite(n) && n > 0 && n <= Number.MAX_SAFE_INTEGER) return Math.trunc(n);
              const t = Date.parse(s);
              return (Number.isFinite(t) && t > 0 && t <= Number.MAX_SAFE_INTEGER) ? Math.trunc(t) : 0;
            }
            return 0;
          })(p.updatedAt),
        };
      }),
    };
  }

  // 解析非注释有效 hosts 映射行数：每行去掉 # 注释后，形如 "IP 域名1 [域名2...]"（支持 IPv4/IPv6、*.通配符、可选 :端口）
  function countValidHostLines(text){
    if(!text) return 0;
    const lines = String(text).split(/\r?\n/);
    let count = 0;
    for(let i = 0; i < lines.length; i++){
      let line = lines[i];
      const hash = line.indexOf('#');
      if(hash >= 0) line = line.slice(0, hash);
      line = line.trim();
      if(!line) continue;
      const parts = line.split(/\s+/).filter(Boolean);
      if(parts.length < 2) continue;
      const ip = parts[0];
      // 基础 IPv4 / IPv6 形态判定（允许 IPv4:port / [IPv6]:port）
      const ipv4Ok = /^\d{1,3}(?:\.\d{1,3}){3}(?::\d{1,5})?$/.test(ip);
      const ipv6Ok = /^\[?[0-9a-fA-F:]+\]?(?::\d{1,5})?$/.test(ip) && ip.indexOf(':') >= 0;
      if(ipv4Ok || ipv6Ok) count++;
    }
    return count;
  }

  function deviceNamesTip(ids){
    if(!ids || !ids.length) return '';
    if(window.THDEV && typeof THDEV.names === 'function') return THDEV.names(ids);
    return ids.join('、');
  }

  function globalScopeSummary(scope, ids){
    const sc = normGlobalScope(scope);
    const n = (ids || []).length;
    if(sc === 'whitelist') return QI18N.t('ho.scope_whitelist_n', { n });
    if(sc === 'blacklist') return QI18N.t('ho.scope_blacklist_n', { n });
    return QI18N.t('ho.scope_all');
  }

  function profileDevCell(p){
    const sc = normProfileScope(p && p.deviceScope);
    const ids = (p && Array.isArray(p.deviceIds)) ? p.deviceIds : [];
    if(sc === 'all') return { text: QI18N.t('ho.scope_all'), tip: '' };
    if(sc === 'whitelist'){
      const names = deviceNamesTip(ids);
      return { text: QI18N.t('ho.wl_short', { n: ids.length }), tip: names ? QI18N.t('ho.wl_tip', { names }) : '' };
    }
    if(sc === 'blacklist'){
      const names = deviceNamesTip(ids);
      return { text: QI18N.t('ho.bl_short', { n: ids.length }), tip: names ? QI18N.t('ho.bl_tip', { names }) : '' };
    }
    // 跟随全局
    const gSc = normGlobalScope(hostsState.deviceScope);
    const gIds = hostsState.deviceIds || [];
    if(gSc === 'whitelist'){
      const names = deviceNamesTip(gIds);
      return {
        text: QI18N.t('ho.follow_global'),
        tip: names ? QI18N.t('ho.follow_global_wl_names', { n: gIds.length, names }) : QI18N.t('ho.follow_global_wl', { n: gIds.length }),
      };
    }
    if(gSc === 'blacklist'){
      const names = deviceNamesTip(gIds);
      return {
        text: QI18N.t('ho.follow_global'),
        tip: names ? QI18N.t('ho.follow_global_bl_names', { n: gIds.length, names }) : QI18N.t('ho.follow_global_bl', { n: gIds.length }),
      };
    }
    return { text: QI18N.t('ho.follow_global'), tip: '' };
  }

  // ---- API 通信 ----
  async function hostsFetch(){
    try{
      const r = await coreFetch('/api/hosts', { cache: 'no-store' });
      if(!r.ok) return false;
      const j = await r.json();
      applyConfigPayload(j);
      return true;
    }catch(e){
      return false;
    }
  }

  async function hostsPut(payload){
    const body = payload || buildConfigPayload();
    try{
      const r = await coreFetch('/api/hosts', {
        method: 'PUT',
        body: JSON.stringify(body),
      });
      let raw = '';
      try{ raw = await r.text(); }catch(e){}
      let j = null;
      if(raw){ try{ j = JSON.parse(raw); }catch(e){} }
      if(r.ok){
        if(j && typeof j === 'object') applyConfigPayload(j);
        if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
        return { ok: true, msg: '' };
      }
      const msg = (j && (j.error || j.message)) || String(raw || '').trim().slice(0, 200) || ('HTTP ' + r.status);
      return { ok: false, msg };
    }catch(e){
      return { ok: false, msg: (typeof coreErrText === 'function' ? coreErrText(e) : String(e || QI18N.t('ho.net_err'))) };
    }
  }

  // ---- 设备自动刷新控制（浮层或弹窗设备选择区可见时每 5s 静默同步）----
  function hostsDevPickerVisible(){
    if(!isHostsVisible()) return false;
    const pop = document.getElementById('hostsDevPop');
    if(pop && pop.classList.contains('on')) return true;
    const dlg = document.getElementById('hostsDlg');
    const box = document.getElementById('hostsDlgDevBox');
    if(dlg && dlg.classList.contains('show') && box && !box.hidden) return true;
    return false;
  }

  function hostsStopDevPoll(){
    if(hostsState.pollTimer){
      clearInterval(hostsState.pollTimer);
      hostsState.pollTimer = 0;
    }
  }

  function hostsSyncDevPoll(){
    if(!hostsDevPickerVisible()){
      hostsStopDevPoll();
      return;
    }
    if(hostsState.pollTimer) return;
    hostsState.pollTimer = setInterval(() => {
      if(document.hidden || window.__qingWinHidden) return;
      if(!hostsDevPickerVisible()){ hostsStopDevPoll(); return; }
      if(window.THDEV && typeof THDEV.sync === 'function') THDEV.sync({ silent: true });
    }, 5000);
  }

  // ---- 顶栏全局设备按钮与浮层 ----
  function hostsSyncDevBtn(){
    const btn = document.getElementById('hostsDevBtn');
    if(!btn) return;
    const txt = globalScopeSummary(hostsState.deviceScope, hostsState.deviceIds);
    const lbl = document.getElementById('hostsDevBtnText');
    if(lbl) lbl.textContent = txt;
    else btn.textContent = txt;
    if(hostsState.deviceScope === 'whitelist' || hostsState.deviceScope === 'blacklist'){
      const names = deviceNamesTip(hostsState.deviceIds);
      const prefix = QI18N.t(hostsState.deviceScope === 'whitelist' ? 'ho.global_wl_prefix' : 'ho.global_bl_prefix');
      if(names) btn.setAttribute('data-tip', prefix + names);
      else btn.removeAttribute('data-tip');
    }else{
      btn.removeAttribute('data-tip');
    }
  }

  function hostsDevPopScopeDesc(scope){
    if(scope === 'whitelist') return QI18N.t('ho.scope_desc_wl');
    if(scope === 'blacklist') return QI18N.t('ho.scope_desc_bl');
    return QI18N.t('ho.scope_desc_all');
  }

  function hostsDevPopReadIds(){
    const box = document.getElementById('hostsDevBox');
    if(box && box._thdev && window.THDEV){
      const st = THDEV.getState(box);
      return Array.isArray(st.ids) ? st.ids.slice() : [];
    }
    return (hostsState.devPopIds || []).slice();
  }

  function hostsDevPopSetScope(scope, ids, animate){
    const sc = normGlobalScope(scope);
    hostsState.devPopScope = sc;
    if(Array.isArray(ids)) hostsState.devPopIds = ids.slice();
    const seg = document.getElementById('hostsDevSeg');
    if(seg){
      seg.querySelectorAll('.qseg-btn').forEach(b => {
        b.classList.toggle('on', b.getAttribute('data-hscope') === sc);
      });
      if(typeof syncTabIndicator === 'function'){
        syncTabIndicator(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-hscope', animate: !!animate });
      }
    }
    const desc = document.getElementById('hostsDevPopDesc');
    if(desc) desc.textContent = hostsDevPopScopeDesc(sc);

    const box = document.getElementById('hostsDevBox');
    const needPicker = sc === 'whitelist' || sc === 'blacklist';
    if(box){
      box.hidden = !needPicker;
      if(needPicker && window.THDEV){
        THDEV.mount(box, {
          hideAll: true,
          minOne: true,
          onChange: (_s, nextIds) => {
            hostsState.devPopIds = nextIds.slice();
          },
        });
        const lbl = box.querySelector('.thdev-all-lbl');
        if(lbl) lbl.textContent = QI18N.t(sc === 'whitelist' ? 'ho.pick_wl_lbl' : 'ho.pick_bl_lbl');
        THDEV.setState(box, 'selected', hostsState.devPopIds);
      }
    }
    hostsSyncDevPoll();
  }

  function hostsOpenDevPop(){
    const pop = document.getElementById('hostsDevPop');
    const btn = document.getElementById('hostsDevBtn');
    if(!pop || !btn) return;
    hostsState.devPopScope = normGlobalScope(hostsState.deviceScope);
    hostsState.devPopIds = (hostsState.deviceIds || []).slice();
    hostsDevPopSetScope(hostsState.devPopScope, hostsState.devPopIds, false);
    pop.classList.add('on');
    btn.classList.add('on');
    btn.setAttribute('aria-expanded', 'true');
    if(window.LAYER && LAYER.sync) LAYER.sync();
    // 打开后下一帧补齐滑块位置
    requestAnimationFrame(() => {
      const seg = document.getElementById('hostsDevSeg');
      if(seg && typeof syncTabIndicator === 'function'){
        syncTabIndicator(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-hscope', animate: false });
      }
    });
    hostsSyncDevPoll();
    if(window.THDEV && typeof THDEV.sync === 'function'){
      THDEV.sync({ silent: true }).then(() => {
        if(isHostsVisible()) hostsRender();
      });
    }
  }

  function hostsCloseDevPop(){
    const pop = document.getElementById('hostsDevPop');
    const btn = document.getElementById('hostsDevBtn');
    if(!pop) return;
    pop.classList.remove('on');
    if(btn){
      btn.classList.remove('on');
      btn.setAttribute('aria-expanded', 'false');
    }
    if(window.LAYER && LAYER.sync) LAYER.sync();
    hostsSyncDevPoll();
  }

  async function hostsSaveDevPop(){
    if(hostsState.devPopSaving) return;
    const sc = normGlobalScope(hostsState.devPopScope);
    const ids = (sc === 'whitelist' || sc === 'blacklist') ? hostsDevPopReadIds() : [];
    if((sc === 'whitelist' || sc === 'blacklist') && ids.length === 0){
      toast(QI18N.t('ho.err_pick_one_dev'));
      return;
    }
    hostsState.devPopSaving = true;
    const saveBtn = document.getElementById('hostsDevSave');
    if(saveBtn) saveBtn.disabled = true;
    const prevScope = hostsState.deviceScope;
    const prevIds = hostsState.deviceIds.slice();
    try{
      if(!(await hostsFetch())){
        toast(QI18N.t('ho.read_latest_fail'));
        return;
      }
      hostsState.deviceScope = sc;
      hostsState.deviceIds = ids;
      const res = await hostsPut();
      if(!res.ok){
        hostsState.deviceScope = prevScope;
        hostsState.deviceIds = prevIds;
        await hostsFetch();
        hostsRender();
        toast(res.msg ? QI18N.t('ho.save_fail_msg', { msg: res.msg }) : QI18N.t('ho.save_fail'));
        return;
      }
      hostsCloseDevPop();
      hostsRender();
      toast(QI18N.t('ho.global_scope_saved'));
    }finally{
      hostsState.devPopSaving = false;
      if(saveBtn) saveBtn.disabled = false;
    }
  }

  async function hostsRefreshDevicesFromPop(){
    const btn = document.getElementById('hostsDevRefresh');
    if(!window.THDEV || typeof THDEV.sync !== 'function') return;
    if(btn){ btn.disabled = true; btn.textContent = QI18N.t('ho.refreshing'); }
    try{
      const res = await THDEV.sync({ silent: false });
      if(!res.ok){
        toast(QI18N.t('ho.refresh_fail', { msg: typeof coreErrText === 'function' ? coreErrText(res.err) : QI18N.t('ho.req_fail') }));
      }else if(res.total === 0){
        toast(QI18N.t('ho.no_devs_yet'));
      }else if(res.added > 0){
        toast(QI18N.t('ho.discovered_devs', { added: res.added, total: res.total }));
      }else{
        toast(QI18N.t('ho.synced_devs', { total: res.total }));
      }
      if(isHostsVisible()) hostsRender();
    }finally{
      if(btn){ btn.disabled = false; btn.textContent = QI18N.t('ho.refresh_devs'); }
    }
  }

  // ---- 列表渲染与行操作 ----
  function filteredProfiles(){
    const kw = (hostsState.search || '').trim().toLowerCase();
    const list = hostsState.profiles || [];
    if(!kw) return list.map((p, idx) => ({ p, idx }));
    const out = [];
    for(let i = 0; i < list.length; i++){
      const p = list[i];
      const name = String(p.name || '').toLowerCase();
      const rules = String(p.rules || '').toLowerCase();
      if(name.indexOf(kw) >= 0 || rules.indexOf(kw) >= 0){
        out.push({ p, idx: i });
      }
    }
    return out;
  }

  function hostsRender(){
    const tbody = document.getElementById('hostsRows');
    if(!tbody) return;
    qlistAttach('hosts');

    const en = document.getElementById('hostsEnabled');
    if(en) en.checked = !!hostsState.enabled;
    hostsSyncDevBtn();

    const rows = filteredProfiles();
    const total = (hostsState.profiles || []).length;

    if(window.QLIST && QLIST.hideTip) QLIST.hideTip();

    tbody.innerHTML = rows.map(({ p, idx }) => {
      const dev = profileDevCell(p);
      const cnt = countValidHostLines(p.rules);
      const offCls = p.enabled ? '' : ' class="off"';
      return '<tr data-id="' + esc(p.id) + '" data-i="' + idx + '"' + offCls + '>'
        + '<td class="qlist-chk">'
        +   '<input type="checkbox" data-hchk="' + esc(p.id) + '" aria-label="' + esc(QI18N.t('ho.enable_profile_aria', { name: p.name || QI18N.t('ho.unnamed_profile') })) + '"' + (p.enabled ? ' checked' : '') + '>'
        + '</td>'
        + '<td>' + esc(p.name || QI18N.t('ho.unnamed_profile')) + '</td>'
        + '<td class="thdev-cell"' + (dev.tip ? ' data-tip="' + esc(dev.tip) + '"' : '') + '>' + esc(dev.text) + '</td>'
        + '<td>' + esc(QI18N.t('tm.n_items', { n: cnt })) + '</td>'
        + '</tr>';
    }).join('');

    tbody.querySelectorAll('tr[data-id]').forEach(tr => {
      const id = tr.getAttribute('data-id') || '';
      tr.ondblclick = (e) => {
        if(e.target && e.target.closest && e.target.closest('input,button,td.qlist-chk')) return;
        hostsOpenDlg(id);
      };
      tr.oncontextmenu = (e) => {
        e.preventDefault();
        e.stopPropagation();
        hostsState.selId = id;
        hostsOpenRowMenu(e.clientX, e.clientY, id);
      };
    });

    tbody.querySelectorAll('input[data-hchk]').forEach(chk => {
      chk.onclick = (e) => e.stopPropagation();
      chk.onchange = () => {
        const id = chk.getAttribute('data-hchk') || '';
        hostsToggleProfile(id, !!chk.checked);
      };
    });

    if(window.QLIST && QLIST.syncRows) QLIST.syncRows('hosts');

    const empty = document.getElementById('hostsEmpty');
    if(empty){
      if(rows.length === 0){
        empty.hidden = false;
        empty.textContent = QI18N.t(total === 0 ? 'ho.empty_none' : 'ho.empty_no_match');
      }else{
        empty.hidden = true;
      }
    }
  }

  async function hostsAfterChange(okMsg){
    const res = await hostsPut();
    if(!res.ok){
      await hostsFetch();
      hostsRender();
      toast(res.msg ? QI18N.t('ho.save_fail_msg', { msg: res.msg }) : QI18N.t('ho.save_fail'));
      return false;
    }
    hostsRender();
    if(okMsg) toast(okMsg);
    return true;
  }

  async function hostsToggleProfile(id, enabled){
    const backup = JSON.parse(JSON.stringify(hostsState.profiles));
    const idx = hostsState.profiles.findIndex(x => x && x.id === id);
    if(idx < 0) return;
    hostsState.profiles[idx].enabled = !!enabled;
    hostsRender();
    const res = await hostsPut();
    if(!res.ok){
      hostsState.profiles = backup;
      await hostsFetch();
      hostsRender();
      toast(res.msg ? QI18N.t('ho.save_fail_msg', { msg: res.msg }) : QI18N.t('ho.save_fail'));
    }
  }

  function hostsVisibleSelectedIds(fallbackId){
    const list = (window.QLIST && QLIST.getVisibleSelected) ? QLIST.getVisibleSelected('hosts') : [];
    if(list.length) return list;
    return fallbackId ? [fallbackId] : [];
  }

  async function hostsToggleBatch(ids, enabled){
    const set = new Set((ids || []).filter(Boolean));
    if(!set.size) return;
    const backup = JSON.parse(JSON.stringify(hostsState.profiles));
    let count = 0;
    hostsState.profiles.forEach(p => { if(p && set.has(p.id)){ p.enabled = !!enabled; count++; } });
    if(!count) return;
    hostsRender();
    const res = await hostsPut();
    if(!res.ok){
      hostsState.profiles = backup;
      await hostsFetch();
      hostsRender();
      toast(res.msg ? QI18N.t('ho.save_fail_msg', { msg: res.msg }) : QI18N.t('ho.save_fail'));
      return;
    }
    toast(enabled ? QI18N.t('ho.enabled_n_profiles', { n: count }) : QI18N.t('ho.disabled_n_profiles', { n: count }));
  }

  async function hostsRunRowAction(act, id){
    const selIds = hostsVisibleSelectedIds(id);
    const multi = selIds.length > 1;
    const singleId = selIds.length === 1 ? selIds[0] : id;
    const idx = hostsState.profiles.findIndex(x => x && x.id === singleId);
    if(act === 'new'){ hostsOpenDlg(''); return; }
    if(act === 'import'){ hostsImport(); return; }
    if(act === 'export'){ hostsExport(selIds); return; }
    if(act === 'toggle'){
      if(!selIds.length) return;
      const targets = hostsState.profiles.filter(p => p && selIds.indexOf(p.id) >= 0);
      if(!targets.length) return;
      const allOn = targets.every(p => !!p.enabled);
      await hostsToggleBatch(selIds, !allOn);
      return;
    }
    if(act === 'del'){
      if(multi){ await hostsDeleteBatch(selIds); return; }
      if(idx < 0) return;
      const p0 = hostsState.profiles[idx];
      const ok = await openConfirm({
        text: QI18N.t('ho.confirm_del_one', { name: p0.name || QI18N.t('ho.unnamed_profile') }),
        okText: QI18N.t('common.delete'),
      });
      if(!ok) return;
      hostsState.profiles.splice(idx, 1);
      if(hostsState.selId === singleId) hostsState.selId = '';
      if(window.QLIST && QLIST.clearSelected) QLIST.clearSelected('hosts');
      await hostsAfterChange(QI18N.t('ho.deleted_one'));
      return;
    }
    if(multi){
      const whyMap = { edit:QI18N.t('ho.why_multi_edit'), dup:QI18N.t('ho.why_multi_dup'), up:QI18N.t('ho.why_multi_up'), down:QI18N.t('ho.why_multi_down') };
      if(whyMap[act]) toast(whyMap[act]);
      return;
    }
    if(idx < 0) return;
    const p = hostsState.profiles[idx];
    if(act === 'edit'){ hostsOpenDlg(singleId); return; }
    if(act === 'dup'){
      const copy = normalizeProfile(JSON.parse(JSON.stringify(p)));
      copy.id = newHostsId();
      copy.name = QI18N.t('ho.copy_suffix', { name: p.name || QI18N.t('ho.unnamed_profile') });
      hostsState.profiles.splice(idx + 1, 0, copy);
      hostsState.selId = copy.id;
      await hostsAfterChange(QI18N.t('ho.duplicated'));
      return;
    }
    if(act === 'up' && idx > 0){
      const t = hostsState.profiles[idx];
      hostsState.profiles[idx] = hostsState.profiles[idx - 1];
      hostsState.profiles[idx - 1] = t;
      await hostsAfterChange();
      return;
    }
    if(act === 'down' && idx < hostsState.profiles.length - 1){
      const t = hostsState.profiles[idx];
      hostsState.profiles[idx] = hostsState.profiles[idx + 1];
      hostsState.profiles[idx + 1] = t;
      await hostsAfterChange();
      return;
    }
  }

  async function hostsDeleteBatch(ids){
    const set = new Set((ids || []).filter(Boolean));
    if(!set.size) return;
    if(set.size === 1){
      const only = Array.from(set)[0];
      await hostsRunRowAction('del', only);
      return;
    }
    const ok = await openConfirm({
      text: QI18N.t('ho.confirm_del_n', { n: set.size }),
      okText: QI18N.t('common.delete'),
    });
    if(!ok) return;
    hostsState.profiles = hostsState.profiles.filter(p => !set.has(p.id));
    hostsState.selId = '';
    if(window.QLIST && QLIST.clearSelected) QLIST.clearSelected('hosts');
    await hostsAfterChange(QI18N.t('ho.deleted_n', { n: set.size }));
  }

  // ---- 行右键菜单（复用 .bpmenu + LAYER） ----
  function hostsCloseRowMenu(){
    const m = document.getElementById('hostsRowMenu');
    if(m) m.classList.remove('show');
    if(window.LAYER && LAYER.sync) LAYER.sync();
  }

  function hostsOpenRowMenu(x, y, id){
    const m = document.getElementById('hostsRowMenu');
    if(!m) return;
    const selIds = hostsVisibleSelectedIds(id);
    const multi = selIds.length > 1;
    const targets = hostsState.profiles.filter(p => p && selIds.indexOf(p.id) >= 0);
    const allOn = targets.length > 0 && targets.every(p => !!p.enabled);
    const idx = hostsState.profiles.findIndex(p => p && p.id === (selIds[0] || id));
    const p = idx >= 0 ? hostsState.profiles[idx] : null;
    const isFiltering = !!(hostsState.search || '').trim();
    const I = (act, label, sc, opt) => Object.assign({ label, sc: sc || '', attr:{ 'data-a': act }, always: true }, opt || {});
    m.innerHTML = menuRender([
      I('new', QI18N.t('ho.new_profile'), 'Ctrl+N'),
      I('dup', QI18N.t('ho.dup_profile'), 'Ctrl+D', { disabled: multi || !p, why: QI18N.t(multi ? 'ho.why_multi_dup' : 'ho.why_select_first') }),
      { sep: true },
      I('toggle', QI18N.t(allOn ? 'rl.disable' : 'rl.enable'), 'Space', { disabled: !targets.length, why: QI18N.t('ho.why_select_first') }),
      { sep: true },
      I('edit', QI18N.t('fx.edit'), 'Enter', { disabled: multi || !p, why: QI18N.t(multi ? 'ho.why_multi_edit' : 'ho.why_select_first') }),
      I('del', QI18N.t('common.delete'), 'Delete', { disabled: !targets.length, why: QI18N.t('ho.why_select_first') }),
      { sep: true },
      I('up', QI18N.t('rl.move_up'), 'Ctrl+↑', { disabled: multi || !p || isFiltering || idx <= 0, why: QI18N.t(multi ? 'ho.why_multi_up' : (isFiltering ? 'ho.why_filtering_sort' : 'ho.why_first')) }),
      I('down', QI18N.t('rl.move_down'), 'Ctrl+↓', { disabled: multi || !p || isFiltering || idx >= hostsState.profiles.length - 1, why: QI18N.t(multi ? 'ho.why_multi_down' : (isFiltering ? 'ho.why_filtering_sort' : 'ho.why_last')) }),
      { sep: true },
      I('import', QI18N.t('rl.import'), 'Ctrl+I'),
      I('export', QI18N.t('fx.export'), 'Ctrl+E'),
    ], {}, { cls:'mi', noTick:true, scClass:'sc', disClass:'dis' }).html;
    m.onclick = (ev) => {
      ev.stopPropagation();
      const el = ev.target.closest('.mi[data-a]');
      if(!el) return;
      if(el.classList.contains('dis')){ if(el.dataset.why) toast(el.dataset.why); return; }
      const a = el.getAttribute('data-a');
      hostsCloseRowMenu();
      hostsRunRowAction(a, id);
    };
    m.classList.add('show');
    if(typeof ctxPlace === 'function') ctxPlace(m, x, y, 6);
    if(window.LAYER && LAYER.sync) LAYER.sync();
  }

  // ---- 方案编辑弹窗（.overlay + .rpd + QSAVE + 脏确认）----
  function hostsDlgGutter(){
    const ta = document.getElementById('hostsDlgRules');
    const g = document.getElementById('hostsDlgGutter');
    if(!ta || !g) return;
    const rows = Math.max(12, String(ta.value || '').split('\n').length);
    const nums = [];
    for(let i = 1; i <= rows; i++) nums.push(String(i));
    g.textContent = nums.join('\n');
    g.scrollTop = ta.scrollTop;
    const cntEl = document.getElementById('hostsDlgRuleCount');
    if(cntEl) cntEl.textContent = QI18N.t('ho.valid_rules_n', { n: countValidHostLines(ta.value) });
  }

  function hostsDlgDevScope(){
    const seg = document.getElementById('hostsDlgDevSeg');
    const on = seg && seg.querySelector('.qseg-btn.on');
    return normProfileScope(on ? on.getAttribute('data-hdev') : 'inherit');
  }

  function hostsDlgDevIds(){
    const box = document.getElementById('hostsDlgDevBox');
    if(!box) return [];
    if(box._thdev && window.THDEV){
      const st = THDEV.getState(box);
      return Array.isArray(st.ids) ? st.ids.slice() : [];
    }
    return Array.isArray(box._pendingIds) ? box._pendingIds.slice() : [];
  }

  function hostsDlgValidate(){
    const okBtn = document.getElementById('hostsDlgOk');
    if(!okBtn) return;
    const sc = hostsDlgDevScope();
    const ids = hostsDlgDevIds();
    const bad = (sc === 'whitelist' || sc === 'blacklist') && ids.length === 0;
    const reason = bad ? QI18N.t('ho.err_pick_one_dev') : '';
    if(typeof setBtnDisabled === 'function') setBtnDisabled(okBtn, bad, reason);
    else okBtn.disabled = bad;
  }

  function hostsDlgDevSet(scope, ids, animate){
    const sc = normProfileScope(scope);
    const seg = document.getElementById('hostsDlgDevSeg');
    if(seg){
      seg.querySelectorAll('.qseg-btn').forEach(b => {
        b.classList.toggle('on', b.getAttribute('data-hdev') === sc);
      });
      if(typeof syncTabIndicator === 'function'){
        syncTabIndicator(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-hdev', animate: !!animate });
      }
    }
    const box = document.getElementById('hostsDlgDevBox');
    const needPicker = sc === 'whitelist' || sc === 'blacklist';
    if(box){
      box.hidden = !needPicker;
      if(needPicker){
        const seed = Array.isArray(ids) ? ids.slice() : [];
        box._pendingIds = seed;
        if(window.THDEV){
          THDEV.mount(box, {
            hideAll: true,
            minOne: true,
            onInvalid: () => hostsDlgValidate(),
            onChange: () => hostsDlgValidate(),
          });
          const lbl = box.querySelector('.thdev-all-lbl');
          if(lbl) lbl.textContent = QI18N.t(sc === 'whitelist' ? 'ho.pick_wl_lbl' : 'ho.pick_bl_lbl');
          THDEV.setState(box, 'selected', seed);
          THDEV.sync({ silent: true });
        }
      }
    }
    hostsSyncDevPoll();
    hostsDlgValidate();
  }

  function hostsDlgRead(){
    const nm = document.getElementById('hostsDlgName');
    const ta = document.getElementById('hostsDlgRules');
    const sc = hostsDlgDevScope();
    const ids = (sc === 'whitelist' || sc === 'blacklist') ? hostsDlgDevIds() : [];
    return {
      name: String((nm && nm.value) || '').trim(),
      deviceScope: sc,
      deviceIds: ids,
      rules: String((ta && ta.value) || ''),
    };
  }

  function hostsDlgSnapshot(){
    return JSON.stringify(hostsDlgRead());
  }

  function hostsDlgIsOpen(){
    const dlg = document.getElementById('hostsDlg');
    return !!(dlg && dlg.classList.contains('show'));
  }

  function hostsDlgDirty(){
    if(!hostsDlgIsOpen() || !hostsState.dlgBase) return false;
    return hostsDlgSnapshot() !== hostsState.dlgBase;
  }

  function hostsOpenDlg(id){
    const ov = document.getElementById('hostsOverlay');
    const dlg = document.getElementById('hostsDlg');
    if(!ov || !dlg) return;
    const existing = id ? hostsState.profiles.find(x => x && x.id === id) : null;
    hostsState.dlgId = existing ? existing.id : '';
    const title = document.getElementById('hostsDlgTitle');
    if(title) title.textContent = QI18N.t(existing ? 'ho.dlg_edit' : 'ho.dlg_new');
    const okBtn = document.getElementById('hostsDlgOk');
    if(okBtn) okBtn.textContent = QI18N.t(existing ? 'common.save' : 'ho.btn_add');
    const nm = document.getElementById('hostsDlgName');
    if(nm) nm.value = existing ? (existing.name || '') : '';
    const ta = document.getElementById('hostsDlgRules');
    if(ta){
      ta.value = existing ? (existing.rules || '') : '';
      ta.scrollTop = 0;
    }
    hostsDlgGutter();
    hostsDlgDevSet(existing ? existing.deviceScope : 'inherit', existing ? existing.deviceIds : [], false);

    // 必须在全部字段回填完成后记录脏基线
    hostsState.dlgBase = hostsDlgSnapshot();
    ov.classList.add('show');
    dlg.classList.add('show');
    requestAnimationFrame(() => {
      const seg = document.getElementById('hostsDlgDevSeg');
      if(seg && typeof syncTabIndicator === 'function'){
        syncTabIndicator(seg, { variant: 'seg', activeSel: '.qseg-btn.on', keyAttr: 'data-hdev', animate: false });
      }
      if(nm){ nm.focus(); if(existing) nm.select(); }
    });
  }

  function hostsCloseDlgNow(){
    const ov = document.getElementById('hostsOverlay');
    const dlg = document.getElementById('hostsDlg');
    if(ov) ov.classList.remove('show');
    if(dlg) dlg.classList.remove('show');
    hostsState.dlgId = '';
    hostsState.dlgBase = '';
    hostsSyncDevPoll();
  }

  async function requestCloseHostsDlg(){
    if(!hostsDlgIsOpen()) return;
    if(!hostsDlgDirty()){ hostsCloseDlgNow(); return; }
    const ok = await openConfirm({
      text: QI18N.t('common.unsaved_confirm'),
      okText: QI18N.t('common.discard_and_close'),
    });
    if(ok) hostsCloseDlgNow();
  }

  async function hostsDlgSave(opts){
    const keepOpen = !!(opts && opts.close === false);
    if(hostsState.dlgSaving){ toast(QI18N.t('ho.saving')); return; }
    const data = hostsDlgRead();
    if((data.deviceScope === 'whitelist' || data.deviceScope === 'blacklist') && !data.deviceIds.length){
      toast(QI18N.t('ho.err_pick_one_dev'));
      return;
    }
    const name = data.name || QI18N.t('ho.unnamed_profile');
    const backup = JSON.parse(JSON.stringify(hostsState.profiles));
    const isEdit = !!hostsState.dlgId;
    let targetId = hostsState.dlgId;

    if(isEdit){
      const idx = hostsState.profiles.findIndex(x => x && x.id === targetId);
      if(idx < 0){
        hostsCloseDlgNow();
        toast(QI18N.t('ho.not_found'));
        return;
      }
      hostsState.profiles[idx] = Object.assign({}, hostsState.profiles[idx], {
        name,
        deviceScope: data.deviceScope,
        deviceIds: data.deviceIds.slice(),
        rules: data.rules,
        updatedAt: Date.now(),
      });
    }else{
      targetId = newHostsId();
      hostsState.profiles.push({
        id: targetId,
        name,
        enabled: true,
        deviceScope: data.deviceScope,
        deviceIds: data.deviceIds.slice(),
        rules: data.rules,
        updatedAt: Date.now(),
      });
    }

    hostsState.dlgSaving = true;
    const snapBeforeSave = hostsDlgSnapshot();
    try{
      const res = await hostsPut();
      if(!res.ok){
        hostsState.profiles = backup;
        await hostsFetch();
        hostsRender();
        toast(res.msg ? QI18N.t('ho.save_fail_msg', { msg: res.msg }) : QI18N.t('ho.save_fail'));
        return;
      }
      hostsRender();
      // 新建保存成功后切为编辑态，防止连续 Ctrl+S 重复新增
      if(!isEdit){
        const created = hostsState.profiles.find(x => x && x.id === targetId);
        if(created){
          hostsState.dlgId = created.id;
          const title = document.getElementById('hostsDlgTitle');
          if(title) title.textContent = QI18N.t('ho.dlg_edit');
          const okBtn = document.getElementById('hostsDlgOk');
          if(okBtn) okBtn.textContent = QI18N.t('common.save');
        }
      }
      hostsState.dlgBase = snapBeforeSave;
      toast(isEdit ? QI18N.t('fx.saved') : QI18N.t('ho.added_named', { name }));
      if(!keepOpen) hostsCloseDlgNow();
    }finally{
      hostsState.dlgSaving = false;
    }
  }

  // ---- 导入 / 导出 ----
  function hostsImport(){
    const f = document.getElementById('hostsFile');
    if(f) f.click();
  }

  async function hostsOnFile(ev){
    const f = ev.target.files && ev.target.files[0];
    ev.target.value = '';
    if(!f) return;
    try{
      const txt = await f.text();
      const r = await coreFetch('/api/hosts/import', {
        method: 'POST',
        body: txt,
      });
      let j = null;
      try{ j = await r.json(); }catch(e){}
      if(!r.ok){
        toast(QI18N.t('ho.import_fail', { msg: (j && (j.error || j.message)) || ('HTTP ' + r.status) }));
        return;
      }
      await hostsFetch();
      hostsRender();
      toast(QI18N.t('ho.imported_n', { n: hostsState.profiles.length }));
    }catch(e){
      toast(QI18N.t('ho.import_bad_json'));
    }
  }

  function hostsExport(idsArg){
    const ids = Array.isArray(idsArg) ? idsArg : hostsVisibleSelectedIds('');
    const idSet = new Set(ids.filter(Boolean));
    const saveText = (txt, count) => {
      const blob = new Blob([txt], { type: 'application/json' });
      if(typeof qingDownload === 'function'){
        qingDownload('qing-hosts.json', blob);
        toast(QI18N.t('ho.exported_n', { n: count }));
        return;
      }
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = 'qing-hosts.json';
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      toast(QI18N.t('ho.exported_n', { n: count }));
    };
    if(idSet.size > 0 && idSet.size < hostsState.profiles.length){
      const picked = hostsState.profiles.filter(p => p && idSet.has(p.id));
      const payload = {
        enabled: !!hostsState.enabled,
        deviceScope: normGlobalScope(hostsState.deviceScope),
        deviceIds: Array.isArray(hostsState.deviceIds) ? hostsState.deviceIds.slice() : [],
        profiles: picked,
      };
      saveText(JSON.stringify(payload, null, 2), picked.length);
      return;
    }
    coreFetch('/api/hosts/export', { cache: 'no-store' })
      .then(r => r.ok ? r.text() : Promise.reject(new Error('HTTP ' + r.status)))
      .then(txt => saveText(txt, hostsState.profiles.length))
      .catch(() => toast(QI18N.t('ho.export_fail')));
  }

  // ---- 事件绑定 ----
  function hostsBindWin(){
    if(hostsState.bound) return;
    hostsState.bound = true;

    qlistAttach('hosts');
    if(window.QLIST && QLIST.bindRows){
      QLIST.bindRows('hosts', {
        multi: true,
        getId: tr => tr.getAttribute('data-id') || '',
        onChange: (_, primary) => { hostsState.selId = primary || ''; },
        onEnter: id => { if(id) hostsOpenDlg(id); },
        onDelete: ids => hostsDeleteBatch(ids),
      });
    }

    const en = document.getElementById('hostsEnabled');
    if(en) en.onchange = async () => {
      const next = !!en.checked;
      if(!(await hostsFetch())){
        en.checked = !!hostsState.enabled;
        toast(QI18N.t('ho.load_fail_retry'));
        return;
      }
      hostsState.enabled = next;
      await hostsAfterChange(QI18N.t(next ? 'ho.hosts_on' : 'ho.hosts_off'));
    };

    const search = document.getElementById('hostsSearch');
    if(search){
      if(window.QSEARCH) QSEARCH.mount(search);
      search.addEventListener('input', () => {
        hostsState.search = search.value || '';
        hostsRender();
      });
    }

    const btnNew = document.getElementById('hostsNew');
    if(btnNew) btnNew.onclick = () => hostsOpenDlg('');
    const btnImport = document.getElementById('hostsImport');
    if(btnImport) btnImport.onclick = hostsImport;
    const btnExport = document.getElementById('hostsExport');
    if(btnExport) btnExport.onclick = hostsExport;
    const fileInput = document.getElementById('hostsFile');
    if(fileInput) fileInput.onchange = hostsOnFile;

    // 全局设备浮层
    const devBtn = document.getElementById('hostsDevBtn');
    const devPop = document.getElementById('hostsDevPop');
    if(devBtn && devPop){
      devBtn.onclick = (e) => {
        e.stopPropagation();
        if(devPop.classList.contains('on')) hostsCloseDevPop();
        else hostsOpenDevPop();
      };
      // Esc 关闭由 LAYER.reg('hostsDevPop') 统一接管
      if(window.LAYER && LAYER.reg){
        LAYER.reg({ id: 'hostsDevPop', els: [() => devPop], anchors: [() => devBtn], close: hostsCloseDevPop });
      }
    }
    const devSeg = document.getElementById('hostsDevSeg');
    if(devSeg) devSeg.addEventListener('click', (e) => {
      const b = e.target && e.target.closest ? e.target.closest('.qseg-btn') : null;
      if(!b) return;
      const sc = b.getAttribute('data-hscope');
      const curIds = hostsDevPopReadIds();
      hostsDevPopSetScope(sc, curIds, true);
    });
    const devRefresh = document.getElementById('hostsDevRefresh');
    if(devRefresh) devRefresh.onclick = hostsRefreshDevicesFromPop;
    const devSave = document.getElementById('hostsDevSave');
    if(devSave) devSave.onclick = hostsSaveDevPop;

    // 行右键菜单登记 LAYER
    const rowMenu = document.getElementById('hostsRowMenu');
    if(rowMenu && window.LAYER && LAYER.reg){
      LAYER.reg({ id: 'hostsRowMenu', els: [() => rowMenu], close: hostsCloseRowMenu });
    }

    // 方案编辑弹窗事件
    const dlgOk = document.getElementById('hostsDlgOk');
    if(dlgOk) dlgOk.onclick = () => hostsDlgSave({ close: true });
    const dlgCancel = document.getElementById('hostsDlgCancel');
    if(dlgCancel) dlgCancel.onclick = requestCloseHostsDlg;
    const dlgX = document.getElementById('hostsDlgX');
    if(dlgX) dlgX.onclick = requestCloseHostsDlg;
    const ov = document.getElementById('hostsOverlay');
    if(ov) ov.onclick = requestCloseHostsDlg;

    const dlgDevSeg = document.getElementById('hostsDlgDevSeg');
    if(dlgDevSeg) dlgDevSeg.addEventListener('click', (e) => {
      const b = e.target && e.target.closest ? e.target.closest('.qseg-btn') : null;
      if(!b) return;
      const sc = b.getAttribute('data-hdev');
      const curIds = hostsDlgDevIds();
      hostsDlgDevSet(sc, (sc === 'whitelist' || sc === 'blacklist') ? curIds : [], true);
    });

    const ta = document.getElementById('hostsDlgRules');
    if(ta){
      ta.addEventListener('input', hostsDlgGutter);
      ta.addEventListener('scroll', () => {
        const g = document.getElementById('hostsDlgGutter');
        if(g) g.scrollTop = ta.scrollTop;
      });
    }

    // 注册全局 Ctrl+S（只保存不关窗）
    if(window.QSAVE && QSAVE.register){
      QSAVE.register('hostsDlg', hostsDlgIsOpen, function(){
        hostsDlgSave({ close: false });
      });
    }

    // 设备同步完成后刷新列表设备名 tooltip
    window.addEventListener('qing:devices-synced', () => {
      if(isHostsVisible()) hostsRender();
    });

    // 跨窗新建意图
    window.addEventListener('storage', (e) => {
      if(e.key !== 'qing.hosts.add' || e.newValue !== '1') return;
      if(!isHostsVisible()) return;
      try{ localStorage.removeItem('qing.hosts.add'); }catch(err){}
      hostsOpenDlg('');
    });

    // 快捷键与 Esc 层序（Esc 统一托管到 LAYER.regEsc）
    if(window.LAYER && LAYER.regEsc){
      LAYER.regEsc({
        id: 'hostsWinEsc',
        priority: 50,
        isOpen: () => isHostsVisible() && (hostsDlgIsOpen() || !!(document.getElementById('hostsDevPop') && document.getElementById('hostsDevPop').classList.contains('on'))),
        onEscape: () => {
          const pop = document.getElementById('hostsDevPop');
          if(pop && pop.classList.contains('on')){ hostsCloseDevPop(); return; }
          if(hostsDlgIsOpen()){ requestCloseHostsDlg(); return; }
        }
      });
    }
    document.addEventListener('keydown', (e) => {
      if(!isHostsVisible()) return;
      if(hostsDlgIsOpen()) return;
      if(e.target && e.target.closest && e.target.closest('input,textarea,select,[contenteditable]')) return;
      const ctrl = e.ctrlKey || e.metaKey;
      let hit = true;
      if(ctrl && !e.shiftKey && (e.key === 'n' || e.key === 'N')) hostsRunRowAction('new', '');
      else if(ctrl && !e.shiftKey && (e.key === 'd' || e.key === 'D')) hostsRunRowAction('dup', hostsState.selId);
      else if(ctrl && !e.shiftKey && (e.key === 'i' || e.key === 'I')) hostsImport();
      else if(ctrl && !e.shiftKey && (e.key === 'e' || e.key === 'E')) hostsRunRowAction('export', hostsState.selId);
      else if(ctrl && e.key === 'ArrowUp') hostsRunRowAction('up', hostsState.selId);
      else if(ctrl && e.key === 'ArrowDown') hostsRunRowAction('down', hostsState.selId);
      else if(e.key === ' ' || e.key === 'Spacebar') hostsRunRowAction('toggle', hostsState.selId);
      else hit = false;
      if(hit) e.preventDefault();
    });
  }

  // ---- 入口初始化 ----
  async function hostsInit(){
    if(hostsState.inited) return;
    const isWin = typeof HOSTS_WIN_PAGE !== 'undefined' && HOSTS_WIN_PAGE;
    if(!isWin) return;
    hostsState.inited = true;

    hostsBindWin();
    await hostsFetch();
    if(window.THDEV && typeof THDEV.load === 'function'){
      THDEV.load().then(() => hostsRender());
    }
    hostsRender();

    window.addEventListener('focus', () => {
      if(window.THDEV && typeof THDEV.sync === 'function') THDEV.sync({ silent: true });
      if(hostsDlgIsOpen()) return;
      hostsFetch().then(() => hostsRender());
    });
    window.addEventListener('qing:win-vis', (ev) => {
      const hidden = !!(ev && ev.detail && ev.detail.hidden);
      if(hidden){
        hostsStopDevPoll();
        return;
      }
      if(hostsDevPickerVisible()){
        if(window.THDEV && typeof THDEV.sync === 'function') THDEV.sync({ silent: true });
        hostsSyncDevPoll();
      }
    });

    let openAdd = false;
    try{
      openAdd = localStorage.getItem('qing.hosts.add') === '1';
      if(openAdd) localStorage.removeItem('qing.hosts.add');
    }catch(e){}
    if(openAdd) hostsOpenDlg('');

    if(typeof hideBootMask === 'function') hideBootMask();

    if(typeof window.subscribeConfigChanges === 'function'){
      window.subscribeConfigChanges(['hosts'], () => {
        if(!isHostsVisible()) return;
        if(hostsDlgIsOpen() && hostsDlgDirty()){
          toast(QI18N.t('ho.ext_updated'));
          return;
        }
        hostsFetch().then(() => hostsRender());
      });
    }
  }

  window.hostsInit = hostsInit;
})();
