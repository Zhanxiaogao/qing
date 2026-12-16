// ============================================================
// 规则5 反例：qing/e2e-no-class-selector —— 新前端 spec 绑 CSS 类名。
// 本文件必须始终被拒绝（npm run lint:counterexamples 钉住）。
// 校验时以 e2e/tests/counterexample.spec.ts 路径判定（不在豁免清单）。
// 规范依据：spec #18「Testing Decisions」（断言目标经 data-testid 定位的 DOM，
// 不断言 CSS 类名）；旧版特征测试是唯一例外，契约钩子白名单见 shared.mjs。
// 本目录不参与构建、tsconfig 与常规 lint（eslint.config.js ignores）。
// ============================================================
import { test, expect } from '@playwright/test';

test('类名绑定全形态', async ({ page }) => {
  await page.locator('.set-zone-head').click(); // 反例：纯类选择器
  await page.locator('div.qr-box').count(); // 反例：标签+类
  await page.waitForSelector('.toast-error'); // 反例：waitForSelector
  await page.locator('.show'); // 反例：单独 .show 不在白名单（契约钩子是精确匹配 #toast.show）
  await page.locator('#toast.show').click(); // 允许：壳契约钩子（白名单精确匹配）
  await page.locator('[data-testid="qr-root"]').click(); // 允许：data-testid
  await expect(page.getByText('确定')).toBeVisible(); // 允许：role/text
});
