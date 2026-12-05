package parser

import (
	"testing"

	"chronospp/ast"
	"chronospp/lexer"
)

func TestCombineTypeWordsDictAliases(t *testing.T) {
	for _, typ := range []string{"dict", "map", "hash", "object"} {
		if got := combineTypeWords([]string{typ}); got != "dict" {
			t.Errorf("combineTypeWords(%q) = %q, want dict", typ, got)
		}
	}
}

func TestCombineTypeWordsArrayAliases(t *testing.T) {
	for _, typ := range []string{"array", "list", "arr"} {
		if got := combineTypeWords([]string{typ}); got != "array" {
			t.Errorf("combineTypeWords(%q) = %q, want array", typ, got)
		}
	}
}

func TestDictAnnotationMakesEmptyHash(t *testing.T) {
	p := New(lexer.New("make dict d = {}"))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("解析失败: %v", p.Errors())
	}
	ls, ok := prog.Statements[0].(*ast.LetStatement)
	if !ok {
		t.Fatal("首条语句不是 LetStatement")
	}
	if ls.VarType != "dict" {
		t.Errorf("VarType = %q, want dict", ls.VarType)
	}
	if _, ok := ls.Value.(*ast.HashLiteral); !ok {
		t.Errorf("make dict d = {} 应产出 HashLiteral，实际 %T", ls.Value)
	}
}

func TestNoAnnotationKeepsArray(t *testing.T) {
	p := New(lexer.New("make e = {}"))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("解析失败: %v", p.Errors())
	}
	ls := prog.Statements[0].(*ast.LetStatement)
	if _, ok := ls.Value.(*ast.ArrayLiteral); !ok {
		t.Errorf("无标注的 {} 应保持 ArrayLiteral，实际 %T", ls.Value)
	}
}

func TestArrayAnnotationKeepsArray(t *testing.T) {
	p := New(lexer.New("make array a = {}"))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("解析失败: %v", p.Errors())
	}
	ls := prog.Statements[0].(*ast.LetStatement)
	if _, ok := ls.Value.(*ast.ArrayLiteral); !ok {
		t.Errorf("make array a = {} 应保持 ArrayLiteral，实际 %T", ls.Value)
	}
}

func TestDictWithPairsUnaffected(t *testing.T) {
	p := New(lexer.New(`make dict d = {"a": 1}`))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("解析失败: %v", p.Errors())
	}
	ls := prog.Statements[0].(*ast.LetStatement)
	if _, ok := ls.Value.(*ast.HashLiteral); !ok {
		t.Errorf("带键的 dict 应是 HashLiteral，实际 %T", ls.Value)
	}
}

// make int d 无初始值：只收集同一行的类型词和变量名
func TestDeclarationWithoutValue(t *testing.T) {
	p := New(lexer.New("make int d\ninputs >> d\n"))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("解析失败: %v", p.Errors())
	}
	ls, ok := prog.Statements[0].(*ast.LetStatement)
	if !ok {
		t.Fatalf("首条语句不是 LetStatement: %T", prog.Statements[0])
	}
	if ls.VarType != "int" {
		t.Errorf("VarType = %q, want int", ls.VarType)
	}
	if ls.Name == nil || ls.Name.Value != "d" {
		t.Errorf("变量名不对: %v", ls.Name)
	}
	if ls.Value != nil {
		t.Errorf("无初始值时 Value 应为 nil，实际 %T", ls.Value)
	}
	// 第二条语句应是 inputs >> d
	if len(prog.Statements) < 2 {
		t.Fatal("第二条语句缺失")
	}
	es, ok := prog.Statements[1].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("第二条不是表达式语句: %T", prog.Statements[1])
	}
	if _, ok := es.Expression.(*ast.InfixExpression); !ok {
		t.Errorf("inputs >> d 应解析为 InfixExpression，实际 %T", es.Expression)
	}
}

// 多词返回类型：big int factorial(int n)
func TestMultiWordReturnType(t *testing.T) {
	p := New(lexer.New("big int f(int n) { return n }\n"))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("解析失败: %v", p.Errors())
	}
	es, ok := prog.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("不是表达式语句: %T", prog.Statements[0])
	}
	fl, ok := es.Expression.(*ast.FunctionLiteral)
	if !ok {
		t.Fatalf("不是函数字面量: %T", es.Expression)
	}
	if fl.ReturnType != "big int" {
		t.Errorf("ReturnType = %q, want \"big int\"", fl.ReturnType)
	}
	if fl.Name != "f" {
		t.Errorf("函数名 = %q, want f", fl.Name)
	}
}
