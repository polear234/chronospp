package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"chronospp/cbackend"
	"chronospp/interpreter"
)

func cbeCompareScript(t *testing.T, srcPath string) {
	t.Helper()
	t.Setenv("CHPP_TOOLCHAINS_DIR", t.TempDir())
	if _, err := cbackend.FindCompiler(""); err != nil {
		t.Skipf("找不到 C 编译器，跳过 C 后端端到端测试: %v", err)
	}
	var interpOut bytes.Buffer
	oldOut := interpreter.SetOutput(&interpOut)
	interpreter.ResetUI()
	err := runFile(srcPath, &interpOut)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	dir := t.TempDir()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	outPath := filepath.Join(dir, "cbe_out"+suffix)
	var stdout, stderr bytes.Buffer
	if code := cmdCBE([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdCBE failed code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	out, err := exec.Command(outPath).CombinedOutput()
	if err != nil {
		t.Fatalf("run C backend binary: %v\n%s", err, out)
	}
	if string(out) != interpOut.String() {
		t.Errorf("C backend output differs from interpreter:\n--- interp ---\n%s\n--- cbe ---\n%s", interpOut.String(), string(out))
	}
}

func cbeCompareScriptInput(t *testing.T, srcPath string, lines []string) {
	t.Helper()
	t.Setenv("CHPP_TOOLCHAINS_DIR", t.TempDir())
	if _, err := cbackend.FindCompiler(""); err != nil {
		t.Skipf("找不到 C 编译器，跳过 C 后端端到端测试: %v", err)
	}
	idx := 0
	var interpOut bytes.Buffer
	oldOut := interpreter.SetOutput(&interpOut)
	interpreter.ResetUI()
	interpreter.SetInput(func(prompt string) string {
		if prompt != "" {
			interpOut.WriteString(prompt)
		}
		if idx >= len(lines) {
			return ""
		}
		v := lines[idx]
		idx++
		return v
	})
	err := runFile(srcPath, &interpOut)
	interpreter.SetOutput(oldOut)
	interpreter.SetInput(nil)
	if err != nil {
		t.Fatalf("interpreter run failed: %v\nout=%s", err, interpOut.String())
	}
	dir := t.TempDir()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	outPath := filepath.Join(dir, "cbe_out"+suffix)
	var stdout, stderr bytes.Buffer
	if code := cmdCBE([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdCBE failed code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	cmd := exec.Command(outPath)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run C backend binary: %v\n%s", err, out)
	}
	if string(out) != interpOut.String() {
		t.Errorf("C backend output differs from interpreter:\n--- interp ---\n%s\n--- cbe ---\n%s", interpOut.String(), string(out))
	}
}

func TestCBackendBasicExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "basic.chpp"))
}

// TestCBackendIndexBoundsExample 对比下标越界反馈：数组/字符串越界读报错（含下标与长度）、
// 越界写/复合赋值/后缀自增报错、负索引合法读、字典缺失仍为 nil、切片越界收敛。
func TestCBackendIndexBoundsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "index_bounds.chpp"))
}

func TestCBackendUnicodeCaseExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "unicode_case.chpp"))
}

func TestCBackendBigNumbersExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_big_demo.chpp"))
}

func TestCBackendBigNumbersExtraExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "big_numbers_extra.chpp"))
}

func TestCBackendCollectionsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "collections.chpp"))
}

func TestCBackendSlicesExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "slices.chpp"))
}

func TestCBackendControlAssignExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "control_assign.chpp"))
}

func TestCBackendMethodsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "methods.chpp"))
}

func TestCBackendDictExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "dict.chpp"))
}

func TestCBackendClosuresExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "closures.chpp"))
}

func TestCBackendExceptionsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "exceptions.chpp"))
}

func TestCBackendClassesExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "classes.chpp"))
}

func TestCBackendInheritanceExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "inheritance.chpp"))
}

func TestCBackendInterfacesExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "interfaces.chpp"))
}

func TestCBackendTypedFunctionsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "typed_functions.chpp"))
}

func TestCBackendGenericsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "generics.chpp"))
}

func TestCBackendExportExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "export.chpp"))
}

func TestCBackendMatchExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "match.chpp"))
}

func TestCBackendMathModuleExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "math_module.chpp"))
}

func TestCBackendJsonModuleExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "json_module.chpp"))
}

func TestCBackendFsModuleExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "fs_module.chpp"))
}

func TestCBackendOsModuleExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "os_module.chpp"))
}

// TestCBackendOsRunExecExample 对比 os.run/os.exec：直接执行命令与 shell 命令、
// stdout/stderr 分离与退出码、成功/失败返回、环境变量继承、参数空格、缺参/找不到命令错误。
func TestCBackendOsRunExecExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "os_run_exec.chpp"))
}

func TestCBackendLocalForwardRefsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "local_forward_refs.chpp"))
}

func TestCBackendModuleForwardRefsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "module_forward_refs", "main.chpp"))
}

func TestCBackendCryptoModuleExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "crypto_module.chpp"))
}

func TestCBackendStreamModuleExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "stream_module.chpp"))
}

func TestCBackendTestModuleExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "test_module.chpp"))
}

func TestCBackendTransactionExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "transaction.chpp"))
}

func TestCBackendMakeDeclExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "make_decl.chpp"))
}

func TestCBackendTypedAssignExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "typed_assign.chpp"))
}

func TestCBackendBuiltinValuesExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "builtin_values.chpp"))
}

func TestCBackendGlobalHOFExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "global_hof.chpp"))
}

func TestCBackendGlobalHOFShadowing(t *testing.T) {
	src := `fn map(a, b) {
    return "user-map"
}
print(map([1, 2], str))
let sort = fn(x) {
    return "local-sort"
}
print(sort([3, 1]))
fn filter(a, b, c) {
    return c
}
print(filter(1, 2, 3))
print("done")
`
	p := filepath.Join(t.TempDir(), "hof_shadow_probe.chpp")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cbeCompareScript(t, p)
}

func TestCBackendCollectionBuiltinsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "collection_builtins.chpp"))
}

func TestCBackendMathTimeExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "math_time.chpp"))
}

func TestCBackendInputBuiltinsExample(t *testing.T) {
	cbeCompareScriptInput(t, filepath.Join("examples", "cbe", "input_builtins.chpp"), []string{
		"hello", "Bob", "7", " 42 ", " 3.5 ", "abc", "x", "5", "2.5", "tail", "9",
	})
}

func TestCBackendRangeValueExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "range_value.chpp"))
}

func TestCBackendFunctionElseExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "function_else.chpp"))
}

// TestCBackendSliceAssignExample 对比切片赋值/赋值目标下标语义：
// 下界作普通下标（上界忽略且不求值）、a[:] 无下界错误、负数/越界/非整数键/字符串/非数组/哈希键错误、
// 以及 += 旧值读取按解释器 evalAssignTarget 的文案（与 AOT 同步修复）。
func TestCBackendSliceAssignExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "slice_assign.chpp"))
}

