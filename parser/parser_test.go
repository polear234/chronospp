package parser

import (
	"testing"

	"chronospp/ast"
	"chronospp/lexer"
	"chronospp/token"
)

func TestLetStatements(t *testing.T) {
	input := `
let x = 5;
let y = 10;
let foobar = 838383;
`

	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if program == nil {
		t.Fatalf("ParseProgram() returned nil")
	}
	if len(program.Statements) != 3 {
		t.Fatalf("program.Statements does not contain 3 statements. got=%d", len(program.Statements))
	}

	tests := []struct {
		expectedIdentifier string
	}{
		{"x"},
		{"y"},
		{"foobar"},
	}

	for i, tt := range tests {
		stmt := program.Statements[i]
		if !testLetStatement(t, stmt, tt.expectedIdentifier) {
			return
		}
	}
}

func testLetStatement(t *testing.T, s ast.Statement, name string) bool {
	if s.TokenLiteral() != "let" {
		t.Errorf("s.TokenLiteral not 'let'. got=%q", s.TokenLiteral())
		return false
	}
	letStmt, ok := s.(*ast.LetStatement)
	if !ok {
		t.Errorf("s not *ast.LetStatement. got=%T", s)
		return false
	}
	if letStmt.Name.Value != name {
		t.Errorf("letStmt.Name.Value not '%s'. got=%s", name, letStmt.Name.Value)
		return false
	}
	return true
}

func TestReturnStatements(t *testing.T) {
	input := `
return 5;
return 10;
return 993322;
`
	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 3 {
		t.Fatalf("program.Statements does not contain 3 statements. got=%d", len(program.Statements))
	}

	for _, stmt := range program.Statements {
		returnStmt, ok := stmt.(*ast.ReturnStatement)
		if !ok {
			t.Errorf("stmt not *ast.ReturnStatement. got=%T", stmt)
			continue
		}
		if returnStmt.TokenLiteral() != "return" {
			t.Errorf("returnStmt.TokenLiteral not 'return', got %q", returnStmt.TokenLiteral())
		}
	}
}

func TestIfExpression(t *testing.T) {
	input := `if (x < y) { x }`
	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("stmt not *ast.ExpressionStatement. got=%T", program.Statements[0])
	}
	exp, ok := stmt.Expression.(*ast.IfExpression)
	if !ok {
		t.Fatalf("exp not *ast.IfExpression. got=%T", stmt.Expression)
	}
	if exp.Condition == nil {
		t.Fatal("if condition is nil")
	}
	if exp.Consequence == nil {
		t.Fatal("if consequence is nil")
	}
}

func TestIfWithoutParens(t *testing.T) {
	input := `if x < y { x }`
	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}
}

func TestFunctionLiteral(t *testing.T) {
	input := `fn add(x, y) { x + y; }`
	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("stmt not *ast.ExpressionStatement. got=%T", program.Statements[0])
	}
	fn, ok := stmt.Expression.(*ast.FunctionLiteral)
	if !ok {
		t.Fatalf("exp not *ast.FunctionLiteral. got=%T", stmt.Expression)
	}
	if fn.Name != "add" {
		t.Errorf("fn.Name not 'add'. got=%q", fn.Name)
	}
	if len(fn.Parameters) != 2 {
		t.Errorf("fn.Parameters wrong. want=2, got=%d", len(fn.Parameters))
	}
}

func TestClassLiteral(t *testing.T) {
	input := `
class Dog extends Animal {
    breed = ""
    init(name, breed) {
        super.init(name)
        this.breed = breed
    }
    speak() {
        return "bark"
    }
}`
	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}
	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("stmt not *ast.ExpressionStatement. got=%T", program.Statements[0])
	}
	cl, ok := stmt.Expression.(*ast.ClassLiteral)
	if !ok {
		t.Fatalf("exp not *ast.ClassLiteral. got=%T", stmt.Expression)
	}
	if cl.Name.Value != "Dog" {
		t.Errorf("class name wrong. got=%q", cl.Name.Value)
	}
	if cl.SuperClass == nil {
		t.Error("superclass is nil")
	}
	if len(cl.Methods) != 2 {
		t.Errorf("methods wrong. want=2, got=%d", len(cl.Methods))
	}
	if len(cl.Properties) != 1 {
		t.Errorf("properties wrong. want=1, got=%d", len(cl.Properties))
	}
}

