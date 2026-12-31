# AOT：把 Chronospp 编译成原生程序

`chpp aot` 把 Chronospp 脚本转译成 Go 源码，再用 `go build` 编译成原生可执行文件。
产物运行时**不需要 chpp 解释器**，也不再逐 AST 节点解释执行。语言特性与解释器基本对齐（见 `docs/AOT_PARITY.md`；
剩余已知限制见该清单第 6 节）。不支持的构造会在**编译期**报错并给出行号，不会静默降级。

## 用法

```bash
chpp aot script.chpp              # 生成 script.exe（Windows）/ script
chpp aot script.chpp -o app.exe   # 指定输出
chpp aot script.chpp --emit-go out.go   # 同时保留生成的 Go 源码
chpp aot script.chpp --no-download      # 禁用自动下载 Go 工具链，只用已有 Go
chpp aot script.chpp --target linux/amd64 -o app-linux  # 交叉编译（GOOS/GOARCH）
chpp aot --help
```

支持 `linux/windows/darwin/android` 目标；Android 产物是动态链接的 PIE ELF（arm64 等），可由 Android APK
作为原生可执行文件打包运行（例如 LanDrop 的 `lib/arm64-v8a/liblandrop.so`）。Android 上 `ffi` 模块保持不可用。

Go 工具链查找顺序：
1. `CHPP_GO` 显式指定的 `go` 可执行文件；
2. 受管缓存 `~/.chronos/toolchains/go1.23.5/`（`CHPP_TOOLCHAINS_DIR` 可覆盖受管目录）；
3. 系统 `PATH` / `GOROOT` 中的 `go`；
4. 以上都没有时，自动下载官方 Go 1.23.5（windows/linux/darwin × amd64/arm64 的官方归档）到受管目录，先校验 SHA-256 再解压复用；
   支持 `--no-download` 禁用自动下载。下载源 `go.dev/dl/` 失败时回退 `golang.google.cn/dl/`。
`~/.chronos/toolchains/` 下的受管工具链首次下载后会被后续 `chpp aot` 直接复用，无需手动安装 Go；
生成源码后用普通的 `go build` 也可以编。编译过程会在临时目录放 `main.go` + `go.mod`，编译完成后删除。

## 支持子集（v1）

