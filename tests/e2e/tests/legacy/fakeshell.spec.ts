// 假壳夹具 · 壳契约参考用例（工单 #24）：在旧前端内核上证明夹具可用——
// windows 预设（页面脚本运行前注入、函数返回 Promise）下，旧前端满足壳对页面的契约：
// 壳按元素 ID 操作的元素存在；页面在「壳函数存在」时按契约调用它们（typeof 探测 → 绑定 → 调用）。
// 函数名与 Eval 字面量一律取自入库单源 src/core/internal/shellapi/testdata/shell-contract.json
// （helpers/fakeshell.ts 直接读盘，无第二副本）；Go 侧钉子测试（internal/shellapi/shellnails_test.go，
// 接缝 C）钉住同一份来源的壳源码侧。夹具按用例注入：不调用 installFakeShell 的用例保持无壳。
// external 模式（QING_E2E_URL 直连 .app）只有单个内核实例、没有独立的旧前端内核 → 每条用例 skipIfExternal()
// （直连的页面里没有真实桥，跳过的理由是内核归属，不是与真实壳冲突）。
import { test, expect } from '@playwright/test';
import { gotoBooted, pageErrors } from '../../helpers/uisrv';
import { skipIfExternal } from '../../helpers/kernels';
import {
  installFakeShell,
  fakeShellCalls,
  replayShellEval,
  shellEvalIds,
  awaitFakeShell,
} from '../../helpers/fakeshell';

