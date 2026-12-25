//go:build !js

package main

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
	"io"
	"os"
	"reflect"
	"strings"

	"chronospp/ast"
	"chronospp/lexer"
	"chronospp/parser"
)

// explainer 把 AST 翻译成人话
type explainer struct {
	w         io.Writer
	indent    int
	src       []string
	warnings  []explainWarning
	functions map[string]*ast.FunctionLiteral
}

// explainWarning 代码里发现的问题
type explainWarning struct {
	Line int
	Msg  string
	Tip  string
}

// cmdExplain 用中文解释脚本在做什么
func cmdExplain(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "用法: chpp explain <file.chpp>")
		return 2
	}

	path := args[0]
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(stderr, "读取失败: %v\n", err)
		return 1
	}

	l := lexer.New(string(src))
	p := parser.New(l)
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		for _, e := range p.Errors() {
			fmt.Fprintf(stderr, "解析错误: %s\n", e)
		}
		return 1
	}

	e := &explainer{
		w:         stdout,
		src:       strings.Split(string(src), "\n"),
		functions: make(map[string]*ast.FunctionLiteral),
	}

	// 先收集所有函数定义
	collectFunctions(program, e.functions)

	fmt.Fprintf(stdout, "「%s」这个脚本做了这些事：\n\n", path)
	e.explainProgram(program)

	// 输出警告
	if len(e.warnings) > 0 {
		fmt.Fprintf(stdout, "\n─────────────────────────────────────────\n发现 %d 个值得注意的地方：\n\n", len(e.warnings))
		for _, w := range e.warnings {
			fmt.Fprintf(stdout, "⚠ 第 %d 行：%s\n", w.Line, w.Msg)
			if w.Tip != "" {
				fmt.Fprintf(stdout, "   建议：%s\n", w.Tip)
			}
		}
	} else {
		fmt.Fprintf(stdout, "\n─────────────────────────────────────────\n没发现明显问题。\n")
	}

	return 0
}

// collectFunctions 递归收集函数定义
func collectFunctions(node ast.Node, out map[string]*ast.FunctionLiteral) {
	inspectNode(node, func(n ast.Node) bool {
		if fl, ok := n.(*ast.FunctionLiteral); ok && fl.Name != "" {
			out[fl.Name] = fl
		}
		return true
	})
}

// explainProgram 逐条解释顶层语句
func (e *explainer) explainProgram(prog *ast.Program) {
	step := 1
	for _, stmt := range prog.Statements {
		if e.explainStatement(stmt, step) {
			step++
		}
	}
}

// explainStatement 解释一条语句，返回是否有内容
func (e *explainer) explainStatement(stmt ast.Statement, step int) bool {
	prefix := fmt.Sprintf("%d. ", step)

	switch s := stmt.(type) {
	case *ast.ImportStatement:
		fmt.Fprintf(e.w, "%s引入模块 %s", prefix, s.Module.Value)
		if s.Alias != nil {
			fmt.Fprintf(e.w, "（别名 %s）", s.Alias.Value)
		}
		fmt.Fprintln(e.w)
		return true

	case *ast.ExportStatement:
		fmt.Fprintf(e.w, "%s导出内容供其它脚本使用\n", prefix)
		return true

	case *ast.LetStatement:
		e.explainLet(s, prefix)
		return true

	case *ast.ConstStatement:
		fmt.Fprintf(e.w, "%s定义常量 %s", prefix, s.Name.Value)
		if v := literalDesc(s.Value); v != "" {
			fmt.Fprintf(e.w, " = %s", v)
		}
		fmt.Fprintln(e.w)
		return true

	case *ast.ExpressionStatement:
		return e.explainExpressionStmt(s, prefix)

	case *ast.ReturnStatement:
		fmt.Fprintf(e.w, "%s返回", prefix)
		if s.ReturnValue != nil {
			fmt.Fprintf(e.w, " %s", exprDesc(s.ReturnValue))
		}
		fmt.Fprintln(e.w)
		return true

	case *ast.TransactionStatement:
		fmt.Fprintf(e.w, "%s开始一个事务块（出错时自动回滚所有变量）\n", prefix)
		e.explainBlock(s.Body, 1)
		return true

	case *ast.TryStatement:
		fmt.Fprintf(e.w, "%s尝试执行以下操作，出错时捕获异常", prefix)
		if s.CatchVar != nil {
			fmt.Fprintf(e.w, "（异常变量 %s）", s.CatchVar.Value)
		}
		fmt.Fprintln(e.w)
		e.indent++
		e.explainBlock(s.Body, 0)
		e.indent--
		if s.FinallyBody != nil {
			fmt.Fprintf(e.w, "%s   无论如何都会执行 finally 块\n", prefix)
		}
		return true

	case *ast.BlockStatement:
		e.explainBlock(s, 0)
		return false

	default:
		// 其它未知语句：跳过
		return false
	}
}

