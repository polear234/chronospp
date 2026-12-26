package ir

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"chronospp/ast"
	"chronospp/lexer"
	"chronospp/parser"
)

func parseForIR(t *testing.T, src string) *ast.Program {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse: %v", p.Errors())
	}
	return prog
}

func TestLowerTypedExpressionsAndFunctions(t *testing.T) {
	src := `
let a = 1 + 2
let b = 1 + 2.5
let c = "x" + 1
let d = 1 < 2
fn add(a, b) { return a + b }
let r = add(a, b)
print(r)
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 7 {
		t.Fatalf("expected 7 top-level statements (4 lets, add declaration init, let r, print), got %d", len(prog.Stmts))
	}
	want := []Type{TypeInt, TypeFloat, TypeString, TypeBool}
	for i, wt := range want {
		let, ok := prog.Stmts[i].(*LetStmt)
		if !ok {
			t.Fatalf("stmt %d not LetStmt: %T", i, prog.Stmts[i])
		}
		if got := let.Value.ExprType(); got != wt {
			t.Errorf("stmt %d type: got %v, want %v", i, got, wt)
		}
	}
	if len(prog.Funcs) != 1 || prog.Funcs[0].Name != "add" || len(prog.Funcs[0].Params) != 2 {
		t.Fatalf("unexpected functions: %+v", prog.Funcs)
	}
}

func TestLowerRejectsUnsupportedWithLine(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"top-return", "return 1\n", "return"},
		{"break-outside-loop", "break\n", "break"},
		{"import-unsupported-module", "import \"nosuchmodule\"\n", "does not support module import"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Lower(parseForIR(t, tt.src))
			if err == nil {
				t.Fatalf("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %q", err.Error(), tt.want)
			}
		})
	}
}

func TestLowerBigNumbers(t *testing.T) {
	src := "let big int x = 123456789012345678901234567890\nlet big float y = 1.5\nmake big int z\nfn f(big float b) { return b }\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) < 3 {
		t.Fatalf("expected at least 3 statements, got %d", len(prog.Stmts))
	}
	letX, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 is %T, want *LetStmt", prog.Stmts[0])
	}
	cx, ok := letX.Value.(*TypeCoerceExpr)
	if !ok || cx.TypeName != "big int" {
		t.Fatalf("x value = %#v, want TypeCoerceExpr big int", letX.Value)
	}
	if lit, ok := cx.Value.(*BigIntLit); !ok || lit.Value != "123456789012345678901234567890" {
		t.Fatalf("x literal = %#v, want BigIntLit", cx.Value)
	}
	letY, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 is %T, want *LetStmt", prog.Stmts[1])
	}
	cy, ok := letY.Value.(*TypeCoerceExpr)
	if !ok || cy.TypeName != "big float" {
		t.Fatalf("y value = %#v, want TypeCoerceExpr big float", letY.Value)
	}
	letZ, ok := prog.Stmts[2].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 2 is %T, want *LetStmt", prog.Stmts[2])
	}
	cz, ok := letZ.Value.(*TypeCoerceExpr)
	if !ok || cz.TypeName != "big int" {
		t.Fatalf("z value = %#v, want TypeCoerceExpr big int", letZ.Value)
	}
	if _, ok := cz.Value.(*IntLit); !ok {
		t.Fatalf("z zero value = %#v, want IntLit", cz.Value)
	}
	var fn *Function
	for _, f := range prog.Funcs {
		if f.Name == "f" {
			fn = f
		}
	}
	if fn == nil || len(fn.Params) != 1 || fn.Params[0].TypeHint != "big float" {
		t.Fatalf("function f = %#v, want big float param", fn)
	}
}

func TestLowerImplicitVariables(t *testing.T) {
	src := "x = 1\nfn f() {\n    y = x + 1\n    return y\n}\nprint(f())\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var xVar, yVar *Var
	for _, v := range prog.Vars {
		switch v.Name {
		case "x":
			xVar = v
		case "y":
			yVar = v
		}
	}
	if xVar == nil || !xVar.Implicit || !xVar.Global {
		t.Fatalf("x should be a global implicit variable: %#v", xVar)
	}
	if yVar == nil || !yVar.Implicit || yVar.Global || yVar.Owner != "f" {
		t.Fatalf("y should be a function-local implicit variable: %#v", yVar)
	}
	assign, ok := prog.Stmts[0].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 0 not ExprStmt: %T", prog.Stmts[0])
	}
	a, ok := assign.X.(*Assign)
	if !ok || a.Var != xVar {
		t.Fatalf("stmt 0 should assign implicit x: %#v", assign.X)
	}
}

func TestLowerExportAndLocalNamedFunctions(t *testing.T) {
	src := `export fn add(a, b) { return a + b }
fn outer(n) {
    fn inner(x) { return x + n }
    export inner
}
export add(1, 2)
export { add }
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Funcs) != 2 || prog.Funcs[0].Name != "add" || prog.Funcs[1].Name != "outer" {
		t.Fatalf("expected top-level add and outer, got %+v", prog.Funcs)
	}
	if len(prog.Lits) != 1 {
		t.Fatalf("expected one local named function literal, got %d", len(prog.Lits))
	}
	lit := prog.Lits[0]
	if lit.ClosureName != "inner" {
		t.Fatalf("literal declared name = %q, want inner", lit.ClosureName)
	}
	if len(lit.Captures) != 1 || lit.Captures[0].Name != "n" {
		t.Fatalf("expected capture of outer param n, got %+v", lit.Captures)
	}
	// Top-level export fn declarations are collected as functions and also
	// initialize their global live bindings at their source positions; the two
	// export expressions follow.
	if len(prog.Stmts) != 4 {
		t.Fatalf("expected 4 top-level statements (add init, outer init, two exports), got %d", len(prog.Stmts))
	}
	if _, ok := prog.Stmts[2].(*ExprStmt); !ok {
		t.Fatalf("export add(1, 2) should lower to ExprStmt, got %T", prog.Stmts[2])
	}
	nilStmt, ok := prog.Stmts[3].(*ExprStmt)
	if !ok {
		t.Fatalf("export { add } should lower to ExprStmt, got %T", prog.Stmts[3])
	}
	if _, ok := nilStmt.X.(*NilLit); !ok {
		t.Fatalf("export { add } should evaluate to nil, got %T", nilStmt.X)
	}
}

func TestLowerLocalNamedFunctionCapturesSelf(t *testing.T) {
	src := `fn outer(n) {
    fn fact(k) { if k <= 1 { return n } return k * fact(k - 1) }
    return fact(n)
}`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Lits) != 1 {
		t.Fatalf("expected one local named function literal, got %d", len(prog.Lits))
	}
	lit := prog.Lits[0]
	if lit.ClosureName != "fact" {
		t.Fatalf("literal declared name = %q, want fact", lit.ClosureName)
	}
	names := map[string]bool{}
	for _, c := range lit.Captures {
		names[c.Name] = true
	}
	if !names["fact"] || !names["n"] {
		t.Fatalf("expected self capture fact and outer capture n, got %+v", lit.Captures)
	}
}

func TestLowerLocalForwardFunctionRefs(t *testing.T) {
	src := `fn outer() {
    let f = fn() { return g() }
    fn g() { return 1 }
    return f()
}
fn mutual() {
    fn a(n) { if n <= 0 { return 0 }; return b(n - 1) }
    fn b(n) { if n <= 0 { return 1 }; return a(n - 1) }
    return a(4)
}`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	implicit := map[string]*Var{}
	for _, v := range prog.Vars {
		if v.Implicit {
			implicit[v.Name] = v
		}
	}
	for _, name := range []string{"g", "a", "b"} {
		if implicit[name] == nil {
			t.Fatalf("%s should be predeclared as an implicit local function cell", name)
		}
	}
	if len(prog.Lits) != 4 {
		t.Fatalf("expected closures for f/g/a/b, got %d literals", len(prog.Lits))
	}
	first := prog.Lits[0]
	if first.ClosureName != "" {
		t.Fatalf("first literal should be the anonymous closure f, got name %q", first.ClosureName)
	}
	capturedG := false
	for _, c := range first.Captures {
		if c == implicit["g"] {
			capturedG = true
		}
	}
	if !capturedG {
		t.Fatalf("closure f should capture the forward-declared g cell, got %+v", first.Captures)
	}
}

func TestLowerNamedFuncExpr(t *testing.T) {
	src := `let gv = 1
let a = fn gv() { return gv }
let m = fn m() { return 1 }
let f = fn g(n) { if n <= 0 { return 1 }; return n * g(n - 1) }
fn outer() { let h = fn rec(n) { if n <= 0 { return 0 }; return n + rec(n - 1) }; return h }
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	let := func(i int) *LetStmt {
		t.Helper()
		st, ok := prog.Stmts[i].(*LetStmt)
		if !ok {
			t.Fatalf("stmt %d not LetStmt: %T", i, prog.Stmts[i])
		}
		return st
	}
	gvLet := let(0)
	aLet := let(1)
	aDef, ok := aLet.Value.(*Assign)
	if !ok || !aDef.Define {
		t.Fatalf("a value should be Define Assign, got %#v", aLet.Value)
	}
	if aDef.Var != gvLet.Var || aDef.Var.Name != "gv" {
		t.Fatalf("named expression should reuse current gv binding, got %+v want %+v", aDef.Var, gvLet.Var)
	}
	if aLit, ok := aDef.Value.(*FunctionLit); !ok || aLit.ClosureName != "gv" {
		t.Fatalf("a define value should be named function literal gv, got %#v", aDef.Value)
	}
	mLet := let(2)
	mDef, ok := mLet.Value.(*Assign)
	if !ok || !mDef.Define || mDef.Var != mLet.Var {
		t.Fatalf("m = fn m() should define/reuse the let binding, got %#v", mLet.Value)
	}
	fLet := let(3)
	fDef, ok := fLet.Value.(*Assign)
	if !ok || !fDef.Define || fDef.Var.Name != "g" {
		t.Fatalf("f value should define g, got %#v", fLet.Value)
	}
	if fLit, ok := fDef.Value.(*FunctionLit); !ok || fLit.ClosureName != "g" {
		t.Fatalf("f define value should be named function literal g, got %#v", fDef.Value)
	}
	// 顶层全局变量不进入 Captures（C 后端直接访问 global cell）；局部递归自绑定必须被捕获。
	var outerFn *Function
	for _, fn := range prog.Funcs {
		if fn.Name == "outer" {
			outerFn = fn
		}
	}
	if outerFn == nil || len(outerFn.Body) == 0 {
		t.Fatalf("missing outer function or body")
	}
	hLet, ok := outerFn.Body[0].(*LetStmt)
	if !ok {
		t.Fatalf("outer stmt 0 not LetStmt: %T", outerFn.Body[0])
	}
	hDef, ok := hLet.Value.(*Assign)
	if !ok || !hDef.Define || hDef.Var.Name != "rec" {
		t.Fatalf("outer h value should define rec, got %#v", hLet.Value)
	}
	hLit, ok := hDef.Value.(*FunctionLit)
	if !ok || hLit.ClosureName != "rec" {
		t.Fatalf("outer h define value should be named function literal rec, got %#v", hDef.Value)
	}
	selfCapture := false
	for _, c := range hLit.Captures {
		if c == hDef.Var {
			selfCapture = true
		}
	}
	if !selfCapture {
		t.Fatalf("local recursive named expression should capture its own binding rec, got %+v", hLit.Captures)
	}
}

func TestLowerMatchExpression(t *testing.T) {
	src := `let a = 2
let b = match (a) { case 1: { "one" } case 2: { "two" } default: { "other" } }
let c = match (1) { case 1.0: { "float" } default: { "default" } }
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 3 {
		t.Fatalf("expected 3 statements, got %d", len(prog.Stmts))
	}
	let, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 not LetStmt: %T", prog.Stmts[1])
	}
	m, ok := let.Value.(*MatchExpr)
	if !ok {
		t.Fatalf("let value not MatchExpr: %T", let.Value)
	}
	if len(m.Cases) != 2 || len(m.Default) != 1 {
		t.Fatalf("expected 2 cases and 1 default, got %d/%d", len(m.Cases), len(m.Default))
	}
	if len(m.Cases[0].Body) != 1 || len(m.Cases[1].Body) != 1 {
		t.Fatalf("case bodies not lowered: %+v", m.Cases)
	}
	let2, ok := prog.Stmts[2].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 2 not LetStmt: %T", prog.Stmts[2])
	}
	m2, ok := let2.Value.(*MatchExpr)
	if !ok || len(m2.Cases) != 1 {
		t.Fatalf("stmt 2 value not MatchExpr with 1 case: %#v", let2.Value)
	}
}

