//go:build !js

package interpreter

import (
	"bytes"
	"strings"
	"sync"
	"time"

	"chronospp/ast"
	"chronospp/object"
)

// TODO(并发): start() 用 goroutine 并行执行，每个任务在隔离子环境里跑。
// 限制与后续方向：
//   - 任务对全局变量的改动只在各自副本里，互不可见（避免 data race）
//   - print 输出加了锁，顺序不保证，但不会串行错乱
//   - 空闲时可以换成共享环境 + 读写锁，让任务之间能交换数据
//   - WASM 单线程环境没有真正的并行，那里是顺序执行（见 builtin_start_js.go）

// outputMu 保护并行任务同时写输出，避免行与行互相穿插
var outputMu sync.Mutex

// startTask 一个待并行执行的任务
type startTask struct {
	// 二选一：fn 不为空表示调用函数；expr 不为空表示求值表达式（如 add(3,4)）
	fn   *object.Function
	expr ast.Expression
	// 调用表达式对应的函数（供 close(fn) 查找），可能为空
	namedFn *object.Function
	// perTaskElse 该任务自己的 else 分支：start(a() else { ... })
	// 在这个任务完成后立刻执行，不等其它任务
	perTaskElse *ast.BlockStatement
}

// taskCancel 一个任务的取消信号
type taskCancel struct {
	mu       sync.Mutex
	canceled bool
}

func (tc *taskCancel) Cancel() {
	tc.mu.Lock()
	tc.canceled = true
	tc.mu.Unlock()
}

func (tc *taskCancel) Canceled() bool {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return tc.canceled
}

// cancelRegistry 正在运行的任务：函数名 → 取消信号
// close(fn) 会查这张表，找到就置取消标志
var cancelRegistry = struct {
	mu sync.Mutex
	m  map[*object.Function]*taskCancel
}{m: make(map[*object.Function]*taskCancel)}

func registerTask(fn *object.Function, tc *taskCancel) {
	cancelRegistry.mu.Lock()
	cancelRegistry.m[fn] = tc
	cancelRegistry.mu.Unlock()
}

func unregisterTask(fn *object.Function) {
	cancelRegistry.mu.Lock()
	delete(cancelRegistry.m, fn)
	cancelRegistry.mu.Unlock()
}

func lookupTask(fn *object.Function) *taskCancel {
	cancelRegistry.mu.Lock()
	defer cancelRegistry.mu.Unlock()
	return cancelRegistry.m[fn]
}

// evalCloseCall 处理 close(fn)：取消正在运行的 fn
//   close(fn)  → 找到对应的运行中任务，置取消标志
// 返回被取消的任务数
func evalCloseCall(args []ast.Expression, env *object.Environment) object.Object {
	if len(args) != 1 {
		return newError("close() 需要一个函数参数")
	}
	val := Eval(args[0], env)
	if isError(val) {
		return val
	}
	fn, ok := val.(*object.Function)
	if !ok {
		return newError("close() 的参数必须是函数，收到 %s", val.Type())
	}
	tc := lookupTask(fn)
	if tc == nil {
		return &object.Integer{Value: 0}   // 没在跑
	}
	tc.Cancel()
	return &object.Integer{Value: 1}
}

