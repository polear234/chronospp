# 自研后端（BACKEND.md）

Chronospp 的自研编译器后端正在独立建设中。现有 `chpp aot`（Chronospp → Go 源码 → `go build`）
保留为**语义 oracle 与回归基线**；自研后端不复用 Go 代码生成，最终目标是让 `chpp` 不依赖 Go
工具链也能产出原生可执行文件。

## 当前状态（第 62 轮）

**已有骨架（实验性）**：

```
Chronospp AST
  └─ ir.Lower（类型标注 + 作用域/变量 ID 解析 + 支持子集校验）
       └─ typed IR（ir/）
            ├─ Go AOT 生成器（现有 oracle，历史代码）
            └─ C 后端（cbackend/：生成 C + 运行时，调用本机 GCC/Clang）
```

- `ir/`：后端无关的 typed IR（`Program` / `Function` / `Stmt` / `Expr` / `Var`），
  表达式带保守静态类型（`INTEGER`/`FLOAT`/`STRING`/`BOOLEAN`/`NIL`/`DYN`），
  变量解析为唯一 ID（不受 C 关键字/作用域重名影响）
- `cbackend/`：C 代码生成器 + 内嵌 C 运行时（`runtime_c.txt`）+ C 编译器驱动（`compiler.go`）；
  Windows 优先使用已安装的 gcc/clang（含常见 MinGW 路径），找不到时回退到内嵌 TinyCC 0.9.27 win64
  （`tcc-win64.zip`，首次使用自动解压到 `~/.chronos/toolchains/tcc-0.9.27-win64/`）
- `chpp cbe`：实验性 CLI 入口（不改变默认 Go AOT）

```bash
chpp cbe app.chpp                    # 编译为 app（Windows 为 app.exe）
chpp cbe app.chpp -o app.exe         # 指定输出
chpp cbe app.chpp --emit-c out.c     # 同时保留生成的 C 源码
chpp cbe app.chpp --emit-c-only out.c # 只生成 C，不调用 C 编译器
chpp cbe app.chpp --cc /path/to/gcc  # 指定 C 编译器（也可用 CHPP_CC）
```

不需要 Go 工具链；C 编译器优先用本机已有的 gcc/clang，找不到时 Windows 可回退内置 TinyCC：

- **编译器选择顺序**：`--cc <路径>` > `CHPP_CC` > `PATH` 的 `gcc`/`clang`/`cc` >
  Windows 常见 MinGW/MSYS 路径 > `PATH` 的 `tcc` > 内置/受管 TinyCC
- **Windows 回退**：`chpp.exe` 内嵌 TinyCC 0.9.27 win64（zip 约 490 KB，首次使用自动解压到
  `~/.chronos/toolchains/tcc-0.9.27-win64/tcc/`，可用 `CHPP_TOOLCHAINS_DIR` 覆盖缓存根目录）
- **Linux/macOS**：使用 `PATH` 中的 gcc/clang/cc（或 tcc），也可用 `CHPP_CC` 指定
- **GCC/Clang 选项**：当前使用 `-std=gnu11 -O0`。已知 Windows x64 下 msvcrt `longjmp`/`RtlUnwind`
  在 `-O1`/`-O2` 时会在 `try`/`catch` + 运行时错误的示例中崩溃（`classes`、`exceptions` 等可稳定复现）；
  `-O0` 全部示例通过。优化选项待定位生成代码的 `setjmp` 问题后再恢复
- 生成代码使用 GNU statement expressions；TinyCC/GCC/Clang 均支持，MSVC 直接编译暂不支持
- TinyCC 以 LGPL-2.1+ 发布，归档来源 <https://bellard.org/tcc/>；许可证全文随包放在
  `cbackend/TCC-LICENSE.txt`

## 当前支持的子集（第 62 轮）

