// 全站选区作用域隔离（禁止跨独立数据区拖选与复制）。
// Why：浏览器原生 Selection 可跨越 user-select:none 壳层，把请求区与响应区
// （或日志、统计、AI 等相邻独立面板）一并拖蓝并拼进剪贴板。
// 策略：指针拖选期临时锁定其它作用域为不可选 + selectionchange 边界钳制 + copy 兜底。
window.QSELSCOPE = (() => {
  const SCOPE_SEL = [
    '[data-sel-scope]',
    '#reqBody',
    '#respBody',
    '#reqBodyStatus',
    '#respBodyStatus',
    '#respOverlayIn',
    '#statsList',
    '.ai-msgs',
    '.ai-hist-list',
    '.rest-req',
    '.rest-resp',
    '.qd-content',
  ].join(',');

  const EDITABLE_SEL = 'input,textarea,select,[contenteditable="true"],[contenteditable=""],.cm-editor,.cm-content';

  let dragScope = null;
  let mutedEls = [];
  let clamping = false;

  function toElement(node) {
    if (!node) return null;
    return node.nodeType === Node.ELEMENT_NODE ? node : node.parentElement;
  }

  function isEditableTarget(node) {
    const el = toElement(node);
    return !!(el && el.closest && el.closest(EDITABLE_SEL));
  }

  function scopeOf(node) {
    const el = toElement(node);
    if (!el || !el.closest) return null;
    return el.closest(SCOPE_SEL);
  }

  function isNodeSelectable(node) {
    const el = toElement(node);
    if (!el) return false;
    try {
      const us = getComputedStyle(el).userSelect;
      return us !== 'none';
    } catch (_e) {
      return true;
    }
  }

  function findEdgeText(scope, fromEnd) {
    const walker = document.createTreeWalker(scope, NodeFilter.SHOW_TEXT, null);
    let found = null;
    let cur = walker.nextNode();
    while (cur) {
      if (cur.data && cur.data.length > 0 && isNodeSelectable(cur)) {
        if (!fromEnd) return cur;
        found = cur;
      }
      cur = walker.nextNode();
    }
    return found;
  }

  function unlockMuted() {
    if (!mutedEls.length) return;
    for (let i = 0; i < mutedEls.length; i++) {
      mutedEls[i].removeAttribute('data-sel-muted');
    }
    mutedEls = [];
  }

  function lockOtherScopes(activeScope) {
    unlockMuted();
    if (!activeScope) return;
    const all = document.querySelectorAll(SCOPE_SEL);
    for (let i = 0; i < all.length; i++) {
      const el = all[i];
      if (el === activeScope || el.contains(activeScope) || activeScope.contains(el)) continue;
      el.setAttribute('data-sel-muted', '1');
      mutedEls.push(el);
    }
  }

  function isPointAfterScope(scope, node) {
    const pos = scope.compareDocumentPosition(node);
    return !!(pos & Node.DOCUMENT_POSITION_FOLLOWING);
  }

  function clampSelection(preferredScope) {
    if (clamping) return false;
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || sel.rangeCount === 0) return false;
    if (isEditableTarget(document.activeElement) || isEditableTarget(sel.anchorNode)) return false;

    const range = sel.getRangeAt(0);
    const startScope = scopeOf(range.startContainer);
    const endScope = scopeOf(range.endContainer);

    // 同一作用域内完全放行；两端均不在任何作用域且未包含多个作用域也放行（兼容壳层选区测试）
    if (startScope && startScope === endScope) return false;
    if (!startScope && !endScope) {
      // 防止 Range 从作用域外包住多个独立作用域（例如跨过 #reqPane 与 #respPane）
      const all = document.querySelectorAll(SCOPE_SEL);
      let firstHit = null;
      let hitCount = 0;
      for (let i = 0; i < all.length; i++) {
        const sc = all[i];
        try {
          if (range.intersectsNode(sc)) {
            if (!firstHit) firstHit = sc;
            hitCount++;
            if (hitCount > 1) break;
          }
        } catch (_e) {}
      }
      if (hitCount <= 1) return false;
      const keep = preferredScope || dragScope || firstHit;
      return applyClamp(sel, range, keep);
    }

    const anchorScope = scopeOf(sel.anchorNode);
    const keep = preferredScope || dragScope || anchorScope || startScope || endScope;
    if (!keep) return false;
    return applyClamp(sel, range, keep);
  }

  function applyClamp(sel, range, scope) {
    clamping = true;
    try {
      const anchorIn = !!(sel.anchorNode && scope.contains(sel.anchorNode));
      const focusIn = !!(sel.focusNode && scope.contains(sel.focusNode));

      // 优先保持 anchor 方向不变，仅把越界的 focus 端点钳制在作用域边缘，保证往回拖选时手感顺滑
      if (anchorIn && !focusIn && typeof sel.setBaseAndExtent === 'function') {
        const after = sel.focusNode ? isPointAfterScope(scope, sel.focusNode) : true;
        const edge = findEdgeText(scope, after);
        if (edge) {
          sel.setBaseAndExtent(sel.anchorNode, sel.anchorOffset, edge, after ? edge.data.length : 0);
        } else {
          sel.setBaseAndExtent(sel.anchorNode, sel.anchorOffset, scope, after ? scope.childNodes.length : 0);
        }
        return true;
      }

      const nr = document.createRange();
      if (scope.contains(range.startContainer)) {
        nr.setStart(range.startContainer, range.startOffset);
      } else {
        const first = findEdgeText(scope, false);
        if (first) nr.setStart(first, 0);
        else nr.setStart(scope, 0);
      }

      if (scope.contains(range.endContainer)) {
        nr.setEnd(range.endContainer, range.endOffset);
      } else {
        const last = findEdgeText(scope, true);
        if (last) nr.setEnd(last, last.data.length);
        else nr.setEnd(scope, scope.childNodes.length);
      }

      sel.removeAllRanges();
      sel.addRange(nr);
      return true;
    } catch (_e) {
      return false;
    } finally {
      clamping = false;
    }
  }

  function onPointerDown(e) {
    if (e.button !== 0) return;
    if (isEditableTarget(e.target)) {
      dragScope = null;
      unlockMuted();
      return;
    }
    const sc = scopeOf(e.target);
    dragScope = sc;
    if (sc) lockOtherScopes(sc);
    else unlockMuted();
  }

  function onPointerEnd() {
    if (dragScope) clampSelection(dragScope);
    dragScope = null;
    unlockMuted();
  }

  function init() {
    const root = document.documentElement;
    if (!root || root.dataset.selScopeBound === '1') return;
    root.dataset.selScopeBound = '1';
    root.addEventListener('pointerdown', onPointerDown, true);
    root.addEventListener('pointerup', onPointerEnd, true);
    root.addEventListener('pointercancel', onPointerEnd, true);
    window.addEventListener('blur', onPointerEnd, true);
    document.addEventListener('selectionchange', () => {
      clampSelection(dragScope);
    });
    document.addEventListener('copy', () => {
      clampSelection(dragScope);
    }, true);
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init, { once: true });
  } else {
    init();
  }

  return {
    scopeOf,
    clamp: () => clampSelection(dragScope),
    selector: SCOPE_SEL,
  };
})();
