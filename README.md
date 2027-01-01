<h1 align="center">Chronospp</h1>

<p align="center">
  <strong>一门能回退时间的脚本语言：变量记住历史，事务可以回滚，还能编译成原生程序。</strong>
</p>

<p align="center">
  <a href="https://polear234.github.io/doc/">polear234.github.io/doc</a>
</p>

<p align="center">
  <img src="docs/logo.png" alt="Chronospp" width="220" />
</p>

---

## Chronospp 是什么？

Chronospp（简称 Chronos）是一门用 Go 实现的脚本语言，把状态回退做成了语言的一部分：`traveller` 变量会记住每一次赋值，事务和快照可以在出错时还原状态。它提供解释器、命令行工具和 `chmm` 包管理器，并有两条原生编译路径：`chpp aot` 把脚本转译为 Go 后编译，`chpp cbe` 通过自研的 typed IR 生成 C 再编译。

你可以用它写自动化脚本、做带状态的模拟和调试，或者把脚本交付成独立可执行文件。现有代码和示例都在 [polear234/chronospp](https://github.com/polear234/chronospp)。

## 功能特性

- **变量时间旅行** — `make traveller` 变量最多保存 100 步历史，支持 `rollback()`、`history()`、`at(n)`、`changes()`、`step()`、`reset()` 等操作
- **事务与快照** — `transaction` 在异常时回滚变量赋值，`withSnapshot` 在回调后自动恢复，`Timeline` 提供手动提交与撤销，`mark`/`restore`/`diff` 用于环境时间点
- **双原生编译后端** — `chpp aot` 转译为 Go 并支持 `--target` 交叉编译；`chpp cbe` 走 typed IR → C 运行时，不依赖 Go 工具链，Windows 可回退到内置 TinyCC
- **现代脚本语法** — 可选类型标注与隐式转换、管道操作符 `|>`、闭包、箭头函数、模式匹配、循环和函数的 `else` 分支，以及中文等 Unicode 标识符
- **面向对象与错误处理** — 类、结构体、继承、`super`、接口、泛型类；`try`/`catch`/`finally`/`throw` 捕获带行号和调用栈的运行时错误
- **并发任务** — `start()` 并行执行多个任务并按参数顺序返回结果，`close(fn)` 可以取消正在运行的任务
- **模块与包管理** — 本地模块、12 个内置模块，以及 `chmm` 包管理器；`.chm` 是带 `chm.json` 的 ZIP 包
- **完整工具链** — REPL、测试、lint、格式化、文档生成、基准测试、录制回放、性能分析、语义 diff、文件监视、代码统计和影响分析

## 技术栈

- **语言：** [Go](https://go.dev) 1.21+
- **依赖：** [purego](https://github.com/ebitengine/purego) v0.8.3，用于调用本地动态库
- **AOT 工具链：** [Go](https://go.dev/dl/) 1.23.5；找不到本机 Go 时首次运行自动下载并校验 SHA-256
- **C 后端：** Windows 内置 [TinyCC](https://bellard.org/tcc/) 0.9.27，其他平台使用系统 `gcc`、`clang` 或 `tcc`
- **包格式：** ZIP 归档 `.chm`，根目录包含 `chm.json`

## 安装

预编译包发布在 [GitHub Releases](https://github.com/polear234/chronospp/releases) 和 [下载页](https://polear234.github.io/chronospp/)。当前正式版是 v2.6.0，发布页同时提供 `SHA256SUMS.txt` 用于校验。

| 平台 | 主要文件 | 说明 |
|---|---|---|
| Windows | `chpp-2.6.0-windows-amd64.msi`、`chpp-2.6.0-windows-amd64.zip`、`chpp-windows-amd64.exe` | MSI 安装、便携 ZIP 或免安装 exe；ARM64 使用对应的 `arm64` 文件 |
| Linux | `chpp_2.6.0_amd64.deb`、`chpp_2.6.0_arm64.deb`、`chpp-linux-amd64`、`chpp-linux-arm64` | Debian/Ubuntu 可用 deb，其他发行版使用单文件二进制 |
| macOS | `chpp-darwin-arm64`、`chpp-darwin-amd64` | Apple Silicon 或 Intel |
| Android | `chronos-ide-2.6.0.apk`、`chpp-android-arm64` | APK 内含编辑器，可在设备上编写并打包应用 |

也可以从源码构建。需要 Go 1.21 或更高版本：

```bash
# 克隆仓库
git clone https://github.com/polear234/chronospp.git
cd chronospp

# 构建命令行工具
go build -o chpp .

# 运行测试
go test ./...
```

上面的命令在 PowerShell 中同样适用；Windows 上生成的是 `chpp.exe`。包管理器 `chmm` 独立维护在 [chronospp-model-manager](https://github.com/polear234/chronospp-model-manager) 仓库中。启动 `chpp` 时会检查 `chmm`，缺少时自动安装最新版；Windows MSI/便携 ZIP 和 Linux deb 包也包含 `chmm`。`chpp` 默认使用英文界面，设置 `CHPP_LANG=zh` 可切换为中文。

## 使用示例

创建 `hello.chpp`：

```chronos
make traveller int hp = 100
make name = "Chronospp"

print("Hello, ${name}!")
print("HP: ${hp}")

hp = 80
hp = 30
print("HP now: ${hp}")

hp.rollback()
print("After rollback: ${hp}")
```

运行脚本：

```bash
chpp run hello.chpp
```

输出：

```text
Hello, Chronospp!
HP: 100
HP now: 30
After rollback: 80
```

不传脚本直接运行 `chpp` 会进入交互式 REPL。

## 时间旅行与快照

`traveller` 变量的每次成功赋值都会记录旧值，因此可以逐次回退：

```chronos
make traveller int hp = 100
hp = 80
hp = 30
print(hp)        // 30

hp.rollback()
print(hp)        // 80
```

`withSnapshot` 接收一组目标和回调，回调结束后自动恢复。数组按保存的长度截断恢复，字典恢复保存的键值对：

```chronos
let arr = [1, 2, 3]

withSnapshot([arr], fn() {
    arr.push(4)
    print(arr)   // [1, 2, 3, 4]
})

print(arr)       // [1, 2, 3]
```

需要事务语义时使用 `transaction { ... }`：块内抛错会回滚对非 `const` 变量的赋值（浅快照）。`Timeline(arr)` 提供手动 `commit()`/`undo()`，`mark()`、`restore(m)`、`diff(m)` 则对当前环境做时间点快照、恢复和差异比较。

## 语言要点

变量支持 `int`、`float`、`string`、`bool`、`array`、`dict`、`any` 等类型标注；`let` 和 `make` 都可用。函数是一等值，可以保存在变量里、作为参数传递，或从闭包返回：

```chronos
fn add(a, b) {
    return a + b
}

let double = fn(x) { x * 2 }
print(add(2, 3), double(4))   // 5 8
```

类支持继承和 `super`，方法可以直接调用：

```chronos
class Animal {
    name = ""
    init(name) {
        this.name = name
    }
    speak() {
        return "..."
    }
}

class Dog extends Animal {
    speak() {
        return "Woof!"
    }
}

let dog = Dog("Rex")
print(dog.name, dog.speak())   // Rex Woof!
```

错误处理使用 `try`/`catch`/`finally`，抛出的值和运行时错误都可以被捕获：

```chronos
try {
    throw "boom"
} catch (e) {
    print("caught:", e)   // caught: boom
} finally {
    print("done")
}
```

管道操作符把嵌套调用写成从左到右的数据流：

```chronos
let squares = [1, 2, 3, 4, 5]
    |> filter(fn(x) { x % 2 == 0 })
    |> map(fn(x) { x * x })

print(squares)   // [4, 16]
```

`start(...)` 并行执行多个调用，并按传入顺序返回结果数组；`close(fn)` 取消正在运行的任务：

```chronos
fn task(name) {
    sleep(0.05)
    return name
}

let results = start(task("A"), task("B"))
print(results)   // [A, B]
```

模块用 `import` 引入。内置模块可以直接使用，本地文件和 `chmm` 安装的包也使用同样的语法：

```chronos
import "json"
import "math" as m

let data = json.parse("{\"name\":\"Chronospp\"}")
print(data["name"], m.sqrt(16))   // Chronospp 4
```

## 编译为原生程序

`chpp build` 生成的是内嵌解释器和脚本的可执行文件，不是原生机器码。需要原生程序时，有两条路径：

| 命令 | 产物 | 需要 Go 工具链 | 交叉编译 |
|---|---|---|---|
| `chpp build` | 内嵌解释器与脚本的可执行文件 | 否 | 否 |
| `chpp aot` | Go 编译出的原生可执行文件 | 是；缺失时自动下载 Go 1.23.5 | 支持 `--target` |
| `chpp cbe` | C 编译出的原生可执行文件 | 否 | 仅当前宿主平台 |

AOT 用法：

```bash
chpp aot app.chpp
chpp aot app.chpp -o app.exe
chpp aot app.chpp --emit-go out.go
chpp aot app.chpp --target linux/amd64 -o app-linux
chpp aot app.chpp --no-download
```

`chpp aot` 会自动查找 Go；也可以用 `CHPP_GO` 指定已有的 `go`，或用 `CHPP_TOOLCHAINS_DIR` 覆盖受管工具链目录。`--no-download` 会禁用自动下载。

自研 C 后端用法：

```bash
chpp cbe app.chpp
chpp cbe app.chpp -o app.exe
chpp cbe app.chpp --emit-c out.c
chpp cbe app.chpp --emit-c-only out.c
chpp cbe app.chpp --cc /path/to/gcc
```

`chpp cbe` 不需要 Go 工具链。编译器选择顺序是 `--cc` → `CHPP_CC` → `PATH` 中的 `gcc`/`clang`/`cc` → Windows 常见 MinGW 路径 → `tcc` → 内置或受管的 TinyCC。两个后端的支持范围和剩余差异分别记录在 [docs/AOT.md](docs/AOT.md)、[docs/AOT_PARITY.md](docs/AOT_PARITY.md) 和 [docs/BACKEND.md](docs/BACKEND.md)。

## 包管理与内置模块

`chmm` 独立维护在 [chronospp-model-manager](https://github.com/polear234/chronospp-model-manager) 仓库中。启动 `chpp` 时会检查 `chmm`，缺少时自动安装最新版。`chmm` 默认使用英文界面，`chmm --install` 接受包名、本地 `.chm` 路径或 URL：

```bash
chmm --install string
chmm --install ./mypkg.chm
chmm --list
chmm --search json
chmm --info string
chmm --update
chmm --remove string
chpp pack ./mypkg -o out.chm
```

包会安装到 `~/.chronos/packages/<import>`，默认仓库是 [polear234/chronospp-packages](https://github.com/polear234/chronospp-packages)；可用 `CHMM_REPO` 和 `CHMM_PACKAGES_DIR` 覆盖仓库与安装目录。每个 `.chm` 是一个 ZIP 归档，根目录必须包含 `chm.json`：

```json
{
  "name": "mypkg",
  "import": "mypkg",
  "version": [1, 0, 0],
  "main": ["main/mypkg.chpp"],
  "requires": ["json"],
  "descriptions": ["README.md"]
}
```

`main[0]` 是 `import "<import>"` 使用的入口文件，其余 `main` 文件仍可按子路径导入；`requires` 列出依赖的包名，`descriptions` 列出 Markdown 说明文件。更完整的格式和发布流程见 [docs/MODULES.md](docs/MODULES.md)。

内置模块共 12 个：

| 模块 | 用途 |
|---|---|
| `math` | 数学函数与常量 |
| `json` | JSON 解析、序列化、格式化与校验 |
| `fs` | 文件、目录与路径操作 |
| `os` | 环境变量、工作目录、系统与二进制文件操作 |
| `crypto` | MD5/SHA/HMAC、`sha256File` 流式文件哈希、Base64/Hex、随机字节 |
| `stream` | `prints`/`cout <<` 输出与 `inputs >>` 输入 |
| `test` | `chpp test` 的测试收集与跳过 |
| `requests` | HTTP 请求 |
| `server` | 简单 HTTP 服务 |
| `process` | 子进程执行 |
| `ui` | 声明式 UI 组件（HTML 渲染） |
| `ffi` | 调用本地动态库 |

字符串操作通常是方法而不是全局函数，例如 `x.trim().upper()`；哈希使用 `h.has(k)`。不同编译后端支持的模块范围不同，详见 [docs/AOT_PARITY.md](docs/AOT_PARITY.md) 和 [docs/BACKEND.md](docs/BACKEND.md)。

## 命令行参考

| 命令 | 作用 |
|---|---|
| `chpp` | 启动交互式 REPL |
| `chpp run <file.chpp>` | 运行脚本；`chpp run -` 从标准输入读取 |
| `chpp build <file.chpp>` | 打包为独立可执行文件；支持 `-o <name>`、`-p <path>` |
| `chpp aot <file.chpp>` | AOT 转译为 Go 并编译为原生程序；支持 `-o`、`--emit-go`、`--target`、`--no-download` |
| `chpp cbe <file.chpp>` | 自研 C 后端编译为原生程序；支持 `-o`、`--emit-c`、`--emit-c-only`、`--cc`、`--target` |
| `chpp serve [dir] [-p port]` | 启动静态 HTTP 服务 |
| `chpp upgrade [--check]` | 检查或安装最新版本 |
| `chpp version` | 显示版本 |
| `chpp help` | 显示帮助 |

工程与开发命令包括：`chpp test`、`lint`、`fmt`、`doc`、`bench`、`check-upgrade`、`pack-standalone`、`unpack`、`impact`、`record`、`replay`、`run --profile`、`migrate --check`、`deps --health`、`explain`、`diff`、`watch`、`stats`。

| 环境变量 | 作用 |
|---|---|
| `CHPP_LANG=zh` | 切换 `chpp` 界面为中文（默认英文；`en` 显式指定英文） |
| `CHPP_GO` | `chpp aot` 使用的 `go` 可执行文件 |
| `CHPP_TOOLCHAINS_DIR` | 覆盖受管工具链缓存目录 |
| `CHPP_CC` | `chpp cbe` 使用的 C 编译器 |
| `CHMM_REPO` | 覆盖 `chmm` 的包仓库（`owner/repo`） |
| `CHMM_PACKAGES_DIR` | 覆盖 `chmm` 的安装目录 |

## 文档与资源

- [在线文档](https://polear234.github.io/doc/)：快速开始、语言指南、包管理、AOT、CBE 和 CLI
- [docs/README.md](docs/README.md)：技术文档索引
- [docs/AOT.md](docs/AOT.md) 和 [docs/AOT_PARITY.md](docs/AOT_PARITY.md)：AOT 用法与解释器对齐清单
- [docs/BACKEND.md](docs/BACKEND.md)：自研 C 后端的支持范围与限制
- [docs/NATIVE_UI.md](docs/NATIVE_UI.md)：跨平台原生窗口 / WebView 库与 `window` 模块
- [docs/MODULES.md](docs/MODULES.md)：模块系统、`chmm` 与 `.chm` 包格式
- [docs/TOOLING.md](docs/TOOLING.md) 和 [docs/DEVTOOLS.md](docs/DEVTOOLS.md)：工具链、编辑器和开发环境
- [CHANGELOG.md](CHANGELOG.md) 和 [BENCHMARK.md](BENCHMARK.md)：更新日志与基准测试
- [examples/](examples/)：示例脚本；[Releases](https://github.com/polear234/chronospp/releases) 与 [下载页](https://polear234.github.io/chronospp/)
- [chronospp-studio](https://github.com/polear234/chronospp-studio)：桌面编辑器与 Android IDE 源码
- [chronospp-model-manager](https://github.com/polear234/chronospp-model-manager)：独立的 `chmm` 包管理器
- [chronospp-packages](https://github.com/polear234/chronospp-packages)：官方包仓库

## 许可证

[MIT](LICENSE) — 可以自由使用、修改和再分发 Chronospp（包括商业用途），只需保留版权与许可声明。

---

<p align="center">
  Built by <a href="https://github.com/polear234">@polear234</a> and the Chronos Contributors
</p>
