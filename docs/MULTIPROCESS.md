# 多进程 + SQLite：方案验证报告

这份文档记录一次真实的技术验证：**为了突破 Chronospp 的后端吞吐上限，尝试「SQLite 持久化 + 多进程水平扩展」。**

结论分为三部分，其中两条是**修掉的真 bug**，一条是**没能验证的假设**。都如实写出来。

---

## 一、为什么要做这件事

上一轮的结论是：Chronospp 后端 QPS 在 2550 左右见顶，瓶颈在 GIL（脚本执行串行）。

当时定的方向是：

1. **不拆 GIL**（实测拆掉后并发 20 时从 2559 掉到 537，负收益）
2. 改用**多进程**——每个进程有自己的 GIL，靠进程数扩展
3. 前提是**换掉 JSON 文件持久化**，否则多进程会互相覆盖

这次就是验证第 2、3 步。

---

## 二、做了什么

### 1. 打通 SQLite FFI

Windows 自带 `winsqlite3.dll`（SQLite 3.51.1），通过现有的 `ffi` 模块直接调用，**不需要装任何东西**。

```bash
cd examples/sqlite
chpp run test_sqlite.chpp
```

### 2. 封装 SQLite 模块

`examples/sqlite/sqlite.chpp`，提供：

| 函数 | 作用 |
|---|---|
| `open(path)` / `openWal(path)` | 打开（后者自动开 WAL + busy_timeout） |
| `exec(db, sql)` | 执行不返回行的语句 |
| `query(db, sql)` | 返回 `[{列名: 值}]` |
| `lastId(db)` / `changes(db)` | 自增 id / 影响行数 |

### 3. 基于 SQLite 重写待办服务

`examples/sqlite/todo_sqlite.chpp`，和 JSON 版接口完全一致，但：
- 写一条只改一行，不是重写整个文件
- WAL 模式，多进程可同时读写
- 端口由 `PORT` 环境变量指定，便于起多个实例

---

## 三、修掉的两个真 bug

### bug 1：FFI 超过 4 个参数被静默截断（严重）

`interpreter/builtin_ffi_windows.go` 里：

```go
// 修复前
default:
    r, _, _ := syscall.SyscallN(fptr, args[:4]...)   // ← 只传前 4 个！
```

`sqlite3_exec` 有 5 个参数（db, sql, callback, arg, errmsg），第 5 个被丢掉后，C 侧读到垃圾指针，进程直接段错误：

```
Exception 0xc0000005  ← 访问违例
```

**这个 bug 之前一直存在**，只是没有人调用过参数超过 4 个的 C 函数。已经改成支持 0–8 个参数，超过 8 个明确报错而不是静默截断。

### bug 2：FFI 指针悬空

```go
// 修复前
cstr := make([]byte, len(s)+1)
copy(cstr, s)
return &FfiPtr{Addr: uint64(uintptr(unsafe.Pointer(&cstr[0])))}
// cstr 是局部变量，函数返回后随时被 GC 回收 → C 侧拿到悬空指针
```

`ffiCallInt` 的字符串参数、`ffi.ptr`、`ffi.alloc` 三处都有这个问题。已改为把 buffer 挂在 `FfiPtr.keepAlive` 上，或写入全局保活表。

### 顺带新增：`ffi.deref`

原来没有「从指针读指针」的能力，而 SQLite 的 `sqlite3_open` 签名是 `int sqlite3_open(const char*, sqlite3**)`——句柄通过输出参数返回。没有 `deref` 就拿不到句柄。

---

## 四、验证结果

### ✅ 多进程并发写：零丢失

4 个进程同时往同一个 SQLite 文件各写 200 条：

```
[1] 成功 200 / 失败 0
[2] 成功 200 / 失败 0
[3] 成功 200 / 失败 0
[4] 成功 200 / 失败 0
总计 800 条（期望 800）
```

**WAL 模式下多进程并发写是安全的**，这是方案成立的前提。

### ✅ 完整 CRUD 跑通

新建 / 列表 / 单条 / 更新 / 删除 / 404 全部正常，数据持久化正确。

### ❌ 多进程水平扩展：本机无法验证

这是这次最诚实的部分。

| 进程数 | QPS |
|---|---|
| 1 | 7641 |
| 2 | 5334 |
| 4 | 6051 |

**没有线性扩展，甚至略降。**

原因查清了：

```
CPU: Intel Xeon Processor (Skylake, IBRS)
物理核: 1     逻辑核: 2
```

