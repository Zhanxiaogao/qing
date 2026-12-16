// 被测 uisrv 访问助手：地址解析 + 启动完成判定 + 无壳/有壳环境探测 + toast 捕捉。
//
// 定位边界（工单 #15）：本套用例直连 uisrv 地址——
//   · 测「无壳回退路径」：typeof window.openXxx 探测失败 → 页内 toast / 抽屉；
//   · 测「窗口内（页面内）交互」；
//   · 不测桥（桥是壳注入的，直连地址上根本不存在）；壳层行为由 caps 断言 + 人工清单覆盖。
// 为让同一套用例能在「壳已注入」的环境（macos.yml 起 .app）复跑，回退用例先探测桥，
// 再按探测结果分支断言：无壳 ⇒ 断言回退提示；有壳 ⇒ 断言不出现回退提示。
import { expect, test, type Locator, type Page, type APIRequestContext } from '@playwright/test';
import { externalUrl, readState, type ServerState } from './server-state';

// 双内核缓存：按内核分别记入口（external 模式两键同为单实例）
let cached: Partial<Record<Kernel, { state: ServerState; apiBase: string }>> = {};

function entry(kernel: Kernel): { state: ServerState; apiBase: string } {
  const hit = cached[kernel];
  if (hit) return hit;
  const ext = externalUrl();
  if (ext) {
    const e = { state: { mode: 'external', apiBase: ext } as ServerState, apiBase: ext };
    cached.new = e;
    cached.old = e;
    return e;
  }
  const state = readState();
  if (!state || !state.newFrontend || !state.oldFrontend) {
    throw new Error(
      '找不到双内核状态 e2e/.state/server.json —— 请通过 playwright test 运行（global-setup 负责自举双内核）',
    );
  }
  const e = { state, apiBase: (kernel === 'new' ? state.newFrontend : state.oldFrontend).apiBase };
  cached[kernel] = e;
  return e;
}

/**
 * uisrv 直连地址（优先环境变量，其次 global-setup 落盘的状态文件）。
 *
 * 默认按**用例归属**解析（helpers/kernels.ts#defaultKernel）：spec 在 tests/legacy/ 下
 * ⇒ 旧前端内核，其余 ⇒ 新前端内核；external 模式（QING_E2E_URL）两入口同为唯一实例。
 * 跨内核用例传 `kernel` 显式指定（或直接用 newUiApiBase() / legacyApiBase()）。
 */
export function apiBase(kernel?: Kernel): string {
  return entry(kernel ?? defaultKernel()).apiBase;
}

export function serverState(): ServerState {
  return entry(defaultKernel()).state;
}

/**
 * 探测壳桥是否存在（macos.yml 起 .app 时壳会注入 window.openXxx 系列）。
 * 直连无壳内核时恒为 false。桥注入发生在页面 load 完成时，这里给 1.2s 宽限轮询
 * （与前端自身 200ms×25 的探测宽限同思路），无壳环境付出 1.2s 等待即返回 false。
 */
export async function hasShellBridge(page: Page): Promise<boolean> {
  const probe = () =>
    page.evaluate(
      () =>
        ['openSettingsWindow', 'openRewriteWindow', 'openDetailWindow'].some(
          (n) => typeof (window as unknown as Record<string, unknown>)[n] === 'function',
        ),
    );
  if (await probe()) return true;
  try {
    await page.waitForFunction(
      () =>
        ['openSettingsWindow', 'openRewriteWindow', 'openDetailWindow'].some(
          (n) => typeof (window as unknown as Record<string, unknown>)[n] === 'function',
        ),
      undefined,
      { timeout: 1200 },
    );
    return true;
  } catch {
    return false;
  }
}

/**
 * 被测内核带桌面壳的原生对话框 hook 时显式跳过（判据：/api/health 的 nativeDialogs）。
 *
 * 与 hasShellBridge 是两个独立的事实，不能互相代替：
 *   · hasShellBridge：**本页面**有没有被注入桥——取决于页面开在哪个 WebView 里；
 *   · 本探测：**内核进程**有没有注册壳 hook——self 模式自举的无壳内核恒为 false；
 *     直连 .app 时为 true（壳启动时注册了另存为 / 选择 / 定位）。
 * Playwright 自己的浏览器直连 .app 是「页面无桥、内核有 hook」的混合态：页面照常走无壳
 * 回退，但 /api/savefile、/api/reveal 这些桥会真的调到桌面壳——在 .app 上点下载会拉起
 * 真实的另存为对话框，并一直等到有人点掉它。
 *
 * 用例断言的是「无壳内核对壳桥回 501」的真实应答时，前提只在 self 模式成立：必须在任何
 * 会触发壳桥的交互**之前**调用本函数。
 */
