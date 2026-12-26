# AOT 功能对齐清单（feature parity checklist）

最后更新：2026-12-26（支持 `super` 属性赋值与多父接口继承）

> 原生窗口库里程碑：三端已加入内置 `window` 模块的 `window.open(title, width, height, url)`、`window.openFile(title, width, height, path)`、`window.openHtml(title, width, height, html)`。Windows 通过通用 WebView2 宿主 `nativeui/windows/bin/chronos-webview.exe` 创建原生窗口；宿主路径由 `CHRONOS_WEBVIEW_HOST` 指定（默认 `chronos-webview`），`CHRONOS_WEBVIEW_AUTO_CLOSE_MS` 用于测试自动关闭。`openFile` 直接加载本地 HTML 文件，`openHtml` 写入 UTF-8 临时文件后加载并在宿主退出后删除。示例 `examples/cbe/window_open.chpp`、`examples/cbe/window_errors.chpp`、`examples/cbe/window_html.chpp`、`examples/cbe/window_html_errors.chpp`，测试 `TestCBackendWindowOpenExample`、`TestCBackendWindowErrorsExample`、`TestCBackendWindowHtmlExample`、`TestCBackendWindowHtmlErrorsExample`、`TestAOTParityWindowOpenCBEExample`、`TestAOTParityWindowErrorsCBEExample`、`TestAOTParityWindowHtmlCBEExample`、`TestAOTParityWindowHtmlErrorsCBEExample`（参数校验、宿主缺失/退出码错误、HTML 文件读取失败文案三端对齐）；Linux WebKit2GTK 与 Android WebView 宿主、窗口对象/JS 桥接为后续里程碑。详见 `docs/NATIVE_UI.md`。

> 自研后端补充：CBE 运行时错误与 `start()` 任务错误已对齐解释器/AOT：`RtError` 值对象（`RT_ERROR`）保存消息、行号与调用栈帧，`str`/数组 Inspect 输出 `ERROR: msg (line N)` 与从内到外的 `at fn() line N`；下标取出/let/type/print/str/len/调用实参时传播，try/catch 捕获消息字符串，迭代变量未使用不传播；未捕获输出带调用栈与 `error: runtime error`，退出码 1；任务线程继承调用 `start()` 时的外层栈帧，`close`/任务 else/withSnapshot/事务/函数 else 重抛保留原错误帧。新增 `TestCBackendTaskErrorValuesExample`、`TestCBackendTaskErrorUncaught`，既有 `TestAOTParityTaskErrorValues` 继续锁定 AOT 侧。`server.serve` 静态目录补齐 index.html、目录 301（保留查询串）、目录列表、常见 MIME、`/index.html` 重定向、HEAD、单段/多段 Range、If-Range 与 If-Modified-Since，新增 `TestCBackendServerStaticExample`（包含 Range/HEAD/条件请求用例）；字符串 `upper`/`lower` 用 Go unicode 简单映射表覆盖全部码点，`TestCBackendUnicodeCaseExample`；Windows `randomBytes` 优先 BCryptGenRandom。数组/数组不支持运算符错误文案统一为 `数组不支持 X 运算`。

> 自研后端补充：三端支持 `super` 属性赋值（`super.x = v` 及复合赋值）。赋值目标为直接父类声明的默认属性（与 `super.x` 读取同一位置），不修改实例自身字段；RHS 先求值；支持赋值表达式与闭包捕获 this/super；方法外/无父类/父类无成员错误文案对齐；父类字段类型约束存在时转换/检查。测试 `TestCBackendSuperPropertyAssignExample`、`TestAOTParitySuperPropertyAssignCBEExample`（`examples/cbe/super_property_assign.chpp` 三端逐字节一致）、`TestSuperPropertyAssignment`、`TestLowerSuperPropertyAssignment`。

> 自研后端补充：三端支持指针（`&x`、`*p` 读取、`*p = v` 与复合赋值）。指针持有变量 cell/绑定（AOT 用 env+名字沿 parent 查找，CBE 用 `RtCell*`），写入复用 const 检查、类型转换/校验与历史栈；`type` 为 `POINTER`、`str`/打印 `<pointer to X>`、按指针身份比较、不可作哈希键；支持逃逸局部变量、闭包捕获、嵌套指针、函数名指针读取/重新赋值（AOT `&f` 关闭静态直调快路径）；函数参数指针类型标注 `int *p` 接受（运行时不做指针类型检查，对齐解释器）；错误文案对齐（未定义取地址、非指针读/写）。新增 `examples/cbe/pointer.chpp`、`TestCBackendPointerExample`、`TestAOTParityPointerCBEExample`、`TestLowerPointerExpressions`；指针指向 traveller 的历史细节与 CBE 未执行分支静态 cell 限制见 `docs/BACKEND.md` 已知限制。

> 自研后端补充：CBE 补齐 `ffi` 模块（`import "ffi"`）。运行时新增 `FFI_LIB`/`FFI_PTR` 值标签与 `RtFfiLib`/`RtFfiPtr`，支持 `load/ptr/str/deref/alloc` 与 `lib.call/declare/symbols`；Windows 用 `LoadLibraryA`/`GetProcAddress`，Linux/macOS 用 `dlopen`/`dlsym`。整数 ABI Windows 最多 8 参数、Linux/macOS 最多 16 参数，字符串参数保活，符号缺失/参数类型/声明/方法错误文案对齐解释器；Windows 浮点参数按解释器 Windows 实现报 `ffi: NAME 注册失败`，Linux/macOS 支持单/双浮点参数直接调用。新增 `examples/cbe/ffi_module.chpp`、`TestCBackendFFIExample`、`TestCBackendFFIModuleExample`、`TestAOTParityFFIModuleExtraWindows`；既有 `TestAOTParityFFIModuleWindows` 继续锁定 AOT 侧三端一致（Windows）。

> 自研后端补充：CBE 已补齐 `process`、`requests`、`server` 模块与 `start()`/`close()`/`startTime()` 任务。`process` 在 Windows 用 Toolhelp32/OpenProcess/ReadProcessMemory/VirtualQueryEx，在 Linux 读 `/proc` 并回退 `process_vm_readv/writev`；`requests` 在 Windows 用 WinHTTP（HTTP/HTTPS），Linux/macOS 用 POSIX socket（HTTP；HTTPS 报错），支持 get/post/put/delete/head/getJson/download/quote；`server` 支持路由注册/覆盖、`:param`、请求上下文、响应哈希、`listen` 与静态文件（含 HEAD/Range/条件请求）；任务用 Windows `CreateThread` / POSIX `pthread` 并行执行、全局 GIL、循环/sleep 让出、任务输出缓冲、`prints(...)`、每任务/整体 else、`close` 取消与 `startTime`，任务错误为 ERROR 值对象并带调用栈传播；嵌套 `start()` 顺序内联；测试 `TestCBackendProcessExample`、`TestCBackendRequestsExample`、`TestCBackendServerExample`、`TestCBackendServerStaticExample`、`TestCBackendStartTasksExample`、`TestCBackendCloseCancelExample`、`TestCBackendTaskErrorValuesExample`、`TestCBackendTaskErrorUncaught`，AOT 侧既有 `TestAOTParityProcessModule`/`TestAOTParityRequests`/`TestAOTParityServer`/`TestAOTParityStartTasks`/`TestAOTParityCloseCancel`/`TestAOTParityTaskErrorValues` 继续锁定三端一致。

> 自研后端补充：三端共享解析器支持 `interface C extends A, B { ... }`（AST `InterfaceLiteral.Extends []*Identifier`）。父接口从左到右求值，每个父接口在求值后立即按接口类型检查（非接口报 `interface parent must be an interface, got T`，缺失按普通标识符报 `identifier not found`，前面的错误会阻止后续父接口求值）；方法集合按父接口顺序合并（各父接口自身方法顺序保留），最后追加自身方法；`implements` 校验覆盖全部合并方法。IR `InterfaceLit.Parents []Expr`，CBE 对每个父接口依次 `rt_interface_extend`，AOT 生成顺序求值/类型检查/方法追加代码。新增 `examples/cbe/interface_multi_parent.chpp`、`TestCBackendInterfaceMultiParentExample`、`TestAOTParityInterfaceMultiParentCBEExample`、`TestParseInterfaceMultipleExtends`、`TestLowerInterfaceMultipleExtends`、解释器 `TestInterfaceMultipleInheritance`。

> 自研后端补充：CBE 支持大数（`big int`/`big big int`/`long`/`long long` 与 `big float`/`long double` 类型标注、超出 int64 的整数字面量、隐式转换与零值）。`big int` 用运行时十进制任意精度整数，`big float` 用内嵌 libbf 的 256 位二进制浮点；算术/比较/格式化/错误文案对齐解释器，`==`/`!=` 走数值比较而 `objectsEqual`（match/indexOf/contains/unique）保持指针身份。新增 `TestCBackendBigNumbersExample`、`TestCBackendBigNumbersExtraExample`、`TestLowerBigNumbers`、`TestAOTParityBigNumbersExtra`（`examples/aot_big_demo.chpp`、`examples/cbe/big_numbers_extra.chpp` 三端逐字节一致）；`chpp cbe --emit-c` 同时写出 `chpp_libbf.c/h`、`chpp_cutils.c/h`、`chpp_big_support.c`。

