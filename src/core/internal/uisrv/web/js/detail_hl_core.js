/* 详情正文语法高亮核心纯函数真源（无 DOM 依赖，主线程 <script> 与 Worker importScripts 共用，M6）。 */
(function(root){
  'use strict';

  // 语义语言名 → highlight.js 语法名（hljs 没有独立 jsx/toml：jsx 归 javascript，toml 归 ini）
  const QHL_LANG = {
    json:'json', xml:'xml', html:'xml', htm:'xml', css:'css',
    js:'javascript', javascript:'javascript', ts:'typescript', typescript:'typescript', jsx:'javascript',
    yaml:'yaml', yml:'yaml', graphql:'graphql', gql:'graphql', http:'http',
    bash:'bash', shell:'bash', sh:'bash', zsh:'bash',
    python:'python', py:'python', go:'go', java:'java', c:'c', h:'c', cpp:'cpp', php:'php',
    kt:'kotlin', kotlin:'kotlin',
    csharp:'csharp', cs:'csharp', ruby:'ruby', rb:'ruby', sql:'sql', ini:'ini', toml:'ini',
    protobuf:'protobuf', proto:'protobuf',
    markdown:'markdown', md:'markdown', diff:'diff', plain:'plain', text:'plain', txt:'plain'
  };

  // highlightAuto 的候选集合：不含 http（否则任意文本都可能被判成报文并整片上色）
  const QHL_AUTO = ['json','xml','css','javascript','typescript','yaml','graphql','bash','python',
    'go','java','c','cpp','csharp','kotlin','ruby','php','sql','ini','markdown','diff'];
  const QHL_RELEVANCE_MIN = 5;      // 低于这个分数就当纯文本（hljs 官方文档建议的经验值）
  const QHL_AUTO_MAX = 16 * 1024;   // auto 要跟 21 个语法打分，大文本不划算
  const QHL_LINE_MAX = 20000;       // 单行字符上限（超过不着色，对齐 VS Code maxTokenizationLineLength）
  const QHL_GIANT_TOKEN_RE = /[A-Za-z0-9_$.-]{4096,}/;

  function _esc(s){
    if(typeof root.esc === 'function') return root.esc(s);
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;') // ssot-allow: Worker 线程无 DOM/core_icons_state 时的唯一纯函数兜底转义
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  function qhlGiantToken(s){ return QHL_GIANT_TOKEN_RE.test(String(s == null ? '' : s)); }

  function qhlLineAbnormal(line){
    const ln = String(line == null ? '' : line);
    return ln.length > QHL_LINE_MAX || qhlGiantToken(ln);
  }

  function qhlHasAbnormalLine(src){
    const parts = String(src == null ? '' : src).split('\n');
    for(let i = 0; i < parts.length; i++) if(qhlLineAbnormal(parts[i])) return true;
    return false;
  }

  function qhlLangOf(lang){
    const g = QHL_LANG[String(lang || '').toLowerCase()];
    if(!g || g === 'plain' || typeof root.hljs === 'undefined' || !root.hljs.getLanguage(g)) return '';
    return g;
  }

  // 把 hljs 输出的 HTML 按 \n 切成行：换行处先关掉未闭合 span、下一行按栈重开
  function qhlSplitLines(html){
    const out = [];
    let cur = '';
    const stack = [];
    let i = 0;
    const n = html.length;
    while(i < n){
      const ch = html[i];
      if(ch === '\n'){
        for(let k = stack.length - 1; k >= 0; k--) cur += '</span>';
        out.push(cur);
        cur = '';
        for(let k = 0; k < stack.length; k++) cur += '<span class="' + stack[k] + '">';
        i++;
        continue;
      }
      if(ch === '<'){
        const end = html.indexOf('>', i);
        if(end < 0){ cur += _esc(html.slice(i)); break; }
        const tag = html.slice(i, end + 1);
        if(tag === '</span>'){
          if(stack.length) stack.pop();
          cur += tag;
        } else if(/^<span\b/i.test(tag)){
          const m = /class="([^"]*)"/.exec(tag);
          stack.push(m ? m[1] : '');
          cur += tag;
        } else {
          cur += tag;
        }
        i = end + 1;
        continue;
      }
      cur += ch;
      i++;
    }
    out.push(cur);
    return out;
  }

  function qhlPlain(src){ return String(src == null ? '' : src).split('\n').map(_esc); }

  function qhlHdrLine(line){
    const m = /^([A-Za-z0-9!#$%&'*+.^_`|~-]+)(\s*:)([\s\S]*)$/.exec(String(line));
    if(!m) return _esc(line);
    return '<span class="hljs-attribute">' + _esc(m[1]) + '</span>' + _esc(m[2]) + _esc(m[3]);
  }

  // 自动识别：分数够高才上色，否则原样返回纯文本
  function qhlAutoLines(src){
    if(typeof root.hljs === 'undefined' || typeof root.hljs.highlightAuto !== 'function') return qhlPlain(src);
    if(src.length > QHL_AUTO_MAX) return qhlPlain(src);
    try{
      const r = root.hljs.highlightAuto(src, QHL_AUTO);
      if(!r || !r.language || r.language === 'plaintext' || (r.relevance || 0) < QHL_RELEVANCE_MIN) return qhlPlain(src);
      return qhlSplitLines(r.value);
    }catch(_e){ return qhlPlain(src); }
  }

  // 按行降级：正常行连续成块后照常分词（保住块内上下文），异常行单独转义；行数恒等。
  function qhlLinesSplitAbnormal(src, lang){
    const parts = String(src == null ? '' : src).split('\n');
    const lk = String(lang == null ? '' : lang).toLowerCase();
    const out = [];
    let buf = [];
    const flush = function(){
      if(!buf.length) return;
      const block = buf.join('\n');
      buf = [];
      if(lk === 'hdr'){ const ls = block.split('\n'); for(let i = 0; i < ls.length; i++) out.push(qhlHdrLine(ls[i])); return; }
      if(lk === 'auto'){ const ls = qhlAutoLines(block); for(let i = 0; i < ls.length; i++) out.push(ls[i]); return; }
      const g = qhlLangOf(lang);
      if(!g || typeof root.hljs === 'undefined' || typeof root.hljs.highlight !== 'function'){
        const ls = block.split('\n'); for(let i = 0; i < ls.length; i++) out.push(_esc(ls[i])); return;
      }
      let ls;
      try{ ls = qhlSplitLines(root.hljs.highlight(block, { language: g, ignoreIllegals: true }).value); }
      catch(_e){ ls = block.split('\n').map(_esc); }
      for(let i = 0; i < ls.length; i++) out.push(ls[i]);
    };
    for(let i = 0; i < parts.length; i++){
      if(qhlLineAbnormal(parts[i])){ flush(); out.push(_esc(parts[i])); }
      else buf.push(parts[i]);
    }
    flush();
    return out.length ? out : [''];
  }

  function qhlLines(code, lang){
    const src = String(code == null ? '' : code);
    if(qhlHasAbnormalLine(src)) return qhlLinesSplitAbnormal(src, lang);
    const lk = String(lang || '').toLowerCase();
    if(lk === 'hdr') return src.split('\n').map(qhlHdrLine);
    if(lk === 'auto') return qhlAutoLines(src);
    const g = qhlLangOf(lang);
    if(!g || typeof root.hljs === 'undefined' || typeof root.hljs.highlight !== 'function') return qhlPlain(src);
    try{
      return qhlSplitLines(root.hljs.highlight(src, { language: g, ignoreIllegals: true }).value);
    }catch(_e){ return qhlPlain(src); }
  }

  function qhl(code, lang){ return qhlLines(code, lang).join('\n'); }

  // 去掉 BOM 与常见的反 XSSI 前缀后再做内容嗅探（Google 系接口会在 JSON 前垫 )]}'）。
  function bodySniffHead(s){
    return String(s == null ? '' : s)
      .replace(/^\uFEFF/, '')
      .replace(/^\s*(?:\)\]\}'\s*|for\s*\(\s*;\s*;\s*\)\s*;|while\s*\(\s*1\s*\)\s*;)/, '')
      .replace(/^\s+/, '');
  }

  const api = {
    QHL_LANG: QHL_LANG,
    QHL_AUTO: QHL_AUTO,
    QHL_RELEVANCE_MIN: QHL_RELEVANCE_MIN,
    QHL_AUTO_MAX: QHL_AUTO_MAX,
    QHL_LINE_MAX: QHL_LINE_MAX,
    QHL_GIANT_TOKEN_RE: QHL_GIANT_TOKEN_RE,
    qhlGiantToken: qhlGiantToken,
    qhlLineAbnormal: qhlLineAbnormal,
    qhlHasAbnormalLine: qhlHasAbnormalLine,
    qhlLangOf: qhlLangOf,
    qhlSplitLines: qhlSplitLines,
    qhlPlain: qhlPlain,
    qhlHdrLine: qhlHdrLine,
    qhlAutoLines: qhlAutoLines,
    qhlLinesSplitAbnormal: qhlLinesSplitAbnormal,
    qhlLines: qhlLines,
    qhl: qhl,
    bodySniffHead: bodySniffHead
  };
  root.QHLCore = api;
  for(const k in api){
    if(Object.prototype.hasOwnProperty.call(api, k)) root[k] = api[k];
  }
})(typeof globalThis !== 'undefined' ? globalThis : self);