// TestCBackendNamedFuncExprExample 对比表达式位置命名函数：递归、后续名字引用、
// 覆盖当前已绑定的标量变量（清除原类型约束）、局部遮蔽、函数内定义、调用实参、类型标注与共享外层变量。
func TestCBackendNamedFuncExprExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "named_func_expr.chpp"))
}

// TestCBackendAOTNamedFuncExprExample 用 AOT 既有命名函数表达式示例验证 CBE 三端语义一致
// （含 let m = fn m() 自绑定、print 参数中的命名函数、类型标注函数与 try/catch）。
func TestCBackendAOTNamedFuncExprExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_named_func_expr_demo.chpp"))
}

// TestCBackendOperatorOverloadExample 对比类运算符重载：operator+ - * / % < <= > >=
// 左实例兜底调用、继承链查找/覆盖、复合赋值、==/!= 原生相等、无方法与左操作数非实例错误、
// 运算符方法参数不强制转换与返回类型检查。
func TestCBackendOperatorOverloadExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "operator_overload.chpp"))
}

// TestCBackendTravellerHistoryExample 对比变量历史 rollback 与 traveller 内省 API：
// 普通变量/常量/未赋值变量回滚错误、step/history/current/value/at/changes/reset、
// changes 方法与属性的形态差异、闭包共享 cell 历史、traveller 字典代理、100 步历史上限。
func TestCBackendTravellerHistoryExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "traveller.chpp"))
}

// TestCBackendTravellerArgOrderExample 对比 traveller/rollback 特殊方法的实参求值顺序。
func TestCBackendTravellerArgOrderExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "traveller_arg_order.chpp"))
}

// TestCBackendWithSnapshotTimelineExample 对比 withSnapshot(targets, callback) 与 Timeline(target)：
// 数组仅截断长度恢复、字典全量恢复、回调抛错后恢复并重抛、回调表达式抛错不恢复、
// 参数校验错误文案、Timeline 的 type/str/身份相等、数组/字典 commit/undo 栈与错误。
func TestCBackendWithSnapshotTimelineExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "time_snapshot.chpp"))
}

// TestCBackendMarkRestoreDiffExample 对比 mark([name])/restore(mark)/diff(mark)：
// 环境变量/顶层函数快照计数、恢复、差异（含 mark 之后新增变量与函数）、
// typ/str/身份相等、多余或缺失实参求值顺序、函数/闭包局部环境、恢复不改历史。
func TestCBackendMarkRestoreDiffExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "mark_restore_diff.chpp"))
}

// TestCBackendConstAssignExample 对比 const 只读约束在赋值时抛可捕获运行时错误：
// 顶层/局部 const、复合赋值、跨函数赋值、类型不匹配优先报只读、mark 快照不含 const、
// import 覆盖已有 const 绑定（保留 const 标记、后续赋值仍报只读）。
func TestCBackendConstAssignExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "const_assign.chpp"))
}

// TestCBackendTimeTravelDemoExample 用既有 AOT 时间旅行综合示例验证 CBE 已能完整覆盖
// rollback/traveller/mark-restore-diff/withSnapshot/Timeline/const 只读组合。
func TestCBackendTimeTravelDemoExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_time_travel_demo.chpp"))
}

// TestCBackendTimeWinExample 验证 Windows 上 now()/elapsed() 的亚秒精度与 sleep 的真实挂起
// 对齐解释器/AOT（文件时间 100ns 换算 Unix 秒；Sleep 挂起整毫秒 + QPC 忙等余数）。
func TestCBackendTimeWinExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "time_win.chpp"))
}

// TestCBackendRedeclareExample 验证同一作用域重复声明（类/接口/局部命名函数/let/const）复用绑定，
// 旧闭包/实例保留原语义，重声明清空历史，const 粘性保留。
func TestCBackendRedeclareExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "redeclare.chpp"))
}

// TestCBackendStructExample 验证 C 风格 struct：字段零值、方法、调用构造、泛型 struct 与重声明。
func TestCBackendStructExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "struct.chpp"))
}

// TestCBackendExprClassExample 验证表达式位置 class/interface（env.Define 绑定并返回对象）。
func TestCBackendExprClassExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "expr_class.chpp"))
}

// TestCBackendImplicitVarsExample 对比未声明直接赋值隐式创建变量：
// 首次赋值前读取/复合赋值、类型变化、if/while 共享环境、函数局部、闭包捕获、
// for 每轮独立环境、首次赋值不记历史、mark/restore 与 transaction。
func TestCBackendImplicitVarsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "implicit_vars.chpp"))
}

// TestCBackendCompoundModExample 对比复合赋值 %=：变量/下标/字段、RHS 先求值、
// 负整数与 float 取模、除零可捕获错误。
func TestCBackendCompoundModExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "compound_mod_demo.chpp"))
}

// TestCBackendIncDecExample 对比语句级 x++ / x-- 糖：与 += 1 / -= 1 相同语义，
// 变量、数组/字典下标、实例字段、方法 this.n++、循环、float、字符串拼接场景。
func TestCBackendIncDecExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "incdec_demo.chpp"))
}

// TestCBackendIncDecExprExample 对比表达式位置 ++/--：后缀返回旧值、前缀返回新值；
// 与 TestAOTParityIncDecExpr 共用示例锁定解释器/AOT/CBE 三端一致。
func TestCBackendIncDecExprExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "incdec_expr_demo.chpp"))
}

// TestCBackendAssignmentOrderExample 对比赋值表达式与操作数求值顺序：
// 简单/复合赋值先求值 RHS 再求值目标对象与下标（各一次）；赋值表达式返回新值；
// 覆盖变量、数组下标、实例属性、嵌套/局部/隐式赋值表达式与 if 条件。
func TestCBackendAssignmentOrderExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "assignment_order_demo.chpp"))
}

// TestCBackendMatchStmtEscapeExample 对比语句位置 match 分支内的 return/break/continue：
// CBE 以语句级 if/else 链内联生成，控制流直接作用于外层函数/循环/ try 上下文。
func TestCBackendMatchStmtEscapeExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "match_stmt_escape_demo.chpp"))
}

// TestCBackendMatchExprEscapeExample 表达式位置 match 分支内 return/break/continue：
// 以 RETURN_VALUE/BREAK/CONTINUE 值对象作为 match 结果，函数隐式返回边界解一层 ReturnValue。
func TestCBackendMatchExprEscapeExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "match_expr_escape.chpp"))
}

// TestCBackendAOTImplicitVarDemo CBE 也必须通过已有的 AOT 隐式变量综合示例。
func TestCBackendAOTImplicitVarDemo(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_implicit_var_demo.chpp"))
}

// TestCBackendFunctionOverloadExample 对比顶层带参数类型标注函数重载：
// 精确 > 可隐式转换 > any > 普通绑定兜底；函数/闭包/方法内走普通绑定；重载表保留。
func TestCBackendFunctionOverloadExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_overload_demo.chpp"))
}

