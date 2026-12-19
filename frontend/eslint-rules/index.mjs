// ============================================================
// qing 本地 ESLint 插件（工单 #27：把 UI 规范的铁律写成 lint）。
// 规则实现在本目录 rules/*.mjs，自动登记；默认豁免/允许清单在 shared.mjs。
// eslint.config.js 与 scripts/lint-counterexamples.mjs 都从这里取插件。
// ============================================================
import { readdirSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const rulesDir = path.join(path.dirname(fileURLToPath(import.meta.url)), 'rules');

const rules = {};
for (const f of readdirSync(rulesDir).sort()) {
  if (!f.endsWith('.mjs')) continue;
  const mod = await import(pathToFileURL(path.join(rulesDir, f)).href);
  const rule = mod.default;
  const id = f.replace(/\.mjs$/, '');
  if (typeof rule !== 'function' && typeof rule?.create !== 'function') {
    throw new Error(`eslint-rules/${f} 未导出规则对象`);
  }
  rules[id] = rule.meta ? { create: rule.create, meta: rule.meta } : { create: rule.create };
}

const plugin = {
  meta: {
    name: 'eslint-plugin-qing',
    version: '0.1.0',
  },
  rules,
};

export default plugin;
