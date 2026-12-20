
/* ==================== 拦截器（镜像 / 脚本）—— ====================
   两类规则形状相同（一条匹配表达式 + 一个「做什么」），所以共用一张表，
   用顶部页签切种类；后端见 internal/proxy/ext.go，接口 /api/interceptors。

   三条与后端约定对齐的硬规则：
     ① 匹配条件**必填**：空表达式的规则在后端会被 400 拒掉（全新功能没有旧字段可回退），
        所以界面上也要求必填，避免「存下去了但永远不生效」；
     ② 保存走**局部更新**契约：只提交这次真正改动的部分（config 或 rules），
        否则「切一下总开关」会把整个规则数组用旧快照覆盖回去；
     ③ 保存失败必须**回滚界面**：重新拉一次服务端状态再重绘，
        绝不能让界面停在「看着改好了其实没存上」的状态。 */

Object.defineProperty(window, 'ITC_KINDS', {
  get(){ return [['mirror', QI18N.t('fl.itc_mirror')], ['script', QI18N.t('fl.itc_script')]]; },
  configurable: true,
});

const itcS = {
  kind: 'mirror', cfg: null, rules: [],
  sel: new Set(), selF: new Set(), open: new Set(), openInited: false,
  anchor: null, q: '', menuBg: false, menuId: '',
  dlgId: null, dlgKind: 'mirror', promptCb: null,
};

function itcCfgKey(k){ return k === 'mirror' ? 'mirrorEnabled' : 'scriptEnabled'; }
function itcFolderKey(k){ return k === 'mirror' ? 'mirrorFolders' : 'scriptFolders'; }
function itcCfg(){
  if(!itcS.cfg) itcS.cfg = { mirrorEnabled:false, scriptEnabled:false, mirrorFolders:[], scriptFolders:[] };
  return itcS.cfg;
}
function itcEnabled(){ return !!itcCfg()[itcCfgKey(itcS.kind)]; }
function itcFolders(){
  const c = itcCfg(), k = itcFolderKey(itcS.kind);
  if(!Array.isArray(c[k])) c[k] = [];
  return c[k];
}
function itcFind(id){ return itcS.rules.find(r => r.id === id) || null; }
function itcRulesOf(kind){ return itcS.rules.filter(r => r.kind === kind); }
function itcRules(){ return itcRulesOf(itcS.kind); }
function itcNewId(){ return itcS.kind + '-' + Date.now().toString(36) + '-' + Math.random().toString(36).slice(2, 7); }
function itcFiltered(){
  const q = (itcS.q || '').trim().toLowerCase();
  const rows = itcRules();
  if(!q) return rows;
  return rows.filter(r =>
    String(r.name || '').toLowerCase().indexOf(q) >= 0 ||
    String(r.filter || '').toLowerCase().indexOf(q) >= 0 ||
    String(r.target || '').toLowerCase().indexOf(q) >= 0 ||
    String(r.script || '').toLowerCase().indexOf(q) >= 0);
}
// 渲染顺序与重写列表一致：先各文件夹（含组内规则），最后是未归类规则。
function itcFolderOf(r){
  const fs = itcFolders();
  return (r && r.folder && fs.indexOf(r.folder) >= 0) ? r.folder : '';
}
function itcOrdered(){
  const rows = itcFiltered();
  const folders = itcFolders();
  const out = [];
  folders.forEach(f => {
    const inF = rows.filter(r => itcFolderOf(r) === f);
    out.push({ folder: f, count: inF.length });
    if(itcS.open.has(f)) inF.forEach(r => out.push({ rule: r, indent: true }));
  });
  rows.filter(r => !itcFolderOf(r)).forEach(r => out.push({ rule: r, indent: false }));
  return out;
}
function itcVisibleIds(){
  const out = [];
  itcOrdered().forEach(it => { if(it.rule) out.push(it.rule.id); });
  return out;
}
function itcFolderById(id){ return itcFolders().indexOf(id) >= 0; }
function itcSelCtx(){
  const vis = new Set(itcVisibleIds());
  const folderSet = new Set(itcFolders());
  const folders = Array.from(itcS.selF).filter(f => folderSet.has(f));
  const ids = Array.from(itcS.sel).filter(id => vis.has(id));
  if(folders.length && ids.length) return { kind:'mixed', folders, ids };
  if(folders.length) return { kind:'folder', folders, ids: [] };
  if(ids.length) return { kind:'rule', folders: [], ids };
  return { kind:'bg', folders: [], ids: [] };
}
function itcCtxRuleTargets(ctx){
  const out = [];
  const seen = new Set();
  const push = (r) => { if(r && r.id && r.kind === itcS.kind && !seen.has(r.id)){ seen.add(r.id); out.push(r); } };
  (ctx.ids || []).forEach(id => push(itcFind(id)));
  const fset = new Set(ctx.folders || []);
  if(fset.size){
    itcRules().forEach(r => { if(fset.has(itcFolderOf(r))) push(r); });
  }
  return out;
}
function itcRuleMoveBounds(id){
  const list = itcRules();
  const i = list.findIndex(r => r && r.id === id);
  if(i < 0) return { canUp: false, canDown: false };
  const f = itcFolderOf(list[i]);
  let canUp = false, canDown = false;
  for(let k = i - 1; k >= 0; k--){ if(itcFolderOf(list[k]) === f){ canUp = true; break; } }
  for(let k = i + 1; k < list.length; k++){ if(itcFolderOf(list[k]) === f){ canDown = true; break; } }
  return { canUp, canDown };
}
async function itcMoveOne(id, dir){
  const i = itcS.rules.findIndex(r => r && r.id === id && r.kind === itcS.kind);
  if(i < 0) return;
  const f = itcFolderOf(itcS.rules[i]);
  let j = i + dir;
  while(j >= 0 && j < itcS.rules.length && (itcS.rules[j].kind !== itcS.kind || itcFolderOf(itcS.rules[j]) !== f)) j += dir;
  if(j < 0 || j >= itcS.rules.length) return;
  const t = itcS.rules[i]; itcS.rules[i] = itcS.rules[j]; itcS.rules[j] = t;
  await itcSaveRules('');
}

// ---------- 渲染 ----------
function itcRender(){
  const body = $('#itcRows');
  if(!body) return;
  const col = $('#itcCol4');
  if(col) col.textContent = itcS.kind === 'mirror' ? QI18N.t('mr.col_target') : QI18N.t('mr.col_script_file');
  qlistAttach('itcRows');
  const en = $('#itcEnabled');
  if(en) en.checked = itcEnabled();
  const items = itcOrdered();
  let html = '';
  items.forEach(it => {
    if(it.folder !== undefined){
      const all = itcRulesOf(itcS.kind).filter(r => itcFolderOf(r) === it.folder);
      const onCnt = all.filter(r => r.enabled !== false).length;
      const allOn = all.length > 0 && onCnt === all.length;
      const open = itcS.open.has(it.folder);
      const gids = all.map(r => r.id).join(',');
      html += `<tr class="folder itcfrow${itcS.selF.has(it.folder) ? ' sel' : ''}" data-folder="${esc(it.folder)}" data-gids="${esc(gids)}">`
            + `<td class="c-chk qlist-chk"><input type="checkbox" class="bpchk itc-fchk" data-folder="${esc(it.folder)}"${allOn ? ' checked' : ''}></td>`
            + `<td class="itcfname"><div class="nm"><span class="rw-foldind"></span><span class="rwico">${RW_FOLDER_ICO_FOR(open)}</span><span class="rwname">${esc(it.folder)}</span> <span class="u-fg3">(${onCnt}/${all.length})</span></div></td><td></td><td></td><td></td></tr>`;
      return;
    }
    const r = it.rule;
    const name = r.name || QI18N.t('fc.unnamed');
    const desc = itcS.kind === 'mirror' ? (r.target || QI18N.t('mr.no_target')) : (r.script || QI18N.t('mr.no_script'));
    const sel = itcS.sel.has(r.id);
    const on = r.enabled !== false;
    html += `<tr data-id="${esc(r.id)}" class="${(sel ? 'sel ' : '') + (on ? '' : 'off')}"${it.indent ? ' data-in-folder="1"' : ''}>`
          + `<td class="c-chk qlist-chk"><input type="checkbox" class="bpchk itc-chk" data-id="${esc(r.id)}"${on ? ' checked' : ''}></td>`
          + `<td${it.indent ? ' class="u-pl26"' : ''}>${esc(name)}</td>`
          + `<td class="itcmono">${esc(r.filter || '')}</td>`
          + `<td class="itcmono">${esc(desc)}</td>`
          + `<td class="c-mt">${on ? QI18N.t('rl.enable') : QI18N.t('rl.stop')}</td>`
          + `</tr>`;
  });
  body.innerHTML = html;
  body.classList.toggle('rwoff', !itcEnabled());
  body.querySelectorAll('tr.folder').forEach(tr => {
    const cb = tr.querySelector('input.itc-fchk'); if(!cb) return;
    const ids = (tr.getAttribute('data-gids') || '').split(',').filter(Boolean);
    const states = ids.map(id => { const r = itcFind(id); return !!(r && r.enabled !== false); });
    cb.indeterminate = states.some(Boolean) && !states.every(Boolean);
  });
  const empty = $('#itcEmpty');
  if(empty){
    empty.style.display = items.length ? 'none' : '';
    empty.textContent = itcS.kind === 'mirror'
      ? QI18N.t('mr.empty_mirror')
      : QI18N.t('mr.empty_script');
  }
  if(en) en.disabled = false;
  itcRenderTabs();
}
function itcRenderTabs(){
  const box = $('#itcTabs');
  if(!box) return;
  box.innerHTML = ITC_KINDS.map(([k, label]) => {
    const n = itcRulesOf(k).length;
    return `<div class="bptab${k === itcS.kind ? ' on' : ''}" data-kind="${k}">${label}${n ? ' (' + n + ')' : ''}</div>`;
  }).join('');
  box.querySelectorAll('.bptab').forEach(el => {
    el.onclick = () => {
      itcS.kind = el.dataset.kind;
      itcS.sel = new Set(); itcS.selF = new Set(); itcS.anchor = null; itcS.q = '';
      itcFolders().forEach(f => itcS.open.add(f));
      const se = $('#itcSearch'); if(se) se.value = '';
      itcRender();
    };
  });
}

