package interpreter

import (
	"strings"
	"testing"

	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

func evalErrSrc(t *testing.T, src string) object.Object {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	object.AcquireGIL()
	defer object.ReleaseGIL()
	return Eval(prog, object.NewEnvironment())
}

func TestErrorHasLineNumber(t *testing.T) {
	res := evalErrSrc(t, `let x = 1 / 0`)
	if !isError(res) {
		t.Fatal("应该报错")
	}
	err := res.(*object.Error)
	if err.Line != 1 {
		t.Errorf("行号应该是 1，实际 %d", err.Line)
	}
	if !strings.Contains(err.Inspect(), "line 1") {
		t.Errorf("错误信息应该含行号: %s", err.Inspect())
	}
}

func TestErrorHasCallStack(t *testing.T) {
	res := evalErrSrc(t, `
fn a() { b() }
fn b() { c() }
fn c() { let x = 1 / 0 }
a()
`)
	if !isError(res) {
		t.Fatal("应该报错")
	}
	err := res.(*object.Error)
	if len(err.Stack) < 3 {
		t.Fatalf("调用栈应该有至少 3 帧，实际 %d: %v", len(err.Stack), err.Stack)
	}
	// 栈里应该有 a/b/c
	names := map[string]bool{}
	for _, f := range err.Stack {
		names[f.Func] = true
	}
	for _, want := range []string{"a", "b", "c"} {
		if !names[want] {
			t.Errorf("调用栈缺少 %s: %v", want, err.Stack)
		}
	}
}

func TestErrorInspectFormat(t *testing.T) {
	res := evalErrSrc(t, `
fn f() { let x = 1 / 0 }
f()
`)
	err := res.(*object.Error)
	out := err.Inspect()
	if !strings.Contains(out, "division by zero") {
		t.Errorf("应该含错误消息: %s", out)
	}
	if !strings.Contains(out, "at f()") {
		t.Errorf("应该含调用栈: %s", out)
	}
}

func TestNoErrorNormal(t *testing.T) {
	res := evalErrSrc(t, `1 + 1`)
	if isError(res) {
		t.Errorf("不该报错: %s", res.Inspect())
	}
}
