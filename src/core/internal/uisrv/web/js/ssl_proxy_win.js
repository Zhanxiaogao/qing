// ---------- SSL 解密策略（2026-11-10 重构：设置抽屉 → 独立「SSL代理」窗口）----------
// 为什么改：旧实现拿同一个文本框当两个字段用 —— 它既显示「当前策略的规则」，又当
// 「跳过解密的域名」提交；而设置抽屉里任何控件 change 都会整表 POST，
// 后端据此新建一条 exclude 策略并选中 ⇒ 策略被推成 exclude "*"（= 全部域名都不解密），
// 也就是用户报的「SSL 设置莫名其妙被改了」。
// 现在只有一套真源：
//   · 磁盘 %APPDATA%\qing\sslproxying.json（profiles / index / isEnabled）
//   · 接口 GET/PUT /api/sslproxying
// 本模块只做「读 → 展示 → 改 → 整体写回」，不再有第二个字段参与。
// 入口：顶栏 SSL 图标（左键=总开关 / 右键=禁用·启用 + SSL 设置…），窗口路由 /ssl。
let sslCfg = null;        // {profiles:[{id,name,mode,rules,silent,internal}], index, isEnabled, autoBypassOnFail, autoBypassSilentPin, autoBypassPromoteParent}
let sslCfgLoaded = false; // 载入闸门：从没成功载入过就不许写回（否则空配置会盖掉用户策略）
const sslState = { search:'', menuId:'', dlgId:null, tab:'policies' };
const sslAutoBypassState = { enabled: false, silentPin: false, promoteParent: false, items: [], busy: false };
const sslMainAbWatch = { initDone: false, count: 0, enabled: false, keys: new Set(), items: [], lastToastAt: 0 };
const SSL_OPEN_TAB_KEY = 'qing_open_ssl_tab';
const SSL_MODE_LABEL = { include:'拦截模式', exclude:'绕行模式' };

// sslNormCfg 把后端返回（或导入文件）收敛成前端唯一形状。
// 后端 Validate 更严，这里只是**展示前**的防御：字段缺失/类型不对时给默认值，
// 免得一行脏数据把整张表渲染成 undefined。
function sslNormCfg(d){
  const o = (d && typeof d === 'object') ? d : {};
  const raw = Array.isArray(o.profiles) ? o.profiles : [];
  const seen = Object.create(null);
  const profiles = [];
  raw.forEach(function(p, i){
    p = p || {};
    let id = String(p.id || ('p-' + i));
    while(seen[id]) id += '_';
    seen[id] = 1;
    profiles.push({
      id: id,
      name: String(p.name == null ? ('配置 ' + (i + 1)) : p.name),
      mode: p.mode === 'include' ? 'include' : 'exclude',
      rules: (Array.isArray(p.rules) ? p.rules : []).map(function(x){ return String(x).trim(); }).filter(Boolean),
      silent: !!p.silent,
      internal: !!p.internal
    });
  });
  let idx = Number(o.index);
  if(!Number.isInteger(idx) || idx < -1 || idx >= profiles.length) idx = profiles.length ? 0 : -1;
  return {
    profiles: profiles,
    index: idx,
    isEnabled: o.isEnabled !== false,
    // 默认关：抓包优先，仅后端显式回 true 才点亮。
    autoBypassOnFail: o.autoBypassOnFail === true,
    autoBypassSilentPin: o.autoBypassSilentPin === true,
    autoBypassPromoteParent: o.autoBypassPromoteParent === true
  };
}

async function sslLoad(){
  const r = await coreFetch('/api/sslproxying', { cache:'no-store' });
  if(!r.ok) throw new Error('HTTP ' + r.status);
  sslCfg = sslNormCfg(await r.json());
  sslCfgLoaded = true;
  sslAutoBypassState.enabled = sslCfg.autoBypassOnFail === true;
  sslAutoBypassState.silentPin = sslCfg.autoBypassSilentPin === true;
  sslAutoBypassState.promoteParent = sslCfg.autoBypassPromoteParent === true;
  sslSyncGlobal();
  sslRender();
  if(document.getElementById('sslAutoBypassPane') || document.getElementById('sslAutoBypassRows')){
    await sslAutoBypassLoad();
  }
  return sslCfg;
}

// sslSave 整体写回（后端只有「整份替换」，没有增量接口）。
// 失败时重新拉一次再渲染：写坏的中间态不能留在界面上，否则显示的和磁盘上的不一致。
async function sslSave(){
  if(!sslCfg || !sslCfgLoaded) throw new Error('SSL 配置尚未载入');
  const body = JSON.stringify({
    profiles: sslCfg.profiles,
    index: sslCfg.index,
    isEnabled: sslCfg.isEnabled,
    autoBypassOnFail: sslCfg.autoBypassOnFail === true,
    autoBypassSilentPin: !!sslCfg.autoBypassSilentPin,
    autoBypassPromoteParent: !!sslCfg.autoBypassPromoteParent
  });
  const r = await coreFetch('/api/sslproxying', {
    method:'PUT', body: body
  });
  let rawText = '';
  try{ rawText = await r.text(); }catch(e){}
  let d = null;
  if(rawText){
    try{ d = JSON.parse(rawText); }catch(e){}
  }
  if(!r.ok){
    const msg = (d && (d.error || d.message)) || String(rawText || '').trim().slice(0, 200) || ('HTTP ' + r.status);
    try{ await sslLoad(); }catch(e2){}
    throw new Error(msg);
  }
  if(d && Array.isArray(d.profiles)) sslCfg = sslNormCfg(d);
  sslSyncGlobal();
  sslRender();
  if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
  return sslCfg;
}

// sslSyncGlobal 让顶栏图标 / 设置面板 / SSL 窗口的总开关跟上 —— 读写的都是 isEnabled 这一份。
function sslSyncGlobal(){
  if(!sslCfg) return;
  const on = !!sslCfg.isEnabled;
  if(typeof sslEnabled !== 'undefined') sslEnabled = on;
  const box = $('#setAutoDecrypt');
  if(box) box.checked = on;
  const chk = document.getElementById('sslEnabledChk');
  if(chk) chk.checked = on;
  if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
}

function sslLockSvg(){
  return qSvg('ic_capture_ssl_proxying', 'ssllock', 'width="12" height="12"');
}
function sslHostSummary(p){
  const n = (p.rules || []).length;
  if(!n) return '—';
  if(n === 1) return String(p.rules[0]);
  return n + ' 项';
}

// 生效的那一条用 index 记录（后端模型就是「同一时刻只有一条生效」），
// 所以行上没有 enabled 字段 —— 单选即可，避免出现「两条都开着」的歧义。
function sslRender(){
  const tb = document.getElementById('sslRows');
  if(!tb || !sslCfg) return;
  qlistAttach('sslRows');
  const q = String(sslState.search || '').trim().toLowerCase();
  const list = sslCfg.profiles.map(function(p, i){ return { p: p, i: i }; })
    .filter(function(x){
      if(!q) return true;
      const hay = (x.p.name + ' ' + (x.p.rules || []).join(' ')).toLowerCase();
      return hay.indexOf(q) >= 0;
    });
  tb.innerHTML = list.map(function(x){
    const p = x.p, on = x.i === sslCfg.index;
    return '<tr data-i="' + x.i + '" data-sid="' + esc(p.id || String(x.i)) + '">'
      + '<td class="c-chk qlist-chk"><span class="sslradio' + (on ? ' on' : '') + '" role="radio" aria-checked="' + (on ? 'true' : 'false') + '"></span></td>'
      + '<td><span class="nm"><span>' + esc(p.name || '未命名') + '</span>' + (p.internal ? sslLockSvg() : '') + (on ? '<span class="qlist-badge">当前</span>' : '') + '</span></td>'
      + '<td class="sslhosts">' + esc(sslHostSummary(p)) + '</td>'
      + '<td class="sslmode">' + esc(SSL_MODE_LABEL[p.mode] || SSL_MODE_LABEL.exclude) + '</td>'
      + '</tr>';
  }).join('');
  if(window.QLIST && QLIST.syncRows) QLIST.syncRows('sslRows');
  const em = document.getElementById('sslEmpty');
  if(em){
    em.textContent = q ? '未找到匹配的策略' : '暂无 SSL 策略';
    em.style.display = list.length ? 'none' : 'block';
  }
}

// 选中一条策略 = 让它生效；index = -1 表示「没有策略生效」= 全部解密。
async function sslSetActive(i){
  if(!sslCfg) return;
  if(i >= sslCfg.profiles.length) i = -1;
  if(sslCfg.index === i){ sslRender(); return; }
  sslCfg.index = i;
  sslRender();
  try{ await sslSave(); }
  catch(e){
    toast('保存失败：' + (e.message || e));
    try{ await sslLoad(); }catch(e2){}
  }
}

// ---- 新建 / 编辑对话框 ----

