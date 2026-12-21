/// <reference types="vite/client" />

/* 让 tsc --noEmit 认识 .svelte 模块导入（svelte-check 走 svelte2tsx 的真实解析，
   两者互不冲突——语言服务优先解析真实文件）。 */
declare module '*.svelte' {
  import type { Component } from 'svelte';
  const component: Component<Record<string, never>>;
  export default component;
}

/* 壳 Eval 会调用的页面全局钩子（工单 #28；lib/ui 安装，壳用可选链调用）。
   窗口控制函数（winClose 等）不在此声明：封装层按 `typeof window.*` 调用时探测，
   不给它们静态类型以免诱导裸调用（见 src/lib/shell.ts）。 */
interface Window {
  /** 壳在贴靠布局弹出 / 收起时 Eval 调用（lib/ui/caption.ts installSnapHover） */
  setCaptionSnapHover?: (active: boolean) => void;
  /** 壳在隐藏窗口前 Eval 调用的悬停抑制置位（lib/ui/stale-hover.ts） */
  __qingStaleHover?: () => void;
  /** 壳在退出遮罩 Eval 中调用的最小多语言翻译桥（lib/i18n.svelte.ts） */
  QI18N?: {
    t: (key: string, params?: Record<string, string | number>) => string;
    getLocale: () => string;
    getMode: () => string;
  };
}
