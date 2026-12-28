#!/usr/bin/env sh
# 构建 Android 宿主启动包装器（桌面宿主命令行协议 -> Android Activity 文件协议）。
# 用法: GO=/path/to/go sh nativeui/android/host/build.sh [输出路径]
set -eu

HERE="$(cd "$(dirname "$0")" && pwd)"
GO_BIN="${GO:-go}"
GOOS_TARGET="${GOOS_TARGET:-android}"
GOARCH_TARGET="${GOARCH_TARGET:-arm64}"
OUT="${1:-$HERE/../bin/chronos-webview-android}"

mkdir -p "$(dirname "$OUT")"
CGO_ENABLED=0 GOOS="$GOOS_TARGET" GOARCH="$GOARCH_TARGET" \
    "$GO_BIN" build -trimpath -ldflags "-s -w" -o "$OUT" "$HERE"
echo "✓ 构建完成: $OUT"
