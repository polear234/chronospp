//go:build !js

package interpreter

import (
	"testing"

	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

func evalPerElse(t *testing.T, src string) object.Object {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	return Eval(prog, object.NewEnvironment())
}

func TestStartPerTaskElse(t *testing.T) {
	res := evalPerElse(t, `
fn a() { return 1 }
fn b() { return 2 }
start(a() else { print("A_ELSE") }, b() else { print("B_ELSE") })
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
	arr, ok := res.(*object.Array)
	if !ok {
		t.Fatalf("应该返回数组，实际 %s", res.Type())
	}
	if len(arr.Elements) != 2 {
		t.Fatalf("应该有 2 个结果，实际 %d", len(arr.Elements))
	}
	// 返回值不受 else 影响
	if v, ok := arr.Elements[0].(*object.Integer); !ok || v.Value != 1 {
		t.Errorf("第一个结果应该是 1")
	}
	if v, ok := arr.Elements[1].(*object.Integer); !ok || v.Value != 2 {
		t.Errorf("第二个结果应该是 2")
	}
}

func TestStartMixedElse(t *testing.T) {
	// 只有部分任务带 else
	res := evalPerElse(t, `
fn a() { return 1 }
fn b() { return 2 }
fn c() { return 3 }
start(
    a() else { print("A_ELSE") },
    b(),
    c() else { print("C_ELSE") }
)
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
	arr, ok := res.(*object.Array)
	if !ok || len(arr.Elements) != 3 {
		t.Fatalf("应该有 3 个结果")
	}
}

func TestStartPerElseAndOverallElse(t *testing.T) {
	// 两种 else 共存
	res := evalPerElse(t, `
fn a() { return 1 }
start(a() else { print("PER_ELSE") }) else { print("OVERALL_ELSE") }
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
}

func TestStartPerElseWithCancel(t *testing.T) {
	// 被 close 取消的任务，else 也应该执行
	res := evalPerElse(t, `
fn longTask() {
    let i = 0
    while i < 1000000000 { i = i + 1 }
    return i
}
fn killer() {
    sleep(0.1)
    return close(longTask)
}
start(
    longTask() else { print("LONG_ELSE") },
    killer()
)
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
}
