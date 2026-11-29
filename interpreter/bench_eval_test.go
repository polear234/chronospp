package interpreter

import (
	"testing"

	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

// 只测求值，不测解析：把 AST 解析放到计时之外
func benchEvalOnly(b *testing.B, src string) {
	b.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		b.Fatalf("parse: %v", p.Errors())
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		env := object.NewEnvironment()
		if res := Eval(prog, env); isError(res) {
			b.Fatalf("eval: %s", res.Inspect())
		}
	}
}

func BenchmarkEvalWhileLoop(b *testing.B) {
	benchEvalOnly(b, `
let s = 0
let i = 0
while i < 10000 { s = s + i  i = i + 1 }
`)
}

func BenchmarkEvalForRange(b *testing.B) {
	benchEvalOnly(b, `
let s = 0
for i in range(10000) { s = s + i }
`)
}

func BenchmarkEvalFib(b *testing.B) {
	benchEvalOnly(b, `
fn fib(n) {
    if n < 2 { return n }
    return fib(n - 1) + fib(n - 2)
}
fib(15)
`)
}

func BenchmarkEvalAssign(b *testing.B) {
	benchEvalOnly(b, `
let x = 0
x = 1
x = 2
x = 3
x = 4
x = 5
`)
}