func TestForLoop(t *testing.T) {
	input := `for x in [1, 2, 3] { print(x); }`
	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program.Statements does not contain 1 statement. got=%d", len(program.Statements))
	}
}

func TestPipeOperatorToCall(t *testing.T) {
	// let res = [1, 2] |> len() 应等价于 len([1, 2])
	input := `let res = [1, 2] |> len()`
	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("expected 1 statement, got %d", len(program.Statements))
	}
	letStmt, ok := program.Statements[0].(*ast.LetStatement)
	if !ok {
		t.Fatalf("expected LetStatement, got %T", program.Statements[0])
	}
	call, ok := letStmt.Value.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expected CallExpression, got %T", letStmt.Value)
	}
	// 函数名应是 len
	fnIdent, ok := call.Function.(*ast.Identifier)
	if !ok || fnIdent.Value != "len" {
		t.Fatalf("expected function 'len', got %v", call.Function)
	}
	// 参数应有 1 个（[1,2] 被插入到第 0 位）
	if len(call.Arguments) != 1 {
		t.Fatalf("expected 1 argument, got %d", len(call.Arguments))
	}
	// 参数应是数组字面量
	if _, ok := call.Arguments[0].(*ast.ArrayLiteral); !ok {
		t.Fatalf("expected ArrayLiteral as first arg, got %T", call.Arguments[0])
	}
}

func TestPipeOperatorTwoArgs(t *testing.T) {
	// a |> f(b) 等价于 f(a, b)
	input := `arr |> filter(x)`
	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("expected ExpressionStatement, got %T", program.Statements[0])
	}
	call, ok := stmt.Expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expected CallExpression, got %T", stmt.Expression)
	}
	fnIdent, ok := call.Function.(*ast.Identifier)
	if !ok || fnIdent.Value != "filter" {
		t.Fatalf("expected function 'filter', got %v", call.Function)
	}
	if len(call.Arguments) != 2 {
		t.Fatalf("expected 2 arguments, got %d", len(call.Arguments))
	}
	// 第 0 位是 arr（Identifier）
	if id, ok := call.Arguments[0].(*ast.Identifier); !ok || id.Value != "arr" {
		t.Fatalf("expected 'arr' as first arg, got %v", call.Arguments[0])
	}
	// 第 1 位是 x（Identifier）
	if id, ok := call.Arguments[1].(*ast.Identifier); !ok || id.Value != "x" {
		t.Fatalf("expected 'x' as second arg, got %v", call.Arguments[1])
	}
}

func TestPipeOperatorToIdentifier(t *testing.T) {
	// arr |> print 等价于 print(arr)
	input := `arr |> print`
	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("expected ExpressionStatement, got %T", program.Statements[0])
	}
	call, ok := stmt.Expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expected CallExpression, got %T", stmt.Expression)
	}
	fnIdent, ok := call.Function.(*ast.Identifier)
	if !ok || fnIdent.Value != "print" {
		t.Fatalf("expected function 'print', got %v", call.Function)
	}
	if len(call.Arguments) != 1 {
		t.Fatalf("expected 1 argument, got %d", len(call.Arguments))
	}
}

func TestPipeChain(t *testing.T) {
	// 链式管道：arr |> filter(x) |> map(y) 应等价于 map(filter(arr, x), y)
	input := `arr |> filter(x) |> map(y)`
	l := lexer.New(input)
	p := New(l)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("expected ExpressionStatement, got %T", program.Statements[0])
	}
	// 最外层应是 map 调用
	call, ok := stmt.Expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expected CallExpression, got %T", stmt.Expression)
	}
	outerFn, ok := call.Function.(*ast.Identifier)
	if !ok || outerFn.Value != "map" {
		t.Fatalf("expected outer function 'map', got %v", call.Function)
	}
	if len(call.Arguments) != 2 {
		t.Fatalf("expected 2 arguments, got %d", len(call.Arguments))
	}
	// 第 0 位应是内层 filter 调用
	inner, ok := call.Arguments[0].(*ast.CallExpression)
	if !ok {
		t.Fatalf("expected inner CallExpression, got %T", call.Arguments[0])
	}
	innerFn, ok := inner.Function.(*ast.Identifier)
	if !ok || innerFn.Value != "filter" {
		t.Fatalf("expected inner function 'filter', got %v", inner.Function)
	}
}

