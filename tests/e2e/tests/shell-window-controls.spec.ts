// 壳能力探测与窗口操作（工单 #28）：新前端 /qr 入口的子窗标题栏外壳在假壳下的行为。
//
// 壳契约（spec #18「壳契约：新前端必须保住的义务」）：
// - 「界面调用了壳函数」的断言只在假壳下执行（windows 预设 = 页面脚本前注入、函数返回 Promise）；
// - 调用时 typeof 探测（mac 壳在导航完成后才注入 ⇒ 本文件另一 describe 用 mac 预设证明）；
// - 对应函数不存在时不渲染该按钮（无壳回退，本文件「无壳」describe）；
// - 断言目标一律 data-testid（helpers/fakeshell.ts 提供注入与调用记录，#24 夹具）。
import { test, expect, type Page } from '@playwright/test';
import { gotoBooted } from '../helpers/uisrv';
import {
  installFakeShell,
  fakeShellCalls,
  awaitFakeShell,
} from '../helpers/fakeshell';

/** 标题栏某个窗口按钮的调用名是否出现过（不含实参校验的快捷判定） */
async function called(page: Page, name: string): Promise<boolean> {
  return (await fakeShellCalls(page)).some((c) => c.name === name);
}

test.describe('子窗标题栏 · 窗口控制（windows 预设）', () => {
  test('点击最小化 / 最大化 / 关闭分别记录到 winMinimize / winToggleMaximize / winClose', async ({
    page,
  }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs, '假壳注入不得引入页面未捕获异常').toEqual([]);

    // 三个按钮按桥函数渲染（壳契约：缺函数 ⇒ 不渲染、不调用）
    const min = page.getByTestId('win-min');
    const max = page.getByTestId('win-max');
    const close = page.getByTestId('win-close');
    await expect(min, 'winMinimize 存在 ⇒ 最小化按钮渲染').toBeVisible();
    await expect(max, 'winToggleMaximize 存在 ⇒ 最大化按钮渲染').toBeVisible();
    await expect(close, 'winClose 存在 ⇒ 关闭按钮渲染').toBeVisible();

    await min.click();
    await max.click();
    await close.click();
    const calls = await fakeShellCalls(page);
    expect(calls.filter((c) => c.name === 'winMinimize'), '最小化 → winMinimize').toHaveLength(1);
    expect(
      calls.filter((c) => c.name === 'winToggleMaximize'),
      '最大化 → winToggleMaximize',
    ).toHaveLength(1);
    expect(calls.filter((c) => c.name === 'winClose'), '关闭 → winClose').toHaveLength(1);
    expect(errs).toEqual([]);
  });

  test('标题文案「二维码」且常驻（无壳也显示标题栏本体）', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.getByTestId('title-bar')).toBeVisible();
    await expect(page.getByTestId('title-text')).toHaveText('二维码');
  });

  test('右键标题栏空白 → winShowSystemMenu（client 坐标 × devicePixelRatio 后取整）', async ({
    page,
  }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const bar = page.getByTestId('title-bar');
    const box = (await bar.boundingBox())!;
    // 空白处 = 标题文字左侧（非按钮区）
    const px = 24;
    const py = box.height / 2;
    const dpr = await page.evaluate(() => window.devicePixelRatio);
    await bar.click({ button: 'right', position: { x: px, y: py } });
    const menu = (await fakeShellCalls(page)).find((c) => c.name === 'winShowSystemMenu');
    expect(menu, '标题栏右键应触发 winShowSystemMenu').toBeDefined();
    expect(menu?.args, '系统菜单带 x, y 两个实参').toHaveLength(2);
    const [x, y] = menu!.args as number[];
    for (const v of [x, y]) {
      expect(Number.isInteger(v), `坐标应为整数：${v}`).toBe(true);
    }
    expect(x, 'x = round(clientX × dpr)').toBe(Math.round((box.x + px) * dpr));
    expect(y, 'y = round(clientY × dpr)').toBe(Math.round((box.y + py) * dpr));
  });

  test('悬停与松开最大化按钮 → winArmSnap（按钮矩形 × dpr 逐边取整，左上右下序）', async ({
    page,
  }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const max = page.getByTestId('win-max');
    await max.hover();
    const dpr = await page.evaluate(() => window.devicePixelRatio);
    const rect = await page.evaluate(() => {
      const el = document.getElementById('ctbMax') as HTMLElement;
      const r = el.getBoundingClientRect();
      return { l: r.left, t: r.top, r: r.right, b: r.bottom };
    });
    const arm = (await fakeShellCalls(page)).find((c) => c.name === 'winArmSnap');
    expect(arm, '悬停最大化按钮应触发 winArmSnap').toBeDefined();
    expect(arm?.args, 'winArmSnap 带 4 个矩形实参').toHaveLength(4);
    const [l, t, r, b] = arm!.args as number[];
    for (const v of [l, t, r, b]) {
      expect(Number.isInteger(v), `矩形边应为整数：${v}`).toBe(true);
    }
    expect(l).toBe(Math.round(rect.l * dpr));
    expect(t).toBe(Math.round(rect.t * dpr));
    expect(r).toBe(Math.round(rect.r * dpr));
    expect(b).toBe(Math.round(rect.b * dpr));
  });

  test('双击标题栏空白 → winToggleMaximize', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const bar = page.getByTestId('title-bar');
    await bar.dblclick({ position: { x: 30, y: 18 } });
    expect(await called(page, 'winToggleMaximize'), '双击 → winToggleMaximize').toBe(true);
  });

  test('拖拽：按下标题栏移动超过阈值 → winStartDrag 恰一次；小于阈值不调用', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const bar = page.getByTestId('title-bar');
    const box = (await bar.boundingBox())!;
    const sx = box.x + 30;
    const sy = box.y + box.height / 2;
    // 小于阈值（≤4px）：不调用
    await page.mouse.move(sx, sy);
    await page.mouse.down();
    await page.mouse.move(sx + 2, sy, { steps: 2 });
    await page.mouse.up();
    expect(await called(page, 'winStartDrag'), '移动 ≤4px 不得触发 winStartDrag').toBe(false);
    // 超过阈值：先取消原起点，再一次性调用
    await page.mouse.move(sx, sy);
    await page.mouse.down();
    await page.mouse.move(sx + 24, sy + 10, { steps: 3 });
    await page.mouse.up();
    const drags = (await fakeShellCalls(page)).filter((c) => c.name === 'winStartDrag');
    expect(drags, '超过 4px 阈值应恰好调用一次 winStartDrag（一次性）').toHaveLength(1);
    // 同一次按下不会重复触发
    await page.mouse.move(sx + 60, sy + 30, { steps: 2 });
    await page.mouse.up();
    expect(
      (await fakeShellCalls(page)).filter((c) => c.name === 'winStartDrag'),
      '一次按至多一次 winStartDrag',
    ).toHaveLength(1);
    expect(errs).toEqual([]);
  });

  test('拖拽区排除交互控件：在最大化按钮上按下并拖动不触发 winStartDrag', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const max = page.getByTestId('win-max');
    const box = (await max.boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width / 2 + 40, box.y + box.height / 2 + 20, { steps: 3 });
    await page.mouse.up();
    const calls = await fakeShellCalls(page);
    expect(
      calls.some((c) => c.name === 'winStartDrag'),
      '交互控件上按下拖动不得触发 winStartDrag',
    ).toBe(false);
    // 排除区不影响按钮自身语义：随后普通点击仍触发 winToggleMaximize
    await max.click();
    expect(
      (await fakeShellCalls(page)).some((c) => c.name === 'winToggleMaximize'),
      '按钮自身点击语义保留',
    ).toBe(true);
    expect(errs).toEqual([]);
  });

  test('最大化状态同步：winIsMaximized=true ⇒ 还原图标 + 提示「还原」', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const iconMax = page.getByTestId('icon-maximize');
    const iconRest = page.getByTestId('icon-restore');
    await expect(iconMax).toBeHidden();
    await expect(iconRest).toBeVisible();
    const max = page.getByTestId('win-max');
    expect(await max.getAttribute('data-tip'), '最大化态提示「还原」').toBe('还原');
    expect(await max.getAttribute('aria-label')).toBe('还原');
    expect(errs).toEqual([]);
  });

  test('最大化状态同步：winIsMaximized=false ⇒ 最大化图标 + 提示「最大化」', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows', returns: { winIsMaximized: false } });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.getByTestId('icon-maximize')).toBeVisible();
    await expect(page.getByTestId('icon-restore')).toBeHidden();
    const max = page.getByTestId('win-max');
    expect(await max.getAttribute('data-tip'), '非最大化态提示「最大化」').toBe('最大化');
    expect(errs).toEqual([]);
  });

  test('轮询同步：壳侧状态变化（任务栏/Aero Snap）在 600ms 轮询内反映到图标与提示', async ({
    page,
  }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.getByTestId('icon-restore')).toBeVisible(); // 初始 true
    // 测试侧改写假壳返回值 = 模拟壳外因素改变了最大化状态（函数可写可配置，夹具形态一致）
    await page.evaluate(() => {
      Object.defineProperty(window, 'winIsMaximized', {
        writable: true,
        configurable: true,
        value: () => Promise.resolve(false),
      });
    });
    await expect(page.getByTestId('icon-maximize'), '轮询应拾取状态变化').toBeVisible({
      timeout: 2_000,
    });
    expect(await page.getByTestId('win-max').getAttribute('data-tip')).toBe('最大化');
    expect(errs).toEqual([]);
  });
});

