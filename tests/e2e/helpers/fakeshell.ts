// 假壳夹具（工单 #24 后半）：在 Playwright 页面里注入「桌面壳会注入的 window.* 函数」，
// 记录每次调用（函数名、实参），并把 Windows 壳对页面执行的 Eval 脚本原样回放。
//
// 单一来源：src/core/internal/shellapi/testdata/shell-contract.json（#24 前半入库的字面量单源）——
// 注入名单与回放脚本都直接读盘，无第二副本、无测试期代码生成；Go 侧钉子测试
// （internal/shellapi/shellnails_test.go，接缝 C）钉住同一份来源的壳源码侧。
//
// 两种预设对应两个桌面壳的真实形态：
//   · windows：页面脚本运行前注入（addInitScript）；函数返回 Promise（webview Bind 形态）；
//   · mac：导航完成后才注入（晚于页面脚本；调用本函数时页面已加载则立即注入）；函数同步返回
//     true/false。真实 mac 壳不注入窗口控制函数 —— windowControl 组默认不在名单，
//     用 withWindowControls 按用例叠加，可选同步 / Promise 两种返回形态，验证两种形态与「调用时探测」。
// options.returns 可覆盖任意函数的返回值（如 { winIsMaximized: false }，未覆盖默认 true）。
// 夹具按用例注入：只有在用例里调用 installFakeShell 才生效，不做全局注入——
// 不用夹具的用例继续在无壳模式跑。external 模式（QING_E2E_URL 直连 .app）页面里有真实壳，
// 用例必须 skipIfExternal()，不得在真实壳上叠加假壳。
import * as fs from 'node:fs';
import * as path from 'node:path';
import type { Page } from '@playwright/test';
import { E2E_DIR } from './server-state';

// 入库单源（仓库根相对路径）
const SHELL_CONTRACT_FILE = path.resolve(
  E2E_DIR,
  '..',
  '..',
  'src',
  'core',
  'internal',
  'shellapi',
  'testdata',
  'shell-contract.json',
);

/** shell-contract.json 的一段壳 Eval 条目（script 逐字 = Windows 壳 .Eval( 的实参） */
export interface ShellEvalEntry {
  id: string;
  file: string;
  script: string;
  desc: string;
}

/** shell-contract.json 的一条注入名单条目（name = Windows 壳 Bind 名） */
export interface InjectedFunctionEntry {
  name: string;
  group: string;
}

interface ShellContractFile {
  schema: string;
  evals: ShellEvalEntry[];
  injectedFunctions: InjectedFunctionEntry[];
}

let contractCache: ShellContractFile | null = null;

/** 读入库单源（每个 worker 进程读一次；文件缺失 / schema 不对直接抛错，让用例响亮失败） */
export function shellContract(): ShellContractFile {
  if (contractCache) return contractCache;
  const raw = JSON.parse(fs.readFileSync(SHELL_CONTRACT_FILE, 'utf8')) as ShellContractFile;
  if (raw.schema !== 'qing-shell-contract/1') {
    throw new Error(`壳契约单源 schema 不认识：${raw.schema}（${SHELL_CONTRACT_FILE}）`);
  }
  if (!Array.isArray(raw.evals) || raw.evals.length === 0) {
    throw new Error(`壳契约单源缺 evals（${SHELL_CONTRACT_FILE}）`);
  }
  if (!Array.isArray(raw.injectedFunctions) || raw.injectedFunctions.length === 0) {
    throw new Error(`壳契约单源缺 injectedFunctions（${SHELL_CONTRACT_FILE}）`);
  }
  contractCache = raw;
  return raw;
}

/** 全部壳 Eval 的 id（回放用），顺序即入库顺序 */
export function shellEvalIds(): string[] {
  return shellContract().evals.map((e) => e.id);
}

/** 注入名单里指定分组的名字（不传 groups = 全部），顺序即入库顺序 */
export function injectedNames(...groups: string[]): string[] {
  const all = shellContract().injectedFunctions;
  const picked = groups.length ? all.filter((f) => groups.includes(f.group)) : all;
  return picked.map((f) => f.name);
}

/** 按 id 取一段壳 Eval 脚本（逐字，来自入库单源） */
export function shellEvalScript(id: string): string {
  const hit = shellContract().evals.find((e) => e.id === id);
  if (!hit) {
    throw new Error(
      `壳 Eval id 不存在：${id}（单源 src/core/internal/shellapi/testdata/shell-contract.json，可选：${shellEvalIds().join(', ')}）`,
    );
  }
  return hit.script;
}

/** 假壳预设：windows = 页面脚本前注入 + Promise 返回；mac = 导航完成后注入 + 同步布尔返回 */
export type FakeShellPreset = 'windows' | 'mac';

