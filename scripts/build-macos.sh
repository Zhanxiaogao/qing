#!/usr/bin/env bash
# 构建 macOS .app（与 scripts/build-windows.sh 对等的 mac 本地构建入口）
#
# 用法：
#   scripts/build-macos.sh [--arch arm64|amd64] [--out <dir>] [--no-zip]
#     --arch    目标芯片，默认本机架构（arm64 / amd64 自动映射）
#     --out     输出目录，默认 dist/macos
#     --no-zip  只产出 .app，不打 zip
#
# 产物：
#   <out>/qing                       darwin 裸二进制（CGO_ENABLED=0 + purego）
#   <out>/qing.app/                  可双击的 .app（Info.plist + qing.icns + ui/ + ad-hoc 签名）
#   <out>/qing-<ver>-mac-<arch>.zip  分发 zip
#
# 前置依赖：node + npm（构建新前端；缺 Node 直接报错，QING_SKIP_FRONTEND=1 显式跳过）、
#           go、python3、macOS 自带的 sips / iconutil / codesign。
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CORE_DIR="$SCRIPT_DIR/../src/core"
ASSETS_DIR="$SCRIPT_DIR/../src/assets"
REPO_DIR="$SCRIPT_DIR/.."
OUT_DIR="$REPO_DIR/dist/macos"

# 本机架构映射：uname -m 的 x86_64 → Go 的 amd64（Rosetta shell 下也正确）
ARCH="$(uname -m | sed 's/^x86_64$/amd64/')"
NO_ZIP=0
while [ $# -gt 0 ]; do
  case "$1" in
    --arch)   ARCH="$2"; shift 2 ;;
    --out)    OUT_DIR="$2"; shift 2 ;;
    --no-zip) NO_ZIP=1; shift ;;
    *) echo "未知参数: $1（支持 --arch/--out/--no-zip）" >&2; exit 2 ;;
  esac
done
case "$ARCH" in
  arm64|amd64) ;;
  *) echo "错误：--arch 仅支持 arm64 / amd64，得到 $ARCH" >&2; exit 2 ;;
esac

echo "==> 检查构建环境"
if ! command -v go >/dev/null; then
  echo "错误：未找到 go，请先安装 Go" >&2
  exit 1
fi

echo "==> 确保 .icns 图标存在（缺失时由 scripts/make_icns.py 从 src/assets/icon.ico 生成）"
if [ ! -f "$ASSETS_DIR/icon.icns" ]; then
  python3 "$SCRIPT_DIR/make_icns.py"
else
  echo "    已存在 src/assets/icon.icns，跳过"
fi

# 产物由 //go:embed 在 go build 时打包，新前端必须先建（缺 Node 报错；QING_SKIP_FRONTEND=1 跳过）
"$SCRIPT_DIR/build-frontend.sh"

echo "==> 构建 macOS 壳（CGO_ENABLED=0 + purego，无 CGO 依赖，可跨芯片编译）"
if [ -z "${QING_VERSION:-}" ] && [ -f "$REPO_DIR/VERSION" ]; then
  QING_VERSION="$(grep -E -v '^[[:space:]]*(#|$)' "$REPO_DIR/VERSION" | head -n 1 | tr -d '\r\n ')"
fi
QING_VERSION="${QING_VERSION:-$(git -C "$REPO_DIR" describe --tags --abbrev=0 2>/dev/null || echo dev)}"
mkdir -p "$OUT_DIR"
cd "$CORE_DIR"
CGO_ENABLED=0 GOOS=darwin GOARCH="$ARCH" \
  go build -tags "http2legacy purego" \
  -ldflags "-s -w -X qing/core/internal/appver.Version=${QING_VERSION}" \
  -o "$OUT_DIR/qing" ./cmd/desktop-mac
cd "$REPO_DIR"

echo "==> 打包 .app（Info.plist + Resources/qing.icns + ad-hoc 签名 + zip）"
PKG_ARGS=(--binary "$OUT_DIR/qing" --arch "$ARCH" --out "$OUT_DIR" --version "$QING_VERSION")
if [ "$NO_ZIP" = 1 ]; then
  PKG_ARGS+=(--no-zip)
fi
python3 "$SCRIPT_DIR/build-macos-app.py" "${PKG_ARGS[@]}"

echo "==> 完成"
ls -lh "$OUT_DIR/qing.app/Contents/MacOS/qing" "$OUT_DIR"/qing-*-mac-*.zip
echo ""
echo "本机运行：open \"$OUT_DIR/qing.app\""
