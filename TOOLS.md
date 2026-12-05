# Chronospp 工程化工具链

> 从「能跑脚本」到「能上生产」，这九个命令补齐日常开发真正需要的能力。

---

## 为什么需要这套工具

一个语言光有语法是不够的。真正让人愿意在项目里用它，取决于**出问题时你有多快能搞定**：

- 改了一行老代码，不知道会碰坏什么 → `impact`
- 线上偶发 bug，本地复现不了 → `record` / `replay`
- 程序越跑越慢，不知道慢在哪 → `profile`
- 写了个迁移脚本，心里没底 → `migrate`
- 依赖越来越多，不知道哪些烂了 → `deps`
- 接手别人的代码，看不懂 → `explain`
- 重构完，不确定行为有没有变 → `diff`
- 改一句要手动跑一次，太烦 → `watch`
- 项目乱不乱，没个客观标准 → `stats`

九个工具，对应九种真实焦虑。

---

## 快速开始

```bash
# 看看有哪些命令
chpp help
```

输出中的 `Engineering` 段就是这套工具：

```
Engineering:
  chpp impact <file:line>           Analyze change impact (callers + tests)
  chpp record <file.chpp>           Record a run (deterministic replay)
  chpp replay <file.chpprec>        Replay a recorded run
  chpp run --profile <file.chpp>    Profile function timings
  chpp migrate --check <file.sql>   Check SQL migration risks
  chpp deps --health                Dependency health report
  chpp explain <file.chpp>          Explain what the script does
  chpp diff <old> <new>             Semantic diff between two versions
  chpp watch <file.chpp>            Re-run on file changes
  chpp stats <dir>                  Code statistics & complexity
```

---

## 1. 变更影响分析 `impact`

**解决**：改老代码前不知道会碰坏什么。

```bash
$ chpp impact parser/parser.go:125

改动：parser/parser.go:96  符号 Parser.expectPeek

受影响调用方（15 处 / 6 个文件）：
  interpreter/evaluator.go      :87,154,159,203,219,250
  interpreter/builtin_start.go  :87,154,159,203
  main.go                      :275,311
  repl/repl.go                 :245

受影响测试（22 个）：
  TestDebuggerLocals           interpreter/debugger_test.go:82
  TestEvalLet                  interpreter/evaluator_test.go:23
  ...

风险：高（37 处需检查）
```

**原理**：用 `go/ast` 建立全工程符号索引——所有定义 + 所有引用点。按 `file:line` 定位所在函数，反向查所有使用处。

**注意**：调用方按文件聚合，行号自动压缩成 `87,154,159` 或 `12-15` 形式。

---

## 2. 生产错误复现 `record` / `replay`

**解决**：偶发 bug，本地死活复现不了。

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

**原理**：拦截所有不确定调用（`random()`、`random(n)`、`random(a,b)`、`now()`），记录每次返回值到 `.chpprec`。回放时按 `kind + index` 精确还原。

**录制文件**：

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

**回放的三种结果**：

| 原始 | 回放 | 提示 |
|------|------|------|
| 出错 | 出错且一致 | `✓ 成功复现` |
| 出错 | 成功 | `⚠ 原 bug 未能复现` |
| 成功 | 出错 | `✓ 复现了错误` |

---

## 3. 性能剖析 `run --profile`

**解决**：程序慢，不知道慢在哪。

```bash
$ chpp run --profile app.chpp

性能剖析报告
────────────────────────────────────────────────
运行时间: 4.458s
函数调用: 4 个不同函数

函数                    调用次数    总耗时   占比  分布
────                    ────────  ──────────  ────  ────
processOrder                   1      4.46s   50.0%  ██████████
saveToDB                       1      3.50s   39.3%  ███████
calcPrice                      1    953.3ms   10.7%  ██
validate                       1      1.5ms    0.0%

瓶颈：saveToDB（自身耗时 3.44s，占35%）

调用树：
└─ processOrder (4.46s, ×1)
   ├─ saveToDB (3.44s, ×1)
   ├─ calcPrice (953.3ms, ×1)
   └─ validate (890.2µs, ×1)
```

