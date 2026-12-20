// ============================================================
// 悬停提示单例（工单 #28；全站唯一浮层，#rcTip）。
// 移植自旧前端 web/js/rules_rewrite_editor.js:1610-1862 的 RCTIP，
// 悬停提示行为约定，语义逐条对应：
// ① 只有横向截断（scrollWidth > clientWidth + 1，只认 overflow: hidden/clip；
//    auto/scroll 与 table 结构收手——用户能自己滚）或显式声明（data-tip /
//    data-tip-always="1"）才显示；截断优先于显式文案（截断时显示「对应的值」）；
// ② data-tip-always="1" 最高优先（真值不在可见文本里）；
// ③ 内容只走 textContent（URL 按 [/?&=#] 断开插 <wbr>），不渲染 HTML；
//    data-tip-k 可选第二段等宽小字；
// ④ 按指针位置定位（偏移 +12/+16，放不下翻转并夹紧视口），显示后不跟随；
//    计时期间持续记录最新指针位置，到点用最新坐标 show；
// ⑤ 300ms 统一延迟；pointerdown / scroll / window blur / resize 收起；
// ⑥ Esc 只关提示（stopImmediatePropagation 阻断后续 Esc 处理器），不连带关浮层；
// ⑦ 层级 var(--z-max)，高于全部弹窗；
// ⑧ mouseover 时把原生 title 搬成 data-tip（adoptTitle，压制系统黄条）；
// ⑨ 提示自身过高时可进入并纵向滚动（.scrollable，离开延时 150ms 关）。
// 出现与消失的过渡走动效令牌（--m-micro / --ease-enter），减弱档无过渡
// （styles/primitives.css，与旧前端 windows_views.css / dialogs_extra.css 同值）。
// ============================================================

/** 装饰元素：计算「对应的值」时剔除（verbatim，旧前端 DECOR） */
const DECOR =
  '.qlist-badge,.rp-mark,.org-badge,.gw-tag,.rw-ind,.rw-foldind,.qs-cnt,svg,img,input,button';

/** 只认被裁（hidden/clip）不认可滚动的容器；遇到表格结构收手（verbatim，旧前端 TRUNC_STOP） */
const TRUNC_STOP = 'table,tbody,thead,tr';

/** 显示延迟（ms，verbatim 旧前端 DELAY） */
const DELAY = 300;
const USER_SCROLL_WINDOW_MS = 160;
const BLUR_DEBOUNCE_MS = 80;

/** 提示指针偏移（px） */
const OFFSET_X = 12;
const OFFSET_Y = 16;

/** 视口夹紧留白（px） */
const EDGE = 8;

let tip: HTMLDivElement | null = null;
let timer: ReturnType<typeof setTimeout> | 0 = 0;
let closeTimer: ReturnType<typeof setTimeout> | 0 = 0;
let blurTimer: ReturnType<typeof setTimeout> | 0 = 0;
let userScrollUntil = 0;
let cur: Element | null = null;
let pending: { node: Element; x: number; y: number } | null = null;
let lastX = 0;
let lastY = 0;
let track = false;
let mounted = false;

function tipEl(): HTMLDivElement {
  if (tip && tip.isConnected) return tip;
  const el = document.createElement('div');
  el.id = 'rcTip';
  el.setAttribute('data-testid', 'hover-tip');
  el.hidden = true;
  el.addEventListener('mouseenter', () => {
    if (closeTimer) {
      clearTimeout(closeTimer);
      closeTimer = 0;
    }
    if (timer) {
      clearTimeout(timer);
      timer = 0;
    }
    pending = null;
  });
  el.addEventListener('mouseleave', (e: MouseEvent) => {
    const rt = e.relatedTarget;
    if (rt && cur && cur.contains(rt as Node)) return;
    hideTip();
  });
  document.body.appendChild(el);
  tip = el;
  return el;
}

/** 「对应的值」：去掉装饰子元素后的正文，空白归一成单空格 */
export function tipTextOf(node: Element | null): string {
  if (!node) return '';
  const c = node.cloneNode(true) as Element;
  const dec = c.querySelectorAll(DECOR);
  for (const d of Array.from(dec)) {
    if (d.parentNode) d.parentNode.removeChild(d);
  }
  return String(c.textContent ?? '')
    .replace(/\s+/g, ' ')
    .trim();
}

