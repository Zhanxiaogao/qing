// ============================================================
// 规则5：qing/e2e-no-class-selector —— e2e spec 断言目标必须用
// data-testid（或 role/text），不得绑 CSS 类名。
//
// 规范依据：spec #18「Testing Decisions」（只断言外部行为：经 data-testid
// 定位的 DOM……不断言 CSS 类名）；旧版特征测试是唯一例外（只能绑旧前端
// 现有选择器，且不得改旧前端）。
//
// 豁免机制（判定口径在 shared.mjs，正式 lint 与反例校验共用）：
// ① 目录豁免：e2e/tests/legacy/ 整目录（旧版特征测试）；
// ② 逐文件豁免：shared.mjs 的 E2E_EXEMPT_FILES——测旧前端页面、绑旧选择器、
//    且在目录之外的存量 spec（boot/theme/routes/fallback-toasts/settings/
//    uifont），对应路由迁移改写时从清单删除；
// ③ 行内标记：行注释 `… // qing-e2e-class-allow(理由)` 豁免本行；
//    `/* qing-e2e-class-allow-begin(理由) */ … /* qing-e2e-class-allow-end */`
//    豁免区间（配对才生效）。理由必填——括号为空视为无效，不豁免；
//    豁免应罕见：混用新旧页面（跨窗口/令牌对照）的 spec 只对旧页面的行用。
// ④ 壳契约钩子白名单：CONTRACT_HOOK_SELECTORS 里的选择器（#bootMask、
//    #toast.show、body.booting、#bootMask.hide、#winClose、#ctbClose、
//    #ctbMin/#ctbMax、html.stale-hover/.stale-hover、html.snap-hover/.snap-hover）
//    任何 spec 都可用——壳契约钉死的元素（spec #18「接缝 A」）。白名单是
//    「选择器精确匹配」而非「类名匹配」：`.show` 单独出现仍被拒。
//
// 捕捉：locator 家族方法首参字符串字面量/无插值模板串里、方括号段之外的
// `.name` 类记号（#toast.show、body.booting、div.a.b、.x,.y 复合串逐段判）。
// 扫描的方法集：locator/click/dblclick/tap/fill/hover/check/uncheck/focus/
// waitForSelector/getAttribute/dispatchEvent/setInputFiles/selectOption/
// $/$$/$eval/$$eval/querySelector/querySelectorAll。
// 不捕捉（已知盲区，评审时人工看）：
// - toHaveClass(/x/)（类值断言——契约钩子 .hide 的现有用法走这里）；
// - page.evaluate(() => document.querySelector('.x')) 回调里的选择器；
// - 方括号段内的 [class="…"]、动态拼接的选择器、变量传入的选择器。
// ============================================================
import {
  CONTRACT_HOOK_DOC,
  CONTRACT_HOOK_SELECTORS,
  E2E_EXEMPT_FILES,
  E2E_LEGACY_DIR,
  E2E_MARKER,
  E2E_MARKER_BEGIN,
  E2E_MARKER_END,
  normPath,
  pathIncludes,
} from '../shared.mjs';

const SELECTOR_METHODS = new Set([
  'locator',
  'click',
  'dblclick',
  'tap',
  'fill',
  'hover',
  'check',
  'uncheck',
  'focus',
  'waitForSelector',
  'getAttribute',
  'dispatchEvent',
  'setInputFiles',
  'selectOption',
  '$',
  '$$',
  '$eval',
  '$$eval',
  'querySelector',
  'querySelectorAll',
]);

/** 非选择器字符串：URL / xpath / text= 等引擎前缀 */
function notACssSelector(s) {
  return /^(text=|xpath[^:]*:|\/\/|\.\/|\.\.\/|https?:|iframe=|data:|file:|~)/i.test(s.trim());
}

