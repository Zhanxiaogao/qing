// ---------- 每个列表 tab 各自保留一套搜索条件----------
// 键 = state.listTab：'live'（调试）/ 'batch:<批次 id>'（历史批次与「我的收藏」）。
// 存档值 = 切走那一刻的**拷贝**（见 searchSnapshot 的说明）；切回来再拷一份填回去 ——
// 快照与当前状态彻底解耦，产品里那些「整体替换 state.qf/findRules」的写法不会串味。
function cloneFindRules(list){
  return (list || []).map(r => Object.assign({}, r,
    { value: Array.isArray(r.value) ? r.value.slice() : r.value }));
}
function cloneQf(q){
  q = q || {};
  return { proto: new Set(q.proto || []), mime: new Set(q.mime || []),
           status: new Set(q.status || []) };
}
// ⚠ 必须**拷贝**而不是存引用：产品里有 `state.qf = {...}` / `state.findRules = [...]`
// 这种整体替换（点 All、清空条件、应用已存条件都这么写）—— 存引用的话存档会
// 指着被替换掉的旧对象，切回来就把旧条件复活。
function cloneWorkSelection(sel){
  const out = {};
  Object.keys(sel || {}).forEach(k => {
    const v = sel[k];
    out[k] = Array.isArray(v) ? v.slice() : v;
  });
  return out;
}
function cloneWorkLeaf(list){
  if(!Array.isArray(list)) return [];
  return list
    .filter(x => x && typeof x === 'object' && x.folderId && x.domain)
    .map(x => ({ folderId: String(x.folderId), domain: String(x.domain) }));
}
// （用户定板）：工作台点选也按 tab 各存一套 —— 调试 / 每个历史批次 / 收藏
// 只按自己的筛选方式，切到下一个列表后旧筛选不生效。workLeaf 是书签多选列表，同属筛选态；
// 工作台的树 / 固定 / 别名是全局配置，不进快照。
function searchSnapshot(){
  return { findRules: cloneFindRules(state.findRules), findOrMode: !!state.findOrMode,
           qf: cloneQf(state.qf), findRowsOpen: !!state.findRowsOpen,
           workSelection: cloneWorkSelection(workSelection),
           workLeaf: cloneWorkLeaf(workLeaf) };
}
function searchRestore(s){
  s = s || {};
  state.findRules = cloneFindRules(s.findRules).slice(0, FIND_MAX_RULES);
  state.findOrMode = !!s.findOrMode;
  state.qf = cloneQf(s.qf);
  state.findRowsOpen = !!s.findRowsOpen;
  workSelection = cloneWorkSelection(s.workSelection);
  workLeaf = cloneWorkLeaf(s.workLeaf);
  if(typeof pruneWorkBmSelection === 'function') pruneWorkBmSelection();
  // 工作台规则由点选态派生 —— 必须在 renderList 之前重算，否则 listFilterSig 仍是旧条件。
  state.workRules = (typeof buildWorkRules === 'function') ? buildWorkRules() : [];
}
function saveSearchForTab(key){
  if(!key) return;
  state.findByTab = state.findByTab || {};
  state.findByTab[key] = searchSnapshot();
}
// 没有记录就落**空条件** —— 绝不从别的 tab 继承，这正是本需求的语义。
function loadSearchForTab(key){
  searchRestore((state.findByTab || {})[key] || null);
}
// ---------- 每个列表 tab 各自的会话详情 ----------
// 切 tab 会清空选中并收详情，只记搜索条件的话，切回来就丢了「上次看的那条」。
// 这里按 listTab 存一份最小状态；只在内存里，关标签 / 退出即丢，失效就静默放弃。
function saveDetailForTab(key){
  if(!key) return;
  state.detailMem = state.detailMem || {};
  if(state.selectedId){
    state.detailMem[key] = {
      id: String(state.selectedId),
      detailOpen: !!state.detailOpen,
      reqTab: state.reqTab,
      respTab: state.respTab,
    };
  } else {
    delete state.detailMem[key];
  }
}
function restoreDetailForTab(key){
  if(!key || String(state.listTab) !== String(key)) return;
  const mem = (state.detailMem || {})[key];
  if(!mem || !mem.id) return;
  const flows = (typeof activeFlows === 'function') ? activeFlows() : [];
  const hit = (flows || []).find(f => f && String(f.id) === String(mem.id));
  if(!hit){ delete state.detailMem[key]; return; }
  if(mem.reqTab){ state.reqTab = mem.reqTab; state.reqTabPref = mem.reqTab; }
  if(mem.respTab){ state.respTab = mem.respTab; state.respTabPref = mem.respTab; }
  if(mem.detailOpen) openDetail(); else closeDetail();
  selectOne(hit.id);
}
function setActiveListTab(key, animate){
  const next = key || 'live';
  // 顶部页签切到某个收藏夹时，左侧工作台的「当前收藏夹」要跟着走 ——
  // 否则页签显示 A、树里高亮的还是 B，用户会以为没切换过去。
  if(String(next).indexOf('batch:') === 0 && isFavTabId(String(next).slice(6))){
    const _ff = favFolderByTabId(String(next).slice(6));
    if(_ff && workTree.active.fav !== _ff.id){ workTree.active.fav = _ff.id; saveWorkTree(); }
  }
  // 同一个 tab 重复设置时**不清空选中与详情**。
  // 为什么：暂停抓包会走 setCapturing(false) → saveCurrentBatch → setListTab('flows')
  // → 这里；若无条件清空 selectedId 并 closeDetail，用户正在看的会话详情会被一并收起，
  // 而数据集其实没变（live flows 仍在），清空纯属误伤。
  // 注意：**只跳过「清空选中 / 关详情」这一步**，其余刷新照常做 ——
  // 别处（列表断言、清空选中后手动刷新等）依赖本函数确实重渲染列表。
  const sameTab = (state.listTab === next);
  if(!sameTab){
    saveSearchForTab(state.listTab);                 // 需求1：先把旧 tab 的条件存下来
    saveDetailForTab(state.listTab);                  // 详情态也按 tab 存
    state._prevListTab = state.listTab;   // 记住来源，供 Ctrl+-「上一次的 Tab」
  }
  state.listTab = next;
  if(!sameTab) loadSearchForTab(next);               // 需求1：接回新 tab 自己的搜索条件
  // ：不再清 activeSavedFilterId（已废弃）。切回同一 tab 且条件未变时，
  // chip 会由实时推导重新点亮 —— 比旧行为（切走必然熄灭）更符合「当前状态」。
  if(typeof syncOlderBtn === 'function') syncOlderBtn();   // B7：历史批次 tab 下隐藏「载入更早」
  _listTabAnim = !!animate && !sameTab;
  renderListTabs();
  _listTabAnim = false;
  const isRest = /^(api|ws|coll|env):/.test(String(next));
  const rs = $('#restStage');
  const kb = $('#kindBar');
  const fr = $('#findRows');
  const hv = $('#histView');
  const tw = document.querySelector('.tablewrap');
  if(isRest){
    if(kb) kb.hidden = true;
    if(fr) fr.hidden = true;
    if(tw) tw.hidden = true;
    if(hv) hv.hidden = true;
    if(rs) rs.hidden = false;
    if(!sameTab){
      ++_detSeq;
      hideTransientOverlays();
      closeDetail();
    }
    if(window.QRest && typeof window.QRest.activateTab === 'function') window.QRest.activateTab(next);
    return;
  }
  if(rs) rs.hidden = true;
  if(kb) kb.hidden = false;
  // 历史批次与实时会话**共用同一张表**：只换数据源，列/排序/筛选/详情行为完全一致。
  if(hv) hv.hidden = true;
  if(tw) tw.hidden = false;
  if(!sameTab){
    ++_detSeq;
    hideTransientOverlays();
    // 换数据集才清空选中与详情，避免指向不属于当前数据集的会话
    state.selectedIds = new Set();
    state.selectedId = null;
    state.selAnchor = null;
    state._detailCache = null;
    closeDetail();
  }
  renderList();
  // 切到文件标签 / 历史批次 ⇒ 明细没拉过就先拉（已加载过会直接命中缓存）
  if(String(next).indexOf('batch:') === 0){
    const _tabId = String(next).slice(6);
    const _loadP = isFileTabId(_tabId) ? ensureFileTabLoaded(_tabId)
      : (typeof ensureBatchFlows === 'function' ? ensureBatchFlows(_tabId) : null);
    if(_loadP && typeof _loadP.then === 'function') _loadP.then(()=>restoreDetailForTab(next));
  } else {
    restoreDetailForTab(next);
  }
  updateSelCount();
  const _wp = $('#workPane');
  if(typeof renderWorkbench === 'function' && _wp && !_wp.hidden) renderWorkbench();   // #3：工作台跟随当前列表（选中态 / 计数）
  // 切到历史批次 ⇒ 清空服务端命中集合（存档不含头/体，SPEC §0 R1）；切回实时 ⇒ 重搜一次。
  if(typeof renderKindBar === 'function') renderKindBar();   // 需求1：资源类型 chips 跟着 tab 换
  if(!sameTab && typeof scheduleSrvFind === 'function') scheduleSrvFind();
  if(typeof renderFindRows === 'function') renderFindRows();  // 展开态也跟着 tab 走（关着时自身早返回）
  scheduleColRelayout();
}