/** 从 node 向上找最近的「被裁」容器；可滚动容器 / 表格结构返回 null */
function truncBox(node: Element): Element | null {
  let e: Element | null = node;
  while (e && e.nodeType === 1 && e !== document.body && e !== document.documentElement) {
    const cs = getComputedStyle(e);
    const ox = cs.overflowX;
    if ((ox === 'hidden' || ox === 'clip') && String(e.textContent ?? '').trim()) return e;
    if (ox === 'auto' || ox === 'scroll') return null;
    if (e.matches(TRUNC_STOP)) return null;
    e = e.parentElement;
  }
  return null;
}

function isTrunc(e: Element | null): boolean {
  return !!e && e.scrollWidth > e.clientWidth + 1;
}

/** 把原生 title 搬成 data-tip（幂等；不覆盖已有 data-tip；补 aria-label 后移除 title） */
function adoptTitle(node: Element): void {
  const e = node.closest('[title]');
  if (!e) return;
  const txt = String(e.getAttribute('title') ?? '');
  if (!txt) {
    e.removeAttribute('title');
    return;
  }
  if (!e.hasAttribute('data-tip')) {
    e.setAttribute('data-tip', txt);
    if (!e.hasAttribute('aria-label')) e.setAttribute('aria-label', txt);
  }
  e.removeAttribute('title');
}

/** mouseover 时把 target 归一成「稳定的提示主体」：显式 data-tip 优先，其次截断容器 */
function resolve(node: Element): Element | null {
  const hit = node.closest('[data-tip]');
  if (hit) return hit;
  return truncBox(node);
}

/** 收起提示（清计时器与指针追踪状态） */
export function hideTip(): void {
  if (timer) {
    clearTimeout(timer);
    timer = 0;
  }
  if (closeTimer) {
    clearTimeout(closeTimer);
    closeTimer = 0;
  }
  if (blurTimer) {
    clearTimeout(blurTimer);
    blurTimer = 0;
  }
  cur = null;
  pending = null;
  track = false;
  if (tip) {
    tip.classList.remove('show');
    tip.classList.remove('scrollable');
    tip.hidden = true;
  }
}