| 类别 | 支持 |
|---|---|
| 字面量/值 | int64、float64、string、bool、nil（动态 `RtValue` 运行时） |
| 变量 | `let` / `const` / `make`（无初始值声明，按 `zeroValueOfType` 取零值：int→0、float→0、string→""、bool→false、array→[]、dict→{}、any/无类型→nil）；顶层变量与函数作用域；`for` 循环变量 |
| 标识符解析 | 作用域内绑定（含隐式变量与无类型顶层函数名）静态解析为 cell；完全没有绑定的标识符读取与函数调用在当前语句行号处运行时报 `identifier not found: X`（`UnknownIdent`，可被 `try/catch` 捕获，对齐解释器/AOT 的通用路径）；调用先报 callee 错误再求值实参；普通内置函数名的隐式变量遮蔽（第 52 轮）：赋值前读取/调用回退到内置函数值，首次赋值后使用 cell 值（`ShadowedIdent`，闭包捕获同一 cell）；求值器特殊全局名与全局数组高阶函数名的隐式赋值（第 55/59 轮）：赋值前读取/复合赋值报 `identifier not found`（可 catch），赋值后读取同名变量；全局数组高阶函数名 `map/filter/forEach/reduce/find/sort` 调用在绑定未定义时回退特殊形式、首次赋值后调用绑定值（`Call.HofVar`，第 59 轮）；**thisMemberHint（第 50 轮，三端对齐）**：实例方法/方法内闭包/嵌套函数/同名隐式局部漏写 `this.` 时，按实例实际类的自身字段/方法返回针对性提示（`identifier not found: X（类 C 的字段，这里要写 this.X）` 或 `…的方法，这里要写 this.X()）`）；非成员/父类未复制字段/父类方法/非实例 `this` 仍报通用 `identifier not found`；CBE 经 `UnknownIdent.ThisVar`（协同采集闭包捕获）+ 运行时 `rt_this_unknown_hint` 实现，AOT 方法环境补充 `this`/`super` 绑定与 `aotUnknownIdent`；**无类型顶层函数名活绑定（第 57 轮）**：声明执行前读取/调用/闭包提前调用运行期 `identifier not found`（可 catch），声明点 `Define` 写入函数闭包后原地可用，所有引用同一 cell |
| 变量历史 / traveller | 所有变量成功赋值时在当前 cell 记录旧值（上限 100 步；声明/`make`/表达式位置命名函数重定义清空历史；类型检查/转换失败不记历史）；`x.rollback()` 回滚普通变量，错误文案 `cannot rollback X: no previous value`；`let/make traveller <支持的类型>` 声明 traveller 变量（cell 标记，读取仍透明返回当前值），提供 `.current`/`.value`/`.history`/`.changes`/`.step` 属性与 `history()`/`at(n)`/`changes()`/`step()`/`reset()` 方法，`rollback()` 空历史报 `Traveller history is empty`；`.changes()` 方法返回 `[{from, to}, ...]` 哈希数组，`.changes` 属性返回 `[[old, new], ...]` 二维数组（对齐解释器两种访问的差异）；闭包捕获/共享同一 cell 历史；traveller 字典等普通属性/方法透传到当前值；特殊方法实参求值顺序对齐（`rollback(...)` 有参不变量求值、`history/changes/step/reset` 忽略且不求值实参、`at` 仅恰一个参数时求值）；`mark()/restore()/diff()` 见环境时间点行 |
| 环境时间点 | `mark([name])` 创建 `MARK` 对象（`type` 为 `MARK`、str/打印 `<mark NAME>`、按对象身份相等）；有实参时只求值第一个实参并以其 Inspect 文本为名称（多余实参不求值），无参默认名为 `t<序号>`；快照当前运行时环境的非 const 变量（排除正在初始化的声明变量；含函数参数、局部命名函数、类/interface/import 绑定、闭包 cell）及顶层函数绑定（对齐解释器 env.store 的 SnapshotMark）。`restore(mark)` 参数个数≠1 时先报 `restore 需要一个时间点参数` 且不求值实参，参数非 MARK 报 `restore 的参数要是 mark() 返回的时间点`，按快照写回匹配 Var ID 的当前 cell（不改赋值历史、不恢复常量、不删除新变量），返回快照非 const 项数（含顶层函数绑定）；`diff(mark)` 参数个数≠1 先报 `diff 需要一个时间点参数` 且不求值实参，参数非 MARK 报 `diff 的参数要是 mark() 返回的时间点`，返回变化/新增的变量与顶层函数名数组（类型或 Inspect 文本变化；新声明变量/函数出现；CBE 顺序为声明顺序 + 新函数顺序，解释器 Go map 顺序不确定，调用方须自行 sort）。已知限制：跨运行时环境恢复/比较不会创建新绑定（只更新同环境匹配 Var ID 的 cell）；快照不含 const（mark 后新声明 const 不出现在 CBE diff；restore 本来也跳过 const）；无参默认名文本与解释器/AOT 的随机纳秒时间名不同 |
| 集合 | 数组字面量 `[...]`；数组下标读写（负索引读、越界读 nil、越界写报错）；字符串下标读（UTF-8 rune）；数组/字符串切片 `a[low:upper]`（缺省边界、负索引、越界收敛、切片返回新数组/字符串）；`push`/`pop`；`len`/`type`/`bool`；数组 `+` 拼接；`for x in 数组/字符串` |
| 字典 | 字面量 `{key: value, ...}`（键支持整数/浮点/字符串/布尔）；`let dict d = {}` 造空字典（无标注的 `{}` 仍为空列表，这是解析器既有语义）；下标读缺失返回 nil、下标写新增/更新；复合赋值支持字典下标；`len`/`type`/`for k in 字典`（遍历键）；方法 `length/keys/values/has/remove/get`（`get(key, default)` 支持缺省值） |
| 方法 | 字符串：`length/upper/lower/trim/contains/split/replace/slice/indexOf/concat/reverse/join`；数组：`length/push/pop/shift/unshift/insert/removeAt/indexOf/contains/slice/concat/clear/join/reverse`；数组高阶方法 `map/filter/forEach/find/reduce`（回调为函数值，`reduce` 支持初值）；类型分派与参数个数在运行期检查（用户类方法同样在运行期查找）；**方法/`init` 支持 `else` 分支**（语义同函数 `else`，共享环境并可访问 `this`/`super` 与体内局部变量） |
| 全局数组高阶函数 / sort | 调用点形式 `map(arr, fn)` / `filter(arr, fn)` / `forEach(arr, fn)` / `find(arr, fn)` / `reduce(arr, fn[, init])` 与 `sort(arr)` / `sort(arr, fn)`（仅在无同名用户函数/绑定时生效，用户同名声明优先；第 59 轮起同名隐式变量在首次赋值前仍回退 HOF，赋值后调用该变量；显式 let 同名声明执行前回退 HOF）；高阶函数参数个数/首参数类型/回调非函数错误为可捕获运行时错误，文案对齐解释器（如 `map expects at least 2 arguments (array, function), got 1`、`map: first argument must be array, got INTEGER`）；`filter`/`find` 真值按解释器 `isTruthy`（nil/false 为假，其余为真，经 `bool()` 返回的布尔已修复为规范 TRUE/FALSE）；`sort` 返回新数组不改原数组、稳定排序，默认数字升序（含数字字符串，按解释器 `toFloat`）否则按 `Inspect()` 字符串比较，比较器必须返回数字（错误可捕获），参数个数/首参数/比较器类型错误文案对齐解释器 |
| 运算 | `+ - * / %`、比较 `< <= > >= == !=`、逻辑 `&& || and or`、一元 `- ! not`（值/错误行为对齐解释器的主要路径） |
| 控制流 | `if/else`、`while`、`for x in range(1~3 参数)`、`for x in 数组/字符串`、`break`、`continue`、`while/for ... else`（自然结束执行、break 跳过） |
| match | `match (value) { case cond: { ... } default: { ... } }` 作为表达式/语句/返回值；按 case 顺序惰性比较条件；`objectsEqual` 严格类型比较（int 与 float 不相等）、数组/字典/函数/实例按身份比较；无匹配且无 default 返回 nil；嵌套 match；分支内 `let`/`if`/`for`/`try/catch`/闭包/局部命名函数；分支内的 `break`/`continue` 可作用于分支内部循环；**语句位置 match**（第 49 轮）分支内直接 `return`/`break`/`continue` 支持，作用于外层函数/循环并穿透 try/finally 现有控制流；**表达式位置 match**（第 54 轮）分支内 `return`/`break`/`continue` 支持：产出 `RETURN_VALUE`/`BREAK`/`CONTINUE` 值对象（type/str 对齐解释器，`str` 为内部值/`break`/`continue`），分支立即以该值结束，函数隐式返回边界解一层 ReturnValue（显式 `return x` 的包装与边界解包互相抵消，返回的 ReturnValue 值对象保留）；`break`/`continue` 目标为 match 外循环或无循环时产出值对象，分支内循环自身仍正常跳出/继续；分支内 try/finally/transaction 的逃逸先执行 finally 再结束 match；嵌套函数体恢复普通 return 语义；嵌套表达式 match 内层逃逸只结束内层；顶层 match 逃逸同样产出值对象 |
| 模块（math） | 内置 `import "math"` / `import "math" as m`（默认绑定 math；重复导入同作用域同名时覆盖/复用变量；函数/块内局部导入）；模块值 `type` 为 `MODULE`、`str` 为 `<module math>`、按身份比较；属性访问返回导出函数或常量、缺失返回 nil；模块方法调用/函数值保存后再调用；`math.sqrt/floor/ceil/sin/cos/tan/asin/acos/atan/log/log2/log10/exp/abs/pow/round/min/max/random/randInt` 与 `PI/E/inf`；函数的 `type` 为 `BUILTIN`、`str` 为 `builtin function`；数字/数字字符串参数转换、可变参数与错误文案对齐解释器 |
| 模块（json） | 内置 `import "json"` / `as 别名`；`json.parse(text)`（对象/数组/字符串/数字/bool/null，数字先按 Go `encoding/json` 的 float64 解析后整数值转 INTEGER，`1.0`/`1e2` 也是 INTEGER）、`json.stringify(obj)`（键按 Go map marshal 的字节序排序、紧凑输出）、`json.pretty(obj)`（两空格缩进，空对象/空数组 `{}`/`[]`）、`json.valid(text)`（非字符串返回 false）；精度与边界：Go 风格浮点格式（`1e+21`、`1e-7`、`-0`、`1.2345678901234567`），字符串转义（`\"` `\\` `\n` `\r` `\t`、控制字符 `\u00xx`、`<>&` 与 U+2028/U+2029 转义、代理对解码），NaN/Inf 报错 `json: unsupported value: ...`，非 JSON 值序列化为 null，键来自 `Key.Inspect()` 字符串；常见非法 JSON 的 `JSON 解析失败: ...` 文案对齐解释器；模块/函数 type、str、成员缺失错误一致 |
| 模块（fs） | 内置 `import "fs"` / `as 别名`；`read(path)`（返回字符串，保留字节）、`write(path, content)`（覆盖写，返回字节数）、`append(path, content)`（追加，返回字节数）、`exists(path)`、`isDir(path)`、`size(path)`、`list(dir)`（排序后的名称数组，不含 `.`/`..`）、`mkdir(path)`（递归创建）、`remove(path, recursive?)`（递归用 `true`，`RemoveAll` 语义）、`rename(old, new)`、`join(...parts)`、`base(path)`、`dir(path)`、`ext(path)`、`abs(path)`；参数个数/类型错误文案、文件操作错误前缀（`fs.X 失败: ...`）、Unicode 文本内容、空目录/嵌套目录/缺失路径语义对齐解释器；路径规则按 Windows/POSIX 平台分隔符对齐 Go `filepath` |
| 模块（os） | 内置 `import "os"` / `as 别名`；`readFile`/`writeFile`/`appendFile`（Inspect 参数转换，`writeFile`/`appendFile` 自动建父目录并返回 nil）、`readBinary`（字节转 0-255 整数数组）、`writeBinary`（整数数组按低 8 位回绕，返回字节数并自动建父目录；非数组/非整数元素报错文案对齐）、`exists`、`remove`（文件或空目录）、`mkdir`（递归）、`listDir`（默认 `.`，排序名称数组）、`join`/`abs`/`basename`/`dirname`（Inspect 转字符串 + Go filepath 语义）、`getenv`/`setenv`（缺失变量返回空串）、`cwd`/`chdir`；参数不足错误文案、文件操作错误前缀 `os.X:` 对齐解释器；`os.run`/`os.exec`（第 60 轮）：`os.run(name, args...)` 直接执行程序（不经 shell），所有参数按 Inspect 转字符串，分别捕获 stdout/stderr，返回 `{code, out, err}` 哈希（非零退出码保留）；`os.exec(command)` 经 shell（Windows `cmd.exe /c`，POSIX `sh -c`），成功返回 stdout 字符串、非零退出返回 stderr 字符串，额外参数忽略；缺参错误 `os.run 需要命令名`/`os.exec 需要一条命令`、找不到命令 ENOENT 文案 `os.run: exec: "name": executable file not found in %PATH%`/`$PATH` 对齐解释器；子进程 stdin 指向空设备、继承环境变量；同步阻塞执行 |
| 模块（crypto） | 内置 `import "crypto"` / `as 别名`；`md5`/`sha1`/`sha256`/`sha512`（字符串字节 → 小写十六进制）、`hmacSha256(data, key)`（长密钥先哈希、十六进制）、`base64Encode`/`base64Decode`（标准字母表、`=` padding、解码忽略 CR/LF、常见错误 `illegal base64 data at input byte N`）、`hexEncode`/`hexDecode`（小写编码、大小写解码、奇数长度/非法字节错误文案对齐）、`randomBytes(n)`（1..65536，返回 2n 位十六进制；POSIX 用 /dev/urandom，Windows 回退时间种子 PRNG）；纯 C 实现标准 MD5/SHA-1/SHA-256/SHA-512/HMAC，多块/填充边界与 Go 结果一致；参数个数/类型错误文案对齐（`需要 1 个字符串参数`/`参数必须是字符串`/hmac 专用提示） |
| 模块（stream） | 内置 `import "stream"`；模块 type/str、导出 `__stream_loaded__ = true`；`prints <<` / `cout <<` 链式输出（左结合，逐值 `Inspect()` 不换行不加分隔）、右侧 `endl` 输出换行、`flush` 刷新 stdout（不把它们当变量求值）；`inputs >> 变量` 按行从 stdin 读取（ReadInput 语义：去掉行尾 `\r\n`，字符串保留其它空白/空格）：显式 `int/float/bool/string/any/array/dict` 或未标注 let 按初值推断 int/float/string/bool；int/float 按 TrimSpace 后解析，失败报 `inputs >> NAME：期望整数，收到 "原始行"` / `期望小数，收到 "原始行"`（先消费该行）；bool 仅 `true/1/yes` 为真，其它为假；default/any 直接按原行字符串存入；未导入（错误提示先给出 import 写法）、右侧非变量、未声明变量、无类型变量（数组/哈希/函数/参数或无类型元数据）分别对齐解释器错误文案；运行时仅把名为 `stream` 的 MODULE 视为已导入（别名不算） |
| 模块（test） | 内置 `import "test"` / `as 别名`；导出 `run`/`skip`（`type` 为 BUILTIN、`str` 为 `builtin function`，模块 type/str 与 `math` 等一致）；独立运行（`chpp cbe` 产物）不在 `chpp test` 运行器上下文里：`test.run(name, fn)` 校验 2 个参数、名称必须是字符串、第二参数必须是普通函数（非绑定方法/内置函数）后直接返回 nil，不执行测试函数；`test.skip(...)` 任意参数返回 nil；参数错误文案对齐解释器（`test.run 需要 2 个参数（名称, 测试函数）` / `第一个参数必须是测试名称（字符串）` / `第二个参数必须是函数`）。另提供内置 `assert(cond[, msg])`、`assertEq(actual, expected[, msg])`、`assertThrows(fn)`：失败时以运行时错误抛出，可被 `try/catch` 捕获；`assert` 用逻辑真值（0/0.0 为假）、自定义提示仅接受字符串、默认提示 `期望为真，实际 <Inspect>`；`assertEq` 用严格类型比较（与解释器 `objectsEqual` 一致，int 1 与 float 1.0 不相等）、提示格式 `期望 <期望>，实际 <实际>`、第三参数字符串时加 `提示：` 前缀；`assertThrows` 捕获函数内任何 throw/运行时错误，要求参数为普通函数，未抛错报 `期望抛出错误，但没有`；三者参数个数错误为运行时可捕获错误（对齐解释器，不做编译期 arity 拒绝） |
| 模块（ui） | 内置 `import "ui"` / `as 别名`（第 53 轮）；导出 `reset`/`title`/`text`/`button`/`input`/`checkbox`/`slider`/`select`/`list`/`progress`/`image`/`row`/`card`/`show`/`html`（`type` BUILTIN、`str` builtin function，模块 type/str 与其他内置模块一致）；元素 ID（`eN`）与回调 ID（`cb_N`）共用 Seq，按解释器顺序递增（title/text 先 registerElement；button/input/checkbox/slider/select 先 registerCallback 再 registerElement；row/card 不注册且返回 nil）；回调只接受普通函数（非绑定方法/内置），仅登记 ID 不执行；元素 type `UI_ELEMENT`、Inspect `<ui tag id=eN>`、按实例身份比较、不可作哈希键；元素方法 `update(text)`/`set(text)`（设置 Inspect 文本、置 dirty、返回元素）与 `id()`；参数/方法错误文案对齐解释器（`ui.title 需要文本`、`ui.button 需要文本`、`e1.update 需要一个字符串`、`UI 元素不支持方法 X`）；HTML 渲染逐字节对齐解释器/AOT（内联 CSS/JS、转义 `& < > "`、默认 placeholder `请输入...`、slider/checkbox/progress/select/list/row/card 等全部标签与回调桥）；`ui.show() == ui.html()`；独立进程启动时 UI 状态为初始空状态，`reset()` 清空 root/Seq；宿主点击/输入回调不是 CLI 能力（同解释器/AOT） |
| 模块（本地文件） | `import "path"`/`as 别名`/函数或块内导入；按解释器规则相对导入文件目录或绝对路径解析 `path`、`path.chpp`、`path.px`、`path/index.chpp`、`path/index.px`；本地文件优先于内置 math/json；编译期缓存模块入口，**每次 import 执行创建独立模块实例**（独立 env/闭包/状态），嵌套导入同样独立；模块根环境全部绑定通过活 cell 导出（函数修改模块变量后成员读取同步；`export` 关键字不筛选导出）；模块对象 `type`/`str` 按 `filepath.Base(import 写法)`；模块成员缺失/调用错误文案对齐；循环 import 编译期检测并明确报错；模块顶层函数按语句顺序作为局部闭包 lower（支持自递归/闭包捕获；第 61 轮起支持同环境前向引用与互递归） |
| 赋值 | `=`、复合赋值 `+= -= *= /= %=`（变量、数组/哈希下标、切片赋值）、语句级自增/自减糖 `x++` / `x--`（解析为 `x += 1` / `x -= 1`，仅变量/下标/属性的语句形式；前缀与表达式位置不支持）、`const` 只读检查（运行时 `RtCell.is_const` 标记；赋值/复合赋值抛可 catch 的 `cannot reassign to constant: X`，检查先于类型约束转换；`import` 覆盖已有 const 绑定走 `rt_cell_redefine`，保留 const 标记、清类型约束，后续赋值仍报只读；`inputs >>` 对 const 不更新）；**未声明直接赋值**（第 46 轮）：在当前词法/运行时环境隐式创建变量，lowerer 预扫描同环境（含嵌套 if/while/try/match 与 for-else）的赋值目标，先在作用域入口建未定义 cell（`rt_cell_new_undefined`，`Var.Implicit`），首次赋值前读取/复合赋值报运行时 `identifier not found: X`（可 catch；`rt_cell_get_checked`），首次赋值不记历史、后续赋值记历史，显式 let/const 复用同一 cell 并置 defined；闭包/闭包重定义、for 每轮环境与 catch 环境各自独立，if/while 共享外层；RHS 先于目标创建求值；普通内置函数名的隐式遮蔽（第 52 轮）：赋值前读取/调用回退到内置函数值（`ShadowedIdent` + `rt_cell_get_or_builtin`），首次赋值后使用 cell 值，闭包/函数捕获同一隐式 cell，非函数调用先求值实参再报 `not a function: T`；特殊全局名的隐式赋值（第 55 轮）：`mark`/`restore`/`diff`/`withSnapshot`/`Timeline` 与 `prints` 可隐式赋值/读取（时间旅行 API 的命名调用仍按解释器无条件特殊拦截；独立 CLI 中 `prints` 调用按普通变量），AOT 同步修正 `withSnapshot`/`Timeline` 在变量绑定后的调用；隐式赋值 `start`/`close`/`startTime`/`inputs` 与 `map`/`filter`/`forEach`/`reduce`/`find`/`sort` 自第 59 轮起支持（HOF 名调用在绑定未定义时回退特殊形式，首次赋值后调用绑定值；赋值前读取报 `identifier not found`）；仅给带参数类型标注的顶层函数名赋值仍编译期带行号拒绝（无类型顶层函数名赋值自第 56 轮起支持）；**类型化变量赋值**（显式 `let int/float/bool/string/array/dict/any`、`make`、标量初值推断类型的无标注 let、带类型标注的函数/闭包/方法参数）先按解释器 `coerceToType` 隐式转换再做 `checkVarType`，失败报 `type mismatch: declared T, got U`（可被 `try/catch` 捕获，失败时不改原值；数值字符串→int/float、float→int、int→float 等转换一致）；数组/字典/nil 初值的无标注变量与 `any` 变量不受约束；全局变量、闭包捕获变量按 cell 共享同一类型约束；`inputs >>` 按已声明类型解析后直接写入；事务回滚恢复旧值不重新检查；**切片赋值** `a[low:upper] = v` / `a[low:upper] += v` 按解释器 `evalAssignTarget` 语义取 `low` 作普通下标，`upper` 忽略且不求值，无下界为 nil 下标并报 `array index must be integer`；赋值目标下标要求数组整数、负下标/越界 `index out of bounds`，哈希键错误 `unusable as hash key`，字符串/非数组 `index assignment not supported on T`；复合赋值旧值读取走 `rt_index_get_assign` 对齐这些错误 |
| 函数 | 顶层 `fn`、参数、递归、`return`、末尾表达式作为隐式返回值（部分控制流情形）；**顶层函数声明前调用（第 57/58 轮）**：无类型函数名在全局活绑定 cell，带参数类型标注的顶层函数同样有全局隐式活绑定 cell 与独立声明门控 cell（`$fn_gate_<name>`，声明点 `Define` true）；声明先点亮门控，再仅在普通绑定未定义时写入函数值（不覆盖已有赋值/let）；声明执行前读取/调用/闭包提前调用运行期 `identifier not found`（可 catch，门控先于实参求值），声明后可用；无类型与带参数类型标注函数都可按当前绑定读取、调用、赋值；顶层调用带类型函数按实参类型查重载表（精确/可隐式转换/any），未匹配时回退普通绑定并第二次求值实参（函数/闭包/for/catch 子环境只看普通绑定）；同名带参数类型标注顶层函数重载仍编译期拒绝；函数值：顶层函数引用、匿名函数 `fn(...) { ... }`、闭包（按引用捕获外层局部变量/参数/`for` 循环变量，捕获会传递到外层闭包）、函数作为参数/返回值/数组或字典元素、间接调用；`type(f) == "FUNCTION"`、打印形式与 `==` 身份语义对齐解释器；**局部命名函数**（语句位置、自递归、闭包捕获、`for` 每轮独立绑定、`catch`/`if` 块内、顶层 `if` 中定义全局函数、遮蔽同名顶层函数、给局部函数名重新赋值；**第 61 轮：局部前向引用与互递归**——同环境语句位置局部命名函数在作用域入口预声明为未定义隐式 cell，先创建的闭包捕获该 cell，声明执行前读取/调用报可捕获 `identifier not found`，声明执行后可用；覆盖嵌套 if/while/try/match/transaction、函数体与 else、模块顶层；`let` 与表达式位置命名函数不预声明，仍在求值时定义）；**`export` 语句**：顶层/局部 `export fn`、`export expr`（作为语句结果参与隐式返回）、`export {names}`（无操作，结果为 nil）；变量/局部函数调用优先于同名顶层函数/内置函数解析；**函数 `else` 分支**（`fn f(...) { ... } else { ... }`：函数体执行完后运行——正常结束、提前 `return`、函数体抛错都会运行；与函数共享环境，可读参数/体内局部变量/`this`；else 的返回值、`return`/`break`/`continue` 与错误均被忽略；函数返回值仍是函数体结果或提前 `return` 值；顶层函数、闭包、局部命名函数、方法、`init` 均支持） |
| 表达式位置命名函数 | `let f = fn g(...) {...}`、作为参数/返回值/调用/print 值；求值时在当前环境定义/覆盖绑定并返回函数值，覆盖已有绑定时清除其类型约束（`rt_cell_redefine`，对齐解释器 `Environment.Define`）；支持自递归、后续按名调用、局部遮蔽外层、函数/闭包内定义、类型标注、共享外层变量；同名重定义复用当前绑定 |
| 表达式位置 class/interface | `let c = class C {...}`、`return interface I {...}` 等表达式位置求值时定义名字（覆盖绑定清类型约束，`rt_cell_redefine`）并返回类/接口对象；属性/接口先于新名字绑定求值（与 `evalClassLiteral` 一致），支持方法/泛型/继承/implements/后续 `new` 与 `type`/`str`；第 45 轮 AOT 同步修复表达式扫描（`scanNamedFuncLits` 识别 ClassLiteral/InterfaceLiteral 并扫描父类与属性） |
| 类型标注 | 函数、闭包、类方法的参数与返回类型标注（含 C 风格返回类型 `int f(...)`）；支持 `int/float/string/bool/array/dict/any/void` 与未知自定义/泛型类型名；数值字符串/`float→int`/`int→float`/字符串→`float` 隐式转换；返回类型转换与 void/类型检查；`nil` 参数跳过检查；泛型函数的类型参数被忽略（与解释器一致）；**带初始值的 `let int/float/bool/string/any/array/dict` 变量类型标注**：初值按 Go 规则转换（字符串数字→int/float、float→int、int→float），不匹配报 `type mismatch: declared T, got U`；无标注 let 的字面量初值推断类型元数据（供 `inputs >>`），其他初值运行时按值推断；未标注变量其余行为仍动态 |
| 类 | `class Name { field = expr; fn method(...) {...} }` 声明（顶层或函数/闭包内局部类）；属性默认值在类声明时求值、实例构造时浅拷贝（与解释器一致，数组/字典默认值跨实例共享）；`new C(args)` 与 `C(args)` 构造（调用/继承 `init`，参数按解释器语义缺省 nil/多余忽略）；`this` 字段读写、属性访问/动态新增字段、属性复合赋值；实例方法与字段函数调用；方法绑定 `let f = obj.method`（`type` 为 `METHOD`、打印 `<method name>`、调用允许缺省/多余参数）；类成员访问 `C.method`（未绑定 `FUNCTION`）；`type`/`str` 输出 `CLASS`/`INSTANCE` 与 `<class Name>`/`<instance of Name>`；方法体内闭包按引用捕获 `this` |
| 继承 | `class B extends A`；方法/`init` 沿父类链查找；`super.method(...)` 与 `super.method` 绑定到当前实例（从当前方法所属类的父类开始查找）；`super.property` 读取直接父类声明的默认属性；多级继承与嵌套闭包中的 `super`；父子类字段默认值语义、继承方法绑定、`super` 错误文案对齐解释器（父类字段默认值不自动复制到子类实例、类成员访问只查自身） |
| 接口 | `interface Name { fn method(params)... }` 声明（顶层或函数/闭包内局部）；`class C implements I, J` 在类声明时按名称校验：接口对象存在、类型为接口、类（含继承链）具备接口要求的全部方法名；接口对象 `type`/`str` 为 `INTERFACE`/`<interface Name>`；错误文案对齐解释器（接口不存在/不是接口/缺少方法，均可被 try/catch 捕获）；与解释器一致不校验方法参数签名 |
| 泛型类 | `class Box<T, U>` 声明；`new Box<int, string>(...)` 特化（每次 new 创建特化类，名称如 `GB<int>`）；类型实参个数/非泛型带类型参数错误文案与解释器一致；`new GB(...)` 缺少类型参数报错；方法参数/返回类型中的类型参数替换为实参类型；按解释器规则从自身 `init` 参数名与类型替换推断字段类型约束，并在字段赋值时转换/检查；泛型类继承/`super`、实例 `str`/`type`；直接 `G(...)` 调用不特化（与解释器一致） |
| 运算符重载 | 类方法 `operator+ - * / % < <= > >=`：二元运算在原生类型分支都未命中后，若左操作数为实例且类继承链上有对应 `operator<op>` 方法，则以 `this=左操作数`、首参=右操作数调用；支持子类覆盖、继承方法、复合赋值（`v += x` / `v *= x` 走 `rt_add`/`rt_mul`）与 `str()`；运算符方法以原始右操作数直接调用（不强制参数转换/返回类型检查，对齐解释器 `tryOperatorOverload`）；`==`/`!=` 始终走原生相等，`&&`/`||` 走原生逻辑，不触发重载 |
| 异常 | `throw`（字符串按原文、其它值按 Inspect 文本作为消息）；`try/catch/finally`；`catch (e)` 绑定错误消息字符串，catch 有独立环境（闭包可捕获 catch 变量/局部变量，每次 catch 执行独立 cell）；运行时错误（除零、下标、函数值调用错误等）可被捕获；`finally` 总是执行（含 `return`/`break`/`continue` 与异常路径），finally 自身的 `return`/`break`/`continue` 结果按解释器语义忽略；未捕获异常输出 `ERROR` 并以退出码 1 结束 |
| 事务 | `transaction { ... }` 语句：入口快照当前运行时环境可见的非 const 变量值（浅快照：仅变量绑定，数组内容/实例属性等对象内部变更不撤销）；体内 `throw` 或运行时错误时恢复这些变量并把原错误（含原行号）重新抛出；成功不回滚；`return`/`break`/`continue` 不回滚，并按外层 try/循环语义传播；嵌套 transaction 逐层回滚（内层回滚后重新抛给外层，外层再回滚并继续抛）；体内新声明的变量不在入口快照内，回滚后仍保留；外层环境（全局/外层函数/闭包捕获的变量）不属于当前环境快照，不回滚；const 变量不恢复（对齐 `SnapshotMark`/`RestoreMark`） |
| 值快照 | `withSnapshot(targets, callback)`：targets 须为数组（否则 `withSnapshot first argument must be an array of targets, got T`），每个元素须为数组/字典（否则 `withSnapshot target must be array or hash, got T`），参数个数错误 `withSnapshot expects 2 arguments (targets, callback), got N` 且错误前不求值实参；先逐项快照 targets（数组记录当前长度、字典复制全部键值对），再求值并零参调用 callback，保留其返回值；回调执行抛错/运行时错误时恢复全部 targets 并按原消息/行号重抛；回调表达式本身求值抛错时不恢复（对齐解释器）；数组恢复仅在快照长度 <= 当前长度时截断（不恢复被删元素或内部元素修改）；字典全量恢复键值对。`Timeline(target)`：参数个数错误 `Timeline expects 1 argument (target), got N` 且错误前不求值实参；target 须为数组/字典（否则 `Timeline target must be array or hash, got T`）；type `TIMELINE`、str `<timeline>`、按对象身份相等；`commit()` 追加当前快照（数组长度/字典键值对；目标不再是数组/字典报 `timeline target is no longer array or hash`）返回 nil；`undo()` 弹出最近提交并原地恢复、返回 target（空栈报 `timeline undo: no committed state to restore`）；方法带参先报 `METHOD takes no arguments`，未知方法 `unknown timeline method: X`；数组恢复同样只截断不增长，字典全量恢复 |
| 内置函数 | `print`/`println`/`str`/`string`/`int`/`float`/`bool`/`type`/`len`/`abs`/`min`/`max`/`push`/`pop`/`shift`/`unshift`/`keys`/`values`/`unique`/`flatten`/`zip`/`enumerate`/`sum`/`product`/`floor`/`ceil`/`round`/`sqrt`/`pow`/`random`/`sleep`/`now`/`elapsed`/`input`/`inputInt`/`inputFloat`/`range`/`assert`/`assertEq`/`assertThrows`；`min`/`max` 支持可变参数与单个数组参数（数字字符串按 `toFloat`）；`shift`/`unshift` 原地修改数组并返回首元素/数组，`keys`/`values` 返回字典键/值数组（顺序为 C 后端插入序，解释器 Go map 顺序不确定），`unique` 按严格 objectsEqual 去重保序（int 1 与 float 1.0 不同），`flatten` 展平一层，`zip` 按最短长度组合二维数组，`enumerate` 生成 `[[下标,值],...]`（第二参数为整数时作起点，否则忽略），`sum`/`product` 仅接受数字（全整数返回 INTEGER，否则 FLOAT）；`floor`/`ceil`/`round` 返回 INTEGER（参数须为数字/数字字符串，错误 `floor expects 1 number` 等），`sqrt` 返回 FLOAT（负数报 `sqrt 不能对负数开方`），`pow` 返回 FLOAT（错误 `pow expects 2 arguments`/`pow 需要两个数字`），`random()` 返回 `[0,1)` FLOAT、`random(n)` 返回 `[0,n)` INTEGER、`random(a,b)` 返回 `[a,b)` INTEGER（错误 `random(n) 需要正数`/`random(a, b) 需要 b > a`/`random 最多接受 2 个参数`），`sleep(秒)` 只接受 INT/FLOAT 并单线程阻塞（错误 `sleep expects a number, got T`/`sleep: 秒数不能为负`），`now()` 忽略参数返回 Unix 秒 FLOAT，`elapsed(start)` 返回 FLOAT（错误 `elapsed expects a number, got T`）；`input([prompt...])` 先输出第一个参数的 Inspect 作为提示（无换行），再读一行去掉 `\r\n`（EOF 返回 `""`），多余参数忽略；`inputInt`/`inputFloat` 对 TrimSpace 后的内容解析并返回 INTEGER/FLOAT，失败报 `inputInt: 无法解析整数 "..."` / `inputFloat: 无法解析浮点数 "..."`（可 catch）；`range([start,] end[, step])` 返回惰性 RANGE 对象（参数须为整数，step 不能为 0，错误文案对齐解释器），`type` 为 RANGE、`len`/`for`（含循环变量持有 Range）/`str`/打印可用（元素数 > 1000 时打印 `<range: N items>`），不可下标/调用数组方法；错误文案对齐解释器；**内置函数值**：`let f = print` / 作为参数、返回值、数组或字典元素、数组高阶方法回调、间接调用；`type` 为 `BUILTIN`、`str`/打印为 `builtin function`；同一内置名在运行时为单例闭包（`print == print` 为真、不同内置名不等）；通过函数值调用时参数个数/类型错误为运行时可捕获错误，文案对齐解释器（如 `len expects 1 argument, got 0`、`push expects 2 arguments, got 1`） |
| 运行时 | 动态类型、字符串 UTF-8 `len`/索引、数组 Inspect/值语义、除零等运行时错误（`ERROR: msg (line N)` + exit 1） |

