// ============================================================
// 开合动效原语（工单 #28 移植；首个浮层类消费方 = #30 的 QSEL 下拉）。
// 移植自旧前端 web/js/layer.js 的 QMOTION 核心（:297-360、:591-655），
// 语义逐条对应：
// - 关闭 = 业务态立即生效（调用方先改 DOM），视觉退场挂 .qm-leaving +
//   pointer-events:none 播退场动画，动画结束（animationend 或 ms+45 兜底）移除类；
// - 重开打断退场 = qmCancelLeave（清计时器 + 摘 .qm-leaving）；
// - body.booting 期间不播（isBooting() 直接返回，业务态照常生效）；
// - 退场时长按类各取其令牌：menu → --m-exit-menu（默认 120ms）、
//   fold → --m-exit-fold（165ms）、dlg → --m-exit-dlg（155ms）；ms<=0 不播；
// - 档位只改写 --m-* 令牌（tokens.css 的 motion-eco / motion-reduced 两块），
//   本引擎不复制第二套关键帧；减弱档由各组件把入场/退场换绑到
//   qmFadeIn / qmFadeOut（linear）——旧前端 dialogs_extra.css / qmenu_tokens.css 同款。
//
// 与旧前端的差异（有意）：
// - 旧引擎用 MutationObserver + 全站 class 词表（classify）自动守护；新前端组件
//   显式调用本 API（Svelte 组件树没有旧的全局 class 词表，显式调用点即登记点）；
// - 未移植：animateHeight（折叠区）、revealRows/collapseRows（规则文件夹）、
//   MutationObserver 引擎、三个全窗编辑形态特例（那些窗口未迁移）——随消费方工单补。
// ============================================================

/** 退场类别（决定取哪枚 --m-exit-* 令牌） */
export type QmKind = 'menu' | 'dlg' | 'fold';

const EXIT_VAR: Record<QmKind, string> = {
  menu: '--m-exit-menu',
  dlg: '--m-exit-dlg',
  fold: '--m-exit-fold',
};

const EXIT_FALLBACK: Record<QmKind, number> = { menu: 120, dlg: 155, fold: 165 };

interface LeaveState {
  t: ReturnType<typeof setTimeout>;
  onEnd: (ev: Event) => void;
  done: boolean;
}

const leaveTimers = new WeakMap<Element, LeaveState>();

/** 减弱档（body.motion-reduced）判定 */
export function qmReduced(): boolean {
  const b = document.body;
  return !!(b && b.classList.contains('motion-reduced'));
}

/** 启动期（body.booting）判定：启动期间不播动效 */
export function qmBooting(): boolean {
  const b = document.body;
  return !!(b && b.classList.contains('booting'));
}

/** 从 body 上的令牌读时长（ms/s 都认），解析不了回退 fallback（旧前端 dur() 同语义） */
export function qmDur(varName: string, fallback: number): number {
  try {
    const raw = getComputedStyle(document.body || document.documentElement)
      .getPropertyValue(varName)
      .trim();
    if (raw) {
      const n = parseFloat(raw);
      if (isFinite(n) && n >= 0) {
        return raw.includes('ms') ? n : raw.includes('s') ? n * 1000 : n;
      }
    }
  } catch {
    /* ignore */
  }
  return fallback;
}

/** 重开打断退场：清退场计时器与 animationend 监听、摘 .qm-leaving */
export function qmCancelLeave(el: Element): void {
  if (!el) return;
  const st = leaveTimers.get(el);
  if (st) {
    clearTimeout(st.t);
    if (st.onEnd) el.removeEventListener('animationend', st.onEnd);
    leaveTimers.delete(el);
  }
  if (el.classList && el.classList.contains('qm-leaving')) el.classList.remove('qm-leaving');
}

/**
 * 视觉退场（业务态已由调用方立即生效）：挂 .qm-leaving + pointer-events:none
 * （CSS 由组件绑定：animation: <退场关键帧> var(--m-exit-<kind>) var(--ease-exit) forwards），
 * animationend（仅本元素）或 ms+45 兜底后摘类。booting 期间不播（直接返回）。
 */
