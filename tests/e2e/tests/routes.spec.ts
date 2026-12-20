// 多实例编辑器路由（/rewriteedit?id=）：uisrv handleUI 白名单把它映射到 index.html，
// 页面脚本按 ?id= 载入指定规则 —— 这是 Windows/mac 双壳开「一条规则一个窗」的同一渲染面。
import { test, expect } from '@playwright/test';
import {
  apiBase,
  gotoBooted,
  hasShellBridge,
  pageErrors,
  skipIfExternal,
  waitToast,
} from '../helpers/uisrv';
import { awaitFakeShell, fakeShellCalls, installFakeShell } from '../helpers/fakeshell';

const RULE_ID = 'e2e-rewrite-rule';
const SAVE_RULE_ID = 'e2e-rewrite-save-rule';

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

async function putSaveableRule(request: import('@playwright/test').APIRequestContext): Promise<void> {
  const res = await request.put(apiBase() + '/api/rules', {
    data: [
      {
        id: SAVE_RULE_ID,
        type: 'replaceResponse',
        enabled: true,
        kind: 'response',
        urlPattern: 'qing-e2e.example',
        bodyOn: true,
        bodyValue: '{"ok":true}',
        bodyType: 'text',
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

test.describe('重写编辑窗关闭行为（/rewriteedit）', () => {
  test('mac 假壳：点击保存调用 childWinClose 且表单不变空白', async ({ page, request }) => {
    skipIfExternal();
    await putSaveableRule(request);
    await installFakeShell(page, { preset: 'mac' });
    await gotoBooted(page, `/rewriteedit?id=${encodeURIComponent(SAVE_RULE_ID)}`);
    await awaitFakeShell(page);
    await expect(page.locator('#reName')).toHaveValue('E2E 测试规则', { timeout: 10_000 });

    await page.locator('#btnAddRule').click();
    await expect
      .poll(async () => (await fakeShellCalls(page)).some((c) => c.name === 'childWinClose'))
      .toBe(true);
    await expect(page.locator('#reDlg')).toHaveClass(/\bshow\b/);
    expect(pageErrors(page), '保存关窗不应产生未捕获异常').toEqual([]);
  });

  test('mac 假壳：点击取消调用 childWinClose', async ({ page, request }) => {
    skipIfExternal();
    await putSaveableRule(request);
    await installFakeShell(page, { preset: 'mac' });
    await gotoBooted(page, `/rewriteedit?id=${encodeURIComponent(SAVE_RULE_ID)}`);
    await awaitFakeShell(page);
    await expect(page.locator('#reName')).toHaveValue('E2E 测试规则', { timeout: 10_000 });

    await page.locator('#reCancel').click();
    await expect
      .poll(async () => (await fakeShellCalls(page)).some((c) => c.name === 'childWinClose'))
      .toBe(true);
    expect(pageErrors(page), '取消关窗不应产生未捕获异常').toEqual([]);
  });

  test('windows 假壳：点击保存调用 winFinishClose', async ({ page, request }) => {
    skipIfExternal();
    await putSaveableRule(request);
    await installFakeShell(page, { preset: 'windows' });
    await gotoBooted(page, `/rewriteedit?id=${encodeURIComponent(SAVE_RULE_ID)}`);
    await expect(page.locator('#reName')).toHaveValue('E2E 测试规则', { timeout: 10_000 });

    await page.locator('#btnAddRule').click();
    await expect
      .poll(async () => (await fakeShellCalls(page)).some((c) => c.name === 'winFinishClose'))
      .toBe(true);
    expect(pageErrors(page), '保存关窗不应产生未捕获异常').toEqual([]);
  });

  test('无壳浏览器：点击保存后保持编辑窗可见不出现空白页', async ({ page, request }) => {
    skipIfExternal();
    await putSaveableRule(request);
    await gotoBooted(page, `/rewriteedit?id=${encodeURIComponent(SAVE_RULE_ID)}`);
    test.skip(await hasShellBridge(page), '当前页面已注入桌面壳桥');
    await expect(page.locator('#reName')).toHaveValue('E2E 测试规则', { timeout: 10_000 });

    await page.locator('#btnAddRule').click();
    expect(await waitToast(page, '规则已保存', 3_000), '应弹出「规则已保存」提示').toBe(true);
    await expect(page.locator('#reDlg')).toBeVisible();
    expect(pageErrors(page), '保存不应产生未捕获异常').toEqual([]);
  });
});
