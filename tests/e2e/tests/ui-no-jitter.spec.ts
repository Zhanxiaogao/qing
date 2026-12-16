// 全站桌面端 UI 防像素抖动回归测试：
// 1. 静态扫描 src/core/internal/uisrv/ 下全部 CSS，拦截四类抖动源回潮：
//    - :hover 态 filter: brightness(...) 合成层升降
//    - :hover / :active 态 transform: scale(...) 物理缩放
//    - 居中弹窗常驻 translate(-50%, -50%) 半像素边界
//    - :hover 态 display: flex/block/inline-flex 挤压同行布局
// 2. 运行态在主窗与设置抽屉中实测关键控件 hover / mousedown(:active) / 切换态，
//    断言包围盒坐标与尺寸变化为 0px。
import fs from 'node:fs';
import path from 'node:path';
import { test, expect, Locator } from '@playwright/test';
import { gotoBooted, hasShellBridge, pageErrors } from '../helpers/uisrv';

const UISRV_DIR = path.resolve(__dirname, '../../../src/core/internal/uisrv');

function walkCss(dir: string): string[] {
  const out: string[] = [];
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, ent.name);
    if (ent.isDirectory()) out.push(...walkCss(full));
    else if (ent.isFile() && ent.name.endsWith('.css')) out.push(full);
  }
  return out.sort();
}

async function assertZeroJitterOnHoverAndPress(page: any, loc: Locator, label: string) {
  await expect(loc, `${label} 应可见`).toBeVisible();
  const box0 = await loc.boundingBox();
  expect(box0, `${label} 应有包围盒`).not.toBeNull();

  await loc.hover();
  await page.waitForTimeout(160);
  const boxHover = await loc.boundingBox();
  expect(boxHover, `${label} hover 后应有包围盒`).not.toBeNull();
  for (const k of ['x', 'y', 'width', 'height'] as const) {
    expect(
      Math.abs(boxHover![k] - box0![k]),
      `${label} hover 时 ${k} 不应偏移 (rest=${box0![k]}, hover=${boxHover![k]})`,
    ).toBeLessThan(0.05);
  }

  const cx = box0!.x + box0!.width / 2;
  const cy = box0!.y + box0!.height / 2;
  await page.mouse.move(cx, cy);
  await page.mouse.down();
  await page.waitForTimeout(160);
  const boxActive = await loc.boundingBox();
  await page.mouse.up();
  expect(boxActive, `${label} active 时应有包围盒`).not.toBeNull();
  for (const k of ['x', 'y', 'width', 'height'] as const) {
    expect(
      Math.abs(boxActive![k] - box0![k]),
      `${label} active 按压时 ${k} 不应偏移 (rest=${box0![k]}, active=${boxActive![k]})`,
    ).toBeLessThan(0.05);
  }
}

test.describe('全站 UI 防像素抖动回归', () => {
  test('静态 CSS 巡检：禁止 hover filter、交互 scale、居中弹窗 translate(-50%) 与 hover display 挤压', () => {
    const files = walkCss(UISRV_DIR);
    expect(files.length).toBeGreaterThanOrEqual(15);

    const violations: string[] = [];
    for (const f of files) {
      const rel = path.relative(UISRV_DIR, f).replace(/\\/g, '/');
      const raw = fs.readFileSync(f, 'utf8');
      const clean = raw.replace(/\/\*[\s\S]*?\*\//g, '');
      const ruleRe = /([^{}@]+)\{([^{}]+)\}/g;
      let m: RegExpExecArray | null;
      while ((m = ruleRe.exec(clean)) !== null) {
        const sel = m[1].replace(/\s+/g, ' ').trim();
        const body = m[2].replace(/\s+/g, ' ').trim();

        if (sel.includes(':hover') && /\bfilter\s*:\s*(?!none\b)/.test(body)) {
          violations.push(`[hover-filter] ${rel} | ${sel} => ${body}`);
        }
        if ((sel.includes(':hover') || sel.includes(':active')) && /\btransform\s*:\s*[^;]*scale\(/.test(body)) {
          violations.push(`[interactive-scale] ${rel} | ${sel} => ${body}`);
        }
        if (sel.includes(':hover') && /\bdisplay\s*:\s*(flex|inline-flex|block|grid)\b/.test(body)) {
          violations.push(`[hover-display] ${rel} | ${sel} => ${body}`);
        }
        if (
          /\.(redlg|rpd|cgdlg|namedlg|qr-dialog)\b|#gwDlg\b/.test(sel) &&
          /translate\([^)]*-50%/.test(body)
        ) {
          violations.push(`[modal-half-pixel] ${rel} | ${sel} => ${body}`);
        }
      }
    }
    expect(violations, `发现防抖违规项:\n${violations.join('\n')}`).toEqual([]);
  });

  test('运行态实测：主窗工具栏、设置主题/强调色与居中弹窗 hover/click 零位移', async ({ page }) => {
    await gotoBooted(page, '/');

    // 1. 主窗顶栏按钮与快捷图标：hover + mousedown 均零位移（顶栏抓包主按钮 ID 为 #btnSim）
    await assertZeroJitterOnHoverAndPress(page, page.locator('#btnSim'), '抓包主按钮 #btnSim');
    const firstQicon = page.locator('.topbar .qicon:visible').first();
    await assertZeroJitterOnHoverAndPress(page, firstQicon, '顶栏快捷图标 .qicon');

    // 2. 设置页主题按钮切换 & 强调色色块 hover/active 零位移（无壳模式，#toolSettings 已改为独立 /settings 窗口）
    if (!(await hasShellBridge(page))) {
      await gotoBooted(page, '/settings');
      await expect(page.locator('#setDrawer')).toBeVisible();
      const themeZone = page
        .locator('#setDrawer .set-zone')
        .filter({ has: page.locator('.set-zone-name', { hasText: /^主题$/ }) });
      if (await themeZone.evaluate((el) => el.classList.contains('zonefold-closed'))) {
        await themeZone.locator('.set-zone-head').click();
      }

      const themeBtns = page.locator('#setDrawer .theme-btn:visible');
      const count = await themeBtns.count();
      expect(count).toBeGreaterThanOrEqual(2);
      const beforeWidths: number[] = [];
      for (let i = 0; i < count; i++) {
        const b = await themeBtns.nth(i).boundingBox();
        beforeWidths.push(b!.width);
      }
      // 切换点击主题按钮后，所有按钮宽度保持一致（font-weight 锁定无抖动）
      await themeBtns.nth(1).click();
      await page.waitForTimeout(160);
      for (let i = 0; i < count; i++) {
        const b = await themeBtns.nth(i).boundingBox();
        expect(Math.abs(b!.width - beforeWidths[i]), `主题按钮 ${i} 切换后宽度不应抖动`).toBeLessThan(0.05);
      }

      // 强调色色块 hover + press 零位移
      const firstSwatch = page.locator('#setDrawer .acc-sw:visible').first();
      await assertZeroJitterOnHoverAndPress(page, firstSwatch, '强调色色块 .acc-sw');
    }

    expect(pageErrors(page), '防抖交互巡检不应抛未捕获异常').toEqual([]);
  });
});
