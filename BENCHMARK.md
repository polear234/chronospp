# 性能基准

> 测试环境：Linux 2 核 / 7.5GB，Go 1.22.5，GOMAXPROCS=1
> 方法：`go test -bench ... -benchtime=20x -count=3`，取中位数

## v1.6.0 → 本次优化

| 基准 | 旧版 | 新版 | 提升 |
|------|------|------|------|
| **for range 循环**（1 万次） | 76.0ms | 48.7ms | **-36%** |
| **函数调用**（fib(15)） | 19.6ms | 12.4ms | **-37%** |
| **赋值**（6 次） | 15.1µs | 11.6µs | **-23%** |
| while 循环（1 万次） | 41.8ms | 41.2ms | -1.5% |
| 100 万次循环（端到端） | 5082ms | 4606ms | -9.4% |

## 优化内容

### 1. Environment 惰性分配
`NewEnclosedEnvironment` 原来每次创建 5 个 map。改为只创建 `store`，
其余（`consts`/`history`/`varTypes`/`overloads`）惰性创建，
`ImportChain` 直接共享父引用（import 时才复制）。

循环体每轮都创建一个环境，这是最大收益来源。

### 2. 赋值路径合并查找
原来赋值一次要遍历作用域链 4 次：
- `GetVarType` → findScope
- `Get` → 递归 Get
- `Set` → findScope
- `isConst` → 再查

新增 `LookupVar`（一次拿到值+类型）和 `SetChecked`（一次完成常量检查+历史+写入）。

### 3. 小整数缓存
`-128..127` 复用同一对象，减少短命分配。

### 4. GOGC 调优
默认 `GOGC=100` 对解释器太激进，GC 占 20-30% 时间。
改为 `debug.SetGCPercent(400)`（用户显式设置环境变量时尊重用户）。

## 注意事项

### 不要复用循环环境！
曾经尝试让 `for` 循环复用同一个 `loopEnv`（每轮只更新变量），
性能有提升但**破坏闭包语义**：所有闭包会看到最后一次迭代的值。

```chronos
let fns = []
for i in range(3) {
    fns = fns + [fn() { return i }]
}
// 正确：0 1 2
// 复用环境：2 2 2 ← 错误
```

`interpreter/loop_semantics_test.go` 有测试守住这个语义。

### while 循环为何没提升
`while` 的循环体直接在父环境执行，不创建子环境，
所以环境优化对它无效。它的开销主要在 AST 遍历和赋值。

## 如何复现

```bash
# 端到端
go build -o chpp .
time ./chpp run perf.chpp   # perf.chpp 见下

# 微基准
GOMAXPROCS=1 go test ./interpreter/ -bench . -benchtime=20x -count=3 -run xxx
```

`perf.chpp`：
```chronos
let s = 0
let i = 0
while i < 1000000 { s = s + i  i = i + 1 }
print(s)
```
