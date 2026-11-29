# 更新日志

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
