// 「界面字体」设置：无壳直连内核时 /api/fonts 恒 501
// ⇒ 下拉回退内置精选列表（契约见 src/core/internal/uisrv/fonts.go）。置顶两项
// （当前默认 / 跟随系统）不依赖枚举，任何运行方式都可用。
// 入口直达 /settings 子路由：主页面已定板「删抽屉 + 只留独立窗口」，不再有设置抽屉，
// 字体选择器只在独立设置页里；子路由只按 location.pathname 判定窗口模式，无壳下照常渲染。
// 跳过判据是内核对 /api/fonts 的真实应答，不是页面里有没有桥：直连 uisrv 地址的页面
// 永远没有桥（桥只注入壳自己的 WebView），而内核有没有字体枚举 hook 取决于被测进程——
// self 模式的无壳内核恒 501；直连 .app 时取决于壳怎么构建（发布链是 CGO_ENABLED=0，
// 含 cgo 的 fontlist_darwin.go 被剔除，同样 501，本用例照常跑）。内核真返回了系统
// 字体表时列表条目数不恒定，显式跳过；真实字体列表的人工验收走 mac-parity 清单。
import { test, expect } from '@playwright/test';
import { apiBase, clickSettled, gotoBooted, pageErrors } from '../helpers/uisrv';

test.describe('设置 · 界面字体', () => {
  test('无壳：下拉打开 → 精选回退列表；选择/搜索/持久化/恢复默认全链路', async ({ page, request }) => {
    // 501 / 枚举失败 / 空表前端都回退精选列表；只有非空系统字体表才是「条目数不恒定」
    const fontsRes = await request.get(apiBase() + '/api/fonts');
    const fonts = fontsRes.ok()
      ? ((await fontsRes.json()) as { fonts?: unknown[] }).fonts
      : undefined;
    if (fonts && fonts.length > 0) {
      test.skip(
        true,
        '内核已注册字体枚举（/api/fonts 返回系统字体表）：列表条目数不恒定，精选回退列表仅无壳内核适用',
      );
    }
    await gotoBooted(page, '/settings');
    // 设置页的顶层分区默认全部折叠（首次使用，localStorage 无记录），
    // 先展开「主题」分区再点界面字体下拉（同 theme.spec.ts 口径）。
    const themeZone = page
      .locator('#setDrawer .set-zone')
      .filter({ has: page.locator('.set-zone-name', { hasText: /^主题$/ }) });
    await themeZone.locator('.set-zone-head').click();
    await expect(themeZone).not.toHaveClass(/zonefold-closed/);

    // 「主题」分区展开后字体按钮落在首屏之下：直接点会被下一次 scroll 事件把下拉关掉，
    // 走 clickSettled（滚到视口中部、等滚动静止再点）。
    const fontBtn = page.locator('#setFontBtn');

    // 打开下拉：501 ⇒ 精选回退（置顶 2 项 + 定板精选 10 条）
    await clickSettled(fontBtn);
    await expect(page.locator('#setFontPop')).toBeVisible();
    await expect(page.locator('#setFontList .fontpick-opt')).toHaveCount(12);
    await expect(page.locator('#setFontList')).toContainText('当前默认');
    await expect(page.locator('#setFontList')).toContainText('跟随系统');
    await expect(page.locator('#setFontList')).toContainText('苹方-简');

    // 搜索过滤：置顶两项恒在，只过滤真实字体行
    await page.locator('#setFontSearch').fill('苹方');
    await expect(page.locator('#setFontList .fontpick-opt')).toHaveCount(3);

    // 选「跟随系统」→ 即时生效（内联覆盖 --font-ui）+ localStorage 持久化 + 下拉收起
    await page.locator('#setFontList .fontpick-opt[data-val="system"]').click();
    await expect(page.locator('#setFontPop')).toBeHidden();
    expect(await page.evaluate(() => document.documentElement.style.getPropertyValue('--font-ui'))).toContain('system-ui');
    expect(await page.evaluate(() => localStorage.getItem('qing.uifont'))).toBe('system');

    // 重开 → 搜索 → 点列表尾部选项（Times New Roman）：弹层门户到 body + fixed 定位，
    // 不被 .set-zone 的 overflow:hidden 裁剪（原地 absolute 时尾部行点不中）。
    await clickSettled(fontBtn);
    await page.locator('#setFontSearch').fill('Times');
    await page.locator('#setFontList .fontpick-opt[data-val="Times New Roman"]').click();
    await expect(page.locator('#setFontPop')).toBeHidden();
    expect(await page.evaluate(() => document.documentElement.style.getPropertyValue('--font-ui'))).toContain('Times New Roman');
    expect(await page.evaluate(() => localStorage.getItem('qing.uifont'))).toBe('Times New Roman');

    // 恢复「当前默认」→ 内联覆盖移除（回归 CSS 现状），存储值清空
    await clickSettled(fontBtn);
    await page.locator('#setFontList .fontpick-opt[data-val=""]').click();
    expect(await page.evaluate(() => document.documentElement.style.getPropertyValue('--font-ui'))).toBe('');
    expect(await page.evaluate(() => localStorage.getItem('qing.uifont'))).toBe('');
    expect(pageErrors(page), '界面字体交互不应抛未捕获异常').toEqual([]);
  });
});
