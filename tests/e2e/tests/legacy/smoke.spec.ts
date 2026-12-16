// 旧版特征测试目录 · 占位冒烟（第一条正式特征测试自工单 #25 起）。
// 作用：把「本目录默认打旧前端内核」的归属约定钉成一个可跑的用例——
// 页面必须落在旧前端内核入口上，且 self 模式下与新前端内核是两个不同实例。
// external 模式（QING_E2E_URL 直连 .app）只有单个实例：按约定显式跳过并说明原因。
import { test, expect } from '@playwright/test';
import { gotoBooted, pageErrors, legacyApiBase, newUiApiBase } from '../../helpers/uisrv';
import { skipIfExternal } from '../../helpers/kernels';

test.describe('旧版特征测试目录 · 归属冒烟（占位）', () => {
  test('本目录默认入口 = 旧前端内核：主页面在旧内核上启动完成', async ({ page }) => {
    skipIfExternal();
    await gotoBooted(page, '/');
    expect(page.url().startsWith(legacyApiBase()), `页面应落在旧前端内核（${legacyApiBase()}）`).toBe(
      true,
    );
    expect(newUiApiBase(), 'self 模式下新旧前端内核应是不同实例').not.toBe(legacyApiBase());
    expect(pageErrors(page), '旧前端主页面不应抛未捕获异常').toEqual([]);
  });
});
