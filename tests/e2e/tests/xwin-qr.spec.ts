// 跨窗口传参兼容层（工单 #29）：qing.qr.url（旧主窗 → 新 /qr 页）。
//
// 同一 browser context 开两页、同一（新前端）内核：旧页面 = 未迁移的主窗 `/`（Phase 0
// 仍是旧前端），新页面 = `/qr`（新前端入口）。同步全程走浏览器真实 storage 事件——
// 不派发合成 StorageEvent、不 mock 内核；造数只走公开表面（旧页面自身 UI / 同源
// localStorage 写）。两个内核是独立实例，本 spec 固定打默认（新前端）内核。
import { test, expect, type BrowserContext, type Page } from '@playwright/test';
import { gotoBooted, pageErrors } from '../helpers/uisrv';
import { captureOneFlow } from '../helpers/traffic';

const QR_INPUT = '[data-testid="qr-input"]';
const VIEWPORT = { width: 1280, height: 720 };

/** 同一 context 开两页：先新页面（已开窗，等旧页面来推信号），再旧主窗 */
async function openPair(context: BrowserContext): Promise<{ qr: Page; main: Page }> {
  const qr = await context.newPage();
  await gotoBooted(qr, '/qr');
  const main = await context.newPage();
  await gotoBooted(main, '/');
  return { qr, main };
}

test.describe('跨窗口传参：qing.qr.url', () => {
  test('旧页面触发二维码入口（选中会话 + Alt+U）→ 新页面输入回填', async ({ browser }) => {
    const { flowMarker } = await captureOneFlow();
    const context = await browser.newContext({ viewport: VIEWPORT });
    const { qr, main } = await openPair(context);
    const row = main.locator('#flowBody tr[data-id]').filter({ hasText: flowMarker }).first();
    await expect(row, '抓包产生的会话应出现在旧主窗列表').toBeVisible({ timeout: 10_000 });

    // 旧页面自己的二维码入口：选中会话后 Alt+U（旧主窗 flow_context.js openFlowQR——
    // 先把 URL 写进 localStorage 信号，再请壳开窗；无壳下开窗失败但信号照写）。
    await row.click();
    await main.keyboard.press('Alt+u');
    const sent = await main.evaluate(() => localStorage.getItem('qing.qr.url'));
    expect(sent, '入口动作应把 URL 写进 qing.qr.url').toBeTruthy();
    await expect(qr.locator(QR_INPUT), '新 /qr 页输入应随信号回填').toHaveValue(sent as string);
    expect(pageErrors(qr), '/qr 无未捕获异常').toEqual([]);
    await context.close();
  });

  test('窗口已开时改写 qing.qr.url → 新页面经真实 storage 事件实时刷新', async ({ browser }) => {
    const context = await browser.newContext({ viewport: VIEWPORT });
    const { qr, main } = await openPair(context);
    const input = qr.locator(QR_INPUT);
    await expect(input).toHaveValue('');

    // 旧页面（同源）写键 → 浏览器向同 context 其它页面派发真实 storage 事件
    await main.evaluate(() => localStorage.setItem('qing.qr.url', 'https://e2e.example/first'));
    await expect(input).toHaveValue('https://e2e.example/first');
    await main.evaluate(() => localStorage.setItem('qing.qr.url', 'https://e2e.example/second'));
    await expect(input, '再次改写应继续跟随').toHaveValue('https://e2e.example/second');
    await context.close();
  });

  test('错过 storage 事件后，重新可见 / 聚焦的复活重读补上信号', async ({ browser }) => {
    const context = await browser.newContext({ viewport: VIEWPORT });
    const qr = await context.newPage();
    await gotoBooted(qr, '/qr');
    const input = qr.locator(QR_INPUT);

    // 制造「错过了 storage 事件」的信号状态：页面对自己写键时浏览器不向自己派发
    // storage 事件（真实壳里窗口被遮挡时也可能错过送达——这正是复活重读要兜的场景）。
    await qr.evaluate(() => localStorage.setItem('qing.qr.url', 'https://e2e.example/revive'));
    await expect(input, '没有事件就不该变').toHaveValue('');

    // 重新可见 / 聚焦的「复活」通知 ⇒ 主动重读信号并刷新状态。headless 无法产生真实
    // 遮挡，这里显式派发 visibilitychange（非 StorageEvent——信号值本身仍来自真实
    // localStorage），断言的是生产代码的复活重读接线。
    await qr.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await expect(input, '复活后应主动重读到最新信号').toHaveValue('https://e2e.example/revive');

    // 聚焦触发走同一复活入口：再制造一次错过的信号，本轮派发 window focus。
    await qr.evaluate(() => localStorage.setItem('qing.qr.url', 'https://e2e.example/focus'));
    await expect(input, '聚焦通知到来前不该变').toHaveValue('https://e2e.example/revive');
    await qr.evaluate(() => window.dispatchEvent(new Event('focus')));
    await expect(input, '聚焦后应主动重读到最新信号').toHaveValue('https://e2e.example/focus');
    await context.close();
  });
});
