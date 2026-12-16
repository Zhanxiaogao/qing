// 悬停提示语义（工单 #28）：全站单例（#rcTip，data-testid=hover-tip）的验收口径。
// 悬停提示行为验收判据：
// 截断判定只认 overflow:hidden/clip、截断优先于显式文案、data-tip-always 最高、
// 指针定位后冻结、300ms 延迟、Esc 只关提示、层级高于全部弹窗、不渲染 HTML、
// 过渡走 --m-micro/--ease-enter、减弱档无过渡。
//
// 测试靶：/qr 的真实可及目标 = 标题栏按钮（显式声明 data-tip）；截断 / 表格收手 /
// 层级 / HTML 注入防护等语义用「页面内注入的探测元素」驱动共享单例（提示的
// 全部监听在 document 捕获阶段，对任何元素生效；不往被测应用里加测试专用代码）。
import { test, expect, type Page } from '@playwright/test';
import { gotoBooted } from '../helpers/uisrv';
import { installFakeShell, fakeShellCalls } from '../helpers/fakeshell';
import { tokenValuesEqual } from '../helpers/tokens';

const tipLoc = '[data-testid="hover-tip"]';

/** 在页面里注入一个悬停靶并悬停之（真实 mouseover 路径，300ms 后应弹提示） */
async function hoverProbe(
  page: Page,
  html: string,
  opts: { position?: { x: number; y: number } } = {},
): Promise<void> {
  await page.evaluate((markup) => {
    document.getElementById('qing-tip-probe')?.remove();
    const host = document.createElement('div');
    host.id = 'qing-tip-probe';
    host.innerHTML = markup;
    document.body.appendChild(host);
  }, html);
  await page.locator('#qing-tip-probe [data-probe]').first().hover(opts);
}

test.describe('悬停提示 · 显式声明（标题栏按钮 = #28 自带目标）', () => {
  test('300ms 延迟后显示 data-tip 文案；显示前不出现', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const min = page.getByTestId('win-min');
    // 真实指针进入：hover 返回时 mouseover 已派发、300ms 计时已起表——
    // 120ms 后必须仍未显示，再过 300ms 必须显示。
    await min.hover();
    await page.waitForTimeout(120);
    await expect(page.locator(tipLoc), '延迟期内不显示').toBeHidden();
    await page.waitForTimeout(300);
    await expect(page.locator(tipLoc), '300ms 后显示「最小化」').toBeVisible();
    await expect(page.locator(tipLoc)).toHaveText('最小化');
    expect(errs).toEqual([]);
  });

  test('指针位置定位（偏移 +12/+16），显示后不跟随指针', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const min = page.getByTestId('win-min');
    const box = (await min.boundingBox())!;
    await min.hover(); // 指针到按钮中心
    await expect(page.locator(tipLoc)).toBeVisible();
    const at = await page.locator(tipLoc).boundingBox();
    expect(Math.round(at!.x), 'left = 指针x + 12').toBe(
      Math.round(box.x + box.width / 2 + 12),
    );
    expect(Math.round(at!.y), 'top = 指针y + 16').toBe(Math.round(box.y + box.height / 2 + 16));
    // 显示后指针仍在提示主体内移动：位置冻结（不跟随）。
    // （移出主体会 mouseout 收起——那是另一条语义，由 pointerdown 用例覆盖。）
    await page.mouse.move(box.x + 8, box.y + 8);
    await page.waitForTimeout(60);
    const after = await page.locator(tipLoc).boundingBox();
    expect(after!.x, '显示后不跟随指针').toBe(at!.x);
    expect(after!.y).toBe(at!.y);
    expect(errs).toEqual([]);
  });

  test('Esc 只关提示（不关窗、不记录 winClose）', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.getByTestId('win-min').hover();
    await expect(page.locator(tipLoc)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator(tipLoc), 'Esc 收起提示').toBeHidden();
    // 旧二维码窗口没有 Esc 关窗路径（#25 实测）；提示开着时 Esc 也不得产生 winClose。
    // 移出再移回（真实 mouseover 重进）后提示再次可显。
    await page.mouse.move(400, 300);
    await page.getByTestId('win-min').hover();
    await expect(page.locator(tipLoc)).toBeVisible();
    await page.keyboard.press('Escape');
    expect(
      (await fakeShellCalls(page)).some((c) => c.name === 'winClose'),
      'Esc 只关提示，不得触发关窗',
    ).toBe(false);
    expect(errs).toEqual([]);
  });

  test('pointerdown 收起提示', async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.getByTestId('win-min').hover();
    await expect(page.locator(tipLoc)).toBeVisible();
    await page.mouse.move(640, 400);
    await page.mouse.down();
    await page.mouse.up();
    await expect(page.locator(tipLoc), '页面任意按下收起提示').toBeHidden();
    expect(errs).toEqual([]);
  });
});