// TestCBackendNestedOverloadExample 对比函数/闭包/方法体内的嵌套重载：
// 每个运行时环境独立重载表、if 块共享、递归与 let 遮蔽；三端输出一致。
func TestCBackendNestedOverloadExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_nested_overload_demo.chpp"))
}

// TestCBackendNestedOverloadLoopExample 对比 for 循环体每轮独立重载表与表达式位置 typed 命名函数。
func TestCBackendNestedOverloadLoopExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_nested_overload_loop_demo.chpp"))
}

// TestCBackendTypedFunctionAssignExample 带参数类型标注的顶层函数名赋值：
// 重载表保留、普通绑定可变、顶层调用按实参类型分派并回退普通绑定（含第二次求值实参）、
// 子环境只走普通绑定；三端输出一致。
func TestCBackendTypedFunctionAssignExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "typed_function_assign.chpp"))
}

func TestCBackendPackageImportChmJSON(t *testing.T) {
	home := t.TempDir()
	pkgDir := filepath.Join(home, ".chronos", "packages", "demo_mod")
	if err := os.MkdirAll(filepath.Join(pkgDir, "main"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"demo","import":"demo_mod","version":[1,0,0],"main":["main/main.chr"],"requires":[]}`
	if err := os.WriteFile(filepath.Join(pkgDir, "chm.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "main", "main.chr"), []byte("fn hello() {\n    return \"hi\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	script := filepath.Join(t.TempDir(), "use_pkg.chpp")
	src := "import \"demo_mod\"\nprint(demo_mod.hello())\n"
	if err := os.WriteFile(script, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cbeCompareScript(t, script)
}

func TestCBackendRangeShadowing(t *testing.T) {
	src := `let range = fn(x) {
    return [7, 8]
}
for x in range(5) { print("var", x) }
print("end")
`
	p := filepath.Join(t.TempDir(), "range_shadow_probe.chpp")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cbeCompareScript(t, p)

	src2 := `fn range(a) {
    return [1, 2]
}
for x in range(3) { print("fn", x) }
print("end")
`
	p2 := filepath.Join(t.TempDir(), "range_shadow_fn_probe.chpp")
	if err := os.WriteFile(p2, []byte(src2), 0o644); err != nil {
		t.Fatal(err)
	}
	cbeCompareScript(t, p2)
}

func TestCBackendMakeDeclarationsInput(t *testing.T) {
	src := `import "stream"
make int i
make float f
make string s
make bool b
make any u
make v
inputs >> i
inputs >> f
inputs >> s
inputs >> b
inputs >> u
print(i, f, "[" + s + "]", b, type(u), u, type(v), v)
try { inputs >> v } catch (e) { print("v:", e) }
print("done")
`
	p := filepath.Join(t.TempDir(), "make_input_probe.chpp")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cbeCompareScriptInput(t, p, []string{"12", "2.5", "hi", "yes", "raw"})
}

func TestCBackendStreamInput(t *testing.T) {
	writeScript := func(src string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "stream_probe.chpp")
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	mainScript := `import "stream"
let int a = 0
let float f = 0.0
let bool b = false
let string s = ""
let any u = 0
inputs >> a
inputs >> f
inputs >> b
inputs >> s
inputs >> u
print(a, f, b, "[" + s + "]", type(u), u)
let int n2 = 0
try { inputs >> n2 } catch (e) { print("parse err:", e) }
inputs >> n2
print(n2)
try { inputs >> 5 } catch (e) { print("bad right:", e) }
let x = 1
try { inputs >> x } catch (e) { print("untyped:", e) }
print("x =", x, type(x))
let fl = 2.5
inputs >> fl
print("fl =", fl, type(fl))
let st = "init"
inputs >> st
print("st =", st)
let bl = true
inputs >> bl
print("bl =", bl)
try { inputs >> unknownVar } catch (e) { print("missing:", e) }
fn rd() {
    let int z = 0
    inputs >> z
    return z * 2
}
print(rd())
let int w = 0
inputs >> w
print("w=", w)
`
	lines := []string{" 42 ", "3.5", "yes", " hi there ", "xyz", "abc", "7", "5", "6.25", "hello", "1", "9", " 11 "}
	cbeCompareScriptInput(t, writeScript(mainScript), lines)
	cbeCompareScriptInput(t, writeScript(`let int a = 0
try { inputs >> a } catch (e) { print("noimp:", e) }
let x = 0
try { inputs >> x } catch (e) { print("noimp inferred:", e) }
`), nil)
	cbeCompareScriptInput(t, writeScript(`import "stream"
let arr = [1, 2]
try { inputs >> arr } catch (e) { print("untyped:", e) }
`), nil)
	cbeCompareScriptInput(t, writeScript(`import "stream"
let float g = 0.0
try { inputs >> g } catch (e) { print("float err:", e) }
inputs >> g
print("g =", g, type(g))
`), []string{"bad", "2.5"})
}

func TestCBackendLocalModulesExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_local_modules", "main.chpp"))
}

func TestCBackendModuleReimportExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_module_reimport", "main.chpp"))
}

func TestCBackendLocalModuleShadowsMath(t *testing.T) {
	dir := t.TempDir()
	modSrc := "let V = 7\nfn twice(x) { return x * 2 }\n"
	if err := os.WriteFile(filepath.Join(dir, "math.chpp"), []byte(modSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := "import \"math\"\nprint(math.twice(4), math.V, type(math), str(math))\ntry { math.nope() } catch (e) { print(e) }\n"
	mainPath := filepath.Join(dir, "main.chpp")
	if err := os.WriteFile(mainPath, []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	cbeCompareScript(t, mainPath)
}

func TestCBackendLocalNamedFunctionErrors(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "local_fn.chpp")
	src := `fn outer(n) {
    fn inner(x) { return x + n }
    print("str", str(inner), type(inner))
    try { inner() } catch (e) { print("err0:", e) }
    try { inner(1, 2) } catch (e) { print("err2:", e) }
    return inner(5)
}
print("outer", outer(7))
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cbeCompareScript(t, srcPath)
}

func TestCBackendEmitCOnly(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "t.chpp")
	if err := os.WriteFile(srcPath, []byte("fn f(a) { return a + 1 }\nprint(f(2))\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cPath := filepath.Join(dir, "t.c")
	var stdout, stderr bytes.Buffer
	if code := cmdCBE([]string{srcPath, "--emit-c-only", cPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdCBE emit-c-only failed code=%d stderr=%s", code, stderr.String())
	}
	data, err := os.ReadFile(cPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"rt_add", "cbfn_", "int main(void)", "chpp_libbf.h"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("generated C should contain %q", want)
		}
	}
	for _, name := range []string{"chpp_libbf.c", "chpp_libbf.h", "chpp_cutils.c", "chpp_cutils.h", "chpp_big_support.c"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("emit-c-only should write big-number support file %s: %v", name, err)
		}
	}
}

func TestCBackendRejectsUnsupported(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "bad.chpp")
	if err := os.WriteFile(srcPath, []byte("let a = 1\nimport \"nosuchmodule\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "bad_out")
	var stdout, stderr bytes.Buffer
	if code := cmdCBE([]string{srcPath, "-o", outPath}, &stdout, &stderr); code == 0 {
		t.Fatal("unsupported script should fail")
	}
	if !strings.Contains(stderr.String(), "chpp cbe") || !strings.Contains(stderr.String(), "line 2") {
		t.Errorf("stderr should mention chpp cbe and line 2, got: %s", stderr.String())
	}
	if _, err := os.Stat(outPath); err == nil {
		t.Fatal("output should not be produced on lowering failure")
	}
}

func TestCBackendRuntimeErrorExit(t *testing.T) {
	t.Setenv("CHPP_TOOLCHAINS_DIR", t.TempDir())
	if _, err := cbackend.FindCompiler(""); err != nil {
		t.Skipf("find C compiler: %v", err)
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "err.chpp")
	if err := os.WriteFile(srcPath, []byte("print(\"a\")\nprint(1 / 0)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var interpOut bytes.Buffer
	oldOut := interpreter.SetOutput(&interpOut)
	err := runFile(srcPath, &interpOut)
	interpreter.SetOutput(oldOut)
	if err == nil {
		t.Fatal("interpreter should error on division by zero")
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	outPath := filepath.Join(dir, "err"+suffix)
	var stdout, stderr bytes.Buffer
	if code := cmdCBE([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("compile failed: %s", stderr.String())
	}
	out, runErr := exec.Command(outPath).CombinedOutput()
	if runErr == nil {
		t.Fatal("C backend binary should exit non-zero")
	}
	if !strings.Contains(string(out), "ERROR: division by zero") || !strings.Contains(string(out), "line 2") {
		t.Errorf("runtime error output missing expected text: %q", string(out))
	}
}

func TestCBackendFunctionValueErrors(t *testing.T) {
	t.Setenv("CHPP_TOOLCHAINS_DIR", t.TempDir())
	if _, err := cbackend.FindCompiler(""); err != nil {
		t.Skipf("找不到 C 编译器，跳过 C 后端测试: %v", err)
	}
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"anon-arity", "let f = fn(a, b) { return a + b }\nprint(f(1))\n", "匿名函数 需要 2 个参数，收到 1 个"},
		{"named-ref-arity", "fn add(a, b) { return a + b }\nlet g = add\nprint(g(1))\n", "add 需要 2 个参数，收到 1 个"},
		{"not-a-function", "let x = 5\nprint(x())\n", "not a function: INTEGER"},
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			srcPath := filepath.Join(dir, "f.chpp")
			if err := os.WriteFile(srcPath, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			var interpOut bytes.Buffer
			oldOut := interpreter.SetOutput(&interpOut)
			err := runFile(srcPath, &interpOut)
			interpreter.SetOutput(oldOut)
			if err == nil {
				t.Fatal("interpreter should fail")
			}
			outPath := filepath.Join(dir, "f"+suffix)
			var stdout, stderr bytes.Buffer
			if code := cmdCBE([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
				t.Fatalf("compile failed: %s", stderr.String())
			}
			out, runErr := exec.Command(outPath).CombinedOutput()
			if runErr == nil {
				t.Fatal("C backend binary should exit non-zero")
			}
			if !strings.Contains(string(out), tc.want) {
				t.Errorf("C backend error %q should contain %q", string(out), tc.want)
			}
		})
	}
}

func TestCBackendUncaughtThrow(t *testing.T) {
	t.Setenv("CHPP_TOOLCHAINS_DIR", t.TempDir())
	if _, err := cbackend.FindCompiler(""); err != nil {
		t.Skipf("找不到 C 编译器，跳过 C 后端测试: %v", err)
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "throw.chpp")
	if err := os.WriteFile(srcPath, []byte("try { throw \"boom\" } finally { print(\"fin\") }\nprint(\"unreachable\")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	outPath := filepath.Join(dir, "throw"+suffix)
	var stdout, stderr bytes.Buffer
	if code := cmdCBE([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("compile failed: %s", stderr.String())
	}
	out, runErr := exec.Command(outPath).CombinedOutput()
	if runErr == nil {
		t.Fatal("C backend binary should exit non-zero")
	}
	text := string(out)
	if !strings.Contains(text, "fin") || !strings.Contains(text, "ERROR: boom") {
		t.Errorf("output should run finally then report ERROR: boom, got %q", text)
	}
	if strings.Contains(text, "unreachable") {
		t.Errorf("statements after uncaught throw must not run: %q", text)
	}
}

// TestCBackendCompilerSelection 验证编译器优先级：优先使用已安装的
// gcc/clang/cc（或 Windows 常见 MinGW 路径），找不到时 Windows 回退到内置
// TinyCC（解压到受管缓存）。测试环境没有编译器时跳过。
func TestCBackendCompilerSelection(t *testing.T) {
	t.Setenv("CHPP_TOOLCHAINS_DIR", t.TempDir())
	cc, err := cbackend.FindCompiler("")
	if err != nil {
		t.Skipf("找不到 C 编译器: %v", err)
	}
	if strings.Contains(strings.ToLower(filepath.Base(cc)), "tcc") {
		if st, err := os.Stat(cc); err != nil || st.IsDir() {
			t.Fatalf("bundled TinyCC was not extracted correctly: %s (%v)", cc, err)
		}
	}
}

// TestCBackendThisMemberHintExample 对齐解释器 thisMemberHint：类方法/闭包漏写 this. 时
// 字段/方法提示按实例实际类动态判断，非成员仍然报通用 identifier not found。
func TestCBackendThisMemberHintExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "this_hint.chpp"))
}

// TestCBackendUnknownCallEvalOrderExample 未知函数名/漏写 this 的方法调用先报 callee 错误、不求值实参；
// 非函数变量调用的参数先求值，与解释器/AOT 一致。
func TestCBackendUnknownCallEvalOrderExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_unknown_call_order_demo.chpp"))
}

// TestCBackendImplicitBuiltinShadowExample 未声明直接赋值遮蔽普通内置函数（赋值前回退内置值，
// 赋值后使用变量值；函数/闭包共享隐式 cell），与解释器/AOT 输出一致。
func TestCBackendImplicitBuiltinShadowExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "implicit_builtin_shadow.chpp"))
}