function sslDlgGutter(){
  const ta = document.getElementById('sslDlgRules');
  const g = document.getElementById('sslDlgGutter');
  if(!ta || !g) return;
  const rows = Math.max(1, ta.value.split('\n').length, 12);
  const nums = [];
  for(let i = 1; i <= rows; i++) nums.push(String(i));
  g.textContent = nums.join('\n');
  g.scrollTop = ta.scrollTop;
}
// 「不显示绕行流量」只在绕行模式下有意义（拦截模式下没有「绕行流量」可显示）。
function sslDlgModeSync(){
  const el = document.querySelector('#sslDlgMode input[name=sslmode]:checked');
  const ex = !el || el.value === 'exclude';
  const cb = document.getElementById('sslDlgSilent');
  const lab = document.getElementById('sslDlgSilentLab');
  if(cb){ cb.disabled = !ex; if(!ex) cb.checked = false; }
  if(lab){ lab.classList.toggle('sslsilentoff', !ex); lab.title = ex ? '' : '仅「绕行模式」有效'; }
}
let sslDlgBase = '';   // 2026-11-18：打开/保存时的表单指纹
function sslDlgSnapshot(){
  const nm = document.getElementById('sslDlgName');
  const el = document.querySelector('#sslDlgMode input[name=sslmode]:checked');
  const cb = document.getElementById('sslDlgSilent');
  const ta = document.getElementById('sslDlgRules');
  return JSON.stringify({
    name: String((nm && nm.value) || ''),
    mode: (el && el.value) || '',
    silent: !!(cb && cb.checked),
    rules: String((ta && ta.value) || ''),
  });
}
function sslDlgDirty(){
  const d = document.getElementById('sslDlg');
  if(!d || !d.classList.contains('show') || !sslDlgBase) return false;
  return sslDlgSnapshot() !== sslDlgBase;
}
async function requestCloseSslDlg(){
  if(!sslDlgDirty()){ sslDlgClose(); return; }
  const ok = await openConfirm({ text: '有未保存的修改，确定放弃并关闭？', okText: '放弃并关闭' });
  if(ok) sslDlgClose();
}
function sslDlgOpen(id){
  if(!sslCfg) return;
  const p = id ? sslCfg.profiles.find(function(x){ return x.id === id; }) : null;
  sslState.dlgId = p ? p.id : null;
  const t = document.getElementById('sslDlgTitle');
  if(t) t.textContent = p ? '编辑SSL代理' : '新建SSL代理';
  { const ob = document.getElementById('sslDlgOk'); if(ob) ob.textContent = p ? '保存' : '添加'; }
  const nm = document.getElementById('sslDlgName');
  if(nm) nm.value = p ? (p.name || '') : '未命名';
  const mode = p ? p.mode : 'include';
  document.querySelectorAll('#sslDlgMode input[name=sslmode]').forEach(function(r){ r.checked = (r.value === mode); });
  const cb = document.getElementById('sslDlgSilent');
  if(cb) cb.checked = p ? !!p.silent : false;
  const ta = document.getElementById('sslDlgRules');
  if(ta) ta.value = p ? (p.rules || []).join('\n') : '';
  sslDlgModeSync(); sslDlgGutter();
  sslDlgBase = sslDlgSnapshot();
  const mask = document.getElementById('sslDlg');
  if(mask) mask.classList.add('show');
  setTimeout(function(){ try{ if(nm){ nm.focus(); nm.select(); } }catch(e){} }, 0);
}
function sslDlgClose(){
  sslState.dlgId = null;
  sslDlgBase = '';
  const mask = document.getElementById('sslDlg');
  if(mask) mask.classList.remove('show');
}
async function sslDlgOk(opts){
  const keepOpen = !!(opts && opts.close === false);
  if(!sslCfg) return;
  // 2026-11-18 复核 N3-5：并发触发（双击「添加」/自动重复）只允许一次在飞
  if(sslState.saving){ toast('正在保存…'); return; }
  const nm = document.getElementById('sslDlgName');
  const name = String((nm && nm.value) || '').trim() || '未命名';
  const el = document.querySelector('#sslDlgMode input[name=sslmode]:checked');
  const mode = (el && el.value === 'exclude') ? 'exclude' : 'include';
  const cb = document.getElementById('sslDlgSilent');
  const silent = !!(cb && cb.checked) && mode === 'exclude';
  const ta = document.getElementById('sslDlgRules');
  const rules = String((ta && ta.value) || '').split(/\r?\n/)
    .map(function(x){ return x.trim(); })
    .filter(function(x){ return x && x.charAt(0) !== '#'; });
  if(!rules.length){ toast('请至少填一条规则（一行一个域名）'); if(ta) ta.focus(); return; }
  const id = sslState.dlgId;
  let createdId = '';
  if(id){
    const p = sslCfg.profiles.find(function(x){ return x.id === id; });
    if(!p){ sslDlgClose(); return; }
    if(p.internal){ toast('内置策略不可编辑'); sslDlgClose(); return; }
    p.name = name; p.mode = mode; p.rules = rules; p.silent = silent;
  } else {
    // 2026-11-18 复核 N2-1：先定 id 再 push，保存成功后按 id 回找 —— 不依赖
    // 「后端原样回显且顺序不变」，也不会在兜底时指到别人的策略上。
    createdId = 'custom-' + Date.now();
    sslCfg.profiles.push({
      id: createdId, name: name, mode: mode,
      rules: rules, silent: silent, internal: false
    });
  }
  sslState.saving = true;   // 从这里到 finally 之间是唯一的在飞窗口（之后才有 await）
  // 基线取「发起保存那一刻」的值：保存期间用户又改了表单时，改动仍算脏（复核 N4-2）
  const snapBeforeSave = sslDlgSnapshot();
  try{
    sslRender();
    await sslSave();
    toast(id ? '已保存' : ('已新建「' + name + '」；点行首圆点让它生效'));
    if(!id){
      // 2026-11-18 复核 NEW-1/N2-1：新建保存后转编辑态 —— 连按 Ctrl+S 不再 push 第二条。
      // 按**本次生成的 id** 回找（服务端原样回显，id 不会变）。
      const created = createdId ? (sslCfg.profiles || []).find(function(x){ return x.id === createdId; }) : null;
      if(created){
        sslState.dlgId = created.id;
        const tt = document.getElementById('sslDlgTitle');
        if(tt) tt.textContent = '编辑SSL代理';
        const ob = document.getElementById('sslDlgOk');
        if(ob) ob.textContent = '保存';
      }
    }
    sslDlgBase = snapBeforeSave;
    if(!keepOpen) sslDlgClose();
  }catch(e){
    // 失败回滚：以内核为准重拉一次，别让列表停在「改好了」的假象（2026-11-18 复核 GAP-6）
    try{ await sslLoad(); }catch(e2){}
    toast('保存失败：' + (e.message || e));
  }finally{
    sslState.saving = false;
  }
}

// ---- 行操作（右键菜单与快捷键共用）----

async function sslDelete(id){
  if(!sslCfg) return;
  const i = sslCfg.profiles.findIndex(function(x){ return x.id === id; });
  if(i < 0) return;
  const p = sslCfg.profiles[i];
  if(p.internal){ toast('内置策略不可删除'); return; }
  const ok = await openConfirm({ text: '确定删除策略「' + (p.name || '未命名') + '」？', okText: '删除' });
  if(!ok) return;
  sslCfg.profiles.splice(i, 1);
  if(sslCfg.index === i){
    sslCfg.index = sslCfg.profiles.length ? Math.min(i, sslCfg.profiles.length - 1) : -1;
  } else if(sslCfg.index > i){
    sslCfg.index -= 1;
  }
  sslRender();
  if(window.QLIST && QLIST.clearSelected) QLIST.clearSelected('sslRows');
  try{ await sslSave(); toast('已删除'); }
  catch(e){ toast('保存失败：' + (e.message || e)); }
}

async function sslDeleteBatch(ids){
  if(!sslCfg) return;
  const uniq = Array.from(new Set((ids || []).filter(Boolean)));
  if(!uniq.length) return;
  if(uniq.length === 1){ await sslDelete(uniq[0]); return; }
  const removable = uniq.filter(function(id){
    const p = sslCfg.profiles.find(function(x){ return x.id === id; });
    return p && !p.internal;
  });
  const skipped = uniq.length - removable.length;
  if(!removable.length){ toast('选中的均为内置策略，不可删除'); return; }
  const tip = '确定删除选中的 ' + removable.length + ' 条自定义 SSL 策略？'
    + (skipped ? ('（将跳过 ' + skipped + ' 条内置策略）') : '');
  const ok = await openConfirm({ text: tip, okText: '删除' });
  if(!ok) return;
  const rmSet = new Set(removable);
  const activeId = (sslCfg.index >= 0 && sslCfg.profiles[sslCfg.index]) ? sslCfg.profiles[sslCfg.index].id : null;
  sslCfg.profiles = sslCfg.profiles.filter(function(p){ return !rmSet.has(p.id); });
  if(activeId){
    const ni = sslCfg.profiles.findIndex(function(p){ return p.id === activeId; });
    sslCfg.index = ni >= 0 ? ni : (sslCfg.profiles.length ? 0 : -1);
  } else {
    sslCfg.index = -1;
  }
  sslRender();
  if(window.QLIST && QLIST.clearSelected) QLIST.clearSelected('sslRows');
  try{
    await sslSave();
    toast('已删除 ' + removable.length + ' 条策略' + (skipped ? ('（跳过 ' + skipped + ' 条内置策略）') : ''));
  }catch(e){ toast('保存失败：' + (e.message || e)); }
}

