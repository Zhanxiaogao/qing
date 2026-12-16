// ============================================================
// 工单 #34：Phase 0 二维码窗口试点数据 A/B 测量。
//
// 使用同一个构建（global-setup 先建前端再编内核，并启动同构双内核：
// 新前端内核 QING_NEW_UI=all vs 旧前端内核 QING_NEW_UI=0），测量两项指标：
//   1. 首屏体积：新 /qr 与旧 /qr（childlibs.go 生效态）的首屏 JS + CSS（原始与 gzip level 9），
//      同时核验 qrcode-generator 懒加载分片不在新 /qr 首屏资源清单内；
//   2. 首屏消隐耗时：chromium 与 webkit 下各自 3 对交错（old-1, new-1, old-2, new-2,
//      old-3, new-3），每次全新 browser.newContext()，通过相同 addInitScript 的
//      MutationObserver 以 performance.now() 测量 navigationStart → #bootMask.hide，
//      同时采集 /api/boot-mark 载荷与 <sandbox>/config/startup.log。
//
// 仅对测量前置/结构正确性做断言，不对性能指标阈值做脆断言；所有原始数据、中位数与
// 将体积与渲染耗时对比百分比输出到控制台，便于性能回归评估。
// ============================================================
import { test, expect, type APIRequestContext, type Browser } from '@playwright/test';
import * as fs from 'node:fs';
import * as path from 'node:path';
import * as zlib from 'node:zlib';
import { legacyApiBase, newUiApiBase, serverState, skipIfExternal } from '../helpers/uisrv';

interface AssetMetric {
  url: string;
  kind: 'js' | 'css';
  rawBytes: number;
  gzipBytes: number;
}

interface BundleSummary {
  htmlRawBytes: number;
  htmlGzipBytes: number;
  jsRawBytes: number;
  jsGzipBytes: number;
  cssRawBytes: number;
  cssGzipBytes: number;
  totalRawBytes: number;
  totalGzipBytes: number;
  assets: AssetMetric[];
}

interface BootMarkPayload {
  tag?: string;
  marks?: Record<string, number>;
}

interface TimingSample {
  pair: number;
  side: 'old' | 'new';
  maskHiddenMs: number;
  domContentLoadedMs: number | null;
  loadEndMs: number | null;
  bootMarks: BootMarkPayload[];
}

function gzip9(buf: Buffer): number {
  return zlib.gzipSync(buf, { level: 9 }).length;
}

function toKB(bytes: number): string {
  return (bytes / 1024).toFixed(2);
}

function median(values: number[]): number {
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 === 1 ? sorted[mid] : (sorted[mid - 1] + sorted[mid]) / 2;
}

/**
 * 从服务端返回的 /qr HTML 中按标签提取首屏静态 JS 与 CSS URL：
 * - <script ... src="...">
 * - <link ... rel="stylesheet|modulepreload" ... href="...">
 * 字体（rel="preload" as="font"）与图标（favicon）不计入 JS + CSS 体积。
 */
function extractFirstScreenAssets(html: string): { url: string; kind: 'js' | 'css' }[] {
  const seen = new Set<string>();
  const out: { url: string; kind: 'js' | 'css' }[] = [];

  const scriptRe = /<script\b[^>]*\bsrc="([^"]+)"[^>]*>/gi;
  for (const m of html.matchAll(scriptRe)) {
    const url = m[1];
    if (!seen.has(url)) {
      seen.add(url);
      out.push({ url, kind: 'js' });
    }
  }

  const linkRe = /<link\b[^>]*>/gi;
  for (const m of html.matchAll(linkRe)) {
    const tag = m[0];
    const relMatch = /\brel="([^"]+)"/i.exec(tag);
    const hrefMatch = /\bhref="([^"]+)"/i.exec(tag);
    if (!relMatch || !hrefMatch) continue;
    const rel = relMatch[1].toLowerCase();
    const url = hrefMatch[1];
    if (rel !== 'stylesheet' && rel !== 'modulepreload') continue;
    if (!seen.has(url)) {
      seen.add(url);
      out.push({ url, kind: rel === 'stylesheet' ? 'css' : 'js' });
    }
  }
  return out;
}

