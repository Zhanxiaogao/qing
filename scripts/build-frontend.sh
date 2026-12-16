#!/usr/bin/env bash
# 构建新前端：frontend/ → src/core/internal/uisrv/dist/app/
#
# 内核经 //go:embed all:dist 在 **go build 时**打包产物，所以三个入口都必须
# 「先建前端、后 go build」，且共用本脚本：scripts/build-macos.sh、
# scripts/build-windows.sh、.github/workflows/macos.yml。
#
# 为什么缺 Node 直接报错而不是跳过：产物缺失时内核不报错，已迁移的路由一律回退
# 旧前端（src/core/internal/uisrv/ui_newui.go serveNewUI）——漏建前端打出来的包
# 看起来一切正常，只是没有新前端。
#
# 环境变量：
#   QING_SKIP_FRONTEND=1   显式跳过构建并打印警告，只给「明知这次不要新前端」的
#                          场合：本次 go build 打进去的是磁盘上已有的 dist/app/；
#                          从未构建过就是空产物（已迁移路由回退旧前端）。
#
# 前置依赖：node + npm（版本要求见 frontend/package.json 的 engines）与已安装的
# 依赖（frontend/node_modules；没有就先 cd frontend && npm ci）。
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
FRONTEND_DIR="$REPO_DIR/frontend"
DIST_APP="$REPO_DIR/src/core/internal/uisrv/dist/app"

# 有产物 = dist/app/ 下至少一个入口 HTML
has_frontend_product() {
  find "$DIST_APP" -maxdepth 1 -name '*.html' 2>/dev/null | grep -q .
}

if [ "${QING_SKIP_FRONTEND:-}" = "1" ]; then
  echo "警告：QING_SKIP_FRONTEND=1 —— 跳过新前端构建" >&2
  if has_frontend_product; then
    echo "      本次构建沿用磁盘上已有的 $DIST_APP（构建时间未知，可能已过期）" >&2
  else
    echo "      $DIST_APP 下没有入口 HTML：本次构建的包不含新前端，已迁移路由会回退旧前端" >&2
  fi
  exit 0
fi

echo "==> 构建新前端（frontend/ → src/core/internal/uisrv/dist/app/，须先于 go build）"
if ! command -v node >/dev/null || ! command -v npm >/dev/null; then
  echo "错误：未找到 node / npm，无法构建新前端——请先安装 Node（版本要求见 frontend/package.json 的 engines）" >&2
  echo "      明知这次不要新前端时，可用 QING_SKIP_FRONTEND=1 显式跳过" >&2
  exit 1
fi
if [ ! -d "$FRONTEND_DIR/node_modules" ]; then
  echo "错误：frontend/node_modules 不存在——先 cd frontend && npm ci" >&2
  exit 1
fi

(cd "$FRONTEND_DIR" && npm run build)

if ! has_frontend_product; then
  echo "错误：前端构建完成但 $DIST_APP 下没有入口 HTML——检查 frontend/vite.config.ts 的 outDir" >&2
  exit 1
fi
