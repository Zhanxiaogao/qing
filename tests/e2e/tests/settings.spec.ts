// 设置入口的无壳回退：探测 window.openSettingsWindow 失败 → 页内 toast 提示。
// 主页面已定板「删抽屉 + 只留独立窗口」，不再有设置抽屉：无壳下只提示「设置窗口需要在
// 桌面端打开」，设置只在独立设置页 /settings 提供。
// 页面里注入了桥的壳环境下同一入口由独立窗口接管，不出现回退提示。
import { test, expect } from '@playwright/test';
import { gotoBooted, hasShellBridge, pageErrors, waitToast } from '../helpers/uisrv';

test.describe('设置入口回退与子路由', () => {
  test('设置入口回退：无壳 → toast 提示；主页面不以抽屉形态打开设置', async ({ page }) => {
    await gotoBooted(page, '/');
    const shell = await hasShellBridge(page);
    await page.locator('#toolSettings').click();
    // 无论有无壳，主页面的设置面板都不得以抽屉形态打开
    await expect(page.locator('#setDrawer')).not.toHaveClass(/show/);
    const toastSeen = await waitToast(page, '设置窗口需要在桌面端打开');
    if (shell) {
      expect(toastSeen, '壳模式下设置入口由桥接管，不应出现无壳回退提示').toBe(false);
    } else {
      expect(toastSeen, '无壳模式探测失败应回退为页内 toast').toBe(true);
    }
    expect(pageErrors(page), '回退路径不应抛未捕获异常').toEqual([]);
  });

  test('子路由 /settings：独立设置页渲染（body.setwin + 标题）', async ({ page }) => {
    await gotoBooted(page, '/settings');
    await expect(page.locator('body.setwin')).toBeAttached();
    await expect(page).toHaveTitle('设置 — qing');
    // 设置页内同样渲染主题区（后续主题持久化用例依赖它）
    await expect(page.locator('#themeRow .theme-btn')).toHaveCount(3);
    expect(pageErrors(page), '设置页不应有未捕获异常').toEqual([]);
  });
});
