// 主题 / 强调色跨窗口同步（工单 #29）：同一 browser context 两页、同一新前端内核。
// 旧页面 = 未迁移的设置路由 `/settings`（旧前端，仍有主题 / 强调色面板），
// 新页面 = `/qr`（新前端入口）。切换只从旧页面的真实设置 UI 发起；新页面经真实
// storage 事件跟随。断言「全部令牌的 computed style 跟随」用 helpers/tokens 的
// 变量名推导 + 逐名 computed value 对比（两页同内核同主题时必须逐名一致）。
import { test, expect, type Locator, type Page } from '@playwright/test';
import { apiBase, gotoBooted } from '../helpers/uisrv';
import { collectTokenNames, readTokens, tokenValuesEqual } from '../helpers/tokens';

const VIEWPORT = { width: 1280, height: 720 };

/** 首屏之下的控件：先滚到视口中部、等滚动事件过帧再点（#20 发现的「滚动即关」时序陷阱） */
async function settledClick(locator: Locator): Promise<void> {
  await locator.evaluate((el) => (el as HTMLElement).scrollIntoView({ block: 'center', inline: 'nearest' }));
  await locator.evaluate((el) => new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r()))));
  await locator.click();
}

/** 展开设置抽屉的某个分区（首次使用全部折叠） */
async function expandZone(page: Page, name: string): Promise<Locator> {
  const zone = page
    // qing-e2e-class-allow-begin(旧前端 /settings 页现有选择器，无 data-testid 可用；该路由迁移改写本 spec 时删除)
    .locator('#setDrawer .set-zone')
    .filter({ has: page.locator('.set-zone-name', { hasText: name }) });
  await zone.locator('.set-zone-head').click();
  // qing-e2e-class-allow-end
  await expect(zone).not.toHaveClass(/zonefold-closed/);
  return zone;
}

/** 等到新页面全部令牌的 computed value 与旧页面逐名一致（真实 storage 同步完成后） */
async function expectTokensFollow(names: string[], oldPage: Page, newPage: Page): Promise<void> {
  await expect.poll(
    async () => {
      const [oldT, newT] = await Promise.all([readTokens(oldPage, names), readTokens(newPage, names)]);
      return names.filter((n) => !tokenValuesEqual(oldT[n] ?? '', newT[n] ?? '')).length;
    },
    { timeout: 7_000, message: '新 /qr 页与旧设置页的令牌 computed style 应逐名一致' },
  ).toBe(0);
}

