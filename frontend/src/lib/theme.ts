// ============================================================
// 主题 / 强调色应用与跨窗口同步（#26 启动口径 + #29 实时同步）。
//
// 移植自旧前端 web/js/rules_rewrite_editor.js:1864-2193（applyThemeEffective /
// applyThemeKernel / resolveTheme / applyAccent 及全套颜色算法）。算法逐字保留：
// 设计令牌一致性 e2e 对新旧页面每个变量的 computed value 逐一对比，换算法必挂
// （不能改用 color-mix() 重写派生变量）。
//
// 落点（与旧前端同构，一致性 spec 依赖）：
// - 明暗：body.light 类（暗色 = :root 默认）+ body[data-theme-mode] 行为标记；
// - 强调色：14 个派生变量写 document.body.style 内联（--accent/--accent2/--accent-text/
//   --sel/--chip*/--hit*/--accent-a15/--accent-ink/--list-sel*）；
// - 内核 /api/theme 是唯一真源：启动先读本地（避免闪烁），再用 GET /api/theme 校正；
//   启动后 bindThemeSync() 接管跨窗口实时跟随（#29：storage 事件先跟随、内核收敛兜底）。
// ============================================================
import { getJSON, postJSON } from './api/http';
import { defineSignal, stringCodec } from './xwin';

const THEME_KEY = 'qing.theme';
const ACCENT_KEY = 'qing.accent';
const ACCENT_DEFAULT = '#fcb334';

// ---------- 代码配色（bootCodeTheme / applyCodeTheme，移植自 caption_theme_edx.js:1025-1075） ----------

const CODE_THEMES = [
  'Atom One', 'Classic', 'Edge', 'Equilibrium', 'Github', 'Google',
  'Harmonic16', 'Humanoid', 'Paper Color', 'Silk', 'Stack Overflow',
  'Summer Fruit', 'Tokyo Night', 'Unikitty', 'VS Code',
];
const CODE_THEME_KEY = 'qing.codetheme';
const CODE_THEME_DEFAULT = 'Atom One';

/** 显示名 → CSS 属性值（slug：小写、空格换连字符；codethemes.css 的 30 个变量块按它命中） */
function codeThemeSlug(name: string): string {
  return String(name || '')
    .toLowerCase()
    .replace(/\s+/g, '-');
}

/** 落 body[data-codetheme]（全窗口统一；令牌色由 --hl-* 驱动，无需重绘 DOM） */
export function applyCodeTheme(name: string, persist: boolean): string {
  const norm = name === 'StackOverflow' ? 'Stack Overflow' : name;
  const nm = CODE_THEMES.includes(norm) ? norm : CODE_THEME_DEFAULT;
  document.body.setAttribute('data-codetheme', codeThemeSlug(nm));
  if (persist) {
    try {
      localStorage.setItem(CODE_THEME_KEY, nm);
    } catch {
      /* ignore */
    }
  }
  return nm;
}

/** 启动读本地代码配色并应用（同旧前端 bootCodeTheme IIFE；storage 实时监听见 bindThemeSync） */
function bootCodeTheme(): void {
  let saved: string | null = null;
  try {
    saved = localStorage.getItem(CODE_THEME_KEY);
  } catch {
    saved = null;
  }
  applyCodeTheme(saved ?? CODE_THEME_DEFAULT, false);
}

// ---------- 界面字体（applyUiFont，移植自 caption_theme_edx.js:1097-1139） ----------
// 只迁应用与持久化：设置面板的下拉（字体枚举 /api/fonts、搜索）归设置窗口迁移工单。

const UI_FONT_KEY = 'qing.uifont';
const UI_FONT_DEFAULT_STACK =
  '-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif';
const UI_FONT_SYSTEM_STACK =
  'system-ui,-apple-system,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif';