func checkParserErrors(t *testing.T, p *Parser) {
	errors := p.Errors()
	if len(errors) == 0 {
		return
	}
	t.Errorf("parser has %d errors", len(errors))
	for _, msg := range errors {
		t.Errorf("parser error: %q", msg)
	}
	t.FailNow()
}

func TestBareReturn(t *testing.T) {
	// return 后面直接跟 } 应该能正常解析
	srcs := []string{
		"fn f() { return }",
		"if true {\n return\n}",
		"fn f() {\n if true {\n return\n }\n print(1)\n}",
		"while true {\n return\n}",
	}
	for _, src := range srcs {
		l := lexer.New(src)
		p := New(l)
		p.ParseProgram()
		if len(p.Errors()) > 0 {
			t.Errorf("%q 解析失败: %v", src, p.Errors())
		}
	}
}

func TestParseModuloAssign(t *testing.T) {
	p := New(lexer.New("x %= 3\nprint(x % 2)\n"))
	prog := p.ParseProgram()
	checkParserErrors(t, p)
	if len(prog.Statements) != 2 {
		t.Fatalf("expected 2 statements, got %d", len(prog.Statements))
	}
	exprStmt, ok := prog.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement 0 = %T, want *ast.ExpressionStatement", prog.Statements[0])
	}
	assign, ok := exprStmt.Expression.(*ast.AssignExpression)
	if !ok {
		t.Fatalf("statement 0 expression = %T, want *ast.AssignExpression", exprStmt.Expression)
	}
	if assign.Token.Type != token.MOD_ASSIGN || assign.Token.Literal != "%=" {
		t.Fatalf("assignment token = (%s, %q), want (MOD_ASSIGN, %%=)", assign.Token.Type, assign.Token.Literal)
	}
	if _, ok := assign.Left.(*ast.Identifier); !ok {
		t.Fatalf("assignment target = %T, want *ast.Identifier", assign.Left)
	}
	callStmt, ok := prog.Statements[1].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement 1 = %T", prog.Statements[1])
	}
	call, ok := callStmt.Expression.(*ast.CallExpression)
	if !ok || call.Function == nil {
		t.Fatalf("statement 1 expression = %T, want *ast.CallExpression", callStmt.Expression)
	}
}

func TestParseIncDecStatementSugar(t *testing.T) {
	input := `let x = 1
x++
arr[0]--
obj.n++
x--;
`
	p := New(lexer.New(input))
	prog := p.ParseProgram()
	checkParserErrors(t, p)
	wantOps := []string{"+=", "-=", "+=", "-="}
	if len(prog.Statements) != 5 {
		t.Fatalf("expected 5 statements, got %d", len(prog.Statements))
	}
	wantTargets := []string{"*ast.Identifier", "*ast.IndexExpression", "*ast.PropertyExpression", "*ast.Identifier"}
	for i, wantOp := range wantOps {
		es, ok := prog.Statements[i+1].(*ast.ExpressionStatement)
		if !ok {
			t.Fatalf("statement %d = %T, want *ast.ExpressionStatement", i+1, prog.Statements[i+1])
		}
		assign, ok := es.Expression.(*ast.AssignExpression)
		if !ok {
			t.Fatalf("statement %d expr = %T, want *ast.AssignExpression", i+1, es.Expression)
		}
		if assign.Token.Literal != wantOp {
			t.Errorf("statement %d op = %q, want %q", i+1, assign.Token.Literal, wantOp)
		}
		if got := typeName(assign.Left); got != wantTargets[i] {
			t.Errorf("statement %d target = %s, want %s", i+1, got, wantTargets[i])
		}
		one, ok := assign.Value.(*ast.IntegerLiteral)
		if !ok || one.Value != 1 {
			t.Errorf("statement %d RHS = %#v, want integer literal 1", i+1, assign.Value)
		}
	}
}

