package parser

//                   _ooOoo_
//                  o8888888o
//                  88" . "88
//                  (| -_- |)
//                  O\  =  /O
//               ____/`---'\____
//             .'  \\|     |//  `.
//            /  \\|||  :  |||//  \
//           /  _||||| -:- |||||-  \
//           |   | \\\  -  /// |   |
//           | \_|  ''\---/''  |   |
//           \  .-\__  `-`  ___/-. /
//         ___`. .'  /--.--\  `. . __
//      ."" '<  `.___\_<|>_/___.'  >'"".
//     | | :  `- \`.;`\ _ /`;.`/ - ` : | |
//     \  \ `-.   \_ __\ /__ _/   .-` /  /
//======`-.____`-.___\_____/___.-`____.-'======
//                   `=---='
//^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
//            佛祖保佑       永无BUG
import (
	"fmt"
	"strconv"
	"strings"

	"chronospp/ast"
	"chronospp/lexer"
	"chronospp/token"
)

// Parser 语法分析器
type Parser struct {
	l         *lexer.Lexer
	curToken  token.Token
	peekToken token.Token
	errors    []string

	prefixParseFns map[token.TokenType]prefixParseFn
	infixParseFns  map[token.TokenType]infixParseFn

	// userTypes 用户定义的类型名（struct / class），用于识别函数参数类型
	userTypes map[string]bool
}

type prefixParseFn func() ast.Expression
type infixParseFn func(ast.Expression) ast.Expression

func New(l *lexer.Lexer) *Parser {
	p := &Parser{l: l, errors: []string{}}
	p.registerPrefixFns()
	p.registerInfixFns()
	p.nextToken()
	p.nextToken()
	return p
}

func (p *Parser) Errors() []string { return p.errors }

func (p *Parser) nextToken() {
	p.curToken = p.peekToken
	p.peekToken = p.l.NextToken()
}

// snapshot 记录解析器当前位置，供需要前瞻的语法判断回滚用。
// lexer 的状态只有几个整数，存一份几乎零成本。
type parserSnapshot struct {
	cur      token.Token
	peek     token.Token
	lexState lexer.State
	errCount int
}

func (p *Parser) snapshot() parserSnapshot {
	return parserSnapshot{
		cur:      p.curToken,
		peek:     p.peekToken,
		lexState: p.l.SaveState(),
		errCount: len(p.errors),
	}
}

func (p *Parser) restore(s parserSnapshot) {
	p.curToken = s.cur
	p.peekToken = s.peek
	p.l.RestoreState(s.lexState)
	if len(p.errors) > s.errCount {
		p.errors = p.errors[:s.errCount]
	}
}

func (p *Parser) curTokenIs(t token.TokenType) bool  { return p.curToken.Type == t }
func (p *Parser) peekTokenIs(t token.TokenType) bool { return p.peekToken.Type == t }

func (p *Parser) expectPeek(t token.TokenType) bool {
	if p.peekTokenIs(t) {
		p.nextToken()
		return true
	}
	p.peekError(t)
	return false
}

func (p *Parser) peekError(t token.TokenType) {
	p.errors = append(p.errors,
		fmt.Sprintf("line %d:%d: expected %s, got %s (%q)",
			p.peekToken.Line, p.peekToken.Column, t, p.peekToken.Type, p.peekToken.Literal))
}

func (p *Parser) noPrefixParseFnError(t token.TokenType) {
	p.errors = append(p.errors,
		fmt.Sprintf("line %d:%d: unexpected token %s (%q)",
			p.curToken.Line, p.curToken.Column, t, p.curToken.Literal))
}

// ParseProgram 解析整个程序
func (p *Parser) ParseProgram() *ast.Program {
	program := &ast.Program{Statements: []ast.Statement{}}

	for !p.curTokenIs(token.EOF) {
		stmt := p.parseStatement()
		if stmt != nil {
			program.Statements = append(program.Statements, stmt)
		}
		p.nextToken()
	}
	return program
}

func (p *Parser) parseStatement() ast.Statement {
	switch p.curToken.Type {
	case token.MAKE, token.LET:
		return p.parseLetStatement()
	case token.CONST:
		return p.parseConstStatement()
	case token.RETURN:
		return p.parseReturnStatement()
	case token.IMPORT:
		return p.parseImportStatement()
	case token.EXPORT:
		return p.parseExportStatement()
	case token.TRY:
		return p.parseTryStatement()
	case token.THROW:
		return p.parseThrowStatement()
	case token.TRANSACTION:
		return p.parseTransactionStatement()
	case token.BREAK:
		return &ast.BreakStatement{Token: p.curToken}
	case token.CONTINUE:
		return &ast.ContinueStatement{Token: p.curToken}
	default:
		// C++ 风格函数定义：int faction(参数) { ... }
		// 形如 <类型名> <函数名> ( 开头时按函数定义解析
		if p.curTokenIs(token.IDENT) && p.peekTokenIs(token.IDENT) && p.isTypeName(p.curToken.Literal) {
			return p.parseCStyleFunctionStatement()
		}
		return p.parseExpressionStatement()
	}
}

// isTypeName 判断是否是内置类型名（用于识别 C++ 风格函数定义）
// combineTypeWords 把多词类型名组合成规范写法：
//
//	["big","int"]       → "big int"
//	["big","big","int"] → "big big int"（等价 long long）
//	["long","double"]   → "big float"
//	["long"]            → "big int"
//	["int"]             → "int"
//
// big int / big float 是语言内置类型，不需要 import。
func combineTypeWords(words []string) string {
	s := strings.Join(words, " ")
	switch s {
	case "big int", "big big int", "bigint", "long", "long long", "longlong":
		return "big int"
	case "big float", "bigbigfloat", "big double", "long double", "longdouble":
		return "big float"
	case "int", "integer":
		return "int"
	case "float", "double", "float64":
		return "float"
	case "string", "str":
		return "string"
	case "bool", "boolean":
		return "bool"
	case "dict", "map", "hash", "object":
		return "dict"
	case "array", "list", "arr":
		return "array"
	default:
		return s
	}
}

// parseTypeWords 收集连续的类型单词。
// 返回类型名（可能是空字符串表示无类型标注）和变量名。
// 用快照向后看：IDENT+ 直到 = 之前，最后一个 IDENT 是变量名，
// 前面的全部组合成类型名。
//
//	make x = 5            → ("", "x")
//	make int x = 5        → ("int", "x")
//	make big int x = 5    → ("big int", "x")
//	make big big int x = 5 → ("big big int", "x")
func (p *Parser) parseTypeAndName() (string, *ast.Identifier) {
	// 词边界规则：
	//   有 =  → 收集到 = 之前的所有 IDENT
	//   没有 = → 只收集与第一个词同一行的 IDENT（即「类型... 变量名」）
	// 这样 "make int d" 后面紧跟的下一行标识符不会被吃进来。
	line := p.curToken.Line

	snap := p.snapshot()
	var words []string
	var toks []token.Token

	for p.curTokenIs(token.IDENT) && p.curToken.Line == line {
		words = append(words, p.curToken.Literal)
		toks = append(toks, p.curToken)
		if p.peekTokenIs(token.ASSIGN) {
			break
		}
		// 下一个词若换行或不接 IDENT，就停
		if !p.peekTokenIs(token.IDENT) {
			break
		}
		// 先记住位置，推进后若换行就回退到最后一个有效词
		saveCur, savePeek, saveLex := p.curToken, p.peekToken, p.l.SaveState()
		p.nextToken()
		if p.curToken.Line != line {
			p.curToken, p.peekToken = saveCur, savePeek
			p.l.RestoreState(saveLex)
			break
		}
	}

	if len(words) == 0 {
		p.restore(snap)
		return "", nil
	}

	if len(words) == 1 {
		name := &ast.Identifier{Token: toks[0], Value: words[0]}
		return "", name
	}

	typ := combineTypeWords(words[:len(words)-1])
	name := &ast.Identifier{Token: toks[len(toks)-1], Value: words[len(words)-1]}
	return typ, name
}

func (p *Parser) isTypeName(s string) bool {
	switch s {
	case "int", "float", "string", "str", "bool", "void", "any",
		"big", "long", "double", "char", "short":
		// big/long/double/char/short 单独出现时也可能组成复合类型
		// （big int、big float、long double），由 parseTypeName 组合
		return true
	}
	// 用户定义的类型（struct / class）
	if p.userTypes != nil && p.userTypes[s] {
		return true
	}
	return false
}