async function sslDuplicate(id){
  if(!sslCfg) return;
  const i = sslCfg.profiles.findIndex(function(x){ return x.id === id; });
  if(i < 0) return;
  const src = sslCfg.profiles[i];
  const cp = {
    id: 'custom-' + Date.now(),
    name: (src.name || '未命名') + ' 副本',
    mode: src.mode, rules: (src.rules || []).slice(),
    silent: !!src.silent, internal: false
  };
  sslCfg.profiles.splice(i + 1, 0, cp);
  if(sslCfg.index > i) sslCfg.index += 1;   // 生效项不能因为插入而漂到隔壁
  sslRender();
  try{ await sslSave(); toast('已复制为「' + cp.name + '」'); }
  catch(e){ toast('保存失败：' + (e.message || e)); }
}

async function sslMove(id, dir){
  if(!sslCfg) return;
  const i = sslCfg.profiles.findIndex(function(x){ return x.id === id; });
  const j = i + (dir < 0 ? -1 : 1);
  if(i < 0 || j < 0 || j >= sslCfg.profiles.length) return;
  // index 表示「哪一条生效」⇒ 交换元素后要按 id 重新定位，否则生效项会跟着位置跑
  const activeId = sslCfg.index >= 0 ? sslCfg.profiles[sslCfg.index].id : null;
  const t = sslCfg.profiles[i]; sslCfg.profiles[i] = sslCfg.profiles[j]; sslCfg.profiles[j] = t;
  if(activeId) sslCfg.index = sslCfg.profiles.findIndex(function(x){ return x.id === activeId; });
  sslRender();
  try{ await sslSave(); }
  catch(e){ toast('保存失败：' + (e.message || e)); }
}

// ---- 右键菜单 ----

function sslMenuClose(){
  sslState.menuId = null;
  const m = document.getElementById('sslMenu');
  if(m){ m.classList.remove('show'); m.innerHTML = ''; }
}
function sslVisibleSelectedIds(fallbackId){
  const list = (window.QLIST && QLIST.getVisibleSelected) ? QLIST.getVisibleSelected('sslRows') : [];
  if(list.length) return list;
  return fallbackId ? [fallbackId] : [];
}
function sslRowMenu(x, y, id){
  if(!sslCfg) return;
  const i = sslCfg.profiles.findIndex(function(p){ return p.id === id; });
  if(i < 0) return;
  const p = sslCfg.profiles[i];
  const m = document.getElementById('sslMenu');
  if(!m) return;
  sslState.menuId = id;
  const selIds = sslVisibleSelectedIds(id);
  const multi = selIds.length > 1;
  const removable = selIds.filter(function(sid){
    const item = sslCfg.profiles.find(function(x){ return x.id === sid; });
    return item && !item.internal;
  });
  const on = (i === sslCfg.index);
  m.innerHTML = menuRender([
    { label:'新建',     sc:'Ctrl+N',     attr:{'data-act':'new'},    always:true },
    { label:'复制副本', sc:'Ctrl+D',     attr:{'data-act':'copy'},   always:true,
      disabled: multi, why:'多选时不支持复制副本' },
    { sep:true },
    { label: on ? '停用' : '启用', sc:'Space', attr:{'data-act':'toggle'}, always:true,
      disabled: multi, why:'SSL 策略仅支持单条生效' },
    { sep:true },
    { label:'编辑',     sc:'Ctrl+Enter', attr:{'data-act':'edit'},   always:true,
      disabled: multi || p.internal, why: multi ? '多选时不支持编辑' : '内置策略不可编辑' },
    { label:'删除',     sc:'Delete',     attr:{'data-act':'del'},    always:true,
      disabled: !removable.length, why: multi ? '选中的均为内置策略，不可删除' : '内置策略不可删除' },
    { sep:true },
    { label:'上移',     sc:'Ctrl+\u2191', attr:{'data-act':'up'},     always:true,
      disabled: multi || i <= 0, why: multi ? '多选时不支持上移' : '已经是第一条' },
    { label:'下移',     sc:'Ctrl+\u2193', attr:{'data-act':'down'},   always:true,
      disabled: multi || i >= sslCfg.profiles.length - 1, why: multi ? '多选时不支持下移' : '已经是最后一条' },
    { sep:true },
    { label:'导入',     sc:'Ctrl+I',     attr:{'data-act':'import'}, always:true },
    { label:'导出',     sc:'Ctrl+E',     attr:{'data-act':'export'}, always:true }
  ], {}, { cls:'mi', noTick:true, scClass:'sc', disClass:'dis' }).html;
  m.classList.add('show');
  ctxPlace(m, x, y, 6);
}
async function sslMenuAct(act){
  const id = sslState.menuId;
  const selIds = sslVisibleSelectedIds(id);
  const multi = selIds.length > 1;
  const list = sslCfg ? sslCfg.profiles : [];
  const i = id ? list.findIndex(function(p){ return p.id === id; }) : -1;
  sslMenuClose();
  if(act === 'new'){ sslDlgOpen(null); return; }
  if(act === 'import'){ sslImportPick(); return; }
  if(act === 'export'){ await sslExport(selIds.length ? selIds : id); return; }
  if(act === 'del'){
    if(multi) await sslDeleteBatch(selIds);
    else if(i >= 0) await sslDelete(id);
    return;
  }
  if(multi){
    const whyMap = { copy:'多选时不支持复制副本', toggle:'SSL 策略仅支持单条生效', edit:'多选时不支持编辑', up:'多选时不支持上移', down:'多选时不支持下移' };
    if(whyMap[act]) toast(whyMap[act]);
    return;
  }
  if(i < 0) return;
  if(act === 'toggle'){ await sslSetActive(i === sslCfg.index ? -1 : i); return; }
  if(act === 'edit'){ sslDlgOpen(id); return; }
  if(act === 'copy'){ await sslDuplicate(id); return; }
  if(act === 'up'){ await sslMove(id, -1); return; }
  if(act === 'down'){ await sslMove(id, 1); return; }
}

// ---- 导入 / 导出 ----
// 导入格式（宽松）：{profiles:[{name,mode,rules,silent}]} / [profile] / 单个 profile。
// 规则既接受数组也接受「换行/逗号/分号分隔」的字符串，兼容常见 JSON 导入格式。
function sslImportPick(){
  const f = document.getElementById('sslImportFile');
  if(!f){ toast('当前环境不支持文件选择'); return; }
  f.value = '';   // 同一个文件连选两次也要能触发 change
  f.click();
}
async function sslImportFile(ev){
  if(!sslCfg) return;
  const file = ev && ev.target && ev.target.files && ev.target.files[0];
  if(!file) return;
  let data = null;
  try{ data = JSON.parse(await file.text()); }
  catch(e){ toast('导入失败：不是有效的 JSON 文件'); return; }
  const arr = Array.isArray(data) ? data : (data && Array.isArray(data.profiles) ? data.profiles : [data]);
  const add = [];
  (arr || []).forEach(function(it, n){
    if(!it || typeof it !== 'object') return;
    const rules = (Array.isArray(it.rules)
        ? it.rules
        : String(it.rules == null ? '' : it.rules).split(/[\r\n,;]+/))
      .map(function(x){ return String(x).trim(); }).filter(Boolean);
    if(!rules.length) return;
    add.push({
      id: 'custom-' + Date.now() + '-' + n,
      name: String(it.name == null ? ('导入的策略 ' + (n + 1)) : it.name),
      mode: it.mode === 'include' ? 'include' : 'exclude',
      rules: rules, silent: !!it.silent, internal: false
    });
  });
  if(!add.length){ toast('文件里没有可导入的策略（需要 profiles[].rules）'); return; }
  sslCfg.profiles = sslCfg.profiles.concat(add);
  sslRender();
  try{ await sslSave(); toast('已导入 ' + add.length + ' 条策略'); }
  catch(e){ toast('保存失败：' + (e.message || e)); }
}
function sslB64(str){
  const bytes = new TextEncoder().encode(str);
  let bin = '';
  for(let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin);
}
async function sslExport(idsOrId){
  if(!sslCfg) return;
  const raw = Array.isArray(idsOrId) ? idsOrId : (idsOrId ? [idsOrId] : []);
  const seen = new Set();
  const picked = [];
  raw.forEach(function(id){
    if(!id || seen.has(id)) return;
    seen.add(id);
    const hit = sslCfg.profiles.find(function(x){ return x.id === id; });
    if(hit) picked.push(hit);
  });
  if(!picked.length && sslCfg.index >= 0 && sslCfg.profiles[sslCfg.index]) picked.push(sslCfg.profiles[sslCfg.index]);
  if(!picked.length){ toast('没有可导出的策略'); return; }
  const payload = {
    version: 1, tool: 'qing', exportedAt: new Date().toISOString(),
    profiles: picked.map(function(p){ return { name: p.name, mode: p.mode, rules: p.rules, silent: !!p.silent }; })
  };
  const name = picked.length === 1
    ? (String(picked[0].name || 'ssl-proxying').replace(/[\\/:*?"<>|]/g, '_') + '.config')
    : 'qing-ssl-proxying.config';
  try{
    const r = await fetch(CORE + '/api/savefile', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ name: name, dir: '', b64: sslB64(JSON.stringify(payload, null, 2)) })
    });
    let d = null; try{ d = await r.json(); }catch(e){}
    if(r.status === 501 || (d && d.reason === 'no-native-dialog')){ toast('仅桌面版支持导出文件'); return; }
    if(!r.ok || !d || d.ok !== true){
      toast('导出失败：' + ((d && (d.error || d.reason)) || ('HTTP ' + r.status))); return;
    }
    if(d.canceled) return;
    toast('已导出 ' + picked.length + ' 条策略到 ' + d.path);
  }catch(e){ toast('导出失败：' + (e.message || e)); }
}