async function measureFirstScreenBundle(
  request: APIRequestContext,
  base: string,
): Promise<BundleSummary> {
  const htmlRes = await request.get(`${base}/qr`);
  expect(htmlRes.ok(), `GET ${base}/qr → ${htmlRes.status()}`).toBe(true);
  const htmlBuf = await htmlRes.body();
  const htmlText = htmlBuf.toString('utf8');

  const refs = extractFirstScreenAssets(htmlText);
  const assets: AssetMetric[] = [];
  let jsRawBytes = 0;
  let jsGzipBytes = 0;
  let cssRawBytes = 0;
  let cssGzipBytes = 0;

  for (const ref of refs) {
    const res = await request.get(`${base}${ref.url}`);
    expect(res.ok(), `GET ${base}${ref.url} → ${res.status()}`).toBe(true);
    const buf = await res.body();
    const rawBytes = buf.length;
    const gzipBytes = gzip9(buf);
    assets.push({ url: ref.url, kind: ref.kind, rawBytes, gzipBytes });
    if (ref.kind === 'js') {
      jsRawBytes += rawBytes;
      jsGzipBytes += gzipBytes;
    } else {
      cssRawBytes += rawBytes;
      cssGzipBytes += gzipBytes;
    }
  }

  return {
    htmlRawBytes: htmlBuf.length,
    htmlGzipBytes: gzip9(htmlBuf),
    jsRawBytes,
    jsGzipBytes,
    cssRawBytes,
    cssGzipBytes,
    totalRawBytes: jsRawBytes + cssRawBytes,
    totalGzipBytes: jsGzipBytes + cssGzipBytes,
    assets,
  };
}

async function measureSingleLoad(
  browser: Browser,
  base: string,
  side: 'old' | 'new',
  pair: number,
): Promise<TimingSample> {
  const context = await browser.newContext({ viewport: { width: 1280, height: 720 } });
  try {
    await context.addInitScript(() => {
      const w = window as unknown as { __qingPilot?: { maskHiddenAt: number | null } };
      w.__qingPilot = { maskHiddenAt: null };
      const check = () => {
        const mask = document.getElementById('bootMask');
        if (mask && mask.classList.contains('hide') && w.__qingPilot?.maskHiddenAt === null) {
          w.__qingPilot.maskHiddenAt = performance.now();
        }
      };
      const mo = new MutationObserver(check);
      // addInitScript 执行时 document.documentElement 尚未创建，直接观察 document 根节点
      mo.observe(document, {
        childList: true,
        subtree: true,
        attributes: true,
        attributeFilter: ['class'],
      });
      document.addEventListener('DOMContentLoaded', check, { once: true });
    });

    const page = await context.newPage();
    const bootMarks: BootMarkPayload[] = [];
    const bootMarkResponses: Promise<unknown>[] = [];
    page.on('request', (req) => {
      if (req.url().includes('/api/boot-mark') && req.method() === 'POST') {
        try {
          bootMarks.push(req.postDataJSON() as BootMarkPayload);
        } catch {
          /* ignore */
        }
        bootMarkResponses.push(
          req.response().catch(() => null),
        );
      }
    });

    await page.goto(`${base}/qr`, { waitUntil: 'load' });
    // 等 #bootMask 挂上 .hide 并由 MutationObserver 记下精确时刻
    await page.waitForFunction(() => {
      const w = window as unknown as { __qingPilot?: { maskHiddenAt: number | null } };
      return w.__qingPilot?.maskHiddenAt !== null && !document.body.classList.contains('booting');
    }, undefined, { timeout: 20_000 });

    // 等首帧 rAF 的 /api/boot-mark 发完并落盘（fire-and-forget）
    await page.waitForTimeout(150);
    await Promise.all(bootMarkResponses);

    const metrics = await page.evaluate(() => {
      const w = window as unknown as { __qingPilot?: { maskHiddenAt: number | null } };
      const nav = performance.getEntriesByType('navigation')[0] as
        | PerformanceNavigationTiming
        | undefined;
      return {
        maskHiddenAt: w.__qingPilot?.maskHiddenAt ?? null,
        domContentLoadedMs: nav ? nav.domContentLoadedEventEnd : null,
        loadEndMs: nav ? nav.loadEventEnd : null,
      };
    });

    expect(metrics.maskHiddenAt, `${side}-${pair} 应记录到 #bootMask.hide 时刻`).not.toBeNull();
    return {
      pair,
      side,
      maskHiddenMs: Number(metrics.maskHiddenAt!.toFixed(2)),
      domContentLoadedMs:
        metrics.domContentLoadedMs !== null ? Number(metrics.domContentLoadedMs.toFixed(2)) : null,
      loadEndMs: metrics.loadEndMs !== null ? Number(metrics.loadEndMs.toFixed(2)) : null,
      bootMarks,
    };
  } finally {
    await context.close();
  }
}