func typeName(e ast.Expression) string {
	switch e.(type) {
	case *ast.Identifier:
		return "*ast.Identifier"
	case *ast.IndexExpression:
		return "*ast.IndexExpression"
	case *ast.PropertyExpression:
		return "*ast.PropertyExpression"
	}
	return "other"
}

func TestParseIncDecRejectsInvalidForms(t *testing.T) {
	invalid := []string{
		"1++",
		"f()++",
		"++1",
		"++f()",
		"super.x++",
		"++super.x",
	}
	for _, src := range invalid {
		p := New(lexer.New(src))
		p.ParseProgram()
		if len(p.Errors()) == 0 {
			t.Errorf("expected parse error for %q", src)
		}
	}
}

func TestParseIncDecExpressions(t *testing.T) {
	input := `let a = x++
let b = ++y
print(z--)
let c = arr[i]--
let d = --obj.m
let e = x++ + 1
let f = ++arr[0]
let g = obj.n++`
	p := New(lexer.New(input))
	prog := p.ParseProgram()
	checkParserErrors(t, p)
	if len(prog.Statements) != 8 {
		t.Fatalf("expected 8 statements, got %d", len(prog.Statements))
	}
	letVal := func(i int) ast.Expression {
		t.Helper()
		ls, ok := prog.Statements[i].(*ast.LetStatement)
		if !ok {
			t.Fatalf("statement %d = %T, want *ast.LetStatement", i, prog.Statements[i])
		}
		return ls.Value
	}
	// let a = x++
	post, ok := letVal(0).(*ast.PostfixExpression)
	if !ok || post.Operator != "++" {
		t.Fatalf("stmt 0 = %#v, want PostfixExpression ++", letVal(0))
	}
	if id, ok := post.Operand.(*ast.Identifier); !ok || id.Value != "x" {
		t.Errorf("stmt 0 operand = %#v, want Identifier x", post.Operand)
	}
	// let b = ++y
	pre, ok := letVal(1).(*ast.PrefixExpression)
	if !ok || pre.Operator != "++" {
		t.Fatalf("stmt 1 = %#v, want PrefixExpression ++", letVal(1))
	}
	if id, ok := pre.Right.(*ast.Identifier); !ok || id.Value != "y" {
		t.Errorf("stmt 1 operand = %#v, want Identifier y", pre.Right)
	}
	// print(z--)
	es, ok := prog.Statements[2].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("stmt 2 = %T, want *ast.ExpressionStatement", prog.Statements[2])
	}
	call, ok := es.Expression.(*ast.CallExpression)
	if !ok || len(call.Arguments) != 1 {
		t.Fatalf("stmt 2 = %#v, want print(z--)", es.Expression)
	}
	argPost, ok := call.Arguments[0].(*ast.PostfixExpression)
	if !ok || argPost.Operator != "--" {
		t.Errorf("stmt 2 arg = %#v, want PostfixExpression --", call.Arguments[0])
	}
	// let c = arr[i]--
	post, ok = letVal(3).(*ast.PostfixExpression)
	if !ok || post.Operator != "--" {
		t.Fatalf("stmt 3 = %#v, want PostfixExpression --", letVal(3))
	}
	if idx, ok := post.Operand.(*ast.IndexExpression); !ok {
		t.Errorf("stmt 3 operand = %T, want *ast.IndexExpression", post.Operand)
	} else if id, ok := idx.Left.(*ast.Identifier); !ok || id.Value != "arr" {
		t.Errorf("stmt 3 index base = %#v, want arr", idx.Left)
	}
	// let d = --obj.m
	pre, ok = letVal(4).(*ast.PrefixExpression)
	if !ok || pre.Operator != "--" {
		t.Fatalf("stmt 4 = %#v, want PrefixExpression --", letVal(4))
	}
	if prop, ok := pre.Right.(*ast.PropertyExpression); !ok || prop.Property != "m" {
		t.Errorf("stmt 4 operand = %#v, want PropertyExpression obj.m", pre.Right)
	}
	// let e = x++ + 1
	inf, ok := letVal(5).(*ast.InfixExpression)
	if !ok || inf.Operator != "+" {
		t.Fatalf("stmt 5 = %#v, want InfixExpression +", letVal(5))
	}
	if _, ok := inf.Left.(*ast.PostfixExpression); !ok {
		t.Errorf("stmt 5 left = %T, want *ast.PostfixExpression", inf.Left)
	}
	// let f = ++arr[0]
	pre, ok = letVal(6).(*ast.PrefixExpression)
	if !ok || pre.Operator != "++" {
		t.Fatalf("stmt 6 = %#v, want PrefixExpression ++", letVal(6))
	}
	if _, ok := pre.Right.(*ast.IndexExpression); !ok {
		t.Errorf("stmt 6 operand = %T, want *ast.IndexExpression", pre.Right)
	}
	// let g = obj.n++
	post, ok = letVal(7).(*ast.PostfixExpression)
	if !ok || post.Operator != "++" {
		t.Fatalf("stmt 7 = %#v, want PostfixExpression ++", letVal(7))
	}
	if prop, ok := post.Operand.(*ast.PropertyExpression); !ok || prop.Property != "n" {
		t.Errorf("stmt 7 operand = %#v, want PropertyExpression obj.n", post.Operand)
	}
}

