#!/usr/bin/env node
// Shared ICU MessageFormat subset test runner for JS/TS runtimes.
// Loads src/core/internal/uisrv/web/js/i18n.js in a minimal vm sandbox and
// (when frontend/node_modules/typescript is available) transpiles frontend/src/lib/i18n/icu.ts.

import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..');
const casesPath = path.join(root, 'i18n', 'testdata', 'icu_cases.json');
const cases = JSON.parse(fs.readFileSync(casesPath, 'utf8'));

function runCases(label, formatFn) {
  let passed = 0;
  for (const tc of cases) {
    const got = formatFn(tc.locale, tc.template, tc.params);
    assert.equal(got, tc.expected, `[${label}:${tc.name}] got ${JSON.stringify(got)}, want ${JSON.stringify(tc.expected)}`);
    passed++;
  }
  console.log(`OK ${label} — ${passed}/${cases.length} ICU cases passed`);
}

// 1. Test legacy ES5 web/js/i18n.js
{
  const i18nJsPath = path.join(root, 'src', 'core', 'internal', 'uisrv', 'web', 'js', 'i18n.js');
  const code = fs.readFileSync(i18nJsPath, 'utf8');
  const noop = () => {};
  const sandbox = {
    console,
    Intl,
    navigator: { language: 'en-US' },
    localStorage: { getItem: () => null, setItem: noop },
    fetch: () => Promise.resolve({ ok: true, json: () => Promise.resolve({}) }),
    document: {
      readyState: 'complete',
      visibilityState: 'visible',
      documentElement: { lang: 'zh-CN' },
      querySelectorAll: () => [],
      getElementById: () => null,
      addEventListener: noop,
    },
    addEventListener: noop,
  };
  sandbox.window = sandbox;
  vm.runInNewContext(code, sandbox, { filename: i18nJsPath });
  const fmt = sandbox.window?.QI18N?.formatICU;
  assert.equal(typeof fmt, 'function', 'window.QI18N.formatICU must be a function');
  runCases('legacy-i18n.js', fmt);
}

// 2. Test Svelte/TS frontend/src/lib/i18n/icu.ts when TypeScript compiler is present
{
  const req = createRequire(import.meta.url);
  let ts = null;
  try {
    ts = req(path.join(root, 'frontend', 'node_modules', 'typescript'));
  } catch {
    ts = null;
  }
  if (ts) {
    const icuTsPath = path.join(root, 'frontend', 'src', 'lib', 'i18n', 'icu.ts');
    const src = fs.readFileSync(icuTsPath, 'utf8');
    const out = ts.transpileModule(src, {
      compilerOptions: {
        module: ts.ModuleKind.CommonJS,
        target: ts.ScriptTarget.ES2020,
      },
    });
    const mod = { exports: {} };
    const fn = new Function('exports', 'module', 'Intl', out.outputText);
    fn(mod.exports, mod, Intl);
    assert.equal(typeof mod.exports.formatICU, 'function', 'icu.ts formatICU must be exported');
    runCases('svelte-icu.ts', mod.exports.formatICU);
  } else {
    console.log('SKIP svelte-icu.ts (typescript not installed)');
  }
}
