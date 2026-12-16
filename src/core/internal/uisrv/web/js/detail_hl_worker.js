/* 详情正文语法高亮与 JSON 格式化专用 Web Worker（单例复用，空闲零唤醒；核心算法复用 detail_hl_core.js）。 */
(function(){
  'use strict';

  try{
    importScripts('/hljs.bundle.js', '/web/js/detail_hl_core.js');
  }catch(_e){}

  self.onmessage = function(ev){
    const msg = ev && ev.data;
    if(!msg || !msg.id) return;
    const core = self.QHLCore;
    if(!core){
      self.postMessage({ id: msg.id, ok: false, err: 'QHLCore unavailable' });
      return;
    }
    try{
      if(msg.op === 'hl'){
        const lines = core.qhlLines(msg.code || '', msg.lang || 'plain');
        self.postMessage({ id: msg.id, ok: true, lines: lines });
        return;
      }
      if(msg.op === 'jsonPrettyHl'){
        const raw = String(msg.text || '');
        let isJson = false;
        let pretty = raw;
        const head = core.bodySniffHead(raw).trim();
        if(head){
          try{
            const obj = JSON.parse(head);
            pretty = JSON.stringify(obj, null, 2);
            isJson = true;
          }catch(_e){}
        }
        const maxLen = Number(msg.maxLen) || 0;
        const src = (maxLen > 0 && pretty.length > maxLen) ? pretty.slice(0, maxLen) : pretty;
        const lines = msg.doHl === false ? core.qhlPlain(src) : core.qhlLines(src, 'json');
        self.postMessage({
          id: msg.id,
          ok: true,
          isJson: isJson,
          prettyLen: pretty.length,
          clipped: maxLen > 0 && pretty.length > maxLen,
          rawLines: src.split('\n'),
          lines: lines
        });
        return;
      }
      self.postMessage({ id: msg.id, ok: false, err: 'unknown op' });
    }catch(err){
      self.postMessage({ id: msg.id, ok: false, err: (err && err.message) || String(err) });
    }
  };
})();