test.describe('子窗标题栏 · mac 预设（导航完成后注入、同步布尔）', () => {
  test('窗口控制叠加（同步 true）：按钮在注入后出现、点击按 Promise 形态正确消费', async ({
    page,
  }) => {
    await installFakeShell(page, { preset: 'mac', withWindowControls: true });
    const errs = await gotoBooted(page, '/qr');
    await awaitFakeShell(page);
    // 调用时探测：注入晚于页面脚本，按钮随后出现（探测循环 200ms × 25）
    const close = page.getByTestId('win-close');
    await expect(close, '注入后按钮出现（证明探测在调用/轮询时进行，非模块加载快照）').toBeVisible({
      timeout: 7_000,
    });
    await page.getByTestId('win-min').click();
    await close.click();
    const calls = await fakeShellCalls(page);
    expect(calls.some((c) => c.name === 'winMinimize')).toBe(true);
    expect(calls.some((c) => c.name === 'winClose')).toBe(true);
    expect(errs, 'mac 时序下不得有未捕获异常（无裸调用）').toEqual([]);
  });

  test('窗口控制叠加（promise 形态）：winIsMaximized 按 Promise 消费，图标同步正确', async ({
    page,
  }) => {
    await installFakeShell(page, {
      preset: 'mac',
      withWindowControls: 'promise',
      returns: { winIsMaximized: false },
    });
    const errs = await gotoBooted(page, '/qr');
    await awaitFakeShell(page);
    await expect(page.getByTestId('win-max')).toBeVisible({ timeout: 7_000 });
    await expect(page.getByTestId('icon-maximize'), 'Promise 返回 false ⇒ 最大化图标').toBeVisible();
    expect(await page.getByTestId('win-max').getAttribute('data-tip')).toBe('最大化');
    expect(errs).toEqual([]);
  });

  test('真实 mac 形态（不注入窗口控制）：不渲染窗口按钮，回放壳 Eval 仍无异常', async ({ page }) => {
    await installFakeShell(page, { preset: 'mac' });
    const errs = await gotoBooted(page, '/qr');
    await awaitFakeShell(page);
    await expect(page.getByTestId('win-close')).toHaveCount(0);
    await expect(page.getByTestId('win-min')).toHaveCount(0);
    await expect(page.getByTestId('win-max')).toHaveCount(0);
    expect(errs, '无窗口控制桥不得产生未捕获异常').toEqual([]);
  });
});

test.describe('子窗标题栏 · 无壳（不注入夹具）', () => {
  test('不渲染窗口按钮、无未捕获异常；探测放弃（约 5s）后仍不渲染', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.getByTestId('title-bar')).toBeVisible(); // 标题栏本体常驻（标题纯展示）
    await expect(page.getByTestId('win-close')).toHaveCount(0);
    await expect(page.getByTestId('win-min')).toHaveCount(0);
    await expect(page.getByTestId('win-max')).toHaveCount(0);
    // 探测循环 200ms × 25 ≈ 5s 后放弃：普通浏览器环境不会再出现按钮
    await page.waitForTimeout(5_400);
    await expect(page.getByTestId('win-close'), '探测放弃后仍不渲染').toHaveCount(0);
    expect(errs, '无壳下不得有未捕获异常').toEqual([]);
  });
});
