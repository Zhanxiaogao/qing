<script lang="ts">
  // /qr 窗口主体（工单 #30）：输入 + 计数 + 容错级别（QSEL）+ 复制/下载 + 舞台。
  // 布局与文案逐字对照旧前端 index.html #qwPage（2937-2965）+ rules_gateway_qr.js
  // qrPaint / qrLoadFromSignal（1013-1047）；标题栏外壳（#28）与跨窗口信号（#29）沿用。
  //
  // 画图时序（旧 qrPaint 同口径）：
  // - 无 qing.qr.url 键的首次加载 = 没有信号：不画（舞台保持空、计数模板初值 0/512）；
  //   「没有可生成的内容」只在键存在且为空串、或输入被清空后经 input 重画时出现（#25 实测钉）；
  // - 键存在（含空串）→ 读值 + 画；已开窗时 storage / 复活重读 → 画；
  // - 用户输入 → 画；切容错级别 → 画（级别不持久化）；
  // - 超容量 → 库抛错 → 画「内容过长，无法生成二维码」（异常不外抛，无 pageerror）。
  // 复制 / 下载的行为随交互切片接线（旧 #qwCopy.onclick / #qwDown.onclick 同位）。
  import ChildTitleBar from '../../lib/ui/ChildTitleBar.svelte';
  import Icon from '../../lib/ui/Icon.svelte';
  import Qsel from '../../lib/ui/Qsel.svelte';
  import { copyText } from '../../lib/ui/clipboard';
  import { t } from '../../lib/i18n.svelte';
  import { toast } from '../../lib/ui/toast';
  import { downloadFile } from '../../lib/save';
  import { QR_ECC_OPTIONS, QR_MAX_LEN, qrPngBlob, qrUrlSignal, renderQrSvg, type QrEcc } from '../../features/qr';

  let url = $state(qrUrlSignal.get() ?? '');
  let ecc = $state<QrEcc>('M');

  // 舞台状态机：none = 从未画过（无信号初态）；empty / toolong / svg 见旧 qrPaint
  let stage = $state<'none' | 'empty' | 'toolong' | 'svg'>('none');
  let svg = $state('');

  let paintSeq = 0;
  async function paint(): Promise<void> {
    const seq = ++paintSeq;
    if (!url) {
      if (seq === paintSeq) {
        svg = '';
        stage = 'empty';
      }
      return;
    }
    try {
      const r = await renderQrSvg(url, ecc);
      if (seq === paintSeq) {
        svg = r.svg;
        stage = 'svg';
      }
    } catch {
      if (seq === paintSeq) {
        svg = '';
        stage = 'toolong';
      }
    }
  }

  // 旧 qrLoadFromSignal：键不存在（null）= 没有信号，提前 return 不画；键存在 → 读值 + 画
  if (qrUrlSignal.get() !== null) void paint();
  $effect(() => {
    return qrUrlSignal.subscribe((v) => {
      if (v !== null) {
        url = v;
        void paint();
      }
    });
  });

  function onInput(v: string): void {
    url = v;
    void paint();
  }

  $effect(() => {
    document.title = t('qr.doc_title', { title: t('qr.title') });
  });

  // 复制（旧 #qwCopy.onclick = copyText(ta.value, '已复制')）
  function onCopy(): void {
    copyText(url, t('common.copied'));
  }

  // 下载 PNG（旧 #qwDown.onclick = qrSavePNG：空 → toast；超容量 → toast；
  // toBlob 失败 → toast「导出失败」；统一走 qingDownload → /api/savefile）
  async function onSave(): Promise<void> {
    const content = url;
    if (!content) {
      toast(t('qr.empty'));
      return;
    }
    let blob: Blob;
    try {
      blob = await qrPngBlob(content, ecc);
    } catch {
      toast(t('qr.too_long'));
      return;
    }
    try {
      await downloadFile('qing-qrcode.png', blob);
    } catch {
      toast(t('common.export_failed'));
    }
  }
</script>

<ChildTitleBar title={t('qr.title')} />

