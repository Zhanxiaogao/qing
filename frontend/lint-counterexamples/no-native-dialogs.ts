// ============================================================
// 规则1 反例：qing/no-native-dialogs —— 原生 alert/confirm/prompt 的各种形态。
// 本文件必须始终被拒绝（npm run lint:counterexamples 钉住）。
// 规范依据：（确认统一走共享确认原语，禁原生三件套）、
// 编码规范（手写 alert() 是典型反例）。
// 本目录不参与构建、tsconfig 与常规 lint（eslint.config.js ignores）。
// ============================================================

export function bad() {
  alert('保存成功');
  const ok = confirm('确认删除？');
  const name = prompt('请输入名称', '');
  window.alert('x');
  window.confirm('y');
  globalThis.prompt('z');
  void ok;
  void name;
}

// 允许：局部函数遮蔽全局（作用域解析后不是原生弹窗），规则不得误报。
export function localShadowConfirm(confirm: () => boolean): boolean {
  return confirm();
}
