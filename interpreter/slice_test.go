package interpreter

import "testing"

// 切片表达式 a[lower:upper]
// 语义与 Python 一致：下界缺省 0，上界缺省长度，负数从末尾算，越界自动收敛。
func TestSliceExpression(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"字符串基本切片", `make s = "abcdef"
s[1:3]`, "bc"},
		{"字符串省略上界", `make s = "abcdef"
s[1:]`, "bcdef"},
		{"字符串省略下界", `make s = "abcdef"
s[:3]`, "abc"},
		{"字符串全切片", `make s = "abcdef"
s[:]`, "abcdef"},
		{"字符串负下界", `make s = "abcdef"
s[-2:]`, "ef"},
		{"字符串负上界", `make s = "abcdef"
s[:-2]`, "abcd"},
		{"字符串上界越界收敛", `make s = "abcdef"
s[1:100]`, "bcdef"},
		{"字符串下界大于上界", `make s = "abcdef"
s[3:1]`, ""},
		{"字符串空切片", `make s = "abcdef"
s[0:0]`, ""},
		{"字符串完全越界", `make s = "abcdef"
s[10:20]`, ""},

		{"数组基本切片", `make a = [1,2,3,4,5]
str(a[1:3])`, "[2, 3]"},
		{"数组省略上界", `make a = [1,2,3,4,5]
str(a[2:])`, "[3, 4, 5]"},
		{"数组省略下界", `make a = [1,2,3,4,5]
str(a[:2])`, "[1, 2]"},
		{"数组负下界", `make a = [1,2,3,4,5]
str(a[-2:])`, "[4, 5]"},
		{"数组空切片", `make a = [1,2,3,4,5]
str(a[2:2])`, "[]"},
		{"数组全切片", `make a = [1,2,3,4,5]
str(a[:])`, "[1, 2, 3, 4, 5]"},

		// 字符串按 rune 计数，中文安全
		{"中文按字符切", `make s = "你好世界"
s[0:2]`, "你好"},
		{"中文切片长度", `make s = "你好世界"
str(len(s[0:2]))`, "2"},
		{"中文省略下界", `make s = "你好世界"
s[2:]`, "世界"},

		// 表达式边界
		{"变量作边界", `make s = "abcdef"
make a = 1
make b = 3
s[a:b]`, "bc"},
		{"负数表达式", `make s = "abcdef"
make n = -2
s[n:]`, "ef"},

		// 原有索引行为不受影响
		{"单字符索引仍可用", `make s = "abcdef"
s[0]`, "a"},
		{"负索引仍可用", `make s = "abcdef"
s[-1]`, "f"},
		{"数组索引仍可用", `make a = [1,2,3]
a[0]`, "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evalErrSrc(t, tt.src)
			if isError(got) {
				t.Fatalf("切片失败: %s", got.Inspect())
			}
			if got.Inspect() != tt.want {
				t.Errorf("got %s, want %s", got.Inspect(), tt.want)
			}
		})
	}
}

// 切片结果是副本，修改原数组不影响已取出的切片
func TestSliceIsCopy(t *testing.T) {
	got := evalErrSrc(t, `make a = [1,2,3]
make s = a[0:2]
a[0] = 99
str(s)`)
	if isError(got) {
		t.Fatalf("切片失败: %s", got.Inspect())
	}
	if got.Inspect() != "[1, 2]" {
		t.Errorf("切片应为副本，got %s, want [1, 2]", got.Inspect())
	}
}

// 切片边界不是整数时报错
func TestSliceNonIntegerBound(t *testing.T) {
	tests := []string{
		`make s = "abc"
s["x":2]`,
		`make s = "abc"
s[1:"x"]`,
	}
	for _, src := range tests {
		got := evalErrSrc(t, src)
		if !isError(got) {
			t.Errorf("非整数边界应报错，got %s", got.Inspect())
		}
	}
}

// 不能对哈希取切片
func TestSliceUnsupportedType(t *testing.T) {
	got := evalErrSrc(t, `make h = {"a": 1}
h[0:1]`)
	if !isError(got) {
		t.Errorf("哈希切片应报错，got %s", got.Inspect())
	}
}