// ---------- 读写 ----------
async function itcLoad(){
  try{
    const r = await fetch(CORE + '/api/interceptors');
    if(!r.ok) throw new Error('HTTP ' + r.status);
    const j = await r.json();
    itcS.cfg = j.config || { mirrorEnabled:false, scriptEnabled:false, mirrorFolders:[], scriptFolders:[] };
    itcS.rules = j.rules || [];
    if(!itcS.openInited){
      itcFolders().forEach(f => itcS.open.add(f));
      itcS.openInited = true;
    }
    return true;
  }catch(e){ toast(QI18N.t('mr.load_fail', { msg: e.message })); return false; }
}
// itcSave：只提交这次真正变动的那部分（config / rules），走局部更新契约。
async function itcSave(patch, okMsg){
  try{
    const r = await fetch(CORE + '/api/interceptors', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(patch),
    });
    if(!r.ok){
      const t = await r.text();
      toast(QI18N.t('common.save_failed', { msg: (t || ('HTTP ' + r.status)).slice(0, 160) }));
      // 关键：失败就回到服务端的真实状态，绝不让界面停在「假成功」上。
      await itcLoad(); itcRender();
      return false;
    }
    const j = await r.json();
    if(j.config) itcS.cfg = j.config;
    if(j.rules) itcS.rules = j.rules;
    if(okMsg) toast(okMsg);
    itcRender();
    return true;
  }catch(e){
    toast(QI18N.t('common.save_failed', { msg: e.message }));
    await itcLoad(); itcRender();
    return false;
  }
}
function itcSaveRules(msg){ return itcSave({ rules: itcS.rules }, msg); }
function itcSetCfg(patch, msg){ return itcSave({ config: patch }, msg); }

// ---------- 行操作 ----------
function itcToggleEnabledAll(){
  const next = !itcEnabled();
  const kind = itcS.kind;
  itcSetCfg({ [itcCfgKey(kind)]: next }, (kind === 'mirror' ? QI18N.t('fl.itc_mirror') : QI18N.t('fl.itc_script')) + ' ' + (next ? QI18N.t('mr.enabled') : QI18N.t('mr.disabled')));
}
function itcSetRuleEnabled(id, on){
  const r = itcFind(id);
  if(!r) return;
  r.enabled = on;
  itcSaveRules(on ? QI18N.t('mr.enabled') : QI18N.t('mr.disabled'));
}
function itcToggleSel(id, on){
  if(on) itcS.sel.add(id); else itcS.sel.delete(id);
  itcS.anchor = id;
}
function itcSelectAll(on){
  if(on) itcFiltered().forEach(r => itcS.sel.add(r.id));
  else itcS.sel.clear();
  itcRender();
}
async function itcDelete(ids){
  const list = Array.from(new Set((ids || []).filter(Boolean)));
  if(!list.length) return;
  const nm = list.length === 1 ? ((itcFind(list[0]) || {}).name || QI18N.t('rl.unnamed')) : '';
  const text = list.length === 1
    ? (QI18N.t('rl.del_one_confirm', { name: nm }))
    : (QI18N.t('rl.del_n_confirm', { n: list.length }));
  const ok = await openConfirm({ text, okText: QI18N.t('common.delete') });
  if(!ok) return;
  const set = new Set(list);
  itcS.rules = itcS.rules.filter(r => !set.has(r.id));
  list.forEach(id => itcS.sel.delete(id));
  await itcSaveRules(QI18N.t('rl.deleted_n_rules', { n: list.length }));
}
function itcDuplicate(id){
  const r = itcFind(id);
  if(!r) return;
  const c = JSON.parse(JSON.stringify(r));
  c.id = itcNewId();
  c.name = (r.name || QI18N.t('fc.unnamed')) + QI18N.t('rl.copy_suffix');
  const i = itcS.rules.indexOf(r);
  itcS.rules.splice(i + 1, 0, c);
  itcSaveRules(QI18N.t('rl.duplicated'));
}
async function itcMoveToFolder(idsOrId, folder){
  const raw = Array.isArray(idsOrId) ? idsOrId : (idsOrId ? [idsOrId] : []);
  const seen = new Set();
  const targets = [];
  raw.forEach(id => {
    if(!id || seen.has(id)) return;
    seen.add(id);
    const r = itcFind(id);
    if(r && r.kind === itcS.kind) targets.push(r);
  });
  if(!targets.length) return;
  const dest = folder || '';
  const destName = dest ? ('「' + dest + '」') : QI18N.t('rl.root_dir');
  const toMove = targets.filter(r => itcFolderOf(r) !== dest);
  const skipped = targets.length - toMove.length;
  if(!toMove.length){
    toast(targets.length > 1 ? QI18N.t('rl.already_in_dest_multi', { dest: destName }) : QI18N.t('rl.already_in_dest_one', { dest: destName }));
    return;
  }
  toMove.forEach(r => { r.folder = dest; });
  if(dest) itcS.open.add(dest);
  const msg = targets.length === 1
    ? (dest ? QI18N.t('rl.moved_to', { dest: destName }) : QI18N.t('rl.moved_root'))
    : (QI18N.t('rl.moved_n', { n: toMove.length, dest: destName, skip: skipped ? QI18N.t('rl.moved_skip', { n: skipped }) : '' }));
  await itcSaveRules(msg);
}

