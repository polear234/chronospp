# AI_Agent.md —— Chronospp 项目 AI 交接手册

> 这份文档写给**下一个接手这个项目的 AI 代理**。
> 它把散落在代码、README、发布记录和长期记忆里的知识汇总成一份可执行的上下文，
> 目的是让你在**不重新踩坑**的前提下继续推进项目。
>
> 仓库：<https://github.com/polear234/chronospp> ｜ 当前版本：**2.2.0**

---

## 目录

1. [项目是什么](#1-项目是什么)
2. [30 秒上手](#2-30-秒上手)
3. [仓库地图](#3-仓库地图)
4. [内部架构](#4-内部架构)
5. [语言语法速查](#5-语言语法速查)
6. [标准库与内置函数](#6-标准库与内置函数)
7. [命令行全量参考](#7-命令行全量参考)
8. [工程化工具链](#8-工程化工具链)
9. [构建系统](#9-构建系统)
10. [发布流程（最容易踩坑的地方）](#10-发布流程最容易踩坑的地方)
11. [Android IDE](#11-android-ide)
12. [Chronospp Studio](#12-chronospp-studio)
13. [已知限制与设计取舍](#13-已知限制与设计取舍)
14. [踩坑清单（务必先读）](#14-踩坑清单务必先读)
15. [代码修改指引](#15-代码修改指引)
16. [手机端 DSH 环境](#16-手机端-dsh-环境)
17. [协作规则](#17-协作规则)
18. [快速命令卡](#18-快速命令卡)

---

## 1. 项目是什么

**Chronospp** 是一门用 Go 实现的动态脚本语言，附带一整套工程化工具链和两个编辑器形态。

| 形态 | 说明 |
|------|------|
| `chpp` | 命令行解释器 / 编译器。跨平台（Linux / Windows / macOS / Android）。 |
| Chronospp Studio | 独立编辑器。Win32（RichEdit）+ GTK3 双实现，纯 C++ 零运行时依赖。 |
| Android IDE | WebView + WASM 的手机 IDE，可把脚本编译成 APK 或自包含 SH。 |

**产品名 Chronospp，仓库 polear234/chronospp，模块名 chronospp，解释器二进制 chpp。**
（历史上叫 PicoX / chronos / PicoChronos，均已废弃，不要再用。）

语言定位是"轻量但完整"：一等函数、闭包、类与接口、指针、强类型函数、模式匹配、
异常处理、模块系统、真并行，以及两个差异化特性——**变量时间旅行**和**事务性快照**。

---

## 2. 30 秒上手

```bash
export CHPP_SRC=/root/workspace/chronos      # 交叉编译时必需
cd /root/workspace/chronos

/root/gosdk/bin/go build -o /tmp/chpp .       # 构建
/root/gosdk/bin/go test ./...                # 测试（提交前必跑）

/tmp/chpp run examples/hello.chpp            # 跑脚本
/tmp/chpp                                  # 进 REPL
/tmp/chpp build app.chpp --can-unpack        # 编译并保留还原能力
```

**五条硬规矩**（详见 [§14](#14-踩坑清单务必先读)）：

1. 版本号在 **5 个地方**，改版本必须同步改全。
2. `go.mod` 的 `go 1.21` **不能动**，动了就 CI 全红。
3. 提交前必须 `/root/gosdk/bin/go test ./...` 通过。
4. **未经用户明确同意不许提交**（commit / push / tag）。
5. 重打 tag 后 release 可能卡在 draft，**下载链接全 404**。

---

## 3. 仓库地图

```
/root/workspace/chronos/
├── main.go              CLI 入口 + 命令分派（~430 行）
├── wasm_main.go         WASM 入口（浏览器 / Android）
├── embed.go             编译 / 加密 / 内嵌 payload（30 KB，最大的单文件）
├── standalone.go        pack-standalone 单文件打包
├── install.go           .chm 包管理（install/uninstall/list/search/info/freeze/pack）
├── upgrade.go           自更新
├── upgradecheck.go      版本检查
├── serve.go             静态服务器
│
├── ── 语言前端 ──
├── token/token.go       词法单元（53 种）
├── lexer/lexer.go       词法分析，支持 Unicode 标识符
├── ast/ast.go           抽象语法树（777 行）
├── parser/parser.go     Pratt 解析器（2129 行）
│
├── ── 语言后端 ──
├── object/              运行时对象 + 环境 + Traveller
│   ├── object.go        类型定义
│   ├── objects.go       全部对象实现（885 行）
│   └── traveller.go     时间旅行栈
├── interpreter/
│   ├── evaluator.go     求值器（3026 行，最大文件）
│   ├── builtins.go      内置函数表（约 294 行处闭合，新增插在闭合括号前）
│   ├── builtin_os.go    os / math / json / fs / crypto / stream / test / server
│   ├── builtin_os_js.go WASM 侧的模块注册表
│   ├── builtin_ffi*.go  FFI（purego v0.8.3，零 cgo）
│   ├── builtin_ui.go    交互式 UI 生成 HTML
│   ├── builtin_start.go 并发 start() / close()
│   ├── output.go        SetModuleReader / SetModuleExists（虚拟文件系统）
│   └── server_hook_nojs.go  ← 注意 !js 构建约束
│
├── repl/                交互式解释器（含 lineedit / term_*.go）
├── examples/            8 个示例脚本
├── scripts/             install.sh / install.ps1 / build-all.sh / msi/
├── docs/                ENGINEERING.md / TOOLING.md / DEVTOOLS.md / MODULES.md
└── .github/workflows/release.yml   唯一的 CI（同时管测试与发布）
```

核心代码规模（供判断改动影响面）：

| 模块 | 行数 |
|------|------|
| `interpreter/evaluator.go` | 3026 |
| `parser/parser.go` | 2129 |
| `object/objects.go` | 885 |
| `ast/ast.go` | 777 |
| `lexer/lexer.go` | 565 |
| `embed.go` | 30911 字节 |

---

## 4. 内部架构

### 4.1 执行流水线

```
源码 → lexer → token 流 → parser(Pratt) → AST → evaluator → object 值
```

**Pratt 解析器**：优先级由 token 表决定，`parsePrefixExpression` / `parseInfixExpression` 分派。
`registerPrefixFns` / `registerInfixFns` 是所有运算符的注册点。

**求值器**：`interpreter/evaluator.go` 里 `Eval(node)` 是总入口，按 AST 节点类型 switch。
函数调用 → `applyFunction`，类实例化 → `instantiate`，类字面量 → `evalClassLiteral`。

### 4.2 环境模型

- `object.Environment`：作用域链（父指针）。
- **闭包的关键**：`applyFunction` 必须保持 `fn.Env` 作为调用作用域。
  曾经把它换成全局环境，导致闭包捕获失效（`TestClosure` 报 `identifier not found: count`）。**别动这里。**
- `this` 在环境里的键名是 **`thisKey = "__this__"`**，不是字面量 `"this"`。

### 4.3 时间旅行（Traveller）

差异化特性。带历史栈的变量（`make traveller int hp = 100`）可以：

- `mark()` 打时间点 → `restore()` 回到该点
- `transaction` 块自动回滚
- `diff()` 对比变化

底层在 `object/traveller.go`，求值器在赋值路径上维护快照。

### 4.4 快照的局限

**快照是浅拷贝**：`withSnapshot` 的数组快照只记录长度，元素被覆写不会恢复。
这是已知限制，不是 bug，别当 bug 报。

### 4.5 运行时对象类型

```
Integer  BigInt  BigFloat  Float  String  Boolean  Nil  ReturnValue
StackFrame  Error  Range  Function  Builtin  Array  HashPair  Hash
Class  Instance  Method  Module  Interface  Pointer
Break  Continue  Snapshot  Timeline  Environment  MarkPoint
```

### 4.6 虚拟文件系统

解释器通过 `interpreter/output.go` 的 `SetModuleReader` / `SetModuleExists` 支持虚拟 FS：
- WASM 端从 JS 的 `chronosFiles` 读取
- Android IDE 存在 `localStorage` 的 `chronos.files` / `chronos.cur`

这样手机 IDE 里没有真实文件系统也能 `import` 本地脚本。

---

## 5. 语言语法速查

### 5.1 变量与类型

```chronos
make x = 10                    // 动态类型
make int n = 42                // 类型标注，赋值时校验
make string s = "你好"
make traveller int hp = 100    // 带历史栈
```

`let` 已全部改为 `make`（README 52 处同步过）。`make dict d = {}` 会把空数组字面量重写成哈希。

### 5.2 控制流

```chronos
if x > 5 { print("big") } elif x > 0 { print("small") } else { print("zero") }

for i in range(0, 3) { print(i) }

make i = 0
while i < 3 { i += 1 }
```

**`if` / `elif` / `else` 互斥**：命中一个分支后不再执行后面的分支。
`elif` 可以链式写多个，整条链最多只有一个最终 `else`。
`else if` 与 `elif` 等价。

> 🔴 这个互斥曾经是 bug（2.2.0 修复）：`parseIfExpression` 只检查
> `peekTokenIs(token.ELSE)`，导致 `elif` 没被挂到同一个 `IfExpression` 上，
> `elif` 变成独立的第二个 if、`else` 变成独立的第三个语句。
> 后果：`x == 1` 时会**同时**打印命中分支和 else 分支。
> 现在有 `interpreter/elif_test.go`（14 个用例）守着。

`for` / `while` 支持 `else`：自然结束或空迭代时执行，`break` 时不执行（Python 语义）。

```chronos
for i in range(10) {
    if i > 5 { break }
} else {
    print("没 break")      // 不会执行
}
```

解析侧是 `Alternative *BlockStatement` + `parseLoopAlternative()`。

### 5.3 函数与函数 else

```chronos
fn add(a, b) { return a + b }
make mul = fn(a, b) { a * b }       // 匿名函数
```

**函数 else 钩子**（1.9.x 引入）：函数体执行完就跑，**提前 return 也会执行**，不影响返回值。

```chronos
fn f() { return 42 } else { print("清理") }
print(f())    // 先打印"清理"，再打印 42
```

实现是 `applyFunction` 的 Function / Method / Class 三个分支以及 `instantiate()` 里注册的 defer。

> ⚠️ `evalClassLiteral` 必须把 `Alternative` 拷进方法的 `Function`。
> 解析器要在 `parseFunctionLiteral` 和 `parseMethod` **两处**都处理。

### 5.4 箭头函数

```chronos
make double = x => x * 2
make add = (a, b) => a + b
```

单参数形式注册为 `ARROWFN` 中缀，优先级**仅高于 LOWEST**。
括号形式用 lexer 的 `SaveState` / `RestoreState` 预判。

> 注意：箭头函数解析**降级为 FunctionLiteral**，不是独立的 AST 节点。

### 5.5 字符串插值

```chronos
make name = "世界"
print("你好，${name}！")         // 你好，世界！
print("计算：${n * 2 + 8}")      // 计算：92
```

- 双引号插值，单引号**不插值**（适合正则、模板）
- `\${` 转义成字面量
- 插值结果用 `str()` 转换

### 5.6 花括号字面量

| 写法 | 结果 |
|------|------|
| `{}` / `{1,2,3}` | **ARRAY** |
| `{"a":1}` / `{1:2}` | HASH |

用 `parserSnapshot` 区分：看首元素后是否有冒号。

> 🔴 **`{}` 是空数组，不是空哈希！**
> 这是写"字典类"代码最容易踩的坑。`make accounts = {}` 得到的是 ARRAY，
> 后续 `accounts["alice"] = ...` 会报 `array index must be integer`。
>
> **要空哈希必须写 `make dict accounts = {}`**（`dict` 标注会让解析器把空数组字面量改写成空哈希）。
>
> 验证：`make dict d = {}` → `type(d)` 是 `HASH`；`make e = {}` → `type(e)` 是 `ARRAY`。

### 5.6.1 保留字不能当变量名

以下词是**保留字**，当参数名或变量名会解析报错
（`expected parameter name, got FROM`）：

```
make  let  const  fn  return  if  else  elif  while  for  in
break  continue  true  false  nil  and  or  not
class  interface  struct  transaction  new  this  super
import  export  from  as  try  catch  finally  throw
match  case  default
```

> 特别注意 **`from`**：`import "x" from "y"` 用到它，所以
> `fn pay(from, to, amount, pwd)` 会失败，改成 `fn pay(src, to, ...)`。
> `to` **不是**保留字，可以放心用。

### 5.7 类与继承

```chronos
class Animal {
    name = ""
    init(name) { this.name = name }
    speak() { return this.name + " makes a sound" }
}

class Dog extends Animal {
    speak() { return this.name + " barks!" }
    info() { return super.speak() }
}

make d = new Dog("Buddy")
```

支持 `interface` / `implements`、多态、泛型（`specializeClass` 替换 T）。
类方法忘写 `this.` 时会给出**针对性提示**（1.7.0 加的）。

### 5.8 模式匹配与异常

```chronos
match value {
    case 1 { print("one") }
    case "s" { print("str") }
    default { print("other") }
}

try { risky() } catch e { print(e) } finally { cleanup() }
throw "boom"
```

`match` **仅值匹配**，不支持解构或守卫。

### 5.9 数据流（C++ 风格）

```chronos
prints << "Hello" << endl    // 输出并换行
prints << "不换行"

make n = 0
inputs >> n                  // 读入到已声明类型的变量
```

> ⚠️ 必须先 `import "stream"`。`prints` / `inputs` 走 `parseStreamExpression`，
> 复用 `token.SHL` / `token.SHR`，STREAM 优先级。
> `streamImported` 检查 `env.Get("stream")` 是否为 `*object.Module`。

### 5.10 指针与强类型函数

```chronos
make p = &x        // 取地址
make v = *p        // 解引用
make q = &arr[0]

fn add(a: int, b: int) -> int { return a + b }   // 强类型
fn voidFn(x: string) { }
```

解析器检测 `<typename> <name>(` 模式（`int`/`float`/`string`/`str`/`bool`/`void`/`any`）。
参数类型标注在 `extendFunctionEnv` 里用 `coerceToType` 强制转换。

### 5.11 并发

```chronos
make results = start(slow_a, slow_b)     // 真并行
make r = start(work(3), work(4))          // → [9, 16]
```

**三种 else 时机**：

| 写法 | 触发时机 |
|------|---------|
| `start(f() else {...})` | 单个任务完成时 |
| `start(a, b) else {...}` | 全部完成时 |
| 两者同时写 | 各按各的时间点 |

**中途取消**：

```chronos
make r = start(longTask(), killer()) else { print("结束了") }
// killer 里：close(longTask)
```

`close(fn)` 让目标函数的循环下一轮退出，返回已算出的部分；没在跑则返回 0。

实现：`start()` 用 `object.NewEnclosedEnvironment(env)` 为每个任务建子环境，
`outputMu` 串行化 print，panic 恢复成 Error 对象。
取消用 `Environment.cancelCheck func() bool` + `SetCancelCheck` / `Canceled` / `CopyCancelCheckTo`，
循环检查 `env.Canceled()` 返回 `CANCELED`（`cancelSignal`，`Type() == "CANCEL"`）。

### 5.12 管道与方法链

```chronos
make result = data
    |> filter(fn(x) { x > 0 })
    |> map(fn(x) { x * 2 })
    |> sum()
```

### 5.13 字符串操作

```chronos
make s = "Hello World"
print(s.upper())        // 方法，不是全局函数
print(s.lower())
print(s.trim())
print(s.length())       // 11
print(s.indexOf("o"))   // 4，找不到返回 -1
print(s.slice(0, 5))    // "Hello"，rune 安全
print(s.slice(-5))      // "World"，负数从末尾算
print(s.split(" "))     // ["Hello", "World"]
print(s.replace("o", "0"))
print(s.contains("World"))
print(s.concat("!"))
print(s.reverse())
print(s.join("-"))      // 数组方法
```

**链式调用**：`print(s.trim().upper())`。

> ⚠️ **不要写成 `upper(s)` / `trim(s)` / `slice(s, 0, 5)`**——
> 这些不是全局函数，会报 `identifier not found`。
> 全局函数只有 `len` `str` `int` `float` `type` `print` 这类，
> 详见 [§6.2](#62-全局内置函数-vs-字符串数组方法最容易搞混的地方)。

**取单个字符**：`make c = s[0]`。

**切片**（2.2.0 新增）：`s[1:3]`、`s[1:]`、`s[:3]`、`s[:]`，语义同 Python，详见 §6.2.1。

### 5.14 大数

`big int` / `big float` 是**语言内建**（`math/big`），不是库。

- `combineTypeWords` 映射 `long`/`long long` → big int，`long double` → big float
- `BigIntLiteral` **仅用于超出 int64 的字面量**
- `evalBigNumberInfixExpression` 用 `bigIntOperand` 保持整数精确

### 5.15 模块

```chronos
import "os"
import "math" as m
import "./local.chpp"
import "mylib"            // ~/.chronos/packages/mylib/
```

**导入顺序**：本地文件 → `~/.chronos/packages/` → 内置模块（`os`、`math` 等）。

`import "lib"` 绑定命名空间：调用写 `lib.helper(x)`，**不是**裸 `helper(x)`。

> `import` **无缓存**，每次导入都重新执行模块。

循环引用有检测。

### 5.16 国际化

标识符支持 Unicode：中文 / 日文 / 俄文均可命名。

### 5.17 类型转换

```chronos
make s = str(42)
make n = int("42")
make f = float("3.14")
make b = bool(1)
```

单方向的字符串→数字转换已实现。
`static_cast<T>(x)` 由 `parser.parseStaticCast` 降级成 `T(x)`。

> ⚠️ **反向转换（数字→字符串→数字）已被移除**，因为它破坏了 `TestTravellerTypeCheck`。
> 别"修复"这个。

---

## 6. 标准库与内置函数

### 6.1 内置模块

| 模块 | 用途 | 备注 |
|------|------|------|
| `os` | 系统操作 | |
| `math` | 数学 | |
| `json` | JSON | |
| `fs` | 文件系统 | |
| `crypto` | 加密摘要 | |
| `stream` | `prints <<` / `inputs >>` | **必须 import** |
| `test` | 单元测试框架 | `chpp test` 用 |
| `server` | 简易 HTTP 服务 | |
| `requests` | HTTP 客户端 | |
| `process` | 子进程 | |
| `ffi` | 动态库调用 | 纯 Go purego，零 cgo |
| `ui` | 交互式 UI | 生成 HTML + JS 回调 |

**WASM 与原生模块注册表是两套**：
- 原生：`interpreter/builtin_os.go`
- WASM：`interpreter/builtin_os_js.go`

> 两边**共享**的模块必须**不带 build tag**，例如 `interpreter/builtin_stream.go`。
> 反过来，`init()` 里调用只在另一侧存在的符号会**炸掉 WASM 构建**，
> 所以钩子注入要放在 `//go:build !js` 文件里（如 `interpreter/server_hook_nojs.go`）。

### 6.2 全局内置函数 vs 字符串/数组方法（**最容易搞混的地方**）

> ⚠️ **这是写 Chronospp 代码最常踩的坑。**
> `upper` / `trim` / `indexOf` / `slice` / `split` / `replace` / `contains` / `join`
> **不是全局函数**，它们是**字符串方法**，必须写成 `s.upper()`。
> 写成 `upper("ab")` 会报 `identifier not found: upper`。

**全局函数**（`interpreter/builtins.go` 的 `builtins` map，23-738 行）：

```
print  println  len  length  type  str  string  int  float  bool
abs  min  max  sum  product  floor  ceil  round  sqrt  pow  random
range  unique  flatten  zip  enumerate
now  elapsed  sleep  input  inputInt  inputFloat
push  pop  shift  unshift  keys  values
```

**字符串方法**（`stringMethods` map，741-958 行）——用 `s.xxx()`：

```
length  upper  lower  trim  contains  split  replace
slice  indexOf  concat  reverse  join
```

**数组方法**（`arrayMethods` map，961-1150 行）——用 `a.xxx()`：

```
length  push  pop  shift  unshift  insert  removeAt
indexOf  contains  slice  concat  clear  join  reverse  keys  values  has
```

**哈希方法**（`hashMethods` map，1153-1238 行）——用 `h.xxx()`：

```
length  keys  values  has  remove  get
```

`remove(key)` 删除一个键，返回是否真的删掉了（true/false）。
`get(key[, default])` 取键值，不存在时返回默认值（缺省 `nil`）。

新增全局内置函数：在 `interpreter/builtins.go` 的 `builtins` map 里，
**插在 738 行的闭合括号之前**。
新增方法：在对应的 `stringMethods` / `arrayMethods` / `hashMethods` map 里。

### 6.2.1 切片语法 `a[lower:upper]`（2.2.0 新增）

字符串和数组都支持切片，语义**与 Python 一致**：

```chronos
make s = "abcdef"
print(s[1:3])     // bc      下界 1，上界 3（不含）
print(s[1:])      // bcdef   上界省略 → 到末尾
print(s[:3])      // abc     下界省略 → 从开头
print(s[:])       // abcdef  全部
print(s[-2:])     // ef      负数从末尾算
print(s[1:100])   // bcdef   越界自动收敛，不报错
print(s[3:1])     // ""      下界大于上界 → 空串

make a = [1,2,3,4,5]
print(a[1:3])     // [2, 3]
```

规则：

| 规则 | 说明 |
|------|------|
| 下界缺省 | 为 `0` |
| 上界缺省 | 为长度 |
| 负数 | 从末尾算（`s[-2:]` = 最后两个字符） |
| 越界 | **自动收敛**到合法范围，不报错 |
| 字符串 | 按 **rune** 计数，中文安全（`"你好世界"[0:2]` → `"你好"`） |
| 结果 | 是**副本**，改原数组不影响已切出的切片 |
| 边界 | 必须是整数，否则报错 |

**旧写法仍然可用**：`s.slice(1, 3)` 是等价的（`slice` 是字符串/数组**方法**）。

实现：`ast.IndexExpression` 增加 `Upper Expression` 和 `IsSlice bool` 字段；
`parser.parseIndexExpression` 处理冒号；`interpreter.evalSliceExpression` 求值。


### 6.2.2 整数除法

`/` 是**整数除法**，`7 / 2 == 3`（不是 2.5）。
需要浮点结果时显式转换：`make f = float(7) / 2`。

### 6.2.3 其它实测确认的细节

| 写法 | 行为 |
|------|------|
| `s[0]` | 取单个字符（字符串下标） |
| `s.indexOf("C")` | 找不到返回 `-1` |
| `str(x)` | 唯一的数字→字符串转换 |
| `s.trim()` / `s.upper()` | 链式调用可行：`s.trim().upper()` |
| `make s = "abc" print(s[1:3])` | **解析错误**，见 §6.2.1 |


### 6.3 交互式 UI

```chronos
import "ui"

ui.title("我的应用")
ui.text("欢迎")
ui.button("点我", fn() { print("Hello!") })
ui.input("你的名字", fn(name) { print(name) })
ui.slider("音量", 0, 100, 50, fn(v) { print(v) })
ui.checkbox("启用", true, fn(on) { print(on) })
ui.select("颜色", ["红","绿","蓝"], fn(c) { print(c) })
ui.list(["任务1", "任务2"])
ui.progress(75)

make html = ui.show()
```

每个组件返回**元素引用**，可随时 `label.update("新文本")` 做局部更新（不重建 DOM）。

手机 IDE 编译出的 APK 内置 WebView，`ui.show()` 直接渲染。

---

## 7. 命令行全量参考

```
chpp                              进入 REPL
chpp run <file.chpp>              运行脚本
chpp run -                        从 stdin 读源码并运行
chpp build <file.chpp>            编译成独立可执行文件
chpp build <file.chpp> -o <name>  自定义输出名
chpp serve [dir] [-p port]        静态服务器
chpp upgrade [--check]            自更新

# 工程化
chpp impact <file:line>           变更影响分析（调用者 + 测试）
chpp record <file.chpp>           录制一次运行
chpp replay <file.chpprec>        回放录制
chpp run --profile <file.chpp>    函数级性能剖析
chpp migrate --check <file.sql>   SQL 迁移风险检查
chpp deps --health                依赖健康度
chpp explain <file.chpp>          代码讲成人话
chpp diff <old> <new>             语义对比
chpp watch <file.chpp>            保存即执行
chpp stats <dir>                  代码统计与复杂度

# 开发
chpp test <file|dir>              跑测试（import "test"）
chpp lint <file|dir>              静态检查
chpp fmt <file|dir> [-w]          格式化
chpp doc <file|dir>               从 /// 注释生成 API 文档
chpp bench <a> <b> [-n N]         基准 / 对比
chpp check-upgrade <dir>          升级兼容性检查
chpp pack-standalone <f> [-o]     脚本 + 依赖打成单文件
chpp unpack <binary> [key] [-o]   从编译产物还原源码

# 包管理
chpp install <pkg.chm | name>     安装包
chpp uninstall <name>             卸载
chpp list                         已装包列表
chpp search [keyword]             搜索
chpp info <name>                  包详情
chpp freeze                       列出已装版本
chpp pack <dir> [-o out.chm]      目录打包成 .chm

chpp version / chpp help
```

**别名**：每个命令都接受 `-cmd` / `--cmd` 形式。

### 7.1 编译与还原（2.1.0 新）

```bash
$ chpp build app.chpp                    # 默认封存：能跑，不能还原
$ chpp unpack app
error: 该产物已封存，不支持还原源码
       需要还原能力时，编译请加 --can-unpack

$ chpp build app.chpp --can-unpack       # 打印还原密钥
  还原密钥（请妥善保存，unpack 时需要）:
    LM2N-SN6W-FLGB-FMFK-FOJ6-IAY7-O7ZJ-ZJHY

$ chpp unpack app LM2N-SN6W-FLGB-...    # 还原源码
$ chpp unpack app AAAA-BBBB-CCCC-DDDD
error: 密钥不正确，无法还原源码
$ chpp unpack app                        # 不给密钥
error: 这是加密产物，需要提供还原密钥
```

| 编译方式 | 能运行 | 能还原 | 打印密钥 |
|---------|-------|-------|---------|
| `chpp build app.chpp`（默认） | ✓ | ✗ 封存 | 否 |
| `chpp build app.chpp --can-unpack` | ✓ | ✓ 需密钥 | 是 |
| `chpp build app.chpp -p` | ✓ | ✓ 直接可读 | 否 |

密钥输入**容错**：连字符可省、大小写不敏感、空格忽略。

### 7.2 交叉编译（2.1.0 新）

```bash
chpp build app.chpp --target windows          # 架构沿用本机
chpp build app.chpp --target windows arm64
chpp build app.chpp --target windows amd64
chpp build app.chpp --target linux
chpp build app.chpp --target darwin arm64
chpp build app.chpp --target android arm64
```

- 平台：`linux` / `windows` / `darwin` / `android`
- 架构：`amd64`（别名 x86 / x86_64 / 64）、`arm64`（别名 aarch64）
- 架构省略时**沿用 `runtime.GOARCH`**
- 在 arm64 Linux 上 `--target windows` 得到的是 **Windows ARM64**

**需要 Go 工具链**，并设 `CHPP_SRC` 指向源码根目录：

```bash
export CHPP_SRC=/root/workspace/chronos
```

实现方式：跨平台时**现场 `go build` 目标平台 chpp 作为 base**，
缓存到 `CHPP_TARGET_CACHE` 或 `~/.chronos/targets/`，同平台直接读自身二进制。

> `standalone.go` 用 `filepath.Rel(baseDir, c)` 修复依赖路径。
> 早期写成 `filepath.Rel(filepath.Dir(baseDir), c)` 多退一层目录，导致产物在空目录跑不起来。

### 7.3 加密设计细节（2.1.0）

| 项 | 值 |
|----|----|
| 算法 | AES-256-CTR |
| 可还原 magic | `CHRONOS_PAYLOAD_K1` |
| 封存 magic | `CHRONOS_PAYLOAD_S1` |
| payload 布局 | `[盐16][混淆运行密钥40][校验标签32][密文]` |

- 校验用 **sha256 标签 + `subtle.ConstantTimeCompare`**（防时序攻击）
- 运行密钥用**位置相关掩码打散** + 校验尾
- 密钥格式：8 组 4 位 Base32，如 `XXXX-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX`

> ⚠️ 这层加密是**混淆不是密码学保护**。运行密钥内嵌在产物里（程序要能自解密），
> 所以它防的是 `strings` / `hexdump` 直接读出源码，**不是**抵抗针对性逆向。
> README「已知限制」里已如实写明，不要夸大宣传。

---

## 8. 工程化工具链

详见 `TOOLS.md` 和 `docs/ENGINEERING.md`（工程化）、`docs/DEVTOOLS.md`（开发工具）。

### 8.1 变更影响分析 `impact`

```bash
chpp impact src/app.chpp:42
```
找出该行的调用者链与相关测试，评估改动波及面。

### 8.2 生产错误复现 `record` / `replay`

```bash
chpp record app.chpp        # 录制运行 → app.chpprec
chpp replay app.chpprec     # 本地确定性回放
```

### 8.3 性能剖析 `run --profile`

零配置，输出函数级耗时。

### 8.4 数据库迁移检查 `migrate --check`

读 `.sql` 文件，检测危险操作（删列、改类型、无默认值加非空列等）。

### 8.5 依赖健康度 `deps --health`

依赖树分析、循环检测、孤儿依赖。

### 8.6 代码讲成人话 `explain`

`chpp explain app.chpp` → 自然语言描述脚本在干什么。

### 8.7 语义对比 `diff`

`chpp diff old.chpp new.chpp` → 不看文本看语义变化。

### 8.8 保存即执行 `watch`

`chpp watch app.chpp` → 文件变了自动重跑。

### 8.9 代码统计 `stats`

`chpp stats <dir>` → 行数、复杂度、文件分布。

### 8.10 开发工具

| 工具 | 用途 |
|------|------|
| `chpp test` | 跑 `import "test"` 的测试 |
| `chpp lint` | 静态检查 |
| `chpp fmt` | 格式化（`-w` 原地写） |
| `chpp doc` | 从 `///` 注释生成 API 文档 |
| `chpp bench` | 基准测试 / 两个实现对比 |
| `chpp check-upgrade` | 检查升级兼容性 |
| `chpp pack-standalone` | 脚本 + 递归依赖打成单文件 |

`pack-standalone` 用 magic `CHRONOS_BUNDLE_V1!`（明文）/ `CHRONOS_BUNDLE_E1!`（加密），
布局与 `build` 相同：`[base][payload][size][magic]`。

### 8.11 典型工作流

```bash
# 接手新项目
chpp stats . && chpp deps --health

# 日常开发
chpp fmt . -w && chpp lint . && chpp test .

# 重构
chpp impact src/x.chpp:30   # 先看波及面
# ...改代码...
chpp test . && chpp diff old.chpp new.chpp

# 上线前
chpp check-upgrade . && chpp pack-standalone main.chpp -o app

# 排查线上问题
chpp record bug.chpp         # 复现环境录制
chpp replay bug.chpprec      # 本地回放
```

---

## 9. 构建系统

### 9.1 工具链

| 工具 | 路径 / 版本 |
|------|------|
| Go | `/root/gosdk/bin/go`（**1.22.5**，linux/arm64） |
| `go.mod` | `module chronospp`，`go 1.21`（**不可动**），依赖 `github.com/ebitengine/purego v0.8.3` |
| Android SDK | `/root/Android/Sdk` |
| build-tools | `34.0.0`（**不要升级**） |
| platform | `android-34` |
| JDK | 17（**不要用 21**） |

### 9.2 常用构建命令

```bash
# CLI
/root/gosdk/bin/go build -o chpp .

# WASM（Android IDE 运行时）
GOOS=js GOARCH=wasm /root/gosdk/bin/go build -trimpath -ldflags "-s -w" \
  -o ../chronospp-studio/android/app/src/main/assets/chronos.wasm .

# Android 原生二进制
GOOS=android GOARCH=arm64 /root/gosdk/bin/go build -trimpath -ldflags "-s -w" -o chpp .
```

### 9.3 APK 构建顺序（**不能颠倒**）

```bash
cd ../chronospp-studio/android
./build-apk.sh --bare app/src/main/assets/template.apk   # ① 先建模板
./build-apk.sh /sdcard/Download/DSH-Go/chronos-ide.apk   # ② 再建 IDE
```

**必须先编译 chronos.wasm，再重建 template.apk，最后建 IDE APK。**

`build-apk.sh` 的内部流程：
`javac` → `d8` → `aapt package` → `zip` → `zipalign` → `apksigner sign`。

**签名**：`../chronospp-studio/android/chronos.keystore`，alias `chronos`，密码 `android`。
该 keystore **必须提交进仓库**——IDE 运行时用 `getAssets().open("chronos.keystore")` 读它，
缺失会抛 `java.io.FileNotFoundException: chronos.keystore`。

### 9.4 版本号在 5 个地方

| 文件 | 位置 |
|------|------|
| `Makefile` | `VERSION := 2.2.0` |
| `main.go` | `var version = "2.2.0"` |
| `wasm_main.go` | `var version = "2.2.0"` |
| `scripts/install.sh` | `VERSION="2.2.0"` |
| `scripts/install.ps1` | `$Version = "2.2.0"` |

外加 Android：
| `../chronospp-studio/android/app/src/main/AndroidManifest.xml` | `android:versionCode="201"` / `android:versionName="2.1.0"` |

> **versionCode 必须与版本号对应**。2.2.0 对应 202。
> 漏改会让用户装不上覆盖升级（versionCode 不递增会被系统拒绝）。

### 9.5 CI（`.github/workflows/release.yml`）

**唯一触发条件**：推 `v*` tag，或手动 `workflow_dispatch`。
**推 master 不会构建。**

```
test              → vet + test
build             → 6 平台矩阵（windows/darwin/linux × amd64/arm64）
package-windows   → MSI（WiX v3）+ 便携 ZIP
package-deb       → deb
build-android-bin → Android 原生二进制 + MT 管理器包
package-android   → WASM 运行时 + IDE APK
release           → 汇总上传 16 个资产
```

`release` 依赖 `[build, package-windows, package-deb, package-android]`。

### 9.6 发布产物命名

```
chpp-<goos>-<goarch>[.exe]
chpp-<version>-windows-<arch>.msi / .zip
chpp_<version>_<arch>.deb
chronos-ide-<version>.apk
chpp-android-<version>.tar.gz
SHA256SUMS.txt
```

---

## 10. 发布流程（最容易踩坑的地方）

```bash
# 0. 确认版本号 5 处同步（见 §9.4）
# 1. 测试
/root/gosdk/bin/go test ./...
# 2. 提交 + 打 tag
git add -A && git commit -m "release 2.1.0: ..."
git tag v2.1.0 && git push origin master --tags
# 3. 等 CI（14 个 job）
gh run watch <run-id>
# 4. 检查 release 是否发布（见下）
# 5. 校验
aapt dump badging <apk> | grep -E "targetSdkVersion|launchable-activity"
```

### 🔴 坑 1：release 卡在 draft

**症状**：CI 全绿、资产上传了，但所有下载 URL 返回 404，`gh api .../releases/tags/<tag>` 也 404。

**根因**：重打 tag 后 CI 创建的 release 停在 `draft: true`，没有发布。

**诊断**：

```bash
gh api repos/polear234/chronospp/releases --jq '.[0] | {id, tag: .tag_name}'
gh api repos/polear234/chronospp/releases/<id> --jq '{tag_name, draft}'
```

**修复**：

```bash
gh api -X PATCH repos/polear234/chronospp/releases/<id> \
  -f draft=false -f tag_name=<tag>
```

另一个诊断信号：资产的 `browser_download_url` 里出现 `untagged-<sha>` 而不是你的 tag 名。

### 🔴 坑 2：MSI 的 ARPNOMODIFY 重复

**症状**：`error LGHT0091 : Duplicate symbol 'Property:ARPNOMODIFY' found`

**根因**：`scripts/msi/chronos.wxs` 第 33 行的 `<Property Id="ARPNOMODIFY" Value="1" />`
与 `WixUI_Minimal` 自带的同名属性冲突。

**修复**：删掉那一行。

> 本机 `wixl` 无法解析 WiX UI 扩展元素，MSI 的 UI **只能靠 CI 的 WiX v3 candle/light 验证**。

### 🔴 坑 3：WiX 属性必须是纯 ASCII

WiX v3 的 MSI 属性必须纯 ASCII（codepage 1252），写 `Product/@Codepage="936"` 无效，
candle 会报 **LGHT0311**。
快捷方式还要有自己的 Component 带 HKCU RegistryValue 作 KeyPath，否则 **LGHT0204 ICE43**。

### 🔴 坑 4：go.mod 的 Go 版本

`go.mod` 必须保持 `go 1.21`。
`go get` 把它提到 1.25.0 会让 CI 工具链不匹配 → 全红。
修复：`go mod edit -go=1.21`。

### 🔴 坑 5：go vet 的 uintptr

`go vet` 拒绝 `uintptr` → `unsafe.Pointer` 的直接转换。
用 `addrToPtr` 配合 `unsafe.Add` / `unsafe.Slice`。

### 🔴 坑 6：R8 在 JDK 21 上 NPE

R8 8.2.2 在 JDK 21 下会 NPE（`MainActivity$Bridge$1.class`）。
CI **必须用 JDK 17**。build-tools **必须锁 34.0.0**（更高版本编出的 class 用 34.0.0 的 D8 处理会触发内部 NPE）。

CI 里还要**清掉 apksigner.jar 的 META-INF** 再喂给 D8。

### 🔴 坑 7：apksigner 的 minSdkVersion

不要调 `SignerConfig.Builder.setMinSdkVersion(26)`，否则报
`SDK targeted signing config is only supported with the V3 signature scheme on Android P (SDK version 28) and later`。

### 🔴 坑 8：resources.arsc 必须 STORED

`Targeting R+ requires the resources.arsc of installed APKs to be stored uncompressed and aligned on a 4-byte boundary`

→ `resources.arsc` 必须是**第一个条目**、**STORED**、**无 extra field**、**offset 44**。

### 🔴 坑 9：模板包名不能与 IDE 相同

模板 APK 的包名 `com.chronos.script` 必须与 IDE 的 `com.chronos.ide` **不同**。

### 🔴 坑 10：manifest 的 targetSdk

必须写 `<uses-sdk android:minSdkVersion="21" android:targetSdkVersion="34"/>`，
否则报 `-26: Package ... new target SDK 0 doesn't support runtime permissions but the old target SDK 34 does.`

### 🔴 坑 11：安装脚本的版本校验

`install.sh` / `install.ps1` 会**先运行候选二进制的 `version`**，要求精确匹配 `Chronos $VERSION`。
`--force` / `-Force` 可跳过。

---

## 11. Android IDE

- 包名 `com.chronos.ide`，当前 versionCode 202 / versionName 2.2.0
- **WebView + WASM** 架构：`assets/index.html` + `assets/chronos.wasm` + `assets/wasm_exec.js`
- 支持 SAF 导入/导出、编译成 APK、编译成 SH、仅运行时模式
- `MainActivity.rewriteTemplate` 复制 `assets/template.apk`，
  替换 `assets/script.chpp` 和 manifest 包名，把用户脚本注入运行时页面

**虚拟文件系统**：无真实文件系统时也能 import 本地脚本，
通过 `localStorage` 的 `chronos.files` / `chronos.cur`。

**语法检查**：WASM 侧 `chronosCheck` 只做 parse；
IDE 的 `syntaxCheck()` 在有语法错误时**拒绝**构建 APK / SH。

### 11.1 WASM 运行时的同步性约束（**改 WASM 代码前必读**）

这三条是实测出来的硬约束，**违反了会直接死锁**：

| 约束 | 说明 |
|------|------|
| JS 调 Go 是**同步**的 | `chronosRun(script)` 会阻塞 JS 直到 Go 返回 |
| Go 调 JS 也是**同步**的 | `js.Global().Call(...)` 直接拿返回值 |
| **Go 侧不能挂起等待** | Go 一旦阻塞在 channel 上，JS 事件循环被冻结 → 用户输入框的按键事件永远派发不到 → Go 运行时判定 `all goroutines are asleep - deadlock!` 并退出 |

**最终方案：脚本在后台 goroutine 里跑，网页内输入框**（2.2.0）

关键认识（实测得出）：

| 事实 | 后果 |
|------|------|
| JS 调 Go 是**同步**的 | `chronosRun` 返回前 JS 栈冻结 |
| Go 在 `chronosRun` 栈里挂起 | JS 事件循环冻结 → 按键事件派发不到 → Go 判定 `all goroutines are asleep - deadlock!` |
| Go 在**后台 goroutine** 里挂起 | JS 事件循环自由，Go 运行时不死锁 |

所以架构是：

```
JS: chronosRun(src)  →  立即返回（"{}"）
        ↓ 后台 goroutine
Go: 执行脚本 → 调 askInput(prompt)  →  挂起在 channel 上
        ↓
JS: 显示输入栏（用户打字）
        ↓ 用户点「发送」
JS: chronosInputReady(value)  →  值进 channel
        ↓
Go: 恢复执行 → chronosFinished(json) 通知结束
```

配套的三件事：

1. **`runJS` 立即返回**，真正的执行放 `go func()`。
2. **`main()` 里注册 `setInterval` 心跳**（200ms 空回调），
   否则 Go 运行时在所有 goroutine 阻塞时会误判死锁。
3. **输出流式推送**：`streamWriter` 每次 `Write` 调 JS 的 `chronosStream(text)`，
   前端实时追加到输出区。
   原来 `execute()` 用 `bytes.Buffer` 收集全部 `print`，脚本跑完才返回，
   导致 `input()` 等待时**用户看不到任何提示字**。

`input()` 的提示字走 `chronosStream` 推给输出区
（`ReadInput` 在 `inputFunc != nil` 时不会自己打印 prompt）。
用户输入的内容由前端回显到输出区（`sendInput` 里 `streamPush(v + '\n')`），
若提示字末尾没换行，先补一个换行再回显。

改动涉及三个文件，**要一起改**：

| 文件 | 职责 |
|------|------|
| `wasm_main.go` | `runJS` 异步化；`chronosInputReady` 接收输入；`setInput` 挂起等 channel；`streamWriter` 输出流 |
| `../chronospp-studio/android/app/src/main/assets/index.html` | `chronosStream` / `askInput` / `chronosFinished`；输入栏 DOM + CSS；`sendInput` 回显 |
| `../chronospp-studio/android/app/src/main/assets/runtime-index.html` | 同上（编译成 APK 后的运行时页面） |

**前端没有 `askInput` 时降级**到浏览器原生 `prompt()`
（Android 里由 `MainActivity.onJsPrompt` 弹原生对话框）。

**验证方法**（不用真机也能测）：

```bash
GOOS=js GOARCH=wasm /root/gosdk/bin/go build -o /tmp/chronos.wasm .
# 用 node + assets/wasm_exec.js 模拟 WebView：
#   覆盖 globalThis.chronosStream / globalThis.askInput
#   覆盖 globalThis.chronosInputReady 模拟用户输入
# 注意：go.run(instance) 必须放在脚本最末尾，它是 async 且不会 resolve
```

> ⚠️ Node 里测 WASM 的坑：`go.run(instance)` 会占住主线程，
> 所以它**必须放在文件最后**；在它之前注册的 `setTimeout` / `setInterval` 才会被执行。


---

## 12. Chronospp Studio

- 仓库：<https://github.com/polear234/chronospp-studio>（分支 **main**，注意与主项目的 master 不同）
- 当前版本 **1.6.0**
- 源码：`src/studio_win32.cpp`（80 KB）+ `src/studio_gtk.cpp`（104 KB）

### 12.1 特性

- VS Code Dark+ 配色，实时语法高亮（`.chpp` / `.chr` / `.px` 都认）
- 行号 + 当前行高亮，多标签编辑，标签上有未保存标记
- 侧栏文件树自动扫描当前目录（递归深度 5-6，滤掉隐藏目录 / node_modules / dist / build）
- F5 运行，输出显示在底部面板；F6 调试，F7/F8 单步
- Ctrl+B 编译成独立可执行文件
- Ctrl+F 查找替换（`tag_curmatch`）、括号匹配、自动缩进 / 自动配对、Ctrl+Space 自动补全
- 输出里的 `line N` 可点击跳转，另有「问题列表」面板
- 内置设置：字号、Tab 宽度、自动换行、自动保存、行号、状态栏、中英文切换
- 检查更新：直接查 GitHub Releases
- **零运行时依赖**：Windows 静态链接单 exe；Linux 只依赖系统自带 GTK3

### 12.2 Win32 实现要点

编辑器用 **`RichEdit`（`MSFTEDIT_CLASS`）+ `CHARFORMAT2` 真彩色文字**，
配 `g_inEdit` 重入标记。
（早期版本用 EDIT 控件 + 父窗口自绘高亮，靠文字设背景色透出，已整体重写。）

其他 Win32 细节：
- `EditSubclassProc` 处理 `WM_CHAR` / `WM_KEYDOWN`
- 侧栏 / 标签栏在 `WM_PAINT` 里自绘
- `WM_LBUTTONDOWN` 命中测试
- `InputBoxW` 做输入框

### 12.3 构建

```bash
# Linux / GTK3
g++ -O2 src/studio_gtk.cpp -o out $(pkg-config --cflags --libs gtk+-3.0)

# Windows / MinGW-w64
x86_64-w64-mingw32-g++ -O2 -municode -mwindows -static -static-libgcc -static-libstdc++ \
  src/studio_win32.cpp -o out.exe \
  -lcomctl32 -lshlwapi -lcomdlg32 -lgdi32 -luser32 -lshell32 -lwinhttp -lurlmon
```

需要 `libgtk-3-dev` + `pkg-config`。

> ⚠️ release 的 `ChronosppStudio-linux` 二进制要 **GLIBC 2.38**，
> 在 glibc 2.35 的机器（Ubuntu 22.04）上**跑不了**，必须源码编译。

### 12.4 调试器

`chpp` 内置调试器：断点、单步、调用栈、变量查看。
命令行用法见 README「调试器」节，嵌入用法（Studio / 工具集成）也在那一节。

---

## 13. 已知限制与设计取舍

**不要把这些当 bug 去"修"**：

| 限制 | 说明 |
|------|------|
| 无正则库 | `regex` 未实现，用 `ffi` 或外部命令代替 |
| `import` 无缓存 | 每次导入都重新执行模块 |
| `match` 仅值匹配 | 不支持解构或守卫 |
| 编译产物 ≈ 解释器体积 | 是**打包不是 AOT 编译**，约 10 MB |
| 快照是浅拷贝 | 数组快照只记长度，元素覆写不恢复 |
| 加密是混淆非保护 | 密钥在二进制内，能逆向的人仍可提取 |
| 箭头函数降级 | 解析成 FunctionLiteral，非独立 AST 节点 |
| 数字→字符串→数字 反向转换已移除 | 会破坏 `TestTravellerTypeCheck` |

---

## 14. 踩坑清单（务必先读）

除 [§10](#10-发布流程最容易踩坑的地方) 的发布类坑，还有这些：

### 语言实现

| 坑 | 说明 |
|----|------|
| 闭包作用域 | `applyFunction` **必须**保持 `fn.Env` 作调用作用域，换成全局环境会破坏闭包 |
| `this` 的键名 | 是 `thisKey = "__this__"`，不是 `"this"` |
| 函数 else | `evalClassLiteral` 要拷 `Alternative` 进方法；parser 要在 `parseFunctionLiteral` **和** `parseMethod` 两处处理 |
| 循环 else | 自然结束/空迭代执行，`break` 时不执行，返回 NIL |
| `start()` 的两层 else | `parseCallExpression` 在 RPAREN 后（整体）+ `parseListElement` 在参数内（单任务） |
| `prints` / `inputs` | 必须 `import "stream"` |
| `make dict d = {}` | 解析器要重写空数组字面量为哈希 |
| BOM | 源码带 BOM 会报 `unexpected token ILLEGAL ("\ufeff")`，`lexer.New()` 已处理 |
| 布尔运算 | `true or false` 曾报 `type mismatch: BOOLEAN or BOOLEAN`；已加 `&&`/`\|\|`/`and`/`or` + `logicalTruthy()`（0 为假） |
| 缺 `}` 报错 | `line N: expected } but reached end of input` |
| 箭头函数优先级 | `ARROWFN` 仅高于 LOWEST |
| 大数 | `BigIntLiteral` 只用于超 int64 字面量 |
| **字符串方法是方法不是全局函数** | `upper(trim(x))` 报 `identifier not found`；必须 `x.trim().upper()` |
| **`{}` 是空数组不是空哈希** | `make d = {}` → ARRAY；`d["k"]=v` 报 `array index must be integer`。要空哈希用 `make dict d = {}` |
| **`has` 是哈希方法不是全局函数** | `has(h, k)` 报 `identifier not found`；用 `h.has(k)` |
| **`from` 是保留字** | 不能当参数名/变量名；`fn pay(from, to, ...)` 解析失败，改用 `src` |
| **切片有原生语法了** | `s[1:3]` 现在可用（2.2.0 新增）；`s.slice(1,3)` 仍然可用 |
| **整数除法** | `7 / 2 == 3`；要小数用 `float(7) / 2` |
| `indexOf` 找不到 | 返回 `-1`，不抛错 |

### 构建 / 平台

| 坑 | 说明 |
|----|------|
| WASM 构建 | `init()` 里调 !js-only 符号会炸；钩子放 `//go:build !js` 文件 |
| 模块注册表 | WASM 用 `builtin_os_js.go`，原生用 `builtin_os.go`；共享模块不带 build tag |
| 本机 aapt2/zipalign | 是 x86-64，本机（arm64）跑不了，缺 `qemu-x86_64-static` 的 `/lib64/ld-linux-x86-64.so.2` |
| 本机无 Gradle | 因为上面这条，Android 构建走 `build-apk.sh` 手搓，不走 Gradle |
| proot 环境 | 无 systemd / cron |
| `/sdcard` | **noexec**，不能直接执行；`/data/local/tmp` 可执行可写（非 root 也行） |
| 版本号 | 5 处 + manifest 的 versionCode |

### 项目管理

| 坑 | 说明 |
|----|------|
| 提交 | **未经用户明确同意不许 commit / push / tag** |
| release draft | 见 §10 坑 1 |
| CI 触发 | 只有 `v*` tag 或 `workflow_dispatch`，推 master 不构建 |
| `raw.githubusercontent.com` | 不可达；`chpp install` 优先用 api.github.com Contents API |

---

## 15. 代码修改指引

### 15.1 加一个内置函数

1. 在 `interpreter/builtins.go` 的 `builtins` map 里加（**插在约 294 行闭合括号前**）。
2. 需要新类型支持就在 `object/objects.go` 加对象类型。
3. 写测试到 `interpreter/*_test.go`。
4. `/root/gosdk/bin/go test ./...`。

### 15.2 加一个语言特性

1. `token/token.go` 加 token 类型。
2. `lexer/lexer.go` 加词法规则。
3. `ast/ast.go` 加 AST 节点。
4. `parser/parser.go` 加解析函数 + 注册到 `registerPrefixFns` / `registerInfixFns`。
5. `interpreter/evaluator.go` 加求值分支。
6. 若涉及 WASM，检查 `!js` 构建约束。

### 15.3 改 Android IDE

**顺序不能颠倒**：

1. 编译 `chronos.wasm` → `../chronospp-studio/android/app/src/main/assets/chronos.wasm`
2. 重建 template.apk → `../chronospp-studio/android/app/src/main/assets/template.apk`
3. 重建 IDE APK → `cd ../chronospp-studio/android && ./build-apk.sh <out.apk>`

### 15.4 改 Studio

- Win32 和 GTK 是**两份独立实现**，改一个不会自动同步另一个，**两处都要改**。
- Win32 改高亮逻辑要在 `g_inEdit` 重入标记内操作。
- 改完用 `build.sh` 或上面的 g++ 命令本地验证。

### 15.5 提交前检查清单

```bash
/root/gosdk/bin/go test ./...                    # 必须全绿
git diff --stat                                # 确认没误改版本号 / go.mod
grep -n "VERSION" Makefile && grep -n "var version" main.go wasm_main.go
```

---

## 16. 手机端 DSH 环境

本项目的主要开发环境在 DSH 手机上（proot Ubuntu 24.04，arm64，免 Root）。

### 16.1 目录

| 路径 | 内容 |
|------|------|
| `/root/workspace/` | 工作区根目录 |
| `/root/workspace/chronos/` | **Chronospp 主仓库**（canonical） |
| `/root/workspace/chronospp-studio/` | Studio 仓库 |
| `/sdcard/Download/DSH-Go/` | **给用户的产出放这里** |
| `/sdcard/Download/Chronos/` | 手机上的源码副本 |
| `/sdcard/Download/Chronos-installer/` | 安装器 |
| `/root/.local/bin/` | 已安装的 `chpp` / `ChronosppStudio` |

### 16.2 ADB 通道

固定 `127.0.0.1:5555`，走本机回环：

```bash
setprop persist.adb.tcp.port 5555
setprop persist.adb.tls_server.enable 0
# 重启 adbd 后生效
```

- 落在 `u:r:shell:s0` 域
- 不需要 WiFi、不耗流量、重启自动恢复
- **不要自己执行 `adb tcpip`**，固定端口由用户在插件面板点「固定端口」

### 16.3 框架命令被封

澎湃 OS（HyperOS）封死 `shellCommand` 入口：
`pm` / `am` / `settings` / `input` 经该通道全部返回 `Failed transaction (2147483646)`，
**即使 root（u:r:ksu:s0 域）也不通**。

但 `dumpsys` / `service list` / `screencap` 直连 binder **可用**。

**解法**：adb 回环连接落在 shell 域，所以走 adb 通道可以。

### 16.4 用户交互红线

- 登录、支付、验证码、删除用户重要数据 → **永远不通过 adb 执行**，交给用户
- 系统级/写入操作（安装 APK、`settings put`、`input tap`、`am start`、强停、重启、清数据）→ **先征得用户同意**
- 只读查询（`devices`、`getprop`、`pm list`、`dumpsys`、`logcat`、`screencap`、`uiautomator dump`）→ 可直接执行

### 16.5 其它机器

| 机器 | 地址 | 说明 |
|------|------|------|
| Windows 电脑 | Tailscale `100.86.84.93`，用户 `seewo` | 装了 Chronos + Notepad++，**访问不了 GitHub** |
| Linux 电脑 | `192.168.10.10`，用户 `konglei` | Ubuntu 22.04，glibc 2.35，RTC 电池失效导致时间漂移 |

Windows 传文件的路径（因为它访问不了 GitHub）：
手机下载 → `sshpass -p '' scp` 到 `seewo@100.86.84.93:C:/Users/Public/` → 安装。

---

## 17. 协作规则

1. **未经用户明确同意不许 commit / push / tag。**
2. 改版本号必须同步 5 处 + manifest versionCode。
3. 提交前跑 `go test ./...`。
4. 产出文件放 `/sdcard/Download/DSH-Go/`。
5. APK 打包后**必须**用 `aapt dump badging` / `dump resources` 校验
   `targetSdkVersion`、`AppTheme`、`launchable-activity`。
6. 构建和测试一律用 `/root/gosdk/bin/go`。
7. **不要干扰用户正常使用电脑**：
   不截实时桌面、不建定时任务、不动窗口、不发按键、不开 RDP。
   只做只读非侵入检查（`tasklist`、`query session`）。
   会弹窗/抢焦点的操作**停下来问**。
8. 回复用中文，手机屏幕窄，**回复简洁、代码块别太宽**。

---

## 18. 快速命令卡

```bash
# 位置
export CHPP_SRC=/root/workspace/chronos
cd /root/workspace/chronos

# 构建 / 测试
/root/gosdk/bin/go build -o chpp .
/root/gosdk/bin/go test ./...

# WASM
GOOS=js GOARCH=wasm /root/gosdk/bin/go build -trimpath -ldflags "-s -w" \
  -o ../chronospp-studio/android/app/src/main/assets/chronos.wasm .

# APK
cd ../chronospp-studio/android
./build-apk.sh --bare app/src/main/assets/template.apk
./build-apk.sh /sdcard/Download/DSH-Go/chronos-ide.apk

# Studio
g++ -O2 src/studio_gtk.cpp -o out $(pkg-config --cflags --libs gtk+-3.0)

# 发布
git tag v2.1.0 && git push origin master --tags
gh run watch <run-id>
gh api repos/polear234/chronospp/releases/<id> --jq '{draft}'      # 查 draft
gh api -X PATCH repos/polear234/chronospp/releases/<id> \
  -f draft=false -f tag_name=v2.1.0                                  # 修 draft

# 校验
aapt dump badging <apk> | grep -E "targetSdkVersion|launchable-activity"
```

---

## 附：相关链接

| 资源 | 地址 |
|------|------|
| 主仓库 | <https://github.com/polear234/chronospp> |
| Studio 仓库 | <https://github.com/polear234/chronospp-studio> |
| 包仓库 | <https://github.com/polear234/chronos-packages> |
| 最新 release | <https://github.com/polear234/chronospp/releases/latest> |

仓库内文档：
`README.md`（用户手册）· `CHANGELOG.md`（变更史）· `TOOLS.md`（工程化工具）
`docs/ENGINEERING.md` · `docs/DEVTOOLS.md` · `docs/MODULES.md` · `BENCHMARK.md` · `TODO.md`

---

*文档最后更新：2026-12-06，对应 Chronospp 2.2.0。*
*改动语言实现或构建流程后，请同步更新这份文档。*