// TestCBackendImplicitSpecialShadowExample 特殊全局名 mark/restore/diff/
// withSnapshot/Timeline/prints 的隐式赋值：读取取同名变量，时间旅行 API 调用
// 仍走特殊形式（与解释器一致），含函数内读写与函数值调用。
func TestCBackendImplicitSpecialShadowExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "implicit_special_shadow.chpp"))
}

// TestCBackendImplicitSpecialGlobalsExample 隐式赋值给 start/close/startTime/inputs 与
// 全局数组高阶函数名：赋值前读取报 identifier not found，HOF 调用在绑定未定义时
// 回退到特殊形式，赋值后调用绑定本身；闭包捕获同一 cell。
func TestCBackendImplicitSpecialGlobalsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "implicit_special_globals.chpp"))
}

// TestCBackendHofLetShadowExample 顶层与函数内 let 同名遮蔽全局数组高阶函数：
// 声明执行前调用回退到 HOF，声明执行后调用绑定值。
func TestCBackendHofLetShadowExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "hof_let_shadow.chpp"))
}

// TestCBackendFunctionAssignExample 顶层函数名赋值：声明前后赋值、覆盖为闭包/非函数、
// 内部函数更新全局、递归、mark/restore、let 复用与运行时错误文案。
func TestCBackendFunctionAssignExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "function_assign.chpp"))
}

