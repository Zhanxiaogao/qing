// ESLint 平面配置：工单 #26 基础规则集（js.recommended + typescript-eslint recommended
// + eslint-plugin-svelte flat/recommended，目标是前端工程代码零报错）+ 工单 #27 的五条规范铁律
// （qing/no-native-dialogs、qing/no-title-content、qing/no-raw-fetch、qing/no-self-overlay、
// qing/e2e-no-class-selector；豁免/允许清单见 eslint-rules/shared.mjs）。
//
// 注意：npm run lint 由 scripts/lint-all.mjs 从仓库根启动一次 ESLint，同时 lint
// frontend 与 tests/e2e/tests（ESLint 9 平面配置以 cwd 为基准路径，无法从 frontend/ 直接
// 覆盖 cwd 之外的文件）。因此本配置里的路径一律相对仓库根。
import js from '@eslint/js';
import svelte from 'eslint-plugin-svelte';
import globals from 'globals';
import tseslint from 'typescript-eslint';
import qing from './eslint-rules/index.mjs';

export default tseslint.config(
  {
    // lint-counterexamples 是规则反例样本，必须保持「不被修复」的坏代码；
    // 由 npm run lint:counterexamples（scripts/lint-counterexamples.mjs）单独校验。
    ignores: [
      '**/node_modules/',
      'frontend/dist/',
      'frontend/lint-counterexamples/',
      'src/core/internal/uisrv/dist/',
    ],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  ...svelte.configs['flat/recommended'],
  {
    languageOptions: {
      globals: { ...globals.browser, ...globals.node },
    },
  },
  {
    files: ['**/*.svelte'],
    // svelte-eslint-parser 解析 <script lang="ts"> 时复用 typescript-eslint 的解析器
    languageOptions: {
      parserOptions: {
        parser: tseslint.parser,
      },
    },
  },
  {
    files: ['**/*.svelte.ts'],
    languageOptions: {
      parser: tseslint.parser,
    },
  },
  {
    plugins: { qing },
  },
  // ---- 工单 #27 五条规范铁律（随规则落地逐条接线）----
  // e2e spec 的 lint 门槛只管铁律；未用变量的风格问题归各 spec 属主（迁移改写时处理），
  // 避免本工单去改其他工单的 spec。
  {
    files: ['tests/e2e/tests/**/*.ts'],
    rules: { '@typescript-eslint/no-unused-vars': 'off', 'qing/e2e-no-class-selector': 'error' },
  },
  // 上游旧前端防抖回归用例（非 ui-migration 产物），保留上游原样，不因 style lint 改写上游文件。
  {
    files: ['tests/e2e/tests/ui-no-jitter.spec.ts'],
    rules: { '@typescript-eslint/no-explicit-any': 'off' },
  },
  // 规则1：禁原生 alert/confirm/prompt。
  {
    files: ['frontend/src/**/*.ts', 'frontend/src/**/*.svelte'],
    rules: { 'qing/no-native-dialogs': 'error' },
  },
  // 规则2：禁 title 属性承载内容；<title> 元素是文档标题不受限。
  {
    files: ['frontend/src/**/*.ts', 'frontend/src/**/*.svelte'],
    rules: { 'qing/no-title-content': 'error' },
  },
  // 规则3：fetch 只许在请求封装层 frontend/src/lib/api/http.ts（spec #18「治理」）。
  // e2e 跑在 Node/Playwright 环境，有自己的请求出口，不在本规则范围。
  // frontend/scripts/ 是 Node 工具脚本（体积报告、lint、dev 代理冒烟），不进产物；
  // 它们直接用内置 fetch 探测内核与代理正是其职责，同样不在本规则范围。
  {
    files: ['frontend/**/*.ts', 'frontend/**/*.js', 'frontend/**/*.mjs', 'frontend/**/*.svelte'],
    ignores: ['frontend/scripts/**'],
    rules: { 'qing/no-raw-fetch': 'error' },
  },
  // 规则4：共享原语之外禁自建浮层/自挂点外关闭监听。
  {
    files: ['frontend/src/**/*.ts', 'frontend/src/**/*.svelte'],
    rules: { 'qing/no-self-overlay': 'error' },
  },
  // 规则5：禁止硬编码中文文案（基线文件由 i18n/hardcoded-baseline.json 棘轮托管）。
  {
    files: ['frontend/src/**/*.ts', 'frontend/src/**/*.svelte'],
    ignores: ['frontend/src/**/*.gen.ts', 'frontend/src/**/*.d.ts'],
    rules: { 'qing/no-cjk-literal': 'error' },
  },
);
