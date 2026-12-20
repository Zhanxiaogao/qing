// ============================================================
// ESLint rule: qing/no-cjk-literal
// Rejects hardcoded CJK characters in JS/TS literals, template literals,
// and Svelte template text nodes.
// - Skips files recorded in i18n/hardcoded-baseline.json (managed by ratchet).
// - Supports inline or previous-line `i18n-ignore` comment exemption.
// ============================================================
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const CJK_RE = /[\u3400-\u9fff\uf900-\ufaff]/;
const here = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(here, '..', '..', '..');
const baselinePath = path.join(repoRoot, 'i18n', 'hardcoded-baseline.json');

let baselineCache = null;
function loadBaseline() {
  if (baselineCache !== null) return baselineCache;
  try {
    const raw = JSON.parse(readFileSync(baselinePath, 'utf8'));
    baselineCache = raw && typeof raw === 'object' ? raw : {};
  } catch {
    baselineCache = {};
  }
  return baselineCache;
}

function toRepoRel(filename) {
  if (!filename) return '';
  const norm = filename.replace(/\\/g, '/');
  const rootNorm = repoRoot.replace(/\\/g, '/');
  if (norm.startsWith(rootNorm + '/')) return norm.slice(rootNorm.length + 1);
  return norm.replace(/^\.\//, '');
}

function isIgnoredByComment(sourceCode, node) {
  const line = node.loc?.start?.line;
  if (!line) return false;
  const lines = sourceCode.lines;
  const curLine = lines[line - 1] ?? '';
  if (curLine.includes('i18n-ignore')) return true;
  const prevLine = line >= 2 ? (lines[line - 2] ?? '') : '';
  if (prevLine.includes('i18n-ignore')) return true;
  return false;
}

export default {
  meta: {
    type: 'problem',
    docs: {
      description: 'Disallow hardcoded CJK text; use i18n/ SSOT and t() instead.',
    },
    schema: [],
    messages: {
      noCjk: '禁止硬编码中文文案；请写入 i18n/ 真源并使用 t()（确需豁免请加 i18n-ignore 注释）。',
    },
  },
  create(context) {
    const rel = toRepoRel(context.filename ?? context.getFilename());
    const baseline = loadBaseline();
    if (rel && Number(baseline[rel]) > 0) {
      return {};
    }
    const sourceCode = context.sourceCode ?? context.getSourceCode();
    return {
      Literal(node) {
        if (typeof node.value !== 'string') return;
        if (!CJK_RE.test(node.value)) return;
        if (isIgnoredByComment(sourceCode, node)) return;
        context.report({ node, messageId: 'noCjk' });
      },
      TemplateElement(node) {
        const val = node.value?.raw ?? '';
        if (!CJK_RE.test(val)) return;
        if (isIgnoredByComment(sourceCode, node)) return;
        context.report({ node, messageId: 'noCjk' });
      },
      SvelteText(node) {
        if (node.parent?.type === 'SvelteStyleElement') return;
        const val = (node.value ?? '').replace(/\/\*[\s\S]*?\*\//g, '').replace(/<!--[\s\S]*?-->/g, '');
        if (!CJK_RE.test(val)) return;
        if (isIgnoredByComment(sourceCode, node)) return;
        context.report({ node, messageId: 'noCjk' });
      },
    };
  },
};
