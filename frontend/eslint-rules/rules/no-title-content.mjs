// ============================================================
// 规则2：qing/no-title-content —— 禁用 title 属性承载内容值。
//
// 规范依据：（「严禁把动态值或完整内容写入原生 title
// 属性（.title = ... / title="${...}" / setAttribute('title', ...)」；lint 项
// title_dynamic；典型反例 <td title="${url}">、el.title = row.url、
// el.setAttribute('title', v)）。悬停提示统一走共享悬停提示原语
// （旧前端 #rcTip；新前端 frontend/src/lib/ui/，工单 #28）。
//
// 捕捉：
// - Svelte 模板里的 title 属性带静态文案（title="…"）或动态值（title={…}）；
//   空 title=""（无内容）不拦；
// - 脚本里 el.title = … 赋值（document.title / window 上的文档标题除外）；
// - el.setAttribute('title', …)（首参为字面量 'title' 时）。
// 不捕捉（均为文档标题机制，非悬停提示）：
// - <title> 元素（<svelte:head><title>…</title></svelte:head> 与入口 HTML 的 <title>）；
// - document.title = …；
// - 组件 prop 同名（<ChildTitleBar title="二维码" />）：title 是组件入参、
//   不是 HTML title 属性——首字母大写或带点（Foo.Bar）的标签是组件；
// - 经展开属性（{...obj}）间接传入 title 键（静态分析不可靠，文档为已知盲区）。
// ============================================================

function attrNameIs(key, name) {
  // svelte-eslint-parser：SvelteAttribute.key = { type: 'SvelteName', name: string }
  return key && key.type === 'SvelteName' && key.name === name;
}

/** 父标签是否 Svelte 组件（首字母大写或带点，如 <ChildTitleBar> / <Foo.Bar>） */
function isComponentElement(node) {
  let el = node.parent;
  if (el && el.type === 'SvelteStartTag') el = el.parent; // 属性挂在 startTag 上
  if (!el || el.type !== 'SvelteElement') return false;
  const name = el.name;
  if (!name) return false;
  if (typeof name === 'string') return /^[A-Z.]/.test(name) || name.includes('.');
  // DOM 元素名是 SvelteName（小写字面量）；组件名是表达式类节点（Identifier 等）
  const raw = typeof name.name === 'string' ? name.name : '';
  return /^[A-Z.]/.test(raw) || raw.includes('.') || name.type !== 'SvelteName';
}

/** title 属性的值是否承载了内容（任一非空字面量或任何表达式） */
function attrCarriesContent(value) {
  if (!Array.isArray(value)) return false;
  return value.some((v) => {
    if (v.type === 'SvelteLiteral') return String(v.value).trim().length > 0;
    // SvelteMustacheTag：title={expr} 一律算承载内容
    if (v.type === 'SvelteMustacheTag') return true;
    return false;
  });
}

export default {
  meta: {
    type: 'problem',
    docs: {
      description: '禁用 title 属性承载内容；提示统一走共享悬停提示',
    },
    schema: [],
    messages: {
      titleAttr:
        'title 属性承载内容：提示统一走共享悬停提示原语，不要写原生 title。',
      titleProp:
        '禁止 .title = … 承载内容：走共享悬停提示原语（document.title 文档标题除外）。',
      titleSetAttr:
        "禁止 setAttribute('title', …)：走共享悬停提示原语。",
    },
  },
  create(context) {
    return {
      // 模板：title="…"/title={…}
      SvelteAttribute(node) {
        if (!attrNameIs(node.key, 'title')) return;
        if (isComponentElement(node)) return; // 组件 prop 不是 HTML title 属性
        if (attrCarriesContent(node.value)) {
          context.report({ node, messageId: 'titleAttr' });
        }
      },
      // 脚本：el.title = …（仅左侧写入，不拦右侧读取如 x = el.title）
      'AssignmentExpression > MemberExpression.left'(node) {
        if (
          node.computed === false &&
          node.property.type === 'Identifier' &&
          node.property.name === 'title' &&
          node.object.type === 'Identifier' &&
          node.object.name !== 'document'
        ) {
          context.report({ node: node.property, messageId: 'titleProp' });
        }
      },
      // 脚本：el.setAttribute('title', …)
      CallExpression(node) {
        const callee = node.callee;
        if (
          callee.type === 'MemberExpression' &&
          !callee.computed &&
          callee.property.type === 'Identifier' &&
          callee.property.name === 'setAttribute' &&
          node.arguments.length >= 2 &&
          node.arguments[0].type === 'Literal' &&
          node.arguments[0].value === 'title'
        ) {
          context.report({ node, messageId: 'titleSetAttr' });
        }
      },
    };
  },
};
