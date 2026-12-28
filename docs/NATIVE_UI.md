# 原生窗口 / WebView UI 库设计（草案）

状态：2026-12-27 立项，应用开发暂停，先完成本库。

## 当前进度（2026-12-27）

- 已完成 Windows 原型验证：`ChmStudio.exe`（WinForms + WebView2）能创建真实原生窗口并加载 chm-studio 的 Apple Design UI。
- 环境事实：本机 Edge 使用 `C:\Program Files (x86)\Microsoft\EdgeCore\159.0.4402.78`，WebView2 固定运行时位于
  `EdgeCore\Optimized`；`CoreWebView2Environment.CreateAsync(null, ...)` 找不到默认运行时，传入 EdgeCore 目录后成功。
- WebView2 SDK 使用 NuGet `Microsoft.Web.WebView2` 1.0.4443.33；需要随宿主分发
  `Microsoft.Web.WebView2.Core.dll`、`Microsoft.Web.WebView2.WinForms.dll`、`WebView2Loader.dll`。
- 本机 `%LOCALAPPDATA%` 不可写时，WebView2 用户数据目录回退到应用目录 `.webview2`；正式库应优先使用可写的 LocalAppData，
  并允许环境变量覆盖。
- 该原型目前仍在应用目录 `chronospp-apps/chm-studio/native/ChmStudioWindow.cs`，只负责启动现有 `chm-studio.exe` 并加载 UI；
  还不是 Chronospp 的 `window` 模块。下一步是抽出通用宿主协议（JSON lines）与 `window` 模块三端实现。
- 已给原型加上 WebView2 消息桥与 `FolderBrowserDialog`：页面发送 `{type:"pickFolder"}`，宿主弹出资源管理器目录选择，
  通过 `pickFolderResult` 返回路径；chm-studio 的默认版和 Apple Design 版都已加入“选择目录”按钮。
- 2026-12-27 01:14：新增通用宿主 `nativeui/windows/ChronosWebView.cs` → `nativeui/windows/bin/chronos-webview.exe`；
  支持 `--title/--width/--height/--url/--html-file/--eval-js`（可重复）/`--pick-folder/--pick-file`，`CHRONOS_WEBVIEW_BROWSER`、`CHRONOS_WEBVIEW_DATA`、
  `CHRONOS_WEBVIEW_AUTO_CLOSE_MS`、`CHRONOS_WEBVIEW_EVAL_OUT`、`CHRONOS_WEBVIEW_MESSAGES_OUT`、`CHRONOS_WEBVIEW_MESSAGES_STDOUT`、`CHRONOS_WEBVIEW_CONTROL_OUT`、`CHRONOS_WEBVIEW_PICKER_TEST`、`CHRONOS_WEBVIEW_PICKER_CANCEL`、`CHRONOS_WEBVIEW_PICKER_FILE_TEST`、`CHRONOS_WEBVIEW_PICKER_FILE_CANCEL`、`CHRONOS_WEBVIEW_LOG`。已实测 HTML 文件与 file:// URL 导航成功。
  宿主用 `nativeui/windows/build.ps1` 构建（`bin/` 是构建产物与 WebView2 运行时数据，已加入 `.gitignore`）。
- 三端已加入 `import "window"` 的最小 `window.open(title, width, height, url)`（解释器、Go AOT、CBE），
  通过 `CHRONOS_WEBVIEW_HOST` 指定宿主；示例 `examples/cbe/window_open.chpp`，测试
  `TestCBackendWindowOpenExample`、`TestAOTParityWindowOpenCBEExample`；参数校验与宿主启动失败示例
  `examples/cbe/window_errors.chpp`，测试 `TestCBackendWindowErrorsExample`、`TestAOTParityWindowErrorsCBEExample`。
  宿主覆盖 Windows、Linux；Android WebView 宿主 APK（Activity + 系统 WebView + JS 接口桥）与启动包装器
  `nativeui/android/host` 已实现，解释器/AOT/CBE 通过 `CHRONOS_WEBVIEW_HOST` 指向包装器接入（设备端待验证）。
- 三端新增 `window.openFile(title, width, height, path)` 与 `window.openHtml(title, width, height, html)`：
  `openFile` 直接把本地 HTML 文件交给宿主（`--html-file`，宿主以 file:// 方式导航，保留相对 CSS/JS/图片路径解析）；
  `openHtml` 先把内联 HTML 写入 UTF-8 临时文件再加载（临时文件不在原页面目录，内联 HTML 的相对资源请改用
  `openFile` 或绝对地址），
  宿主关闭后清理临时文件。示例 `examples/cbe/window_html.chpp`、`examples/cbe/window_html_errors.chpp`、
  `examples/window_demo.html`，测试 `TestCBackendWindowHtmlExample`、`TestCBackendWindowHtmlErrorsExample`、
  `TestAOTParityWindowHtmlCBEExample`、`TestAOTParityWindowHtmlErrorsCBEExample`。
  宿主对 HTML 读取失败返回固定错误 `chronos-webview: cannot read HTML file: <path>`，三端错误文案一致。
- 三端新增 `window.create(title, width, height)` 句柄式 API：返回的窗口句柄提供 `loadUrl`/`loadHtml`/`loadFile`/
  `setTitle`/`setSize`/`eval`/`onMessage`/`emit`/`onEvent`/`run`/`show`/`close`/`minimize`/`maximize`/`restore`/`hide` 方法，默认内容为 `about:blank`；
  `setTitle`/`setSize` 在 `run()` 前设置下次窗口参数，在 `run()`/`show()` 期间则通过控制文件实时修改当前窗口；加载状态可复用。
  句柄当前以模块值承载（`type(win) == "MODULE"`、`str(win) == "<module window-handle>"`），后续 JS 桥接/专用类型再替换。
  示例 `examples/cbe/window_handle.chpp`、`examples/cbe/window_handle_errors.chpp`，测试
  `TestCBackendWindowHandleExample`、`TestCBackendWindowHandleErrorsExample`、
  `TestAOTParityWindowHandleCBEExample`、`TestAOTParityWindowHandleErrorsCBEExample`。
