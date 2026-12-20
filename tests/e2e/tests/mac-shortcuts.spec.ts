import { test, expect } from '@playwright/test';
import { gotoBooted } from '../helpers/uisrv';

interface QPlatApi {
  isMac: boolean;
  macSep: string;
  setOS: (os: string) => void;
  formatShortcut: (s: string) => string;
  formatShortcutText: (s: string) => string;
  localizeStaticShortcuts: (root?: Document | Element) => void;
}

const S = '\u2009';

test.describe('macOS 快捷键提示格式化与全应用展示', () => {
  test('QPLAT.formatShortcut 与 formatShortcutText 规则与幂等性（darwin vs windows）', async ({ page }) => {
    await gotoBooted(page, '/');

    const res = await page.evaluate(() => {
      const qp = (window as unknown as { QPLAT: QPlatApi }).QPLAT;
      const cases = [
        'Ctrl+Shift+K',
        'Shift+Alt+K',
        'Alt+K',
        'Shift+Ctrl+Alt+P',
        'Ctrl+Shift+J',
        'Ctrl+Shift+B 开关 / Alt+B 管理',
        'Alt++',
        'Alt+-',
        'Ctrl+/',
        'Ctrl+↑',
        'Ctrl+Enter',
        'Alt+Shift+Esc',
        'Del',
        'Escape',
        '⌃\u2009⇧\u2009R',
        '⇧\u2009⌘\u2009K',
      ];
      const textCases = [
        '支持：Ctrl+Enter 执行。',
        '输入问题或任务…（Enter 发送 / Shift+Enter 换行）',
        '选择图片（也可 Ctrl+V 粘贴 / 拖拽到窗口）',
        '关闭 (Esc)',
        '关闭 (Escape)',
        '放大 (Alt++)',
        '缩小 (Alt+-)',
        '每行 key: value，Ctrl+/ 注释禁用',
        '对所有待办按各自草稿提交（Alt+Shift+Enter）',
        '中止所有待办并丢弃草稿（Alt+Shift+Esc）',
        'please enter or delete or return safely',
      ];

      qp.setOS('darwin');
      const macShortcuts = Object.fromEntries(cases.map((c) => [c, qp.formatShortcut(c)]));
      const macTexts = Object.fromEntries(textCases.map((c) => [c, qp.formatShortcutText(c)]));
      const macIdempotent = Object.fromEntries(
        textCases.map((c) => [c, qp.formatShortcutText(qp.formatShortcutText(c))]),
      );

      qp.setOS('windows');
      const winShortcuts = Object.fromEntries(cases.map((c) => [c, qp.formatShortcut(c)]));
      const winTexts = Object.fromEntries(textCases.map((c) => [c, qp.formatShortcutText(c)]));

      return { macShortcuts, macTexts, macIdempotent, winShortcuts, winTexts, macSep: qp.macSep };
    });

    expect(res.macSep).toBe(S);
    expect(res.macShortcuts).toEqual({
      'Ctrl+Shift+K': `⇧${S}⌘${S}K`,
      'Shift+Alt+K': `⌥${S}⇧${S}K`,
      'Alt+K': `⌥${S}K`,
      'Shift+Ctrl+Alt+P': `⌥${S}⇧${S}⌘${S}P`,
      'Ctrl+Shift+J': `⇧${S}⌘${S}J`,
      'Ctrl+Shift+B 开关 / Alt+B 管理': `⇧${S}⌘${S}B 开关 / ⌥${S}B 管理`,
      'Alt++': `⌥${S}+`,
      'Alt+-': `⌥${S}-`,
      'Ctrl+/': `⌘${S}/`,
      'Ctrl+↑': `⌘${S}↑`,
      'Ctrl+Enter': `⌘${S}↩`,
      'Alt+Shift+Esc': `⌥${S}⇧${S}⎋`,
      Del: '⌫',
      Escape: '⎋',
      '⌃\u2009⇧\u2009R': `⌃${S}⇧${S}R`,
      '⇧\u2009⌘\u2009K': `⇧${S}⌘${S}K`,
    });

    expect(res.macTexts).toEqual({
      '支持：Ctrl+Enter 执行。': `支持：⌘${S}↩ 执行。`,
      '输入问题或任务…（Enter 发送 / Shift+Enter 换行）': `输入问题或任务…（↩ 发送 / ⇧${S}↩ 换行）`,
      '选择图片（也可 Ctrl+V 粘贴 / 拖拽到窗口）': `选择图片（也可 ⌘${S}V 粘贴 / 拖拽到窗口）`,
      '关闭 (Esc)': '关闭 (⎋)',
      '关闭 (Escape)': '关闭 (⎋)',
      '放大 (Alt++)': `放大 (⌥${S}+)`,
      '缩小 (Alt+-)': `缩小 (⌥${S}-)`,
      '每行 key: value，Ctrl+/ 注释禁用': `每行 key: value，⌘${S}/ 注释禁用`,
      '对所有待办按各自草稿提交（Alt+Shift+Enter）': `对所有待办按各自草稿提交（⌥${S}⇧${S}↩）`,
      '中止所有待办并丢弃草稿（Alt+Shift+Esc）': `中止所有待办并丢弃草稿（⌥${S}⇧${S}⎋）`,
      'please enter or delete or return safely': 'please enter or delete or return safely',
    });
    expect(res.macIdempotent).toEqual(res.macTexts);

    expect(res.winShortcuts['Ctrl+Shift+K']).toBe('Ctrl+Shift+K');
    expect(res.winShortcuts['Shift+Alt+K']).toBe('Shift+Alt+K');
    expect(res.winShortcuts['Alt++']).toBe('Alt++');
    expect(res.winTexts['支持：Ctrl+Enter 执行。']).toBe('支持：Ctrl+Enter 执行。');
  });

  test('顶栏规则快捷菜单在 darwin 下显示窄空格符号、原生 UI 字体且修正脚本/网络限制漂移', async ({ page }) => {
    await gotoBooted(page, '/');
    await page.evaluate(() => {
      (window as unknown as { QPLAT: QPlatApi }).QPLAT.setOS('darwin');
    });
    expect(await page.locator('html').evaluate((el) => el.classList.contains('plat-mac'))).toBe(true);

    const cases: Array<{ btn: string; menu: string; expected: string[] }> = [
      { btn: '#tbRewrite', menu: '#rwMenu', expected: [`⇧${S}⌘${S}K`, `⌥${S}⇧${S}K`, `⌥${S}K`] },
      { btn: '#tbBreakpoint', menu: '#bpCtx', expected: [`⇧${S}⌘${S}B`, `⌥${S}⇧${S}B`, `⌥${S}B`] },
      { btn: '#tbGateway', menu: '#gwQMenu', expected: [`⇧${S}⌘${S}G`, `⌥${S}⇧${S}G`, `⌥${S}G`] },
      { btn: '#tbMirror', menu: '#msMenu', expected: [`⇧${S}⌘${S}M`, `⌥${S}⇧${S}M`, `⌥${S}M`] },
      { btn: '#tbScript', menu: '#qsTopMenu', expected: [`⌥${S}⇧${S}⌘${S}P`, `⌥${S}⇧${S}P`, `⌥${S}P`] },
      { btn: '#tbThrottle', menu: '#thIconMenu', expected: [`⇧${S}⌘${S}J`] },
    ];

    for (const c of cases) {
      await page.locator(c.btn).click({ button: 'right' });
      const menu = page.locator(c.menu);
      await expect(menu, `${c.btn} 右键菜单 ${c.menu} 应可见`).toBeVisible();
      if (c.menu === '#bpCtx') {
        const scFont = await menu.getByText(`⇧${S}⌘${S}B`).evaluate((el) => getComputedStyle(el).fontFamily);
        expect(scFont).not.toMatch(/Menlo|Consolas|SFMono-Regular/i);
        expect(scFont).toMatch(/-apple-system|SF Pro|BlinkMacSystemFont/i);
      }
      const text = await menu.innerText();
      expect(text, `${c.menu} 不应残留 Ctrl+/Alt+/Shift+`).not.toMatch(/(?:Ctrl|Alt|Shift)\+/);
      for (const exp of c.expected) {
        expect(text, `${c.menu} 应包含 ${exp}`).toContain(exp);
      }
      await page.keyboard.press('Escape');
      await expect(menu).toBeHidden();
    }

    // 切回 windows 应移除 plat-mac 并恢复等宽字体
    await page.evaluate(() => {
      (window as unknown as { QPLAT: QPlatApi }).QPLAT.setOS('windows');
    });
    expect(await page.locator('html').evaluate((el) => el.classList.contains('plat-mac'))).toBe(false);
    await page.locator('#tbBreakpoint').click({ button: 'right' });
    await expect(page.locator('#bpCtx')).toBeVisible();
    const winFont = await page.locator('#bpCtx').getByText('Ctrl+Shift+B').evaluate((el) => getComputedStyle(el).fontFamily);
    expect(winFont).toMatch(/Consolas|Menlo|SFMono-Regular|monospace/i);
    await page.keyboard.press('Escape');
  });

  test('命令面板与静态 DOM / tooltip 在 darwin 与 windows 间正确同步', async ({ page }) => {
    await gotoBooted(page, '/');
    await page.evaluate(() => {
      (window as unknown as { QPLAT: QPlatApi }).QPLAT.setOS('darwin');
    });

    // 命令面板显示窄空格符号，且支持直接搜索 ⌘
    await page.evaluate(() => {
      (window as unknown as { openCommandPalette: () => void }).openCommandPalette();
    });
    const cpInput = page.locator('#cmdPaletteInput');
    await expect(cpInput).toBeVisible();
    await cpInput.click();
    await cpInput.pressSequentially('从剪贴板打开');
    await expect(page.locator('#cmdPaletteList button[data-cpi]').first().locator('span').last()).toHaveText(`⇧${S}⌘${S}O`);
    await cpInput.fill('⌘');
    expect(await page.locator('#cmdPaletteList button[data-cpi]').count()).toBeGreaterThan(0);
    await page.keyboard.press('Escape');

    // #btnClear hover tooltip
    const btnClear = page.locator('#btnClear');
    await btnClear.hover();
    const tipK = page.locator('#rcTip span').last();
    await expect(tipK).toHaveText(`⇧${S}⌘${S}R`);

    // 静态 HTML 属性与文案（darwin）
    expect(await page.locator('#reClose').getAttribute('data-tip')).toContain('⎋');
    expect(await page.locator('#aiInput').getAttribute('placeholder')).toContain(`↩ 发送 / ⇧${S}↩ 换行`);
    expect(await page.locator('[data-sc-text]').textContent()).toContain(`⌘${S}↩ 执行。`);
    const setKeysMac = await page.locator('[data-sc-keys] b').allTextContents();
    expect(setKeysMac).toEqual([`⌘${S}F`, `⌘${S}A`, '⌫', `⇧${S}⌘${S}R`]);

    // 切回 windows 应恢复原文
    await page.evaluate(() => {
      (window as unknown as { QPLAT: QPlatApi }).QPLAT.setOS('windows');
    });
    expect(await page.locator('#reClose').getAttribute('data-tip')).toContain('Esc');
    expect(await page.locator('#aiInput').getAttribute('placeholder')).toContain('Enter 发送 / Shift+Enter 换行');
    expect(await page.locator('[data-sc-text]').textContent()).toContain('Ctrl+Enter 执行。');
    const setKeysWin = await page.locator('[data-sc-keys] b').allTextContents();
    expect(setKeysWin).toEqual(['Ctrl+F', 'Ctrl+A', 'Del', 'Ctrl+Shift+R']);
  });

  test('/shortcuts 页面：默认 ⇧\u2009⌘\u2009R、高亮切换 ⌥↔⌘、物理 Control 录制显示 ⌃', async ({ page }) => {
    await gotoBooted(page, '/shortcuts');
    await page.evaluate(() => {
      localStorage.removeItem('qing.shortcuts.v1');
      localStorage.removeItem('qing.shortcut');
      localStorage.removeItem('qing.shortcut.highlight');
      const qsc = (window as unknown as { QSC?: { resetAll: () => void } }).QSC;
      if (qsc) qsc.resetAll();
      (window as unknown as { QPLAT: QPlatApi }).QPLAT.setOS('darwin');
      (window as unknown as { loadShortcut: () => void }).loadShortcut();
      (window as unknown as { renderScTable: () => void }).renderScTable();
    });

    const rowKey = (id: string) => page.locator(`.sc-row[data-scid="${id}"] .sc-row-key .kbd`);
    const hlIds = ['hl.red', 'hl.yellow', 'hl.green', 'hl.blue', 'hl.cyan', 'hl.strike', 'hl.reset'];
    await expect(rowKey('flows.clear')).toHaveText(`⇧${S}⌘${S}R`);
    const hlKeysOpt = await Promise.all(hlIds.map((id) => rowKey(id).innerText()));
    expect(hlKeysOpt).toEqual([`⌥${S}1`, `⌥${S}2`, `⌥${S}3`, `⌥${S}4`, `⌥${S}5`, `⌥${S}-`, `⌥${S}0`]);

    // 切换高亮修饰键：⌥ -> ⌘
    await page.locator('[data-schlmod="ctrl"]').click();
    const hlKeysCmd = await Promise.all(hlIds.map((id) => rowKey(id).innerText()));
    expect(hlKeysCmd).toEqual([`⌘${S}1`, `⌘${S}2`, `⌘${S}3`, `⌘${S}4`, `⌘${S}5`, `⌘${S}-`, `⌘${S}0`]);

    // 录制物理 Control+Shift+X -> 如实显示 ⌃\u2009⇧\u2009X
    await page.locator('.sc-row[data-scid="flows.clear"] [data-scact="edit"]').click();
    await expect(rowKey('flows.clear')).toHaveText('请按下按键…');
    await page.evaluate(() => {
      document.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'X',
          code: 'KeyX',
          ctrlKey: true,
          shiftKey: true,
          altKey: false,
          metaKey: false,
          bubbles: true,
          cancelable: true,
        }),
      );
    });
    await expect(rowKey('flows.clear')).toHaveText(`⌃${S}⇧${S}X`);

    // 全部重置恢复默认 ⇧\u2009⌘\u2009R 与 ⌥\u20091..0
    await page.locator('#btnResetSc').click();
    await page.locator('#cfmDlg .cfm-ok, #cfmDlg [data-ok], #cfmOk').first().click({ timeout: 3000 }).catch(() => {});
    await expect(rowKey('flows.clear')).toHaveText(`⇧${S}⌘${S}R`);
    await expect(rowKey('hl.red')).toHaveText(`⌥${S}1`);
  });
});
