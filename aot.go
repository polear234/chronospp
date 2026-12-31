//go:build !js

package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"chronospp/ast"
	"chronospp/lexer"
	"chronospp/parser"
	"chronospp/token"
)

// aot_runtime.txt 是生成程序时嵌进去的 Go 运行时（声明部分，不含 package/import）。
//
//go:embed aot_runtime.txt
var aotRuntimeSrc string

// 生成的 process 模块平台文件源码
//
//go:embed aot_process_windows.txt
var aotProcessWindowsSrc string

//go:embed aot_process_linux.txt
var aotProcessLinuxSrc string

//go:embed aot_process_other.txt
var aotProcessOtherSrc string

//go:embed aot_ffi_windows.txt
var aotFfiWindowsSrc string

//go:embed aot_ffi_unix.txt
var aotFfiUnixSrc string

//go:embed aot_ffi_other.txt
var aotFfiOtherSrc string

// aotBuiltinHelpers 内置函数名 → 生成代码里调用的运行时函数名。
var aotBuiltinHelpers = map[string]string{
	"print":        "aotBPrint",
	"println":      "aotBPrint",
	"prints":       "aotBPrints",
	"assert":       "aotBAssert",
	"assertEq":     "aotBAssertEq",
	"assertThrows": "aotBAssertThrows",
	"str":          "aotBStr",
	"string":       "aotBStr",
	"int":          "aotBInt",
	"float":        "aotBFloat",
	"bool":         "aotBBool",
	"type":         "aotBType",
	"len":          "aotBLen",
	"abs":          "aotBAbs",
	"min":          "aotBMin",
	"max":          "aotBMax",
	"floor":        "aotBFloor",
	"ceil":         "aotBCeil",
	"round":        "aotBRound",
	"sqrt":         "aotBSqrt",
	"pow":          "aotBPow",
	"push":         "aotBPush",
	"range":        "aotBRange",
	"keys":         "aotBKeys",
	"values":       "aotBValues",
	"pop":          "aotBPop",
	"shift":        "aotBShift",
	"unshift":      "aotBUnshift",
	"unique":       "aotBUnique",
	"flatten":      "aotBFlatten",
	"zip":          "aotBZip",
	"enumerate":    "aotBEnumerate",
	"sum":          "aotBSum",
	"product":      "aotBProduct",
	"random":       "aotBRandom",
	"sleep":        "aotBSleep",
	"now":          "aotBNow",
	"elapsed":      "aotBElapsed",
	"input":        "aotBInput",
	"inputInt":     "aotBInputInt",
	"inputFloat":   "aotBInputFloat",
	"sort":         "aotBSort",
	"map":          "aotBMap",
	"filter":       "aotBFilter",
	"forEach":      "aotBForEach",
	"reduce":       "aotBReduce",
	"find":         "aotBFind",
}

// aotSpecialBuiltins 这些名字是求值器特判（不是 builtins.go 里的内置对象），
// 不能当值传递（与解释器一致：identifier not found）。
var aotSpecialBuiltins = map[string]bool{
	"sort": true, "map": true, "filter": true, "forEach": true, "reduce": true, "find": true,
	"prints": true,
}

// aotGlobalHOF reports whether name is one of the evaluator's global array
// higher-order function special forms. Their calls fall back to the special
// form while no runtime binding with that name exists, and use the binding
// once an implicit assignment or let declaration defines it.
func aotGlobalHOF(name string) bool {
	switch name {
	case "sort", "map", "filter", "forEach", "reduce", "find":
		return true
	}
	return false
}

// aotRegularBuiltin reports whether name is a normal builtin (has a direct
// helper and a first-class builtin value) rather than an evaluator special
// form. Regular builtins can be shadowed by implicit assignments; reads and
// calls fall back to the builtin value until the implicit binding exists.
func aotRegularBuiltin(name string) bool {
	if _, ok := aotBuiltinHelpers[name]; !ok {
		return false
	}
	return !aotSpecialBuiltins[name]
}

// aotSupportedTypes 支持类型标注（let/make）的类型名。
var aotSupportedTypes = map[string]bool{
	"int": true, "float": true, "string": true, "bool": true, "array": true, "dict": true,
	"big int": true, "big float": true, "any": true,
}

// aotUnsupportedMethods 有些方法名依赖函数值/实例/时间旅行/UI/FFI，编译期直接拒绝。

const aotUsage = `用法: chpp aot <file.chpp> [-o 输出文件] [--emit-go <输出.go>] [--target <os> [架构]]

把 Chronospp 的一个子集 AOT 转译成 Go 源码，再用 go build 编译成原生可执行文件。
产物运行时不需要 chpp 解释器。

支持的子集（v1，实验性）：
  - 类型：int64、float64、string、bool、nil、数组（[]）、字典（hash）、大整数（big int）、高精度小数（big float）
  - 变量：let/make/const（const 只读强制）、let/make traveller、类型标注（int/float/string/bool/array/dict/big int/big float）与零值声明
  - 控制流：if/else if/else、while、for x in range(...) / 数组 / 字符串 / 字典键、break、continue、while/for ... else
  - 时间旅行：x.rollback()、traveller 方法/属性、mark/restore/diff、withSnapshot、Timeline commit/undo
  - 模块：import "json" / "crypto" / "math" / "fs" / "os"（支持 as 别名；不读取本地 .chpp 模块文件）
  - 异常：try/catch/finally、throw（运行时错误也能被 catch 捕获）
  - 匹配：match (v) { case x: { ... } default: { ... } }，可作语句或表达式
  - 切片：a[low:upper]（数组/字符串，负索引，与 evalSliceExpression 语义一致）
  - 函数：顶层/嵌套命名 fn、匿名函数、闭包（词法捕获）、递归、函数值传递与调用、内置函数当值、函数 else 分支
  - 内置：全部全局内置（print/println/str/int/float/bool/len/abs/min/max/floor/ceil/round/sqrt/pow/type/push/pop/shift/unshift/range/keys/values/unique/flatten/zip/enumerate/sum/product/random/sleep/now/elapsed/input/inputInt/inputFloat/sort 单参数形式）
  - 方法：string/array/hash 的内置方法（upper/lower/trim/split/.../keys/get/has/...）
  - 高阶方法：map/filter/forEach/reduce/find（方法形式与全局函数形式）、sort(arr, cmp) 比较器
  - 类：class / interface / new / this / super / 继承 / implements / 泛型类（new Box<int>(x)）/ 方法参数类型提示 / 运算符重载（operator+ - * / % < <= > >=）
  - 函数：参数类型标注（检查 + 隐式转换，对齐 checkFunctionArgs）、C 风格返回类型标注（aotFuncResultCheck：转换+检查，void/any，显式/隐式 return 全覆盖）、泛型函数（解释器忽略类型参数）、transaction 事务回滚
  - stream 模块的 prints << / cout << / endl / flush / inputs >> 变量（按变量类型约束读一行输入；需 import "stream"）、test 模块、assert/assertEq/assertThrows 内置、requests 模块、server 模块、ui 模块（元素树 / ID / 元素方法 / HTML 渲染）
  - 函数重载：顶层同名 fn 带类型标注的定义按签名登记（精确 > 可隐式转换 > 全 any > 普通绑定兜底；函数/闭包/方法内走普通绑定）
  - 嵌套函数重载：函数/闭包/方法体（含 if/while/try 块）内的带类型标注命名函数注册进当前 env 的 overloads 表并按签名分派
  - 遮蔽内置名：变量/参数/循环变量/catch 变量可与内置函数同名（标识符解析优先当前作用域变量）
  - 局部遮蔽用户函数名：函数内 let 局部 / 参数 / for 变量 / catch 变量 / 嵌套函数声明与顶层 fn 同名时按变量解析
  - 表达式位置的命名函数（let f = fn g(n) {...}：求值时把 g 绑定到当前 env 并返回闭包，可递归/引用）
  - 类型标注 any（不做类型检查）
  - start(...) 任务（函数参数 / 调用表达式参数延迟求值 / 每任务输出缓冲按顺序刷出 / 任务内 prints(...) / 每任务 else / start else）、startTime()/startTime(n)、close(fn) 取消（while/for 每 1000 轮让出 GIL 并检查取消，sleep 让出 GIL）
  - export 语句（export 表达式 / export fn 定义函数 / export {a,b} 名单）
  - match 表达式分支里的 let/const、return/break/continue（return 产出 RETURN_VALUE 值对象、break/continue 产出 BREAK/CONTINUE 值对象；函数边界解一层 ReturnValue）
  - start() 任务错误对象（下标取出/let/传参/print/str/type/len 时按解释器语义传播，带任务出错行号与调用栈）
    - 数组二元运算：+ 拼接（含 +=），== 身份比较；数组之间其余算术/比较/!= 报「数组不支持 X 运算」
    - 未捕获错误的行号与调用栈（ERROR: msg (line N) + at fn() line + error: runtime error）
  - 本地模块文件 import（相对/绝对 .chpp/.px、as 别名、嵌套 import）
  - 第三方包 import（~/.chronos/packages，支持 index.chpp / manifest.json / 子路径）
  - process 模块（Windows / Linux 实现：find/list/maps/readBytes/writeBytes/readInt/writeInt/readFloat/writeFloat/scanInt）
  - ffi 模块（Windows 已实现；Linux/macOS 走 purego（生成模块 require purego v0.8.3）：load/ptr/str/deref/alloc、lib.call/declare/symbols）
  - 不支持：任务内非 sleep 阻塞内建让出 GIL、UI 回调宿主触发等（process/ffi 模块的 Windows 实现已支持）

选项：
  -o, --output <文件>   输出可执行文件名（默认取脚本名）
  --emit-go <文件>      同时把生成的 Go 源码写出来（调试用）
  --target, -t <os> [架构]  交叉编译目标，如 linux/amd64、windows arm64、darwin/arm64
                         （默认当前宿主平台；支持 linux/windows/darwin/android，架构 amd64/arm64/386）
  --no-download         禁用自动下载 Go 工具链（只使用已有 Go）
  -h, --help            显示这段帮助

Go 工具链查找顺序：CHPP_GO 显式指定 > ~/.chronos/toolchains/go1.23.5 受管缓存 >
系统 PATH / GOROOT 中的 go > 自动下载官方 Go 1.23.5 到 ~/.chronos/toolchains/（SHA-256 校验）。
因此无需预装 Go；也可用 CHPP_TOOLCHAINS_DIR 覆盖受管目录，或用 --no-download 禁用自动下载。
`

// aotError 带行号的编译错误
type aotError struct {
	line int
	msg  string
}

func (e *aotError) Error() string {
	if e.line > 0 {
		return fmt.Sprintf("line %d: %s", e.line, e.msg)
	}
	return e.msg
}

// cmdAOT 实现 chpp aot：把 .chpp 的一个子集编译成 Go 源码，再 go build 成原生可执行文件。
const aotUsageEn = `Usage: chpp aot <file.chpp> [-o output] [--emit-go file.go] [--target <os> [arch]] [--no-download]

AOT-transpile a Chronospp script to Go and build a native executable.

Options:
  -o, --output <file>       Output executable path (default: script name)
  --emit-go <file>          Also write the generated Go source
  --target, -t <os> [arch]  Cross-compile target, e.g. linux/amd64, windows arm64, darwin/arm64
                            Supported OS: linux/windows/darwin/android; arch: amd64/arm64/386
  --no-download             Do not download the managed Go toolchain automatically
  -h, --help                Show this help
`

func cmdAOT(args []string, stdout, stderr io.Writer) int {
	var srcPath, outPath, emitGoPath string
	var targetOS, targetArch string
	noDownload := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-o" || a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: -o requires an output file name")
				return 2
			}
			i++
			outPath = args[i]
		case strings.HasPrefix(a, "-o="):
			outPath = strings.TrimPrefix(a, "-o=")
		case strings.HasPrefix(a, "--output="):
			outPath = strings.TrimPrefix(a, "--output=")
		case a == "--emit-go":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --emit-go requires a file path")
				return 2
			}
			i++
			emitGoPath = args[i]
		case strings.HasPrefix(a, "--emit-go="):
			emitGoPath = strings.TrimPrefix(a, "--emit-go=")
		case a == "--no-download" || a == "--no-auto-download":
			noDownload = true
		case a == "--target" || a == "-t":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --target requires a platform (e.g. linux / windows / darwin)")
				return 2
			}
			i++
			osName, arch, next, ok := targetFromFlagValue(args[i], args, i, stderr)
			if !ok {
				return 2
			}
			targetOS, targetArch, i = osName, arch, next
		case strings.HasPrefix(a, "--target=") || strings.HasPrefix(a, "-t="):
			val := a[strings.Index(a, "=")+1:]
			osName, arch, next, ok := targetFromFlagValue(val, args, i, stderr)
			if !ok {
				return 2
			}
			targetOS, targetArch, i = osName, arch, next
		case a == "-h" || a == "--help":
			if Lang == "zh" {
				fmt.Fprint(stdout, aotUsage)
			} else {
				fmt.Fprint(stdout, aotUsageEn)
			}
			return 0
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "error: unknown option %s\n", a)
			return 2
		default:
			if srcPath != "" {
				fmt.Fprintln(stderr, "error: only one input file is allowed")
				return 2
			}
			srcPath = a
		}
	}
	if srcPath == "" {
		fmt.Fprintln(stderr, "error: missing input file (usage: chpp aot <file.chpp> [-o output] [--emit-go file.go])")
		return 2
	}
	targetOS, targetArch, terr := resolveBuildTarget(targetOS, targetArch)
	if terr != nil {
		fmt.Fprintf(stderr, "error: %v\n", terr)
		return 2
	}

	src, err := os.ReadFile(srcPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: failed to read %s: %v\n", srcPath, err)
		return 1
	}
	l := lexer.New(string(src))
	p := parser.New(l)
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintf(stderr, "Syntax error: %s\n", e)
		}
		fmt.Fprintf(stderr, "error: %s has %d syntax error(s); aborting\n", srcPath, len(errs))
		return 1
	}

	goSrc, err := aotCompileDir(prog, filepath.Dir(srcPath))
	if err != nil {
		fmt.Fprintf(stderr, "AOT compilation failed: %v\n", err)
		return 1
	}

	if emitGoPath != "" {
		if err := os.WriteFile(emitGoPath, []byte(goSrc), 0o644); err != nil {
			fmt.Fprintf(stderr, "error: failed to write generated Go source: %v\n", err)
			return 1
		}
	}

	goBin, err := ensureGoToolchain(stderr, !noDownload)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	if outPath == "" {
		base := filepath.Base(srcPath)
		base = strings.TrimSuffix(base, filepath.Ext(base))
		if base == "" {
			base = "a.out"
		}
		if targetOS == "windows" && !strings.HasSuffix(strings.ToLower(base), ".exe") {
			base += ".exe"
		}
		outPath = base
	}
	absOut, err := filepath.Abs(outPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	tmpDir, err := os.MkdirTemp("", "chpp-aot-*")
	if err != nil {
		fmt.Fprintf(stderr, "error: failed to create temp directory: %v\n", err)
		return 1
	}
	defer os.RemoveAll(tmpDir)
	if err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(goSrc), 0o644); err != nil {
		fmt.Fprintf(stderr, "error: failed to write temporary source: %v\n", err)
		return 1
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "aot_ffi_windows.go"), []byte(aotFfiWindowsSrc), 0o644); err != nil {
		fmt.Fprintf(stderr, "error: failed to write aot_ffi_windows.go: %v\n", err)
		return 1
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "aot_ffi_unix.go"), []byte(aotFfiUnixSrc), 0o644); err != nil {
		fmt.Fprintf(stderr, "error: failed to write aot_ffi_unix.go: %v\n", err)
		return 1
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "aot_ffi_other.go"), []byte(aotFfiOtherSrc), 0o644); err != nil {
		fmt.Fprintf(stderr, "error: failed to write aot_ffi_other.go: %v\n", err)
		return 1
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "aot_process_windows.go"), []byte(aotProcessWindowsSrc), 0o644); err != nil {
		fmt.Fprintf(stderr, "error: failed to write aot_process_windows.go: %v\n", err)
		return 1
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "aot_process_linux.go"), []byte(aotProcessLinuxSrc), 0o644); err != nil {
		fmt.Fprintf(stderr, "error: failed to write aot_process_linux.go: %v\n", err)
		return 1
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "aot_process_other.go"), []byte(aotProcessOtherSrc), 0o644); err != nil {
		fmt.Fprintf(stderr, "error: failed to write aot_process_other.go: %v\n", err)
		return 1
	}
	goModSrc := "module chpp_aot_main\n\ngo 1.21\n"
	if targetOS == "linux" || targetOS == "darwin" {
		goModSrc = "module chpp_aot_main\n\ngo 1.21\n\nrequire github.com/ebitengine/purego v0.8.3\n"
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goModSrc), 0o644); err != nil {
		fmt.Fprintf(stderr, "error: failed to write go.mod: %v\n", err)
		return 1
	}
	if targetOS == "linux" || targetOS == "darwin" {
		goSumSrc := "github.com/ebitengine/purego v0.8.3 h1:K+0AjQp63JEZTEMZiwsI9g0+hAMNohwUOtY0RPGexmc=\ngithub.com/ebitengine/purego v0.8.3/go.mod h1:iIjxzd6CiRiOG0UyXP+V1+jWqUXVjPKLAI0mRfJZTmQ=\n"
		if err := os.WriteFile(filepath.Join(tmpDir, "go.sum"), []byte(goSumSrc), 0o644); err != nil {
			fmt.Fprintf(stderr, "error: failed to write go.sum: %v\n", err)
			return 1
		}
	}

	cmd := exec.Command(goBin, "build", "-trimpath", "-o", absOut, ".")
	cmd.Dir = tmpDir
	cmd.Env = append(os.Environ(), "GOOS="+targetOS, "GOARCH="+targetArch)
	if targetOS != runtime.GOOS || targetArch != runtime.GOARCH {
		cmd.Env = append(cmd.Env, "CGO_ENABLED=0")
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(stderr, "error: go build failed: %v\n%s\n", err, string(out))
		return 1
	}

	var size int64
	if st, err := os.Stat(absOut); err == nil {
		size = st.Size()
	}
	fmt.Fprintf(stdout, "✓ Compilation complete: %s (%d bytes, target %s/%s)\n", outPath, size, targetOS, targetArch)
	fmt.Fprintln(stdout, "  Native executable; no chpp interpreter required at runtime.")
	return 0
}

// findGoTool 在 PATH / GOROOT / 编译时 GOROOT 里找 go 工具链。
func findGoTool() string {
	if p, err := exec.LookPath("go"); err == nil {
		return p
	}
	try := func(goroot string) string {
		if goroot == "" {
			return ""
		}
		cand := filepath.Join(goroot, "bin", "go")
		if runtime.GOOS == "windows" {
			cand += ".exe"
		}
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
		return ""
	}
	if p := try(os.Getenv("GOROOT")); p != "" {
		return p
	}
	if p := try(runtime.GOROOT()); p != "" {
		return p
	}
	return ""
}

// ============================================================
// AOT 编译器
// ============================================================

// aotFlow 描述一个「控制流闭包」上下文（try 体 / catch 体 / finally 体）：
// 闭包内的 return/break/continue 若目标是闭包外的函数/循环，就通过 ctrl 变量带出去。
type aotFlow struct {
	kind     string // "try" / "catch" / "finally"
	loopBase int    // 进入闭包时的循环深度
	ctrlKind string // try/catch：1=return 2=break 3=continue 的 Go 变量名
	ctrlVal  string // try/catch：return 值的 Go 变量名
}

type aotGen struct {
	funcs      map[string]*ast.FunctionLiteral
	funcGo     map[string]string
	funcVal    map[string]string
	topStmts   map[ast.Statement]bool
	scopes     []map[string]string
	envs       []map[string]string
	travs      []map[string]bool
	varTypes   []map[string]string
	envStack   []string
	thisStack  []string
	superStack []string
	mainEnv    string
	fresh      int
	out        strings.Builder
	indent     int
	loopDepth  int
	flows      []*aotFlow
	retStack   []aotRetInfo
	// 顶层函数重载：函数名 → 有类型标注的定义（同签名后者覆盖前者，定义顺序）
	overloads map[string][]*ast.FunctionLiteral
	// 每个顶层函数的 Go 函数名（含非普通绑定的重载候选）
	overGo map[*ast.FunctionLiteral]string
	// 函数名 → 重载分派函数 Go 名
	overDisp map[string]string
	// 当前正在生成的函数 env 的局部重载函数名（按函数嵌套栈）
	localOver []aotLocalOver
	// match 表达式分支里的 return/break/continue 以值对象形式返回（对齐解释器 ReturnValue/Break/Continue 对象）
	matchBranch   int
	matchLoopBase int
	// 顶层 let/const 变量与顶层函数同名的名字（运行时按 env 动态绑定解析）
	dualNames map[string]bool
	// 每个顶层函数定义对应的 Go 变量（保存该定义的函数值闭包，用于运行时普通绑定/重载表登记）
	topDefVals map[*ast.FunctionLiteral]string
	// 简单顶层函数：唯一无类型标注定义且不与顶层 let/const 同名 → 直调快路径
	topSimple map[string]*ast.FunctionLiteral
	// 简单顶层函数的直调包装 Go 名与定义标志 Go 名
	topFast     map[string]string
	topDefFlags map[string]string
	// 扫描期收集的普通赋值（=）标识符目标名；由各作用域扫描后决定是否作为隐式创建变量
	scannedAssigns []string
	// 未声明直接赋值隐式创建的变量（按生成的 Go 变量名登记）：读取走 env 活绑定，赋值时若无绑定则创建
	implicitGo map[string]bool
	// 局部 let/const/import 声明（按生成的 Go 变量名登记）：runtime 声明标志 Go 名
	// 读取/赋值时先看标志：未执行声明则沿 env.parent 作用域链回退（对齐解释器按语句顺序绑定）
	localDefFlags map[string]string
	// 源码任意位置被赋值（= 或复合赋值）的顶层函数名：禁用简单函数直调快路径，走普通绑定/重载表
	assignedFuncs map[string]bool
	// 本地模块编译：生成名统一加前缀、按模块文件目录解析相对 import、共享 importer
	namePrefix string
	baseDir    string
	importer   *aotModuleImporter
}

// isDualGlobal 判断当前引用的 name 是否是「顶层 let 同名函数」的全局变量（本地遮蔽不算）。
func (g *aotGen) isDualGlobal(name string) bool {
	if !g.dualNames[name] {
		return false
	}
	gv, ok := g.scopes[0][name]
	if !ok {
		return false
	}
	cur, ok2 := g.lookupVar(name)
	return ok2 && cur == gv
}

// isTopGlobalVar 判断 goVar 是否就是顶层作用域里 name 的全局变量槽。
func (g *aotGen) isTopGlobalVar(name, goVar string) bool {
	if len(g.scopes) == 0 {
		return false
	}
	gv, ok := g.scopes[0][name]
	return ok && gv == goVar
}

// aotLocalOver 记录一个函数 env（envGo）里那些作为命名函数语句定义、带类型标注参数的重载名。
type aotLocalOver struct {
	env   string
	names map[string]bool
}

// aotRetInfo 记录当前所在函数的返回类型标注，用于在 return 出口做检查/隐式转换。
type aotRetInfo struct {
	typ  string
	name string
}

// capture 临时把输出切到独立 buffer，用于生成需要多行代码的表达式（如 match 表达式）。
func (g *aotGen) capture(fn func() error) (string, error) {
	savedOut := g.out
	savedIndent := g.indent
	g.out = strings.Builder{}
	g.indent = 1
	err := fn()
	out := g.out.String()
	g.out = savedOut
	g.indent = savedIndent
	return out, err
}

func (g *aotGen) line(format string, args ...any) {
	for i := 0; i < g.indent; i++ {
		g.out.WriteString("\t")
	}
	fmt.Fprintf(&g.out, format, args...)
	g.out.WriteString("\n")
}

