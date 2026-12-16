// 双内核入口解析（#23 e2e 底座）。
//
// self 模式（默认）由 global-setup 自举两个无壳内核：
//   · 「新前端内核」QING_NEW_UI=all —— tests/legacy/ 之外的用例默认打它；
//   · 「旧前端内核」QING_NEW_UI=0 —— 旧版特征测试（tests/legacy/ 目录）默认打它。
// 用例归属（「默认」）按 spec 文件路径判定（defaultKernel）：路径含 /tests/legacy/ ⇒ 旧前端内核，
// 否则新前端内核。helpers/uisrv.ts 的 apiBase()/gotoBooted() 都经它解析，spec 无需自行选内核。
//
// 显式入口供跨内核用例使用：
//   · newUiApiBase() / legacyApiBase() —— 强制指定内核；
//   · 新旧窗口互通类用例（跨窗口同步，同一 browser context 走真实 storage 事件）必须同内核，
//     固定走新前端内核：旧页面走未迁移路由、新页面走已迁移路由。
//
// external 模式（QING_E2E_URL 直连 .app）只有单个实例：两个入口都解析到同一个地址，
// 旧版特征测试用 skipIfExternal() 显式跳过。
import { test } from '@playwright/test';
import { externalUrl, readState, type ServerState } from './server-state';

/** 内核选择：new = 新前端内核（QING_NEW_UI=all）；old = 旧前端内核（QING_NEW_UI=0） */
export type Kernel = 'new' | 'old';

/** 旧版特征测试目录（相对 e2e/tests/）：该目录下的 spec 默认打旧前端内核 */
export const LEGACY_SPEC_DIR = 'tests/legacy/';

interface Entry {
  mode: ServerState['mode'];
  apiBase: string;
}

function entry(kernel: Kernel): Entry {
  const ext = externalUrl();
  if (ext) return { mode: 'external', apiBase: ext };
  const state = readState();
  if (!state || !state.newFrontend || !state.oldFrontend) {
    throw new Error(
      '找不到双内核状态 e2e/.state/server.json —— 请通过 playwright test 运行（global-setup 负责自举双内核）',
    );
  }
  return { mode: state.mode, apiBase: (kernel === 'new' ? state.newFrontend : state.oldFrontend).apiBase };
}

/**
 * 用例归属：当前 spec 文件 → 默认内核。
 * tests/legacy/ ⇒ 旧前端内核；其余（含 defaultKernel 在 test 上下文之外时）⇒ 新前端内核。
 */
export function defaultKernel(): Kernel {
  try {
    const file = test.info().file.replace(/\\/g, '/');
    return file.includes(`/${LEGACY_SPEC_DIR}`) ? 'old' : 'new';
  } catch {
    return 'new';
  }
}

/** 新前端内核直连地址（external 模式 = 唯一实例） */
export function newUiApiBase(): string {
  return entry('new').apiBase;
}

/** 旧前端内核直连地址（external 模式 = 唯一实例） */
export function legacyApiBase(): string {
  return entry('old').apiBase;
}

/** 当前运行模式：self = 双内核自举；external = 单实例直连 */
export function kernelMode(): ServerState['mode'] {
  return entry('new').mode;
}

/**
 * external 模式显式跳过（旧版特征测试专用）：external 直连的 .app 只有一个内核实例，
 * 没有独立的旧前端内核可打。用例开头调用即可（test.skip(condition, reason)）。
 */
export function skipIfExternal(): void {
  test.skip(
    kernelMode() === 'external',
    'external 模式只有单个内核实例（直连 .app），无独立旧前端内核 —— 旧版特征测试仅 self 模式适用',
  );
}