// parseCStyleFunctionStatement 解析 C++ 风格函数定义：
//
//	int add(int a, int b) { return a + b }
//
// 当前 curToken 是返回类型，peekToken 是函数名。
func (p *Parser) parseCStyleFunctionStatement() ast.Statement {
	// 返回类型可能是多个词：big int、long long、big float 等。
	// 规则：从当前词开始收集类型词，直到「下一个 IDENT 后面是 (」为止——
	// 那个 IDENT 就是函数名。
	var typeWords []string
	for p.curTokenIs(token.IDENT) {
		typeWords = append(typeWords, p.curToken.Literal)
		// 函数名判定：peek 是 ( 说明当前词已经是函数名了，不该再进类型
		if p.peekTokenIs(token.LPAREN) {
			// 当前词其实是函数名，从类型里剔除，还原到它之前
			if len(typeWords) > 1 {
				nameWord := typeWords[len(typeWords)-1]
				typeWords = typeWords[:len(typeWords)-1]
				retType := combineTypeWords(typeWords)
				if retType == "" {
					retType = typeWords[0]
				}
				nameTok := p.curToken
				p.nextToken() // 到 (
				if !p.curTokenIs(token.LPAREN) {
					return nil
				}
				params := p.parseTypedFunctionParameters()
				if params == nil {
					return nil
				}
				if !p.expectPeek(token.LBRACE) {
					return nil
				}
				body := p.parseBlockStatement()
				fn := &ast.FunctionLiteral{
					Token:      nameTok,
					Name:       nameWord,
					Parameters: params,
					Body:       body,
					ReturnType: retType,
				}
				return &ast.ExpressionStatement{Token: nameTok, Expression: fn}
			}
			// 只有一个词：说明没有返回类型，交给调用方
			break
		}
		// peek 不是 ( ：继续收集，但 peek 必须是 IDENT（类型词或函数名）
		if !p.peekTokenIs(token.IDENT) {
			break
		}
		p.nextToken()
	}

	retType := combineTypeWords(typeWords)
	if retType == "" && len(typeWords) > 0 {
		retType = typeWords[0]
	}

	p.nextToken() // curToken: 函数名
	nameTok := p.curToken

	if !p.expectPeek(token.LPAREN) {
		return nil
	}
	params := p.parseTypedFunctionParameters()
	if params == nil {
		return nil
	}
	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	body := p.parseBlockStatement()

	fn := &ast.FunctionLiteral{
		Token:      nameTok,
		Name:       nameTok.Literal,
		Parameters: params,
		Body:       body,
		ReturnType: retType,
	}
	return &ast.ExpressionStatement{Token: nameTok, Expression: fn}
}

// parseTypedFunctionParameters 解析带类型的参数列表：int a, float b, c
func (p *Parser) parseTypedFunctionParameters() []*ast.Identifier {
	idents := []*ast.Identifier{}
	if p.peekTokenIs(token.RPAREN) {
		p.nextToken()
		return idents
	}
	for {
		p.nextToken()
		// 可能是 "int a"、"big int a"、"big big int a" 或只是 "a"
		if p.curTokenIs(token.IDENT) && p.peekTokenIs(token.IDENT) && p.isTypeName(p.curToken.Literal) {
			// 收集连续的类型词，最后一个 IDENT 是参数名
			var typeWords []string
			for p.curTokenIs(token.IDENT) && p.peekTokenIs(token.IDENT) && p.isTypeName(p.curToken.Literal) {
				typeWords = append(typeWords, p.curToken.Literal)
				p.nextToken()
			}
			// 现在 curToken 是最后一个类型词或参数名
			if p.curTokenIs(token.IDENT) && p.isTypeName(p.curToken.Literal) && p.peekTokenIs(token.IDENT) {
				typeWords = append(typeWords, p.curToken.Literal)
				p.nextToken()
			}
			typeHint := combineTypeWords(typeWords)
			if !p.curTokenIs(token.IDENT) {
				p.errors = append(p.errors, fmt.Sprintf("line %d: expected parameter name after type, got %s", p.curToken.Line, p.curToken.Type))
				return nil
			}
			idents = append(idents, &ast.Identifier{
				Token:    p.curToken,
				Value:    p.curToken.Literal,
				TypeHint: typeHint,
			})
		} else if p.curTokenIs(token.IDENT) && p.peekTokenIs(token.ASTERISK) && p.isTypeName(p.curToken.Literal) {
			// int *ptr：指针参数
			typeHint := p.curToken.Literal + "*"
			p.nextToken() // 到 *
			p.nextToken() // 到参数名
			if !p.curTokenIs(token.IDENT) {
				p.errors = append(p.errors, fmt.Sprintf("line %d: 指针参数后面要写变量名", p.curToken.Line))
				return nil
			}
			idents = append(idents, &ast.Identifier{
				Token:    p.curToken,
				Value:    p.curToken.Literal,
				TypeHint: typeHint,
			})
		} else if p.curTokenIs(token.IDENT) {
			idents = append(idents, &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal})
		} else {
			p.errors = append(p.errors, fmt.Sprintf("line %d: expected parameter name, got %s", p.curToken.Line, p.curToken.Type))
			return nil
		}
		if p.peekTokenIs(token.COMMA) {
			p.nextToken()
			continue
		}
		break
	}
	if !p.expectPeek(token.RPAREN) {
		return nil
	}
	return idents
}

func (p *Parser) parseLetStatement() *ast.LetStatement {
	stmt := &ast.LetStatement{Token: p.curToken}

	// 推进到第一个实际 token
	p.nextToken()

	// 可选修饰符：traveller
	if p.curTokenIs(token.IDENT) && p.curToken.Literal == "traveller" {
		stmt.IsTraveller = true
		p.nextToken() // 到类型名或变量名
	}

	if !p.curTokenIs(token.IDENT) {
		p.errors = append(p.errors, fmt.Sprintf("line %d: expected identifier in let statement, got %s", p.curToken.Line, p.curToken.Type))
		return nil
	}

	// 收集连续 IDENT：最后一个前的都是类型词，最后一个是变量名。
	// 这样 "make int x", "make big int x", "make big big int x" 都能正确解析。
	varType, name := p.parseTypeAndName()
	if name == nil {
		p.errors = append(p.errors, fmt.Sprintf("line %d: expected variable name in let statement", p.curToken.Line))
		return nil
	}
	stmt.VarType = varType
	stmt.Name = name

	// 无初始值的声明：make int d
	// 用于先声明类型、稍后赋值的场景（如 inputs >> d）。
	if !p.peekTokenIs(token.ASSIGN) {
		p.consumeSemicolon()
		return stmt
	}
	p.nextToken() // 到 =

	p.nextToken()
	stmt.Value = p.parseExpression(LOWEST)

	// 类型标注优先：make dict d = {} 造空字典而非空列表。
	// 字面量 {} 默认是空列表（见 parseBraceLiteral），
	// 但写了 dict 标注时，空列表字面量改写成空字典。
	if stmt.VarType == "dict" {
		if arr, ok := stmt.Value.(*ast.ArrayLiteral); ok && len(arr.Elements) == 0 {
			stmt.Value = &ast.HashLiteral{
				Token: arr.Token,
				Pairs: map[ast.Expression]ast.Expression{},
			}
		}
	}

	p.consumeSemicolon()
	return stmt
}

func (p *Parser) parseConstStatement() *ast.ConstStatement {
	stmt := &ast.ConstStatement{Token: p.curToken}

	if !p.expectPeek(token.IDENT) {
		return nil
	}
	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	if !p.expectPeek(token.ASSIGN) {
		return nil
	}

	p.nextToken()
	stmt.Value = p.parseExpression(LOWEST)

	p.consumeSemicolon()
	return stmt
}

func (p *Parser) parseReturnStatement() *ast.ReturnStatement {
	stmt := &ast.ReturnStatement{Token: p.curToken}

	// return 后面直接是 } 或 ; 或 EOF 时，是裸 return，不消费 token
	// 让 block 循环能看到 } 正常结束
	if p.peekTokenIs(token.RBRACE) || p.peekTokenIs(token.SEMICOLON) || p.peekTokenIs(token.EOF) {
		return stmt
	}

	p.nextToken()
	stmt.ReturnValue = p.parseExpression(LOWEST)
	p.consumeSemicolon()
	return stmt
}

func (p *Parser) parseExpressionStatement() *ast.ExpressionStatement {
	stmt := &ast.ExpressionStatement{Token: p.curToken}
	stmt.Expression = p.parseExpression(LOWEST)

	// 语句级自增/自减糖：整条语句是 x++ / x-- 时仍等价 x += 1 / x -= 1，
	// 保留原有语句结果（新值）与 AST 形状；表达式位置由 PostfixExpression
	// 表示并返回旧值，前缀 ++x / --x 由 PrefixExpression 表示并返回新值。
	if post, ok := stmt.Expression.(*ast.PostfixExpression); ok {
		opTok := post.Token
		var assignType token.TokenType = token.PLUS_ASSIGN
		assignLit := "+="
		if opTok.Type == token.DECREMENT {
			assignType = token.MINUS_ASSIGN
			assignLit = "-="
		}
		assignTok := token.Token{Type: assignType, Literal: assignLit, Line: opTok.Line}
		valueTok := token.Token{Type: token.INT, Literal: "1", Line: opTok.Line}
		assign := &ast.AssignExpression{
			Token: assignTok,
			Left:  post.Operand,
			Value: &ast.IntegerLiteral{Token: valueTok, Value: 1},
		}
		p.consumeSemicolon()
		return &ast.ExpressionStatement{Token: assignTok, Expression: assign}
	}
	p.consumeSemicolon()
	return stmt
}