### 首版暂不支持（编译期报错并带行号）

`super` 属性赋值、
其他内置模块（`server`/`requests`/`process`/`ffi`；
当前内置 `math`/`json`/`fs`/`os`/`crypto`/`stream`/`test`/`ui` 可用，本地模块文件与 `~/.chronos/packages` 第三方包（`chm.json`/`manifest.json`）已支持）、
`start()`/`close()` 并发、同名带参数类型标注顶层函数重载（第 62 轮起单个带类型函数名赋值已支持；无类型顶层函数名赋值见第 56 轮；显式 `let` 同名遮蔽仍允许；隐式赋值给 `start`/`close`/`startTime`/`inputs` 与 `map`/`filter`/`forEach`/`reduce`/`find`/`sort` 自第 59 轮起支持；第 57/58/62 轮起所有顶层函数（无类型与带参数类型标注）声明前调用/引用与闭包提前调用运行期 `identifier not found`）、
前缀或表达式位置的 `++`/`--`（`++x`、`let y = x++`、`f(x++)`）等。**不支持的构造不会被静默降级。**

### 已知限制（首版）

- 所有顶层函数声明前调用/引用/闭包提前调用均运行期 `identifier not found`（可 catch，第 58 轮起无类型与带参数类型标注均覆盖）：无类型走全局活绑定 cell（第 57 轮），带参数类型标注走独立声明门控 cell（`$fn_gate_<name>`，第 58 轮；门控检查先于实参求值、不进入用户作用域与快照，声明点置 true）；带参数类型标注的顶层函数（第 62 轮）也有普通绑定 cell，声明仅未定义时写入、赋值只改普通绑定；顶层调用按实参类型查重载表后回退普通绑定（回退时实参第二次求值），函数/闭包/for/catch 子环境只看普通绑定；同名重载仍编译期拒绝
- 函数/闭包/未绑定类方法调用统一在运行期做严格 arity、参数转换/检查与返回转换/检查（顶层直调可被 try/catch 捕获错误）；
  绑定方法/构造 `init`/字段方法按解释器 Method/instantiate 语义只转换参数、缺省 nil、忽略多余实参，不做参数错误检查与返回类型/void 检查；
  内置函数直接调用参数个数仍在编译期检查（`assert`/`assertEq`/`assertThrows` 例外：参数个数错误抛出运行时可捕获错误，对齐解释器）；
  通过内置函数值（如 `let f = len; f()`）调用时参数个数/类型错误均为运行时可捕获错误，文案对齐解释器；
