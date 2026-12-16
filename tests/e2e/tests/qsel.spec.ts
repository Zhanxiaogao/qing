// 下拉单选原语 QSEL（工单 #30）：lib/ui/Qsel.svelte——原生 <select> 承载值、选项、
// 禁用态与 change 事件；触发器 + 自绘浮层；外观与开合动效按旧实现搬移
// （web/js/qsel.js + web/css/qsel.css + qmenu_tokens.css 的 --qm-* 令牌）。
//
// 动效断言口径（工单 #28 递延到本工单的行为，经二维码窗口这个首个真实调用方驱动）：
// - 打开播 qmIn（--m-fast × --ease-enter × both）；
// - 关闭 = 业务态立即生效（.on 摘除）+ .qm-leaving 播 qmMenuOut（--m-exit-menu ×
//   --ease-exit × forwards），退场期间 pointer-events:none；
// - 中途重开打断退场（qmCancelLeave）；
// - body.booting 期间不播（boot.css 硬抑制 + qmStartLeave 早退）；
// - 减弱档（body.motion-reduced）只剩 qmFadeIn / qmFadeOut × linear（令牌 --m-* 变短，
//   不换第二套关键帧之外的绑定）。
//
// 断言全部走 data-testid（spec #18「什么叫好测试」）；动效名/时长读 computed style
// 与 body 令牌比对（时长断言把令牌值与 animation-duration 换算成 ms 后比，规避
// minifier 的 ms/s 序列化差异）。
import { test, expect, type Page } from '@playwright/test';
import { gotoBooted, pageErrors } from '../helpers/uisrv';

const BTN = '[data-testid="qsel-btn"]';
const POP = '[data-testid="qsel-pop"]';
const ITEM = '[data-testid="qsel-item"]';
const SELECT = '[data-testid="qr-ecc"]';

/** ms 文本（'180ms' / '.18s' / '0.18s'）→ 毫秒数 */
function toMs(v: string): number {
  const n = parseFloat(v);
  if (!isFinite(n)) return NaN;
  return v.trim().endsWith('ms') ? n : n * 1000;
}

/** 缓动函数文本规范化：Vite minifier 会把 0.22 缩写成 .22（computed style 不缩） */
function canonEase(v: string): string {
  return v.replace(/\s+/g, '').replace(/0\./g, '.');
}

async function tokenMs(page: Page, name: string): Promise<number> {
  return page.evaluate(
    (n) => {
      const raw = getComputedStyle(document.body).getPropertyValue(n).trim();
      const f = parseFloat(raw);
      if (!isFinite(f)) return NaN;
      return raw.endsWith('ms') ? f : f * 1000;
    },
    name,
  );
}

