// Toast 单例（工单 #28）：全局 #toast（data-testid=toast），.show 类切换。
// #28 范围内的可断言行为 = 挂载即存在、默认隐藏、不阻挡下层操作（pointer-events:none）。
// .show 切换 / 自动隐藏时序 / 动作按钮需要有真实 toast 触发方（复制 / 下载 / 保存），
// 归 #30（二维码业务主体）随第一批真实调用方补用例——#28 不造隐藏触发器、不拦内核响应。
import { test, expect } from '@playwright/test';
import { gotoBooted, pageErrors, skipIfNativeDialogs, waitToast } from '../helpers/uisrv';
import { installFakeShell } from '../helpers/fakeshell';

test.describe('Toast 单例', () => {
  test('入口启动即挂载、默认隐藏（无 .show）', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const toast = page.getByTestId('toast');
    await expect(toast, '启动序列挂载 Toast 单例').toBeAttached();
    // 「默认隐藏」的形态 = 无 .show 类（壳契约钩子：#toast + .show 是唯一切换）：
    // 透明（opacity 0）且不参与命中测试（pointer-events none），元素本身常驻不卸载。
    const state = await page.evaluate(() => {
      const t = document.getElementById('toast')!;
      const cs = getComputedStyle(t);
      return {
        show: t.classList.contains('show'),
        opacity: cs.opacity,
        pointerEvents: cs.pointerEvents,
        position: cs.position,
      };
    });
    expect(state.show, '默认无 .show 类').toBe(false);
    expect(state.opacity, '默认透明').toBe('0');
    expect(state.pointerEvents, '不阻挡下层操作').toBe('none');
    expect(state.position, 'fixed 浮层（无遮罩）').toBe('fixed');
    expect(errs).toEqual([]);
  });

  test('普通 toast 不阻挡下层操作：Toast 覆盖区域内的点击落到下层元素', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' }); // 下层目标 = 标题栏关闭按钮（有壳才渲染）
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const close = page.getByTestId('win-close');
    await expect(close).toBeVisible();
    const box = (await close.boundingBox())!;
    const cx = box.x + box.width / 2;
    const cy = box.y + box.height / 2;
    // 把 Toast 挪到关闭按钮正上方（测试侧改变位置不改组件；生产布局 bottom:44px 居中）
    await page.evaluate(({ x, y }) => {
      const t = document.getElementById('toast')!;
      t.style.left = `${x - 60}px`;
      t.style.top = `${y - 20}px`;
      t.style.bottom = 'auto';
      t.style.width = '120px';
      t.style.height = '40px';
    }, { x: cx, y: cy });
    const calls: string[] = [];
    await page.exposeFunction('__qingHitProbe', (name: string) => calls.push(name));
    await page.evaluate(() => {
      document.getElementById('ctbClose')?.addEventListener('click', () => {
        const w = window as unknown as { __qingHitProbe: (n: string) => void };
        w.__qingHitProbe('winClose');
      });
    });
    await page.mouse.click(cx, cy); // Toast 覆盖区域内
    expect(calls, '点击穿透 Toast 落到下层按钮').toEqual(['winClose']);
    expect(errs).toEqual([]);
  });
});

// ============================================================
// #28 递延到 #30 的用例：toast 的 .show 切换 / 自动隐藏时序 / 动作按钮——
// 需要真实触发方，二维码窗口（工单 #30）是第一批调用方（复制 / 下载）。
// 动作按钮依赖「保存成功」路径：/api/savefile 是桌面壳另存为对话框的桥（无壳恒
// 501），这里用路由替代桌面壳这一层的应答（假壳同边界：不 mock 内核逻辑）。
// ============================================================

const COPY = '[data-testid="qr-copy"]';
const DOWNLOAD = '[data-testid="qr-download"]';
const INPUT = '[data-testid="qr-input"]';