- 三端新增句柄方法 `win.eval(js)`：按调用顺序记录脚本，`run()` 通过 `--eval-js` 传给宿主；宿主在页面导航完成后
  依次 `ExecuteScriptAsync`，把 JSON 结果写入 `CHRONOS_WEBVIEW_EVAL_OUT`（多脚本换行分隔），再开始自动关闭计时；
  同时保留 Load 计时兜底，`about:blank` 等不触发导航完成事件时仍会自动关闭。
  示例 `examples/cbe/window_eval.chpp`，测试 `TestCBackendWindowEvalExample`、`TestAOTParityWindowEvalCBEExample`。
  同时修复两个 CBE Windows 问题：`_spawnvp` 参数未按 Windows 规则加引号（含空格标题/JS 脚本被拆成多个参数）、
  临时 HTML 文件扩展名为 `.tmp` 导致 WebView2 不按 HTML 解析；现在临时文件改为 `.html`。
- 三端新增 `window.pickFolder()`：启动宿主 `--pick-folder` 模式，宿主弹出 `FolderBrowserDialog`，把选中路径以
  UTF-8 写到 stdout；取消返回 nil。示例 `examples/cbe/window_pick_folder.chpp`，测试
  `TestCBackendWindowPickFolderExample`、`TestCBackendWindowPickFolderCancelExample`、
  `TestAOTParityWindowPickFolderCBEExample`、`TestAOTParityWindowPickFolderCancelCBEExample`。
  测试环境可用 `CHRONOS_WEBVIEW_PICKER_TEST=<路径>` 跳过对话框，或用 `CHRONOS_WEBVIEW_PICKER_CANCEL=1` 模拟取消。
- 三端新增句柄方法 `win.onMessage(fn)`：宿主注入 `window.chronos.send(message)`（WebView2 `postMessage`），
  `WebMessageReceived` 在 `CHRONOS_WEBVIEW_MESSAGES_STDOUT=1` 时把消息原始 JSON 逐行写到 stdout；运行时边读边调用回调，
  回调收到原始 JSON 字符串（可用 `json.parse` 解析）。回调在窗口仍打开时即可执行（实时）；回调抛错时终止宿主并传播错误。
  `onEvent` 同样在窗口仍打开时实时回调；
  重复调用 `onMessage` 会替换上一个回调。示例 `examples/cbe/window_message.chpp`，测试
  `TestCBackendWindowMessageExample`、`TestAOTParityWindowMessageCBEExample`。
- 三端新增 `onMessage` 实时回调验证：解释器/AOT 用 `StdoutPipe` 逐行扫描，CBE 把宿主 stdout 重定向到临时文件并轮询，
  消息到达即回调；示例 `examples/cbe/window_live.chpp`，测试 `TestCBackendWindowLiveExample`、
  `TestAOTParityWindowLiveCBEExample`、`TestCBackendWindowLiveErrorExample`、`TestAOTParityWindowLiveErrorCBEExample`、
  `TestCBackendWindowLiveTiming`、`TestAOTParityWindowLiveTiming`、
  `TestInterpreterWindowLiveTiming`（验证首条消息在进程退出前至少 500ms 输出）。
- 三端新增句柄方法 `win.emit(name, data)` 与页面侧 `window.chronos.on(name, callback)`：`run()`/`show()` 期间创建控制文件并通过 `CHRONOS_WEBVIEW_CONTROL_OUT` 传给宿主；`emit` 把 `{"type":"chronos:event","name":...,"data":...}` 追加到控制文件，宿主定时轮询并 `PostWebMessageAsJson` 给页面，JS 按事件名调用回调；`emit` 在 `run()`/`show()` 之外调用报 `window.emit 只能在 run()/show() 期间调用`；示例 `examples/cbe/window_bridge.chpp`，测试 `TestCBackendWindowBridgeExample`、`TestAOTParityWindowBridgeCBEExample`。
- Windows 宿主 JS 桥新增 `window.chronos.pickFolder()`：返回 `Promise<string|null>`，通过
  `chronos:pickFolder` / `chronos:pickFolderResult` 消息与宿主通信，宿主复用原生文件夹选择（测试钩子同样生效）；
  示例 `examples/cbe/window_js_pick_folder.chpp`，测试 `TestCBackendWindowJsPickFolderExample`、
  `TestCBackendWindowJsPickFolderCancelExample`、`TestAOTParityWindowJsPickFolderCBEExample`、
  `TestAOTParityWindowJsPickFolderCancelCBEExample`。
- 三端新增 `window.pickFile()`：启动宿主 `--pick-file` 模式，宿主用 `OpenFileDialog` 选择文件，把选中路径以
  UTF-8 写到 stdout；取消返回 nil。示例 `examples/cbe/window_pick_file.chpp`，测试
  `TestCBackendWindowPickFileExample`、`TestCBackendWindowPickFileCancelExample`、
  `TestAOTParityWindowPickFileCBEExample`、`TestAOTParityWindowPickFileCancelCBEExample`。
  测试环境可用 `CHRONOS_WEBVIEW_PICKER_FILE_TEST=<路径>` / `CHRONOS_WEBVIEW_PICKER_FILE_CANCEL=1`。
- Windows 宿主 JS 桥新增 `window.chronos.pickFile()`：返回 `Promise<string|null>`，通过
  `chronos:pickFile` / `chronos:pickFileResult` 消息与宿主通信，宿主复用 `OpenFileDialog` 与
  `CHRONOS_WEBVIEW_PICKER_FILE_TEST` / `CHRONOS_WEBVIEW_PICKER_FILE_CANCEL` 测试钩子；
  示例 `examples/cbe/window_js_pick_file.chpp`，测试 `TestCBackendWindowJsPickFileExample`、
  `TestCBackendWindowJsPickFileCancelExample`、`TestAOTParityWindowJsPickFileCBEExample`、
  `TestAOTParityWindowJsPickFileCancelCBEExample`。
