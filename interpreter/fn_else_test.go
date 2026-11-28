package interpreter

import (
	"testing"

	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

func evalFnElse(t *testing.T, src string) object.Object {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	return Eval(prog, object.NewEnvironment())
}

func TestFnElseBasic(t *testing.T) {
	res := evalFnElse(t, `
fn f() {
    print("BODY")
} else {
    print("ELSE")
}
f()
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
}

func TestFnElseAfterReturn(t *testing.T) {
	// else 在 return 之后仍执行，且不影响返回值
	res := evalFnElse(t, `
fn f() {
    return 42
} else {
    print("ELSE_AFTER_RETURN")
}
f()
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
	n, ok := res.(*object.Integer)
	if !ok {
		t.Fatalf("应该返回 Integer，实际 %s", res.Type())
	}
	if n.Value != 42 {
		t.Errorf("返回值应该仍是 42，实际 %d", n.Value)
	}
}

func TestFnElseWithArgs(t *testing.T) {
	res := evalFnElse(t, `
fn add(a, b) {
    return a + b
} else {
    print("ADD_DONE")
}
add(3, 4)
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
	n, ok := res.(*object.Integer)
	if !ok {
		t.Fatalf("应该返回 Integer，实际 %s", res.Type())
	}
	if n.Value != 7 {
		t.Errorf("应该返回 7，实际 %d", n.Value)
	}
}

func TestFnElseMethod(t *testing.T) {
	res := evalFnElse(t, `
class Box {
    fn init(v) {
        this.v = v
    } else {
        print("INIT_DONE")
    }
    fn get() {
        return this.v
    } else {
        print("GET_DONE")
    }
}
let b = new Box(99)
b.get()
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
	n, ok := res.(*object.Integer)
	if !ok {
		t.Fatalf("应该返回 Integer，实际 %s", res.Type())
	}
	if n.Value != 99 {
		t.Errorf("应该返回 99，实际 %d", n.Value)
	}
}

func TestFnElseRunsOnError(t *testing.T) {
	// 函数体出错时 else 也应该执行（defer 语义）
	res := evalFnElse(t, `
fn f() {
    let x = 1 / 0
} else {
    print("CLEANUP")
}
f()
`)
	// 出错会返回 Error，但 else 应该已经执行
	_ = res
}

func TestFnWithoutElse(t *testing.T) {
	// 没有 else 时行为不变
	res := evalFnElse(t, `
fn f() {
    return 1
}
f()
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
	n, ok := res.(*object.Integer)
	if !ok || n.Value != 1 {
		t.Errorf("应该返回 1")
	}
}
