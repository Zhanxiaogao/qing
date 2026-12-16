// ============================================================
// 原生能力感知（spec #18「基础设施底座」）：
// 对应旧前端 rules_rewrite_list.js 对 /api/health 中 nativeDialogs 字段的消费。
// 桌面壳进程（Windows / macOS）在 /api/health 中返回 nativeDialogs: true；
// 无壳内核 / 普通浏览器模式返回 false。前端据此决定是否渲染「选择文件/目录」
// 「打开文件夹」等原生对话框动作，避免画出点击必 501 的死按钮。
// ============================================================
import { getJSON } from './api/http';

interface HealthPayload {
  nativeDialogs?: boolean;
}

type NativeDialogsListener = (available: boolean) => void;

let cached: boolean | null = null;
let inflight: Promise<boolean> | null = null;
let inflightToken = 0;
const listeners: NativeDialogsListener[] = [];

function update(next: boolean): void {
  const prev = cached ?? false;
  cached = next;
  if (next !== prev) {
    for (const fn of [...listeners]) fn(next);
  }
}

/**
 * 探测当前内核是否具备原生对话框能力（取自 GET /api/health 的 nativeDialogs 字段）。
 * 首次成功结果在当前页面生命周期内缓存；传 force=true 可强制重新探测。
 * 网络错误或响应异常时回退 false（不缓存失败态，便于后续恢复重探）。
 */
export async function probeNativeDialogs(force = false): Promise<boolean> {
  if (!force && cached !== null) return cached;
  if (!force && inflight) return inflight;

  const token = ++inflightToken;
  const task = (async () => {
    try {
      const h = await getJSON<HealthPayload>('/api/health', { cache: 'no-store' });
      const available = Boolean(h && h.nativeDialogs);
      update(available);
      return available;
    } catch {
      return cached ?? false;
    } finally {
      if (inflightToken === token) inflight = null;
    }
  })();

  inflight = task;
  return task;
}

/** 同步读取最近一次探测到的 nativeDialogs 状态（未探测前为 false，与旧前端一致） */
export function hasNativeDialogs(): boolean {
  return cached ?? false;
}

/** 订阅 nativeDialogs 状态变化；返回退订函数 */
export function subscribeNativeDialogs(fn: NativeDialogsListener): () => void {
  listeners.push(fn);
  return () => {
    const idx = listeners.indexOf(fn);
    if (idx >= 0) listeners.splice(idx, 1);
  };
}