// isIncDecTarget 只接受语句自增/自减可写的目标：变量、下标、实例属性。
func isIncDecTarget(expr ast.Expression) bool {
	switch x := expr.(type) {
	case *ast.Identifier:
		return true
	case *ast.IndexExpression:
		return true
	case *ast.PropertyExpression:
		if _, isSuper := x.Object.(*ast.SuperExpression); isSuper {
			return false
		}
		return true
	default:
		return false
	}
}

// isDerefAssign 判断当前位置是否是 "*变量 = " 形式的解引用赋值
// 用于区分语句开头的 * 是解引用还是乘法
func (p *Parser) isDerefAssign() bool {
	if !p.curTokenIs(token.ASTERISK) {
		return false
	}
	// 需要看后面两个 token：IDENT 和 ASSIGN
	// 由于 parser 只有单 token 前瞻，这里用保守策略：
	// 只要 * 后面紧跟 IDENT，就当作解引用（乘法通常左边有操作数）
	return p.peekTokenIs(token.IDENT)
}

func (p *Parser) consumeSemicolon() {
	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}
}

func (p *Parser) parseBlockStatement() *ast.BlockStatement {
	block := &ast.BlockStatement{Token: p.curToken, Statements: []ast.Statement{}}

	p.nextToken()
	for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
		stmt := p.parseStatement()
		if stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}
		p.nextToken()
	}
	if p.curTokenIs(token.EOF) {
		p.errors = append(p.errors, fmt.Sprintf("line %d: expected } but reached end of input", p.curToken.Line))
	}
	return block
}

// 优先级常量
const (
	_           = iota
	LOWEST      // 1
	ARROWFN     // 2  箭头函数 =>（最松的运算符，右边整个表达式都是函数体）
	STREAM      // 3  << >>（C++ 数据流）
	ASSIGN      // 3  =
	LOGICAL     // 3  && ||
	EQUALS      // 4  == !=
	LESSGREATER // 5  < > <= >=
	SUM         // 6  + -
	PRODUCT     // 7  * / % **
	PREFIX      // 8  -x !x not x
	CALL        // 9  fn() obj.m()
	INDEX       // 10 arr[i]
	POSTFIX     // 11 x++ x--
)

var precedences = map[token.TokenType]int{
	token.SHL:          STREAM,
	token.SHR:          STREAM,
	token.ASSIGN:       ASSIGN,
	token.PLUS_ASSIGN:  ASSIGN,
	token.MINUS_ASSIGN: ASSIGN,
	token.MUL_ASSIGN:   ASSIGN,
	token.DIV_ASSIGN:   ASSIGN,
	token.MOD_ASSIGN:   ASSIGN,
	token.AND:          LOGICAL,
	token.OR:           LOGICAL,
	token.AND_KW:       LOGICAL,
	token.OR_KW:        LOGICAL,
	token.EQ:           EQUALS,
	token.NOT_EQ:       EQUALS,
	token.LT:           LESSGREATER,
	token.GT:           LESSGREATER,
	token.LTE:          LESSGREATER,
	token.GTE:          LESSGREATER,
	token.PLUS:         SUM,
	token.MINUS:        SUM,
	token.PIPE:         SUM,
	token.ARROW:        ARROWFN,
	token.ASTERISK:     PRODUCT,
	token.SLASH:        PRODUCT,
	token.MOD:          PRODUCT,
	token.POW:          PRODUCT,
	token.LPAREN:       CALL,
	token.LBRACKET:     INDEX,
	token.DOT:          CALL,
	token.INCREMENT:    POSTFIX,
	token.DECREMENT:    POSTFIX,
}

func (p *Parser) peekPrecedence() int {
	if pr, ok := precedences[p.peekToken.Type]; ok {
		return pr
	}
	return LOWEST
}

func (p *Parser) curPrecedence() int {
	if pr, ok := precedences[p.curToken.Type]; ok {
		return pr
	}
	return LOWEST
}

// parseExpression 主表达式解析（Pratt 解析器）
func (p *Parser) parseExpression(precedence int) ast.Expression {
	prefix := p.prefixParseFns[p.curToken.Type]
	if prefix == nil {
		p.noPrefixParseFnError(p.curToken.Type)
		return nil
	}
	leftExp := prefix()

	// &x 取地址只取一个标识符，后面即使是 * 也不再接（避免 "&x\n*p" 变成乘法）
	if px, ok := leftExp.(*ast.PrefixExpression); ok && px.Operator == "&" {
		return leftExp
	}

	for !p.peekTokenIs(token.SEMICOLON) && precedence < p.peekPrecedence() {
		// 换行隔开的 * 当作新语句的开头（解引用），不是乘法。
		// 这样 "print(x)\n*p = 1" 不会被解析成 "print(x) * p = 1"。
		if p.peekTokenIs(token.ASTERISK) && p.peekToken.Line > p.curToken.Line {
			return leftExp
		}
		// 换行隔开的 ( 或 [ 也不接续：避免
		//   let a = new N(5)
		//   (a).v
		// 被解析成 new N(5)(a).v 的调用
		if (p.peekTokenIs(token.LPAREN) || p.peekTokenIs(token.LBRACKET)) &&
			p.peekToken.Line > p.curToken.Line {
			return leftExp
		}
		// 同理：换行隔开的 & 也是新语句
		if p.peekTokenIs(token.AMPERSAND) && p.peekToken.Line > p.curToken.Line {
			return leftExp
		}
		infix := p.infixParseFns[p.peekToken.Type]
		if infix == nil {
			return leftExp
		}
		p.nextToken()
		leftExp = infix(leftExp)
	}
	return leftExp
}

// ---- 前缀解析 ----

func (p *Parser) parseIdentifier() ast.Expression {
	// C++ 风格强制转换：static_cast<int>(x)
	if p.curToken.Literal == "static_cast" && p.peekTokenIs(token.LT) {
		return p.parseStaticCast()
	}
	return &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
}

// parseStaticCast 解析 static_cast<T>(expr)，在语法树里降级成 T(expr) 调用。
// 这样转换逻辑直接复用 int/float/str 内置函数，无需单独的 AST 节点。
func (p *Parser) parseStaticCast() ast.Expression {
	castTok := p.curToken

	if !p.expectPeek(token.LT) {
		return nil
	}
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	typeName := p.curToken.Literal
	if !p.expectPeek(token.GT) {
		return nil
	}
	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	p.nextToken()
	expr := p.parseExpression(LOWEST)
	if expr == nil {
		return nil
	}
	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	var fn string
	switch typeName {
	case "int", "integer", "int64":
		fn = "int"
	case "float", "double", "float64":
		fn = "float"
	case "str", "string":
		fn = "str"
	default:
		p.errors = append(p.errors,
			fmt.Sprintf("static_cast: 不支持的类型 %q（可用 int / float / str）", typeName))
		return nil
	}

	return &ast.CallExpression{
		Token: castTok,
		Function: &ast.Identifier{
			Token: token.Token{Type: token.IDENT, Literal: fn},
			Value: fn,
		},
		Arguments: []ast.Expression{expr},
	}
}

func (p *Parser) parseIntegerLiteral() ast.Expression {
	lit := &ast.IntegerLiteral{Token: p.curToken, Raw: p.curToken.Literal}
	v, err := strconv.ParseInt(p.curToken.Literal, 0, 64)
	if err != nil {
		// 超出 int64 范围：当作 BigInt 字面量
		// （math/big 不限位数，能处理任意长的数字）
		return &ast.BigIntLiteral{Token: p.curToken, Value: p.curToken.Literal}
	}
	lit.Value = v
	return lit
}

func (p *Parser) parseFloatLiteral() ast.Expression {
	lit := &ast.FloatLiteral{Token: p.curToken}
	v, err := strconv.ParseFloat(p.curToken.Literal, 64)
	if err != nil {
		p.errors = append(p.errors, fmt.Sprintf("could not parse %q as float", p.curToken.Literal))
		return nil
	}
	lit.Value = v
	return lit
}

func (p *Parser) parseStringLiteral() ast.Expression {
	return &ast.StringLiteral{Token: p.curToken, Value: p.curToken.Literal}
}