func TestLowerMatchStatementEscapes(t *testing.T) {
	src := `fn f(x) {
    match (x) {
        case 1: { return 10 }
        default: { return 20 }
    }
    return 30
}
let i = 0
while i < 3 {
    i += 1
    match (i) {
        case 1: { continue }
        case 2: { break }
    }
}
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("statement match escapes should lower: %v", err)
	}
	fn := prog.Funcs[0]
	if len(fn.Body) == 0 {
		t.Fatalf("expected match statement in function body")
	}
	ms, ok := fn.Body[0].(*MatchStmt)
	if !ok {
		t.Fatalf("function body[0] = %T, want *MatchStmt", fn.Body[0])
	}
	if len(ms.Cases) != 1 || len(ms.Default) == 0 {
		t.Fatalf("expected 1 case + default, got %d/%d", len(ms.Cases), len(ms.Default))
	}
	if _, ok := ms.Cases[0].Body[0].(*ReturnStmt); !ok {
		t.Fatalf("case body[0] = %T, want *ReturnStmt", ms.Cases[0].Body[0])
	}
	if _, ok := ms.Default[0].(*ReturnStmt); !ok {
		t.Fatalf("default body[0] = %T, want *ReturnStmt", ms.Default[0])
	}
	// Top-level while body: let-free loop contains ExprStmt(assignment), MatchStmt.
	w, ok := prog.Stmts[2].(*WhileStmt)
	if !ok {
		t.Fatalf("prog.Stmts[2] = %T, want *WhileStmt", prog.Stmts[2])
	}
	var loopMatch *MatchStmt
	for _, st := range w.Body {
		if m, ok := st.(*MatchStmt); ok {
			loopMatch = m
		}
	}
	if loopMatch == nil {
		t.Fatalf("expected MatchStmt in while body, got %#v", w.Body)
	}
	if _, ok := loopMatch.Cases[0].Body[0].(*ContinueStmt); !ok {
		t.Fatalf("loop case body[0] = %T, want *ContinueStmt", loopMatch.Cases[0].Body[0])
	}
	if _, ok := loopMatch.Cases[1].Body[0].(*BreakStmt); !ok {
		t.Fatalf("loop case[1] body[0] = %T, want *BreakStmt", loopMatch.Cases[1].Body[0])
	}
}

func TestLowerMatchExpressionEscapes(t *testing.T) {
	src := `fn f(x) {
    let y = match (x) { case 1: { return 2 } default: { 3 } }
    return y
}
for i in range(2) {
    let z = match (i) { case 1: { break } case 2: { continue } default: { i } }
}
let top = match (1) { case 1: { return 5 } default: { 2 } }
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("expression match escapes should lower: %v", err)
	}
	fn := prog.Funcs[0]
	let, ok := fn.Body[0].(*LetStmt)
	if !ok {
		t.Fatalf("function body[0] = %T, want *LetStmt", fn.Body[0])
	}
	m, ok := let.Value.(*MatchExpr)
	if !ok {
		t.Fatalf("let value = %T, want *MatchExpr", let.Value)
	}
	if _, ok := m.Cases[0].Body[0].(*ReturnStmt); !ok {
		t.Fatalf("match case body[0] = %T, want *ReturnStmt", m.Cases[0].Body[0])
	}
	var fr *ForRangeStmt
	for _, st := range prog.Stmts {
		if f, ok := st.(*ForRangeStmt); ok {
			fr = f
		}
	}
	if fr == nil {
		t.Fatalf("expected ForRangeStmt in program")
	}
	var loopMatch *MatchExpr
	for _, st := range fr.Body {
		if l, ok := st.(*LetStmt); ok {
			if me, ok := l.Value.(*MatchExpr); ok {
				loopMatch = me
			}
		}
	}
	if loopMatch == nil {
		t.Fatalf("expected expression match in for body")
	}
	if _, ok := loopMatch.Cases[0].Body[0].(*BreakStmt); !ok {
		t.Fatalf("loop match case[0] body[0] = %T, want *BreakStmt", loopMatch.Cases[0].Body[0])
	}
	if _, ok := loopMatch.Cases[1].Body[0].(*ContinueStmt); !ok {
		t.Fatalf("loop match case[1] body[0] = %T, want *ContinueStmt", loopMatch.Cases[1].Body[0])
	}
	var topMatch *MatchExpr
	for _, st := range prog.Stmts {
		if l, ok := st.(*LetStmt); ok && l.Var.Name == "top" {
			if me, ok := l.Value.(*MatchExpr); ok {
				topMatch = me
			}
		}
	}
	if topMatch == nil {
		t.Fatalf("expected top-level expression match")
	}
	if _, ok := topMatch.Cases[0].Body[0].(*ReturnStmt); !ok {
		t.Fatalf("top-level match case body[0] = %T, want *ReturnStmt", topMatch.Cases[0].Body[0])
	}
}

func TestLowerMatchCapturesThroughClosure(t *testing.T) {
	src := `fn matcherFor(x) {
    return fn(v) {
        return match (v) { case 1: { x } default: { x + 100 } }
    }
}
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Lits) != 1 {
		t.Fatalf("expected 1 closure literal, got %d", len(prog.Lits))
	}
	names := map[string]bool{}
	for _, c := range prog.Lits[0].Captures {
		names[c.Name] = true
	}
	if !names["x"] {
		t.Fatalf("expected closure to capture x through match, got %+v", prog.Lits[0].Captures)
	}
}

func TestLowerMathImport(t *testing.T) {
	src := `import "math" as m
import "math"
import "math" as m
print(m.sqrt(9))
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 4 {
		t.Fatalf("expected 4 statements, got %d", len(prog.Stmts))
	}
	seenVars := map[string]int{}
	modAssigns := 0
	for _, st := range prog.Stmts[:3] {
		es, ok := st.(*ExprStmt)
		if !ok {
			t.Fatalf("import should lower to ExprStmt, got %T", st)
		}
		as, ok := es.X.(*Assign)
		if !ok {
			t.Fatalf("import should assign module value, got %T", es.X)
		}
		bm, ok := as.Value.(*BuiltinModuleExpr)
		if !ok || bm.Name != "math" {
			t.Fatalf("import value should be BuiltinModuleExpr(math), got %#v", as.Value)
		}
		seenVars[as.Var.Name]++
		modAssigns++
	}
	if modAssigns != 3 || seenVars["m"] != 2 || seenVars["math"] != 1 {
		t.Fatalf("unexpected import bindings: %+v", seenVars)
	}
	// Repeated import as m reuses the same variable.
	first := prog.Stmts[0].(*ExprStmt).X.(*Assign).Var
	third := prog.Stmts[2].(*ExprStmt).X.(*Assign).Var
	if first != third {
		t.Fatalf("repeated import of same alias should reuse variable")
	}
}

func TestLowerJsonImport(t *testing.T) {
	src := `import "json" as j
import "json"
print(j.valid("[1]"), json.stringify(json.parse("[1]")))
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 3 {
		t.Fatalf("expected 3 statements, got %d", len(prog.Stmts))
	}
	for i, want := range []string{"j", "json"} {
		as, ok := prog.Stmts[i].(*ExprStmt).X.(*Assign)
		if !ok {
			t.Fatalf("import stmt %d not Assign", i)
		}
		bm, ok := as.Value.(*BuiltinModuleExpr)
		if !ok || bm.Name != "json" {
			t.Fatalf("import stmt %d value not BuiltinModuleExpr(json): %#v", i, as.Value)
		}
		if as.Var.Name != want {
			t.Fatalf("import stmt %d bound name = %q, want %q", i, as.Var.Name, want)
		}
	}
}

func TestLowerFsImport(t *testing.T) {
	src := `import "fs" as f
import "fs"
print(f.exists("."), fs.base("a/b.txt"))
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 3 {
		t.Fatalf("expected 3 statements, got %d", len(prog.Stmts))
	}
	for i, want := range []string{"f", "fs"} {
		as, ok := prog.Stmts[i].(*ExprStmt).X.(*Assign)
		if !ok {
			t.Fatalf("import stmt %d not Assign", i)
		}
		bm, ok := as.Value.(*BuiltinModuleExpr)
		if !ok || bm.Name != "fs" {
			t.Fatalf("import stmt %d value not BuiltinModuleExpr(fs): %#v", i, as.Value)
		}
		if as.Var.Name != want {
			t.Fatalf("import stmt %d bound name = %q, want %q", i, as.Var.Name, want)
		}
	}
}

func TestLowerOsImport(t *testing.T) {
	src := `import "os" as o
import "os"
print(o.getenv("X"), os.basename("a/b.txt"))
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 3 {
		t.Fatalf("expected 3 statements, got %d", len(prog.Stmts))
	}
	for i, want := range []string{"o", "os"} {
		as, ok := prog.Stmts[i].(*ExprStmt).X.(*Assign)
		if !ok {
			t.Fatalf("import stmt %d not Assign", i)
		}
		bm, ok := as.Value.(*BuiltinModuleExpr)
		if !ok || bm.Name != "os" {
			t.Fatalf("import stmt %d value not BuiltinModuleExpr(os): %#v", i, as.Value)
		}
		if as.Var.Name != want {
			t.Fatalf("import stmt %d bound name = %q, want %q", i, as.Var.Name, want)
		}
	}
}

func TestLowerCryptoImport(t *testing.T) {
	src := `import "crypto" as c
import "crypto"
print(c.md5("x"), crypto.sha256("y"))
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 3 {
		t.Fatalf("expected 3 statements, got %d", len(prog.Stmts))
	}
	for i, want := range []string{"c", "crypto"} {
		as, ok := prog.Stmts[i].(*ExprStmt).X.(*Assign)
		if !ok {
			t.Fatalf("import stmt %d not Assign", i)
		}
		bm, ok := as.Value.(*BuiltinModuleExpr)
		if !ok || bm.Name != "crypto" {
			t.Fatalf("import stmt %d value not BuiltinModuleExpr(crypto): %#v", i, as.Value)
		}
		if as.Var.Name != want {
			t.Fatalf("import stmt %d bound name = %q, want %q", i, as.Var.Name, want)
		}
	}
}

