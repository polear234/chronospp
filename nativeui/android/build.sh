#!/usr/bin/env sh
# Chronospp Android WebView 宿主 —— Gradle-less APK 构建脚本
#
# 用法:
#   sh build.sh [输出APK路径]
#   sh build.sh --test [输出APK路径]   先跑纯 JVM 协议测试再构建 APK
#   sh build.sh --test-only            只跑纯 JVM 协议测试
#
# 依赖:
#   Android SDK: build-tools 34.0.0（aapt2/d8.jar/apksigner.jar/zipalign）与 platforms/android-34/android.jar
#   JDK 17（javac/java/jar/keytool）
#   ANDROID_HOME 或 ANDROID_SDK_ROOT 指向 SDK（默认 $HOME/Android/Sdk）
set -eu

HERE="$(cd "$(dirname "$0")" && pwd)"
to_unix() {
    if command -v cygpath >/dev/null 2>&1; then
        cygpath -u "$1" 2>/dev/null || printf '%s' "$1"
    else
        printf '%s' "$1"
    fi
}
SDK="$(to_unix "${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Android/Sdk}}")"
if [ -z "${BT:-}" ]; then
    if [ -d "$SDK/build-tools/34.0.0" ]; then
        BT="$SDK/build-tools/34.0.0"
    else
        BT="$(ls -d "$SDK"/build-tools/* 2>/dev/null | sort -V | tail -1 || true)"
    fi
fi
if [ -z "${PLAT:-}" ]; then
    if [ -f "$SDK/platforms/android-34/android.jar" ]; then
        PLAT="$SDK/platforms/android-34/android.jar"
    else
        PLAT="$(ls "$SDK"/platforms/android-*/android.jar 2>/dev/null | sort -V | tail -1 || true)"
    fi
fi
if [ -z "$BT" ] || [ ! -d "$BT" ]; then
    echo "错误：找不到 Android build-tools（SDK=$SDK）" >&2
    exit 1
fi
if [ -z "$PLAT" ] || [ ! -f "$PLAT" ]; then
    echo "错误：找不到 android.jar（SDK=$SDK）" >&2
    exit 1
fi

JAVA_BIN=""
JAVA_HOME_POSIX=""
if [ -n "${JAVA_HOME:-}" ]; then
    JAVA_HOME_POSIX="$(to_unix "$JAVA_HOME")"
fi
if [ -n "$JAVA_HOME_POSIX" ] && [ -x "$JAVA_HOME_POSIX/bin/java" ]; then
    JAVA_BIN="$JAVA_HOME_POSIX/bin"
elif [ -n "$JAVA_HOME_POSIX" ] && [ -x "$JAVA_HOME_POSIX/bin/java.exe" ]; then
    JAVA_BIN="$JAVA_HOME_POSIX/bin"
elif command -v java >/dev/null 2>&1; then
    JAVA_BIN="$(dirname "$(command -v java)")"
fi
if [ -z "$JAVA_BIN" ]; then
    echo "错误：找不到 JDK（需要 javac/java/jar/keytool；请设置 JAVA_HOME）" >&2
    exit 1
fi
JAVA="$JAVA_BIN/java"
JAVAC="$JAVA_BIN/javac"
JAR="$JAVA_BIN/jar"
KEYTOOL="$JAVA_BIN/keytool"
[ -x "$JAVA" ] || JAVA="$JAVA_BIN/java.exe"
[ -x "$JAVAC" ] || JAVAC="$JAVA_BIN/javac.exe"
[ -x "$JAR" ] || JAR="$JAVA_BIN/jar.exe"
[ -x "$KEYTOOL" ] || KEYTOOL="$JAVA_BIN/keytool.exe"

winpath() {
    if command -v cygpath >/dev/null 2>&1; then
        cygpath -w "$1"
    else
        printf '%s' "$1"
    fi
}

find_tool() {
    name="$1"
    if [ -x "$BT/$name" ]; then printf '%s' "$BT/$name"
    elif [ -x "$BT/$name.exe" ]; then printf '%s' "$BT/$name.exe"
    else return 1; fi
}
AAPT2="$(find_tool aapt2 || true)"
ZIPALIGN="$(find_tool zipalign || true)"
D8JAR="$BT/lib/d8.jar"
APKSIGNERJAR="$BT/lib/apksigner.jar"
if [ -z "$AAPT2" ] || [ -z "$ZIPALIGN" ] || [ ! -f "$D8JAR" ] || [ ! -f "$APKSIGNERJAR" ]; then
    echo "错误：build-tools 缺少 aapt2/zipalign/d8.jar/apksigner.jar（BT=$BT）" >&2
    exit 1
fi

