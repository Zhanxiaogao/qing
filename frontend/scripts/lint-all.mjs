#!/usr/bin/env node
// ============================================================
// 工单 #27：npm run lint 的执行体。
// ESLint 9 平面配置以 cwd 为基准路径，「cwd 之外」的文件会被直接忽略
// （File ignored because outside of base path），所以一次 lint 无法在
// frontend/ 目录下同时覆盖 ../e2e/tests。这里从仓库根启动一次 ESLint，
// 同时 lint frontend 与 tests/e2e/tests，配置仍是 frontend/eslint.config.js
// —— 「cd frontend && npm run lint 同时覆盖前端源码与 e2e spec」。
// ============================================================
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url)); // frontend/scripts
const frontendDir = path.join(here, '..');
const repoRoot = path.join(frontendDir, '..');
const eslintBin = path.join(frontendDir, 'node_modules', 'eslint', 'bin', 'eslint.js');

const res = spawnSync(
  process.execPath,
  [eslintBin, 'frontend', 'tests/e2e/tests', '--config', 'frontend/eslint.config.js'],
  { cwd: repoRoot, stdio: 'inherit' },
);
process.exit(res.status ?? 1);
