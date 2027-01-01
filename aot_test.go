package main

import (
	"bytes"
	"encoding/json"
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

	"chronospp/interpreter"
	"chronospp/lexer"
	"chronospp/parser"
)

func aotParse(t *testing.T, src string) *parser.Parser {
	t.Helper()
	p := parser.New(lexer.New(src))
	p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	return p
}

// AOT 子集之外的构造必须给出带行号的明确错误，而不是生成坏代码。
func TestAOTRejectsUnsupported(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"import 未知模块", `import "chronospp_no_such_module_xyz"`, "不支持"},
		{"if 当值", `let x = if true { 1 } else { 2 }`, "if"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			p := parser.New(lexer.New(tt.src))
			prog := p.ParseProgram()
			if len(p.Errors()) > 0 {
				t.Fatalf("parse: %v", p.Errors())
			}
			_, err := aotCompile(prog)
			if err == nil {
				t.Fatalf("应该拒绝，但编译通过了")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("错误信息应包含 %q，实际: %v", tt.want, err)
			}
		})
	}
}

// 生成的 Go 源码结构检查（不需要 go 工具链）
func TestAOTGeneratedSource(t *testing.T) {
	src := `fn add(a, b) { return a + b }
let x = add(1, 2)
print(x)`
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	goSrc, err := aotCompile(prog)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for _, want := range []string{"package main", "func aotFn0(", "func main()", "aotAdd(", "aotBPrint("} {
		if !strings.Contains(goSrc, want) {
			t.Errorf("生成的源码应包含 %q", want)
		}
	}
}

// 端到端：真实编译成原生二进制并运行，输出应与解释器一致。
func TestAOTBuildAndRun(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	dir := t.TempDir()
	src := `fn fib(n) {
    if n <= 1 { return n }
    return fib(n - 1) + fib(n - 2)
}
let arr = [1, 2, 3]
push(arr, 4)
print("fib:", fib(10))
print("arr:", arr, len(arr))
let s = 0
for i in range(1, 6) { s = s + i }
print("sum:", s)
`
	srcPath := filepath.Join(dir, "t.chpp")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "t.exe")
	var stdout, stderr bytes.Buffer
	code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("cmdAOT 失败 code=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	cmd := exec.Command(outPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("运行 AOT 产物失败: %v\n%s", err, out)
	}
	want := "fib: 55\narr: [1, 2, 3, 4] 4\nsum: 15\n"
	if string(out) != want {
		t.Errorf("输出不一致:\n got: %q\nwant: %q", string(out), want)
	}
}

// 不支持子集时应报错且不产出文件。
func TestAOTCommandUnsupported(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "bad.chpp")
	if err := os.WriteFile(srcPath, []byte("let x = if true { 1 } else { 2 }\nprint(x)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "bad.exe")
	var stdout, stderr bytes.Buffer
	code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("不支持的脚本应该失败")
	}
	if !strings.Contains(stderr.String(), "AOT compilation failed") {
		t.Errorf("stderr 应包含 AOT compilation failed，实际: %s", stderr.String())
	}
	if _, err := os.Stat(outPath); err == nil {
		t.Errorf("失败时不应产出可执行文件")
	}
}

// TestAOTParityDictTypesMethods 用同一份示例脚本对比解释器与 AOT 产物的输出。
// 覆盖：字典字面量/类型标注/for-in 字典键/keys/values/哈希方法/字符串方法/数组方法/零值声明。
func TestAOTParityDictTypesMethods(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	srcPath := filepath.Join("examples", "aot_dict_demo.chpp")
	var interpOut bytes.Buffer
	oldOut := interpreter.SetOutput(&interpOut)
	err := runFile(srcPath, &interpOut)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	dir := t.TempDir()
	outPath := filepath.Join(dir, "aot_dict_demo.exe")
	var stdout, stderr bytes.Buffer
	if code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdAOT failed code=%d stderr=%s", code, stderr.String())
	}
	out, err := exec.Command(outPath).CombinedOutput()
	if err != nil {
		t.Fatalf("run aot binary: %v\n%s", err, out)
	}
	if string(out) != interpOut.String() {
		t.Errorf("AOT output differs from interpreter:\n--- interp ---\n%s\n--- aot ---\n%s", interpOut.String(), string(out))
	}
}

// TestAOTParityBuiltinsSlicesLoops 对比解释器与 AOT 产物：
// 剩余全局内置函数（pop/shift/unshift/unique/flatten/zip/enumerate/sum/product/random/sort/
// sleep/now/elapsed）、切片表达式、while/for ... else。
func TestAOTParityBuiltinsSlicesLoops(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	srcPath := filepath.Join("examples", "aot_builtins_demo.chpp")
	var interpOut bytes.Buffer
	oldOut := interpreter.SetOutput(&interpOut)
	err := runFile(srcPath, &interpOut)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v", err)
	}
	dir := t.TempDir()
	outPath := filepath.Join(dir, "aot_builtins_demo.exe")
	var stdout, stderr bytes.Buffer
	if code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdAOT failed code=%d stderr=%s", code, stderr.String())
	}
	out, err := exec.Command(outPath).CombinedOutput()
	if err != nil {
		t.Fatalf("run aot binary: %v\n%s", err, out)
	}
	if string(out) != interpOut.String() {
		t.Errorf("AOT output differs from interpreter:\n--- interp ---\n%s\n--- aot ---\n%s", interpOut.String(), string(out))
	}
}

// TestAOTInputBuiltins 验证 input/inputInt/inputFloat 的提示语、读取与类型。
func TestAOTInputBuiltins(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "input_demo.chpp")
	src := "let name = input(\"name? \")\n" +
		"let n = inputInt(\"n? \")\n" +
		"let f = inputFloat(\"f? \")\n" +
		"print(name, n, f, type(n), type(f))\n"
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "input_demo.exe")
	var stdout, stderr bytes.Buffer
	if code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdAOT failed code=%d stderr=%s", code, stderr.String())
	}
	cmd := exec.Command(outPath)
	cmd.Stdin = strings.NewReader("Bob\n42\n3.5\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run aot binary: %v\n%s", err, out)
	}
	want := "name? n? f? Bob 42 3.5 INTEGER FLOAT\n"
	if string(out) != want {
		t.Errorf("input output = %q, want %q", string(out), want)
	}
}