// ---- 顶栏图标：左键=总开关，右键=菜单 ----

function sslQuickMenuClose(){
  const m = $('#sslQuickMenu');
  if(m) m.classList.remove('show');
}
function sslQuickMenu(x, y){
  const m = $('#sslQuickMenu');
  if(!m) return;
  const lbl = m.querySelector('[data-ssl="toggle"] .lbl');
  if(lbl) lbl.textContent = sslEnabled ? '禁用 SSL 解密' : '启用 SSL 解密';
  const abLbl = m.querySelector('[data-ssl="autobypass"] .lbl');
  if(abLbl){
    const n = Number(sslMainAbWatch.count || 0);
    abLbl.textContent = n > 0 ? ('自动绕行 (' + n + ')…') : '自动绕行…';
  }
  m.classList.add('show');
  ctxPlace(m, x, y, 6);
}
// 总开关：写的是 sslproxying.isEnabled（后端 /api/autodecrypt 已改成同一份配置的读写映射）。
async function toggleAutoDecrypt(enable, opts){
  try{
    const res = await coreFetch(CORE + '/api/autodecrypt', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ enable: !!enable, force: !!(opts && opts.force) })
    });
    const d = await res.json();
    if(typeof d.certInstalled === 'boolean') certInstalled = d.certInstalled;
    if(typeof d.certVerified === 'boolean') certVerified = d.certVerified;
    if(typeof d.certStore === 'string') certStore = d.certStore;
    if(!d.ok && d.needCert){
      if(typeof sslEnabled !== 'undefined') sslEnabled = false;
      if(sslCfg) sslCfg.isEnabled = false;
      const box = $('#setAutoDecrypt');
      if(box) box.checked = false;
      const chk = document.getElementById('sslEnabledChk');
      if(chk) chk.checked = false;
      if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
      toast('尚未安装本机根 CA 证书，请先完成安装');
      if(typeof openCertModal === 'function'){
        openCertModal({ reason: 'enable-ssl', tab: 'local' });
      }
      return false;
    }
    if(!d.ok){
      toast(d.error || 'SSL 切换失败');
      return false;
    }
    const on = !!d.autoDecrypt;
    if(typeof sslEnabled !== 'undefined') sslEnabled = on;
    if(sslCfg) sslCfg.isEnabled = on;
    const box = $('#setAutoDecrypt');
    if(box) box.checked = on;
    const chk = document.getElementById('sslEnabledChk');
    if(chk) chk.checked = on;
    if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
    if(on){
      toast(d.forced ? '已强制开启 SSL 解密（仅已安装证书的设备可正常解密）' : 'SSL 解密已启用');
    }else{
      toast('SSL 解密已禁用（仅转发）');
    }
    if(typeof signalCrossWindowSync === 'function') signalCrossWindowSync();
    return true;
  }catch(e){
    toast('SSL 切换失败：' + coreErrText(e));
    return false;
  }
}
async function sslQuickToggle(){
  return toggleAutoDecrypt(!sslEnabled);
}
function openSSLWindowIfSupported(){
  if(typeof window.openSSLWindow !== 'function'){
    toast('当前环境不支持独立 SSL 窗口（请在桌面版使用）');
    return;
  }
  try{
    const ok = window.openSSLWindow();
    if(ok === false) toast('SSL 窗口打开失败');
  }catch(e){ toast('SSL 窗口打开失败：' + (e.message || e)); }
}

function openSSLWindowOnTab(tab){
  const target = (tab === 'autobypass') ? 'autobypass' : 'policies';
  try{ localStorage.setItem(SSL_OPEN_TAB_KEY, target + ':' + Date.now()); }catch(_e){}
  openSSLWindowIfSupported();
}

// 主窗口同步自动绕行列表：刷新顶栏 SSL 图标角标，并在新增绕行域名时弹出一次防抖轻提示。
async function syncMainAutoBypassStatus(opts){
  const notify = !!(opts && opts.notify);
  if(document.body && document.body.classList.contains('sslwin')) return;
  try{
    const r = await coreFetch('/api/sslproxying/autobypass', { cache:'no-store' });
    if(!r.ok) return;
    const d = await r.json();
    const items = Array.isArray(d && d.items) ? d.items : [];
    const nextKeys = new Set();
    const added = [];
    items.forEach(function(it){
      const key = String((it && it.deviceId) || '') + '|' + String((it && it.host) || '');
      nextKeys.add(key);
      if(sslMainAbWatch.initDone && !sslMainAbWatch.keys.has(key)){
        added.push(it);
      }
    });
    sslMainAbWatch.enabled = !!(d && d.enabled);
    sslMainAbWatch.count = items.length;
    sslMainAbWatch.items = items;
    sslMainAbWatch.keys = nextKeys;
    const wasInit = sslMainAbWatch.initDone;
    sslMainAbWatch.initDone = true;
    if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
    if(notify && wasInit && added.length > 0 && typeof toast === 'function'){
      const now = Date.now();
      if(now - sslMainAbWatch.lastToastAt > 2500){
        sslMainAbWatch.lastToastAt = now;
        if(added.length === 1){
          const it = added[0];
          const host = String((it && it.host) || '');
          const dev = sslAbDeviceText(it);
          const devPart = (dev && dev !== '不限设备') ? ('（' + dev + '）') : '';
          toast('已自动绕行 ' + host + devPart + '，可在「SSL 代理 → 自动绕行」管理');
        }else{
          const firstHost = String((added[0] && added[0].host) || '');
          toast('已新增 ' + added.length + ' 个自动绕行域名（' + firstHost + ' 等），可在「SSL 代理 → 自动绕行」管理');
        }
      }
    }
  }catch(_e){}
}

// ---- 自动绕行临时列表 & 视图分段 Tab ----

function sslEnsureAutoBypassListSpec(){
  if(typeof QLIST_META !== 'undefined' && !QLIST_META.sslAutoBypassRows){
    QLIST_META.sslAutoBypassRows = { sortable: true, multiSelect: false };
  }
  if(typeof QLIST_SPECS !== 'undefined' && !QLIST_SPECS.sslAutoBypassRows){
    QLIST_SPECS.sslAutoBypassRows = [
      { key:'host',   label:'域名',        role:'key',   width:220 },
      { key:'reason', label:'原因',        role:'text',  width:240 },
      { key:'count',  label:'触发 / 绕行', role:'short', width:112 },
      { key:'device', label:'设备',        role:'text',  width:150 },
      { key:'remain', label:'剩余时间',    role:'short', width:96 },
      { key:'act',    label:'操作',        role:'short', width:172, pinned:'right' }
    ];
  }
  sslEnsureAutoBypassHeader();
}

// QLIST 的表头是按位置与 spec 对齐的，列数变了必须同步补 th。
// 表头写在 index.html（混合行尾，禁文本工具）里，所以这里在挂载前补两列，
// 避免为了加列去改那个文件。
function sslEnsureAutoBypassHeader(){
  const tbody = document.getElementById('sslAutoBypassRows');
  if(!tbody) return;
  const table = tbody.closest ? tbody.closest('table') : null;
  if(!table) return;
  const tr = table.querySelector('thead tr');
  if(!tr || tr.getAttribute('data-ab-cols') === 'v2') return;
  const ths = Array.prototype.slice.call(tr.children);
  const actTh = ths.filter(function(th){ return String(th.textContent || '').trim() === '操作'; })[0];
  if(!actTh) return;
  const mk = function(label){
    const th = document.createElement('th');
    th.textContent = label;
    return th;
  };
  const has = function(label){
    return ths.some(function(th){ return String(th.textContent || '').trim() === label; });
  };
  // 幂等：若表头已在别处（如 index.html 的补丁）加了同名列，不重复插。
  if(!has('设备')) tr.insertBefore(mk('设备'), actTh);
  if(!has('剩余时间')) tr.insertBefore(mk('剩余时间'), actTh);
  tr.setAttribute('data-ab-cols', 'v2');
  sslResetAutoBypassColumnStateOnce();
}