// 兼容旧调用：'flows' → 调试 tab；'history' → 只展开历史面板（不再自动创建批次 tab）
function setListTab(tab){
  if(tab === 'history'){
    if(typeof toggleHistoryPane === 'function') toggleHistoryPane(true);
    return;
  }
  setActiveListTab('live');
}
function bindListTabs(){
  renderListTabs();   // tab 的点击在渲染时绑定
}
// ---------- 工作台 ----------
// · 收藏 / 书签 → **文件夹树**：内置「我的收藏」「我的书签」+ 可新建文件夹，
// 夹内条目即树叶子，点叶子筛选当前列表；点文件夹只切「激活夹」（新收藏/新书签落到这里）。
// · 设备 / 应用程序 / 域名 / 结构 → 仍是条目列表，点条目筛选（可多选）。
// · 展开为空的分组**不渲染任何占位**（用户：不要「暂无」），只留箭头变化。
const WORK_GROUPS = [
  { key:'收藏', get label(){ return QI18N.t('wt.fav_group'); }, kind:'fav' }, // i18n-ignore: internal group key
  { key:'书签', get label(){ return QI18N.t('fx.bookmark_label'); }, kind:'bm' }, // i18n-ignore: internal group key
  // （批二）：分组值 = 真实设备名（固定/别名/筛选都按它），显示名走别名
  { key:'设备', get label(){ return QI18N.t('col.device'); }, kind:'facet', field:'device', get: f => flowDeviceRaw(f), disp: v => (typeof flowDeviceDisplay === 'function' ? flowDeviceDisplay(v) : (workAliasOf(v) || v)) }, // i18n-ignore: internal group key
  // ：来源分组（使用语言无关稳定键 user / ai-local / ai-driven，展示文案由 disp 动态映射，切换语言不触发离场/入场闪烁）
  { key:'来源', get label(){ return QI18N.t('fc.origin'); }, kind:'facet', field:'origin', get: f => (typeof flowOriginKey === 'function' ? flowOriginKey(f) : flowOriginLabel(f)), disp: v => (typeof flowOriginLabelByKey === 'function' ? flowOriginLabelByKey(v) : v) }, // i18n-ignore: internal group key
  { key:'应用程序', get label(){ return QI18N.t('fc.app'); }, kind:'facet', field:'appName', get: f => f.appName || QI18N.t('fc.unknown_app') }, // i18n-ignore: internal group key
  { key:'域名', get label(){ return QI18N.t('col.host'); }, kind:'facet', field:'domain', get: f => flowHost(f) }, // i18n-ignore: internal group key
  { key:'结构', get label(){ return QI18N.t('wt.struct_group'); }, kind:'struct', field:'struct' }, // i18n-ignore: internal group key
];
const WORK_GROUP_BY = {}; WORK_GROUPS.forEach(g => { WORK_GROUP_BY[g.key] = g; });
const WORK_TREE_KEY = 'qing.workbench.tree';
// （批二）：工作台「固定」与「设备别名」—— 与文件夹/展开状态同层存 localStorage。
// 键：pin[key] = [值...]（值就是 facet 分组值：设备名 / 进程名或包名 / 域名）；alias[真实设备名] = 别名。
const WORK_META_KEY = 'qing.workbench.meta';
let workMeta = { pin:{}, alias:{} };
function workMetaLoad(){
  let raw = null;
  try { raw = JSON.parse(localStorage.getItem(WORK_META_KEY) || 'null'); } catch(e){ raw = null; }
  workMeta = {
    pin: (raw && raw.pin && typeof raw.pin === 'object') ? raw.pin : {},
    alias: (raw && raw.alias && typeof raw.alias === 'object') ? raw.alias : {},
  };
}
function workMetaSave(){ try { localStorage.setItem(WORK_META_KEY, JSON.stringify(workMeta)); } catch(e){} }
function workPins(key){
  if(!Array.isArray(workMeta.pin[key])) workMeta.pin[key] = [];
  return workMeta.pin[key];
}
function workIsPinned(key, v){ return workPins(key).indexOf(v) >= 0; }
function workTogglePin(key, v){
  const arr = workPins(key);
  const i = arr.indexOf(v);
  if(i >= 0) arr.splice(i, 1); else arr.push(v);
  workMetaSave();
}
// ：设备别名已迁到后端（devices.json 的 name）。展示层优先用后端别名，
// 本地 localStorage 的旧别名保留兼容；后端有值时以它为准（设备管理窗口改的就是它）。
let DEV_ALIAS = {};   // IP -> 别名（从 GET /api/devices 同步）
let DEV_ID = {};      // IP -> 后端设备 id（别名写回用）
function workAliasOf(v){
  // 后端别名优先（设备管理窗口改的就是它）；localStorage 仅作迁移前的兜底
  const ip = (String(v || '').match(/(\d+\.\d+\.\d+\.\d+)$/) || [])[1];
  if(ip && DEV_ALIAS[ip]) return DEV_ALIAS[ip];
  const a = workMeta.alias[v];
  return (typeof a === 'string' && a.trim()) ? a.trim() : '';
}
// 拉一次设备别名；顺便把 localStorage 里的旧别名迁到后端（只迁一次，幂等）。
async function loadDeviceAliases(){
  let list = [];
  try{ const r = await fetch(CORE + '/api/devices', {cache:'no-store'}); if(r.ok) list = await r.json(); }catch(e){ return; }
  if(!Array.isArray(list)) return;
  const next = {};
  const ids = {};
  for(const d of list){
    if(d && d.ip && d.id) ids[d.ip] = d.id;
    if(d && d.ip && d.name) next[d.ip] = d.name;
    if(d && d.ip && !d.name){
      const key = /^(127\.|::1$)/.test(d.ip) ? QI18N.t('fc.local_ip', { ip: d.ip }) : QI18N.t('wt.phone_ip', { ip: d.ip });
      const legacy = (workMeta.alias[key] || workMeta.alias[d.ip] || '').trim();
      if(legacy){
        next[d.ip] = legacy;
        try{
          await fetch(CORE + '/api/devices', {method:'PUT', headers:{'Content-Type':'application/json'},
            body: JSON.stringify({ id: d.id, name: legacy })});
        }catch(e){}
      }
    }
  }
  DEV_ALIAS = next;
  DEV_ID = ids;
  try{ renderWorkbench(); renderList(); }catch(e){}
}
function workSetAlias(v, a){
  a = String(a == null ? '' : a).trim();
  if(a) workMeta.alias[v] = a; else delete workMeta.alias[v];
  workMetaSave();
  // ：别名真源已迁后端 —— 这里同步写回去，否则「第二次改名」会被后端旧值盖住。
  const ip = (String(v || '').match(/(\d+\.\d+\.\d+\.\d+)$/) || [])[1];
  const id = ip ? DEV_ID[ip] : '';
  if(!id) return;
  if(a) DEV_ALIAS[ip] = a; else delete DEV_ALIAS[ip];
  fetch(CORE + '/api/devices', {
    method:'PUT', headers:{'Content-Type':'application/json'},
    body: JSON.stringify({ id: id, name: a }),
  }).then(r => { if(r.ok){ try{ renderWorkbench(); renderList(); }catch(e){} } }).catch(()=>{});
}
const WORK_FAV_ICON = qSvg('ic_tab_favorite', '');
const WORK_CHECK_ICON = qSvg('ui_check', 'wi-ck-ico');
const WORK_CHECK_ICON_POP = qSvg('ui_check', 'wi-ck-ico wi-ck-pop');
// （需求3）：书签 / 书签文件夹改用「文件夹 + 右上角贴一枚标签」图标，
// 与「重写文件夹」同族两态 —— 关闭 = 闭合文件夹（本次会话截图样式），
// 开启 = 打开的文件夹。标签压在文件夹顶边上，文件夹轮廓在标签处断开（贴上去的观感）。
// 都是 24×24 viewBox，两态同尺寸，切换不抖动。
const WORK_BM_ICON_CLOSED = qSvg('ic_action_folder_bookmark', '');
const WORK_BM_ICON_OPEN   = qSvg('ic_action_folder_expand', '');
const WORK_BM_ICON = WORK_BM_ICON_CLOSED;   // 兼容旧名字（历史引用分支）

function bindBuiltinWorkFolderName(fo, kind){
  Object.defineProperty(fo, 'name', {
    get(){
      if(window.QI18N && window.QI18N.t){
        return kind === 'fav' ? window.QI18N.t('fx.my_favorites') : window.QI18N.t('wt.my_bookmarks');
      }
      return kind === 'fav' ? 'fx.my_favorites' : 'wt.my_bookmarks';
    },
    set(){ /* 内置文件夹名称始终随当前界面语言动态解析 */ },
    enumerable: true,
    configurable: true,
  });
  return fo;
}
function defaultWorkTree(){
  return {
    fav: [ bindBuiltinWorkFolderName({ id:'fav:my', builtin:true, open:true, items:[] }, 'fav') ],
    bm:  [ bindBuiltinWorkFolderName({ id:'bm:my',  builtin:true, open:true, items:[] }, 'bm') ],
    open: { 收藏:true, 书签:true, 设备:true, 应用程序:true, 域名:true, 结构:false }, // i18n-ignore: internal group keys
    structOpen: {},
    active: { fav:'fav:my', bm:'bm:my' },
  };
}
let workTree = defaultWorkTree();
let workSelection = {};   // facet 分组的选中值（同组多选=或，跨组叠加=与）
let workLeaf = [];        // 书签多选：[{ folderId, domain }, ...]（支持跨书签夹多选，组内或）

