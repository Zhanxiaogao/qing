// ---------- 通用确认弹窗（Promise<boolean | 'ok' | 'alt' | 'cancel'>）----------
let _cfmResolve = null;
let _cfmCancelVal = false;
function openConfirm(opt){
  const o = opt || {};
  const dlg = $('#cfmDlg'), ovl = $('#cfmOverlay'), txt = $('#cfmText');
  const hasAlt = !!(typeof o.altText === 'string' && o.altText.trim());
  const cancelVal = hasAlt ? 'cancel' : false;
  if(!dlg || !txt) return Promise.resolve(cancelVal);
  // 确认框是最上层模态：Esc = 取消；Ctrl+S 在此吞掉，不许穿透到下层表单直接保存/新增。
  if(!window.__cfmKeysBound){
    window.__cfmKeysBound = true;
    if(window.LAYER && LAYER.regEsc){
      LAYER.regEsc({
        id: 'cfmDlg',
        priority: 100,
        isOpen: function(){
          const d = document.getElementById('cfmDlg');
          return !!(d && d.classList.contains('show'));
        },
        onEscape: function(){
          const c = document.getElementById('cfmCancel');
          if(c) c.click();
        }
      });
    }
    document.addEventListener('keydown', function(e){
      const d = document.getElementById('cfmDlg');
      if(!d || !d.classList.contains('show')) return;
      if((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && String(e.key || '').toLowerCase() === 's'){
        e.preventDefault(); e.stopImmediatePropagation();
      }
    }, true);
  }
  // 重入保护：上一条还没答复就又弹时，先把旧 Promise 按取消结掉，避免调用方永远挂起。
  if(_cfmResolve){
    const prev = _cfmResolve, prevCancel = _cfmCancelVal;
    _cfmResolve = null; _cfmCancelVal = false;
    prev(prevCancel);
  }
  if(typeof o.text === 'string') txt.textContent = o.text;
  else txt.innerHTML = o.html || '';
  const okB = $('#cfmOk'), noB = $('#cfmCancel'), altB = $('#cfmAlt');
  if(okB){
    okB.textContent = o.okText || t('common.delete');
    const isPrimary = o.okVariant === 'primary';
    okB.classList.toggle('danger', !isPrimary);
    okB.classList.toggle('primary', isPrimary);
  }
  if(altB){
    altB.hidden = !hasAlt;
    altB.textContent = hasAlt ? o.altText : '';
  }
  dlg.classList.toggle('has-alt', hasAlt);
  const done = (v)=>{
    dlg.classList.remove('show'); if(ovl) ovl.classList.remove('show');
    if(okB) okB.onclick = null; if(noB) noB.onclick = null; if(altB) altB.onclick = null; if(ovl) ovl.onclick = null;
    const r = _cfmResolve; _cfmResolve = null; _cfmCancelVal = false; if(r) r(v);
  };
  if(okB) okB.onclick = ()=>done(hasAlt ? 'ok' : true);
  if(altB) altB.onclick = hasAlt ? ()=>done('alt') : null;
  if(noB) noB.onclick = ()=>done(cancelVal);
  if(ovl) ovl.onclick = ()=>done(cancelVal);
  dlg.classList.add('show'); if(ovl) ovl.classList.add('show');
  return new Promise(res => { _cfmResolve = res; _cfmCancelVal = cancelVal; });
}

