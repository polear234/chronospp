package interpreter

import (
	"testing"

	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

func runBench(b *testing.B, src string) {
	b.Helper()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := parser.New(lexer.New(src))
		prog := p.ParseProgram()
		if len(p.Errors()) > 0 {
			b.Fatalf("parse: %v", p.Errors())
		}
		env := object.NewEnvironment()
		if res := Eval(prog, env); isError(res) {
			b.Fatalf("eval: %s", res.Inspect())
		}
	}
}

// 循环基准：每轮创建 loopEnv 的开销
func BenchmarkWhileLoop(b *testing.B) {
	runBench(b, `
let s = 0
let i = 0
while i < 10000 { s = s + i  i = i + 1 }
`)
}

func BenchmarkForRangeLoop(b *testing.B) {
	runBench(b, `
let s = 0
for i in range(10000) { s = s + i }
`)
}

// 函数调用基准
func BenchmarkFunctionCall(b *testing.B) {
	runBench(b, `
fn add(a, b) { return a + b }
let s = 0
let i = 0
while i < 1000 { s = add(s, 1)  i = i + 1 }
`)
}

// 递归基准（斐波那契，经典解释器基准）
func BenchmarkFib(b *testing.B) {
	runBench(b, `
fn fib(n) {
    if n < 2 { return n }
    return fib(n - 1) + fib(n - 2)
}
fib(15)
`)
}

// 字符串拼接
func BenchmarkStringConcat(b *testing.B) {
	runBench(b, `
let s = ""
let i = 0
while i < 500 { s = s + "x"  i = i + 1 }
`)
}

// 数组操作
func BenchmarkArrayAppend(b *testing.B) {
	runBench(b, `
let a = []
let i = 0
while i < 1000 { a = a + [i]  i = i + 1 }
`)
}

// 环境创建本身（直接测对象层）
func BenchmarkNewEnclosedEnvironment(b *testing.B) {
	outer := object.NewEnvironment()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = object.NewEnclosedEnvironment(outer)
	}
}
