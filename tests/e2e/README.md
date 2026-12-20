# qing e2e — Playwright 直连 uisrv 用例（双端共享）

一套 Playwright 用例驱动 **uisrv 直连地址**，验证「无壳回退路径」与「窗口内（页面内）交互」。
mac / Windows 双端跑同一套（Windows runner 为可选项），也是 macos.yml 冒烟步骤复用的资产。

## 定位边界（必须先读）

**无壳回退用例不测桥；壳契约由假壳夹具覆盖（#24，见文末）。** 桥（`window.openXxx` 系列）是壳注入的；直连 uisrv 地址的页面里，
桥根本不存在——这恰恰是本套用例的价值：**验证 typeof 探测失败时，前端自动走无壳回退**
（绝大多数入口只给 toast；`/rewriteedit`、`/bpedit`、`/upstream` 三处保留页内形态），
以及回退形态下的窗口内交互。

- 桥的存在性 / 语义 → 由 **caps 断言**（`GET /api/shell/caps` 能力全量）+ **人工对照清单**覆盖；
- 壳层行为（窗口几何记忆、关闭策略、退出握手）→ 人工对照清单覆盖；
- 本套件对「壳」的感知有两处（`helpers/uisrv.ts`）：`hasShellBridge()` 探测**本页面**的桥
  是否已被注入，回退用例据此分支断言；`skipIfNativeDialogs()` 按**被测内核进程**有没有
  桌面壳 hook 决定跳过（见下「直连外部 uisrv」）。桥探测的两个分支——
  - **无壳（默认）**：断言出现回退提示；
  - **有壳**（页面开在壳的 WebView 里、桥已注入）：断言**不出现**回退提示（入口由桥接管）。
  这样同一套用例在两端都断言「探测 → 走对路径」，而不是钉死一种形态。
  直连 uisrv 地址的页面（含 macos.yml 的 external 冒烟）永远没有桥，恒走无壳分支。

## 运行

```bash
cd tests/e2e
npm install
npx playwright install chromium webkit   # 首次（双引擎；WebKit 缓存在 ~/Library/Caches/ms-playwright，各 worktree 共享）
npm test                                 # 自举 headless 双内核并跑全部用例（chromium + webkit）
```

`npm test`（self 模式）会自动：

1. `go build -tags http2legacy ./cmd/core` —— **无壳内核**（cmd/core 不注册任何壳 hook，
   前端所有 window.\* 探测都落空 ⇒ 回退路径天然激活）；`-tags http2legacy` 为强制项；
2. 起**两个**内核实例（#23 双内核底座）：「新前端内核」`QING_NEW_UI=all` 与
   「旧前端内核」`QING_NEW_UI=0`，各自随机空闲端口、独立临时沙箱（`QING_CONFIG_DIR` +
   `-certdir`）与独立日志（`tests/e2e/.state/core-new.log` / `core-old.log`），互不串扰，
   **不碰真实 ~/.qing**（迁移期：内核读取 `QING_NEW_UI` 自 #21 生效，其合入前两实例都服务旧前端，属预期）；
3. 轮询 `/api/health` 就绪后跑用例，teardown 停两个进程、删两个沙箱。

前置：本机可用 Go（1.26+）与 Node（18+）。

### 直连外部 uisrv（macos.yml 冒烟复用入口）

```bash
# 先由 CI 起 .app（或 dist/qing-core），拿到 uisrv 地址后：
QING_E2E_URL=http://127.0.0.1:9001 npx playwright test
```

external 模式下本套件**不自举内核**：直连给定地址；抓包造数用 `GET /api/proxy/config` 探测代理端口。
进程生命周期归 CI 步骤管，本套件不杀它。

**直连 `.app` 是「页面无桥、内核有壳 hook」的混合态。** 桥只注入壳自己的 WebView，Playwright
页面里永远没有——页面照常走无壳回退；但 `.app` 进程启动时注册了桌面壳 hook，`/api/savefile`、
`/api/reveal` 这些桥会真的调到系统（点下载会拉起真实的另存为对话框，并一直等到有人点掉它）。
两个事实各有探测，不能互相代替：

| 探测 | 回答什么 | 无壳内核（self） | 直连 `.app` |
|---|---|---|---|
| `hasShellBridge(page)` | **本页面**有没有桥 | false | false |
| `/api/health` 的 `nativeDialogs`（`skipIfNativeDialogs` 的判据） | **内核进程**有没有原生对话框 hook | false | true |

