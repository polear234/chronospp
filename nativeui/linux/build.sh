#!/bin/sh
# Build the Chronospp Linux native window host (GTK3 + WebKit2GTK 4.1).
#
# Dependencies (Debian/Ubuntu):
#   sudo apt-get install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
#
# The resulting binary is nativeui/linux/bin/chronos-webview.  Put it on PATH
# or point CHRONOS_WEBVIEW_HOST at it; the Chronospp runtime launches it for
# import "window".
set -eu

cd "$(dirname "$0")"

CC="${CC:-cc}"
PKG_CONFIG="${PKG_CONFIG:-pkg-config}"

if ! command -v "$PKG_CONFIG" >/dev/null 2>&1; then
    echo "build.sh: pkg-config not found (install pkg-config and the GTK/WebKit dev packages)" >&2
    exit 1
fi

if ! "$PKG_CONFIG" --exists gtk+-3.0 webkit2gtk-4.1; then
    echo "build.sh: missing gtk+-3.0 or webkit2gtk-4.1 development files" >&2
    echo "build.sh: Debian/Ubuntu: sudo apt-get install libgtk-3-dev libwebkit2gtk-4.1-dev" >&2
    echo "build.sh: Fedora: sudo dnf install gtk3-devel webkit2gtk4.1-devel" >&2
    echo "build.sh: Arch: sudo pacman -S gtk3 webkit2gtk-4.1" >&2
    exit 1
fi

mkdir -p bin

# shellcheck disable=SC2046
"$CC" -O2 -Wall -Wextra -std=gnu11 \
    $("$PKG_CONFIG" --cflags gtk+-3.0 webkit2gtk-4.1) \
    ChronosWebView.c \
    $("$PKG_CONFIG" --libs gtk+-3.0 webkit2gtk-4.1) \
    -o bin/chronos-webview

echo "built nativeui/linux/bin/chronos-webview"
