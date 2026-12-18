# qing 新前端（frontend/）

Vite（多入口 MPA）+ Svelte 5（Runes）+ TypeScript 严格模式；包管理器 npm（不引入 CSS 框架与无头组件库，样式仅使用设计令牌 + Svelte scoped CSS）。目前已落地设计令牌、请求封装、原生能力感知、跨窗口同步、共享 UI 原语（子窗标题栏 / Toast / 悬停提示 / 动效 / QSEL）、规范铁律 lint、dev 代理与 `/qr` 二维码窗口主体；其余窗口随后续迭代逐个迁入。

## 命令

```bash
cd frontend
npm ci            # 安装依赖（node v22+）
npm run build     # vite build → src/core/internal/uisrv/dist/app/ + 首屏体积报告（gzip）
npm run check     # svelte-check
npm run typecheck # tsc --noEmit
npm run lint      # eslint：frontend 源码 + ../tests/e2e/tests（基础配置 + 规范铁律，见下节）
npm run lint:counterexamples # 铁律反例校验：证明每条规则的坏样本确实被拒（无测试 runner）
npm run dev       # Vite Dev Server（/api 等代理到运行中的内核，见「本地开发（HMR 快速模式）」）
npm run dev:smoke # dev 代理冒烟：Origin 改写不被 CSRF 拦 + SSE 不缓冲（需内核与 dev server 都在跑）
```

## 规范铁律 lint

五条架构铁律落成本地 ESLint 插件 `eslint-rules/`（无新依赖），由 `npm run lint` 强制执行；`npm run lint:counterexamples` 用 ESLint 的 `Linter` API 逐条证明 `lint-counterexamples/` 里的反例确实被拒（反例目录不进构建、tsconfig 与常规 lint）。豁免/允许清单在 `eslint-rules/shared.mjs`（单一事实源，正式 lint 与反例校验共用）。

| 规则 id | 捕捉 | 规范出处 |
|---|---|---|
| `qing/no-native-dialogs` | 裸 `alert/confirm/prompt` 调用与 `window./globalThis./self.` 成员形态（局部遮蔽不误报） | UI-弹窗与保存规范 |
| `qing/no-title-content` | 模板 `title="…"/title={…}`、脚本 `el.title=`/`setAttribute('title',…)`；`<title>` 元素与 `document.title`（文档标题）、组件 prop（`<ChildTitleBar title=…>`）不拦 | UI-悬停提示规范（title_dynamic） |
| `qing/no-raw-fetch` | `frontend/` 内封装层（`src/lib/api/http.ts`）之外的 `fetch`、`window/globalThis.fetch`（调用/取值/重赋值）；e2e 的 Node/Playwright 请求出口不在范围 | 前端架构约束 |
| `qing/no-self-overlay` | 见下「启发式与盲区」 | UI-右键菜单与浮层规范 |
| `qing/e2e-no-class-selector` | e2e spec 的 locator 家族首参里绑定 CSS 类名（见下「豁免」） | E2E 测试选择器约束 |

**规则4 启发式与盲区**（`frontend/src/**`，`src/lib/ui/` 之下豁免）：捕捉 ① `document`/`document.body`/`document.documentElement` 上的 `pointerdown|mousedown|click|touchstart` 监听（capture 与否都算——点外关闭惯用法）；② `body/documentElement` 的 `appendChild/append`；③ 组件 `<style>` 块里的 `position: fixed`；④ 内联 `style` 属性与 `style:position` 指令的 `fixed`。不捕（已知盲区）：`window` 级监听、非 pointer 类监听（keydown 等）、`absolute/sticky` 弹出物、单独 `z-index`（噪声太大）、`styles/*.css` 全局样式表（设计令牌基线，boot.css 启动遮罩在用）、动态 `style:position={expr}`、展开属性透传。

**规则5 豁免**（判定口径都在 `shared.mjs`）：

1. **目录豁免**：`tests/e2e/tests/legacy/` 整目录（旧版特征测试只能绑旧前端现有选择器）；
2. **逐文件豁免**：`E2E_EXEMPT_FILES`——目录之外但测旧前端页面的存量 spec（`boot/theme/routes/fallback-toasts/settings/uifont`）；对应路由迁移改写为新前端 spec 时**必须从清单删除**；
3. **行内标记**：`// qing-e2e-class-allow(理由)` 豁免本行，`qing-e2e-class-allow-begin(理由)`/`-end` 配对豁免区间；理由必填（空括号无效）。只该给「同一 spec 里混用旧页面」（跨窗口/令牌对照）的旧页行用，应保持罕见；
4. **壳契约钩子白名单**（`CONTRACT_HOOK_SELECTORS`）：`#bootMask`、`#bootMask.hide`、`#bootText`、`#toast`、`#toast.show`、`body.booting`、`#winClose`、`#ctbClose`、`#ctbMin`、`#ctbMax`、`html.stale-hover`、`html.snap-hover`、`.stale-hover`、`.snap-hover`——任何 spec 可用；白名单是**选择器精确匹配**而非类名匹配（单独 `.show` 仍被拒）。

