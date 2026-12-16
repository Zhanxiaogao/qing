// ============================================================
// 规则5 反例（豁免机制演示）：qing/e2e-no-class-selector 的三种豁免。
// 同一份文件在 lint:counterexamples 里按两条路径各校验一次：
// - e2e/tests/legacy/counterexample.spec.ts → 目录豁免 → 零命中；
// - e2e/tests/counterexample.spec.ts → 只有未标记的行被拒（本文件钉 1 条）。
// 本目录不参与构建、tsconfig 与常规 lint（eslint.config.js ignores）。
// ============================================================
import { test, expect } from '@playwright/test';

test('行内豁免标记', async ({ page }) => {
  await page.locator('.marked-one').click(); // qing-e2e-class-allow(理由：临时对照旧弹窗，路由迁移后删除)
  // qing-e2e-class-allow-begin(理由：整段对照旧列表交互)
  await page.locator('.marked-two').click();
  await page.locator('.marked-three').click();
  // qing-e2e-class-allow-end
  await page.locator('.unmarked').click(); // 未标记：必须被拒
  expect(page).toBeDefined();
});