function readStartupWebLines(sandbox?: string): string[] {
  if (!sandbox) return [];
  const logPath = path.join(sandbox, 'config', 'startup.log');
  if (!fs.existsSync(logPath)) return [];
  const lines = fs
    .readFileSync(logPath, 'utf8')
    .split(/\r?\n/)
    .filter((l) => l.includes(' web '));
  return lines;
}

test.describe('Phase 0 二维码窗口试点数据（工单 #34）', () => {
  test('首屏体积 A/B：新 /qr vs 旧 /qr（childlibs 生效态）+ 懒加载核验', async ({
    request,
  }, testInfo) => {
    skipIfExternal();
    const oldBundle = await measureFirstScreenBundle(request, legacyApiBase());
    const newBundle = await measureFirstScreenBundle(request, newUiApiBase());

    // 核验旧 /qr 确实处于 childlibs.go 生效态（裁剪 editor/hljs/detail/rest，保留 qrcode.min.js）
    const oldUrls = oldBundle.assets.map((a) => a.url);
    expect(oldUrls, '旧 /qr 保留 qrcode.min.js').toContain('/qrcode.min.js');
    expect(oldUrls, '旧 /qr 已裁剪 editor.bundle.js').not.toContain('/editor.bundle.js');
    expect(oldUrls, '旧 /qr 已裁剪 hljs.bundle.js').not.toContain('/hljs.bundle.js');
    expect(oldUrls, '旧 /qr 已裁剪 detail.js').not.toContain('/detail.js');
    expect(oldUrls, '旧 /qr 已裁剪 rest.js').not.toContain('/rest.js');

    // 核验新 /qr 首屏清单不含 qrcode-generator 懒加载分片，且产物目录里确实打出了独立分片
    const newUrls = newBundle.assets.map((a) => a.url);
    expect(
      newUrls.some((u) => /qrcode/i.test(u)),
      '新 /qr 首屏资源清单不得包含 qrcode 懒加载分片',
    ).toBe(false);
    const distAssetsDir = path.resolve(
      __dirname,
      '..',
      '..',
      '..',
      'src',
      'core',
      'internal',
      'uisrv',
      'dist',
      'app',
      'assets',
    );
    const lazyChunks = fs
      .readdirSync(distAssetsDir)
      .filter((f) => /^qrcode-.*\.js$/i.test(f));
    expect(lazyChunks.length, '构建产物中存在独立 qrcode 懒加载分片').toBeGreaterThanOrEqual(1);
    const lazyBuf = fs.readFileSync(path.join(distAssetsDir, lazyChunks[0]));
    const lazyInfo = {
      file: lazyChunks[0],
      rawBytes: lazyBuf.length,
      gzipBytes: gzip9(lazyBuf),
    };

    const deltaGzPct =
      ((oldBundle.totalGzipBytes - newBundle.totalGzipBytes) / oldBundle.totalGzipBytes) * 100;

    console.log(`\n[pilot:size][${testInfo.project.name}] 首屏 JS + CSS 体积对比（同构建，gzip level 9）：`);
    console.log(
      `  旧 /qr（childlibs 生效）：JS ${toKB(oldBundle.jsRawBytes)} KB (gzip ${toKB(oldBundle.jsGzipBytes)} KB, ${oldBundle.assets.filter((a) => a.kind === 'js').length} 文件)` +
        ` + CSS ${toKB(oldBundle.cssRawBytes)} KB (gzip ${toKB(oldBundle.cssGzipBytes)} KB, ${oldBundle.assets.filter((a) => a.kind === 'css').length} 文件)` +
        ` = 合计 ${toKB(oldBundle.totalRawBytes)} KB (gzip ${toKB(oldBundle.totalGzipBytes)} KB)；HTML ${toKB(oldBundle.htmlRawBytes)} KB (gzip ${toKB(oldBundle.htmlGzipBytes)} KB)`,
    );
    console.log(
      `  新 /qr（Phase 0 构建）：  JS ${toKB(newBundle.jsRawBytes)} KB (gzip ${toKB(newBundle.jsGzipBytes)} KB, ${newBundle.assets.filter((a) => a.kind === 'js').length} 文件)` +
        ` + CSS ${toKB(newBundle.cssRawBytes)} KB (gzip ${toKB(newBundle.cssGzipBytes)} KB, ${newBundle.assets.filter((a) => a.kind === 'css').length} 文件)` +
        ` = 合计 ${toKB(newBundle.totalRawBytes)} KB (gzip ${toKB(newBundle.totalGzipBytes)} KB)；HTML ${toKB(newBundle.htmlRawBytes)} KB (gzip ${toKB(newBundle.htmlGzipBytes)} KB)`,
    );
    console.log(
      `  变化：gzip 下降 ${deltaGzPct.toFixed(1)}%（判据 ≤ 60 KB：${newBundle.totalGzipBytes <= 60 * 1024 ? '满足' : '未满足'}）`,
    );
    console.log(
      `  懒加载分片（不计首屏）：${lazyInfo.file} ${toKB(lazyInfo.rawBytes)} KB (gzip ${toKB(lazyInfo.gzipBytes)} KB)`,
    );
    console.log(
      `  [pilot:size:json][${testInfo.project.name}] ${JSON.stringify({
        old: {
          htmlRawBytes: oldBundle.htmlRawBytes,
          htmlGzipBytes: oldBundle.htmlGzipBytes,
          jsRawBytes: oldBundle.jsRawBytes,
          jsGzipBytes: oldBundle.jsGzipBytes,
          jsCount: oldBundle.assets.filter((a) => a.kind === 'js').length,
          cssRawBytes: oldBundle.cssRawBytes,
          cssGzipBytes: oldBundle.cssGzipBytes,
          cssCount: oldBundle.assets.filter((a) => a.kind === 'css').length,
          totalRawBytes: oldBundle.totalRawBytes,
          totalGzipBytes: oldBundle.totalGzipBytes,
        },
        new: {
          htmlRawBytes: newBundle.htmlRawBytes,
          htmlGzipBytes: newBundle.htmlGzipBytes,
          jsRawBytes: newBundle.jsRawBytes,
          jsGzipBytes: newBundle.jsGzipBytes,
          jsCount: newBundle.assets.filter((a) => a.kind === 'js').length,
          cssRawBytes: newBundle.cssRawBytes,
          cssGzipBytes: newBundle.cssGzipBytes,
          cssCount: newBundle.assets.filter((a) => a.kind === 'css').length,
          totalRawBytes: newBundle.totalRawBytes,
          totalGzipBytes: newBundle.totalGzipBytes,
          assets: newBundle.assets,
        },
        lazyChunk: lazyInfo,
        gzipReductionPct: Number(deltaGzPct.toFixed(2)),
      })}`,
    );
  });

  test('首屏消隐耗时 A/B：3 对交错（navigationStart → #bootMask.hide）+ /api/boot-mark 与 startup.log', async ({
    browser,
  }, testInfo) => {
    skipIfExternal();
    const oldBase = legacyApiBase();
    const newBase = newUiApiBase();
    const state = serverState();

    const oldLogBefore = readStartupWebLines(state.oldFrontend?.sandbox).length;
    const newLogBefore = readStartupWebLines(state.newFrontend?.sandbox).length;

    const samples: TimingSample[] = [];
    for (let pair = 1; pair <= 3; pair++) {
      samples.push(await measureSingleLoad(browser, oldBase, 'old', pair));
      samples.push(await measureSingleLoad(browser, newBase, 'new', pair));
    }

    const oldSamples = samples.filter((s) => s.side === 'old');
    const newSamples = samples.filter((s) => s.side === 'new');
    const oldVals = oldSamples.map((s) => s.maskHiddenMs);
    const newVals = newSamples.map((s) => s.maskHiddenMs);
    const oldMed = median(oldVals);
    const newMed = median(newVals);
    const diffMs = oldMed - newMed;
    const reductionPct = oldMed > 0 ? (diffMs / oldMed) * 100 : 0;

    const oldLogNew = readStartupWebLines(state.oldFrontend?.sandbox).slice(oldLogBefore);
    const newLogNew = readStartupWebLines(state.newFrontend?.sandbox).slice(newLogBefore);

    // 核验结构正确性：两侧均发出 /api/boot-mark 并落盘 startup.log
    expect(oldSamples.every((s) => s.bootMarks.length >= 1), '旧 /qr 每次均上报 /api/boot-mark').toBe(true);
    expect(newSamples.every((s) => s.bootMarks.length >= 1), '新 /qr 每次均上报 /api/boot-mark').toBe(true);
    expect(oldLogNew.length, '旧内核 startup.log 记录了本次 3 次 web 打点').toBeGreaterThanOrEqual(3);
    expect(newLogNew.length, '新内核 startup.log 记录了本次 3 次 web 打点').toBeGreaterThanOrEqual(3);

    console.log(`\n[pilot:timing][${testInfo.project.name}] 首屏消隐耗时（navigationStart → #bootMask.hide，3 对交错）：`);
    console.log(`  旧 /qr 原始值 (ms)：${oldVals.join(', ')} | 中位数 ${oldMed.toFixed(2)} ms`);
    console.log(`  新 /qr 原始值 (ms)：${newVals.join(', ')} | 中位数 ${newMed.toFixed(2)} ms`);
    console.log(
      `  中位数变化：${diffMs >= 0 ? '-' : '+'}${Math.abs(diffMs).toFixed(2)} ms（${reductionPct >= 0 ? '下降' : '上升'} ${Math.abs(reductionPct).toFixed(1)}%；判据下降 ≥ 30%：${reductionPct >= 30 ? '满足' : '未满足'}）`,
    );
    console.log(
      `  [pilot:timing:json][${testInfo.project.name}] ${JSON.stringify({
        engine: testInfo.project.name,
        oldMs: oldVals,
        newMs: newVals,
        oldMedianMs: Number(oldMed.toFixed(2)),
        newMedianMs: Number(newMed.toFixed(2)),
        diffMs: Number(diffMs.toFixed(2)),
        reductionPct: Number(reductionPct.toFixed(2)),
        samples,
        startupLog: {
          old: oldLogNew,
          new: newLogNew,
        },
      })}`,
    );
  });
});
