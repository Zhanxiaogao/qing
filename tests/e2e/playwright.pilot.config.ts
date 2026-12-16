// 工单 #34：二维码窗口 Phase 0 试点数据测量专用 Playwright 配置。
//
// 隔离原因（工单验收第 5 条）：
// - 性能指标是阶段末 A/B 测量，不进常规 `playwright test` 与 CI 断言，
//   避免 CI 机器噪声造成偶发失败；
// - 复用 global-setup / global-teardown 同构双内核（同一个前端构建 + 同一个 Go 二进制，
//   新前端内核 QING_NEW_UI=all 与旧前端内核 QING_NEW_UI=0），保留 chromium + webkit 双引擎。
//
// 运行命令：cd e2e && npm run pilot:qr（可加 QING_SKIP_FRONTEND_BUILD=1 复用已有构建）
import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: './pilot',
  globalSetup: './global-setup.ts',
  globalTeardown: './global-teardown.ts',
  workers: 1,
  fullyParallel: false,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  retries: 0,
  reporter: [['list']],
  use: {
    headless: true,
    viewport: { width: 1280, height: 720 },
    actionTimeout: 10_000,
    navigationTimeout: 20_000,
    trace: 'off',
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
    {
      name: 'webkit',
      use: { ...devices['Desktop Safari'] },
    },
  ],
});
