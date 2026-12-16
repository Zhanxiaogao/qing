// ============================================================
// 动效档位（#26 启动口径 + #29 跨窗口实时同步）。
//
// 移植自旧前端 web/js/flow_context.js:242-288（applyMotionMode）。
// 档位只改写 --m-* 令牌（tokens.css 里 body.motion-eco / body.motion-reduced 两块），
// 不复制第二套关键帧。
//
// 两段式（与旧前端同构）：
// ① 首帧前：入口 HTML 的内联脚本把 motion-eco / motion-reduced 类预置到 body；
// ② 启动：bootMotion() 补齐 data-motion 行为标记并按 matchMedia 归档「跟随系统」，
//    随后 bindMotionSync() 接管跨窗口实时跟随（storage）与系统档位变化。
// ============================================================
import { defineSignal, stringCodec } from './xwin';

export type MotionMode = 'system' | 'full' | 'eco' | 'reduced';

export const MOTION_KEY = 'qing.motion';

function sysPrefersReducedMotion(): boolean {
  try {
    return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  } catch {
    return false;
  }
}

/**
 * 应用动效档位：system 按 prefers-reduced-motion 现算生效档；
 * 落 body[data-motion]（行为标记）与 motion-eco / motion-reduced 两个类（令牌改写开关）。
 * persist=true 时写 localStorage（设置面板归后续工单；启动路径恒 false）。
 */
export function applyMotionMode(mode: string, persist: boolean): MotionMode {
  const m: MotionMode = mode === 'full' || mode === 'eco' || mode === 'reduced' ? mode : 'system';
  const eff = m === 'system' ? (sysPrefersReducedMotion() ? 'reduced' : 'full') : m;
  document.body.dataset.motion = m;
  document.body.classList.toggle('motion-eco', eff === 'eco');
  document.body.classList.toggle('motion-reduced', eff === 'reduced');
  if (persist) {
    try {
      localStorage.setItem(MOTION_KEY, m);
    } catch {
      /* ignore */
    }
  }
  return m;
}

/** 启动读本地档位并应用（同旧前端 flow_context.js 的启动 IIFE；实时监听见 bindMotionSync） */
export function bootMotion(): MotionMode {
  let saved: string | null = null;
  try {
    saved = localStorage.getItem(MOTION_KEY);
  } catch {
    saved = null;
  }
  return applyMotionMode(saved ?? 'system', false);
}

let motionSyncBound = false;

/**
 * 接管启动后的档位实时跟随（每个入口在 bootMotion 之后调用一次；幂等；#29）：
 * · storage（主窗改档，真实事件）：按对端值重放 applyMotionMode（不落盘；
 *   新值缺失按 system，同旧 e.newValue || 'system' 口径）。
 * · 跟随系统时监听 prefers-reduced-motion 变化，系统减弱开关切换即时重算生效档。
 */
export function bindMotionSync(): void {
  if (motionSyncBound) return;
  motionSyncBound = true;
  defineSignal(MOTION_KEY, stringCodec()).subscribe((v, cause) => {
    if (cause === 'revive') return; // 档位无轮询语义；storage 足以实时跟随
    applyMotionMode(v ?? 'system', false);
  });
  try {
    const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
    const onSysChange = (): void => {
      if ((document.body.dataset.motion || 'system') === 'system') applyMotionMode('system', false);
    };
    if (typeof mq.addEventListener === 'function') mq.addEventListener('change', onSysChange);
  } catch {
    /* matchMedia 不可用：保持当前档位 */
  }
}