<div class="qr-root" data-testid="qr-root">
  <div class="qrp-body">
    <div class="qrp-row">
      <span class="qrp-lbl">{t('qr.input')}</span>
      <span class="qrp-sp"></span>
      <!-- 有意差异之二（工单 #30 验收）：旧按钮用原生 title，这里提示走共享悬停提示 data-tip -->
      <button
        class="qrp-icon"
        data-testid="qr-copy"
        type="button"
        data-tip={t('qr.copy')}
        aria-label={t('qr.copy')}
        onclick={onCopy}
      >
        <Icon name="ic_action_copy" />
      </button>
    </div>
    <div class="qrp-box">
      <textarea
        data-testid="qr-input"
        maxlength={QR_MAX_LEN}
        spellcheck="false"
        placeholder="https://…"
        value={url}
        oninput={(e) => onInput(e.currentTarget.value)}
      ></textarea>
      <span class="qrp-count" data-testid="qr-count">{url.length}/512</span>
    </div>
    <div class="qrp-row">
      <span class="qrp-lbl">{t('qr.ecc')}</span>
      <Qsel
        id="qwEcc"
        selectTestid="qr-ecc"
        ariaLabel={t('qr.ecc')}
        btnClass="qrp-sel"
        options={QR_ECC_OPTIONS}
        bind:value={ecc}
        onchange={() => void paint()}
      />
      <span class="qrp-sp"></span>
      <button
        class="qrp-icon"
        data-testid="qr-download"
        type="button"
        data-tip={t('qr.save')}
        aria-label={t('qr.save')}
        onclick={() => void onSave()}
      >
        <Icon name="ic_action_download" />
      </button>
    </div>
    <div class="qrp-stage" data-testid="qr-stage">
      {#if stage === 'svg' && svg}
        <!-- 内容安全：createSvgTag 的输出只含模块几何（rect/path + 尺寸常量），
             输入文本不进入标记（qrcode-generator@1.4.4 createSvgTag 无 data 插值），
             与旧页 st.innerHTML = qr.createSvgTag(...) 同一信任级别。 -->
        <!-- eslint-disable-next-line svelte/no-at-html-tags -->
        {@html svg}
      {:else if stage === 'empty'}
        <span class="qrp-empty">{t('qr.empty')}</span>
      {:else if stage === 'toolong'}
        <span class="qrp-empty">{t('qr.too_long')}</span>
      {/if}
    </div>
  </div>
</div>

<style>
  /* 旧 detail_rules.css:633-658 的 /qr 段逐字搬移（#qwPage/body.qrwin 的门控属于旧
     多窗共页机制，新前端入口粒度下不需要；qrp-sel 的原生 select 样式在 QSEL 增强下
     不可见，随布局保真保留）。 */
  .qr-root {
    flex: 1 1 auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--bg);
    color: var(--fg);
    font-size: var(--fs-2);
  }
  .qrp-body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    padding: 12px 14px 14px;
    gap: 8px;
  }
  .qrp-row {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px 8px;
  }
  .qrp-lbl {
    color: var(--fg3);
    font-size: var(--fs-1);
    white-space: nowrap;
    flex-shrink: 0;
  }
  .qrp-sp {
    flex: 1;
  }
  .qrp-icon {
    width: 26px;
    height: 26px;
    border: 0;
    background: transparent;
    color: var(--fg2);
    cursor: pointer;
    border-radius: var(--r-sm);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    padding: 0;
    transition: background-color var(--m-micro) var(--ease-enter), color var(--m-micro) var(--ease-enter);
  }
  .qrp-icon:hover {
    background: var(--hover);
    color: var(--fg);
  }
  .qrp-icon :global(svg) {
    width: var(--ico-sm);
    height: var(--ico-sm);
  }
  .qrp-box {
    position: relative;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--bg2);
    transition: border-color var(--m-micro) var(--ease-enter), box-shadow var(--m-micro) var(--ease-enter);
  }
  .qrp-box:focus-within {
    border-color: var(--accent);
    box-shadow: var(--ring);
  }
  .qrp-box textarea {
    width: 100%;
    box-sizing: border-box;
    height: 68px;
    resize: none;
    border: 0;
    background: transparent;
    color: var(--fg);
    font-family: var(--font-mono);
    font-size: var(--fs-2);
    padding: 8px 10px 20px;
    outline: none;
    line-height: 1.5;
    display: block;
  }
  .qrp-count {
    position: absolute;
    right: 8px;
    bottom: 3px;
    font-size: var(--fs-1);
    color: var(--fg3);
    font-variant-numeric: tabular-nums;
    pointer-events: none;
  }
  /* QSEL 触发器在组件内（scoped 够不着），且旧页这条在 QSEL 增强下本就不可见
     （.qsel-btn.qsel-btn 双类 specificity 更高）——随布局保真以全局形态保留 */
  :global(.qrp-sel) {
    background: var(--bg2);
    border: 1px solid var(--line);
    border-radius: var(--r-sm);
    color: var(--fg);
    padding: 3px 8px;
    font-size: var(--fs-2);
    outline: none;
  }
  :global(.qrp-sel:focus) {
    border-color: var(--accent);
  }
  .qrp-stage {
    flex: 1;
    min-height: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: #fff;
    overflow: auto;
  }
  /* svg 来自 {@html}（库产物，无 scope 类），用局部祖先 + 全局后代选择器 */
  .qrp-stage :global(svg) {
    display: block;
    max-width: 100%;
    max-height: 100%;
    height: auto;
  }
  .qrp-empty {
    color: #8a8a8a;
    font-size: var(--fs-1);
  }
  @media (max-height: 440px) {
    .qrp-body {
      padding: 8px 12px 10px;
      gap: 6px;
    }
    .qrp-box textarea {
      height: 52px;
      padding: 6px 8px 18px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .qrp-icon,
    .qrp-box {
      transition: none;
    }
  }
</style>
