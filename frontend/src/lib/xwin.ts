// ============================================================
// 跨窗口传参兼容层（工单 #29）。
//
// 旧前端用 70+ 个 `qing.*` localStorage 键做跨窗口传参：写方 setItem，浏览器向同源
// 其它页面派发真实 storage 事件（写方页面自己不派发）；普通子窗关闭只是隐藏、重开
// 不重载，「重开」只靠一次 storage 事件拿新参数。这里提供通用机制：
//   · defineSignal —— 把一个键封装成带类型的读写 + 订阅句柄。Phase 0 只封装
//     qing.qr.url（src/features/qr.ts），其余键随各自窗口迁移时照此模式封装，
//     不改写任何旧键的语义；
//   · 统一 storage 监听枢纽（只认 qing. 前缀，同旧 bindCrossWindowSync 的守卫）；
//   · 窗口惯例 —— 重新可见 / 聚焦时对每个已订阅信号「复活」重读（工单 #29 新增
//     要求：真实壳里后台窗口可能错过 storage 事件；隐藏期间不轮询，复活时主动
//     重读收敛）。
// `signalCrossWindowSync`（localStorage.setItem('qing.sync', Date.now())）这类
// 「通知刷新」信号由迁移对应窗口的工单按需封装，这里不预置。
// ============================================================

/** 信号变化的原因：storage = 其它页面写键的真实事件；revive = 本页面复活时的主动重读 */
export type SignalCause = 'storage' | 'revive';

export interface SignalCodec<T> {
  /** 原始串（null = 键不存在 / 被移除）→ 类型化值 */
  decode(raw: string | null): T;
  /** 类型化值 → 原始串（返回 null 表示移除该键） */
  encode(value: T): string | null;
}

export interface XSignal<T> {
  readonly key: string;
  /** 类型化读取（localStorage 不可用时按「键不存在」解码） */
  get(): T;
  /** 类型化写入（encode 为 null 时移除键） */
  set(value: T): void;
  /**
   * 订阅变化：同源其它页面写键（真实 storage 事件）与本页面「复活」
   * （重新可见 / 聚焦时的主动重读）都会回调。返回解绑函数。
   */
  subscribe(fn: (value: T, cause: SignalCause) => void): () => void;
}

/** 纯字符串信号（如 qing.qr.url，非 JSON；键不存在 → null） */
export function stringCodec(): SignalCodec<string | null> {
  return { decode: (raw) => raw, encode: (v) => v };
}

/** JSON 信号（键不存在或解析失败 → fallback；后续窗口迁移时照此封装带参键） */
export function jsonCodec<T>(fallback: T): SignalCodec<T> {
  return {
    decode(raw) {
      if (raw == null) return fallback;
      try {
        return JSON.parse(raw) as T;
      } catch {
        return fallback;
      }
    },
    encode(value) {
      return JSON.stringify(value);
    },
  };
}

function readRaw(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

interface Sub {
  key: string;
  deliver(raw: string | null, cause: SignalCause): void;
}

const subs: Sub[] = [];
let hubBound = false;

/** 全页共享一个 storage 监听 + 一组复活监听（同键多订阅者也只派发一次） */
function ensureHub(): void {
  if (hubBound) return;
  hubBound = true;
  window.addEventListener('storage', (e) => {
    // 只认 qing. 前缀（与旧 bindCrossWindowSync 同款守卫）；clear() 的 e.key=null 不分发
    if (!e || !e.key || e.key.indexOf('qing.') !== 0) return;
    for (const s of [...subs]) if (s.key === e.key) s.deliver(e.newValue, 'storage');
  });
  // 窗口惯例：重新可见 / 聚焦时主动重读已订阅信号（visibilitychange 只在转 visible 时发）
  const revive = () => {
    if (document.visibilityState !== 'visible') return;
    for (const s of [...subs]) s.deliver(readRaw(s.key), 'revive');
  };
  window.addEventListener('focus', revive);
  document.addEventListener('visibilitychange', revive);
}

export function defineSignal<T>(key: string, codec: SignalCodec<T>): XSignal<T> {
  ensureHub();
  return {
    key,
    get() {
      return codec.decode(readRaw(key));
    },
    set(value: T) {
      const raw = codec.encode(value);
      try {
        if (raw == null) localStorage.removeItem(key);
        else localStorage.setItem(key, raw);
      } catch {
        /* 存储不可用：静默（与旧实现同口径） */
      }
    },
    subscribe(fn) {
      const sub: Sub = { key, deliver: (raw, cause) => fn(codec.decode(raw), cause) };
      subs.push(sub);
      return () => {
        const i = subs.indexOf(sub);
        if (i >= 0) subs.splice(i, 1);
      };
    },
  };
}
