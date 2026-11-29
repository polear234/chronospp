# Chronospp 1.7.0

这个版本主要是「让语言真正能用起来」：补齐了调试器、标准库、字符串插值，
还有一批性能和体验上的改进。

## 调试器

这是本次最大的新功能。

```bash
chpp run --debug script.chpp              # 从第一行开始单步
chpp run --debug --break 5,12 script.chpp # 预设断点
```

进入调试后：

| 命令 | 作用 |
|------|------|
| `c` | 继续执行到下一个断点 |
| `n` | 单步跳过 |
| `s` | 单步进入函数 |
| `o` | 执行到当前函数返回 |
| `bt` | 显示调用栈 |
| `l` | 列出所有变量 |
| `p <名字>` | 查看某个变量 |
| `b <行号>` | 在这一行设断点 |
| `q` | 停止调试 |

实际跑起来是这样：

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

没挂调试器时零开销——只是 `Eval` 入口一次 nil 判断。

## 标准库

三个模块，都用 Go 实现，比纯脚本版完整得多。

**json**

```chronos
import "json"
let obj = json.parse("{\"a\":1,\"b\":[2,3]}")
print(obj["a"])              // 1
print(json.pretty(obj))      // 带缩进
print(json.valid("{bad}"))   // false
```

**fs**

```chronos
import "fs"
fs.write("/tmp/a.txt", "你好")
fs.append("/tmp/a.txt", "\n第二行")
print(fs.read("/tmp/a.txt"))
print(fs.list("/tmp"))
fs.mkdir("/tmp/a/b")
fs.remove("/tmp/a", true)    // 递归删
```

**crypto**

```chronos
import "crypto"
crypto.sha256("abc")
crypto.base64Encode("你好")
crypto.hmacSha256("data", "key")
crypto.randomBytes(16)
```

## 字符串插值

```chronos
let name = "世界"
print("你好，${name}！")        // 你好，世界！
print("计算：${n * 2 + 8}")     // 计算：92
print("字典：${d["k"]}")        // 字典：v
```

插值里能写任意表达式，包括嵌套引号、函数调用、下标。
单引号字符串不插值，方便写正则和模板。

## Studio 集成调试器

按 **F6** 就能在编辑器里调试，工具条上有继续 / 单步 / 进入 / 跳出 /
调用栈 / 变量 / 停止。

GTK 和 Win32 两个版本都支持。调试能力完全由 chpp 提供，Studio 只负责 UI。

## REPL 增强

- 历史记录：上下键翻阅
- Tab 补全：变量名、关键字、内置函数
- 行编辑：Ctrl+A/E/U/K/L/C、Home/End/Delete
- 中文输入

## 性能

在 Linux 2 核机器实测，5 次取中位数：

| 基准 | 优化前 | 优化后 | 提升 |
|------|--------|--------|------|
| for range 循环 | 76.0ms | 48.7ms | **-36%** |
| 函数调用 fib(15) | 19.6ms | 12.4ms | **-37%** |
| 赋值 | 15.1µs | 11.6µs | **-23%** |

做法：环境惰性分配（每次创建从 5 个 map 减到 1 个）、赋值路径合并查找
（遍历作用域链 4 次改成 1 次）、小整数缓存、GOGC 调优。

## 其他改进

**错误信息带调用链**

```
ERROR: division by zero (line 3)
    at c() line 3
    at b() line 2
    at a() line 1
```

**并发输出有序** —— `start()` 的任务输出按传入顺序排列，不再交错。

**包管理** —— 支持组合版本约束（`>=1.0 <2.0`、`||`、`!=`），安装前检测依赖冲突。

**Win32 括号匹配高亮** —— 补齐 GTK 版早就有的功能。

## 修复

- **导入优先级**：原来 `~/.chronos/packages` 会遮蔽内置模块，
  装了旧的 json 包后内置完整版永远不生效。改成 本地 → 内置 → 第三方包。
- **build.sh** 缺 `-lwinhttp -lurlmon`，之前直接链接失败。

## 下载

见下方产物列表，各平台都有二进制、安装包和 SHA256 校验。
