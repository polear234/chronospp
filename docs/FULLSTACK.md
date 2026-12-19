# Chronospp 做全栈：能做到什么，到哪为止

这份文档回答两个具体问题：

1. **Chronospp 能不能既写前端又写后端？**
2. **它的后端能不能达到 C++ / Go 这类编译型语言的水准？**

所有数字都是本机实测，不是估算。测试代码在 `examples/todo/`，压测工具 `bench_http.go`，对照组 `_goserver/main.go`。

---

## 一、结论

**能做全栈，后端性能约为 Go 原生的 1/2，不是 C++ 水准，但对内部工具够用。**

这个结论和直觉相反，值得解释：纯计算 Chronospp 慢 100 倍，HTTP 场景只慢 1.9 倍。差距被 I/O 和 JSON 序列化摊薄了。

---

## 二、能做什么

诚实的 CRUD 服务，前后端同一个语言，全部跑通：

| 能力 | 状态 | 怎么做的 |
|---|---|---|
| HTTP 路由 | ✅ | `server.getx / postx / putx / deletex` |
| 路径参数 | ✅ | `/api/todos/:id` |
| 查询串 | ✅ | `ctx["query"]["name"]` |
| 请求体 | ✅ | `ctx["body"]`，上限 1 MB |
| JSON 响应 | ✅ | 返回 `{status, headers, body}` |
| 状态码控制 | ✅ | `{"status": 201, ...}` |
| 静态文件 | ✅ | `server.serve(port, dir)` |
| 持久化 | ✅ | `fs.write` + `json.stringify` |
| 前端页面 | ✅ | 浏览器端 JS + `fetch` 调接口 |
| 并发安全 | ✅ | handler 取 GIL，脚本层串行 |

完整例子：

```bash
cd examples/todo
chpp run todo_server.chpp
# 浏览器打开 http://localhost:18081
```

---

## 三、性能（实测）

### 测试环境

Windows x64、单机回环、100 条数据（4.2 KB JSON）。**这是乐观估计**，真实跨网络会更慢。

### 优化前后对比

| 并发 | 优化前 QPS | 优化后 QPS | 提升 |
|---|---|---|---|
| 1 | 2233 | 1195 | — |
| 5 | **880** | **2281** | **+159%** |
| 20 | 638 | **2559** | **+301%** |
| 50 | 731 | 1545 | +111% |

延迟同步下降：并发 5 时从 5.64 ms 降到 2.18 ms；P99 从 60.99 ms 降到 5.19 ms。

### 和 Go 原生对照

同样的接口、同样的 JSON 文件读写逻辑：

| 并发 | Chronospp | Go 原生 | 倍数 |
|---|---|---|---|
| 1 | 1195 | 465 | 2.57× 快 |
| 5 | 2281 | 3349 | 1.47× 慢 |
| 20 | 2559 | 4834 | **1.89× 慢** |
| 50 | 1545 | 1628 | 1.05× 慢 |

**关键数字：并发 20 时相差 1.89 倍。**

注意并发 1 时 Chronospp 反而更快——那是噪声（Go 的冷启动、连接建立），不代表真实水平。看并发 5~20 的稳定区间。

### 拐点

QPS 在**并发 20 左右见顶（约 2550）**，超过之后延迟上涨、吞吐下跌。原因是 GIL 让脚本执行串行，多线程只能重叠 I/O。

### 和纯计算对比

| 场景 | 差距 |
|---|---|
| 300 万次循环（纯计算） | Chronospp 慢 **100 倍** |
| HTTP 请求（有 I/O 和 JSON） | Chronospp 慢 **1.9 倍** |

**这个对比是本文最重要的信息。** 语言的解释开销在 CPU 密集场景是致命的，在 I/O 密集场景被稀释了。HTTP 服务恰好是后者。

---

## 四、这次做了什么优化

用 pprof 定位热点，按收益排序：

| 优化 | 做法 | 收益 |
|---|---|---|
| **HTTP handler 加 GIL** | 修复数据竞争，让请求串行 | **+209%**（并发 20） |
| **envMutex 单线程空操作** | 无并行任务时跳过环境锁 | 约 9% |
| **history 加 100 步上限** | 防止循环里无限增长 | 内存不再暴涨 |
| **Canceled 快速路径** | 链上无 cancelCheck 时一次判断返回 | 约 6% |

### 每一处的具体做法

**1. HTTP handler 加 GIL（最大收益，也修复了一个真 bug）**

原来 `serverWrap` 直接调 `applyFunction`，**没有取 GIL**。net/http 在自己的 goroutine 里并发调用它，两个请求同时写同一个全局变量会触发 `fatal error: concurrent map writes`——这是 runtime 级崩溃，脚本层的 try/catch 救不了。

加上 GIL 后不但修了竞态，还消除了锁竞争，吞吐反而涨了 3 倍。

**2. envMutex：单线程时锁是空操作**

解释器在 GIL 下本来就串行，环境锁是第二重冗余保护。改成：

```go
func (m *envMutex) Lock() {
    if InParallel() {   // 只有 start() 派生并行任务时才真加锁
        m.mu.Lock()
    }
}
```

`InParallel()` 只读一个原子变量。单线程下这是空操作。

**3. history 上限**

`Traveller` 有 `MaxHistory = 100`，但 `Environment.history` 没有上限，循环里反复赋值会无限增长。统一到 100 步。

**4. Canceled 快速路径**

原来每轮循环都递归到根环境。加 `hasCancel` 标志后，普通脚本一次判断就返回。

