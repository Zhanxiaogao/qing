// 主题管线（窗口内交互 + 内核持久化）：/settings 页的主题按钮 → POST /api/theme → GET 回读。
// 主题是「内核 /api/theme 是唯一真源」的管线（3s 校准轮询），这里验证 UI 动作真的落到了内核。
import { test, expect } from '@playwright/test';
import { gotoBooted, getJSON } from '../helpers/uisrv';

async function themeMode(request: import('@playwright/test').APIRequestContext): Promise<string> {
  const body = await getJSON(request, '/api/theme');
  return String(body.mode);
}

test.describe('主题切换与持久化', () => {
  test('设置页切浅色 → /api/theme mode=light；切回深色 → mode=dark', async ({ page, request }) => {
    await gotoBooted(page, '/settings');
    // 设置抽屉的顶层分区默认全部折叠（首次使用，localStorage 无记录），
    // 先展开「主题」分区再点外观模式按钮。
    const themeZone = page
      .locator('#setDrawer .set-zone')
      .filter({ has: page.locator('.set-zone-name', { hasText: /^主题$/ }) });
    await themeZone.locator('.set-zone-head').click();
    await expect(themeZone).not.toHaveClass(/zonefold-closed/);
    const light = page.locator('#themeRow .theme-btn[data-theme="light"]');
    const dark = page.locator('#themeRow .theme-btn[data-theme="dark"]');

    await light.click();
    // 页内反馈：toast「主题：浅色」
    await expect(page.locator('#toast.show')).toContainText('主题：浅色');
    // 内核真源：POST /api/theme 持久化（expect.poll 轮询，容忍落盘时差）
    await expect
      .poll(() => themeMode(request), { timeout: 5_000, message: '切浅色应持久化到 /api/theme' })
      .toBe('light');

    // 反向切换：恢复默认深色（同时验证反向持久化，并给后续用例留干净状态）
    await dark.click();
    await expect(page.locator('#toast.show')).toContainText('主题：深色');
    await expect
      .poll(() => themeMode(request), { timeout: 5_000, message: '切深色应持久化到 /api/theme' })
      .toBe('dark');
  });
});
