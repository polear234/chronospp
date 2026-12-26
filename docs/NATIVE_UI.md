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
  支持 `--title/--width/--height/--url/--html-file`，`CHRONOS_WEBVIEW_BROWSER`、`CHRONOS_WEBVIEW_DATA`、
  `CHRONOS_WEBVIEW_AUTO_CLOSE_MS`、`CHRONOS_WEBVIEW_LOG`。已实测 HTML 文件与 file:// URL 导航成功。
  宿主用 `nativeui/windows/build.ps1` 构建（`bin/` 是构建产物与 WebView2 运行时数据，已加入 `.gitignore`）。
- 三端已加入 `import "window"` 的最小 `window.open(title, width, height, url)`（解释器、Go AOT、CBE），
  通过 `CHRONOS_WEBVIEW_HOST` 指定宿主；示例 `examples/cbe/window_open.chpp`，测试
  `TestCBackendWindowOpenExample`、`TestAOTParityWindowOpenCBEExample`；参数校验与宿主启动失败示例
  `examples/cbe/window_errors.chpp`，测试 `TestCBackendWindowErrorsExample`、`TestAOTParityWindowErrorsCBEExample`。当前宿主只在 Windows 可用；
  Linux WebKit2GTK 与 Android WebView 宿主尚未实现。
- 三端新增 `window.openFile(title, width, height, path)` 与 `window.openHtml(title, width, height, html)`：
  `openFile` 直接把本地 HTML 文件交给宿主（`--html-file`，宿主以 file:// 方式导航，保留相对 CSS/JS/图片路径解析）；
  `openHtml` 先把内联 HTML 写入 UTF-8 临时文件再加载（临时文件不在原页面目录，内联 HTML 的相对资源请改用
  `openFile` 或绝对地址），
  宿主关闭后清理临时文件。示例 `examples/cbe/window_html.chpp`、`examples/cbe/window_html_errors.chpp`、
  `examples/window_demo.html`，测试 `TestCBackendWindowHtmlExample`、`TestCBackendWindowHtmlErrorsExample`、
  `TestAOTParityWindowHtmlCBEExample`、`TestAOTParityWindowHtmlErrorsCBEExample`。
  宿主对 HTML 读取失败返回固定错误 `chronos-webview: cannot read HTML file: <path>`，三端错误文案一致。

## 目标

让 Chronospp 脚本直接打开操作系统原生窗口，并在窗口内用 HTML/CSS/JS 渲染界面。
必须保留 `app-craft-pro`、`apple-design` 等技能生成的视觉效果，因此不使用 Win32/GDI 原生控件重画 UI，
而是封装各平台 WebView：

| 平台 | 窗口 / WebView 引擎 | 运行时依赖 |
|---|---|---|
| Windows | Win32 窗口 + WebView2 | Edge WebView2 Runtime（Windows 10/11 通常自带，可打包 fixed runtime） |
| Linux | GTK 窗口 + WebKit2GTK（`webkit2gtk-4.1`） | `libgtk-3-0`、`libwebkit2gtk-4.1-0`（打包 deb 时声明依赖） |
| Android | Activity + 系统 Android WebView | Android 系统 WebView；通过 Java/JNI 桥接 |
| macOS（后续） | AppKit + WKWebView | 系统 WebKit |

> 不同平台的 WebView 引擎不同，HTML/CSS/JS 能力与字体渲染可能存在细微差异。
> “与网页一致”指使用同一套 HTML/CSS/JS 与浏览器渲染路径；若要求三端逐像素一致，需要统一 Chromium（CEF/同版本 WebView），
> 体积和构建复杂度都会显著上升，后续单独评估。

## 模块 API 草案

模块名暂定 `window`（`import "window"`），与现有 `ui`（HTML 字符串生成）分开。

已实现：

```chronos
window.open(title, width, height, url)       // 加载 URL / file:// 地址
window.openFile(title, width, height, path)  // 加载本地 HTML 文件
window.openHtml(title, width, height, html)  // 直接渲染内联 HTML
```

以下对象式 API 仍在规划中：

```chronos
import "window"

let win = window.create("Chm Studio", 1360, 900)
win.loadHtml("<html>...</html>")       // 或 win.loadUrl("http://127.0.0.1:8787/")
win.onMessage(fn(msg) {                // JS -> Chronospp
    print("js:", msg)
})
win.eval("document.title = 'Chm Studio'")
win.setTitle("Chm Studio")
win.setSize(1360, 900)
win.show()
win.run()                              // 进入原生事件循环，阻塞到窗口关闭
```

JS 侧桥接草案：

```js
window.chronos.send({ type: "validate", dir: "examples/hello-package" })
window.chronos.on("result", (data) => { /* 更新界面 */ })
```

需要进一步定稿的点：

- `window.create` 与 `window.open` 的命名和参数（尺寸、可调整大小、标题栏样式）
- `run()` 阻塞事件循环与 Chronospp 的 `start()` 任务、`sleep()`、解释器 GIL 的关系
- `onMessage` 回调与 JS Promise 的异步桥接；是否提供同步调用
- 窗口关闭、隐藏、最小化、缩放事件
- 原生对话框：`window.pickFolder()` / JS 侧 `window.chronos.pickFolder()`（资源管理器/GTK/Android 文件夹选择），返回选中路径或 nil
- 资源加载：HTML 字符串、本地文件、HTTP URL；CSP / 本地文件访问策略
- 打包：WebView2 Runtime、GTK/WebKit 依赖、Android Activity 与 APK 资源

## 三端适配

- 解释器：语义 oracle；Windows/Linux 通过 Go 调用平台 WebView 宿主；Android 通过 Android 宿主/Activity。
- Go AOT：生成的原生 Go 程序复用同一套平台后端；不得依赖解释器进程。
- CBE：C 运行时接入平台 WebView 后端；Windows WebView2 COM/loader、Linux WebKit2GTK C API、Android JNI。
- 每个平台缺依赖时必须有明确报错，不允许静默降级到浏览器或返回假窗口。

## 里程碑建议

1. 定稿 API 与平台矩阵（本文件 + `docs/BACKEND.md` / `docs/AOT_PARITY.md` 条目）
2. Windows WebView2 原生窗口最小原型：创建窗口、加载 HTML/URL、关闭、自动退出测试
3. 解释器 + AOT + CBE 三端 API 对齐；`window` 模块与错误文案
4. Linux WebKit2GTK 后端：GTK 窗口、加载 HTML/URL、自动关闭测试
5. Android WebView 后端：Activity/JNI 桥、加载 HTML、返回结果
6. 打包与依赖检测（WebView2 runtime、deb 依赖、Android APK）
7. 用 chm-studio 的 Apple Design UI 做端到端验证，再恢复应用任务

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