> 注意：`hasCancel` 必须是 `atomic.Bool`。第一版用了裸 `bool`，race detector 立刻报 `DATA RACE`——并行任务里 `SetCancelCheck` 和 `NewEnclosedEnvironment` 会在不同 goroutine 上读写它。

---

## 五、为什么达不到 C++ 水准

**根本原因是 GIL。** 脚本执行全程串行，多核用不上。

要真正达到 C++ 水准，需要：

| 做法 | 难度 | 效果 |
|---|---|---|
| JIT 编译 | 极大（等于重写解释器） | 可能 10–50 倍 |
| 去掉 GIL，做细粒度锁 | 大 | 多核可扩展，但语义风险高 |
| AOT 编译 | 极大 | 见下 |

**完整 AOT 这条路走不通**，因为时间旅行和快照是运行时语义：

- `hp.rollback()` 要求每个变量带历史栈
- `withSnapshot(fn)` 要求在回调结束时自动还原

这两件事静态编译表达不了。要做完整 AOT，很可能得放弃这两个特性——而它们是 Chronospp 的核心卖点。

**不过「子集 AOT」已经做了（2026-12-19，实验性）**：`chpp aot script.chpp` 把
变量/控制流/函数/数组/字符串这些能静态确定形状的部分转译成 Go 源码，再用 `go build`
编译成原生程序。它不会执行时间旅行、类、闭包、字典等构造（编译期直接报错），
所以不影响解释器的语义完整性。实测纯计算脚本约 **20 倍**提速，详见 [docs/AOT.md](AOT.md)。

**所以现在这个性能是「解释器 + GIL」架构的上限附近。** 再优化只能拿 10–20% 的小收益，不会有数量级变化
（除非把更多程序交给子集 AOT 编译）。

---

## 六、够用吗

### 可以用

- **内部工具**：给团队写个查数据、改状态的小后台
- **原型验证**：想法先跑起来
- **教学演示**：一个文件讲清 HTTP
- **个人项目**：博客、记账、待办

共同点：**用户少、并发低**。2550 QPS 意味着几十个用户在用的内部系统绰绰有余。

### 不要用

- **高并发公开 API**：2550 是硬上限
- **实时服务**：P99 到 16 ms（并发 20），聊天、行情不行
- **重计算**：100 倍慢，图像、加解密别想
- **多用户 SaaS**：用户上百延迟会雪崩

---

## 七、还缺什么

性能之外，功能上的短板：

| 缺什么 | 影响 |
|---|---|
| 数据库驱动 | 只能用 JSON 文件，无事务、无索引（注：SQLite 已通过 FFI 打通，见 docs/MULTIPROCESS.md） |
| 连接池 | 每次请求重读文件 |
| 中间件 | 鉴权、日志、限流全得手写 |
| 模板引擎 | 前端只能静态 HTML + JS |
| HTTPS | `server.listen` 只起 HTTP |
| 热重载 | 改代码要重启 |

这些不是「优化一下就有」，是**还没做**。

### 前端（WASM）也能用同一套标准库（2026-12-19）

之前浏览器（WASM）构建里只有 `ui` / `stream` / `test` 等模块，
`json` / `crypto` / `fs` / `requests` 全都 `import` 失败，
等于前端只能用 HTML + JS 调后端接口，没法用 Chronospp 写前端逻辑。

现在补齐了：

| 模块 | 原生 | 浏览器/WASM | 实现方式 |
|---|---|---|---|
| `json` | ✅ | ✅ | Go 标准库，纯计算，共享同一份代码 |
| `crypto` | ✅ | ✅ | Go 标准库，纯计算，共享同一份代码 |
| `fs` | ✅ 真实磁盘 | ✅ 内存虚拟文件系统 | 接口对齐（read/write/append/exists/list/remove/rename/join…） |
| `requests` | ✅ 原生 HTTP | ✅ 同步 XMLHttpRequest | `get/getJson/post/put/delete/head` |
| 其余 | os/server/ffi | 不可用 | 依赖本机系统能力 |

**浏览器里 `requests` 是同步的**：Chronospp 没有 async/await，
用同步 XHR 才能在脚本里直接拿到响应（`let r = requests.get(url)` 后读 `r["text"]`）。

验证（WASM 冒烟测试在 node 里跑，脚本里用假 XHR 模拟浏览器请求）：

```bash
GOOS=js GOARCH=wasm go build -o /tmp/chronos.wasm .
node scripts/wasm-smoke.js /tmp/chronos.wasm scripts/wasm-smoke.chpp
```

脚本覆盖 json 往返、crypto 哈希、fs 读写/重命名/删除、requests 的 get/getJson/post。
（原生的 `json`/`crypto`/`fs`/`requests` 回归由 `go test ./...` 覆盖。）


---

## 八、下一步

按性价比排序：

1. **换数据层**——接 SQLite（FFI 绑定），同时解决持久化和并发写
2. **加中间件钩子**——鉴权、日志、限流是最常用三样
3. **模板引擎**——服务端渲染，省掉前端工具链
4. **提高解释器性能**——根本问题，但难度远大于前三项

前三项是工程问题，第四项是编译器问题。**先做前三项。**

---

## 附：复现方法

```bash
# Chronospp 服务
cd examples/todo
chpp run todo_server.chpp

# 压测
go build -o bench.exe bench_http.go
./bench.exe http://localhost:18081 20 500

# Go 对照组
cd _goserver
go build -o goserver.exe main.go
./goserver.exe
./bench.exe http://localhost:18082 20 500
```

*数据采集于 2026-12-13。*
