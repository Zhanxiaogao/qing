// ==================== 响应体「图片」查看器 ====================
// 图片查看器交互设计要点：
// · 字节来源：完整 respBodyBase64 → /api/flow/{id}/body/decoded（落盘 + 按 Content-Encoding 解码）→ 说明态
// · 一律 blob URL + img.decode：data URL 会多一份 base64 常驻，且解码失败拿不到原因
// · 9 个按钮：缩小 / 放大 / 原始大小 / 适应窗口 / 左旋 / 右旋 / 显示边界 / 重置 / 另存为
// · 「显示边界」在图片外沿绘制 1px 边框，不影响 1:1 原始像素尺寸
const IMG_KIND = { jpeg:'JPG', jpg:'JPG', png:'PNG', gif:'GIF', webp:'WebP', bmp:'BMP',
                   svg:'SVG', 'svg+xml':'SVG', ico:'ICO', avif:'AVIF', tiff:'TIFF', heic:'HEIC' };
const IMG_EXT  = { jpeg:'jpg', jpg:'jpg', png:'png', gif:'gif', webp:'webp', bmp:'bmp',
                   svg:'svg', 'svg+xml':'svg', ico:'ico', avif:'avif', tiff:'tiff' };
const IMG_FULL_AUTO_MAX = 16 * 1024 * 1024;   // ≤16MB 自动拉完整图；更大的点一下再拉
const IMG_CACHE_MAX = 3;                       // 完整图缓存最近 3 张
function respImageSub(f){
  const ct = String(f.respContentType || headerVal(f.respHeaders, 'content-type') || '');
  return (ct.split('/')[1] || '').split(';')[0].trim().toLowerCase();
}
function imageKindLabel(f){
  const sub = respImageSub(f);
  if(IMG_KIND[sub]) return IMG_KIND[sub];
  const m = /\.([a-z0-9]+)(?:$|[?#])/i.exec(f.path || f.url || '');
  if(m && IMG_KIND[m[1].toLowerCase()]) return IMG_KIND[m[1].toLowerCase()];
  return sub ? sub.toUpperCase() : 'IMG';
}
function respImageMime(f){
  const ct = String(f.respContentType || headerVal(f.respHeaders, 'content-type') || '').split(';')[0].trim();
  return /^image\//i.test(ct) ? ct : 'image/png';
}

// ---------- 完整图缓存（最近 3 张；淘汰时释放 blob URL，避免内存泄漏） ----------
const _imgCache = new Map();   // id → { blob, url, mime, size }
function imgCacheGet(id){
  const e = _imgCache.get(id);
  if(e){ _imgCache.delete(id); _imgCache.set(id, e); }   // LRU：命中即提到队尾
  return e || null;
}
function imgCachePut(id, ent){
  const old = _imgCache.get(id);
  if(old){ try{ URL.revokeObjectURL(old.url); }catch(_){} _imgCache.delete(id); }
  _imgCache.set(id, ent);
  while(_imgCache.size > IMG_CACHE_MAX){
    const k = _imgCache.keys().next().value;
    const v = _imgCache.get(k);
    try{ URL.revokeObjectURL(v.url); }catch(_){}
    _imgCache.delete(k);
  }
}

// 内存里的 base64 是否完整：被 512KB 上限或「记录正文体积上限」裁过就不能拿来预览
function imgBase64Usable(f){
  if(!f || (!(f._respBytes instanceof Uint8Array) && !f.respBodyBase64)) return false;
  if(f.respTruncated) return false;
  const total = Number(f.respBodySize || f.respSize || 0);
  const kept  = Number(f.respBodyKept || 0);
  return !(kept > 0 && total > kept);
}
// 「一个字节都没有」时给可执行的原因（对齐 bodyCompletenessInfo 的分档）
function imgNoBytesReason(f){
  if(!f) return '没有捕获到图片字节。';
  if(f.statusCode === 304) return '304 Not Modified：响应没有正文，图片取自本地缓存。';
  const omit = String(f.respBodyOmitted || '');
  if(omit === 'binary_type') return '该响应类型不保留内存副本；完整字节在落盘文件里（无「另存为」入口 = 落盘失败或文件已被清理）。';
  if(omit === 'too_large')   return '响应体未保留内存副本；完整字节在落盘文件里（无入口 = 落盘失败或文件已被清理）。';
  if(omit === 'spool_evicted') return '原始正文文件已被目录总量上限清理。';
  if(omit === 'spool_failed')  return '完整正文落盘失败（磁盘满或目录不可写）。';
  if(f.respTruncated) return '图片超过内存副本上限且落盘文件不可用（未写入或已被清理），无法完整预览。';
  if(Number(f.respBodySize || 0) === 0) return '该响应没有正文。';
  return '没有捕获到图片字节。';
}

// ---------- 取字节 ----------
// 优先级：完整 base64 → 落盘文件的「解码后正文」端点（内核解 br/gzip）
async function imgBytes(f){
  if(imgBase64Usable(f)) return { bytes: (f._respBytes instanceof Uint8Array) ? f._respBytes : bytesFromBase64(f.respBodyBase64), mime: respImageMime(f) };
  if(!f.respBodyFile && !isRespBodyLite(f)){
    const e = new Error(imgNoBytesReason(f));
    e.kind = 'nobytes';
    throw e;
  }
  const r = await fetch(flowApiBase(f.id, flowSource(f)) + '/body/decoded');
  if(!r.ok){
    const d = await r.json().catch(() => ({}));
    const e = new Error((d && d.error) || ('HTTP ' + r.status));
    e.kind = 'bytes';
    throw e;
  }
  const buf = new Uint8Array(await r.arrayBuffer());
  const mime = String(r.headers.get('Content-Type') || respImageMime(f)).split(';')[0].trim();
  return { bytes: buf, mime: mime };
}
// 取（并缓存）完整图；查看、复制、另存为共用同一份，避免重复读盘
async function imgEnsure(f){
  const key = flowRefKey(f.id, flowSource(f));
  const hit = imgCacheGet(key);
  if(hit) return hit;
  const got = await imgBytes(f);
  const blob = new Blob([got.bytes], { type: got.mime || 'image/png' });
  const ent = { blob: blob, url: URL.createObjectURL(blob), mime: got.mime, size: got.bytes.length };
  imgCachePut(key, ent);
  return ent;
}

// ---------- 复制图片（写系统剪贴板） ----------
// 目标：复制出来是**真正的图片**（可直接粘到桌面/微信/Word），不是 base64 文本。
// 首选交内核写 Win32 剪贴板（CF_DIB + CF_HDROP）：WebView2 自己写只注册 PNG 自有格式，资源管理器读不到。
// 关键纪律：**先解码校验再转 PNG** —— 把坏字节直接塞给剪贴板就是那条
// 『Failed to read or decode ClipboardItemData for type image/png』。
function imgIsPng(b){
  return !!b && b.length > 8 && b[0] === 0x89 && b[1] === 0x50 && b[2] === 0x4e && b[3] === 0x47;
}
// 字节 → 应用的旋转角度的 PNG（同时也是一次解码校验）
async function imgToPngBlob(bytes, mime, deg){
  const d = ((Number(deg) || 0) % 360 + 360) % 360;
  if(d === 0 && imgIsPng(bytes) && imgState.natW > 0) return new Blob([bytes], { type: 'image/png' });   // 不重编码、不碰 canvas 尺寸上限
  const blob = new Blob([bytes], { type: mime || 'image/png' });
  let bmp;
  try{ bmp = await createImageBitmap(blob, { imageOrientation: 'from-image' }); }
  catch(e){ bmp = await createImageBitmap(blob); }
  const swap = d === 90 || d === 270;
  const w = swap ? bmp.height : bmp.width;
  const h = swap ? bmp.width : bmp.height;
  const cv = document.createElement('canvas');
  cv.width = w; cv.height = h;
  const ctx = cv.getContext('2d');
  ctx.translate(w / 2, h / 2);
  ctx.rotate(d * Math.PI / 180);
  ctx.drawImage(bmp, -bmp.width / 2, -bmp.height / 2);
  if(bmp.close) try{ bmp.close(); }catch(_){}
  return await new Promise((res, rej) => cv.toBlob(b => b ? res(b) : rej(new Error('转成 PNG 失败')), 'image/png'));
}
async function copyImageBlob(bytes, mime, deg){
  if(!bytes || !bytes.length) throw new Error('没有图片字节');
  let pngBlob;
  try{ pngBlob = await imgToPngBlob(bytes, mime, deg); }
  catch(e){ const err = new Error('该图片格式无法解码'); err.kind = 'decode'; throw err; }
  // 首选：交内核用 Win32 写剪贴板（CF_DIB + CF_HDROP）—— 桌面/资源管理器/微信都认。
  try{
    const buf = await pngBlob.arrayBuffer();
    const r = await fetch(CORE + '/api/clipboard/image', {
      method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({ pngBase64: bytesToBase64(new Uint8Array(buf)) })
    });
    const d = await r.json().catch(()=>({}));
    if(r.ok && d && d.ok) return;
    throw new Error((d && d.error) || ('HTTP ' + r.status));
  }catch(err){
    // 兜底：内核不可用（纯前端预览）时退回浏览器 Clipboard API（资源管理器可能仍粘不出文件）
    if(navigator.clipboard && typeof ClipboardItem !== 'undefined'){
      try{
        await navigator.clipboard.write([ new ClipboardItem({ 'image/png': pngBlob }) ]);
        return;
      }catch(e2){
        const er = new Error('写剪贴板失败'); er.kind = 'clipboard'; throw er;
      }
    }
    const er = new Error('写剪贴板失败'); er.kind = 'clipboard'; throw er;
  }
}
function imgErrText(e, f){
  if(e && e.kind === 'decode')    return '该图片格式无法解码';
  if(e && e.kind === 'clipboard') return '写剪贴板失败';
  if(e && e.kind === 'bytes')     return String(e.message || '读取完整图片失败');
  if(f && !imgBase64Usable(f) && !f.respBodyFile) return imgNoBytesReason(f);
  return String((e && e.message) || e || '未知错误');
}
async function copyRespImage(f){
  try{
    const ent = await imgEnsure(f);
    const bytes = new Uint8Array(await ent.blob.arrayBuffer());
    await copyImageBlob(bytes, ent.mime, imgState.deg);
    toast('已复制图片');
  }catch(e){
    // 只有「字节确实存在」时才给「另存为」出口，避免给一个点了也失败的按钮
    const canSave = !!(f && (imgBase64Usable(f) || f.respBodyFile));
    const msg = '复制图片失败：' + imgErrText(e, f);
    if(canSave) toast(msg, { act: { label: '另存为', onClick: function(){ imgSave(f); } } });
    else toast(msg);
  }
}
// 复制 multipart 里的图片字段（部件自带原始字节与 contentType）
async function copyMultipartImage(part){
  try{
    await copyImageBlob(part && part.bytes, (part && part.contentType) || 'image/png', 0);
    toast('已复制图片');
  }catch(e){
    toast('复制图片失败：' + imgErrText(e, null));
  }
}
function imgExtSniff(b){
  if(!b || b.length < 4) return '';
  if(b[0] === 0x89 && b[1] === 0x50 && b[2] === 0x4e && b[3] === 0x47) return 'png';
  if(b[0] === 0xff && b[1] === 0xd8) return 'jpg';
  if(b[0] === 0x47 && b[1] === 0x49 && b[2] === 0x46) return 'gif';
  if(b[0] === 0x42 && b[1] === 0x4d) return 'bmp';
  if(b.length > 12 && b[8] === 0x57 && b[9] === 0x45 && b[10] === 0x42 && b[11] === 0x50) return 'webp';
  return '';
}
// 另存为：永远保存**解码后的原始字节**（保真，不应用缩放/旋转）
async function imgSave(f){
  try{
    const ent = await imgEnsure(f);
    const bytes = new Uint8Array(await ent.blob.arrayBuffer());
    const ext = imgExtSniff(bytes) || IMG_EXT[respImageSub(f)] || 'png';
    await qingDownload('qing-image.' + ext, new Blob([bytes], { type: ent.mime || 'application/octet-stream' }));
  }catch(e){
    toast('图片保存失败：' + imgErrText(e, f));
  }
}

// ---------- 查看器：工具条 + 状态机 ----------
// 9 个按钮（id 与 tooltip 一一对应，断言 assert_respimage 会逐字核对）
const IMG_ACTS_HTML = `
          <button class="tb" data-imgact="in"     title="缩小 (Alt+-)">${qSvg('ic_action_zoom_out')}</button>
          <button class="tb" data-imgact="out"    title="放大 (Alt++)">${qSvg('ic_action_zoom_in')}</button>
          <button class="tb" data-imgact="actual" title="原始大小 1:1 (Alt+1)"><span class="img-1to1">1:1</span></button>
          <button class="tb" data-imgact="fit"    title="适应窗口 (Alt+0)">${qSvg('ic_action_expand')}</button>
          <button class="tb" data-imgact="rotl"   title="向左旋转 90° (Alt+Shift+R)">${qSvg('ic_action_rotate', 'qi u-flip-x')}</button>
          <button class="tb" data-imgact="rotr"   title="向右旋转 90° (Alt+R)">${qSvg('ic_action_rotate')}</button>
          <button class="tb" data-imgact="bound"  title="显示边界 (Alt+B)">${qSvg('ui_bound')}</button>
          <button class="tb" data-imgact="reset"  title="重置视图">${qSvg('ic_action_zoom_reset')}</button>
          <button class="tb" data-imgact="save"   title="另存为">${qSvg('ic_action_download')}</button>`;
function renderImageView(f){
  const kind = imageKindLabel(f);
  const size = fmtSize(f.respBodySize || f.respSize || 0);
  return `
    <div class="img-view" data-img-ext="${esc(IMG_EXT[respImageSub(f)] || 'png')}">
      <div class="img-bar">
        <span class="img-info"><b class="img-kind">${esc(kind)}</b><span class="img-sep">|</span><span class="img-dim">…</span><span class="img-sep">|</span><span class="img-size">${esc(size)}</span></span>
        <span class="img-mode"></span>
      </div>
      <div class="img-stage"><div class="img-loading" aria-busy="true">正在加载图片…</div></div>
    </div>`;
}

// 每次渲染图片视图都归位；gz 标记「当前字节来自解压端点」（复制时不要再叠加旋转以外的处理）
const imgState = { mode:'fit', zoom:1, deg:0, dx:0, dy:0, border:false, natW:0, natH:0, stageW:0, stageH:0, bytes:0, mime:'' };
let _imgDragMove = null, _imgDragUp = null, _imgHotkeysBound = false, _imgSeq = 0, _imgRO = null;
function resetImgState(){
  imgState.mode = 'fit'; imgState.zoom = 1; imgState.deg = 0;
  imgState.dx = 0; imgState.dy = 0; imgState.border = false;
  imgState.natW = 0; imgState.natH = 0; imgState.stageW = 0; imgState.stageH = 0;
  imgState.bytes = 0; imgState.mime = '';
}
function imgEl(){ return document.querySelector('#respBody .img-el'); }
function imgStageEl(){ return document.querySelector('#respBody .img-stage'); }
function imgRotated(){ return ((imgState.deg % 180) + 180) % 180 === 90; }
// 适应窗口：contain 且**不放大**（小图保持 1:1，不被拉糊）；旋转 90° 时按交换后的宽高算
function imgFitZoom(){
  const w0 = imgState.natW, h0 = imgState.natH;
  const sw = imgState.stageW, sh = imgState.stageH;
  if(!w0 || !h0 || !sw || !sh) return 1;
  const rot = imgRotated();
  const w = rot ? h0 : w0, h = rot ? w0 : h0;
  return Math.max(0.05, Math.min(1, sw / w, sh / h));
}
// 小图不允许拖出画布：按缩放后的可视尺寸钳制平移量
function imgClamp(){
  if(!imgState.natW || !imgState.natH || !imgState.stageW || !imgState.stageH){ imgState.dx = 0; imgState.dy = 0; return; }
  const rot = imgRotated();
  const bw = (rot ? imgState.natH : imgState.natW) * imgState.zoom;
  const bh = (rot ? imgState.natW : imgState.natH) * imgState.zoom;
  const mx = Math.max(0, (bw - imgState.stageW) / 2);
  const my = Math.max(0, (bh - imgState.stageH) / 2);
  imgState.dx = Math.max(-mx, Math.min(mx, imgState.dx));
  imgState.dy = Math.max(-my, Math.min(my, imgState.dy));
}
function imgModeText(){
  const z = Math.round(imgState.zoom * 100);
  // 放得下时「适应窗口」就是 100%，直接写 100%；缩过才标「适应」
  if(imgState.mode === 'fit' && imgState.zoom < 0.999) return '适应 · ' + z + '%';
  return z + '%';
}
function imgApply(){
  const el = imgEl();
  if(!el) return;
  el.style.transform = `translate(${imgState.dx}px, ${imgState.dy}px) rotate(${imgState.deg}deg) scale(${imgState.zoom})`;
  el.classList.toggle('bordered', !!imgState.border);
  const mode = document.querySelector('#respBody .img-mode');
  if(mode) mode.textContent = imgModeText();
  const bb = document.querySelector('#respImgActs [data-imgact="bound"]');
  if(bb) bb.classList.toggle('on', !!imgState.border);
}
function imgSetMode(m){
  imgState.mode = m;
  if(m === 'fit'){ imgState.zoom = imgFitZoom(); imgState.dx = 0; imgState.dy = 0; }
  else if(m === 'actual'){ imgState.zoom = 1; imgState.dx = 0; imgState.dy = 0; }
  imgClamp(); imgApply();
}
// 指针锚点缩放：t' = t + (1-k)·(P - C - t)（与旋转角无关，推导见 PLAN §8）
function imgZoomBy(k, anchor){
  const stage = imgStageEl();
  if(!stage || !imgState.natW) return;
  const rect = stage.getBoundingClientRect();
  const C = { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
  const P = anchor || C;
  const z2 = Math.min(16, Math.max(0.05, imgState.zoom * k));
  const real = z2 / imgState.zoom;
  if(!isFinite(real) || real === 1) return;
  imgState.dx += (1 - real) * (P.x - C.x - imgState.dx);
  imgState.dy += (1 - real) * (P.y - C.y - imgState.dy);
  imgState.zoom = z2;
  imgState.mode = 'custom';
  imgClamp(); imgApply();
}
function imgRotate(d){
  imgState.deg = (imgState.deg + d + 360) % 360;
  if(imgState.mode === 'fit'){ imgState.zoom = imgFitZoom(); imgState.dx = 0; imgState.dy = 0; }
  imgClamp(); imgApply();
}
function imgFail(stage, f, err){
  if(!stage) return;
  const kind = (err && err.kind) || '';
  const noBytes = kind === 'nobytes';
  const readFail = kind === 'bytes';
  const title = noBytes ? '没有捕获到图片字节' : (readFail ? '读取完整图片失败' : '解码图片失败');
  let detail;
  if(noBytes)       detail = String((err && err.message) || imgNoBytesReason(f));
  else if(readFail) detail = String((err && err.message) || '读取完整图片失败');
  else              detail = String((err && err.message) || '图片字节无法解码。');
  stage.innerHTML = '<div class="img-msg">'
    + '<div class="img-msg-t">' + title + '</div>'
    + '<div class="img-msg-d">' + esc(detail) + '</div>'
    + '<div class="img-msg-acts">'
    + (f && f.respBodyFile ? '<button class="btn" type="button" data-imgfail="load">重试加载</button>' : '')
    + '<button class="btn" type="button" data-imgfail="hex">查看 Hex</button>'
    + '</div></div>';
}
function imgBindFailActions(f, box, seq){
  const stage = box.querySelector('.img-stage');
  if(!stage) return;
  stage.querySelectorAll('[data-imgfail]').forEach(function(b){
    b.onclick = function(){
      if(b.dataset.imgfail === 'hex'){
        state.respView = 'hex';
        if(state._detailCache) renderDetailBody(state._detailCache);
        return;
      }
      imgStartLoad(f, box, seq);
    };
  });
}
async function imgStartLoad(f, box, seq){
  const stage = box.querySelector('.img-stage');
  if(!stage) return;
  stage.innerHTML = '<div class="img-loading" aria-busy="true">正在加载图片…</div>';
  try{
    const ent = await imgEnsure(f);
    if(seq !== _imgSeq) return;
    const img = new Image();
    img.className = 'img-el'; img.tabIndex = 0;
    img.alt = '响应图片';
    img.decoding = 'async';
    img.style.visibility = 'hidden';   // 套好 fit 再显示，避免闪一下原尺寸
    img.src = ent.url;
    try{ await img.decode(); }catch(e){ const er = new Error('图片字节无法解码'); er.kind = 'decode'; throw er; }
    if(seq !== _imgSeq) return;
    stage.innerHTML = '';
    stage.appendChild(img);
    imgState.natW = img.naturalWidth || 0;
    imgState.natH = img.naturalHeight || 0;
    imgState.bytes = ent.size;
    imgState.mime = ent.mime;
    const rect = stage.getBoundingClientRect();
    imgState.stageW = rect.width;
    imgState.stageH = rect.height;
    const dim = box.querySelector('.img-dim');
    if(dim) dim.textContent = imgState.natW ? (imgState.natW + ' x ' + imgState.natH) : '—';
    const sz = box.querySelector('.img-size');
    if(sz){
      const tx = Number(f.respBodySize || f.respSize || 0);
      sz.textContent = fmtSize(ent.size) + (tx && tx !== ent.size ? ('（传输 ' + fmtSize(tx) + '）') : '');
    }
    imgSetMode('fit');
    img.style.visibility = '';
    imgBindGestures(stage, img);
  }catch(err){
    if(seq !== _imgSeq) return;
    imgFail(stage, f, err);
    imgBindFailActions(f, box, seq);
  }
}
function imgBindGestures(stage, el){
  stage.onwheel = function(e){
    if(!imgState.natW) return;
    e.preventDefault();
    imgZoomBy(e.deltaY < 0 ? 1.1 : 1/1.1, { x: e.clientX, y: e.clientY });
  };
  stage.ondblclick = function(){
    if(!imgState.natW) return;
    imgSetMode(imgState.mode === 'fit' ? 'actual' : 'fit');
  };
  // 拖拽平移：move/up 挂 document（移出画布也能继续拖），每次重渲染先解绑上一次
  if(_imgDragMove) document.removeEventListener('mousemove', _imgDragMove);
  if(_imgDragUp)   document.removeEventListener('mouseup', _imgDragUp);
  let drag = null;
  _imgDragMove = function(e){
    if(!drag) return;
    imgState.dx = drag.dx + (e.clientX - drag.x);
    imgState.dy = drag.dy + (e.clientY - drag.y);
    imgClamp(); imgApply();
  };
  _imgDragUp = function(){ if(drag){ drag = null; stage.classList.remove('dragging'); } };
  stage.onmousedown = function(e){
    if(e.button !== 0) return;
    const rect = stage.getBoundingClientRect();
    imgState.stageW = rect.width; imgState.stageH = rect.height;
    drag = { x: e.clientX, y: e.clientY, dx: imgState.dx, dy: imgState.dy };
    stage.classList.add('dragging');
    e.preventDefault();
  };
  document.addEventListener('mousemove', _imgDragMove);
  document.addEventListener('mouseup', _imgDragUp);
}
function imgBindActs(f, box){
  document.querySelectorAll('#respImgActs [data-imgact]').forEach(function(b){
    b.onclick = function(){
      const a = b.dataset.imgact;
      if(a === 'in')          imgZoomBy(1/1.25, null);
      else if(a === 'out')    imgZoomBy(1.25, null);
      else if(a === 'actual') imgSetMode('actual');
      else if(a === 'fit')    imgSetMode('fit');
      else if(a === 'rotl')   imgRotate(-90);
      else if(a === 'rotr')   imgRotate(90);
      else if(a === 'bound'){ imgState.border = !imgState.border; imgApply(); }
      else if(a === 'reset'){ imgState.deg = 0; imgSetMode('fit'); }
      else if(a === 'save')   imgSave(f);
    };
  });
}

function bindImageView(){
  const box = document.querySelector('#respBody .img-view');
  if(!box) return;
  const stage = box.querySelector('.img-stage');
  if(!stage) return;
  const f = state._detailCache;
  if(!f) return;

  resetImgState();
  const seq = ++_imgSeq;
  imgBindActs(f, box);

  // 面板尺寸变化（拖分栏 / 切布局）时重算适应窗口
  if(typeof ResizeObserver !== 'undefined'){
    if(_imgRO){ try{ _imgRO.disconnect(); }catch(_){} }
    _imgRO = new ResizeObserver(function(){
      const rect = stage.getBoundingClientRect();
      imgState.stageW = rect.width; imgState.stageH = rect.height;
      if(imgState.mode === 'fit' && imgState.natW){
        imgState.zoom = imgFitZoom(); imgState.dx = 0; imgState.dy = 0;
      }
      imgClamp(); imgApply();
    });
    try{ _imgRO.observe(stage); }catch(_){}
  }

  // 大图（>16MB）不自动拉：点一下再读，避免打开会话就卡
  const needFull = !imgBase64Usable(f);
  const sizeHint = Math.max(Number(f.respBodySize || 0), Number(f.respBodyFileSize || 0));
  if(needFull && f.respBodyFile && sizeHint > IMG_FULL_AUTO_MAX){
    stage.innerHTML = '<div class="img-msg">'
      + '<div class="img-msg-t">图片较大（' + esc(fmtSize(sizeHint)) + '）</div>'
      + '<div class="img-msg-d">超过 16MB 不自动加载完整图片；点击下方按钮后再读盘解码。</div>'
      + '<div class="img-msg-acts"><button class="btn" type="button" data-imgfail="load">加载完整图片</button>'
      + '<button class="btn" type="button" data-imgfail="hex">查看 Hex</button></div></div>';
    imgBindFailActions(f, box, seq);
    return;
  }
  imgStartLoad(f, box, seq);

  // Alt 快捷键（只在图片视图存在时生效，避免和全局快捷键打架）
  if(!_imgHotkeysBound){
    _imgHotkeysBound = true;
    document.addEventListener('keydown', function(e){
      if(!e.altKey) return;
      const v = document.querySelector('#respBody .img-view');
      if(!v) return;
      const k = e.key;
      let act = null;
      if(k === '+' || k === '=') act = 'out';
      else if(k === '-' || k === '_') act = 'in';
      else if(k === '1') act = 'actual';
      else if(k === '0') act = 'fit';
      else if(k === 'b' || k === 'B') act = 'bound';
      else if(k === 'r' || k === 'R') act = e.shiftKey ? 'rotl' : 'rotr';
      if(!act) return;
      e.preventDefault();
      const btn = v.querySelector('[data-imgact="' + act + '"]');
      if(btn) btn.click();
    });
  }
}
// ==================== 请求体「图片」查看器 ====================
// 与响应侧同一套 9 个按钮；差异只在字节来源（reqBodyBytes / body/decoded?side=req）
// 与 DOM 根（#reqBody / #reqImgActs）。
const reqImgState = { mode:'fit', zoom:1, deg:0, dx:0, dy:0, border:false, natW:0, natH:0, stageW:0, stageH:0, bytes:0, mime:'' };
let _reqImgRO = null, _reqImgSeq = 0, _reqImgDragMove = null, _reqImgDragUp = null;
const _reqImgCache = new Map();
function reqImgCacheGet(id){
  const e = _reqImgCache.get(id);
  if(e){ _reqImgCache.delete(id); _reqImgCache.set(id, e); }
  return e || null;
}
function reqImgCachePut(id, ent){
  const old = _reqImgCache.get(id);
  if(old){ try{ URL.revokeObjectURL(old.url); }catch(_){} _reqImgCache.delete(id); }
  _reqImgCache.set(id, ent);
  while(_reqImgCache.size > IMG_CACHE_MAX){
    const k = _reqImgCache.keys().next().value;
    const v = _reqImgCache.get(k);
    try{ URL.revokeObjectURL(v.url); }catch(_){}
    _reqImgCache.delete(k);
  }
}
function reqImageKindLabel(f){
  const sub = reqImageSub(f);
  if(IMG_KIND[sub]) return IMG_KIND[sub];
  const m = /\.([a-z0-9]+)(?:$|[?#])/i.exec(f.path || f.url || '');
  if(m && IMG_KIND[m[1].toLowerCase()]) return IMG_KIND[m[1].toLowerCase()];
  return sub ? sub.toUpperCase() : 'IMG';
}
function reqImageExt(f){ return IMG_EXT[reqImageSub(f)] || 'png'; }
function reqImgRoot(){ return document.querySelector('#reqBody .img-view'); }
function reqImgEl(){ return document.querySelector('#reqBody .img-el'); }
function reqImgStageEl(){ return document.querySelector('#reqBody .img-stage'); }
function reqImgRotated(){ return ((reqImgState.deg % 180) + 180) % 180 === 90; }
function reqImgFitZoom(){
  const w0 = reqImgState.natW, h0 = reqImgState.natH;
  const sw = reqImgState.stageW, sh = reqImgState.stageH;
  if(!w0 || !h0 || !sw || !sh) return 1;
  const rot = reqImgRotated();
  const w = rot ? h0 : w0, h = rot ? w0 : h0;
  return Math.max(0.05, Math.min(1, sw / w, sh / h));
}
function reqImgClamp(){
  if(!reqImgState.natW || !reqImgState.natH || !reqImgState.stageW || !reqImgState.stageH){ reqImgState.dx = 0; reqImgState.dy = 0; return; }
  const rot = reqImgRotated();
  const bw = (rot ? reqImgState.natH : reqImgState.natW) * reqImgState.zoom;
  const bh = (rot ? reqImgState.natW : reqImgState.natH) * reqImgState.zoom;
  const mx = Math.max(0, (bw - reqImgState.stageW) / 2);
  const my = Math.max(0, (bh - reqImgState.stageH) / 2);
  reqImgState.dx = Math.max(-mx, Math.min(mx, reqImgState.dx));
  reqImgState.dy = Math.max(-my, Math.min(my, reqImgState.dy));
}
function reqImgModeText(){
  const z = Math.round(reqImgState.zoom * 100);
  // 与响应侧同口径：放得下就是 100%，缩过才标「适应」
  if(reqImgState.mode === 'fit' && reqImgState.zoom < 0.999) return '适应 · ' + z + '%';
  return z + '%';
}
function reqImgApply(){
  const el = reqImgEl();
  if(!el) return;
  el.style.transform = `translate(${reqImgState.dx}px, ${reqImgState.dy}px) rotate(${reqImgState.deg}deg) scale(${reqImgState.zoom})`;
  el.classList.toggle('bordered', !!reqImgState.border);
  const mode = document.querySelector('#reqBody .img-mode');
  if(mode) mode.textContent = reqImgModeText();
  const bb = document.querySelector('#reqImgActs [data-imgact="bound"]');
  if(bb) bb.classList.toggle('on', !!reqImgState.border);
}
function reqImgSetMode(m){
  reqImgState.mode = m;
  if(m === 'fit'){ reqImgState.zoom = reqImgFitZoom(); reqImgState.dx = 0; reqImgState.dy = 0; }
  else if(m === 'actual'){ reqImgState.zoom = 1; reqImgState.dx = 0; reqImgState.dy = 0; }
  reqImgClamp(); reqImgApply();
}
function reqImgZoomBy(k, anchor){
  const stage = reqImgStageEl();
  if(!stage || !reqImgState.natW) return;
  const rect = stage.getBoundingClientRect();
  const C = { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
  const P = anchor || C;
  const z2 = Math.min(16, Math.max(0.05, reqImgState.zoom * k));
  const real = z2 / reqImgState.zoom;
  if(!isFinite(real) || real === 1) return;
  reqImgState.dx += (1 - real) * (P.x - C.x - reqImgState.dx);
  reqImgState.dy += (1 - real) * (P.y - C.y - reqImgState.dy);
  reqImgState.zoom = z2;
  reqImgState.mode = 'custom';
  reqImgClamp(); reqImgApply();
}
function reqImgRotate(d){
  reqImgState.deg = (reqImgState.deg + d + 360) % 360;
  if(reqImgState.mode === 'fit'){ reqImgState.zoom = reqImgFitZoom(); reqImgState.dx = 0; reqImgState.dy = 0; }
  reqImgClamp(); reqImgApply();
}
async function reqImgBytes(f){
  // 去截断 / lite：请求体被剥离或内存副本不完整时直接走端点取全量字节
  if(f && (isReqBodyLite(f) || f.bodyLite || reqPartial(f))){
    const r = await fetch(flowApiBase(f.id, flowSource(f)) + '/body/decoded?side=req');
    if(!r.ok){
      const d = await r.json().catch(() => ({}));
      const e = new Error((d && d.error) || ('HTTP ' + r.status));
      e.kind = 'bytes';
      throw e;
    }
    const buf = new Uint8Array(await r.arrayBuffer());
    const mime = String(r.headers.get('Content-Type') || reqImageMime(f)).split(';')[0].trim();
    return { bytes: buf, mime, truncated: r.headers.get('X-Qing-Body-Truncated') === '1' };
  }
  const bytes = reqBodyBytes(f);
  if(!bytes || !bytes.length){
    const e = new Error('没有捕获到请求体图片字节。');
    e.kind = 'nobytes';
    throw e;
  }
  return { bytes, mime: reqImageMime(f), truncated: !!f.reqTruncated };
}
async function reqImgEnsure(f){
  const key = 'req:' + flowRefKey(f.id, flowSource(f));
  const hit = reqImgCacheGet(key);
  if(hit) return hit;
  const got = await reqImgBytes(f);
  const blob = new Blob([got.bytes], { type: got.mime || 'image/png' });
  const ent = { blob, url: URL.createObjectURL(blob), mime: got.mime, size: got.bytes.length, truncated: !!got.truncated };
  reqImgCachePut(key, ent);
  return ent;
}
function reqImgFail(stage, f, err){
  if(!stage) return;
  const kind = (err && err.kind) || '';
  const noBytes = kind === 'nobytes';
  const readFail = kind === 'bytes';
  const title = noBytes ? '没有捕获到请求体图片字节' : (readFail ? '读取请求体失败' : '解码图片失败');
  const detail = noBytes
    ? '请求体是图片，但没有保留原始字节（可能超过 512KB 记录上限，或该字段被裁剪）。'
    : String((err && err.message) || '图片字节无法解码。');
  stage.innerHTML = '<div class="img-msg">'
    + '<div class="img-msg-t">' + title + '</div>'
    + '<div class="img-msg-d">' + esc(detail) + '</div>'
    + '<div class="img-msg-acts">'
    + '<button class="btn" type="button" data-reqimgfail="load">重试加载</button>'
    + '<button class="btn" type="button" data-reqimgfail="hex">查看 Hex</button>'
    + '</div></div>';
}
function reqImgBindFailActions(f, box, seq){
  const stage = box.querySelector('.img-stage');
  if(!stage) return;
  stage.querySelectorAll('[data-reqimgfail]').forEach(function(b){
    b.onclick = function(){
      if(b.dataset.reqimgfail === 'hex'){
        state.reqBodyView = 'hex';
        if(state._detailCache) renderDetailBody(state._detailCache);
        return;
      }
      reqImgStartLoad(f, box, seq);
    };
  });
}
async function reqImgStartLoad(f, box, seq){
  const stage = box.querySelector('.img-stage');
  if(!stage) return;
  stage.innerHTML = '<div class="img-loading" aria-busy="true">正在加载图片…</div>';
  try{
    const ent = await reqImgEnsure(f);
    if(seq !== _reqImgSeq) return;
    const img = new Image();
    img.className = 'img-el'; img.tabIndex = 0;
    img.alt = '请求图片';
    img.decoding = 'async';
    img.src = ent.url;
    try{ await img.decode(); }catch(e){ const er = new Error('图片字节无法解码'); er.kind = 'decode'; throw er; }
    if(seq !== _reqImgSeq) return;
    stage.innerHTML = '';
    stage.appendChild(img);
    reqImgState.natW = img.naturalWidth || 0;
    reqImgState.natH = img.naturalHeight || 0;
    reqImgState.bytes = ent.size;
    reqImgState.mime = ent.mime;
    const rect = stage.getBoundingClientRect();
    reqImgState.stageW = rect.width;
    reqImgState.stageH = rect.height;
    const dim = box.querySelector('.img-dim');
    if(dim) dim.textContent = reqImgState.natW ? (reqImgState.natW + ' x ' + reqImgState.natH) : '—';
    const sz = box.querySelector('.img-size');
    if(sz){
      const tx = Number(f.reqBodySize || f.reqSize || 0);
      sz.textContent = fmtSize(ent.size) + (ent.truncated ? '（已截断）' : '') + (tx && tx !== ent.size ? ('（传输 ' + fmtSize(tx) + '）') : '');
    }
    reqImgSetMode('fit');
    reqImgBindGestures(stage, img);
  }catch(err){
    if(seq !== _reqImgSeq) return;
    reqImgFail(stage, f, err);
    reqImgBindFailActions(f, box, seq);
  }
}
function reqImgBindGestures(stage, el){
  stage.onwheel = function(e){
    if(!reqImgState.natW) return;
    e.preventDefault();
    reqImgZoomBy(e.deltaY < 0 ? 1.1 : 1/1.1, { x: e.clientX, y: e.clientY });
  };
  stage.ondblclick = function(){
    if(!reqImgState.natW) return;
    reqImgSetMode(reqImgState.mode === 'fit' ? 'actual' : 'fit');
  };
  if(_reqImgDragMove) document.removeEventListener('mousemove', _reqImgDragMove);
  if(_reqImgDragUp)   document.removeEventListener('mouseup', _reqImgDragUp);
  let drag = null;
  _reqImgDragMove = function(e){
    if(!drag) return;
    reqImgState.dx = drag.dx + (e.clientX - drag.x);
    reqImgState.dy = drag.dy + (e.clientY - drag.y);
    reqImgClamp(); reqImgApply();
  };
  _reqImgDragUp = function(){ if(drag){ drag = null; stage.classList.remove('dragging'); } };
  stage.onmousedown = function(e){
    if(e.button !== 0) return;
    const rect = stage.getBoundingClientRect();
    reqImgState.stageW = rect.width; reqImgState.stageH = rect.height;
    drag = { x: e.clientX, y: e.clientY, dx: reqImgState.dx, dy: reqImgState.dy };
    stage.classList.add('dragging');
    e.preventDefault();
  };
  document.addEventListener('mousemove', _reqImgDragMove);
  document.addEventListener('mouseup', _reqImgDragUp);
}
function reqImgBindActs(f, box){
  document.querySelectorAll('#reqImgActs [data-imgact]').forEach(function(b){
    b.onclick = function(){
      const a = b.dataset.imgact;
      if(a === 'in')          reqImgZoomBy(1/1.25, null);
      else if(a === 'out')    reqImgZoomBy(1.25, null);
      else if(a === 'actual') reqImgSetMode('actual');
      else if(a === 'fit')    reqImgSetMode('fit');
      else if(a === 'rotl')   reqImgRotate(-90);
      else if(a === 'rotr')   reqImgRotate(90);
      else if(a === 'bound'){ reqImgState.border = !reqImgState.border; reqImgApply(); }
      else if(a === 'reset'){ reqImgState.deg = 0; reqImgSetMode('fit'); }
      else if(a === 'save')   reqImgSave(f);
    };
  });
}
function bindReqImageView(){
  if(state.reqTab !== 'body') return;
  const box = reqImgRoot();
  if(!box) return;
  const f = state._detailCache;
  if(!f) return;
  if(currentReqViewKey(f) !== 'image') return;
  const stage = box.querySelector('.img-stage');
  if(!stage) return;
  reqImgState.mode = 'fit'; reqImgState.zoom = 1; reqImgState.deg = 0;
  reqImgState.dx = 0; reqImgState.dy = 0; reqImgState.border = false;
  reqImgState.natW = 0; reqImgState.natH = 0; reqImgState.stageW = 0; reqImgState.stageH = 0;
  const seq = ++_reqImgSeq;
  reqImgBindActs(f, box);
  if(typeof ResizeObserver !== 'undefined'){
    if(_reqImgRO){ try{ _reqImgRO.disconnect(); }catch(_){} }
    _reqImgRO = new ResizeObserver(function(){
      const rect = stage.getBoundingClientRect();
      reqImgState.stageW = rect.width; reqImgState.stageH = rect.height;
      if(reqImgState.mode === 'fit' && reqImgState.natW){
        reqImgState.zoom = reqImgFitZoom(); reqImgState.dx = 0; reqImgState.dy = 0;
      }
      reqImgClamp(); reqImgApply();
    });
    try{ _reqImgRO.observe(stage); }catch(_){}
  }
  reqImgStartLoad(f, box, seq);
}
async function copyReqImage(f){
  try{
    const ent = await reqImgEnsure(f);
    const bytes = new Uint8Array(await ent.blob.arrayBuffer());
    await copyImageBlob(bytes, ent.mime, reqImgState.deg);
    toast('已复制图片');
  }catch(e){
    toast('复制图片失败：' + imgErrText(e, null));
  }
}
async function reqImgSave(f){
  try{
    const ent = await reqImgEnsure(f);
    const bytes = new Uint8Array(await ent.blob.arrayBuffer());
    const ext = imgExtSniff(bytes) || reqImageExt(f) || 'png';
    await qingDownload('qing-request-image.' + ext, new Blob([bytes], { type: ent.mime || 'application/octet-stream' }));
  }catch(e){
    toast('图片保存失败：' + imgErrText(e, null));
  }
}
function renderReqImageView(f){
  const kind = reqImageKindLabel(f);
  const size = fmtSize(f.reqBodySize || f.reqSize || 0);
  return `
    <div class="img-view" data-img-ext="${esc(reqImageExt(f))}">
      <div class="img-bar">
        <span class="img-info"><b class="img-kind">${esc(kind)}</b><span class="img-sep">|</span><span class="img-dim">…</span><span class="img-sep">|</span><span class="img-size">${esc(size)}</span></span>
        <span class="img-mode"></span>
      </div>
      <div class="img-stage"><div class="img-loading" aria-busy="true">正在加载图片…</div></div>
    </div>`;
}

// Phase 3 A3：SSE 实时流面板（事件表增量轮询 / 原始流双视图）。
var _ssePanel = null;
function stopSsePoll(){
  if(_ssePanel && _ssePanel.timer){ clearTimeout(_ssePanel.timer); _ssePanel.timer = 0; }
}
function renderSseTab(f){
  stopSsePoll();
  if(!f) return '<div class="det-scroll"><div class="empty-hdr">（本会话没有 SSE 事件流正文）</div></div>';
  const fid = f.id;
  const keepMode = (_ssePanel && _ssePanel.flowId === fid) ? _ssePanel.mode : 'events';
  const keepFilter = (_ssePanel && _ssePanel.flowId === fid) ? (_ssePanel.filter || '') : '';
  _ssePanel = { flowId: fid, mode: keepMode, filter: keepFilter, events: [], open: !!f.pending, total: 0, dropped: 0, timer: 0 };
  const body = f.respBody || '';
  const html = `
    <div class="sse-wrap" data-sse-flow="${esc(fid)}">
      <div class="sse-bar">
        <span class="sse-badge" id="sseStatusBadge">正在加载 SSE 事件…</span>
        <span class="u-flex1"></span>
        <input id="sseFilterInp" class="sse-filter-in" type="text" value="${esc(keepFilter)}" placeholder="过滤 event / data…">
        <button class="tb ${keepMode==='events'?'on':''}" id="sseModeEvents" type="button">事件流</button>
        <button class="tb ${keepMode==='raw'?'on':''}" id="sseModeRaw" type="button">原始文本</button>
      </div>
      <div id="sseContent" class="sse-content"></div>
    </div>`;
  setTimeout(() => mountSsePanel(f, body), 0);
  return html;
}
function mountSsePanel(f, rawBody){
  if(!_ssePanel || _ssePanel.flowId !== f.id) return;
  const host = document.querySelector(`.sse-wrap[data-sse-flow="${CSS.escape(f.id)}"]`);
  if(!host) return;
  const inp = host.querySelector('#sseFilterInp');
  const bEv = host.querySelector('#sseModeEvents');
  const bRaw = host.querySelector('#sseModeRaw');
  if(inp) inp.addEventListener('input', () => { if(_ssePanel){ _ssePanel.filter = inp.value; paintSseContent(host, rawBody); } });
  if(bEv) bEv.addEventListener('click', () => { if(_ssePanel){ _ssePanel.mode = 'events'; bEv.classList.add('on'); bRaw && bRaw.classList.remove('on'); paintSseContent(host, rawBody); } });
  if(bRaw) bRaw.addEventListener('click', () => { if(_ssePanel){ _ssePanel.mode = 'raw'; bRaw.classList.add('on'); bEv && bEv.classList.remove('on'); paintSseContent(host, rawBody); } });
  pollSseEvents(f, host, rawBody);
}
async function pollSseEvents(f, host, rawBody){
  if(!_ssePanel || _ssePanel.flowId !== f.id || !document.body.contains(host)) return;
  const after = _ssePanel.events.length ? (_ssePanel.events[_ssePanel.events.length - 1].seq + 1) : 0;
  try{
    const resp = await fetch(`/api/flow/${encodeURIComponent(f.id)}/sse?after=${after}`);
    if(resp.ok){
      const d = await resp.json();
      if(!_ssePanel || _ssePanel.flowId !== f.id || !document.body.contains(host)) return;
      if(Array.isArray(d.events) && d.events.length){
        _ssePanel.events = _ssePanel.events.concat(d.events);
      }
      _ssePanel.open = !!d.open;
      _ssePanel.total = d.total || _ssePanel.events.length;
      _ssePanel.dropped = d.dropped || 0;
      paintSseContent(host, rawBody);
      if(_ssePanel.open){
        _ssePanel.timer = setTimeout(() => pollSseEvents(f, host, rawBody), 600);
      }
      return;
    }
  }catch(_){}
  paintSseContent(host, rawBody);
}
function paintSseContent(host, rawBody){
  if(!_ssePanel) return;
  const badge = host.querySelector('#sseStatusBadge');
  const box = host.querySelector('#sseContent');
  if(!box) return;
  if(badge){
    const stText = _ssePanel.open ? '● 实时接收中' : '已结束';
    const dropText = _ssePanel.dropped ? `（已淘汰最旧 ${_ssePanel.dropped} 条）` : '';
    badge.textContent = `${stText} · 共 ${_ssePanel.total} 条事件${dropText}`;
    badge.style.color = _ssePanel.open ? 'var(--green, #22c55e)' : 'var(--fg3)';
  }
  if(_ssePanel.mode === 'raw'){
    box.innerHTML = renderSseRawFallback(rawBody || _ssePanel.events.map(e => (e.event ? `event: ${e.event}\n` : '') + (e.id ? `id: ${e.id}\n` : '') + `data: ${e.data}\n`).join('\n'));
    return;
  }
  const kw = (_ssePanel.filter || '').trim().toLowerCase();
  const list = kw ? _ssePanel.events.filter(e =>
    (e.event || '').toLowerCase().includes(kw) ||
    (e.id || '').toLowerCase().includes(kw) ||
    (e.data || '').toLowerCase().includes(kw)
  ) : _ssePanel.events;
  if(!list.length){
    box.innerHTML = `<div class="empty-hdr">${_ssePanel.open ? '等待服务端推送事件…' : '（无匹配 SSE 事件）'}</div>`;
    return;
  }
  const rows = list.map(ev => {
    const dt = ev.timeMs ? new Date(ev.timeMs).toTimeString().slice(0, 8) : '';
    const rawData = ev.data || '';
    let dataCell = rawData.length > 262144
      ? `${esc(rawData.slice(0, 4096))}… <span class="muted">（已省略，共 ${(rawData.length / 1024).toFixed(1)} KB）</span>`
      : esc(rawData);
    const t = rawData.trim();
    if(t.length <= 262144 && ((t.startsWith('{') && t.endsWith('}')) || (t.startsWith('[') && t.endsWith(']')))){
      try{
        const pretty = JSON.stringify(JSON.parse(t), null, 2);
        dataCell = `<details class="qfold"><summary>${esc(t.slice(0, 140))}${t.length>140?'…':''}</summary><pre class="qfold-body">${esc(pretty)}</pre></details>`;
      }catch(_){}
    }
    return `<tr>
      <td class="m">#${ev.seq + 1}</td>
      <td class="m">${esc(dt)}</td>
      <td class="acc">${esc(ev.event || 'message')}</td>
      <td class="m">${esc(ev.id || '')}</td>
      <td class="mono">${dataCell}</td>
    </tr>`;
  }).join('');
  box.innerHTML = `<table class="qdec-table">
    <thead><tr>
      <th>#</th>
      <th>时间</th>
      <th>Event</th>
      <th>ID</th>
      <th>Data</th>
    </tr></thead>
    <tbody>${rows}</tbody>
  </table>`;
}
function renderSseRawFallback(body){
  if(!body) return '<div class="empty-hdr">（无原始 SSE 文本）</div>';
  let nl = 0, p = -1;
  while((p = body.indexOf('\n', p + 1)) !== -1) nl++;
  const wrapped = isSideWrapped('resp');
  if(!wrapped && (body.length > VIEW_MAX || nl + 1 > 1000)){
    return renderVirtualBodyView(body, 'raw', 'sse');
  }
  if(wrapped && (body.length > QHL_RAW_COLOR_MAX || nl + 1 > QHL_RAW_MAX_LINES)){
    return renderPlainTextHTML(body, 'plain');
  }
  const rows = [];
  body.split('\n').forEach((ln, i) => {
    rows.push(`<div class="rawrow"><span class="rawln">${i + 1}</span><span class="rawtext">${esc(ln) || ' '}</span></div>`);
  });
  return `<div class="raw-view">${rows.join('')}</div>`;
}

function renderResponseBody(f){
  // 消息不在详情 JSON 里 —— 由 wsPanel 内部轮询 /api/flow/{id}/ws 增量拉取。
  if(state.respTab === 'sse') return renderSseTab(f);
  if(state.respTab === 'ws') return renderWSPanel(f);
  if(state.respTab === 'headers'){
  return renderRespHdrBlock(f);   // ：响应头补齐与请求头同构的工具条
  }
  if(state.respTab === 'trailers'){
    return renderTrailerTab(f.respTrailers, '无响应尾字段');
  }
  if(state.respTab === 'raw'){
    if(currentRespViewKey(f) === 'hex')
      return `<div class="det-scroll${isSideWrapped('resp')?' wrap':''}"><div class="hex-view-inner">${renderHexView(respRawBytesDecoded(f))}</div></div>`;
    if(autoRespBodyReadable(f) && respPartial(f) && !f._largeRawLoaded && !f._largeLoading && !f._rawPartialTried && !respBodyOver(f, LARGE_RAW_MAX)){ f._rawPartialTried = true; setTimeout(() => loadLargeRespText(f, 'raw', undefined, { silent: true }), 0); }
    return renderRespRawText(f);
  }
  if(state.respTab === 'intercept') return renderInterceptorPanel(f, 'resp');
  if(state.respTab === 'earlyHint') return renderEarlyHintTab(f);
  if(state.respTab === 'setCookie') return renderRespSetCookie(f);
  if(state.respTab === 'console')   return renderConsoleTab(f);

  const plan = respBodyPlan(f);
  const body = f.respBody || '';
  const view = currentRespViewKey(f);
  // 响应体超过 10MiB 时不自动渲染，改为灰字提示并支持双击按需加载。
  // 只拦文本类子视图；Hex/Image/表单/解码走各自通道，不受这条闸门约束。
  // 去截断：内存副本不完整时自动拉全文（≤10MiB 自动；>10MiB 走下方双击闸门）
  if((view === 'json' || view === 'tree' || view === 'raw') && autoRespBodyReadable(f) && respPartial(f) && !f._largeBodyLoaded && !f._largeLoading && !f._partialTried && !respBodyOver(f, LARGE_BODY_MAX)){ f._partialTried = true; setTimeout(() => loadLargeRespText(f, state.respTab === 'raw' ? 'raw' : 'body', undefined, { silent: true }), 0); }
  if((view === 'json' || view === 'tree' || view === 'raw') && !f._largeBodyLoaded && respBodyOver(f, LARGE_BODY_MAX)){
    return `<div class="det-scroll">${largeTextGateHTML('respLargeBody', '双击加载大文本数据')}</div>`;
  }
  // 图片视图不依赖 respBody —— 二进制经 JSON 序列化会被 U+FFFD 破坏，它走 respBodyBase64 或 /body/decoded
  if(view === 'image') return renderImageView(f);
  // ?lite=1 剥离了大响应体：非图片视图按需拉取
  if(isRespBodyLite(f)){
    if(f._respBodyLoadErr){
      return `<div class="det-scroll"><div class="empty-hdr">加载响应体失败：${esc(f._respBodyLoadErr)}</div></div>`;
    }
    ensureRespBodyLoaded(f, { needBytes: view === 'hex' || view === 'multiparts' || view === 'decoded' })
      .then(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'resp') : (state._detailCache === f ? f : null); if(cur) renderDetailBody(cur); })
      .catch(() => { const cur = typeof resolveCurrentDetailFlow === 'function' ? resolveCurrentDetailFlow(f, 'resp') : (state._detailCache === f ? f : null); if(cur) renderDetailBody(cur); });
    return `<div class="det-scroll"><div class="img-loading" aria-busy="true">正在加载响应体…</div></div>`;
  }
  // ：响应体也能解析表单（urlencoded / multipart），与请求侧同构
  if(view === 'urlencode' || view === 'multiparts'){
    if(plan.spec) return kvRenderTable(plan.spec, f, 'resp');
    return `<div class="det-scroll"><div class="empty-hdr">（无表单字段）</div></div>`;
  }
  const hasB64 = !!((f._respBytes instanceof Uint8Array && f._respBytes.length) || f.respBodyBase64);
  if(!body && !hasB64){
    // 内存副本为空但完整字节已落盘（二进制/超限）⇒ Hex 直接读文件前 256KB
    if(view === 'hex' && f.respBodyFile){
      return `<div class="det-scroll"><div class="hex-view-inner" data-bodyfile-hex="${esc(f.id)}"></div>`
        + `<div class="u-muted-pad6">来自原始文件的前 256KB（完整文件请用「另存为」）</div></div>`;
    }
    const omit = String(f.respBodyOmitted || '');
    const omitText = omit === 'spool_evicted' ? '（原始正文文件已被清理）'
      : omit === 'spool_failed' ? '（正文落盘失败，未保留内存副本）'
      : omit === 'binary_type' ? '（二进制内容，未保留文本副本）'
      : omit === 'too_large' ? '（响应体过大，未保留内存副本）'
      : '（空响应体）';
    return `<div class="det-scroll"><div class="empty-hdr">${omitText}</div></div>`;
  }
  const wrapped = isSideWrapped('resp');
  const wrapCls = wrapped ? ' wrap' : '';
  const _ctRespV = f.respContentType || headerVal(f.respHeaders, 'content-type') || '';
  const _bytesRespV = (f._respBytes instanceof Uint8Array) ? f._respBytes.subarray(0, 8192) : firstBytes(f.respBodyBase64, 8192);
  const _clsRespV = classifyBody(body, _bytesRespV, _ctRespV, f.url);
  let inner;
  if(view === 'hex'){
    inner = renderHexView((f._respBytes instanceof Uint8Array) ? f._respBytes : (f.respBodyBase64 ? bytesFromBase64(f.respBodyBase64) : body));
  }
  else if(view === 'tree') inner = renderJSONView(body, { bytes: _bytesRespV, ct: _ctRespV, url: f.url, id: f.id, part: 'resptree', wrap: wrapped });
  else if(view === 'raw') inner = renderRawView(body, _clsRespV.lang, { bytes: _bytesRespV, ct: _ctRespV, url: f.url, id: f.id, part: 'respraw', wrap: wrapped });
  else if(view === 'decoded') return renderDecodedBody(f._respBytes || f.respBodyBase64, body, f.respContentType, 'resp', f);
  else inner = renderJSONView(body, { bytes: _bytesRespV, ct: _ctRespV, url: f.url, id: f.id, part: 'respjson', wrap: wrapped });
  return `<div class="det-scroll${wrapCls}">${inner}</div>`;
}

// 见 SPEC/ref §10
// 工具条：搜索过滤 / 清空显示 / 自动滚动到最新 / 跳顶 / 跳底 / 换行。
// 消息不在详情 JSON 里（长连接可持续产生上千条），由这里 1s 轮询
// /api/flow/{id}/ws?after=N 增量拉取；切走会话或页签即停。
const WS_OP_LABEL = { ping:'PING', pong:'PONG', close:'CLOSE' };

let wsPanel = null;   // { id, timer, count, msgs, open, filter, autoScroll, wrap, expanded:Set }

function renderWSPanel(f){
  // 换了会话 → 重置状态（同一会话重渲染保留筛选与滚动位置）
  if(!wsPanel || wsPanel.id !== f.id || wsPanel.source !== flowSource(f)){
    wsStopPolling();
    wsPanel = {
      id: f.id, source: flowSource(f), timer: 0, count: 0, msgs: [], open: true,
      filter: '', autoScroll: true, wrap: false, expanded: new Set(),
      holds: [], state: null, editorOpen: false, holdOpen: false,
      editMode: 'send', editHoldId: 0, editSeq: -1, editDir: 'up', editKind: 'text', editText: '',
      pending: false,
    };
  }
  // 拉一次；实时会话才轮询（历史批次是静态快照，不轮询）。
  wsFetch();
  if(!isBatchTab()){ if(!wsPanel.timer) wsPanel.timer = setInterval(wsFetch, 1000); }
  else wsStopPolling();
  // 已有消息（切走再切回、或本会话之前拉过）时，不等 fetch 立即重画一遍 ——
  // 否则 wsFetch 拉到 after=count 无增量就跳过 wsRenderList，列表会停在空白。
  if(wsPanel.msgs.length) setTimeout(() => wsRenderList(), 0);

  return `
    <div class="ws-view" id="wsView">
      <div class="ws-bar">
        <input data-qsearch class="ws-filter" id="wsFilter" placeholder="筛选消息…" value="${esc(wsPanel.filter)}">
        <button class="tb ${wsPanel.autoScroll?'on':''}" id="wsAuto" title="自动滚动到最新（开关）">${qSvg('ui_auto_scroll')}</button>
        <button class="tb" id="wsTop" title="滚动到顶部">${qSvg('ui_scroll_top')}</button>
        <button class="tb" id="wsBot" title="滚动到底部">${qSvg('ui_scroll_bottom')}</button>
        <button class="tb ${wsPanel.wrap?'on':''}" id="wsWrap" title="换行（开关）">${qSvg('ic_action_word_wrap')}</button>
        <button class="tb" id="wsClear" title="清空显示（不影响记录）">${qSvg('ic_action_cancel')}</button>
        <button class="tb" id="wsSend" title="主动发送一条消息（方向可选）">${qSvg('ic_action_send')}</button>
        <button class="tb" id="wsHold" title="挂起消息：放行前可改写或丢弃">${qSvg('ic_action_suspend_request')}</button>
        <span class="ws-stat" id="wsStat"></span>
      </div>
      ${detNotesBlockHTML(f, 'ws')}
      <div id="wsPanels"></div>
      <div class="ws-list" id="wsList"><div class="empty-hdr">加载中…</div></div>
    </div>`;
}

function wsFetch(){
  if(!wsPanel || wsPanel.pending || wsPanel.clearing || wsPanel.reloading) return;   // 校正/重取期间不拉，避免回填
  const panel = wsPanel;
  wsPanel.pending = true;
  fetch(flowApiBase(wsPanel.id, wsPanel.source) + '/ws' + (isBatchTab() ? '' : '?after=' + wsPanel.count))
    .then(r => r.ok ? r.json() : Promise.reject(r.status))
    .then(data => {
      if(wsPanel !== panel) return;
      wsPanel.pending = false;
      if(data.messages && data.messages.length){
        if(isBatchTab()){
          wsPanel.msgs = data.messages.slice();
          wsPanel.count = wsPanel.msgs.length;
        } else {
          wsPanel.msgs = wsPanel.msgs.concat(data.messages);
          wsPanel.count += data.messages.length;
        }
        wsRenderList();
      } else if(isBatchTab()){
        wsPanel.msgs = []; wsPanel.count = 0; wsRenderList();
      }
      if(typeof data.open === 'boolean') wsPanel.open = data.open;
      wsApplyState(data);
      wsUpdateStat();
    })
    .catch(() => { if(wsPanel === panel) wsPanel.pending = false; });
}

function wsStopPolling(){
  if(wsPanel && wsPanel.timer){ clearInterval(wsPanel.timer); wsPanel.timer = 0; }
}

function wsUpdateStat(){
  const el = document.getElementById('wsStat');
  if(!el || !wsPanel) return;
  const up = wsPanel.msgs.filter(m => m.dir === 'up').length;
  const down = wsPanel.msgs.length - up;
  const state_ = wsPanel.open ? '' : '（已关闭）';
  const heldN = (wsPanel.holds || []).length;
  el.textContent = `发送 ${up} · 接收 ${down}${heldN ? ' · 挂起 ' + heldN : ''}${state_}`;
}

function wsVisibleMsgs(){
  if(!wsPanel) return [];
  const q = wsPanel.filter.trim().toLowerCase();
  if(!q) return wsPanel.msgs;
  return wsPanel.msgs.filter(m => {
    if(WS_OP_LABEL[m.kind]) return WS_OP_LABEL[m.kind].toLowerCase().includes(q);
    return (m.text || '').toLowerCase().includes(q) || m.kind.includes(q);
  });
}

function wsRenderList(){
  const list = document.getElementById('wsList');
  if(!list || !wsPanel) return;
  const msgs = wsVisibleMsgs();
  const keep = list.scrollTop;   // 增量追加时不打断用户翻看
  const atBottom = list.scrollTop + list.clientHeight >= list.scrollHeight - 4;
  if(!msgs.length){
    list.innerHTML = `<div class="empty-hdr">${wsPanel.filter ? '（无匹配消息）' : '暂无消息'}</div>`;
  } else {
    list.innerHTML = msgs.map((m, i) => wsMsgHTML(m, i)).join('');
  }
  // 自动滚动：仅当开关打开且用户本来就贴着底部（或刚换了过滤条件）时才贴底
  if(wsPanel.autoScroll && (atBottom || wsPanel.filter)) list.scrollTop = list.scrollHeight;
  else list.scrollTop = keep;
}

// WS 消息体做代码着色（与「原始/Raw」同一套 token 色）。
// 判定**严格**（JSON.parse 成功）—— 被截断的消息天然解析失败 ⇒ 保持纯文本（用户选定口径）。
// 结果缓存在消息对象上（`wsRenderList` 是整表重刷，缓存避免每次重算）。
function wsTextHTML(m){
  if(m._hl !== undefined) return m._hl;
  const text = m.text || '';
  let html;
  if(m.trunc || text.length > VIEW_MAX){
    html = esc(text);
  } else {
    try{ JSON.parse(text); html = text.split('\n').map(syntaxLine).join('\n'); }
    catch(e){ html = esc(text); }
  }
  m._hl = html;
  return html;
}

// 去截断：按需拉取 ws 消息完整正文（超过预览的部分在消息日志里）。
async function wsFullText(m){
  if(!m) return '';
  if(!m.trunc || !(m.fileLen > 0)) return m.text || '';
  if(m._fullText !== undefined) return m._fullText;
  const sz = Number(m.size || m.fileLen || 0);
  if(sz > 32 * 1024 * 1024){ toast('该消息过大（' + fmtSize(sz) + '），不在界面展开'); return m.text || ''; }
  try{
    const r = await fetch(flowApiBase(wsPanel.id, wsPanel.source) + '/wsmsg?seq=' + encodeURIComponent(m.seq));
    if(!r.ok){ const d = await r.json().catch(() => ({})); toast('加载全文失败：' + ((d && d.error) || ('HTTP ' + r.status))); return m.text || ''; }
    m._fullText = new TextDecoder('utf-8').decode(new Uint8Array(await r.arrayBuffer()));
    return m._fullText;
  }catch(e){ toast('加载全文失败：' + (e && e.message || e)); return m.text || ''; }
}
function wsMsgHTML(m, i){
  const label = WS_OP_LABEL[m.kind];
  const arrow = m.dir === 'up' ? '\u2191' : '\u2193';
  const t = new Date(m.ts || Date.now());
  const hh = String(t.getHours()).padStart(2,'0') + ':' + String(t.getMinutes()).padStart(2,'0') + ':' + String(t.getSeconds()).padStart(2,'0');
  // （A17）：挂起项按 seq 与消息行挂上钩
  const held = (wsPanel.holds || []).find(h => h.seq === m.seq && m.seq !== undefined);
  let body;
  if(label){
    body = `<span class="ws-ctl ws-ctl-${m.kind}">${label}</span>` + (m.kind === 'close' && m.size ? `<span class="ws-size">${m.size} B</span>` : '');
  } else {
    // 解不开的压缩帧：正文其实是压缩字节，**必须标注**，否则用户会把乱码当业务内容
    const opq = m.opaque ? '<span class="ws-badge ws-badge-opq" title="permessage-deflate 压缩，且压缩窗口跨消息延续，无法逐条独立解压 —— 下方是压缩字节">压缩·未解码</span>' : '';
    const streamBadge = m.streamed ? '<span class="ws-badge ws-badge-opq" title="超大消息：流式转发，正文完整落盘但不驻留内存 ⇒ 不支持改写 / 挂起">流式</span>' : '';
    const capBadge = m.capped ? '<span class="ws-badge ws-badge-opq" title="ws 消息日志达单文件上限（默认 512MB），本条正文只保存了前一段">日志达上限</span>' : '';
    const text = m.text || '';
    const expanded = wsPanel.expanded.has(i);
    body = opq + streamBadge + capBadge + `<span class="ws-text${wsPanel.wrap ? ' wrap' : ''}${expanded ? ' expanded' : ''}">${wsTextHTML(m)}${m.trunc ? '<span class="ws-trunc">' + (m.capped ? '预览 · 日志达上限（仅前 ' + fmtSize(Number(m.fileLen || 0)) + '）' : '预览 · 全文 ' + fmtSize(Number(m.fileLen || m.size || 0))) + '</span>' : ''}</span>`;
  }
  const inj = m.injected ? '<span class="ws-badge ws-badge-inj" title="由界面主动发送，不来自任何一端">注入</span>' : '';
  const zip = m.zipped ? '<span class="ws-badge ws-badge-zip" title="permessage-deflate 压缩，已解出明文">压缩</span>' : '';
  const drop = m.dropped ? '<span class="ws-badge ws-badge-drop" title="已丢弃，没有转发给对端">已丢弃</span>' : '';
  const acts = [];
  if(held){
    acts.push(`<button data-wsact="allow" data-hold="${held.id}" title="原样放行（帧字节不变）">放行</button>`);
    acts.push(`<button data-wsact="modify" data-hold="${held.id}" class="ws-live" title="改完正文再放行">改写放行</button>`);
    acts.push(`<button data-wsact="drop" data-hold="${held.id}" class="danger" title="丢弃，不转发给对端">丢弃</button>`);
  } else if(!label && m.editable){
    acts.push(`<button data-wsedit="1" title="载入这条消息的正文，编辑后作为新消息发送">编辑并发送</button>`);
  }
  if(!label && m.trunc && m.fileLen > 0){
    acts.push(`<button data-wsfull="${m.seq}" title="按需加载完整正文（落盘日志，分段读取）">加载全文</button>`);
  }
  return `<div class="ws-item ${m.dir} ${m.kind}${m.dropped ? ' dropped' : ''}${held ? ' held' : ''}" data-wsidx="${i}" data-seq="${m.seq}">
    <span class="ws-dir">${arrow}</span>
    <span class="ws-idx">${i + 1}</span>
    ${inj}${zip}${drop}
    ${body}
    <span class="ws-size">${fmtSize(m.size || 0)}</span>
    <span class="ws-time">${hh}</span>
    <span class="ws-acts">${acts.join('')}</span>
  </div>`;
}
