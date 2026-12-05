# 开发工具链

2.0.0 补齐了「写代码」这条链路上最常用的七个工具。

## chpp test —— 测试

```chronos
import "test"

fn add(a, b) { return a + b }

test.run("加法正确", fn() {
    assertEq(add(1, 2), 3)
})

test.run("负数也对", fn() {
    assertEq(add(-2, 3), 1)
})

test.run("除零会抛错", fn() {
    assertThrows(fn() { return 1 / 0 })
})

test.skip("暂不测这个")
```

```bash
$ chpp test src/
✓ 加法正确（0.01ms）
✓ 负数也对（0.00ms）
✓ 除零会抛错（0.01ms）
○ 暂不测这个（跳过）

3 个通过，1 个跳过
```

**断言**：

| 函数 | 说明 |
|------|------|
| `assert(条件)` | 假则失败 |
| `assert(条件, "提示")` | 带自定义提示 |
| `assertEq(实际, 期望)` | 不等则失败，打印两边的值 |
| `assertThrows(fn)` | 函数没抛错则失败 |
| `test.skip(名称)` | 标记跳过 |

失败时退出码 1，可直接进 CI。

---

## chpp lint —— 静态检查

```bash
$ chpp lint src/
```

检查项：

| 级别 | 规则 |
|------|------|
| ✗ | 递归但没有退出条件 → 必然死循环 |
| ⚠ | 变量定义后从未使用 |
| ⚠ | `return` 之后还有代码（不可达） |
| ⚠ | 函数参数超过 5 个 |
| ℹ | 空函数体 |
| ℹ | 循环里重复算 `len()` |

```bash
chpp lint src/ --strict    # 警告也当失败
```

---

## chpp fmt —— 格式化

```bash
chpp fmt app.chpp          # 输出到标准输出
chpp fmt app.chpp -w       # 就地写回
chpp fmt src/ --check      # 只检查（需格式化时退出码 1）
```

输入：

```chronos
fn   add( a,b ){return a+b}
make x=add(1,2)
if x>2{print("big")}else{print("small")}
```

输出：

```chronos
fn add(a, b) {
  return a + b
}
make x = add(1, 2)
if x > 2 {
  print("big")
} else {
  print("small")
}
```

格式化**幂等**：格式化后的代码再跑一次不会有变化。

---

## chpp doc —— 文档生成

在定义上方写 `///` 注释：

```chronos
/// 计算两个数的和
/// @param a 第一个加数
/// @param b 第二个加数
/// @return 两数之和
fn add(a, b) { return a + b }

/// 把文本拆成单词
/// @param text 待拆分的文本
/// @return 单词列表
/// @example
///   splitWords("a b c")  // ["a","b","c"]
fn splitWords(text) { ... }
```

```bash
chpp doc src/ > API.md      # Markdown
chpp doc src/ --json        # JSON
```

支持的标签：`@param` / `@return` / `@example`（可多行）/ `@deprecated`。

只有带 `///` 注释的定义才会出现在文档里。

---

## chpp bench —— 基准对比

```bash
# 单个脚本
chpp bench app.chpp -n 20

# 对比两个实现
chpp bench impl_a.chpp impl_b.chpp -n 20
```

```bash
$ chpp bench impl_a.chpp impl_b.chpp

脚本                     平均耗时      最快        倍数
────                   ────────     ────       ────
impl_b.chpp                 7.7µs      2.5µs  1.00×（基准）
impl_a.chpp              209.52ms   175.77ms  27077.38× 慢

impl_b.chpp 比 impl_a.chpp 快 27077.4 倍 ✓
```

统计方式：跑 N 轮，**去掉最快和最慢各 10%** 再取平均，避免偶发抖动带偏。
波动超过 30% 会提示「结果可能不准」。

---

## chpp check-upgrade —— 升级兼容性

```bash
$ chpp check-upgrade src/
```

```
src/legacy.px
  ⚠ 文件后缀 .px 已不推荐，建议改成 .chpp
  ⚠ let 关键字（第 1 行，自 1.8.0 起）
     → 改用 make，let 只是兼容保留
  ✗ make 无类型标注且未赋初值（第 3 行，自 1.9.0 起）
     → 必须先声明类型，比如 make int x
```

升级前跑一遍，能提前发现「升级后跑不了」的代码。

---

## chpp pack-standalone —— 单文件打包

```bash
$ chpp pack-standalone app.chpp -o app

✓ 已打包: app
  入口:   app.chpp
  依赖:   2 个文件
          mid.chpp
          base.chpp
  模式:   加密混淆 (AES-256-CTR)
  运行:   ./app
```

**和 `chpp build` 的区别**：

| | build | pack-standalone |
|---|-------|-----------------|
| 主脚本 | ✓ 嵌入 | ✓ 嵌入 |
| import 的本地文件 | ✗ 仍需存在 | ✓ 递归嵌入 |
| 能否拷到别的机器 | 只能跑不依赖的脚本 | ✓ 完全自包含 |

已验证：把产物拷到空目录单独运行，依赖正常。

选项：
- `-o, --output` 指定输出名
- `--plain` 不加密（便于调试）

---

## 典型工作流

```bash
# 1. 写代码
vim app.chpp

# 2. 随手格式化
chpp fmt app.chpp -w

# 3. 静态检查
chpp lint app.chpp

# 4. 写测试并跑
chpp test app.chpp

# 5. 看性能
chpp bench app.chpp -n 20

# 6. 生成文档
chpp doc app.chpp > README.md

# 7. 发布单文件
chpp pack-standalone app.chpp -o app
```

## CI 集成

```yaml
- name: 格式检查
  run: chpp fmt src/ --check

- name: 静态检查
  run: chpp lint src/ --strict

- name: 测试
  run: chpp test src/

- name: 兼容性
  run: chpp check-upgrade src/
```

四步任意一步失败都会让 CI 红。
