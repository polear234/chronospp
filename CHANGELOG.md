# 更新日志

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
