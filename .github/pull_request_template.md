<!--
PR 自查清单：仅勾选已实际完成并验证的项目。
-->

## 变更说明

<!-- 简述动机、方案与关键取舍；关联 Issue 可写 Fixes #N -->

## 影响范围

- [ ] Core / Proxy 内核
- [ ] Windows 桌面端 (`cmd/desktop`)
- [ ] macOS 桌面端 (`cmd/desktop-mac`)
- [ ] 前端 (`src/core/internal/uisrv` / `frontend`)
- [ ] Android 客户端 (`mobile`)
- [ ] 构建 / CI / 文档

## 验证清单

- [ ] 所有 Go 命令均携带 `-tags http2legacy`
- [ ] `cd src/core && go test -tags http2legacy ./internal/...` 全部通过（且通过 `python3 scripts/preflight.py` 的 `GOOS=linux` 测试交叉编译校验）
- [ ] 新增/修改的性能或时序敏感测试已接入 `internal/testutil`（云端 `CI=true` 自动放宽上限与容差，且未放宽功能语义/下限）
- [ ] 涉及 Windows 平台适配时，已同步补齐 Linux 等价测试或桩降级契约单测（见 `docs/agents/regression-and-reviewgate.md`）
- [ ] 修改图标时已运行 `node frontend/scripts/build-icons.mjs --check`
- [ ] 修改 `frontend/` 时已通过 `npm run build`、`npm run check`、`npm run typecheck`、`npm run lint` 与 `npm run lint:counterexamples`
- [ ] 涉及壳能力变更（`shellapi.Specs`）时已确保 Windows 与 macOS 双端契约一致
- [ ] 用户可见变更已补充到 `CHANGELOG.md`