- 三端新增句柄方法 `win.onEvent(fn)`：宿主在 `CHRONOS_WEBVIEW_EVENTS_STDOUT=1` 时把窗口事件以 `@chronos-event ` 前缀的 JSON 行写到 stdout，
  运行时边读边实时回调（回调收到前缀后的原始 JSON 字符串）；事件包括 `load`（导航完成）、`close`（窗口关闭）、
  `resize`（带 `width`/`height`）、`minimize`、`maximize`、`restore`、`hide`、`show` 与 `title`（带 `title`）。
  `onMessage` 与 `onEvent` 可同时注册；回调抛错时终止宿主并传播错误。示例 `examples/cbe/window_events.chpp`、
  `examples/cbe/window_event_live.chpp`、`examples/cbe/window_event_error.chpp`，测试 `TestCBackendWindowEventsExample`、
  `TestAOTParityWindowEventsCBEExample`、`TestCBackendWindowEventLiveTiming`、`TestAOTParityWindowEventLiveTiming`、
  `TestInterpreterWindowEventLiveTiming`、`TestCBackendWindowEventErrorExample`、`TestAOTParityWindowEventErrorCBEExample`。
- 三端新增动态窗口控制：`win.setTitle`/`win.setSize` 在 `run()`/`show()` 期间实时生效；`win.close()`/`win.minimize()`/
  `win.maximize()`/`win.restore()`/`win.hide()` 在运行期间向宿主发送 `@chronos-host` 控制命令；`win.eval` 在运行期间立即执行。
  示例 `examples/cbe/window_control.chpp`，测试 `TestCBackendWindowControlExample`、`TestAOTParityWindowControlCBEExample`。
- 三端新增 HTTP URL 加载验证：`win.loadUrl(http://...)` 加载页面后页面脚本通过 `window.chronos.send` 与 `window.chronos.on`
  与原生双向通信；测试 `TestCBackendWindowUrlExample`、`TestAOTParityWindowUrlCBEExample`。
- 三端新增句柄方法 `win.show()`：与 `run()` 等价，显示窗口并阻塞到关闭，保留 `eval`/`onMessage`/`onEvent` 语义；
  示例 `examples/cbe/window_show.chpp`，测试 `TestCBackendWindowShowExample`、`TestAOTParityWindowShowCBEExample`。
- 2026-12-28：新增 Android 宿主启动包装器 `nativeui/android/host`（Go 程序 `chronos-webview-android`）：
  把桌面 `chronos-webview` 的命令行/环境变量协议桥接到 Android 宿主 APK 的 request JSON 与文件协议。
  包装器创建共享会话目录（默认 `/sdcard/Android/data/com.chronos.webview/files/chronos-webview`，可用
  `CHRONOS_WEBVIEW_ANDROID_DIR` 覆盖），写 `request.json`，通过
  `am start -n com.chronos.webview/.ChronosWebViewActivity --es request <path>` 启动 Activity，
  轮询 `messagesOut`/`eventsOut`/`stderrOut`/`resultOut` 并实时转发到 stdout/stderr，转发运行时的
  `CHRONOS_WEBVIEW_CONTROL_OUT` 到宿主控制文件，复制 `evalOut` 到 `CHRONOS_WEBVIEW_EVAL_OUT`，
  `pickFolder`/`pickFile` 模式读取 `pickOut` 写到 stdout。解释器/AOT/CBE 的 `window` 模块无需改动：
  `CHRONOS_WEBVIEW_HOST=/path/to/chronos-webview-android` 即可；`CHRONOS_WEBVIEW_ANDROID_AM` 可覆盖 `am`
  （默认 `am`，必要时设为 `/system/bin/am`）。构建：
  `sh nativeui/android/host/build.sh`（纯 Go，`CGO_ENABLED=0 GOOS=android GOARCH=arm64`，产物
  `nativeui/android/bin/chronos-webview-android`，本地交叉编译产物约 2.1 MB）。
  本地协议验收使用 `examples/cbe/window_android_wrapper.chpp` + fake am 模拟 Activity 文件协议：
  `TestInterpreterWindowAndroidWrapperExample`、`TestCBackendWindowAndroidWrapperExample`、
  `TestAOTParityWindowAndroidWrapperCBEExample`、pickFolder 与宿主失败错误传播测试均通过，三端输出一致。
  限制：本机无 Android 设备，fake am 只验证包装器协议转发；真实 Activity/WebView 渲染、权限与 `am` 可用性待设备验证。
- 2026-12-27：新增 Android WebView 宿主 APK（`nativeui/android/`，Activity + 系统 WebView + JavaScript 接口桥）；
  宿主用 `nativeui/android/build.sh` 构建（Gradle-less，产物 `nativeui/android/bin/chronos-webview.apk`），
  纯 Java 协议测试 `sh nativeui/android/build.sh --test-only` 通过（92 项断言）。
  输入使用 Intent extras 或 `request` JSON 文件（键名兼容 `CHRONOS_WEBVIEW_*` / `--flag` / camelCase），
  输出使用 `stdoutOut`/`messagesOut`/`eventsOut`/`controlOut`/`evalOut`/`resultOut` 文件；具体协议与限制见下文 Android 宿主章节。
  运行时（解释器/AOT/CBE）通过 `nativeui/android/host` 包装器接入该宿主（2026-12-28），设备端验证仍待后续。
- 2026-12-28：Android 宿主 APK 纳入 release 构建流程：`.github/workflows/release.yml` 的 `package-android` 任务会运行
  `sh nativeui/android/build.sh --test`（`HostCoreTest` + `HostOutputTest` + 构建 APK），并把产物复制为
  `dist/chronos-webview-android.apk`，随 `pkg-android` artifact 上传并由 release 下载表列出。本地已用同一命令验证
  （92 项 JVM 断言通过、APK 构建成功）；未推送触发 GitHub Actions，实际 CI 运行待下一次 tag/workflow_dispatch。
