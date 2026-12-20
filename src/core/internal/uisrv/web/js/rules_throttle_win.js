// ---- 窗口：列表渲染 ----
// thClampSel 让「选中行」始终落在列表范围内（刷新/删除/导入之后调用）。
function thClampSel(){
  const n = (thState.profiles || []).length;
  if(n <= 0){ thState.sel = -1; return; }
  if(thState.sel < 0 || thState.sel >= n) thState.sel = n - 1;
}
// 列表「设备」列：跟随全局 / 全部设备 / 指定 N 台；长名单挂 data-tip 走 #rcTip。
function thDevCell(p){
  const scope = p && p.deviceScope;
  if(scope === 'all') return { text: QI18N.t('tm.th_all_devs'), tip:'' };
  if(scope === 'selected'){
    const ids = (p && p.deviceIds) || [];
    return { text: QI18N.t('tw.picked_n', { n: ids.length }), tip: THDEV.names(ids) };
  }
  const gSel = thState.deviceScope === 'selected';
  const gIds = thState.deviceIds || [];
  return {
    text: gSel ? QI18N.t('tw.follow_global_n', { n: gIds.length }) : QI18N.t('tw.follow_global'),
    tip: gSel ? THDEV.names(gIds) : '',
  };
}
function thSyncDevBtn(){
  const b = document.getElementById('thDevBtn');
  if(!b) return;
  const txt = THDEV.summary(thState.deviceScope, thState.deviceIds);
  const lbl = document.getElementById('thDevBtnText');
  if(lbl) lbl.textContent = txt;
  else b.textContent = txt;
  const tip = thState.deviceScope === 'selected' ? THDEV.names(thState.deviceIds) : '';
  if(tip) b.setAttribute('data-tip', QI18N.t('tw.target_dev_tip', { tip: tip }));
  else b.removeAttribute('data-tip');
}
let _thDevPollTimer = 0;
function thDevPickerVisible(){
  const pop = document.getElementById('thDevPop');
  if(pop && pop.classList.contains('on')) return true;
  const mask = document.getElementById('thDlgMask');
  const box = document.getElementById('thDlgDevBox');
  if(mask && mask.classList.contains('show') && box && !box.hidden) return true;
  return false;
}
function thStopDevAutoRefresh(){
  if(_thDevPollTimer){
    clearInterval(_thDevPollTimer);
    _thDevPollTimer = 0;
  }
}
function thStartDevAutoRefresh(){
  if(_thDevPollTimer || !thDevPickerVisible()) return;
  _thDevPollTimer = setInterval(() => {
    if(document.hidden || window.__qingWinHidden) return;
    if(!thDevPickerVisible()){ thStopDevAutoRefresh(); return; }
    THDEV.sync({ silent: true });
  }, 5000);
}
function thSyncDevAutoRefresh(){
  if(thDevPickerVisible()) thStartDevAutoRefresh();
  else thStopDevAutoRefresh();
}