**这台测试机只有 2 个逻辑核（1 物理核）。** 压测工具本身要占一个核，剩下给服务进程的只有一个。

多进程扩展的假设**依赖多核**，这台机器上不具备验证条件。这不是方案失败，是环境不匹配——但**我没有验证成功，就不能说它成立**。

要真正验证，需要一台 ≥4 核的机器，重跑：

```bash
# 起 4 个进程
$env:PORT=18091; chpp run todo_sqlite.chpp
$env:PORT=18092; chpp run todo_sqlite.chpp
$env:PORT=18093; chpp run todo_sqlite.chpp
$env:PORT=18094; chpp run todo_sqlite.chpp

# 分别压 1/2/4 个端口
./bench_multi.exe 20 800 18091
./bench_multi.exe 20 800 18091 18092
./bench_multi.exe 20 800 18091 18092 18093 18094
```

---

## 五、另一个更重要的发现：瓶颈不在并发，在数据量

这是意外收获，比多进程扩展更关键。

| 场景 | QPS |
|---|---|
| 空表（0 行） | **6220** |
| 100 行数据 | **322** |

**差 19 倍。**

进一步拆解单次查询成本：

| 查询 | 200 次耗时 | 单次 |
|---|---|---|
| `SELECT ... WHERE id = 1`（1 行） | 0.009 秒 | **0.047 ms** |
| `SELECT COUNT(*)`（1 行 1 列） | 0.006 秒 | **0.030 ms** |
| `SELECT id, v FROM t`（100 行） | 0.295 秒 | **1.47 ms** |

**SQLite 本身极快**（0.03 ms），成本全在「逐行逐列过 FFI」——100 行 × 3 列 = 300 次解释器调用 + 300 次 `ffi.str`。

这意味着：

- **多进程扩展对「小结果集、高请求数」有效**
- **对「大结果集」无效**，因为瓶颈是数据转换，加进程不解决

真正的优化方向应该是**减少 FFI 往返**：比如让 C 侧直接把结果序列化成 JSON 一次返回（用 `sqlite3_exec` 的回调），而不是在脚本里逐列读。

---

## 六、还发现一个语言层缺陷

**空字典字面量 `{}` 被解析成 ARRAY，不是 HASH。**

```chronos
make d = {}
print(type(d))    // 输出 ARRAY
d["key"] = 1      // 报错: array index must be integer
```

原因在 `parser.parseBraceLiteral()`：空 `{}` 直接返回空数组，这是为兼容旧代码「用 `{}` 表示空列表」的有意设计。

**但这导致无法用字面量创建空字典。** 当前的绕过办法：

```chronos
make d = json.parse("{}")     // 或者
make d = {"_": 0}             // 非空字面量
```

在 SQLite 模块里就是这么处理的。这是个应该修掉的歧义，但改动会影响现有代码，需要单独评估。

---

## 七、结论

| 项 | 状态 |
|---|---|
| SQLite 打通 | ✅ 可用，纯 FFI，零依赖 |
| 多进程并发写 | ✅ 验证通过，800 条零丢失 |
| 多进程线性扩展 | ❓ **本机 2 核，无法验证** |
| 大结果集性能 | ⚠️ 瓶颈在 FFI 逐列转换，不在并发 |
| 空字典字面量 | ❌ 语言缺陷，已有绕过方案 |

**诚实的话：这次修了两个真 bug，打通了 SQLite，验证了并发写安全，但没能证明多进程能提升吞吐——因为测试机只有一个物理核。**

下一步优先级建议：

1. **减少 FFI 往返**（用回调一次性返回 JSON）——对实际性能影响最大
2. **换 ≥4 核机器重测多进程扩展**——验证假设
3. **修 `{}` 的字典/列表歧义**——语言层完善

---

## 附：文件清单

```
examples/sqlite/
├── sqlite.chpp              SQLite 封装（open/exec/query）
├── todo_sqlite.chpp         基于 SQLite 的待办服务
├── test_sqlite.chpp         模块功能测试
├── concurrent_writer.chpp   多进程并发写测试
├── bench_multi.go           多端口压测工具
├── probe.chpp               FFI 最小验证
├── init_db.chpp             建表脚本
└── verify_db.chpp           验证数据完整性
```

修动的核心代码：

```
interpreter/builtin_ffi.go          buffer 保活 + ffi.deref
interpreter/builtin_ffi_windows.go  修 >4 参数截断
```

*验证时间：2026-12-13。测试机：Intel Xeon Skylake，1 物理核 / 2 逻辑核。*