test.describe('QSEL 下拉原语（/qr 容错级别）', () => {
  test('QSEL-01 点击触发器开合：浮层出现、四档选项、点外关闭、aria 同步', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const btn = page.locator(BTN);
    const pop = page.locator(POP);
    await expect(btn, '触发器标签显示当前值 Medium').toHaveText(/Medium/);
    await expect(pop).toBeHidden();
    await btn.click();
    await expect(pop, '点击触发器打开浮层').toBeVisible();
    await expect(btn).toHaveAttribute('aria-expanded', 'true');
    await expect(pop).toHaveAttribute('role', 'listbox');
    await expect(btn).toHaveAttribute('role', 'combobox');
    await expect(btn).toHaveAttribute('aria-haspopup', 'listbox');
    await expect(
      page.locator(ITEM),
      '四档选项 L/M/Q/H（Low/Medium/Quartile/High；选中行带 ✓ 勾位，旧 qsel-item 同款）',
    ).toHaveText(['Low', '✓Medium', 'Quartile', 'High']);
    await expect(page.locator(`${ITEM}.sel`), '当前选中行 = Medium').toHaveText(/Medium/);
    // 点外部关闭（业务态立即生效）
    await page.locator('[data-testid="qr-root"]').click({ position: { x: 5, y: 5 } });
    await expect(pop, '点击浮层与触发器之外应关闭').toBeHidden();
    await expect(btn).toHaveAttribute('aria-expanded', 'false');
    expect(pageErrors(page)).toEqual([]);
  });

  test('QSEL-02 点击选项提交：原生 select 值更新并派发 change，浮层关闭、焦点还原触发器', async ({
    page,
  }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator(BTN).click();
    await expect(page.locator(POP)).toBeVisible();
    // 用测试自身挂的原生 change 监听钉住「change 事件由原生 select 派发」（原语契约）
    await page.evaluate(
      (selSel) => {
        const w = window as unknown as { __qsChanges: string[] };
        w.__qsChanges = [];
        document.querySelector(selSel)?.addEventListener('change', () => {
          w.__qsChanges.push((document.querySelector(selSel) as HTMLSelectElement).value);
        });
      },
      SELECT,
    );
    await page.locator(ITEM, { hasText: 'High' }).click();
    await expect(page.locator(POP), '提交后浮层关闭').toBeHidden();
    await expect(page.locator(SELECT), '原生 select 值 = H').toHaveValue('H');
    await expect(page.locator(BTN), '触发器标签 = High').toHaveText(/High/);
    const changes = await page.evaluate(() => (window as unknown as { __qsChanges: string[] }).__qsChanges);
    expect(changes, '原生 select 派发了 change 且值就是新值').toEqual(['H']);
    // 焦点还原到触发器（旧 qsCommit 的 btn.focus()）
    const focused = await page.evaluate(
      () => document.activeElement?.getAttribute('data-testid'),
    );
    expect(focused, '提交后焦点还原到触发器').toBe('qsel-btn');
    expect(pageErrors(page)).toEqual([]);
  });

  test('QSEL-03 键盘：ArrowDown 打开并移动高亮，Enter 提交高亮行', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    const btn = page.locator(BTN);
    await btn.focus();
    await page.keyboard.press('ArrowDown');
    await expect(page.locator(POP), 'ArrowDown 未开则开').toBeVisible();
    await expect(page.locator(`${ITEM}.hi`), '高亮从当前选中行（Medium）起').toHaveText(/Medium/);
    await page.keyboard.press('ArrowDown');
    await expect(page.locator(`${ITEM}.hi`), 'ArrowDown 移到下一可用行').toHaveText(/Quartile/);
    await page.keyboard.press('ArrowUp');
    await expect(page.locator(`${ITEM}.hi`), 'ArrowUp 移回上一行').toHaveText(/Medium/);
    await page.keyboard.press('Enter');
    await expect(page.locator(POP), 'Enter 提交并关闭').toBeHidden();
    await expect(page.locator(BTN)).toHaveText(/Medium/);
    await expect(page.locator(SELECT)).toHaveValue('M');
    expect(pageErrors(page)).toEqual([]);
  });

  test('QSEL-04 Esc：开着才关浮层、不提交（高亮移过的行不生效）', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator(BTN).click();
    await expect(page.locator(POP)).toBeVisible();
    await page.keyboard.press('ArrowDown'); // 高亮移到 Quartile（未提交）
    await page.keyboard.press('Escape');
    await expect(page.locator(POP), 'Esc 关闭浮层').toBeHidden();
    await expect(page.locator(SELECT), 'Esc 不提交：值仍 M').toHaveValue('M');
    await expect(page.locator(BTN), '触发器标签仍 Medium').toHaveText(/Medium/);
    expect(page.isClosed(), '页面存活（Esc 不关窗）').toBe(false);
    expect(pageErrors(page)).toEqual([]);
  });

  test('QSEL-05 开场动效：qmIn × --m-fast × --ease-enter × both', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator(BTN).click();
    await expect(page.locator(POP)).toBeVisible();
    const anim = await page.evaluate(() => {
      const cs = getComputedStyle(document.querySelector('[data-testid="qsel-pop"]')!);
      return {
        name: cs.animationName,
        dur: cs.animationDuration,
        timing: cs.animationTimingFunction,
        fill: cs.animationFillMode,
      };
    });
    expect(anim.name, '入场关键帧 = qmIn').toBe('qmIn');
    expect(toMs(anim.dur), '时长 = --m-fast 令牌').toBe(await tokenMs(page, '--m-fast'));
    expect(canonEase(anim.timing), '缓动 = --ease-enter 令牌').toBe(
      canonEase(
        await page.evaluate(() =>
          getComputedStyle(document.body).getPropertyValue('--ease-enter').trim(),
        ),
      ),
    );
    expect(anim.fill, '填充 = both').toBe('both');
    expect(pageErrors(page)).toEqual([]);
  });

  test('QSEL-06 关闭退场：业务态先生效，.qm-leaving × qmMenuOut × pointer-events:none，退场完隐藏', async ({
    page,
  }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator(BTN).click();
    await expect(page.locator(POP)).toBeVisible();
    // 同一 evaluate 内点触发器并立刻采样：退场只有 --m-exit-menu（120ms），
    // 跨调用采样会错过瞬时态。click() 走元素的真实 click 事件路径。
    const leaving = await page.evaluate(() => {
      const btn = document.querySelector('[data-testid="qsel-btn"]') as HTMLButtonElement;
      const pop = document.querySelector('[data-testid="qsel-pop"]') as HTMLElement;
      btn.click();
      const cs = getComputedStyle(pop);
      return {
        on: pop.classList.contains('on'),
        leaving: pop.classList.contains('qm-leaving'),
        pe: cs.pointerEvents,
        display: cs.display,
        name: cs.animationName,
        dur: cs.animationDuration,
        timing: cs.animationTimingFunction,
        fill: cs.animationFillMode,
      };
    });
    expect(leaving.on, '业务态第 0ms 生效：.on 已摘除').toBe(false);
    expect(leaving.leaving, '视觉退场挂 .qm-leaving').toBe(true);
    expect(leaving.pe, '退场期间不拦截点击：pointer-events none').toBe('none');
    expect(leaving.display, '退场期间仍占位显示').toBe('block');
    expect(leaving.name, '退场关键帧 = qmMenuOut').toBe('qmMenuOut');
    expect(toMs(leaving.dur), '退场时长 = --m-exit-menu 令牌').toBe(
      await tokenMs(page, '--m-exit-menu'),
    );
    expect(leaving.fill, '退场填充 = forwards').toBe('forwards');
    expect(canonEase(leaving.timing), '退场缓动 = --ease-exit').toBe(
      canonEase(
        await page.evaluate(() =>
          getComputedStyle(document.body).getPropertyValue('--ease-exit').trim(),
        ),
      ),
    );
    // 动画完（ms+45 兜底内）摘类隐藏
    await expect(page.locator(POP), '退场完隐藏').toBeHidden({ timeout: 2_000 });
    const after = await page.evaluate(() => {
      const pop = document.querySelector('[data-testid="qsel-pop"]') as HTMLElement;
      return { leaving: pop.classList.contains('qm-leaving'), display: getComputedStyle(pop).display };
    });
    expect(after.leaving, '.qm-leaving 已摘除').toBe(false);
    expect(after.display, 'display 回 none').toBe('none');
    expect(pageErrors(page)).toEqual([]);
  });

  test('QSEL-07 退场中途重开打断：.qm-leaving 被摘除、浮层重新打开', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator(BTN).click();
    await expect(page.locator(POP)).toBeVisible();
    // 关 → 立刻（退场进行中）重开 → 退场被打断
    const state = await page.evaluate(() => {
      const btn = document.querySelector('[data-testid="qsel-btn"]') as HTMLButtonElement;
      const pop = document.querySelector('[data-testid="qsel-pop"]') as HTMLElement;
      btn.click(); // 关：进入退场
      const mid = pop.classList.contains('qm-leaving');
      btn.click(); // 重开：应打断退场
      const cs = getComputedStyle(pop);
      return {
        mid,
        leaving: pop.classList.contains('qm-leaving'),
        on: pop.classList.contains('on'),
        name: cs.animationName,
      };
    });
    expect(state.mid, '前置：关闭确实进入了退场').toBe(true);
    expect(state.leaving, '重开打断：.qm-leaving 已摘除').toBe(false);
    expect(state.on, '浮层重新打开').toBe(true);
    expect(state.name, '入场动画重新接管').toBe('qmIn');
    await expect(page.locator(POP)).toBeVisible();
    expect(pageErrors(page)).toEqual([]);
  });

  test('QSEL-08 body.booting 期间不播动效：关闭立即生效、不挂 .qm-leaving', async ({ page }) => {
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    await page.locator(BTN).click();
    await expect(page.locator(POP)).toBeVisible();
    const state = await page.evaluate(() => {
      document.body.classList.add('booting');
      const btn = document.querySelector('[data-testid="qsel-btn"]') as HTMLButtonElement;
      const pop = document.querySelector('[data-testid="qsel-pop"]') as HTMLElement;
      btn.click();
      const r = {
        leaving: pop.classList.contains('qm-leaving'),
        on: pop.classList.contains('on'),
        display: getComputedStyle(pop).display,
      };
      document.body.classList.remove('booting');
      return r;
    });
    expect(state.on, '业务态照常生效（.on 摘除）').toBe(false);
    expect(state.leaving, 'booting 期间不播退场：无 .qm-leaving').toBe(false);
    expect(state.display, 'booting 期间关闭 = 立即隐藏').toBe('none');
    expect(pageErrors(page)).toEqual([]);
  });

  test('QSEL-09 减弱档：只剩线性淡入淡出（qmFadeIn / qmFadeOut × linear，令牌变短不换关键帧）', async ({
    page,
  }) => {
    // qing.motion=reduced 预置 → 入口内联脚本首帧前挂 body.motion-reduced（旧前端同款）
    await page.context().addInitScript(() => {
      localStorage.setItem('qing.motion', 'reduced');
    });
    const errs = await gotoBooted(page, '/qr');
    expect(errs).toEqual([]);
    expect(
      await page.evaluate(() => document.body.classList.contains('motion-reduced')),
      '前置：减弱档类已挂',
    ).toBe(true);
    await page.locator(BTN).click();
    await expect(page.locator(POP)).toBeVisible();
    const enter = await page.evaluate(() => {
      const cs = getComputedStyle(document.querySelector('[data-testid="qsel-pop"]')!);
      return { name: cs.animationName, timing: cs.animationTimingFunction };
    });
    expect(enter.name, '减弱档入场 = qmFadeIn（线性淡入）').toBe('qmFadeIn');
    expect(enter.timing, '入场时序 = linear').toBe('linear');
    // 关闭退场：同一 evaluate 内点并采样（退场只有 --m-exit-menu=60ms）
    const leave = await page.evaluate(() => {
      const btn = document.querySelector('[data-testid="qsel-btn"]') as HTMLButtonElement;
      const pop = document.querySelector('[data-testid="qsel-pop"]') as HTMLElement;
      btn.click();
      const cs = getComputedStyle(pop);
      return { name: cs.animationName, timing: cs.animationTimingFunction, pe: cs.pointerEvents };
    });
    expect(leave.name, '减弱档退场 = qmFadeOut（线性淡出，无位移/缩放）').toBe('qmFadeOut');
    expect(leave.timing, '退场时序 = linear').toBe('linear');
    expect(leave.pe, '退场期间照旧 pointer-events:none').toBe('none');
    expect(pageErrors(page)).toEqual([]);
  });
});