export interface FakeShellOptions {
  /** 默认 'windows' */
  preset?: FakeShellPreset;
  /** 覆盖指定函数的返回值（如 { winIsMaximized: false }；未覆盖默认 true） */
  returns?: Record<string, unknown>;
  /** 仅 mac 预设：按用例叠加窗口控制函数（真实 mac 壳不注入）。true = 同步返回（mac 形态）；'promise' = Promise 返回（windows 形态） */
  withWindowControls?: boolean | 'promise';
}

/** 页面内记录器的一笔调用 */
export interface FakeShellCall {
  name: string;
  args: unknown[];
}

interface FakeShellGlobal {
  preset: string;
  injectedAt: number;
  calls: FakeShellCall[];
}

interface InjectionConfig {
  preset: string;
  names: string[];
  async: boolean;
  returns: Record<string, unknown>;
}

// 注入脚本（自包含，注入端只传一个 JSON 配置）。可重复执行：记录器只建一次，名单可分批叠加
// （mac 预设 + 窗口控制叠加即两批）。函数用 Object.defineProperty 挂 window（可写可配置，
// 与 webview Bind 的 window.* 属性形态一致）。
function injectionScript(config: InjectionConfig): string {
  return `(() => {
  const cfg = ${JSON.stringify(config)};
  const W = window;
  if (!W.__qingFakeShell) {
    W.__qingFakeShell = { preset: cfg.preset, injectedAt: Date.now(), calls: [] };
  }
  const shell = W.__qingFakeShell;
  const has = (name, obj) => Object.prototype.hasOwnProperty.call(obj, name);
  const value = (name) => (has(name, cfg.returns) ? cfg.returns[name] : true);
  for (const name of cfg.names) {
    const fn = cfg.async
      ? function () { shell.calls.push({ name: name, args: Array.prototype.slice.call(arguments) }); return Promise.resolve(value(name)); }
      : function () { shell.calls.push({ name: name, args: Array.prototype.slice.call(arguments) }); return value(name); };
    Object.defineProperty(W, name, { value: fn, writable: true, configurable: true });
  }
})();`;
}

/**
 * 为当前页面注入假壳。windows 预设必须在 goto 之前调用（addInitScript 要赶在页面脚本前）；
 * mac 预设可在 goto 之前调用（注入挂到 load 事件，晚于页面脚本，与真实 mac 壳同时序），
 * 也可在 goto 之后调用（此时立即注入）。
 */
export async function installFakeShell(page: Page, options: FakeShellOptions = {}): Promise<void> {
  const preset = options.preset ?? 'windows';
  const returns = options.returns ?? {};
  if (preset === 'windows') {
    // webview Bind 形态：全部 40 个名字（25 开窗 + 2 置前 + 8 窗口控制 + 5 子窗自关闭），函数返回 Promise
    const config: InjectionConfig = { preset, names: injectedNames(), async: true, returns };
    await page.addInitScript(injectionScript(config));
    return;
  }
  // mac 形态：基础名单不含窗口控制（真实 mac 壳走系统红绿灯），同步返回
  const config: InjectionConfig = {
    preset,
    names: injectedNames('openWindow', 'activate', 'childClose'),
    async: false,
    returns,
  };
  const stack: InjectionConfig | null =
    options.withWindowControls === undefined
      ? null
      : {
          preset: `${preset}+windowControl`,
          names: injectedNames('windowControl'),
          async: options.withWindowControls === 'promise',
          returns,
        };
  const inject = async (): Promise<void> => {
    await page.evaluate(injectionScript(config));
    if (stack) await page.evaluate(injectionScript(stack));
  };
  const url = page.url();
  if (url && url !== 'about:blank') {
    await inject(); // 页面已加载：立即注入（仍晚于页面脚本）
    return;
  }
  page.on('load', () => {
    inject().catch(() => {
      /* 页面正在跳转等竞态：由 awaitFakeShell 的超时兜底暴露真问题 */
    });
  });
}

/** 页面记录器里的全部调用（未注入时返回空数组） */
export async function fakeShellCalls(page: Page): Promise<FakeShellCall[]> {
  return page.evaluate(() => {
    const shell = (window as unknown as { __qingFakeShell?: FakeShellGlobal }).__qingFakeShell;
    return shell ? shell.calls.map((c) => ({ name: c.name, args: Array.from(c.args) })) : [];
  });
}

/** 等假壳注入完成（mac 预设的注入发生在 load 之后，用例断言前先等它落地） */
export async function awaitFakeShell(page: Page, timeout = 5_000): Promise<void> {
  await page.waitForFunction(
    () => !!(window as unknown as { __qingFakeShell?: unknown }).__qingFakeShell,
    undefined,
    { timeout },
  );
}

/** 回放一段壳 Eval：把 Windows 壳对页面执行的脚本逐字打进页面（id 来自入库单源）；脚本抛错向上传播 */
export async function replayShellEval(page: Page, id: string): Promise<void> {
  await page.evaluate(shellEvalScript(id));
}