// parseTemplateString 把 "你好 ${name}，今年 ${age + 1} 岁" 降级为
// ("你好 " + str(name)) + ("，今年 " + str(age + 1)) + " 岁"。
// 不新增运行时对象，也不改字符串的 str() 语义；插值内支持完整表达式和嵌套字符串。
func (p *Parser) parseTemplateString() ast.Expression {
	tok := p.curToken
	// tok.Literal 是解码后的内容（不含外层引号）。
	// 转义的 \${ 在词法器里把 $ 换成了哨兵，这里保持哨兵直到输出文本时才还原，
	// 这样扫描 ${ 时不会误判。
	s := tok.Literal
	var result ast.Expression

	appendPart := func(expr ast.Expression) {
		if result == nil {
			result = expr
			return
		}
		result = &ast.InfixExpression{Token: tok, Left: result, Operator: "+", Right: expr}
	}

	for len(s) > 0 {
		start := indexInterp(s)
		if start < 0 {
			if s != "" {
				appendPart(&ast.StringLiteral{Token: tok, Value: restoreEsc(s)})
			}
			break
		}
		if start > 0 {
			appendPart(&ast.StringLiteral{Token: tok, Value: restoreEsc(s[:start])})
		}

		bodyStart := start + 2
		depth := 1
		quote := byte(0)
		escaped := false
		end := -1
		for i := bodyStart; i < len(s); i++ {
			c := s[i]
			if quote != 0 {
				if escaped {
					escaped = false
				} else if c == '\\' {
					escaped = true
				} else if c == quote {
					quote = 0
				}
				continue
			}
			switch c {
			case '"', '\'':
				quote = c
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					end = i
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			p.errors = append(p.errors,
				fmt.Sprintf("line %d: 字符串插值缺少结束符 }", tok.Line))
			return nil
		}

		body := s[bodyStart:end]
		sub := New(lexer.New(body))
		expr := sub.parseExpression(LOWEST)
		if len(sub.errors) > 0 {
			for _, e := range sub.errors {
				p.errors = append(p.errors,
					fmt.Sprintf("line %d: 字符串插值 ${%s}：%s", tok.Line, body, e))
			}
			return nil
		}
		if expr == nil {
			p.errors = append(p.errors,
				fmt.Sprintf("line %d: 字符串插值 ${%s} 不是有效表达式", tok.Line, body))
			return nil
		}
		appendPart(&ast.CallExpression{
			Token: tok,
			Function: &ast.Identifier{
				Token: token.Token{Type: token.IDENT, Literal: "str", Line: tok.Line},
				Value: "str",
			},
			Arguments: []ast.Expression{expr},
		})
		s = s[end+1:]
	}

	if result == nil {
		return &ast.StringLiteral{Token: tok, Value: ""}
	}
	return result
}

// indexInterp 找下一个未转义的 "${" 起始位置，没有返回 -1
func indexInterp(s string) int {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '$' && s[i+1] == '{' {
			return i
		}
	}
	return -1
}

// restoreEsc 把转义占位符还原成字面量 $
func restoreEsc(s string) string {
	if strings.IndexByte(s, lexer.EscSentinel()) < 0 {
		return s
	}
	return strings.ReplaceAll(s, string(lexer.EscSentinel()), "$")
}

func (p *Parser) parseBooleanLiteral() ast.Expression {
	return &ast.BooleanLiteral{Token: p.curToken, Value: p.curTokenIs(token.TRUE)}
}

func (p *Parser) parseNilLiteral() ast.Expression {
	return &ast.NilLiteral{Token: p.curToken}
}

func (p *Parser) parsePrefixExpression() ast.Expression {
	exp := &ast.PrefixExpression{Token: p.curToken, Operator: p.curToken.Literal}
	p.nextToken()
	exp.Right = p.parseExpression(PREFIX)
	return exp
}

// parseIncDecPrefixExpression 解析前缀 ++x / --x：返回自增/自减后的新值。
// 目标必须是变量、数组下标或实例属性（与语句级糖一致，排除 super 属性）。
func (p *Parser) parseIncDecPrefixExpression() ast.Expression {
	tok := p.curToken
	p.nextToken()
	operand := p.parseExpression(PREFIX)
	if operand == nil {
		return nil
	}
	if !isIncDecTarget(operand) {
		p.errors = append(p.errors, fmt.Sprintf("line %d: %s 只能用于变量、数组下标或属性", tok.Line, tok.Literal))
		return operand
	}
	return &ast.PrefixExpression{Token: tok, Operator: tok.Literal, Right: operand}
}

// parsePostfixExpression 解析后缀 x++ / x--：返回修改前的旧值。
// 这里不推进当前 token（操作符即表达式最后一个 token），让外层 Pratt
// 循环继续用 peekToken 连接后续中缀运算符（如 x++ + 1、x++[0]）。
func (p *Parser) parsePostfixExpression(left ast.Expression) ast.Expression {
	tok := p.curToken
	if !isIncDecTarget(left) {
		p.errors = append(p.errors, fmt.Sprintf("line %d: %s 只能用于变量、数组下标或属性", tok.Line, tok.Literal))
		return left
	}
	return &ast.PostfixExpression{Token: tok, Operator: tok.Literal, Operand: left}
}

func (p *Parser) parseGroupedExpression() ast.Expression {
	// 先尝试箭头函数：(a, b) => body / () => body
	if fn := p.tryParseArrowFromParen(); fn != nil {
		return fn
	}

	p.nextToken()
	exp := p.parseExpression(LOWEST)
	if !p.expectPeek(token.RPAREN) {
		return nil
	}
	return exp
}

// parseSingleParamArrow 处理 x => expr 形式（中缀，左边是参数名）。
func (p *Parser) parseSingleParamArrow(left ast.Expression) ast.Expression {
	id, ok := left.(*ast.Identifier)
	if !ok {
		p.errors = append(p.errors,
			fmt.Sprintf("line %d: 箭头函数 => 左边必须是参数名或 (参数列表)", p.curToken.Line))
		return nil
	}
	arrowTok := p.curToken
	p.nextToken() // 到 => 后面

	lit := &ast.FunctionLiteral{
		Token:      arrowTok,
		Parameters: []*ast.Identifier{{Token: id.Token, Value: id.Value}},
	}
	if p.curTokenIs(token.LBRACE) {
		lit.Body = p.parseBlockStatement()
		return lit
	}
	expr := p.parseExpression(LOWEST)
	if expr == nil {
		return nil
	}
	lit.Body = &ast.BlockStatement{
		Token:      arrowTok,
		Statements: []ast.Statement{&ast.ReturnStatement{Token: arrowTok, ReturnValue: expr}},
	}
	return lit
}

// tryParseArrowFromParen 判断当前 "(" 是不是箭头函数的参数列表。
//
// 判断过程需要向后看若干 token，所以先给 lexer 和 parser 的游标拍快照，
// 看完无论成功失败都不影响原有状态：
//   - 成功：返回函数字面量，游标停在函数体之后
//   - 失败：还原快照，调用方按普通分组表达式继续
//
// 之前试过只回滚 curToken/peekToken 两个字段，因为前瞻深度可能超过 2
// （"(a, b)" 要看 4 个 token），导致 "(5 + 10)" 这类普通括号被解析坏。
func (p *Parser) tryParseArrowFromParen() ast.Expression {
	openTok := p.curToken
	savedCur, savedPeek := p.curToken, p.peekToken
	savedLex := p.l.SaveState()
	savedErrs := len(p.errors)

	fail := func() ast.Expression {
		p.curToken = savedCur
		p.peekToken = savedPeek
		p.l.RestoreState(savedLex)
		if len(p.errors) > savedErrs {
			p.errors = p.errors[:savedErrs]
		}
		return nil
	}

	// 进到 "(" 后面
	p.nextToken()

	var params []*ast.Identifier
	if !p.curTokenIs(token.RPAREN) {
		// 必须是「标识符, 标识符, ...」
		for {
			if !p.curTokenIs(token.IDENT) {
				return fail()
			}
			params = append(params, &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal})
			if p.peekTokenIs(token.COMMA) {
				p.nextToken() // 到 ,
				p.nextToken() // 到下一个标识符
				continue
			}
			break
		}
		if !p.peekTokenIs(token.RPAREN) {
			return fail()
		}
		p.nextToken() // 到 )
	}

	// curToken 是 ")"，下一个必须是 =>
	if !p.peekTokenIs(token.ARROW) {
		return fail()
	}
	p.nextToken() // 到 =>
	p.nextToken() // 到函数体第一个 token

	lit := &ast.FunctionLiteral{Token: openTok, Parameters: params}
	if p.curTokenIs(token.LBRACE) {
		lit.Body = p.parseBlockStatement()
		return lit
	}

	// 单表达式：包装成 { return expr }
	expr := p.parseExpression(LOWEST)
	if expr == nil {
		return fail()
	}
	lit.Body = &ast.BlockStatement{
		Token:      openTok,
		Statements: []ast.Statement{&ast.ReturnStatement{Token: openTok, ReturnValue: expr}},
	}
	return lit
}

func (p *Parser) parseIfExpression() ast.Expression {
	exp := &ast.IfExpression{Token: p.curToken}

	// 可选括号：if (cond) 或 if cond
	if p.peekTokenIs(token.LPAREN) {
		p.nextToken() // 消费 (
		p.nextToken()
		exp.Condition = p.parseExpression(LOWEST)
		if !p.expectPeek(token.RPAREN) {
			return nil
		}
	} else {
		p.nextToken()
		exp.Condition = p.parseExpression(LOWEST)
	}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	exp.Consequence = p.parseBlockStatement()

	// elif / else 分支
	//
	// 注意：elif 和 else 是**平级**的续接分支，都挂到当前 IfExpression 的
	// Alternative 上。elif 走递归（parseIfExpression 会把 elif 当作 if 处理，
	// 并继续吃掉它后面的 else），所以整条链最多只有一个最终 else。
	switch {
	case p.peekTokenIs(token.ELIF):
		// if c {} elif c2 {} else {}
		p.nextToken() // curToken: elif
		alt := p.parseIfExpression()
		if alt == nil {
			return nil
		}
		exp.Alternative = &ast.BlockStatement{
			Statements: []ast.Statement{
				&ast.ExpressionStatement{Token: p.curToken, Expression: alt},
			},
		}
	case p.peekTokenIs(token.ELSE):
		p.nextToken() // curToken: } → else
		p.nextToken() // curToken: else → { 或 if 或 elif
		switch {
		case p.curTokenIs(token.IF), p.curTokenIs(token.ELIF):
			// else if / else elif：当前 token 就是 if/elif，直接递归
			alt := p.parseIfExpression()
			if alt == nil {
				return nil
			}
			exp.Alternative = &ast.BlockStatement{
				Statements: []ast.Statement{
					&ast.ExpressionStatement{Token: alt.(*ast.IfExpression).Token, Expression: alt},
				},
			}
		case p.curTokenIs(token.LBRACE):
			exp.Alternative = p.parseBlockStatement()
		default:
			p.peekError(token.LBRACE)
			return nil
		}
	}
	return exp
}