依赖「无壳内核对壳桥回 501」这一真实应答的用例，前提只在 self 模式成立，按内核的真实应答显式跳过：

- `skipIfNativeDialogs(request, reason)`：`qr-window` 的 QR-12 / QR-18（含不路由的真实下载）
  与 `toast`「无壳原生能力感知」（断言真实 `/api/health` 为 `nativeDialogs:false`）；
- `uifont`：判据是内核对 `/api/fonts` 的真实应答——mac 发布链是 `CGO_ENABLED=0`，含 cgo 的
  字体枚举（`cmd/desktop-mac/fontlist_darwin.go`）被剔除 ⇒ `.app` 同样回 501，用例照常跑；
  内核真返回系统字体表时条目数不恒定，跳过；
- 其余用例要么不碰壳桥，要么已用路由替代桌面壳这一层（如 QR-12b：`/api/reveal` 不路由，
  但路径不存在，带 hook 的内核同样回失败），两种内核都照常跑。

（勿与打包脚本的 `QING_SKIP_FRONTEND=1` 混淆：那是「跳过并警告」；本套件的
`QING_SKIP_FRONTEND_BUILD=1` 是「跳过，但产物必须已存在」。）

### 双引擎与双内核（迁移期回归网底座）

**双引擎。** `npx playwright test` 同时跑两个 project：`chromium`（近似 Windows 壳的
WebView2，Evergreen Chromium 111+）与 `webkit`（近似 mac 壳的 WKWebView，引擎下限
Safari 16.4 档，见 spec #18「浏览器引擎下限」）。首次使用先 `npx playwright install webkit`；
两引擎串行共享同一对被测内核。引擎间的现测差异（剪贴板权限、下载、滚动条等）只许在
测试侧解决（授权、替代断言），不得改旧前端的任何文件。

**双内核。** self 模式自举两个无壳内核（同上「运行」第 2 步），连接信息在
`tests/e2e/.state/server.json`（`newFrontend` / `oldFrontend` 各含 apiBase、proxyBase、pid、
sandbox、log）：

| 内核 | 环境变量 | 用途 |
|---|---|---|
| 新前端内核 | `QING_NEW_UI=all` | 已迁移路由走新前端，其余旧前端；`tests/legacy/` 之外的用例默认打它 |
| 旧前端内核 | `QING_NEW_UI=0` | 全部旧前端；旧版特征测试默认打它 |

**用例归属（固定约定）。** 归属由 `helpers/kernels.ts#defaultKernel()` 按 spec 文件路径
自动判定：路径含 `/tests/legacy/` ⇒ 旧前端内核，其余 ⇒ 新前端内核。用例无需自行选内核，
`gotoBooted()` / `apiBase()` 即落默认；跨内核用显式入口 `newUiApiBase()` / `legacyApiBase()`
（`helpers/uisrv.ts` 转出）。详见 `tests/legacy/README.md`。

**external 模式跳过旧版特征测试。** external 直连的 .app 只有单个内核实例、没有独立的
旧前端内核：旧版特征测试每条用例开头调用 `skipIfExternal()` 显式跳过（含原因）。

**跨窗口用例规则。** 新旧窗口互通类用例（跨窗口同步、真实 `storage` 事件）必须在
同一个 browser context 里开两页、落在同一个内核上——固定走**新前端内核**：
旧页面走未迁移路由、新页面走已迁移路由。

### 命令速查

| 命令 | 作用 |
|---|---|
| `npm test` | 自举双内核跑全部用例（chromium + webkit 双引擎，单 worker 串行） |
| `npm run test:headed` | 有头浏览器（本地调试用） |
| `npx playwright show-trace <trace.zip>` | 失败 trace（`trace: retain-on-failure`） |

## 用例清单（10 条）

