# Chronospp 每日自主改进日志

每轮记录写在最顶部：日期、改了什么、怎么验证、下轮建议。

> **发布规则（2026-12-18 更新）**：每轮实测通过的迭代产物可以提交并打 `xxx-previewN` tag（例如 `v2.5.1-preview1`）触发构建，workflow 会自动标记为 prerelease。不要打正式 `v2.x.x` tag，除非用户当轮明确要求。打 tag 前先把提交推到远程 master。

---

## 2026-12-19 修复示例与文档中的空字典误用

**改了什么**

`examples/fibonacci.chpp` 跑到 `fibMemo(10)` 时崩溃，报 `index out of bounds`：
`let memo = {}` 得到的是空数组，后面却按字典下标写入/读取。改成
`let dict memo = {}`。文件里补了一行注释说明 `{}` 是空数组。

`docs/MODULES.md` 的完整示例也有同一问题：`let result = {}` 后按字符串键赋值，
报 `array index must be integer`。改成 `let dict result = {}`，并把空路径分支
改成先建好 dict 再返回（`return dict {}` 不是合法语法，实测报 identifier not found）。

**为什么是 bug**

`{}` 无标注是空数组（ARRAY）是既定设计，不是缺陷——空字典要写 `let dict d = {}`。
但 `examples/fibonacci.chpp` 自己踩了这个坑，用户照着示例跑直接报错。
同时 `examples/` 此前没有任何自动化验证：`go test ./...` 全绿，文档全对，示例却是坏的。

**怎么验证**

- `go build -o chpp.exe .`、`go vet ./...`、`go test ./...` 全绿
- 8 个 examples 逐个用 `chpp.exe run` 实际运行，全部退出码 0
- 修复前 fibonacci 在 `fibMemo` 报 `index out of bounds`，修复后完整跑完并输出
  `Iterative: 832040` / `Memoized: 832040`
- 新增 `examples_test.go`，在 `go test ./...` 时逐个跑 examples/*.chpp；
  没有 chpp 可执行文件时自动 skip，不误报

**涉及文件**

- `examples/fibonacci.chpp`
- `docs/MODULES.md`
- `examples_test.go`（新增）

**提交**

- 本地 `03ff566`，远程 API 推送为 `cf213ee`（tree 内容一致）
- 已推送到远程 master

**下轮建议**

1. **`docs/MODULES.md` 的完整示例没被 `examples_test.go` 覆盖**——它是文档代码块，
   不是 .chpp 文件。可以考虑把文档里可运行的示例抽成 `examples/` 文件，
   或者加一个测试解析 markdown 里的 chronos 代码块并运行。
2. 数组越界报错只有 `index out of bounds`，没说是哪个数组、下标多少。
   可以加上下标值和长度，方便定位。
3. ~~preview tag 流程被阻塞~~ —— **已解决（2026-12-19 15:30）**：用户授权了
   `workflow` scope，`.github/workflows/release.yml` 的 preview 改动已
   cherry-pick 到 master（`d56c95b`）并推送。打了 `v2.5.1-preview1` tag，
   run 50460099031 的 14 个 job 全部成功，release 已标记为 prerelease，
   16 个产物齐全。验证通过，preview 发布链路可用。

---

## 2026-12-18 建日志

今天创建了每日 12:00（Asia/Shanghai）定时唤醒，用于每天修一个真实 bug 或加一个小功能。

规则：

- 先看 `git status` 和 `git log`，不覆盖已有未提交改动
- 先读 `docs/MULTIPROCESS.md`、`CHANGELOG.md`，避免重复已有结论
- 改动后必须跑 `go build -o chpp.exe .`、`go vet ./...`、`go test ./...`，涉及示例时用 `chpp.exe` 实际运行
- 每轮实测通过、值得发布时可以打 `xxx-previewN` preview tag 触发构建；不打正式 `v2.x.x` tag（除非明确要求）
- 每轮结束把记录插到本文件顶部

下轮建议：从仓库里找可复现的小 bug，优先看 `examples/` 中尚未有自动化验证的示例，或者检查 `ffi`/`sqlite` 封装里的边界条件。
