// ============================================================
// 子窗标题栏手势与贴靠布防（工单 #28）。
// 移植自旧前端 web/js/caption_theme_edx.js（bindCaptionGestures :780-814、
// setCaptionSnapHover :816-823），语义逐条对应：
// - 拖拽：mousedown 记屏幕坐标起点，window mousemove 超过 4px 阈值才一次性调
//   winStartDrag（按钮按下期间左键松开 / window blur 取消）；
// - 拖拽区排除交互控件（verbatim 选择器，与旧前端一致）；
// - 双击标题栏空白 → winToggleMaximize → 同步最大化状态；
// - 右键标题栏空白 → winShowSystemMenu(client × devicePixelRatio 取整)；
//   函数不存在时放行（不 preventDefault，浏览器原生菜单照常）；
// - 悬停 / 松开最大化按钮 → winArmSnap(按钮矩形四边 × devicePixelRatio 取整)，
//   按住任何按键（e.buttons）时不布防；
// - window.setCaptionSnapHover(bool)：壳在贴靠布局弹出 / 收起时 Eval 调用，
//   切换最大化按钮的 snap-hover 类并给出提示（提示走共享悬停提示）。
//
// 与旧前端的两处探测时点差异（均为工单「调用时探测」铁律的更严格执行）：
// - winShowSystemMenu / winArmSnap 在事件回调里即时探测（旧前端在绑定时探测一次；
//   mac 壳注入晚于绑定，绑定时快照会漏）；
// - 桥函数缺失时包装函数返回 false、不发起调用（旧前端裸调用 window.winStartDrag()）。
// ============================================================
import { hasMacShell, hasShellFn, macShell, shellWindow } from '../shell';
import { hideTip, showTip } from './tip';

/** 拖拽 / 手势排除的交互控件选择器（verbatim，caption_theme_edx.js:781） */
const CONTROLS =
  'button,a,input,select,textarea,.menu-drop,.md-sub,.ctb-win,.menubar-right';

/** 拖拽触发阈值（屏幕坐标下 hypot ≤ 4px 不算拖动，verbatim 语义） */
const DRAG_THRESHOLD = 4;

function hitControls(e: MouseEvent): boolean {
  const t = e.target;
  return !!(t && t instanceof Element && t.closest(CONTROLS));
}

/**
 * 绑定标题栏手势。`syncMaxState` 在双击切换最大化后调用（与旧前端一致）。
 * 返回解绑函数（组件卸载时清理；入口页生命周期内通常不会触发）。
 */
export function bindCaptionGestures(
  bar: HTMLElement,
  maxButton: HTMLElement | null,
  syncMaxState: () => void,
): () => void {
  let start: [number, number, number, number] | null = null;
  const cancel = (): void => {
    start = null;
  };
  const onMouseDown = (e: MouseEvent): void => {
    start =
      e.button === 0 && !hitControls(e)
        ? [e.screenX, e.screenY, e.clientX, e.clientY]
        : null;
  };
  const onMouseMove = (e: MouseEvent): void => {
    if (!start) return;
    if (!(e.buttons & 1)) {
      cancel();
      return;
    }
    const dx = e.screenX - start[0] || e.clientX - start[2];
    const dy = e.screenY - start[1] || e.clientY - start[3];
    if (Math.hypot(dx, dy) <= DRAG_THRESHOLD) return;
    cancel(); // 一次性：之后到下次 mousedown 前不再触发
    void shellWindow.startDrag().then((ok) => {
      if (!ok) macShell.drag();
    });
  };
  const onDblClick = (e: MouseEvent): void => {
    if (e.button !== 0 || hitControls(e)) return;
    if (hasShellFn('winToggleMaximize')) {
      void shellWindow.toggleMaximize().then(syncMaxState).catch(() => {});
    } else if (hasMacShell()) {
      macShell.zoom();
    }
  };
  const onContextMenu = (e: MouseEvent): void => {
    if (hitControls(e) || !hasShellFn('winShowSystemMenu')) return;
    e.preventDefault();
    const scale = window.devicePixelRatio;
    void shellWindow.showSystemMenu(Math.round(e.clientX * scale), Math.round(e.clientY * scale));
  };
  bar.addEventListener('mousedown', onMouseDown);
  window.addEventListener('mousemove', onMouseMove);
  window.addEventListener('mouseup', cancel, true);
  window.addEventListener('blur', cancel);
  bar.addEventListener('dblclick', onDblClick);
  bar.addEventListener('contextmenu', onContextMenu);

  const unarm: (() => void)[] = [];
  if (maxButton) {
    // 调用时探测（e.buttons 非零 = 按住其他键，不布防）
    const arm = (e: MouseEvent): void => {
      if (e.buttons || !hasShellFn('winArmSnap')) return;
      const r = maxButton.getBoundingClientRect();
      const scale = window.devicePixelRatio;
      void shellWindow.armSnap(
        Math.round(r.left * scale),
        Math.round(r.top * scale),
        Math.round(r.right * scale),
        Math.round(r.bottom * scale),
      );
    };
    maxButton.addEventListener('mouseenter', arm);
    maxButton.addEventListener('mouseup', arm);
    unarm.push(() => {
      maxButton.removeEventListener('mouseenter', arm);
      maxButton.removeEventListener('mouseup', arm);
    });
  }
  return () => {
    bar.removeEventListener('mousedown', onMouseDown);
    window.removeEventListener('mousemove', onMouseMove);
    window.removeEventListener('mouseup', cancel, true);
    window.removeEventListener('blur', cancel);
    bar.removeEventListener('dblclick', onDblClick);
    bar.removeEventListener('contextmenu', onContextMenu);
    for (const fn of unarm) fn();
  };
}

/**
 * 安装 `window.setCaptionSnapHover`（壳契约：壳 Eval `window.setCaptionSnapHover?.(bool)`）。
 * 子窗用 #ctbMax；按钮未渲染（无壳）时静默无操作——壳 Eval 用可选链调用，缺按钮不得抛错。
 * active=true：按钮加 snap-hover 类 + 经共享悬停提示显示按钮中点下缘的提示；
 * active=false：移除类并收起提示。
 */
export function installSnapHover(getMaxButton: () => HTMLElement | null): void {
  window.setCaptionSnapHover = (active: boolean) => {
    const btn = getMaxButton();
    if (!btn) return;
    btn.classList.toggle('snap-hover', active);
    if (active) {
      const r = btn.getBoundingClientRect();
      showTip(btn, r.left + r.width / 2, r.bottom);
    } else {
      hideTip();
    }
  };
}