解释器全局内置函数表现已全部覆盖（含 `range` 函数形式；内置函数值/`BuiltinRef` 可用）；
`for i in range(...)` 直接调用仍走 ForRange 快路径；同名用户变量/函数遮蔽 `range` 时回退为通用可迭代循环（ForEach 支持 RANGE）；
对不支持下标的类型报错文案已统一为 `index operator not supported: T`；
`keys`/`values` 顺序跟随哈希实现（C 后端为插入顺序，解释器 Go map 不确定），依赖顺序的脚本应先 `sort`
- `now()`/`elapsed()` 三端均为亚秒精度：Windows 用 `GetSystemTimeAsFileTime`（100ns 刻度）换算 Unix 秒，Linux/macOS 用 `clock_gettime`；`sleep` 在 Windows 上用 `Sleep` 挂起整毫秒并用 QPC 忙等不足 1ms 的余数（POSIX 用 `nanosleep`；C 后端单线程；系统计时器粒度可能使 `Sleep` 略微超时）；
  `random` 由 C `rand()` + 时间种子生成，序列与解释器 Go `math/rand` 不同（只保证类型/范围与错误语义）
- 运行时错误无调用栈（只有 `ERROR: msg (line N)`）；语句级行号按语句近似
- 字符串 `upper`/`lower` 目前只映射 ASCII 大小写（`é` 等非 ASCII 字母暂不转换；解释器用 Go strings.ToUpper/ToLower）；
  `trim` 已按 Unicode White_Space 对齐；其余字符串方法按 UTF-8 rune 处理。字典/切片赋值/数组高阶方法后续补齐
- 内存使用 `malloc` 且不释放（短程序/原型阶段）；GC/所有权模型后续实现
- 闭包与局部命名函数只能捕获其声明之前已经声明的外层局部 `let`/`const` 变量；语句位置局部命名函数已在第 61 轮支持同环境前向引用与互递归
  （作用域入口预声明未定义 cell，先创建的闭包捕获该 cell，声明执行前读取/调用报可捕获 `identifier not found`；含嵌套 if/while/try/match/transaction、函数体与 else、模块顶层；表达式位置命名函数与 `let`/`const` 不预声明）。顶层全局变量不受此限制，顶层函数体在全部全局变量解析后 lowering；语句位置局部命名函数在同一作用域重复声明
  复用当前绑定并清空历史（第 43 轮对齐解释器）；表达式位置命名函数允许重定义并复用当前绑定（对齐 `Environment.Define`，
  覆盖时清除运行时类型约束），类型标注命名函数表达式仅按普通函数绑定（不支持多个同名重载）；`export` 不会产生任何跨文件可见性，
  `export {names}` 不校验名字是否存在
- 隐式变量（第 46 轮）依赖 lowerer 预扫描：读取/复合赋值在首次赋值前运行时 `identifier not found`，完全未声明的标识符读取与调用也
  改为运行时错误（按语句级行号）；`thisMemberHint` 已于第 50 轮对齐（含方法内闭包/嵌套函数、动态新增字段、同名隐式局部；按实例实际层的自身字段/方法判定）；闭包内给未声明名字赋值时，如果外层同名 `let`/`const` 变量在闭包之后才声明，
  CBE 会静态按闭包本地隐式变量处理（解释器运行期会更新外层变量），这是 `let`/`const` 声明的前向可见性限制（语句位置局部命名函数已支持前向引用）；隐式变量可被 mark 快照的 defined 过滤
  排除（尚未赋值时），restore/transaction 不覆盖进入时未定义的隐式变量（新赋值保留，与解释器一致）
- 变量按解释器环境分组为 cell：主环境、每次函数/闭包调用、每个 `for` 迭代独立；`while`/`if` 共享所在环境。
  顶层 `for` 循环体里的 `let` 是循环环境局部变量（不再是全局变量），闭包按每轮独立 cell 捕获
- 异常输出没有解释器的调用栈帧：未捕获的运行时错误只输出 `ERROR: msg (line N)`，显式 `throw` 按解释器
  `newError` 语义不带行号（函数调用栈 `at f() line N` 尚未实现）
- test 模块仅对齐独立运行语义：`chpp cbe` 产物不接入 `chpp test` 的用例收集/报告；`test.run` 只校验参数并跳过，
  `assert` 失败直接抛运行时错误（不会记录失败用例后继续）
- transaction 快照按静态可见的当前环境变量生成：C 后端把 `if`/`while` 分支内声明的变量也视为函数/主环境的 cell，
  因此若变量只在未执行的分支中声明、随后在 transaction 内被赋值并出错，C 后端会把它恢复为 nil，
  而解释器此时环境里尚无该变量、回滚不会移除它（该分支执行过时两者一致）；未执行分支中的声明本身也是 C 后端静态作用域的既有差异
- match 分支使用外层环境（与解释器一致不新建 env）：分支内声明的变量会被后续分支/匹配之后的静态解析看到，
  同一作用域重复声明仍按 C 后端现有规则编译期拒绝（解释器会在运行期覆盖）；语句位置 match 分支内直接
  `return`/`break`/`continue` 生成真实 C 控制流（第 49 轮支持，`MatchStmt` 内联 if/else 链）；表达式位置 match 分支内
  直接逃逸产出 `RETURN_VALUE`/`BREAK`/`CONTINUE` 值对象并跳到 match 结果标签（第 54 轮支持，GNU 语句表达式内
  唯一标签 + `goto`；分支内 try/finally/transaction 以 flow 4/5/6 穿透 finally 后落到 match 标签）；函数隐式返回
  边界 `rt_unwrap_return_value` 解一层 ReturnValue，显式 return 不解包（对齐解释器/AOT）；`break`/`continue`
  目标为分支外循环或无循环时产出值对象，分支内循环自己的 `break`/`continue` 仍为真实控制流；嵌套函数体在
  `emitFunction`/`emitClosure` 重置 matchStack；match 的条件按源码顺序只在前面未匹配时才求值，value 只求值一次
- 模块支持内置 `math`/`json`、本地模块文件与 `~/.chronos/packages` 第三方包：相对路径基于导入文件所在目录解析，绝对路径/省略扩展名/`index` 文件
  按解释器规则处理；本地文件与内置 math 同名时本地优先。每次 `import` 执行创建独立模块实例（独立 env/闭包/状态），
  编译期只缓存模块入口；嵌套导入也各自独立。模块根环境的绑定用活 cell 导出，函数修改模块变量后成员读取同步；
  `export` 关键字不影响导出集合（根环境全部绑定可访问）；模块对象名称是 `filepath.Base(import 写法)`；
  循环 import 在编译期检测并报 `circular import detected`（解释器是运行期检测，因此不可达分支中的环也会被拒绝）；
  模块顶层函数按语句顺序 lower 为局部闭包，自递归/闭包捕获可用；第 61 轮起模块顶层同环境局部命名函数前向引用与互递归支持
  （作用域入口预声明未定义 cell，声明前读取/调用报可捕获 `identifier not found`）；模块顶层 `let`/`const` 变量在闭包之后声明的前向可见性仍按静态解析限制；
  模块顶层 `return` 编译期拒绝；其余内置模块暂不支持；
  命名导入 `import { ... } from "..."` 按解释器现有语义忽略名字列表；`math.random`/`randInt` 使用 C `rand()`
  实现（按时间种子），与 Go `math/rand` 的具体随机序列不同，仅保证范围/类型；`math.randInt` 的极端跨度分布
  与 Go `Int63n` 并非逐位一致
- `ui` 模块（第 53 轮）：元素树/回调 ID/HTML 渲染与解释器/AOT 对齐；已知边界：仅在 CBE 运行时进程内保留全局 UI 状态（CLI 单脚本进程从空状态开始，`ui.reset()` 清空 root 与 Seq；同进程重复测试需显式 reset，解释器端测试对比辅助已调用 `ResetUI()` 避免上一个用例的状态泄漏）；`update`/`set` 仅修改文本与 dirty 标记，CLI 产物没有宿主 UI 桥/局部更新通道（与解释器 CLI/AOT 一致）；回调只登记 ID、不执行函数；UI 元素不可作哈希键；HTML 转义仅 `& < > "`（与解释器一致）；`row`/`card` 返回 nil、不注册元素 ID；`select/list` 的子元素不注册 ID；CBE UI 元素无属性访问（与解释器一致，只有方法调用）
- json 语义对齐 Go `encoding/json` 的主要路径：数字按 float64 解析（大整数/超过 2^53 的整数按浮点精度舍入，整数值转
  INTEGER）、`stringify`/`pretty` 键按字节序排序（依赖 `Key.Inspect()` 字符串，整数键 1 与字符串键 "1" 会合并）、
  非 JSON 值（函数/类/实例/模块等）序列化为 null、浮点按 Go JSON 的 `f`/`e` 阈值与最短表示、字符串转义与代理对；
  已知差异：极端深层嵌套受 C 递归栈限制；非法 UTF-8 的替换细节与部分畸形 JSON 的报错文本可能不同（有效 JSON 与常见
  非法样例已覆盖）；解析对象保留插入顺序（解释器输出对象本身顺序本就不确定），`stringify` 输出不受影响
- fs 模块的读写/列表/目录创建/删除/重命名/路径函数主要语义与解释器对齐（已覆盖常规文件、嵌套目录、递归删除、
  缺失路径、UTF-8 内容、参数错误、Windows/POSIX 路径函数）；已知边界：文件系统错误在 `fs.X 失败: op path:` 后的
  具体 OS 文本可能不同；Windows 使用窄字符 C API，非 ASCII 路径受系统代码页限制（Unix UTF-8 路径正常）；
  符号链接/权限错误/rename 覆盖已存在目标等边界未完全对齐；`fs.abs` 依赖当前工作目录与平台路径规范化
- os 模块：上面的文件/路径语义同样适用于 readFile/writeFile/appendFile/readBinary/writeBinary/remove/mkdir/
  listDir/join/abs/basename/dirname，另有 getenv/setenv/cwd/chdir（只影响当前进程）；参数通过 `Inspect()` 转字符串
  （数字/布尔等可作路径或内容），writeFile/appendFile 返回 nil，writeBinary 返回字节数且字节值按低 8 位回绕；
