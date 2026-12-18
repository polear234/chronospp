# Chronospp 每日自主改进日志

每轮记录写在最顶部：日期、改了什么、怎么验证、下轮建议。

> **发布规则（2026-12-18 更新）**：每轮实测通过的迭代产物可以提交并打 `xxx-previewN` tag（例如 `v2.5.1-preview1`）触发构建，workflow 会自动标记为 prerelease。不要打正式 `v2.x.x` tag，除非用户当轮明确要求。打 tag 前先把提交推到远程 master。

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
