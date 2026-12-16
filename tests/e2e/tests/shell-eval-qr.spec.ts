// 壳契约 spec（工单 #28）：壳对页面的 Eval 字面量在二维码入口（新前端）上全部生效。
// 回放脚本逐字取自入库单源 core/internal/shellapi/testdata/shell-contract.json
//（helpers/fakeshell.ts#replayShellEval，与 Windows 壳 .Eval( 实参逐字一致）。
//
// 子窗入口与主窗的差异（工单 #28 明确）：
// - 退出落盘握手（__qingFlushHistory → winFinishClose）只有主窗使用：子窗入口不实现、
//   回放 flush-history 只断言无害（不抛错、无未捕获异常），不断言握手发生；
// - 其余 Eval（子窗关闭、退出遮罩、悬停抑制、贴靠提示）在子窗入口上必须生效。
import { test, expect } from '@playwright/test';
import { gotoBooted, pageErrors } from '../helpers/uisrv';
import { installFakeShell, fakeShellCalls, replayShellEval, shellEvalIds } from '../helpers/fakeshell';

test.describe('壳契约 Eval 回放（/qr 新前端入口，windows 预设）', () => {
  test('解析期 <html> 即带 stale-hover（悬停抑制初始态）', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    expect(
      await page.evaluate(() => document.documentElement.classList.contains('stale-hover')),
      '入口 HTML 解析期自带 stale-hover（与旧前端 index.html:2 同构）',
    ).toBe(true);
  });

  test('stale-hover-child 置位 <html>；真实鼠标移动（movement≠0）才清除；合成移动与 visibilitychange 重新置位', async ({
    page,
  }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const cls = () =>
      page.evaluate(() => document.documentElement.classList.contains('stale-hover'));
    // 壳 Eval 置位（隐藏窗口前 Go 侧调用）
    await replayShellEval(page, 'stale-hover-child');
    expect(await cls(), '回放 stale-hover-child 应置位 <html>').toBe(true);
    // 真实鼠标移动（movementX/Y 非零）清除
    await page.evaluate(() => {
      window.dispatchEvent(
        new MouseEvent('mousemove', { movementX: 3, movementY: -2, bubbles: true }),
      );
    });
    expect(await cls(), '真实鼠标移动应清除 stale-hover').toBe(false);
    // Windows 合成 mousemove（movement=0）不得清除
    await replayShellEval(page, 'stale-hover-child');
    await page.evaluate(() => {
      window.dispatchEvent(new MouseEvent('mousemove', { movementX: 0, movementY: 0, bubbles: true }));
    });
    expect(await cls(), 'movement=0 的合成 mousemove 不得清除').toBe(true);
    // visibilitychange（隐藏与显示都）重新置位
    await page.evaluate(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });
    expect(await cls(), 'visibilitychange 应重新置位').toBe(true);
    expect(errs).toEqual([]);
  });

  test('snap-hover-show / snap-hover-hide：切换 #ctbMax.snap-hover 并经共享悬停提示给出按钮提示', async ({
    page,
  }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const snap = () =>
      page.evaluate(() => document.getElementById('ctbMax')?.classList.contains('snap-hover') ?? false);
    await replayShellEval(page, 'snap-hover-show');
    expect(await snap(), '贴靠布局弹出 ⇒ #ctbMax.snap-hover').toBe(true);
    // 提示走共享悬停提示单例（锚在按钮中点下缘），不另起浮层
    const tip = page.getByTestId('hover-tip');
    await expect(tip, 'setCaptionSnapHover(true) 应显示共享悬停提示').toBeVisible();
    expect(await tip.textContent(), '提示文案 = 按钮的 data-tip（winIsMaximized=true ⇒ 还原）').toBe(
      '还原',
    );
    const box = await page.getByTestId('win-max').boundingBox();
    const tipBox = await tip.boundingBox();
    // 定位 = 按钮水平中点 / 按钮底边 + 偏移(12,16)（旧前端 RCTIP.show(btn, mid, bottom)）
    expect(Math.round(tipBox!.x)).toBe(Math.round(box!.x + box!.width / 2 + 12));
    expect(Math.round(tipBox!.y)).toBe(Math.round(box!.y + box!.height + 16));
    await replayShellEval(page, 'snap-hover-hide');
    expect(await snap(), '贴靠布局收起 ⇒ snap-hover 移除').toBe(false);
    await expect(tip, 'setCaptionSnapHover(false) 应收起提示').toBeHidden();
    expect(errs).toEqual([]);
  });

  test('sysmenu-close-child（#ctbClose click）→ winClose；退出遮罩 Eval 改写 #bootMask / #bootText', async ({
    page,
  }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    // 回放前基线：启动完成 ⇒ 遮罩隐藏
    await expect(page.locator('#bootMask')).toBeHidden();
    // 系统菜单「关闭」：壳脚本派发 #ctbClose 的 click → 页面调用 winClose
    await replayShellEval(page, 'sysmenu-close-child');
    expect(
      (await fakeShellCalls(page)).some((c) => c.name === 'winClose'),
      '回放 sysmenu-close-child 应触发 window.winClose()',
    ).toBe(true);
    // 退出遮罩：改写 #bootMask / #bootText 为「正在退出…」并重新显示（常驻元素，不卸载）
    await replayShellEval(page, 'exit-mask');
    await expect(page.locator('#bootMask'), '退出遮罩按壳脚本显示').toBeVisible();
    await expect(page.locator('#bootText')).toHaveText('正在退出…');
    expect(errs).toEqual([]);
  });

  test('flush-history 回放在子窗入口无害（退出落盘握手是主窗义务，子窗不实现）', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await expect(page.locator('[data-testid="qr-root"]')).toBeAttached(); // 页面照常活着
    await replayShellEval(page, 'flush-history'); // 抛错即失败
    await expect(page.locator('[data-testid="qr-root"]')).toBeAttached();
    expect(pageErrors(page), '回放 flush-history 不得产生未捕获异常').toEqual([]);
  });

  test('Esc 不关窗（#25 实测：旧二维码窗口没有 Esc 关窗路径，新前端不新增）', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.keyboard.press('Escape');
    await page.keyboard.press('Escape');
    expect(
      (await fakeShellCalls(page)).some((c) => c.name === 'winClose'),
      'Esc 不得触发关窗（与旧前端一致，Esc 只关悬停提示/浮层）',
    ).toBe(false);
    await expect(page.locator('[data-testid="qr-root"]')).toBeAttached();
    expect(errs).toEqual([]);
  });

  test('全部 11 段字面量壳 Eval 逐字回放无异常', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    expect(shellEvalIds()).toHaveLength(11);
    for (const id of shellEvalIds()) {
      await replayShellEval(page, id); // 抛错即失败
    }
    expect(pageErrors(page), '子窗全量回放不得产生未捕获异常').toEqual([]);
    expect(errs).toEqual([]);
  });
});