| 文件 | 用例 | 覆盖面 |
|---|---|---|
| `tests/boot.spec.ts` | `/api/health` 探活；主页面启动完成 | 骨架屏（#bootMask）隐藏、`body.booting` 移除、无未捕获异常、`POST /api/boot-mark` 上报 |
| `tests/settings.spec.ts` | 设置入口回退；`/settings` 子路由 | 无壳 → toast「设置窗口需要在桌面端打开」（有壳 → 不出现）；主页面不以抽屉形态打开设置；SPA 白名单子路由渲染（`body.setwin`） |
| `tests/fallback-toasts.spec.ts` | 重写 Alt+K；详情选中会话 + Ctrl/Cmd+N | 无壳 → toast「重写规则窗口需要在桌面端打开」/「当前环境不支持独立详情窗口」；有壳 → 不出现 |
| `tests/theme.spec.ts` | 主题浅色⇄深色 | 页内交互经 `/api/theme` 持久化（内核为唯一真源） |
| `tests/uifont.spec.ts` | 设置 · 界面字体 | `/settings` 直达：无壳 `/api/fonts` 501 → 精选回退列表；选择 / 搜索 / 持久化 / 恢复默认全链路 |
| `tests/routes.spec.ts` | `/rewriteedit` 新建；`/rewriteedit?id=` | 多实例编辑器路由：类型选择器骨架；按 id 载入规则（`PUT /api/rules` 造数 → 名称回填 + 标题） |

造数走公开 API：`POST /api/capturing` 开抓包 + 经代理端口发真实 HTTP 请求（上游为临时
node http 服务；必须用**非本地地址**作 Host —— 内核对「明文 HTTP 到本地地址」走 BRANCH-5
透传、故意不进会话列表）。规则用 `PUT /api/rules`。全程不 mock、不碰内部状态。

## 约定与边界

- **前端零改动**：`src/core/internal/uisrv/index.html` 与 `web/` 被 spec 冻结，本套件只适配它
  （选择器来自既有 DOM：`#toast.show`、`#setDrawer .set-zone`、`#themeRow .theme-btn`、
  `#flowBody tr[data-id]`、`#reName`、`#rtList .rt-item`；无 data-testid 可用）。
- **toast 有 1.8s 自动隐藏**：回退断言用 `waitToast()`（1.5s 窗口内捕捉）。
- **设置页顶层分区默认全折叠**（首次使用 localStorage 无记录）：主题、界面字体用例先展开「主题」分区。
- **点首屏之下的控件用 `clickSettled()`**：`locator.click()` 会「滚动 → 紧接着点击」，而 scroll 事件
  要到下一帧才派发，会被浮层的「滚动即关」关掉刚打开的弹层；`clickSettled()` 先等布局静止、
  滚到视口中部、等滚动静止再点（界面字体用例）。
- 单 worker 串行：内核是共享被测对象（抓包开关/规则/主题为全局态）。
- self 模式端口随机（`playwright.config.ts` 无固定端口依赖）；内核日志在 `tests/e2e/.state/core.log`。

## 底座用例

| 文件 | 用例 | 覆盖面 |
|---|---|---|
| `tests/kernels.spec.ts` | 双内核底座冒烟（2 条） | 两实例 `/api/health` 就绪；入口/代理端口/沙箱/进程互不串扰（读 `.state/server.json`） |
| `tests/legacy/smoke.spec.ts` | 旧版特征测试目录 · 归属冒烟（1 条） | 本目录默认落旧前端内核；页面启动完成；与旧前端内核是不同实例；external 显式跳过 |

## 假壳夹具与壳契约用例（壳契约由假壳夹具覆盖）

**假壳夹具** `helpers/fakeshell.ts`：在页面里注入桌面壳会注入的函数并记录每次调用（函数名、实参）。
函数名与壳 Eval 字面量**不手写副本**——直接读入库单源 `src/core/internal/shellapi/testdata/shell-contract.json`
（Go 侧钉子测试 `internal/shellapi/shellnails_test.go`，接缝 C，钉住同一份来源的壳源码侧）。

- `installFakeShell(page, { preset, returns?, withWindowControls? })`：**按用例注入，不做全局注入**——
  不调用它的用例继续在无壳模式跑。windows 预设必须在 goto 之前调用（`addInitScript`）。
- 预设两档，对应两个桌面壳的真实形态：

  | 预设 | 注入时机 | 返回形态 | 注入名单 |
  |---|---|---|---|
  | `windows` | 页面脚本运行前（addInitScript） | Promise（webview Bind 形态） | 全部 40 个：25 开窗 + 2 置前 + 8 窗口控制 + 5 子窗自关闭 |
  | `mac` | 导航完成后（load 事件，晚于页面脚本；调用时页面已加载则立即注入） | 同步 `true` / `false` | 32 个（不含窗口控制——真实 mac 壳不注入它们，走系统红绿灯） |

- `withWindowControls: true | 'promise'`（仅 mac 预设）：按用例叠加窗口控制函数，可选同步 / Promise
  两种返回形态，用来验证两种返回形态与「调用时探测」。
