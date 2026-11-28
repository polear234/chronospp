//go:build js

package interpreter

import (
	"time"

	"chronospp/ast"
	"chronospp/object"
)

// TODO(并发): WASM 是单线程环境，start() 在这里退化为顺序执行，
// 行为一致（返回结果数组），但没有真正的并行。

// evalStartCall 处理 start(...)：WASM 版顺序执行
//   start(fn)          → 调用 fn
//   start(fn(a, b))    → 求值调用表达式
//   start(fn1, fn2)    → 逐个跑
func evalStartCall(args []ast.Expression, env *object.Environment) object.Object {
	if len(args) == 0 {
		return newError("start() 至少需要一个函数或调用")
	}

	results := make([]object.Object, 0, len(args))
	durations := make([]time.Duration, 0, len(args))
	overallStart := time.Now()

	for i, arg := range args {
		// 调用表达式：直接求值
		if call, ok := arg.(*ast.CallExpression); ok {
			if id, ok := call.Function.(*ast.Identifier); ok && id.Value == "start" {
				return newError("start() 里面不能再嵌套 start()")
			}
			t0 := time.Now()
			results = append(results, Eval(arg, env))
			durations = append(durations, time.Since(t0))
			continue
		}

		val := Eval(arg, env)
		if isError(val) {
			return val
		}
		fn, ok := val.(*object.Function)
		if !ok {
			return newError("start() 第 %d 个参数不是函数或函数调用，收到 %s", i+1, val.Type())
		}
		t0 := time.Now()
		results = append(results, applyFunction(fn, nil, env))
		durations = append(durations, time.Since(t0))
	}

	// 记录统计，与 !js 版行为一致
	lastStartStats.PerTask = durations
	lastStartStats.Total = time.Since(overallStart)

	return &object.Array{Elements: results}
}

// evalStartTime 实现 startTime()：读取最近一次 start() 的计时（WASM 版）
func evalStartTime(args []ast.Expression) object.Object {
	if len(args) == 0 {
		return &object.Float{Value: float64(lastStartStats.Total.Microseconds()) / 1e6}
	}
	if len(args) != 1 {
		return newError("startTime() 最多接受一个参数")
	}
	val := Eval(args[0], nil)
	if isError(val) {
		return val
	}
	idxObj, ok := val.(*object.Integer)
	if !ok {
		return newError("startTime() 的参数必须是整数，收到 %s", val.Type())
	}
	idx := int(idxObj.Value) - 1
	if idx < 0 || idx >= len(lastStartStats.PerTask) {
		return newError("startTime(): 没有第 %d 个任务（共 %d 个）",
			idx+1, len(lastStartStats.PerTask))
	}
	return &object.Float{Value: float64(lastStartStats.PerTask[idx].Microseconds()) / 1e6}
}

// evalCloseCall WASM 版：单线程顺序执行，没有真正在跑的任务可取消
func evalCloseCall(args []ast.Expression, env *object.Environment) object.Object {
	if len(args) != 1 {
		return newError("close() 需要一个函数参数")
	}
	val := Eval(args[0], env)
	if isError(val) {
		return val
	}
	if _, ok := val.(*object.Function); !ok {
		return newError("close() 的参数必须是函数，收到 %s", val.Type())
	}
	// WASM 是顺序执行，调用 close 时目标函数不可能正在并行跑
	return &object.Integer{Value: 0}
}