- 2026-12-28：新增 Apple Design / App Craft Pro 风格视觉验收页 `examples/window_apple_demo.html` 与三端示例
  `examples/cbe/window_visual.chpp`，测试 `TestCBackendWindowVisualExample`、`TestAOTParityWindowVisualCBEExample`。
  页面覆盖四极柔光场、玻璃模糊、同心圆角、呼吸动画、星花完成礼与暗夜双主题；JS 读取计算样式后经
  `window.chronos.send/on` 与原生双向桥验收，原生 `setAccent` 事件动态更新 `--accent`。
  App Craft Pro V3.0 `audit.mjs` 评分 100/100（18 项全 PASS）；Windows WebView2 下三端输出一致。
- 2026-12-27：新增 Linux 原生宿主 `nativeui/linux/ChronosWebView.c`（GTK3 + WebKit2GTK 4.1），
  与 Windows 宿主共用同一套命令行、环境变量、事件/消息/控制文件协议；`nativeui/linux/build.sh` 负责构建
  `nativeui/linux/bin/chronos-webview`。三端 `window` 模块无需改动，`CHRONOS_WEBVIEW_HOST` 指向 Linux 宿主即可。
  Linux 宿主实现 `--title/--width/--height/--url/--html-file/--eval-js/--pick-folder/--pick-file/--auto-close-ms`，
  以及 `CHRONOS_WEBVIEW_AUTO_CLOSE_MS/DATA/EVAL_OUT/MESSAGES_OUT/MESSAGES_STDOUT/EVENTS_OUT/EVENTS_STDOUT/CONTROL_OUT/LOG/PICKER_*`；
  GTK 文件选择器用于文件夹/文件选择，WebKit 用户内容管理器注入 `window.chronos.send/on/pickFolder/pickFile` 桥接脚本。
  窗口测试守卫已从仅 Windows 扩展为 Windows/Linux，Linux 上运行 `nativeui/linux/build.sh` 后可直接运行
  `TestCBackendWindow*`、`TestAOTParityWindow*`（无显示环境使用 `xvfb-run`）。
  本地 Linux 验证环境：Alpine Linux 3.20 x86_64（QEMU TCG 虚拟机，GTK 3.24.43 + WebKit2GTK 2.44.1），
  构建 `nativeui/linux/build.sh` 成功；在 `xvfb-run` + `WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1` 下，
  手动运行 `window_handle`、`window_show`、`window_message`、`window_html`、`window_bridge`、`window_pick_folder`、
  `window_pick_file`、`window_js_pick_folder`、`window_js_pick_file`、`window_events`、`window_event_live`、
  `window_event_error`、`window_control`、`window_eval`、`window_live`、`window_live_error`、`window_open`、
  `window_handle_errors`、`window_html_errors`（`window_errors` 依赖宿主缺失路径，由 Windows 侧覆盖）的输出与 Windows 预期一致。
  完整窗口测试套件（54 项，`-test.run '^(TestCBackendWindow|TestAOTParityWindow|TestInterpreterWindow)'`）已在虚拟机内跑完：
  首轮 51 项通过、3 项失败；两项 URL 测试失败是虚拟机 loopback 未启用（`bind: cannot assign requested address`），
  启用 `lo` 后通过；AOT `window_message` 测试在 1000ms 自动关闭下偶发来不及收到页面消息。已将
  `TestCBackendWindowMessageExample` 与 `TestAOTParityWindowMessageCBEExample` 的 `CHRONOS_WEBVIEW_AUTO_CLOSE_MS`
  调整为 3000ms；修正环境与测试后，三项失败测试与 CBE `window_message` 测试均用新测试二进制单独重跑通过。
  可重复命令（Linux 仓库根目录，先 `sh nativeui/linux/build.sh`）：
  `WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1 xvfb-run -a go test -run '^(TestCBackendWindow|TestAOTParityWindow|TestInterpreterWindow)' .`
  （虚拟机内使用预编译测试二进制 `./chronos.test` / `./chronos.test.new`，工作目录需包含 `examples/` 与 `nativeui/linux/bin/chronos-webview`）。
  本地 amd64 deb：在 Alpine 3.20 + `dpkg-deb` 1.22.6 中按 `release.yml` 的 `package-deb` 内容组装
  `chpp_2.6.0_amd64.deb`（4,198,380 字节；三个 `/usr/local/bin` 文件；`Depends: libc6, libgtk-3-0, libwebkit2gtk-4.1-0`），
  `dpkg-deb -I/-c/-x` 检查通过，解包后 `chpp version` 输出 `Chronospp 2.6.0`、`chmm --version` 输出 `chmm 0.3.0`。
  注意该本地宿主在 Alpine 上编译、链接 musl，不等同于 Ubuntu 24.04 glibc 包的实际安装验证；
  Ubuntu amd64/arm64 打包仍由 `release.yml` 的 `package-deb` 任务验证（本次未推送/触发 CI）。

## 目标

让 Chronospp 脚本直接打开操作系统原生窗口，并在窗口内用 HTML/CSS/JS 渲染界面。
必须保留 `app-craft-pro`、`apple-design` 等技能生成的视觉效果，因此不使用 Win32/GDI 原生控件重画 UI，
而是封装各平台 WebView：

| 平台 | 窗口 / WebView 引擎 | 运行时依赖 |
|---|---|---|
| Windows | Win32 窗口 + WebView2 | Edge WebView2 Runtime（Windows 10/11 通常自带，可打包 fixed runtime） |
| Linux | GTK 窗口 + WebKit2GTK（`webkit2gtk-4.1`） | `libgtk-3-0`、`libwebkit2gtk-4.1-0`（打包 deb 时声明依赖） |
| Android | Activity + 系统 Android WebView | Android 系统 WebView；通过 Java/JNI 接口桥接 |
| macOS（后续） | AppKit + WKWebView | 系统 WebKit |