已知限制：`os.run`/`os.exec` 已实现（第 60 轮），但非 ENOENT 的启动失败（如权限不足、参数过长等）错误文本与 Go 的 `fork/exec ...` 可能不同；Windows 命令与参数走窄字符 `_spawnvp`，非 ASCII 受系统代码页限制；同步阻塞执行，无超时/取消；
  OS 错误具体文案、Windows 非 ASCII 路径、符号链接/权限/rename 覆盖已有目标等边界同 fs 限制
- crypto 模块为纯 C 标准算法：MD5/SHA-1/SHA-256/SHA-512 在空串、单块、多块、55/56/63/64/111/112/127/128/129 等
  边界与 UTF-8 字符串、HMAC 空密钥/长密钥（>64）均与 Go 结果一致；base64/hex 与 Go 标准库常见有效/错误输入一致
  （base64 错误位置覆盖截断、非法字符、错误 padding）；已知差异：randomBytes 在 Windows 使用时间种子 rand()
  而非密码学安全随机源（POSIX 读 /dev/urandom），随机值本身不可比较；极端畸形 base64 的错误位置文本可能有细节差异
- stream 模块：`prints/cout <<` 链、`endl`/`flush`、`inputs >>` 显式类型（int/float/bool/string/any/array/dict）与
  未标注 let 的初值推断类型（int/float/string/bool；数组/哈希/函数/参数/未声明等错误）已与解释器逐行对齐；
  stdin 按行读取并去行尾 CR/LF，错误处理在读取/解析顺序上对齐（无类型/未声明/未导入不消费输入行，int/float 解析失败
  先消费行再报错）；运行时导入检测要求当前作用域可见名为 `stream` 的 MODULE（别名导入不算，与解释器 streamImported 一致）；
  已知限制：函数/模块内 `stream` 变量在流表达式之后才导入的极少数前向可见性依赖 CBE 静态解析；`const` 变量的
  `inputs >>` 只消费输入不更新（与解释器忽略 env.Set 错误一致）；读入为阻塞式 stdin，无输入时 EOF 得到空行；
  流表达式中的嵌套错误依赖运行时抛出/捕获
- `struct` 与 `class` 同等支持（第 44 轮）：字段由解析器按类型置零值，支持方法、泛型与同作用域重声明；类名在同一作用域重复声明会复用绑定并覆盖为新类（旧实例仍保留旧类）；
`this`/`super` 在方法外是运行期可捕获错误；类/接口也可出现在表达式位置（求值定义名字并返回对象）；`super` 属性赋值编译期拒绝；
  父类字段默认值不复制到子类实例；`super.property` 只读直接父类声明的默认属性；`C.member` 只查自身成员（与解释器一致）
- 接口目前仅在类声明时按名称校验（与解释器一致）：不检查方法参数个数/类型，不支持接口继承、运行时接口类型标注或鸭子类型；
  接口对象不可调用、不可访问属性；重复声明接口复用绑定并覆盖（第 43 轮）
- 运算符重载仅支持左操作数为实例、方法名 `operator+ - * / % < <= > >=` 的路径；不支持一元运算符重载、`operator==`/`operator!=`、`operator**`（解析器不支持）；运算符方法不做参数个数/类型检查与返回类型检查（对齐解释器），
  方法多于一个参数时只用右操作数填首参（其余 nil），参数类型标注不强制转换；仅查类继承链，不查实例字段上的函数
- 类型标注限制：`big int`/`big big int`/`long`/`long long`/`big float`/`long double` 与指针类型标注编译期明确拒绝；
  变量类型标注支持带初值的 `let int/float/bool/string/any/array/dict` 与无初始值的 `make`（`make int/float/string/bool/array/dict` 取对应零值，`make any x` / 无类型 `make x` 为 nil；`big`/指针等类型标注仍拒绝）；
  不带标注的 let 用字面量初值静态推断流输入类型，其它初值使用运行时推断；标量初值的无标注 let 同时按运行时值推断类型约束
  （int/float/string/bool，对应解释器 `inferVarType`）；`=` / 复合赋值对类型化变量执行与解释器一致的
  `coerceToType` + `checkVarType`（运行时 cell 记录类型约束，错误可捕获且不改原值）；`inputs >>` 直接写入已解析值；
  泛型函数仅忽略类型参数（不等同于泛型特化）；泛型类由 `new` 特化，
  不支持泛型接口/泛型方法独立类型参数/类型别名；字段类型约束只按自身 `init` 参数名启发式推断（与解释器一致）
- 字典遍历顺序：解释器的 Go map 顺序本身不确定；C 后端按插入顺序遍历/打印。依赖顺序的脚本两边都不可移植
  （`==` 对字典/数组按对象身份比较，与解释器 objectsEqual 一致）
