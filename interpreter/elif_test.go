package interpreter

import (
	"strings"
	"testing"
)

// if / elif / else 分支必须互斥：
// 命中一个分支后，不能再执行后面的 elif 或 else。
//
// 这条曾经是 bug：parseIfExpression 只检查 peekTokenIs(token.ELSE)，
// 所以 if/elif/else 链里的 elif 没被挂到同一个 IfExpression 上，
// elif 变成了独立的第二个 if，else 变成了独立的第三个语句。
// 后果：x == 1 时同时打印 "A" 和 "C"。
func TestIfElifElseMutuallyExclusive(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"命中第一个", `make x = 1
if x == 1 { print("A") } elif x == 2 { print("B") } else { print("C") }`, "A"},
		{"命中 elif", `make x = 2
if x == 1 { print("A") } elif x == 2 { print("B") } else { print("C") }`, "B"},
		{"命中 else", `make x = 3
if x == 1 { print("A") } elif x == 2 { print("B") } else { print("C") }`, "C"},

		{"多级 elif 命中首个", `make x = 1
if x == 1 { print("A") } elif x == 2 { print("B") } elif x == 3 { print("C") } else { print("D") }`, "A"},
		{"多级 elif 命中中间", `make x = 2
if x == 1 { print("A") } elif x == 2 { print("B") } elif x == 3 { print("C") } else { print("D") }`, "B"},
		{"多级 elif 命中最后", `make x = 3
if x == 1 { print("A") } elif x == 2 { print("B") } elif x == 3 { print("C") } else { print("D") }`, "C"},
		{"多级 elif 命中 else", `make x = 9
if x == 1 { print("A") } elif x == 2 { print("B") } elif x == 3 { print("C") } else { print("D") }`, "D"},

		{"else if 形式命中", `make x = 2
if x == 1 { print("A") } else if x == 2 { print("B") } else { print("C") }`, "B"},
		{"else if 形式落到 else", `make x = 5
if x == 1 { print("A") } else if x == 2 { print("B") } else { print("C") }`, "C"},

		{"换行写法的 elif", `make x = 2
if x == 1 {
    print("A")
} elif x == 2 {
    print("B")
} else {
    print("C")
}`, "B"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := strings.TrimSpace(evalStr(t, tt.src))
			if out != tt.want {
				t.Errorf("got %q, want %q", out, tt.want)
			}
		})
	}
}

// elif 分支里嵌套 if 时，外层的 else 仍然只能执行一次。
func TestElifNestedIf(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"嵌套命中", `make y = 10
if y > 20 { print("big") } elif y > 5 {
    if y > 8 { print("大") } else { print("中") }
} else { print("小") }`, "大"},
		{"嵌套落到内层 else", `make y = 6
if y > 20 { print("big") } elif y > 5 {
    if y > 8 { print("大") } else { print("中") }
} else { print("小") }`, "中"},
		{"外层 else", `make y = 1
if y > 20 { print("big") } elif y > 5 {
    if y > 8 { print("大") } else { print("中") }
} else { print("小") }`, "小"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := strings.TrimSpace(evalStr(t, tt.src))
			if out != tt.want {
				t.Errorf("got %q, want %q", out, tt.want)
			}
		})
	}
}

// 没有 else 时，命中分支后不应有多余输出。
func TestIfWithoutElse(t *testing.T) {
	out := strings.TrimSpace(evalStr(t, `make x = 1
if x == 1 { print("A") } elif x == 2 { print("B") }`))
	if out != "A" {
		t.Errorf("got %q, want %q", out, "A")
	}
}
