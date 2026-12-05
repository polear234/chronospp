package interpreter

import (
	"fmt"
	"io"
	"sort"
	"time"

	"chronospp/object"
)

// applyFnForTest 由 evaluator 在 init 时注入，避免 builtinModules → newTestModule
// → applyFunction 的初始化环。
var applyFnForTest func(fn object.Object, args []object.Object, env *object.Environment) object.Object

// SetTestApplyFunc 供 evaluator 注入
func SetTestApplyFunc(f func(fn object.Object, args []object.Object, env *object.Environment) object.Object) {
	applyFnForTest = f
}

// 测试运行状态
type testState struct {
	cases    []*testCase
	current  *testCase
	serial   int
	started  time.Time
	output   io.Writer
}

type testCase struct {
	Name     string
	Passed   bool
	Failed   []string // 失败信息
	Elapsed  time.Duration
	Skipped  bool
}

var activeTestState *testState

// TestResult 单个测试的结果，供 CLI 汇总
type TestResult struct {
	Name    string
	Passed  bool
	Failed  []string
	Elapsed time.Duration
	Skipped bool
}

// StartTestRun 开始一轮测试，返回结束函数
func StartTestRun(w io.Writer) func() []TestResult {
	activeTestState = &testState{started: time.Now(), output: w}
	return func() []TestResult {
		s := activeTestState
		activeTestState = nil
		if s == nil {
			return nil
		}
		out := make([]TestResult, 0, len(s.cases))
		for _, c := range s.cases {
			out = append(out, TestResult{
				Name:    c.Name,
				Passed:  c.Passed,
				Failed:  c.Failed,
				Elapsed: c.Elapsed,
				Skipped: c.Skipped,
			})
		}
		return out
	}
}

// newTestModule 构造 test 模块：test.run / test.skip
func newTestModule() *object.Module {
	env := object.NewEnvironment()

	def := func(name string, fn func(args ...object.Object) object.Object) {
		env.Define(name, &object.Builtin{Fn: fn})
	}

	// test.run(name, fn) 或 test.run(name) 后接函数
	def("run", func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newError("test.run 需要 2 个参数（名称, 测试函数）")
		}
		nameObj, ok := args[0].(*object.String)
		if !ok {
			return newError("test.run 的第一个参数必须是测试名称（字符串）")
		}
		fn, ok := args[1].(*object.Function)
		if !ok {
			return newError("test.run 的第二个参数必须是函数")
		}
		return runTestCase(nameObj.Value, fn)
	})

	// test.skip(name, reason) 标记跳过
	def("skip", func(args ...object.Object) object.Object {
		if activeTestState == nil {
			return NIL
		}
		name := "?"
		if len(args) >= 1 {
			if s, ok := args[0].(*object.String); ok {
				name = s.Value
			}
		}
		activeTestState.cases = append(activeTestState.cases, &testCase{
			Name:    name,
			Skipped: true,
			Passed:  true,
		})
		return NIL
	})

	return &object.Module{
		Name:    "test",
		Env:     env,
		Exports: env.Snapshot(),
	}
}

// runTestCase 执行一个测试用例
func runTestCase(name string, fn *object.Function) object.Object {
	if activeTestState == nil {
		// 不在 chpp test 上下文里：直接跳过测试，不执行。
		// 这样带测试块的脚本仍能正常 chpp run / 打包运行。
		return NIL
	}

	tc := &testCase{Name: name, Passed: true}
	activeTestState.cases = append(activeTestState.cases, tc)
	activeTestState.current = tc

	begin := time.Now()
	var res object.Object
	if applyFnForTest != nil {
		res = applyFnForTest(fn, nil, nil)
	}
	tc.Elapsed = time.Since(begin)

	// 出错算测试失败
	if res != nil && res.Type() == object.ERROR_OBJ {
		tc.Passed = false
		tc.Failed = append(tc.Failed, res.Inspect())
	}

	activeTestState.current = nil
	return NIL
}