export async function skipIfNativeDialogs(request: APIRequestContext, reason: string): Promise<void> {
  const health = await getJSON(request, '/api/health');
  test.skip(
    health.nativeDialogs === true,
    `被测内核已注册桌面壳的原生对话框 hook（/api/health nativeDialogs:true）—— ${reason}`,
  );
}

/**
 * 打开页面并等待「启动完成」：body.booting 移除 + #bootMask 骨架屏隐藏。
 * 同时收集未捕获异常（pageerror），返回数组供用例断言「启动无致命错误」。
 */
export async function gotoBooted(page: Page, path: string): Promise<Error[]> {
  const w = page as unknown as { __qingPageErrors?: Error[] };
  if (!w.__qingPageErrors) {
    w.__qingPageErrors = [];
    page.on('pageerror', (e) => w.__qingPageErrors!.push(e));
  }
  await page.goto(apiBase() + path, { waitUntil: 'load' });
  await page.waitForFunction(() => !document.body.classList.contains('booting'), undefined, {
    timeout: 20_000,
  });
  await expect(page.locator('#bootMask')).toBeHidden({ timeout: 5_000 });
  return w.__qingPageErrors;
}

/** 页面未捕获异常（需先经过 gotoBooted 才开始收集） */
export function pageErrors(page: Page): Error[] {
  return (page as unknown as { __qingPageErrors?: Error[] }).__qingPageErrors ?? [];
}

/**
 * 等待页内 toast（#toast.show）出现指定文案。
 * toast 自动 1.8s（纯文本）隐藏，所以默认窗口 1.5s；返回是否出现（供有壳/无壳分支断言）。
 */
export async function waitToast(page: Page, text: string, timeout = 1_500): Promise<boolean> {
  try {
    await page
      .locator('#toast.show')
      .filter({ hasText: text })
      .waitFor({ state: 'visible', timeout });
    return true;
  } catch {
    return false;
  }
}

/**
 * 先把元素滚到视口中部、等滚动静止，再点击。用于落在首屏之下的控件。
 *
 * 不能直接 locator.click()：Playwright 会「滚动 → 紧接着点击」，而 scroll 事件要到下一帧渲染更新才
 * 派发，晚于 click 处理器；旧前端的浮层普遍「滚动即关」（如设置页字体下拉），刚打开就会被关掉。
 * 滚到中部而不是刚露出：/settings 的滚动容器比视口高出 36px，贴着容器底边露出的控件中心点命不中，
 * Playwright 还会再滚一次。
 *
 * 「静止」= 元素矩形连续 5 帧不变，且期间没有任何 scroll 事件。点击前判两次：第一次等布局动画
 * （折叠分区展开）结束，否则现在滚入视口、等动画放完又落到视口外。
 */
export async function clickSettled(locator: Locator): Promise<void> {
  const settle = () =>
    locator.evaluate(
      (el) =>
        new Promise<void>((resolve, reject) => {
          const quietFrames = 5;
          const deadline = performance.now() + 3000;
          let quiet = 0;
          let lastRect = '';
          const onScroll = () => {
            quiet = 0;
          };
          window.addEventListener('scroll', onScroll, true);
          const done = (err?: Error) => {
            window.removeEventListener('scroll', onScroll, true);
            if (err) reject(err);
            else resolve();
          };
          const tick = () => {
            const r = (el as HTMLElement).getBoundingClientRect();
            const rect = `${r.left},${r.top},${r.width},${r.height}`;
            quiet = rect === lastRect ? quiet + 1 : 0;
            lastRect = rect;
            if (quiet >= quietFrames) return done();
            if (performance.now() > deadline) return done(new Error('布局与滚动 3s 内未静止'));
            requestAnimationFrame(tick);
          };
          requestAnimationFrame(tick);
        }),
    );
  await settle();
  await locator.evaluate((el) => (el as HTMLElement).scrollIntoView({ block: 'center', inline: 'nearest' }));
  await settle();
  await locator.click();
}

/** 简单 GET（走 Playwright request fixture，享受全局超时/报告集成） */
export async function getJSON(request: APIRequestContext, path: string): Promise<Record<string, unknown>> {
  const res = await request.get(apiBase() + path);
  expect(res.ok(), `GET ${path} → ${res.status()}`).toBeTruthy();
  return (await res.json()) as Record<string, unknown>;
}

// ==== 双内核入口（#23）。import 放在文件末尾是刻意的：保持与 #20 对本文件两处改动
// （顶部 import 行、waitToast 之后的 clickSettled）互不重叠，便于日后合并。 ====
import { defaultKernel, type Kernel } from './kernels';

export { newUiApiBase, legacyApiBase, skipIfExternal, kernelMode, defaultKernel, type Kernel } from './kernels';