- 变量历史与 traveller（第 37 轮）：历史保存在 `RtCell` 上（每 cell 首次赋值时按需分配，最多 100 条）；普通变量仅暴露 `x.rollback()`，traveller 变量额外暴露 `current/value/history/changes/step` 属性与 `history()/at()/changes()/step()/reset()` 方法；traveller 字典的 `d.a = v` 属性赋值与解释器一样报 `cannot access property of HASH`（不支持在 traveller 字典上直接改字段）；`if`/`while`/`for`/`catch`/函数调用环境的声明清空历史，`transaction` 回滚恢复旧值时不改动历史栈；`start()` 任务仍未接入 C 后端
- 值快照（第 38 轮）：`withSnapshot` 的 targets 数组、目标列表和快照在进入回调前全部取好，回调返回值原样返回；回调抛错时恢复后按原错误消息/行号重抛；回调实参表达式求值阶段的错误按解释器顺序不执行恢复；数组快照仅记长度（恢复只截断，不恢复元素值、不重新增长被删除的元素），字典快照复制全部键值对并在恢复时替换；`Timeline` 为运行时新标签 `RT_TIMELINE`（`TIMELINE`/`<timeline>`/身份相等），维护提交快照栈，`undo()` 恢复并返回 target；`Timeline` 目标是构造时的同一对象引用，之后不能改变其数组/字典类型；`withSnapshot`/`Timeline` 的命名调用按解释器在变量/函数/内置查找之前拦截（与 `mark` 等特殊形式一致）
- 环境时间点（第 39 轮）：`mark([name])`/`restore(mark)`/`diff(mark)` 按解释器在变量/函数/内置查找前特殊拦截，运行时新标签 `RT_MARK`（`MARK`/`<mark NAME>`/身份相等）；快照由 lowerer 收集当前运行时环境非 const 变量（`Var` ID/名称/cell 值与顶层函数名），并排除正在 lower 初始化器的 `let`/`const` 目标（解释器 RHS 求值先于 env.Set；`let m = mark()` 快照不含 m，后续 `diff` 把 m 作为新变量列出，恢复计数也不含 m）；`restore` 只写回匹配 Var ID 的 cell（`rt_cell_restore` 不动历史）并加顶层函数绑定数量，`diff` 按 Type + `rt_repr_string` 文本比较旧值与当前值并追加 mark 后新增变量/函数；`rt_mark_new` 只在首个实参求值后捕获值，参数错误在求值实参前由 C 语句表达式直接 `rt_errorf`；AOT 同步修正三者实参求值顺序（`TestAOTParityMarkRestoreDiffCBEExample`）；限制见本文件「已知限制」环境时间点行
- `const` 只读（第 40 轮）：`RtCell` 增加 `is_const`/`const_name`；`LetStmt` 声明常量后调用 `rt_cell_mark_const(cell, name)`；`rt_cell_assign` 在任何类型转换/类型检查与写入历史之前检查并抛 `cannot reassign to constant: <name>`（可被 `try/catch` 捕获，未捕获输出行号 ERROR）；顶层/局部/函数/闭包内 const、复合赋值与跨作用域赋值均走同一运行时检查；lowerer 不再在编译期拒绝 const 重赋值；`import` 覆盖已有 const 绑定生成 `rt_cell_redefine`（直接写值、清 vtype，不改 `is_const`，对齐 import 直接写 store 且后续仍只读）；修掉了导致 `examples/aot_time_travel_demo.chpp` 无法被 CBE 编译的编译期拒绝，三端可完整运行该综合示例
- 时间内置 Windows 精度（第 41 轮）：`rt_now_seconds` 在 Windows 改用 `GetSystemTimeAsFileTime` 读取 100ns 文件时间并减 Unix 纪元偏移 11644473600 秒，`now()`/`elapsed()` 具备亚秒分辨率；`rt_bsleep` 在 Windows 用 `Sleep(整毫秒)` 真实挂起，剩余不足 1ms 用 `QueryPerformanceCounter/Frequency` 忙等，去掉原先 `clock()` 全程忙等与 `time(NULL)` 整秒 `now()`；为避免 `<windows.h>` 的 RESOURCE `RT_*` 宏与 `RtTag` 枚举名冲突，运行时仅自声明最小的 Win32 原型（`RT_WINAPI` 在 x86 为 `__stdcall`，x64 为空）；POSIX 路径保持 `clock_gettime`/`nanosleep`
- traveller 特殊方法实参求值顺序三端对齐（第 42 轮，AOT 修复）：AOT 对 traveller 标识符的 `rollback/history/at/changes/step/reset` 与普通变量 `x.rollback` 先生成参数个数检查而不求值实参——`rollback` 有参传占位 nil 触发 `rollback takes no arguments`、`at` 参数个数≠1 传两个占位 nil 触发 `at() 需要一个索引`、`history/changes/step/reset` 直接忽略实参、`at` 仅恰好 1 个参数时求值该实参；新增 `TestAOTParityTravellerArgOrderCBEExample`（`examples/cbe/traveller_arg_order.chpp` 补普通变量 `x.rollback(note())` 与 traveller `changes/reset` 额外实参），三端输出逐字节一致
- 同一作用域重复声明（第 43 轮）：类、接口、局部命名函数、`let`/`const`/`make` 在同一词法作用域重声明时复用同一 `Var` cell（不再编译期拒绝）；`LetStmt` 新增声明点元数据 `DeclConst/DeclTraveller/DeclInputType/DeclInferInput`，C 代码生成读取声明点而不是共享 `Var` 的最新标志，避免早期声明被后续重声明改写语义；`StreamInputExpr` 在 lowering 时捕获 `ConstVar`；局部命名函数重声明走 `rt_cell_redefine`（覆盖值、清类型约束与历史），类/接口/let 重声明走 `rt_cell_set`/`declare`（清历史）；`const` 标记粘性保留（`const c=1; let c=2; c=3` 仍报只读）；旧闭包/旧实例保留原语义（旧函数值 g 仍返回旧结果，旧实例 c1 仍按旧类字段 Inspect、新实例使用新类），对齐解释器/AOT
- 下标/字段赋值与复合赋值的操作数求值顺序维持既有实现（本轮未改）；本轮只对齐切片赋值语义与赋值目标错误文案
- `struct`（第 44 轮）：移除 CBE lowerer 的 struct 拒绝；解析器已把 C 风格 struct 字段按类型生成零值属性（int/int 默认 0、string `""`、bool `false`、float `0.0`，其他类型退回整数 0），方法进入 `Methods`，泛型类型参数进入 `TypeParams`；CBE 复用 class lowering/codegen 支持 `new`/调用构造、`type`/`str`、方法、泛型特化与同作用域重声明。示例 `examples/cbe/struct.chpp`（字段零值、修改字段、方法 `len2`、调用构造、`Pair<T, U>` 多类型参数、结构体重声明）三端逐字节一致；第 45 轮更正：先前记录的 `Pair<T, U>` 只登记首个类型参数是探针误写为 `struct Pair<T>`（只声明一个类型参数）所致，解析器多类型参数正常
- 表达式位置 class/interface（第 45 轮）：CBE lowerExpr 接受 `*ast.ClassLiteral`/`*ast.InterfaceLiteral`，复用 lowerClassDecl/lowerInterfaceDecl 生成 `Assign{Define:true}`（`rt_cell_redefine`：覆盖绑定、清类型约束与历史、保留 const 粘性；求值结果为类/接口对象，属性/接口先于新名字绑定求值）；AOT 修复 `scanNamedFuncLits` 未识别表达式位置 ClassLiteral/InterfaceLiteral 的问题（在 let 值/return/实参等位置登记名字，并扫描 super 与属性表达式），`emitClassLiteral`/`emitInterfaceLiteral` 原已支持表达式路径；示例 `examples/cbe/expr_class.chpp`（函数内 `let cls = class Inner`、返回值；接口表达式与 `implements`；别名 `class Base` 覆盖旧绑定并保留旧类引用）三端逐字节一致
- 隐式创建变量（第 46 轮）：`Var.Implicit` + `RtCell.defined`（`rt_cell_new_undefined`/`rt_cell_get_checked`/`rt_cell_is_defined`）；lowerer 在顶层、函数/闭包体与同环境块入口预扫描赋值目标（跳过函数/类/方法体与 for 循环体等独立环境；内置/特殊全局名与顶层函数名不预声明并编译期拒绝），RHS 先降低再登记变量；codegen 对隐式变量使用未定义 cell 初始化、读取/复合赋值/流变量/特殊 cell 属性方法前做 defined 检查；首次 `rt_cell_assign` 不压历史，后续赋值压历史；`rt_cell_set/declare/declare_infer/redefine` 置 defined；mark 快照按 `rt_cell_is_defined` 过滤尚未赋值的隐式变量（restore 计数与 diff 对齐），transaction 记录入口 defined 状态（入口未定义的隐式变量回滚时不覆盖，保留事务内首次赋值，与解释器一致）；完全未声明标识符/调用分别生成 `UnknownIdent` 与动态调用未知 callee，运行时 `identifier not found`（可 catch，AOT 隐式变量综合示例在 CBE 下输出一致）
- 复合赋值 `%=`（第 47 轮，三端补齐）：词法 `%=` 作为独立 `token.MOD_ASSIGN`（与 `%` 区分），解析器赋予 ASSIGN 优先级/注册 `parseAssignExpression`；解释器 `compoundOperator` 映射 `%`；AOT `aotCompoundHelper` 映射 `aotMod`；CBE lowerer 原有 `"%=" -> "%"` 路径启用；变量/数组下标/哈希下标/实例字段均支持，RHS 先求值再读旧值，整数/float 取模、负整数、除零错误与 `%=` 后的赋值结果对齐解释器/AOT；新增 `TestCBackendCompoundModExample`、`TestAOTParityCompoundMod`、`lexer` 的 `TestLexerModuloAssign`、`parser` 的 `TestParseModuloAssign`、解释器 `TestCompoundModuloAssignment`/`TestCompoundModuloAssignmentByZero`
- 语句级自增/自减糖 `x++` / `x--`（第 48 轮，三端共享解析器）：`parseExpressionStatement` 在语句表达式后识别 `++`/`--`，目标限于变量、数组下标或属性（排除 `super` 属性）；合成 `AssignExpression`（`+= 1` / `-= 1`，Token 行号取运算符行），复用解释器/AOT/CBE 既有复合赋值路径，无任何后端特判；非法目标（字面量、调用、嵌套表达式、前缀 `++x`、表达式位置 `let y = x++`/`print(x++)`）解析期带行号报错；覆盖变量/数组下标/字典下标/实例字段/方法 `this.n++`、循环、float 与字符串 `+=` 语义；新增 `examples/incdec_demo.chpp`、`TestCBackendIncDecExample`、`TestAOTParityIncDec`、`parser` 的 `TestParseIncDecStatementSugar`/`TestParseIncDecRejectsInvalidForms`、解释器 `TestIncDecStatementSugar`/`TestIncDecSugarPropagatesTargetError`
- 语句位置 match 分支逃逸控制流（第 49 轮，CBE 对齐 AOT/解释器）：IR 新增 `Stmt` 节点 `MatchStmt`（Value/Cases/Default/LineNo），lowerer 在 `ExpressionStatement` 中区分 `match` 语句与 `lowerExpr` 的表达式路径；`lowerMatchParts` 统一先降低 value 与全部 conditions 再降低分支体（变量可见性保持），`lowerMatchStmt` 不设置 `matchDepth`/`matchLoopBases`，因此分支内 `return`/`break`/`continue` 按普通语句规则通过（`return` 需在函数内，`break`/`continue` 需在循环内），分支内嵌套的表达式 match 仍在 `lowerMatch` 中拒绝逃逸；C 后端 `emitMatchStmt` 以内联 if/else-if 链生成（value 只求值一次，先 `_res = nil`，各分支体开始清 `_res`，无匹配保持 nil），与既有 try/finally flow、循环 `break`/`continue`、函数 `return` 共用控制流实现；不支持的表达式位置 match 逃逸仍编译期报错；`ir/captures.go` 的 `walkStmtRefs` 增加 `MatchStmt` 捕获遍历；新增 `examples/match_stmt_escape_demo.chpp`、`TestCBackendMatchStmtEscapeExample`、`TestAOTParityMatchStmtEscape`、ir 的 `TestLowerMatchStatementEscapes`
- 类方法漏写 `this.` 的提示（第 50 轮，三端对齐解释器 `thisMemberHint`）：IR `UnknownIdent` 增加 `ThisVar *Var`（可为 nil），lowerer 在未知标识符读取与未知函数调用两处都带上当前 `l.thisVar`；`ir/captures.go` 的 `walkExprRefs` 对 `UnknownIdent` 采集 `ThisVar`，使方法内匿名/命名闭包也捕获 `this` cell；CBE 代码生成改用 `rt_this_unknown_hint(rt_cell_get(thisVar), name)`，C 运行时按 `RT_INSTANCE` 的实际 `inst->cls` 检查实例字段（`rt_field_find`）与类自身方法表，命中字段/方法分别给出 `identifier not found: X（类 C 的字段，这里要写 this.X）` / `…的方法，这里要写 this.X()）` 错误（可被 try/catch），非实例或无 `this` 仍报通用错误；AOT 运行时新增 `aotUnknownIdent(env, name)`（沿 env 链找最近 `this` 绑定，按 `*aotInstance` 的 `fields` 与 `class.methods` 给相同提示），`aotEnvReadDual`/`aotEnvOverCall` 失败路径改走它，并在方法代码生成中把 `this`/`super` 绑定写入方法 env；非成员/父类未复制字段/父类方法按实例实际类保持通用错误（与解释器一致）；新增 `examples/cbe/this_hint.chpp`、`TestCBackendThisMemberHintExample`、`TestAOTParityThisMemberHint`、`TestLowerUnknownIdentThisHint`
- 未知/未解析函数调用实参求值顺序三端对齐（第 51 轮，AOT 补齐）：解释器/CBE 已先报 callee 错误（未知函数名 `identifier not found`、类方法漏写 `this.` 的成员提示）再求值实参；AOT 运行时新增 `aotEnvOverCallChecked(env, name, argsFn)`（先检查当前 env 的重载表/普通绑定，失败先 `aotUnknownIdent`）与 `aotEnvCallDualChecked(env, name, argsFn)`（先沿 `env.parent` 检查普通绑定），`aot.go` 的未知调用回退、`localDefFlags` 回退、顶层绑定/隐式变量函数调用带参路径改用 checked 版本；普通非函数变量调用仍按解释器先求值实参再报 `not a function: T`
- 普通内置函数名的隐式遮蔽（第 52 轮，三端对齐）：`implicitShadowReserved` 只保留求值器特殊全局名（`map/filter/forEach/reduce/find/sort`、`mark/restore/diff/withSnapshot/Timeline`、`start/close/startTime`、`prints/inputs`）；普通 `cBuiltins` 名（`len`/`abs`/`min`/`max`/`str`/`print` 等）允许被未声明直接赋值隐式遮蔽，lowerer 预声明未定义隐式 cell，标识符读取与调用改用新 IR 节点 `ShadowedIdent{Name, Var}`（`walkExprRefs` 采集其 `Var` 使闭包捕获同一 cell）；CBE 代码生成 `rt_cell_get_or_builtin(cell, name)`：cell 未定义则 `rt_builtin_value(name)` 回退内置函数值，已定义则取 cell 值；调用走动态 callee（先取 callee 再求值实参），无参/带参均保持解释器顺序；AOT 对顶层/隐式局部绑定名为普通内置时，读取走 `aotEnvReadOr(owner, name, aotBuiltinValue(name))`，带参调用走 `aotCall(aotEnvReadOr(...), args...)`，并在 `aotBuiltinValues` 补上 `assert/assertEq/assertThrows` 函数值；求值器特殊全局名的隐式赋值与顶层函数名赋值仍编译期带行号拒绝；新增 `examples/cbe/implicit_builtin_shadow.chpp`、`TestCBackendImplicitBuiltinShadowExample`、`TestAOTParityImplicitBuiltinShadow`、`ir` 的 `TestLowerImplicitBuiltinShadow`
- `ui` 模块（第 53 轮，CBE 补齐最后一个纯逻辑内置模块）：C 运行时新增 `RT_UI` 值标签与 `RtUi` 元素结构（tag/text/elem_id/cb_id/dirty/attrs/children）；`rt_typename` 返回 `UI_ELEMENT`、`rt_repr_string`/`rt_fprint_val` 输出 `<ui tag id=eN>`、`rt_values_equal` 按实例身份相等、`rt_hash_key_of` 仍拒绝作键；`rt_method` 对 `RT_UI` 分派 `update/set/id`（文案对齐）；`rt_builtin_module("ui")` 导出 `reset/title/text/button/input/checkbox/slider/select/list/progress/image/row/card/show/html`，由 `rt_ui_ctor` 按闭包 name 分派构造并维护全局 root/Seq；HTML 头尾（内联 CSS/JS）从解释器源码提取逐字节嵌入，`rt_ui_write_el` 实现所有标签/转义/默认 placeholder/回调属性；lowerer 的内置模块列表加入 `ui`（错误提示同步）；测试辅助 `aotCompareScript`/`cbeCompareScript`/`cbeCompareScriptInput` 在跑解释器前调用 `interpreter.ResetUI()`，修复既有 `TestAOTParityUIModule -count=3` 失败（根因是解释器进程内 UI 状态跨测试残留，不是属性 map 顺序）；新增 `TestCBackendUIModuleExample` 用既有 `examples/aot_ui_demo.chpp` 锁定 CBE 输出逐字节一致，`TestAOTParityUIModule -count=3` 现稳定通过
- 表达式位置 match 分支逃逸（第 54 轮，三端对齐解释器/AOT）：C 运行时新增 `RT_RETURN_VALUE`/`RT_BREAK`/`RT_CONTINUE` 值标签与 `RtReturnValue` 负载；`rt_return_value`/`rt_break_value`/`rt_continue_value` 构造（Break/Continue 也各自分配指针以保持身份相等语义），`rt_unwrap_return_value` 在函数隐式返回边界解一层；`rt_typename` 返回 `RETURN_VALUE`/`BREAK`/`CONTINUE`，`rt_repr_string`/`rt_fprint_val` 返回内部值/`break`/`continue`，`rt_values_equal` 按指针身份比较，hash key 仍拒绝；`cgen.matchStack` 记录每个表达式 match 的 label/result/loopBase/tryBase，`emitMatchEscape` 用 `rt_return_value(...)` 等包装值并 `goto` match 结果标签，分支内 try/transaction 以 flow 4/5/6 穿透 finally 后落到 match 标签，`emitFlowDisposition` 解析 4/5/6；`emitBreakStmt`/`emitContinueStmt` 仅在目标循环位于 match 内（`len(loopElse) > loopBase`）时走真实控制流，否则产出值对象；`matchExpr` 在每个分支生成唯一结果标签，分支结束仍 `mres = _res`，逃逸直接 `goto`；`emitFunctionBody` 的隐式返回改为 `rt_unwrap_return_value(_res/bodyRes)`，显式 return 保持原值；lowerer 移除表达式 match 的 return/break/continue 拒绝（保留模块顶层 return 拒绝；match 内顶层 return 与无循环 break/continue 允许产出值对象）；`ir/ir_test.go` 删除旧拒绝样例并新增 `TestLowerMatchExpressionEscapes`；`TestCBackendMatchExprEscapeExample` + `TestAOTParityMatchExprEscapesCBE` 使用新增 `examples/cbe/match_expr_escape.chpp`（原 AOT 示例顶层 `lam` 重名，CBE 不支持顶层函数重定义；新示例改名后三端逐字节一致）
- 求值器特殊全局名隐式赋值（第 55 轮）：`mark`/`restore`/`diff`/`withSnapshot`/`Timeline` 与 `prints` 可被未声明直接赋值预声明为隐式 cell，赋值前读取/复合赋值报可 catch 的 `identifier not found`，首次赋值后读取取同名变量；`mark`/`restore`/`diff`/`withSnapshot`/`Timeline` 的命名调用始终按解释器特殊形式拦截（变量绑定后也不调用变量），`withSnapshot`/`Timeline` 的参数求值顺序与无参/多参由 AOT/CBE 特殊拦截统一；AOT 修正了这两个名字在变量绑定后调用报 `not a function` 的差异；`prints` 在独立 CLI 中无任务输出缓冲，调用遵循普通变量/函数（赋值后可调用函数值）；`start`/`close`/`startTime`/`inputs` 与全局数组高阶函数名 `map`/`filter`/`forEach`/`reduce`/`find`/`sort` 的隐式赋值仍编译期拒绝，给顶层函数名赋值仍拒绝
- 顶层函数名赋值（第 56 轮，三端对齐无类型函数）：无类型顶层函数名在会被赋值时建立全局活绑定（`lowerer.fnVars`，`Var.Global/Implicit`；`collectAssignTargets` 沿 AST 保守扫描顶层/函数体/闭包/类体里的标识符赋值目标）；声明语句在源码位置生成 `Assign{Define:true, FuncRef}`→`rt_cell_redefine`（写入闭包、置 defined、清历史与类型约束，对齐解释器 `env.Define`）；赋值前读取或调用未首次赋值/声明时按 `rt_cell_get_checked`/动态调用报可 catch 的 `identifier not found`，首次赋值后读写当前绑定；`f = 5` 在声明前、声明后覆盖为闭包/非函数、嵌套函数内更新全局、递归经可变绑定、`mark/restore` 计数（`currentEnvFuncs` 排除已有 cell 的函数名避免双计）、`let` 复用后继续赋值均对齐解释器/AOT；只处理无类型函数，带参数类型标注的顶层函数（解释器有 overloads 表，赋值只改普通绑定而调用仍走重载）仍保留 `assigning to a function: f (line N)` 编译期拒绝；未在任何位置被赋值的函数保持原静态直调与调用顺序检查
- 无类型顶层函数声明前调用三端对齐（第 57 轮）：上轮仅给会被赋值的无类型顶层函数建活绑定；本轮**所有无类型顶层函数名**统一在全局预声明为隐式活绑定（`fnVars`），声明语句在源码位置生成 `Assign{Define:true, FuncRef}` 写入；声明执行前直接调用/读取函数值、提前调用声明前创建的闭包均运行期报可 catch 的 `identifier not found: name`，声明执行后同一名字可用、可赋值、可经绑定递归，函数体内调用未来声明的顶层函数按调用时声明状态解析；不再有“未赋值函数静态直调”的分支，全部走动态绑定；顶层 transaction/快照也因此把已声明的无类型函数活绑定计入环境变量，回滚可恢复被暂时覆盖的函数名（`TestLowerTransactionStmt` 顶层快照改为 `[f g]`，探针三端一致）；带参数类型标注的顶层函数仍保持静态/重载路径（不建全局 cell），声明前的顶层调用/引用仍编译期带行号拒绝，赋值仍编译期拒绝；`collectAssignTargets` 不再需要；`ir.TestLowerFunctionAssignmentBinding` 更新为断言普通无类型顶层函数 g 也是全局活绑定、声明点 `Define`、调用动态 `Ident`，并新增带类型参数 h 保持无绑定/静态调用断言；新增 `examples/cbe/predecl_call.chpp`、`TestCBackendPredeclCallExample`、`TestAOTParityPredeclCallCBEExample`
- 带参数类型标注顶层函数声明前调用三端对齐（第 58 轮）：仍保留静态/重载调用路径与赋值编译期拒绝，但为每个带参数类型标注的顶层函数创建独立的全局隐式声明门控变量（`typedGates map[*Function]*Var`，名称 `$fn_gate_<name>`，不进入作用域/用户可见变量/快照）；声明语句在源码位置生成 `Assign{Define:true, BoolLit(true)}` 点亮门控；IR 的 `Call`/`FuncRef` 增加 `Gate *Var`，C 代码生成在求值实参之前（调用）或返回函数值之前先 `rt_cell_get_checked(gate, name)`，因此顶层声明前直接调用/值读取、提前调用声明前创建的闭包都运行期报可 catch 的 `identifier not found`（与解释器一致；AOT 对带副作用实参的提前调用仍会先求值实参，留作已知 AOT 差异）；声明后调用/函数值/别名/indirect 调用正常；`implements` 解析引用带类型函数也带门控；IR 测试随新增门控初始化语句更新（`TestLowerFunctionAssignmentBinding` 断言 h 的门控变量与带门控静态调用，`TestLowerTypedFunctionsAndMethods` 的 class 语句下标更新）；新增 `examples/cbe/typed_predecl_call.chpp`、`TestCBackendTypedPredeclCallExample`、`TestAOTParityTypedPredeclCallCBEExample`
- 求值器特殊全局名隐式赋值补齐与 HOF 回退（第 59 轮）：移除 `implicitShadowReserved`，`start`/`close`/`startTime`/`inputs` 与全局数组高阶函数名 `map`/`filter`/`forEach`/`reduce`/`find`/`sort` 可被未声明直接赋值预声明为隐式 cell（赋值前读取/复合赋值运行期 `identifier not found`，赋值后读取同名变量）；IR `Call` 新增 `HofVar *Var`，lowerer 对隐式变量遮蔽 HOF 名的调用生成带 `HofVar` 的动态调用；CBE `hofFallbackCallExpr` 先求值实参一次，再用 `rt_cell_is_defined` 分派：已定义则 `rt_call(rt_cell_get(cell), ...)`，未定义则调用 `rt_global_map/filter/foreach/reduce/find` 或 `rt_sort_builtin`（对齐解释器「绑定存在则调用绑定，不存在则 HOF 特殊形式」，赋值后非函数调用仍先求值实参再报 `not a function: T`）；AOT 在顶层/隐式局部与 `localDefFlags` 分支为 HOF 名生成 `aotEnvHas(owner,name)` 条件回退到 `aotBMap/aotBFilter/aotBForEach/aotBReduce/aotBFind/aotBSort`，修复显式 `let` 或隐式赋值同名遮蔽时声明/赋值前调用错误报 `identifier not found` 的差异；`start()`/`close()` 并发语义与带参数类型标注顶层函数名赋值仍不支持；新增 `examples/cbe/implicit_special_globals.chpp`、`examples/cbe/hof_let_shadow.chpp`、`TestCBackendImplicitSpecialGlobalsExample`、`TestCBackendHofLetShadowExample`、`TestAOTParityImplicitSpecialGlobalsCBEExample`、`TestAOTParityHofLetShadowCBEExample`、`ir` 的 `TestLowerImplicitSpecialGlobalsAndHofFallback`；旧拒绝测试改名 `TestCBackendRejectsTypedFunctionAssignment` 并仅保留带类型顶层函数赋值
- `os.run`/`os.exec` 进程执行（第 60 轮，CBE 补齐）：C 运行时 `rt_os_spawn_capture` 捕获子进程 stdout/stderr 与退出码——Windows 用 `_spawnvp(_P_WAIT, ...)`，临时 `tmpfile` 重定向 fd 1/2 并用 `SetHandleInformation` 标记可继承，子进程 stdin 指向 `NUL`；POSIX 用 `tmpfile` + `pipe(FD_CLOEXEC)` + `fork`/`execvp`/`waitpid`，子进程 `dup2` 重定向 stdout/stderr 且 stdin 指向 `/dev/null`，exec 失败经 pipe 回传 errno；`rt_os_run` 校验至少 1 参、全部参数按 Inspect 转字符串、返回 `{code, out, err}` 哈希；`rt_os_exec` 校验至少 1 参、Windows 用 `cmd.exe /c`、POSIX 用 `sh -c`，退出码 0 返回 stdout、非零返回 stderr（对齐解释器 `cmd.Output()`）；ENOENT 错误文案对齐 `os.run: exec: "name": executable file not found in %PATH%/$PATH`，缺参文案对齐；子进程继承环境变量；新增 `examples/cbe/os_run_exec.chpp`、`TestCBackendOsRunExecExample`、`TestAOTParityOsRunExecCBEExample`（三端逐字节一致）
- 带参数类型标注顶层函数名赋值（第 62 轮）：`typedGates` 之外为每个带类型顶层函数建立全局隐式活绑定（`fnVars`）；声明点先点亮门控，再 `Assign{DefineIfUndefined:true}` 写入 `FuncRef`（`rt_cell_define_if_undefined`，仅未定义时写入，不覆盖已有赋值/let）；IR `Assign` 增加 `DefineIfUndefined`；`Call` 增加 `OverloadVar *Var`；顶层环境调用带类型函数生成 `overloadCallExpr`（先判门控；门控已声明时先求值实参一次，运行时 `rt_overload_matches` 按精确签名/可隐式转换/any 分派，未匹配则解析普通绑定并第二次求值实参后调用；门控未声明时先解析普通绑定再求值实参一次）；子环境（函数/闭包/方法/for/catch）只走普通绑定动态调用；同名带类型顶层函数重载仍由 `collectFunc` 编译期拒绝；AOT 同步把重载回退改为 `aotEnvOverCallLazy`（顶层与嵌套局部重载调用），未匹配时第二次求值实参，并让回退查找沿 `env.parent` 链
- 前缀/表达式位置 `++`/`--`、带类型注解的变量/函数与隐式返回值在循环/复杂分支末尾的精确语义后续补齐
- Windows 优先使用系统 gcc/clang（含常见 MinGW 路径），回退内置 TinyCC 0.9.27（支持 GNU statement expressions）；
  Linux/macOS 使用系统 gcc/clang/tcc；MSVC 直接编译暂不支持。已知：内置 TinyCC 回退路径在
  `try` 内调用函数值触发运行时错误等场景可能不稳定，建议安装 GCC/Clang；编译器优先级与 `-O1` 选项见上文

