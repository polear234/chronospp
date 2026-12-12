package interpreter

import (
	"testing"

	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

// BenchmarkEvalLoop 测纯解释执行：循环 + 算术 + 赋值
func BenchmarkEvalLoop(b *testing.B) {
	src := `
make sum = 0
make i = 0
while i < 1000 {
    sum = sum + i * 2
    i = i + 1
}
`
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		runBenchSource(b, src)
	}
}

// BenchmarkVarLookup 测变量查找（深层嵌套作用域）
func BenchmarkVarLookup(b *testing.B) {
	src := `
make a = 1
make f = fn() {
    make b = 2
    return fn() {
        make c = 3
        return fn() {
            make d = 4
            return a + b + c + d
        }()
    }()
}
f()
`
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		runBenchSource(b, src)
	}
}

// BenchmarkFnCall 测函数调用开销
func BenchmarkFnCall(b *testing.B) {
	src := `
fn add(x, y) { return x + y }
make s = 0
make i = 0
while i < 500 {
    s = add(s, i)
    i = i + 1
}
`
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		runBenchSource(b, src)
	}
}

// BenchmarkHashAccess 测哈希读写
func BenchmarkHashAccess(b *testing.B) {
	src := `
make m = {"a": 1, "b": 2, "c": 3}
make s = 0
make i = 0
while i < 500 {
    s = s + m["a"]
    m["b"] = i
    i = i + 1
}
`
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		runBenchSource(b, src)
	}
}

// BenchmarkArrayPush 测数组操作
func BenchmarkArrayPush(b *testing.B) {
	src := `
make arr = []
make i = 0
while i < 500 {
    arr.push(i)
    i = i + 1
}
`
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		runBenchSource(b, src)
	}
}

// runBenchSource 编译并跑一段源码，输出丢弃
func runBenchSource(b *testing.B, src string) {
	b.Helper()
	l := lexer.New(src)
	p := parser.New(l)
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		b.Fatalf("解析失败: %v", p.Errors())
	}
	env := object.NewEnvironment()
	evalProgram(program, env)
}