// TestCBackendPredeclCallExample 顶层函数声明前调用/引用/闭包提前调用均为运行期
// identifier not found；声明后可用、可赋值、可经绑定递归，带类型参数的顶层函数保留静态调用。
func TestCBackendPredeclCallExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "predecl_call.chpp"))
}

// TestCBackendTypedPredeclCallExample 带参数类型标注的顶层函数声明前调用/引用/
// 闭包提前调用运行期 identifier not found，声明后静态调用与函数值可用。
func TestCBackendTypedPredeclCallExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "typed_predecl_call.chpp"))
}

// TestCBackendUIModuleExample ui 模块：所有构造函数、Seq 递增、元素方法、完整 HTML 渲染与错误文案。
func TestCBackendUIModuleExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_ui_demo.chpp"))
}

// TestCBackendFFIExample ffi 模块（Windows）：load/ptr/str/deref/alloc、
// lib.call 整数 ABI、declare/symbols、Windows 浮点注册失败行为与各类错误文案。
func TestCBackendFFIExample(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("ffi 模块 CBE 端到端测试目前仅覆盖 Windows")
	}
	cbeCompareScript(t, filepath.Join("examples", "aot_ffi_cases", "main.chpp"))
}

// TestCBackendFFIModuleExample ffi 模块补充：参数转换、字符串大小解析、
// 重复声明、指针/字符串读取与错误文案。
func TestCBackendFFIModuleExample(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("ffi 模块 CBE 端到端测试目前仅覆盖 Windows")
	}
	cbeCompareScript(t, filepath.Join("examples", "cbe", "ffi_module.chpp"))
}

// TestCBackendProcessExample process 模块（Windows/Linux）：模块 Inspect/type、
// list/find 形状、参数校验与无效 PID 的 OS 错误文案。
func TestCBackendProcessExample(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("process 模块仅 Windows/Linux 有实现")
	}
	cbeCompareScript(t, filepath.Join("examples", "aot_process_cases", "main.chpp"))
}

// TestCBackendServerExample server 模块路由注册、覆盖规则、routes 计数与参数错误文案。
func TestCBackendServerExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_server_demo.chpp"))
}