// ---------- 文件夹 ----------
function itcAddFolder(){
  itcPrompt(QI18N.t('rl.new_folder'), '', name => {
    const fs = itcFolders();
    if(fs.indexOf(name) >= 0){ toast(QI18N.t('rl.folder_exists')); return; }
    fs.push(name);
    itcS.open.add(name);
    itcSetCfg({ [itcFolderKey(itcS.kind)]: fs }, QI18N.t('rl.folder_created', { name: name }));
  });
}
function itcRenameFolder(oldName){
  itcPrompt(QI18N.t('rl.rename_folder'), oldName, name => {
    if(name === oldName) return;
    const fs = itcFolders();
    const i = fs.indexOf(oldName);
    if(i < 0) return;
    if(fs.indexOf(name) >= 0){ toast(QI18N.t('rl.folder_exists')); return; }
    fs[i] = name;
    itcS.rules.forEach(r => { if(r.kind === itcS.kind && r.folder === oldName) r.folder = name; });
    if(itcS.open.has(oldName)){ itcS.open.delete(oldName); itcS.open.add(name); }
    if(itcS.selF.has(oldName)){ itcS.selF.delete(oldName); itcS.selF.add(name); }
    itcSave({ config: { [itcFolderKey(itcS.kind)]: fs }, rules: itcS.rules }, QI18N.t('rl.renamed_to', { name: name }));
  });
}
async function itcDeleteFolder(name){
  const fs = itcFolders();
  const i = fs.indexOf(name);
  if(i < 0) return;
  const n = itcRules().filter(r => itcFolderOf(r) === name).length;
  const text = n > 0
    ? (QI18N.t('rl.del_folder_rules', { name: name, n: n }))
    : (QI18N.t('rl.del_folder', { name: name }));
  const ok = await openConfirm({ text, okText: QI18N.t('common.delete') });
  if(!ok) return;
  itcS.rules = itcS.rules.filter(r => !(r.kind === itcS.kind && itcFolderOf(r) === name));
  fs.splice(i, 1);
  itcS.open.delete(name);
  itcS.selF.delete(name);
  await itcSave({ config: { [itcFolderKey(itcS.kind)]: fs }, rules: itcS.rules }, QI18N.t('rl.folder_deleted', { name: name }));
}
async function itcDeleteSel(foldersArg, ids){
  const folders = Array.isArray(foldersArg) ? foldersArg.filter(Boolean) : (foldersArg ? [foldersArg] : []);
  const sel = Array.from(new Set((ids || []).filter(Boolean)));
  if(!folders.length && !sel.length) return;
  const parts = [];
  if(folders.length) parts.push(QI18N.t('rl.n_folders', { n: folders.length }));
  if(sel.length) parts.push(QI18N.t('rl.n_rules', { n: sel.length }));
  const ok = await openConfirm({ text: QI18N.t('rl.del_selected_confirm', { items: parts.join(QI18N.t('rl.and_join')) }), okText: QI18N.t('common.delete') });
  if(!ok) return;
  const fset = new Set(folders);
  const idSet = new Set(sel);
  const fs = itcFolders().filter(x => !fset.has(x));
  itcCfg()[itcFolderKey(itcS.kind)] = fs;
  itcS.rules = itcS.rules.filter(r => !(r.kind === itcS.kind && (fset.has(itcFolderOf(r)) || idSet.has(r.id))));
  folders.forEach(f => { itcS.open.delete(f); itcS.selF.delete(f); });
  sel.forEach(id => itcS.sel.delete(id));
  await itcSave({ config: { [itcFolderKey(itcS.kind)]: fs }, rules: itcS.rules }, QI18N.t('rl.deleted_items', { items: parts.join(QI18N.t('rl.and_join')) }));
}
async function itcMoveFolder(name, dir){
  const fs = itcFolders();
  const i = fs.indexOf(name), j = i + dir;
  if(i < 0 || j < 0 || j >= fs.length) return;
  const t = fs[i]; fs[i] = fs[j]; fs[j] = t;
  await itcSave({ config: { [itcFolderKey(itcS.kind)]: fs } }, '');
}
function itcPrompt(title, val, cb){
  const box = $('#itcPrompt');
  if(!box){ cb(val); return; }
  $('#itcPromptTitle').textContent = title;
  const inp = $('#itcPromptVal');
  inp.value = val || '';
  itcS.promptCb = cb;
  box.classList.add('show');
  setTimeout(() => { inp.focus(); inp.select(); }, 20);
}
function itcPromptClose(){
  const box = $('#itcPrompt');
  if(box) box.classList.remove('show');
  itcS.promptCb = null;
}

// ---------- 新建 / 编辑对话框 ----------
let itcNewFolder = '';   // （批二）：文件夹右键「新建」预置的归属夹（一次性）
let itcDlgBase = '';     // 打开/保存时的表单指纹
function itcDlgSnapshot(){
  const v = id => String(((document.getElementById(id) || {}).value) || '');
  return JSON.stringify({
    kind: itcS.dlgKind,
    name: v('itcDlgName'), filter: v('itcDlgFilter'), target: v('itcDlgTarget'),
    script: v('itcDlgScript'), runtime: v('itcDlgRuntime'), phase: v('itcDlgPhase'),
    folder: v('itcDlgFolder'), headerHost: v('itcDlgHeaderHost'), sni: v('itcDlgSNI'),
  });
}
function itcDlgDirty(){
  const d = $('#itcDlg');
  if(!d || !d.classList.contains('show') || !itcDlgBase) return false;
  return itcDlgSnapshot() !== itcDlgBase;
}
function itcDlgOpen(rule){
  const isNew = !rule;
  const kind = isNew ? itcS.kind : rule.kind;
  itcS.dlgId = isNew ? null : rule.id;
  itcS.dlgKind = kind;
  $('#itcDlgTitle').textContent = isNew
    ? kind === 'mirror' ? QI18N.t('mr.new_mirror') : QI18N.t('mr.new_script')
    : kind === 'mirror' ? QI18N.t('mr.edit_mirror') : QI18N.t('mr.edit_script');
  { const ob = $('#itcDlgOk'); if(ob) ob.textContent = isNew ? QI18N.t('fx.add') : QI18N.t('common.save'); }
  $('#itcDlgKindHint').textContent = kind === 'mirror'
    ? QI18N.t('mr.desc_mirror')
    : QI18N.t('mr.desc_script');
  $('#itcDlgName').value = isNew ? '' : (rule.name || '');
  $('#itcDlgFilter').value = isNew ? '' : (rule.filter || '');
  $('#itcDlgTarget').value = isNew ? '' : (rule.target || '');
  $('#itcDlgScript').value = isNew ? '' : (rule.script || '');
  $('#itcDlgRuntime').value = isNew ? 'auto' : (rule.runtime || 'auto');
  $('#itcDlgPhase').value = isNew ? 'both' : (rule.phase || 'both');
  $('#itcDlgTargetField').style.display = kind === 'mirror' ? '' : 'none';
    // ：三组策略（仅镜像有）
    {
      const pf = $('#itcDlgPolicyField');
      if(pf) pf.style.display = kind === 'mirror' ? '' : 'none';
      const hh = $('#itcDlgHeaderHost'), sn = $('#itcDlgSNI'), cn = $('#itcDlgCertCN');
      // 默认值：Host/SNI 用镜像地址（开箱即用），CN 保留（唯一可实现）
      if(hh) hh.value = isNew ? 'mirror' : (rule.headerHost || 'mirror');
      if(sn) sn.value = isNew ? 'mirror' : (rule.sni || 'mirror');
      if(cn) cn.value = 'preserve';
    }
  $('#itcDlgScriptField').style.display = kind === 'script' ? '' : 'none';
  $('#itcDlgRuntimeField').style.display = kind === 'script' ? '' : 'none';
  $('#itcDlgPhaseField').style.display = kind === 'script' ? '' : 'none';
  $('#itcDlgFolderField').style.display = '';
  const fsel = $('#itcDlgFolder');
  fsel.innerHTML = '<option value="">' + esc(QI18N.t('mr.uncategorized')) + '</option>'
    + itcFolders().map(f => `<option value="${esc(f)}">${esc(f)}</option>`).join('');
  fsel.value = isNew ? (itcNewFolder || '') : (rule.folder || '');
  $('#itcDlgDel').style.display = isNew ? 'none' : '';
  const err = $('#itcDlgFilterErr');
  if(err){ err.style.display = 'none'; err.textContent = ''; }
  itcDlgBase = itcDlgSnapshot();   // 打开即基线
  $('#itcDlg').classList.add('show');
  setTimeout(() => $('#itcDlgFilter').focus(), 30);
}
function itcDlgClose(){ $('#itcDlg').classList.remove('show'); itcS.dlgId = null; itcDlgBase = '';
  itcNewFolder = '';   // （批二）：预置归属夹是一次性的，取消也要清（同重写/断点）
}
// 关闭入口统一走脏确认
async function requestCloseItcDlg(){
  if(!itcDlgDirty()){ itcDlgClose(); return; }
  const ok = await openConfirm({ text: QI18N.t('common.unsaved_confirm'), okText: QI18N.t('common.discard_and_close') });
  if(ok) itcDlgClose();
}

