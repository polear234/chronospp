<div align="center">

<img src="docs/logo.png" width="180" alt="Chronospp logo">

# Chronospp

**一门能回退时间的编程语言**

*变量记住自己的历史 · 事务自动回滚 · 时间点快照*

*C++ 的语法 · Python 的表达力 · C++ 级的类型系统*

<br/>

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Build Status](https://img.shields.io/github/actions/workflow/status/polear234/chronospp/release.yml?branch=main)](https://github.com/polear234/chronospp/actions)
[![Go Report Card](https://goreportcard.com/badge/github.com/polear234/chronospp)](https://goreportcard.com/report/github.com/polear234/chronospp)
[![Version](https://img.shields.io/badge/version-2.4.0-3ddcae.svg)]()
[![Go Version](https://img.shields.io/badge/go-1.21%2B-00ADD8.svg)](https://go.dev/)
[![Platform](https://img.shields.io/badge/platform-android%20%7C%20linux%20%7C%20macos%20%7C%20windows-lightgrey.svg)]()

[![Lines](https://img.shields.io/badge/code-11k%20lines-informational.svg)]()
[![Deps](https://img.shields.io/badge/dependencies-zero-success.svg)]()

**中文** ｜ [English](README.en.md)

</div>

---

> 完整的英文文档见 [README.en.md](README.en.md)。
> 📚 **在线文档**：[https://polear234.github.io/doc/](https://polear234.github.io/doc/)（快速开始、包管理、AOT、原生编译器、CLI）
> `chpp` 与 `chmm` 命令行默认英文；设置 `CHPP_LANG=zh` 可使用中文界面（`CHPP_LANG=en` 显式指定英文）。

## 🕐 核心：变量时间旅行

这是 Chronospp 与其他脚本语言最大的不同 —— **每一次赋值都会被记录，你可以随时回到过去**。

```chronos
make traveller int hp = 100

hp = 80        // 受伤
hp = 30        // 重伤
print(hp)      // 30

hp.rollback()  // 时光倒流
print(hp)      // 80

hp.rollback()
print(hp)      // 100
```

不是撤销一次操作，而是**每个变量自带一条历史栈**。调试、模拟、状态回退，不用再手写备份逻辑。

---

## 🔄 事务性快照

改坏了不怕，`withSnapshot` 在回调结束后自动还原：

```chronos
make arr = [1, 2, 3]

withSnapshot([arr], fn() {
    arr.push(99)
    arr.push(100)
    print(arr)   // [1, 2, 3, 99, 100]
})

print(arr)       // [1, 2, 3]  ← 自动恢复
```

需要手动控制提交时机时，用 `Timeline`：

```chronos
make t = Timeline(arr)
arr.push(4)
t.commit()       // 提交，丢弃历史
```

---

## ⛓️ 管道操作符

把嵌套调用写成从左到右的数据流：

```chronos
// 传统写法
make evens = filter(map([1,2,3,4,5], fn(x){ x * 2 }), fn(x){ x % 4 == 0 })

// Chronospp
make evens = [1,2,3,4,5]
    |> map(fn(x) { x * 2 })
    |> filter(fn(x) { x % 4 == 0 })
```

`a |> f(b)` 完全等价于 `f(b, a)` —— 值作为**最后一个参数**传入。

---

## 📱 编译成安卓应用

这是 0.2 版本的新能力：**把脚本变成真正的安卓应用**。

> APK / SH 编译由手机端的 **Chronospp IDE** 提供；CLI 的 `chpp build` 只生成桌面可执行文件。

在 Chronospp IDE 里写好代码，点按钮即可：

| 按钮 | 产物 | 用途 |
|------|------|------|
| 📦 打包 APK | `xxx.apk` | 独立安卓应用，可分享安装 |
| 🐚 编译 SH | `xxx.sh` | Termux / Linux 直接运行 |

编译出的 APK 是**纯运行模式** —— 打开只显示输出，没有编辑器、没有按钮，就像 C++ 编译出的可执行文件。

<details>
<summary>技术细节：APK 是怎么生成的</summary>

1. App 内预置一个「模板 APK」（裸的 WebView 宿主）
2. 打包时读模板，用 `ZipOutputStream` 重写：剔除旧签名、注入 `assets/script.chpp`
3. 关键约束：Android 11+ 要求 `resources.arsc` **不压缩且 4 字节对齐** —— 通过「首个条目 + STORED + 无 extra」让它天然落在偏移 44
4. 用内置 keystore + `apksig` 重新签名（v1 + v2）
5. 自定义包名：解析二进制 AXML 字符串池，替换 `package` 属性的字符串（支持 UTF-16 / UTF-8 两种编码）
6. 通过自实现的 `ContentProvider` 暴露 `content://` URI，拉起系统安装器

</details>

---

## 📦 安装

### Windows

| 方式 | 文件 | 说明 |
|------|------|------|
| **MSI 安装包** | `chpp-1.0.0-windows-amd64.msi` | 双击安装到 `Program Files\Chronospp` |
| **便携版 ZIP** | `chpp-1.0.0-windows-amd64.zip` | 解压即用，无需安装 |
| **PowerShell** | `install.ps1` | `.\install.ps1` 用户级安装 |

> ARM64 Windows（如 Surface Pro X）把文件名里的 `amd64` 换成 `arm64`。

### Linux

```bash
# deb 包（Ubuntu / Debian）
sudo dpkg -i chpp_1.0.0_amd64.deb     # x86_64
sudo dpkg -i chpp_1.0.0_arm64.deb     # arm64（树莓派 / 手机）

# 或安装脚本
sudo ./install.sh          # 系统级 → /usr/local/bin
./install.sh --user        # 用户级 → ~/.local/bin
```

### macOS

```bash
# Apple Silicon
chmod +x chpp-darwin-arm64 && sudo mv chpp-darwin-arm64 /usr/local/bin/chpp

# Intel
chmod +x chpp-darwin-amd64 && sudo mv chpp-darwin-amd64 /usr/local/bin/chpp
```

### Android

安装 `chronospp-ide-1.0.0.apk` —— 内置编辑器和编译器，可离线运行、打包 APK / SH。

### 源码编译

```bash
git clone https://github.com/polear234/chronospp.git
cd chronos
go build -o chpp .      # 需要 Go 1.21+，零第三方依赖
```

---

## 🚀 第一个程序

```chronos
// hello.chpp
print("Hello, Chronospp!")

fn fib(n) {
    if n <= 1 { return n }
    return fib(n - 1) + fib(n - 2)
}
print("fib(10) = " + str(fib(10)))   // 55
```

```bash
chpp run hello.chpp
# Hello, Chronospp!
# fib(10) = 55
```

---

## 🌟 完整特性

| 类别 | 能力 |
|------|------|
| 🕐 **时间旅行** | `traveller` 历史栈 · `mark()`/`restore()` 时间点 · `transaction` 自动回滚 · `diff()` 变化对比 |
| 🧠 **语言核心** | 一等函数 · 闭包 · 递归 · 高阶函数 · 可选静态类型 |
| 🏛️ **面向对象** | 类 · 单继承 · **接口** `interface`/`implements` · 多态 · `this`/`super` |
| 🔧 **C++ 风格** | **指针** `&x`/`*p` · 强类型函数 `int add(int a, int b)` · 数据流 `prints << x << endl` |
| ⚡ **并发** | `start(fn1, fn2)` 真并行执行，实测快 3 倍 |
| 🚀 **AOT 编译** | `chpp aot` 转译成 Go 并编译为原生可执行文件（不依赖解释器运行时；语言特性与解释器基本对齐；支持 `--target` 交叉编译） |
| 🧪 **自研 C 后端** | `chpp cbe` 通过 typed IR 生成 C；Windows 内置 TinyCC，无需安装 C 编译器（不依赖 Go 工具链；支持范围与限制见 [docs/BACKEND.md](docs/BACKEND.md)） |
| ⛓️ **语法糖** | 管道 `\|>` · 方法链 · 类型标注 · 复合赋值 `+= -= *= /= %=` · 语句自增/自减 `x++` / `x--` |
| 🎯 **控制流** | `if`/`elif`/`else` · `while` · `for-in` · `break`/`continue` · 循环 `else` |
| 🧩 **模式匹配** | `match` / `case` / `default` · 语句位置分支内 `return`/`break`/`continue` |
| 🛡️ **错误处理** | `try` / `catch` / `finally` / `throw` |
| 📦 **模块系统** | `import` / `as` · 循环引用检测 · 内置 `os`/`math`/`requests` |
| 🔗 **FFI** | 调用 `.so`/`.dll`/`.dylib` · `ffi.load`/`lib.call` · 纯 Go 零 cgo |
| 📱 **交互 UI** | `ui.button`/`input`/`slider`/`checkbox` · 生成 HTML · 手机 APK 内置渲染 |
| 📚 **包管理** | `chmm`（pip 风格）：`install/remove/update/list/search/info` · `.chm`（ZIP，兼容旧 tar.gz）根目录 `chm.json`（`name`/`import`/`version` 数组/`main` 路径数组/`requires` 数组/`descriptions`）· 依赖与版本约束 |
| 🌏 **国际化** | Unicode 标识符：中文 / 日文 / 俄文均可命名 |
| 🖥️ **工具链** | `chpp serve` 静态服务器 · `chpp upgrade` 自更新 · **Chronospp Studio** 编辑器 |
| 📱 **分发** | 编译为 APK · 编译为自包含 SH 脚本 |

---

## 🚀 AOT 编译（原生可执行文件）

`chpp aot` 把 `.chpp` 脚本转译成 Go 源码，并调用 Go 工具链编译成**原生可执行文件**（Ahead-Of-Time）。产物运行时不需要 `chpp` 解释器，也不内嵌脚本。

```bash
chpp aot app.chpp                  # 生成 app（Windows 下为 app.exe）
chpp aot app.chpp -o app.exe       # 指定输出文件
chpp aot app.chpp --emit-go out.go # 同时保留生成的 Go 源码
chpp aot app.chpp --target linux/amd64 -o app-linux   # 交叉编译（Go 工具链）
chpp aot app.chpp --target windows arm64 -o app.exe   # 也支持 "windows arm64" 写法
```

- **无需预装 Go**：首次使用若找不到 Go 工具链，会自动下载官方 Go 1.23.5 到 `~/.chronos/toolchains/`（约 80 MB，SHA-256 校验），之后直接复用；也可设置 `CHPP_GO` 指定已有 `go`、使用系统 `PATH`/`GOROOT` 中的 Go，或用 `--no-download` 禁用自动下载；`CHPP_TOOLCHAINS_DIR` 可覆盖受管工具链目录
- 支持的语言特性与解释器基本对齐：类型与变量、函数/闭包/重载、类/接口、异常、时间旅行、并发（`start`/`close`）、内置函数与模块（`json`/`crypto`/`math`/`fs`/`os`/`test`/`stream`/`requests`/`server`/`process`/`ui`/`ffi` 等，平台支持见文档）
- 运行时错误文案、错误行号与调用栈和解释器一致（可被 `try/catch` 捕获）
- 已知限制（本地模块二次 import 状态独立、`start()` 任务内其它阻塞内建让出 GIL、错误值作为二元算术操作数等非常规路径）和完整对齐清单见 [docs/AOT.md](docs/AOT.md)、[docs/AOT_PARITY.md](docs/AOT_PARITY.md)
- `chpp build` 仍是「解释器 + 内嵌脚本」打包（默认加密）；需要原生执行时用 `chpp aot`
- **自研 C 后端**：`chpp cbe app.chpp` 走独立的 typed IR → C 运行时路线，不需要 Go 工具链；Windows 版 chpp 内置 TinyCC（首次使用自动解压），Linux/macOS 使用系统 tcc/gcc/clang；支持 `--target <os> [arch]`，但仅支持当前宿主机目标（跨平台请用 `chpp aot`）；支持范围与限制见 [docs/BACKEND.md](docs/BACKEND.md)

---

## 📖 语法速览

### 变量与类型

```chronos
make x = 10                    // 动态类型
make int n = 42                // 类型标注，赋值时会校验
make string s = "你好"
make traveller int hp = 100    // 带历史栈的变量
```

### 控制流

```chronos
if x > 5 {
    print("big")
} elif x > 0 {
    print("small")
} else {
    print("zero")
}

for i in range(0, 3) {
    print(i)
}

make i = 0
while i < 3 {
    i += 1
}
```

### 箭头函数

```chronos
make double = x => x * 2
make add = (a, b) => a + b
make greet = () => "hi"

print(double(5))     // 10
print(add(3, 4))     // 7
print(greet())       // hi
```

箭头函数体可以是单个表达式，也可以是代码块：

```chronos
make abs = x => {
    if x < 0 { return -x }
    return x
}
```

配合高阶函数和管道用起来最顺手：

```chronos
make nums = [1, 2, 3, 4, 5]
map(nums, x => x * x)                    // [1, 4, 9, 16, 25]
filter(nums, x => x > 2)                 // [3, 4, 5]
nums |> map(x => x + 10) |> filter(x => x > 12)   // [13, 14, 15]
sort([3, 1, 2], (a, b) => a - b)         // [1, 2, 3]
```

三种写法等价：

```chronos
fn(x) { return x * 2 }      // 传统
x => x * 2                   // 单参数箭头
(x) => x * 2                 // 带括号
```

### 字符串插值

双引号字符串里的 `${表达式}` 会被求值并转成字符串：

```chronos
make name = "世界"
make n = 42

print("你好，${name}！")        // 你好，世界！
print("计算：${n * 2 + 8}")     // 计算：92
print("嵌套：${str(n) + "!"}")  // 嵌套：42!
```

规则：

- 插值里可以写任意表达式，包括函数调用、下标、嵌套引号
- 单引号字符串**不插值**，适合写正则、模板等字面文本
- `\${` 转义成字面量 `${`，不触发插值
- 插值表达式求值结果用 `str()` 转换，所以数字、数组、布尔都能直接放

```chronos
make arr = [1, 2, 3]
print("数组：${arr}")           // 数组：[1, 2, 3]
print("转义：\${不插值}")        // 转义：${不插值}
print('单引号：${name}')         // 单引号：${name}
```

### 数学与数组

```chronos
abs(-5)          // 5
min(3, 1, 2)     // 1
max([5, 2, 8])   // 8
floor(3.7)       // 3
ceil(3.2)        // 4
round(3.5)       // 4
sqrt(16)         // 4
pow(2, 10)       // 1024
random()         // [0, 1) 浮点
random(10)       // [0, 10) 整数
random(5, 10)    // [5, 10) 整数
```

排序：

```chronos
sort([5, 2, 8])                    // [2, 5, 8]（不改原数组）
sort(["b", "a"])                   // [a, b]
sort([3, 1, 4], fn(x, y) {         // 自定义比较器
    if x > y { return -1 }         // 负数表示 x 在前
    return 1
})
```

`range()` 是惰性区间，不会预先分配内存：

```chronos
for i in range(100000000) {
    if i >= 3 { break }            // 只跑 3 次，不占 1.6GB 内存
}
len(range(10))                     // 10
```

### 错误信息

出错时自动带行号和调用链：

```chronos
fn a() { b() }
fn b() { make x = 1 / 0 }
a()
```

```
ERROR: division by zero (line 2)
    at b() line 2
    at a() line 1
```

### 函数与闭包

```chronos
fn add(a, b) { return a + b }

make mul = fn(a, b) { a * b }   // 匿名函数
print(add(1, 2))               // 3
print(mul(3, 4))               // 12
```

#### 函数结束钩子

```chronos
fn loadFile() {
    print("加载中...")
    return 42
} else {
    print("加载完成（return 之后仍会执行）")
}
```

`else` 在函数体执行完后运行，**提前 return 也会执行**，且不影响返回值：

```chronos
fn f() { return 42 } else { print("清理") }
print(f())    // 先打印"清理"，再打印 42
```

适合做资源清理、日志收尾。函数体出错时也会执行。

### 类与继承

```chronos
class Animal {
    name = ""
    init(name) { this.name = name }
    speak() { return this.name + " makes a sound" }
}

class Dog extends Animal {
    speak() { return this.name + " barks!" }
    info() { return super.speak() }   // 调用父类
}

make d = new Dog("Buddy")
print(d.speak())   // "Buddy barks!"
```

### 交互式 UI

生成手机/桌面可用的界面，按钮点击、输入框、滑块都能调回 Chronospp 函数：

```chronos
import "ui"

ui.title("我的应用")
ui.text("欢迎使用 Chronospp！")

ui.button("点我打招呼", fn() {
    print("Hello!")
})
ui.input("你的名字", fn(name) {
    print("你好, " + name)
})
ui.slider("音量", 0, 100, 50, fn(v) {
    print("音量: " + v)
})
ui.checkbox("启用通知", true, fn(on) {
    print("通知: " + on)
})
ui.select("选择颜色", ["红","绿","蓝"], fn(c) {
    print("选择了: " + c)
})
ui.list(["任务1", "任务2"])
ui.progress(75)

make html = ui.show()    // 生成 HTML（含交互回调）
```

| 组件 | 交互 |
|------|------|
| `button("文本", fn)` | 点击 → 回调 |
| `input("提示", fn)` | 回车 → 传值 |
| `slider("标签", min, max, val, fn)` | 拖动 → 实时传值 |
| `checkbox("标签", checked, fn)` | 切换 → 传 1/0 |
| `select("标签", ["a","b"], fn)` | 选择 → 传选项 |
| `list([...])` | 显示列表 |
| `progress(75)` | 进度条 |
| `card(...)` / `row(...)` | 布局容器 |

**响应式更新**：每个组件返回元素引用，可以随时更新：

```chronos
make count = 0
make label = ui.text("计数: 0")

ui.button("+1", fn() {
    count = count + 1
    label.update("计数: " + count)   // 局部更新，不重建 DOM
})
```

滑块边滑边更新数值，复选框状态自动保持，UI 关闭后不影响 IDE 布局。

> 手机 IDE 编译的 APK 内置 WebView，`ui.show()` 直接渲染。

### FFI 调用动态库

直接调用 `.so` / `.dll` / `.dylib` 中的 C 函数，**不需要 cgo、不需要编译器**。

```chronos
import "ffi"

// 加载共享库
make libm = ffi.load("libm.so.6")

// 整数函数（自动检测 ABI）
make libc = ffi.load("libc.so.6")
print(libc.call("strlen", "hello"))      // 5

// 浮点函数（声明签名后调用）
libm.declare("sqrt", "float", "float")
print(libm.call("sqrt", 16.0))           // 4.0

libm.declare("pow", "float", "float", "float")
print(libm.call("pow", 2.0, 10.0))       // 1024.0
```

**Windows 上调用 DLL**：

```chronos
import "ffi"
make user32 = ffi.load("user32.dll")
// user32.call("MessageBoxA", 0, ffi.ptr("Hello"), ffi.ptr("FFI"), 0)
```

API：
| 函数 | 说明 |
|------|------|
| `ffi.load(path)` | 加载动态库 |
| `lib.call(name, args...)` | 调用函数（自动检测 int/float ABI） |
| `lib.declare(name, ret, args...)` | 声明函数签名 |
| `ffi.ptr(str)` | 字符串 → C 指针 |
| `ffi.str(ptr)` | C 指针 → 字符串 |
| `ffi.alloc(n)` | 分配 n 字节内存 |

> 基于 purego（纯 Go FFI，运行时汇编 trampoline），零 cgo 依赖，单文件编译。

### 时间旅行

Chronospp 最独特的特性——**变量可以记住自己的历史，随时回退**。

```chronos
// traveller 变量：每次赋值都记录历史
make traveller int hp = 100
hp = 80
hp = 60
hp = 40

hp.history()     // [100, 80, 60]  所有历史
hp.at(0)         // 100            第 0 步
hp.at(1)         // 80             第 1 步
hp.step()        // 3              历史深度
hp.changes()     // [{from:100,to:80}, ...]  所有变化
hp.rollback()    // 退到 60
hp.reset()       // 清空历史
```

**全局时间点**：

```chronos
make hp = 100
make gold = 50

make t = mark("冒险前")     // 记录所有变量

hp = 20; gold = 0

diff(t)                   // ["hp", "gold"]  变了什么
restore(t)                // 全部恢复
```

**事务**：出错自动回滚

```chronos
try {
    transaction {
        hp = 0
        gold = 0
        throw "失败"
    }
} catch (e) {
    print(e)              // hp 和 gold 保持原样
}
```

用途：游戏存档读档、配置回滚、交互式程序的撤销栈、数据调试。

### 接口

```chronos
interface Speaker {
    fn speak()
    fn name()
}

class Dog implements Speaker {
    fn init(n) { this.n = n }
    fn speak() { return this.n + " 汪！" }
    fn name() { return this.n }
}

class Cat implements Speaker {
    fn speak() { return "喵" }
    // 缺 name() → 定义类时直接报错
}
```

多个接口用逗号分隔：`class Robot implements Speaker, Walker, Flyer`

### 指针

```chronos
make x = 42
make p = &x          // 取地址
print(*p)           // 解引用 → 42
*p = 100            // 通过指针修改
print(x)            // 100

int increment(int *ptr) {
    *ptr = *ptr + 1
    return *ptr
}

make n = 10
increment(&n)
print(n)            // 11（原变量被改了）
```

### 强类型函数

```chronos
int add(int a, int b) {
    return a + b
}

add(1, 2)           // ✅ 3
add(1)              // ❌ 需要 2 个参数，收到 1 个
add("x", "y")       // ❌ 参数 a 声明为 int，收到 STRING

int bad() { return "hi" }    // ❌ 声明返回 int，实际返回 STRING
```

类型为 `any` 或不写类型时不做检查。`fn` 风格与 C++ 风格可以混用。

### 数据流

```chronos
prints << "Hello" << endl        // 输出并换行
prints << "不换行"
prints << 42 << endl

make n = 0
inputs >> n                      // 读入到已声明类型的变量
```

`prints << x` 不换行（同 C++ `cout`），要换行写 `endl` 或 `"\n"`。

### 并行

```chronos
fn slow_a() { /* ... */ }
fn slow_b() { /* ... */ }

make results = start(slow_a, slow_b)   // 并行执行
print(results[0], results[1])

// 带参数
fn work(n) { return n * n }
start(work(3), work(4))               // → [9, 16]
```

#### 单个任务完成后执行

给 `start()` 里某个函数单独挂 `else`，它完成时立刻执行（不等其它任务）：

```chronos
start(
    fast() else { print("fast 完成") },
    slow() else { print("slow 完成") }
)
```

#### 全部完成后执行

```chronos
start(fetchA(), fetchB()) else {
    print("两个都跑完了")
}
```

两种可以同时用，时间点不同：

```chronos
start(
    fast() else { print("0.1s: fast 完成") },
    slow() else { print("0.5s: slow 完成") }
) else {
    print("0.5s: 全部完成")
}
```

#### 中途取消

```chronos
fn longTask() {
    make i = 0
    while i < 1000000000 { i = i + 1 }
    return i
}

fn killer() {
    sleep(0.2)          // 等 0.2 秒
    return close(longTask)   // 取消 longTask，返回 1
}

make r = start(longTask(), killer()) else {
    print("结束了")
}
```

`close(fn)` 会让目标函数里的循环在下一轮退出，返回已算出的部分结果。
如果那个函数没在跑，`close` 返回 0。

#### 计时

```chronos
make r = start(compute(1000000), timer(1.5))

print("总耗时:", startTime(), "秒")   // 整体（≈ 最慢的那个）
print("任务1:", startTime(1), "秒")    // 单个任务
```

配套的三个时间函数都以**秒**为单位：

| 函数 | 作用 |
|------|------|
| `sleep(秒)` | 当前任务阻塞等待，其它 `start()` 任务照常跑 |
| `now()` | 当前时间戳（秒） |
| `elapsed(t0)` | 从 `t0` 到现在过了多少秒 |

一个干活一个计时：

```chronos
fn timer(sec) {
    make t0 = now()
    sleep(sec)
    return elapsed(t0)
}
start(compute(2000000), timer(1.5))
```

### 包管理

推荐使用 **chmm**（pip 风格包管理器，默认英文界面）；原来的 `chpp install/uninstall/packages/search/info/freeze/pack` 仍保留兼容：

```bash
chmm --install string                   # 从官方仓库装
chmm --install ./mypkg.chm              # 装本地 .chm
chmm --install https://example.com/a.chm # 从 URL 装
chmm --list                             # 已安装
chmm --search json                      # 搜索包
chmm --info string                      # 包详情
chmm --update string                    # 更新单个包
chmm --update                           # 更新全部
chmm --remove string                    # 卸载
chpp pack ./mypkg -o out.chm            # 把目录打成 .chm
```

`.chm` 是 ZIP 压缩包（旧 tar.gz 包仍兼容）。包内的 `chm.json` 位于压缩包根目录，`name` 是包 id，`import` 是 `import "..."` 使用的模块名和安装目录名，`main` 是入口文件路径数组（`main[0]` 为入口，其余文件可用子路径导入），`requires` 是依赖包名数组，`descriptions` 是说明文件数组：

```json
{
  "name": "mypkg",
  "import": "mypkg",
  "version": [1, 0, 0],
  "main": ["main/mypkg.chpp"],
  "requires": ["json", "string"],
  "descriptions": ["README.md"]
}
```

包目录通常把代码放在 `main/`、说明放在 `descriptions/`。旧格式的字符串 `version`、单个字符串 `main` 和对象形式 `requires`（支持 `>=` `<` `^` `~` `*` 版本约束）仍然兼容。

默认仓库是 [polear234/chronospp-packages](https://github.com/polear234/chronospp-packages)；可用 `CHMM_REPO` 覆盖，`CHMM_PACKAGES_DIR` 覆盖安装目录（默认 `~/.chronos/packages/`）。包格式、依赖和发布流程见 [docs/MODULES.md](docs/MODULES.md)。

### 类型转换

```chronos
// C++ 风格强制转换
make n = static_cast<int>("42")      // 42
make f = static_cast<float>(3)       // 3.0
make s = static_cast<str>(100)       // "100"
make t = static_cast<int>(3.99)      // 3（截断）

// 也支持函数式写法（完全等价）
make m = int("42")
```

类型别名：`int`/`integer`/`int64`、`float`/`double`/`float64`、`str`/`string`。

### 输入

```chronos
// 推荐：先声明类型，input 赋值时自动转换
make int age = 0
age = input("年龄: ")          // "25" → 25
print("明年 " + str(age + 1) + " 岁")

make float pi = 0.0
pi = input("圆周率: ")         // "3.14" → 3.14

make string name = ""
name = input("名字: ")
print("你好，" + name)
```

也可以用 `inputInt()` / `inputFloat()` 直接读成数字，或 `int(input(...))` 手动转换。

> CLI 从 stdin 读；Android IDE 里会弹出输入框。

### 类型化变量与隐式转换

声明了类型的变量，赋值时会把**字符串自动转成数字**：

```chronos
make int n = 0
n = "42"        // ✓ 自动转成 42

make float f = 0
f = "3.14"      // ✓ 自动转成 3.14

make string s = "a"
s = 42          // ✗ 报错：数字不会隐式转成字符串
```

只做「字符串 → 数字」的单向转换 —— 反向转换会掩盖类型错误。

### 模块

```chronos
import "math_utils.chpp" as math
print(math.add(1, 2))
```

### 中文标识符

```chronos
make 名字 = "世界"
fn 打招呼(谁) {
    return "你好，" + 谁
}
print(打招呼(名字))   // 你好，世界
```

---

## 🧰 内置函数

| 分类 | 函数 |
|------|------|
| 输入输出 | `print` `println` `input` `inputInt` `inputFloat` |
| 类型 | `type` `int` `float` `str` |
| 集合 | `len` `push` `pop` `shift` `unshift` `keys` `values` `range` |
| 高阶 | `map` `filter` `forEach` `reduce` `find`（可被用户函数覆盖） |

### 切片

字符串和数组都支持切片，语义与 Python 一致：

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

- 字符串按 **rune** 计数，中文安全：`"你好世界"[0:2]` → `"你好"`
- 切片结果是**副本**，修改原数组不影响已切出的切片
- `s.slice(1, 3)` 是等价写法

### 方法

```chronos
// 字符串
s.length()  s.upper()  s.lower()  s.trim()
s.contains("x")  s.split(",")  s.replace("a", "b")

// 数组方法
arr.push(x)  arr.pop()  arr.shift()  arr.unshift(x)
arr.insert(i, x)  arr.contains(x)  arr.concat(other)  arr.clear()
arr.slice(a, b)  arr.join(",")  arr.reverse()  arr.length()

// 高阶函数（全局形式，也推荐用管道）
map(arr, fn)  filter(arr, fn)  forEach(arr, fn)
reduce(arr, fn, init)  find(arr, fn)
arr |> map(fn)      // 等价于 map(arr, fn)

// 字典
h.length()  h.keys()  h.values()  h.has("k")
h.remove("k")        // 删键，返回是否删掉了
h.get("k")           // 取值，不存在返回 nil
h.get("k", "默认")   // 取值，不存在返回默认值

// 空字面量的类型由标注决定（无标注时 {} 是空列表）
make e = {}            // ARRAY（空列表）
make dict d = {}      // HASH（空字典）
make dict m = {"a": 1} // HASH
```

> ⚠️ `make accounts = {}` 得到的是**空列表**，不是空字典。
> 想建空字典**必须**写 `make dict accounts = {}`，
> 否则 `accounts["alice"] = ...` 会报 `array index must be integer`。

> ⚠️ `from` 是**保留字**（`import "x" from "y"` 用到），
> 不能当参数名或变量名：`fn pay(from, to, ...)` 会解析失败，改用 `src` 之类。
> `to` 不是保留字，可以用。

---

## 💻 命令行

```bash
chpp run app.chpp          # 运行脚本
chpp run -                 # 从 stdin 读源码运行
chpp build app.chpp        # 编译成独立可执行文件（默认加密）
chpp build app.chpp -p     # 明文模式（便于调试）
chpp build app.chpp -o out # 指定输出名
chpp aot app.chpp          # 转译成 Go 并编译为原生可执行文件（无需预装 Go，首次自动下载/缓存工具链）
chpp aot app.chpp -o app.exe        # 指定输出文件
chpp aot app.chpp --emit-go out.go  # 保留生成的 Go 源码
chpp cbe app.chpp          # 实验性自研 C 后端：typed IR → C（Windows 内置 TinyCC；不需要 Go）
chpp cbe app.chpp --emit-c out.c     # 保留生成的 C 源码
chpp unpack app K7QM-...   # 用还原密钥取回 .chpp 源码
chpp serve [dir] -p 8080   # 起一个 HTTP 静态服务
chpp upgrade [--check]     # 升级到最新版
chpp repl                  # 交互式 REPL
chpp version               # 查看版本
chpp help                  # 帮助
```

### 编译与还原

`chpp build` 默认加密源码，产物**只能运行、不能还原**：

```bash
$ chpp build app.chpp
✓ 已编译: app
  源文件: app.chpp (49 字节)
  模式:   加密混淆 (AES-256-CTR，每次随机密钥)
  产物:   /tmp/ct/app (10837539 字节)
  运行:   ./app

$ ./app
hi world

$ chpp unpack app
error: 该产物已封存，不支持还原源码
       需要还原能力时，编译请加 --can-unpack
```

需要保留还原能力时，加 `--can-unpack`，编译会打印一个**还原密钥**：

```bash
$ chpp build app.chpp --can-unpack
✓ 已编译: app
  ...
  还原密钥（请妥善保存，unpack 时需要）:
    LM2N-SN6W-FLGB-FMFK-FOJ6-IAY7-O7ZJ-ZJHY
```

之后凭这个密钥取回源码：

```bash
$ chpp unpack app LM2N-SN6W-FLGB-FMFK-FOJ6-IAY7-O7ZJ-ZJHY
✓ 已还原: app.chpp (49 字节，加密)

$ chpp unpack app AAAA-BBBB-CCCC-DDDD
error: 密钥不正确，无法还原源码

$ chpp unpack app          # 不给密钥
error: 这是加密产物，需要提供还原密钥
```

密钥输入容错：连字符可省、大小写不敏感、空格会被忽略。

| 编译方式 | 能运行 | 能还原 | 打印密钥 |
|---------|-------|-------|---------|
| `chpp build app.chpp`（默认） | ✓ | ✗ 封存 | 否 |
| `chpp build app.chpp --can-unpack` | ✓ | ✓ 需密钥 | 是 |
| `chpp build app.chpp -p` | ✓ | ✓ 直接可读 | 否 |

> ⚠️ 运行密钥内嵌在产物里（程序要能自解密），所以这层加密是**防 strings / hexdump 直接读出源码**的混淆，不是抵抗针对性逆向的密码学保护。

### 交叉编译

`--target <平台> [架构]`，架构省略时**沿用本机架构**：

```bash
chpp build app.chpp --target windows          # Windows，架构同本机
chpp build app.chpp --target windows arm64    # Windows ARM64
chpp build app.chpp --target windows amd64    # Windows x86_64
chpp build app.chpp --target linux            # Linux，架构同本机
chpp build app.chpp --target darwin arm64     # macOS Apple Silicon
chpp build app.chpp --target android arm64    # Android
```

例如在 arm64 Linux 上执行 `--target windows`，得到的是 **Windows ARM64** 产物。

支持平台：`linux` / `windows` / `darwin` / `android`
支持架构：`amd64`（别名 x86/x86_64/64）、`arm64`（别名 aarch64）

交叉编译需要本机装有 Go 工具链，并设置 `CHPP_SRC` 指向 Chronospp 源码根目录：

```bash
export CHPP_SRC=/path/to/chronospp
```

首次编译某平台时会现场构建解释器（较慢），之后缓存在 `~/.chronos/targets/`，再编译同一平台直接复用。

### 工程化工具

面向「改代码时」的九个工具：

```bash
chpp impact <file:line>      # 改这行会影响哪些地方
chpp record <file.chpp>      # 录制一次运行
chpp replay <file.chpprec>   # 回放录制的运行
chpp run --profile <file>    # 看看哪个函数最慢
chpp migrate --check <f.sql> # 数据库迁移脚本风险检查
chpp deps --health           # 依赖健康度
chpp explain <file>          # 把代码讲成人话
chpp diff <old> <new>        # 两个版本的语义对比
chpp watch <file>            # 保存即执行
chpp stats <dir>             # 代码统计与复杂度
```

完整说明见 **[工程化工具链](TOOLS.md)**。

### 开发工具（2.0.0 新增）

写代码、查代码、交付代码时用：

```bash
chpp test <file|dir>         # 跑测试（脚本内 import "test"）
chpp lint <file|dir>         # 静态检查，6 条规则
chpp fmt <file|dir> [-w]     # 格式化，-w 直接改写
chpp doc <file|dir>          # 从 /// 注释生成 API 文档
chpp bench <a> <b> [-n N]    # 基准测试 / 两段代码对比
chpp check-upgrade <dir>     # 检查旧语法升级兼容性
chpp pack-standalone <f>     # 脚本 + 依赖打包成单文件
```

**`chpp test`** —— `test.run(名称, 函数)` 定义一个用例，断言用内建 `assert`：

```python
import "test"

fn add(a, b) {
    return a + b
}

test.run("加法", fn() {
    assert add(2, 2) == 4
})
```

```
$ chpp test demo.chpp
✓ 加法（0.01ms）

1 个通过（共 0.01ms）

总计：1 通过 ✓
```

断言失败会指出具体原因：

```
✗ 加法
  断言失败: 4 != 5
```

**`chpp lint`** —— 六条规则，包括递归无出口、未使用变量、可疑比较等：

```
$ chpp lint app.chpp
  ⚠ 第 6 行：变量 tmp 定义了但没有使用
     → 删掉它，或者检查是不是拼错了变量名
  ✗ 第 1 行：函数 loop 递归调用自己，但没看到明确的退出条件
     → 加一个 if 判断直接返回，否则会无限递归

检查了 1 个文件：1 个错误，1 个警告
```

**`chpp fmt`** —— 幂等格式化，压缩的代码能展开成规范格式。

**`chpp doc`** —— 把 `///` 注释抽成 Markdown 或 JSON。

**`chpp bench`** —— 对比两段实现的性能差距：

```
$ chpp bench slow.chpp fast.chpp -n 5
基准对比（每个 5 轮）

脚本                            平均耗时      最快       倍数
────                          ────────    ────      ────
fast.chpp                       10.4µs     3.1µs   1.00×（基准）
slow.chpp                       1.64ms    1.06ms   157.12× 慢

fast.chpp 比 slow.chpp 快 157.1 倍 ✓
```

**`chpp check-upgrade`** —— 检出 `.px` 后缀、`let` 声明、无类型变量等旧写法。

**`chpp pack-standalone`** —— 把脚本和它 import 的本地文件打成单文件，拷到任意目录都能跑：

```bash
$ chpp pack-standalone main.chpp -o bundle
✓ 已打包: bundle
  入口:   main.chpp
  依赖:   1 个文件
          lib.chpp
  模式:   加密混淆 (AES-256-CTR)
  产物:   10757603 字节
  运行:   ./bundle
```

注意 `import` 的模块要用命名空间调用：

```python
import "lib"
print(lib.greet("world"))    # 不是 greet("world")
```

### 包管理

```bash
chmm --install <name|URL|.chm> # 安装包（仓库名、URL 或本地 .chm）
chmm --remove <name>           # 卸载
chmm --list                    # 列出已安装
chmm --search [keyword]        # 搜索可用包
chmm --info <name>             # 包详情
chmm --update [name]           # 更新单个或全部
chpp pack <dir> -o out.chm     # 把目录打成 .chm（根目录需有 chm.json）
```

`chpp install/uninstall/packages/search/info/freeze/pack` 仍作为兼容别名可用。

### 测试与 REPL

```bash
chpp test ./tests              # 跑整个目录
chpp repl                      # 进入交互模式
chpp repl --save session.chpp  # 会话保存成脚本，可直接 chpp run
```

### 编译产物

```bash
chpp build examples/hello.chpp -o hello
./hello        # 独立运行，不依赖源码
```

编译采用「解释器 + 内嵌脚本」模式：
- 默认 **AES-256-CTR 加密**脚本，防止明文泄露
- `-p / --plain` 保留明文便于调试
- 产物约 2 MB（含完整解释器）

> ⚠️ 这是**混淆**而非真正的代码保护 —— 密钥在二进制内，有能力的逆向者仍可提取。

> 需要真正脱离解释器的原生可执行文件？用 `chpp aot app.chpp`，详见上文 [AOT 编译](#-aot-编译原生可执行文件)。

---

## 📁 项目结构

```
chronos/
├── main.go              CLI 入口
├── aot.go                AOT 转译器（Chronospp → Go）
├── aot_runtime.txt      生成代码内嵌的 Go 运行时模板
├── embed.go             编译/加密/内嵌 payload
├── wasm_main.go         WASM 入口（浏览器 / 安卓）
├── token/               词法单元
├── lexer/               词法分析（Unicode 标识符）
├── ast/                 抽象语法树
├── parser/              Pratt 解析器
├── object/              运行时对象 + 环境 + Traveller
├── interpreter/         求值器 + 内置函数
├── repl/                交互式解释器
├── examples/            示例程序
└── scripts/             安装脚本
```

Android IDE（WebView + WASM）的源码在 [chronospp-studio](../chronospp-studio) 仓库的 `android/` 目录；
发布时由本仓库的 `package-android` 任务检出 `chronospp-studio` 构建 APK。

---

## ⚠️ 已知限制

- **无正则库**：`regex` 尚未实现，需要时请用 `ffi` 或外部命令
- **`import` 无缓存**：每次导入都会重新执行模块
- **`match` 仅值匹配**：不支持解构或守卫
- **`chpp build` 产物 ≈ 解释器体积**：`build` 是打包解释器 + 脚本（约 10 MB）；需要原生可执行文件请用 `chpp aot`（首次使用时自动准备 Go 工具链，无需手动安装）
- **快照是浅拷贝**：`withSnapshot` 的数组快照只记录长度，元素覆写不会恢复
- **加密是混淆而非保护**：`build` 默认 AES-256-CTR 加密脚本，但密钥在二进制内，有能力的逆向者仍可提取
- **手机端 `input()` 走原生弹窗**：IDE / APK 里 `input()` 会弹系统输入框，
  提示字显示在输出区。原因是 JS 调 Go 是同步的，Go 侧无法挂起等待输入
  （挂起会冻结 JS 事件循环并让 Go 运行时判定死锁），
  所以只能使用同步返回的浏览器原生 `prompt()`

---

## 🤖 自动发布

推 `v*` tag 会触发 GitHub Actions，自动产出全套发行物：

| Job | 产物 |
|-----|------|
| `build` | 六平台二进制（linux / darwin / windows × amd64 / arm64） |
| `package-windows` | **MSI 安装包**（WiX，自动写入 PATH）+ 便携 ZIP |
| `package-deb` | Debian / Ubuntu deb 包 |
| `package-android` | **Android IDE APK**（WebView + WASM；源码来自 `chronospp-studio/android/`） |

### APK 签名配置

在仓库 **Settings → Secrets and variables → Actions** 添加：

```
ANDROID_KEYSTORE_BASE64 = <你的 keystore 的 base64>
```

```bash
# 本地生成（只需一次）
keytool -genkeypair -keystore chronos.keystore -alias chronos \
        -keyalg RSA -keysize 2048 -validity 10000 \
        -storepass android -keypass android \
        -dname "CN=Chronospp, OU=Dev, O=Chronospp, C=CN"
base64 -w0 chronos.keystore    # 复制输出到 Secret
```

> 不配置也能构建，但会生成临时密钥 —— 产出的 APK **无法覆盖升级**已安装的版本。

---

## 🤝 贡献

欢迎 Issue 和 PR。核心原则：

- **零第三方依赖** —— 只用 Go 标准库
- **代码可读性优先** —— 这是教学向项目
- **新特性需带测试**

```bash
go test ./...      # 跑全部测试
go vet ./...       # 静态检查
make test          # 同上
```

---

## 📚 模块与扩展

- **📖 [在线文档](https://polear234.github.io/doc/)** —— 快速开始、包管理、AOT、原生编译器、CLI 参考
- **[模块开发指南](docs/MODULES.md)** —— 写可复用的 `.chpp` 模块，用 `chm.json` 打包成 `.chm` 发布
- **[AOT 编译指南](docs/AOT.md)** / **[AOT 功能对齐清单](docs/AOT_PARITY.md)** —— `chpp aot` 支持范围、限制与测试覆盖
- **[自研 C 后端文档](docs/BACKEND.md)** —— `chpp cbe` 支持范围、限制与测试覆盖
- 内置模块：`import "os"`（文件/命令）、`import "math"`（数学）
- 安装第三方包：`chmm --install 包名` / `chmm --install 包.chm`；查看已安装：`chmm --list`
- 官方包仓库：[polear234/chronospp-packages](https://github.com/polear234/chronospp-packages)

## 📄 许可证

[MIT](LICENSE) © 2026 Chronospp Contributors

## 标准库模块

### json

```chronos
import "json"

make obj = json.parse("{\"a\":1,\"b\":[2,3]}")
print(obj["a"])              // 1
print(obj["b"][1])           // 3

print(json.stringify(obj))   // {"a":1,"b":[2,3]}
print(json.pretty(obj))      // 带缩进
print(json.valid("{bad}"))   // false
```

### fs

```chronos
import "fs"

// 读写
fs.write("/tmp/a.txt", "你好")
fs.append("/tmp/a.txt", "\n第二行")
print(fs.read("/tmp/a.txt"))

// 查询
fs.exists("/tmp/a.txt")      // true
fs.isDir("/tmp")             // true
fs.size("/tmp/a.txt")        // 字节数
fs.list("/tmp")              // 文件名数组（已排序）

// 目录操作
fs.mkdir("/tmp/a/b/c")
fs.rename("/tmp/x", "/tmp/y")
fs.remove("/tmp/a")          // 删空目录
fs.remove("/tmp/a", true)    // 递归删

// 路径
fs.join("a", "b", "c")       // a/b/c
fs.base("/a/b/c.chpp")       // c.chpp
fs.dir("/a/b/c.chpp")        // /a/b
fs.ext("/a/b/c.chpp")        // .chpp
fs.abs("./x")                // 绝对路径
```

### crypto

```chronos
import "crypto"

crypto.md5("abc")            // 十六进制
crypto.sha1("abc")
crypto.sha256("abc")
crypto.sha512("abc")

crypto.hmacSha256("data", "key")

crypto.base64Encode("你好")   // 5L2g5aW9
crypto.base64Decode("5L2g5aW9")
crypto.hexEncode("AB")        // 4142
crypto.hexDecode("4142")

crypto.randomBytes(16)        // 32 个十六进制字符
```

**注意**：这三个是内置模块，用 Go 实现。`import "json"` 的解析顺序是
本地文件 → 内置模块 → `~/.chronos/packages/` 里的第三方包。
所以装过旧版纯脚本 `json` 包也没关系，内置的完整版会优先生效。

## 调试器

### 命令行

```bash
chpp run --debug script.chpp              # 从第一行开始单步
chpp run --debug --break 5,12 script.chpp # 预设断点
```

进入调试后可以用这些命令：

| 命令 | 作用 |
|------|------|
| `c` / `continue` | 继续执行，直到下一个断点 |
| `n` / `next` | 单步跳过（不进入函数） |
| `s` / `step` | 单步进入（进入函数） |
| `o` / `out` | 执行到当前函数返回 |
| `bt` / `stack` | 显示调用栈 |
| `l` / `list` | 显示当前所有变量 |
| `p <名字>` | 显示某个变量 |
| `b <行号>` | 在这一行设断点 |
| `q` / `quit` | 停止调试 |

示例会话：

```
$ chpp run --debug --break 2 demo.chpp
调试 demo.chpp（输入 h 查看命令，c 继续执行）

(debug line 1) > c
(debug line 2) > l
  a = 10
  b = 20
(debug line 2) > bt
调用栈：
  #1 add() 第 1 行
(debug line 2) > c
结果: 30
```

### 嵌入式（Studio / 工具集成）

```go
dbg := interpreter.NewDebugger()
dbg.SetBreakpoint(5)
dbg.OnPause = func(d *interpreter.Debugger, env *object.Environment) {
    // 自定义 UI：读变量、设断点、决定继续还是单步
    for _, name := range env.Names() {
        if v, ok := env.Get(name); ok {
            fmt.Println(name, "=", v.Inspect())
        }
    }
    d.SetStep(interpreter.StepOver)  // 或 StepInto / StepOut / StepNone
}

interpreter.AttachDebugger(dbg)
defer interpreter.DetachDebugger()
interpreter.Eval(prog, env)
```

没有挂调试器时不产生开销（`Eval` 入口一次 nil 判断）。
