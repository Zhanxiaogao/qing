// ============================================================
// 悬停抑制（壳契约义务，工单 #28）。
// 移植自旧前端 web/js/caption_theme_edx.js:933-948（verbatim 语义）：
// - window.__qingStaleHover() 给 <html> 加 stale-hover（壳在隐藏窗口前 Eval 调用；
//   类本身在入口 HTML 解析期就挂上——窗口刚显示时上次的 CSS :hover 还在，
//   不抑制会让关闭钮闪红）；
// - 只有「真实鼠标移动」（movementX / movementY 非零）才清除——忽略 Windows
//   在光标静止时窗口出现可能发出的合成 mousemove；
// - visibilitychange（隐藏与显示都）重新置位（belt）。
// CSS 效果见 styles/primitives.css（压掉标题栏按钮 hover/active）。
// ============================================================

/** 安装悬停抑制（入口启动调用；幂等由「模块每页加载一次」保证） */
export function installStaleHover(): void {
  const root = document.documentElement;
  const clear = (): void => {
    if (root.classList.contains('stale-hover')) root.classList.remove('stale-hover');
  };
  window.__qingStaleHover = (): void => {
    root.classList.add('stale-hover');
  };
  // 忽略 movement=0 的合成 mousemove：只有真实鼠标移动才恢复 hover
  window.addEventListener(
    'mousemove',
    (e: MouseEvent) => {
      if (!e || (e.movementX === 0 && e.movementY === 0)) return;
      clear();
    },
    { passive: true },
  );
  // 隐藏 / 显示转换都保持抑制，直到真实鼠标移动
  document.addEventListener('visibilitychange', () => {
    root.classList.add('stale-hover');
  });
}