规则5 已知盲区（人工评审看）：`toHaveClass(/x/)` 类值断言、`page.evaluate(() => querySelector('.x'))`、`[class="…"]`、动态拼接/变量选择器。

**CI frontend job**：`npm run lint`（`scripts/lint-all.mjs`，ESLint 9 平面配置以 cwd 为基准路径，故从仓库根一次覆盖 `frontend` 与 `tests/e2e/tests`）与 `npm run lint:counterexamples` 都在 `frontend/` 下直接可跑，两条都必须作为通过条件。

## 工程分层（src/ 四层）

| 层 | 目录 | 内容 |
|---|---|---|
| 样式 | `src/styles/` | `tokens.css`（:root + body.light + 动效档位改写，与旧前端 `web/css/tokens.css` 保持一致）、`codethemes.css`（15 套代码配色 × 深/浅）、`base.css`（全局 reset、可复制区域基线、滚动条）、`boot.css`（启动遮罩）、`fonts.css`（系统字体栈占位，不打包第三方字体文件） |
| lib | `src/lib/` | `api/http.ts`（请求封装，**全工程唯一出现 fetch 的位置**；写请求统一带 `Content-Type: application/json`，错误统一抛 `ApiError`）、`boot.ts`（启动打点 bootMark/bootFlush、遮罩 hideBootMask）、`theme.ts`（明暗/强调色/代码配色，算法逐字移植旧前端）、`motion.ts`（动效档位） |
| features | `src/features/` | 业务领域模块（跨窗口可复用）——迁移中按需创建 |
| entries | `src/entries/` | 每个窗口群组一个 HTML 入口 + 挂载脚本；目前 `qr/`（首个迁入的子窗） |

入口不机械生成：按依赖重合度合并为 8–10 个轻量入口。新入口要同时改 `vite.config.ts` 的 `rollupOptions.input` 与内核路由登记表（`src/core/internal/uisrv/ui_newui.go` 的 `newUIRoutes`）。

## 外观状态落点（新旧窗口互通的前提）

与旧前端同构，跨窗口同步依赖这些落点不变：

- 明暗：`body.light` 类 + `body[data-theme-mode]`；内核 `/api/theme` 是唯一真源，启动先本地（`qing.theme`）后内核校正；
- 强调色：14 个派生变量写 `document.body.style` 内联（`qing.accent`，默认 `#fcb334`；算法见 `lib/theme.ts`，与旧前端 `applyAccent` 逐值一致，令牌一致性 e2e 逐名对比钉住）；
- 动效档位：`body[data-motion]` + `body.motion-eco` / `body.motion-reduced` 类（`qing.motion`：system/full/eco/reduced）；首帧前由入口 HTML 内联脚本预置类（先类后档），启动时 `lib/motion.ts` 归档；
- 代码配色：`body[data-codetheme="<slug>"]`（`qing.codetheme`，默认 `atom-one`）。

## 产物与嵌入

- 输出目录：`src/core/internal/uisrv/dist/app/`（内核 `//go:embed all:dist`）。`dist/` 下入库的只有占位文件 `.gitkeep`；`dist/app/` 不入库（根 `.gitignore`）。
- 入口 HTML 在源码里按分层放 `src/entries/<name>/`，构建时由 `flattenEntryHtml` 插件拍平成 `app/<name>.html`（内核登记的 entry 路径形如 `app/qr.html`）。
- 分片在 `/assets/<name>-<hash>.js|css`：内核 `/assets/*` 映射到 `dist/app/assets/`，带哈希的分片长缓存 immutable。
- `--bg`（深 `#2b2b2b` / 浅 `#ffffff`）与两个桌面壳写死的 WebView 初始背景色一致——**改 `--bg` 必须同步改两个壳**（壳契约）。

**打包前先建前端。** 产物由内核 `//go:embed` 在 `go build` 时打包，漏建不报错（已迁移路由
静默回退旧前端）。`scripts/build-macos.sh`、`scripts/build-windows.sh` 与 macOS 构建工作流
共用 `scripts/build-frontend.sh`：缺 Node 直接报错；`QING_SKIP_FRONTEND=1` 显式跳过并打印警告
（与 e2e 的 `QING_SKIP_FRONTEND_BUILD=1` 不是一回事——那个要求产物必须已存在）。

## e2e（../tests/e2e/）