// explainLet 解释变量声明
func (e *explainer) explainLet(s *ast.LetStatement, prefix string) {
	kind := "变量"
	if s.IsTraveller {
		kind = "可回滚变量"
	}
	typeStr := ""
	if s.VarType != "" {
		typeStr = "（" + s.VarType + " 类型）"
	}

	// 函数定义
	if fl, ok := s.Value.(*ast.FunctionLiteral); ok {
		e.explainFunctionDef(s.Name.Value, fl, prefix)
		return
	}

	// 类定义
	if cl, ok := s.Value.(*ast.ClassLiteral); ok {
		e.explainClassDef(cl, prefix)
		return
	}

	// 普通变量
	fmt.Fprintf(e.w, "%s定义%s %s%s", prefix, kind, s.Name.Value, typeStr)
	if v := literalDesc(s.Value); v != "" {
		fmt.Fprintf(e.w, "，初始值 %s", v)
	} else if s.Value != nil {
		fmt.Fprintf(e.w, "，值为 %s", exprDesc(s.Value))
	}
	fmt.Fprintln(e.w)
}

// explainFunctionDef 解释函数定义
func (e *explainer) explainFunctionDef(name string, fl *ast.FunctionLiteral, prefix string) {
	params := paramsDesc(fl)
	ret := ""
	if fl.ReturnType != "" {
		ret = "，返回 " + fl.ReturnType
	}
	fmt.Fprintf(e.w, "%s定义函数 %s%s%s\n", prefix, name, params, ret)

	e.indent++
	// 检测递归
	if callsSelf(fl.Body, name) {
		fmt.Fprintf(e.w, "%s· 这个函数会调用自己（递归）\n", e.indentStr())
		// 检查是否有退出条件
		if !hasBaseCase(fl.Body) {
			e.warnings = append(e.warnings, explainWarning{
				Line: fl.Body.Token.Line,
				Msg:  fmt.Sprintf("函数 %s 是递归的但没看出明确的退出条件", name),
				Tip:  "加一个 if 判断直接返回，否则会无限递归",
			})
		}
	}
	// 解释函数体
	e.explainBlockSummary(fl.Body)
	e.indent--
}

// explainClassDef 解释类定义
func (e *explainer) explainClassDef(cl *ast.ClassLiteral, prefix string) {
	kind := "类"
	if cl.IsStruct {
		kind = "结构体"
	}
	fmt.Fprintf(e.w, "%s定义%s %s\n", prefix, kind, cl.Name.Value)
	e.indent++
	if cl.SuperClass != nil {
		fmt.Fprintf(e.w, "%s· 继承自 %s\n", e.indentStr(), exprDesc(cl.SuperClass))
	}
	if len(cl.Properties) > 0 {
		var names []string
		for name := range cl.Properties {
			names = append(names, name)
		}
		fmt.Fprintf(e.w, "%s· 有 %d 个属性：%s\n", e.indentStr(), len(names), strings.Join(names, "、"))
	}
	if len(cl.Methods) > 0 {
		var names []string
		for name := range cl.Methods {
			names = append(names, name)
		}
		fmt.Fprintf(e.w, "%s· 有 %d 个方法：%s\n", e.indentStr(), len(names), strings.Join(names, "、"))
	}
	e.indent--
}

