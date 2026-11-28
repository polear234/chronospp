//go:build !js

package interpreter

import (
	"testing"

	"chronospp/lexer"
	"chronospp/parser"
	"chronospp/object"
)

func runSrc(t *testing.T, src string) object.Object {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	return Eval(prog, object.NewEnvironment())
}

func TestStartTimeBasic(t *testing.T) {
	src := `
fn work(n) {
    let s = 0
    let i = 0
    while i < n {
        s = s + i
        i = i + 1
    }
    return s
}
let r = start(work(1000), work(2000), work(3000))
let total = startTime()
let t1 = startTime(1)
`
	res := runSrc(t, src)
	if isError(res) {
		t.Fatalf("eval: %s", res.Inspect())
	}
	if len(lastStartStats.PerTask) != 3 {
		t.Fatalf("应该有 3 个任务计时，实际 %d", len(lastStartStats.PerTask))
	}
	if lastStartStats.Total <= 0 {
		t.Error("总耗时应该大于 0")
	}
	for i, d := range lastStartStats.PerTask {
		if d <= 0 {
			t.Errorf("任务 %d 的耗时应该大于 0，实际 %v", i+1, d)
		}
	}
}

func TestStartTimeNoArgs(t *testing.T) {
	runSrc(t, `fn f() { return 1 }`+"\n"+`start(f())`)
	res := evalStartTime(nil)
	f, ok := res.(*object.Float)
	if !ok {
		t.Fatalf("startTime() 应该返回 Float，实际 %s", res.Type())
	}
	if f.Value < 0 {
		t.Errorf("耗时不应该是负数: %v", f.Value)
	}
}
