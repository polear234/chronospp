package interpreter

import (
	"testing"

	"chronospp/object"
)

func TestArrowFunction(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"单参数", `let f = x => x * 2; f(5)`, "10"},
		{"多参数", `let f = (a, b) => a + b; f(3, 4)`, "7"},
		{"无参数", `let f = () => 42; f()`, "42"},
		{"带括号单参数", `let f = (x) => x + 1; f(9)`, "10"},
		{"表达式体", `let f = x => x * 2 + 1; f(3)`, "7"},
		{"代码块体", `let f = x => { return x - 1 }; f(10)`, "9"},
		{"字符串体", `let f = () => "hi"; f()`, "hi"},
		{"嵌套调用", `let f = x => x + 1; let g = x => f(f(x)); g(1)`, "3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evalErrSrc(t, tt.src)
			if isError(got) {
				t.Fatalf("求值失败：%s", got.Inspect())
			}
			if got.Inspect() != tt.want {
				t.Errorf("得到 %s，期望 %s", got.Inspect(), tt.want)
			}
		})
	}
}

// 箭头函数配合高阶函数和管道
func TestArrowWithHigherOrder(t *testing.T) {
	got := evalErrSrc(t, `map([1,2,3], x => x * x)`)
	arr, ok := got.(*object.Array)
	if !ok {
		t.Fatalf("应该返回数组，实际 %s", got.Type())
	}
	want := []int64{1, 4, 9}
	for i, w := range want {
		v := arr.Elements[i].(*object.Integer).Value
		if v != w {
			t.Errorf("位置 %d 应该是 %d，实际 %d", i, w, v)
		}
	}
}

func TestArrowWithSortComparator(t *testing.T) {
	got := evalErrSrc(t, `sort([3,1,2], (a,b) => a - b)`)
	arr, ok := got.(*object.Array)
	if !ok {
		t.Fatalf("应该返回数组，实际 %s", got.Type())
	}
	want := []int64{1, 2, 3}
	for i, w := range want {
		v := arr.Elements[i].(*object.Integer).Value
		if v != w {
			t.Errorf("位置 %d 应该是 %d，实际 %d", i, w, v)
		}
	}
}

// 最关键：箭头函数不能破坏普通括号表达式。
// 早期实现只回滚 2 个 token，导致 (5 + 10) 被解析坏。
func TestParenStillWorksWithArrows(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"简单括号", `(5 + 10)`, "15"},
		{"括号乘", `(5 + 10) * 2`, "30"},
		{"括号嵌套", `((1 + 2) * (3 + 4))`, "21"},
		{"函数内括号", `fn f(n) { return n * 2 }; f((1 + 2) * 3)`, "18"},
		{"单标识符括号", `(42)`, "42"},
		{"多个括号相乘", `(1+2)*(3+4)`, "21"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evalErrSrc(t, tt.src)
			if isError(got) {
				t.Fatalf("括号表达式解析失败：%s", got.Inspect())
			}
			if got.Inspect() != tt.want {
				t.Errorf("得到 %s，期望 %s", got.Inspect(), tt.want)
			}
		})
	}
}