> 不同平台的 WebView 引擎不同，HTML/CSS/JS 能力与字体渲染可能存在细微差异。
> “与网页一致”指使用同一套 HTML/CSS/JS 与浏览器渲染路径；若要求三端逐像素一致，需要统一 Chromium（CEF/同版本 WebView），
> 体积和构建复杂度都会显著上升，后续单独评估。

## 模块 API 草案

模块名暂定 `window`（`import "window"`），与现有 `ui`（HTML 字符串生成）分开。

已实现：

```chronos
import "window"
import "json"

window.open(title, width, height, url)       // 加载 URL / file:// 地址
window.openFile(title, width, height, path)  // 加载本地 HTML 文件
window.openHtml(title, width, height, html)  // 直接渲染内联 HTML
window.pickFolder()                          // 原生文件夹选择，取消返回 nil
window.pickFile()                            // 原生文件选择，取消返回 nil

let win = window.create("Chm Studio", 1360, 900)
win.loadHtml("<html>...</html>")             // 或 win.loadUrl(...) / win.loadFile(...)
win.eval("document.title = 'Chm Studio'")     // 页面加载后执行 JS
win.onMessage(fn(msg) {                       // JS -> Chronospp（窗口打开期间实时回调）
    print(json.parse(msg))
    win.emit("result", {"ok": true})          // Chronospp -> JS（页面用 window.chronos.on 监听）
})
win.onEvent(fn(ev) {                          // 窗口事件（窗口打开期间实时回调 load / close / resize 等）
    let data = json.parse(ev)
    print(data["type"])
    if data["type"] == "load" {               // 运行期间可实时控制窗口
        win.setTitle("新标题")
        win.setSize(1200, 800)
        win.minimize()
        win.restore()
        win.hide()
        win.restore()
        win.close()
    }
})
win.setTitle("Chm Studio")
win.setSize(1360, 900)
win.run()                                    // 启动宿主并阻塞到窗口关闭
// win.show() 与 win.run() 等价
```

`show()` 已实现为 `run()` 的别名；JS↔原生双向桥接已实现：

```chronos
import "window"
import "json"

let win = window.create("Bridge", 640, 420)
win.loadHtml("<html><body>Bridge</body></html>")
win.onMessage(fn(msg) {                // JS -> Chronospp
    print("js:", msg)
    win.emit("result", {"ok": true})   // Chronospp -> JS（在窗口运行期间）
})
win.show()
```

JS 侧桥接草案：

```js
window.chronos.send({ type: "validate", dir: "examples/hello-package" })  // 已实现（窗口打开期间实时回调）
window.chronos.pickFolder().then((path) => { /* 已实现（Promise，取消为 null） */ })
window.chronos.pickFile().then((path) => { /* 已实现（Promise，取消为 null） */ })
window.chronos.on("result", (data) => { /* 更新界面 */ })                // 已实现（监听 win.emit）
```

已定稿（Windows 与 Linux 宿主共用）：

- `window.open(title, width, height, url)`、`window.openFile`、`window.openHtml` 与 `window.create(title, width, height)` 保持固定参数；
  可调整大小、标题栏样式等窗口选项作为后续向后兼容扩展，不阻塞 Linux/Android 宿主。
- `run()` 与 `show()` 都阻塞当前任务直到窗口关闭；不提供非阻塞显示。窗口运行期间宿主事件与消息回调在调用 `run()`/`show()` 的任务上执行；
  JS → 原生统一使用异步 `window.chronos.send` + `onMessage`，原生 → JS 使用 `emit` + `window.chronos.on`；不提供同步调用。
- 窗口事件：`load`、`close`、`resize`、`minimize`、`maximize`、`restore`、`hide`、`show`、`title` 已实现并实时回调；
  `close`/`minimize`/`maximize`/`restore`/`hide`/`setTitle`/`setSize`/`eval` 可在运行期间调用。
- 原生对话框：`window.pickFolder()`、`window.pickFile()` 与 JS 侧 `window.chronos.pickFolder()` / `window.chronos.pickFile()` 已在 Windows 与 Linux 实现；Android 宿主 APK 与启动包装器已实现同一套选择器与测试钩子（设备端待验证）。
- 资源加载：HTML 字符串、本地文件、HTTP URL 均已验证；不注入自定义 CSP，页面自身 CSP 与 WebView2 默认本地文件访问策略生效。
- Windows 打包：宿主依赖 WebView2 Runtime（或固定版本目录，`CHRONOS_WEBVIEW_BROWSER` 可覆盖）；缺少运行时给出明确错误。
  Linux 打包：宿主依赖 `libgtk-3-0` 与 `libwebkit2gtk-4.1-0`；deb 包声明这些依赖并安装 `chronos-webview`。
  Android 宿主 APK（`nativeui/android`）与启动包装器（`nativeui/android/host`）已实现；解释器/AOT/CBE 通过 `CHRONOS_WEBVIEW_HOST` 指向包装器接入，设备端 WebView 验证待后续。

## 三端适配

- 解释器：语义 oracle；Windows/Linux 通过 Go 调用平台 WebView 宿主；Android 通过 `chronos-webview-android` 包装器启动 Android 宿主/Activity。
- Go AOT：生成的原生 Go 程序复用同一套平台后端（Android 同样经 `chronos-webview-android` 包装器）；不得依赖解释器进程。
- CBE：C 运行时接入平台 WebView 后端；Windows WebView2 COM/loader、Linux WebKit2GTK C API；Android 通过外部 `chronos-webview-android` 包装器调用 Android 宿主 APK（CBE 本身不直接 JNI）。
- 每个平台缺依赖时必须有明确报错，不允许静默降级到浏览器或返回假窗口。

## 里程碑建议

