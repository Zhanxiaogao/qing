// 多实例编辑器路由（/rewriteedit?id=）：uisrv handleUI 白名单把它映射到 index.html，
// 页面脚本按 ?id= 载入指定规则 —— 这是 Windows/mac 双壳开「一条规则一个窗」的同一渲染面。
import { test, expect } from '@playwright/test';
import { apiBase, gotoBooted, pageErrors } from '../helpers/uisrv';

const RULE_ID = 'e2e-rewrite-rule';

async function putRule(request: import('@playwright/test').APIRequestContext): Promise<void> {
  const res = await request.put(apiBase() + '/api/rules', {
    data: [
      {
        id: RULE_ID,
        enabled: true,
        kind: 'request',
        urlPattern: 'qing-e2e.example',
        target: 'header',
        headerName: 'X-Qing-E2E',
        value: '1',
        op: 'set',
        name: 'E2E 测试规则',
      },
    ],
  });
  expect(res.ok(), `PUT /api/rules → ${res.status()}`).toBeTruthy();
}

test.describe('编辑器路由（多实例 ?id=）', () => {
  test('/rewriteedit 新建：渲染类型选择器（编辑器页骨架）', async ({ page }) => {
    const errors = await gotoBooted(page, '/rewriteedit');
    await expect(page.locator('#rtList .rt-item[data-type]').first()).toBeVisible();
    await expect(page).toHaveTitle('新建规则 — qing');
    expect(pageErrors(page), '编辑器页不应有未捕获异常').toEqual([]);
  });

  test('/rewriteedit?id=<规则>：载入指定规则（名称回填 + 标题）', async ({ page, request }) => {
    await putRule(request);
    const errors = await gotoBooted(page, `/rewriteedit?id=${encodeURIComponent(RULE_ID)}`);
    await expect(page.locator('#reName')).toHaveValue('E2E 测试规则', { timeout: 10_000 });
    await expect(page).toHaveTitle('编辑：E2E 测试规则 — qing');
    expect(pageErrors(page), '编辑器页不应有未捕获异常').toEqual([]);
  });
});
