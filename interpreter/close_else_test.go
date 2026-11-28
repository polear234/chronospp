//go:build !js

package interpreter

import (
	"strings"
	"testing"
	"time"

	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

func evalSource(t *testing.T, src string) object.Object {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	return Eval(prog, object.NewEnvironment())
}

func TestStartElse(t *testing.T) {
	res := evalSource(t, `
fn f(n) {
    let s = 0
    let i = 0
    while i < n { s = s + i  i = i + 1 }
    return s
}
let r = start(f(1000), f(2000)) else {
    print("ELSE_RAN")
}
r
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
	arr, ok := res.(*object.Array)
	if !ok {
		t.Fatalf("start 应该返回数组，实际 %s", res.Type())
	}
	if len(arr.Elements) != 2 {
		t.Errorf("应该有 2 个结果，实际 %d", len(arr.Elements))
	}
}

func TestCloseCancelsLongTask(t *testing.T) {
	start := time.Now()
	res := evalSource(t, `
fn longTask() {
    let s = 0
    let i = 0
    while i < 1000000000 {
        s = s + i
        i = i + 1
    }
    return s
}
fn killer() {
    sleep(0.1)
    return close(longTask)
}
let r = start(longTask(), killer())
r
`)
	elapsed := time.Since(start)

	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
	// 关键：应该在 0.1 秒左右结束，而不是跑完 10 亿次
	if elapsed > 5*time.Second {
		t.Errorf("close 没生效，跑了 %v", elapsed)
	}
	arr, ok := res.(*object.Array)
	if !ok {
		t.Fatalf("应该返回数组，实际 %s", res.Type())
	}
	// 第二个任务是 close 的返回值，应该是 1（取消成功）
	if len(arr.Elements) != 2 {
		t.Fatalf("应该有 2 个结果，实际 %d", len(arr.Elements))
	}
	cancelResult, ok := arr.Elements[1].(*object.Integer)
	if !ok {
		t.Fatalf("close 应该返回整数，实际 %s", arr.Elements[1].Type())
	}
	if cancelResult.Value != 1 {
		t.Errorf("close 应该返回 1（取消成功），实际 %d", cancelResult.Value)
	}
}

func TestCloseNotRunning(t *testing.T) {
	res := evalSource(t, `
fn notRunning() { return 1 }
close(notRunning)
`)
	// 没在跑时 close 返回 0
	n, ok := res.(*object.Integer)
	if !ok {
		t.Fatalf("close 应该返回整数，实际 %s", res.Type())
	}
	if n.Value != 0 {
		t.Errorf("没在跑时 close 应该返回 0，实际 %d", n.Value)
	}
}

func TestCloseNonFunction(t *testing.T) {
	res := evalSource(t, `close(42)`)
	if !isError(res) {
		t.Error("close(42) 应该报错")
	}
	if !strings.Contains(res.Inspect(), "函数") {
		t.Errorf("错误信息应该提到函数: %s", res.Inspect())
	}
}

func TestStartElseWithCancel(t *testing.T) {
	start := time.Now()
	res := evalSource(t, `
fn longTask() {
    let s = 0
    let i = 0
    while i < 1000000000 { s = s + i  i = i + 1 }
    return s
}
fn killer() {
    sleep(0.1)
    return close(longTask)
}
let r = start(longTask(), killer()) else {
    print("DONE")
}
r
`)
	elapsed := time.Since(start)
	if elapsed > 5*time.Second {
		t.Errorf("close + else 组合没生效，跑了 %v", elapsed)
	}
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
}