test.describe('主题 / 强调色跨窗口同步', () => {
  test('旧设置页切浅色 / 深色 / 自定义强调色 → 新页面全部令牌随之变化', async ({
    browser,
    request,
  }) => {
    // 内核先归位深色（内核配置跨用例持久；两页随后启动时都从内核拿到同一外观）
    const base = apiBase();
    const reset = await request.post(base + '/api/theme', {
      data: { mode: 'dark' },
      headers: { 'Content-Type': 'application/json' },
    });
    expect(reset.ok(), '内核主题归位').toBeTruthy();

    const context = await browser.newContext({ viewport: VIEWPORT });
    const qr = await context.newPage();
    await gotoBooted(qr, '/qr');
    const settings = await context.newPage();
    await gotoBooted(settings, '/settings');

    const names = await collectTokenNames(request, base, base);
    const bodyLight = (p: Page) => p.evaluate(() => document.body.classList.contains('light'));

    // —— 浅色：旧设置页真实 UI 切换 → 新页面 body.light + 全部令牌跟随 ——
    const zone = await expandZone(settings, '主题');
    // qing-e2e-class-allow-begin(旧前端 /settings 页现有选择器；该路由迁移改写本 spec 时删除)
    await zone.locator('#themeRow .theme-btn[data-theme="light"]').click();
    await expect
      .poll(() => bodyLight(qr), { timeout: 7_000, message: '新 /qr 页应经 storage 跟随进入浅色' })
      .toBe(true);
    await expectTokensFollow(names, settings, qr);

    // —— 自定义强调色：旧设置页点色板 → 新页面强调色及其派生变量跟随 ——
    await settledClick(zone.locator('#accRow .acc-sw[data-acc="#057aff"]'));
    await expect
      .poll(() => qr.evaluate(() => getComputedStyle(document.body).getPropertyValue('--accent').trim()), {
        timeout: 7_000,
        message: '新 /qr 页 --accent 应跟随旧页面的强调色选择',
      })
      .toBe('#057aff');
    await expectTokensFollow(names, settings, qr);

    // —— 深色：切回后 body.light 退掉，令牌仍逐名一致 ——
    await zone.locator('#themeRow .theme-btn[data-theme="dark"]').click();
    await expect
      .poll(() => bodyLight(qr), { timeout: 7_000, message: '切回深色后新页面应退出浅色' })
      .toBe(false);
    await expectTokensFollow(names, settings, qr);

    // 收尾归位：默认强调色（内核主题已是深色）
    await settledClick(zone.locator('#accRow .acc-sw[data-acc="#fcb334"]'));
    // qing-e2e-class-allow-end
    await context.close();
  });

  test('启动顺序：本地 qing.theme 与内核不一致时以内核为准（先本地后 /api/theme 校正）', async ({
    browser,
    request,
  }) => {
    const base = apiBase();
    // 内核 = 浅色（公开 API 写入内核配置）
    const setLight = await request.post(base + '/api/theme', {
      data: { mode: 'light' },
      headers: { 'Content-Type': 'application/json' },
    });
    expect(setLight.ok(), '内核主题置浅色').toBeTruthy();

    const context = await browser.newContext({ viewport: VIEWPORT });
    // 本地信号 = 深色：qing.* 键本身就是这套机制的传参通道，这里在页面脚本运行前
    // 写入（等价于真实场景里旧窗口/上一次会话留在本机的信号值）。
    await context.addInitScript(() => localStorage.setItem('qing.theme', 'dark'));
    const qr = await context.newPage();
    await gotoBooted(qr, '/qr');
    // boot 序列先按本地深色应用（防闪烁），随后 /api/theme 校正 ⇒ 最终以内核为准：
    await expect
      .poll(() => qr.evaluate(() => document.body.classList.contains('light')), {
        timeout: 7_000,
        message: '本地 dark 与内核 light 不一致时，boot 完成后应以内核为准',
      })
      .toBe(true);
    expect(
      await qr.evaluate(() => document.body.dataset.themeMode ?? ''),
      'data-theme-mode 应为内核返回的模式',
    ).toBe('light');

    // 收尾归位深色
    await request.post(base + '/api/theme', {
      data: { mode: 'dark' },
      headers: { 'Content-Type': 'application/json' },
    });
    await context.close();
  });

  test('代码配色与界面字体跟随：旧页面写键 → 新页面 data-codetheme 与 --font-ui 更新', async ({
    browser,
  }) => {
    const context = await browser.newContext({ viewport: VIEWPORT });
    const qr = await context.newPage();
    await gotoBooted(qr, '/qr');
    const settings = await context.newPage();
    await gotoBooted(settings, '/settings');

    // 旧设置页同源写键（真实 storage 事件）。设置面板的代码配色下拉与字体选择是
    // QSEL/字体弹层，壳less 下驱动繁琐——按约定改为在旧页面自己的 origin 上写同一个键
    //（与面板控件落盘走的是同一条 setItem 通道），同步机制本身照常被真实事件驱动。
    await settings.evaluate(() => localStorage.setItem('qing.codetheme', 'Tokyo Night'));
    await expect
      .poll(() => qr.evaluate(() => document.body.getAttribute('data-codetheme')), {
        timeout: 7_000,
        message: '新 /qr 页 data-codetheme 应跟随旧页面的代码配色选择',
      })
      .toBe('tokyo-night');

    await settings.evaluate(() => localStorage.setItem('qing.uifont', 'Times New Roman'));
    await expect
      .poll(() => qr.evaluate(() => document.documentElement.style.getPropertyValue('--font-ui')), {
        timeout: 7_000,
        message: '新 /qr 页 --font-ui 应跟随旧页面的界面字体选择',
      })
      .toContain('Times New Roman');

    // 键被移除（对端清空选择）→ 回默认：codetheme 回 atom-one、--font-ui 内联清除
    await settings.evaluate(() => {
      localStorage.removeItem('qing.codetheme');
      localStorage.removeItem('qing.uifont');
    });
    await expect
      .poll(() => qr.evaluate(() => document.documentElement.style.getPropertyValue('--font-ui')), {
        timeout: 7_000,
      })
      .toBe('');
    await expect
      .poll(() => qr.evaluate(() => document.body.getAttribute('data-codetheme')), { timeout: 7_000 })
      .toBe('atom-one');
    await context.close();
  });
});
