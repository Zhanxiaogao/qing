<!-- ============================================================
规则4 反例：qing/no-self-overlay —— 共享原语之外自建浮层 / 自挂点外关闭监听。
本文件必须始终被拒绝（npm run lint:counterexamples 钉住）。
规范依据：（「任何弹出式浮层只登记进统一浮层
管理（LAYER），严禁自建 document/window 级 mousedown/click/pointerdown
点外关闭监听」；互斥/点外关闭/模态锁定/Esc 层序由共享原语一次给齐）。
新前端的共享原语目录是 frontend/src/lib/ui/（工单 #28 落地）。
本目录不参与构建、tsconfig 与常规 lint（eslint.config.js ignores）。
============================================================ -->
<script lang="ts">
  const onClick = () => {};
  const onKey = () => {};

  function bad() {
    document.addEventListener('pointerdown', (e) => {}, true); // 反例：document 级指针监听（点外关闭惯用法）
    document.addEventListener('click', onClick, { capture: true }); // 反例：options.capture 形态
    document.body.appendChild(document.createElement('div')); // 反例：自挂浮层到 body
    document.addEventListener('keydown', onKey); // 允许：键盘监听不是点外关闭
    const el = document.querySelector('#x');
    void el;
  }
  void bad;
</script>

<span style="position:fixed;top:0">内联浮层反例</span>
<i style:position="fixed">指令形态反例</i>

<style>
  /* 组件样式里的自建浮层反例（z-index 单独出现不拦：噪声太大，见规则文档） */
  .pop {
    position: fixed;
    inset: 0;
  }
</style>