// runParallel 并行执行多个任务，按传入顺序返回结果数组。
// 任一任务出错时，该位置放 Error 对象，不影响其它任务。
func runParallel(tasks []startTask, env *object.Environment) object.Object {
	results := make([]object.Object, len(tasks))
	durations := make([]time.Duration, len(tasks))
	taskOutputs := make([][]byte, len(tasks))
	var wg sync.WaitGroup
	wg.Add(len(tasks))

	overallStart := time.Now()

	// 只有调用方持有 GIL 时才让出，否则不需要释放。
	// 子任务在 goroutine 里各自 AcquireGIL/ReleaseGIL，天然互斥。
	// 让出后所有子任务跑完再恢复 GIL（仅在让出过的情况下）。
	released := object.TryReleaseGIL()
	defer func() {
		if released {
			object.AcquireGIL()
		}
	}()

	// 告诉 Environment：从现在起是真并发。
	// 环境锁（envMutex）平时是空操作，这里置位后才真正生效——
	// 否则多个任务同时写共享的全局变量会触发 runtime 级 fatal。
	// 放在 goroutine 启动之前，确保每个任务跑起来时锁已经在工作。
	object.EnterParallel()
	defer object.ExitParallel()

	for i, task := range tasks {
		go func(idx int, t startTask) {
			defer wg.Done()
			taskStart := time.Now()
			defer func() {
				// 记录这个任务的实际执行时间
				durations[idx] = time.Since(taskStart)
				// 单个任务 panic 不应该拖垮整个程序
				if r := recover(); r != nil {
					results[idx] = newError("start(): 任务 %d 崩溃: %v", idx+1, r)
				}
			}()
			// 每个任务在自己的子环境里跑，避免并发写同一张 map
			childEnv := object.NewEnclosedEnvironment(env)

			// 每个任务一份独立输出缓冲：任务内的 print 先写进缓冲，
			// 全部结束后按传入顺序整段输出，避免多任务输出交错。
			var buf bytes.Buffer
			childEnv.SetOutput(&buf)
			defer func() {
				taskOutputs[idx] = buf.Bytes()
			}()

			// 挂上取消检查，让循环能响应 close()
			tc := &taskCancel{}
			childEnv.SetCancelCheck(tc.Canceled)
			// 注册到取消表：函数形态和调用表达式形态都要，close(fn) 才找得到
			if t.fn != nil {
				registerTask(t.fn, tc)
				defer unregisterTask(t.fn)
			}
			if t.namedFn != nil {
				registerTask(t.namedFn, tc)
				defer unregisterTask(t.namedFn)
			}

			if t.fn != nil {
				object.AcquireGIL()
				results[idx] = applyFunction(t.fn, nil, childEnv)
				object.ReleaseGIL()
			} else {
				// 调用表达式在这里才求值——这是并行的关键
				object.AcquireGIL()
				results[idx] = Eval(t.expr, childEnv)
				object.ReleaseGIL()
			}

			// 该任务自己的 else：完成后立刻执行
			if t.perTaskElse != nil {
				object.AcquireGIL()
				Eval(t.perTaskElse, childEnv)
				object.ReleaseGIL()
			}
		}(i, task)
	}

	wg.Wait()

	// 按传入顺序输出各任务的缓冲内容。
	// 不加锁也能保证每段完整，因为写的是同一个 outputWriter，顺序由这里决定。
	for _, out := range taskOutputs {
		if len(out) > 0 {
			outputWriter.Write(out)
		}
	}

	// 记录统计，供 startStats() 读取
	lastStartStats.PerTask = durations
	lastStartStats.Total = time.Since(overallStart)

	return &object.Array{Elements: results}
}

// evalStartCall 处理 start(...)：
//   start(fn)              → 零参数调用 fn
//   start(fn(a, b))        → 并行求值调用表达式
//   start(fn1, fn2)        → 并行跑多个
//   start(fn(1), fn(2))    → 混合
// 参数可以是函数，也可以是调用表达式；其它值报错。
func evalStartCall(args []ast.Expression, env *object.Environment) object.Object {
	if len(args) == 0 {
		return newError("start() 至少需要一个函数或调用")
	}

	tasks := make([]startTask, 0, len(args))
	for i, arg := range args {
		// 先看语法形态：调用表达式直接当作并行任务，不求值
		if call, ok := arg.(*ast.CallExpression); ok {
			// 确认被调用的是函数（而不是 start 自己嵌套），避免无限递归
			if id, ok := call.Function.(*ast.Identifier); ok && id.Value == "start" {
				return newError("start() 里面不能再嵌套 start()")
			}
			// 尝试解析出被调用的函数对象，注册进取消表，这样 close(fn) 才找得到
			var named *object.Function
			if id, ok := call.Function.(*ast.Identifier); ok {
				if v := Eval(id, env); !isError(v) {
					if f, ok2 := v.(*object.Function); ok2 {
						named = f
					}
				}
			}
			// 该调用表达式自己挂的 else
			tasks = append(tasks, startTask{
				expr:        arg,
				namedFn:     named,
				perTaskElse: call.Alternative,
			})
			continue
		}

		// 其它形态先求值，必须是函数
		val := Eval(arg, env)
		if isError(val) {
			return val
		}
		fn, ok := val.(*object.Function)
		if !ok {
			return newError("start() 第 %d 个参数不是函数或函数调用，收到 %s", i+1, val.Type())
		}
		tasks = append(tasks, startTask{fn: fn})
	}

	return runParallel(tasks, env)
}

// parallelPrint 供并行任务使用：加锁后写一行输出
func parallelPrint(s string) {
	outputMu.Lock()
	defer outputMu.Unlock()
	outputWriter.Write([]byte(strings.TrimRight(s, "\n") + "\n"))
}

// evalStartTime 实现 startTime()：读取最近一次 start() 的计时
//   startTime()   → 整体耗时（秒，浮点）
//   startTime(n)  → 第 n 个任务耗时（1 起，秒）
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