## 验证

```bash
go build -o chpp.exe .
go vet ./...
go test ./...            # 含 ir 测试、C 后端端到端对比测试（无 C 编译器时跳过）
go test -run TestCBackend -v .
GOOS=js GOARCH=wasm go build -o /tmp/chronos.wasm .
```

测试示例：

- 第 46 轮隐式变量：`TestCBackendImplicitVarsExample`（`examples/cbe/implicit_vars.chpp` 解释器 vs CBE）、
  `TestCBackendAOTImplicitVarDemo`（既有 `examples/aot_implicit_var_demo.chpp` 在 CBE 下输出一致）、
  `TestAOTParityImplicitVarsCBEExample`（三端一致）、`TestCBackendRejectsFunctionOverload`（同名带类型顶层函数重载编译期拒绝）、`TestCBackendTypedFunctionAssignExample` / `TestAOTParityTypedFunctionAssignCBEExample`（`examples/cbe/typed_function_assign.chpp` 三端一致；特殊全局名隐式赋值第 59 轮已支持）、
  `ir/ir_test.go` 的 `TestLowerImplicitVariables`（全局/函数局部隐式 `Var.Implicit`）
- 第 47 轮 `%=`：`lexer/lexer_test.go` 的 `TestLexerModuloAssign`、`parser/parser_test.go` 的 `TestParseModuloAssign`、`interpreter/compound_mod_test.go` 的 `TestCompoundModuloAssignment`/`TestCompoundModuloAssignmentByZero`、`TestCBackendCompoundModExample`、`TestAOTParityCompoundMod`（`examples/compound_mod_demo.chpp` 三端一致）
- 第 48 轮 `x++`/`x--`：`parser/parser_test.go` 的 `TestParseIncDecStatementSugar`/`TestParseIncDecRejectsInvalidForms`、`interpreter/incdec_test.go` 的 `TestIncDecStatementSugar`/`TestIncDecSugarPropagatesTargetError`、`TestCBackendIncDecExample`、`TestAOTParityIncDec`（`examples/incdec_demo.chpp` 三端一致）
- 第 49 轮语句位置 match 逃逸：`TestCBackendMatchStmtEscapeExample`、`TestAOTParityMatchStmtEscape`（`examples/match_stmt_escape_demo.chpp` 三端一致）、`ir/ir_test.go` 的 `TestLowerMatchStatementEscapes`（`MatchStmt` + Return/Break/Continue 节点）；旧 `TestLowerRejectsUnsupportedWithLine` 的表达式位置 match 拒绝用例已由第 54 轮改为支持测试 `TestLowerMatchExpressionEscapes`
- 第 50 轮 thisMemberHint：`TestCBackendThisMemberHintExample`、`TestAOTParityThisMemberHint`（`examples/cbe/this_hint.chpp` 三端逐字节一致：A 实例字段/方法/闭包提示，B 继承实例通用错误，D 同名隐式局部，C 动态字段，方法外通用错误）、`ir/ir_test.go` 的 `TestLowerUnknownIdentThisHint`（`UnknownIdent.ThisVar`、闭包捕获传播、未知函数调用携带 this）
- 第 51 轮未知调用实参顺序：`TestAOTParityUnknownCallEvalOrder`、`TestCBackendUnknownCallEvalOrderExample`（`examples/aot_unknown_call_order_demo.chpp` 三端逐字节一致：字段/方法漏写 `this.` 调用带副作用实参先报提示不求值实参；未知函数 `missing(side())`/`x(side())`/`nothing()` 先报错；非函数变量 `num(side())` 先求值实参再报 `not a function: INTEGER`）
- 第 52 轮普通内置隐式遮蔽：`TestCBackendImplicitBuiltinShadowExample`、`TestAOTParityImplicitBuiltinShadow`（`examples/cbe/implicit_builtin_shadow.chpp` 三端逐字节一致：内置函数值读取、赋值前回退/赋值后变量、函数局部 `min`/`max`/`str` 遮蔽、闭包捕获、`len`/`abs` 非函数调用 `not a function: INTEGER`、函数内 `print` 遮蔽与保存内置值）、`TestLowerImplicitBuiltinShadow`（`ShadowedIdent` 与隐式 `Var`）；`TestCBackendRejectsTypedFunctionAssignment` 仅保留带类型顶层函数赋值拒绝；特殊全局名隐式赋值第 59 轮已支持
- 第 53 轮 ui 模块：`TestCBackendUIModuleExample`（`examples/aot_ui_demo.chpp` 解释器/CBE 逐字节一致，覆盖全部构造器、Seq 顺序、元素方法 `update/set/id`、type/Inspect、完整 HTML 渲染与错误文案）；`TestAOTParityUIModule -count=3` 在 helper `interpreter.ResetUI()` 下稳定通过
- 第 54 轮表达式 match 逃逸：`TestCBackendMatchExprEscapeExample`、`TestAOTParityMatchExprEscapesCBE`（`examples/cbe/match_expr_escape.chpp` 三端逐字节一致：let 中 ReturnValue、`return match` 返回 ReturnValue、语句 match 真返回、外层循环 break/continue 产出值对象、while 内 break、嵌套函数/参数类型标注/隐式返回解一层 ReturnValue）；`ir/ir_test.go` 的 `TestLowerMatchExpressionEscapes`（函数/循环/顶层表达式 match 的 Return/Break/Continue IR 节点）；额外探针 try/finally、transaction、嵌套 match 与分支内循环 break 的 CBE 输出与解释器一致
- 第 55 轮特殊全局名隐式赋值：`TestCBackendImplicitSpecialShadowExample`、`TestAOTParityImplicitSpecialShadowCBEExample`（`examples/cbe/implicit_special_shadow.chpp` 三端逐字节一致：`mark`/`restore`/`diff`/`withSnapshot`/`Timeline`/`prints` 赋值前读取报 `identifier not found`，赋值后读取同名变量，时间旅行 API 调用在变量绑定后仍返回 MARK/TIMELINE/快照结果，函数内 `bumpMark` 更新共享变量，`prints` 函数值调用）；`ir/ir_test.go` 的 `TestLowerImplicitSpecialShadow`（6 个隐式 `Var`、`mark`/`restore` 调用仍 lower 为 `MarkCreateExpr`/`RestoreExpr`、print 取出同名 `Ident`）
- 第 56 轮顶层函数名赋值：`TestCBackendFunctionAssignExample`、`TestAOTParityFunctionAssignCBEExample`（`examples/cbe/function_assign.chpp` 三端逐字节一致：声明前赋值/声明覆盖/函数值 Inspect、覆盖为闭包与非函数、赋值前读取/调用 `identifier not found`、嵌套函数更新全局绑定、经绑定递归、`mark/restore`、`let` 复用）；`ir/ir_test.go` 的 `TestLowerFunctionAssignmentBinding`（`Var.Global/Implicit`、声明点 `Define` 赋值 `FuncRef`、调用为动态 `Ident`、未赋值函数保持静态调用）；拒绝表改测带类型参数顶层函数赋值
- 第 57 轮顶层函数声明前调用：`TestCBackendPredeclCallExample`、`TestAOTParityPredeclCallCBEExample`（`examples/cbe/predecl_call.chpp` 三端逐字节一致：声明前调用/值读取/闭包提前调用 `identifier not found`，声明后 `answer()`/闭包可用，函数值/别名，`ping` 调用未来声明的 `pong`，无类型 `mutable` 赋值覆盖与 `not a function: INTEGER`，捕获旧函数值与重赋值后的新函数，带类型参数 `typed` 仍静态可用，`later` 声明后可用）；`ir/ir_test.go` 的 `TestLowerFunctionAssignmentBinding` 更新为所有无类型顶层函数为全局活绑定，并断言带类型参数顶层函数保持静态
- 第 59 轮特殊全局名隐式赋值与 HOF 回退：`TestCBackendImplicitSpecialGlobalsExample`、`TestCBackendHofLetShadowExample`、`TestAOTParityImplicitSpecialGlobalsCBEExample`、`TestAOTParityHofLetShadowCBEExample`（`examples/cbe/implicit_special_globals.chpp`、`examples/cbe/hof_let_shadow.chpp` 三端逐字节一致：赋值前读取 `identifier not found`，HOF 名赋值前回退、赋值后调用绑定，闭包共享 cell，显式/局部 let 声明前回退 HOF）；`ir` 的 `TestLowerImplicitSpecialGlobalsAndHofFallback`（隐式 `Var`、`Call.HofVar` 与无绑定的直接 HOF 调用）
- 第 58 轮带类型顶层函数声明前调用：`TestCBackendTypedPredeclCallExample`、`TestAOTParityTypedPredeclCallCBEExample`（`examples/cbe/typed_predecl_call.chpp` 三端逐字节一致：`tf(int)` 声明前调用/值读取/闭包提前调用 `identifier not found`，声明后 `tf(3)`/闭包/`type`/通过函数值间接调用/别名可用，类型错误文案，`half(float)` 声明前调用报错、声明后返回 2.5）；`ir` 的 `TestLowerFunctionAssignmentBinding` 断言 `$fn_gate_h` 全局隐式门控、声明点 BoolLit(true) 初始化、全局隐式活绑定与 `DefineIfUndefined` 声明、`OverloadVar` 顶层调用（第 62 轮更新）；`TestLowerTypedFunctionsAndMethods` 的 class 下标因门控语句更新
- 第 60 轮 `os.run`/`os.exec`：`TestCBackendOsRunExecExample`、`TestAOTParityOsRunExecCBEExample`（`examples/cbe/os_run_exec.chpp` 三端逐字节一致：直接执行与 shell 命令、stdout/stderr 分离与退出码、成功/失败返回、stderr 成功时忽略、环境变量继承、参数空格、`os.run` 缺参/找不到命令错误文案、`os.exec` 缺参错误文案；Windows 与 POSIX 命令语法按 `OS` 环境变量分支）
- 第 62 轮带参数类型标注顶层函数名赋值：`TestCBackendTypedFunctionAssignExample`、`TestAOTParityTypedFunctionAssignCBEExample`（`examples/cbe/typed_function_assign.chpp` 三端逐字节一致：声明前赋值/调用、声明不覆盖已有绑定、赋值后值读取、顶层重载命中与回退（含回退实参第二次求值副作用）、子环境只走普通绑定、let 前后遮蔽、混合 typed/any 参数、float 转换、nil 与 arity 回退、复合赋值错误）；`TestCBackendRejectsFunctionOverload`（同名带类型顶层函数重载编译期带行号拒绝）；`ir` 的 `TestLowerFunctionAssignmentBinding` 断言全局隐式活绑定、门控、`DefineIfUndefined` 声明点与 `OverloadVar` 顶层调用；AOT 的 `examples/aot_nested_overload_demo.chpp` 增补嵌套重载回退实参第二次求值（`TestAOTParityNestedOverloads`）
- `ir/ir_test.go`：typed IR 类型推断、作用域解析、带行号拒绝不支持构造
- `cbe_test.go`：`examples/cbe/` 下 basic/collections/slices/control_assign/methods/dict/closures/exceptions/classes/inheritance/interfaces/typed_functions/generics/export/match/math_module/json_module/fs_module/os_module/os_run_exec/crypto_module/stream_module/test_module/slice_assign/named_func_expr/operator_overload/traveller/traveller_arg_order/time_snapshot/mark_restore_diff/const_assign/time_win 解释器 vs C 后端输出对比（`TestCBackendTimeWinExample` 覆盖 `now()/elapsed()` 亚秒精度、`sleep(0.05)` 实际耗时范围与负数/非数字错误；`TestAOTParityTimeWinCBEExample` 锁定三端一致；`TestCBackendTravellerHistoryExample` 覆盖普通/常量/未赋值回滚错误、traveller 属性与方法（含 `.changes()` 哈希数组与 `.changes` 二维数组差异）、闭包共享 cell 历史、traveller 字典代理、普通变量与 traveller 的 100 步上限截断；`TestCBackendTravellerArgOrderExample` 覆盖特殊方法实参不被求值的顺序；`TestAOTParityTravellerCBEExample` 锁定三端一致，并修正 AOT `.changes()` 方法返回哈希数组与解释器一致；`TestCBackendWithSnapshotTimelineExample` 覆盖 withSnapshot 数组截断/字典全量恢复/回调抛错恢复重抛/回调表达式求值抛错不恢复/参数错误文案与 Timeline 类型、身份相等、数组与字典 commit/undo/错误文案；`TestAOTParityWithSnapshotTimelineCBEExample` 锁定三端一致并修正 AOT Timeline 身份相等；`TestCBackendMarkRestoreDiffExample` 覆盖环境变量/顶层函数快照计数与恢复、差异（含 mark 后新增变量与函数）、MARK 类型/str/身份相等、多余/缺失实参求值顺序、函数参数/闭包局部环境、恢复不改历史；`TestAOTParityMarkRestoreDiffCBEExample` 锁定三端一致并修正 AOT 三者参数求值顺序；`TestCBackendConstAssignExample` 覆盖顶层/局部 const、复合赋值、跨函数赋值、类型不匹配优先报只读、mark 快照不含 const、import 覆盖 const 后仍只读；`TestCBackendTimeTravelDemoExample` 与 `TestAOTParityTimeTravelCBEExample` 用既有 `examples/aot_time_travel_demo.chpp` 综合锁定三端一致）；`TestCBackendSliceAssignExample` 覆盖切片赋值上下界/无下界/哈希键/复合赋值旧值读取错误文案；`TestCBackendNamedFuncExprExample` 与 `TestCBackendAOTNamedFuncExprExample` 覆盖表达式位置命名函数的递归、后续引用、覆盖已绑定变量并清除类型约束、局部遮蔽、调用实参与类型标注；`TestCBackendOperatorOverloadExample` 覆盖类运算符重载兜底、复合赋值、继承链、==/!= 原生相等、错误文案与运算符参数原始值；`TestCBackendStreamInput` 向解释器与 C 后端二进制提供同一组 stdin 行，对比显式/推断类型、解析错误、未导入/未声明/bad-right/数组无类型/函数内输入/float 解析错误；`examples/aot_local_modules/main.chpp` 与 `examples/aot_module_reimport/main.chpp` 本地模块/重复导入/嵌套模块对比；临时目录本地 math.chpp 遮蔽内置模块、模块导出/活绑定/错误文案；
  `--emit-c-only`；不支持语法拒绝；运行时除零错误；
  函数值错误测试（匿名函数/函数引用的参数个数错误、调用非函数）；局部命名函数显示名/捕获/尝试捕获参数错误；
  未捕获 throw（finally 后终止、退出码非零）；match 表达式（惰性条件、严格类型比较、嵌套、捕获、分支内循环/异常、
  分支内局部函数）；表达式位置 match 分支逃逸控制流的编译期拒绝（语句位置已支持，见示例 match_stmt_escape_demo.chpp）；编译器选择（优先系统编译器，回退 TinyCC 时验证解压）