// aotCompareScript 用解释器与 AOT 产物跑同一脚本并比较 stdout。
func aotCompareScript(t *testing.T, srcPath string) {
	t.Helper()
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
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
	outPath := filepath.Join(dir, "aot_out.exe")
	var stdout, stderr bytes.Buffer
	if code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdAOT failed code=%d stderr=%s", code, stderr.String())
	}
	out, err := exec.Command(outPath).CombinedOutput()
	if err != nil {
		t.Fatalf("run aot binary: %v\n%s", err, out)
	}
	if string(out) != interpOut.String() {
		t.Errorf("AOT output differs from interpreter:\n--- interp ---\n%s\n--- aot ---\n%s", interpOut.String(), string(out))
	}
}

// TestAOTParityBigNumbers 对比大整数/大浮点：字面量、类型标注与隐式转换、零值声明、
// 算术/比较、与整数浮点混合运算、str/bool 等。
func TestAOTParityBigNumbers(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_big_demo.chpp"))
}

func TestAOTParityBigNumbersExtra(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "big_numbers_extra.chpp"))
}

// TestAOTParityTryThrowMatch 对比 try/catch/finally/throw 与 match：
// 错误消息/类型、finally 覆盖、嵌套 try、finally 中 return 被忽略、break/continue 穿过 try、
// match 匹配严格相等与求值顺序、值形式与语句形式、分支里的 return。
func TestAOTParityTryThrowMatch(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_try_match_demo.chpp"))
}

// TestAOTParityClosures 对比闭包/匿名函数/嵌套函数/函数值/高阶方法/函数 else 分支。
func TestAOTParityClosures(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_closures_demo.chpp"))
}

// TestAOTParityTimeTravel 对比时间旅行：环境历史 rollback、traveller、mark/restore/diff、
// const 只读、withSnapshot、Timeline commit/undo。
func TestAOTParityTimeTravel(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_time_travel_demo.chpp"))
}

// TestAOTParityModules 对比模块 import：json / crypto / math / fs / os（含别名 import）。
func TestAOTParityModules(t *testing.T) {
	// 放在独立目录：examples/ 下已有本地模块文件 math.chpp，会遮蔽内置 math 模块
	aotCompareScript(t, filepath.Join("examples", "aot_modules", "demo.chpp"))
}

// TestAOTParityClasses 对比类/接口/实例/方法/new/this/super/泛型类：继承、字段、绑定方法、
// implements 检查、方法参数类型提示、方法 else、泛型特化 new Box<int>(x)、函数内声明类等。
func TestAOTParityClasses(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_class_demo.chpp"))
}

// TestAOTParityTypedTransaction 对比函数/闭包参数类型标注（检查 + 隐式转换 + 错误文案）、
// 解释器忽略的泛型函数参数、参数个数运行时错误，以及 transaction 回滚/控制流穿透。
func TestAOTParityTypedTransaction(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_typed_transaction_demo.chpp"))
}

// TestAOTParityTestStream 对比 stream 模块（prints << / cout << / endl / flush）、
// test 模块（test.run/test.skip）、assert/assertEq/assertThrows 内置。
func TestAOTParityTestStream(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_test_stream_demo.chpp"))
}

// TestAOTParityNestedOverloadsLoop 对比嵌套函数重载补齐：for 循环体内每轮独立 env 的重载表、
// 表达式位置 typed 命名函数、与语句形式混合、float 隐式转换。
func TestAOTParityNestedOverloadsLoop(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_nested_overload_loop_demo.chpp"))
}

// TestAOTParityExports 对比 export 语句：export 表达式（隐式返回值）、export fn 命名函数、export 名单、函数体内 export。
func TestAOTParityExports(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_export_demo.chpp"))
}

// TestAOTParityLooseTypesAndIndexAssign 对比：类型标注白名单外类型名（let money x = 1 / make custom v = 5，
// 解释器不校验未知类型、AOT 透传 env.types 不强制检查）、切片赋值按解释器语义（按下界当普通下标赋值、上界忽略；
// a[:] = x 报 array index must be integer）、下标复合赋值（a[0] += 5、h["k"] += 4、负数/字符串/越界/缺失键错误文案）。
func TestAOTParityLooseTypesAndIndexAssign(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_loose_slice_demo.chpp"))
}

// TestAOTParitySliceAssignSemantics 对比切片赋值/复合赋值的赋值目标读取语义：
// a[low:upper] 按下界作普通下标、上界不求值、a[:] 报 array index must be integer、
// 数组负数/越界、非整数键、字符串、非数组以及哈希键错误不带类型后缀（aotIndexGetAssign/aotIndexSet）。
func TestAOTParitySliceAssignSemantics(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "slice_assign.chpp"))
}

// TestAOTParityTaskErrorValues 对比 start() 任务错误对象的值传播语义：结果数组错误值在下标取出 / let /
// type/print/str/len / 传参时继续传播（保留任务出错行号与调用栈），str(r) 数组 Inspect 含完整 Error.Inspect，
// 迭代变量使用于 print 时传播、未使用不传播；另含未捕获传播（stderr 合并）与退出码对比。
func TestAOTParityTaskErrorValues(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	aotCompareScript(t, filepath.Join("examples", "aot_task_error_demo.chpp"))

	// 未捕获传播：任务错误在函数里被取出使用 → 未捕获输出保持任务出错行号与调用栈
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
		t.Fatalf("解释器预期运行错误，但成功返回")
	}
	want := interpOut.String() + "error: runtime error\n"
	outPath := filepath.Join(dir, "task_err_uncaught.exe")
	var stdout, stderr bytes.Buffer
	if code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdAOT failed code=%d: %s", code, stderr.String())
	}
	out, runErr := exec.Command(outPath).CombinedOutput()
	if runErr == nil {
		t.Fatalf("AOT 二进制预期非零退出，但成功返回\n%s", out)
	}
	if string(out) != want {
		t.Errorf("未捕获任务错误输出不一致\n--- interp ---\n%s\n--- aot ---\n%s", want, string(out))
	}
}

