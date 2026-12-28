# 模块开发指南

Chronospp 的模块就是一个 `.chpp` 文件（或一个目录），用 `import` 引入。本文档讲怎么写出可复用的模块，以及怎么打包成 `.chm` 发布给别人用。

---

## 目录

- [最简单的模块](#最简单的模块)
- [导出多个东西](#导出多个东西)
- [模块目录与入口](#模块目录与入口)
- [内置模块](#内置模块)
- [打包成 .chm](#打包成-chm)
- [发布到 GitHub](#发布到-github)
- [常见问题](#常见问题)

---

## 最简单的模块

新建 `greet.chpp`：

```chronos
fn hello(name) {
    return "你好，" + name
}
```

别处用：

```chronos
import "greet"

print(greet.hello("Chronospp"))
```

`import` 后面写**相对路径**（不带扩展名也可以）：

```chronos
import "./greet"          // 同目录
import "../lib/greet"     // 上一级
import "lib/greet"        // 子目录
```

---

## 导出多个东西

模块里的 `let`、`fn` 默认都能被访问。想显式声明导出，用 `export`：

```chronos
// mathx.chpp
let PI = 3.14159

fn square(x) {
    return x * x
}

fn cube(x) {
    return x * x * x
}

export square
export cube
```

调用：

```chronos
import "mathx"

print(mathx.square(5))    // 25
print(mathx.PI)           // 3.14159
```

### 别名

```chronos
import "mathx" as mx

print(mx.cube(3))         // 27
```

---

## 模块目录与入口

模块也可以是个**目录**，入口文件叫 `index.chpp`：

```
mylib/
├── index.chpp
├── helpers.chpp
└── config.chpp
```

`index.chpp`：

```chronos
import "./helpers"
import "./config"

let name = "mylib"

fn info() {
    return name + " v" + config.VERSION
}
```

用：

```chronos
import "mylib"

print(mylib.info())
```

---

## 内置模块

不用安装，直接 `import` 就有：

### os —— 文件与系统

```chronos
import "os"

os.readFile(path)          // 读文件
os.writeFile(path, text)   // 写文件（自动建父目录）
os.appendFile(path, text)  // 追加
os.exists(path)            // 是否存在 → true/false
os.remove(path)            // 删除
os.mkdir(path)             // 建目录
os.listDir(path)           // 列出目录内容 → 数组

os.join("a", "b", "c")     // 拼路径
os.abs(path)               // 绝对路径
os.basename(path)          // 文件名
os.dirname(path)           // 目录名

os.getenv(name)            // 读环境变量
os.setenv(name, value)     // 设环境变量
os.cwd()                   // 当前目录
os.chdir(path)             // 切换目录

os.run("ls", "-l")         // 执行命令 → { code, out, err }
os.exec("ls -l | head")    // 走 shell → 输出字符串
```

> **注意**：`os` 在浏览器 / WASM 环境不可用，调用会报错。手机 IDE 里能用文件相关的函数，但子进程不行。
> 浏览器里要读写「文件」请用 `fs`（内存虚拟文件系统，见下）。

### window —— 原生 WebView 窗口

```chronos
import "window"

window.open("我的应用", 1024, 700, "ui/index.html")
window.openFile("我的应用", 1024, 700, "ui/index.html")
window.openHtml("我的应用", 1024, 700, "<h1>Hello</h1>")
window.pickFolder()
window.pickFile()

let win = window.create("我的应用", 1024, 700)
win.loadFile("ui/index.html")
win.eval("document.title = '我的应用'")
win.onMessage(fn(msg) { print("js:", msg) })
win.onEvent(fn(ev) { print("event:", ev) })
win.setTitle("我的应用")
win.setSize(1024, 700)
win.run()
```

`window.open(title, width, height, url)` 启动平台 WebView 宿主并阻塞到窗口关闭；`window.openFile` 直接加载本地
HTML 文件（以 file:// 导航，相对 CSS/JS/图片可正常解析），`window.openHtml` 把内联 HTML 写入 UTF-8 临时文件后加载
（窗口关闭后删除；相对资源请改用 `openFile` 或绝对地址）。`window.create(title, width, height)` 返回窗口句柄
（当前以模块值承载，`type` 为 MODULE），提供 `loadUrl`/`loadHtml`/`loadFile`/`setTitle`/`setSize`/`eval`/`onMessage`/`emit`/`onEvent`/`run`/`show`/`close`/`minimize`/`maximize`/`restore`/`hide` 方法，
默认内容为 `about:blank`；`setTitle`/`setSize` 在 `run()` 前设置下次窗口参数，在 `run()`/`show()` 期间则实时修改当前窗口。`eval(js)` 在页面加载后由宿主依次执行，
结果写入 `CHRONOS_WEBVIEW_EVAL_OUT`。`onMessage(fn)` 接收页面 `window.chronos.send(message)` 的消息：宿主在 `CHRONOS_WEBVIEW_MESSAGES_STDOUT=1` 时把消息写到 stdout，运行时边读边实时回调（窗口仍打开时即可执行；回调抛错终止宿主并传播）；
回调收到原始 JSON 字符串；`emit(name, data)` 在 `run()`/`show()` 期间把 `{"type":"chronos:event","name":...,"data":...}` 追加到控制文件（`CHRONOS_WEBVIEW_CONTROL_OUT`），宿主定时轮询并 `PostWebMessageAsJson`，页面 `window.chronos.on(name, callback)` 接收 `data`；`onEvent(fn)` 实时接收宿主写入的 `load`/`close`/`resize`/`minimize`/`maximize`/`restore`/`hide`/`show`/`title` 事件（宿主在 `CHRONOS_WEBVIEW_EVENTS_STDOUT=1` 时以 `@chronos-event ` 前缀写入 stdout，运行时边读边回调原始 JSON；回调抛错终止宿主并传播）；
`close()`/`minimize()`/`maximize()`/`restore()`/`hide()` 在 `run()`/`show()` 期间向宿主发送控制命令，窗口仍打开时立即生效；`show()` 与 `run()` 等价（阻塞到窗口关闭）；`window.pickFolder()`/`window.pickFile()` 调用宿主原生文件夹/文件选择，返回选中路径，取消返回 nil；
页面侧可用 `window.chronos.send(message)` 发送消息；Windows、Linux 与 Android 宿主还提供 `window.chronos.pickFolder()` 与 `window.chronos.pickFile()`，返回 Promise，
选中路径或取消时的 null；
视觉验收示例：`examples/window_apple_demo.html`（App Craft Pro V3.0 空间液态光学 / Apple Design 风格）配合
`examples/cbe/window_visual.chpp` 验证计算样式、动态强调色与原生↔JS 桥；对应测试
`TestCBackendWindowVisualExample`、`TestAOTParityWindowVisualCBEExample`。
Windows 宿主为 `nativeui/windows/bin/chronos-webview.exe`（WinForms + WebView2，用 `nativeui/windows/build.ps1` 构建）；
Linux 宿主为 `nativeui/linux/bin/chronos-webview`（GTK3 + WebKit2GTK 4.1，用 `nativeui/linux/build.sh` 构建，依赖
`libgtk-3-dev`、`libwebkit2gtk-4.1-dev`）；两者使用同一套参数、环境变量、事件/消息/控制文件协议。
可用环境变量 `CHRONOS_WEBVIEW_HOST` 指定宿主路径，默认 `chronos-webview`。
Android WebView 宿主 APK 源码在 `nativeui/android/`（Activity + 系统 WebView + JavaScript 接口桥，Gradle-less 构建脚本
`nativeui/android/build.sh`，输入 Intent extras 或 `request` JSON 文件，输出 `stdoutOut`/`eventsOut`/`controlOut`/`evalOut`/`resultOut` 文件）；
`release.yml` 的 `package-android` 任务会运行宿主 JVM 测试并构建 `chronos-webview-android.apk` 随 Releases 发布；
解释器/AOT/CBE 在 Android 上通过启动包装器 `nativeui/android/host`（`chronos-webview-android`）接入宿主：
包装器把桌面宿主协议桥接到 Activity 的 request/输出文件协议，三端无需改动 `window` 模块。
在设备上设置 `CHRONOS_WEBVIEW_HOST=/path/to/chronos-webview-android`（可用 `CHRONOS_WEBVIEW_ANDROID_AM` 覆盖
`am`，`CHRONOS_WEBVIEW_ANDROID_DIR` 指定共享目录）；构建用 `sh nativeui/android/host/build.sh`。
本地用 fake am 验证了三端协议转发，真实设备 WebView 渲染仍待验证，详见 [NATIVE_UI.md](NATIVE_UI.md) 的 Android 宿主与启动包装器章节。

### 浏览器 / WASM 里也能用的模块

同一份 `.chpp` 代码可以跑在命令行（原生）和浏览器（WASM）里，下面这些模块两边都有：

| 模块 | 原生 | WASM | 说明 |
|---|---|---|---|
| `json` | ✅ | ✅ | 解析 / 序列化 / pretty / valid |
| `crypto` | ✅ | ✅ | 哈希、HMAC、base64、hex、随机数 |
| `fs` | ✅ 真实磁盘 | ✅ 内存虚拟文件系统 | 接口一致，刷新即清空 |
| `requests` | ✅ 原生 HTTP | ✅ 同步 XMLHttpRequest | `get/getJson/post/put/delete/head` |
| `stream` / `test` | ✅ | ✅ | 纯语言能力 |
| `server` / `os.run` / `ffi` | ✅ | ❌ | 依赖本机系统能力 |
| `window` | ✅ Windows / Linux（Android 宿主 APK + 启动包装器已实现，设备端待验证） | ❌ | 原生 WebView 窗口 |

`requests` 在浏览器里是**同步**的（Chronospp 没有 async/await），所以写法一样：
`let r = requests.get(url)` 之后直接读 `r["text"]`。

> 浏览器端的 `fs` 只有内存，刷新页面即清空；不要指望它持久化。

### math —— 数学

### math —— 数学

```chronos
import "math"

math.sqrt(16)         // 4
math.pow(2, 10)       // 1024
math.abs(-42)         // 42（保持整数）
math.floor(3.7)       // 3
math.ceil(3.2)        // 4
math.round(3.7)       // 4

math.sin/cos/tan(x)
math.asin/acos/atan(x)
math.log/log2/log10(x)
math.exp(x)

math.min(1, 5, 3)     // 1
math.max(1, 5, 3)     // 5
math.random()         // 0 到 1 的随机数
math.randInt(1, 100)  // 1 到 99 的随机整数

math.PI               // 3.141592653589793
math.E                // 2.718281828459045
math.inf              // +Inf
```

### 优先级

模块解析顺序：

1. **当前目录**的文件（本地优先）
2. **内置模块**（`math`、`json`、`fs`、`os`、`crypto`、`stream`、`test` 等）
3. **已安装的第三方包**（`~/.chronos/packages/`）

所以你自己写一个 `math.chpp` 放在同目录，会覆盖内置的 `math`；但第三方包不能覆盖内置模块（老 `json` 包不会让内置 `json` 失效）。

---

## 打包成 .chm

`chmm` 包管理器独立维护在 [polear234/chronospp-model-manager](https://github.com/polear234/chronospp-model-manager)。启动 `chpp` 时会检查 `chmm`，缺少时由 `chpp` 自动下载并安装最新版（不依赖安装脚本）；也可以从该仓库的 Releases 下载 Windows MSI、Linux deb 或便携二进制单独安装。

`.chm` 是 Chronospp 的第三方包格式，本质是 **ZIP**（旧的 tar.gz 包仍然可以安装）。压缩包**根目录必须有 `chm.json`**，否则安装会失败（旧包里的 `manifest.json` 只为已安装包保留兼容读取）。

### 1. 准备目录

```
example/
├── chm.json
├── README.md
├── main/
│   ├── example.chpp
│   └── extra.chpp
└── descriptions/
    └── other_descriptions.md
```

### 2. 写 chm.json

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

| 字段 | 必填 | 说明 |
|------|------|------|
| `name` | ✅ | 包 id（仓库索引、`--remove`/`--update` 使用） |
| `import` | ✅ | 模块导入名，也是安装目录名：`import "<import>"`，装在 `~/.chronos/packages/<import>/` |
| `version` | 建议 | 非负整数数组 `[major, minor, patch]`（规范化为 `"1.0.0"`）；缺省按 `0.0.0`；旧格式字符串版本仍兼容 |
| `main` | 建议 | 入口文件路径数组；**`main[0]` 是 `import "<import>"` 的入口**，其余文件保留在包内，可用子路径导入（例如 `import "example/main/extra"`）。缺失时回退查找 `index.chpp` / `index.chr` / `index.px`；旧格式字符串 `main` 仍兼容 |
| `requires` | 可选 | 依赖的包名数组，例如 `["json", "string"]`（不约束版本）；旧格式对象 `{ "json": ">=1.0.0" }` 仍兼容版本约束（`>=` `<` `^` `~` `*`） |
| `descriptions` | 可选 | Markdown 说明文件路径数组；`chmm --info` 会列出并在终端展示其内容 |
| `description` / `author` | 可选 | 兼容旧字段：一句话描述 / 作者 |

> `chm.json` 必须是合法 JSON（例如数组元素之间要有逗号）。安装器不会偷偷修补缺失逗号等语法错误。

### 3. 打包

```bash
chpp pack ./example -o example.chm
```

`chpp pack` 生成 ZIP 格式 `.chm`。也可以手动打包：

```bash
cd example && zip -r ../example.chm .
```

> 注意不要包进外层 `example/` 目录：`chm.json` 必须在压缩包根目录。

检查一下内容：

```bash
unzip -l example.chm
# chm.json
# README.md
# main/example.chpp
# main/extra.chpp
# descriptions/other_descriptions.md
```

### 4. 安装测试

```bash
chmm --install example.chm
chmm --list
chmm --info example
```

然后写个脚本试：

```chronos
import "example"
print(example.something())
```

### 5. 卸载

```bash
chmm --remove example
```

### 校验与安全

- 缺少或无法解析 `chm.json`、缺少 `name`/`import`、`main` 数组中的任一入口文件不存在、`descriptions` 中的文件不存在、重复路径、符号链接、越出压缩包根目录的路径，都会在安装时被拒绝
- `requires` 中的依赖按仓库逐个安装；旧格式对象约束仍会校验版本；循环依赖会报错
- 同一个 `import` 名已被另一个包占用时拒绝安装
- 安装目录默认 `~/.chronos/packages/<import>/`，注册表在 `~/.chronos/packages/.chmm-registry.json`
- `CHMM_PACKAGES_DIR` 可覆盖安装目录；`CHMM_REPO` 可覆盖包仓库（`owner/repo`）；`CHMM_GITHUB_API` 可覆盖 GitHub API 地址

---

## 发布到 GitHub

`chmm` 默认从 [polear234/chronospp-packages](https://github.com/polear234/chronospp-packages) 仓库拉包（旧的 `polear234/chronos-packages` 作为回退）。目录结构：

```
chronospp-packages/
├── index.json
└── packages/
    ├── mypkg/
        │   ├── mypkg.chm
        │   └── src/
        │       ├── chm.json
        │       ├── README.md
        │       ├── main/
        │       │   └── mypkg.chpp
        │       └── descriptions/
    └── otherpkg/
        ├── otherpkg.chm
        └── src/
            └── ...
```

发布后别人就能直接：

```bash
chmm --install mypkg
```

包在解释器、AOT 和自研 C 后端中都可以 `import "<import>"`；三者都会先读 `~/.chronos/packages/` 下的 `chm.json`，再回退读取旧包的 `manifest.json`。内置模块名优先于同名第三方包。

---

## 常见问题

### import 找不到模块

```
ERROR: cannot resolve import path: mymod
```

按顺序检查：

1. 文件真的存在吗？`ls mymod.chpp`
2. 路径写对了吗？`import "./mymod"` 和 `import "mymod"` 都行，但 `import "lib/mymod"` 要从当前文件所在目录算起
3. 装成包了吗？`chpp packages` 看看

### 循环 import

```
ERROR: circular import detected: a.chpp
```

`a.chpp` 里 `import "b"`，`b.chpp` 里又 `import "a"`。把共用的部分拆到第三个文件里。

### 模块里的变量改了，外面看不到

模块有独立作用域。想让外面改，导出函数：

```chronos
// counter.chpp
let count = 0

fn inc() {
    count = count + 1
    return count
}

fn get() {
    return count
}

export inc
export get
```

### os.run 拿不到输出

`os.run` 返回一个哈希：

```chronos
let r = os.run("echo", "hello")
print(r["out"])     // "hello\n"
print(r["code"])    // 0
print(r["err"])     // 错误输出
```

命令不存在会报错；命令失败（非 0 退出）不报错，看 `code`。

### 想在浏览器里也能用

`os` 的多数函数在 WASM 环境不可用。写模块时把文件操作抽出来，纯逻辑部分不依赖 `os`：

```chronos
// 好：纯逻辑
fn parseLine(line) {
    return line.split(",")
}

// 不好：写死在模块顶层
let data = os.readFile("config.txt")
```

---

## 完整示例

一个读配置文件的小模块：

```chronos
// config.chpp
import "os"

// 注意：无标注的 {} 是空数组（ARRAY），要空字典必须写 dict 标注。
// 下面三处都是当字典用的，所以都写成 dict。
let dict CACHE = {}

fn load(path) {
    let dict result = {}
    if !os.exists(path) {
        return result
    }
    let text = os.readFile(path)
    for line in text.split("\n") {
        let t = line.trim()
        if t == "" || t[0] == "#" {
            continue
        }
        let parts = t.split("=")
        if len(parts) == 2 {
            result[parts[0].trim()] = parts[1].trim()
        }
    }
    return result
}

fn get(cfg, key, fallback) {
    if cfg[key] == nil {
        return fallback
    }
    return cfg[key]
}

export load
export get
```

用：

```chronos
import "config"

let cfg = config.load("app.conf")
print(config.get(cfg, "host", "localhost"))
```