> 自研后端补充：CBE 运行时为每个环境独立维护重载表（顶层 main、每个函数/闭包/方法调用、for 每轮循环体、catch 块），注册/替换同签名函数并仅在普通绑定未定义时写入；调用按精确 > 可隐式转换（签名排序）> 全 any > 普通绑定回退，未命中回退时实参第二次求值；支持顶层/嵌套命名函数、C 风格函数与表达式位置 typed 命名函数。测试 `TestCBackendFunctionOverloadExample`、`TestCBackendNestedOverloadExample`、`TestCBackendNestedOverloadLoopExample`、`TestLowerTopLevelFunctionOverloads`；复用既有 `examples/aot_overload_demo.chpp`、`examples/aot_nested_overload_demo.chpp`、`examples/aot_nested_overload_loop_demo.chpp`，三端逐字节一致。

> 自研后端补充：三端统一赋值表达式与求值顺序。解释器复合赋值/自增自减使用 `evalAssignTargetRef` 缓存目标（环境变量/实例字段/数组或字典下标/指针），目标对象与下标只求值一次；AOT 新增 `emitAssignExpr`（纯 Go IIFE，复用 `emitAssign`，表达式返回新值；支持嵌套/条件/调用实参/局部/隐式/下标/属性/复合赋值），下标简单/复合赋值改为先求值 RHS 再求值对象与下标，标识符复合赋值先求值 RHS 再读旧值；CBE `IndexAssign` 改为先求值 RHS 再求值对象与下标；属性简单/复合赋值三端均 RHS 先行。测试 `TestCBackendAssignmentOrderExample`、`TestAOTParityAssignmentOrderCBEExample`（`examples/assignment_order_demo.chpp` 三端逐字节一致）。

> 自研后端补充：三端支持表达式位置 `++`/`--`。解析器新增 `PostfixExpression`，前缀 `++x`/`--x` 为 `PrefixExpression`（返回新值），后缀 `x++`/`x--` 返回旧值；目标限变量、数组下标或实例属性（排除 `super` 属性），非法目标解析期带行号报错；整条语句 `x++`/`x--` 仍保持原语句级糖（`+= 1`/`-= 1`，结果为新值）。解释器复用 `evalAssignTarget`；IR 复合赋值节点增加 `Postfix` 标志；CBE 写入新值后返回旧值；AOT 以纯 Go IIFE 生成（可安全用于每次重新求值的 `while` 条件，覆盖顶层/局部声明门控/隐式变量/闭包/traveller/函数名绑定与下标/属性目标）。测试 `TestParseIncDecExpressions`、`TestParseIncDecRejectsInvalidForms`、`TestIncDecExpressionForms`、`TestIncDecExpressionErrors`、`TestLowerIncDecExpressions`、`TestCBackendIncDecExprExample`、`TestAOTParityIncDecExpr`（`examples/incdec_expr_demo.chpp` 三端逐字节一致）。

图例：
- ✅ 支持（AOT 产物行为与解释器一致，有测试）
- 🚧 部分支持（注明缺口）
- ❌ 未支持
- ⛔ 明确不做（需用户同意）

> 目标：把「目前 Chronospp 解释器支持的功能」逐项补齐，直到 AOT 对齐解释器。
> 每轮从下面挑一个缺口推进，完成后更新状态和测试位置。
> 测试位置：`aot_test.go`（`TestAOT*`）或对应用例。

## 1. 语法 / 构造