| 类别 | 支持 |
|---|---|
| 字面量 | 整数（int64）、浮点（float64）、字符串、布尔、nil、数组 `[...]`、字典 `{...}`、**大整数字面量（超出 int64 的整数，BIGINT）**；大浮点无独立字面量，经类型标注/运算产生 |
| 变量 | `let` / `make` / `const`（const 只读，重新赋值报 `cannot reassign to constant`）、`let/make traveller ...` 时间旅行变量；支持类型标注（int/float/string/bool/array/dict/**big int/big float/any**，含隐式转换与零值声明 `make int x`） |
| 指针 | `&x`（右侧须为变量名；未定义报 `变量 X 还没定义，不能取地址`）、`*p` 读取（非指针报 `* 只能用于指针，收到 T`）、`*p = v` / `*p += v` 等复合赋值（非指针目标报 `* 左边只能是指针，收到 T`）；指针持有运行时 env 绑定（env+名字，沿 parent 查找），写入经过 const 检查、类型转换/校验与历史栈；`type` 为 `POINTER`、`str`/打印 `<pointer to X>`、按指针身份比较、不可作哈希键；支持逃逸局部变量、闭包捕获、嵌套指针、函数名指针读取/重新赋值（`&f` 会关闭该函数的静态直调快路径）；函数参数 `int *p` 标注接受（运行时不做指针类型检查，对齐解释器）；指针指向 traveller 时的历史/rollback 细节见 BACKEND 已知限制 |
| 宽松类型标注 | `let money x = 1` / `make custom v = 5`（白名单外类型名）：与解释器一致，未知类型不做校验（env.types 存类型名，赋值校验对未知类型放行），不报编译错误 |
| 运算符 | `+ - * / % **`、`< <= > >= == !=`、`&& \|\| and or`、`!`、一元 `-` |
| 控制流 | `if/else`、`while`、`for x in range(...)`、`for x in 数组/字符串/字典键`、`break`、`continue`、`while/for ... else`；函数 `else` 已支持（见 AOT_PARITY 函数行） |
| 异常 | **`try/catch/finally`、`throw`**：catch 变量是错误消息字符串；运行时错误（如除零、类型不匹配）也能被捕获；finally 总执行、其错误优先、finally 里的 `return` 被忽略；`break`/`continue`/`return` 穿过 try 时 finally 先执行 |
| match 表达式分支逃逸 | 分支里的 `return`/`break`/`continue` 产出 `RETURN_VALUE`/`BREAK`/`CONTINUE` 值对象并立即结束分支（对齐解释器）；`return` 包装使函数隐式返回值在边界解一层 ReturnValue；显式 `return x` 的包装与边界解包互相抵消（调用者拿到 x 本身）；`break`/`continue` 在 match 内不打断外层循环（目标循环在 match 内时仍正常）；函数/闭包/方法体内的 return 不受影响。运行时类型 `*aotReturnValue`/`*aotBreakValue`/`*aotContinueValue` |
| 数组二元运算 | `[a] + [b]` 拼接返回新数组（空数组、混合元素、链式、`+=` 复合赋值）；`==` 为身份比较（不深比较）；两操作数均为数组时 `!=`/`-`/`*`/`/`/`%`/`<`/`>`/`<=`/`>=` 报 `数组不支持 X 运算`；`HASH + HASH` 保持 `type mismatch: HASH + HASH` |
| 错误堆栈 | 未捕获运行错误输出对齐解释器 `Error.Inspect`：`ERROR: msg (line N)`、从内到外的 `at fn() line 定义行`、CLI 尾行 `error: runtime error`；函数体起始行作帧行号；方法调用不压帧（与解释器一致）；`throw` 不补行号；语句级行号近似（多行表达式内部节点可能差行）；`start()` 任务错误对象仍只保留消息 |
| 匹配 | **`match (v) { case x: { ... } default: { ... } }`**：按解释器的 `objectsEqual` 严格匹配（int 与 float 不相等）；可作语句或表达式；表达式形式分支内的 `return`/`break`/`continue`/`let` 均已支持（见 AOT_PARITY match 行） |
| 切片 | `a[low:upper]`（数组/字符串，缺省边界、负索引、越界收敛）；切片赋值按解释器语义：`a[low:upper] = v` 按低界当普通下标赋值（上界忽略且不求值）、`a[:] = v` / `a[:] += v` 报 `array index must be integer`；下标复合赋值 `a[0] += 5` / `h["k"] += 4` 支持（先求值 RHS，再求值对象/下标各一次；旧值读取走 `aotIndexGetAssign`，对齐 `evalAssignTarget` 的数组/哈希/字符串错误文案） |
| 赋值表达式 | 赋值（含复合赋值）作为表达式返回值（新值）；先求值 RHS，再求值目标对象/下标各一次；支持变量、数组/字典下标、实例属性，以及嵌套/条件/调用实参/局部/隐式变量 |
| 函数 | 顶层/嵌套命名 `fn`、匿名函数 `fn(...) {...}`、闭包（词法捕获）、递归、函数值传递/调用（命名函数、匿名函数、内置函数值）、`fn f() {...} else {...}`；参数类型标注（`fn f(int a, string s)`：调用时隐式转换 + 类型检查，失败可被 catch，文案对齐 `checkFunctionArgs`）、返回类型标注 C 风格函数（`int add(int a, int b) { ... }`：所有 return 出口 `aotFuncResultCheck` 隐式转换 + 检查，`void` 不允许非 nil 返回值，`any` 跳过；含显式 return / try 内 return / 循环内 return / 末尾隐式返回值，文案对齐）、泛型函数 `fn id<T>(x)`（解释器忽略类型参数，AOT 同样忽略）、参数个数错误为运行时错误（参数先求值）；顶层函数重载（同名 `fn` 带类型标注的定义按签名登记、精确 > 可隐式转换 > 全 any > 普通绑定兜底；函数/闭包/方法/for/catch 内部环境走普通绑定，对齐解释器） |
| 数组 | 字面量、下标读（支持负索引）、下标写、越界读/写报 `index out of bounds: 下标 (length 长度)`、`push`、`len`、内置方法（length/push/pop/shift/unshift/insert/removeAt/indexOf/contains/slice/concat/clear/join/reverse）、高阶方法 `map/filter/forEach/reduce/find`（方法形式与全局函数形式）；切片表达式已支持（见上） |
| 字典 | 字面量、`make dict d = {}`、下标读写、`len`、`for k in d`（键）、`keys`/`values`、方法 `length/keys/values/has/remove/get`；键算法与解释器 HashKey 一致 |
| 内置 | **全部全局内置（2026-12-19 补齐；含 `assert` / `assertEq` / `assertThrows`）**：`print` `println` `str` `string` `int` `float` `bool` `type` `len` `abs` `min` `max` `floor` `ceil` `round` `sqrt` `pow` `push` `pop` `shift` `unshift` `range` `keys` `values` `unique` `flatten` `zip` `enumerate` `sum` `product` `random` `sleep` `now` `elapsed` `input` `inputInt` `inputFloat`、`sort(arr)` 与 `sort(arr, cmp)`；全局 `map/filter/forEach/reduce/find`；`withSnapshot`/`mark`/`restore`/`diff`/`Timeline`；`prints`/`start`/`close` 已支持（并发语义见 AOT_PARITY start/close 行） |
| 方法 | 字符串/数组/字典的内置方法（`s.upper()`、`arr.push(x)`、`d.has(k)` 等）、数组高阶方法、traveller 方法（`rollback/history/at/changes/step/reset`）、`Timeline.commit/undo`、用户类方法、UI 元素方法、FFI 方法（平台支持见模块行） |
| 时间旅行 | `x.rollback()`（traveller 走自身历史，普通变量走环境历史）、`x.step/history/changes/current/value` 属性、`mark/restore/diff`、`withSnapshot(targets, callback)`、`Timeline(target)` |
| 类 / 接口 | `class Name [extends Super] [implements I1, I2] { methods; props = expr }`（方法可写 `fn m(...)` 或 `m(...)`）、`interface Name { fn m(...) }` / `interface B extends A, C { ... }`（单/多父接口，父接口从左到右求值，方法集合各父接口按顺序在前、自身在后）、`new C(args)` / `new C<T>(args)` / 直接 `C(args)` 构造、继承链方法查找与 `super.m(...)`/`super.prop`、`super.prop = value`（更新直接父类默认属性，支持复合赋值与赋值表达式，不修改实例自身字段）、`this`（含嵌套闭包捕获）、字段读写与复合赋值、绑定方法值 `obj.m`、未绑定 `C.m`、方法参数类型提示（隐式转换；实例调用不检查个数/类型，`C.m` 与 `new` 路径对齐解释器）、方法 `else` 分支、泛型类特化（类型实参替换参数类型提示，init 参数类型推断字段类型）、implements 检查、继承环检测；表达式位置的 class/interface 求值定义名字并返回类/接口对象（含函数内 let/return/实参），已修复扫描器登记与 CBE 对齐；接口/类/实例/方法 `type()` 与 Inspect 对齐 |
| 嵌套函数重载 | 函数/闭包/方法体内（含 if/while/try/block 内与 for 循环体每轮独立 env）带类型标注参数的命名函数注册进当前 env 的 overloads 表（同签名后者覆盖，普通绑定只在无绑定时写入）；同一 env 内调用按「精确 > 可隐式转换 > 全 any > 普通绑定」分派；语句形式（fn/C 风格）与表达式位置 `let f = fn pick(int a) {...}`（注册重载、返回新闭包）都支持 |
| 函数名/变量同名绑定 | 函数/闭包/方法参数、局部 `let`、`for` 循环变量、`catch` 变量、嵌套函数声明可与用户顶层函数同名：按当前作用域变量解析（调用走 `aotCall`）。顶层 `let`/`const` 与顶层函数（含带类型标注的重载）同名：普通绑定与重载表分离，共用全局变量槽与顶层 env 活绑定；带类型标注的顶层函数语句注册进 `env.overloads`，且仅在名字尚无普通绑定时绑定函数值（`aotEnvDefOverload`）；无类型定义无条件覆盖普通绑定为该次定义的闭包；值读取与未命中重载的调用走当前普通绑定（`aotEnvReadDual`/`aotEnvCallDual`/`aotEnvOverCall` 动态解析）；顶层重载调用按运行时已注册重载表分派（精确 > 可隐式转换 > any > 普通绑定）；函数/闭包/循环内部环境只看普通绑定（对齐解释器只查当前 env 的 overloads）；未绑定报 identifier not found，覆盖为非函数报 not a function: TYPE |
| 顶层绑定顺序 / 前向引用 | 顶层函数普通绑定按语句执行顺序生效：重复无类型定义之间调用/读值使用当前定义；单一定义无类型且不与顶层变量同名时用「定义标志 + 直调包装」快路径（未执行定义语句前调用报 identifier not found）；重载/重复定义/与变量同名走运行时 env 绑定；顶层 `let`/`const`/`import` 变量读值走 mainEnv 活绑定，声明前读取报 identifier not found；函数/闭包内引用顶层函数/变量按调用时刻绑定状态解析；本地模块顶层同样适用 |
| 未声明直接赋值 | 解释器 `evalAssignTarget` 找不到绑定时 `env.Set` 在当前 env 创建变量。AOT 扫描各作用域的普通 `=` 标识符目标，新增隐式变量（`implicitGo`）：顶层/函数/匿名闭包/方法/if/while（共享 env）、for 循环体 loopEnv、catch 块 catchEnv 均支持；首次赋值在当前 env 新建绑定（`aotEnvAssignAuto`，不记历史）、已有绑定走 Set（常量检查/类型转换校验/历史栈/rollback）；读取走 env 活绑定，首次赋值前读取或未定义复合赋值报 identifier not found（可 catch）；显式 let 覆盖并重置历史；for/catch 结束后不可见；已有外层变量赋值仍更新外层；可遮蔽内置名；（CBE 同步）支持隐式赋值 `mark`/`restore`/`diff`/`withSnapshot`/`Timeline`/`prints`（读取走同名变量；时间旅行 API 命名调用仍无条件特殊拦截，已修正 `withSnapshot`/`Timeline` 在变量绑定后误走变量调用的差异；独立 CLI 的 `prints` 按普通变量调用）；`start`/`close`/`startTime`/`inputs` 与全局高阶函数名 `map`/`filter`/`forEach`/`reduce`/`find`/`sort` 的隐式赋值及顶层函数名赋值仍拒绝 |
| 未定义标识符运行时错误 | 从未在任何作用域绑定/内置的标识符读取与调用：AOT 未解析时改为运行时 env 查询（`aotEnvReadDual`/`aotEnvOverCall`），按解释器报 identifier not found，可被 try/catch，未捕获输出含行号 ERROR + CLI 尾行；不再编译期报错 |
| 局部声明运行时绑定时机 | 函数/闭包/方法/for 循环体/catch 块内 `let`/`const`/`import`/嵌套命名函数：每个显式局部变量有运行时声明标志（`localDefFlags`），声明执行前读取沿 env.parent 作用域链找外层绑定，找不到报 identifier not found（可 catch）；声明前普通赋值更新外层已有绑定或当前 env 新建并立即标记生效，复合赋值先求值 RHS 再读旧值；声明执行后读取/赋值/调用走 Go 变量快路径；内置名遮蔽在声明前回退内置函数值/调用 |
| 给顶层函数名直接赋值 | `fn f(x) {...}; f = 5` 等：`aotEnvAssignName` 沿 env.parent 更新已有普通绑定或在当前 env 新建绑定（不记历史）；重载表保留，带类型标注重载调用仍优先分派，覆盖后的普通调用报 `not a function`；被赋值函数名禁用 `topSimple` 直调快路径（collectAssignedFuncs 递归扫描全部函数体） |
| 赋值类型约束 | 显式标注或 let 初值推断的 env.types 在赋值前经 `aotCheckType` 隐式转换（string "7"→int 7、int→float 等）并校验，失败报 `type mismatch: declared X, got Y` 且不改原值 |
| 隐式返回值 | 函数体最后一条为表达式语句 / if / try / match / transaction / 赋值时返回其值；while/for 循环结束返回 nil（自然结束且有 else 时返回 else 分支最后值，break 返回 nil） |
| start / close | `start(fn(...), ...)` / `start(f, ...)`：函数参数、调用表达式参数延迟求值、结果数组按顺序、每任务输出缓冲按任务顺序整段刷出、任务内 `prints(...)` 无换行、每任务 `else`、`start(...) else`、`startTime()`/`startTime(n)`；参数错误/嵌套 start 文案对齐。任务共享 GIL（互斥锁）+ `while`/`for` 每 1000 轮让出 + `sleep` 让出（醒来恢复任务输出/取消上下文）；其它阻塞内建暂不让出 GIL；任务内抛错以 ERROR 值放结果数组（ERROR 值对象带任务出错行号与调用栈；被下标取出/传参/print/str/type/len 时按解释器语义继续传播，见下一行）；`close(fn)` 取消运行中任务（循环内响应取消标志，循环返回 CANCELED 值跳过 else，close 返回 1/0；无参/多参/非函数错误文案对齐） |
| 任务错误值传播 | `start()` 结果数组元素是任务错误对象时，在下标取出、`let` 赋值、`type`/`print`/`str`/`len` 调用、函数/方法传参时继续传播（保留任务出错行号与调用栈），`try/catch` 只绑定消息；直接 `str(r)`/`print(r)` 显示完整 Error.Inspect；`for` 迭代变量用于 `print`/调用时传播、未使用不传播 |
| 命名函数表达式 | 表达式位置的 `fn g(...) {...}`（`let f = fn g(n) {...}`、`print(fn g(){...})`、调用实参）：求值时生成闭包、把 g 绑定到当前 env 并返回闭包；支持递归（闭包按名字捕获外层变量，调用时取最新绑定）、后续按 g 引用、参数类型标注、函数内局部定义、共享外层变量 |
| 运算符重载 | 类方法 `fn operator+(other)` 等（`+ - * / % < <= > >=`）：左操作数为实例且方法存在时在二元运算兜底分支调用（this=左操作数、首参=右操作数、继承链查找、不检查参数个数/类型、不做参数隐式转换；实例方法返回类型标注不强制执行，对齐解释器）；`==`/`!=`/`&&`/`||` 不触发重载；`**` 方法名解析器不支持 |
| 事务 | `transaction { ... }`：进入前记录当前 env 变量值快照（不含历史栈），体内抛错（`throw` / 运行时错误）时恢复快照并继续向上传播；`return`/`break`/`continue` 控制流穿透事务而不回滚（对齐 `evalTransactionStatement`） |
| export 语句 | `export <表达式>`：求值结果成为语句结果/函数隐式返回值；`export fn f(...) {...}`：在当前 env 定义命名函数（typed 参数注册重载表、仅无绑定时写 store）；`export {a, b}` 名单仅返回 nil；函数体内 export 同样；本地模块文件见模块 import 行 |
| 模块 import | **`import "json"` / `"crypto"` / `"math"` / `"fs"` / `"os"` / `"test"` / `"stream"` / `"requests"` / `"server"` / `"ui"` / `"process"`（Windows 与 Linux 实现）/ `"ffi"`（Windows 与 Linux/macOS（purego）实现）/ `"window"`（Windows WebView2 与 Linux GTK/WebKit2GTK 4.1 宿主；Android 通过 `nativeui/android/host` 包装器接入 Android 宿主 APK，设备端待验证；支持 `as` 别名）**：模块值 type=MODULE、`<module 名>`；成员调用与属性读取、常量（如 `math.PI`、`math.inf`）；`json.parse/stringify/pretty/valid`、`crypto.md5/sha1/sha256/sha512/hmacSha256/base64Encode/base64Decode/hexEncode/hexDecode/randomBytes`、`math` 全套 + PI/E/inf、`fs` 全套、`os` 全套（含 `os.run`/`os.exec`）、`test.run/test.skip`（校验参数后跳过，AOT 产物不在 chpp test 上下文）、`stream`（`prints <<` / `cout <<` / `endl` / `flush` / `inputs >> 变量`：按变量类型约束读一行输入，int/float/bool/其余字符串，无类型 let 按初值推断）、`requests.get/post/put/delete/head/getJson/download/quote`（响应哈希 status/ok/text/url/headers，默认 UA `Chronospp/1.0`，30s 超时）、`server.get/post/put/delete/route/getx/postx/putx/deletex/routes/listen/serve`（`:param` 路由、请求上下文 method/path/query/headers/params/body、响应 hash {status,headers,body}、静态目录、请求串行执行；500 响应体对齐解释器 Error.Inspect（ERROR: msg (line N) + 调用栈帧））、`ui.reset/title/text/button/input/checkbox/slider/select/list/progress/image/row/card/show/html`（元素树、Seq 递增的 eN/cb_N ID、`el.update/set/id` 方法、完整 HTML 渲染；回调只登记 ID）、`window.open(title, width, height, url)`（启动 `CHRONOS_WEBVIEW_HOST` 或默认 `chronos-webview` 宿主并等待窗口关闭）、`window.openFile(title, width, height, path)`（加载本地 HTML 文件）、`window.openHtml(title, width, height, html)`（写入临时文件后加载并清理）、`window.create(title, width, height)`（返回模块值承载的窗口句柄，提供 `loadUrl/loadHtml/loadFile/setTitle/setSize/eval/onMessage/emit/onEvent/run/show/close/minimize/maximize/restore/hide`，默认 `about:blank`；`eval` 在页面加载后执行 JS 并写 `CHRONOS_WEBVIEW_EVAL_OUT`；`onMessage` 接收 `window.chronos.send` 消息：宿主在 `CHRONOS_WEBVIEW_MESSAGES_STDOUT=1` 时写到 stdout，AOT 运行时用 `StdoutPipe` 边读边实时回调原始 JSON（窗口仍打开时即可执行；回调抛错终止宿主并传播）；`emit(name, data)` 在 `run()`/`show()` 期间把 `{"type":"chronos:event","name":...,"data":...}` 追加到 `CHRONOS_WEBVIEW_CONTROL_OUT` 控制文件，宿主定时轮询并 `PostWebMessageAsJson`，页面 `window.chronos.on(name, callback)` 接收 `data`；`onEvent` 在 `CHRONOS_WEBVIEW_EVENTS_STDOUT=1` 时实时接收宿主以 `@chronos-event ` 前缀写入 stdout 的 `load`/`close`/`resize`/`minimize`/`maximize`/`restore`/`hide`/`show`/`title` 事件（窗口仍打开时即可执行；回调收到前缀后的原始 JSON；回调抛错终止宿主并传播）；`setTitle`/`setSize` 在运行期间实时生效，`close`/`minimize`/`maximize`/`restore`/`hide` 在运行期间通过控制文件发送 `@chronos-host` 命令，`eval` 在运行期间立即执行；`show()` 与 `run()` 等价；`window.pickFolder()`/`window.pickFile()` 调用原生文件夹/文件选择，取消返回 nil；Windows/Linux 宿主 JS 桥提供 `window.chronos.pickFolder()` 与 `window.chronos.pickFile()` Promise）；另支持本地 .chpp/.px 模块文件（相对/绝对/省略扩展名/index 目录、as 别名、嵌套 import 按本文件目录解析、编译期生成模块工厂函数+init 函数；每次 import 调用工厂创建独立 env 与函数闭包，二次 import/函数内重复 import 状态独立；模块对象 aotLocalModule 的成员访问/调用走模块 env 活绑定；缺失成员报 module NAME has no member: X）；另支持 ~/.chronos/packages 第三方包：原路径/index.chpp/index.px/manifest.json 的 main、子路径 mypkg/sub） |
| 字符串 | `+` 拼接、与数字的 `+` 自动转字符串、`*` 重复、比较、下标、`len` |
| 遮蔽内置名 | 变量 / 函数参数 / 方法参数 / for 循环变量 / catch 变量可与内置函数或求值器特判名同名（如 `len` `str` `min` `max` `sort` `map` `filter` `forEach` `reduce` `find` `start` `close` `startTime` `mark` `restore` `diff` `withSnapshot` `Timeline` `input` 等）；标识符解析优先当前作用域变量（调用走 `aotCall`），被遮蔽的内置在其余位置仍可用 |

**仍存在的限制/未覆盖项**（不全是编译期拒绝）：

- `start()` 任务里其它阻塞内建（requests/fs/process 等）让出 GIL（任务内错误对象传播语义已支持；解释器也仅在 sleep/while 等让出）
- 非 Windows 平台 ffi 端到端测试仅在 Linux 运行（macOS 走同一 purego 路径，本机未验证）
- UI 回调宿主触发（宿主 UI 桥能力，CLI 解释器也不触发；AOT 登记回调 ID 并渲染 onclick）
- 错误值直接作为二元算术操作数等非常规路径（任务错误对象主要传播路径已支持）

> 完整的功能对齐清单（哪些还缺、每项状态与测试）见 [AOT_PARITY.md](AOT_PARITY.md)。

## 语义说明

- 值用 Go 的 `any` 承载（`int64` / `float64` / `string` / `bool` / `nil` / `*aotArray`），
  运算由生成的运行时函数（`aotAdd`、`aotLt`、`aotTruthy` …）完成，语义对齐解释器：
  - `if` / `!` 的「真」只有 `nil` 和 `false` 为假（`0` 也是真）——和解释器一致；
  - `&&` / `||` 对数字按 `!= 0` 判断，且两端都会求值（解释器同样不短路）；
  - `int / int` 结果仍是整数；除零运行时报错退出；
  - `1 == 1.0` 为 `true`；字符串与数字 `+` 会自动拼接。
- 函数参数/局部变量在生成代码里是 Go 局部变量；顶层变量是包级变量（函数可以读写）。
  变量的动态类型不变，所以函数参数不加类型。
- 变量作用域做了简化：`if/while` 块与函数共用作用域（与解释器一致），
  但 `for` 循环体里的 `let` 在 AOT 中按每轮循环重新声明（解释器里是每轮新建 loopEnv）。
- 块内 `let` 变量在 AOT 里函数级可见（解释器也是同一 env）。`catch` 分支里的 `let` 与 catch 变量属于
  catch 的独立作用域（对应解释器的 `catchEnv`），不会泄漏到外层。
- 运行时错误与 `throw` 用 `panic(aotThrown{msg})` 传播，`try/catch` 用 `recover` 接住并转成错误字符串；
  未捕获时由 `main` 顶层的 `aotTopRecover` 打印 `ERROR: <msg>` 并以退出码 1 结束。
  只有错误对象（aotThrown）可被捕获，Go 自身的运行时 panic（如切片越界）不捕获，与解释器的崩溃一致。
- 大整数 / 高精度小数用 `math/big`：BigInt 精确整数、BigFloat 256 位精度；运算语义对齐
  `evalBigNumberInfixExpression`（整数↔整数得 BIGINT，含 float/big float 得 BIGFLOAT）；
  BigInt/BigFloat 的 `==` 走值比较，而 `objectsEqual`（match/`indexOf`/`contains`/`unique`）对它们是指针相等，
  与解释器一致。
- 大整数/大浮点的一元 `-`、`**` 按解释器行为报 `unknown operator`（解释器同样不支持）。
- 函数值用运行时 `*aotClosure` 承载（`sig` 用于 Inspect，`aotCall` 统一调用并检查参数个数，错误文案
  「X 需要 N 个参数，收到 M 个」对齐 `checkFunctionArgs`）；内置函数当值时是 `*aotBuiltinFn`（type=BUILTIN，
  Inspect=builtin function）。闭包按 Go 词法捕获变量：外层变量按引用共享（与解释器环境引用一致），
  循环体内的局部变量每轮重新声明（对应解释器每轮新建 loopEnv），顶层函数另有 `aotFnValN` 函数值包装。
- 函数 `else` 分支用 `defer` 在函数结束时运行（含提前 return 与函数体抛错）；else 的 `return`/`throw`/
  运行时错误/控制信号全部被忽略：外层先 `recover()` 函数体原始错误，else 在独立恢复帧内运行（只吞掉
  `aotThrown`），随后重新抛出原始错误（对齐解释器对 else 求值结果与错误的忽略）。
  `match` 表达式分支内若含匿名函数，里面的 return 属于该函数自身，不受限制。
- 指针用运行时 `*aotPointer` 承载（保存创建时的 env 与变量名，解引用/写入沿 env.parent 查找当前绑定）；`&x` 不要求静态解析成功，未定义时在运行时按解释器文案报错；`*p` 读取、`*p = v` 与复合赋值先求值 RHS 再求值指针表达式且指针表达式只求值一次；`aotPointerSet` 复用 `aotEnvAssign` 的 const/类型/历史逻辑。指针指向 traveller 并写入时 AOT 会注销 traveller 登记，但 traveller 历史/rollback 细节仍与解释器有差异（见 BACKEND 已知限制）。

## 限制（v1 已知差异）

- `const` 只读在 AOT 里通过运行时 env 的 const 标记强制（`cannot reassign to constant: X`，可被 try/catch 捕获）；
  re-define 同一名字（let）按解释器语义保留常量标记。
- 每个 Go 函数/闭包/for 循环体/catch 体在运行时创建对应的 `aotEnv`（`aotMainEnv` 为顶层 env）：
  `let/const/参数/循环变量/catch 变量/嵌套函数` 在声明时 `aotEnvDefine` 登记，给变量赋值走 `aotEnvAssign`
  （常量检查 + 旧值压入历史栈，上限 100 步）。因此 `x.rollback()`、`mark/restore/diff`、`withSnapshot`、
  traveller 都按解释器的 env 语义工作；`mark()` 快照的是当前（最内层）env 的变量，`restore(m)` 写回快照里
  存在的变量（常量跳过），`diff(m)` 用 Inspect/类型比较并包含快照后新定义的变量名。
- traveller 变量的当前值仍存放在原来的 Go 变量里，历史栈按 `&变量` 登记在运行时 map；
  `let traveller` 的值类型检查/隐式转换与普通 `let` 相同。
- Snapshot 语义对齐解释器 `object.CaptureSnapshot/RestoreSnapshot`：**数组只记录长度，恢复时仅截断**；
  字典保存/恢复全部键值对（浅拷贝）。`withSnapshot` 回调无论正常返回还是抛错都恢复目标，返回值保留；
  回调 panic（aotThrown）在恢复后继续传播。
- `Timeline(target)` 的 `commit()` 记录快照、`undo()` 恢复最近一次（同样遵循上述数组截断语义）。
- 运行时报错主路径的文案、行号与调用栈已对齐解释器（`TestAOTParityErrorStacks`）；多行表达式内部的语句级行号近似、方法调用不压帧、`throw` 不补行号等边界差异见 [AOT_PARITY.md](AOT_PARITY.md) 第 6 节。
- 内存管理交给 Go。
- 指针指向 traveller 变量并写入时，解释器会替换 traveller 对象；AOT 的 traveller 历史、`.history()`/`.rollback()` 细节仍与解释器有差异（核心值读写一致），后续对齐；CBE 对未执行分支中局部变量声明按静态 cell 视为已定义，`&local` 可能不报未定义（AOT 已对齐解释器）。

## 生成代码长什么样

```go
package main
import ("fmt"; "math"; "os"; "strconv"; "strings"; "unicode/utf8")
// ... 内置运行时（约 600 行）：aotAdd / aotLt / aotBPrint / aotBRange ...

var g1 any   // 顶层变量

func aotFn0(p3 any) any {      // fn fib(n) { ... }
    var _res any = nil
    _ = _res
    _res = nil
    if aotTruthy(aotLe(p3, int64(1))) { return p3 }
    return aotAdd(aotFn0(aotSub(p3, int64(1))), aotFn0(aotSub(p3, int64(2))))
    return _res
}

func main() { ... }
```

## 实测

同一份脚本 `scripts/aot_bench.chpp`：

```chronos
fn fib(n) {
    if n <= 1 { return n }
    return fib(n - 1) + fib(n - 2)
}
fn sum(n) {
    let total = 0
    for i in range(n) { total = total + i }
    return total
}
print("fib(27) =", fib(27))
print("sum(300000) =", sum(300000))
```

| 运行方式 | 3 轮中位数 |
|---|---|
| `chpp run`（解释执行） | **1.410 s** |
| `chpp aot` 产物（原生） | **0.070 s** |
| 提速 | **约 20.3 倍** |

输出完全一致：`fib(27) = 196418`、`sum(300000) = 44999850000`。

> 注意：AOT 产物仍然用 `any` 做值承载、每次运算走一次运行时函数调用，
> 所以离「纯 Go 手写」还有差距——真正的大头是消除了 AST 遍历、环境查找和解释器开销。

## 测试

- `aot_test.go`
  - `TestAOTRejectsUnsupported`：逐条验证不支持的构造报错且带提示
  - `TestAOTGeneratedSource`：检查生成的 Go 源码结构
  - `TestAOTBuildAndRun`：真实调用 `go build` 并运行产物，断言输出与解释器一致
  - `TestAOTParityPointerCBEExample`：指针示例 `examples/cbe/pointer.chpp` 解释器/AOT 输出一致（另有 CBE 侧 `TestCBackendPointerExample`）
  - `TestAOTCommandUnsupported`：不支持时不产出文件
- `examples/aot_demo.chpp`：`chpp run` 与 `chpp aot` 输出一致性示例
- `scripts/aot_bench.chpp`：性能对比脚本

## 和 `chpp build` / `pack-standalone` 的区别

| 命令 | 产物 | 运行方式 |
|---|---|---|
| `chpp build` / `pack-standalone` | 解释器 + 嵌入脚本（~10 MB） | 仍需解释执行 |
| `chpp aot` | Go 源码 → 原生二进制（~1.9 MB） | 直接执行编译后的代码 |

## 为什么不做完整 AOT

完整 Chronospp 的动态特性（类型在运行期才确定、任意 `class`、闭包、时间旅行/快照语义）
翻译成静态 Go 代码是很大的工程；而时间旅行、`withSnapshot` 必须维护运行时变量历史栈，
本质上不是纯静态代码能表达的东西。所以这一版只做「能静态确定形状」的子集，
把纯计算/循环/函数这类最吃解释器开销的代码变成原生程序，其余继续用解释器。
后续可以按需扩展：字典、闭包、类，或者补一个更完整的静态类型通道。