Playwright 直连真实内核（双引擎 chromium/webkit，双内核 self 自举——`QING_NEW_UI=all` 新前端内核 + `QING_NEW_UI=0` 旧前端内核，见 `tests/e2e/helpers/kernels.ts`）。global-setup 在编内核**之前**先 `npm run build` 前端（go:embed 在 go build 时打包产物）；`QING_SKIP_FRONTEND_BUILD=1` 可跳过构建复用已有产物（产物缺失直接报错）。首次运行需要 `cd tests/e2e && npm ci` 与 `npx playwright install chromium webkit`。令牌一致性用例见 `tests/e2e/tests/token-parity.spec.ts`（2 主题 × 2 强调色 × 4 动效档，逐名对比 computed value）。

**试点性能测量（不进常规 `playwright test`）：**

```bash
cd tests/e2e && npm run pilot:qr                              # 同构建 A/B 测量首屏体积与 3 对交错消隐耗时
cd tests/e2e && QING_SKIP_FRONTEND_BUILD=1 npm run pilot:qr   # 复用已建好的 dist/app/ 产物
```

## 本地开发（HMR 快速模式）

界面开发的快速回路：Vite Dev Server 把内核资源代理到 dev 端口，改界面即时看到效果（HMR）。

**启动内核（无壳、隔离沙箱，不碰用户真实配置）：**

```bash
cd src/core && go build -tags http2legacy -o /tmp/qing-core ./cmd/core
mkdir -p /tmp/qing-dev-kernel/config /tmp/qing-dev-kernel/certs
QING_CONFIG_DIR=/tmp/qing-dev-kernel/config /tmp/qing-core \
  -addr 127.0.0.1:9000 -api 127.0.0.1:9001 \
  -certdir /tmp/qing-dev-kernel/certs
```

`QING_CONFIG_DIR` + `-certdir` 都指到临时目录（e2e 自举内核同款做法）：配置与证书全部隔离，
不读不写 `~/Library/Application Support/qing/` 与 `~/.qing/`。**`QING_CONFIG_DIR` 必须设**——
不设时内核会加载磁盘上的旧配置，`/api/proxy/config` 报告的代理端口就不是运行时监听端口。

**启动 dev server：**

```bash
cd frontend && npm ci && npm run dev
```

- 内核地址：环境变量 `QING_DEV_KERNEL`（默认 `http://127.0.0.1:9001` = `cmd/core -api` 的默认值）。
- 二维码入口（dev 模式下是源码路径）：`http://localhost:5173/src/entries/qr/qr.html`。
  新入口加进 dev 后同样按 `src/entries/<name>/<name>.html` 访问。
- 代理范围：`/api`、`/favicon.ico`。配置在 `vite.config.ts`：
  - **Origin 改写**（必须项①）：`csrfGuard` 要求带 Origin 的写请求与请求 Host 同源
    （`middleware.go originIsSelfUI`，且只认回环主机——所以 dev 代理只能指向本机内核）；
    `changeOrigin` 只改 Host 不改 Origin，浏览器对一切写请求都带 Dev Server 的 Origin，
    不改写必 403。`onProxyReq` 里把 Origin 改写为即将发往内核的 Host。
  - **SSE 不缓冲**（必须项②）：`/api/flows/stream`、`/api/mcp/approval/stream` 用不缓冲、
    零代理超时的配置（`ws: false`——内核两路都是纯 SSE，非 WebSocket）。
- 写请求头由请求封装层统一保证（`Content-Type: application/json`，否则内核 415）。

**冒烟（可复现，不靠肉眼）：**

```bash
# 内核与 dev server 都在跑时：
cd frontend && npm run dev:smoke -- \
  --kernel http://127.0.0.1:9001 --dev http://localhost:5173 --proxy 127.0.0.1:9000
```

检查：入口可达、写请求过代理不被 CSRF 拦（boot-mark / 切主题 POST；含负对照——同一 Origin
直连内核必须 403，证明改写是必要的）、`/api/flows/stream` 在经内核代理端口造出真实会话后
5s 内收到 SSE 事件、`/api/mcp/approval/stream` 与直连内核行为一致（内核这一路在首条审批
事件前不发响应头，事件需运行中的 MCP 调用才能产生，公开 API 造不出来）。任一失败非零退出。
地址参数同 `QING_DEV_KERNEL` / `QING_DEV_URL` / `QING_DEV_PROXY` 环境变量。

**边界（重要）**：Dev 页面里没有桌面壳——只能验证**无壳行为**（接口、令牌、共享原语）；
壳契约（窗口控制、标题栏 Eval、退出遮罩等）在浏览器里根本探测不到壳函数，需在桌面壳中验证：
使用 `vite build --watch` 输出到 exe 同级 `ui/dist/app/`（或 `QING_UI_DIR`），在桌面壳内刷新即验。