/** 内容拼装：纯 textContent + URL 断行（不渲染 HTML，verbatim 语义） */
function fillText(t: HTMLDivElement, txt: string): void {
  t.textContent = '';
  const span = document.createElement('span');
  span.className = 'tt-txt';
  const urlPattern = /https?:\/\/[^\s]+/gi;
  let match: RegExpExecArray | null;
  let start = 0;
  while ((match = urlPattern.exec(txt))) {
    span.appendChild(document.createTextNode(txt.slice(start, match.index)));
    const parts = match[0].split(/([/?&=#])/);
    for (const part of parts) {
      span.appendChild(document.createTextNode(part));
      if (/^[/?&=#]$/.test(part)) span.appendChild(document.createElement('wbr'));
    }
    start = match.index + match[0].length;
  }
  span.appendChild(document.createTextNode(txt.slice(start)));
  t.appendChild(span);
}

/**
 * 程序化显示（与旧前端 RCTIP.show 同签名）：判序 data-tip-always > 截断文本 > 显式 data-tip。
 * `setCaptionSnapHover` 用它把提示锚在按钮中点下缘。
 */
export function showTip(node: Element, x: number, y: number): void {
  let txt = '';
  const hasTip = !!(node.getAttribute && node.getAttribute('data-tip'));
  const tipTxt = hasTip ? String(node.getAttribute('data-tip') ?? '').trim() : '';
  const box = truncBox(node);
  if (hasTip && node.getAttribute('data-tip-always') === '1') {
    txt = tipTxt;
  } else if (box && isTrunc(box)) {
    txt = tipTextOf(box);
  } else if (hasTip) {
    txt = tipTxt;
  }
  if (!txt.trim()) return;
  const t = tipEl();
  fillText(t, txt);
  const qplat = (window as unknown as { QPLAT?: { formatShortcut?: (s: string) => string; formatShortcutText?: (s: string) => string } }).QPLAT;
  if (qplat && typeof qplat.formatShortcutText === 'function' && span.textContent) {
    // Only replace when no URL split nodes were inserted, to keep <wbr> intact.
    if (span.childNodes.length === 1 && span.childNodes[0].nodeType === Node.TEXT_NODE) {
      span.textContent = qplat.formatShortcutText(span.textContent);
    }
  }
  if (node.getAttribute && node.getAttribute('data-tip-k')) {
    const k = document.createElement('span');
    k.className = 'tt-k';
    const rawK = node.getAttribute('data-tip-k') || '';
    k.textContent = (qplat && typeof qplat.formatShortcut === 'function') ? qplat.formatShortcut(rawK) : rawK;
    t.appendChild(k);
  }
  t.classList.remove('scrollable');
  t.hidden = false;
  t.classList.add('show');
  if (t.scrollHeight > t.clientHeight + 1) t.classList.add('scrollable');
  const w = t.offsetWidth;
  const h = t.offsetHeight;
  let left = x + OFFSET_X;
  let top = y + OFFSET_Y;
  if (left + w > window.innerWidth - EDGE) {
    left = Math.max(EDGE, x - w - OFFSET_X);
    left = Math.min(left, window.innerWidth - w - EDGE);
    left = Math.max(EDGE, left);
  }
  if (top + h > window.innerHeight - EDGE) {
    top = Math.max(EDGE, y - h - OFFSET_Y);
    top = Math.min(top, window.innerHeight - h - EDGE);
    top = Math.max(EDGE, top);
  }
  t.style.left = Math.round(left) + 'px';
  t.style.top = Math.round(top) + 'px';
}

/** 计时调度：300ms 后用（追踪中的）最新指针位置显示 */
function schedule(node: Element, x: number, y: number): void {
  if (timer) {
    clearTimeout(timer);
    timer = 0;
  }
  cur = node;
  lastX = x;
  lastY = y;
  const hasPtr = !(x === 0 && y === 0);
  track = hasPtr;
  timer = setTimeout(() => {
    timer = 0;
    track = false;
    if (cur !== node || !node.isConnected) return;
    let px = lastX;
    let py = lastY;
    if (!hasPtr) {
      const rr = node.getBoundingClientRect();
      px = rr.left + Math.min(24, rr.width / 2);
      py = rr.top + Math.min(16, rr.height / 2);
    }
    showTip(node, px, py);
  }, DELAY);
}

/**
 * 安装全站悬停提示（入口启动调用一次；幂等）。
 * 全部监听挂 document / window 捕获阶段（与旧前端一致）；这里是共享原语
 * 所在的 lib/ui，不属于「自建浮层 / 点外关闭」禁令范围（#27 lint 豁免共享原语）。
 */
export function mountTip(): void {
  tipEl();
  if (mounted) return;
  mounted = true;
  // 计时期间持续记录最新指针位置（修「提示不在鼠标指示区域」）；closeTimer 期间同步 pending
  document.addEventListener(
    'pointermove',
    (e: PointerEvent) => {
      if (closeTimer && pending) {
        pending.x = e.clientX;
        pending.y = e.clientY;
      }
      if (!track) return;
      lastX = e.clientX;
      lastY = e.clientY;
    },
    true,
  );
  document.addEventListener(
    'mouseover',
    (e: MouseEvent) => {
      const target = e.target;
      if (!target || !(target instanceof Element)) return;
      if (tip && tip.contains(target)) {
        if (closeTimer) {
          clearTimeout(closeTimer);
          closeTimer = 0;
        }
        if (timer) {
          clearTimeout(timer);
          timer = 0;
        }
        pending = null;
        return;
      }
      if (closeTimer) {
        if (cur && cur.contains(target)) {
          clearTimeout(closeTimer);
          closeTimer = 0;
          pending = null;
        } else {
          adoptTitle(target);
          const next = resolve(target);
          pending = next ? { node: next, x: e.clientX, y: e.clientY } : null;
        }
        return;
      }
      adoptTitle(target);
      const node = resolve(target);
      if (!node || node === cur) return;
      schedule(node, e.clientX, e.clientY);
    },
    true,
  );
  document.addEventListener(
    'mouseout',
    (e: MouseEvent) => {
      if (
        pending &&
        pending.node.contains(e.target as Node) &&
        !(e.relatedTarget && e.relatedTarget instanceof Node && pending.node.contains(e.relatedTarget))
      ) {
        pending = null;
      }
      if (!cur || (tip && tip.contains(e.target as Node)) || !cur.contains(e.target as Node)) return;
      const to = e.relatedTarget instanceof Node ? e.relatedTarget : null;
      if (to && tip && tip.contains(to)) return;
      if (to && cur.contains(to)) return;
      if (tip && tip.classList.contains('show') && tip.classList.contains('scrollable')) {
        if (closeTimer) clearTimeout(closeTimer);
        closeTimer = setTimeout(() => {
          const next = pending;
          hideTip();
          if (next && next.node.isConnected) schedule(next.node, next.x, next.y);
        }, 150);
      } else {
        hideTip();
      }
    },
    true,
  );
  document.addEventListener(
    'pointerdown',
    (e: PointerEvent) => {
      if (tip && tip.classList.contains('scrollable') && tip.contains(e.target as Node)) return;
      hideTip();
    },
    true,
  );
  // 提示自身的滚动与非用户程序化滚动不触发收起；blur 经 80ms 防抖复检 !document.hasFocus()
  const inTip = (t: EventTarget | null): boolean =>
    !!(tip && t instanceof Node && (t === tip || tip.contains(t)));
  const isTipActive = (): boolean =>
    !!(cur || timer || (tip && tip.classList.contains('show')));
  const isTypingTarget = (el: EventTarget | null): boolean => {
    if (!(el instanceof HTMLElement)) return false;
    const tag = el.tagName;
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable;
  };
  const isScrollKey = (key: string): boolean =>
    key === 'PageUp' ||
    key === 'PageDown' ||
    key === 'Home' ||
    key === 'End' ||
    key === 'ArrowUp' ||
    key === 'ArrowDown' ||
    key === ' ';
  window.addEventListener(
    'wheel',
    (e: WheelEvent) => {
      if (!isTipActive() || inTip(e.target)) return;
      userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    },
    { capture: true, passive: true },
  );
  window.addEventListener(
    'touchmove',
    (e: TouchEvent) => {
      if (!isTipActive() || inTip(e.target)) return;
      userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    },
    { capture: true, passive: true },
  );
  document.addEventListener(
    'keydown',
    (e: KeyboardEvent) => {
      if (!isTipActive() || e.defaultPrevented || e.isComposing || e.keyCode === 229) return;
      if (!isScrollKey(e.key) || isTypingTarget(e.target) || inTip(e.target)) return;
      userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    },
    false,
  );
  window.addEventListener(
    'scroll',
    (e: Event) => {
      if (inTip(e.target)) return;
      if (Date.now() > userScrollUntil) return;
      hideTip();
    },
    true,
  );
  window.addEventListener('blur', () => {
    if (blurTimer) {
      clearTimeout(blurTimer);
      blurTimer = 0;
    }
    if (!isTipActive()) return;
    blurTimer = setTimeout(() => {
      blurTimer = 0;
      if (!isTipActive()) return;
      if (typeof document.hasFocus === 'function' && document.hasFocus()) return;
      hideTip();
    }, BLUR_DEBOUNCE_MS);
  });
  window.addEventListener('focus', () => {
    if (blurTimer) {
      clearTimeout(blurTimer);
      blurTimer = 0;
    }
  });
  window.addEventListener('resize', hideTip);
  // Esc 只关最内层：提示开着时阻断同一文档上后注册的 Esc 处理器
  document.addEventListener(
    'keydown',
    (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      if (tip && tip.classList.contains('show')) {
        hideTip();
        e.preventDefault();
        e.stopImmediatePropagation();
      }
    },
    true,
  );
}