test.describe('假壳夹具 · 壳契约参考用例（旧前端，windows 预设）', () => {
  test('/qr 子窗：#ctbClose 存在且点击触发 winClose', async ({ page }) => {
    skipIfExternal();
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs, '假壳注入不得引入页面未捕获异常').toEqual([]);
    await expect(page.locator('#ctbClose'), '壳契约：子窗关闭按钮 #ctbClose 存在且可见').toBeVisible();
    await page.locator('#ctbClose').click();
    const calls = await fakeShellCalls(page);
    expect(
      calls.some((c) => c.name === 'winClose'),
      `点击 #ctbClose 应触发 window.winClose()，实际调用：${JSON.stringify(calls.map((c) => c.name))}`,
    ).toBe(true);
  });

  test('主窗：回放壳 Eval 的页面效果——退出遮罩、stale-hover、snap-hover、关闭按钮', async ({
    page,
  }) => {
    skipIfExternal();
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/');
    expect(errs).toEqual([]);
    // 回放前基线：启动完成 ⇒ 遮罩隐藏（.hide）
    await expect(page.locator('#bootMask')).toBeHidden();
    // 退出遮罩：改写 #bootMask / #bootText 为「正在退出…」并显示
    await replayShellEval(page, 'exit-mask');
    await expect(page.locator('#bootMask'), '壳契约：退出遮罩常驻元素按壳脚本显示').toBeVisible();
    await expect(page.locator('#bootText')).toHaveText('正在退出…');
    // 悬停抑制：给 <html> 挂 stale-hover。（旧前端在启动期自身也会置位一次，
    // 先摘掉再做增量断言——测试侧操作页面状态，不改旧前端文件。）
    await page.evaluate(() => document.documentElement.classList.remove('stale-hover'));
    expect(
      await page.evaluate(() => document.documentElement.classList.contains('stale-hover')),
      '前置：stale-hover 已摘掉',
    ).toBe(false);
    await replayShellEval(page, 'stale-hover-main');
    expect(
      await page.evaluate(() => document.documentElement.classList.contains('stale-hover')),
    ).toBe(true);
    // 贴靠布局：setCaptionSnapHover(true/false) 切换 #winMax 的 snap-hover
    await replayShellEval(page, 'snap-hover-show');
    expect(
      await page.evaluate(() => document.getElementById('winMax')?.classList.contains('snap-hover') ?? false),
      '壳契约：贴靠弹出 → #winMax.snap-hover',
    ).toBe(true);
    await replayShellEval(page, 'snap-hover-hide');
    expect(
      await page.evaluate(() => document.getElementById('winMax')?.classList.contains('snap-hover') ?? false),
      '壳契约：贴靠收起 → snap-hover 移除',
    ).toBe(false);
    // 系统菜单「关闭」：壳脚本派发 #winClose 的 click → 页面调用 winClose
    await replayShellEval(page, 'sysmenu-close-main');
    expect(
      (await fakeShellCalls(page)).some((c) => c.name === 'winClose'),
      '回放 sysmenu-close-main 应触发 window.winClose()',
    ).toBe(true);
    expect(pageErrors(page), '全部回放不得产生未捕获异常').toEqual([]);
  });

  test('主窗：回放退出落盘握手——__qingFlushHistory 之后以 winFinishClose 收尾', async ({ page }) => {
    skipIfExternal();
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/');
    expect(errs).toEqual([]);
    await replayShellEval(page, 'flush-history');
    // 契约形态：页面历史库落盘（无论走 __qingFlushHistory 异步回电还是脚本兜底分支），
    // 最终必回调 window.winFinishClose() —— 假壳记录到这一次调用。
    await expect
      .poll(
        async () => (await fakeShellCalls(page)).some((c) => c.name === 'winFinishClose'),
        '回放 flush-history 后应由页面回调 winFinishClose',
      )
      .toBe(true);
    expect(pageErrors(page)).toEqual([]);
  });

  test('主窗：标题栏右键 → winShowSystemMenu；悬停最大化 → winArmSnap；可配置返回值', async ({
    page,
  }) => {
    skipIfExternal();
    // 可配置返回值：winIsMaximized 返回 false（默认 true）
    await installFakeShell(page, { preset: 'windows', returns: { winIsMaximized: false } });
    const errs = await gotoBooted(page, '/');
    expect(errs).toEqual([]);
    // windows 预设函数返回 Promise，覆盖值经 Promise 解析为 false
    const maximized = await page.evaluate(
      () => (window as unknown as { winIsMaximized: () => Promise<boolean> }).winIsMaximized(),
    );
    expect(maximized, 'options.returns 应可覆盖函数返回值').toBe(false);
    // 标题栏空白处右键 → winShowSystemMenu(x, y)。用 #menuBar 的几何中心
    //（居中应用名区域，非控件；#appTitle 本身 pointer-events:none，事件落点就是标题栏）
    const bar = page.locator('#menuBar');
    const box = await bar.boundingBox();
    await bar.click({ button: 'right', position: { x: (box?.width ?? 0) / 2, y: (box?.height ?? 0) / 2 } });
    const menu = (await fakeShellCalls(page)).find((c) => c.name === 'winShowSystemMenu');
    expect(menu, '标题栏右键应触发 winShowSystemMenu').toBeDefined();
    expect(menu?.args.length, 'winShowSystemMenu 应带 x, y 两个坐标实参').toBe(2);
    expect(menu?.args.every((a) => typeof a === 'number' && (a as number) >= 0)).toBe(true);
    // 悬停最大化按钮 → winArmSnap(左, 上, 右, 下)
    await page.locator('#winMax').hover();
    const arm = (await fakeShellCalls(page)).find((c) => c.name === 'winArmSnap');
    expect(arm, '悬停最大化按钮应触发 winArmSnap').toBeDefined();
    expect(arm?.args.length, 'winArmSnap 应带 4 个矩形实参').toBe(4);
    expect(arm?.args.every((a) => typeof a === 'number')).toBe(true);
    expect(pageErrors(page)).toEqual([]);
  });

  test('/qr 子窗：回放全部壳 Eval 无异常；握手兜底与 stale-hover 都落在子窗', async ({
    page,
  }) => {
    skipIfExternal();
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    expect(shellEvalIds(), '入库单源恰好 11 段字面量 Eval').toHaveLength(11);
    for (const id of shellEvalIds()) {
      await replayShellEval(page, id); // 抛错即失败：回放必须无异常
    }
    // sysmenu-close-child 点击 #ctbClose → 页面调用 winClose（子窗关闭同走 winClose）
    expect(
      (await fakeShellCalls(page)).some((c) => c.name === 'winClose'),
      '回放 sysmenu-close-child（#ctbClose click）应触发 winClose',
    ).toBe(true);
    // stale-hover-child 置位 <html>
    expect(
      await page.evaluate(() => document.documentElement.classList.contains('stale-hover')),
    ).toBe(true);
    // 退出握手在子窗同样以 winFinishClose 收尾（子窗无历史库 → 脚本兜底分支直达）
    await expect
      .poll(async () => (await fakeShellCalls(page)).some((c) => c.name === 'winFinishClose'))
      .toBe(true);
    expect(pageErrors(page), '子窗全量回放不得产生未捕获异常').toEqual([]);
  });
});