test.describe('Toast 真实调用方（#30 二维码窗口）', () => {
  test('.show 切换与自动隐藏：空输入复制 → 立即出现，~1.8s 后自动收起', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const toast = page.getByTestId('toast');
    await page.locator(COPY).click();
    expect(await waitToast(page, '没有可复制的内容'), '真实动作触发 toast').toBe(true);
    const shownAt = Date.now();
    expect(
      await page.evaluate(() => document.getElementById('toast')!.classList.contains('show')),
      '.show 是唯一切换：出现即挂类',
    ).toBe(true);
    await page.waitForTimeout(1_000);
    expect(
      await page.evaluate(() => document.getElementById('toast')!.classList.contains('show')),
      '约 1.0s 时仍在显示（默认 1800ms 未到）',
    ).toBe(true);
    await expect
      .poll(
        async () =>
          page.evaluate(() => document.getElementById('toast')!.classList.contains('show')),
        { timeout: 2_500, intervals: [100] },
      )
      .toBe(false);
    expect(Date.now() - shownAt, '自动隐藏发生在 ≥1.6s（1800ms 令牌口径）').toBeGreaterThanOrEqual(
      1_600,
    );
    expect(errs).toEqual([]);
  });

  test('动作按钮：带动作的 toast 存活超过纯文本时长（3000ms 口径），点击后收起并触发回调', async ({
    page,
  }) => {
    await page.route('**/api/health', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ status: 'ok', uncaptured: 0, nativeDialogs: true }),
      }),
    );
    await page.route('**/api/savefile', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, path: 'C:\\t\\qing-qrcode.png', dir: 'C:\\t' }),
      }),
    );
    let revealedPath = '';
    await page.route('**/api/reveal', (route) => {
      const body = route.request().postDataJSON() as { path?: string } | null;
      revealedPath = body?.path ?? '';
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ ok: true }),
      });
    });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator(INPUT).fill('https://example.com/toast-action');
    await page.locator(DOWNLOAD).click();
    expect(await waitToast(page, '已保存到 C:\\t\\qing-qrcode.png'), '成功 toast').toBe(true);
    const shownAt = Date.now();
    await page.waitForTimeout(2_200);
    expect(
      await page.evaluate(() => document.getElementById('toast')!.classList.contains('show')),
      '2.2s 仍在显示（带动作 3000ms > 纯文本 1800ms）',
    ).toBe(true);
    await page.getByTestId('toast-action').click();
    expect(
      await page.evaluate(() => !document.getElementById('toast')!.classList.contains('show')),
      '点击动作按钮后立即收起',
    ).toBe(true);
    await expect.poll(() => revealedPath, { timeout: 2_000 }).toBe('C:\\t\\qing-qrcode.png');
    expect(Date.now() - shownAt, '点击发生在动作存活期内').toBeLessThan(3_000);
    expect(errs).toEqual([]);
  });

  test('无壳原生能力感知：真实 /api/health（nativeDialogs:false）下保存成功 toast 不显示动作按钮', async ({
    page,
    request,
  }) => {
    await skipIfNativeDialogs(
      request,
      '本用例断言的是无壳内核 /api/health 的真实应答（nativeDialogs:false）',
    );
    // 放行真实无壳内核的 /api/health（返回 nativeDialogs: false），仅模拟 /api/savefile 成功，
    // 验证前端确实依据 nativeDialogs 决定是否附带「打开文件夹」动作按钮，不画点击必 501 的死按钮。
    await page.route('**/api/savefile', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ ok: true, path: 'C:\\t\\no-shell.png', dir: 'C:\\t' }),
      }),
    );
    const healthReqPromise = page.waitForResponse(
      (r) => r.url().includes('/api/health') && r.request().method() === 'GET',
    );
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator(INPUT).fill('https://example.com/no-native-dialogs');
    await page.locator(DOWNLOAD).click();
    const healthRes = await healthReqPromise;
    const healthJson = (await healthRes.json()) as { nativeDialogs?: boolean };
    expect(healthJson.nativeDialogs, '真实无壳内核 /api/health 返回 nativeDialogs: false').toBe(
      false,
    );
    expect(await waitToast(page, '已保存到 C:\\t\\no-shell.png'), '仍显示保存成功提示').toBe(true);
    await expect(page.getByTestId('toast-action'), '无壳下不渲染「打开文件夹」死按钮').toHaveCount(
      0,
    );
    expect(errs).toEqual([]);
  });
});