// TestAOTParityFFIModuleUnix 对比 ffi 模块（Linux/macOS purego 平台层）：libm 单/双浮点参数调用
// （sqrt/cos/pow → 浮点返回值）、libc strlen（字符串转 C 指针）、ffi.ptr/str/alloc/deref。
// 仅 Linux 运行（CI Linux 验证；本机 Windows 只做交叉编译检查）。
func TestAOTParityFFIModuleUnix(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("ffi purego 平台层端到端测试在 Linux 上运行")
	}
	src := `import "ffi"
let m = ffi.load("libm.so.6")
let r = m.call("sqrt", 16.0)
print("sqrt:", r, type(r))
let cs = m.call("cos", 0.0)
print("cos:", type(cs))
let pw = m.call("pow", 2.0, 3.0)
print("pow:", type(pw), pw > 7.9, pw < 8.1)
let c = ffi.load("libc.so.6")
let p = ffi.ptr("hello")
print("strlen:", c.call("strlen", p))
print("str:", ffi.str(p), ffi.str(p, 3))
let buf = ffi.alloc(8)
print("alloc:", type(buf), ffi.deref(buf))
`
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "ffi_linux.chpp")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	aotCompareScript(t, srcPath)
}

// TestAOTParityFFIModuleWindows 对比 ffi 模块（Windows 实现）：load/ptr/str/deref/alloc、lib.call 整数 ABI、
// declare/symbols、Windows 浮点注册失败行为与各类错误文案（不打印指针地址，避免进程地址差异）。
// 仅 Windows 运行（Linux/macOS 的 AOT purego 集成尚未移植）。
func TestAOTParityFFIModuleWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("ffi 模块 AOT 实现目前仅 Windows（Linux/macOS 待接 purego）")
	}
	aotCompareScript(t, filepath.Join("examples", "aot_ffi_cases", "main.chpp"))
}

// TestAOTParityFFIModuleExtraWindows 对比 ffi 模块补充用例（参数转换、大小解析、
// 重复声明、指针/字符串读取与错误文案）。
func TestAOTParityFFIModuleExtraWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("ffi 模块 AOT 实现目前仅 Windows（Linux/macOS 待接 purego）")
	}
	aotCompareScript(t, filepath.Join("examples", "cbe", "ffi_module.chpp"))
}

// TestAOTParityProcessModule 对比 process 模块（Windows 与 Linux 实现）：模块 Inspect/type、list 形状、
// find 缺失进程 -1、各函数参数校验错误文案、无效 PID 的打开进程/内存映射错误文案。
// 其它平台（解释器本身不支持 process）跳过。
func TestAOTParityProcessModule(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("process 模块仅 Windows/Linux 有实现")
	}
	aotCompareScript(t, filepath.Join("examples", "aot_process_cases", "main.chpp"))
}

// copyTreeForTest 递归复制目录（包导入测试把示例 packages 树放进临时 HOME/.chronos/packages）。
func copyTreeForTest(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			copyTreeForTest(t, s, d)
			continue
		}
		data, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(d, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestAOTParityPackageModules 对比第三方包导入（~/.chronos/packages）：index.chpp 目录、manifest.json main、
// 子路径 mypkg/sub（+.chpp）、as 别名、包加载输出与缺失成员错误；导入优先级 本地 → 内置 → 包。
func TestAOTParityPackageModules(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	home := t.TempDir()
	copyTreeForTest(t, filepath.Join("examples", "aot_package_cases", "packages"), filepath.Join(home, ".chronos", "packages"))
	// 覆盖 HOME/USERPROFILE 供包解析；但 Go 工具链的模块缓存不能落到临时 HOME 里
	// （否则 Linux 上 go build 会把 purego 下载成只读文件到 $HOME/go/pkg/mod，TempDir 清理会失败）。
	origHome, _ := os.UserHomeDir()
	modCache := os.Getenv("GOMODCACHE")
	if modCache == "" {
		if gp := os.Getenv("GOPATH"); gp != "" {
			modCache = filepath.Join(gp, "pkg", "mod")
		} else if origHome != "" {
			modCache = filepath.Join(origHome, "go", "pkg", "mod")
		}
	}
	if modCache != "" {
		t.Setenv("GOMODCACHE", modCache)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	aotCompareScript(t, filepath.Join("examples", "aot_package_cases", "main.chpp"))
}

// TestAOTParityLocalModules 对比本地模块文件：相对/省略扩展名 import、as 别名、嵌套模块按本文件目录解析、
// 模块名/Inspect/type MODULE、成员活绑定读值与调用、函数值导出、缺失成员错误、模块顶层代码每次 import 执行。
func TestAOTParityLocalModules(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_local_modules", "main.chpp"))
}

// TestAOTParityLocalModuleReimport 对比本地模块二次 import 的状态独立：
// 顶层重复 import、函数内重复执行 import、嵌套模块模块实例互相独立；模块递归函数可用。
func TestAOTParityLocalModuleReimport(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_module_reimport", "main.chpp"))
}

// TestAOTParityTopLetFnShadow 对比顶层 let 与顶层函数同名（共享 env 绑定、动态读值/调用、
// 赋值类型约束与隐式转换、函数体内动态引用）以及普通 let 变量的赋值类型检查。
func TestAOTParityTopLetFnShadow(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_top_let_fn_demo.chpp"))
}

// TestAOTParityTopFunctionBindings 对比顶层函数绑定的运行时语义：
// 重载函数名与顶层 let/const 同名（let 在重载前/后、多类型重载 + 变量、let + 类型重载 + 无类型定义）、
// 顶层无类型函数重复定义（普通绑定按语句顺序切换、值读取为当前定义）、类型重载优先于普通绑定、
// 函数体内引用同名变量（重载表只在当前 env 可见）、前向引用（定义语句执行前调用/读取报错，可 catch）、
// 函数/闭包体内的前向引用按调用时刻的绑定状态解析。
func TestAOTParityTopFunctionBindings(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_top_binding_demo.chpp"))
}

// TestAOTParityTopForwardErrors 对比顶层函数前向引用的未捕获运行错误完整输出：
// 直接调用未定义的顶层函数、读取未定义函数值、函数体调用尚未定义的后续函数。
func TestAOTParityTopForwardErrors(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	cases := []struct{ name, src string }{
		{"top_call", "print(f(1))\nfn f(x) { return x }\n"},
		{"top_value", "print(g)\nfn g(x) { return x }\n"},
		{"nested_caller", "fn caller() { return later() }\nprint(caller())\nfn later() { return 42 }\n"},
		{"top_var", "print(x)\nlet x = 1\n"},
	}
	dir := t.TempDir()
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			srcPath := filepath.Join(dir, tc.name+".chpp")
			if err := os.WriteFile(srcPath, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			var interpOut bytes.Buffer
			oldOut := interpreter.SetOutput(&interpOut)
			err := runFile(srcPath, &interpOut)
			interpreter.SetOutput(oldOut)
			if err == nil {
				t.Fatalf("解释器预期运行错误，但成功返回")
			}
			want := interpOut.String() + "error: runtime error\n"
			outPath := filepath.Join(dir, tc.name+".exe")
			var stdout, stderr bytes.Buffer
			if code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
				t.Fatalf("cmdAOT failed code=%d: %s", code, stderr.String())
			}
			out, runErr := exec.Command(outPath).CombinedOutput()
			if runErr == nil {
				t.Fatalf("AOT 二进制预期非零退出，但成功返回\n%s", out)
			}
			if string(out) != want {
				t.Errorf("未捕获错误输出不一致\n--- interp ---\n%s\n--- aot ---\n%s", want, string(out))
			}
		})
	}
}