| 功能 | 状态 | 说明 / 测试 |
|---|---|---|
| 整数 / 浮点 / 字符串 / 布尔 / nil 字面量 | ✅ | `TestAOTBuildAndRun` |
| 数组字面量 `[a, b]` | ✅ | `TestAOTBuildAndRun` |
| 字典字面量 `{"a": 1}` | ✅ | `TestAOTParityDictTypesMethods`（examples/aot_dict_demo.chpp） |
| 大整数 `big int` / 大浮点 `big float`（超出 int64 的字面量、类型标注 `let big int`/`let big float`、隐式转换、零值声明、`+ - * / % == != < > <= >=`、与 int/float 混合、str/bool） | ✅ | `TestAOTParityBigNumbers`（examples/aot_big_demo.chpp）；CBE：`TestCBackendBigNumbersExample`、`TestCBackendBigNumbersExtraExample`（examples/cbe/big_numbers_extra.chpp）、`TestAOTParityBigNumbersExtra`；一元 `-` 与 `**` 按解释器报 unknown operator；无独立 big float 字面量（解释器也没有）；BigFloat 字符串解析支持十进制/指数/Inf/十六进制浮点/合法下划线，格式化对齐 Go `Text('g',-1)` |
| `let` / `make` 变量声明（含无类型标注） | ✅ | |
| 指针 `&x` / `*p` / `*p = v` / 复合赋值（逃逸局部变量、闭包捕获、嵌套指针、函数名指针、`int *p` 参数标注；`POINTER`/`<pointer to X>`/身份相等；未定义取地址与非指针读/写错误；指针指向 traveller 的历史细节见 BACKEND 已知限制） | ✅ | `TestCBackendPointerExample`、`TestAOTParityPointerCBEExample`（`examples/cbe/pointer.chpp` 三端逐字节一致）、`TestPointer`、`TestPointerErrors`、`TestLowerPointerExpressions` |
| 类型标注 `int/float/string/bool/array/dict/big int/big float/any`（含隐式转换、零值声明 `make int x`；`any` 不做类型检查） | ✅ | `TestAOTParityDictTypesMethods`、`TestAOTParityBigNumbers`、`TestAOTParityStreamInput`、`TestAOTParityLooseTypesAndIndexAssign`（白名单外类型名如 let money x=1 / make custom v=5 同样允许，解释器不校验未知类型，AOT 透传 env.types 不做强制检查） |
| `let` 变量重新声明（同环境覆盖） | ✅ | Go 赋值 |
| 未声明直接赋值在当前 env 隐式创建变量（解释器 `evalAssignTarget` 找不到绑定时 `env.Set`：顶层 `x = 5`、函数内 `y = 7`、匿名闭包/方法/嵌套函数、for 循环体 loopEnv、catch 块 catchEnv、if/while 块共享外层 env；首次赋值不记历史、后续赋值记历史与 rollback；显式 let 覆盖并重置历史；赋值前读取/未定义复合赋值报 identifier not found 可 catch；循环/捕捉块结束后不可见；已有外层变量仍更新外层；可遮蔽内置名） | ✅ | `TestAOTParityImplicitVariables`（examples/aot_implicit_var_demo.chpp）；实现：扫描普通 `=` 标识符目标，新名字按作用域定义为隐式变量（`implicitGo`），读取走 `aotEnvReadDual`，赋值走 `aotEnvAssignAuto`（已有绑定 Set；无绑定在当前 env 新建绑定、不记历史）；for/catch 不给隐式变量预绑定；普通局部变量赋值仍走原快路径；CBE已支持（`TestCBackendImplicitVarsExample`、`TestCBackendAOTImplicitVarDemo`、`TestAOTParityImplicitVarsCBEExample`；CBE已支持（`TestCBackendImplicitVarsExample`、`TestCBackendAOTImplicitVarDemo`、`TestAOTParityImplicitVarsCBEExample`；CBE支持隐式遮蔽普通内置函数名，支持时间旅行 API 与 prints 的隐式赋值，支持 start/close/startTime/inputs 与 map/filter/forEach/reduce/find/sort 的隐式赋值与 HOF 回退；仅带参数类型标注的顶层函数名赋值仍编译期带行号拒绝，见 `TestCBackendRejectsTypedFunctionAssignment`） |
| 普通内置函数名的隐式遮蔽（未声明直接赋值 `len = ...` 等；赋值前读取/调用回退内置函数值，首次赋值后使用变量值；函数/闭包共享同一隐式 cell；赋值后非函数调用报 `not a function: T`；`print` 等内置函数值保存/调用；求值器特殊全局名支持 mark/restore/diff/withSnapshot/Timeline/prints 的隐式赋值， start/close/startTime/inputs 与 map/filter/forEach/reduce/find/sort 也已支持（HOF 调用在绑定未定义时回退，赋值后调用绑定值；`TestCBackendImplicitSpecialGlobalsExample`、`TestAOTParityImplicitSpecialGlobalsCBEExample`、`TestCBackendHofLetShadowExample`、`TestAOTParityHofLetShadowCBEExample`）） | ✅ | `TestCBackendImplicitBuiltinShadowExample`、`TestAOTParityImplicitBuiltinShadow`（`examples/cbe/implicit_builtin_shadow.chpp` 三端逐字节一致）、`ir` 的 `TestLowerImplicitBuiltinShadow`；CBE `ShadowedIdent` + `rt_cell_get_or_builtin`；AOT 顶层/隐式局部普通内置读取走 `aotEnvReadOr(..., aotBuiltinValue(...))`，带参调用 `aotCall(aotEnvReadOr(...), args...)`，并补 `assert/assertEq/assertThrows` 内置值 |
| 求值器特殊全局名的隐式赋值（mark/restore/diff/withSnapshot/Timeline/prints 与补齐的 start/close/startTime/inputs、map/filter/forEach/reduce/find/sort 未声明直接赋值；赋值前读取/复合赋值报 identifier not found，赋值后读取同名变量；时间旅行 API 命名调用仍无条件特殊拦截，prints 在独立 CLI 按普通变量调用；HOF 名调用在绑定未定义时回退特殊形式，首次赋值后调用绑定值；带参数类型标注的顶层函数名赋值（CBE支持；同名重载仍拒绝）） | ✅ | CBE补齐 + AOT 修正（withSnapshot/Timeline 拦截提前到实参求值/变量查找之前； HOF 名调用在无绑定时回退 aotBMap/aotBFilter/aotBForEach/aotBReduce/aotBFind/aotBSort，修复隐式赋值与显式 let 声明前调用差异）：TestCBackendImplicitSpecialShadowExample、TestAOTParityImplicitSpecialShadowCBEExample、TestCBackendImplicitSpecialGlobalsExample、TestAOTParityImplicitSpecialGlobalsCBEExample、TestCBackendHofLetShadowExample、TestAOTParityHofLetShadowCBEExample、ir 的 TestLowerImplicitSpecialShadow、TestLowerImplicitSpecialGlobalsAndHofFallback |
| 未定义标识符（从未在任何作用域绑定/内置）读取与调用的运行时错误（解释器 `evalIdentifier` → identifier not found；AOT 未解析标识符/调用回退运行时 env 查询 `aotEnvReadDual`/`aotEnvOverCall`，可被 try/catch，未捕获含行号与调用栈/CLI 尾行；未解析 callee 先报错再求值实参，普通非函数变量调用先求值实参后报 not a function） | ✅ | `TestAOTParityImplicitVariables`（第 13 节 catch）、`TestAOTParityUnknownIdentifierErrors`（read / call / local_out_of_scope 未捕获完整输出对比）；CBE补齐（`UnknownIdent`）；AOT补齐 `aotEnvOverCallChecked`/`aotEnvCallDualChecked`（先确认 callee 可解析再求值实参；未知名走 `aotUnknownIdent`，含 thisMemberHint）；`TestAOTParityUnknownCallEvalOrder`、`TestCBackendUnknownCallEvalOrderExample` |
| 类方法漏写 `this.` 的未知标识符提示（解释器 `thisMemberHint`：最近 `this` 绑定为实例时，按实例实际类的自身字段/方法给出 `identifier not found: X（类 C 的字段，这里要写 this.X）` / `…的方法，这里要写 this.X()）`；方法内闭包/嵌套函数、动态新增字段、同名隐式局部均覆盖，非实例/非成员保持通用错误） | ✅ | `TestCBackendThisMemberHintExample`、`TestAOTParityThisMemberHint`（`examples/cbe/this_hint.chpp` 三端逐字节一致）、`TestLowerUnknownIdentThisHint`；CBE `UnknownIdent.ThisVar` + `rt_this_unknown_hint`，AOT `aotUnknownIdent` + 方法 env `this`/`super` 绑定；AOT 未知函数调用带实参时仍先求值实参 |
| 函数/闭包/方法/for 循环体/catch 块内局部 `let`/`const`/`import`/嵌套命名函数声明语句的执行时机（声明前读取：沿 env.parent 作用域链找外层绑定，找不到报 `identifier not found` 可 catch；声明前普通赋值：外层已有绑定则更新外层，否则在当前 env 新建并立即标记生效；声明前复合赋值先求值 RHS 再读旧值；声明执行后走 Go 局部变量快路径；if/while 共享 env 条件声明、for 每轮 loopEnv 重置、闭包捕获声明前后、内置函数值/调用的遮蔽回退） | ✅ | `TestAOTParityLocalLetDeclarationTiming`（examples/aot_local_let_timing_demo.chpp）；实现：局部声明变量生成运行时定义标志 `localDefFlags`，读取/赋值按标志分派，env 新增 `parent` 指针，`aotEnvReadDual`/`aotEnvReadSoft`/`aotEnvCallDual`/`aotEnvAssignLocal` 沿作用域链回退 |
| 给顶层函数名直接赋值（解释器 `fn f(x) {...}; f = 5` 更新普通绑定并保留重载表：赋值后普通函数调用报 `not a function`，带类型标注的重载调用仍按 overloads 分派；函数内赋值更新全局/定义前赋值、被覆盖值读取、复合赋值先求值 RHS 再读旧值报错） | ✅ | `TestAOTParityTopLevelFunctionAssignment`（examples/aot_fn_assign_demo.chpp）；CBE支持带参数类型标注顶层函数名赋值（`examples/cbe/typed_function_assign.chpp`、`TestCBackendTypedFunctionAssignExample`、`TestAOTParityTypedFunctionAssignCBEExample`；同名带类型顶层函数重载仍编译期拒绝 `TestCBackendRejectsFunctionOverload`）；实现：`collectAssignedFuncs` 禁用被赋值顶层函数的 `topSimple` 直调快路径，`emitAssign` 走 `aotEnvAssignName` 沿 env.parent 更新已有普通绑定或在当前 env 新建 cell |
| `const` 只读约束（重复赋值报错 `cannot reassign to constant: X`，可被 catch） | ✅ | `TestAOTParityTimeTravel`；CBE已支持（`examples/cbe/const_assign.chpp`、`TestCBackendConstAssignExample`、`TestAOTParityConstAssignCBEExample`，`examples/aot_time_travel_demo.chpp` 的 `TestCBackendTimeTravelDemoExample`、`TestAOTParityTimeTravelCBEExample`）；运行时检查先于类型转换，import 覆盖 const 后保留只读标记 |
| `traveller` 变量声明（`let/make traveller ...`，含 `traveller int`/`traveller dict`）与 traveller 值 | ✅ | `TestAOTParityTimeTravel`；按变量登记历史栈（上限 100 步） |
| 算术 `+ - * / % **` | ✅ | 语义对齐（int/float/string/bool 混合规则） |
| 数组二元运算（`[a] + [b]` 拼接为新数组、`+=` 同样拼接；`==` 身份比较；两操作数均为数组时 `!=`/算术/比较运算符报 `数组不支持 X 运算`；`HASH + HASH` 保持 `type mismatch`） | ✅ | `TestAOTParityArrayOperators` |
| 比较 `< <= > >= == !=` | ✅ | |
| 逻辑 `&& \|\| and or !`、一元 `-` | ✅ | 不短路、真值规则对齐解释器 |
| 流运算符 `<<`（`prints <<` / `cout <<`，链式、`endl`、`flush`，需先 `import "stream"`；未导入/左操作数非法/形式错误的文案对齐） | ✅ | `TestAOTParityTestStream` |
| 流运算符 `>>`（`inputs >> 变量`，需先 `import "stream"`；运行时按 `env` 中变量类型约束读取一行：int（TrimSpace 后 ParseInt，错误 `期望整数，收到 ...`）/ float（`期望小数`）/ bool（true/1/yes）/ 其余按原始字符串；`let` 无标注时按运行时初值推断类型（int/float/string/bool），`any`/array 无类型；未导入 / 右操作数非变量 / 未声明 / 无类型 / 解析失败的文案逐条对齐；输入走共享的按行读取器） | ✅ | `TestAOTParityStreamInput`（含 stdin 注入、推断类型、函数内变量、未导入与无类型报错） |
| 运算符重载（类方法 `fn operator+(other)` 等：+ - * / % < <= > >=；左操作数为实例且方法存在时在二元运算兜底分支调用，this=左操作数、首参=右操作数，不做参数个数/类型检查与隐式转换，继承链查找；匹配解释器行为：实例方法返回类型标注不强制执行，`==`/`!=`/`&&`/`||` 走原生相等/逻辑，不触发重载；`**` 方法名解析器不支持） | ✅ | `TestAOTParityOperatorOverload`；CBE已支持（`examples/cbe/operator_overload.chpp`、`TestCBackendOperatorOverloadExample`、`TestAOTParityOperatorOverloadCBEExample`） |
| `if/else if/else` | ✅ | |
| `while` | ✅ | 含 `else` 分支 |
| `for x in range(...)` | ✅ | 快照语义对齐 |
| `for x in 数组 / 字符串 / 字典键` | ✅ | `aotSeqSnapshot` |
| `for` / `while` 的 `else` 分支 | ✅ | `TestAOTParityBuiltinsSlicesLoops`：自然结束（含零次）执行 else；break / return 跳过 |
| `break` / `continue` | ✅ | |
| 顶层命名 `fn` 声明与递归 | ✅ | |
| 匿名函数 / 嵌套命名函数 / 闭包（含闭包捕获、变量递归） | ✅ | `TestAOTParityClosures`（examples/aot_closures_demo.chpp）；按 Go 词法捕获，循环体内的闭包每轮独立 |
| 表达式位置的命名函数（`let f = fn g(n) {...}`、`print(fn g(){...})`、调用实参）：求值时生成闭包、把 g 绑定到当前 env（`aotEnvDefine`）并返回闭包；支持递归（闭包捕获 Go 变量 g，调用时取最新绑定，对齐解释器动态查找）、后续按 g 引用、参数类型标注与错误文案、函数内局部定义、共享外层变量；单签名 typed 命名函数表达式行为与解释器一致（多同名嵌套重载仍见顶层重载行说明） | ✅ | `TestAOTParityNamedFuncExpr`；CBE已支持（`examples/cbe/named_func_expr.chpp`、`TestCBackendNamedFuncExprExample`、`TestCBackendAOTNamedFuncExprExample`） |
| 函数隐式返回值（最后一条为表达式语句 / if / try / match / transaction / 赋值时返回其值；while/for 结束一律 `_res = nil`，自然结束且有 else 时返回 else 分支最后值；break 也返回 nil；顶层与函数内一致） | ✅ | `TestAOTParityImplicitReturns` |
| 函数 `else` 分支（`fn f() {...} else {...}`） | ✅ | `TestAOTParityClosures`、`TestAOTParityFunctionElseErrorsCBEExample`（函数体执行完后运行，含提前 return 与函数体抛错；返回值不受影响；else 的 return/throw/运行时错误/控制信号全部被忽略，函数体原始错误原样保留） |
| 类方法的参数类型提示（`fn m(int a)` / `fn init(T v)`，隐式转换；实例方法调用不检查个数/类型、`C.m` 调用检查，对齐解释器） | ✅ | `TestAOTParityClasses`（examples/aot_class_demo.chpp） |
| 普通函数 / 闭包的参数类型标注（`fn f(int a, string s)`：隐式转换 + 类型检查，错误文案对齐 `checkFunctionArgs`；`C.m` 与函数直接调用检查，实例方法调用不检查） | ✅ | `TestAOTParityTypedTransaction` |
| 函数返回类型标注、C 风格 typed 函数（`int add(int a, int b) { ... }`：返回出口 `aotFuncResultCheck` 隐式转换 + 类型检查，`void` 不允许非 nil 返回值，`any` 跳过检查；显式 return / try 内 return / 循环内 return / 末尾隐式返回值均覆盖，错误文案对齐 `applyFunction`） | ✅ | `TestAOTParityReturnTypes` |
| 顶层函数重载（有类型标注参数的同名 `fn` 定义按签名登记，同签名后者覆盖；普通绑定 = 最后一次无类型标注定义，否则最早的有类型标注定义；顶层环境调用按「精确类型 > 可隐式转换（int→float 等）> 全 any 签名 > 普通绑定兜底」分派；函数/闭包/方法/for/catch 内部环境看不到重载表，走普通绑定并做参数隐式转换与检查，对齐解释器 `env.HasOverloads` 只查当前 env） | ✅ | `TestAOTParityFunctionOverloads`（嵌套/方法环境的重载不可见、普通绑定覆盖、错误文案均对比） |
| 嵌套函数重载（函数/闭包/方法体内带类型标注参数的命名函数定义：注册进当前 env.overloads，同签名后者覆盖，普通绑定只在无绑定时写入；函数 env 内调用走 `aotEnvOverCall`：精确 > 可隐式转换 > 全 any > 普通绑定；支持 fn/C 风格语句与 if/while/try/block 内定义、for 循环体每轮独立 env 的重载表、表达式位置 `let f = fn pick(int a) {...}`（注册重载并返回新闭包）、与语句形式混合） | ✅ | `TestAOTParityNestedOverloads`、`TestAOTParityNestedOverloadsLoop` |
| 泛型类（`class Box<T>`、`new Box<int>(5)`：参数类型提示替换、init 参数推断字段类型、错误文案） | ✅ | `TestAOTParityClasses` |
| 泛型函数（`fn id<T>(x)`：解释器忽略 TypeParams，AOT 同样忽略） | ✅ | `TestAOTParityTypedTransaction` |
| 函数参数个数不匹配（运行时错误，参数先求值，可被 catch） | ✅ | `TestAOTParityTypedTransaction` |
| 把函数当值传递 / 调用变量里的函数（命名函数、匿名函数、内置函数值） | ✅ | `TestAOTParityClosures`；内置函数值 type 为 BUILTIN、Inspect 为 builtin function；`sort`/`map` 等求值器特判名字不能当值（与解释器一致） |
| 类 `class` / 继承 / 方法 / `this` / `super`（含 `super` 属性赋值）/ 接口 `interface`（含 `extends` 单/多父接口继承）/ implements 检查 / 继承环检测 / 泛型类特化 | ✅ | `TestAOTParityClasses`（examples/aot_class_demo.chpp）；方法 else、绑定方法值、未绑定 `C.m`、方法参数类型提示；接口继承 `TestAOTParityInterfaceInheritanceCBEExample`、`TestAOTParityInterfaceMultiParentCBEExample`；super 属性赋值 `TestAOTParitySuperPropertyAssignCBEExample` |
| 实例属性访问、实例方法调用、字段赋值/复合赋值、字段上的可调用值 | ✅ | `TestAOTParityClasses` |
| `new` 实例化、直接 `C(args)` 构造、`new C<T>(args)` | ✅ | `TestAOTParityClasses` |
| 未捕获运行错误的行号与调用栈（输出 `ERROR: msg (line N)` + 从内到外的 `at fn() line 定义行` + CLI 尾行 `error: runtime error`；语句级行号近似；方法调用不压帧；`throw` 不补行号；`start()` 任务错误对象见下方一行） | ✅ | `TestAOTParityErrorStacks`（examples/aot_error_cases/error_stack_demo.chpp） |
| `try/catch/finally`、`throw`（含运行时错误可被 catch、catch 变量、finally 覆盖/忽略 return、嵌套） | ✅ | `TestAOTParityTryThrowMatch`（examples/aot_try_match_demo.chpp）；catch 分支 let 归 catchEnv 独立作用域 |
| `match` 语句形式（case 顺序求值、default、分支内 return/break/continue） | ✅ | `TestAOTParityTryThrowMatch` |
| `match` 表达式形式（作值/条件/参数；分支内 `let`/`const` 在当前 env 定义并保留到 match 之后，支持嵌套 match、函数内分支、循环内每轮定义、分支值作为结果） | ✅ | `TestAOTParityMatchExprDecls`、`TestAOTParityTryThrowMatch` |
| `match` 表达式分支内的 `return`/`break`/`continue`（产出 `RETURN_VALUE`/`BREAK`/`CONTINUE` 值对象，分支以该值立即结束；`return` 包装使函数隐式返回值在边界解一层 ReturnValue、显式 `return x` 的包装与边界解包互相抵消；`break`/`continue` 在 match 内不打断外层循环，目标循环在 match 内部时仍正常跳出/继续；嵌套函数体不继承该模式） | ✅ | `TestAOTParityMatchExprEscapes`、`TestAOTParityMatchExprEscapesCBE`、`TestCBackendMatchExprEscapeExample`（CBE 补齐；`examples/cbe/match_expr_escape.chpp` 三端一致） |
| `objectsEqual` 严格相等（match、`indexOf`/`contains`/`unique` 等类型严格相等，int 与 float 不相等） | ✅ | `TestAOTParityTryThrowMatch`（`[1,2].contains(1.0)`、`unique([1, 1.0, 1])`） |
| `transaction`（出错回滚当前 env 变量值，不删快照后新定义的变量、不恢复常量；return/break/continue 穿透不回滚） | ✅ | `TestAOTParityTypedTransaction` |
| `import "json"/"crypto"/"math"/"fs"/"os"`（含 `as` 别名；模块对象/成员/常量/属性与调用） | ✅ | `TestAOTParityModules`（examples/aot_modules/demo.chpp） |
| `export` 语句（`export <表达式>`：求值结果成为语句结果/隐式返回值；`export fn f(...) {...}`：在当前 env 定义命名函数（含 typed 重载注册）；`export {a, b}` 名单仅返回 nil；函数体内 export 同样；对齐 `evalExportStatement` = `Eval(Value, env)`） | ✅ | `TestAOTParityExports` |
| 本地模块文件（`import` 相对/绝对 `.chpp`/`.px`、省略扩展名、目录 `index.chpp`、`as` 别名、嵌套 import 按模块目录解析；模块独立 env 与 init 工厂：每次 import 调用工厂创建独立 env、顶层绑定与函数闭包，二次/函数内重复 import 状态独立；成员读取/调用走 env 活绑定；`Module.Name = filepath.Base(import 字符串)`、type MODULE、Inspect `<module 名>`；缺失成员 `module NAME has no member: X`；函数值导出、模块顶层代码每次 import 执行；本地文件优先于内置模块；编译期循环 import 报 circular import detected） | ✅ | `TestAOTParityLocalModules`（examples/aot_local_modules/main.chpp）、`TestAOTParityLocalModuleReimport`（examples/aot_module_reimport/main.chpp，顶层重复/函数内重复/嵌套模块 import 状态独立 + 模块递归函数） |
| 第三方包 import（`~/.chronos/packages`：`<modPath>` 原路径、目录 `index.chpp`/`index.px`、`manifest.json` 的 `main`、子路径 `mypkg/sub`（`+.chpp`）；导入优先级 本地文件 → 内置模块 → 第三方包；`as` 别名；包模块对象语义同本地模块） | ✅ | `TestAOTParityPackageModules`（示例 `examples/aot_package_cases/`，测试把 `packages/` 复制到临时 HOME 下） |
| 数组：下标读（含负索引）、下标写、长度 | ✅ | 越界读返回 nil、越界写报错，与解释器一致 |
| 数组/字符串切片表达式 `a[low:upper]` | ✅ | `TestAOTParityBuiltinsSlicesLoops`（负索引、缺省边界、越界收敛）。切片赋值按解释器语义：`a[low:upper] = v` 按低界当普通下标赋值（上界忽略且不求值）、`a[:] = v` / `a[:] += v` 报 `array index must be integer`；`TestAOTParitySliceAssignSemantics` |
| 下标复合赋值（`a[0] += 5` / `-=` / `*=` / `/=` / `%=`、`h["k"] += 4`、切片下界复合赋值；对象与下标各求值一次（先求值 RHS，再求值目标对象与下标，统一），读取旧值→运算→写回；旧值读取改用 `aotIndexGetAssign` 对齐 `evalAssignTarget`：数组要求整数、负下标/越界 `index out of bounds`、哈希键错误 `unusable as hash key`（无类型后缀）、字符串/非数组 `index assignment not supported on T`；`aotIndexSet` 哈希键错误同步去掉类型后缀） | ✅ | `TestAOTParityLooseTypesAndIndexAssign`、`TestAOTParitySliceAssignSemantics` |
| 局部变量/参数/循环变量/catch 变量/嵌套函数声明与用户顶层函数同名（遮蔽函数名；标识符解析优先当前作用域变量，调用走 `aotCall`；函数内 let 局部、参数、for 变量、catch 变量、嵌套函数同名、闭包内局部均对齐） | ✅ | `TestAOTParityFuncNameShadow` |
| 顶层 `let`/`const` 变量与用户顶层函数同名（含带类型标注的重载）：普通绑定与重载表分离，共用全局变量槽与顶层 env 活绑定；带类型标注的顶层函数语句注册进 `env.overloads` 且仅在无普通绑定时绑定函数值（`aotEnvDefOverload`），无类型定义无条件覆盖普通绑定为该次定义的闭包；顶层重载调用走运行时 `env.overloads` 分派（精确 > 可隐式转换 > any > 普通绑定，`aotEnvOverCall`），值读取/未命中调用走当前普通绑定（`aotEnvReadDual`/`aotEnvCallDual`）；函数/闭包/循环内部环境只看普通绑定；声明顺序任意（let 先/后、多类型重载 + 变量、let + 重载 + 无类型定义、const 同名均对齐） | ✅ | `TestAOTParityTopLetFnShadow`、`TestAOTParityTopFunctionBindings`（examples/aot_top_binding_demo.chpp） |
| 顶层函数普通绑定按执行顺序生效 / 重复定义中间调用 / 值读取当前定义（无类型定义覆盖普通绑定；类型重载表保留并优先；`fn f(int x)` 后 `fn f(z)` 混合顺序下值与调用均对齐） | ✅ | `TestAOTParityTopFunctionBindings`（demo 第 5、6 节） |
| 顶层函数与变量的前向引用（定义/声明语句执行前调用或读值报 `identifier not found`，可被 catch；函数/闭包体内按调用时刻绑定状态解析；单一定义无类型简单函数走定义标志 + 直调包装快路径；顶层 let/const/import 变量读值走 mainEnv 活绑定） | ✅ | `TestAOTParityTopFunctionBindings`（demo 第 8、9 节）、`TestAOTParityTopForwardErrors`（未捕获错误完整输出对比：top_call / top_value / nested_caller / top_var） |
| 变量赋值类型约束（显式标注或 let 初值推断的 env.types：赋值前 `aotCheckType` 隐式转换 int/float/string/big 等并校验，错误 `type mismatch: declared X, got Y`，失败不改原值） | ✅ | `TestAOTParityTopLetFnShadow`、`TestAOTParityTypedTransaction` |
| 变量/参数/循环变量/catch 变量与内置函数同名（遮蔽内置；含求值器特判名 sort/map/filter/forEach/reduce/find/start/close/startTime/mark/restore/diff/withSnapshot/Timeline 等；标识符解析优先当前作用域变量，调用走 aotCall，未被遮蔽的内置仍可用） | ✅ | `TestAOTParityShadowBuiltins` |
| 字符串：下标（rune）、`+`、与数字拼接、`* int`、比较 | ✅ | |
| 字典：下标读（缺省 nil）、下标写、`len`、`for k in d` | ✅ | |
| 字典键类型/哈希算法（INTEGER/FLOAT/STRING/BOOLEAN，与解释器一致） | ✅ | `aotHashKeyOf` 镜像 object.HashKey |
| 字典 / 数组 `Inspect` 格式（打印形式） | ✅ | 元素顺序按 Go map 随机，解释器同样随机 |
| `bool(x)` / `!` / `if` 真值规则（0 为真、空字符串为真） | ✅ | 与解释器 isTruthy/logicalTruthy 对齐 |
| 环境作用域：块与函数同一 env、for 循环每轮 loopEnv | ✅ | 循环体 let 在 Go 每轮重新声明 |
| 变量历史栈 / `hp.rollback()`（环境级 `x.rollback()`，普通变量每次赋值记历史，上限 100 步） | ✅ | `TestAOTParityTimeTravel`（错误文案 `cannot rollback x: no previous value`） |
| `withSnapshot(fn)` | ✅ | `TestAOTParityTimeTravel`（回调成功/抛错都恢复；数组按解释器语义只截断长度，字典全量恢复；回调返回值保留）；CBE已支持（`examples/cbe/time_snapshot.chpp`、`TestCBackendWithSnapshotTimelineExample`、`TestAOTParityWithSnapshotTimelineCBEExample`），含回调抛错恢复重抛、回调表达式求值抛错不恢复、参数个数错误不求值实参 |
| `x.rollback() / x.history() / x.at(n) / x.changes() / x.step() / x.reset()` | ✅ | `TestAOTParityTimeTravel`（属性 `.current/.value/.history/.changes/.step` 与字典属性代理也支持）；CBE 已支持（`examples/cbe/traveller.chpp`、`TestCBackendTravellerHistoryExample`、`TestCBackendTravellerArgOrderExample`、`TestAOTParityTravellerCBEExample`）；注意 `.changes()` 方法返回 `{from,to}` 哈希数组，而 `.changes` 属性返回 `[old,new]` 二维数组（AOT 已修正）；AOT 已对齐特殊方法实参求值顺序（`rollback` 有参、`at` 参数个数错误、`history/changes/step/reset` 忽略实参均不先求值；`TestAOTParityTravellerArgOrderCBEExample`）；CBE 已支持 `mark/restore/diff`、`withSnapshot`、`Timeline`（见下列各行）；`start()/close()/startTime()` 已接入 CBE（任务错误为 ERROR 值对象、嵌套 start 内联，见 `docs/BACKEND.md`） |
| `timeline.commit()` / `undo()` | ✅ | `TestAOTParityTimeTravel`（`Timeline(target)` 构造）；CBE已支持并覆盖数组/字典快照、空栈/带参/未知方法错误与 `type`/`str`；AOT补齐 `Timeline`/`Mark` 身份相等（`tl == tl` 为 true、两个不同 `Timeline` 不相等） |
| `mark()` / `mark(name)` / `restore(mark)` / `diff(mark)`（当前 env 变量快照，含函数绑定） | ✅ | `TestAOTParityTimeTravel`（`MARK` 类型、`<mark name>` Inspect）；CBE已支持（`examples/cbe/mark_restore_diff.chpp`、`TestCBackendMarkRestoreDiffExample`、`TestAOTParityMarkRestoreDiffCBEExample`），覆盖顶层函数计数、函数参数/闭包环境、mark 后新增变量/函数、恢复不改历史；同时修正 AOT 实参求值顺序（mark 只求值首个名称实参且忽略多余实参；restore/diff 参数个数错误时不求值实参）；CBE 限制：跨运行时环境不创建新绑定、快照不含 const、默认无参 mark 名称文本不同 |
| `start()` 任务（函数参数、调用表达式参数延迟求值、结果数组按传入顺序、任务独立输出缓冲按任务顺序整段刷出、任务内 `prints(...)` 无换行、每任务 `else`、`start(...) else`、参数错误/嵌套 start 文案；任务用共享 GIL（互斥锁）+ `while`/`for` 每 1000 轮让出 + `sleep` 让出（醒来恢复任务输出/取消上下文） | ✅ | `TestAOTParityStartTasks`；其它阻塞内建（requests/fs/process 等）暂不让出 GIL，wall-clock 并行度小于解释器；任务内抛错以 ERROR 值放进结果数组（Inspect 含任务出错行号与调用栈；错误值传播语义见下一行）；CBE 已实现同样的任务/取消/输出缓冲语义（`TestCBackendStartTasksExample`、`TestCBackendCloseCancelExample`、`TestCBackendTaskErrorValuesExample`），任务错误为 ERROR 值对象、嵌套 start 内联 |
| `start()` 任务错误对象（值传播语义：结果数组中的 ERROR 值在被下标取出 / `let` 赋值 / `type`/`print`/`str`/`len` / 传入函数调用时继续传播，保留任务出错行号与调用栈；`try/catch` 只取消息；`str(r)`/`print(r)` 整个数组显示元素完整 Error.Inspect；`for` 迭代变量用于 `print`/调用时传播、未使用不传播；错误对象 type=ERROR；未知崩溃 `start(): 任务 N 崩溃: ...`；错误值作为二元算术操作数等非常规路径未逐一覆盖） | ✅ | `TestAOTParityTaskErrorValues`；CBE 尚未实现 ERROR 值对象传播（任务失败时结果数组元素为字符串） |
| `close(fn)` 取消运行中任务（`while`/`for` 循环内响应取消标志：循环返回 CANCELED 值、跳过 else、后续语句继续；close 返回 1/0；`close()` 无参/多参、非函数参数错误文案对齐；任务 else 仍执行） | ✅ | `TestAOTParityCloseCancel` |
| 其它顶层语法盘点 | ✅ | parser 顶层语句：Let / Const / Return / Expression(含 fn / if / while / for / match / 赋值等) / Block / Break / Continue / Transaction / Import / Export / Try / Throw；全部覆盖（切片赋值/下标复合赋值见数组行与下行） |

