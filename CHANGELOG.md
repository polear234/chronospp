# 更新日志

## 未发布 —— crypto.sha256File、server 4MB 请求体与 CBE 64 位文件状态

- **`crypto.sha256File(path)`（解释器/AOT/CBE 三端）**：按块流式读取文件并返回小写 SHA-256，不把整个文件读入内存；参数个数/类型与打开/读取错误文案三端一致。解释器用 Go `sha256.New` + `io.Copy`，AOT 运行时同样流式读取，CBE 运行时新增增量 SHA-256 上下文（`RtSha256Stream`）和 `rt_crypto_sha256file`。
- **server 请求体上限 1MB → 4MB**：解释器、AOT、CBE 的 HTTP server 模块统一提升；CBE 服务端原始请求缓冲上限提升到 8MB，支持 1MB base64 分片请求。
- **CBE Windows 大文件支持**：`stat` 统一走 `RtStat`（Windows `_stat64`，POSIX `stat`），修复超过 2GB 文件 `fs.exists/fs.isDir/fs.size/os.exists` 失败的问题；LanDrop 2GB 上传验证依赖此修复。
- **验证**：三端 `sha256File` 边界探针（0/1/55/56/63/64/65/127/128/129/65535/65536/65537/1MB±1/2MB+1）与 Node `crypto` 一致；CBE 2GB+10 字节稀疏文件 `fs.exists/fs.size` 正常；LanDrop CBE/解释器 smoke 与真实 2GB 上传探针通过；`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 通过；`./interpreter ./ir ./lexer ./parser` 包测试通过；根包定向测试（`TestCBackendCryptoSha256File`、`TestAOTParityCryptoSha256File`、CBE/AOT Server/Fs/Os/Modules）通过；根包完整 `go test ./...` 在工具 10 分钟上限内未跑完（326 个测试，日志未见失败）。
- **文档**：`docs/BACKEND.md`（server 4MB、crypto `sha256File`）、`docs/AOT_PARITY.md`（crypto/server 行）、`README.md` / `README.en.md` 模块表同步。

## 未发布 —— AOT Android 交叉编译修复与 nil 赋值表达式

- **AOT Android 交叉编译**：`aot_ffi_unix.txt` 的平台标签排除 `android`，`aot_ffi_other.txt` 覆盖 `android`（与解释器 `builtin_ffi_android.go` 的不可用行为一致）；`chpp aot landrop.chpp --target android arm64` 现在可生成 PIE ELF 原生可执行文件，用于打包进 Android APK。
- **nil 赋值表达式**：AOT 赋值表达式生成的临时变量（`__as`/`__rhs`/`__obj` 等）改为显式 `var ... any = ...`，修复 `STATE["uploads"][id] = nil` 等代码生成 `__as := nil` 导致的 Go 编译错误；不影响已有非 nil 赋值语义。
- 验证：`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build`、`TestAOTParityLooseTypesAndIndexAssign`、`TestAOTParitySliceAssignSemantics`、`TestAOTParityIncDec`、`TestAOTParityAssignmentOrderCBEExample`、`TestAOTParityPointerCBEExample`、`TestAOTParityFFIModule*` 通过；Windows/Android 目标均可编译 LanDrop（Android 产物 9.4 MB）。
- 文档：`docs/AOT.md` 补充 Android 目标说明。

## 未发布 —— 下标越界反馈：`index out of bounds: 下标 (length 长度)`

- **行为变更（解释器 / AOT / CBE 三端一致）**：数组与字符串下标越界读取不再静默返回 `nil`，改为运行时可捕获错误，消息包含原始下标与容器长度，例如 `index out of bounds: 3 (length 3)`、`index out of bounds: -4 (length 3)`；字符串长度按 rune 计算（`"中文"[-3]` → `index out of bounds: -3 (length 2)`）。
- 数组越界写、复合赋值、下标自增/自减与切片赋值目标的越界错误统一改为 `index out of bounds: 下标 (length 长度)`；负索引读仍支持（`a[-1]`），字典缺失键仍返回 `nil`，切片越界仍收敛不报错。
- 解释器新增 `indexOutOfBoundsError` 统一数组/字符串读与各赋值目标路径；AOT 运行时新增 `aotIndexOutOfBounds`（`aotIndexGet`/`aotIndexGetAssign`/`aotIndexSet`）；CBE 运行时新增 `rt_index_out_of_bounds`（`rt_index_get`/`rt_index_get_assign`/`rt_index_set`）。
- 示例/测试：新增 `examples/cbe/index_bounds.chpp`、`TestCBackendIndexBoundsExample`、`TestAOTParityIndexBoundsCBEExample`、`interpreter/index_bounds_test.go`（越界读/写/复合赋值、负索引、字符串 rune、字典缺失、切片收敛）。
- `examples/cbe/collections.chpp` 的越界读取从“打印 nil”改为 `try/catch` 捕获并打印错误（跟随新语义）；`examples/cbe/collections.chpp` 的 `TestCBackendCollectionsExample` 随三端输出更新。
- 文档：`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md` 更新下标语义与测试说明。
- 验证：`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 通过；根包测试分组（CBE 非窗口 105、AOT 非窗口 91、其余 67、CBE 窗口 30、AOT/解释器窗口与 FFI 35）及 `./interpreter ./ir ./lexer ./parser` 全部通过（耗时拆分执行，无超时失败）。

## 未发布 —— Android 宿主启动包装器（chronos-webview-android）与三端协议测试

- **新增 `nativeui/android/host/`（Go 程序 `chronos-webview-android`）**：把桌面版 `chronos-webview` 的命令行/环境变量
  协议桥接到 Android 宿主 APK 的 `request` JSON 与输出文件协议，解释器/Go AOT/CBE 的 `window` 模块无需改动，
  在 Android 上把 `CHRONOS_WEBVIEW_HOST` 指向包装器即可。包装器负责：
  - 在共享目录创建唯一会话目录（默认 `/sdcard/Android/data/com.chronos.webview/files/chronos-webview`，
    `CHRONOS_WEBVIEW_ANDROID_DIR` 可覆盖），写 `request.json`，通过
    `am start -n com.chronos.webview/.ChronosWebViewActivity --es request <path>` 启动 Activity；
  - 15ms 轮询宿主的 `messagesOut`/`eventsOut`/`stderrOut`/`resultOut`，把消息/事件实时写到 stdout
    （`@chronos-event ` 前缀与桌面宿主一致）或运行时指定的 `CHRONOS_WEBVIEW_MESSAGES_OUT`/`EVENTS_OUT` 文件；
  - 把运行时 `CHRONOS_WEBVIEW_CONTROL_OUT` 的新增内容转发到宿主 control 文件（`emit` 事件与
    `@chronos-host` 动态控制命令因此可用）；
  - 复制宿主 `evalOut` 到运行时 `CHRONOS_WEBVIEW_EVAL_OUT`，`pickFolder`/`pickFile` 读取 `pickOut` 写到 stdout；
    非零结果把宿主 stderr 原样返回并透传退出码；
  - `openHtml`/`loadHtml` 的临时 HTML 复制到会话目录；`openFile`/`loadFile` 文件已在共享目录时直接使用，
    否则只复制 HTML 文件（不复制同目录相对资源，文档已注明）。
- **环境变量**：`CHRONOS_WEBVIEW_ANDROID_AM`（默认 `am`）、`CHRONOS_WEBVIEW_ANDROID_ACTIVITY`（默认
  `com.chronos.webview/.ChronosWebViewActivity`）、`CHRONOS_WEBVIEW_ANDROID_DIR`、
  `CHRONOS_WEBVIEW_ANDROID_KEEP`（保留会话目录排查）；`CHRONOS_WEBVIEW_DATA` 不传给 Android 宿主（系统管理 WebView 数据）。
- **测试替身**：`nativeui/android/host/testdata/fakeam/` 模拟 `am start`（父进程立即返回、子进程按 Activity 文件协议
  运行），测试用 `examples/cbe/window_android_wrapper.chpp` 验证消息/事件/`win.emit`/`win.close`/`evalOut` 往返。
- **三端测试**：新增 `TestInterpreterWindowAndroidWrapperExample`、`TestCBackendWindowAndroidWrapperExample`、
  `TestAOTParityWindowAndroidWrapperCBEExample`、`TestCBackendWindowAndroidWrapperPickFolderExample`、
  `TestAOTParityWindowAndroidWrapperPickFolderCBEExample`、`TestCBackendWindowAndroidWrapperErrorsExample`、
  `TestAOTParityWindowAndroidWrapperErrorsCBEExample`；全部通过（解释器/CBE/AOT 输出一致；fake host 失败错误文案一致）。
- **文档**：`docs/NATIVE_UI.md` 新增 Android 启动包装器章节（流程图、构建、环境变量表、共享目录与权限限制）、
  `docs/MODULES.md`、`docs/BACKEND.md`、`docs/AOT.md`、`docs/AOT_PARITY.md`、`cbe.go` 帮助同步更新。
- **构建脚本**：新增 `nativeui/android/host/build.sh`（纯 Go，`CGO_ENABLED=0 GOOS=android GOARCH=arm64`，
  不需要 NDK）。

验证：

- 本地交叉编译：`CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o chronos-webview-android ./nativeui/android/host`
  成功（约 2.1 MB）；`GO=<go> sh nativeui/android/host/build.sh <out>` 成功；Windows 宿主沿用已构建的
  `nativeui/windows/bin/chronos-webview.exe` 并通过全部窗口测试（本轮未重新构建 C# 宿主）。
- 新测试：`go test -run '^(TestInterpreterWindowAndroidWrapperExample|TestCBackendWindowAndroidWrapper.*|TestAOTParityWindowAndroidWrapper.*)$' -v .`
  → 7 项全部 PASS（`ok chronospp 49.622s`）。
- 全量回归（Windows 本机，按组拆分；本轮所有新增/修改后重跑）：
  `TestCBackendWindow*`（含 Android 包装器）`ok 342.144s`；`TestAOTParityWindow*` + `TestInterpreterWindow*`
  `ok 240.223s`；非窗口 `TestCBackend*` `ok 549.062s`；非窗口 `TestAOT*` `ok 182.269s`；其余主包测试
  `ok 24.352s`；子包 `go test ./ast ./cbackend ./examples/sqlite ./examples/todo ./interpreter ./ir ./lexer
  ./nativeui/android/host ./object ./parser ./repl ./token` 中所有有测试的包 `ok`，无测试文件的包显示 `no test files`。
- 基线：`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build`、`gofmt -l`（无输出）全部通过。
- **未验证**：本机无 Android 设备，fake am 只验证包装器协议转发；真实 Activity 启动、Android WebView 渲染、
  JS 桥与共享目录权限待设备验证。

## 未发布 —— Apple Design / App Craft Pro 风格视觉验收页面与三端窗口测试

- 新增 `examples/window_apple_demo.html`：按 App Craft Pro V3.0 空间液态光学与 Apple Design 思路制作的视觉演示页，
  包含四极柔光底场、清透玻璃卡片、顶左镜面亮棱、同色焦散底影、同心圆角（外 32 / 内 22）、呼吸光球、翡翠星花与
  「完成于 23:30」时间戳、日光 ↔ 暗夜 Mica 双主题、`prefers-reduced-motion` / `prefers-reduced-transparency` 降级、
  纯 SVG 线性图标、开源思源字体栈与 `tabular-nums`。
- 页面 JavaScript 读取计算样式并回传验收指标：`backdrop-filter` 支持（含 `-webkit-` 前缀回退）、实际玻璃模糊、
  双列 CSS Grid、标题字号、呼吸动画名、CSS 变量 `--accent`；通过 `window.chronos.send/on` 与原生双向桥，
  原生 `win.emit("setAccent", ...)` 后页面更新 `--accent` 并回传结果；`win.eval` 验证 `CSS.supports`。
- 新增 `examples/cbe/window_visual.chpp`：加载演示页，在 `onMessage` 中 `assertEq` 校验指标，发出 `setAccent` 事件，
  收到结果后关闭窗口并打印 `evalOut`；新增 `TestCBackendWindowVisualExample`、`TestAOTParityWindowVisualCBEExample`。
- 文档：`docs/NATIVE_UI.md`、`docs/MODULES.md` 补充视觉验收示例与覆盖范围。

验证（Windows WebView2 宿主，`nativeui/windows/bin/chronos-webview.exe`）：

- App Craft Pro V3.0 `audit.mjs`：**100 / 100，0 FAIL，0 WARN，18 项全部 PASS**。
- 手动运行解释器、AOT、CBE 三个版本，stdout 逐字节一致：
  `msg: ready` / `msg: accent` / `visual: 桥接通过` / `eval: "{\"title\":\"Chronospp 空间液态光学\",\"backdrop\":true,\"grid\":true}"` / `done`。
- `go test -run '^(TestCBackendWindowVisualExample|TestAOTParityWindowVisualCBEExample)$' -v .`：
  `TestAOTParityWindowVisualCBEExample PASS (7.40s)`、`TestCBackendWindowVisualExample PASS (8.25s)`。
- 全量测试按组拆分运行（Windows 本机，主包 `go test ./...` 单次会超过 10 分钟命令上限）：
  `TestCBackendWindow*` 27 项 `ok 304.238s`；`TestAOTParityWindow*` + `TestInterpreterWindow*` 29 项 `ok 210.450s`；
  非窗口 `TestCBackend*` 104 项 `ok 479.353s`；非窗口 `TestAOT*` 92 项 `ok 166.374s`；
  其余主包测试 65 项 `ok 16.249s`；`go test ./interpreter ./ir ./lexer ./parser` 全部 `ok`。
- `go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全部通过；`gofmt -l` 无输出。
- 本轮未在 Linux 实机或 Android 设备上运行该视觉测试；页面已为 Linux WebKitGTK 使用 `-webkit-backdrop-filter` 回退，
  Linux CI 会在下一次发布流程中运行窗口测试；Android 运行时接入仍未完成。

## 未发布 —— Android 宿主 APK 纳入 release 构建与发布资产

- `.github/workflows/release.yml` 的 `package-android` 任务新增 `Build Android WebView host` 步骤：
  复用该任务已安装的 JDK 17 与 Android SDK（build-tools 34.0.0 / platforms/android-34），执行
  `sh nativeui/android/build.sh --test`（运行 `HostCoreTest` 72 项与 `HostOutputTest` 20 项并构建 APK），
  然后把 `nativeui/android/bin/chronos-webview.apk` 复制为 `dist/chronos-webview-android.apk`。
- `pkg-android` artifact 继续上传 `dist/*.apk`，因此会包含 `chronos-ide-<version>.apk` 与
  `chronos-webview-android.apk`；release 任务的下载表已按 `dist/chronos-webview-*` 匹配，无需额外改动即可列出该资产。
- 文档：`docs/NATIVE_UI.md` 更新 Android 宿主进度与发布流程说明；`docs/MODULES.md` 更新 Android 宿主条目。

验证：

- 本地用临时 Android SDK/JDK（`.aot-tmp/android-tools`）执行等价命令：
  `ANDROID_HOME=... JAVA_HOME=... sh nativeui/android/build.sh --test` → `HostCoreTest OK (72 checks)`、
  `HostOutputTest OK (20 checks)`、`nativeui/android/bin/chronos-webview.apk` 构建成功；复制到临时 `dist/` 后文件名与
  release 下载表匹配。
- 工作流文件通过 YAML 解析检查；本轮未推送/未打 tag，GitHub Actions 实际运行待下一次发布触发。

## 未发布 —— Android 宿主协议核心抽离（HostOutput / HostCommand）与 JVM 测试

- 新增 `nativeui/android/app/src/main/java/com/chronos/webview/HostOutput.java`：把 Android 宿主的输出协议从 Activity
  抽成纯 Java（可 JVM 单测）：`truncateOutputs()` 清空 stdoutOut/stderrOut/messagesOut/resultOut/pickOut/evalOut
  （保持 controlOut/eventsOut 追加语义，不截断）、`writeMessage`、`writeEvent`（`@chronos-event ` 前缀）、
  `appendStdout`、`appendLine`、`writeTextFile`、`writeStderr`、`log`、`writeEvalOut`、`writeResult`，
  并在写入失败时设置 exitCode=1、写 stderr 错误行。
- `HostCore.java` 新增 `HostCommand` 与 `parseHostCommand(String)`：解析 `@chronos-host setTitle/setSize/close/minimize/maximize/restore/hide/eval`，
  Base64 标题/eval 解码、setSize 参数解析与最小 100 限制、非法格式返回 null；`ChronosWebViewActivity` 改用该解析器。
- `ChronosWebViewActivity.java` 改用 `HostOutput` 统一输出并删除重复的文件写入/截断实现；`exitCode`/`errorMessage`
  由 `HostOutput` 管理，Activity 只保留 WebView 生命周期、控制状态与选择器逻辑。
- 测试：`HostCoreTest` 扩展至 72 项（新增命令解析、Base64、setSize 限制/非法参数、CR 处理）；
  新增 `HostOutputTest` 20 项（stdout/messages/events 输出顺序与截断策略、evalOut 多行、resultOut、log、写入失败与截断失败）。
  `build.sh --test` 现在编译并运行两套测试，并为 JVM 测试指定 `-Djava.io.tmpdir=<build>/test-tmp`
  （避免 Windows 用户临时目录权限问题）。
- 文档：`docs/NATIVE_UI.md` Android 宿主章节更新协议核心、测试与 APK 验证信息。

验证（本地 Windows + 临时 Android SDK/JDK，工具在 `.aot-tmp/android-tools`，不进入仓库）：

- `sh nativeui/android/build.sh --test`：
  - `HostCoreTest OK (72 checks)`
  - `HostOutputTest OK (20 checks)`
  - 构建生成 `nativeui/android/bin/chronos-webview.apk`（29,080 字节）。
- `apksigner verify --verbose`：Verifies；v2/v3 签名通过；
  `aapt2 dump badging`：包名 `com.chronos.webview`、`minSdk 26`/`targetSdk 34`、`INTERNET`、可启动 `ChronosWebViewActivity`；
  `classes.dex` 含 `ChronosWebViewActivity`/`HostConfig`/`HostCore`/`HostOutput`。
- 仍未在真实 Android 设备/可用模拟器上运行（本机无设备，Android Emulator 无硬件加速，强制 TCG 启动失败）；
  Activity/WebView 实机行为与解释器/AOT/CBE 的 Android 运行时接入仍待后续验证。

## 未发布 —— Android WebView 宿主 APK（Activity + 系统 WebView + JS 接口桥）

- 新增 `nativeui/android/`：
  - `app/src/main/AndroidManifest.xml`：包名 `com.chronos.webview`，`minSdk 26` / `targetSdk 34`，`INTERNET` 权限，
    导出 `ChronosWebViewActivity`（`versionCode 1` / `versionName 2.6.0`）。
  - `app/src/main/java/com/chronos/webview/ChronosWebViewActivity.java`：Activity + 系统 WebView；
    支持 Intent extras 或 `request` JSON 文件配置，输入键兼容 `CHRONOS_WEBVIEW_*`、`--flag` 与 camelCase；
    页面桥接 `window.chronos.send/on/pickFolder/pickFile`（通过 `window.ChronosBridge` Java 接口）；
    本地 `htmlFile` 使用 `loadDataWithBaseURL` 并把桥接脚本置于文档最前面，`url` 模式在 `onPageStarted`/`onPageFinished` 注入；
    事件 `load/close/title/resize/minimize/maximize/restore/hide/show`，控制命令 `setTitle/setSize/close/minimize/maximize/restore/hide/eval`，
    eval 脚本顺序执行并写 `evalOut`，消息/事件写 `stdoutOut`/`messagesOut`/`eventsOut`，结束写 `resultOut`；
    `pickFolder`/`pickFile` 支持测试钩子与 SAF 选择器（文件复制到应用缓存目录，文件夹尽量返回文件系统路径，否则返回 content URI）。
  - `HostConfig.java`、`HostCore.java`：纯 Java 配置/协议核心（JSON request 解析、事件与结果 JSON、Base64 标题、桥接脚本）。
  - `tests/HostCoreTest.java`：53 项 JVM 断言（JSON 转义、事件/结果、桥接脚本、Base64/picker id、request JSON 与 Intent extras 配置）。
  - `build.sh`：Gradle-less 构建（aapt2 link → javac → d8.jar → 打包 classes.dex → zipalign → apksigner.jar），
    支持 `--test` / `--test-only`，首次构建自动生成 `chronos-webview.keystore`。
  - `examples/page.html`、`examples/request.json`、`examples/pong-event.txt`：Android 端手动/自动化测试样例。
- `.gitignore` 增加 `/nativeui/android/bin/` 与 `/nativeui/android/.build/`。
- 文档：`docs/NATIVE_UI.md` 新增 Android 宿主章节与当前限制；`docs/MODULES.md` 更新 `window` 模块 Android 状态。

验证（本地 Windows + 临时 Android SDK/JDK，工具在 `.aot-tmp/android-tools`，不进入仓库）：

- `sh nativeui/android/build.sh --test-only`：初始阶段 `HostCoreTest OK (53 checks)`（协议核心抽离后已扩展为
  `HostCoreTest` 72 项 + `HostOutputTest` 20 项，见上一条）。
- `sh nativeui/android/build.sh`：生成 `nativeui/android/bin/chronos-webview.apk`（29,080 字节）。
- `apksigner verify --verbose --print-certs`：Verifies；v2/v3 签名通过（v1 false，minSdk 26 使用 v2/v3）；
  签名证书 `CN=Chronospp WebView, OU=Dev, O=Chronospp, L=CN, ST=CN, C=CN`。
- `aapt2 dump badging`：`package: name='com.chronos.webview' versionCode='1' versionName='2.6.0'`、
  `sdkVersion:'26'`、`targetSdkVersion:'34'`、`uses-permission: android.permission.INTERNET`、
  `launchable-activity: com.chronos.webview.ChronosWebViewActivity`；APK 内含 `AndroidManifest.xml`、`resources.arsc`、`classes.dex`。
- 未在真实 Android 设备或可用模拟器上运行：本机无设备；Android Emulator 无硬件加速（`-accel off` 被要求设置
  `ANDROID_I_WANT_MY_TCG=yes`，强制 TCG 启动在初始化后退出，未形成可连接设备）。因此 WebView 实际渲染、JS 桥与
  Activity 生命周期的设备端到端验证尚未完成；解释器/AOT/CBE 的 Android 运行时接入也待后续。

## 未发布 —— Linux 原生宿主（GTK3 + WebKit2GTK 4.1）

- 新增 `nativeui/linux/ChronosWebView.c`：Linux 原生窗口宿主，使用 GTK3 窗口 + WebKit2GTK 4.1 WebView，
  与 Windows 宿主共用同一套命令行（`--title/--width/--height/--url/--html-file/--eval-js/--pick-folder/--pick-file/--auto-close-ms`）、
  环境变量（`CHRONOS_WEBVIEW_HOST/AUTO_CLOSE_MS/DATA/EVAL_OUT/MESSAGES_OUT/MESSAGES_STDOUT/EVENTS_OUT/EVENTS_STDOUT/CONTROL_OUT/LOG/PICKER_*`）、
  事件/消息/控制文件协议（`@chronos-event`、`@chronos-host`、`chronos:event`）以及 JS 桥接 API
  （`window.chronos.send/on/pickFolder/pickFile`）。
- 新增 `nativeui/linux/build.sh`：通过 `pkg-config gtk+-3.0 webkit2gtk-4.1` 构建 `nativeui/linux/bin/chronos-webview`；
  缺少依赖时给出 Debian/Ubuntu、Fedora、Arch 安装提示。
- Linux 宿主实现：WebKit 用户内容管理器脚本消息桥接、`webkit_web_view_evaluate_javascript` 执行 `--eval-js`/动态 `eval`、
  GTK 文件选择器（文件夹/文件，支持测试钩子）、窗口事件 `load/close/resize/minimize/maximize/restore/hide/show/title`、
  运行期 `setTitle/setSize/eval/close/minimize/maximize/restore/hide` 控制命令、自动关闭计时器、导航失败/HTML 文件缺失/缺少显示环境错误提示。
- 窗口测试守卫从仅 Windows 扩展为 Windows/Linux，新增 `windowHostForTest` 统一定位宿主；Linux 上运行
  `nativeui/linux/build.sh` 后可直接运行 `TestCBackendWindow*`、`TestAOTParityWindow*`（无显示环境用 `xvfb-run`）。
- 发布工作流：测试任务安装 GTK/WebKit 开发依赖、构建 Linux 宿主并在 `xvfb-run` 下运行测试；
  deb 打包任务在 amd64/arm64 上构建对应宿主、安装到 `/usr/local/bin/chronos-webview`，声明
  `libgtk-3-0`、`libwebkit2gtk-4.1-0` 依赖，并发布独立 `chronos-webview-linux-<arch>` 文件。
- 窗口消息测试时序：`TestCBackendWindowMessageExample` 与 `TestAOTParityWindowMessageCBEExample` 的
  `CHRONOS_WEBVIEW_AUTO_CLOSE_MS` 从 1000 调整为 3000，避免 QEMU 等慢速 Linux 环境中 AOT 窗口过早自动关闭、
  页面消息来不及送达导致的偶发失败。
- 文档：`docs/NATIVE_UI.md` 增加 Linux 宿主依赖、构建、Xvfb 测试与环境变量说明；`docs/MODULES.md`、`docs/BACKEND.md`、
  `docs/AOT.md`、`docs/AOT_PARITY.md`、`cbe.go` 帮助同步。

验证：在 Alpine Linux 3.20 x86_64（QEMU TCG，GTK 3.24.43 + WebKit2GTK 2.44.1）上构建 Linux 宿主成功，
手动运行窗口示例输出与预期一致（`window_errors` 依赖宿主缺失路径，未在 VM 单独运行）。
完整窗口测试套件（54 项，`-test.run '^(TestCBackendWindow|TestAOTParityWindow|TestInterpreterWindow)'`）在虚拟机内跑完：
首轮 51 项通过、3 项失败；两项 URL 测试失败是虚拟机 loopback 未启用（`bind: cannot assign requested address`），
启用 `lo` 后通过；AOT `window_message` 测试在 1000ms 自动关闭下未收到页面消息（上述时序调整后通过）。
修正环境与测试后，三项失败测试和 CBE `window_message` 测试均用新测试二进制单独重跑通过。
测试环境设置 `WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1`。
本地 amd64 deb：在 Alpine 3.20 + `dpkg-deb` 1.22.6 中按 `release.yml` 的 `package-deb` 内容组装
`chpp_2.6.0_amd64.deb`（4,198,380 字节，包含 `chpp`/`chmm`/`chronos-webview` 到 `/usr/local/bin`，
`Depends: libc6, libgtk-3-0, libwebkit2gtk-4.1-0`），`dpkg-deb -I/-c/-x` 检查通过，解包后 `chpp version` 输出
`Chronospp 2.6.0`、`chmm --version` 输出 `chmm 0.3.0`。该本地宿主在 Alpine 上编译、链接 musl，
不等同于 Ubuntu 24.04 glibc 包的实际安装验证；Ubuntu amd64/arm64 打包仍由工作流 `package-deb` 任务验证
（本次未推送/触发 CI）。
Windows 本机验证：`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 通过；
`go test -timeout 40m .` 通过（1182s；默认 10 分钟超时不足以覆盖整包窗口+CBE 测试，首次 `go test ./...` 在 600s 超时）；
`go test ./interpreter` 重跑通过（首次 `TestStartTimeBasic` 因 Windows 时钟粒度偶发任务耗时 0s，重跑与 `-count=3` 均通过），
`ir`/`lexer`/`parser` 包测试通过。

## 未发布 —— 实时窗口事件、动态窗口控制与 HTTP URL 加载

- 三端 `window.onEvent(fn)` 改为实时回调：宿主在 `CHRONOS_WEBVIEW_EVENTS_STDOUT=1` 时把事件以 `@chronos-event ` 前缀写到 stdout，运行时边读边调用回调（收到前缀后的原始 JSON 字符串）；与 `onMessage` 可同时注册；回调抛错时终止宿主并传播错误。
- 窗口事件扩展为 `load`、`close`、`resize`（带 `width`/`height`）、`minimize`、`maximize`、`restore`、`hide`、`show`、`title`（带 `title`）；Windows 宿主通过 `Form.Resize`/`FormClosing`/控制命令触发，事件顺序与窗口状态变化一致。
- 三端句柄新增动态控制：`setTitle`/`setSize` 在 `run()`/`show()` 期间通过 `@chronos-host` 控制命令实时修改当前窗口；`close()`/`minimize()`/`maximize()`/`restore()`/`hide()` 在运行期间发送控制命令，运行外调用报 `window.<方法> 只能在 run()/show() 期间调用`；`eval` 在运行期间立即执行，运行外排队到下次 `run()`。
- Windows 宿主控制文件协议扩展：`@chronos-host setTitle <base64>`、`setSize <w> <h>`、`close`、`minimize`、`maximize`、`restore`、`hide`、`eval <base64>`；原有 `{"type":"chronos:event",...}` 行仍通过 `PostWebMessageAsJson` 推给页面。
- Windows 宿主缺少 WebView2 Runtime 且未设置 `CHRONOS_WEBVIEW_BROWSER` 时给出明确的运行时缺失错误，不再只打印底层异常。
- 新增示例 `examples/cbe/window_control.chpp`、`window_event_live.chpp`、`window_event_error.chpp`；扩展 `window_handle_errors.chpp`；新增测试 `TestCBackendWindowControlExample`、`TestAOTParityWindowControlCBEExample`、`TestCBackendWindowEventLiveTiming`、`TestAOTParityWindowEventLiveTiming`、`TestInterpreterWindowEventLiveTiming`、`TestCBackendWindowEventErrorExample`、`TestAOTParityWindowEventErrorCBEExample`。
- 新增 HTTP URL 加载与页面双向桥接验证：`TestCBackendWindowUrlExample`、`TestAOTParityWindowUrlCBEExample`（本地 HTTP 服务页面 `window.chronos.send`/`on` 与原生 `emit`/`onMessage` 往返）。
- 文档：`docs/NATIVE_UI.md` 记录已定稿的 Windows 侧 API 决策；`docs/MODULES.md`、`docs/BACKEND.md`、`docs/AOT.md`、`docs/AOT_PARITY.md`、`cbe.go` 帮助同步。

## 未发布 —— window.emit 与 window.chronos.on 双向桥接

- 三端窗口句柄新增 `emit(name, data)`：`run()`/`show()` 期间创建控制文件并通过 `CHRONOS_WEBVIEW_CONTROL_OUT` 传给宿主，把 `{"type":"chronos:event","name":...,"data":...}` 追加到控制文件；宿主定时轮询并 `PostWebMessageAsJson` 给页面；`emit` 在 `run()`/`show()` 之外调用报 `window.emit 只能在 run()/show() 期间调用`，参数错误文案对齐。
- Windows 宿主 JS 桥新增 `window.chronos.on(name, callback)`（可注册多个监听，返回取消函数），收到 `chronos:event` 时按事件名回调 `data`；`emit` 可把任意 JSON 兼容值作为 `data`（字符串/数字/布尔/数组/字典等）。
- 解释器/AOT 使用 `encoding/json` 生成事件 JSON；CBE 复用 `rt_json_marshal` 生成事件 JSON；控制文件在 `run()`/`show()` 结束后清理并清空状态。
- 新增示例 `examples/cbe/window_bridge.chpp`；扩展 `examples/cbe/window_handle_errors.chpp` 覆盖 `emit` 参数与调用时机错误；测试 `TestCBackendWindowBridgeExample`、`TestAOTParityWindowBridgeCBEExample`（JS `window.chronos.on` 收到原生事件后回发 ack，三端输出一致）。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— window.onMessage 实时回调

- 三端 `window.onMessage(fn)` 改为实时回调：运行时设置 `CHRONOS_WEBVIEW_MESSAGES_STDOUT=1`，Windows 宿主把 `window.chronos.send` 的每条消息原始 JSON 写到 stdout；解释器/AOT 用 `StdoutPipe` 逐行扫描并立即调用回调，CBE 把宿主 stdout 重定向到临时文件并轮询，消息到达即回调（窗口仍打开时即可执行）。
- 回调抛错时终止宿主并原样传播错误；当时 `onEvent` 仍为 `run()` 返回后的后置回调（后续条目已改为实时回调）；`CHRONOS_WEBVIEW_MESSAGES_OUT` 文件模式保留。
- CBE 新增 `rt_window_launch_live` / `rt_window_stream_poll` / `rt_window_process_*`：Windows 用 `_spawnvp(_P_NOWAIT)` + `WaitForSingleObject` + `_cwait`，POSIX 用 `fork` + `waitpid(WNOHANG)`，轮询临时文件按行派发。
- 新增示例 `examples/cbe/window_live.chpp`、`examples/cbe/window_live_error.chpp`；扩展 `examples/cbe/window_handle_errors.chpp`；测试 `TestCBackendWindowLiveExample`、`TestAOTParityWindowLiveCBEExample`、`TestCBackendWindowLiveErrorExample`、`TestAOTParityWindowLiveErrorCBEExample`、`TestCBackendWindowLiveTiming`、`TestAOTParityWindowLiveTiming`、`TestInterpreterWindowLiveTiming`（验证首条消息在宿主退出前至少 500ms 输出）。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— window.show 句柄方法

- 三端窗口句柄新增 `show()`：与 `run()` 等价，显示窗口并阻塞到窗口关闭，保留 `eval`/`onMessage`/`onEvent` 语义；参数校验错误 `window.show 不需要参数`。
- 新增示例 `examples/cbe/window_show.chpp`；扩展 `examples/cbe/window_handle_errors.chpp`；测试 `TestCBackendWindowShowExample`、`TestAOTParityWindowShowCBEExample`。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— window.onEvent 窗口事件

- 三端句柄新增 `onEvent(fn)`：宿主把 `{"type":"load"}`（导航完成）与 `{"type":"close"}`（窗口关闭）事件 JSON 行写入 `CHRONOS_WEBVIEW_EVENTS_OUT`；`run()` 返回后先回调 `onMessage`，再按顺序回调 `onEvent`（回调收到原始 JSON 字符串，重复注册替换上一个）；参数校验与错误文案对齐。
- 解释器修正：`onMessage` 回调成功时 `windowDispatchMessages` 返回 `NIL` 对象，原代码用 `errObj != nil` 误判为错误并提前返回，导致同时注册 `onEvent` 时不派发事件；改为 `isError(errObj)` 判断。
- 新增示例 `examples/cbe/window_events.chpp`（同时验证 `onMessage` 与 `onEvent` 顺序）；扩展 `examples/cbe/window_handle_errors.chpp`；测试 `TestCBackendWindowEventsExample`、`TestAOTParityWindowEventsCBEExample`。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— JS 侧 window.chronos.pickFile() Promise 桥

- Windows 宿主 JS 桥新增 `window.chronos.pickFile()`：返回 `Promise<string|null>`，经 `chronos:pickFile` / `chronos:pickFileResult` 与宿主通信；取消解析为 `null`，路径按 JSON 正确转义（含反斜杠、空格、中文）。
- 宿主 `WebMessageReceived` 拦截 pickFile 请求并调用 `HostForm.ChooseFile`；`--pick-file` 命令行模式与 JS 桥共用同一文件选择实现及 `CHRONOS_WEBVIEW_PICKER_FILE_TEST` / `CHRONOS_WEBVIEW_PICKER_FILE_CANCEL` 测试钩子。
- 新增示例 `examples/cbe/window_js_pick_file.chpp`；测试 `TestCBackendWindowJsPickFileExample`、`TestCBackendWindowJsPickFileCancelExample`、`TestAOTParityWindowJsPickFileCBEExample`、`TestAOTParityWindowJsPickFileCancelCBEExample`。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— window.pickFile 原生文件选择

- 三端新增 `window.pickFile()`：启动宿主 `--pick-file` 模式，宿主用 `OpenFileDialog` 选择文件，把选中路径以 UTF-8 写到 stdout；取消返回 nil；参数错误与宿主失败文案三端对齐。
- 宿主新增 `CHRONOS_WEBVIEW_PICKER_FILE_TEST`（跳过对话框返回指定文件路径）/`CHRONOS_WEBVIEW_PICKER_FILE_CANCEL=1`（模拟取消）测试钩子；`pickFolder` 与 `pickFile` 共用通用路径选择实现。
- 新增示例 `examples/cbe/window_pick_file.chpp`；扩展 `examples/cbe/window_errors.chpp` 覆盖 `pickFile` 参数错误与缺失宿主；测试 `TestCBackendWindowPickFileExample`、`TestCBackendWindowPickFileCancelExample`、`TestAOTParityWindowPickFileCBEExample`、`TestAOTParityWindowPickFileCancelCBEExample`（含含空格/中文文件名）。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— JS 侧 window.chronos.pickFolder() Promise 桥

- Windows 宿主 JS 桥新增 `window.chronos.pickFolder()`：返回 `Promise<string|null>`，通过 `chronos:pickFolder` / `chronos:pickFolderResult` 消息与宿主通信，复用原生文件夹选择与测试钩子；取消解析为 `null`，路径按 JSON 正确转义（含反斜杠/中文）。
- 宿主注入的桥接脚本同时提供 `window.chronos.send(message)` 与 `window.chronos.pickFolder()`；宿主 `WebMessageReceived` 拦截 pickFolder 请求并回复，其余消息继续写入 `CHRONOS_WEBVIEW_MESSAGES_OUT`。
- 新增示例 `examples/cbe/window_js_pick_folder.chpp`，测试 `TestCBackendWindowJsPickFolderExample`、`TestCBackendWindowJsPickFolderCancelExample`、`TestAOTParityWindowJsPickFolderCBEExample`、`TestAOTParityWindowJsPickFolderCancelCBEExample`（含中文/空格目录路径与取消）。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— window.onMessage 消息桥（排队回调）

- 三端窗口句柄新增 `onMessage(fn)`：注册回调（重复注册替换上一个），`run()` 返回后按宿主收到消息的顺序调用，回调收到原始 JSON 字符串；可用 `json.parse` 解析。当前为排队后置回调，窗口打开期间的实时回调留待后续。
- Windows 宿主注入 `window.chronos.send(message)`（`window.chrome.webview.postMessage`），`WebMessageReceived` 把消息原始 JSON 逐行写入 `CHRONOS_WEBVIEW_MESSAGES_OUT`；运行时为带回调的 `run()` 创建临时消息文件并把路径传给宿主，宿主退出后读取、回调、删除。
- 新增示例 `examples/cbe/window_message.chpp`（发送 `ping`/`pong` 两条消息并解析回调）；扩展 `examples/cbe/window_handle_errors.chpp` 覆盖 `onMessage` 参数错误；测试 `TestCBackendWindowMessageExample`、`TestAOTParityWindowMessageCBEExample`。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— window.pickFolder 原生文件夹选择

- 三端新增 `window.pickFolder()`：启动宿主 `--pick-folder` 模式，宿主用 `FolderBrowserDialog` 选择文件夹，把选中路径以 UTF-8 写到 stdout；取消返回 nil；参数错误与宿主失败文案三端对齐。
- 宿主新增 `--pick-folder` 模式与 `CHRONOS_WEBVIEW_PICKER_TEST`（跳过对话框返回指定路径）/`CHRONOS_WEBVIEW_PICKER_CANCEL=1`（模拟取消）测试钩子；stdout 直接写 UTF-8 字节，避免中文路径按系统代码页编码。
- 新增示例 `examples/cbe/window_pick_folder.chpp`；扩展 `examples/cbe/window_errors.chpp` 覆盖 `pickFolder` 参数错误与缺失宿主；测试 `TestCBackendWindowPickFolderExample`、`TestCBackendWindowPickFolderCancelExample`、`TestAOTParityWindowPickFolderCBEExample`、`TestAOTParityWindowPickFolderCancelCBEExample`（含含空格/中文目录路径）。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— window.eval 与 CBE Windows 参数/临时文件修复

- 三端新增窗口句柄方法 `eval(js)`：按调用顺序记录脚本，`run()` 通过 `--eval-js` 传给宿主；宿主在页面导航完成后依次 `ExecuteScriptAsync`，把 JSON 结果写入 `CHRONOS_WEBVIEW_EVAL_OUT`（多脚本换行分隔），再开始自动关闭计时；参数校验与错误文案三端对齐。
- 修复 CBE Windows `_spawnvp` 参数未按 Windows 规则加引号的问题：标题、JS 脚本等含空格参数不再被拆成多个参数；该修复同时覆盖 `os.run`/`os.exec` 的含空格参数。
- 修复 CBE 临时 HTML 文件使用 `.tmp` 扩展名导致 WebView2 不按 HTML 解析的问题：`openHtml`/句柄 `loadHtml` 的临时文件现在使用 `.html` 扩展名。
- 宿主自动关闭改为「Load 计时兜底 + 导航完成后重新计时」，避免 `about:blank` 不触发 `NavigationCompleted` 时测试窗口不关闭；测试数据目录清理不再因 WebView2 短暂占用文件而误报失败。
- 新增示例 `examples/cbe/window_eval.chpp`，测试 `TestCBackendWindowEvalExample`、`TestAOTParityWindowEvalCBEExample`；扩展 `examples/cbe/window_handle_errors.chpp` 覆盖 `eval` 参数校验。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— window.create 句柄式 API

- 三端新增 `window.create(title, width, height)`：返回窗口句柄（当前以模块值承载，`type` 为 MODULE、`str` 为 `<module window-handle>`），提供 `loadUrl`/`loadHtml`/`loadFile`/`setTitle`/`setSize`/`run` 方法；默认 `about:blank`，`setTitle`/`setSize` 在下次 `run()` 生效，加载状态可复用；方法参数与宿主失败文案三端对齐。
- 新增示例 `examples/cbe/window_handle.chpp`、`examples/cbe/window_handle_errors.chpp`，测试 `TestCBackendWindowHandleExample`、`TestCBackendWindowHandleErrorsExample`、`TestAOTParityWindowHandleCBEExample`、`TestAOTParityWindowHandleErrorsCBEExample`。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— window.openFile / window.openHtml（本地文件与内联 HTML）

- 三端新增 `window.openFile(title, width, height, path)` 与 `window.openHtml(title, width, height, html)`：`openFile` 直接把本地 HTML 文件交给宿主（`--html-file`，以 file:// 导航并保留相对 CSS/JS/图片解析）；`openHtml` 把内联 HTML 写入 UTF-8 临时文件后加载，宿主退出后删除；参数校验、宿主缺失/退出码错误与 HTML 文件读取失败文案三端对齐。
- Windows 宿主 `ChronosWebView.cs` 对 HTML 文件读取失败输出固定错误 `chronos-webview: cannot read HTML file: <path>`，导航失败时设置非零退出码；`bin/` 仍为本地构建产物。
- 新增示例 `examples/cbe/window_html.chpp`、`examples/cbe/window_html_errors.chpp`、`examples/window_demo.html`，测试 `TestCBackendWindowHtmlExample`、`TestCBackendWindowHtmlErrorsExample`、`TestAOTParityWindowHtmlCBEExample`、`TestAOTParityWindowHtmlErrorsCBEExample`；扩展 `examples/cbe/window_errors.chpp` 覆盖 `openHtml/openFile` 参数校验。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`docs/MODULES.md`、`cbe.go` 帮助同步。

## 未发布 —— 原生 window 模块最小里程碑（Windows WebView2 宿主）

- 新增内置 `window` 模块与 `window.open(title, width, height, url)`，解释器、Go AOT、CBE 三端适配；参数校验与 `window.open 失败: ...` 错误文案对齐。
- 新增通用 Windows WebView2 宿主 `nativeui/windows/ChronosWebView.cs` / `chronos-webview.exe`：支持 `--title`、`--width`、`--height`、`--url`、`--html-file`，可用 `CHRONOS_WEBVIEW_BROWSER`/`CHRONOS_WEBVIEW_DATA` 覆盖运行时与数据目录，`CHRONOS_WEBVIEW_AUTO_CLOSE_MS` 用于自动测试关闭。
- 新增示例 `examples/cbe/window_open.chpp`、`examples/cbe/window_errors.chpp`、测试 `TestCBackendWindowOpenExample`、`TestCBackendWindowErrorsExample`、`TestAOTParityWindowOpenCBEExample`、`TestAOTParityWindowErrorsCBEExample`；`CHRONOS_WEBVIEW_HOST` 指定宿主路径，宿主启动失败与退出码错误文案三端对齐。
- 文档：`docs/NATIVE_UI.md`、`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`cbe.go` 帮助同步。Linux WebKit2GTK、Android WebView、窗口对象/JS 桥接仍待后续里程碑。

## 未发布 —— server.serve 静态 HEAD/Range/条件请求（CBE）

- **CBE `server.serve` 静态文件**：响应补齐 `Accept-Ranges: bytes` 与 `Last-Modified`；支持 `HEAD` 无响应体（含文件/目录/错误/重定向）；支持 `If-Modified-Since` 304、单段与多段 `Range`（206 `Content-Range` / `multipart/byteranges`，越界或非法 Range 返回 416 及对齐 Go FileServer 的错误文案）、`If-Range` 日期校验
- **测试**：`TestCBackendServerStaticExample` 新增 HEAD、单段/后缀/开放范围、多段范围、416、If-Range 与 If-Modified-Since 用例；既有静态目录/重定向/MIME/404 用例继续通过
- **文档**：`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`cbe.go` 帮助同步；AOT_PARITY 旧的任务错误“字符串”说明一并更正为 ERROR 值对象

## 2.6.0 —— CBE 后端正式版

自研 C 后端（`chpp cbe`）经过持续补齐，现已与解释器和 Go AOT 的核心语义、内置模块及错误行为对齐，并作为正式版发布。

- **CBE 功能**：内置模块 math/json/fs/os/crypto/stream/test/ui/ffi/process/requests/server 全部接入；类/接口/泛型/继承/super、函数重载/类型标注、闭包/隐式变量/顶层函数活绑定、指针、大数、traveller/rollback/mark-restore-diff/withSnapshot/Timeline、match 逃逸控制流、运算符重载、本地模块与第三方包 import、`start()`/`close()` 任务与 `test`/`ui` 等均已支持
- **本次 CBE 对齐**：任务错误改为 ERROR 值对象并带完整调用栈传播；运行时错误输出调用栈；`server.serve` 静态目录支持 index.html/301 重定向/目录列表/常见 MIME；字符串 `upper`/`lower` 按 Go Unicode 简单映射；Windows `randomBytes` 使用 BCryptGenRandom；FFI 整数 ABI Linux/macOS 扩展到 16 个参数；数组运算错误文案对齐
- **工具链**：`chpp` 启动时自动检查并安装 `chmm`；chmm 独立为 chronospp-model-manager 仓库并提供 MSI/deb；chpp 安装包捆绑 chmm；Chronospp 与 model-manager 均补充 logo
- **验证**：解释器/AOT/CBE 三端测试、全量 `go test ./...`、`go vet ./...`、WASM 构建与发布 CI 全绿

### 未发布 —— CBE 错误调用栈/任务 ERROR 值、静态目录与 Unicode 大小写

- **任务 ERROR 值对象**：CBE 的 `start()` 任务失败结果从字符串改为 `RT_ERROR` 值（`type(r[0]) == "ERROR"`），保存消息、出错行号与调用栈帧；`str(r)`/数组 Inspect 输出完整 `ERROR: ... (line N)` 与 `at fn() line N`，下标取出/let/type/print/str/len/调用实参时按解释器语义传播，try/catch 只取消息字符串，迭代变量未使用不传播；任务线程继承调用 `start()` 时的外层调用栈，`close`、任务 else、withSnapshot、transaction、函数 else 重抛保留原始错误帧
- **运行时调用栈**：`rt_call` 维护函数调用帧，`rt_raise_message` 在抛出时快照；未捕获错误输出从内到外的调用栈帧；try/transaction/函数 else 的捕获与重抛保存/恢复 `RtError` 值并恢复调用栈深度；`rt_task_suspend`/`resume` 保存任务自己的调用栈与异常帧
- **数组运算符错误文案**：数组/数组的 `-`/`*`/`/`/`%`/`<`/`<=`/`>`/`>=` 统一为解释器的 `数组不支持 X 运算`
- **server.serve 静态目录**：支持目录 index.html、目录缺斜杠 301 重定向（保留查询串）、目录列表（排序/HTML 转义/URL 编码）、`/index.html` 重定向、文件尾斜杠重定向、更多常见 MIME；`TestCBackendServerStaticExample` 锁定
- **Unicode 大小写**：字符串 `upper`/`lower` 改为 Go `unicode.ToUpper`/`unicode.ToLower` 简单映射表，覆盖全部 Unicode 码点；新增 `examples/cbe/unicode_case.chpp` 与 `TestCBackendUnicodeCaseExample`
- **Windows randomBytes**：优先动态加载 `bcrypt.dll` 调用 `BCryptGenRandom`，失败才回退时间种子 PRNG
- **FFI 整数参数上限**：Linux/macOS 的 `lib.call` 整数 ABI 从最多 8 个参数扩展到 16 个（Windows 仍为 8，与解释器 Windows 实现一致）
- **测试**：新增 `TestCBackendTaskErrorValuesExample`、`TestCBackendTaskErrorUncaught`、`TestCBackendServerStaticExample`、`TestCBackendUnicodeCaseExample`
- **文档**：`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`cbe.go` 帮助同步更新

### 未发布 —— chpp 启动时自动检查并安装 chmm

- **启动自检**：`chpp` 启动时检查 PATH、自身目录和用户目录中的 `chmm`；缺少时用 Go 代码直接下载 chronospp-model-manager 最新 Release 的对应二进制，校验 `--version` 后安装到 chpp 所在目录（无权限时回退到 `~/.chronos/bin`，Windows 回退到 `%LOCALAPPDATA%\chmm`）；下载失败只警告，不阻止 chpp 运行
- **安装脚本**：`scripts/install.sh` 与 `scripts/install.ps1` 移除 chmm 下载逻辑，只负责安装 chpp；启动 chpp 时会自动完成 chmm 检查
- **可关闭**：设置 `CHPP_NO_CHMM_AUTOINSTALL=1` 可跳过启动自检；`CHPP_CHMM_URL` 可覆盖下载地址
- **测试**：新增 `chmm_bootstrap_test.go`（资源名、目录查找、下载与空响应/404 错误、环境开关）；`examples_test.go` 调用 chpp 时关闭自检
- **README**：Chronospp README 顶部 logo 宽度从 800 调整为 220

### 未发布 —— chmm 安装包与最新版自动安装

- **chmm 安装包**：chronospp-model-manager v0.2.0 为 Windows 提供 amd64/arm64 MSI 安装包（安装到 `Program Files\Chronospp Model Manager`、自动写入系统 PATH、支持升级/卸载），为 Linux 提供 amd64/arm64 deb 安装包（安装到 `/usr/local/bin/chmm`）；同时保留原有便携二进制
- **安装集成**：`scripts/install.sh` 与 `scripts/install.ps1` 在安装 `chpp` 后优先下载 chronospp-model-manager 的最新 Release 安装 `chmm`；下载失败时回退到同目录的本地二进制，均不可用时明确报错；仍支持 `--no-chmm` / `-NoChmm`
- **文档**：README / README.en / docs/MODULES 与 chronospp-model-manager README 同步安装说明

### 未发布 —— chmm 独立仓库与安装集成

- **独立仓库**：`chmm` 包管理器源码与测试迁到 [polear234/chronospp-model-manager](https://github.com/polear234/chronospp-model-manager)（`cmd/chmm`，Go 标准库，无外部依赖）；独立仓库提供 Makefile、跨平台 Release 工作流、MIT 许可证与英文 README，首个版本 `v0.1.0` 发布 linux/darwin/windows amd64/arm64 六个二进制与 SHA256SUMS
- **安装集成**：`scripts/install.sh` 与 `scripts/install.ps1` 在安装 `chpp` 后自动安装 `chmm`（优先使用同目录的本地二进制，否则从 chronospp-model-manager 最新 Release 下载；提供 `--no-chmm` / `-NoChmm` 跳过）
- **打包集成**：chpp Release 工作流不再从本仓库编译 chmm，改为下载 chronospp-model-manager 最新 Release 的对应二进制；Windows MSI/便携 ZIP 与 Linux deb 包含 `chmm.exe`/`chmm`；`scripts/build-windows.sh` 与 MSI 定义支持 chmm 文件
- **文档**：README.md / README.en.md 与 `docs/MODULES.md` 说明 chmm 的独立仓库与自动安装；Makefile 移除 chmm 构建目标

### 未发布 —— process / requests / server 模块与 start()/close() 任务（CBE）

- **process 模块**：`import "process"` 导出 `find`/`list`/`maps`/`readBytes`/`writeBytes`/`readInt`/`writeInt`/`readFloat`/`writeFloat`/`scanInt`；Windows 使用 Toolhelp32 快照、`OpenProcess`/`ReadProcessMemory`/`WriteProcessMemory`/`VirtualQueryEx`，Linux 读 `/proc` 并回退 `process_vm_readv/writev`；参数校验、`toInt` 转换、无效 PID 的 OS 错误文案、读写与扫描结果形状对齐解释器
- **requests 模块**：`import "requests"` 导出 `get`/`post`/`put`/`delete`/`head`/`getJson`/`download`/`quote`；响应哈希 `status/ok/text/url/headers`、默认 UA `Chronospp/1.0`、哈希 body 自动 JSON 与 Content-Type、自定义头覆盖、下载写文件与 404 错误；Windows 使用 WinHTTP 支持 HTTP/HTTPS，Linux/macOS 使用 POSIX socket 支持 HTTP（HTTPS 明确报错）
- **server 模块**：`import "server"` 导出 `get`/`post`/`put`/`delete`/`getx`/`postx`/`putx`/`deletex`/`route`/`routes`/`listen`/`serve`；路由覆盖规则、`:param` 匹配、请求上下文 `method/path/query/headers/params/body`、响应 nil/哈希/文本/JSON/错误 500、请求串行处理与基本静态文件
- **start()/close()/startTime() 任务**：Windows `CreateThread` / POSIX `pthread` 并行执行，全局 GIL 串行化脚本执行；`while`/`for` 每 1000 轮与 `sleep` 让出 GIL；任务独立输出缓冲按任务顺序整段刷出、`prints(...)` 任务内无换行、每任务 `else` 与 `start(...) else`、参数/嵌套错误文案；`close(fn)` 取消运行中任务并返回 1/0，循环退出后返回 partial 结果；`startTime()` 总/分任务耗时与错误文案
- **测试**：新增 `TestCBackendProcessExample`、`TestCBackendRequestsExample`（进程内 httptest 本地服务器）、`TestCBackendServerExample`、`TestCBackendStartTasksExample`、`TestCBackendCloseCancelExample`；`TestCBackendRejectsUnsupported` 改用未知模块；`ir` 拒绝表改用未知模块
- **已知差异**：任务错误目前存为字符串 `ERROR: ... (line N)`（非 ERROR 值对象，无错误值传播）；嵌套 `start()` 在已持 GIL 的任务内顺序内联；`requests` 在 Linux/macOS 仅 HTTP；`server.serve` 静态文件行为为基本实现
- **文档**：`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`cbe.go` 帮助、`CHANGELOG.md`

### 未发布 —— ffi 模块（CBE）

- **CBE 补齐 `ffi` 模块**：`import "ffi"`；新增 `RT_FFI_LIB`/`RT_FFI_PTR` 标签与 `RtFfiLib`/`RtFfiPtr`；模块导出 `load/ptr/str/deref/alloc`，库对象支持 `call/declare/symbols`；`type`/`str`/身份相等/hash key 拒绝行为对齐解释器
- **平台实现**：Windows 用 `LoadLibraryA`/`GetProcAddress`，Linux/macOS 用 `dlopen`/`dlsym`（Linux 链接 `-ldl`）；`lib.call` 整数 ABI 支持 0-8 个参数（Integer/Boolean/String/FFI_PTR，字符串参数保活），Windows 浮点参数报 `ffi: NAME 注册失败`，Linux/macOS 支持 1-2 个纯浮点参数直接调用；符号缺失/参数类型/声明/方法错误文案对齐解释器（Windows 系统错误文本按 Go `syscall` 英文消息拼装）
- **测试/示例**：新增 `examples/cbe/ffi_module.chpp`、`TestCBackendFFIExample`、`TestCBackendFFIModuleExample`、`TestAOTParityFFIModuleExtraWindows`；既有 `TestAOTParityFFIModuleWindows` 继续覆盖 AOT 侧
- **文档**：`docs/BACKEND.md` 模块支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md`、`cbe.go` 帮助同步

### 未发布 —— 指针（三端对齐）

- **语义**：`&变量名` 取地址、`*p` 读取、`*p = v` 与复合赋值；指针持有变量绑定（CBE `RtCell*`，AOT env+名字沿 parent 查找）；写入经过 const 检查、类型转换/校验与历史栈；`type` 为 `POINTER`、`str`/打印 `<pointer to X>`、按指针身份比较、不可作哈希键；支持逃逸局部变量、闭包捕获、嵌套指针、函数名指针读取/重新赋值；未定义取地址、非指针读/写错误文案对齐解释器；函数参数 `int *p` 类型标注接受（与解释器一致不做运行时指针类型检查）
- **IR/CBE**：新增 `PointerOf`/`Deref`/`PointerAssign`/`PointerCompoundAssign` 与 captures 遍历；C 运行时新增 `RT_POINTER`/`RtPointer` 与 `rt_pointer_of/get/set/missing`，类型名/字符串/打印/相等/hash key 处理；`*p` 赋值先求值 RHS 再求值指针表达式且只求值一次；`validateTypeHint` 接受指针参数标注
- **AOT**：新增 `aotPointer` 与 `aotNewPointer/aotPointerGet/aotPointerSet`，`emitExpr` 支持 `&`/`*`，`emitAssign` 支持 `*p =`/`*p +=`（RHS 先行），类型名/Inspect/相等支持指针；`collectAssignedFuncs` 把 `&f` 视为可能改写函数绑定，关闭该函数静态直调快路径，使经函数指针重新赋值后直接调用与解释器一致
- **测试/示例**：新增 `examples/cbe/pointer.chpp`、`TestCBackendPointerExample`、`TestAOTParityPointerCBEExample`、`TestLowerPointerExpressions`；覆盖基本/复合赋值、指针身份、类型化目标、const、函数指针、闭包、逃逸局部、嵌套指针、错误路径、RHS 求值顺序、数组/字典目标；既有 `TestPointer`/`TestPointerErrors` 继续覆盖解释器
- **已知限制**：指针指向 traveller 并写入时的历史/rollback 细节与解释器有差异（核心值读写一致）；CBE 对未执行 `if`/`while` 分支中声明的局部变量仍按静态 cell 视为已定义，`&local` 可能不报未定义（AOT 已对齐）
- **文档**：`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`cbe.go` 帮助

### 未发布 —— `super` 属性赋值（三端对齐）

- **语义**：`super.x = v` 与复合赋值（`+=` 等）更新直接父类声明的默认属性（与 `super.x` 读取同一位置）；不修改实例自身字段；父类已有实例保留旧值，新实例使用更新后的默认值；支持赋值表达式与嵌套闭包中的 `super`；父类无该属性报 `superclass has no member: X`，无父类/方法外错误对齐；父类字段类型约束存在时转换/检查
- **解释器**：`evalAssignTarget`/`evalAssignTargetRef` 新增父类默认属性目标（`refSuperProperty`），RHS 先求值，再解析父类并检查属性存在
- **AOT**：新增运行时 `aotSuperParent`/`aotSuperPropGet`/`aotSuperSet`，`emitAssign` 对 super 目标生成 RHS 先求值、复合赋值读旧值后写回
- **CBE**：新增 IR `SuperAssign`（captures 采集 this/super 与 value）、运行时 `rt_super_parent_class`/`rt_super_prop_get`/`rt_super_prop_set`，`superAssignExpr` 生成 RHS 先求值
- **测试/示例**：新增 `examples/cbe/super_property_assign.chpp`、`TestCBackendSuperPropertyAssignExample`、`TestAOTParitySuperPropertyAssignCBEExample`、`TestSuperPropertyAssignment`、`TestLowerSuperPropertyAssignment`；覆盖基本/复合赋值、赋值表达式、闭包捕获、父类/子类字段分离、父类新实例与旧实例、方法外/无父类/父类无成员错误
- **文档**：`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md`、`cbe.go` 帮助

### 未发布 —— 多父接口继承（三端对齐）

- **AST/解析器**：`InterfaceLiteral.Extends` 从单个 `*Identifier` 改为 `[]*Identifier`；`interface C extends A, B { ... }` 支持逗号分隔父接口列表，String 输出 `extends A, B`；缺名/空项/尾逗号在解析期报错
- **解释器**：`evalInterfaceLiteral` 按从左到右求值每个父接口，求值后立即检查接口类型（非接口报 `interface parent must be an interface, got T`，缺失沿用 `identifier not found`），前面的错误会阻止后续父接口求值；方法集合按父接口顺序合并（各自方法顺序保留）在前、自身方法在后；重声明时父接口取声明前旧绑定
- **IR/CBE**：`InterfaceLit.Parent` 改为 `Parents []Expr`；`lowerInterfaceDecl` 依次 lower 所有父接口，`captures` 遍历全部父接口；CBE `interfaceLitExpr` 对每个父接口依次求值并 `rt_interface_extend`（复用运行时类型检查与方法追加）；AOT `emitInterfaceLiteral` 生成逐父接口求值/类型检查/方法追加代码，再追加自身方法并绑定名字
- **测试/示例**：新增 `examples/cbe/interface_multi_parent.chpp`、`TestCBackendInterfaceMultiParentExample`、`TestAOTParityInterfaceMultiParentCBEExample`、`TestParseInterfaceMultipleExtends`、`TestLowerInterfaceMultipleExtends`、解释器 `TestInterfaceMultipleInheritance`；更新既有单父接口解析测试；覆盖多父方法合并与多级继承、缺少父接口方法错误、父接口顺序求值与错误阻止后续求值、非接口/缺失父接口、表达式位置父接口、函数内局部继承与重声明
- **文档**：`docs/BACKEND.md`、`docs/AOT_PARITY.md`、`docs/AOT.md` 接口行、`cbe.go` 帮助

### 未发布 —— 大数 big int / big float（CBE）

- **大数运行时**：新增 `RT_BIGINT`/`RT_BIGFLOAT`；`big int` 用 base 1e9 limbs 的任意精度十进制整数（`+ - * / %` 精确、向零截断除法、余数符号随被除数）；`big float` 用内嵌 libbf（MIT，`cbackend/third_party/libbf/`）的 256 位二进制浮点（`BF_RNDN`）；`rt_big_infix` 统一处理大数运算、比较与错误文案，`rt_values_equal`/`rt_match_values_equal` 对大数保持指针身份（与解释器 `objectsEqual` 一致），`==`/`!=` 走数值比较
- **解析与格式化**：BigInt 十进制解析/输出；BigFloat 解析对齐 Go `big.Float.SetString` 的常用形式（十进制/指数、`Inf`、十六进制浮点、合法下划线；拒绝 `Infinity`/`NaN`），格式化对齐 Go `big.Float.Text('g',-1)`（指数 < -4 或 >= 6 用科学计数法 `e±NN`，否则定点；处理 `-0`/`±Inf`）
- **IR/lowerer**：新增 `BigIntLit`；`validateTypeHint`/`lowerLet` 接受 `big int`/`big big int`/`long`/`long long`/`big float`/`long double`；`make big int/big float` 生成大数零值；函数参数/返回/字段/traveller 的类型约束经 `rt_coerce_type`/`rt_type_ok` 支持大数
- **C 运行时类型与内置**：`rt_typename`/`rt_repr_string`/`rt_fprint_val`/`rt_bbool`/`rt_bstr`/`rt_btype` 支持大数；`bool(big)` 按符号，`if`/`&&`/`||` 的 truthiness 保持解释器的“非 nil/false 即真”；`int(big)`/`float(big)` 保持 `cannot convert BIGINT to ...`；一元 `-`/`**` 按解释器报 unknown operator
- **构建/emit-c**：`cbackend/compiler.go` 嵌入 libbf/cutils 支持文件；按支持源码、目标平台与编译器路径的哈希缓存编译后的 `chpp_libbf.o`/`chpp_cutils.o`/`chpp_big_support.o`（缓存不可用时回退到临时目录源码编译），再与生成的 C 链接；GCC/Clang 与 TinyCC 均以 `-DCONFIG_BIGNUM` 编译支持文件（TinyCC 补 `__builtin_clz*` 与 Windows `log2` 回退，Windows TinyCC 不链接 `-lm`）；`chpp cbe --emit-c`/`--emit-c-only` 把 `chpp_libbf.c/h`、`chpp_cutils.c/h`、`chpp_big_support.c` 写到输出 C 旁边；`--emit-c-only` 测试检查这些文件存在
- **示例/测试**：新增 `examples/cbe/big_numbers_extra.chpp`；`TestCBackendBigNumbersExample`（`examples/aot_big_demo.chpp`）、`TestCBackendBigNumbersExtraExample`、`TestLowerBigNumbers`、`TestAOTParityBigNumbersExtra`；`TestCBackendRejectsUnsupported` 改用仍不支持的 `import "server"`，IR 拒绝表移除大数条目；本机另用固定随机种子生成 40 组大整数 + 25 组大浮点差分脚本，解释器/AOT/CBE 输出一致；GCC 与内嵌 TinyCC 两条路径均实际编译运行大数示例
- **文档**：`docs/BACKEND.md` 支持表/不支持清单/已知限制/实现细节/测试清单、`docs/AOT_PARITY.md` 补充、`cbe.go` 帮助

### 未发布 —— 同名带参数类型标注函数重载（CBE）

- **IR/lowerer**：`Assign` 增加 `OverloadName`/`OverloadSig`；`collectFunc` 允许同名顶层函数并保存每个声明对应的 `Function`；顶层 typed 声明改为点亮声明门控 + 注册重载 + 普通绑定仅在未定义时写入；局部语句位置/表达式位置 typed 命名函数同样注册重载并仅在普通绑定未定义时写入；新增重载名扫描（覆盖 if/while/try/finally/match/transaction 与表达式位置 typed 命名函数，for 循环体/catch/嵌套函数体作为独立环境单独扫描）；每个函数/闭包/for 每轮/catch 环境维护当前重载名集合，调用点据此生成重载分派
- **C 运行时**：新增 `RtOverloadTable`、`rt_overload_define`、`rt_overload_has`、`rt_overload_try`；按精确签名 > 可隐式转换（签名排序，对齐 AOT）> 全 any 分派；注册时替换同签名并在普通绑定未定义时写入；`rt_overload_try` 不命中返回 0
- **C 后端**：顶层 main、每个顶层函数、每个闭包/方法/模块入口、每个 for 循环体与 catch 块各自声明独立 `RtOverloadTable` 并在对应代码生成上下文切换；`overloadCallExpr` 重写为：表中有该名字条目时先求值一次实参并尝试分派，未命中则解析普通绑定（失败不再求值实参）后第二次求值实参调用；表为空时先解析普通绑定再求值一次实参；`Assign` 的 `OverloadName` 生成 `rt_overload_define`
- **测试**：新增 `TestCBackendFunctionOverloadExample`、`TestCBackendNestedOverloadExample`、`TestCBackendNestedOverloadLoopExample`（复用既有 AOT 示例锁定三端一致）；新增 `TestLowerTopLevelFunctionOverloads`；移除旧的编译期重载拒绝测试/IR 用例
- **文档**：`docs/BACKEND.md` 支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md` 补充、`cbe.go` 帮助

### 未发布 —— 赋值表达式与操作数求值顺序三端对齐

- **解释器**：`evalAssignExpression` 复合赋值与 `evalIncDecExpression` 改用 `evalAssignTargetRef` 缓存目标（环境变量、实例字段、数组/字典下标、指针），目标对象与下标只求值一次，读取旧值→运算→写回共用同一目标；简单赋值保持 RHS 先求值再求值目标（原本如此）；数组写入时重新检查边界，字典键/数组索引校验与错误文案沿用既有语义
- **AOT**：新增 `emitAssignExpr`，支持赋值表达式（含复合赋值）并返回新值：生成纯 Go IIFE（局部 `_res`，复用 `emitAssign`），可用于 `let` 初始化、条件、调用实参、嵌套赋值、局部/隐式变量、下标/属性目标；下标简单/复合赋值改为先求值 RHS，再求值目标对象与下标（各一次）；标识符复合赋值先把 RHS 存入临时变量再读旧值（函数名绑定与局部声明门控分支此前已如此）；属性赋值保持 RHS 先行
- **CBE**：`IndexAssign` 改为先求值 RHS，再求值对象与下标（各一次）；属性/标识符/复合赋值原本即 RHS 先行；与解释器/AOT 三端求值顺序一致
- **示例/测试**：新增 `examples/assignment_order_demo.chpp`（简单/复合赋值与自增的副作用求值顺序、属性赋值、标识符 RHS 副作用、赋值表达式新值、嵌套/局部/隐式赋值表达式、if 条件与调用实参）；新增 `TestCBackendAssignmentOrderExample`、`TestAOTParityAssignmentOrderCBEExample`
- **文档**：`docs/BACKEND.md` 支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md` 补充与下标复合赋值行、`docs/AOT.md` 赋值表达式行、`cbe.go` 帮助

### 未发布 —— 表达式位置 `++`/`--` 三端对齐

- **解析器/AST**：新增 `ast.PostfixExpression`（`String()` 输出 `(x++)`）；`PrefixExpression` 支持 `++`/`--` 前缀；新增 `POSTFIX` 优先级（高于索引/调用/前缀）；目标校验沿用变量、数组下标、实例属性（排除 `super` 属性），非法目标解析期带行号报错；整条语句 `x++`/`x--` 仍转换为 `x += 1`/`x -= 1` 的 `AssignExpression`，保留原有语句结果（新值）与 AST 形状
- **语义**：后缀 `x++`/`x--` 返回修改前旧值，前缀 `++x`/`--x` 返回修改后新值；读写复用既有复合赋值路径（类型转换/检查、const 只读、traveller 历史、隐式变量、闭包/局部声明门控、数组/字典下标与实例属性）；写入失败（const、越界、类型不匹配）时后缀也返回错误，不返回旧值
- **解释器**：`Eval` 处理前缀 `++`/`--` 与 `PostfixExpression`，`evalIncDecExpression` 读旧值→`+/- 1`→写回；错误对象/行号路径沿用既有赋值
- **IR/CBE**：`CompoundAssign`、`IndexCompoundAssign`、`PropertyCompoundAssign` 增加 `Postfix` 标志；lowerer 新增 `lowerIncDecExpr` 合成复合赋值（`PostfixExpression` 标记后缀，前缀与语句级糖返回新值；入口取走并清零标志，嵌套赋值不继承）；CBE 三个代码生成分支在写入后追加返回旧值；`ir` 扫描/捕获/行号/静态类型推断与 AOT AST 扫描补齐 `PostfixExpression`
- **AOT**：新增 `emitIncDec` 以纯 Go IIFE 生成（可安全用于 `while` 条件等每次重新求值的上下文），覆盖顶层/局部声明门控/隐式变量/闭包/traveller/函数名绑定与下标/属性目标；`collectAssignedFuncs` 识别 `++`/`--` 目标函数名，`scanNamedFuncLits`/`aotNodeLine` 支持新节点
- **示例/测试**：新增 `examples/incdec_expr_demo.chpp`（变量/数组下标/字典下标/实例属性、前缀/后缀、循环条件、优先级、float/字符串、局部变量、闭包、隐式变量、方法内 `this.n++`、语句级糖保持、缺失变量与 const 错误）；新增 `TestCBackendIncDecExprExample`、`TestAOTParityIncDecExpr`、`parser` 的 `TestParseIncDecExpressions`、`interpreter` 的 `TestIncDecExpressionForms`/`TestIncDecExpressionErrors`、`ir` 的 `TestLowerIncDecExpressions`；更新 `TestParseIncDecRejectsInvalidForms` 为真正非法形式
- **文档**：`docs/BACKEND.md`（支持表/不支持清单/已知限制/测试清单）、`docs/AOT_PARITY.md` 补充与历史说明、`cbe.go` 帮助

### 未发布 —— 接口继承 `interface B extends A`（三端对齐）

- **解析器/AST**：`InterfaceLiteral` 增加 `Extends *Identifier`，`parseInterfaceLiteral` 接受单父接口 `interface B extends A { ... }`（`extends` 后必须跟标识符）；`String()` 输出 `interface Child extends Base { b }`；多父接口/缺少父接口名/非标识符父级解析期带行号报错
- **解释器**：`evalInterfaceLiteral` 在声明点按普通标识符求值父接口（缺失沿用 `identifier not found: X`，非接口报 `interface parent must be an interface, got T`），方法集合 = 父接口方法（在前）+ 自身方法（在后）；`class ... implements` 校验自动覆盖继承方法；重声明时父接口取声明前旧绑定；函数/闭包内局部接口继承可用
- **IR/CBE**：`InterfaceLit.Parent Expr`，captures 采集父接口变量（闭包内接口继承）；`lowerInterfaceDecl` 降低父接口表达式；`interfaceLitExpr` 先求值父接口再 `rt_interface_extend(child, parent)` 复制父方法（父接口非接口运行时报 `interface parent must be an interface, got T`）；CBE 的 `implements` 检查使用合并后的方法集合
- **AOT**：`emitInterfaceLiteral` 生成父接口求值（走 `emitExpr` 的运行时/作用域语义）、`*aotInterface` 类型检查与父方法合并代码，错误文案与解释器一致
- **示例/测试**：新增 `examples/cbe/interface_inheritance.chpp`（单父/多级继承、缺少继承方法、父接口缺失/非接口 INTEGER/CLASS、表达式位置父接口、重声明取旧绑定、函数内局部接口继承）；`TestCBackendInterfaceInheritanceExample`、`TestAOTParityInterfaceInheritanceCBEExample`；`parser` 的 `TestParseInterfaceExtends`/`TestParseInterfaceExtendsRejectsInvalidForms`；`interpreter` 的 `TestInterfaceInheritance`；`ir` 的 `TestLowerInterfaceExtends`
- **文档**：`docs/BACKEND.md`（支持表/已知限制/测试清单）、`docs/AOT_PARITY.md`、`docs/AOT.md`、`cbe.go` 帮助
- **已知限制**：仅支持单父接口；不支持多父接口、运行时接口类型标注、鸭子类型、接口方法参数签名校验

### 未发布 —— AOT 函数 else 分支错误与控制流对齐

- **AOT 函数 `else` 语义**：`fn f() {...} else {...}` 的 else 分支现在对齐解释器/CBE：else 的返回值、`return`/`break`/`continue` 控制信号、`throw` 与运行时错误全部被忽略；函数体正常结束、提前 `return` 或抛错时 else 都会运行；函数体自身的错误原样保留并继续传播
- **实现**：`emitFuncAlternative` 外层 `defer` 先 `recover()` 函数体的 `aotThrown`，在独立嵌套函数/恢复帧中运行 else（`aotThrown` 被吞掉，非语言 panic 原样重抛），最后重新抛出函数体原始错误；else 内的局部声明/闭包捕获仍作用于函数环境，方法/init/闭包/类型标注函数统一生效
- **示例/测试**：新增 `examples/cbe/function_else_errors.chpp`（正常体+else throw、正常体+else 运行时错误、体 throw+else throw、体 throw+else 正常、提前 return、类型标注、else 内 return、闭包、方法、init、体错误后 else 仍运行等）；`TestCBackendFunctionElseErrorsExample`、`TestAOTParityFunctionElseErrorsCBEExample`；三端 stdout 逐字节一致
- **文档**：`docs/AOT_PARITY.md` 函数 else 行、`docs/AOT.md` 实现说明、`CHANGELOG.md`

### 未发布 —— 带参数类型标注顶层函数名赋值（CBE/AOT 三端对齐）

- **CBE 带类型顶层函数活绑定**：`fn f(int x)` 现在同时拥有全局隐式活绑定 cell（`fnVars`）与声明门控（`typedGates`）；声明点先点亮门控，再 `Assign{DefineIfUndefined:true}` 写入函数值（`rt_cell_define_if_undefined`，仅未定义时写入，不覆盖已有赋值/let）；赋值/复合赋值只改普通绑定，重载表保留；值读取/别名走普通绑定
- **顶层重载分派**：IR `Call` 新增 `OverloadVar *Var`；顶层环境调用带类型函数由 `overloadCallExpr` 生成：门控未声明时先解析普通绑定再求值实参一次；门控已声明时先求值实参一次，运行时 `rt_overload_matches` 按精确签名 > 可隐式转换 > any 匹配（对齐 `Environment.LookupOverload`），未匹配则解析普通绑定并第二次求值实参后调用（对齐解释器回退路径的实参二次求值）；函数/闭包/方法/for/catch 子环境看不到顶层重载表，只走普通绑定动态调用
- **IR**：`Assign.DefineIfUndefined`、`Call.OverloadVar`；`lower.go` 为带类型顶层函数建立活绑定并在顶层调用点生成重载分派；`currentEnvFuncs` 不再把已有 cell 的带类型函数重复计入快照
- **AOT 修复**：重载回退实参求值顺序三端对齐——新增 `aotEnvOverCallLazy`（顶层与嵌套局部重载调用），重载未匹配时先解析普通绑定、第二次求值实参再调用；`aotEnvOverCall` 回退查找改为沿 `env.parent` 链（`aotEnvLookupVar`），`aotEnvOverCallChecked` 同步；`examples/aot_nested_overload_demo.chpp` 增补嵌套重载回退副作用用例
- **示例/测试**：新增 `examples/cbe/typed_function_assign.chpp`（声明前赋值/调用、声明不覆盖已有绑定、赋值后值读取、顶层重载命中与回退副作用、子环境只走普通绑定、let 前后遮蔽、混合 typed/any、float 转换、nil 与 arity 回退、复合赋值错误）；`TestCBackendTypedFunctionAssignExample`、`TestAOTParityTypedFunctionAssignCBEExample`；`TestCBackendRejectsFunctionOverload`（同名带类型顶层函数重载仍编译期拒绝）；IR `TestLowerFunctionAssignmentBinding` 更新并新增断言；`TestLowerRejectsUnsupportedWithLine` 用例改为重载拒绝；`TestLowerTypedFunctionsAndMethods` 更新语句索引
- **文档**：`docs/BACKEND.md`、`docs/AOT_PARITY.md` 补充、`cbe.go` 帮助、`CHANGELOG.md`
- **已知限制**：同名带参数类型标注顶层函数重载仍不支持（`collectFunc` 编译期拒绝）；`let`/`const` 声明前向可见性、`start()/close()`、其他内置模块等仍未实现

### 未发布 —— CBE 局部命名函数前向引用与互递归

- **语句位置局部命名函数前向引用/互递归**：IR lowerer 在作用域入口预声明同环境语句位置局部命名函数为未定义隐式 cell（`predeclareLocalFuncs` / `scanLocalFuncStmt` / `scanLocalFuncExpr`），先创建的闭包捕获该 cell；声明执行前读取/调用仍报可捕获的 `identifier not found`，声明执行后同一 cell 可用。覆盖函数体与 else、嵌套 if/while/try/match/transaction、模块顶层；`for` 循环体每轮独立环境在其块降低时扫描
- **不预声明的情况**：`let`/`const` 与表达式位置命名函数仍在求值时定义；闭包内给未声明名字赋值且外层同名 `let`/`const` 在闭包之后声明的静态解析限制保持（已写入文档）
- **模块顶层**：模块入口在语句循环前预声明顶层语句位置局部函数，模块函数间前向引用与互递归可用；模块顶层 `let`/`const` 变量在闭包之后声明的前向可见性仍为限制
- **运行时无需改动**：复用已有 `rt_cell_new_undefined` / `rt_cell_get_checked` / `rt_cell_redefine`（声明前读取检查、声明时置 defined 并清历史、隐式赋值后声明覆盖语义与解释器一致）
- **示例/测试**：新增 `examples/cbe/local_forward_refs.chpp`（互递归、闭包前向引用、遮蔽顶层函数、声明前读取/调用错误、声明前赋值、if/loop/try/match、重复声明等）与 `examples/cbe/module_forward_refs/{main,lib}.chpp`；`TestCBackendLocalForwardRefsExample`、`TestCBackendModuleForwardRefsExample`、`TestAOTParityLocalForwardRefsCBEExample`、`TestAOTParityModuleForwardRefsCBEExample`、`TestLowerLocalForwardFunctionRefs`
- **文档**：`docs/BACKEND.md` 支持表/已知限制/模块说明、`docs/AOT_PARITY.md` 补充、`cbe.go` 帮助（同时修正 os.run/os.exec 已实现的旧文案）、`CHANGELOG.md`

### 未发布 —— CBE 补齐 os.run/os.exec 进程执行

- **`os.run(name, args...)`**：CBE 实现直接执行程序（不经 shell），全部参数按 Inspect 转字符串，分别捕获 stdout/stderr，返回 `{code, out, err}` 哈希；非零退出码保留；缺参报 `os.run 需要命令名`；找不到命令（ENOENT）文案对齐解释器 `os.run: exec: "name": executable file not found in %PATH%`（Windows）/`$PATH`（POSIX）
- **`os.exec(command)`**：Windows 经 `cmd.exe /c`、POSIX 经 `sh -c` 执行整串命令；成功返回 stdout 字符串、非零退出返回 stderr 字符串，额外参数忽略；缺参报 `os.exec 需要一条命令`
- **运行时实现**：Windows 用 `_spawnvp(_P_WAIT, ...)` + `tmpfile` 重定向 fd 1/2（`SetHandleInformation` 标记句柄可继承），子进程 stdin 指向 `NUL`；POSIX 用 `tmpfile` + `pipe(FD_CLOEXEC)` + `fork`/`execvp`/`waitpid`，子进程 stdin 指向 `/dev/null`，exec 失败经 pipe 回传 errno；子进程继承环境变量；同步阻塞执行
- **已知限制**：非 ENOENT 的启动失败（权限不足、参数过长等）错误文本与 Go 的 `fork/exec ...` 可能不同；Windows 命令与参数走窄字符 `_spawnvp`，非 ASCII 受系统代码页限制；无超时/取消
- **示例/测试**：`examples/cbe/os_run_exec.chpp`、`TestCBackendOsRunExecExample`、`TestAOTParityOsRunExecCBEExample`（三端逐字节一致：直接执行与 shell 命令、stdout/stderr 分离与退出码、成功/失败返回、stderr 成功时忽略、环境变量继承、参数空格、缺参/找不到命令错误文案）
- **文档**：`docs/BACKEND.md` 支持表/已知限制/实现/测试清单、`docs/AOT_PARITY.md`、`cbe.go` 帮助；在线文档 `/doc/cbe/` 同步更新

### 未发布 —— README 文档收尾（readme-skill）

- 按新安装的 [readme-skill](https://github.com/loveranmar/readme-skill) 重写 `README.md` 与 `README.en.md`（各 344 行，中英文结构对应）：居中 Hero、`docs/logo.png`、在线文档链接；移除徽章墙与 emoji 标题；覆盖是什么、功能特性、技术栈、安装、使用示例、时间旅行与快照、语言要点、原生编译、包管理与内置模块、CLI 参考、文档资源、许可证
- 9 段 `chronos` 示例均以本地 `chpp.exe` 实跑通过且输出与注释一致；12 个本地链接存在，12 个外部链接 HTTP 200；`chpp run`/`chpp aot`/`chpp cbe` 命令已用 hello 脚本实测
- 技能变更：删除旧 `readme-writer`，安装 `readme-skill`（`SKILL.md`、`references/example.md`、`references/public/og-image.png`、`LICENSE` 与上游 blob 校验一致）
- 文档收尾：更新 README 文档。

### 未发布 —— 特殊全局名隐式赋值补齐与 HOF 回退（CBE + AOT）

- **隐式赋值补齐**：移除 lowerer 的 `implicitShadowReserved`，`start`/`close`/`startTime`/`inputs` 与全局数组高阶函数名 `map`/`filter`/`forEach`/`reduce`/`find`/`sort` 可被未声明直接赋值预声明为隐式 cell；赋值前读取/复合赋值运行期报可 catch 的 `identifier not found`，赋值后读取同名变量；`start()`/`close()` 并发调用语义与带参数类型标注的顶层函数名赋值仍不支持
- **HOF 回退（CBE）**：IR `Call` 新增 `HofVar *Var`；lowerer 对隐式变量遮蔽全局 HOF 名的调用生成带 `HofVar` 的动态调用；CBE `hofFallbackCallExpr` 先求值实参一次，再以 `rt_cell_is_defined` 分派：已定义则 `rt_call(rt_cell_get(cell), ...)`，未定义则调用 `rt_global_map/filter/foreach/reduce/find` 或 `rt_sort_builtin`；赋值后非函数调用先求值实参再报 `not a function: T`，闭包共享同一 cell
- **HOF 回退（AOT 修复）**：新增运行时 `aotEnvHas`，在顶层/隐式局部与 `localDefFlags` 分支为 HOF 名生成条件回退到 `aotBMap/aotBFilter/aotBForEach/aotBReduce/aotBFind/aotBSort`；修复隐式赋值或显式 `let` 同名遮蔽时声明/赋值前调用错误报 `identifier not found` 的差异
- **示例/测试**：新增 `examples/cbe/implicit_special_globals.chpp`、`examples/cbe/hof_let_shadow.chpp`、`TestCBackendImplicitSpecialGlobalsExample`、`TestCBackendHofLetShadowExample`、`TestAOTParityImplicitSpecialGlobalsCBEExample`、`TestAOTParityHofLetShadowCBEExample`、`ir` 的 `TestLowerImplicitSpecialGlobalsAndHofFallback`；`TestCBackendRejectsImplicitShadowing` 改名 `TestCBackendRejectsTypedFunctionAssignment` 并只保留带类型顶层函数赋值拒绝；`ir` 拒绝表移除 `assign-special`
- **文档**：`docs/BACKEND.md` 支持表/不支持/实现/测试清单、`docs/AOT_PARITY.md` 补充、`cbe.go` 帮助；在线文档站 `/doc/cbe/` 同步更新

### 未发布 —— 带参数类型标注顶层函数声明前调用三端对齐

- **声明门控**：带参数类型标注的顶层函数保持原有静态/重载调用路径与赋值编译期拒绝，但为每个函数建立独立的全局隐式声明门控 `$fn_gate_<name>`（`typedGates map[*Function]*Var`，不进入作用域/用户变量/快照）；声明语句在源码位置生成 `Assign{Define:true, BoolLit(true)}` 点亮门控；IR `Call`/`FuncRef` 增加 `Gate *Var`
- **运行期语义**：C 后端在求值实参（调用）或返回函数值（引用）之前先 `rt_cell_get_checked(gate, name)`，因此声明前直接调用、值读取、声明前创建的闭包提前调用均报可 catch 的 `identifier not found: <name>`（先报错再求值实参，对齐解释器）；声明后静态调用、函数值、别名和间接调用正常；`implements` 引用带类型函数也带门控
- **保留与已知差异**：带参数类型标注的顶层函数名赋值仍编译期带行号拒绝；AOT 对声明前调用带副作用实参仍会先求值实参再报错（解释器与 CBE 不求值实参），已记录为已知 AOT 差异
- **示例/测试**：新增 `examples/cbe/typed_predecl_call.chpp`、`TestCBackendTypedPredeclCallExample`、`TestAOTParityTypedPredeclCallCBEExample`；`ir/ir_test.go` 更新 `TestLowerFunctionAssignmentBinding`（`$fn_gate_h`、BoolLit(true) 初始化、带门控静态调用）与 `TestLowerTypedFunctionsAndMethods`（门控初始化语句导致 class 下标变化）
- **文档**：`docs/BACKEND.md` 支持/限制/实现/测试、`docs/AOT_PARITY.md` 补充与已知 AOT 差异、`cbe.go` 帮助；在线文档站 `/doc/cbe/` 状态同步更新

### 未发布 —— 无类型顶层函数声明前调用三端对齐

- **统一为全局活绑定**：CBE 不再只给会被赋值的无类型顶层函数建 `fnVars`（删除 `collectAssignTargets`），所有无类型顶层函数名在全局预声明为隐式 cell，声明语句在源码位置生成 `Assign{Define:true, FuncRef}`；声明执行前直接调用、读取函数值或提前调用声明前创建的闭包都运行期报可 catch 的 `identifier not found: <name>`，声明执行后同一 cell 可读取/调用/赋值/经绑定递归；函数体内调用未来声明的顶层函数按调用时声明状态解析；`let ref = target` 保存旧函数值、重新赋值 target 后 ref 仍调用旧函数，三端一致
- **原有语义保持不变**：顶层无类型函数名赋值、`mark/restore/diff` 单次快照、递归与 `let` 复用等行为继续通过；顶层 `transaction` 快照现在也包含已声明的无类型函数活绑定，回滚可恢复被暂时覆盖的函数名（`TestLowerTransactionStmt` 顶层快照为 `[f g]`）
- **保留限制**：带参数类型标注的顶层函数仍保持静态/重载路径（不建全局 cell），声明前顶层调用/引用仍编译期带行号拒绝，赋值仍编译期拒绝
- **示例/测试**：新增 `examples/cbe/predecl_call.chpp`、`TestCBackendPredeclCallExample`、`TestAOTParityPredeclCallCBEExample`；更新既有 IR 测试的顶层语句索引/期望（函数声明初始化语句、`TestLowerFunctionAssignmentBinding` 无类型函数建立活绑定、带类型参数函数保持静态、`TestLowerTransactionStmt` 快照 `[f g]`）
- **文档**：`docs/BACKEND.md` 支持表/限制/实现/测试、`docs/AOT_PARITY.md`、`cbe.go` 帮助；在线文档站 `/doc/cbe/` 状态同步更新

### 未发布 —— 无类型顶层函数名赋值三端对齐

- **CBE 支持无类型顶层函数名赋值**：`ir/lower.go` 用 `collectAssignTargets` 保守扫描 AST 里被赋值的标识符目标，命中顶层函数名时为它建立全局隐式活绑定（`lowerer.fnVars`，`Var.Global/Implicit`）；顶层函数声明在源码位置生成 `Assign{Define:true, Value:FuncRef}`（`rt_cell_redefine`，写入闭包并清历史/类型约束，对齐解释器 `env.Define`），赋值、读取与调用按当前绑定解析（动态 `rt_call`）
- **语义覆盖**：声明前赋值 `f = 5` 后声明覆盖为函数、覆盖为闭包/非函数、赋值前读取/调用报可 catch 的 `identifier not found`、嵌套函数内赋值更新共享全局绑定、经绑定递归、`mark/restore` 快照计数（`currentEnvFuncs` 排除已有 cell 的函数名避免双计）、`let` 复用后继续赋值为共享 cell；未在任何位置被赋值的顶层函数保持原静态直调与调用顺序检查
- **保留的限制**：带参数类型标注的顶层函数在解释器里另有 overloads 表（赋值只改普通绑定、调用仍走重载），仍以 `chpp cbe does not support assigning to a function: f (line N)` 编译期拒绝
- **示例/测试**：新增 `examples/cbe/function_assign.chpp`、`TestCBackendFunctionAssignExample`、`TestAOTParityFunctionAssignCBEExample`、`ir` 的 `TestLowerFunctionAssignmentBinding`；`TestCBackendRejectsImplicitShadowing` 与 `ir` 的拒绝样例改为带参数类型标注的顶层函数赋值
- **文档**：`docs/BACKEND.md`（支持/限制/测试）、`docs/AOT_PARITY.md`（补充与最后更新）、`cbe.go` 帮助；在线文档站 `/doc/cbe/` 的状态说明同步更新

### 未发布 —— 求值器特殊全局名的隐式赋值三端对齐

- **CBE 隐式赋值支持范围扩大**：lowerer 的 `implicitShadowReserved` 去掉 `mark`/`restore`/`diff`/`withSnapshot`/`Timeline`/`prints`，这些名字可由未声明直接赋值预声明为隐式 cell；赋值前读取/复合赋值运行时报可 catch 的 `identifier not found`，首次赋值后读取同名变量值；函数内/闭包共享同一隐式 cell
- **特殊调用仍按解释器拦截**：`mark`/`restore`/`diff`/`withSnapshot`/`Timeline` 的命名调用在 CBE lowerer 仍于作用域查找前走特殊形式，即使同名变量已赋值也不调用变量；`prints` 在独立 CLI 无任务输出缓冲时按普通变量/函数值调用
- **AOT 修正**：`withSnapshot` 与 `Timeline` 的调用拦截提前到通用实参求值和变量查找之前，修复这两个名字被隐式变量赋值后调用报 `not a function: T` 的三端差异（与 `mark`/`restore`/`diff` 的既有提前拦截保持一致）
- **保留的编译期拒绝**：仍拒绝隐式赋值 `start`/`close`/`startTime`/`inputs` 与全局数组高阶函数名 `map`/`filter`/`forEach`/`reduce`/`find`/`sort`，以及给顶层函数名赋值（显式 `let` 同名遮蔽仍允许）
- **示例/测试**：新增 `examples/cbe/implicit_special_shadow.chpp`（赋值前读取报错、赋值后读取、时间旅行 API 在变量绑定后仍特殊调用、函数内更新共享变量、`prints` 函数值调用）、`TestCBackendImplicitSpecialShadowExample`、`TestAOTParityImplicitSpecialShadowCBEExample`、`ir` 的 `TestLowerImplicitSpecialShadow`（6 个隐式 Var、`MarkCreateExpr`/`RestoreExpr` 调用保留）
- **文档**：`docs/BACKEND.md`（授权/限制/测试）、`docs/AOT_PARITY.md`（新行）、`cbe.go` 帮助

### 未发布 —— chmm 包格式升级：ZIP 容器与 main/version/requires/descriptions 数组

- **`.chm` 改为 ZIP 容器**：`chpp pack` 输出 ZIP；`chmm` 与 `chpp install` 自动识别 ZIP，同时继续兼容旧 tar.gz 包；ZIP 解包保持路径穿越、重复路径、符号链接、文件数/大小与总大小限制
- **`chm.json` 新字段**：`version` 支持非负整数数组（`[1, 0, 0]` 规范化为 `"1.0.0"`）；`main` 支持路径数组（`main[0]` 为 `import "<import>"` 的入口，其余文件保留在包内可按子路径导入）；`requires` 支持包名数组（不约束版本，规范化为 `"*"`）；新增 `descriptions` Markdown 说明文件数组。旧格式字符串 `version` / 字符串 `main` / 对象 `requires`（版本约束）继续兼容
- **完整校验**：`chmm` 安装时校验 `main` 数组每个入口与 `descriptions` 每个文件存在；非法 JSON（例如附件示例里 `version` 后缺逗号）严格拒绝；`chmm --info` 与 `chpp info` 展示 descriptions 列表及内容
- **三端解析**：解释器、Go AOT、typed IR/CBE 的第三方包解析器均支持 `main` 字符串或数组（取 `main[0]`）；子模块可按 `import "<pkg>/main/extra"` 等方式解析
- **测试**：新增 `TestChppPackZipNewFormatAndInstall`、`TestChppInstallLegacyTarGzCompatibility`、`TestChppInstallRejectsMalformedJSONInZip`、`TestInstallZipNewFormat`、`TestInstallZipValidation`、`TestInstallZipRequiresArray`、`TestResolvePackageModuleMainArray`（interpreter/ir）；现有 `TestCBackendPackageImportChmJSON` 改为新格式（main 数组、version 数组）
- **文档**：`docs/MODULES.md`、`README.md`、`README.en.md`、`cmd/chmm` usage 更新为新格式说明

```json
{
  "name": "example",
  "import": "example",
  "version": [1, 0, 0],
  "main": ["main/example.chpp", "main/extra.chpp"],
  "requires": [],
  "descriptions": ["README.md", "descriptions/other_descriptions.md"]
}
```

### 未发布 —— 表达式位置 match 分支逃逸三端对齐

- **CBE 运行时值对象**：新增 `RT_RETURN_VALUE`/`RT_BREAK`/`RT_CONTINUE` 标签与 `RtReturnValue` 负载；`rt_return_value`/`rt_break_value`/`rt_continue_value` 构造（Break/Continue 各自分配指针保持身份相等语义），`rt_unwrap_return_value` 在函数隐式返回边界解一层 ReturnValue；`type` 返回 `RETURN_VALUE`/`BREAK`/`CONTINUE`，`str`/`print` 输出内部值/`break`/`continue`，相等按指针身份，不可作哈希键
- **CBE 代码生成**：`cgen.matchStack` 为每个表达式位置 match 分支记录 label/result/loopBase/tryBase；`emitMatchEscape` 包装值并 `goto` match 结果标签；分支内 try/finally/transaction 以 flow 4/5/6 穿透 finally，`emitFlowDisposition` 在回到 match 入口层级时落到 match 标签；`matchExpr` 每个分支生成唯一标签（GNU 语句表达式）；`break`/`continue` 目标为分支内循环时保持真实控制流，目标在 match 外或无循环时产出值对象；`emitFunctionBody` 的隐式返回改用 `rt_unwrap_return_value`，显式 return 保持原值；`emitFunction`/`emitClosure` 重置 matchStack 使嵌套函数体恢复普通 return
- **lowerer**：移除表达式位置 match 分支内 `return`/`break`/`continue` 的编译期拒绝；模块顶层 return 仍拒绝，顶层/函数内表达式 match 的逃逸（含无循环 break/continue）产出值对象；更新 `TestLowerRejectsUnsupportedWithLine` 删除旧拒绝样例，新增 `TestLowerMatchExpressionEscapes`
- **测试/示例**：新增 `examples/cbe/match_expr_escape.chpp`（AOT 原 `examples/aot_match_escape_demo.chpp` 顶层 `lam` 重名，CBE 不支持顶层函数重定义，改名兼容；覆盖 let 中 ReturnValue、`return match`、语句 match 真返回、外层循环 break/continue 值对象、while 内 break、嵌套函数/类型标注/隐式返回边界解包）；新增 `TestCBackendMatchExprEscapeExample`、`TestAOTParityMatchExprEscapesCBE`，三端逐字节一致；额外测试 try/finally、transaction、嵌套 match、分支内循环 break 的 CBE 与解释器输出一致（AOT 对 try/finally 内 match break/continue 另有 `break is not in a loop` 编译失败，未纳入三端示例）
- **文档**：`docs/BACKEND.md`（match 支持行、已知限制、不支持清单/测试清单）、`docs/AOT_PARITY.md`（补充与 match 行测试）、`cbe.go` 帮助

### 未发布 —— `ui` 模块三端对齐 + 测试 UI 状态重置

- **CBE 运行时**：新增 `RT_UI` 值标签与 `RtUi` 元素结构；`rt_typename` 返回 `UI_ELEMENT`，`rt_repr_string`/`rt_fprint_val` 输出 `<ui tag id=eN>`，`rt_values_equal` 按实例身份相等（`rt_hash_key_of` 仍拒绝作键）；`rt_method` 分派 `update`/`set`/`id`（错误文案 `e1.update 需要一个字符串`、`UI 元素不支持方法 X`）
- **CBE ui 模块**：`rt_builtin_module("ui")` 导出 `reset/title/text/button/input/checkbox/slider/select/list/progress/image/row/card/show/html`，`rt_ui_ctor` 按闭包导出名分派；元素 ID（`eN`）与回调 ID（`cb_N`）共用 Seq 并按解释器顺序递增；回调仅接受普通函数（非绑定方法/内置）且只登记 ID；`row`/`card` 不注册元素并返回 nil；`selector`/`list` 子元素不注册 ID
- **HTML 渲染**：从解释器源码提取内联 CSS/JS 头尾常量逐字节嵌入；`rt_ui_write_el` 实现全部标签、`& < > "` 转义、默认 placeholder `请输入...`、slider/checkbox/progress/select/list/row/column/card 与回调桥，`ui.show() == ui.html()`；`examples/aot_ui_demo.chpp` 三端逐字节一致
- **lowerer**：CBE 内置模块列表加入 `ui`（错误提示同步列出 `math/json/fs/os/crypto/stream/test/ui`）；`cbe.go` 帮助同步
- **测试**：新增 `TestCBackendUIModuleExample`（既有 `examples/aot_ui_demo.chpp` 解释器 vs CBE 全量输出对比）；`aotCompareScript`/`cbeCompareScript`/`cbeCompareScriptInput` 在运行解释器前调用 `interpreter.ResetUI()`，修复既有 `TestAOTParityUIModule -count=3` 间歇失败（根因是解释器进程内 UI 全局状态跨测试残留，非属性 map 顺序；`TestAOTParityUIModule -count=3` 实测 28.653s 稳定通过）
- **文档**：`docs/BACKEND.md`（模块 ui 行、已知边界、不支持清单/测试清单）、`docs/AOT_PARITY.md`（ui 行更新与补充；纠正日志中 map 顺序猜测）、`cbe.go` 帮助

### 未发布 —— 普通内置函数名的隐式遮蔽三端对齐

- **IR**：新增 `ShadowedIdent{Name, Var, LineNo, Typ}` 表达式节点（被隐式变量遮蔽的普通内置名读取/调用）；`walkExprRefs` 采集 `ShadowedIdent.Var`，闭包共享同一隐式 cell
- **CBE lowerer**：`implicitShadowReserved` 只保留求值器特殊全局名（`map/filter/forEach/reduce/find/sort`、`mark/restore/diff/withSnapshot/Timeline`、`start/close/startTime`、`prints/inputs`）；普通 `cBuiltins` 名允许被未声明直接赋值隐式预声明为未定义 cell；标识符读取与调用改用 `ShadowedIdent`（调用走动态 callee，保持先 callee 后实参顺序）；特殊全局名隐式赋值仍带行号报 `implicitly shadowing a special global: X`
- **CBE 运行时**：新增 `rt_cell_get_or_builtin(cell, name)`——cell 未定义时回退 `rt_builtin_value(name)`（内置函数值），已定义则取 cell 值；赋值后非函数调用先求值实参再报 `not a function: T`；直接内置调用的编译期 arity 检查在被隐式遮蔽的作用域里改走运行时分派
- **AOT**：普通内置名被顶层变量或隐式局部变量遮蔽时，读取改用 `aotEnvReadOr(owner/name, aotBuiltinValue(name))`，带参调用用 `aotCall(aotEnvReadOr(...), args...)`（同时修复显式顶层 `let` 遮蔽内置声明前读取的回退）；`aotBuiltinValues` 补齐 `assert/assertEq/assertThrows` 内置值；新增 `aotRegularBuiltin` 判定（排除求值器特殊名）
- **示例/测试**：新增 `examples/cbe/implicit_builtin_shadow.chpp`（`len`/`abs`/`min`/`max`/`str`/`print` 赋值前回退内置、赋值后变量、函数/闭包共享 cell、非函数调用错误、保存内置函数值）、`TestCBackendImplicitBuiltinShadowExample`、`TestAOTParityImplicitBuiltinShadow`、`ir` 的 `TestLowerImplicitBuiltinShadow`；`TestCBackendRejectsImplicitShadowing` 与 `ir` 的拒绝样例改为特殊全局名 `start = 1`
- **文档**：`docs/BACKEND.md`（说明、标识符解析/赋值/不支持清单/测试清单）、`docs/AOT_PARITY.md`（新增普通内置隐式遮蔽三端对齐行、补充）、`cbe.go` 帮助

### 未发布 —— 未知/未解析函数调用实参求值顺序三端对齐（AOT 补齐）

- **语义**：解释器/CBE 对未知函数名、未解析 callee 已是先报 `identifier not found`（类方法漏写 `this.` 时带 `thisMemberHint` 提示）再求值实参；AOT 此前未知调用会把实参先求值。补齐 AOT：
- **AOT 运行时**：新增 `aotEnvOverCallChecked(env, name, argsFn)`（先检查当前 env 重载表或 `vars[name]` 普通绑定，解析失败先走 `aotUnknownIdent`，成功后才调用实参 thunk 并进入 `aotEnvOverCall`）与 `aotEnvCallDualChecked(env, name, argsFn)`（先沿 `env.parent` 确认存在普通绑定，再求值实参并调用 `aotEnvCallDual`）
- **AOT 生成器**：未知调用回退（`aotEnvOverCallChecked`）、`localDefFlags` 局部声明前回退、顶层绑定/变量函数调用带参路径改用 checked 版本；无参调用保持原路径；普通非函数变量调用仍先求值实参再报 `not a function: T`（对齐解释器 `evalCallExpression` 先取 fn 再求值 args、`applyFunction` 判类型）
- **示例/测试**：新增 `examples/aot_unknown_call_order_demo.chpp`（字段/方法漏写 `this.` 的未知 callee 带副作用实参先报提示不求值实参；`missing(side())`/`x(side())`/`nothing()` 先报错；`num(side())` 先求值实参再报 `not a function: INTEGER`）、`TestAOTParityUnknownCallEvalOrder`、`TestCBackendUnknownCallEvalOrderExample`
- **文档**：`docs/AOT_PARITY.md`（未定义标识符行更新与补充、备注更新）、`docs/BACKEND.md`（说明与测试清单）、`cbe.go` 帮助

### 未发布 —— 类方法 `thisMemberHint` 三端对齐

- **IR**：`UnknownIdent` 增加 `ThisVar *Var`（所在方法的 `this`，可为 nil）；`ir/captures.go` 的 `walkExprRefs` 对 `UnknownIdent` 采集 `ThisVar`，使方法内匿名/命名闭包也捕获 `this` cell；lowerer 在未知标识符读取与未知函数调用两处都带入 `l.thisVar`
- **CBE**：`UnknownIdent` 代码生成改用 `rt_this_unknown_hint(rt_cell_get(thisVar), name)`；C 运行时新增该 helper，按 `RT_INSTANCE` 的实际 `inst->cls` 检查实例字段（`rt_field_find`）与类自身方法表，命中字段/方法时分别报 `identifier not found: X（类 C 的字段，这里要写 this.X）` / `identifier not found: X（类 C 的方法，这里要写 this.X()）`（可被 `try/catch` 捕获）；非实例、无 `this`、非成员/父类未复制字段与父类方法仍报通用 `identifier not found`
- **AOT**：新增 `aotUnknownIdent(env, name)`（沿 env 链找最近 `this` 绑定，按 `*aotInstance` 的 `fields` 与 `class.methods` 给出相同提示），`aotEnvReadDual`/`aotEnvOverCall` 失败路径改走它；方法代码生成中把 `this`/`super` 写入方法 env（对齐解释器方法环境），使方法内闭包也能沿 env 链找到 `this`
- **示例/测试**：新增 `examples/cbe/this_hint.chpp`（A 实例字段/方法/闭包提示、B 继承实例通用错误、D 同名隐式局部、C 动态字段、方法外通用错误）、`TestCBackendThisMemberHintExample`、`TestAOTParityThisMemberHint`、`ir/ir_test.go` 的 `TestLowerUnknownIdentThisHint`（`UnknownIdent.ThisVar`、闭包捕获传播、未知函数调用携带 this）
- **文档**：`docs/BACKEND.md`（当前子集标、标识符解析行、已知限制、说明、测试清单）、`docs/AOT_PARITY.md`（新增三端对齐行与补充）、`cbe.go` 帮助

### 未发布 —— 语句位置 `match` 分支逃逸控制流（CBE）

- **IR**：新增语句节点 `MatchStmt`（`Value`/`Cases`/`Default`/`LineNo`）；`ir/captures.go` 的 `walkStmtRefs` 增加 MatchStmt 遍历，闭包捕获分支中的变量引用
- **lowerer**：`ExpressionStatement` 的 `match` 改走新 `lowerMatchStmt`（不再作为表达式降低），抽出 `lowerMatchParts` 统一先降低 value 与全部 case conditions 再降低分支体；语句 match 不设置 `matchDepth`/`matchLoopBases`，分支内 `return`/`break`/`continue` 按普通语句规则允许；表达式位置 match 仍在 `lowerMatch` 中拒绝逃逸（解释器返回 ReturnValue/Break/Continue 值对象）
- **C 后端**：新增 `emitMatchStmt`，以内联 if/else-if 链生成语句 match（value 只求值一次，起始 `_res = nil`，每分支体开始清 `_res`，无匹配保持 nil）；分支内控制流复用现有 C 语句 `return`/`break`/`continue` 与 try/finally flow 实现，支持普通 return、隐式返回、while/for 的 break/continue、嵌套 match、try/finally 穿透
- **示例/测试**：新增 `examples/match_stmt_escape_demo.chpp`、`TestCBackendMatchStmtEscapeExample`、`TestAOTParityMatchStmtEscape`、`ir/ir_test.go` 的 `TestLowerMatchStatementEscapes`；既有表达式位置 match return/break/continue 拒绝用例保持不变
- **文档**：`docs/BACKEND.md`（支持表 match 行、不支持清单、已知限制、测试清单与说明）、`docs/AOT_PARITY.md` 补充、`README.md` 模式匹配行、`cbe.go` 帮助

### 未发布 —— 语句级自增/自减糖 `x++` / `x--`

- **语法糖（共享解析器）**：`parser.parseExpressionStatement` 在语句表达式后识别 `++`/`--`，目标为变量、数组下标或非 `super` 属性时，合成 `AssignExpression`（`+= 1` / `-= 1`，Token 行号取运算符行），复用解释器/AOT/CBE 既有复合赋值实现；支持分号可选、循环/方法/字段/字典/float 与字符串 `+=` 既有语义
- **明确拒绝（解析期带行号）**：字面量/调用/运算结果上的 `++`/`--`、`super.x++`、前缀 `++x`/`--x`、表达式位置 `let y = x++`、`print(x++)`；三端共享解析错误，不静默降级
- **示例/测试**：新增 `examples/incdec_demo.chpp`、`TestCBackendIncDecExample`、`TestAOTParityIncDec`、`parser` 的 `TestParseIncDecStatementSugar`/`TestParseIncDecRejectsInvalidForms`、解释器 `interpreter/incdec_test.go` 的 `TestIncDecStatementSugar`/`TestIncDecSugarPropagatesTargetError`
- **文档**：`docs/BACKEND.md`（赋值行、不支持清单改为前缀/表达式位置、测试清单）、`docs/AOT_PARITY.md` 补充、`README.md` 语法糖行、`cbe.go` 帮助

### 未发布 —— 三端补齐复合赋值 `%=`

- **词法/解析**：新增 `token.MOD_ASSIGN`（`%=`），lexer 先判 `%=` 再回落 `%`（`%` 取模不变）；parser 给 `%=` 赋 ASSIGN 优先级并注册 `parseAssignExpression`，生成 `AssignExpression`（token.Literal `%=`）
- **解释器/AOT/CBE 三端**：解释器 `compoundOperator` 支持 `%=` → `%`；AOT `aotCompoundHelper` 支持 `%=` → `aotMod`；CBE lowerer 原有 `%=` → `%` 路径现在可被解析器实际产生，`ir`/`rt_mod` 已具备取模运算
- **覆盖语义**：变量、数组下标、字典下标、实例字段的 `%=`；RHS 先求值再读旧值；整数/float 取模（解释器既有 float 取模为 `float64(int64(l) % int64(r))`，与 AOT/CBE 对齐）；负整数；除零报 `modulo by zero`（可 catch，原变量不变）；`%=` 结果类型/值三端一致
- **示例/测试**：新增 `examples/compound_mod_demo.chpp`、`TestCBackendCompoundModExample`、`TestAOTParityCompoundMod`、`lexer` 的 `TestLexerModuloAssign`、`parser` 的 `TestParseModuloAssign`、解释器 `TestCompoundModuloAssignment`/`TestCompoundModuloAssignmentByZero`
- **文档**：`docs/BACKEND.md`（支持表赋值行、不再列为不支持、说明与测试清单）、`docs/AOT_PARITY.md` 下标复合赋值行/补充、`README.md` 语法糖行、`cbe.go` 帮助

### 未发布 —— 隐式创建变量 + 未声明标识符的运行时错误（CBE）

- **未声明直接赋值隐式创建变量**：在当前词法/运行时环境创建变量（顶层、函数/闭包/方法、if/while 共享环境、for 每轮独立、catch 独立）；lowerer 预扫描同环境赋值目标，作用域入口建未定义 cell（`Var.Implicit` + `RtCell.defined`、`rt_cell_new_undefined`）；首次赋值前读取/复合赋值报运行时可 catch 的 `identifier not found: X`（`rt_cell_get_checked`）；首次赋值不记历史、后续赋值记历史与 rollback；显式 `let`/`const` 复用同一 cell 并置 defined；完全未声明的标识符读取与函数调用也改为运行时 `identifier not found`（`UnknownIdent`，调用先报 callee 错误再求值实参）
- **mark/restore/transaction 的 defined 语义**：`rt_mark_new` 增加 defined 标志数组，快照只收录标记时已定义的变量（尚未赋值的隐式变量不进入 restore 计数，diff 不把它当成已存在；后续赋值后按新变量列出）；transaction 记录每个可见 cell 入口的 defined 状态，入口未定义的隐式变量回滚时不覆盖，保留事务内首次赋值（对齐解释器）；正常变量语义不变
- **限制（编译期带行号拒绝）**：隐式给内置/特殊全局名赋值（如 `print = 5`）或给顶层函数名赋值不支持，明确报错；显式 `let` 同名遮蔽仍允许。闭包内给未声明名字赋值时，如果外层同名字变量在闭包之后才声明，CBE 静态按闭包本地处理（与既有局部前向引用限制一致）；`thisMemberHint` 专属提示未实现
- **示例/测试**：新增 `examples/cbe/implicit_vars.chpp`、`TestCBackendImplicitVarsExample`、`TestAOTParityImplicitVarsCBEExample`、`TestCBackendAOTImplicitVarDemo`（既有 `examples/aot_implicit_var_demo.chpp` 在 CBE 下输出一致）、`TestCBackendRejectsImplicitShadowing`、`ir` 的 `TestLowerImplicitVariables`；`ir` 原「隐式变量拒绝」样例改为内置/函数名隐式遮蔽拒绝
- **文档**：`docs/BACKEND.md`（当前状态/支持表赋值与标识符解析行/不支持清单/已知限制/说明/测试清单）、`docs/AOT_PARITY.md` 隐式变量行与补充、`cbe.go` 帮助

### 未发布 —— 表达式位置 class/interface（CBE）+ AOT 扫描修复

- **CBE 支持表达式位置 class/interface**：`let c = class Inner {...}`、`return interface I {...}`、实参等表达式位置求值时复用类/接口声明 lowering 生成 `Assign{Define:true}`（`rt_cell_redefine`：覆盖绑定、清类型约束与历史、保留 const 粘性），属性/接口先于新名字绑定求值，返回类/接口对象；支持方法、泛型、`implements`、`new` 与 `type`/`str`
- **AOT 扫描修复**：`scanNamedFuncLits` 增加 `ClassLiteral`/`InterfaceLiteral` 分支，登记表达式位置名字并扫描父类与属性表达式，修复 `let cls = class Inner {...}` 报 `AOT 内部错误：未登记的类名 Inner`；`emitClassLiteral`/`emitInterfaceLiteral` 原已支持表达式路径
- **示例/测试**：新增 `examples/cbe/expr_class.chpp`、`TestCBackendExprClassExample`、`TestAOTParityExprClassCBEExample`；覆盖函数内 `let cls = class Inner` 与 `new cls()`、返回类、接口表达式 + `implements`、别名重声明类（`class Base` 表达式覆盖绑定保留旧类引用 `prev.old == Base` 为 false）、函数内返回接口；解释器/AOT/CBE 三端 stdout 逐字节一致
- **修正记录**：`struct Pair<T, U>` 多类型参数解析正常（测试误把声明写成 `struct Pair<T>` 却传两个实参）；`examples/cbe/struct.chpp` 已升级为 `struct Pair<T, U>` + `new Pair<int, string>()`，三端一致；同步更正 `docs/BACKEND.md`
- **文档**：`docs/BACKEND.md`（顶部、新增表达式位置 class/interface 支持行、已知限制条目、说明）、`docs/AOT.md` 类/接口行、`docs/AOT_PARITY.md` 补充、`cbe.go` 帮助

### 未发布 —— struct 支持（CBE）

- **CBE 支持 `struct`**：移除 `ir/lower.go` 中 `ClassLiteral.IsStruct` 的编译期拒绝，复用 class 的 lowering/codegen 路径；解析器已把 C 风格字段按类型生成零值属性（`int` 0、`string` `""`、`bool` `false`、`float` 0.0，其他类型退回整数 0），支持字段读写、方法、`new`/直接调用构造、`type`/`str`、泛型 struct 特化（如 `Pair<int>`）以及同作用域 struct 重声明（重声明机制）
- **示例/测试**：新增 `examples/cbe/struct.chpp`、`TestCBackendStructExample`、`TestAOTParityStructCBEExample`；覆盖 `Point` 五类型零值字段与赋值、`Vec` 方法 `len2`、`Vec()` 调用构造、泛型 `Pair<int>` 与字段赋值、结构体重声明；解释器/AOT/CBE 三端 stdout 逐字节一致
- **泛型参数**：多类型参数 `struct Pair<T, U>` 由解析器完整登记（更正：曾误记为只登记首个，实为测试把声明误写成 `struct Pair<T>`，却传了两个类型参数）
- **文档**：`docs/BACKEND.md`（顶部、struct 说明与已知限制、移除已不支持的 struct/类重定义条目）、`docs/AOT_PARITY.md` 补充、`cbe.go` 帮助

### 未发布 —— 同一作用域重复声明（CBE）

- **CBE 不再拒绝同作用域重声明**：类、接口、局部命名函数、`let`/`const`/`make` 在同一词法作用域重复声明时复用同一变量绑定；旧闭包与旧实例保留原语义（`let g = f` 在 `fn f` 重声明后仍返回旧结果、旧实例仍按旧类字段 Inspect、新实例使用新类）
- **声明点元数据**：`ir.LetStmt` 增加 `DeclConst`/`DeclTraveller`/`DeclInputType`/`DeclInferInput`，C 代码生成不再读取共享 `Var` 的最新标志，避免早期声明被后续重声明改变语义；`StreamInputExpr` 在 lowering 时捕获 `ConstVar`
- **历史与 const 语义**：局部命名函数重声明走 `rt_cell_redefine`（覆盖值、清类型约束与历史）；类/接口/`let` 重声明走 `rt_cell_set`/`declare`（清历史、类型约束按新声明）；`const` 标记粘性保留（`const c = 1; let c = 2; c = 3` 仍报 `cannot reassign to constant: c`）；重声明后的类型推断/类型检查、`q` 从数字重声明为字符串后赋整数报 `type mismatch: declared string, got INTEGER` 等均对齐解释器
- **示例/测试**：新增 `examples/cbe/redeclare.chpp`、`TestCBackendRedeclareExample`、`TestAOTParityRedeclareCBEExample`；覆盖顶层/局部类重声明与旧实例、接口重声明、重复局部命名函数（旧函数值保留）、变量与函数互相重声明、`let` 重声明、`const` 粘性、局部类与顶层常量；解释器/AOT/CBE 三端 stdout 逐字节一致
- **文档**：`docs/BACKEND.md`（顶部、已知限制类/接口/局部命名函数条目、说明）、`docs/AOT_PARITY.md` 完成说明、`cbe.go` 帮助

### 未发布 —— AOT 对齐 traveller 特殊方法实参求值顺序

- **AOT 修复**：`*ast.MethodCallExpression` 的 traveller/普通变量特殊方法不再提前生成全部实参表达式；`rollback` 有参时传占位 nil（不求值用户实参）由运行时先报 `rollback takes no arguments`；`at` 参数个数≠1 时传占位 nil（先报 `at() 需要一个索引`），仅恰好 1 个参数时求值该实参；traveller 的 `history/changes/step/reset` 忽略且不求值实参；普通变量 `x.rollback(note())` 同样先报 `rollback takes no arguments`；其余方法调用与 `super.method(...)` 保持原求值顺序
- **三端对齐**：解释器、AOT、CBE 对 `examples/cbe/traveller_arg_order.chpp` 输出逐字节一致；示例补充普通变量 `x.rollback(note())`、traveller `len(hp.changes(note()))` 与 `reset(note())` 场景（避免打印哈希键顺序依赖 AOT Go `map` 随机遍历）
- **测试**：新增 `TestAOTParityTravellerArgOrderCBEExample`；既有 `TestCBackendTravellerArgOrderExample` 继续通过
- **文档**：`docs/AOT_PARITY.md` traveller 行（删除 AOT 已知求值顺序差异与过时的 CBE 未支持说明）、`docs/BACKEND.md` 条目、CHANGELOG

### 未发布 —— Windows 时间内置亚秒精度与真实挂起（CBE）

- **`now()`/`elapsed()` 亚秒精度**：C 运行时在 Windows 改用 `GetSystemTimeAsFileTime` 读取 100ns 文件时间并换算 Unix 纪元秒（`- 11644473600`），不再用 `time(NULL)` 整秒；Linux/macOS 保持 `clock_gettime`
- **`sleep()` 真实挂起**：Windows 用 `Sleep(整毫秒)` 挂起并用 `QueryPerformanceCounter/Frequency` 仅忙等不足 1ms 的余数，去掉原来的 `clock()` 全程忙等；POSIX 保持 `nanosleep`；负数与非数字错误文案不变
- **Win32 声明**：不引入 `<windows.h>`（其 `RT_*` 资源宏会与 `RtTag` 枚举名冲突），改为运行时最小原型声明（`RT_WINAPI` 在 x86 为 `__stdcall`、x64 为空）；`GetSystemTimeAsFileTime`/`QPC`/`Sleep` 由系统库直接解析
- **示例/测试**：`examples/cbe/time_win.chpp`、`TestCBackendTimeWinExample`、`TestAOTParityTimeWinCBEExample`；验证 `now()` 小数部分、`sleep(0.05)` 后 `elapsed >= 0.03` 且 `< 5`、错误文案，解释器/AOT/CBE 三端 stdout 逐字节一致
- **文档**：`docs/BACKEND.md`（已知限制、测试清单）、`docs/AOT_PARITY.md` 时间内置行、`cbe.go` 帮助

### 未发布 —— const 只读改为运行时错误（CBE）

- **CBE const 只读对齐解释器/AOT**：`RtCell` 增加 `is_const`/`const_name`，新增 `rt_cell_mark_const(cell, name)`；`LetStmt` 初始化常量后标记；`rt_cell_assign` 在任何类型转换/类型检查与写历史之前检查并抛出可被 `try/catch` 捕获的 `cannot reassign to constant: X`（顶层、局部、函数/闭包内 const、复合赋值与跨作用域赋值统一生效）
- **移除 compile-time 拒绝**：lowerer 不再在 `AssignExpression` 对 const 变量提前报错；`import` 覆盖已有 const 绑定时走 `rt_cell_redefine`（直接写值、清 vtype、保留 `is_const`，后续赋值仍报只读），对齐解释器 import 直接写 env store 且 const 标记保留的行为
- **综合示例打通**：既有 `examples/aot_time_travel_demo.chpp` 现在可由 `chpp cbe` 编译并在解释器/AOT/CBE 三端逐字节一致运行（rollback/traveller/mark-restore-diff/withSnapshot/Timeline/const 只读）
- **示例/测试**：新增 `examples/cbe/const_assign.chpp`、`TestCBackendConstAssignExample`、`TestAOTParityConstAssignCBEExample`、`TestCBackendTimeTravelDemoExample`、`TestAOTParityTimeTravelCBEExample`；覆盖顶层/局部 const、复合赋值、跨函数赋值、类型不匹配优先报只读、mark 快照不含 const、import 覆盖 const 后仍只读
- **文档**：`docs/BACKEND.md` （赋值行/已知限制/测试清单，删除已过时的编译期拒绝条目与 traveller 段里 mark/restore/diff 未接入的旧句）、`docs/AOT_PARITY.md`、`cbe.go` 帮助 同步

### 未发布 —— mark/restore/diff 环境时间点（CBE + AOT 求值顺序修正）

- **CBE 环境时间点**：typed IR 新增 `MarkCreateExpr`/`RestoreExpr`/`DiffExpr`；lowerer 在变量/函数/内置查找之前无条件拦截 `mark`/`restore`/`diff`（对齐解释器 `evalCallExpression`），收集当前运行时环境非 const 变量（`Var` ID/名称/cell）与顶层函数名，并排除正在初始化其初值的声明变量（解释器先求值 RHS 再 env.Set；`let m = mark()` 快照不含 m）
- **运行时**：新增 `RT_MARK=15` 与 `RtMark`/`RtMarkEntry`；`type` 为 `MARK`、str/打印 `<mark NAME>`、按对象身份相等；`rt_mark_new` 保存变量值与顶层函数绑定；`rt_mark_restore` 只写回匹配 Var ID 的 cell（`rt_cell_restore` 不改历史栈）并返回恢复计数（含顶层函数绑定数）；`rt_mark_diff` 按 Type + `rt_repr_string` 文本比较旧值/当前值并列出新增变量与 mark 后新声明的顶层函数
- **求值顺序/错误文案**：`restore`/`diff` 参数个数≠1 时先报 `restore 需要一个时间点参数` / `diff 需要一个时间点参数` 且不求值实参；参数非 MARK 报 `restore 的参数要是 mark() 返回的时间点` / `diff 的参数要是 mark() 返回的时间点`；`mark` 只求值第一个实参并以其 Inspect 为名称、多余实参不求值；无参默认名 CBE 使用 `t<序号>`（解释器/AOT 为随机纳秒时间名，不承诺默认文本一致）
- **限制**：mark/restore/diff 只更新/比较同一 CBE 运行时环境中匹配 Var ID 的 cell（跨函数/外层环境不新建绑定）；快照不含 const 变量（restore 本来跳过 const；mark 后新声明 const 不出现在 CBE diff）；diff 顺序为 CBE 声明顺序，解释器 Go map 顺序不确定（调用方通常先 `sort(diff(m))`）
- **AOT 修正**：`emitCall` 在通用实参求值前提前处理 `mark`/`restore`/`diff`：mark 只求值首个实参并忽略多余实参，restore/diff 个数错误时不求值实参（修正新覆盖的副作用差异）
- **示例/测试**：新增 `examples/cbe/mark_restore_diff.chpp`、`TestCBackendMarkRestoreDiffExample`、`TestAOTParityMarkRestoreDiffCBEExample`；覆盖顶层函数快照计数/恢复、mark 后新增变量与函数、MARK 类型与身份相等、非字符串名称、函数参数与闭包局部环境、恢复不改赋值历史、参数求值顺序
- **文档**：`docs/BACKEND.md` 支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md`、`cbe.go` 帮助 同步

### 未发布 —— withSnapshot 与 Timeline 值快照（CBE）

- **CBE 新增特殊形式**：typed IR 增加 `WithSnapshotExpr`/`TimelineExpr`，lowerer 按解释器语义在变量/函数/内置查找之前拦截 `withSnapshot(...)` 与 `Timeline(...)`，并把实参保留给后端以对齐参数个数错误的「不先求值实参」行为
- **`withSnapshot(targets, callback)`**：`withSnapshot expects 2 arguments (targets, callback), got N`（错误前不求值实参）、`withSnapshot first argument must be an array of targets, got T`、`withSnapshot target must be array or hash, got T`；先对 targets 逐项快照（数组记录长度、字典复制全部键值对），再求值并以零参数调用 callback，保留返回值；回调执行抛错/运行时错误时恢复全部 targets 并按原消息/行号重抛；回调表达式本身求值抛错时不恢复（对齐解释器）；数组恢复只在快照长度 <= 当前长度时截断，不恢复元素修改、不重新增长被删除元素；字典恢复替换全部键值对
- **`Timeline(target)`**：新运行时标签 `RT_TIMELINE`（`TIMELINE` / `<timeline>` / 按对象身份相等）；`Timeline expects 1 argument (target), got N`（错误前不求值实参）、`Timeline target must be array or hash, got T`；`commit()` 保存当前数组长度/字典键值对快照并返回 nil（`timeline target is no longer array or hash`），`undo()` 弹出最近快照原地恢复并返回 target（空栈 `timeline undo: no committed state to restore`）；带参方法报 `METHOD takes no arguments`，未知方法 `unknown timeline method: X`；数组快照恢复同样只截断不增长，字典全量恢复
- **AOT 修正**：`aotValuesEqual` 与 `aotObjectsEqual` 补充 `*aotTimeline`/`*aotMark` 身份比较，`tl == tl` 由 false 修正为 true（与解释器一致），两个不同 `Timeline` 不等
- **示例/测试**：新增 `examples/cbe/time_snapshot.chpp`、`TestCBackendWithSnapshotTimelineExample`、`TestAOTParityWithSnapshotTimelineCBEExample`；覆盖数组/字典快照恢复、回调抛错、回调表达式抛错、参数错误文案、Timeline 类型/身份、数组与字典 commit/undo/错误文案
- **文档**：`docs/BACKEND.md` 支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md`、`cbe.go` 帮助 同步

### 未发布 —— 变量历史 rollback 与 traveller API（CBE）

- **CBE 变量历史**：每个变量 cell 成功赋值时记录旧值（上限 100 步，超过丢弃最旧记录；声明/`make`/表达式位置命名函数重定义清空历史；类型转换/检查失败不记录），普通变量 `x.rollback()` 生效；新增 `let`/`make traveller` 声明（沿用已有类型标注支持），提供 `.current`/`.value`/`.history`/`.changes`/`.step` 属性和 `history()`/`at(n)`/`changes()`/`step()`/`reset()` 方法；错误文案、traveller 字典属性/方法代理、闭包共享 cell 历史、100 步上限截断均对齐解释器
- **特殊方法实参求值顺序**：`rollback(...)` 有参、`at` 参数个数错误时不求值实参；`history/changes/step/reset` 忽略且不求值实参；`at` 仅在恰好一个参数时求值该实参（对齐解释器）
- **AOT 修正**：traveller `.changes()` 方法改为返回 `{from, to}` 哈希数组（与解释器一致）；`.changes` 属性仍返回 `[old, new]` 二维数组。新增 `aotTravChangesHashArr`
- **运行时**：`rt_cell_assign` 在成功赋值后压入旧值（按需分配，最多 100 条）；`rt_cell_set/declare/declare_infer/redefine` 清空历史；transaction 快照恢复改用 `rt_cell_restore` 不触碰历史；新增 `rt_cell_mark_trav`、`rt_cell_rollback`、`rt_cell_trav_current/history/at/changes/changes_prop/step/reset`
- **示例/测试**：新增 `examples/cbe/traveller.chpp`、`examples/cbe/traveller_arg_order.chpp`、`TestCBackendTravellerHistoryExample`、`TestCBackendTravellerArgOrderExample`、`TestAOTParityTravellerCBEExample`；`TestCBackendRejectsUnsupported` 的拒绝样例改用仍不支持的 `let big int x = 2`
- **文档**：`docs/BACKEND.md` （支持表/不支持清单/已知限制/测试清单）、`docs/AOT_PARITY.md` 时间旅行行、`cbe.go` 帮助 同步

`examples/cbe/traveller.chpp` 解释器、AOT、CBE 三端 stdout 逐字节一致。

### 未发布 —— 类运算符重载（CBE）

- **CBE 类运算符重载**：支持类方法 `operator+ - * / % < <= > >=`；二元运算在原生类型分支未命中后，若左操作数为实例且
  类继承链上有对应方法，则以 `this=左操作数`、首参=右操作数直接调用（保留子类覆盖、继承方法、`super` 语义）；
  复合赋值 `v += x` / `v *= x` 同样触发重载；`==`/`!=` 走原生相等，`&&`/`||` 走原生逻辑，不触发重载
- **运行时**：新增 `rt_try_operator`；`rt_add` / `rt_sub` / `rt_mul` / `rt_div` / `rt_mod` 与比较宏在最终类型错误前尝试重载；
  运算符方法以原始右操作数直接调用闭包体，不做参数强制转换与返回类型检查（对齐解释器 `tryOperatorOverload`）
- **测试/示例**：新增 `examples/cbe/operator_overload.chpp`、`TestCBackendOperatorOverloadExample`、
  `TestAOTParityOperatorOverloadCBEExample`；覆盖四则/比较/继承覆盖/复合赋值/`str()`、无方法与左操作数非实例错误、
  返回类型不检查、类型标注运算符参数原始值传入；既有 AOT 运算符重载测试保持通过
- **文档**：`docs/BACKEND.md` 支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md`、`CHANGELOG.md`

`examples/cbe/operator_overload.chpp` 解释器、AOT、CBE 三端 stdout 逐字节一致。

### 未发布 —— 表达式位置命名函数（CBE）

- **CBE 表达式位置命名函数**：支持 `let f = fn g(...) {...}` 以及命名函数表达式出现在参数、返回值、调用、print 值等位置；
  求值时在当前环境定义/覆盖函数名绑定并返回函数值，支持自递归、后续按名引用、局部遮蔽外层、函数/闭包内定义、
  类型标注与共享外层变量；覆盖已有绑定时清除其类型约束（新增 `rt_cell_redefine`，对齐解释器 `Environment.Define`）
- **IR**：`Assign` 增加 `Define` 标志；lowerer 新增 `lowerNamedFuncExpr`，复用当前作用域已有绑定
  （覆盖 `let m = fn m()` 自绑定）或新建当前作用域变量（遮蔽外层）；不再拒绝命名函数表达式
- **测试/示例**：新增 `examples/cbe/named_func_expr.chpp`、`TestCBackendNamedFuncExprExample`、
  `TestCBackendAOTNamedFuncExprExample`（复用 AOT 既有命名函数表达式示例验证三端一致）、`TestLowerNamedFuncExpr`；
  `TestCBackendRejectsUnsupported` 改用 traveller 声明作为拒绝样例，`TestLowerRejectsUnsupportedWithLine` 移除命名函数表达式用例
- **文档**：`docs/BACKEND.md` 支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md`、`CHANGELOG.md`

新增示例解释器、AOT、CBE 三端输出逐字节一致。

### 未发布 —— 切片赋值与赋值目标下标语义

- **切片赋值**：CBE 允许 `a[low:upper] = v` 与 `a[low:upper] += v` 等；按解释器 `evalAssignTarget` 语义取 `low`
  作普通下标，`upper` 忽略且不求值；`a[:]` 等价 nil 下标并报 `array index must be integer`；哈希/数组下标与复合赋值对齐
  `TestCBackend*`（新增 `examples/cbe/slice_assign.chpp`、`TestCBackendSliceAssignExample`）；
  IR 新增 `TestLowerSliceAssignment`；`TestCBackendRejectsUnsupported` 改用命名函数表达式作为拒绝样例
- **赋值目标错误文案对齐（CBE + AOT）**：新增 `rt_index_get_assign` / `aotIndexGetAssign` 供下标复合赋值读取旧值：
  数组非整数 `array index must be integer`（无 got 后缀）、负下标/越界 `index out of bounds`、哈希键错误
  `unusable as hash key`（无类型后缀）、字符串/非数组 `index assignment not supported on T`；`rt_index_set` /
  `aotIndexSet` 的哈希键错误同步对齐；CBE 普通下标赋值读取 `rt_index_get_assign`，AOT 用 `aotIndexGetAssign`
- **测试/文档**：新增 `examples/cbe/slice_assign.chpp`、`TestAOTParitySliceAssignSemantics`、`TestCBackendSliceAssignExample`、
  `TestLowerSliceAssignment`；更新 `docs/BACKEND.md`、`docs/AOT_PARITY.md`

`GOOS=js GOARCH=wasm go build` 全绿；修正前 AOT 切片复合赋值 `a[:] +=` 的 `got NIL` 文案差异。

### 未发布 —— chmm 包管理器、--target、chm.json 包格式、默认英文与在线文档

- **chmm 包管理器**（`cmd/chmm`）：pip 风格的 `--install/--remove/--update/--list/--search/--info/--version/--help`；
  支持仓库名（默认 `polear234/chronospp-packages`，回退旧仓库）、本地 `.chm`、URL；依赖按 `requires` 安装并检测循环依赖；
  记录安装来源/版本到 `~/.chronos/packages/.chmm-registry.json`；支持 `CHMM_REPO`、`CHMM_GITHUB_API`、`CHMM_PACKAGES_DIR`；
  `CHMM_PACKAGES_DIR` 同时被 `chpp`、解释器、AOT 与 IR/CBE 的包解析采用（安装到自定义目录后三端仍可 import）；
  `cmd/chmm` 测试覆盖安装、更新、依赖、旧格式兼容、包校验与版本约束
- **chm.json 包格式**：`.chm` 根目录必须包含 `chm.json`（`name` 包 id、`import` 模块与安装目录名、`version`、`main`、`requires`）；
  解释器、AOT 与自研 CBE 的模块解析先读 `chm.json`、再回退旧 `manifest.json`；`chpp pack` 产出并校验 `chm.json`；
  安装时拒绝无效清单、缺少入口、重复路径、符号链接与越界路径；新增 `package_format_test.go` 覆盖打包/安装/导入
- **`--target` 目标选择**：`chpp build`/`chpp aot`/`chpp cbe` 均支持 `--target <os> [arch]`（也支持 `os/arch`、`os-arch` 写法）；
  AOT 经 `GOOS/GOARCH` 交叉编译（linux/windows/darwin/android × amd64/arm64/386，386 仅 linux/windows）；
  CBE 仅支持当前宿主机目标，跨目标明确报错并提示改用 `chpp aot`；目标解析/校验辅助函数移动到 `target.go`，修复 wasm 构建
- **默认英文界面**：`chpp` 与 `chmm` 默认英文，仅 `CHPP_LANG`/`CHPP_LANGUAGE=zh` 时使用中文 `chpp` 界面；CLI 帮助中的 CBE 说明改为
  “编译为原生可执行文件（Windows 内置编译器；不需要 Go 工具链）”，不提及 C 后端；CBE 帮助、lowerer 拒绝信息与编译器错误改为英文；
  成功文案统一为 `Compilation complete`
- **在线文档与可发现性**：发布静态文档站 <https://polear234.github.io/doc/>（快速开始、包管理、AOT、原生编译器、CLI、更新日志，
  带客户端搜索）；根落地页、README、下载页加入文档入口；补充 robots.txt、sitemap.xml、canonical/meta/JSON-LD 并提交 IndexNow；
  GitHub 仓库描述/主题/主页与 profile README 更新
- **发布流程**：release workflow 同时构建 `chmm`、把 `chmm.exe` 放入 Windows 便携包、生成资产列表与下载说明；
  Release notes 自动附上 `CHANGELOG.md` 的“未发布”章节（CI 构建 16+ 资产）
- **官方包修复**：`chronospp-packages` 的 `string` 包升级 1.0.1，把 `_joinWith` 提前到 `title` 之前，使解释器、AOT 与 CBE 均可导入；
  实测三端输出一致（`Chronos Hello World 007`）
- **验证**：`go build -o chpp.exe .`、`go build -o chmm.exe ./cmd/chmm`、`go vet ./...`、`go test ./...` 全绿；
  `GOOS=js GOARCH=wasm go build` 通过；本机实测 `chmm --install string`、`chpp run`、`chpp aot`、`chpp cbe` 三端一致

### 未发布 —— 函数/方法 else 分支

- IR：`Function` 与 `FunctionLit` 新增 `Alternative []Stmt`；lowerer 不再拒绝函数/方法/init 的 else 分支；
  顶层函数 else 在函数体 lowering 后以同一 scope/env 降级（可访问体内声明的局部变量）；匿名/局部命名函数/方法/init
  同理；`collectLitCaptures` 遍历 Alternative，闭包 else 可捕获外层变量
- C 后端：`emitFunctionBody` 为带 else 的函数生成统一控制流：函数体在本地 RtTryFrame 下执行，body 返回/错误都
  先运行 else（else 自身在独立 try 帧中，错误被吞掉；return/break/continue 被忽略），再返回 body 保存的结果或
  重抛原错误（保留原消息/行号）；`tryCtx` 新增 `noBreak`：函数/else 边界只拦截 return，`break`/`continue`
  仍作用于体内/else 内循环；`emitFlowDisposition` 对 noBreak 边界传播 return、对 break/continue 直接发原始跳转；
  顶层函数、闭包、局部命名函数、方法、init 全部走同一实现
- 语义对齐解释器 `defer Eval(fn.Alternative)`：正常结束/提前 return/函数体抛错都运行 else；else 与函数共享环境
  （可读/改参数、局部变量、this）；else 的返回值、控制流与错误均忽略；函数返回值保持函数体结果；无 else 的函数
  代码路径不变
- 示例/测试：新增 `examples/cbe/function_else.chpp`、`TestCBackendFunctionElseExample`、`TestLowerFunctionElse`；
  覆盖提前/正常 return、体内局部变量读取、else 修改外层变量、else return/throw 忽略、函数体抛错后 else 运行再重抛、
  方法/init/闭包/局部命名函数 else、闭包捕获 else 引用、体内/else 内循环 break/continue、try/finally 中 return
  与 else 的组合；解释器与 CBE 输出逐字节一致
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— range(...) 函数值与 Range 对象

- C 运行时：`RtTag` 新增 `RT_RANGE`（值 13），`RtValue` 增加 `RtRange *rng`，新增 `RtRange{start,end,step}`；
  新增 `rt_range_count_value`/`rt_range_value_at`/`rt_range_new` 与 `rt_brange`（1-3 个整数参数、step 非 0，
  错误文案对齐解释器：`range expects 1-3 arguments, got N`、`range arguments must be integers, got T`、
  `range step cannot be zero`）
- C 运行时：`rt_typename` 返回 RANGE；`rt_repr_string` 展开为 `[a, b, ...]`（>1000 元素为 `<range: N items>`）；
  `rt_fprint_val`/`rt_blen`/`rt_iter_len`/`rt_iter_at`/`rt_values_equal` 支持 RT_RANGE；`for x in r`（r 为变量/返回值）
  走通用 ForEach 迭代 RANGE；`range(...)` 作为内置函数值与 `BuiltinRef` 可用
- IR/后端：cBuiltins 新增 `range`（1-3 参数）；移除 `range 仅支持用于 for 循环` 的调用期拒绝；callExpr 分发
  `rt_brange`；`for i in range(...)` 仍保留 ForRange 快路径，但同名用户变量/函数遮蔽 `range` 时回退 ForEach（对齐解释器环境查找）
- C 运行时：不支持下标的类型错误文案改为 `index operator not supported: T`（对齐解释器）
- 示例/测试：新增 `examples/cbe/range_value.chpp`、`TestCBackendRangeValueExample`、`TestCBackendRangeShadowing`、
  `TestLowerRangeBuiltinAndForShadowing`；测试覆盖 Range 正/负步长、len/for/type/str/打印、>1000 显示、相等、
  错误文案、下标/方法错误、函数返回值 Range、range 内置函数值、直接 for-range；解释器与 CBE 输出逐字节一致
- 已知限制：Range 不支持下标/数组方法（与解释器一致）；`rt_repr_string` 对超大 Range 不展开（与解释器一致）
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— input / inputInt / inputFloat

- IR：cBuiltins 新增 `input`/`inputInt`/`inputFloat`（0+ 参数；返回 STRING/INTEGER/FLOAT；BuiltinRef/内置函数值自动覆盖）
- C 运行时：新增 `rt_binput`/`rt_binputInt`/`rt_binputFloat`（`(int argc, RtValue *argv)` 统一签名）；
  `rt_binput` 把第一个参数的 `rt_repr_string`（Inspect）写到 stdout 并 flush，再复用 `rt_stream_read_line` 读取一行
  （去 `\r\n`，EOF 返回 `""`）；`inputInt`/`inputFloat` 用 `rt_str_trim` 去空白后解析（`rt_parse_int64` / `strtod` 完整匹配），
  失败用 `rt_go_quote_alloc` 报 `inputInt: 无法解析整数 "..."` / `inputFloat: 无法解析浮点数 "..."`，可被 catch；
  多余参数忽略
- C 后端：callExpr 分发 3 个新内置；`rt_builtin_dispatch` 增加对应分支（`let f = input/inputInt/inputFloat` 可用）
- 测试辅助：`cbeCompareScriptInput` 在解释器 SetInput 回调中把非空提示写入输出缓冲，使测试内解释器行为与 CLI
  （提示先打印）一致；既有无提示输入测试不受影响
- 示例/测试：新增 `examples/cbe/input_builtins.chpp`、`TestCBackendInputBuiltinsExample`、`TestLowerInputBuiltins`；
  覆盖无提示/字符串提示/数字提示/多余参数、空行与 TrimSpace、解析失败 catch、EOF 空串与 EOF 解析错误；
  解释器 CLI 测试与 CBE 输出逐字节一致
- 已知限制：提示/输入按字节处理（非 UTF-8 字节行为可能与 Go 字符串不同）；`inputFloat` 对 NaN/Inf/十六进制等极端格式的
  接受范围按 C `strtod` 处理，与 Go `strconv.ParseFloat` 可能有边缘差异；`range(...)` 函数形式尚未实现
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 数学与时间内置函数

- IR：cBuiltins 新增 `floor`/`ceil`/`round`/`sqrt`/`pow`/`random`/`sleep`/`now`/`elapsed`（对应返回类型与 arity；
  内置函数值自动覆盖这些名字）
- C 运行时：新增 `rt_bfloor`/`rt_bceil`/`rt_bround`/`rt_bsqrt`/`rt_bpow`/`rt_brandom`/`rt_bsleep`/`rt_bnow`/`rt_belapsed`；
  `floor`/`ceil`/`round` 返回 INTEGER，`sqrt`/`pow` 返回 FLOAT，`random()`/`random(n)`/`random(a,b)` 返回 FLOAT/INTEGER/INTEGER，
  `sleep` 只接受 INT/FLOAT（字符串报 `sleep expects a number, got T`）、负数报错并单线程阻塞，`now` 忽略参数返回 Unix 秒 FLOAT，
  `elapsed` 返回 FLOAT；参数/类型/范围错误文案逐条对齐解释器；数字参数复用 `rt_to_float_value`（数字字符串可用）
- C 后端：callExpr 分发 9 个新内置；`rt_builtin_dispatch` 增加对应分支（`let f = sqrt/pow/random/sleep/now/...` 内置函数值可用）
- 示例/测试：新增 `examples/cbe/math_time.chpp`、`TestCBackendMathTimeExample`、`TestLowerMathTimeBuiltins`；
  测试覆盖全部正常返回值/类型/范围、错误文案、内置函数值形式；输出中只打印随机/时间相关的类型与范围判断，
  解释器与 CBE 输出逐字节一致
- 已知限制：`now()` 在 Windows 为整秒精度（Linux/macOS 亚秒）；`sleep` 在 Windows 用 `clock()` 忙等；
  `random` 用 C rand + 时间种子，序列与解释器 Go math/rand 不同（仅保证类型/范围/错误语义）
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 集合内置函数

- IR：cBuiltins 新增 `shift`/`unshift`/`keys`/`values`/`unique`/`flatten`/`zip`/`enumerate`/`sum`/`product`；
  内置函数值（BuiltinRef）自动覆盖这些名字；编译期 arity 沿用现有内置直接调用规则
- C 运行时：新增 `rt_bshift`/`rt_bunshift`/`rt_bkeys`/`rt_bvalues`/`rt_bunique`/`rt_bflatten`/`rt_bzip`/
  `rt_benumerate`/`rt_bsum`/`rt_bproduct`（统一 `(int argc, RtValue *argv)` 签名），参数个数/类型/元素错误文案
  逐条对齐解释器；`unique` 使用 `rt_match_values_equal` 严格相等（int 1 与 float 1.0 不同、数组/字典按身份）；
  `flatten` 只展平一层；`zip` 取最短长度；`enumerate` 第二参数仅整数生效；`sum`/`product` 全整数返回 INTEGER，
  出现 FLOAT 返回 FLOAT；`shift`/`unshift` 原地修改数组
- C 后端：callExpr 分发 10 个新内置（orderedVariadic 保持参数求值顺序）；`rt_builtin_dispatch` 同步分发，
  支持 `let f = keys/unique/zip/...` 等内置函数值调用
- 示例/测试：新增 `examples/cbe/collection_builtins.chpp`、`TestCBackendCollectionBuiltinsExample`、
  `TestLowerCollectionBuiltins`；测试覆盖全部正常语义、数组/字典类型、错误文案、内置函数值形式，解释器与 CBE
  输出逐字节一致（字典 keys/values 使用 sort 消除解释器 Go map 顺序不确定）
- 已知限制：keys/values 顺序 C 后端插入序、解释器 Go map 不确定；解释器其余内置（range 函数形式/sleep/now/
  elapsed/input/inputInt/inputFloat/floor/ceil/round/sqrt/pow/random）尚未实现
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 全局数组高阶函数与 sort（含解释器 bool 修复）

- IR：`lowerExpr` 调用点识别全局 `map`/`filter`/`forEach`/`reduce`/`find` 与 `sort`（无同名用户变量/函数时）；
  参数个数/类型在运行时检查并可被 catch；内置函数表中不加入这些名字（`let f = map` 仍按解释器报 identifier not found）
- C 运行时：新增 `rt_global_hof` 与 `rt_global_map/rt_global_filter/rt_global_foreach/rt_global_reduce/rt_global_find`
  包装；复用已有数组高阶方法实现与错误文案；`sort` 新增 `rt_sort_builtin`/`rt_sort_less`：
  返回新数组不改原数组、稳定插入排序、默认数字升序（数字字符串按 `rt_to_float_value`）否则 Inspect 字符串比较、
  比较器须返回数字、比较器只接受普通函数（拒绝内置/绑定方法），错误可捕获
- C 运行时：新增 `rt_to_float_value`（int/float/数值字符串，对齐解释器 `toFloat`）；`rt_bmin/rt_bmax` 改用该转换，
  因此 `min("3","1")` / `max(["3","1"])` 等与解释器一致
- C 后端：callExpr 新增全局 map/filter/forEach/reduce/find/sort 分发（`orderedVariadic` 保持参数求值顺序）
- 解释器修复：`bool()` 之前直接构造新的 `*object.Boolean`，与解释器 `isTruthy` 的哨兵指针比较不一致导致
  `if bool(0)` 为真、`filter(arr, bool)` 全部保留；现改为 `nativeBoolToBooleanObject` 返回规范 TRUE/FALSE，
  `zeroValueOfType("bool")` 返回 FALSE；CBE 与解释器真值行为一致
- 示例/测试：新增 `examples/cbe/global_hof.chpp`、`TestCBackendGlobalHOFExample`、`TestCBackendGlobalHOFShadowing`、
  `TestLowerGlobalHOFAndSort`；测试覆盖全局高阶函数、reduce 初值/空数组、sort 默认/比较器/稳定性/不改原数组/
  数字字符串/错误文案、用户同名遮蔽；解释器与 CBE 输出逐字节一致
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 内置函数值（min/max 数组参数）

- IR：新增 `BuiltinRef`（标识符解析到 cBuiltins 时生成）；`lowerExpr` 不再拒绝内置函数值，改为生成 BuiltinRef；
  用户变量/函数同名时仍按原优先级遮蔽内置
- C 运行时：新增 `rt_builtin_dispatch`、`rt_builtin_value`（按名字缓存单例 RtClosure，`is_builtin=1`，arity=-1）与
  `rt_builtin_arity`；调用时按名字分发到 rt_bprint/rt_bstr/rt_bint/rt_bfloat/rt_bbool/rt_btype/rt_blen/rt_babs/
  rt_bmin/rt_bmax/rt_bpush/rt_bpop/rt_bassert/rt_basserteq/rt_bassertthrows，参数个数/类型错误文案对齐解释器；
  `type` 为 BUILTIN、`str`/打印为 `builtin function`、同一内置名 `==` 为真（单例闭包）
- C 运行时：`rt_bmin`/`rt_bmax` 支持单个数组参数（空数组报 `min/max 不能用于空数组`，非数字元素报 `min/max 需要数字，收到 T`）
- C 后端：`BuiltinRef` 生成 `rt_builtin_value("name")`；内置函数值可作为普通函数值保存、传参、返回、数组元素、
  数组高阶方法回调（map/filter 等）与间接调用
- 示例/测试：新增 `examples/cbe/builtin_values.chpp`、`TestCBackendBuiltinValuesExample`、
  `TestLowerBuiltinFunctionValues`；测试覆盖全部内置函数值调用、type/str/身份相等、数组高阶方法回调、
  参数个数/类型错误、assertThrows/test.run 拒绝内置函数、min/max 数组与错误；解释器与 CBE 输出逐字节一致
- 已知限制：仅覆盖当前 C 后端已支持的内置函数；解释器其余内置（keys/values/unique/flatten/sum/range/sleep/now/input 等）
  与全局 map/sort 尚未实现
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 类型化变量赋值检查

- C 运行时：`RtCell` 增加 `vtype`（类型约束，`rt_cell_new` 初始化为 NULL）；新增
  `rt_infer_var_type`、`rt_cell_declare`、`rt_cell_declare_infer`、`rt_cell_set_vtype`、`rt_cell_assign`：
  赋值时按解释器 `evalAssignTarget` 先 `rt_coerce_type` 再 `rt_type_ok`，失败报
  `type mismatch: declared T, got U`（可被 try/catch 捕获且不改变原值），返回转换后的值
- C 后端：LetStmt 按变量元数据生成 `rt_cell_declare`（显式类型/静态标量初值）、`rt_cell_declare_infer`
  （未标注表达式初值，运行时推断 int/float/string/bool）、const 保持 raw；`*ir.Assign` 与 `*ir.CompoundAssign`
  改用 `rt_cell_assign`；顶层函数/闭包参数 cell 创建后按 `TypeHint` 设置 vtype（方法/匿名函数同样适用）；
  循环变量、catch 变量、this/super、模块绑定、事务回滚、inputs >> 保持 raw 写入
- 对齐解释器：显式类型 let/make、无标注标量初值推断类型（含 `1 + 2` 这类运行时推断）、带类型标注的函数/闭包/方法参数
  在后续 `=`/复合赋值时都做转换/检查；未标注数组/字典/nil 初值与 `any` 变量不受约束；全局/闭包捕获变量共享 cell 约束
- 示例/测试：新增 `examples/cbe/typed_assign.chpp`、`TestCBackendTypedAssignExample`；
  测试覆盖全部类型转换/错误、复合赋值、表达式初值推断、全局/闭包/函数/方法/匿名函数参数、事务回滚，
  解释器与 CBE 输出逐字节一致
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— make 无初始值声明

- IR：`lowerLet` 在 `value == nil` 时按解释器 `zeroValueOfType` 生成零值表达式：
  `int→0`、`float→0`、`string→""`、`bool→false`、`array→[]`、`dict→{}`、`any`/无类型→`nil`；
  之后复用已有 typed let 的 `TypeCoerceExpr`、`InputType` 元数据与 `inputs >>` 类型路径
- C 后端：`make` 声明与普通 let 一样生成 cell 初始化（零值由已有 literal codegen 产生）；函数、闭包、for 循环
  每轮环境中的 `make` 均正确初始化为零值；无类型 `make x` 得到 nil 并保持流输入“无类型”错误语义
- 示例/测试：新增 `examples/cbe/make_decl.chpp`、`TestCBackendMakeDeclExample`、
  `TestCBackendMakeDeclarationsInput`（make 变量接 `inputs >>` 显式类型/any/无类型错误对比）、`TestLowerMakeDeclarations`；
  测试覆盖全部零值类型、type/len/输出、重新赋值、函数/循环/闭包、make 与 stream 输入；解释器与 CBE 输出逐字节一致
- 已知限制：`big int`/`long`/`big float`/指针等类型标注仍编译期拒绝；`make` 的零值只覆盖上述类型；
  变量声明后的普通赋值类型检查仍沿用 C 后端现状（见已知限制）
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— transaction 事务块

- IR：新增 `TransactionStmt{Body, Snap}`；`lowerStmt` 接受 `transaction { ... }`，`lowerTransaction` 在入口按声明顺序收集
  当前运行时环境（`Var.EnvID == l.envID`）中当前可见的非 const 变量（包含 `this`/`super`，排除外层环境变量），
  body 仍在同一 scope/env 中 lower（体内声明对后续可见、错误回滚后保留）；`captures.go` 遍历 transaction body 的变量引用
- C 后端：`emitTransactionStmt` 为每个快照变量保存 `RtValue` 旧值，在本地 `RtTryFrame` 下执行 body；
  运行时错误/throw 被 setjmp 捕获后逐项 `rt_cell_set` 恢复，并 `rt_rethrow_value(rt_exc_string(), rt_exc_line)`
  把原错误与原行号重新抛给外层；成功不恢复；return/break/continue 复用 try 的 flow 机制穿过事务（不回滚且正确
  恢复 `rt_try_top`）；无快照变量时直接执行 body；嵌套事务逐层回滚
- 语义对齐解释器 `evalTransactionStatement`：浅快照（数组内容/实例属性变更不撤销）、外层环境变量不回滚、
  const 不恢复、体内新声明变量回滚后保留、成功/控制流不触发回滚
- 示例/测试：新增 `examples/cbe/transaction.chpp`、`TestCBackendTransactionExample`、`TestLowerTransactionStmt`；
  另用 `examples/aot_typed_transaction_demo.chpp` 与边缘测试（throw/运行时错误/嵌套/return/break/continue/
  闭包捕获/函数内外层环境/数组浅快照/空快照/方法 this 属性变更/未捕获错误行号与退出码）对比解释器与 CBE，
  输出逐字节一致；未捕获错误保留原行号与退出码 1
- 已知限制：条件分支内声明但未执行的变量在 C 后端仍静态可见并会被列入快照（既有静态 cell 模型差异）；
  回滚不恢复变量历史/类型约束，浅快照不撤销对象内部变更；traveller/time-travel（mark/restore/diff/withSnapshot）仍未实现
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— test 模块与 assert / assertEq / assertThrows

- IR：`lowerImport` 允许内置 `test`（本地 test.chpp 仍优先），内置模块列表更新为 math/json/fs/os/crypto/stream/test；
  `cBuiltins` 新增 `assert` / `assertEq` / `assertThrows`（`.max = -1` 让参数个数错误留给运行时报，可被 try/catch 捕获）
- C 运行时：`rt_builtin_module("test")` 导出 `run`/`skip`（签名与其它模块导出一致 `(RtClosure*, int, RtValue*)`）；
  `rt_test_run` 校验 2 个参数/名称字符串/普通函数后返回 nil 不执行函数（独立运行不在 chpp test 上下文），
  `rt_test_skip` 直接返回 nil；错误文案对齐解释器
- C 运行时：新增 `rt_bassert`（逻辑真值、默认 `期望为真，实际 <Inspect>`、自定义字符串提示、失败 `断言失败: ...`）、
  `rt_basserteq`（严格类型相等于解释器 objectsEqual：int 1 与 float 1.0 不相等；`期望 X，实际 Y` 与第三参数 `提示：` 前缀）、
  `rt_bassertthrows`（普通函数校验、本地 setjmp 帧捕获 throw/运行时错误并恢复 rt_try_top；未抛错报
  `断言失败: 期望抛出错误，但没有`）
- C 后端：builtin 分发新增 `assert` / `assertEq` / `assertThrows`，走 `orderedVariadic` 保证参数求值顺序
- 示例/测试：新增 `examples/cbe/test_module.chpp`（test.run 跳过/参数错误、assert 真值与各种提示、assertEq 严格比较、
  assertThrows 捕获与未抛错/参数错误）、`TestCBackendTestModuleExample`、`TestLowerTestImportAndAsserts`；
  验证 `examples/aot_test_stream_demo.chpp` 在 CBE 与解释器输出逐字节一致；未捕获 assert 失败输出 `ERROR: 断言失败: ... (line N)`、
  退出码 1 与解释器一致
- 已知限制：test 模块只实现独立运行语义（不接入 `chpp test` 的收集/报告，test.run 不执行函数）；
  assert 失败总是抛错（不记录失败后继续）；其他内置模块 server/requests/process/ffi/ui 未实现
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— stream 模块与变量类型标注

- IR：`lowerImport` 允许内置 `stream`；新增 `TypeCoerceExpr`（typed let 初值转换/检查）、`StreamPrintExpr`/
  `StreamInputExpr`（运行时检查名为 stream 的 MODULE，错误文案/读取顺序对齐解释器）；`Var` 新增
  `InputType` 与 `InferInput` 元数据；`lowerLet` 支持带初值的 `let int/float/bool/string/any/array/dict` 类型标注，
  未标注 let 按字面量初值推断类型元数据，其他初值运行时推断；`<<`/`>>` 不再按位运算处理，统一按 stream 语义 lowering
- C 运行时：`rt_builtin_module("stream")` 返回 MODULE stream 并导出 `__stream_loaded__`；新增 `rt_is_stream_module`/
  `rt_stream_require`（打印/输入未导入错误）；`rt_stream_read_line` 从 stdin 读行并 TrimRight CR/LF；
  `rt_stream_read_cell` 支持 int/float/bool/default 类型解析、运行时值类型推断、错误 `%q` 引号格式、
  未声明/无类型/错误变量名/错误右操作数消息；`rt_coerce_type` + `rt_type_ok` 用于 typed let 初值转换/检查
- C 后端：生成 `StreamPrintExpr`（链式前缀求值、endl/flush、`rt_fprint_val` 不换行输出）、`StreamInputExpr`、
  `TypeCoerceExpr`（`type mismatch: declared T, got U`），并确保 stream/输入变量被闭包正确捕获
- 示例/测试：新增 `examples/cbe/stream_module.chpp`、`TestCBackendStreamModuleExample`、`TestCBackendStreamInput`
  （stdin 行对比 helper）、`TestLowerStreamImportAndTypedLets`；`import-unsupported-module` 改为 server，
  type-annotation 拒绝用例改为仍未支持的 big int；StreamInput 测试覆盖 AOT 同款显式/推断类型脚本、解析错误、
  未导入、数组无类型、float 解析错误等；解释器与 C 后端输出逐字节一致
- 已知限制：变量类型标注仅支持带初值的简单类型，`make` 无初值声明仍拒绝；流输入的变量前向/模块顶层导入顺序
  仍受静态解析限制；const 变量 inputs 只消费不更新；其他内置模块 test/server/requests/process/ffi/ui 未实现
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 内置 crypto 模块

- IR：`lowerImport` 允许内置 `crypto`（本地 crypto.chpp 仍优先），内置模块列表更新为 math/json/fs/os/crypto；
  拒绝用例 import-unsupported-module 改为仍未支持的 stream
- C 运行时：`rt_builtin_module("crypto")` 导出 md5/sha1/sha256/sha512/hmacSha256/base64Encode/base64Decode/
  hexEncode/hexDecode/randomBytes；纯 C 实现标准 MD5、SHA-1、SHA-256、SHA-512（含空串/多块/55/56/63/64/111/112/
  127/128/129 等填充边界、UTF-8 字节）、HMAC-SHA256（长密钥先哈希）、标准 base64（`=` padding、忽略 CR/LF、
  常见非法输入报错位置）、hex 编解码（大小写、奇数长度/非法字节文案）；randomBytes 校验正整数与 65536 上限，
  POSIX 读 /dev/urandom，Windows 回退时间种子 rand()（文档注明非密码学安全）
- 示例/测试：新增 `examples/cbe/crypto_module.chpp`、`TestCBackendCryptoModuleExample`、`TestLowerCryptoImport`；
  测试覆盖哈希/HMAC 多长度边界与长密钥、base64 padding/换行/二进制往返/错误、hex 大小写与错误、
  randomBytes 长度/上限/参数错误、模块/函数 type/str/缺失成员；解释器与 C 后端输出逐字节一致
- 已知限制：Windows randomBytes 不是密码学安全随机源；极端畸形 base64 错误位置文本可能有细节差异；
  其他内置模块（stream/test/server/requests/process/ffi/ui）仍未实现
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 内置 os 模块（文件/环境/工作目录子集）

- IR：`lowerImport` 允许内置 `os`（本地 os.chpp 仍优先），内置模块列表更新为 math/json/fs/os
- C 运行时：`rt_builtin_module("os")` 导出 17 个可用函数 + `run`/`exec` 显式未实现桩：
  `readFile`/`writeFile`/`appendFile`（参数按 Inspect 转字符串、自动创建父目录、write/append 返回 nil）、
  `readBinary`（字节转整数数组）、`writeBinary`（整数数组、字节低 8 位回绕、返回字节数）、`exists`/`remove`/`mkdir`/
  `listDir`/`join`/`abs`/`basename`/`dirname`/`getenv`/`setenv`/`cwd`/`chdir`；复用 fs 的跨平台文件/路径/目录实现；
  环境变量/工作目录修改当前进程；`os.run`/`os.exec` 是 BUILTIN 桩，调用时报“在自研 C 后端尚未实现”
- 示例/测试：新增 `examples/cbe/os_module.chpp`、`TestCBackendOsModuleExample`、`TestLowerOsImport`；
  测试覆盖环境变量、cwd/chdir、自动建父目录、Inspect 参数、二进制字节回绕与元素错误、exists/remove/mkdir/listDir、
  路径函数、参数不足错误、文件错误前缀、模块/函数 type/str、缺失成员；解释器与 C 后端输出逐字节一致
- 已知限制：os.run/os.exec 仅桩（调用显式报未实现）；OS 错误具体文案、Windows 非 ASCII 路径、符号链接/权限/
  rename 覆盖已有目标等边界同 fs；文件操作错误文本可能不同；环境变量/工作目录是进程级状态
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 内置 fs 模块

- IR：`lowerImport` 允许内置 `fs`（与 math/json 相同 BuiltinModuleExpr 路径），本地 fs.chpp 仍优先；
  其他内置模块明确报不支持
- C 运行时：`rt_builtin_module("fs")` 导出 15 个原生内置函数（read/write/append/exists/isDir/size/list/mkdir/
  remove/rename/join/base/dir/ext/abs），参数校验与错误前缀对齐解释器；平台适配：
  Windows 使用 `_getcwd`/`_mkdir`/`_rmdir`/`_findfirst`，POSIX 使用 `getcwd`/`mkdir`/`rmdir`/`opendir`；
  `rt_fs_clean`/`rt_fs_join_values`/`rt_fs_base_str`/`rt_fs_dir_str`/`rt_fs_ext_str`/`rt_fs_abs_str` 实现
  Go `filepath` 的平台分隔符 Clean/Join/Base/Dir/Ext/Abs 语义；`rt_fs_mkdir_all` 递归创建；
  `rt_fs_remove_all` 递归删除（缺失路径视为成功）；list 按字节序排序；读写二进制内容保留长度
- 示例/测试：新增 `examples/cbe/fs_module.chpp`、`TestCBackendFsModuleExample`、`TestLowerFsImport`；
  测试覆盖文件读写/追加/Unicode、递归目录、排序 list、rename、非递归与递归 remove、缺失路径、路径函数
  join/base/dir/ext/abs（Windows 输出反斜杠）、参数错误文案、文件错误前缀，解释器与 C 后端输出逐字节一致
- 已知限制：文件系统错误的具体 OS 文本可能不同（前缀一致）；Windows 窄字符 C API 对非 ASCII 路径受代码页限制；
  符号链接/权限/rename 覆盖已有目标等边界未完全对齐；`fs.abs` 依赖当前工作目录规范化
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 内置 json 模块

- IR：`lowerImport` 将内置 `json` 与 `math` 一样降为 `BuiltinModuleExpr`（默认/别名/重复导入/局部导入语义沿用）；
  本地 `json.chpp` 等文件仍优先于内置模块；其他内置模块继续明确报不支持
- C 运行时：`rt_builtin_module("json")` 导出原生内置函数 `parse`/`stringify`/`pretty`/`valid`
  （BUILTIN 类型/`builtin function` 打印/模块缺失错误沿既有模块机制）；新增手写 JSON 递归下降解析器
  （字符串转义/Unicode 代理对、数字语法与 float64→INTEGER 转换、对象/数组/null/bool、常见错误文案、
  顶层尾随字符/截断检测、数字溢出错误）与序列化器
- JSON 序列化语义：对象键先按 `Key.Inspect()` 字符串去重再按字节排序（对齐 Go map marshal）、
  两空格 pretty 缩进、空对象/空数组 `{}`/`[]`、字符串转义（`\"`/`\\`/`\n`/`\r`/`\t`、控制字符 `\u00xx`、
  `<>&` 与 U+2028/U+2029）、无效 UTF-8 替换、Go encoding/json 浮点格式（f/e 阈值、最短表示、`-0`、`e+21`/`e-7`）、
  NaN/Inf 错误 `json: unsupported value: ...`、非 JSON 值序列化为 null；`valid` 非字符串返回 false
- 示例/测试：新增 `examples/cbe/json_module.chpp`、`TestCBackendJsonModuleExample`、`TestLowerJsonImport`；
  测试覆盖 parse/stringify/pretty/valid、整数值浮点转换、大整数边界、HTML/控制/Unicode 转义与代理对、
  浮点格式化边界、键排序与 pretty、函数/模块/实例等非 JSON 值、NaN/Inf 与常见非法 JSON 文案、函数值保存、
  模块/函数 type/str/相等/缺失成员；解释器与 C 后端输出逐字节一致
- 已知限制：极端深层嵌套受 C 递归栈限制；非法 UTF-8 替换细节与部分畸形 JSON 的报错文本可能不同；
  解析对象保留 C 插入顺序（解释器对象打印顺序本就不确定），`stringify`/`pretty` 输出排序不受影响
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 本地模块文件 import

- typed IR：新增 `ModuleLit`（调用模块入口闭包，每次执行返回独立模块实例）、`ModuleExport` 与
  `ModuleCreateExpr`（把模块入口闭包根环境的活 cell 绑定到模块对象）；`LowerWithBase` 支持递归解析本地模块文件：
  按解释器规则相对导入文件目录/绝对路径查找 `path`、`path.chpp`、`path.px`、`path/index.chpp`、`path/index.px`，
  本地文件优先于内置 math；按（绝对路径+模块显示名）缓存编译后的模块入口，每次 import 运行时仍执行独立实例；
  嵌套导入使用各自文件目录；编译期循环 import 检测；模块顶层 `return` 编译期拒绝
- 模块入口 lowering：把模块文件作为隔离闭包 lowered（独立 scope/funcs/global/环境 ID），顶层语句顺序执行、
  模块顶层命名函数作为局部闭包绑定到根环境变量、import 绑定也进入根环境；模块根环境全部绑定（函数、let/const、
  类/接口、导入模块）按变量 ID 顺序导出；`export` 不筛选导出；模块对象名称 = `filepath.Base(import 写法)`；
  模块顶层函数支持自递归/闭包捕获/模块变量活绑定（前向引用/互递归与局部命名函数同限制）
- C 运行时：新增内部 `RT_CELL` 包装（模块导出活 cell）；`rt_module_lookup` 解析模块导出并解引用 live cell；
  模块属性/方法调用使用该查表（内置 math 继续用静态导出）；新增 `rt_module_new`/`rt_module_bind_cell`；
  模块对象继续支持 MODULE type、`<module name>` str、身份相等
- C 后端：`ModuleLit` 生成 `rt_call(<入口闭包>, 0, NULL)`（每次执行新实例），`ModuleCreateExpr` 生成创建模块对象
  并绑定 cell 的语句表达式；`cbe` 传入主文件目录，本地模块与内置模块解析与解释器一致
- 示例/测试：新增 `TestCBackendLocalModulesExample`（`examples/aot_local_modules/main.chpp`）、
  `TestCBackendModuleReimportExample`（`examples/aot_module_reimport/main.chpp`）、`TestCBackendLocalModuleShadowsMath`、
  `TestLowerLocalModuleImportAndCache`、`TestLowerLocalModuleShadowsBuiltin`、`TestLowerModuleCircularImport`、
  `TestLowerModuleTopLevelReturnRejected`；原 `TestLowerRejectsLocalModuleFile` 替换为本地模块支持测试；
  测试覆盖模块活状态、重复导入独立实例、函数内导入、嵌套导入、alias 默认绑定、成员缺失错误与模块名显示，
  解释器与 C 后端输出逐字节一致
- 已知限制：其他内置模块与 `~/.chronos/packages` 尚未支持；循环 import 为编译期检测（不可达分支中的环也会拒绝）；
  模块顶层函数/变量的前向引用/互递归不支持；模块顶层 return 编译期拒绝；命名导入名字列表按解释器语义忽略；
  math.random/randInt 随机序列与 Go 不同
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 内置 math 模块

- typed IR：新增 `BuiltinModuleExpr`；`LowerWithBase` 接受主文件目录，`lowerImport` 支持 `import "math"`/
  `import "math" as m`（忽略命名导入的名字列表，与解释器一致绑定模块名），同名重复导入复用变量并重新赋值；
  本地模块文件（在 baseDir 下按解释器规则找到候选文件）明确编译期拒绝，避免静默使用内置 math；
  其他内置模块与包解析明确报不支持；新增 `ImportStatement` lowering 与 line 支持
- C 运行时：新增 `RT_MODULE` 值类型与 `RtModule{name,exports}`；`rt_typename`/`rt_repr_string`/`rt_fprint_val`/
  `rt_values_equal`/`rt_prop_get`/`rt_method` 支持模块（`MODULE`、`<module math>`、身份比较、属性缺失返回 nil、
  模块方法缺失错误 `module math has no member: ...`、调用非函数报 `not a function: ...`）；
  `RtClosure` 新增 `is_builtin`（`BUILTIN`/`builtin function`），`rt_call` 支持原生内置函数的可变参数/自行校验
  （arity=-1 跳过 arity/类型/返回检查）；新增 `rt_builtin_module("math")` 与原生 math 函数
  （sqrt/floor/ceil/sin/cos/tan/asin/acos/atan/log/log2/log10/exp/abs/pow/round/min/max/random/randInt、PI/E/inf），
  数值/数字字符串转换与错误文案对齐解释器；C rand 时间种子实现随机范围
- C 后端：`BuiltinModuleExpr` 生成 `rt_builtin_module(...)`；`cbe` 调用 `ir.LowerWithBase` 传入主文件目录
- 示例/测试：新增 `examples/cbe/math_module.chpp`、`TestCBackendMathModuleExample`、`TestLowerMathImport`、
  `TestLowerRejectsLocalModuleFile`，拒绝用例新增 import-unsupported-module；测试覆盖别名/默认导入、模块与
  BUILTIN 类型/str、函数值保存调用、全部 math 函数、错误文案、随机范围、函数内局部导入与同名重新导入，
  与解释器输出逐字节一致
- 已知限制：仅支持内置 math；本地模块文件、其他内置模块、包解析尚未实现；math.random/randInt 的随机序列
  与 Go 不同（仅范围/类型一致）；命名导入按解释器语义忽略名字列表
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— match 表达式

- typed IR：新增 `MatchExpr`/`MatchCase`；`Lower` 支持 match 表达式作为值、语句、返回值与嵌套表达式；
  case 条件先全部 lowering，再 lowering 分支体；分支体沿用当前环境；
  match 分支内直接 `return`/`break`/`continue`（解释器返回 ReturnValue/Break/Continue 值对象）明确编译期拒绝，
  分支内部循环自己的 break/continue 允许
- 捕获分析：`walkExprRefs` 遍历 `MatchExpr` 的 value、条件与所有分支/默认语句，闭包可通过 match 捕获外层变量
- C 后端：`matchExpr` 使用 GNU statement expression 生成（保存/恢复 `_res`、value 只求值一次、if/else-if 惰性条件链、
  分支体结果捕获、无匹配返回 nil）；新增 `captureStmts` 把分支语句渲染进表达式；运行时新增
  `rt_match_values_equal`（先比较 tag，保证 int 与 float 不相等，对齐解释器 objectsEqual）
- 示例/测试：新增 `examples/cbe/match.chpp`、`TestCBackendMatchExample`、`TestLowerMatchExpression`、
  `TestLowerMatchCapturesThroughClosure`；拒绝用例新增 match-return/match-break/match-continue；
  测试覆盖 match 表达式/语句/返回值、条件惰性求值、严格 int/float、nil/bool/数组身份、嵌套 match、
  分支内 for+break、try/catch、闭包捕获、分支内局部命名函数，与解释器输出逐字节一致
- 已知限制：match 分支变量沿用外层环境（重复声明受 C 后端现有静态规则限制）；分支内直接逃逸控制流不支持（显式报错）；
  GNU statement expression 形式；不实现 match 条件模式匹配（仍是值相等比较，与解释器一致）
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— export 语句与局部命名函数

- typed IR：`FunctionLit` 增加 `ClosureName`（局部命名函数的声明名，用于 `str`/错误文案/函数元数据）
- IR lowering：新增 `export` 语句支持——顶层 `export fn` 与普通顶层函数一样收集并提升（含前向声明），
  `export expr` 作为表达式语句返回其值（可作函数隐式返回值），`export {names}` 为无操作并求值为 `nil`；
  局部命名函数（函数/闭包/块/`for`/`catch`/顶层 `if` 内）作为闭包绑定到新变量（自递归按 cell 捕获）；
  函数声明语句结果为函数值（`ExprStmt` 赋值，与解释器 `evalFunctionLiteral` 一致）；
  命名函数出现在表达式位置、同作用域重复声明局部命名函数的明确编译期报错
- 调用解析：变量/局部命名函数优先于同名顶层函数与内置函数（与解释器环境查找顺序一致），
  修复局部命名函数遮蔽顶层函数时仍直调全局函数的问题
- C 后端：`closureExprNamed` 使用 `ClosureName` 作为匿名/局部函数的 name 与 display（`fn inner(x) {...}`）
- 编译器选择与稳定性：优先使用系统 gcc/clang/cc 与 Windows 常见 MinGW 路径，内置 TinyCC 改为最后回退；
  GCC/Clang 改用 `-std=gnu11 -O0`：Windows x64 下 `-O1`/`-O2` 会在 `try`/`catch` + 运行时错误示例中
  触发 msvcrt `longjmp`/`RtlUnwind` 崩溃（`classes`、`exceptions` 等可稳定复现，`-O0` 全部通过）；
  优化待定位生成代码的 `setjmp` 问题后恢复；更新 `TestCBackendCompilerSelection`
- 示例/测试：新增 `examples/cbe/export.chpp`、`TestCBackendExportExample`、
  `TestCBackendLocalNamedFunctionErrors`、`TestLowerExportAndLocalNamedFunctions`、
  `TestLowerLocalNamedFunctionCapturesSelf`；拒绝用例新增命名函数表达式
- 已知限制：`export` 没有跨文件模块机制、`import` 仍不支持；局部命名函数无前向引用/互递归；
  同作用域重复局部命名函数编译期拒绝；命名函数只能位于语句位置；内置 TinyCC 回退路径在部分
  `try`+函数值错误组合下仍可能不稳定（优先使用系统 GCC/Clang）
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 泛型类与特化

- typed IR：`ClassLit` 增加 `TypeParams`；`NewExpr` 增加 `TypeArgs`；`Lower` 支持 `class Box<T,...>`、
  `new Box<int, string>(...)` 类型实参与类型参数校验（泛型类声明不再拒绝）；方法参数/返回类型中的 T 保留并在特化时替换
- C 运行时：`RtClass` 增加类型参数表与字段类型约束；`RtInstance` 增加字段类型约束；新增 `rt_class_add_type_param`、
  `rt_type_replace`、`rt_class_method_copy`、`rt_specialize_class`、`rt_new_instance_typed`；
  泛型类每次 `new C<...>` 创建特化类（名称 `C<args>`），复制方法元数据并替换类型参数、def_class、返回类型，
  按解释器规则从自身 `init` 参数名推断字段类型约束；错误文案对齐（缺类型参数/个数不符/非泛型带类型参数）；
  字段赋值（`rt_prop_set`）按实例字段约束转换/检查并输出 `字段 X 声明为 Y，收到 Z`；实例仅拷贝自身类字段默认值
- C 后端：类字面量注册 type params；`newExpr` 生成类型实参数组并调用 `rt_new_instance_typed`
- 示例/测试：新增 `examples/cbe/generics.chpp`、`TestCBackendGenericsExample`、`TestLowerGenericClassesAndNewTypeArgs`；
  不支持样例 `class-generic` 改为 `class-redeclare`；测试验证 `new GB<int>`、类型实参校验、方法类型替换、
  init 推断字段约束（缺参 NIL/字符串错误）、Pair 参数名≠字段名不约束、泛型继承/super、字段赋值转换、直接类调用不特化、
  `str`/`type` 特化实例名，与解释器一致
- 已知限制：泛型函数仍只忽略类型参数；不支持泛型接口/泛型方法独立类型参数/类型别名；泛型类省略类型参数时
  `new GB(...)` 报错（与解释器一致）；直接 `G(...)` 调用不特化（与解释器一致）；字段约束只按 init 参数名启发式推断
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 函数/方法类型标注与返回类型

- typed IR：`Var` 增加 `TypeHint`，`Function`/`FunctionLit` 增加 `ReturnType`；`Lower` 支持顶层函数/匿名函数/闭包/
  类方法的参数类型标注与返回类型标注（含 C 风格 `int f(...)` 顶层函数）、泛型函数类型参数忽略（与解释器一致）；
  保留变量类型标注（除 `let dict`）拒绝；显式拒绝 big int/big float/long/指针类型标注
- C 运行时：`RtClosure` 增加参数类型/参数名/返回类型元数据；新增 `rt_type_ok`、`rt_parse_int64`、
  `rt_coerce_type`（字符串解析/trim、float→int 截断、int→float、字符串→float）；`rt_call` 对未绑定函数/闭包：
  严格 arity、参数转换+类型检查（NIL 跳过）、返回转换+类型检查/void 检查；绑定方法/init/字段方法调用仅做参数转换、
  缺省 nil/忽略多余实参、不做参数错误检查与返回类型/void 检查（对齐解释器 Method/instantiate 语义）；
  类直接方法调用（`C.m(...)`）补齐为未绑定严格调用
- C 后端：生成函数/闭包参数类型与参数名静态元数据数组并在 `rt_closure_new` 传入；顶层函数直调改为通过单例闭包
  `rt_call` 调用（运行期 arity/类型检查可被 try/catch 捕获，不再编译期拒绝参数个数）；闭包/方法返回类型元数据接入
- 示例/测试：新增 `examples/cbe/typed_functions.chpp`、`TestCBackendTypedFunctionsExample`、
  `TestLowerTypedFunctionsAndMethods`；不支持样例 `typed-param` 改为 `typed-big-param`；测试覆盖参数转换/错误文案/arity、
  C 风格返回类型、void/any/int/float 返回检查、隐式返回、循环内 return、try/finally 内 return、绑定方法与 init
  只转换语义、方法返回类型严格/宽松差异、字段闭包/回调类型检查、闭包作为参数传递、泛型函数类型参数，均与解释器一致
- 已知限制：变量类型标注除 `let dict` 外仍不支持；泛型类不支持；big int/big float/long/指针类型标注编译期拒绝；
  异常错误输出仍无调用栈帧
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 接口与 implements

- typed IR：新增 `InterfaceLit`、`InterfaceRef`；`ClassLit` 增加 `Interfaces`（保存接口名与已解析的接口变量/函数引用，
  未解析的接口名在类创建时触发运行期错误）；`Lower` 支持 interface 声明（顶层/局部）与 `class C implements I, J`；
  `captures.go` 把 implements 引用的外层局部接口变量纳入闭包捕获
- C 运行时：新增 `RT_INTERFACE`/`RtInterface`、`rt_new_interface`、`rt_interface_add_method`、
  `rt_class_missing_interface`、`rt_class_implements`；`rt_typename`/`rt_repr_string`/`rt_fprint_val`/`rt_values_equal`
  支持 INTERFACE（`<interface Name>`，按对象身份相等）；接口校验错误文案对齐解释器：
  `类 X 声明实现接口 Y，但该接口不存在`、`Y 不是接口（TYPE）`、`类 X 声明实现接口 Y，但缺少方法 m()`
- C 后端：interface 字面量生成接口对象；类创建时在属性/方法注册之后按声明顺序执行接口校验（可失败并被 try/catch 捕获）；
  支持接口经父类链方法满足、局部接口与普通接口对象的值语义；接口对象不能当函数调用/访问属性（与解释器一致报错）
- 示例/测试：新增 `examples/cbe/interfaces.chpp`、`TestCBackendInterfacesExample`、`TestLowerInterfaceAndImplements`；
  `class implements` 从不支持样例改为 `class generic`（泛型类仍不支持）；测试验证接口声明/类型打印、implements
  缺方法/缺接口/非接口、继承方法满足接口、局部接口、接口对象调用/属性/方法错误等与解释器一致
- 已知限制：接口仅在类声明时按方法名校验（与解释器一致，不校验参数签名）；不支持接口继承、运行时接口类型标注/鸭子类型；
  接口重复声明编译期拒绝；泛型类、方法类型标注/else、struct、类重定义等仍不支持
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 继承与 super

- typed IR：`ClassLit` 增加 `Super` 表达式；`FunctionLit` 增加 `SuperVar`；
  新增 `SuperGet`（`super.method`/`super.property`，保留隐藏 this/super 变量）；
  `Lower` 支持 `class B extends A`、方法/嵌套闭包中的 `super`；`ir/captures.go` 传播 this/super 捕获
- C 运行时：`RtClass` 增加 `super`、`RtClosure` 增加 `def_class`；新增 `rt_class_set_super`（类型检查与继承环检测）、
  `rt_class_find_method_chain`、`rt_class_value`、`rt_super_get`；`rt_class_add_method` 记录方法所属类；
  继承方法/`init` 沿父类链查找（类成员访问仍只查自身）；实例化只拷贝自身类字段默认值；
  `super` 方法返回绑定方法、属性读取直接父类默认值，错误文案与解释器一致（`'super' used outside of method`、
  `class X has no superclass`、`superclass has no member: Y`、`superclass must be a class, got TYPE`、
  继承环 `inheritance cycle detected: class X extends Y`）
- C 后端：类字面量先求值父类表达式并 `rt_class_set_super`；方法闭包在类创建时设置 `def_class`；
  方法入口绑定 this cell 与 super cell（`self->def_class`）；`SuperGet`/多级继承/嵌套闭包 super 生成
- 示例/测试：新增 `examples/cbe/inheritance.chpp`、`TestCBackendInheritanceExample`、`TestLowerInheritanceAndSuper`；
  不支持样例 `class extends` 改为 `class implements`（接口仍不支持）；测试验证字段/方法查找、继承 init、
  super 绑定方法、多级继承、嵌套闭包 super、父类字段默认值不复制、类成员自身访问等与解释器一致
- 已知限制：仍不支持接口/`implements`、泛型类、方法参数/返回类型标注、方法 `else`、struct、类重定义；
  `super` 属性赋值编译期拒绝；异常错误输出仍无调用栈帧
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 类与实例（基础）

- typed IR：新增 `ClassLit`/`ClassProperty`/`MethodDef`、`NewExpr`、`Property`/`PropertyAssign`/`PropertyCompoundAssign`、
  `ErrorExpr`；`FunctionLit` 增加 `ThisVar`；`Lower` 支持 class 声明（顶层与函数/闭包内局部类）、
  属性默认值、方法（隐含 `this`）、`new`/`this`/属性读写、属性复合赋值、类名调用；
  `ir/captures.go` 遍历新表达式并传播方法闭包捕获；方法内闭包捕获 `this`
- 方法调用 lowering 改为运行期分派（不再按内置方法白名单编译期拒绝），支持用户自定义类方法；
  未知方法/错误接收者在运行期报错
- C 运行时新增 `RT_CLASS`/`RT_INSTANCE`、`RtClass`/`RtInstance`/`RtField`/`RtMethodEntry`、
  `rt_new_class`/`rt_class_add_field`/`rt_class_add_method`/`rt_class_find_method`、
  `rt_prop_get`/`rt_prop_set`、`rt_construct_instance`/`rt_new_instance`、`rt_bind_method`；
  `RtClosure` 支持绑定方法（`is_bound`、`receiver`，type `METHOD`、打印 `<method name>`、参数缺省/多余按解释器语义）；
  `rt_call` 支持类调用实例化；`rt_repr_string`/`rt_fprint_val`/`rt_values_equal`/`rt_method` 接入实例与类；
  `type`/`str` 输出 CLASS/INSTANCE/METHOD 与 `<class Name>`/`<instance of Name>`/`<method name>`
- C 后端：类字面量生成类对象并添加属性/方法闭包；类声明作为带预分配 cell 的 LetStmt；`newExpr`/属性读写/复合属性赋值；
  emitClosure 在方法入口把 `this` cell 初始化为 `self->receiver`
- 示例/测试：新增 `examples/cbe/classes.chpp`、`TestCBackendClassesExample`、`TestLowerClassDeclarationAndMethodCaptures`、
  `TestLowerMethodCallAllowsUserMethods`；`TestLowerRejectsUnsupportedWithLine` 增加 class extends 拒绝样例；
  测试验证属性/方法/init/this/绑定方法/类成员访问/局部类/闭包捕获 this/默认数组字段共享等与解释器一致
- 已知限制：暂不支持继承/`super`/接口/泛型类/带类型标注的方法/方法 `else`/struct/类重定义/表达式位置 class；
  方法参数直接在运行期按实例方法语义填充 nil 或忽略多余参数；未绑定类方法引用严格 arity 检查
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 异常处理

- typed IR：新增 `TryStmt`（try/catch/finally、`CatchVar`、`CatchEnvID`）与 `ThrowStmt`；`Lower` 支持
  try/catch/finally/throw、catch 独立环境与 catch 变量；`ir/captures.go` 遍历 try/catch/finally/throw 以纳入闭包捕获
- C 运行时：引入 `setjmp.h` 异常帧栈 `RtTryFrame`/`rt_try_top`、`rt_raise_message`、`rt_exc_string`、
  `rt_throw_value`、`rt_rethrow_value`；`rt_errorf` 改为可捕获错误（无 try 时输出 `ERROR: msg (line N)` + `error: runtime error` 并 exit 1）
- C 后端：
  - `TryStmt` 生成 setjmp 状态机：try 错误进入 catch（绑定消息字符串），catch/ finally 错误可传播；
    finally 在所有路径（正常、catch、错误、return/break/continue）执行，结果保留 try/catch 的 `_res`；
  - 控制流拦截：try/catch 内的 return/break/continue 通过 flow 变量与 goto 穿过 finally 后恢复执行，
    嵌套 try 逐层传播；finally 自身的 return/break/continue 按解释器语义忽略；未捕获错误在 finally 后用原始行号重抛；
  - catch 环境每次执行预分配独立 cell，闭包可捕获 catch 变量/局部变量
- 示例/测试：新增 `examples/cbe/exceptions.chpp`、`TestCBackendExceptionsExample`、`TestCBackendUncaughtThrow`、
  `TestLowerTryStatementAndCatchCapture`；额外测试验证 finally 控制流、嵌套异常、catch 闭包、回调抛错与解释器一致
- 已知限制：异常输出无解释器调用栈帧；显式 throw 按解释器语义不带行号（运行时错误带行号）
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 闭包与函数值

- typed IR：新增 `FunctionLit`（匿名函数、捕获列表、独立环境 ID）、`FuncRef`（顶层函数引用）、
  `Call.Callee`（动态调用）与 `Program.Lits`；变量/函数/匿名函数新增 `EnvID`；
  `Lower` 支持匿名函数、顶层函数值引用和任意函数值调用表达式；
  新增 `ir/captures.go` 计算并向外层闭包传播捕获变量；无标注顶层 `for` 循环体里的 `let` 归入循环环境（不再全局）
- C 后端：变量全面改为 `RtCell *` 单元（全局/参数/局部），按主环境、函数/闭包调用、每次 `for` 迭代预分配 cell：
  - 闭包捕获为按引用共享 cell；`for` 每轮新 cell / 循环体变量新 cell，`while`/`if` 共享所在环境（对齐解释器）
  - 运行时新增 `RT_FUNCTION`、`RtClosure`（函数指针/arity/捕获/显示文本）、`rt_cell_*`、`rt_closure_new`、`rt_call`
  - 顶层函数值用单例包装器（`add == add` 为 true）；匿名函数每次求值新对象；动态调用先求值被调表达式再按序求值实参
  - 函数值 `type`/`print`/`str`/`==` 对齐解释器（如 `fn add(a, b) {...}`、`fn (x) {...}`）；
    函数值调用运行期检查 arity 并输出与解释器一致的中文错误、`not a function: TYPE`
  - 数组高阶方法 `map/filter/forEach/find/reduce` 接入 `rt_method`（回调通过 `rt_call`，`reduce` 支持初值）
- 示例/测试：新增 `examples/cbe/closures.chpp`、`TestCBackendClosuresExample`、
  `TestLowerFunctionLiteralCaptures`、`TestLowerNestedLiteralCapturePropagation`、`TestLowerFuncRefAndDynamicCall`、
  `TestCBackendFunctionValueErrors`；边界测试（闭包环境/循环类型/嵌套捕获/共享修改/显示文本/错误文案）与解释器一致
- 已知限制：闭包只能捕获字面量之前已声明的外层局部变量（前向引用/互递归闭包暂不支持）；
  内置函数值 `let f = print`、全局形式 `map(arr, fn)`、`sort(arr, fn)` 仍编译期拒绝
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 字典类型

- typed IR：新增 `TypeHash`、`HashPair`/`HashLit`；`Lower` 支持字典字面量（按行号与键打印形式稳定排序）、
  `let dict d = {}`（无标注 `{}` 仍是空列表），其余类型标注仍带行号拒绝
- C 运行时新增 `RT_HASH`（插入顺序键值表）：`rt_hash_set/get/has/remove/keys/values`，以及 `len`、下标读写、
  复合赋值、`for k in 字典`（遍历键）支持；键语义对齐解释器 `HashKey`（整数/浮点/字符串/布尔，1 与 1.0 是不同键）；
  `print`/数组内打印支持字典 Inspect；`==` 按指针身份对齐 `objectsEqual`
- 字典方法 `length/keys/values/has/remove/get` 接入 `rt_method` 与 `cMethods` 参数校验
- 新增 `examples/cbe/dict.chpp`、`TestCBackendDictExample`、`TestLowerHashLiteralAndEmptyDict`；
  不支持的样例改为切片赋值（替代已支持的字典）
- 已知限制：字典遍历/打印顺序 C 后端为插入顺序，解释器 Go map 顺序不确定；其余限制同上
- 文档：`docs/BACKEND.md`，`cbe.go` 帮助、CHANGELOG 更新

### 未发布 —— 字符串/数组内置方法

- typed IR：新增 `MethodCall`（对象、方法名、参数列表、行号、结果类型）；`ir.Lower` 支持方法调用，
  按 `cMethods` 表在编译期校验未知方法与参数个数，运行期分派并检查接收者类型
- C 后端：
  - 表达式生成有序临时变量，按“接收者 → 参数”顺序求值后调用 `rt_method`
  - C 运行时新增字符串方法：`length/upper/lower/trim/contains/split/replace/slice/indexOf/concat/reverse/join`，
    长度/索引/切片/反转/拆分/替换按 UTF-8 rune 对齐解释器；`trim` 按 Unicode White_Space 对齐 strings.TrimSpace
  - C 运行时新增数组方法：`length/push/pop/shift/unshift/insert/removeAt/indexOf/contains/slice/concat/clear/join/reverse`，
    对齐解释器的原地修改/返回新数组/返回移除值/越界收敛语义
  - 已知限制：`upper`/`lower` 当前仅映射 ASCII 大小写；数组高阶方法 `map/filter/forEach/reduce/find`
    依赖闭包，仍编译期拒绝；`sort(arr, fn)` 同样不支持
- 新增 `examples/cbe/methods.chpp`、`TestCBackendMethodsExample`；`ir/ir_test.go` 增加
  `TestLowerMethodCall` 与 `TestLowerMethodCallRejectsUnknownAndArity`
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新；限制与测试样例说明补齐

### 未发布 —— 复合赋值与循环 else

- typed IR：新增 `CompoundAssign`/`IndexCompoundAssign`；`WhileStmt`/`ForRangeStmt`/`ForEachStmt` 增加 `Else []Stmt`；
  `ir.Lower` 支持 `+= -= *= /=`（变量与数组下标）以及 while/for/for-in 的 `else` 分支
- C 后端：
  - 复合赋值按解释器顺序求值 RHS，再读旧值并应用 rt_add/rt_sub/rt_mul/rt_div/rt_mod，最后写回；
    数组下标复合赋值用有序临时变量 + rt_index_get/rt_index_set；
  - 循环 `else`：用 `__broke` 标志 + 循环栈记录当前 break 目标；自然结束（含零次迭代）执行 else，
    break 跳过 else；嵌套循环 break 只影响内层；支持顶层/函数内 while、range for、for-in
- 新增 `examples/cbe/control_assign.chpp` 与 `TestCBackendControlAssignExample`；
  `ir/ir_test.go` 增加 `TestLowerCompoundAssignAndLoopElse`（移除 while-else 拒绝样例）
- 文档：README 中英文/`docs/BACKEND.md`/`cbe.go` 帮助更新赋值与循环 else 支持

### 未发布 —— 数组/字符串切片

- typed IR：`Index` 增加 `IsSlice`/`Upper`；`ir.Lower` 支持 `a[low:upper]`（数组/字符串，缺省边界）；
  `for x in a[1:4]` 可直接遍历切片结果；切片赋值仍带行号拒绝
- C 运行时新增 `rt_slice`：数组/字符串（UTF-8 rune）切片、负索引调整、越界收敛（对齐解释器 evalSliceExpression
  主要路径）、数组切片返回新数组、字符串切片返回子串
- C 后端 Index 表达式支持切片（低/高界表达式有序求值）；新增 `examples/cbe/slices.chpp` 与
  `TestCBackendSlicesExample`；`ir_test.go` 增加切片 lowering 测试
- 文档：README 中英文/`docs/BACKEND.md`/`cbe.go` 帮助更新切片支持与限制

### 未发布 —— 数组/字符串集合支持

- typed IR 新增 `TypeArray`、`ArrayLit`、`Index`（下标读）、`IndexAssign`（下标写）、`ForEachStmt`；
  `ir.Lower` 支持数组字面量、数组/字符串下标读写（负索引/越界语义对齐解释器）、`for x in 数组/字符串`；
  字典/切片/方法调用仍带行号拒绝
- C 运行时新增 `RT_ARRAY`（动态数组 `RtArray`、增容、指针身份语义、Inspect `[a, b]`、true/false 真值）、
  数组索引读写/字符串 UTF-8 rune 索引、`push`/`pop`、`len`/`bool`/`type`、数组 `+` 拼接、
  `rt_iter_len`/`rt_iter_at` 支持 `for-in` 数组/字符串
- C 后端支持数组字面量构造、Index/IndexAssign 表达式（求值顺序保持）、ForEachStmt、`push`/`pop` 调用
- 新增示例 `examples/cbe/collections.chpp` 与 `TestCBackendCollectionsExample`；
  `ir/ir_test.go` 增加数组类型/ForEach lowering 测试并调整不支持构造样例（字典替代数组）
- 文档：README 中英文/`docs/BACKEND.md`/`cbe.go` 帮助更新数组集合支持范围与限制

### 未发布 —— typed IR + C 后端 + Windows 内置 TinyCC（chpp cbe）

- 新增 **typed IR**（`ir/`）：后端无关的 `Program`/`Function`/`Stmt`/`Expr`/`Var`，带保守静态类型
  （`INTEGER`/`FLOAT`/`STRING`/`BOOLEAN`/`NIL`/`DYN`）、作用域与唯一变量 ID 解析；不支持的构造带行号报错
- 新增 **C 后端**（`cbackend/`）：
  - AST → `ir.Lower` → C 代码生成器 → 内嵌 C 运行时（`runtime_c.txt`，动态 `RtValue`）；
  - 首版支持：int64/float64/string/bool/nil、let/const、算术/比较/逻辑、if/else、while、
    for x in range(...)、break/continue、顶层函数/递归/return、print/println/str/string/int/float/bool/type/len/abs/min/max；
  - Windows 构建**内嵌 TinyCC 0.9.27 win64**（`tcc-win64.zip`，约 490 KB，LGPL-2.1+）；
    首次 `chpp cbe` 自动解压到 `~/.chronos/toolchains/tcc-0.9.27-win64/`，无需预装 GCC/Clang，也不需要 Go 工具链；
  - 编译器顺序：`--cc` > `CHPP_CC` > 内置/受管 TinyCC > PATH `tcc` > PATH/已知路径 `gcc`/`clang`/`cc`；
  - TCC 兼容：Windows 用 `_strtoi64` 替代 msvcrt 缺失的 `strtoll`；Windows 输出二进制模式保持 LF；
  - 运行时错误 `ERROR: msg (line N)` + `error: runtime error` + exit 1；不支持构造编译期拒绝
- 新增 CLI **`chpp cbe`**（别名 `chpp backend`）：`-o`、`--emit-c`、`--emit-c-only`、`--cc`；
  不改变现有 `chpp aot` 默认路径
- 新增示例 `examples/cbe/basic.chpp`；`ir/ir_test.go`；`cbe_test.go`（解释器对比、emit-c-only、拒绝不支持语法、
  除零错误、Windows 默认使用内置 TinyCC）
- 新增 `docs/BACKEND.md`（支持清单、限制、验证、路线图）；README 中英文与 docs/README.md 补充入口

### 未发布 —— AOT：本地模块二次 import 状态独立 + AOT.md 限制说明清理

- 本地模块/第三方包模块编译改为生成**模块工厂函数**（`aotModInitN()`）：
  - 每次 import 调用都创建独立的 `aotEnv`、顶层变量与函数闭包，不再共用包级 Go 全局变量/模块函数闭包；
  - 同一模块二次 import（顶层重复、函数/循环内重复执行 import）得到互相独立的状态；嵌套模块 import 互相独立；
  - 模块顶层函数作为工厂函数体内的闭包生成，递归/前向引用语义按局部声明处理；
- 新增 `examples/aot_module_reimport/`（`main.chpp` / `state.chpp` / `wrap.chpp`）与 `TestAOTParityLocalModuleReimport`；
  原 `TestAOTParityLocalModules` / `TestAOTParityPackageModules` 保持通过
- `docs/AOT.md` 清理过期限制说明：
  - 删除“隐式返回值在控制结构末尾与解释器可能不同、建议显式 return”（已实现并由 `TestAOTParityImplicitReturns` 覆盖）；
  - 修正 match 表达式分支、函数 else、`prints`/`start`/`close`、UI/FFI 方法等已支持特性的旧 ❌ 标注；
  - “不支持（编译期报错）”改为“仍存在的限制/未覆盖项”（不全是编译期拒绝）；
  - 运行时报错说明改为“主路径文案/行号/调用栈已对齐，边界差异见 AOT_PARITY 第 6 节”
- `docs/AOT_PARITY.md`：本地模块行补充模块工厂/二次 import 状态独立与测试位置；§6 删除本地模块项（剩 2 项）；完成列表记录

### 未发布 —— AOT：免预装 Go——受管 Go 工具链自动下载与缓存

- `chpp aot` 不再要求用户预装 Go 工具链：
  - 查找顺序：`CHPP_GO` 显式指定 → `~/.chronos/toolchains/go1.23.5/` 受管缓存 → 系统 `PATH`/`GOROOT`/编译时 GOROOT → 自动下载；
  - 自动下载官方 Go 1.23.5 归档（windows/linux/darwin × amd64/arm64，共 6 个平台），SHA-256 与文件大小校验后解压到 `~/.chronos/toolchains/go1.23.5/`，之后直接复用；
  - 下载源 `https://go.dev/dl/` 失败时回退 `https://golang.google.cn/dl/`；zip/tar.gz 解压做路径穿越防护；
  - `--no-download` 禁用自动下载；`CHPP_TOOLCHAINS_DIR` 可覆盖受管工具链目录（测试/离线部署）；
  - 新增 `toolchain.go` / `toolchain_test.go`：归档选择、受管缓存优先、zip/tar.gz 解压与路径穿越拒绝、真实下载端到端验证（环境变量门控）
- README（中/英）与 docs/AOT.md 更新 AOT 工具链说明与 `--no-download`；AOT.md 开头的"实验性子集"旧描述同步更新

### 未发布 —— AOT：局部声明运行时绑定时机 + 给顶层函数名直接赋值

- 局部 `let`/`const`/`import`/嵌套命名函数声明语句的执行时机对齐解释器：
  - 新增局部声明运行时标志（`localDefFlags`）与 env 词法外层指针 `parent`；
  - 声明执行前：读取沿作用域链找外层绑定，找不到报 `identifier not found`（可 catch）；内置函数值/调用遮蔽回退内置实现；
    普通赋值更新外层已有绑定，无外层绑定则在当前 env 新建并立即标记生效；复合赋值先求值 RHS 再读旧值；调用回退 `aotEnvCallDual(currentEnv)`
  - 声明执行后：读取/赋值/调用保持 Go 变量/`aotEnvAssign`/`aotCall` 快路径；
  - 覆盖函数/闭包/方法/for 循环体/catch 块、if/while 共享 env 条件声明、闭包捕获声明前后、for 每轮 loopEnv 重置；
    移除 for/catch 对显式局部变量的预绑定，`let` 执行时才 `aotEnvDefine`
- 支持给顶层函数名直接赋值（`fn f(x) {...}; f = 5`）：
  - `collectAssignedFuncs` 扫描全部函数体/闭包，禁用被赋值函数的 `topSimple` 直调快路径；
  - 新增 `aotEnvAssignName(currentEnv, name, val)`：沿 env.parent 更新已有普通绑定或当前 env 新建绑定；
    重载表保留，带类型标注的重载调用仍优先分派，被覆盖后的普通调用报 `not a function`；
  - 函数内读取/调用顶层函数名改用 `currentEnv` 作用域链，支持函数内赋值、定义前赋值、复合赋值错误
- 新增示例/测试：`examples/aot_local_let_timing_demo.chpp`、`examples/aot_fn_assign_demo.chpp`、
  `TestAOTParityLocalLetDeclarationTiming`、`TestAOTParityTopLevelFunctionAssignment`
- 文档：AOT_PARITY 第 1 节剩余两个 ❌ 改 ✅ 并更新第 6 节；AOT.md 新增两条支持行、移除不支持项

### 未发布 —— AOT：未声明直接赋值隐式创建变量 + 未定义标识符运行时错误

- 未声明直接赋值（解释器 `evalAssignTarget` 找不到绑定时 `env.Set` 在当前 env 隐式创建变量）现在在 AOT 中支持：
  - 扫描各作用域的普通 `=` 标识符目标（`scannedAssigns`），新名字按作用域注册为隐式变量（`implicitGo`）：
    顶层全局、函数/闭包/方法局部、匿名函数、for 循环体 loopEnv、catch 块 catchEnv、if/while 共享 env
  - 读取隐式变量走 `aotEnvReadDual`（绑定不存在报 identifier not found，可被 catch）；
    赋值使用 `aotEnvAssignAuto(owner, cur, name, p, val)`：已有绑定走 `aotEnvAssign`（常量检查、类型转换/校验、历史栈），
    无绑定在当前 env 新建绑定并写入（不记历史，对齐 `Environment.Set` 新建分支）；for/catch 不为隐式变量预绑定
  - 显式 `let` 覆盖隐式变量并重置历史；已有外层变量赋值仍更新外层；未定义复合赋值 `z += 1` 运行时求值 RHS 后报 identifier not found；
    隐式变量支持 `rollback()`（首次赋值不计历史，后续赋值计历史）
  - 普通局部变量赋值仍走原 `aotEnvAssign` 快路径（基准等价：9 轮交替 A/B、每轮各 3 次均值，中位数 baseline 0.353s vs 新 0.349s，
    `-1.1%`，输出一致）
- 未定义标识符读取/调用从编译期报错改为运行时 env 查询（对齐解释器 evalIdentifier）：
  - `emitExpr` 未解析标识符回退 `aotEnvReadDual(currentEnv, name)`；`emitCall` 未解析调用回退 `aotEnvOverCall(currentEnv, name, args...)`
  - 可在 `try/catch` 中捕获，未捕获时输出带行号的 ERROR 与 CLI 尾行；补上读取/调用/函数局部隐式变量返回后不可见的错误路径对比
- 测试/示例：新增 `examples/aot_implicit_var_demo.chpp`、`TestAOTParityImplicitVariables`、
  `TestAOTParityUnknownIdentifierErrors`（read / call / local_out_of_scope）
- 测试发现并记录的新候选缺口：函数内局部 `let` 声明前读取（AOT 读 Go 零值 nil）、给顶层函数名直接赋值（AOT 编译期报错）
- 文档：AOT_PARITY 第 26 行改 ✅ 并新增未定义标识符行与两个 ❌ 行，重写第 6 节；AOT.md 新增支持行、清理不支持清单

### 未发布 —— AOT：顶层函数绑定运行时语义（重载+变量同名 / 重复定义 / 前向引用）

- 顶层重载函数名与顶层 let/const 变量同名不再编译期拒绝：
  - 重载表与普通绑定分离：带类型标注参数的顶层函数语句在运行时调用 `aotEnvDefOverload` 注册进 `env.overloads`
    （该定义的 `aotDefValN` 闭包 + 签名 + hints），且只在名字尚无普通绑定时把普通绑定设为该函数值；
    无类型定义无条件把普通绑定覆盖为该次定义的闭包（对齐解释器 `evalFunctionLiteral`）
  - let/const 与函数同名时共用全局变量槽与顶层 env 活绑定；顶层调用的重载分派改用运行时 `aotEnvOverCall`
    （参数先求值，按运行时已注册的重载表精确 > 可隐式转换 > any > 当前普通绑定）；函数/闭包/for 循环内部环境只看普通绑定
    （`aotEnvCallDual`，对齐解释器只查当前 env 的 overloads）；值读取走 `aotEnvReadDual`
  - 声明顺序任意均对齐：let 在重载前/后、多类型重载 + let、let + 类型重载 + 无类型定义、const 同名、重载值读取/未命中错误
- 顶层函数普通绑定按执行顺序生效 / 重复定义中间调用：
  - 每个顶层函数定义生成一个 `aotDefValN` 闭包变量，顶层函数语句按定义顺序更新普通绑定；无类型重复定义之间
    调用与值读取使用当前定义；类型重载优先于普通绑定、未命中走当前普通绑定（修复原先静态普通绑定取最后定义导致中间调用不一致）
  - 移除静态重载分派函数生成（`emitOverloadDispatchers` 不再调用），统一运行时注册/分派
- 简单顶层函数快路径 + 前向引用：
  - 唯一无类型标注定义且不与顶层变量同名的函数：生成 `aotTopDefN` 定义标志 + `aotTopCallN` 直调包装
    （`aotTopDefined` 检查），保持直接 Go 调用速度；定义语句执行前调用报 `identifier not found`
  - 重载/重复定义/与变量同名走运行时 env 绑定；函数/闭包体内按调用时刻绑定状态解析
  - 顶层 let/const/import 变量读值走 mainEnv 活绑定（`aotEnvReadDual`）：声明语句执行前读取报 `identifier not found`
    （修复原先直接读 Go 零值 nil 的静默差异）；赋值仍写同一个 Go 变量槽
  - `start()` 任务名解析用新增 `aotEnvReadSoft`（缺失返回 nil，对齐解释器 Eval 失败只让 named=nil）
  - 运行时新增 `aotEnvReadSoft` / `aotTopDefined`；顶层函数/变量/重载表均按运行时 env 活绑定
- 测试/示例：新增 `examples/aot_top_binding_demo.chpp`、`TestAOTParityTopFunctionBindings`、
  `TestAOTParityTopForwardErrors`（未捕获错误完整输出对比：top_call / top_value / nested_caller / top_var）
- 性能：`scripts/aot_bench.chpp` 输出与基线一致（fib(27)=196418、sum(300000)=44999850000）；9 轮交替 A/B（每轮各 3 次取均值）
  中位数 baseline 0.314s vs 新 0.312s（-0.6%，噪声范围内等价）
- 文档清理：AOT_PARITY 清除 `pp/` ❓ 占位、FFI Windows 行的 purego 过期说明、补齐新行；AOT.md 清理不支持清单与重复项、
  更新 server 500 / import 说明；记录未支持项「未声明直接赋值在当前 env 隐式创建变量」（编译期报 identifier not found，带行号）
- 仍未支持 / 后续候选：隐式变量创建（`x = 5` 未声明直接赋值）、本地模块二次 import 的函数状态独立、
  `start()` 任务内其它阻塞内建让出 GIL、错误值直接作为二元算术操作数的非常规路径
## 2.5.1 —— AOT 完整对齐解释器（正式版）

AOT 生成的 Go 程序现已与解释器功能对齐（按 docs/AOT_PARITY.md 清单逐项验证；非语言/宿主能力除外）：
- 全部内置模块：json / crypto / math / fs / os / stream / test / requests / server / ui / process（Windows + Linux）/ ffi（Windows + Linux/macOS purego）
- 本地模块文件（.chpp/.px、index 目录、manifest、`as` 别名、嵌套 import）、第三方包 ~/.chronos/packages、`export` 语句
- 语言特性补齐：类/接口/实例/泛型、顶层与嵌套函数重载、match 表达式分支 let/const 与 return/break/continue 值对象、
  切片赋值与下标复合赋值、宽松类型标注、顶层 let 与函数同名、变量赋值类型约束、数组二元运算/拼接、
  `start()` 任务 + `close()` 取消 + 任务错误对象值传播、错误行号与调用栈输出、transaction、时间旅行等
- 使用说明见 docs/AOT.md；完整逐项状态与测试位置见 docs/AOT_PARITY.md

### 2.5.1 细节 —— AOT：发布前审计补齐（宽松类型标注 / 切片赋值 / 下标复合赋值 / server 500 正文）

- 类型标注：移除 let/make 的 `aotSupportedTypes` 白名单拒绝——解释器 `let money x = 1` / `make custom v = 5`
  对未知类型名不校验（checkVarType 默认放行），AOT 改为允许并透传 env.types（aotCheckType 对未知类型原样返回）
- 切片赋值：`emitAssign` 对 `IndexExpression` 不再编译期拒绝；对齐解释器 `evalAssignExpression`：
  `a[low:upper] = v` 按下界当普通下标赋值、上界忽略（如 `a[0:2] = [9]` → `[[9],2,3,4]`），`a[:] = v` 下标 nil →
  `array index must be integer`；`a[low:upper] += v` 走同样下标路径（与解释器同款行为/错误）
- 下标复合赋值：支持 `a[0] += 5` / `-=` / `*=` / `/=`、`h["k"] += 4`；对象与下标先各求值一次保存到临时变量
  （`var __obj any`, `var __idx any` 允许 nil 下标），读取旧值→运算→写回，`_res = 新值`；
  字符串下标赋值 `index assignment not supported on STRING`、越界、缺失键 `NIL + INTEGER` 等文案对齐
- server 500 正文：`aotServerInvoke` 捕获 aotThrown 时改用 `t.inspect()`（ERROR: msg (line N) + 调用栈帧），
  mux 直接 `http.Error(w, errMsg, 500)`——对齐解释器 `http.Error(w, res.Inspect(), 500)`
- 测试/示例：`examples/aot_loose_slice_demo.chpp`、`TestAOTParityLooseTypesAndIndexAssign`；
  `TestAOTRejectsUnsupported` 移除“不支持的类型标注”“切片赋值”用例（只剩未知 import、if 当值）
- 文档审计清理：AOT_PARITY 删除残留的损坏 ffi 🚧 行、FFI 方法行补 Linux、移除 `pp/` ❓ 占位改为 parser 语句盘点、
  切片/下标赋值/宽松类型行更新、server 行去掉 500 已知差异、新增“其它顶层语法盘点”、section 5 增加 UI 回调宿主说明；
  AOT.md 不支持清单清理（移除已支持的 import/切片赋值等）
- 仍未纳入：顶层重载函数名与变量同名（编译期拒绝）、任务内其它阻塞内建让出 GIL、错误值直接作为二元算术操作数的非常规路径

### 2.5.1 细节 —— AOT：start() 任务错误对象值传播

- `aotTaskError` 增加 `line`/`frames`（来自任务内 aotThrown 的行号与调用栈快照）；`aotInspect(*aotTaskError)` 输出
  `aotThrown{...}.inspect()`（完整 `ERROR: msg (line N)` + 从内到外 at 帧，对齐解释器 Error.Inspect）
- `aotPropagateErrValue(v)`：遇到 `*aotTaskError` 立即 `panic(aotThrown{msg,line,frames})` 继续传播（保留任务出错位置）；
  接入位置：`aotIndexGet` 数组与 hash 取值、`aotCall` 参数、`aotBPrint` 参数、`aotBStr`/`aotBType`/`aotBLen` 参数
- 行为对齐测试：
  - `let e = r[0]` / `type(r[0])` / `print(r[0])` 在 try 中均被捕获为任务错误消息（仅消息，无行号帧）
  - `str(r)` / `print(r)` 整个结果数组显示元素完整 Error.Inspect（含 `(line 1)` 与 `at failTask() line 1`）
  - `for x in r { print("iter", x) }` 在 print 时传播并可被 catch；`for x in r2 { n = n + 1 }` 不使用 x 时循环完成
    （`loop unused: 1 1`）；`r2[0] - 1` 先在下标取出时传播
  - 未捕获路径：任务错误在函数中被 `let x = r[0]` 取出 → stderr `ERROR: 数组不支持 - 运算 (line 1)` + `at failTask() line 1`
    + `error: runtime error`，退出码 1；解释器与 AOT 输出逐字节一致
- 测试/示例：`examples/aot_task_error_demo.chpp`、`TestAOTParityTaskErrorValues`（aotCompareScript + 未捕获子场景 stderr/退出码对比）
- docs/AOT_PARITY.md、docs/AOT.md、usage 同步
- 仍未覆盖：错误值直接作为二元算术操作数等非常规路径（probe 的 `r2[0] - 1` 已在下标处传播）；UI 回调宿主触发

### 2.5.1 细节 —— AOT：ffi 模块 Unix（Linux/macOS purego）实现

- 平台层 `aot_ffi_unix.txt`（`(linux || darwin) && !js`）从不可用占位改为真实实现（与 interpreter/builtin_ffi_unix.go 一致）：
  - `purego.Dlopen` / `purego.Dlsym` / `purego.SyscallN`
  - 浮点 ABI：1 个或 2 个纯浮点参数用 `purego.RegisterLibFunc` 注册 `func(float64) float64` / `func(float64, float64) float64`
    包装器调用（对齐解释器 ffiCallFloat Unix 分支）；其它情况回退整数 ABI（float64 按位传）
- 运行时模板新增平台钩子 `aotFfiFloatABIFn`（非 nil 时 aotFfiDoCall 走平台浮点实现；nil → Windows 语义默认：
  1/2 纯浮点报「ffi: NAME 注册失败」）；抽出 `aotFfiCallFloatFallback(sym,args)` 供 Windows 默认与 Unix 回退共用
- 新平台文件 `aot_ffi_other.txt`（`!windows && !linux && !darwin && !js`）：其它 Unix 返回不可用错误（原 unix 占位内容）
- cmdAOT：当 runtime.GOOS 为 linux/darwin 时，生成模块 go.mod 写 `require github.com/ebitengine/purego v0.8.3` 并写出 go.sum
  （两条 hash 与仓库一致）；Windows 保持无依赖 go.mod；embed/write `aot_ffi_other.go`
- 测试：新增 `TestAOTParityFFIModuleUnix`（仅 Linux 运行）：libm sqrt（单浮点）、cos、pow（双浮点）、libc strlen（字符串转 C 指针）、
  ffi.ptr/str/alloc/deref；本机 Windows 用生成 main.go + aot_ffi_unix.go + purego go.mod/go.sum 做 GOOS=linux amd64 交叉编译通过
  （端到端运行由 CI Linux 执行）
- 文档：AOT_PARITY ffi Unix 行 🚧→✅（macOS 同路径未本机验证）；AOT.md 模块列表与不支持项、usage 同步
- 仍未实现：start() 任务错误对象（错误值传播语义）、UI 回调宿主触发

### 2.5.1 细节 —— AOT：ffi 模块（Windows 实现）

- AOT ffi 模块（Windows 完整实现，对齐 `interpreter/builtin_ffi.go` + `builtin_ffi_windows.go`）：
  - 模块函数：`ffi.load(name)`、`ffi.ptr(s)`（保活 []byte 挂在 FfiPtr.keepAlive）、`ffi.str(ptr[,maxLen])`（显式长度/渐进翻倍扫描至 64MB 上限）、
    `ffi.deref(ptr)`（读 8 字节机器字，空指针报错）、`ffi.alloc(size)`（1..64MB）
  - 库对象 `aotFfiLib`（name/h/cache）方法：`call`（整数 ABI syscall、bool/int/string(全局保活)/FfiPtr 参数、
    不支持类型报 `ffi: 参数 N 不支持类型 TYPE`；Windows 下 1/2 个纯浮点参数按解释器行为报 `ffi: NAME 注册失败`，其余浮点回退按位传参）、
    `declare`（签名编码存 cache）、`symbols`；非法方法报 `ffi lib 不支持方法 X`
  - 类型：`FFI_LIB` / `FFI_PTR`，Inspect `<ffi lib 名字>` / `<ptr 0x...>`；错误文案（含 load/符号 的双层包装）与解释器逐字一致
  - Windows 平台层 `aot_ffi_windows.txt`：syscall.LoadDLL / DLL.FindProc / SyscallN，init 注册到运行时钩子变量
    （`aotFfiReady`/`aotFfiDlopenFn`/`aotFfiDlsymFn`/`aotFfiSyscallNFn`）
  - 非 Windows 平台层 `aot_ffi_unix.txt`：当前返回不可用错误（Linux/macOS 需接 purego；清单 🚧）
  - 运行时模板新增 aotFfiLib/aotFfiPtr/aotFfi* 共享实现与 `"ffi"` 模块分发；生成 Go 导入新增 `"unsafe"`
  - `aot.go` embed 两个 ffi 平台文件，cmdAOT 写出 `aot_ffi_windows.go` / `aot_ffi_unix.go` 参与 build；`aotImportSupported` 加入 `ffi`
- 测试/示例：`examples/aot_ffi_cases/main.chpp`、`TestAOTParityFFIModuleWindows`（Windows 运行，其它平台跳过）：
  kernel32 GetCurrentProcessId/GetTickCount/lstrlenA 调用、ptr/str/alloc/deref、declare/symbols、浮点 sin 注册失败、
  各类错误文案（不打印指针地址避免进程地址差异）；解释器与 AOT 输出逐行一致；`TestAOTRejectsUnsupported` 移除 import ffi 用例
- 文档：AOT_PARITY ffi 行与 FFI 方法行 → ✅ Windows，新增 Linux/macOS 🚧 行；AOT.md 模块列表/不支持项；usage 同步
- 仍未实现：ffi Linux/macOS（purego 接入）、start() 任务错误对象（错误值传播语义）、UI 回调宿主触发

### 2.5.1 细节 —— AOT：process 模块（Linux 实现）

- `aot_process_linux.txt` 从 `interpreter/builtin_process.go` 完整移植（`//go:build linux && !js`）：
  - `find`/`list`：遍历 `/proc/<pid>/comm`（find 小写包含匹配，找不到 -1；list 返回 [{pid INTEGER, name STRING}]）
  - `maps`：解析 `/proc/pid/maps` → [{start, end, size, perms, path}]；非整数 PID 报 `process.maps 的 PID 要是整数`
  - `readBytes`：pid/addr < 0 或 size <= 0 或 >65536 → `process.readBytes 参数无效`；`/proc/pid/mem` ReadAt，失败回退
    `process_vm_readv` 系统调用（amd64=310/arm64=270/386=347/arm=376，错误 `读取失败（需要 root 或 ptrace 权限）: errno`）
  - `writeBytes`：`/proc/pid/mem` WriteAt，失败回退 `process_vm_writev`（311/271/348/377）；返回写入字节数
  - `readInt`/`writeInt`/`readFloat`/`writeFloat`：小端 int32 / float32（math.Float32frombits/bits）
  - `scanInt`：只扫 `/proc/pid/maps` 中 `rw` 前缀区，1MB 分块读，结果 [{addr, value}]，上限 >10000 返回；映射读取失败报
    `scanInt: 无法读取内存映射: ...`；地址指针转换对齐 `addrToPtr`（unsafe.Slice + unsafe.Add）
  - 错误文案/参数校验对齐解释器 Linux 实现；`aotProcInt` 对齐 `toInt`（string 用 ParseInt base 0）——Windows 侧同步修正
- 平台文件占位替换为真实 Linux 实现；`TestAOTParityProcessModuleWindows` 更名为 `TestAOTParityProcessModule`
  （Windows/Linux 运行，其它平台跳过）；示例 `examples/aot_process_cases/main.chpp` 在 Windows/Linux 均可对比
- 文档：AOT_PARITY process Linux 行 → ✅；AOT.md 模块列表/不支持项更新（仅剩 ffi）；usage 同步
- 本机 Windows 验证通过；Linux 端仅做交叉编译检查（无法在本机运行 Linux 测试）

### 2.5.1 细节 —— AOT：process 模块（Windows 实现）

- AOT 生成 process 模块（Windows 完整实现，从 `interpreter/builtin_process_win.go` 移植）：
  - `find`/`list`/`maps`/`readBytes`/`writeBytes`/`readInt`/`writeInt`/`readFloat`/`writeFloat`/`scanInt`
  - Toolhelp32 进程快照（CreateToolhelp32Snapshot/Process32FirstW/NextW）、OpenProcess、ReadProcessMemory、
    WriteProcessMemory、VirtualQueryEx；字节序/float32 位转换（math.Float32frombits/bits）；`scanInt` 上限 10001 条
  - 错误文案/参数校验与解释器逐字一致（进程快照失败、无法打开进程、读取/写入失败、长度无效、字节数组校验等）
- 平台文件机制：
  - 新增 `aot_process_windows.txt`（windows&&!js）、`aot_process_linux.txt`（linux&&!js，当前占位：各函数报「暂不支持当前系统」）、
    `aot_process_other.txt`（darwin/freebsd/openbsd/netbsd/js，对齐解释器「暂不支持当前系统」）
  - `aot.go` embed 三者，cmdAOT 写临时目录时额外写出 `aot_process_*.go` 并参与 go build（`--emit-go` 仍只写主文件）
  - 运行时模板新增 `aotProcessModuleFactory`（平台文件 init 注册）、`aotProcessModule()`（未注册时 process 模块不可用），
    `aotBuiltinModule` 增加 `"process"`，`aotImportSupported` 加入 `"process"`
- 测试/示例：`examples/aot_process_cases/main.chpp`、`TestAOTParityProcessModuleWindows`（模块 Inspect/type、list 形状、
  find 缺失进程 -1、所有函数参数校验错误、无效 PID 的 OS 错误文案；解释器与 AOT 输出逐行一致；非 Windows 跳过）
- 文档：AOT_PARITY 原 process ❌ 拆为 Windows ✅ / Linux 🚧；AOT.md 模块列表与不支持项；usage；；CHANGE同步
- 仍未实现：process Linux 版、ffi 模块、start() 任务错误对象（错误值传播语义）、UI 回调宿主触发

### 2.5.1 细节 —— AOT：第三方包 import（~/.chronos/packages）

- 支持解释器 `resolveModulePathPackage` 的第三方包解析：
  - `<HOME>/.chronos/packages/<modPath>`：原路径文件（若存在且非目录）、`pkgDir + .chpp/.px`、`pkgDir/index.chpp|index.px`、
    `pkgDir/manifest.json` 的 `main` 字段
  - 解析顺序对齐解释器：本地模块文件 → 内置模块 → 第三方包；`as` 别名与绑定名规则不变
  - 找到后走已有的 `aotModuleImporter.compileModule(full, filepath.Base(mod))`，包模块对象语义与本地模块一致（活绑定、type MODULE、Inspect、缺失成员文案）
- aot.go：新增 `aotResolvePackageModule`（import "encoding/json" 解析 manifest）；`emitStmt ImportStatement` 调整为 local → builtin → package → 报错
- 测试/示例：`examples/aot_package_cases/main.chpp` + `packages/{mylib/index.chpp, mylib2/manifest.json+lib.chpp, mypkg/sub.chpp}`；
  `TestAOTParityPackageModules` 把示例 packages 树复制到临时 HOME/.chronos/packages 并设置 HOME/USERPROFILE 后对比
  （index.chpp 目录包、manifest main、子路径 mypkg/sub、as 别名、包顶层 print、成员调用、缺失成员错误；解释器与 AOT 输出逐行一致）
- 文档：AOT.md 模块行与不支持项更新（仅剩 process/ffi）；AOT_PARITY 新增第三方包行 ✅；usage、CHANGE同步
- 仍未实现：process 模块、ffi 模块、start() 任务错误对象（错误值传播语义）、UI 回调宿主触发

### 2.5.1 细节 —— AOT：本地模块文件

- AOT 支持 `import` 本地 `.chpp`/`.px` 模块文件（对齐 `evalImportStatement` 的本地解析与 `object.Module` 语义）：
  - 路径解析：绝对/相对 baseDir（主文件目录 / 模块文件目录），尝试 原路径、+`.chpp`、+`.px`、目录下 `index.chpp/index.px`；
    本地文件优先于内置模块；`as` 别名与 basename 绑定名规则不变
  - 编译器：`aotCompileDir(prog, baseDir)`（`aotCompile` 保留为 baseDir=""）；`aotGen` 新增 `namePrefix`/`baseDir`/`importer`；
    `newName` 与 funcGo/funcVal/overGo/overDisp 生成名统一加模块前缀（`mN_`）；抽出 `prepareTopLevel`（收集顶层函数/重载/全局变量、
    生成函数体、返回 env 变量+全局变量+函数值声明前置代码）供主程序与模块复用
  - 模块编译（`aotModuleImporter.compileModule(full, modName)`）：读文件、解析、独立 aotGen 生成包级变量/函数/函数值，
    生成 `func aotModInitN() any { mN_aotMainEnv = aotNewEnv(); <模块顶层语句>; return &aotLocalModule{name: import basename, env: mN_aotMainEnv} }`；
    每次 import 调用 init 重新执行模块顶层代码（对齐解释器每次 import 新建 env 执行）
  - 运行时：新增 `aotLocalModule{name, env}`；type MODULE、Inspect `<module 名字>`；属性读取从模块 env 活绑定返回值（缺失 nil）；
    方法调用从 env 取成员 `aotCall`（缺失报 `module NAME has no member: X`）；`Module.Name` 用 import 字符串的 basename（如 "mod_math" / "./mod_util.chpp" → mod_util.chpp）
  - 生成器：`emitStmt ImportStatement` 先本地解析再内置模块；错误文案更新为支持列表说明
- 测试/示例：`examples/aot_local_modules/{main,mod_math,mod_util}.chpp`、`TestAOTParityLocalModules`
  （省略扩展名/带扩展名+as 别名/嵌套模块按自身目录解析、模块 Inspect/type、成员函数/值读取、函数值导出调用、
  模块内修改模块变量后外部可见、缺失属性 nil、缺失成员/跨模块缺失成员错误、模块顶层 print 每次 import 执行；解释器与 AOT 输出逐行一致）
- 限制（写入清单）：不解析 `~/.chronos/packages` 第三方包；同一 (完整路径|import basename) 复用生成的包级变量/闭包
  （二次 import 重置 env，但两个实例的函数共享包级状态）；循环 import 编译期报 circular import detected（解释器为运行时）
- docs/AOT.md、docs/AOT_PARITY.md、usage 同步

### 2.5.1 细节 —— AOT：顶层 let 与顶层函数同名 / 赋值类型约束

- 顶层 `let` 变量与顶层函数同名支持（对齐解释器 env.store 覆盖语义）：
  - 扫描全局声明时若名字与顶层函数（无重载）同名 → 记入 `dualNames`，不再编译期报「变量名与函数名冲突」；
    与顶层重载函数同名仍编译期拒绝（`AOT 暂不支持：顶层重载函数名与变量同名`）
  - 顶层命名函数语句对 dual 名：把函数值写入该全局变量槽并 aotEnvDefine 顶层 env（与 let 共用指针）
  - `aotEnvReadDual`/`aotEnvCallDual`（c runtime）：按顶层 env 的活绑定读取/调用；未绑定 → `identifier not found: name`，
    覆盖为非函数 → `not a function: TYPE`；函数体内引用自动动态解析；局部遮蔽优先（`isDualGlobal` 比较 lookupVar 与全局槽）
  - 解释器函数语句不提升：在函数语句执行前调用/读取该名字在 dual 路径下得到 identifier not found（与解释器一致）
- 赋值类型约束/隐式转换对齐：`aotEnvAssign` 在写入前若 env.types[name] 非空则 `val = aotCheckType(type, val)`：
  - 隐式转换（"7"→int 7、int→float、float→int 等）并校验，失败报 `type mismatch: declared X, got Y` 且不改原值
  - 覆盖 let 初值推断（int/float/string/bool）与显式类型标注变量的赋值（含 dual 行 `let f = 5; f = fn()` → declared int, got FUNCTION）
- 测试/示例：`examples/aot_top_let_fn_demo.chpp`、`TestAOTParityTopLetFnShadow`
  （fn 后 let 覆盖调用报 not a function、let 后 fn 函数生效、let 初值推断 + 赋值失败不改值、函数体内引用同名动态绑定、
  a="7" 转 int、s=5/bl=1 类型错误、fl=2 变 float、fn 同名后被 42 覆盖等；解释器与 AOT 输出逐行一致）
- docs/AOT.md（遮蔽函数名行更新、新增赋值类型约束行、不支持项改为仅顶层重载函数名与变量同名）、
  docs/AOT_PARITY.md（原 ❌ 行改 ✅、新增赋值类型约束 ✅ 行）、usage、CHANGELOG.md 同步

### 2.5.1 细节 —— AOT：未捕获错误的行号与调用栈

- 运行时（aot_runtime.txt）：
  - 新增 `aotFrame{fn, line}`、`aotCallStack`、`aotLine`、`aotPushFrame/aotPopFrame/aotSnapshotFrames`；
    `aotThrown` 增加 `line` 与 `frames` 快照（`aotFail` 在创建时记录当前语句行与调用栈副本）
  - 新增 `aotNewThrown(msg)`（throw 语句专用：不补行号，与解释器 ThrowStatement 一致）与 `(aotThrown) inspect()`：
    `ERROR: msg (line N)` + 从内到外的 `at fn() line L`（空函数名为 `<top-level>`）；`aotTopRecover` 输出该文本并补
    `error: runtime error` 尾行（对齐 chpp run CLI）
  - `aotGILReleaseRestore` 快照/恢复也包含 `aotLine`（sleep 让出 GIL 期间其它任务改行号不影响本任务）
- 生成器（aot.go）：
  - `emitStmts` 在每条语句前生成 `aotLine = <语句行号>`（语句级行号近似解释器最内层错误节点行）
  - genFunction 与 genClosureBody 生成的函数体开头生成 `aotPushFrame("名字/匿名函数", Body.Token.Line); defer aotPopFrame()`；
    genMethodBody 不压帧（解释器方法调用不压帧）
  - `throw` 语句改为 `panic(aotNewThrown(aotInspect(val)))`
- 测试/示例：`examples/aot_error_cases/error_stack_demo.chpp`、`TestAOTParityErrorStacks`（5 个子用例：嵌套函数链、匿名函数、类方法、
  throw、顶层错误；解释器 runFile 输出 + 尾行 vs AOT 二进制合并输出逐字节一致，均非零退出）
- docs/AOT.md（新增错误堆栈行）、docs/AOT_PARITY.md（新增未捕获错误行号/调用栈 ✅ 行、头部/已完成更新）、usage 同步
- 已知限制：语句级行号近似（多行表达式内部节点可能差行）；`start()` 任务错误对象仍只有消息无堆栈

### 2.5.1 细节 —— AOT：数组二元运算/拼接

- `aotAdd`：两操作数均为 `*aotArray` 时拼接为新数组（`out := make([]any, 0, len+len); append(...)`，不修改原数组）
  支持空数组、混合元素、链式 `a + [b] + [c]`、`+=` 复合赋值（aotCompoundHelper 已走 aotAdd）
- 数组 `==`：aotEqVal 身份比较（现有行为与解释器 objectsEqual 的指针相等一致，测试验证 `[1,2]==[1,2]` 为 false）
- 数组 `!=`：aotNe 在两操作数均为数组时报 `数组不支持 != 运算`（解释器 `!=` 分支位于数组分支之后）
- 数组之间 `- * / % < > <= >=`：aotSub/aotMul/aotDiv/aotMod/aotLt/aotGt/aotLe/aotGe 顶部加守卫，
  报与解释器一致的 `数组不支持 X 运算`
- `HASH + HASH` 维持 `type mismatch: HASH + HASH`（与解释器一致）
- 测试/示例：`examples/aot_array_op_demo.chpp`、`TestAOTParityArrayOperators`（拼接/空/链式/`+=`/身份 `==`/
  各错误文案/混合数组/HASH + HASH；解释器与 AOT 输出逐行一致）
- docs/AOT.md、docs/AOT_PARITY.md、usage 同步

### 2.5.1 细节 —— AOT：match 表达式分支逃逸控制流

- match 表达式分支里的 `return`/`break`/`continue` 按解释器语义产出值对象并作为 match 表达式结果：
  - 运行时新增 `aotReturnValue`/`aotBreakValue`/`aotContinueValue`、`aotNewReturnValue`/`aotNewBreakValue`/`aotNewContinueValue`、
    `aotUnwrapReturnVal`；type：RETURN_VALUE/BREAK/CONTINUE，Inspect：内层值 / break / continue
  - 生成器：`matchBranch` + `matchLoopBase` 状态；emitMatchExpr 分支以 inFunc=true、保存/设置状态发射；
    emitReturn 在分支模式下生成 `_res = aotNewReturnValue(val); return _res`（在 try 流程内则走 flow ctrl 值）；
    emitLoopJump 在分支模式且目标循环在 match 外部（loopDepth <= matchLoopBase）时产出 BREAK/CONTINUE 值并立即返回 `_res`；
    目标循环在 match 内部时仍正常 break/continue；函数/闭包/方法体生成时重置该状态
  - 返回边界解包：`retCheck` 始终 `aotUnwrapReturnVal(...)`（隐式返回值/method/init 末尾解一层 ReturnValue）；
    显式 return 走新的 `retCheckNoUnwrap`（解释器的 return 包装与边界解包互相抵消，调用者拿到原值）；
    genMethodBody 末尾也改为 `retCheck("_res")`（解释器方法 applyFunction 同样 unwrap）
  - 移除 emitMatchExpr 对 return/break/continue 的编译期拒绝；`TestAOTRejectsUnsupported` 移除该用例
- 测试/示例：`examples/aot_match_escape_demo.chpp`、`TestAOTParityMatchExprEscapes`
  （f(1)=[1,RETURN_VALUE,1]、g 直接 return match → 7、h(match 语句) → 11/99、for 内 break/continue 产出 BREAK/CONTINUE 且循环继续、
  while 内 break 值、匿名函数双包装等；解释器与 AOT 输出逐行一致）
- 顺带发现未纳入：解释器 `+` 支持数组拼接，AOT 报 `type mismatch: ARRAY + ARRAY`（后续处理）
- docs/AOT.md、docs/AOT_PARITY.md、usage 同步

### 2.5.1 细节 —— AOT：嵌套函数重载补齐（for 循环体 / 表达式位置）

- for 循环体：emitFor 在循环体发射期间压入 `aotLocalOver{env: loopEnv, names: ...}`，循环体内带类型标注的嵌套函数注册进
  每轮独立的 loop env 重载表，调用走 `aotEnvOverCall(loopEnv, ...)`（与解释器每轮 `NewEnclosedEnvironment` 一致）
- 表达式位置：`let f = fn pick(int a) {...}` 等带类型标注的命名函数字面量（let/const/return/throw 表达式里）：
  - collectNestedOver 扫描这些表达式里的命名函数字面量名（scanNamedFuncLitsCollect）；
  - emitExpr 对带 TypeHint 的命名 FunctionLiteral 生成 `aotEnvDefOverload(env, name, sig, fnv, hints, &goVar)`，
    并且**返回新闭包本身**（对齐 evalFunctionLiteral 的返回值；普通绑定只在无绑定时写入）
- 运行时：新增 `aotGILReleaseRestore()`（快照当前任务输出/取消上下文 → 解锁 → 返回恢复函数），aotBSleepCtx 改用它
  （行为与之前一致：只有持有 GIL 时让出，醒来恢复上下文）；requests/os.exec/输入等仍不让出 GIL（与解释器一致，仅 sleep/while 每 1000 轮/server.listen 让出）
- 测试/示例：`examples/aot_nested_overload_loop_demo.chpp`、`TestAOTParityNestedOverloadsLoop`（for 体内 fn 语句重载每轮、
  表达式位置双 overlapped pick、与语句形式混合、循环内 let 的 typed 重载 + float 隐式转换；解释器与 AOT 输出逐行一致）
- docs/AOT_PARITY.md（嵌套重载行去掉“for 体/表达式位置仍有限制”）、docs/AOT.md、usage 同步

### 2.5.1 细节 —— AOT：export 语句

- 支持 `export` 语句（对齐 `evalExportStatement`：就是 `Eval(Value, env)`）：
  - `export <表达式>`：求值结果成为语句结果（函数里可作隐式返回值，如 `fn f(){ export "tail" }` → "tail"）
  - `export fn f(...) {...}`：在当前 env 定义命名函数（非 typed：闭包赋给变量并 aotEnvDefine；typed：aotEnvDefOverload
    注册重载表、仅无绑定时写 store）；顶层/函数体内均可，随后按名调用
  - `export {a, b}` 名单形式：无运行时效果，返回 nil
  - `scanEnvDecls` 新增 ExportStatement 分支，用 scanNamedFuncLits 登记导出表达式里的命名函数变量
- 本地模块文件仍未支持（import 相对/绝对 .chpp 需要模块环境/缓存/循环检测等）
- 测试/示例：`examples/aot_export_demo.chpp`、`TestAOTParityExports`（export fn 加法函数、export 5/7/字符串、export 名单、
  函数内 export fn + 调用、typed 导出函数、隐式返回值；解释器与 AOT 输出逐行一致）
- docs/AOT.md、docs/AOT_PARITY.md、usage 同步

### 2.5.1 细节 —— AOT：match 表达式分支内 let/const

- 移除 `emitMatchExpr` 对分支内 let/const 的编译期拒绝（`aotMatchExprHasDecls` 检查）：
  分支语句在既有闭包中发射，声明由 `scanEnvExpr`/`scanNamedFuncLits` 预先登记到当前 env 的 Go 变量，
  `aotEnvDefine` 运行时定义在当前 env（对齐解释器 `Eval(c.Body, env)`：变量保留到 match 之后）
- 支持：分支内 `let`/`const`、嵌套 match 表达式、函数内 match 分支声明、while/for 循环内每轮重新定义、各分支值作为表达式结果
- 仍拒绝：分支内 `return`/`break`/`continue`（解释器会产出 ReturnValue/Break 对象作为分支值，语义特殊，清单单列 ❌）
- 测试/示例：`examples/aot_match_expr_demo.chpp`、`TestAOTParityMatchExprDecls`；
  `TestAOTRejectsUnsupported` 移除“match 表达式里的 let”用例（保留 return 用例）
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：ui 模块

- 支持 `import "ui"`：`reset`/`title`/`text`/`button`/`input`/`checkbox`/`slider`/`select`/`list`/`progress`/`image`/`row`/`card`/`show`/`html`
  - 运行时新增 `aotUiElement` / `aotUiState` / `uiState`、`registerElement`（Seq++ → `eN`）、`registerCallback`（Seq++ → `cb_N`）、
    `resetUI`、`aotUiModule`；HTML 渲染函数（`GetUIHTML`/`generateHTML`/`writeElement`/`escHTML`）从 `interpreter/builtin_ui.go`
    整段移植并按 `aotUiElement` 适配（输出与解释器逐字节一致，约 5KB 含内联 CSS/JS）
  - 元素方法与类型：`aotTypeName(*aotUiElement)="UI_ELEMENT"`、`aotInspect` → `<ui tag id=eN>`；
    `aotMethod` 支持 `update`/`set`（改 Text + dirty，返回元素；缺参报 `<ElemID>.update 需要一个字符串`）与 `id`，其余报 `UI 元素不支持方法 X`
  - 回调只登记 ID（宿主触发回调不属于 CLI 能力）
- 生成器：`aotImportSupported`/`aotBuiltinModule` 加入 ui
- 测试/示例：`examples/aot_ui_demo.chpp`、`TestAOTParityUIModule`（全部构造函数的 Inspect/type/ID、Seq 顺序含回调 ID、
  update/set/id、完整 HTML 输出相等、reset 后 HTML 为空、各类错误文案；解释器与 AOT 输出逐行一致）
- `TestAOTRejectsUnsupported` 移除 `import "ui"` 用例（改由 import process/ffi 等覆盖）
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：嵌套函数重载

- 支持函数/闭包/方法体内（以及同 env 的 if/while/try/block 内）带类型标注参数的命名函数语句重载，
  对齐 `evalFunctionLiteral` 的 `DefineOverload` 与 `LookupOverload`：
  - 运行时：`aotEnv.overloads map[string]map[string]*aotOverEntry`（`{fn, hints}`）；
    `aotEnvDefOverload(env, name, sig, closure, hints, &storeVar)`：按签名登记（同签名后者覆盖），
    只有名字还没有普通绑定时才写入 store（与解释器一致：后续重载不覆盖已存在绑定）；
    `aotEnvOverCall(env, name, args...)`：精确类型 > 可隐式转换（定义层排序确定）> 全 any 签名 > 普通绑定，
    都没有 → identifier not found
  - 生成器：新增 `localOver []aotLocalOver{env, names}`（genFunction/genClosureBody/genMethodBody 压栈弹栈）；
    `nestedOverNames/collectNestedOver` 递归收集函数体（进 if/while/try/transaction/match，不进 for 体与嵌套函数体）
    中带类型标注的命名函数名；emitCall 在当前函数 env 命中这些名字时生成 `aotEnvOverCall(env, "name", args...)`；
    emitStmt 的嵌套命名函数语句对带 TypeHint 的定义生成 `aotEnvDefOverload`（fn 与 C 风格语句都覆盖）
- 测试/示例：`examples/aot_nested_overload_demo.chpp`、`TestAOTParityNestedOverloads`
  （fn/C 风格、if 块内定义、精确/float 隐式转换/any、type(pick) 为 FUNCTION、函数内递归阶乘、闭包/方法体内重载、let 调用；解释器与 AOT 输出逐行一致）
- 限制：for 循环体与表达式位置的嵌套重载未覆盖（aot 仍按普通绑定/单函数处理，未静默报错，清单注明）
- 清单：原“嵌套函数体内重载 ❌”注记移除并新增嵌套函数重载 ✅ 行；AOT.md 新增行、不支持清单更新；CHANGE同步

### 2.5.1 细节 —— AOT：close() 取消 + start() 的 GIL 协作式让出

- `close(fn)` 支持（对齐 evalCloseCall）：参数个数不对 → `close() 需要一个函数参数`；参数不是函数 →
  `close() 的参数必须是函数，收到 TYPE`；运行中任务 → 置取消标志返回 1，否则返回 0
- start() 并发模型升级为解释器同款「GIL + 协作式让出」：
  - 运行时 `aotGIL` 互斥锁 + `aotGILHeld`；任务 goroutine 先拿 GIL 再跑脚本、跑完释放；
  - `while`/`for` 生成代码每 1000 轮调用 `aotLoopYield(env)`（释放并重新获取 GIL，拿到锁后按 env 恢复
    当前任务输出/取消上下文）；每轮开头检查 `aotLoopCanceled(env)`，取消时跳出循环、跳过 else、
    `_res = aotCanceledValue()`（`<canceled>`，type CANCEL，对齐解释器 cancelSignal），后续语句继续执行；
  - 生成代码里的 `sleep(...)` 调用走 `aotBSleepCtx(env, ...)`：先让出 GIL 再睡，醒来恢复上下文（任务可并行睡眠）；
  - 任务上下文放进 aotEnv（`out`/`cancel` 字段），`aotNewEnv()` 创建时从当前任务上下文复制（对齐 CopyOutputTo/CopyCancelCheckTo）；
    取消注册表 `aotCancelReg map[*aotClosure]*atomic.Bool` 供 close 识别
  - 任务内再调用 start（已持有 GIL）时走 `aotStartRunInline` 顺序执行，避免死锁
  - 生成程序导入新增 `sync/atomic`
- 未做/限制：其它阻塞内建（requests/fs/process 等）暂不让出 GIL；任务内错误对象传播细节仍不完全对齐（无堆栈行）
- 测试/示例：`examples/aot_close_demo.chpp`、`TestAOTParityCloseCancel`（while 长任务被 close 取消、close 返回 1、
  取消后 partial 结果与 type、close(42)/close()/close(f,g) 错误、任务 else 仍执行、两个 sleep 任务并行）；
  `TestAOTRejectsUnsupported` 的“close 取消”用例改为 `import "ffi"`
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：start() 任务 / prints(...) / startTime()

- `start(...)`：支持函数参数（`start(f, fn(){...})`）与调用表达式参数（`start(f(1), g(2))`，任务内延迟求值），
  返回按传入顺序的结果数组；参数错误文案对齐（`start() 至少需要一个函数或调用`、
  `start() 第 N 个参数不是函数或函数调用，收到 TYPE`、`start() 里面不能再嵌套 start()`）
- 运行时 `aotStartRun(tasks)`：每个任务在 goroutine 里执行，但用全局互斥锁 `aotTaskMu` 串行化脚本执行
  （对齐解释器 GIL 串行语义）；每个任务独立输出缓冲 `aotTaskOut`，所有任务结束后按任务顺序整段刷出到当前输出；
  每任务 `else` 在任务完成后立即执行；任务内抛错以 `*aotTaskError`（Inspect `ERROR: msg`，无堆栈行）放进结果数组
- `prints(...)`：`aotBPrints` 仅在任务输出缓冲内有效（无换行、参数间空格），任务外报 `identifier not found: prints`；
  `aotBPrint` 与 stream 输出改走 `aotOut()`（任务缓冲或 stdout）
- `startTime()` / `startTime(n)`：`aotStartTime` 对齐 evalStartTime（总耗时 / 第 n 个任务耗时，浮点秒；
  错误文案「startTime() 最多接受一个参数 / 参数必须是整数 / 没有第 N 个任务（共 M 个）」）；记录 `aotLastStartTotal`
  与 `aotLastStartPerTask`
- 生成器：emitCall 提前识别未遮蔽的 `start` 走 `emitStartCall`（自行处理参数与 else）；新增 `emitBlockClosure`
  把 else 语句块包成独立闭包；`aotSpecialBuiltins`/`aotBuiltinHelpers` 登记 prints（`prints` 不能当值）；
  生成代码里任务函数参数用 `var __st any = ...` 避免对非接口类型做断言
- 未实现（清单注明）：`close()` 取消运行中任务；任务真并行（sleep/IO 不让锁）；任务内错误对象的完整传播语义
- 测试/示例：`examples/aot_start_demo.chpp`、`TestAOTParityStartTasks`（tasks/函数参数/输出缓冲顺序/prints/
  per-task else/start else/startTime/各类错误；解释器与 AOT 输出逐行一致）
- `TestAOTRejectsUnsupported` 的“start 并发调用”用例改为 `close 取消`（仍拒绝）
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：局部作用域遮蔽用户函数名

- 解除编译期对「局部变量/参数与用户顶层函数同名」的 8 处拒绝：
  函数参数/局部 let、闭包参数/局部 let、方法参数/局部 let、for 循环体局部、catch 变量；
  顶层 `let` 与顶层函数同名仍保留拒绝（AOT 顶层变量预登记与函数提升的顺序语义与解释器不同）
- 生成器本来就在 emitExpr/emitCall 里先 lookupVar 再查 g.funcs，放开后局部变量/参数/循环变量/catch 变量/
  嵌套函数声明与顶层函数同名时按当前作用域变量解析（调用走 aotCall）
- 测试/示例：`examples/aot_funcname_shadow_demo.chpp`、`TestAOTParityFuncNameShadow`（函数内 let 局部与函数同名的
  fn 调用与变量、参数遮蔽、嵌套函数与顶层函数同名、闭包内局部、for/catch 变量同名；解释器与 AOT 输出逐行一致）
- 清单更新：原 ❌ 行拆分为“局部遮蔽函数名 ✅”与“顶层 let 与顶层函数同名 ❌”两行；AOT.md 新增“遮蔽函数名”行
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：函数隐式返回值

- 修正隐式返回值与解释器不一致的两处：`while` / `for` 循环结束时 AOT 残留循环体最后表达式的值
  （如 `for i in [1,2] { i }` 返回 2、`while` 返回条件/变量值），解释器循环结束返回 NIL（自然结束且有 else 时返回 else 分支的值）
- 生成器：`emitWhile`（有/无 else 两种形态）与 `emitFor` 在循环结束后、else 分支之前追加 `_res = nil`；
  else 分支仍正常执行并留下其最后值；break 同样返回 nil
- 验证了 if / try / match / transaction / 赋值 / let 结尾的隐式返回与解释器一致
  （`fn a(){ let x = 1 }`→nil、`if true {5}`→5、`if false {5}`→nil、match/try/transaction/赋值均一致）
- 测试/示例：`examples/aot_implicit_return_demo.chpp`、`TestAOTParityImplicitReturns`
- 清单：函数隐式返回值行改 ✅；新增 ❌ 行「变量/参数/局部变量与用户顶层函数同名（解释器允许遮蔽函数名，AOT 仍编译期拒绝）」
  并在 AOT.md 不支持清单注明
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：表达式位置的命名函数

- 支持 `fn g(...) {...}` 出现在表达式位置（`let f = fn g(n) {...}`、`print(fn g(){...})`、调用实参、函数内局部），
  对齐解释器 `evalFunctionLiteral`：求值时就地把 `g` 绑定到当前 env 并返回闭包
- 生成器：
  - 新增 `scanNamedFuncLits(expr, add)`：递归扫描表达式里的命名函数字面量并在当前 env 登记变量（不进入
    FunctionLiteral 函数体与 ForExpression.Body 的独立 env）；`scanEnvDecls` 扩展扫描 let/const 初值、return/throw 表达式，
    `scanEnvExpr` 末尾也调用它；全局/函数/闭包/方法/循环体/catch 作用域都因此自动登记
  - `emitExpr` 命名函数字面量：生成 `func() any { g = <闭包>; aotEnvDefine(env, "g", &g); return g }()`，
    闭包体按名字引用外层 Go 变量 g（递归/后续引用/重复求值覆盖均与解释器动态查找一致）
- 测试/示例：`examples/aot_named_func_expr_demo.chpp`、`TestAOTParityNamedFuncExpr`（递归阶乘、改名、print/实参位置、
  类型标注与错误文案、函数内局部递归、闭包共享变量；解释器与 AOT 输出逐行一致）
- `TestAOTRejectsUnsupported` 移除“命名函数作表达式值”用例；清单清理过时条目（while else、stream/模块状态）
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：stream 的 inputs >> 变量输入

- 支持 `inputs >> 变量`（需先 `import "stream"`），对齐解释器 `evalStreamExpression` 的 `">>"` 分支：
  - 运行时检查：stream 是否导入 → 右侧必须是变量名 → 变量已声明（env.vars）→ 变量类型约束（env.types 非空）
  - 按类型读一行（`aotReadLine` 共享 stdin 读取器）：
    int → `TrimSpace` 后 `ParseInt`，失败 `inputs >> 名字：期望整数，收到 "原始输入"`；float 同理（`期望小数`）；
    bool → `TrimSpace` 后 `true/1/yes` 为真；其余（string/any 等）→ 原始未裁剪字符串
  - 赋值走 `aotEnvAssign`（历史栈）或 traveller 的 `aotTravSet`
  - 错误文案逐条对齐：未导入、`inputs >> 右边要写变量名，不能是表达式`、`变量还没声明，请先写 let 名字 = 0`、
    `变量 名字 没有类型，请先写成 let 名字 = 0 这样带初值`
- `aotEnv` 新增 `types` 表：`aotEnvDefine` 增加可选类型参数（显式标注/函数参数 TypeHint 记录，缺省/空清空）；
  无标注非 traveller `let` 用 `aotEnvInferVarType` 按运行时初值推断（int/float/string/bool），对齐解释器 inferVarType；
  `aotEnvDefineConst` 清空类型
- 类型标注新增 `any`（let any x = ...；之前编译期拒绝）
- 生成器：`emitStreamExpr` 的 `>>` 改为 `aotStreamInputRead(名字, env, trav, &goVar)`；函数/闭包/方法参数定义、
  let 定义传递类型；未声明的名字编译期改为生成 `aotStreamInputMissing`
- 运行时新增：`aotEnvInferVarType`、`aotStreamInputRead`、`aotStreamInputParse`
- 测试：`TestAOTParityStreamInput`（自定义 stdin 注入：解释器用 SetInput、AOT 产物喂 Stdin；显式 int/float/bool/string/any、
  let 推断 int/float/string/bool、array 无类型报错、解析错误 catch、非变量右操作数、未声明变量、函数内局部变量、未导入报错）；
  `TestAOTRejectsUnsupported` 的“inputs 流输入”用例改为 `import "ui"`
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：变量/参数遮蔽内置名

- 解除编译期对「变量/参数/循环变量/catch 变量与内置函数同名」的 9 处拒绝（全局变量、函数参数、函数内局部变量、
  闭包参数、闭包局部变量、方法参数、方法局部变量、for 循环变量、catch 变量）
- 生成器本来就把变量解析放在内置之前（emitExpr / emitCall 均先 `lookupVar`），放开后：
  - `let len = fn(x){...}`、`fn g(min, max)`、`for len in [...]`、`catch (len)` 等按变量解析，调用走 `aotCall`
  - 求值器特判名（`sort`/`map`/`filter`/`forEach`/`reduce`/`find`/`start`/`close`/`startTime`/`mark`/`restore`/`diff`/
    `withSnapshot`/`Timeline` 等）被变量遮蔽后也按变量解析（解释器的特判仅在名字未定义时生效，AOT 顺序一致）
  - 未被遮蔽的内置（如 `range`）保持可用
- 测试/示例：`examples/aot_shadow_builtins_demo.chpp`、`TestAOTParityShadowBuiltins`；
  `TestAOTRejectsUnsupported` 的“变量遮蔽内置”用例改为“start 并发调用”
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：顶层函数重载

- 顶层函数重载（对齐 `evalFunctionLiteral` 的 `DefineOverload` / `LookupOverload`）：
  - 同名 `fn` 定义：带类型标注的按签名（各参数 TypeHint，未标注记 `any`）登记进重载表，同签名后者覆盖前者；
    无类型标注的定义只更新普通绑定（最后一次生效）；普通绑定 = 最后一次无类型标注定义，否则最早的有类型标注定义
  - 顶层环境（含 if/while/try 块）里调用重载名：参数先求值一次，再按
    「精确类型签名 > 可隐式转换（int→float；canConvertTo 规则同解释器）> 全 any 签名 > 普通绑定兜底」分派
  - 函数/闭包/方法/for/catch 内部环境看不到重载表（对齐 `env.HasOverloads` 只查当前 env），走普通绑定调用并做参数隐式转换/检查
  - 运行时分派辅助：`aotOverArgName`、`aotOverCanConvert`
  - 生成器：`overloads` / `overGo` / `overDisp` 表、`emitOverloadDispatchers`（每个重载名生成 `aotDispN(args []any) any`），
    所有顶层函数（含非普通绑定候选）各生成独立 Go 函数与函数值包装
- 测试/示例：`examples/aot_overload_demo.chpp`、`TestAOTParityFunctionOverloads`（精确/隐式转换/int→float/any 兜底/
  普通绑定覆盖/函数与闭包与方法与 for 内不走重载/错误文案）；`TestAOTRejectsUnsupported` 的“重载函数”用例改为 inputs 流输入用例（inputs >> x）
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：类运算符重载

- 类运算符重载（对齐解释器 `tryOperatorOverload`）：
  - 左操作数为实例且类/父类有方法 `operator<op>`（`op` ∈ `+ - * / % < <= > >=`）时，在对应二元运行时函数
    `aotAdd/aotSub/aotMul/aotDiv/aotMod/aotLt/aotLe/aotGt/aotGe` 的兜底分支（type mismatch 之前）调用
  - 运行时 `aotOperatorOverload(op, left, right)`：以 this=左操作数、首参=右操作数、super=定义类直接执行方法体；
    不检查参数个数/类型、不做参数隐式转换；继承链查找 `aotFindMethod`；`meta` 仅用于查找
  - 实测解释器对实例方法（含运算符方法）的返回类型标注不强制执行 → AOT 同样不检查（之前草稿检查过会偏离，已移除）
  - `==`/`!=`/`&&`/`||` 走原生相等/逻辑，不触发重载；`**` 写法 `fn operator**(...)` 解析器不支持
  - 无匹配方法时保持原 `type mismatch: A + B` 报错（对齐解释器默认分支）
- 测试/示例：`examples/aot_operator_overload_demo.chpp`、`TestAOTParityOperatorOverload`
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：C 风格函数返回类型标注

- C 风格带返回类型的函数声明（`int add(int a, int b) { ... }`、`float half(float x)`、`string greet(string name)`、
  `void noop()`、`any whatever()`）现在可用于 AOT（之前编译期拒绝）
- 新增生成器 `retStack`（aotRetInfo）与 `retCheck`：所有实际返回出口包装 `aotFuncResultCheck(类型, 函数名, 值)`：
  - 空返回类型 / `any`：原样返回
  - `void`：返回值非 nil → `X 声明为 void，不应有返回值`
  - 其它类型：先 `aotCoerceType` 隐式转换，再 `aotTypeOK` 检查，失败 → `X 声明返回 T，实际返回 类型名`
  （对齐解释器 applyFunction 的返回值处理；覆盖显式 return、try/catch/finally 内 return、循环内 return、末尾隐式返回值）
- 生成器：顶层函数收集与 emitClosureExpr 移除“AOT 不支持函数返回类型标注”拒绝；genFunction/genClosureBody 维护 retStack
- 运行时新增 `aotFuncResultCheck`
- 测试/示例：`examples/aot_return_type_demo.chpp`、`TestAOTParityReturnTypes`
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：server 模块

- `import "server"`：`get`/`post`/`put`/`delete`（老 API，handler 0 参数）、`getx`/`postx`/`putx`/`deletex`（handler(ctx)）、
  `route(method, path, handler)`、`routes()`（`METHOD path` 列表）、`listen(port)`、`serve(port, staticDir)`（未命中 API 走静态文件）
- 路由语义对齐：`:param` 路径参数、带 context 版本覆盖旧版本而反过来不覆盖、错误文案逐条对齐
  （server.get 需要 2 个参数（路径, 处理函数）/ 路径必须是字符串 / 处理函数必须是 fn / server.route 需要 3 个参数… 等）
- 请求上下文哈希：method/path/query/headers（键小写取首值）/params/body（1MB 上限）
- 响应规则对齐 `writeResponse`：nil→200 空；hash {status, headers, body}（字符串走 text/plain、其它 JSON 序列化、
  无 body 时只写状态码）；非 hash 走 text/plain + Inspect；handler 运行时错误→500 `ERROR: msg`
- 请求处理用互斥锁串行（对齐解释器 GIL 语义，避免并发读/写 env 的竞态）
- 生成 Go 源码新增导入 `sync`；`aotImportSupported` / `aotBuiltinModule` 加入 server
- 测试/示例：`examples/aot_server_demo.chpp`、`TestAOTParityServer`（路由注册、覆盖规则、routes 计数、参数错误文案）；
  本机另用两个进程（chpp run 与 AOT 产物）做了 10 个 HTTP 端点的实测对比：status / Content-Type / body 一致
  （已知差异：handler 抛错时 500 body 里解释器附带的 `    at 匿名函数() line N` 堆栈帧 AOT 不含）
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：requests 模块

- `import "requests"`：`get(url, headers?)`、`post(url, data?, headers?)`（哈希→JSON 并设 `Content-Type: application/json`、
  字符串原样、其他 `Inspect()`）、`put`/`delete`/`head`、`getJson(url)`、`download(url, path)`（写文件返回字节数）、`quote(s)`（URL 编码）
- 响应哈希：`status`/`ok`/`text`/`url`/`headers`（键小写，多值 `, ` 连接）；默认 `User-Agent: Chronospp/1.0`；30s 超时；
  错误文案对齐解释器（`requests 需要 URL`、`无效的 URL`、`请求失败`、`download: HTTP N` 等）
- 生成器：`aotImportSupported` 加入 requests、`aotBuiltinModule` 加入 requests；生成 Go 源码 import 增加 `bytes`/`crypto/tls`/`io`/`net/http`/`net/url`
- 运行时：`aotRequestsModule` / `aotJsonParseText`
- 测试：`TestAOTParityRequests`（进程内 httptest 服务器覆盖 GET/quote/UA、POST 哈希/字符串、PUT/DELETE/HEAD、
  getJson、二进制 download + os.readBinary、404、缺参、无效 URL）；`TestAOTRejectsUnsupported` 的 import 用例改为 process
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：stream 输出运算符 / test 模块 / assert 内置

- `import "stream"` + `prints << x` / `cout << x`：链式输出、`endl`、`flush`，输出走 `aotInspect`；
  未导入 stream / 左操作数不是 prints/cout / 非链式形式 / `inputs >>` 的错误文案对齐解释器
  （`aotStreamBadLeft` / `aotStreamBadForm` / `aotStreamPrint` / `aotStreamPrintEndl` / `aotStreamFlush` / `aotStreamSeq`）；
  `inputs >>` 编译期拒绝（需要变量类型信息）
- `import "test"`：`test.run(name, fn)` 校验参数后跳过执行、`test.skip` 返回 nil（AOT 产物不在 chpp test 运行器上下文）；
- 全局内置 `assert` / `assertEq` / `assertThrows`（之前在解释器 builtin_testing.go 的 init 里注册，AOT 缺失）：
  `aotBAssert` / `aotBAssertEq` / `aotBAssertThrows`，断言失败报「断言失败: <msg>」可被 catch，文案对齐
- 生成器：`emitStreamExpr`（InfixExpression `<<` 拦截）、`aotImportSupported` 增加 test/stream、builtin 表增加三个断言
- 测试/示例：`examples/aot_test_stream_demo.chpp`、`TestAOTParityTestStream`
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：函数参数类型标注 / 泛型函数 / transaction / 参数个数运行时错误

- 函数/闭包参数类型标注：`fn f(int a, string s)` / `fn(string s){...}` 入口做隐式转换 + 类型检查
  （运行时 `aotFuncParamCheck`，文案对齐 `checkFunctionArgs`：`X 的第 N 个参数 P 声明为 T，收到 TYPE`），失败可被 catch；
  顶层命名函数、嵌套命名函数、匿名函数/闭包都支持；方法参数类型提示早已支持
- 泛型函数 `fn id<T>(x)`：解释器忽略 `FunctionLiteral.TypeParams`（不参与求值），AOT 不再拒绝、同样忽略
- 顶层函数参数个数不匹配：由编译期错误改为运行时错误（`aotCallWrongArity`，参数先从左到右求值，文案对齐解释器，
  可被 try/catch 捕获）
- **transaction**：`emitTransactionStatement` 在进入前用 `aotEnvSnapshotMark` 记录当前 env 变量值快照，
  体内抛错（throw / 运行时错误）时 `aotEnvRestoreMark` 恢复后继续向上传播；return/break/continue 通过 try flow 穿透、
  不回滚（与解释器一致）；`scanEnvDecls`/`markTravellers` 支持 transaction 体（体在外部 env 执行）
- 运行时新增：`aotFuncParamCheck`、`aotCallWrongArity`、`aotEnvMark`/`aotEnvSnapshotMark`/`aotEnvRestoreMark`
- 测试/示例：`examples/aot_typed_transaction_demo.chpp`、`TestAOTParityTypedTransaction`；
  `TestAOTRejectsUnsupported` 的 transaction / 泛型函数用例改为重载函数 / 变量遮蔽内置
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：类 / 接口 / 实例 / 方法 / new / this / super / 泛型类

`chpp aot` 功能对齐：面向对象（class / interface）

- 运行时 `aotClass` / `aotInterface` / `aotInstance` / `aotBoundMethod` + `aotParamMeta` / `aotMethodMeta`：
  - `aotClassMake`（父类必须是类、继承环检测、implements 检查：接口不存在/不是接口/缺方法）
  - `aotInstantiate`（复制类属性到实例字段、调用 init）、`aotNewExpr`（new 泛型检查与错误文案）、
    `aotSpecializeClass`（T→实参 替换方法参数类型提示/返回类型，从 init 参数推断字段类型，类名 `Box<int>`）
  - 方法协议：方法闭包隐藏参数 `(receiver, definingClass, args...)`；`aotFindMethod` 沿继承链查找；
    `aotInvokeMethod` 对齐 `applyFunction(*object.Method)`（缺参 nil、多参忽略、参数类型只做隐式转换不报错）；
    `aotMakePubMethod` 生成 `C.m` 未绑定函数值（检查个数/类型/返回类型、void 检查）
  - `aotProperty` / `aotMethod` / `aotCall` / `aotEqVal` / `aotObjectsEqual` 支持类、接口、实例、绑定方法
  - `aotSuperLookup` / `aotSuperCall`（从定义类父类起查找；`class X has no superclass` / `superclass has no member` 等文案）、
    `aotThisGet`、`aotFieldGet` / `aotFieldSet`（字段类型检查）
- 生成器（aot.go）：
  - `emitClassLiteral`（类定义表达式：父类、接口、方法闭包、方法元信息、属性、泛型参数；类名绑定到 env）、
    `emitInterfaceLiteral`、`emitNewExpression`
  - `emitMethodClosure` / `genMethodBody`：方法体生成隐藏 this/super Go 变量（`thisStack`/`superStack`），
    嵌套闭包按词法捕获 this；支持方法参数类型提示、方法 else、方法内局部变量、traveller 标记
  - `emitExpr` 支持 ThisExpression / SuperExpression / 类 / 接口 / new；PropertyExpression 与 MethodCallExpression 处理 super
  - `emitAssign` 新增 PropertyExpression 目标（`this.x = v`、`obj.x += v`，含字段类型检查）
  - `scanEnvExpr` 收集 ClassLiteral / InterfaceLiteral 名字；移除 aotUnsupportedMethods 静态拒绝（改为按类型运行时分派）
  - **修复**：闭包体/方法体生成时重置 `g.flows` 与 `g.loopDepth`（此前 try 块内生成闭包/方法会把外层 flow 泄漏进去，
    导致 return 生成裸 `return` 而编译失败）
- 测试/示例：`examples/aot_class_demo.chpp`、`TestAOTParityClasses`（继承、super、绑定/未绑定方法、接口、
  this 闭包、方法参数类型提示、方法 else、泛型类、函数内声明类、继承环）；`TestAOTRejectsUnsupported` 的 class 用例改为泛型函数
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：模块 import（json / crypto / math / fs / os）

`chpp aot` 功能对齐：模块 import（内置模块的一部分）

- 运行时 `aotModule{name, members}`、`aotBuiltinModule(name)`；`aotTypeName` 返回 MODULE、Inspect 为 `<module 名>`；
  `aotMethod` 模块成员调用（缺成员报 `module X has no member: Y`）、`aotProperty` 模块成员/常量（函数成员包成 BUILTIN 值）
- 实现 5 个内置模块，逐条对齐解释器实现：
  - `json`：parse / stringify / pretty / valid（含 objectToGo/goToObject：整数 JSON 数转 INTEGER、hash → 对象、布尔、null→nil）
  - `crypto`：md5 / sha1 / sha256 / sha512 / hmacSha256 / base64Encode / base64Decode / hexEncode / hexDecode / randomBytes
  - `math`：sqrt/floor/ceil/sin/cos/tan/asin/acos/atan/log/log2/log10/exp/abs/pow/round/min/max/random/randInt
    + 常量 PI / E / inf；`aotToFloat` 支持数字字符串（对齐 toFloat）
  - `fs`：read/write/append/exists/isDir/size/list/mkdir/remove(递归可选)/rename/join/base/dir/ext/abs
  - `os`：readFile/writeFile/appendFile/readBinary/writeBinary/exists/remove/mkdir/listDir/join/abs/basename/dirname/
    getenv/setenv/cwd/chdir/run/exec
- 生成器：`emitStmt` 支持 ImportStatement（校验支持的内置模块、绑定变量+`aotEnvDefine`）；`scanEnvDecls` 收集 import 绑定名；
  生成程序 import 列表增加 encoding/json、crypto/*、encoding/base64、encoding/hex、path/filepath、os/exec、crypto/rand（别名 crand）
- 新增 `examples/aot_modules/demo.chpp`、`TestAOTParityModules`（放在独立目录避免 examples/math.chpp 本地模块遮蔽内置 math）
- `TestAOTRejectsUnsupported` 的 import 用例改为 `import "requests"`
- docs/AOT.md、docs/AOT_PARITY.md 同步

### 2.5.1 细节 —— AOT：时间旅行（traveller / rollback / mark-restore-diff / withSnapshot / Timeline）+ const 只读

`chpp aot` 功能对齐第 6 步：

- 运行时 `aotEnv`（vars/hist/consts）：`aotEnvDefine` / `aotEnvDefineConst` / `aotEnvAssign`（常量检查 + 旧值历史，
  上限 100 步）/ `aotEnvRollback`（`x.rollback()` 的错误文案对齐解释器）
- 生成器为每个函数/闭包/for 循环体/catch 体生成运行时 env（顶层为 `aotMainEnv`），声明登记变量指针、
  赋值走历史记录；嵌套函数绑定与顶层函数值也登记进 env，使 mark/restore/diff 与解释器一致
- `const` 重新赋值运行时检查 `cannot reassign to constant: X`（可被 catch）
- **traveller**：`let/make traveller ...`；历史按变量地址登记 `aotTravInit/aotTravSet/aotTravRollback`，
  上限 100；方法 `rollback/history/at/changes/step/reset` 与属性 `.current/.value/.history/.changes/.step`、
  字典属性代理 `d.a`；`x.rollback()` 对普通变量走环境历史
- **mark / restore / diff**：`mark([name])` → MARK（`<mark name>`），`restore(mark)`、`diff(mark)`；
  按当前 env 的已定义变量快照（数组/字典按解释器 Inspect 比较）
- **withSnapshot(targets, callback)**：数组/字典快照，回调成功或抛错都恢复；**数组快照只记长度（恢复仅截断）**、
  字典恢复全部键值对，对齐 `object.CaptureSnapshot/RestoreSnapshot`；返回值保留
- **Timeline(target)** + `commit()/undo()`（同一快照语义）
- 新增 `examples/aot_time_travel_demo.chpp`、`TestAOTParityTimeTravel`；
  `TestAOTRejectsUnsupported` 的 traveller 用例改为 transaction
- `docs/AOT.md`、`docs/AOT_PARITY.md` 同步

### 2.5.1 细节 —— AOT：闭包 / 匿名函数 / 嵌套函数 / 函数值 / 高阶方法 / 函数 else

`chpp aot` 功能对齐第 4 步：

- **闭包与函数值**：
  - 新运行时 `aotClosure`（sig/name/fn）与 `aotBuiltinFn`、`aotNewClosure`、`aotArity`、`aotCall`；
    参数个数错误文案对齐 `checkFunctionArgs`；`type()` 返回 FUNCTION / BUILTIN；`str()` 输出对齐 Inspect
  - 匿名函数 `fn(x) {...}`、嵌套命名函数（支持递归与捕获外层参数/变量）、闭包按 Go 词法捕获；
    循环体内的闭包每轮独立（对应解释器 loopEnv）
  - 顶层命名函数生成 `aotFnValN` 函数值包装；内置函数可当值（`aotBuiltinValue` → BUILTIN）
  - 函数值可存入变量、作为实参、作为返回值、被任意表达式调用
  - `fn f() {...} else {...}`：函数体（含提前 return）执行完后运行 else，不影响返回值
- **高阶方法**：数组 `map/filter/forEach/reduce/find`（方法形式）+ 全局 `map/filter/forEach/reduce/find(arr, fn)`
  + `sort(arr, cmp)` 比较器；运行时 `aotHOF` / `aotHOFGlobal` 对齐解释器实现
  - 修正：`aotCall` 错误 `not a function: TYPE`；比较器必须返回数字校验
- 新增 `examples/aot_closures_demo.chpp`、`TestAOTParityClosures`
- `TestAOTRejectsUnsupported`：移除已支持的「嵌套函数」「高阶方法」用例，改为
  「命名函数作表达式值」与「class」
- `docs/AOT.md`、`docs/AOT_PARITY.md` 同步

### 2.5.1 细节 —— AOT：大整数/大浮点、try/catch/finally/throw、match

`chpp aot` 功能对齐第 3 步：

- **大整数 `big int` / 高精度小数 `big float`**（`math/big` 运行时）：
  - 超出 int64 的整数字面量 → `BIGINT`（对齐解释器 BigIntLiteral）
  - 类型标注 `let big int` / `let big float`：隐式转换（int/float/string → BigInt/BigFloat）、零值声明、
    类型不匹配报错，对齐 `coerceToType` / `checkVarType` / `zeroValueOfType`
  - 运算 `+ - * / % == != < > <= >=` 对齐 `evalBigNumberInfixExpression`：整数↔整数得 BIGINT（`/` 截断、`%` 取余），
    含 float/big float 得 BIGFLOAT；`**` 与一元 `-` 按解释器报 unknown operator；除零/模零报错可被 catch
  - `str`/`bool`/`type`/Inspect 支持 BIGINT/BIGFLOAT
- **`try/catch/finally/throw`**：
  - `throw` 与所有运行时错误（aotFail）改为 `panic(aotThrown)`；`main` 顶层 `aotTopRecover` 兜底保持 `ERROR:` + 退出码 1
  - try 体与 catch 体在闭包里执行并用 `recover` 接住错误；catch 变量是错误消息字符串；
    catch 有独立作用域（对应 catchEnv，`let` 不泄漏）；try/finally 里的 `let` 仍归外层 env
  - finally 总执行、其错误优先、finally 里的 `return` 被忽略（只中止 finally 自身）
  - `return`/`break`/`continue` 穿过 try/finally：用控制信号变量带出闭包，finally 先执行再落地
- **`match (v) { case x: { ... } default: { ... } }`**：
  - 新运行时 `aotObjectsEqual`（严格 objectsEqual：类型必须相同，int 与 float 不相等，数组/哈希/大数字按指针）
  - 语句形式内联 if/else if 链（分支内 return/break/continue 直接生效）；表达式形式用闭包求值，
    分支内 `return`/`break`/`continue`/`let` 编译期拒绝（可用语句形式）
  - 数组 `indexOf`/`contains`、`unique` 改用 aotObjectsEqual，修正 `[1,2].contains(1.0)` 之前误判为 true 的偏差
- 新增 `examples/aot_big_demo.chpp`、`examples/aot_try_match_demo.chpp`；
  `TestAOTParityBigNumbers`、`TestAOTParityTryThrowMatch`、`aotCompareScript` 辅助函数
- `TestAOTRejectsUnsupported` / `TestAOTCommandUnsupported` 改用 `let money x = 1` 当不支持类型标注，
  并新增 match 表达式分支里 return/let 的拒绝用例
- `docs/AOT.md`、`docs/AOT_PARITY.md` 同步

### 2.5.1 细节 —— AOT：补齐全部全局内置函数、切片、while/for ... else

`chpp aot` 子集继续扩充（功能对齐第 2 步）：

- **全局内置函数全部补齐**（interpreter/builtins.go 的 30 个全局内置现在全部可用于 AOT）：
  - 新增 `pop` `shift` `unshift` `unique` `flatten` `zip` `enumerate` `sum` `product`
    `random` `sleep` `now` `elapsed` `input` `inputInt` `inputFloat`，以及 `sort(arr)` 单参数
  - `random` 用 math/rand、`sleep`/`now`/`elapsed` 用 time、`input*` 用 bufio 按行读取（含 prompt）
  - 语义逐条对齐解释器（空数组返回 nil、sum/product 的整数/浮点返回类型、unique 用值相等、zip 取最短长度等）
- **切片表达式** `a[low:upper]` / `str[low:upper]`：
  - 支持缺省边界、负索引、越界收敛，语义对齐 `evalSliceExpression`；切片赋值仍编译期报错
- **`while ... else` / `for ... else`**：
  - 循环自然结束（含零次）执行 else；`break`、`return` 跳过 else；else 里声明的变量按解释器语义归当前 env
- 生成程序的 import 列表增加 `bufio` `math/rand` `sort` `time`
- 新增 `examples/aot_builtins_demo.chpp`；
  `TestAOTParityBuiltinsSlicesLoops` 对比解释器与 AOT 输出，`TestAOTInputBuiltins` 验证输入内置函数
- `TestAOTRejectsUnsupported`：切片读取已支持，用例改为「切片赋值」；文档 `docs/AOT.md`、
  `docs/AOT_PARITY.md` 同步更新

### 2.5.1 细节 —— AOT：字典、类型标注、内置方法、功能对齐清单

`chpp aot` 子集继续扩充（对应「AOT 支持全部 Chronospp 功能」每日推进的第 1 步）：

- **字典（hash）**：`{"a": 1}` 字面量、`make dict d = {}`、下标读写（缺省 nil）、
  `len`、`for k in d`（迭代键）、`keys(d)` / `values(d)`；
  哈希键算法镜像解释器 `object.HashKey`（INTEGER/FLOAT/STRING/BOOLEAN 分桶）；
  `Inspect` 格式 `{k: v, ...}`
- **类型标注**：`let int x = ...` / `make dict d = {}` 支持 `int/float/string/bool/array/dict`，
  含隐式转换（string→int/float、int→float）与类型不匹配报错；支持零值声明 `make int x`
- **方法调用**：字符串 `length/upper/lower/trim/contains/split/replace/slice/indexOf/concat/reverse/join`、
  数组 `length/push/pop/shift/unshift/insert/removeAt/indexOf/contains/slice/concat/clear/join/reverse`、
  字典 `length/keys/values/has/remove/get` 全部通过 `aotMethod` 运行时分发；
  高阶方法 `map/filter/forEach/reduce/find` 及 traveller/UI/FFI 方法在编译期报错
- **for-in 快照**：循环开始时对数组/字符串/字典键做快照（对齐解释器），字典键不因 map 随机顺序而抖动
- 新增 `docs/AOT_PARITY.md`：逐项功能对齐清单（✅/🚧/❌）与优先顺序；docs/AOT.md 链接过去
- 新增 `examples/aot_dict_demo.chpp`；新增 `TestAOTParityDictTypesMethods` 对比解释器与 AOT 输出
- `TestAOTRejectsUnsupported` 更新：类型标注改为拒绝 `big int`、高阶方法 `map`；字典/方法调用不再拒绝

### 未发布 —— 子集 AOT：`chpp aot` 转译成 Go 并编译成原生程序（实验性）

新增命令 `chpp aot <file.chpp> [-o out] [--emit-go out.go]`：把 Chronospp 的一个
**受限子集**转译成 Go 源码，再用本机 `go build` 编译成原生可执行文件。
产物运行时不依赖 chpp 解释器，不再逐 AST 节点解释执行。

- 新增 `aot.go`（转译器 + 命令行）+ `aot_runtime.txt`（内嵌的 Go 运行时，约 600 行）
- 支持子集：int64/float64/string/bool/nil/数组、let/make/const、算术/比较/逻辑、
  if/else、while、`for x in range(...)` / 数组 / 字符串、break/continue、
  顶层命名 `fn`（含递归）、常见内置函数（print/str/int/float/len/abs/min/max/sqrt/pow/range…）
- 不支持的构造（字典、类、闭包/嵌套函数、方法调用、import、try/throw、match、
  切片、traveller/时间旅行、类型标注等）在编译期报错并给出行号，不静默降级
- 语义对齐解释器：真值规则、`&&`/`||` 不短路、int 除法取整、`1 == 1.0`、
  字符串与数字 `+` 自动拼接、字符串 `*` 重复等
- 新增 `aot_test.go`（拒绝不支持构造、生成代码结构、真实 go build + 运行、错误不产出文件）
- 实测 `scripts/aot_bench.chpp`（fib(27) + 求和 300000）：解释器 1.410s → AOT 0.070s，约 **20 倍**
- 文档：`docs/AOT.md`；`docs/FULLSTACK.md` 第 5 节补充说明

### 未发布 —— 前端（WASM）也能用 json / crypto / fs / requests

**让同一份 Chronospp 代码跑在命令行和浏览器里。**

之前 WASM 构建的模块表只有 os / math / requests / process / ffi / ui / stream / test：
`json`、`crypto`、`fs` 根本没有，浏览器里 `import "json"` 直接报
`cannot resolve import path: json`；`requests` 是一排 unavailable 的存根。

现在补齐：

| 模块 | 原生 | 浏览器/WASM | 说明 |
|---|---|---|---|
| `json` | ✅ | ✅ | 同一份实现（Go 标准库，纯计算） |
| `crypto` | ✅ | ✅ | 同一份实现 |
| `fs` | ✅ 真实磁盘 | ✅ 内存虚拟文件系统 | 接口一致；刷新即清空 |
| `requests` | ✅ 原生 HTTP | ✅ 同步 XMLHttpRequest | `get/getJson/post/put/delete/head` |

- 拆文件：`builtin_json.go`、`builtin_crypto.go`、`builtin_fs.go`（`!js`）、
  `builtin_json_helpers.go` 共享；原 `builtin_stdlib.go` 删除
- 新 `builtin_fs_js.go`：浏览器内存 VFS
- 重写 `builtin_requests_js.go`：同步 XHR，响应结构与原生一致
- `builtin_os_js.go` 注册 `json`/`crypto`/`fs`
- 新增 `scripts/wasm-smoke.chpp` + `scripts/wasm-smoke.js`（node 里跑 WASM 版冒烟）
- 新增 `wasm_build_test.go`：`go test` 时验证 WASM 可编译，有 node 就跑冒烟
- 文档：`docs/MODULES.md` 加浏览器/WASM 模块表，`docs/FULLSTACK.md` 加说明

## 2.5.0 —— 多进程验证 + 大结果集提速 4.5 倍

这一版全是性能与正确性，没有新语法。三条实测数据、一个真 bug 修复，
外加一条**自我纠正**——我之前误报了一个不存在的缺陷。

### 修掉 `ffi.str` 的 4KB 静默截断

`interpreter/builtin_ffi.go` 里 `ffi.str` 有个写死的 `maxLen := 4096`：

```go
// 修复前
maxLen := 4096     // 超过 4KB 的 C 字符串被悄悄砍断，不报错
```

超过 4KB 的 C 字符串会被砍断且**完全不报错**。用 SQLite 的
`json_group_array` 聚合 200 行数据时，实际 8796 字符只返回 4096，
`json.parse` 于是拿到半截文本报 `unexpected end of JSON input`——
排查时完全看不出是 FFI 这边截的。

改成无显式长度时渐进扩容（64 字节起步翻倍，已读部分不重复扫，
整体 O(n)），上限 64MB 防止无效指针把进程拖死。

同一份数据：修复前 `len=4096`，修复后 `len=8796`。

### 大结果集查询提速 4.5 倍

先量清楚钱花在哪一步（200 行 × 3 列，各跑 5 轮取均值）：

| 阶段 | 耗时 | 增量 | 占比 |
|---|---|---|---|
| 只调 `sqlite3_step` | 0.42 ms | — | 14% |
| + `column_text` × 600 | 1.70 ms | +1.27 ms | **43%** |
| + `ffi.str` × 600 | 2.34 ms | +0.64 ms | 22% |
| + `json.parse("{}")` × 200 | 2.97 ms | +0.63 ms | 21% |

**主因是 FFI 往返次数**：每次跨边界约 2.1 μs，600 个单元格就是 1800 次调用。
SQLite 自己的计算只占 14%。

解法是让 SQLite 自己拼 JSON，把跨边界次数从 O(行×列) 压到 O(1)：

| 方式 | 纯查询 | 端到端（真实 HTTP） |
|---|---|---|
| `query`（逐单元格） | 2.92 ms | 463 QPS |
| `queryJson`（JSON 聚合） | **0.72 ms** | **1049 QPS** |
| 提速 | **4.0x** | **2.27x** |

端到端只有 2.27x 是因为 HTTP 解析、JSON 序列化这些固定开销不受影响。
严格 A/B 交替 5 轮，两组分布完全分离（442–492 vs 924–1090）。

新增 `sqlite.queryJson(db, sql)`，200 行逐字段比对完全一致，
空结果、单行、带引号列名三种边界都验证过。

### 分页：大结果集的内存兜底

`queryJson` 会把整个结果集一次性读进内存。新增两个分页函数：

| 函数 | 适用场景 |
|---|---|
| `queryPage(db, sql, page, pageSize)` | 任意 SQL，按页取。OFFSET 成本随页码线性增长 |
| `queryAfter(db, table, keyCol, afterId, limit)` | 超大表顺序遍历，游标式，永远 O(1) |

实测 20000 行 × 3 列：

| 方式 | 耗时 | 内存峰值 |
|---|---|---|
| `queryJson` 一次性 | 157 ms | 全部 20000 行 |
| `queryAfter` 每批 2000 | 217 ms | 只有一批 2000 行 |

分页慢 38%，换来内存峰值降到 1/10。10000 行游标遍历验证：
**0 重复、0 遗漏、覆盖完整**。

### 多进程水平扩展：换 4 核后从「无效」变「有效」

上一版在 1 物理核的机器上测出「多进程无扩展甚至略降」，结论是环境不匹配。
这次换到 **4 物理核 / 4 逻辑核** 重测，结论反转：

| 进程数 | QPS | 相对 | P50 延迟 |
|---|---|---|---|
| 1 | 495 | 1x | 39.8 ms |
| 2 | 952 | 1.92x | 20.5 ms |
| 4 | 1430 | **2.89x** | 11.9 ms |

延迟随进程数线性下降，是真实的并行扩展。
4 进程拿不到 4x 是因为压测客户端自身占 CPU、SQLite 写锁争用。

### 纠正一条我自己的错误结论：`{}` 不是缺陷

之前文档里写着「空字典字面量 `{}` 被解析成 ARRAY，是语言缺陷」。
**这个判断是错的。**

`{}` 无标注时确实是空数组，但**加 `dict` 标注就是空哈希**，
而且这个机制一直都有：

```chronos
make dict d = {}      // HASH，可以 d["key"] = 1
make array a = {}     // ARRAY
make e = {}           // ARRAY（默认）
```

实测确认 `type(make dict b = {})` 返回 `HASH`，写入字符串键正常。
这个行为在 `parser/types_test.go`、`dict_literal_test.go`、
`tooling_test.go` 里都有测试保护，是有意的类型标注设计。

原计划「修掉这个歧义」是不该做的改动——会推翻已有测试保护的既定语义，
没有收益。已撤销，只在 SQLite 模块里把注释写清楚。

误判原因：写 `make d = {}` 没加标注，撞到 ARRAY 就认定是 bug，
没去查 `make dict` 这条路是否已经存在。

### 文档

`docs/MULTIPROCESS.md` 全面重写，补上：
- 4 核实测的多进程扩展数据
- FFI 成本四阶段拆解
- `queryJson` / 分页的取舍说明
- `ffi.str` 截断的完整复盘
- 关于 `{}` 的纠正

所有数字都能用 `examples/sqlite/` 里的脚本复现。

### 验证

- `go build` / `go vet` / `go test ./...` 全绿
- `test_sqlite.chpp` / `test_query_json.chpp` / `test_page.chpp` / `test_dict.chpp` 全部通过
- 完整 CRUD（增删改查 / 404）跑通

## 2.4.0 —— 多国语言 + 下载站 + Studio 联网能力

这一版主要补"给用户用的那一层"：命令行会说中英两种语言，有了正式的下载页，
Studio 缺东西能自己下载，第一次打开有引导。

### 命令行多国语言

`chpp` 的界面文字现在按系统语言自动选中文或英文，也可以用环境变量强制指定：

```bash
CHPP_LANG=zh chpp help     # 中文
CHPP_LANG=en chpp help     # 英文
```

- 新增 `i18n.go`，翻译表集中管理，加语言只需加一个 map
- 探测顺序：`CHPP_LANG` → `LANG` / `LC_ALL` / `LC_MESSAGES` → 兜底 `en`
- 命令名、参数、代码示例里的标识符一律不翻译

### README 双语

- 新增 `README.en.md`，覆盖核心特性、安装、语法速览、CLI、内置模块、已知限制
- 中文 `README.md` 顶部加语言切换
- 顺手修正版本徽章长期停留在 `2.0.0` 的问题

### GitHub Pages 下载站

- `docs/index.html`（中文）与 `docs/en.html`（英文）
- 覆盖 15 个平台产物：Windows x64/ARM64（exe/zip/msi）、Linux x64/ARM64（二进制/deb）、
  macOS Intel/Apple Silicon、Android（APK / CLI / 完整包）
- 版本号由前端调 GitHub API 动态读取，发新版不用改页面
- 页面内提示国内用户加 `https://gh-proxy.com/` 前缀加速

### Studio：缺 chpp.exe 时自动下载

- 运行 / 调试 / 编译前检查同目录有没有 `chpp.exe`，没有就自动取
- 版本号查 GitHub Releases API，下载走 gh-proxy 加速
- 下载后校验 PE 头（`MZ`），防止代理返回错误页被当成可执行文件
- 自动识别 arm64 / amd64

### Studio：更新下载加速

- 「检查更新」的二进制下载改为先走 `gh-proxy.com`，失败再回退直连
- 新增 `DownloadFileAccel()`，对 github.com / raw.githubusercontent.com 生效

### Studio：首启初始化向导

- 第一次打开时引导选择主题、字体、语言，走完写进 `settings.ini`，之后不再打扰
- 设置项新增 `theme`（深色 / 浅色）与 `firstRun`

### 修复

- **Windows 下两个测试失败**：`TestFsReadWrite` 把含反斜杠的 Windows 路径直接嵌进
  Chronospp 源码，`\U` `\A` 等被当转义序列；`TestFsPathOps` 期望的 POSIX 路径分隔符
  在 Windows 上不成立。改为平台无关写法，实现未动。
- **Studio `ShowPreferences` 控件数写错**：声明 17 个，实际只有 16 个，Windows 会多解析
  一个不存在的控件。
- **Studio `fontFamily` 保存被截断**：`fwprintf` 用 `%s` 写 `std::wstring`，MinGW 下
  按单字节读取，`"Consolas"` 存成 `"C"`。改用 `%ls`。

### 已知限制

- `studio_gtk.cpp`（Linux / GTK3 版）**尚未同步**上面三项 Studio 新功能，
  因为开发机上没有 GTK3 环境，无法编译验证。

## 2.3.0 —— 并发安全（GIL）+ 手机端交互输入

这一版把解释器从"能跑"推到"能上生产后端"的关键一步：
用 GIL 彻底消除并发数据竞争，手机端 `input()` 改成网页内输入框。

### 并发安全：GIL（全局解释器锁）

`start()` 的多个任务共享全局变量和哈希，之前会直接触发
Go 运行时的 `fatal error: concurrent map writes` 让进程崩溃
（脚本层 try/catch 救不了 runtime 级 fatal）。

现在采用和 CPython 同思路的 GIL：

- 同一时刻只有一个任务执行脚本代码 → 共享状态天然安全
- 阻塞操作（`sleep` / 网络 / 文件）让出 GIL → IO 并行保留
- CPU 密集循环每 1000 轮让出一次 → `close()` 能及时插入取消

实测：

```
8 任务 × 200 次并发写：counter = 1600（精确，无丢更新）
4 × sleep(0.5) 并行：总耗时 0.50s（非 2.0s）
单任务性能：0.30s（无回归）
```

走过的弯路（记录在 DEVELOPMENT.md，避免重走）：
语句级全局锁因取 goroutine ID（runtime.Stack ~7µs）慢 580 倍；
细粒度锁挡不住 `counter = counter + 1` 的读-改-写丢失更新。
最终 GIL 兼顾安全与并行。

### 手机端：网页内输入框

IDE 和打包 APK 的 `input()` 不再弹原生对话框，改成网页内输入框
（像电脑一样在下方打字、点发送），输入内容回显到输出区。

- `runJS` 异步化：立即返回，脚本在后台 goroutine 跑，
  等输入时 JS 事件循环自由
- `chronosInputReady` 把输入值送回 WASM
- 流式输出 `chronosStream`：提示字实时显示
- 修复全屏"正在启动"遮罩不消失的问题
- **修复打包产物不更新 WASM**：`rewriteTemplate` 现在会用当前
  `chronos.wasm` / `wasm_exec.js` 替换 template.apk 里的旧版

### 哈希新增方法

- `h.remove(k)`：删键，返回是否删掉了
- `h.get(k, default)`：取值，不存在返回默认值

### Bug 修复

- `if/elif/else` 分支不互斥（parser 漏了 `elif`，导致 else 独立执行）

## 2.2.0 —— 切片语法 + 两个 bug 修复

给语言加上原生的切片表达式 `a[lower:upper]`，语义与 Python 一致。
同时修掉两个真实 bug：`if/elif/else` 分支不互斥，以及 Android IDE 里
交互式脚本看不到输入提示。

### 新增：切片表达式

字符串和数组都支持：

```chronos
make s = "abcdef"
print(s[1:3])      // bc      下界 1，上界 3（不含）
print(s[1:])       // bcdef   上界省略 → 到末尾
print(s[:3])       // abc     下界省略 → 从开头
print(s[:])        // abcdef  全部
print(s[-2:])      // ef      负数从末尾算
print(s[1:100])    // bcdef   越界自动收敛，不报错

make a = [1, 2, 3, 4, 5]
print(a[1:3])      // [2, 3]
print(a[-2:])      // [4, 5]
```

规则：

- 下界缺省为 `0`，上界缺省为长度
- 负数从末尾算
- 越界自动收敛到合法范围，不报错
- 字符串按 **rune** 计数，中文安全（`"你好世界"[0:2]` → `"你好"`）
- 切片结果是副本，修改原数组不影响已切出的切片
- 边界必须是整数，否则报错

`s.slice(1, 3)` 方法写法仍然可用，两种写法等价。

### 修复：`if` / `elif` / `else` 分支不互斥（重要）

**症状**：

```chronos
make c = "1"
if c == "1" { print("匹配1") }
elif c == "2" { print("匹配2") }
else { print("无效选择") }
```

会**同时**打印「匹配1」和「无效选择」。

**根因**：`parser.parseIfExpression` 只检查 `peekTokenIs(token.ELSE)`，
没检查 `token.ELIF`。于是 `if/elif/else` 链里的 `elif` 没被挂到同一个
`IfExpression` 上——它变成了独立的第二个 `if`，`else` 变成了独立的第三个语句。

**修复**：`parseIfExpression` 改为同时处理 `elif` 和 `else` 两个平级分支，
`elif` 走递归，整条链最多只有一个最终 `else`。

新增 `interpreter/elif_test.go`（14 个用例）覆盖多级 elif、`else if`、
嵌套 if、无 else 等情况。

### 修复：Android IDE 里交互式脚本看不到输入提示

**症状**：在 IDE 里运行带 `input()` 的交互脚本（如菜单程序），
输出区一片空白或反复打印「无效选择」，看不到任何提示字。

**根因**（两个叠加）：

1. `wasm_main.go` 的 `execute()` 用 `bytes.Buffer` 收集**全部** `print`，
   脚本跑完才一次性返回。脚本卡在 `input()` 时，提示字躺在没 flush 的
   buffer 里，用户根本看不到。
2. `input()` 在 WASM 端走浏览器原生 `prompt()`，WebView 里表现不稳定。

**修复**：

- 输出改为**流式推送**：新增 `streamWriter`，每次 `Write` 调 JS 的
  `chronosStream(text)`，前端实时追加到输出区。
- `input()` 的提示字也经 `chronosStream` 推给输出区
  （`ReadInput` 在 `inputFunc != nil` 时不会自己打印 prompt）。
- `index.html` 与 `runtime-index.html` 都定义了 `window.chronosStream`。

> **技术约束**：JS 调 Go 是同步的，Go 内部再调 JS 也是同步的。
> Go 侧一旦挂起等待（channel），JS 事件循环会被冻结，
> 用户输入的按键事件永远派发不到，Go 运行时判定死锁并退出。
> 所以 WASM 端的 `input()` **必须**用同步返回的 `prompt()`，
> 不能改成「Go 挂起 + JS 异步送值」。详见 `DEVELOPMENT.md` §11.1。

### 修复：文档里的方法误分类

`upper` / `trim` / `indexOf` / `slice` 等是**字符串方法**而非全局函数，
按全局函数写会报 `identifier not found`。已在 README 与
`DEVELOPMENT.md` 中明确区分「全局内置函数」与「字符串/数组方法」。

同样，`has` 是**哈希方法**，要写 `accounts.has(name)` 而不是 `has(accounts, name)`。

### 文档：补上三个隐性语言规则

在 README 与 `DEVELOPMENT.md` 中明确标注：

- **`{}` 是空数组不是空哈希** —— 要空字典必须写 `make dict d = {}`，
  否则 `d["k"] = v` 会报 `array index must be integer`
- **`from` 是保留字** —— 不能当参数名（`import "x" from "y"` 用到它）
- **`has` 是哈希方法** —— 不是全局函数

并新增 `interpreter/dict_literal_test.go`（12 个用例）把这些规则固化成回归测试，
含一个完整的「模拟支付系统」流程测试。

### 其它

- 新增 `DEVELOPMENT.md`：项目开发手册，
  汇总架构、语法、工具链、构建发布流程与踩坑清单。

---

## 2.0.0 —— 正式成熟

这是 Chronospp 的第一个「能用在工作里」的版本。语言本身补完，工具链从
「能跑脚本」延伸到「能写、能测、能查、能发」。

### 新增：7 个开发工具

**`chpp test` —— 内置测试框架**

不用写 Go 测试，直接在脚本里测：

```chronos
import "test"

test.run("加法正确", fn() {
    assertEq(add(1, 2), 3)
})

test.run("会抛错的情况", fn() {
    assertThrows(fn() { throw "boom" })
})

test.skip("暂不测这个")
```

```bash
$ chpp test src/
✓ 加法正确（0.01ms）
✗ 边界值
    期望 4，实际 3
2 个通过，1 个失败
```

断言函数：`assert(条件)`、`assertEq(实际, 期望)`、`assertThrows(fn)`、`test.skip(名称)`。

**`chpp lint` —— 静态检查**

```
⚠ 第 16 行：变量 unused 定义了但没有使用
⚠ 第 13 行：这行代码永远执行不到（前面第 12 行已 return）
⚠ 第 5 行：函数 manyArgs 有 6 个参数，调用时容易搞混顺序
ℹ 第 9 行：函数 empty 是空的
✗ 第 1 行：函数 badRec 递归调用自己，但没看到明确的退出条件
```

`--strict` 把警告也算失败。

**`chpp fmt` —— 格式化**

```bash
chpp fmt src/ -w        # 就地格式化
chpp fmt src/ --check   # 只检查（需格式化时退出码 1）
```

格式化是**幂等**的：跑一次和跑两次结果相同。

**`chpp doc` —— 从注释生成文档**

```chronos
/// 计算两个数的和
/// @param a 第一个加数
/// @param b 第二个加数
/// @return 两数之和
fn add(a, b) { return a + b }
```

```bash
chpp doc src/ > API.md       # Markdown
chpp doc src/ --json        # JSON，接其它工具
```

支持 `@param` / `@return` / `@example`（多行）/ `@deprecated`。

**`chpp bench` —— 基准对比**

```bash
$ chpp bench impl_a.chpp impl_b.chpp -n 20

脚本                     平均耗时      最快        倍数
impl_b.chpp                 7.7µs      2.5µs  1.00×（基准）
impl_a.chpp              209.52ms   175.77ms  27077.38× 慢

impl_b.chpp 比 impl_a.chpp 快 27077.4 倍 ✓
```

自动去掉首尾 10% 的抖动值，波动超 30% 会提示结果可能不准。

**`chpp check-upgrade` —— 升级前兼容性检查**

```bash
$ chpp check-upgrade src/

app.chpp
  ⚠ let 关键字（第 1 行，自 1.8.0 起）
     → 改用 make，let 只是兼容保留
  ✗ make 无类型标注且未赋初值（第 3 行，自 1.9.0 起）
     → 必须先声明类型，比如 make int x
```

**`chpp pack-standalone` —— 真·单文件打包**

```bash
$ chpp pack-standalone app.chpp -o app

✓ 已打包: app
  依赖:   2 个文件
          mid.chpp
          base.chpp
```

和 `chpp build` 的区别：build 只嵌主脚本，import 的文件还得在；
pack-standalone 递归收集所有依赖，拷到任何机器都能直接跑（已验证）。

### 新增：`server` 模块

能写 HTTP 服务了：

```chronos
import "server"

server.get("/api/users", fn() {
    return "users: alice, bob"
})

server.post("/api/echo", fn() { return "posted" })

server.listen(8080)
```

方法不匹配返回 405，处理函数抛错返回 500。

### 新增：`repl --save`

```bash
$ chpp repl --save session.chpp
chronos> make x = 10
chronos> x * 2
20
chronos> save
已保存 2 条语句到 session.chpp
```

保存的文件可以直接 `chpp run`。

### 新增：行级性能剖析

`--profile` 以前只到函数级，现在能定位到具体哪一行：

```bash
$ chpp run --profile app.chpp

最慢的行：
  第 16 行  142.7ms  32.0%  执行 300000 次  █████
  第 15 行  131.2ms  29.4%  执行 300000 次  ████
```

没有函数调用的纯顶层脚本也会显示行级数据。

### 语言补完（1.9.2 起累计）

- 5 个字符串方法：`slice` / `indexOf` / `concat` / `reverse` / `join`（rune 安全）
- 6 个数组函数：`unique` / `flatten` / `zip` / `enumerate` / `sum` / `product`
- `bool()` 真值转换
- 泛型函数参数 `fn f<T>(...)`
- `traveller` 的 `.history` / `.current` / `.steps` / `.changes` 可用

### 命令总览（17 个）

```
运行      run / build / pack-standalone / serve / upgrade
包管理    install / uninstall / list / search / info / freeze / pack
工程      impact / record / replay / profile / migrate / deps
开发      explain / diff / watch / stats / test / lint / fmt / doc / bench
检查      check-upgrade / deps --health
```

## 1.9.2

### 新增：5 个字符串方法

以前字符串只有 `length/upper/lower/trim/contains/split/replace`，
现在补齐了常用的几个，且全部按**字符**（rune）处理，中文安全：

```chronos
"abcdef".slice(1, 3)      // "bc"
"abcdef".slice(-3, -1)    // "de"（负索引从末尾算）
"abcdef".indexOf("cd")    // 2（找不到返回 -1）
"ab".concat("cd", 123)    // "abcdef123"（非字符串自动转文本）
"abcdef".reverse()        // "fedcba"
"你好世界".reverse()       // "界世好你"
"abc".join("-")           // "a-b-c"
```

### 新增：6 个数组函数

```chronos
unique({1,2,2,3})              // [1, 2, 3]
flatten({{1,2},{3,4}})         // [1, 2, 3, 4]
zip({1,2}, {"a","b"})          // [[1, a], [2, b]]
enumerate({"x","y"})           // [[0, x], [1, y]]
enumerate({"x"}, 10)           // [[10, x]]（起始下标可指定）
sum({1,2,3,4})                 // 10
product({1,2,3,4})             // 24
```

`sum` / `product` 自动处理整数与浮点。

### 新增：`bool()` 转换

```chronos
bool(0)      // false
bool(1)      // true
bool("")     // false
bool("x")    // true
bool({})     // false（空列表/空字典为假）
```

### 新增：泛型函数参数

以前 `FunctionLiteral` 有 `TypeParams` 字段，但解析器从没填过。

```chronos
fn maxOf<T>(a, b) {
    if a > b { return a }
    return b
}
fn pair<T, U>(a, b) { return a + b }
```

解析时用「`<` 后面必须紧跟 `标识符[, 标识符]* > (`」判定，
所以 `fn f(a) { if a < 3 ... }` 这种比较不会误判成泛型。

### 修复：`traveller` 的内省属性全部失效

`counter.history` 报 `property access not supported on INTEGER`。

原因：`evalIdentifier` 读 traveller 变量时会**透明解包**成当前值，
属性访问拿到的已经是整数，自然没有 `.history`。

修法：在 `evalPropertyExpression` 里先看原始绑定，是 Traveller 就直接处理：

```chronos
let traveller c = 0
c = 5
c = 10

c.current        // 10
c.history        // [0, 5]        赋值前的历史值
c.changes        // [[0,5],[5,10]] 每步变化
c.step           // 2             改动次数
c.rollback()     // 时间旅行仍然可用
```

其他属性会代理到当前值上，`c.name` 之于 `c` 是字典时依然能取。

### 新增：Android 原生可执行文件

新增一个构建目标 `GOOS=android GOARCH=arm64`，产出**不依赖 proot/termux**
的 Android 原生二进制，普通权限即可运行：

```
/data/local/tmp/chpp-tools/chpp run 脚本.chpp
```

CI 里加了对应的 `build-android-bin` job，发布时打包成
`chpp-android-1.9.2.tar.gz`（含安装脚本和说明）。

ffi 模块在 Android 上不可用（该平台 purego 需要 cgo），
已加 `builtin_ffi_android.go` 提供明确报错的空实现。

## 1.9.1

### 修复：安卓 / WASM 端 `import "stream"` 报错

```
ERROR: cannot resolve import path: stream
```

`stream` 模块原先只注册在 `builtin_os.go`（带 `//go:build !js`），
而 WASM 构建走的是 `builtin_os_js.go`，那张注册表里没有它。
结果 dataflow 语法（`prints <<` / `inputs >>`）在安卓 IDE 和浏览器里完全不可用，
本机命令行却正常。

修法：把 `newStreamModule` 移到无构建约束的 `builtin_stream.go`，
并在 WASM 注册表里补上。这个模块只放一个布尔标记，不依赖文件系统或子进程，
本就该两端通用。

## 1.9.0

### 修复：`make int d` 先声明后赋值

无初始值的声明以前会解析失败，现在支持：

```chronos
make int d
inputs >> d          // 从标准输入读入，写进已声明类型的变量
prints << d * 2
```

变量按类型**零值**初始化（`int`→0、`string`→""、`bool`→false、`array`→[]、`dict`→{}）。

同时修了一个连带 bug：`make int d` 后面紧跟的标识符会被误当成类型词吃掉，
导致下一条语句解析错乱。现在类型词只在同一行内收集。

### 修复：多词返回类型的 C++ 风格函数

```chronos
big int factorial(int n) {      // 以前报 expected (
    if n <= 1 { return 1 }
    return n * factorial(n - 1)
}

long long double_it(int x) { return x * 2 }
```

`big int`、`long long`、`big float` 这类多词返回类型现在能正确识别。

### 修复：`make dict d = {}` 造空字典

`{}` 的字面量默认是空列表，但写了 `dict` 标注时应造空字典：

```chronos
make e = {}              // ARRAY
make dict d = {}         // HASH
make dict m = {"a": 1}   // HASH
```

类型别名：`map`/`hash`/`object` → dict，`list`/`arr` → array。

### 新增：九个工程化工具

面向日常开发的命令，全部内置、零外部依赖：

| 命令 | 作用 |
|------|------|
| `chpp impact <file:line>` | 改这行会影响哪些调用方和测试 |
| `chpp record` / `replay` | 录制运行，确定性复现偶发 bug |
| `chpp run --profile` | 函数耗时剖析，找出真正瓶颈 |
| `chpp migrate --check` | SQL 迁移脚本风险检查 |
| `chpp deps --health` | 依赖健康度评分 |
| `chpp explain <file>` | 把代码翻译成中文说明 |
| `chpp diff <old> <new>` | 两个版本的语义对比 |
| `chpp watch <file>` | 保存即重新运行 |
| `chpp stats <dir>` | 代码统计、圈复杂度、重复检测 |

详见 [TOOLS.md](TOOLS.md)。

### 修复：`random()` / `now()` 可录制

新增 `EnableRecordHooks` 钩子，`record`/`replay` 据此实现确定性回放。

---

## 1.8.0

### 新增：`make` 声明变量

```chronos
make x = 42              // 推荐写法
make int x = 7           // 带类型标注
make string s = "hi"
```

`let` 保留兼容。

### 新增：big int / big float 任意精度类型

语言内置，不需要 import。

```chronos
make big int x = 123456789012345678901234567890
make big float f = 3.14159265358979323846
make long z = 42                // 等价 big int
make long double d = 3.14       // 等价 big float
make big big int y = 999...     // 等价 big int（替代 long long）
```

算术用 `math/big` 精确运算，不溢出。超出 int64 的字面量自动升级为 BigInt。

### 新增：`string()` 函数

`str()` 的别名，两种写法都支持。

### 改进：列表字面量改为 `{}`

```chronos
make a = {1, 2, 3}       // 新写法
make a = [1, 2, 3]       // 旧写法兼容
make h = {"x": 1}        // 字典用 key:value 自动区分
```

### 改进：`prints <<` / `inputs >>` 移入 stream 模块

需要先 `import "stream"` 才能使用，未导入时报错提示。

### 修复

- `fn` 函数参数的类型注解解析失败（如 `fn DTOB(int d)`）
- 复合类型参数（`big int n`、`long long n`）现在也支持

---

## 1.7.1

### 新增：箭头函数

```chronos
let double = x => x * 2
let add = (a, b) => a + b
let greet = () => "hi"

map(nums, x => x * x)                 // [1, 4, 9, 16, 25]
sort(arr, (a, b) => a - b)            // 升序
nums |> map(x => x + 10) |> filter(x => x > 12)
```

函数体可以是单表达式，也可以是代码块：

```chronos
let abs = x => {
    if x < 0 { return -x }
    return x
}
```

解析阶段降级成普通函数字面量，运行时不新增任何东西。

### 改进：类字段误用的提示

类方法里忘了写 `this.`，之前只报：

```
ERROR: identifier not found: x
```

现在会指出具体问题：

```
ERROR: identifier not found: x（类 Point 的字段，这里要写 this.x）
ERROR: identifier not found: bark（类 Dog 的方法，这里要写 this.bark()）
```

### 修复

- **Win32 编辑器输出面板白底**：只读 EDIT 控件发的是 `WM_CTLCOLORSTATIC`
  而不是 `WM_CTLCOLOREDIT`，之前只处理了后者，所以深色界面下底部是
  一大块刺眼的白色。已补上处理，改成深色底。
- **Win32 编辑器布局**：输出面板原来从 `x = 0` 铺满整个窗口宽度，
  会盖住左侧栏。改成从侧栏右边开始，并与编辑区左边界对齐；
  窗口变矮时优先收缩输出面板，保证编辑区不被挤没。

---

## 1.7.0

### 新增：调试器

```
chpp run --debug script.chpp              # 从第一行开始单步
chpp run --debug --break 5,12 script.chpp # 预设断点
```

命令：`c` 继续 / `n` 单步跳过 / `s` 单步进入 / `o` 执行到返回 /
`bt` 调用栈 / `l` 列变量 / `p <名字>` 查变量 / `b <行号>` 设断点 / `q` 停止

也给嵌入式场景留了 API：

```go
dbg := interpreter.NewDebugger()
dbg.SetBreakpoint(5)
dbg.OnPause = func(d *interpreter.Debugger, env *object.Environment) { ... }
interpreter.AttachDebugger(dbg)
interpreter.Eval(prog, env)
```

没挂调试器时零开销（`Eval` 入口一次 nil 判断）。

### 新增：标准库模块

**json** — `parse` / `stringify` / `pretty` / `valid`

比原有纯脚本实现完整（补了 `pretty` 和 `valid`），用 Go 标准库，快很多。

**fs** — 文件与路径操作

```chronos
fs.read / write / append / exists / isDir / size / list
fs.mkdir / remove(可递归) / rename
fs.join / base / dir / ext / abs
```

**crypto** — 哈希与编码

```chronos
crypto.md5 / sha1 / sha256 / sha512 / hmacSha256
crypto.base64Encode / base64Decode / hexEncode / hexDecode
crypto.randomBytes
```

### 新增：字符串插值

```chronos
let name = "世界"
print("你好，${name}！")        // 你好，世界！
print("计算：${n * 2 + 8}")     // 计算：92
print("字典：${d["k"]}")        // 字典：v
```

- 插值内支持任意表达式，包括嵌套引号
- 单引号字符串不插值，适合写正则和模板
- `\${` 转义成字面量

### 新增：Studio 集成调试器

按 **F6** 启动，工具条提供继续 / 单步 / 进入 / 跳出 / 调用栈 / 变量 / 停止。
快捷键：F6 启动、F7 单步、F8 进入。

GTK 和 Win32 两个版本都支持。

### 改进：REPL

- 历史记录（上下键）
- Tab 补全（变量名、关键字、内置函数）
- 行编辑（Ctrl+A/E/U/K/L/C、Home/End/Delete）
- 支持中文输入

### 改进：包管理

- 组合版本约束：`>=1.0.0 <2.0.0`（与）、`||`（或）、`!=`
- 依赖冲突检测：安装前发现同一依赖被要求不兼容区间

### 改进：并发输出

`start()` 的多个任务同时 `print` 时，输出按传入顺序整段排列，不再交错：

```chronos
start(emit("A",3), emit("B",3), emit("C",3))
// A0 A1 A2 B0 B1 B2 C0 C1 C2  ← 稳定
```

### 性能

在 Linux 2 核机器实测（5 次取中位数）：

| 基准 | 优化前 | 优化后 | 提升 |
|------|--------|--------|------|
| for range 循环 | 76.0ms | 48.7ms | **-36%** |
| 函数调用 fib(15) | 19.6ms | 12.4ms | **-37%** |
| 赋值 | 15.1µs | 11.6µs | **-23%** |

来源：Environment 惰性分配、赋值路径合并查找、小整数缓存、GOGC 调优。

### 修复

- **导入优先级**：原来 `~/.chronos/packages` 里的包会遮蔽内置模块，
  导致装了旧的 json 包后内置完整版永远不生效。改为 本地文件 → 内置 → 第三方包。
- **Win32 括号匹配**：补齐（GTK 版早就有）
- **build.sh**：缺 `-lwinhttp -lurlmon`，之前直接链接失败
- **错误堆栈**：出错时显示行号和完整调用链

```
ERROR: division by zero (line 3)
    at c() line 3
    at b() line 2
    at a() line 1
```

---

## 1.6.0

- `start()` 并发：整体 else、单任务 else、`fn f() else {}`
- 计时：`startTime()`、`sleep()`、`now()`、`elapsed()`
- 取消：`close(fn)`
- range 惰性迭代

## 1.5.x

- 编辑器增强：多标签、文件树、查找替换、错误定位、括号匹配、补全
- Android IDE 虚拟文件系统
- C++ 风格函数与类型

## 1.0.0

首个正式版本。
