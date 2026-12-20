#!/usr/bin/env node
// ============================================================
// 工单 #27：npm run lint:counterexamples —— 一条命令证明五条铁律的
// 反例样本确实被对应规则拒绝（spec #18「治理」；工单验收第 2 条）。
//
// 实现：ESLint 的 Linter API 直接跑 frontend/eslint-rules/ 本地插件，
// 不引入任何测试 runner（测试接缝约定）。判定口径与 eslint.config.js
// 共用 eslint-rules/shared.mjs，规则不带 options 时用同一套默认豁免。
//
// 退出码：0 = 全部反例被正确拒绝、允许样本未被误报、五条规则都有反例；
// 非 0 = 任一反例「漏网」（规则失效/被删/被改松）或口径不一致。
// ============================================================
import { Linter } from 'eslint';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import tseslint from 'typescript-eslint';
import * as svelteEslintParser from 'svelte-eslint-parser';
import qingPlugin from '../eslint-rules/index.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const cxDir = path.join(here, '..', 'lint-counterexamples');

/**
 * 反例清单。
 * - file：反例文件（frontend/lint-counterexamples/ 下）
 * - asPath：校验时模拟的文件路径（规则按路径做豁免判定；默认 frontend/src/ 下）
 * - rule：期望报告的规则 id（qing/ 前缀的短名）
 * - expectCount：期望的精确命中数（缺省 ≥1）；用于钉住「允许样本不误报」
 * - cleanLinePatterns：这些子串所在行必须零命中（钉行内豁免/允许形态）
 */
const CASES = [
  {
    file: 'no-native-dialogs.ts',
    rule: 'no-native-dialogs',
    expectCount: 6,
    cleanLinePatterns: ['localShadowConfirm()'],
  },
  {
    file: 'no-title-content.svelte',
    rule: 'no-title-content',
    expectCount: 4,
    cleanLinePatterns: ['document.title', 'saved = el.title', '<title>二维码', 'title=""', '<ChildTitleBar title='],
  },
  {
    file: 'no-raw-fetch.ts',
    asPath: 'frontend/src/features/counterexample.ts',
    rule: 'no-raw-fetch',
    expectCount: 6,
  },
  {
    // 请求封装层本身（工单 #26）是唯一允许位置：同份文件按封装层路径判定时零命中。
    file: 'no-raw-fetch.ts',
    asPath: 'frontend/src/lib/api/http.ts',
    rule: 'no-raw-fetch',
    expectCount: 0,
  },
  {
    file: 'no-self-overlay.svelte',
    rule: 'no-self-overlay',
    expectCount: 6,
    cleanLinePatterns: ["addEventListener('keydown'"],
  },
  {
    file: 'e2e-no-class-selector.rejected.ts',
    asPath: 'tests/e2e/tests/counterexample.spec.ts',
    rule: 'e2e-no-class-selector',
    expectCount: 4,
    cleanLinePatterns: ["'#toast.show'", 'data-testid'],
  },
  {
    // 同一份文件两种模拟路径：目录豁免生效时零命中，普通路径下只报未豁免行。
    file: 'e2e-no-class-selector.exempt.ts',
    asPath: 'tests/e2e/tests/legacy/counterexample.spec.ts',
    rule: 'e2e-no-class-selector',
    expectCount: 0,
  },
  {
    file: 'e2e-no-class-selector.exempt.ts',
    asPath: 'tests/e2e/tests/counterexample.spec.ts',
    rule: 'e2e-no-class-selector',
    expectCount: 1,
    cleanLinePatterns: ['.marked-one', '.marked-two', '.marked-three'],
  },
  {
    file: 'no-cjk-literal.svelte',
    asPath: 'frontend/src/features/counterexample.svelte',
    rule: 'no-cjk-literal',
    expectCount: 3,
    cleanLinePatterns: ['const allowed =', 'const allowedInline ='],
  },
];

const linter = new Linter({ configType: 'flat' });

function verify(code, filename) {
  const isSvelte = filename.endsWith('.svelte');
  const rules = Object.fromEntries(Object.keys(qingPlugin.rules).map((r) => [`qing/${r}`, 'error']));
  const languageOptions = {
    ecmaVersion: 'latest',
    sourceType: 'module',
    parser: isSvelte ? svelteEslintParser : tseslint.parser,
  };
  if (isSvelte) languageOptions.parserOptions = { parser: tseslint.parser };
  const config = {
    files: [isSvelte ? '**/*.svelte' : '**/*.ts'],
    plugins: { qing: qingPlugin },
    languageOptions,
    rules,
  };
  return linter.verify(code, config, filename);
}

let failures = 0;
const coveredRules = new Set();

for (const c of CASES) {
  const ruleId = `qing/${c.rule}`;
  const rel = `lint-counterexamples/${c.file}`;
  const abs = path.join(cxDir, c.file);
  let code;
  try {
    code = readFileSync(abs, 'utf8');
  } catch {
    console.error(`FAIL ${ruleId} ← ${rel}：反例文件不存在`);
    failures++;
    continue;
  }
  if (!qingPlugin.rules[c.rule]) {
    console.error(
      `FAIL ${ruleId} ← ${rel}：规则未登记（红灯：反例没有被任何规则拒绝）`,
    );
    failures++;
    continue;
  }
  coveredRules.add(c.rule);
  const messages = verify(code, c.asPath ?? `frontend/src/${c.file}`);
  const fatal = messages.filter((m) => m.fatal);
  if (fatal.length) {
    console.error(`FAIL ${ruleId} ← ${rel}：反例自身解析失败`);
    for (const m of fatal) console.error(`       ${m.line}:${m.column} ${m.message}`);
    failures++;
    continue;
  }
  const hits = messages.filter((m) => m.ruleId === ruleId);
  const lines = code.split('\n');
  const cleanHit = (c.cleanLinePatterns ?? []).filter((p) =>
    hits.some((m) => (lines[m.line - 1] ?? '').includes(p)),
  );
  const ok =
    (c.expectCount === undefined ? hits.length >= 1 : hits.length === c.expectCount) &&
    cleanHit.length === 0;
  if (!ok) {
    console.error(
      `FAIL ${ruleId} ← ${rel}：期望 ${c.expectCount ?? '≥1'} 条命中、实际 ${hits.length} 条` +
        (cleanHit.length ? `；允许样本行被误报：${cleanHit.join(' / ')}` : ''),
    );
    for (const m of hits) console.error(`       ${m.line}:${m.column} ${m.message}`);
    failures++;
    continue;
  }
  console.log(
    `PASS ${ruleId} ← ${rel}（${hits.length} 条${c.expectCount === 0 ? '，豁免生效' : ''}）`,
  );
}

// 六条规则都必须至少有一个反例（规则被删/漏配反例时失败）
for (const id of Object.keys(qingPlugin.rules)) {
  if (!coveredRules.has(id)) {
    console.error(`FAIL qing/${id}：规则已登记但没有反例样本`);
    failures++;
  }
}
if (Object.keys(qingPlugin.rules).length !== 6) {
  console.error(`FAIL：铁律规则应为 6 条，实际登记 ${Object.keys(qingPlugin.rules).length} 条`);
  failures++;
}

if (failures) {
  console.error(`\nlint:counterexamples 失败：${failures} 处（反例必须始终被拒）`);
  process.exit(1);
}
console.log(`\nlint:counterexamples 通过：${CASES.length} 个样本全部按预期被拒/豁免。`);
