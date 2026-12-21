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
		{"array", "let ok = 1\nlet a = [1, 2]\n", "line 2"},
		{"hash", "let h = {\"a\": 1}\n", "字典"},
		{"array-literal", "let a = [1]\n", "数组"},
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