export function qmStartLeave(el: HTMLElement, kind: QmKind): void {
  if (!el || !el.classList || qmBooting()) return;
  if (el.dataset && el.dataset.qmRemoving === '1') return;
  qmCancelLeave(el);
  const ms = qmDur(EXIT_VAR[kind], EXIT_FALLBACK[kind]);
  if (ms <= 0) return;
  el.classList.add('qm-leaving');
  const done = (): void => {
    const cur = leaveTimers.get(el);
    if (!cur || cur.done) return;
    cur.done = true;
    clearTimeout(cur.t);
    if (cur.onEnd) el.removeEventListener('animationend', cur.onEnd);
    leaveTimers.delete(el);
    el.classList.remove('qm-leaving');
  };
  const onEnd = (ev: Event): void => {
    if (ev && ev.target === el) done();
  };
  el.addEventListener('animationend', onEnd);
  leaveTimers.set(el, { t: setTimeout(done, ms + 45), onEnd, done: false });
}

/**
 * 动态插入浮层的退场 + 移除：先让出 id（挪到 data-qm-old-id，防新实例撞 id）、
 * 置 data-qm-removing、摘业务态类（show/on/open）、挂 .qm-leaving，动画完 remove()。
 * 未连接或 booting 直接 remove。
 */
export function qmLeaveAndRemove(el: HTMLElement, kind: QmKind): void {
  if (!el) return;
  if (el.dataset && el.dataset.qmRemoving === '1') return;
  if (el.id) {
    el.dataset.qmOldId = el.id;
    el.removeAttribute('id');
  }
  if (!el.isConnected || qmBooting()) {
    el.remove();
    return;
  }
  const ms = qmDur(EXIT_VAR[kind], EXIT_FALLBACK[kind]);
  if (ms <= 0) {
    el.remove();
    return;
  }
  el.dataset.qmRemoving = '1';
  qmCancelLeave(el);
  el.classList.remove('show', 'on', 'open');
  el.classList.add('qm-leaving');
  const done = (): void => {
    const cur = leaveTimers.get(el);
    if (!cur || cur.done) return;
    cur.done = true;
    clearTimeout(cur.t);
    if (cur.onEnd) el.removeEventListener('animationend', cur.onEnd);
    leaveTimers.delete(el);
    el.remove();
  };
  const onEnd = (ev: Event): void => {
    if (ev && ev.target === el) done();
  };
  el.addEventListener('animationend', onEnd);
  leaveTimers.set(el, { t: setTimeout(done, ms + 45), onEnd, done: false });
}

/**
 * style.display 控制的浮层退场（同三令牌）：挂 .qm-leaving 播退场，
 * 动画完执行 hideFn（或 display='none'）；booting / 已隐藏直接收。
 */
export function qmLeaveStyle(el: HTMLElement, kind: QmKind, hideFn?: () => void): void {
  const hide = (): void => {
    if (hideFn) hideFn();
    else el.style.display = 'none';
  };
  if (!el || qmBooting() || el.style.display === 'none') {
    if (el) qmCancelLeave(el);
    hide();
    return;
  }
  qmCancelLeave(el);
  const ms = qmDur(EXIT_VAR[kind], EXIT_FALLBACK[kind]);
  if (ms <= 0) {
    hide();
    return;
  }
  el.classList.add('qm-leaving');
  const done = (): void => {
    const cur = leaveTimers.get(el);
    if (!cur || cur.done) return;
    cur.done = true;
    clearTimeout(cur.t);
    if (cur.onEnd) el.removeEventListener('animationend', cur.onEnd);
    leaveTimers.delete(el);
    el.classList.remove('qm-leaving');
    hide();
  };
  const onEnd = (ev: Event): void => {
    if (ev && ev.target === el) done();
  };
  el.addEventListener('animationend', onEnd);
  leaveTimers.set(el, { t: setTimeout(done, ms + 45), onEnd, done: false });
}