func (p *Parser) parseWhileExpression() ast.Expression {
	exp := &ast.WhileExpression{Token: p.curToken}

	// 可选括号
	if p.peekTokenIs(token.LPAREN) {
		p.nextToken()
		p.nextToken()
		exp.Condition = p.parseExpression(LOWEST)
		if !p.expectPeek(token.RPAREN) {
			return nil
		}
	} else {
		p.nextToken()
		exp.Condition = p.parseExpression(LOWEST)
	}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	exp.Body = p.parseBlockStatement()
	exp.Alternative = p.parseLoopAlternative()
	return exp
}

// parseLoopAlternative 解析循环体后的可选 else 分支
func (p *Parser) parseLoopAlternative() *ast.BlockStatement {
	if !p.peekTokenIs(token.ELSE) {
		return nil
	}
	p.nextToken() // curToken: } → else
	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	return p.parseBlockStatement()
}

func (p *Parser) parseForExpression() ast.Expression {
	exp := &ast.ForExpression{Token: p.curToken}

	// 可选括号
	hasParen := p.peekTokenIs(token.LPAREN)
	if hasParen {
		p.nextToken()
	}
	p.nextToken()

	if !p.curTokenIs(token.IDENT) {
		p.errors = append(p.errors, fmt.Sprintf("line %d: expected identifier in for loop", p.curToken.Line))
		return nil
	}
	exp.Variable = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	if !p.expectPeek(token.IN) {
		return nil
	}
	p.nextToken()
	exp.Iterable = p.parseExpression(LOWEST)

	if hasParen {
		if !p.expectPeek(token.RPAREN) {
			return nil
		}
	}
	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	exp.Body = p.parseBlockStatement()
	exp.Alternative = p.parseLoopAlternative()
	return exp
}

// tryParseTypeParams 尝试解析泛型参数列表 <T, U>。
// 成功返回参数名列表并把 curToken 停在 RANGLE 上；失败时回滚并返回 ok=false。
func (p *Parser) tryParseTypeParams() ([]string, bool) {
	snap := p.snapshot()
	p.nextToken() // 到 <

	var names []string
	for {
		if !p.expectPeek(token.IDENT) {
			p.restore(snap)
			return nil, false
		}
		names = append(names, p.curToken.Literal)
		if p.peekTokenIs(token.COMMA) {
			p.nextToken()
			continue
		}
		break
	}
	if !p.expectPeek(token.GT) {
		p.restore(snap)
		return nil, false
	}
	// 必须有 ( 紧跟其后，否则不是泛型
	if !p.peekTokenIs(token.LPAREN) {
		p.restore(snap)
		return nil, false
	}
	return names, true
}

func (p *Parser) parseFunctionLiteral() ast.Expression {
	lit := &ast.FunctionLiteral{Token: p.curToken}

	// 可选的函数名：fn name(params) {...}
	if p.peekTokenIs(token.IDENT) {
		p.nextToken()
		lit.Name = p.curToken.Literal
	}

	// 可选的泛型参数：fn name<T, U>(params) {...}
	// 只在紧跟 < 且后面形如 标识符[, 标识符]* > ( 时才当作泛型，
	// 避免把 fn f(a < b) 这类比较误判成泛型。
	if p.peekTokenIs(token.LT) {
		if params, ok := p.tryParseTypeParams(); ok {
			lit.TypeParams = params
		}
	}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}
	lit.Parameters = p.parseFunctionParameters()
	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	lit.Body = p.parseBlockStatement()

	// 可选 else：fn f() { ... } else { ... }
	// 函数体执行完后运行，类似 C++ 的 RAII / Go 的 defer
	if p.peekTokenIs(token.ELSE) {
		p.nextToken() // curToken: } → else
		if p.expectPeek(token.LBRACE) {
			lit.Alternative = p.parseBlockStatement()
		}
	}

	return lit
}

// parseFunctionParameters 解析 fn 函数的参数列表。
// 支持带类型注解的写法：
//
//	fn f(a, b)              无类型
//	fn f(int a, int b)      带类型
//	fn f(big int a)         复合类型
//	fn f(int *p)            指针类型
func (p *Parser) parseFunctionParameters() []*ast.Identifier {
	idents := []*ast.Identifier{}
	if p.peekTokenIs(token.RPAREN) {
		p.nextToken()
		return idents
	}
	for {
		p.nextToken()
		if !p.curTokenIs(token.IDENT) {
			p.errors = append(p.errors, fmt.Sprintf("line %d: expected parameter name, got %s", p.curToken.Line, p.curToken.Type))
			return nil
		}

		// 判断是否有类型前缀：当前是类型词且后面是 IDENT 或 *
		if p.peekTokenIs(token.IDENT) && p.isTypeName(p.curToken.Literal) {
			// 复合类型：收集连续的类型词
			// 循环退出时 curToken 已经是参数名（peek 不是 IDENT 了）
			var typeWords []string
			typeWords = append(typeWords, p.curToken.Literal) // 第一个类型词
			p.nextToken()
			for p.curTokenIs(token.IDENT) && p.peekTokenIs(token.IDENT) && p.isTypeName(p.curToken.Literal) {
				typeWords = append(typeWords, p.curToken.Literal)
				p.nextToken()
			}
			// 现在 curToken 是参数名
			if !p.curTokenIs(token.IDENT) {
				p.errors = append(p.errors, fmt.Sprintf("line %d: expected parameter name after type, got %s", p.curToken.Line, p.curToken.Type))
				return nil
			}
			typeHint := combineTypeWords(typeWords)
			idents = append(idents, &ast.Identifier{
				Token:    p.curToken,
				Value:    p.curToken.Literal,
				TypeHint: typeHint,
			})
		} else if p.peekTokenIs(token.ASTERISK) && p.isTypeName(p.curToken.Literal) {
			// 指针类型：int *p
			typeHint := p.curToken.Literal + "*"
			p.nextToken() // 到 *
			p.nextToken() // 到参数名
			if !p.curTokenIs(token.IDENT) {
				p.errors = append(p.errors, fmt.Sprintf("line %d: expected parameter name after *, got %s", p.curToken.Line, p.curToken.Type))
				return nil
			}
			idents = append(idents, &ast.Identifier{
				Token:    p.curToken,
				Value:    p.curToken.Literal,
				TypeHint: typeHint,
			})
		} else {
			// 无类型注解
			idents = append(idents, &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal})
		}

		if p.peekTokenIs(token.COMMA) {
			p.nextToken()
			continue
		}
		break
	}
	if !p.expectPeek(token.RPAREN) {
		return nil
	}
	return idents
}

func (p *Parser) parseArrayLiteral() ast.Expression {
	arr := &ast.ArrayLiteral{Token: p.curToken}
	arr.Elements = p.parseExpressionList(token.RBRACKET)
	return arr
}

// parseBraceLiteral 解析 { } 字面量，自动区分列表和字典：
//
//	{1, 2, 3}          → 列表
//	{"a": 1, "b": 2}   → 字典
//	{}                 → 空列表
//
// 判断方法：空的就是空列表；否则先解析第一个元素，
// 后面紧跟冒号就按字典走，否则按列表走。
// 这样 [] 和 {} 两种写法都能表示列表，旧代码不用改。
//
// 空 {} 当空列表是历史包袱，别改——旧代码里一堆 `let xs = {}`。
// 想造空字典只能写 `json.parse("{}")` 或者带 dict 标注，真他妈别扭。
// FIXME: 等哪天允许破坏兼容再改成空字典。
func (p *Parser) parseBraceLiteral() ast.Expression {
	tok := p.curToken

	// 空 {}：当空列列表
	if p.peekTokenIs(token.RBRACE) {
		p.nextToken()
		return &ast.ArrayLiteral{Token: tok, Elements: []ast.Expression{}}
	}

	// 预判：给解析器拍快照，解析第一个元素看后面是不是冒号
	snap := p.snapshot()
	p.nextToken()
	first := p.parseExpression(LOWEST)
	isHash := first != nil && p.peekTokenIs(token.COLON)
	p.restore(snap)

	if isHash {
		return p.parseHashLiteral()
	}

	// 列表：逐个解析元素
	arr := &ast.ArrayLiteral{Token: tok}
	for !p.peekTokenIs(token.RBRACE) {
		p.nextToken()
		el := p.parseExpression(LOWEST)
		if el == nil {
			return nil
		}
		arr.Elements = append(arr.Elements, el)
		if !p.peekTokenIs(token.RBRACE) && !p.expectPeek(token.COMMA) {
			return nil
		}
	}
	if !p.expectPeek(token.RBRACE) {
		return nil
	}
	return arr
}