## 2. 内置函数

| 内置 | 状态 |
|---|---|
| `print` `println` `str` `string` `int` `float` `bool` `type` `len` `abs` `min` `max` `floor` `ceil` `round` `sqrt` `pow` `push` `pop` `shift` `unshift` `range` `keys` `values` | ✅ |
| `unique` `flatten` `zip` `enumerate` `sum` `product` | ✅ `TestAOTParityBuiltinsSlicesLoops` |
| `random` `sleep` `now` `elapsed` | ✅ `TestAOTParityBuiltinsSlicesLoops`、`TestAOTParityTimeWinCBEExample`（CBE Windows `now()` 亚秒、`sleep` 真正挂起） |
| `input` `inputInt` `inputFloat` | ✅ `TestAOTInputBuiltins`（提示语、读行、类型） |
| `sort(arr)` 单参数（数字升序，其它按 Inspect 字符串比较） | ✅ `TestAOTParityBuiltinsSlicesLoops` |
| `sort(arr, cmp)` 比较器 | ✅ `TestAOTParityClosures` |
| `map` `filter` `forEach` `reduce` `find`（全局函数形式，evalCall 特判） | ✅ `TestAOTParityClosures` |
| `assert` / `assertEq` / `assertThrows` 内置（断言失败报错、可被 catch，文案对齐） | ✅ | `TestAOTParityTestStream` |
| `prints(...)` 函数调用形式（仅 `start()` 任务输出缓冲内有效，无换行；任务外报 identifier not found: prints） | ✅ | `TestAOTParityStartTasks` |
| `withSnapshot` `mark` `restore` `diff` `Timeline`（evalCall 特判） | ✅ `TestAOTParityTimeTravel` |
| `start`（evalCall 特判） | ✅ | `TestAOTParityStartTasks` |
| `startTime()` / `startTime(n)`（最近一次 start 总耗时与第 n 个任务耗时，参数/越界错误文案对齐） | ✅ | `TestAOTParityStartTasks` |
| `close`（evalCall 特判：取消运行中任务） | ✅ | `TestAOTParityCloseCancel` |
| 其他内置（以 interpreter/builtins.go 为准） | ✅ 全部覆盖（builtins.go 30 个全局内置已全支持） |

