(function(){
  'use strict';
  const _QD = window._QDetail;
  const { ICONS, $id, clickCopy, fmtBytesCompact, base64ToBytes } = _QD;
  function currentViewKeyOf(...a){ return _QD.currentViewKeyOf.apply(this, a); }
  // ==================== 8. 多格式安全预览引擎（HTML / SVG / PDF / 媒体 / Markdown / 字体 / XML） ====================
  const _pvScriptAllow = new Set();
  const _pvObjUrls = {};
  const _pvFontFaces = {};

  function cleanupPreviewResources(side){
    const sides = side ? [String(side)] : ['req', 'resp'];
    sides.forEach(s => {
      const urls = _pvObjUrls[s];
      if(urls){
        while(urls.length){
          const u = urls.pop();
          try{ URL.revokeObjectURL(u); }catch(_e){}
        }
      }
      const ffs = _pvFontFaces[s];
      if(ffs){
        while(ffs.length){
          const ff = ffs.pop();
          try{ if(document.fonts) document.fonts.delete(ff); }catch(_e){}
        }
      }
    });
  }

  function trackObjUrl(side, blob){
    const s = String(side || 'resp');
    if(!_pvObjUrls[s]) _pvObjUrls[s] = [];
    const u = URL.createObjectURL(blob);
    _pvObjUrls[s].push(u);
    return u;
  }

  function previewExtOf(f){
    const raw = (f && (f.path || f.url)) || '';
    const clean = String(raw).split('?')[0].split('#')[0].toLowerCase();
    const dot = clean.lastIndexOf('.');
    return dot >= 0 ? clean.slice(dot) : '';
  }

  function detectPreviewKind(side, f){
    if(!f) return '';
    const isReq = side === 'req';
    const ct = String(isReq
      ? (f.reqContentType || (typeof headerVal === 'function' ? headerVal(f.reqHeaders, 'content-type') : '') || '')
      : (f.respContentType || (typeof headerVal === 'function' ? headerVal(f.respHeaders, 'content-type') : '') || '')
    ).toLowerCase();
    const body = String(isReq ? (f.reqBody || '') : (f.respBody || ''));
    const head = body.trimStart().slice(0, 260).toLowerCase();
    const ext = previewExtOf(f);

    if(/image\/svg\+xml/.test(ct) || ext === '.svg' || head.startsWith('<svg') || (/^<\?xml/.test(head) && head.includes('<svg'))){
      return 'svg';
    }
    if(/text\/html|application\/xhtml\+xml/.test(ct) || ext === '.html' || ext === '.htm' ||
       head.startsWith('<!doctype html') || head.startsWith('<html') || head.startsWith('<head') || head.startsWith('<body')){
      return 'html';
    }
    if(/application\/pdf/.test(ct) || ext === '.pdf' || head.startsWith('%pdf-')){
      return 'pdf';
    }
    if(/^audio\//.test(ct) || ['.mp3', '.wav', '.ogg', '.oga', '.flac', '.aac', '.m4a', '.opus'].includes(ext)){
      return 'audio';
    }
    if(/^video\//.test(ct) || ['.mp4', '.webm', '.ogv', '.mov', '.m4v'].includes(ext)){
      return 'video';
    }
    if(/text\/(x-)?markdown/.test(ct) || ext === '.md' || ext === '.markdown'){
      return 'markdown';
    }
    if(/^font\//.test(ct) || /font-(woff|ttf|otf|sfnt)|vnd\.ms-fontobject/.test(ct) || ['.woff2', '.woff', '.ttf', '.otf'].includes(ext)){
      return 'font';
    }
    if(/xml/.test(ct) || ['.xml', '.rss', '.atom', '.xhtml'].includes(ext) || head.startsWith('<?xml') || head.startsWith('<rss') || head.startsWith('<feed')){
      return 'xml';
    }
    return '';
  }

  function hasPreviewPayload(side, f){
    if(!f) return false;
    if(side === 'req'){
      return !!(f.reqBody || f._reqBytes || f.reqBodyBase64 || f.reqBodyRaw || f.reqBodyFile || f.reqBodySize > 0 || f.reqSize > 0);
    }
    if(f.pending) return false;
    return !!(f.respBody || f._respBytes || f.respBodyBase64 || f.respBodyFile || f.respBodySize > 0 || f.respSize > 0);
  }

  function previewStreamUrl(side, f){
    if(typeof flowApiBase === 'function'){
      const base = flowApiBase(f.id, typeof flowSource === 'function' ? flowSource(f) : '');
      return base + '/body/decoded' + (side === 'req' ? '?side=req' : '');
    }
    return `/api/flow/${encodeURIComponent(f.id)}/body/decoded` + (side === 'req' ? '?side=req' : '');
  }

  function previewFallbackBlobUrl(side, f, mime){
    const rawBytes = side === 'req' ? f._reqBytes : f._respBytes;
    if(rawBytes instanceof Uint8Array && rawBytes.length){
      return trackObjUrl(side, new Blob([rawBytes], { type: mime || 'application/octet-stream' }));
    }
    const b64 = side === 'req' ? (f.reqBodyBase64 || f.reqBodyRaw) : f.respBodyBase64;
    if(b64 && typeof bytesFromBase64 === 'function'){
      try{
        const bytes = bytesFromBase64(b64);
        return trackObjUrl(side, new Blob([bytes], { type: mime || 'application/octet-stream' }));
      }catch(_e){}
    }
    const txt = side === 'req' ? f.reqBody : f.respBody;
    if(txt){
      return trackObjUrl(side, new Blob([txt], { type: mime || 'text/plain;charset=utf-8' }));
    }
    return '';
  }

  function previewCharsetOf(ct){
    const m = String(ct || '').match(/charset\s*=\s*["']?([a-zA-Z0-9._-]+)/i);
    return m ? m[1] : 'utf-8';
  }

  function needsTextFetchForPreview(side, f){
    if(!f) return false;
    if(side === 'req'){
      if(f._largeReqPreviewLoaded) return false;
      const kept = Number(f.reqBodyKept || 0), total = Number(f.reqBodySize || 0);
      const partial = !!f.reqBodyOmitted || (kept > 0 && total > 0 && kept < total);
      return (!f.reqBody && !!(f.reqBodyFile || f.reqBodySize > 0)) || partial;
    }
    if(f._largeRespPreviewLoaded) return false;
    const kept = Number(f.respBodyKept || 0), total = Number(f.respBodySize || 0);
    const partial = !!f.respBodyOmitted || (kept > 0 && total > 0 && kept < total);
    return (!f.respBody && !!(f.respBodyFile || f.respBodySize > 0)) || partial;
  }

  async function ensurePreviewTextBody(side, f, ct){
    const flag = side === 'req' ? '_largeReqPreviewLoaded' : '_largeRespPreviewLoaded';
    if(!needsTextFetchForPreview(side, f)){
      return side === 'req' ? (f.reqBody || '') : (f.respBody || '');
    }
    try{
      const r = await fetch(previewStreamUrl(side, f), { cache: 'no-store' });
      if(!r.ok) throw new Error('HTTP ' + r.status);
      const buf = new Uint8Array(await r.arrayBuffer());
      const cs = previewCharsetOf(r.headers.get('Content-Type') || ct);
      let txt = '';
      try{ txt = new TextDecoder(cs).decode(buf); }
      catch(_e){ txt = new TextDecoder('utf-8').decode(buf); }
      if(side === 'req') f.reqBody = txt;
      else f.respBody = txt;
      f[flag] = true;
      return txt;
    }catch(_e){
      f[flag] = true;
      return side === 'req' ? (f.reqBody || '') : (f.respBody || '');
    }
  }

  function isLikelySpaShell(html){
    const s = String(html || '');
    if(!/<script\b/i.test(s)) return false;
    const stripped = s
      .replace(/<!--[\s\S]*?-->/g, '')
      .replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, '')
      .replace(/<style\b[^>]*>[\s\S]*?<\/style>/gi, '')
      .replace(/<noscript\b[^>]*>[\s\S]*?<\/noscript>/gi, '')
      .replace(/<[^>]+>/g, ' ')
      .replace(/\s+/g, ' ')
      .trim();
    return stripped.length < 40;
  }

  function prepareHtmlPreviewDoc(rawHtml, baseUrl){
    let doc = String(rawHtml || '');
    if(baseUrl && /^https?:\/\//i.test(baseUrl) && !/<base\b/i.test(doc)){
      const baseTag = `<base href="${esc(baseUrl)}" target="_blank">`;
      if(/<head\b[^>]*>/i.test(doc)){
        doc = doc.replace(/<head\b([^>]*)>/i, `<head$1>${baseTag}`);
      } else if(/<html\b[^>]*>/i.test(doc)){
        doc = doc.replace(/<html\b([^>]*)>/i, `<html$1><head>${baseTag}</head>`);
      } else {
        doc = baseTag + doc;
      }
    }
    return doc;
  }

  function openExternalUrlSafe(rawUrl){
    if(!rawUrl || !/^https?:\/\//i.test(rawUrl)) return;
    const base = typeof CORE === 'string' ? CORE : '';
    fetch(base + '/api/open-url', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ url: rawUrl }),
    }).then(r => r.json()).then(j => {
      if(!j || !j.ok) window.open(rawUrl, '_blank', 'noopener,noreferrer');
    }).catch(() => {
      window.open(rawUrl, '_blank', 'noopener,noreferrer');
    });
  }

  function renderMarkdownSafe(src){
    const lines = String(src || '').replace(/\r\n?/g, '\n').split('\n');
    const out = [];
    let i = 0;

    function safeUrl(u){
      const s = String(u || '').trim();
      if(/^(https?:|mailto:|#)/i.test(s)) return s;
      return '';
    }

    function inlineMd(text){
      const codeSpans = [];
      let s = String(text || '').replace(/`([^`]+)`/g, (_m, c) => {
        const idx = codeSpans.length;
        codeSpans.push(`<code>${esc(c)}</code>`);
        return `\x00CODE${idx}\x00`;
      });
      s = esc(s);
      s = s.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, (_m, alt, url) => {
        const u = safeUrl(url);
        return u ? `<img src="${esc(u)}" alt="${alt}">` : alt;
      });
      s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_m, label, url) => {
        const u = safeUrl(url);
        return u ? `<a href="${esc(u)}" target="_blank" rel="noopener noreferrer">${label}</a>` : label;
      });
      s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
      s = s.replace(/__([^_]+)__/g, '<strong>$1</strong>');
      s = s.replace(/\*([^*]+)\*/g, '<em>$1</em>');
      s = s.replace(/~~([^~]+)~~/g, '<del>$1</del>');
      s = s.replace(/\x00CODE(\d+)\x00/g, (_m, n) => codeSpans[Number(n)] || '');
      return s;
    }

    while(i < lines.length){
      const ln = lines[i];
      const fence = ln.match(/^```(\S*)\s*$/);
      if(fence){
        const lang = (fence[1] || '').trim();
        const codeLines = [];
        i++;
        while(i < lines.length && !/^```\s*$/.test(lines[i])){
          codeLines.push(lines[i]);
          i++;
        }
        i++;
        const rawCode = codeLines.join('\n');
        const hlCode = (typeof qhl === 'function') ? qhl(rawCode, lang || 'plain') : esc(rawCode);
        out.push(`<pre${lang ? ` data-lang="${esc(lang)}"` : ''}><code>${hlCode}</code></pre>`);
        continue;
      }
      if(!ln.trim()){ i++; continue; }
      const hm = ln.match(/^(#{1,6})\s+(.+?)\s*#*$/);
      if(hm){
        const lv = hm[1].length;
        out.push(`<h${lv}>${inlineMd(hm[2])}</h${lv}>`);
        i++; continue;
      }
      if(/^\s*([-*_])(?:\s*\1){2,}\s*$/.test(ln)){
        out.push('<hr>');
        i++; continue;
      }
      if(/^>\s?/.test(ln)){
        const qLines = [];
        while(i < lines.length && /^>\s?/.test(lines[i])){
          qLines.push(lines[i].replace(/^>\s?/, ''));
          i++;
        }
        out.push(`<blockquote><p>${qLines.map(inlineMd).join('<br>')}</p></blockquote>`);
        continue;
      }
      if(ln.includes('|') && i + 1 < lines.length && /^\s*\|?[\s:-]+\|[\s|:-]*$/.test(lines[i + 1])){
        const splitCells = (row) => row.trim().replace(/^\|/, '').replace(/\|$/, '').split('|').map(c => c.trim());
        const ths = splitCells(ln);
        i += 2;
        const bodyRows = [];
        while(i < lines.length && lines[i].includes('|') && lines[i].trim()){
          bodyRows.push(splitCells(lines[i]));
          i++;
        }
        out.push(
          `<table><thead><tr>${ths.map(c => `<th>${inlineMd(c)}</th>`).join('')}</tr></thead>` +
          `<tbody>${bodyRows.map(r => `<tr>${ths.map((_h, ci) => `<td>${inlineMd(r[ci] || '')}</td>`).join('')}</tr>`).join('')}</tbody></table>`
        );
        continue;
      }
      if(/^\s*[-*+]\s+/.test(ln)){
        const items = [];
        while(i < lines.length && /^\s*[-*+]\s+/.test(lines[i])){
          let item = lines[i].replace(/^\s*[-*+]\s+/, '');
          const chk = item.match(/^\[( |x|X)\]\s+(.*)$/);
          if(chk){
            const checked = chk[1].toLowerCase() === 'x';
            item = `<input type="checkbox" disabled${checked ? ' checked' : ''}> ` + inlineMd(chk[2]);
          } else {
            item = inlineMd(item);
          }
          items.push(`<li>${item}</li>`);
          i++;
        }
        out.push(`<ul>${items.join('')}</ul>`);
        continue;
      }
      if(/^\s*\d+\.\s+/.test(ln)){
        const items = [];
        while(i < lines.length && /^\s*\d+\.\s+/.test(lines[i])){
          items.push(`<li>${inlineMd(lines[i].replace(/^\s*\d+\.\s+/, ''))}</li>`);
          i++;
        }
        out.push(`<ol>${items.join('')}</ol>`);
        continue;
      }
      const pLines = [];
      while(i < lines.length && lines[i].trim() && !/^(#{1,6}\s|```|>|\s*[-*+]\s|\s*\d+\.\s|\s*([-*_])(?:\s*\1){2,}\s*$)/.test(lines[i])){
        pLines.push(lines[i]);
        i++;
      }
      out.push(`<p>${pLines.map(inlineMd).join('<br>')}</p>`);
    }
    return out.join('\n');
  }

  function mountXmlTree(host, xmlText){
    let doc = null;
    try{
      doc = new DOMParser().parseFromString(String(xmlText || ''), 'application/xml');
    }catch(_e){ doc = null; }
    const parseErr = doc ? doc.querySelector('parsererror') : null;
    if(!doc || !doc.documentElement || parseErr){
      const msg = parseErr ? (parseErr.textContent || QI18N.t('dp.xml_fmt_err')).trim().slice(0, 200) : QI18N.t('dp.xml_parse_unavail');
      host.innerHTML = `<div class="qd-preview-wrap"><div class="qd-preview-bar"><span class="qd-pv-badge warn">${esc(QI18N.t('dp.xml_parse_fail'))}</span></div><div class="qd-empty">${esc(msg)}</div></div>`;
      return;
    }

    const rootEl = doc.documentElement;
    let rssHtml = '';
    const rootTag = rootEl.tagName.toLowerCase();
    if(rootTag === 'rss' || rootTag === 'feed'){
      const titleEl = rootEl.querySelector('channel > title, title');
      const descEl = rootEl.querySelector('channel > description, subtitle');
      const items = rootEl.querySelectorAll('item, entry');
      if(titleEl || items.length){
        rssHtml = `<div class="qd-rss-card">` +
          `<div class="qd-rss-title">${esc((titleEl && titleEl.textContent) || QI18N.t('dp.rss_title'))}</div>` +
          (descEl && descEl.textContent ? `<div>${esc(descEl.textContent.trim().slice(0, 180))}</div>` : '') +
          `<div>${esc(QI18N.t('dp.rss_count', { n: items.length }))}</div></div>`;
      }
    }

    let filterQ = '';
    let maxDepth = 3;
    host.innerHTML =
      `<div class="qd-preview-wrap"><div class="qd-jtree-wrap">` +
        `<div class="qd-jtree-bar">` +
          `<div class="qd-filter-box">${ICONS.search}<input type="text" data-xt-filter="1" data-qsearch placeholder="${esc(QI18N.t('dp.xml_filter_ph'))}" spellcheck="false"></div>` +
          `<button type="button" class="btn sm" data-xt-act="expandAll">${esc(QI18N.t('dp.expand_all'))}</button>` +
          `<button type="button" class="btn sm" data-xt-act="collapseAll">${esc(QI18N.t('dp.collapse_all'))}</button>` +
          `<span class="qd-jtree-meta">${esc(QI18N.t('dp.xml_tree'))}</span>` +
        `</div>` +
        `<div class="qd-jtree-scroll"></div>` +
      `</div></div>`;

    const scrollEl = host.querySelector('.qd-jtree-scroll');
    const filterInp = host.querySelector('[data-xt-filter]');

    function xmlMatches(el, qLow){
      if(!qLow) return true;
      if(el.tagName.toLowerCase().includes(qLow)) return true;
      for(let i = 0; i < el.attributes.length; i++){
        const a = el.attributes[i];
        if(a.name.toLowerCase().includes(qLow) || a.value.toLowerCase().includes(qLow)) return true;
      }
      for(let c = el.firstChild; c; c = c.nextSibling){
        if(c.nodeType === 3 && (c.nodeValue || '').toLowerCase().includes(qLow)) return true;
        if(c.nodeType === 1 && xmlMatches(c, qLow)) return true;
      }
      return false;
    }

    function buildXmlNode(el, depth, forceExp){
      const qLow = filterQ.trim().toLowerCase();
      if(qLow && !xmlMatches(el, qLow)) return null;

      const childEls = Array.from(el.children || []);
      let directText = '';
      for(let c = el.firstChild; c; c = c.nextSibling){
        if((c.nodeType === 3 || c.nodeType === 4) && c.nodeValue) directText += c.nodeValue;
      }
      directText = directText.trim();
      const hasChildren = childEls.length > 0;
      const expandedInit = hasChildren && (forceExp !== undefined ? forceExp : (qLow ? true : depth < maxDepth));

      const wrap = document.createElement('div');
      wrap.className = 'qd-jn-wrap';
      const row = document.createElement('div');
      row.className = 'qd-jn-row';

      const toggle = document.createElement('span');
      toggle.className = 'qd-jn-toggle' + (!hasChildren ? ' leaf' : (expandedInit ? '' : ' collapsed'));
      toggle.innerHTML = ICONS.chevronDown;
      row.appendChild(toggle);

      const openLt = document.createElement('span');
      openLt.className = 'qd-xml-tag';
      openLt.textContent = '<';
      row.appendChild(openLt);

      const tagSpan = document.createElement('span');
      tagSpan.className = 'qd-xml-name';
      tagSpan.textContent = el.tagName;
      row.appendChild(tagSpan);

      for(let i = 0; i < el.attributes.length; i++){
        const a = el.attributes[i];
        const aEl = document.createElement('span');
        aEl.innerHTML = ` <span class="qd-xml-attr">${esc(a.name)}</span><span class="qd-xml-punct">=</span><span class="qd-xml-aval">"${esc(a.value)}"</span>`;
        row.appendChild(aEl);
      }

      const closeTag = document.createElement('span');
      closeTag.className = 'qd-xml-tag';
      closeTag.textContent = (hasChildren || directText) ? '>' : ' />';
      row.appendChild(closeTag);

      if(hasChildren){
        const badge = document.createElement('span');
        badge.className = 'qd-jn-badge';
        badge.textContent = QI18N.t('ms.n_items', { n: childEls.length });
        row.appendChild(badge);
      } else if(directText){
        const vEl = document.createElement('span');
        vEl.className = 'qd-jn-val t-str';
        vEl.textContent = directText;
        row.appendChild(vEl);
      }

      const acts = document.createElement('span');
      acts.className = 'qd-jn-acts';
      acts.innerHTML = `<button type="button" class="qd-mini-btn" data-act="cp" data-tip="${esc(QI18N.t('dp.copy_node'))}">${ICONS.copy}</button>`;
      acts.querySelector('[data-act="cp"]').onclick = (e) => {
        e.stopPropagation();
        clickCopy(e.currentTarget, new XMLSerializer().serializeToString(el), QI18N.t('dp.copied_xml_node'));
      };
      row.appendChild(acts);
      wrap.appendChild(row);

      let box = null;
      let expanded = expandedInit;
      function syncExp(want, subForce){
        if(!hasChildren) return;
        expanded = want;
        toggle.classList.toggle('collapsed', !expanded);
        const anim = (subForce === undefined) && !!window.QMOTION;
        if(expanded){
          if(!box || subForce !== undefined){
            if(!box){ box = document.createElement('div'); box.className = 'qd-jn-children'; wrap.appendChild(box); }
            box.innerHTML = '';
            if(directText){
              const tRow = document.createElement('div');
              tRow.className = 'qd-jn-row';
              tRow.innerHTML = `<span class="qd-jn-val t-str">${esc(directText)}</span>`;
              box.appendChild(tRow);
            }
            childEls.forEach(ch => {
              const cn = buildXmlNode(ch, depth + 1, subForce);
              if(cn) box.appendChild(cn);
            });
          }
          if(anim) QMOTION.animateHeight(box, true, { itemCount: childEls.length, maxItems: 40 });
          else box.style.display = '';
        } else if(box){
          if(anim) QMOTION.animateHeight(box, false, { itemCount: childEls.length, maxItems: 40 });
          else box.style.display = 'none';
        }
      }
      toggle.onclick = (e) => { e.stopPropagation(); syncExp(!expanded); };
      row.ondblclick = () => { if(hasChildren) syncExp(!expanded); };
      if(hasChildren && expanded) syncExp(true, forceExp);
      return wrap;
    }

    function paint(forceExp){
      scrollEl.innerHTML = rssHtml;
      const rootNode = buildXmlNode(rootEl, 0, forceExp);
      if(rootNode) scrollEl.appendChild(rootNode);
      else scrollEl.insertAdjacentHTML('beforeend', `<div class="qd-empty">${esc(QI18N.t('dp.no_match_node'))}</div>`);
    }

    let tm = 0;
    filterInp.addEventListener('input', () => {
      filterQ = filterInp.value;
      clearTimeout(tm);
      tm = setTimeout(() => paint(undefined), 120);
    });
    host.querySelector('[data-xt-act="expandAll"]').onclick = () => { maxDepth = 32; paint(true); };
    host.querySelector('[data-xt-act="collapseAll"]').onclick = () => { maxDepth = 0; paint(false); };
    paint(undefined);
  }

  async function mountPreviewViewer(host, side, f, opts){
    const o = opts || {};
    const scope = o.scope || side;
    cleanupPreviewResources(scope);
    const kind = detectPreviewKind(side, f);
    const isReq = side === 'req';
    const ct = String(isReq
      ? (f.reqContentType || (typeof headerVal === 'function' ? headerVal(f.reqHeaders, 'content-type') : '') || '')
      : (f.respContentType || (typeof headerVal === 'function' ? headerVal(f.respHeaders, 'content-type') : '') || '')
    );
    const fullUrl = typeof flowURL === 'function' ? flowURL(f) : (f.url || '');
    const flowKey = `${scope}:${f.id}:${typeof flowSource === 'function' ? flowSource(f) : ''}`;
    const stillActive = typeof o.isActive === 'function'
      ? () => host.isConnected && !!o.isActive()
      : () => host.isConnected && state._detailCache && state._detailCache.id === f.id && currentViewKeyOf(side, state._detailCache) === 'preview';

    if(!hasPreviewPayload(side, f)){
      const reason = (!isReq && typeof imgNoBytesReason === 'function') ? imgNoBytesReason(f) : QI18N.t('dp.no_preview_body');
      host.innerHTML = `<div class="qd-empty">${esc(reason)}</div>`;
      return;
    }

    // 文本类预览：HTML / SVG / Markdown / XML（支持懒加载完整正文）
    if(kind === 'html' || kind === 'svg' || kind === 'markdown' || kind === 'xml'){
      if(needsTextFetchForPreview(side, f)){
        host.innerHTML = `<div class="qd-empty">${esc(QI18N.t('dp.loading_preview'))}</div>`;
      }
      const bodyText = await ensurePreviewTextBody(side, f, ct);
      if(!stillActive()) return;
      if(!bodyText){
        const reason = (!isReq && typeof imgNoBytesReason === 'function') ? imgNoBytesReason(f) : QI18N.t('dp.body_empty_no_pv');
        host.innerHTML = `<div class="qd-empty">${esc(reason)}</div>`;
        return;
      }

      if(kind === 'html'){
        const allowScripts = _pvScriptAllow.has(flowKey);
        const spaShell = !allowScripts && isLikelySpaShell(bodyText);
        const doc = prepareHtmlPreviewDoc(bodyText, fullUrl);
        const sandboxVal = allowScripts
          ? 'allow-scripts allow-forms allow-popups allow-popups-to-escape-sandbox'
          : 'allow-popups allow-popups-to-escape-sandbox';

        host.innerHTML =
          `<div class="qd-preview-wrap">` +
            `<div class="qd-preview-bar">` +
              `<span class="qd-pv-badge ${allowScripts ? 'warn' : 'safe'}">${esc(allowScripts ? QI18N.t('dp.scripts_on') : QI18N.t('dp.safe_mode'))}</span>` +
              `<span class="qd-pv-meta">${esc(fmtBytesCompact(bodyText.length))}</span>` +
              `<div class="qd-pv-acts">` +
                `<button type="button" class="btn sm${allowScripts ? ' on' : ''}" data-pv-scripts="1">${esc(allowScripts ? QI18N.t('dp.disable_scripts') : QI18N.t('dp.allow_scripts'))}</button>` +
                `<button type="button" class="btn sm" data-pv-reload="1">${esc(QI18N.t('dp.refresh'))}</button>` +
                (/^https?:\/\//i.test(fullUrl) ? `<button type="button" class="btn sm" data-pv-open="1">${esc(QI18N.t('dp.open_browser'))}</button>` : '') +
              `</div>` +
            `</div>` +
            (spaShell ? `<div class="qd-preview-banner"><span>${esc(QI18N.t('dp.spa_banner'))}</span><button type="button" class="btn sm" data-pv-scripts="1">${esc(QI18N.t('dp.enable_script_pv'))}</button></div>` : '') +
            `<iframe class="qd-preview-frame" referrerpolicy="no-referrer"></iframe>` +
          `</div>`;
        const frame = host.querySelector('iframe.qd-preview-frame');
        frame.setAttribute('sandbox', sandboxVal);
        frame.srcdoc = doc;
        host.querySelectorAll('[data-pv-scripts]').forEach(b => {
          b.onclick = () => {
            if(_pvScriptAllow.has(flowKey)) _pvScriptAllow.delete(flowKey);
            else _pvScriptAllow.add(flowKey);
            mountPreviewViewer(host, side, f, o);
          };
        });
        host.querySelector('[data-pv-reload]')?.addEventListener('click', () => {
          frame.srcdoc = '';
          requestAnimationFrame(() => { frame.srcdoc = doc; });
        });
        host.querySelector('[data-pv-open]')?.addEventListener('click', () => openExternalUrlSafe(fullUrl));
        return;
      }

      if(kind === 'svg'){
        let svgSrc = bodyText;
        if(!/\bxmlns\s*=/.test(svgSrc)){
          svgSrc = svgSrc.replace(/<svg\b/i, '<svg xmlns="http://www.w3.org/2000/svg"');
        }
        const svgUrl = trackObjUrl(scope, new Blob([svgSrc], { type: 'image/svg+xml;charset=utf-8' }));
        let bgMode = 'check';
        let scale = 1;
        host.innerHTML =
          `<div class="qd-preview-wrap">` +
            `<div class="qd-preview-bar">` +
              `<span class="qd-pv-badge">${esc(QI18N.t('dp.svg_badge'))}</span>` +
              `<span class="qd-pv-meta" data-svg-dim>${esc(fmtBytesCompact(bodyText.length))}</span>` +
              `<div class="qd-pv-acts">` +
                `<button type="button" class="btn sm on" data-svg-bg="check">${esc(QI18N.t('dp.bg_check'))}</button>` +
                `<button type="button" class="btn sm" data-svg-bg="light">${esc(QI18N.t('dp.bg_light'))}</button>` +
                `<button type="button" class="btn sm" data-svg-bg="dark">${esc(QI18N.t('dp.bg_dark'))}</button>` +
                `<button type="button" class="btn sm" data-svg-zoom="-1">-</button>` +
                `<button type="button" class="btn sm" data-svg-zoom="0" data-svg-pct>100%</button>` +
                `<button type="button" class="btn sm" data-svg-zoom="1">+</button>` +
              `</div>` +
            `</div>` +
            `<div class="qd-preview-stage bg-check"><img class="qd-preview-svg-img" alt="${esc(QI18N.t('dp.svg_alt'))}" src="${svgUrl}"></div>` +
          `</div>`;
        const stage = host.querySelector('.qd-preview-stage');
        const img = host.querySelector('.qd-preview-svg-img');
        const pctBtn = host.querySelector('[data-svg-pct]');
        const dimEl = host.querySelector('[data-svg-dim]');
        img.onload = () => {
          if(img.naturalWidth && img.naturalHeight && dimEl){
            dimEl.textContent = `${img.naturalWidth} × ${img.naturalHeight} · ${fmtBytesCompact(bodyText.length)}`;
          }
        };
        img.onerror = () => {
          stage.innerHTML = `<div class="qd-empty">${esc(QI18N.t('dp.svg_fail'))}</div>`;
        };
        host.querySelectorAll('[data-svg-bg]').forEach(btn => {
          btn.onclick = () => {
            bgMode = btn.getAttribute('data-svg-bg');
            stage.className = `qd-preview-stage bg-${bgMode}`;
            host.querySelectorAll('[data-svg-bg]').forEach(x => x.classList.toggle('on', x === btn));
          };
        });
        host.querySelectorAll('[data-svg-zoom]').forEach(btn => {
          btn.onclick = () => {
            const d = Number(btn.getAttribute('data-svg-zoom'));
            scale = d === 0 ? 1 : Math.max(0.25, Math.min(4, +(scale + d * 0.25).toFixed(2)));
            img.style.transform = `scale(${scale})`;
            if(pctBtn) pctBtn.textContent = Math.round(scale * 100) + '%';
          };
        });
        return;
      }

      if(kind === 'markdown'){
        host.innerHTML =
          `<div class="qd-preview-wrap">` +
            `<div class="qd-preview-bar"><span class="qd-pv-badge">Markdown</span><span class="qd-pv-meta">${esc(fmtBytesCompact(bodyText.length))}</span></div>` +
            `<div class="qd-md-view">${renderMarkdownSafe(bodyText)}</div>` +
          `</div>`;
        return;
      }

      if(kind === 'xml'){
        mountXmlTree(host, bodyText);
        return;
      }
    }

    // 二进制流类预览：PDF / 音频 / 视频 / 字体
    const hasSpool = isReq ? !!f.reqBodyFile : !!f.respBodyFile;
    const hasMemBytes = isReq ? !!(f._reqBytes || f.reqBodyBase64 || f.reqBodyRaw || f.reqBody) : !!(f._respBytes || f.respBodyBase64 || f.respBody);
    const streamUrl = o.useBlobOnly
      ? previewFallbackBlobUrl(scope, f, ct)
      : ((hasSpool || (f.id && hasMemBytes)) ? previewStreamUrl(side, f) : previewFallbackBlobUrl(scope, f, ct));
    const sizeText = fmtBytesCompact(isReq ? (f.reqBodySize || f.reqSize) : (f.respBodySize || f.respSize));
    const triggerSave = () => {
      if(typeof o.onSave === 'function') o.onSave();
      else $id(isReq ? 'reqDown' : 'respDown')?.click();
    };

    if(!streamUrl){
      host.innerHTML = `<div class="qd-empty">${esc(QI18N.t('dp.no_bin_preview'))}</div>`;
      return;
    }

    if(kind === 'pdf'){
      host.innerHTML =
        `<div class="qd-preview-wrap">` +
          `<div class="qd-preview-bar">` +
            `<span class="qd-pv-badge">${esc(QI18N.t('dp.pdf_badge'))}</span>` +
            `<span class="qd-pv-meta">${esc(sizeText)}</span>` +
            `<div class="qd-pv-acts">` +
              (`<button type="button" class="btn sm" data-pv-save="1">${esc(QI18N.t('dp.save_as_btn'))}</button>`) +
              (/^https?:\/\//i.test(fullUrl) ? `<button type="button" class="btn sm" data-pv-open="1">${esc(QI18N.t('dp.open_browser'))}</button>` : '') +
            `</div>` +
          `</div>` +
          `<iframe class="qd-preview-frame qd-preview-pdf" src="${esc(streamUrl)}"></iframe>` +
        `</div>`;
      host.querySelector('[data-pv-open]')?.addEventListener('click', () => openExternalUrlSafe(fullUrl));
      host.querySelector('[data-pv-save]')?.addEventListener('click', triggerSave);
      return;
    }

    if(kind === 'audio' || kind === 'video'){
      const isVideo = kind === 'video';
      const icPlay = qSvg('ui_play', '');
      const icPause = qSvg('ui_pause', '');
      const icVol = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M11 5L6 9H3v6h3l5 4V5z"/><path d="M15.5 8.5a5 5 0 0 1 0 7M18.5 5.5a9 9 0 0 1 0 13"/></svg>';
      const icMute = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M11 5L6 9H3v6h3l5 4V5z"/><path d="M16 9.5l5 5M21 9.5l-5 5"/></svg>';
      const icFs = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M4 9V5.5A1.5 1.5 0 0 1 5.5 4H9M15 4h3.5A1.5 1.5 0 0 1 20 5.5V9M20 15v3.5a1.5 1.5 0 0 1-1.5 1.5H15M9 20H5.5A1.5 1.5 0 0 1 4 18.5V15"/></svg>';
      const ctrlHtml =
        `<div class="qmedia-ctrl">` +
          `<button type="button" class="qmedia-btn" data-qm-play data-tip="${esc(QI18N.t('dp.play_pause'))}" aria-label="${esc(QI18N.t('dp.play_pause'))}">${icPlay}</button>` +
          `<span class="qmedia-time" data-qm-time>00:00 / 00:00</span>` +
          `<input type="range" class="qrange qmedia-seek" data-qm-seek min="0" max="1000" step="1" value="0" aria-label="${esc(QI18N.t('dp.seek_aria'))}">` +
          `<button type="button" class="qmedia-btn" data-qm-mute data-tip="${esc(QI18N.t('dp.mute_toggle'))}" aria-label="${esc(QI18N.t('dp.mute_aria'))}">${icVol}</button>` +
          `<input type="range" class="qrange qmedia-vol" data-qm-vol min="0" max="1" step="0.05" value="1" aria-label="${esc(QI18N.t('dp.vol_aria'))}">` +
          `<button type="button" class="qmedia-rate" data-qm-rate data-tip="${esc(QI18N.t('dp.rate_tip'))}">1x</button>` +
          (isVideo ? `<button type="button" class="qmedia-btn" data-qm-fs data-tip="${esc(QI18N.t('dp.fs_tip'))}" aria-label="${esc(QI18N.t('dp.fs_aria'))}">${icFs}</button>` : '') +
        `</div>`;
      host.innerHTML =
        `<div class="qd-preview-wrap">` +
          `<div class="qd-preview-bar">` +
            `<span class="qd-pv-badge">${esc(isVideo ? QI18N.t('dp.video') : QI18N.t('dp.audio'))}</span>` +
            `<span class="qd-pv-meta" data-media-meta>${esc(ct.split(';')[0] || kind)} · ${esc(sizeText)}</span>` +
            `<div class="qd-pv-acts"><button type="button" class="btn sm" data-pv-save="1">${esc(QI18N.t('dp.save_as_btn'))}</button></div>` +
          `</div>` +
          `<div class="qd-preview-stage"><div class="qd-preview-media-box">` +
            `<div class="qmedia">` +
              (isVideo
                ? `<div class="qmedia-stage"><video preload="metadata" playsinline src="${esc(streamUrl)}"></video></div>${ctrlHtml}`
                : `<div class="qmedia-audio-card"><audio preload="metadata" src="${esc(streamUrl)}"></audio>${ctrlHtml}</div>`) +
            `</div>` +
          `</div></div>` +
        `</div>`;
      const media = host.querySelector(isVideo ? 'video' : 'audio');
      const metaEl = host.querySelector('[data-media-meta]');
      const playBtn = host.querySelector('[data-qm-play]');
      const timeEl = host.querySelector('[data-qm-time]');
      const seekEl = host.querySelector('[data-qm-seek]');
      const muteBtn = host.querySelector('[data-qm-mute]');
      const volEl = host.querySelector('[data-qm-vol]');
      const rateBtn = host.querySelector('[data-qm-rate]');
      const fsBtn = host.querySelector('[data-qm-fs]');
      const rates = [0.5, 1, 1.25, 1.5, 2];
      let rateIdx = 1, seeking = false;
      const fmtT = (sec) => {
        if(!isFinite(sec) || sec < 0) return '00:00';
        const s = Math.floor(sec), m = Math.floor(s / 60), r = s % 60;
        return String(m).padStart(2, '0') + ':' + String(r).padStart(2, '0');
      };
      const syncPlay = () => { if(playBtn) playBtn.innerHTML = media.paused ? icPlay : icPause; };
      const syncMute = () => {
        const muted = media.muted || media.volume === 0;
        if(muteBtn) muteBtn.innerHTML = muted ? icMute : icVol;
        if(volEl){ volEl.value = muted ? '0' : String(media.volume); if(window.QRANGE) QRANGE.sync(volEl); }
      };
      const syncTime = () => {
        const dur = isFinite(media.duration) ? media.duration : 0;
        const cur = isFinite(media.currentTime) ? media.currentTime : 0;
        if(timeEl) timeEl.textContent = `${fmtT(cur)} / ${fmtT(dur)}`;
        if(seekEl && !seeking){
          seekEl.value = dur > 0 ? String(Math.round((cur / dur) * 1000)) : '0';
          if(window.QRANGE) QRANGE.sync(seekEl);
        }
      };
      if(playBtn) playBtn.addEventListener('click', () => { if(media.paused) media.play().catch(()=>{}); else media.pause(); });
      if(isVideo) media.addEventListener('click', () => { if(media.paused) media.play().catch(()=>{}); else media.pause(); });
      if(seekEl){
        seekEl.addEventListener('pointerdown', () => { seeking = true; });
        seekEl.addEventListener('pointerup', () => { seeking = false; });
        seekEl.addEventListener('input', () => {
          const dur = isFinite(media.duration) ? media.duration : 0;
          if(dur > 0) media.currentTime = (Number(seekEl.value) / 1000) * dur;
          if(window.QRANGE) QRANGE.sync(seekEl);
        });
      }
      if(muteBtn) muteBtn.addEventListener('click', () => { media.muted = !media.muted; syncMute(); });
      if(volEl){
        volEl.addEventListener('input', () => {
          const v = Number(volEl.value);
          media.volume = v;
          media.muted = v === 0;
          syncMute();
        });
      }
      if(rateBtn){
        rateBtn.addEventListener('click', () => {
          rateIdx = (rateIdx + 1) % rates.length;
          media.playbackRate = rates[rateIdx];
          rateBtn.textContent = rates[rateIdx] + 'x';
        });
      }
      if(fsBtn && isVideo){
        fsBtn.addEventListener('click', () => {
          const stage = host.querySelector('.qmedia-stage') || media;
          if(document.fullscreenElement) document.exitFullscreen().catch(()=>{});
          else if(stage.requestFullscreen) stage.requestFullscreen().catch(()=>{});
        });
      }
      media.addEventListener('play', syncPlay);
      media.addEventListener('pause', syncPlay);
      media.addEventListener('ended', syncPlay);
      media.addEventListener('timeupdate', syncTime);
      media.addEventListener('loadedmetadata', () => {
        syncTime();
        if(!metaEl) return;
        const dur = isFinite(media.duration) ? `${media.duration.toFixed(1)}s` : '';
        const dim = (isVideo && media.videoWidth) ? `${media.videoWidth}×${media.videoHeight}` : '';
        metaEl.textContent = [ct.split(';')[0] || kind, dim, dur, sizeText].filter(Boolean).join(' · ');
      });
      media.addEventListener('error', () => {
        const box = host.querySelector('.qd-preview-media-box');
        if(box) box.innerHTML = `<div class="qd-empty">${esc(QI18N.t('dp.media_fail'))}</div>`;
      });
      syncPlay(); syncMute(); syncTime();
      host.querySelector('[data-pv-save]')?.addEventListener('click', triggerSave);
      return;
    }

    if(kind === 'font'){
      host.innerHTML =
        `<div class="qd-preview-wrap">` +
          `<div class="qd-preview-bar"><span class="qd-pv-badge">${esc(QI18N.t('dp.font_badge'))}</span><span class="qd-pv-meta">${esc(ct.split(';')[0] || 'font')} · ${esc(sizeText)}</span></div>` +
          `<div class="qd-empty">${esc(QI18N.t('dp.font_loading'))}</div>` +
        `</div>`;
      try{
        const r = await fetch(streamUrl, { cache: 'no-store' });
        if(!r.ok) throw new Error('HTTP ' + r.status);
        const buf = await r.arrayBuffer();
        if(!stillActive()) return;
        const fam = 'QingPreviewFont_' + Date.now() + '_' + Math.random().toString(36).slice(2, 6);
        const face = new FontFace(fam, buf);
        await face.load();
        if(!stillActive()) return;
        document.fonts.add(face);
        if(!_pvFontFaces[scope]) _pvFontFaces[scope] = [];
        _pvFontFaces[scope].push(face);

        const defaultTxt = 'The quick brown fox jumps over the lazy dog. 永和九年，岁在癸丑，0123456789'; // i18n-ignore: font specimen
        host.innerHTML =
          `<div class="qd-preview-wrap">` +
            `<div class="qd-preview-bar"><span class="qd-pv-badge">${esc(QI18N.t('dp.font_badge'))}</span><span class="qd-pv-meta">${esc(ct.split(';')[0] || 'font')} · ${esc(sizeText)}</span></div>` +
            `<div class="qd-font-view">` +
              `<div class="qd-font-controls">` +
                `<input type="text" data-font-txt value="${esc(defaultTxt)}" placeholder="${esc(QI18N.t('dp.font_txt_ph'))}">` +
                `<input type="range" class="qrange" data-font-sz min="12" max="64" value="28">` +
                `<span class="qd-pv-meta" data-font-sz-val>28px</span>` +
              `</div>` +
              `<div class="qd-font-sample" style="font-family:'${fam}', sans-serif;font-size:28px">${esc(defaultTxt)}</div>` + // ssot-allow: 动态字体预览
              `<div class="qd-font-grid" style="font-family:'${fam}', sans-serif">` + // ssot-allow: 动态字体预览
                [14, 18, 24, 36].map(sz =>
                  `<div class="qd-font-row"><span class="qd-font-sz">${sz}px</span><span class="qd-font-txt" style="font-size:${sz}px">ABCDEFGHIJKLMNOPQRSTUVWXYZ abcdefghijklmnopqrstuvwxyz 0123456789 中文测试</span></div>` // ssot-allow: font size // i18n-ignore: font specimen
                ).join('') +
              `</div>` +
            `</div>` +
          `</div>`;
        const inp = host.querySelector('[data-font-txt]');
        const rng = host.querySelector('[data-font-sz]');
        const szVal = host.querySelector('[data-font-sz-val]');
        const sample = host.querySelector('.qd-font-sample');
        inp.addEventListener('input', () => { sample.textContent = inp.value || ' '; });
        if(window.QRANGE) QRANGE.sync(rng);
        rng.addEventListener('input', () => {
          sample.style.fontSize = rng.value + 'px';
          if(szVal) szVal.textContent = rng.value + 'px';
          if(window.QRANGE) QRANGE.sync(rng);
        });
      }catch(err){
        if(!stillActive()) return;
        host.innerHTML = `<div class="qd-preview-wrap"><div class="qd-preview-bar"><span class="qd-pv-badge warn">${esc(QI18N.t('dp.font_load_fail'))}</span></div><div class="qd-empty">${esc((err && err.message) || QI18N.t('dp.font_bad_fmt'))}</div></div>`;
      }
      return;
    }

    host.innerHTML = `<div class="qd-empty">${esc(QI18N.t('dp.preview_unsupported'))}</div>`;
  }

  function mountImageViewer(host, opts){
    const o = opts || {};
    const scope = o.scope || 'restImg';
    cleanupPreviewResources(scope);

    const mime = String(o.mime || 'image/png').split(';')[0].trim() || 'image/png';
    let bytes = o.bytes instanceof Uint8Array ? o.bytes : (o.base64 ? base64ToBytes(o.base64) : new Uint8Array(0));
    if(!bytes.length){
      host.innerHTML = `<div class="qd-empty">${esc(QI18N.t('dp.no_img_bytes'))}</div>`;
      return;
    }

    const imgUrl = trackObjUrl(scope, new Blob([bytes], { type: mime }));
    const fmtLabel = mime.replace(/^image\//i, '').replace(/\+.*$/, '').toUpperCase() || 'IMG';
    const sizeText = fmtBytesCompact(o.size || bytes.length);

    let mode = 'fit';
    let zoom = 1;
    let deg = 0;
    let dx = 0;
    let dy = 0;
    let border = false;
    let bgMode = 'check';
    let natW = 0;
    let natH = 0;
    let stageW = 0;
    let stageH = 0;
    let ro = null;

    host.innerHTML =
      `<div class="qd-preview-wrap">` +
        `<div class="qd-preview-bar qd-img-bar">` +
          `<span class="qd-pv-badge">${esc(fmtLabel)}</span>` +
          `<span class="qd-pv-meta" data-img-dim>${esc(QI18N.t('dp.loading_ell'))} · ${esc(sizeText)}</span>` +
          `<span class="qd-pv-meta qd-img-pct" data-img-pct>100%</span>` +
          `<div class="qd-pv-acts">` +
            `<button type="button" class="btn sm on" data-img-bg="check" data-tip="${esc(QI18N.t('dp.img_bg_check_tip'))}">${esc(QI18N.t('dp.bg_check'))}</button>` +
            `<button type="button" class="btn sm" data-img-bg="light" data-tip="${esc(QI18N.t('dp.img_bg_light_tip'))}">${esc(QI18N.t('dp.bg_light'))}</button>` +
            `<button type="button" class="btn sm" data-img-bg="dark" data-tip="${esc(QI18N.t('dp.img_bg_dark_tip'))}">${esc(QI18N.t('dp.bg_dark'))}</button>` +
            `<button type="button" class="btn sm on" data-img-mode="fit" data-tip="${esc(QI18N.t('dp.img_fit_tip'))}">${esc(QI18N.t('dp.img_fit'))}</button>` +
            `<button type="button" class="btn sm" data-img-mode="actual" data-tip="${esc(QI18N.t('dp.img_actual_tip'))}">1:1</button>` +
            `<button type="button" class="btn sm" data-img-zoom="-1" data-tip="${esc(QI18N.t('dp.img_zoom_out'))}">-</button>` +
            `<button type="button" class="btn sm" data-img-zoom="1" data-tip="${esc(QI18N.t('dp.img_zoom_in'))}">+</button>` +
            `<button type="button" class="btn sm" data-img-rot="-90" data-tip="${esc(QI18N.t('dp.img_rot_l'))}">${qSvg('ic_action_rotate', 'qi u-flip-x')}</button>` +
            `<button type="button" class="btn sm" data-img-rot="90" data-tip="${esc(QI18N.t('dp.img_rot_r'))}">${qSvg('ic_action_rotate')}</button>` +
            `<button type="button" class="btn sm" data-img-bound="1" data-tip="${esc(QI18N.t('dp.img_bound_tip'))}">${esc(QI18N.t('dp.img_bound'))}</button>` +
            `<button type="button" class="btn sm" data-img-reset="1" data-tip="${esc(QI18N.t('dp.img_reset_tip'))}">${esc(QI18N.t('fx.reset'))}</button>` +
            (typeof o.onCopy === 'function' ? `<button type="button" class="btn sm" data-img-copy="1" data-tip="${esc(QI18N.t('df.copy_image'))}">${esc(QI18N.t('common.copy'))}</button>` : '') +
            (typeof o.onSave === 'function' ? `<button type="button" class="btn sm" data-img-save="1" data-tip="${esc(QI18N.t('dp.save_as_btn'))}">${esc(QI18N.t('common.save'))}</button>` : '') +
          `</div>` +
        `</div>` +
        `<div class="qd-preview-stage qd-img-stage bg-check">` +
          `<img class="qd-img-el" alt="${esc(QI18N.t('dp.img_alt'))}" src="${imgUrl}" draggable="false">` +
        `</div>` +
      `</div>`;

    const stage = host.querySelector('.qd-img-stage');
    const img = host.querySelector('.qd-img-el');
    const dimEl = host.querySelector('[data-img-dim]');
    const pctEl = host.querySelector('[data-img-pct]');

    const isRotated = () => ((deg % 180) + 180) % 180 === 90;
    const calcFitZoom = () => {
      if(!natW || !natH || !stageW || !stageH) return 1;
      const w = isRotated() ? natH : natW;
      const h = isRotated() ? natW : natH;
      return Math.max(0.05, Math.min(1, stageW / w, stageH / h));
    };
    const clampOffset = () => {
      if(!natW || !natH || !stageW || !stageH){ dx = 0; dy = 0; return; }
      const bw = (isRotated() ? natH : natW) * zoom;
      const bh = (isRotated() ? natW : natH) * zoom;
      const mx = Math.max(0, (bw - stageW) / 2);
      const my = Math.max(0, (bh - stageH) / 2);
      dx = Math.max(-mx, Math.min(mx, dx));
      dy = Math.max(-my, Math.min(my, dy));
    };
    const apply = () => {
      img.style.transform = `translate(${dx}px, ${dy}px) rotate(${deg}deg) scale(${zoom})`;
      img.classList.toggle('bordered', border);
      const pct = Math.round(zoom * 100);
      if(pctEl) pctEl.textContent = (mode === 'fit' && zoom < 0.999) ? `${QI18N.t('dp.img_fit')} · ${pct}%` : `${pct}%`;
      host.querySelectorAll('[data-img-mode]').forEach(b => b.classList.toggle('on', b.getAttribute('data-img-mode') === mode));
      const bb = host.querySelector('[data-img-bound]');
      if(bb) bb.classList.toggle('on', border);
    };
    const setMode = (nextMode) => {
      mode = nextMode;
      zoom = mode === 'fit' ? calcFitZoom() : 1;
      dx = 0;
      dy = 0;
      clampOffset();
      apply();
    };
    const zoomBy = (k, anchor) => {
      if(!natW) return;
      const rect = stage.getBoundingClientRect();
      const cx = rect.left + rect.width / 2;
      const cy = rect.top + rect.height / 2;
      const px = anchor ? anchor.x : cx;
      const py = anchor ? anchor.y : cy;
      const z2 = Math.min(16, Math.max(0.05, zoom * k));
      const ratio = z2 / zoom;
      if(!isFinite(ratio) || ratio === 1) return;
      dx += (1 - ratio) * (px - cx - dx);
      dy += (1 - ratio) * (py - cy - dy);
      zoom = z2;
      mode = 'custom';
      clampOffset();
      apply();
    };
    const measureStage = () => {
      const r = stage.getBoundingClientRect();
      stageW = Math.max(0, r.width - 28);
      stageH = Math.max(0, r.height - 28);
    };

    img.onload = () => {
      natW = img.naturalWidth || 0;
      natH = img.naturalHeight || 0;
      if(dimEl) dimEl.textContent = `${natW} × ${natH} · ${sizeText}`;
      measureStage();
      setMode('fit');
    };
    img.onerror = () => {
      if(ro){ ro.disconnect(); ro = null; }
      stage.innerHTML = `<div class="qd-empty">${esc(QI18N.t('dp.img_decode_fail'))}</div>`;
    };

    if(typeof ResizeObserver === 'function'){
      ro = new ResizeObserver(() => {
        if(!stage.isConnected){ ro.disconnect(); ro = null; return; }
        measureStage();
        if(mode === 'fit'){
          zoom = calcFitZoom();
          dx = 0;
          dy = 0;
          apply();
        } else {
          clampOffset();
          apply();
        }
      });
      ro.observe(stage);
    }

    stage.addEventListener('wheel', (e) => {
      if(!natW) return;
      e.preventDefault();
      const factor = e.deltaY < 0 ? 1.18 : 1 / 1.18;
      zoomBy(factor, { x: e.clientX, y: e.clientY });
    }, { passive: false });

    stage.addEventListener('dblclick', () => {
      if(!natW) return;
      setMode(mode === 'fit' ? 'actual' : 'fit');
    });

    stage.addEventListener('mousedown', (e) => {
      if(e.button !== 0 || !natW) return;
      e.preventDefault();
      const sx = e.clientX, sy = e.clientY, ox = dx, oy = dy;
      stage.classList.add('dragging');
      const onMove = (mv) => {
        dx = ox + (mv.clientX - sx);
        dy = oy + (mv.clientY - sy);
        clampOffset();
        apply();
      };
      const onUp = () => {
        stage.classList.remove('dragging');
        document.removeEventListener('mousemove', onMove);
        document.removeEventListener('mouseup', onUp);
      };
      document.addEventListener('mousemove', onMove);
      document.addEventListener('mouseup', onUp);
    });

    host.querySelectorAll('[data-img-bg]').forEach(btn => {
      btn.onclick = () => {
        bgMode = btn.getAttribute('data-img-bg');
        stage.className = `qd-preview-stage qd-img-stage bg-${bgMode}`;
        host.querySelectorAll('[data-img-bg]').forEach(x => x.classList.toggle('on', x === btn));
      };
    });
    host.querySelectorAll('[data-img-mode]').forEach(btn => {
      btn.onclick = () => setMode(btn.getAttribute('data-img-mode'));
    });
    host.querySelectorAll('[data-img-zoom]').forEach(btn => {
      btn.onclick = () => zoomBy(Number(btn.getAttribute('data-img-zoom')) > 0 ? 1.25 : 0.8);
    });
    host.querySelectorAll('[data-img-rot]').forEach(btn => {
      btn.onclick = () => {
        deg = (deg + Number(btn.getAttribute('data-img-rot')) + 360) % 360;
        if(mode === 'fit'){ zoom = calcFitZoom(); dx = 0; dy = 0; }
        clampOffset();
        apply();
      };
    });
    host.querySelector('[data-img-bound]')?.addEventListener('click', () => { border = !border; apply(); });
    host.querySelector('[data-img-reset]')?.addEventListener('click', () => {
      deg = 0; border = false; bgMode = 'check';
      stage.className = 'qd-preview-stage qd-img-stage bg-check';
      host.querySelectorAll('[data-img-bg]').forEach(x => x.classList.toggle('on', x.getAttribute('data-img-bg') === 'check'));
      setMode('fit');
    });
    host.querySelector('[data-img-copy]')?.addEventListener('click', () => o.onCopy(bytes, mime));
    host.querySelector('[data-img-save]')?.addEventListener('click', () => o.onSave());
  }

  Object.assign(_QD, {
    cleanupPreviewResources, detectPreviewKind, mountXmlTree,
    mountPreviewViewer, mountImageViewer
  });
})();