/** 字体名包成 CSS 字符串字面量（族名可能带引号/反斜杠，禁止拼接裸串；逐字同旧实现） */
function uiFontCssName(f: string): string {
  return '"' + String(f).replace(/\\/g, '\\\\').replace(/"/g, '\\"') + '"';
}

function uiFontStackFor(v: string): string | null {
  if (v === 'system') return UI_FONT_SYSTEM_STACK;
  if (v) return uiFontCssName(v) + ',' + UI_FONT_DEFAULT_STACK;
  return null; // 当前默认：移除内联覆盖，回归 CSS 现状（:root 的 --font-ui）
}

/** 应用 + 可选持久化：落 documentElement 的 --font-ui 内联（persist=false 只生效不落盘） */
export function applyUiFont(v: string, persist: boolean): string {
  const val = v == null ? '' : String(v);
  const stack = uiFontStackFor(val);
  if (stack) document.documentElement.style.setProperty('--font-ui', stack);
  else document.documentElement.style.removeProperty('--font-ui');
  if (persist) {
    try {
      localStorage.setItem(UI_FONT_KEY, val);
    } catch {
      /* ignore */
    }
  }
  return val;
}

/** 启动读本地界面字体并应用（同旧前端 bootUiFont IIFE；storage 实时监听见 bindThemeSync） */
function bootUiFont(): void {
  let saved: string | null = null;
  try {
    saved = localStorage.getItem(UI_FONT_KEY);
  } catch {
    saved = null;
  }
  applyUiFont(saved ?? '', false);
}

export type ThemeMode = 'dark' | 'light' | 'system';
export type EffectiveTheme = 'dark' | 'light';

let themeSeq = 0;

// ---------- 颜色算法（逐字移植自 rules_rewrite_editor.js:1992-2066） ----------

function hex2rgb(hex: string): number[] | null {
  let h = String(hex || '')
    .trim()
    .replace('#', '');
  if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
  if (!/^[0-9a-fA-F]{6}$/.test(h)) return null;
  return [parseInt(h.slice(0, 2), 16), parseInt(h.slice(2, 4), 16), parseInt(h.slice(4, 6), 16)];
}

function rgb2hex(r: number[]): string {
  return '#' + r.map((v) => Math.max(0, Math.min(255, Math.round(v))).toString(16).padStart(2, '0')).join('');
}

function mixRgb(top: string, base: string, alpha: number): string {
  const t = hex2rgb(top);
  const b = hex2rgb(base);
  if (!t || !b) return top;
  return rgb2hex(t.map((v, i) => v * alpha + b[i] * (1 - alpha)));
}

/** k>0 提亮、k<0 压暗 */
function shade(hex: string, k: number): string {
  const c = hex2rgb(hex);
  if (!c) return hex;
  return rgb2hex(c.map((v) => (k >= 0 ? v + (255 - v) * k : v * (1 + k))));
}

/** WCAG 相对亮度与对比度（宽松保原色自适应：避免浅色模式下对蓝/紫/红/青等做二次加深） */
function relLum(rgb: number[]): number {
  const ch = (v: number): number => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * ch(rgb[0]) + 0.7152 * ch(rgb[1]) + 0.0722 * ch(rgb[2]);
}

function contrastRatio(a: number[], b: number[]): number {
  const la = relLum(a);
  const lb = relLum(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

function rgb2hsl(rgb: number[]): [number, number, number] {
  const r = rgb[0] / 255;
  const g = rgb[1] / 255;
  const b = rgb[2] / 255;
  const mx = Math.max(r, g, b);
  const mn = Math.min(r, g, b);
  const l = (mx + mn) / 2;
  if (mx === mn) return [0, 0, l];
  const d = mx - mn;
  const s = l > 0.5 ? d / (2 - mx - mn) : d / (mx + mn);
  const h =
    mx === r ? (g - b) / d + (g < b ? 6 : 0) : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return [h / 6, s, l];
}

function hsl2rgb(h: number, s: number, l: number): number[] {
  if (s === 0) {
    const v = l * 255;
    return [v, v, v];
  }
  const q = l < 0.5 ? l * (1 + s) : l + s - l * s;
  const p = 2 * l - q;
  const f = (t: number): number => {
    if (t < 0) t += 1;
    if (t > 1) t -= 1;
    if (t < 1 / 6) return p + (q - p) * 6 * t;
    if (t < 1 / 2) return q;
    if (t < 2 / 3) return p + (q - p) * (2 / 3 - t) * 6;
    return p;
  };
  return [f(h + 1 / 3) * 255, f(h) * 255, f(h - 1 / 3) * 255];
}

/**
 * 宽松保原色自适应（门槛 2.55:1）：本身清晰的颜色 100% 直出原主题色；
 * 仅对极浅/极暗色沿 HSL 轻度调亮度保色相不发褐。
 */
function adaptiveAccentText(hex: string, dark: boolean): string {
  const c = hex2rgb(hex);
  if (!c) return hex;
  const bg = dark ? [43, 43, 43] : [255, 255, 255];
  const target = 2.55;
  if (contrastRatio(c, bg) >= target) return hex;
  const hsl = rgb2hsl(c);
  const s2 = hsl[1] > 0.08 ? Math.min(1, hsl[1] * 1.08) : hsl[1];
  let lo = dark ? hsl[2] : 0.18;
  let hi = dark ? 0.92 : hsl[2];
  let best = hsl2rgb(hsl[0], s2, dark ? hi : lo);
  for (let i = 0; i < 14; i++) {
    const mid = (lo + hi) / 2;
    const cand = hsl2rgb(hsl[0], s2, mid);
    if (contrastRatio(cand, bg) >= target) {
      best = cand;
      if (dark) hi = mid;
      else lo = mid;
    } else {
      if (dark) lo = mid;
      else hi = mid;
    }
  }
  return rgb2hex(best);
}

/** 强调色当底色时，其上文字该用深色还是白色（按亮度；浅强调色→深字，避免发淡） */
function inkTextOn(hex: string): string {
  const c = hex2rgb(hex);
  if (!c) return '#1c1c1c';
  const lum = 0.299 * c[0] + 0.587 * c[1] + 0.114 * c[2];
  return lum > 150 ? '#1c1c1c' : '#ffffff';
}

// ---------- 强调色应用（applyAccent，逐字移植） ----------

/**
 * 把强调色及其派生变量落到 body 内联样式（旧前端 applyAccent 同名同值）。
 * persist=true 时写 localStorage（设置面板归后续工单；启动路径恒 false）。
 */
export function applyAccent(hex: string, persist: boolean): void {
  const c = hex2rgb(hex) ? '#' + String(hex).replace('#', '').toLowerCase() : ACCENT_DEFAULT;
  const dark = !document.body.classList.contains('light');
  const bg = dark ? '#2b2b2b' : '#ffffff';
  const accText = adaptiveAccentText(c, dark);
  const st = document.body.style;
  st.setProperty('--accent', c);
  st.setProperty('--accent2', dark ? shade(c, 0.08) : shade(c, -0.07));
  // 强调色当文字色：宽松保原色自适应（避免二次加深发黑，仅救极浅/极暗色）
  st.setProperty('--accent-text', accText);
  st.setProperty('--sel', dark ? mixRgb(c, '#2b2b2b', 0.26) : mixRgb(c, '#ffffff', 0.22));
  st.setProperty('--chipbg', mixRgb(c, bg, 0.16));
  st.setProperty('--chipbd', mixRgb(c, bg, 0.42));
  st.setProperty('--chipfg', accText);
  st.setProperty('--chipfg-deep', accText);
  st.setProperty('--hitbg', mixRgb(c, bg, 0.4));
  st.setProperty('--hitfg', dark ? '#dfdfe0' : '#575859');
  // 半透明强调色（焦点光晕这类"只要 alpha 不要叠底"的场景）
  const rgb = hex2rgb(c) ?? [252, 179, 52];
  st.setProperty('--accent-a15', 'rgba(' + rgb.join(',') + ',.15)');
  st.setProperty('--accent-a10', 'rgba(' + rgb.join(',') + ',.10)');
  const ink = inkTextOn(c);
  st.setProperty('--accent-ink', ink); // 强调色底上的文字色（菜单悬停用）
  st.setProperty('--btn-pri-solid', c);
  st.setProperty('--btn-pri-solid-hover', dark ? shade(c, 0.12) : shade(c, -0.07));
  st.setProperty('--btn-pri-solid-active', dark ? shade(c, -0.09) : shade(c, -0.14));
  st.setProperty('--btn-pri-ink', ink);
  st.setProperty('--list-sel', dark ? mixRgb(c, '#2b2b2b', 0.2) : mixRgb(c, '#ffffff', 0.13));
  st.setProperty(
    '--list-sel-press',
    dark ? mixRgb(c, '#2b2b2b', 0.24) : mixRgb(c, '#ffffff', 0.16),
  );
  st.setProperty('--list-sel-solid-press', shade(c, -0.065));
  st.setProperty('--list-sel-ink', dark ? '#f0f0f2' : '#24272c');
  st.setProperty(
    '--list-sel-ink-muted',
    dark ? 'rgba(240,240,242,.60)' : 'rgba(36,39,44,.58)',
  );
  if (persist) {
    try {
      localStorage.setItem(ACCENT_KEY, c);
    } catch {
      /* ignore */
    }
  }
}

/** 启动读本地强调色并应用（旧前端 initAccent 去掉设置面板绑定，面板归后续工单） */
function initAccent(): void {
  let saved: string | null = null;
  try {
    saved = localStorage.getItem(ACCENT_KEY);
  } catch {
    saved = null;
  }
  applyAccent(saved ?? ACCENT_DEFAULT, false);
}

// ---------- 明暗主题（resolveTheme / applyThemeEffective / applyThemeKernel / applyTheme） ----------

/** 把模式解析成实际生效的主题（system → prefers-color-scheme） */
function resolveTheme(mode: ThemeMode): EffectiveTheme {
  if (mode === 'system') {
    try {
      return window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
    } catch {
      return 'dark';
    }
  }
  return mode === 'light' ? 'light' : 'dark';
}

/**
 * 应用「已知的有效明暗 + 用户选择的模式」。
 *
 * 为什么不让每个窗口自己按 mode 再算：WebView2 的 prefers-color-scheme 不保证等于
 * Windows 的应用外观（实测：系统是浅色，子窗口却仍按深色渲染）。内核 /api/theme
 * 返回的 theme 字段是唯一真源；mode 只作「跟随系统」这类行为标记。
 *
 * 主题切换 ⇒ 底色变了，强调色的派生值必须跟着重算（initAccent 重读本地值再应用；
 * 旧前端先 applyAccent(accentNow) 再 initAccent()，净效果与本调用相同）。
 */
function applyThemeEffective(effective: EffectiveTheme, mode: ThemeMode, persist: boolean): void {
  if (mode !== 'dark' && mode !== 'light' && mode !== 'system') mode = 'dark';
  const light = effective === 'light';
  const mySeq = ++themeSeq;
  document.body.classList.toggle('light', light);
  initAccent();
  // 供 CSS 做「仅跟随系统时才有的差异表现」（如提示条）
  document.body.dataset.themeMode = mode;
  if (persist) {
    try {
      localStorage.setItem(THEME_KEY, mode);
    } catch {
      /* ignore */
    }
    // 只发 mode：有效明暗交给内核按系统外观算（前端 matchMedia 不可信），
    // 拿回返回值后再校准一次配色与窗口边框。
    postJSON<KernelTheme>('/api/theme', { mode })
      .then((j) => {
        if (mySeq !== themeSeq) return; // 期间又改过主题 ⇒ 这条回包过期
        applyThemeKernel(j);
      })
      .catch(() => {});
  }
}

export interface KernelTheme {
  /** 有效明暗（唯一真源） */
  theme?: string;
  /** 用户选择的模式（dark|light|system） */
  mode?: string;
  ok?: boolean;
}

/** 用内核返回的 {theme, mode} 校准配色（子窗口启动 / 跨窗同步 / 系统外观变化） */
export function applyThemeKernel(tj: KernelTheme): boolean {
  if (!tj) return false;
  const eff: EffectiveTheme = tj.theme === 'light' ? 'light' : 'dark';
  const mode: ThemeMode =
    tj.mode === 'light' || tj.mode === 'dark' || tj.mode === 'system' ? tj.mode : eff;
  applyThemeEffective(eff, mode, false);
  return true;
}

/** 应用一个模式（同旧前端 applyTheme）：先按 mode 就近算有效值（切过去首帧不闪） */
export function applyTheme(mode: string, persist: boolean): void {
  const m: ThemeMode = mode === 'dark' || mode === 'light' || mode === 'system' ? mode : 'dark';
  applyThemeEffective(resolveTheme(m), m, persist);
}

/** 向内核要一次有效主题并应用（启动校正 / 兜底收敛用；实时同步归工单 #29） */
export async function syncThemeFromKernel(): Promise<void> {
  const seq = themeSeq;
  try {
    const tj = await getJSON<KernelTheme>('/api/theme', { cache: 'no-store' });
    if (seq !== themeSeq) return; // 期间又改过主题 ⇒ 这条回包过期
    applyThemeKernel(tj);
  } catch {
    /* 内核不可达：保持本地主题 */
  }
}

/**
 * 启动主题序列（与旧前端 initQRWindow 同构）：
 * 先读本地 qing.theme 立即应用（含强调色派生，避免闪烁），再用 /api/theme 校正。
 * 校正失败（内核不可达）保持本地主题，不阻塞启动。代码配色与界面字体同窗口启动读本地。
 */
export async function bootTheme(): Promise<void> {
  bootCodeTheme();
  bootUiFont();
  let saved: string | null = null;
  try {
    saved = localStorage.getItem(THEME_KEY);
  } catch {
    saved = null;
  }
  if (saved) applyTheme(saved, false);
  else initAccent();
  try {
    await syncThemeFromKernel();
  } catch {
    /* 已在内部消化 */
  }
}

// ---------- 跨窗口实时同步（bindThemeSync，工单 #29；移植自旧 bindKernelThemeSync + bootUiFont/bootCodeTheme 的 storage 监听） ----------

let themeSyncBound = false;

/**
 * 接管启动后的跨窗口实时跟随（每个入口在 bootTheme 之后调用一次；幂等）：
 * · storage（其它窗口写键，真实事件）：主题先按对端值**立刻**跟随不等 HTTP（对端的
 *   POST /api/theme 可能还没落地，只走 HTTP 会停在旧主题）；system 再补内核校准。
 *   强调色 / 代码配色 / 界面字体同窗跟随。
 * · 复活（重新可见 / 聚焦）与每 3s 兜底收敛：向内核对一次有效主题——内核是唯一真源，
 *   收敛上限 3s；隐藏时不发（旧 syncIfVisible 同款闸，即「隐藏时暂停轮询」）。
 */
export function bindThemeSync(): void {
  if (themeSyncBound) return;
  themeSyncBound = true;
  defineSignal(THEME_KEY, stringCodec()).subscribe((v, cause) => {
    if (cause === 'revive') {
      void syncThemeFromKernel();
      return;
    }
    const mode = v || 'system';
    applyTheme(mode, false);
    if (mode === 'system') void syncThemeFromKernel();
  });
  defineSignal(ACCENT_KEY, stringCodec()).subscribe((_v, cause) => {
    if (cause !== 'storage') return;
    initAccent(); // 重读本地值再应用（强调色派生依赖当前明暗；同旧 initAccent）
  });
  defineSignal(CODE_THEME_KEY, stringCodec()).subscribe((v, cause) => {
    if (cause !== 'storage') return;
    applyCodeTheme(v ?? CODE_THEME_DEFAULT, false);
  });
  defineSignal(UI_FONT_KEY, stringCodec()).subscribe((v, cause) => {
    if (cause !== 'storage') return;
    applyUiFont(v ?? '', false);
  });
  setInterval(() => {
    if (document.visibilityState !== 'visible') return;
    void syncThemeFromKernel();
  }, 3000);
}
