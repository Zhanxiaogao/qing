# tests/legacy/ — 旧版特征测试（旧前端内核）

本目录是**旧版特征测试**专区（目录由工单 #23 划定；第一条正式特征测试自工单 #25 起）。

## 用例归属（固定约定）

- 本目录下的 spec **默认打「旧前端内核」**（self 模式自举的 `QING_NEW_UI=0` 实例，全部旧前端）。
  归属由 `helpers/kernels.ts#defaultKernel()` 按 spec 文件路径自动判定：路径含
  `/tests/legacy/` ⇒ 旧前端内核，其余 ⇒ 新前端内核（`QING_NEW_UI=all`）。
  用例**无需也不应**自行指定内核——直接用 `gotoBooted(page, path)` / `apiBase()` 即落在旧前端内核。
- 需要强制指定内核时（跨内核用例）用显式入口 `newUiApiBase()` / `legacyApiBase()`
  （`helpers/kernels.ts`，`helpers/uisrv.ts` 转出）。
- **新旧窗口互通类用例不走本目录**：跨窗口同步要在同一个 browser context 里开两页、
  走真实 `storage` 事件，必须在同一个内核上——固定走**新前端内核**
  （旧页面走未迁移路由、新页面走已迁移路由），放在 `tests/` 其余位置即可。

## 特征测试纪律

- 只读断言：绑定旧前端**现有**选择器（旧前端没有 `data-testid`），钉住迁移后不能变的行为；
  不得为了加钩子而修改旧前端的任何文件（`src/core/internal/uisrv/index.html`、`web/css/*`、
  `web/js/*`，Phase 0–3 铁律）。
- **external 模式显式跳过**：`QING_E2E_URL` 直连的 .app 只有单个内核实例、没有独立的旧前端内核。
  每条用例开头调用 `skipIfExternal()`（`helpers/kernels.ts`），跳过原因写在调用里。

## 命名

`<路由或领域>.spec.ts`，与各迁移工单一一对应。