1. 定稿 API 与平台矩阵（本文件 + `docs/BACKEND.md` / `docs/AOT_PARITY.md` 条目）
2. Windows WebView2 原生窗口最小原型：创建窗口、加载 HTML/URL、关闭、自动退出测试
3. 解释器 + AOT + CBE 三端 API 对齐；`window` 模块与错误文案
4. ~~Linux WebKit2GTK 后端：GTK 窗口、加载 HTML/URL、自动关闭测试~~（已实现 `nativeui/linux/ChronosWebView.c`）
5. ~~Android WebView 后端：Activity/JNI 桥、加载 HTML、返回结果~~（宿主 APK 已实现 `nativeui/android`；解释器/AOT/CBE 经 `nativeui/android/host` 包装器接入；设备端 WebView 验证待后续）
6. 打包与依赖检测（WebView2 runtime、deb 依赖、Android APK）
7. 用 chm-studio 的 Apple Design UI 做端到端验证，再恢复应用任务

视觉验收示例：`examples/window_apple_demo.html` 是独立的 App Craft Pro / Apple Design 风格页面，不依赖应用仓库；
可单独用 `window.loadFile` 打开，或运行 `examples/cbe/window_visual.chpp` 做三端验收。

## Linux 宿主（GTK3 + WebKit2GTK 4.1）

Linux 宿主源码为 `nativeui/linux/ChronosWebView.c`，构建脚本为 `nativeui/linux/build.sh`，产物为
`nativeui/linux/bin/chronos-webview`。

依赖（Debian/Ubuntu）：

```sh
sudo apt-get install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
```

其他发行版：

- Fedora：`sudo dnf install gcc pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel`
- Arch：`sudo pacman -S base-devel pkgconf gtk3 webkit2gtk-4.1`

构建与运行：

```sh
sh nativeui/linux/build.sh
export CHRONOS_WEBVIEW_HOST="$PWD/nativeui/linux/bin/chronos-webview"
./chpp run examples/cbe/window_handle.chpp
```

无显示服务器的测试环境可用 Xvfb：

```sh
sudo apt-get install xvfb
xvfb-run -a go test -run 'Window' .
```

在容器/CI 或没有用户命名空间的测试环境里，WebKitGTK 的进程沙箱可能无法启动（表现为页面一直不触发 `load`），
测试时可设置 `WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1`（只应在隔离的测试/容器环境使用，不要在普通桌面环境长期设置）：

```sh
WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1 xvfb-run -a go test -run 'Window' .
```

宿主通过 `webkit_user_content_manager_register_script_message_handler` 接收页面消息，
以 `webkit_web_view_evaluate_javascript` 执行 `--eval-js`/控制事件；页面桥接 API 与 Windows 相同：
`window.chronos.send/on/pickFolder/pickFile`。控制文件中的 `@chronos-host setTitle/setSize/close/minimize/maximize/restore/hide/eval`
命令与 `{"type":"chronos:event",...}` 事件行协议与 Windows 宿主完全一致。
`CHRONOS_WEBVIEW_DATA` 指定 WebKit 数据目录（默认 `$XDG_DATA_HOME/chronospp/webview` 或 `~/.local/share/chronospp/webview`）；
`CHRONOS_WEBVIEW_BROWSER` 在 Linux 上不使用（WebKit 使用系统运行时）。

## Android 宿主（Activity + 系统 WebView）

Android 宿主源码在 `nativeui/android/`：

- `app/src/main/AndroidManifest.xml`：包名 `com.chronos.webview`，`minSdk 26` / `targetSdk 34`，
  `INTERNET` 权限，Activity 导出（可从 `adb shell am start` 或后续运行时接入启动）。
- `app/src/main/java/com/chronos/webview/ChronosWebViewActivity.java`：Activity + WebView + JavaScript 接口桥
  （`window.ChronosBridge.send/pickFolder/pickFile` 经 WebView 的 Java 桥调用）。
- `app/src/main/java/com/chronos/webview/HostConfig.java`、`HostCore.java`、`HostOutput.java`：纯 Java 的配置解析、
  事件/结果 JSON、`@chronos-host` 控制命令解析、输出文件协议（消息/事件/stdout/stderr/eval/result/log）与桥接脚本
  （不依赖 Android，可在 JVM 上单测）。
- `tests/HostCoreTest.java`、`tests/HostOutputTest.java`：纯 JVM 协议测试（配置、命令解析、输出文件、失败处理）。
- `build.sh`：Gradle-less 构建（aapt2 + javac + d8.jar + zipalign + apksigner.jar）。

构建与测试：

```sh
export ANDROID_HOME=/path/to/android-sdk   # build-tools 34.0.0、platforms/android-34
export JAVA_HOME=/path/to/jdk17            # 含 javac/java/jar/keytool
sh nativeui/android/build.sh --test-only   # 纯 JVM 测试
sh nativeui/android/build.sh --test        # 测试 + 构建 APK
# 产物：nativeui/android/bin/chronos-webview.apk
# release 流程另复制为 dist/chronos-webview-android.apk 随 Releases 发布
```

输入配置（Intent extras 或 `request` JSON 文件；键名归一化后兼容 `CHRONOS_WEBVIEW_*`、`--flag` 与 camelCase）：