// TestAOTParityImplicitVariables 对比未声明直接赋值在当前 env 隐式创建变量：
// 顶层/函数/匿名闭包/嵌套函数/方法/for 循环体/catch 块隐式创建，首次赋值不记历史、后续赋值记历史与 rollback，
// 赋值前读取与未定义复合赋值报 identifier not found（可 catch），循环/捕捉块结束后不可见，
// 显式 let 覆盖与重置历史，已有外层变量更新，遮蔽内置名，if/while 块共享 env，未定义标识符运行时错误。
func TestAOTParityImplicitVariables(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_implicit_var_demo.chpp"))
}

// TestAOTParityLocalLetDeclarationTiming 对比局部 let/const/import 的运行时绑定时机：
// 声明执行前读取/赋值沿 env.parent 作用域链回退外层绑定或报 identifier not found，
// 覆盖 if/while/for/catch、闭包捕获、内置函数遮蔽、嵌套命名函数遮蔽、赋值隐式创建局部绑定。
func TestAOTParityLocalLetDeclarationTiming(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_local_let_timing_demo.chpp"))
}

// TestAOTParityTopLevelFunctionAssignment 对比给顶层函数名直接赋值：
// 普通绑定更新、重载表保留并优先分派、函数内赋值、定义前赋值、被覆盖后的调用报错、复合赋值错误。
func TestAOTParityTopLevelFunctionAssignment(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_fn_assign_demo.chpp"))
}

// TestAOTParityUnknownIdentifierErrors 对比未定义标识符（从未在任何作用域绑定）的未捕获运行错误完整输出：
// 读值、调用（参数求值后报错）以及函数局部隐式变量在函数返回后不可见的读取错误。
func TestAOTParityUnknownIdentifierErrors(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	cases := []struct{ name, src string }{
		{"read", "print(nope)\n"},
		{"call", "nope(1, 2)\n"},
		{"local_out_of_scope", "fn f() { y = 7 }\nf()\nprint(y)\n"},
	}
	dir := t.TempDir()
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			srcPath := filepath.Join(dir, tc.name+".chpp")
			if err := os.WriteFile(srcPath, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			var interpOut bytes.Buffer
			oldOut := interpreter.SetOutput(&interpOut)
			err := runFile(srcPath, &interpOut)
			interpreter.SetOutput(oldOut)
			if err == nil {
				t.Fatalf("解释器预期运行错误，但成功返回")
			}
			want := interpOut.String() + "error: runtime error\n"
			outPath := filepath.Join(dir, tc.name+".exe")
			var stdout, stderr bytes.Buffer
			if code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
				t.Fatalf("cmdAOT failed code=%d: %s", code, stderr.String())
			}
			out, runErr := exec.Command(outPath).CombinedOutput()
			if runErr == nil {
				t.Fatalf("AOT 二进制预期非零退出，但成功返回\n%s", out)
			}
			if string(out) != want {
				t.Errorf("未捕获错误输出不一致\n--- interp ---\n%s\n--- aot ---\n%s", want, string(out))
			}
		})
	}
}

// TestAOTParityErrorStacks 对比未捕获运行错误的完整输出（stderr 合并）：行号 (line N)、
// 从内到外的 at fn() line 定义行 调用栈、CLI 尾行 error: runtime error；覆盖嵌套函数、匿名函数、
// 方法（不压帧）、throw（无行号）、顶层。
func TestAOTParityErrorStacks(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	cases := []struct{ name, src string }{
		{"nested", "fn a() { b() }\nfn b() { c() }\nfn c() { print([1] - [2]) }\na()\n"},
		{"lambda", "fn outer() {\n    let f = fn() { print([1] - [2]) }\n    f()\n}\nouter()\n"},
		{"method", "class Box {\n    fn m() { print([1] * [2]) }\n    fn n() { this.m() }\n}\nfn callMethod(b) { b.n() }\ncallMethod(new Box())\n"},
		{"throw", "fn th() {\n    throw \"boom\"\n}\nth()\n"},
		{"top", "print([1] % [2])\n"},
	}
	dir := t.TempDir()
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			srcPath := filepath.Join(dir, tc.name+".chpp")
			if err := os.WriteFile(srcPath, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			var interpOut bytes.Buffer
			oldOut := interpreter.SetOutput(&interpOut)
			err := runFile(srcPath, &interpOut)
			interpreter.SetOutput(oldOut)
			if err == nil {
				t.Fatalf("解释器预期运行错误，但成功返回")
			}
			want := interpOut.String() + "error: runtime error\n"
			outPath := filepath.Join(dir, tc.name+".exe")
			var stdout, stderr bytes.Buffer
			if code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
				t.Fatalf("cmdAOT failed code=%d: %s", code, stderr.String())
			}
			out, runErr := exec.Command(outPath).CombinedOutput()
			if runErr == nil {
				t.Fatalf("AOT 二进制预期非零退出，但成功返回\n%s", out)
			}
			if string(out) != want {
				t.Errorf("未捕获错误输出不一致\n--- interp ---\n%s\n--- aot ---\n%s", want, string(out))
			}
		})
	}
}

// TestAOTParityArrayOperators 对比数组二元运算与拼接：+ 拼接（空/混合/链式/+=）、== 身份比较、
// !=/算术/比较运算符的「数组不支持 X 运算」错误、HASH + HASH type mismatch。
func TestAOTParityArrayOperators(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_array_op_demo.chpp"))
}

// TestAOTParityMatchExprEscapes 对比 match 表达式分支内 return/break/continue：
// 产出 ReturnValue/Break/Continue 值对象、分支立即以该值结束、函数边界解一层 ReturnValue、隐式/显式返回差异。
func TestAOTParityMatchExprEscapes(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_match_escape_demo.chpp"))
}

