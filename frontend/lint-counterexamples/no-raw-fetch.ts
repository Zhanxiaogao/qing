// ============================================================
// 规则3 反例：qing/no-raw-fetch —— 请求封装层之外的 fetch。
// 本文件必须始终被拒绝（npm run lint:counterexamples 钉住）。
// 规范依据：spec #18「治理：把规范的铁律写成 lint」（fetch 只允许出现在
// 请求封装层，保证写请求统一带 JSON 头、统一处理错误）；工单 #26 的请求
// 封装层是 frontend/src/lib/api/http.ts。
// 本目录不参与构建、tsconfig 与常规 lint（eslint.config.js ignores）。
// ============================================================

export async function bad() {
  const res = await fetch('/api/x');
  const viaWindow = await window.fetch('/api/y');
  const viaGlobal = await globalThis.fetch('/api/z');
  window.fetch = wrapped;
  const handler = fetch;
  void res;
  void viaWindow;
  void viaGlobal;
  void handler;
}

// 允许：请求封装层（路径判定 frontend/src/lib/api/http.ts）内的 fetch 不报。
export async function wrapperGood() {
  return fetch('/api/x');
}