test.describe('悬停提示 · 截断判定与判序（页面内探测元素）', () => {
  test.beforeEach(async ({ page }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
  });

  test('横向截断（scrollWidth > clientWidth，overflow:hidden）→ 显示截断容器的全文', async ({
    page,
  }) => {
    await hoverProbe(
      page,
      '<div data-probe style="width:90px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis">二维码内容很长很长很长很长很长很长很长</div>',
    );
    await expect(page.locator(tipLoc)).toBeVisible();
    await expect(page.locator(tipLoc)).toHaveText(
      '二维码内容很长很长很长很长很长很长很长',
    );
  });

  test('overflow:auto（用户能自己滚）不提示；未截断也无声明不提示', async ({ page }) => {
    await hoverProbe(
      page,
      '<div data-probe style="width:60px;overflow-x:auto;white-space:nowrap">不弹不弹不弹不弹不弹不弹不弹不弹</div>',
    );
    await page.waitForTimeout(450);
    await expect(page.locator(tipLoc), '可滚动容器不提示').toBeHidden();
    await hoverProbe(page, '<div data-probe style="width:120px">短文本</div>');
    await page.waitForTimeout(450);
    await expect(page.locator(tipLoc), '未截断且无声明不提示').toBeHidden();
  });

  test('截断优先于显式 data-tip：截断容器内层声明只显示「对应的值」', async ({ page }) => {
    await hoverProbe(
      page,
      '<div style="width:80px;overflow:hidden;white-space:nowrap"><span data-probe data-tip="内层声明">被截断的被截断的被截断的被截断的</span></div>',
      // span 的几何中心（x≈112）在被裁区之外——真实指针必须落在可见的 80px 内，
      // 否则命中测试落在裁剪容器之外（页面上什么都没有）。
      { position: { x: 30, y: 8 } },
    );
    await expect(page.locator(tipLoc)).toBeVisible();
    await expect(page.locator(tipLoc), '截断容器的全文压过内层 data-tip').toHaveText(
      '被截断的被截断的被截断的被截断的',
    );
  });

  test('data-tip-always="1" 最高优先：未截断也显示声明值', async ({ page }) => {
    await hoverProbe(
      page,
      '<div data-probe data-tip="声明的真值" data-tip-always="1" style="width:200px">可见文本</div>',
    );
    await expect(page.locator(tipLoc)).toBeVisible();
    await expect(page.locator(tipLoc)).toHaveText('声明的真值');
  });

  test('不渲染 HTML：声明值里的标记按纯文本显示', async ({ page }) => {
    await hoverProbe(
      page,
      '<div data-probe data-tip="<b>加粗</b><img src=x onerror=window.__qingTipXss=1>" style="width:140px;height:24px"></div>',
    );
    await expect(page.locator(tipLoc)).toBeVisible();
    const shape = await page.evaluate(() => {
      const t = document.querySelector('[data-testid="hover-tip"]')!;
      return {
        text: t.textContent,
        elements: t.querySelectorAll('b,img').length,
        xss: (window as unknown as { __qingTipXss?: boolean }).__qingTipXss,
      };
    });
    expect(shape.text, '标记按字面文本显示').toBe('<b>加粗</b><img src=x onerror=window.__qingTipXss=1>');
    expect(shape.elements, '不产生任何元素节点').toBe(0);
    expect(shape.xss, 'onerror 不得执行').toBeUndefined();
  });

  test('层级高于全部弹窗（z-index = --z-max，压过弹窗级浮层）', async ({ page }) => {
    await page.evaluate(() => {
      const pop = document.createElement('div');
      pop.id = 'qing-pop-probe';
      // 弹窗级 z（比照 QSEL：calc(--z-modal-top + 10) = 10060 < 提示 99999）
      pop.style.zIndex = 'calc(var(--z-modal-top) + 10)';
      pop.style.position = 'fixed';
      pop.style.left = '400px';
      pop.style.top = '200px';
      pop.style.width = '200px';
      pop.style.height = '120px';
      pop.style.background = 'var(--bg2)';
      pop.innerHTML = '<div data-probe data-tip="弹层里的提示" style="width:100%">trigger</div>';
      document.body.appendChild(pop);
    });
    await page.locator('#qing-pop-probe [data-probe]').hover();
    await expect(page.locator(tipLoc)).toBeVisible();
    const zTip = await page.evaluate(() =>
      getComputedStyle(document.querySelector('[data-testid="hover-tip"]')!).zIndex,
    );
    const zPop = await page.evaluate(() => getComputedStyle(document.getElementById('qing-pop-probe')!).zIndex);
    expect(Number(zTip), '提示 z 高于弹窗 z（99999 > 10060）').toBeGreaterThan(Number(zPop));
  });

  test('URL 按分隔符断开插 <wbr>（换行点），仍为纯文本', async ({ page }) => {
    await hoverProbe(
      page,
      '<div data-probe data-tip="see https://example.com/a/b?x=1&y=2#frag" style="width:140px;height:24px"></div>',
    );
    await expect(page.locator(tipLoc)).toBeVisible();
    const shape = await page.evaluate(() => {
      const t = document.querySelector('[data-testid="hover-tip"]')!;
      return { text: t.textContent, wbr: t.querySelectorAll('wbr').length };
    });
    expect(shape.text).toBe('see https://example.com/a/b?x=1&y=2#frag');
    expect(shape.wbr!, 'URL 分隔符处有软换行点').toBeGreaterThan(0);
  });
});

