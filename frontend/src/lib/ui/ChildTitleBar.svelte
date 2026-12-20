<script lang="ts">
  // 子窗标题栏外壳（工单 #28；壳契约义务）。移植自旧前端 index.html:40-106 +
  // caption_theme_edx.js childTitleBarInit（:949-1009），语义逐条对应：
  // - 标题为纯展示，与「有没有桌面壳」无关（旧前端注释：必须在壳判断之前做）；
  // - 窗口按钮按桥函数逐个渲染（调用时探测；有意差异：无壳不渲染没有功能的按钮，
  //   旧前端按钮常驻 DOM 但不绑事件）。mac 壳导航完成后才注入 ⇒ 200ms × 25 轮询
  //   （约 5s 后放弃 = 浏览器环境，与旧前端 initTitleBar 同口径）；
  // - 最大化状态同步：图标（最大化方框 / 还原双框）+ data-tip「最大化 / 还原」+
  //   aria-label；初始查一次，之后 600ms 轮询（任务栏 / Aero Snap / Win+方向键也会改状态，
  //   document.hidden 时停）；
  // - 提示不落原生 title（#27 铁律）：改挂共享悬停提示的 data-tip（与旧前端
  //   adoptTitle 后的等效形态一致；#30 验收列的两处有意差异之一）。
  import { t } from '../i18n.svelte';
  import { hasMacShell, hasShellFn, shellWindow } from '../shell';
  import { bindCaptionGestures, installSnapHover } from './caption';

  let { title }: { title: string } = $props();

  let barEl: HTMLElement | null = $state(null);
  let maxEl: HTMLElement | null = $state(null);

  // 窗口按钮渲染开关（桥函数逐个探测，缺失 ⇒ 不渲染）
  let showMin = $state(false);
  let showMax = $state(false);
  let showClose = $state(false);
  let isMacShell = $state(false);

  // 最大化状态（winIsMaximized 最近一次结果；初始 false ⇒ 图标与提示为「最大化」）
  let maximized = $state(false);

  async function syncMaxState(): Promise<void> {
    const z = await shellWindow.isMaximized();
    if (z === null) return; // 无壳（函数缺失）：跳过同步，不覆盖当前图标态
    maximized = z;
  }

  function onMaxClick(): void {
    void shellWindow
      .toggleMaximize()
      .then(() => {
        setTimeout(() => {
          void syncMaxState();
        }, 0);
      })
      .catch(() => {});
  }

  // 手势绑定随按钮渲染重挂（mac 预设按钮后出现）；解绑由 effect 清理负责
  $effect(() => {
    const bar = barEl;
    if (!bar) return;
    void showMin;
    void showClose;
    const max = showMax ? maxEl : null;
    return bindCaptionGestures(bar, max, () => {
      void syncMaxState();
    });
  });

  $effect(() => {
    installSnapHover(() => (showMax ? maxEl : null));
  });

  $effect(() => {
    // 桥函数探测循环（mac 壳注入晚于页面脚本；全部到齐或 25 次后停）
    let tries = 0;
    const probe = (): void => {
      showMin = hasShellFn('winMinimize');
      showMax = hasShellFn('winToggleMaximize');
      showClose = hasShellFn('winClose');
      isMacShell = hasMacShell() || document.documentElement.classList.contains('mac-shell');
      if ((showMin && showMax && showClose) || isMacShell || ++tries > 25) clearInterval(probeTimer);
    };
    const probeTimer = setInterval(probe, 200);
    probe();
    void syncMaxState();
    // 最大化状态轮询（document.hidden 时停，与旧前端同口径）
    const pollTimer = setInterval(() => {
      if (!document.hidden) void syncMaxState();
    }, 600);
    return () => {
      clearInterval(probeTimer);
      clearInterval(pollTimer);
    };
  });

  const maxTip = $derived(maximized ? t('window.restore') : t('window.maximize'));

  // 图标切换走 toggleAttribute（旧前端 syncMaxState 同款；Svelte 的 svg 属性类型不认
  // hidden，初始态也由这里在首帧前落：effect 在 DOM 更新后、浏览器绘制前冲刷）
  let icMax: SVGElement | null = $state(null);
  let icRest: SVGElement | null = $state(null);
  $effect(() => {
    icMax?.toggleAttribute('hidden', maximized);
    icRest?.toggleAttribute('hidden', !maximized);
  });
</script>

<div id="childTitleBar" class:mac-shell={isMacShell} data-testid="title-bar" bind:this={barEl}>
  <div class="ctb-nm">
    <img class="ctb-ico" src="/favicon.ico" alt="" draggable="false" />
    <span class="ctb-title" data-testid="title-text">{title}</span>
  </div>
  <div class="ctb-win">
    {#if showMin}
      <button
        class="ctb-btn"
        id="ctbMin"
        type="button"
        tabindex="-1"
        data-tip={t('window.minimize')}
        aria-label={t('window.minimize')}
        data-testid="win-min"
        onclick={() => void shellWindow.minimize()}
      >
        <svg width="11" height="11" viewBox="0 0 12 12"
          ><path d="M2 6h8" stroke="currentColor" stroke-width="1.1"
        /></svg
        >
      </button>
    {/if}
    {#if showMax}
      <button
        class="ctb-btn"
        id="ctbMax"
        type="button"
        tabindex="-1"
        data-tip={maxTip}
        aria-label={maxTip}
        data-testid="win-max"
        bind:this={maxEl}
        onclick={onMaxClick}
      >
        <svg width="11" height="11" viewBox="0 0 12 12" data-testid="icon-maximize" bind:this={icMax}>
          <rect x="2.6" y="2.6" width="6.8" height="6.8" fill="none" stroke="currentColor" stroke-width="1.1"
          />
        </svg>
        <svg width="11" height="11" viewBox="0 0 12 12" data-testid="icon-restore" bind:this={icRest}>
          <path d="M3.6 1.8h6.6v6.6" fill="none" stroke="currentColor" stroke-width="1.1" />
          <rect x="1.8" y="3.6" width="6.6" height="6.6" fill="none" stroke="currentColor" stroke-width="1.1" />
        </svg>
      </button>
    {/if}
    {#if showClose}
      <button
        class="ctb-btn ctb-close"
        id="ctbClose"
        type="button"
        tabindex="-1"
        data-tip={t('window.close')}
        aria-label={t('window.close')}
        data-testid="win-close"
        onclick={() => void shellWindow.close()}
      >
        <svg width="11" height="11" viewBox="0 0 12 12"
          ><path d="M2.4 2.4l7.2 7.2M9.6 2.4l-7.2 7.2" fill="none" stroke="currentColor" stroke-width="1.1"
        /></svg
        >
      </button>
    {/if}
  </div>
</div>

<style>
  #childTitleBar.mac-shell {
    padding-left: 78px;
  }
  #childTitleBar.mac-shell .ctb-ico {
    display: none;
  }
</style>
