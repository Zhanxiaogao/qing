// 构建体积报告（工单 #26「体积可见」）：打印各入口的首屏 JS + CSS（原始 + gzip）体积。
//
// 「首屏」口径：入口 HTML 里直接引用的资源——<script type="module" src>、
// <link rel="modulepreload">（入口 chunk 静态 import 的分片，Vite 会全部列出）、
// <link rel="stylesheet">。动态 import() 的懒加载分片不计入首屏。
//
// 用法：vite build 之后自动运行（npm run build）；也可单独 node scripts/size-report.mjs。
import * as fs from 'node:fs';
import * as path from 'node:path';
import * as zlib from 'node:zlib';
import { fileURLToPath } from 'node:url';

const DIST_APP = fileURLToPath(new URL('../../src/core/internal/uisrv/dist/app/', import.meta.url));

function gzipSize(buf) {
  return zlib.gzipSync(buf, { level: 9 }).length;
}

function fmt(n) {
  const kb = n / 1024;
  return kb >= 100 ? `${Math.round(kb)} kB` : `${kb.toFixed(1)} kB`;
}

/** 从 HTML 里取首屏资源相对路径（/assets/...） */
function firstScreenAssets(html) {
  const refs = [];
  const re =
    /<script[^>]*\ssrc="([^"]+)"[^>]*>|<link[^>]*\srel="(stylesheet|modulepreload)"[^>]*\shref="([^"]+)"[^>]*>|<link[^>]*\shref="([^"]+)"[^>]*\srel="(stylesheet|modulepreload)"[^>]*>/g;
  for (const m of html.matchAll(re)) {
    refs.push(m[1] ?? m[3] ?? m[4]);
  }
  return [...new Set(refs)].filter((u) => u.startsWith('/assets/'));
}

function main() {
  if (!fs.existsSync(DIST_APP)) {
    console.error('[size] 找不到产物目录 dist/app/——先运行 vite build');
    process.exit(1);
  }
  const entries = fs
    .readdirSync(DIST_APP)
    .filter((f) => f.endsWith('.html'))
    .sort();
  if (entries.length === 0) {
    console.error('[size] dist/app/ 里没有入口 HTML');
    process.exit(1);
  }
  let totalJs = 0;
  let totalCss = 0;
  let totalJsGz = 0;
  let totalCssGz = 0;
  const rows = [];
  for (const entry of entries) {
    const html = fs.readFileSync(path.join(DIST_APP, entry), 'utf8');
    let js = 0;
    let css = 0;
    let jsGz = 0;
    let cssGz = 0;
    for (const ref of firstScreenAssets(html)) {
      const file = path.join(DIST_APP, ref);
      if (!fs.existsSync(file)) continue;
      const buf = fs.readFileSync(file);
      const gz = gzipSize(buf);
      if (ref.endsWith('.css')) {
        css += buf.length;
        cssGz += gz;
      } else {
        js += buf.length;
        jsGz += gz;
      }
    }
    rows.push({ entry, js, css, jsGz, cssGz });
    totalJs += js;
    totalCss += css;
    totalJsGz += jsGz;
    totalCssGz += cssGz;
  }
  console.log('\n首屏体积（入口 JS + 静态分片 + CSS，gzip = level 9）：');
  for (const r of rows) {
    console.log(
      `  ${r.entry.padEnd(14)} JS ${fmt(r.js)} (gzip ${fmt(r.jsGz)}) + CSS ${fmt(r.css)} (gzip ${fmt(r.cssGz)})`,
    );
  }
  console.log(
    `  合计           JS ${fmt(totalJs)} (gzip ${fmt(totalJsGz)}) + CSS ${fmt(totalCss)} (gzip ${fmt(totalCssGz)})\n`,
  );
}

main();