// explainExpressionStmt 解释表达式语句
func (e *explainer) explainExpressionStmt(s *ast.ExpressionStatement, prefix string) bool {
	switch expr := s.Expression.(type) {
	case *ast.FunctionLiteral:
		name := expr.Name
		if name == "" {
			name = "匿名函数"
		}
		e.explainFunctionDef(name, expr, prefix)
		return true

	case *ast.ClassLiteral:
		e.explainClassDef(expr, prefix)
		return true

	case *ast.CallExpression:
		fnName := exprDesc(expr.Function)
		fmt.Fprintf(e.w, "%s调用 %s", prefix, fnName)
		if len(expr.Arguments) > 0 {
			var args []string
			for _, a := range expr.Arguments {
				args = append(args, exprDesc(a))
			}
			fmt.Fprintf(e.w, "，参数是 %s", strings.Join(args, "、"))
		}
		fmt.Fprintln(e.w)
		return true

	case *ast.ForExpression:
		e.explainFor(expr, prefix)
		return true

	case *ast.WhileExpression:
		fmt.Fprintf(e.w, "%s只要 %s 成立，就一直重复做下面的事\n", prefix, exprDesc(expr.Condition))
		e.indent++
		e.explainBlockSummary(expr.Body)
		e.indent--
		return true

	case *ast.IfExpression:
		fmt.Fprintf(e.w, "%s如果 %s，就做以下处理\n", prefix, exprDesc(expr.Condition))
		e.indent++
		e.explainBlockSummary(expr.Consequence)
		e.indent--
		if expr.Alternative != nil {
			fmt.Fprintf(e.w, "%s否则做另一套处理\n", prefix)
		}
		return true

	case *ast.AssignExpression:
		fmt.Fprintf(e.w, "%s把 %s 的值改成 %s\n", prefix, exprDesc(expr.Left), exprDesc(expr.Value))
		return true

	default:
		return false
	}
}

// explainFor 解释循环
func (e *explainer) explainFor(fe *ast.ForExpression, prefix string) {
	iter := exprDesc(fe.Iterable)
	fmt.Fprintf(e.w, "%s循环：让 %s 依次取 %s 里的每个值\n", prefix, fe.Variable.Value, iter)

	// 检测 range
	if call, ok := fe.Iterable.(*ast.CallExpression); ok {
		if fn, ok := call.Function.(*ast.Identifier); ok && fn.Value == "range" {
			if len(call.Arguments) == 1 {
				fmt.Fprintf(e.w, "%s  （总共循环 %s 次）\n", e.indentStr(), exprDesc(call.Arguments[0]))
			}
		}
	}

	e.indent++
	e.explainBlockSummary(fe.Body)
	e.indent--
}

// explainBlock 逐条解释块内语句
func (e *explainer) explainBlock(block *ast.BlockStatement, level int) {
	baseIndent := e.indent + level
	for _, stmt := range block.Statements {
		e.indent = baseIndent
		e.explainStatement(stmt, 0)
	}
}

// explainBlockSummary 用摘要方式解释一个块（函数体等）
func (e *explainer) explainBlockSummary(block *ast.BlockStatement) {
	if block == nil {
		return
	}
	// 统计块内都做了什么
	var lets, calls, ifs, loops, returns, assigns int
	var callNames []string
	inspectNode(block, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.LetStatement:
			lets++
		case *ast.CallExpression:
			calls++
			nm := exprDesc(x.Function)
			dup := false
			for _, existing := range callNames {
				if existing == nm {
					dup = true
					break
				}
			}
			if !dup && len(callNames) < 3 {
				callNames = append(callNames, nm)
			}
		case *ast.IfExpression:
			ifs++
		case *ast.ForExpression:
			loops++
		case *ast.WhileExpression:
			loops++
		case *ast.ReturnStatement:
			returns++
		case *ast.AssignExpression:
			assigns++
		}
		return true
	})

	var parts []string
	if lets > 0 {
		parts = append(parts, fmt.Sprintf("定义 %d 个变量", lets))
	}
	if assigns > 0 {
		parts = append(parts, fmt.Sprintf("修改 %d 次值", assigns))
	}
	if calls > 0 {
		if len(callNames) > 0 {
			parts = append(parts, fmt.Sprintf("调用 %d 次函数（如 %s）", calls, strings.Join(callNames, "、")))
		} else {
			parts = append(parts, fmt.Sprintf("调用 %d 次函数", calls))
		}
	}
	if ifs > 0 {
		parts = append(parts, fmt.Sprintf("判断 %d 次", ifs))
	}
	if loops > 0 {
		parts = append(parts, fmt.Sprintf("循环 %d 处", loops))
	}
	if returns > 0 {
		parts = append(parts, "有返回值")
	}

	if len(parts) == 0 {
		fmt.Fprintf(e.w, "%s· 空\n", e.indentStr())
		return
	}
	fmt.Fprintf(e.w, "%s· %s\n", e.indentStr(), strings.Join(parts, "，"))
}

