package interpreter

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"chronospp/ast"
	"chronospp/object"
)

// ── 调试器 ────────────────────────────────
//
// 设计目标：最小可用，不侵入求值逻辑。
// 只在 Eval 入口加一次检查，代价是一次 nil 判断。
//
// 用法（嵌入式）：
//     dbg := interpreter.NewDebugger()
//     dbg.SetBreakpoint(5)              // 第 5 行设断点
//     dbg.StepMode = interpreter.StepInto
//     interpreter.AttachDebugger(dbg)
//     interpreter.Eval(prog, env)
//
// 用法（命令行）：chpp run --debug script.chpp
// 进入简易命令行调试界面。

// StepMode 单步模式
type StepMode int

const (
	StepNone StepMode = iota // 正常运行，只在断点停
	StepInto                 // 单步进入函数
	StepOver                 // 单步跳过函数调用
	StepOut                  // 执行到当前函数返回
)

// StackFrameInfo 一帧的调试信息
type StackFrameInfo struct {
	Func string
	Line int
	File string
}

// Debugger 调试器状态
type Debugger struct {
	mu         sync.Mutex
	breakpoints map[int]bool // 行号 → 是否断点
	StepMode   StepMode
	CurLine    int
	CallStack  []StackFrameInfo
	Paused     bool
	Finished   bool

	// In/Out 调试命令的交互通道（命令行模式用）
	In  io.Reader
	Out io.Writer

	// OnPause 暂停时的回调（嵌入式用）。为 nil 时走命令行交互。
	OnPause func(d *Debugger, env *object.Environment)

	// stepOutDepth 记录 StepOut 的目标栈深度
	stepOutDepth int
	lastLine     int
}

// NewDebugger 创建调试器
func NewDebugger() *Debugger {
	return &Debugger{
		breakpoints: make(map[int]bool),
	}
}

// SetBreakpoint 在指定行设断点
func (d *Debugger) SetBreakpoint(line int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.breakpoints[line] = true
}

// ClearBreakpoint 清除某行断点
func (d *Debugger) ClearBreakpoint(line int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.breakpoints, line)
}

// ClearAllBreakpoints 清除所有断点
func (d *Debugger) ClearAllBreakpoints() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.breakpoints = make(map[int]bool)
}

// Breakpoints 返回当前所有断点行号
func (d *Debugger) Breakpoints() []int {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]int, 0, len(d.breakpoints))
	for line := range d.breakpoints {
		out = append(out, line)
	}
	return out
}

// SetStep 设置单步模式
func (d *Debugger) SetStep(m StepMode) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.StepMode = m
	if m == StepOut {
		d.stepOutDepth = len(d.CallStack)
	}
}

// ── 全局挂载点 ───────────────────────────
// 用全局变量是因为 Eval 是包级函数，签名改动会影响所有调用方。
// 同一时刻只支持一个调试器（单线程求值的前提下够用）。

var activeDebugger *Debugger

// AttachDebugger 挂上调试器
func AttachDebugger(d *Debugger) { activeDebugger = d }

// DetachDebugger 摘掉调试器
func DetachDebugger() { activeDebugger = nil }

// debuggerCheck 在每条第语句执行前调用。
// 命中断点或处于单步模式时暂停，等用户命令。
func debuggerCheck(node ast.Node, env *object.Environment) {
	d := activeDebugger
	if d == nil || d.Finished {
		return
	}

	line := nodeLine(node)
	if line <= 0 {
		return
	}

	d.mu.Lock()
	d.CurLine = line
	shouldPause := d.breakpoints[line]
	step := d.StepMode

	// 单步模式：每到一个新行就停
	if step == StepInto && line != d.lastLine {
		shouldPause = true
	}
	// StepOver：下一个不同的行就停。
	// 严格实现需要知道当前行的语句是否包含函数调用，简单起见按行处理
	// ——对绝大多数调试场景够用。
	if step == StepOver && line != d.lastLine {
		shouldPause = true
	}
	if step == StepOut && len(d.CallStack) <= d.stepOutDepth {
		shouldPause = true
	}
	if shouldPause {
		d.StepMode = StepNone // 停下后清掉单步，等用户下一步指令
	}
	d.lastLine = line
	d.mu.Unlock()

	if !shouldPause {
		return
	}

	d.mu.Lock()
	d.Paused = true
	d.mu.Unlock()

	if d.OnPause != nil {
		d.OnPause(d, env)
	} else {
		d.interactive(env)
	}

	d.mu.Lock()
	d.Paused = false
	d.mu.Unlock()
}

