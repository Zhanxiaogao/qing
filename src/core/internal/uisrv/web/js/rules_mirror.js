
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

const ITC_KINDS = [['mirror', '镜像'], ['script', '脚本']];

const itcS = {
  kind: 'mirror', cfg: null, rules: [],
  sel: new Set(), anchor: null, q: '',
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
// 渲染顺序与重写列表一致：先各文件夹（含组内规则），**最后**才是未归类的规则。
function itcOrdered(){
  const rows = itcFiltered();
  const folders = itcFolders();
  const out = [];
  folders.forEach(f => {
    const inF = rows.filter(r => (r.folder || '') === f);
    out.push({ folder: f, count: inF.length });
    inF.forEach(r => out.push({ rule: r, indent: true }));
  });
  rows.filter(r => !r.folder || folders.indexOf(r.folder) < 0).forEach(r => out.push({ rule: r, indent: false }));
  return out;
}
function itcFolderById(id){ return itcFolders().indexOf(id) >= 0; }

// ---------- 渲染 ----------
function itcRender(){
  const body = $('#itcRows');
  if(!body) return;
  const col = $('#itcCol4');
  if(col) col.textContent = itcS.kind === 'mirror' ? '目标地址' : '脚本文件';
  qlistAttach('itcRows');   // ⚠ 必须在 col.textContent 之后：写 textContent 会清掉已挂的拖拽柄
  const en = $('#itcEnabled');
  if(en) en.checked = itcEnabled();
  const items = itcOrdered();
  let html = '';
  items.forEach(it => {
    if(it.folder !== undefined){
      const all = itcRulesOf(itcS.kind).filter(r => (r.folder || '') === it.folder);
      const on = all.filter(r => r.enabled !== false).length;
      html += `<tr class="itcfrow" data-folder="${esc(it.folder)}">`
            + `<td class="c-chk"><input type="checkbox" class="bpchk itc-fchk" data-folder="${esc(it.folder)}"></td>`
            + `<td class="itcfname">${qSvg('ic_action_folder_collapse')} ${esc(it.folder)} <span class="u-fg3">(${on}/${all.length})</span></td><td></td><td></td><td></td></tr>`;
      return;
    }
    const r = it.rule;
    const name = r.name || '(未命名)';
    const desc = itcS.kind === 'mirror' ? (r.target || '(未填目标地址)') : (r.script || '(未填脚本)');
    const sel = itcS.sel.has(r.id);
    html += `<tr data-id="${esc(r.id)}" class="${(sel ? 'sel' : '') + (r.enabled === false ? ' off' : '')}">`
          + `<td class="c-chk"><input type="checkbox" class="bpchk itc-chk" data-id="${esc(r.id)}"${sel ? ' checked' : ''}></td>`
          + `<td${it.indent ? ' class="u-pl26"' : ''}>${esc(name)}</td>`
          + `<td class="itcmono">${esc(r.filter || '')}</td>`
          + `<td class="itcmono">${esc(desc)}</td>`
          + `<td class="c-mt">${r.enabled === false ? '停用' : '启用'}</td>`
          + `</tr>`;
  });
  body.innerHTML = html;
  const empty = $('#itcEmpty');
  if(empty){
    empty.style.display = items.length ? 'none' : '';
    empty.textContent = itcS.kind === 'mirror'
      ? '暂无镜像规则 —— 命中的请求会被改向发到目标地址'
      : '暂无脚本规则 —— 命中的请求/响应会交给你的脚本处理';
  }
  if(en) en.disabled = false;
  const allBox = $('#itcAll');
  if(allBox){
    const ids = itcFiltered().map(r => r.id);
    allBox.checked = ids.length > 0 && ids.every(id => itcS.sel.has(id));
  }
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
      itcS.sel = new Set(); itcS.anchor = null; itcS.q = '';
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
    return true;
  }catch(e){ toast('拦截器配置读取失败：' + e.message); return false; }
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
      toast('保存失败：' + (t || ('HTTP ' + r.status)).slice(0, 160));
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
    toast('保存失败：' + e.message);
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
  itcSetCfg({ [itcCfgKey(kind)]: next }, (kind === 'mirror' ? '镜像' : '脚本') + (next ? '已启用' : '已停用'));
}
function itcSetRuleEnabled(id, on){
  const r = itcFind(id);
  if(!r) return;
  r.enabled = on;
  itcSaveRules(on ? '已启用' : '已停用');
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
function itcDelete(ids){
  if(!ids.length) return;
  const set = new Set(ids);
  itcS.rules = itcS.rules.filter(r => !set.has(r.id));
  ids.forEach(id => itcS.sel.delete(id));
  itcSaveRules('已删除 ' + ids.length + ' 条');
}
function itcDuplicate(id){
  const r = itcFind(id);
  if(!r) return;
  const c = JSON.parse(JSON.stringify(r));
  c.id = itcNewId();
  c.name = (r.name || '(未命名)') + ' 副本';
  const i = itcS.rules.indexOf(r);
  itcS.rules.splice(i + 1, 0, c);
  itcSaveRules('已复制副本');
}
function itcMoveTo(id, folder){
  const r = itcFind(id);
  if(!r) return;
  r.folder = folder || '';
  itcSaveRules(folder ? ('已移动到「' + folder + '」') : '已移出文件夹');
}
function itcMoveSelTo(folder){
  const ids = Array.from(itcS.sel);
  if(!ids.length) return;
  ids.forEach(id => { const r = itcFind(id); if(r) r.folder = folder || ''; });
  itcSaveRules(folder ? ('已移动 ' + ids.length + ' 条到「' + folder + '」') : ('已移出 ' + ids.length + ' 条'));
}

// ---------- 文件夹 ----------
function itcAddFolder(){
  itcPrompt('新建文件夹', '', name => {
    const fs = itcFolders();
    if(fs.indexOf(name) >= 0){ toast('同名文件夹已存在'); return; }
    fs.push(name);
    itcSetCfg({ [itcFolderKey(itcS.kind)]: fs }, '已新建文件夹');
  });
}
function itcRenameFolder(oldName){
  itcPrompt('重命名文件夹', oldName, name => {
    const fs = itcFolders();
    const i = fs.indexOf(oldName);
    if(i < 0) return;
    if(fs.indexOf(name) >= 0){ toast('同名文件夹已存在'); return; }
    fs[i] = name;
    itcS.rules.forEach(r => { if(r.kind === itcS.kind && r.folder === oldName) r.folder = name; });
    itcSave({ config: { [itcFolderKey(itcS.kind)]: fs }, rules: itcS.rules }, '已重命名文件夹');
  });
}
// （批二）：删文件夹 = 连同组内规则一起删（原来是「移回根级、不删规则」）。
async function itcDeleteFolder(name){
  const fs = itcFolders();
  const i = fs.indexOf(name);
  if(i < 0) return;
  const n = itcRules().filter(r => (r.folder || '') === name).length;
  const text = n > 0
    ? ('确定删除文件夹「' + name + '」及其下的 ' + n + ' 条规则？删除后将无法恢复！')
    : ('确定删除文件夹「' + name + '」？删除后将无法恢复！');
  const ok = await openConfirm({ text, okText:'删除' });
  if(!ok) return;
  itcS.rules = itcS.rules.filter(r => !(r.kind === itcS.kind && (r.folder || '') === name));
  fs.splice(i, 1);
  itcSave({ config: { [itcFolderKey(itcS.kind)]: fs }, rules: itcS.rules }, '已删除文件夹「' + name + '」');
}
// 混选（文件夹 + 已勾选规则）删除
async function itcDeleteSel(name, ids){
  const sel = Array.from(new Set(ids || []));
  const parts = [];
  if(name) parts.push('1 个文件夹');
  if(sel.length) parts.push(sel.length + ' 条规则');
  const ok = await openConfirm({ text: '确定删除选中的 ' + parts.join('和 ') + '？删除后将无法恢复！', okText:'删除' });
  if(!ok) return;
  const fs = itcFolders();
  const i = fs.indexOf(name);
  if(i >= 0) fs.splice(i, 1);
  const idSet = new Set(sel);
  itcS.rules = itcS.rules.filter(r => !(r.kind === itcS.kind && ((name && (r.folder || '') === name) || idSet.has(r.id))));
  itcS.sel.clear();
  itcSave({ config: { [itcFolderKey(itcS.kind)]: fs }, rules: itcS.rules }, '已删除 ' + parts.join('和'));
}
// 文件夹排序（只在文件夹之间换位）
async function itcMoveFolder(name, dir){
  const fs = itcFolders();
  const i = fs.indexOf(name), j = i + dir;
  if(i < 0 || j < 0 || j >= fs.length) return;
  const t = fs[i]; fs[i] = fs[j]; fs[j] = t;
  itcSave({ config: { [itcFolderKey(itcS.kind)]: fs } }, '已调整文件夹顺序');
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
    ? ('新建' + (kind === 'mirror' ? '镜像规则' : '脚本规则'))
    : '编辑' + (kind === 'mirror' ? '镜像规则' : '脚本规则');
  { const ob = $('#itcDlgOk'); if(ob) ob.textContent = isNew ? '添加' : '保存'; }
  $('#itcDlgKindHint').textContent = kind === 'mirror'
    ? '镜像：把命中的请求**整体改向**到目标地址（相当于改 hosts），客户端收到的是镜像目标的响应。'
    : '脚本：把命中的请求/响应以 JSON 交给你的脚本，脚本改什么就应用什么。';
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
  fsel.innerHTML = '<option value="">（不归类）</option>'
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
  const ok = await openConfirm({ text: '有未保存的修改，确定放弃并关闭？', okText: '放弃并关闭' });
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
    if(errEl){ errEl.style.display = ''; errEl.innerHTML = qSvg('ic_warning') + ' ' + esc(j.error || '表达式非法'); }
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
  if(!filter) return fail('请填写匹配条件');
  if(!await itcValidateFilter(filter)) return;
  if(kind === 'mirror'){
    if(!target) return fail('请填写目标地址');
    if(!/^https?:\/\/[^/\s]+/i.test(target)) return fail('目标地址需形如 http://host:port');
  } else {
    if(!script) return fail('请选择脚本文件');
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
  const ok = await itcSaveRules(wasNew ? '已新建规则' : '已保存修改');
  if(!ok) return;
  // 保存后保留编辑态：Ctrl+S 连按不会变成「又新建一条」
  itcS.dlgId = rule.id;
  { const ob = $('#itcDlgOk'); if(ob) ob.textContent = '保存'; }
  itcDlgBase = itcDlgSnapshot();
  if(!keepOpen) itcDlgClose();
}

// ---------- 右键菜单 ----------
function itcMoveSubHide(){
  const s = document.getElementById('itcMenuSub');
  if(s){ if(window.QMOTION) QMOTION.leaveAndRemove(s, 'menu'); else s.remove(); }
}
function itcMenuClose(){ const m = $('#itcMenu'); if(m) m.classList.remove('show'); itcMoveSubHide(); }
// ：「移动到」由「原地换内容 + ← 返回」改成右侧浮出二级菜单（与其它菜单同手感：移开即收）
function itcMoveSubShow(anchor){
  itcMoveSubHide();
  const s = document.createElement('div');
  s.id = 'itcMenuSub';
  s.className = 'bpmenu show rwsubmenu';
  s.innerHTML = '<div class="mi" data-imove="">（不归类）</div>'
    + itcFolders().map(f => `<div class="mi" data-imove="${esc(f)}">${esc(f)}</div>`).join('');
  document.body.appendChild(s);
  ctxSubPlace(s, anchor, -2);
  s.addEventListener('click', (e) => {
    e.stopPropagation();                      // 点子菜单自身（含 4px padding）不许被当成「点外面」
    const mi = e.target.closest('.mi[data-imove]'); if(!mi) return;
    const f = mi.getAttribute('data-imove') || '';
    let opts = {};
    try{ opts = JSON.parse($('#itcMenu').dataset.ctx || '{}'); }catch(err){}
    itcMenuClose();
    if(itcS.sel.size > 1) itcMoveSelTo(f); else if(opts.rule) itcMoveTo(opts.rule.id, f);
  });
}
function itcMenuOpen(e, opts){
  const m = $('#itcMenu');
  if(!m) return;
  const items = [];
  if(opts.rule){
    items.push({ act: 'edit', label: '编辑' });
    items.push({ act: opts.rule.enabled === false ? 'enable' : 'disable', label: opts.rule.enabled === false ? '启用' : '停用' });
    items.push({ act: 'dup', label: '复制副本' });
    items.push({ sep: true });
    const folders = itcFolders();
    itcS.sel.add(opts.rule.id);
    const n = itcS.sel.size;
    items.push({ act: 'move', label: (n > 1 ? ('移动选中的 ' + n + ' 条到') : '移动到'), sub: true });
    items.push({ act: 'del', label: n > 1 ? ('删除选中的 ' + n + ' 条') : '删除' });
  } else if(opts.folder){
    // （批二）：文件夹菜单与另三张列表同构。
    // 若当前已勾选了规则（itcS.sel 非空）⇒ 视为「文件夹 + 规则混选」：
    // 只开放 启用/禁用、删除、导入、导出，其余置灰（用户定板）。
    const mixed = itcS.sel.size > 0;
    const fs = itcFolders();
    const inF = itcRules().filter(r => (r.folder || '') === opts.folder);
    const allOn = inF.length > 0 && inF.every(r => r.enabled !== false);
    const dis = (b) => !!b;
    items.push({ act: 'newrule',   label: '新建',   dis: dis(mixed) });
    items.push({ act: allOn ? 'grpoff' : 'grpon', label: allOn ? '禁用' : '启用' });
    items.push({ act: 'renfolder', label: '重命名', dis: dis(mixed) });
    items.push({ sep: true });
    items.push({ act: 'fup',   label: '上移', dis: dis(mixed || fs.indexOf(opts.folder) <= 0) });
    items.push({ act: 'fdown', label: '下移', dis: dis(mixed || fs.indexOf(opts.folder) >= fs.length - 1) });
    items.push({ sep: true });
    items.push({ act: 'import', label: '导入' });
    items.push({ act: 'export', label: '导出' });
    items.push({ sep: true });
    items.push({ act: 'delfolder', label: '删除' });
  }
  m.innerHTML = items.map(it => it.sep ? '<div class="sep"></div>'
      : `<div class="mi${it.dis ? ' dis' : ''}"${it.dis ? '' : ` data-act="${it.act}"`}>${esc(it.label)}${it.sub ? '<span class="tail"><span class="chev">›</span></span>' : ''}</div>`).join('');
  m.dataset.ctx = JSON.stringify(opts);
  m.classList.add('show');
  // ：定位统一走 ctxPlace（原先写死 200 / 200 估算）
  ctxPlace(m, e.clientX, e.clientY, 8);
}
async function itcMenuAction(act){
  let opts = {};
  try{ opts = JSON.parse($('#itcMenu').dataset.ctx || '{}'); }catch(e){}
  const rule = opts.rule, folder = opts.folder;
  if(act === 'edit'){ itcMenuClose(); itcDlgOpen(rule); return; }
  if(act === 'enable' || act === 'disable'){
    const ids = itcS.sel.size > 1 ? Array.from(itcS.sel) : [rule.id];
    ids.forEach(id => { const r = itcFind(id); if(r) r.enabled = (act === 'enable'); });
    itcMenuClose(); itcSaveRules(act === 'enable' ? '已启用' : '已停用'); return;
  }
  if(act === 'dup'){ itcMenuClose(); itcDuplicate(rule.id); return; }
  if(act === 'del'){
    const ids = itcS.sel.size > 1 ? Array.from(itcS.sel) : [rule.id];
    itcMenuClose(); itcDelete(ids); return;
  }
  // 「移动到」已改成右侧浮出二级菜单（见 itcMoveSubShow），这里不再有钻取分支。
  if(act === 'renfolder'){ itcMenuClose(); itcRenameFolder(folder); return; }
  if(act === 'delfolder'){
    itcMenuClose();
    // 混选：文件夹 + 已勾选的规则一起删（分开报夹数与条数）
    if(itcS.sel.size) await itcDeleteSel(folder, Array.from(itcS.sel));
    else await itcDeleteFolder(folder);
    return;
  }
  // （批二）：文件夹菜单的其余动作
  if(act === 'newrule'){ itcMenuClose(); itcNewFolder = folder || ''; itcDlgOpen(null); return; }
  if(act === 'grpon' || act === 'grpoff'){
    itcMenuClose();
    const on = act === 'grpon';
    itcRules().forEach(r => { if((r.folder || '') === folder) r.enabled = on; });
    itcSaveRules(on ? '已启用该文件夹' : '已禁用该文件夹');
    return;
  }
  if(act === 'fup' || act === 'fdown'){ itcMenuClose(); await itcMoveFolder(folder, act === 'fup' ? -1 : 1); return; }
  if(act === 'import'){ itcMenuClose(); itcImport(); return; }
  if(act === 'export'){ itcMenuClose(); itcExport(); return; }
  itcMenuClose();
}

// ---------- 导入 / 导出 ----------
// （批二）：导出 .config；有勾选（规则）就只导出勾选的，否则整表。
function itcExport(){
  const all = itcRules();
  const picked = itcS.sel.size ? all.filter(r => itcS.sel.has(r.id)) : all;
  if(!picked.length){ toast('没有可导出的规则'); return; }
  const data = { _type:'qing-interceptor', _version: 2, kind: itcS.kind, folders: itcFolders(), rules: picked };
  qingConfigDownload('qing-' + (itcS.kind === 'mirror' ? 'mirror' : 'script') + '-rules.config', data);
  toast('已导出 ' + picked.length + ' 条规则');
}
// （批二）：导入 .config = 全局导入；文件夹与规则重名加全角序号（首次从（1）开始）。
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
      });
      const kind = itcS.kind;
      const exist = new Set(itcS.rules.map(r => r.id));
      let n = 0;
      arr.forEach(r => {
        if(!r || !r.filter) return;
        const fo = String(r.folder || '');
        const folder = fo ? (fmap[fo] !== undefined ? fmap[fo] : fo) : '';
        if(folder && fs.indexOf(folder) < 0) fs.push(folder);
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
      if(!n){ toast('文件里没有可导入的规则（必须带 filter 字段）'); return; }
      itcSave({ config: { [itcFolderKey(itcS.kind)]: fs }, rules: itcS.rules }, '已导入 ' + n + ' 条');
    }catch(e){ toast('导入失败：' + e.message); }
  });
}

