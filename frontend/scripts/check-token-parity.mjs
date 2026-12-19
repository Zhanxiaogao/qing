#!/usr/bin/env node
// ============================================================
// 设计令牌双真源静态校验（门禁前置）：
//   1. src/core/internal/uisrv/web/css/tokens.css  <=>  frontend/src/styles/tokens.css
//   2. src/core/internal/uisrv/web/css/codethemes.css  <=>  frontend/src/styles/codethemes.css
//   3. src/core/internal/uisrv/web/js/caption_theme.js CODE_THEMES  <=>  frontend/src/lib/theme.ts CODE_THEMES
//
// 目的：任何只改旧前端令牌而漏同步新前端（或反向漂移）的改动，在本地 preflight 与 CI 静态阶段
// <0.1s 直接拦截，无需等到 14 分钟 Playwright token-parity E2E 才暴露。
// ============================================================
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url)); // frontend/scripts
const frontendDir = path.join(here, '..');
const repoRoot = path.join(frontendDir, '..');

const LEGACY_TOKENS = path.join(repoRoot, 'src', 'core', 'internal', 'uisrv', 'web', 'css', 'tokens.css');
const NEW_TOKENS = path.join(frontendDir, 'src', 'styles', 'tokens.css');

const LEGACY_CODE_THEMES = path.join(repoRoot, 'src', 'core', 'internal', 'uisrv', 'web', 'css', 'codethemes.css');
const NEW_CODE_THEMES = path.join(frontendDir, 'src', 'styles', 'codethemes.css');

const LEGACY_CAPTION_JS = path.join(repoRoot, 'src', 'core', 'internal', 'uisrv', 'web', 'js', 'caption_theme.js');
const NEW_THEME_TS = path.join(frontendDir, 'src', 'lib', 'theme.ts');

function normSelector(sel) {
  return sel
    .replace(/\s+/g, ' ')
    .replace(/\s*,\s*/g, ',')
    .replace(/\s*\{\s*/g, '')
    .trim();
}

function normValue(val) {
  return val.replace(/\s+/g, ' ').trim();
}

/** 解析 CSS 顶层规则块中的自定义属性声明（按选择器归组，保留块内声明序列） */
function parseCssCustomProps(cssText) {
  const clean = cssText.replace(/\/\*[\s\S]*?\*\//g, '');
  const blocks = new Map(); // selector -> Map<varName, string[]>
  const len = clean.length;
  let i = 0;
  while (i < len) {
    const open = clean.indexOf('{', i);
    if (open === -1) break;
    const rawSel = clean.slice(i, open).trim();
    let depth = 1;
    let j = open + 1;
    while (j < len && depth > 0) {
      if (clean[j] === '{') depth++;
      else if (clean[j] === '}') depth--;
      j++;
    }
    const body = clean.slice(open + 1, j - 1);
    i = j;
    if (!rawSel || rawSel.startsWith('@')) continue;

    const sel = normSelector(rawSel);
    const matches = [...body.matchAll(/(--[A-Za-z][A-Za-z0-9-]*)\s*:\s*([^;}]+)/g)];
    if (matches.length === 0) continue;

    let varMap = blocks.get(sel);
    if (!varMap) {
      varMap = new Map();
      blocks.set(sel, varMap);
    }
    for (const m of matches) {
      const name = m[1];
      const val = normValue(m[2]);
      const arr = varMap.get(name) ?? [];
      arr.push(val);
      varMap.set(name, arr);
    }
  }
  return blocks;
}

function diffCssFiles(label, legacyPath, newPath, filterSelector = () => true) {
  const legacyBlocks = parseCssCustomProps(readFileSync(legacyPath, 'utf8'));
  const newBlocks = parseCssCustomProps(readFileSync(newPath, 'utf8'));
  const errors = [];

  const allSelectors = new Set([
    ...[...legacyBlocks.keys()].filter(filterSelector),
    ...[...newBlocks.keys()].filter(filterSelector),
  ]);

  for (const sel of [...allSelectors].sort()) {
    const lVars = legacyBlocks.get(sel);
    const nVars = newBlocks.get(sel);
    if (!lVars) {
      errors.push(`[${label}] 选择器仅存在于新前端: ${sel}`);
      continue;
    }
    if (!nVars) {
      errors.push(`[${label}] 选择器仅存在于旧前端: ${sel}`);
      continue;
    }
    const allVars = new Set([...lVars.keys(), ...nVars.keys()]);
    for (const v of [...allVars].sort()) {
      const lv = lVars.get(v);
      const nv = nVars.get(v);
      if (!lv) {
        errors.push(`[${label}] ${sel} -> ${v} 仅存在于新前端 (${nv.join(' | ')})`);
      } else if (!nv) {
        errors.push(`[${label}] ${sel} -> ${v} 仅存在于旧前端 (${lv.join(' | ')})`);
      } else if (JSON.stringify(lv) !== JSON.stringify(nv)) {
        errors.push(
          `[${label}] ${sel} -> ${v} 值不一致:\n    旧前端: ${lv.join(' | ')}\n    新前端: ${nv.join(' | ')}`,
        );
      }
    }
  }
  return errors;
}

function extractCodeThemes(jsOrTsText, fileLabel) {
  const m = jsOrTsText.match(/const\s+CODE_THEMES\s*=\s*\[([\s\S]*?)\]\s*;/);
  if (!m) {
    throw new Error(`${fileLabel} 中未找到 const CODE_THEMES = [...]`);
  }
  return [...m[1].matchAll(/['"]([^'"]+)['"]/g)].map((x) => x[1]);
}

function main() {
  const errors = [];

  // 1. tokens.css 全量变量块双向校验
  errors.push(...diffCssFiles('tokens.css', LEGACY_TOKENS, NEW_TOKENS));

  // 2. codethemes.css 30 组代码配色变量块双向校验（排除作用域样式规则）
  errors.push(
    ...diffCssFiles('codethemes.css', LEGACY_CODE_THEMES, NEW_CODE_THEMES, (sel) =>
      sel.includes('[data-codetheme='),
    ),
  );

  // 3. CODE_THEMES 名称清单校验
  const legacyList = extractCodeThemes(readFileSync(LEGACY_CAPTION_JS, 'utf8'), 'caption_theme.js');
  const newList = extractCodeThemes(readFileSync(NEW_THEME_TS, 'utf8'), 'theme.ts');
  if (JSON.stringify(legacyList) !== JSON.stringify(newList)) {
    errors.push(
      `[CODE_THEMES] 代码配色名称清单不一致:\n    caption_theme.js: ${JSON.stringify(legacyList)}\n    theme.ts:         ${JSON.stringify(newList)}`,
    );
  }

  if (errors.length > 0) {
    console.error(`FAIL tokens:check — 发现 ${errors.length} 处前后端设计令牌漂移：\n`);
    for (const err of errors) {
      console.error('  - ' + err);
    }
    console.error('\n请同步更新 src/core/internal/uisrv/web/css/{tokens,codethemes}.css 与 frontend/src/styles/{tokens,codethemes}.css。');
    process.exit(1);
  }

  console.log(`OK tokens:check — tokens.css、codethemes.css 与 CODE_THEMES (${newList.length} 套) 完全一致`);
}

main();