**原理**：在 `applyFunction` 挂 `ProfileEnter`，用 Go 调用栈记录每个函数的进出时间。

**关键**：自身耗时 = 总耗时 − 子函数耗时（按调用次数比例分摊），这样父函数不会吞掉子函数的耗时——否则 `processOrder` 会显示 4.46s 自身耗时，把真正的瓶颈 `saveToDB` 盖住。

---

## 4. 数据库迁移检查 `migrate`

**解决**：迁移脚本写错，线上数据没了。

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
     → 加 ALGORITHM=INPLACE, LOCK=NONE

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
| 警告 | 锁表 | `ADD INDEX` 未声明 `ALGORITHM=INPLACE` |
| 警告 | 加列失败 | `ADD COLUMN NOT NULL` 无 `DEFAULT` |
| 警告 | 慢查询 | `WHERE` 条件无法用索引 |

有阻断级风险时**退出码为 1**，可直接接进 CI 流水线。

---

## 5. 依赖健康度 `deps`

**解决**：依赖腐化是慢性病，没人主动查。

```bash
$ chpp deps --health

依赖健康度：88/100 ✓

🔴 高风险（2）
  nomf  ?   健康度 55
    · [结构不规范] 缺少 manifest.json
      → 重新安装或补齐 manifest.json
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
  http       1.0.0      2.4 KB

合计：7 个包，5871.4 KB，14 个文件

建议优先处理：
  · nomf: 重新安装或补齐 manifest.json
  · dep: chpp install missing-pkg
```

**检查项**：
- 缺失的依赖（`requires` 里的包未装）
- 版本不明 / 缺 manifest / 无入口文件
- 体积膨胀（>5MB）、文件过多（>200）
- 循环依赖（DFS 检测）

`--json` 输出供 CI 解析。

---

## 6. 代码讲成人话 `explain`

**解决**：接手别人的代码，看不懂。

```bash
$ chpp explain examples/fibonacci.chpp

「examples/fibonacci.chpp」这个脚本做了这些事：

1. 引入模块 math
2. 定义函数 fibonacci（n）
   · 这个函数会调用自己（递归）
   · 调用 2 次函数（如 fibonacci），判断 1 次，有返回值
3. 定义函数 main（无参数）
   · 定义 2 个变量，修改 1 次值，调用 3 次函数（如 range、fibonacci、print）
4. 调用 main

─────────────────────────────────────────
没发现明显问题。
```

发现问题会主动提醒：

```bash
─────────────────────────────────────────
发现 1 个值得注意的地方：

⚠ 第 1 行：函数 badRec 是递归的但没看出明确的退出条件
   建议：加一个 if 判断直接返回，否则会无限递归
```

**能力**：
- 逐条讲解顶层语句（导入、函数、类、变量、循环、调用）
- 函数体摘要（定义几个变量、调用几次函数、判断几处）
- **检测递归 + 判断有无 base case**（这是最容易写出的死循环）

---

## 7. 语义对比 `diff`

**解决**：重构完，不确定行为有没有变。

```bash
$ chpp diff v1/app.chpp v2/app.chpp

比较 v1/app.chpp → v2/app.chpp

【删除】函数 legacyCalc
  原定义在第 5 行（1 行代码）
  ⚠ 还有 1 处引用 → 运行时会崩！

【新增】函数 applyDiscount
  定义在第 5 行（1 行代码）
  提示：还没有调用方（可能是死代码）

【实现变化】函数 calculatePrice（签名未变）
  第 1 行，1 行 → 1 行代码

【值变化】全局变量 version："1.0" → "2.0"

─────────────────────────────────────
共 4 处语义变更

⚠ 包含破坏性变更（删除的函数仍有引用，或签名不兼容）
```

**检测的变更类型**：

| 类型 | 说明 |
|------|------|
| 删除函数 | 还有引用 → 明确警告会崩 |
| 新增函数 | 没调用方 → 提示可能是死代码 |
| 签名变化 | 参数/返回类型变了，列出新旧对比 |
| 实现变化 | 签名没变但函数体改了（AST 指纹比对） |
| 类变化 | 方法/属性增删、父类变化 |
| 全局变量 | 值变化、新增、删除 |

