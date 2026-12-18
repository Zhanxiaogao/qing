/* ===== 脚本功能页（主窗口菜单 + /script + /scriptedit + /scripttpl）===== */
/* ============================================================
   脚本功能（/script 列表、/scriptedit 编辑器、/scripttpl 模板）
   + 主窗口顶栏「脚本」图标右键菜单
 Python 脚本规则管理与编辑界面
   ============================================================ */
(function(){
  'use strict';
  var P = location.pathname.replace(/\/+$/, '');
  var IS_LIST = P === '/script';
  var IS_EDIT = P === '/scriptedit';
  var IS_TPL  = P === '/scripttpl';

  var API = {
    inter: CORE + '/api/interceptors',
    file:  CORE + '/api/script/file',
    env:   CORE + '/api/script/env',
    tpl:   CORE + '/api/script/tpl'
  };
  var TPL_KEY = 'qing.script.tpl.insert';
  var EDIT_KEY = 'qing.script.edit';
  var BUMP_KEY = 'qing.script.bump';

  function qesc(s){
    return String(s == null ? '' : s).replace(/[&<>"]/g, function(c){
      return { '&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;' }[c];
    });
  }
  function qid(){ return 's' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6); }
  function qtoast(msg){ try{ if(typeof toast === 'function') return toast(msg); }catch(e){} }
  function bump(){ try{ localStorage.setItem(BUMP_KEY, String(Date.now())); }catch(e){} }

  function reqJSON(url, opt){
    return fetch(url, opt).then(function(r){
      if(!r.ok){ return r.text().then(function(t){ throw new Error(t || ('HTTP ' + r.status)); }); }
      return r.json();
    });
  }
  function getInter(){ return reqJSON(API.inter); }
  function putInter(patch){
    return reqJSON(API.inter, { method:'PUT', headers:{'Content-Type':'application/json'}, body: JSON.stringify(patch) });
  }
  function getFile(name){ return reqJSON(API.file + '?name=' + encodeURIComponent(name)); }
  function saveFile(name, content){
    return reqJSON(API.file, { method:'PUT', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ name: name, content: content }) });
  }
  function getEnv(){ return reqJSON(API.env); }
  function saveEnv(py, nd){
    return reqJSON(API.env, { method:'PUT', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ python: py, node: nd }) });
  }
  function getTpl(){ return reqJSON(API.tpl); }
  function saveTpl(items){
    return reqJSON(API.tpl, { method:'PUT', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ items: items }) });
  }

  /* ---------- 主题 ---------- */
  // 三个脚本窗口都是**独立页面**：主界面那套 bindTheme/init 不会跑到，
  // 不主动同步的话 <html> 没有 data-theme ⇒ 用 :root 的深色默认值（浅色模式下列表仍是黑的）。
  // 先读 localStorage（同步、不闪），再用 /api/theme 校准（跨窗口改主题时以内核为准）。
  function syncTheme(){
    try{
      var t = localStorage.getItem(THEME_KEY);
      if(t && typeof applyTheme === 'function') applyTheme(t, false);
    }catch(e){}
    try{
      // 以内核的有效值为准（system 模式下前端 matchMedia 不等于 Windows 应用外观）
      if(typeof syncThemeFromKernel === 'function') syncThemeFromKernel();
      if(typeof initSurface === 'function') initSurface();
    }catch(e){}
  }

  // （#5）：顶栏「添加规则」的跨窗口意图。
  // 值带时间戳：>5s 视为陈旧（例如上次写完后窗口没打开），直接丢弃，避免下次开窗误建一条。
  function consumeAddIntent(){
    try{
      var v = localStorage.getItem('qing.script.add');
      if(!v) return false;
      localStorage.removeItem('qing.script.add');
      if(v === '1') return true;                 // 旧格式（无时间戳）
      var at = Number(v) || 0;
      if(!at || Date.now() - at > 5000) return false;
      return true;
    }catch(e){ return false; }
  }

  /* ============================================================
     列表页
     ============================================================ */
  var L = {
    cfg: { scriptEnabled:false, scriptFolders:[] },
    rules: [],
    sel: {},
    focus: null,
    q: '',
    searchOpen: false,
    renaming: null,
    open: {}
  };

  function scriptRules(){ return L.rules.filter(function(r){ return r.kind === 'script'; }); }
  function findRule(id){ for(var i=0;i<L.rules.length;i++) if(L.rules[i].id === id) return L.rules[i]; return null; }
  function folders(){ return L.cfg.scriptFolders || (L.cfg.scriptFolders = []); }
  function visibleRules(){
    var q = L.q.trim().toLowerCase();
    var rs = scriptRules();
    if(!q) return rs;
    return rs.filter(function(r){
      return String(r.name || '').toLowerCase().indexOf(q) >= 0 ||
             String(r.url || r.filter || '').toLowerCase().indexOf(q) >= 0;
    });
  }
  function rowsModel(){
    var out = [], vis = visibleRules(), fs = folders();
    fs.forEach(function(f){
      var kids = vis.filter(function(r){ return (r.folder || '') === f; });
      var all = scriptRules().filter(function(r){ return (r.folder || '') === f; });
      out.push({ folder:f, kids:kids, total:all.length });
      if(L.open[f]) kids.forEach(function(r){ out.push({ rule:r, child:true }); });
    });
    vis.filter(function(r){ return !r.folder || fs.indexOf(r.folder) < 0; })
       .forEach(function(r){ out.push({ rule:r, child:false }); });
    return out;
  }
  function selCount(){ return Object.keys(L.sel).filter(function(k){ return L.sel[k]; }).length; }

  function mountList(){
    document.body.classList.add('scriptwin');
    document.title = '脚本列表 — qing';
    syncTheme();
    var root = document.createElement('div');
    root.id = 'qsRoot';
    root.innerHTML =
      '<div class="qs-toolbar">' +
        '<label class="qs-master"><input type="checkbox" class="qs-chk" id="qsMaster">启用脚本</label>' +
        '<span class="qs-sp"></span>' +
        '<div class="qs-search" id="qsSearch">' +
          '<button class="qs-tool" id="qsSearchBtn" title="搜索">' +
            qSvg('ui_search', 'qs-ico') +
          '</button>' +
          '<input data-qsearch id="qsSearchInput" placeholder="搜索" autocomplete="off">' +
        '</div>' +
      '</div>' +
      '<div class="qs-body" id="qsBody"></div>' +
      '<div class="qlist-foot qs-foot">' +
        '<button class="qs-btn" id="qsNew">新建</button>' +
        '<button class="qs-btn" id="qsNewFolder">新建文件夹</button>' +
        '<span class="qs-sp"></span>' +
        '<button class="qs-btn" id="qsImport">导入</button>' +
        '<input type="file" id="qsImportFile" accept=".config,.json" hidden>' +
      '</div>';
    document.body.appendChild(root);
    document.body.appendChild(menuEl('qsRowMenu'));
    document.body.appendChild(maskEl());
    bindList();
    reloadList();
    var _mountedAt = Date.now();
    // 顶栏菜单「添加规则」：意图由主窗口**先写**再开窗（见 mountTopMenu），这里消费。
    if(consumeAddIntent()) setTimeout(function(){ createRule(''); }, 500);
    setInterval(function(){
      if(document.hidden || window.__qingWinHidden) return;
      reloadList();
    }, 5000);
    window.addEventListener('qing:win-vis', function(e){
      if(!e || !e.detail || e.detail.visible !== false) reloadList();
    });
    window.addEventListener('focus', function(){
      // 窗口已经开着时（openScriptList 只是 focus）由这里接管；刚挂载的前 1.5s 交给上面的 setTimeout。
      if(Date.now() - _mountedAt > 1500 && consumeAddIntent()) createRule('');
      reloadList();
    });
    if(typeof window.subscribeConfigChanges === 'function'){
      var lastScriptTipAt = 0;
      window.subscribeConfigChanges(['script'], function(){
        if(L.renaming){
          // 正在行内重命名时不重建表格，避免冲掉当前输入焦点
          L.pendingReload = true;
          var now = Date.now();
          if(now - lastScriptTipAt > 3000){
            lastScriptTipAt = now;
            qtoast('脚本列表已在其他位置更新，完成重命名后将刷新');
          }
          return;
        }
        reloadList();
      });
    }
    try{ if(typeof hideBootMask === 'function') hideBootMask(); }catch(e){}
  }

  function menuEl(id){
    var d = document.createElement('div');
    d.className = 'qsmenu';
    d.id = id;
    return d;
  }
  function maskEl(){
    var d = document.createElement('div');
    d.id = 'qsMask';
    d.innerHTML = '<div class="box"><h3 id="qsMaskTitle"></h3><div class="bd">' +
      '<label id="qsMaskLabel" class="qs-mask-lbl"></label>' +
      '<input id="qsMaskInput" autocomplete="off"></div>' +
      '<div class="ft"><button class="qs-btn" id="qsMaskCancel">取消</button>' +
      '<button class="qs-btn pri" id="qsMaskOk">完成</button></div></div>';
    return d;
  }

  function ensureScriptTable(body){
    var table = body.querySelector('table[data-qlist="qsRows"]');
    if(!table){
      body.innerHTML = '<table class="qs-table qlist-table" data-qlist="qsRows">' +
        '<thead><tr><th>名称</th><th>匹配条件</th><th></th></tr></thead><tbody></tbody></table>' +
        '<div class="qlist-empty" role="status"></div><div class="qlist-empty qr-err" role="status"></div>';
      table = body.querySelector('table[data-qlist="qsRows"]');
      qlistAttach('qsRows');
    }
    return table;
  }
  function reloadList(){
    return getInter().then(function(j){
      L.cfg = j.config || {};
      if(!Array.isArray(L.cfg.scriptFolders)) L.cfg.scriptFolders = [];
      L.rules = j.rules || [];
      L.loaded = true;
      renderList();
    }).catch(function(e){
      var b = document.getElementById('qsBody');
      if(b){
        ensureScriptTable(b);
        var error = b.querySelector('.qlist-empty.qr-err');
        var message = '拦截器配置读取失败：' + e.message;
        if(error.textContent !== message) error.textContent = message;
        error.classList.add('show');
      }
    });
  }

  function renderList(){
    var master = document.getElementById('qsMaster');
    if(master) master.checked = !!L.cfg.scriptEnabled;
    var body = document.getElementById('qsBody');
    if(!body) return;
    var rows = rowsModel();
    var table = ensureScriptTable(body), html = '';
    rows.forEach(function(it, i){
      var zebra = i % 2 ? 'even' : 'odd';
      if(it.folder !== undefined){
        var on = it.kids.filter(function(r){ return L.sel[r.id]; }).length;
        var allOn = it.total > 0 && it.kids.length > 0 && on === it.kids.length;
        html += '<tr class="qs-row folder ' + zebra + '" data-folder="' + qesc(it.folder) + '">' +
          '<td class="nm"><input type="checkbox" class="qs-chk" data-fsel="' + qesc(it.folder) + '"' +
            (allOn ? ' checked' : '') + '>' +
            qSvg('ic_action_folder_collapse', 'qs-ico') +
            '<span class="t">' + qesc(it.folder) + '</span>' +
            '<span class="qs-cnt">' + it.kids.filter(function(r){ return r.enabled !== false; }).length + '/' + it.total + '</span>' +
          '</td><td></td><td></td></tr>';
        return;
      }
      var r = it.rule, sel = !!L.sel[r.id];
      var cls = 'qs-row ' + zebra + (r.enabled === false ? ' off' : '') + (L.focus === r.id ? ' focus' : '');
      var cond = r.url || r.filter || '';
      var condHtml = cond ? qesc(cond) : '<span class="u-fg3">未配置匹配</span>';
      html += '<tr class="' + cls + '" data-id="' + qesc(r.id) + '">' +
        '<td class="nm' + (it.child ? ' child' : '') + '">' +
          '<input type="checkbox" class="qs-chk" data-sel="' + qesc(r.id) + '"' + (sel ? ' checked' : '') + '>' +
          (L.renaming === r.id
            ? '<input class="qs-rename" data-rename="' + qesc(r.id) + '" value="' + qesc(r.name || '') + '">'
            : '<span class="t">' + qesc(r.name || '未命名') + '</span>') +
        '</td><td>' + condHtml + '</td><td></td></tr>';
    });
    table.tBodies[0].innerHTML = html;
    var empty = body.querySelector('.qlist-empty:not(.qr-err)'), error = body.querySelector('.qlist-empty.qr-err');
    var emptyText = rows.length ? '' : (L.q ? '未找到匹配的脚本' : '暂无脚本');
    if(empty.textContent !== emptyText) empty.textContent = emptyText;
    empty.classList.toggle('show', !rows.length);
    error.classList.remove('show');
    var fs = body.querySelectorAll('[data-fsel]');
    Array.prototype.forEach.call(fs, function(cb){
      var f = cb.getAttribute('data-fsel');
      var kids = visibleRules().filter(function(r){ return (r.folder || '') === f; });
      var on = kids.filter(function(r){ return L.sel[r.id]; }).length;
      if(on > 0 && on < kids.length) cb.indeterminate = true;
    });
    var rn = body.querySelector('input[data-rename]');
    if(rn){
      rn.focus(); rn.setSelectionRange(rn.value.length, rn.value.length);
      rn.onblur = function(){ commitRename(rn); };
      rn.onkeydown = function(e){
        if(e.key === 'Enter') commitRename(rn);
        if(e.key === 'Escape'){
          L.renaming = null;
          if(L.pendingReload){ L.pendingReload = false; reloadList(); }
          else renderList();
        }
      };
    }
  }

  function commitRename(input){
    var id = input.getAttribute('data-rename');
    var r = findRule(id);
    var v = input.value.trim() || '未命名';
    L.renaming = null;
    if(!r || r.name === v){
      if(L.pendingReload){ L.pendingReload = false; reloadList(); }
      else renderList();
      return;
    }
    r.name = v;
    L.pendingReload = false;
    persistRules('已重命名');
  }

  function persistRules(msg){
    return putInter({ rules: L.rules }).then(function(j){
      if(j && j.rules) L.rules = j.rules;
      renderList(); bump();
      if(msg) qtoast(msg);
    }).catch(function(e){
      qtoast('保存失败：' + e.message);
      reloadList();
    });
  }

  function setMaster(on){
    L.cfg.scriptEnabled = !!on;
    putInter({ config: { scriptEnabled: !!on } }).then(function(j){
      if(j && j.config) L.cfg = j.config;
      renderList(); bump();
      qtoast(on ? '脚本已启用' : '脚本已禁用');
    }).catch(function(e){ qtoast('切换失败：' + e.message); });
  }

  function toggleEnabled(ids){
    var list = scriptRules().filter(function(r){ return ids.indexOf(r.id) >= 0; });
    if(!list.length) return;
    var want = !list.every(function(r){ return r.enabled !== false; });
    // （#5）：空匹配的草稿不能启用 —— 后端会 400，这里先给可读的提示。
    if(want){
      var noMatch = list.filter(function(r){ return !String(r.url || r.filter || '').trim(); });
      if(noMatch.length){
        qtoast(noMatch.length === 1 ? '请先在编辑器中填写匹配 URL，再启用'
                                    : ('有 ' + noMatch.length + ' 条未配置匹配，请先填写 URL'));
        return;
      }
    }
    list.forEach(function(r){ r.enabled = want; });
    persistRules(want ? ('已启用 ' + list.length + ' 条') : ('已停用 ' + list.length + ' 条'));
  }

  function targetIds(ctxId){
    if(ctxId && !L.sel[ctxId]) return [ctxId];
    var ids = Object.keys(L.sel).filter(function(k){ return L.sel[k]; });
    if(ids.length) return ids;
    return ctxId ? [ctxId] : [];
  }

  function createRule(folder){
    // 规则还没载入就建 = 会用「只有这一条」的数组覆盖别人的全部规则，必须先等首次载入。
    if(!L.loaded){
      reloadList().then(function(){ if(L.loaded) createRule(folder); });
      return;
    }
    var id = qid();
    var base = id;
    // （#5）：先落盘一条**停用草稿**（url/filter 为空）。
    // 后端只对「未启用 + 空匹配」放行；启用前必须在编辑器里填好 URL。
    // 这样既不预填假地址，也能让独立窗口里的编辑器从服务端读到这条规则。
    var r = {
      id: id, kind: 'script', enabled: false, name: '未命名',
      method: 'ANY', url: '', filter: '', script: 'scripts/' + base + '.py',
      runtime: 'python', phase: 'both', folder: folder || ''
    };
    L.rules.unshift(r);
    L.sel = {}; L.sel[id] = true; L.focus = id;
    var code = defaultCode('python');
    // 先落盘脚本文件，再存规则，最后打开编辑器 —— 顺序反了的话编辑器会读到空文件。
    saveFile(base + '.py', code)
      .then(function(){ return putInter({ rules: L.rules }); })
      .then(function(j){
        if(j && j.rules) L.rules = j.rules;
        renderList(); bump(); openEditor(id);
      })
      .catch(function(e){
        // 失败就把本地草稿撤掉，避免列表里留一条「假装存在」的规则
        L.rules = L.rules.filter(function(x){ return x.id !== id; });
        renderList(); reloadList();
        qtoast('新建失败：' + e.message);
      });
  }

  function defaultCode(lang){
    if(lang === 'node'){
      return [
        '// Node 脚本：从 stdin 读一行 JSON，向 stdout 打一行 JSON 表示要改什么',
        "const readline = require('readline');",
        'const rl = readline.createInterface({ input: process.stdin });',
        "rl.on('line', (line) => {",
        '  const job = JSON.parse(line);',
        '  const req = job.request || {};',
        "  req.headers = Object.assign({}, req.headers, { 'x-qing-script': '1' });",
        '  process.stdout.write(JSON.stringify({ request: req }));',
        '});',
        ''
      ].join('\n');
    }
    return [
      '# 从 stdin 读一行 JSON，向 stdout 打一行 JSON 表示要改什么（不打印 = 不改）',
      'import json, sys',
      '',
      'def main():',
      '    job = json.loads(sys.stdin.readline())',
      '    req = job.get("request") or {}',
      '    # 例：加一个请求头',
      '    req.setdefault("headers", {})["x-qing-script"] = "1"',
      '    json.dump({"request": req}, sys.stdout)',
      '',
      'main()',
      ''
    ].join('\n');
  }

  function deleteRules(ids, folder){
    if(folder){
      var kids = scriptRules().filter(function(r){ return (r.folder || '') === folder; });
      askConfirm('确定删除文件夹「' + folder + '」及其下的 ' + kids.length + ' 条脚本？删除后无法恢复。', function(){
        var set = {};
        kids.forEach(function(r){ set[r.id] = true; });
        L.rules = L.rules.filter(function(r){ return !set[r.id]; });
        var fs = folders();
        var idx = fs.indexOf(folder);
        if(idx >= 0) fs.splice(idx, 1);
        L.sel = {}; L.focus = null;
        putInter({ config: { scriptFolders: fs }, rules: L.rules }).then(function(j){
          if(j && j.config) L.cfg = j.config;
          if(j && j.rules) L.rules = j.rules;
          renderList(); bump(); qtoast('已删除文件夹「' + folder + '」');
        }).catch(function(e){ qtoast('删除失败：' + e.message); });
      });
      return;
    }
    askConfirm('确定删除选中的 ' + ids.length + ' 条脚本规则？删除后无法恢复。', function(){
      L.rules = L.rules.filter(function(r){ return ids.indexOf(r.id) < 0; });
      L.sel = {}; L.focus = null;
      persistRules('已删除 ' + ids.length + ' 条');
    });
  }

  function duplicateRule(id){
    var r = findRule(id);
    if(!r) return;
    var c = JSON.parse(JSON.stringify(r));
    c.id = qid();
    c.name = (r.name || '未命名') + ' 副本';
    c.script = 'scripts/' + c.id + (r.runtime === 'node' ? '.js' : '.py');
    var idx = L.rules.indexOf(r);
    L.rules.splice(idx + 1, 0, c);
    persistRules('已复制副本');
  }

  function moveRules(ids, dir){
    var sorted = ids.map(function(id){ return L.rules.indexOf(findRule(id)); })
      .filter(function(i){ return i >= 0; })
      .sort(function(a,b){ return dir < 0 ? a - b : b - a; });
    sorted.forEach(function(i){
      var j = i + dir;
      if(j < 0 || j >= L.rules.length) return;
      var t = L.rules[i]; L.rules[i] = L.rules[j]; L.rules[j] = t;
    });
    persistRules('');
  }

  function moveTo(ids, folder){
    ids.forEach(function(id){ var r = findRule(id); if(r) r.folder = folder || ''; });
    persistRules(folder ? ('已移动到「' + folder + '」') : '已移出文件夹');
  }

  function openEditor(id){
    try{ localStorage.setItem(EDIT_KEY, id); }catch(e){}
    if(window.openScriptEditWindow) { if(window.openScriptEditWindow()) return; }
    qtoast('仅桌面版支持打开脚本编辑器');
  }

  /* ---------- 菜单 ---------- */
  function closeMenus(){ var m = document.getElementById('qsRowMenu'); if(m) m.classList.remove('on'); qsMoveSubHide(); }

  function placeMenu(m, x, y){
    if(window.QUI && QUI.placeMenu){ QUI.placeMenu(m, x, y, 8); return; }
    m.style.left = '0px'; m.style.top = '0px';
    var r = m.getBoundingClientRect();
    m.style.left = Math.max(8, Math.min(x, innerWidth - r.width - 8)) + 'px';
    m.style.top = Math.max(8, Math.min(y, innerHeight - r.height - 8)) + 'px';
  }

  function menuHTML(items){
    return items.map(function(it){
      if(it.sep) return '<div class="sep"></div>';
      return '<div class="mi' + (it.dis ? ' dis' : '') + '" data-a="' + it.act + '">' +
        '<span>' + qesc(it.label) + '</span>' + (it.sub ? '<span class="tail"><span class="chev">›</span></span>' : '<span class="sc">' + qesc(it.sc || '') + '</span>') + '</div>';
    }).join('');
  }

  function openRowMenu(x, y, ctx){
    var ids = targetIds(ctx && ctx.id);
    var list = scriptRules().filter(function(r){ return ids.indexOf(r.id) >= 0; });
    var allOn = list.length > 0 && list.every(function(r){ return r.enabled !== false; });
    var isFolder = !!(ctx && ctx.folder);
    var idxs = list.map(function(r){ return L.rules.indexOf(r); }).filter(function(i){ return i >= 0; });
    var canUp = idxs.length > 0 && Math.min.apply(null, idxs) > 0;
    var canDown = idxs.length > 0 && Math.max.apply(null, idxs) < L.rules.length - 1;
    var items = [
      { act:'new', label:'新建', sc:'Ctrl+N' },
      { act:'newfolder', label:'新建文件夹', sc:'Ctrl+Shift+N', dis:!isFolder },
      { act:'dup', label:'复制新建', sc:'Ctrl+D', dis:isFolder || ids.length !== 1 },
      { sep:1 },
      { act:'toggle', label: allOn ? '禁用' : '启用', sc:'Space', dis:isFolder },
      { sep:1 },
      { act:'edit', label:'编辑', sc:'Ctrl+Enter', dis:isFolder || ids.length !== 1 },
      { act:'rename', label:'重命名', sc:'Ctrl+R', dis:isFolder || ids.length !== 1 },
      { act:'del', label:'删除', sc:'Delete' },
      { sep:1 },
      { act:'up', label:'上移', sc:'Ctrl+↑', dis:isFolder ? false : !canUp },
      { act:'down', label:'下移', sc:'Ctrl+↓', dis:isFolder ? false : !canDown },
      { act:'move', label:'移动到', sub:1, dis:isFolder },
      { sep:1 },
      { act:'import', label:'导入', sc:'Ctrl+I' },
      { act:'export', label:'导出', sc:'Ctrl+E' }
    ];
    var m = document.getElementById('qsRowMenu');
    m.innerHTML = menuHTML(items);
    m._ids = ids;                 // 「移动到」浮出子菜单要用的目标 id
    m.classList.add('on');
    placeMenu(m, x, y);
    m.querySelectorAll('.mi[data-a]').forEach(function(el){
      el.onclick = function(){
        var a = el.getAttribute('data-a');
        if(a === 'move'){ SUBHOVER.press(el); return; }
        closeMenus();
        runRowAction(a, ids, ctx);
      };
    });
  }

  // ：「移动到」由原地换内容改成右侧浮出二级菜单（与其它菜单同手感：移开即收）
  function qsMoveSubHide(){
    var s = document.getElementById('qsRowMenuSub');
    if(s){ if(window.QMOTION) QMOTION.leaveAndRemove(s, 'menu'); else s.remove(); }
  }
  function qsMoveSubShow(anchor){
    qsMoveSubHide();
    var m = document.getElementById('qsRowMenu');
    var ids = (m && m._ids) || [];
    var s = document.createElement('div');
    s.id = 'qsRowMenuSub';
    s.className = 'qsmenu rwsubmenu on';
    s.innerHTML = menuHTML([{ act:'__root', label:'（根目录）' }].concat(
      folders().map(function(f){ return { act:'__f:' + f, label:f }; })));
    document.body.appendChild(s);
    ctxSubPlace(s, anchor, -2);
    s.querySelectorAll('.mi[data-a]').forEach(function(el){
      el.onclick = function(ev){
        ev.stopPropagation();
        var a = el.getAttribute('data-a');
        closeMenus();
        if(a === '__root') return moveTo(ids, '');
        if(a.indexOf('__f:') === 0) return moveTo(ids, a.slice(4));
      };
    });
  }
  // 悬停/点击统一由 SUBHOVER 展开（本模块在 SUBHOVER.boot 之后才执行，直接追加登记即可）
  try{
    if(window.SUBHOVER && SUBHOVER.reg){
      SUBHOVER.reg({
        root: 'qsRowMenu', sub: 'qsRowMenuSub', sel: '.mi[data-a="move"]',
        open: function(it){ qsMoveSubShow(it); },
        close: function(){ qsMoveSubHide(); }
      });
    }
  }catch(e){}

  function runRowAction(a, ids, ctx){
    var m = document.getElementById('qsRowMenu');
    if(a === 'new') return createRule('');
    if(a === 'newfolder') return askFolderName();
    if(a === 'import') return importRules();
    if(a === 'export') return exportRules();
    if(a === 'dup') return duplicateRule(ids[0]);
    if(a === 'toggle') return toggleEnabled(ids);
    if(a === 'edit') return openEditor(ids[0]);
    if(a === 'rename'){ L.renaming = ids[0]; return renderList(); }
    if(a === 'del') return deleteRules(ids, ctx && ctx.folder);
    if(a === 'up') return moveRules(ids, -1);
    if(a === 'down') return moveRules(ids, 1);
  }

  function askFolderName(){
    ask('新建文件夹', '名称 *', '', function(name){
      if(!name) return;
      if(folders().indexOf(name) >= 0) return qtoast('同名文件夹已存在');
      folders().push(name);
      L.open[name] = true;
      putInter({ config: { scriptFolders: folders() } }).then(function(j){
        if(j && j.config){ L.cfg = j.config; }
        renderList(); bump(); qtoast('已新建文件夹「' + name + '」');
      }).catch(function(e){ qtoast('保存失败：' + e.message); });
    });
  }

  function exportRules(){
    var data = { version: 1, scripts: scriptRules() };
    var blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
    // ：统一走系统「另存为」，不再用 <a download>
    qingDownload('qing-scripts.config', blob);
  }
  function importRules(){
    var inp = document.getElementById('qsImportFile');
    if(!inp) return;
    inp.value = '';
    inp.onchange = function(){
      var f = inp.files && inp.files[0];
      if(!f) return;
      var fr = new FileReader();
      fr.onload = function(){
        try{
          var j = JSON.parse(String(fr.result));
          var arr = j.scripts || j.rules || j;
          if(!Array.isArray(arr)) throw new Error('文件里没有脚本数组');
          arr.forEach(function(r){
            var c = JSON.parse(JSON.stringify(r));
            c.kind = 'script';
            if(!c.id || findRule(c.id)) c.id = qid();
            if(!c.script) c.script = 'scripts/' + c.id + '.py';
            L.rules.push(c);
          });
          persistRules('已导入 ' + arr.length + ' 条');
        }catch(e){ qtoast('导入失败：' + e.message); }
      };
      fr.readAsText(f);
    };
    inp.click();
  }

  /* ---------- 弹层 ---------- */
  var askCb = null;
  function ensureMask(){
    var mask = document.getElementById('qsMask');
    if(mask) return mask;
    mask = maskEl();
    document.body.appendChild(mask);
    mask.querySelector('#qsMaskCancel').onclick = closeAsk;
    mask.querySelector('#qsMaskOk').onclick = function(){
      var v = document.getElementById('qsMaskInput').value.trim();
      var cb = askCb; closeAsk();
      if(cb) cb(v);
    };
    mask.querySelector('#qsMaskInput').onkeydown = function(e){
      if(e.key === 'Enter') document.getElementById('qsMaskOk').click();
      if(e.key === 'Escape') closeAsk();
    };
    mask.onclick = function(e){ if(e.target === mask) closeAsk(); };
    return mask;
  }
  function ask(title, label, val, cb, opts){
    var mask = ensureMask();
    document.getElementById('qsMaskTitle').textContent = title;
    document.getElementById('qsMaskLabel').textContent = label;
    var inp = document.getElementById('qsMaskInput');
    inp.value = val || '';
    inp.style.display = (opts && opts.textOnly) ? 'none' : '';
    askCb = cb;
    mask.classList.add('on');
    if(!(opts && opts.textOnly)) setTimeout(function(){ inp.focus(); inp.select(); }, 20);
  }
  function closeAsk(){
    var mask = document.getElementById('qsMask');
    if(mask) mask.classList.remove('on');
    var inp = document.getElementById('qsMaskInput');
    if(inp) inp.style.display = '';
    askCb = null;
  }
  // 确认框：复用同一个遮罩，只是把输入框藏起来（不是另起一套 DOM）。
  function askConfirm(text, cb){
    ask('确认', text, '', function(){ cb(); }, { textOnly: true });
  }

  /* ---------- 绑定 ---------- */
  function bindList(){
    document.getElementById('qsMaster').onchange = function(e){ setMaster(e.target.checked); };
    var sw = document.getElementById('qsSearch');
    document.getElementById('qsSearchBtn').onclick = function(){
      L.searchOpen = !L.searchOpen;
      sw.classList.toggle('on', L.searchOpen);
      if(L.searchOpen) document.getElementById('qsSearchInput').focus();
      else { L.q = ''; document.getElementById('qsSearchInput').value = ''; renderList(); }
    };
    document.getElementById('qsSearchInput').oninput = function(e){
      L.q = e.target.value; renderList();
    };
    document.getElementById('qsNew').onclick = function(){ createRule(''); };
    document.getElementById('qsNewFolder').onclick = askFolderName;
    document.getElementById('qsImport').onclick = importRules;

    document.getElementById('qsBody').addEventListener('click', function(e){
      var t = e.target;
      if(t.classList && t.classList.contains('qs-chk')){
        e.stopPropagation();
        if(t.hasAttribute('data-sel')){
          var id = t.getAttribute('data-sel');
          L.sel[id] = !L.sel[id];
          L.focus = id;
          renderList();
          return;
        }
        if(t.hasAttribute('data-fsel')){
          var f = t.getAttribute('data-fsel');
          var kids = visibleRules().filter(function(r){ return (r.folder || '') === f; });
          var allOn = kids.length > 0 && kids.every(function(r){ return L.sel[r.id]; });
          kids.forEach(function(r){ L.sel[r.id] = !allOn; });
          renderList();
          return;
        }
        return;
      }
      if(t.tagName === 'INPUT') return;
      var tr = t.closest('tr');
      if(!tr) return;
      if(tr.hasAttribute('data-folder')){
        var fo = tr.getAttribute('data-folder');
        var tbQs = document.getElementById('qsBody');
        if(L.open[fo]){
          var finishQs = function(){ L.open[fo] = false; renderList(); };
          if(window.QMOTION && tbQs) QMOTION.collapseRows(tbQs, tr, finishQs, 40);
          else finishQs();
        }else{
          L.open[fo] = true;
          renderList();
          if(window.QMOTION && tbQs){
            var ftr = tbQs.querySelector('tr[data-folder="' + CSS.escape(fo) + '"]');
            if(ftr){
              var cur = ftr.nextElementSibling, kids = [];
              while(cur && !cur.hasAttribute('data-folder') && cur.hasAttribute('data-id')){ kids.push(cur); cur = cur.nextElementSibling; }
              if(kids.length && kids.length <= 40 && !QMOTION.isReduced()){
                kids.forEach(function(r){ r.classList.add('qm-row-in'); });
                setTimeout(function(){ kids.forEach(function(r){ r.classList.remove('qm-row-in'); }); }, QMOTION.dur('--m-fast', 180) + 50);
              }
            }
          }
        }
        return;
      }
      var rid = tr.getAttribute('data-id');
      if(!rid) return;
      L.focus = rid;
      if(!e.ctrlKey && !e.metaKey && !e.shiftKey) L.sel = {};
      L.sel[rid] = !(e.ctrlKey || e.metaKey) ? true : !L.sel[rid];
      renderList();
    });
    document.getElementById('qsBody').addEventListener('dblclick', function(e){
      var tr = e.target.closest && e.target.closest('tr');
      if(!tr || !tr.hasAttribute('data-id')) return;
      openEditor(tr.getAttribute('data-id'));
    });
    document.getElementById('qsBody').addEventListener('contextmenu', function(e){
      e.preventDefault();
      var tr = e.target.closest && e.target.closest('tr[data-id],tr[data-folder]');
      if(!tr || !e.currentTarget.contains(tr)){ closeMenus(); return; }
      if(tr.hasAttribute('data-folder')){
        var f = tr.getAttribute('data-folder');
        visibleRules().filter(function(r){ return (r.folder || '') === f; })
          .forEach(function(r){ L.sel[r.id] = true; });
        renderList();
        openRowMenu(e.clientX, e.clientY, { folder:f });
        return;
      }
      var id = tr.getAttribute('data-id');
      if(id && !L.sel[id]){ L.sel = {}; L.sel[id] = true; }
      L.focus = id;
      renderList();
      openRowMenu(e.clientX, e.clientY, { id:id });
    });
    document.addEventListener('click', function(e){
      if(!e.target.closest || !e.target.closest('.qsmenu')) closeMenus();
    });
    document.getElementById('qsMaskCancel').onclick = closeAsk;
    document.getElementById('qsMaskOk').onclick = function(){
      var v = document.getElementById('qsMaskInput').value.trim();
      var cb = askCb; closeAsk();
      if(cb) cb(v);
    };
    document.getElementById('qsMaskInput').onkeydown = function(e){
      if(e.key === 'Enter') document.getElementById('qsMaskOk').click();
      if(e.key === 'Escape') closeAsk();
    };
    document.addEventListener('keydown', function(e){
      var tag = (e.target && e.target.tagName) || '';
      if(tag === 'INPUT' || tag === 'TEXTAREA') return;
      var ids = Object.keys(L.sel).filter(function(k){ return L.sel[k]; });
      if(e.ctrlKey && !e.shiftKey && e.key.toLowerCase() === 'n'){ e.preventDefault(); return createRule(''); }
      if(e.ctrlKey && e.shiftKey && e.key.toLowerCase() === 'n'){ e.preventDefault(); return askFolderName(); }
      if(e.ctrlKey && !e.shiftKey && e.key.toLowerCase() === 'd'){ e.preventDefault(); if(L.focus) duplicateRule(L.focus); return; }
      if(e.ctrlKey && e.key === 'Enter'){ e.preventDefault(); if(L.focus) openEditor(L.focus); return; }
      if(e.ctrlKey && !e.shiftKey && e.key.toLowerCase() === 'r'){ e.preventDefault(); if(L.focus){ L.renaming = L.focus; renderList(); } return; }
      if(e.key === 'Delete'){ if(ids.length) deleteRules(ids); return; }
      if(e.key === ' '){ e.preventDefault(); if(ids.length) toggleEnabled(ids); return; }
      if(e.ctrlKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')){ e.preventDefault(); if(ids.length) moveRules(ids, e.key === 'ArrowUp' ? -1 : 1); return; }
      if(e.ctrlKey && !e.shiftKey && e.key.toLowerCase() === 'i'){ e.preventDefault(); importRules(); return; }
      if(e.ctrlKey && !e.shiftKey && e.key.toLowerCase() === 'e'){ e.preventDefault(); exportRules(); return; }
    });
    if(window.LAYER && LAYER.regEsc){
      LAYER.regEsc({
        id: 'qsMask',
        priority: 55,
        isOpen: function(){
          var m = document.getElementById('qsMask');
          return !!(m && m.classList.contains('on'));
        },
        onEscape: function(){ closeMenus(); closeAsk(); }
      });
    }
  }

  /* ============================================================
     编辑器页
     ============================================================ */
  var E = { rule:null, cfg:null, file:'', code:'', dirty:false, timer:0, console:true, lang:'python' };

  function pickEditedRule(){
    // ?id= 优先：web 回退（window.open）与自验都靠它深链；原生子窗口用 localStorage 传。
    var q = '';
    try{ q = new URLSearchParams(location.search).get('id') || ''; }catch(e){}
    if(q) return q;
    var id = '';
    try{ id = localStorage.getItem(EDIT_KEY) || ''; }catch(e){}
    return id;
  }

  function mountEditor(){
    document.body.classList.add('scripteditwin');
    document.title = '脚本编辑器 — qing';
    syncTheme();
    var root = document.createElement('div');
    root.id = 'qsRoot';
    root.innerHTML = '<div class="qs-ed" id="qsEd"></div>';
    document.body.appendChild(root);
    loadEditor();
    window.addEventListener('focus', function(){
      // 模板窗「插入到编辑器」走 localStorage 中转
      var ins = '';
      try{ ins = localStorage.getItem(TPL_KEY) || ''; }catch(e){}
      if(ins){
        try{ localStorage.removeItem(TPL_KEY); }catch(e){}
        var ta = document.querySelector('#qsEd textarea');
        if(ta){ ta.value = ins; onCodeInput(ta); qtoast('模板已插入'); }
      }
    });
    try{ if(typeof hideBootMask === 'function') hideBootMask(); }catch(e){}
  }

  function loadEditor(){
    var id = pickEditedRule();
    getInter().then(function(j){
      E.cfg = j.config || {};
      E.rule = (j.rules || []).filter(function(r){ return r.id === id && r.kind === 'script'; })[0] || null;
      if(!E.rule){
        document.getElementById('qsEd').innerHTML =
          '<div class="qs-msg">没有要编辑的脚本（请从脚本列表里打开一条）</div>';
        return;
      }
      E.file = managedName(E.rule.script);
      E.lang = (E.rule.runtime === 'node') ? 'node' : 'python';
      if(!E.file){
        E.code = '';
        renderEditor('该脚本指向外部文件（' + E.rule.script + '），编辑器只读。新建脚本会自动放到配置目录 scripts/ 下。');
        return;
      }
      getFile(E.file).then(function(f){
        E.code = f.content || '';
        if(!f.exists && !E.code){
          E.code = defaultCode(E.lang);
          // 规则指向的脚本还没落盘（例如手工写进 interceptors.json 的规则）：
          // 打开编辑器时补一份模板，否则命中时会报「找不到脚本文件」。
          saveFile(E.file, E.code).catch(function(){});
        }
        renderEditor('');
      }).catch(function(e){
        E.code = '';
        renderEditor('读取脚本文件失败：' + e.message);
      });
    }).catch(function(e){
      document.getElementById('qsEd').innerHTML =
        '<div class="qs-msg">读取配置失败：' + qesc(e.message) + '</div>';
    });
  }

  // 规则里的 script 形如 scripts/xxx.py（相对配置目录）；只有受管文件才可编辑。
  function managedName(p){
    var s = String(p || '').replace(/\\/g, '/');
    var m = /^scripts\/([^\/]+)$/.exec(s);
    if(m) return m[1];
    if(s.indexOf('/') < 0) return s;
    return '';
  }

  function renderEditor(banner){
    var r = E.rule;
    var ed = document.getElementById('qsEd');
    var methods = ['ANY','GET','POST','PUT','PATCH','DELETE','HEAD','OPTIONS'];
    var opts = methods.map(function(m){
      return '<option' + ((r.method || 'ANY').toUpperCase() === m ? ' selected' : '') + '>' + m + '</option>';
    }).join('');
    ed.innerHTML =
      '<div class="qs-edtop">' +
        '<div class="qs-field"><input class="qs-in grow" id="qsName" value="' + qesc(r.name || '') + '" placeholder="未命名"></div>' +
        '<div class="qs-field"><label>URL *</label>' +
          '<select data-qsel data-qsel-method class="qs-in qs-method" id="qsMethod">' + opts + '</select>' +
          '<input class="qs-in grow" id="qsUrl" value="' + qesc(r.url || '') + '" placeholder="http://example.com/*">' +
          '<span class="qs-wild" id="qsUrlHint">通配符已启用</span>' +
        '</div>' +
      '</div>' +
      '<div class="qs-status">' +
        '<span><span class="qs-dot' + (E.dirty ? ' dirty' : '') + '" id="qsDot"></span><span id="qsSaved">' + (E.dirty ? '未保存' : '已保存') + '</span></span>' +
        '<span class="u-fg3" id="qsScriptPath">' + qesc(E.rule.script || '') + '</span>' +
        '<span class="qs-tools"><span class="edx-acts" id="qsActs"></span>' +
          '<button class="qs-tool" id="qsCopyBtn" title="复制代码">' +
            qSvg('ic_action_copy', 'qs-ico') + '</button>' +
          '<button class="qs-tool" id="qsSaveAsBtn" title="另存为脚本文件">' +
            qSvg('ic_action_download', 'qs-ico') + '</button>' +
          '<button class="qs-tool" id="qsTplBtn" title="模板 - 管理模板">' +
            qSvg('ic_action_template', 'qs-ico') + '</button>' +
          '<button class="qs-tool" id="qsSaveBtn" title="保存 Ctrl+S">' +
            qSvg('ic_action_save', 'qs-ico') + '</button>' +
        '</span>' +
      '</div>' +
      (banner ? '<div class="qs-banner">' + qesc(banner) + '</div>' : '') +
      '<div class="qs-code">' +
        '<div class="qs-gutter" id="qsGutter"></div>' +
        '<div class="qs-codewrap">' +
          '<pre id="qsHl" aria-hidden="true"></pre>' +
          '<textarea id="qsCode" spellcheck="false"></textarea>' +
        '</div>' +
        (E.console ? '<div class="qs-console"><h4>脚本控制台</h4><div class="empty">脚本运行日志显示在这里</div></div>' : '') +
      '</div>' +
      '<div class="qs-edfoot"><span class="qs-sp"></span><span id="qsPos">行 1, 列 1</span>' +
        '<button class="qs-tool" id="qsConsoleBtn" title="' + (E.console ? '隐藏控制台' : '显示控制台') + '">' +
          qSvg('ic_bar_console', 'qs-ico') +
        '</button></div>';
    qsEnhance(ed);            // 统一下拉：脚本编辑器的方法下拉
    var ta = document.getElementById('qsCode');
    ta.value = E.code;
    paintCode();
    if(typeof EDX === 'object') EDX.autoQs();
    ta.addEventListener('input', function(){ onCodeInput(ta); });
    ta.addEventListener('keyup', function(){ updatePos(ta); });
    ta.addEventListener('click', function(){ updatePos(ta); });
    ta.addEventListener('scroll', function(){
      var hl = document.getElementById('qsHl');
      hl.scrollTop = ta.scrollTop; hl.scrollLeft = ta.scrollLeft;
      document.getElementById('qsGutter').scrollTop = ta.scrollTop;
    });
    ta.addEventListener('keydown', function(e){
      if((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's'){ e.preventDefault(); flushCode(); }
      if(e.key === 'Tab'){
        e.preventDefault();
        var p = ta.selectionStart;
        ta.value = ta.value.slice(0, p) + '  ' + ta.value.slice(ta.selectionEnd);
        ta.selectionStart = ta.selectionEnd = p + 2;
        onCodeInput(ta);
      }
    });
    if(E.file) ta.disabled = false; else ta.disabled = true;
    syncUrlGuard();

    document.getElementById('qsName').oninput = function(e){ E.rule.name = e.target.value; scheduleRuleSave(); };
    document.getElementById('qsUrl').oninput = function(e){ E.rule.url = e.target.value; syncUrlGuard(); scheduleRuleSave(); };
    document.getElementById('qsMethod').onchange = function(e){ E.rule.method = e.target.value; scheduleRuleSave(); };
    document.getElementById('qsSaveBtn').onclick = function(){ flushCode(); flushRule(); };
    document.getElementById('qsCopyBtn').onclick = function(){
      qCopyText(E.code, { okMsg: '已复制脚本代码', errMsg: '复制失败', toastFn: qtoast });
    };
    document.getElementById('qsSaveAsBtn').onclick = function(){
      var name = E.file || (E.rule.name || 'script') + (E.lang === 'node' ? '.js' : '.py');
      var blob = new Blob([E.code], { type: 'text/plain;charset=utf-8' });
      // ：统一走系统「另存为」，不再用 <a download>
      qingDownload(name, blob);
    };
    document.getElementById('qsTplBtn').onclick = function(){ openTplWindow(); };
    document.getElementById('qsConsoleBtn').onclick = function(){
      E.console = !E.console;
      var w = document.querySelector('.qs-console');
      if(w) w.parentNode.removeChild(w);
      else {
        var code = document.querySelector('.qs-code');
        var d = document.createElement('div');
        d.className = 'qs-console';
        d.innerHTML = '<h4>脚本控制台</h4><div class="empty">脚本运行日志显示在这里</div>';
        code.appendChild(d);
      }
      document.getElementById('qsConsoleBtn').title = E.console ? '隐藏控制台' : '显示控制台';
    };
  }

  function paintCode(){
    var q0 = document.getElementById('qsCode');
    if(q0 && q0.dataset && q0.dataset.cm === '1') return;   // ：CM6 接管着色
    var hl = document.getElementById('qsHl');
    var g = document.getElementById('qsGutter');
    if(!hl || !g) return;
    var code = document.getElementById('qsCode').value;
    hl.innerHTML = highlight(code, E.lang);
    var lines = Math.max(code.split('\n').length, 18);
    var out = [];
    for(var i = 1; i <= lines; i++) out.push(i);
    g.textContent = out.join('\n');
  }

  // ：脚本编辑器改用统一着色层（跟随 15 套主题，不再硬编码 Atom One）
  function highlight(code, lang){
    return qhl(code, lang === 'node' ? 'js' : 'python');
  }

  function onCodeInput(ta){
    E.code = ta.value;
    E.dirty = true;
    setSavedState();
    paintCode();
    updatePos(ta);
    clearTimeout(E.timer);
    E.timer = setTimeout(flushCode, 800);
  }

  function updatePos(ta){
    var upto = ta.value.slice(0, ta.selectionStart);
    var lines = upto.split('\n');
    var pos = document.getElementById('qsPos');
    if(pos) pos.textContent = '行 ' + lines.length + ', 列 ' + (lines[lines.length - 1].length + 1);
  }

  function setSavedState(){
    var dot = document.getElementById('qsDot');
    var txt = document.getElementById('qsSaved');
    if(dot) dot.classList.toggle('dirty', E.dirty);
    if(txt) txt.textContent = E.dirty ? '未保存' : '已保存';
  }

  function flushCode(){
    if(!E.file || !E.rule) return Promise.resolve();
    clearTimeout(E.timer);
    return saveFile(E.file, E.code).then(function(){
      E.dirty = false;
      setSavedState();
      bump();
    }).catch(function(e){ qtoast('保存失败：' + e.message); E.dirty = true; setSavedState(); });
  }

  // （#5）：URL 为空时不允许保存（后端也只放行「停用 + 空匹配」的草稿）。
  // 保存按钮置灰 + 输入框旁给原因；避免用户填一半自动保存后得到一条永远不生效的规则。
  function syncUrlGuard(){
    var ok = !!(E.rule && String(E.rule.url || '').trim());
    var btn = document.getElementById('qsSaveBtn');
    if(btn){
      if(typeof setBtnDisabled === 'function') setBtnDisabled(btn, !ok, !ok ? '请先填写匹配 URL 后再保存' : '');
      else btn.disabled = !ok;
      if(ok) btn.title = '保存 Ctrl+S';
    }
    var hint = document.getElementById('qsUrlHint');
    if(hint){ hint.textContent = ok ? '通配符已启用' : '必填：填写后本条规则才会参与匹配'; hint.style.color = ok ? '' : 'var(--accent)'; }
    return ok;
  }
  var ruleTimer = 0;
  function scheduleRuleSave(){
    clearTimeout(ruleTimer);
    // 空匹配的草稿不写盘（自动保存只在 URL 有效后启动）
    if(!E.rule || !String(E.rule.url || '').trim()){ setSavedState(); return; }
    ruleTimer = setTimeout(flushRule, 600);
  }
  function flushRule(){
    if(!E.rule) return Promise.resolve();
    clearTimeout(ruleTimer);
    if(!String(E.rule.url || '').trim()){
      qtoast('请先填写匹配 URL，再保存');
      E.dirty = true; setSavedState(); syncUrlGuard();
      return Promise.resolve();
    }
    // 先取最新全量再改自己那条：interceptors 的 rules 是整包替换，
    // 直接用旧快照回写会把别的窗口刚改的规则覆盖掉。
    return getInter().then(function(j){
      var rules = j.rules || [];
      var hit = false;
      rules = rules.map(function(r){
        if(r.id !== E.rule.id) return r;
        hit = true;
        return Object.assign({}, r, {
          name: E.rule.name, url: E.rule.url, method: E.rule.method,
          enabled: E.rule.enabled, folder: E.rule.folder
        });
      });
      if(!hit) throw new Error('规则已被删除');
      return putInter({ rules: rules });
    }).then(function(){ bump(); E.dirty = false; setSavedState(); syncUrlGuard(); })
      .catch(function(e){ qtoast('保存失败：' + e.message); });
  }

  function openTplWindow(){
    if(window.openScriptTplWindow){ if(window.openScriptTplWindow()) return; }
    qtoast('仅桌面版支持打开模板窗口');
  }

  /* ============================================================
     模板页
     ============================================================ */
  var T = { tab:'mine', items:[], sel:null, builtinSel:'b1' };
  var BUILTIN = [
    { id:'b1', name:'AES 加密', author:'@qing', code: "# AES 加密示例（Python）\n" },
    { id:'b2', name:'参数 MD5 签名', author:'@qing', code: "# 请求参数 MD5 签名\n" },
    { id:'b3', name:'请求头注入', author:'@qing', code: "# 统一注入请求头\n" },
    { id:'b4', name:'响应延时', author:'@qing', code: "# 响应延时 500ms\n" },
    { id:'b5', name:'Node 示例', author:'@qing', code: defaultCode('node') }
  ];

  function mountTpl(){
    document.body.classList.add('scripttplwin');
    document.title = '脚本模板 — qing';
    syncTheme();
    var root = document.createElement('div');
    root.id = 'qsRoot';
    root.innerHTML =
      '<div class="qs-tpl">' +
        '<div class="qs-tplleft">' +
          '<div class="qs-tabs">' +
            '<div class="qs-tab on" data-tab="mine">我的模板</div>' +
            '<div class="qs-tab" data-tab="repo">内置模板</div>' +
          '</div>' +
          '<div class="qs-tpllist" id="qsTplList"></div>' +
          '<div class="qlist-foot qs-foot qs-tpl-foot"><button class="qs-btn" id="qsTplNew">+ 新建</button>' +
            '<span class="qs-sp"></span><button class="qs-btn" id="qsTplRefresh">刷新</button></div>' +
        '</div>' +
        '<div class="qs-tplright">' +
          '<div class="qs-status qs-tpl-status"><span id="qsTplHint">本地模板</span>' +
            '<span class="qs-tools"><button class="qs-tool" id="qsTplCopy" title="复制到我的模板">' +
              qSvg('ic_action_copy', 'qs-ico') + '</button>' +
            '<button class="qs-tool" id="qsTplInsert" title="插入到编辑器">' +
              qSvg('ic_action_import', 'qs-ico') + '</button>' +
            '</span></div>' +
          '<div class="qs-code qs-tpl-code"><div class="qs-gutter" id="qsTplGutter"></div>' +
            '<div class="qs-codewrap"><pre id="qsTplCode"></pre></div></div>' +
        '</div>' +
      '</div>';
    document.body.appendChild(root);
    bindTpl();
    loadTpl();
    try{ if(typeof hideBootMask === 'function') hideBootMask(); }catch(e){}
  }

  function loadTpl(){
    getTpl().then(function(j){
      T.items = j.items || [];
      paintTpl();
    }).catch(function(e){
      document.getElementById('qsTplList').innerHTML =
        '<div class="qs-msg-sm">读取模板失败：' + qesc(e.message) + '</div>';
    });
  }

  function tplCurrent(){
    if(T.tab === 'mine'){
      return T.items.filter(function(t){ return t.id === T.sel; })[0] || T.items[0] || null;
    }
    return BUILTIN.filter(function(t){ return t.id === T.builtinSel; })[0] || BUILTIN[0];
  }

  function paintTpl(){
    var list = document.getElementById('qsTplList');
    if(!list) return;
    var html = '';
    if(T.tab === 'mine'){
      if(!T.items.length){
        html = '<div class="qs-tpl-empty">这里空空如也</div>';
      } else {
        T.items.forEach(function(t){
          html += '<div class="qs-tplitem' + (t.id === T.sel ? ' on' : '') + '" data-t="' + qesc(t.id) + '">' +
            '<b>' + qesc(t.name) + '</b><small>' + qesc(t.updated || '') + '</small></div>';
        });
      }
    } else {
      BUILTIN.forEach(function(t){
        html += '<div class="qs-tplitem' + (t.id === T.builtinSel ? ' on' : '') + '" data-b="' + qesc(t.id) + '">' +
          '<b>' + qesc(t.name) + '</b><small>' + qesc(t.author) + '</small></div>';
      });
    }
    list.innerHTML = html;
    var cur = tplCurrent();
    var code = cur ? (cur.code || '') : '';
    document.getElementById('qsTplCode').innerHTML = highlight(code, 'python');
    var g = [];
    for(var i = 1; i <= Math.max(code.split('\n').length, 10); i++) g.push(i);
    document.getElementById('qsTplGutter').textContent = g.join('\n');
    document.getElementById('qsTplHint').textContent = T.tab === 'mine' ? '本地模板' : '内置模板（只读）';
    Array.prototype.forEach.call(document.querySelectorAll('.qs-tab'), function(el){
      el.classList.toggle('on', el.getAttribute('data-tab') === T.tab);
    });
  }

  function bindTpl(){
    document.querySelectorAll('.qs-tab').forEach(function(el){
      el.onclick = function(){ T.tab = el.getAttribute('data-tab'); paintTpl(); };
    });
    document.getElementById('qsTplList').onclick = function(e){
      var it = e.target.closest('[data-t]');
      if(it){ T.sel = it.getAttribute('data-t'); paintTpl(); return; }
      var bi = e.target.closest('[data-b]');
      if(bi){ T.builtinSel = bi.getAttribute('data-b'); paintTpl(); }
    };
    document.getElementById('qsTplRefresh').onclick = function(){ loadTpl(); qtoast('已刷新'); };
    document.getElementById('qsTplNew').onclick = function(){
      ask('新建模板', '名称 *', '未命名', function(name){
        if(!name) return;
        var cur = tplCurrent();
        T.items.unshift({
          id: 't' + Date.now().toString(36), name: name,
          code: cur ? cur.code : '',
          updated: new Date().toLocaleString('zh-CN', { hour12:false })
        });
        T.sel = T.items[0].id;
        saveTpl(T.items).then(function(){ paintTpl(); qtoast('已新建模板'); })
          .catch(function(e){ qtoast('保存失败：' + e.message); });
      });
    };
    document.getElementById('qsTplCopy').onclick = function(){
      var cur = tplCurrent();
      if(!cur) return;
      T.items.unshift({
        id: 't' + Date.now().toString(36), name: cur.name + ' - 复制', code: cur.code || '',
        updated: new Date().toLocaleString('zh-CN', { hour12:false })
      });
      T.sel = T.items[0].id;
      saveTpl(T.items).then(function(){ paintTpl(); qtoast('已复制到我的模板'); })
        .catch(function(e){ qtoast('保存失败：' + e.message); });
    };
    document.getElementById('qsTplInsert').onclick = function(){
      var cur = tplCurrent();
      if(!cur) return;
      try{ localStorage.setItem(TPL_KEY, cur.code || ''); }catch(e){}
      if(window.opener) { try{ window.opener.focus(); }catch(e){} }
      qtoast('已插入到编辑器');
    };
  }

  /* ============================================================
     主窗口顶栏「脚本」图标右键菜单
     ============================================================ */
  function mountTopMenu(){
    var tb = document.getElementById('tbScript');
    if(!tb || IS_LIST || IS_EDIT || IS_TPL) return;
    var m = document.createElement('div');
    m.className = 'qsmenu';
    m.id = 'qsTopMenu';
    document.body.appendChild(m);
    // 脚本图标的右键菜单由本块接管；bindMirrorScriptEntries 对脚本只画图标 / 绑左键
    // （ownMenu=true 时它不绑右键、也不绑 P 键，避免两套菜单/快捷键同时触发）。
    tb.oncontextmenu = function(e){
      e.preventDefault();
      getInter().then(function(j){ paint(!!(j.config && j.config.scriptEnabled)); })
                 .catch(function(){ paint(false); });
      function paint(enabled){
        m.innerHTML = menuHTML([
          { act:'toggle', label: enabled ? '禁用' : '启用', sc:'Ctrl+Shift+P' },
          { sep:1 },
          { act:'env', label:'脚本环境' },
          { sep:1 },
          { act:'add', label:'添加规则', sc:'Shift+Alt+P' },
          { act:'manage', label:'管理规则', sc:'Alt+P' },
          { sep:1 },
          { act:'unpin', label:'解除固定', dis:true }
        ]);
        m.classList.add('on');
        placeMenu(m, e.clientX, e.clientY);
        // ：本菜单是**异步**上屏的（上面要 await getInter）⇒ 这一次手势的 sync 早已跑过，
        // 补一次，让点外关闭 / 模态锁定立刻生效（与顶栏镜像 msMenu 同一条口径）。
        try{ LAYER.sync(); }catch(err){}
        m.querySelectorAll('.mi[data-a]').forEach(function(el){
          el.onclick = function(){
            var a = el.getAttribute('data-a');
            // 置灰项仅提示原因，不关闭菜单
            if(el.classList.contains('dis')){
              if(a === 'unpin') toast('顶栏图标暂不支持解除固定');
              return;
            }
            if(a === 'toggle'){
              toggleMasterFromTop().then(function(on){
                if(typeof on === 'boolean' && m.classList.contains('on')){
                  var lbl = el.querySelector('span:first-child');
                  if(lbl) lbl.textContent = on ? '禁用' : '启用';
                }
              });
              return;
            }
            m.classList.remove('on');
            if(a === 'manage') openScriptList();
            if(a === 'add'){
              // 意图必须先写再开窗，避免新窗口 mountList 早于写入读不到信号
              try{ localStorage.setItem('qing.script.add', String(Date.now())); }catch(err){}
              openScriptList();
            }
            if(a === 'env') openScriptEnvDialog();
          };
        });
      }
    };
  }

  function toggleMasterFromTop(){
    return getInter().then(function(j){
      var on = !(j.config && j.config.scriptEnabled);
      return putInter({ config: { scriptEnabled: on } }).then(function(){
        // 顶栏图标的「已启用/已禁用」由 bindMirrorScriptEntries 绘制，
        // 从右键菜单改状态必须自己补一笔，否则图标颜色与真实状态不一致。
        var tb = document.getElementById('tbScript');
        if(tb){
          tb.classList.toggle('on', on);
          tb.dataset.tip = '脚本' + (on ? '已启用' : '已禁用');
        }
        qtoast(on ? '脚本已启用' : '脚本已禁用');
        if(typeof refreshQuickIcons === 'function') refreshQuickIcons();
        return on;
      });
    }).catch(function(e){ qtoast('切换失败：' + e.message); });
  }

  function openScriptList(){
    try{
      if(window.openScriptWindow && window.openScriptWindow()) return;
    }catch(e){}
    qtoast('仅桌面版支持打开脚本列表');
  }

  function openScriptEnvDialog(){
    getEnv().then(function(info){
      var mask = document.createElement('div');
      mask.id = 'qsMask';
      mask.className = 'on qs-env-mask';
      mask.innerHTML = '<div class="box qs-env-box">' +
        '<h3>设置脚本环境</h3>' +
        '<div class="bd">' +
          '<div class="u-fg">' +
            (info.pythonError ? '<span class="u-red">✗ Python：' + qesc(info.pythonError) + '</span>'
                              : '<span class="u-green">✓ Python ' + qesc(info.pythonVersion || '') + '</span>') +
          '</div>' +
          '<div class="u-fg u-mt4">' +
            (info.nodeError ? '<span class="u-red">✗ Node：' + qesc(info.nodeError) + '</span>'
                            : '<span class="u-green">✓ Node ' + qesc(info.nodeVersion || '') + '</span>') +
          '</div>' +
          '<div class="qs-env-note">留空表示使用系统环境变量里的 python / node</div>' +
          '<label class="qs-env-lbl">Python 解释器</label>' +
          '<input id="qsEnvPy" value="' + qesc(info.python || '') + '" placeholder="留空 = 走 PATH" class="u-mt4">' +
          '<label class="qs-env-lbl">Node 解释器</label>' +
          '<input id="qsEnvNode" value="' + qesc(info.node || '') + '" placeholder="留空 = 走 PATH" class="u-mt4">' +
        '</div>' +
        '<div class="ft">' +
          '<button class="qs-btn" id="qsEnvCancel" type="button">取消</button>' +
          '<button class="qs-btn pri" id="qsEnvOk" type="button">完成</button>' +
        '</div></div>';
      document.body.appendChild(mask);
      var closeMask = function(){ if(window.QMOTION) QMOTION.leaveAndRemove(mask, 'dlg'); else mask.remove(); };
      mask.querySelector('#qsEnvCancel').onclick = closeMask;
      mask.onclick = function(e){ if(e.target === mask) closeMask(); };
      mask.querySelector('#qsEnvOk').onclick = function(){
        saveEnv(mask.querySelector('#qsEnvPy').value.trim(), mask.querySelector('#qsEnvNode').value.trim())
          .then(function(){ closeMask(); qtoast('脚本环境已保存'); })
          .catch(function(e){ qtoast('保存失败：' + e.message); });
      };
    }).catch(function(e){ qtoast('读取脚本环境失败：' + e.message); });
  }

  /* ============================================================
     启动
     ============================================================ */
  var mountedList = false, mountedEdit = false, mountedTpl = false;
  // 自验/排障入口：断言脚本要用「重新载入」「读状态」这两个动作，
  // 窗口内部函数不暴露的话断言只能靠猜 DOM 时序（历史上已经踩过这类假红）。
  window.qingScript = {
    list: { reload: function(){ return reloadList(); }, state: function(){ return L; } },
    editor: { reload: function(){ return loadEditor(); }, state: function(){ return E; } },
    theme: syncTheme
  };
  window.openScriptEnvDialog = openScriptEnvDialog;
  window.initScriptWindow = function(){ if(mountedList) return; mountedList = true; try{ mountList(); }catch(e){ console.error(e); } };
  window.initScriptEditWindow = function(){ if(mountedEdit) return; mountedEdit = true; try{ mountEditor(); }catch(e){ console.error(e); } };
  window.initScriptTplWindow = function(){ if(mountedTpl) return; mountedTpl = true; try{ mountTpl(); }catch(e){ console.error(e); } };

  if(IS_LIST) window.initScriptWindow();
  else if(IS_EDIT) window.initScriptEditWindow();
  else if(IS_TPL) window.initScriptTplWindow();
  else {
    // 主窗口：顶栏菜单 + 全局快捷键
    if(document.readyState === 'loading') document.addEventListener('DOMContentLoaded', mountTopMenu);
    else mountTopMenu();
    document.addEventListener('keydown', function(e){
      var tag = (e.target && e.target.tagName) || '';
      if(tag === 'INPUT' || tag === 'TEXTAREA' || e.target.isContentEditable) return;
      if(e.ctrlKey && e.shiftKey && !e.altKey && e.key.toLowerCase() === 'p'){ e.preventDefault(); toggleMasterFromTop(); return; }
      if(e.shiftKey && e.altKey && !e.ctrlKey && e.key.toLowerCase() === 'p'){
        e.preventDefault();
        // 与右键菜单「添加规则」同语义：先写意图再开窗（窗口 mountList 读得到）
        try{ localStorage.setItem('qing.script.add', String(Date.now())); }catch(err){}
        openScriptList();
        return;
      }
      if(e.altKey && !e.shiftKey && !e.ctrlKey && e.key.toLowerCase() === 'p'){ e.preventDefault(); openScriptList(); return; }
    });
  }
})();