func (g *aotGen) newName(prefix string) string {
	g.fresh++
	return fmt.Sprintf("%s%s%d", g.namePrefix, prefix, g.fresh)
}

func (g *aotGen) pushScope() {
	g.scopes = append(g.scopes, map[string]string{})
	g.envs = append(g.envs, map[string]string{})
	g.travs = append(g.travs, map[string]bool{})
	g.varTypes = append(g.varTypes, map[string]string{})
}

func (g *aotGen) popScope() {
	g.scopes = g.scopes[:len(g.scopes)-1]
	g.envs = g.envs[:len(g.envs)-1]
	g.travs = g.travs[:len(g.travs)-1]
	g.varTypes = g.varTypes[:len(g.varTypes)-1]
}

// setVarType 在当前作用域记录变量的声明类型（空串表示无类型标注，同时遮蔽外层同名变量类型）。
func (g *aotGen) setVarType(name, typ string) {
	if len(g.varTypes) > 0 {
		g.varTypes[len(g.varTypes)-1][name] = typ
	}
}

// lookupVarType 由内向外查变量声明类型，对齐 Environment.GetVarType（findScope 只认定义的最近作用域）。
func (g *aotGen) lookupVarType(name string) string {
	for i := len(g.varTypes) - 1; i >= 0; i-- {
		if t, ok := g.varTypes[i][name]; ok {
			return t
		}
	}
	return ""
}

func (g *aotGen) currentScope() map[string]string {
	return g.scopes[len(g.scopes)-1]
}

func (g *aotGen) lookupVar(name string) (string, bool) {
	for i := len(g.scopes) - 1; i >= 0; i-- {
		if v, ok := g.scopes[i][name]; ok {
			return v, true
		}
	}
	return "", false
}

// currentEnv 返回当前词法位置对应的运行时 env 变量名（用于 mark/restore/define）。
func (g *aotGen) currentEnv() string {
	if len(g.envStack) == 0 {
		return g.mainEnv
	}
	return g.envStack[len(g.envStack)-1]
}

// setVar 登记变量：Go 变量名 + 所属 env + 清除 traveller 标记。
func (g *aotGen) setVar(name, goVar string) {
	g.currentScope()[name] = goVar
	g.envs[len(g.envs)-1][name] = g.currentEnv()
	delete(g.travs[len(g.travs)-1], name)
}

// envOwner 返回声明该变量的 env 变量名（静态决定，对齐解释器的 findScope）。
func (g *aotGen) envOwner(name string) string {
	for i := len(g.scopes) - 1; i >= 0; i-- {
		if _, ok := g.scopes[i][name]; ok {
			if e := g.envs[i][name]; e != "" {
				return e
			}
			return g.mainEnv
		}
	}
	return g.mainEnv
}

// isTrav 判断标识符当前绑定是否为 traveller 变量。
func (g *aotGen) isTrav(name string) bool {
	for i := len(g.scopes) - 1; i >= 0; i-- {
		if _, ok := g.scopes[i][name]; ok {
			return g.travs[i][name]
		}
	}
	return false
}

// markTravellers 预标记当前环境里的 traveller 声明（含 if/while/match/try 同一 env 内的）。
func (g *aotGen) markTravellers(stmts []ast.Statement) {
	if len(g.travs) == 0 {
		return
	}
	cur := g.travs[len(g.travs)-1]
	for _, s := range stmts {
		switch st := s.(type) {
		case *ast.LetStatement:
			if st.IsTraveller && st.Name != nil {
				cur[st.Name.Value] = true
			}
		case *ast.ExpressionStatement:
			if st.Expression == nil {
				continue
			}
			switch e := st.Expression.(type) {
			case *ast.IfExpression:
				if e.Consequence != nil {
					g.markTravellers(e.Consequence.Statements)
				}
				if e.Alternative != nil {
					g.markTravellers(e.Alternative.Statements)
				}
			case *ast.WhileExpression:
				if e.Body != nil {
					g.markTravellers(e.Body.Statements)
				}
				if e.Alternative != nil {
					g.markTravellers(e.Alternative.Statements)
				}
			case *ast.ForExpression:
				if e.Alternative != nil {
					g.markTravellers(e.Alternative.Statements)
				}
			case *ast.MatchExpression:
				for _, c := range e.Cases {
					if c.Body != nil {
						g.markTravellers(c.Body.Statements)
					}
				}
				if e.Default != nil {
					g.markTravellers(e.Default.Statements)
				}
			}
		case *ast.TryStatement:
			if st.Body != nil {
				g.markTravellers(st.Body.Statements)
			}
			if st.FinallyBody != nil {
				g.markTravellers(st.FinallyBody.Statements)
			}
		case *ast.TransactionStatement:
			if st.Body != nil {
				g.markTravellers(st.Body.Statements)
			}
		}
	}
}

func (g *aotGen) defineVar(name string) string {
	n := g.newName("v")
	g.setVar(name, n)
	return n
}

// markLocalDefined 在执行局部 let/const/import/命名函数声明语句后，打开该变量的运行时声明标志。
func (g *aotGen) markLocalDefined(goVar string) {
	if fl, ok := g.localDefFlags[goVar]; ok {
		g.line("%s = true", fl)
	}
}

// scanEnvDecls 收集当前环境（同一 env 作用域）用 let/const/for-else 声明的名字。
// 注意：for 循环体有自己的 loopEnv，所以不进入它的 Body；
// 而 if/while 块用的是同一个 env，需要进入。
func (g *aotGen) scanEnvDecls(stmts []ast.Statement, add func(name string) error) error {
	for _, s := range stmts {
		switch st := s.(type) {
		case *ast.LetStatement:
			if st.Name != nil {
				if err := add(st.Name.Value); err != nil {
					return err
				}
			}
			if st.Value != nil {
				if err := g.scanNamedFuncLits(st.Value, add); err != nil {
					return err
				}
			}
		case *ast.ReturnStatement:
			if st.ReturnValue != nil {
				if err := g.scanNamedFuncLits(st.ReturnValue, add); err != nil {
					return err
				}
			}
		case *ast.ThrowStatement:
			if st.Value != nil {
				if err := g.scanNamedFuncLits(st.Value, add); err != nil {
					return err
				}
			}
		case *ast.ConstStatement:
			if st.Name != nil {
				if err := add(st.Name.Value); err != nil {
					return err
				}
			}
			if st.Value != nil {
				if err := g.scanNamedFuncLits(st.Value, add); err != nil {
					return err
				}
			}
		case *ast.ExpressionStatement:
			if fl, ok := st.Expression.(*ast.FunctionLiteral); ok {
				// 嵌套命名函数声明在当前 env 绑定名字；顶层命名函数由 aotCompile 单独收集。
				if g.topStmts[st] || fl.Name == "" {
					continue
				}
				if err := add(fl.Name); err != nil {
					return err
				}
				continue
			}
			if err := g.scanEnvExpr(st.Expression, add); err != nil {
				return err
			}
		case *ast.ImportStatement:
			if st.Module != nil {
				if err := add(aotImportBindName(st)); err != nil {
					return err
				}
			}
		case *ast.ExportStatement:
			// export <表达式>：解释器 evalExportStatement 就是 Eval(Value)；
			// 命名函数字面量会在当前 env 定义名字（对齐 evalFunctionLiteral）
			if st.Value != nil {
				if err := g.scanNamedFuncLits(st.Value, add); err != nil {
					return err
				}
			}
		case *ast.TryStatement:
			// try 体与 finally 在外部 env 执行；catch 体有独立 catchEnv，不在这里收集
			if st.Body != nil {
				if err := g.scanEnvDecls(st.Body.Statements, add); err != nil {
					return err
				}
			}
			if st.FinallyBody != nil {
				if err := g.scanEnvDecls(st.FinallyBody.Statements, add); err != nil {
					return err
				}
			}
		case *ast.TransactionStatement:
			// transaction 体在外部 env 执行，声明的变量归当前 env
			if st.Body != nil {
				if err := g.scanEnvDecls(st.Body.Statements, add); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (g *aotGen) scanEnvExpr(e ast.Expression, add func(name string) error) error {
	switch x := e.(type) {
	case *ast.IfExpression:
		if x.Consequence != nil {
			if err := g.scanEnvDecls(x.Consequence.Statements, add); err != nil {
				return err
			}
		}
		if x.Alternative != nil {
			if err := g.scanEnvDecls(x.Alternative.Statements, add); err != nil {
				return err
			}
		}
	case *ast.WhileExpression:
		if x.Body != nil {
			if err := g.scanEnvDecls(x.Body.Statements, add); err != nil {
				return err
			}
		}
		if x.Alternative != nil {
			if err := g.scanEnvDecls(x.Alternative.Statements, add); err != nil {
				return err
			}
		}
	case *ast.ForExpression:
		// for 循环体是独立的 loopEnv，不进入；else 在外部 env 执行，需要进入
		if x.Alternative != nil {
			if err := g.scanEnvDecls(x.Alternative.Statements, add); err != nil {
				return err
			}
		}
	case *ast.MatchExpression:
		// match 的 case/default 体在外部 env 执行，声明归当前 env
		for _, c := range x.Cases {
			if c.Body != nil {
				if err := g.scanEnvDecls(c.Body.Statements, add); err != nil {
					return err
				}
			}
		}
		if x.Default != nil {
			if err := g.scanEnvDecls(x.Default.Statements, add); err != nil {
				return err
			}
		}
	case *ast.ClassLiteral:
		if x.Name != nil {
			if err := add(x.Name.Value); err != nil {
				return err
			}
		}
	case *ast.InterfaceLiteral:
		if x.Name != nil {
			if err := add(x.Name.Value); err != nil {
				return err
			}
		}
	}
	return g.scanNamedFuncLits(e, add)
}

// scanNamedFuncLits 在当前 env 里登记「函数表达式」位置的命名函数（对齐 evalFunctionLiteral：
// 求值 `fn g(...) {...}` 时会在当前 env 定义 g）。不进入 ForExpression.Body（循环体是独立 loopEnv）
// 也不进入 FunctionLiteral 的函数体（函数体有自己的 env，生成时单独扫描）。
func (g *aotGen) scanNamedFuncLits(e ast.Expression, add func(name string) error) error {
	if e == nil {
		return nil
	}
	switch x := e.(type) {
	case *ast.FunctionLiteral:
		if x.Name != "" {
			return add(x.Name)
		}
		return nil
	case *ast.CallExpression:
		if x.Function != nil {
			if err := g.scanNamedFuncLits(x.Function, add); err != nil {
				return err
			}
		}
		for _, a := range x.Arguments {
			if err := g.scanNamedFuncLits(a, add); err != nil {
				return err
			}
		}
		if x.Alternative != nil {
			return g.scanEnvDecls(x.Alternative.Statements, add)
		}
	case *ast.InfixExpression:
		if err := g.scanNamedFuncLits(x.Left, add); err != nil {
			return err
		}
		return g.scanNamedFuncLits(x.Right, add)
	case *ast.PrefixExpression:
		return g.scanNamedFuncLits(x.Right, add)
	case *ast.PostfixExpression:
		return g.scanNamedFuncLits(x.Operand, add)
	case *ast.IndexExpression:
		if err := g.scanNamedFuncLits(x.Left, add); err != nil {
			return err
		}
		if err := g.scanNamedFuncLits(x.Index, add); err != nil {
			return err
		}
		if x.Upper != nil {
			return g.scanNamedFuncLits(x.Upper, add)
		}
	case *ast.ArrayLiteral:
		for _, el := range x.Elements {
			if err := g.scanNamedFuncLits(el, add); err != nil {
				return err
			}
		}
	case *ast.HashLiteral:
		for k, v := range x.Pairs {
			if err := g.scanNamedFuncLits(k, add); err != nil {
				return err
			}
			if err := g.scanNamedFuncLits(v, add); err != nil {
				return err
			}
		}
	case *ast.MethodCallExpression:
		if err := g.scanNamedFuncLits(x.Object, add); err != nil {
			return err
		}
		for _, a := range x.Arguments {
			if err := g.scanNamedFuncLits(a, add); err != nil {
				return err
			}
		}
	case *ast.PropertyExpression:
		return g.scanNamedFuncLits(x.Object, add)
	case *ast.AssignExpression:
		if x.Token.Type == token.ASSIGN {
			if id, ok := x.Left.(*ast.Identifier); ok {
				g.scannedAssigns = append(g.scannedAssigns, id.Value)
			}
		}
		if err := g.scanNamedFuncLits(x.Left, add); err != nil {
			return err
		}
		return g.scanNamedFuncLits(x.Value, add)
	case *ast.IfExpression:
		if x.Condition != nil {
			if err := g.scanNamedFuncLits(x.Condition, add); err != nil {
				return err
			}
		}
		if x.Consequence != nil {
			if err := g.scanEnvDecls(x.Consequence.Statements, add); err != nil {
				return err
			}
		}
		if x.Alternative != nil {
			return g.scanEnvDecls(x.Alternative.Statements, add)
		}
	case *ast.WhileExpression:
		if x.Condition != nil {
			if err := g.scanNamedFuncLits(x.Condition, add); err != nil {
				return err
			}
		}
		if x.Body != nil {
			if err := g.scanEnvDecls(x.Body.Statements, add); err != nil {
				return err
			}
		}
		if x.Alternative != nil {
			return g.scanEnvDecls(x.Alternative.Statements, add)
		}
	case *ast.ForExpression:
		if x.Iterable != nil {
			if err := g.scanNamedFuncLits(x.Iterable, add); err != nil {
				return err
			}
		}
		if x.Alternative != nil {
			return g.scanEnvDecls(x.Alternative.Statements, add)
		}
	case *ast.MatchExpression:
		if x.Value != nil {
			if err := g.scanNamedFuncLits(x.Value, add); err != nil {
				return err
			}
		}
		for _, c := range x.Cases {
			if c.Condition != nil {
				if err := g.scanNamedFuncLits(c.Condition, add); err != nil {
					return err
				}
			}
			if c.Body != nil {
				if err := g.scanEnvDecls(c.Body.Statements, add); err != nil {
					return err
				}
			}
		}
		if x.Default != nil {
			return g.scanEnvDecls(x.Default.Statements, add)
		}
	case *ast.ClassLiteral:
		// 表达式位置的 class/interface 在求值时 env.Define 名字并返回类/接口值
		// （对齐 evalClassLiteral / evalInterfaceLiteral）。
		if x.Name != nil {
			if err := add(x.Name.Value); err != nil {
				return err
			}
		}
		if x.SuperClass != nil {
			if err := g.scanNamedFuncLits(x.SuperClass, add); err != nil {
				return err
			}
		}
		propNames := make([]string, 0, len(x.Properties))
		for pn := range x.Properties {
			propNames = append(propNames, pn)
		}
		sort.Strings(propNames)
		for _, pn := range propNames {
			if err := g.scanNamedFuncLits(x.Properties[pn], add); err != nil {
				return err
			}
		}
	case *ast.InterfaceLiteral:
		if x.Name != nil {
			return add(x.Name.Value)
		}
	}
	return nil
}

// aotCompile 把 AST 转成 Go 源码。
func aotCompile(prog *ast.Program) (string, error) {
	return aotCompileDir(prog, "")
}

func newAotGen(namePrefix, mainEnv, baseDir string, imp *aotModuleImporter) *aotGen {
	return &aotGen{
		namePrefix:    namePrefix,
		funcs:         make(map[string]*ast.FunctionLiteral),
		funcGo:        make(map[string]string),
		funcVal:       make(map[string]string),
		overloads:     make(map[string][]*ast.FunctionLiteral),
		overGo:        make(map[*ast.FunctionLiteral]string),
		overDisp:      make(map[string]string),
		dualNames:     make(map[string]bool),
		topDefVals:    make(map[*ast.FunctionLiteral]string),
		topSimple:     make(map[string]*ast.FunctionLiteral),
		topFast:       make(map[string]string),
		topDefFlags:   make(map[string]string),
		implicitGo:    make(map[string]bool),
		localDefFlags: make(map[string]string),
		assignedFuncs: make(map[string]bool),
		topStmts:      make(map[ast.Statement]bool),
		mainEnv:       mainEnv,
		envStack:      []string{mainEnv},
		baseDir:       baseDir,
		importer:      imp,
	}
}

// collectAssignedFuncs 递归遍历 AST（含函数体/闭包/类等），记录被赋值的顶层函数名。
// 使用反射只遍历已导出字段，避免手写覆盖全部 AST 节点类型。
func collectAssignedFuncs(v any, funcs map[string]*ast.FunctionLiteral, out map[string]bool) {
	collectAssignedValue(reflect.ValueOf(v), funcs, out)
}

func collectAssignedValue(v reflect.Value, funcs map[string]*ast.FunctionLiteral, out map[string]bool) {
	if !v.IsValid() {
		return
	}
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return
		}
		collectAssignedValue(v.Elem(), funcs, out)
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		if v.CanInterface() {
			if ae, ok := v.Interface().(*ast.AssignExpression); ok {
				if id, ok := ae.Left.(*ast.Identifier); ok {
					if funcs[id.Value] != nil {
						out[id.Value] = true
					}
				}
			}
			if pe, ok := v.Interface().(*ast.PostfixExpression); ok {
				if id, ok := pe.Operand.(*ast.Identifier); ok && funcs[id.Value] != nil {
					out[id.Value] = true
				}
			}
			if pe, ok := v.Interface().(*ast.PrefixExpression); ok && (pe.Operator == "++" || pe.Operator == "--") {
				if id, ok := pe.Right.(*ast.Identifier); ok && funcs[id.Value] != nil {
					out[id.Value] = true
				}
			}
			// 取顶层函数地址后可能通过 *p = ... 改写该函数绑定，关闭静态直调快路径。
			if pe, ok := v.Interface().(*ast.PrefixExpression); ok && pe.Operator == "&" {
				if id, ok := pe.Right.(*ast.Identifier); ok && funcs[id.Value] != nil {
					out[id.Value] = true
				}
			}
		}
		collectAssignedValue(v.Elem(), funcs, out)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).PkgPath != "" {
				continue
			}
			collectAssignedValue(v.Field(i), funcs, out)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			collectAssignedValue(v.Index(i), funcs, out)
		}
	}
}

func aotCompileDir(prog *ast.Program, baseDir string) (string, error) {
	imp := newAotImporter()
	g := newAotGen("", "aotMainEnv", baseDir, imp)
	for _, st := range prog.Statements {
		g.topStmts[st] = true
	}
	prelude, err := g.prepareTopLevel(prog)
	if err != nil {
		return "", err
	}

	// 4) 生成 main
	g.line("func main() {")
	g.indent++
	g.line("defer aotTopRecover()")
	g.line("var _res any = nil")
	g.line("_ = _res")
	if err := g.emitStmts(prog.Statements, false, true); err != nil {
		return "", err
	}
	g.indent--
	g.line("}")

	// 5) 拼完整文件
	var out strings.Builder
	out.WriteString("// Code generated by chpp aot. DO NOT EDIT.\n")
	out.WriteString("package main\n\n")
	out.WriteString("import (\n\t\"bufio\"\n\t\"bytes\"\n\t\"crypto/hmac\"\n\t\"crypto/md5\"\n\tcrand \"crypto/rand\"\n\t\"crypto/sha1\"\n\t\"crypto/sha256\"\n\t\"crypto/sha512\"\n\t\"crypto/tls\"\n\t\"encoding/base64\"\n\t\"encoding/hex\"\n\t\"encoding/json\"\n\t\"fmt\"\n\t\"io\"\n\t\"math\"\n\t\"math/big\"\n\t\"math/rand\"\n\t\"net/http\"\n\t\"net/url\"\n\t\"os\"\n\t\"os/exec\"\n\t\"path/filepath\"\n\t\"sort\"\n\t\"strconv\"\n\t\"strings\"\n\t\"sync\"\n\t\"sync/atomic\"\n\t\"time\"\n\t\"unicode/utf8\"\n\t\"unsafe\"\n)\n\n")
	out.WriteString(aotRuntimeSrc)
	out.WriteString(prelude)
	out.WriteString(imp.extra.String())
	out.WriteString(g.out.String())
	return out.String(), nil
}

