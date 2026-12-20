<script module lang="ts">
  // 模块级：全局互斥（同一时刻全页至多一个 QSEL 浮层开着，旧 LAYER.sync 同语义）。
  let openInstance: { close: () => void } | null = null;
  // 模块级单调递增实例前缀，避免同页多个 <Qsel> 实例发生浮层/选项 id 冲突。
  let nextUid = 0;
</script>

<script lang="ts">
  // ============================================================
  // 下拉单选原语 QSEL（工单 #30）。移植自旧前端 web/js/qsel.js + web/css/qsel.css，
  // 外观与交互逐条对应；开合动效走 #28 的动效原语（lib/ui/motion.ts）+ 共享关键帧：
  //   · 原生 <select> 留在 DOM 当真源（qsel-hidden 隐藏）：值、选项、禁用态、change
  //     事件全部由 select 承载——提交时 selectedIndex 赋值 + dispatchEvent('change')，
  //     与用户手动选一致（旧 qsCommit 同款）；
  //   · 触发器 .qsel-btn（role=combobox）+ 浮层 .qsel-pop（role=listbox，常驻 DOM、
  //     display:none 门控，旧同款——退场动画需要元素留在原地）；
  //   · 打开播 qmIn（--m-fast × --ease-enter × both）；关闭 = 业务态立即生效
  //     （摘 .on）+ qmStartLeave(pop,'menu') 挂 .qm-leaving 播 qmMenuOut
  //     （--m-exit-menu × --ease-exit × forwards，pointer-events:none）；
  //     中途重开先 qmCancelLeave 打断退场；booting 期间不播（qmStartLeave 早退，
  //     boot.css 同步硬抑制入场）；减弱档由 CSS 把绑定换到 qmFadeIn/qmFadeOut ×
  //     linear（primitives.css，只换绑定不换关键帧）；
  //   · 键盘：↑↓ 开/移、Home/End、Enter/空格 提交、Esc 开着才关（不提交）、
  //     Tab 关、首字母定位（关着直接提交）；
  //   · 关闭路径：点选项提交、点触发器切换、点外部、Esc、Tab、scroll/resize/blur
  //     （旧 LAYER onScroll/resize/blur 同语义；浮层内部滚动不算外部）。
  // 与旧前端的差异（有意，机制层面）：不做全站 prototype value 钩子与
  // MutationObserver（Svelte 声明式绑定已覆盖：值经 bind:value 双向、选项/disabled
  // 变化经响应式重渲染），不登记 LAYER（新前端无全局浮层登记表，互斥用模块级单例）。
  // ============================================================
  import { qmCancelLeave, qmStartLeave } from './motion';
  import { t } from '../i18n.svelte';

  export interface QselOption {
    value: string;
    text: string;
    disabled?: boolean;
    hidden?: boolean;
  }

  interface Props {
    options: QselOption[];
    /** 原生 select 的值（双向绑定；change 事件在提交时派发） */
    value?: string;
    disabled?: boolean;
    /** 原生 select 的 id；触发器沿用旧约定取 `${id}-qsel` */
    id?: string;
    /** 原生 select 的 data-testid（触发器/浮层/选项固定 qsel-btn / qsel-pop / qsel-item） */
    selectTestid?: string;
    ariaLabel?: string;
    /** 额外类（旧 qsSync 把 select 的语义类镜像到按钮，这里由调用方直接给触发器） */
    btnClass?: string;
    onchange?: (value: string) => void;
  }

  let { options, value = $bindable(''), disabled = false, id, selectTestid, ariaLabel, btnClass = '', onchange }: Props = $props();

  const uid = `qsel-${++nextUid}`;
  const popId = $derived(id ? `${id}-pop` : `${uid}-pop`);

  let selEl: HTMLSelectElement | null = $state(null);
  let btnEl: HTMLButtonElement | null = $state(null);
  let popEl: HTMLElement | null = $state(null);

  let open = $state(false);
  let hi = $state(-1); // 高亮行下标（rows 下标，非 option 下标）

  interface Row {
    index: number; // option 下标
    text: string;
    selected: boolean;
    disabled: boolean;
  }

  // 渲染行（旧 qsRender 口径：跳过 hidden；OPTGROUP disabled 视为行禁用——本组件
  // 不渲染 OPTGROUP，flat options）
  const rows = $derived.by<Row[]>(() => {
    const out: Row[] = [];
    for (let i = 0; i < options.length; i++) {
      const o = options[i];
      if (o.hidden) continue;
      out.push({ index: i, text: o.text, selected: options[i].value === value, disabled: !!o.disabled });
    }
    return out;
  });

  const label = $derived(rows.find((r) => r.selected)?.text ?? t('qsel.empty'));
  const usable = $derived(rows.map((r, i) => (r.disabled ? -1 : i)).filter((i) => i >= 0));

  function syncAria(): void {
    if (!btnEl || !popEl) return;
    if (hi >= 0 && rows[hi]) btnEl.setAttribute('aria-activedescendant', `${uid}-opt-${rows[hi].index}`);
    else btnEl.removeAttribute('aria-activedescendant');
  }

  function hiRow(row: number, scroll: boolean): void {
    if (!rows.length || row < 0) {
      hi = -1;
      syncAria();
      return;
    }
    hi = Math.max(0, Math.min(row, rows.length - 1));
    syncAria();
    if (scroll && popEl) {
      const el = popEl.querySelectorAll('[data-testid="qsel-item"]')[hi];
      el?.scrollIntoView({ block: 'nearest' });
    }
  }

  function moveHi(key: 'ArrowDown' | 'ArrowUp' | 'Home' | 'End'): void {
    if (!usable.length) return;
    if (key === 'Home') {
      hiRow(usable[0], true);
      return;
    }
    if (key === 'End') {
      hiRow(usable[usable.length - 1], true);
      return;
    }
    const pos = usable.indexOf(hi);
    hiRow(key === 'ArrowUp' ? (pos <= 0 ? usable.length - 1 : usable[pos - 1]) : usable[(pos + 1) % usable.length], true);
  }

  // ---- 开合（动效绑定见 primitives.css 的 .qsel-pop 绑定） ----

  function place(): void {
    if (!popEl || !btnEl) return;
    const r = btnEl.getBoundingClientRect();
    const w = popEl.offsetWidth;
    const h = popEl.offsetHeight;
    let y = r.bottom + 4;
    if (y + h > window.innerHeight - 8 && r.top - h - 4 > 8) y = r.top - h - 4;
    popEl.style.left = `${Math.max(8, Math.min(r.left, window.innerWidth - w - 8))}px`;
    popEl.style.top = `${Math.max(8, Math.min(y, window.innerHeight - h - 8))}px`;
  }

  function openPop(): void {
    if (disabled) return;
    if (openInstance && openInstance !== api) openInstance.close();
    // 重开打断退场：先摘旧退场再加业务态（旧 qsOpenPop→qsClosePop 同款次序）。
    // 业务类直接改 DOM（与 reactive open 同步一致，Svelte flush 后无冲突）：
    // 「业务态第 0ms 生效」是 spec 原语表的钉子语义，不能等微任务 flush。
    if (popEl) {
      qmCancelLeave(popEl);
      // 先隐再显，防闪（旧 qsOpenPop：visibility hidden → 加 .on → 定位 → 恢复）
      popEl.style.visibility = 'hidden';
      popEl.classList.add('on');
    }
    open = true;
    openInstance = api;
    const start = rows.findIndex((r) => r.selected);
    hiRow(usable.includes(start) ? start : (usable.length ? usable[0] : -1), true);
    requestAnimationFrame(() => {
      if (!open || !popEl) return;
      popEl.style.minWidth = `${btnEl ? Math.max(120, Math.round(btnEl.getBoundingClientRect().width)) : 120}px`;
      place();
      popEl.style.visibility = '';
    });
  }

  /** 业务态关闭 + 视觉退场（旧 qsDismiss → QMOTION startLeave 同构；业务类直改 DOM = 第 0ms 生效） */
  function closePop(): void {
    if (!open) return;
    open = false;
    hi = -1;
    if (popEl) {
      popEl.classList.remove('on');
      qmStartLeave(popEl, 'menu');
    }
    if (openInstance === api) openInstance = null;
  }

  function commit(oi: number): void {
    const row = rows[oi];
    if (!row || row.disabled) return;
    if (selEl) {
      selEl.selectedIndex = row.index;
      // 与用户手动选一致：派发 change，既有 onchange 逻辑照常执行（旧 qsCommit 同款）
      selEl.dispatchEvent(new Event('change', { bubbles: true }));
    }
    value = options[row.index].value;
    closePop();
    try {
      btnEl?.focus();
    } catch {
      /* ignore */
    }
  }

  function onKey(e: KeyboardEvent): void {
    const k = e.key;
    if (k === 'ArrowDown' || k === 'ArrowUp') {
      e.preventDefault();
      e.stopPropagation();
      if (!open) {
        openPop();
        return;
      }
      moveHi(k);
      return;
    }
    if (k === 'Home' || k === 'End') {
      if (!open) return;
      e.preventDefault();
      e.stopPropagation();
      moveHi(k);
      return;
    }
    if (k === 'Enter' || k === ' ') {
      e.preventDefault();
      e.stopPropagation();
      if (!open) {
        openPop();
        return;
      }
      if (hi >= 0) commit(hi);
      return;
    }
    if (k === 'Escape') {
      // 开着才拦：Esc 只关浮层、不提交（旧 qsel.js:246 同款）
      if (open) {
        e.preventDefault();
        e.stopPropagation();
        closePop();
      }
      return;
    }
    if (k === 'Tab') {
      if (open) closePop();
      return;
    }
    // 首字母定位（单字符、无修饰键）：开着移高亮，关着直接提交
    if (k.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
      const ch = k.toLowerCase();
      const order = usable;
      const from = open && hi >= 0 ? order.indexOf(hi) + 1 : 0;
      let hit = -1;
      for (let j = 0; j < order.length; j++) {
        const oi = order[(from + j) % order.length];
        if (rows[oi].text.toLowerCase().indexOf(ch) === 0) {
          hit = oi;
          break;
        }
      }
      if (hit >= 0) {
        e.preventDefault();
        if (open) hiRow(hit, true);
        else commit(hit);
      }
    }
  }

  // 点外部 / Esc / 滚动 / resize / blur 关闭（浮层开着才挂；旧 LAYER onDown/onScroll/resize/blur
  // + qmenu.js:110 的 document 级 Esc 路由同语义：菜单开着时 Esc 与焦点无关地只关浮层、
  // 不提交（stopPropagation 挡住后续 Esc 处理器，一次只关一层）。浮层内部滚动与非用户程序化滚动不算外部；
  // blur 经 80ms 防抖复检 !document.hasFocus() 过滤瞬间焦点抖动。）
  $effect(() => {
    if (!open) return;
    const USER_SCROLL_WINDOW_MS = 160;
    const BLUR_DEBOUNCE_MS = 80;
    let userScrollUntil = 0;
    let blurTimer: ReturnType<typeof setTimeout> | 0 = 0;

    const isTypingTarget = (el: EventTarget | null): boolean => {
      if (!(el instanceof HTMLElement)) return false;
      const tag = el.tagName;
      return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable;
    };
    const isScrollKey = (key: string): boolean =>
      key === 'PageUp' ||
      key === 'PageDown' ||
      key === 'Home' ||
      key === 'End' ||
      key === 'ArrowUp' ||
      key === 'ArrowDown' ||
      key === ' ';
    const inPop = (t: EventTarget | null): boolean => t instanceof Node && !!popEl?.contains(t);

    const onDown = (ev: PointerEvent): void => {
      const t = ev.target as Node | null;
      if (t && (btnEl?.contains(t) || popEl?.contains(t))) return;
      closePop();
    };
    const onEsc = (ev: KeyboardEvent): void => {
      if (ev.key !== 'Escape' || ev.isComposing || ev.keyCode === 229) return;
      ev.preventDefault();
      ev.stopPropagation();
      closePop();
    };
    const onWheel = (ev: WheelEvent): void => {
      if (inPop(ev.target)) return;
      userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    };
    const onTouchMove = (ev: TouchEvent): void => {
      if (inPop(ev.target)) return;
      userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    };
    const onScrollKey = (ev: KeyboardEvent): void => {
      if (ev.defaultPrevented || ev.isComposing || ev.keyCode === 229) return;
      if (!isScrollKey(ev.key) || isTypingTarget(ev.target) || inPop(ev.target)) return;
      userScrollUntil = Date.now() + USER_SCROLL_WINDOW_MS;
    };
    const onScroll = (ev: Event): void => {
      if (inPop(ev.target)) return; // 浮层内部滚动不算
      if (Date.now() > userScrollUntil) return; // 非用户程序化滚动放行
      closePop();
    };
    const clearBlur = (): void => {
      if (blurTimer) {
        clearTimeout(blurTimer);
        blurTimer = 0;
      }
    };
    const onBlur = (): void => {
      clearBlur();
      blurTimer = setTimeout(() => {
        blurTimer = 0;
        if (!open) return;
        if (typeof document.hasFocus === 'function' && document.hasFocus()) return;
        closePop();
      }, BLUR_DEBOUNCE_MS);
    };
    const onClose = (): void => closePop();
    document.addEventListener('pointerdown', onDown, true);
    document.addEventListener('keydown', onEsc, true);
    window.addEventListener('wheel', onWheel, { capture: true, passive: true });
    window.addEventListener('touchmove', onTouchMove, { capture: true, passive: true });
    document.addEventListener('keydown', onScrollKey, false);
    document.addEventListener('scroll', onScroll, true);
    window.addEventListener('resize', onClose);
    window.addEventListener('blur', onBlur);
    window.addEventListener('focus', clearBlur);
    return () => {
      clearBlur();
      document.removeEventListener('pointerdown', onDown, true);
      document.removeEventListener('keydown', onEsc, true);
      window.removeEventListener('wheel', onWheel, true);
      window.removeEventListener('touchmove', onTouchMove, true);
      document.removeEventListener('keydown', onScrollKey, false);
      document.removeEventListener('scroll', onScroll, true);
      window.removeEventListener('resize', onClose);
      window.removeEventListener('blur', onBlur);
      window.removeEventListener('focus', clearBlur);
    };
  });

  // 高亮行的 aria-activedescendant 跟随
  $effect(() => {
    void hi;
    syncAria();
  });

  // 卸载清理：组件在打开或退场动画途中被销毁时释放模块级互斥与退场定时器
  $effect(() => {
    return () => {
      if (openInstance === api) openInstance = null;
      if (popEl) qmCancelLeave(popEl);
    };
  });

  const api = { close: closePop };

  // 选项行点击 / 悬停
  function rowClick(oi: number): void {
    commit(oi);
  }
  function rowEnter(oi: number): void {
    hiRow(oi, false);
  }
  function nativeChange(): void {
    // 用户经原生路径（键盘可达性工具等）改值：同步双向绑定并通知
    if (selEl) {
      value = selEl.value;
      onchange?.(selEl.value);
    }
  }
  function btnClick(e: MouseEvent): void {
    e.stopPropagation();
    if (open) closePop();
    else openPop();
  }