// TestAOTParityMatchExprEscapesCBE 对比 CBE 兼容版本（顶层函数名不重复）的表达式 match 逃逸：
// 解释器/AOT/CBE 三端一致。
func TestAOTParityMatchExprEscapesCBE(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "match_expr_escape.chpp"))
}

// TestAOTParityMatchExprDecls 对比 match 表达式分支内 let/const：当前 env 定义并保留、嵌套 match、
// 函数内分支、循环内每轮定义、分支值作为结果。
func TestAOTParityMatchExprDecls(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_match_expr_demo.chpp"))
}

// TestAOTParityUIModule 对比 ui 模块：所有元素构造函数、Seq 递增（元素/回调 ID）、元素方法 update/set/id、
// type/Inspect、完整 HTML 渲染与 reset、错误文案。
func TestAOTParityUIModule(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_ui_demo.chpp"))
}

// TestAOTParityNestedOverloads 对比函数/闭包/方法体内嵌套命名函数重载：fn 与 C 风格语句、if 块内定义、
// 精确/可隐式转换/any 分派、类型/函数值、递归、let 遮蔽调用。
func TestAOTParityNestedOverloads(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_nested_overload_demo.chpp"))
}

// TestAOTParityCloseCancel 对比 close(fn) 取消运行中任务：while 任务被取消后返回 partial 结果、
// close 返回 1/0、参数错误、任务 else 仍执行、sleep 任务并行（GIL 让出）。
func TestAOTParityCloseCancel(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_close_demo.chpp"))
}

// TestAOTParityStartTasks 对比 start() 任务：函数参数/调用表达式参数、结果数组、任务输出缓冲顺序、
// prints(...) 任务内无换行输出、每任务 else、start(...) else、startTime() 与各类错误文案。
func TestAOTParityStartTasks(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_start_demo.chpp"))
}

// TestAOTParityFuncNameShadow 对比局部作用域遮蔽用户顶层函数名：函数内 let 局部、参数、for 变量、
// catch 变量、嵌套函数声明与顶层 fn 同名时按变量解析（含闭包内局部）。
func TestAOTParityFuncNameShadow(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_funcname_shadow_demo.chpp"))
}

// TestAOTParityImplicitReturns 对比函数隐式返回值：表达式语句/if/try/match/transaction 结尾，
// while/for 返回 nil（含 else 时返回 else 分支最后值、break 返回 nil），顶层 while/for else 仍正常执行。
func TestAOTParityImplicitReturns(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_implicit_return_demo.chpp"))
}

// TestAOTParityNamedFuncExpr 对比表达式位置的命名函数：let f = fn g(...)、print 实参、调用实参、
// 递归、后续引用 g、类型标注报错、函数内局部定义、共享外层变量。
func TestAOTParityNamedFuncExpr(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_named_func_expr_demo.chpp"))
}

// TestAOTParityStreamInput 对比 stream 的 inputs >> 变量：int/float/bool/string/any 显式类型、
// 无标注 let 按初值推断类型（int/float/string/bool 推断，array 等无类型）、解析错误、非变量右操作数、
// 未声明变量、函数内局部变量；另验证未 import stream 与无类型变量的报错文案。
func TestAOTParityStreamInput(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	runCompare := func(script string, lines []string) {
		t.Helper()
		dir := t.TempDir()
		srcPath := filepath.Join(dir, "input_probe.chpp")
		if err := os.WriteFile(srcPath, []byte(script), 0o644); err != nil {
			t.Fatalf("write script: %v", err)
		}
		idx := 0
		interpreter.SetInput(func(prompt string) string {
			if idx >= len(lines) {
				return ""
			}
			v := lines[idx]
			idx++
			return v
		})
		var interpOut bytes.Buffer
		oldOut := interpreter.SetOutput(&interpOut)
		err := runFile(srcPath, &interpOut)
		interpreter.SetOutput(oldOut)
		interpreter.SetInput(nil)
		if err != nil {
			t.Fatalf("interpreter run failed: %v\nout=%s", err, interpOut.String())
		}
		outPath := filepath.Join(dir, "aot_out.exe")
		var stdout, stderr bytes.Buffer
		if code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
			t.Fatalf("cmdAOT failed code=%d stderr=%s", code, stderr.String())
		}
		cmd := exec.Command(outPath)
		cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("run aot binary: %v\n%s", err, out)
		}
		if string(out) != interpOut.String() {
			t.Errorf("AOT output differs from interpreter:\n--- interp ---\n%s\n--- aot ---\n%s", interpOut.String(), string(out))
		}
	}
	script := `import "stream"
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
	runCompare(script, []string{" 42 ", "3.5", "yes", " hi there ", "xyz", "abc", "7", "5", "6.25", "hello", "1", "9", " 11 "})
	runCompare(`let int a = 0
try { inputs >> a } catch (e) { print("noimp:", e) }
let x = 0
try { inputs >> x } catch (e) { print("noimp inferred:", e) }
`, nil)
	runCompare(`import "stream"
