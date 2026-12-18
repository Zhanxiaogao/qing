#!/usr/bin/env bash
# 构建 Windows 绿色版 exe
#
# 前置依赖（Debian/Ubuntu）：
#   sudo apt-get install -y gcc-mingw-w64-x86-64 g++-mingw-w64-x86-64
#   node + npm（构建新前端；缺 Node 直接报错，QING_SKIP_FRONTEND=1 显式跳过）
#
# 注意：webview_go 的 WebView2 头依赖 Windows SDK 的 EventToken.h，
# MinGW 环境下需补齐（本脚本会自动处理）。
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CORE_DIR="$SCRIPT_DIR/../src/core"
OUT_DIR="$SCRIPT_DIR/../dist/windows"

# 产物由 //go:embed 在 go build 时打包，新前端必须先建（缺 Node 报错；QING_SKIP_FRONTEND=1 跳过）
"$SCRIPT_DIR/build-frontend.sh"

echo "==> 检查交叉编译器"
if ! command -v x86_64-w64-mingw32-gcc >/dev/null; then
  echo "错误：未找到 x86_64-w64-mingw32-gcc，请先安装 gcc-mingw-w64-x86-64" >&2
  exit 1
fi

echo "==> 补齐 EventToken.h（MinGW 缺失的 Windows SDK 头）"
MINGW_INC="/usr/x86_64-w64-mingw32/include"
if [ ! -f "$MINGW_INC/EventToken.h" ]; then
  if [ -w "$MINGW_INC" ]; then
    cat > "$MINGW_INC/EventToken.h" << 'EOF'
#ifndef __EventToken_h__
#define __EventToken_h__
typedef struct EventRegistrationToken { __int64 value; } EventRegistrationToken;
#endif
EOF
  elif command -v sudo >/dev/null; then
    sudo tee "$MINGW_INC/EventToken.h" > /dev/null << 'EOF'
#ifndef __EventToken_h__
#define __EventToken_h__
typedef struct EventRegistrationToken { __int64 value; } EventRegistrationToken;
#endif
EOF
  else
    echo "错误：无权限写入 $MINGW_INC/EventToken.h，请以 root 或 sudo 运行。" >&2
    exit 1
  fi
  echo "    已写入 $MINGW_INC/EventToken.h"
else
  echo "    已存在，跳过"
fi

echo "==> 生成程序资源（图标为入库的设计稿产物 src/assets/icon.ico，构建只做 windres 链接）"
ASSETS_DIR="$SCRIPT_DIR/../src/assets"
if [ -f "$ASSETS_DIR/icon.ico" ] && [ -f "$ASSETS_DIR/app.rc" ]; then
  x86_64-w64-mingw32-windres "$ASSETS_DIR/app.rc" -O coff \
    -o "$CORE_DIR/cmd/desktop/app.syso"
  echo "    已生成 app.syso（含图标 + 版本信息）"
else
  echo "    未找到图标资源，跳过"
fi

echo "==> 构建 Windows GUI exe"
if [ -z "${QING_VERSION:-}" ] && [ -f "$SCRIPT_DIR/../VERSION" ]; then
  QING_VERSION="$(grep -E -v '^[[:space:]]*(#|$)' "$SCRIPT_DIR/../VERSION" | head -n 1 | tr -d '\r\n ')"
fi
QING_VERSION="${QING_VERSION:-$(git -C "$SCRIPT_DIR/.." describe --tags --abbrev=0 2>/dev/null || echo dev)}"
mkdir -p "$OUT_DIR"
cd "$CORE_DIR"
GOOS=windows GOARCH=amd64 CGO_ENABLED=1 \
  CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++ \
  go build -tags http2legacy -ldflags "-H windowsgui -s -w -X qing/core/internal/appver.Version=${QING_VERSION}" \
  -o "$OUT_DIR/qing.exe" ./cmd/desktop

echo "==> 打包 zip"
cp "$SCRIPT_DIR/../LICENSE" "$SCRIPT_DIR/../THIRD_PARTY_NOTICES.md" "$SCRIPT_DIR/../README.md" "$OUT_DIR/"
cd "$OUT_DIR"
rm -f ../qing-Windows.zip
zip -q ../qing-Windows.zip qing.exe LICENSE THIRD_PARTY_NOTICES.md README.md
cd "$SCRIPT_DIR/.."

echo "==> 完成"
ls -lh "$OUT_DIR/qing.exe" dist/qing-Windows.zip
echo ""
echo "依赖检查（应仅含 Windows 系统 DLL）："
x86_64-w64-mingw32-objdump -p "$OUT_DIR/qing.exe" | grep "DLL Name"
