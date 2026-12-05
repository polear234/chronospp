# Chronospp 1.8.0

语言大版本：新关键字、任意精度类型、列表语法改进。

## `make` 声明变量

```chronos
make x = 42              // 推荐写法
make int x = 7           // 带类型标注
make string s = "hi"
make float f = 1.5
```

`let` 保留兼容，两种写法等价。

## big int / big float 任意精度类型

语言内置，不需要 import，直接用。

```chronos
make big int x = 123456789012345678901234567890
make big float f = 3.14159265358979323846

// 算术精确运算，不溢出
make big int y = x + 1   // 123456789012345678901234567891
make big int z = x * 2   // 246913578024691357802469135780
```

C++ 风格的写法也能用：

| 写法 | 等价 | 说明 |
|------|------|------|
| `big int` | BigInt | 任意精度整数 |
| `big float` | BigFloat | 高精度小数 |
| `long` | big int | 替代 long |
| `long double` | big float | 替代 long double |
| `big big int` | big int | 替代 long long |

超出 int64 范围的字面量自动升级为 BigInt，不用手动转换。

## `string()` 函数

`str()` 的别名：

```chronos
string(123)  → "123"
str(456)     → "456"
string(1.5)  → "1.5"
```

## 列表字面量改为 `{}`

```chronos
make a = {1, 2, 3}       // 新写法
make a = [1, 2, 3]       // 旧写法兼容
make h = {"x": 1, "y": 2} // 字典用 key:value 自动区分
make e = {}              // 空列表
```

`{}` 会根据内容自动区分列表和字典：有 `key: value` 就是字典，否则是列表。

## `prints <<` / `inputs >>` 移入 stream

这两个数据流操作现在属于 `stream` 模块，需要显式导入：

```chronos
import "stream"
prints << "hello" << endl
make n = 0
inputs >> n
```

未导入时报错并提示正确写法。

## 修复

- **`fn` 函数参数类型注解**：`fn DTOB(int d)` 之前解析失败，现在正常
- **复合类型参数**：`fn f(big int n)`、`fn f(long long n)` 也支持了

## 升级

各平台产物见下方，直接覆盖安装即可。
