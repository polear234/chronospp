# 工程化工具

Chronospp 内置五个面向生产的工程化命令，不需要额外工具链。

## 1. chpp impact — 变更影响分析

改一行代码前，先知道会波及哪些调用方和测试。

```bash
$ chpp impact parser/parser.go:125

改动：parser/parser.go:96  符号 Parser.expectPeek

受影响调用方（15 处 / 6 个文件）：
  interpreter/evaluator.go      :87,154,159,203,219,250
  main.go                      :275,311
  repl/repl.go                 :245

受影响测试（22 个）：
  TestDebuggerLocals           interpreter/debugger_test.go:82
  TestEvalLet                  interpreter/evaluator_test.go:23
  ...

风险：高（37 处需检查）
```

**原理**：用 `go/ast` 构建全工程符号索引——所有函数/类型定义 + 所有引用点。
按 `file:line` 定位符号，反向查所有使用处，测试文件单独归类并提取测试函数名。

**用法**：
```bash
chpp impact <file:line>            # 分析某一行所在的函数/类型
chpp impact <file:line> --dir src  # 指定扫描根目录
```

---

## 2. chpp record / replay — 生产错误复现

偶发 bug 最难查。录制一次运行，之后 100% 确定性回放。

```bash
$ chpp record app.chpp
录制运行 app.chpp ...
  事件数: 3（random/now/input）
  结果: error
  脚本出错: index out of range

录制已保存: app.chpprec

$ chpp replay app.chpprec
回放 app.chpprec
  原始运行: 2026-12-05T20:44:13+08:00
  原始结果: error
  事件数: 3

...[同样的错误输出]...

✓ 成功复现原始错误！（错误完全一致）
```

**原理**：拦截所有不确定调用（`random()`、`random(n)`、`now()`），记录每次返回值到 `.chpprec`（JSON）。
回放时按 kind + index 精确还原，随机数和时间戳不再变化。

**录制文件格式**：
```json
{
  "version": 1,
  "script": "print(random())",
  "startedAt": "2026-12-05T20:44:13+08:00",
  "seed": 1796474653,
  "events": [
    {"kind": "random", "index": 0, "value": 0.46194218002249465}
  ],
  "outcome": "success"
}
```

**用法**：
```bash
chpp record app.chpp                 # 录制，默认输出 app.chpprec
chpp record app.chpp -o bug.chpprec  # 指定输出
chpp replay bug.chpprec              # 回放
```

回放结果会对比原始 outcome：
- 原始出错 + 回放出错且错误一致 → `✓ 成功复现`
- 原始出错 + 回放成功 → `⚠ 原 bug 未能复现`
- 原始成功 + 回放出错 → `✓ 复现了错误`

---

## 3. chpp run --profile — 零配置性能剖析

不用装 profiler，加个 flag 就出报告。

```bash
$ chpp run --profile app.chpp

性能剖析报告
────────────────────────────────────────────────
运行时间: 4.458s
函数调用: 4 个不同函数

函数                   调用次数    总耗时   占比  分布
────                   ────────  ──────────  ────  ────
processOrder                  1      4.46s   50.0%  ██████████
saveToDB                      1      3.50s   39.3%  ███████
calcPrice                     1    953.3ms   10.7%  ██
validate                      1      1.5ms    0.0%

瓶颈：saveToDB（自身耗时 3.44s，占35%）

调用树：
└─ processOrder (4.46s, ×1)
   ├─ saveToDB (3.44s, ×1)
   ├─ calcPrice (953.3ms, ×1)
   └─ validate (890.2µs, ×1)
```

**原理**：在 `applyFunction` 挂 `ProfileEnter`，用 Go 调用栈记录每个函数的进入/退出时间。
自身耗时 = 总耗时 − 子函数耗时（按调用次数比例分摊），这样父函数不会吞掉子函数的耗时。

**用法**：
```bash
chpp run --profile app.chpp
```

---

## 4. chpp migrate --check — 数据库迁移安全检查

写迁移脚本时就拦下事故。

```bash
$ chpp migrate --check 001.sql

检查 001.sql
  ⛔ 【阻断】全表更新  (line 4)
     SQL: UPDATE users SET status = 0
     UPDATE 没有 WHERE 子句，会更新全表所有行
     → 加 WHERE 条件，或确认这是有意为之

  ⛔ 【阻断】不可恢复  (line 12)
     SQL: TRUNCATE TABLE sessions
     TRUNCATE/DROP TABLE 立即删除所有数据，无法回滚
     → 先备份或 RENAME TABLE 到 _backup，7 天后再删

  ⚠️  【警告】锁表  (line 2)
     SQL: ALTER TABLE orders ADD INDEX idx_user (user_id)
     大表 Add Index 可能长时间锁表
     → 加 ALGORITHM=INPLACE, LOCK=NONE，或用 pt-online-schema-change

───────────────────────────────────────────────────
共 7 个风险（3 个阻断级）

阻断执行：需要 --force 才继续。
```

**检查项**：

| 级别 | 类型 | 触发条件 |
|------|------|---------|
| 阻断 | 全表更新 | `UPDATE` 无 `WHERE` |
| 阻断 | 全表删除 | `DELETE` 无 `WHERE` |
| 阻断 | 不可恢复 | `TRUNCATE` / `DROP TABLE` |
| 警告 | 无回滚 | `DROP COLUMN` |
| 警告 | 锁表 | `ALTER TABLE ADD INDEX` 未声明 `ALGORITHM=INPLACE` |
| 警告 | 加列失败 | `ADD COLUMN NOT NULL` 无 `DEFAULT` |
| 警告 | 慢查询 | `WHERE` 条件无法用索引 |

**用法**：
```bash
chpp migrate --check 001.sql    # 仅检查（默认）
chpp migrate --check 001.sql --force  # 有阻断级也放行
```

---

## 5. chpp deps --health — 依赖健康度

依赖腐化是慢性病，没人主动查。一条命令看到全貌。

```bash
$ chpp deps --health

依赖健康度：88/100 ✓

🔴 高风险（2）
  nomf  ?   健康度 55
    · [结构不规范] 缺少 manifest.json，无法识别版本和依赖
      → 重新安装或补齐 manifest.json
    · [版本不明] manifest.json 没有 version 字段
      → 补上版本号，方便日后升级和排查
  dep  0.1.0   健康度 75
    · [依赖缺失] 依赖 missing-pkg 未安装
      → chpp install missing-pkg
🔵 低风险（1）
  big  2.0.0   健康度 90
    · [体积过大] 5.7 MB，3 个文件
      → 考虑精简或按需加载
🟢 健康（4）
  json       1.0.0      5.1 KB
  string     1.0.0      4.2 KB
  good       1.0.0      0.1 KB
  http       1.0.0      2.4 KB
```

**检查项**：
- 缺失的依赖（`requires` 里的包未安装）
- 版本不明 / 缺 manifest / 无入口文件
- 体积膨胀（>5MB）、文件过多（>200）
- 循环依赖（DFS 检测）

**用法**：
```bash
chpp deps --health    # 人类可读报告
chpp deps --json      # JSON 格式，供 CI 使用
```

---

## 在 CI 里用

```yaml
- name: 检查迁移脚本
  run: chpp migrate --check migrations/*.sql

- name: 依赖健康度
  run: chpp deps --health

- name: 变更影响分析（PR 场景）
  run: |
    git diff --name-only origin/main...HEAD | grep '\.go$' | while read f; do
      chpp impact "$f:1"
    done
```
