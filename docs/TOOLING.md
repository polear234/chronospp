# 开发辅助工具

继[工程化工具](ENGINEERING.md)之后，又是四个面向日常开发的小工具。

## 1. chpp explain — 把代码讲成人话

接手老代码时，不用从头读，让它先讲一遍。

```bash
$ chpp explain examples/fibonacci.chpp

「examples/fibonacci.chpp」这个脚本做了这些事：

1. 引入模块 math
2. 定义函数 fibonacci（n）
   · 这个函数会调用自己（递归）
   · 调用 2 次函数（如 fibonacci），判断 1 次，有返回值
3. 定义函数 main（无参数）
   · 定义 2 个变量，修改 1 次值，调用 3 次函数（如 range、fibonacci、print），循环 1 处，有返回值
4. 调用 main

─────────────────────────────────────────
没发现明显问题。
```

发现可疑代码时会主动提醒：

```bash
$ chpp explain bad.chpp

1. 定义函数 badRec（x）
   · 这个函数会调用自己（递归）
   · 调用 1 次函数（如 badRec），有返回值

─────────────────────────────────────────
发现 1 个值得注意的地方：

⚠ 第 1 行：函数 badRec 是递归的但没看出明确的退出条件
   建议：加一个 if 判断直接返回，否则会无限递归
```

**能力**：
- 逐条讲解顶层语句（导入、函数、类、变量、循环、调用）
- 函数体做摘要（定义几个变量、调用几次函数、判断几处）
- 检测递归 + 判断有没有退出条件（base case）
- 识别类/结构体的属性与方法

---

## 2. chpp diff — 两个版本的语义对比

文本 diff 只说哪行变了，这个说**行为**变了。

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
| 删除函数 | 如果还有引用 → 明确警告会崩 |
| 新增函数 | 如果没调用方 → 提示可能是死代码 |
| 签名变化 | 参数类型/返回类型变了，列出新旧对比 |
| 实现变化 | 签名没变但函数体改了（用 AST 指纹比对） |
| 类变化 | 方法/属性增删、父类变化 |
| 全局变量 | 值变化、新增、删除 |

**关键**：最后会判定是否包含**破坏性变更**——删除仍有引用的函数、或签名变化仍有调用。

---

## 3. chpp watch — 保存即执行

改代码 → 保存 → 自动重跑。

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

**特点**：
- 300ms 轮询检测，改完立刻响应
- 状态切换有提示：`✓ 现在能跑了（上次是错的）` / `✗ 现在跑不了了（上次是对的）`
- 显示每次运行耗时
- Ctrl+C 干净退出

---

## 4. chpp stats — 代码统计与健康度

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
  fibonacci.chpp:fibMemo       圈复杂度 3
  hello.chpp:filter            圈复杂度 3

函数平均长度  1 条语句
注释率        8%  ✓ 合理

重复代码：没有发现明显重复 ✓
```

有重复代码时会直接指出来：

```bash
重复代码：发现 1 处相似片段（>5 行）
  a.chpp:2  ≈  b.chpp:2  （5 行，100% 相似）
```

**指标**：
- **行数分类**：代码行 / 注释行 / 空行（百分比）
- **圈复杂度**：基础 1 + if/for/while/match case/`&&`/`||`；>10 标 ⚠ 过高，>7 标 · 偏高
- **最长函数**：>50 条语句提示拆分
- **注释率**：<5% 提示偏低，>40% 提示注意同步
- **重复代码**：5 行滑窗 + 归一化（忽略空白和注释）比对

---

## 完整命令一览

```bash
# 工程化（见 ENGINEERING.md）
chpp impact <file:line>           # 变更影响分析
chpp record / replay              # 生产错误复现
chpp run --profile                # 性能剖析
chpp migrate --check              # 数据库迁移检查
chpp deps --health                # 依赖健康度

# 开发辅助（本篇）
chpp explain <file.chpp>          # 代码讲成人话
chpp diff <old> <new>             # 语义对比
chpp watch <file.chpp>            # 保存即执行
chpp stats <dir>                  # 代码统计
```

## 典型工作流

```bash
# 1. 接手老项目，先看懂
chpp explain legacy/main.chpp
chpp stats legacy/

# 2. 开发时
chpp watch app.chpp                # 边改边看

# 3. 重构前
chpp impact src/core.chpp:42       # 改动会影响谁

# 4. 重构后
chpp diff v1/core.chpp v2/core.chpp  # 确认语义没跑偏

# 5. 上线前
chpp migrate --check deploy/001.sql
chpp deps --health
```
