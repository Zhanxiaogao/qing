// 动效档位跨窗口同步（工单 #29）：同一 browser context 两页、同一新前端内核。
// 旧页面 = 未迁移的设置路由 `/settings`（动效模式按钮在「视图 & 交互」分区），
// 新页面 = `/qr`。档位只从旧设置页真实按钮切换；新页面经真实 storage 事件跟随，
// 落点与旧前端一致：body[data-motion] 行为标记 + motion-eco / motion-reduced 类。
import { test, expect, type Locator, type Page } from '@playwright/test';
import { gotoBooted } from '../helpers/uisrv';

const VIEWPORT = { width: 1280, height: 960 };

/** 首屏之下的控件：先滚到视口中部、等滚动事件过帧再点（#20 发现的「滚动即关」时序陷阱） */
async function settledClick(locator: Locator): Promise<void> {
  await locator.evaluate((el) => (el as HTMLElement).scrollIntoView({ block: 'center', inline: 'nearest' }));
  await locator.evaluate((el) => new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r()))));
  await locator.click();
}

/** 展开设置抽屉动效 QSEL 下拉并选择指定档位（纯 ID / ARIA 角色选择器；用真实鼠标坐标避免自动滚动触发关闭） */
async function selectMotion(page: Page, label: string): Promise<void> {
  await settledClick(page.locator('#setMotion-qsel'));
  const opt = page.locator('#qselPop [role="option"]', { hasText: label });
  await expect(opt).toBeVisible();
  const box = await opt.boundingBox();
  expect(box, `动效选项「${label}」应有包围盒`).not.toBeNull();
  await page.mouse.click(box!.x + box!.width / 2, box!.y + box!.height / 2);
}

interface MotionState {
  m: string;
  eco: boolean;
  red: boolean;
}

const motionState = (p: Page): Promise<MotionState> =>
  p.evaluate(() => ({
    m: document.body.dataset.motion ?? '',
    eco: document.body.classList.contains('motion-eco'),
    red: document.body.classList.contains('motion-reduced'),
  }));

test.describe('动效档位跨窗口同步', () => {
  test('旧设置页切「减弱」→ 新页面 motion-reduced；切回其它档位类更新；重开后保持', async ({
    browser,
  }) => {
    const context = await browser.newContext({ viewport: VIEWPORT });
    const qr = await context.newPage();
    await gotoBooted(qr, '/qr');
    const settings = await context.newPage();
    await gotoBooted(settings, '/settings');

    const zone = settings
      // qing-e2e-class-allow-begin(旧前端 /settings 页现有选择器，无 data-testid 可用；该路由迁移改写本 spec 时删除)
      .locator('#setDrawer .set-zone')
      .filter({ has: settings.locator('.set-zone-name', { hasText: '视图' }) });
    await zone.locator('.set-zone-head').click();
    // qing-e2e-class-allow-end
    await expect(zone).not.toHaveClass(/zonefold-closed/);

    // —— 切「减弱」：新页面 body 带 motion-reduced、data-motion=reduced ——
    await selectMotion(settings, '减弱');
    await expect
      .poll(async () => motionState(qr), { timeout: 7_000, message: '新 /qr 页应经 storage 跟随进入减弱档' })
      .toEqual({ m: 'reduced', eco: false, red: true });

    // —— 切回「完整」：类随之更新 ——
    await selectMotion(settings, '完整');
    await expect
      .poll(async () => motionState(qr), { timeout: 7_000, message: '切回完整档后 motion-reduced 应退掉' })
      .toEqual({ m: 'full', eco: false, red: false });

    // —— 再切「减弱」并重开新页面：档位保持（boot 读本地 + 首帧前预置类） ——
    await selectMotion(settings, '减弱');
    await expect
      .poll(async () => (await motionState(qr)).red, { timeout: 7_000 })
      .toBe(true);
    await gotoBooted(qr, '/qr');
    expect(await motionState(qr), '重开后减弱档应保持').toEqual({ m: 'reduced', eco: false, red: true });
    await context.close();
  });
});