// prepareTopLevel 收集顶层命名函数（含重载）与全局变量、生成所有函数体，
// 返回文件级声明前置代码（env 变量、全局变量、顶层函数值）。主程序与本地模块共用。
func (g *aotGen) prepareTopLevel(prog *ast.Program) (string, error) {
	// 1) 收集顶层命名函数（支持函数重载：对齐 evalFunctionLiteral 的 DefineOverload 语义）
	type topFnDef struct {
		fl       *ast.FunctionLiteral
		hasTyped bool
		sig      string
	}
	defsByName := make(map[string][]*topFnDef)
	var fnOrder []string
	for _, st := range prog.Statements {
		es, ok := st.(*ast.ExpressionStatement)
		if !ok {
			continue
		}
		fl, ok := es.Expression.(*ast.FunctionLiteral)
		if !ok || fl.Name == "" {
			continue
		}
		// 解释器忽略函数的泛型参数（TypeParams 不参与求值）；参数类型标注/返回类型标注在函数入口与出口处理
		hasTyped := false
		sigParts := make([]string, len(fl.Parameters))
		for i, p := range fl.Parameters {
			if p.TypeHint != "" {
				hasTyped = true
				sigParts[i] = p.TypeHint
			} else {
				sigParts[i] = "any"
			}
		}
		if _, exists := defsByName[fl.Name]; !exists {
			fnOrder = append(fnOrder, fl.Name)
		}
		defsByName[fl.Name] = append(defsByName[fl.Name], &topFnDef{fl: fl, hasTyped: hasTyped, sig: strings.Join(sigParts, ",")})
	}
	for _, name := range fnOrder {
		defs := defsByName[name]
		// 普通绑定（env.store）：最后一次无类型标注的定义；若没有，则最早的有类型标注定义
		var store *ast.FunctionLiteral
		for _, d := range defs {
			if !d.hasTyped {
				store = d.fl
			}
		}
		if store == nil {
			for _, d := range defs {
				if d.hasTyped {
					store = d.fl
					break
				}
			}
		}
		g.funcs[name] = store
		// 重载表：有类型标注的定义按签名登记，同签名后者覆盖前者
		lastIdx := make(map[string]int)
		for i, d := range defs {
			if d.hasTyped {
				lastIdx[d.sig] = i
			}
		}
		var typed []*ast.FunctionLiteral
		for i, d := range defs {
			if d.hasTyped && lastIdx[d.sig] == i {
				typed = append(typed, d.fl)
			}
		}
		if len(typed) > 0 {
			g.overloads[name] = typed
		}
	}
	names := make([]string, 0, len(g.funcs))
	for name := range g.funcs {
		names = append(names, name)
	}
	sort.Strings(names)
	fnIdx := 0
	for _, name := range names {
		g.funcGo[name] = fmt.Sprintf("%saotFn%d", g.namePrefix, fnIdx)
		g.funcVal[name] = fmt.Sprintf("%saotFnVal%d", g.namePrefix, fnIdx)
		fnIdx++
	}
	for _, name := range fnOrder {
		for _, d := range defsByName[name] {
			if d.fl == g.funcs[name] {
				g.overGo[d.fl] = g.funcGo[name]
			} else {
				g.overGo[d.fl] = fmt.Sprintf("%saotFn%d", g.namePrefix, fnIdx)
				fnIdx++
			}
		}
	}
	for _, name := range names {
		if len(g.overloads[name]) > 0 {
			g.overDisp[name] = fmt.Sprintf("%saotDisp%d", g.namePrefix, fnIdx)
			fnIdx++
		}
	}
	// 每个顶层函数定义一个函数值变量（运行时按定义顺序更新普通绑定/重载表）
	dvIdx := 0
	for _, name := range fnOrder {
		for _, d := range defsByName[name] {
			g.topDefVals[d.fl] = fmt.Sprintf("%saotDefVal%d", g.namePrefix, dvIdx)
			dvIdx++
		}
	}

	// 收集源码任意位置（包括函数体/闭包内）给顶层函数名赋值的名字：
	// 这些名字不能用简单函数直调快路径，否则普通绑定被覆盖后仍会调用原函数。
	collectAssignedFuncs(prog.Statements, g.funcs, g.assignedFuncs)

	// 2) 全局（顶层）变量
	g.pushScope()
	var globalNames []string
	seen := map[string]bool{}
	assignStart := len(g.scannedAssigns)
	err := g.scanEnvDecls(prog.Statements, func(name string) error {
		if seen[name] {
			return nil
		}
		if _, isFn := g.funcs[name]; isFn {
			// 顶层变量与顶层函数同名：解释器里是同一个 env 绑定（后定义者覆盖），
			// AOT 里让变量与函数共用该全局变量槽，读/调用时按 env 动态解析。
			// 重载表与普通绑定是分开的：重载函数最多登记 env.overloads，只有名字无普通绑定时才绑定函数值。
			g.dualNames[name] = true
		}
		seen[name] = true
		globalNames = append(globalNames, name)
		return nil
	})
	if err != nil {
		return "", err
	}
	// 未声明直接赋值在当前（顶层）env 隐式创建变量（对齐 evalAssignTarget → env.Set）。
	// 给顶层函数名赋值仍不支持（保持下面的显式编译错误）。
	implicitGlobals := map[string]bool{}
	for _, name := range g.scannedAssigns[assignStart:] {
		if name == "" || seen[name] {
			continue
		}
		if _, isFn := g.funcs[name]; isFn {
			continue
		}
		seen[name] = true
		globalNames = append(globalNames, name)
		implicitGlobals[name] = true
	}
	// 简单顶层函数：唯一无类型标注定义、不与顶层 let/const 同名。
	// 这类函数用「定义标志 + 直调包装」保持快路径，同时前向引用（未执行定义就调用/读取）报 identifier not found，
	// 与解释器按语句顺序定义顶层函数的行为一致。
	sIdx := 0
	for _, name := range names {
		defs := defsByName[name]
		if len(defs) == 1 && !defs[0].hasTyped && !g.dualNames[name] && !g.assignedFuncs[name] {
			g.topSimple[name] = defs[0].fl
			g.topFast[name] = fmt.Sprintf("%saotTopCall%d", g.namePrefix, sIdx)
			g.topDefFlags[name] = fmt.Sprintf("%saotTopDef%d", g.namePrefix, sIdx)
			sIdx++
		}
	}
	globalGo := make([]string, 0, len(globalNames))
	for _, n := range globalNames {
		goVar := g.newName("g")
		g.scopes[0][n] = goVar
		g.envs[0][n] = g.mainEnv
		if implicitGlobals[n] {
			g.implicitGo[goVar] = true
		}
		globalGo = append(globalGo, goVar)
	}
	g.markTravellers(prog.Statements)

	// 3) 生成函数（普通绑定 + 所有重载候选）
	for _, name := range fnOrder {
		for _, d := range defsByName[name] {
			if err := g.genFunction(d.fl); err != nil {
				return "", err
			}
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "\nvar %s = aotNewEnv()\n", g.mainEnv)
	for _, gv := range globalGo {
		fmt.Fprintf(&sb, "var %s any\n", gv)
	}
	// 顶层函数的函数值形式（用作值传递/被变量调用时）
	for _, name := range names {
		fl := g.funcs[name]
		callArgs := make([]string, 0, len(fl.Parameters))
		for i := range fl.Parameters {
			callArgs = append(callArgs, fmt.Sprintf("args[%d]", i))
		}
		fmt.Fprintf(&sb,
			"var %s any = aotNewClosure(%s, func(args ...any) any { aotArity(%s, %d, args...); return %s(%s) })\n",
			g.funcVal[name], strconv.Quote(aotFuncInspect(fl)), strconv.Quote(aotFuncMsgName(fl)),
			len(fl.Parameters), g.funcGo[name], strings.Join(callArgs, ", "))
	}
	// 每个顶层函数定义对应的函数值（运行时普通绑定/重载表登记使用）
	for _, name := range fnOrder {
		for _, d := range defsByName[name] {
			fl := d.fl
			callArgs := make([]string, 0, len(fl.Parameters))
			for i := range fl.Parameters {
				callArgs = append(callArgs, fmt.Sprintf("args[%d]", i))
			}
			fmt.Fprintf(&sb,
				"var %s any = aotNewClosure(%s, func(args ...any) any { aotArity(%s, %d, args...); return %s(%s) })\n",
				g.topDefVals[fl], strconv.Quote(aotFuncInspect(fl)), strconv.Quote(aotFuncMsgName(fl)),
				len(fl.Parameters), g.overGo[fl], strings.Join(callArgs, ", "))
		}
	}
	// 简单顶层函数的定义标志 + 直调包装（核对依赖顺序：未定义前调用会报 identifier not found）
	for _, name := range names {
		fl, ok := g.topSimple[name]
		if !ok {
			continue
		}
		flag, fast := g.topDefFlags[name], g.topFast[name]
		fmt.Fprintf(&sb, "var %s bool\n", flag)
		params := make([]string, 0, len(fl.Parameters))
		pargs := make([]string, 0, len(fl.Parameters))
		for i := range fl.Parameters {
			params = append(params, fmt.Sprintf("p%d any", i))
			pargs = append(pargs, fmt.Sprintf("p%d", i))
		}
		fmt.Fprintf(&sb,
			"func %s(%s) any {\n\tif !%s {\n\t\taotFail(%s)\n\t}\n\treturn %s(%s)\n}\n",
			fast, strings.Join(params, ", "), flag, strconv.Quote("identifier not found: "+name),
			g.funcGo[name], strings.Join(pargs, ", "))
	}
	sb.WriteString("\n")
	return sb.String(), nil
}

// aotImportBindName 计算 import 的绑定名：as 别名优先，否则取模块路径 basename 去掉扩展名。
// ── 本地模块文件（编译期加载 .chpp 模块、内联为包级声明与 init 函数）──

type aotImportedModule struct {
	initFn string
	name   string
	done   bool
}

type aotModuleImporter struct {
	mods  map[string]*aotImportedModule
	extra strings.Builder
	seq   int
	stack []string // 当前正在编译的模块完整路径栈（循环 import 检测）
}

func newAotImporter() *aotModuleImporter {
	return &aotModuleImporter{mods: make(map[string]*aotImportedModule)}
}

// aotResolveLocalModule 对齐 interpreter.resolveModulePathLocal：绝对路径或相对 baseDir，
// 依次尝试 原路径 / +.chpp / +.px / 目录下 index.chpp(index.px)。
func aotResolveLocalModule(modPath, baseDir string) (string, bool) {
	exists := func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && !st.IsDir()
	}
	if filepath.IsAbs(modPath) {
		if exists(modPath) {
			return modPath, true
		}
		for _, ext := range []string{".chpp", ".chpp", ".px"} {
			if exists(modPath + ext) {
				return modPath + ext, true
			}
		}
		return "", false
	}
	dir := baseDir
	if dir == "" {
		dir = "."
	}
	candidates := []string{filepath.Join(dir, modPath)}
	for _, ext := range []string{".chpp", ".chpp", ".px"} {
		candidates = append(candidates,
			filepath.Join(dir, modPath+ext),
			filepath.Join(dir, modPath, "index"+ext),
		)
	}
	for _, c := range candidates {
		if exists(c) {
			return c, true
		}
	}
	return "", false
}

// aotResolvePackageModule 对齐 interpreter.resolveModulePathPackage：
// <HOME>/.chronos/packages/<modPath>：原路径文件 / +.chpp / +.px / 目录 index.chpp(index.px) / manifest.json 的 main。
func aotResolvePackageModule(modPath string) (string, bool) {
	pkgBase := os.Getenv("CHMM_PACKAGES_DIR")
	if pkgBase == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		pkgBase = filepath.Join(home, ".chronos", "packages")
	}
	exists := func(p string) bool {
		st, e := os.Stat(p)
		return e == nil && !st.IsDir()
	}
	pkgDir := filepath.Join(pkgBase, modPath)
	if exists(pkgDir) {
		return pkgDir, true
	}
	for _, ext := range []string{".chpp", ".chpp", ".px"} {
		if exists(pkgDir + ext) {
			return pkgDir + ext, true
		}
		indexPath := filepath.Join(pkgDir, "index"+ext)
		if exists(indexPath) {
			return indexPath, true
		}
	}
	for _, mfName := range []string{"chm.json", "manifest.json"} {
		mfPath := filepath.Join(pkgDir, mfName)
		data, rerr := os.ReadFile(mfPath)
		if rerr != nil {
			continue
		}
		var mf struct {
			Main json.RawMessage `json:"main"`
		}
		if json.Unmarshal(data, &mf) != nil || len(mf.Main) == 0 {
			continue
		}
		var mainRel string
		if err := json.Unmarshal(mf.Main, &mainRel); err != nil {
			var mains []string
			if json.Unmarshal(mf.Main, &mains) != nil || len(mains) == 0 {
				continue
			}
			mainRel = mains[0]
		}
		if mainRel != "" {
			mainPath := filepath.Join(pkgDir, filepath.FromSlash(mainRel))
			if exists(mainPath) {
				return mainPath, true
			}
		}
	}
	return "", false
}

// compileModule 加载并编译一个本地模块文件（modName 为 import 路径的 basename，对齐解释器
// Module.Name = filepath.Base(原 import 字符串)；缓存按 完整路径|modName；递归 import 时检测环）。
// 生成的模块工厂函数（每次调用创建独立 env 与函数闭包）追加到 imp.extra，返回 init 函数名。
func (imp *aotModuleImporter) compileModule(full, modName string) (string, error) {
	key := full + "\x00" + modName
	if m, ok := imp.mods[key]; ok {
		return m.initFn, nil
	}
	for _, s := range imp.stack {
		if s == full {
			return "", &aotError{msg: "circular import detected: " + modName}
		}
	}
	imp.stack = append(imp.stack, full)
	defer func() { imp.stack = imp.stack[:len(imp.stack)-1] }()
	src, err := os.ReadFile(full)
	if err != nil {
		return "", &aotError{msg: "cannot read module " + full + ": " + err.Error()}
	}
	l := lexer.New(string(src))
	p := parser.New(l)
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return "", &aotError{msg: "parse error in module " + full + ": " + errs[0]}
	}
	imp.seq++
	prefix := fmt.Sprintf("m%d_", imp.seq)
	initFn := fmt.Sprintf("aotModInit%d", imp.seq)
	envName := prefix + "aotModEnv"
	mg := newAotGen(prefix, envName, filepath.Dir(full), imp)
	if err := mg.genModuleFactory(prog, modName, initFn); err != nil {
		return "", err
	}
	imp.mods[key] = &aotImportedModule{initFn: initFn, name: modName, done: true}
	imp.extra.WriteString(mg.out.String())
	imp.extra.WriteString("\n")
	return initFn, nil
}

// genModuleFactory 生成一个模块工厂函数：每次调用创建新的模块 env 和全部顶层绑定/函数闭包。
// 对齐解释器 evalImportStatement：每次 import 都在全新 Environment 中重新执行模块，
// 同一模块二次 import（含循环/函数内重复执行 import）时导出函数状态互相独立。
// 模块顶层函数与变量作为工厂函数体内的局部环境（闭包捕获各自的 env），不能写成包级全局变量。
func (g *aotGen) genModuleFactory(prog *ast.Program, modName, initFn string) error {
	envGo := g.newName("__modenv")
	g.mainEnv = envGo
	g.envStack = []string{envGo}
	g.pushScope()
	defer g.popScope()
	g.localOver = append(g.localOver, aotLocalOver{env: envGo, names: g.nestedOverNamesFromStmts(prog.Statements)})
	defer func() { g.localOver = g.localOver[:len(g.localOver)-1] }()

	var localNames []string
	seen := map[string]bool{}
	assignStart := len(g.scannedAssigns)
	addLocal := func(name string) error {
		if _, ok := g.currentScope()[name]; ok {
			return nil
		}
		if seen[name] {
			return nil
		}
		seen[name] = true
		localNames = append(localNames, name)
		return nil
	}
	if err := g.scanEnvDecls(prog.Statements, addLocal); err != nil {
		return err
	}
	implicitLocal := map[string]bool{}
	for _, nm := range g.scannedAssigns[assignStart:] {
		if nm == "" || seen[nm] {
			continue
		}
		if _, ok := g.currentScope()[nm]; ok {
			continue
		}
		if _, ok := g.lookupVar(nm); ok {
			continue
		}
		seen[nm] = true
		localNames = append(localNames, nm)
		implicitLocal[nm] = true
	}
	localGos := make([]string, 0, len(localNames))
	for _, n := range localNames {
		lv := g.defineVar(n)
		if implicitLocal[n] {
			g.implicitGo[lv] = true
		} else {
			g.localDefFlags[lv] = g.newName("__def")
		}
		localGos = append(localGos, lv)
	}
	g.markTravellers(prog.Statements)

	g.line("func %s() any {", initFn)
	g.indent++
	g.line("var _res any = nil")
	g.line("_ = _res")
	g.line("%s := aotNewEnv()", envGo)
	g.line("_ = %s", envGo)
	for _, lv := range localGos {
		g.line("var %s any", lv)
		g.line("_ = %s", lv)
		if fl, ok := g.localDefFlags[lv]; ok {
			g.line("var %s bool", fl)
			g.line("_ = %s", fl)
		}
	}
	// 模块顶层不是函数：保持与原先一致的顶层代码语义（不允许顶层 return，变量声明按语句执行）
	if err := g.emitStmts(prog.Statements, false, false); err != nil {
		return err
	}
	g.line("return &aotLocalModule{name: %s, env: %s}", strconv.Quote(modName), envGo)
	g.indent--
	g.line("}")
	return nil
}
func aotImportBindName(is *ast.ImportStatement) string {
	if is.Alias != nil {
		return is.Alias.Value
	}
	name := is.Module.Value
	if i := strings.LastIndexAny(name, "/\\"); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.LastIndex(name, "."); i > 0 {
		name = name[:i]
	}
	return name
}

// aotImportSupported AOT 目前支持的内置模块
func aotImportSupported(name string) bool {
	switch name {
	case "json", "crypto", "math", "fs", "os", "test", "stream", "requests", "server", "ui", "process", "ffi", "window":
		return true
	}
	return false
}

// aotFuncInspect 生成解释器 Function.Inspect 风格的签名：fn name(a, b) {...}
func aotFuncInspect(fl *ast.FunctionLiteral) string {
	params := make([]string, 0, len(fl.Parameters))
	for _, p := range fl.Parameters {
		params = append(params, p.Value)
	}
	return "fn " + fl.Name + "(" + strings.Join(params, ", ") + ") {...}"
}

// aotFuncMsgName 参数个数错误里的函数名（匿名函数显示为「匿名函数」）。
func aotFuncMsgName(fl *ast.FunctionLiteral) string {
	if fl.Name == "" {
		return "匿名函数"
	}
	return fl.Name
}

func (g *aotGen) genFunction(fl *ast.FunctionLiteral) error {
	goName := g.overGo[fl]
	if goName == "" {
		goName = g.funcGo[fl.Name]
	}
	g.pushScope()
	outerEnv := g.currentEnv()
	envGo := g.newName("__env")
	g.envStack = append(g.envStack, envGo)
	g.retStack = append(g.retStack, aotRetInfo{typ: fl.ReturnType, name: aotFuncMsgName(fl)})
	g.localOver = append(g.localOver, aotLocalOver{env: envGo, names: g.nestedOverNames(fl)})
	savedMatchBranch, savedMatchBase := g.matchBranch, g.matchLoopBase
	g.matchBranch, g.matchLoopBase = 0, 0
	defer func() {
		g.matchBranch, g.matchLoopBase = savedMatchBranch, savedMatchBase
		g.localOver = g.localOver[:len(g.localOver)-1]
		g.retStack = g.retStack[:len(g.retStack)-1]
		g.envStack = g.envStack[:len(g.envStack)-1]
		g.popScope()
	}()

	seenParam := map[string]bool{}
	paramGos := make([]string, 0, len(fl.Parameters))
	for _, p := range fl.Parameters {
		if seenParam[p.Value] {
			return &aotError{line: aotNodeLine(p), msg: "AOT 不支持同名参数: " + p.Value}
		}
		seenParam[p.Value] = true
		goP := g.newName("p")
		g.setVar(p.Value, goP)
		g.setVarType(p.Value, p.TypeHint)
		paramGos = append(paramGos, goP)
	}

	var localNames []string
	seen := map[string]bool{}
	assignStart := len(g.scannedAssigns)
	addLocal := func(name string) error {
		if _, ok := g.currentScope()[name]; ok {
			return nil
		}
		if seen[name] {
			return nil
		}
		seen[name] = true
		localNames = append(localNames, name)
		return nil
	}
	if err := g.scanEnvDecls(fl.Body.Statements, addLocal); err != nil {
		return err
	}
	if fl.Alternative != nil {
		if err := g.scanEnvDecls(fl.Alternative.Statements, addLocal); err != nil {
			return err
		}
	}
	implicitLocal := map[string]bool{}
	for _, nm := range g.scannedAssigns[assignStart:] {
		if nm == "" || seen[nm] {
			continue
		}
		if _, ok := g.currentScope()[nm]; ok {
			continue
		}
		if _, ok := g.lookupVar(nm); ok {
			continue
		}
		if _, isFn := g.funcs[nm]; isFn {
			continue
		}
		seen[nm] = true
		localNames = append(localNames, nm)
		implicitLocal[nm] = true
	}
	localGos := make([]string, 0, len(localNames))
	for _, n := range localNames {
		lv := g.defineVar(n)
		if implicitLocal[n] {
			g.implicitGo[lv] = true
		} else {
			g.localDefFlags[lv] = g.newName("__def")
		}
		localGos = append(localGos, lv)
	}
	g.markTravellers(fl.Body.Statements)
	if fl.Alternative != nil {
		g.markTravellers(fl.Alternative.Statements)
	}

	sigParts := make([]string, 0, len(paramGos))
	for _, pg := range paramGos {
		sigParts = append(sigParts, pg+" any")
	}
	g.line("func %s(%s) any {", goName, strings.Join(sigParts, ", "))
	g.indent++
	g.line("aotPushFrame(%s, %d)", strconv.Quote(aotFuncMsgName(fl)), fl.Body.Token.Line)
	g.line("defer aotPopFrame()")
	g.line("var _res any = nil")
	g.line("_ = _res")
	g.line("%s := aotNewEnv()", envGo)
	g.line("_ = %s", envGo)
	g.line("%s.parent = %s", envGo, outerEnv)
	for i, p := range fl.Parameters {
		if p.TypeHint != "" {
			g.line("%s = aotFuncParamCheck(%s, %s, %s, %d, %s)", paramGos[i], strconv.Quote(p.TypeHint), paramGos[i], strconv.Quote(aotFuncMsgName(fl)), i+1, strconv.Quote(p.Value))
		}
		g.line("aotEnvDefine(%s, %q, &%s, %s)", envGo, p.Value, paramGos[i], strconv.Quote(p.TypeHint))
	}
	for _, lv := range localGos {
		g.line("var %s any", lv)
		g.line("_ = %s", lv)
		if fl, ok := g.localDefFlags[lv]; ok {
			g.line("var %s bool", fl)
			g.line("_ = %s", fl)
		}
	}
	if err := g.emitFuncAlternative(fl); err != nil {
		return err
	}
	if err := g.emitStmts(fl.Body.Statements, true, false); err != nil {
		return err
	}
	g.line("return %s", g.retCheck("_res"))
	g.indent--
	g.line("}")
	return nil
}

// emitFuncAlternative 生成 fn f() {...} else {...} 的 else 分支：
// 它在函数体执行完后运行（含提前 return），返回值不受影响（对应解释器的 defer Eval）。
func (g *aotGen) emitFuncAlternative(fl *ast.FunctionLiteral) error {
	if fl.Alternative == nil {
		return nil
	}
	orig := g.newName("__elseOrig")
	had := g.newName("__elseHad")
	g.line("defer func() {")
	g.indent++
	// 解释器函数 else 的返回值、throw/运行时错误与控制信号都被忽略；函数体自身的错误必须原样保留。
	// 外层 defer 先接住函数体的 panic，内层 defer 吞掉 else 的 aotThrown，最后重新抛出原始 panic。
	g.line("%s := recover()", orig)
	g.line("%s := %s != nil", had, orig)
	g.line("_ = %s", had)
	g.line("func() {")
	g.indent++
	g.line("defer func() {")
	g.indent++
	g.line("if r := recover(); r != nil {")
	g.indent++
	g.line("if _, ok := r.(aotThrown); !ok {")
	g.indent++
	g.line("panic(r)")
	g.indent--
	g.line("}")
	g.indent--
	g.line("}")
	g.indent--
	g.line("}()")
	g.flows = append(g.flows, &aotFlow{kind: "finally", loopBase: g.loopDepth})
	err := g.emitStmts(fl.Alternative.Statements, true, false)
	g.flows = g.flows[:len(g.flows)-1]
	g.indent--
	g.line("}()")
	g.line("if %s {", had)
	g.indent++
	g.line("panic(%s)", orig)
	g.indent--
	g.line("}")
	g.indent--
	g.line("}()")
	return err
}