- `returns: { winIsMaximized: false }`：覆盖任意注入函数的返回值（未覆盖默认 `true`）。
- `fakeShellCalls(page)` 读页面记录器（`{ name, args }[]`）；`awaitFakeShell(page)` 等 mac 预设注入落地。
- **回放壳 Eval**：`replayShellEval(page, id)` 把 Windows 桌面壳对页面执行的脚本逐字打进页面，`id` 取自单源：
  `sysmenu-close-main` / `sysmenu-close-child` / `exit-mask` / `flush-history` / `stale-hover-main` /
  `stale-hover-child` / `snap-hover-show` / `snap-hover-hide`（`shellEvalIds()` 列出全部）。
- external 模式（`QING_E2E_URL` 直连 .app）：旧版特征测试（含本参考用例）开头 `skipIfExternal()`——
  单实例没有独立的旧前端内核。页面里并没有真实桥（见「直连外部 uisrv」的混合态说明），
  跳过的理由是内核归属，不是「与真实壳冲突」。

**参考用例** `tests/legacy/fakeshell.spec.ts`（放旧版特征测试专区：跑旧前端内核 = `QING_NEW_UI=0` 实例，
选择器绑定旧前端既有 DOM，external 显式跳过）：旧前端内核的 `/qr` 与主窗在假壳 `windows` 预设下满足壳契约——
`#ctbClose` 存在且点击触发 `winClose`；回放各段 Eval 无异常且效果符合预期（退出遮罩显示「正在退出…」、
`stale-hover` 置位、`snap-hover` 切换）；退出落盘握手以 `winFinishClose` 收尾；标题栏右键触发
`winShowSystemMenu`、悬停最大化按钮触发 `winArmSnap`。mac 预设的三条夹具形态用例同文件（注入时序、
同步返回、叠加窗口控制）。

## 新前端入口用例

- **自举顺序变化**：global-setup 在编内核**之前**先构建前端（`cd frontend && npm run build`，
  go:embed 在 go build 时打包 `dist/app/`）。`QING_SKIP_FRONTEND_BUILD=1` 跳过构建、复用已有
  产物（产物缺失直接报错，不会静默回退旧前端）；external 模式不建前端。首次运行需先
  `cd frontend && npm ci`。
- 新前端 spec 默认落新前端内核（`QING_NEW_UI=all`），断言走 `data-testid`；
  旧前端内核的归属断言显式用 `legacyApiBase()`（helpers/uisrv.ts 再出口）。

| 文件 | 用例 | 覆盖面 |
|---|---|---|
| `tests/qr-entry.spec.ts` | /qr 入口骨架（3 条） | 新前端内核 `/qr` 返回新入口（`[data-testid="qr-root"]`）、启动完成（`body.booting` 移除、`#bootMask.hide` 且未卸载）、标题「二维码 — qing」、无未捕获异常、`POST /api/boot-mark` payload 形状（`{tag:'web', marks:{scriptStart,initStart,firstPaint}}`）；旧前端内核 `/qr` 仍是旧前端（`#qwPage`，无新入口标记） |
| `tests/write-json-header.spec.ts` | 写请求 JSON 头（1 条） | 监听新前端页面发出的全部非 GET/HEAD/OPTIONS 请求，逐个断言带 `Content-Type: application/json`（封装层契约：内核 csrfGuard 缺头回 415） |
| `tests/token-parity.spec.ts` | 设计令牌一致性（16 条 × 2 主题组） | 同主题（dark/light）× 强调色（默认/#7cc4ff）× 动效档（system/full/eco/reduced，system 用 `emulateMedia(reducedMotion:'reduce')` 驱动）下，新旧页面全部令牌 computed value 逐名相等；变量名集合由 `helpers/tokens.ts` 从两侧真源样式文本推导；值语义等值比较（minifier 的 `230ms`→`.23s`、`rgba(…,.80)`→`rgba(…,.8)` 序列化差异不算不一致）；具名排除：`--qm-*`（菜单皮肤，随 #28/#30 迁移）与 `--sb-fade-*`（@property 注册属性）不在来源集 |

## 二维码窗口主体、下拉单选原语与新前端 spec