| 键 | 含义 |
|---|---|
| `title`、`width`、`height` | 窗口标题与尺寸（宽度/高度最小 100；Android 实际以 Activity 全屏显示，尺寸用于 WebView 布局/事件） |
| `url` / `htmlFile` | 加载 HTTP(S) URL 或本地 HTML 文件；`htmlFile` 缺失/不可读时报 `chronos-webview: cannot read HTML file: <path>` |
| `evalJs`（数组或字符串） | 页面加载完成后依次执行的脚本；结果按行写入 `evalOut`（JSON 字符串） |
| `messagesStdout`、`eventsStdout` | 是否把消息行/`@chronos-event ` 行写入 `stdoutOut`（Android 没有可继承的 stdout 管道，用文件代替） |
| `messagesOut`、`eventsOut` | 原始消息 JSON 行 / 事件 JSON 行的输出文件 |
| `controlOut` | 轮询的控制文件：`@chronos-host setTitle/setSize/close/minimize/maximize/restore/hide/eval` 与 `{"type":"chronos:event",...}` 事件行 |
| `evalOut`、`resultOut` | eval 结果文件；结束状态 JSON（`{"exitCode":0}` 或 `{"exitCode":1,"error":"..."}`） |
| `stdoutOut`、`stderrOut`、`log` | 合并 stdout 行、错误行与调试日志文件 |
| `autoCloseMs` | 自动关闭延迟（有 eval/消息回调时先使用 `autoCloseMs + 15000` 兜底，加载/执行完成后重置为 `autoCloseMs`） |
| `dataDir` | 创建/检查数据目录（Android WebView 数据目录由系统管理） |
| `pickerTest`、`pickerCancel`、`pickerFileTest`、`pickerFileCancel` | 选择器测试钩子（与 Windows/Linux 同名语义） |
| `pickFolder`、`pickFile`、`pickOut` | 独立选择模式：写入 `pickOut`/`stdoutOut`，取消不写路径；结束写 `resultOut` |

页面桥接 API 与 Windows/Linux 一致：`window.chronos.send(message)`、`window.chronos.on(name, callback)`、
`window.chronos.pickFolder()` / `window.chronos.pickFile()`（返回 Promise，取消为 `null`）。
本地 `htmlFile` 使用 `loadDataWithBaseURL` 加载，并把桥接脚本放在文档最前面，保证页面内联脚本在解析时即可用；
`url` 模式在 `onPageStarted` 注入桥接脚本并在加载完成时再次注入（幂等）。
事件与命令：`load`、`close`、`title`、`resize`、`minimize`、`maximize`、`restore`、`hide`、`show`；
`setSize` 修改 WebView 布局尺寸并写 `resize` 事件（Android Activity 窗口本身不能任意改尺寸），
`minimize` 调用 `moveTaskToBack(true)`，`maximize` 记录状态并写事件，`hide/restore` 切换 WebView 可见性。
`window.chronos.pickFolder()` 对 SAF 文档树返回 `primary:`/`raw:` 文件系统路径；其他文档树返回 `content://` URI；
`pickFile` 把内容复制到应用缓存目录后返回可读路径（缓存文件名带时间戳，避免覆盖）。

当前限制：Android 宿主 APK 与协议测试已独立构建验证；解释器/AOT/CBE 通过 `chronos-webview-android` 包装器接入
（`CHRONOS_WEBVIEW_HOST` 指向包装器，`CHRONOS_WEBVIEW_ANDROID_DIR` 指定共享目录，`CHRONOS_WEBVIEW_ANDROID_AM` 覆盖 `am`）；
包装器与 fake am 的协议转发已在三端测试，但本机无 Android 设备，Activity/WebView 设备端到端运行与 JS 桥实机行为尚未验证；
Android 上没有桌面式可调整窗口，`minimize/maximize` 仅做平台近似；本地文件读取受 Android 分区存储限制，
路径应位于应用可访问目录（已由包装器约定共享目录 `CHRONOS_WEBVIEW_ANDROID_DIR`，真实设备权限仍待验证）。

本地验证结果：`HostCoreTest` 72 项断言与 `HostOutputTest` 20 项断言通过（共 92 项）；生成的 `chronos-webview.apk`
（29,080 字节）通过 `apksigner` v2/v3 校验，
`aapt2 dump badging` 确认包名 `com.chronos.webview`、`minSdk 26`/`targetSdk 34`、`INTERNET` 权限与可启动 Activity；
APK 内含 `AndroidManifest.xml`、`resources.arsc`、`classes.dex`（含 `ChronosWebViewActivity`/`HostConfig`/`HostCore`/`HostOutput`）。
本机没有 Android 设备；Android Emulator 无硬件加速（`-accel off` 要求 `ANDROID_I_WANT_MY_TCG=yes`，强制 TCG 启动失败），
因此 Activity/WebView 的设备端到端运行与 JS 桥实机行为尚未验证，不能视为 Android 端到端已完成。
发布流程：`release.yml` 的 `package-android` 任务会执行 `sh nativeui/android/build.sh --test` 并生成
`dist/chronos-webview-android.apk`（同时进入 `pkg-android` artifact 与 release 资产）；本地已验证等价命令，
GitHub Actions 上的实际运行待下一次 tag 或手动触发验证。

### Android 启动包装器（chronos-webview-android）

源码在 `nativeui/android/host/`，产物为 `nativeui/android/bin/chronos-webview-android`。它让解释器、Go AOT、CBE
继续使用桌面版的 `CHRONOS_WEBVIEW_HOST` 协议，而不需要改动三端 `window` 模块：

```text
运行时 window 模块
  → CHRONOS_WEBVIEW_HOST=chronos-webview-android（桌面 CLI/环境变量协议）
  → 包装器写 request.json 并执行 am start -n com.chronos.webview/.ChronosWebViewActivity --es request <path>
  → Android 宿主 Activity 加载 WebView，写 messagesOut/eventsOut/evalOut/stderrOut/resultOut
  → 包装器轮询文件并实时转发到 stdout/stderr；运行时控制文件转发到宿主 controlOut
```

构建（需要 Go 工具链；纯 Go，`CGO_ENABLED=0 GOOS=android GOARCH=arm64`，不依赖 NDK）：

```sh
sh nativeui/android/host/build.sh
# 或：GO=/path/to/go sh nativeui/android/host/build.sh /path/to/chronos-webview-android
```

在 Android 设备上把包装器与 `chpp` 放在同一可执行目录（例如 `/data/local/tmp/chpp-tools/`），并安装
`chronos-webview-android.apk`（包名 `com.chronos.webview`）后设置：

