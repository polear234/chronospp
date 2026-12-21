package ir

import (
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
	if len(prog.Stmts) != 6 {
		t.Fatalf("expected 6 top-level statements, got %d", len(prog.Stmts))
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
		{"hash", "let h = {\"a\": 1}\n", "字典"},
		{"slice-assign", "let a = [1, 2]\na[0:1] = [3]\n", "切片赋值"},
		{"implicit-var", "x = 1\n", "identifier not found"},
		{"top-return", "return 1\n", "return"},
		{"break-outside-loop", "break\n", "break"},
		{"type-annotation", "let int x = 1\n", "类型标注"},
		{"typed-param", "fn f(int a) { return a }\n", "参数类型标注"},
		{"while-else", "while false { 1 } else { 2 }\n", "while ... else"},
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
