//go:build !js

package interpreter

import (
	"bytes"
	"strings"
	"testing"

	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

// start() 的多个任务同时 print 时，输出必须按传入顺序整段排列，
// 不能交错、不能按完成顺序打乱。
func TestParallelOutputOrder(t *testing.T) {
	src := `
fn emit(tag, n) {
    let i = 0
    while i < n {
        print(tag + str(i))
        i = i + 1
    }
    return tag
}
start(emit("A", 3), emit("B", 3), emit("C", 3))
`
	var buf bytes.Buffer
	old := SetOutput(&buf)
	defer SetOutput(old)

	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	if res := Eval(prog, object.NewEnvironment()); isError(res) {
		t.Fatalf("eval: %s", res.Inspect())
	}

	want := "A0\nA1\nA2\nB0\nB1\nB2\nC0\nC1\nC2\n"
	if buf.String() != want {
		t.Errorf("输出顺序不对\n得到：%q\n期望：%q", buf.String(), want)
	}
}

// 任务内 print 与 prints 混用，也不能把不同任务的行穿插到一起。
func TestParallelOutputNoInterleave(t *testing.T) {
	src := `import "stream"
fn task(tag) {
    prints << tag << "-1 "
    print(tag + "-2")
    prints << tag << "-3\n"
    return tag
}
start(task("X"), task("Y"))
`
	var buf bytes.Buffer
	old := SetOutput(&buf)
	defer SetOutput(old)

	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	if res := Eval(prog, object.NewEnvironment()); isError(res) {
		t.Fatalf("eval: %s", res.Inspect())
	}

	out := buf.String()
	// X 的三段必须连续，Y 的三段必须连续
	xIdx := strings.Index(out, "X-1")
	yIdx := strings.Index(out, "Y-1")
	if xIdx < 0 || yIdx < 0 {
		t.Fatalf("输出缺少内容：%q", out)
	}
	if xIdx > yIdx {
		t.Errorf("应该先输出 X 任务的内容，实际：%q", out)
	}
	// 检查没有穿插：X 段内不应出现 Y
	xs := out[xIdx:]
	if yInX := strings.Index(xs, "Y-1"); yInX >= 0 && yInX < strings.Index(xs, "X-3") {
		t.Errorf("X 任务的输出被 Y 穿插：%q", out)
	}
}

// 不在 start() 里的 print 仍然即时输出，不受缓冲影响。
func TestNormalPrintUnbuffered(t *testing.T) {
	src := `
print("第一行")
print("第二行")
`
	var buf bytes.Buffer
	old := SetOutput(&buf)
	defer SetOutput(old)

	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	if res := Eval(prog, object.NewEnvironment()); isError(res) {
		t.Fatalf("eval: %s", res.Inspect())
	}
	if buf.String() != "第一行\n第二行\n" {
		t.Errorf("普通 print 输出不对：%q", buf.String())
	}
}