// indentStr 缩进字符串
func (e *explainer) indentStr() string {
	return strings.Repeat("   ", e.indent)
}

// ── 辅助函数 ─────────────────────────────────────

// paramsDesc 参数描述
func paramsDesc(fl *ast.FunctionLiteral) string {
	if len(fl.Parameters) == 0 {
		return "（无参数）"
	}
	var ps []string
	for _, p := range fl.Parameters {
		if p.TypeHint != "" {
			ps = append(ps, p.TypeHint+" "+p.Value)
		} else {
			ps = append(ps, p.Value)
		}
	}
	return "（" + strings.Join(ps, "、") + "）"
}

// literalDesc 字面量描述
func literalDesc(expr ast.Expression) string {
	switch v := expr.(type) {
	case *ast.IntegerLiteral:
		return fmt.Sprintf("%d", v.Value)
	case *ast.FloatLiteral:
		return fmt.Sprintf("%g", v.Value)
	case *ast.StringLiteral:
		s := v.Value
		if len(s) > 30 {
			s = s[:27] + "..."
		}
		return fmt.Sprintf("%q", s)
	case *ast.BooleanLiteral:
		if v.Value {
			return "真"
		}
		return "假"
	case *ast.NilLiteral:
		return "空"
	case *ast.ArrayLiteral:
		return fmt.Sprintf("含 %d 个元素的列表", len(v.Elements))
	case *ast.HashLiteral:
		return fmt.Sprintf("含 %d 个键的字典", len(v.Pairs))
	}
	return ""
}

// exprDesc 表达式简短描述
func exprDesc(expr ast.Expression) string {
	if expr == nil {
		return "?"
	}
	if d := literalDesc(expr); d != "" {
		return d
	}
	switch v := expr.(type) {
	case *ast.Identifier:
		return v.Value
	case *ast.PrefixExpression:
		return v.Operator + exprDesc(v.Right)
	case *ast.PostfixExpression:
		return exprDesc(v.Operand) + v.Operator
	case *ast.InfixExpression:
		return exprDesc(v.Left) + " " + v.Operator + " " + exprDesc(v.Right)
	case *ast.CallExpression:
		return exprDesc(v.Function) + "(...)"
	case *ast.IndexExpression:
		return exprDesc(v.Left) + "[" + exprDesc(v.Index) + "]"
	case *ast.PropertyExpression:
		return exprDesc(v.Object) + "." + v.Property
	case *ast.MethodCallExpression:
		return exprDesc(v.Object) + "." + v.Method + "(...)"
	case *ast.NewExpression:
		return "新建 " + exprDesc(v.Class)
	}
	return "..."
}

// callsSelf 检测函数体里是否调用了自己
func callsSelf(body *ast.BlockStatement, name string) bool {
	found := false
	inspectNode(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpression)
		if !ok {
			return true
		}
		if id, ok := call.Function.(*ast.Identifier); ok && id.Value == name {
			found = true
			return false
		}
		return true
	})
	return found
}