test.describe('假壳夹具 · mac 预设（导航完成后注入、同步返回）', () => {
  test('mac 预设：注入晚于页面脚本、同步返回布尔、默认不含窗口控制函数', async ({ page }) => {
    skipIfExternal();
    // 测试侧探针（不碰旧前端文件）：页面脚本运行时记录 openQRWindow 的 typeof。
    // mac 预设注入发生在 load 之后 ⇒ 探针必须是 'undefined'（windows 预设则会是 'function'）。
    await page.addInitScript(() => {
      (window as unknown as { __qingProbeAtScriptTime?: string }).__qingProbeAtScriptTime = typeof (
        window as unknown as { openQRWindow?: unknown }
      ).openQRWindow;
    });
    await installFakeShell(page, { preset: 'mac' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await awaitFakeShell(page);
    const atScriptTime = await page.evaluate(
      () => (window as unknown as { __qingProbeAtScriptTime?: string }).__qingProbeAtScriptTime,
    );
    expect(atScriptTime, 'mac 时序：页面脚本运行时函数尚未注入').toBe('undefined');
    const shape = await page.evaluate(() => {
      const w = window as unknown as { openQRWindow?: () => unknown; winMinimize?: unknown };
      const ret = typeof w.openQRWindow === 'function' ? w.openQRWindow() : null;
      return { open: typeof w.openQRWindow, minimized: typeof w.winMinimize, syncBool: ret === true };
    });
    expect(shape.open, 'mac 壳注入开窗函数').toBe('function');
    expect(shape.minimized, '真实 mac 壳不注入窗口控制函数 ⇒ 默认名单不含 windowControl').toBe(
      'undefined',
    );
    expect(shape.syncBool, 'mac 形态：同步返回 true（不是 Promise）').toBe(true);
    expect(pageErrors(page)).toEqual([]);
  });

  test('mac 预设叠加窗口控制（true）：同步返回 true；（promise）：与 windows 预设同形态', async ({
    page,
  }) => {
    skipIfExternal();
    await installFakeShell(page, { preset: 'mac', withWindowControls: true });
    await gotoBooted(page, '/qr');
    await awaitFakeShell(page);
    const syncShape = await page.evaluate(() => {
      const w = window as unknown as { winMinimize?: () => unknown };
      if (typeof w.winMinimize !== 'function') return { present: false };
      const r = w.winMinimize();
      return {
        present: true,
        truthy: r === true,
        thenable: !!r && typeof (r as { then?: unknown }).then === 'function',
      };
    });
    expect(syncShape.present, 'withWindowControls: true 应注入窗口控制函数').toBe(true);
    expect(syncShape.truthy, '叠加（true）：同步返回 true').toBe(true);
    expect(syncShape.thenable, '叠加（true）：同步返回非 Promise').toBe(false);
    expect(pageErrors(page)).toEqual([]);
  });

  test('mac 预设叠加窗口控制（promise）：返回 Promise 且可配置返回值', async ({ page }) => {
    skipIfExternal();
    await installFakeShell(page, {
      preset: 'mac',
      withWindowControls: 'promise',
      returns: { winIsMaximized: false },
    });
    await gotoBooted(page, '/qr');
    await awaitFakeShell(page);
    const promiseShape = await page.evaluate(async () => {
      const w = window as unknown as { winIsMaximized?: () => unknown };
      if (typeof w.winIsMaximized !== 'function') return { present: false };
      const r = w.winIsMaximized();
      const thenable = !!r && typeof (r as { then?: unknown }).then === 'function';
      const value = thenable ? await (r as Promise<boolean>) : r;
      return { present: true, thenable, value };
    });
    expect(promiseShape.present).toBe(true);
    expect(promiseShape.thenable, "叠加（'promise'）：返回 Promise（windows Bind 形态）").toBe(true);
    expect(promiseShape.value, 'options.returns 覆盖 winIsMaximized=false').toBe(false);
    expect(pageErrors(page)).toEqual([]);
  });
});