// 表达式校验：与后端同源（都走 /api/filter/validate）。
// 校验不过就地报错、不提交 —— 后端也会 400，但在这里拦住体验更好。
async function itcValidateFilter(expr){
  const errEl = $('#itcDlgFilterErr');
  try{
    const r = await fetch(CORE + '/api/filter/validate', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ filter: expr }),
    });
    if(!r.ok) return true;                 // 校验端点不可用就放行，由后端兜底
    const j = await r.json();
    if(j.ok) { if(errEl) errEl.style.display = 'none'; return true; }
    if(errEl){ errEl.style.display = ''; errEl.innerHTML = qSvg('ic_warning') + ' ' + esc(j.error || QI18N.t('mr.invalid_expr')); }
    return false;
  }catch(e){ return true; }                // 内核不可达时放行（离线/自验场景）
}
async function itcDlgSubmit(opts){
  const keepOpen = !!(opts && opts.close === false);
  const kind = itcS.dlgKind;
  const filter = ($('#itcDlgFilter').value || '').trim();
  const target = ($('#itcDlgTarget').value || '').trim();
  const script = ($('#itcDlgScript').value || '').trim();
  const errEl = $('#itcDlgFilterErr');
  const fail = (msg) => { if(errEl){ errEl.style.display = ''; errEl.innerHTML = qSvg('ic_warning') + ' ' + esc(msg); } toast(msg); };
  if(!filter) return fail(QI18N.t('mr.fill_filter'));
  if(!await itcValidateFilter(filter)) return;
  if(kind === 'mirror'){
    if(!target) return fail(QI18N.t('mr.fill_target'));
    if(!/^https?:\/\/[^/\s]+/i.test(target)) return fail(QI18N.t('mr.target_http'));
  } else {
    if(!script) return fail(QI18N.t('mr.pick_script'));
  }
  const rule = {
    id: itcS.dlgId || itcNewId(),
    kind,
    enabled: true,
    name: ($('#itcDlgName').value || '').trim(),
    filter,
    folder: $('#itcDlgFolder').value || '',
    target: kind === 'mirror' ? target : '',
      // ：三组策略只在镜像下有意义；CN 一律 preserve（唯一可实现，见 proxy/mirror.go）
      headerHost: kind === 'mirror' ? (($('#itcDlgHeaderHost') || {}).value || 'mirror') : '',
      sni: kind === 'mirror' ? (($('#itcDlgSNI') || {}).value || 'mirror') : '',
      certCN: kind === 'mirror' ? 'preserve' : '',
    script: kind === 'script' ? script : '',
    runtime: kind === 'script' ? ($('#itcDlgRuntime').value || 'auto') : '',
    phase: kind === 'script' ? ($('#itcDlgPhase').value || 'both') : '',
  };
  if(itcS.dlgId){
    const old = itcFind(itcS.dlgId);
    if(old) Object.assign(old, rule);
  } else {
    itcS.rules.push(rule);
  }
  if(!itcS.dlgId) itcNewFolder = '';   // 一次性：下一条新规则不再落进该夹
  const wasNew = !itcS.dlgId;
  const ok = await itcSaveRules(wasNew ? QI18N.t('mr.created_rule') : QI18N.t('mr.saved_changes'));
  if(!ok) return;
  // 保存后保留编辑态：Ctrl+S 连按不会变成「又新建一条」
  itcS.dlgId = rule.id;
  { const ob = $('#itcDlgOk'); if(ob) ob.textContent = QI18N.t('common.save'); }
  itcDlgBase = itcDlgSnapshot();
  if(!keepOpen) itcDlgClose();
}

