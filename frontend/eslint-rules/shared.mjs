// ============================================================
// 工单 #27 规范铁律 lint：豁免与允许清单（单一事实源）。
// eslint.config.js 与 scripts/lint-counterexamples.mjs 共用本模块，
// 保证「正式 lint 的口径」与「反例校验的口径」一致。
// ============================================================

/** 规则3：fetch 的唯一允许位置（工单 #26 请求封装层）。路径后缀匹配。 */
export const FETCH_WRAPPER_SUFFIX = 'src/lib/api/http.ts';

/** 规则4：共享浮层/悬停提示原语的目录（工单 #28 落地）。路径片段匹配。 */
export const OVERLAY_PRIMITIVE_PATH = 'src/lib/ui/';

/** 规则5：整个目录豁免——旧版特征测试只能绑旧前端现有选择器（spec #18 路由切换门槛第 1 条）。 */
export const E2E_LEGACY_DIR = 'tests/legacy/';

/**
 * 规则5：目录豁免之外的逐文件豁免。
 * 这些 spec 测的是旧前端页面、绑旧选择器；等对应路由迁移时改写为新前端 spec，
 * 届时从本清单删除（spec #18：theme/uifont 在 Phase 1 改写）。
 */
export const E2E_EXEMPT_FILES = [
  'tests/boot.spec.ts',
  'tests/theme.spec.ts',
  'tests/routes.spec.ts',
  'tests/fallback-toasts.spec.ts',
  'tests/settings.spec.ts',
  'tests/uifont.spec.ts',
  'tests/ui-no-jitter.spec.ts',
];

/**
 * 规则5：壳契约钩子允许清单——壳契约钉死的元素 id / id+类 / body|html 状态类，
 * 任何 spec（含新前端 spec）都允许使用（spec #18「接缝 A：壳契约 spec」与
 * CONTRACTS.md #27 的契约钩子表）。清单是「选择器精确匹配」而非「类名匹配」：
 * `.show` 单独出现仍被拒绝，`#toast.show` 才被放行。
 */
export const CONTRACT_HOOK_SELECTORS = [
  '#bootMask',
  '#bootMask.hide',
  '#bootText',
  '#toast',
  '#toast.show',
  'body.booting',
  '#winClose',
  '#ctbClose',
  '#ctbMin',
  '#ctbMax',
  'html.stale-hover',
  'html.snap-hover',
  '.stale-hover',
  '.snap-hover',
];

/** 契约钩子允许清单的出处说明（写进报错信息）。 */
export const CONTRACT_HOOK_DOC =
  '契约钩子白名单见 frontend/eslint-rules/shared.mjs（spec #18「接缝 A」/ CONTRACTS.md #27）';

/** 规则5 行内豁免标记（必须带括号理由）；行注释=豁免本行，块注释 begin/end=豁免区间。 */
export const E2E_MARKER = 'qing-e2e-class-allow';
export const E2E_MARKER_BEGIN = `${E2E_MARKER}-begin`;
export const E2E_MARKER_END = `${E2E_MARKER}-end`;

/** 归一化路径（正斜杠；绝对路径与 repo 根相对路径统一按「片段/后缀」匹配）。 */
export function normPath(p) {
  return String(p).replaceAll('\\', '/');
}

/** 是否落在共享原语目录（规则4）/ 请求封装层（规则3）等路径判定的公共实现。 */
export function pathIncludes(p, fragment) {
  const n = normPath(p);
  return n === fragment || n.startsWith(fragment) || n.includes(`/${fragment}`) || n.includes(fragment);
}

export function pathEndsWith(p, suffix) {
  return normPath(p).endsWith(suffix);
}
