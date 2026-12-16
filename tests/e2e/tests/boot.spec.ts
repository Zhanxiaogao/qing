// 主窗口启动冒烟：/api/health 探活 + 页面启动完成（骨架屏隐藏、无未捕获异常、boot-mark 上报）。
import { test, expect } from '@playwright/test';
import { apiBase, gotoBooted, pageErrors } from '../helpers/uisrv';

test.describe('主窗口启动', () => {
  test('GET /api/health：status=ok 且服务字段齐备', async ({ request }) => {
    const res = await request.get(apiBase() + '/api/health');
    expect(res.ok(), `health → ${res.status()}`).toBeTruthy();
    const body = (await res.json()) as { status?: string; uncaptured?: unknown; nativeDialogs?: unknown };
    expect(body.status).toBe('ok');
    expect(typeof body.uncaptured).toBe('number');
    // nativeDialogs 的期望值取决于被测端有没有壳 hook 注册（self 无壳=false，.app=true），
    // 只断言字段存在，不在本套件里钉死 —— caps 语义归 caps 断言用例管。
    expect(typeof body.nativeDialogs).toBe('boolean');
  });

  test('主页面启动完成：骨架屏隐藏、无未捕获异常、POST /api/boot-mark 上报', async ({ page }) => {
    const bootMark = page.waitForResponse(
      (r) => r.url().includes('/api/boot-mark') && r.request().method() === 'POST',
      { timeout: 15_000 },
    );
    await gotoBooted(page, '/');
    await bootMark;
    expect(pageErrors(page), '页面不应有未捕获异常').toEqual([]);
    // 主界面骨架已渲染（会话列表 tbody 存在）
    await expect(page.locator('#flowBody')).toBeAttached();
  });
});
