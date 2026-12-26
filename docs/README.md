# Chronospp 技术文档

Chronospp 是一门用 Go 实现的脚本语言，核心差异化是**变量时间旅行**和**事务性快照**。

这份索引帮你找到想看的内容。

> 📖 **在线文档站（Docusaurus 风格）**：[https://polear234.github.io/doc/](https://polear234.github.io/doc/)
> 新手推荐从[快速开始](https://polear234.github.io/doc/guide/)和[包管理 chmm](https://polear234.github.io/doc/packages/)读起。

---

## 按问题找

| 我想知道… | 看这个 |
|---|---|
| 怎么装、怎么跑第一个脚本 | [主 README](../README.md) |
| 快速开始 / 语言基础 / 包管理 / CLI | [在线文档](https://polear234.github.io/doc/) |
| `chpp aot` 编译原生程序 / 交叉编译 | [AOT.md](AOT.md) · [AOT_PARITY.md](AOT_PARITY.md) |
| `chmm` 包管理器、`chm.json` 包格式 | [MODULES.md](MODULES.md) · [在线文档](https://polear234.github.io/doc/packages/) |
| 能写 Web 后端吗？性能到什么程度？ | [FULLSTACK.md](FULLSTACK.md) |
| 怎么突破性能上限？多进程行不行？ | [MULTIPROCESS.md](MULTIPROCESS.md) |
| `server` / `fs` / `json` / `ffi` 怎么用 | [MODULES.md](MODULES.md) |
| 命令行工具、Studio 编辑器、调试器 | [TOOLING.md](TOOLING.md) |
| 架构是怎么设计的 | [ENGINEERING.md](ENGINEERING.md) |
| 开发环境怎么搭 | [DEVTOOLS.md](DEVTOOLS.md) |
| 自研 C 后端（`chpp cbe`）进展到哪了 | [BACKEND.md](BACKEND.md) |
| 跨平台原生窗口 / WebView 库 | [NATIVE_UI.md](NATIVE_UI.md) |

---

## 文档说明

### [FULLSTACK.md](FULLSTACK.md) — 全栈能力与性能边界

跑通了一个完整的 CRUD 应用（待办清单），测出真实数字：

- 单请求：读 0.33 ms（P50），写 3.21 ms
- 吞吐：并发 20 时 **2559 QPS**
- 对比 Go 原生：**慢 1.9 倍**（不是 100 倍，因为 I/O 摊薄了解释开销）
- 拐点：并发 20 之后加并发只涨延迟不涨吞吐

也写清了**不适合**什么场景。

### [MULTIPROCESS.md](MULTIPROCESS.md) — 多进程 + SQLite 验证报告

为了让后端突破单进程上限做的尝试，包含：

- 通过 FFI 调 Windows 自带 SQLite（零依赖）
- 修掉两个真 bug（FFI 参数截断导致段错误、指针悬空）
- 4 进程并发写 800 条**零丢失**
- **诚实的部分**：多进程线性扩展本机没能验证（只有 1 物理核）
- 意外发现：瓶颈不在并发，在「大结果集逐行过 FFI」

### [MODULES.md](MODULES.md) — 模块系统与包格式

内置模块的 API 参考、`chmm` 包管理器用法、`.chm` / `chm.json` 格式与发布流程。

### [TOOLING.md](TOOLING.md) — 工具链

`chpp` 命令行的全部子命令、Chronospp Studio 编辑器、调试器用法。

### [ENGINEERING.md](ENGINEERING.md) — 架构设计

解释器、对象系统、环境、时间旅行的实现思路。

### [DEVTOOLS.md](DEVTOOLS.md) — 开发环境

从源码构建、跑测试、参与开发。

### [BACKEND.md](BACKEND.md) — 自研 C 后端

实验性 `chpp cbe`（typed IR → C → 原生程序）的支持子集、已知限制、验证命令与路线图。

---

## 示例代码

`examples/` 下按主题分类：

| 目录/文件 | 内容 |
|---|---|
| `examples/todo/` | 完整 CRUD（JSON 文件持久化）+ 压测工具 |
| `examples/sqlite/` | SQLite 封装 + 待办服务 + 并发写测试 |
| `examples/math.chpp` | 模块化写法演示 |
| `examples/import_demo.chpp` | import 语法演示 |

---

## 已知限制

这些是当前的短板，不是 bug：

| 限制 | 影响 |
|---|---|
| GIL（全局解释器锁） | 脚本执行串行，多核用不上 |
| 解释器无 JIT | 纯计算比编译型语言慢约 100 倍；需要原生执行时用 `chpp aot` 或 `chpp cbe` |
| `{}` 解析成空列表 | 无法用字面量建空字典，需 `json.parse("{}")` |
| 无数据库驱动 | 只能用 SQLite（通过 FFI）或 JSON 文件 |
| `server` 无中间件 | 鉴权/日志/限流都得手写 |
| 无模板引擎 | 前端只能是静态 HTML + JS |

详见 [FULLSTACK.md](FULLSTACK.md) 第六节。

---

*最后更新：2026-12-23*
