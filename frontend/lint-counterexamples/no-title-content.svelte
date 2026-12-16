<!-- ============================================================
规则2 反例：qing/no-title-content —— title 属性承载内容的各种形态。
本文件必须始终被拒绝（npm run lint:counterexamples 钉住）。
规范依据：（「严禁把动态值或完整内容写入原生 title
属性」；lint 项 title_dynamic；提示统一走共享悬停提示 #rcTip / 新前端共享原语）。
本目录不参与构建、tsconfig 与常规 lint（eslint.config.js ignores）。
============================================================ -->
<script lang="ts">
  let tip = $state('一段完整提示内容');

  function bad(el: HTMLElement) {
    el.title = tip; // 反例：.title 赋值
    el.setAttribute('title', tip); // 反例：setAttribute('title', …)
    document.title = '二维码 — qing'; // 允许：文档标题不是悬停提示
    let saved = '';
    saved = el.title; // 允许：赋值右侧读取 .title 不是写入
    void saved;
  }
  void bad;
</script>

<div class="row" title="这是完整内容">静态内容反例</div>
<td title={tip}>动态内容反例</td>
<span title="">空 title 不拦（无内容可承载）</span>

<!-- 组件 prop 不是 HTML title 属性（#28 子窗标题栏的窗口标题入参）不拦 -->
<ChildTitleBar title="二维码" />

<!-- <title> 元素是文档标题（svelte:head），必须不拦 -->
<svelte:head><title>二维码 — qing</title></svelte:head>
