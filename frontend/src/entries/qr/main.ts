// ============================================================
// /qr 入口挂载脚本（工单 #26；#28 壳钩子与原语挂载；#29 跨窗口同步）。
//
// 启动序列（与旧前端 initQRWindow 同构）：
//   scriptStart（模块解析）→ 挂载应用（遮罩之下，遮罩淡出时内容已就绪）
//   → boot()：initStart → 动效档位归档 → 本地主题（含强调色派生，避免闪烁）
//   → /api/theme 校正 → hideBootMask（加 .hide 淡出 → 下一帧移除 body.booting）
//   → 首帧（requestAnimationFrame）打 firstPaint 并上报 /api/boot-mark。
// 动效档位的「先类后档」两段式：qr.html 内联脚本先预置类，bootMotion() 归档。
// ============================================================
import { mount } from 'svelte';
// 样式引入顺序即层叠顺序：字体声明 → 令牌 → 代码配色 → 基线 → 启动遮罩
import '../../styles/fonts.css';
import '../../styles/tokens.css';
import '../../styles/codethemes.css';
import '../../styles/base.css';
import '../../styles/boot.css';
// 共享 UI 原语（工单 #28）：子窗标题栏外壳 / 悬停抑制 / 悬停提示 / Toast
import '../../styles/primitives.css';
import { bootMarkFirstPaintAndFlush, hideBootMask, markBoot } from '../../lib/boot';
import { bindLocaleSync, bootLocale, t } from '../../lib/i18n.svelte';
import { bindMotionSync, bootMotion } from '../../lib/motion';
import { bindThemeSync, bootTheme } from '../../lib/theme';
import { installStaleHover } from '../../lib/ui/stale-hover';
import { mountTip } from '../../lib/ui/tip';
import { mountToast } from '../../lib/ui/toast';
import App from './App.svelte';

markBoot('scriptStart');

// 首帧打点 + 一次性上报（rAF 注册在解析期，与旧前端 core_icons_state.js 同位）
bootMarkFirstPaintAndFlush();

// 壳契约页面钩子（工单 #28）：悬停抑制（window.__qingStaleHover）、悬停提示单例、
// Toast 单例。与旧前端 init 的 mountTooltips 同位：必须早于业务挂载，
// 壳 Eval 与业务代码随时可能调用。
installStaleHover();
mountTip();
mountToast();

// 遮罩之下挂应用：淡出时内容已就绪（启动遮罩只盖住这一小段时间）
mount(App, { target: document.body });

async function boot(): Promise<void> {
  markBoot('initStart');
  bootMotion();
  bindMotionSync(); // 档位跨窗口实时跟随（#29）
  await bootLocale();
  const bootText = document.getElementById('bootText');
  if (bootText) bootText.textContent = t('boot.starting');
  bindLocaleSync();
  await bootTheme();
  bindThemeSync(); // 启动序列完成后再接管主题 / 强调色 / 配色 / 字体的实时同步（#29）
  hideBootMask();
}

void boot();
