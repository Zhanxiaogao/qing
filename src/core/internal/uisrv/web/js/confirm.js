// ---------- 通用确认弹窗（Promise<boolean>）----------
let _cfmResolve = null;
function openConfirm(opt){
  const o = opt || {};
  const dlg = $('#cfmDlg'), ovl = $('#cfmOverlay'), txt = $('#cfmText');
  if(!dlg || !txt) return Promise.resolve(false);
  // （复核 GAP-9）：确认框是最上层模态 —— Esc = 取消；
  // Ctrl+S 在此**吞掉**，不许穿透到下层表单直接保存/新增。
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
  // （复核 G1）：**重入保护** —— 上一条还没答复就又弹（连按 Delete / 连点两次菜单）时，
  // 旧实现会让第一条的 Promise **永远挂着**（那次动作静默丢失）。这里先把旧的那条按「取消」结掉。
  if(_cfmResolve){ const prev = _cfmResolve; _cfmResolve = null; prev(false); }
  if(typeof o.text === 'string') txt.textContent = o.text;
  else txt.innerHTML = o.html || '';
  const okB = $('#cfmOk'), noB = $('#cfmCancel');
  if(okB) okB.textContent = o.okText || t('common.delete');
  const done = (v)=>{
    dlg.classList.remove('show'); if(ovl) ovl.classList.remove('show');
    if(okB) okB.onclick = null; if(noB) noB.onclick = null; if(ovl) ovl.onclick = null;
    const r = _cfmResolve; _cfmResolve = null; if(r) r(v);
  };
  if(okB) okB.onclick = ()=>done(true);
  if(noB) noB.onclick = ()=>done(false);
  if(ovl) ovl.onclick = ()=>done(false);
  dlg.classList.add('show'); if(ovl) ovl.classList.add('show');
  return new Promise(res => { _cfmResolve = res; });
}