// hasBaseCase 检测是否有 if ... { return ... } 形式的退出条件
func hasBaseCase(body *ast.BlockStatement) bool {
	found := false
	inspectNode(body, func(n ast.Node) bool {
		ifExpr, ok := n.(*ast.IfExpression)
		if !ok {
			return true
		}
		// 检查 consequence 里有没有 return
		hasReturn := false
		inspectNode(ifExpr.Consequence, func(m ast.Node) bool {
			if _, ok := m.(*ast.ReturnStatement); ok {
				hasReturn = true
				return false
			}
			return true
		})
		if hasReturn {
			found = true
			return false
		}
		return true
	})
	return found
}

// inspectNode 遍历 AST（ast 包没有导出的 Inspect，这里自己实现）
func inspectNode(node ast.Node, fn func(ast.Node) bool) {
	if node == nil || reflect.ValueOf(node).IsNil() {
		return
	}
	if !fn(node) {
		return
	}
	switch n := node.(type) {
	case *ast.Program:
		for _, s := range n.Statements {
			inspectNode(s, fn)
		}
	case *ast.BlockStatement:
		for _, s := range n.Statements {
			inspectNode(s, fn)
		}
	case *ast.ExpressionStatement:
		inspectNode(n.Expression, fn)
	case *ast.LetStatement:
		inspectNode(n.Value, fn)
	case *ast.ConstStatement:
		inspectNode(n.Value, fn)
	case *ast.ReturnStatement:
		inspectNode(n.ReturnValue, fn)
	case *ast.ImportStatement:
		// 无子节点
	case *ast.ExportStatement:
		// 无子节点
	case *ast.TransactionStatement:
		inspectNode(n.Body, fn)
	case *ast.TryStatement:
		inspectNode(n.Body, fn)
		if n.CatchBody != nil {
			inspectNode(n.CatchBody, fn)
		}
		if n.FinallyBody != nil {
			inspectNode(n.FinallyBody, fn)
		}
	case *ast.FunctionLiteral:
		inspectNode(n.Body, fn)
		if n.Alternative != nil {
			inspectNode(n.Alternative, fn)
		}
	case *ast.IfExpression:
		inspectNode(n.Condition, fn)
		inspectNode(n.Consequence, fn)
		if n.Alternative != nil {
			inspectNode(n.Alternative, fn)
		}
	case *ast.WhileExpression:
		inspectNode(n.Condition, fn)
		inspectNode(n.Body, fn)
	case *ast.ForExpression:
		inspectNode(n.Iterable, fn)
		inspectNode(n.Body, fn)
		if n.Alternative != nil {
			inspectNode(n.Alternative, fn)
		}
	case *ast.MatchExpression:
		inspectNode(n.Value, fn)
	case *ast.CallExpression:
		inspectNode(n.Function, fn)
		for _, a := range n.Arguments {
			inspectNode(a, fn)
		}
		if n.Alternative != nil {
			inspectNode(n.Alternative, fn)
		}
	case *ast.MethodCallExpression:
		inspectNode(n.Object, fn)
		for _, a := range n.Arguments {
			inspectNode(a, fn)
		}
	case *ast.InfixExpression:
		inspectNode(n.Left, fn)
		inspectNode(n.Right, fn)
	case *ast.PrefixExpression:
		inspectNode(n.Right, fn)
	case *ast.PostfixExpression:
		inspectNode(n.Operand, fn)
	case *ast.IndexExpression:
		inspectNode(n.Left, fn)
		inspectNode(n.Index, fn)
	case *ast.PropertyExpression:
		inspectNode(n.Object, fn)
	case *ast.ArrayLiteral:
		for _, el := range n.Elements {
			inspectNode(el, fn)
		}
	case *ast.HashLiteral:
		for k, v := range n.Pairs {
			inspectNode(k, fn)
			inspectNode(v, fn)
		}
	case *ast.AssignExpression:
		inspectNode(n.Left, fn)
		inspectNode(n.Value, fn)
	case *ast.ClassLiteral:
		for _, m := range n.Methods {
			inspectNode(m, fn)
		}
		for _, p := range n.Properties {
			inspectNode(p, fn)
		}
	case *ast.NewExpression:
		inspectNode(n.Class, fn)
		for _, a := range n.Arguments {
			inspectNode(a, fn)
		}
	case *ast.ThrowStatement:
		inspectNode(n.Value, fn)
	}
}
