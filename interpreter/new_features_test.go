package interpreter

import (
	"strings"
	"testing"

	"chronospp/object"
)

// make 关键字
func TestMakeKeyword(t *testing.T) {
	tests := []struct{ src, want string }{
		{`make x = 42
x`, "42"},
		{`make int x = 7
x`, "7"},
		{`make string s = "hi"
s`, "hi"},
		{`make float f = 1.5
f`, "1.5"},
	}
	for _, tt := range tests {
		got := evalErrSrc(t, tt.src)
		if isError(got) {
			t.Fatalf("make 失败: %s", got.Inspect())
		}
		if got.Inspect() != tt.want {
			t.Errorf("got %s, want %s", got.Inspect(), tt.want)
		}
	}
}

// big int / big float 类型
func TestBigIntBigFloat(t *testing.T) {
	tests := []struct{ src, want string }{
		{`make big int x = 123456789012345678901234567890
x`, "123456789012345678901234567890"},
		{`make big int a = 100000000000000000000
make big int b = a + 1
b`, "100000000000000000001"},
		{`make big int a = 99999999999999999999
make big int b = a * 2
b`, "199999999999999999998"},
		{`make long x = 42
x`, "42"},
		{`make long double d = 3.5
d`, "3.5"},
		{`make big big int y = 999999999999999999999
y`, "999999999999999999999"},
	}
	for _, tt := range tests {
		got := evalErrSrc(t, tt.src)
		if isError(got) {
			t.Fatalf("big 类型失败: %s", got.Inspect())
		}
		if got.Inspect() != tt.want {
			t.Errorf("got %s, want %s", got.Inspect(), tt.want)
		}
	}
}

// BigInt 算术精确性
func TestBigIntArithmetic(t *testing.T) {
	got := evalErrSrc(t, `make big int a = 12345678901234567890
make big int b = a + a
b`)
	if isError(got) {
		t.Fatal(got.Inspect())
	}
	if got.Inspect() != "24691357802469135780" {
		t.Errorf("got %s", got.Inspect())
	}
}

// string() 函数
func TestStringFunction(t *testing.T) {
	tests := []struct{ src, want string }{
		{`string(123)`, "123"},
		{`string(1.5)`, "1.5"},
		{`string(true)`, "true"},
		{`str(456)`, "456"},
	}
	for _, tt := range tests {
		got := evalErrSrc(t, tt.src)
		if isError(got) {
			t.Fatalf("string() 失败: %s", got.Inspect())
		}
		if got.Inspect() != tt.want {
			t.Errorf("got %s, want %s", got.Inspect(), tt.want)
		}
	}
}

// stream 模块：未导入时报错
func TestStreamRequiresImport(t *testing.T) {
	got := evalErrSrc(t, `prints << "hi"`)
	if !isError(got) {
		t.Fatal("prints << 未导入 stream 时应报错")
	}
	msg := got.Inspect()
	if !strings.Contains(msg, "stream") {
		t.Errorf("错误信息应提到 stream: %s", msg)
	}
}

// stream 模块：导入后可用
func TestStreamWithImport(t *testing.T) {
	got := evalErrSrc(t, `import "stream"
prints << "ok"`)
	if isError(got) {
		t.Fatalf("导入 stream 后应正常: %s", got.Inspect())
	}
}

// 花括号列表
func TestBraceListLiteral(t *testing.T) {
	tests := []struct{ src, want string }{
		{`make a = {1, 2, 3}
a`, "[1, 2, 3]"},
		{`make a = {}
a`, "[]"},
		{`make a = {1, 2, 3}
a[0]`, "1"},
	}
	for _, tt := range tests {
		got := evalErrSrc(t, tt.src)
		if isError(got) {
			t.Fatalf("花括号列表失败: %s", got.Inspect())
		}
		if got.Inspect() != tt.want {
			t.Errorf("got %s, want %s", got.Inspect(), tt.want)
		}
	}
}

// 花括号字典仍然可用
func TestBraceHashStillWorks(t *testing.T) {
	got := evalErrSrc(t, `make h = {"x": 1, "y": 2}
h["x"]`)
	if isError(got) {
		t.Fatal(got.Inspect())
	}
	if got.Inspect() != "1" {
		t.Errorf("got %s", got.Inspect())
	}
}

// 方括号列表仍然兼容
func TestBracketListStillWorks(t *testing.T) {
	got := evalErrSrc(t, `make a = [1, 2, 3]
a[1]`)
	if isError(got) {
		t.Fatal(got.Inspect())
	}
	if got.Inspect() != "2" {
		t.Errorf("got %s", got.Inspect())
	}
}

// fn 函数带类型参数（nb.chpp 的 bug）
func TestFnTypedParams(t *testing.T) {
	got := evalErrSrc(t, `fn DTOB(int d) {
	make string b = ""
	while d > 0 {
		b = string(d % 2) + b
		d = d / 2
	}
	return b
}
DTOB(5)`)
	if isError(got) {
		t.Fatal(got.Inspect())
	}
	if got.Inspect() != "101" {
		t.Errorf("got %s, want 101", got.Inspect())
	}
}

// print 列表变量返回内容（不是内存地址）
func TestPrintListReturnsContent(t *testing.T) {
	got := evalErrSrc(t, `make a = {1, 2, 3}
a`)
	arr, ok := got.(*object.Array)
	if !ok {
		t.Fatalf("应返回 ARRAY，实际 %s", got.Type())
	}
	if len(arr.Elements) != 3 {
		t.Errorf("应有 3 个元素，实际 %d", len(arr.Elements))
	}
}