## 3. 内置方法

| 方法 | 状态 |
|---|---|
| string：`length upper lower trim contains split replace slice indexOf concat reverse join` | ✅ 全部 |
| array：`length push pop shift unshift insert removeAt indexOf contains slice concat clear join reverse` | ✅ 全部（Go 语义对齐解释器，包括负索引行为差异） |
| array 高阶方法：`map filter forEach reduce find` | ✅ `TestAOTParityClosures` |
| hash：`length keys values has remove get` | ✅ 全部 |
| traveller 的方法（rollback/history/at/changes/step/reset）、timeline 的 commit/undo | ✅ `TestAOTParityTimeTravel`、`TestAOTParityTravellerArgOrderCBEExample` |
| 用户类方法（实例方法/绑定方法值/未绑定类方法/super 方法） | ✅ `TestAOTParityClasses` |
| UI 元素方法（update/set/id、错误文案） | ✅ | `TestAOTParityUIModule` |
| FFI 的方法（`lib.call`/`lib.declare`/`lib.symbols`，非法方法 `ffi lib 不支持方法 X`） | ✅ Windows/Linux | `TestAOTParityFFIModuleWindows`、`TestAOTParityFFIModuleUnix` |

## 4. 标准库模块（import）

| 模块 | 状态 | 说明 |
|---|---|---|
| `json`（parse/stringify/pretty/valid） | ✅ | `TestAOTParityModules`（对齐 objectToGo/goToObject） |
| `crypto`（md5/sha1/sha256/sha512/hmacSha256/base64*/hex*/randomBytes） | ✅ | `TestAOTParityModules` |
| `fs`（read/write/append/exists/isDir/size/list/mkdir/remove/rename/join/base/dir/ext/abs） | ✅ | `TestAOTParityModules` |
| `os`（readFile/writeFile/appendFile/readBinary/writeBinary/exists/remove/mkdir/listDir/join/abs/basename/dirname/getenv/setenv/cwd/chdir/run/exec） | ✅ | `TestAOTParityModules`；CBE补齐 `os.run`/`os.exec`（`TestCBackendOsRunExecExample`、`TestAOTParityOsRunExecCBEExample`） |
| `math`（sqrt/floor/ceil/sin/cos/tan/asin/acos/atan/log/log2/log10/exp/abs/pow/round/min/max/random/randInt + PI/E/inf） | ✅ | `TestAOTParityModules` |
| `requests`（`get`/`post`（哈希→JSON + Content-Type、字符串、自定义头）/`put`/`delete`/`head`/`getJson`/`download`（写文件返回字节数）/`quote`；响应哈希 status/ok/text/url/headers（小写键）；默认 UA `Chronospp/1.0`；30s 超时；`无关参数内建错误文案对齐`） | ✅ | `TestAOTParityRequests`（进程内 httptest 本地服务器，含 404 / 缺参 / 无效 URL / 二进制下载） |
| `stream`（模块占位 `__stream_loaded__` + `prints <<` / `cout <<` / `endl` / `flush` / `inputs >> 变量`） | ✅ | `TestAOTParityTestStream`、`TestAOTParityStreamInput` |
| `process`（Windows：`find`/`list`/`maps`/`readBytes`/`writeBytes`/`readInt`/`writeInt`/`readFloat`/`writeFloat`/`scanInt`；Toolhelp32 快照、OpenProcess/ReadProcessMemory/WriteProcessMemory/VirtualQueryEx，参数校验与错误文案对齐；AOT 生成 aot_process_windows.go 平台文件由 cmdAOT 写出） | ✅ Windows | `TestAOTParityProcessModule` |
| `process`（Linux：`find`/`list` 读 `/proc/*/comm`、`maps` 解析 `/proc/pid/maps`、`readBytes`/`writeBytes`/`readInt`/`writeInt`/`readFloat`/`writeFloat` 经 `/proc/pid/mem` 回退 process_vm_readv/writev 系统调用（按 amd64/arm64/386/arm 架构号）、`scanInt` 扫描 rw 区 1MB 分块上限 10001 条；参数校验与错误文案对齐） | ✅ Linux | `TestAOTParityProcessModule`（Windows/Linux 运行；其它 Unix 平台对齐解释器报「暂不支持当前系统」） |
| `test`（`test.run(name, fn)` 校验参数后跳过执行、`test.skip(name)` 返回 nil；AOT 产物不在 chpp test 运行器上下文里，`chpp test` 是 CLI 能力） | ✅ | `TestAOTParityTestStream` |
| `ui`（`reset`/`title`/`text`/`button`/`input`/`checkbox`/`slider`/`select`/`list`/`progress`/`image`/`row`/`card`/`show`/`html`；元素 ID 与回调 ID 共用 Seq；元素方法 `update`/`set`/`id`；type=UI_ELEMENT、Inspect `<ui tag id=eN>`；完整 HTML 渲染（内联 CSS/JS）与解释器逐字节一致；回调只登记 ID，宿主触发回调不是 CLI 能力） | ✅ | `TestAOTParityUIModule`、`TestCBackendUIModuleExample`（`examples/aot_ui_demo.chpp` 三端逐字节一致；CBE已补齐 `RT_UI`/UI 运行时与渲染；`aotCompareScript`/`cbeCompareScript` 先 `interpreter.ResetUI()` 避免进程内 UI 状态跨测试残留，`TestAOTParityUIModule -count=3` 稳定通过） |
| `server`（`get`/`post`/`put`/`delete`/`route`/`getx`/`postx`/`putx`/`deletex` 路由注册与覆盖规则、`:param` 路径匹配、`routes()`、`listen(port)`、`serve(port, dir)` 静态目录；请求上下文 method/path/query/headers(小写)/params/body(1MB 上限)；响应 hash {status, headers, body}（字符串 text/plain、其它 JSON）、非 hash 走 text/plain、nil→200 空、handler 出错→500 `ERROR: msg`；请求处理串行（互斥锁，对齐 GIL 语义）） | ✅ | 路由注册/参数校验离线对比：`TestAOTParityServer`；实际 HTTP 行为本机用解释器与 AOT 两个进程逐端点对比（10 个端点 status/Content-Type/body 全一致；500 响应正文对齐解释器 Error.Inspect（ERROR: msg (line N) + 调用栈帧）） |
| `ffi`（Windows：`load`/`ptr`/`str`/`deref`/`alloc`、lib `call`/`declare`/`symbols`、类型 FFI_LIB/FFI_PTR、指针保活、整数 ABI syscall、Windows 浮点注册失败行为、错误文案对齐；AOT 生成 `aot_ffi_windows.go` 平台层） | ✅ Windows | `TestAOTParityFFIModuleWindows`（仅 Windows；Linux/macOS 见下一行 purego 实现） |
| `ffi`（Linux/macOS 真实 FFI：平台层 `aot_ffi_unix.go` 用 purego（Dlopen/Dlsym/SyscallN、1/2 纯浮点参数 RegisterLibFunc 包装、其它回退整数 ABI）；cmdAOT 在 linux/darwin 为生成模块写 go.mod require purego v0.8.3 + go.sum；其它非 Windows 平台报不可用错误） | ✅ Linux（CI 端到端）/ macOS 同路径 | `TestAOTParityFFIModuleUnix`（仅 Linux 运行：libm sqrt/cos/pow、libc strlen、ptr/str/alloc/deref）；本机 Windows 交叉编译检查通过 |