（stream_module 示例覆盖：未导入 prints/inputs 错误、prints/cout 链、endl/flush、值 Inspect 输出、错误左操作数/
bad-right/缺失变量、typed let 转换与初值类型检查；crypto_module 示例覆盖：四种哈希空串/UTF-8/多块、HMAC 空/普通/长密钥、base64 padding/换行/二进制往返、
hex 大小写与错误、参数/限制错误文案、随机长度/type；os_module 示例覆盖：环境变量 setenv/getenv、cwd/chdir、自动建父目录的 writeFile/appendFile、Inspect 参数、
readBinary/writeBinary 回绕与错误、exists/remove/mkdir/listDir、join/abs/basename/dirname、参数与文件错误前缀、
os_run_exec 示例覆盖：`os.run` 直接执行/参数/退出码/out 与 err 分离、`os.exec` shell 成功与失败返回、stderr 成功时忽略、环境变量继承、缺参/找不到命令错误文案；fs_module 示例覆盖：读写/追加、Unicode 内容、递归 mkdir、排序 list、rename、非递归/递归 remove、路径函数、
缺失路径/参数错误前缀、模块/函数 type/str/缺失成员；json_module 示例覆盖：parse/stringify/pretty/valid、键排序/缩进、Unicode 代理对与转义、浮点边界、integer 转换、
错误文案、NaN/Inf、缺失成员、函数值保存；math_module 示例覆盖：模块/函数值类型与打印、属性/方法调用、函数值保存、参数转换、可变参数、错误文案、
  try/catch、常量、随机范围、函数内局部导入与同名重新导入；IR 测试覆盖 import lowering、本地模块缓存/导出、
  本地 math 遮蔽内置模块、循环 import、模块顶层 return 拒绝）

## 路线

1. **typed IR 完善**：数组/字典/字符串索引/切片、控制流表达式、函数值/闭包、类/接口、异常、模块、时间旅行/并发
2. **C 后端扩展**：完整运行时（数组/字典/异常栈/GC 或引用计数、并发、时间旅行、标准库模块）、
   类型特化优化、静态链接/发布
3. **C 运行时/语义对齐**：补齐与解释器/AOT 的差异测试（错误文案、隐式返回、重载、类型标注等）
4. **后续原生后端评估**：在 typed IR + C 后端稳定后，再评估直接生成机器码/LLVM 后端，
   或继续以 C 后端作为自研后端交付（不依赖 Go 工具链）
