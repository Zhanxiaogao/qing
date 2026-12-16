// ============================================================
// Toast 全局单例（工单 #28）。
// 移植自旧前端 web/js/toast_search_save.js:1-47（toast / hideToast），语义逐条对应：
// - 全局单例 #toast（data-testid=toast），用 .show 类切换显隐；
// - 普通 toast 不阻挡下层操作（CSS pointer-events:none，无遮罩）；
// - 自动隐藏时长：opts.ms 或（有动作按钮 ? 3000 : 1800）ms；
// - 「动作期间暂停消失」：到点时若动作按钮处于 focus 或 hover 则重排；按钮
//   mouseenter/focus 清定时器、mouseleave/blur 重新 arm；
// - 「替换后的提示不受旧回调影响」：token 双重校验（同 text 同 label 只换 callback）；
// - 动作按钮 .t-act（data-testid=toast-action）：点击触发回调后收起；
// - 内容纯 textContent，不渲染 HTML。
// 入口启动时 mountToast() 挂载；toast() 兜底懒创建（比旧前端的「无元素静默丢弃」
// 更稳：新前端入口粒度下漏挂载不应表现为静默丢消息）。
// ============================================================

export interface ToastAction {
  label: string;
  onClick: () => void;
}

export interface ToastOptions {
  /** 自定义展示时长（ms）；默认：有动作按钮 3000，否则 1800 */
  ms?: number;
  /** 动作按钮（如导出后的「打开文件夹」） */
  act?: ToastAction;
}

interface ToastToken {
  text: string;
  label: string;
  callback: (() => void) | undefined;
  fired: boolean;
}

let el: HTMLDivElement | null = null;
let timer: ReturnType<typeof setTimeout> | null = null;
let token: ToastToken | null = null;

function toastEl(): HTMLDivElement {
  if (el && el.isConnected) return el;
  const hit = document.getElementById('toast');
  const t = (hit as HTMLDivElement | null) ?? document.createElement('div');
  if (!hit) {
    t.id = 'toast';
    t.className = 'toast'; // 基础样式（fixed 定位 / pointer-events:none）都挂在 .toast 上
    t.setAttribute('data-testid', 'toast');
    document.body.appendChild(t);
  } else if (!t.classList.contains('toast')) {
    t.classList.add('toast');
  }
  el = t;
  return t;
}

function hasHoverOrFocus(t: HTMLDivElement): boolean {
  const b = t.querySelector('.t-act');
  if (!b) return false;
  return document.activeElement === b || b.matches(':hover');
}

function arm(t: HTMLDivElement, ms: number): void {
  if (timer) clearTimeout(timer);
  timer = setTimeout(function run() {
    if (hasHoverOrFocus(t)) {
      arm(t, ms); // 动作期间暂停消失
      return;
    }
    hideToast();
  }, ms);
}

/** 收起当前 toast（清定时器、作废 token、禁用动作按钮、移除 .show） */
export function hideToast(): void {
  const t = toastEl();
  if (timer) {
    clearTimeout(timer);
    timer = null;
  }
  token = null;
  const action = t.querySelector('.t-act');
  if (action && action instanceof HTMLButtonElement) action.disabled = true;
  t.classList.remove('show');
}

/** 入口启动调用：挂载单例（幂等；元素常驻、默认隐藏） */
export function mountToast(): void {
  toastEl();
}

/**
 * 显示全局 toast（与旧前端 toast(msg, opts) 同签名语义）。
 * 同 text 同 label 且正显示 ⇒ 只换 callback 并重排定时器；否则整条重建。
 */
export function toast(msg: string, opts?: ToastOptions): void {
  const t = toastEl();
  const act = opts?.act;
  const label = act && act.label ? String(act.label) : '';
  const callback = act?.onClick;
  const text = String(msg == null ? '' : msg);
  const ms = opts?.ms || (label ? 3000 : 1800);
  if (token && t.classList.contains('show') && token.text === text && token.label === label) {
    token.callback = callback;
    if (!hasHoverOrFocus(t)) arm(t, ms);
    return;
  }
  if (timer) {
    clearTimeout(timer);
    timer = null;
  }
  token = { text, label, callback, fired: false };
  const cur = token;
  t.textContent = '';
  const sp = document.createElement('span');
  sp.textContent = text;
  t.appendChild(sp);
  if (label) {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 't-act';
    b.setAttribute('data-testid', 'toast-action');
    b.textContent = label;
    b.onclick = () => {
      if (cur.fired || token !== cur) return;
      cur.fired = true;
      b.disabled = true;
      hideToast();
      try {
        if (typeof cur.callback === 'function') cur.callback();
      } catch {
        /* 回调异常不外抛（旧前端 try/catch 同语义） */
      }
    };
    b.onmouseenter = b.onfocus = () => {
      if (token === cur && timer) {
        clearTimeout(timer);
        timer = null;
      }
    };
    b.onmouseleave = b.onblur = () => {
      if (token === cur && document.activeElement !== b && !b.matches(':hover')) arm(t, ms);
    };
    t.appendChild(b);
  }
  t.classList.add('show');
  arm(t, ms);
}
