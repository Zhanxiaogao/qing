// 新旧二维码输出 parity（4 档 × 4 种输入）：
// - ASCII / Latin-1 输入（短 ASCII、长 ASCII 500）：旧页 SVG == 新页 SVG == UTF-8 oracle，
//   模块矩阵逐字节完全一致；
// - 非 Latin-1 输入（中文、emoji 代理对）：经产品拍板修复为 UTF-8 字节编码（有意差异之三）。
//   旧前端被 spec 冻结不改（仍按库默认 charCodeAt & 0xff 有损截断）；新前端按 UTF-8 编码，
//   扫码可无损还原原始中文/emoji。本用例分别断言：旧页 == legacy oracle、新页 == utf8 oracle，
//   且新旧几何不同（证明 UTF-8 确实生效）。
//
// 机制：两内核是独立实例（self 模式自举），同一 browser context 开两页显式打
// 两个基址（tests/token-parity.spec.ts 同款模式）；external 模式两基址同址、无旧页
// 可言，整组跳过。旧页驱动用旧版特征测试同款现有选择器（只读旧前端）；新页一律
// data-testid。
import { test, expect, type Page } from '@playwright/test';
import { newUiApiBase, legacyApiBase, kernelMode } from '../helpers/uisrv';
import { createSvgOf, type QrEcc } from '../helpers/qroracle';

const CONTENTS: { name: string; text: string; nonLatin1: boolean }[] = [
  { name: '短 ASCII', text: 'https://example.com/qr-parity', nonLatin1: false },
  { name: '长 ASCII（500）', text: 'a'.repeat(500), nonLatin1: false },
  { name: '中文', text: '中文二维码一致性验证：容错级别与模块矩阵'.repeat(10), nonLatin1: true },
  { name: 'emoji（代理对）', text: '😀🎯📌'.repeat(60), nonLatin1: true },
];

const LEVELS: { value: QrEcc; label: string }[] = [
  { value: 'L', label: 'Low' },
  { value: 'M', label: 'Medium' },
  { value: 'Q', label: 'Quartile' },
  { value: 'H', label: 'High' },
];

/** 旧页：填输入 + 程序化切档（与用户操作同事件路径：input/change 事件驱动 qrPaint） */
async function setOld(page: Page, text: string, ecc: string): Promise<string> {
  await page.fill('#qwInput', text);
  await page.evaluate((e) => {
    const s = document.getElementById('qwEcc') as HTMLSelectElement;
    s.value = e;
    s.dispatchEvent(new Event('change', { bubbles: true }));
  }, ecc);
  await page.locator('#qwStage svg').waitFor({ state: 'visible' });
  return page.evaluate(
    () => (document.querySelector('#qwStage svg') as SVGElement).outerHTML,
  );
}

/** 新页：同上，断言目标走 data-testid */
async function setNew(page: Page, text: string, ecc: string): Promise<string> {
  await page.fill('[data-testid="qr-input"]', text);
  await page.evaluate((e) => {
    const s = document.querySelector('[data-testid="qr-ecc"]') as HTMLSelectElement;
    s.value = e;
    s.dispatchEvent(new Event('change', { bubbles: true }));
  }, ecc);
  await page.locator('[data-testid="qr-stage"] svg').waitFor({ state: 'visible' });
  return page.evaluate(
    () =>
      (document.querySelector('[data-testid="qr-stage"] svg') as SVGElement).outerHTML,
  );
}

/** 从 SVG（原始串或 DOM outerHTML 均可）提取「模块矩阵编码」：宽 + 黑模块 path 的 d。
    createSvgTag 的输出里只有 path d 编码模块几何（白底 rect / stroke / fill 为常量）；
    页面读回的是 DOM 序列化串（自闭合 <rect/> 会变成 <rect></rect>、双空格折叠），
    所以 parity 判据取几何属性而不是整个字符串。 */
function svgGeometry(svg: string): string {
  const d = svg.match(/ d="([^"]+)"/)?.[1] ?? svg.match(/ d='([^']+)'/)?.[1] ?? '';
  const w = svg.match(/width="([^"]+)"/)?.[1] ?? svg.match(/width='([^']+)'/)?.[1] ?? '';
  const vb = svg.match(/viewBox="([^"]+)"/)?.[1] ?? svg.match(/viewBox='([^']+)'/)?.[1] ?? '';
  return `${w}|${vb}|${d}`;
}

test.describe('新旧二维码输出 parity（4 档 × 4 种输入）', () => {
  test.skip(kernelMode() !== 'self', 'external 模式无双内核（token-parity 同款处理）');

  test('同一内容与级别：ASCII 新旧逐字节一致，非 Latin-1 新页按 UTF-8 正确编码', async ({ browser }) => {
    const context = await browser.newContext({ viewport: { width: 1280, height: 720 } });
    // 先开新页（新前端内核）再开旧页（旧前端内核）
    const newPage = await context.newPage();
    await newPage.goto(newUiApiBase() + '/qr', { waitUntil: 'load' });
    await newPage.waitForFunction(() => !document.body.classList.contains('booting'));
    const oldPage = await context.newPage();
    await oldPage.goto(legacyApiBase() + '/qr', { waitUntil: 'load' });
    await oldPage.waitForFunction(() => !document.body.classList.contains('booting'));

    for (const c of CONTENTS) {
      for (const l of LEVELS) {
        const oldSvg = await setOld(oldPage, c.text, l.value);
        const newSvg = await setNew(newPage, c.text, l.value);
        if (!c.nonLatin1) {
          // ASCII：新旧两页 DOM 序列化后的 SVG 逐字节相同
          expect(newSvg, `[${c.name} × ${l.label}] 新页 SVG 与旧页逐字节相同`).toBe(oldSvg);
          expect(
            svgGeometry(oldSvg),
            `[${c.name} × ${l.label}] 旧页模块矩阵 = oracle 同参计算`,
          ).toBe(svgGeometry(createSvgOf(c.text, l.value, 'utf8')));
          expect(
            svgGeometry(newSvg),
            `[${c.name} × ${l.label}] 新页模块矩阵 = oracle 同参计算`,
          ).toBe(svgGeometry(createSvgOf(c.text, l.value, 'utf8')));
        } else {
          // 非 Latin-1：旧页保持既有截断编码，新页修复为 UTF-8 无损编码
          expect(
            svgGeometry(oldSvg),
            `[${c.name} × ${l.label}] 旧页仍按既有截断编码（冻结不改）`,
          ).toBe(svgGeometry(createSvgOf(c.text, l.value, 'legacy')));
          expect(
            svgGeometry(newSvg),
            `[${c.name} × ${l.label}] 新页按 UTF-8 正确编码 = utf8 oracle`,
          ).toBe(svgGeometry(createSvgOf(c.text, l.value, 'utf8')));
          expect(
            svgGeometry(newSvg),
            `[${c.name} × ${l.label}] 新页 UTF-8 码图应区别于旧页有损截断码图`,
          ).not.toBe(svgGeometry(oldSvg));
        }
      }
    }
    await context.close();
  });
});