// 列显隐是按表 id 持久化的：老状态里只有 4 列，新列会被当成「隐藏列」。
// 升级到 6 列时把该表的显隐一次性重置为「全可见」（只做一次，之后用户的拖拽/隐藏照常保存）。
function sslResetAutoBypassColumnStateOnce(){
  const KEY = 'qing.ab.cols.v2';
  try{
    if(localStorage.getItem(KEY) === '1') return;
  }catch(_e){
    return;
  }
  const cols = ['host', 'reason', 'count', 'device', 'remain', 'act'];
  try{
    localStorage.setItem('qing.qlist.sslAutoBypassRows', JSON.stringify({
      v:3, userResized:false, widths:{}, order:[], visible:cols
    }));
  }catch(_e){}
  try{
    fetch(CORE + '/api/listui', {
      method:'PUT',
      headers:{ 'Content-Type':'application/json' },
      body: JSON.stringify({ tables: { sslAutoBypassRows: { widths:{}, order:[], visible:cols } } })
    });
  }catch(_e){}
  try{ localStorage.setItem(KEY, '1'); }catch(_e){}
}

function sslConsumeOpenTabSignal(){
  try{
    const raw = localStorage.getItem(SSL_OPEN_TAB_KEY);
    if(!raw) return '';
    localStorage.removeItem(SSL_OPEN_TAB_KEY);
    const parts = String(raw).split(':');
    const tab = parts[0] === 'autobypass' ? 'autobypass' : (parts[0] === 'policies' ? 'policies' : '');
    const ts = parts.length > 1 ? Number(parts[1]) : 0;
    if(ts && Date.now() - ts > 15000) return '';
    return tab;
  }catch(_e){ return ''; }
}

function sslSwitchViewTab(tab, animate){
  const next = (tab === 'autobypass') ? 'autobypass' : 'policies';
  sslState.tab = next;
  const tabs = document.getElementById('sslViewTabs');
  if(tabs){
    tabs.querySelectorAll('.qseg-btn').forEach(function(btn){
      const on = btn.getAttribute('data-ssl-tab') === next;
      btn.classList.toggle('on', on);
      btn.setAttribute('aria-selected', on ? 'true' : 'false');
    });
    if(typeof syncTabIndicator === 'function'){
      syncTabIndicator(tabs, {
        variant: 'seg',
        activeSel: '.qseg-btn.on',
        keyAttr: 'data-ssl-tab',
        animate: !!animate
      });
    }
  }
  const polPane = document.getElementById('sslPoliciesPane');
  const abPane = document.getElementById('sslAutoBypassPane');
  const nwBtn = document.getElementById('sslNew');
  const clrBtn = document.getElementById('sslAutoBypassClear');
  if(polPane) polPane.hidden = next !== 'policies';
  if(abPane) abPane.hidden = next !== 'autobypass';
  if(nwBtn) nwBtn.hidden = next !== 'policies';
  if(clrBtn) clrBtn.hidden = next !== 'autobypass';
  const activePane = next === 'autobypass' ? abPane : polPane;
  if(activePane && animate){
    activePane.classList.remove('ssl-pane-fade');
    void activePane.offsetWidth;
    activePane.classList.add('ssl-pane-fade');
  }
  if(next === 'autobypass'){
    sslEnsureAutoBypassListSpec();
    qlistAttach('sslAutoBypassRows');
    sslAutoBypassRender();
    requestAnimationFrame(function(){
      if(window.QLIST && QLIST.syncRows) QLIST.syncRows('sslAutoBypassRows');
    });
  }else{
    sslRender();
  }
}

async function sslAutoBypassLoad(){
  try{
    const r = await coreFetch('/api/sslproxying/autobypass', { cache:'no-store' });
    if(!r.ok) return;
    const d = await r.json();
    if(d && typeof d === 'object'){
      if(typeof d.enabled === 'boolean'){
        sslAutoBypassState.enabled = d.enabled;
        if(sslCfg) sslCfg.autoBypassOnFail = d.enabled;
      }
      if(typeof d.silentPin === 'boolean'){
        sslAutoBypassState.silentPin = d.silentPin;
        if(sslCfg) sslCfg.autoBypassSilentPin = d.silentPin;
      }
      if(typeof d.promoteParent === 'boolean'){
        sslAutoBypassState.promoteParent = d.promoteParent;
        if(sslCfg) sslCfg.autoBypassPromoteParent = d.promoteParent;
      }
      sslAutoBypassState.items = Array.isArray(d.items) ? d.items : [];
    }
    sslAutoBypassRender();
  }catch(e){}
}

function sslAbRemainText(expiresAt){
  const exp = Number(expiresAt || 0);
  if(!exp) return '—';
  const left = exp - Date.now();
  if(left <= 0) return '已过期';
  const sec = Math.ceil(left / 1000);
  if(sec >= 3600) return Math.floor(sec / 3600) + ' 小时';
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return m + '分' + (s < 10 ? '0' : '') + s + '秒';
}

// 设备列文案：别名 > 客户端 IP > 设备 id。都没有时说明条目来自不区分设备的旧路径。
function sslAbDeviceText(it){
  const name = String((it && it.deviceName) || '').trim();
  if(name) return name;
  const ip = String((it && it.clientIp) || '').trim();
  if(ip) return ip;
  return String((it && it.deviceId) || '').trim() || '不限设备';
}

const SSL_AB_TRIGGER_LABEL = {
  cert_alert: '证书告警',
  silent_pin: '静默断连',
  parent_wildcard: '父域联动'
};

function sslAutoBypassRender(){
  sslEnsureAutoBypassSilentPinToggle();
  sslEnsureAutoBypassPromoteToggle();
  const masterOn = sslAutoBypassState.enabled === true;
  const cb = document.getElementById('sslAutoBypass');
  if(cb) cb.checked = masterOn;
  const scb = document.getElementById('sslAutoBypassSilentPin');
  if(scb){
    scb.checked = (sslCfg && typeof sslCfg.autoBypassSilentPin === 'boolean') ? sslCfg.autoBypassSilentPin : !!sslAutoBypassState.silentPin;
    scb.disabled = !masterOn;
    const swrap = scb.closest ? scb.closest('.ssl-ab-toggle') : null;
    if(swrap){
      swrap.classList.toggle('disabled', !masterOn);
      swrap.setAttribute('data-tip', masterOn
        ? '默认关闭：连续 3 波无 TLS 告警的 0 字节握手/首包中断时视为疑似证书固定（已成功解密域名本次运行全程免疫）'
        : '需先开启「自动绕行握手失败域名」才能启用静默断连检测');
    }
  }
  const pcb = document.getElementById('sslAutoBypassPromoteParent');
  if(pcb){
    pcb.checked = (sslCfg && typeof sslCfg.autoBypassPromoteParent === 'boolean') ? sslCfg.autoBypassPromoteParent : !!sslAutoBypassState.promoteParent;
    pcb.disabled = !masterOn;
    const pwrap = pcb.closest ? pcb.closest('.ssl-ab-toggle') : null;
    if(pwrap){
      pwrap.classList.toggle('disabled', !masterOn);
      pwrap.setAttribute('data-tip', masterOn
        ? '默认关闭：同一设备同一父域 60 秒内有 ≥3 个不同子域被明确证书告警拒认时，自动联动绕行 *.父域'
        : '需先开启「自动绕行握手失败域名」才能启用同父域自动联动');
    }
  }
  const allItems = Array.isArray(sslAutoBypassState.items) ? sslAutoBypassState.items : [];
  const cnt = document.getElementById('sslAutoBypassCount');
  if(cnt) cnt.textContent = String(allItems.length);
  const clr = document.getElementById('sslAutoBypassClear');
  if(clr){
    if(typeof setBtnDisabled === 'function'){
      setBtnDisabled(clr, allItems.length === 0, allItems.length === 0 ? '暂无可清空的临时绕行域名' : '');
    }else{
      clr.disabled = allItems.length === 0;
    }
  }
  const q = String(sslState.search || '').trim().toLowerCase();
  const items = q ? allItems.filter(function(it){
    const hay = (String((it && it.host) || '') + ' ' + String((it && it.reason) || '') + ' ' + sslAbDeviceText(it)).toLowerCase();
    return hay.indexOf(q) >= 0;
  }) : allItems;
  const emp = document.getElementById('sslAutoBypassEmpty');
  if(emp){
    emp.textContent = q ? '没有匹配的临时绕行域名' : '暂无临时绕行域名';
    emp.classList.toggle('show', !items.length);
  }
  const tb = document.getElementById('sslAutoBypassRows');
  if(!tb) return;
  sslEnsureAutoBypassListSpec();
  qlistAttach('sslAutoBypassRows');
  tb.innerHTML = items.map(function(it){
    const host = String((it && it.host) || '');
    const reason = String((it && it.reason) || 'TLS 握手失败');
    const devId = String((it && it.deviceId) || '');
    const devText = sslAbDeviceText(it);
    const remain = sslAbRemainText(it && it.expiresAt);
    const hits = Math.max(1, Number((it && it.hitCount) || 0));
    const bypasses = Number((it && it.bypassCount) || 0);
    const kind = SSL_AB_TRIGGER_LABEL[String((it && it.triggerKind) || '')] || '未知';
    const countText = hits + ' / ' + bypasses;
    const countTip = '触发来源：' + kind + '；触发失败 ' + hits + ' 次，已自动绕行 ' + bypasses + ' 次';
    const devTip = devId ? (devText + '（' + devId + '）') : devText;
    const remainTip = it && it.expiresAt ? ('到期时间：' + new Date(Number(it.expiresAt)).toLocaleString()) : '无到期时间';
    return '<tr data-ab-host="' + esc(host) + '" data-ab-dev="' + esc(devId) + '">'
      + '<td class="ssl-ab-host" data-tip="' + esc(host) + '">' + esc(host) + '</td>'
      + '<td class="ssl-ab-reason" data-tip="' + esc(reason) + '">' + esc(reason) + '</td>'
      + '<td class="ssl-ab-count" data-tip="' + esc(countTip) + '">' + esc(countText) + '</td>'
      + '<td class="ssl-ab-dev" data-tip="' + esc(devTip) + '">' + esc(devText) + '</td>'
      + '<td class="ssl-ab-remain" data-tip="' + esc(remainTip) + '">' + esc(remain) + '</td>'
      + '<td><span class="ssl-ab-acts">'
      +   '<button type="button" class="qlist-act-btn" data-ab-act="promote" data-host="' + esc(host) + '" data-ab-dev="' + esc(devId) + '">转永久绕行</button>'
      +   '<button type="button" class="qlist-act-btn danger" data-ab-act="remove" data-host="' + esc(host) + '" data-ab-dev="' + esc(devId) + '">移除</button>'
      + '</span></td>'
      + '</tr>';
  }).join('');
  if(window.QLIST && QLIST.syncRows) QLIST.syncRows('sslAutoBypassRows');
}