/** 提取方括号段之外的类记号（.name）；[data-x=".a"] 这类属性值不算 */
function classTokensOutsideBrackets(s) {
  const stripped = s.replace(/\[[^\]]*\]/g, '');
  const re = /\.(-?[A-Za-z_][A-Za-z0-9_-]*)/g;
  const tokens = [];
  let m;
  while ((m = re.exec(stripped)) !== null) tokens.push(m[1]);
  return tokens;
}

/** 逗号复合选择器：逐段 trim 后对照契约钩子白名单（精确匹配） */
function allSegmentsAllowed(selector) {
  return selector
    .split(',')
    .map((p) => p.trim())
    .every((p) => CONTRACT_HOOK_SELECTORS.includes(p));
}

/** 从注释表计算被豁免的行号集合 */
function suppressedLines(comments) {
  const suppressed = new Set();
  const open = [];
  for (const c of comments) {
    const start = c.loc.start.line;
    const end = c.loc.end.line;
    const text = c.value;
    // 区间豁免：begin…end 配对（理由必须非空）
    if (text.includes(E2E_MARKER_BEGIN)) {
      const m = text.match(new RegExp(`${E2E_MARKER_BEGIN}\\s*\\(([^)]*)\\)`));
      if (m && m[1].trim()) open.push(end);
    }
    if (text.includes(E2E_MARKER_END)) {
      if (open.length) {
        const from = open.pop();
        for (let l = from; l <= start; l++) suppressed.add(l);
      }
    }
    // 行内豁免：标记与选择器同一行（行注释；理由必须非空）
    const lineM = text.match(new RegExp(`${E2E_MARKER}\\s*\\(([^)]*)\\)`));
    if (lineM && lineM[1].trim() && start === end && !text.includes(E2E_MARKER_BEGIN)) {
      suppressed.add(start);
    }
  }
  return suppressed;
}

export default {
  meta: {
    type: 'problem',
    docs: {
      description:
        'e2e 断言目标必须 data-testid（或 role/text），不绑 CSS 类名；豁免机制见 eslint-rules/shared.mjs',
    },
    schema: [],
    messages: {
      classSelector:
        'e2e 断言目标不得绑 CSS 类名「{{selector}}」（spec #18 Testing Decisions）：用 data-testid 或 role/text 定位；{{doc}}。',
    },
  },
  create(context) {
    const filename = normPath(context.filename ?? context.getFilename());
    // ① 目录豁免：旧版特征测试
    if (pathIncludes(filename, E2E_LEGACY_DIR)) return {};
    // ② 逐文件豁免：目录外的旧页面存量 spec
    if (E2E_EXEMPT_FILES.some((f) => pathIncludes(filename, f))) return {};

    const sourceCode = context.sourceCode ?? context.getSourceCode();
    const suppressed = suppressedLines(sourceCode.getAllComments());

    return {
      CallExpression(node) {
        const callee = node.callee;
        if (
          callee.type !== 'MemberExpression' ||
          callee.computed ||
          callee.property.type !== 'Identifier' ||
          !SELECTOR_METHODS.has(callee.property.name)
        ) {
          return;
        }
        const arg = node.arguments[0];
        if (!arg) return;
        let raw;
        if (arg.type === 'Literal' && typeof arg.value === 'string') raw = arg.value;
        else if (
          arg.type === 'TemplateLiteral' &&
          arg.expressions.length === 0 &&
          arg.quasis.length === 1
        ) {
          raw = arg.quasis[0].value.cooked;
        } else return;
        if (!raw || notACssSelector(raw)) return;
        const tokens = classTokensOutsideBrackets(raw);
        if (tokens.length === 0) return;
        if (allSegmentsAllowed(raw)) return; // ④ 契约钩子白名单
        const line = arg.loc.start.line;
        if (suppressed.has(line)) return; // ③ 行内标记
        context.report({
          node: arg,
          messageId: 'classSelector',
          data: { selector: raw, doc: CONTRACT_HOOK_DOC },
        });
      },
    };
  },
};