let arr = [1, 2]
try { inputs >> arr } catch (e) { print("untyped:", e) }
`, nil)
}

// TestAOTParityShadowBuiltins 对比变量/参数/循环变量/catch 变量遮蔽内置函数名（含求值器特判名），
// 以及未被遮蔽的内置仍可用。
func TestAOTParityShadowBuiltins(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_shadow_builtins_demo.chpp"))
}

// TestAOTParityFunctionOverloads 对比顶层函数重载：精确类型 > 可隐式转换（int→float）> any 签名 >
// 普通绑定兜底、普通绑定覆盖规则、函数/闭包/方法/for/catch 内重载不可见（走普通绑定）、错误文案对齐。
func TestAOTParityFunctionOverloads(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_overload_demo.chpp"))
}

// TestAOTParityOperatorOverload 对比类运算符重载：operator+ - * / % < <= > >= 兜底调用、
// 继承与子类覆盖、无方法时 type mismatch 报错、实例方法返回类型不强制执行、==/!= 原生相等。
func TestAOTParityOperatorOverload(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_operator_overload_demo.chpp"))
}

// TestAOTParityOperatorOverloadCBEExample 用 CBE 新增的运算符重载示例锁定三端一致：
// 复合赋值 +=/*=、左右操作数非实例错误、返回类型不检查、类型标注运算符参数原始值传入。
func TestAOTParityOperatorOverloadCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "operator_overload.chpp"))
}

// TestAOTParityTravellerCBEExample 锁定变量历史 rollback / traveller API 三端一致
// （含 .changes() 方法返回哈希数组、.changes 属性返回 [旧,新] 数组、历史上限与闭包捕获）。
func TestAOTParityTravellerCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "traveller.chpp"))
}

// TestAOTParityWindowOpenCBEExample window.open 在解释器与 Go AOT 上一致：
// 启动 Windows WebView2 宿主，加载 about:blank，宿主自动关闭后继续输出。
func TestAOTParityWindowOpenCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_open.chpp"))
}

// TestAOTParityWindowErrorsCBEExample window.open 参数校验与宿主启动失败文案对齐。
func TestAOTParityWindowErrorsCBEExample(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("window 宿主测试仅支持 Windows 与 Linux")
	}
	t.Setenv("CHRONOS_WEBVIEW_HOST", "no-such-chronos-webview-host")
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_errors.chpp"))
}

// TestAOTParityWindowHtmlCBEExample window.openHtml / window.openFile 三端一致。
func TestAOTParityWindowHtmlCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_html.chpp"))
}

// TestAOTParityWindowHtmlErrorsCBEExample openFile 读取不存在文件时的错误文案对齐。
func TestAOTParityWindowHtmlErrorsCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_html_errors.chpp"))
}

// TestAOTParityWindowVisualCBEExample 视觉渲染验收：Apple Design / App Craft Pro 风格页面
// 的计算样式、动态强调色与原生↔JS 桥在解释器与 AOT 之间一致。
func TestAOTParityWindowVisualCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "3000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	t.Setenv("CHRONOS_WEBVIEW_EVAL_OUT", filepath.Join(t.TempDir(), "eval.txt"))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_visual.chpp"))
}

// TestAOTParityWindowHandleCBEExample window.create 句柄 API 三端一致。
func TestAOTParityWindowHandleCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_handle.chpp"))
}

// TestAOTParityWindowHandleErrorsCBEExample window.create 与句柄方法错误文案对齐。
func TestAOTParityWindowHandleErrorsCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_handle_errors.chpp"))
}

// TestAOTParityWindowEvalCBEExample window.eval 在页面加载后执行 JS 并回读结果。
func TestAOTParityWindowEvalCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	t.Setenv("CHRONOS_WEBVIEW_EVAL_OUT", filepath.Join(t.TempDir(), "eval.txt"))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_eval.chpp"))
}

// TestAOTParityWindowPickFolderCBEExample window.pickFolder 选中路径三端一致。
func TestAOTParityWindowPickFolderCBEExample(t *testing.T) {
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
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_pick_folder.chpp"))
}

// TestAOTParityWindowPickFolderCancelCBEExample window.pickFolder 取消返回 nil。
func TestAOTParityWindowPickFolderCancelCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_PICKER_TEST", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_CANCEL", "1")
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_pick_folder.chpp"))
}

// TestAOTParityWindowMessageCBEExample window.onMessage 在 run() 返回后按顺序回调。
func TestAOTParityWindowMessageCBEExample(t *testing.T) {
	windowHostForTest(t)
	// Give WebKit/QEMU slow starts enough time to deliver the two page messages.
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "3000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_message.chpp"))
}

// TestAOTParityWindowLiveCBEExample window.onMessage 实时回调示例三端一致。
func TestAOTParityWindowLiveCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_live.chpp"))
}

// TestAOTParityWindowLiveErrorCBEExample 实时消息回调抛错时终止宿主并传播错误。
func TestAOTParityWindowLiveErrorCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "5000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_live_error.chpp"))
}

// TestAOTParityWindowBridgeCBEExample 原生 emit -> JS window.chronos.on -> JS 回复三端一致。
func TestAOTParityWindowBridgeCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_bridge.chpp"))
}

// TestAOTParityWindowEventsCBEExample window.onEvent 接收 load/close 事件三端一致。
func TestAOTParityWindowEventsCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_events.chpp"))
}

// TestAOTParityWindowShowCBEExample window.show 与 run 等价并保留回调三端一致。
func TestAOTParityWindowShowCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_show.chpp"))
}

// TestAOTParityWindowControlCBEExample 实时窗口事件与动态窗口控制三端一致。
func TestAOTParityWindowControlCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "3000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_control.chpp"))
}

// TestAOTParityWindowEventErrorCBEExample 实时事件回调抛错时终止宿主并传播错误。
func TestAOTParityWindowEventErrorCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "5000")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_event_error.chpp"))
}

// TestAOTParityWindowUrlCBEExample HTTP URL 加载与页面双向桥接三端一致。
func TestAOTParityWindowUrlCBEExample(t *testing.T) {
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
	aotCompareScript(t, windowURLTestScript(t, server.URL+"/page.html"))
}

// TestAOTParityWindowJsPickFolderCBEExample JS 侧 window.chronos.pickFolder() 选中路径三端一致。
func TestAOTParityWindowJsPickFolderCBEExample(t *testing.T) {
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
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_js_pick_folder.chpp"))
}

// TestAOTParityWindowJsPickFolderCancelCBEExample JS 侧 window.chronos.pickFolder() 取消返回 null。
func TestAOTParityWindowJsPickFolderCancelCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	t.Setenv("CHRONOS_WEBVIEW_PICKER_TEST", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_CANCEL", "1")
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_js_pick_folder.chpp"))
}

// TestAOTParityWindowJsPickFileCBEExample JS 侧 window.chronos.pickFile() 选中路径三端一致。
func TestAOTParityWindowJsPickFileCBEExample(t *testing.T) {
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
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_js_pick_file.chpp"))
}

// TestAOTParityWindowJsPickFileCancelCBEExample JS 侧 window.chronos.pickFile() 取消返回 null。
func TestAOTParityWindowJsPickFileCancelCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_TEST", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_CANCEL", "1")
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_js_pick_file.chpp"))
}

// TestAOTParityWindowPickFileCBEExample window.pickFile 选中文件三端一致。
func TestAOTParityWindowPickFileCBEExample(t *testing.T) {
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
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_pick_file.chpp"))
}

// TestAOTParityWindowPickFileCancelCBEExample window.pickFile 取消返回 nil。
func TestAOTParityWindowPickFileCancelCBEExample(t *testing.T) {
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_TEST", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_CANCEL", "1")
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_pick_file.chpp"))
}

// TestAOTParityWithSnapshotTimelineCBEExample 锁定 withSnapshot/Timeline 三端一致
// （含 Timeline 身份相等 true/false 与字典快照恢复）。
func TestAOTParityWithSnapshotTimelineCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "time_snapshot.chpp"))
}

// TestAOTParityMarkRestoreDiffCBEExample 锁定 mark/restore/diff 三端一致，
// 并验证 AOT 参数求值顺序修正（mark 只求值首个名称实参、restore/diff 个数错误
// 时不求值实参）。
func TestAOTParityMarkRestoreDiffCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "mark_restore_diff.chpp"))
}

// TestAOTParityConstAssignCBEExample 锁定 const 只读运行时错误三端一致
// （含顶层/局部、复合赋值、import 覆盖 const 绑定后仍只读、mark 快照不含 const）。
func TestAOTParityConstAssignCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "const_assign.chpp"))
}

// TestAOTParityTimeTravelCBEExample 锁定既有 aot_time_travel_demo.chpp 现在可三端一致运行。
func TestAOTParityTimeTravelCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_time_travel_demo.chpp"))
}

// TestAOTParityTimeWinCBEExample 锁定 now()/elapsed() 亚秒精度与 sleep 亚秒挂起三端一致。
func TestAOTParityTimeWinCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "time_win.chpp"))
}

// TestAOTParityTravellerArgOrderCBEExample 锁定 traveller/普通变量特殊方法实参求值顺序三端一致。
func TestAOTParityTravellerArgOrderCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "traveller_arg_order.chpp"))
}

// TestAOTParityRedeclareCBEExample 锁定同一作用域重复声明（类/接口/局部函数/let/const）三端一致。
func TestAOTParityRedeclareCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "redeclare.chpp"))
}

// TestAOTParityStructCBEExample 锁定 struct 三端一致（字段零值/方法/泛型/重声明）。
func TestAOTParityStructCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "struct.chpp"))
}

// TestAOTParityExprClassCBEExample 锁定表达式位置 class/interface 三端一致（含 AOT 扫描修复）。
func TestAOTParityExprClassCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "expr_class.chpp"))
}

// TestAOTParityImplicitVarsCBEExample 锁定未声明直接赋值隐式创建变量的三端一致
// （解释器/AOT/CBE）：首次赋值前读取可 catch、闭包捕获、for 每轮独立、mark/restore、
// transaction 与隐式变量首次赋值不记历史。
func TestAOTParityImplicitVarsCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "implicit_vars.chpp"))
}

// TestAOTParityCompoundMod 对比复合赋值 %=：变量/数组下标/字典下标/实例字段、
// RHS 先求值、负整数与 float 取模、除零错误文案（解释器/AOT/CBE 三端一致）。
func TestAOTParityCompoundMod(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "compound_mod_demo.chpp"))
}

// TestAOTParityIncDec 对比语句级自增/自减糖 x++ / x--：解析为 += 1 / -= 1，
// 覆盖变量、数组/字典下标、实例字段、方法内 this.n++、循环、float 与字符串（+= 1）语义。
func TestAOTParityIncDec(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "incdec_demo.chpp"))
}

// TestAOTParityIncDecExpr 对比表达式位置 ++/--：后缀返回旧值、前缀返回新值；
// 覆盖变量、数组/字典下标、实例属性、循环条件、优先级、字符串/浮点与错误路径。
func TestAOTParityIncDecExpr(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "incdec_expr_demo.chpp"))
}

// TestAOTParityAssignmentOrderCBEExample 对比赋值表达式与操作数求值顺序：
// AOT 支持赋值表达式（IIFE 返回新值），简单/复合赋值均先 RHS 再求值目标对象与下标一次。
func TestAOTParityAssignmentOrderCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "assignment_order_demo.chpp"))
}

// TestAOTParityMatchStmtEscape 对比语句位置 match 分支内的 return/break/continue：
// 函数返回、隐式返回、循环控制、嵌套 match、try/finally 穿透（解释器/AOT/CBE 三端一致）。
func TestAOTParityMatchStmtEscape(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "match_stmt_escape_demo.chpp"))
}

// TestAOTParityThisMemberHint 对比类方法/闭包漏写 this. 的针对性提示（解释器/AOT/CBE 一致）。
func TestAOTParityThisMemberHint(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "this_hint.chpp"))
}

// TestAOTParityUnknownCallEvalOrder 未解析/未知函数名先报 callee 错误（或 this 成员提示）再求值实参；
// 普通非函数变量调用仍先求值实参再报 not a function。
func TestAOTParityUnknownCallEvalOrder(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_unknown_call_order_demo.chpp"))
}

// TestAOTParityImplicitBuiltinShadow 对比隐式赋值遮蔽普通内置函数名的三端语义。
func TestAOTParityImplicitBuiltinShadow(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "implicit_builtin_shadow.chpp"))
}

// TestAOTParityImplicitSpecialShadowCBEExample 特殊全局名的隐式赋值三端语义；
// 同时锁定 AOT 修正：withSnapshot/Timeline 调用在变量查找之前拦截（与解释器一致）。
func TestAOTParityImplicitSpecialShadowCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "implicit_special_shadow.chpp"))
}

// TestAOTParityFunctionAssignCBEExample 对比顶层函数名赋值（解释器/AOT/CBE 三端一致）。
func TestAOTParityFunctionAssignCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "function_assign.chpp"))
}

// TestAOTParityTypedFunctionAssignCBEExample 对比带参数类型标注顶层函数名赋值
// （重载表保留 + 普通绑定可变 + 顶层重载分派/回退实参二次求值；三端一致）。
func TestAOTParityTypedFunctionAssignCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "typed_function_assign.chpp"))
}

// TestAOTParityPredeclCallCBEExample 对比顶层函数声明前的调用/引用与闭包提前调用（三端一致）。
func TestAOTParityPredeclCallCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "predecl_call.chpp"))
}

// TestAOTParityTypedPredeclCallCBEExample 对比带类型参数顶层函数声明前的运行期错误（三端一致）。
func TestAOTParityTypedPredeclCallCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "typed_predecl_call.chpp"))
}

// TestAOTParityReturnTypes 对比 C 风格带返回类型标注的函数（int/float/string/void/any）：
// 参数隐式转换、返回值隐式转换与类型检查、void 检查、显式/隐式/循环/try-catch-finally 出口。
func TestAOTParityReturnTypes(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_return_type_demo.chpp"))
}

// TestAOTParityServer 对比 server 模块的路由注册（get/post/put/delete/route/getx/postx）、
// routes() 计数、覆盖规则与参数校验错误文案（不阻塞的离线部分；HTTP 服务行为用本地手工验证）。
func TestAOTParityServer(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "aot_server_demo.chpp"))
}

// TestAOTParityRequests 对比 requests 模块：quote、get（默认 UA、响应哈希字段 headers/url/status/text）、
// post（哈希→JSON+Content-Type、字符串、自定义头）、put/delete/head、getJson、download（二进制字节数+文件内容）、
// 404 错误、参数缺失错误、无效 URL 错误。用进程内 httptest 服务器，不依赖外网。
func TestAOTParityRequests(t *testing.T) {
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链，跳过 AOT 端到端测试")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/get", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "ua=%s|q=%s", r.Header.Get("User-Agent"), r.URL.Query().Get("q"))
	})
	mux.HandleFunc("/json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"a": 1, "b": []any{"x", true}})
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"method": r.Method, "body": string(b),
			"ct": r.Header.Get("Content-Type"), "x": r.Header.Get("X-Test"),
		})
	})
	mux.HandleFunc("/bin", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte{0, 1, 2, 3, 255})
	})
	mux.HandleFunc("/404", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	dlPath := filepath.ToSlash(filepath.Join(t.TempDir(), "dl.bin"))
	dlBad := filepath.ToSlash(filepath.Join(t.TempDir(), "dl_bad.bin"))
	tmpl := `import "requests"