func TestLowerTestImportAndAsserts(t *testing.T) {
	src := `import "test" as t
import "test"
test.run("x", fn() { assert(true) })
assert(1)
assertEq(1, 1)
assertThrows(fn() { throw "x" })
print(t, type(t.run))
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 7 {
		t.Fatalf("expected 7 statements, got %d", len(prog.Stmts))
	}
	for i, want := range []string{"t", "test"} {
		as, ok := prog.Stmts[i].(*ExprStmt).X.(*Assign)
		if !ok {
			t.Fatalf("import stmt %d not Assign", i)
		}
		bm, ok := as.Value.(*BuiltinModuleExpr)
		if !ok || bm.Name != "test" {
			t.Fatalf("import stmt %d value not BuiltinModuleExpr(test): %#v", i, as.Value)
		}
		if as.Var.Name != want {
			t.Fatalf("import stmt %d bound name = %q, want %q", i, as.Var.Name, want)
		}
	}
	for i, want := range []string{"assert", "assertEq", "assertThrows"} {
		call, ok := prog.Stmts[i+3].(*ExprStmt).X.(*Call)
		if !ok || call.Name != want {
			t.Fatalf("stmt %d = %#v, want Call(%s)", i+3, prog.Stmts[i+3], want)
		}
	}
}

func TestLowerTransactionStmt(t *testing.T) {
	src := `let g = 1
const c = 2
fn f(a) {
    let l = 1
    transaction {
        a = 2
        l = 3
        g = 4
        let m = c
        let n = 6
    }
}
transaction { g = 7 }
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	// Top-level transaction snapshots the live global binding of untyped fn f
	// and let g (not const c); restore puts a reassigned f back too.
	top, ok := prog.Stmts[3].(*TransactionStmt)
	if !ok {
		t.Fatalf("top stmt = %T, want *TransactionStmt", prog.Stmts[3])
	}
	if len(top.Snap) != 2 || top.Snap[0].Name != "f" || top.Snap[1].Name != "g" {
		t.Fatalf("top snap = %v, want [f g]", top.Snap)
	}
	// Function transaction snapshots parameter a and local l, excluding global g,
	// const c, and the variable n declared inside the transaction body.
	var bodyTx *TransactionStmt
	for _, st := range prog.Funcs[0].Body {
		if tx, ok := st.(*TransactionStmt); ok {
			bodyTx = tx
		}
	}
	if bodyTx == nil {
		t.Fatalf("function body has no TransactionStmt")
	}
	names := make([]string, 0, len(bodyTx.Snap))
	for _, v := range bodyTx.Snap {
		names = append(names, v.Name)
	}
	if len(names) != 2 || names[0] != "a" || names[1] != "l" {
		t.Fatalf("function snap = %v, want [a l]", names)
	}
}

func TestLowerMakeDeclarations(t *testing.T) {
	src := `make int i
make float f
make string s
make bool b
make array a
make dict d
make any x
make y
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 8 {
		t.Fatalf("expected 8 statements, got %d", len(prog.Stmts))
	}
	want := []string{"INTEGER", "FLOAT", "STRING", "BOOLEAN", "ARRAY", "HASH", "NIL", "NIL"}
	wantInput := []string{"int", "float", "string", "bool", "array", "dict", "any", ""}
	for i, st := range prog.Stmts {
		let, ok := st.(*LetStmt)
		if !ok {
			t.Fatalf("stmt %d = %T, want *LetStmt", i, st)
		}
		val := let.Value
		if tc, ok := val.(*TypeCoerceExpr); ok {
			val = tc.Value
		}
		if got := val.ExprType().String(); got != want[i] {
			t.Fatalf("stmt %d zero value type = %s, want %s", i, got, want[i])
		}
		if let.Var.InputType != wantInput[i] {
			t.Fatalf("stmt %d input type = %q, want %q", i, let.Var.InputType, wantInput[i])
		}
	}
}

func TestLowerBuiltinFunctionValues(t *testing.T) {
	src := `let f = print
let g = len
print(f, type(g))
g([1, 2])
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 4 {
		t.Fatalf("expected 4 statements, got %d", len(prog.Stmts))
	}
	for i, want := range []string{"print", "len"} {
		let, ok := prog.Stmts[i].(*LetStmt)
		if !ok {
			t.Fatalf("stmt %d = %T, want *LetStmt", i, prog.Stmts[i])
		}
		br, ok := let.Value.(*BuiltinRef)
		if !ok || br.Name != want {
			t.Fatalf("stmt %d value = %#v, want *BuiltinRef(%s)", i, let.Value, want)
		}
	}
	call, ok := prog.Stmts[3].(*ExprStmt).X.(*Call)
	if !ok || call.Name != "g" {
		t.Fatalf("stmt 3 = %#v, want Call(g)", prog.Stmts[3])
	}
	if _, ok := call.Callee.(*Ident); !ok {
		t.Fatalf("stmt 3 callee = %T, want *Ident", call.Callee)
	}
}

func TestLowerGlobalHOFAndSort(t *testing.T) {
	src := `let a = [1, 2]
print(map(a, str))
print(filter(a, fn(x) { return x > 1 }))
print(sort(a))
print(sort(a, fn(x, y) { return x - y }))
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	want := []string{"map", "filter", "sort", "sort"}
	for i, name := range want {
		est, ok := prog.Stmts[i+1].(*ExprStmt)
		if !ok {
			t.Fatalf("stmt %d = %T, want *ExprStmt", i+1, prog.Stmts[i+1])
		}
		outer, ok := est.X.(*Call)
		if !ok || outer.Name != "print" || len(outer.Args) == 0 {
			t.Fatalf("stmt %d = %#v, want print(...)", i+1, est.X)
		}
		inner, ok := outer.Args[0].(*Call)
		if !ok || inner.Name != name || inner.Callee != nil {
			t.Fatalf("stmt %d inner = %#v, want special Call(%s)", i+1, outer.Args[0], name)
		}
	}
}

func TestLowerCollectionBuiltins(t *testing.T) {
	src := `let a = [1, 2]
let b = shift(a)
unshift(a, 0)
print(keys({"k": 1}), unique(a), flatten([[1]]), zip(a, b), enumerate(a), sum(a), product(b))
let sh = shift
let pk = product
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 6 {
		t.Fatalf("expected 6 statements, got %d", len(prog.Stmts))
	}
	call, ok := prog.Stmts[1].(*LetStmt).Value.(*Call)
	if !ok || call.Name != "shift" || call.Callee != nil || len(call.Args) != 1 {
		t.Fatalf("stmt 1 value = %#v, want Call(shift)", prog.Stmts[1])
	}
	un, ok := prog.Stmts[2].(*ExprStmt).X.(*Call)
	if !ok || un.Name != "unshift" || len(un.Args) != 2 {
		t.Fatalf("stmt 2 = %#v, want Call(unshift)", prog.Stmts[2])
	}
	for i, want := range []string{"shift", "product"} {
		let, ok := prog.Stmts[4+i].(*LetStmt)
		if !ok {
			t.Fatalf("stmt %d = %T, want *LetStmt", 4+i, prog.Stmts[4+i])
		}
		br, ok := let.Value.(*BuiltinRef)
		if !ok || br.Name != want {
			t.Fatalf("stmt %d value = %#v, want *BuiltinRef(%s)", 4+i, let.Value, want)
		}
	}
}

func TestLowerMathTimeBuiltins(t *testing.T) {
	src := `let f = floor
let p = pow
let n = now
print(floor(2.5), pow(2, 3), now(), f(3.5), p(2, 4), n())
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 4 {
		t.Fatalf("expected 4 statements, got %d", len(prog.Stmts))
	}
	for i, want := range []string{"floor", "pow", "now"} {
		let, ok := prog.Stmts[i].(*LetStmt)
		if !ok {
			t.Fatalf("stmt %d = %T, want *LetStmt", i, prog.Stmts[i])
		}
		br, ok := let.Value.(*BuiltinRef)
		if !ok || br.Name != want {
			t.Fatalf("stmt %d value = %#v, want *BuiltinRef(%s)", i, let.Value, want)
		}
	}
	printCall, ok := prog.Stmts[3].(*ExprStmt).X.(*Call)
	if !ok || printCall.Name != "print" || len(printCall.Args) != 6 {
		t.Fatalf("stmt 3 = %#v, want print(...) with 6 args", prog.Stmts[3])
	}
	for i, want := range []string{"floor", "pow", "now", "f", "p", "n"} {
		call, ok := printCall.Args[i].(*Call)
		if !ok || call.Name != want {
			t.Fatalf("arg %d = %#v, want Call(%s)", i, printCall.Args[i], want)
		}
	}
}

func TestLowerInputBuiltins(t *testing.T) {
	src := `let f = input
let g = inputInt
let h = inputFloat
print(input(), input("x"), inputInt("y"), inputFloat("z"), f("a"), g("b"), h("c"))
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 4 {
		t.Fatalf("expected 4 statements, got %d", len(prog.Stmts))
	}
	for i, want := range []string{"input", "inputInt", "inputFloat"} {
		let, ok := prog.Stmts[i].(*LetStmt)
		if !ok {
			t.Fatalf("stmt %d = %T, want *LetStmt", i, prog.Stmts[i])
		}
		br, ok := let.Value.(*BuiltinRef)
		if !ok || br.Name != want {
			t.Fatalf("stmt %d value = %#v, want *BuiltinRef(%s)", i, let.Value, want)
		}
	}
	printCall, ok := prog.Stmts[3].(*ExprStmt).X.(*Call)
	if !ok || printCall.Name != "print" || len(printCall.Args) != 7 {
		t.Fatalf("stmt 3 = %#v, want print(...) with 7 args", prog.Stmts[3])
	}
	for i, want := range []string{"input", "input", "inputInt", "inputFloat", "f", "g", "h"} {
		call, ok := printCall.Args[i].(*Call)
		if !ok || call.Name != want {
			t.Fatalf("arg %d = %#v, want Call(%s)", i, printCall.Args[i], want)
		}
	}
}

func TestLowerRangeBuiltinAndForShadowing(t *testing.T) {
	src := `let r = range(3)
let f = range
print(r, len(r), f(1, 4))
for x in r { print(x) }
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	letR, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 = %T, want *LetStmt", prog.Stmts[0])
	}
	if call, ok := letR.Value.(*Call); !ok || call.Name != "range" {
		t.Fatalf("stmt 0 value = %#v, want Call(range)", letR.Value)
	}
	letF, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 = %T, want *LetStmt", prog.Stmts[1])
	}
	if br, ok := letF.Value.(*BuiltinRef); !ok || br.Name != "range" {
		t.Fatalf("stmt 1 value = %#v, want *BuiltinRef(range)", letF.Value)
	}
	if _, ok := prog.Stmts[3].(*ForEachStmt); !ok {
		t.Fatalf("stmt 3 = %T, want *ForEachStmt over range variable", prog.Stmts[3])
	}

	shadowSrc := `fn range(a) {
    return [1, 2]
}
for x in range(3) { print(x) }
`
	prog2, err := Lower(parseForIR(t, shadowSrc))
	if err != nil {
		t.Fatalf("lower shadowed range: %v", err)
	}
	if _, ok := prog2.Stmts[1].(*ForEachStmt); !ok {
		t.Fatalf("shadowed range loop = %T, want *ForEachStmt", prog2.Stmts[1])
	}
}

func TestLowerFunctionElse(t *testing.T) {
	src := `fn f(x) {
    return x
} else {
    print("alt", x)
}
let cl = fn() {
    return 1
} else {
    print("cl alt")
}
class C {
    fn m() {
        return 2
    } else {
        print("m alt")
    }
}
print(f(1), cl())
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Funcs) != 1 || len(prog.Funcs[0].Alternative) == 0 {
		t.Fatalf("top-level function alternative not lowered: %#v", prog.Funcs)
	}
	var closure, method *FunctionLit
	for _, lit := range prog.Lits {
		if lit.ClosureName == "" && lit.ThisVar == nil && lit.Name != "" && lit.Name[0] == '$' {
			if lit.ThisVar == nil && len(lit.Params) == 0 && len(lit.Alternative) > 0 {
				if closure == nil {
					closure = lit
				}
			}
		}
		if lit.ThisVar != nil && len(lit.Alternative) > 0 {
			method = lit
		}
	}
	if closure == nil {
		t.Fatalf("closure alternative not lowered: %#v", prog.Lits)
	}
	if method == nil {
		t.Fatalf("method alternative not lowered: %#v", prog.Lits)
	}
}