// Assert 实现 assert 逻辑，供 builtins 调用
func Assert(cond bool, msg string) object.Object {
	if activeTestState == nil {
		// 不在测试上下文里：直接报错中断
		if cond {
			return NIL
		}
		return newError("断言失败: %s", msg)
	}
	tc := activeTestState.current
	if tc == nil {
		if cond {
			return NIL
		}
		return newError("断言失败: %s", msg)
	}
	if !cond {
		tc.Passed = false
		tc.Failed = append(tc.Failed, msg)
	}
	return NIL
}

// ReportTests 打印测试结果汇总
func ReportTests(w io.Writer, results []TestResult) {
	if len(results) == 0 {
		fmt.Fprintln(w, "没有找到测试用例")
		return
	}

	passed, failed, skipped := 0, 0, 0
	var total time.Duration
	sort.SliceStable(results, func(i, j int) bool { return false })

	for _, r := range results {
		switch {
		case r.Skipped:
			skipped++
			fmt.Fprintf(w, "○ %s（跳过）\n", r.Name)
		case r.Passed:
			passed++
			fmt.Fprintf(w, "✓ %s（%s）\n", r.Name, fmtTestDur(r.Elapsed))
		default:
			failed++
			fmt.Fprintf(w, "✗ %s\n", r.Name)
			for _, f := range r.Failed {
				fmt.Fprintf(w, "    %s\n", f)
			}
		}
		total += r.Elapsed
	}

	fmt.Fprintln(w)
	if failed == 0 {
		fmt.Fprintf(w, "%d 个通过", passed)
		if skipped > 0 {
			fmt.Fprintf(w, "，%d 个跳过", skipped)
		}
		fmt.Fprintf(w, "（共 %s）\n", fmtTestDur(total))
	} else {
		fmt.Fprintf(w, "%d 个通过，%d 个失败", passed, failed)
		if skipped > 0 {
			fmt.Fprintf(w, "，%d 个跳过", skipped)
		}
		fmt.Fprintf(w, "（共 %s）\n", fmtTestDur(total))
	}
}

// fmtTestDur 格式化测试耗时
func fmtTestDur(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%.2fms", float64(d)/float64(time.Millisecond))
	}
	return fmt.Sprintf("%.0fms", float64(d)/float64(time.Millisecond))
}

// 断言函数与 test 模块放在同一文件，
// 通过 init 注入 builtins，避免 builtins 初始化时引用 applyFunction 形成环。
func init() {
	builtins["assert"] = &object.Builtin{Fn: assertFn}
	builtins["assertEq"] = &object.Builtin{Fn: assertEqFn}
	builtins["assertThrows"] = &object.Builtin{Fn: assertThrowsFn}
}

func assertFn(args ...object.Object) object.Object {
	if len(args) < 1 || len(args) > 2 {
		return newError("assert 需要 1-2 个参数")
	}
	cond := logicalTruthy(args[0])
	msg := "断言失败"
	if len(args) == 2 {
		if s, ok := args[1].(*object.String); ok {
			msg = s.Value
		}
	}
	if !cond && msg == "断言失败" {
		msg = fmt.Sprintf("期望为真，实际 %s", args[0].Inspect())
	}
	return Assert(cond, msg)
}

func assertEqFn(args ...object.Object) object.Object {
	if len(args) < 2 || len(args) > 3 {
		return newError("assertEq 需要 2-3 个参数（实际值, 期望值[, 提示]）")
	}
	ok := objectsEqual(args[0], args[1])
	msg := fmt.Sprintf("期望 %s，实际 %s", args[1].Inspect(), args[0].Inspect())
	if len(args) == 3 {
		if s, ok2 := args[2].(*object.String); ok2 {
			msg = s.Value + "：" + msg
		}
	}
	return Assert(ok, msg)
}

func assertThrowsFn(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("assertThrows 需要 1 个参数（函数）")
	}
	fn, ok := args[0].(*object.Function)
	if !ok {
		return newError("assertThrows 的参数必须是函数")
	}
	var res object.Object
	if applyFnForTest != nil {
		res = applyFnForTest(fn, nil, nil)
	}
	if res != nil && res.Type() == object.ERROR_OBJ {
		return Assert(true, "")
	}
	return Assert(false, "期望抛出错误，但没有")
}
