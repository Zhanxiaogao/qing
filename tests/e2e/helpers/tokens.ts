// 设计令牌一致性助手（工单 #26）。
//
// 变量名集合从**两侧真源的样式文本**推导（不手写清单）：旧前端 = 旧内核原文件
// （tokens.css / codethemes.css / dialogs_extra.css 的 --m-* 档位改写），新前端 =
// 新入口 /qr 引用的样式分片。对比时逐名读 body 的 computed value（unregistered
// 自定义属性的 computed value 已完成 var() 代换，两侧同文本同结果）。
//
// 有意不在来源里的（具名排除，非遗漏）：
// - qmenu_tokens.css（--qm-* 菜单皮肤令牌）：随 QMENU/QSEL 原语迁移（工单 #28/#30），
//   本阶段新前端尚未移植，比了必挂且不该在 #26 挂；
// - scrollbars.css 的 --sb-fade-y/-x（@property 注册属性，非主题令牌，恒透明）。
import type { APIRequestContext, Page } from '@playwright/test';

/** 旧前端的令牌真源文件（经旧前端内核按原 URL 提供） */
const LEGACY_TOKEN_CSS = [
  '/web/css/tokens.css',
  '/web/css/codethemes.css',
  '/web/css/dialogs_extra.css',
];

/** 从一段 CSS 文本里收集自定义属性名（声明处 `--x:`，不含 var() 引用处） */
function tokenNamesIn(cssText: string): string[] {
  return [...cssText.matchAll(/--[A-Za-z][A-Za-z0-9-]*(?=\s*:)/g)].map((m) => m[0]);
}

/**
 * 收集「新旧两侧令牌名的并集」。
 * request 是 Playwright 的 APIRequestContext（无 CORS 限制），oldBase/newBase 分别指向
 * 旧/新前端内核——两个内核是独立实例，各自的样式文件只从各自的地址取。
 */
export async function collectTokenNames(
  request: APIRequestContext,
  oldBase: string,
  newBase: string,
): Promise<string[]> {
  const names = new Set<string>();
  for (const p of LEGACY_TOKEN_CSS) {
    const res = await request.get(oldBase + p);
    if (!res.ok()) throw new Error(`读取旧前端令牌源失败 ${p} → ${res.status()}`);
    for (const n of tokenNamesIn(await res.text())) names.add(n);
  }
  // 新前端：入口 HTML 引用的全部样式分片
  const res = await request.get(newBase + '/qr');
  if (!res.ok()) throw new Error(`读取新入口 /qr 失败 → ${res.status()}`);
  const links = [...(await res.text()).matchAll(/<link[^>]*rel="stylesheet"[^>]*href="([^"]+)"/g)].map(
    (m) => m[1],
  );
  if (links.length === 0) throw new Error('新入口 /qr 没有引用任何样式分片——产物不是新前端？');
  for (const href of links) {
    const r2 = await request.get(href.startsWith('http') ? href : newBase + href);
    if (!r2.ok()) throw new Error(`读取新前端样式分片失败 ${href} → ${r2.status()}`);
    for (const n of tokenNamesIn(await r2.text())) names.add(n);
  }
  return [...names].sort();
}

/** 读一个页面上 body 的全部自定义属性 computed value（trim 后的字符串） */
export function readTokens(page: Page, names: string[]): Promise<Record<string, string>> {
  return page.evaluate((ns) => {
    const cs = getComputedStyle(document.body);
    const out: Record<string, string> = {};
    for (const n of ns) out[n] = cs.getPropertyValue(n).trim();
    return out;
  }, names);
}

/**
 * 值语义规范化：新前端的样式经 Vite 压缩，数字序列化会与手写源不同
 * （`230ms`→`.23s`、`rgba(255,255,255,.80)`→`rgba(255,255,255,.8)`、
 * `cubic-bezier(0.22, 1, …)`→`cubic-bezier(.22, 1, …)`）。这些是**同一计算值**，
 * 不算不一致。规则：数字按数值比较、ms 统一到 s、空白与逗号后空格忽略、大小写忽略；
 * `#` 开头的十六进制色值整体保护（不逐段解析数字）。
 */
export function canonTokenValue(v: string): string {
  let out = v
    .replace(/#[0-9a-fA-F]{3,8}\b/g, (m) => m.toUpperCase()) // 色值统一大写并加标记保护数字
    .replace(/\s+/g, '')
    .replace(/,(\S)/g, ',$1') // 逗号后不留空格
    .replace(/(-?[0-9]*\.?[0-9]+)(ms|s|px|deg|%)?/g, (m, num: string, unit?: string) => {
      const n = parseFloat(num);
      if (unit === 'ms') return `${n / 1000}s`;
      return `${n}${unit ?? ''}`;
    });
  // 恢复色值标记：统一小写等价即可（hex 大小写不敏感）
  out = out.replace(/#[0-9A-F]{3,8}\b/g, (m) => m.toLowerCase());
  return out;
}

/** 语义等值比较：canon 后相等即视为同一计算值 */
export function tokenValuesEqual(a: string, b: string): boolean {
  if (a === b) return true;
  return canonTokenValue(a) === canonTokenValue(b);
}

export interface TokenPageState {
  light: boolean;
  motionEco: boolean;
  motionReduced: boolean;
  dataMotion: string;
  codeTheme: string;
}

/** 读页面外观状态（一致性 spec 用它先确认两侧真的进入了同一外观，再逐名比令牌） */
export function readAppearance(page: Page): Promise<TokenPageState> {
  return page.evaluate(() => ({
    light: document.body.classList.contains('light'),
    motionEco: document.body.classList.contains('motion-eco'),
    motionReduced: document.body.classList.contains('motion-reduced'),
    dataMotion: document.body.dataset.motion ?? '',
    codeTheme: document.body.getAttribute('data-codetheme') ?? '',
  }));
}