async function sslAutoBypassToggle(next){
  const cb = document.getElementById('sslAutoBypass');
  if(!sslCfg || !sslCfgLoaded){
    try{ await sslLoad(); }catch(e){}
  }
  if(!sslCfg || !sslCfgLoaded){
    if(cb) cb.checked = sslAutoBypassState.enabled === true;
    toast('SSL 配置尚未载入');
    return;
  }
  const prev = sslCfg.autoBypassOnFail === true;
  sslCfg.autoBypassOnFail = !!next;
  sslAutoBypassState.enabled = !!next;
  sslAutoBypassRender();
  try{
    await sslSave();
    await sslAutoBypassLoad();
    toast(next ? '已开启自动绕行握手失败域名' : '已关闭自动绕行并清空临时绕行列表');
  }catch(e){
    sslCfg.autoBypassOnFail = prev;
    sslAutoBypassState.enabled = prev;
    if(cb) cb.checked = prev;
    sslAutoBypassRender();
    toast('保存失败：' + (e.message || e));
  }
}

async function sslAutoBypassRemove(host, devId){
  if(!host || sslAutoBypassState.busy) return;
  sslAutoBypassState.busy = true;
  try{
    // 带 deviceId 只移除这台设备的条目；不带则移除该域名全部设备条目。
    const r = await coreFetch(CORE + '/api/sslproxying/autobypass?host=' + encodeURIComponent(host)
      + (devId ? '&deviceId=' + encodeURIComponent(devId) : ''), {
      method: 'DELETE'
    });
    if(!r.ok) throw new Error('HTTP ' + r.status);
    toast('已移除临时绕行：' + host + '（本次运行不再自动绕行）');
    await sslAutoBypassLoad();
  }catch(e){
    toast('移除失败：' + coreErrText(e));
  }finally{
    sslAutoBypassState.busy = false;
  }
}

async function sslAutoBypassPromote(host, devId){
  if(!host || sslAutoBypassState.busy) return;
  sslAutoBypassState.busy = true;
  try{
    const body = { action: 'promote', host: host };
    if(devId) body.deviceId = devId;
    const r = await coreFetch(CORE + '/api/sslproxying/autobypass', {
      method: 'POST',
      body: JSON.stringify(body)
    });
    let d = null;
    try{ d = await r.json(); }catch(_e){}
    if(!r.ok){
      throw new Error((d && (d.error || d.message)) || ('HTTP ' + r.status));
    }
    toast('已转为永久绕行：' + host);
    await sslLoad();
  }catch(e){
    toast('转永久绕行失败：' + coreErrText(e));
  }finally{
    sslAutoBypassState.busy = false;
  }
}

async function sslAutoBypassClearAll(){
  const items = Array.isArray(sslAutoBypassState.items) ? sslAutoBypassState.items : [];
  if(!items.length || sslAutoBypassState.busy) return;
  const ok = await openConfirm({
    text: '确定清空全部 ' + items.length + ' 条临时绕行域名？清空后这些域名将重新尝试 HTTPS 解密。',
    okText: '清空全部'
  });
  if(!ok) return;
  sslAutoBypassState.busy = true;
  try{
    const r = await coreFetch(CORE + '/api/sslproxying/autobypass?all=1', { method: 'DELETE' });
    if(!r.ok) throw new Error('HTTP ' + r.status);
    toast('已清空全部临时绕行域名');
    await sslAutoBypassLoad();
  }catch(e){
    toast('清空失败：' + coreErrText(e));
  }finally{
    sslAutoBypassState.busy = false;
  }
}

// 「静默断连检测」子开关：index.html 已内置统一样式 .switch，这里保留幂等兜底。
function sslEnsureAutoBypassSilentPinToggle(){
  const head = document.querySelector('#sslAutoBypassPane .ssl-ab-head');
  if(!head || document.getElementById('sslAutoBypassSilentPin')) return;
  const label = document.createElement('label');
  label.className = 'ssl-ab-toggle';
  label.id = 'sslAutoBypassSilentPinWrap';
  label.setAttribute('data-tip', '默认关闭：仅在开启自动绕行时生效；连续 3 波无 TLS 告警的 0 字节握手/首包中断时视为疑似证书固定');
  const sw = document.createElement('span');
  sw.className = 'switch';
  const box = document.createElement('input');
  box.type = 'checkbox';
  box.id = 'sslAutoBypassSilentPin';
  const sl = document.createElement('span');
  sl.className = 'slider';
  sw.appendChild(box);
  sw.appendChild(sl);
  const txt = document.createElement('span');
  txt.textContent = '静默断连检测';
  label.appendChild(sw);
  label.appendChild(txt);
  const promoteWrap = document.getElementById('sslAutoBypassPromoteParentWrap') || head.querySelector('.ssl-ab-hint');
  if(promoteWrap && promoteWrap.parentNode === head) head.insertBefore(label, promoteWrap);
  else head.appendChild(label);
}

async function sslAutoBypassToggleSilentPin(next){
  if(!sslCfg || !sslCfgLoaded){
    try{ await sslLoad(); }catch(e){}
  }
  if(!sslCfg || !sslCfgLoaded){
    const box = document.getElementById('sslAutoBypassSilentPin');
    if(box) box.checked = false;
    toast('SSL 配置尚未载入');
    return;
  }
  const prev = !!sslCfg.autoBypassSilentPin;
  sslCfg.autoBypassSilentPin = !!next;
  sslAutoBypassState.silentPin = !!next;
  try{
    await sslSave();
    toast(next ? '已开启静默断连检测' : '已关闭静默断连检测');
  }catch(e){
    sslCfg.autoBypassSilentPin = prev;
    sslAutoBypassState.silentPin = prev;
    const box = document.getElementById('sslAutoBypassSilentPin');
    if(box) box.checked = prev;
    toast('保存失败：' + (e.message || e));
  }
}

// 「同父域自动联动」开关：index.html 已内置统一样式 .switch，这里保留幂等兜底。
function sslEnsureAutoBypassPromoteToggle(){
  const head = document.querySelector('#sslAutoBypassPane .ssl-ab-head');
  if(!head || document.getElementById('sslAutoBypassPromoteParent')) return;
  const label = document.createElement('label');
  label.className = 'ssl-ab-toggle';
  label.setAttribute('data-tip', '默认关闭：同一设备同一父域 60 秒内有 ≥3 个不同子域被证书拒认时，自动联动绕行 *.父域');
  const sw = document.createElement('span');
  sw.className = 'switch';
  const box = document.createElement('input');
  box.type = 'checkbox';
  box.id = 'sslAutoBypassPromoteParent';
  const sl = document.createElement('span');
  sl.className = 'slider';
  sw.appendChild(box);
  sw.appendChild(sl);
  const txt = document.createElement('span');
  txt.textContent = '同父域自动联动';
  label.appendChild(sw);
  label.appendChild(txt);
  const hint = head.querySelector('.ssl-ab-hint');
  if(hint && hint.parentNode === head) head.insertBefore(label, hint);
  else head.appendChild(label);
}

