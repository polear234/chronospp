package interpreter

import (
	"bytes"
	"strings"
	"testing"

	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

// 用 OnPause 回调代替交互，验证断点命中情况
func runWithDebugger(t *testing.T, src string, breakpoints []int, steps int) (lines []int, env *object.Environment) {
	t.Helper()

	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}

	dbg := NewDebugger()
	for _, b := range breakpoints {
		dbg.SetBreakpoint(b)
	}

	var paused []int
	dbg.OnPause = func(d *Debugger, e *object.Environment) {
		paused = append(paused, d.CurLine)
		if len(paused) >= steps {
			d.Finished = true
			return
		}
		// 继续跑，等下一个断点
		d.SetStep(StepNone)
	}

	AttachDebugger(dbg)
	defer DetachDebugger()

	env = object.NewEnvironment()
	Eval(prog, env)
	return paused, env
}

func TestDebuggerBreakpoint(t *testing.T) {
	src := `let a = 1
let b = 2
let c = 3`
	lines, _ := runWithDebugger(t, src, []int{2}, 5)
	if len(lines) != 1 || lines[0] != 2 {
		t.Errorf("断点应该只在第 2 行停一次，实际停了 %v", lines)
	}
}

func TestDebuggerBreakpointInsideFunction(t *testing.T) {
	src := `fn f(n) {
    let x = n * 2
    return x
}
f(5)`
	lines, _ := runWithDebugger(t, src, []int{2}, 5)
	if len(lines) != 1 || lines[0] != 2 {
		t.Errorf("函数内断点应该只停一次，实际 %v", lines)
	}
}

func TestDebuggerMultipleLines(t *testing.T) {
	src := `let a = 1
let b = 2
let c = 3`
	lines, _ := runWithDebugger(t, src, []int{1, 3}, 5)
	if len(lines) != 2 {
		t.Fatalf("应该停两次，实际 %v", lines)
	}
	if lines[0] != 1 || lines[1] != 3 {
		t.Errorf("断点顺序不对：%v", lines)
	}
}

func TestDebuggerLocals(t *testing.T) {
	src := `let a = 1
let b = "hello"
let c = 99`
	var captured map[string]string
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()

	dbg := NewDebugger()
	dbg.SetBreakpoint(3)
	dbg.OnPause = func(d *Debugger, e *object.Environment) {
		captured = map[string]string{}
		for _, name := range e.Names() {
			if v, ok := e.Get(name); ok {
				captured[name] = v.Inspect()
			}
		}
		d.Finished = true
	}

	AttachDebugger(dbg)
	defer DetachDebugger()
	Eval(prog, object.NewEnvironment())

	if captured["a"] != "1" || captured["b"] != "hello" {
		t.Errorf("局部变量不对: %v", captured)
	}
}

func TestDebuggerStack(t *testing.T) {
	src := `fn inner() {
    let z = 1
    return z
}
fn outer() {
    return inner()
}
outer()`
	var stackDepth int
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()

	dbg := NewDebugger()
	dbg.SetBreakpoint(2) // inner 函数体内的第一行
	dbg.OnPause = func(d *Debugger, e *object.Environment) {
		stackDepth = len(d.CallStack)
		d.Finished = true
	}

	AttachDebugger(dbg)
	defer DetachDebugger()
	Eval(prog, object.NewEnvironment())

	if stackDepth < 2 {
		t.Errorf("调用栈深度应该 >= 2（inner + outer），实际 %d", stackDepth)
	}
}

func TestDebuggerNoBreakpointDoesNotPause(t *testing.T) {
	src := `let a = 1
let b = 2`
	var paused bool
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()

	dbg := NewDebugger()
	dbg.OnPause = func(d *Debugger, e *object.Environment) { paused = true }

	AttachDebugger(dbg)
	defer DetachDebugger()
	Eval(prog, object.NewEnvironment())

	if paused {
		t.Error("没设断点、没单步时不该暂停")
	}
}

func TestDebuggerPrintOutput(t *testing.T) {
	var buf bytes.Buffer
	dbg := NewDebugger()
	dbg.Out = &buf
	dbg.PushFrame("f", 3)
	dbg.PushFrame("g", 7)
	dbg.PrintStack()

	out := buf.String()
	if !strings.Contains(out, "f()") || !strings.Contains(out, "g()") {
		t.Errorf("调用栈输出不对: %s", out)
	}
}
