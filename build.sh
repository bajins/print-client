#!/usr/bin/env bash
# 构建脚本：编译 print-client + client-util，打包为平台分发包。
# Windows 下自动设 CGO_ENABLED=1 + MSYS2 mingw64 PATH，并用 ldd 复制 DLL 依赖。
# Unix 下需 libcups2-dev/libavahi-client-dev 已装。
#
# 用法：
#   bash build.sh              # 编译 + 打包到 dist/
#   bash build.sh --no-pack    # 仅编译到 dist/，不打包
set -e
cd "$(dirname "$0")"

NO_PACK=false
if [ "$1" = "--no-pack" ]; then
  NO_PACK=true
fi

# 确保 go 在 PATH（某些 shell 环境不含 go 安装目录）
if ! command -v go >/dev/null 2>&1; then
  for p in "/c/Program Files/Go/bin" "/c/Go/bin" "$LOCALAPPDATA/Programs/Go/bin" "$USERPROFILE/go/bin"; do
    if [ -x "$p/go.exe" ] || [ -x "$p/go" ]; then export PATH="$p:$PATH"; break; fi
  done
fi

EXT=""
GOOS="$(go env GOOS)"
ARCH="$(go env GOARCH)"

if [ "$GOOS" = "windows" ]; then
  EXT=".exe"
  # CGo 需要 gcc + cairo/poppler（MSYS2 mingw64）
  export CGO_ENABLED=1
  if [ -d /c/msys64/mingw64/bin ]; then
    export PATH="/c/msys64/mingw64/bin:$PATH"
    # MSYS2 的 /tmp 映射到 C:\msys64\tmp，首次安装可能不存在，
    # Go 工具链和 gcc 依赖此目录作为临时工作目录，缺失会导致构建失败。
    mkdir -p /c/msys64/tmp
  fi
fi

# 统一 arch 标识
case "$ARCH" in
  amd64)  ARCH_TAG="x86_64" ;;
  arm64)  ARCH_TAG="aarch64" ;;
  *)      ARCH_TAG="$ARCH" ;;
esac

DIST_NAME="print-client-${GOOS}-${ARCH_TAG}"
DIST_DIR="dist/${DIST_NAME}"
mkdir -p "$DIST_DIR"

echo ">>> build print-client -> $DIST_DIR/"
go build -o "${DIST_DIR}/print-client${EXT}" .

echo ">>> build client-util -> $DIST_DIR/"
go build -o "${DIST_DIR}/client-util${EXT}" ./client-util

# Windows: 复制 mingw64 DLL 依赖（CGo cairo/poppler/glib）到产物目录
if [ -n "$EXT" ]; then
  echo ">>> copy mingw DLLs (CGo deps) to $DIST_DIR/"
  # 优先用 MSYS2 的 ldd（git bash 的 ldd 输出绝对路径 /c/msys64/mingw64/ 会使 sed 转换出错）
  LDD=""
  if [ -x /c/msys64/usr/bin/ldd ]; then
    LDD=/c/msys64/usr/bin/ldd
  elif command -v ldd >/dev/null 2>&1; then
    LDD=ldd
  fi
  if [ -n "$LDD" ]; then
    "$LDD" "${DIST_DIR}/print-client${EXT}" | grep "/mingw64/" | awk '{print $3}' \
      | sed 's|/mingw64|/c/msys64/mingw64|' | sort -u | while read -r d; do
      [ -f "$d" ] && cp -n "$d" "$DIST_DIR/" && echo "copied: $(basename "$d")"
    done
  else
    echo "WARN: ldd 不可用，未复制 DLL。运行时需 PATH 含 C:\\msys64\\mingw64\\bin"
  fi
fi

echo ">>> $DIST_DIR/ 内容"
ls -la "$DIST_DIR/"

# 打包
if [ "$NO_PACK" = true ]; then
  echo ">>> 跳过打包（--no-pack）"
  exit 0
fi

if [ "$GOOS" = "windows" ]; then
  echo ">>> pack $DIST_NAME.zip"
  if command -v zip >/dev/null 2>&1; then
    cd dist
    zip -r "${DIST_NAME}.zip" "$DIST_NAME"
    cd ..
  else
    DIST_DIR_ABS="$(cygpath -w "$PWD/$DIST_DIR" 2>/dev/null || echo "$PWD/$DIST_DIR")"
    DIST_ABS="$(cygpath -w "$PWD/dist" 2>/dev/null || echo "$PWD/dist")"
    powershell.exe -NoProfile -Command \
      "Compress-Archive -Path '${DIST_DIR_ABS}' -DestinationPath '${DIST_ABS}\\${DIST_NAME}.zip' -Force"
  fi
else
  echo ">>> pack $DIST_NAME.tar.gz"
  cd dist
  tar czf "${DIST_NAME}.tar.gz" "$DIST_NAME"
  cd ..
fi

echo ">>> dist/ 内容"
ls -lh dist/