func (p *Parser) parseHashLiteral() ast.Expression {
	hash := &ast.HashLiteral{Token: p.curToken, Pairs: make(map[ast.Expression]ast.Expression)}

	for !p.peekTokenIs(token.RBRACE) {
		p.nextToken()
		key := p.parseExpression(LOWEST)
		if !p.expectPeek(token.COLON) {
			return nil
		}
		p.nextToken()
		value := p.parseExpression(LOWEST)
		hash.Pairs[key] = value
		if !p.peekTokenIs(token.RBRACE) && !p.expectPeek(token.COMMA) {
			return nil
		}
	}
	if !p.expectPeek(token.RBRACE) {
		return nil
	}
	return hash
}

// parseInterfaceLiteral 解析接口声明：
//
//	interface Animal {
//	    fn speak()
//	    fn name()
//	}
func (p *Parser) parseInterfaceLiteral() ast.Expression {
	il := &ast.InterfaceLiteral{Token: p.curToken}

	if !p.expectPeek(token.IDENT) {
		return nil
	}
	il.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// 接口继承：interface B extends A, C { ... }（extends 按 IDENT 处理）
	if p.peekTokenIs(token.IDENT) && p.peekToken.Literal == "extends" {
		p.nextToken() // 消费 extends
		if !p.expectPeek(token.IDENT) {
			return nil
		}
		il.Extends = append(il.Extends, &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal})
		for p.peekTokenIs(token.COMMA) {
			p.nextToken() // 消费逗号
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			il.Extends = append(il.Extends, &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal})
		}
	}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	p.nextToken()
	for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
		// 方法签名：fn name(params)
		if p.curTokenIs(token.FN) {
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			m := &ast.InterfaceMethod{Name: p.curToken.Literal}

			if !p.expectPeek(token.LPAREN) {
				return nil
			}
			// 解析参数（可能带类型）
			if !p.peekTokenIs(token.RPAREN) {
				p.nextToken()
				for {
					if p.curTokenIs(token.IDENT) {
						m.Params = append(m.Params, &ast.Identifier{
							Token: p.curToken,
							Value: p.curToken.Literal,
						})
					}
					if p.peekTokenIs(token.COMMA) {
						p.nextToken()
						p.nextToken()
						continue
					}
					break
				}
			}
			if !p.expectPeek(token.RPAREN) {
				return nil
			}
			il.Methods = append(il.Methods, m)
		}
		p.nextToken()
	}

	if !p.curTokenIs(token.RBRACE) {
		p.errors = append(p.errors, "interface 缺少 }")
		return nil
	}
	return il
}

// parseTransactionStatement 解析事务块：
//
//	transaction { ... }
func (p *Parser) parseTransactionStatement() ast.Statement {
	stmt := &ast.TransactionStatement{Token: p.curToken}
	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	stmt.Body = p.parseBlockStatement()
	return stmt
}

// parseStructLiteral 解析 C 风格结构体：
//
//	struct Point {
//	    int x
//	    int y
//	}
//
// 或者带分号的写法：
//
//	struct Point { int x; int y }
func (p *Parser) parseStructLiteral() ast.Expression {
	cl := &ast.ClassLiteral{
		Token:        p.curToken,
		Methods:      make(map[string]*ast.FunctionLiteral),
		Properties:   make(map[string]ast.Expression),
		IsStruct:     true,
		StructFields: []string{},
	}

	if !p.expectPeek(token.IDENT) {
		return nil
	}
	cl.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
	p.userTypes[cl.Name.Value] = true // 登记为可用类型名

	// 泛型参数：struct Pair<T> { T first; T second }
	if p.peekTokenIs(token.LT) {
		p.nextToken()
		for {
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			cl.TypeParams = append(cl.TypeParams, p.curToken.Literal)
			// 登记为类型名，让 T first 能被识别
			p.userTypes[p.curToken.Literal] = true
			if p.peekTokenIs(token.COMMA) {
				p.nextToken()
				continue
			}
			break
		}
		if !p.expectPeek(token.GT) {
			return nil
		}
	}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	// 解析字段：每行是 "类型 名字" 或 "名字"；也允许 fn 方法
	p.nextToken()
	for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
		if p.curTokenIs(token.SEMICOLON) {
			p.nextToken()
			continue
		}

		// struct 里也允许定义方法
		if p.curTokenIs(token.FN) {
			fn := p.parseFunctionLiteral()
			if fl, ok := fn.(*ast.FunctionLiteral); ok && fl.Name != "" {
				cl.Methods[fl.Name] = fl
			}
			p.nextToken()
			continue
		}

		fieldName := ""
		fieldType := ""

		if p.curTokenIs(token.IDENT) && p.isTypeName(p.curToken.Literal) &&
			p.peekTokenIs(token.IDENT) {
			// 类型 名字
			fieldType = p.curToken.Literal
			p.nextToken()
			fieldName = p.curToken.Literal
		} else if p.curTokenIs(token.IDENT) {
			fieldName = p.curToken.Literal
		} else {
			p.nextToken()
			continue
		}

		if fieldName != "" {
			cl.StructFields = append(cl.StructFields, fieldName)
			// 有类型的字段用零值初始化
			cl.Properties[fieldName] = zeroValueForType(fieldType)
		}

		// 跳过可选的分号
		if p.peekTokenIs(token.SEMICOLON) {
			p.nextToken()
		}
		p.nextToken()
	}

	return cl
}

// zeroValueForType 返回类型的零值表达式
func zeroValueForType(typeName string) ast.Expression {
	tok := token.Token{Type: token.INT, Literal: "0"}
	switch typeName {
	case "string", "str":
		return &ast.StringLiteral{Token: token.Token{Type: token.STRING, Literal: ""}, Value: ""}
	case "bool":
		return &ast.BooleanLiteral{Token: token.Token{Type: token.FALSE, Literal: "false"}, Value: false}
	case "float":
		return &ast.FloatLiteral{Token: token.Token{Type: token.FLOAT, Literal: "0.0"}, Value: 0}
	}
	return &ast.IntegerLiteral{Token: tok, Value: 0}
}

func (p *Parser) parseClassLiteral() ast.Expression {
	cl := &ast.ClassLiteral{
		Token:      p.curToken,
		Methods:    make(map[string]*ast.FunctionLiteral),
		Properties: make(map[string]ast.Expression),
	}

	if !p.expectPeek(token.IDENT) {
		return nil
	}
	cl.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
	p.userTypes[cl.Name.Value] = true // 登记为可用类型名

	// 泛型参数：class Box<T> / class Pair<T, U>
	if p.peekTokenIs(token.LT) {
		p.nextToken() // 到 <
		for {
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			cl.TypeParams = append(cl.TypeParams, p.curToken.Literal)
			p.userTypes[p.curToken.Literal] = true // T 可作为类型名
			if p.peekTokenIs(token.COMMA) {
				p.nextToken()
				continue
			}
			break
		}
		if !p.expectPeek(token.GT) {
			return nil
		}
	}

	// extends 处理：extends 目前不是关键字，按 IDENT 处理
	if p.peekTokenIs(token.IDENT) && p.peekToken.Literal == "extends" {
		p.nextToken() // 消费 extends
		p.nextToken()
		cl.SuperClass = p.parseExpression(LOWEST)
	}

	// implements A, B 处理
	if p.peekTokenIs(token.IDENT) && p.peekToken.Literal == "implements" {
		p.nextToken() // 消费 implements
		for {
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			cl.Interfaces = append(cl.Interfaces, &ast.Identifier{
				Token: p.curToken,
				Value: p.curToken.Literal,
			})
			if p.peekTokenIs(token.COMMA) {
				p.nextToken()
				continue
			}
			break
		}
	}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	p.nextToken()
	for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
		if p.curTokenIs(token.IDENT) {
			name := p.curToken.Literal
			nameTok := p.curToken
			switch {
			case p.peekTokenIs(token.LPAREN):
				// 方法定义：name(params) {...}
				cl.Methods[name] = p.parseMethod(name, nameTok)
			case p.isTypeName(name) && p.peekTokenIs(token.IDENT):
				// C++ 风格带返回类型的方法：int get() / T get()
				retType := name
				p.nextToken() // 到方法名
				methodName := p.curToken.Literal
				methodTok := p.curToken
				if p.peekTokenIs(token.LPAREN) {
					m := p.parseMethod(methodName, methodTok)
					if m != nil {
						m.ReturnType = retType
						cl.Methods[methodName] = m
					}
				}
			case p.peekTokenIs(token.ASSIGN):
				// 属性定义：name = value
				p.nextToken()
				p.nextToken()
				cl.Properties[name] = p.parseExpression(LOWEST)
			}
		}
		p.nextToken()
	}
	return cl
}