async function sslAutoBypassTogglePromote(next){
  if(!sslCfg || !sslCfgLoaded){
    try{ await sslLoad(); }catch(e){}
  }
  if(!sslCfg || !sslCfgLoaded){
    const box = document.getElementById('sslAutoBypassPromoteParent');
    if(box) box.checked = false;
    toast('SSL 配置尚未载入');
    return;
  }
  const prev = !!sslCfg.autoBypassPromoteParent;
  sslCfg.autoBypassPromoteParent = !!next;
  try{
    await sslSave();
    toast(next ? '已开启同父域自动联动' : '已关闭同父域自动联动');
  }catch(e){
    sslCfg.autoBypassPromoteParent = prev;
    const box = document.getElementById('sslAutoBypassPromoteParent');
    if(box) box.checked = prev;
    toast('保存失败：' + (e.message || e));
  }
}

// ---- /ssl 独立窗口 ----
async function initSSLWindow(){
  document.body.classList.add('sslwin');
  document.title = 'SSL代理 — qing';
  try{ const t = localStorage.getItem(THEME_KEY); if(t) applyTheme(t, false); }catch(e){}
  // 以内核的有效值为准（system 模式下 WebView2 的 prefers-color-scheme 不等于 Windows 应用外观）
  try{ await syncThemeFromKernel(); }catch(e){}
  try{ await sslLoad(); }
  catch(e){ toast('SSL 配置载入失败：' + (e.message || e)); }
  sslBind();
  const initTab = sslConsumeOpenTabSignal() || 'policies';
  sslSwitchViewTab(initTab, false);
  requestAnimationFrame(function(){ sslSwitchViewTab(sslState.tab, false); });
  if(!window._sslTabStorageBound){
    window._sslTabStorageBound = true;
    window.addEventListener('storage', function(e){
      if(!e || e.key !== SSL_OPEN_TAB_KEY || !e.newValue) return;
      const wantTab = sslConsumeOpenTabSignal();
      if(wantTab){
        sslSwitchViewTab(wantTab, true);
        if(wantTab === 'autobypass') sslAutoBypassLoad();
      }
    });
  }
  if(typeof window.subscribeConfigChanges === 'function'){
    let lastSslTipAt = 0;
    window.subscribeConfigChanges(['ssl'], async function(){
      if(sslState.saving) return;
      const dirty = sslDlgDirty();
      // sslLoad 仅刷新策略表格与临时绕行区，不触碰 #sslDlg 弹窗内的编辑字段
      try{ await sslLoad(); }catch(e){}
      if(dirty){
        const now = Date.now();
        if(now - lastSslTipAt > 3000){
          lastSslTipAt = now;
          toast('SSL 代理配置已在其他位置更新，当前编辑内容已保留');
        }
      }
    });
  }
  hideBootMask();
}

function sslBind(){
  const q = function(id){ return document.getElementById(id); };
  // 搜索：输入即过滤当前视图（拦截策略 / 自动绕行），Esc 清空
  const se = q('sslSearch');
  if(se && !se._bound){
    se._bound = true;
    const applySearch = function(){
      sslState.search = se.value;
      sslRender();
      sslAutoBypassRender();
    };
    se.oninput = applySearch;
    se.onkeydown = function(e){
      if(e.key === 'Escape'){ se.value = ''; applySearch(); se.blur(); }
    };
  }
  // 顶部分段 Tab：拦截策略 / 自动绕行
  const vtabs = q('sslViewTabs');
  if(vtabs && !vtabs._bound){
    vtabs._bound = true;
    vtabs.addEventListener('click', function(ev){
      const btn = ev.target && ev.target.closest ? ev.target.closest('.qseg-btn[data-ssl-tab]') : null;
      if(!btn) return;
      const tab = btn.getAttribute('data-ssl-tab');
      if(tab && tab !== sslState.tab){
        sslSwitchViewTab(tab, true);
        if(tab === 'autobypass') sslAutoBypassLoad();
      }
    });
  }
  // 顶部工具栏：总开关 / 新建 / 更多菜单（导入、导出、使用说明）
  const enChk = q('sslEnabledChk');
  if(enChk && !enChk._bound){
    enChk._bound = true;
    enChk.onchange = async function(){
      const want = !!enChk.checked;
      const ok = await toggleAutoDecrypt(want);
      if(!ok){
        enChk.checked = sslCfg ? !!sslCfg.isEnabled : !!sslEnabled;
      }
    };
  }
  const help = q('sslHelp');
  if(help && !help._bound){
    help._bound = true;
    help.onclick = function(){
      toast('左键行首圆点切换生效策略（同一时刻仅一条生效）；一行一条域名规则，支持 * 与 ?；右键可新建 / 复制 / 启用禁用 / 编辑 / 删除 / 排序 / 导入导出。');
    };
  }
  const nw = q('sslNew');
  if(nw && !nw._bound){ nw._bound = true; nw.onclick = function(){ sslDlgOpen(null); }; }
  const im = q('sslImport');
  if(im && !im._bound){ im._bound = true; im.onclick = sslImportPick; }
  const ex = q('sslExport');
  if(ex && !ex._bound){ ex._bound = true; ex.onclick = function(){ sslExport(sslState.selId || null); }; }
  // 自动绕行开关与临时绕行列表操作
  const abChk = q('sslAutoBypass');
  if(abChk && !abChk._bound){
    abChk._bound = true;
    abChk.onchange = function(){ sslAutoBypassToggle(!!abChk.checked); };
  }
  const abClr = q('sslAutoBypassClear');
  if(abClr && !abClr._bound){
    abClr._bound = true;
    abClr.onclick = function(){
      if(abClr.disabled || abClr.getAttribute('aria-disabled') === 'true') return;
      sslAutoBypassClearAll();
    };
  }
  // 静默断连检测（默认关）
  sslEnsureAutoBypassSilentPinToggle();
  const abS = q('sslAutoBypassSilentPin');
  if(abS && !abS._bound){
    abS._bound = true;
    abS.onchange = function(){ sslAutoBypassToggleSilentPin(!!abS.checked); };
  }
  // 同父域自动联动（默认关）
  sslEnsureAutoBypassPromoteToggle();
  const abP = q('sslAutoBypassPromoteParent');
  if(abP && !abP._bound){
    abP._bound = true;
    abP.onchange = function(){ sslAutoBypassTogglePromote(!!abP.checked); };
  }
  const abRows = q('sslAutoBypassRows');
  if(abRows && !abRows._bound){
    abRows._bound = true;
    abRows.addEventListener('click', function(ev){
      const btn = ev.target && ev.target.closest ? ev.target.closest('[data-ab-act]') : null;
      if(!btn || btn.disabled || btn.getAttribute('aria-disabled') === 'true') return;
      const act = btn.getAttribute('data-ab-act');
      const host = btn.getAttribute('data-host') || '';
      const devId = btn.getAttribute('data-ab-dev') || '';
      if(act === 'remove') sslAutoBypassRemove(host, devId);
      else if(act === 'promote') sslAutoBypassPromote(host, devId);
    });
  }
  // 对话框
  const x = q('sslDlgX');      if(x  && !x._bound){  x._bound = true;  x.onclick = requestCloseSslDlg; }
  const ca = q('sslDlgCancel'); if(ca && !ca._bound){ ca._bound = true; ca.onclick = requestCloseSslDlg; }
  const ok = q('sslDlgOk');     if(ok && !ok._bound){ ok._bound = true; ok.onclick = function(){ sslDlgOk({ close: true }); }; }
  QSAVE.register('sslDlg', function(){
    const d = q('sslDlg');
    return !!(d && d.classList.contains('show'));
  }, function(){ sslDlgOk({ close: false }); });
  const ta = q('sslDlgRules');
  if(ta && !ta._bound){
    ta._bound = true;
    ta.addEventListener('input', sslDlgGutter);
    ta.addEventListener('scroll', function(){ const g = q('sslDlgGutter'); if(g) g.scrollTop = ta.scrollTop; });
  }
  document.querySelectorAll('#sslDlgMode input[name=sslmode]').forEach(function(r){
    if(r._bound) return; r._bound = true; r.onchange = sslDlgModeSync;
  });
  const mask = q('sslDlg');
  if(mask && !mask._bound){
    mask._bound = true;
    mask.addEventListener('mousedown', function(ev){ if(ev.target === mask) requestCloseSslDlg(); });
  }
  // 表格：首列单选圈 = 切换生效策略；行内容区由 QLIST.bindRows 托管多选/点空白/键盘；双击 = 编辑；右键 = 菜单
  qlistAttach('sslRows');
  if(window.QLIST && QLIST.bindRows){
    QLIST.bindRows('sslRows', {
      multi: true,
      getId: function(tr){ return tr.getAttribute('data-sid') || ''; },
      onChange: function(_, primary){ sslState.selId = primary || ''; },
      onEnter: function(id){
        const p = sslCfg && sslCfg.profiles.find(function(x){ return x.id === id; });
        if(!p) return;
        if(p.internal){ toast('内置策略不可编辑'); return; }
        sslDlgOpen(p.id);
      },
      onDelete: function(ids){ sslDeleteBatch(ids); }
    });
  }
  const tb = q('sslRows');
  if(tb && !tb._bound){
    tb._bound = true;
    tb.addEventListener('click', function(ev){
      if(!ev.target.closest('.sslradio,td.c-chk')) return;
      const tr = ev.target.closest('tr'); if(!tr) return;
      const i = Number(tr.dataset.i);
      if(!Number.isInteger(i) || i < 0) return;
      sslSetActive(i === sslCfg.index ? -1 : i);
    });
    tb.addEventListener('dblclick', function(ev){
      if(ev.target.closest('.sslradio,td.c-chk')) return;
      const tr = ev.target.closest('tr'); if(!tr) return;
      const sid = tr.getAttribute('data-sid') || '';
      const p = sslCfg && sslCfg.profiles.find(function(x){ return x.id === sid; });
      if(!p) return;
      if(p.internal){ toast('内置策略不可编辑'); return; }
      sslDlgOpen(p.id);
    });
    tb.addEventListener('contextmenu', function(ev){
      const tr = ev.target.closest('tr'); if(!tr) return;
      ev.preventDefault();
      const i = Number(tr.dataset.i);
      if(sslCfg && sslCfg.profiles[i]) sslRowMenu(ev.clientX, ev.clientY, sslCfg.profiles[i].id);
    });
  }
  // 菜单项点击（置灰项只弹原因，不执行）
  const m = q('sslMenu');
  if(m && !m._bound){
    m._bound = true;
    m.addEventListener('click', function(ev){
      const it = ev.target.closest('[data-act]'); if(!it) return;
      if(it.classList.contains('dis')){
        if(it.dataset.why) toast(it.dataset.why);
        return;
      }
      sslMenuAct(it.dataset.act);
    });
  }
  const fi = q('sslImportFile');
  if(fi && !fi._bound){ fi._bound = true; fi.onchange = sslImportFile; }
  // 快捷键只在 /ssl 窗口内、且未处于文本输入焦点时生效
  if(!window._sslKeysBound){
    window._sslKeysBound = true;
    if(window.LAYER && LAYER.regEsc){
      LAYER.regEsc({
        id: 'sslDlg',
        priority: 50,
        isOpen: () => document.body.classList.contains('sslwin') && !!(q('sslDlg') && q('sslDlg').classList.contains('show')),
        onEscape: () => requestCloseSslDlg()
      });
    }
    document.addEventListener('keydown', function(e){
      if(!document.body.classList.contains('sslwin')) return;
      const maskEl = q('sslDlg');
      if(maskEl && maskEl.classList.contains('show')){
        if(e.key === 'Enter' && (e.ctrlKey || e.metaKey)){ e.preventDefault(); sslDlgOk({ close: true }); }
        return;
      }
      // 仅在「拦截策略」Tab 响应策略表快捷键，避免切到「自动绕行」时误操作隐藏的策略行
      if(sslState.tab !== 'policies') return;
      // 选中行优先，其次右键菜单行，再退回当前生效行
      const cur = (sslCfg && sslCfg.index >= 0) ? sslCfg.profiles[sslCfg.index] : null;
      const visSel = (window.QLIST && QLIST.getVisibleSelected) ? QLIST.getVisibleSelected('sslRows') : [];
      const multi = visSel.length > 1;
      const id = (visSel.length === 1 ? visSel[0] : '') || sslState.selId || sslState.menuId || (cur ? cur.id : null);
      const i = (sslCfg && id) ? sslCfg.profiles.findIndex(function(p){ return p.id === id; }) : -1;
      const k = String(e.key);
      const kl = k.toLowerCase();
      const mod = e.ctrlKey || e.metaKey;
      if(mod && !e.shiftKey && !e.altKey){
        if(kl === 'n'){ e.preventDefault(); sslDlgOpen(null); return; }
        if(kl === 'd'){ e.preventDefault(); if(multi){ toast('多选时不支持复制副本'); return; } if(id) sslDuplicate(id); return; }
        if(kl === 'i'){ e.preventDefault(); sslImportPick(); return; }
        if(kl === 'e'){ e.preventDefault(); sslExport(visSel.length ? visSel : id); return; }
        if(k === 'ArrowUp'){ e.preventDefault(); if(multi){ toast('多选时不支持上移'); return; } if(id) sslMove(id, -1); return; }
        if(k === 'ArrowDown'){ e.preventDefault(); if(multi){ toast('多选时不支持下移'); return; } if(id) sslMove(id, 1); return; }
        if(k === 'Enter'){
          e.preventDefault();
          if(multi){ toast('多选时不支持编辑'); return; }
          const p = i >= 0 ? sslCfg.profiles[i] : null;
          if(!p) return;
          if(p.internal){ toast('内置策略不可编辑'); return; }
          sslDlgOpen(p.id);
          return;
        }
        return;
      }
      if(isTypingEl(document.activeElement)) return;
      if(k === ' ' || k === 'Spacebar'){
        e.preventDefault();
        if(multi){ toast('SSL 策略仅支持单条生效'); return; }
        if(i < 0) return;
        sslSetActive(i === sslCfg.index ? -1 : i);
        return;
      }
      // Delete 已由 QLIST.bindRows('sslRows') 统一处理（支持多选批量删除）
    });
  }
}