func TestLowerStreamImportAndTypedLets(t *testing.T) {
	src := `import "stream"
let int a = 0
let x = 1
let arr = [1]
prints << "hi" << 42 << endl
inputs >> a
try { inputs >> x } catch (e) { print(e) }
try { inputs >> arr } catch (e) { print(e) }
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	imp, ok := prog.Stmts[0].(*ExprStmt).X.(*Assign)
	if !ok {
		t.Fatalf("stream import not Assign")
	}
	bm, ok := imp.Value.(*BuiltinModuleExpr)
	if !ok || bm.Name != "stream" {
		t.Fatalf("stream import value = %#v", imp.Value)
	}
	aLet, ok := prog.Stmts[1].(*LetStmt)
	if !ok || aLet.Var.InputType != "int" {
		t.Fatalf("typed let metadata wrong: %#v", prog.Stmts[1])
	}
	if _, ok := aLet.Value.(*TypeCoerceExpr); !ok {
		t.Fatalf("typed let value should be TypeCoerceExpr, got %T", aLet.Value)
	}
	xLet := prog.Stmts[2].(*LetStmt)
	if xLet.Var.InputType != "int" || xLet.Var.InferInput {
		t.Fatalf("inferred literal let metadata wrong: %#v", xLet.Var)
	}
	arrLet := prog.Stmts[3].(*LetStmt)
	if arrLet.Var.InputType != "" || !arrLet.Var.InferInput {
		t.Fatalf("array let should be runtime-inferred: %#v", arrLet.Var)
	}
}

func TestLowerLocalModuleImportAndCache(t *testing.T) {
	dir := t.TempDir()
	modSrc := `let count = 0
fn inc() { count += 1; return count }
export fn plus(a, b) { return a + b }
`
	if err := os.WriteFile(filepath.Join(dir, "mod.chpp"), []byte(modSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	src := "import \"mod\" as m\nimport \"mod\" as m\nprint(m.inc(), m.count, m.plus(2, 3))\n"
	prog, err := LowerWithBase(parseForIR(t, src), dir)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	first, ok := prog.Stmts[0].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 0 not ExprStmt: %T", prog.Stmts[0])
	}
	as0, ok := first.X.(*Assign)
	if !ok {
		t.Fatalf("import 0 not Assign: %T", first.X)
	}
	ml0, ok := as0.Value.(*ModuleLit)
	if !ok || ml0.Entry == nil {
		t.Fatalf("import 0 not ModuleLit: %#v", as0.Value)
	}
	second := prog.Stmts[1].(*ExprStmt).X.(*Assign)
	ml1, ok := second.Value.(*ModuleLit)
	if !ok || ml1.Entry != ml0.Entry {
		t.Fatalf("repeated import should reuse cached module entry")
	}
	entry := ml0.Entry
	if len(entry.Body) == 0 {
		t.Fatalf("module entry has no body")
	}
	last, ok := entry.Body[len(entry.Body)-1].(*ExprStmt)
	if !ok {
		t.Fatalf("module entry last stmt not ExprStmt: %T", entry.Body[len(entry.Body)-1])
	}
	mc, ok := last.X.(*ModuleCreateExpr)
	if !ok {
		t.Fatalf("module entry last expr not ModuleCreateExpr: %T", last.X)
	}
	if mc.Name != "mod" {
		t.Fatalf("module display name = %q, want mod", mc.Name)
	}
	exported := map[string]bool{}
	for _, e := range mc.Exports {
		exported[e.Name] = e.Var != nil
	}
	for _, want := range []string{"count", "inc", "plus"} {
		if !exported[want] {
			t.Fatalf("module export %q missing: %+v", want, exported)
		}
	}
	if len(prog.Lits) != 3 {
		t.Fatalf("expected 2 module function closures + module entry, got %d", len(prog.Lits))
	}
}

func TestLowerLocalModuleShadowsBuiltin(t *testing.T) {
	dir := t.TempDir()
	modSrc := "let V = 7\nfn twice(x) { return x * 2 }\n"
	if err := os.WriteFile(filepath.Join(dir, "math.chpp"), []byte(modSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	prog, err := LowerWithBase(parseForIR(t, "import \"math\"\n"), dir)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	as := prog.Stmts[0].(*ExprStmt).X.(*Assign)
	ml, ok := as.Value.(*ModuleLit)
	if !ok || ml.Entry == nil {
		t.Fatalf("local math.chpp should lower as ModuleLit, got %#v", as.Value)
	}
	last := ml.Entry.Body[len(ml.Entry.Body)-1].(*ExprStmt).X.(*ModuleCreateExpr)
	if last.Name != "math" {
		t.Fatalf("module runtime name = %q, want math", last.Name)
	}
	exported := map[string]bool{}
	for _, e := range last.Exports {
		exported[e.Name] = true
	}
	if !exported["V"] || !exported["twice"] {
		t.Fatalf("local math module exports missing: %+v", exported)
	}
}

func TestLowerModuleCircularImport(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.chpp"), []byte("import \"./b.chpp\" as b\nfn fa() { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.chpp"), []byte("import \"./a.chpp\" as a\nfn fb() { return 2 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LowerWithBase(parseForIR(t, "import \"./a.chpp\"\n"), dir)
	if err == nil || !strings.Contains(err.Error(), "circular import") {
		t.Fatalf("expected circular import error, got %v", err)
	}
}

func TestLowerModuleTopLevelReturnRejected(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mod.chpp"), []byte("let x = 1\nreturn x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LowerWithBase(parseForIR(t, "import \"mod\"\n"), dir)
	if err == nil || !strings.Contains(err.Error(), "top-level return in a module") {
		t.Fatalf("expected module top-level return rejection, got %v", err)
	}
}

func TestLowerCompoundAssignAndLoopElse(t *testing.T) {
	src := "let x = 1\nx += 2\nx *= 3\nlet a = [1]\na[0] += 4\nwhile false { 1 } else { 2 }\nfor i in range(1) { 3 } else { 4 }\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if _, ok := prog.Stmts[1].(*ExprStmt).X.(*CompoundAssign); !ok {
		t.Fatalf("stmt 1 not CompoundAssign: %#v", prog.Stmts[1])
	}
	if _, ok := prog.Stmts[4].(*ExprStmt).X.(*IndexCompoundAssign); !ok {
		t.Fatalf("stmt 4 not IndexCompoundAssign: %#v", prog.Stmts[4])
	}
	w, ok := prog.Stmts[5].(*WhileStmt)
	if !ok || len(w.Else) == 0 {
		t.Fatalf("stmt 5 not WhileStmt with else: %#v", prog.Stmts[5])
	}
	f, ok := prog.Stmts[6].(*ForRangeStmt)
	if !ok || len(f.Else) == 0 {
		t.Fatalf("stmt 6 not ForRangeStmt with else: %#v", prog.Stmts[6])
	}
}

func TestLowerSliceExpression(t *testing.T) {
	src := "let a = [1, 2, 3]\nlet b = a[0:2]\nlet c = a[:1]\nlet d = a[1:]\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	put, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 not LetStmt: %T", prog.Stmts[1])
	}
	ix, ok := put.Value.(*Index)
	if !ok || !ix.IsSlice || ix.Index == nil || ix.Upper == nil {
		t.Fatalf("expected slice Index, got %#v", put.Value)
	}
}

func TestLowerSliceAssignment(t *testing.T) {
	src := "let a = [1, 2, 3]\na[0:2] = 9\na[1:3] += 4\na[:] = 7\na[0:missing] = 8\nlet h = {\"k\": 1}\nh[\"k\":2] = 3\nlet d = [1]\nd[0:1] = [5]\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	exprAt := func(i int) Expr {
		t.Helper()
		st, ok := prog.Stmts[i].(*ExprStmt)
		if !ok {
			t.Fatalf("stmt %d not ExprStmt: %T", i, prog.Stmts[i])
		}
		return st.X
	}
	ia, ok := exprAt(1).(*IndexAssign)
	if !ok {
		t.Fatalf("stmt 1 not IndexAssign: %T", exprAt(1))
	}
	if _, ok := ia.Index.(*IntLit); !ok {
		t.Fatalf("slice assignment index should be lower bound IntLit, got %T", ia.Index)
	}
	ica, ok := exprAt(2).(*IndexCompoundAssign)
	if !ok || ica.Op != "+" {
		t.Fatalf("stmt 2 not IndexCompoundAssign +: %T", exprAt(2))
	}
	if _, ok := ica.Index.(*IntLit); !ok {
		t.Fatalf("slice compound index should be lower bound IntLit, got %T", ica.Index)
	}
	iaNil, ok := exprAt(3).(*IndexAssign)
	if !ok {
		t.Fatalf("stmt 3 not IndexAssign: %T", exprAt(3))
	}
	if _, ok := iaNil.Index.(*NilLit); !ok {
		t.Fatalf("a[:] assignment index should be NilLit, got %T", iaNil.Index)
	}
	// 上界表达式（缺失变量）不求值也不参与 lower，切片赋值仍可编译。
	iaUpper, ok := exprAt(4).(*IndexAssign)
	if !ok {
		t.Fatalf("stmt 4 not IndexAssign: %T", exprAt(4))
	}
	if _, ok := iaUpper.Index.(*IntLit); !ok {
		t.Fatalf("stmt 4 index should be IntLit, got %T", iaUpper.Index)
	}
	ih, ok := exprAt(6).(*IndexAssign)
	if !ok {
		t.Fatalf("stmt 6 not IndexAssign: %T", exprAt(6))
	}
	if _, ok := ih.Index.(*StringLit); !ok {
		t.Fatalf("hash slice assignment index should be StringLit, got %T", ih.Index)
	}
	id, ok := exprAt(8).(*IndexAssign)
	if !ok {
		t.Fatalf("stmt 8 not IndexAssign: %T", exprAt(8))
	}
	if _, ok := id.Value.(*ArrayLit); !ok {
		t.Fatalf("array value should lower as ArrayLit, got %T", id.Value)
	}
}

func TestLowerArrayAndForEach(t *testing.T) {
	src := "let a = [1, 2]\na[0] = 3\nfor x in a { print(x) }\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	let, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 not LetStmt: %T", prog.Stmts[0])
	}
	if let.Value.ExprType() != TypeArray {
		t.Fatalf("array literal type = %v", let.Value.ExprType())
	}
	if _, ok := prog.Stmts[1].(*ExprStmt); !ok {
		t.Fatalf("stmt 1 not ExprStmt: %T", prog.Stmts[1])
	}
	if _, ok := prog.Stmts[2].(*ForEachStmt); !ok {
		t.Fatalf("stmt 2 not ForEachStmt: %T", prog.Stmts[2])
	}
}

func TestLowerMethodCall(t *testing.T) {
	src := "let s = \"abc\"\nprint(s.upper(), s.slice(0, 1))\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	call, ok := prog.Stmts[1].(*ExprStmt).X.(*Call)
	if !ok {
		t.Fatalf("stmt 1 not Call: %T", prog.Stmts[1])
	}
	up, ok := call.Args[0].(*MethodCall)
	if !ok || up.Method != "upper" || up.Typ != TypeString {
		t.Fatalf("arg 0 not string MethodCall upper: %#v", call.Args[0])
	}
	sl, ok := call.Args[1].(*MethodCall)
	if !ok || sl.Method != "slice" || len(sl.Args) != 2 {
		t.Fatalf("arg 1 not MethodCall slice with 2 args: %#v", call.Args[1])
	}
}

func TestLowerMethodCallAllowsUserMethods(t *testing.T) {
	prog, err := Lower(parseForIR(t, "let a = [1]\nprint(a.nope())\nlet s = \"x\"\nprint(s.upper(1))\n"))
	if err != nil {
		t.Fatalf("method calls should lower for runtime dispatch: %v", err)
	}
	call, ok := prog.Stmts[1].(*ExprStmt).X.(*Call)
	if !ok {
		t.Fatalf("stmt 1 not Call: %T", prog.Stmts[1])
	}
	mc, ok := call.Args[0].(*MethodCall)
	if !ok || mc.Method != "nope" || mc.Typ != TypeDyn {
		t.Fatalf("user method call should lower with Dyn type: %#v", call.Args[0])
	}
}

func TestLowerHashLiteralAndEmptyDict(t *testing.T) {
	src := "let h = {\"a\": 1, \"b\": 2}\nlet dict e = {}\nprint(h[\"a\"], e)\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	h, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 not LetStmt: %T", prog.Stmts[0])
	}
	hl, ok := h.Value.(*HashLit)
	if !ok || hl.ExprType() != TypeHash || len(hl.Pairs) != 2 {
		t.Fatalf("expected 2-pair HashLit, got %#v", h.Value)
	}
	e, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 not LetStmt: %T", prog.Stmts[1])
	}
	ev := e.Value
	if tc, ok := ev.(*TypeCoerceExpr); ok {
		ev = tc.Value
	}
	eh, ok := ev.(*HashLit)
	if !ok || len(eh.Pairs) != 0 {
		t.Fatalf("let dict e = {} should lower to empty HashLit, got %#v", e.Value)
	}
}

func TestLowerFunctionLiteralCaptures(t *testing.T) {
	src := "fn builder(a) {\n    let x = 10\n    return fn(b) { return a + b + x }\n}\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Lits) != 1 {
		t.Fatalf("expected 1 literal, got %d", len(prog.Lits))
	}
	lit := prog.Lits[0]
	caps := map[string]bool{}
	for _, v := range lit.Captures {
		caps[v.Name] = true
	}
	if !caps["a"] || !caps["x"] || len(caps) != 2 {
		t.Fatalf("literal captures = %v, want a and x", caps)
	}
	if lit.EnvID == 0 {
		t.Fatal("literal should have its own environment id")
	}
}

func TestLowerNestedLiteralCapturePropagation(t *testing.T) {
	src := "fn outer(a) {\n    return fn(b) {\n        return fn(c) { return a + b + c }\n    }\n}\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Lits) != 2 {
		t.Fatalf("expected 2 literals, got %d", len(prog.Lits))
	}
	// prog.Lits 顺序为内层先（降低时先完成），外层后。
	inner, outer := prog.Lits[0], prog.Lits[1]
	names := func(vs []*Var) map[string]bool {
		m := map[string]bool{}
		for _, v := range vs {
			m[v.Name] = true
		}
		return m
	}
	ic, oc := names(inner.Captures), names(outer.Captures)
	if !ic["a"] || !ic["b"] || len(ic) != 2 {
		t.Fatalf("inner captures = %v, want a and b", ic)
	}
	if !oc["a"] || len(oc) != 1 {
		t.Fatalf("outer captures = %v, want a (propagated for inner)", oc)
	}
}

func TestLowerFuncRefAndDynamicCall(t *testing.T) {
	src := "fn add(a, b) { return a + b }\nlet f = add\nprint(f(2, 3))\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	fnInit, ok := prog.Stmts[0].(*ExprStmt).X.(*Assign)
	if !ok || !fnInit.Define || fnInit.Value == nil {
		t.Fatalf("stmt 0 should initialize add's live binding, got %#v", prog.Stmts[0])
	}
	if _, ok := fnInit.Value.(*FuncRef); !ok {
		t.Fatalf("stmt 0 value should be FuncRef(add), got %T", fnInit.Value)
	}
	let, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 not LetStmt: %T", prog.Stmts[1])
	}
	if _, ok := let.Value.(*Ident); !ok {
		t.Fatalf("let f = add should read add's live binding (Ident), got %T", let.Value)
	}
	call, ok := prog.Stmts[2].(*ExprStmt).X.(*Call)
	if !ok {
		t.Fatalf("stmt 2 not Call: %#v", prog.Stmts[2])
	}
	dyn, ok := call.Args[0].(*Call)
	if !ok || dyn.Callee == nil {
		t.Fatalf("f(2, 3) should be a dynamic call with Callee, got %#v", call.Args[0])
	}
}

func TestLowerTryStatementAndCatchCapture(t *testing.T) {
	src := "fn f() {\n    try { throw \"x\" } catch (e) { return fn() { return e } }\n}\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Funcs) != 1 || len(prog.Funcs[0].Body) != 1 {
		t.Fatalf("unexpected function body: %#v", prog.Funcs)
	}
	ts, ok := prog.Funcs[0].Body[0].(*TryStmt)
	if !ok {
		t.Fatalf("body 0 not TryStmt: %T", prog.Funcs[0].Body[0])
	}
	if ts.CatchVar == nil || ts.CatchVar.Name != "e" || ts.CatchEnvID == 0 {
		t.Fatalf("catch var/env missing: %#v", ts)
	}
	if len(ts.Try) != 1 {
		t.Fatalf("try body should have 1 throw stmt, got %d", len(ts.Try))
	}
	if _, ok := ts.Try[0].(*ThrowStmt); !ok {
		t.Fatalf("try body 0 not ThrowStmt: %T", ts.Try[0])
	}
	if len(prog.Lits) != 1 {
		t.Fatalf("expected 1 function literal, got %d", len(prog.Lits))
	}
	caps := map[string]bool{}
	for _, v := range prog.Lits[0].Captures {
		caps[v.Name] = true
	}
	if !caps["e"] {
		t.Fatalf("literal inside catch should capture catch var e, got %v", caps)
	}
}

func TestLowerClassDeclarationAndMethodCaptures(t *testing.T) {
	src := "class Point {\n" +
		"    x = 0\n" +
		"    fn init(v) { this.x = v }\n" +
		"    fn get() { return this.x }\n" +
		"}\n" +
		"fn makeBox(a) {\n" +
		"    class Local {\n" +
		"        v = 0\n" +
		"        fn init() { this.v = a }\n" +
		"        fn get() { return this.v + a }\n" +
		"    }\n" +
		"    return new Local()\n" +
		"}\n" +
		"let b = new Point(3)\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	let, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 not LetStmt: %T", prog.Stmts[0])
	}
	cls, ok := let.Value.(*ClassLit)
	if !ok || cls.Name != "Point" || len(cls.Properties) != 1 || len(cls.Methods) != 2 {
		t.Fatalf("stmt 0 not Point ClassLit: %#v", let.Value)
	}
	if _, ok := let.Value.(*ClassLit); ok && let.Var.Name != "Point" {
		t.Fatalf("class variable should be named Point, got %s", let.Var.Name)
	}
	if len(prog.Lits) != 4 {
		t.Fatalf("expected 4 method literals, got %d", len(prog.Lits))
	}
	for i, lit := range prog.Lits {
		if lit.ThisVar == nil {
			t.Fatalf("method literal %d should have ThisVar", i)
		}
	}
	// 后面的两个方法字面量属于局部类 Local，应捕获外层参数 a（而不是捕获自己的 this）。
	for _, lit := range prog.Lits[2:] {
		caps := map[string]bool{}
		for _, v := range lit.Captures {
			caps[v.Name] = true
		}
		if !caps["a"] {
			t.Fatalf("Local method should capture a: %v", caps)
		}
		if caps["this"] {
			t.Fatalf("method should not capture its own this: %v", caps)
		}
	}
}

func TestLowerInheritanceAndSuper(t *testing.T) {
	src := "class A { fn who() { return \"A\" } }\n" +
		"class B extends A {\n" +
		"    fn who() { return super.who() }\n" +
		"    fn maker() { return fn() { return super.who() } }\n" +
		"}\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	let, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 not LetStmt: %T", prog.Stmts[1])
	}
	cls, ok := let.Value.(*ClassLit)
	if !ok || cls.Super == nil || cls.Name != "B" {
		t.Fatalf("B class literal should have Super, got %#v", let.Value)
	}
	nestedSeen := false
	for _, lit := range prog.Lits {
		if lit.ThisVar != nil {
			if lit.SuperVar == nil {
				t.Fatalf("method literal %s missing SuperVar", lit.Name)
			}
			continue
		}
		nestedSeen = true
		caps := map[string]bool{}
		for _, v := range lit.Captures {
			caps[v.Name] = true
		}
		if !caps["this"] || !caps["super"] {
			t.Fatalf("nested literal inside method should capture this and super: %v", caps)
		}
	}
	if !nestedSeen {
		t.Fatal("expected nested function literal inside method")
	}
}

func TestLowerInterfaceAndImplements(t *testing.T) {
	src := "interface I { fn f() }\n" +
		"class C implements I { fn f() { return 1 } }\n" +
		"class D implements Missing {}\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	il, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 not LetStmt: %T", prog.Stmts[0])
	}
	iface, ok := il.Value.(*InterfaceLit)
	if !ok || iface.Name != "I" || len(iface.Methods) != 1 || iface.Methods[0] != "f" {
		t.Fatalf("stmt 0 not InterfaceLit I/f: %#v", il.Value)
	}
	cl, ok := prog.Stmts[1].(*LetStmt).Value.(*ClassLit)
	if !ok || len(cl.Interfaces) != 1 || cl.Interfaces[0].Name != "I" || cl.Interfaces[0].Value == nil {
		t.Fatalf("C class should reference known interface I: %#v", cl)
	}
	dl, ok := prog.Stmts[2].(*LetStmt).Value.(*ClassLit)
	if !ok || len(dl.Interfaces) != 1 || dl.Interfaces[0].Name != "Missing" || dl.Interfaces[0].Value != nil {
		t.Fatalf("D class should keep unresolved interface ref for runtime error: %#v", dl)
	}
}

func TestLowerInterfaceExtends(t *testing.T) {
	src := "interface A { fn a() }\n" +
		"interface B extends A { fn b() }\n" +
		"fn build() {\n" +
		"  interface L { fn m() }\n" +
		"  interface M extends L { fn n() }\n" +
		"  return M\n" +
		"}\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	il, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 not LetStmt: %T", prog.Stmts[0])
	}
	base, ok := il.Value.(*InterfaceLit)
	if !ok || base.Name != "A" || len(base.Parents) != 0 {
		t.Fatalf("base interface unexpected: %#v", il.Value)
	}
	childStmt, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 not LetStmt: %T", prog.Stmts[1])
	}
	child, ok := childStmt.Value.(*InterfaceLit)
	if !ok || child.Name != "B" {
		t.Fatalf("child interface unexpected: %#v", childStmt.Value)
	}
	if len(child.Parents) != 1 {
		t.Fatalf("child should have one parent: %#v", child.Parents)
	}
	if ident, ok := child.Parents[0].(*Ident); !ok || ident.Var != il.Var {
		t.Fatalf("child parent should reference A's Var: %#v", child.Parents[0])
	}
	if len(child.Methods) != 1 || child.Methods[0] != "b" {
		t.Fatalf("child methods unexpected: %#v", child.Methods)
	}
	var fn *Function
	for _, f := range prog.Funcs {
		if f.Name == "build" {
			fn = f
			break
		}
	}
	if fn == nil {
		t.Fatal("build function missing")
	}
	found := false
	for _, st := range fn.Body {
		ls, ok := st.(*LetStmt)
		if !ok {
			continue
		}
		if ilit, ok := ls.Value.(*InterfaceLit); ok && ilit.Name == "M" {
			if len(ilit.Parents) != 1 {
				t.Fatal("local interface M parent missing")
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("local interface M not found in build body: %#v", fn.Body)
	}
}

func TestLowerInterfaceMultipleExtends(t *testing.T) {
	src := "interface A { fn a() }\n" +
		"interface B { fn b() }\n" +
		"interface C extends A, B { fn c() }\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	aStmt, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 not LetStmt: %T", prog.Stmts[0])
	}
	bStmt, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 not LetStmt: %T", prog.Stmts[1])
	}
	cStmt, ok := prog.Stmts[2].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 2 not LetStmt: %T", prog.Stmts[2])
	}
	child, ok := cStmt.Value.(*InterfaceLit)
	if !ok || child.Name != "C" {
		t.Fatalf("child interface unexpected: %#v", cStmt.Value)
	}
	if len(child.Parents) != 2 {
		t.Fatalf("child should have two parents: %#v", child.Parents)
	}
	pa, ok := child.Parents[0].(*Ident)
	if !ok || pa.Var != aStmt.Var {
		t.Fatalf("first parent should reference A's Var: %#v", child.Parents[0])
	}
	pb, ok := child.Parents[1].(*Ident)
	if !ok || pb.Var != bStmt.Var {
		t.Fatalf("second parent should reference B's Var: %#v", child.Parents[1])
	}
	if len(child.Methods) != 1 || child.Methods[0] != "c" {
		t.Fatalf("child methods unexpected: %#v", child.Methods)
	}
}

func TestLowerSuperPropertyAssignment(t *testing.T) {
	src := `class A { x = 1 }
class B extends A {
    fn set(v) { super.x = v }
    fn bump() { super.x += 2; return super.x }
    fn closureSet(v) { let f = fn() { super.x = v }; return f() }
}`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	bStmt, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 not LetStmt: %T", prog.Stmts[1])
	}
	cls, ok := bStmt.Value.(*ClassLit)
	if !ok || cls.Name != "B" {
		t.Fatalf("class B unexpected: %#v", bStmt.Value)
	}
	methods := map[string]*MethodDef{}
	for i := range cls.Methods {
		methods[cls.Methods[i].Name] = &cls.Methods[i]
	}
	setMethod := methods["set"]
	if setMethod == nil {
		t.Fatal("method set missing")
	}
	setStmt, ok := setMethod.Lit.Body[0].(*ExprStmt)
	if !ok {
		t.Fatalf("set body[0] not ExprStmt: %T", setMethod.Lit.Body[0])
	}
	setAssign, ok := setStmt.X.(*SuperAssign)
	if !ok {
		t.Fatalf("set body[0] not SuperAssign: %T", setStmt.X)
	}
	if setAssign.Name != "x" || setAssign.Op != "" || setAssign.ThisVar != setMethod.Lit.ThisVar || setAssign.SuperVar != setMethod.Lit.SuperVar {
		t.Fatalf("unexpected simple SuperAssign: %#v", setAssign)
	}
	if ident, ok := setAssign.Value.(*Ident); !ok || ident.Var != setMethod.Lit.Params[0] {
		t.Fatalf("super assignment value should reference param v: %#v", setAssign.Value)
	}

	bumpMethod := methods["bump"]
	if bumpMethod == nil {
		t.Fatal("method bump missing")
	}
	bumpStmt, ok := bumpMethod.Lit.Body[0].(*ExprStmt)
	if !ok {
		t.Fatalf("bump body[0] not ExprStmt: %T", bumpMethod.Lit.Body[0])
	}
	bumpAssign, ok := bumpStmt.X.(*SuperAssign)
	if !ok || bumpAssign.Op != "+" || bumpAssign.Name != "x" {
		t.Fatalf("unexpected compound SuperAssign: %#v", bumpStmt.X)
	}

	closureMethod := methods["closureSet"]
	if closureMethod == nil {
		t.Fatal("method closureSet missing")
	}
	closureLet, ok := closureMethod.Lit.Body[0].(*LetStmt)
	if !ok {
		t.Fatalf("closureSet body[0] not LetStmt: %T", closureMethod.Lit.Body[0])
	}
	closure, ok := closureLet.Value.(*FunctionLit)
	if !ok {
		t.Fatalf("closureSet let value not FunctionLit: %T", closureLet.Value)
	}
	closureStmt, ok := closure.Body[0].(*ExprStmt)
	if !ok {
		t.Fatalf("closure body[0] not ExprStmt: %T", closure.Body[0])
	}
	if _, ok := closureStmt.X.(*SuperAssign); !ok {
		t.Fatalf("closure body[0] not SuperAssign: %T", closureStmt.X)
	}
	var gotThis, gotSuper bool
	for _, cap := range closure.Captures {
		if cap == closureMethod.Lit.ThisVar {
			gotThis = true
		}
		if cap == closureMethod.Lit.SuperVar {
			gotSuper = true
		}
	}
	if !gotThis || !gotSuper {
		t.Fatalf("closure should capture this/super for super assignment: %#v", closure.Captures)
	}
}

func TestLowerPointerExpressions(t *testing.T) {
	src := `let x = 1
let p = &x
let y = *p
*p = 2
*p += 3
fn makePtr() {
    let inner = 7
    let f = fn() { return &inner }
    return f()
}
fn inc(int *p) { *p = *p + 1; return *p }
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	xLet, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 not LetStmt: %T", prog.Stmts[0])
	}
	pLet, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 not LetStmt: %T", prog.Stmts[1])
	}
	ptrOf, ok := pLet.Value.(*PointerOf)
	if !ok || ptrOf.Var != xLet.Var || ptrOf.Name != "x" {
		t.Fatalf("let p value should be PointerOf x: %#v", pLet.Value)
	}
	yLet, ok := prog.Stmts[2].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 2 not LetStmt: %T", prog.Stmts[2])
	}
	deref, ok := yLet.Value.(*Deref)
	if !ok {
		t.Fatalf("let y value not Deref: %T", yLet.Value)
	}
	if id, ok := deref.X.(*Ident); !ok || id.Var != pLet.Var {
		t.Fatalf("Deref should reference p: %#v", deref.X)
	}
	setStmt, ok := prog.Stmts[3].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 3 not ExprStmt: %T", prog.Stmts[3])
	}
	ptrAssign, ok := setStmt.X.(*PointerAssign)
	if !ok || ptrAssign.Ptr.(*Ident).Var != pLet.Var {
		t.Fatalf("stmt 3 not PointerAssign p: %#v", setStmt.X)
	}
	if lit, ok := ptrAssign.Value.(*IntLit); !ok || lit.Value != 2 {
		t.Fatalf("pointer assign value should be 2: %#v", ptrAssign.Value)
	}
	compStmt, ok := prog.Stmts[4].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 4 not ExprStmt: %T", prog.Stmts[4])
	}
	ptrComp, ok := compStmt.X.(*PointerCompoundAssign)
	if !ok || ptrComp.Op != "+" || ptrComp.Ptr.(*Ident).Var != pLet.Var {
		t.Fatalf("stmt 4 not PointerCompoundAssign p += : %#v", compStmt.X)
	}
	var makeFn *Function
	var inc *Function
	for _, fn := range prog.Funcs {
		if fn.Name == "makePtr" {
			makeFn = fn
		}
		if fn.Name == "inc" {
			inc = fn
		}
	}
	if makeFn == nil || len(makeFn.Body) != 3 {
		t.Fatalf("make function unexpected: %#v", makeFn)
	}
	innerLet, ok := makeFn.Body[0].(*LetStmt)
	if !ok {
		t.Fatalf("make body[0] not LetStmt: %T", makeFn.Body[0])
	}
	capLet, ok := makeFn.Body[1].(*LetStmt)
	if !ok {
		t.Fatalf("make body[1] not LetStmt: %T", makeFn.Body[1])
	}
	capLit, ok := capLet.Value.(*FunctionLit)
	if !ok {
		t.Fatalf("capture value not FunctionLit: %T", capLet.Value)
	}
	var gotInner bool
	for _, cap := range capLit.Captures {
		if cap == innerLet.Var {
			gotInner = true
		}
	}
	if !gotInner {
		t.Fatalf("closure should capture inner for &inner: %#v", capLit.Captures)
	}
	if inc == nil || len(inc.Params) != 1 || inc.Params[0].TypeHint != "int*" {
		t.Fatalf("pointer parameter type hint not lowered: %#v", inc)
	}
	if len(inc.Body) != 2 {
		t.Fatalf("inc body should have 2 statements, got %d", len(inc.Body))
	}
	incAssign, ok := inc.Body[0].(*ExprStmt)
	if !ok {
		t.Fatalf("inc body[0] not ExprStmt: %T", inc.Body[0])
	}
	incPtrAssign, ok := incAssign.X.(*PointerAssign)
	if !ok {
		t.Fatalf("inc body[0] not PointerAssign: %T", incAssign.X)
	}
	if id, ok := incPtrAssign.Ptr.(*Ident); !ok || id.Var != inc.Params[0] {
		t.Fatalf("inc pointer assignment should target parameter p: %#v", incPtrAssign.Ptr)
	}
}

