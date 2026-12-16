// ============================================================
// 规则1：qing/no-native-dialogs —— 禁用原生 alert / confirm / prompt。
//
// 规范依据：（「确认对话框统一调用共享确认原语，
// 禁原生 alert/confirm/prompt」）、编码规范（手写 alert() 为典型反例）。
// 新前端里的对应出口是共享原语（frontend/src/lib/ui/，工单 #28）：反馈走 toast，
// 确认走共享确认框。
//
// 捕捉：
// - 裸调用/引用 alert(…) / confirm(…) / prompt(…)（作用域内未定义这些名字时）；
// - window.alert / window.confirm / window.prompt 与 globalThis / self / global 同型。
// 不捕捉：
// - 局部函数/参数遮蔽了这些名字（作用域解析后不是原生弹窗）；
// - 字符串里出现这些词（不是调用）。
// ============================================================

const NATIVE_DIALOG_NAMES = new Set(['alert', 'confirm', 'prompt']);
const GLOBAL_OBJECTS = new Set(['window', 'globalThis', 'self', 'global', 'top', 'parent', 'frames']);

function isGlobalObjectNode(node) {
  return node.type === 'Identifier' && GLOBAL_OBJECTS.has(node.name);
}

export default {
  meta: {
    type: 'problem',
    docs: {
      description: '禁用原生 alert/confirm/prompt（统一走共享确认原语与 toast）',
    },
    schema: [],
    messages: {
      nativeDialog:
        '禁用原生 {{name}}()：确认走共享确认原语，反馈走共享 toast（frontend/src/lib/ui/）。',
      nativeDialogRef: '禁用原生 {{name}}：不要把原生弹窗函数当值传递。',
    },
  },
  create(context) {
    const sourceCode = context.sourceCode ?? context.getSourceCode();

    /** 作用域链上是否存在名为 name 的本地绑定（有 = 不是原生弹窗） */
    function locallyDefined(node, name) {
      let scope = sourceCode.getScope ? sourceCode.getScope(node) : context.getScope();
      while (scope) {
        if (scope.variables.some((v) => v.name === name && v.defs.length > 0)) return true;
        scope = scope.upper;
      }
      return false;
    }

    return {
      CallExpression(node) {
        const callee = node.callee;
        // 裸调用：alert(...) / confirm(...) / prompt(...)
        if (callee.type === 'Identifier' && NATIVE_DIALOG_NAMES.has(callee.name)) {
          if (locallyDefined(callee, callee.name)) return;
          context.report({
            node: callee,
            messageId: 'nativeDialog',
            data: { name: callee.name },
          });
          return;
        }
        // 成员调用/引用：window.alert / globalThis.confirm / self.prompt …
        if (
          callee.type === 'MemberExpression' &&
          !callee.computed &&
          callee.property.type === 'Identifier' &&
          NATIVE_DIALOG_NAMES.has(callee.property.name) &&
          isGlobalObjectNode(callee.object)
        ) {
          context.report({
            node: callee.property,
            messageId: 'nativeDialog',
            data: { name: callee.property.name },
          });
        }
      },
    };
  },
};