## 5. 非语言 / CLI 特性（不作为必须对齐项）

| 功能 | 说明 |
|---|---|
| `chpp record` / `replay` 确定性回放 | CLI 工具能力，不是语言语义；AOT 暂不需要 |
| `chpp run --profile` / `--debug` | CLI 调试能力；AOT 暂不需要 |
| 解释器 `--version` 等 | 不适用 |
| UI 回调宿主触发（`ui.button`/`input` 等注册的 fn 由宿主 UI 桥调用） | 宿主能力，不是 CLI 语言语义：解释器 CLI 也只在 `ui` 模块里登记回调 ID 并渲染 onclick；AOT 已登记 ID 并渲染相同 HTML |

## 6. 当前剩余项（每轮挑一个）

1. `start()` 任务内其它阻塞内建让出 GIL（requests/fs/process 等，见 start 行说明）
2. 错误值直接作为二元算术操作数等非常规路径（任务错误对象主要传播路径已支持）

> 已完成：闭包/函数值/高阶方法/函数 else、时间旅行与 const 只读、模块 json/crypto/math/fs/os、类/接口/实例/方法/new/this/super/泛型类、函数参数类型标注/泛型函数/transaction/参数个数运行时错误、stream 输出运算符/test 模块/assert 内置、requests 模块、server 模块、C 风格函数返回类型标注、类运算符重载、顶层函数重载、变量/参数遮蔽内置名、stream 的 `inputs >>`、表达式位置的命名函数、函数隐式返回值、局部作用域遮蔽用户函数名、start() 任务 / prints(...) / startTime()、close() 取消与 GIL 协作让出、嵌套函数重载、ui 模块、match 表达式分支内 let/const、export 语句、嵌套函数重载补齐 for 体/表达式位置、match 表达式分支逃逸控制流、数组二元运算/拼接、未捕获错误的行号与调用栈、顶层 let 与顶层函数同名 / 赋值类型约束、本地模块文件、第三方包 import、process 模块 Windows 实现、process 模块 Linux 实现、ffi 模块 Windows 实现、ffi 模块 Unix（purego）实现、start() 任务错误对象值传播、发布前审计补齐：宽松类型标注 / 切片赋值 / 下标复合赋值 / server 500 正文、顶层函数绑定运行时语义：重载+变量同名 / 重复定义 / 前向引用 / 顶层变量声明前读取、未声明直接赋值隐式创建变量 + 未定义标识符运行时错误、局部声明运行时绑定时机 + 给顶层函数名直接赋值、本地模块二次 import 状态独立；自研后端同步修复 AOT 的复合赋值旧值读取与哈希键赋值错误文案（`TestAOTParitySliceAssignSemantics`）

