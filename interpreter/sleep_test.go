package interpreter

import (
	"testing"
	"time"

	"chronospp/lexer"
	"chronospp/parser"
	"chronospp/object"
)

func evalSrc(t *testing.T, src string) object.Object {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	return Eval(prog, object.NewEnvironment())
}

func TestSleepSeconds(t *testing.T) {
	start := time.Now()
	res := evalSrc(t, `sleep(0.2)`)
	if isError(res) {
		t.Fatalf("sleep 出错: %s", res.Inspect())
	}
	elapsed := time.Since(start)
	if elapsed < 200*time.Millisecond {
		t.Errorf("sleep(0.2) 应该至少睡 200ms，实际 %v", elapsed)
	}
	if elapsed > 2*time.Second {
		t.Errorf("sleep(0.2) 睡太久了: %v", elapsed)
	}
}

func TestSleepNegative(t *testing.T) {
	res := evalSrc(t, `sleep(-1)`)
	if !isError(res) {
		t.Error("sleep(-1) 应该报错")
	}
}

func TestNowAndElapsed(t *testing.T) {
	res := evalSrc(t, `
let t0 = now()
sleep(0.1)
elapsed(t0)
`)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
	// elapsed 应该 >= 0.1 秒
	d, ok := res.(*object.Float)
	if !ok {
		t.Fatalf("elapsed 应该返回 Float，实际 %s", res.Type())
	}
	if d.Value < 0.09 {
		t.Errorf("elapsed 应该 >= 0.1 秒，实际 %v", d.Value)
	}
}

func TestNowIsSeconds(t *testing.T) {
	res := evalSrc(t, `now()`)
	f, ok := res.(*object.Float)
	if !ok {
		t.Fatalf("now() 应该返回 Float，实际 %s", res.Type())
	}
	// 2026 年的时间戳（秒）大约 1.79e9，毫秒会是 1.79e12
	if f.Value > 1e11 {
		t.Errorf("now() 应该是秒级时间戳，实际 %v（看起来是毫秒）", f.Value)
	}
	if f.Value < 1e9 {
		t.Errorf("now() 数值太小，不像时间戳: %v", f.Value)
	}
}

func TestParallelComputeAndSleep(t *testing.T) {
	// 一个函数计算，一个函数 sleep，验证并行：总耗时 ≈ max(两者)
	start := time.Now()
	res := evalSrc(t, `
fn compute(n) {
    let s = 0
    let i = 0
    while i < n {
        s = s + i
        i = i + 1
    }
    return s
}
fn timer(sec) {
    let t0 = now()
    sleep(sec)
    return elapsed(t0)
}
start(compute(300000), timer(0.5))
`)
	elapsed := time.Since(start)
	if isError(res) {
		t.Fatalf("出错: %s", res.Inspect())
	}
	arr, ok := res.(*object.Array)
	if !ok {
		t.Fatalf("start 应该返回数组，实际 %s", res.Type())
	}
	if len(arr.Elements) != 2 {
		t.Fatalf("应该有 2 个结果，实际 %d", len(arr.Elements))
	}
	// 睡眠任务应该真的睡了 0.5 秒左右
	sleepDur, ok := arr.Elements[1].(*object.Float)
	if !ok {
		t.Fatalf("timer 应该返回 Float，实际 %s", arr.Elements[1].Type())
	}
	if sleepDur.Value < 0.45 {
		t.Errorf("timer 应该 >= 0.5 秒，实际 %v", sleepDur.Value)
	}
	// 整体不应该明显超过「计算 + 睡眠」的和
	if elapsed > 3*time.Second {
		t.Errorf("并行没生效？总耗时 %v", elapsed)
	}
}
