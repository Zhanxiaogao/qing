// 主题管线（窗口内交互 + 内核持久化）：/settings 页的主题按钮 → POST /api/theme → GET 回读。
// 主题是「内核 /api/theme 是唯一真源」的管线（3s 校准轮询），这里验证 UI 动作真的落到了内核。
import { test, expect } from '@playwright/test';
import { apiBase, clickSettled, gotoBooted, getJSON } from '../helpers/uisrv';

async function themeMode(request: import('@playwright/test').APIRequestContext): Promise<string> {
  const body = await getJSON(request, '/api/theme');
  return String(body.mode);
}

test.describe('主题切换与持久化', () => {
  test('设置页切浅色 → /api/theme mode=light；切回深色 → mode=dark', async ({ page, request }) => {
    // 先将内核归位为深色，避免受上一条用例遗留态影响
    const reset = await request.post(apiBase() + '/api/theme', {
      data: { mode: 'dark' },
      headers: { 'Content-Type': 'application/json' },
    });
    expect(reset.ok(), '内核主题归位深色').toBeTruthy();

    await gotoBooted(page, '/settings');
    // 设置页双栏重构后默认激活「外观与主题」分组，#themeRow 首屏直接可见。
    const light = page.locator('#themeRow .theme-btn[data-theme="light"]');
    const dark = page.locator('#themeRow .theme-btn[data-theme="dark"]');
    await expect(light).toBeVisible();

    await clickSettled(light);
    // 页内视觉反馈：html 根节点切换 light 类（切换主题不再弹 toast）
    await expect(page.locator('html')).toHaveClass(/\blight\b/);
    // 内核真源：POST /api/theme 持久化（expect.poll 轮询，容忍落盘时差）
    await expect
      .poll(() => themeMode(request), { timeout: 5_000, message: '切浅色应持久化到 /api/theme' })
      .toBe('light');

    // 反向切换：恢复默认深色（同时验证反向持久化，并给后续用例留干净状态）
    await clickSettled(dark);
    await expect(page.locator('html')).not.toHaveClass(/\blight\b/);
    await expect
      .poll(() => themeMode(request), { timeout: 5_000, message: '切深色应持久化到 /api/theme' })
      .toBe('dark');
  });
});
