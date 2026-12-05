package main

import (
	"os"
	"path/filepath"
	"testing"

	"chronospp/ast"
	"chronospp/lexer"
	"chronospp/parser"
)

// ── explain ─────────────────────────────────────

func TestCallsSelf(t *testing.T) {
	prog := parseScript(t, `fn f(n) { return f(n-1) }`)
	fl := findFunc(t, prog, "f")
	if fl == nil {
		t.Fatal("没找到函数 f")
	}
	if !callsSelf(fl.Body, "f") {
		t.Error("应检测到递归调用")
	}
	if callsSelf(fl.Body, "other") {
		t.Error("不该检测到 other 的递归")
	}
}

func TestHasBaseCase(t *testing.T) {
	prog := parseScript(t, `fn f(n) {
    if n <= 1 { return n }
    return f(n-1)
}`)
	fl := findFunc(t, prog, "f")
	if fl == nil {
		t.Fatal("没找到函数 f")
	}
	if !hasBaseCase(fl.Body) {
		t.Error("应检测到 base case")
	}

	prog2 := parseScript(t, `fn g(n) { return g(n+1) }`)
	fl2 := findFunc(t, prog2, "g")
	if hasBaseCase(fl2.Body) {
		t.Error("不该检测到 base case")
	}
}

// ── diff ────────────────────────────────────────

func TestParseShapeFunctions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.chpp")
	os.WriteFile(path, []byte(`fn foo(x) { return x }
fn bar() { return 1 }
`), 0644)

	shape, err := parseShape(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(shape.Functions) != 2 {
		t.Errorf("函数数 = %d, want 2", len(shape.Functions))
	}
	if _, ok := shape.Functions["foo"]; !ok {
		t.Error("缺少 foo")
	}
}

func TestDiffDetectsRemovedFunction(t *testing.T) {
	dir := t.TempDir()
	oldP := filepath.Join(dir, "old.chpp")
	newP := filepath.Join(dir, "new.chpp")
	os.WriteFile(oldP, []byte(`fn keep() { return 1 }
fn gone() { return 2 }
`), 0644)
	os.WriteFile(newP, []byte(`fn keep() { return 1 }
`), 0644)

	oldShape, _ := parseShape(oldP)
	newShape, _ := parseShape(newP)

	if _, ok := newShape.Functions["gone"]; ok {
		t.Error("gone 应被删除")
	}
	if _, ok := oldShape.Functions["gone"]; !ok {
		t.Error("旧版本应有 gone")
	}
}

func TestBodyFingerprintChanges(t *testing.T) {
	fl1 := findFunc(t, parseScript(t, `fn f() { return 1 }`), "f")
	fl2 := findFunc(t, parseScript(t, `fn f() { return 2 }`), "f")
	fl3 := findFunc(t, parseScript(t, `fn f() { return 1 }`), "f")

	if bodyFingerprint(fl1.Body) == bodyFingerprint(fl2.Body) {
		t.Error("返回值不同，指纹应该不同")
	}
	if bodyFingerprint(fl1.Body) != bodyFingerprint(fl3.Body) {
		t.Error("相同代码指纹应相同")
	}
}

// ── stats ───────────────────────────────────────

func TestCyclomaticComplexity(t *testing.T) {
	fl := findFunc(t, parseScript(t, `fn simple() { return 1 }`), "simple")
	if c := cyclomaticComplexity(fl.Body); c != 1 {
		t.Errorf("简单函数复杂度 = %d, want 1", c)
	}

	fl2 := findFunc(t, parseScript(t, `fn branchy(a) {
    if a > 0 { return 1 }
    return 0
}`), "branchy")
	if c := cyclomaticComplexity(fl2.Body); c < 2 {
		t.Errorf("有 if 的函数复杂度应 >= 2，实际 %d", c)
	}
}

func TestNormalizeBlock(t *testing.T) {
	a := normalizeBlock([]string{"  make x = 1", "  return x", ""})
	b := normalizeBlock([]string{"make x = 1", "return x", "// 注释"})
	if a != b {
		t.Errorf("归一化后应相同：\n%q\n%q", a, b)
	}
}

func TestAbs(t *testing.T) {
	if abs(-5) != 5 || abs(5) != 5 || abs(0) != 0 {
		t.Error("abs 有误")
	}
}

func TestCallsSelfWithString(t *testing.T) {
	// 字符串里含函数名不该被误判为递归
	fl := findFunc(t, parseScript(t, `fn f() { return "f" }`), "f")
	if callsSelf(fl.Body, "f") {
		t.Error("字符串字面量不应算递归")
	}
}

// ── helpers ─────────────────────────────────────

func parseScript(t *testing.T, src string) *ast.Program {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("解析失败: %v", p.Errors())
	}
	return prog
}

func findFunc(t *testing.T, prog *ast.Program, name string) *ast.FunctionLiteral {
	t.Helper()
	var found *ast.FunctionLiteral
	inspectNode(prog, func(n ast.Node) bool {
		if fl, ok := n.(*ast.FunctionLiteral); ok && fl.Name == name && found == nil {
			found = fl
		}
		return true
	})
	if found == nil {
		t.Fatalf("没找到函数 %s", name)
	}
	return found
}

// ── dict 类型标注 ───────────────────────────────

func TestDictAnnotationMakesEmptyHash(t *testing.T) {
	prog := parseScript(t, `make dict d = {}`)
	ls, ok := prog.Statements[0].(*ast.LetStatement)
	if !ok {
		t.Fatal("不是 let 语句")
	}
	if ls.VarType != "dict" {
		t.Errorf("VarType = %q, want dict", ls.VarType)
	}
	if _, ok := ls.Value.(*ast.HashLiteral); !ok {
		t.Errorf("make dict d = {} 应产出 HashLiteral，实际 %T", ls.Value)
	}
}

func TestEmptyBraceStillArray(t *testing.T) {
	prog := parseScript(t, `make e = {}`)
	ls := prog.Statements[0].(*ast.LetStatement)
	if _, ok := ls.Value.(*ast.ArrayLiteral); !ok {
		t.Errorf("无标注的 {} 应保持 ArrayLiteral，实际 %T", ls.Value)
	}
}

func TestArrayAnnotationStaysArray(t *testing.T) {
	prog := parseScript(t, `make array a = {}`)
	ls := prog.Statements[0].(*ast.LetStatement)
	if _, ok := ls.Value.(*ast.ArrayLiteral); !ok {
		t.Errorf("make array a = {} 应保持 ArrayLiteral，实际 %T", ls.Value)
	}
}