function thOpenDevPop(){
  const pop = document.getElementById('thDevPop');
  if(!pop) return;
  THDEV.mount(pop, {
    minOne: true,
    onInvalid: () => toast(QI18N.t('tw.pick_one_dev')),
    onChange: (scope, ids) => {
      thState.deviceScope = scope === 'all' ? 'all' : 'selected';
      thState.deviceIds = scope === 'all' ? [] : ids.slice();
      thSyncDevBtn();
      thAfterChange();
    },
  });
  THDEV.setState(pop, thState.deviceScope === 'selected' ? 'selected' : 'all', thState.deviceIds);
  pop.classList.add('on');
  const btn = document.getElementById('thDevBtn');
  if(btn){ btn.classList.add('on'); btn.setAttribute('aria-expanded', 'true'); }
  if(window.LAYER && LAYER.sync) LAYER.sync();
  thSyncDevAutoRefresh();
  THDEV.sync({ silent: true }).then(() => {
    if(THROTTLE_WIN_PAGE) thRender();
  });
}
function thCloseDevPop(){
  const pop = document.getElementById('thDevPop');
  if(!pop) return;
  pop.classList.remove('on');
  const btn = document.getElementById('thDevBtn');
  if(btn){ btn.classList.remove('on'); btn.setAttribute('aria-expanded', 'false'); }
  if(window.LAYER && LAYER.sync) LAYER.sync();
  thSyncDevAutoRefresh();
}
function thBindDevPop(){
  const pop = document.getElementById('thDevPop');
  const btn = document.getElementById('thDevBtn');
  if(!pop || !btn) return;
  btn.onclick = (e) => {
    e.stopPropagation();
    if(pop.classList.contains('on')) thCloseDevPop(); else thOpenDevPop();
  };
  // Esc 关闭由 LAYER.reg('thDevPop') 统一接管（捕获阶段优先于输入框）
  if(window.LAYER && LAYER.reg){
    LAYER.reg({ id:'thDevPop', els:[() => pop], anchors:[() => btn], close: thCloseDevPop });
  }
  thSyncDevBtn();
}
// 一次性迁移旧 4 列缓存与服务端 listUI 状态，确保 5 列表头与无排序口径生效。
function thResetColumnStateOnce(){
  try{
    if(localStorage.getItem('qing.th.cols.v2') === '1') return;
    localStorage.removeItem('qing.qlist.thRows');
    localStorage.setItem('qing.th.cols.v2', '1');
    coreFetch('/api/listui', {
      method:'PUT',
      body: JSON.stringify({ tables: { thRows: { widths:{}, order:[], visible:['chk','name','host','mode','dev'] } } }),
    }).catch(() => {});
  }catch(e){}
}
function thRender(){
  const tbody = document.getElementById('thRows');
  if(!tbody) return;
  thResetColumnStateOnce();
  qlistAttach('thRows');
  const en = document.getElementById('thEnabled');
  // 没有任何规则时即使后端 enabled=true（AI 独立限速需要这个组合）也不显示成启用，
  // 否则就是「总开关亮着、0 条规则、实际一条都不限速」的假启用。
  if(en) en.checked = thShownEnabled();
  thSyncDevBtn();
  // 浮层开着时跟随最新配置（勾选/保存后会走一次 render），避免显示与配置不一致。
  {
    const pop = document.getElementById('thDevPop');
    if(pop && pop.classList.contains('on') && pop._thdev){
      THDEV.setState(pop, thState.deviceScope === 'selected' ? 'selected' : 'all', thState.deviceIds);
    }
  }
  tbody.innerHTML = thState.profiles.map((p, i) => {
    // 单选语义：勾选 = 这条是当前规则，与总开关无关（总开关只管是否生效）。
    const cur = i === thState.index;
    const on = cur;
    const dev = thDevCell(p);
    return '<tr data-i="' + i + '">'
      + '<td class="qlist-chk"><input type="checkbox" class="thchk" data-thchk="' + i + '"' + (on ? ' checked' : '')
      + ' data-tip="' + esc(QI18N.t('tw.set_cur_tip')) + '"></td>'
      + '<td>' + esc(p.name || QI18N.t('rl.unnamed'))
      + (on ? '<span class="qlist-badge">' + esc(QI18N.t('tw.cur_badge')) + '</span>' : '') + '</td>'
      + '<td>' + esc(thMatchText(p)) + '</td>'
      + '<td>' + esc(thModeSummary(p)) + '</td>'
      + '<td class="thdev-cell"' + (dev.tip ? ' data-tip="' + esc(dev.tip) + '"' : '') + '>' + esc(dev.text) + '</td>'
      + '</tr>';
  }).join('');
  tbody.querySelectorAll('tr[data-i]').forEach(tr => {
    const i = parseInt(tr.dataset.i, 10);
    if(i === thState.index) tr.classList.add('cur');
    tr.ondblclick = (e) => { if(e.target && e.target.closest && e.target.closest('input,td.qlist-chk')) return; thOpenDlg(i); };
    tr.oncontextmenu = (e) => {
      e.preventDefault(); e.stopPropagation();
      thState.sel = i;
      thOpenRowMenu(e.clientX, e.clientY);
    };
  });
  if(window.QLIST && QLIST.syncRows) QLIST.syncRows('thRows');
  tbody.querySelectorAll('[data-thchk]').forEach(d => {
    d.onclick = (e) => {
      e.stopPropagation();
      const i = parseInt(d.dataset.thchk, 10);
      // 互斥：勾上 = 启用并设为当前；取消 = 全部停用
      // 单选：勾选只把这条设为当前，**不动总开关**；
      // 取消勾选即「点当前行」不允许（要停请关总开关），re-render 会把勾恢复。
      if(d.checked) thState.index = i;
      thAfterChange();
    };
  });
  const st = document.getElementById('thStat');
  if(st){
    const cur = thState.profiles[thState.index];
    st.textContent = QI18N.t('rl.n_rules', { n: thState.profiles.length })
      + (cur ? QI18N.t('tw.cur_suffix', { mode: thModeName(cur) }) : QI18N.t('tw.no_cur_suffix'))
      + (thState.enabled && thState.profiles.length ? '' : QI18N.t('tw.dis_suffix'));
  }
}
async function thAfterChange(okMsg){
  const res = await thPut();
  if(!res.ok){
    await thFetch();
    toast(QI18N.t('tm.save_fail_msg', { msg: res.msg || '' }));
  }else if(okMsg){
    toast(okMsg);
  }
  thSyncTopIcon();
  if(THROTTLE_WIN_PAGE) thRender();
}
function thVisibleSelectedIdxs(){
  const raw = (window.QLIST && QLIST.getVisibleSelected) ? QLIST.getVisibleSelected('thRows') : [];
  const idxs = Array.from(new Set(raw.map(x => parseInt(x, 10)).filter(n => Number.isInteger(n) && n >= 0 && n < thState.profiles.length)));
  if(idxs.length) return idxs;
  return (Number.isInteger(thState.sel) && thState.sel >= 0 && thState.sel < thState.profiles.length) ? [thState.sel] : [];
}
// ---- 行右键菜单 ----
function thOpenRowMenu(x, y){
  const m = document.getElementById('thRowMenu');
  if(!m) return;
  const idxs = thVisibleSelectedIdxs();
  const multi = idxs.length > 1;
  const i = idxs.length === 1 ? idxs[0] : thState.sel;
  const p = thState.profiles[i];
  const I = (act, label, sc, opt) => Object.assign({ label, sc: sc || '', attr:{ 'data-a': act }, always: true }, opt || {});
  m.innerHTML = menuRender([
    I('new', QI18N.t('sc.new_btn'), 'Ctrl+N'),
    I('dup', QI18N.t('rl.dup_rule'), 'Ctrl+D', { disabled: multi || !p, why: multi ? QI18N.t('rl.no_multi_dup') : QI18N.t('tw.select_one_rule') }),
    { sep: true },
    I('toggle', QI18N.t('tw.set_active'), 'Space', { disabled: multi || !p || thState.index === i, why: multi ? QI18N.t('tw.single_only_th') : (thState.index === i ? QI18N.t('tw.already_active') : QI18N.t('tw.select_one_rule')) }),
    { sep: true },
    I('edit', QI18N.t('fx.edit'), 'Ctrl+Enter', { disabled: multi || !p, why: multi ? QI18N.t('rl.no_multi_edit') : QI18N.t('tw.select_one_rule') }),
    I('del', QI18N.t('common.delete'), 'Delete', { disabled: !idxs.length, why: QI18N.t('tw.select_rule_first') }),
    { sep: true },
    I('up', QI18N.t('rl.move_up'), 'Ctrl+↑', { disabled: multi || !p || i <= 0, why: multi ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.already_first') }),
    I('down', QI18N.t('rl.move_down'), 'Ctrl+↓', { disabled: multi || !p || i >= thState.profiles.length - 1, why: multi ? QI18N.t('rl.no_multi_down') : QI18N.t('rl.already_last') }),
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
    m.classList.remove('show');
    thRowAct(a);
  };
  m.classList.add('show');
  if(typeof ctxPlace === 'function') ctxPlace(m, x, y, 6);
  else {
    m.style.left = Math.max(4, Math.min(x, innerWidth - m.offsetWidth - 8)) + 'px';
    m.style.top = Math.max(4, Math.min(y, innerHeight - m.offsetHeight - 8)) + 'px';
  }
  if(window.LAYER && LAYER.sync) LAYER.sync();
}
function thRowAct(a){
  const idxs = thVisibleSelectedIdxs();
  const multi = idxs.length > 1;
  const i = idxs.length === 1 ? idxs[0] : thState.sel;
  const p = thState.profiles[i];
  if(a === 'new'){ thOpenDlg(-1); return; }
  if(a === 'import'){ thImport(); return; }
  if(a === 'export'){ thExport(idxs); return; }
  if(a === 'del'){
    if(!idxs.length) return;
    if(multi){ thDeleteBatch(idxs.map(String)); return; }
    if(!p) return;
    thState.profiles.splice(i, 1);
    if(thState.index === i){ thState.index = -1; thState.enabled = false; }
    else if(thState.index > i) thState.index--;
    thState.sel = Math.min(i, thState.profiles.length - 1);
    thAfterChange(QI18N.t('tw.deleted_rule'));
    return;
  }
  if(multi){
    const whyMap = { dup:QI18N.t('rl.no_multi_dup'), toggle:QI18N.t('tw.single_only_th'), edit:QI18N.t('rl.no_multi_edit'), up:QI18N.t('rl.no_multi_up'), down:QI18N.t('rl.no_multi_down') };
    if(whyMap[a]) toast(whyMap[a]);
    return;
  }
  if(!p) return;
  if(a === 'dup'){
    const c = JSON.parse(JSON.stringify(p));
    c.id = thNewId();
    c.name = (p.name || QI18N.t('rl.unnamed')) + QI18N.t('rl.copy_suffix');
    thState.profiles.splice(i + 1, 0, c);
    if(thState.index > i) thState.index++;
    thState.sel = i + 1;
    thAfterChange(QI18N.t('rl.duplicated')); return;
  }
  if(a === 'toggle'){
    if(thState.index === i){ toast(QI18N.t('tw.already_active')); return; }
    thState.index = i;
    thAfterChange(); return;
  }
  if(a === 'edit'){ thOpenDlg(i); return; }
  if(a === 'up' && i > 0){ thSwap(i, i - 1); thAfterChange(); return; }
  if(a === 'down' && i < thState.profiles.length - 1){ thSwap(i, i + 1); thAfterChange(); return; }
}
function thSwap(a, b){
  const arr = thState.profiles, t = arr[a];
  arr[a] = arr[b]; arr[b] = t;
  if(thState.index === a) thState.index = b;
  else if(thState.index === b) thState.index = a;
  thState.sel = b;
}
// ---- 新建 / 编辑弹窗 ----
function thNewId(){ return 'th' + Date.now().toString(36) + Math.random().toString(36).slice(2, 7); }
// 弹窗里的「目标设备」三态：跟随全局 / 全部设备 / 指定设备。
function thDlgDevScope(){
  const seg = document.getElementById('thDlgDevSeg');
  const on = seg && seg.querySelector('.qseg-btn.on');
  const v = on ? on.getAttribute('data-thdev') : '';
  return (v === 'all' || v === 'selected') ? v : 'inherit';
}
function thDlgDevIds(){
  const box = document.getElementById('thDlgDevBox');
  if(!box) return [];
  if(box._thdev){
    const st = THDEV.getState(box);
    return Array.isArray(st.ids) ? st.ids : [];
  }
  // 设备列表还在异步读取时（控件尚未 mount），返回本轮的种子勾选，
  // 否则「打开即被判成脏」「保存时把已选设备清空」。
  return Array.isArray(box._thdevPendingIds) ? box._thdevPendingIds.slice() : [];
}
function thDlgDevSet(scope, ids, animate){
  const sc = (scope === 'all' || scope === 'selected') ? scope : 'inherit';
  const seg = document.getElementById('thDlgDevSeg');
  if(seg){
    seg.querySelectorAll('.qseg-btn').forEach(b => b.classList.toggle('on', b.getAttribute('data-thdev') === sc));
    if(typeof syncTabIndicator === 'function'){
      syncTabIndicator(seg, { variant:'seg', activeSel:'.qseg-btn.on', keyAttr:'data-thdev', animate: !!animate });
    }
  }
  const box = document.getElementById('thDlgDevBox');
  if(box){
    box.hidden = sc !== 'selected';
    if(sc === 'selected'){
      const seed = (ids || []).slice();
      THDEV.mount(box, { hideAll: true, onChange: () => thDlgValidate() });
      THDEV.setState(box, 'selected', seed);
      thSyncDevAutoRefresh();
      THDEV.sync({ silent: true });
    }else{
      thSyncDevAutoRefresh();
    }
  }
  thDlgValidate();
}
function thOpenDlg(i){
  const mask = document.getElementById('thDlgMask');
  if(!mask) return;
  thState.dlgIdx = i;
  const p = (i >= 0 && thState.profiles[i]) ? thState.profiles[i] : {
    id:'', name:'', host:'', mode: (thState.presets[1] && thState.presets[1].mode) || 'bad',
  };
  document.getElementById('thDlgTitle').textContent = i >= 0 ? QI18N.t('tw.edit_th') : QI18N.t('tw.new_th');
  { const ob = document.getElementById('thDlgOk'); if(ob) ob.textContent = i >= 0 ? QI18N.t('common.save') : QI18N.t('fx.add'); }
  document.getElementById('thName').value = p.name || '';
  // 匹配维度：host / path；旧数据的 url（主机+路径）作为第三项保留，能原样编辑回去。
  const mtSel = document.getElementById('thMatch');
  const legacyUrl = p.match === 'url';
  let optUrl = document.getElementById('thMatchUrlOpt');
  if(legacyUrl && !optUrl){
    optUrl = document.createElement('option');
    optUrl.id = 'thMatchUrlOpt'; optUrl.value = 'url'; optUrl.textContent = QI18N.t('tw.match_url_legacy');
    mtSel.appendChild(optUrl);
  }
  if(!legacyUrl && optUrl) optUrl.remove();
  mtSel.value = legacyUrl ? 'url' : (p.match === 'path' ? 'path' : 'host');
  document.getElementById('thHost').value = p.host || '';
  document.getElementById('thPath').value = p.path || '';
  const wc = document.getElementById('thWildcard');
  if(wc) wc.checked = !(p.wildcard === false);
  const sel = document.getElementById('thMode');
  sel.innerHTML = (thState.presets || []).map(x =>
    '<option value="' + x.mode + '"' + (x.mode === p.mode ? ' selected' : '') + '>' + esc(x.name) + '</option>')
    .join('') + '<option value="delay"' + (p.mode === 'delay' ? ' selected' : '') + '>' + esc(QI18N.t('tm.th_delay')) + '</option>'
    + '<option value="mindur"' + (p.mode === 'mindur' ? ' selected' : '') + '>' + esc(QI18N.t('tm.th_mindur')) + '</option>'
    + '<option value="custom"' + (p.mode === 'custom' ? ' selected' : '') + '>' + esc(QI18N.t('common.custom')) + '</option>';
  // 目标设备：老数据没有这个字段 ⇒ 「跟随全局」，语义与改动前一致。
  thDlgDevSet(p.deviceScope, p.deviceIds, false);
  thDlgSync(p);
  // ：打开即记录基线 —— 脏 = 当前表单 ≠ 基线（Ctrl+S / ✕ 都按它判断）
  thState.dlgBase = JSON.stringify(thDlgRead());
  mask.classList.add('show');
  const nm = document.getElementById('thName');
  if(nm) nm.focus();
}
// 通配符开关的文案（与重写规则编辑器 syncWildText 同款）。
function thSyncWildText(){
  const b = document.getElementById('thWildcard'), t = document.getElementById('thWildText');
  if(t) t.textContent = (b && !b.checked) ? QI18N.t('fcp.wildcard_off') : QI18N.t('sc.wildcard_on');
}
function thDlgSync(p){
  const mode = document.getElementById('thMode').value;
  const pre = thPresetOf(mode);
  const cur = thSpecsOf(p || { mode });
  const up = pre ? pre.up : cur.up;
  const down = pre ? pre.down : cur.down;
  const custom = mode === 'custom';
  const delayMode = mode === 'delay';
  const minDurMode = mode === 'mindur';
  // 丢包是规则级字段：只有自定义模式显示（预设走内置值；延迟放行/最小耗时都不掷丢包）。
  const lossRow = document.getElementById('thLossRow');
  if(lossRow) lossRow.style.display = custom ? 'flex' : 'none';
  if(custom){
    const li = document.getElementById('thLoss');
    if(li) li.value = Math.round(thLossOf(p || {}) * 1000) / 10;
  }
  // 匹配维度：域名只出主机框；路径出路径框 + 通配符开关；
  // 旧「域名+路径」两个框都出（只为编辑既有数据）。通配符只管路径。
  const mtVal = (document.getElementById('thMatch') || {}).value || 'host';
  const hostEl = document.getElementById('thHost');
  const pathEl = document.getElementById('thPath');
  const wildRow = document.getElementById('thWildRow');
  const showHost = mtVal !== 'path';
  const showPath = mtVal !== 'host';
  if(hostEl){ hostEl.style.display = showHost ? '' : 'none'; hostEl.placeholder = QI18N.t('tw.host_ph'); }
  if(pathEl){ pathEl.style.display = showPath ? '' : 'none'; pathEl.placeholder = QI18N.t('tw.path_ph'); }
  if(wildRow) wildRow.style.display = showPath ? 'flex' : 'none';
  thSyncWildText();
  const downCard = document.getElementById('thDownCard'), upCard = document.getElementById('thUpCard');
  // 最小耗时只有一个字段 ⇒ 只渲一张卡（flex:1 自然占满两列），右卡隐藏。
  upCard.style.display = minDurMode ? 'none' : '';
  if(minDurMode){
    downCard.innerHTML = '<div class="thcard-h">' + esc(QI18N.t('tm.th_mindur')) + '</div>' + thDelayInputs('mindur', thMinDurOf(p || {}), QI18N.t('tw.duration_lbl'));
  } else if(delayMode){
    const d = thDelaysOf(p || {});
    downCard.innerHTML = '<div class="thcard-h">' + esc(QI18N.t('tw.dir_resp')) + '</div>' + thDelayInputs('resp', d.resp);
    upCard.innerHTML = '<div class="thcard-h">' + esc(QI18N.t('tw.dir_req')) + '</div>' + thDelayInputs('req', d.req);
  } else {
    downCard.innerHTML = '<div class="thcard-h">' + esc(QI18N.t('tw.dir_down')) + '</div>' + (custom ? thSpecInputs('down', down) : thSpecText(down));
    upCard.innerHTML = '<div class="thcard-h">' + esc(QI18N.t('tw.dir_up')) + '</div>' + (custom ? thSpecInputs('up', up) : thSpecText(up));
  }
  const tip = document.getElementById('thTip');
  if(tip) tip.textContent = delayMode
    ? QI18N.t('tw.hint_delay')
    : (minDurMode ? QI18N.t('tw.hint_mindur') : QI18N.t('tw.hint_bw'));
  thDlgValidate();
}
function thSpecInputs(dir, s){
  const mb = k => (Math.round((+k || 0) / 10) / 100);
  return '<div class="throw"><span>' + esc(QI18N.t('tm.th_bw')) + '</span>'
    + '<input class="thnum" data-thf="' + dir + '.minKbps" type="number" min="0" step="0.01" value="' + mb(s.minKbps) + '">'
    + '<span>~</span><input class="thnum" data-thf="' + dir + '.maxKbps" type="number" min="0" step="0.01" value="' + mb(s.maxKbps) + '">'
    + '<span>Mbps</span></div>'
    + '<div class="throw"><span>' + esc(QI18N.t('tm.th_lat')) + '</span><input class="thnum" data-thf="' + dir + '.latencyMs" type="number" min="0" step="10" value="'
    + (+s.latencyMs || 0) + '"><span>ms</span></div>';
}
// 延迟放行：两格相等即固定值；快捷 chips 同时填两格。
function thDelayInputs(dir, d, label){
  const mn = Math.max(0, Math.round(+((d && d.minMs) || 0)));
  const mx = Math.max(mn, Math.round(+((d && d.maxMs) || 0)));
  const chips = [1000, 3000, 5000, 10000].map(v =>
    '<button class="thchip" data-thq="' + dir + ':' + v + '" type="button">' + (v / 1000) + 's</button>').join('');
  return '<div class="throw"><span>' + (label || QI18N.t('tm.th_lat')) + '</span>'
    + '<input class="thnum wsm" data-thd="' + dir + '.minMs" type="number" min="0" max="300000" step="100" value="' + mn + '">'
    + '<span>~</span>'
    + '<input class="thnum wsm" data-thd="' + dir + '.maxMs" type="number" min="0" max="300000" step="100" value="' + mx + '">'
    + '<span>ms</span></div>'
    + '<div class="thchips">' + chips + '</div>';
}
function thDelaysOf(p){
  const z = { minMs:0, maxMs:0 };
  return { req: (p && p.reqDelay) || z, resp: (p && p.respDelay) || z };
}
function thMinDurOf(p){
  return (p && p.minDuration) || { minMs:0, maxMs:0 };
}
// 丢包是规则级字段：优先读 p.loss，旧配置回落到 up/down 较大者（与后端 LossRate 同口径）。
// 列表「匹配」列：带维度前缀，一眼分清是域名还是路径。
function thMatchText(p){
  if(!p) return '';
  if(p.match === 'path') return QI18N.t('tw.path_prefix', { v: p.path || '' });
  if(p.match === 'url') return QI18N.t('tw.url_prefix', { v: (p.host || '') + (p.path || '') });
  return QI18N.t('tw.host_prefix', { v: p.host || '' });
}
function thLossOf(p){
  if(p && +p.loss > 0) return Math.min(1, +p.loss);
  const sp = thSpecsOf(p || {});
  return Math.min(1, Math.max(+sp.up.loss || 0, +sp.down.loss || 0));
}
function thDlgValidate(){
  const okBtn = document.getElementById('thDlgOk');
  if(!okBtn) return;
  const host = ((document.getElementById('thHost') || {}).value || '').trim();
  const path = ((document.getElementById('thPath') || {}).value || '').trim();
  const mode = (document.getElementById('thMode') || {}).value || '';
  const match = (document.getElementById('thMatch') || {}).value || 'host';
  // 域名：域名必填；路径：路径必填且主机不参与；旧「域名+路径」：两个都必填。
  // 路径 / 旧 url 都只允许延迟类（带宽与每块延迟在连接层，无法按路径）。
  let bad;
  let reason = '';
  if(match === 'path'){
    bad = !path || (mode !== 'delay' && mode !== 'mindur');
  } else if(match === 'url'){
    bad = !host || !path || (mode !== 'delay' && mode !== 'mindur');
  } else {
    bad = !host;
  }
  if(mode === 'custom'){
    const mn = document.querySelector('[data-thf="up.minKbps"]');
    const mx = document.querySelector('[data-thf="up.maxKbps"]');
    if(mn && mx && (parseFloat(mn.value) || 0) > (parseFloat(mx.value) || 0)) bad = true;
    const dn = document.querySelector('[data-thf="down.minKbps"]');
    const dx = document.querySelector('[data-thf="down.maxKbps"]');
    if(dn && dx && (parseFloat(dn.value) || 0) > (parseFloat(dx.value) || 0)) bad = true;
  }
  if(mode === 'delay'){
    const num = (k) => {
      const el = document.querySelector('[data-thd="' + k + '"]');
      const v = el ? parseInt(el.value, 10) : 0;
      return isFinite(v) ? v : 0;
    };
    const r0 = num('req.minMs'), r1 = num('req.maxMs');
    const s0 = num('resp.minMs'), s1 = num('resp.maxMs');
    if(r0 < 0 || r1 < 0 || s0 < 0 || s1 < 0) bad = true;
    if(r0 > r1 || s0 > s1) bad = true;
    if(r0 === 0 && r1 === 0 && s0 === 0 && s1 === 0) bad = true;
  }
  if(mode === 'mindur'){
    const num = (k) => {
      const el = document.querySelector('[data-thd="' + k + '"]');
      const v = el ? parseInt(el.value, 10) : 0;
      return isFinite(v) ? v : 0;
    };
    const a = num('mindur.minMs'), b = num('mindur.maxMs');
    if(a < 0 || b < 0) bad = true;
    if(a > b) bad = true;
    if(a === 0 && b === 0) bad = true;
  }

  if(mode === 'custom'){
    const li = document.getElementById('thLoss');
    const lv = li ? parseFloat(li.value) : 0;
    if(!isFinite(lv) || lv < 0 || lv > 100) bad = true;
  }
  // 指定设备却一台都没勾 ⇒ 保存也不会生效，直接拦住并说明原因。
  if(thDlgDevScope() === 'selected' && !thDlgDevIds().length){
    bad = true;
    reason = QI18N.t('tw.err_pick_device');
  }
  if(typeof setBtnDisabled === 'function') setBtnDisabled(okBtn, bad, bad ? (reason || QI18N.t('tw.invalid_params')) : '');
  else okBtn.disabled = bad;
}
function thDlgRead(){
  const mode = document.getElementById('thMode').value;
  // 匹配维度：域名 / 路径二选一；旧数据的 url（主机+路径）原样保留。
  const mv = (document.getElementById('thMatch') || {}).value || 'host';
  const match = (mv === 'path' || mv === 'url') ? mv : 'host';
  const out = {
    id:'', name: (document.getElementById('thName').value || '').trim(),
    host: match === 'path' ? '' : (document.getElementById('thHost').value || '').trim(),
    match,
    path: match === 'host' ? '' : (document.getElementById('thPath').value || '').trim(), mode,
    up: { minKbps:0, maxKbps:0, latencyMs:0, loss:0 },
    down: { minKbps:0, maxKbps:0, latencyMs:0, loss:0 },
    loss: 0,
    reqDelay: { minMs:0, maxMs:0 },
    respDelay: { minMs:0, maxMs:0 },
    minDuration: { minMs:0, maxMs:0 },
  };
  // 通配符只管路径维度；域名规则不写这个字段（缺省 = 开）
  const wcEl = document.getElementById('thWildcard');
  if(match !== 'host' && wcEl) out.wildcard = !!wcEl.checked;
  // 设备范围：跟随全局 / 全部设备 / 指定设备；只有「指定设备」才带白名单。
  const devScope = thDlgDevScope();
  out.deviceScope = devScope;
  out.deviceIds = devScope === 'selected' ? thDlgDevIds() : [];
  if(mode === 'delay'){
    const readDelay = (dir) => {
      const g = f => {
        const el = document.querySelector('[data-thd="' + dir + '.' + f + '"]');
        const v = el ? parseInt(el.value, 10) : 0;
        return isFinite(v) ? Math.max(0, Math.min(300000, v)) : 0;
      };
      const mn = g('minMs');
      let mx = g('maxMs');
      if(mx < mn) mx = mn;
      return { minMs: mn, maxMs: mx };
    };
    out.reqDelay = readDelay('req');
    out.respDelay = readDelay('resp');
    return out;
  }
  if(mode === 'mindur'){
    const g = f => {
      const el = document.querySelector('[data-thd="mindur.' + f + '"]');
      const v = el ? parseInt(el.value, 10) : 0;
      return isFinite(v) ? Math.max(0, Math.min(300000, v)) : 0;
    };
    const mn = g('minMs');
    let mx = g('maxMs');
    if(mx < mn) mx = mn;
    out.minDuration = { minMs: mn, maxMs: mx };
    return out;
  }

  if(mode === 'custom'){
    const read = (dir) => {
      const g = f => {
        const el = document.querySelector('[data-thf="' + dir + '.' + f + '"]');
        const v = el ? parseFloat(el.value) : 0;
        return isFinite(v) ? v : 0;
      };
      return {
        minKbps: Math.max(0, g('minKbps')) * 1000,
        maxKbps: Math.max(0, g('maxKbps')) * 1000,
        latencyMs: Math.max(0, Math.round(g('latencyMs'))),
        loss: 0,
      };
    };
    out.up = read('up'); out.down = read('down');
    const li = document.getElementById('thLoss');
    const lv = li ? parseFloat(li.value) : 0;
    out.loss = Math.min(1, Math.max(0, (isFinite(lv) ? lv : 0) / 100));
  }
  return out;
}
// 保存：Ctrl+S = 保存不关窗；底部「保存」按钮 = 保存并关窗。
// 先落盘、成功再关：PUT 失败时保留弹窗与已填内容，绝不「看着关了、其实没存」。
async function thDlgSave(opts){
  const keepOpen = !!(opts && opts.close === false);
  const p = thDlgRead();
  // ：路径维度的 host 就该是空的（主机不参与）⇒ 必填项按维度判，
  // 不能再一律要求域名（否则「路径」规则永远存不进去）。三分支与 thDlgValidate 对齐。
  if(p.match === 'path'){
    if(!p.path){ toast(QI18N.t('tw.path_req')); return; }
  } else if(p.match === 'url'){
    if(!p.host){ toast(QI18N.t('tw.host_req')); return; }
    if(!p.path){ toast(QI18N.t('tw.path_req')); return; }
  } else if(!p.host){
    toast(QI18N.t('tw.host_req')); return;
  }
  if(p.deviceScope === 'selected' && !(p.deviceIds || []).length){
    toast(QI18N.t('tw.pick_one_dev')); return;
  }
  const i = thState.dlgIdx;
  // 失败回滚用：整份 profiles 快照（一条规则里含多组数值，逐字段回滚容易漏）
  const backup = JSON.parse(JSON.stringify(thState.profiles));
  const backupSel = thState.sel, backupEnabled = thState.enabled;
  // 列表原本是空的 ⇒ 用户从未启用过任何规则：加第一条时保持总开关关闭，
  // 否则会出现「界面一直显示已禁用、保存后却立刻开始限速」。
  if(i < 0 && thState.profiles.length === 0) thState.enabled = false;
  if(i >= 0){ p.id = (thState.profiles[i] && thState.profiles[i].id) || thNewId(); thState.profiles[i] = p; }
  else { p.id = thNewId(); thState.profiles.push(p); thState.sel = thState.profiles.length - 1; }

  const res = await thPut();
  if(!res.ok){
    thState.profiles = backup; thState.sel = backupSel; thState.enabled = backupEnabled;
    thSyncTopIcon();
    if(THROTTLE_WIN_PAGE) thRender();
    toast(QI18N.t('tm.save_fail_msg', { msg: res.msg || '' }));
    return;
  }
  thSyncTopIcon();
  if(THROTTLE_WIN_PAGE) thRender();
  // 保存后保留编辑态：Ctrl+S 连按不会变成「又新建一条」
  if(i < 0){
    thState.dlgIdx = thState.profiles.findIndex(x => x && x.id === p.id);
    const tt = document.getElementById('thDlgTitle');
    if(tt) tt.textContent = QI18N.t('tw.edit_th');
    const ob = document.getElementById('thDlgOk');
    if(ob) ob.textContent = QI18N.t('common.save');
  }
  thState.dlgBase = JSON.stringify(thDlgRead());
  toast(QI18N.t('fx.saved'));
  if(!keepOpen) thCloseDlgNow();
}
// 无询问关闭（保存成功 / 确认放弃之后走这里）
function thCloseDlgNow(){
  const mask = document.getElementById('thDlgMask');
  if(mask) mask.classList.remove('show');
  thState.dlgIdx = -1;
  thState.dlgBase = '';
  thSyncDevAutoRefresh();
}
// 脏 = 当前表单 ≠ 打开/保存时的基线
function thDlgDirty(){
  const mask = document.getElementById('thDlgMask');
  if(!mask || !mask.classList.contains('show')) return false;
  if(!thState.dlgBase) return false;
  return JSON.stringify(thDlgRead()) !== thState.dlgBase;
}
// 关闭入口（✕ / 取消 / 点遮罩 / Esc）：有未保存改动先确认
async function requestCloseThDlg(){
  const mask = document.getElementById('thDlgMask');
  if(!mask || !mask.classList.contains('show')) return;
  if(!thDlgDirty()){ thCloseDlgNow(); return; }
  const ok = await openConfirm({ text: QI18N.t('common.unsaved_confirm'), okText: QI18N.t('common.discard_and_close') });
  if(ok) thCloseDlgNow();
}
// ---- 导入 / 导出 ----
function thImport(){
  const f = document.getElementById('thFile');
  if(f) f.click();
}
async function thOnFile(ev){
  const f = ev.target.files && ev.target.files[0];
  ev.target.value = '';
  if(!f) return;
  try{
    const txt = await f.text();
    // 走后端导入：与新建弹窗同一套校验（域名必填），避免前端各写一份口径。
    const r = await fetch(CORE + '/api/throttle/import', {
      method:'POST', headers:{ 'Content-Type':'application/json' }, body: txt,
    });
    const j = await r.json().catch(() => null);
    if(!r.ok){
      toast(QI18N.t('tw.import_fail_msg', { msg: (j && j.message) || ('HTTP ' + r.status) }));
      return;
    }
    await thFetch();
    thClampSel();
    thSyncTopIcon(); thRender();
    toast(QI18N.t('tw.imported_n_rules', { n: thState.profiles.length }));
  }catch(e){ toast(QI18N.t('tw.import_fail_msg', { msg: QI18N.t('rl.invalid_json_file') })); }
}
function thExport(idxsArg){
  const idxs = Array.isArray(idxsArg)
    ? idxsArg.filter(n => Number.isInteger(n) && n >= 0 && n < thState.profiles.length)
    : thVisibleSelectedIdxs();
  if(idxs.length > 0 && idxs.length < thState.profiles.length){
    const sorted = Array.from(new Set(idxs)).sort((a, b) => a - b);
    const picked = sorted.map(i => thState.profiles[i]);
    const actIdx = sorted.indexOf(thState.index);
    const payload = {
      enabled: !!thState.enabled,
      index: actIdx >= 0 ? actIdx : (picked.length ? 0 : -1),
      deviceScope: thState.deviceScope === 'selected' ? 'selected' : 'all',
      deviceIds: Array.isArray(thState.deviceIds) ? thState.deviceIds.slice() : [],
      profiles: picked,
    };
    const txt = JSON.stringify(payload, null, 2);
    qingDownload('qing-throttle.json', new Blob([txt], { type:'application/json' }));
    toast(QI18N.t('mr.exported_n', { n: picked.length }));
    return;
  }
  fetch(CORE + '/api/throttle/export?native=1', { cache:'no-store' })
    .then(r => r.ok ? r.text() : Promise.reject(new Error('HTTP ' + r.status)))
    .then(txt => { qingDownload('qing-throttle.json', new Blob([txt], { type:'application/json' })); toast(QI18N.t('tw.exported_n_rules', { n: thState.profiles.length })); })
    .catch(() => toast(QI18N.t('common.export_failed')));
}
// ---- 窗口交互绑定 + 快捷键 ----
async function thDeleteBatch(ids){
  const idxs = Array.from(new Set((ids || []).map(x => parseInt(x, 10)).filter(n => Number.isInteger(n) && n >= 0 && n < thState.profiles.length))).sort((a, b) => b - a);
  if(!idxs.length) return;
  if(idxs.length === 1){ thState.sel = idxs[0]; thRowAct('del'); return; }
  const ok = await openConfirm({ text: QI18N.t('tw.del_n_th', { n: idxs.length }), okText: QI18N.t('common.delete') });
  if(!ok) return;
  const activeProfile = (thState.index >= 0 && thState.profiles[thState.index]) ? thState.profiles[thState.index] : null;
  idxs.forEach(i => thState.profiles.splice(i, 1));
  if(activeProfile){
    const ni = thState.profiles.indexOf(activeProfile);
    thState.index = ni >= 0 ? ni : (thState.profiles.length ? 0 : -1);
  } else {
    thState.index = thState.profiles.length ? 0 : -1;
  }
  if(!thState.profiles.length) thState.enabled = false;
  thState.sel = -1;
  if(window.QLIST && QLIST.clearSelected) QLIST.clearSelected('thRows');
  thAfterChange(QI18N.t('rl.deleted_n_rules', { n: idxs.length }));
}

function thBindWin(){
  qlistAttach('thRows');
  if(window.QLIST && QLIST.bindRows){
    QLIST.bindRows('thRows', {
      multi: true,
      getId: tr => tr.getAttribute('data-i') || '',
      onChange: (_, primary) => { thState.sel = primary !== '' ? parseInt(primary, 10) : -1; },
      onEnter: id => { const i = parseInt(id, 10); if(Number.isInteger(i) && i >= 0) thOpenDlg(i); },
      onDelete: ids => thDeleteBatch(ids)
    });
  }
  const en = document.getElementById('thEnabled');
  if(en) en.onchange = async () => {
    const next = !!en.checked;
    // 先取服务端最新配置再写回，防止切总开关时拿陈旧快照覆盖目标设备或规则。
    if(!(await thFetch())){
      en.checked = thShownEnabled();
      toast(QI18N.t('tm.read_cfg_retry'));
      return;
    }
    if(next && !thState.profiles.length){
      en.checked = false;
      toast(QI18N.t('tw.no_rules_add'));
      return;
    }
    thState.enabled = next;
    if(thState.enabled && thState.index < 0) thState.index = 0;
    thAfterChange();
  };
  const bn = document.getElementById('thNew'); if(bn) bn.onclick = () => thOpenDlg(-1);
  const bi = document.getElementById('thImport'); if(bi) bi.onclick = thImport;
  const be = document.getElementById('thExport'); if(be) be.onclick = thExport;
  const bf = document.getElementById('thFile'); if(bf) bf.onchange = thOnFile;
  const ok = document.getElementById('thDlgOk'); if(ok) ok.onclick = () => thDlgSave({ close: true });
  const ca = document.getElementById('thDlgCancel'); if(ca) ca.onclick = requestCloseThDlg;
  const cx = document.getElementById('thDlgClose'); if(cx) cx.onclick = requestCloseThDlg;
  const mask = document.getElementById('thDlgMask');
  if(mask) mask.onclick = (e) => { if(e.target === mask) requestCloseThDlg(); };
  // Ctrl+S：保存不关窗（全应用统一口径）
  QSAVE.register('thDlg', function(){
    const m = document.getElementById('thDlgMask');
    return !!(m && m.classList.contains('show'));
  }, function(){ thDlgSave({ close: false }); });
  const mode = document.getElementById('thMode');
  // 切模式时把「正在编辑的那条」传回去：否则从「自定义」切到预设再切回来，
  // 已经填好的自定义数值会被空白卡片覆盖（用户会以为输入丢了）。
  if(mode) mode.onchange = () => thDlgSync(thState.dlgIdx >= 0 ? thState.profiles[thState.dlgIdx] : null);
  // 切到「路径」（或旧的域名+路径）时把模式收窄到延迟类（带宽/每块延迟按连接生效，无法按路径）。
  const mt = document.getElementById('thMatch');
  if(mt) mt.onchange = () => {
    if(mt.value === 'path' || mt.value === 'url'){
      const sel = document.getElementById('thMode');
      if(sel && sel.value !== 'delay' && sel.value !== 'mindur') sel.value = 'delay';
    }
    thDlgSync(thState.dlgIdx >= 0 ? thState.profiles[thState.dlgIdx] : null);
  };
  const wcb = document.getElementById('thWildcard');
  if(wcb) wcb.onchange = thSyncWildText;
  // 目标设备：三态分段（跟随全局 / 全部设备 / 指定设备）+ 仅「指定设备」时显示多选容器。
  const devSeg = document.getElementById('thDlgDevSeg');
  if(devSeg) devSeg.addEventListener('click', (e) => {
    const b = e.target.closest ? e.target.closest('.qseg-btn') : null;
    if(!b) return;
    const v = b.getAttribute('data-thdev');
    thDlgDevSet(v, v === 'selected' ? thDlgDevIds() : [], true);
  });
  thBindDevPop();
  ['thName', 'thHost', 'thPath', 'thLoss'].forEach(id => { const el = document.getElementById(id); if(el) el.oninput = thDlgValidate; });
  document.addEventListener('input', (e) => {
    const ds = (e.target && e.target.dataset) || null;
    if(ds && (ds.thf || ds.thd)) thDlgValidate();
  });
  // 快捷值 1s / 3s / 5s / 10s：同时填两格（卡片是 innerHTML 重建的，用事件委托绑定）
  document.addEventListener('click', (e) => {
    const b = (e.target && e.target.closest) ? e.target.closest('.thchip') : null;
    if(!b) return;
    const q = (b.getAttribute('data-thq') || '').split(':');
    const dir = q[0], v = q[1];
    const mn = document.querySelector('[data-thd="' + dir + '.minMs"]');
    const mx = document.querySelector('[data-thd="' + dir + '.maxMs"]');
    if(mn) mn.value = v;
    if(mx) mx.value = v;
    b.parentNode.querySelectorAll('.thchip').forEach(x => x.classList.toggle('on', x === b));
    thDlgValidate();
  });
  // 主窗口右键「添加规则」会写 localStorage 信号：窗口**已经开着**时靠这个事件弹新建框
  // （窗口是独立 WebView，主窗口没法直接调它的函数 —— 与脚本菜单同一套 relay 思路）。
  window.addEventListener('storage', (e) => {
    if(e.key !== 'qing.throttle.add' || e.newValue !== '1') return;
    try{ localStorage.removeItem('qing.throttle.add'); }catch(err){}
    thOpenDlg(-1);
  });
}
function thBindKeys(){
  if(!THROTTLE_WIN_PAGE) return;
  document.addEventListener('keydown', (e) => {
    if(e.target && e.target.closest && e.target.closest('input,textarea,select,[contenteditable]')) return;
    const ctrl = e.ctrlKey || e.metaKey;
    let hit = true;
    if(ctrl && !e.shiftKey && (e.key === 'n' || e.key === 'N')) thRowAct('new');
    else if(ctrl && !e.shiftKey && (e.key === 'd' || e.key === 'D')) thRowAct('dup');
    else if(ctrl && !e.shiftKey && e.key === 'Enter') thRowAct('edit');
    // Delete 已由 QLIST.bindRows('thRows') 统一处理（支持多选批量删除）
    else if(e.key === ' ' || e.key === 'Spacebar') thRowAct('toggle');
    else if(ctrl && e.key === 'ArrowUp') thRowAct('up');
    else if(ctrl && e.key === 'ArrowDown') thRowAct('down');
    else if(ctrl && !e.shiftKey && (e.key === 'i' || e.key === 'I')) thImport();
    else if(ctrl && !e.shiftKey && (e.key === 'e' || e.key === 'E')) thRowAct('export');
    else hit = false;
    if(hit) e.preventDefault();
  });
  if(window.LAYER && LAYER.regEsc){
    LAYER.regEsc({
      id: 'thDlgEsc',
      priority: 50,
      isOpen: () => {
        const pop = document.getElementById('thDevPop');
        if(pop && pop.classList.contains('on')) return true;
        const mask = document.getElementById('thDlgMask');
        return !!(mask && mask.classList.contains('show'));
      },
      onEscape: () => {
        const pop = document.getElementById('thDevPop');
        if(pop && pop.classList.contains('on')){ thCloseDevPop(); return; }
        const mask = document.getElementById('thDlgMask');
        if(mask && mask.classList.contains('show')) requestCloseThDlg();
      }
    });
  }
}
async function thInit(){
  if(!THROTTLE_WIN_PAGE && !isMainWinPage()) return;
  await thFetch();
  if(THROTTLE_WIN_PAGE){
    thResetColumnStateOnce();
    THDEV.load().then(() => thRender());   // 设备名到位后补一次渲染（「设备」列的 data-tip 才有名字）
    thRender(); thBindWin(); thBindKeys();
    window.addEventListener('focus', () => {
      THDEV.sync({ silent: true });
      const mask = document.getElementById('thDlgMask');
      if(mask && mask.classList.contains('show')) return;   // 正在编辑，别覆盖输入
      thFetch().then(() => { thClampSel(); thRender(); thSyncTopIcon(); });
    });
    window.addEventListener('qing:win-vis', (ev) => {
      const hidden = !!(ev && ev.detail && ev.detail.hidden);
      if(hidden){
        thStopDevAutoRefresh();
        return;
      }
      if(thDevPickerVisible()){
        THDEV.sync({ silent: true });
        thStartDevAutoRefresh();
      }
    });
    let openAdd = false;
    try{ openAdd = localStorage.getItem('qing.throttle.add') === '1'; localStorage.removeItem('qing.throttle.add'); }catch(e){}
    thSyncTopIcon();
    if(openAdd) thOpenDlg(-1);
    // 与其它子窗一致：内容就绪后淡出整页启动遮罩 #bootMask，否则窗口能被打开却整页显示白屏。
    if(typeof hideBootMask === 'function') hideBootMask();
  } else {
    bindThrottleIcon();
    thSyncTopIcon();
    // 另一个窗口可能改过配置 ⇒ 回到主窗口时刷新一次图标状态
    // （只更新图标；真正的写操作前 thToggleEnabled 还会再取一次）。
    window.addEventListener('focus', () => { thFetch().then(() => thSyncTopIcon()); });
    // 网速限制快捷键已统一收编至 QSC（shortcuts_registry.js）
  }
  if(typeof window.subscribeConfigChanges === 'function'){
    window.subscribeConfigChanges(['throttle'], () => {
      if(THROTTLE_WIN_PAGE){
        const mask = document.getElementById('thDlgMask');
        if(mask && mask.classList.contains('show') && thDlgDirty()){
          toast(QI18N.t('tw.updated_no_override'));
          return;
        }
        thFetch().then(() => { thClampSel(); thRender(); thSyncTopIcon(); });
      }else{
        thFetch().then(() => thSyncTopIcon());
      }
    });
  }
}

function bindMcpWin(){
  if(!MCP_WIN_PAGE) return;
// ：AI 独立功能的页内弹窗关闭按钮
const _mcpAiDlgClose = document.getElementById('mcpAiDlgClose'); if(_mcpAiDlgClose) _mcpAiDlgClose.onclick = mcpAiDlgClose;
const _mcpAiOvl = document.getElementById('mcpAiOverlay'); if(_mcpAiOvl) _mcpAiOvl.onclick = mcpAiDlgClose;
  document.querySelectorAll('[data-mcp-tab]').forEach(b=>{
    b.onclick = ()=>{
      document.querySelectorAll('[data-mcp-tab]').forEach(x=>x.classList.toggle('on', x === b));
      document.querySelectorAll('[data-mcp-pane]').forEach(p=>p.classList.toggle('on', p.dataset.mcpPane === b.dataset.mcpTab));
    };
  });
  bindClassTabList(document.getElementById('mcpTabs'),'.mcp-tab','mcpTab','[data-mcp-pane]',QI18N.t('tw.mcp_mode_aria'));
  mcpWinRender();
  setInterval(()=>{ if(!document.hidden && !window.__qingWinHidden) mcpWinRender(); }, 5000);
  document.addEventListener('visibilitychange', ()=>{ if(!document.hidden && !window.__qingWinHidden) mcpWinRender(); });
  window.addEventListener('qing:win-vis', (e)=>{ if(!e || !e.detail || e.detail.visible !== false) mcpWinRender(); });
  bindMcpCopy();
  // 与其它子窗一致：内容就绪后淡出整页启动遮罩 #bootMask，否则窗口能被打开却整页显示白屏。
  if(typeof hideBootMask === 'function') hideBootMask();
}

// 复制成功时图标临时变 ✓（1.2s），不弹 toast，不挡视线。
async function mcpCopyWithFeedback(btn, text){
  if(!btn || !text) return;
  const ok = await qCopyText(text, { silent: true });
  if(ok){
    btn.classList.add('ok');
    clearTimeout(btn._okTimer);
    btn._okTimer = setTimeout(()=>btn.classList.remove('ok'), 1200);
  }else{
    toast(QI18N.t('tw.copy_clip_unavail'));
  }
}

function bindMcpCopy(){
  const cfgBtn = document.getElementById('mcpCopyCfg');
  if(cfgBtn){
    cfgBtn.onclick = ()=>{
      const code = document.getElementById('mcpHttpCode');
      mcpCopyWithFeedback(cfgBtn, code ? code.textContent : '');
    };
  }
  const epBtn = document.getElementById('mcpCopyEndpoint');
  if(epBtn){
    epBtn.onclick = ()=>{
      const ep = document.getElementById('mcpEndpointTxt');
      mcpCopyWithFeedback(epBtn, ep ? ep.textContent : '');
    };
  }
}

// ---- 访问令牌（AI 设置弹窗 MCP 分组 & 菜单快捷弹窗共享）----
async function tokFetch(){
  try{
    const r = await fetch(CORE + '/api/mcp/tokens', {headers: {Accept: 'application/json'}});
    if(!r.ok) return null;
    return await r.json();
  }catch(e){ return null; }
}
const TOK_SYNC_KEY = 'qing.tok.sync';
function signalTokenSync(){ try{ localStorage.setItem(TOK_SYNC_KEY, Date.now() + ':' + Math.random()); }catch(e){} }
async function tokSetEnabled(on){
  try{
    const r = await fetch(CORE + '/api/mcp/tokens', {
      method: 'PUT', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({enabled: !!on}),
    });
    if(!r.ok) throw new Error('HTTP ' + r.status);
    signalTokenSync();
    return true;
  }catch(e){ toast(QI18N.t('common.save_failed', { msg: e.message || e })); return false; }
}

function tokRenderListInto(list, st){
  if(!list) return;
  if(!st){ list.innerHTML = '<div class="mcp-empty">' + esc(QI18N.t('tw.read_fail_offline')) + '</div>'; return; }
  const items = st.tokens || [];
  if(!items.length){
    list.innerHTML = '<div class="mcp-empty ai-tok-empty">' + esc(QI18N.t('tw.no_tokens')) + '</div>';
    return;
  }
  list.innerHTML = items.map(t=>{
    const used = t.lastUsedAt
      ? QI18N.t('tw.token_used', { at: String(t.lastUsedAt).replace('T', ' ').slice(0, 16), n: t.useCount || 0 })
      : QI18N.t('tw.token_never');
    return '<div class="tok-item" data-tok="' + esc(t.id) + '">' +
      '<div class="t-name">' + esc(t.name || QI18N.t('rl.unnamed')) + '</div>' +
      '<div class="t-mask">' + esc(t.masked || '') + '</div>' +
      '<div class="t-used">' + esc(used) + '</div>' +
      '<div class="tok-acts">' +
        '<button class="btn sm" type="button" data-tokact="copy">' + esc(QI18N.t('common.copy')) + '</button>' +
        '<button class="btn sm danger" type="button" data-tokact="del">' + esc(QI18N.t('common.delete')) + '</button>' +
      '</div></div>';
  }).join('');
  list.querySelectorAll('[data-tokact]').forEach(btn=>{
    btn.onclick = async (e)=>{
      e.stopPropagation();
      const item = btn.closest('[data-tok]');
      const id = item && item.getAttribute('data-tok');
      if(!id) return;
      if(btn.dataset.tokact === 'copy'){
        try{
          const r = await fetch(CORE + '/api/mcp/tokens/reveal?id=' + encodeURIComponent(id), {headers: {Accept: 'application/json'}});
          const j = await r.json();
          if(!r.ok) throw new Error(j.error || ('HTTP ' + r.status));
          copyText(j.token, QI18N.t('tw.copied_token'));
        }catch(err){ toast(QI18N.t('common.copy_failed') + ': ' + (err.message || err)); }
        return;
      }
      const yes = await openConfirm({ text: QI18N.t('tw.del_token_confirm'), okText: QI18N.t('common.delete') });
      if(!yes) return;
      try{
        const r = await fetch(CORE + '/api/mcp/tokens?id=' + encodeURIComponent(id), {
          method: 'DELETE', headers: {'Content-Type': 'application/json'}, body: '{}',
        });
        if(!r.ok) throw new Error('HTTP ' + r.status);
        toast(QI18N.t('bp.deleted_one'));
        signalTokenSync();
        tokRender();
      }catch(err){ toast(QI18N.t('sc.del_fail', { msg: err.message || err })); }
    };
  });
}

let _lastTokState = null;
async function tokRender(){
  const st = await tokFetch();
  _lastTokState = st;
  const aiList = document.getElementById('aiTokList');
  if(st){
    const sc = document.getElementById('setTokenEnabled'); if(sc) sc.checked = !!st.enabled;
  }
  tokRenderListInto(aiList, st);
}
function tokRefreshLocale(){
  const aiList = document.getElementById('aiTokList');
  if(!aiList) return;
  if(_lastTokState !== null) tokRenderListInto(aiList, _lastTokState);
  else tokRender();
}
window.tokRefreshLocale = tokRefreshLocale;

function thRefreshDlgLocale(){
  const mask = document.getElementById('thDlgMask');
  if(!mask || !mask.classList.contains('show')) return;
  const i = thState.dlgIdx;
  const tt = document.getElementById('thDlgTitle');
  if(tt) tt.textContent = i >= 0 ? QI18N.t('tw.edit_th') : QI18N.t('tw.new_th');
  const ob = document.getElementById('thDlgOk');
  if(ob) ob.textContent = i >= 0 ? QI18N.t('common.save') : QI18N.t('fx.add');
  const optUrl = document.getElementById('thMatchUrlOpt');
  if(optUrl) optUrl.textContent = QI18N.t('tw.match_url_legacy');
  const sel = document.getElementById('thMode');
  if(sel){
    const curMode = sel.value || 'custom';
    sel.innerHTML = (thState.presets || []).map(x =>
      '<option value="' + x.mode + '"' + (x.mode === curMode ? ' selected' : '') + '>' + esc(x.name) + '</option>')
      .join('') + '<option value="delay"' + (curMode === 'delay' ? ' selected' : '') + '>' + esc(QI18N.t('tm.th_delay')) + '</option>'
      + '<option value="mindur"' + (curMode === 'mindur' ? ' selected' : '') + '>' + esc(QI18N.t('tm.th_mindur')) + '</option>'
      + '<option value="custom"' + (curMode === 'custom' ? ' selected' : '') + '>' + esc(QI18N.t('common.custom')) + '</option>';
    sel.value = curMode;
    if(typeof qsSyncEl === 'function') qsSyncEl(sel);
  }
  const snap = thDlgRead();
  thDlgSync(snap);
}
window.thRefreshDlgLocale = thRefreshDlgLocale;

async function aiTokCreate(){
  const inp = document.getElementById('aiTokName');
  const name = inp ? inp.value.trim() : '';
  if(!name){ toast(QI18N.t('tw.fill_name')); if(inp) inp.focus(); return; }
  try{
    const r = await fetch(CORE + '/api/mcp/tokens', {
      method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({name: name}),
    });
    const j = await r.json();
    if(!r.ok) throw new Error(j.error || ('HTTP ' + r.status));
    if(inp) inp.value = '';
    toast(QI18N.t('tw.token_created'));
    signalTokenSync();
    tokRender();
    if(j.token) copyText(j.token, QI18N.t('tw.copied_token_keep'));
  }catch(e){ toast(QI18N.t('tw.create_fail', { msg: e.message || e })); }
}

let _tokSettingsBound = false;
function bindTokenSettings(){
  if(_tokSettingsBound) return;
  _tokSettingsBound = true;
  const cb = document.getElementById('setTokenEnabled');
  if(cb){
    cb.onchange = async ()=>{
      const ok = await tokSetEnabled(cb.checked);
      if(!ok){ cb.checked = !cb.checked; return; }
      toast(cb.checked ? QI18N.t('tw.token_enabled') : QI18N.t('tw.token_disabled'));
    };
  }
  const aiCreateBtn = document.getElementById('aiTokCreateBtn');
  if(aiCreateBtn) aiCreateBtn.onclick = aiTokCreate;
  const aiNameInp = document.getElementById('aiTokName');
  if(aiNameInp) aiNameInp.addEventListener('keydown', (e)=>{ if(e.key === 'Enter'){ e.preventDefault(); aiTokCreate(); } });

  window.addEventListener('storage', (e)=>{
    if(!e || e.key !== TOK_SYNC_KEY) return;
    tokFetch().then(st=>{
      const c = document.getElementById('setTokenEnabled');
      if(c && st) c.checked = !!st.enabled;
    });
    if(document.getElementById('aiTokList')) tokRender();
    if(typeof MCP_WIN_PAGE !== 'undefined' && MCP_WIN_PAGE && typeof mcpWinRender === 'function'){
      mcpWinRender();
    }
  });
  tokFetch().then(st=>{ const c = document.getElementById('setTokenEnabled'); if(c && st) c.checked = !!st.enabled; });
}