func TestLowerTypedFunctionsAndMethods(t *testing.T) {
	src := "fn add(int a, int b) { return a + b }\n" +
		"let f = fn(string s) { return s }\n" +
		"int typed(int x) { return x + 1 }\n" +
		"fn gen<T>(x) { return x }\n" +
		"class T {\n" +
		"    fn get(int x) { return x }\n" +
		"    int val() { return 5 }\n" +
		"}\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	fns := map[string]*Function{}
	for _, fn := range prog.Funcs {
		fns[fn.Name] = fn
	}
	if fn := fns["add"]; fn == nil || len(fn.Params) != 2 || fn.Params[0].TypeHint != "int" || fn.Params[1].TypeHint != "int" {
		t.Fatalf("add metadata missing: %#v", fns["add"])
	}
	if fn := fns["typed"]; fn == nil || fn.ReturnType != "int" || len(fn.Params) != 1 || fn.Params[0].TypeHint != "int" {
		t.Fatalf("typed metadata missing: %#v", fns["typed"])
	}
	if fn := fns["gen"]; fn == nil {
		t.Fatal("generic function with untyped params should lower (type params ignored)")
	}
	litFound := false
	for _, lit := range prog.Lits {
		if lit.ThisVar == nil && len(lit.Params) == 1 && lit.Params[0].Name == "s" {
			litFound = true
			if lit.Params[0].TypeHint != "string" {
				t.Fatalf("closure param type hint = %q, want string", lit.Params[0].TypeHint)
			}
		}
	}
	if !litFound {
		t.Fatal("typed closure literal not found")
	}
	let, ok := prog.Stmts[6].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 6 not class T LetStmt: %T", prog.Stmts[6])
	}
	cls, ok := let.Value.(*ClassLit)
	if !ok {
		t.Fatalf("class T value not ClassLit: %#v", let.Value)
	}
	for _, m := range cls.Methods {
		if m.Name == "get" && (len(m.Lit.Params) != 1 || m.Lit.Params[0].TypeHint != "int") {
			t.Fatalf("method get metadata missing: %#v", m.Lit)
		}
		if m.Name == "val" && m.Lit.ReturnType != "int" {
			t.Fatalf("method val return type = %q, want int", m.Lit.ReturnType)
		}
	}
}

