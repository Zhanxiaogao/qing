// ============================================================
// 规则3：qing/no-raw-fetch —— fetch 只允许出现在请求封装层。
//
// 规范依据：spec #18「治理：把规范的铁律写成 lint」（「fetch 只允许出现在
// 请求封装层，保证写请求统一带 JSON 头、统一处理错误」）。请求封装层是
// 工单 #26 的 frontend/src/lib/api/http.ts（request/getJSON/postJSON/
// putJSON/patchJSON/deleteJSON）。
//
// 捕捉：
// - 裸 fetch 标识符的任何引用：调用、取值传递（const h = fetch）；
//   作用域内自有 fetch 绑定（参数/局部变量/import）不拦；
// - window.fetch / globalThis.fetch / self.fetch / global.fetch 的调用、
//   取值与重赋值（含 window['fetch']）。
// 范围：frontend/（构建源码与工程脚本）；e2e 跑在 Node/Playwright 环境、
// 有自己的请求出口（helpers/traffic.ts 等），不在本规则范围。
// 不捕捉：字符串/注释里的 'fetch' 字样；对象的非 fetch 属性。
// ============================================================
import { FETCH_WRAPPER_SUFFIX, normPath, pathEndsWith, pathIncludes } from '../shared.mjs';

const GLOBAL_OBJECTS = new Set(['window', 'globalThis', 'self', 'global']);

function isExemptPath(filename) {
  const n = normPath(filename);
  // 规则自身与反例目录里出现 fetch 字样不属于业务代码
  if (pathIncludes(n, 'eslint-rules/')) return true;
  if (pathIncludes(n, 'lint-counterexamples/')) return true;
  // 请求封装层是唯一允许位置
  return pathEndsWith(n, FETCH_WRAPPER_SUFFIX);
}

export default {
  meta: {
    type: 'problem',
    docs: {
      description: 'fetch 只允许出现在请求封装层 frontend/src/lib/api/http.ts',
    },
    schema: [],
    messages: {
      rawFetch:
        'fetch 只允许出现在请求封装层 src/lib/api/http.ts（spec #18「治理」）：请改用 getJSON/postJSON/putJSON/patchJSON/deleteJSON/request。',
      globalFetch:
        'window/globalThis.fetch 只允许出现在请求封装层 src/lib/api/http.ts（spec #18「治理」）：请改用请求封装层出口。',
    },
  },
  create(context) {
    if (isExemptPath(context.filename ?? context.getFilename())) return {};

    const sourceCode = context.sourceCode ?? context.getSourceCode();

    /** 作用域链上是否存在名为 fetch 的本地绑定（有 = 不是全局 fetch） */
    function locallyDefined(node) {
      let scope = sourceCode.getScope ? sourceCode.getScope(node) : context.getScope();
      while (scope) {
        if (scope.variables.some((v) => v.name === 'fetch' && v.defs.length > 0)) return true;
        scope = scope.upper;
      }
      return false;
    }

    return {
      Identifier(node) {
        if (node.name !== 'fetch') return;
        const parent = node.parent;
        // 属性访问里的 property（window.fetch）由 MemberExpression 分支处理
        if (parent.type === 'MemberExpression' && parent.property === node && !parent.computed) return;
        // 对象字面量键 { fetch: … }
        if (parent.type === 'Property' && parent.key === node && !parent.computed) return;
        if (locallyDefined(node)) return;
        context.report({ node, messageId: 'rawFetch' });
      },
      MemberExpression(node) {
        if (node.computed) {
          // window['fetch']
          if (
            node.property.type === 'Literal' &&
            node.property.value === 'fetch' &&
            node.object.type === 'Identifier' &&
            GLOBAL_OBJECTS.has(node.object.name)
          ) {
            context.report({ node, messageId: 'globalFetch' });
          }
          return;
        }
        if (
          node.property.type === 'Identifier' &&
          node.property.name === 'fetch' &&
          node.object.type === 'Identifier' &&
          GLOBAL_OBJECTS.has(node.object.name)
        ) {
          context.report({ node: node.property, messageId: 'globalFetch' });
        }
      },
    };
  },
};
