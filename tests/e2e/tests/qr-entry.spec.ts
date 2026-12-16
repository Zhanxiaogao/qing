// /qr 新前端入口骨架（工单 #26）：构建 → 产物 → 嵌入 → 路由 → 浏览器 全链路。
// 新前端内核（QING_NEW_UI=all）上 /qr 返回新入口；旧前端内核（QING_NEW_UI=0）仍是旧前端。
// 断言目标：data-testid、页面钩子（body.booting / #bootMask / <title>）、内核 API 副作用
// （POST /api/boot-mark 的 payload 形状），不绑新前端的 CSS 类名（spec #18「什么叫好测试」）。
import { test, expect } from '@playwright/test';
import { gotoBooted, legacyApiBase, kernelMode } from '../helpers/uisrv';

test.describe('/qr 入口骨架（新前端）', () => {
  test('新前端内核：/qr 返回新入口，启动完成、标题正确、无未捕获异常', async ({ page }) => {
    // boot-mark 上报在首帧（rAF）发出，先注册监听再导航
    const bootMarkResponse = page.waitForResponse(
      (r) => r.url().includes('/api/boot-mark') && r.request().method() === 'POST',
      { timeout: 15_000 },
    );
    const errors = await gotoBooted(page, '/qr');
    expect(errors, '页面不应有未捕获异常').toEqual([]);

    // 新入口标记：qr-root 只有新前端入口才有（旧前端没有 data-testid）
    await expect(page.locator('[data-testid="qr-root"]')).toBeAttached();
    // 壳契约「页面钩子」：标题形式「<标题> — qing」
    expect(await page.title()).toBe('二维码 — qing');

    // boot-mark 阶段计时上报（与旧前端同形状：{tag:'web', marks:{阶段:ms}}；/qr 报 scriptStart/initStart/firstPaint）
    const payload = (await (await bootMarkResponse).request().postDataJSON()) as {
      tag?: string;
      marks?: Record<string, number>;
    };
    expect(payload.tag, 'boot-mark tag').toBe('web');
    for (const stage of ['scriptStart', 'initStart', 'firstPaint']) {
      const ms = payload.marks?.[stage];
      expect(ms, `boot-mark 应含阶段 ${stage}`).toEqual(expect.any(Number));
      expect(ms, `boot-mark 阶段 ${stage} 应为非负毫秒`).toBeGreaterThanOrEqual(0);
    }
  });

  test('新前端内核：booting 移除后遮罩走 .hide 且未卸载（壳契约元素常驻）', async ({ page }) => {
    await gotoBooted(page, '/qr');
    // #bootMask 常驻挂载（显示与隐藏只切 .hide 类，不用条件渲染卸载）
    await expect(page.locator('#bootMask')).toHaveClass(/hide/);
    expect(await page.evaluate(() => document.body.classList.contains('booting'))).toBe(false);
    // 明暗与代码配色都已落 body（启动序列：先本地、后内核校正）
    expect(await page.evaluate(() => document.body.dataset.codetheme)).toBe('atom-one');
  });

  test('旧前端内核：/qr 仍是旧前端（双内核各归各位）', async ({ page }) => {
    test.skip(kernelMode() !== 'self', 'external 模式没有独立旧前端内核（helpers/kernels.ts）');
    await page.goto(legacyApiBase() + '/qr', { waitUntil: 'load' });
    await page.waitForFunction(() => !document.body.classList.contains('booting'), undefined, {
      timeout: 20_000,
    });
    // 旧前端的二维码窗口容器（旧版特征测试的现有选择器口径，只读不断言其内部）
    await expect(page.locator('#qwPage')).toBeAttached();
    // 新入口标记不应出现
    await expect(page.locator('[data-testid="qr-root"]')).toHaveCount(0);
    expect(await page.title()).toBe('二维码 — qing');
  });
});