func TestLowerGenericClassesAndNewTypeArgs(t *testing.T) {
	src := "class Box<T> {\n" +
		"    v = 0\n" +
		"    fn init(T v) { this.v = v }\n" +
		"    fn get() { return this.v }\n" +
		"}\n" +
		"let b = new Box<int>(5)\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	let, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 not LetStmt: %T", prog.Stmts[0])
	}
	cls, ok := let.Value.(*ClassLit)
	if !ok || cls.Name != "Box" || len(cls.TypeParams) != 1 || cls.TypeParams[0] != "T" {
		t.Fatalf("class Box TypeParams missing: %#v", let.Value)
	}
	initFound := false
	for _, m := range cls.Methods {
		if m.Name == "init" {
			initFound = true
			if len(m.Lit.Params) != 1 || m.Lit.Params[0].TypeHint != "T" {
				t.Fatalf("init param type hint should keep T, got %#v", m.Lit.Params)
			}
		}
	}
	if !initFound {
		t.Fatal("Box init method not found")
	}
	nl, ok := prog.Stmts[1].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 1 not LetStmt: %T", prog.Stmts[1])
	}
	ne, ok := nl.Value.(*NewExpr)
	if !ok || len(ne.TypeArgs) != 1 || ne.TypeArgs[0] != "int" || len(ne.Args) != 1 {
		t.Fatalf("new Box<int>(5) lowering missing type args: %#v", nl.Value)
	}
}