- **QSEL 下拉原语**：`frontend/src/lib/ui/Qsel.svelte`（真源 select + 自绘触发器/浮层，
  开合动效接 #28 的 `lib/ui/motion.ts`）+ `styles/primitives.css` 的 `--qm-*` 材质令牌
  （qmenu_tokens.css:1-18）与 qsel.css 全文搬移。新前端 spec：`tests/qsel.spec.ts`
  （9 条，含 #28 递延的开合动效行为：qmIn 入场 / .qm-leaving×pointer-events:none 退场 /
  中途重开打断 / booting 守卫 / 减弱档线性淡入淡出）。
- **二维码主体**：`frontend/src/entries/qr/App.svelte` + `frontend/src/features/qr.ts`
  （`renderQrSvg` / `qrPngBlob`，qrcode-generator@1.4.4 动态 import 懒加载）+
  `lib/ui/clipboard.ts`（copyText）+ `lib/save.ts`（saveFile/downloadFile/revealPath，
  fetch 走 #26 封装）。testids：`qr-input`（#29 既有）、`qr-count`、`qr-stage`、
  `qr-copy`、`qr-download`、`qr-ecc`（原生 select）、`qsel-btn`/`qsel-pop`/`qsel-item`
  （QSEL 原语固定 testid）。
- **旧版特征映射**：`tests/qr-window.spec.ts` 顶部注释表 = QR-01…QR-18 逐条映射
  （无拆分/合并）；附加用例 LAZY-01（懒加载证明）、TIP-01（悬停提示差异）、QR-12b
  （保存成功路径：`/api/savefile` 是桌面壳另存为桥，无壳恒 501，用例以路由替代
  桌面壳这一层的应答——假壳同边界，不 mock 内核逻辑）。
- **新旧输出 parity**：`tests/qr-parity.spec.ts`（双内核显式基址，token-parity 同款；
  16 组 = 4 档 × {短 ASCII / 长 ASCII 500 / 中文 / emoji 代理对}，三重相等：
  旧页 SVG == 新页 SVG == `helpers/qroracle.ts` 同参生成；判据取几何属性
  （宽/viewBox/path d），避开原始串 vs DOM 序列化的自闭合标签差异）。
- **#28 递延的 toast 用例**：`tests/toast.spec.ts` 追加节「Toast 真实调用方」——
  .show 切换、1800ms 自动隐藏时序、动作按钮 3000ms 口径与点击收起。
- **oracle**：`e2e` devDependencies 新增 `qrcode-generator@1.4.4`（与旧页打包副本同
  版本），`helpers/qroracle.ts` 提供 moduleCountOf / pngSideOf / createSvgOf /
  moduleMatrix；不在页面挂全局库（旧页的 window.qrcode 是脚本标签副作用）。

## 二维码窗口试点数据测量（不进常规 `playwright test`）

- **隔离配置**：`playwright.pilot.config.ts`（`testDir: './pilot'`、`workers: 1`、`retries: 0`，
  复用 `global-setup.ts` / `global-teardown.ts` 同构双内核与 `chromium` + `webkit` 双引擎）。
  常规 `npm test` / `npx playwright test` 只扫 `tests/`，不执行 `pilot/`，避免 CI 机器噪声。
- **云端 CI 超时放宽**：常规 `playwright.config.ts` 在 `CI` / `GITHUB_ACTIONS` 环境下自动将 `timeout`、`expect.timeout`、`actionTimeout`、`navigationTimeout` 分别放宽至 `90s / 15s / 20s / 35s` 并开启 `retries: 2`，功能断言本身不放宽；详见 `docs/agents/regression-and-reviewgate.md`。
- **测量命令**：
  - `cd tests/e2e && npm run pilot:qr`（从头构建前端 + 编双内核并跑 A/B 测量）；
  - `cd tests/e2e && QING_SKIP_FRONTEND_BUILD=1 npm run pilot:qr`（复用已有 `dist/app/` 产物）。
- **测量内容**（`pilot/qr-pilot.spec.ts`）：① 同构建下新 `/qr` 与旧 `/qr`（`childlibs.go` 生效态）
  首屏 JS + CSS 原始与 gzip level 9 体积，并核验 `qrcode-*.js` 懒加载分片不在新首屏清单内；
  ② 双引擎下各自 3 对交错（`old-1, new-1, old-2, new-2, old-3, new-3`，每次全新 `newContext()`）
  以相同 `addInitScript` `MutationObserver` 测 `navigationStart → #bootMask.hide`，同时采集
  `/api/boot-mark` 与 `<sandbox>/config/startup.log`。