// parseMethod 解析类方法定义（当前 curToken 是方法名，peekToken 是 '('）
func (p *Parser) parseMethod(name string, nameTok token.Token) *ast.FunctionLiteral {
	lit := &ast.FunctionLiteral{Token: nameTok, Name: name}
	if !p.expectPeek(token.LPAREN) {
		return nil
	}
	// 参数可能带类型标注：set(T x) / add(int a, int b)
	lit.Parameters = p.parseTypedFunctionParameters()
	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	lit.Body = p.parseBlockStatement()

	// 可选 else：方法体执行完后运行
	if p.peekTokenIs(token.ELSE) {
		p.nextToken()
		if p.expectPeek(token.LBRACE) {
			lit.Alternative = p.parseBlockStatement()
		}
	}

	return lit
}

func (p *Parser) parseNewExpression() ast.Expression {
	exp := &ast.NewExpression{Token: p.curToken}
	p.nextToken()

	// 先读类名（可能是 IDENT）
	if p.curTokenIs(token.IDENT) {
		exp.Class = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
	} else {
		exp.Class = p.parseExpression(CALL)
	}

	// 泛型实参：new Box<int>(5)
	if p.peekTokenIs(token.LT) {
		p.nextToken() // 到 <
		for {
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			exp.TypeArgs = append(exp.TypeArgs, p.curToken.Literal)
			if p.peekTokenIs(token.COMMA) {
				p.nextToken()
				continue
			}
			break
		}
		if !p.expectPeek(token.GT) {
			return nil
		}
	}

	// 若后面紧跟 '('，解析构造参数
	if p.peekTokenIs(token.LPAREN) {
		p.nextToken() // 消费 (
		exp.Arguments = p.parseExpressionList(token.RPAREN)
	}
	return exp
}

func (p *Parser) parseThisExpression() ast.Expression {
	return &ast.ThisExpression{Token: p.curToken}
}

func (p *Parser) parseSuperExpression() ast.Expression {
	// super 单独作为一个表达式；super.method(...) 由 parseDotExpression 处理
	return &ast.SuperExpression{Token: p.curToken}
}

func (p *Parser) parseMatchExpression() ast.Expression {
	exp := &ast.MatchExpression{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}
	p.nextToken()
	exp.Value = p.parseExpression(LOWEST)
	if !p.expectPeek(token.RPAREN) {
		return nil
	}
	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	p.nextToken()
	for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
		switch {
		case p.curTokenIs(token.CASE):
			p.nextToken()
			cond := p.parseExpression(LOWEST)
			if !p.expectPeek(token.COLON) {
				return nil
			}
			if !p.expectPeek(token.LBRACE) {
				return nil
			}
			body := p.parseBlockStatement()
			exp.Cases = append(exp.Cases, &ast.MatchCase{Condition: cond, Body: body})
		case p.curTokenIs(token.DEFAULT):
			if !p.expectPeek(token.COLON) {
				return nil
			}
			if !p.expectPeek(token.LBRACE) {
				return nil
			}
			exp.Default = p.parseBlockStatement()
		}
		p.nextToken()
	}
	return exp
}

// ---- 中缀解析 ----

func (p *Parser) parseInfixExpression(left ast.Expression) ast.Expression {
	exp := &ast.InfixExpression{
		Token:    p.curToken,
		Left:     left,
		Operator: p.curToken.Literal,
	}
	prec := p.curPrecedence()
	p.nextToken()
	exp.Right = p.parseExpression(prec)
	return exp
}

// parseStreamExpression 解析 C++ 风格数据流：
//
//	prints << x     输出
//	inputs >> name  读入
//
// 两者都按中缀表达式处理，求值时按左操作数决定方向。
// parsePointerExpression 解析 &x（取地址）
// 注意：这里只吃一个标识符就返回，不参与后续中缀运算，
// 否则 "&x\n*p = 1" 会被误解析成 "(&x) * p"。
func (p *Parser) parsePointerExpression() ast.Expression {
	tok := p.curToken
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	// 手动推进到下一个 token，让外层看到的是 &x 之后的内容
	// 这样 "&x" 和后面的 "*p" 不会被连成乘法
	return &ast.PrefixExpression{
		Token:    tok,
		Operator: "&",
		Right:    &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal},
	}
}

// parseDerefExpression 解析 *p（解引用）
func (p *Parser) parseDerefExpression() ast.Expression {
	tok := p.curToken
	prec := PREFIX
	p.nextToken()
	right := p.parseExpression(prec)
	return &ast.PrefixExpression{
		Token:    tok,
		Operator: "*",
		Right:    right,
	}
}

// parseArrowExpression 解析 p->field（指针成员访问）
func (p *Parser) parseArrowExpression(left ast.Expression) ast.Expression {
	exp := &ast.InfixExpression{
		Token:    p.curToken,
		Left:     left,
		Operator: "->",
	}
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	exp.Right = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
	return exp
}

func (p *Parser) parseStreamExpression(left ast.Expression) ast.Expression {
	exp := &ast.InfixExpression{
		Token:    p.curToken,
		Left:     left,
		Operator: p.curToken.Literal,
	}
	prec := p.curPrecedence()
	p.nextToken()
	exp.Right = p.parseExpression(prec)
	return exp
}

func (p *Parser) parseAssignExpression(left ast.Expression) ast.Expression {
	exp := &ast.AssignExpression{Token: p.curToken, Left: left}
	p.nextToken()
	exp.Value = p.parseExpression(LOWEST)
	return exp
}

func (p *Parser) parseCallExpression(function ast.Expression) ast.Expression {
	exp := &ast.CallExpression{Token: p.curToken, Function: function}
	exp.Arguments = p.parseExpressionList(token.RPAREN)

	// 可选 else：start(...) else { ... }
	// 只在 start(...) 这种调用后支持，且必须紧跟 else
	if id, ok := function.(*ast.Identifier); ok && id.Value == "start" {
		if p.peekTokenIs(token.ELSE) {
			p.nextToken() // curToken: ) → else
			if p.expectPeek(token.LBRACE) {
				exp.Alternative = p.parseBlockStatement()
			}
		}
	}
	return exp
}

func (p *Parser) parseExpressionList(end token.TokenType) []ast.Expression {
	list := []ast.Expression{}
	if p.peekTokenIs(end) {
		p.nextToken()
		return list
	}
	p.nextToken()
	list = append(list, p.parseListElement())
	for p.peekTokenIs(token.COMMA) {
		p.nextToken()
		p.nextToken()
		list = append(list, p.parseListElement())
	}
	if !p.expectPeek(end) {
		return nil
	}
	return list
}

// parseListElement 解析列表里的一项，允许调用表达式后跟 else：
//
//	start(a() else { ... }, b() else { ... })
//
// 这里把 else 挂到该调用表达式的 Alternative 上，
// 和 start(...) 整体的 else 区分开（后者在 RPAREN 之后）。
func (p *Parser) parseListElement() ast.Expression {
	expr := p.parseExpression(LOWEST)
	if expr == nil {
		return nil
	}
	// 参数内的 else：紧跟在调用表达式之后
	if call, ok := expr.(*ast.CallExpression); ok && p.peekTokenIs(token.ELSE) {
		p.nextToken() // curToken: ) → else
		if p.expectPeek(token.LBRACE) {
			call.Alternative = p.parseBlockStatement()
		}
	}
	return expr
}

// parseIndexExpression 处理 arr[index] 与切片 arr[lower:upper]
//
// 切片支持四种写法：
//
//	a[1:3]  从 1 到 3（不含 3）
//	a[1:]   从 1 到末尾
//	a[:3]   从开头到 3（不含 3）
//	a[:]    整个复制一份
//
// 下标与上界都允许省略一端，省略的那端按"到末尾"或"从开头"处理。
func (p *Parser) parseIndexExpression(left ast.Expression) ast.Expression {
	exp := &ast.IndexExpression{Token: p.curToken, Left: left}
	p.nextToken()

	// 形如 a[:n] 或 a[:] —— 下标省略
	if p.curTokenIs(token.COLON) {
		exp.IsSlice = true
		p.nextToken() // 消费 ':'，curToken 落在上界或 ']'
		// 上界省略（a[:]）：curToken 已经是 ']'，直接收尾
		if p.curTokenIs(token.RBRACKET) {
			return exp
		}
		exp.Upper = p.parseExpression(LOWEST)
		if exp.Upper == nil {
			return nil
		}
		if !p.expectPeek(token.RBRACKET) {
			return nil
		}
		return exp
	}

	exp.Index = p.parseExpression(LOWEST)
	if exp.Index == nil {
		return nil
	}

	// 形如 a[n:m] 或 a[n:] —— 上界存在则是切片
	if p.peekTokenIs(token.COLON) {
		exp.IsSlice = true
		p.nextToken() // 消费 ':'，curToken 落在 ']'
		p.nextToken() // curToken 落在上界或 ']'
		// 上界省略（a[n:]）：curToken 已经是 ']'，直接收尾
		if p.curTokenIs(token.RBRACKET) {
			return exp
		}
		exp.Upper = p.parseExpression(LOWEST)
		if exp.Upper == nil {
			return nil
		}
		if !p.expectPeek(token.RBRACKET) {
			return nil
		}
		return exp
	}

	if !p.expectPeek(token.RBRACKET) {
		return nil
	}
	return exp
}

