package interpreter

import (
	"testing"

	"chronospp/object"
)

func TestMathBuiltins(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{`abs(-5)`, "5"},
		{`abs(-3.5)`, "3.5"},
		{`min(3,1,2)`, "1"},
		{`max(3,1,2)`, "3"},
		{`min([5,2,8])`, "2"},
		{`max([5,2,8])`, "8"},
		{`floor(3.7)`, "3"},
		{`ceil(3.2)`, "4"},
		{`round(3.5)`, "4"},
		{`sqrt(16)`, "4"},
		{`pow(2,10)`, "1024"},
	}
	for _, c := range cases {
		res := evalErrSrc(t, c.src)
		if isError(res) {
			t.Errorf("%s 出错: %s", c.src, res.Inspect())
			continue
		}
		if res.Inspect() != c.want {
			t.Errorf("%s = %s，期望 %s", c.src, res.Inspect(), c.want)
		}
	}
}

func TestRandomRange(t *testing.T) {
	// random(n) 应该落在 [0, n)
	for i := 0; i < 20; i++ {
		res := evalErrSrc(t, `random(10)`)
		n, ok := res.(*object.Integer)
		if !ok {
			t.Fatalf("random(10) 应该返回整数，实际 %s", res.Type())
		}
		if n.Value < 0 || n.Value >= 10 {
			t.Errorf("random(10) 越界: %d", n.Value)
		}
	}
}

func TestSortAscending(t *testing.T) {
	res := evalErrSrc(t, `sort([5,2,8,1,9])`)
	arr, ok := res.(*object.Array)
	if !ok {
		t.Fatalf("应该返回数组，实际 %s", res.Type())
	}
	want := []int64{1, 2, 5, 8, 9}
	for i, w := range want {
		v := arr.Elements[i].(*object.Integer).Value
		if v != w {
			t.Errorf("位置 %d 应该是 %d，实际 %d", i, w, v)
		}
	}
}

func TestSortDoesNotMutate(t *testing.T) {
	res := evalErrSrc(t, `
let a = [5, 2, 8]
sort(a)
a[0]
`)
	// 原数组第一个元素应该还是 5
	n, ok := res.(*object.Integer)
	if !ok {
		t.Fatalf("应该返回整数，实际 %s", res.Type())
	}
	if n.Value != 5 {
		t.Errorf("sort 不该修改原数组，a[0] 应该还是 5，实际 %d", n.Value)
	}
}

func TestSortWithComparator(t *testing.T) {
	res := evalErrSrc(t, `
sort([3, 1, 4], fn(x, y) {
    if x > y { return -1 }
    if x < y { return 1 }
    return 0
})
`)
	arr, ok := res.(*object.Array)
	if !ok {
		t.Fatalf("应该返回数组，实际 %s", res.Type())
	}
	want := []int64{4, 3, 1}
	for i, w := range want {
		v := arr.Elements[i].(*object.Integer).Value
		if v != w {
			t.Errorf("位置 %d 应该是 %d，实际 %d", i, w, v)
		}
	}
}

func TestRangeLazy(t *testing.T) {
	// 大 range 不应该 OOM，只取前几个
	res := evalErrSrc(t, `
let n = 0
for i in range(100000000) {
    n = n + 1
    if n >= 3 { break }
}
n
`)
	n, ok := res.(*object.Integer)
	if !ok {
		t.Fatalf("应该返回整数，实际 %s", res.Type())
	}
	if n.Value != 3 {
		t.Errorf("应该循环 3 次，实际 %d", n.Value)
	}
}

func TestRangeLen(t *testing.T) {
	res := evalErrSrc(t, `len(range(10))`)
	n, ok := res.(*object.Integer)
	if !ok {
		t.Fatalf("应该返回整数，实际 %s", res.Type())
	}
	if n.Value != 10 {
		t.Errorf("len(range(10)) 应该是 10，实际 %d", n.Value)
	}
}
