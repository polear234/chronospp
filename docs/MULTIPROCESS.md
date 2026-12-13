# 多进程 + SQLite：方案验证报告

这份文档记录一次真实的技术验证：**为了突破 Chronospp 的后端吞吐上限，尝试「SQLite 持久化 + 多进程水平扩展」。**

结论：修掉**三个真 bug**，SQLite 全链路打通，多进程在 4 核上实测 **2.89x 扩展**，大结果集查询提速 **4.5 倍**。所有数字都是这台机器上跑出来的，复现脚本随文档附上。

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

### ❌→✅ 多进程水平扩展：换 4 核机器后验证成功

初测在 1 物理核 / 2 逻辑核的机器上跑，结论是「无扩展」：

| 进程数 | QPS（1 核机器） |
|---|---|
| 1 | 7641 |
| 2 | 5334 |
| 4 | 6051 |

**没有线性扩展，甚至略降。** 原因查清了：压测工具本身要占一个核，剩下给服务进程的只有一个。

后来换到 **4 物理核 / 4 逻辑核** 的机器重测，结论完全反转：

| 进程数 | QPS | 相对 1 进程 | P50 延迟 | P99 延迟 |
|---|---|---|---|---|
| 1 | 495 | 1x | 39.8 ms | 50.9 ms |
| 2 | 952 | **1.92x** | 20.5 ms | 25.9 ms |
| 4 | 1430 | **2.89x** | 11.9 ms | 37.0 ms |

**延迟随进程数线性下降（39.8 → 20.5 → 11.9 ms），QPS 接近线性提升。** 这是真实的并行扩展。

4 进程只拿到 2.89x 而不是 4x，原因是：
- 压测客户端自身占 CPU
- SQLite 写锁在多进程间有争用
- 这台机器是虚拟化的 Xeon，超线程/调度开销

**结论：多进程水平扩展成立，前提是物理核数足够。** 2 核以下不要指望它。

复现命令：