**AST 指纹**：用 `I:标识符;N:数字;OP:运算符` 序列化函数体，所以 `qty * 100` → `qty * 1.5` 能检测到。

---

## 8. 保存即执行 `watch`

**解决**：改一句就要手动跑一次，太烦。

```bash
$ chpp watch app.chpp

👀 监听 app.chpp...（Ctrl+C 退出）

hello world
✓ 运行成功（12ms）

[21:15:05] 文件变了，重新运行...
hello chronos
✓ 运行成功（8ms）

[21:15:20] 文件变了，重新运行...
✗ 第 3 行出错：identifier not found: foo
   （耗时 0s）
```

状态切换会明确提示方向：
- `✓ 现在能跑了（上次是错的）`
- `✗ 现在跑不了了（上次是对的）`

---

## 9. 代码统计 `stats`

**解决**：项目乱不乱，需要客观标准。

```bash
$ chpp stats examples/

代码统计：examples/
─────────────────────────────────────
文件数        8
总行数        695
代码行        508  (73%)
注释行        58  (8%)
空行          129  (19%)
函数数        58

复杂度 TOP 5：
  fibonacci.chpp:fibIterative  圈复杂度 3
  hello.chpp:filter            圈复杂度 3

函数平均长度  1 条语句
注释率        8%  ✓ 合理

重复代码：没有发现明显重复 ✓
```

有重复代码会直接指出来：

```bash
重复代码：发现 1 处相似片段（>5 行）
  a.chpp:2  ≈  b.chpp:2  （5 行，100% 相似）
```

**指标**：
- **行数分类**：代码 / 注释 / 空行（百分比）
- **圈复杂度**：1 + if/for/while/match case/`&&`/`||`；>10 标 ⚠，>7 标 ·
- **最长函数**：>50 条语句提示拆分
- **注释率**：<5% 提示偏低，>40% 提示注意同步
- **重复代码**：5 行滑窗 + 归一化（忽略空白和注释）

---

## 典型工作流

### 接手一个新项目

```bash
chpp stats src/              # 先看规模和健康度
chpp explain src/main.chpp   # 再听它讲一遍
```

### 日常开发

```bash
chpp watch app.chpp          # 边改边看，不用反复手动跑
```

### 重构

```bash
chpp impact src/core.chpp:42   # 改之前：会影响谁
# ...改代码...
chpp diff v1/core.chpp v2/core.chpp   # 改之后：语义有没有跑偏
chpp run --profile app.chpp    # 顺手看看有没有变慢
```

### 上线前

```bash
chpp migrate --check deploy/001.sql
chpp deps --health
```

### 排查线上问题

```bash
chpp record app.chpp                    # 复现现场
# 拿到 .chpprec 后在本地回放
chpp replay incident.chpprec -v
```

---

## 在 CI 里用

```yaml
- name: 迁移脚本检查
  run: |
    for f in migrations/*.sql; do
      chpp migrate --check "$f" || exit 1
    done

- name: 依赖健康度
  run: chpp deps --health

- name: 代码质量门禁
  run: chpp stats src/
```

`migrate` 和 `deps` 有风险时退出码非 0，天然适配 CI。

---

## 设计原则

这九个工具都遵循同一套思路：

1. **不引入外部依赖** — 全部用 Go 标准库实现，`impact` 用 `go/ast`，其余用项目自己的 `lexer`/`parser`
2. **输出给人看** — 中文描述 + 图标 + 行动建议，不是裸数据
3. **能接进 CI** — 有风险的场景退出码非 0
4. **不改变语言语义** — 都是只读分析，不会偷偷执行代码

---

## 相关文档

- [工程化工具详解](docs/ENGINEERING.md) — `impact` / `record` / `replay` / `profile` / `migrate` / `deps` 的完整说明
- [开发辅助工具详解](docs/TOOLING.md) — `explain` / `diff` / `watch` / `stats` 的完整说明
- [模块与扩展](docs/MODULES.md) — 标准库模块
- [主 README](README.md) — 语言语法与安装