// TestCBackendServerStaticExample 验证 server.serve 的静态文件语义：
// 目录 index.html、目录缺斜杠 301 重定向（保留查询串）、目录列表（排序/转义/URL 编码）、
// 常见 MIME、404 与 /index.html -> ./ 重定向，与解释器 Go http.FileServer 一致。
func TestCBackendServerStaticExample(t *testing.T) {
	t.Setenv("CHPP_TOOLCHAINS_DIR", t.TempDir())
	if _, err := cbackend.FindCompiler(""); err != nil {
		t.Skipf("find C compiler: %v", err)
	}
	dir := t.TempDir()
	site := filepath.Join(dir, "site")
	if err := os.MkdirAll(filepath.Join(site, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(site, "list", "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"index.html":      "<h1>home</h1>\n",
		"hello.txt":       "hello txt\n",
		"sub/index.html":  "<h1>sub</h1>\n",
		"sub/app.js":      "<script>1</script>\n",
		"list/a b.txt":    "a b\n",
		"list/a/index.md": "# a\n",
	}
	for rel, content := range files {
		if err := os.WriteFile(filepath.Join(site, filepath.FromSlash(rel)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	modTime := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(site, "hello.txt"), modTime, modTime); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	script := fmt.Sprintf("import \"server\"\nserver.get(\"/api\", fn() { return \"api-ok\" })\nserver.serve(%d, %q)\n", port, filepath.ToSlash(site))
	srcPath := filepath.Join(dir, "server_static.chpp")
	if err := os.WriteFile(srcPath, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	outPath := filepath.Join(dir, "server_static"+suffix)
	var stdout, stderr bytes.Buffer
	if code := cmdCBE([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdCBE failed code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	cmd := exec.Command(outPath)
	var serverOut bytes.Buffer
	cmd.Stdout = &serverOut
	cmd.Stderr = &serverOut
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}()
	client := &http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	var resp *http.Response
	for i := 0; i < 100; i++ {
		resp, err = client.Get(base + "/api")
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("server did not start: %v\n%s", err, serverOut.String())
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "api-ok" {
		t.Fatalf("api route mismatch: status=%d body=%q", resp.StatusCode, body)
	}
	cases := []struct {
		path     string
		status   int
		location string
		ctype    string
		body     string
	}{
		{"/", 200, "", "text/html; charset=utf-8", "<h1>home</h1>\n"},
		{"/hello.txt", 200, "", "text/plain; charset=utf-8", "hello txt\n"},
		{"/sub", 301, "sub/", "", ""},
		{"/sub?x=1", 301, "sub/?x=1", "", ""},
		{"/sub/", 200, "", "text/html; charset=utf-8", "<h1>sub</h1>\n"},
		{"/sub/app.js", 200, "", "text/javascript; charset=utf-8", "<script>1</script>\n"},
		{"/list/", 200, "", "text/html; charset=utf-8", "<pre>\n<a href=\"a/\">a/</a>\n<a href=\"a%20b.txt\">a b.txt</a>\n</pre>\n"},
		{"/list/a%20b.txt", 200, "", "text/plain; charset=utf-8", "a b\n"},
		{"/missing", 404, "", "text/plain; charset=utf-8", "404 page not found\n"},
		{"/index.html", 301, "./", "", ""},
	}
	for _, c := range cases {
		resp, err := client.Get(base + c.path)
		if err != nil {
			t.Errorf("%s: request failed: %v", c.path, err)
			continue
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != c.status {
			t.Errorf("%s: status=%d want %d", c.path, resp.StatusCode, c.status)
		}
		if got := resp.Header.Get("Location"); got != c.location {
			t.Errorf("%s: Location=%q want %q", c.path, got, c.location)
		}
		if c.ctype != "" {
			if got := resp.Header.Get("Content-Type"); got != c.ctype {
				t.Errorf("%s: Content-Type=%q want %q", c.path, got, c.ctype)
			}
		}
		if string(b) != c.body {
			t.Errorf("%s: body=%q want %q", c.path, b, c.body)
		}
	}
	doReq := func(method, path string, headers map[string]string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(method, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: request failed: %v", method, path, err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(b)
	}
	// HEAD、Range、If-Modified-Since 与 If-Range 对齐 Go http.FileServer。
	lastMod := modTime.Format(http.TimeFormat)
	var specialBody string
	resp, specialBody = doReq("HEAD", "/hello.txt", nil)
	if resp.StatusCode != 200 || specialBody != "" || resp.ContentLength != 10 ||
		resp.Header.Get("Accept-Ranges") != "bytes" || resp.Header.Get("Last-Modified") != lastMod {
		t.Errorf("HEAD /hello.txt: status=%d body=%q len=%d accept=%q lastmod=%q", resp.StatusCode, specialBody, resp.ContentLength,
			resp.Header.Get("Accept-Ranges"), resp.Header.Get("Last-Modified"))
	}
	rangeCases := []struct {
		name, method, path, rangeHdr, ifRange string
		status                                int
		body, contentRange                    string
		length                                int64
	}{
		{"single", "GET", "/hello.txt", "bytes=0-4", "", 206, "hello", "bytes 0-4/10", 5},
		{"suffix", "GET", "/hello.txt", "bytes=-4", "", 206, "txt\n", "bytes 6-9/10", 4},
		{"open", "GET", "/hello.txt", "bytes=6-", "", 206, "txt\n", "bytes 6-9/10", 4},
		{"head-range", "HEAD", "/hello.txt", "bytes=0-4", "", 206, "", "bytes 0-4/10", 5},
		{"overlap", "GET", "/hello.txt", "bytes=99-100", "", 416, "invalid range: failed to overlap\n", "bytes */10", 33},
		{"malformed", "GET", "/hello.txt", "bytes=x-y", "", 416, "invalid range\n", "", 14},
		{"if-range-ok", "GET", "/hello.txt", "bytes=0-4", lastMod, 206, "hello", "bytes 0-4/10", 5},
		{"if-range-old", "GET", "/hello.txt", "bytes=0-4", modTime.Add(-time.Hour).Format(http.TimeFormat), 200, "hello txt\n", "", 10},
	}
	for _, c := range rangeCases {
		headers := map[string]string{"Range": c.rangeHdr}
		if c.ifRange != "" {
			headers["If-Range"] = c.ifRange
		}
		resp, specialBody = doReq(c.method, c.path, headers)
		if resp.StatusCode != c.status || specialBody != c.body || resp.ContentLength != c.length ||
			resp.Header.Get("Content-Range") != c.contentRange {
			t.Errorf("%s: status=%d body=%q len=%d content-range=%q; want %d %q %d %q",
				c.name, resp.StatusCode, specialBody, resp.ContentLength, resp.Header.Get("Content-Range"),
				c.status, c.body, c.length, c.contentRange)
		}
	}
	resp, specialBody = doReq("GET", "/hello.txt", map[string]string{"If-Modified-Since": lastMod})
	if resp.StatusCode != 304 || specialBody != "" || resp.Header.Get("Last-Modified") != lastMod {
		t.Errorf("If-Modified-Since same: status=%d body=%q lastmod=%q", resp.StatusCode, specialBody, resp.Header.Get("Last-Modified"))
	}
	resp, specialBody = doReq("GET", "/hello.txt", map[string]string{"If-Modified-Since": modTime.Add(-time.Hour).Format(http.TimeFormat)})
	if resp.StatusCode != 200 || specialBody != "hello txt\n" {
		t.Errorf("If-Modified-Since old: status=%d body=%q", resp.StatusCode, specialBody)
	}
	// 多段 Range：Go 返回 multipart/byteranges；边界随机，只检查结构与两段内容。
	resp, specialBody = doReq("GET", "/hello.txt", map[string]string{"Range": "bytes=0-1, 3-4"})
	if resp.StatusCode != 206 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "multipart/byteranges; boundary=") ||
		!strings.Contains(specialBody, "Content-Range: bytes 0-1/10") || !strings.Contains(specialBody, "Content-Range: bytes 3-4/10") ||
		!strings.Contains(specialBody, "\r\n\r\nhe\r\n") || !strings.Contains(specialBody, "\r\n\r\nlo\r\n") {
		t.Errorf("multi-range: status=%d ctype=%q body=%q", resp.StatusCode, resp.Header.Get("Content-Type"), specialBody)
	}
}

func windowTestDataDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "chronos-webview-data-")
	if err != nil {
		t.Fatal(err)
	}
	// WebView2 的 BrowserMetrics 文件可能在宿主退出后短暂仍被占用；
	// 不把清理失败算作测试失败，避免清理竞态掩盖真实断言结果。
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// windowHostForTest 定位当前平台的 chronos-webview 宿主并设置测试环境变量。
// Windows 使用 nativeui/windows/bin/chronos-webview.exe，Linux 使用
// nativeui/linux/bin/chronos-webview（先运行 nativeui/linux/build.sh）。
func windowHostForTest(t *testing.T) {
	t.Helper()
	var host string
	switch runtime.GOOS {
	case "windows":
		host = filepath.Join("nativeui", "windows", "bin", "chronos-webview.exe")
	case "linux":
		host = filepath.Join("nativeui", "linux", "bin", "chronos-webview")
	default:
		t.Skipf("window 宿主测试仅支持 Windows 与 Linux（当前 %s）", runtime.GOOS)
	}
	abs, err := filepath.Abs(host)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Skipf("chronos-webview 宿主未构建: %v", err)
	}
	t.Setenv("CHRONOS_WEBVIEW_HOST", abs)
}

func windowURLTestScript(t *testing.T, url string) string {
	t.Helper()
	src := fmt.Sprintf(`import "window"
import "json"
let win = window.create("Chronospp URL", 640, 420)
win.loadUrl(%q)
win.onMessage(fn(msg) {
    let data = json.parse(msg)
    print("url message:", data["type"])
    if data["type"] == "http-loaded" {
        win.emit("reply", {"value": 7})
    }
    if data["type"] == "http-reply" {
        win.close()
    }
})
win.run()
print("after url")
`, url)
	path := filepath.Join(t.TempDir(), "window_url_test.chpp")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestCBackendWindowUrlExample HTTP URL 加载与页面双向桥接三端一致。
func TestCBackendWindowUrlExample(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("window 宿主测试仅支持 Windows 与 Linux")
	}
	windowHostForTest(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><body><h1>HTTP URL</h1><script>
window.chronos.send({type:'http-loaded'});
window.chronos.on('reply', function(data){ window.chronos.send({type:'http-reply', value:data.value}); });
</script></body></html>`))
	}))
	server.Listener = listener
	server.Start()
	defer server.Close()
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "3000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	srcPath := windowURLTestScript(t, server.URL+"/page.html")
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err = runFile(srcPath, &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	if want := "url message: http-loaded\nurl message: http-reply\nafter url\n"; out.String() != want {
		t.Fatalf("unexpected interpreter output: got %q want %q", out.String(), want)
	}
	cbeCompareScript(t, srcPath)
}

// TestCBackendWindowOpenExample window.open 三端示例：启动 Windows WebView2 宿主，
// 加载 about:blank，宿主自动关闭后继续输出；解释器与 CBE 输出逐字节一致。
func TestCBackendWindowOpenExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_open.chpp"))
}

// TestCBackendWindowErrorsExample window.open 参数校验与宿主启动失败文案对齐。
func TestCBackendWindowErrorsExample(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("window 宿主测试仅支持 Windows 与 Linux")
	}
	t.Setenv("CHRONOS_WEBVIEW_HOST", "no-such-chronos-webview-host")
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_errors.chpp"))
}

// TestCBackendWindowHtmlExample window.openHtml / window.openFile 加载 HTML 内容与本地文件。
func TestCBackendWindowHtmlExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_html.chpp"))
}

// TestCBackendWindowHtmlErrorsExample openFile 读取不存在文件时的错误文案对齐。
func TestCBackendWindowHtmlErrorsExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_html_errors.chpp"))
}

// TestCBackendWindowVisualExample 加载 Apple Design / App Craft Pro 风格页面，
// 验证计算样式（玻璃模糊、网格、字体、动画）、动态强调色与原生↔JS 双向桥。
func TestCBackendWindowVisualExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "3000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	t.Setenv("CHRONOS_WEBVIEW_EVAL_OUT", filepath.Join(t.TempDir(), "eval.txt"))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_visual.chpp"))
}

// TestCBackendWindowHandleExample window.create 句柄 API 的完整生命周期。
func TestCBackendWindowHandleExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_handle.chpp"))
}

// TestCBackendWindowHandleErrorsExample window.create 与句柄方法错误文案对齐。
func TestCBackendWindowHandleErrorsExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_handle_errors.chpp"))
}

// TestCBackendWindowEvalExample window.eval 在页面加载后执行 JS 并回读结果。
func TestCBackendWindowEvalExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	t.Setenv("CHRONOS_WEBVIEW_EVAL_OUT", filepath.Join(t.TempDir(), "eval.txt"))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_eval.chpp"))
}

// TestCBackendWindowPickFolderExample window.pickFolder 选中路径与三端一致性。
func TestCBackendWindowPickFolderExample(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("window 宿主测试仅支持 Windows 与 Linux")
	}
	windowHostForTest(t)
	pickDir := filepath.Join(t.TempDir(), "选择 目录")
	if err := os.MkdirAll(pickDir, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHRONOS_WEBVIEW_PICKER_TEST", pickDir)
	t.Setenv("CHRONOS_WEBVIEW_PICKER_CANCEL", "")
	srcPath := filepath.Join("examples", "cbe", "window_pick_folder.chpp")
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err := runFile(srcPath, &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	if want := "picked: STRING " + pickDir + "\n"; out.String() != want {
		t.Fatalf("unexpected interpreter output: got %q want %q", out.String(), want)
	}
	cbeCompareScript(t, srcPath)
}

// TestCBackendWindowPickFolderCancelExample window.pickFolder 取消返回 nil。
func TestCBackendWindowPickFolderCancelExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_PICKER_TEST", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_CANCEL", "1")
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_pick_folder.chpp"))
}

// TestCBackendWindowMessageExample window.onMessage 在 run() 返回后按顺序回调。
func TestCBackendWindowMessageExample(t *testing.T) {
	windowHostForTest(t)
	// Give WebKit/QEMU slow starts enough time to deliver the two page messages.
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "3000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_message.chpp"))
}

// TestCBackendWindowLiveExample window.onMessage 实时回调示例三端一致。
func TestCBackendWindowLiveExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_live.chpp"))
}

// TestCBackendWindowLiveErrorExample 实时消息回调抛错时终止宿主并传播错误。
func TestCBackendWindowLiveErrorExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "5000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_live_error.chpp"))
}

// TestCBackendWindowBridgeExample 原生 emit -> JS window.chronos.on -> JS 回复三端一致。
func TestCBackendWindowBridgeExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_bridge.chpp"))
}

// TestCBackendWindowJsPickFolderExample JS 侧 window.chronos.pickFolder() 选中路径。
func TestCBackendWindowJsPickFolderExample(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("window 宿主测试仅支持 Windows 与 Linux")
	}
	windowHostForTest(t)
	pickDir := filepath.Join(t.TempDir(), "选择 目录")
	if err := os.MkdirAll(pickDir, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	t.Setenv("CHRONOS_WEBVIEW_PICKER_TEST", pickDir)
	t.Setenv("CHRONOS_WEBVIEW_PICKER_CANCEL", "")
	srcPath := filepath.Join("examples", "cbe", "window_js_pick_folder.chpp")
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err := runFile(srcPath, &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	if want := "js picked: " + pickDir + "\nafter js pick\n"; out.String() != want {
		t.Fatalf("unexpected interpreter output: got %q want %q", out.String(), want)
	}
	cbeCompareScript(t, srcPath)
}

// TestCBackendWindowEventsExample window.onEvent 接收 load/close 事件。
func TestCBackendWindowEventsExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	srcPath := filepath.Join("examples", "cbe", "window_events.chpp")
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err := runFile(srcPath, &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	if want := "event: load\nmessage: {\"type\":\"hello\"}\nevent: close\nafter events\n"; out.String() != want {
		t.Fatalf("unexpected interpreter output: got %q want %q", out.String(), want)
	}
	cbeCompareScript(t, srcPath)
}

// TestCBackendWindowShowExample window.show 与 run 等价并保留回调。
func TestCBackendWindowShowExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	srcPath := filepath.Join("examples", "cbe", "window_show.chpp")
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err := runFile(srcPath, &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	if want := "show event: load\nshow message: {\"type\":\"shown\"}\nshow event: close\nafter show\n"; out.String() != want {
		t.Fatalf("unexpected interpreter output: got %q want %q", out.String(), want)
	}
	cbeCompareScript(t, srcPath)
}

// TestCBackendWindowControlExample 实时窗口事件与动态窗口控制三端一致。
func TestCBackendWindowControlExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "3000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	srcPath := filepath.Join("examples", "cbe", "window_control.chpp")
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err := runFile(srcPath, &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	want := "event: load\nevent: title\ntitle: Chronospp 控制 2\nevent: resize\nevent: minimize\nevent: restore\nevent: maximize\nevent: restore\nevent: hide\nevent: show\nevent: close\nafter control\n"
	if out.String() != want {
		t.Fatalf("unexpected interpreter output: got %q want %q", out.String(), want)
	}
	cbeCompareScript(t, srcPath)
}

// TestCBackendWindowEventErrorExample 实时事件回调抛错时终止宿主并传播错误。
func TestCBackendWindowEventErrorExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "5000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_event_error.chpp"))
}

// TestCBackendWindowJsPickFolderCancelExample JS 侧 window.chronos.pickFolder() 取消返回 null。
func TestCBackendWindowJsPickFolderCancelExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	t.Setenv("CHRONOS_WEBVIEW_PICKER_TEST", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_CANCEL", "1")
	srcPath := filepath.Join("examples", "cbe", "window_js_pick_folder.chpp")
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err := runFile(srcPath, &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	if want := "js picked: nil\nafter js pick\n"; out.String() != want {
		t.Fatalf("unexpected interpreter output: got %q want %q", out.String(), want)
	}
	cbeCompareScript(t, srcPath)
}

// TestCBackendWindowJsPickFileExample JS 侧 window.chronos.pickFile() 选中路径。
func TestCBackendWindowJsPickFileExample(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("window 宿主测试仅支持 Windows 与 Linux")
	}
	windowHostForTest(t)
	pickFile := filepath.Join(t.TempDir(), "选择 文件.txt")
	if err := os.WriteFile(pickFile, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_TEST", pickFile)
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_CANCEL", "")
	srcPath := filepath.Join("examples", "cbe", "window_js_pick_file.chpp")
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err := runFile(srcPath, &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	if want := "js picked file: " + pickFile + "\nafter js pick file\n"; out.String() != want {
		t.Fatalf("unexpected interpreter output: got %q want %q", out.String(), want)
	}
	cbeCompareScript(t, srcPath)
}

// TestCBackendWindowJsPickFileCancelExample JS 侧 window.chronos.pickFile() 取消返回 null。
func TestCBackendWindowJsPickFileCancelExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_TEST", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_CANCEL", "1")
	srcPath := filepath.Join("examples", "cbe", "window_js_pick_file.chpp")
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err := runFile(srcPath, &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	if want := "js picked file: nil\nafter js pick file\n"; out.String() != want {
		t.Fatalf("unexpected interpreter output: got %q want %q", out.String(), want)
	}
	cbeCompareScript(t, srcPath)
}

// TestCBackendWindowPickFileExample window.pickFile 选中文件与三端一致性。
func TestCBackendWindowPickFileExample(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("window 宿主测试仅支持 Windows 与 Linux")
	}
	windowHostForTest(t)
	pickFile := filepath.Join(t.TempDir(), "选择 文件.txt")
	if err := os.WriteFile(pickFile, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_TEST", pickFile)
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_CANCEL", "")
	srcPath := filepath.Join("examples", "cbe", "window_pick_file.chpp")
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err := runFile(srcPath, &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	if want := "picked: STRING " + pickFile + "\n"; out.String() != want {
		t.Fatalf("unexpected interpreter output: got %q want %q", out.String(), want)
	}
	cbeCompareScript(t, srcPath)
}

// TestCBackendWindowPickFileCancelExample window.pickFile 取消返回 nil。
func TestCBackendWindowPickFileCancelExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_TEST", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_CANCEL", "1")
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_pick_file.chpp"))
}

// TestCBackendStartTasksExample start() 任务、任务输出缓冲、每任务 else、
// start(...) else、prints 与 startTime()。
func TestCBackendStartTasksExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_start_demo.chpp"))
}

// TestCBackendCloseCancelExample close(fn) 取消运行中任务、sleep 让出 GIL。
func TestCBackendCloseCancelExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_close_demo.chpp"))
}

// TestCBackendTaskErrorValuesExample start() 任务错误对象的值传播语义：
// 下标取出/let/type/print/str/len/传参时传播、str(数组) 显示完整 Error.Inspect、
// 迭代变量用于 print 时传播、未使用不传播；错误消息、行号与调用栈逐字节对齐解释器。
func TestCBackendTaskErrorValuesExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "aot_task_error_demo.chpp"))
}

// TestCBackendTaskErrorUncaught 任务错误在函数里被取出使用后未捕获传播：
// 输出保留任务出错行号与调用栈（含调用 start 的外层函数），退出码对齐解释器。
func TestCBackendTaskErrorUncaught(t *testing.T) {
	t.Setenv("CHPP_TOOLCHAINS_DIR", t.TempDir())
	if _, err := cbackend.FindCompiler(""); err != nil {
		t.Skipf("find C compiler: %v", err)
	}
	src := "fn failTask() { return [1] - [10] }\nfn outer() {\n    let r = start(failTask())\n    print(\"got len\", len(r))\n    let x = r[0]\n    return x\n}\nprint(outer())\n"
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "task_err_uncaught.chpp")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var interpOut bytes.Buffer
	oldOut := interpreter.SetOutput(&interpOut)
	err := runFile(srcPath, &interpOut)
	interpreter.SetOutput(oldOut)
	if err == nil {
		t.Fatal("interpreter expected runtime error, got success")
	}
	want := interpOut.String() + "error: runtime error\n"
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	outPath := filepath.Join(dir, "task_err_uncaught"+suffix)
	var stdout, stderr bytes.Buffer
	if code := cmdCBE([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdCBE failed code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	out, runErr := exec.Command(outPath).CombinedOutput()
	if runErr == nil {
		t.Fatalf("C backend binary expected non-zero exit, got success\n%s", out)
	}
	if string(out) != want {
		t.Errorf("uncaught task error output differs\n--- interp ---\n%s\n--- cbe ---\n%s", want, string(out))
	}
}

// TestCBackendInterfaceInheritanceExample 接口继承：父接口方法合并、多级继承、
// 缺失父接口/非接口父级错误、表达式位置父接口、重声明与函数内局部继承。
func TestCBackendInterfaceInheritanceExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "interface_inheritance.chpp"))
}

// TestCBackendInterfaceMultiParentExample 多父接口继承：父接口顺序求值、
// 方法合并顺序、implements 校验、表达式位置父接口、函数内局部继承与重声明。
func TestCBackendInterfaceMultiParentExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "interface_multi_parent.chpp"))
}

// TestCBackendSuperPropertyAssignExample 验证 super 属性赋值更新直接父类默认属性、
// 不影响实例自身字段，并覆盖复合赋值、赋值表达式与错误路径。
func TestCBackendSuperPropertyAssignExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "super_property_assign.chpp"))
}

func TestCBackendPointerExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "pointer.chpp"))
}

// TestCBackendFunctionElseErrorsExample 函数 else 的返回值/throw/运行时错误被忽略，
// 函数体错误保留且 else 仍运行（含闭包、方法、init、类型标注函数）。
func TestCBackendFunctionElseErrorsExample(t *testing.T) {
	cbeCompareScript(t, filepath.Join("examples", "cbe", "function_else_errors.chpp"))
}

// cryptoFileTestScript 生成一个临时文件与三端对比脚本：sha256File 哈希与参数错误文案。
func cryptoFileTestScript(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "sha-data.bin")
	if err := os.WriteFile(data, bytes.Repeat([]byte("0123456789abcdef"), 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `import "crypto"
print(crypto.sha256File("` + filepath.ToSlash(data) + `"))
try { crypto.sha256File() } catch (e) { print("e0:", e) }
try { crypto.sha256File(123) } catch (e) { print("e1:", e) }
`
	p := filepath.Join(dir, "sha_file.chpp")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCBackendCryptoSha256File(t *testing.T) {
	cbeCompareScript(t, cryptoFileTestScript(t))
}