// emitClosureExpr 把 FunctionLiteral 生成为 aotNewClosure(...) 表达式字符串。
// 匿名函数和嵌套命名函数都走这里；闭包按 Go 词法捕获外层变量（对应解释器的环境引用捕获）。
func (g *aotGen) emitClosureExpr(fl *ast.FunctionLiteral) (string, error) {
	// 解释器忽略函数的泛型参数（FunctionLiteral.TypeParams 不参与求值），AOT 同样忽略；
	// 返回类型标注在 genClosureBody 的 return 出口处理
	body, err := g.capture(func() error {
		if err := g.genClosureBody(fl); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(body), nil
}

func (g *aotGen) genClosureBody(fl *ast.FunctionLiteral) error {
	// 函数体是独立控制流边界：外层 try/循环的 flow 不能影响函数里的 return/break
	savedFlows := g.flows
	savedLoopDepth := g.loopDepth
	g.flows = nil
	g.loopDepth = 0
	defer func() {
		g.flows = savedFlows
		g.loopDepth = savedLoopDepth
	}()
	g.pushScope()
	outerEnv := g.currentEnv()
	envGo := g.newName("__env")
	g.envStack = append(g.envStack, envGo)
	g.retStack = append(g.retStack, aotRetInfo{typ: fl.ReturnType, name: aotFuncMsgName(fl)})
	g.localOver = append(g.localOver, aotLocalOver{env: envGo, names: g.nestedOverNames(fl)})
	savedMatchBranch, savedMatchBase := g.matchBranch, g.matchLoopBase
	g.matchBranch, g.matchLoopBase = 0, 0
	defer func() {
		g.matchBranch, g.matchLoopBase = savedMatchBranch, savedMatchBase
		g.localOver = g.localOver[:len(g.localOver)-1]
		g.retStack = g.retStack[:len(g.retStack)-1]
		g.envStack = g.envStack[:len(g.envStack)-1]
		g.popScope()
	}()
	seenParam := map[string]bool{}
	paramGos := make([]string, 0, len(fl.Parameters))
	for _, p := range fl.Parameters {
		if seenParam[p.Value] {
			return &aotError{line: aotNodeLine(p), msg: "AOT 不支持同名参数: " + p.Value}
		}
		seenParam[p.Value] = true
		goP := g.newName("p")
		g.setVar(p.Value, goP)
		g.setVarType(p.Value, p.TypeHint)
		paramGos = append(paramGos, goP)
	}
	var localNames []string
	seen := map[string]bool{}
	assignStart := len(g.scannedAssigns)
	addLocal := func(name string) error {
		if _, ok := g.currentScope()[name]; ok {
			return nil
		}
		if seen[name] {
			return nil
		}
		seen[name] = true
		localNames = append(localNames, name)
		return nil
	}
	if err := g.scanEnvDecls(fl.Body.Statements, addLocal); err != nil {
		return err
	}
	if fl.Alternative != nil {
		if err := g.scanEnvDecls(fl.Alternative.Statements, addLocal); err != nil {
			return err
		}
	}
	implicitLocal := map[string]bool{}
	for _, nm := range g.scannedAssigns[assignStart:] {
		if nm == "" || seen[nm] {
			continue
		}
		if _, ok := g.currentScope()[nm]; ok {
			continue
		}
		if _, ok := g.lookupVar(nm); ok {
			continue
		}
		if _, isFn := g.funcs[nm]; isFn {
			continue
		}
		seen[nm] = true
		localNames = append(localNames, nm)
		implicitLocal[nm] = true
	}
	localGos := make([]string, 0, len(localNames))
	for _, n := range localNames {
		lv := g.defineVar(n)
		if implicitLocal[n] {
			g.implicitGo[lv] = true
		} else {
			g.localDefFlags[lv] = g.newName("__def")
		}
		localGos = append(localGos, lv)
	}
	g.markTravellers(fl.Body.Statements)
	if fl.Alternative != nil {
		g.markTravellers(fl.Alternative.Statements)
	}

	g.line("aotNewClosure(%s, func(vargs ...any) any {", strconv.Quote(aotFuncInspect(fl)))
	g.indent++
	g.line("aotArity(%s, %d, vargs...)", strconv.Quote(aotFuncMsgName(fl)), len(fl.Parameters))
	g.line("aotPushFrame(%s, %d)", strconv.Quote(aotFuncMsgName(fl)), fl.Body.Token.Line)
	g.line("defer aotPopFrame()")
	g.line("%s := aotNewEnv()", envGo)
	g.line("_ = %s", envGo)
	g.line("%s.parent = %s", envGo, outerEnv)
	for i, pg := range paramGos {
		g.line("%s := vargs[%d]", pg, i)
		if fl.Parameters[i].TypeHint != "" {
			g.line("%s = aotFuncParamCheck(%s, %s, %s, %d, %s)", pg, strconv.Quote(fl.Parameters[i].TypeHint), pg, strconv.Quote(aotFuncMsgName(fl)), i+1, strconv.Quote(fl.Parameters[i].Value))
		}
		g.line("aotEnvDefine(%s, %q, &%s, %s)", envGo, fl.Parameters[i].Value, pg, strconv.Quote(fl.Parameters[i].TypeHint))
	}
	g.line("var _res any = nil")
	g.line("_ = _res")
	for _, lv := range localGos {
		g.line("var %s any", lv)
		g.line("_ = %s", lv)
		if fl, ok := g.localDefFlags[lv]; ok {
			g.line("var %s bool", fl)
			g.line("_ = %s", fl)
		}
	}
	if err := g.emitFuncAlternative(fl); err != nil {
		return err
	}
	if err := g.emitStmts(fl.Body.Statements, true, false); err != nil {
		return err
	}
	g.line("return %s", g.retCheck("_res"))
	g.indent--
	g.line("})")
	return nil
}

// nestedOverNames 收集函数体（同一 env 作用域，递归进入 if/while/try/transaction/match 块，
// 不进入 for 循环体与嵌套函数体）中带类型标注参数的命名函数语句的名字集合。
func (g *aotGen) nestedOverNames(fl *ast.FunctionLiteral) map[string]bool {
	if fl == nil || fl.Body == nil {
		return map[string]bool{}
	}
	return g.nestedOverNamesFromStmts(fl.Body.Statements)
}

// nestedOverNamesFromStmts 收集一组语句（同一 env）里的局部重载函数名。
func (g *aotGen) nestedOverNamesFromStmts(stmts []ast.Statement) map[string]bool {
	names := map[string]bool{}
	g.collectNestedOver(stmts, names)
	return names
}

func (g *aotGen) collectNestedOver(stmts []ast.Statement, names map[string]bool) {
	for _, st := range stmts {
		switch s := st.(type) {
		case *ast.ExpressionStatement:
			if s.Expression == nil {
				continue
			}
			if f, ok := s.Expression.(*ast.FunctionLiteral); ok {
				if f.Name != "" {
					typed := false
					for _, p := range f.Parameters {
						if p.TypeHint != "" {
							typed = true
							break
						}
					}
					if typed {
						names[f.Name] = true
					}
				}
				continue
			}
			g.collectNestedOverExpr(s.Expression, names)
		case *ast.TryStatement:
			if s.Body != nil {
				g.collectNestedOver(s.Body.Statements, names)
			}
			// catch 有独立 catchEnv，不并入当前 env
			if s.FinallyBody != nil {
				g.collectNestedOver(s.FinallyBody.Statements, names)
			}
		case *ast.TransactionStatement:
			if s.Body != nil {
				g.collectNestedOver(s.Body.Statements, names)
			}
		case *ast.LetStatement:
			// 表达式位置的命名函数字面量（let g = fn pick(int x) {...}）也是当前 env 的绑定/重载候选
			g.scanNamedFuncLitsCollect(s.Value, names)
		case *ast.ConstStatement:
			g.scanNamedFuncLitsCollect(s.Value, names)
		case *ast.ReturnStatement:
			g.scanNamedFuncLitsCollect(s.ReturnValue, names)
		case *ast.ThrowStatement:
			g.scanNamedFuncLitsCollect(s.Value, names)
		}
	}
}

// scanNamedFuncLitsCollect 把表达式里命名函数字面量的名字加入 names（忽略错误）。
func (g *aotGen) scanNamedFuncLitsCollect(e ast.Expression, names map[string]bool) {
	if e == nil {
		return
	}
	_ = g.scanNamedFuncLits(e, func(name string) error {
		names[name] = true
		return nil
	})
}

func (g *aotGen) collectNestedOverExpr(e ast.Expression, names map[string]bool) {
	switch x := e.(type) {
	case *ast.IfExpression:
		if x.Consequence != nil {
			g.collectNestedOver(x.Consequence.Statements, names)
		}
		if x.Alternative != nil {
			g.collectNestedOver(x.Alternative.Statements, names)
		}
	case *ast.WhileExpression:
		if x.Body != nil {
			g.collectNestedOver(x.Body.Statements, names)
		}
		if x.Alternative != nil {
			g.collectNestedOver(x.Alternative.Statements, names)
		}
	case *ast.MatchExpression:
		for _, c := range x.Cases {
			if c.Body != nil {
				g.collectNestedOver(c.Body.Statements, names)
			}
		}
		if x.Default != nil {
			g.collectNestedOver(x.Default.Statements, names)
		}
	case *ast.AssignExpression:
		g.collectNestedOverExpr(x.Value, names)
	}
}

// emitOverloadDispatchers 生成每个重载函数名的 Go 分派函数：
//
//	func aotDispN(args []any) any {
//	  精确签名匹配 → 候选(aotFnX)
//	  可隐式转换匹配（定义顺序）
//	  全 any 签名兜底
//	  都没匹配 → 调普通绑定 aotFnValM（解释器会继续走普通调用）
//	}
func (g *aotGen) emitOverloadDispatchers() error {
	names := make([]string, 0, len(g.overDisp))
	for name := range g.overDisp {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		disp := g.overDisp[name]
		g.line("func %s(args []any) any {", disp)
		g.indent++
		callWith := func(goName string, n int) string {
			parts := make([]string, 0, n)
			for i := 0; i < n; i++ {
				parts = append(parts, fmt.Sprintf("args[%d]", i))
			}
			return goName + "(" + strings.Join(parts, ", ") + ")"
		}
		// 1) 精确匹配
		for _, fl := range g.overloads[name] {
			n := len(fl.Parameters)
			conds := []string{fmt.Sprintf("len(args) == %d", n)}
			for i, p := range fl.Parameters {
				key := p.TypeHint
				if key == "" {
					key = "any"
				}
				conds = append(conds, fmt.Sprintf("aotOverArgName(args[%d]) == %s", i, strconv.Quote(key)))
			}
			g.line("if %s {", strings.Join(conds, " && "))
			g.indent++
			g.line("return %s", callWith(g.overGo[fl], n))
			g.indent--
			g.line("}")
		}
		// 2) 可隐式转换匹配（按定义顺序；全是 any 标注的候选留给第 3 步）
		for _, fl := range g.overloads[name] {
			n := len(fl.Parameters)
			conds := []string{fmt.Sprintf("len(args) == %d", n)}
			hasHint := false
			for i, p := range fl.Parameters {
				if p.TypeHint == "" || p.TypeHint == "any" {
					continue
				}
				hasHint = true
				conds = append(conds, fmt.Sprintf("aotOverCanConvert(args[%d], %s)", i, strconv.Quote(p.TypeHint)))
			}
			if !hasHint {
				continue
			}
			g.line("if %s {", strings.Join(conds, " && "))
			g.indent++
			g.line("return %s", callWith(g.overGo[fl], n))
			g.indent--
			g.line("}")
		}
		// 3) 全 any 签名兜底
		for _, fl := range g.overloads[name] {
			allAny := true
			for _, p := range fl.Parameters {
				if p.TypeHint != "" && p.TypeHint != "any" {
					allAny = false
				}
			}
			if !allAny {
				continue
			}
			n := len(fl.Parameters)
			g.line("if len(args) == %d {", n)
			g.indent++
			g.line("return %s", callWith(g.overGo[fl], n))
			g.indent--
			g.line("}")
		}
		// 4) 都没匹配：走普通绑定（解释器会继续 Eval(identifier) 再 applyFunction）
		g.line("return aotCall(%s, args...)", g.funcVal[name])
		g.indent--
		g.line("}")
		g.line("")
	}
	return nil
}

func (g *aotGen) emitStmts(stmts []ast.Statement, inFunc bool, topLevel bool) error {
	for _, s := range stmts {
		// 语句级行号上下文（错误消息里的 (line N) 与解释器对齐）
		if ln := aotNodeLine(s); ln > 0 {
			g.line("aotLine = %d", ln)
		}
		if err := g.emitStmt(s, inFunc, topLevel); err != nil {
			return err
		}
	}
	return nil
}

// emitStreamExpr 生成 stream 模块的数据流表达式：
//
//	prints << x / cout << x / 链式 prints << a << b / endl / flush
//	inputs >> name（按运行时 env 里记录的类型约束读一行输入并赋值）
func (g *aotGen) emitStreamExpr(x *ast.InfixExpression) (string, error) {
	if x.Operator == ">>" {
		// inputs >> name：右侧必须是变量名；运行时先查 stream 是否导入，
		// 再从 env 里查变量是否已定义、类型约束（显式标注或 let 推断），按类型读一行输入并赋值
		id, ok := x.Right.(*ast.Identifier)
		if !ok {
			return "aotStreamBadInput()", nil
		}
		goVar, found := g.lookupVar(id.Value)
		if !found {
			return "aotStreamInputMissing(" + strconv.Quote(id.Value) + ")", nil
		}
		return "aotStreamInputRead(" + strconv.Quote(id.Value) + ", " + g.envOwner(id.Value) + ", " + fmt.Sprintf("%t", g.isTrav(id.Value)) + ", &" + goVar + ")", nil
	}
	leftInner := ""
	if id, ok := x.Left.(*ast.Identifier); ok {
		if id.Value != "prints" && id.Value != "cout" {
			return "aotStreamBadLeft(" + strconv.Quote(id.Value) + ")", nil
		}
	} else if inner, ok := x.Left.(*ast.InfixExpression); ok && inner.Operator == "<<" {
		v, err := g.emitStreamExpr(inner)
		if err != nil {
			return "", err
		}
		leftInner = v
	} else {
		return "aotStreamBadForm()", nil
	}
	outExpr := ""
	if id, ok := x.Right.(*ast.Identifier); ok {
		switch id.Value {
		case "endl":
			outExpr = "aotStreamPrintEndl()"
		case "flush":
			outExpr = "aotStreamFlush()"
		}
	}
	if outExpr == "" {
		v, err := g.emitExpr(x.Right)
		if err != nil {
			return "", err
		}
		outExpr = "aotStreamPrint(" + v + ")"
	}
	if leftInner == "" {
		return outExpr, nil
	}
	return "aotStreamSeq(" + leftInner + ", " + outExpr + ")", nil
}

// emitInterfaceLiteral 生成接口值创建表达式并绑定到 env。
func (g *aotGen) emitInterfaceLiteral(il *ast.InterfaceLiteral) (string, error) {
	if il.Name == nil {
		return "", &aotError{line: aotNodeLine(il), msg: "interface 缺少名字"}
	}
	goVar, ok := g.lookupVar(il.Name.Value)
	if !ok {
		return "", &aotError{line: aotNodeLine(il), msg: "AOT 内部错误：未登记的接口名 " + il.Name.Value}
	}
	methods := make([]string, 0, len(il.Methods))
	for _, m := range il.Methods {
		methods = append(methods, strconv.Quote(m.Name))
	}
	tmp := g.newName("__iface")
	if len(il.Extends) > 0 {
		var b strings.Builder
		fmt.Fprintf(&b, "(func() any {\n\t%s := &aotInterface{name: %s}\n", tmp, strconv.Quote(il.Name.Value))
		for _, ext := range il.Extends {
			parentExpr, err := g.emitExpr(ext)
			if err != nil {
				return "", err
			}
			parentTmp := g.newName("__ipar")
			piTmp := g.newName("__ipi")
			okTmp := g.newName("__ipok")
			fmt.Fprintf(&b, "\t%s := %s\n", parentTmp, parentExpr)
			fmt.Fprintf(&b, "\t%s, %s := %s.(*aotInterface)\n", piTmp, okTmp, parentTmp)
			fmt.Fprintf(&b, "\tif !%s {\n\t\taotFail(\"interface parent must be an interface, got \" + aotTypeName(%s))\n\t}\n", okTmp, parentTmp)
			fmt.Fprintf(&b, "\t%s.methods = append(%s.methods, %s.methods...)\n", tmp, tmp, piTmp)
		}
		fmt.Fprintf(&b, "\t%s.methods = append(%s.methods, []string{%s}...)\n", tmp, tmp, strings.Join(methods, ", "))
		fmt.Fprintf(&b, "\t%s = %s\n\taotEnvDefine(%s, %q, &%s)\n\treturn %s\n})()",
			goVar, tmp, g.currentEnv(), il.Name.Value, goVar, tmp)
		return b.String(), nil
	}
	return fmt.Sprintf("(func() any {\n\t%s := &aotInterface{name: %s, methods: []string{%s}}\n\t%s = %s\n\taotEnvDefine(%s, %q, &%s)\n\treturn %s\n})()",
		tmp, strconv.Quote(il.Name.Value), strings.Join(methods, ", "),
		goVar, tmp, g.currentEnv(), il.Name.Value, goVar, tmp), nil
}

// emitClassLiteral 生成类值创建表达式：方法生成为隐藏 (receiver, definingClass, args...) 协议的闭包，
// 属性表达式在类定义处求值；类名绑定到 env。
func (g *aotGen) emitClassLiteral(cl *ast.ClassLiteral) (string, error) {
	if cl.Name == nil {
		return "", &aotError{line: aotNodeLine(cl), msg: "AOT: class 缺少名字"}
	}
	name := cl.Name.Value
	goVar, ok := g.lookupVar(name)
	if !ok {
		return "", &aotError{line: aotNodeLine(cl), msg: "AOT 内部错误：未登记的类名 " + name}
	}
	superExpr := "nil"
	if cl.SuperClass != nil {
		v, err := g.emitExpr(cl.SuperClass)
		if err != nil {
			return "", err
		}
		superExpr = v
	}
	ifaceVals := make([]string, 0, len(cl.Interfaces))
	ifaceNames := make([]string, 0, len(cl.Interfaces))
	for _, id := range cl.Interfaces {
		ifaceNames = append(ifaceNames, strconv.Quote(id.Value))
		if v, exists := g.lookupVar(id.Value); exists {
			ifaceVals = append(ifaceVals, v)
		} else {
			ifaceVals = append(ifaceVals, "nil")
		}
	}
	methodNames := make([]string, 0, len(cl.Methods))
	for mn := range cl.Methods {
		methodNames = append(methodNames, mn)
	}
	sort.Strings(methodNames)
	methodEntries := make([]string, 0, len(methodNames))
	metaEntries := make([]string, 0, len(methodNames))
	for _, mn := range methodNames {
		fl := cl.Methods[mn]
		closure, err := g.emitMethodClosure(mn, fl)
		if err != nil {
			return "", err
		}
		methodEntries = append(methodEntries, strconv.Quote(mn)+": "+closure)
		params := make([]string, 0, len(fl.Parameters))
		for _, p := range fl.Parameters {
			params = append(params, "{"+strconv.Quote(p.Value)+", "+strconv.Quote(p.TypeHint)+"}")
		}
		metaEntries = append(metaEntries, strconv.Quote(mn)+": {name: "+strconv.Quote(mn)+", params: []aotParamMeta{"+strings.Join(params, ", ")+"}, ret: "+strconv.Quote(fl.ReturnType)+"}")
	}
	propNames := make([]string, 0, len(cl.Properties))
	for pn := range cl.Properties {
		propNames = append(propNames, pn)
	}
	sort.Strings(propNames)
	propEntries := make([]string, 0, len(propNames))
	for _, pn := range propNames {
		v, err := g.emitExpr(cl.Properties[pn])
		if err != nil {
			return "", err
		}
		propEntries = append(propEntries, strconv.Quote(pn)+": "+v)
	}
	tp := make([]string, 0, len(cl.TypeParams))
	for _, t := range cl.TypeParams {
		tp = append(tp, strconv.Quote(t))
	}
	tmp := g.newName("__cls")
	var b strings.Builder
	fmt.Fprintf(&b, "(func() any {\n\t%s := aotClassMake(%s, %s, []any{%s}, []string{%s}, map[string]*aotClosure{%s}, map[string]*aotMethodMeta{%s}, map[string]any{%s}, []string{%s})\n",
		tmp, strconv.Quote(name), superExpr, strings.Join(ifaceVals, ", "), strings.Join(ifaceNames, ", "),
		strings.Join(methodEntries, ", "), strings.Join(metaEntries, ", "), strings.Join(propEntries, ", "), strings.Join(tp, ", "))
	fmt.Fprintf(&b, "\t%s = %s\n\taotEnvDefine(%s, %q, &%s)\n\treturn %s\n})()",
		goVar, tmp, g.currentEnv(), name, goVar, tmp)
	return b.String(), nil
}

// emitNewExpression 生成 new C(args) / new C<T>(args)。
func (g *aotGen) emitNewExpression(ne *ast.NewExpression) (string, error) {
	cls, err := g.emitExpr(ne.Class)
	if err != nil {
		return "", err
	}
	args := make([]string, 0, len(ne.Arguments)+2)
	args = append(args, cls)
	if len(ne.TypeArgs) > 0 {
		tp := make([]string, 0, len(ne.TypeArgs))
		for _, t := range ne.TypeArgs {
			tp = append(tp, strconv.Quote(t))
		}
		args = append(args, "[]string{"+strings.Join(tp, ", ")+"}")
	} else {
		args = append(args, "nil")
	}
	for _, a := range ne.Arguments {
		v, err := g.emitExpr(a)
		if err != nil {
			return "", err
		}
		args = append(args, v)
	}
	return "aotNewExpr(" + strings.Join(args, ", ") + ")", nil
}

// emitMethodClosure 把类方法生成为闭包表达式；隐藏参数协议：vargs[0]=receiver, vargs[1]=定义类, 其后是用户参数。
func (g *aotGen) emitMethodClosure(name string, fl *ast.FunctionLiteral) (string, error) {
	body, err := g.capture(func() error {
		return g.genMethodBody(name, fl)
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace("aotNewClosure(" + strconv.Quote(aotFuncInspect(fl)) + ", func(vargs ...any) any {\n" + body + "\t})\n"), nil
}

func (g *aotGen) genMethodBody(name string, fl *ast.FunctionLiteral) error {
	// 方法体是独立控制流边界：外层 try/循环的 flow 不能影响方法里的 return/break
	savedFlows := g.flows
	savedLoopDepth := g.loopDepth
	g.flows = nil
	g.loopDepth = 0
	defer func() {
		g.flows = savedFlows
		g.loopDepth = savedLoopDepth
	}()
	g.pushScope()
	outerEnv := g.currentEnv()
	envGo := g.newName("__env")
	g.envStack = append(g.envStack, envGo)
	g.localOver = append(g.localOver, aotLocalOver{env: envGo, names: g.nestedOverNames(fl)})
	savedMatchBranch, savedMatchBase := g.matchBranch, g.matchLoopBase
	g.matchBranch, g.matchLoopBase = 0, 0
	thisGo := g.newName("__this")
	superGo := g.newName("__super")
	g.thisStack = append(g.thisStack, thisGo)
	g.superStack = append(g.superStack, superGo)
	defer func() {
		g.matchBranch, g.matchLoopBase = savedMatchBranch, savedMatchBase
		g.localOver = g.localOver[:len(g.localOver)-1]
		g.thisStack = g.thisStack[:len(g.thisStack)-1]
		g.superStack = g.superStack[:len(g.superStack)-1]
		g.envStack = g.envStack[:len(g.envStack)-1]
		g.popScope()
	}()
	seenParam := map[string]bool{}
	paramGos := make([]string, 0, len(fl.Parameters))
	for _, p := range fl.Parameters {
		if seenParam[p.Value] {
			return &aotError{line: aotNodeLine(p), msg: "AOT 不支持同名参数: " + p.Value}
		}
		seenParam[p.Value] = true
		goP := g.newName("p")
		g.setVar(p.Value, goP)
		g.setVarType(p.Value, p.TypeHint)
		paramGos = append(paramGos, goP)
	}
	var localNames []string
	seen := map[string]bool{}
	assignStart := len(g.scannedAssigns)
	addLocal := func(nm string) error {
		if _, ok := g.currentScope()[nm]; ok {
			return nil
		}
		if seen[nm] {
			return nil
		}
		seen[nm] = true
		localNames = append(localNames, nm)
		return nil
	}
	if err := g.scanEnvDecls(fl.Body.Statements, addLocal); err != nil {
		return err
	}
	if fl.Alternative != nil {
		if err := g.scanEnvDecls(fl.Alternative.Statements, addLocal); err != nil {
			return err
		}
	}
	implicitLocal := map[string]bool{}
	for _, nm := range g.scannedAssigns[assignStart:] {
		if nm == "" || seen[nm] {
			continue
		}
		if _, ok := g.currentScope()[nm]; ok {
			continue
		}
		if _, ok := g.lookupVar(nm); ok {
			continue
		}
		if _, isFn := g.funcs[nm]; isFn {
			continue
		}
		seen[nm] = true
		localNames = append(localNames, nm)
		implicitLocal[nm] = true
	}
	localGos := make([]string, 0, len(localNames))
	for _, nm := range localNames {
		lv := g.defineVar(nm)
		if implicitLocal[nm] {
			g.implicitGo[lv] = true
		} else {
			g.localDefFlags[lv] = g.newName("__def")
		}
		localGos = append(localGos, lv)
	}
	g.markTravellers(fl.Body.Statements)
	if fl.Alternative != nil {
		g.markTravellers(fl.Alternative.Statements)
	}
	g.line("%s := aotNewEnv()", envGo)
	g.line("_ = %s", envGo)
	g.line("%s.parent = %s", envGo, outerEnv)
	g.line("%s := aotArgAt(vargs, 0)", thisGo)
	g.line("%s := aotArgAt(vargs, 1)", superGo)
	g.line("_ = %s", thisGo)
	g.line("_ = %s", superGo)
	// 对齐解释器方法环境里的 this/super 绑定：运行时未知标识符据此给出 thisMemberHint。
	g.line("aotEnvDefine(%s, \"this\", &%s)", envGo, thisGo)
	g.line("aotEnvDefine(%s, \"super\", &%s)", envGo, superGo)
	for i, pg := range paramGos {
		g.line("%s := aotArgAt(vargs, %d)", pg, i+2)
		g.line("aotEnvDefine(%s, %q, &%s, %s)", envGo, fl.Parameters[i].Value, pg, strconv.Quote(fl.Parameters[i].TypeHint))
	}
	g.line("var _res any = nil")
	g.line("_ = _res")
	for _, lv := range localGos {
		g.line("var %s any", lv)
		g.line("_ = %s", lv)
		if fl, ok := g.localDefFlags[lv]; ok {
			g.line("var %s bool", fl)
			g.line("_ = %s", fl)
		}
	}
	if err := g.emitFuncAlternative(fl); err != nil {
		return err
	}
	if err := g.emitStmts(fl.Body.Statements, true, false); err != nil {
		return err
	}
	g.line("return %s", g.retCheck("_res"))
	return nil
}

func (g *aotGen) emitStmt(s ast.Statement, inFunc bool, topLevel bool) error {
	switch st := s.(type) {
	case *ast.LetStatement:
		if st.Name == nil {
			return &aotError{line: aotNodeLine(st), msg: "AOT: let 缺少变量名"}
		}

		goVar, ok := g.lookupVar(st.Name.Value)
		if !ok {
			return &aotError{line: aotNodeLine(st), msg: "AOT 内部错误：未登记的变量 " + st.Name.Value}
		}
		var valExpr string
		if st.Value == nil {
			if st.VarType == "" {
				return &aotError{line: aotNodeLine(st), msg: "AOT 不支持无初值且无类型标注的声明（" + st.Name.Value + "）"}
			}
			valExpr = "aotZeroValue(" + strconv.Quote(st.VarType) + ")"
		} else {
			v, err := g.emitExpr(st.Value)
			if err != nil {
				return err
			}
			valExpr = v
		}
		if st.VarType != "" {
			valExpr = "aotCheckType(" + strconv.Quote(st.VarType) + ", " + valExpr + ")"
		}
		if st.IsTraveller {
			g.line("aotTravInit(&%s, %s)", goVar, valExpr)
			g.travs[len(g.travs)-1][st.Name.Value] = true
			g.line("aotEnvDefine(%s, %q, &%s, %s)", g.currentEnv(), st.Name.Value, goVar, strconv.Quote(st.VarType))
		} else if st.VarType != "" {
			g.line("%s = %s", goVar, valExpr)
			g.line("aotEnvDefine(%s, %q, &%s, %s)", g.currentEnv(), st.Name.Value, goVar, strconv.Quote(st.VarType))
		} else {
			g.line("%s = %s", goVar, valExpr)
			g.line("aotEnvDefine(%s, %q, &%s)", g.currentEnv(), st.Name.Value, goVar)
			// 无类型标注的 let：按运行时初值推断变量类型（对齐 evalLetStatement 的 inferVarType）
			g.line("aotEnvInferVarType(%s, %q, %s)", g.currentEnv(), st.Name.Value, goVar)
		}
		g.setVarType(st.Name.Value, st.VarType)
		g.markLocalDefined(goVar)
		g.line("_res = nil")
		return nil
	case *ast.ConstStatement:
		if st.Name == nil || st.Value == nil {
			return &aotError{line: aotNodeLine(st), msg: "AOT: const 缺少名字或初值"}
		}
		goVar, ok := g.lookupVar(st.Name.Value)
		if !ok {
			return &aotError{line: aotNodeLine(st), msg: "AOT 内部错误：未登记的变量 " + st.Name.Value}
		}
		val, err := g.emitExpr(st.Value)
		if err != nil {
			return err
		}
		g.line("%s = %s", goVar, val)
		g.line("aotEnvDefineConst(%s, %q, &%s)", g.currentEnv(), st.Name.Value, goVar)
		g.setVarType(st.Name.Value, "")
		g.markLocalDefined(goVar)
		g.line("_res = nil")
		return nil
	case *ast.ReturnStatement:
		if !inFunc {
			return &aotError{line: aotNodeLine(st), msg: "return 只能出现在函数里"}
		}
		if st.ReturnValue == nil {
			g.emitReturn("nil")
			return nil
		}
		val, err := g.emitExpr(st.ReturnValue)
		if err != nil {
			return err
		}
		g.emitReturn(val)
		return nil
	case *ast.BreakStatement:
		g.emitLoopJump("break")
		return nil
	case *ast.ContinueStatement:
		g.emitLoopJump("continue")
		return nil
	case *ast.TryStatement:
		return g.emitTryStatement(st, inFunc)
	case *ast.ExportStatement:
		// export <表达式>：对齐 evalExportStatement（Eval(Value) 的结果成为语句结果；export {a, b} 仅名单，返回 NIL）
		if st.Value == nil {
			g.line("_res = nil")
			return nil
		}
		if fl, ok := st.Value.(*ast.FunctionLiteral); ok && fl.Name != "" {
			goVar, ok2 := g.lookupVar(fl.Name)
			if !ok2 {
				return &aotError{line: aotNodeLine(st), msg: "AOT 内部错误：未登记的导出函数 " + fl.Name}
			}
			closure, err := g.emitClosureExpr(fl)
			if err != nil {
				return err
			}
			typed := false
			for _, p := range fl.Parameters {
				if p.TypeHint != "" {
					typed = true
					break
				}
			}
			if typed {
				sigParts := make([]string, len(fl.Parameters))
				hintLits := make([]string, len(fl.Parameters))
				for i, p := range fl.Parameters {
					if p.TypeHint != "" {
						sigParts[i] = p.TypeHint
						hintLits[i] = strconv.Quote(p.TypeHint)
					} else {
						sigParts[i] = "any"
						hintLits[i] = `"any"`
					}
				}
				g.line("aotEnvDefOverload(%s, %q, %q, %s, []string{%s}, &%s)", g.currentEnv(), fl.Name, strings.Join(sigParts, ","), closure, strings.Join(hintLits, ", "), goVar)
			} else {
				g.line("%s = %s", goVar, closure)
				g.line("aotEnvDefine(%s, %q, &%s)", g.currentEnv(), fl.Name, goVar)
			}
			g.markLocalDefined(goVar)
			g.line("_res = %s", goVar)
			return nil
		}
		val, err := g.emitExpr(st.Value)
		if err != nil {
			return err
		}
		g.line("_res = %s", val)
		return nil
	case *ast.ImportStatement:
		if st.Module == nil {
			return &aotError{line: aotNodeLine(st), msg: "import requires a module path string"}
		}
		mod := st.Module.Value
		bind := aotImportBindName(st)
		goVar, ok := g.lookupVar(bind)
		if !ok {
			return &aotError{line: aotNodeLine(st), msg: "AOT 内部错误：未登记的 import 绑定 " + bind}
		}
		// 对齐解释器导入优先级：本地模块文件优先于内置模块（同目录 json.chpp 可覆盖内置 json）
		if g.importer != nil {
			if full, found := aotResolveLocalModule(mod, g.baseDir); found {
				initFn, err := g.importer.compileModule(full, filepath.Base(mod))
				if err != nil {
					return err
				}
				g.line("%s = %s()", goVar, initFn)
				g.line("aotEnvDefine(%s, %q, &%s)", g.currentEnv(), bind, goVar)
				g.markLocalDefined(goVar)
				g.line("_res = %s", goVar)
				return nil
			}
		}
		if aotImportSupported(mod) {
			g.line("%s = aotBuiltinModule(%s)", goVar, strconv.Quote(mod))
			g.line("aotEnvDefine(%s, %q, &%s)", g.currentEnv(), bind, goVar)
			g.markLocalDefined(goVar)
			g.line("_res = %s", goVar)
			return nil
		}
		// 第三方包（~/.chronos/packages）：对齐解释器导入优先级 本地文件 → 内置模块 → 第三方包
		if g.importer != nil {
			if full, found := aotResolvePackageModule(mod); found {
				initFn, err := g.importer.compileModule(full, filepath.Base(mod))
				if err != nil {
					return err
				}
				g.line("%s = %s()", goVar, initFn)
				g.line("aotEnvDefine(%s, %q, &%s)", g.currentEnv(), bind, goVar)
				g.markLocalDefined(goVar)
				g.line("_res = %s", goVar)
				return nil
			}
		}
		return &aotError{line: aotNodeLine(st), msg: "AOT 暂不支持 import " + strconv.Quote(mod) + "（支持内置模块 json / crypto / math / fs / os / test / stream / requests / server / ui，本地 .chpp/.px 模块文件与 ~/.chronos/packages 第三方包；process/ffi 仍不支持）"}
	case *ast.ThrowStatement:
		if st.Value == nil {
			return &aotError{line: aotNodeLine(st), msg: "AOT: throw 缺少值"}
		}
		val, err := g.emitExpr(st.Value)
		if err != nil {
			return err
		}
		g.line("panic(aotNewThrown(aotInspect(%s)))", val)
		return nil
	case *ast.BlockStatement:
		g.line("{")
		g.indent++
		if err := g.emitStmts(st.Statements, inFunc, false); err != nil {
			return err
		}
		g.indent--
		g.line("}")
		return nil
	case *ast.ExpressionStatement:
		expr := st.Expression
		if expr == nil {
			return nil
		}
		if fl, ok := expr.(*ast.FunctionLiteral); ok {
			if fl.Name == "" {
				// 匿名函数字面量作表达式语句：走下面的通用表达式路径（生成闭包并赋给 _res）
			} else if topLevel {
				// 顶层命名函数已经生成为 Go 函数；这里按解释器 evalFunctionLiteral 的运行时语义登记：
				//   带类型标注参数 → 注册进 env.overloads，且只有名字尚无普通绑定时才绑定该函数值；
				//   无类型标注     → 覆盖普通绑定为本次定义的函数值。
				// 顶层 let/const 与函数同名时共用顶层全局变量槽 gv（动态读取/调用走 env 活绑定）。
				if valName, ok := g.topDefVals[fl]; ok {
					sigParts := make([]string, len(fl.Parameters))
					hintLits := make([]string, len(fl.Parameters))
					typed := false
					for i, p := range fl.Parameters {
						if p.TypeHint != "" {
							typed = true
							sigParts[i] = p.TypeHint
							hintLits[i] = strconv.Quote(p.TypeHint)
						} else {
							sigParts[i] = "any"
							hintLits[i] = `"any"`
						}
					}
					if typed {
						store := "&" + valName
						if g.dualNames[fl.Name] {
							gv, ok := g.scopes[0][fl.Name]
							if !ok || gv == "" {
								return &aotError{line: aotNodeLine(st), msg: "AOT 内部错误：未登记的顶层同名变量 " + fl.Name}
							}
							store = "&" + gv
						}
						g.line("aotEnvDefOverload(%s, %q, %q, %s, []string{%s}, %s)", g.currentEnv(), fl.Name, strings.Join(sigParts, ","), valName, strings.Join(hintLits, ", "), store)
					} else if g.dualNames[fl.Name] {
						gv, ok := g.scopes[0][fl.Name]
						if !ok || gv == "" {
							return &aotError{line: aotNodeLine(st), msg: "AOT 内部错误：未登记的顶层同名变量 " + fl.Name}
						}
						g.line("%s = %s", gv, valName)
						g.line("aotEnvDefine(%s, %q, &%s)", g.currentEnv(), fl.Name, gv)
					} else {
						g.line("aotEnvDefine(%s, %q, &%s)", g.currentEnv(), fl.Name, valName)
					}
					if flag, ok := g.topDefFlags[fl.Name]; ok {
						g.line("%s = true", flag)
					}
					return nil
				}
				// 兜底（未走静态收集的顶层定义）：旧行为
				if g.dualNames[fl.Name] {
					gv, ok := g.lookupVar(fl.Name)
					if !ok {
						return &aotError{line: aotNodeLine(st), msg: "AOT 内部错误：未登记的顶层同名变量 " + fl.Name}
					}
					g.line("%s = %s", gv, g.funcVal[fl.Name])
					g.line("aotEnvDefine(%s, %q, &%s)", g.currentEnv(), fl.Name, gv)
				} else {
					g.line("aotEnvDefine(%s, %q, &%s)", g.currentEnv(), fl.Name, g.funcVal[fl.Name])
				}
				return nil
			} else {
				// 嵌套命名函数声明：绑定到当前 env 的变量，支持递归（闭包内按名字引用同一变量）
				goVar, ok := g.lookupVar(fl.Name)
				if !ok {
					return &aotError{line: aotNodeLine(st), msg: "AOT 内部错误：未登记的嵌套函数 " + fl.Name}
				}
				closure, err := g.emitClosureExpr(fl)
				if err != nil {
					return err
				}
				typed := false
				for _, p := range fl.Parameters {
					if p.TypeHint != "" {
						typed = true
						break
					}
				}
				if typed {
					// 带类型标注参数的嵌套函数：注册进当前 env 的重载表；只有名字尚无绑定时才写普通绑定
					sigParts := make([]string, len(fl.Parameters))
					hintLits := make([]string, len(fl.Parameters))
					for i, p := range fl.Parameters {
						if p.TypeHint != "" {
							sigParts[i] = p.TypeHint
							hintLits[i] = strconv.Quote(p.TypeHint)
						} else {
							sigParts[i] = "any"
							hintLits[i] = `"any"`
						}
					}
					g.line("aotEnvDefOverload(%s, %q, %q, %s, []string{%s}, &%s)", g.currentEnv(), fl.Name, strings.Join(sigParts, ","), closure, strings.Join(hintLits, ", "), goVar)
					g.markLocalDefined(goVar)
					g.line("_res = %s", goVar)
					return nil
				}
				g.line("%s = %s", goVar, closure)
				g.line("aotEnvDefine(%s, %q, &%s)", g.currentEnv(), fl.Name, goVar)
				g.markLocalDefined(goVar)
				g.line("_res = %s", goVar)
				return nil
			}
		}
		switch e := expr.(type) {
		case *ast.IfExpression:
			return g.emitIf(e, inFunc)
		case *ast.WhileExpression:
			return g.emitWhile(e, inFunc)
		case *ast.ForExpression:
			return g.emitFor(e, inFunc)
		case *ast.MatchExpression:
			return g.emitMatchStmt(e, inFunc)
		case *ast.AssignExpression:
			return g.emitAssign(e)
		}
		val, err := g.emitExpr(expr)
		if err != nil {
			return err
		}
		g.line("_res = %s", val)
		return nil
	case *ast.TransactionStatement:
		return g.emitTransactionStatement(st, inFunc)
	}
	return &aotError{line: aotNodeLine(s), msg: fmt.Sprintf("AOT 暂不支持的语句（%T）", s)}
}

// emitTransactionStatement 生成 transaction { ... }：开始前记录当前 env 值快照，
// 体抛出运行时错误/aotThrown 时恢复快照并继续向上抛（对齐 evalTransactionStatement）。
// 用 recover 兜运行时错误，恢复快照再原样 panic。return/break/continue 不走这条，
// 所以不会回滚——跟解释器一样。快照是浅的，别指望它帮你复制数组/字典里的东西。
func (g *aotGen) emitTransactionStatement(ts *ast.TransactionStatement, inFunc bool) error {
	if ts.Body == nil {
		return &aotError{line: aotNodeLine(ts), msg: "AOT: 不完整的 transaction"}
	}
	kindVar := g.newName("__ctrlKind")
	valVar := g.newName("__ctrlVal")
	snap := g.newName("__snap")
	g.line("{")
	g.indent++
	g.line("%s := int(0)", kindVar)
	g.line("var %s any", valVar)
	g.line("_ = %s", kindVar)
	g.line("_ = %s", valVar)
	g.line("%s := aotEnvSnapshotMark(%s)", snap, g.currentEnv())
	g.line("func() {")
	g.indent++
	g.line("defer func() {")
	g.indent++
	g.line("if r := recover(); r != nil {")
	g.indent++
	g.line("aotEnvRestoreMark(%s, %s)", g.currentEnv(), snap)
	g.line("panic(r)")
	g.indent--
	g.line("}")
	g.indent--
	g.line("}()")
	g.line("_res = nil")
	g.flows = append(g.flows, &aotFlow{kind: "try", loopBase: g.loopDepth, ctrlKind: kindVar, ctrlVal: valVar})
	err := g.emitStmts(ts.Body.Statements, inFunc, false)
	g.flows = g.flows[:len(g.flows)-1]
	if err != nil {
		return err
	}
	g.indent--
	g.line("}()")
	g.emitPendingControl(kindVar, valVar, inFunc)
	g.indent--
	g.line("}")
	return nil
}

func (g *aotGen) emitIf(ie *ast.IfExpression, inFunc bool) error {
	cond, err := g.emitExpr(ie.Condition)
	if err != nil {
		return err
	}
	g.line("_res = nil")
	g.line("if aotTruthy(%s) {", cond)
	g.indent++
	if err := g.emitStmts(ie.Consequence.Statements, inFunc, false); err != nil {
		return err
	}
	g.indent--
	if ie.Alternative != nil {
		g.line("} else {")
		g.indent++
		if err := g.emitStmts(ie.Alternative.Statements, inFunc, false); err != nil {
			return err
		}
		g.indent--
	}
	g.line("}")
	return nil
}

func (g *aotGen) emitWhile(we *ast.WhileExpression, inFunc bool) error {
	cond, err := g.emitExpr(we.Condition)
	if err != nil {
		return err
	}
	envExpr := g.currentEnv()
	gy := g.newName("__gy")
	canc := g.newName("__canc")
	g.line("_res = nil")
	if we.Alternative == nil {
		g.line("%s := 0", gy)
		g.line("_ = %s", gy)
		g.line("%s := false", canc)
		g.line("_ = %s", canc)
		g.line("for aotTruthy(%s) {", cond)
		g.indent++
		// 对齐解释器 while：每轮检查取消；每 1000 轮让出 GIL 让其它任务推进
		g.line("if aotLoopCanceled(%s) {", envExpr)
		g.indent++
		g.line("%s = true", canc)
		g.line("break")
		g.indent--
		g.line("}")
		g.line("%s++", gy)
		g.line("if %s >= 1000 {", gy)
		g.indent++
		g.line("%s = 0", gy)
		g.line("aotLoopYield(%s)", envExpr)
		g.indent--
		g.line("}")
		g.loopDepth++
		if err := g.emitStmts(we.Body.Statements, inFunc, false); err != nil {
			return err
		}
		g.loopDepth--
		g.indent--
		g.line("}")
		g.line("if %s {", canc)
		g.indent++
		g.line("_res = aotCanceledValue()")
		g.indent--
		g.line("} else {")
		g.indent++
		g.line("_res = nil")
		g.indent--
		g.line("}")
		return nil
	}
	// while ... else：自然结束（条件变为假）执行 else；break / return 跳过 else
	fin := g.newName("__finish")
	g.line("{")
	g.indent++
	g.line("%s := false", fin)
	g.line("%s := 0", gy)
	g.line("_ = %s", gy)
	g.line("%s := false", canc)
	g.line("_ = %s", canc)
	g.line("for {")
	g.indent++
	g.line("if aotLoopCanceled(%s) {", envExpr)
	g.indent++
	g.line("%s = true", canc)
	g.line("break")
	g.indent--
	g.line("}")
	g.line("%s++", gy)
	g.line("if %s >= 1000 {", gy)
	g.indent++
	g.line("%s = 0", gy)
	g.line("aotLoopYield(%s)", envExpr)
	g.indent--
	g.line("}")
	g.line("if !aotTruthy(%s) {", cond)
	g.indent++
	g.line("%s = true", fin)
	g.line("break")
	g.indent--
	g.line("}")
	g.loopDepth++
	if err := g.emitStmts(we.Body.Statements, inFunc, false); err != nil {
		return err
	}
	g.loopDepth--
	g.indent--
	g.line("}")
	g.line("if %s {", canc)
	g.indent++
	g.line("_res = aotCanceledValue()")
	g.indent--
	g.line("} else {")
	g.indent++
	g.line("_res = nil")
	g.indent--
	g.line("}")
	g.line("if %s {", fin)
	g.indent++
	if err := g.emitStmts(we.Alternative.Statements, inFunc, false); err != nil {
		return err
	}
	g.indent--
	g.line("}")
	g.indent--
	g.line("}")
	return nil
}

func (g *aotGen) emitFor(fe *ast.ForExpression, inFunc bool) error {
	if fe.Iterable == nil || fe.Variable == nil || fe.Body == nil {
		return &aotError{line: aotNodeLine(fe), msg: "AOT: 不完整的 for 表达式"}
	}
	seqExpr, err := g.emitExpr(fe.Iterable)
	if err != nil {
		return err
	}
	seqVar := g.newName("__seq")
	nVar := g.newName("__n")
	iVar := g.newName("__i")
	fin := ""
	if fe.Alternative != nil {
		fin = g.newName("__finish")
	}

	g.line("_res = nil")
	g.line("{")
	g.indent++
	g.line("%s := aotSeqSnapshot(%s)", seqVar, seqExpr)
	g.line("%s := aotSeqLen(%s)", nVar, seqVar)
	if fin != "" {
		g.line("%s := false", fin)
	}
	gy := g.newName("__gy")
	canc := g.newName("__canc")
	g.line("%s := 0", gy)
	g.line("_ = %s", gy)
	g.line("%s := false", canc)
	g.line("_ = %s", canc)

	outerEnv := g.currentEnv()
	g.pushScope()
	envGo := g.newName("__env")
	g.envStack = append(g.envStack, envGo)
	loopGo := g.newName("v")
	g.setVar(fe.Variable.Value, loopGo)
	g.setVarType(fe.Variable.Value, "")
	var bodyLocals []string
	seen := map[string]bool{}
	assignStart := len(g.scannedAssigns)
	err = g.scanEnvDecls(fe.Body.Statements, func(name string) error {
		if name == fe.Variable.Value {
			return nil
		}
		if _, ok := g.currentScope()[name]; ok {
			return nil
		}
		if seen[name] {
			return nil
		}
		seen[name] = true
		bodyLocals = append(bodyLocals, name)
		return nil
	})
	if err != nil {
		g.popScope()
		return err
	}
	implicitBody := map[string]bool{}
	for _, nm := range g.scannedAssigns[assignStart:] {
		if nm == "" || nm == fe.Variable.Value || seen[nm] {
			continue
		}
		if _, ok := g.currentScope()[nm]; ok {
			continue
		}
		if _, ok := g.lookupVar(nm); ok {
			continue
		}
		if _, isFn := g.funcs[nm]; isFn {
			continue
		}
		seen[nm] = true
		bodyLocals = append(bodyLocals, nm)
		implicitBody[nm] = true
	}
	bodyGo := make([]string, 0, len(bodyLocals))
	for _, n := range bodyLocals {
		bv := g.defineVar(n)
		if implicitBody[n] {
			g.implicitGo[bv] = true
		} else {
			g.localDefFlags[bv] = g.newName("__def")
		}
		bodyGo = append(bodyGo, bv)
	}
	g.markTravellers(fe.Body.Statements)

	if fin == "" {
		g.line("for %s := int64(0); %s < %s; %s++ {", iVar, iVar, nVar, iVar)
	} else {
		// for ... else：自然跑完（索引达到长度）执行 else；break / return 跳过 else
		g.line("for %s := int64(0); ; %s++ {", iVar, iVar)
	}
	g.indent++
	if fin != "" {
		g.line("if %s >= %s {", iVar, nVar)
		g.indent++
		g.line("%s = true", fin)
		g.line("break")
		g.indent--
		g.line("}")
	}
	g.line("%s := aotSeqAt(%s, %s)", loopGo, seqVar, iVar)
	g.line("_ = %s", loopGo)
	g.line("%s := aotNewEnv()", envGo)
	g.line("_ = %s", envGo)
	g.line("%s.parent = %s", envGo, outerEnv)
	g.line("aotEnvDefine(%s, %q, &%s)", envGo, fe.Variable.Value, loopGo)
	for _, bv := range bodyGo {
		g.line("var %s any", bv)
		g.line("_ = %s", bv)
		if fl, ok := g.localDefFlags[bv]; ok {
			g.line("var %s bool", fl)
			g.line("_ = %s", fl)
		}
	}
	// 对齐解释器 for：每轮检查取消；每 1000 轮让出 GIL
	g.line("if aotLoopCanceled(%s) {", envGo)
	g.indent++
	g.line("%s = true", canc)
	g.line("break")
	g.indent--
	g.line("}")
	g.line("%s++", gy)
	g.line("if %s >= 1000 {", gy)
	g.indent++
	g.line("%s = 0", gy)
	g.line("aotLoopYield(%s)", envGo)
	g.indent--
	g.line("}")
	g.loopDepth++
	g.localOver = append(g.localOver, aotLocalOver{env: envGo, names: g.nestedOverNamesFromStmts(fe.Body.Statements)})
	bodyErr := g.emitStmts(fe.Body.Statements, inFunc, false)
	g.localOver = g.localOver[:len(g.localOver)-1]
	g.loopDepth--
	if bodyErr != nil {
		return bodyErr
	}
	g.indent--
	g.line("}")
	g.popScope()
	g.envStack = g.envStack[:len(g.envStack)-1]
	g.line("if %s {", canc)
	g.indent++
	g.line("_res = aotCanceledValue()")
	g.indent--
	g.line("} else {")
	g.indent++
	g.line("_res = nil")
	g.indent--
	g.line("}")
	if fin != "" {
		g.line("if %s {", fin)
		g.indent++
		if err := g.emitStmts(fe.Alternative.Statements, inFunc, false); err != nil {
			return err
		}
		g.indent--
		g.line("}")
	}
	g.indent--
	g.line("}")
	return nil
}

// emitReturn 在 try/catch 闭包里把 return 转成控制信号；在 finally 里只中止 finally 本身。
// 有返回类型标注时，所有实际返回出口都经过 aotFuncResultCheck（隐式转换 + 检查，对齐 applyFunction）。
func (g *aotGen) emitReturn(val string) {
	if g.matchBranch > 0 {
		// match 表达式分支里的 return：产出 ReturnValue 值对象（对齐解释器），由 IIFE 直接返回该值
		wrapped := "aotNewReturnValue(" + val + ")"
		if len(g.flows) > 0 {
			f := g.flows[len(g.flows)-1]
			if f.kind == "finally" {
				g.line("return")
				return
			}
			g.line("%s = 1", f.ctrlKind)
			g.line("%s = %s", f.ctrlVal, wrapped)
			g.line("return")
			return
		}
		g.line("_res = %s", wrapped)
		g.line("return _res")
		return
	}
	if len(g.flows) > 0 {
		f := g.flows[len(g.flows)-1]
		if f.kind == "finally" {
			g.line("return")
			return
		}
		g.line("%s = 1", f.ctrlKind)
		g.line("%s = %s", f.ctrlVal, g.retCheckNoUnwrap(val))
		g.line("return")
		return
	}
	g.line("return %s", g.retCheckNoUnwrap(val))
}

// retCheckNoUnwrap 用于显式 return：解释器里显式 return 的 ReturnValue 包装在函数边界被解开一层（互相抵消），
// 调用者拿到的是 val 本身（只做返回类型检查，不再解包匹配表达式产出的值对象）。
func (g *aotGen) retCheckNoUnwrap(val string) string {
	if len(g.retStack) == 0 {
		return val
	}
	ri := g.retStack[len(g.retStack)-1]
	if ri.typ == "" {
		return val
	}
	return "aotFuncResultCheck(" + strconv.Quote(ri.typ) + ", " + strconv.Quote(ri.name) + ", " + val + ")"
}

// retCheck 按当前函数的返回类型标注包装值；未标注时原样返回。
func (g *aotGen) retCheck(val string) string {
	if len(g.retStack) == 0 {
		return "aotUnwrapReturnVal(" + val + ")"
	}
	ri := g.retStack[len(g.retStack)-1]
	if ri.typ == "" {
		return "aotUnwrapReturnVal(" + val + ")"
	}
	return "aotFuncResultCheck(" + strconv.Quote(ri.typ) + ", " + strconv.Quote(ri.name) + ", aotUnwrapReturnVal(" + val + "))"
}

// emitLoopJump 处理 break/continue：若目标循环在当前 try 闭包内部就是普通 Go 语句，
// 否则作为控制信号带出闭包。
func (g *aotGen) emitLoopJump(kw string) {
	if g.matchBranch > 0 && g.loopDepth <= g.matchLoopBase {
		// match 表达式分支里的 break/continue（目标循环在 match 外或无循环）：产出 Break/Continue 值对象
		wrapped := "aotNewBreakValue()"
		if kw == "continue" {
			wrapped = "aotNewContinueValue()"
		}
		if len(g.flows) > 0 {
			f := g.flows[len(g.flows)-1]
			if f.kind == "finally" {
				g.line("return")
				return
			}
			g.line("%s = 1", f.ctrlKind)
			g.line("%s = %s", f.ctrlVal, wrapped)
			g.line("return")
			return
		}
		g.line("_res = %s", wrapped)
		g.line("return _res")
		return
	}
	if len(g.flows) > 0 {
		f := g.flows[len(g.flows)-1]
		if g.loopDepth <= f.loopBase {
			if f.kind == "finally" {
				g.line("return")
				return
			}
			code := 2
			if kw == "continue" {
				code = 3
			}
			g.line("%s = %d", f.ctrlKind, code)
			g.line("return")
			return
		}
	}
	g.line("%s", kw)
}

// emitFlowTarget 在当前位置把某个控制信号落地：直接执行 Go 控制流，或继续向外层闭包传递。
func (g *aotGen) emitFlowTarget(code int, valVar string) {
	if len(g.flows) == 0 {
		switch code {
		case 1:
			g.line("return %s", valVar)
		case 2:
			g.line("break")
		case 3:
			g.line("continue")
		}
		return
	}
	f := g.flows[len(g.flows)-1]
	if f.kind == "finally" {
		g.line("return")
		return
	}
	if code == 1 || g.loopDepth <= f.loopBase {
		g.line("%s = %d", f.ctrlKind, code)
		if code == 1 {
			g.line("%s = %s", f.ctrlVal, valVar)
		}
		g.line("return")
		return
	}
	if code == 2 {
		g.line("break")
	} else {
		g.line("continue")
	}
}

// emitPendingControl 在 try/catch/finally 结束后处理待传播的 return/break/continue。
func (g *aotGen) emitPendingControl(kindVar, valVar string, inFunc bool) {
	// 只有外层存在循环或闭包时才能生成 Go 的 break/continue 语句；
	// 顶层 main 是 void 函数，不能生成带值的 return。
	canReturn := len(g.flows) > 0 || inFunc
	canJump := len(g.flows) > 0 || g.loopDepth > 0
	if !canReturn && !canJump {
		return
	}
	g.line("if %s != 0 {", kindVar)
	g.indent++
	first := true
	if canReturn {
		g.line("if %s == 1 {", kindVar)
		first = false
		g.indent++
		g.emitFlowTarget(1, valVar)
		g.indent--
	}
	if canJump {
		kw := "} else if"
		if first {
			kw = "if"
		}
		g.line("%s %s == 2 {", kw, kindVar)
		first = false
		g.indent++
		g.emitFlowTarget(2, "")
		g.indent--
		g.line("} else {")
		g.indent++
		g.emitFlowTarget(3, "")
		g.indent--
	}
	if !first {
		g.line("}")
	}
	g.indent--
	g.line("}")
}

func (g *aotGen) emitTryStatement(ts *ast.TryStatement, inFunc bool) error {
	kindVar := g.newName("__ctrlKind")
	valVar := g.newName("__ctrlVal")
	errMsg := g.newName("__errMsg")
	hasErr := g.newName("__hasErr")
	savedRes := g.newName("__savedRes")

	g.line("{")
	g.indent++
	g.line("%s := int(0)", kindVar)
	g.line("var %s any", valVar)
	g.line("_ = %s", kindVar)
	g.line("_ = %s", valVar)
	g.line("%s := \"\"", errMsg)
	g.line("%s := false", hasErr)

	// try 体：放在闭包里以便 recover 运行时错误
	g.line("func() {")
	g.indent++
	g.line("defer func() {")
	g.indent++
	g.line("if r := recover(); r != nil {")
	g.indent++
	g.line("if t, ok := r.(aotThrown); ok {")
	g.indent++
	g.line("%s = t.msg", errMsg)
	g.line("%s = true", hasErr)
	g.line("return")
	g.indent--
	g.line("}")
	g.line("panic(r)")
	g.indent--
	g.line("}")
	g.indent--
	g.line("}()")
	g.line("_res = nil")
	g.flows = append(g.flows, &aotFlow{kind: "try", loopBase: g.loopDepth, ctrlKind: kindVar, ctrlVal: valVar})
	if err := g.emitStmts(ts.Body.Statements, inFunc, false); err != nil {
		return err
	}
	g.flows = g.flows[:len(g.flows)-1]
	g.indent--
	g.line("}()")

	// catch 体：闭包 + 独立作用域（catchEnv）
	if ts.CatchBody != nil {
		g.line("if %s {", hasErr)
		g.indent++
		g.line("%s = false", hasErr)
		g.line("func() {")
		g.indent++
		g.line("defer func() {")
		g.indent++
		g.line("if r := recover(); r != nil {")
		g.indent++
		g.line("if t, ok := r.(aotThrown); ok {")
		g.indent++
		g.line("%s = t.msg", errMsg)
		g.line("%s = true", hasErr)
		g.line("return")
		g.indent--
		g.line("}")
		g.line("panic(r)")
		g.indent--
		g.line("}")
		g.indent--
		g.line("}()")
		g.line("_res = nil")

		outerEnv := g.currentEnv()
		g.pushScope()
		catchEnv := g.newName("__env")
		g.envStack = append(g.envStack, catchEnv)
		g.line("%s := aotNewEnv()", catchEnv)
		g.line("_ = %s", catchEnv)
		g.line("%s.parent = %s", catchEnv, outerEnv)
		catchGo := ""
		if ts.CatchVar != nil {
			catchGo = g.newName("v")
			g.setVar(ts.CatchVar.Value, catchGo)
			g.setVarType(ts.CatchVar.Value, "")
		}
		var catchLocals []string
		seen := map[string]bool{}
		assignStart := len(g.scannedAssigns)
		err := g.scanEnvDecls(ts.CatchBody.Statements, func(name string) error {
			if _, ok := g.currentScope()[name]; ok {
				return nil
			}
			if seen[name] {
				return nil
			}
			seen[name] = true
			catchLocals = append(catchLocals, name)
			return nil
		})
		if err != nil {
			g.popScope()
			return err
		}
		implicitCatch := map[string]bool{}
		for _, nm := range g.scannedAssigns[assignStart:] {
			if nm == "" || seen[nm] {
				continue
			}
			if _, ok := g.currentScope()[nm]; ok {
				continue
			}
			if _, ok := g.lookupVar(nm); ok {
				continue
			}
			if _, isFn := g.funcs[nm]; isFn {
				continue
			}
			seen[nm] = true
			catchLocals = append(catchLocals, nm)
			implicitCatch[nm] = true
		}
		if catchGo != "" {
			g.line("var %s any = %s", catchGo, errMsg)
			g.line("_ = %s", catchGo)
			g.line("aotEnvDefine(%s, %q, &%s)", catchEnv, ts.CatchVar.Value, catchGo)
		}
		for _, n := range catchLocals {
			gv := g.defineVar(n)
			g.line("var %s any", gv)
			g.line("_ = %s", gv)
			if implicitCatch[n] {
				g.implicitGo[gv] = true
			} else {
				g.localDefFlags[gv] = g.newName("__def")
				g.line("var %s bool", g.localDefFlags[gv])
				g.line("_ = %s", g.localDefFlags[gv])
			}
		}
		g.markTravellers(ts.CatchBody.Statements)
		g.flows = append(g.flows, &aotFlow{kind: "catch", loopBase: g.loopDepth, ctrlKind: kindVar, ctrlVal: valVar})
		if err := g.emitStmts(ts.CatchBody.Statements, inFunc, false); err != nil {
			return err
		}
		g.flows = g.flows[:len(g.flows)-1]
		g.popScope()
		g.envStack = g.envStack[:len(g.envStack)-1]
		g.indent--
		g.line("}()")
		g.indent--
		g.line("}")
	}

	// finally 体：总是执行；结果值不影响 try/catch 结果；控制流只中止 finally 自身
	if ts.FinallyBody != nil {
		g.line("%s := _res", savedRes)
		g.line("_ = %s", savedRes)
		g.line("func() {")
		g.indent++
		g.flows = append(g.flows, &aotFlow{kind: "finally", loopBase: g.loopDepth})
		if err := g.emitStmts(ts.FinallyBody.Statements, inFunc, false); err != nil {
			return err
		}
		g.flows = g.flows[:len(g.flows)-1]
		g.indent--
		g.line("}()")
		g.line("_res = %s", savedRes)
	}

	// 控制信号与错误继续向外传播
	g.emitPendingControl(kindVar, valVar, inFunc)
	g.line("if %s {", hasErr)
	g.indent++
	g.line("panic(aotThrown{msg: %s})", errMsg)
	g.indent--
	g.line("}")
	g.indent--
	g.line("}")
	return nil
}

// emitMatchStmt 把 match 当作语句生成 if/else if 链：分支内 return/break/continue 直接生效。
func (g *aotGen) emitMatchStmt(me *ast.MatchExpression, inFunc bool) error {
	valExpr, err := g.emitExpr(me.Value)
	if err != nil {
		return err
	}
	mVar := g.newName("__match")
	g.line("_res = nil")
	g.line("{")
	g.indent++
	g.line("%s := %s", mVar, valExpr)
	g.line("_ = %s", mVar)
	opened := false
	for _, c := range me.Cases {
		cond, err := g.emitExpr(c.Condition)
		if err != nil {
			return err
		}
		if !opened {
			g.line("if aotObjectsEqual(%s, %s) {", mVar, cond)
			opened = true
		} else {
			g.line("} else if aotObjectsEqual(%s, %s) {", mVar, cond)
		}
		g.indent++
		if err := g.emitStmts(c.Body.Statements, inFunc, false); err != nil {
			return err
		}
		g.indent--
	}
	if me.Default != nil {
		if opened {
			g.line("} else {")
		} else {
			g.line("{")
		}
		g.indent++
		if err := g.emitStmts(me.Default.Statements, inFunc, false); err != nil {
			return err
		}
		g.indent--
		opened = true
	}
	if opened {
		g.line("}")
	}
	g.indent--
	g.line("}")
	return nil
}

// aotHasEscapingControl 检查语句里是否有会跳出闭包的 return/break/continue。
func aotHasEscapingControl(stmts []ast.Statement, loopDepth int) bool {
	for _, s := range stmts {
		switch st := s.(type) {
		case *ast.ReturnStatement:
			return true
		case *ast.BreakStatement, *ast.ContinueStatement:
			if loopDepth == 0 {
				return true
			}
		case *ast.BlockStatement:
			if aotHasEscapingControl(st.Statements, loopDepth) {
				return true
			}
		case *ast.TryStatement:
			if st.Body != nil && aotHasEscapingControl(st.Body.Statements, loopDepth) {
				return true
			}
			if st.CatchBody != nil && aotHasEscapingControl(st.CatchBody.Statements, loopDepth) {
				return true
			}
			if st.FinallyBody != nil && aotHasEscapingControl(st.FinallyBody.Statements, loopDepth) {
				return true
			}
		case *ast.ExpressionStatement:
			if st.Expression == nil {
				continue
			}
			switch e := st.Expression.(type) {
			case *ast.IfExpression:
				if e.Consequence != nil && aotHasEscapingControl(e.Consequence.Statements, loopDepth) {
					return true
				}
				if e.Alternative != nil && aotHasEscapingControl(e.Alternative.Statements, loopDepth) {
					return true
				}
			case *ast.WhileExpression:
				if e.Body != nil && aotHasEscapingControl(e.Body.Statements, loopDepth) {
					return true
				}
				if e.Alternative != nil && aotHasEscapingControl(e.Alternative.Statements, loopDepth) {
					return true
				}
			case *ast.ForExpression:
				if e.Body != nil && aotHasEscapingControl(e.Body.Statements, loopDepth+1) {
					return true
				}
				if e.Alternative != nil && aotHasEscapingControl(e.Alternative.Statements, loopDepth) {
					return true
				}
			case *ast.MatchExpression:
				for _, c := range e.Cases {
					if c.Body != nil && aotHasEscapingControl(c.Body.Statements, loopDepth) {
						return true
					}
				}
				if e.Default != nil && aotHasEscapingControl(e.Default.Statements, loopDepth) {
					return true
				}
			}
		}
	}
	return false
}

// aotMatchExprHasDecls 检查 match 表达式分支里是否有 let/const 声明（会被闭包吞掉作用域）。
func aotMatchExprHasDecls(stmts []ast.Statement, loopDepth int) bool {
	for _, s := range stmts {
		switch st := s.(type) {
		case *ast.LetStatement, *ast.ConstStatement:
			if loopDepth == 0 {
				return true
			}
		case *ast.BlockStatement:
			if aotMatchExprHasDecls(st.Statements, loopDepth) {
				return true
			}
		case *ast.TryStatement:
			if st.Body != nil && aotMatchExprHasDecls(st.Body.Statements, loopDepth) {
				return true
			}
			if st.CatchBody != nil && aotMatchExprHasDecls(st.CatchBody.Statements, loopDepth) {
				return true
			}
			if st.FinallyBody != nil && aotMatchExprHasDecls(st.FinallyBody.Statements, loopDepth) {
				return true
			}
		case *ast.ExpressionStatement:
			if st.Expression == nil {
				continue
			}
			switch e := st.Expression.(type) {
			case *ast.IfExpression:
				if e.Consequence != nil && aotMatchExprHasDecls(e.Consequence.Statements, loopDepth) {
					return true
				}
				if e.Alternative != nil && aotMatchExprHasDecls(e.Alternative.Statements, loopDepth) {
					return true
				}
			case *ast.WhileExpression:
				if e.Body != nil && aotMatchExprHasDecls(e.Body.Statements, loopDepth) {
					return true
				}
				if e.Alternative != nil && aotMatchExprHasDecls(e.Alternative.Statements, loopDepth) {
					return true
				}
			case *ast.ForExpression:
				if e.Body != nil && aotMatchExprHasDecls(e.Body.Statements, loopDepth+1) {
					return true
				}
				if e.Alternative != nil && aotMatchExprHasDecls(e.Alternative.Statements, loopDepth) {
					return true
				}
			case *ast.MatchExpression:
				for _, c := range e.Cases {
					if c.Body != nil && aotMatchExprHasDecls(c.Body.Statements, loopDepth) {
						return true
					}
				}
				if e.Default != nil && aotMatchExprHasDecls(e.Default.Statements, loopDepth) {
					return true
				}
			}
		}
	}
	return false
}

// emitMatchExpr 把 match 当作表达式：用闭包求值；分支里的逃逸控制流编译期拒绝。
func (g *aotGen) emitMatchExpr(me *ast.MatchExpression) (string, error) {
	valExpr, err := g.emitExpr(me.Value)
	if err != nil {
		return "", err
	}
	mVar := g.newName("__match")
	body, err := g.capture(func() error {
		g.line("func() any {")
		g.indent++
		g.line("_res := any(nil)")
		g.line("_ = _res")
		g.line("%s := %s", mVar, valExpr)
		g.line("_ = %s", mVar)
		opened := false
		for _, c := range me.Cases {
			cond, err := g.emitExpr(c.Condition)
			if err != nil {
				return err
			}
			if !opened {
				g.line("if aotObjectsEqual(%s, %s) {", mVar, cond)
				opened = true
			} else {
				g.line("} else if aotObjectsEqual(%s, %s) {", mVar, cond)
			}
			g.indent++
			savedMatchBranch, savedMatchBase := g.matchBranch, g.matchLoopBase
			g.matchBranch++
			g.matchLoopBase = g.loopDepth
			if err := g.emitStmts(c.Body.Statements, true, false); err != nil {
				g.matchBranch, g.matchLoopBase = savedMatchBranch, savedMatchBase
				return err
			}
			g.matchBranch, g.matchLoopBase = savedMatchBranch, savedMatchBase
			g.line("return _res")
			g.indent--
		}
		if me.Default != nil {
			if opened {
				g.line("} else {")
			} else {
				g.line("{")
			}
			g.indent++
			savedMatchBranch, savedMatchBase := g.matchBranch, g.matchLoopBase
			g.matchBranch++
			g.matchLoopBase = g.loopDepth
			if err := g.emitStmts(me.Default.Statements, true, false); err != nil {
				g.matchBranch, g.matchLoopBase = savedMatchBranch, savedMatchBase
				return err
			}
			g.matchBranch, g.matchLoopBase = savedMatchBranch, savedMatchBase
			g.line("return _res")
			g.indent--
			opened = true
		}
		if opened {
			g.line("}")
		}
		g.line("return nil")
		g.indent--
		g.line("}()")
		return nil
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(body), nil
}

func (g *aotGen) emitAssign(ae *ast.AssignExpression) error {
	rhs, err := g.emitExpr(ae.Value)
	if err != nil {
		return err
	}
	switch target := ae.Left.(type) {
	case *ast.Identifier:
		goVar, ok := g.lookupVar(target.Value)
		if !ok {
			if g.funcs[target.Value] != nil {
				// 给顶层函数名直接赋值（解释器里它和普通变量共用 env 绑定）：
				// 沿作用域链找已有普通绑定并更新/创建，重载表不受影响；简单函数快路径已在
				// prepareTopLevel 按 collectAssignedFuncs 关闭，后续读/调用重新走 env 动态解析。
				cur := g.currentEnv()
				if ae.Token.Type == token.ASSIGN {
					g.line("_res = aotEnvAssignName(%s, %q, %s)", cur, target.Value, rhs)
					return nil
				}
				op := aotCompoundHelper(ae.Token.Type)
				if op == "" {
					return &aotError{line: aotNodeLine(ae), msg: "AOT 不支持这种复合赋值运算符"}
				}
				tmp := g.newName("__rhs")
				old := g.newName("__old")
				g.line("var %s any = %s", tmp, rhs)
				g.line("%s := aotEnvReadDual(%s, %q)", old, cur, target.Value)
				g.line("_res = aotEnvAssignName(%s, %q, %s(%s, %s))", cur, target.Value, op, old, tmp)
				return nil
			}
			if ae.Token.Type != token.ASSIGN {
				// 解释器复合赋值先求值 RHS，再读旧值（未定义 → identifier not found）
				tmp := g.newName("__rhs")
				g.line("var %s any = %s", tmp, rhs)
				g.line("_ = %s", tmp)
				g.line("aotFail(%q)", "identifier not found: "+target.Value)
				return nil
			}
			return &aotError{line: aotNodeLine(ae), msg: "identifier not found: " + target.Value}
		}
		trav := g.isTrav(target.Value)
		owner := g.envOwner(target.Value)
		cur := g.currentEnv()
		useAuto := g.implicitGo[goVar] || g.isTopGlobalVar(target.Value, goVar)
		if !trav {
			if flag, hasFlag := g.localDefFlags[goVar]; hasFlag {
				if ae.Token.Type == token.ASSIGN {
					// 局部 let/const 声明尚未执行时：已存在的外层绑定被更新，否则在当前 env 新建并标记声明生效
					g.line("_res = aotEnvAssignLocal(%s, %s, %q, &%s, &%s, %s)", owner, cur, target.Value, goVar, flag, rhs)
					return nil
				}
				op := aotCompoundHelper(ae.Token.Type)
				if op == "" {
					return &aotError{line: aotNodeLine(ae), msg: "AOT 不支持这种复合赋值运算符"}
				}
				tmp := g.newName("__rhs")
				old := g.newName("__old")
				g.line("var %s any = %s", tmp, rhs)
				g.line("var %s any", old)
				g.line("if %s {", flag)
				g.indent++
				g.line("%s = %s", old, goVar)
				g.indent--
				g.line("} else {")
				g.indent++
				g.line("%s = aotEnvReadDual(%s, %q)", old, cur, target.Value)
				g.indent--
				g.line("}")
				g.line("_res = aotEnvAssignLocal(%s, %s, %q, &%s, &%s, %s(%s, %s))", owner, cur, target.Value, goVar, flag, op, old, tmp)
				return nil
			}
		}
		if ae.Token.Type == token.ASSIGN {
			if trav {
				g.line("aotTravSet(&%s, %s)", goVar, rhs)
			} else if useAuto {
				// 隐式创建变量/顶层 env 活绑定：绑定已存在走 Set（常量/类型/历史），不存在则在当前 env 新建
				g.line("aotEnvAssignAuto(%s, %s, %q, &%s, %s)", owner, cur, target.Value, goVar, rhs)
			} else {
				g.line("aotEnvAssign(%s, %q, &%s, %s)", owner, target.Value, goVar, rhs)
			}
			g.line("_res = %s", goVar)
			return nil
		}
		op := aotCompoundHelper(ae.Token.Type)
		if op == "" {
			return &aotError{line: aotNodeLine(ae), msg: "AOT 不支持这种复合赋值运算符"}
		}
		// 解释器复合赋值先求值 RHS，再读取旧值；先把 RHS 存入临时变量，避免在
		// aotAdd(goVar, rhs) 这类 Go 调用参数中先读 goVar 再求值 rhs。
		tmp := g.newName("__rhs")
		g.line("var %s any = %s", tmp, rhs)
		g.line("_ = %s", tmp)
		if trav {
			g.line("aotTravSet(&%s, %s(%s, %s))", goVar, op, goVar, tmp)
		} else if g.implicitGo[goVar] {
			g.line("aotEnvAssignAuto(%s, %s, %q, &%s, %s(aotEnvReadDual(%s, %q), %s))", owner, cur, target.Value, goVar, op, owner, target.Value, tmp)
		} else {
			g.line("aotEnvAssign(%s, %q, &%s, %s(%s, %s))", owner, target.Value, goVar, op, goVar, tmp)
		}
		g.line("_res = %s", goVar)
		return nil
	case *ast.PrefixExpression:
		if target.Operator != "*" {
			return &aotError{line: aotNodeLine(ae), msg: "AOT 只支持给变量、属性、下标或指针解引用赋值"}
		}
		ptrExpr, err := g.emitExpr(target.Right)
		if err != nil {
			return err
		}
		rhsVar := g.newName("__rhs")
		ptrVar := g.newName("__ptr")
		// 对齐解释器：先求值 RHS，再求值指针表达式；指针表达式只求值一次。
		g.line("var %s any = %s", rhsVar, rhs)
		g.line("var %s any = %s", ptrVar, ptrExpr)
		if ae.Token.Type == token.ASSIGN {
			g.line("_res = aotPointerSet(%s, %s)", ptrVar, rhsVar)
			return nil
		}
		op := aotCompoundHelper(ae.Token.Type)
		if op == "" {
			return &aotError{line: aotNodeLine(ae), msg: "AOT 不支持这种复合赋值运算符"}
		}
		newVar := g.newName("__new")
		g.line("%s := %s(aotPointerGet(%s), %s)", newVar, op, ptrVar, rhsVar)
		g.line("_res = aotPointerSet(%s, %s)", ptrVar, newVar)
		return nil
	case *ast.IndexExpression:
		// 对齐解释器 evalAssignExpression：切片赋值也按 l.Index（下界）当普通下标赋值（Upper 被忽略；
		// `a[:] = x` 下标为 nil → 运行时 array index must be integer）；下标支持 = 与 += -= *= /= 复合赋值。
		obj, err := g.emitExpr(target.Left)
		if err != nil {
			return err
		}
		var idx string
		if target.Index != nil {
			idx, err = g.emitExpr(target.Index)
			if err != nil {
				return err
			}
		} else {
			idx = "nil"
		}
		objVar := g.newName("__obj")
		idxVar := g.newName("__idx")
		tmp := g.newName("__as")
		g.line("var %s any = %s", tmp, rhs)
		g.line("_ = %s", tmp)
		// 对齐解释器：先求值 RHS，再求值目标对象与下标（各一次）。
		g.line("var %s any = %s", objVar, obj)
		g.line("var %s any = %s", idxVar, idx)
		if ae.Token.Type == token.ASSIGN {
			g.line("aotIndexSet(%s, %s, %s)", objVar, idxVar, tmp)
			g.line("_res = %s", tmp)
			return nil
		}
		op := aotCompoundHelper(ae.Token.Type)
		if op == "" {
			return &aotError{line: aotNodeLine(ae), msg: "AOT 不支持这种复合赋值运算符"}
		}
		valVar := g.newName("__nv")
		g.line("%s := %s(aotIndexGetAssign(%s, %s), %s)", valVar, op, objVar, idxVar, tmp)
		g.line("aotIndexSet(%s, %s, %s)", objVar, idxVar, valVar)
		g.line("_res = %s", valVar)
		return nil
	case *ast.PropertyExpression:
		if _, isSuper := target.Object.(*ast.SuperExpression); isSuper {
			thisExpr, superExpr := "nil", "nil"
			if len(g.thisStack) > 0 {
				thisExpr = g.thisStack[len(g.thisStack)-1]
				superExpr = g.superStack[len(g.superStack)-1]
			}
			rhsVar := g.newName("__rhs")
			g.line("var %s any = %s", rhsVar, rhs)
			if ae.Token.Type == token.ASSIGN {
				g.line("_res = aotSuperSet(%s, %s, %q, %s)", thisExpr, superExpr, target.Property, rhsVar)
				return nil
			}
			op := aotCompoundHelper(ae.Token.Type)
			if op == "" {
				return &aotError{line: aotNodeLine(ae), msg: "AOT 不支持这种复合赋值运算符"}
			}
			newVar := g.newName("__new")
			g.line("%s := %s(aotSuperPropGet(%s, %s, %q), %s)", newVar, op, thisExpr, superExpr, target.Property, rhsVar)
			g.line("_res = aotSuperSet(%s, %s, %q, %s)", thisExpr, superExpr, target.Property, newVar)
			return nil
		}
		objExpr, err := g.emitExpr(target.Object)
		if err != nil {
			return err
		}
		rhsVar := g.newName("__rhs")
		objVar := g.newName("__obj")
		g.line("var %s any = %s", rhsVar, rhs)
		g.line("var %s any = %s", objVar, objExpr)
		if ae.Token.Type == token.ASSIGN {
			g.line("aotFieldSet(%s, %q, %s)", objVar, target.Property, rhsVar)
			g.line("_res = %s", rhsVar)
			return nil
		}
		op := aotCompoundHelper(ae.Token.Type)
		if op == "" {
			return &aotError{line: aotNodeLine(ae), msg: "AOT 不支持这种复合赋值运算符"}
		}
		newVar := g.newName("__new")
		g.line("%s := %s(aotFieldGet(%s, %q), %s)", newVar, op, objVar, target.Property, rhsVar)
		g.line("aotFieldSet(%s, %q, %s)", objVar, target.Property, newVar)
		g.line("_res = %s", newVar)
		return nil
	default:
		return &aotError{line: aotNodeLine(ae), msg: "AOT 只支持给变量、属性或下标赋值"}
	}
}

// emitAssignExpr 把赋值表达式（含复合赋值）生成为纯 Go IIFE 表达式：
// 对齐解释器/CBE 的表达式赋值值（新值），并保持 RHS 先求值、目标子表达式一次求值。
func (g *aotGen) emitAssignExpr(ae *ast.AssignExpression) (string, error) {
	prevOut := g.out.String()
	prevIndent := g.indent
	g.out.Reset()
	g.indent = 1
	g.line("var _res any = nil")
	err := g.emitAssign(ae)
	body := g.out.String()
	g.out.Reset()
	g.out.WriteString(prevOut)
	g.indent = prevIndent
	if err != nil {
		return "", err
	}
	return "func() any {\n" + body + "\treturn _res\n}()", nil
}

// emitIncDec 生成 ++x / --x（wantOld=false，返回新值）或 x++ / x--（wantOld=true，返回旧值）。
// 变量目标复用 emitAssign 的复合赋值路径（覆盖顶层活绑定、局部声明门控、隐式变量、
// traveller 与函数名绑定），保存并恢复 _res 以免表达式求值泄漏函数结果；下标/属性目标
// 按 AOT 复合赋值的顺序求值一次对象/下标，写入后返回新值或旧值。
func (g *aotGen) emitIncDec(target ast.Expression, op string, wantOld bool) (string, error) {
	fn := "aotAdd"
	if op == "--" {
		fn = "aotSub"
	}
	closure := func(body, retVar string) string {
		return "func() any {\n" + body + "\treturn " + retVar + "\n}()"
	}
	switch t := target.(type) {
	case *ast.Identifier:
		goVar, ok := g.lookupVar(t.Value)
		var b strings.Builder
		add := func(format string, args ...any) {
			fmt.Fprintf(&b, "\t"+format+"\n", args...)
		}
		if !ok {
			if g.funcs[t.Value] != nil {
				cur := g.currentEnv()
				oldVar := g.newName("__old")
				newVar := g.newName("__new")
				resVar := g.newName("__res")
				add("%s := aotEnvReadDual(%s, %q)", oldVar, cur, t.Value)
				add("_ = %s", oldVar)
				add("%s := %s(%s, int64(1))", newVar, fn, oldVar)
				add("_ = %s", newVar)
				add("%s := aotEnvAssignName(%s, %q, %s)", resVar, cur, t.Value, newVar)
				add("_ = %s", resVar)
				ret := oldVar
				if !wantOld {
					ret = resVar
				}
				return closure(b.String(), ret), nil
			}
			return fmt.Sprintf("func() any { aotFail(%q); return nil }()", "identifier not found: "+t.Value), nil
		}
		trav := g.isTrav(t.Value)
		owner := g.envOwner(t.Value)
		cur := g.currentEnv()
		if !trav {
			if flag, hasFlag := g.localDefFlags[goVar]; hasFlag {
				oldVar := g.newName("__old")
				newVar := g.newName("__new")
				resVar := g.newName("__res")
				add("var %s any", oldVar)
				add("if %s {", flag)
				add("\t%s = %s", oldVar, goVar)
				add("} else {")
				add("\t%s = aotEnvReadDual(%s, %q)", oldVar, cur, t.Value)
				add("}")
				add("_ = %s", oldVar)
				add("%s := %s(%s, int64(1))", newVar, fn, oldVar)
				add("_ = %s", newVar)
				add("%s := aotEnvAssignLocal(%s, %s, %q, &%s, &%s, %s)", resVar, owner, cur, t.Value, goVar, flag, newVar)
				add("_ = %s", resVar)
				ret := oldVar
				if !wantOld {
					ret = resVar
				}
				return closure(b.String(), ret), nil
			}
		}
		oldVar := g.newName("__old")
		newVar := g.newName("__new")
		if trav {
			add("%s := %s", oldVar, goVar)
			add("_ = %s", oldVar)
			add("aotTravSet(&%s, %s(%s, int64(1)))", goVar, fn, oldVar)
			add("_ = %s", goVar)
			ret := oldVar
			if !wantOld {
				ret = goVar
			}
			return closure(b.String(), ret), nil
		}
		if g.implicitGo[goVar] {
			add("%s := aotEnvReadDual(%s, %q)", oldVar, owner, t.Value)
			add("_ = %s", oldVar)
			add("%s := %s(%s, int64(1))", newVar, fn, oldVar)
			add("_ = %s", newVar)
			add("aotEnvAssignAuto(%s, %s, %q, &%s, %s)", owner, cur, t.Value, goVar, newVar)
			add("_ = %s", goVar)
			ret := oldVar
			if !wantOld {
				ret = goVar
			}
			return closure(b.String(), ret), nil
		}
		add("%s := %s", oldVar, goVar)
		add("_ = %s", oldVar)
		add("aotEnvAssign(%s, %q, &%s, %s(%s, int64(1)))", owner, t.Value, goVar, fn, oldVar)
		add("_ = %s", goVar)
		ret := oldVar
		if !wantOld {
			ret = goVar
		}
		return closure(b.String(), ret), nil
	case *ast.IndexExpression:
		obj, err := g.emitExpr(t.Left)
		if err != nil {
			return "", err
		}
		idx := "nil"
		if t.Index != nil {
			idx, err = g.emitExpr(t.Index)
			if err != nil {
				return "", err
			}
		}
		var b strings.Builder
		objVar := g.newName("__obj")
		idxVar := g.newName("__idx")
		oldVar := g.newName("__old")
		newVar := g.newName("__new")
		fmt.Fprintf(&b, "\tvar %s any = %s\n", objVar, obj)
		fmt.Fprintf(&b, "\tvar %s any = %s\n", idxVar, idx)
		fmt.Fprintf(&b, "\t%s := aotIndexGetAssign(%s, %s)\n", oldVar, objVar, idxVar)
		fmt.Fprintf(&b, "\t_ = %s\n", oldVar)
		fmt.Fprintf(&b, "\t%s := %s(%s, int64(1))\n", newVar, fn, oldVar)
		fmt.Fprintf(&b, "\t_ = %s\n", newVar)
		fmt.Fprintf(&b, "\taotIndexSet(%s, %s, %s)\n", objVar, idxVar, newVar)
		ret := oldVar
		if !wantOld {
			ret = newVar
		}
		return closure(b.String(), ret), nil
	case *ast.PropertyExpression:
		if _, isSuper := t.Object.(*ast.SuperExpression); isSuper {
			return "", &aotError{line: aotNodeLine(t), msg: "AOT 暂不支持给 super 属性赋值"}
		}
		objExpr, err := g.emitExpr(t.Object)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		objVar := g.newName("__obj")
		oldVar := g.newName("__old")
		newVar := g.newName("__new")
		fmt.Fprintf(&b, "\t%s := %s\n", objVar, objExpr)
		fmt.Fprintf(&b, "\t%s := aotFieldGet(%s, %q)\n", oldVar, objVar, t.Property)
		fmt.Fprintf(&b, "\t_ = %s\n", oldVar)
		fmt.Fprintf(&b, "\t%s := %s(%s, int64(1))\n", newVar, fn, oldVar)
		fmt.Fprintf(&b, "\t_ = %s\n", newVar)
		fmt.Fprintf(&b, "\taotFieldSet(%s, %q, %s)\n", objVar, t.Property, newVar)
		ret := oldVar
		if !wantOld {
			ret = newVar
		}
		return closure(b.String(), ret), nil
	}
	return "", &aotError{line: aotNodeLine(target), msg: "AOT 的 ++/-- 只支持变量、数组下标或属性"}
}

func aotCompoundHelper(t token.TokenType) string {
	switch t {
	case token.PLUS_ASSIGN:
		return "aotAdd"
	case token.MINUS_ASSIGN:
		return "aotSub"
	case token.MUL_ASSIGN:
		return "aotMul"
	case token.DIV_ASSIGN:
		return "aotDiv"
	case token.MOD_ASSIGN:
		return "aotMod"
	}
	return ""
}

func (g *aotGen) emitExpr(e ast.Expression) (string, error) {
	switch x := e.(type) {
	case *ast.IntegerLiteral:
		return fmt.Sprintf("int64(%d)", x.Value), nil
	case *ast.FloatLiteral:
		return "float64(" + strconv.FormatFloat(x.Value, 'g', -1, 64) + ")", nil
	case *ast.StringLiteral:
		return strconv.Quote(x.Value), nil
	case *ast.BooleanLiteral:
		if x.Value {
			return "true", nil
		}
		return "false", nil
	case *ast.NilLiteral:
		return "nil", nil
	case *ast.Identifier:
		goVar, ok := g.lookupVar(x.Value)
		if _, isFn := g.funcs[x.Value]; isFn {
			// 顶层函数名（含与顶层 let/const 同名）：值读取走顶层 env 当前普通绑定（对齐解释器 env.Get）。
			// 只有当前作用域用局部变量遮蔽它时（goVar 不是顶层全局槽）才直接读局部变量。
			if !ok || g.isTopGlobalVar(x.Value, goVar) {
				return "aotEnvReadDual(" + g.currentEnv() + ", " + strconv.Quote(x.Value) + ")", nil
			}
		}
		if ok {
			if g.isTopGlobalVar(x.Value, goVar) {
				// 顶层变量读值走顶层 env 活绑定：let/const/import 声明语句执行前读取会报
				// identifier not found（对齐解释器），执行后读取当前值；赋值仍直接写同一个 Go 变量槽。
				if aotRegularBuiltin(x.Value) {
					return "aotEnvReadOr(" + g.mainEnv + ", " + strconv.Quote(x.Value) + ", aotBuiltinValue(" + strconv.Quote(x.Value) + "))", nil
				}
				return "aotEnvReadDual(" + g.mainEnv + ", " + strconv.Quote(x.Value) + ")", nil
			}
			if g.implicitGo[goVar] {
				// 未声明直接赋值隐式创建的局部变量：环境里尚无绑定时读值报 identifier not found
				if aotRegularBuiltin(x.Value) {
					return "aotEnvReadOr(" + g.envOwner(x.Value) + ", " + strconv.Quote(x.Value) + ", aotBuiltinValue(" + strconv.Quote(x.Value) + "))", nil
				}
				return "aotEnvReadDual(" + g.envOwner(x.Value) + ", " + strconv.Quote(x.Value) + ")", nil
			}
			if flag, hasFlag := g.localDefFlags[goVar]; hasFlag {
				// 局部 let/const/import 声明尚未执行：沿 env.parent 作用域链找外层绑定；都没有则报 identifier not found。
				// 声明执行后走快路径直接读 Go 变量。
				fallback := "aotEnvReadDual(" + g.currentEnv() + ", " + strconv.Quote(x.Value) + ")"
				if _, isBuiltin := aotBuiltinHelpers[x.Value]; isBuiltin && !aotSpecialBuiltins[x.Value] {
					fallback = "aotEnvReadOr(" + g.currentEnv() + ", " + strconv.Quote(x.Value) + ", aotBuiltinValue(" + strconv.Quote(x.Value) + "))"
				}
				return "func() any { if " + flag + " { return " + goVar + " }; return " + fallback + " }()", nil
			}
			return goVar, nil
		}
		if _, isFn := g.funcs[x.Value]; isFn {
			return g.funcVal[x.Value], nil
		}
		if _, isHelper := aotBuiltinHelpers[x.Value]; isHelper && !aotSpecialBuiltins[x.Value] {
			return "aotBuiltinValue(" + strconv.Quote(x.Value) + ")", nil
		}
		// 未在静态作用域中找到：交给运行时 env 查询，未绑定则在运行时报 identifier not found
		// （对齐解释器 evalIdentifier；可被 try/catch 捕获，也能看到动态创建的绑定）。
		return "aotEnvReadDual(" + g.currentEnv() + ", " + strconv.Quote(x.Value) + ")", nil
	case *ast.PrefixExpression:
		if x.Operator == "++" || x.Operator == "--" {
			return g.emitIncDec(x.Right, x.Operator, false)
		}
		if x.Operator == "&" {
			ident, ok := x.Right.(*ast.Identifier)
			if !ok {
				return "", &aotError{line: aotNodeLine(x), msg: "取地址要写成 &变量名"}
			}
			return "aotNewPointer(" + g.currentEnv() + ", " + strconv.Quote(ident.Value) + ")", nil
		}
		right, err := g.emitExpr(x.Right)
		if err != nil {
			return "", err
		}
		switch x.Operator {
		case "-":
			return "aotNeg(" + right + ")", nil
		case "!", "not":
			return "aotNot(" + right + ")", nil
		case "*":
			return "aotPointerGet(" + right + ")", nil
		}
		return "", &aotError{line: aotNodeLine(x), msg: "AOT 不支持的前缀运算符: " + x.Operator}
	case *ast.PostfixExpression:
		return g.emitIncDec(x.Operand, x.Operator, true)
	case *ast.InfixExpression:
		if x.Operator == "<<" || x.Operator == ">>" {
			return g.emitStreamExpr(x)
		}
		return g.emitInfix(x)
	case *ast.CallExpression:
		return g.emitCall(x)
	case *ast.IndexExpression:
		if x.IsSlice {
			left, err := g.emitExpr(x.Left)
			if err != nil {
				return "", err
			}
			lower := "nil"
			upper := "nil"
			hasLower := "false"
			hasUpper := "false"
			if x.Index != nil {
				lower, err = g.emitExpr(x.Index)
				if err != nil {
					return "", err
				}
				hasLower = "true"
			}
			if x.Upper != nil {
				upper, err = g.emitExpr(x.Upper)
				if err != nil {
					return "", err
				}
				hasUpper = "true"
			}
			return fmt.Sprintf("aotSlice(%s, %s, %s, %s, %s)", left, lower, upper, hasLower, hasUpper), nil
		}
		left, err := g.emitExpr(x.Left)
		if err != nil {
			return "", err
		}
		idx, err := g.emitExpr(x.Index)
		if err != nil {
			return "", err
		}
		return "aotIndexGet(" + left + ", " + idx + ")", nil
	case *ast.ArrayLiteral:
		parts := make([]string, 0, len(x.Elements))
		for _, el := range x.Elements {
			v, err := g.emitExpr(el)
			if err != nil {
				return "", err
			}
			parts = append(parts, v)
		}
		return "aotNewArray(" + strings.Join(parts, ", ") + ")", nil
	case *ast.BigIntLiteral:
		return "aotNewBigInt(" + strconv.Quote(x.Value) + ")", nil
	case *ast.HashLiteral:
		pairs := make([]string, 0, len(x.Pairs))
		for k, v := range x.Pairs {
			ks, err := g.emitExpr(k)
			if err != nil {
				return "", err
			}
			vs, err := g.emitExpr(v)
			if err != nil {
				return "", err
			}
			pairs = append(pairs, "aotHashPairNew("+ks+", "+vs+")")
		}
		return "aotNewHash(" + strings.Join(pairs, ", ") + ")", nil
	case *ast.IfExpression:
		return "", &aotError{line: aotNodeLine(x), msg: "AOT 只支持把 if 当语句使用（不能作表达式值）"}
	case *ast.WhileExpression:
		return "", &aotError{line: aotNodeLine(x), msg: "AOT 只支持把 while 当语句使用"}
	case *ast.ForExpression:
		return "", &aotError{line: aotNodeLine(x), msg: "AOT 只支持把 for 当语句使用"}
	case *ast.AssignExpression:
		return g.emitAssignExpr(x)
	case *ast.FunctionLiteral:
		if x.Name == "" {
			return g.emitClosureExpr(x)
		}
		// 表达式位置的命名函数（如 let f = fn g(n) { ... g(n-1) ... }）：
		// 求值时就地生成闭包、绑定到当前 env 的变量 g、并返回该闭包（对齐 evalFunctionLiteral）
		goVar, ok := g.lookupVar(x.Name)
		if !ok {
			return "", &aotError{line: aotNodeLine(x), msg: "AOT 内部错误：未登记的命名函数表达式 " + x.Name}
		}
		closure, err := g.emitClosureExpr(x)
		if err != nil {
			return "", err
		}
		typed := false
		for _, p := range x.Parameters {
			if p.TypeHint != "" {
				typed = true
				break
			}
		}
		if typed {
			// 带类型标注的表达式位置命名函数：注册进当前 env 的重载表，返回值是新闭包本身（对齐 evalFunctionLiteral）
			sigParts := make([]string, len(x.Parameters))
			hintLits := make([]string, len(x.Parameters))
			for i, p := range x.Parameters {
				if p.TypeHint != "" {
					sigParts[i] = p.TypeHint
					hintLits[i] = strconv.Quote(p.TypeHint)
				} else {
					sigParts[i] = "any"
					hintLits[i] = `"any"`
				}
			}
			tmp := g.newName("__fnv")
			return "func() any {\n\t" + tmp + " := " + closure + "\n\taotEnvDefOverload(" + g.currentEnv() + ", " + strconv.Quote(x.Name) + ", " + strconv.Quote(strings.Join(sigParts, ",")) + ", " + tmp + ", []string{" + strings.Join(hintLits, ", ") + "}, &" + goVar + ")\n\treturn " + tmp + "\n}()", nil
		}
		return "func() any {\n\t" + goVar + " = " + closure + "\n\taotEnvDefine(" + g.currentEnv() + ", " + strconv.Quote(x.Name) + ", &" + goVar + ")\n\treturn " + goVar + "\n}()", nil
	case *ast.MethodCallExpression:
		buildArgs := func() ([]string, error) {
			parts := make([]string, 0, len(x.Arguments))
			for _, a := range x.Arguments {
				v, err := g.emitExpr(a)
				if err != nil {
					return nil, err
				}
				parts = append(parts, v)
			}
			return parts, nil
		}
		// super.method(...) 特殊处理：从当前方法所属类的父类开始查找
		if _, isSuper := x.Object.(*ast.SuperExpression); isSuper {
			argParts, err := buildArgs()
			if err != nil {
				return "", err
			}
			argSuffix := ""
			if len(argParts) > 0 {
				argSuffix = ", " + strings.Join(argParts, ", ")
			}
			thisExpr, superExpr := "nil", "nil"
			if len(g.thisStack) > 0 {
				thisExpr = g.thisStack[len(g.thisStack)-1]
				superExpr = g.superStack[len(g.superStack)-1]
			}
			return "aotSuperCall(" + thisExpr + ", " + superExpr + ", " + strconv.Quote(x.Method) + argSuffix + ")", nil
		}
		if id, ok := x.Object.(*ast.Identifier); ok {
			if goVar, exists := g.lookupVar(id.Value); exists {
				if g.isTrav(id.Value) {
					// traveller 的特殊方法都在这里手写分派；解释器那些“参数个数不对就先报错、
					// 别求值实参”的怪脾气，这里得照着抄，不然报错顺序对不上。
					switch x.Method {
					case "rollback":
						if len(x.Arguments) != 0 {
							// 解释器先报 rollback takes no arguments，不求值实参
							return "aotTravRollback(&" + goVar + ", nil)", nil
						}
						return "aotTravRollback(&" + goVar + ")", nil
					case "history":
						return "aotTravHistoryArr(&" + goVar + ")", nil
					case "at":
						if len(x.Arguments) != 1 {
							// 解释器先报 at() 需要一个索引，不求值实参
							return "aotTravAt(&" + goVar + ", nil, nil)", nil
						}
						argParts, err := buildArgs()
						if err != nil {
							return "", err
						}
						return "aotTravAt(&" + goVar + ", " + argParts[0] + ")", nil
					case "changes":
						return "aotTravChangesHashArr(&" + goVar + ")", nil
					case "step":
						return "aotTravStep(&" + goVar + ")", nil
					case "reset":
						return "aotTravReset(&" + goVar + ")", nil
					}
				} else if x.Method == "rollback" {
					if len(x.Arguments) != 0 {
						// 普通变量 rollback 也先报 rollback takes no arguments
						return "aotEnvRollback(" + g.envOwner(id.Value) + ", " + strconv.Quote(id.Value) + ", &" + goVar + ", nil)", nil
					}
					return "aotEnvRollback(" + g.envOwner(id.Value) + ", " + strconv.Quote(id.Value) + ", &" + goVar + ")", nil
				}
			}
		}
		argParts, err := buildArgs()
		if err != nil {
			return "", err
		}
		obj, err := g.emitExpr(x.Object)
		if err != nil {
			return "", err
		}
		parts := make([]string, 0, len(argParts)+2)
		parts = append(parts, obj, strconv.Quote(x.Method))
		parts = append(parts, argParts...)
		return "aotMethod(" + strings.Join(parts, ", ") + ")", nil
	case *ast.PropertyExpression:
		if _, isSuper := x.Object.(*ast.SuperExpression); isSuper {
			thisExpr, superExpr := "nil", "nil"
			if len(g.thisStack) > 0 {
				thisExpr = g.thisStack[len(g.thisStack)-1]
				superExpr = g.superStack[len(g.superStack)-1]
			}
			return "aotSuperLookup(" + thisExpr + ", " + superExpr + ", " + strconv.Quote(x.Property) + ")", nil
		}
		if id, ok := x.Object.(*ast.Identifier); ok {
			if goVar, exists := g.lookupVar(id.Value); exists && g.isTrav(id.Value) {
				return "aotTravProperty(&" + goVar + ", " + strconv.Quote(x.Property) + ")", nil
			}
		}
		obj, err := g.emitExpr(x.Object)
		if err != nil {
			return "", err
		}
		return "aotProperty(" + obj + ", " + strconv.Quote(x.Property) + ")", nil
	case *ast.ClassLiteral:
		return g.emitClassLiteral(x)
	case *ast.InterfaceLiteral:
		return g.emitInterfaceLiteral(x)
	case *ast.NewExpression:
		return g.emitNewExpression(x)
	case *ast.ThisExpression:
		if len(g.thisStack) > 0 {
			return "aotThisGet(" + g.thisStack[len(g.thisStack)-1] + ")", nil
		}
		return "aotThisGet(nil)", nil
	case *ast.SuperExpression:
		return "aotSuperFail(\"'super' must be followed by a method/property access\")", nil
	case *ast.MatchExpression:
		return g.emitMatchExpr(x)
	}
	return "", &aotError{line: aotNodeLine(e), msg: fmt.Sprintf("AOT 暂不支持这种表达式（%T）", e)}
}

func (g *aotGen) emitInfix(x *ast.InfixExpression) (string, error) {
	left, err := g.emitExpr(x.Left)
	if err != nil {
		return "", err
	}
	right, err := g.emitExpr(x.Right)
	if err != nil {
		return "", err
	}
	var helper string
	switch x.Operator {
	case "+":
		helper = "aotAdd"
	case "-":
		helper = "aotSub"
	case "*":
		helper = "aotMul"
	case "/":
		helper = "aotDiv"
	case "%":
		helper = "aotMod"
	case "**":
		helper = "aotPow"
	case "<":
		helper = "aotLt"
	case "<=":
		helper = "aotLe"
	case ">":
		helper = "aotGt"
	case ">=":
		helper = "aotGe"
	case "==":
		helper = "aotEq"
	case "!=":
		helper = "aotNe"
	case "&&", "and":
		helper = "aotAnd"
	case "||", "or":
		helper = "aotOr"
	default:
		return "", &aotError{line: aotNodeLine(x), msg: "AOT 不支持的运算符: " + x.Operator}
	}
	return helper + "(" + left + ", " + right + ")", nil
}

func (g *aotGen) emitCall(ce *ast.CallExpression) (string, error) {
	// start(...) 特判：参数里的调用表达式要延迟到任务内才求值，且带 else 分支，需自行生成
	if id0, ok0 := ce.Function.(*ast.Identifier); ok0 && id0.Value == "start" {
		if _, isVar := g.lookupVar("start"); !isVar {
			if _, isFn := g.funcs["start"]; !isFn {
				return g.emitStartCall(ce)
			}
		}
	}
	if ce.Alternative != nil {
		return "", &aotError{line: aotNodeLine(ce), msg: "AOT 不支持调用后的 else 分支"}
	}
	// 时间点特殊形式：解释器在求值任何实参之前检查 restore/diff 的参数
	// 个数，mark 只求值第一个实参（名称），多余实参不求值。需在通用
	// argParts 求值循环之前拦截，且这些名字按解释器无条件特殊拦截。
	if id0, ok0 := ce.Function.(*ast.Identifier); ok0 {
		switch id0.Value {
		case "mark":
			if len(ce.Arguments) == 0 {
				return "aotMakeMark(" + g.currentEnv() + ")", nil
			}
			a0, err := g.emitExpr(ce.Arguments[0])
			if err != nil {
				return "", err
			}
			return "aotMakeMark(" + g.currentEnv() + ", " + a0 + ")", nil
		case "restore":
			if len(ce.Arguments) != 1 {
				return "aotMakeMarkRestore(" + g.currentEnv() + ")", nil
			}
			a0, err := g.emitExpr(ce.Arguments[0])
			if err != nil {
				return "", err
			}
			return "aotMakeMarkRestore(" + g.currentEnv() + ", " + a0 + ")", nil
		case "diff":
			if len(ce.Arguments) != 1 {
				return "aotMakeMarkDiff(" + g.currentEnv() + ")", nil
			}
			a0, err := g.emitExpr(ce.Arguments[0])
			if err != nil {
				return "", err
			}
			return "aotMakeMarkDiff(" + g.currentEnv() + ", " + a0 + ")", nil
		case "withSnapshot", "Timeline":
			// 解释器在变量/函数/内置查找之前就拦截这两个特殊调用；即使
			// 同名隐式变量已经被赋值，调用仍然走特殊形式（读取才取变量值）。
			argParts := make([]string, 0, len(ce.Arguments))
			for _, a := range ce.Arguments {
				v, err := g.emitExpr(a)
				if err != nil {
					return "", err
				}
				argParts = append(argParts, v)
			}
			helper := "aotWithSnapshot"
			if id0.Value == "Timeline" {
				helper = "aotTimelineCtor"
			}
			if len(argParts) == 0 {
				return helper + "()", nil
			}
			return helper + "(" + strings.Join(argParts, ", ") + ")", nil
		}
	}
	argParts := make([]string, 0, len(ce.Arguments))
	for _, a := range ce.Arguments {
		v, err := g.emitExpr(a)
		if err != nil {
			return "", err
		}
		argParts = append(argParts, v)
	}
	args := strings.Join(argParts, ", ")
	id, isIdent := ce.Function.(*ast.Identifier)
	if !isIdent {
		// 任意表达式求值得到的函数值：闭包、内置值、变量里的函数……
		callee, err := g.emitExpr(ce.Function)
		if err != nil {
			return "", err
		}
		if args == "" {
			return "aotCall(" + callee + ")", nil
		}
		return "aotCall(" + callee + ", " + args + ")", nil
	}
	name := id.Value
	if n := len(g.localOver); n > 0 {
		lo := g.localOver[n-1]
		if lo.names[name] && lo.env == g.currentEnv() {
			// 当前函数 env 里有重载表：按运行时分派（精确 > 可隐式转换 > any > 普通绑定）
			if args == "" {
				return "aotEnvOverCall(" + lo.env + ", " + strconv.Quote(name) + ")", nil
			}
			return "aotEnvOverCallLazy(" + lo.env + ", " + strconv.Quote(name) + ", func() []any { return []any{" + args + "} })", nil
		}
	}
	if _, isTopFn := g.funcs[name]; isTopFn {
		goVar, isVar := g.lookupVar(name)
		topRef := !isVar || g.isTopGlobalVar(name, goVar)
		if topRef {
			// 顶层函数名（含与顶层 let/const 同名）：
			//  - 简单函数（唯一无类型标注定义且不与顶层变量同名）→ 带定义标志的直调包装（快路径，
			//    同时保证在执行定义语句之前调用会报 identifier not found，对齐解释器按语句顺序绑定）；
			//  - 其它（重载/重复定义/与变量同名）：顶层环境按运行时 env.overloads 分派后回退普通绑定
			//    （aotEnvOverCall），函数/闭包/循环等内部环境只看普通绑定（aotEnvCallDual），
			//    完全对齐解释器「重载表只在当前 env 可见」。
			if fl, isFast := g.topSimple[name]; isFast {
				if len(ce.Arguments) != len(fl.Parameters) {
					list := "[]any{}"
					if args != "" {
						list = "[]any{" + args + "}"
					}
					return "func() any { aotTopDefined(" + g.topDefFlags[name] + ", " + strconv.Quote(name) + "); return aotCallWrongArity(" + list + ", " + strconv.Quote(name) + ", " + strconv.Itoa(len(fl.Parameters)) + ") }()", nil
				}
				return g.topFast[name] + "(" + args + ")", nil
			}
			if len(g.envStack) == 1 && len(g.overloads[name]) > 0 {
				if args == "" {
					return "aotEnvOverCall(" + g.mainEnv + ", " + strconv.Quote(name) + ")", nil
				}
				return "aotEnvOverCallLazy(" + g.mainEnv + ", " + strconv.Quote(name) + ", func() []any { return []any{" + args + "} })", nil
			}
			if args == "" {
				return "aotEnvCallDual(" + g.currentEnv() + ", " + strconv.Quote(name) + ")", nil
			}
			return "aotEnvCallDualChecked(" + g.currentEnv() + ", " + strconv.Quote(name) + ", func() []any { return []any{" + args + "} })", nil
		}
	}
	if goVar, isVar := g.lookupVar(name); isVar {
		// 变量里存的是函数值（闭包/内置值）
		if g.isTopGlobalVar(name, goVar) || g.implicitGo[goVar] {
			owner := g.mainEnv
			if g.implicitGo[goVar] && !g.isTopGlobalVar(name, goVar) {
				owner = g.envOwner(name)
			}
			if aotGlobalHOF(name) {
				hof := aotBuiltinHelpers[name] + "(" + args + ")"
				call := "aotEnvCallDual(" + owner + ", " + strconv.Quote(name) + ")"
				if args != "" {
					call = "aotEnvCallDualChecked(" + owner + ", " + strconv.Quote(name) + ", func() []any { return []any{" + args + "} })"
				}
				return "func() any { if aotEnvHas(" + owner + ", " + strconv.Quote(name) + ") { return " + call + " }; return " + hof + " }()", nil
			}
			if aotRegularBuiltin(name) {
				call := "aotCall(aotEnvReadOr(" + owner + ", " + strconv.Quote(name) + ", aotBuiltinValue(" + strconv.Quote(name) + "))"
				if args != "" {
					call += ", " + args
				}
				return call + ")", nil
			}
			if args == "" {
				return "aotEnvCallDual(" + owner + ", " + strconv.Quote(name) + ")", nil
			}
			return "aotEnvCallDualChecked(" + owner + ", " + strconv.Quote(name) + ", func() []any { return []any{" + args + "} })", nil
		}
		if flag, hasFlag := g.localDefFlags[goVar]; hasFlag {
			callCode := "aotCall(" + goVar
			if args != "" {
				callCode += ", " + args
			}
			callCode += ")"
			fallback := "aotEnvCallDual(" + g.currentEnv() + ", " + strconv.Quote(name) + ")"
			if args != "" {
				fallback = "aotEnvCallDualChecked(" + g.currentEnv() + ", " + strconv.Quote(name) + ", func() []any { return []any{" + args + "} })"
			}
			if _, isBuiltin := aotBuiltinHelpers[name]; isBuiltin && !aotSpecialBuiltins[name] {
				fallback = "aotCall(aotEnvReadOr(" + g.currentEnv() + ", " + strconv.Quote(name) + ", aotBuiltinValue(" + strconv.Quote(name) + "))"
				if args != "" {
					fallback += ", " + args
				}
				fallback += ")"
			}
			if aotGlobalHOF(name) {
				fallback = aotBuiltinHelpers[name] + "(" + args + ")"
			}
			// 局部 let/const/import 声明执行前调用：走作用域链找外层函数（或报错）；执行后走快路径
			return "func() any { if " + flag + " { return " + callCode + " }; return " + fallback + " }()", nil
		}
		if args == "" {
			return "aotCall(" + goVar + ")", nil
		}
		return "aotCall(" + goVar + ", " + args + ")", nil
	}
	// 求值器特判的时间旅行 API（不是 builtins.go 里的内置对象，不能当值）
	switch name {
	case "mark":
		if args == "" {
			return "aotMakeMark(" + g.currentEnv() + ")", nil
		}
		return "aotMakeMark(" + g.currentEnv() + ", " + args + ")", nil
	case "restore":
		if args == "" {
			return "aotMakeMarkRestore(" + g.currentEnv() + ")", nil
		}
		return "aotMakeMarkRestore(" + g.currentEnv() + ", " + args + ")", nil
	case "diff":
		if args == "" {
			return "aotMakeMarkDiff(" + g.currentEnv() + ")", nil
		}
		return "aotMakeMarkDiff(" + g.currentEnv() + ", " + args + ")", nil
	case "startTime":
		if args == "" {
			return "aotStartTime()", nil
		}
		return "aotStartTime(" + args + ")", nil
	case "sleep":
		// 生成代码里的 sleep 走带 env 的版本：任务中阻塞时让出 GIL，醒来恢复任务上下文
		if args == "" {
			return "aotBSleepCtx(" + g.currentEnv() + ")", nil
		}
		return "aotBSleepCtx(" + g.currentEnv() + ", " + args + ")", nil
	case "close":
		if len(ce.Arguments) != 1 {
			return "aotCloseBadArgs()", nil
		}
		return "aotClose(" + args + ")", nil
	}
	if helper, ok := aotBuiltinHelpers[name]; ok {
		return helper + "(" + args + ")", nil
	}
	// 未解析到任何静态绑定/内置：运行时按当前 env 的重载表与普通绑定查询并报错（对齐解释器）
	if args == "" {
		return "aotEnvOverCall(" + g.currentEnv() + ", " + strconv.Quote(name) + ")", nil
	}
	return "aotEnvOverCallChecked(" + g.currentEnv() + ", " + strconv.Quote(name) + ", func() []any { return []any{" + args + "} })", nil
}

// emitBlockClosure 把一段语句包成独立 Go 闭包（新 flows/loopDepth，return 只退出该闭包），返回 func 表达式源码。
func (g *aotGen) emitBlockClosure(stmts []ast.Statement) (string, error) {
	savedFlows := g.flows
	savedLoop := g.loopDepth
	g.flows = nil
	g.loopDepth = 0
	body, err := g.capture(func() error {
		g.line("var _res any = nil")
		g.line("_ = _res")
		return g.emitStmts(stmts, true, false)
	})
	g.flows = savedFlows
	g.loopDepth = savedLoop
	if err != nil {
		return "", err
	}
	return "func() any {\n" + strings.TrimSpace(body) + "\n\treturn _res\n}", nil
}

// emitStartCall 生成 start(...) 调用（对齐 evalStartCall/runParallel）：
//   - 参数是调用表达式：延迟到任务内求值（任务体内生成该调用），可带自己的 else（任务完成后执行）
//   - 其它参数：先求值，必须是函数（*aotClosure），否则报「start() 第 N 个参数不是函数或函数调用，收到 类型」
//   - start() 的 else：所有任务完成、输出刷出后执行（结果仍是结果数组）
//
// 任务由运行时 aotStartRun 用互斥锁串行执行，每个任务输出进自己的缓冲，按任务顺序整段刷出。
func (g *aotGen) emitStartCall(ce *ast.CallExpression) (string, error) {
	var b strings.Builder
	b.WriteString("func() any {\n")
	b.WriteString("\tvar __tasks []aotStartTask\n")
	b.WriteString("\t_ = __tasks\n")
	if len(ce.Arguments) == 0 {
		b.WriteString("\taotFail(\"start() 至少需要一个函数或调用\")\n")
	} else {
		for i, arg := range ce.Arguments {
			if call, ok := arg.(*ast.CallExpression); ok {
				if fid, ok2 := call.Function.(*ast.Identifier); ok2 && fid.Value == "start" {
					b.WriteString("\taotFail(\"start() 里面不能再嵌套 start()\")\n")
					continue
				}
				// 任务内延迟求值的调用表达式（暂时摘掉调用挂的 else，由 elseFn 单独执行）
				perElse := call.Alternative
				call.Alternative = nil
				expr, err := g.emitExpr(call)
				call.Alternative = perElse
				if err != nil {
					return "", err
				}
				nameExpr := "nil"
				if fid, ok2 := call.Function.(*ast.Identifier); ok2 {
					if goVar, isVar := g.lookupVar(fid.Value); isVar {
						if _, isFn := g.funcs[fid.Value]; isFn && g.isTopGlobalVar(fid.Value, goVar) {
							nameExpr = "aotEnvReadSoft(" + g.mainEnv + ", " + strconv.Quote(fid.Value) + ")"
						} else {
							nameExpr = goVar
						}
					} else if _, isFn := g.funcs[fid.Value]; isFn {
						nameExpr = "aotEnvReadSoft(" + g.mainEnv + ", " + strconv.Quote(fid.Value) + ")"
					}
				}
				elseExpr := "nil"
				if perElse != nil {
					code, err := g.emitBlockClosure(perElse.Statements)
					if err != nil {
						return "", err
					}
					elseExpr = code
				}
				b.WriteString("\t__tasks = append(__tasks, aotStartTask{fn: func() any { return " + expr + " }, name: " + nameExpr + ", elseFn: " + elseExpr + "})\n")
				continue
			}
			v, err := g.emitExpr(arg)
			if err != nil {
				return "", err
			}
			tmp := g.newName("__st")
			ctmp := g.newName("__sf")
			b.WriteString("\tvar " + tmp + " any = " + v + "\n")
			b.WriteString("\tif " + ctmp + ", ok := " + tmp + ".(*aotClosure); ok {\n")
			b.WriteString("\t\t__tasks = append(__tasks, aotStartTask{fn: func() any { return aotCall(" + ctmp + ") }, name: " + ctmp + "})\n")
			b.WriteString("\t} else {\n")
			b.WriteString("\t\taotFail(fmt.Sprintf(\"start() 第 " + strconv.Itoa(i+1) + " 个参数不是函数或函数调用，收到 %s\", aotTypeName(" + tmp + ")))\n")
			b.WriteString("\t}\n")
		}
	}
	b.WriteString("\t__r := aotStartRun(__tasks)\n")
	if ce.Alternative != nil {
		code, err := g.emitBlockClosure(ce.Alternative.Statements)
		if err != nil {
			return "", err
		}
		b.WriteString("\t" + code + "()\n")
	}
	b.WriteString("\treturn __r\n}()")
	return b.String(), nil
}

// aotNodeLine 取 AST 节点的行号（只覆盖可能出现在错误信息里的类型）。
func aotNodeLine(n ast.Node) int {
	switch x := n.(type) {
	case *ast.ExpressionStatement:
		return x.Token.Line
	case *ast.LetStatement:
		return x.Token.Line
	case *ast.ConstStatement:
		return x.Token.Line
	case *ast.ReturnStatement:
		return x.Token.Line
	case *ast.BlockStatement:
		return x.Token.Line
	case *ast.IfExpression:
		return x.Token.Line
	case *ast.WhileExpression:
		return x.Token.Line
	case *ast.ForExpression:
		return x.Token.Line
	case *ast.BreakStatement:
		return x.Token.Line
	case *ast.ContinueStatement:
		return x.Token.Line
	case *ast.FunctionLiteral:
		return x.Token.Line
	case *ast.CallExpression:
		return x.Token.Line
	case *ast.Identifier:
		return x.Token.Line
	case *ast.IntegerLiteral:
		return x.Token.Line
	case *ast.BigIntLiteral:
		return x.Token.Line
	case *ast.FloatLiteral:
		return x.Token.Line
	case *ast.StringLiteral:
		return x.Token.Line
	case *ast.BooleanLiteral:
		return x.Token.Line
	case *ast.NilLiteral:
		return x.Token.Line
	case *ast.PrefixExpression:
		return x.Token.Line
	case *ast.PostfixExpression:
		return x.Token.Line
	case *ast.InfixExpression:
		return x.Token.Line
	case *ast.IndexExpression:
		return x.Token.Line
	case *ast.ArrayLiteral:
		return x.Token.Line
	case *ast.HashLiteral:
		return x.Token.Line
	case *ast.AssignExpression:
		return x.Token.Line
	case *ast.MethodCallExpression:
		return x.Token.Line
	case *ast.PropertyExpression:
		return x.Token.Line
	case *ast.ClassLiteral:
		return x.Token.Line
	case *ast.NewExpression:
		return x.Token.Line
	case *ast.ThisExpression:
		return x.Token.Line
	case *ast.SuperExpression:
		return x.Token.Line
	case *ast.MatchExpression:
		return x.Token.Line
	case *ast.TryStatement:
		return x.Token.Line
	case *ast.ThrowStatement:
		return x.Token.Line
	case *ast.ImportStatement:
		return x.Token.Line
	case *ast.ExportStatement:
		return x.Token.Line
	case *ast.TransactionStatement:
		return x.Token.Line
	case *ast.InterfaceLiteral:
		return x.Token.Line
	}
	return 0
}
