package interpreter

import (
	"strings"
	"testing"
)

// 类方法里忘了写 this. 访问字段时，报错要提示正确写法
func TestThisHintForField(t *testing.T) {
	res := evalErrSrc(t, `
class Point {
    let x = 0
    fn show() { return x }
}
let p = new Point()
p.show()
`)
	if !isError(res) {
		t.Fatal("应该报错")
	}
	msg := res.Inspect()
	if !strings.Contains(msg, "this.x") {
		t.Errorf("提示里应该建议写 this.x，实际：%s", msg)
	}
	if !strings.Contains(msg, "Point") {
		t.Errorf("提示里应该带类名，实际：%s", msg)
	}
}

// 忘写 this. 调方法时也要提示
func TestThisHintForMethod(t *testing.T) {
	res := evalErrSrc(t, `
class Dog {
    fn bark() { return "汪" }
    fn speak() { return bark() }
}
let d = new Dog()
d.speak()
`)
	if !isError(res) {
		t.Fatal("应该报错")
	}
	msg := res.Inspect()
	if !strings.Contains(msg, "this.bark()") {
		t.Errorf("提示里应该建议写 this.bark()，实际：%s", msg)
	}
}

// 普通的不存在变量仍报原来的错误，不要乱提示
func TestNoHintForUnrelatedIdentifier(t *testing.T) {
	res := evalErrSrc(t, `nope`)
	if !isError(res) {
		t.Fatal("应该报错")
	}
	msg := res.Inspect()
	if strings.Contains(msg, "this.") {
		t.Errorf("不该出现 this 提示：%s", msg)
	}
	if !strings.Contains(msg, "identifier not found: nope") {
		t.Errorf("错误信息不对：%s", msg)
	}
}

// 正确写了 this. 的代码不受影响
func TestThisAccessStillWorks(t *testing.T) {
	res := evalErrSrc(t, `
class Point {
    let x = 3
    fn show() { return this.x * 2 }
}
let p = new Point()
p.show()
`)
	if isError(res) {
		t.Fatalf("不该报错：%s", res.Inspect())
	}
	if res.Inspect() != "6" {
		t.Errorf("得到 %s，期望 6", res.Inspect())
	}
}