> 每完成一项把它从本表的 ❌/🚧 改成 ✅，并写上测试位置。
>
> 自研后端补充：CBE 同一作用域重复声明（类/接口/局部命名函数/let/const）已对齐，测试 `TestCBackendRedeclareExample`、`TestAOTParityRedeclareCBEExample`。
>
> 自研后端补充：CBE `struct` 已支持（字段零值、方法、泛型、调用构造与重声明），测试 `TestCBackendStructExample`、`TestAOTParityStructCBEExample`。
>
> 自研后端补充：CBE 表达式位置 `class`/`interface` 已支持；AOT 同步修复扫描器漏登记表达式位置类/接口名的问题，测试 `TestCBackendExprClassExample`、`TestAOTParityExprClassCBEExample`；同时更正 `struct Pair<T, U>` 限制记录（原测试误写成单类型参数 `Pair<T>`，多类型参数正常）。
> 自研后端补充：接口继承 `interface B extends A` 三端支持（解析器/解释器/AOT/CBE）；测试 `TestCBackendInterfaceInheritanceExample`、`TestAOTParityInterfaceInheritanceCBEExample`、`TestInterfaceInheritance`、`TestLowerInterfaceExtends`。
>
> 自研后端补充：CBE 支持未声明直接赋值隐式创建变量（当前运行时环境内创建、首次赋值前读取/复合赋值可 catch 的运行时 identifier not found、首次赋值不记历史、显式 let 复用绑定）；完全未声明的标识符读取与函数调用也改为运行时 identifier not found（`UnknownIdent`）；mark 快照按运行时 defined 状态过滤尚未赋值的隐式变量，restore 计数/恢复与 diff 对齐；transaction 回滚不覆盖进入时未定义的隐式变量；AOT 既有隐式变量综合示例 `examples/aot_implicit_var_demo.chpp` 在 CBE 下输出一致；测试 `TestCBackendImplicitVarsExample`、`TestCBackendAOTImplicitVarDemo`、`TestAOTParityImplicitVarsCBEExample`、`TestCBackendRejectsImplicitShadowing`、`TestLowerImplicitVariables`。
>
> 自研后端补充：三端补齐复合赋值 `%=`（`token.MOD_ASSIGN`、lexer `%=`、parser 赋值表达式、解释器 compoundOperator `%`、AOT `aotMod`、CBE lowerer `%=` 路径）；覆盖变量/数组下标/字典下标/实例字段、RHS 先求值、负整数与 float 取模、除零错误可捕获；测试 `TestLexerModuloAssign`、`TestParseModuloAssign`、`TestCompoundModuloAssignment`、`TestCompoundModuloAssignmentByZero`、`TestCBackendCompoundModExample`、`TestAOTParityCompoundMod`（`examples/compound_mod_demo.chpp` 三端逐字节一致）。
>
> 自研后端补充：语句级自增/自减糖 `x++` / `x--` 在共享解析器 `parseExpressionStatement` 合成为 `x += 1` / `x -= 1` 的 `AssignExpression`（目标限变量、数组下标、属性；非 `super`），解释器/AOT/CBE 复用既有复合赋值语义（变量/数组/字典下标/实例字段、`this.n++`、循环、float、字符串 `+=`）；非法目标在解析期带行号报错（前缀与表达式位置已支持，见顶部补充）；测试 `TestParseIncDecStatementSugar`、`TestParseIncDecRejectsInvalidForms`、`TestIncDecStatementSugar`、`TestIncDecSugarPropagatesTargetError`、`TestCBackendIncDecExample`、`TestAOTParityIncDec`（`examples/incdec_demo.chpp` 三端逐字节一致）。
>
> 自研后端补充：CBE 支持语句位置 `match` 分支内 `return`/`break`/`continue`（IR `MatchStmt` + C 后端内联 if/else 链；return 作用于外层函数、break/continue 作用于外层循环并穿透 try/finally flow，value 只求值一次，分支体隐式返回值保持）；表达式位置 match 逃逸仍编译期拒绝（解释器产出 ReturnValue/Break/Continue 值对象）；`walkStmtRefs` 覆盖 MatchStmt；测试 `TestCBackendMatchStmtEscapeExample`、`TestAOTParityMatchStmtEscape`（`examples/match_stmt_escape_demo.chpp` 三端逐字节一致，覆盖普通 return/隐式返回、while/for break/continue、嵌套 match、try/finally 穿透）、`TestLowerMatchStatementEscapes`。
>
> 自研后端补充：三端对齐解释器 `thisMemberHint`。CBE `UnknownIdent` 携带 `ThisVar`（读取与未知调用两处），`walkExprRefs` 采集该变量使方法内闭包捕获 `this` cell，运行时 `rt_this_unknown_hint` 按实例实际类检查字段/自身方法表；AOT 新增 `aotUnknownIdent` 并在方法 env 绑定 `this`/`super`，未知读取与调用统一走提示路径；`examples/cbe/this_hint.chpp`、`TestCBackendThisMemberHintExample`、`TestAOTParityThisMemberHint`、`TestLowerUnknownIdentThisHint` 锁定三端输出（包含继承实例通用错误、动态字段、同名隐式局部、闭包内提示）。AOT 未知函数调用带实参时仍先求值实参（修复）。
>
> 自研后端补充：AOT 未知/未解析函数调用先报 callee 错误（或 thisMemberHint）再求值实参，对齐解释器/CBE 既有顺序。运行时新增 `aotEnvOverCallChecked(env, name, argsFn)` 与 `aotEnvCallDualChecked(env, name, argsFn)`：先检查重载表/当前 env 绑定（或沿 env.parent 的普通绑定），解析失败先 `aotUnknownIdent` 不求值参数；成功后才调用实参 thunk。`aot.go` 未知调用回退、局部声明标志回退、顶层普通绑定/变量函数调用带参路径改用 checked 版本；普通非函数变量调用仍先求值实参再报 `not a function: T`（解释器 evalCall 顺序）。新增 `examples/aot_unknown_call_order_demo.chpp`、`TestAOTParityUnknownCallEvalOrder`、`TestCBackendUnknownCallEvalOrderExample`。
>
> 自研后端补充：三端对齐普通内置函数名的隐式遮蔽。CBE `implicitShadowReserved` 只保留求值器特殊全局名；普通内置名（`len`/`abs`/`min`/`max`/`str`/`print` 等）允许被未声明直接赋值隐式预声明为 cell，读取和调用通过 `ShadowedIdent` 与 `rt_cell_get_or_builtin(cell, name)` 在 cell 未定义时回退 `rt_builtin_value(name)`，赋值后使用变量值；`walkExprRefs` 采集 `ShadowedIdent.Var`，闭包共享同一 cell。AOT 对顶层/隐式局部普通内置绑定读取改用 `aotEnvReadOr(owner, name, aotBuiltinValue(name))`，带参调用用 `aotCall(aotEnvReadOr(...), args...)`，并在 `aotBuiltinValues` 补齐 `assert/assertEq/assertThrows`；求值器特殊全局名的隐式赋值与顶层函数名赋值仍编译期拒绝，`TestCBackendRejectsImplicitShadowing`/`TestLowerRejectsUnsupportedWithLine` 的拒绝样例改为 `start = 1`。新增 `examples/cbe/implicit_builtin_shadow.chpp`、`TestCBackendImplicitBuiltinShadowExample`、`TestAOTParityImplicitBuiltinShadow`、`TestLowerImplicitBuiltinShadow`。
>
> 自研后端补充：CBE 实现完整 `ui` 模块（最后一块纯逻辑内置模块），新增 `RT_UI` 值标签/`RtUi` 结构、`rt_builtin_module("ui")` 的 15 个导出与 `rt_ui_ctor` 构造器、元素方法 `update/set/id`、type/inspect/identity 语义、逐字节对齐解释器的 HTML 头尾与 `rt_ui_write_el` 渲染（`examples/aot_ui_demo.chpp` 三端一致，`TestCBackendUIModuleExample`）。同时修复测试辅助未重置解释器全局 UI 状态导致 `TestAOTParityUIModule -count=3` 间歇失败（`aotCompareScript`/`cbeCompareScript`/`cbeCompareScriptInput` 前调用 `interpreter.ResetUI()`；日志里“疑似 map 顺序”猜测已由实测纠正为状态残留）。
>
> 自研后端补充：CBE 支持表达式位置 match 分支内的 `return`/`break`/`continue`：C 运行时新增 `RT_RETURN_VALUE`/`RT_BREAK`/`RT_CONTINUE` 值对象与 `rt_return_value`/`rt_break_value`/`rt_continue_value`/`rt_unwrap_return_value`；`cgen.matchStack` 为每个表达式 match 分支记录 label/result/loopBase/tryBase，`emitMatchEscape` 包装值并 `goto` match 结果标签，分支内 try/finally/transaction 用 flow 4/5/6 穿透 finally，`emitFlowDisposition` 解析；`matchExpr` 生成唯一标签；函数隐式返回边界 `rt_unwrap_return_value` 解一层，显式 return 不解包；lowerer 移除表达式 match 逃逸拒绝并更新 `TestLowerRejectsUnsupportedWithLine`；新增 `examples/cbe/match_expr_escape.chpp`（AOT 原示例顶层 `lam` 重名，CBE 不支持顶层函数重定义，改名兼容）、`TestCBackendMatchExprEscapeExample`、`TestAOTParityMatchExprEscapesCBE`、`TestLowerMatchExpressionEscapes`；额外测试 try/finally、transaction、嵌套 match、分支内循环 break 的 CBE 与解释器输出一致（AOT 对 try/finally 内 match break/continue 另有 `break is not in a loop` 编译失败，未纳入三端示例）。
>
> 自研后端补充：CBE 允许求值器特殊全局名 `mark`/`restore`/`diff`/`withSnapshot`/`Timeline`/`prints` 被未声明直接赋值预声明为隐式 cell；读取同名变量，时间旅行 API 调用仍无条件特殊拦截；AOT 修正 `withSnapshot`/`Timeline` 调用拦截提前到实参求值与变量查找之前；`examples/cbe/implicit_special_shadow.chpp`、`TestCBackendImplicitSpecialShadowExample`、`TestAOTParityImplicitSpecialShadowCBEExample`、`TestLowerImplicitSpecialShadow` 三端锁定。
>
> 自研后端补充：无类型顶层函数名赋值三端对齐。CBE lowerer 用 `collectAssignTargets` 扫描被赋值的顶层函数名并建立全局隐式 cell（`fnVars`），声明语句在源码位置生成 `Assign{Define:true, FuncRef}`（`rt_cell_redefine`），赋值/读取/调用走当前绑定（动态 `rt_call`）；函数内赋值更新全局，递归经绑定，`currentEnvFuncs` 排除已有 cell 的函数名避免 mark/restore 双计；未赋值函数保持原静态直调。带参数类型标注的顶层函数（解释器 overloads 语义）赋值仍编译期带行号拒绝。AOT 该功能已有 `TestAOTParityTopLevelFunctionAssignment`；新增 CBE 三端示例 `examples/cbe/function_assign.chpp`、`TestCBackendFunctionAssignExample`、`TestAOTParityFunctionAssignCBEExample`、IR 测试 `TestLowerFunctionAssignmentBinding`，并将拒绝表改为带类型参数顶层函数赋值。
> 自研后端补充：所有无类型顶层函数名统一为全局活绑定（不再只给被赋值的函数建 cell；`collectAssignTargets` 删除）。声明执行前直接调用/值读取/闭包提前调用按 `rt_cell_get_checked`/动态调用报可 catch 的 `identifier not found`，声明点 `Assign{Define:true, FuncRef}` 执行后同一 cell 可用、可赋值、可经绑定递归；函数体内调用未来声明的顶层函数按调用时声明状态解析；带参数类型标注的顶层函数保持静态/重载路径，声明前顶层调用/引用与赋值仍编译期拒绝。新增 `examples/cbe/predecl_call.chpp`、`TestCBackendPredeclCallExample`、`TestAOTParityPredeclCallCBEExample`；IR 测试已更新为所有无类型顶层函数均为活绑定并断言带类型参数函数保持静态。
> 自研后端补充：带参数类型标注的顶层函数声明前调用/引用三端对齐（CBE）。保留静态/重载路径与赋值编译期拒绝，新增独立全局隐式声明门控 `$fn_gate_<name>`（`typedGates map[*Function]*Var`，不进入作用域/快照）；声明点 `Assign{Define:true, BoolLit(true)}` 点亮；IR `Call`/`FuncRef` 增加 `Gate *Var`，C 代码在求值实参前/返回函数值前先 `rt_cell_get_checked`，声明前调用、值读取、声明前创建的闭包提前调用均报可 catch 的 `identifier not found`；声明后函数值/别名/间接调用正常；`implements` 引用带类型函数也带门控。新增 `examples/cbe/typed_predecl_call.chpp`、`TestCBackendTypedPredeclCallExample`、`TestAOTParityTypedPredeclCallCBEExample`；`TestLowerFunctionAssignmentBinding`/`TestLowerTypedFunctionsAndMethods` 随门控初始化语句更新。已知 AOT 差异：声明前调用带参数类型标注顶层函数且实参有副作用时，AOT 会先求值实参再报 `identifier not found`（解释器与 CBE 先报错不求值），未纳入三端示例，留待后续修复。
>
> 自研后端补充：补齐求值器特殊全局名隐式赋值并修复 HOF 回退。移除 `implicitShadowReserved`；`start`/`close`/`startTime`/`inputs` 与 `map`/`filter`/`forEach`/`reduce`/`find`/`sort` 可隐式预声明（赋值前读取报 `identifier not found`，赋值后读同名变量）；IR `Call.HofVar` + CBE `hofFallbackCallExpr`（实参先求值一次，`rt_cell_is_defined` 分派已定义调用绑定、未定义回退 HOF）；AOT 新增 `aotEnvHas` 并在顶层/隐式局部与 `localDefFlags` 分支回退 `aotBMap/aotBFilter/aotBForEach/aotBReduce/aotBFind/aotBSort`，同时修复显式 `let` 同名遮蔽声明前调用错误报 `identifier not found` 的差异。新增 `examples/cbe/implicit_special_globals.chpp`、`examples/cbe/hof_let_shadow.chpp`、`TestCBackendImplicitSpecialGlobalsExample`、`TestCBackendHofLetShadowExample`、`TestAOTParityImplicitSpecialGlobalsCBEExample`、`TestAOTParityHofLetShadowCBEExample`、`TestLowerImplicitSpecialGlobalsAndHofFallback`；`TestCBackendRejectsImplicitShadowing` 改名为 `TestCBackendRejectsTypedFunctionAssignment` 仅保留带类型顶层函数赋值拒绝。