// sslSkipDomains 批量把去重后的域名加入「跳过解密」策略，仅读写一次 SSL 配置。
async function sslSkipDomains(hosts){
  const list = [];
  const seen = new Set();
  (Array.isArray(hosts) ? hosts : [hosts]).forEach(function(h){
    const s = String(h || '').trim();
    if(s && !seen.has(s)){ seen.add(s); list.push(s); }
  });
  if(!list.length){ toast('选中的会话没有域名'); return; }
  if(list.length === 1){ return sslSkipDomain(list[0]); }
  try{
    if(!sslCfg || !sslCfgLoaded) await sslLoad();
    if(!sslCfg) throw new Error('配置未载入');
    const cur = sslCfg.index >= 0 ? sslCfg.profiles[sslCfg.index] : null;
    if(cur && cur.mode === 'include' && !cur.internal){
      toast('当前是拦截模式（只解密列表中的域名），选中域名默认不解密');
      return;
    }
    let target = (cur && cur.mode === 'exclude' && !cur.internal) ? cur : null;
    if(!target) target = sslCfg.profiles.find(function(p){ return !p.internal && p.mode === 'exclude'; });
    if(!target){
      target = { id:'custom-' + Date.now(), name:'跳过解密的域名', mode:'exclude', rules:[], silent:false, internal:false };
      sslCfg.profiles.push(target);
    }
    target.rules = Array.isArray(target.rules) ? target.rules : [];
    const added = [];
    let skipped = 0;
    list.forEach(function(h){
      if(target.rules.indexOf(h) >= 0){ skipped++; return; }
      target.rules.push(h);
      added.push(h);
    });
    if(!added.length){ toast('选中的域名均已在跳过解密列表里'); return; }
    sslCfg.index = sslCfg.profiles.indexOf(target);
    await sslSave();
    toast('已将 ' + added.length + ' 个域名加入「' + target.name + '」' + (skipped ? ('（跳过 ' + skipped + ' 个已存在）') : '') + '（不再解密）');
  }catch(e){ toast('操作失败：' + (e.message || e)); }
}

// sslSkipDomain 把域名加进「跳过解密」列表（会话右键「跳过解密的域名」）。
// 拦截模式下未命中的域名本来就不解密，往列表里加反而会开始解密它，因此只提示不写。
async function sslSkipDomain(host){
  if(!host){ toast('这条会话没有域名'); return; }
  try{
    if(!sslCfg || !sslCfgLoaded) await sslLoad();
    if(!sslCfg) throw new Error('配置未载入');
    const cur = sslCfg.index >= 0 ? sslCfg.profiles[sslCfg.index] : null;
    if(cur && cur.mode === 'include' && !cur.internal){
      if((cur.rules || []).indexOf(host) >= 0){ toast('「' + host + '」已在拦截列表里'); return; }
      toast('当前是拦截模式（只解密列表中的域名），' + host + ' 本来就不解密');
      return;
    }
    // 目标列表：优先当前生效的绕行策略；内置「全部绕行」不可改 ⇒ 新建一条自定义绕行策略
    let target = (cur && cur.mode === 'exclude' && !cur.internal) ? cur : null;
    if(!target) target = sslCfg.profiles.find(function(p){ return !p.internal && p.mode === 'exclude'; });
    if(!target){
      target = { id:'custom-' + Date.now(), name:'跳过解密的域名', mode:'exclude', rules:[], silent:false, internal:false };
      sslCfg.profiles.push(target);
    }
    if((target.rules || []).indexOf(host) >= 0){ toast('「' + host + '」已在跳过解密列表里'); return; }
    target.rules.push(host);
    sslCfg.index = sslCfg.profiles.indexOf(target);  // 同一时刻只有一条生效 ⇒ 必须切过去
    await sslSave();
    toast('已加入「' + target.name + '」：' + host + '（不再解密该域名）');
  }catch(e){ toast('操作失败：' + (e.message || e)); }
}