test.describe('悬停提示 · 动效令牌（--m-micro / --ease-enter；减弱档无过渡）', () => {
  test('完整档：过渡 = --m-micro(--ease-enter)；减弱档（body.motion-reduced）：无过渡、无位移', async ({
    page,
  }) => {
    await installFakeShell(page, { preset: 'windows' });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.getByTestId('win-min').hover();
    await expect(page.locator(tipLoc)).toBeVisible();
    const full = await page.evaluate(() => {
      const cs = getComputedStyle(document.querySelector('[data-testid="hover-tip"]')!);
      // transitionDuration 是逗号列表（opacity 与 transform 各一段），取第一段比对
      return { transition: cs.transitionDuration.split(',')[0].trim(), ease: cs.transitionTimingFunction };
    });
    const mMicro = await page.evaluate(
      () => getComputedStyle(document.body).getPropertyValue('--m-micro').trim(),
    );
    expect(
      tokenValuesEqual(full.transition, mMicro),
      `过渡时长 = --m-micro（${full.transition} vs ${mMicro}）`,
    ).toBe(true);
    // 切减弱档（档位只改 --m-* 令牌与 motion-reduced 类；测试侧直落类，档位归档归 #29）
    await page.evaluate(() => {
      document.body.classList.remove('motion-eco');
      document.body.classList.add('motion-reduced');
    });
    const reduced = await page.evaluate(() => {
      const cs = getComputedStyle(document.querySelector('[data-testid="hover-tip"]')!);
      return { transition: cs.transitionDuration, transform: cs.transform };
    });
    expect(reduced.transition, '减弱档过渡时长 0s').toBe('0s');
    expect(reduced.transform, '减弱档无位移（transform:none）').toBe('none');
    expect(errs).toEqual([]);
  });
});