BUILD="$HERE/.build"
MANIFEST="$HERE/app/src/main/AndroidManifest.xml"
SRC_JAVA="$HERE/app/src/main/java"
TESTS="$HERE/tests/HostCoreTest.java"
TESTS_OUTPUT="$HERE/tests/HostOutputTest.java"

TEST_MODE=0
TEST_ONLY=0
if [ "${1:-}" = "--test" ]; then TEST_MODE=1; shift; fi
if [ "${1:-}" = "--test-only" ]; then TEST_MODE=1; TEST_ONLY=1; shift; fi
OUT="${1:-$HERE/bin/chronos-webview.apk}"

rm -rf "$BUILD"
mkdir -p "$BUILD/classes" "$BUILD/dex" "$BUILD/gen"

if [ "$TEST_MODE" = 1 ]; then
    echo "==> 0/5 纯 JVM 协议测试"
    mkdir -p "$BUILD/test-classes"
    mkdir -p "$BUILD/test-tmp"
    "$JAVAC" -encoding UTF-8 -nowarn -source 8 -target 8 -Xlint:-options -d "$(winpath "$BUILD/test-classes")" \
        "$(winpath "$SRC_JAVA/com/chronos/webview/HostConfig.java")" \
        "$(winpath "$SRC_JAVA/com/chronos/webview/HostCore.java")" \
        "$(winpath "$SRC_JAVA/com/chronos/webview/HostOutput.java")" \
        "$(winpath "$TESTS")" "$(winpath "$TESTS_OUTPUT")"
    "$JAVA" -Djava.io.tmpdir="$(winpath "$BUILD/test-tmp")" -cp "$(winpath "$BUILD/test-classes")" \
        com.chronos.webview.HostCoreTest
    "$JAVA" -Djava.io.tmpdir="$(winpath "$BUILD/test-tmp")" -cp "$(winpath "$BUILD/test-classes")" \
        com.chronos.webview.HostOutputTest
    if [ "$TEST_ONLY" = 1 ]; then
        exit 0
    fi
fi

echo "  SDK: $SDK"
echo "  build-tools: $(basename "$BT")"
echo "  platform: $(basename "$(dirname "$PLAT")")"
echo "  JDK: $JAVA_BIN"

echo "==> 1/5 链接资源与 Manifest"
"$AAPT2" link -o "$(winpath "$BUILD/base.apk")" -I "$(winpath "$PLAT")" \
    --manifest "$(winpath "$MANIFEST")" --java "$(winpath "$BUILD/gen")"

echo "==> 2/5 编译 Java"
JAVA_FILES=""
for f in $(find "$SRC_JAVA" -name '*.java' | sort); do
    JAVA_FILES="$JAVA_FILES $(winpath "$f")"
done
# shellcheck disable=SC2086
"$JAVAC" -encoding UTF-8 -nowarn -source 8 -target 8 -Xlint:-options -bootclasspath "$(winpath "$PLAT")" \
    -classpath "$(winpath "$PLAT")" -d "$(winpath "$BUILD/classes")" $JAVA_FILES

echo "==> 3/5 转 dex"
"$JAR" cf "$(winpath "$BUILD/classes.jar")" -C "$(winpath "$BUILD/classes")" .
"$JAVA" -cp "$(winpath "$D8JAR")" com.android.tools.r8.D8 \
    --lib "$(winpath "$PLAT")" --min-api 26 --output "$(winpath "$BUILD/dex")" \
    "$(winpath "$BUILD/classes.jar")"

echo "==> 4/5 组装 APK"
"$JAR" uf "$(winpath "$BUILD/base.apk")" -C "$(winpath "$BUILD/dex")" classes.dex
"$ZIPALIGN" -f 4 "$(winpath "$BUILD/base.apk")" "$(winpath "$BUILD/aligned.apk")"

echo "==> 5/5 签名"
KS="$HERE/chronos-webview.keystore"
if [ ! -f "$KS" ]; then
    "$KEYTOOL" -genkeypair -keystore "$(winpath "$KS")" -alias chronos-webview \
        -keyalg RSA -keysize 2048 -storetype PKCS12 -validity 10000 \
        -storepass android -keypass android \
        -dname "CN=Chronospp WebView, OU=Dev, O=Chronospp, L=CN, ST=CN, C=CN" >/dev/null 2>&1
fi
mkdir -p "$(dirname "$OUT")"
"$JAVA" -jar "$(winpath "$APKSIGNERJAR")" sign --ks "$(winpath "$KS")" \
    --ks-pass pass:android --key-pass pass:android \
    --out "$(winpath "$OUT")" "$(winpath "$BUILD/aligned.apk")"

echo ""
echo "✓ 构建完成: $OUT"
ls -lh "$OUT"
