// qing uisrv 直连 e2e 配置。
// 内核由 global-setup 自举（go build -tags http2legacy ./cmd/core，无壳），
// 或经 QING_E2E_URL 直连外部 uisrv（macos.yml 冒烟复用入口）。
import { defineConfig, devices } from '@playwright/test';

// 云端 CI（共享 Runner CPU 抖动较大）自动放宽超时与重试，功能断言本身保持严格。
const isCloudCI = Boolean(process.env.CI || process.env.GITHUB_ACTIONS);

export default defineConfig({
  testDir: './tests',
  globalSetup: './global-setup.ts',
  globalTeardown: './global-teardown.ts',
  // 单 worker：内核是共享被测对象（抓包开关/规则/主题是全局态），串行最稳
  workers: 1,
  fullyParallel: false,
  timeout: isCloudCI ? 90_000 : 45_000,
  expect: { timeout: isCloudCI ? 15_000 : 7_000 },
  forbidOnly: isCloudCI,
  retries: isCloudCI ? 2 : 0,
  reporter: [['list']],
  use: {
    headless: true,
    locale: 'zh-CN',
    viewport: { width: 1440, height: 900 },
    actionTimeout: isCloudCI ? 20_000 : 10_000,
    navigationTimeout: isCloudCI ? 35_000 : 20_000,
    trace: 'retain-on-failure',
  },
  projects: [
    {
      // 近似 Windows 壳的 WebView2（Evergreen，Chromium 111+）
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
    {
      // 近似 mac 壳的 WKWebView（引擎下限 Safari 16.4 档，spec #18「浏览器引擎下限」）
      name: 'webkit',
      use: { ...devices['Desktop Safari'] },
    },
  ],
});