function flowStructParts(f){
  if(!f) return null;
  const u = flowURL(f) || String(f.url || '');
  if(f._structCacheUrl === u && f._structCacheVal !== undefined) return f._structCacheVal;
  let scheme = String(f.scheme || '').toLowerCase();
  let auth = '';
  let pathname = '';
  if(u){
    const schemeEnd = u.indexOf('://');
    if(schemeEnd >= 0){
      scheme = u.slice(0, schemeEnd).toLowerCase() || scheme;
      let rest = u.slice(schemeEnd + 3);
      const qIdx = rest.search(/[?#]/);
      if(qIdx >= 0) rest = rest.slice(0, qIdx);
      const slashIdx = rest.indexOf('/');
      if(slashIdx >= 0){
        auth = rest.slice(0, slashIdx);
        pathname = rest.slice(slashIdx);
      } else {
        auth = rest;
      }
    } else {
      let rest = u;
      const qIdx = rest.search(/[?#]/);
      if(qIdx >= 0) rest = rest.slice(0, qIdx);
      pathname = rest;
    }
  }
  if(!auth){
    auth = String(f.host || '').trim();
  }
  if(auth){
    const at = auth.lastIndexOf('@');
    if(at >= 0) auth = auth.slice(at + 1);
    auth = auth.toLowerCase();
  }
  if(!scheme) scheme = 'http';
  if(!pathname && f.path){
    pathname = String(f.path);
    const qIdx = pathname.search(/[?#]/);
    if(qIdx >= 0) pathname = pathname.slice(0, qIdx);
  }
  let res = null;
  if(auth){
    const origin = scheme + '://' + auth;
    const rawSegs = pathname.split('/').filter(Boolean);
    const segs = rawSegs.length > 12 ? rawSegs.slice(0, 12) : rawSegs;
    res = { origin, segs };
  }
  f._structCacheUrl = u;
  f._structCacheVal = res;
  return res;
}

function flowStructPath(f){
  const p = flowStructParts(f);
  if(!p) return '';
  return p.segs.length ? (p.origin + '/' + p.segs.join('/')) : p.origin;
}

function flowHost(f){
  if(!f) return '';
  const u = flowURL(f);
  if(f._hostCacheUrl === u && f._hostCacheVal !== undefined) return f._hostCacheVal;
  let host = '';
  if(u){
    const schemeEnd = u.indexOf('://');
    if(schemeEnd >= 0){
      let start = schemeEnd + 3;
      let end = u.length;
      for(let i = start; i < u.length; i++){
        const ch = u.charCodeAt(i);
        if(ch === 47 || ch === 63 || ch === 35){ end = i; break; } // '/', '?', '#'
      }
      let auth = u.slice(start, end);
      const at = auth.lastIndexOf('@');
      if(at >= 0) auth = auth.slice(at + 1);
      if(auth.charCodeAt(0) === 91){ // IPv6 '['
        const rb = auth.indexOf(']');
        host = rb >= 0 ? auth.slice(0, rb + 1).toLowerCase() : auth.toLowerCase();
      } else {
        const colon = auth.indexOf(':');
        host = (colon >= 0 ? auth.slice(0, colon) : auth).toLowerCase();
      }
    }
  }
  if(!host){
    const fh = String(f.host || '');
    if(fh.charCodeAt(0) === 91){
      const rb = fh.indexOf(']');
      host = rb >= 0 ? fh.slice(0, rb + 1).toLowerCase() : fh.toLowerCase();
    } else {
      const colon = fh.indexOf(':');
      host = (colon >= 0 ? fh.slice(0, colon) : fh).toLowerCase();
    }
  }
  f._hostCacheUrl = u;
  f._hostCacheVal = host;
  return host;
}
function workFolders(kind){ return workTree[kind] || []; }
function findWorkFolder(kind, id){ return workFolders(kind).find(fo => fo.id === id) || null; }
function activeWorkFolder(kind){ return findWorkFolder(kind, workTree.active[kind]) || workFolders(kind)[0] || null; }
// 收藏条目判重口径：**按会话 ID**；老数据迁移出来的「仅 URL」条目没有真 id，按 URL 兜底 ——
// 否则迁移当天用户会看到「明明收藏过却还能再点一次」。
function favItemMatchesFlow(it, f, url){
  const fl = it && it.flow;
  if(!f) return false;
  // 还没迁移成 .flow 的旧条目没有 id 可比，只能按 URL 兜底 —— 直接返回 false 会让同一条
  // 会话在升级当天既能再收藏一次，又从「已在夹里」判不出去。
  if(!fl) return !!url && !!(it && it.url === url);
  if(fl._urlOnly) return !!url && fl.url === url;
  return fl.id === f.id;
}
// 判重必须能按**单个夹**给口径：同一条会话允许同时收进多个收藏夹，
// 拿全局 isCollected 当「这个夹里有没有」会让第二个夹永远显示已收藏、点不动。
function isCollectedIn(f, folderId){
  if(!f) return false;
  const fo = findWorkFolder('fav', folderId);
  if(!fo) return false;
  const u = flowURL(f);
  return (fo.items || []).some(it => favItemMatchesFlow(it, f, u));
}
function isCollected(f){
  if(!f) return false;
  const u = flowURL(f);
  return workFolders('fav').some(fo => (fo.items || []).some(it => favItemMatchesFlow(it, f, u)));
}
function isBookmarked(f){ const h = flowHost(f); return !!h && workFolders('bm').some(fo => fo.items.some(it => it.domain === h)); }

// 归一化域名：去掉协议、路径与端口（弹窗里只填域名）
function normDomain(s){
  return String(s || '').trim()
    .replace(/^[a-z]+:\/\//i, '').replace(/\/.*$/, '').replace(/:\d+$/, '').toLowerCase();
}
// collectFlow 加入 / 移出收藏夹。
//
// 存储口径：按**会话 ID** 存**整条会话摘要**（与历史列表、调试列表里的会话详情一致）。
// 正文类字段不进 localStorage（5MB 配额经不起），只留列表与详情需要的元数据 —— 见 favSnapshot。
// folderId 缺省 = 当前收藏夹。「加入」只在目标夹内去重，「移出」只动被指定的夹（缺省才清全部）——
// 同一条会话本来就可以同时收进多个夹，全局清会让别的夹跟着少一条。
function collectFlow(f, on, folderId){
  if(!f || !f.id) return;
  const url = flowURL(f);
  if(on === true){
    const fo = (folderId ? findWorkFolder('fav', folderId) : activeWorkFolder('fav')) || workFolders('fav')[0];
    if(!fo) return;
    fo.items = (fo.items || []).filter(it => !favItemMatchesFlow(it, f, url));
    // 条目上**同时保留展示字段**（url/host/method）：工作台叶子等既有渲染读的是这些字段，
    // 只在 flow 里放一份会让叶子标签变空。
    fo.items.unshift({ flow: favSnapshot(f), at: Date.now(),
      url, host: flowHost(f), method: f.method || '' });
    fo.open = true;                       // 收进来就展开，否则用户看不出「加去哪了」
    workTree.active.fav = fo.id;
    f.remark = '收藏'; // i18n-ignore: legacy sentinel // i18n-ignore: legacy sentinel
  } else {
    const scope = folderId ? [findWorkFolder('fav', folderId)].filter(Boolean) : workFolders('fav');
    scope.forEach(fo => { fo.items = (fo.items || []).filter(it => !favItemMatchesFlow(it, f, url)); });
    if(!isCollected(f)) f.remark = '';    // 别的夹里还留着就别清备注
  }
  saveWorkTree();
  renderWorkbench();
  if(typeof renderListTabs === 'function') renderListTabs();
  // 正停在这个收藏夹的虚拟批次页签上：列表数据源就是它的 items，必须一起重画
  if(typeof isBatchTab === 'function' && isBatchTab()
     && isFavTabId(String(state.listTab).slice(6)) && typeof renderList === 'function') renderList();
}
// 批量加入收藏夹：合并一次持久化与重绘，避免多选收藏 N 条时反复写入 localStorage。
function collectFlows(flows, folderId){
  const list = (Array.isArray(flows) ? flows : []).filter(x => x && x.id);
  if(!list.length) return 0;
  const fo = (folderId ? findWorkFolder('fav', folderId) : activeWorkFolder('fav')) || workFolders('fav')[0];
  if(!fo) return 0;
  const now = Date.now();
  let added = 0;
  // 逆序 unshift 保持收藏夹内条目与当前列表选中顺序一致。
  for(let i = list.length - 1; i >= 0; i--){
    const f = list[i];
    const url = flowURL(f);
    fo.items = (fo.items || []).filter(it => !favItemMatchesFlow(it, f, url));
    fo.items.unshift({ flow: favSnapshot(f), at: now, url, host: flowHost(f), method: f.method || '' });
    f.remark = '收藏'; // i18n-ignore: legacy sentinel
    added++;
  }
  fo.open = true;
  workTree.active.fav = fo.id;
  saveWorkTree();
  renderWorkbench();
  if(typeof renderListTabs === 'function') renderListTabs();
  if(typeof isBatchTab === 'function' && isBatchTab()
     && isFavTabId(String(state.listTab).slice(6)) && typeof renderList === 'function') renderList();
  return added;
}

// ==================== 我的收藏 ====================
//
// 设计要点（为什么这么做，见 MEMORY.md 里的方案）：
// · 收藏做成**虚拟批次** `state.listTab = 'batch:fav'`，直接复用历史批次那整套列表能力；
// · 存储按**会话 ID** 存**整条摘要**（用户定板），正文类字段不进 localStorage；
// · 老数据（只存了 url 的条目）做**兼容迁移**：能在当前列表里按 url 找到就升级成整条摘要，
// 找不到的保留成「仅 URL」条目 —— 直接丢掉等于用户数据丢失。
// FAV_TAB_ID / isFavTabId 已迁至常驻脚本 child_shared.js。
function favTabIdOf(folderId){ return (!folderId || folderId === 'fav:my') ? FAV_TAB_ID : String(folderId); }
function favFolderIdOfTab(tabId){ return tabId === FAV_TAB_ID ? 'fav:my' : (String(tabId || '').indexOf('fav:') === 0 ? String(tabId) : ''); }
function favFolderByTabId(tabId){ const fid = favFolderIdOfTab(tabId); return fid ? findWorkFolder('fav', fid) : null; }
// 文件夹展开态。老数据没有 open 字段，此时按「收藏默认展开 / 书签只有当前夹展开」推断，
// 升级后既有用户的树才不会整片塌成折叠。
function isWorkFolderOpen(kind, fo){
  if(!fo) return false;
  if(typeof fo.open === 'boolean') return fo.open;
  return kind === 'fav' ? true : (workTree.active[kind] === fo.id);
}
// 收藏 tab 的图标（星形）——与历史批次的时钟图标区分开
const TAB_STAR_SVG = qSvg('ic_tab_favorite', '', 'width="12" height="12"');

// favSnapshot 摘出要长期保存的字段。
// 白名单而不是黑名单：正文（reqBody/respBody/*Raw/图片体/头表）**一律不存** ——
// localStorage 只有 5MB，存正文几百条就爆；而列表与详情需要的元数据是有限的。
const FAV_KEEP = [
  'id','method','url','scheme','host','path','protocol','replay','isWebSocket',
  'statusCode','statusText','serverIP','serverPort','clientIP','clientPort','connId','streamId',
  'reqStartMs','reqEndMs','respStartMs','respEndMs','durationMs','time',
  'reqSize','respSize','totalSize','reqBodySize','respBodySize','reqHeadersSize','respHeadersSize',
  'reqContentType','respContentType','highlight','remark','read','interceptors','interceptorHits','notes','error',
  'appName','clientModel','source',
];
function favSnapshot(f){
  const o = {};
  FAV_KEEP.forEach(k => { if(f && f[k] !== undefined) o[k] = f[k]; });
  return o;
}

// favFlows 摊平当前收藏文件夹里的条目为「会话摘要」数组（虚拟批次的数据源）。
// 顺带做一次性迁移：老条目只有 {url}，这里补成 {flow}。
function favFlows(folderId){
  const fo = folderId ? findWorkFolder('fav', folderId) : activeWorkFolder('fav');
  if(!fo) return [];
  let changed = false;
  const out = [];
  (fo.items || []).forEach(it => {
    if(!it.flow){
      const hit = (state.flows || []).find(f => flowURL(f) === it.url);
      it.flow = hit
        ? favSnapshot(hit)
        : { id:'url:' + it.url, url: it.url, host: it.host || '', method: it.method || '', _urlOnly: true };
      changed = true;
    }
    out.push(it.flow);
  });
  if(changed){ try{ saveWorkTree(); }catch(e){} }
  return out;
}

// openFavTab 打开（或在已有 tab 上切到）某个收藏夹的虚拟批次列表。
function openFavTab(folderId){
  const fo = (folderId ? findWorkFolder('fav', folderId) : activeWorkFolder('fav')) || workFolders('fav')[0];
  if(!fo) return;
  workTree.active.fav = fo.id;
  if(!Array.isArray(state.openTabs)) state.openTabs = [];
  const tabId = favTabIdOf(fo.id);
  if(state.openTabs.indexOf(tabId) < 0) state.openTabs.push(tabId);
  saveWorkTree();
  setActiveListTab('batch:' + tabId);
  renderWorkbench();
}

// removeFavoritesConfirm 弹**页内确认框**，确认后把选中的会话从收藏里移除。
// 文案逐字对齐需求：「确定删除选中的收藏记录？删除后将无法恢复！」
function removeFavoritesConfirm(ids, folderId){
  const sel = new Set(ids || []);
  if(!sel.size){ toast(QI18N.t('wt.no_fav_selected')); return; }
  const dlg = $('#favDelDlg'), ovl = $('#favDelOverlay');
  if(!dlg){ // 兜底：弹窗没渲染出来时不静默失败
    toast(QI18N.t('wt.confirm_unavail'));
    return;
  }
  const done = () => {
    dlg.classList.remove('show'); if(ovl) ovl.classList.remove('show');
    const okB = document.getElementById('favDelOk'); if(okB) okB.onclick = null;
    const ccB = document.getElementById('favDelCancel'); if(ccB) ccB.onclick = null;
    if(ovl) ovl.removeEventListener('click', onCancel);
  };
  // ⚠ 只在「删除」按钮上确认。「取消」也是弹窗内的一次点击，
  // 若把 onOk 绑在弹窗容器上，点取消会变成删除 —— 这是本轮自己写出来又自己抓到的 bug。
  const onOk = () => {
    done();
    const targetFo = folderId ? findWorkFolder('fav', folderId) : null;
    const scope = targetFo ? [targetFo] : workFolders('fav');
    let n = 0;
    scope.forEach(fo => {
      const before = (fo.items || []).length;
      fo.items = (fo.items || []).filter(it => !(it.flow && sel.has(it.flow.id)));
      n += before - fo.items.length;
    });
    // 同一条会话可能还在别的收藏夹里：只剩这里清掉了的才撤备注，否则会误抹别人的收藏标记。
    (state.flows || []).forEach(live => {
      if(live && sel.has(String(live.id)) && !isCollected(live) && live.remark === '收藏') live.remark = ''; // i18n-ignore: legacy sentinel
    });
    saveWorkTree();
    state.selectedIds = new Set();
    closeDetailForRemoved(sel);   // #4：删掉当前详情那条也要关面板
    state.selectedId = null;
    state.selAnchor = null;
    // 必须重画 tab 栏：标签里带收藏条数，不重画会停在删除前的数字。
    renderList(); renderListTabs(); renderWorkbench();
    maybeResetFiltersForEmptyList();   // #6：收藏夹删空同样重置
    toast(QI18N.t('wt.removed_from_fav', { name: targetFo ? targetFo.name : QI18N.t('fx.my_favorites'), n: n }));
  };
  const onCancel = () => done();
  const okBtn = document.getElementById('favDelOk');
  const cancelBtn = document.getElementById('favDelCancel');
  if(okBtn) okBtn.onclick = onOk;
  if(cancelBtn) cancelBtn.onclick = onCancel;
  if(ovl) ovl.addEventListener('click', onCancel);
  dlg.classList.add('show');
  if(ovl) ovl.classList.add('show');
}

function addBookmark(domain, folderId){
  const d = normDomain(domain); if(!d) return false;
  const fo = findWorkFolder('bm', folderId) || activeWorkFolder('bm'); if(!fo) return false;
  if(!fo.items.some(it => it.domain === d)) fo.items.unshift({ domain:d, at:Date.now() });
  fo.open = true;                    // 新书签要看得见：目标夹没展开时顺手展开
  workTree.active.bm = fo.id;
  (Array.isArray(state.flows) ? state.flows : []).forEach(f => { if(flowHost(f) === d){ f.bookmark = true; f.bookmarkName = d; } });
  saveWorkTree();
  return true;
}
function removeBookmark(domain){
  const d = normDomain(domain); if(!d) return false;
  let hit = false;
  workFolders('bm').forEach(fo => { const n = fo.items.length; fo.items = fo.items.filter(it => it.domain !== d); if(fo.items.length !== n) hit = true; });
  (Array.isArray(state.flows) ? state.flows : []).forEach(f => { if(flowHost(f) === d){ f.bookmark = false; f.bookmarkName = ''; } });
  if(hit){
    if(removeWorkBmSelection(null, d)){
      state.workRules = buildWorkRules();
      if(typeof renderChips === 'function') renderChips();
    }
    saveWorkTree();
  }
  return hit;
}
function isWorkBmSelected(folderId, domain){
  if(!folderId || !domain || !Array.isArray(workLeaf)) return false;
  return workLeaf.some(x => x && x.folderId === folderId && x.domain === domain);
}
function toggleWorkBmSelection(folderId, domain){
  if(!folderId || !domain) return;
  if(!Array.isArray(workLeaf)) workLeaf = [];
  const i = workLeaf.findIndex(x => x && x.folderId === folderId && x.domain === domain);
  if(i >= 0) workLeaf.splice(i, 1);
  else workLeaf.push({ folderId, domain });
}
function clearWorkBmFolderSelection(folderId){
  if(!folderId || !Array.isArray(workLeaf) || !workLeaf.length) return false;
  const before = workLeaf.length;
  workLeaf = workLeaf.filter(x => !(x && x.folderId === folderId));
  return workLeaf.length !== before;
}
function removeWorkBmSelection(folderId, domain){
  if(!domain || !Array.isArray(workLeaf) || !workLeaf.length) return false;
  const before = workLeaf.length;
  workLeaf = workLeaf.filter(x => !(x && x.domain === domain && (!folderId || x.folderId === folderId)));
  return workLeaf.length !== before;
}
function renameWorkBmSelection(folderId, oldDomain, newDomain){
  if(!folderId || !oldDomain || !Array.isArray(workLeaf) || !workLeaf.length) return false;
  const had = isWorkBmSelected(folderId, oldDomain);
  if(!had) return false;
  removeWorkBmSelection(folderId, oldDomain);
  if(newDomain && !isWorkBmSelected(folderId, newDomain)){
    workLeaf.push({ folderId, domain: newDomain });
  }
  return true;
}
function pruneWorkBmSelection(){
  if(!Array.isArray(workLeaf) || !workLeaf.length){ workLeaf = []; return false; }
  const seen = new Set();
  const next = [];
  workLeaf.forEach(x => {
    if(!x || !x.folderId || !x.domain) return;
    const fo = findWorkFolder('bm', x.folderId);
    if(!fo || !(fo.items || []).some(it => it && it.domain === x.domain)) return;
    const key = x.folderId + '\0' + x.domain;
    if(seen.has(key)) return;
    seen.add(key);
    next.push({ folderId: x.folderId, domain: x.domain });
  });
  const changed = next.length !== workLeaf.length;
  workLeaf = next;
  return changed;
}
// 书签文件夹右键「全选 / 全不选」：批量勾选或取消该夹内全部书签筛选条目，不影响其他书签夹。
function setWorkBmFolderSelection(fo, on){
  if(!fo) return;
  if(!Array.isArray(workLeaf)) workLeaf = [];
  workLeaf = workLeaf.filter(x => !(x && x.folderId === fo.id));
  if(on){
    const seen = new Set();
    (fo.items || []).forEach(it => {
      const dom = it && it.domain;
      if(!dom || seen.has(dom)) return;
      seen.add(dom);
      workLeaf.push({ folderId: fo.id, domain: dom });
    });
  }
  applyWorkbenchFilter();
  renderWorkbench();
}

function loadWorkTree(){
  workMetaLoad();   // （批二）：固定/别名与文件夹树同一次载入
  // ：设备别名已迁后端 —— 拉一次并把旧 localStorage 别名迁过去
  loadDeviceAliases();
  let raw = null;
  try { raw = JSON.parse(localStorage.getItem(WORK_TREE_KEY) || 'null'); } catch(e){ raw = null; }
  const d = defaultWorkTree();
  if(!raw || typeof raw !== 'object'){ workTree = d; return; }
  // 旧版条目可能只带 flow.url（没有顶层 url）：两处都认，否则重启会把它们静默丢掉。
  const itemUrl = (x) => String(x.url || (x.flow && x.flow.url) || '');
  const normItems = (kind, arr) => (Array.isArray(arr) ? arr : []).filter(x => x && typeof x === 'object'
      && (kind === 'fav' ? itemUrl(x) : String(x.domain || '')))
    .map(x => {
      if(kind !== 'fav') return { domain:normDomain(x.domain), at:Number(x.at)||0 };
      const it = { url:itemUrl(x), host:String(x.host||''), method:String(x.method||''), at:Number(x.at)||0 };
      // 会话摘要必须跟着恢复：只留 url 会让重启后的收藏条目退化成「仅 URL」，
      // 列表里没有方法/状态/耗时，点开也拿不到原始请求 —— 等于把收藏的摘要弄丢。
      if(x.flow && typeof x.flow === 'object') it.flow = x.flow;
      return it;
    });
  const ra = (raw.active && typeof raw.active === 'object') ? raw.active : {};
  let hadDirtyBuiltinName = false;
  const normFolders = (kind, arr, builtinId) => {
    const activeId = kind === 'fav' ? ra.fav : ra.bm;
    const out = [];
    (Array.isArray(arr) ? arr : []).forEach((fo, i) => {
      if(!fo || typeof fo !== 'object') return;
      const b = !!fo.builtin || fo.id === builtinId;
      const id = b ? builtinId : String(fo.id || (kind + ':f' + i));
      if(b && (fo.name === 'fx.my_favorites' || fo.name === 'wt.my_bookmarks')) hadDirtyBuiltinName = true;
      const row = { id, name: b ? '' : String(fo.name || QI18N.t('wp.new_folder')),
                    builtin: b, open:true, items: normItems(kind, fo.items) };
      if(b) bindBuiltinWorkFolderName(row, kind);
      // 展开态跟着存档走；缺省的旧数据按与 isWorkFolderOpen 相同的口径补齐。
      row.open = (typeof fo.open === 'boolean') ? fo.open : (kind === 'fav' ? true : id === activeId);
      out.push(row);
    });
    if(!out.some(fo => fo.id === builtinId)){
      out.unshift(bindBuiltinWorkFolderName({ id:builtinId, builtin:true,
                    open: kind === 'fav' ? true : (builtinId === activeId), items:[] }, kind));
    }
    return out;
  };
  const fav = normFolders('fav', raw.fav, 'fav:my');
  const bm  = normFolders('bm',  raw.bm,  'bm:my');
  const open = Object.assign({}, d.open);
  if(raw.open && typeof raw.open === 'object'){
    WORK_GROUPS.forEach(g => { if(typeof raw.open[g.key] === 'boolean') open[g.key] = raw.open[g.key]; });
  }
  const structOpen = (raw.structOpen && typeof raw.structOpen === 'object') ? Object.assign({}, raw.structOpen) : {};
  workTree = {
    fav, bm, open, structOpen,
    active: {
      fav: fav.some(fo => fo.id === ra.fav) ? ra.fav : 'fav:my',
      bm:  bm.some(fo => fo.id === ra.bm)   ? ra.bm  : 'bm:my',
    },
  };
  if(hadDirtyBuiltinName) saveWorkTree();
}
function saveWorkTree(){ try { localStorage.setItem(WORK_TREE_KEY, JSON.stringify(workTree)); } catch(e){} }

// 页内命名弹窗（新建书签 / 新建文件夹 / 重命名 共用）
let ndResolve = null;
// ndOptional：本次弹窗是否允许留空。
// 备注需要它 —— 「清空备注」就是把输入框清空后点完成；若沿用「必填」逻辑，
let ndOptional = false;
// （需求2）：命名长度上限 = 100 **字符**（按码点：中文/汉字/阿拉伯数字/常用 emoji 各算 1），
// （需求3）：上限仍是 100 **字符**（按码点：汉字/数字/常用 emoji 各算 1）。
// 但**不再在 input 里静默截断** —— 那正会「中间插入把末尾顶掉」。改为：
// · 键入走 beforeinput 预演拦截（超限时一个字符都进不去，见 bindNameDialog）；
// · IME 组字期间不拦，组字结束后若超限则**整段丢弃**并提示。
const NAME_MAX = 100;
function nameCap(s){
  const str = String(s == null ? '' : s);
  const arr = Array.from(str);
  return arr.length > NAME_MAX ? arr.slice(0, NAME_MAX).join('') : str;
}
// 命名弹窗的保存前校验：返回非空字符串 = 拒绝保存（toast 提示 + 弹窗不关）
let ndValidate = null;
function syncNameOk(){
  const inp = $('#ndInput'), ok = $('#ndOk');
  if(!inp || !ok) return;
  const bad = ndOptional ? false : !String(inp.value || '').trim();
  if(typeof setBtnDisabled === 'function') setBtnDisabled(ok, bad, bad ? QI18N.t('wt.enter_name_first') : '');
  else ok.disabled = bad;
}
function openNameDialog(opt){
  const o = opt || {};
  const dlg = $('#nameDlg'), ov = $('#nameOverlay'), inp = $('#ndInput');
  if(!dlg || !inp) return Promise.resolve(null);
  $('#ndTitle').textContent = o.title || QI18N.t('wt.new_title');
  ndOptional = !!o.optional;
  ndValidate = (typeof o.validate === 'function') ? o.validate : null;
  // 允许留空的场景（备注）不画必填星号，否则界面自相矛盾
  $('#ndLabel').innerHTML = esc(o.label || QI18N.t('wp.name_label')) + (o.optional ? '' : ' <span class="req">*</span>');
  inp.placeholder = o.placeholder || '';
  inp.value = nameCap(o.value || '');
  dlg.classList.add('show'); if(ov) ov.classList.add('show');
  syncNameOk();
  setTimeout(() => { try { inp.focus(); inp.select(); } catch(e){} }, 0);
  return new Promise(resolve => { ndResolve = resolve; });
}
function closeNameDialog(v){
  // （需求2）：保存前校验 —— 不通过就**不关闭**，toast 提示并把输入全选，便于直接改
  if(v != null && typeof ndValidate === 'function'){
    let msg = '';
    try{ msg = ndValidate(String(v)) || ''; }catch(e){ msg = ''; }
    if(msg){
      try{ toast(String(msg)); }catch(e){}
      const inp = $('#ndInput');
      if(inp){ try{ inp.focus(); inp.select(); }catch(e){} }
      return;
    }
  }
  const dlg = $('#nameDlg'), ov = $('#nameOverlay');
  if(dlg) dlg.classList.remove('show');
  if(ov) ov.classList.remove('show');
  const r = ndResolve; ndResolve = null;
  if(r) r(v);
}
function bindNameDialog(){
  const inp = $('#ndInput'); if(!inp) return;
  // （需求3）超 100 字符**硬拦**：
  // · 键入/粘贴：beforeinput 预演「输入后的值」，超限就 preventDefault —— 一个字符都进不去，绝不「顶掉末尾」；
  // · IME 组字：**组字期间不拦**（否则拼音打不出来）；组字结束若超限则**整段丢弃**（回到组字前的值）；
  // · 兜底（浏览器没走 beforeinput，或拿不到文本内容的插入，如拼写更正/拖放/自动填充）：
  // 若超限则**回滚到本次输入前的快照**（不从头截、不顶掉末尾）；确实拿不到快照才退化为从头截。
  let ndComposing = false, ndCompSnap = null, ndSnap = null, ndSnapFresh = false, ndCompRecent = false;
  let _ndToastAt = 0;
  const ndOver = () => {                       // 连按不刷屏：800ms 内只提示一次
    const now = Date.now();
    if(now - _ndToastAt < 800) return;
    _ndToastAt = now;
    try{ toast(QI18N.t('wt.name_too_long', { max: NAME_MAX })); }catch(e){}
  };
  const ndExceeds = (v) => Array.from(String(v == null ? '' : v)).length > NAME_MAX;
  // 超限时要回滚到哪：组字刚结束优先用组字前的快照，否则用本次 beforeinput 的快照（都不合用 → null）
  const ndRollback = () => {
    const snap = ndCompRecent ? ndCompSnap : (ndSnapFresh ? ndSnap : null);
    return (snap != null && !ndExceeds(snap)) ? snap : null;
  };
  inp.addEventListener('compositionstart', () => {
    ndComposing = true;
    ndCompSnap = String(inp.value);            // 组字前的值（「整段丢弃」时回到这里）
  });
  inp.addEventListener('compositionend', () => {
    ndComposing = false;
    ndCompRecent = true;
    if(ndExceeds(inp.value)){
      const back = (ndCompSnap != null && !ndExceeds(ndCompSnap)) ? ndCompSnap : nameCap(inp.value);
      inp.value = back;                        // 「整段丢弃」= 回到组字前的值
      ndOver();
    }
    ndSnap = String(inp.value);
    syncNameOk();
  });
  inp.addEventListener('beforeinput', (e) => {
    if(!e) return;
    if(ndComposing) return;                    // 组字期间放行，交给 compositionend 判定
    ndSnap = String(inp.value); ndSnapFresh = true;   // 快照：兜底回滚用
    const it = String(e.inputType || '');
    if(it.indexOf('delete') === 0) return;     // 删除类放行
    let data = e.data == null ? '' : String(e.data);
    if(!data && e.dataTransfer && e.dataTransfer.getData){   // 拖放/部分插入把内容放在 dataTransfer
      try{ data = e.dataTransfer.getData('text/plain') || ''; }catch(err){}
    }
    if(!data) return;                          // 拿不到内容 → 交由 input 兜底回滚（G2）
    const st = inp.selectionStart == null ? String(inp.value).length : inp.selectionStart;
    const en = inp.selectionEnd == null ? st : inp.selectionEnd;
    const next = String(inp.value).slice(0, st) + data + String(inp.value).slice(en);
    if(ndExceeds(next)){ e.preventDefault(); ndSnapFresh = false; ndOver(); }
  });
  // 兜底：**优先回滚**到本次输入前的快照（不「顶掉末尾」）；没有可用快照才退化为从头截断
  inp.addEventListener('input', () => {
    if(!ndComposing && ndExceeds(inp.value)){
      const back = ndRollback();
      inp.value = (back != null) ? back : nameCap(inp.value);
      ndOver();
    }
    ndSnapFresh = false; ndCompRecent = false;
    ndSnap = String(inp.value);
    syncNameOk();
  });
  inp.addEventListener('keydown', (e)=>{
    if(e.key === 'Enter'){
      e.preventDefault();
      const ok=$('#ndOk');
      if(ok && !ok.disabled && ok.getAttribute('aria-disabled') !== 'true') closeNameDialog(String(inp.value).trim());
      else if(ok && ok.dataset && ok.dataset.disReason && typeof toast === 'function') toast(ok.dataset.disReason);
    }
    else if(e.key === 'Escape'){ e.preventDefault(); closeNameDialog(null); }
  });
  const c = $('#ndCancel'); if(c) c.addEventListener('click', ()=>closeNameDialog(null));
  const k = $('#ndOk'); if(k) k.addEventListener('click', ()=>{ if(!k.disabled && k.getAttribute('aria-disabled') !== 'true') closeNameDialog(String(inp.value).trim()); });
  const ov = $('#nameOverlay'); if(ov) ov.addEventListener('click', ()=>closeNameDialog(null));
}

// 工作台「实时计数」的刷新入口（新会话到达 / 列表状态变化时由 updateListStats 调用）。
//
// 为什么需要它：renderWorkbench 原先只在**用户交互**（点击条目、折叠、右键、打开面板、
// 清除）时调用 —— 面板开着抓包时，条目右侧的计数会一直冻在打开那一刻。
//
// 为什么要节流：每条流量都重建整个面板会拖慢抓包（域名/应用条目多时尤其明显），
// 而且用户正在翻看列表时会被反复拽回顶部。这里 400ms 合并一次，并在渲染时保留滚动位置。
let _workRefreshTimer = 0;
function scheduleWorkbenchRefresh(){
  const p = $('#workPane');
  if(!p || p.hidden || p.classList.contains('pane-closing')) return;          // 面板没开，不用折腾（展开时会整体渲染一次）
  if(_workRefreshTimer) return;       // 已在队列里，合并掉
  _workRefreshTimer = setTimeout(() => { _workRefreshTimer = 0; renderWorkbench(); }, 400);
}

// 就地切换工作台分组展开/收起：不触发整棵 innerHTML 重建（消除连点标题的主线程卡顿），
// 配合 dialogs_extra.css 的 .work-items 真实高度过渡（interpolate-size + allow-discrete）平滑展开/收起，
// 展开期不向上越界、打断可从当前高度无缝反向衔接。
function toggleWorkGroup(k){
  const next = !workTree.open[k];
  workTree.open[k] = next;
  saveWorkTree();
  const root = $('#workList');
  const gEl = root && Array.from(root.querySelectorAll('.work-group[data-wg]')).find(x => x.dataset.wg === k);
  if(!gEl){ renderWorkbench(); return; }
  const caret = gEl.querySelector('.work-group-head .caret');
  if(caret) caret.classList.toggle('open', next);
  // 同步更新分组与整树 __wbSig 中对应组的展开态，使后续实时计数/勾选刷新仍命中就地更新
  if(gEl && gEl.__wbGroupSig){
    try{
      const gsig = JSON.parse(gEl.__wbGroupSig);
      if(Array.isArray(gsig) && gsig.length >= 2 && gsig[0] === k && typeof gsig[1] === 'boolean'){
        gsig[1] = next;
        gEl.__wbGroupSig = JSON.stringify(gsig);
      }
    }catch(e){}
  }
  if(root && root.__wbSig){
    try{
      const sig = JSON.parse(root.__wbSig);
      for(let i = 0; i < sig.length; i++){
        if(Array.isArray(sig[i]) && sig[i].length >= 2 && sig[i][0] === k && typeof sig[i][1] === 'boolean'){
          sig[i][1] = next;
          break;
        }
      }
      root.__wbSig = JSON.stringify(sig);
    }catch(e){}
  }
  const box = gEl.querySelector('.work-items');
  if(!box) return;
  if(next){
    box.classList.add('wb-anim-open');
    box.hidden = false;
  }else{
    box.classList.remove('wb-anim-open');
    box.hidden = true;
  }
}

function bindWorkGroupEvents(scopeEl){
  if(!scopeEl) return;
  // facet 条目：**多选**（同组内可勾多个，命中任一即可；再点取消）；跨组之间是「与」
  scopeEl.querySelectorAll('[data-wgroup]').forEach(el => el.addEventListener('click', ()=>{
    const k = el.dataset.wgroup, v = el.dataset.wvalue;
    const arr = Array.isArray(workSelection[k]) ? workSelection[k].slice() : (workSelection[k] ? [workSelection[k]] : []);
    const i = arr.indexOf(v);
    if(i >= 0) arr.splice(i, 1); else arr.push(v);
    workSelection[k] = arr;
    applyWorkbenchFilter(); renderWorkbench();
  }));
  scopeEl.querySelectorAll('[data-wstoggle]').forEach(el => el.addEventListener('click', (e)=>{
    e.stopPropagation();
    const key = el.dataset.wstoggle;
    if(!key) return;
    if(!workTree.structOpen || typeof workTree.structOpen !== 'object') workTree.structOpen = {};
    workTree.structOpen[key] = !workTree.structOpen[key];
    saveWorkTree();
    renderWorkbench();
  }));
  scopeEl.querySelectorAll('[data-wtoggle]').forEach(el => el.addEventListener('click', ()=>{
    toggleWorkGroup(el.dataset.wtoggle);
  }));
  scopeEl.querySelectorAll('[data-wfolder]').forEach(el => el.addEventListener('click', ()=>{
    const kind = el.dataset.wkind, folId = el.dataset.wfolder;
    const fo = findWorkFolder(kind, folId);
    if(!fo) return;
    // 点收藏夹（含「我的收藏」与自定义收藏夹）= 直接跳转到右侧对应的收藏 tab 页，左侧不展开详细 URL。
    if(kind === 'fav'){
      workTree.active.fav = fo.id;
      saveWorkTree();
      openFavTab(fo.id);
      return;
    }
    const wasOpen = isWorkFolderOpen('bm', fo);
    // 兄弟夹的展开态先固化成显式布尔：切换 active.bm 会让「按 active 推断」的默认值整体翻转，
    // 表现就是点一个夹、旁边几个夹的图标跟着一起变。
    workFolders('bm').forEach(x => { if(typeof x.open !== 'boolean') x.open = (workTree.active.bm === x.id); });
    fo.open = !wasOpen;
    workTree.active.bm = fo.id;
    // 收起书签文件夹时保留夹内已选书签，与收起应用程序/域名分组行为一致。
    saveWorkTree(); renderWorkbench();
  }));
  scopeEl.querySelectorAll('[data-wleaf]').forEach(el => el.addEventListener('click', ()=>{
    const kind = el.dataset.wkind, folderId = el.dataset.wleaf, idx = Number(el.dataset.widx);
    // 收藏叶子 = 打开它所在的收藏夹页签，并顺手选中这条会话（列表里本来就有，不必再筛一次）
    if(kind === 'fav'){
      openFavTab(folderId);
      const fo = findWorkFolder('fav', folderId);
      const it = (fo && fo.items) ? fo.items[idx] : null;
      if(it && it.flow && it.flow.id && typeof selectOne === 'function') selectOne(it.flow.id);
      return;
    }
    const fo = findWorkFolder('bm', folderId);
    const it = (fo && Array.isArray(fo.items)) ? fo.items[idx] : null;
    if(!it || !it.domain) return;
    toggleWorkBmSelection(folderId, it.domain);
    applyWorkbenchFilter(); renderWorkbench();
  }));
}

function renderWorkbench(){
  // 同步/手动渲染时取消待执行的节流任务，免得刚画完又画一遍
  if(_workRefreshTimer){ clearTimeout(_workRefreshTimer); _workRefreshTimer = 0; }
  const _wpGuard = $('#workPane');
  if(_wpGuard && _wpGuard.classList.contains('pane-closing')) return;
  const root = $('#workList'); if(!root) return;
  const keepScroll = root.scrollTop;   // 重建局部组时保住滚动位置
  // （#3）：候选值与计数取**当前列表**的数据集（历史批次 / 收藏 tab 不再用实时会话）。
  let flows = [];
  try{ flows = activeFlows() || []; }catch(e){ flows = Array.isArray(state.flows) ? state.flows : []; }
  const _wp = $('#workPane');
  const _sameTab = !!(root.__wbSig && root.__wbTab === state.listTab);
  // 仅同页签内由「未选中 → 选中」的条目播放打勾微弹；已选中条目、切页签、语言切换与展开折叠不重播动画。
  const _prevChecked = (_wp && !_wp.hidden && _sameTab && !window.__qingLangSwitching && root.__wbChecked instanceof Set)
    ? root.__wbChecked : null;
  const _curChecked = new Set();
  Object.keys(workSelection || {}).forEach(k => {
    const arr = Array.isArray(workSelection[k]) ? workSelection[k] : (workSelection[k] ? [workSelection[k]] : []);
    arr.forEach(v => { if(v) _curChecked.add('i\0' + k + '\0' + v); });
  });
  (Array.isArray(workLeaf) ? workLeaf : []).forEach(x => {
    if(x && x.folderId && x.domain) _curChecked.add('l\0' + x.folderId + '\0' + x.domain);
  });
  const checkIconHtml = (ckKey, active) => {
    if(!active) return '';
    return (_prevChecked && !_prevChecked.has(ckKey)) ? WORK_CHECK_ICON_POP : WORK_CHECK_ICON;
  };
  // 按分组维护结构签名（不含选中态、计数与本地化展示文案），多选切换时未变结构的分组就地更新，
  // 避免整树 innerHTML 重建导致已选对勾重播动画或邻组图标闪烁。
  const structSig = [];
  const groupPlans = [];
  // 单遍聚合 facet 分组与 URL 结构树，消除对数万条会话重复多遍全表扫描。
  const facetGroups = WORK_GROUPS.filter(g => g.kind === 'facet');
  const facetMaps = new Map();
  const facetAllSeen = new Map();
  const structRoots = new Map();
  const activeWorkRules = (state.workRules || []).filter(findRuleActive);
  const hasWorkRules = activeWorkRules.length > 0;
  const needAllSeen = new Set();
  for(let gi = 0; gi < facetGroups.length; gi++){
    const g = facetGroups[gi];
    facetMaps.set(g.key, new Map());
    if(workPins(g.key).length){
      facetAllSeen.set(g.key, new Set());
      needAllSeen.add(g.key);
    }
  }
  const passWorkExcept = (f, skipField) => {
    for(let ri = 0; ri < activeWorkRules.length; ri++){
      const r = activeWorkRules[ri];
      if(skipField && r.field === skipField) continue;
      if(!matchFindRule(f, r)) return false;
    }
    return true;
  };
  for(let fi = 0; fi < flows.length; fi++){
    const f = flows[fi];
    const baseOk = qfMatch(f) && passFindRulesOnly(f);
    if(!baseOk && !needAllSeen.size) continue;
    for(let gi = 0; gi < facetGroups.length; gi++){
      const g = facetGroups[gi];
      const trackAll = needAllSeen.has(g.key);
      if(!baseOk && !trackAll) continue;
      const isApp = (g.key === '应用程序'); // i18n-ignore: internal group key // i18n-ignore: internal group key
      const app = isApp ? flowApp(f) : null;
      const v = String((app ? app.value : (g.get ? g.get(f) : '')) || '').trim();
      if(!v) continue;
      if(trackAll) facetAllSeen.get(g.key).add(v);
      if(!baseOk) continue;
      if(hasWorkRules && !passWorkExcept(f, g.field)) continue;
      const map = facetMaps.get(g.key);
      let e = map.get(v);
      if(!e){ e = { n:0, pkg:false }; map.set(v, e); }
      e.n++;
      if(app && app.pkg) e.pkg = true;
    }
    if(baseOk && (!hasWorkRules || passWorkExcept(f, 'struct'))){
      const sp = flowStructParts(f);
      if(sp && sp.origin){
        let node = structRoots.get(sp.origin);
        if(!node){
          node = { key: sp.origin, label: sp.origin, n: 0, children: new Map() };
          structRoots.set(sp.origin, node);
        }
        node.n++;
        for(let si = 0; si < sp.segs.length; si++){
          const seg = sp.segs[si];
          const childKey = node.key + '/' + seg;
          let child = node.children.get(seg);
          if(!child){
            child = { key: childKey, label: '/' + seg, n: 0, children: new Map() };
            node.children.set(seg, child);
          }
          child.n++;
          node = child;
        }
      }
    }
  }
  WORK_GROUPS.forEach(g => {
    const open = !!workTree.open[g.key];
    const gSig = [g.key, open];
    const gItemState = new Map();
    const gFolderState = new Map();
    const gLeafState = new Map();
    let body = '';
    if(g.kind === 'facet'){
      const isApp = (g.key === '应用程序'); // i18n-ignore: internal group key
      const map = facetMaps.get(g.key) || new Map();
      const chosen = new Set(Array.isArray(workSelection[g.key]) ? workSelection[g.key] : (workSelection[g.key] ? [workSelection[g.key]] : []));
      // 「应用程序」条目左侧显示原始图标：本机进程走 /api/appicon?name=，
      // 手机应用走 /api/appicon?pkg=（图标由 CMFA 推送、后端内存缓存）
      const withIcon = isApp;
      const seenAll = facetAllSeen.get(g.key);
      // 固定项置顶且无流量也显示；但有流量却被当前筛选筛掉的固定项要隐藏。
      workPins(g.key).forEach(v => {
        if(map.has(v)) return;
        if(seenAll && seenAll.has(v)) return;
        map.set(v, { n:0, pkg:false });
      });
      body = Array.from(map.entries())
        .sort((a,b) => {
          const pa = workIsPinned(g.key, a[0]) ? 0 : 1;
          const pb = workIsPinned(g.key, b[0]) ? 0 : 1;
          return pa !== pb ? pa - pb : a[0].localeCompare(b[0]);
        })
        .map(([v,info]) => {
          // 手机流量的显示名用 CMFA 推来的应用名（没拿到就先显示包名），分组值仍是包名；
          // 本机进程的显示名去掉 .exe 后缀，分组值 data-wvalue 与
          // 图标查询 ?name= 仍用原始进程名（sysproc 按原始名登记图标，动了会丢图）
          const label = (info.pkg && APP_META[v]) ? APP_META[v] : (info.pkg ? v : v.replace(/\.exe$/i, ''));
          const shown = g.disp ? g.disp(v) : label;     // 设备组：别名优先（g.label 是分组名，是字符串，不能当函数）
          // 槽位常驻：无图与「未知应用」统一显示通用占位 SVG 图标，不留白、不引起文字横跳
          const ico = withIcon ? appIconSlotHTML(v, !!info.pkg, 'wi-islot', 'wi-ico') : '';
          const pinned = workIsPinned(g.key, v);
          const isChosen = chosen.has(v);
          const ckKey = 'i\0' + g.key + '\0' + v;
          gSig.push([v, !!info.pkg, info.pkg ? _appMetaVer : 0, pinned]);
          const hasAliasDiff = !!(shown && v && shown !== v && v.toLowerCase() !== (shown + '.exe').toLowerCase());
          const fullTip = hasAliasDiff ? (shown + ' (' + v + ')') : '';
          gItemState.set(v, { n: info.n, shown: shown, fullTip: fullTip, active: isChosen, ckKey: ckKey });
          return `<div class="work-item ${isChosen?'active':''}" data-wgroup="${esc(g.key)}" data-wvalue="${esc(v)}"${info.pkg?' data-wpkg="1"':''}${pinned?' data-wpin="1"':''}${fullTip?' data-wfull="'+esc(fullTip)+'"':''}>${ico}<span class="wi-name">${esc(shown)}</span><span class="wi-count">${info.n}</span><span class="wi-check" aria-hidden="true">${checkIconHtml(ckKey, isChosen)}</span></div>`;
        })
        .join('');
      if(!body) body = '';   // 空 → 不渲染占位
    } else if(g.kind === 'struct'){
      const chosen = new Set(Array.isArray(workSelection[g.key]) ? workSelection[g.key] : (workSelection[g.key] ? [workSelection[g.key]] : []));
      const structOpenMap = workTree.structOpen || {};
      const renderStructNodes = (map, depth) => {
        if(!map || !map.size) return '';
        let out = '';
        const list = Array.from(map.values()).sort((a, b) => a.label.localeCompare(b.label));
        for(let i = 0; i < list.length; i++){
          const node = list[i];
          const hasChildren = node.children.size > 0;
          const nodeOpen = hasChildren && !!structOpenMap[node.key];
          const isChosen = chosen.has(node.key);
          const ckKey = 'i\0' + g.key + '\0' + node.key;
          gSig.push([node.key, node.label, nodeOpen, hasChildren]);
          gItemState.set(node.key, { n: node.n, shown: null, fullTip: null, active: isChosen, ckKey: ckKey });
          const caretHtml = hasChildren
            ? `<span class="ws-caret${nodeOpen ? ' open' : ''}" data-wstoggle="${esc(node.key)}" role="button" tabindex="-1" aria-label="${esc(QI18N.t('wt.toggle_expand_aria'))}">›</span>`
            : '<span class="ws-caret-ph" aria-hidden="true"></span>';
          out += `<div class="work-item work-struct-node${isChosen ? ' active' : ''}" data-wgroup="${esc(g.key)}" data-wvalue="${esc(node.key)}" data-depth="${depth}">`
            + caretHtml
            + `<span class="wi-name">${esc(node.label)}</span>`
            + `<span class="wi-count">${node.n}</span>`
            + `<span class="wi-check" aria-hidden="true">${checkIconHtml(ckKey, isChosen)}</span>`
            + `</div>`;
          if(hasChildren && nodeOpen){
            out += renderStructNodes(node.children, depth + 1);
          }
        }
        return out;
      };
      body = renderStructNodes(structRoots, 0);
    } else {
      body = workFolders(g.kind).map(fo => {
        const on = workTree.active[g.kind] === fo.id;
        // 收藏夹点击即跳右侧对应收藏 tab 页，左侧不再展开详细 URL 条目；
        // 书签夹保持展开域名列表，以便点击筛选与右键修改/删除。
        const isOpen = (g.kind === 'fav') ? false : isWorkFolderOpen(g.kind, fo);
        gSig.push([fo.id, isOpen]);
        gFolderState.set(fo.id, { name: fo.name, active: on });
        // 书签图标表示「这个夹自己展开没有」，不再表示「是不是当前夹」：
        // 当前夹只代表筛选归属，与夹里的条目露不露出来是两件事。
        const icon = g.kind === 'fav' ? WORK_FAV_ICON : (isOpen ? WORK_BM_ICON_OPEN : WORK_BM_ICON_CLOSED);
        const leaves = (g.kind !== 'fav' && isOpen) ? fo.items.map((it, i) => {
          const label = it.domain || '';
          const sel = (g.kind === 'bm') ? isWorkBmSelected(fo.id, label) : false;
          const ckKey = 'l\0' + fo.id + '\0' + label;
          gSig.push([i, label]);
          gLeafState.set(fo.id + '\0' + i, { active: sel, ckKey: ckKey });
          return `<div class="work-leaf ${sel?'active':''}" data-wleaf="${esc(fo.id)}" data-wkind="${esc(g.kind)}" data-widx="${i}"><span class="wi-name">${esc(label)}</span><span class="wi-check" aria-hidden="true">${checkIconHtml(ckKey, sel)}</span></div>`;
        }).join('') : '';
        // 文件夹行 + 子条目包一层：激活时整枝一起右偏，且**不加蓝底**
        return `<div class="work-fbox ${on?'active':''}" data-wfbox="${esc(fo.id)}" data-wkind="${esc(g.kind)}" data-wopen="${isOpen ? '1' : '0'}">`
          + `<div class="work-folder" data-wfolder="${esc(fo.id)}" data-wkind="${esc(g.kind)}">${icon}<span class="wf-name">${esc(fo.name)}</span></div>${leaves}`
          + `</div>`;
      }).join('');
    }
    // 展开但内容为空 → **连容器都不渲染**，否则空的 .work-items 会留出一小段空列表
    const box = body
      ? `<div class="work-items" data-witems="${esc(g.key)}"${open?'':' hidden'}>${body}</div>`
      : '';
    const gInnerHtml = `<div class="work-group-head" data-wtoggle="${esc(g.key)}"><span class="caret ${open?'open':''}">›</span><span>${esc(g.label)}</span></div>` + box;
    structSig.push(gSig);
    groupPlans.push({ g, open, gSigText: JSON.stringify(gSig), gInnerHtml, gItemState, gFolderState, gLeafState });
  });
  const sigText = JSON.stringify(structSig);
  const existingGroups = Array.from(root.children).filter(el => el.classList && el.classList.contains('work-group'));
  const groupsAligned = existingGroups.length === groupPlans.length
    && existingGroups.every((el, idx) => el.dataset.wg === groupPlans[idx].g.key);
  if(groupsAligned){
    const existingTotal = root.querySelectorAll('.work-item:not(.wb-ghost)').length;
    const _canWbAnim = _wp && !_wp.hidden && _sameTab && !window.__qingLangSwitching && !isMotionReduced() && existingTotal <= 40;
    const toggleAria = QI18N.t('wt.toggle_expand_aria');
    for(let gi = 0; gi < groupPlans.length; gi++){
      const plan = groupPlans[gi];
      const gEl = existingGroups[gi];
      let patched = false;
      if(gEl.__wbGroupSig === plan.gSigText){
        if(plan.g.kind === 'facet' || plan.g.kind === 'struct'){
          const items = gEl.querySelectorAll('.work-item:not(.wb-ghost)');
          if(items.length === plan.gItemState.size){
            let ok = true;
            for(let i = 0; i < items.length; i++){
              if(!plan.gItemState.has(items[i].dataset.wvalue)){ ok = false; break; }
            }
            if(ok){
              for(let i = 0; i < items.length; i++){
                const el = items[i], st = plan.gItemState.get(el.dataset.wvalue);
                const c = el.querySelector('.wi-count'), n = String(st.n);
                if(c && c.textContent !== n) c.textContent = n;
                if(st.shown !== null){
                  const nm = el.querySelector('.wi-name');
                  if(nm && nm.textContent !== st.shown) nm.textContent = st.shown;
                  const curTip = el.getAttribute('data-wfull') || '';
                  if(curTip !== st.fullTip){
                    if(st.fullTip) el.setAttribute('data-wfull', st.fullTip);
                    else el.removeAttribute('data-wfull');
                  }
                }
                const wasActive = el.classList.contains('active');
                if(wasActive !== st.active){
                  el.classList.toggle('active', st.active);
                  const ck = el.querySelector('.wi-check');
                  if(ck) ck.innerHTML = checkIconHtml(st.ckKey, st.active);
                }
              }
              if(plan.g.kind === 'struct'){
                gEl.querySelectorAll('.ws-caret[data-wstoggle]').forEach(cEl => {
                  if(cEl.getAttribute('aria-label') !== toggleAria) cEl.setAttribute('aria-label', toggleAria);
                });
              }
              patched = true;
            }
          }
        } else {
          const folders = gEl.querySelectorAll('.work-folder[data-wfolder]');
          const leaves = gEl.querySelectorAll('.work-leaf:not(.wb-ghost)');
          if(folders.length === plan.gFolderState.size && leaves.length === plan.gLeafState.size){
            let ok = true;
            for(let i = 0; i < folders.length; i++){
              if(!plan.gFolderState.has(folders[i].dataset.wfolder)){ ok = false; break; }
            }
            if(ok){
              for(let i = 0; i < leaves.length; i++){
                const lk = leaves[i].dataset.wleaf + '\0' + leaves[i].dataset.widx;
                if(!plan.gLeafState.has(lk)){ ok = false; break; }
              }
            }
            if(ok){
              for(let i = 0; i < folders.length; i++){
                const fEl = folders[i], fst = plan.gFolderState.get(fEl.dataset.wfolder);
                const sp = fEl.querySelector('.wf-name');
                if(sp && fst.name != null && sp.textContent !== fst.name) sp.textContent = fst.name;
                const fbox = fEl.parentElement;
                if(fbox && fbox.classList && fbox.classList.contains('work-fbox')) fbox.classList.toggle('active', !!fst.active);
              }
              for(let i = 0; i < leaves.length; i++){
                const lEl = leaves[i], lst = plan.gLeafState.get(lEl.dataset.wleaf + '\0' + lEl.dataset.widx);
                const wasActive = lEl.classList.contains('active');
                if(wasActive !== lst.active){
                  lEl.classList.toggle('active', lst.active);
                  const ck = lEl.querySelector('.wi-check');
                  if(ck) ck.innerHTML = checkIconHtml(lst.ckKey, lst.active);
                }
              }
              patched = true;
            }
          }
        }
        if(patched){
          const headSp = gEl.querySelector('.work-group-head > span:last-child');
          if(headSp && headSp.textContent !== plan.g.label) headSp.textContent = plan.g.label;
          continue;
        }
      }
      // 仅重建结构确实变化的单个分组，兄弟分组保留 DOM 与选中对勾零闪烁。
      let prevOpen = false, prevList = null;
      if(_canWbAnim){
        const oldBox = gEl.querySelector('.work-items');
        prevOpen = !!(oldBox && !oldBox.hidden);
        prevList = [];
        if(oldBox && !oldBox.hidden){
          oldBox.querySelectorAll('.work-item:not(.wb-ghost), .work-leaf:not(.wb-ghost)').forEach(it => {
            const k = it.classList.contains('work-item')
              ? ('i\0' + it.dataset.wvalue)
              : ('l\0' + it.dataset.wleaf + '\0' + (it.textContent || ''));
            prevList.push({ key: k, node: it });
          });
        }
      }
      gEl.innerHTML = plan.gInnerHtml;
      gEl.__wbGroupSig = plan.gSigText;
      if(_canWbAnim && prevList){
        const box = gEl.querySelector('.work-items');
        const nowOpen = !!(box && !box.hidden);
        if(nowOpen){
          if(!prevOpen){
            box.classList.add('wb-anim-open');
          } else {
            const prevMap = new Set(prevList.map(x => x.key));
            const curItems = Array.from(box.querySelectorAll('.work-item, .work-leaf'));
            const curEntries = curItems.map(it => ({
              el: it,
              key: it.classList.contains('work-item') ? ('i\0' + it.dataset.wvalue) : ('l\0' + it.dataset.wleaf + '\0' + (it.textContent || ''))
            }));
            const curMap = new Map(curEntries.map(x => [x.key, x.el]));
            const added = curEntries.filter(x => !prevMap.has(x.key));
            if(added.length && added.length <= 12){
              added.forEach(x => {
                x.el.classList.add('wb-enter');
                const done = () => x.el.classList.remove('wb-enter');
                x.el.addEventListener('animationend', done, { once: true });
                setTimeout(done, 280);
              });
            }
            const removed = prevList.filter(x => !curMap.has(x.key));
            if(removed.length && removed.length <= 8){
              removed.forEach(x => {
                const cl = x.node.cloneNode(true);
                ['data-wgroup','data-wvalue','data-wleaf','data-wkind','data-widx'].forEach(a => cl.removeAttribute(a));
                cl.classList.add('wb-ghost');
                const idx = prevList.indexOf(x);
                let anchor = null;
                for(let j = idx + 1; j < prevList.length; j++){
                  if(curMap.has(prevList[j].key)){ anchor = curMap.get(prevList[j].key); break; }
                }
                if(anchor) anchor.before(cl); else box.appendChild(cl);
                cl.classList.add('wb-leave');
                const rm = () => cl.remove();
                cl.addEventListener('animationend', rm, { once: true });
                setTimeout(rm, 240);
              });
            }
          }
        }
      }
      bindWorkGroupEvents(gEl);
    }
    root.__wbSig = sigText;
    root.__wbTab = state.listTab;
    root.__wbChecked = _curChecked;
    root.scrollTop = keepScroll;
    return;
  }
  root.innerHTML = groupPlans.map(p => `<div class="work-group" data-wg="${esc(p.g.key)}">${p.gInnerHtml}</div>`).join('');
  Array.from(root.children).forEach((gEl, idx) => {
    if(groupPlans[idx]) gEl.__wbGroupSig = groupPlans[idx].gSigText;
  });
  root.__wbSig = sigText;
  root.__wbTab = state.listTab;
  root.__wbChecked = _curChecked;
  root.scrollTop = keepScroll;         // 还原滚动位置（内容变短时浏览器会自行 clamp）
  // 图标加载成功/失败已由 appIconSlotHTML 内联 onload/onerror 处理，统一回落通用占位图标。
  bindWorkGroupEvents(root);
}
// buildWorkRules 把「工作台点选态」翻译成筛选规则（纯函数，不碰 DOM / 不重绘）。
// 抽出来是为了两处共用：applyWorkbenchFilter（用户点选）与 searchRestore（切 tab 回填）。
function buildWorkRules(){
  const rules = [];
  const WORK_FIELD = { '设备':'device', '应用程序':'appName', '域名':'domain', '结构':'struct', '来源':'origin' }; // i18n-ignore: internal group keys
  // enabled 必须显式给 true —— passFilter 只看 findRuleActive，而后者要求 r.enabled，
  // 漏掉这一项会让工作台点选完全不起作用。
  // 同组多值 → value 传数组；matchFindRule 对数组按「或」处理（任一值命中即命中）
  Object.entries(workSelection).forEach(([k,v])=>{
    const arr = (Array.isArray(v) ? v : [v]).filter(Boolean);
    if(arr.length){
      rules.push({
        enabled: true,
        field: WORK_FIELD[k] || 'keyword',
        op: k === '结构' ? 'structPrefix' : 'contains', // i18n-ignore: internal group key
        value: arr,
        cs: false,
      });
    }
  });
  pruneWorkBmSelection();
  if(workLeaf.length){
    const bmDomains = [];
    const bmSeen = new Set();
    workLeaf.forEach(x => {
      if(x && x.domain && !bmSeen.has(x.domain)){
        bmSeen.add(x.domain);
        bmDomains.push(x.domain);
      }
    });
    if(bmDomains.length){
      // 使用独立字段键 bmDomain，确保书签多选（组内或）与下方「域名」分组形成跨组「与」联动。
      rules.push({ enabled:true, field:'bmDomain', op:'contains', value: bmDomains, cs:false });
    }
  }
  return rules;
}
function applyWorkbenchFilter(){
  state.workRules = buildWorkRules();   // 独立存放：不动用户正在用的 Ctrl+F 条件（state.findRules）
  renderList(); renderChips();
}
// （#6）：当前列表被删空 ⇒ 重置临时筛选（工作台点选 / Ctrl+F / 快捷筛选）。
// 用户定板：工作台右键「固定」的条目属于固定筛选项，**不重置**（保留选中值）。
// 当前 tab 的快照同步成重置后的状态 —— 否则切走再切回会把旧条件复活。
function maybeResetFiltersForEmptyList(){
  // （复核 G1）：批次明细还没拉回来时，「空」只是没加载，不能当成「被删空」去清筛选。
  try{
    if(typeof isBatchTab === 'function' && isBatchTab()){
      const _b = (typeof activeBatch === 'function') ? activeBatch() : null;
      if(_b && !isFavTabId(_b.id) && !Array.isArray(_b.flows)) return false;
    }
  }catch(e){}
  let total = 0;
  try{ total = (activeFlows() || []).length; }catch(e){ total = (state.flows || []).length; }
  if(total !== 0) return false;
  let changed = false;
  const keep = {};
  Object.keys(workSelection || {}).forEach((k) => {
    const arr = Array.isArray(workSelection[k]) ? workSelection[k] : [workSelection[k]];
    const vals = arr.filter(Boolean);
    const kept = vals.filter((v) => workIsPinned(k, v));
    if(kept.length !== vals.length) changed = true;
    if(kept.length) keep[k] = kept;
  });
  if(Array.isArray(workLeaf) && workLeaf.length){ workLeaf = []; changed = true; }
  workSelection = keep;
  // （需求③）：Ctrl+F 搜索行**原样保留**（条件 / 「或」开关 / 展开态都不动）——
  // 以前这里把 findRules 清空却不清 findRowsOpen ⇒ #findRows 只剩 padding + 背景（空白占位条），
  // 且 Ctrl+F 见「已打开」就不重建它 ⇒ 搜索框再也唤不出来（只能从工作台关一次再开）。
  const qf = state.qf || {};
  if((qf.proto && qf.proto.size) || (qf.mime && qf.mime.size) || (qf.status && qf.status.size)) changed = true;
  state.qf = { proto: new Set(), mime: new Set(), status: new Set() };
  // （需求③）：命中集合也不能清 —— 条件保留了却把 srvFind 置 null 的话，
  // 带「请求头/正文」的条件会让新流量既过不了本地判定（Summary 无头/体）也不会被增量补搜，
  // 列表会一直空（比空白搜索条更糟）。改为下面按有无生效条件重搜一次。
  // ⚠ 顺带修掉一个隐患：srvFind 被置 null 后，runSrvFind 里 `sf.pending = true` 会抛 TypeError。
  // ：activeSavedFilterId 已废弃（chip 高亮改为实时推导）
  state.workRules = buildWorkRules();
  if(typeof saveSearchForTab === 'function') saveSearchForTab(state.listTab);
  if(typeof renderChips === 'function') renderChips();
  if(typeof renderFindRows === 'function') renderFindRows();
  // 有生效的服务端条件 ⇒ 重搜一次（空库→空命中集合；随后新流量由 srvRescanCollect 增量补判上屏）
  if(typeof scheduleSrvFind === 'function') scheduleSrvFind();
  if(typeof renderWorkbench === 'function') renderWorkbench();
  return true;
}