```sh
export CHRONOS_WEBVIEW_HOST=/data/local/tmp/chpp-tools/chronos-webview-android
export CHRONOS_WEBVIEW_ANDROID_AM=/system/bin/am       # 默认 am；PATH 中没有时显式指定
export CHRONOS_WEBVIEW_ANDROID_DIR=/sdcard/Android/data/com.chronos.webview/files/chronos-webview
chpp run app.chpp
```

环境变量与行为：

| 变量 | 说明 |
|---|---|
| `CHRONOS_WEBVIEW_HOST` | 指向 `chronos-webview-android` 包装器 |
| `CHRONOS_WEBVIEW_ANDROID_AM` | 启动 Activity 的命令，默认 `am` |
| `CHRONOS_WEBVIEW_ANDROID_ACTIVITY` | Activity 组件名，默认 `com.chronos.webview/.ChronosWebViewActivity` |
| `CHRONOS_WEBVIEW_ANDROID_DIR` | 共享会话目录的父目录；默认 `/sdcard/Android/data/com.chronos.webview/files/chronos-webview`（非 Android 测试环境为系统临时目录） |
| `CHRONOS_WEBVIEW_ANDROID_KEEP` | 设为 `1` 时保留本次会话目录（含 request/host.log）便于排查 |
| `CHRONOS_WEBVIEW_AUTO_CLOSE_MS` | 透传到宿主 request 的 `autoCloseMs`（测试自动关闭） |
| `CHRONOS_WEBVIEW_EVAL_OUT` | 宿主 `evalOut` 的复制目标（运行时/示例从这里读回 eval 结果） |
| `CHRONOS_WEBVIEW_MESSAGES_OUT` / `CHRONOS_WEBVIEW_EVENTS_OUT` | 运行时文件模式目标；包装器把消息/事件行追加到这些文件 |
| `CHRONOS_WEBVIEW_MESSAGES_STDOUT` / `CHRONOS_WEBVIEW_EVENTS_STDOUT` | 为 `1` 时把消息/事件实时写到包装器 stdout（事件带 `@chronos-event ` 前缀） |
| `CHRONOS_WEBVIEW_CONTROL_OUT` | 运行时控制文件；包装器轮询新增内容并转发到宿主可读的 control 文件 |
| `CHRONOS_WEBVIEW_PICKER_TEST` / `_CANCEL` / `_PICKER_FILE_TEST` / `_PICKER_FILE_CANCEL` | 透传到宿主选择器测试钩子 |

说明与限制：

- 包装器每个会话在共享目录下创建唯一子目录（目录 0777、文件 0666），结束后删除（`KEEP=1` 除外）；宿主 Activity
  以文件而非 stdout 输出，因此包装器按 15ms 轮询转发。实时消息/事件回调依赖这一轮询。
- Android 宿主 APK 读写自己的外部文件目录；默认共享目录位于 `com.chronos.webview` 的外部 files 目录。
  当前 Android 原生 `chpp` 安装说明要求 root，root 可写入该目录；非 root/Termux 环境需自行提供双方都可访问的目录
  并设置 `CHRONOS_WEBVIEW_ANDROID_DIR`（受 Android 分区存储限制）。
- `openHtml`/`loadHtml`：运行时写入的临时 HTML 会被包装器复制到会话目录后交给宿主。`openFile`/`loadFile`：
  若文件已在共享目录内则直接使用原路径（保留相对资源解析）；否则只复制该 HTML 文件到会话目录，**不会复制同目录的
  CSS/JS/图片**，相对资源会失效；需要相对资源时请把整个目录放入共享目录、使用 `openHtml` 内联资源或改用 URL。
- `CHRONOS_WEBVIEW_DATA` 不传给 Android 宿主（Android WebView 的数据目录由系统管理），包装器不调用宿主 `dataDir`。
- 宿主 `resultOut` 的 `exitCode` 作为包装器退出码；非零时把 `stderrOut` 原样写到 stderr，运行时的
  `window.<fn> 失败: ...` 文案与桌面宿主一致。`pickFolder`/`pickFile` 读取 `pickOut` 并写到 stdout，取消不输出路径。
- **尚未验证**：本机没有 Android 设备，且 Android Emulator 无法以 TCG 启动；包装器仅通过 fake am 在 Windows 上
  验证了与 Android Activity 文件协议的转发、三端回调/控制/错误路径。真实设备上的 Activity 启动、WebView 渲染、
  JS 桥、SAF 路径与共享目录权限仍需后续设备验证。

## Windows 安装时自动安装 WebView2

建议采用 Evergreen Bootstrapper（`MicrosoftEdgeWebView2Setup.exe`，约 1.5 MB）：

1. 安装程序先检测 WebView2 Runtime：查注册表
   `HKLM\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`（或
   `HKCU` 的同一键）以及 `EdgeWebView\Application` 目录。
2. 未安装时静默执行：`MicrosoftEdgeWebView2Setup.exe /silent /install`，等待返回码；安装完成后再次检测。
3. 已安装或安装成功才继续；失败时显示明确错误并保留日志，不静默降级到浏览器。
4. 离线/固定版本发行版可改为随包附带 Fixed Version Runtime；体积更大，但版本可控，适合对渲染一致性要求高的发行渠道。
5. WebView2 Runtime 可再分发（按 Microsoft 的 WebView2 许可条款）；安装包中应附带许可说明。

对应的 `window` 模块在运行时仍会检查 WebView2 Runtime；即使绕过安装器直接运行宿主 exe，
缺少运行时应给出清晰报错，而不是静默失败。Linux deb 对应声明 `libwebkit2gtk-4.1-0`、`libgtk-3-0` 依赖；
Android 使用系统 WebView（通常不可由普通应用自动安装，需要在应用内检测并引导用户更新 Android System WebView）。

## 现有 `ui` 模块

现有 `import "ui"` 只生成 HTML 字符串/状态，不创建原生窗口；本库不复用它作为窗口后端，
但可以把 `ui` 生成的 HTML 直接交给 `window.loadHtml`。
