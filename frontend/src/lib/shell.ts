// ============================================================
// 壳能力探测与窗口操作封装（工单 #28；Phase 0 只封装二维码窗口用到的
// 七个窗口控制函数，25 个开窗函数的封装随第一个调用方所在的工单补齐）。
//
// 铁律（工单正文 + spec #18「壳契约：新前端必须保住的义务」）：
// - 只在调用时做 `typeof window.* === 'function'` 探测，禁止模块加载时快照
//   （mac 桌面壳在导航完成后才注入，加载期快照会把「将有」误判为「没有」）；
// - 返回值一律按 Promise 消费：Windows 壳（webview Bind）返回 Promise，
//   mac 壳同步返回 true/false —— Promise.resolve() 把两种形态归一；
// - 函数不存在时不发起调用，包装函数返回 false 供上层走无壳回退，禁止裸调用；
// - 壳能力判据只认 typeof window.*，不用 /api/shell/caps（Windows 与无壳内核恒 501）。
// ============================================================

/** Phase 0 封装的窗口控制函数（= Windows 壳 windowControl 组中 /qr 用到的七个） */
export type WindowControlName =
  | 'winClose'
  | 'winMinimize'
  | 'winToggleMaximize'
  | 'winIsMaximized'
  | 'winStartDrag'
  | 'winShowSystemMenu'
  | 'winArmSnap';

const WIN: Record<string, unknown> = window as unknown as Record<string, unknown>;

/** 调用时探测：`window[name]` 此刻是不是函数（不快照、不缓存） */
export function hasShellFn(name: string): boolean {
  return typeof WIN[name] === 'function';
}

/**
 * 探测后调用并按 Promise 归一返回值。
 * - 函数缺失 ⇒ 不调用、返回 false（无壳回退）；
 * - 调用抛错 ⇒ 吞掉并返回 false（与旧前端 try/catch 空转同语义）；
 * - 返回值 `!== false` 视为成功（Windows 返回 Promise<void>，mac 同步 true）。
 */
async function invoke(name: WindowControlName, ...args: unknown[]): Promise<boolean> {
  if (!hasShellFn(name)) return false;
  try {
    const r = (WIN[name] as (...a: unknown[]) => unknown)(...args);
    return (await Promise.resolve(r)) !== false;
  } catch {
    return false;
  }
}

/** 七个窗口控制函数的探测式封装（全部返回 Promise<boolean>） */
export const shellWindow = {
  /** 关闭窗口（子窗标题栏 #ctbClose 与系统菜单「关闭」同一出口） */
  close: (): Promise<boolean> => invoke('winClose'),
  /** 最小化 */
  minimize: (): Promise<boolean> => invoke('winMinimize'),
  /** 切换最大化 / 还原 */
  toggleMaximize: (): Promise<boolean> => invoke('winToggleMaximize'),
  /**
   * 查询最大化状态。返回 `null` 表示无壳（函数不存在或调用异常）——调用方据此
   * 跳过同步，不覆盖当前图标态；`true` / `false` 为布尔查询结果（不复用 invoke
   * 的 `!== false` 语义，避免 undefined/null 被误判为 true）。
   */
  isMaximized: async (): Promise<boolean | null> => {
    if (!hasShellFn('winIsMaximized')) return null;
    try {
      const r = (WIN['winIsMaximized'] as () => unknown)();
      return Boolean(await Promise.resolve(r));
    } catch {
      return null;
    }
  },
  /** 进入系统拖拽（标题栏拖动超过阈值后由壳接管移动） */
  startDrag: (): Promise<boolean> => invoke('winStartDrag'),
  /** 在屏幕坐标 (x, y)（client × devicePixelRatio 取整）弹出系统菜单 */
  showSystemMenu: (x: number, y: number): Promise<boolean> =>
    invoke('winShowSystemMenu', x, y),
  /** 布防 Win11 贴靠布局：按钮矩形四边（× devicePixelRatio 取整，左上右下序） */
  armSnap: (left: number, top: number, right: number, bottom: number): Promise<boolean> =>
    invoke('winArmSnap', left, top, right, bottom),
};

interface MacShellBridge {
  drag?: () => unknown;
  zoom?: () => unknown;
}

export function hasMacShell(): boolean {
  const m = WIN['__qingMacShell'];
  return typeof m === 'object' && m !== null;
}

export const macShell = {
  drag: (): boolean => {
    if (!hasMacShell()) return false;
    try {
      const m = WIN['__qingMacShell'] as MacShellBridge;
      if (typeof m.drag === 'function') {
        m.drag();
        return true;
      }
    } catch {
      return false;
    }
    return false;
  },
  zoom: (): boolean => {
    if (!hasMacShell()) return false;
    try {
      const m = WIN['__qingMacShell'] as MacShellBridge;
      if (typeof m.zoom === 'function') {
        m.zoom();
        return true;
      }
    } catch {
      return false;
    }
    return false;
  },
};
