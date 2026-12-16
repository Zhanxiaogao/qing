// ============================================================
// 规则4：qing/no-self-overlay —— 共享原语之外禁自建浮层、禁自挂「点外关闭」监听。
//
// 规范依据：（「任何弹出式浮层只登记进统一浮层
// 管理（旧前端 LAYER），严禁自建 document/window 级 mousedown/click/pointerdown
// 点外关闭监听」；互斥/点外关闭/模态锁定/Esc 层序/滚动失焦关闭由共享原语一次
// 给齐）。新前端的共享原语目录是 frontend/src/lib/ui/（工单 #28 落地）。
//
// 选定的可检查启发式（frontend/src/**，src/lib/ui/ 之下豁免）：
// 捕捉——
// a) document / document.body / document.documentElement 上的
//    pointerdown|mousedown|click|touchstart 监听（capture 与否都算：
//    这是「点外关闭」的实现惯用法；文档见 UI-右键菜单与浮层规范）；
// b) document.body / document.documentElement 的 appendChild/append（自挂浮层到根）；
// c) Svelte 组件 <style> 块里的 position: fixed 声明；
// d) 模板内联样式 position:fixed（style="…" 属性与 style:position="fixed" 指令）。
// 不捕捉（已知盲区，评审时人工看）——
// - window 级监听（点外关闭少用，误报面大）；
// - 非 pointer 类的 document 监听（keydown/scroll/resize 等）；
// - position: absolute / sticky 的弹出物、单独的 z-index（噪声太大：
//   全局样式表 styles/*.css 与普通下拉都在用，不属于「浮层」铁律）；
// - src/styles/*.css 全局样式表（#26 设计令牌基线，如 boot.css 的启动遮罩）；
// - 动态值形态 style:position={expr}；
// - 通过展开属性间接传入 style/title 的场景。
// ============================================================
import { OVERLAY_PRIMITIVE_PATH, pathIncludes } from '../shared.mjs';

const OUTSIDE_EVENT_NAMES = new Set(['pointerdown', 'mousedown', 'click', 'touchstart']);

/** 接收者是否是 document 根系（document / document.body / document.documentElement） */
function isDocumentRootReceiver(objectNode) {
  if (objectNode.type === 'Identifier' && objectNode.name === 'document') return true;
  if (objectNode.type === 'MemberExpression' && !objectNode.computed) {
    const obj = objectNode.object;
    const prop = objectNode.property;
    if (obj.type === 'Identifier' && obj.name === 'document' && prop.type === 'Identifier') {
      return prop.name === 'body' || prop.name === 'documentElement';
    }
  }
  return false;
}

export default {
  meta: {
    type: 'problem',
    docs: {
      description:
        '共享原语（frontend/src/lib/ui/）之外禁自建浮层与自挂点外关闭监听',
    },
    schema: [],
    messages: {
      outsideListener:
        'document 级 {{name}} 监听是「点外关闭」惯用法：浮层与点外关闭统一走共享原语 frontend/src/lib/ui/。',
      bodyAppend:
        '不要把元素直接挂到 document 根（自建浮层惯用法）：浮层统一走共享原语 frontend/src/lib/ui/。',
      fixedOverlay:
        '自建浮层样式 position:fixed：浮层统一走共享原语 frontend/src/lib/ui/（全局样式表 styles/*.css 与共享原语内不受限）。',
    },
  },
  create(context) {
    if (pathIncludes(context.filename ?? context.getFilename(), OVERLAY_PRIMITIVE_PATH)) return {};
    const sourceCode = context.sourceCode ?? context.getSourceCode();

    return {
      CallExpression(node) {
        const callee = node.callee;
        if (
          callee.type !== 'MemberExpression' ||
          callee.computed ||
          callee.property.type !== 'Identifier'
        ) {
          return;
        }
        // a) document 系点外关闭监听
        if (callee.property.name === 'addEventListener' && isDocumentRootReceiver(callee.object)) {
          const ev = node.arguments[0];
          if (ev && ev.type === 'Literal' && OUTSIDE_EVENT_NAMES.has(String(ev.value))) {
            context.report({
              node,
              messageId: 'outsideListener',
              data: { name: String(ev.value) },
            });
          }
          return;
        }
        // b) 自挂浮层到根
        if (
          (callee.property.name === 'appendChild' || callee.property.name === 'append') &&
          callee.object.type === 'MemberExpression' &&
          !callee.object.computed &&
          isDocumentRootReceiver(callee.object)
        ) {
          context.report({ node, messageId: 'bodyAppend' });
        }
      },
      // c) <style> 块：对整段样式文本扫描 position:fixed
      'Program:exit'(node) {
        const filename = context.filename ?? context.getFilename();
        if (!filename.endsWith('.svelte')) return;
        const text = sourceCode.getText(node) ?? sourceCode.text;
        const styleRe = /<style[^>]*>([\s\S]*?)<\/style>/gi;
        let m;
        while ((m = styleRe.exec(text)) !== null) {
          const offset = m.index + m[0].indexOf(m[1]);
          const before = text.slice(0, offset);
          const baseLine = before.split('\n').length;
          const re = /position\s*:\s*fixed/gi;
          let hit;
          while ((hit = re.exec(m[1])) !== null) {
            const line = baseLine + m[1].slice(0, hit.index).split('\n').length - 1;
            context.report({
              loc: { line, column: 0 },
              messageId: 'fixedOverlay',
            });
          }
        }
      },
      // d) 内联样式
      SvelteAttribute(node) {
        const key = node.key;
        if (!key || key.type !== 'SvelteName' || key.name !== 'style') return;
        if (!Array.isArray(node.value)) return;
        const text = node.value
          .map((v) => (v.type === 'SvelteLiteral' ? String(v.value) : ''))
          .join('');
        if (/position\s*:\s*fixed/i.test(text)) {
          context.report({ node, messageId: 'fixedOverlay' });
        }
      },
      SvelteStyleDirective(node) {
        const key = node.key;
        const name = key && (key.name?.name ?? key.name);
        if (name !== 'position') return;
        const value = node.value;
        const text =
          Array.isArray(value)
            ? value.map((v) => (v.type === 'SvelteLiteral' ? String(v.value) : '')).join('')
            : '';
        if (/fixed/i.test(text)) {
          context.report({ node, messageId: 'fixedOverlay' });
        }
      },
    };
  },
};