func TestLowerUnknownIdentThisHint(t *testing.T) {
	src := `class C {
    f = 1
    fn g() { return 2 }
    fn m() {
        let inner = fn() { try { print(f) } catch (e) { print(e) } }
        inner()
        try { print(g()) } catch (e) { print(e) }
    }
}`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 1 {
		t.Fatalf("expected 1 class stmt, got %d", len(prog.Stmts))
	}
	letStmt, ok := prog.Stmts[0].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 0 not LetStmt: %T", prog.Stmts[0])
	}
	cls, ok := letStmt.Value.(*ClassLit)
	if !ok {
		t.Fatalf("class value not ClassLit: %T", letStmt.Value)
	}
	var mLit *FunctionLit
	for _, m := range cls.Methods {
		if m.Name == "m" {
			mLit = m.Lit
		}
	}
	if mLit == nil || mLit.ThisVar == nil {
		t.Fatalf("method m missing ThisVar")
	}
	innerLet, ok := mLit.Body[0].(*LetStmt)
	if !ok {
		t.Fatalf("method stmt 0 not LetStmt: %T", mLit.Body[0])
	}
	inner, ok := innerLet.Value.(*FunctionLit)
	if !ok {
		t.Fatalf("inner value not FunctionLit: %T", innerLet.Value)
	}
	capturedThis := false
	for _, c := range inner.Captures {
		if c == mLit.ThisVar {
			capturedThis = true
		}
	}
	if !capturedThis {
		t.Fatalf("inner closure should capture this var, got %+v", inner.Captures)
	}
	innerTry, ok := inner.Body[0].(*TryStmt)
	if !ok {
		t.Fatalf("inner stmt 0 not TryStmt: %T", inner.Body[0])
	}
	innerExpr, ok := innerTry.Try[0].(*ExprStmt)
	if !ok {
		t.Fatalf("inner try stmt not ExprStmt: %T", innerTry.Try[0])
	}
	innerCall, ok := innerExpr.X.(*Call)
	if !ok {
		t.Fatalf("inner try expr not Call: %T", innerExpr.X)
	}
	fieldUnknown, ok := innerCall.Args[len(innerCall.Args)-1].(*UnknownIdent)
	if !ok {
		t.Fatalf("inner field read not UnknownIdent: %T", innerCall.Args[len(innerCall.Args)-1])
	}
	if fieldUnknown.ThisVar != mLit.ThisVar {
		t.Fatalf("inner unknown field should carry method this, got %+v", fieldUnknown)
	}
	tryStmt, ok := mLit.Body[2].(*TryStmt)
	if !ok {
		t.Fatalf("method stmt 2 not TryStmt: %T", mLit.Body[2])
	}
	exprStmt, ok := tryStmt.Try[0].(*ExprStmt)
	if !ok {
		t.Fatalf("method try stmt not ExprStmt: %T", tryStmt.Try[0])
	}
	printCall, ok := exprStmt.X.(*Call)
	if !ok {
		t.Fatalf("method try expr not Call: %T", exprStmt.X)
	}
	argCall, ok := printCall.Args[0].(*Call)
	if !ok {
		t.Fatalf("method print arg not Call: %T", printCall.Args[0])
	}
	methodUnknown, ok := argCall.Callee.(*UnknownIdent)
	if !ok || methodUnknown.ThisVar != mLit.ThisVar {
		t.Fatalf("unknown method call should carry method this, got %#v", argCall.Callee)
	}
}

func TestLowerImplicitBuiltinShadow(t *testing.T) {
	src := `len = len([1, 2])
print(len)
fn f() {
    min = min([3, 1]) + 1
    return min
}`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) < 2 {
		t.Fatalf("expected len assignment and print stmt, got %d stmts", len(prog.Stmts))
	}
	printStmt, ok := prog.Stmts[1].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 1 not ExprStmt: %T", prog.Stmts[1])
	}
	printCall, ok := printStmt.X.(*Call)
	if !ok || len(printCall.Args) != 1 {
		t.Fatalf("stmt 1 should be print(len), got %#v", printStmt.X)
	}
	shadowed, ok := printCall.Args[0].(*ShadowedIdent)
	if !ok {
		t.Fatalf("print arg should be ShadowedIdent, got %T", printCall.Args[0])
	}
	if shadowed.Name != "len" || shadowed.Var == nil || !shadowed.Var.Implicit {
		t.Fatalf("ShadowedIdent len should reference implicit var, got %#v", shadowed)
	}
	var fFn *Function
	for _, fn := range prog.Funcs {
		if fn.Name == "f" {
			fFn = fn
		}
	}
	if fFn == nil {
		t.Fatal("function f not found")
	}
	// 函数体里 min = min([3, 1]) + 1：RHS 里的 min 调用应使用 ShadowedIdent 回退内置。
	exprStmt, ok := fFn.Body[0].(*ExprStmt)
	if !ok {
		t.Fatalf("function body stmt 0 not ExprStmt: %T", fFn.Body[0])
	}
	assign, ok := exprStmt.X.(*Assign)
	if !ok {
		t.Fatalf("function body stmt 0 not Assign: %T", exprStmt.X)
	}
	add, ok := assign.Value.(*Binary)
	if !ok {
		t.Fatalf("assign value not Binary: %T", assign.Value)
	}
	minCall, ok := add.L.(*Call)
	if !ok || len(minCall.Args) != 1 {
		t.Fatalf("Binary left not min call: %T", add.L)
	}
	minCallee, ok := minCall.Callee.(*ShadowedIdent)
	if !ok || minCallee.Name != "min" || minCallee.Var == nil || !minCallee.Var.Implicit {
		t.Fatalf("min callee should be ShadowedIdent implicit var, got %#v", minCall.Callee)
	}
	// return min 里的 min 应为 ShadowedIdent 且捕获同一隐式 Var。
	retStmt, ok := fFn.Body[1].(*ReturnStmt)
	if !ok {
		t.Fatalf("function body stmt 1 not ReturnStmt: %T", fFn.Body[1])
	}
	retShadow, ok := retStmt.Value.(*ShadowedIdent)
	if !ok || retShadow.Name != "min" || retShadow.Var == nil || !retShadow.Var.Implicit {
		t.Fatalf("return min should be ShadowedIdent implicit var, got %#v", retStmt.Value)
	}
}

func TestLowerImplicitSpecialShadow(t *testing.T) {
	src := `mark = 1
restore = 2
diff = "d"
withSnapshot = [1]
Timeline = 9
prints = 3
let m = mark("x")
let r = restore(m)
print(mark, restore, diff, withSnapshot, Timeline, prints)`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	wantImplicit := []string{"mark", "restore", "diff", "withSnapshot", "Timeline", "prints"}
	implicit := map[string]*Var{}
	for _, v := range prog.Vars {
		if v.Implicit {
			implicit[v.Name] = v
		}
	}
	for _, name := range wantImplicit {
		if implicit[name] == nil {
			t.Fatalf("%s should be predeclared as implicit var", name)
		}
	}
	if len(prog.Stmts) < 9 {
		t.Fatalf("expected >=9 stmts, got %d", len(prog.Stmts))
	}
	// 调用仍按解释器特殊形式拦截，不变成同名变量调用。
	letM, ok := prog.Stmts[6].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 6 not LetStmt: %T", prog.Stmts[6])
	}
	markCall, ok := letM.Value.(*MarkCreateExpr)
	if !ok || len(markCall.Args) != 1 {
		t.Fatalf("let m value should be MarkCreateExpr with 1 arg, got %#v", letM.Value)
	}
	letR, ok := prog.Stmts[7].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 7 not LetStmt: %T", prog.Stmts[7])
	}
	if _, ok := letR.Value.(*RestoreExpr); !ok {
		t.Fatalf("let r value should be RestoreExpr, got %T", letR.Value)
	}
	printStmt, ok := prog.Stmts[8].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 8 not ExprStmt: %T", prog.Stmts[8])
	}
	printCall, ok := printStmt.X.(*Call)
	if !ok || len(printCall.Args) != len(wantImplicit) {
		t.Fatalf("stmt 8 should be print with %d args, got %#v", len(wantImplicit), printStmt.X)
	}
	for i, name := range wantImplicit {
		ident, ok := printCall.Args[i].(*Ident)
		if !ok || ident.Var == nil || !ident.Var.Implicit || ident.Var.Name != name {
			t.Fatalf("print arg %d should be Ident of implicit %s, got %#v", i, name, printCall.Args[i])
		}
	}
}