```powershell
# 每个进程用独立工作目录（DB 是相对路径 todo.db，天然隔离）
pwsh examples/sqlite/run_multicore.ps1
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

### 拆解：钱花在哪一步

用 `examples/sqlite/prof_query.chpp` 把查询拆成四段，200 行 × 3 列，各跑 5 轮取均值：

| 阶段 | 耗时 | 增量 | 占比 |
|---|---|---|---|
| 只调 `sqlite3_step` | 0.42 ms | — | 14% |
| + `column_text` × 600 | 1.70 ms | +1.27 ms | **43%** |
| + `ffi.str` × 600 | 2.34 ms | +0.64 ms | 22% |
| + `json.parse("{}")` × 200 | 2.97 ms | +0.63 ms | 21% |

**主因是 FFI 往返次数**：每次跨边界约 2.1 μs，600 个单元格就要 1800 次调用。SQLite 自己的计算只占 14%。

所以真正有效的优化只有一个方向：**把跨边界次数从 O(行×列) 压到 O(1)**。

### 解法：让 SQLite 自己拼 JSON

SQLite 有 JSON1 扩展（`json_object` / `json_group_array`），可以让 C 侧一次性把整个结果集序列化成一个字符串，脚本只调一次 `ffi.str` + 一次 `json.parse`。

新增 `queryJson(db, sql)`：

```chronos
make rows = sqlite.queryJson(db, "SELECT id, name, note FROM t")
```

实测（200 行 × 3 列，10 轮均值）：

| 方式 | 耗时 | 相对 |
|---|---|---|
| `query`（逐单元格） | 2.82 ms | 1x |
| `queryJson`（JSON 聚合） | **0.62 ms** | **4.5x** |

**纯查询层提速 4.5 倍。**

端到端（真实 HTTP 服务，`/api/todos` 取 100 行，并发 16 × 3000 请求，交替跑 5 轮取中位数）：

| 方式 | 各轮 QPS | 中位数 |
|---|---|---|
| `query` | 484, 442, 446, 492, 463 | **463** |
| `queryJson` | 924, 1059, 1090, 1049, 996 | **1049** |

**端到端 2.27 倍**，两组分布完全分离（442–492 vs 924–1090），没有重叠。

为什么端到端只有 2.27x 而不是 4.5x：查询之外还有 HTTP 解析、JSON 序列化、路由匹配、`normalize()` 转换等固定开销，这些不受影响。

正确性已验证：200 行逐字段比对完全一致，空结果、单行、带引号列名三种边界都正确。

**取舍**：
- `queryJson` 把整个结果集一次性读进内存。几万行没问题，**上百万行请用分页 `queryPage` / `queryAfter`**
- 依赖 JSON1 扩展。Windows 自带的 `winsqlite3.dll` 有；用 `sqlite.jsonOk(db)` 探测
- 列名含单引号/双引号时会做转义，已验证

### 分页：大结果集的内存兜底

新增两个分页函数，都保留 JSON 聚合的速度（跨 FFI 次数 O(1)）：

| 函数 | 适用场景 |
|---|---|
| `queryPage(db, sql, page, pageSize)` | 任意 SQL，按页取。OFFSET 成本随页码线性增长 |
| `queryAfter(db, table, keyCol, afterId, limit)` | 超大表顺序遍历，游标式，永远 O(1) |

实测 20000 行 × 3 列：

| 方式 | 耗时 | 内存峰值 |
|---|---|---|
| `queryJson` 一次性 | 157 ms | 全部 20000 行 |
| `queryAfter` 每批 2000 | 217 ms | 只有一批 2000 行 |

**分页慢 38%，换来内存峰值降到 1/10。** 小结果集用 `queryJson`，大结果集用分页。

正确性已验证：10000 行游标遍历，**0 重复、0 遗漏、覆盖完整**。

### 顺带修掉：`ffi.str` 的 4KB 静默截断（真 bug）

做 JSON 方案时踩到的：

```go
// 修复前 builtin_ffi.go
maxLen := 4096     // ← 超过 4KB 的 C 字符串被悄悄砍断，不报错
```

200 行 JSON 实际 8796 字符，`ffi.str` 只返回 4096，`json.parse` 于是拿到半截文本报 `unexpected end of JSON input`——**排查时完全看不出是 FFI 截的**。

已改成无显式长度时渐进扩容（64 字节起步翻倍，已读部分不重复扫，整体 O(n)），上限 64MB 防无效指针。

验证：同一份 200 行数据，修复前 `len=4096`，修复后 `len=8796`。

---

## 六、关于 `{}`：不是缺陷，是我一开始搞错了

之前这里写着「空字典字面量 `{}` 被解析成 ARRAY，是个语言缺陷」。**这个判断是错的，已核实并纠正。**

`{}` 无标注时确实是空数组，但**加 `dict` 标注就是空哈希**，而且这个机制一直都有：

```chronos
make dict d = {}      // HASH ✅ 可以 d["key"] = 1
make array a = {}     // ARRAY
make e = {}           // ARRAY（默认）
```

实测验证：

```
type({})                    = ARRAY
type(make dict b = {})      = HASH     ← 能用
b["key"] = "hello"          → 成功
```

这个行为有专门的测试保护（`parser/types_test.go`、`dict_literal_test.go`、`tooling_test.go` 里都有对应用例），是**有意的类型标注设计**，不是漏掉的歧义。

所以我原计划「修掉这个歧义」是**不该做的改动**——它会推翻已有测试保护的既定语义，没有收益。已经改回去，只在 SQLite 模块里把注释写清楚。

我最初误判的原因：写 `make d = {}` 没加标注，撞到 ARRAY 就认定是 bug，没去看 `make dict` 这条路是否已经存在。

---

## 七、结论

| 项 | 状态 |
|---|---|
| SQLite 打通 | ✅ 可用，纯 FFI，零依赖 |
| 多进程并发写 | ✅ 验证通过，800 条零丢失 |
| 多进程线性扩展 | ✅ **4 核实测 2.89x，延迟线性下降** |
| 大结果集性能 | ✅ **queryJson 提速 4.5 倍，端到端 2.27 倍** |
| 大结果集内存 | ✅ **queryPage / queryAfter 分页，峰值降到 1/10** |
| `ffi.str` 4KB 截断 | ✅ 已修（第三个真 bug） |
| 空字典字面量 | ✅ **不是缺陷，`make dict d = {}` 本来就可用** |

**这一轮修了三个真 bug，打通了 SQLite，验证了并发写安全，在 4 核机器上证实多进程水平扩展（2.89x），大结果集查询提速 4.5 倍（端到端 2.27x），并补上了分页兜底。**

同时纠正了一条自己的错误结论：`{}` 不是语言缺陷。

下一步建议：

1. **`queryPage` 接进列表接口的 `?page=&size=` 参数**——现在只有库层支持，HTTP 层还没暴露
2. **`queryAfter` 做导出/流式下载**——超大表顺序遍历的天然场景

---

## 附：文件清单

```
examples/sqlite/
├── sqlite.chpp              SQLite 封装（open/exec/query/queryJson/queryPage/queryAfter）
├── todo_sqlite.chpp         基于 SQLite 的待办服务
├── test_sqlite.chpp         模块功能测试
├── test_query_json.chpp     queryJson 正确性 + 性能测试
├── test_page.chpp           分页正确性（10000 行零重复零遗漏）
├── test_dict.chpp           空字典几种写法验证
├── concurrent_writer.chpp   多进程并发写测试
├── bench_multi.go           多端口压测工具
├── bench_query.chpp         新旧 query 对比
├── bench_json.chpp          逐单元格 vs JSON 聚合
├── bench_page.chpp          一次性取 vs 分页（速度/内存取舍）
├── prof_query.chpp          四阶段成本拆解
├── dbg_json.chpp            JSON1 与长字符串探测
├── run_multicore.ps1        多进程扩展性一键复现
├── ab_query.ps1             query vs queryJson 严格 A/B
└── probe.chpp               FFI 最小验证
```

修动的核心代码：

```
interpreter/builtin_ffi.go          buffer 保活 + ffi.deref + 渐进读字符串（修 4KB 截断）
interpreter/builtin_ffi_windows.go  修 >4 参数截断
```

*验证时间：2026-12-13。测试机：Intel Xeon Skylake，4 物理核 / 4 逻辑核，8 GB 内存。*
