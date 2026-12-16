// 设计令牌一致性（工单 #26 验收）：同主题（深/浅）× 同强调色（默认/自定义）×
// 同动效档位（跟随系统/完整/节能/减弱）下，新旧页面**全部**令牌的 computed style
// 逐一相等。变量名集合由 helpers/tokens.ts 从两侧真源样式文本推导（深/浅、代码配色、
// 动效档位改写全在内），不是手写清单。
//
// 机制：两个内核是独立实例（self 模式自举），同一外观经各自的公开接口落到两侧——
// 内核主题走各自的 POST /api/theme；强调色 / 动效档位 / 代码配色是纯前端 localStorage
// 偏好（qing.accent / qing.motion / qing.codetheme），写进两侧页面后重载，
// 各自启动序列（先本地后内核校正）会把它们落到 body 类 / 属性 / 内联样式上。
// 「跟随系统」档用 emulateMedia(reducedMotion: 'reduce') 驱动，两侧同判据。
import { test, expect, type APIRequestContext, type Browser, type Page } from '@playwright/test';
import { newUiApiBase, legacyApiBase, kernelMode } from '../helpers/uisrv';
import { collectTokenNames, readTokens, readAppearance, tokenValuesEqual, canonTokenValue } from '../helpers/tokens';

const THEMES = ['dark', 'light'] as const;
const ACCENTS = [
  ['默认', '#fcb334'],
  ['自定义 #7cc4ff', '#7cc4ff'],
] as const;
const MOTIONS = ['system', 'full', 'eco', 'reduced'] as const;

let tokenNames: Promise<string[]> | null = null;

/** 变量名并集（懒加载一次；external 单实例时两基址同址，来源仍完整） */
function tokenNamesOnce(request: APIRequestContext): Promise<string[]> {
  tokenNames ??= collectTokenNames(request, legacyApiBase(), newUiApiBase());
  return tokenNames;
}

/**
 * 把一侧页面开到 /qr 并注入偏好，重载走完整启动序列后返回。
 * motion='system' 时用 reducedMotion:'reduce'（跟随系统 ⇒ 生效档 = 减弱），
 * 其余档位显式写 qing.motion。
 */
async function openWithPrefs(
  browser: Browser,
  base: string,
  theme: string,
  accent: string,
  motion: (typeof MOTIONS)[number],
): Promise<Page> {
  const page = await browser.newPage({
    reducedMotion: motion === 'system' ? 'reduce' : 'no-preference',
  });
  await page.goto(base + '/qr', { waitUntil: 'load' });
  const prefs: [string, string, string] = [theme, accent, motion];
  await page.evaluate(([t, a, m]) => {
    localStorage.setItem('qing.theme', t);
    localStorage.setItem('qing.accent', a);
    localStorage.setItem('qing.motion', m);
    localStorage.setItem('qing.codetheme', 'Atom One');
  }, prefs);
  await page.reload({ waitUntil: 'load' });
  await page.waitForFunction(() => !document.body.classList.contains('booting'), undefined, {
    timeout: 20_000,
  });
  return page;
}

for (const theme of THEMES) {
  for (const [accentLabel, accent] of ACCENTS) {
    for (const motion of MOTIONS) {
      test(`令牌逐一相等：${theme} × ${accentLabel} × 动效${motion}`, async ({ request, browser }) => {
        test.skip(kernelMode() !== 'self', 'external 单实例没有独立旧前端页面可对比');
        test.setTimeout(60_000);
        const newBase = newUiApiBase();
        const oldBase = legacyApiBase();

        // 内核是主题唯一真源：两个实例各自 POST 同一模式（前端启动还会 GET 校正）
        for (const base of [newBase, oldBase]) {
          const res = await request.post(base + '/api/theme', { data: { mode: theme } });
          expect(res.ok(), `POST ${base}/api/theme → ${res.status()}`).toBeTruthy();
        }

        const newPage = await openWithPrefs(browser, newBase, theme, accent, motion);
        const oldPage = await openWithPrefs(browser, oldBase, theme, accent, motion);

        // 先确认两侧真的进入了同一外观（防止「比较的是两个没对齐的状态」）
        const na = await readAppearance(newPage);
        const oa = await readAppearance(oldPage);
        expect(na.light, '明暗一致（body.light）').toBe(oa.light);
        expect(na.light, '浅色时 body.light 应为真').toBe(theme === 'light');
        expect(na.motionEco, '动效档一致（motion-eco）').toBe(oa.motionEco);
        expect(na.motionReduced, '动效档一致（motion-reduced）').toBe(oa.motionReduced);
        expect(na.dataMotion, '动效档标记一致（data-motion）').toBe(oa.dataMotion);
        expect(na.dataMotion, 'data-motion 应等于所选档位').toBe(motion);
        expect(na.codeTheme, '代码配色一致（data-codetheme）').toBe(oa.codeTheme);
        expect(na.codeTheme, '代码配色默认 Atom One').toBe('atom-one');

        // 逐名对比 computed value（语义等值：数字/单位/空白序列化差异不算；mismatch 一次列全）
        const names = await tokenNamesOnce(request);
        expect(names.length, '令牌名数量应非零').toBeGreaterThan(100);
        const newTokens = await readTokens(newPage, names);
        const oldTokens = await readTokens(oldPage, names);

        // 防空转：钉住本次组合确实落到了两侧（比较的不是两个没生效的默认态）
        const bg = canonTokenValue(newTokens['--bg']);
        expect(bg, '主题应落到 --bg').toBe(theme === 'light' ? '#ffffff' : '#2b2b2b');
        expect(canonTokenValue(newTokens['--accent']), '强调色应落到 --accent').toBe(accent);
        // canon 把 ms 统一到 s（minifier 会把 180ms 写成 .18s），所以期望值也用秒
        const mFast = parseFloat(canonTokenValue(newTokens['--m-fast']));
        const mFastByTier: Record<(typeof MOTIONS)[number], number> = {
          system: 0.07, // system 档用 reduce 驱动 ⇒ 生效档 = 减弱
          full: 0.18,
          eco: 0.115,
          reduced: 0.07,
        };
        expect(mFast, `动效档应落到 --m-fast（${motion} 档=115/180/70ms）`).toBe(mFastByTier[motion]);

        const mismatch = names.filter((n) => !tokenValuesEqual(newTokens[n], oldTokens[n]));
        if (mismatch.length > 0) {
          const detail = mismatch
            .map((n) => `  ${n}: 新='${newTokens[n]}' 旧='${oldTokens[n]}'`)
            .join('\n');
          throw new Error(
            `主题=${theme} 强调色=${accent} 动效=${motion}：${mismatch.length} 个令牌不一致\n${detail}`,
          );
        }
        await Promise.all([newPage.close(), oldPage.close()]);
      });
    }
  }
}
