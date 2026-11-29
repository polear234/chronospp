package interpreter

import (
	"testing"

	"chronospp/object"
)

// 闭包必须捕获每轮的循环变量，而不是最后一次的值。
// 这是环境复用的经典陷阱：如果 for 循环复用同一个 loopEnv，
// 所有闭包会看到最后一次迭代的值。
func TestClosureCapturesLoopVariable(t *testing.T) {
	res := evalErrSrc(t, `
let fns = []
for i in range(3) {
    fns = fns + [fn() { return i }]
}
fns[0]() * 100 + fns[1]() * 10 + fns[2]()
`)
	n, ok := res.(*object.Integer)
	if !ok {
		t.Fatalf("应该返回整数，实际 %s", res.Type())
	}
	// 期望 0*100 + 1*10 + 2 = 12
	if n.Value != 12 {
		t.Errorf("闭包应该捕获 0/1/2，实际得到 %d", n.Value)
	}
}

// 循环体内 let 的变量每轮重新初始化，不跨轮残留
func TestLoopBodyVariableFresh(t *testing.T) {
	res := evalErrSrc(t, `
let last = -1
for i in range(3) {
    let x = i * 10
    last = x
}
last
`)
	n := res.(*object.Integer)
	if n.Value != 20 {
		t.Errorf("最后一轮 x 应该是 20，实际 %d", n.Value)
	}
}

// 循环体内定义的变量不应泄漏到外层
func TestLoopBodyVariableNotLeaked(t *testing.T) {
	res := evalErrSrc(t, `
for i in range(3) {
    let inner = i
}
inner
`)
	if !isError(res) {
		t.Errorf("inner 不该泄漏到外层，但得到了 %s", res.Inspect())
	}
}

// 数组迭代的闭包语义同上
func TestClosureCapturesArrayElement(t *testing.T) {
	res := evalErrSrc(t, `
let fns = []
for v in [10, 20, 30] {
    fns = fns + [fn() { return v }]
}
fns[0]() + fns[1]() + fns[2]()
`)
	n := res.(*object.Integer)
	if n.Value != 60 {
		t.Errorf("闭包应该捕获 10/20/30 求和 60，实际 %d", n.Value)
	}
}