// ---------- 事件绑定（只在首次进入时挂一次） ----------
let itcBound = false;
function itcBindOnce(){
  if(itcBound) return;
  itcBound = true;
  const on = (sel, ev, fn) => { const el = $(sel); if(el) el.addEventListener(ev, fn); };
  on('#itcEnabled', 'change', e => itcSetCfg({ [itcCfgKey(itcS.kind)]: e.target.checked },
    e.target.checked ? '已启用' : '已停用'));
  on('#itcSearch', 'input', e => { itcS.q = e.target.value; itcRender(); });
  on('#itcAll', 'change', e => itcSelectAll(e.target.checked));
  on('#itcNew', 'click', () => itcDlgOpen(null));
  on('#itcNewFolder', 'click', itcAddFolder);
  on('#itcImport', 'click', itcImport);
  on('#itcExport', 'click', itcExport);

  // 行级：勾选框（选中）、双击（编辑）、右键（菜单）、文件夹行的勾选框（整组选中）
  const body = $('#itcRows');
  if(body){
    body.addEventListener('click', e => {
      const chk = e.target.closest('.itc-chk');
      if(chk){
        const id = chk.dataset.id;
        if(e.shiftKey && itcS.anchor && itcS.anchor !== id){
          const ids = itcFiltered().map(r => r.id);
          const a = ids.indexOf(itcS.anchor), b = ids.indexOf(id);
          if(a >= 0 && b >= 0){
            const [lo, hi] = a <= b ? [a, b] : [b, a];
            const on = chk.checked;
            for(let i = lo; i <= hi; i++){ if(on) itcS.sel.add(ids[i]); else itcS.sel.delete(ids[i]); }
          }
        } else itcToggleSel(id, chk.checked);
        itcRender();
        return;
      }
      const fchk = e.target.closest('.itc-fchk');
      if(fchk){
        const f = fchk.dataset.folder;
        const on = fchk.checked;
        itcRulesOf(itcS.kind).filter(r => (r.folder || '') === f)
          .forEach(r => { if(on) itcS.sel.add(r.id); else itcS.sel.delete(r.id); });
        itcRender();
        return;
      }
    });
    // （问题3）：点列表空白取消选中。拦截器的选中由勾选框表达 ⇒ 清空后必须重绘同步勾选态。
    bindBlankDeselect(body, () => {
      if(!itcS.sel.size) return;
      itcS.sel.clear(); itcRender();
    });
    body.addEventListener('dblclick', e => {
      const tr = e.target.closest('tr[data-id]');
      if(tr){ const r = itcFind(tr.dataset.id); if(r) itcDlgOpen(r); return; }
      const frow = e.target.closest('tr[data-folder]');
      if(frow) itcRenameFolder(frow.dataset.folder);
    });
    body.addEventListener('contextmenu', e => {
      e.preventDefault();
      const tr = e.target.closest('tr[data-id]');
      if(tr){
        const r = itcFind(tr.dataset.id);
        if(!r) return;
        if(!itcS.sel.has(r.id)){ itcS.sel.clear(); itcS.sel.add(r.id); itcRender(); }
        itcMenuOpen(e, { rule: r });
        return;
      }
      const frow = e.target.closest('tr[data-folder]');
      if(frow){ itcMenuOpen(e, { folder: frow.dataset.folder }); return; }
      itcMenuClose();
    });
  }

  const menu = $('#itcMenu');
  if(menu){
    // 委托挂 document：菜单内容是动态重建的，绑在菜单自己身上会随 innerHTML 一起丢失。
    document.addEventListener('click', e => {
      const mi = e.target.closest('#itcMenu .mi');
      if(mi){
        if(mi.dataset.act === 'move'){ SUBHOVER.press(mi); return; }   // 悬停/点击同一路径
        itcMenuAction(mi.dataset.act); return;
      }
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
    // 列表快捷键：Ctrl+A 全选、空格切换启停、Delete 删除（与断点列表一致）
    if(typeof MIRROR_WIN === 'undefined' || !MIRROR_WIN) return;
    const typing = e.target && /INPUT|TEXTAREA|SELECT/.test(e.target.tagName);
    if(typing) return;
    const ctrl = e.ctrlKey || e.metaKey;
    if(ctrl && e.key.toLowerCase() === 'a'){ e.preventDefault(); itcSelectAll(true); return; }
    if(ctrl && e.key.toLowerCase() === 'n'){ e.preventDefault(); itcDlgOpen(null); return; }
    const ids = Array.from(itcS.sel);
    if(e.key === ' ' && ids.length){
      e.preventDefault();
      const anyOff = ids.some(id => { const r = itcFind(id); return r && r.enabled === false; });
      ids.forEach(id => { const r = itcFind(id); if(r) r.enabled = anyOff; });
      itcSaveRules(anyOff ? '已启用' : '已停用');
      return;
    }
    if(e.key === 'Delete' && ids.length){ e.preventDefault(); itcDelete(ids); }
  });
}

// ---------- 窗口入口 ----------
async function initInterceptWindow(){
  document.body.classList.add('interceptwin');
  // ：拦截器已拆成 /mirror 与 /script 两个独立窗口。
  // 窗口判定用全局常量（定义在 init 上方），这里只加 body class。
  if(typeof MIRROR_WIN !== 'undefined' && MIRROR_WIN) document.body.classList.add('mirrorwin');
  if(typeof SCRIPT_WIN !== 'undefined' && SCRIPT_WIN) document.body.classList.add('scriptwin');
  document.title = '拦截器 — qing';
  // 标题随窗口变（两个独立窗口各自有自己的名字）
  if(typeof MIRROR_WIN !== 'undefined' && MIRROR_WIN) document.title = '镜像 — qing';
  else if(typeof SCRIPT_WIN !== 'undefined' && SCRIPT_WIN) document.title = '脚本 — qing';
  // 固定 kind：/mirror 只服务镜像，/script 只服务脚本（页签栏已隐藏）
  if(typeof MIRROR_WIN !== 'undefined' && MIRROR_WIN) itcS.kind = 'mirror';
  else if(typeof SCRIPT_WIN !== 'undefined' && SCRIPT_WIN) itcS.kind = 'script';
  try{ const t = localStorage.getItem(THEME_KEY); if(t) applyTheme(t, false); }catch(e){}
  try{
    const tr = await fetch(CORE + '/api/theme');
    if(tr.ok){ applyThemeKernel(await tr.json()); }
  }catch(e){}
  itcBindOnce();
  await itcLoad();
  itcRender();
  hideBootMask();

  // （需求2）：从详情「拦截器」页签跳过来 → 切到目标类型 + 选中 + 打开编辑对话框
  {
    const hit = interceptorOpenTake(['mirror', 'script']);
    if(hit){ if(!itcFocusRule(hit.kind, hit.id)) toast('该规则已不存在（可能已被删除）'); }
    else if(typeof MIRROR_WIN !== 'undefined' && MIRROR_WIN && takeMirrorAddIntent()) itcDlgOpen(null);
  }
  // 主窗口改了规则后切回本窗口时刷新
  window.addEventListener('focus', async () => {
    await itcLoad(); itcRender();
    // 需求2：本窗口已开着、主窗口点了「打开」→ 回到前台时把那条定位出来
    const hit = interceptorOpenTake(['mirror', 'script']);
    if(hit){ if(!itcFocusRule(hit.kind, hit.id)) toast('该规则已不存在（可能已被删除）'); }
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
          if(typeof toast === 'function') toast('规则已在其他位置更新，当前编辑内容已保留');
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
  if(!ok) toast(kind === 'script' ? '打开独立脚本窗口失败：当前环境不支持' : '打开独立镜像窗口失败：当前环境不支持');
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
      win:'/mirror', field:'mirrorEnabled', label:'镜像', tipKey:'mirrorEnabled',
      letter:'m', keys:['Ctrl+Shift+M', 'Shift+Alt+M', 'Alt+M'], intent:'qing.mirror.add' },
    // 脚本图标的右键菜单与 P 键快捷键由「脚本功能」那一块自己接管（ 起就有
    // 启用 / 脚本环境 / 添加规则 / 管理规则），这里只负责画图标和左键总开关，避免两套
    // 菜单/快捷键同时触发。
    { btn:'tbScript', path:'tbScriptPath', glyph:'ic_capture_script',
      win:'/script', field:'scriptEnabled', label:'脚本', tipKey:'scriptEnabled',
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
    toast('仅桌面版支持打开' + (path === '/mirror' ? '镜像' : '脚本') + '窗口');
    return false;
  };
  const paint = (it, on) => {
    it.on = !!on;
    const b = document.getElementById(it.btn);
    if(!b) return;
    b.classList.toggle('on', !!on);
    b.dataset.tip = it.label + (on ? '已启用' : '已禁用');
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
      if(!pr.ok){ toast('切换失败：HTTP ' + pr.status); return; }
      paint(it, cfg[it.field]);
      toast(it.label + (cfg[it.field] ? '已启用' : '已禁用'));
    }catch(e){ toast('切换失败：' + (e.message || e)); }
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
    m.innerHTML = thMenuHTML([
      { act:'toggle', label: it.on ? '禁用' : '启用', sc: it.keys[0] },
      { sep:1 },
      { act:'add', label:'添加规则', sc: it.keys[1] },
      { act:'manage', label:'管理规则', sc: it.keys[2] },
    ]);
    m.querySelectorAll('.mi[data-a]').forEach(el => {
      el.onclick = async (ev) => {
        ev.stopPropagation();
        const a = el.getAttribute('data-a');
        if(a === 'toggle'){
          await toggle(it);
          if(_msMenu === m && m.isConnected){
            const lbl = el.querySelector('span:first-child');
            if(lbl) lbl.textContent = it.on ? '禁用' : '启用';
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

  // 快捷键：Ctrl+Shift+X 切总开关 / Shift+Alt+X 添加 / Alt+X 管理（X = M / P）
  document.addEventListener('keydown', (e) => {
    if(e.repeat || isChildWin()) return;
    const tag = (document.activeElement && document.activeElement.tagName) || '';
    if(tag === 'INPUT' || tag === 'TEXTAREA' || (document.activeElement && document.activeElement.isContentEditable)) return;
    const k = String(e.key || '').toLowerCase();
    for(const it of map){
      if(it.ownMenu) continue;          // 脚本的 P 键由脚本功能块处理
      if(k !== it.letter) continue;
      if(e.ctrlKey && e.shiftKey && !e.altKey){ e.preventDefault(); toggle(it); return; }
      if(e.altKey && e.shiftKey && !e.ctrlKey){ e.preventDefault(); addRule(it); return; }
      if(e.altKey && !e.shiftKey && !e.ctrlKey){ e.preventDefault(); manage(it); return; }
    }
  });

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