</script>

<!-- 原生 select：真源（值 / 选项 / 禁用态 / change 事件）。display:none（.qsel-hidden）。 -->
<select
  class="qsel-hidden"
  data-qsel
  {id}
  data-testid={selectTestid}
  {disabled}
  tabindex="-1"
  aria-label={ariaLabel}
  bind:value
  bind:this={selEl}
  onchange={nativeChange}
>
  {#each options as o (o.value)}
    <option value={o.value} disabled={o.disabled} hidden={o.hidden}>{o.text}</option>
  {/each}
</select>

<button
  type="button"
  class="qsel-btn {btnClass}"
  id={id ? `${id}-qsel` : undefined}
  data-testid="qsel-btn"
  role="combobox"
  aria-haspopup="listbox"
  aria-expanded={open}
  aria-controls={popId}
  {disabled}
  class:is-dis={disabled}
  class:is-ph={!value && !disabled}
  class:on={open}
  bind:this={btnEl}
  onclick={btnClick}
  onkeydown={onKey}
>
  <span class="qsel-lbl">{label}</span>
  <svg class="qsel-car" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 9.5l6 6 6-6" /></svg>
</button>

<!-- 浮层：常驻 DOM（display:none 门控），退场动画需要元素留在原地（旧同款）。 -->
<div class="qsel-pop" class:on={open} id={popId} data-testid="qsel-pop" role="listbox" bind:this={popEl}>
  <div class="qsel-scroll">
    <div class="qsel-items">
      {#each rows as r, i (r.index)}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <!-- 键盘交互由触发器（role=combobox）统一承载（旧 qsel 同款：行不可聚焦、
             ↑↓/Enter/Esc 都在触发器上），行本身是 aria 描述的非焦点接收元素。 -->
        <div
          class="qsel-item"
          tabindex="-1"
          class:sel={r.selected}
          class:dis={r.disabled}
          class:hi={i === hi}
          role="option"
          id={`${uid}-opt-${r.index}`}
          data-testid="qsel-item"
          data-oi={i}
          aria-disabled={r.disabled ? 'true' : 'false'}
          aria-selected={r.selected ? 'true' : 'false'}
          onmouseenter={() => rowEnter(i)}
          onclick={() => rowClick(i)}
        >
          <span class="ck">{r.selected ? '✓' : ''}</span><span class="tx">{r.text}</span>
        </div>
      {/each}
    </div>
  </div>
</div>

<style>
  /* 组件私有联动（原语材质/动效在 styles/primitives.css；此处仅 .hi 高亮的
     响应式 class 绑定所需的结构，无样式——样式全部在 primitives.css 全局层，
     因为退场类 .qm-leaving 由动效原语动态挂载，scoped 选择器够不着。 */
</style>