import "os"
let base = "__BASE__"
let r = requests.get(base + "/get?q=" + requests.quote("a b"))
print(r["status"], r["ok"], r["url"], r["text"], type(r["headers"]))
print(r["headers"]["content-type"])
let p = requests.post(base + "/echo", {"k": 1}, {"X-Test": "yes"})
print(p["status"], p["text"])
let p2 = requests.post(base + "/echo", "raw body")
print(p2["text"])
let pu = requests.put(base + "/echo", "put-data", {"X-Test": "u"})
print(pu["text"])
let dlr = requests.delete(base + "/echo")
print(dlr["status"], dlr["text"])
let hd = requests.head(base + "/get")
print(hd["status"], hd["text"] == "")
let j = requests.getJson(base + "/json")
print(type(j), j["a"], j["b"])
print(requests.download(base + "/bin", "__DL__"))
print(os.readBinary("__DL__"))
os.remove("__DL__")
try { requests.download(base + "/404", "__DLBAD__") } catch (e) { print("404:", e) }
try { requests.get() } catch (e) { print("noarg:", e) }
try { requests.get("http://[::1") } catch (e) { print("badurl:", e) }
print(requests.quote("a b&c=d/中文"))
`
	script := strings.NewReplacer("__BASE__", srv.URL, "__DLBAD__", dlBad, "__DL__", dlPath).Replace(tmpl)
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "requests_probe.chpp")
	if err := os.WriteFile(srcPath, []byte(script), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
	var interpOut bytes.Buffer
	oldOut := interpreter.SetOutput(&interpOut)
	err := runFile(srcPath, &interpOut)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v\nout=%s", err, interpOut.String())
	}
	outPath := filepath.Join(dir, "aot_out.exe")
	var stdout, stderr bytes.Buffer
	if code := cmdAOT([]string{srcPath, "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdAOT failed code=%d stderr=%s", code, stderr.String())
	}
	out, err := exec.Command(outPath).CombinedOutput()
	if err != nil {
		t.Fatalf("run aot binary: %v\n%s", err, out)
	}
	if string(out) != interpOut.String() {
		t.Errorf("AOT output differs from interpreter:\n--- interp ---\n%s\n--- aot ---\n%s", interpOut.String(), string(out))
	}
	if !strings.Contains(interpOut.String(), "uint8array") && !strings.Contains(interpOut.String(), "0, 1, 2, 3, 255") {
		t.Errorf("download/readBinary verification missing in output:\n%s", interpOut.String())
	}
}

// TestAOTParityImplicitSpecialGlobalsCBEExample 隐式赋值给 start/close/startTime/
// inputs 与全局数组高阶函数名，三端对比（CBE 与 AOT 均应回退到 HOF 并在赋值后
// 调用绑定值，读取未赋值前报 identifier not found）。
func TestAOTParityImplicitSpecialGlobalsCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "implicit_special_globals.chpp"))
}

// TestAOTParityHofLetShadowCBEExample 顶层/局部 let 同名遮蔽 HOF 的声明前后调用。
func TestAOTParityHofLetShadowCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "hof_let_shadow.chpp"))
}

// TestAOTParityOsRunExecCBEExample 对比 os.run/os.exec 在解释器、AOT、CBE 三端的行为：
// 直接执行与 shell 命令、stdout/stderr/退出码、成功/失败返回、环境变量继承、参数空格与错误文案。
func TestAOTParityOsRunExecCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "os_run_exec.chpp"))
}

func TestAOTParityLocalForwardRefsCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "local_forward_refs.chpp"))
}

func TestAOTParityModuleForwardRefsCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "module_forward_refs", "main.chpp"))
}

// TestAOTParityFunctionElseErrorsCBEExample 函数 else 的返回值/throw/运行时错误被忽略，
// 函数体错误原样保留且 else 仍运行；三端逐字节一致。
func TestAOTParityFunctionElseErrorsCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "function_else_errors.chpp"))
}

// TestAOTParityInterfaceInheritanceCBEExample 接口继承三端逐字节一致。
func TestAOTParityInterfaceInheritanceCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "interface_inheritance.chpp"))
}

// TestAOTParityInterfaceMultiParentCBEExample 多父接口继承三端逐字节一致。
func TestAOTParityInterfaceMultiParentCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "interface_multi_parent.chpp"))
}

// TestAOTParitySuperPropertyAssignCBEExample 验证 super 属性赋值三端逐字节一致。
func TestAOTParitySuperPropertyAssignCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "super_property_assign.chpp"))
}

func TestAOTParityPointerCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "pointer.chpp"))
}

// TestAOTParityIndexBoundsCBEExample 下标越界反馈三端一致：
// 数组/字符串越界读、写、复合赋值与后缀自增均报 index out of bounds: 下标 (length 长度)。
func TestAOTParityIndexBoundsCBEExample(t *testing.T) {
	aotCompareScript(t, filepath.Join("examples", "cbe", "index_bounds.chpp"))
}

func TestAOTParityCryptoSha256File(t *testing.T) {
	aotCompareScript(t, cryptoFileTestScript(t))
}