// parseDotExpression 处理 obj.prop 与 obj.method(args) 的链式访问
func (p *Parser) parseDotExpression(left ast.Expression) ast.Expression {
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	name := p.curToken.Literal

	// 方法调用 obj.method(...)
	if p.peekTokenIs(token.LPAREN) {
		p.nextToken()
		return &ast.MethodCallExpression{
			Token:     p.curToken,
			Object:    left,
			Method:    name,
			Arguments: p.parseExpressionList(token.RPAREN),
		}
	}
	// 属性访问 obj.prop
	return &ast.PropertyExpression{
		Token:    p.curToken,
		Object:   left,
		Property: name,
	}
}

// parsePipeExpression 处理管道操作符 |>
// a |> f(b)  等价于  f(a, b)
// a |> f     等价于  f(a)
func (p *Parser) parsePipeExpression(left ast.Expression) ast.Expression {
	pipeToken := p.curToken // 当前是 |>

	// 推进到右侧表达式
	p.nextToken()

	// 右侧通常是函数调用 f(b) 或函数标识符 f
	// 用 PIPE 优先级之上的优先级解析，确保 f(b) 的调用结构完整
	right := p.parseExpression(SUM)

	if right == nil {
		return nil
	}

	switch r := right.(type) {
	case *ast.CallExpression:
		// 把 left 插入到参数列表第 0 位
		newArgs := make([]ast.Expression, 0, len(r.Arguments)+1)
		newArgs = append(newArgs, left)
		newArgs = append(newArgs, r.Arguments...)
		r.Arguments = newArgs
		return r

	case *ast.Identifier:
		// 普通标识符：构造 f(left)
		return &ast.CallExpression{
			Token:     pipeToken,
			Function:  r,
			Arguments: []ast.Expression{left},
		}

	case *ast.MethodCallExpression:
		// 右侧是方法调用 obj.m(x)，也把 left 插到参数首位
		newArgs := make([]ast.Expression, 0, len(r.Arguments)+1)
		newArgs = append(newArgs, left)
		newArgs = append(newArgs, r.Arguments...)
		r.Arguments = newArgs
		return r

	default:
		// 其他情况（如匿名函数、括号表达式等），按 f(left) 处理
		return &ast.CallExpression{
			Token:     pipeToken,
			Function:  right,
			Arguments: []ast.Expression{left},
		}
	}
}

// ---- 语句解析 ----

func (p *Parser) parseImportStatement() *ast.ImportStatement {
	stmt := &ast.ImportStatement{Token: p.curToken}

	p.nextToken()
	if p.curTokenIs(token.LBRACE) {
		p.nextToken()
		for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
			if p.curTokenIs(token.IDENT) {
				stmt.Names = append(stmt.Names, &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal})
			}
			if p.peekTokenIs(token.COMMA) {
				p.nextToken()
			}
			p.nextToken()
		}
		if !p.expectPeek(token.FROM) {
			return nil
		}
		p.nextToken()
		if !p.curTokenIs(token.STRING) {
			return nil
		}
		stmt.Module = &ast.StringLiteral{Token: p.curToken, Value: p.curToken.Literal}
	} else if p.curTokenIs(token.STRING) {
		stmt.Module = &ast.StringLiteral{Token: p.curToken, Value: p.curToken.Literal}
		if p.peekTokenIs(token.AS) {
			p.nextToken()
			p.nextToken()
			if p.curTokenIs(token.IDENT) {
				stmt.Alias = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
			}
		}
	} else {
		p.errors = append(p.errors, fmt.Sprintf("line %d: invalid import syntax", p.curToken.Line))
		return nil
	}
	p.consumeSemicolon()
	return stmt
}

func (p *Parser) parseExportStatement() *ast.ExportStatement {
	stmt := &ast.ExportStatement{Token: p.curToken}

	p.nextToken()
	if p.curTokenIs(token.LBRACE) {
		p.nextToken()
		for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
			if p.curTokenIs(token.IDENT) {
				stmt.Names = append(stmt.Names, &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal})
			}
			if p.peekTokenIs(token.COMMA) {
				p.nextToken()
			}
			p.nextToken()
		}
	} else {
		// 简化：export 后跟一个语句/表达式
		stmt.Value = p.parseExpression(LOWEST)
	}
	p.consumeSemicolon()
	return stmt
}

func (p *Parser) parseTryStatement() *ast.TryStatement {
	stmt := &ast.TryStatement{Token: p.curToken}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	stmt.Body = p.parseBlockStatement()

	if p.peekTokenIs(token.CATCH) {
		p.nextToken()
		if !p.expectPeek(token.LPAREN) {
			return nil
		}
		p.nextToken()
		if p.curTokenIs(token.IDENT) {
			stmt.CatchVar = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
		}
		if !p.expectPeek(token.RPAREN) {
			return nil
		}
		if !p.expectPeek(token.LBRACE) {
			return nil
		}
		stmt.CatchBody = p.parseBlockStatement()
	}

	if p.peekTokenIs(token.FINALLY) {
		p.nextToken()
		if !p.expectPeek(token.LBRACE) {
			return nil
		}
		stmt.FinallyBody = p.parseBlockStatement()
	}
	return stmt
}

func (p *Parser) parseThrowStatement() *ast.ThrowStatement {
	stmt := &ast.ThrowStatement{Token: p.curToken}
	p.nextToken()
	stmt.Value = p.parseExpression(LOWEST)

	p.consumeSemicolon()
	return stmt
}

// ---- 注册解析函数 ----

func (p *Parser) registerPrefixFns() {
	p.userTypes = make(map[string]bool)

	p.prefixParseFns = map[token.TokenType]prefixParseFn{
		token.IDENT:           p.parseIdentifier,
		token.INT:             p.parseIntegerLiteral,
		token.FLOAT:           p.parseFloatLiteral,
		token.STRING:          p.parseStringLiteral,
		token.TEMPLATE_STRING: p.parseTemplateString,
		token.TRUE:            p.parseBooleanLiteral,
		token.FALSE:           p.parseBooleanLiteral,
		token.NIL:             p.parseNilLiteral,
		token.NOT:             p.parsePrefixExpression,
		token.NOT_KW:          p.parsePrefixExpression,
		token.MINUS:           p.parsePrefixExpression,
		token.AMPERSAND:       p.parsePointerExpression,
		token.ASTERISK:        p.parseDerefExpression,
		token.LPAREN:          p.parseGroupedExpression,
		token.IF:              p.parseIfExpression,
		token.ELIF:            p.parseIfExpression,
		token.WHILE:           p.parseWhileExpression,
		token.FOR:             p.parseForExpression,
		token.FN:              p.parseFunctionLiteral,
		token.LBRACKET:        p.parseArrayLiteral,
		token.LBRACE:          p.parseBraceLiteral,
		token.CLASS:           p.parseClassLiteral,
		token.INTERFACE:       p.parseInterfaceLiteral,
		token.STRUCT:          p.parseStructLiteral,
		token.NEW:             p.parseNewExpression,
		token.THIS:            p.parseThisExpression,
		token.SUPER:           p.parseSuperExpression,
		token.MATCH:           p.parseMatchExpression,
		token.INCREMENT:       p.parseIncDecPrefixExpression,
		token.DECREMENT:       p.parseIncDecPrefixExpression,
	}
}

func (p *Parser) registerInfixFns() {
	p.infixParseFns = map[token.TokenType]infixParseFn{
		token.PLUS:         p.parseInfixExpression,
		token.MINUS:        p.parseInfixExpression,
		token.ASTERISK:     p.parseInfixExpression,
		token.PTR_ARROW:    p.parseArrowExpression,
		token.ARROW:        p.parseSingleParamArrow,
		token.SLASH:        p.parseInfixExpression,
		token.MOD:          p.parseInfixExpression,
		token.POW:          p.parseInfixExpression,
		token.EQ:           p.parseInfixExpression,
		token.NOT_EQ:       p.parseInfixExpression,
		token.LT:           p.parseInfixExpression,
		token.GT:           p.parseInfixExpression,
		token.LTE:          p.parseInfixExpression,
		token.GTE:          p.parseInfixExpression,
		token.AND:          p.parseInfixExpression,
		token.OR:           p.parseInfixExpression,
		token.AND_KW:       p.parseInfixExpression,
		token.OR_KW:        p.parseInfixExpression,
		token.ASSIGN:       p.parseAssignExpression,
		token.PLUS_ASSIGN:  p.parseAssignExpression,
		token.MINUS_ASSIGN: p.parseAssignExpression,
		token.MUL_ASSIGN:   p.parseAssignExpression,
		token.DIV_ASSIGN:   p.parseAssignExpression,
		token.MOD_ASSIGN:   p.parseAssignExpression,
		token.SHL:          p.parseStreamExpression,
		token.SHR:          p.parseStreamExpression,
		token.LPAREN:       p.parseCallExpression,
		token.LBRACKET:     p.parseIndexExpression,
		token.DOT:          p.parseDotExpression,
		token.PIPE:         p.parsePipeExpression,
		token.INCREMENT:    p.parsePostfixExpression,
		token.DECREMENT:    p.parsePostfixExpression,
	}
}
