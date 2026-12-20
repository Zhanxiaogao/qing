# 外部测试（`tests/`）

本目录存放 Go 包内单测（位于 `src/core/internal/.../*_test.go`）之外的端到端测试与打包脚本断言。

| 路径 | 说明 | 运行方式 |
|---|---|---|
| `e2e/` | Playwright 端到端冒烟套件（支持自举无壳内核或直连已运行的 `.app` / `uisrv`），详见 [`e2e/README.md`](e2e/README.md) | `cd tests/e2e && npx playwright test` |
| `test_macos_packaging.py` | macOS 图标与 `.app` 打包链路静态/脚本断言（验证 `scripts/` 与 `src/assets/icon.icns`） | `python3 tests/test_macos_packaging.py` |

Go 后端单元测试请在 `src/core/` 下运行 `go test -tags http2legacy ./internal/...`。

## 测试规范与跨平台约定

- **云端性能与时序放宽**：Go 时序敏感单测通过 `src/core/internal/testutil`（`RelaxUpper` / `RelaxSlack`）在云端 CI（`CI=true` / `GITHUB_ACTIONS=true`）自动放宽耗时上限与抖动容差（默认 `3x`），功能断言与下限保持严格；Playwright E2E 在 `tests/e2e/playwright.config.ts` 中按云端环境自动放宽超时与重试次数；基准测试（`Benchmark*`）与试点测量（`tests/e2e/pilot/`）隔离不阻断常规 CI。
- **Windows → Linux 同步适配**：凡针对 Windows 适配的功能与测试，必须同步适配 Linux（跨平台逻辑三端真跑，Win32 专有模块补齐 `!windows` / `!windows && !darwin` 桩契约单测并通过 `scripts/preflight.py` 的 `GOOS=linux` 测试交叉编译校验）。
- 完整测试清单与门禁细则见 [`docs/agents/regression-and-reviewgate.md`](../docs/agents/regression-and-reviewgate.md)。