// interactive 命令行交互：读用户命令，直到继续执行
func (d *Debugger) interactive(env *object.Environment) {
	if d.In == nil || d.Out == nil {
		return
	}
	for {
		fmt.Fprintf(d.Out, "(debug line %d) > ", d.CurLine)
		var line string
		if _, err := fmt.Fscanln(d.In, &line); err != nil {
			// 输入结束：直接继续跑，不要挂住
			d.mu.Lock()
			d.StepMode = StepNone
			d.mu.Unlock()
			return
		}
		line = strings.TrimSpace(line)
		switch line {
		case "c", "cont", "continue":
			d.mu.Lock()
			d.StepMode = StepNone
			d.mu.Unlock()
			return
		case "n", "next":
			d.SetStep(StepOver)
			d.stepOutDepth = len(d.CallStack) - 1
			return
		case "s", "step":
			d.SetStep(StepInto)
			return
		case "o", "out":
			d.SetStep(StepOut)
			return
		case "bt", "stack":
			d.PrintStack()
		case "l", "list":
			d.PrintLocals(env)
		case "p", "print":
			var expr string
			if _, err := fmt.Fscanln(d.In, &expr); err == nil && expr != "" {
				d.PrintVar(env, expr)
			}
		case "b", "break":
			var n int
			if _, err := fmt.Fscanln(d.In, &n); err == nil && n > 0 {
				d.SetBreakpoint(n)
				fmt.Fprintf(d.Out, "断点已设在第 %d 行\n", n)
			}
		case "h", "help":
			d.PrintHelp()
		case "q", "quit":
			d.mu.Lock()
			d.Finished = true
			d.mu.Unlock()
			return
		case "":
			// 空行 = 继续
			d.mu.Lock()
			d.StepMode = StepNone
			d.mu.Unlock()
			return
		default:
			fmt.Fprintf(d.Out, "未知命令 %q，输入 h 看帮助\n", line)
		}
	}
}

// PrintStack 打印调用栈
func (d *Debugger) PrintStack() {
	if d.Out == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	fmt.Fprintln(d.Out, "调用栈：")
	for i := len(d.CallStack) - 1; i >= 0; i-- {
		f := d.CallStack[i]
		name := f.Func
		if name == "" {
			name = "<top-level>"
		}
		fmt.Fprintf(d.Out, "  #%d %s() 第 %d 行\n", len(d.CallStack)-i, name, f.Line)
	}
	if len(d.CallStack) == 0 {
		fmt.Fprintln(d.Out, "  （顶层）")
	}
}

// PrintLocals 打印当前作用域变量
func (d *Debugger) PrintLocals(env *object.Environment) {
	if d.Out == nil || env == nil {
		return
	}
	names := env.Names()
	if len(names) == 0 {
		fmt.Fprintln(d.Out, "（没有变量）")
		return
	}
	for _, name := range names {
		if v, ok := env.Get(name); ok {
			fmt.Fprintf(d.Out, "  %s = %s\n", name, v.Inspect())
		}
	}
}

// PrintVar 打印单个变量
func (d *Debugger) PrintVar(env *object.Environment, name string) {
	if d.Out == nil || env == nil {
		return
	}
	if v, ok := env.Get(name); ok {
		fmt.Fprintf(d.Out, "  %s = %s\n", name, v.Inspect())
	} else {
		fmt.Fprintf(d.Out, "  变量 %s 不存在\n", name)
	}
}

// PrintHelp 打印调试命令帮助
func (d *Debugger) PrintHelp() {
	if d.Out == nil {
		return
	}
	fmt.Fprint(d.Out, `
调试命令：
  c, continue    继续执行，直到下一个断点
  n, next        单步跳过（不进入函数）
  s, step        单步进入（进入函数）
  o, out         执行到当前函数返回
  bt, stack      显示调用栈
  l, list        显示当前变量
  p <名字>       显示某个变量
  b <行号>       在这一行设断点
  h, help        显示帮助
  q, quit        停止调试（放弃执行）
`)
}

// PushFrame 供 evaluator 调用，维护调试用的调用栈
func (d *Debugger) PushFrame(fn string, line int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.CallStack = append(d.CallStack, StackFrameInfo{Func: fn, Line: line})
}

// PopFrame 弹出调用栈
func (d *Debugger) PopFrame() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.CallStack) > 0 {
		d.CallStack = d.CallStack[:len(d.CallStack)-1]
	}
}

// Stopped 判断是否已被用户要求停止
func (d *Debugger) Stopped() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.Finished
}