// ---------- 右键菜单 ----------
function itcMoveSubHide(){
  const s = document.getElementById('itcMenuSub');
  if(s){ if(window.QMOTION) QMOTION.leaveAndRemove(s, 'menu'); else s.remove(); }
}
function itcMenuClose(){ const m = $('#itcMenu'); if(m) m.classList.remove('show'); itcMoveSubHide(); }
function itcMoveSubShow(anchor){
  itcMoveSubHide();
  const m = $('#itcMenu'); if(!m) return;
  const ctx = itcSelCtx();
  const ids = (ctx.kind === 'rule' && ctx.ids.length) ? ctx.ids : (itcS.menuId ? [itcS.menuId] : []);
  const rules = ids.map(id => itcFind(id)).filter(Boolean);
  const isMulti = rules.length > 1;
  const inDest = (dest) => rules.length > 0 && rules.every(r => itcFolderOf(r) === dest);
  const fs = itcFolders();
  const items = [
    { label:QI18N.t('rl.root_dir'), attr:{'data-imove':''}, always:true, disabled:inDest(''),
      why: isMulti ? QI18N.t('rl.already_in_dest_multi', { dest: QI18N.t('rl.root_dir') }) : QI18N.t('rl.already_in_dest_one', { dest: QI18N.t('rl.root_dir') }) }
  ];
  if(fs.length){
    fs.forEach(f => {
      items.push({ label:f, attr:{'data-imove':f}, always:true, disabled:inDest(f),
        why: isMulti ? QI18N.t('rl.already_in_dest_multi', { dest: '「' + f + '」' }) : QI18N.t('rl.already_in_dest_one', { dest: '「' + f + '」' }) });
    });
  } else {
    items.push({ label:QI18N.t('rl.no_folders_yet'), always:true, disabled:true, why:QI18N.t('rl.create_folder_first') });
  }
  const s = document.createElement('div');
  s.id = 'itcMenuSub';
  s.className = 'bpmenu show rwsubmenu';
  s.innerHTML = menuRender(items, {}, { cls:'mi', noTick:true, scClass:'sc', disClass:'dis' }).html;
  document.body.appendChild(s);
  ctxSubPlace(s, anchor || m.querySelector('.mi[data-act="move"]') || m, -2);
  s.addEventListener('click', (e) => {
    e.stopPropagation();
    const mi = e.target.closest('.mi'); if(!mi) return;
    if(mi.classList.contains('dis')){ if(mi.dataset.why) toast(mi.dataset.why); return; }
    if(!mi.hasAttribute('data-imove')) return;
    const f = mi.getAttribute('data-imove') || '';
    itcMenuClose();
    itcMoveToFolder(ids, f);
  });
}
function itcMenuSpec(){
  const c = (itcS.menuBg === true) ? { kind:'bg', folders: [], ids: [] } : itcSelCtx();
  const isBg = c.kind === 'bg', isRule = c.kind === 'rule', isFolder = c.kind === 'folder';
  const multi = (isRule && c.ids.length > 1) || (isFolder && c.folders.length > 1);
  const targets = itcCtxRuleTargets(c);
  const hasTargets = targets.length > 0;
  const allOn = hasTargets && targets.every(r => r.enabled !== false);
  const toggleWhy = isFolder ? QI18N.t('rl.sel_folder_no_rules') : QI18N.t('rl.sel_no_rules');
  const I = (act, label, sc, opt) => Object.assign({ label:label, sc:sc || '', attr:{'data-act':act}, always:true }, opt || {});
  const toggle = allOn
    ? I('disable', QI18N.t('rl.stop'), 'Space', { disabled: !hasTargets, why: toggleWhy })
    : I('enable', QI18N.t('rl.enable'), 'Space', { disabled: !hasTargets, why: toggleWhy });
  if(isBg){
    return [
      I('new', QI18N.t('rl.new_rule'), 'Ctrl+N'),
      I('newfolder', QI18N.t('rl.new_folder'), 'Ctrl+Shift+N'),
      { sep:true },
      I('import', QI18N.t('rl.import'), 'Ctrl+I'),
      I('export', QI18N.t('fx.export'), 'Ctrl+Shift+E'),
    ];
  }
  if(isRule){
    const bounds = multi ? { canUp: false, canDown: false } : itcRuleMoveBounds(c.ids[0]);
    return [
      I('edit', QI18N.t('fx.edit'), 'Ctrl+E', { disabled: multi, why: QI18N.t('rl.no_multi_edit') }),
      I('dup', QI18N.t('rl.dup_rule'), 'Ctrl+D', { disabled: multi, why: QI18N.t('rl.no_multi_dup') }),
      { sep:true },
      toggle,
      { sep:true },
      I('move', QI18N.t('rl.move_to'), 'Ctrl+M', { sub:true }),
      I('newfolder', QI18N.t('rl.new_folder'), 'Ctrl+Shift+N'),
      I('up', QI18N.t('rl.move_up'), 'Ctrl+↑', { disabled: multi || !bounds.canUp, why: multi ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.already_first') }),
      I('down', QI18N.t('rl.move_down'), 'Ctrl+↓', { disabled: multi || !bounds.canDown, why: multi ? QI18N.t('rl.no_multi_down') : QI18N.t('rl.already_last') }),
      { sep:true },
      I('selectall', QI18N.t('rl.select_all_menu'), 'Ctrl+A'),
      I('clearsel', QI18N.t('rl.clear_sel'), 'Esc'),
      { sep:true },
      I('del', QI18N.t('common.delete'), 'Delete'),
      I('import', QI18N.t('rl.import'), 'Ctrl+I'),
      I('export', QI18N.t('fx.export'), 'Ctrl+Shift+E'),
    ];
  }
  if(isFolder){
    const f = c.folders[0] || '';
    const open = itcS.open.has(f);
    const fs = itcFolders();
    const fi = fs.indexOf(f);
    return [
      I('newrule', QI18N.t('rl.new_rule'), 'Ctrl+N', { disabled: multi, why: QI18N.t('rl.no_multi_new_rule') }),
      { sep:true },
      toggle,
      I('renfolder', QI18N.t('wp.rename'), 'Ctrl+R', { disabled: multi || open, why: multi ? QI18N.t('rl.no_multi_rename') : QI18N.t('rl.no_rename_open_folder') }),
      { sep:true },
      I('fup', QI18N.t('rl.move_up'), 'Ctrl+↑', { disabled: multi || fi <= 0, why: multi ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.already_first_folder') }),
      I('fdown', QI18N.t('rl.move_down'), 'Ctrl+↓', { disabled: multi || fi >= fs.length - 1, why: multi ? QI18N.t('rl.no_multi_down') : QI18N.t('rl.already_last_folder') }),
      { sep:true },
      I('selectall', QI18N.t('rl.select_all_menu'), 'Ctrl+A'),
      I('clearsel', QI18N.t('rl.clear_sel'), 'Esc'),
      { sep:true },
      I('del', QI18N.t('common.delete'), 'Delete'),
      I('import', QI18N.t('rl.import'), 'Ctrl+I'),
      I('export', QI18N.t('fx.export'), 'Ctrl+Shift+E'),
    ];
  }
  return [
    I('newrule', QI18N.t('rl.new_rule'), 'Ctrl+N', { disabled: true, why: QI18N.t('rl.no_mixed_new_rule') }),
    { sep:true },
    toggle,
    I('renfolder', QI18N.t('wp.rename'), 'Ctrl+R', { disabled: true, why: QI18N.t('rl.no_mixed_rename') }),
    { sep:true },
    I('move', QI18N.t('rl.move_to'), 'Ctrl+M', { sub:true, disabled: true, why: QI18N.t('rl.no_mixed_move') }),
    I('fup', QI18N.t('rl.move_up'), 'Ctrl+↑', { disabled: true, why: QI18N.t('rl.no_mixed_up') }),
    I('fdown', QI18N.t('rl.move_down'), 'Ctrl+↓', { disabled: true, why: QI18N.t('rl.no_mixed_down') }),
    { sep:true },
    I('selectall', QI18N.t('rl.select_all_menu'), 'Ctrl+A'),
    I('clearsel', QI18N.t('rl.clear_sel'), 'Esc'),
    { sep:true },
    I('del', QI18N.t('common.delete'), 'Delete'),
    I('import', QI18N.t('rl.import'), 'Ctrl+I'),
    I('export', QI18N.t('fx.export'), 'Ctrl+Shift+E'),
  ];
}
function itcMenuOpen(x, y){
  const m = $('#itcMenu');
  if(!m) return;
  itcMoveSubHide();
  m.innerHTML = menuRender(itcMenuSpec(), {}, { cls:'mi', noTick:true, scClass:'sc', disClass:'dis' }).html;
  m.classList.add('show');
  ctxPlace(m, x, y, 8);
  if(window.LAYER && LAYER.sync) LAYER.sync();
}
async function itcMenuAction(act){
  const ctx = itcSelCtx();
  const ids = ctx.ids.slice();
  const oneId = (ctx.kind === 'rule' && ids.length === 1) ? ids[0] : (ctx.kind === 'bg' ? (itcS.menuId || '') : '');
  const one = oneId ? itcFind(oneId) : null;
  switch(act){
    case 'new':       itcMenuClose(); itcNewFolder = ''; itcDlgOpen(null); break;
    case 'newfolder': itcMenuClose(); itcAddFolder(); break;
    case 'newrule':
      itcMenuClose();
      if(ctx.kind === 'mixed'){ toast(QI18N.t('rl.no_mixed_new_rule')); break; }
      if(ctx.kind === 'folder' && ctx.folders.length > 1){ toast(QI18N.t('rl.no_multi_new_rule')); break; }
      itcNewFolder = (ctx.folders || [])[0] || '';
      itcDlgOpen(null);
      break;
    case 'edit':
      itcMenuClose();
      if(ctx.kind === 'rule' && ids.length > 1){ toast(QI18N.t('rl.no_multi_edit')); break; }
      if(ctx.kind === 'folder' || ctx.kind === 'mixed'){ toast(QI18N.t('rl.select_single_rule')); break; }
      if(one) itcDlgOpen(one);
      break;
    case 'dup':
      itcMenuClose();
      if(ctx.kind === 'rule' && ids.length > 1){ toast(QI18N.t('rl.no_multi_dup')); break; }
      if(ctx.kind === 'folder' || ctx.kind === 'mixed'){ toast(QI18N.t('rl.select_single_rule')); break; }
      if(one) itcDuplicate(one.id);
      break;
    case 'enable':
    case 'disable': {
      itcMenuClose();
      const targets = itcCtxRuleTargets(ctx);
      if(!targets.length){
        toast(ctx.kind === 'folder' ? QI18N.t('rl.sel_folder_no_rules') : QI18N.t('rl.sel_no_rules'));
        break;
      }
      const want = act === 'enable';
      targets.forEach(r => { r.enabled = want; });
      await itcSaveRules(want ? QI18N.t('rl.enabled_n', { n: targets.length }) : QI18N.t('rl.disabled_n', { n: targets.length }));
      break;
    }
    case 'move': {
      if(ctx.kind === 'mixed'){ itcMenuClose(); toast(QI18N.t('rl.no_mixed_move')); break; }
      if(ctx.kind === 'folder'){ itcMenuClose(); toast(QI18N.t('rl.no_move_folder')); break; }
      if(ctx.kind !== 'rule' || !ids.length) break;
      const m = $('#itcMenu');
      if(m && !m.classList.contains('show')){
        const row = document.querySelector('#itcRows tr[data-id="' + ids[0] + '"]');
        const r = row ? row.getBoundingClientRect() : null;
        itcMenuOpen(r ? Math.round(r.left + 20) : 300, r ? Math.round(r.top + 10) : 300);
      }
      const mi = m && m.querySelector('.mi[data-act="move"]');
      if(mi && window.SUBHOVER && SUBHOVER.press) SUBHOVER.press(mi);
      else itcMoveSubShow(mi);
      break;
    }
    case 'renfolder':
      itcMenuClose();
      if(ctx.kind === 'mixed'){ toast(QI18N.t('rl.no_mixed_rename')); break; }
      if(ctx.kind !== 'folder') break;
      if(ctx.folders.length !== 1){ toast(QI18N.t('rl.no_multi_rename')); break; }
      if(itcS.open.has(ctx.folders[0])){ toast(QI18N.t('rl.no_rename_open_folder')); break; }
      itcRenameFolder(ctx.folders[0]);
      break;
    case 'fup':
    case 'fdown':
      itcMenuClose();
      if(ctx.kind === 'mixed'){ toast(act === 'fup' ? QI18N.t('rl.no_mixed_up') : QI18N.t('rl.no_mixed_down')); break; }
      if(ctx.folders.length !== 1){ toast(act === 'fup' ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.no_multi_down')); break; }
      await itcMoveFolder(ctx.folders[0], act === 'fup' ? -1 : 1);
      break;
    case 'up':
    case 'down': {
      itcMenuClose();
      const dir = act === 'up' ? -1 : 1;
      if(ctx.kind === 'mixed'){ toast(dir < 0 ? QI18N.t('rl.no_mixed_up') : QI18N.t('rl.no_mixed_down')); break; }
      if(ctx.kind === 'folder'){
        if(ctx.folders.length !== 1){ toast(dir < 0 ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.no_multi_down')); break; }
        await itcMoveFolder(ctx.folders[0], dir);
        break;
      }
      if(ctx.kind === 'rule'){
        if(ids.length !== 1){ toast(dir < 0 ? QI18N.t('rl.no_multi_up') : QI18N.t('rl.no_multi_down')); break; }
        await itcMoveOne(ids[0], dir);
      }
      break;
    }
    case 'del':
      itcMenuClose();
      if(ctx.kind === 'folder' && ctx.folders.length === 1){ await itcDeleteFolder(ctx.folders[0]); break; }
      if(ctx.kind === 'folder' || ctx.kind === 'mixed'){ await itcDeleteSel(ctx.folders, ctx.ids); break; }
      if(ids.length) await itcDelete(ids);
      break;
    case 'selectall':
      itcMenuClose();
      itcS.sel = new Set(itcVisibleIds());
      itcS.selF = new Set(itcFolders());
      itcRender();
      break;
    case 'clearsel':
      itcMenuClose();
      itcS.sel.clear(); itcS.selF.clear(); itcS.menuId = '';
      ruleListPaint($('#itcRows'), itcS.sel, itcS.selF);
      break;
    case 'import': itcMenuClose(); itcImport(); break;
    case 'export': itcMenuClose(); itcExport(itcS.menuBg ? 'all' : null); break;
    default: itcMenuClose();
  }
}

// ---------- 导入 / 导出 ----------
function itcExport(scope){
  const all = itcRules();
  const ctx = (scope === 'all') ? { kind:'bg', folders: [], ids: [] } : itcSelCtx();
  const scoped = ctx.kind !== 'bg';
  const fset = new Set(ctx.folders || []);
  const idSet = new Set(ctx.ids || []);
  const picked = scoped ? all.filter(r => idSet.has(r.id) || fset.has(itcFolderOf(r))) : all;
  if(!picked.length && !fset.size){ toast(QI18N.t('mr.no_export_rules')); return; }
  const usedFolders = new Set(fset);
  if(scoped){ picked.forEach(r => { const f = itcFolderOf(r); if(f) usedFolders.add(f); }); }
  const folders = scoped ? itcFolders().filter(f => usedFolders.has(f)) : itcFolders();
  const data = { _type:'qing-interceptor', _version: 2, kind: itcS.kind, folders, rules: picked };
  const nm = (ctx.kind === 'folder' && ctx.folders.length === 1)
    ? (String(ctx.folders[0]).replace(/[\\/:*?"<>|]/g, '_') + '.config')
    : ('qing-' + (itcS.kind === 'mirror' ? 'mirror' : 'script') + '-rules.config');
  qingConfigDownload(nm, data);
  toast(QI18N.t('mr.exported_n', { n: picked.length }));
}
function itcImport(){
  qingPickConfig(async (text) => {
    try{
      const j = JSON.parse(text);
      const arr = Array.isArray(j) ? j : (j.rules || []);
      const srcFolders = (j && Array.isArray(j.folders)) ? j.folders.filter(x => typeof x === 'string') : [];
      const fs = itcFolders();
      const fmap = {};
      srcFolders.forEach(f => {
        const nm = qingUniqName(f, x => fs.indexOf(x) >= 0);
        fmap[f] = nm;
        fs.push(nm);
        itcS.open.add(nm);
      });
      const kind = itcS.kind;
      const exist = new Set(itcS.rules.map(r => r.id));
      let n = 0;
      arr.forEach(r => {
        if(!r || !r.filter) return;
        const fo = String(r.folder || '');
        const folder = fo ? (fmap[fo] !== undefined ? fmap[fo] : fo) : '';
        if(folder && fs.indexOf(folder) < 0){ fs.push(folder); itcS.open.add(folder); }
        const base = String(r.name || '').trim();
        const c = {
          id: (r.id && !exist.has(r.id)) ? r.id : itcNewId(),
          kind, enabled: r.enabled !== false,
          name: base ? qingUniqName(base, x => itcS.rules.some(y => y.kind === kind && String(y.name || '') === x)) : '',
          filter: r.filter, folder,
          target: r.target || '', script: r.script || '',
          headerHost: r.headerHost || '', sni: r.sni || '', certCN: r.certCN || '',
          runtime: r.runtime || 'auto', phase: r.phase || 'both',
        };
        itcS.rules.push(c); exist.add(c.id); n++;
      });
      if(!n){ toast(QI18N.t('mr.no_import_filter')); return; }
      itcSave({ config: { [itcFolderKey(itcS.kind)]: fs }, rules: itcS.rules }, QI18N.t('mr.imported_n', { n: n }));
    }catch(e){ toast(QI18N.t('mr.import_fail', { msg: e.message })); }
  });
}

// ---------- 事件绑定（只在首次进入时挂一次） ----------
let itcBound = false;
function itcBindOnce(){
  if(itcBound) return;
  itcBound = true;
  const on = (sel, ev, fn) => { const el = $(sel); if(el) el.addEventListener(ev, fn); };
  on('#itcEnabled', 'change', e => itcSetCfg({ [itcCfgKey(itcS.kind)]: e.target.checked },
    e.target.checked ? QI18N.t('mr.enabled') : QI18N.t('mr.disabled')));
  on('#itcSearch', 'input', e => { itcS.q = e.target.value; itcRender(); });
  on('#itcAll', 'change', e => itcSelectAll(e.target.checked));
  on('#itcNew', 'click', () => itcDlgOpen(null));
  on('#itcNewFolder', 'click', itcAddFolder);
  on('#itcImport', 'click', itcImport);
  on('#itcExport', 'click', itcExport);

  // 行级：首列勾选框控制启停，单击行走 ruleListClick 就地选中，双击文件夹展开/折叠或编辑规则
  const body = $('#itcRows');
  if(body){
    body.addEventListener('click', async e => {
      const chk = e.target.closest('.itc-chk');
      if(chk){
        e.stopPropagation();
        const r = itcFind(chk.dataset.id);
        if(!r) return;
        r.enabled = !!chk.checked;
        await itcSaveRules(r.enabled ? QI18N.t('mr.enabled_named', { name: r.name || QI18N.t('rl.unnamed') }) : QI18N.t('mr.disabled_named', { name: r.name || QI18N.t('rl.unnamed') }));
        return;
      }
      const fchk = e.target.closest('.itc-fchk');
      if(fchk){
        e.stopPropagation();
        const f = fchk.dataset.folder;
        const on = !!fchk.checked;
        const targets = itcRules().filter(r => itcFolderOf(r) === f);
        if(!targets.length){ fchk.checked = false; toast(QI18N.t('rl.folder_no_rules')); return; }
        targets.forEach(r => { r.enabled = on; });
        await itcSaveRules(on ? QI18N.t('rl.enabled_n', { n: targets.length }) : QI18N.t('rl.disabled_n', { n: targets.length }));
        return;
      }
      ruleListClick(body, e, itcS.sel, itcS.selF);
    });
    bindBlankDeselect(body, () => {
      if(!itcS.sel.size && !itcS.selF.size) return;
      itcS.sel.clear(); itcS.selF.clear();
      ruleListPaint(body, itcS.sel, itcS.selF);
    });
    body.addEventListener('dblclick', e => {
      if(e.target.closest('input')) return;
      const frow = e.target.closest('tr.folder[data-folder]');
      if(frow){
        const f = frow.dataset.folder || '';
        if(itcS.open.has(f)){
          const finish = () => { itcS.open.delete(f); itcRender(); };
          if(window.QMOTION) QMOTION.collapseRows(body, frow, finish, 40);
          else finish();
        } else {
          itcS.open.add(f);
          itcRender();
          if(window.QMOTION) QMOTION.revealRows(body, f, 40);
        }
        return;
      }
      const tr = e.target.closest('tr[data-id]');
      if(tr){ const r = itcFind(tr.dataset.id); if(r) itcDlgOpen(r); }
    });
    const itcWrap = body.closest('.bpbody') || body.parentElement || body;
    itcWrap.addEventListener('contextmenu', e => {
      e.preventDefault();
      itcS.menuBg = false;
      const frow = e.target.closest('tr.folder[data-folder]');
      if(frow){
        const f = frow.dataset.folder || '';
        if(!itcS.selF.has(f)){ itcS.sel.clear(); itcS.selF.clear(); itcS.selF.add(f); ruleListPaint(body, itcS.sel, itcS.selF); }
        const c0 = itcSelCtx();
        itcS.menuId = (c0.kind === 'rule' && c0.ids.length === 1) ? c0.ids[0] : '';
        itcMenuOpen(e.clientX, e.clientY);
        return;
      }
      const tr = e.target.closest('tr[data-id]');
      if(tr){
        const id = tr.dataset.id;
        if(!itcFind(id)) return;
        if(!itcS.sel.has(id)){ itcS.sel.clear(); itcS.selF.clear(); itcS.sel.add(id); ruleListPaint(body, itcS.sel, itcS.selF); }
        const c0 = itcSelCtx();
        itcS.menuId = (c0.kind === 'rule' && c0.ids.length === 1) ? c0.ids[0] : '';
        itcMenuOpen(e.clientX, e.clientY);
        return;
      }
      itcS.menuBg = true;
      itcS.menuId = '';
      itcMenuOpen(e.clientX, e.clientY);
    });
  }

  const menu = $('#itcMenu');
  if(menu){
    document.addEventListener('click', e => {
      const mi = e.target.closest('#itcMenu .mi');
      if(!mi) return;
      if(mi.classList.contains('dis')){ if(mi.dataset.why) toast(mi.dataset.why); return; }
      if(mi.dataset.act === 'move'){ SUBHOVER.press(mi); return; }
      itcMenuAction(mi.dataset.act);
    });
  }

  // K7：会话右键「镜像 / 脚本」过来时，自动切到对应类型、打开新建对话框并预填过滤条件。
  // 对拦截器窗口而言，「有预填信号」本身就等于「待新建」（它原本没有待新建信号）。
  // 切 kind 的写法与 itcFocusRule 一致（itcS.kind = ...; itcRender;）。
  try{
    const want = (function(){
      const m = flowPrefillApply('mirror'); if(m) return { kind:'mirror', value:m };
      const s = flowPrefillApply('script'); if(s) return { kind:'script', value:s };
      return null;
    })();
    if(want){
      if(want.kind !== itcS.kind){ itcS.kind = want.kind; itcRender(); }
      itcDlgOpen(null);
      const fEl = $('#itcDlgFilter');
      if(fEl && !fEl.value) fEl.value = want.value;
    }
  }catch(e){}
  on('#itcDlgX', 'click', requestCloseItcDlg);
  on('#itcDlgCancel', 'click', requestCloseItcDlg);
  on('#itcDlgOk', 'click', () => itcDlgSubmit({ close: true }));
  QSAVE.register('itcDlg', function(){
    const d = $('#itcDlg');
    return !!(d && d.classList.contains('show'));
  }, function(){ itcDlgSubmit({ close: false }); });
  on('#itcDlgDel', 'click', () => { const id = itcS.dlgId; itcDlgClose(); if(id) itcDelete([id]); });
  on('#itcDlgFilter', 'blur', e => itcValidateFilter((e.target.value || '').trim()));
  on('#itcPromptX', 'click', itcPromptClose);
  on('#itcPromptCancel', 'click', itcPromptClose);
  on('#itcPromptOk', 'click', () => {
    const v = ($('#itcPromptVal').value || '').trim();
    const cb = itcS.promptCb;
    itcPromptClose();
    if(v && cb) cb(v);
  });
  if(window.LAYER && LAYER.regEsc){
    LAYER.regEsc({
      id: 'mirrorWinEsc',
      priority: 50,
      isOpen: () => {
        if($('#itcDlg') && $('#itcDlg').classList.contains('show')) return true;
        if($('#itcPrompt') && $('#itcPrompt').classList.contains('show')) return true;
        const m = document.getElementById('itcMenu');
        return !!(m && m.classList.contains('show'));
      },
      onEscape: () => {
        if($('#itcDlg') && $('#itcDlg').classList.contains('show')){ requestCloseItcDlg(); return; }
        if($('#itcPrompt') && $('#itcPrompt').classList.contains('show')){ itcPromptClose(); return; }
        itcMenuClose();
      }
    });
  }
  document.addEventListener('keydown', e => {
    if(typeof MIRROR_WIN === 'undefined' || !MIRROR_WIN) return;
    if(($('#itcDlg') && $('#itcDlg').classList.contains('show')) ||
       ($('#itcPrompt') && $('#itcPrompt').classList.contains('show'))) return;
    const typing = e.target && /INPUT|TEXTAREA|SELECT/.test(e.target.tagName);
    if(typing) return;
    const ctrl = e.ctrlKey || e.metaKey;
    const kl = String(e.key || '').toLowerCase();
    if(ctrl && !e.shiftKey && kl === 'a'){ e.preventDefault(); itcMenuAction('selectall'); return; }
    if(ctrl && !e.shiftKey && kl === 'n'){ e.preventDefault(); itcMenuAction('new'); return; }
    if(ctrl && e.shiftKey && kl === 'n'){ e.preventDefault(); itcMenuAction('newfolder'); return; }
    if(ctrl && !e.shiftKey && kl === 'e'){ e.preventDefault(); itcMenuAction('edit'); return; }
    if(ctrl && !e.shiftKey && kl === 'd'){ e.preventDefault(); itcMenuAction('dup'); return; }
    if(ctrl && !e.shiftKey && kl === 'r'){ e.preventDefault(); itcMenuAction('renfolder'); return; }
    if(ctrl && !e.shiftKey && kl === 'm'){ e.preventDefault(); itcMenuAction('move'); return; }
    if(ctrl && !e.shiftKey && kl === 'i'){ e.preventDefault(); itcMenuAction('import'); return; }
    if(ctrl && e.shiftKey && kl === 'e'){ e.preventDefault(); itcMenuAction('export'); return; }
    if(ctrl && e.key === 'ArrowUp'){ e.preventDefault(); itcMenuAction('up'); return; }
    if(ctrl && e.key === 'ArrowDown'){ e.preventDefault(); itcMenuAction('down'); return; }
    if(e.key === ' '){
      const ctx = itcSelCtx();
      if(ctx.kind === 'bg') return;
      e.preventDefault();
      const targets = itcCtxRuleTargets(ctx);
      if(!targets.length){ toast(ctx.kind === 'folder' ? QI18N.t('rl.sel_folder_no_rules') : QI18N.t('rl.sel_no_rules')); return; }
      const anyOff = targets.some(r => r.enabled === false);
      itcMenuAction(anyOff ? 'enable' : 'disable');
      return;
    }
    if(e.key === 'Delete'){
      const ctx = itcSelCtx();
      if(ctx.kind !== 'bg'){ e.preventDefault(); itcMenuAction('del'); }
    }
  });
}

// ---------- 窗口入口 ----------
async function initInterceptWindow(){
  document.body.classList.add('interceptwin');
  // ：拦截器已拆成 /mirror 与 /script 两个独立窗口。
  // 窗口判定用全局常量（定义在 init 上方），这里只加 body class。
  if(typeof MIRROR_WIN !== 'undefined' && MIRROR_WIN) document.body.classList.add('mirrorwin');
  if(typeof SCRIPT_WIN !== 'undefined' && SCRIPT_WIN) document.body.classList.add('scriptwin');
  document.title = QI18N.t('mr.win_itc');
  // 标题随窗口变（两个独立窗口各自有自己的名字）
  if(typeof MIRROR_WIN !== 'undefined' && MIRROR_WIN) document.title = QI18N.t('mr.win_mirror');
  else if(typeof SCRIPT_WIN !== 'undefined' && SCRIPT_WIN) document.title = QI18N.t('mr.win_script');
  // 固定 kind：/mirror 只服务镜像，/script 只服务脚本（页签栏已隐藏）
  if(typeof MIRROR_WIN !== 'undefined' && MIRROR_WIN) itcS.kind = 'mirror';
  else if(typeof SCRIPT_WIN !== 'undefined' && SCRIPT_WIN) itcS.kind = 'script';
  applyThemeFromLocalOrSSR();
  try{ await syncThemeFromKernel(); }catch(e){}
  itcBindOnce();
  await itcLoad();
  itcRender();
  hideBootMask();

  // （需求2）：从详情「拦截器」页签跳过来 → 切到目标类型 + 选中 + 打开编辑对话框
  {
    const hit = interceptorOpenTake(['mirror', 'script']);
    if(hit){ if(!itcFocusRule(hit.kind, hit.id)) toast(QI18N.t('mr.rule_missing')); }
    else if(typeof MIRROR_WIN !== 'undefined' && MIRROR_WIN && takeMirrorAddIntent()) itcDlgOpen(null);
  }
  // 主窗口改了规则后切回本窗口时刷新
  window.addEventListener('focus', async () => {
    await itcLoad(); itcRender();
    // 需求2：本窗口已开着、主窗口点了「打开」→ 回到前台时把那条定位出来
    const hit = interceptorOpenTake(['mirror', 'script']);
    if(hit){ if(!itcFocusRule(hit.kind, hit.id)) toast(QI18N.t('mr.rule_missing')); }
    else if(typeof MIRROR_WIN !== 'undefined' && MIRROR_WIN && takeMirrorAddIntent()) itcDlgOpen(null);
  });

  if(typeof window.subscribeConfigChanges === 'function'){
    const domains = (typeof MIRROR_WIN !== 'undefined' && MIRROR_WIN) ? ['mirror']
      : ((typeof SCRIPT_WIN !== 'undefined' && SCRIPT_WIN) ? ['script'] : ['mirror', 'script']);
    let lastItcTipAt = 0;
    window.subscribeConfigChanges(domains, async function(){
      const dlg = $('#itcDlg');
      const dirty = !!(dlg && dlg.classList.contains('show') && typeof itcDlgDirty === 'function' && itcDlgDirty());
      // itcLoad/itcRender 仅刷新后台规则列表，不覆盖编辑对话框中的表单字段
      await itcLoad();
      itcRender();
      if(dirty){
        const now = Date.now();
        if(now - lastItcTipAt > 3000){
          lastItcTipAt = now;
          if(typeof toast === 'function') toast(QI18N.t('mr.updated_elsewhere'));
        }
      }
    });
  }
}

// ：顶栏镜像右键「添加规则」的意图（开窗后直接弹新建；窗口已在运行则由 focus 消费）。
function takeMirrorAddIntent(){
  try{
    const v = localStorage.getItem('qing.mirror.add');
    if(!v) return false;
    localStorage.removeItem('qing.mirror.add');
    const at = Number(v) || 0;
    return !!at && Date.now() - at <= 5000;
  }catch(e){ return false; }
}

// 打开镜像或脚本独立窗口
function openInterceptWin(kind){
  let ok = false;
  try{
    if(kind === 'script'){
      if(typeof window.openScriptWindow === 'function') ok = !!window.openScriptWindow();
    }else if(kind === 'mirror'){
      if(typeof window.openMirrorWindow === 'function') ok = !!window.openMirrorWindow();
    }else if(typeof window.openMirrorWindow === 'function'){
      ok = !!window.openMirrorWindow();
    }else if(typeof window.openScriptWindow === 'function'){
      ok = !!window.openScriptWindow();
    }
  }catch(e){}
  if(!ok) toast(kind === 'script' ? QI18N.t('mr.no_script_win') : QI18N.t('mr.no_mirror_win'));
  return ok;
}
// 主界面顶栏按钮：脚本在 body 末尾执行，此时按钮一定已在 DOM 里。
// 镜像与脚本分别通过独立入口按钮打开各自窗口。
// 左键 = 切该功能总开关（与断点/网关/重写同一惯例）。
// ：右键从「直接开窗口」改成与重写/断点/网关/网速一致的快捷菜单
// （启用 / 添加规则 / 管理规则），并把提示里写了却从未绑定的快捷键真正绑上。
(function bindMirrorScriptEntries(){
  const map = [
    { btn:'tbMirror', path:'tbMirrorPath', glyph:'ic_capture_mirror',
      win:'/mirror', field:'mirrorEnabled', get label(){ return QI18N.t('fl.itc_mirror'); }, tipKey:'mirrorEnabled',
      letter:'m', keys:['Ctrl+Shift+M', 'Shift+Alt+M', 'Alt+M'], intent:'qing.mirror.add' },
    // 脚本图标的右键菜单与 P 键快捷键由「脚本功能」那一块自己接管（ 起就有
    // 启用 / 脚本环境 / 添加规则 / 管理规则），这里只负责画图标和左键总开关，避免两套
    // 菜单/快捷键同时触发。
    { btn:'tbScript', path:'tbScriptPath', glyph:'ic_capture_script',
      win:'/script', field:'scriptEnabled', get label(){ return QI18N.t('fl.itc_script'); }, tipKey:'scriptEnabled',
      // ：首键必须是 **Shift+Ctrl+Alt+P** ——
    // Ctrl+Shift+P 已按 SPEC §2 让给命令面板，这里还写旧键会误导用户。
    letter:'p', keys:['Shift+Ctrl+Alt+P', 'Shift+Alt+P', 'Alt+P'], intent:'qing.script.add', ownMenu:true },
  ];
  const isChildWin = () => document.body.classList.contains('mirrorwin')
    || document.body.classList.contains('scriptwin')
    || document.body.classList.contains('scripteditwin')
    || document.body.classList.contains('scripttplwin');
  const openWin = (path) => {
    try{
      const fn = path === '/mirror' ? window.openMirrorWindow : window.openScriptWindow;
      if(typeof fn === 'function' && fn()) return true;
    }catch(e){}
    // ：不再退化为浏览器窗口（用户定板「彻底不对 web 模式优化」）
    toast(QI18N.t('mr.desktop_only_kind', { kind: path === '/mirror' ? QI18N.t('fl.itc_mirror') : QI18N.t('fl.itc_script') }));
    return false;
  };
  const paint = (it, on) => {
    it.on = !!on;
    const b = document.getElementById(it.btn);
    if(!b) return;
    b.classList.toggle('on', !!on);
    b.dataset.tip = it.label + ' ' + (on ? QI18N.t('mr.enabled') : QI18N.t('mr.disabled_state'));
    if(it.tipKey) b.dataset.tipK = it.keys[0];
    const p = document.getElementById(it.path);
    if(p && typeof qSetIcon === 'function' && it.glyph){
      qSetIcon(p, it.glyph);
    }
  };
  const toggle = async (it) => {
    try{
      const r = await fetch(CORE + '/api/interceptors');
      const j = await r.json();
      const cfg = j.config || {};
      cfg[it.field] = !cfg[it.field];   // 以服务端当前值为准，不信本地缓存的 it.on
      const pr = await fetch(CORE + '/api/interceptors', {
        method:'PUT', headers:{'Content-Type':'application/json'},
        body: JSON.stringify({ config: cfg }),
      });
      if(!pr.ok){ toast(QI18N.t('fa.switch_failed_msg', { msg: 'HTTP ' + pr.status })); return; }
      paint(it, cfg[it.field]);
      toast(it.label + ' ' + (cfg[it.field] ? QI18N.t('mr.enabled') : QI18N.t('mr.disabled_state')));
    }catch(e){ toast(QI18N.t('fa.switch_failed_msg', { msg: e.message || e })); }
  };
  // 「添加规则」：**先写意图再开窗**。
  // 窗口若已在运行，openWin 只会把它置前并触发 focus，晚写的意图没人消费 ⇒ 对话框不弹；
  // 窗口若是新建的，mount 时读得到（TTL 5s，超时自动作废）。
  const addRule = (it) => {
    try{ localStorage.setItem(it.intent, String(Date.now())); }catch(e){}
    openWin(it.win);
  };
  const manage = (it) => openWin(it.win);

  // 快捷菜单
  let _msMenu = null;
  function msMenuClose(){
    if(_msMenu){
      const m = _msMenu; _msMenu = null;
      if(window.QMOTION) QMOTION.leaveAndRemove(m, 'menu'); else m.remove();
    }
  }
  // ：接入统一浮层表 —— 互斥 / 点外关闭 / 模态锁定（点别处只关菜单、不穿透触发底层控件）/ Esc。
  // 原先这里自己挂了一份 mousedown「点别处关闭」，是唯一没进 LAYER 的顶栏菜单。
  if(window.LAYER) LAYER.reg({
    id:'msMenu',
    els:[function(){ return _msMenu; }],
    anchors:[function(){ return document.getElementById('tbMirror'); }],
    triggerCloses:true,            // 菜单开着时点镜像图标 = 只关菜单，不切总开关
    close:function(){ msMenuClose(); },
  });
  async function msMenuOpen(x, y, it){
    msMenuClose();
    // 先取一次服务端真值：窗口里改过总开关后，菜单文案不能还拿启动时的旧状态。
    try{
      const r = await fetch(CORE + '/api/interceptors');
      const j = await r.json();
      it.on = !!(j.config || {})[it.field];
    }catch(e){}
    const m = document.createElement('div');
    m.className = 'bpmenu show';
    m.id = 'msMenu';               // ：与另外三张顶栏菜单一致，给个 id（可查、可断言）
    const kind = it.field === 'mirrorEnabled' ? 'mirror' : 'script';
    const sc = (idx, fallback) => {
      const k = idx === 0 ? 'toggle' : (idx === 1 ? 'add' : 'manage');
      return (window.QSC && typeof QSC.getText === 'function') ? QSC.getText('rule.' + kind + '.' + k) : fallback;
    };
    m.innerHTML = thMenuHTML([
      { act:'toggle', label: it.on ? QI18N.t('rl.disable') : QI18N.t('rl.enable'), sc: sc(0, it.keys[0]) },
      { sep:1 },
      { act:'add', label:QI18N.t('rl.add_rule'), sc: sc(1, it.keys[1]) },
      { act:'manage', label:QI18N.t('rl.manage_rules'), sc: sc(2, it.keys[2]) },
    ]);
    m.querySelectorAll('.mi[data-a]').forEach(el => {
      el.onclick = async (ev) => {
        ev.stopPropagation();
        const a = el.getAttribute('data-a');
        if(a === 'toggle'){
          await toggle(it);
          if(_msMenu === m && m.isConnected){
            const lbl = el.querySelector('span:first-child');
            if(lbl) lbl.textContent = it.on ? QI18N.t('rl.disable') : QI18N.t('rl.enable');
          }
          return;
        }
        msMenuClose();
        if(a === 'add') addRule(it);
        else if(a === 'manage') manage(it);
      };
    });
    document.body.appendChild(m);
    _msMenu = m;
    if(typeof ctxPlace === 'function') ctxPlace(m, x, y, 6);
    else { m.style.left = x + 'px'; m.style.top = y + 'px'; }
    // 菜单是 await 之后才进 DOM 的（上面要先问服务端真值）⇒ 这一次手势的 sync 早已跑过，
    // 这里补一次，否则点外关闭 / 模态锁定要等下一次指针事件才生效。
    try{ LAYER.sync(); }catch(e){}
  }

  map.forEach(it => {
    const b = document.getElementById(it.btn);
    if(!b) return;
    // 先画图标（不依赖后端）
    paint(it, false);
    // 左键：切总开关
    b.onclick = () => toggle(it);
    // 右键：快捷菜单（不再是直接开窗口）。脚本由它自己的 mountTopMenu 绑定，这里跳过。
    if(!it.ownMenu){
      b.oncontextmenu = (e) => {
        e.preventDefault(); e.stopPropagation();
        if(isChildWin()) return;
        msMenuOpen(e.clientX, e.clientY, it);
      };
    }
  });

  // 镜像与脚本快捷键已统一收编至 QSC（shortcuts_registry.js）

  // 启动时同步一次真实开关状态
  (async () => {
    try{
      const r = await fetch(CORE + '/api/interceptors');
      const j = await r.json();
      const cfg = j.config || {};
      map.forEach(it => paint(it, cfg[it.field]));
    }catch(e){}
  })();
})();

