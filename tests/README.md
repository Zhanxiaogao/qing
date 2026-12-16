# 外部测试（`tests/`）

本目录存放 Go 包内单测（位于 `src/core/internal/.../*_test.go`）之外的端到端测试与打包脚本断言。

| 路径 | 说明 | 运行方式 |
|---|---|---|
| `e2e/` | Playwright 端到端冒烟套件（支持自举无壳内核或直连已运行的 `.app` / `uisrv`），详见 [`e2e/README.md`](e2e/README.md) | `cd tests/e2e && npx playwright test` |
| `test_macos_packaging.py` | macOS 图标与 `.app` 打包链路静态/脚本断言（验证 `scripts/` 与 `src/assets/icon.icns`） | `python3 tests/test_macos_packaging.py` |

Go 后端单元测试请在 `src/core/` 下运行 `go test -tags http2legacy ./internal/...`。