> 自研后端补充：CBE 补齐 `os.run`/`os.exec` 进程执行（直接执行不经 shell，参数按 Inspect 转换，分别捕获 stdout/stderr 返回 `{code, out, err}`；`os.exec` 经 `cmd.exe /c` 或 `sh -c`，成功返回 stdout、非零退出返回 stderr；缺参/ENOENT 文案对齐）。Windows 用 `_spawnvp` + `tmpfile` + 可继承句柄重定向，POSIX 用 `fork/execvp/waitpid` + `pipe(FD_CLOEXEC)` 回传 errno；示例 `examples/cbe/os_run_exec.chpp`、`TestCBackendOsRunExecExample`、`TestAOTParityOsRunExecCBEExample` 三端输出一致。

> 自研后端补充：CBE 支持语句位置局部命名函数的前向引用与互递归（以及模块顶层同环境函数前向引用）。lowerer 在作用域入口预声明未定义隐式 cell（`predeclareLocalFuncs`，覆盖函数体与 else、嵌套 if/while/try/match/transaction、模块顶层），先创建的闭包捕获该 cell；声明执行前读取/调用报可捕获 `identifier not found`，声明后可用；`let`/`const` 与表达式位置命名函数不预声明。AOT 无需修改，三端一致；测试 `TestCBackendLocalForwardRefsExample`、`TestCBackendModuleForwardRefsExample`、`TestAOTParityLocalForwardRefsCBEExample`、`TestAOTParityModuleForwardRefsCBEExample`、`TestLowerLocalForwardFunctionRefs`。

> 自研后端补充：三端对齐带参数类型标注顶层函数名赋值。解释器里这类函数同时注册 overloads 表与普通绑定（仅首次、绑定不存在时写入）；CBE 现在也建立全局隐式活绑定，声明点先点亮门控再 `DefineIfUndefined` 写入函数值，赋值只改普通绑定；顶层调用按实参类型查重载表（精确 > 可隐式转换 > any），未匹配时回退普通绑定并第二次求值实参，函数/闭包/方法/for/catch 子环境只走普通绑定。新增示例 `examples/cbe/typed_function_assign.chpp`、`TestCBackendTypedFunctionAssignExample`、`TestAOTParityTypedFunctionAssignCBEExample`；同名带类型顶层函数重载仍由 `TestCBackendRejectsFunctionOverload` 编译期拒绝。同时修复 AOT 重载回退只求值一次实参的差异：`aotEnvOverCallLazy` 在未匹配时第二次求值实参（顶层与嵌套局部重载调用），回退查找沿 `env.parent` 链；`examples/aot_nested_overload_demo.chpp` 增补嵌套重载回退副作用用例（`TestAOTParityNestedOverloads`）。