func TestLowerFunctionAssignmentBinding(t *testing.T) {
	src := "f = 5\nfn f() { return 1 }\nf = fn() { return 2 }\nprint(f())\n"
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	var fVar *Var
	for _, v := range prog.Vars {
		if v.Name == "f" {
			if fVar != nil {
				t.Fatalf("expected a single binding for f, got vars %d and %d", fVar.ID, v.ID)
			}
			fVar = v
		}
	}
	if fVar == nil || !fVar.Global || !fVar.Implicit {
		t.Fatalf("f should be a global implicit binding, got %#v", fVar)
	}
	if len(prog.Stmts) != 4 {
		t.Fatalf("expected 4 top-level stmts (assign, declaration init, assign, print), got %d", len(prog.Stmts))
	}
	s0, ok := prog.Stmts[0].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 0 not ExprStmt: %T", prog.Stmts[0])
	}
	a0, ok := s0.X.(*Assign)
	if !ok || a0.Var != fVar || a0.Define {
		t.Fatalf("stmt 0 should be normal assignment to f, got %#v", s0.X)
	}
	s1, ok := prog.Stmts[1].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 1 not ExprStmt: %T", prog.Stmts[1])
	}
	a1, ok := s1.X.(*Assign)
	if !ok || a1.Var != fVar || !a1.Define {
		t.Fatalf("stmt 1 should be Define assignment to f at declaration, got %#v", s1.X)
	}
	fr, ok := a1.Value.(*FuncRef)
	if !ok || fr.Func == nil || fr.Func.Name != "f" {
		t.Fatalf("stmt 1 value should be FuncRef(f), got %#v", a1.Value)
	}
	s2, ok := prog.Stmts[2].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 2 not ExprStmt: %T", prog.Stmts[2])
	}
	a2, ok := s2.X.(*Assign)
	if !ok || a2.Var != fVar || a2.Define {
		t.Fatalf("stmt 2 should assign closure to f, got %#v", s2.X)
	}
	s3, ok := prog.Stmts[3].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 3 not ExprStmt: %T", prog.Stmts[3])
	}
	printCall, ok := s3.X.(*Call)
	if !ok || printCall.Name != "print" || len(printCall.Args) != 1 {
		t.Fatalf("stmt 3 should be print(f()), got %#v", s3.X)
	}
	callF, ok := printCall.Args[0].(*Call)
	if !ok || callF.Fn != nil || callF.Name != "f" {
		t.Fatalf("f() should be a dynamic call through the binding, got %#v", printCall.Args[0])
	}
	callee, ok := callF.Callee.(*Ident)
	if !ok || callee.Var != fVar {
		t.Fatalf("f() callee should be Ident(f), got %#v", callF.Callee)
	}

	// All untyped top-level functions are live global bindings; the declaration
	// initializes the cell at its source position and calls go through the binding.
	prog2, err := Lower(parseForIR(t, "fn g() { return 1 }\nprint(g())\n"))
	if err != nil {
		t.Fatalf("lower unassigned: %v", err)
	}
	var gVar *Var
	for _, v := range prog2.Vars {
		if v.Name == "g" {
			if gVar != nil {
				t.Fatalf("expected a single binding for g, got vars %d and %d", gVar.ID, v.ID)
			}
			gVar = v
		}
	}
	if gVar == nil || !gVar.Global || !gVar.Implicit {
		t.Fatalf("unassigned untyped g should be a global implicit binding, got %#v", gVar)
	}
	if len(prog2.Stmts) != 2 {
		t.Fatalf("expected 2 stmts (declaration init, print), got %d", len(prog2.Stmts))
	}
	sg0, ok := prog2.Stmts[0].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 0 not ExprStmt: %T", prog2.Stmts[0])
	}
	g0, ok := sg0.X.(*Assign)
	if !ok || g0.Var != gVar || !g0.Define {
		t.Fatalf("stmt 0 should be Define assignment to g at declaration, got %#v", sg0.X)
	}
	gr, ok := g0.Value.(*FuncRef)
	if !ok || gr.Func == nil || gr.Func.Name != "g" {
		t.Fatalf("stmt 0 value should be FuncRef(g), got %#v", g0.Value)
	}
	sg, ok := prog2.Stmts[1].(*ExprStmt)
	if !ok {
		t.Fatalf("stmt 1 not ExprStmt: %T", prog2.Stmts[1])
	}
	pg, ok := sg.X.(*Call)
	if !ok || pg.Name != "print" || len(pg.Args) != 1 {
		t.Fatalf("stmt 1 should be print(g()), got %#v", sg.X)
	}
	cg, ok := pg.Args[0].(*Call)
	if !ok || cg.Fn != nil || cg.Name != "g" {
		t.Fatalf("g() should be a dynamic call through the binding, got %#v", pg.Args[0])
	}
	cgCallee, ok := cg.Callee.(*Ident)
	if !ok || cgCallee.Var != gVar {
		t.Fatalf("g() callee should be Ident(g), got %#v", cg.Callee)
	}

	// Typed-parameter top-level functions get both an ordinary live binding and
	// a declaration gate: the declaration initializes the binding only when it is
	// still undefined, assignments update the binding, and top-level calls use
	// overload dispatch with fallback to the binding.
	prog3, err := Lower(parseForIR(t, "fn h(int x) { return x + 1 }\nprint(h(1))\n"))
	if err != nil {
		t.Fatalf("lower typed: %v", err)
	}
	var hVar *Var
	for _, v := range prog3.Vars {
		if v.Name == "h" {
			if hVar != nil {
				t.Fatalf("expected a single binding for h, got vars %d and %d", hVar.ID, v.ID)
			}
			hVar = v
		}
	}
	if hVar == nil || !hVar.Global || !hVar.Implicit {
		t.Fatalf("typed top-level function h should have a global implicit live binding, got %#v", hVar)
	}
	var gateVar *Var
	for _, v := range prog3.Vars {
		if v.Name == "$fn_gate_h" {
			gateVar = v
		}
	}
	if gateVar == nil || !gateVar.Global || !gateVar.Implicit {
		t.Fatalf("typed top-level function h should have a global implicit declaration gate, got %#v", gateVar)
	}
	if len(prog3.Stmts) != 3 {
		t.Fatalf("expected 3 stmts (gate init, binding init, print) for typed function, got %d", len(prog3.Stmts))
	}
	sgGate, ok := prog3.Stmts[0].(*ExprStmt)
	if !ok {
		t.Fatalf("typed stmt 0 not ExprStmt: %T", prog3.Stmts[0])
	}
	gGate, ok := sgGate.X.(*Assign)
	if !ok || gGate.Var != gateVar || !gGate.Define || gGate.Value == nil {
		t.Fatalf("typed stmt 0 should initialize h's declaration gate, got %#v", sgGate.X)
	}
	if bl, ok := gGate.Value.(*BoolLit); !ok || !bl.Value {
		t.Fatalf("typed stmt 0 gate value should be BoolLit(true), got %#v", gGate.Value)
	}
	sgDef, ok := prog3.Stmts[1].(*ExprStmt)
	if !ok {
		t.Fatalf("typed stmt 1 not ExprStmt: %T", prog3.Stmts[1])
	}
	hDef, ok := sgDef.X.(*Assign)
	if !ok || hDef.Var != hVar || !hDef.DefineIfUndefined || hDef.Define {
		t.Fatalf("typed stmt 1 should define-if-undefined h's live binding, got %#v", sgDef.X)
	}
	if hr, ok := hDef.Value.(*FuncRef); !ok || hr.Func == nil || hr.Func.Name != "h" {
		t.Fatalf("typed stmt 1 value should be FuncRef(h), got %#v", hDef.Value)
	}
	shGate, ok := prog3.Stmts[2].(*ExprStmt)
	if !ok {
		t.Fatalf("typed stmt 2 not ExprStmt: %T", prog3.Stmts[2])
	}
	phGate, ok := shGate.X.(*Call)
	if !ok || phGate.Name != "print" || len(phGate.Args) != 1 {
		t.Fatalf("typed stmt 2 should be print(h(1)), got %#v", shGate.X)
	}
	chGate, ok := phGate.Args[0].(*Call)
	if !ok || chGate.Fn == nil || chGate.Fn.Name != "h" || chGate.Callee != nil || chGate.Gate != gateVar || chGate.OverloadVar != hVar {
		t.Fatalf("typed h() should be an overload call guarded by the gate with ordinary binding fallback, got %#v", phGate.Args[0])
	}

	// Typed top-level function assignment lowers as an ordinary binding update
	// (no compile-time rejection) while top-level calls keep overload dispatch.
	prog4, err := Lower(parseForIR(t, "fn k(int x) { return x }\nk = 5\nk = fn(y) { return y }\nprint(k(1))\n"))
	if err != nil {
		t.Fatalf("lower typed assignment: %v", err)
	}
	var kVar *Var
	for _, v := range prog4.Vars {
		if v.Name == "k" {
			kVar = v
		}
	}
	if kVar == nil || !kVar.Global || !kVar.Implicit {
		t.Fatalf("typed top-level function k should have a global implicit live binding, got %#v", kVar)
	}
	assignCount := 0
	for _, st := range prog4.Stmts {
		es, ok := st.(*ExprStmt)
		if !ok {
			continue
		}
		if as, ok := es.X.(*Assign); ok && as.Var == kVar {
			assignCount++
		}
		if c, ok := es.X.(*Call); ok && c.Name == "print" && len(c.Args) == 1 {
			if kc, ok := c.Args[0].(*Call); ok {
				if kc.OverloadVar != kVar || kc.Gate == nil || kc.Fn == nil || kc.Fn.Name != "k" {
					t.Fatalf("top-level k(1) should remain an overload call, got %#v", kc)
				}
			}
		}
	}
	if assignCount != 3 {
		t.Fatalf("expected declaration define-if-undefined plus two assignments to k, got %d", assignCount)
	}
}

func TestLowerImplicitSpecialGlobalsAndHofFallback(t *testing.T) {
	src := `map = 5
start = 1
close = 2
startTime = 3
inputs = 4
let r = map([1, 2], fn(x) { return x })
let s = filter([1, 2], fn(x) { return x > 1 })`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	implicit := map[string]*Var{}
	for _, v := range prog.Vars {
		if v.Implicit {
			implicit[v.Name] = v
		}
	}
	for _, name := range []string{"map", "start", "close", "startTime", "inputs"} {
		if implicit[name] == nil {
			t.Fatalf("%s should be predeclared as an implicit var", name)
		}
	}
	if len(prog.Stmts) != 7 {
		t.Fatalf("expected 7 statements, got %d", len(prog.Stmts))
	}
	letR, ok := prog.Stmts[5].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 5 not LetStmt: %T", prog.Stmts[5])
	}
	callR, ok := letR.Value.(*Call)
	if !ok || callR.Name != "map" || callR.HofVar != implicit["map"] || callR.Callee == nil {
		t.Fatalf("let r should call map through its implicit cell with HOF fallback, got %#v", letR.Value)
	}
	letS, ok := prog.Stmts[6].(*LetStmt)
	if !ok {
		t.Fatalf("stmt 6 not LetStmt: %T", prog.Stmts[6])
	}
	callS, ok := letS.Value.(*Call)
	if !ok || callS.Name != "filter" || callS.HofVar != nil || callS.Callee != nil {
		t.Fatalf("let s should remain a direct global HOF call, got %#v", letS.Value)
	}
}

func TestLowerIncDecExpressions(t *testing.T) {
	src := `let x = 1
let a = x++
let b = ++x
let arr = [1]
let c = arr[0]++
let d = arr[0]--
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Stmts) != 6 {
		t.Fatalf("expected 6 top-level statements, got %d", len(prog.Stmts))
	}
	letVal := func(i int) Expr {
		t.Helper()
		ls, ok := prog.Stmts[i].(*LetStmt)
		if !ok {
			t.Fatalf("stmt %d = %T, want *LetStmt", i, prog.Stmts[i])
		}
		return ls.Value
	}
	postInc, ok := letVal(1).(*CompoundAssign)
	if !ok || !postInc.Postfix || postInc.Op != "+" || postInc.Var.Name != "x" {
		t.Fatalf("a = %#v, want postfix CompoundAssign + on x", letVal(1))
	}
	if one, ok := postInc.Value.(*IntLit); !ok || one.Value != 1 {
		t.Errorf("a RHS = %#v, want IntLit 1", postInc.Value)
	}
	preInc, ok := letVal(2).(*CompoundAssign)
	if !ok || preInc.Postfix || preInc.Op != "+" || preInc.Var.Name != "x" {
		t.Fatalf("b = %#v, want prefix CompoundAssign + on x", letVal(2))
	}
	postIdx, ok := letVal(4).(*IndexCompoundAssign)
	if !ok || !postIdx.Postfix || postIdx.Op != "+" {
		t.Fatalf("c = %#v, want postfix IndexCompoundAssign +", letVal(4))
	}
	postDec, ok := letVal(5).(*IndexCompoundAssign)
	if !ok || !postDec.Postfix || postDec.Op != "-" {
		t.Fatalf("d = %#v, want postfix IndexCompoundAssign -", letVal(5))
	}
}

func TestLowerTopLevelFunctionOverloads(t *testing.T) {
	src := `fn foo(int x) { return x }
fn foo(string x) { return x }
let r = foo(1)
`
	prog, err := Lower(parseForIR(t, src))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	if len(prog.Funcs) != 2 || prog.Funcs[0].Name != "foo" || prog.Funcs[1].Name != "foo" {
		t.Fatalf("expected two foo functions, got %d", len(prog.Funcs))
	}
	sigs := map[string]bool{}
	var letR *LetStmt
	for _, st := range prog.Stmts {
		switch s := st.(type) {
		case *ExprStmt:
			if a, ok := s.X.(*Assign); ok && a.OverloadName == "foo" {
				sigs[a.OverloadSig] = true
				if !a.DefineIfUndefined {
					t.Errorf("typed overload declaration should define ordinary binding only if undefined")
				}
			}
		case *LetStmt:
			if s.Var != nil && s.Var.Name == "r" {
				letR = s
			}
		}
	}
	if !sigs["int"] || !sigs["string"] || len(sigs) != 2 {
		t.Fatalf("expected int/string overload registrations, got %v", sigs)
	}
	if letR == nil {
		t.Fatal("let r statement not found")
	}
	call, ok := letR.Value.(*Call)
	if !ok || call.Name != "foo" || call.OverloadVar == nil {
		t.Fatalf("foo(1) should lower to overload call with ordinary binding fallback, got %#v", letR.Value)
	}
}
