(function(){
  'use strict';
  const _QD = window._QDetail;
  const { ICONS, $id, clickCopy, copyText, fmtBytesCompact, isDisplayUrl, renderHighlightUrlHtml, detectSmartDecodes, renderSmartChipsHTML, toggleSmartDecodeBox } = _QD;
  const fmtUrlOrEsc = (v) => (typeof isDisplayUrl === 'function' && isDisplayUrl(String(v || '')) && typeof renderHighlightUrlHtml === 'function')
    ? renderHighlightUrlHtml(v) : esc(v);
  // ==================== 5. 统一结构化表格（头 / 参数 / Cookie / Set-Cookie） ====================
  const _tblState = {
    reqHeaders: { q: '', sortDir: 'none', mode: 'table', wrap: false },
    respHeaders: { q: '', sortDir: 'none', mode: 'table', wrap: false },
    reqQuery: { q: '', sortDir: 'none' },
    reqCookies: { q: '', sortDir: 'none' },
    respSetCookie: { q: '', sortDir: 'none' },
  };

  function sortIconOf(dir){
    if(dir === 'asc') return ICONS.sortAsc;
    if(dir === 'desc') return ICONS.sortDesc;
    return ICONS.sortNone;
  }

  function sortTipOf(dir){
    if(dir === 'asc') return QI18N.t('df.sort_asc');
    if(dir === 'desc') return QI18N.t('df.sort_desc');
    return QI18N.t('df.sort_default');
  }

  function nextSortDir(dir){
    if(dir === 'none') return 'asc';
    if(dir === 'asc') return 'desc';
    return 'none';
  }

  function parseSetCookieMeta(raw){
    const parts = String(raw || '').split(';').map(s => s.trim()).filter(Boolean);
    if(!parts.length) return { name: '', value: '', attrs: [] };
    const first = parts[0];
    const eq = first.indexOf('=');
    const name = eq >= 0 ? first.slice(0, eq).trim() : first;
    const value = eq >= 0 ? first.slice(eq + 1).trim() : '';
    const attrs = parts.slice(1).map(p => {
      const idx = p.indexOf('=');
      const k = idx >= 0 ? p.slice(0, idx).trim() : p;
      const v = idx >= 0 ? p.slice(idx + 1).trim() : '';
      const low = k.toLowerCase();
      const sec = low === 'httponly' || low === 'secure' || low === 'samesite';
      return { text: v ? `${k}=${v}` : k, sec };
    });
    return { name, value, attrs };
  }

  function renderStructuredTable(cfg){
    // cfg: { key, title, emptyText, pairs: [[k, v, extra?]], allowTextMode, side }
    const st = _tblState[cfg.key] || (_tblState[cfg.key] = { q: '', sortDir: 'none', mode: 'table', wrap: false });
    if(!st.sortDir) st.sortDir = 'none';
    const rows = (cfg.pairs || []).map((p, idx) => ({
      k: String(p[0] == null ? '' : p[0]),
      v: String(p[1] == null ? '' : p[1]),
      attrs: p[2] || null,
      idx,
    }));
    if(st.sortDir === 'asc'){
      rows.sort((a, b) => a.k.toLowerCase().localeCompare(b.k.toLowerCase()) || (a.idx - b.idx));
    } else if(st.sortDir === 'desc'){
      rows.sort((a, b) => b.k.toLowerCase().localeCompare(a.k.toLowerCase()) || (a.idx - b.idx));
    }
    const total = rows.length;
    const qLow = (st.q || '').trim().toLowerCase();
    const filtered = qLow
      ? rows.filter(r => r.k.toLowerCase().includes(qLow) || r.v.toLowerCase().includes(qLow))
      : rows;

    const isText = !!cfg.allowTextMode && st.mode === 'text';
    const tools = [];
    if(isText){
      tools.push(`<button type="button" class="tb${st.wrap ? ' on' : ''}" data-qt="wrap" data-tip="${esc(QI18N.t('dv.wrap'))}">${ICONS.wrap}</button>`);
      tools.push(`<button type="button" class="tb" data-qt="copy" data-tip="${esc(QI18N.t('bc.copy_all'))}">${ICONS.copy}</button>`);
      tools.push(`<button type="button" class="tb" data-qt="table" data-tip="${esc(QI18N.t('dv.table_mode'))}">${ICONS.table}</button>`);
    } else {
      tools.push(`<button type="button" class="tb" data-qt="json" data-tip="${esc(QI18N.t('df.copy_as_json'))}">${ICONS.json}</button>`);
      tools.push(`<button type="button" class="tb${st.sortDir !== 'none' ? ' on' : ' is-muted'}" data-qt="sort" data-tip="${sortTipOf(st.sortDir)}">${sortIconOf(st.sortDir)}</button>`);
      tools.push(`<button type="button" class="tb" data-qt="copy" data-tip="${esc(QI18N.t('bc.copy_all'))}">${ICONS.copy}</button>`);
      if(cfg.allowTextMode){
        tools.push(`<button type="button" class="tb" data-qt="text" data-tip="${esc(QI18N.t('dv.text_mode'))}">${ICONS.text}</button>`);
      }
    }

    const filterHtml = total > 0
      ? `<div class="qd-filter-box">${ICONS.search}` +
        `<input type="text" data-qt-filter="1" data-qsearch placeholder="${esc(QI18N.t('df.filter_kv_ph'))}" spellcheck="false" value="${esc(st.q || '')}">` +
        `<span class="qd-filter-count">${qLow ? `${filtered.length}/${total}` : ''}</span>` +
        `</div>`
      : '';

    let bodyHtml = '';
    if(!total){
      bodyHtml = `<div class="qd-empty empty-hdr">${esc(cfg.emptyText || QI18N.t('dv.no_data'))}</div>`;
    } else if(!filtered.length){
      bodyHtml = `<div class="qd-empty">${esc(QI18N.t('df.no_match_total', { total: total }))}</div>`;
    } else if(isText){
      bodyHtml = `<div class="reqhdr-text${st.wrap ? ' wrap' : ''}">` +
        filtered.map((r, i) =>
          `<div class="rh-ln"><span class="rh-no">${i + 1}</span><span><span class="rh-k">${esc(r.k)}</span><span class="rh-c">: </span><span class="rh-v">${fmtUrlOrEsc(r.v)}</span></span></div>`
        ).join('') + `</div>`;
    } else {
      bodyHtml = `<table class="qd-table reqhdr-table hdr-table kv-table" data-qd-tbl="${cfg.key}"><tbody>` +
        filtered.map((r, i) => {
          const decs = detectSmartDecodes(r.v);
          const chips = renderSmartChipsHTML(decs);
          const attrsHtml = (r.attrs && r.attrs.length)
            ? `<span class="qd-sc-flags">${r.attrs.map(a => `<span class="qd-sc-badge${a.sec ? ' sec' : ''}">${esc(a.text)}</span>`).join('')}</span>`
            : '';
          return `<tr data-qd-ridx="${i}">` +
            `<td class="qd-k rhk hk rh-cell" data-qd-col="k"><span class="qd-k-txt">${esc(r.k)}</span></td>` +
            `<td class="qd-v rhv hv rh-cell" data-qd-col="v">` +
              `<div class="qd-v-line"><span class="qd-v-txt">${fmtUrlOrEsc(r.v)}</span>${chips}${attrsHtml}</div>` +
              `<span class="qd-row-acts">` +
                `<button type="button" class="qd-mini-btn" data-qd-cpv="${i}" data-tip="${esc(QI18N.t('bc.copy_value'))}">${ICONS.copy}</button>` +
                `<button type="button" class="qd-mini-btn" data-qd-cpl="${i}" data-tip="${esc(QI18N.t('df.copy_line'))}">${ICONS.text}</button>` +
              `</span>` +
            `</td></tr>`;
        }).join('') + `</tbody></table>`;
    }

    return {
      html: `<div class="reqhdr qd-tbl-wrap" data-qd-tkey="${cfg.key}">` +
        `<div class="reqhdr-bar"><span class="reqhdr-title qd-tbl-title">${esc(cfg.title)}</span>` +
        `<div class="qd-bar-right">${filterHtml}<div class="reqhdr-tools qd-tbl-tools">${tools.join('')}</div></div></div>` +
        `<div class="qd-tbl-scroll">${bodyHtml}</div></div>`,
      filtered,
    };
  }

  function bindStructuredTable(container, cfg, filtered, rerenderSide){
    const wrap = container.querySelector('.qd-tbl-wrap[data-qd-tkey="' + cfg.key + '"]');
    if(!wrap) return;
    const st = _tblState[cfg.key];
    const decCache = new WeakMap();

    const inp = wrap.querySelector('[data-qt-filter]');
    let timer = 0;
    if(inp){
      inp.addEventListener('input', () => {
        st.q = inp.value;
        clearTimeout(timer);
        timer = setTimeout(() => {
          const pos = inp.selectionStart;
          rerenderSide();
          const nextInp = container.querySelector('[data-qt-filter]');
          if(nextInp){
            nextInp.focus();
            if(typeof pos === 'number') nextInp.setSelectionRange(pos, pos);
          }
        }, 90);
      });
      inp.addEventListener('keydown', (e) => {
        if(e.key === 'Escape' && inp.value){
          e.stopPropagation();
          inp.value = '';
          inp.dispatchEvent(new Event('input', { bubbles: true }));
        }
      });
    }

    wrap.querySelectorAll('[data-qt]').forEach(btn => {
      btn.onclick = () => {
        const act = btn.getAttribute('data-qt');
        if(act === 'sort'){
          st.sortDir = nextSortDir(st.sortDir || 'none');
          if(cfg.key === 'reqHeaders') state.reqHdrSorted = st.sortDir !== 'none';
          if(cfg.key === 'respHeaders') state.respHdrSorted = st.sortDir !== 'none';
          rerenderSide();
        } else if(act === 'text'){
          st.mode = 'text';
          if(cfg.key === 'reqHeaders') state.reqHdrView = 'text';
          if(cfg.key === 'respHeaders') state.respHdrView = 'text';
          rerenderSide();
        } else if(act === 'table'){
          st.mode = 'table';
          if(cfg.key === 'reqHeaders') state.reqHdrView = 'table';
          if(cfg.key === 'respHeaders') state.respHdrView = 'table';
          rerenderSide();
        } else if(act === 'wrap'){
          st.wrap = !st.wrap;
          if(cfg.key === 'reqHeaders') state.reqHdrWrap = st.wrap;
          if(cfg.key === 'respHeaders') state.respHdrWrap = st.wrap;
          rerenderSide();
        } else if(act === 'copy'){
          const text = filtered.map(r => `${r.k}: ${r.v}`).join('\n');
          clickCopy(btn, text, QI18N.t('dv.copied_n_items', { n: filtered.length }));
        } else if(act === 'json'){
          const obj = {};
          filtered.forEach(r => {
            if(Object.prototype.hasOwnProperty.call(obj, r.k)){
              obj[r.k] = Array.isArray(obj[r.k]) ? obj[r.k].concat(r.v) : [obj[r.k], r.v];
            } else {
              obj[r.k] = r.v;
            }
          });
          clickCopy(btn, JSON.stringify(obj, null, 2), QI18N.t('df.copied_json'));
        }
      };
    });

    wrap.querySelectorAll('[data-qd-cpv]').forEach(btn => {
      btn.onclick = (e) => {
        e.stopPropagation();
        const r = filtered[Number(btn.getAttribute('data-qd-cpv'))];
        if(r) clickCopy(btn, r.v, QI18N.t('df.copied_value'));
      };
    });
    wrap.querySelectorAll('[data-qd-cpl]').forEach(btn => {
      btn.onclick = (e) => {
        e.stopPropagation();
        const r = filtered[Number(btn.getAttribute('data-qd-cpl'))];
        if(r) clickCopy(btn, `${r.k}: ${r.v}`, QI18N.t('df.copied_line'));
      };
    });

    wrap.querySelectorAll('.qd-dec-chip').forEach(btn => {
      btn.onclick = (e) => {
        e.stopPropagation();
        const tr = btn.closest('tr');
        const r = tr ? filtered[Number(tr.getAttribute('data-qd-ridx'))] : null;
        if(!r) return;
        let decs = decCache.get(tr);
        if(!decs){ decs = detectSmartDecodes(r.v); decCache.set(tr, decs); }
        toggleSmartDecodeBox(btn, decs);
      };
    });

    const tbl = wrap.querySelector('table.qd-table');
    if(tbl && window.QKVOverlay){
      tbl.addEventListener('click', (e) => {
        if(e.target.closest('.qd-mini-btn, .qd-dec-chip, .qd-dec-box')) return;
        const td = e.target.closest('td.rh-cell');
        if(!td) return;
        if(window.QKVOverlay.isOpen && window.QKVOverlay.isOpen() && window.QKVOverlay.anchor && window.QKVOverlay.anchor() === td) return;
        const tr = td.closest('tr');
        const r = tr ? filtered[Number(tr.getAttribute('data-qd-ridx'))] : null;
        if(!r) return;
        const isKey = td.getAttribute('data-qd-col') === 'k';
        const flagsHtml = (!isKey && r.attrs && r.attrs.length)
          ? r.attrs.map(a => `<span class="qd-sc-badge${a.sec ? ' sec' : ''}">${esc(a.text)}</span>`).join('')
          : '';
        window.QKVOverlay.openReadonly(td, isKey ? r.k : r.v, { flagsHtml });
      });
    }
  }

  // ==================== 6. 真正的交互式 JSON 树形查看器 ====================
  const JTREE_PAGE_SIZE = 100;
  let _jtreeCtxNode = null;
  let _jtreeMenuInit = false;

  function ensureJsonTreeMenu(){
    if(_jtreeMenuInit) return;
    _jtreeMenuInit = true;
    let m = $id('qdJsonMenu');
    if(!m){
      m = document.createElement('div');
      m.id = 'qdJsonMenu';
      m.className = 'colmenu';
      document.body.appendChild(m);
    }
    if(window.LAYER && typeof LAYER.reg === 'function'){
      LAYER.reg({
        id: 'qdJsonMenu',
        els: [() => $id('qdJsonMenu')],
        anchors: [],
        close: () => { const cur = $id('qdJsonMenu'); if(cur) cur.classList.remove('show'); _jtreeCtxNode = null; },
      });
    }
  }

  function openJsonTreeMenu(x, y, info){
    ensureJsonTreeMenu();
    const m = $id('qdJsonMenu');
    if(!m) return;
    _jtreeCtxNode = info;
    const decs = typeof info.value === 'string' ? detectSmartDecodes(info.value) : [];
    const items = [
      { id: 'path', label: QI18N.t('dv.copy_jsonpath') },
      info.key != null ? { id: 'key', label: QI18N.t('dv.copy_key') } : null,
      { id: 'val', label: QI18N.t('bc.copy_value') },
      { id: 'json', label: QI18N.t('dv.copy_fmt_json') },
      decs.length ? { sep: true } : null,
      decs.length ? { id: 'decode', label: QI18N.t('dv.copy_decode_res', { title: decs[0].title }) } : null,
      info.isContainer ? { sep: true } : null,
      info.isContainer ? { id: 'expandSub', label: QI18N.t('dv.expand_sub') } : null,
      info.isContainer ? { id: 'collapseSub', label: QI18N.t('dv.collapse_sub') } : null,
    ].filter(Boolean);

    m.innerHTML = items.map(it =>
      it.sep ? '<div class="sep"></div>' : `<div class="item mi" data-jt-act="${it.id}">${esc(it.label)}</div>`
    ).join('');

    m.querySelectorAll('.mi[data-jt-act]').forEach(el => {
      el.onclick = (e) => {
        e.stopPropagation();
        const act = el.getAttribute('data-jt-act');
        const cur = _jtreeCtxNode;
        m.classList.remove('show');
        if(window.LAYER && typeof LAYER.sync === 'function') LAYER.sync();
        if(!cur) return;
        if(act === 'path') copyText(cur.path, QI18N.t('dv.copied_jsonpath'));
        else if(act === 'key') copyText(String(cur.key), QI18N.t('dv.copied_key'));
        else if(act === 'val'){
          const s = (cur.value !== null && typeof cur.value === 'object') ? JSON.stringify(cur.value) : String(cur.value);
          copyText(s, QI18N.t('df.copied_value'));
        } else if(act === 'json'){
          copyText(JSON.stringify(cur.value, null, 2), QI18N.t('dv.copied_fmt_json'));
        } else if(act === 'decode' && decs.length){
          copyText(decs[0].text, QI18N.t('dv.copied_decode_res', { title: decs[0].title }));
        } else if(act === 'expandSub' && cur.onSub){
          cur.onSub(true);
        } else if(act === 'collapseSub' && cur.onSub){
          cur.onSub(false);
        }
      };
    });

    m.classList.add('show');
    const vw = window.innerWidth, vh = window.innerHeight;
    const rect = m.getBoundingClientRect();
    const lx = Math.max(8, Math.min(x, vw - rect.width - 8));
    const ly = Math.max(8, Math.min(y, vh - rect.height - 8));
    m.style.left = lx + 'px';
    m.style.top = ly + 'px';
    if(window.LAYER && typeof LAYER.sync === 'function') LAYER.sync();
  }

  function formatJsonPath(parentPath, key, isArrayItem){
    if(parentPath === '$'){
      if(isArrayItem) return `$[${key}]`;
      return /^[A-Za-z_$][A-Za-z0-9_$]*$/.test(key) ? `$.${key}` : `$[${JSON.stringify(key)}]`;
    }
    if(isArrayItem) return `${parentPath}[${key}]`;
    return /^[A-Za-z_$][A-Za-z0-9_$]*$/.test(key) ? `${parentPath}.${key}` : `${parentPath}[${JSON.stringify(key)}]`;
  }

  function countJsonNodes(val, limit){
    let n = 1;
    if(val && typeof val === 'object'){
      const arr = Array.isArray(val) ? val : Object.values(val);
      for(let i = 0; i < arr.length; i++){
        n += countJsonNodes(arr[i], limit - n);
        if(n >= limit) return limit;
      }
    }
    return n;
  }

  function nodeMatchesFilter(key, val, qLow){
    if(!qLow) return { self: false, any: true };
    const kHit = key != null && String(key).toLowerCase().includes(qLow);
    if(val === null || typeof val !== 'object'){
      const vHit = String(val).toLowerCase().includes(qLow);
      return { self: kHit || vHit, any: kHit || vHit };
    }
    if(kHit) return { self: true, any: true };
    const isArr = Array.isArray(val);
    const keys = isArr ? null : Object.keys(val);
    const len = isArr ? val.length : keys.length;
    for(let i = 0; i < len; i++){
      const ck = isArr ? i : keys[i];
      const cv = isArr ? val[i] : val[ck];
      if(nodeMatchesFilter(ck, cv, qLow).any) return { self: false, any: true };
    }
    return { self: false, any: false };
  }

  function mountJsonTree(host, rawText){
    const rawStr = String(rawText || '');
    const JTREE_DEFER_BYTES = 2 * 1024 * 1024;
    const JTREE_COMPACT_BYTES = 1024 * 1024;
    const JTREE_EXPAND_ALL_MAX = 2500;

    function buildAndRender(){
      let parsed = null;
      try{
        parsed = JSON.parse(rawStr);
      }catch(e){
        host.innerHTML = `<div class="qd-empty">${esc(QI18N.t('dv.invalid_json_tree'))}</div>`;
        return;
      }

      const totalEst = countJsonNodes(parsed, 10000);
      const countText = totalEst >= 10000 ? QI18N.t('dv.nodes_10k_plus') : QI18N.t('dv.n_nodes', { n: totalEst });
      let filterQ = '';
      let maxAutoDepth = rawStr.length > JTREE_COMPACT_BYTES ? 1 : 2;
      let renderBudget = Infinity;
      let budgetHit = false;

      host.innerHTML =
        `<div class="qd-jtree-wrap">` +
          `<div class="qd-jtree-bar">` +
            `<div class="qd-filter-box">${ICONS.search}` +
              `<input type="text" data-jt-filter="1" data-qsearch placeholder="${esc(QI18N.t('dv.filter_key_val_ph'))}" spellcheck="false">` +
            `</div>` +
            `<button type="button" class="btn sm" data-jt-act="expand2">${esc(QI18N.t('dv.expand_2'))}</button>` +
            `<button type="button" class="btn sm" data-jt-act="expandAll">${esc(QI18N.t('dp.expand_all'))}</button>` +
            `<button type="button" class="btn sm" data-jt-act="collapseAll">${esc(QI18N.t('dp.collapse_all'))}</button>` +
            `<span class="qd-jtree-meta">${countText}</span>` +
          `</div>` +
          `<div class="qd-jtree-scroll"></div>` +
        `</div>`;

      const scrollEl = host.querySelector('.qd-jtree-scroll');
      const filterInp = host.querySelector('[data-jt-filter]');

      function createNodeEl(key, val, path, depth, isArrItem, forceExpand){
        const qLow = filterQ.trim().toLowerCase();
        const match = qLow ? nodeMatchesFilter(key, val, qLow) : { self: false, any: true };
        if(!match.any) return null;

        const isObj = val !== null && typeof val === 'object';
        const isArr = Array.isArray(val);
        const entriesLen = isObj ? (isArr ? val.length : Object.keys(val).length) : 0;
        let expandedInit = isObj && (forceExpand !== undefined ? forceExpand : (qLow ? true : depth < maxAutoDepth));
        if(renderBudget !== Infinity){
          if(renderBudget <= 0){
            budgetHit = true;
            expandedInit = false;
          } else {
            renderBudget--;
          }
        }

        const nodeWrap = document.createElement('div');
        nodeWrap.className = 'qd-jn-wrap';

        const row = document.createElement('div');
        row.className = 'qd-jn-row' + (match.self ? ' hit' : '');
        row.dataset.path = path;

        const toggle = document.createElement('span');
        toggle.className = 'qd-jn-toggle' + (!isObj || !entriesLen ? ' leaf' : (expandedInit ? '' : ' collapsed'));
        toggle.innerHTML = ICONS.chevronDown;
        row.appendChild(toggle);

        if(key !== null){
          const kEl = document.createElement('span');
          kEl.className = 'qd-jn-key';
          kEl.textContent = isArrItem ? `[${key}]` : `"${key}"`;
          row.appendChild(kEl);
          const col = document.createElement('span');
          col.className = 'qd-jn-colon';
          col.textContent = ':';
          row.appendChild(col);
        }

        if(isObj){
          const openB = document.createElement('span');
          openB.className = 'qd-jn-brace';
          openB.textContent = isArr ? '[' : '{';
          row.appendChild(openB);
          const badge = document.createElement('span');
          badge.className = 'qd-jn-badge';
          badge.textContent = isArr ? QI18N.t('ms.n_items', { n: entriesLen }) : QI18N.t('dv.n_keys', { n: entriesLen });
          row.appendChild(badge);
          if(!entriesLen){
            const closeB = document.createElement('span');
            closeB.className = 'qd-jn-brace';
            closeB.textContent = isArr ? ']' : '}';
            row.appendChild(closeB);
          }
        } else {
          const vEl = document.createElement('span');
          vEl.className = 'qd-jn-val ' + (
            val === null ? 't-null' :
            typeof val === 'string' ? 't-str' :
            typeof val === 'number' ? 't-num' : 't-bool'
          );
          vEl.textContent = typeof val === 'string' ? JSON.stringify(val) : String(val);
          row.appendChild(vEl);
          if(typeof val === 'string'){
            const decs = detectSmartDecodes(val);
            if(decs.length){
              const span = document.createElement('span');
              span.innerHTML = renderSmartChipsHTML(decs);
              span.querySelectorAll('.qd-dec-chip').forEach(btn => {
                btn.onclick = (e) => { e.stopPropagation(); toggleSmartDecodeBox(btn, decs); };
              });
              row.appendChild(span);
            }
          }
        }

        // 悬停快捷复制动作
        const acts = document.createElement('span');
        acts.className = 'qd-jn-acts';
        acts.innerHTML =
          `<button type="button" class="qd-mini-btn" data-act="path" data-tip="${esc(QI18N.t('dv.copy_jsonpath'))} (${esc(path)})">${ICONS.path}</button>` +
          `<button type="button" class="qd-mini-btn" data-act="val" data-tip="${esc(QI18N.t('bc.copy_value'))}">${ICONS.copy}</button>`;
        acts.querySelector('[data-act="path"]').onclick = (e) => { e.stopPropagation(); clickCopy(e.currentTarget, path, QI18N.t('dv.copied_jsonpath')); };
        acts.querySelector('[data-act="val"]').onclick = (e) => {
          e.stopPropagation();
          clickCopy(e.currentTarget, isObj ? JSON.stringify(val, null, 2) : String(val), QI18N.t('df.copied_value'));
        };
        row.appendChild(acts);

        row.addEventListener('click', (e) => {
          if(e.target.closest('button')) return;
          scrollEl.querySelectorAll('.qd-jn-row.sel').forEach(r => r.classList.remove('sel'));
          row.classList.add('sel');
        });

        let childrenBox = null;
        let childrenRendered = false;
        let expanded = expandedInit;

        function populateChildren(subForce){
          if(!childrenBox){
            childrenBox = document.createElement('div');
            childrenBox.className = 'qd-jn-children';
            nodeWrap.appendChild(childrenBox);
          }
          childrenBox.innerHTML = '';
          childrenRendered = true;
          const keys = isArr ? null : Object.keys(val);
          const total = isArr ? val.length : keys.length;
          let cursor = 0;

          function appendChunk(limit){
            const frag = document.createDocumentFragment();
            const end = Math.min(total, cursor + limit);
            for(let i = cursor; i < end; i++){
              const ck = isArr ? i : keys[i];
              const cv = isArr ? val[i] : val[ck];
              const cPath = formatJsonPath(path, ck, isArr);
              const childEl = createNodeEl(ck, cv, cPath, depth + 1, isArr, subForce);
              if(childEl) frag.appendChild(childEl);
            }
            cursor = end;
            const oldMore = childrenBox.querySelector(':scope > .qd-jn-more');
            if(oldMore) oldMore.remove();
            childrenBox.appendChild(frag);
            if(cursor < total){
              const more = document.createElement('button');
              more.type = 'button';
              more.className = 'qd-jn-more';
              more.textContent = QI18N.t('dv.show_more_left', { n: total - cursor });
              more.onclick = () => appendChunk(JTREE_PAGE_SIZE);
              childrenBox.appendChild(more);
            }
          }
          appendChunk(JTREE_PAGE_SIZE);
        }

        function setExpanded(want, subForce){
          if(!isObj || !entriesLen) return;
          expanded = want;
          toggle.classList.toggle('collapsed', !expanded);
          const anim = (subForce === undefined) && !!window.QMOTION;
          if(expanded){
            if(!childrenRendered || subForce !== undefined) populateChildren(subForce);
            if(childrenBox){
              if(anim) QMOTION.animateHeight(childrenBox, true, { itemCount: entriesLen, maxItems: 40 });
              else childrenBox.style.display = '';
            }
          } else if(childrenBox){
            if(anim) QMOTION.animateHeight(childrenBox, false, { itemCount: entriesLen, maxItems: 40 });
            else childrenBox.style.display = 'none';
          }
        }

        toggle.onclick = (e) => { e.stopPropagation(); setExpanded(!expanded); };
        row.ondblclick = (e) => { if(isObj && entriesLen && !e.target.closest('button')) setExpanded(!expanded); };
        row.addEventListener('contextmenu', (e) => {
          e.preventDefault();
          e.stopPropagation();
          scrollEl.querySelectorAll('.qd-jn-row.sel').forEach(r => r.classList.remove('sel'));
          row.classList.add('sel');
          openJsonTreeMenu(e.clientX, e.clientY, {
            key,
            value: val,
            path,
            isContainer: isObj && entriesLen > 0,
            onSub: (exp) => {
              renderBudget = exp ? JTREE_EXPAND_ALL_MAX : Infinity;
              budgetHit = false;
              setExpanded(exp, exp);
              renderBudget = Infinity;
              if(budgetHit && typeof toast === 'function'){
                toast(QI18N.t('dv.expand_capped', { max: JTREE_EXPAND_ALL_MAX }));
              }
            },
          });
        });

        nodeWrap.appendChild(row);
        if(isObj && entriesLen && expanded){
          populateChildren(forceExpand);
        }
        return nodeWrap;
      }

      function renderTree(forceExpand){
        scrollEl.innerHTML = '';
        renderBudget = forceExpand === true ? JTREE_EXPAND_ALL_MAX : Infinity;
        budgetHit = false;
        const rootNode = createNodeEl(null, parsed, '$', 0, false, forceExpand);
        renderBudget = Infinity;
        if(!rootNode){
          scrollEl.innerHTML = `<div class="qd-empty">${esc(QI18N.t('dp.no_match_node'))}</div>`;
        } else {
          scrollEl.appendChild(rootNode);
          if(budgetHit && typeof toast === 'function'){
            toast(QI18N.t('dv.expand_capped', { max: JTREE_EXPAND_ALL_MAX }));
          }
        }
      }

      let filterTimer = 0;
      filterInp.addEventListener('input', () => {
        filterQ = filterInp.value;
        clearTimeout(filterTimer);
        filterTimer = setTimeout(() => renderTree(undefined), 120);
      });
      filterInp.addEventListener('keydown', (e) => {
        if(e.key === 'Escape' && filterInp.value){
          e.stopPropagation();
          filterInp.value = '';
          filterInp.dispatchEvent(new Event('input', { bubbles: true }));
        }
      });

      host.querySelector('[data-jt-act="expand2"]').onclick = () => { maxAutoDepth = 2; renderTree(undefined); };
      host.querySelector('[data-jt-act="expandAll"]').onclick = () => { maxAutoDepth = 32; renderTree(true); };
      host.querySelector('[data-jt-act="collapseAll"]').onclick = () => { maxAutoDepth = 0; renderTree(false); };

      renderTree(undefined);
    }

    if(rawStr.length > JTREE_DEFER_BYTES){
      const mb = (rawStr.length / (1024 * 1024)).toFixed(2);
      host.innerHTML =
        `<div class="qd-empty">` +
          `<div>${esc(QI18N.t('dv.big_json_tree', { mb: mb }))}</div>` +
          `<button type="button" class="btn sm primary" data-jt-build="1">${esc(QI18N.t('dv.build_json_tree'))}</button>` +
        `</div>`;
      const btn = host.querySelector('[data-jt-build="1"]');
      if(btn) btn.onclick = () => buildAndRender();
      return;
    }

    buildAndRender();
  }

  // ==================== 7. 虚拟滚动交互式 Hex 查看器 ====================
  const HEX_ROW_H = 22;
  const HEX_BUFFER = 20;

  function base64ToBytes(b64){
    if(!b64) return new Uint8Array(0);
    if(typeof bytesFromBase64 === 'function') return bytesFromBase64(b64);
    try{
      const bin = atob(String(b64));
      const arr = new Uint8Array(bin.length);
      for(let i = 0; i < bin.length; i++) arr[i] = bin.charCodeAt(i);
      return arr;
    }catch(_e){
      return new Uint8Array(0);
    }
  }

  function toByteArray(input){
    if(input instanceof Uint8Array) return input;
    const text = String(input || '');
    try{ return new TextEncoder().encode(text); }
    catch(_e){ return Uint8Array.from(Array.from(text).map(c => c.charCodeAt(0) & 0xff)); }
  }

  function mountHexViewer(host, input){
    const bytes = toByteArray(input);
    const total = bytes.length;
    if(!total){
      host.innerHTML = `<div class="qd-empty empty-hdr">${esc(QI18N.t('dv.no_bytes'))}</div>`;
      return;
    }

    const totalRows = Math.ceil(total / 16);
    let selStart = 0;
    let selEnd = 0;
    let hovIdx = -1;

    host.innerHTML =
      `<div class="qd-hex-wrap">` +
        `<div class="qd-hex-bar">` +
          `<span>${QI18N.t('dv.hex_summary_html', { bytes: total.toLocaleString(), compact: esc(fmtBytesCompact(total)), rows: totalRows.toLocaleString() })}</span>` +
          `<div class="qd-hex-goto"><span>${esc(QI18N.t('dv.goto_offset'))}</span>` +
            `<input type="text" data-hx-goto="1" placeholder="${esc(QI18N.t('dv.offset_ph'))}" spellcheck="false">` +
          `</div>` +
          `<button type="button" class="btn sm u-mla" data-hx-copy="sel">${esc(QI18N.t('dv.copy_sel_hex'))}</button>` +
          `<button type="button" class="btn sm" data-hx-copy="all">${esc(QI18N.t('dv.copy_all_hex'))}</button>` +
        `</div>` +
        `<div class="qd-hex-colhead"><span>${esc(QI18N.t('dv.offset'))}</span><span>00 01 02 03 04 05 06 07  08 09 0A 0B 0C 0D 0E 0F</span><span>ASCII</span></div>` +
        `<div class="qd-hex-scroll"><div class="qd-hex-spacer" style="height:${totalRows * HEX_ROW_H}px"><div class="qd-hex-window hex-view-inner"></div></div></div>` + // ssot-allow: 虚拟滚动动态占位高
        `<div class="qd-hex-inspector"></div>` +
      `</div>`;

    const scrollEl = host.querySelector('.qd-hex-scroll');
    const winEl = host.querySelector('.qd-hex-window');
    const insEl = host.querySelector('.qd-hex-inspector');
    const gotoInp = host.querySelector('[data-hx-goto]');

    function selRange(){
      return selStart <= selEnd ? [selStart, selEnd] : [selEnd, selStart];
    }

    function updateInspector(){
      const [a, b] = selRange();
      const len = b - a + 1;
      const b0 = bytes[a];
      const int8 = b0 > 127 ? b0 - 256 : b0;
      const bin = b0.toString(2).padStart(8, '0');
      const u16 = a + 1 < total ? ((bytes[a] << 8) | bytes[a + 1]) : null;
      const slice = bytes.subarray(a, Math.min(b + 1, a + 64));
      let utf8 = '';
      try{ utf8 = new TextDecoder('utf-8', { fatal: true }).decode(slice).replace(/[\r\n\t\x00-\x1f]/g, ' ').trim(); }catch(_e){}
      insEl.innerHTML =
        `<span class="qd-hex-ins-item">${QI18N.t('dv.offset_lbl_html', { hex: '0x' + a.toString(16).toUpperCase().padStart(8, '0'), dec: a })}</span>` +
        `<span class="qd-hex-ins-item">${QI18N.t('dv.sel_lbl_html', { len: len })}</span>` +
        `<span class="qd-hex-ins-item">Hex <b>0x${b0.toString(16).toUpperCase().padStart(2, '0')}</b></span>` +
        `<span class="qd-hex-ins-item">UInt8 <b>${b0}</b></span>` +
        `<span class="qd-hex-ins-item">Int8 <b>${int8}</b></span>` +
        `<span class="qd-hex-ins-item">Bin <b>${bin}</b></span>` +
        (u16 !== null ? `<span class="qd-hex-ins-item">UInt16(BE) <b>${u16}</b></span>` : '') +
        (utf8 ? `<span class="qd-hex-ins-item">UTF-8 <b>${esc(utf8.slice(0, 32))}</b></span>` : '');
    }

    function applyHighlightClasses(){
      const [a, b] = selRange();
      winEl.querySelectorAll('[data-bi]').forEach(el => {
        const idx = Number(el.getAttribute('data-bi'));
        el.classList.toggle('sel', idx >= a && idx <= b);
        el.classList.toggle('hov', idx === hovIdx);
      });
    }

    let lastStart = -1, lastEnd = -1;
    function renderWindow(force, initH){
      const st = initH != null ? 0 : scrollEl.scrollTop;
      const vh = initH != null ? initH : (scrollEl.clientHeight || 360);
      const startRow = Math.max(0, Math.floor(st / HEX_ROW_H) - HEX_BUFFER);
      const endRow = Math.min(totalRows, Math.ceil((st + vh) / HEX_ROW_H) + HEX_BUFFER);
      if(!force && startRow === lastStart && endRow === lastEnd) return;
      lastStart = startRow;
      lastEnd = endRow;

      const [a, b] = selRange();
      let html = '';
      for(let r = startRow; r < endRow; r++){
        const off = r * 16;
        const end = Math.min(total, off + 16);
        let hexHtml = '';
        let ascHtml = '';
        for(let i = 0; i < 16; i++){
          const idx = off + i;
          if(idx < end){
            const v = bytes[idx];
            const cls = (i === 7 ? ' gap' : '') + (v === 0 ? ' zero' : '') + (idx >= a && idx <= b ? ' sel' : '') + (idx === hovIdx ? ' hov' : '');
            hexHtml += `<span class="qd-hxb${cls}" data-bi="${idx}">${v.toString(16).toUpperCase().padStart(2, '0')}</span>`;
            const printable = v >= 0x20 && v <= 0x7e;
            const ch = printable ? esc(String.fromCharCode(v)) : '.';
            const aCls = (printable ? '' : ' np') + (idx >= a && idx <= b ? ' sel' : '') + (idx === hovIdx ? ' hov' : '');
            ascHtml += `<span class="qd-hxa${aCls}" data-bi="${idx}">${ch}</span>`;
          } else {
            hexHtml += `<span class="qd-hxb${i === 7 ? ' gap' : ''} u-vhide">00</span>`;
          }
        }
        html += `<div class="qd-hxrow hxrow"><span class="qd-hxoff hxoff">${off.toString(16).toUpperCase().padStart(8, '0')}</span>` +
          `<span class="qd-hxbytes hxbytes">${hexHtml}</span><span class="qd-hxascii hxascii">${ascHtml}</span></div>`;
      }
      winEl.style.transform = `translateY(${startRow * HEX_ROW_H}px)`;
      winEl.innerHTML = html;
    }

    let raf = 0;
    scrollEl.addEventListener('scroll', () => {
      if(raf) return;
      raf = requestAnimationFrame(() => { raf = 0; renderWindow(false); });
    });
    if(typeof ResizeObserver === 'function'){
      let lastH = 460;
      const hexRO = new ResizeObserver(() => {
        if(!scrollEl.isConnected){ hexRO.disconnect(); return; }
        const nh = scrollEl.clientHeight;
        if(nh > 0 && nh !== lastH){ lastH = nh; renderWindow(false); }
      });
      hexRO.observe(scrollEl);
    }

    winEl.addEventListener('mouseover', (e) => {
      const cell = e.target.closest('[data-bi]');
      const idx = cell ? Number(cell.getAttribute('data-bi')) : -1;
      if(idx !== hovIdx){ hovIdx = idx; applyHighlightClasses(); }
    });
    winEl.addEventListener('mouseleave', () => {
      if(hovIdx !== -1){ hovIdx = -1; applyHighlightClasses(); }
    });
    winEl.addEventListener('click', (e) => {
      const cell = e.target.closest('[data-bi]');
      if(!cell) return;
      const idx = Number(cell.getAttribute('data-bi'));
      if(e.shiftKey){ selEnd = idx; }
      else { selStart = idx; selEnd = idx; }
      applyHighlightClasses();
      updateInspector();
    });

    gotoInp.addEventListener('keydown', (e) => {
      if(e.key !== 'Enter') return;
      const raw = gotoInp.value.trim();
      const target = /^0x/i.test(raw) ? parseInt(raw, 16) : parseInt(raw, 10);
      if(!isFinite(target) || target < 0 || target >= total){
        if(typeof toast === 'function') toast(QI18N.t('dv.offset_oor', { max: '0x' + (total - 1).toString(16).toUpperCase() }));
        return;
      }
      selStart = target; selEnd = target;
      const row = Math.floor(target / 16);
      scrollEl.scrollTop = Math.max(0, row * HEX_ROW_H - 60);
      renderWindow(true);
      updateInspector();
    });

    host.querySelector('[data-hx-copy="sel"]').onclick = (e) => {
      const [a, b] = selRange();
      const out = [];
      for(let i = a; i <= b; i++) out.push(bytes[i].toString(16).toUpperCase().padStart(2, '0'));
      clickCopy(e.currentTarget, out.join(' '), QI18N.t('dv.copied_hex_bytes', { n: out.length }));
    };
    host.querySelector('[data-hx-copy="all"]').onclick = (e) => {
      const cap = Math.min(total, 256 * 1024);
      const out = [];
      for(let i = 0; i < cap; i++) out.push(bytes[i].toString(16).toUpperCase().padStart(2, '0'));
      clickCopy(e.currentTarget, out.join(' '), cap < total ? QI18N.t('dv.copied_hex_first', { size: fmtBytesCompact(cap) }) : QI18N.t('dv.copied_hex_all', { n: total }));
    };

    // 首次挂载按默认可视高渲染首屏，避免紧跟 host.innerHTML 后同步读 scrollEl.clientHeight 触发强制布局。
    renderWindow(true, 460);
    updateInspector();
  }

  Object.assign(_QD, {
    parseSetCookieMeta, renderStructuredTable, bindStructuredTable,
    mountJsonTree, base64ToBytes, toByteArray, mountHexViewer
  });
})();
