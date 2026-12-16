// 无壳回退 toast：typeof 探测失败 → 页内 toast / 抽屉回退（工单 #15 的核心路径）。
// 有壳环境（桥已注入）下同一交互应走独立窗口、不出现回退提示 —— 用例按桥探测结果分支断言。
import { test, expect } from '@playwright/test';
import { gotoBooted, hasShellBridge, waitToast } from '../helpers/uisrv';
import { captureOneFlow } from '../helpers/traffic';

test.describe('无壳回退 toast', () => {
  test('重写规则（Alt+K）：无壳 → toast「重写规则窗口需要在桌面端打开」', async ({ page }) => {
    await gotoBooted(page, '/');
    const shell = await hasShellBridge(page);
    await page.keyboard.press('Alt+k');
    const toastSeen = await waitToast(page, '重写规则窗口需要在桌面端打开');
    if (shell) {
      expect(toastSeen, '壳模式下重写入口由桥接管，不应出现无壳回退提示').toBe(false);
    } else {
      expect(toastSeen, '无壳模式探测失败应回退为页内 toast').toBe(true);
    }
  });

  test('详情（选中会话 + Ctrl/Cmd+N）：无壳 → toast「当前环境不支持独立详情窗口」', async ({ page }) => {
    const { flowMarker } = await captureOneFlow();
    await gotoBooted(page, '/');
    const shell = await hasShellBridge(page);
    // 选中刚产生的那条会话（会话列表本身也是「窗口内交互」的一部分）
    const row = page.locator('#flowBody tr[data-id]').filter({ hasText: flowMarker }).first();
    await expect(row, '抓包产生的会话应出现在列表').toBeVisible({ timeout: 10_000 });
    await row.click();
    await page.keyboard.press('ControlOrMeta+n');
    const toastSeen = await waitToast(page, '当前环境不支持独立详情窗口');
    if (shell) {
      expect(toastSeen, '壳模式下详情由桥接管，不应出现无壳回退提示').toBe(false);
    } else {
      expect(toastSeen, '无壳模式探测失败应回退为页内 toast').toBe(true);
    }
  });
});
