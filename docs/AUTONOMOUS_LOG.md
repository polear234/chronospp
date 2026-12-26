# Chronospp 每日自主改进日志

每轮记录写在最顶部：日期、改了什么、怎么验证、下轮建议。

> **发布规则（2026-12-18 更新）**：每轮实测通过的迭代产物可以提交并打 `xxx-previewN` tag（例如 `v2.5.1-preview1`）触发构建，workflow 会自动标记为 prerelease。不要打正式 `v2.x.x` tag，除非用户当轮明确要求。打 tag 前先把提交推到远程 master。

---

## 2026-12-26（第一百一十六轮 / 自研后端第 69 轮）多父接口继承（三端对齐）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `40018df`（远程 `bd97213`、tag `v2.5.1-preview120`，CI 成功 22 资产），
  `git status` 干净；本轮处理 `cbe.go` 明确列出的「多父接口（`extends A, B` 解析期拒绝）」缺口。
- **AST/解析器**：`ast.InterfaceLiteral.Extends` 从 `*Identifier` 改为 `[]*Identifier`，`String()` 输出逗号分隔父接口；
  `parseInterfaceLiteral` 在 `extends` 后解析一个或多个父接口标识符，逗号分隔，缺名/空项/尾逗号返回解析错误。
- **解释器**：`evalInterfaceLiteral` 按从左到右求值每个父接口，每个父接口求值后立即检查必须为接口
  （非接口报 `interface parent must be an interface, got T`，缺失沿用 `identifier not found`），前面的错误阻止后续父接口求值；
  方法集合按父接口顺序合并（各自方法顺序保留）在前、自身方法在后；重声明时父接口取声明前旧绑定。
- **IR/CBE**：`InterfaceLit.Parent Expr` 改为 `Parents []Expr`；`lowerInterfaceDecl` 依次 lower 所有父接口；
  `ir/captures.go` 遍历全部父接口；CBE `interfaceLitExpr` 对每个父接口依次求值并调用 `rt_interface_extend`
  （复用运行时接口类型检查/方法追加），再追加自身方法。
- **AOT**：`emitInterfaceLiteral` 生成逐父接口求值/类型检查/方法追加代码，再追加自身方法并绑定名字；
  保持父接口从左到右求值且前面错误阻止后续求值的语义。
- **测试/示例**：新增 `examples/cbe/interface_multi_parent.chpp`、`TestCBackendInterfaceMultiParentExample`、
  `TestAOTParityInterfaceMultiParentCBEExample`、`TestParseInterfaceMultipleExtends`、`TestLowerInterfaceMultipleExtends`、
  解释器 `TestInterfaceMultipleInheritance`；更新单父接口解析测试与 IR 测试；覆盖多父方法合并/多级继承、
  缺少父接口方法错误、父接口顺序求值与错误阻止后续求值、非接口/缺失父接口、表达式位置父接口、函数内局部继承与重声明。
- **文档**：`docs/BACKEND.md` 第 69 轮、`docs/AOT_PARITY.md` 第 69 轮、`docs/AOT.md` 接口行、`cbe.go` 帮助、`CHANGELOG.md`、本日志。

**验证**

- 定向：`TestCBackendInterfaceInheritanceExample`、`TestCBackendInterfaceMultiParentExample`、
  `TestAOTParityInterfaceInheritanceCBEExample`、`TestAOTParityInterfaceMultiParentCBEExample` 通过；
  `examples/cbe/interface_multi_parent.chpp` 三端 stdout 逐字节一致；`parser`/`ir`/`interpreter` 包测试通过。
- 全量：`gofmt` 干净；`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全绿；
  `go test ./...` 因单次工具 10 分钟上限拆三组执行并全部通过：`TestCBackend*` 328.968s、`TestAOT*` 152.604s、
  其余主包测试 7.664s；`interpreter`/`ir`/`lexer`/`parser`/`cmd/chmm` 等包通过。

**下轮建议**

- 继续剩余缺口：`super` 属性赋值、指针语言特性/类型标注（AOT/CBE）、`start()`/`close()` 并发、
  内置模块 `server`/`requests`/`process`/`ffi`；接口仍不校验方法参数签名。

---

## 2026-12-26（第一百一十五轮 / 自研后端第 68 轮）大数 big int / big float（CBE）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `534a3b2`（远程 `d4f0523`、tag `v2.5.1-preview119`，CI 成功 22 资产），
  `git status` 干净（仅交接检查点在仓库外）。继续处理 `docs/BACKEND.md` 显式缺口：大数类型标注与整数字面量。
- **大数运行时**：新增 `RT_BIGINT`/`RT_BIGFLOAT` 与 `RtBigInt`（base 1e9 limbs，任意精度十进制整数）/
  `RtBigFloat`（libbf `bf_t`，256 位 `BF_RNDN`）。`rt_big_infix` 实现与解释器 `evalBigNumberInfixExpression` 一致的
  分派（整数类 BigInt 精确运算、混合或 BigFloat 用 256 位、`%` 仅整数类支持、除零/模零、unsupported operand types、
  unknown operator）；`rt_add/sub/mul/div/mod`、比较宏、`rt_eq/rt_ne` 在任一操作数为大数时优先走大数路径；
  `rt_values_equal`/`rt_match_values_equal` 对大数保持指针身份；`rt_typename`/`rt_repr_string`/`rt_fprint_val`/
  `rt_bbool`/`rt_bstr`/`rt_btype` 支持大数；`bool(big)` 按符号，条件/logical truthiness 保持解释器语义。
- **解析与格式化**：BigInt 十进制解析/输出；BigFloat 字符串解析支持 Go `SetString` 常用形式（十进制/指数、`Inf`、
  十六进制浮点、合法下划线；拒绝 `Infinity`/`NaN`），格式化用 libbf 最短科学表示再按 Go `Text('g',-1)` 规则
  （指数 < -4 或 >= 6 用 `e±NN`，否则定点，处理 `-0`/`±Inf`）。
- **IR/lowerer**：新增 `BigIntLit`；`validateTypeHint`/`lowerLet` 接受 `big int`/`big big int`/`long`/`long long`/
  `big float`/`long double`；`make big int/big float` 生成大数零值；`rt_coerce_type`/`rt_type_ok` 支持大数转换与检查
  （字符串 trim、解析失败保留原值供类型错误；`big float` 可由 int/float/big int/string 转换；`big int` 可由 int/float/string 转换）。
- **构建/emit-c**：`cbackend/compiler.go` 嵌入 `third_party/libbf` 的 libbf/cutils（MIT，来源提交
  `f521e7f4a7c7a5414e392aeada61954dbafa2d29`）；按支持源码、目标平台与编译器路径的哈希预编译并缓存
  `chpp_libbf.o`/`chpp_cutils.o`/`chpp_big_support.o`（缓存不可用时回退到临时目录源码编译），以 `-DCONFIG_BIGNUM`
  编译支持文件；TinyCC 补 `__builtin_clz*` 与 Windows `log2` 回退，Windows TinyCC 不链接 `-lm`；
  `--emit-c`/`--emit-c-only` 把 `chpp_libbf.c/h`、`chpp_cutils.c/h`、`chpp_big_support.c` 写到输出 C 旁边。
- **测试**：新增 `examples/cbe/big_numbers_extra.chpp`、`TestCBackendBigNumbersExample`、
  `TestCBackendBigNumbersExtraExample`、`TestLowerBigNumbers`、`TestAOTParityBigNumbersExtra`；
  `TestCBackendRejectsUnsupported` 改用 `import "server"`；IR 拒绝表移除大数条目；`TestCBackendEmitCOnly`
  检查支持文件写出。本机另用固定随机种子生成 40 组大整数 + 25 组大浮点差分脚本，解释器/AOT/CBE 输出一致；
  GCC 与 TinyCC 两条路径均编译运行 `examples/aot_big_demo.chpp` 且输出一致。
- **文档**：`docs/BACKEND.md` 第 68 轮、`docs/AOT_PARITY.md` 第 68 轮补充、`cbe.go` 帮助、`CHANGELOG.md`、本日志。

**验证**

- 定向：`TestCBackendBigNumbersExample`、`TestCBackendBigNumbersExtraExample`、`TestLowerBigNumbers`、
  `TestAOTParityBigNumbersExtra`、`TestCBackendRejectsUnsupported`、`TestLowerRejectsUnsupportedWithLine`、
  `TestCBackendEmitCOnly` 通过；`examples/aot_big_demo.chpp` 与 `examples/cbe/big_numbers_extra.chpp` 三端输出一致；
  GCC 与 TinyCC 编译大数示例一致；随机差分脚本三端 105 行输出一致。
- 全量：`gofmt` 干净；`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全绿；
  `go test ./...` 因单次工具 10 分钟上限拆成三组执行并全部通过：`TestCBackend*` 367.882s、`TestAOT*` 299.990s、
  其余主包测试 12.003s（`REST_GROUP exit=0`），`interpreter`/`ir`/`lexer`/`parser`/`cmd/chmm` 等包通过。

**下轮建议**

- 指针（`&x`/`*p`/`*p = v`、指针类型标注）三端对齐；随后处理 `super` 属性赋值对齐、`process`/`requests`/`server`/`ffi` 模块、
  `start()`/`close()` 并发；清理剩余已知差异（AOT traveller 特殊方法实参顺序、CBE 函数内未声明顶层函数名赋值作用域、
  Unicode upper/lower、错误调用栈等）。

---

## 2026-12-26（第一百一十四轮 / 自研后端第 67 轮）同名带参数类型标注函数重载（CBE）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `5aa4110`（远程 `9e755990`、tag `v2.5.1-preview118`，CI 14 作业成功、22 资产），
  `git status` 干净；第 66 轮赋值表达式/求值顺序已发布。继续处理 `docs/BACKEND.md` 的显式缺口：
  同名带参数类型标注函数重载（第 62 轮起仅支持单个带类型函数名赋值，重载仍编译期拒绝）。
- **IR/lowerer**：`Assign` 增加 `OverloadName`/`OverloadSig`；`collectFunc` 不再拒绝同名顶层函数，
  每个 AST 声明对应独立 `Function`；顶层 typed 声明保留门控并改为注册重载 + `DefineIfUndefined` 普通绑定；
  `lowerLocalNamedFunc`/`lowerNamedFuncExpr` 对 typed 命名函数注册重载、仅普通绑定未定义时写入（untyped 保持 Define 覆盖）；
  新增 `scanOverloadNames` 扫描当前运行时环境可注册的命名函数（跳过嵌套函数体/方法体/for 循环体/catch，
  递归 if/while/try 体/finally/match/transaction/表达式位置）；顶层、每个函数/闭包、for 每轮循环体、catch 块分别设置当前重载名集合；
  调用点对当前环境重载名生成带普通绑定回退的 `Call.OverloadVar`。
- **C 运行时**：新增 `RtOverloadTable`/`RtOverloadEntry`、`rt_overload_define`（同签名替换、普通绑定仅未定义时写入）、
  `rt_overload_has`、`rt_overload_try`（精确签名 > 可隐式转换按签名排序 > 全 any；未命中返回 0）；
  `rt_overload_arg_sig`/`rt_overload_hints_ok` 复用 `rt_over_arg_name`/`rt_over_can_convert`。
- **C 后端**：`cgen` 增加 `overloadTable` 上下文；main、每个顶层函数、每个闭包/方法/模块入口、for 循环体每轮、
  catch 块声明独立局部表并切换；`Assign` 的 `OverloadName` 生成 `rt_overload_define`；
  `overloadCallExpr` 重写为“表有名字条目→实参一次→分派→未命中解析普通绑定→实参第二次调用；表无条目→先普通绑定再实参一次”。
- **测试**：新增 `TestCBackendFunctionOverloadExample`、`TestCBackendNestedOverloadExample`、
  `TestCBackendNestedOverloadLoopExample`、`TestLowerTopLevelFunctionOverloads`；删除旧编译期拒绝断言/用例。
- **文档**：`docs/BACKEND.md` 第 67 轮、`docs/AOT_PARITY.md` 第 67 轮补充、`cbe.go` 帮助、`CHANGELOG.md`、本日志。
- **旁支发现（留待后续）**：`examples/aot_fn_assign_demo.chpp` 中函数内给尚未声明的顶层函数名赋值时，CBE 更新了全局
  fnVars cell 而解释器在当前函数 env 隐式创建局部变量，导致 `late outer` 输出不同（非本轮重载改动引入；未纳入现有 CBE 测试）。

**验证**

- 三端示例：`examples/aot_overload_demo.chpp`、`examples/aot_nested_overload_demo.chpp`、
  `examples/aot_nested_overload_loop_demo.chpp` 解释器/AOT/CBE stdout 逐字节一致。
- 定向：`go test ./ir` 通过；`TestCBackendFunctionOverloadExample`、`TestCBackendNestedOverloadExample`、
  `TestCBackendNestedOverloadLoopExample`、`TestCBackendTypedFunctionAssignExample`、`TestCBackendFunctionAssignExample`、
  `TestCBackendTypedPredeclCallExample` 全部通过（root 定向测试 12.241s）。
- 全量：`gofmt -l` 触碰文件无输出；`go build -o chpp.exe .`（Chronospp 2.5.1）、`go vet ./...`、
  `GOOS=js GOARCH=wasm go build` 全绿；`go test ./...` 通过（总 581.7s：chronospp 526.775s、
  cmd/chmm 1.727s、interpreter 2.826s、ir 0.260s、lexer 0.195s、parser 0.080s）。

**下轮建议**

- 继续剩余显式缺口：大整数/大浮点（`big int`/`big float`/`long`/`long double` 类型标注与大数字面量）、
  指针类型标注、`server`/`requests`/`process`/`ffi` 内置模块、`start()`/`close()` 并发。
- 后续可处理 `aot_fn_assign_demo` 暴露的“函数内给未来顶层函数名赋值”作用域差异。

---

## 2026-12-26（第一百一十三轮 / 自研后端第 66 轮）赋值表达式与操作数求值顺序三端对齐

**做了什么**

- **未竟项检查**：开始时本地 HEAD `920ec7d`（远程 `44c16c79`、tag `v2.5.1-preview117`，CI 成功、22 资产），
  `git status` 干净；第 65 轮表达式位置 `++`/`--` 已完整发布。上一轮全量测试已通过（526.4s），本轮直接推进下一缺口。
- **发现三个既有不一致**：探针显示解释器复合赋值/自增对目标对象与下标读写各求值一次（`rhs, obj, idx, obj, idx`），
  AOT 下标简单/复合赋值先求值目标再求值 RHS（`obj, idx, rhs`），CBE 简单下标赋值先目标后 RHS 而复合赋值 RHS 先行；
  另外 AOT 直接拒绝赋值表达式（`AOT 不支持在表达式里使用赋值`），解释器/CBE 均支持。
- **解释器**：新增 `assignTargetRef`/`evalAssignTargetRef`，缓存环境变量、实例字段、数组/字典下标、指针目标；
  `evalAssignExpression` 复合赋值与 `evalIncDecExpression` 用 ref 读取旧值并写回，目标对象与下标只求值一次；
  简单赋值路径不变（RHS 先求值，目标一次）；保留 const/类型约束/字段类型/越界/哈希键错误文案，数组写入重新检查边界。
- **AOT**：新增 `emitAssignExpr`（保存/恢复当前输出，临时切换到独立 builder，生成 `func() any { var _res any = nil; ...; return _res }()`），
  在 `emitExpr` 的 `*ast.AssignExpression` 分支调用；`emitAssign` 下标分支改为先 `tmp := rhs` 再求值 `obj`/`idx`，
  标识符复合赋值先把 RHS 存入 `__rhs` 再读旧值（覆盖 traveller/隐式变量/普通变量；函数名与局部声明门控分支原本已 RHS 先行）；
  属性赋值维持 RHS 先行。
- **CBE**：`IndexAssign` 不再用 `ordered3(rt_index_set, left, index, value)`，改为 `val`→`obj`→`idx` 求值后写入，
  返回写入值；其他赋值形式原本顺序正确。
- **示例/测试**：新增 `examples/assignment_order_demo.chpp`，覆盖下标/属性简单与复合赋值副作用顺序、下标后缀自增、
  标识符 `x += bump()`（RHS 修改 x）、赋值表达式值、嵌套 `(x = (x += 3))`、函数内局部赋值表达式、隐式变量赋值表达式、
  `if (x = 7)` 与 `print("arg", (x = 9))`；新增 `TestCBackendAssignmentOrderExample`、
  `TestAOTParityAssignmentOrderCBEExample`；三端 stdout 逐字节一致。
- **文档**：`docs/BACKEND.md`（第 66 轮、赋值行、已知限制、测试清单）、`docs/AOT_PARITY.md`（第 66 轮补充与下标行）、
  `docs/AOT.md`（赋值表达式行与切片行）、`cbe.go` 帮助、`CHANGELOG.md`、本日志。

**验证**

- 三端探针/示例：`examples/assignment_order_demo.chpp` 解释器、AOT、CBE stdout 逐字节一致；
  定向 `TestCBackendAssignmentOrderExample`、`TestAOTParityAssignmentOrderCBEExample` 与既有
  `TestAOTParityIncDec`、`TestAOTParityIncDecExpr`、`TestCBackendIncDecExample`、`TestCBackendIncDecExprExample`
  全部通过（root 定向测试 14.840s）。
- 全量：`gofmt -l` 触碰文件无输出；`go build -o chpp.exe .`（Chronospp 2.5.1）、`go vet ./...`、
  `GOOS=js GOARCH=wasm go build` 全绿；`go test ./...` 通过（总 556.5s：chronospp 504.693s、
  cmd/chmm 0.539s、interpreter 2.116s、ir 0.195s、lexer 0.183s、parser 0.158s）。

**下轮建议**

- 继续 CBE 剩余缺口：`start()/close()` 并发、`server`/`requests`/`process`/`ffi` 内置模块、
  同名带参数类型标注顶层函数重载、带类型注解变量/函数与隐式返回值在循环/复杂分支末尾的精确语义。
- 可继续检查其他表达式形式的求值顺序（如逻辑短路、函数实参、数组/字典字面量）三端是否还有差异。

---

## 2026-12-26（第一百一十二轮 / 自研后端第 65 轮）表达式位置 `++`/`--`（三端对齐）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `13d3aed`（远程 `97f12508`、tag `v2.5.1-preview116`，CI 14 作业成功、22 资产），
  `git status` 干净；第 64 轮接口继承已完整发布，无未竟项。按流程先跑基线：
  `go build -o chpp.exe .`（Chronospp 2.5.1）、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全绿；
  `go test ./...` 全量通过（总 602.5s：chronospp 545.365s、cmd/chmm 0.741s、interpreter 2.034s、
  ir 0.241s、lexer 0.105s、parser 0.149s）。`gofmt -l .` 只报告仓库既有未格式化文件，本轮触碰文件另行检查。
- **缺口选择**：`docs/BACKEND.md` 明确记录前缀/表达式位置 `++`/`--` 尚未支持；这是三端共享解析器的
  小而完整语言里程碑（解析器/AST + 解释器 + IR/CBE + AOT + 测试/文档）。
- **解析器/AST**：新增 `ast.PostfixExpression{Token, Operator, Operand}`；`PrefixExpression` 支持 `++`/`--`；
  `POSTFIX` 优先级高于 `INDEX`/`CALL`/`PREFIX`；前缀/后缀解析校验 `isIncDecTarget`（变量、数组下标、实例属性，
  排除 `super` 属性），非法目标带行号报错。语句位置 `x++`/`x--` 仍转换为 `x += 1`/`x -= 1` 的
  `AssignExpression`（保留原有语句结果与 AST 形状），表达式位置/前缀不再报解析错误。
- **解释器**：`Eval` 处理 `PrefixExpression` 的 `++`/`--` 与 `PostfixExpression`；新增
  `evalIncDecExpression`：`evalAssignTarget` 读旧值 → `evalInfixExpression("+"/"-", old, 1)` → 写回；
  后缀返回旧值、前缀返回写入结果（含类型转换后的值）；读取/写入错误原样返回。
- **IR/CBE**：三个复合赋值 IR 节点增加 `Postfix`；lowerer 新增 `lowerIncDecExpr` 构造合成复合赋值，
  `postfixPending` 在 `AssignExpression` 分支入口取走并清零避免嵌套污染；CBE `CompoundAssign`/
  `IndexCompoundAssign`/`PropertyCompoundAssign` 代码生成在后缀时写入新值后追加返回旧值；扫描/捕获/
  行号/静态类型推断与 AOT AST 扫描补齐 `PostfixExpression`（`diff.go`/`fmtcmd.go`/`explain.go` 同步）。
- **AOT**：新增 `emitIncDec`，以纯 Go IIFE 表达式生成（修复首版直接 `g.line` 导致 `while i++ < 3` 条件只求值一次、
  无限循环 OOM 的问题）；变量目标按 `emitAssign` 的存储分支生成（顶层活绑定/局部声明门控/隐式变量/
  traveller/函数名），下标/属性目标按 `aotIndexGetAssign`/`aotIndexSet`、`aotFieldGet`/`aotFieldSet` 生成；
  `collectAssignedFuncs` 识别 `++`/`--` 目标函数名，`scanNamedFuncLits`/`aotNodeLine` 支持新节点。
- **示例/测试**：新增 `examples/incdec_expr_demo.chpp`（变量、数组/字典下标、实例属性、循环条件、优先级、
  float/字符串、函数局部变量、闭包、隐式变量、方法内 `this.n++`、语句级糖保持、缺失变量/const 错误）；
  `TestCBackendIncDecExprExample`、`TestAOTParityIncDecExpr`、`parser` 的
  `TestParseIncDecExpressions`/更新 `TestParseIncDecRejectsInvalidForms`、`interpreter` 的
  `TestIncDecExpressionForms`/`TestIncDecExpressionErrors`、`ir` 的 `TestLowerIncDecExpressions`。
- **文档**：`docs/BACKEND.md` 第 65 轮支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md` 第 65 轮补充
  与第 48 轮历史说明、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 探针/示例：`examples/incdec_expr_demo.chpp` 解释器、AOT、CBE 三端 stdout 逐字节一致；
  首版 AOT 在 `while i++ < 3` 上出现条件只求值一次的 OOM，已通过纯 IIFE 生成修复并重新三端对比。
- 定向：`go test ./parser ./interpreter ./ir` 通过；`TestAOTParityIncDec`、`TestAOTParityIncDecExpr`、
  `TestCBackendIncDecExample`、`TestCBackendIncDecExprExample` 全部通过（root 定向测试 7.710s）。
- 全量：`go build -o chpp.exe .`（Chronospp 2.5.1）、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全绿；
  `go test ./...` 通过（总 526.4s：chronospp 476.962s、cmd/chmm 2.421s、interpreter 2.939s、ir 0.202s、
  lexer 0.287s、parser 0.115s）；本轮触碰 Go 文件 `gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 剩余缺口：`start()/close()` 并发、`server`/`requests`/`process`/`ffi` 内置模块、
  同名带参数类型标注顶层函数重载、带类型注解变量/函数与隐式返回值在循环/复杂分支末尾的精确语义。
- 可考虑统一三端下标/属性复合赋值（含 `++`/`--`）的操作数求值次数与顺序（当前解释器读/写各求值一次，
  AOT/CBE 求值一次，属既有复合赋值限制）。

---

## 2026-12-26（第一百一十一轮 / 自研后端第 64 轮）接口继承 `interface B extends A`（三端对齐）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `bf72160`（远程 `1e84c7bb`、tag `v2.5.1-preview115`，CI 14 作业成功、22 资产），
  `git status` 干净；上一轮 AOT 函数 else 修复已完整发布，无未竟项。
- **缺口选择**：`docs/BACKEND.md` 已知限制记录接口继承不支持（`interface B extends A` 三端均解析期报错）；
  这是小而完整、可三端统一语义的里程碑（解析器/AST + 解释器 + AOT + CBE + 测试/文档）。
- **解析器/AST**：`ast.InterfaceLiteral` 增加 `Extends *Identifier`，`String()` 输出 `interface B extends A { ... }`；
  `parseInterfaceLiteral` 在接口名后识别 `extends <IDENT>`，再要求 `{`；多父接口、缺少父接口名、非标识符父级解析期报错。
- **解释器**：`evalInterfaceLiteral` 在声明点用 `Eval(il.Extends, env)` 求值父接口（缺失沿用普通 `identifier not found: X`
  （未捕获带行号）；非接口报 `interface parent must be an interface, got T`），合并父方法（在前）+自身方法（在后）；
  `implements` 校验自动要求继承方法；重声明取声明前旧绑定；函数/闭包内局部接口继承正常。
- **IR/CBE**：`InterfaceLit.Parent Expr`，`ir/captures.go` 采集父接口变量；`lowerInterfaceDecl` 先 lower 父接口表达式；
  `interfaceLitExpr` 生成先求值父接口再 `rt_interface_extend(child, parent)`（运行时新函数复制父方法并检查类型），
  随后追加自身方法；`rt_interface_extend` 对非接口报 `interface parent must be an interface, got T`；
  `implements` 检查使用合并后的方法表。
- **AOT**：`emitInterfaceLiteral` 生成父接口求值（`emitExpr` 保持顶层/局部/闭包的运行时绑定语义）、
  `*aotInterface` 类型断言与 `aotFail("interface parent must be an interface, got " + aotTypeName(...))`、
  父方法合并；与解释器/CBE 输出一致。
- **示例/测试**：新增 `examples/cbe/interface_inheritance.chpp`（单父/多级继承、缺少继承方法错误、父接口缺失、
  非接口 INTEGER/CLASS、表达式位置父接口、重声明取旧绑定、函数内局部接口继承）；新增
  `TestCBackendInterfaceInheritanceExample`、`TestAOTParityInterfaceInheritanceCBEExample`；
  `parser` 的 `TestParseInterfaceExtends`/`TestParseInterfaceExtendsRejectsInvalidForms`；
  `interpreter` 的 `TestInterfaceInheritance`；`ir` 的 `TestLowerInterfaceExtends`。
- **文档**：`docs/BACKEND.md` 第 64 轮（当前状态/支持表/已知限制/测试清单）、`docs/AOT_PARITY.md` 接口行与第 64 轮补充、
  `docs/AOT.md` 类/接口行、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 定向：`TestCBackendInterfaceInheritanceExample`、`TestAOTParityInterfaceInheritanceCBEExample`（三端逐字节一致）、
  `TestParseInterfaceExtends`、`TestParseInterfaceExtendsRejectsInvalidForms`、`TestInterfaceInheritance`、
  `TestLowerInterfaceExtends`、`go test ./interpreter ./parser ./ir` 全部通过。
- 全量（提交前，535.8s）：`gofmt` 干净；`go build -o chpp.exe .`（Chronospp 2.5.1）、`go vet ./...`、
  `GOOS=js GOARCH=wasm go build` 全部退出 0；`go test ./...` 全部 PASS（chronospp 485.505s、cmd/chmm 3.002s、
  interpreter 2.486s、ir 0.692s、lexer 0.157s、parser 0.202s）。

**下轮建议**

- 继续 CBE 剩余缺口：`start()/close()` 并发、`server`/`requests`/`process`/`ffi` 内置模块、前缀/表达式位置 `++`/`--`
  （需三端共享解析器/解释器/AOT/CBE 一起支持）、带参数类型标注顶层函数重载等。
- 或补齐 AOT traveller 特殊方法实参求值顺序（`hp.at(0, note())`、`hp.rollback(note())`）的遗留差异。

---

## 2026-12-26（第一百一十轮 / 自研后端第 63 轮）AOT 函数 else 分支错误与控制流对齐

**做了什么**

- **未竟项检查**：开始时本地 HEAD `cdd6001`（远程 `6f586f44`、tag `v2.5.1-preview114`，CI 14 作业成功、
  22 资产），工作区干净；第 62 轮已完整发布，推进上一轮探针留下的缺口。
- **缺口探针**：解释器/CBE 中 `fn f() { return 1 } else { throw "elseerr" }` 返回 1 并忽略 else 错误；
  函数体抛错时 else 仍运行且函数体原始错误保留。AOT 之前会把 else 的 `throw`/运行时错误向外传播，
  并在函数体已抛错时用 else 错误覆盖原错误（`fe_a.exe` 输出 `ERROR: elseerr`）。
- **AOT 实现**：`aot.go` 的 `emitFuncAlternative` 重写：外层 `defer` 首先 `recover()` 函数体的 panic 并记录
  `__elseOrig`/`__elseHad`；else 在独立嵌套函数中运行，内层 `defer` 只吞掉 `aotThrown`（非语言 panic 原样重抛）；
  嵌套函数结束后若原函数体有错误则 `panic(__elseOrig)` 恢复原始错误。else 内 `return`/`break`/`continue`
  因 `finally` flow 只退出嵌套函数，不影响外层结果；函数体正常、提前 return、抛错三种路径都运行 else。
- **示例/测试**：新增 `examples/cbe/function_else_errors.chpp`，覆盖正常体+else throw、正常体+else 运行时错误、
  体 throw+else throw、体 throw+else 正常、提前 return、类型标注函数、else 内 return、闭包 else、方法 else、
  init else、体错误后 else 仍运行；新增 `TestCBackendFunctionElseErrorsExample`、
  `TestAOTParityFunctionElseErrorsCBEExample`。定向测试全部通过，探针三端 stdout 逐字节一致。
- **文档**：`docs/AOT_PARITY.md` 函数 else 行、`docs/AOT.md` 实现说明、`CHANGELOG.md`、本日志。

**验证**

- 定向：`TestCBackendFunctionElseErrorsExample`、`TestAOTParityFunctionElseErrorsCBEExample`、
  `TestAOTParityClosures`、`TestAOTParityStartTasks`、`TestAOTParityTimeTravel` 全部通过。
- 全量（提交前，527.6s）：`gofmt` 干净；`go build -o chpp.exe .`（Chronospp 2.5.1）、`go vet ./...`、
  `GOOS=js GOARCH=wasm go build` 全部退出 0；`go test ./...` 全部 PASS（chronospp 479.036s、cmd/chmm 1.674s、
  interpreter 2.448s、ir 0.792s、lexer 0.175s、parser 0.096s）。

**下轮建议**

- 继续对齐 CBE 剩余缺口（`start()/close()`、其他内置模块等）；或处理 AOT traveller 特殊方法实参求值顺序
  （`hp.at(0, note())`、`hp.rollback(note())` 目前 AOT 会先求值 `note()`，解释器/CBE 不会）。

---

## 2026-12-26（第一百零九轮 / 自研后端第 62 轮）带参数类型标注顶层函数名赋值（CBE/AOT 三端对齐）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `bf41f0d`（远程 `649dcbae`、tag `v2.5.1-preview113`，CI 成功 22 资产），
  工作区干净；第 61 轮已完整发布，直接推进下一缺口。
- **缺口探针**：解释器/AOT 支持 `fn foo(int x) {...}; foo = 5`（重载表保留、普通绑定可变；赋值前/后调用、
  函数/闭包/for/catch 子环境只走普通绑定、let 前后遮蔽、nil 与 arity 回退、复合赋值错误），CBE 目前
  `assigning to a function: foo (line N)` 编译期拒绝；探针同时发现 AOT 重载回退只求值一次实参而解释器会
  第二次求值（`SIDE` 只打印一次），以及 CBE 在 `let z = 10; fn z(int x) {...}; z(3)` 场景因普通绑定覆盖
  调用解析而与解释器不一致（随本轮活绑定+重载分派一并修复）。
- **CBE 实现**：`ir/lower.go` 为带类型顶层函数创建全局隐式活绑定（`fnVars`）；顶层声明点先点亮门控，
  再生成 `Assign{DefineIfUndefined:true}` 写入 `FuncRef`（不覆盖已有赋值/let）；IR `Assign` 增加
  `DefineIfUndefined`、`Call` 增加 `OverloadVar`；顶层环境调用带类型函数生成重载分派（门控未声明先解析
  普通绑定再求值实参；已声明时先求值一次实参，按精确签名/可隐式转换/any 匹配，未匹配时解析普通绑定并
  第二次求值实参），函数/闭包/方法/for/catch 子环境走普通绑定动态调用。
- **C 运行时/后端**：新增 `rt_cell_define_if_undefined`、`rt_over_arg_name`、`rt_over_can_convert`、
  `rt_over_sig_exact`、`rt_overload_matches`；`cbackend.overloadCallExpr` 生成上述三路分支；
  `rt_overload_matches` 对齐 `Environment.LookupOverload` 的精确签名、可隐式转换（严格 canConvertTo）与 any。
- **AOT 修复**：`aot_runtime.txt` 抽出 `aotOverTryCall`、新增 `aotEnvLookupVar` 与 `aotEnvOverCallLazy`
  （顶层与嵌套局部重载调用均改用 lazy 版本，未匹配时第二次求值实参）；`aotEnvOverCall` /
  `aotEnvOverCallChecked` 的回退查找沿 `env.parent` 链；`examples/aot_nested_overload_demo.chpp` 增补
  `outerFallback`（嵌套重载回退实参二次求值）。
- **示例/测试**：新增 `examples/cbe/typed_function_assign.chpp`（覆盖探针全部语义）；更新
  `examples/cbe/function_assign.chpp` 注释、`examples/aot_nested_overload_demo.chpp`；新增
  `TestCBackendTypedFunctionAssignExample`、`TestAOTParityTypedFunctionAssignCBEExample`；原
  `TestCBackendRejectsTypedFunctionAssignment` 改为 `TestCBackendRejectsFunctionOverload`（同名带类型
  顶层函数重载仍编译期拒绝）；`ir` 的 `TestLowerFunctionAssignmentBinding` 更新并新增活绑定/重载调用断言；
  `TestLowerRejectsUnsupportedWithLine` 改用重载拒绝；`TestLowerTypedFunctionsAndMethods` 更新语句索引。
- **文档**：`docs/BACKEND.md` 第 62 轮支持表/不支持清单/已知限制/历史/测试、`docs/AOT_PARITY.md` 第 62 轮
  补充与相关行、`cbe.go` 帮助、`CHANGELOG.md`、本日志。

**验证**

- 定向：`TestCBackendTypedFunctionAssignExample`、`TestAOTParityTypedFunctionAssignCBEExample`、
  `TestCBackendRejectsFunctionOverload`、`TestLowerFunctionAssignmentBinding`、`TestCBackendTypedPredeclCallExample`、
  `TestAOTParityTypedPredeclCallCBEExample`、`TestAOTParityFunctionAssignCBEExample`、`TestAOTParityNestedOverloads`
  通过；`go test ./ir` 通过；新示例解释器/AOT/CBE stdout 逐字节一致。
- 全量（提交前，523s）：`gofmt` 干净；`go build -o chpp.exe .`（Chronospp 2.5.1）、`go vet ./...`、
  `GOOS=js GOARCH=wasm go build` 全部退出 0；`go test ./...` 全部 PASS（chronospp 470.306s、cmd/chmm 0.610s、
  interpreter 2.230s、ir 0.389s、lexer 0.303s、parser 0.075s）。

**下轮建议**

- 第 63 轮：修复 AOT 函数 `else` 分支错误未被忽略的差异（解释器/CBE 忽略 else 内错误；探针确认 AOT 会把
  else 错误传播甚至覆盖函数体错误），补三端测试与文档。
- 之后继续 CBE 剩余能力：`start()/close()` 并发、`process`/`server`/`requests`/`ffi` 模块、同名带类型
  顶层函数重载等。

---

## 2026-12-25（第一百零八轮 / 自研后端第 61 轮）CBE 局部命名函数前向引用与互递归

**做了什么**

- **未竟项检查**：开始时本地 HEAD `9101f49`（远程 `3f26d0e`、tag `v2.5.1-preview112`，CI 成功 22 资产），
  工作区干净；基线 `go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build`、
  `go test ./...` 全绿（518.8s），直接推进下一缺口。
- **缺口探针**：解释器与 AOT 支持局部命名函数前向引用/互递归（`even`/`odd`、先创建的闭包引用后声明的函数），
  CBE 能编译但运行时报 `identifier not found: b`（闭包按 lowering 时已存在的变量捕获，后声明的局部函数 cell 未进入闭包）；
  模块顶层同样失败。另确认接口继承与前缀/表达式位置 `++`/`--` 在共享解析器就拒绝（非 CBE 单独缺口）；
  AOT 的 `fn f(){...} else {...}` 在 else 内错误被忽略的路径与解释器有差异（探针发现，未纳入本轮示例，留待后续）。
- **实现**：`ir/lower.go` 新增 `predeclareLocalFuncs` / `addLocalFuncCandidate` / `scanLocalFuncBlock` /
  `scanLocalFuncStmt` / `scanLocalFuncExpr`：在作用域入口扫描同环境语句位置局部命名函数（含 `export fn`），
  用 `newImplicitVar` 建立未定义 cell；递归进入 if/while/try/match/transaction 与函数调用 else 的同环境块，
  停在函数字面量/类/接口（独立环境）与 `for` 循环体（每轮独立环境，降低该块时再扫描）。
  调用点：顶层函数体（body+else 一起）、`lowerModuleEntry`、`lowerBlockSameScope`、`lowerFunctionLit`（body+else 一起）。
  已有闭包捕获收集与运行时 `rt_cell_new_undefined` / `rt_cell_get_checked` / `rt_cell_redefine` 完成其余语义；
  本轮未改动运行时。
- **语义验证**（三端逐字节一致）：互递归、闭包前向引用、遮蔽同名顶层函数、声明前读取/调用报
  `identifier not found`（可 catch）、声明前隐式赋值再声明覆盖、if 条件分支未执行时读取报错、
  try 块与 match 分支内声明后外部闭包可见、for 循环体内前向引用、重复声明、模块顶层函数互递归/前向引用。
- **示例/测试**：`examples/cbe/local_forward_refs.chpp`、`examples/cbe/module_forward_refs/{main,lib}.chpp`；
  `TestCBackendLocalForwardRefsExample`、`TestCBackendModuleForwardRefsExample`、
  `TestAOTParityLocalForwardRefsCBEExample`、`TestAOTParityModuleForwardRefsCBEExample`；
  `TestLowerLocalForwardFunctionRefs`（断言 g/a/b 预声明为隐式 cell 且先创建的闭包捕获 g）。
- **文档**：`docs/BACKEND.md` 第 61 轮支持表/已知限制/模块说明、`docs/AOT_PARITY.md` 第 60/61 轮补充、
  `cbe.go` 帮助（同时修正第 60 轮遗留的 os.run/os.exec 旧文案）、`CHANGELOG.md`、本日志。

**验证**

- 定向：`TestCBackendLocalForwardRefsExample`、`TestCBackendModuleForwardRefsExample`、
  `TestAOTParityLocalForwardRefsCBEExample`、`TestAOTParityModuleForwardRefsCBEExample`、
  `TestCBackendLocalNamedFunctionErrors`、`TestCBackendLocalModulesExample`、`TestAOTParityLocalModules`
  全部 PASS；`TestLowerLocalForwardFunctionRefs`、`TestLowerLocalNamedFunctionCapturesSelf` PASS。
- 全量（提交前，523.6s）：`gofmt` 干净；`go build -o chpp.exe .`（Chronospp 2.5.1）、`go vet ./...`、
  `GOOS=js GOARCH=wasm go build` 全部退出 0；`go test ./...` 全部 PASS（chronospp 475.545s、cmd/chmm 0.522s、
  interpreter 2.265s、ir 0.309s、lexer 0.262s、parser 0.097s）。

**下轮建议**

- 继续 CBE 剩余能力：`start()/close()` 并发、`process`/`server`/`requests`/`ffi` 内置模块、
  泛型接口/泛型方法；并处理 AOT 已知差异（声明前带类型顶层函数实参求值顺序、函数 else 内错误忽略路径）
  以及 `let`/`const` 声明前向可见性。

---

## 2026-12-25（第一百零七轮 / 自研后端第 60 轮）CBE 补齐 os.run/os.exec 进程执行

**做了什么**

- **未竟项检查**：本地 HEAD `17b9e3f`（远程 `888b393`、tag `v2.5.1-preview111`，CI 成功 22 资产），
  工作区干净，无未完成 CBE 代码；基线 `go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build`、
  `go test ./...` 全绿（总 479s），直接推进下一缺口。
- **缺口确认**：解释器（`interpreter/builtin_os.go`）与 AOT（`aot_runtime.txt`）已实现 `os.run`/`os.exec`，
  CBE 仅导出报“尚未实现”的 BUILTIN 桩。三端探针确认：`os.run("cmd", "/c", "echo hi")` 返回 `{code, out, err}`
  哈希（type HASH）；`os.run` 非零退出码保留、stdout/stderr 分离；`os.exec` 成功返回 stdout、非零退出返回 stderr；
  缺参文案与 ENOENT 文案（Windows `%PATH%`）对齐解释器/AOT。
- **实现**：在 `cbackend/runtime_c.txt` 新增 `rt_os_read_capture` 与 `rt_os_spawn_capture`：
  - Windows：`tmpfile()` 捕获 stdout/stderr，`SetHandleInformation` 标记可继承，`_dup`/`_dup2` 重定向 fd 1/2，
    `_spawnvp(_P_WAIT, ...)` 执行，子进程 stdin 指向 `NUL`，执行后恢复 fd；`_spawnvp` 返回 -1 时按 errno 映射错误。
  - POSIX：`fork` + `execvp` + `waitpid`，子进程 `dup2` 重定向 stdout/stderr 且 stdin 指向 `/dev/null`，
    `pipe`（写端 `FD_CLOEXEC`）回传 exec 失败 errno；`tmpfile` 捕获输出；`WIFEXITED` 取退出码，信号终止为 -1。
  - `rt_os_run`：校验至少 1 参、全部参数经 `rt_os_cstr`（Inspect）转换，返回 `{code, out, err}` 哈希；
    `rt_os_exec`：校验至少 1 参，Windows `cmd.exe /c`、POSIX `sh -c`，退出码 0 返回 stdout，否则返回 stderr；
    子进程继承环境变量；ENOENT 错误对齐 `executable file not found in %PATH%`/`$PATH`，缺参文案对齐。
- **示例/测试**：新增 `examples/cbe/os_run_exec.chpp`（按 `os.getenv("OS") == "Windows_NT"` 分支 Windows/POSIX 命令；
  覆盖直接执行与 shell、stdout/stderr 分离与退出码、成功/失败返回、stderr 成功时忽略、环境变量继承、参数空格、
  `os.run`/`os.exec` 缺参与找不到命令错误）；`cbe_test.go` 新增 `TestCBackendOsRunExecExample`；
  `aot_test.go` 新增 `TestAOTParityOsRunExecCBEExample`（三端输出逐字节一致）。
- **文档**：`docs/BACKEND.md` 第 60 轮（当前状态、os 支持行、已知限制、实现与测试清单）、
  `docs/AOT_PARITY.md` 最后更新与 os 模块行、`cbe.go` 帮助（os.run/os.exec 已支持，并修正特殊全局名隐式赋值的旧文案）、
  `CHANGELOG.md`、本日志；在线文档 `https://polear234.github.io/doc/cbe/` 状态同步更新
  （`polear234/polear234.github.io` 提交 `6e0fe55`）。

**验证**

- 定向：`go test -run 'TestCBackendOsRunExecExample|TestAOTParityOsRunExecCBEExample|TestCBackendOsModuleExample' -count=1 -v .`
  全部 PASS（总 29.983s）；示例在 Windows 本机解释器/AOT/CBE 三端输出逐字节一致。
- 全量：`go build -o chpp.exe .`（`Chronospp 2.5.1`）、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全绿；
  `go test ./...` 全绿（总 518.8s，root 465.778s、cmd/chmm 1.667s、interpreter 2.521s、ir 0.351s、
  lexer 0.270s、parser 0.090s）；修改的 Go 文件 `gofmt -l` 无输出。
- 平台说明：本机为 Windows，POSIX 分支未在本机执行；仓库 CI 的 ubuntu-latest 会运行 `go test ./...` 覆盖 Linux 分支。

**下轮建议**

- 继续自研后端剩余能力：`start()/close()` 并发、`server`/`requests`/`process`/`ffi` 内置模块、
  接口继承/泛型接口/泛型方法、局部闭包前向引用与互递归，以及 AOT 已知的声明前带类型顶层函数实参求值顺序差异。

---

## 2026-12-25（文档收尾）按 readme-skill 重写并发布中英文 README

**做了什么**

- **未竟项检查**：本地 HEAD `f9ddf32`（远程 `feda10e6`、tag `v2.5.1-preview110`，两边 tree 同为 `5878da2`），
  工作区仅有用户前两轮要求的 `README.md` / `README.en.md` 未提交改动（已写入并通过文档检查，但未发布）；
  没有未收尾的 CBE 代码、测试或文档。按“先完成未竟任务、本轮只做一轮”的规则，本次唤醒只完成 README 收尾并停止，
  不推进新的 CBE 里程碑；下个唤醒继续自研后端第 60 轮。
- **技能变更**：删除 `C:\Users\Administrator\.dsh\skills\readme-writer`；从
  <https://github.com/loveranmar/readme-skill> 安装 `readme-skill` 到
  `C:\Users\Administrator\.dsh\skills\readme-skill\`（`SKILL.md`、`references/example.md`、
  `references/public/og-image.png`、`LICENSE` 四个文件与上游 blob SHA 一致，技能目录已刷新并可加载）。
- **README 重写**：按 readme-skill 的居中 Hero、无徽章墙、无 emoji 标题、具体可验证文案规范重写
  `README.md` 与 `README.en.md`（各 344 行，中英文结构对应）：项目名/标语/在线文档链接/`docs/logo.png`，
  随后为“是什么、功能特性、技术栈、安装、使用示例、时间旅行与快照、语言要点、原生编译、包管理与内置模块、
  命令行参考、文档与资源、许可证”，文末居中维护者署名。
- **实测**：9 段 `chronos` 示例全部用本地 `chpp.exe run` 实跑通过且输出与注释一致；12 个本地链接全部存在，
  12 个外部 URL 全部 HTTP 200；`chpp run`、`chpp aot`、`chpp cbe` 用 hello 脚本实测通过（AOT 与 CBE 产物输出与解释器一致）。

**验证**

- 基线（本轮无 Go 代码改动）：`go build -o chpp.exe .` 通过（`Chronospp 2.5.1`）；`go vet ./...` 通过；
  `GOOS=js GOARCH=wasm go build` 通过；`go test ./...` 全绿（总 479s，root 432.919s、cmd/chmm 3.584s、
  interpreter 2.496s、ir 0.296s、lexer 0.105s、parser 0.086s）。
- 本轮发布内容仅为 README 与日志/CHANGELOG 文档更新，不改变 `chpp`/`chpp aot`/`chpp cbe` 行为。

**下轮建议**

- 继续自研后端第 60 轮：`start()/close()` 并发、`server`/`requests`/`process`/`ffi` 内置模块、
  接口继承/泛型接口/泛型方法、局部闭包前向引用与互递归，以及 AOT 已知的声明前带类型顶层函数实参求值顺序差异。

---

## 2026-12-25（第一百零六轮 / 自研后端第 59 轮）特殊全局名隐式赋值补齐与 HOF 回退（CBE + AOT 修复）

**做了什么**

- **未竟项检查**：本地 HEAD `a21797a`（远程 `41142057acf2b5d26eaac9b543707ffc0b9047d0`、tag `v2.5.1-preview109`，Release CI 成功 22 资产，工作区干净）；基线 `go build -o chpp.exe .`、`go vet ./...` 通过，直接推进下一缺口。
- **探针与缺口确认**：解释器与 AOT 均允许 `start = 11`、`close = 12`、`startTime = 13`、`inputs = 14`、`map = 5`、`filter = 6` 等隐式赋值（赋值前读取报 `identifier not found`，赋值后读同名变量）；CBE 旧版在 lowering 报 `does not support implicitly shadowing a special global: ...`。同时发现 AOT 对全局数组高阶函数名在隐式赋值或显式 `let` 声明前调用（`map(...)`）错误报 `identifier not found`，而解释器/CBE 此时回退 HOF 特殊形式；`++`/`--` 前缀/表达式位置三端解析期均拒绝（非 CBE 缺口）。
- **CBE 实现**：移除 `implicitShadowReserved` 及预扫描/赋值拒绝调用；新增 `isGlobalHofName`；IR `Call` 增加 `HofVar *Var`，lowerer 对隐式变量遮蔽 HOF 名的调用返回带 `HofVar` 的动态 `Call`；`cbackend.callExpr` 优先走 `hofFallbackCallExpr`，先求值实参一次（保持副作用顺序），再用 `rt_cell_is_defined` 分派：已定义调用 `rt_call(rt_cell_get(cell), n, argv)`，未定义调用 `rt_global_map/filter/foreach/reduce/find` 或 `rt_sort_builtin`；赋值前读取走既有 `cellReadExpr` 的 `rt_cell_get_checked`；`start`/`close`/`startTime`/`inputs` 按普通隐式变量处理。
- **AOT 修复**：新增 `aotGlobalHOF` 与运行时 `aotEnvHas(env, name)`（沿 env 链检查普通绑定是否存在）；在顶层/隐式局部变量分支和 `localDefFlags` 分支，HOF 名在绑定期调用时用 `aotEnvCallDual/aotEnvCallDualChecked`，无绑定时回退 `aotBMap/aotBFilter/aotBForEach/aotBReduce/aotBFind/aotBSort`；修复显式 `let` 与隐式赋值同名遮蔽的声明前调用差异，保持 HOF 参数/错误语义。
- **测试/示例**：新增 `examples/cbe/implicit_special_globals.chpp`（赋值前 `map/startTime/inputs` 读取 catch、六个 HOF 赋值前调用、闭包捕获 map 在赋值前后、map 赋值 5 后带副作用实参调用、map 覆盖为自定义函数、filter/forEach/reduce/find/sort 与 start/close/startTime/inputs 赋值读取）、`examples/cbe/hof_let_shadow.chpp`（顶层/函数内 `let` 同名 HOF 声明前后调用）、`TestCBackendImplicitSpecialGlobalsExample`、`TestCBackendHofLetShadowExample`、`TestAOTParityImplicitSpecialGlobalsCBEExample`、`TestAOTParityHofLetShadowCBEExample`、`ir` 的 `TestLowerImplicitSpecialGlobalsAndHofFallback`（隐式 `Var`、`Call.HofVar` 与直接 HOF 调用）；`TestCBackendRejectsImplicitShadowing` 改名 `TestCBackendRejectsTypedFunctionAssignment` 并只保留带类型顶层函数赋值拒绝，`ir` 拒绝表移除 `assign-special`。
- **文档**：`docs/BACKEND.md` 第 59 轮支持表/不支持/实现/测试、`docs/AOT_PARITY.md` 第 59 轮补充、`cbe.go` 帮助、`CHANGELOG.md`、本日志；在线文档站 `/doc/cbe/` 同步更新。

**验证**

- 定向：`go test ./ir -run 'TestLowerImplicitSpecialGlobalsAndHofFallback|TestLowerImplicitSpecialShadow|TestLowerRejectsUnsupportedWithLine' -count=1` 通过（ok chronospp/ir 0.080s）；根包 `TestCBackendImplicitSpecialGlobalsExample|TestCBackendHofLetShadowExample|TestCBackendRejectsTypedFunctionAssignment|TestAOTParityImplicitSpecialGlobalsCBEExample|TestAOTParityHofLetShadowCBEExample` 通过（ok chronospp 8.563s）。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全绿（`chpp version` = `Chronospp 2.5.1`）；`go test ./...` 全绿（root 394.702s，全量命令 438s）；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 剩余能力：`start()/close()` 并发、`server/requests/process/ffi` 内置模块、接口继承/泛型接口/泛型方法、局部闭包前向引用与互递归、AOT 第 58 轮记录的声明前带类型顶层函数实参求值顺序差异。

---

## 2026-12-25（第一百零五轮 / 自研后端第 58 轮）带参数类型标注顶层函数声明前调用三端对齐（CBE）

**做了什么**

- **未竟项检查**：本地 HEAD `dec0f41`（远程 `3ec2df93660ebe38be53e08756897c601760ae6c`、tag `v2.5.1-preview108`，CI 成功 22 资产，工作区干净），上一轮已完整发布，无未竟改动。按上轮建议选择“带参数类型标注的顶层函数声明前调用/引用”；上一轮无类型顶层函数已通过活绑定实现同样语义。
- **语义探针（解释器 / AOT / CBE 旧版）**：`try { tf(1) } catch`、`try { print(tf) }`、声明前创建并提前调用的闭包 `early()` 均在 `fn tf(int x)` 之前报 `identifier not found: tf`，声明后 `tf(3)`/`early()`/`type(tf)`/别名/经函数值调用成功；带副作用实参 `tf(note())` 的解释器结果不先执行 `note()`，AOT 会先打印 `side`（AOT 差异，已记录），CBE 旧版则在编译期报 `calling a function before its definition`。
- **实现**：保留带类型顶层函数的静态/重载路径（不建普通活绑定，不改变赋值编译期拒绝），新增 `lowerer.typedGates map[*Function]*Var`。为每个带参数类型标注的顶层函数创建一个全局隐式门控变量 `$fn_gate_<name>`（`newVar(... global=true)` + `Implicit=true`，不注册到 scope，因此不参与用户变量、mark/restore/transaction 快照）；声明语句在源码位置生成 `Assign{Var: gate, Value:&BoolLit{true}, Define:true}`。IR 的 `Call` 与 `FuncRef` 增加 `Gate *Var`；`lowerExpr` 的函数引用、`emitCall` 的静态函数调用和 `implements` 解析出的函数引用都带上门控（未类型化函数使用第 57 轮活绑定，不带门控）。C 后端 `emitExpr` 对带门控 `FuncRef` 生成 `({ rt_cell_get_checked(gate,name); fnVal; })`，`callExpr` 对带门控静态调用在求值实参前先执行 `rt_cell_get_checked(gate,name)`，再调用原 `staticFnCallExpr`；`rt_cell_get_checked` 未定义时报可 catch 的 `identifier not found`。
- **语义与回归确认**：声明前直接调用/引用、提前调用声明前闭包运行期报错；声明后静态调用/函数值/别名/`gettf()(4)` 间接调用正常；参数类型错误文案保持 `tf 的第 1 个参数 x 声明为 int，收到 STRING`；带类型顶层函数赋值仍编译期拒绝；三端示例 stdout 逐字节一致（新增示例避开了 AOT 副作用实参差异，该差异另行记录）。
- **测试/示例**：新增 `examples/cbe/typed_predecl_call.chpp`（tf(int) 声明前调用/值读取/闭包提前调用、声明后与类型错误、half(float) 声明前调用与声明后调用）、`TestCBackendTypedPredeclCallExample`、`TestAOTParityTypedPredeclCallCBEExample`；`ir/ir_test.go` 的 `TestLowerFunctionAssignmentBinding` 更新为断言 `$fn_gate_h` 全局隐式门控变量、声明点 BoolLit(true) 初始化和带 `Gate` 的静态调用；`TestLowerTypedFunctionsAndMethods` 的 class 语句下标更新为 4（新增 typed add/typed 的初始化语句）。
- **文档**：`docs/BACKEND.md` 第 58 轮支持表/限制/实现/测试清单、`docs/AOT_PARITY.md` 最后更新、第 58 轮补充与已知 AOT 差异、`cbe.go` 帮助、`CHANGELOG.md`、本日志；在线文档站 `/doc/cbe/` 状态同步更新。

**验证**

- 定向：`go test ./ir -count=1` 通过（ok chronospp/ir 0.093s）；根包定向 `TestCBackendTypedPredeclCallExample|TestAOTParityTypedPredeclCallCBEExample|TestCBackendPredeclCallExample|TestAOTParityPredeclCallCBEExample|TestCBackendRejectsUnsupported` 通过（ok chronospp 9.147s）；`examples/cbe/typed_predecl_call.chpp` 解释器/AOT/CBE 手动输出逐字节一致；带副作用实参探针确认解释器/CBE 不先求值而 AOT 先求值（记录为 AOT 已知差异）。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全绿（`chpp version` = `Chronospp 2.5.1`）；`go test ./...` 全绿（root 460.164s，全量命令 507.2s）；全量运行后 `gofmt -l` 曾提示 `ir/lower.go`，已 `gofmt -w` 格式化并重新 build/vet 通过，最终 `gofmt -l` 无输出。

**下轮建议**

- 修复 AOT 对声明前调用带类型参数顶层函数且实参有副作用时会先求值实参的差异（解释器/CBE 先报错不求值）；随后处理隐式给求值器特殊全局名 `map`/`filter`/`forEach`/`reduce`/`find`/`sort` 赋值、`start()`/`close()` 并发及剩余内置模块 `server`/`requests`/`process`/`ffi`。

---

## 2026-12-25（第一百零四轮 / 自研后端第 57 轮）无类型顶层函数声明前调用三端对齐（CBE）

**做了什么**

- **未竟项检查**：本地 HEAD `55b3493`（远程 `836e2597`、tag `v2.5.1-preview107`，CI 成功 22 资产，工作区干净），上一轮已完整发布，无未竟改动。按上轮建议选择“声明前调用未赋值的无类型顶层函数”，目标是从 CBE 编译期错误改为与解释器/AOT 一致的运行期可捕获错误。
- **语义探针（解释器 / AOT）**：`try { f() } catch ...` 在 `fn f` 之前报 `identifier not found: f`，声明后调用成功；`try { print(f) }` 同样运行期报错；声明前创建并提前调用的闭包 `let clos = fn() { return f() }; clos()` 报 `identifier not found: f`，等 `fn f` 执行后同一闭包调用成功返回结果；`fn g(){return h()}` 在 `h` 声明后调用成功；无类型顶层函数赋值 `f = 5` 后读取为 5、调用报 `not a function: INTEGER`。
- **CBE lowerer**：所有无类型顶层函数名在全局预声明为隐式活绑定（`fnVars`，`Var.Global/Implicit`），声明点仍在源码位置生成 `Assign{Define:true, FuncRef}`（`rt_cell_redefine`，写入闭包并清历史/类型约束）；因此声明执行前读取/调用/闭包提前调用走 `rt_cell_get_checked`/动态调用报运行期 `identifier not found`，声明执行后可用；不再有“未赋值函数静态直调”分支，全部走动态绑定。删除已不需要的 `collectAssignTargets` 与 `reflect` import；带参数类型标注的顶层函数不建 cell，仍走静态/重载路径，声明前顶层调用/引用与赋值仍编译期拒绝。
- **相关语义确认**：顶层 `transaction` 快照现在包含已声明的无类型函数活绑定；探针 `try { transaction { f = 5; g = 2; throw "boom" } } catch` 之后 `g: 1 f: FUNCTION`，解释器/AOT/CBE 一致，CBE 的 `TestLowerTransactionStmt` 顶层快照期望改为 `[f g]`；其他既有 `mark/restore/diff`、函数赋值、递归、`let` 复用和类型化函数行为未回归。
- **测试/示例**：新增 `examples/cbe/predecl_call.chpp`（声明前调用/值读取/闭包提前调用、声明后可用、函数值与别名、未来声明 `pong`、无类型 `mutable` 赋值覆盖、旧函数值捕获与重赋值、带类型参数 `typed` 静态可用、`later` 声明后可用、顶层 transaction 恢复函数绑定），三端 stdout 逐字节一致；新增 `TestCBackendPredeclCallExample`、`TestAOTParityPredeclCallCBEExample`。既有 `ir/ir_test.go` 因顶层函数声明新增初始化语句更新了语句计数/索引；`TestLowerFunctionAssignmentBinding` 改为断言所有无类型顶层函数为活绑定并新增带类型参数函数保持静态的断言；`TestLowerTransactionStmt` 顶层快照更新为 `[f g]`。
- **文档**：`docs/BACKEND.md` 第 57 轮支持表/不支持清单/已知限制/实现与测试清单、`docs/AOT_PARITY.md` 最后更新与第 57 轮补充、`cbe.go` 帮助、`CHANGELOG.md` 与本日志；在线文档站 `/doc/cbe/` 状态同步更新。

**验证**

- 定向：`go test ./ir -count=1` 通过（ok chronospp/ir 0.095s）；`go test ./ir -run 'TestLowerFunctionAssignmentBinding|TestLowerRejectsUnsupportedWithLine|TestLowerImplicitSpecialShadow'` 通过；根包定向 `TestCBackendPredeclCallExample|TestAOTParityPredeclCallCBEExample|TestCBackendFunctionAssignExample|TestAOTParityFunctionAssignCBEExample` 通过（ok chronospp 9.001s）；`examples/cbe/predecl_call.chpp` 解释器/AOT/CBE 手动输出逐字节一致；transaction 函数绑定恢复探针三端一致。
- 全量：`go test ./...` 首轮构建/vet/wasm/root 测试通过，但 IR 测试因新的顶层函数声明初始化语句导致 7 处断言失败；已按新语义更新测试并通过 `go test ./ir -count=1`。第二次全量 `go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全绿（`chpp version` = `Chronospp 2.5.1`）；`go test ./...` 全绿（root 460.989s，全量命令 509.7s）；`gofmt -l` 无输出。

**下轮建议**

- 带参数类型标注的顶层函数仍为静态/重载路径：声明前顶层调用/引用 CBE 仍编译期拒绝，可改为运行期 `identifier not found`（同时保留 declaration 后 overload 分派）；随后处理隐式给求值器特殊全局名 `map`/`filter`/`forEach`/`reduce`/`find`/`sort` 赋值与 `start()`/`close()` 并发及剩余内置模块 `server`/`requests`/`process`/`ffi`。

---

## 2026-12-25（第一百零三轮 / 自研后端第 56 轮）顶层函数名赋值三端对齐（CBE）

**做了什么**

- **未竟项检查**：本地 HEAD `b2c48d1`（远程 `93fe8561d5045f5c13504a868b6a2d38f974639f`、tag `v2.5.1-preview106`，CI 成功 22 资产、工作区干净），第 55 轮已完整发布，无未竟改动。按上轮建议与 `docs/BACKEND.md` 不支持清单选择“给顶层函数名赋值”（CBE 仍报 `chpp cbe does not support assigning to a function: f (line 2)`）。
- **语义探针（解释器 / AOT）**：A 声明前 `f = 5`、声明 `fn f(){return 1}` 输出 `pre 5` / `post fn f() {...} 1`；B `fn f; let f = 5` 输出 5（CBE 旧版已支持）；C 带类型参数顶层函数 `fn f(int x)` 赋值后 `f` 读为 5 但 `f(2)` 仍按 overloads 返回 2；D 嵌套函数内 `f = 9` 更新全局绑定，之后普通调用报 `not a function: INTEGER`；E 声明前调用未赋值函数 `try { f() } catch` 在解释器/AOT 为 `identifier not found: f`（CBE 未赋值函数保持原有带行号编译错误，本轮不改）；F 局部命名函数赋值 CBE 已支持。
- **CBE lowerer**：新增 `reflect` 驱动的 `collectAssignTargets`（遍历整个程序 AST，包括函数/闭包/类体，保守收集 `AssignExpression` 左值为 `Identifier` 的名字）；`lowerer` 新增 `fnVars map[string]*Var`；`LowerWithBase` 在 `predeclareImplicits` 前为被赋值且无参数类型标注的顶层函数调用 `newImplicitVar` 建立全局隐式 cell。顶层语句循环遇到该函数声明时不再跳过，而是追加 `ExprStmt{Assign{Var: v, Value: FuncRef{fn}, Define: true}}`，在源码声明点生成 `rt_cell_redefine`（覆盖并清历史/类型约束）。作用域查找自然让该名字的读取、调用、函数体内赋值走同一个全局 cell；未赋值函数仍走原 `FuncRef`/静态 `Call.Fn` 路径。`currentEnvFuncs` 跳过 `fnVars` 里的名字，使 `mark`/`restore`/`diff` 只按变量 cell 计数与比较（避免同一绑定被算两次）。带参数类型标注的顶层函数不建 cell，赋值仍命中原有 `l.funcs` 拒绝分支，报错带行号。
- **示例/测试**：新增 `examples/cbe/function_assign.chpp`，覆盖声明前赋值、声明覆盖、`type/str`、覆盖为闭包与非函数、`callerr not a function: INTEGER`、声明前读取/调用 `identifier not found`、嵌套函数 `setg` 更新全局、经互变绑定递归 `rec(5)`、`mark/restore` 计数 8、`let named = 5` 复用后再赋值；手动三端逐字节一致。新增 `TestCBackendFunctionAssignExample`、`TestAOTParityFunctionAssignCBEExample`、`ir.TestLowerFunctionAssignmentBinding`（检查全局隐式 `Var`、声明点 `Define` 赋值 `FuncRef`、调用为动态 `Ident`、未赋值函数保持静态 `Func.Fn` 直调）；`TestCBackendRejectsImplicitShadowing` 与 `TestLowerRejectsUnsupportedWithLine` 的函数赋值拒绝样例改为 `fn foo(int x) { return x }` + `foo = 2`。
- **文档**：`docs/BACKEND.md` 第 55→56 轮、首版不支持清单、第 56 轮实现说明与测试清单；`docs/AOT_PARITY.md` 最后更新、补齐第 55/56 轮补充说明；`cbe.go` 帮助（支持项与仍然拒绝清单）；`CHANGELOG.md` 与本日志；在线文档站 `polear234.github.io` 的 `/doc/cbe/` 状态段落同步为当前支持/缺口（struct、切片赋值、隐式变量、traveller、类/泛型等已在早前轮次解决）。

**验证**

- 定向：`go test ./ir -run 'TestLowerFunctionAssignmentBinding|TestLowerRejectsUnsupportedWithLine|TestLowerImplicitSpecialShadow' -count=1` 通过（ok chronospp/ir 0.078s）；`go test . -run 'TestCBackendFunctionAssignExample|TestAOTParityFunctionAssignCBEExample|TestCBackendRejectsImplicitShadowing' -count=1` 通过（ok chronospp 3.270s）；`examples/cbe/function_assign.chpp` 解释器/AOT/CBE 手动输出逐字节一致。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全绿，`chpp version` = `Chronospp 2.5.1`；`go test ./...` 全绿（root 360.436s，全量命令 397.8s）；`gofmt -l` 对改动 Go 文件无输出。

**下轮建议**

- 继续 CBE 缺口：声明前调用未赋值顶层函数从编译期错误改为可 catch 的运行期 `identifier not found`（当前 E 仍与解释器/AOT 不一致，本轮仅按“被赋值函数”建立活绑定以避免扩大回归面）；随后处理隐式赋值给 `map`/`filter`/`forEach`/`reduce`/`find`/`sort`、`start()`/`close()` 并发及剩余内置模块 `server`/`requests`/`process`/`ffi`。

---

## 2026-12-25（第一百零二轮 / 自研后端第 55 轮）求值器特殊全局名的隐式赋值三端对齐

**做了什么**

- **未竟项检查**：本地 HEAD `1b4569b`（远程 `56992214521033b4b937e3633325bcc5bdeb1c1f`、tag `v2.5.1-preview105`；chmm 格式升级已发布并 CI 成功），`git status` 干净；无未竟 CBE 改动。从 `docs/BACKEND.md` 的不支持清单和上轮“下一步”选择缺口：CBE 仍拒绝隐式赋值给求值器特殊全局名。
- **语义确认（解释器 / AOT 探针）**：`mark = 1`、`restore = 7`、`diff = "D"`、`withSnapshot = [1,2]`、`Timeline = 9`、`prints = 5` 均可在解释器中隐式创建变量并读取；赋值前读取报 `identifier not found`；`mark/restore/diff` 命名调用在变量绑定后仍特殊拦截（AOT 已一致）。`withSnapshot`/`Timeline` 在解释器中同样无条件特殊拦截，但 AOT 在同名隐式变量赋值后调用报 `not a function: INTEGER`，已在本轮同步修正。
- **CBE lowerer**：`implicitShadowReserved` 去掉 `mark`/`restore`/`diff`/`withSnapshot`/`Timeline`/`prints`；upper predeclare 照常为这些名字建未定义隐式 cell（赋值前读取走 `rt_cell_get_checked`，首次赋值后为变量值；函数内/闭包共享 cell）。`mark`/`restore`/`diff`/`withSnapshot`/`Timeline` 的命名调用仍先于作用域查找走特殊 IR；`prints` 在独立 CLI 无任务输出缓冲时按普通变量调用。`start`/`close`/`startTime`/`inputs` 与全局高阶函数名 `map`/`filter`/`forEach`/`reduce`/`find`/`sort` 仍保留 `implicitShadowReserved`，给顶层函数名赋值仍拒绝。
- **AOT 修正**：在 `emitCall` 的早期特殊形式 switch（实参求值/变量查找之前）加入 `withSnapshot`/`Timeline` 分支，按原辅助函数生成 `aotWithSnapshot(...)`/`aotTimelineCtor(...)`；移除通用路径里被遮蔽后不可达的旧分支。这样即使同名隐式变量已赋值，调用仍与解释器一致走特殊形式。
- **示例/测试**：新增 `examples/cbe/implicit_special_shadow.chpp`（覆盖 6 个名字赋值前读取错误、赋值后读取、`mark`/`restore`/`diff` 调用与变量并存、函数内 `bumpMark` 更新共享变量、withSnapshot/Timeline 调用与变量并存、prints 赋值与函数值调用、读取快照别名），`TestCBackendImplicitSpecialShadowExample`、`TestAOTParityImplicitSpecialShadowCBEExample`、`ir/ir_test.go` 的 `TestLowerImplicitSpecialShadow`。手动三端运行输出逐字节一致。
- **文档**：`docs/BACKEND.md`（第 55 轮支持/限制/测试）、`docs/AOT_PARITY.md`（最后更新、第 26/27 行备注修正、新增特殊全局名隐式赋值行）、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 定向：`go test ./ir -run 'TestLowerImplicitSpecialShadow|TestLowerImplicitBuiltinShadow' -count=1` 通过（ok chronospp/ir 0.076s）；根包定向（新 CBE/AOT 测试 + `TestCBackendRejectsImplicitShadowing` + `TestCBackendImplicitBuiltinShadowExample` + `TestAOTParityWithSnapshotTimelineCBEExample` + `TestCBackendWithSnapshotTimelineExample`）通过（ok chronospp 9.465s）；示例三端手动运行一致。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build` 全绿；`chpp version` = `Chronospp 2.5.1`；`go test ./...` 全绿（root 399.282s，全量命令 443.3s）；`gofmt -l` 对改动 Go 文件无输出。

**下轮建议**

- 继续缺口：隐式赋值给 `map`/`filter`/`forEach`/`reduce`/`find`/`sort`（全局高阶函数特殊形式与变量绑定后的调用切换；当前 AOT 已有不一致需先修）、给顶层函数名赋值、`start()`/`close()` 并发、其余内置模块 `requests`/`server`/`process`/`ffi`、前缀/表达式位置 `++`/`--`。

---

## 2026-12-24（第一百零一轮 / 自研后端第 54 轮）表达式位置 match 分支逃逸三端对齐

**做了什么**

- **未竟项检查**：本地 HEAD `04c71c7`（远程 `e0db8aaf`、tag `v2.5.1-preview103`，CI 成功 22 资产），`git status` 干净；第 53 轮 `ui` 模块已发布，无未竟项。从 `docs/BACKEND.md` 不支持清单选择“表达式位置 match 分支内 return/break/continue”（AOT 已支持并有 `TestAOTParityMatchExprEscapes`，CBE 仍拒绝）。
- **语义确认**：先用解释器探针确认：表达式 match 分支内 `return` 产出 `RETURN_VALUE` 值对象作为 match 值（`let x = match...{return 1}` → `x` 为 RETURN_VALUE），函数隐式返回边界只解一层 ReturnValue；显式 `return x` 的包装与边界解包互相抵消，若 `x` 本身是 ReturnValue 值对象则保留；`break`/`continue` 在 match 分支内产出 BREAK/CONTINUE 值对象、不打断外层循环；嵌套函数体恢复普通 return；顶层表达式 match 也允许产出值对象；嵌套语句 match 在外层表达式 match 分支内同样产出外层值对象（`nested [7, RETURN_VALUE]`）。
- **C 运行时**：`RtTag` 增加 `RT_RETURN_VALUE=17`/`RT_BREAK=18`/`RT_CONTINUE=19`，`RtValue` 增加 `RtReturnValue *retval`；新增 `RtReturnValue` 结构、`rt_return_value`/`rt_break_value`/`rt_continue_value`/`rt_unwrap_return_value`；`rt_typename`、`rt_repr_string`（ReturnValue 输出内部值、Break 输出 break、Continue 输出 continue）、`rt_fprint_val`、`rt_values_equal`（按 retval 指针身份）加入新标签；hash key 仍拒绝；`rt_truthy` 默认对象为真。
- **CBE 生成器**：`cgen.matchStack []matchCtx`（label/result/loopBase/tryBase）；`matchExpr` 为每个分支生成唯一标签并在分支代码生成期间 push matchCtx，分支正常结束仍 `mres = _res`，逃逸经 `goto` 跳过赋值直接到标签，之后恢复 `_res` 并返回 `mres`。`emitMatchEscape`：分支内存在 try/transaction 时用新 flow 码 4（return value）/5（break value）/6（continue value）写入顶层 try 的 flow/ret 并 goto finally，否则直接写 match result 并 goto match 标签；`emitFlowDisposition` 在 tryStack 回到 match 入口层级时识别 4/5/6 落到 match 标签，仍向更内层 try 传播。`emitReturnStmt` 在 match 内先包装 `rt_return_value(expr)`；`emitBreakStmt`/`emitContinueStmt` 只在 `len(loopElse) > match.loopBase`（目标循环位于分支内）时走原控制流，否则包装值对象。`emitFunctionBody` 隐式返回 `rt_unwrap_return_value(_res/bodyRes)`；显式 return 不变；`emitFunction`/`emitClosure` 重置 matchStack 保证嵌套函数恢复普通 return。
- **lowerer/IR 测试**：`lower.go` 删除 match 内 return/break/continue 拒绝，保留模块顶层 return 拒绝与普通顶层 return/无循环 break 拒绝（在 matchDepth>0 时允许）；`ir/ir_test.go` 删除三个旧拒绝样例，新增 `TestLowerMatchExpressionEscapes`（函数/顶层/循环表达式 match 的 ReturnStmt/BreakStmt/ContinueStmt IR）。
- **示例/测试**：直接复用 `examples/aot_match_escape_demo.chpp` 时 CBE 因顶层 `lam` 重复定义被拒（既有顶层函数重定义限制）；新增 `examples/cbe/match_expr_escape.chpp`（重命名 `lamA`/`lamB`，其余语义保留）并新增 `TestCBackendMatchExprEscapeExample`、`TestAOTParityMatchExprEscapesCBE`，三端逐字节一致。额外探针覆盖 try/finally、transaction、嵌套 match、分支内循环 break：CBE 与解释器完全一致；AOT 对该探针中的 try/finally 内 match break/continue 报 `break is not in a loop`，未纳入三端示例，留作后续候选缺口。
- **文档**：`docs/BACKEND.md`（第 54 轮支持表/已知限制/不支持清单/测试清单）、`docs/AOT_PARITY.md`（最后更新、match 行、第 54 轮补充）、`cbe.go` 帮助、`CHANGELOG.md`、本日志。

**验证**

- 定向：`go test ./ir -run TestLowerMatch -count=1` 通过（ok chronospp/ir 0.102s）；`go test . -run 'TestCBackendMatchExprEscapeExample|TestAOTParityMatchExprEscapesCBE' -count=1` 通过（ok chronospp 26.947s）；解释器/CBE 手动探针输出逐字节一致。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 406.486s，全量命令 449.3s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续缺口：剩余内置模块 `requests`/`server`/`process`/`ffi`、求值器特殊全局名隐式遮蔽、顶层函数名赋值、`start()/close()` 并发、前缀/表达式位置 `++/--`；另可评估修复 AOT 在表达式 match 分支内 try/finally 的 break/continue 生成问题（本轮探针暴露）。

---

## 2026-12-24（第一百轮 / 自研后端第 53 轮）`ui` 模块三端对齐 + 测试 UI 状态重置

**做了什么**

- **未竟项检查**：本地 HEAD `d868298`（远程 `eaa8f472`、tag `v2.5.1-preview102`，CI 成功 22 资产），`git status` 干净；第 52 轮普通内置隐式遮蔽已发布，无未竟项。从 `docs/BACKEND.md` 剩余内置模块缺口中选择 `ui`（纯元素树/HTML 渲染逻辑，不依赖网络/GUI 宿主），实现完整 `ui` 模块。
- **CBE 值模型/运行时**：`runtime_c.txt` 的 `RtTag` 增加 `RT_UI=16`，`RtValue` 增加 `RtUi *ui`，新增 `RtUiAttr`/`struct RtUi`；`rt_typename` 返回 `UI_ELEMENT`，`rt_repr_string`/`rt_fprint_val` 输出 `<ui tag id=eN>`，`rt_values_equal` 按实例指针比较；`rt_hash_key_of` 默认仍拒绝 UI 元素作键；在 `rt_method` 前向声明并分派 `rt_ui_method`（`update`/`set`/`id` 与错误文案对齐）。
- **CBE ui 模块实现**：通过 Python 生成器从 `interpreter/builtin_ui.go` 提取 HTML 头尾（内联 CSS/JS，原样逐字节），插入 `rt_ui_ctor`/`rt_ui_html`/`rt_ui_write_el` 等实现到 `runtime_c.txt`（插入点 `rt_builtin_module` 前）；`rt_builtin_module("ui")` 注册 15 个导出，共用 `rt_ui_ctor` 按闭包 name 分派。构造器与 Seq 顺序：title/text 先 registerElement；button/input/checkbox/slider/select 先 registerCallback（仅普通 RT_FUNCTION，排除 bound/builtin）再 registerElement；row/card 不注册且返回 nil；select/列表子元素不注册 ID。HTML 标签、默认值、转义、slider 内联 oninput JS 等按解释器逐段对照实现；lowerer 的 `isBuiltin`/错误提示加入 `ui`，`cbe.go` 帮助同步。
- **测试基础设施修复**：调查第 51 轮记录的 `TestAOTParityUIModule -count=3` 间歇失败，发现根因是 `aotCompareScript` 在当前进程内直接运行解释器、UI 全局 `uiState` 未重置，重复运行/前面用例的 UI root 与 Seq 残留导致解释器输出多出遗留元素（不是 Attr map 遍历顺序；属性 map 实际上没有输出）。在 `aotCompareScript`、`cbeCompareScript`、`cbeCompareScriptInput` 跑解释器前调用 `interpreter.ResetUI()`；`TestAOTParityUIModule -count=3` 实测稳定通过（28.653s）。
- **测试/文档**：新增 `TestCBackendUIModuleExample`（`examples/aot_ui_demo.chpp` 解释器/CBE 全量逐字节对比，首轮即通过）；更新 `docs/BACKEND.md`、`docs/AOT_PARITY.md`（含第 51 轮猜测纠正）、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证过程**

- `go build -o chpp.exe .` 成功；手动 `chpp cbe examples/aot_ui_demo.chpp -o ...` 编译执行成功（534522 字节，含完整 HTML 长度一致 5093 字符首行观察）。
- 定向：`go test -run TestCBackendUIModuleExample .` 通过（ok chronospp 2.491s）；`go test -run '^TestAOTParityUIModule$' -count=3 .` 通过（ok chronospp 28.653s）。
- 全量验证：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 406.755s，全量命令 449.4s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续缺口：剩余内置模块 `requests`/`server`/`process`/`ffi`、表达式位置 match 分支逃逸、`start()/close()` 并发、求值器特殊全局名隐式遮蔽与顶层函数名赋值；另可移植 `ui` 到 WASM？非当前主线。

---

## 2026-12-24（第九十九轮 / 自研后端第 52 轮）普通内置函数名的隐式遮蔽三端对齐

**做了什么**

- **未竟项检查**：本地 HEAD `2d108b1`（远程 `f87fb5e1`、tag `v2.5.1-preview101`，CI 成功 22 资产），`git status` 干净；第 51 轮未知调用实参顺序已发布，无未竟项。从 `docs/BACKEND.md` 不支持清单中的“隐式给内置/特殊全局名赋值编译期拒绝”推进，选择**普通内置函数名**（`cBuiltins`，不含求值器特殊全局名）作为本轮里程碑。
- **IR/lowerer**：`ir.go` 新增 `ShadowedIdent{Name, Var, LineNo, Typ}`；`captures.go` 的 `walkExprRefs` 采集 `ShadowedIdent.Var`；`implicitShadowReserved` 只保留求值器特殊全局名（`map/filter/forEach/reduce/find/sort`、`mark/restore/diff/withSnapshot/Timeline`、`start/close/startTime`、`prints/inputs`）；普通 `cBuiltins` 名允许隐式预声明。lowerer 的标识符读取与 `CallExpression` 在绑定为隐式变量且名为普通内置时分别生成 `ShadowedIdent` / `Call{Callee: ShadowedIdent}`（动态 callee 路径先取 callee 再求值实参）；给特殊全局名隐式赋值时改为 `chpp cbe does not support implicitly shadowing a special global: X`。
- **CBE 运行时**：`rt_cell_get_or_builtin(cell, name)` 在 cell 未定义时回退 `rt_builtin_value(name)`，已定义取 cell 值（对齐解释器 env 查找先于 builtins）。赋值前 `len([1,2,3])` 调用内置函数值；赋值后 `len = 3` 再调用先求值实参、报 `not a function: INTEGER`；保存 `let original = len` 得到 BUILTIN；闭包和函数共享隐式 cell；函数内 `print = 5` 遮蔽局部内置、保存的 show 仍可打印。
- **AOT**：实现三端一致时发现 AOT 也未回退隐式遮蔽普通内置名——顶层/隐式局部绑定名为普通内置时读取改用 `aotEnvReadOr(owner, name, aotBuiltinValue(name))`，带参调用改用 `aotCall(aotEnvReadOr(...), args...)`；`aotBuiltinValues` 补充 `assert/assertEq/assertThrows`；新增 `aotRegularBuiltin` 判定（排除特殊名）；显式顶层 `let` 声明前读取内置名也获得回退。
- **测试/文档**：新增 `examples/cbe/implicit_builtin_shadow.chpp`、`TestCBackendImplicitBuiltinShadowExample`、`TestAOTParityImplicitBuiltinShadow`、`ir` 的 `TestLowerImplicitBuiltinShadow`；`TestCBackendRejectsImplicitShadowing`/`TestLowerRejectsUnsupportedWithLine` 的拒绝样例改为 `start = 1`；更新 `docs/BACKEND.md`（当前说明/赋值行/不支持清单/第 52 轮说明与测试清单）、`docs/AOT_PARITY.md`（第 46 轮行、普通内置隐式遮蔽新行、第 52 轮补充）、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证过程**

- 手动探针：解释器输出与 `examples/cbe/implicit_builtin_shadow.chpp` 一致（`pre len: 3 BUILTIN`、`saved type: BUILTIN`、`shadow len: 3 INTEGER`、`len call: not a function: INTEGER`、`abs: 5 INTEGER`、`min before: 2 BUILTIN`、`min after: -1 FUNCTION`、`saved fn: FUNCTION -1`、`global before: 7`、`global after: 0`、`closure: custom`、`type str after: BUILTIN`、`print value: 5`、`print err: not a function: INTEGER`、`after function print still builtin: BUILTIN`）。
- 定向：`go test -run 'TestCBackendImplicitBuiltinShadowExample|TestAOTParityImplicitBuiltinShadow|TestCBackendRejectsImplicitShadowing' .` 通过（ok chronospp 4.879s）；`go test -run 'TestLowerImplicitBuiltinShadow|TestLowerRejectsUnsupportedWithLine' ./ir` 通过；扩展 print 遮蔽后三端测试再次通过（ok chronospp 5.327s）。
- 全量验证：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 426.710s，全量命令 474.6s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续缺口：求值器特殊全局名的隐式遮蔽（`start`/`mark`/`map` 等，需统一特殊形式的运行时回退）、顶层函数名赋值、UI 模块（先解决属性 map 顺序不稳定：既有 `TestAOTParityUIModule -count=3` 失败记录）、表达式位置 match 逃逸、`start()/close()` 并发。

---

## 2026-12-24（第九十八轮 / 自研后端第 51 轮）未知/未解析函数调用实参求值顺序三端对齐（AOT 补齐）

**做了什么**

- **未竟项检查**：本地 HEAD `c3ba983`（远程 `5864ae22`、tag `v2.5.1-preview100`，CI 成功 22 资产），`git status` 干净；第 50 轮 `thisMemberHint` 已发布，无未竟项。从 `docs/AOT_PARITY.md` 与 `docs/BACKEND.md` 记录的既有差异“未知函数调用带实参时 AOT 先求值实参”推进，解释器/CBE 已有正确顺序作为 oracle。
- **AOT 运行时**：新增 `aotEnvOverCallChecked(env, name, argsFn)`（检查 `env.overloads[name]` 非空或 `env.vars[name]` 非 nil；不满足先 `aotUnknownIdent` 并返回，满足才 `argsFn()` 求值实参并调用 `aotEnvOverCall`）与 `aotEnvCallDualChecked(env, name, argsFn)`（沿 `env.parent` 找普通绑定，缺失先 `aotUnknownIdent`，存在则求值实参后调用 `aotEnvCallDual`）。
- **AOT 生成器**：`aot.go` 的未知调用回退、`localDefFlags` 局部声明前回退、顶层普通绑定/变量函数调用带参路径改用 checked 版本（实参包成 `func() []any { return []any{...} }` thunk）；无参调用不变；普通非函数变量调用仍先求值实参再报 `not a function: T`。
- **探针/测试**：新增 `examples/aot_unknown_call_order_demo.chpp` 覆盖：`field(side("f"))`/`helper(side("m"))` 漏写 `this.` 先报成员提示且不打印 `SIDE-*`；`missing(side("u"))`/`x(side("v"))`/`nothing()` 先报未知 callee；`num(side("n"))`（`num=7`）先打印 `SIDE-n` 再报 `not a function: INTEGER`。修改后解释器/AOT/CBE 三端输出逐字节一致（期望输出：`field: identifier not found: field（类 A 的字段，这里要写 this.field）`、`method: identifier not found: helper（类 A 的方法，这里要写 this.helper()）`、`unknown: identifier not found: missing`、`SIDE-n`、`num: not a function: INTEGER`、`var: identifier not found: x`、`generic: identifier not found: nothing`）。
- **测试/文档**：新增 `TestAOTParityUnknownCallEvalOrder`、`TestCBackendUnknownCallEvalOrderExample`；更新 `docs/AOT_PARITY.md`（未定义标识符行、第 50 轮备注、第 51 轮补充）、`docs/BACKEND.md`（第 51 轮说明与测试清单）、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 定向：`go test -run 'TestAOTParityUnknownCallEvalOrder|TestCBackendUnknownCallEvalOrderExample' .` 通过（ok chronospp 4.775s）。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 397.354s，全量命令 440.1s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 缺口：剩余内置模块 `requests/server/process/ffi/ui`（`ui` 可先做，注意解释器/AOT 渲染属性 map 顺序需先确定；本轮实测 `TestAOTParityUIModule -count=3` 出现失败，疑似 map 顺序不稳定）、表达式位置 match 分支逃逸、`start()/close()` 并发。

---

## 2026-12-24（第九十七轮 / 自研后端第 50 轮）类方法 `thisMemberHint` 三端对齐

**做了什么**

- **未竟项检查**：本地 HEAD `7e76cf2`（远程 `57163117`、tag `v2.5.1-preview99`，CI 成功 22 资产，`git status` 干净）；第 49 轮语句位置 match 逃逸已完整验证发布，无未竟项。从 `docs/BACKEND.md` 标识符解析/已知限制中的“`thisMemberHint` 专属提示未实现”缺口推进。
- **IR/lowerer**：`UnknownIdent` 新增 `ThisVar *Var`（可为 nil）；lowerer 在未知标识符读取与未知函数调用两处都把当前 `l.thisVar` 填入；`walkExprRefs` 采集 `UnknownIdent.ThisVar`，让方法内匿名/命名闭包也捕获 `this` cell 并在错误路径可用。
- **CBE 运行时**：`cbackend.go` 对带 `ThisVar` 的 `UnknownIdent` 生成 `rt_this_unknown_hint(rt_cell_get(cbv_this), name)`；`runtime_c.txt` 新增 helper，按实例实际类（`inst->cls`）用 `rt_field_find` 查实例字段、查类自身 `methods` 表，分别生成与解释器 `thisMemberHint` 完全一致的字段/方法提示，否则回退通用 `identifier not found`（全程可 `try/catch`，带语句行号）。
- **AOT 运行时/代码生成**：新增 `aotUnknownIdent(env, name)`，沿 env 链找最近 `this` 绑定；若为 `*aotInstance` 则按 `inst.fields` 与 `inst.class.methods` 判定字段/方法提示。`aotEnvReadDual` / `aotEnvOverCall` 找不到绑定时改走该 helper。方法代码生成中把 `this`/`super` 写入方法 env（对照解释器方法环境），使方法内闭包沿 env.parent 也能拿到 `this`。
- **三端探针**：修改前 CBE/AOT 仅报通用 `identifier not found`，解释器对 `A` 实例的 `field`/`helper` 给出提示；修改后 `examples/cbe/this_hint.chpp` 三端逐字节一致：A 实例字段/方法/闭包提示，B（继承 A 但自身无该字段/方法）仍通用错误，D 同名隐式局部（首次赋值前读取）提示，C `this.hit` 动态字段提示，方法外通用错误；非成员未知函数 `missing()` 通用错误。也确认父类默认字段不复制/自身方法表语义与解释器一致。
- **测试/文档**：新增 `TestCBackendThisMemberHintExample`、`TestAOTParityThisMemberHint`、`ir/ir_test.go` 的 `TestLowerUnknownIdentThisHint`；更新 `docs/BACKEND.md`（当前子集标第 50 轮、标识符解析行、已知限制、第 50 轮说明与测试清单）、`docs/AOT_PARITY.md`（新增三端对齐行、第 46 轮记录的旧限制移除、第 50 轮补充）、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证过程**

- 定向：`go test -run TestLowerUnknownIdentThisHint ./ir` 通过；`go test -run 'TestCBackendThisMemberHintExample|TestAOTParityThisMemberHint' .` 通过（ok chronospp 5.020s）。
- 手动三端探针输出逐字节一致（见上）。
- 全量验证：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 389.267s，全量命令 430.8s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出（`ir/lower.go` 已 gofmt）。

**下轮建议**

- 继续 CBE 缺口：`start()/close()` 并发任务、剩余内置模块 `requests/server/process/ffi/ui`、表达式位置 match 分支逃逸、`this` 之外未知标识符的其余顺序细节。
- 既有差异：AOT 未知函数调用带实参时仍先求值实参再报 callee 错误（CBE/解释器先报错不求值）；可在后续轮次对齐。

---

## 2026-12-24（第九十六轮 / 自研后端第 49 轮）语句位置 `match` 分支逃逸控制流（CBE）

**做了什么**

- **未竟项检查**：本地 HEAD `2acef2c`（远程 `24a82104`、tag `v2.5.1-preview98`，CI 成功 22 资产），`git status` 干净；上一轮 `x++`/`x--` 已完整验证并发布，无未竟项。从 `docs/BACKEND.md` 不支持清单选择“match 分支内直接 return/break/continue”，先完整实现**语句位置**（与现有 AOT `emitMatchStmt` 及解释器语句语义对齐），表达式位置仍显式编译期拒绝。
- **IR / lowerer**：`ir.go` 新增 `MatchStmt`；`lower.go` 的 `ExpressionStatement` 对 `*ast.MatchExpression` 调用新 `lowerMatchStmt`，抽出 `lowerMatchParts`（先降低 value/全部条件，再降低分支体）共用；语句 match 不进入 `matchDepth`/`matchLoopBases`，所以 `return` 按函数上下文、`break`/`continue` 按外层 `loopDepth` 正常检查；分支内嵌套的表达式 match 走原 `lowerMatch`，仍然拒绝逃逸；`captures.go` 的 `walkStmtRefs` 遍历 MatchStmt 的 value/conditions/分支体。
- **C 后端**：新增 `emitMatchStmt`，在 `emitStmt` 的 `ReturnStmt` 前分派；直接向主语句流发出 `_res = rt_nil()`、一次 value 求值临时变量和 `if/else if` 链（条件按顺序惰性 `rt_match_values_equal`），每个分支体开始 `_res = rt_nil()` 后 `emitStmts`；无 case 命中且无 default 保持 nil；分支内 `return`/`break`/`continue` 使用与普通 C 语句完全相同的 `emitReturnStmt`/`emitBreakStmt`/`emitContinueStmt`，自然继承 tryStack/finally flow 与循环 else 标志。与表达式 `matchExpr` 的 GNU statement expression + `captureStmts` 路径互不影响。
- **语义验证**：新增 `examples/match_stmt_escape_demo.chpp` 覆盖普通 return、隐式返回（函数最后是 match，分支值成为隐式返回；无匹配 nil）、while 中 continue/break、for-in 中 continue/break、嵌套语句 match 内层 return、try/finally 中的 continue/break 与 return 穿透 finally 输出；探针运行三端输出逐字节相同。
- **测试/文档**：新增 `TestCBackendMatchStmtEscapeExample`、`TestAOTParityMatchStmtEscape`、`ir/ir_test.go` 的 `TestLowerMatchStatementEscapes`（断言 `MatchStmt` 及 Return/Break/Continue 节点；既有 `TestLowerMatchExpression`/表达式位置拒绝用例不变）；更新 `docs/BACKEND.md`（支持表 match 行、不支持清单改为表达式位置、已知限制、第 49 轮说明、测试清单）、`docs/AOT_PARITY.md` 顶行与第 49 轮补充、`README.md` 模式匹配行、`cbe.go` 帮助（两处 match 说明与暂不支持清单）、`CHANGELOG.md` 与本日志。

**验证过程**

- `go build -o chpp.exe .` 成功；`go test -run TestLowerMatch ./ir` 通过。
- 手动三端编译/运行 `examples/match_stmt_escape_demo.chpp`：解释器、AOT 产物、CBE 产物 stdout 逐字节一致（包含 `classify: one two many`、`implicit: one two nil NIL`、`loop: 5 [1, 3, 4]`、`for: [0, 100, 2, 102]`、`nested: inner outer-default fallthrough`、`try: [fin1, fin2]`、`ret-fin`、`retTry: ret`、`done`）。
- 全量验证：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 369.665s，全量命令 409.6s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 缺口：表达式位置 match 分支逃逸（需引入 ReturnValue/Break/Continue 值对象与函数边界解包，工作量较大）、`start()/close()` 并发任务、剩余内置模块 `requests/server/process/ffi/ui`、`thisMemberHint` 错误提示等。

---

## 2026-12-24（第九十五轮 / 自研后端第 48 轮）语句级自增/自减糖 `x++` / `x--`

**做了什么**

- **未竟项检查**：本地 HEAD `99497aa`（远程 `fa37d82e`、tag `v2.5.1-preview97`，CI 成功 22 资产），`git status` 干净；上一轮 `%=` 已完整验证并发布，无未竟项。从 `docs/BACKEND.md` 不支持清单选择 `++`/`--`，做成小而完整的三端特性。
- **解析策略**：`++`/`--` 已在 lexer/token 中存在但未接入 parser。为避免解释器支持表达式而 AOT 不支持表达式赋值造成三端不一致，先实现**语句级糖**：`parseExpressionStatement` 在语句表达式解析后若 peek 为 `INCREMENT`/`DECREMENT` 且目标为 `Identifier`/`IndexExpression`/`PropertyExpression`（排除 `super` 属性），消费运算符并合成 `AssignExpression{Token: PLUS_ASSIGN/MINUS_ASSIGN, Left: 原表达式, Value: IntegerLiteral 1}`（Token 行号取运算符行）；代码生成/求值完全复用现有 `+= 1` / `-= 1` 路径，解释器/AOT/CBE 无需后端特判。
- **拒绝路径**：字面量/调用/普通表达式/前缀 `++x`/表达式位置 `let y = x++`、`print(x++)`/`super.x++` 解析报错（非法目标给出带行号消息）；三端共享同一 parser，保持编译期显式拒绝。
- **示例/测试**：新增 `examples/incdec_demo.chpp`（变量、数组下标、字典下标、实例字段、方法 `this.n++`、while 循环、float 1.5→2.5、字符串 `s++` 走 `+= 1` 拼接 `"a1"`）、`TestCBackendIncDecExample`、`TestAOTParityIncDec`、`parser` 的 `TestParseIncDecStatementSugar`/`TestParseIncDecRejectsInvalidForms`、解释器 `interpreter/incdec_test.go` 的 `TestIncDecStatementSugar`/`TestIncDecSugarPropagatesTargetError`（下标越界错误传播）。
- **文档**：`docs/BACKEND.md`（第 48 轮、赋值行、不支持清单改为“前缀或表达式位置 `++`/`--`”、测试清单）、`docs/AOT_PARITY.md` 第 48 轮补充、`README.md` 语法糖行、`cbe.go` 帮助、`CHANGELOG.md`、本日志。

**验证过程**

- `go build -o chpp.exe .` 成功；`go test -run TestParseIncDec ./parser`、`go test -run TestIncDec ./interpreter` 通过。
- 手动三端编译/运行 `examples/incdec_demo.chpp`：解释器、AOT 产物、CBE 产物 stdout 逐字节一致（输出 `x: 3`、`y: 8`、`arr: [2, 2, 2]`、`dict: 6 7`、`prop: 4 5`、`float: 2.5 FLOAT`、循环 `0/1/2`、`sugar: a1`、`done`）。
- 全量验证：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 370.121s，全量命令 410.5s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 缺口：前缀/表达式位置 `++`/`--`（需同步 AOT 表达式赋值能力）、`start()/close()` 并发任务、剩余内置模块 `requests/server/process/ffi/ui`、match 分支逃逸控制流；或在确认 AOT 表达式赋值方案后补齐表达式位置自增/自减。

---

## 2026-12-24（第九十四轮 / 自研后端第 47 轮）复合赋值 `%=` 三端补齐

**做了什么**

- **未竟项检查**：开始时本地 HEAD `bb43ec5`（远程 `655fefb`、tag `v2.5.1-preview96`，CI 成功 22 资产），`git status` 干净；无未提交/未验证项。确认 `docs/BACKEND.md` 不支持清单中的 `%=`；解释器/AOT/CBE 已有其余复合赋值，仅缺词法/解析及解释器/AOT 的 `%` 映射，选它作为小而完整的三端里程碑。
- **词法/解析**：`token` 新增 `MOD_ASSIGN = "%="`；lexer 在 `%` 分支先检查 peek `=`，生成 `MOD_ASSIGN` 后前进，否则仍生成 `MOD`；parser precedence/infix 表加入 `MOD_ASSIGN`，沿用 `parseAssignExpression`（token 保留 `%=`）；新增 lexer `TestLexerModuloAssign`、parser `TestParseModuloAssign` 同时验证 `%=` 与普通 `%`。
- **解释器/AOT/CBE**：`compoundOperator` 新增 `MOD_ASSIGN -> "%"`；`aotCompoundHelper` 新增 `MOD_ASSIGN -> "aotMod"`；CBE lowerer 的 `"%=" -> "%"` 路径此前已存在，现在解析器能产生对应节点；探针与正式示例在解释器/AOT/CBE 三端逐字节一致。
- **覆盖语义**：变量、数组下标、字典下标、实例字段；RHS 先求值（`calls` 计数验证）；负整数 `-7 % 3 == -1`；float `10.5 %= 3` 结果 `1 FLOAT`（对齐解释器既有 float 取模的截断语义）；除零错误 `modulo by zero` 可 catch 且变量保持原值。
- **示例/测试**：新增 `examples/compound_mod_demo.chpp`、`TestCBackendCompoundModExample`、`TestAOTParityCompoundMod`、`interpreter/compound_mod_test.go`（`TestCompoundModuloAssignment`、`TestCompoundModuloAssignmentByZero`）；lexer/parser 定向测试通过。
- **文档**：`docs/BACKEND.md`（第 47 轮、赋值行、不支持清单移除 `%=`、第 47 轮说明与测试清单）、`docs/AOT_PARITY.md` 下标复合赋值行/第 47 轮补充、`README.md` 语法糖行、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证过程**

- `go build -o chpp.exe .` 成功；`go test ./lexer ./parser ./interpreter` 全部通过。
- 三端手动编译/运行 `examples/compound_mod_demo.chpp`：解释器、AOT 产物、CBE 产物 stdout 逐字节一致；`gofmt -l` 对相关文件无输出（`token.go`/`parser.go` 已格式化）。
- 全量验证：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 364.570s，全量命令 404.3s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 缺口：`start()/close()` 并发任务、`++`/`--`（parser 未实现）、剩余内置模块 `requests/server/process/ffi/ui`、match 分支逃逸控制流；以及 AOT 不支持表达式位置赋值（`let r = (x = 1)`）的记录/候选改进。

---

## 2026-12-24（第九十三轮 / 自研后端第 46 轮）隐式创建变量与未声明标识符运行时错误（CBE）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `c50e552`（远程 `9ee0c7d`、tag `v2.5.1-preview95`，CI 成功 22 资产），`git status` 干净；从 `docs/BACKEND.md` 不支持清单选「隐式创建变量」，同时验证既有 AOT 隐式变量示例，补上完全未声明标识符/调用的运行时错误。
- **IR/lowering**：新增 `Var.Implicit`、`UnknownIdent`（未绑定标识符读取/调用改生成运行时错误，调用先报 callee 错误再求值实参）；未声明赋值目标的 RHS 先降低再登记隐式变量，避免 `len = len([1])` 的 RHS 解析错位（内置/特殊全局名与顶层函数名赋值改为编译期带行号拒绝）；新增同环境预扫描 `predeclareImplicits`（递归 if/while/try/match/事务与 for-else，跳过函数/类方法/for 循环体等独立环境），顶层、函数/闭包体、各 `lowerBlockSameScope` 块入口调用；只在作用域无既有绑定时登记，显式 let/const 后续复用同一 cell。
- **C 运行时**：`RtCell` 增加 `defined`；新增 `rt_cell_new_undefined`、`rt_cell_get_checked`、`rt_cell_is_defined`；`rt_cell_set/declare/declare_infer/redefine` 置 defined；`rt_cell_assign` 首次写入未定义 cell 不压历史、之后压历史；`rt_mark_new` 增加 `defs` 参数并按 defined 过滤快照条目；`rt_mark_diff` 跳过尚未定义的当前变量；transaction 生成代码记录入口 defined 并在回滚时只恢复入口已定义变量。
- **C 代码生成**：隐式变量 cell 初始化用 `rt_cell_new_undefined()`，读取/复合赋值/流变量/特殊 cell 属性/方法先用 `cellReadExpr`/`checkImplicitCell` 做 defined 检查；`*ir.UnknownIdent` 生成 `rt_errorf("identifier not found: %s")`；mark/restore/transaction 代码生成传递 defined 信息。
- **示例/测试**：新增 `examples/cbe/implicit_vars.chpp`（基础赋值/复合/类型变化、if/while 共享、函数局部、闭包捕获未赋值前的隐式变量、for 每轮独立、首次赋值历史、mark/restore 与 transaction），探针与正式示例三端输出一致；新增 `TestCBackendImplicitVarsExample`、`TestAOTParityImplicitVarsCBEExample`、`TestCBackendAOTImplicitVarDemo`、`TestCBackendRejectsImplicitShadowing`；`ir/ir_test.go` 新增 `TestLowerImplicitVariables`，并把原隐式变量拒绝样例替换为内置名/顶层函数名隐式遮蔽拒绝；AOT 已有 `TestAOTParityImplicitVariables` 继续通过。
- **文档**：`docs/BACKEND.md`（第 46 轮、赋值行、新增标识符解析行、不支持清单、已知限制、第 46 轮说明、测试清单）、`docs/AOT_PARITY.md`、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证过程细节**

- 首轮探针 CBE 在 for 循环体读取首次赋值前的 `u` 报编译期 identifier not found；加入同环境预扫描后解决；`x = x + 1` 等 RHS 先于变量创建，运行时报 identifier not found 可 catch，文案/行号与解释器一致。
- 对比发现 mark/restore 与 transaction 对预扫描但尚未赋值的隐式变量处理不同：CBE 原先把 nil 恢复覆盖，解释器不把未存在变量列入快照/不覆盖；通过增加 defined 过滤与入口 defined 记录修复，探针 `markimp`/`txnimp` 输出一致。
- `examples/aot_implicit_var_demo.chpp`（含跨函数/方法/for/catch 外部读取、未知标识符与未知调用）在 CBE 下完整输出与解释器一致；`examples/cbe/implicit_vars.chpp` 经解释器/AOT/CBE 三端逐字节检查一致。
- 明确限制：隐式遮蔽内置名/顶层函数名编译期拒绝；完全未声明标识符按语句级行号报运行时错误，未实现 `thisMemberHint` 专属提示；闭包之后才在外层声明的同名变量沿用既有前向引用静态限制。
- 全量验证：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 365.907s，全量命令 405.9s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 缺口：`start()/close()` 并发任务、`%=`/`++`/`--` 解析器限制、剩余内置模块 `requests/server/process/ffi/ui`、match 分支逃逸控制流。

---

## 2026-12-24（第九十二轮 / 自研后端第 45 轮）表达式位置 class/interface 三端对齐（CBE + AOT 扫描修复）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `e5f3708`（远程 `348036ce`、tag `v2.5.1-preview94`，CI 成功 22 资产），`git status` 干净；从 `docs/BACKEND.md` 不支持清单选「表达式位置 class / interface」，并发现 AOT 也报 `AOT 内部错误：未登记的类名 Inner`，需同步修复以保持三端一致。
- **探针**：`examples` 探针脚本 `expr_class_probe.chpp` 验证解释器语义：函数内 `let cls = class Inner {...}` 返回类、`type(cls)`/`type(Inner)` 皆 CLASS 且相等；接口表达式 `let iface = interface Shape {...}`；`implements Shape` 可用；别名 `let Holder = class Box {...}` 后 `Holder == Box`；函数 `return interface Mark2 {...}` 后外部 `class N implements M2` 可用；`class Base` 表达式覆盖旧绑定且属性引用旧类（`prev.old == Base` 为 false）。首轮探针函数名 `make` 与关键字冲突，改名重测。
- **CBE**：`ir/lower.go` 的 `lowerExpr` 接受 `*ast.ClassLiteral`/`*ast.InterfaceLiteral`，调用 `lowerClassDecl`/`lowerInterfaceDecl` 后把返回的 `LetStmt` 包装为 `Assign{Var, Value, Define:true}`（运行时 `rt_cell_redefine`，求值返回类/接口对象，清类型约束/历史并保留 const 粘性）；lowering 顺序保持属性/接口先于新名字绑定、方法后绑定。
- **AOT**：`aot.go` `scanNamedFuncLits` 增加 `*ast.ClassLiteral`（登记名字、扫描 SuperClass 与属性表达式）和 `*ast.InterfaceLiteral`（登记名字），使表达式位置的类/接口变量被分配；已有 `emitClassLiteral`/`emitInterfaceLiteral` 负责运行时 `aotEnvDefine` 与返回对象。
- **示例/测试**：新增 `examples/cbe/expr_class.chpp`（函数内类 + 返回、接口表达式、`implements`、函数返回接口、别名重声明旧类引用）、`TestCBackendExprClassExample`、`TestAOTParityExprClassCBEExample`；三端 stdout 逐字节一致。另把 `examples/cbe/struct.chpp` 改为 `struct Pair<T, U>` / `new Pair<int, string>()` 并三端验证通过，更正第 44 轮误记的限制（实为探针声明只有 `Pair<T>`）；同步修正 `docs/BACKEND.md`、`CHANGELOG.md`、本日志中的对应表述。
- **文档**：`docs/BACKEND.md`（顶部第 45 轮、表达式位置 class/interface 支持行、已知限制、第 45 轮说明）、`docs/AOT.md` 类/接口行、`docs/AOT_PARITY.md` 补充、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 定向：`TestCBackendExprClassExample`、`TestAOTParityExprClassCBEExample`、`TestCBackendStructExample`、`TestAOTParityStructCBEExample` 均 PASS；`expr_class.chpp` 与 `struct.chpp` 三端 stdout 逐字节一致。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 360.456s，全量命令 399.5s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 缺口：`start()/close()` 并发任务、隐式创建变量、剩余内置模块 `requests/server/process/ffi/ui`、`match` 分支逃逸控制流等。

---

## 2026-12-24（第九十一轮 / 自研后端第 44 轮）struct 支持（CBE）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `3094da3`（远程 `eef081bc`、tag `v2.5.1-preview93`，CI 成功 22 资产），`git status` 干净；从 `docs/BACKEND.md` 不支持清单选 `struct`。
- **调研**：`parser.parseStructLiteral` 已构造 `ClassLiteral{IsStruct:true}`：字段带类型时通过 `zeroValueForType` 写成 `Properties` 中的字面量初值（string `""`、bool `false`、float `0.0`，其余整数 0），方法进入 `Methods`，泛型类型参数进入 `TypeParams`；解释器对 struct 与 class 走同一 `evalClassLiteral` 路径；CBE 唯一障碍是 `lowerClassDecl` 开头的 `IsStruct` 拒绝。
- **实现**：删除 `ir/lower.go` 的 struct 拒绝后复用 class lowering/codegen（零值字段、字段读写、`new`/直接调用、`type`/`str`、方法、泛型 `new Pair<int>()`、struct 重声明）；未改运行时与解析器。
- **探针**：构造 `struct_probe.chpp` 覆盖 5 类型字段零值、方法、调用构造、`Pair<T>`（当时探针把声明误写成 `struct Pair<T>` 却传两个类型参数，三端一致报 `Pair 需要 1 个类型参数，收到 2 个`）与重声明；解释器/AOT/CBE 输出一致（最终示例三端逐字节一致）。第 45 轮更正：`struct Pair<T, U>` 多类型参数解析正常，已加入示例并三端对比。
- **示例/测试**：新增 `examples/cbe/struct.chpp`、`TestCBackendStructExample`、`TestAOTParityStructCBEExample`；`go test -run 'TestCBackendStructExample|TestAOTParityStructCBEExample'` 均 PASS（三端输出 `p: INSTANCE <instance of Point> 0 0  false 0`、`sum: 7 pt true`、`vec: <instance of Vec> 25 CLASS`、`call: INSTANCE 0`、`pair: <instance of Pair<int>> 0 0 INSTANCE`、`pair2: 7 ...`、`redef: 0 0 nil ...`）。
- **文档**：`docs/BACKEND.md`（顶部第 44 轮、struct 已知限制说明、删除不支持清单中的 struct 与过时的类重定义字段、类限制条目改写）、`docs/AOT_PARITY.md` 补充、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 定向：`TestCBackendStructExample`、`TestAOTParityStructCBEExample` PASS；`examples/cbe/struct.chpp` 三端 stdout 逐字节一致。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 384.453s，全量命令 425.5s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 缺口：`start()/close()` 并发任务、隐式创建变量、剩余内置模块 `requests/server/process/ffi/ui`、`match` 分支逃逸控制流等。

---

## 2026-12-24（第九十轮 / 自研后端第 43 轮）同一作用域重复声明（CBE）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `fe10722`（远程 `a42b5bf7`、tag `v2.5.1-preview92`，CI 成功 22 资产），`git status` 干净；从 `docs/BACKEND.md` 已知限制选「同一作用域类/接口/局部命名函数/let 重复声明编译期拒绝」，解释器与 AOT 均已支持复用绑定。
- **探针**：解释器/AOT 对比确认语义——类重声明覆盖绑定（旧实例保留旧类、旧类字段不再在新实例上）、重声明清空赋值历史（`C.rollback()`/`f.rollback()`/`x.rollback()` 报 no previous value）、旧函数值保留旧行为（`g()`=1, 新 `f()`=2）、`let`/`fn` 互相重声明允许、`const` 标记粘性保留（`const c=1; let c=2; c=3` 仍报只读）、重声明后的类型约束按新声明生效（`let q=1; let q="hi"; q=3` 报 `type mismatch: declared string, got INTEGER`）、接口重声明覆盖绑定。
- **IR/lowerer**：`Var` 复用同一 cell；`LetStmt` 增加声明点元数据（`DeclConst`/`DeclTraveller`/`DeclInputType`/`DeclInferInput`）避免共享 `Var` 标志被后续重声明改写而影响早期声明代码生成；`StreamInputExpr` 增加 `ConstVar` 在 lowering 时捕获常量状态；`lowerLet` 对当前作用域同名变量复用并更新 `const`（粘性）/`traveller`（粘性）/输入类型元数据；`lowerLocalNamedFunc` 复用绑定并生成 `Define:true`（`rt_cell_redefine`）；`lowerClassDecl`/`lowerInterfaceDecl` 复用已有绑定（属性/接口解析顺序保持）；删除四处重复声明拒绝；`ir_test.go` 的 `class-redeclare` 拒绝样例移除。
- **C 后端**：`emitStmt` 的 `LetStmt` 声明处理改读 `s.Decl*` 元数据；`streamInputExpr` 改读 `x.ConstVar`；运行时 helper 无需新增。
- **示例/测试**：新增 `examples/cbe/redeclare.chpp`、`TestCBackendRedeclareExample`、`TestAOTParityRedeclareCBEExample`；探针 4 份（`redecl_probe`~`redecl_probe4`）解释器/CBE stdout 逐字节一致；额外探针（类型化重声明、函数重声明、接口重声明）语义一致；官方示例输出 `class: 1 nil nil 2 CLASS ...`、`iface: 4`、`fns: 1 2`、`mix: FUNCTION 7 9`、`const: 2` 等，定向测试均 PASS。
- **文档**：`docs/BACKEND.md`（顶部第 43 轮、已知限制类/接口/局部命名函数条目、第 43 轮说明）、`docs/AOT_PARITY.md` 完成说明、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 定向：`go test ./ir` 通过；`TestCBackendRedeclareExample`、`TestAOTParityRedeclareCBEExample` 均 PASS；三端示例 stdout 逐字节一致。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 371.733s，全量命令 412.8s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 缺口：`start()/close()` 并发任务、隐式创建变量、剩余内置模块 `requests/server/process/ffi/ui`、`match` 分支逃逸控制流、`struct` 等。

---

## 2026-12-24（第八十九轮 / 自研后端第 42 轮）AOT 对齐 traveller 特殊方法实参求值顺序

**做了什么**

- **未竟项检查**：开始时本地 HEAD `5845c36`（远程 `bf3894bf`、tag `v2.5.1-preview91`，CI 成功 22 资产、changelog 已含 GetSystemTimeAsFileTime），`git status` 干净；选第 37 轮记录的「AOT traveller 特殊方法仍先求值实参」缺口，扫清三端残余差异。
- **AOT 生成器**：`aot.go` 的 `*ast.MethodCallExpression` 改为按场景生成实参（闭包 `buildArgs`），不再先求值全部实参：traveller 的 `rollback` 有参、`at` 参数个数≠1 时只传占位 nil 触发运行时原文错误而不求值用户实参；`history/changes/step/reset` 直接忽略实参；`at` 仅恰一参时求值该实参；普通变量 `x.rollback(note())` 有参同样先报 `rollback takes no arguments`；`super.method(...)` 与其他方法回退路径恢复原求值顺序（在需要时调用 `buildArgs`）。
- **示例/测试**：`examples/cbe/traveller_arg_order.chpp` 补充普通变量 `x.rollback(note())`（不触发 note、x 保持 2）与 traveller `changes(note())/reset(note())`（不触发 note）场景；最初直接打印 `hp.changes(note())` 时全量测试暴露 AOT Go map 哈希键 Inspect 顺序随机（解释器 `{to:1, from:0}` vs AOT `{from:0, to:1}`），改为 `len(hp.changes(note()))` 只验证实参不求值且输出稳定；`aot_test.go` 新增 `TestAOTParityTravellerArgOrderCBEExample`。三端对比输出逐字节一致（`xrbarg: rollback takes no arguments`、`x after: 2`、`travmore: 1 nil`、`final: 1 0`）。
- **文档**：`docs/AOT_PARITY.md` traveller 行改为 AOT 已对齐（测试名）并更新过时的 CBE 未支持说明；`docs/BACKEND.md` 第 42 轮条目；`CHANGELOG.md` 与本日志。

**验证**

- 定向：`examples/cbe/traveller_arg_order.chpp` 解释器/AOT/CBE 三端 stdout 逐字节一致；`TestAOTParityTravellerArgOrderCBEExample` 与 `TestCBackendTravellerArgOrderExample` 连续 3 次 `go test -count=1` 均 PASS。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 367.183s，全量命令 407.1s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 缺口：`start()/close()` 并发任务、隐式创建变量、剩余内置模块 `requests/server/process/ffi/ui`、`match` 分支逃逸控制流等。

---

## 2026-12-24（第八十八轮 / 自研后端第 41 轮）Windows 时间内置亚秒精度与真实挂起（CBE）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `3da94cb`（远程 `83c2bdd8`、tag `v2.5.1-preview90`，CI 成功 22 资产、正文含 changelog），`git status` 干净；从 `docs/BACKEND.md` 已知限制选「Windows `now()` 整秒 + `sleep` 忙等」。
- **运行时**：`rt_now_seconds()` 在 `_WIN32` 下调用 `GetSystemTimeAsFileTime` 取 100ns 刻度并换算 Unix 秒；`rt_bsleep()` 在 `_WIN32` 下整毫秒调用 `Sleep`，余数用 `QueryPerformanceCounter/Frequency` 自旋到余量结束；POSIX 路径保持原 `clock_gettime`/`nanosleep`。先尝试 `#include <windows.h>` 遇到其 `RT_*` 资源宏与 `RtTag` 枚举名（`RT_STRING`/`RT_ARRAY`/`RT_FUNCTION`…）冲突，改为运行时最小 Win32 原型声明（`RT_WINAPI` 按 x86/x64 区分）。
- **三端对比**：解释器、AOT、CBE 对 `examples/cbe/time_win.chpp` 输出逐字节一致（`now subsecond: true`、`elapsed >= 0.03: true`、`elapsed < 5: true`、负数/非数字错误原文）；修复前 CBE Windows 的 `now() - floor(now())` 恒为 0（整秒），`elapsed` 亚秒恒 0；`sleep(0.05)` 全程忙等。
- **示例/测试**：新增 `examples/cbe/time_win.chpp`、`TestCBackendTimeWinExample`、`TestAOTParityTimeWinCBEExample`；测试覆盖 `type(now())`、分数秒存在、sleep 后 elapsed 范围与错误文案。
- **文档**：`docs/BACKEND.md`（顶部状态第 41 轮、已知限制 Windows 时间条目改写、测试清单加 time_win）、`docs/AOT_PARITY.md` 时间内置行、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 定向：`chpp run` / `chpp aot` 产物 / `chpp cbe` 产物运行 `examples/cbe/time_win.chpp` 三端 stdout 逐字节一致（CBE Windows 编译产物 443830 字节，运行约 0.09s）。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 380.951s，全量命令 422.2s）、`GOOS=js GOARCH=wasm go build` 全绿；`gofmt -l` 无输出。

**下轮建议**

- 继续 CBE 缺口：`start()/close()` 并发任务、隐式创建变量、剩余内置模块 `requests/server/process/ffi/ui`；或补 AOT traveller 特殊方法实参求值顺序。

---

## 2026-12-24（第八十七轮 / 自研后端第 40 轮）const 只读运行时错误（CBE）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `f6e9f48`、远程 master `c280068a`（第 39 轮已发布、tag `v2.5.1-preview89`），`git status` 干净；选 CBE `docs/BACKEND.md` 已知限制里的「顶层 `const` 重赋值在编译期拒绝」，并顺带让既有综合示例 `examples/aot_time_travel_demo.chpp` 在 CBE 上完整运行。
- **运行时**：`RtCell` 增加 `is_const`/`const_name`（`rt_cell_new` 初始化 0/NULL），新增 `rt_cell_mark_const(c, name)`（返回 nil）；`rt_cell_assign` 在类型转换/类型检查/写历史之前检查 `is_const` 并 `rt_errorf("cannot reassign to constant: %s", ...)`；`rt_cell_redefine` 保留 `is_const` 以保持 import 覆盖 const 后仍只读、清 vtype，对齐解释器 `Environment.Define` 与 import 直接写 store 的差异。
- **C 后端/lowerer**：`LetStmt` 在设置初值后若 `s.Var.Const` 生成 `rt_cell_mark_const(cell, name)`；`ir/lower.go` 删除 `AssignExpression` 中的编译期 const 拒绝；`lowerImport` 遇到已存在 const 绑定时生成 `Define: true` 的 `Assign`（走 `rt_cell_redefine`），不再编译期报错。
- **探针验证**：解释器/AOT/CBE 对比 `const K=1; try{K=2}`、`K += 5`、`K = "bad"`（类型不匹配也先报只读）、函数内给顶层 const 赋值、函数内局部 const、`mark`/`restore`/`diff` 下 const 不参与快照（`diff` 只列新变量 `m`、`restore` 计数不变）、`const stream = 5; import "stream"` 后 type MODULE 且后续赋值仍报只读。
- **示例/测试**：新增 `examples/cbe/const_assign.chpp`、`TestCBackendConstAssignExample`、`TestAOTParityConstAssignCBEExample`；新增 `TestCBackendTimeTravelDemoExample`、`TestAOTParityTimeTravelCBEExample` 直接锁定 `examples/aot_time_travel_demo.chpp` 三端一致。
- **文档**：`docs/BACKEND.md` 第 40 轮赋值行/已知限制/测试清单（移除旧的编译期拒绝条目，并修正 traveller 第 37 轮已知限制中过时的「mark/restore/diff 仍未接入」）；`docs/AOT_PARITY.md` const 行与最后更新；`cbe.go` 帮助；`CHANGELOG.md` 与本日志。

**验证**

- 定向：`examples/cbe/const_assign.chpp` 与 `examples/aot_time_travel_demo.chpp` 解释器/AOT/CBE 三端 stdout 逐字节一致。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 373.791s，全量命令 413.9s）、`GOOS=js GOARCH=wasm go build` 全绿。

**下轮建议**

- 继续 CBE 缺口：`start()/close()` 并发任务、隐式创建变量、剩余内置模块 `requests`/`server`/`process`/`ffi`/`ui`；可选小修 AOT traveller 特殊方法（`at`/`rollback`）实参求值顺序。

---

## 2026-12-24（第八十六轮 / 自研后端第 39 轮）mark/restore/diff 环境时间点（CBE）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `55fc72f`、远程 master `3fccb928`（第 38 轮已发布、tag `v2.5.1-preview88`），`git status` 干净；按 CBE 缺口清单继续补齐 `mark()/restore()/diff()`，并顺手修正其 AOT 实参求值顺序。
- **IR/lowerer**：新增 `MarkCreateExpr{Args,Vars,Funcs}`、`RestoreExpr{Args,Vars}`、`DiffExpr{Args,Vars,Funcs}`，walkExprRefs 覆盖实参；CallExpression 在变量/函数/内置查找前无条件拦截三个特殊名（对齐解释器）。lowerer 新增 `declaring []*Var` 栈并在 `lowerLet` 求值初值期间压栈，`currentEnvVars()` 跳过正在声明的变量（`let m = mark()` 不把 m 纳入快照）；新增 `currentEnvFuncs()` 仅在顶层 env 列出已定义的顶层函数名（对应解释器 env.store 的函数绑定）。
- **运行时**：新增 `RT_MARK=15`、`RtMarkEntry`/`RtMark` 与 `rt_mark_new`/`rt_mark_restore`/`rt_mark_diff`；`rt_repr_string`/`rt_typename`/打印分派/相等比较支持 MARK（`MARK`、`<mark NAME>`、身份相等）。restore 使用 `rt_cell_restore`（不改历史），按 Var ID 匹配当前 cell 并加顶层函数绑定数量作为恢复计数；diff 比较 Type + Inspect 文本，追加新增变量与 mark 后新声明顶层函数。
- **C 后端**：`markExpr` 用语句表达式保证先求值名称实参再捕获各 cell 当前值；`restoreExpr`/`diffExpr` 在实参个数错误时直接生成 `rt_errorf`（不求值实参）；传给运行时的是唯一 Var ID 数组、名称数组、cell 指针数组（以及函数名数组）。
- **AOT 修正**：三端对比发现 AOT 在 `mark("init", loud())`、`restore(loud(), loud())`、`diff(loud(), loud())` 中会求值被解释器忽略/不应对的实参；`emitCall` 在通用 argParts 循环之前提前处理 mark/restore/diff，mark 只 emit 首个实参，restore/diff 个数错误直接调用无实参 helper 报个数错。修正后示例 AOT 输出与解释器/CBE 一致。
- **示例/测试**：`examples/cbe/mark_restore_diff.chpp`（顶层函数+变量快照计数 restore1=3、diff 含 mark 后新增变量与 beta 函数、MARK meta/身份/非字符串名、多余与缺失实参不求值、函数参数环境、闭包环境、restore 不改历史栈）；`TestCBackendMarkRestoreDiffExample`、`TestAOTParityMarkRestoreDiffCBEExample`。
- **文档**：`docs/BACKEND.md` 第 39 轮（环境时间点行、已知限制、测试清单）、`docs/AOT_PARITY.md`、`cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 定向：`TestCBackendMarkRestoreDiffExample`、`TestAOTParityMarkRestoreDiffCBEExample` 通过；三端运行 `examples/cbe/mark_restore_diff.chpp` stdout 逐字节一致。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 361.039s，全量命令 400.2s）、`GOOS=js GOARCH=wasm go build` 全绿。

**下轮建议**

- 继续 CBE 缺口：`start()/close()` 并发任务（AOT 已有任务调度对照），随后内置模块 `requests`/`server`/`process`/`ffi`/`ui`；另可补齐 AOT 特殊方法实参求值顺序（`hp.at(0, note())`、`hp.rollback(note())`）。
- 可选小修：CBE `mark` 快照含 const 的时间点差异（新声明 const 的 diff）以及跨运行时环境 restore 的新建绑定语义；CBE 对顶层 `const` 重赋值仍编译期拒绝，`examples/aot_time_travel_demo.chpp` 因此暂不能整段用 `chpp cbe` 编译。

---

## 2026-12-24（第八十五轮 / 自研后端第 38 轮）withSnapshot 与 Timeline 值快照（CBE）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `d6c9de7`、远程 master `f8091a75`（内容为本轮开始前的第 37 轮提交）、
  tag `v2.5.1-preview87`，`git status` 干净；继续补齐 CBE 时间旅行/值快照缺口（上一轮留下的 `withSnapshot`、`Timeline`）。
- **IR/lowerer**：新增 `WithSnapshotExpr{Args}` 与 `TimelineExpr{Args}`（`ir/ir.go`），`walkExprRefs` 跟踪实参与闭包捕获
  （`ir/captures.go`）；`ir/lower.go` 在 CallExpression 的变量/函数/内置查找之前拦截两个特殊名（对齐解释器 `evalCallExpression`
  无条件特殊拦截），并保留全部参数以在运行时按顺序报个数错误。
- **C 后端**：`cbackend.go` 新增 `withSnapshotExpr`/`timelineExpr`：个数错误直接生成 `rt_errorf` 且不求值实参；
  正确个数时用 GNU statement expression 保证 `targets` 求值 → `rt_withsnapshot_prepare` 快照 → `callback` 求值 →
  `rt_withsnapshot_run` 调用与恢复的中间顺序（回调表达式求值抛错时不恢复，匹配解释器的提前 return 路径）。
- **C 运行时**：新增 `RT_TIMELINE=14`、`RtTimeline`/`RtSnapshot`/`RtWithSnapshot` 结构；`rt_capture_snapshot`/
  `rt_restore_snapshot`（数组只截断不增长；字典复制/替换全部键值对）；`rt_withsnapshot_prepare`/`rt_withsnapshot_run`
  （setjmp 捕获回调运行时错误，恢复全部 targets 后按保存的消息/行号重抛；正常返回保留结果）；`rt_timeline_new`/
  `rt_timeline_method`（commit/undo 快照栈、带参/未知方法/空栈/目标失效错误文案）；`rt_method` 分派 Timeline；
  `rt_typename`/`rt_repr_string`/`rt_print`/`rt_values_equal` 增加 TIMELINE 处理（`TIMELINE`、`<timeline>`、身份相等）。
- **AOT 修正**：三端对比发现 `tl == tl` 在 AOT 为 false（解释器为 true）；`aotValuesEqual` 与 `aotObjectsEqual`
  增加 `*aotTimeline`/`*aotMark` 指针身份比较，修正后示例三端一致。
- **示例/测试**：`examples/cbe/time_snapshot.chpp`（withSnapshot 数组长度截断/字典全量恢复/回调抛错恢复重抛/
  回调表达式抛错不恢复/参数错误文案；Timeline 数组/字典 commit/undo、type/str/身份相等、空栈/带参/未知方法/构造错误文案）；
  `TestCBackendWithSnapshotTimelineExample`、`TestAOTParityWithSnapshotTimelineCBEExample`（原有 `TestAOTParityTimeTravel` 保持通过）。
- **文档**：`docs/BACKEND.md` 第 38 轮（支持表/不支持清单/已知限制/测试清单）、`docs/AOT_PARITY.md`、
  `cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 定向：`TestCBackendWithSnapshotTimelineExample`、`TestAOTParityWithSnapshotTimelineCBEExample`、`TestAOTParityTimeTravel` 通过；
  `examples/cbe/time_snapshot.chpp` 解释器、AOT、CBE 三端 stdout 逐字节一致。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 365.675s，全量命令 406s）、
  `GOOS=js GOARCH=wasm go build` 全绿。

**下轮建议**

- 继续 CBE 时间旅行缺口：`mark()/restore()/diff()`（环境变量快照）以及 AOT 特殊方法实参求值顺序（`hp.at(0, note())`、
  `hp.rollback(note())` 不应对 note() 求值）；随后 `start()/close()` 并发与其余内置模块（requests/server/process/ffi/ui）。

---

## 2026-12-24（第八十四轮 / 自研后端第 37 轮）变量历史 rollback 与 traveller API（CBE）

**做了什么**

- **未竟项检查**：开始时本地 HEAD `e08193f`（远程 `7b14b92`、tag `v2.5.1-preview86`，CI 成功 22 资产），
  `git status` 干净；直接推进下一缺口（traveller/时间旅行在 CBE 中尚未支持）。
- **变量历史**：`RtCell` 保存 `is_trav` 与历史栈（上限 100 条）；`rt_cell_assign` 在类型检查/转换成功后压入旧值；
  `rt_cell_set` / `rt_cell_declare` / `rt_cell_declare_infer` / `rt_cell_redefine` 清空历史；transaction 恢复改用
  `rt_cell_restore`（不改变历史栈）。traveller 变量由 `Var.Traveller` 标记，`LetStmt` 代码生成追加
  `rt_cell_mark_trav`。
- **traveller API**：新增 IR `CellMethodCall`/`CellProperty`（captures 跟踪 Var 与实参引用）。普通变量支持
  `x.rollback()`；traveller 支持 `.current/.value/.history/.changes/.step` 属性和
  `rollback()/history()/at(n)/changes()/step()/reset()` 方法。运行时 helper 处理错误文案、`at` 参数类型/越界、
  `.changes()` 方法返回 `{from,to}` 哈希数组而 `.changes` 属性返回 `[old,new]` 二维数组（解释器两种访问的差异）、
  字典属性/方法透明代理、闭包共享同一 cell 历史、100 步上限截断。
- **实参求值顺序**：解释器 traveller/rollback 特殊方法在参数个数错误或忽略实参时不求值实参；CBE 特殊 lowering
  按方法分别处理：`rollback` 仅传 argc（不生成实参表达式）、`history/changes/step/reset` 不生成实参、
  `at` 仅在恰好 1 个参数时生成该实参，否则只传 argc 让运行时先报个数错误。
- **AOT 修正**：验证三端时发现 AOT 的 traveller `.changes()` 方法与 `.changes` 属性都返回二维数组，而解释器
  `.changes()` 方法返回哈希数组；新增 `aotTravChangesHashArr`，`aot.go` 方法分派改用之，属性仍用
  `aotTravChangesArr`。同时确认 AOT 特殊方法（`at(0, note())`、`rollback(note())`）仍会先求值实参，
  与解释器不一致（CBE 已对齐；AOT 留待后续）。
- **示例/测试**：`examples/cbe/traveller.chpp`（普通/常量/未赋值回滚错误、traveller 全 API、`.changes()` 与
  `.changes` 差异、闭包捕获、字典代理、traveller 与普通变量 100 步上限）、`examples/cbe/traveller_arg_order.chpp`
  （实参求值顺序）；`TestCBackendTravellerHistoryExample`、`TestCBackendTravellerArgOrderExample`、
  `TestAOTParityTravellerCBEExample`。`TestCBackendRejectsUnsupported` 的样本改为 `let big int x = 2`（仍拒绝）。
- **文档**：`docs/BACKEND.md` 第 37 轮支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md` 时间旅行行、
  `cbe.go` 帮助、`CHANGELOG.md` 与本日志。

**验证**

- 定向：`TestCBackendTravellerHistoryExample`、`TestCBackendTravellerArgOrderExample`、
  `TestAOTParityTravellerCBEExample`、`TestAOTParityTimeTravel`、`TestCBackendRejectsUnsupported` 全部通过；
  `examples/cbe/traveller.chpp` 三端 stdout 一致；`examples/cbe/traveller_arg_order.chpp` 解释器/CBE 一致。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`go test ./...`（root 330.609s，全量命令 367.8s）、
  `GOOS=js GOARCH=wasm go build` 全绿。

**下轮建议**

- 继续 CBE 剩余能力：`mark/restore/diff`、`withSnapshot`、`Timeline` 等时间旅行 API、`start()/close()` 任务、
  implicit variable creation、其他内置模块（requests/server/process/ffi/ui）、match 分支逃逸控制流等。
- 顺手对齐 AOT traveller 特殊方法的实参求值顺序（`hp.at(0, note())`、`hp.rollback(note())` 不应求值 `note()`），
  并补 AOT 对比测试。

---

## 2026-12-24（第八十三轮 / 自研后端第 36 轮）类运算符重载（CBE）

**做了什么**

- **未竟项检查**：本轮开始时工作区干净，HEAD `fff9522`（远程 `f2cb1ab`，tag `v2.5.1-preview85`），
  `git status` 无未提交改动；直接推进下一缺口。
- `cbackend/runtime_c.txt`：新增 `rt_try_operator(op, left, right, out)`——左操作数为实例时在类继承链查找
  `operator<op>` 方法，绑定 `this=left` 后以右操作数直接调用方法闭包体（不做参数强制转换/返回类型检查，
  对齐解释器 `tryOperatorOverload`）；`rt_add`/`rt_sub`/`rt_mul`/`rt_div`/`rt_mod` 及 `RT_CMP_BODY`（`< <= > >=`）
  在原生类型分支未命中、最终 `type mismatch` 之前调用该 helper；`==`/`!=`/`&&`/`||` 保持原生语义不触发重载。
- 语义覆盖：子类覆盖/继承链方法与父类 `operator-`、`operator==` 被原生相等忽略、复合赋值 `v += x` / `v *= x`、
  无方法时 `type mismatch: INSTANCE + INTEGER`、左操作数非实例（`INTEGER * INSTANCE`）、运算符方法返回类型标注不检查、
  类型标注运算符参数以原始值传入（`TypedOp + 2.7` 返回 `3.7 FLOAT` 等）。
- 测试/示例：新增 `examples/cbe/operator_overload.chpp`、`TestCBackendOperatorOverloadExample`、
  `TestAOTParityOperatorOverloadCBEExample`；既有 `TestAOTParityOperatorOverload` 继续通过。
- 文档：`docs/BACKEND.md` 第 36 轮支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md` 运算符重载行、
  `CHANGELOG.md` 与本日志同步。

**验证**

- 定向：`TestCBackendOperatorOverloadExample`、`TestAOTParityOperatorOverload`、
  `TestAOTParityOperatorOverloadCBEExample` 全部 PASS；`examples/cbe/operator_overload.chpp` 解释器/AOT/CBE
  三端 stdout 实测逐字节一致（含 `compound`、`noop`、`leftnum`、`bad result`、`typed err` 各段）。
- 全量：`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build`、`go test ./...` 均绿
  （root 295.108s，全量命令 321.9s）。

**下轮建议**

- 继续自研后端小缺口：`super` 属性赋值、traveller/时间旅行、`start()`/`close()` 并发、其余内置模块
  （requests/server/process/ffi/ui）等；保持三端对比测试与文档同步。
- 已知限制：运算符重载仅覆盖左操作数为实例与上述 9 个二元运算符；一元运算符、`operator==`/`operator!=`、
  `operator**` 不支持；运算符方法不做参数数量/类型检查（与解释器一致），多于一个参数时只填首参。

---

## 2026-12-24（第八十二轮 / 自研后端第 35 轮）表达式位置命名函数（CBE）

**做了什么**

- **未竟项检查**：本轮开始时工作区干净，HEAD `1ddf5dc`（远程 `91da636`，tag `v2.5.1-preview84`），
  `git status` 无未提交改动；直接推进下一缺口。
- `ir/ir.go`：`Assign` 增加 `Define` 标志，表示覆盖绑定并清除类型约束（对齐 `Environment.Define`），普通赋值仍为 Set 语义。
- `ir/lower.go`：新增 `lowerNamedFuncExpr`；表达式位置命名函数在当前作用域复用已有绑定（覆盖 `let m = fn m()`），
  否则在当前作用域新建变量（可遮蔽外层）；先登记名字再 lower 函数体以支持自递归；lowerer 不再拒绝命名函数表达式。
- `cbackend/runtime_c.txt` + `cbackend/cbackend.go`：新增 `rt_cell_redefine`（写值并清除 `vtype`），`ir.Assign{Define:true}`
  生成该调用；支持 `let f = fn g(...)`、参数/返回值/调用/print 值中的命名函数表达式，类型标注、局部遮蔽、闭包捕获和
  覆盖已绑定变量（如先 `let gv = 1` 再 `fn gv`）均与解释器一致。
- 测试/示例：新增 `examples/cbe/named_func_expr.chpp`、`TestCBackendNamedFuncExprExample`、
  `TestCBackendAOTNamedFuncExprExample`（复用 AOT 既有命名函数表达式示例）、`TestLowerNamedFuncExpr`；
  `TestCBackendRejectsUnsupported` 改用 traveller 声明拒绝样例；`TestLowerRejectsUnsupportedWithLine` 移除命名函数表达式用例。
- 文档：`docs/BACKEND.md` 第 35 轮支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md`、
  `CHANGELOG.md` 与本日志同步。

**验证**

- `go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build`、`go test ./...` 全绿
  （root 298.615s；之前全量基线/前轮验证亦全绿）。
- 新示例 `examples/cbe/named_func_expr.chpp` 三端实测解释器、AOT 产物、CBE 产物 stdout 全部一致
  （包括 `let m = fn m()`、覆盖 `gv` 后清除类型约束再赋字符串、局部遮蔽、类型标注参数与错误文案）。
- 定向：`TestLowerNamedFuncExpr`、`TestLowerRejectsUnsupportedWithLine`、`TestCBackendNamedFuncExprExample`、
  `TestCBackendAOTNamedFuncExprExample`、`TestCBackendRejectsUnsupported` 全部 PASS。

**下轮建议**

- 继续自研后端小缺口：CBE 运算符重载、`super` 属性赋值、traveller/时间旅行、start/close 并发、其余内置模块
  （requests/server/process/ffi/ui）等；保持解释器/AOT/CBE 三端对比测试与文档同步。
- 已知限制：类型标注命名函数表达式在 CBE 只按普通函数绑定（不支持多个同名重载）；语句位置局部命名函数重复声明仍编译期拒绝。

---

## 2026-12-24（第八十一轮 / 自研后端第 34 轮）切片赋值与赋值目标下标语义（CBE + AOT）

**做了什么**

- **先检查未竟项**：本轮开始时工作区干净，HEAD `c09bed3`（远程 `2e90ca5`，tag `v2.5.1-preview83`）；
  按规则先跑基线 `go build` / `go vet` / wasm / 全量测试（均绿），无半成品。
- `ir/lower.go`：赋值目标为下标表达式时取消切片/无索引的编译期拒绝；`a[low:upper] = v` 按解释器语义只 lower
  `low` 作普通下标、`upper` 不求值；`a[:]` 生成 `NilLit` 下标；普通/切片共用 `IndexAssign` / `IndexCompoundAssign`。
- `cbackend/runtime_c.txt` + `cbackend/cbackend.go`：新增 `rt_index_get_assign`（对齐解释器 `evalAssignTarget`
  读旧值：数组非整数无 got 后缀、负下标/越界 `index out of bounds`、哈希键错误无类型后缀、字符串/非数组
  `index assignment not supported on T`）；`IndexCompoundAssign` 改用该 helper；`rt_index_set` 的哈希键错误同步。
- `aot_runtime.txt` + `aot.go`：新增 `aotIndexGetAssign` 并让下标复合赋值旧值读取使用它；`aotIndexSet` 哈希键错误去后缀；
  修正探针发现的 AOT 现有差异（`a[:] += 5` 原报 `array index must be integer, got NIL`，解释器为 `array index must be integer`）。
- 测试/示例：新增 `examples/cbe/slice_assign.chpp`（下界赋值、上界不调用、哈希切片、`a[:]`、复合赋值、负数/越界、
  非整数键、字符串、非数组、哈希坏键/缺键）、`TestCBackendSliceAssignExample`、`TestAOTParitySliceAssignSemantics`、
  `TestLowerSliceAssignment`；`TestCBackendRejectsUnsupported` 改用命名函数表达式拒绝样例。
- 文档：`docs/BACKEND.md` 第 34 轮支持表/不支持清单/已知限制/测试清单、`docs/AOT_PARITY.md` 切片/下标复合赋值行及
  完成记录、本日志与 `CHANGELOG.md` 同步。

**验证**

- 基线：`go build -o chpp.exe .`、`go vet ./...`、`GOOS=js GOARCH=wasm go build`、`go test ./...` 全绿。
- 本轮：`go build -o chpp.exe .`；`go test ./ir -run TestLowerSlice -v`；
  `go test -run 'TestCBackendSliceAssignExample|TestAOTParitySliceAssignSemantics|TestCBackendRejectsUnsupported' -v .`
  全部 PASS；最终全量测试与 wasm 构建在提交前复跑（结果见下）。

**下轮建议**

- 继续自研后端小缺口：命名函数表达式、运算符重载、`super` 属性赋值、traveller/时间旅行、start/close 并发、
  其余内置模块（requests/server/process/ffi/ui）等；新增特性继续三端（解释器/AOT/CBE）同步测试与文档。
- 本轮记录的既有差异：赋值操作数求值顺序未改（仅对齐值与错误）；CBE 字段/下标赋值中带副作用的表达式顺序后续可审计。

---

## 2026-12-23（第八十轮）chmm 包管理器、chm.json、--target、默认英文与在线文档

**做了什么**

- 新增 `cmd/chmm`（pip 风格包管理器）：仓库/URL/本地 `.chm` 安装、更新、卸载、搜索、详情、依赖与循环检测、注册表；
  默认仓库 `polear234/chronospp-packages`；`CHMM_REPO`/`CHMM_GITHUB_API`/`CHMM_PACKAGES_DIR` 可覆盖。
  `CHMM_PACKAGES_DIR` 同步用于 `chpp`/解释器/AOT/IR 的包解析，安装到自定义目录后三端均可 import。
- `.chm` 包根目录改为必须包含 `chm.json`（`name`/`import`/`version`/`main`/`requires`）；
  `install.go`、`deps.go`、解释器、AOT 与 IR lower 都先读 `chm.json`，旧 `manifest.json` 仅作已安装包兼容回退；
  `chpp pack` 产出并校验新格式；新增 `package_format_test.go`。
- 新增 `target.go` 与 `target_test.go`：`chpp build`/`aot`/`cbe` 统一支持 `--target <os> [arch]`（`os/arch`、`os-arch` 也可）；
  AOT 交叉编译，CBE 仅宿主机目标并给出明确错误；把目标辅助函数从 `embed.go` 移到 `target.go`，修复 wasm 构建。
- 默认英文：`chpp`/`chmm` 默认英文，`CHPP_LANG=zh` 选择中文；CBE 帮助不再使用“C 后端”表述；
  lowerer/编译器拒绝信息改为英文并保留行号；更新 `aot_test.go` 与 `ir/ir_test.go` 的断言。
- 文档与可发现性：新增 `https://polear234.github.io/doc/`（静态文档站，快速开始/包管理/AOT/原生编译器/CLI/更新日志 + 搜索）；
  更新 README/README.en、docs/MODULES、docs/README、docs/index.html/en.html、docs/BACKEND；
  发布根落地页、robots.txt、sitemap.xml、IndexNow，更新仓库描述/主题/主页与 profile README。
- 发布流程：release.yml 构建 `chmm`、Windows 便携包带 `chmm.exe`，Release notes 自动附上 CHANGELOG。
- 官方包：`chronospp-packages` 的 `string` 包升级 1.0.1（`_joinWith` 提前到 `title` 之前），修正 CBE 的模块前向引用拒绝。

**验证**

- `go build -o chpp.exe .`、`go build -o chmm.exe ./cmd/chmm`、`go vet ./...`、`go test ./...`（含 wasm 构建测试）全绿；
  `GOOS=js GOARCH=wasm go build` 成功。
- 本机隔离 HOME 实测：`chmm --install string` 后，`chpp run`、`chpp aot`、`chpp cbe` 三端输出均为 `Chronos Hello World 007`；
  `chpp cbe --target linux/amd64` 返回 2 并提示使用 `chpp aot`；`chpp aot --target` AOT 产物可运行。
- 文档站各页面/资源/robots/sitemap 返回 200，IndexNow 提交 202/200。

**下轮建议**

- 自动唤醒先收尾未竟任务；新特性强制同时适配解释器、AOT 与 CBE，并同步文档与在线文档站。
- 继续自研后端缺口：traveller/时间旅行、并发、slice assignment、struct、其余模块等。

---

## 2026-12-23（第七十九轮）自研后端第 33 轮：函数/方法 else 分支

**做了什么**

- `ir/ir.go`：Function/FunctionLit 增加 Alternative []Stmt；
- `ir/lower.go`：移除函数/方法 else 拒绝；顶层函数在 Lower 函数体 lowering 后用同一 scope/env lower else，
  匿名/局部命名函数/方法/init 同样处理；`fnAltAST` 保存顶层函数 else AST；`captures.go` 的 collectLitCaptures
  遍历 Alternative（闭包 else 可捕获外层变量）；
- `cbackend/cbackend.go`：新增 `emitFunctionBody(body, alt)`；带 else 的函数体在 RtTryFrame 下执行，body 的
  return 通过 noBreak tryCtx 跳转到 bodyDone 后运行 else；body 运行时错误被捕获、保存异常消息/行号，先运行 else
  再 rt_rethrow_value；else 在独立 try 帧内运行，其错误被吞掉，return 由 noBreak 边界跳到 elseDone 后忽略，
  break/continue 仍直接作用于循环；保存 body 结果（显式 return 值或 _res）在 else 之后返回；
  tryCtx 新增 noBreak 字段，emitBreakStmt/emitContinueStmt 遇到 noBreak 直接原始跳转，emitFlowDisposition
  对 noBreak 只传播 return、break/continue 原始跳转；emitFunction/emitClosure 统一调用 emitFunctionBody；
- 示例/测试：新增 `examples/cbe/function_else.chpp`、`TestCBackendFunctionElseExample`、`TestLowerFunctionElse`；
  覆盖提前/正常 return、体内局部变量、else 修改外层变量、else return/throw 忽略、函数体抛错后 else 运行再重抛、
  方法/init/闭包/局部命名函数、闭包捕获 else、循环 break/continue、try/finally return + else；解释器与 CBE
  输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- else 中声明的新变量/重复声明语义按 C 后端静态作用域处理；else 的返回值/控制流/错误按解释器语义忽略；
- 仍缺 struct、接口继承、切片赋值、隐式创建变量、super 属性赋值、match 分支控制流等语言特性；
- 其他模块（requests/server/process/ffi/ui）、traveller、并发仍未实现。

**下轮建议**

- 实现 `requests` 或 `server` 的网络常用子集（先 HTTP 客户端/服务端）；
- 或实现隐式创建变量、切片赋值、struct/接口继承、match 分支控制流等语言语义。

---

## 2026-12-23（第七十八轮）自研后端第 32 轮：range(...) 函数值与 Range 对象

**做了什么**

- `cbackend/runtime_c.txt`：新增 RT_RANGE/RtRange 与 range 辅助（count/at/new）；`rt_brange` 实现 1-3 个整数参数、
  step 非 0 与错误文案；`rt_typename`/`rt_repr_string`/`rt_fprint_val`/`rt_blen`/`rt_iter_len`/`rt_iter_at`/
  `rt_values_equal` 支持 RANGE；`rt_builtin_dispatch` 增加 range；下标不支持错误文案统一为
  `index operator not supported: T`；
- `ir/lower.go`：cBuiltins 增加 range（1-3 参数）；移除调用期“仅支持用于 for 循环”拒绝；
  `lowerFor` 检测同名用户变量/函数遮蔽 range 时回退通用 ForEach；cbackend callExpr 分发 rt_brange；
- 示例/测试：新增 `examples/cbe/range_value.chpp`、`TestCBackendRangeValueExample`、`TestCBackendRangeShadowing`、
  `TestLowerRangeBuiltinAndForShadowing`；探针覆盖正/负步长、len/for/type/str/打印、>1000 显示、相等、
  类型/step 错误、下标/方法错误、函数返回 Range、内置函数值、直接 for-range、同名遮蔽；解释器与 CBE 输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- Range 不可下标/调用数组方法（与解释器一致）；超大 Range 打印不展开（`<range: N items>`）；
- 解释器全局内置函数表现已全部覆盖；仍缺其他模块（requests/server/process/ffi/ui）、traveller、并发等语言特性。

**下轮建议**

- 实现 `requests` 或 `server` 的网络常用子集（先 HTTP 客户端/服务端）；
- 或实现 `process`/`ffi`/`ui`、并发（start/close）或 traveller（mark/restore/diff/withSnapshot）。

---

## 2026-12-22（第七十七轮）自研后端第 31 轮：input / inputInt / inputFloat

**做了什么**

- `ir/lower.go`：cBuiltins 增加 input/inputInt/inputFloat（0+ 参数，返回 STRING/INTEGER/FLOAT）；
- `cbackend/runtime_c.txt`：新增 `rt_binput`/`rt_binputInt`/`rt_binputFloat`；提示取第一个参数 `rt_repr_string` 写到
  stdout 并 flush；复用 `rt_stream_read_line` 读一行；inputInt/inputFloat 用 `rt_str_trim` 去空白，`rt_parse_int64` /
  `strtod` 完整匹配，失败用 `rt_go_quote_alloc` 生成与 Go `%q` 对齐的错误引号；错误可 catch；
  前向声明 `rt_stream_read_line`/`rt_go_quote_alloc`/`rt_parse_int64`（定义在 runtime 后部）；
- `cbackend/cbackend.go`：callExpr 分发 3 个新内置；`rt_builtin_dispatch` 增加对应分支；
- 测试辅助 `cbeCompareScriptInput`：在解释器 SetInput 回调中输出非空 prompt，与 CLI 解释器行为一致；
- 示例/测试：新增 `examples/cbe/input_builtins.chpp`、`TestCBackendInputBuiltinsExample`、`TestLowerInputBuiltins`；
  覆盖提示（字符串/数字/多余参数）、空行/TrimSpace、解析失败 catch、EOF 空串与 EOF 解析错误；
  既有 stream/make 输入测试通过；CLI 探针解释器与 CBE 输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- 提示/输入按字节处理（极端非 UTF-8 字节与 Go 字符串行为可能不同）；
- inputFloat 的 NaN/Inf/十六进制等极端格式接受范围按 C strtod，与 Go strconv.ParseFloat 可能有边缘差异；
- `range(...)` 作为函数值/独立调用尚未实现（for 循环中的 range 可用）；
- 其他内置模块（server/requests/process/ffi/ui）、traveller、并发仍未实现。

**下轮建议**

- 实现 `range(...)` 作为函数值/独立调用（返回 Range 对象，支持 len/for/索引等与解释器一致）；
- 或实现 requests/server 网络常用子集，或 process/ffi/ui。

---

## 2026-12-22（第七十六轮）自研后端第 30 轮：数学与时间内置函数

**做了什么**

- `ir/lower.go`：cBuiltins 增加 floor/ceil/round/sqrt/pow/random/sleep/now/elapsed（arity 与返回类型；
  BuiltinRef/内置函数值自动覆盖）；
- `cbackend/runtime_c.txt`：新增对应 `rt_b*` 运行时函数；数字参数复用 `rt_to_float_value`；
  错误文案对齐解释器；`random` 使用 C rand + 时间种子（0/1/2 参数）；`sleep` Windows 用 clock() 忙等、
  其它平台 nanosleep；`now` Windows 用 time(NULL)、其它平台 clock_gettime；
- `cbackend/cbackend.go`：callExpr 分发 9 个新内置；`rt_builtin_dispatch` 增加对应分支；
- 示例/测试：新增 `examples/cbe/math_time.chpp`、`TestCBackendMathTimeExample`、`TestLowerMathTimeBuiltins`；
  探针覆盖返回值/类型/范围、错误文案、内置函数值调用；只打印随机/时间相关的类型与范围判断，解释器与 CBE
  输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- `now()` Windows 整秒精度（time(NULL)）；Linux/macOS 亚秒（clock_gettime）；
- `sleep` Windows 用 clock() 忙等（C 后端单线程，无 start/close 并发）；
- `random` 序列由 C rand + 时间种子生成，与解释器 Go math/rand 不同（类型/范围/错误语义一致）；
- 解释器其余内置（range 函数形式/input/inputInt/inputFloat）未实现；其他模块/traveller/并发未实现。

**下轮建议**

- 实现 input/inputInt/inputFloat（复用 stream 行读取逻辑，测试用 cbeCompareScriptInput）；
- 或实现 requests/server 网络常用子集，或 process/ffi/ui。

---

## 2026-12-22（第七十五轮）自研后端第 29 轮：集合内置函数

**做了什么**

- `ir/lower.go`：cBuiltins 增加 10 个集合函数（shift/unshift/keys/values/unique/flatten/zip/enumerate/sum/product），
  自动参与 BuiltinRef 与内置函数值路径；
- `cbackend/runtime_c.txt`：新增 10 个 `rt_b*` 运行时函数（统一 `(int argc, RtValue *argv)`）；
  `unique` 用 `rt_match_values_equal` 严格相等；`flatten` 一层；`zip` 最短长度；`enumerate` 仅整数起点生效；
  `sum`/`product` 全整数返回 INTEGER、含 FLOAT 返回 FLOAT（int64 乘法/加法按无符号回绕避免 UB）；
  `shift`/`unshift` 原地修改；全部错误文案对齐解释器；
- `cbackend/cbackend.go`：callExpr 分发 10 个新内置；`rt_builtin_dispatch` 增加对应分支（内置函数值调用）；
- 示例/测试：新增 `examples/cbe/collection_builtins.chpp`、`TestCBackendCollectionBuiltinsExample`、
  `TestLowerCollectionBuiltins`；探针覆盖正常语义、错误文案（arity/type/element）、内置函数值形式；
  字典 keys/values 顺序不确定，示例与测试用 sort 后比较；解释器与 CBE 输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- `keys`/`values` 顺序：C 后端插入序，解释器 Go map 不确定；依赖顺序应先 `sort`；
- 解释器其余内置（range 函数形式/sleep/now/elapsed/input/inputInt/inputFloat/floor/ceil/round/sqrt/pow/random）未实现；
- 其他内置模块、traveller、并发仍未实现。

**下轮建议**

- 实现数学内置函数（floor/ceil/round/sqrt/pow/random）或 input/inputInt/inputFloat；
- 或实现 requests/server 网络常用子集，或 process/ffi/ui。

---

## 2026-12-22（第七十四轮）自研后端第 28 轮：全局数组高阶函数与 sort

**做了什么**

- `ir/lower.go`：调用点特殊识别 `map`/`filter`/`forEach`/`reduce`/`find`/`sort`（只在无同名用户绑定/函数时）；
  不加入 cBuiltins（因此 `let f = map` 仍不可用，与解释器特殊拦截一致）；不检查编译期 arity，错误运行时可捕获；
- `cbackend/runtime_c.txt`：新增 `rt_global_hof` 与 5 个 `rt_global_*` 包装，复用 `rt_arr_map/filter/foreach/find/reduce_method`；
  新增 `rt_sort_builtin`/`rt_sort_less`（稳定插入排序、返回新数组、默认数值/数字字符串优先否则 Inspect 字符串比较、
  比较器返回数字检查、只接受普通函数）；新增 `rt_to_float_value` 对齐解释器 `toFloat`（int/float/数值字符串），
  `rt_bmin`/`rt_bmax` 改用它；
- `cbackend/cbackend.go`：callExpr 分发六个全局名字（`orderedVariadic`）；
- 解释器 bug 修复：`bool()` 返回的 Boolean 不是规范 TRUE/FALSE 哨兵，导致 `if bool(0)` / `filter(arr, bool)` 错误；
  改为 `nativeBoolToBooleanObject`，`zeroValueOfType("bool")` 返回 FALSE；
- 示例/测试：新增 `examples/cbe/global_hof.chpp`、`TestCBackendGlobalHOFExample`、`TestCBackendGlobalHOFShadowing`、
  `TestLowerGlobalHOFAndSort`；探针覆盖全局 HOF、reduce 初值/空数组错误、sort 默认/比较器/稳定性/原数组不变/
  数字字符串/错误文案、用户同名遮蔽；解释器与 CBE 输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- sort 使用稳定插入排序（比较器调用顺序与 Go sort.SliceStable 的 pdqsort 不完全相同，非传递/混合比较器的大数组结果可能不同）；
- 数值字符串解析按完整 Trim 后字符串（解释器 `fmt.Sscanf("%g")` 对带尾随字符等极端输入更宽松）；
- 全局特殊调用在参数个数错误时会先求值实参（解释器先检查 argExprs 长度）；解释器其余内置/模块、traveller、并发仍未实现。

**下轮建议**

- 实现 `requests` 或 `server` 的网络常用子集，或 process/ffi/ui；
- 或实现其余解释器内置函数（keys/values/unique/flatten/sum/range/sleep/now/input 等）。

---

## 2026-12-22（第七十三轮）自研后端第 27 轮：内置函数值（min/max 数组参数）

**做了什么**

- `ir/`：新增 `BuiltinRef`；标识符解析到 cBuiltins 时不再报“不支持内置函数值”，生成 BuiltinRef；用户变量/函数同名仍优先；
- `cbackend/runtime_c.txt`：新增 `rt_builtin_dispatch` / `rt_builtin_value` / `rt_builtin_arity`；每个内置名缓存一个
  `RtClosure` 单例（`is_builtin=1`、arity=-1），type/str/`==` 与解释器共享 `*object.Builtin` 的语义一致；分发到已有
  rt_bprint/rt_bstr/rt_bint/rt_bfloat/rt_bbool/rt_btype/rt_blen/rt_babs/rt_bmin/rt_bmax/rt_bpush/rt_bpop/rt_bassert/
  rt_basserteq/rt_bassertthrows，并补齐运行时参数个数/类型错误文案；
- `rt_bmin`/`rt_bmax` 支持单个数组参数（空数组/非数字元素错误对齐解释器）；
- `cbackend/cbackend.go`：BuiltinRef 生成 `rt_builtin_value("name")`；内置函数值可用于变量、参数、返回值、数组/字典元素、
  数组高阶方法回调与间接调用；
- 示例/测试：新增 `examples/cbe/builtin_values.chpp`、`TestCBackendBuiltinValuesExample`、
  `TestLowerBuiltinFunctionValues`；探针覆盖 print/println/str/string/int/float/bool/type/len/abs/min/max/push/pop/
  assert/assertEq/assertThrows 的函数值、身份相等、数组高阶回调、arity/type 错误、assertThrows/test.run 拒绝内置函数、
  min/max 数组与错误；解释器与 CBE 输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- 内置函数值仅覆盖 C 后端已实现的内置函数；解释器其余内置（keys/values/unique/flatten/sum/range/sleep/now/input 等）未实现；
- 全局 map/filter/forEach/reduce/find/sort 与 sort(arr, fn) 仍未实现；
- 其他内置模块、traveller、并发仍未实现。

**下轮建议**

- 实现全局 map/filter/forEach/reduce/find 与 sort(arr[, fn])（复用已有内置函数值/数组高阶运行时）；
- 或实现 requests/server 网络常用子集，或 process/ffi/ui。

---

## 2026-12-22（第七十二轮）自研后端第 26 轮：类型化变量赋值检查

**做了什么**

- `cbackend/runtime_c.txt`：`RtCell` 增加 `const char *vtype`（rt_cell_new 初始化为 NULL）；在 coerce/type_ok 之后新增
  `rt_infer_var_type`（int/float/string/bool，其余 NULL）、`rt_cell_declare`（声明时设置值与类型约束）、
  `rt_cell_declare_infer`（运行时按初值推断约束）、`rt_cell_set_vtype`、`rt_cell_assign`（coerce + check，
  失败 `type mismatch: declared T, got U`，不写回）；
- `cbackend/cbackend.go`：LetStmt 对非 const 变量按 `InferInput` / `InputType` 生成 declare_infer / declare，
  无元数据保持 raw；`*ir.Assign`、`*ir.CompoundAssign` 改用 `rt_cell_assign`；emitFunction/emitClosure 在创建参数
  cell 后按 `TypeHint` 设置 vtype；循环/catch/this/super/模块绑定/事务回滚/inputs >> 保持 raw；
- 语义对齐解释器：显式类型 let/make、无标注标量初值（含运行时推断表达式）以及带类型标注的函数/闭包/方法参数，
  后续赋值均做隐式转换/类型检查；数组/字典/nil 初值无标注变量与 any 保持动态；
- 示例/测试：新增 `examples/cbe/typed_assign.chpp`、`TestCBackendTypedAssignExample`；探针覆盖
  a="x"/a="42"/a=3.9、float→int、int→float、string/bool 错误、array/dict 动态、any、make int、复合赋值、
  表达式初值推断、函数/闭包/方法参数、全局变量、事务回滚；解释器与 CBE 输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- 类型约束保存在运行时 cell；`inputs >>` 与事务回滚直接写值（与解释器 env.Set/RestoreMark 一致），不重复做转换/检查；
- 类型标注本身仍不支持 big/指针类型；其他内置模块（server/requests/process/ffi/ui）、traveller、并发仍未实现。

**下轮建议**

- 实现 `requests` 或 `server` 的网络常用子集，或 process/ffi/ui；
- 或实现内置函数值 / 全局 map/sort / 函数 else 等语言语义。

---

## 2026-12-22（第七十一轮）自研后端第 25 轮：make 无初始值声明

**做了什么**

- `ir/lower.go`：`lowerLet` 在 `value == nil` 时不再拒绝，而是按解释器 `zeroValueOfType` 合成零值 AST：
  `int→0`、`float→0`、`string→""`、`bool→false`、`array→[]`、`dict→{}`、`any`/无类型→`nil`；
  合成后继续走原有 `lowerExpr`、`TypeCoerceExpr`（int/float/string/bool/array/dict）、`InputType` 元数据路径，
  因此 `make int i` 后可正常用于 `inputs >>`；`make x` 保持 nil 与“无类型”输入错误；
- C 后端无需新增运行时代码：零值 literal 由已有 codegen 生成；函数/闭包/for 每轮 cell 初始化时 `make` 正常写入零值；
- 示例/测试：新增 `examples/cbe/make_decl.chpp`、`TestCBackendMakeDeclExample`、
  `TestCBackendMakeDeclarationsInput`、`TestLowerMakeDeclarations`；探针覆盖全部零值类型、type/len/输出、赋值、
  函数/循环/闭包、stream 输入；解释器与 CBE 输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- 仅支持 `int/float/string/bool/array/dict/any`/无类型；`big int`/`long`/`big float`/指针等类型标注仍明确拒绝；
- 变量声明后的普通赋值类型检查沿用 C 后端既有行为（与解释器的类型化变量赋值检查存在差异）；
- 其他内置模块（server/requests/process/ffi/ui）、traveller、并发仍未实现。

**下轮建议**

- 实现 `requests` 或 `server` 的网络常用子集（先 HTTP 客户端/服务端），或 process/ffi/ui；
- 或补齐类型化变量赋值检查、内置函数值、全局 map/sort 等语言语义。

---

## 2026-12-22（第七十轮）自研后端第 24 轮：transaction 事务块

**做了什么**

- `ir/`：新增 `TransactionStmt{Body, Snap, LineNo}`；`lowerTransaction` 在 body 之前按 ID 顺序收集当前运行时环境
  （`EnvID == l.envID`）当前作用域链上可见的非 const 变量（含方法 `this`/`super`，不含外层函数/全局变量），
  body 用 `lowerBlockSameScope` 在同一 scope/env lower（体内 `let` 之后仍可见、回滚后保留）；
  `captures.go` 的 `walkStmtRefs` 遍历 transaction body；
- `cbackend/cbackend.go`：`emitTransactionStmt` 在本地 `RtTryFrame` 下执行 body，入口保存每个快照变量的
  `rt_cell_get` 旧值；setjmp 捕获运行时错误/throw 后恢复全部快照 cell 并调用
  `rt_rethrow_value(rt_exc_string(), rt_exc_line)` 重抛（保留原错误与原行号）；return/break/continue 复用
  try 的 flow 变量与 doneLabel，不触发回滚且先恢复 `rt_try_top`；无快照变量时直接执行 body；嵌套逐层回滚；
- 语义对照解释器 `evalTransactionStatement` + `SnapshotMark`/`RestoreMark`：浅快照（数组 push/对象属性变更不撤销）、
  const 不恢复、外层环境变量不回滚、体内新声明保留、成功/控制流不回滚；
- 示例/测试：新增 `examples/cbe/transaction.chpp`、`TestCBackendTransactionExample`、`TestLowerTransactionStmt`；
  验证 `examples/aot_typed_transaction_demo.chpp` 与边缘探针（throw/运行时错误/嵌套/return/break/continue/闭包捕获/
  函数内外层/数组浅快照/空快照/方法 this 属性/未捕获错误行号与退出码）在解释器与 CBE 产物输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- C 后端静态 cell 模型：`if`/`while` 分支内声明但未执行的变量仍可见并会列入事务快照，解释器此时环境中尚无该变量
  （分支执行过时一致；这是既有静态作用域差异在事务回滚上的表现）；
- 快照是浅的：只恢复变量绑定，不撤销数组/字典/实例属性的内部变更；不恢复变量历史栈/类型约束；
- traveller/time-travel（`mark`/`restore`/`diff`/`withSnapshot`）仍未实现。

**下轮建议**

- 实现 `requests` 或 `server` 的网络常用子集（先 HTTP 客户端），或 process/ffi/ui；
- 或继续补齐语言语义（条件分支声明的存在性追踪、traveller API）。

---

## 2026-12-22（第六十九轮）自研后端第 23 轮：test 模块与 assert 内置

**做了什么**

- `ir/`：允许内置 `test` import（本地文件仍优先），内置模块列表改到 math/json/fs/os/crypto/stream/test；
  `cBuiltins` 加入 `assert`/`assertEq`/`assertThrows`；三者参数个数设为不限制（`max=-1`），
  由运行时抛可捕获错误，对齐解释器的运行期参数校验；
- `cbackend/runtime_c.txt`：`rt_builtin_module("test")` 导出 `run`/`skip`（`(RtClosure*, int, RtValue*)` 签名）；
  `rt_test_run` 校验 2 参数、名称字符串、普通函数（非绑定方法/内置）后不执行直接返回 nil
  （独立运行不在 `chpp test` 上下文），`rt_test_skip` 返回 nil；错误文案对齐 `builtin_testing.go`；
- `cbackend/runtime_c.txt`：新增 `rt_bassert`（`rt_logical_truthy`、默认 `期望为真，实际 <Inspect>`、字符串提示）、
  `rt_basserteq`（严格类型用 `rt_match_values_equal`，int 1 与 float 1.0 不相等；第三参数前缀 `提示：`）、
  `rt_bassertthrows`（本地 setjmp 帧捕获 throw/运行时错误并恢复 `rt_try_top`；未抛错报期望抛出错误而没有）；
  失败统一 `rt_errorf("断言失败: ...")`；
- C 后端：builtin 分发加入三者，调用 `orderedVariadic("rt_bassert/rt_basserteq/rt_bassertthrows", args)`；
- 示例/测试：新增 `examples/cbe/test_module.chpp`、`TestCBackendTestModuleExample`、`TestLowerTestImportAndAsserts`；
  另用 `examples/aot_test_stream_demo.chpp` 和边缘探针（test.run 错误/跳过、assert 参数/自定义提示、assertEq 严格类型、
  assertThrows 非函数/未抛错/多余参数、未捕获错误行号与退出码）对比解释器与 CBE 输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、`CHANGELOG.md` 更新。

**已知限制**

- 独立运行不接入 `chpp test` 收集器：`test.run` 只校验参数并跳过，`test.skip` 无操作；断言失败直接抛错不继续统计；
- `assertThrows` 要求普通函数（绑定方法/内置函数值不支持，后者 C 后端本就拒绝函数值）；无故障/参数堆栈；
- 其他内置模块（server/requests/process/ffi/ui）仍未实现；`transaction`、traveller/并发等未变。

**下轮建议**

- 实现 `requests` 或 `server` 的网络常用子集（先 HTTP 客户端），随后 process/ffi/ui；
- 或补全 `transaction` 回滚与异常传播语义。

---

## 2026-12-22（第六十八轮）自研后端第 22 轮：stream 模块与变量类型标注

**做了什么**

- `ir/`：允许内置 stream import；新增 TypeCoerceExpr/StreamPrintExpr/StreamInputExpr；
  Var 新增 InputType/InferInput；lowerLet 支持带初值 int/float/bool/string/any/array/dict 类型标注及初值转换/检查，
  未标注 let 的字面量初值静态推断流输入类型；`<<`/`>>` 全部按 stream 语义 lowering；
- `cbackend/runtime_c.txt`：stream 模块导出、运行时导入检测、自 stdin 读行/去 CRLF、int/float/bool/default 类型解析、
  运行时值类型推断、Go %q 风格错误引号；未导入/错误左操作数/错误右操作数/未声明/无类型等错误可由 try/catch 捕获；
  typed let 初值转换与 `type mismatch: declared T, got U`；
- C 后端：StreamPrint/StreamInput/TypeCoerce 代码生成，print 使用 rt_fprint_val 不换行、endl/flush、
  stream 与输入变量捕获；
- 示例/测试：新增 `examples/cbe/stream_module.chpp`、`TestCBackendStreamModuleExample`、
  `TestCBackendStreamInput`（同 stdin 行对比 4 个脚本）、`TestLowerStreamImportAndTypedLets`；
  探针与测试覆盖 prints/cout 链、endl/flush、未导入错误、显式/推断类型、解析错误、函数内输入、数组无类型、
  float 错误、typed let 转换/类型错误；解释器与 C 后端输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新。

**已知限制**

- 仅带初值的简单变量类型标注；无初值 make 声明、big/指针类型仍拒绝。
- 流输入的变量前向可见性受静态解析限制；const 变量 inputs 只消费输入不更新；stdin 为阻塞读取。
- 其他内置模块（test/server/requests/process/ffi/ui）仍未实现。

**下轮建议**

- 实现 `test` 模块（断言/测试集合统计）或 `server`/`requests` 的网络常用子集，随后 process/ffi/ui。

---

## 2026-12-22（第六十七轮）自研后端第 21 轮：内置 crypto 模块

**做了什么**

- `ir/`：允许内置 `crypto` import，本地文件仍优先；内置模块列表 math/json/fs/os/crypto；拒绝用例改到 stream；
- `cbackend/runtime_c.txt`：`rt_builtin_module("crypto")` 导出 10 个函数；新增纯 C MD5/SHA-1/SHA-256/SHA-512、
  HMAC-SHA256、base64/hex 编解码与 randomBytes；哈希与 HMAC 多长度填充边界/UTF-8 与 Go 一致；
  base64 忽略换行、padding 校验与常见错误位置对齐；hex 大小写/错误文案对齐；randomBytes POSIX 用 /dev/urandom，
  Windows 回退时间种子 PRNG 并在文档注明非密码学安全；
- 示例/测试：新增 `examples/cbe/crypto_module.chpp`、`TestCBackendCryptoModuleExample`、`TestLowerCryptoImport`；
  探针覆盖 19 个哈希长度边界、UTF-8、HMAC 空/长密钥、base64 padding/换行/二进制往返/非法输入、hex、
  randomBytes 长度/参数/上限错误，解释器与 C 后端输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新。

**已知限制**

- Windows randomBytes 非密码学安全；极端畸形 base64 错误位置文本可能有细节差异。
- 其他内置模块（stream/test/server/requests/process/ffi/ui）仍未实现。

**下轮建议**

- 实现 `stream` 模块（import "stream" 后启用 `prints <<` 输出与 `inputs >>` 读入语法/类型转换），
  随后 test/server/requests/process 等。

## 2026-12-22（第六十六轮）自研后端第 20 轮：内置 os 模块

**做了什么**

- `ir/`：允许内置 `os` import，本地文件仍优先；列表更新为 math/json/fs/os；
- `cbackend/runtime_c.txt`：`rt_builtin_module("os")` 导出 readFile/writeFile/appendFile/readBinary/writeBinary/
  exists/remove/mkdir/listDir/join/abs/basename/dirname/getenv/setenv/cwd/chdir，以及 run/exec 显式未实现 BUILTIN 桩；
  参数按 Inspect 转字符串、writeFile/appendFile 自动建父目录并返回 nil、writeBinary 低 8 位回绕、readBinary 整数数组、
  listDir 排序、路径函数复用 fs 的跨平台 Clean/Join/Base/Dir/Abs；
- 示例/测试：新增 `examples/cbe/os_module.chpp`、`TestCBackendOsModuleExample`、`TestLowerOsImport`；
  探针与示例覆盖 setenv/getenv、chdir/cwd、自动建父目录、Inspect 参数、二进制、参数/文件错误前缀、缺失成员，
  解释器与 C 后端输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新。

**已知限制**

- os.run/os.exec 仅有未实现桩；具体 OS 错误文案、Windows 非 ASCII 路径、符号链接/权限/rename 覆盖目标等边界同 fs。
- 环境变量与 cwd 修改是进程级；其他内置模块（crypto/stream/test/server/process 等）仍未实现。

**下轮建议**

- 实现 `crypto` 常用子集（md5/sha1/sha256/base64/hex/hmac 等纯 C 算法）或 `stream` 的 prints<< / inputs>> 语法与模块。

## 2026-12-22（第六十五轮）自研后端第 19 轮：内置 fs 模块

**做了什么**

- `ir/`：`lowerImport` 允许内置 `fs`（本地 fs.chpp 仍优先），内置模块列表更新为 math/json/fs；
- `cbackend/runtime_c.txt`：`rt_builtin_module("fs")` 导出 15 个原生函数；新增跨平台文件读写/追加、exists/
  isDir/size、排序 list、递归 mkdir、非递归/递归 remove、rename 与 Go filepath 风格 join/base/dir/ext/abs；
  Windows `_findfirst`/`_mkdir`/`_rmdir`/`_getcwd`，POSIX opendir/dirent/getcwd/mkdir/rmdir；
- 示例/测试：新增 `examples/cbe/fs_module.chpp`、`TestCBackendFsModuleExample`、`TestLowerFsImport`；
  探针和示例覆盖常规/Unicode 文本、嵌套目录、排序 list、重命名/删除、缺失路径、参数错误文案、路径函数与
  Windows 分隔符，解释器与 C 后端输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新。

**已知限制**

- 文件系统错误的具体 OS 文本可能不同（前缀对齐）；Windows 非 ASCII 路径受窄字符 C API 代码页限制。
- 符号链接/权限/rename 覆盖已存在目标等边界未完全对齐；fs.abs 依赖平台 cwd 规范化。
- 其他内置模块（os/crypto/stream/test/server 等）仍未实现。

**下轮建议**

- 实现 `os` 常用最小子集（getenv/setenv/cwd/chdir/readBinary/writeBinary/listDir/run 等）或 `crypto` 哈希
  （md5/sha1/sha256/base64/hex，纯 C 算法）；优先高价值的 os 环境与进程能力。

## 2026-12-22（第六十四轮）自研后端第 18 轮：内置 json 模块

**做了什么**

- `ir/`：`lowerImport` 允许内置 `json`（与 math 同一 `BuiltinModuleExpr` 路径），本地文件仍优先；
- `cbackend/runtime_c.txt`：`rt_builtin_module("json")` 导出 `parse`/`stringify`/`pretty`/`valid`；新增 JSON
  递归下降解析器（字符串转义/Unicode 代理对、数字语法与 float64→INTEGER 转换、对象/数组/literal、常见错误文案、
  截断/尾随字符/数字溢出检测）与序列化器（键 Inspect 去重后字节排序、紧凑/两空格 pretty、Go 风格字符串转义、
  浮点 f/e 阈值与最短表示、`-0`/NaN/Inf 报错、非 JSON 值 null）；`json.valid` 非字符串返回 false；
- 示例/测试：新增 `examples/cbe/json_module.chpp`、`TestCBackendJsonModuleExample`、`TestLowerJsonImport`；
  探针覆盖两轮 JSON 行为与边界、错误文本，解释器与 C 后端输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新。

**已知限制**

- 极端深层嵌套受 C 递归栈限制；非法 UTF-8 替换细节与部分畸形 JSON 的报错文本可能不同。
- 解析对象保留插入顺序；`stringify`/`pretty` 已排序，不受影响。
- 其他内置模块（os/fs/crypto/stream/test/server 等）仍未实现。

**下轮建议**

- 实现 `fs` 或 `os` 的常用最小子集（路径操作、exists、read/write/append、mkdir/list/remove 等），随后 crypto 哈希。

## 2026-12-22（第六十三轮）自研后端第 17 轮：本地模块文件 import

**做了什么**

- `ir/`：新增 `ModuleLit`/`ModuleExport`/`ModuleCreateExpr`；`lowerImport` 支持本地模块文件解析（相对导入文件目录、
  绝对路径、`.chpp`/`.px`/`index`）、本地优先、按（绝对路径+模块显示名）缓存入口、`importChain` 编译期循环检测、
  模块顶层 return 编译期拒绝；`lowerModuleEntry` 用隔离闭包 lowering 模块文件（独立 scope/funcs/global/环境 ID、
  模块顶层函数按顺序作为局部闭包、导入绑定进入根环境、根环境全部绑定活 cell 导出）；
- `cbackend/`：运行时新增内部 `RT_CELL` 与 `rt_module_lookup`/`rt_module_new`/`rt_module_bind_cell`，
  模块属性/方法查表解引用 live cell；`ModuleLit` 每次求值调用入口闭包创建新实例；
  `ModuleCreateExpr` 生成模块对象并绑定导出 cell；`BuiltinModuleExpr`/math 保持静态导出；
- 示例/测试：复用 `examples/aot_local_modules/main.chpp` 与 `examples/aot_module_reimport/main.chpp` 做 CBE 对比，
  新增临时目录本地 `math.chpp` 遮蔽内置模块对比；IR 测试覆盖入口缓存/导入独立/循环 import/顶层 return 拒绝；
  模块活状态、重复导入独立实例、函数内导入、嵌套导入、模块名显示/成员错误全部与解释器逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新。

**已知限制**

- 其他内置模块、`~/.chronos/packages` 尚未支持；循环 import 编译期检测（不可达分支环也会拒绝）。
- 模块顶层函数/变量前向引用/互递归不支持（与局部命名函数同限制）；模块顶层 return 拒绝。
- 命名导入名字列表按解释器现有语义忽略；math.random/randInt 与 Go 随机序列不同。

**下轮建议**

- 继续补齐标准库模块（json/fs/os/crypto/stream/test/server 等），优先实现纯值/路径/JSON 与文件 API 的最小常用子集。

## 2026-12-22（第六十二轮）自研后端第 16 轮：内置 math 模块

**做了什么**

- `ir/`：新增 `BuiltinModuleExpr`；`LowerWithBase` 接受主文件目录，`lowerImport` 支持内置 math 的默认/别名导入、
  重复导入复用变量；本地模块文件按解释器解析规则检测后明确拒绝；其他模块报不支持；
- `cbackend/`：运行时新增 `RT_MODULE`/`RtModule`、模块 type/str/property/method/equal 语义；
  `RtClosure.is_builtin` 与 `BUILTIN` 类型；`rt_call` 支持原生内置函数可变参数；新增 `rt_builtin_module("math")`
  及全部 math 导出函数/常量（数值和数字字符串转换、错误文案对齐解释器，随机用 C rand 时间种子）；
  `BuiltinModuleExpr` 代码生成与 CLI baseDir 传递；
- 示例/测试：新增 `examples/cbe/math_module.chpp`、`TestCBackendMathModuleExample`、`TestLowerMathImport`、
  `TestLowerRejectsLocalModuleFile`、拒绝用例 import-unsupported-module；探针覆盖模块/函数值打印、函数值保存调用、
  数值/字符串、错误文案、随机范围、局部导入与重复导入，输出与解释器逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新。

**已知限制**

- 仅支持内置 `math`；本地模块文件（`.chpp`/`.px`/`index` 相对或绝对路径）、其他内置模块、第三方包解析仍未实现。
- `math.random`/`randInt` 使用 C `rand()`，与 Go 随机序列不同；仅保证范围/类型。
- 命名导入的名字列表按解释器现有语义忽略；本地文件遮蔽内置模块时明确报错，不会静默绑定。

**下轮建议**

- 本地模块文件 `import`（相对/绝对路径、模块文件独立环境、导出快照、循环导入检测），随后其他内置模块。

## 2026-12-22（第六十一轮）自研后端第 15 轮：match 表达式

**做了什么**

- `ir/`：`MatchExpr`/`MatchCase`；`Lower` 支持 match 作为表达式/语句/返回值与嵌套；
  条件全部先 lower、再降低分支体；分支内直接 return/break/continue 编译期明确拒绝（避免与解释器
  返回 ReturnValue/Break/Continue 值对象的语义静默偏离），分支内循环自己的 break/continue 允许；
  `walkExprRefs` 遍历 match 的 value/条件/分支语句，闭包跨 match 捕获外层变量；
- `cbackend/`：`matchExpr` 用 GNU statement expression 生成（保存恢复 `_res`、value 只求值一次、
  惰性 if/else-if 条件链、分支结果捕获、无匹配返回 nil）；`captureStmts` 将分支语句渲染进表达式；
  运行时新增 `rt_match_values_equal`（tag 不等即不等，int 与 float 不相等等价解释器 objectsEqual）；
- 示例/测试：新增 `examples/cbe/match.chpp`、`TestCBackendMatchExample`、`TestLowerMatchExpression`、
  `TestLowerMatchCapturesThroughClosure`；拒绝用例匹配分支逃逸控制流；探针覆盖 count/order/nested/
  identity/loop/try/closure/local function，与解释器输出逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新。

**已知限制**

- match 分支沿用外层环境；分支内重复声明受 C 后端现有静态规则限制；分支内直接逃逸控制流显式编译期拒绝。
- match 仍是值相等匹配（无解构/模式绑定），与解释器一致；生成依赖 GNU statement expression（GCC/Clang/TCC）。

**下轮建议**

- 模块 `import` 与本地模块文件（先实现本地文件解析与独立模块环境，再补标准库模块 math/json/fs 等）。

## 2026-12-22（第六十轮）自研后端第 14 轮：export 语句与局部命名函数

**做了什么**

- `ir/`：`FunctionLit.ClosureName`；`Lower` 支持顶层/局部 `export fn`、`export expr`、`export {names}`；
  局部命名函数按闭包绑定到当前环境变量（支持自递归、闭包捕获、`for` 每轮 cell、`catch`/`if` 块、
  顶层 `if` 中全局函数）；命名函数表达式与重复局部命名函数明确拒绝；
  调用解析改为变量/局部函数优先于顶层函数与内置函数；
- `cbackend/`：闭包 name/display 使用 `ClosureName`；`FindCompiler` 优先系统 gcc/clang/cc 与 Windows
  常见 MinGW 路径，内置 TinyCC 最后回退；GCC/Clang 编译选项改为 `-std=gnu11 -O0`，因为 Windows x64
  下 `-O1`/`-O2` 会在 `try`/`catch` + 运行时错误示例中触发 msvcrt longjmp/RtlUnwind 崩溃
  （`classes`、`exceptions` 等稳定复现；`-O0` 全部示例通过，待定位生成代码 setjmp 问题后恢复优化）；
- 示例/测试：新增 `examples/cbe/export.chpp`、`TestCBackendExportExample`、
  `TestCBackendLocalNamedFunctionErrors`（try 中局部函数参数错误）、IR lowering/捕获测试；
  探针覆盖顶层 `export fn`/局部递归/隐式返回值、遮蔽顶层函数、for 闭包捕获、catch 内函数、
  顶层 if 全局函数、声明语句结果函数值、类型标注局部函数、重复运行稳定性，与解释器逐字节一致；
- 文档：`docs/BACKEND.md`、`cbe.go` 帮助、CHANGELOG 更新。

**已知限制**

- `export` 仅语言语义，不产生跨文件模块可见性；`import` 仍未支持（下轮）。
- 局部命名函数不支持前向引用/互递归；同作用域重复声明编译期拒绝；命名函数不能作为表达式值。
- 内置 TinyCC 回退路径在部分 `try` + 函数值错误组合下仍可能不稳定，默认优先使用系统 GCC/Clang。

**下轮建议**

- 模块 `import` 与本地模块文件（先实现 `local`/`source` 语义并对齐解释器）。

## 2026-12-22（第五十九轮）自研后端第 13 轮：泛型类与特化

**做了什么**

- `ir/`：`ClassLit.TypeParams`、`NewExpr.TypeArgs`；`Lower` 接受泛型类声明与 `new C<...>` 类型实参；
- `cbackend/`：运行时新增类类型参数/字段约束、`rt_class_add_type_param`、`rt_type_replace`、
  `rt_class_method_copy`、`rt_specialize_class`、`rt_new_instance_typed`；泛型 `new` 生成特化类并替换方法与返回类型元数据，
  按自身 init 参数名推断字段类型约束；`rt_prop_set` 执行字段类型转换/检查；错误文案与解释器对齐；
  `newBox` 类型实参数组与特化调用，类字面量注册 type params；
- 示例/测试：新增 `examples/cbe/generics.chpp`、`TestCBackendGenericsExample`、`TestLowerGenericClassesAndNewTypeArgs`；
  探针覆盖 `new GB<int>`、类型实参校验、字段约束、泛型继承/super、字段赋值转换、直接类调用不特化、
  实例 `str`/`type` 名称，与解释器输出一致；
- 文档：`docs/BACKEND.md` 更新到第 13 轮，`cbe.go` 帮助与 CHANGELOG 更新。

**已知限制**

- 泛型函数仅忽略类型参数；不支持泛型接口/泛型方法独立类型参数/类型别名；泛型类由 `new` 特化，直接类调用不特化。
- 字段类型约束按解释器规则只从自身 `init` 参数名与类型替换推断；异常输出无调用栈帧。

**下轮建议**

- 模块 `import`/`export` 与局部模块文件，然后标准库模块、transaction/time-travel/concurrency。

---

## 2026-12-22（第五十八轮）自研后端第 12 轮：函数/方法类型标注与返回类型

**做了什么**

- `ir/`：`Var.TypeHint`、`Function`/`FunctionLit.ReturnType`；`Lower` 支持函数/闭包/方法参数与返回类型标注、
  C 风格返回类型函数、泛型函数类型参数忽略；显式拒绝大数/指针类型标注；
- `cbackend/`：`RtClosure` 增加参数类型/参数名/返回类型元数据；新增 `rt_type_ok`/`rt_parse_int64`/`rt_coerce_type`；
  `rt_call` 区分未绑定严格调用（arity、参数转换检查、返回转换/void 检查）与绑定方法/init（仅参数转换、缺省 nil/
  忽略多余、无严格错误与返回检查）；类直接方法调用 `C.m(...)` 走未绑定严格调用；顶层直调经单例闭包 `rt_call`
  实现运行期检查；生成参数元数据数组；
- 示例/测试：新增 `examples/cbe/typed_functions.chpp`、`TestCBackendTypedFunctionsExample`、
  `TestLowerTypedFunctionsAndMethods`；不支持样例改为 big int 参数标注；探针覆盖类型转换/错误文案/arity、
  返回类型/void/any 检查、隐式返回/循环 return/try 内 return、绑定方法与 init 仅转换、字段闭包与 HOF 回调、
  类型标注闭包作为参数、泛型函数等，与解释器输出一致；
- 文档：`docs/BACKEND.md` 更新到第 12 轮，`cbe.go` 帮助与 CHANGELOG 更新。

**已知限制**

- 变量类型标注（除 `let dict`）、泛型类仍不支持；big int/big float/long/指针类型标注编译期拒绝。
- 泛型函数只忽略类型参数，不做特化；异常错误输出无调用栈帧。

**下轮建议**

- 模块 `import`/`export` 与局部模块文件，然后标准库模块与泛型类。

---

## 2026-12-22（第五十七轮）自研后端第 11 轮：接口与 implements

**做了什么**

- `ir/`：新增 `InterfaceLit`/`InterfaceRef`；`ClassLit.Interfaces` 保存接口名与解析后的接口变量/函数引用（未解析保留运行期错误路径）；
  `Lower` 支持 interface 声明（顶层/局部）和 `class C implements I, J`；`captures.go` 处理 implements 引用的外层局部接口捕获；
- `cbackend/`：新增 `RT_INTERFACE`/`RtInterface` 与 `rt_new_interface`/`rt_interface_add_method`/
  `rt_class_missing_interface`/`rt_class_implements`；类创建时在属性/方法注册后执行接口校验，错误文案与解释器一致；
  `type`/`str`/`==` 支持接口对象；接口对象调用/属性/方法错误与解释器一致；
- 示例/测试：新增 `examples/cbe/interfaces.chpp`、`TestCBackendInterfacesExample`、`TestLowerInterfaceAndImplements`；
  不支持样例从 implements（已支持）改为泛型类；探针覆盖接口对象类型/打印、缺方法/缺接口/非接口、继承方法满足接口、
  局部接口与类、接口对象调用/属性/方法错误，与解释器输出一致；
- 文档：`docs/BACKEND.md` 更新到第 11 轮，`cbe.go` 帮助与 CHANGELOG 更新。

**已知限制**

- 接口仅做类声明时的名称校验（不检查方法参数个数/类型，与解释器一致）；无接口继承、运行时接口类型标注/鸭子类型。
- 接口对象不可调用、不可访问属性；接口重复声明编译期拒绝；泛型类、方法类型标注/else、struct、类重定义等仍不支持。

**下轮建议**

- 模块 `import`/`export` 与局部模块文件，然后泛型类/方法类型标注与标准库模块。

---

## 2026-12-22（第五十六轮）自研后端第 10 轮：继承与 super

**做了什么**

- `ir/`：`ClassLit` 增加 `Super`；`FunctionLit` 增加 `SuperVar`；新增 `SuperGet`；
  `Lower` 支持 `extends`、`super.method`/`super.property`、嵌套闭包中的 super；
  `captures.go` 传播 this/super 隐藏变量；
- `cbackend/`：运行时 `RtClass.super`、`RtClosure.def_class`、`rt_class_set_super`（类型检查/继承环）、
  `rt_class_find_method_chain`、`rt_super_get`；方法与继承 init 沿父类链查找，super 方法绑定当前实例、
  super 属性读直接父类默认属性；类成员访问保持只查自身；实例化只拷贝自身类默认字段；
  类字面量先求值父类表达式再设置 super，方法闭包记录定义类并在方法入口绑定 this/super cell；
- 示例/测试：新增 `examples/cbe/inheritance.chpp`、`TestCBackendInheritanceExample`、`TestLowerInheritanceAndSuper`；
  extends 样例从拒绝改为支持，implements 保持拒绝；探针覆盖多级继承、super 方法/属性/绑定方法、嵌套闭包 super、
  父类字段默认值不复制、继承 init、super 错误文案，与解释器输出一致；
- 文档：`docs/BACKEND.md` 更新到第 10 轮，`cbe.go` 帮助与 CHANGELOG 更新。

**已知限制**

- 接口/`implements`、泛型类、方法参数/返回类型标注、方法 `else`、struct、类重定义仍不支持；`super` 属性赋值编译期拒绝。
- 父类字段默认值不复制到子类实例，`super.property` 只读直接父类默认属性，`C.member` 只查自身成员（均对齐解释器）。

**下轮建议**

- 接口 `implements`/接口对象类型与校验，然后模块 `import`/`export` 与泛型类/方法类型标注。

---

## 2026-12-22（第五十五轮）自研后端第 9 轮：类与实例（基础）

**做了什么**

- `ir/`：新增 `ClassLit`/`NewExpr`/`Property`/`PropertyAssign`/`PropertyCompoundAssign`/`ErrorExpr`；
  `FunctionLit` 增加 `ThisVar`；`Lower` 支持 class 声明（顶层/函数内局部类）、属性默认值、方法、`new`、`this`、
  属性读写/复合赋值、类名调用；方法内闭包捕获 `this`；`ir/captures.go` 纳入新节点；
  方法调用不再按 builtin 白名单编译期拒绝，改为运行期分派以支持用户类方法；
- `cbackend/`：新增 `RT_CLASS`/`RT_INSTANCE` 运行时（类、实例、字段表、方法表、绑定方法）；
  `rt_new_class`/`rt_class_add_*`/`rt_prop_get`/`rt_prop_set`/`rt_new_instance`/`rt_bind_method`；
  `rt_call` 支持类调用构造；bound method 为 `METHOD`、打印 `<method name>`，允许缺省/多余参数；
  `rt_repr_string`/`rt_values_equal`/`rt_method` 接入类与实例；emitClosure 在方法入口绑定 `self->receiver` 到 this cell；
- 示例/测试：新增 `examples/cbe/classes.chpp`、`TestCBackendClassesExample`、
  `TestLowerClassDeclarationAndMethodCaptures`、`TestLowerMethodCallAllowsUserMethods`；
  class extends 加入不支持样例；探针验证类/实例/this/绑定方法/类成员访问/局部类/闭包捕获 this 与解释器一致；
- 文档：`docs/BACKEND.md` 更新到第 9 轮，`cbe.go` 帮助与 CHANGELOG 更新。

**已知限制**

- 暂不支持继承/`super`、接口/`implements`、泛型类、方法参数/返回类型标注、方法 `else`、struct、类重定义、表达式位置 class。
- 类属性默认值在类声明时求值并浅拷贝到实例（数组/字典默认值跨实例共享，与解释器一致）。

**下轮建议**

- 继承与 `super`（父类链、字段/方法查找），然后接口/`implements` 与模块。

---

## 2026-12-22（第五十四轮）自研后端第 8 轮：异常处理

**做了什么**

- `ir/`：新增 `TryStmt`/`ThrowStmt`；`Lower` 支持 try/catch/finally/throw、catch 独立 scope/env 与 catch 变量；
  `ir/captures.go` 纳入 try/catch/finally/throw 的闭包捕获遍历；
- `cbackend/`：运行时新增 `RtTryFrame`/`rt_try_top` 异常帧栈、`rt_raise_message`/`rt_exc_string`/`rt_throw_value`/
  `rt_rethrow_value`，`rt_errorf` 改为可捕获；`TryStmt` 生成 setjmp 状态机，finally 在所有路径执行并保留 try/catch 结果；
  try/catch/finally 内 return/break/continue 通过 flow 变量与 goto 逐层穿过 finally，
  finally 自身的 return/break/continue 按解释器语义忽略；catch 环境每次 catch 执行独立 cell；未捕获异常退出码 1；
- 示例/测试：新增 `examples/cbe/exceptions.chpp`、`TestCBackendExceptionsExample`、`TestCBackendUncaughtThrow`、
  `TestLowerTryStatementAndCatchCapture`；探针覆盖 finally 控制流、嵌套异常、finally 抛错覆盖 return/catch、
  catch 环境闭包捕获（每次 catch 独立）、回调抛错、深层闭包抛错、未捕获 throw，与解释器输出一致；
- 文档：`docs/BACKEND.md` 更新到第 8 轮，`cbe.go` 帮助与 CHANGELOG 更新。

**已知限制**

- 异常错误输出没有解释器的调用栈帧（`at f() line N`）；显式 throw 不带行号、运行时错误带行号，与解释器格式对齐到无栈版本。

**下轮建议**

- 类/接口（字段、方法、继承、`this`/`super`、`new`），然后模块 `import`/`export`。

---

## 2026-12-22（第五十三轮）自研后端第 7 轮：闭包与函数值

**做了什么**

- `ir/`：新增 `FunctionLit`/`FuncRef`/`Call.Callee`/`Program.Lits`，变量/函数/匿名函数新增 `EnvID`；
  `Lower` 支持匿名函数、顶层函数值引用、任意函数值调用表达式；新增 `ir/captures.go` 计算自由变量并向外层闭包传播；
  顶层 `for` 循环体里的 `let` 改为循环环境局部变量；
- `cbackend/`：变量改为 `RtCell *` 单元并按环境预分配（主环境、函数/闭包调用、每次 `for` 迭代）；
  闭包按引用捕获 cell，`while`/`if` 共享所在环境、`for` 每轮新 cell（与解释器环境语义对齐）；
  运行时新增 `RT_FUNCTION`、`RtClosure`、`rt_cell_*`、`rt_closure_new`、`rt_call`；
  顶层函数值使用单例包装器，匿名函数每次求值新对象；动态调用先求值被调表达式再按序求值实参；
  函数值打印/type/身份相等/arity 错误/非函数错误对齐解释器；
  数组高阶方法 `map/filter/forEach/find/reduce` 通过 `rt_call` 实现；
- 示例/测试：新增 `examples/cbe/closures.chpp`、`TestCBackendClosuresExample`、
  `TestLowerFunctionLiteralCaptures`、`TestLowerNestedLiteralCapturePropagation`、`TestLowerFuncRefAndDynamicCall`、
  `TestCBackendFunctionValueErrors`；闭包环境/循环类型/嵌套捕获/共享修改/显示文本/错误文案探针与解释器一致；
- 文档：`docs/BACKEND.md` 更新到第 7 轮，`cbe.go` 帮助与 CHANGELOG 更新。

**已知限制**

- 闭包只能捕获字面量之前已声明的外层局部变量；前向引用局部闭包与互递归闭包暂不支持。
- 内置函数值 `let f = print`、全局形式 `map(arr, fn)`、`sort(arr, fn)` 仍编译期拒绝（数组方法形式已支持）。

**下轮建议**

- `try/catch/finally/throw` 异常机制（与运行时 `rt_errorf` 结合），然后类/接口与模块。

---

## 2026-12-22（第五十二轮）自研后端第 6 轮：字典类型

**做了什么**

- `ir/`：新增 `TypeHash`、`HashLit`/`HashPair`；`Lower` 支持字典字面量与 `let dict d = {}`（解析器在 dict 标注下把 `{}` 转为空字典），
  字典字面量按行号+键字符串排序保证生成源码稳定；
- `cbackend/`：新增 `RT_HASH` 运行时（插入顺序键值表）、`rt_hash_set/get/has/remove/keys/values`；
  `rt_index_get/rt_index_set`、`rt_iter_len/rt_iter_at`、`rt_blen`、`rt_repr_*`、`rt_fprint_val`、`rt_values_equal`、
  `rt_method` 接入字典；键语义对齐解释器 `HashKey`（整数/浮点/字符串/布尔，类型区分、字符串 h*31+byte）；
- 示例/测试：新增 `examples/cbe/dict.chpp`、`TestCBackendDictExample`、`TestLowerHashLiteralAndEmptyDict`；
  边界探针（空字典、missing get、nil 值与默认值、has/remove、类型不同键、浮点键、字典相等性）解释器与 C 后端输出一致；
- 文档：`docs/BACKEND.md` 更新到第 6 轮，`cbe.go` 帮助与 CHANGELOG 更新。

**已知限制**

- 解释器字典遍历/打印顺序来自 Go map（不确定）；C 后端为插入顺序，依赖顺序的脚本两边都不可移植（已在文档注明）。
- 空字面量 `{}` 仍解析为空列表；空字典须用 `let dict d = {}`（或 `make dict d = {}`）。

**下轮建议**

- 闭包与函数值（匿名函数、函数作为参数/返回值、数组高阶方法），然后类/接口与异常。

---

## 2026-12-22（第五十一轮）自研后端第 5 轮：字符串/数组内置方法

**做了什么**

- `ir/`：新增 `MethodCall` 表达式；`Lower` 支持字符串/数组内置方法调用（接收者与参数有序求值），
  未知方法与参数个数在编译期报错并带行号；
- `cbackend/`：C 代码生成 `rt_method(obj, name, argc, argv)`（先求值接收者再求值参数）；
  C 运行时新增字符串方法 `length/upper/lower/trim/contains/split/replace/slice/indexOf/concat/reverse/join`
  与数组方法 `length/push/pop/shift/unshift/insert/removeAt/indexOf/contains/slice/concat/clear/join/reverse`，
  逐项对照解释器的返回值、原地修改与边界语义实现；
- 示例/测试：新增 `examples/cbe/methods.chpp`、`TestCBackendMethodsExample`、`TestLowerMethodCall`、
  `TestLowerMethodCallRejectsUnknownAndArity`；边界探针（空串、负切片、重复分隔符、越界 insert/removeAt、
  空数组 pop/shift、Unicode 长度/切片/反转）解释器与 C 后端输出一致；
- 文档：`docs/BACKEND.md` 更新到第 5 轮，`cbe.go` 帮助与 CHANGELOG 更新。

**已知限制**

- `upper`/`lower` 目前只映射 ASCII 大小写（解释器使用 Go strings.ToUpper/ToLower）；
  `trim` 已按 Unicode White_Space 对齐；
- 数组高阶方法 `map/filter/forEach/reduce/find` 与 `sort(arr, fn)` 依赖闭包，仍编译期拒绝。

**下轮建议**

- 字典类型（哈希字面量、下标读写、`keys/values/has/remove/get`、`for k in dict`），然后继续闭包与函数值。

---

## 2026-12-21（第五十轮）自研后端第 4 轮：复合赋值与循环 else

**做了什么**

- `ir/`：新增 `CompoundAssign`（变量）与 `IndexCompoundAssign`（数组下标）表达式；
  `WhileStmt`/`ForRangeStmt`/`ForEachStmt` 增加 `Else []Stmt`；`ir.Lower` 支持 `+= -= *= /=` 与
  `while/for/for-in ... else`（`%=` 解析器不支持，保留拒绝路径）；
- `cbackend/`：
  - 生成代码先求值 RHS，再读旧值/应用运算并写回（对齐解释器 evalAssignExpression 的复合赋值顺序）；
    下标复合赋值使用有序临时变量并复用 rt_index_get/rt_index_set；
  - 循环 else 通过 `__broke` 标志 + 循环栈实现：自然结束/零次迭代执行 else，break 跳过 else；
    嵌套循环 break 只影响最内层；else 体在循环栈弹出后生成，break 属于外层循环；
- 示例/测试：新增 `examples/cbe/control_assign.chpp`、`TestCBackendControlAssignExample`、
  `TestLowerCompoundAssignAndLoopElse`；不支持的样例移除 while-else 项；
- 文档：`docs/BACKEND.md` 更新到第 4 轮，`cbe.go` 帮助、CHANGELOG 更新。

**验证**

- `go build -o chpp.exe .` / `go vet ./...` 通过；`GOOS=js GOARCH=wasm go build` 通过；
- `go test ./...` 全绿（`ok chronospp 103.680s`，含 `chronospp/ir`）；
- `TestCBackendControlAssignExample` 与既有 `TestCBackendSlicesExample` PASS；
- `examples/cbe/control_assign.chpp` 解释器与内置 TinyCC C 后端输出逐字节一致。

**下轮建议**

- 继续扩展数组/字符串方法（`arr.push(x)`/`s.upper()` 等）、字典；
- 随后闭包/函数值、类/接口、异常、模块、时间旅行/并发。

---

## 2026-12-21（第四十九轮）自研后端第 3 轮：数组/字符串切片

**做了什么**

- `ir/`：`Index` 增加 `Upper`/`IsSlice`；`lowerExpr` 支持 `ast.IndexExpression` 切片（缺省下界/上界、
  数组/字符串/负索引等由运行时处理）；切片赋值仍拒绝；
- `cbackend/`：运行时新增 `rt_slice(obj, low, high, hasLow, hasHigh)`：
  - 数组/字符串长度（字符串按 UTF-8 rune）；下界/上界默认值、负索引转正、越界收敛、下界大于上界收紧；
  - 数组切片返回新数组；字符串切片按 rune 边界截取子串；
  - 生成代码对 `left/low/high` 按顺序用临时变量求值；Index 表达式支持 `IsSlice`；
- 示例/测试：新增 `examples/cbe/slices.chpp`、`TestCBackendSlicesExample`；
  `ir/ir_test.go` 补充 `TestLowerSliceExpression`，不支持样例改为切片赋值；
- 文档：`docs/BACKEND.md` 更新到第 3 轮；`cbe.go` 帮助、CHANGELOG 更新。

**验证**

- `go build`、`go vet`、`GOOS=js GOARCH=wasm go build` 通过；`go test ./...` 全绿（`ok chronospp 100.107s`，含 `chronospp/ir`）；
- `TestCBackendSlicesExample`、`TestCBackendCollectionsExample` 均 PASS；
- `examples/cbe/slices.chpp` 解释器与内置 TinyCC C 后端输出逐字节一致。

**下轮建议**

- 字典、数组/字符串方法（`arr.push`/`s.upper` 等）、复合赋值、while/for else；
- 随后评估闭包/函数值、类/接口、异常、模块、时间旅行/并发；保持 Go AOT oracle。

---

## 2026-12-21（第四十八轮）自研后端第 2 轮：数组/字符串集合支持

**做了什么**

- `ir/`：新增 `TypeArray`、`ArrayLit`、`Index`、`IndexAssign`、`ForEachStmt`；
  - 数组字面量 lowering；数组下标读/写、字符串下标读（不支持的切片仍拒绝）；
  - `for x in 数组/字符串` lowering 到 `ForEachStmt`，`for x in range(...)` 继续惰性 `ForRangeStmt`；
  - 新增 `push`/`pop` 内置函数签名；
- `cbackend/`：
  - C 运行时新增 `RT_ARRAY`：动态数组对象 `RtArray`（len/cap/items）、数组构造/拼接/增容、
    指针身份比较、数组 Inspect `[elem, ...]`、`bool(空数组)=false`、`len(arr)`；
  - 数组下标读（整数检查、负索引、越界 nil）、下标写（负索引/越界报错）、字符串 UTF-8 rune 下标、
    `rt_iter_len`/`rt_iter_at` 支持 for-in 数组/字符串；
  - 新增 `rt_index_get`/`rt_index_set`/`rt_bpush`/`rt_bpop`；代码生成支持数组字面量、下标读写、
    ForEach 循环（求值顺序顺序临时变量）；
- 示例/测试：新增 `examples/cbe/collections.chpp`、`TestCBackendCollectionsExample`；
  `ir_test.go` 增加数组/ForEach lowering 测试，更新拒绝样例（字典仍拒绝）；
- 文档：`docs/BACKEND.md` 支持表更新到第 2 轮、`cbe.go` 帮助更新支持列表。

**验证**

- `go build -o chpp.exe .` / `go vet ./...` 通过；`GOOS=js GOARCH=wasm go build` 通过；
- `go test -run TestCBackend -v .` 6 项 PASS（含数组/字符串集合示例解释器对比）；
- `go test ./...` 全绿（`ok chronospp 101.207s`）
- 实测 `examples/cbe/collections.chpp`：解释器与内置 TinyCC 的 C 后端输出逐字节一致

**下轮建议**

- 继续扩展：字典/切片/集合方法、闭包/函数值、类/接口、异常、模块、时间旅行/并发；
- 评估 Linux/macOS 受管 TinyCC 归档；保持 Go AOT 为语义 oracle。

---

## 2026-12-21（第四十七轮）自研后端第 1 轮：typed IR + C 后端 + Windows 内置 TinyCC

**做了什么**

- 新增 `ir/`（typed IR）：
  - `ir/ir.go` 定义后端无关 IR：`Program`/`Function`/`Var`/`Stmt`/`Expr`，表达式保守静态类型
    （`INTEGER`/`FLOAT`/`STRING`/`BOOLEAN`/`NIL`/`DYN`），变量解析为唯一 ID；
  - `ir/lower.go`：AST → IR，处理顶层函数收集/顺序检查、变量作用域、let/const、if/else、while、
    for range、break/continue、return、表达式与内置函数；不支持构造返回带行号错误；
- 新增 `cbackend/`：
  - `cbackend.go`：从 IR 生成 C（GNU statement expressions 保证求值顺序），支持函数原型/递归、
    局部变量提升、顶层全局变量、while/for range、隐式 `_res` 返回（部分控制流）、运行时错误行号；
  - `runtime_c.txt`：动态 `RtValue` 运行时（nil/bool/int64/float64/string），匹配解释器主要运算/
    比较/逻辑/打印/类型转换/len（UTF-8 计数）/abs/min/max 语义；Windows 使用二进制模式输出 LF；
  - `compiler.go`：C 编译器查找与编译驱动；TinyCC 支持（`-B`、Windows 不传 `-lm`、GNU 扩展兼容）；
- 按用户选择接入 **TinyCC**（方案 2：用户免安装、内部带编译器）：
  - Windows 构建内嵌 TinyCC 0.9.27 win64（`cbackend/tcc-win64.zip`，LGPL-2.1+，附 `TCC-LICENSE.txt`）；
  - 首次 `chpp cbe` 自动解压到 `CHPP_TOOLCHAINS_DIR`/`~/.chronos/toolchains/tcc-0.9.27-win64/` 并复用；
  - 查找顺序：`--cc` > `CHPP_CC` > 内置/受管 TinyCC > PATH `tcc` > PATH/Windows 常见 gcc/clang/cc；
  - tinycc 兼容修复：Windows 用 `_strtoi64` 替代 msvcrt 缺失的 `strtoll`；
- 新增 CLI `chpp cbe`（别名 `chpp backend`），支持 `-o`、`--emit-c`、`--emit-c-only`、`--cc`、`--help`；
  不修改现有 Go AOT；
- 新增 `examples/cbe/basic.chpp`、`ir/ir_test.go`、`cbe_test.go`；新增 `docs/BACKEND.md`；更新 README 中英文、
  `docs/README.md`、`i18n.go`、`main.go`。

**验证**

- `go build -o chpp.exe .` / `go vet ./...` 通过；`GOOS=js GOARCH=wasm go build` 通过；
  `go test ./...` 全绿（`ok chronospp 100.717s`，含 `chronospp/ir`）
- `go test -run TestCBackend -v .`：5 项 PASS（基础示例对比、emit-c-only、不支持构造拒绝、
  运行时除零错误、Windows 默认内置 TinyCC 选择）
- 实测 `examples/cbe/basic.chpp`：解释器与 C 后端（内置 TinyCC 0.9.27）输出逐字节一致；
  `--cc C:\msys64\mingw64\bin\gcc.exe` 回退路径也编译运行通过
- Windows 端到端：内置 TinyCC 解压到受管缓存，生成可执行文件约 35 KB（TCC 静态链接）

**下轮建议**

- 继续沿 `docs/BACKEND.md` 路线扩展：数组/字典/下标切片 → 闭包/类/接口 → 异常/模块 → 时间旅行/并发；
- 支持 Linux/macOS 的受管 TinyCC 归档（当前非 Windows 使用 PATH 中 tcc/gcc/clang）；
- 修复 C 后端首版已知限制（函数前向调用顺序、隐式返回的循环/分支边界、运行时错误栈）；
- 现有 Go AOT 仍为语义 oracle，不切换默认后端。

---

## 2026-12-21（第四十六轮）AOT 本地模块二次 import 状态独立 + 清理 AOT.md 旧限制

**做了什么**

- `aot.go` 的本地模块/第三方包模块编译从“包级全局 env + 顶层函数 + init 重置”改为**模块工厂函数**：
  - `genModuleFactory` 在工厂函数体内创建 `aotNewEnv()`，模块顶层声明、函数闭包和常量都在该函数体内生成；
    每次 import 调用工厂都创建独立 env、顶层绑定与函数闭包，模块对象持有一个实例 env；
  - 模块顶层命名函数作为闭包表达式语句生成（支持递归、参数类型重载注册与调用），不再写入包级全局函数/变量；
  - `compileModule` 仍按 `完整路径|modName` 缓存工厂函数源码，但缓存的是工厂，不是模块实例；
    同文件循环 import 仍由 `stack` 以完整路径检测并报 `circular import detected`；
  - 函数内/循环内重复执行同一 `import` 语句、顶层重复 `import`、嵌套模块 import 均得到独立模块实例状态；
- 新增 `examples/aot_module_reimport/`（`state.chpp`、`wrap.chpp`、`main.chpp`）覆盖顶层重复 import、函数内重复 import、
  嵌套模块状态独立与模块递归函数；新增 `TestAOTParityLocalModuleReimport`；
- `docs/AOT.md` 清理过期限制/矛盾标注：隐式返回值旧差异说明、match 表达式分支/函数 else/prints/start/close/UI/FFI 方法 ❌ 标注、
  “不支持（编译期报错）”表述、运行时报错“不完全一致”表述；工具链说明见上一轮；
- `docs/AOT_PARITY.md` 本地模块行改为独立 env+闭包工厂并附测试；§6 剩余项减为 2 项（start 阻塞内建 GIL、错误值二元算术）；

**验证**

- `go build -o chpp.exe .` / `go vet ./...` 通过；`go test ./...` 全绿（`ok chronospp 100.476s`）；
  `GOOS=js GOARCH=wasm go build` 通过；`chpp version` = Chronospp 2.5.1
- 定向测试：`TestAOTParityLocalModules`、`TestAOTParityPackageModules`、`TestAOTParityLocalModuleReimport` 全部 PASS
- 新示例解释器 vs AOT 输出逐字节一致（`PARITY=True`）：`a`/`b` 独立状态、函数内重复 import 的 x/y 独立状态、
  w1/w2 嵌套模块状态独立、模块递归 `fact(5)=120` 与 `nestedFact(4)=24`

**下轮建议**

- 用户已把每日自主主线改为**自研后端**（每日定时任务已更新为 `Chronospp 自研后端推进` / `Chronospp 每日推进自研后端`）；
- AOT_PARITY 剩余 2 项（start() 阻塞内建让出 GIL、错误值二元算术）按需在自研后端工作前处理，当前 Go AOT 保持为回归 oracle。

---

## 2026-12-21（第四十五轮）AOT 免预装 Go：受管 Go 工具链自动下载/缓存

**做了什么**

- 新增 `toolchain.go`：`chpp aot` 的 Go 工具链解析与管理：
  - 顺序：`CHPP_GO` 显式指定 → 受管缓存 `~/.chronos/toolchains/go1.23.5/` → 系统 `PATH` / `GOROOT` / 编译时 GOROOT → 自动下载；
  - 自动下载官方 Go 1.23.5（`go1.23.5.windows-amd64.zip` 等 6 个 windows/linux/darwin × amd64/arm64 归档），
    下载时显示进度、校验文件大小与 SHA-256、解压到 `~/.chronos/toolchains/go1.23.5/`；`go.dev/dl/` 失败回退 `golang.google.cn/dl/`；
  - zip（archive/zip）与 tar.gz（compress/gzip + archive/tar）解压校验路径安全（拒绝 `..`/绝对路径/符号链接越界）；
    使用临时目录完成解压后 rename 安装，支持并发安装后的缓存检查；
  - `--no-download` 禁用自动下载；`CHPP_TOOLCHAINS_DIR` 覆盖受管目录（测试/离线部署用）；`CHPP_GO` 指定 go 可执行文件
- `aot.go` 的 `cmdAOT` 改用 `ensureGoToolchain`，`aotUsage` 更新工具链顺序与 `--no-download`；其余 AOT 生成逻辑不变
- 新增 `toolchain_test.go`：归档选择、受管缓存解析、zip/tar.gz 解压、zip 路径穿越拒绝、
  以及 `CHPP_TEST_REAL_GO_DOWNLOAD=1` 门控的真实下载端到端测试（下载 Go 1.23.5 → `go version` 验证 → 用该工具链 `cmdAOT` 编译脚本并运行）
- 文档：README.md / README.en.md 的 AOT 章节改为「无需预装 Go，首次自动下载/缓存」并补充 `--no-download`、`CHPP_GO`、`CHPP_TOOLCHAINS_DIR`；
  docs/AOT.md 开头旧"实验性子集"描述更新为当前基本对齐状态，并记录工具链查找顺序

**验证**

- `go build -o chpp.exe .` / `go vet ./...` 通过
- `go test -run TestGoToolchain -v .` 全部 PASS
- 真实下载验证（`CHPP_TEST_REAL_GO_DOWNLOAD=1`）：下载 `go1.23.5.windows-amd64.zip` 约 24s，
  `go version` 输出 `go version go1.23.5 windows/amd64`，用它执行 `cmdAOT` 编译并运行脚本输出 `tc-ok`，测试 PASS（55.72s）

**下轮建议**

1. 本地模块二次 import 函数状态独立
2. `start()` 任务内其它阻塞内建让出 GIL（requests/fs/process 等）
3. 错误值直接作为二元算术操作数等非常规路径（或继续评估正式版发布）

---

## 2026-12-21（第四十四轮）AOT 局部声明时机 + 顶层函数名赋值

**做了什么**

- 补齐 AOT_PARITY 第 1 节最后两个 ❌：
  - 函数/闭包/方法/for 循环体/catch 块内局部 `let`/`const`/`import`/嵌套命名函数的**运行时绑定时机**：
    - 每个显式局部变量生成运行时声明标志（`g.localDefFlags`），函数/闭包/方法/for/catch 的局部变量声明处输出 `var __defN bool`；
    - 读取：声明执行前沿新增的 `env.parent` 作用域链找外层绑定（外层局部/全局/顶层级函数），找不到 `identifier not found`（可 catch）；内置函数值/调用遮蔽在声明前回退 `aotBuiltinValue`；声明执行后直接读 Go 变量快路径；
    - 赋值：声明执行前普通 `=` 用新增 `aotEnvAssignLocal` 沿链找已有绑定（找到更新外层，找不到在当前 env 新建并标记声明生效）；复合赋值先求值 RHS，再读旧值；声明执行后走 `aotEnvAssign`；
    - 调用：声明执行前的局部函数值调用回退 `aotEnvCallDual(currentEnv)` 沿链查找（顶层函数名读取/调用也由 mainEnv 静态改为 currentEnv 链，支持函数内动态新建的同名绑定）；声明执行后走 `aotCall(goVar)`；
    - 移除 for/catch 对显式局部变量的启动时预绑定，`let` 执行时才 `aotEnvDefine`；`if/while` 共享函数 env 条件声明、for 每轮 loopEnv、闭包捕获声明前后、catch 块局部、赋值隐式创建局部绑定均对齐解释器
  - 给**顶层函数名直接赋值**（`fn f(x) {...}; f = 5`）：
    - `collectAssignedFuncs` 递归 AST（含所有函数体/闭包，reflect 遍历）记录被赋值顶层函数名，禁用 `topSimple` 直调快路径；
    - `emitAssign` 对未解析到静态变量槽但属于顶层函数的名字生成新运行时 `aotEnvAssignName(currentEnv, name, val)`：沿 env.parent 找已有普通绑定更新，或当前 env 新建绑定；重载表不受影响；支持普通/复合赋值；
    - 读取/调用顶层函数名在函数内改用 `currentEnv` 作用域链（env.parent 新增），支持函数内/定义前赋值、被覆盖后调用报 `not a function`、带类型标注重载按 overloads 优先分派
- 示例/测试：新增 `examples/aot_local_let_timing_demo.chpp`、`examples/aot_fn_assign_demo.chpp`、
  `TestAOTParityLocalLetDeclarationTiming`、`TestAOTParityTopLevelFunctionAssignment`；
  另用 20+ 组探针逐项对比解释器与 AOT 输出/退出码（声明前读/赋值/复合赋值、if/while/for/catch、闭包捕获、
  内置函数遮蔽、嵌套命名函数遮蔽、赋值创建局部绑定、函数赋值普通/重载/定义前/函数内/复合赋值等）全部一致
- 文档：AOT_PARITY 两行 ❌→✅、第 6 节剩余项与已完成列表更新；AOT.md 新增两条支持行并删除不支持清单；
  CHANGELOG/本日志追加本轮

**验证**

- 本地 Windows：`go build -o chpp.exe .` 通过；`go vet ./...` 通过；`go test ./...` 全绿（`ok chronospp 182.036s`，interpreters/lexer/parser 通过）；
  `GOOS=js GOARCH=wasm go build` 通过
- 定向测试：`TestAOTParityLocalLetDeclarationTiming`（3.06s）、`TestAOTParityTopLevelFunctionAssignment`（2.79s）均 PASS

**下轮建议**

1. 本地模块二次 import 函数状态独立（同一 完整路径|import basename 共用生成的 Go 变量/闭包）
2. `start()` 任务内其它阻塞内建让出 GIL（requests/fs/process 等）
3. 错误值直接作为二元算术操作数等非常规路径

---

## 2026-12-21（第四十三轮）AOT 隐式变量创建 + 未定义标识符运行时错误

**做了什么**

- 补齐 AOT_PARITY 上一轮记录的 ❌ 项「未声明直接赋值在当前 env 隐式创建变量」：
  - 扫描：`scanNamedFuncLits` 的 AssignExpression 分支收集普通 `=` 的标识符目标（`g.scannedAssigns`）；
    在各作用域扫描后把未静态声明的名字注册为隐式变量（`g.implicitGo` 按 Go 变量名记录）：
    prepareTopLevel 顶层全局、genFunction/genClosureBody/methodBody 三个函数体、emitFor 循环体、emitTry catch 块；
    已有外层静态变量/函数名不新建局部；for/catch 不为隐式变量预绑定，保证赋值前读取报错
  - 运行时：新增 `aotEnvAssignAuto(owner, cur, name, p, val)`（已有绑定→aotEnvAssign；无绑定→当前 env 新建绑定不记历史），
    隐式变量读取走 `aotEnvReadDual`、赋值走 auto、复合赋值先读 env 旧值再运算；
    未声明复合赋值（无静态变量）先求值 RHS 再运行时报 identifier not found；顶层/普通局部变量保持原快路径
  - 未定义标识符：emitExpr 未解析回退 `aotEnvReadDual(currentEnv)`，emitCall 未解析回退 `aotEnvOverCall(currentEnv)`，
    对齐解释器运行时 identifier not found（可被 try/catch，带行号错误）
- 探针验证：顶层隐式/先赋值后 let/函数内局部/闭包/匿名函数/方法/for 循环体/catch 块/if-while/已有外层变量/遮蔽内置/rollback
  等 13 组场景输出与退出码一致；另发现并记录两个候选缺口：函数内局部 let 声明前读取（AOT 读 nil）、给顶层函数名直接赋值（AOT 编译期报错）
- 示例/测试：`examples/aot_implicit_var_demo.chpp`、`TestAOTParityImplicitVariables`；
  `TestAOTParityUnknownIdentifierErrors`（read / call / local_out_of_scope 未捕获完整输出对比）
- 文档：AOT_PARITY（❌→✅、新增未定义标识符 ✅、新增两个 ❌、第 6 节更新、已完成追加第 41 轮）；
  AOT.md（新增两条支持行、更新不支持清单）；CHANGELOG/日志记录

**验证**

- 本地 Windows：`go build -o chpp.exe .` / `go vet ./...` / `go test ./...` / wasm 构建（待本轮最终复跑）
- 新增测试定向通过；示例 demo `chpp run` 与 `chpp aot` 产物输出逐字节一致（exit 0）
- 性能：`scripts/aot_bench.chpp` 输出一致（fib(27)=196418、sum(300000)=44999850000）；
  9 轮交替 A/B（每轮各 3 次均值）中位数 baseline 0.353s vs 新 0.349s（-1.1%，噪声范围内等价）

**下轮建议**

- 修「函数/闭包内局部 let 声明前读取」：为局部声明变量做绑定存在检查/定义标志，注意热点读取性能（可只对 forward-read 风险变量启用）
- 修「给顶层函数名直接赋值」：运行时按 env 更新/新建绑定，并让简单函数快路径在普通绑定被覆盖后走动态调用
- 之后：本地模块二次 import 状态独立、任务内阻塞内建让出 GIL、错误值非常规操作数
- 本轮提交后推送 master 并打 preview tag（不发布正式版）

---

## 2026-12-21（第四十二轮）AOT 顶层函数绑定运行时语义（重载+变量同名 / 重复定义 / 前向引用）

**做了什么**

- 补齐 AOT_PARITY 第 73 行遗留缺口「顶层重载函数名与顶层变量同名仍编译期拒绝」并顺带修复探针发现的三个动态绑定差异：
  1. 重载函数名与顶层 let/const 同名：移除编译期拒绝；typed 顶层函数语句运行时 `aotEnvDefOverload` 注册重载表且仅无普通绑定时写普通绑定，
     untyped 定义覆盖普通绑定为该次定义的闭包；顶层调用改走运行时 `aotEnvOverCall`（精确 > 可隐式转换 > any > 当前普通绑定），
     函数/闭包/循环内部只看普通绑定 `aotEnvCallDual`；let/const 与函数共用全局变量槽与活绑定
  2. 顶层函数普通绑定按语句顺序：每个定义生成 `aotDefValN` 闭包变量；重复无类型定义之间调用/读值使用当前定义；
     类型重载优先于普通绑定；移除静态 `aotDispN` 分派函数生成
  3. 前向引用：唯一无类型定义且不与顶层变量同名的简单函数用 `aotTopDefN` 定义标志 + `aotTopCallN` 直调包装快路径，
     定义前调用报 `identifier not found`；顶层 let/const/import 变量读值改走 mainEnv 活绑定（`aotEnvReadDual`），
     声明前读取报 `identifier not found`（原先静默 nil）；函数/闭包内按调用时刻绑定状态解析；start 任务名解析新增 `aotEnvReadSoft`
- 探针发现并记录新的未支持项：未声明直接赋值 `x = 5` / 函数内 `y = 7` 解释器会在当前 env 隐式创建变量，
  AOT 编译期报 `identifier not found`（带行号，明确报错非静默）→ 记入 AOT_PARITY ❌ 与 AOT.md 不支持清单，列下轮候选
- 示例/测试：`examples/aot_top_binding_demo.chpp`（9 组场景：let 先后、const、混合重载/无类型、重复定义、前向调用/值/变量读取、函数体内前向引用）；
  `TestAOTParityTopFunctionBindings`、`TestAOTParityTopForwardErrors`（top_call / top_value / nested_caller / top_var 未捕获错误输出对比）
- 文档：AOT_PARITY 更新第 73 行 + 新增顶层绑定顺序/前向引用/隐式创建变量 ❌ 行 + 清理 pp/ 与 FFI purego 过期说明 + 重写第 6 节剩余项；
  AOT.md 新增「顶层绑定顺序 / 前向引用」行、更新同名绑定行、清理不支持清单重复项与 server 500/import 说明；CHANGELOG 顶部新增未发布条目

**验证**

- 本地 Windows：`go build -o chpp.exe .` / `go vet ./...` / `go test ./...` 全绿（chronospp 127.9s，interpreter/lexer/parser cached ok）
- 探针脚本全部对齐：over_let / over_let_after / mixed / untyped_after_typed / let_then_mixed / inside_fn / fwd / mixed_call_between / caller_forward
  / top_var_in_closure_before_decl（输出与退出码一致）；示例 demo 经 `chpp run` 与 `chpp aot` 产物逐字节输出一致（exit 0）
- `scripts/aot_bench.chpp` 输出一致；9 轮交替 A/B（每轮各 3 次取均值）中位数 baseline 0.314s vs 新 0.312s（-0.6%，噪声范围内等价）

**下轮建议**

- 补「未声明直接赋值隐式创建变量」：顶层/函数内赋值目标扫描，运行时 env.Set 创建绑定，并对比解释器函数内局部赋值返回后不可见语义
- 之后看本地模块二次 import 状态独立、任务内阻塞内建让出 GIL
- 本轮改动提交后推送远程 master 并打 preview tag（不发布正式版）

---
## 2026-12-21（第四十一轮）AOT 发布前审计补齐

**做了什么（全量核对 docs/AOT_PARITY.md 剩余项/占位项）**

- 探针发现三处真实缺口并补齐：
  1. 未知类型标注：解释器 `let money x = 1` / `make custom v = 5` 不校验未知类型（checkVarType default 放行）；
     AOT 原来在 LetStatement 编译期白名单拒绝 → 移除检查，透传 env.types（aotCheckType 对未知类型原样返回）
  2. 切片赋值：解释器 `a[1:3] = [9,8]` 实际按低界下标赋值、上界忽略（`[1,[9,8],3,4]`），`a[:] = ...` 报
     `array index must be integer`；AOT 原来编译期拒绝 → emitAssign 统一按 l.Index 下标赋值（Index nil 用 any(nil) 变量）
  3. 下标复合赋值：解释器 `a[0] += 5`、`h["k"] += 4` 支持；AOT 原来拒绝 → 新增临时变量保存 obj/idx，读旧值→运算→写回
     （var __obj any / var __idx any 修复 "use of untyped nil" 编译错误）
- server 500 正文对齐：aotServerInvoke 捕获 aotThrown 改为 t.inspect()（含 ERROR 行号+调用栈帧），mux 用 errMsg 直接 http.Error；
  对齐解释器 builtin_server.go:277 `http.Error(w, res.Inspect(), 500)`。本机两进程 curl 对比因命令挂起中止，未拿到实际响应对比；
  逻辑上直接复用已验证的 aotThrown.inspect()
- 探针 loose_slice_probe / 示例 aot_loose_slice_demo：未知类型 let/make、切片赋值、`c[:]` 错误、下标复合 +-=*、hash 复合、
  字符串下标赋值错误、越界错误、hh[true] 缺失键 NIL+INTEGER 错误、q 切片复合怪行为 → 解释器与 AOT 输出逐字节一致
  （示例把会退出 1 的 hh/q 包进 try/catch，最终 exit 0）
- 文档审计：AOT_PARITY 清理损坏的 ffi 🚧 残留行、FFI 方法行补 Linux、pp/ ❓ 改为 parser 语句盘点、补齐切片/下标复合/宽松类型/
  server 500 说明、section 5 增加 UI 回调宿主说明；AOT.md 不支持清单清理（已支持的 import/切片赋值等移除）
- 测试：TestAOTParityLooseTypesAndIndexAssign；TestAOTRejectsUnsupported 移除两个已支持用例

**验证**

- 本地 Windows：go build / go vet / go test ./... / wasm 构建待运行；上一轮 CI 修复提交 ddc0d18 的 workflow 在排队

**下轮继续**

- 查看 CI（preview42 修复提交）结果；若全绿 → 检查版本号位置并按正式版流程（非 preview tag）发布 v2.5.1；
  若仍有失败则先修复。

---

## 2026-12-21（第四十轮）AOT 功能对齐：start() 任务错误对象值传播

**做了什么**

- 探针 task_err_probe2/3/4（解释器先测）：任务失败对象放在结果数组；`r[0]` 在 let/type/print/str/len 使用处即传播（try 捕获只取消息）；
  `str(r)`/`print(r)` 整个数组显示元素完整 Error.Inspect（带 line + at 帧）；for 迭代变量用于 print 时传播、未使用不传播；
  未捕获传播保持任务出错 line+frames
- 运行时（aot_runtime.txt）：
  - aotTaskError{msg,line,frames}；aotTaskPanicMessage 复制 aotThrown 的 line/frames；aotInspect 输出完整 inspect
  - 新增 aotPropagateErrValue(v)：是 *aotTaskError 就 panic 为 aotThrown{msg,line,frames}（保留任务出错位置与帧）
  - 接入：aotIndexGet（数组元素/hash 值）、aotCall 参数、aotBPrint 参数、aotBStr/aotBType/aotBLen 参数
- 验证：probe2（catch 路径 + str 数组）、probe3（未捕获 + 帧/行号 + 退出码）、probe4（for-in print 传播、未使用不传播、
  r2[0]-1 先传播）解释器与 AOT 输出逐字节一致
- 测试/示例：examples/aot_task_error_demo.chpp（25 行，全部 catch 不退出 1）、TestAOTParityTaskErrorValues（aotCompareScript + 未捕获子场景）
- 文档：AOT_PARITY start 行更新/新增任务错误值传播 ✅ 行、未捕获行去掉“任务错误对象仍只有消息”；AOT.md start 行 + 新行 + 不支持项；
  usage 增加 bullet；CHANGELOG/LOG 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：UI 回调宿主触发（宿主能力）；评估 docs/AOT_PARITY.md 是否已满足正式版条件并核对 https://github.com/polear234/chronospp 最新 CI。

---

## 2026-12-21（第三十九轮）AOT 功能对齐：ffi 模块 Unix（purego）实现

**做了什么**

- 对照 interpreter/builtin_ffi_unix.go：purego.Dlopen/Dlsym/SyscallN；ffiCallFloat Unix 分支用 RegisterLibFunc 注册固定类型包装器
- 运行时模板：新增 `aotFfiFloatABIFn` 钩子（平台 init 注册）；aotFfiDoCall 浮点分支优先平台钩子；分离
  `aotFfiCallFloatFallback`（整数 ABI 回退，float64 按位），Windows 默认 aotFfiCallFloat 仅保留注册失败错误 + 回退调用
- aot_ffi_unix.txt 改写为 purego 实现（linux||darwin）&&!js；原占位移入新 aot_ffi_other.txt（!windows&&!linux&&!darwin&&!js）
- cmdAOT：linux/darwin 时生成模块 go.mod 追加 `require github.com/ebitengine/purego v0.8.3` 并写 go.sum（与仓库两条 hash 相同）；
  Windows 保持无第三方依赖；embed/write aot_ffi_other.go
- 验证：Windows 目标 FFI/process 测试仍通过；用 --emit-go 生成 main.go + aot_ffi_unix.go + purego 模块文件
  GOOS=linux GOARCH=amd64 go build 交叉编译通过；新增 TestAOTParityFFIModuleUnix（仅 Linux 跑 libm/libc 端到端），CI Linux 验证
- 文档：AOT_PARITY ffi Unix 行改 ✅、header/已完成；AOT.md 模块列表与说明；usage；CHANGELOG 同步

**验证**

- 本地 Windows：go build / go vet / go test ./... / wasm 全绿（Linux 端到端测试在 Windows 跳过）
- 交叉编译：Linux ffi 生成程序 build 通过

**下轮继续**

剩余：start() 任务错误对象（错误值传播语义）、UI 回调宿主触发；随后读清单确认是否可发正式版。

---

## 2026-12-21（第三十八轮）AOT 功能对齐：ffi 模块（Windows 实现）

**做了什么**

- 读 interpreter/builtin_ffi.go（430 行）+ builtin_ffi_windows.go/unix/android/js：模块函数 load/ptr/str/deref/alloc；
  lib 方法 call/declare/symbols；FfiLib/FfiPtr 类型与 Inspect；全局保活表；整数 ABI syscall；浮点路径 Windows 注册失败（purego 未用）；
  Windows ffiDlopen/Dlsym 错误文本（会被外层再包一层，需逐字复现）
- 运行时模板追加：aotFfiLib/aotFfiPtr、aotFfiReady 与平台钩子函数变量、aotFfiModuleImpl（全部函数与方法逻辑、指针保活、
  str 渐进扫描、deref 机器字读、call/declare/symbols、浮点行为）；aotTypeName/aotInspect/aotMethod/aotBuiltinModule 接入；
  生成 Go 导入加 "unsafe"
- 平台层：aot_ffi_windows.txt（syscall.LoadDLL/FindProc/SyscallN + init 注册）；aot_ffi_unix.txt（非 Windows 占位不可用错误，
  Linux/macOS purego 待接）；embed 与 cmdAOT 写出 aot_ffi_windows.go / aot_ffi_unix.go；aotImportSupported 加 ffi
- 探针 ffi_probe.chpp（在解释器上先跑，发现 ffi.str(5) 会让解释器自身段错误 → 避开无效指针测试；避免打印指针地址）：
  模块/库/符号类型、GetCurrentProcessId/GetTickCount 类型与 >0、lstrlenA(ffi.ptr("hello"))=5、ffi.str 全量/截断/空串、
  alloc/deref、load 不存在库双层错误、ptr 缺参、deref 0、alloc 0、符号缺失双层错误、call/方法错误、declare+symbols、
  msvcrt sin 浮点注册失败 → 解释器与 AOT 输出逐行一致
- 测试/示例：examples/aot_ffi_cases/main.chpp、TestAOTParityFFIModuleWindows（仅 Windows；去掉了 TestAOTRejectsUnsupported 的 import ffi 用例）
- 文档：AOT_PARITY ffi 行 / FFI 方法行 → ✅ Windows，新增 Linux/macOS 🚧 行（手写行修复了一处 PS 反引号被转义吃掉的显示）；
  AOT.md 模块列表/不支持项、usage、CHANGELOG 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：ffi Linux/macOS（评估 purego 接入生成模块）、start() 任务错误对象（错误值传播语义）、UI 回调宿主触发。

---

## 2026-12-21（第三十七轮）AOT 功能对齐：process 模块（Linux 实现）

**做了什么**

- 读 interpreter/builtin_process.go（448 行）：find/list 读 /proc/<pid>/comm；maps 解析 /proc/pid/maps；
  readBytes/writeBytes 走 /proc/pid/mem，失败回退 process_vm_readv/writev 系统调用（架构号 amd64/arm64/386/arm）；
  readInt/writeInt/readFloat/writeFloat 小端；scanInt 扫 rw 映射 1MB 分块（>64MB 跳过，上限 10001 条）
- 重写 aot_process_linux.txt（linux&&!js）为完整 Linux 实现，全部 object 类型换 AOT 运行时类型，newError → aotFail；
  地址指针转换用从解释器移植的 unsafe.Slice+unsafe.Add 写法；aotProcInt 对齐 toInt（含 string ParseInt base 0）；
  同时把 Windows 侧 aotProcInt 从 Sscanf 改为 ParseInt base 0 并补 strconv import
- 测试：TestAOTParityProcessModuleWindows → TestAOTParityProcessModule（windows/linux 运行，其它跳过）；
  示例注释更新为 Windows/Linux；本机 Windows 运行通过；Linux 产物做 GOOS=linux 交叉编译检查（见下）
- 文档：AOT_PARITY 两行（Windows ✅ / Linux 🚧→✅）、AOT.md 模块列表与不支持项、usage、CHANGELOG/LOG 同步

**验证**

- 本地 Windows：go build / go vet / go test ./...（含新的 TestAOTParityProcessModule）/ wasm 构建全绿
- Linux：用生成的 main.go + aot_process_linux.go 做 GOOS=linux GOARCH=amd64 go build 编译检查

**下轮继续**

剩余：ffi 模块、start() 任务错误对象（错误值传播语义）、UI 回调宿主触发。

---

## 2026-12-21（第三十六轮）AOT 功能对齐：process 模块（Windows 实现）

**做了什么**

- 读 interpreter/builtin_process_win.go（423 行）与 builtin_process_other.go：10 个函数 + Toolhelp32 快照 / OpenProcess /
  ReadProcessMemory / WriteProcessMemory / VirtualQueryEx；其他平台返回「process.X 暂不支持当前系统」
- 新平台文件机制：aot_process_windows.txt（windows&&!js）、aot_process_linux.txt（linux&&!js，占位报暂不支持）、
  aot_process_other.txt（darwin/freebsd/openbsd/netbsd/js，报暂不支持，对齐解释器 other）；aot.go embed 三者；
  cmdAOT 临时目录写出 aot_process_*.go 参与 go build（aotCompile(prog) 单文件 API 不变；测试仍可单独编译 main）
- 运行时模板新增 aotProcessModuleFactory / aotProcessModule()；aotBuiltinModule case "process"；aotImportSupported 加入 process
- aot_process_windows.txt：把 object 类型换为 AOT 运行时类型（any/int64/float64/string/bool、aotArray、aotOsHash、aotNewModule），
  newError → aotFail；toInt → aotProcInt；float32 位转换用 math.Float32frombits/bits
- 编译小坑：OpenProcess 过程变量与辅助函数同名 → 辅助函数改 aotProcOpenHandle；删多余包装
- 探针 process_probe.chpp（Windows）：模块 Inspect/type、list 形状（pid INTEGER / name STRING / len>0）、find 不存在进程 -1、
  全部函数参数校验错误、无效 PID 99999999 的 OpenProcess 错误文案 → 解释器与 AOT 输出逐行一致
- 示例/测试：examples/aot_process_cases/main.chpp、TestAOTParityProcessModuleWindows（runtime.GOOS!="windows" 跳过）
- 文档：AOT_PARITY process 行拆 Windows ✅ / Linux 🚧；AOT.md 模块列表与不支持项；usage/LOG/CHANGELOG 同步
- 未做：process Linux（真实 /proc 实现）下轮移植；ffi 仍未做

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建待运行

**下轮继续**

剩余：process Linux 实现、ffi 模块、start() 任务错误对象、UI 回调宿主触发。

---

## 2026-12-21（第三十五轮）AOT 功能对齐：第三方包 import（~/.chronos/packages）

**做了什么**

- 读 interpreter resolveModulePathPackage：home/.chronos/packages/<modPath> 原路径（文件）→ 循环 ext [".chpp",".chpp",".px"] 试
  pkgDir+ext / pkgDir/index+ext → manifest.json {"main": ...}；evalImportStatement 优先级：本地文件 → 内置模块 → 第三方包
- aot.go：新增 `aotResolvePackageModule`（含 encoding/json 解析 manifest）；ImportStatement 发射改为
  local → builtin → package → 失败报错（保留 process/ffi 不支持提示）；找到包后用已有 compileModule(full, filepath.Base(mod))
- 示例/测试：examples/aot_package_cases/main.chpp（import "mylib"、import "mylib2" as pk、import "mypkg/sub" as sub）；
  packages/mylib/index.chpp（add/VER + print）、packages/mylib2/{manifest.json, lib.chpp}、packages/mypkg/sub.chpp；
  TestAOTParityPackageModules：copyTreeForTest 复制到临时 HOME/.chronos/packages，t.Setenv HOME/USERPROFILE，aotCompareScript 比较
  → PASS（2.38s）；TestAOTParityLocalModules 同步回归 PASS
- 文档：AOT_PARITY 本地模块行去掉“不解析第三方包”限制并新增第三方包行 ✅；AOT.md 模块行/不支持项只剩 process/ffi；usage 增加第三方包 bullet；
  CHANGELOG/LOG 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process 模块、ffi 模块、start() 任务错误对象（错误值传播语义）、UI 回调宿主触发。

---

## 2026-12-21（第三十四轮）AOT 功能对齐：本地模块文件

**做了什么**

- 读 interpreter evalImportStatement / resolveModulePathLocal / object.Module：本地文件优先于内置模块；每次 import 新建 modEnv 执行；
  Module.Name = filepath.Base(原 import 字符串)；属性读取/方法调用走 modEnv.Get → applyFunction；缺失方法 `module %s has no member: %s`
- 生成器重构（aot.go）：
  - `aotCompile` → `aotCompileDir(prog, baseDir)` + `newAotGen(namePrefix, mainEnv, baseDir, importer)`；cmdAOT 传 `filepath.Dir(srcPath)`
  - 抽出 `prepareTopLevel(prog)`（顶层函数/重载/全局变量收集 + 生成函数体 + 生成 var env/全局变量/funcVal 声明前置代码，主程序与模块共用）
  - aotGen 新增 namePrefix/baseDir/importer；newName 与 aotFn/aotFnVal/aotDisp 名字加前缀 `mN_`；dual 读取/调用使用 g.mainEnv
  - `aotModuleImporter`：mods 缓存（key=完整路径|import basename）、循环栈 stack、extra 包级代码缓冲、compileModule(full, modName)；
    resolveLocal 对齐解释器（绝对/相对、+chpp/+px、index 目录）
  - emitStmt ImportStatement：先本地解析（调用 compileModule 生成 aotModInitN() 并赋值绑定），找不到再走内置模块
  - 运行时（aot_runtime.txt）：aotLocalModule{name, env}；type MODULE/Inspect；aotProperty 从 env 活绑定读；aotMethod 从 env 取成员调用/缺失报错
- 探针 modtest/（mod_math.chpp、mod_util.chpp、main.chpp）：首次差异是模块名：AOT 用解析后完整路径 basename（mod_math.chpp）而解释器
  用原始 import 字符串 basename（mod_math）→ compileModule 改为传 filepath.Base(import 字符串)，缓存 key 含 modName 后输出逐字节一致
- 覆盖：import "mod_math"（省略扩展名）、import "./mod_util.chpp" as util、嵌套模块相对自身目录 import、模块加载 print 每次 import 执行、
  成员函数/变量/export fn、函数值导出调用、模块内 setFactor 修改模块变量外部可见、缺失属性 nil/NIL、缺失成员与方法调用错误文案
- 测试/示例：examples/aot_local_modules/{main,mod_math,mod_util}.chpp、TestAOTParityLocalModules；go test ./... 全绿（含 TestExamplesRun：
  子目录文件不被 glob）
- 限制：不解析 ~/.chronos/packages；同一 (路径|basename) 复用包级变量（多实例函数共享状态）；循环 import 编译期报错
- 文档：AOT.md 模块 import 行/不支持列表更新；AOT_PARITY 本地模块行改 ✅；usage、CHANGELOG/LOG 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ffi 模块、start() 任务错误对象（错误值传播语义）、UI 回调宿主触发、第三方包解析等。

---

## 2026-12-21（第三十三轮）AOT 功能对齐：顶层 let 与顶层函数同名 / 赋值类型约束

**做了什么**

- 探针确认解释器：顶层 fn 不提升（先调用 identifier not found）；`fn f; let f=5; f()` → not a function: INTEGER；
  `let f=5; f = fn()` → type mismatch: declared int, got FUNCTION 且值保持 5；`fn g; let g = fn(){...}` → g() 返回新函数；
  普通 `let x=5; x="str"` 同样因推断类型 int 报错
- 生成器（aot.go）：
  - 新增 `dualNames map[string]bool`、`isDualGlobal(name)`（比较 lookupVar 与全局槽）；全局扫描遇到同名顶层函数不再报错，
    标记 dual（若有顶层重载则仍拒绝）；顶层命名函数语句对 dual 名写全局槽并 aotEnvDefine；emitCall/emitExpr Identifier
    命中 dual 时走 aotEnvCallDual/aotEnvReadDual
  - usage 去掉「顶层 let 同名仍拒绝」
- 运行时（aot_runtime.txt）：aotEnvReadDual/aotEnvCallDual；aotEnvAssign 增加 env.types 校验：
  `val = aotCheckType(vt, val)`（隐式转换 + 类型错误，失败不改原值）
- 探针 top_let_probe.chpp 第一版差异：赋值 `f = fn(){}` AOT 允许而解释器报 declared int → 补 aotEnvAssign 类型校验后一致；
  扩展探针覆盖 a="7"→int 7、s=5 错、fl=2→float、bl=1 错、函数体内引用同名动态绑定（useOuter/outerfn）→ 输出逐行一致
- 测试/示例：examples/aot_top_let_fn_demo.chpp（38 行）、TestAOTParityTopLetFnShadow；全量 go test 通过（含既有类型标注测试）
- 文档：AOT_PARITY 原“顶层 let 与函数同名 ❌”改 ✅ 并新增赋值类型约束 ✅；AOT.md 遮蔽函数名行更新/新增赋值类型约束行；
  CHANGELOG/LOG 同步
- 限制：顶层重载函数名与变量同名仍编译期拒绝

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ffi 模块、本地模块文件、start() 任务错误对象（错误值传播语义）、UI 回调宿主触发等。

---

## 2026-12-21（第三十二轮）AOT 功能对齐：未捕获错误的行号与调用栈

**做了什么**

- 读解释器错误机制：Error.Line 在 Eval 出错最内层节点补（Filled 标记）；applyFunction 在函数结果首次为 error 时
  快照 callStack（从内到外；pushFrame 仅函数调用，行号 = fn.Body.Token.Line）；方法调用不压帧；ThrowStatement 的
  nodeLine 不参与补行号（throw 错误没有 (line N)）；Error.Inspect 输出 ERROR: msg (line N) + 倒序 at 帧；
  chpp run 在最后额外打印 "error: runtime error"
- 运行时（aot_runtime.txt）：
  - aotFrame/aotCallStack/aotLine、aotPushFrame/aotPopFrame/aotSnapshotFrames；aotThrown{msg,line,frames}；
    aotFail 记录 aotLine 与调用栈副本；aotNewThrown（throw 用，line 不设）；aotThrown.inspect()；aotTopRecover 打印
    inspect + "error: runtime error"；aotGILReleaseRestore 快照/恢复 aotLine
- 生成器（aot.go）：
  - emitStmts 每条语句前 `aotLine = N`；genFunction/genClosureBody 函数体开头 push frame + defer pop（名字用
    aotFuncMsgName，行号 Body.Token.Line）；genMethodBody 不压帧；throw 语句改成 aotNewThrown
- 探针过程：
  1) err_probe（undefined identifier）暴露 AOT 是编译期报 identifier not found（解释器运行时），此类错误不在本机制范围
  2) err_probe 改用 `[1] - [2]`：输出完全一致（ERROR: ... (line 3) + at c() line 3 / at b() line 2 / at a() line 1）但解释器多一行
     "error: runtime error" → 补尾行后一致
  3) lambda 内错误、类方法（方法不压帧，帧只有调用函数）一致；throw 首次差异（AOT 多了 (line 6)）→ aotNewThrown 不设行号后一致
- 测试：TestAOTParityErrorStacks（nested/lambda/method/throw/top 5 个子用例；用 runFile 捕获解释器输出 + 尾行与 AOT 二进制
  CombinedOutput 逐字节比较、均非零退出）；示例 examples/aot_error_cases/error_stack_demo.chpp（6 行）
- 文档：AOT_PARITY 新增未捕获错误行号/调用栈 ✅ 行；AOT.md 新增错误堆栈行；usage、CHANGELOG 同步
- 限制：语句级行号近似（多行表达式内部节点可能差行）；start() 任务错误对象仍只有消息（不含行号/帧）

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./...（含新测试）/ wasm 构建全绿

**下轮继续**

剩余：process/ffi 模块、本地模块文件、顶层 let 与顶层函数同名、任务错误对象堆栈、UI 回调宿主触发等。

---

## 2026-12-21（第三十一轮）AOT 功能对齐：数组二元运算 / 拼接

**做了什么**

- 上轮顺带发现的缺口：解释器 `+` 支持数组拼接，AOT 报 type mismatch: ARRAY + ARRAY
- 读 interpreter evalArrayInfixExpression 与 evalInfixExpression 分支顺序：
  - `==` 分支在数组分支之前 → 数组 == 走 objectsEqual（身份/指针比较）
  - 数组分支在 `!=` 之前 → 数组之间 != 报「数组不支持 != 运算」；数组之间 - * / % < > <= >= 同样报「数组不支持 X 运算」
  - `+`：拼接为新数组；HASH 之间无运算符 → type mismatch: HASH + HASH
- 运行时（aot_runtime.txt）：
  - aotAdd 尾部增加两 *aotArray 拼接（新数组）
  - aotNe 顶部数组守卫报「数组不支持 != 运算」
  - aotSub/aotMul/aotDiv/aotMod/aotLt/aotGt/aotLe/aotGe 顶部各自加两数组守卫报对应「数组不支持 X 运算」
  - （aotAdd/aotEq/aotNe 的数值/字符串/布尔/大数语义保持不变；复合赋值 += 经 aotCompoundHelper 走 aotAdd 自动支持拼接）
- 探针 array_op_probe.chpp：拼接 [1,2]+[3]、[1,2]+[]、== 身份 false、!=/-/</* 错误、链式 b=b+[3]、len、
  HASH+HASH → type mismatch；扩展：+= 拼接、>/<=/>=// /% 错误、混合元素 [1]+["a",[2]] → 两次运行解释器与 AOT 输出逐行一致
- 示例/测试：examples/aot_array_op_demo.chpp（23 行）、TestAOTParityArrayOperators
- 清单新增「数组二元运算 ✅」行；AOT.md 新增数组二元运算行；CHANGELOG/LOG 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ffi 模块、本地模块文件、顶层 let 与顶层函数同名、错误堆栈帧、UI 回调宿主触发等。

---

## 2026-12-21（第三十轮）AOT 功能对齐：match 表达式分支逃逸控制流

**做了什么**

- 探针确认解释器语义：match 表达式分支内 return 产出 ReturnValue 值对象（type RETURN_VALUE、Inspect=内层值）且分支立即结束；
  match 作为函数隐式结果时函数边界解一层 ReturnValue（g(1)=7）；`return match(...)` 的 return 包装与边界解包互相抵消；
  分支内 break/continue 产出 BREAK/CONTINUE 值对象（type/Inspect "break"/"continue"），不打断外层 for/while；
  match 语句形式里 return 照常返回函数
- 运行时（aot_runtime.txt）：aotReturnValue/aotBreakValue/aotContinueValue + aotNew* + aotUnwrapReturnVal；aotTypeName/aotInspect 分支
- 生成器（aot.go）：
  - aotGen.matchBranch/matchLoopBase；emitMatchExpr 分支内保存/设置并恢复，emitStmts 传 inFunc=true（允许 return）
  - emitReturn：matchBranch>0 时产出 ReturnValue 包装并直接 `return _res`（try flow 时写入 flow 返回码 1 的 ctrl 值）
  - emitLoopJump：matchBranch>0 且 loopDepth<=matchLoopBase（目标循环在 match 外部）时产出 BREAK/CONTINUE 包装并返回；否则普通
  - retCheck 统一解一层 ReturnValue；新增 retCheckNoUnwrap 用于显式 return（抵消包装）；genMethodBody 末尾也走 retCheck("_res")
  - genFunction/genClosureBody/genMethodBody 生成时重置 matchBranch/matchLoopBase，defer 恢复
  - 移除 emitMatchExpr 的开头拒绝检查；TestAOTRejectsUnsupported 移除 "match 表达式里的 return" 用例
- 首次对比差异：匿名函数里 `let p = match(...); return p` 解释器返回 RETURN_VALUE 而 AOT 返回内层值 → 定位为显式 return
  不应再解包（解释器 return 包装+边界解包抵消），拆分 retCheckNoUnwrap 后一致
- 示例/测试：examples/aot_match_escape_demo.chpp（61 行，合并两份探针）、TestAOTParityMatchExprEscapes
- 顺带发现（未纳入本轮）：解释器支持数组 `+` 拼接，AOT 报 type mismatch: ARRAY + ARRAY；下轮处理
- docs/AOT.md（新增 match 表达式分支逃逸行、去掉不支持项）、docs/AOT_PARITY.md（match 行 ✅、删除 ❌ 行、头部/已完成更新）、
  CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ffi 模块、本地模块文件、顶层 let 与顶层函数同名、错误堆栈帧、数组 + 数组/字典拼接、UI 回调宿主触发等。

---

## 2026-12-21（第二十九轮）AOT 功能对齐：嵌套函数重载补齐（for 循环体 / 表达式位置）

**做了什么**

- 先核实解释器让出 GIL 的位置：builtins.go 仅 sleep 释放 GIL；evaluator.go 仅 while 每 1000 轮让出；builtin_server listen；
  builtin_start 任务线程。**requests/os.exec/输入/fs 在解释器里都不让出 GIL**，因此放弃给它们加让出（会改变任务交错顺序、产生与解释器不一致的输出）；
  改为只把新加的 `aotGILReleaseRestore()`（快照当前任务输出/取消上下文、解锁、返回恢复函数）用于 aotBSleepCtx（行为不变）
- for 循环体：emitFor 在 body 发射期间 push `aotLocalOver{env: envGo, names: nestedOverNamesFromStmts(fe.Body.Statements)}`，
  pop 后继续；循环体内 typed 嵌套函数语句写入每轮新建的 loop env 重载表，调用走 aotEnvOverCall
- 表达式位置：collectNestedOver 增加 Let/Const/Return/Throw 表达式的 scanNamedFuncLitsCollect；emitExpr 命名 FunctionLiteral
  typed 分支生成 `func() any { __fnv := closure; aotEnvDefOverload(env, name, sig, __fnv, hints, &goVar); return __fnv }()`，
  返回新闭包（对齐 evalFunctionLiteral），普通绑定仅无绑定时写 store
- 探针 nested_ov2_probe.chpp：for 体内 fn k(int)/k(string) 每轮、let f = fn pick(int)/let g = fn pick(string) 后
  pick(3)=6/pick("x")=px/f(3)=6/g("y")=py、type(FUNCTION)²、let h = fn q(int) 与语句 fn q(string) 混合 [6,[z],8]、
  for 内 let f = fn add(int)/let g = fn add(float) 隐式转换累计 39 → 解释器与 AOT 输出逐行一致
- 编译小坑：emitFor 里 `err :=` 与已有 err 冲突 → 改 `bodyErr`
- 测试/示例：examples/aot_nested_overload_loop_demo.chpp（34 行）、TestAOTParityNestedOverloadsLoop
- docs/AOT_PARITY.md（嵌套重载行改写为完整 ✅）、docs/AOT.md（行内容+去掉不支持项里的 for/表达式位置）、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ffi 模块、本地模块文件、match 表达式分支逃逸、顶层 let 与顶层函数同名、错误堆栈帧、UI 回调宿主触发等。

---

## 2026-12-21（第二十八轮）AOT 功能对齐：export 语句

**做了什么**

- 读 parser parseExportStatement（export {names} → Names；否则 Value=parseExpression）与 evaluator evalExportStatement
  （Value 非空就 Eval(Value, env)，否则 NIL），确认 export 实际就是求值包装
- 生成器（aot.go）：
  - scanEnvDecls 增加 ExportStatement 分支：用 scanNamedFuncLits 登记导出表达式里的命名函数
  - emitStmt 增加 ExportStatement：Value 为 nil → _res=nil；Value 是命名 FunctionLiteral → 走闭包定义（typed 时 aotEnvDefOverload，
    否则 aotEnvDefine），_res=goVar；其余表达式 → _res=Eval 结果
- 探针 export_probe.chpp：顶层 export fn add 后调用 add(2,3)=5、export 5、export {add} 名单、let x、函数体 export fn inner
  与外层调用 inner(4)=8、export 7、typed 导出函数 typed(2)=3、fn returnsExport(){ export "tail" } 隐式返回 tail
  → 解释器与 AOT 输出逐行一致
- 示例/测试：examples/aot_export_demo.chpp（20 行）、TestAOTParityExports
- 清单：原“export / 本地模块文件 ❌”拆为“export 语句 ✅”和“本地模块文件 ❌”；AOT.md 新增 export 行、修正不支持清单
- CHANGELOG/LOG 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ffi 模块、本地模块文件、match 表达式分支逃逸、顶层 let 与顶层函数同名、错误堆栈帧、
任务内其它阻塞内建让出 GIL、for 体/表达式位置嵌套重载等。

---

## 2026-12-21（第二十七轮）AOT 功能对齐：match 表达式分支内 let/const

**做了什么**

- 先探针确认解释器：match 表达式分支内 let t=5 后 t+2 → 7 且 t 保留到 match 之后；const 同样；
  分支默认值、函数内分支 let、嵌套 match、循环内每轮 let 均正常
- 修改 aot.go：emitMatchExpr 移除分支 `aotMatchExprHasDecls` 的两处拒绝（其余逻辑不变）；
  分支内声明变量由 scanNamedFuncLits/scanEnvExpr 预登记到当前 env，emitStmts 用 inFunc=false 在闭包中执行
  语句并 aotEnvDefine 到 g.currentEnv()；分支表达式结果写 `_res` 后 return
- 探针 match_expr_probe.chpp 覆盖：顶层 let r= match{let t=5; t+2} 与后续 print(t)；default 分支 let z；
  fn f(x) 三分支 let/const/字符串；嵌套 match 变量 inner/q 保留；while 循环内每轮 let m/n 重新定义
  → 解释器与 AOT 输出逐行一致
- 示例/测试：examples/aot_match_expr_demo.chpp（27 行）、TestAOTParityMatchExprDecls；
  TestAOTRejectsUnsupported 去掉“match 表达式里的 let”（保留 return 拒绝）
- 仍拒绝并在清单单列：分支内 return/break/continue（解释器返回特殊对象作为值）
- docs/AOT.md、docs/AOT_PARITY.md、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ffi 模块、export 与本地模块文件、match 表达式分支逃逸、顶层 let 与顶层函数同名、错误堆栈帧、
任务内其它阻塞内建让出 GIL、for 体/表达式位置嵌套重载等。

---

## 2026-12-21（第二十六轮）AOT 功能对齐：ui 模块

**做了什么**

- 读 interpreter/builtin_ui.go：UIElement 字段、uiState（Root/Elements/Seq/Callbacks）、registerElement/registerCallback 的 Seq 递增、
  各构造函数的参数与 Attrs、writeElement 渲染器（CSS/JS 内联模板）、escHTML、update/set/id 方法（evaluator.go UIElement 分支）
- 运行时新增：
  - aotUiElement/aotUiState/uiState、resetUI、registerElement、registerCallback
  - 从 interpreter/builtin_ui.go 整段提取 GetUIHTML/generateHTML/writeElement/escHTML 并替换类型为 aotUiElement（渲染逐字节一致）
  - aotUiModule：reset/title/text/button/input/checkbox/slider/select/list/progress/image/row/card/show/html（镜像参数 Inspect、Attrs、
    callback 先注册再 registerElement 的 Seq 顺序、row/card 返回 nil 且不分配 ElemID）
  - aotTypeName/aotInspect 支持 aotUiElement；aotMethod 支持 update/set/id 与错误文案
- 生成器：aotImportSupported/aotBuiltinModule 加入 ui；TestAOTRejectsUnsupported 移除 import "ui"
- 探针 ui_probe.chpp 覆盖所有元素构造、callback ID、元素 Inspect/type/ID、inp.update/inp.set/inp.id、
  ui.show()==ui.html()、完整 HTML 文本（5093 字符）、ui.reset 后为空、新元素 ID 重新从 e1 开始、
  t.update()/t.unknownMethod()/ui.title()/ui.text()/ui.button() 错误文案 → 解释器与 AOT 输出逐行一致
- 测试/示例：examples/aot_ui_demo.chpp（41 行）、TestAOTParityUIModule
- 限制：回调只登记 ID；CLI 下宿主不会触发 UI 回调（interpret 同样不触发）
- docs/AOT.md（模块行、不支持项）、docs/AOT_PARITY.md（ui 行 ✅、UI 元素方法行拆分）、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ffi 模块、export 与本地模块文件、match 表达式边界、顶层 let 与顶层函数同名、错误堆栈帧、
任务内其它阻塞内建让出 GIL、for 体/表达式位置嵌套重载等。

---

## 2026-12-21（第二十五轮）AOT 功能对齐：嵌套函数重载

**做了什么**

- 探针 nested_ov_probe.chpp 先确认解释器语义：函数/闭包/方法体内 `fn pick(int a)` + `fn pick(string s)`
  （含 C 风格 `int pick2(int a)`、if 块内定义、any 兜底、递归 store 绑定、type(pick) 为 FUNCTION）→ 期望输出
- 运行时（aot_runtime.txt）：
  - aotEnv 增加 overloads map；aotOverEntry{fn, hints}；aotEnvDefOverload（按签名登记、只在无普通绑定时写 store）；
    aotEnvOverCall（精确 > 可隐式转换（排序确定）> 全 any > 普通绑定/identifier not found）
- 生成器（aot.go）：
  - aotGen.localOver 栈 + aotLocalOver{env, names}；genFunction/genClosureBody/genMethodBody 压栈弹栈；
  - nestedOverNames/collectNestedOver：扫描直接语句里的带 TypeHint 命名函数语句（递归进 if/while/try/txn/match，不进 for 体与函数体）
  - emitCall 在当前函数 env 命中局部重载名时生成 aotEnvOverCall(env, "name", args...)
  - emitStmt 嵌套命名函数语句：typed → aotEnvDefOverload(env, name, sig, closure, []string{hints}, &goVar)
- 探针覆盖 outer(pick int/string)、outer2(C 风格)、outer3(if flag 分支内调用 int/float)、outer4(any 兜底)、innerRec(递归阶乘)、
  cl(闭包体重载)、Box.run(方法体重载)、shadow(let v = r(7)) → 解释器与 AOT 输出逐行一致
- 测试/示例：examples/aot_nested_overload_demo.chpp（55 行）、TestAOTParityNestedOverloads
- 明确限制：for 循环体与表达式位置的嵌套重载未覆盖（按普通绑定）
- 清单：顶层重载行去掉“嵌套函数体内重载 ❌”注记；新增“嵌套函数重载 ✅”行；AOT.md 更新；CHANGELOG/LOG

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、match 表达式边界、顶层 let 与顶层函数同名、错误堆栈帧、
任务内其它阻塞内建让出 GIL、for 体/表达式位置嵌套重载等。

---

## 2026-12-21（第二十四轮）AOT 功能对齐：close() 取消 + start() GIL 协作式让出

**做了什么**

- 先读解释器 close/并发实现（evalCloseCall、cancelRegistry、while/for 的 Canceled 检查与 GIL yield、cancelSignal、
  CopyOutputTo/CopyCancelCheckTo、sleep 释放 GIL），然后：
- 运行时（aot_runtime.txt）：
  - aotEnv 增加 out/cancel 字段，aotNewEnv 从当前任务上下文（aotCurOut/aotCurCancel）复制；
  - 全局 aotGIL + aotGILHeld；aotLoopCanceled(env)、aotLoopYield(env)（释放/重获 GIL 后恢复上下文）；
  - aotStartRunTask：每任务 Goroutine 抢 GIL、设上下文、跑任务/else 并收集缓冲与耗时；wg.Wait 后主线程清理上下文并按序刷缓冲；
  - aotStartRunInline：已持 GIL（任务内嵌套 start）时顺序执行防死锁；
  - aotCancelReg 注册表 + aotCancelRegister/Unregister + aotClose + aotCloseBadArgs；aotCancelSignal 值（Type CANCEL、Inspect <canceled>）；
  - aotBSleepCtx(env, args...)：sleep 时让出 GIL，醒来恢复上下文；aotOut/aotBPrints 改用 aotCurOut；新增 sync/atomic 导入
- 生成器（aot.go）：
  - emitCall 特判 sleep → aotBSleepCtx(env, ...)、close → aotClose/ aotCloseBadArgs
  - emitWhile（有/无 else）与 emitFor：每轮开头取消检查 + 计数器每 1000 轮 aotLoopYield；循环结束后取消分支 _res = aotCanceledValue() 否则 nil
- 探针：close_probe.chpp（while 长任务 + killer sleep 0.05 后 close：结果 [partial, 1]、type INTEGER、0.15s 完成）；
  close_probe2.chpp（close 未运行 0、close(42)/close()/close(f,g) 错误、任务 else 仍执行、两个 sleep(0.15) 任务并行约 0.15s、类型 NIL）
  → 解释器与 AOT 输出逐行一致
- 途中发现：解释器 for i in range(1e9) 循环内没有 GIL 让出（evaluator evalForRange 只有取消检查），killer 无法拿锁 →
  解释器自身死锁（进程挂起 10 分钟），这是解释器限制，AOT 的 for 循环已带 yield/cancel；未纳入对比测试
- 测试/示例：examples/aot_close_demo.chpp（22 行）、TestAOTParityCloseCancel；TestAOTRejectsUnsupported close 用例 → import ffi
- 明确限制：其它阻塞内建（requests/fs/process 等）不让出 GIL（并行度小于解释器）；任务内错误对象无堆栈行
- docs/AOT.md、docs/AOT_PARITY.md、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、嵌套函数重载、match 表达式边界、顶层 let 与顶层函数同名、
错误堆栈帧、其它阻塞内建让出 GIL 等。

---

## 2026-12-21（第二十三轮）AOT 功能对齐：start() 任务 / prints(...) / startTime()

**做了什么**

- 读解释器实现（builtin_start.go runParallel/evalStartCall/evalCloseCall、evalCall 中 print/prints 缓冲分支、
  objects.Environment.Output/CopyOutput、evaluator evalStartTime），确认语义后实现 start 子集：
  - start(...) 生成 IIFE：构建 []aotStartTask（函数参数求值后校验 *aotClosure；调用表达式参数生成延迟闭包，可带每任务 else 的闭包），
    运行时 aotStartRun 执行
  - 运行时：goroutine + 全局 aotTaskMu 互斥串行；每任务独立 aotTaskOut 缓冲，结束后按索引顺序刷出；
    每任务 elseFn 在任务体后执行；recover aotThrown → *aotTaskError（aotInspect ERROR: msg，aotTypeName ERROR）；
    aotLastStartTotal / aotLastStartPerTask 供 startTime
  - prints(...) → aotBPrints（仅 aotTaskOut 非 nil 有效，否则 identifier not found: prints）；aotBPrint 与 stream print 改走 aotOut()
  - startTime / startTime(n) → aotStartTime（文案对齐）；emitCall 特殊 case
  - 生成器：emitCall 顶部提前处理未遮蔽的 start（避免预处理参数时误拒 else 调用表达式）；新增 emitBlockClosure；
    aotSpecialBuiltins/aotBuiltinHelpers 加 prints；任务函数参数用 var any 避免类型断言编译错误
- 探针 start_par_probe.chpp 覆盖 r1 三个调用任务、r2 函数值任务、r3 任务内 print/prints 缓冲顺序、
  r4 每任务 else + start else、startTime 类型/耗时/越界/参数错误、start() 空/非函数/嵌套错误、任务外 prints 报错
  → 解释器与 AOT 输出逐行一致
- 明确未做：close() 取消（仍编译期 identifier not found: close）、任务真并行（串行执行，sleep 不让锁）、
  任务内错误对象传播细节（AOT 以 ERROR 值存放、无堆栈行；已在清单标注）
- 测试/示例：examples/aot_start_demo.chpp（21 行）、TestAOTParityStartTasks；
  TestAOTRejectsUnsupported “start 并发调用” → “close 取消”
- docs/AOT.md、docs/AOT_PARITY.md（start/prints/startTime 行更新，start 标 🚧、close ❌）、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：close() 取消、process/ui/ffi 模块、export 与本地模块文件、嵌套函数重载、match 表达式边界、
顶层 let 与顶层函数同名、错误堆栈帧等。

---

## 2026-12-21（第二十二轮）AOT 功能对齐：局部作用域遮蔽用户函数名

**做了什么**

- 上轮发现的限制（局部 let 与顶层 fn 同名被 AOT 拒绝）本轮处理：解除 aot.go 中 8 处「局部变量/参数与函数同名」拒绝
  （genFunction/genClosureBody/genMethodBody 的参数与 addLocal、emitFor 的循环体局部、catch 局部）；
  保留顶层全局变量扫描的「变量名与函数名冲突」拒绝（顶层 let 覆盖顶层函数涉及声明顺序与函数提升，暂不支持）
- 核对 emitCall 顺序：lookupVar → 重载分派(仅 envStack==1) → g.funcs → 特判/内置；局部作用域 envStack>1 且 lookupVar
  命中同名局部变量，因此走 aotCall 变量，与解释器按当前作用域解析一致
- 探针 fnshadow_probe.chpp 覆盖：函数内 let a=1 / let b=fn...、参数 b 遮蔽、for a in arr、catch (b)、
  闭包内 let a、嵌套函数与顶层函数同名、参数传函数值调用 → 解释器与 AOT 输出逐行一致
- 测试/示例：examples/aot_funcname_shadow_demo.chpp（32 行）、TestAOTParityFuncNameShadow
- 清单：原 ❌ 行拆成「局部遮蔽函数名 ✅」+「顶层 let 与顶层函数同名 ❌」；AOT.md 新增遮蔽函数名行、更新不支持清单
- CHANGELOG 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、start/close 并发与 prints(...) 调用、嵌套函数重载、
match 表达式边界、顶层 let 与顶层函数同名、错误堆栈帧等。

---

## 2026-12-21（第二十一轮）AOT 功能对齐：函数隐式返回值

**做了什么**

- 先写探针 implicit_probe.chpp 对比解释器与 AOT 的隐式返回，发现两处不一致：
  - `fn e() { for i in [1,2] { i } }`：解释器 nil，AOT 返回 2
  - `fn i2() { let s = 0; while s < 2 { s = s + 1 } }`：解释器 nil，AOT 返回 2
  原因：emitWhile / emitFor 没在循环结束后清 `_res`，循环体/条件表达式的值残留在 `_res` 里成为函数隐式返回值
- 生成器修改（aot.go）：
  - emitWhile 无 else 形态：循环 `}` 后加 `_res = nil`
  - emitWhile 有 else 形态：循环结束后先 `_res = nil`，再 `if fin { else... }`（else 分支最后值仍保留）
  - emitFor：`}` 与 popScope/envStack 之后、`if fin { else }` 之前加 `_res = nil`
- 扩展探针覆盖：if true/false(无 else)、match 无命中无 default、try 抛错空 catch、transaction 结尾、for else 有/无元素、
  while+break else 跳过、while 零次 else 执行 → 解释器与 AOT 输出逐行一致
- 过程中发现另一处限制：局部 `let a = [1]` 与顶层 `fn a()` 同名时 AOT 编译期拒绝「AOT 不支持与函数同名的变量」
  （解释器允许遮蔽）；已在 AOT_PARITY 增加 ❌ 行、AOT.md 不支持清单注明，本轮不改
- 测试/示例：examples/aot_implicit_return_demo.chpp（28 行）、TestAOTParityImplicitReturns
- docs/AOT.md、docs/AOT_PARITY.md、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、start/close 并发与 prints(...) 调用、嵌套函数重载、
match 表达式边界、变量与用户函数同名、错误堆栈帧等。

---

## 2026-12-21（第二十轮）AOT 功能对齐：表达式位置的命名函数

**做了什么**

- 支持表达式位置的命名函数字面量（`let f = fn g(n) {...}` / `print(fn g(){...})` / 调用实参 / 函数内局部），
  语义对齐 evalFunctionLiteral：求值时在当前 env 定义 g 并返回闭包；递归/后续引用取当前 env 绑定
- 生成器（aot.go）：
  - 新增 scanNamedFuncLits(expr, add)：递归扫描表达式里的命名函数字面量（Call/Infix/Prefix/Index/Array/Hash/MethodCall/
    Property/Assign/If/While/For(仅 Iterable 与 Alternative)/Match），不进入 FunctionLiteral 函数体与 For.Body；
    scanEnvDecls 增加 Let/Const 初值、Return/Throw 表达式扫描；scanEnvExpr 末尾调用之（回调去重）
  - emitExpr 命名函数：func() any { g = <闭包>; aotEnvDefine(env, "g", &g); return g }()；
    闭包体对 g 的引用通过外层 Go 变量按名捕获
- 探针 named_probe.chpp 覆盖：递归乘法/阶乘、改名引用、print(fn anon(){...}) 与 anon() 调用、同名 m 变量、
  函数内局部 rec 递归、调用实参位置 exprPos 后引用、typed 命名函数参数检查与错误文案、共享外层变量
  → 解释器与 AOT 输出逐行一致
- 测试/示例：examples/aot_named_func_expr_demo.chpp（29 行）、TestAOTParityNamedFuncExpr；
  TestAOTRejectsUnsupported 移除“命名函数作表达式值”用例，改由仍拒绝的 import/start/if 当值等用例覆盖
- 顺手清理清单过时条目：while else（已支持）、stream inputs >>（第 17 轮已支持）、第 1 节模块行不再把已支持模块列为 ❌
- docs/AOT.md（新增命名函数表达式行、移除不支持项）、docs/AOT_PARITY.md、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、start/close 并发与 prints(...) 调用、嵌套函数重载、
match 表达式边界、函数隐式返回值、错误堆栈帧等。

---

## 2026-12-21（第十九轮）AOT 功能对齐：stream 的 inputs >> 变量输入

**做了什么**

- 读解释器 evalStreamExpression 的 ">>" 分支 + evalLetStatement/inferVarType + env.Define/DefineTyped/DefineConst，
  确认真实语义：
  - 需先 import stream；右侧必须是变量名；变量需已定义（env store）；变量类型约束（varTypes）非空；按类型读一行：
    int/float（TrimSpace 后解析，错误消息带原始输入）、bool（true/1/yes）、其余按原始字符串；env.Set 记录历史
  - 显式类型标注记录类型；无标注 let 按初值推断 int/float/string/bool（array/hash/big 等推断为空 → "没有类型"）；
    traveller 不推断；const 清空类型
- 运行时（aot_runtime.txt）：
  - aotEnv 增加 types map；aotEnvDefine 变可选类型参数（空/缺省清空）；aotEnvDefineConst 清空
  - 新增 aotEnvInferVarType、aotStreamInputParse、aotStreamInputRead（含 stream 检查 / 定义检查 / 类型检查 / 解析 / 赋值）
- 生成器（aot.go）：
  - 类型标注支持加 "any"（aotSupportedTypes）
  - 参数定义（genFunction/genClosureBody/genMethodBody）与 let 定义（LetStatement）把类型传给 aotEnvDefine；
    无标注非 traveller let 追加 aotEnvInferVarType
  - emitStreamExpr ">>"：右非标识符 → aotStreamBadInput；词法未声明 → aotStreamInputMissing；否则
    aotStreamInputRead(name, envOwner, isTrav, &goVar)
- 测试：TestAOTParityStreamInput（自定义 stdin：解释器 SetInput 队列、AOT 产物 Stdin 字符串；覆盖显式 5 种类型、
  推断 int/float/string/bool、array 无类型报错、解析失败 catch、非变量右操作数、未声明变量、函数内局部变量、
  w 前后空格解析；另两段脚本测未 import 报错与推断；解释器与 AOT 输出逐行一致）
- TestAOTRejectsUnsupported：“inputs 流输入”用例改为 `import "ui"`
- docs/AOT.md、docs/AOT_PARITY.md、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、start/close 并发与 prints(...) 调用、嵌套函数重载、
match 表达式边界、表达式位置命名函数、错误堆栈帧等。

---

## 2026-12-21（第十八轮）AOT 功能对齐：变量/参数遮蔽内置名

**做了什么**

- 解除 AOT 编译期对内置函数同名变量的静态拒绝（aot.go 共 9 处）：
  全局变量声明扫描、genFunction 参数/局部、genClosureBody 参数/局部、genMethodBody 参数/局部、
  emitFor 循环变量、catch 变量
- 核对生成器解析顺序：emitExpr Identifier 与 emitCall 都先 lookupVar，再查 g.funcs 与 aotBuiltinHelpers /
  求值器特判名，因此遮蔽后按变量解析即可与解释器一致（解释器 evalCall 的特判也仅在 `env.Get` 未定义时生效）
- 探针 shadow_probe.chpp 覆盖：let len = fn、let str = fn、fn g(min, max)、fn h(print)、let sort = fn、
  for len in [...]、catch (len)、局部 let str = 42、let abs = 7；再扩展 let diff/mark/map/filter/reduce/find/
  startTime/start/close/input 以及未遮蔽的 range(3)
  → 解释器与 AOT 输出逐行一致
- 示例/测试：`examples/aot_shadow_builtins_demo.chpp`（47 行）、`TestAOTParityShadowBuiltins`；
  `TestAOTRejectsUnsupported` 的“变量遮蔽内置”用例改为“start 并发调用”
- docs/AOT.md（新增数据行，移除不支持项）、docs/AOT_PARITY.md（该行 ✅）、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、start/close 并发与 prints(...) 调用、inputs >>、嵌套函数重载、
match 表达式边界、表达式位置命名函数、错误堆栈帧等。

---

## 2026-12-21（第十七轮）AOT 功能对齐：顶层函数重载

**做了什么**

- 先读解释器实现确认语义（object/environment.go 的 DefineOverload/LookupOverload + evaluator evalFunctionLiteral/evalCallExpression），并实测：
  - 带类型标注参数的命名函数进入重载表（按 TypeHint 签名，同签名后者覆盖）；普通绑定 = 最后一个无类型标注定义，否则最早的带类型标注定义
  - 顶层/if/while/try 块内调用走重载分派：精确类型 > 可隐式转换（only int→float 等 canConvertTo 规则）> 全 any 签名 > 普通绑定
  - 函数体、闭包、方法、for 循环、catch 内部 env.HasOverloads 为 false（只查当前 env）→ 走普通绑定（首参被隐式转换）
- 生成器（aot.go）：
  - aotGen 新增 overloads / overGo / overDisp 表；顶层收集阶段允许重名函数并按 above 规则构造重载表与普通绑定
  - 每个顶层定义分配独立 Go 函数名；step 3 逐个生成并 emitOverloadDispatchers() 输出 `func aotDispN(args []any) any`（精确/可转换/全 any/调普通绑定包装 aotFnValN）
  - emitCall：envStack 深度为 1（顶层 env）且名字有重载时调用分派函数；其他环境走普通绑定（保持原 arity 报错逻辑）
- 运行时（aot_runtime.txt）：aotOverArgName（对齐 argTypeName）、aotOverCanConvert（对齐 canConvertTo）
- 探针 ov_probe4.chpp 覆盖：int/float 重载精确匹配、add(1,2.5) 走 float、函数/闭包/for 内重载不可见、if/while/try 块内可见、
  函数值取普通绑定、普通函数重复定义后者覆盖、any 签名兜底、带类型标注 + 后续普通定义时精确重载优先与无匹配走普通定义、
  参数个数/类型错误文案、类方法内重载不可见 —— 解释器与 AOT 输出逐行一致
- 示例/测试：`examples/aot_overload_demo.chpp`（38 行）、`TestAOTParityFunctionOverloads`；
  `TestAOTRejectsUnsupported` 的“重载函数”用例改为“inputs 流输入”用例
- docs/AOT.md、docs/AOT_PARITY.md、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、start/close 并发与 prints(...) 调用、inputs >>、嵌套函数重载、
match 表达式边界、变量遮蔽内置名、表达式位置命名函数、错误堆栈帧等。

---

## 2026-12-20（第十六轮）AOT 功能对齐：类运算符重载

**做了什么**

- 运行时（aot_runtime.txt）：
  - 在 aotAdd / aotSub / aotMul / aotDiv / aotMod / aotLt / aotLe / aotGt / aotGe 的 type mismatch 报错之前插入
    `if r, ok := aotOperatorOverload("op", a, b); ok { return r }`（10 处替换）
  - 新增 `aotOperatorOverload(op, left, right) (any, bool)`：左操作数为 *aotInstance 且 `aotFindMethod(inst.class, "operator"+op)`
    找到方法时，直接 `fn.fn(inst, defClass, right)`（this=左操作数、super=定义类、首参=右操作数；不检查参数个数/类型、
    不做参数隐式转换，继承链查找）；否则返回 false 走原报错
- 实测发现解释器对实例方法（含运算符方法）的返回类型标注不强制执行（`class C { int n() { return "y" } }` → 打印 y；
  `int operator+(){ return "oops" }` → 得 "oops"），所以 AOT 运算符重载也**不检查**返回类型（草稿里先加了检查，已按实测移除）
- 语义对照：`==`/`!=`/`&&`/`||` 在解释器里先走原生分支，不触发重载；`fn operator**(k)` 解析器无法解析
- 探针 op_probe2.chpp 覆盖：Vec 的 + - * / % < <= > >=、子类 SubVec 覆盖 operator+ 与继承 operator< / operator-、
  无 operator 方法时的 `type mismatch: INSTANCE + INTEGER`（被 catch 打印）、Money 数值返回 + void operator*、
  Bad 返回类型不强制、`a==b`/`a!=b`/`a==a` 原生相等 → 解释器与 AOT 输出逐行一致
- 示例/测试：`examples/aot_operator_overload_demo.chpp`（57 行）、`TestAOTParityOperatorOverload`
- docs/AOT.md（新增数据行）、docs/AOT_PARITY.md（运算符重载行 ✅）、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境：go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、start/close 并发与 prints(...) 调用、inputs >>、函数重载、
match 表达式边界、变量遮蔽内置名、表达式位置命名函数、错误堆栈帧等。

---

## 2026-12-20（第十五轮）AOT 功能对齐：C 风格函数返回类型标注

**做了什么**

- 支持 C 风格带返回类型标注的函数（parser 的 `int f(...){}` → FunctionLiteral.ReturnType）：
  - aot.go 新增 `retStack []aotRetInfo`、`retCheck(val)`；genFunction/genClosureBody 入口压栈、出口弹栈
  - emitReturn 在所有非 finally 出口包装返回值；genFunction/genClosureBody 末尾 return 也走包装
  - 顶层函数收集的 ReturnType 拒绝、emitClosureExpr 的 ReturnType 拒绝移除
  - 运行时新增 `aotFuncResultCheck(typ, name, v)`：对齐 applyFunction（空/any 直接返回；void 不允许非 nil 返回值；
    其它类型 aotCoerceType + aotTypeOK，错误 `X 声明返回 T，实际返回 TYPE`）
- 探针 ret_probe.chpp 覆盖：参数隐式转换（float→int 截断）、float/string/void/any 返回、显式 return 提前返回、
  循环内 return、try/catch/finally 内 return、末尾隐式返回值、void 返回值报错、返回类型不匹配报错、隐式转换
  （如 int 返回 float 被截断）——解释器与 AOT 产物输出逐行一致
- 示例：`examples/aot_return_type_demo.chpp`；测试：`TestAOTParityReturnTypes`
- docs/AOT.md、docs/AOT_PARITY.md、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境下 go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、start/close 并发与 prints(...) 调用、inputs >>、重载、运算符重载、
match 表达式边界、变量遮蔽内置名、表达式位置命名函数、错误堆栈帧等。

---

## 2026-12-20（第十四轮）AOT 功能对齐：server 模块

**做了什么**

- 运行时（aot_runtime.txt）新增 `aotServerModule()` 及配套：
  - `aotServerRoute` 路由表（method/path/handler/wantsReq）+ `aotServerMatchPath`（`:param`）
  - `aotServerRegister`：参数/类型校验与覆盖规则（x 版本覆盖旧版，非 x 不覆盖已有 x 版）
  - `aotServerRequestContext`：method/path/query/headers(小写,首值)/params/body(1MB 上限) 请求上下文哈希
  - `aotServerWriteResponse`：对齐 writeResponse（nil→200 空；hash {status,headers,body}，字符串 text/plain、其它 JSON；
    非 hash text/plain+Inspect；无 body 只写状态码）
  - `aotServerInvoke`：handler 调用用互斥锁串行（对齐 GIL 语义），recover aotThrown → 500 `ERROR: msg`
  - `aotServerBuildMux` / `aotServerListen`：未命中 API 走静态目录（serve）、404 `not found: <path>`、打印监听行
- 生成器（aot.go）：aotImportSupported/aotBuiltinModule 加入 server；生成 Go 导入新增 sync
- 测试/示例：`examples/aot_server_demo.chpp`、`TestAOTParityServer`（路由注册、覆盖、routes 计数、错误文案，离线对比）
- 手工 e2e：写 `server_app.chpp`（9 个路由 /hello /ctx/:name /echo /json /obj /empty /plain /boom /nil），
  分别用 `chpp run` 与 AOT 产物各起一个进程（18091 端口），curl 测 10 个请求（含 404）：
  status / Content-Type / body 全部一致，唯一差异是 /boom 的 500 body 中解释器带 `    at 匿名函数() line 17`
  堆栈帧而 AOT 只有 `ERROR: kaboom\n`（已记录在 AOT_PARITY.md）
- docs/AOT.md、docs/AOT_PARITY.md、CHANGELOG.md 同步

**验证**

- 本地 workspace Go 环境（TEMP/TMP/GOCACHE/GOPATH/GOTMPDIR=workspace\.aot-tmp）下
  go build / go vet / go test ./... / wasm 构建全绿

**下轮继续**

剩余：process/ui/ffi 模块、export 与本地模块文件、start/close 并发与 prints(...) 调用、inputs >>、重载、
函数返回类型标注、match 表达式边界、变量遮蔽内置名、表达式位置命名函数、错误堆栈帧（at ... line N）等。

---

## 2026-12-20（第十三轮）AOT 功能对齐：requests 模块

**做了什么**

- 运行时 `aotRequestsModule()`（aot_runtime.txt）逐函数对齐 interpreter/builtin_requests.go：
  - get(url, headers?) / post(url, data?, headers?)（哈希→ JSON map + Content-Type: application/json、字符串原样、
    其他 Inspect）/ put/delete/head（HEAD 忽略 body）/ getJson（Accept: application/json + 解析 text）/ download（非 200 报错、
    写文件、返回字节数）/ quote（url.QueryEscape）
  - 响应哈希 status/ok/text/url/headers（键小写、多值 ", " 连接）；默认 UA Chronospp/1.0；client 30s 超时 + 默认 TLS 校验
  - 所有错误文案对齐解释器（requests.get 需要 URL / 无效的 URL / 请求失败 / 读取响应失败 / download: HTTP N 等）
  - 新增 `aotJsonParseText` 共用 JSON 解析
- 生成器：aotImportSupported / aotBuiltinModule 加入 requests；生成 Go 导入新增 bytes、crypto/tls、io、net/http、net/url
- 测试：`TestAOTParityRequests` 在进程内起 httptest 服务器（/get /json /echo /bin /404），脚本覆盖 GET+quote+默认 UA、
  POST 哈希 JSON+自定义头、POST 字符串、PUT、DELETE、HEAD、getJson、download 二进制 + os.readBinary、404 错误、
  缺参错误、无效 URL 错误，解释器与 AOT 产物输出逐行比较；解释器端本地手工探测外部 https://example.com 成功
  （本会话 AOT 产物访问外网被环境阻断：read tcp ... forcibly closed，但访问本机 httptest 正常）
- TestAOTRejectsUnsupported 的 import 用例 requests → process
- docs/AOT.md、docs/AOT_PARITY.md、CHANGELOG.md 同步

**验证**

- 本地工作区 Go 环境（TEMP/TMP/GOCACHE/GOPATH/GOTMPDIR 指向 workspace\.aot-tmp）下：
  go build -o chpp.exe . / go vet ./... / go test ./... / GOOS=js GOARCH=wasm go build 全绿

**下轮继续**

剩余大项：process / ui / server / ffi 模块、export 与本地模块文件、start/close 并发 + prints(...) 调用、
inputs >>、重载、函数返回类型标注、match 表达式边界、变量遮蔽内置名、表达式位置命名函数、运算符重载等。

---

## 2026-12-20（第十二轮）AOT 功能对齐：stream 输出运算符 / test 模块 / assert 内置

**做了什么**

- 运行时（aot_runtime.txt）：
  - `aotStreamReady` 标志 + `aotStreamModule()`（含 `__stream_loaded__`）+ `aotStreamCheck/aotStreamBadLeft/aotStreamBadForm/
    aotStreamPrint/aotStreamPrintEndl/aotStreamFlush/aotStreamSeq`，输出用 fmt.Fprint(os.Stdout, aotInspect(v))
  - `aotTestModule()`：test.run 校验参数（2 个、名称字符串、函数）后返回 nil；test.skip 返回 nil
  - `aotBAssert/aotBAssertEq/aotBAssertThrows` 对齐 builtin_testing.go 断言语义（错误文案「断言失败: …」、assertThrows 捕获 aotThrown）
  - aotBuiltinModule 增加 test / stream
- 生成器（aot.go）：
  - `emitStreamExpr`：InfixExpression `<<`/`>>` 拦截；`prints <<`/`cout <<`/链式/endl/flush；`>>` 编译期拒绝
  - aotBuiltinHelpers 增加 assert / assertEq / assertThrows（值形式自动获得 BUILTIN 闭包）；aotImportSupported 增加 test/stream
  - usage 文案更新
- 测试/示例：`examples/aot_test_stream_demo.chpp`（20 行）、`TestAOTParityTestStream`
- 文档：AOT.md（清理过时的「不支持」清单，现已只列真正缺口）/ AOT_PARITY.md / CHANGELOG 同步

**验证**

- 在 workspace 本地 Go 环境（TEMP/TMP/GOCACHE/GOPATH/GOTMPDIR 指向 workspace\.aot-tmp）下 build/vet/test 全绿
- stream_probe.chpp 解释器与 AOT 输出逐行一致；noimp / badleft / badform 三个错误场景也逐一对比一致

**下轮继续**

剩余：模块 requests/process/ui/server/ffi 与 export/本地模块文件、start/close、inputs >>、prints(...) 调用、重载、
函数返回类型标注、match 表达式边界、变量遮蔽内置名、表达式位置命名函数等。

---

## 2026-12-20（第十一轮）AOT 功能对齐：函数参数类型标注 / 泛型函数 / transaction

**做了什么**

- 函数与闭包参数类型标注：`genFunction` / `genClosureBody` 不再拒绝 TypeHint；参数绑定处生成
  `pN = aotFuncParamCheck("int", pN, "f", i, "a")`，运行时隐式转换 + 类型检查，失败 aotFail（可 catch），
  文案对齐解释器 checkFunctionArgs；顶层收集阶段移除参数类型/泛型拒绝
- 泛型函数：解释器不使用 FunctionLiteral.TypeParams，AOT 同样忽略；`emitClosureExpr`/`emitMethodClosure` 移除泛型拒绝
- 顶层函数参数个数不匹配：改为运行时 `aotCallWrongArity([]any{args...}, name, want)`（参数先求值、可被 catch、
  文案 `%s 需要 %d 个参数，收到 %d 个`）
- transaction：`emitTransactionStatement`（前置 env 值快照 + 闭包 defer recover 恢复后重抛 + try flow 承载
  return/break/continue 并用 emitPendingControl 传播）；运行时 `aotEnvMark` / `aotEnvSnapshotMark` /
  `aotEnvRestoreMark`（对齐 SnapshotMark/RestoreMark：只记当前值、跳过常量、不删新增变量）；
  scanEnvDecls/markTravellers 支持 TransactionStatement
- 过程发现：本机会话的 shell 子进程写权限被限制在工作区内（%TEMP% 与默认 GOCACHE 在工作区外导致
  chpp aot 的 MkdirTemp / 子 go build 失败），本地验证改为把 TEMP/TMP/GOCACHE/GOPATH/GOTMPDIR 指到
  workspace\.aot-tmp 下再运行即可（不影响 CI）
- 测试/示例：`examples/aot_typed_transaction_demo.chpp`、`TestAOTParityTypedTransaction`；
  rejection 用例 transaction/泛型函数 → 重载函数/变量遮蔽内置
- 文档：AOT.md / AOT_PARITY.md / CHANGELOG 同步

**验证**

- 在 workspace 本地 Go 环境下 `go build` / `go vet` / `go test ./...` 全绿
- tx_probe.chpp（函数参数类型检查与隐式转换、闭包参数类型、泛型函数、transaction 正常/throw 回滚/return 穿透/
  break 穿透/运行时错误回滚、transaction 内声明变量对外可见）解释器与 AOT 输出逐行一致

**下轮继续**

剩余：模块 requests/process/stream/test/ui/server/ffi、export/本地模块文件、start/close、prints、重载、
函数返回类型标注、match 表达式边界、变量遮蔽内置名、表达式位置命名函数等。

---

## 2026-12-20（第十轮）AOT 功能对齐：类 / 接口 / 实例 / 方法 / new / this / super / 泛型类

**做了什么**

- 运行时（aot_runtime.txt）新增类系统：aotClass / aotInterface / aotInstance / aotBoundMethod、
  aotParamMeta / aotMethodMeta、aotCoerceType / aotTypeOK / aotCoerceParams / aotCheckFunctionArgs、
  aotFindMethod / aotInvokeMethod / aotMakePubMethod、aotClassMake / aotInstantiate / aotNewExpr /
  aotSpecializeClass、aotFieldGet / aotFieldSet、aotThisGet / aotSuperFail / aotSuperLookup / aotSuperCall、
  aotArgAt；aotTypeName / aotInspect / aotCall / aotMethod / aotProperty / aotEqVal / aotObjectsEqual 支持新类型
- 生成器：aotGen 增加 thisStack / superStack；emitClassLiteral / emitInterfaceLiteral / emitNewExpression /
  emitMethodClosure / genMethodBody；super 的属性/方法调用特判；this 编译为 aotThisGet(thisVar)；
  emitAssign 支持 PropertyExpression；scanEnvExpr 收集类/接口名；移除 aotUnsupportedMethods 静态拒绝
- 关键修复：genClosureBody / genMethodBody 重置 g.flows 与 g.loopDepth（try 块内定义类/方法时，
  外层 try flow 泄漏导致方法里的 return 生成裸 return，Go 编译失败 "not enough return values"）
- 发现语义细节并对齐：
  - 方法调用（实例/绑定方法）不检查参数个数与类型（缺参 nil、多参忽略），只做隐式转换；`C.m` 与普通函数调用一样检查
  - 字段闭包调用按普通函数调用（闭包词法捕获 this），解释器里 this 绑定到 receiver，常见情况一致
  - 子类实例不会复制父类属性（instantiate 只复制 class.Properties）——探针里 Parent2.get 的 this.tag 为 nil，与解释器一致
  - 类体内方法可写 `fn m(...)` 或 `m(...)`；属性名不能叫 `fn`（词法关键字）
- 测试/示例：`examples/aot_class_demo.chpp`（208 行）、`TestAOTParityClasses`；rejection 用例 class → 泛型函数
- 文档：AOT.md / AOT_PARITY.md / CHANGELOG 同步

**验证**

- `go build -o chpp.exe .` / `go vet ./...` / `go test ./...` 全绿
- class_probe.chpp（继承、super 方法/属性、绑定与未绑定方法、接口 implements、this 闭包、
  方法参数类型提示、方法 else、泛型类 GB<int>/Pair<int,string>、泛型错误文案、函数内声明类、继承环、
  实例方法多参/缺参）解释器与 AOT 输出逐行一致

**下轮继续**

剩余：模块 requests/process/stream/test/ui/server/ffi 与 export/本地模块文件、泛型函数、普通函数类型标注、
start/close 并发、transaction、prints、match 表达式边界、变量遮蔽内置名等。

---

## 2026-12-20（第九轮）AOT 功能对齐：模块 import（json / crypto / math / fs / os）

**做了什么**

- 运行时（aot_runtime.txt）：
  - `aotModule{name, members map[string]any}`、`aotNewModule`、`aotBuiltinModule(name)`（json/crypto/math/fs/os，
    其余报 `cannot resolve import path`）；成员既可以是函数也可以是常量（math.PI 等）
  - aotTypeName → MODULE、aotInspect → `<module name>`、aotProperty 模块成员（函数成员返回 aotBuiltinFn，常量直接返回值）、
    aotMethod 模块成员调用（缺成员报 `module X has no member: Y`）
  - json：aotObjectToGo/aotGoToValue + parse/stringify/pretty/valid（对齐 builtin_json.go & helpers）
  - crypto：md5/sha1/sha256/sha512/hmacSha256/base64Encode/base64Decode/hexEncode/hexDecode/randomBytes（crypto/rand 别名 crand）
  - math：unary 13 个 + abs/pow/round/min/max/random/randInt 与 PI/E/inf；aotToFloat 对齐 toFloat（int/float/数字字符串）
  - fs：15 个函数（read/write/append/exists/isDir/size/list/mkdir/remove/rename/join/base/dir/ext/abs）
  - os：19 个函数（readFile/writeFile/appendFile/readBinary/writeBinary/exists/remove/mkdir/listDir/join/abs/basename/dirname/
    getenv/setenv/cwd/chdir/run/exec），run 返回 {code,out,err}，exec 走 cmd /c 或 sh -c
- 生成器（aot.go）：
  - emitStmt 新增 ImportStatement：只接受内置模块集合，绑定名 = alias 或 basename 去扩展名；生成 `goVar = aotBuiltinModule("mod")`
    + `aotEnvDefine(currentEnv, bindName, &goVar)`；其余模块报 compile error
  - scanEnvDecls 新增 ImportStatement 分支收集绑定名；aotImportBindName/aotImportSupported 辅助
  - 生成程序 import 列表增加 crypto/*、encoding/*、path/filepath、os/exec
  - usage 文案更新
- 测试/示例：`examples/aot_modules/demo.chpp`（单独目录，避免 examples/math.chpp 本地模块遮蔽内置 math）、
  `TestAOTParityModules`；`TestAOTRejectsUnsupported` 的 import 用例改为 requests
  - 注意：最初放 examples/aot_modules_demo.chpp 时解释器把 "math" 解析成 examples/math.chpp（本地文件优先），
    导致与 AOT（内置 math）行为不同 → 移到独立子目录解决
- 文档：docs/AOT.md、docs/AOT_PARITY.md、CHANGELOG 同步

**验证**

- `go build -o chpp.exe .` / `go vet ./...` / `go test ./...` 全绿
- modules_probe.chpp（json/crypto/math 别名/fs/os 读写目录/run/exec 等）解释器与 AOT 输出逐行一致

**仍未完成（用户「把其他都做了」范围内）**

- 类 / 接口 / 实例 / new / this / super / 泛型 / 重载
- 模块 requests / process / stream / test / ui / server / ffi 与 export / 本地模块文件
- start/close 并发、transaction、prints、match 表达式内逃逸控制流/let 等边界

---

## 2026-12-20（第八轮）AOT 功能对齐：时间旅行 + const 只读

**做了什么**

- 运行时（aot_runtime.txt）：
  - `aotEnv{vars,hist,consts}` + `aotNewEnv/aotEnvDefine/aotEnvDefineConst/aotEnvAssign/aotEnvRollback`
    （历史上限 100，错误文案对齐 Environment.Set / evalMethodCallExpression 的 rollback）
  - traveller：`aotTrav` 按变量地址登记在 `aotTravMap`；`aotTravInit/aotTravSet/aotTravRollback/aotTravHistoryArr/
    aotTravAt/aotTravChangesArr/aotTravStep/aotTravReset/aotTravProperty`；`aotProperty`（字典属性代理）
  - mark：`aotMark`（MARK，`<mark name>`）与 `aotMakeMark/aotMakeMarkRestore/aotMakeMarkDiff`
  - 快照：`aotSnap` + `aotCaptureSnap/aotRestoreSnap`（对齐解释器：数组只记长度、恢复仅截断；字典全量恢复）、
    `aotWithSnapshot`（defer 恢复，回调抛错也恢复）、`aotTimeline`/`aotTimelineCtor` 与 `aotMethod` 的 timeline 分支
  - aotTypeName/aotInspect 支持 MARK / TIMELINE
- 生成器（aot.go）：
  - aotGen 新增 `envs`（变量→所属 env）、`travs`（是否 traveller）、`envStack`、`mainEnv`；
    pushScope/popScope 同步维护；`setVar/envOwner/currentEnv/isTrav/markTravellers` 辅助
  - 顶层 `aotMainEnv` 包级变量；genFunction/genClosureBody 创建 `__env` 并把参数 `aotEnvDefine`；
    emitFor 每轮创建 loopEnv 并登记循环变量与循环体局部变量；catch 创建 catchEnv 并登记 catch 变量/局部变量
  - LetStatement：支持 traveller（`aotTravInit`），所有 let 声明 `aotEnvDefine`；ConstStatement `aotEnvDefineConst`；
    嵌套函数声明 `aotEnvDefine`；顶层函数在 main 里执行位置 `aotEnvDefine(&aotFnValN)`（aotFnValN 改为 any）
  - emitAssign：普通变量走 `aotEnvAssign`（所有者 env），traveller 走 `aotTravSet`；复合赋值同理
  - MethodCallExpression：traveller 的方法与普通变量的 `rollback()` 编译期特判；其余走 aotMethod；
    PropertyExpression：traveller 属性 / aotProperty
  - emitCall 特判 `mark/restore/diff/withSnapshot/Timeline`（传当前 env）；aotUnsupportedMethods 只剩 UI/FFI 方法
  - usage 文案更新
- 测试/示例：`examples/aot_time_travel_demo.chpp`、`TestAOTParityTimeTravel`；
  `TestAOTRejectsUnsupported` 的 traveller 用例改为 transaction
- 文档：docs/AOT.md、docs/AOT_PARITY.md、CHANGELOG 同步

**验证**

- `go build -o chpp.exe .` / `go vet ./...` / `go test ./...` 全绿
- timetravel_probe.chpp（含 rollback、traveller 方法/属性/字典代理、mark/restore/diff、const、withSnapshot、
  抛错回调恢复、Timeline commit/undo）解释器与 AOT 输出逐行一致
- 发现并复刻解释器快照语义：数组只保存长度、恢复时截断（最初实现成全量恢复导致差异）

**下轮建议**

继续用户要求的「把其他都做了」：模块 import、类/接口、start/close 并发、transaction、prints 等。

---

## 2026-12-20（第七轮）AOT 功能对齐：闭包 / 匿名函数 / 嵌套函数 / 函数值 / 高阶方法 / 函数 else

**做了什么**

- 运行时（aot_runtime.txt）：
  - `aotClosure{name, sig, fn}`、`aotBuiltinFn`、`aotNewClosure`、`aotArity`、`aotCall`
    （错误文案对齐 `checkFunctionArgs` / `applyFunction`）；`aotTypeName`/`aotInspect`/`aotEqVal`/`aotObjectsEqual` 支持
  - `aotHOF` 实现数组 map/filter/forEach/reduce/find（对齐 evalArrayHigherOrderMethod），
    `aotHOFGlobal` 实现全局形态 map(arr, fn) 等（对齐 evalGlobalArrayHOF），`aotBMap/Filter/ForEach/Reduce/Find` 包装
  - `aotBSort` 支持 `sort(arr, cmp)` 比较器（回调返回数字校验，错误文案对齐 evalSortCall）
  - `aotBuiltinValues` + `aotBuiltinValue(name)`：内置函数当值（type=BUILTIN，Inspect=builtin function）
- 生成器（aot.go）：
  - `emitClosureExpr` / `genClosureBody`：`capture` 输出缓冲生成 `aotNewClosure(...)`；匿名函数、嵌套命名函数、
    参数绑定与 arity 检查、闭包局部变量扫描、`_res` 局部阴影；函数体隐式返回；函数 else 用 defer
  - `emitFuncAlternative`：`fn ... {} else {...}` 生成 defer，flow=finally（else 内 return 只中止自身）
  - genFunction 同样接入函数 else（扫描 else 声明、defer 生成）
  - 顶层函数生成 `aotFnValN` 包级闭包值（含 arity 检查与参数转发）；`scanEnvDecls` 把嵌套命名函数作为声明收集
    （`topStmts` 跳过顶层函数）；`emitStmt` 处理嵌套命名函数声明
  - Identifiers：函数名 / 内置名可当值；`emitCall` 支持变量函数值与任意表达式被调用
  - `aotBuiltinHelpers` 增加全局 map/filter/forEach/reduce/find；`aotSpecialBuiltins` 标记求值器特判名字不可当值
  - `aotUnsupportedMethods` 移除 map/filter/forEach/reduce/find；usage 文案更新
- 测试/示例：新增 `examples/aot_closures_demo.chpp` 与 `TestAOTParityClosures`；
  `TestAOTRejectsUnsupported` 的「嵌套函数」「高阶方法」改为「命名函数作表达式值」「class」
- 文档：docs/AOT.md、docs/AOT_PARITY.md（闭包/函数值/高阶方法/函数 else 全部 ✅；优先顺序更新）、CHANGELOG 同步

**验证**

- `go build -o chpp.exe .` / `go vet ./...` / `go test ./...` 全绿
- 探针 closure_probe.chpp（闭包计数、每轮循环变量捕获、递归、函数值、内置值、高阶方法、函数 else、闭包作返回值）
  解释器与 AOT 输出逐行一致

**下轮建议**

用户本轮要求做 1、3、4：1（闭包）已完成；剩余 3（模块 import）与 4（时间旅行）继续。

---

## 2026-12-19（第六轮）AOT 功能对齐第 3 步（用户要求「先做两个」）：大整数/大浮点 + try/throw + match

**做了什么**

- **大整数 / 大浮点**（aot_runtime.txt + aot.go）：
  - 新运行时 `aotBigInt{v *big.Int}` / `aotBigFloat{v *big.Float}`（256 位）；`aotNewBigInt` 解析字面量；
    `aotBigInfix` 镜像 `evalBigNumberInfixExpression`（整数↔整数精确运算 / BIGINT，含浮点 → BIGFLOAT，
    除零/模零报错，`**`/未知运算报 unknown operator）；`aotBigIntOperand` / `aotToBigFloat` 镜像解释器
  - `emitExpr` 支持 `BigIntLiteral` → `aotNewBigInt("...")`；`aotSupportedTypes` 增加 `big int`/`big float`；
    `aotCheckType` 加隐式转换与类型检查；`aotZeroValue` 加零值（big.NewInt(0) / new(big.Float)）
  - `aotTypeName`/`aotInspect`/`aotBBool` 支持；`aotAdd/Sub/Mul/Div/Mod/Lt/Le/Gt/Ge/Eq/Ne` 先判大数走 `aotBigInfix`；
    `aotEqVal` 增加 big 指针比较；一元 `-` 按解释器默认分支报 `unknown operator: -BIGINT`
  - 生成程序 import 增加 `math/big`
- **try/catch/finally/throw**：
  - `aotFail` 从 `os.Exit(1)` 改成 `panic(aotThrown{msg})`；新增 `aotTopRecover`，`main` 里 `defer aotTopRecover()`
    （未捕获时仍打印 `ERROR: msg` 并退出 1）
  - `aotGen` 增加 `loopDepth` 与 `flows []*aotFlow`（try / catch / finally 三种闭包上下文，带 loopBase 与 ctrl 变量名）
  - `emitReturn` / `emitLoopJump` / `emitFlowTarget` / `emitPendingControl`：闭包内 return/break/continue 转成控制信号
    （1/2/3）带出，finally 先执行再落地；finally 中的控制流只中止 finally 自身（对齐解释器 defer 忽略结果）；
    顶层 main 是 void 函数，不生成带值 return，未用分支不生成
  - `emitTryStatement`：try 体闭包 recover 错误；catch 闭包 + 独立作用域（catch 变量=错误消息字符串，catch let 归 catchEnv）；
    finally 闭包保存/恢复 `_res`；错误经 hasErr 状态在 finally 后重新 panic
  - `scanEnvDecls` 增加 TryStatement：try 体/finally 的 let 归当前 env，catch 体不进外层扫描
  - `ThrowStatement` → `panic(aotThrown{msg: aotInspect(val)})`
- **match**：
  - 新运行时 `aotObjectsEqual`（严格 objectsEqual：类型不同即 false；nil/nil true；数组/哈希/范围/BigInt/BigFloat 指针相等）；
    `aotEq`/`aotNe` 大数走 aotBigInfix，其它仍走原来的数值宽松相等
  - `emitMatchStmt`（语句形式）：内联 if/else if 链，分支里 return/break/continue 直接生效
  - `emitMatchExpr`（表达式形式）：`capture()` 临时切输出缓冲生成 `func() any { _res := nil; ...; return _res }()`；
    用 `aotHasEscapingControl` / `aotMatchExprHasDecls` 在编译期拒绝分支里逃逸的 return/break/continue 与 let/const
  - `scanEnvExpr` 增加 MatchExpression：case/default 的 let 归当前 env（对齐解释器 Eval(body, env)）
  - 数组 `indexOf`/`contains`、`unique` 改用 `aotObjectsEqual`（修正 int vs float 误判）
- 测试/示例：
  - 新增 `examples/aot_big_demo.chpp`、`examples/aot_try_match_demo.chpp`
  - 新增 `TestAOTParityBigNumbers`、`TestAOTParityTryThrowMatch` 与复用辅助 `aotCompareScript`
  - `TestAOTRejectsUnsupported` 的「不支持的类型标注」改为 `let money x = 1`，新增两个 match 表达式拒绝用例；
    `TestAOTCommandUnsupported` 同步更改
  - 手动探针 extra_probe.chpp（catch 里嵌套 try、finally 覆盖错误、break/continue 穿 try、match 严格相等、
    big 除法错误被 catch 等）解释器与 AOT 输出逐行一致
- 文档：docs/AOT.md（支持表/语义说明/不支持列表）、docs/AOT_PARITY.md（大数/异常/match/objectsEqual 状态、
  优先级改为闭包→类→模块→时间旅行→并发）、CHANGELOG 顶部新增条目

**验证**

- `go build -o chpp.exe .` / `go vet ./...` / `go test ./...` 全绿（chronospp 12.37s）
- big_probe / ct_probe / extra_probe：解释器与 AOT 输出完全一致
- 生成代码检查：顶层 try 不再产生 void 函数里的 return/break 编译错误

**下轮建议**

按 AOT_PARITY 第 6 节：闭包/匿名函数/嵌套函数（重构变量表示）→ 类/接口 → 模块 import → 时间旅行 → 并发。

---

## 2026-12-19（第五轮）AOT 功能对齐第 2 步：全部全局内置函数 + 切片 + while/for ... else

**做了什么**

- aot.go：`aotBuiltinHelpers` 补齐全部全局内置：pop shift unshift unique flatten zip enumerate
  sum product random sleep now elapsed input inputInt inputFloat sort；生成程序 import 增加
  bufio / math/rand / sort / time；`aotUsage` 支持表更新
- aot_runtime.txt：
  - `aotBPop/aotBShift/aotBUnshift/aotBUnique/aotBFlatten/aotBZip/aotBEnumerate/aotBSum/aotBProduct`
    逐条对齐 interpreter/builtins.go（空数组返回 nil、sum/product 按是否含 float 返回 int/float、
    unique 用 aotEqVal、zip 取最短长度、enumerate 支持 start）
  - `aotBRandom`（0/1/2 参数，对齐 rand.*）、`aotBSleep`、`aotBNow`、`aotBElapsed`
  - `aotBInput/aotBInputInt/aotBInputFloat`：prompt 输出到 stdout、bufio 按行读、TrimSpace/Parse
  - `aotBSort`：sort(arr) 单参数（数字升序，否则按 Inspect 字符串比较，Stable）；带比较器在运行时报错
  - `aotSlice(obj, lower, upper, hasLower, hasUpper)`：数组/字符串切片，缺省边界/负索引/越界收敛，
    对齐 evalSliceExpression；切片赋值仍由 emitAssign 编译期拒绝
- aot.go 控制流：
  - `emitWhile` 支持 `Alternative`：`__finish` 标记；自然结束设 true 后 break，break/return 跳过 else
  - `emitFor` 支持 `Alternative`：for 头改为 `for i := 0; ; i++ { if i >= n { fin = true; break } ... }`；
    `scanEnvExpr` 新增 ForExpression 分支，把 for-else 的声明纳入外层 env 扫描
  - 不支持语法列表更新：delete「while ... else」「for ... else」「切片」
- 测试：
  - 新增 `examples/aot_builtins_demo.chpp`；`TestAOTParityBuiltinsSlicesLoops`（解释器 vs AOT 输出对比）
  - 新增 `TestAOTInputBuiltins`（stdin：name? n? f? → Bob 42 3.5 INTEGER FLOAT）
  - `TestAOTRejectsUnsupported` 的「切片」改为「切片赋值」（切片读取已支持）
  - 手动验证：`examples/aot_builtins_demo.chpp` 解释器与 AOT 产物输出逐行一致
- 尝试放开「变量与内置函数同名」以对齐解释器遮蔽语义，因 AOT 是静态预扫描（在 `let sum = 5`
  之前的 `sum(...)` 调用会被误判成调用变量），放弃并恢复编译期拒绝；在 AOT_PARITY.md 记为 ❌ 限制
- 文档：docs/AOT.md、docs/AOT_PARITY.md（内置函数全部 ✅、切片/循环 else ✅、优先级更新）、
  CHANGELOG.md 顶部新增条目

**验证**

- `go build -o chpp.exe .` / `go vet ./...` / `go test ./...` 全绿（chronospp 7.68s）
- `chpp run examples/aot_builtins_demo.chpp` 与 `chpp aot` 产物输出完全一致
- input 三件套手动对比一致：`name? n? f? Bob 42 3.5 INTEGER FLOAT`

**下轮建议**

1. 大整数 / 大浮点（big int/big float 字面量、运算、类型标注）——需 math/big 运行时
2. try/catch/finally/throw、match
3. 闭包 / 匿名函数 / 嵌套函数（解锁 map/filter/forEach/reduce/find、sort 比较器、函数 else）
4. 类/接口、模块 import、时间旅行、并发

---

## 2026-12-19（第四轮）AOT 功能对齐第 1 步：字典 + 类型标注 + 内置方法 + 对齐清单

**目标**（用户新长期要求）：每天推进 `chpp aot`，直到支持目前 Chronospp 解释器的全部功能。
本轮先建立功能对齐清单，并补上字典 / 类型标注 / 内置方法这一批缺口。

**做了什么**

- 新增 `docs/AOT_PARITY.md`：按「语法/构造、内置函数、内置方法、标准库模块、CLI 特性」逐项列
  状态（✅/🚧/❌）与下一步优先顺序，`docs/AOT.md` 链接过去。后续每轮更新它。
- **字典（hash）**（aot_runtime.txt + aot.go）：
  - 运行时：`aotHash`（map[aotHashKey]aotHashPair，键算法镜像解释器 object.HashKey：
    INTEGER uint64(v)、FLOAT uint64(v)、STRING h*31+byte、BOOLEAN 0/1），
    `aotNewHash` / `aotHashPairNew`，`aotInspect` 输出 `{k: v, ...}`，type() 返回 `HASH`
  - 下标读/写走 `aotIndexGet` / `aotIndexSet` 新增 `*aotHash` 分支（读缺失返回 nil）
  - `len` / `bool` / `keys(d)` / `values(d)` 支持 hash
  - `for k in d` 迭代键：新增 `aotSeqSnapshot` 在循环开始时对数组/字符串/字典键做快照
    （对齐解释器在循环开始时收集元素；字典键顺序稳定在本次循环内）
  - 等值比较：hash 用指针相等（对齐 objectsEqual）
- **类型标注**：`let ·/make int|float|string|bool|array|dict x = ...`：
  - `aotCheckType(target, v)`：string→int/float 解析、float→int 截断、int→float，
    失败报 `type mismatch: declared X, got TYPE`（对齐 coerceToType/checkVarType）
  - 无初值声明 `make int x` → `aotZeroValue`（对齐 zeroValueOfType）
  - 不支持的标注（big int/big float/自定义类型）编译期报错
- **方法调用**：`aotMethod(obj, name, args...)` 分派
  - 字符串 12 个：length/upper/lower/trim/contains/split/replace/slice/indexOf/concat/reverse/join
  - 数组 14 个：length/push/pop/shift/unshift/insert/removeAt/indexOf/contains/slice/concat/clear/join/reverse
  - 字典 6 个：length/keys/values/has/remove/get
  - 高阶方法 map/filter/forEach/reduce/find 与 rollback/history/at/changes/step/reset/UI/FFI 方法
    仍编译期报错（`aotUnsupportedMethods`）
  - 各方法语义逐条照 interpreter/builtins.go 的 stringMethods/arrayMethods/hashMethods 实现
- **测试**：
  - 新增 `TestAOTParityDictTypesMethods`：用 examples/aot_dict_demo.chpp 同时跑解释器（runFile +
    interpreter.SetOutput 捕获）与 AOT 产物，断言 stdout 完全一致
  - `TestAOTRejectsUnsupported` 更新：移除已支持的「字典字面量」「方法调用」用例；
    新增「不支持的类型标注(`let big int x = 1`)」「高阶方法([1].map(1))」
  - `TestAOTCommandUnsupported` 改用 `let big int x = 1` 作为不支持脚本
- 新增 `examples/aot_dict_demo.chpp`（字典、类型标注、零值声明、for-in 字典、keys/values、方法）
- 文档：`docs/AOT.md` 支持表与「不支持」清单更新；`CHANGELOG.md` 顶部新增条目

**验证**

- `go build -o chpp.exe .`、`go vet ./...`、`go test ./...` 全绿（chronospp 6.07s）
- `examples/aot_dict_demo.chpp`：`chpp run` 与 `chpp aot` 产物输出逐行一致（12 行）
- 字典测试脚本：索引缺失→nil、has/get/remove/len、for-in 键、类型标注 INT/FLOAT 均与解释器一致

**下轮建议**

按 docs/AOT_PARITY.md 第 6 节顺序：大整数/大浮点 → 剩余内置函数（pop/shift/unshift/unique/flatten/
zip/enumerate/sum/product/random/sleep/now/elapsed/input）→ 切片/循环 else → try/catch/match →
闭包/匿名函数（解锁 map/filter/...）→ 类 → 模块 → 时间旅行 → 并发。

---

## 2026-12-19（第三轮）子集 AOT：`chpp aot` 把脚本转译成 Go 再编译成原生程序

**背景**

用户问「能不能做一个类似于 AOT 的东西」。文档此前写的是「完整 AOT 走不通，因为时间旅行/快照是运行时语义」。
但纯计算/循环/函数这类代码最吃解释器开销，可以做一个**受限子集的 AOT**：转译成 Go 源码 → `go build` → 原生二进制。
不支持的特性在编译期明确报错，不静默降级。

**做了什么**

- 新增 `aot.go`：`chpp aot <file.chpp> [-o out] [--emit-go out.go]`，转译器 + 命令行 + 查找 go 工具链 + 临时目录构建
- 新增 `aot_runtime.txt`（`go:embed` 进 chpp）：约 600 行 Go 运行时，语义对齐解释器
  - 值用 `any`（int64/float64/string/bool/nil/`*aotArray`/`*aotRange`）
  - 运算：`aotAdd/aotSub/aotMul/aotDiv/aotMod/aotPow/aotLt.../aotEq/aotNe/aotAnd/aotOr/aotNeg/aotNot`
  - 真值规则：`if`/`!` 只有 nil/false 为假（0 为真）；`&&`/`||` 对数字按 !=0 且两端都求值（不短路）
  - int 除法取整、div by zero 报错、`1 == 1.0`、字符串+数字拼接、字符串*int 重复、bool+bool 等
  - 内置：print/println/str/string/int/float/bool/type/len/abs/min/max/floor/ceil/round/sqrt/pow/push/range
  - 数组：字面量、负索引读、下标写、push、len；for 可遍历 range/数组/字符串
- 支持子集：let/make/const、if/else、while、for-in、break/continue、顶层命名 fn（含递归）、
  算术/比较/逻辑、数组、字符串
- 拒绝（编译期带行号）：字典、类、匿名函数/闭包/嵌套函数、重载、泛型、方法调用、属性访问、
  import/export、try/throw/match/transaction、切片、traveller/时间旅行、类型标注、函数当值
- 变量作用域：顶层变量 → 包级 Go 变量；函数局部变量提升到函数顶部（`var vX any` + `_ = vX` 防未使用）；
  for 循环体每轮声明的 let 在 Go 循环体内重新声明
- 函数体返回值：维护 `_res`，表达式语句/if/while/for/赋值都会设置；显式 `return` 直接用；
  末尾 `return _res`（对齐解释器「函数隐式返回最后一个表达式的值」的常见情况）
- 接线：`main.go` 加 `aot` 命令分派与 usage 行；`i18n.go` 加 zh/en 文案
- 测试：`aot_test.go`
  - `TestAOTRejectsUnsupported`（8 种不支持构造都报错且提示正确）
  - `TestAOTGeneratedSource`（源码含 package main / func aotFn0 / aotAdd / aotBPrint 等）
  - `TestAOTBuildAndRun`（真实 go build → 运行产物，输出与期望一致）
  - `TestAOTCommandUnsupported`（失败时不产出文件）
- 示例/基准：`examples/aot_demo.chpp`、`scripts/aot_bench.chpp`
- 文档：新增 `docs/AOT.md`；`docs/FULLSTACK.md` 第 5 节补充「子集 AOT 已做」

**验证**

- `go build -o chpp.exe .`、`go vet ./...`、`go test ./...` 全绿（chronospp 5.3s）
- `examples/aot_demo.chpp`：`chpp run` 与 AOT 产物输出逐行一致（数组、str/int 拼接、
  fibRec/fibIter/sumTo、for range/for 数组、浮点、隐式返回）
- `scripts/aot_bench.chpp` 3 轮中位数：解释器 **1.410s** → AOT **0.070s**，**约 20.3 倍**
- 错误场景：`fibonacci.chpp` 报 "line 31: 类型标注（dict）"；字典字面量报 "line 1: 字典字面量 {}"
- 产物大小约 1.9 MB，不依赖解释器

**下轮建议**

1. 支持字典（`map` 哈希键比较麻烦）、`try/throw`、类型标注（可用静态类型生成更快代码）
2. 现在值全程走 `any` + 运行时函数，离纯 Go 手写还有差距；可以加简单类型推断，
   让 `int` 变量直接用 `int64` 运算
3. 循环体 else、while else 目前被拒绝；可补
4. 隐式返回在「最后一条是 while/if」时与解释器可能有差异，可完善或强制显式 return

---

## 2026-12-19（第二轮）前后端共用标准库：让 WASM 也能用 json / crypto / fs / requests

**改了什么**

用户问「有没有加功能，让语言前后端都可以用」。查了一圈发现：WASM 构建的
模块表（`interpreter/builtin_os_js.go`）里只有 os / math / requests / process /
ffi / ui / stream / test，**`json`、`crypto`、`fs` 全都不在**——
实测浏览器里 `import "json"` 直接报 `cannot resolve import path: json`；
`requests` 在 WASM 里是一排 unavailable 的存根。

补齐：

1. **`json` / `crypto` 前后端共用**
   - 把 `objectToGo` / `jsonToObject` / `goToObject` 从 `builtin_requests.go` 抽到
     `builtin_json_helpers.go`（无 build tag）
   - 新建 `builtin_json.go`、`builtin_crypto.go`（无 build tag），
     从 `builtin_stdlib.go` 拆出；WASM 和原生共用同一份实现
   - 拆出 `builtin_fs.go`（`!js`，真实磁盘），原 `builtin_stdlib.go` 删除

2. **`fs` 浏览器版**（`builtin_fs_js.go`）
   - 内存虚拟文件系统，接口对齐原生版：read/write/append/exists/isDir/size/
     list/mkdir/remove/rename/join/base/dir/ext/abs
   - 写到 `/data/app.json` 后能 `fs.exists` / `fs.read` / `fs.list` / `fs.rename` / `fs.remove`
   - 注意：内存，刷新即清空

3. **`requests` 浏览器版**（重写 `builtin_requests_js.go`）
   - 用**同步 XMLHttpRequest**（脚本没有 async/await，fetch 拿不到同步返回值）
   - `get / getJson / post / put / delete / head / quote`，响应结构与原生版一致
     （status/ok/text/url/headers），post 传哈希自动序列化+Content-Type: application/json
   - 环境无 XMLHttpRequest 时返回明确错误

4. **浏览器端模块表**：`builtin_os_js.go` 注册 `json`、`crypto`、`fs`

5. **测试**
   - `scripts/wasm-smoke.chpp` + `scripts/wasm-smoke.js`：node 里跑 WASM 版，
     假 XHR 模拟浏览器请求，覆盖 json/crypto/fs/requests
   - `wasm_build_test.go`：go test 时验证 GOOS=js GOARCH=wasm 能编译；
     有 node 时自动跑冒烟脚本，没有就 skip
   - 文档更新：`docs/MODULES.md` 加「浏览器 / WASM 里也能用的模块」表；
     `docs/FULLSTACK.md` 加一节说明

**怎么验证**

- `go build -o chpp.exe .`、`go vet ./...`、`go test ./...` 全绿
- WASM 构建 `GOOS=js GOARCH=wasm go build` 成功（约 2s）
- node 里跑 `scripts/wasm-smoke.js` → `wasm-smoke OK`、`RESULT: PASS`
- 逐个实测过：json 往返/persist、crypto sha256/base64/hex、fs 写读列删改、
  requests get/getJson/post 状态码与 JSON body

**涉及文件**

- `interpreter/builtin_json_helpers.go`（新）
- `interpreter/builtin_json.go`（新）
- `interpreter/builtin_crypto.go`（新）
- `interpreter/builtin_fs.go`（新，原 stdlib 拆出）
- `interpreter/builtin_fs_js.go`（新，WASM 虚拟 fs）
- `interpreter/builtin_requests_js.go`（重写：同步 XHR）
- `interpreter/builtin_os_js.go`（WASM 模块表加 json/crypto/fs）
- `interpreter/builtin_requests.go`（删重复 helper）
- `interpreter/builtin_stdlib.go`（删除，内容拆分）
- `scripts/wasm-smoke.chpp`、`scripts/wasm-smoke.js`（新）
- `wasm_build_test.go`（新）
- `docs/MODULES.md`、`docs/FULLSTACK.md`

**下轮建议**

1. `requests` 浏览器端用同步 XHR 是权宜之计（deprecated）；可以加 `ui` 的
   fetch 桥（JS 注入回调）走异步，避免主线程阻塞。
2. 浏览器 `fs` 目前只在内存，刷新即丢；可接 `localStorage` 或 IndexedDB 持久化。
3. `crypto` 里 `randomBytes` 用的 `crypto/rand` 在 WASM 下依赖浏览器随机源，
   还没在真实浏览器里验证，待测。
4. `server` 在浏览器端仍不可用（合理），但可以把「前端页面」示例改成
   用同一份 .chpp 写 ui + requests，再把后端换成 server，做成真正的同语言前后端示例。

---

## 2026-12-19 修复示例与文档中的空字典误用

**改了什么**

`examples/fibonacci.chpp` 跑到 `fibMemo(10)` 时崩溃，报 `index out of bounds`：
`let memo = {}` 得到的是空数组，后面却按字典下标写入/读取。改成
`let dict memo = {}`。文件里补了一行注释说明 `{}` 是空数组。

`docs/MODULES.md` 的完整示例也有同一问题：`let result = {}` 后按字符串键赋值，
报 `array index must be integer`。改成 `let dict result = {}`，并把空路径分支
改成先建好 dict 再返回（`return dict {}` 不是合法语法，实测报 identifier not found）。

**为什么是 bug**

`{}` 无标注是空数组（ARRAY）是既定设计，不是缺陷——空字典要写 `let dict d = {}`。
但 `examples/fibonacci.chpp` 自己踩了这个坑，用户照着示例跑直接报错。
同时 `examples/` 此前没有任何自动化验证：`go test ./...` 全绿，文档全对，示例却是坏的。

**怎么验证**

- `go build -o chpp.exe .`、`go vet ./...`、`go test ./...` 全绿
- 8 个 examples 逐个用 `chpp.exe run` 实际运行，全部退出码 0
- 修复前 fibonacci 在 `fibMemo` 报 `index out of bounds`，修复后完整跑完并输出
  `Iterative: 832040` / `Memoized: 832040`
- 新增 `examples_test.go`，在 `go test ./...` 时逐个跑 examples/*.chpp；
  没有 chpp 可执行文件时自动 skip，不误报

**涉及文件**

- `examples/fibonacci.chpp`
- `docs/MODULES.md`
- `examples_test.go`（新增）

**提交**

- 本地 `03ff566`，远程 API 推送为 `cf213ee`（tree 内容一致）
- 已推送到远程 master

**下轮建议**

1. **`docs/MODULES.md` 的完整示例没被 `examples_test.go` 覆盖**——它是文档代码块，
   不是 .chpp 文件。可以考虑把文档里可运行的示例抽成 `examples/` 文件，
   或者加一个测试解析 markdown 里的 chronos 代码块并运行。
2. 数组越界报错只有 `index out of bounds`，没说是哪个数组、下标多少。
   可以加上下标值和长度，方便定位。
3. ~~preview tag 流程被阻塞~~ —— **已解决（2026-12-19 15:30）**：用户授权了
   `workflow` scope，`.github/workflows/release.yml` 的 preview 改动已
   cherry-pick 到 master（`d56c95b`）并推送。打了 `v2.5.1-preview1` tag，
   run 50460099031 的 14 个 job 全部成功，release 已标记为 prerelease，
   16 个产物齐全。验证通过，preview 发布链路可用。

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