func TestParseInterfaceExtends(t *testing.T) {
	input := `interface Base { fn a() }
interface Child extends Base { fn b() }`
	p := New(lexer.New(input))
	program := p.ParseProgram()
	checkParserErrors(t, p)
	if len(program.Statements) != 2 {
		t.Fatalf("expected 2 statements, got %d", len(program.Statements))
	}
	baseStmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement 0 is not ExpressionStatement: %T", program.Statements[0])
	}
	base, ok := baseStmt.Expression.(*ast.InterfaceLiteral)
	if !ok || base.Name == nil || base.Name.Value != "Base" || len(base.Extends) != 0 {
		t.Fatalf("unexpected base interface: %#v", baseStmt.Expression)
	}
	childStmt, ok := program.Statements[1].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement 1 is not ExpressionStatement: %T", program.Statements[1])
	}
	child, ok := childStmt.Expression.(*ast.InterfaceLiteral)
	if !ok || child.Name == nil || child.Name.Value != "Child" || len(child.Extends) != 1 || child.Extends[0].Value != "Base" {
		t.Fatalf("unexpected child interface: %#v", childStmt.Expression)
	}
	if len(child.Methods) != 1 || child.Methods[0].Name != "b" {
		t.Fatalf("unexpected child methods: %#v", child.Methods)
	}
	if got := child.String(); got != "interface Child extends Base { b }" {
		t.Fatalf("unexpected interface String(): %q", got)
	}
}

func TestParseInterfaceMultipleExtends(t *testing.T) {
	input := `interface Base { fn a() }
interface Other { fn o() }
interface Child extends Base, Other { fn b() }`
	p := New(lexer.New(input))
	program := p.ParseProgram()
	checkParserErrors(t, p)
	if len(program.Statements) != 3 {
		t.Fatalf("expected 3 statements, got %d", len(program.Statements))
	}
	childStmt, ok := program.Statements[2].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement 2 is not ExpressionStatement: %T", program.Statements[2])
	}
	child, ok := childStmt.Expression.(*ast.InterfaceLiteral)
	if !ok || child.Name == nil || child.Name.Value != "Child" {
		t.Fatalf("unexpected child interface: %#v", childStmt.Expression)
	}
	if len(child.Extends) != 2 || child.Extends[0].Value != "Base" || child.Extends[1].Value != "Other" {
		t.Fatalf("unexpected child parents: %#v", child.Extends)
	}
	if len(child.Methods) != 1 || child.Methods[0].Name != "b" {
		t.Fatalf("unexpected child methods: %#v", child.Methods)
	}
	if got := child.String(); got != "interface Child extends Base, Other { b }" {
		t.Fatalf("unexpected interface String(): %q", got)
	}
}

func TestParseInterfaceExtendsRejectsInvalidForms(t *testing.T) {
	invalid := []string{
		"interface B extends { fn b() }",
		"interface B extends 1 { fn b() }",
		"interface B extends A, { fn b() }",
		"interface B extends , C { fn b() }",
		"interface B extends A,, C { fn b() }",
	}
	for _, src := range invalid {
		p := New(lexer.New(src))
		p.ParseProgram()
		if len(p.Errors()) == 0 {
			t.Errorf("expected parse error for %q", src)
		}
	}
}
