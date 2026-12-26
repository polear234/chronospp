package ir

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"chronospp/ast"
	"chronospp/lexer"
	"chronospp/parser"
	"chronospp/token"
)

// Lower converts the parser AST into the typed IR subset supported by the
// experimental C backend. Constructs outside the initial subset are rejected
// with a line-numbered error instead of being silently miscompiled.
func Lower(p *ast.Program) (*Program, error) {
	return LowerWithBase(p, "")
}

// LowerWithBase is Lower with the directory of the main source file. It is
// used to detect local module files that the C backend does not support yet,
// so an `import "math"` is never silently bound to the built-in module when a
// local math.chpp shadows it in the interpreter.
func LowerWithBase(p *ast.Program, baseDir string) (*Program, error) {
	if p == nil {
		return nil, &LowerError{Msg: "chpp cbe does not support an empty program"}
	}
	l := &lowerer{
		prog:         &Program{},
		funcs:        map[string]*Function{},
		fnAST:        map[*Function]*ast.BlockStatement{},
		fnAltAST:     map[*Function]*ast.BlockStatement{},
		definedFuncs: map[string]bool{},
		fnVars:       map[string]*Var{},
		typedGates:   map[*Function]*Var{},
		funcDecls:    map[*ast.FunctionLiteral]*Function{},
		topOverloads: map[string]bool{},
		baseDir:      baseDir,
		moduleCache:  map[string]*FunctionLit{},
		importChain:  map[string]bool{},
	}
	l.global = newScope(nil)

	// Collect top-level functions first so calls resolve and C can forward-declare them.
	for _, st := range p.Statements {
		fl := topLevelFuncDecl(st)
		if fl == nil {
			continue
		}
		if err := l.collectFunc(fl); err != nil {
			return nil, err
		}
	}

	// Top-level statements run in order. Every untyped top-level function name
	// is a live global binding (undefined until its declaration runs), matching
	// the interpreter's env.Define semantics: reading/calling it before the
	// declaration gives the same catchable runtime error, and a closure created
	// earlier sees it once the declaration has executed.
	l.scope = l.global
	l.inTop = true
	// 带参数类型标注的顶层函数在解释器里另有 overloads 表：声明同时建立普通绑定
	// （仅首次、未存在时）并注册重载，赋值只改普通绑定，顶层调用走重载表后回退普通绑定。
	gates := map[string]*Var{}
	for _, fn := range l.fnOrder {
		if _, ok := l.fnVars[fn.Name]; !ok {
			l.fnVars[fn.Name] = l.newImplicitVar(fn.Name)
		}
		if topFuncHasTypedParams(fn) {
			gate := gates[fn.Name]
			if gate == nil {
				gate = l.newVar("$fn_gate_"+fn.Name, false, true, "", TypeBool)
				gate.Implicit = true
				gates[fn.Name] = gate
			}
			l.typedGates[fn] = gate
		}
	}
	for name := range scanOverloadNames(p.Statements) {
		l.topOverloads[name] = true
	}
	l.overloads = l.topOverloads
	l.predeclareImplicits(p.Statements)
	for _, st := range p.Statements {
		if fl := topLevelFuncDecl(st); fl != nil {
			l.definedFuncs[fl.Name] = true
			if fn := l.funcDecls[fl]; fn != nil {
				line := lineOfExpr(fl)
				if gate := l.typedGates[fn]; gate != nil {
					// 解释器 evalFunctionLiteral：先 DefineOverload（门控点亮），
					// 再在普通绑定不存在时 Define 函数值（不覆盖已有赋值/let）。
					l.prog.Stmts = append(l.prog.Stmts, &ExprStmt{
						X: &Assign{
							Var: gate, Value: &BoolLit{Value: true, LineNo: line},
							LineNo: line, Typ: TypeBool, Define: true,
						},
						LineNo: line,
					})
					if v := l.fnVars[fl.Name]; v != nil {
						l.prog.Stmts = append(l.prog.Stmts, &ExprStmt{
							X: &Assign{
								Var: v, Value: &FuncRef{Func: fn, LineNo: line},
								LineNo: line, Typ: TypeDyn, DefineIfUndefined: true,
								OverloadName: fl.Name, OverloadSig: overloadSigFromVars(fn.Params),
							},
							LineNo: line,
						})
					}
				} else if v := l.fnVars[fl.Name]; v != nil {
					l.prog.Stmts = append(l.prog.Stmts, &ExprStmt{
						X: &Assign{
							Var: v, Value: &FuncRef{Func: fn, LineNo: line},
							LineNo: line, Typ: TypeDyn, Define: true,
						},
						LineNo: line,
					})
				}
			}
			continue
		}
		stmt, err := l.lowerStmt(st)
		if err != nil {
			return nil, err
		}
		if stmt != nil {
			l.prog.Stmts = append(l.prog.Stmts, stmt)
		}
	}
	l.inTop = false

	// Function bodies are lowered after all top-level globals exist, so a
	// function can refer to any top-level variable (resolved at call time in the
	// interpreter; the first C backend milestone only supports already-declared
	// variables at lowering time).
	for _, fn := range l.fnOrder {
		l.curFn = fn
		l.loopDepth = 0
		oldEnv := l.envID
		oldOverloads := l.overloads
		l.envID = fn.EnvID
		l.scope = newScope(l.global)
		for _, pv := range fn.Params {
			l.scope.vars[pv.Name] = pv
		}
		body := l.fnAST[fn]
		if body == nil {
			l.envID = oldEnv
			l.overloads = oldOverloads
			continue
		}
		var ovStmts []ast.Statement
		ovStmts = append(ovStmts, body.Statements...)
		if alt := l.fnAltAST[fn]; alt != nil {
			ovStmts = append(ovStmts, alt.Statements...)
		}
		l.overloads = scanOverloadNames(ovStmts)
		if alt := l.fnAltAST[fn]; alt != nil {
			all := make([]ast.Statement, 0, len(body.Statements)+len(alt.Statements))
			all = append(all, body.Statements...)
			all = append(all, alt.Statements...)
			l.predeclareLocalFuncs(all)
		} else {
			l.predeclareLocalFuncs(body.Statements)
		}
		l.predeclareImplicits(body.Statements)
		if alt := l.fnAltAST[fn]; alt != nil {
			l.predeclareImplicits(alt.Statements)
		}
		for _, st := range body.Statements {
			stmt, err := l.lowerStmt(st)
			if err != nil {
				return nil, err
			}
			if stmt != nil {
				fn.Body = append(fn.Body, stmt)
			}
		}
		if alt := l.fnAltAST[fn]; alt != nil {
			for _, st := range alt.Statements {
				stmt, err := l.lowerStmt(st)
				if err != nil {
					return nil, err
				}
				if stmt != nil {
					fn.Alternative = append(fn.Alternative, stmt)
				}
			}
		}
		l.envID = oldEnv
		l.overloads = oldOverloads
	}
	l.curFn = nil
	l.scope = l.global
	return l.prog, nil
}

// topFuncHasTypedParams reports whether the interpreter would register this
// top-level function in the environment's overload table (any typed parameter).
func topFuncHasTypedParams(fn *Function) bool {
	if fn == nil {
		return false
	}
	for _, p := range fn.Params {
		if p != nil && p.TypeHint != "" {
			return true
		}
	}
	return false
}

// topLevelFuncDecl returns a named function declared directly at the top
// level, either as `fn name(...) {...}` or `export fn name(...) {...}`.
func topLevelFuncDecl(st ast.Statement) *ast.FunctionLiteral {
	switch s := st.(type) {
	case *ast.ExpressionStatement:
		if fl, ok := s.Expression.(*ast.FunctionLiteral); ok && fl.Name != "" {
			return fl
		}
	case *ast.ExportStatement:
		if fl, ok := s.Value.(*ast.FunctionLiteral); ok && fl.Name != "" {
			return fl
		}
	}
	return nil
}

func functionLiteralHasTypedParams(fl *ast.FunctionLiteral) bool {
	if fl == nil {
		return false
	}
	for _, p := range fl.Parameters {
		if p != nil && p.TypeHint != "" {
			return true
		}
	}
	return false
}

func overloadSigFromAST(params []*ast.Identifier) string {
	parts := make([]string, len(params))
	for i, p := range params {
		if p != nil && p.TypeHint != "" {
			parts[i] = p.TypeHint
		} else {
			parts[i] = "any"
		}
	}
	return strings.Join(parts, ",")
}

func overloadSigFromVars(params []*Var) string {
	parts := make([]string, len(params))
	for i, p := range params {
		if p != nil && p.TypeHint != "" {
			parts[i] = p.TypeHint
		} else {
			parts[i] = "any"
		}
	}
	return strings.Join(parts, ",")
}

// scanOverloadNames 收集当前运行时环境内会被 evalFunctionLiteral 注册到
// overloads 表的命名函数（任意参数带类型标注），用于调用点决定是否生成重载分派。
// 不进入嵌套函数体/类方法体/for 循环体/catch 块（它们各自是独立运行时环境）；
// if/while/try 体/finally/match 分支共享当前环境，递归扫描。
func scanOverloadNames(stmts []ast.Statement) map[string]bool {
	set := map[string]bool{}
	for _, st := range stmts {
		scanOverloadStmt(st, set)
	}
	return set
}

func scanOverloadBlock(block *ast.BlockStatement, set map[string]bool) {
	if block == nil {
		return
	}
	for _, st := range block.Statements {
		scanOverloadStmt(st, set)
	}
}

func scanOverloadStmt(st ast.Statement, set map[string]bool) {
	if st == nil {
		return
	}
	switch s := st.(type) {
	case *ast.ExpressionStatement:
		scanOverloadExpr(s.Expression, set)
	case *ast.LetStatement:
		scanOverloadExpr(s.Value, set)
	case *ast.ConstStatement:
		scanOverloadExpr(s.Value, set)
	case *ast.ReturnStatement:
		scanOverloadExpr(s.ReturnValue, set)
	case *ast.ThrowStatement:
		scanOverloadExpr(s.Value, set)
	case *ast.ExportStatement:
		scanOverloadExpr(s.Value, set)
	case *ast.TryStatement:
		scanOverloadBlock(s.Body, set)
		// catch 有独立环境，由 lowerTry 单独扫描。
		scanOverloadBlock(s.FinallyBody, set)
	case *ast.TransactionStatement:
		scanOverloadBlock(s.Body, set)
	}
}

func scanOverloadExpr(e ast.Expression, set map[string]bool) {
	if e == nil {
		return
	}
	switch x := e.(type) {
	case *ast.FunctionLiteral:
		if x.Name != "" && functionLiteralHasTypedParams(x) {
			set[x.Name] = true
		}
		// 函数体是独立环境，不扫描其内部重载名。
	case *ast.CallExpression:
		scanOverloadExpr(x.Function, set)
		for _, a := range x.Arguments {
			scanOverloadExpr(a, set)
		}
		scanOverloadBlock(x.Alternative, set)
	case *ast.InfixExpression:
		scanOverloadExpr(x.Left, set)
		scanOverloadExpr(x.Right, set)
	case *ast.PrefixExpression:
		scanOverloadExpr(x.Right, set)
	case *ast.PostfixExpression:
		scanOverloadExpr(x.Operand, set)
	case *ast.IndexExpression:
		scanOverloadExpr(x.Left, set)
		scanOverloadExpr(x.Index, set)
		scanOverloadExpr(x.Upper, set)
	case *ast.PropertyExpression:
		scanOverloadExpr(x.Object, set)
	case *ast.MethodCallExpression:
		scanOverloadExpr(x.Object, set)
		for _, a := range x.Arguments {
			scanOverloadExpr(a, set)
		}
	case *ast.ArrayLiteral:
		for _, el := range x.Elements {
			scanOverloadExpr(el, set)
		}
	case *ast.HashLiteral:
		for k, v := range x.Pairs {
			scanOverloadExpr(k, set)
			scanOverloadExpr(v, set)
		}
	case *ast.AssignExpression:
		scanOverloadExpr(x.Left, set)
		scanOverloadExpr(x.Value, set)
	case *ast.IfExpression:
		scanOverloadExpr(x.Condition, set)
		scanOverloadBlock(x.Consequence, set)
		scanOverloadBlock(x.Alternative, set)
	case *ast.WhileExpression:
		scanOverloadExpr(x.Condition, set)
		scanOverloadBlock(x.Body, set)
		scanOverloadBlock(x.Alternative, set)
	case *ast.ForExpression:
		scanOverloadExpr(x.Iterable, set)
		// 循环体每轮是独立环境，由 lowerFor 单独扫描；else 共享当前环境。
		scanOverloadBlock(x.Alternative, set)
	case *ast.MatchExpression:
		scanOverloadExpr(x.Value, set)
		for _, c := range x.Cases {
			if c != nil {
				scanOverloadExpr(c.Condition, set)
				scanOverloadBlock(c.Body, set)
			}
		}
		scanOverloadBlock(x.Default, set)
	case *ast.NewExpression:
		scanOverloadExpr(x.Class, set)
		for _, a := range x.Arguments {
			scanOverloadExpr(a, set)
		}
	case *ast.ClassLiteral:
		// 属性初值在当前环境求值；方法体是独立环境。
		for _, v := range x.Properties {
			scanOverloadExpr(v, set)
		}
	}
}

type scope struct {
	parent *scope
	vars   map[string]*Var
}

func newScope(parent *scope) *scope {
	return &scope{parent: parent, vars: map[string]*Var{}}
}

func (s *scope) lookup(name string) *Var {
	for sc := s; sc != nil; sc = sc.parent {
		if v, ok := sc.vars[name]; ok {
			return v
		}
	}
	return nil
}

type lowerer struct {
	prog         *Program
	funcs        map[string]*Function
	fnVars       map[string]*Var    // untyped top-level function names -> live global bindings
	typedGates   map[*Function]*Var // typed top-level function declaration gates
	fnAST        map[*Function]*ast.BlockStatement
	fnAltAST     map[*Function]*ast.BlockStatement
	fnOrder      []*Function
	funcDecls    map[*ast.FunctionLiteral]*Function
	definedFuncs map[string]bool
	topOverloads map[string]bool
	overloads    map[string]bool
	scope        *scope
	global       *scope
	curFn        *Function
	inTop        bool
	loopDepth    int
	baseDir      string
	moduleCache  map[string]*FunctionLit
	importChain  map[string]bool
	moduleSeq    int
	moduleTop    bool
	anonSeq      int
	envID        int
	envSeq       int
	thisVar      *Var
	superVar     *Var
	matchDepth   int
	// matchLoopBases records the loopDepth at each enclosing match when its
	// case bodies are being lowered. A break/continue whose nearest loop is
	// outside that match would produce a Break/Continue value object in the
	// interpreter, so the C backend rejects it explicitly.
	matchLoopBases []int
	// declaring tracks variables whose let initializer is currently being
	// lowered; mark() must not snapshot a binding that does not exist yet in
	// the interpreter (eval RHS happens before env.Set).
	declaring []*Var
	// postfixPending 仅供 lowerExpr(PostfixExpression) 构造合成 AssignExpression
	// 时传递后缀语义；AssignExpression 分支入口立即取走并清零，避免嵌套赋值误继承。
	postfixPending bool
}

func (l *lowerer) newEnvID() int {
	l.envSeq++
	return l.envSeq
}

type builtinSig struct {
	min, max int // max == -1 means variadic
	ret      Type
}

var cBuiltins = map[string]builtinSig{
	"print":        {0, -1, TypeNil},
	"println":      {0, -1, TypeNil},
	"str":          {1, 1, TypeString},
	"string":       {1, 1, TypeString},
	"int":          {1, 1, TypeInt},
	"float":        {1, 1, TypeFloat},
	"bool":         {1, 1, TypeBool},
	"type":         {1, 1, TypeString},
	"len":          {1, 1, TypeInt},
	"abs":          {1, 1, TypeDyn},
	"min":          {1, -1, TypeDyn},
	"max":          {1, -1, TypeDyn},
	"push":         {2, 2, TypeDyn},
	"pop":          {1, 1, TypeDyn},
	"shift":        {1, 1, TypeDyn},
	"unshift":      {2, 2, TypeDyn},
	"keys":         {1, 1, TypeDyn},
	"values":       {1, 1, TypeDyn},
	"unique":       {1, 1, TypeDyn},
	"flatten":      {1, 1, TypeDyn},
	"zip":          {2, -1, TypeDyn},
	"enumerate":    {1, 2, TypeDyn},
	"sum":          {1, 1, TypeDyn},
	"product":      {1, 1, TypeDyn},
	"floor":        {1, 1, TypeInt},
	"ceil":         {1, 1, TypeInt},
	"round":        {1, 1, TypeInt},
	"sqrt":         {1, 1, TypeFloat},
	"pow":          {2, 2, TypeFloat},
	"random":       {0, 2, TypeDyn},
	"sleep":        {1, 1, TypeNil},
	"now":          {0, -1, TypeFloat},
	"elapsed":      {1, 1, TypeFloat},
	"range":        {1, 3, TypeDyn},
	"input":        {0, -1, TypeString},
	"inputInt":     {0, -1, TypeInt},
	"inputFloat":   {0, -1, TypeFloat},
	"assert":       {0, -1, TypeNil},
	"assertEq":     {0, -1, TypeNil},
	"assertThrows": {0, -1, TypeNil},
}

func (l *lowerer) newVar(name string, isConst, global bool, owner string, typ Type) *Var {
	v := &Var{ID: len(l.prog.Vars), Name: name, Const: isConst, Global: global, Owner: owner, EnvID: l.envID, Typ: typ}
	l.prog.Vars = append(l.prog.Vars, v)
	return v
}

// newImplicitVar 对齐解释器 evalAssignTarget：向未声明的标识符赋值时，在当前运行时
// 环境（当前词法作用域）里创建变量。C 后端在作用域入口建一个未定义 cell，读取时
// 由 rt_cell_get_checked 报 identifier not found，首次赋值后才算已定义。
func (l *lowerer) newImplicitVar(name string) *Var {
	global := l.curFn == nil && l.scope == l.global
	owner := ""
	if l.curFn != nil {
		owner = l.curFn.Name
	}
	v := l.newVar(name, false, global, owner, TypeDyn)
	v.Implicit = true
	l.scope.vars[name] = v
	return v
}

// isCBuiltinName reports whether name is a regular global builtin (not a
// special form intercepted by the evaluator). Regular builtins can be shadowed
// by an implicit assignment; reads/calls fall back to the builtin until the
// implicit variable receives its first value.
func isCBuiltinName(name string) bool {
	_, ok := cBuiltins[name]
	return ok
}

// isGlobalHofName reports whether name is one of the evaluator's global array
// higher-order function special forms. They are not builtin values: a call
// falls back to the special form while no binding with that name exists, and
// calls the binding once an implicit assignment (or let) defines it.
func isGlobalHofName(name string) bool {
	switch name {
	case "map", "filter", "forEach", "reduce", "find", "sort":
		return true
	}
	return false
}

// predeclareImplicits scans a same-environment block (and nested if/while/try/
// match branches that share it) and creates undefined cells for every
// undeclared assignment target up front. This allows a read before the first
// assignment to lower to a runtime "identifier not found" error that can be
// caught, matching the interpreter's environment.
func (l *lowerer) predeclareImplicits(stmts []ast.Statement) {
	for _, st := range stmts {
		l.scanImplicitStmt(st)
	}
}

func (l *lowerer) addImplicitCandidate(name string) {
	if name == "" || l.scope.lookup(name) != nil {
		return
	}
	if _, isFn := l.funcs[name]; isFn {
		return
	}
	l.newImplicitVar(name)
}

func (l *lowerer) scanImplicitBlock(block *ast.BlockStatement) {
	if block == nil {
		return
	}
	l.predeclareImplicits(block.Statements)
}

func (l *lowerer) scanImplicitStmt(st ast.Statement) {
	if st == nil {
		return
	}
	switch s := st.(type) {
	case *ast.ExpressionStatement:
		l.scanImplicitExpr(s.Expression)
	case *ast.LetStatement:
		l.scanImplicitExpr(s.Value)
	case *ast.ConstStatement:
		l.scanImplicitExpr(s.Value)
	case *ast.ReturnStatement:
		l.scanImplicitExpr(s.ReturnValue)
	case *ast.ThrowStatement:
		l.scanImplicitExpr(s.Value)
	case *ast.ExportStatement:
		l.scanImplicitExpr(s.Value)
	case *ast.TryStatement:
		l.scanImplicitBlock(s.Body)
		l.scanImplicitBlock(s.FinallyBody)
	case *ast.TransactionStatement:
		l.scanImplicitBlock(s.Body)
	}
}

func (l *lowerer) scanImplicitExpr(e ast.Expression) {
	if e == nil {
		return
	}
	switch x := e.(type) {
	case *ast.AssignExpression:
		if id, ok := x.Left.(*ast.Identifier); ok {
			l.addImplicitCandidate(id.Value)
		} else {
			l.scanImplicitExpr(x.Left)
		}
		l.scanImplicitExpr(x.Value)
	case *ast.CallExpression:
		l.scanImplicitExpr(x.Function)
		for _, a := range x.Arguments {
			l.scanImplicitExpr(a)
		}
		l.scanImplicitBlock(x.Alternative)
	case *ast.InfixExpression:
		l.scanImplicitExpr(x.Left)
		l.scanImplicitExpr(x.Right)
	case *ast.PrefixExpression:
		l.scanImplicitExpr(x.Right)
	case *ast.PostfixExpression:
		l.scanImplicitExpr(x.Operand)
	case *ast.IndexExpression:
		l.scanImplicitExpr(x.Left)
		l.scanImplicitExpr(x.Index)
		l.scanImplicitExpr(x.Upper)
	case *ast.PropertyExpression:
		l.scanImplicitExpr(x.Object)
	case *ast.MethodCallExpression:
		l.scanImplicitExpr(x.Object)
		for _, a := range x.Arguments {
			l.scanImplicitExpr(a)
		}
	case *ast.ArrayLiteral:
		for _, el := range x.Elements {
			l.scanImplicitExpr(el)
		}
	case *ast.HashLiteral:
		for k, v := range x.Pairs {
			l.scanImplicitExpr(k)
			l.scanImplicitExpr(v)
		}
	case *ast.IfExpression:
		l.scanImplicitExpr(x.Condition)
		l.scanImplicitBlock(x.Consequence)
		l.scanImplicitBlock(x.Alternative)
	case *ast.WhileExpression:
		l.scanImplicitExpr(x.Condition)
		l.scanImplicitBlock(x.Body)
		l.scanImplicitBlock(x.Alternative)
	case *ast.ForExpression:
		// Iterable and else execute in the current environment; the body gets a
		// fresh per-iteration environment and is scanned when lowered.
		l.scanImplicitExpr(x.Iterable)
		l.scanImplicitBlock(x.Alternative)
	case *ast.MatchExpression:
		l.scanImplicitExpr(x.Value)
		for _, c := range x.Cases {
			if c != nil {
				l.scanImplicitExpr(c.Condition)
				l.scanImplicitBlock(c.Body)
			}
		}
		l.scanImplicitBlock(x.Default)
	case *ast.NewExpression:
		l.scanImplicitExpr(x.Class)
		for _, a := range x.Arguments {
			l.scanImplicitExpr(a)
		}
	case *ast.ClassLiteral:
		l.scanImplicitExpr(x.SuperClass)
	case *ast.FunctionLiteral:
		// Separate environment; its body gets its own pre-scan when lowered.
	}
}

// predeclareLocalFuncs creates undefined cells for statement-position named
// function declarations in the current runtime environment before the block is
// lowered. Closures lowered earlier in the same environment then capture the
// live cell, so local forward references and mutual recursion behave like the
// interpreter's environment lookup instead of failing with "identifier not
// found". The cell stays undefined until the declaration executes, preserving
// the catchable identifier-not-found error for reads before the declaration.
func (l *lowerer) predeclareLocalFuncs(stmts []ast.Statement) {
	for _, st := range stmts {
		l.scanLocalFuncStmt(st)
	}
}

func (l *lowerer) addLocalFuncCandidate(name string) {
	if name == "" || l.scope.vars[name] != nil {
		return
	}
	l.newImplicitVar(name)
}

func (l *lowerer) scanLocalFuncBlock(block *ast.BlockStatement) {
	if block == nil {
		return
	}
	l.predeclareLocalFuncs(block.Statements)
}

func (l *lowerer) scanLocalFuncStmt(st ast.Statement) {
	if st == nil {
		return
	}
	if fl := topLevelFuncDecl(st); fl != nil {
		l.addLocalFuncCandidate(fl.Name)
		return
	}
	switch s := st.(type) {
	case *ast.ExpressionStatement:
		l.scanLocalFuncExpr(s.Expression)
	case *ast.LetStatement:
		l.scanLocalFuncExpr(s.Value)
	case *ast.ConstStatement:
		l.scanLocalFuncExpr(s.Value)
	case *ast.ReturnStatement:
		l.scanLocalFuncExpr(s.ReturnValue)
	case *ast.ThrowStatement:
		l.scanLocalFuncExpr(s.Value)
	case *ast.ExportStatement:
		l.scanLocalFuncExpr(s.Value)
	case *ast.TryStatement:
		// catch 有独立环境，由 lowerBlockSameScope 在降低 catch 时扫描。
		l.scanLocalFuncBlock(s.Body)
		l.scanLocalFuncBlock(s.FinallyBody)
	case *ast.TransactionStatement:
		l.scanLocalFuncBlock(s.Body)
	}
}

func (l *lowerer) scanLocalFuncExpr(e ast.Expression) {
	if e == nil {
		return
	}
	switch x := e.(type) {
	case *ast.AssignExpression:
		l.scanLocalFuncExpr(x.Left)
		l.scanLocalFuncExpr(x.Value)
	case *ast.CallExpression:
		l.scanLocalFuncExpr(x.Function)
		for _, a := range x.Arguments {
			l.scanLocalFuncExpr(a)
		}
		l.scanLocalFuncBlock(x.Alternative)
	case *ast.InfixExpression:
		l.scanLocalFuncExpr(x.Left)
		l.scanLocalFuncExpr(x.Right)
	case *ast.PrefixExpression:
		l.scanLocalFuncExpr(x.Right)
	case *ast.PostfixExpression:
		l.scanLocalFuncExpr(x.Operand)
	case *ast.IndexExpression:
		l.scanLocalFuncExpr(x.Left)
		l.scanLocalFuncExpr(x.Index)
		l.scanLocalFuncExpr(x.Upper)
	case *ast.PropertyExpression:
		l.scanLocalFuncExpr(x.Object)
	case *ast.MethodCallExpression:
		l.scanLocalFuncExpr(x.Object)
		for _, a := range x.Arguments {
			l.scanLocalFuncExpr(a)
		}
	case *ast.ArrayLiteral:
		for _, el := range x.Elements {
			l.scanLocalFuncExpr(el)
		}
	case *ast.HashLiteral:
		for k, v := range x.Pairs {
			l.scanLocalFuncExpr(k)
			l.scanLocalFuncExpr(v)
		}
	case *ast.IfExpression:
		l.scanLocalFuncExpr(x.Condition)
		l.scanLocalFuncBlock(x.Consequence)
		l.scanLocalFuncBlock(x.Alternative)
	case *ast.WhileExpression:
		l.scanLocalFuncExpr(x.Condition)
		l.scanLocalFuncBlock(x.Body)
		l.scanLocalFuncBlock(x.Alternative)
	case *ast.ForExpression:
		// 循环体每轮有独立环境；lowerBlockSameScope 在降低循环体时扫描。
		l.scanLocalFuncExpr(x.Iterable)
		l.scanLocalFuncBlock(x.Alternative)
	case *ast.MatchExpression:
		l.scanLocalFuncExpr(x.Value)
		for _, c := range x.Cases {
			if c != nil {
				l.scanLocalFuncExpr(c.Condition)
				l.scanLocalFuncBlock(c.Body)
			}
		}
		l.scanLocalFuncBlock(x.Default)
	case *ast.NewExpression:
		l.scanLocalFuncExpr(x.Class)
		for _, a := range x.Arguments {
			l.scanLocalFuncExpr(a)
		}
	case *ast.FunctionLiteral:
		// 函数体有独立环境，降低该函数时再扫描。
	case *ast.ClassLiteral:
		// 类方法有独立环境；表达式位置 class 不产生当前环境的函数名。
	case *ast.InterfaceLiteral:
	}
}

func (l *lowerer) collectFunc(fl *ast.FunctionLiteral) error {
	line := lineOfExpr(fl)
	if err := validateTypeHint(fl.ReturnType, line); err != nil {
		return err
	}
	fn := &Function{Name: fl.Name, Line: line, ReturnType: fl.ReturnType}
	fn.EnvID = l.newEnvID()
	seen := map[string]bool{}
	for _, p := range fl.Parameters {
		if p == nil || p.Value == "" {
			return lowerErr(line, "chpp cbe does not support an empty parameter name")
		}
		if err := validateTypeHint(p.TypeHint, lineOfExpr(p)); err != nil {
			return err
		}
		if seen[p.Value] {
			return lowerErr(lineOfExpr(p), "chpp cbe does not support duplicate parameter name: %s", p.Value)
		}
		seen[p.Value] = true
		pv := l.newVar(p.Value, false, false, fl.Name, TypeDyn)
		pv.EnvID = fn.EnvID
		pv.TypeHint = p.TypeHint
		fn.Params = append(fn.Params, pv)
	}
	l.funcDecls[fl] = fn
	if _, exists := l.funcs[fl.Name]; !exists {
		l.funcs[fl.Name] = fn
	}
	if topFuncHasTypedParams(fn) {
		l.topOverloads[fl.Name] = true
	}
	l.fnAST[fn] = fl.Body
	l.fnAltAST[fn] = fl.Alternative
	l.fnOrder = append(l.fnOrder, fn)
	l.prog.Funcs = append(l.prog.Funcs, fn)
	return nil
}

func (l *lowerer) lowerStmt(st ast.Statement) (Stmt, error) {
	line := lineOfStmt(st)
	switch s := st.(type) {
	case *ast.ExpressionStatement:
		if s.Expression == nil {
			return nil, nil
		}
		switch e := s.Expression.(type) {
		case *ast.FunctionLiteral:
			if e.Name != "" {
				return l.lowerLocalNamedFunc(e, line)
			}
			return nil, lowerErr(line, "chpp cbe does not support anonymous functions")
		case *ast.IfExpression:
			return l.lowerIf(e)
		case *ast.WhileExpression:
			return l.lowerWhile(e)
		case *ast.ForExpression:
			return l.lowerFor(e)
		case *ast.ClassLiteral:
			return l.lowerClassDecl(e)
		case *ast.InterfaceLiteral:
			return l.lowerInterfaceDecl(e)
		case *ast.MatchExpression:
			return l.lowerMatchStmt(e)
		default:
			x, err := l.lowerExpr(s.Expression)
			if err != nil {
				return nil, err
			}
			return &ExprStmt{X: x, LineNo: line}, nil
		}
	case *ast.LetStatement:
		return l.lowerLet(s.Name, s.Value, false, line, s.IsTraveller, s.VarType)
	case *ast.ConstStatement:
		return l.lowerLet(s.Name, s.Value, true, line, false, "")
	case *ast.ReturnStatement:
		if l.moduleTop {
			return nil, lowerErr(line, "chpp cbe does not support top-level return in a module")
		}
		if l.curFn == nil && l.matchDepth == 0 {
			return nil, lowerErr(line, "chpp cbe does not support top-level return")
		}
		var val Expr
		var err error
		if s.ReturnValue == nil {
			val = &NilLit{LineNo: line}
		} else {
			val, err = l.lowerExpr(s.ReturnValue)
			if err != nil {
				return nil, err
			}
		}
		return &ReturnStmt{Value: val, LineNo: line}, nil
	case *ast.BreakStatement:
		if l.loopDepth == 0 && l.matchDepth == 0 {
			return nil, lowerErr(line, "chpp cbe does not support break outside a loop")
		}
		return &BreakStmt{LineNo: line}, nil
	case *ast.ContinueStatement:
		if l.loopDepth == 0 && l.matchDepth == 0 {
			return nil, lowerErr(line, "chpp cbe does not support continue outside a loop")
		}
		return &ContinueStmt{LineNo: line}, nil
	case *ast.BlockStatement:
		return nil, lowerErr(line, "chpp cbe does not support standalone block statements")
	case *ast.TryStatement:
		return l.lowerTry(s)
	case *ast.TransactionStatement:
		return l.lowerTransaction(s)
	case *ast.ThrowStatement:
		val, err := l.lowerExpr(s.Value)
		if err != nil {
			return nil, err
		}
		return &ThrowStmt{Value: val, LineNo: line}, nil
	case *ast.ExportStatement:
		if s.Value == nil {
			return &ExprStmt{X: &NilLit{LineNo: line}, LineNo: line}, nil
		}
		if fl, ok := s.Value.(*ast.FunctionLiteral); ok && fl.Name != "" {
			return l.lowerLocalNamedFunc(fl, line)
		}
		x, err := l.lowerExpr(s.Value)
		if err != nil {
			return nil, err
		}
		return &ExprStmt{X: x, LineNo: line}, nil
	case *ast.ImportStatement:
		return l.lowerImport(s, line)
	default:
		return nil, lowerErr(line, "chpp cbe does not support this statement: %T", st)
	}
}

func (l *lowerer) lowerImport(s *ast.ImportStatement, line int) (Stmt, error) {
	if s.Module == nil {
		return nil, lowerErr(line, "import requires a module path string")
	}
	modPath := s.Module.Value
	baseName := strings.TrimSuffix(filepath.Base(modPath), filepath.Ext(modPath))
	displayName := filepath.Base(modPath)
	bindName := baseName
	if s.Alias != nil && s.Alias.Value != "" {
		bindName = s.Alias.Value
	}
	if bindName == "" {
		bindName = strings.TrimSuffix(modPath, filepath.Ext(modPath))
	}

	var moduleValue Expr
	fullPath, foundLocal := "", false
	if l.baseDir != "" {
		fullPath, foundLocal = resolveLocalModule(l.baseDir, modPath)
	}
	isBuiltin := baseName == "math" || baseName == "json" || baseName == "fs" || baseName == "os" || baseName == "crypto" || baseName == "stream" || baseName == "test" || baseName == "ui" || baseName == "ffi" || baseName == "process" || baseName == "requests" || baseName == "server" || baseName == "window"
	if !foundLocal && !isBuiltin {
		if pkgPath, ok := resolvePackageModule(modPath); ok {
			fullPath, foundLocal = pkgPath, true
		}
	}
	if foundLocal {
		absPath, aerr := filepath.Abs(fullPath)
		if aerr != nil {
			absPath = filepath.Clean(fullPath)
		}
		if l.importChain[absPath] {
			return nil, lowerErr(line, "circular import detected: %s", modPath)
		}
		cacheKey := absPath + "\x00" + displayName
		entry := l.moduleCache[cacheKey]
		if entry == nil {
			src, rerr := os.ReadFile(absPath)
			if rerr != nil {
				return nil, lowerErr(line, "cannot read module %s: %v", modPath, rerr)
			}
			p := parser.New(lexer.New(string(src)))
			modProg := p.ParseProgram()
			if errs := p.Errors(); len(errs) > 0 {
				return nil, lowerErr(line, "parse error in module %s: %s", modPath, errs[0])
			}
			l.importChain[absPath] = true
			var entryErr error
			entry, entryErr = l.lowerModuleEntry(modProg, absPath, displayName, line)
			delete(l.importChain, absPath)
			if entryErr != nil {
				return nil, entryErr
			}
			l.moduleCache[cacheKey] = entry
		}
		moduleValue = &ModuleLit{Entry: entry, LineNo: line, Typ: TypeDyn}
	} else if isBuiltin {
		moduleValue = &BuiltinModuleExpr{Name: baseName, LineNo: line, Typ: TypeDyn}
	} else {
		return nil, lowerErr(line, "chpp cbe does not support module import: %s (currently supported: local module files, packages in ~/.chronos/packages, and built-in modules math/json/fs/os/crypto/stream/test/ui/ffi/process/requests/server)", modPath)
	}
	if v := l.scope.vars[bindName]; v != nil {
		if v.Const {
			// Interpreter import rebinding writes the env store directly even
			// for a const binding; keep the binding marked const for later
			// assignments while allowing this import to replace its value.
			return &ExprStmt{X: &Assign{Var: v, Value: moduleValue, LineNo: line, Typ: TypeDyn, Define: true}, LineNo: line}, nil
		}
		return &ExprStmt{X: &Assign{Var: v, Value: moduleValue, LineNo: line, Typ: TypeDyn}, LineNo: line}, nil
	}
	global := l.curFn == nil && l.scope == l.global
	owner := ""
	if l.curFn != nil {
		owner = l.curFn.Name
	}
	v := l.newVar(bindName, false, global, owner, TypeDyn)
	l.scope.vars[bindName] = v
	return &ExprStmt{X: &Assign{Var: v, Value: moduleValue, LineNo: line, Typ: TypeDyn}, LineNo: line}, nil
}

// resolveLocalModule mirrors the interpreter's resolveModulePathLocal:
// relative/absolute path, optional .chpp/.px extension, and index files.
func resolveLocalModule(baseDir, modPath string) (string, bool) {
	exists := func(p string) (string, bool) {
		st, err := os.Stat(p)
		if err == nil && !st.IsDir() {
			return filepath.Clean(p), true
		}
		return "", false
	}
	if filepath.IsAbs(modPath) {
		if p, ok := exists(modPath); ok {
			return p, true
		}
		for _, ext := range []string{".chpp", ".px"} {
			if p, ok := exists(modPath + ext); ok {
				return p, true
			}
		}
		return "", false
	}
	dir := baseDir
	if dir == "" {
		dir = "."
	}
	if p, ok := exists(filepath.Join(dir, modPath)); ok {
		return p, true
	}
	for _, ext := range []string{".chpp", ".px"} {
		if p, ok := exists(filepath.Join(dir, modPath+ext)); ok {
			return p, true
		}
		if p, ok := exists(filepath.Join(dir, modPath, "index"+ext)); ok {
			return p, true
		}
	}
	return "", false
}

// resolvePackageModule mirrors interpreter.resolveModulePathPackage:
// ~/.chronos/packages/<modPath> file / +.chpp / +.px / index.* /
// chm.json (new format) or manifest.json (legacy) main.
func resolvePackageModule(modPath string) (string, bool) {
	pkgBase := os.Getenv("CHMM_PACKAGES_DIR")
	if pkgBase == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		pkgBase = filepath.Join(home, ".chronos", "packages")
	}
	exists := func(p string) (string, bool) {
		st, e := os.Stat(p)
		if e == nil && !st.IsDir() {
			return filepath.Clean(p), true
		}
		return "", false
	}
	pkgDir := filepath.Join(pkgBase, modPath)
	if p, ok := exists(pkgDir); ok {
		return p, true
	}
	for _, ext := range []string{".chpp", ".px"} {
		if p, ok := exists(pkgDir + ext); ok {
			return p, true
		}
		if p, ok := exists(filepath.Join(pkgDir, "index"+ext)); ok {
			return p, true
		}
	}
	for _, mfName := range []string{"chm.json", "manifest.json"} {
		data, rerr := os.ReadFile(filepath.Join(pkgDir, mfName))
		if rerr != nil {
			continue
		}
		var mf struct {
			Main json.RawMessage `json:"main"`
		}
		if json.Unmarshal(data, &mf) != nil || len(mf.Main) == 0 {
			continue
		}
		var mainRel string
		if err := json.Unmarshal(mf.Main, &mainRel); err != nil {
			var mains []string
			if json.Unmarshal(mf.Main, &mains) != nil || len(mains) == 0 {
				continue
			}
			mainRel = mains[0]
		}
		if mainRel != "" {
			if p, ok := exists(filepath.Join(pkgDir, filepath.FromSlash(mainRel))); ok {
				return p, true
			}
		}
	}
	return "", false
}

// lowerModuleEntry compiles a local module file as an isolated closure with its
// own root environment. Every call of the returned entry closure creates fresh
// cells/closures for that import instance. Module-level named functions are
// lowered sequentially as local closures (so they capture live module cells);
// forward references between module functions/variables follow the same
// limitations as local named functions in function bodies.
func (l *lowerer) lowerModuleEntry(p *ast.Program, absPath, displayName string, importLine int) (*FunctionLit, error) {
	oldFn := l.curFn
	oldTop := l.inTop
	oldLoop := l.loopDepth
	oldMatchDepth := l.matchDepth
	oldMatchBases := l.matchLoopBases
	oldModuleTop := l.moduleTop
	oldScope := l.scope
	oldEnv := l.envID
	oldOverloads := l.overloads
	oldFuncs := l.funcs
	oldGlobal := l.global
	oldDefined := l.definedFuncs
	oldBase := l.baseDir
	oldThis := l.thisVar
	oldSuper := l.superVar
	defer func() {
		l.curFn = oldFn
		l.inTop = oldTop
		l.loopDepth = oldLoop
		l.matchDepth = oldMatchDepth
		l.matchLoopBases = oldMatchBases
		l.moduleTop = oldModuleTop
		l.scope = oldScope
		l.envID = oldEnv
		l.overloads = oldOverloads
		l.funcs = oldFuncs
		l.global = oldGlobal
		l.definedFuncs = oldDefined
		l.baseDir = oldBase
		l.thisVar = oldThis
		l.superVar = oldSuper
	}()
	l.moduleSeq++
	name := fmt.Sprintf("$module%d", l.moduleSeq)
	entry := &FunctionLit{Name: name, LineNo: importLine}
	entry.EnvID = l.newEnvID()
	l.curFn = &Function{Name: name}
	l.inTop = false
	l.loopDepth = 0
	l.matchDepth = 0
	l.matchLoopBases = nil
	l.moduleTop = true
	l.funcs = map[string]*Function{}
	l.global = newScope(nil)
	l.definedFuncs = map[string]bool{}
	l.scope = newScope(nil)
	l.envID = entry.EnvID
	l.baseDir = filepath.Dir(absPath)
	l.thisVar = nil
	l.superVar = nil
	l.overloads = scanOverloadNames(p.Statements)

	l.predeclareLocalFuncs(p.Statements)
	for _, st := range p.Statements {
		s, err := l.lowerStmt(st)
		if err != nil {
			return nil, err
		}
		if s != nil {
			entry.Body = append(entry.Body, s)
		}
	}

	exportNames := make([]string, 0, len(l.scope.vars))
	for n := range l.scope.vars {
		exportNames = append(exportNames, n)
	}
	sort.Slice(exportNames, func(i, j int) bool {
		return l.scope.vars[exportNames[i]].ID < l.scope.vars[exportNames[j]].ID
	})
	exports := make([]ModuleExport, 0, len(exportNames))
	for _, n := range exportNames {
		exports = append(exports, ModuleExport{Name: n, Var: l.scope.vars[n]})
	}
	entry.Body = append(entry.Body, &ExprStmt{
		X:      &ModuleCreateExpr{Name: displayName, Exports: exports, LineNo: importLine, Typ: TypeDyn},
		LineNo: importLine,
	})
	l.prog.Lits = append(l.prog.Lits, entry)
	return entry, nil
}

// lowerLocalNamedFunc lowers a named function declaration that is not a
// top-level declaration (for example inside a function body or an export
// statement). The interpreter binds the name in the current environment while
// evaluating the function literal, so lower it as a local closure assigned to
// a fresh variable before the body is resolved. This makes self-recursion work
// exactly like the interpreter's env.Define(fl.Name, fn).
func (l *lowerer) lowerLocalNamedFunc(fl *ast.FunctionLiteral, line int) (Stmt, error) {
	name := fl.Name
	if name == "" {
		return nil, lowerErr(line, "chpp cbe does not support unnamed functions")
	}
	v := l.scope.vars[name]
	if v == nil {
		global := l.curFn == nil && l.scope == l.global
		owner := ""
		if l.curFn != nil {
			owner = l.curFn.Name
		}
		v = l.newVar(name, false, global, owner, TypeDyn)
		l.scope.vars[name] = v
	}
	x, err := l.lowerFunctionLit(fl)
	if err != nil {
		return nil, err
	}
	typed := functionLiteralHasTypedParams(fl)
	if typed {
		if l.overloads == nil {
			l.overloads = map[string]bool{}
		}
		l.overloads[name] = true
		return &ExprStmt{X: &Assign{
			Var: v, Value: x, LineNo: line, Typ: TypeDyn, DefineIfUndefined: true,
			OverloadName: name, OverloadSig: overloadSigFromAST(fl.Parameters),
		}, LineNo: line}, nil
	}
	// A named function declaration is an expression statement in the
	// interpreter: its result is the function value. Assign through ExprStmt
	// so implicit returns and block result values stay aligned.
	// Define=true mirrors env.Define: redeclaring the name overwrites the same
	// binding, clears type constraints and clears assignment history.
	return &ExprStmt{X: &Assign{Var: v, Value: x, LineNo: line, Typ: TypeDyn, Define: true}, LineNo: line}, nil
}

// lowerNamedFuncExpr lowers a named function literal in expression position.
// The interpreter's evalFunctionLiteral defines the name in the current
// environment (overwriting an existing local binding and clearing its type
// restriction) and returns the function value. Reusing the existing current-
// scope variable matches "let m = fn m()" and "fn f = fn m()" self bindings;
// a fresh variable shadows an outer name in a child scope.
func (l *lowerer) lowerNamedFuncExpr(fl *ast.FunctionLiteral, line int) (Expr, error) {
	name := fl.Name
	v := l.scope.vars[name]
	if v == nil {
		global := l.curFn == nil && l.scope == l.global
		owner := ""
		if l.curFn != nil {
			owner = l.curFn.Name
		}
		v = l.newVar(name, false, global, owner, TypeDyn)
		l.scope.vars[name] = v
	}
	lit, err := l.lowerFunctionLit(fl)
	if err != nil {
		return nil, err
	}
	if functionLiteralHasTypedParams(fl) {
		if l.overloads == nil {
			l.overloads = map[string]bool{}
		}
		l.overloads[name] = true
		return &Assign{
			Var: v, Value: lit, LineNo: line, Typ: TypeDyn, DefineIfUndefined: true,
			OverloadName: name, OverloadSig: overloadSigFromAST(fl.Parameters),
		}, nil
	}
	return &Assign{Var: v, Value: lit, LineNo: line, Typ: TypeDyn, Define: true}, nil
}

func (l *lowerer) lowerLet(name *ast.Identifier, value ast.Expression, isConst bool, line int, trav bool, varType string) (Stmt, error) {
	if name == nil || name.Value == "" {
		return nil, lowerErr(line, "chpp cbe does not support unnamed declarations")
	}
	switch varType {
	case "", "int", "float", "bool", "string", "any", "array", "dict",
		"big int", "big big int", "long", "long long", "big float", "long double":
	default:
		return nil, lowerErr(line, "chpp cbe does not support type annotations: %s %s", varType, name.Value)
	}
	if value == nil {
		// `make T x`（以及无初始值的 let）按解释器 zeroValueOfType 语义取 T 的零值。
		switch varType {
		case "int":
			value = &ast.IntegerLiteral{Value: 0}
		case "float":
			value = &ast.FloatLiteral{Value: 0}
		case "string":
			value = &ast.StringLiteral{Value: ""}
		case "bool":
			value = &ast.BooleanLiteral{Value: false}
		case "array":
			value = &ast.ArrayLiteral{Elements: []ast.Expression{}}
		case "dict":
			value = &ast.HashLiteral{Pairs: map[ast.Expression]ast.Expression{}}
		case "big int", "big big int", "long", "long long":
			value = &ast.IntegerLiteral{Value: 0}
		case "big float", "long double":
			value = &ast.IntegerLiteral{Value: 0}
		default:
			// 无类型标注（或 any）的 make/let：解释器零值为 nil。
			value = &ast.NilLiteral{}
		}
	}
	v := l.scope.vars[name.Value]
	if v == nil {
		global := l.curFn == nil && l.scope == l.global
		owner := ""
		if l.curFn != nil {
			owner = l.curFn.Name
		}
		v = l.newVar(name.Value, isConst, global, owner, TypeDyn)
		l.scope.vars[name.Value] = v
	}
	// const is sticky across same-scope redeclarations (interpreter keeps the
	// existing Variable's const flag); a later plain let never clears it.
	if isConst {
		v.Const = true
	}
	if trav {
		v.Traveller = true
	}
	declInput := ""
	declInfer := false
	if varType != "" {
		declInput = varType
		v.InputType = varType
		v.InferInput = false
	} else if inferred := inferStaticType(value); inferred != "" {
		declInput = inferred
		v.InputType = inferred
		v.InferInput = false
	} else {
		declInfer = true
		v.InputType = ""
		v.InferInput = true
	}
	l.declaring = append(l.declaring, v)
	x, err := l.lowerExpr(value)
	l.declaring = l.declaring[:len(l.declaring)-1]
	if err != nil {
		return nil, err
	}
	if varType != "" && varType != "any" {
		x = &TypeCoerceExpr{Value: x, TypeName: varType, LineNo: line, Typ: TypeDyn}
	}
	return &LetStmt{Var: v, Value: x, LineNo: line, DeclConst: isConst, DeclTraveller: trav,
		DeclInputType: declInput, DeclInferInput: declInfer}, nil
}

func inferStaticType(e ast.Expression) string {
	switch x := e.(type) {
	case *ast.IntegerLiteral:
		return "int"
	case *ast.FloatLiteral:
		return "float"
	case *ast.StringLiteral:
		return "string"
	case *ast.BooleanLiteral:
		return "bool"
	case *ast.PrefixExpression:
		if x.Operator == "-" || x.Operator == "+" {
			return inferStaticType(x.Right)
		}
		if x.Operator == "++" || x.Operator == "--" {
			return inferStaticType(x.Right)
		}
	case *ast.PostfixExpression:
		return inferStaticType(x.Operand)
	}
	return ""
}

func (l *lowerer) lowerBlockSameScope(block *ast.BlockStatement) ([]Stmt, error) {
	if block == nil {
		return nil, nil
	}
	l.predeclareLocalFuncs(block.Statements)
	l.predeclareImplicits(block.Statements)
	var out []Stmt
	for _, st := range block.Statements {
		s, err := l.lowerStmt(st)
		if err != nil {
			return nil, err
		}
		if s != nil {
			out = append(out, s)
		}
	}
	return out, nil
}

// currentEnvVars returns the visible non-const variables of the current runtime
// environment, in declaration order. Variables in enclosing runtime environments
// (outer functions/globals) are deliberately excluded: the interpreter's
// transaction snapshot only covers the current environment.
func (l *lowerer) currentEnvVars() []*Var {
	seen := map[int]bool{}
	var out []*Var
	add := func(v *Var) {
		if v == nil || v.EnvID != l.envID || v.Const || seen[v.ID] {
			return
		}
		for _, d := range l.declaring {
			if d == v {
				return
			}
		}
		seen[v.ID] = true
		out = append(out, v)
	}
	for sc := l.scope; sc != nil; sc = sc.parent {
		for _, v := range sc.vars {
			add(v)
		}
	}
	add(l.thisVar)
	add(l.superVar)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// currentEnvFuncs returns top-level function names defined before the current
// point. Interpreter top-level functions live in the global environment store
// (SnapshotMark includes them and RestoreMark counts them); function-local
// environments do not inherit those bindings, so only the top-level env lists
// them.
func (l *lowerer) currentEnvFuncs() []string {
	if l.curFn != nil || l.envID != 0 {
		return nil
	}
	out := make([]string, 0, len(l.definedFuncs))
	for _, fn := range l.fnOrder {
		if fn != nil && l.definedFuncs[fn.Name] && l.fnVars[fn.Name] == nil {
			out = append(out, fn.Name)
		}
	}
	return out
}

func (l *lowerer) lowerTransaction(ts *ast.TransactionStatement) (Stmt, error) {
	line := lineOfStmt(ts)
	if ts.Body == nil {
		return nil, lowerErr(line, "transaction requires a block")
	}
	snap := l.currentEnvVars()
	body, err := l.lowerBlockSameScope(ts.Body)
	if err != nil {
		return nil, err
	}
	return &TransactionStmt{Body: body, Snap: snap, LineNo: line}, nil
}

func (l *lowerer) lowerStreamExpr(x *ast.InfixExpression, line int) (Expr, error) {
	streamVar := l.scope.lookup("stream")
	if x.Operator == ">>" {
		in := &StreamInputExpr{StreamVar: streamVar, LineNo: line, Typ: TypeDyn}
		id, ok := x.Right.(*ast.Identifier)
		if !ok {
			in.Mode = StreamInputBadRight
			return in, nil
		}
		in.Name = id.Value
		v := l.scope.lookup(id.Value)
		if v == nil {
			if _, isFn := l.funcs[id.Value]; isFn {
				in.Mode = StreamInputNoType
			} else {
				in.Mode = StreamInputMissing
			}
			return in, nil
		}
		in.Var = v
		in.ConstVar = v.Const
		if v.InputType != "" {
			in.TypeName = v.InputType
			in.Mode = StreamInputNormal
			return in, nil
		}
		if v.InferInput {
			in.Infer = true
			in.Mode = StreamInputNormal
			return in, nil
		}
		in.Mode = StreamInputNoType
		return in, nil
	}

	out := &StreamPrintExpr{StreamVar: streamVar, LineNo: line, Typ: TypeDyn}
	if id, ok := x.Left.(*ast.Identifier); ok {
		if id.Value != "prints" && id.Value != "cout" {
			out.Mode = StreamPrintError
			out.ErrorMsg = fmt.Sprintf("数据流输出请用 prints << 值，收到 %s <<", id.Value)
			return out, nil
		}
	} else if inner, ok := x.Left.(*ast.InfixExpression); ok && inner.Operator == "<<" {
		prefix, err := l.lowerStreamExpr(inner, lineOfExpr(inner))
		if err != nil {
			return nil, err
		}
		out.Prefix = prefix
	} else {
		out.Mode = StreamPrintError
		out.ErrorMsg = "数据流输出要写成 prints << 值"
		return out, nil
	}
	if id, ok := x.Right.(*ast.Identifier); ok {
		if id.Value == "endl" {
			out.Mode = StreamPrintEndl
			return out, nil
		}
		if id.Value == "flush" {
			out.Mode = StreamPrintFlush
			return out, nil
		}
	}
	val, err := l.lowerExpr(x.Right)
	if err != nil {
		return nil, err
	}
	out.Value = val
	out.Mode = StreamPrintValue
	return out, nil
}

func (l *lowerer) lowerIf(ie *ast.IfExpression) (Stmt, error) {
	cond, err := l.lowerExpr(ie.Condition)
	if err != nil {
		return nil, err
	}
	thenStmts, err := l.lowerBlockSameScope(ie.Consequence)
	if err != nil {
		return nil, err
	}
	elseStmts, err := l.lowerBlockSameScope(ie.Alternative)
	if err != nil {
		return nil, err
	}
	return &IfStmt{Cond: cond, Then: thenStmts, Else: elseStmts, LineNo: lineOfExpr(ie)}, nil
}

func (l *lowerer) lowerWhile(we *ast.WhileExpression) (Stmt, error) {
	cond, err := l.lowerExpr(we.Condition)
	if err != nil {
		return nil, err
	}
	l.loopDepth++
	body, err := l.lowerBlockSameScope(we.Body)
	l.loopDepth--
	if err != nil {
		return nil, err
	}
	elseStmts, err := l.lowerBlockSameScope(we.Alternative)
	if err != nil {
		return nil, err
	}
	return &WhileStmt{Cond: cond, Body: body, Else: elseStmts, LineNo: lineOfExpr(we)}, nil
}

func (l *lowerer) lowerTry(ts *ast.TryStatement) (Stmt, error) {
	line := ts.Token.Line
	if ts.Body == nil {
		return nil, lowerErr(line, "try requires a block")
	}
	tryBody, err := l.lowerBlockSameScope(ts.Body)
	if err != nil {
		return nil, err
	}
	st := &TryStmt{Try: tryBody, LineNo: line}
	if ts.CatchBody != nil {
		oldScope := l.scope
		oldEnv := l.envID
		oldOverloads := l.overloads
		catchEnv := l.newEnvID()
		l.scope = newScope(oldScope)
		l.envID = catchEnv
		l.overloads = scanOverloadNames(ts.CatchBody.Statements)
		owner := ""
		if l.curFn != nil {
			owner = l.curFn.Name
		}
		if ts.CatchVar != nil {
			name := ts.CatchVar.Value
			if name == "" {
				l.scope = oldScope
				l.envID = oldEnv
				return nil, lowerErr(line, "catch variable name cannot be empty")
			}
			v := l.newVar(name, false, false, owner, TypeDyn)
			l.scope.vars[name] = v
			st.CatchVar = v
		}
		catchBody, cerr := l.lowerBlockSameScope(ts.CatchBody)
		l.scope = oldScope
		l.envID = oldEnv
		l.overloads = oldOverloads
		if cerr != nil {
			return nil, cerr
		}
		st.Catch = catchBody
		st.CatchEnvID = catchEnv
	}
	if ts.FinallyBody != nil {
		fin, ferr := l.lowerBlockSameScope(ts.FinallyBody)
		if ferr != nil {
			return nil, ferr
		}
		st.Finally = fin
	}
	return st, nil
}

func (l *lowerer) lowerFor(fe *ast.ForExpression) (Stmt, error) {
	line := lineOfExpr(fe)
	if fe.Variable == nil || fe.Variable.Value == "" {
		return nil, lowerErr(line, "chpp cbe requires a loop variable in for")
	}
	call, isRange := fe.Iterable.(*ast.CallExpression)
	if isRange {
		if callee, ok := call.Function.(*ast.Identifier); !ok || callee.Value != "range" {
			isRange = false
		} else if l.scope.lookup("range") != nil {
			isRange = false
		} else if _, shadowed := l.funcs["range"]; shadowed {
			isRange = false
		}
	}
	if !isRange {
		iter, err := l.lowerExpr(fe.Iterable)
		if err != nil {
			return nil, err
		}
		loopEnv := l.newEnvID()
		oldEnv := l.envID
		oldOverloads := l.overloads
		l.envID = loopEnv
		child := newScope(l.scope)
		l.scope = child
		if fe.Body != nil {
			l.overloads = scanOverloadNames(fe.Body.Statements)
		} else {
			l.overloads = map[string]bool{}
		}
		l.loopDepth++
		owner := ""
		if l.curFn != nil {
			owner = l.curFn.Name
		}
		// 循环变量每次迭代都会重新绑定（用于闭包捕获每轮独立变量），因此在 C 后端总是局部 cell，包括顶层循环。
		loopVar := l.newVar(fe.Variable.Value, false, false, owner, TypeDyn)
		child.vars[fe.Variable.Value] = loopVar
		body, err := l.lowerBlockSameScope(fe.Body)
		l.loopDepth--
		l.scope = l.scope.parent
		l.envID = oldEnv
		l.overloads = oldOverloads
		if err != nil {
			return nil, err
		}
		elseStmts, err := l.lowerBlockSameScope(fe.Alternative)
		if err != nil {
			return nil, err
		}
		return &ForEachStmt{Var: loopVar, Iterable: iter, Body: body, Else: elseStmts, LineNo: line}, nil
	}
	if len(call.Arguments) < 1 || len(call.Arguments) > 3 {
		return nil, lowerErr(line, "range requires 1-3 arguments")
	}
	args := make([]Expr, 0, len(call.Arguments))
	for _, a := range call.Arguments {
		x, err := l.lowerExpr(a)
		if err != nil {
			return nil, err
		}
		if x.ExprType() != TypeDyn && x.ExprType() != TypeInt {
			return nil, lowerErr(lineOfExpr(a), "range arguments must be integers")
		}
		args = append(args, x)
	}
	loopEnv := l.newEnvID()
	oldEnv := l.envID
	oldOverloads := l.overloads
	l.envID = loopEnv
	child := newScope(l.scope)
	l.scope = child
	if fe.Body != nil {
		l.overloads = scanOverloadNames(fe.Body.Statements)
	} else {
		l.overloads = map[string]bool{}
	}
	l.loopDepth++
	owner := ""
	if l.curFn != nil {
		owner = l.curFn.Name
	}
	loopVar := l.newVar(fe.Variable.Value, false, false, owner, TypeInt)
	child.vars[fe.Variable.Value] = loopVar
	body, err := l.lowerBlockSameScope(fe.Body)
	l.loopDepth--
	l.scope = l.scope.parent
	l.envID = oldEnv
	l.overloads = oldOverloads
	if err != nil {
		return nil, err
	}
	elseStmts, err := l.lowerBlockSameScope(fe.Alternative)
	if err != nil {
		return nil, err
	}
	st := &ForRangeStmt{Var: loopVar, Body: body, LineNo: line}
	st.Else = elseStmts
	switch len(args) {
	case 1:
		st.End = args[0]
	case 2:
		st.Start, st.End = args[0], args[1]
	case 3:
		st.Start, st.End, st.Step = args[0], args[1], args[2]
	}
	return st, nil
}

// lowerIncDecExpr 将 ++x / --x / x++ / x-- 降为既有复合赋值节点（+ / - 1）；
// 后缀形式通过 Postfix 标记在运行时写入后返回旧值，前缀和语句级糖返回新值。
func (l *lowerer) lowerIncDecExpr(target ast.Expression, op string, postfix bool, line int) (Expr, error) {
	var tokType token.TokenType = token.PLUS_ASSIGN
	lit := "+="
	if op == "--" {
		tokType = token.MINUS_ASSIGN
		lit = "-="
	}
	syn := &ast.AssignExpression{
		Token: token.Token{Type: tokType, Literal: lit, Line: line},
		Left:  target,
		Value: &ast.IntegerLiteral{Token: token.Token{Type: token.INT, Literal: "1", Line: line}, Value: 1},
	}
	if !postfix {
		return l.lowerExpr(syn)
	}
	l.postfixPending = true
	e, err := l.lowerExpr(syn)
	l.postfixPending = false
	return e, err
}

func (l *lowerer) lowerExpr(e ast.Expression) (Expr, error) {
	line := lineOfExpr(e)
	switch x := e.(type) {
	case *ast.IntegerLiteral:
		return &IntLit{Value: x.Value, LineNo: line}, nil
	case *ast.FloatLiteral:
		return &FloatLit{Value: x.Value, LineNo: line}, nil
	case *ast.StringLiteral:
		return &StringLit{Value: x.Value, LineNo: line}, nil
	case *ast.BooleanLiteral:
		return &BoolLit{Value: x.Value, LineNo: line}, nil
	case *ast.NilLiteral:
		return &NilLit{LineNo: line}, nil
	case *ast.BigIntLiteral:
		return &BigIntLit{Value: x.Value, LineNo: line}, nil
	case *ast.Identifier:
		v := l.scope.lookup(x.Value)
		if v == nil {
			if fn, ok := l.funcs[x.Value]; ok {
				return &FuncRef{Func: fn, LineNo: line, Gate: l.typedGates[fn]}, nil
			}
			if _, ok := cBuiltins[x.Value]; ok {
				return &BuiltinRef{Name: x.Value, LineNo: line}, nil
			}
			return &UnknownIdent{Name: x.Value, ThisVar: l.thisVar, LineNo: line, Typ: TypeDyn}, nil
		}
		typ := v.Typ
		if v.Implicit && isCBuiltinName(x.Value) {
			return &ShadowedIdent{Name: x.Value, Var: v, LineNo: line, Typ: typ}, nil
		}
		return &Ident{Var: v, LineNo: line, Typ: typ}, nil
	case *ast.PrefixExpression:
		if x.Operator == "++" || x.Operator == "--" {
			return l.lowerIncDecExpr(x.Right, x.Operator, false, line)
		}
		if x.Operator == "&" {
			ident, ok := x.Right.(*ast.Identifier)
			if !ok {
				return nil, lowerErr(line, "取地址要写成 &变量名")
			}
			v := l.scope.lookup(ident.Value)
			if v == nil {
				if ident.Value == "this" && l.thisVar != nil {
					v = l.thisVar
				} else if ident.Value == "super" && l.superVar != nil {
					v = l.superVar
				} else if fv := l.fnVars[ident.Value]; fv != nil {
					v = fv
				}
			}
			return &PointerOf{Var: v, Name: ident.Value, LineNo: line, Typ: TypeDyn}, nil
		}
		if x.Operator == "*" {
			right, err := l.lowerExpr(x.Right)
			if err != nil {
				return nil, err
			}
			return &Deref{X: right, LineNo: line, Typ: TypeDyn}, nil
		}
		if x.Operator != "-" && x.Operator != "!" && x.Operator != "not" {
			return nil, lowerErr(line, "chpp cbe does not support prefix operator: %s", x.Operator)
		}
		right, err := l.lowerExpr(x.Right)
		if err != nil {
			return nil, err
		}
		typ := TypeBool
		if x.Operator == "-" {
			typ = TypeDyn
			if right.ExprType() == TypeInt {
				typ = TypeInt
			} else if right.ExprType() == TypeFloat {
				typ = TypeFloat
			}
		}
		return &Unary{Op: x.Operator, X: right, LineNo: line, Typ: typ}, nil
	case *ast.PostfixExpression:
		return l.lowerIncDecExpr(x.Operand, x.Operator, true, line)
	case *ast.InfixExpression:
		if x.Operator == "<<" || x.Operator == ">>" {
			return l.lowerStreamExpr(x, line)
		}
		switch x.Operator {
		case "+", "-", "*", "/", "%", "<", "<=", ">", ">=", "==", "!=", "&&", "||", "and", "or":
		default:
			return nil, lowerErr(line, "chpp cbe does not support operator: %s", x.Operator)
		}
		left, err := l.lowerExpr(x.Left)
		if err != nil {
			return nil, err
		}
		right, err := l.lowerExpr(x.Right)
		if err != nil {
			return nil, err
		}
		return &Binary{Op: x.Operator, L: left, R: right, LineNo: line, Typ: binaryType(x.Operator, left.ExprType(), right.ExprType())}, nil
	case *ast.CallExpression:
		if callee, ok := x.Function.(*ast.Identifier); ok {
			name := callee.Value
			shadowed := l.scope.lookup(name) != nil
			if _, ok := l.funcs[name]; ok {
				shadowed = true
			}
			if _, ok := cBuiltins[name]; ok {
				shadowed = true
			}
			if !shadowed {
				switch name {
				case "start":
					return l.lowerStartExpr(x, line)
				case "close":
					if len(x.Arguments) != 1 {
						return &CloseExpr{BadArgs: true, LineNo: line, Typ: TypeDyn}, nil
					}
					arg, err := l.lowerExpr(x.Arguments[0])
					if err != nil {
						return nil, err
					}
					return &CloseExpr{Arg: arg, LineNo: line, Typ: TypeDyn}, nil
				case "startTime":
					if len(x.Arguments) > 1 {
						return &StartTimeExpr{BadArity: true, LineNo: line, Typ: TypeDyn}, nil
					}
					args := make([]Expr, 0, len(x.Arguments))
					for _, a := range x.Arguments {
						v, err := l.lowerExpr(a)
						if err != nil {
							return nil, err
						}
						args = append(args, v)
					}
					return &StartTimeExpr{Args: args, LineNo: line, Typ: TypeDyn}, nil
				case "prints":
					args := make([]Expr, 0, len(x.Arguments))
					for _, a := range x.Arguments {
						v, err := l.lowerExpr(a)
						if err != nil {
							return nil, err
						}
						args = append(args, v)
					}
					return &TaskPrintExpr{Args: args, LineNo: line, Typ: TypeDyn}, nil
				}
			}
		}
		if x.Alternative != nil {
			return nil, lowerErr(line, "chpp cbe does not support an else branch after a call")
		}
		args := make([]Expr, 0, len(x.Arguments))
		for _, a := range x.Arguments {
			v, err := l.lowerExpr(a)
			if err != nil {
				return nil, err
			}
			args = append(args, v)
		}
		if callee, ok := x.Function.(*ast.Identifier); ok {
			name := callee.Value
			// Interpreter special forms evaluated before normal variable /
			// function / builtin lookup.
			if name == "withSnapshot" {
				return &WithSnapshotExpr{Args: args, LineNo: line, Typ: TypeDyn}, nil
			}
			if name == "Timeline" {
				return &TimelineExpr{Args: args, LineNo: line, Typ: TypeDyn}, nil
			}
			if name == "mark" {
				return &MarkCreateExpr{Args: args, Vars: l.currentEnvVars(), Funcs: l.currentEnvFuncs(), LineNo: line, Typ: TypeDyn}, nil
			}
			if name == "restore" {
				return &RestoreExpr{Args: args, Vars: l.currentEnvVars(), LineNo: line, Typ: TypeDyn}, nil
			}
			if name == "diff" {
				return &DiffExpr{Args: args, Vars: l.currentEnvVars(), Funcs: l.currentEnvFuncs(), LineNo: line, Typ: TypeDyn}, nil
			}
			// 当前运行时环境有带参数类型标注的命名函数时（顶层或函数/闭包/方法/
			// 循环体/catch 环境），解释器先查当前 env 的 overloads 表，再按实参类型
			// 分派；未匹配时回退普通绑定。表为空时按普通调用路径解析 callee 后求值实参。
			if l.overloads != nil && l.overloads[name] {
				if v := l.scope.lookup(name); v != nil {
					fn := l.funcs[name]
					var gate *Var
					if fn != nil {
						gate = l.typedGates[fn]
					}
					return &Call{Name: name, Fn: fn, Gate: gate, OverloadVar: v, Args: args, LineNo: line, Typ: TypeDyn}, nil
				}
			}
			// Variables (including local named functions) shadow top-level
			// function declarations, matching the interpreter's environment
			// lookup order.
			if v := l.scope.lookup(name); v != nil {
				if v.Implicit && isCBuiltinName(name) {
					return &Call{Name: "", Callee: &ShadowedIdent{Name: name, Var: v, LineNo: lineOfExpr(callee), Typ: v.Typ}, Args: args, LineNo: line, Typ: TypeDyn}, nil
				}
				if v.Implicit && isGlobalHofName(name) {
					return &Call{Name: name, Callee: &Ident{Var: v, LineNo: lineOfExpr(callee), Typ: v.Typ}, HofVar: v, Args: args, LineNo: line, Typ: TypeDyn}, nil
				}
				return &Call{Name: name, Callee: &Ident{Var: v, LineNo: lineOfExpr(callee), Typ: v.Typ}, Args: args, LineNo: line, Typ: TypeDyn}, nil
			}
			if fn, ok := l.funcs[name]; ok {
				return &Call{Name: name, Fn: fn, Gate: l.typedGates[fn], Args: args, LineNo: line, Typ: TypeDyn}, nil
			}
			if sig, ok := cBuiltins[name]; ok {
				if len(args) < sig.min || (sig.max >= 0 && len(args) > sig.max) {
					if sig.max < 0 {
						return nil, lowerErr(line, "%s requires at least %d arguments", name, sig.min)
					}
					if sig.min == sig.max {
						return nil, lowerErr(line, "%s requires %d arguments", name, sig.min)
					}
					return nil, lowerErr(line, "%s requires %d-%d arguments", name, sig.min, sig.max)
				}
				return &Call{Name: name, Args: args, LineNo: line, Typ: sig.ret}, nil
			}
			// 解释器的全局数组高阶函数与 sort 是调用点拦截的特殊形式（不是 builtins 表成员），
			// 只有在没有同名用户绑定/函数时才生效；参数个数/类型错误在运行时检查并可被 catch。
			if isGlobalHofName(name) {
				return &Call{Name: name, Args: args, LineNo: line, Typ: TypeDyn}, nil
			}
			// 解释器在运行期对未知函数名报 identifier not found（可 catch）。
			return &Call{Name: "", Callee: &UnknownIdent{Name: name, ThisVar: l.thisVar, LineNo: lineOfExpr(callee), Typ: TypeDyn},
				Args: args, LineNo: line, Typ: TypeDyn}, nil
		}
		fnExpr, err := l.lowerExpr(x.Function)
		if err != nil {
			return nil, err
		}
		return &Call{Name: "", Callee: fnExpr, Args: args, LineNo: line, Typ: TypeDyn}, nil
	case *ast.AssignExpression:
		postfix := l.postfixPending
		l.postfixPending = false
		compound := ""
		switch x.Token.Literal {
		case "=":
		case "+=":
			compound = "+"
		case "-=":
			compound = "-"
		case "*=":
			compound = "*"
		case "/=":
			compound = "/"
		case "%=":
			compound = "%"
		default:
			return nil, lowerErr(line, "chpp cbe does not support compound assignment: %s", x.Token.Literal)
		}
		switch target := x.Left.(type) {
		case *ast.PrefixExpression:
			if target.Operator != "*" {
				return nil, lowerErr(line, "chpp cbe supports assignment only to variables, array indices, properties, and pointer dereferences")
			}
			val, err := l.lowerExpr(x.Value)
			if err != nil {
				return nil, err
			}
			ptr, err := l.lowerExpr(target.Right)
			if err != nil {
				return nil, err
			}
			if compound != "" {
				return &PointerCompoundAssign{Ptr: ptr, Op: compound, Value: val, LineNo: line, Typ: TypeDyn, Postfix: postfix}, nil
			}
			return &PointerAssign{Ptr: ptr, Value: val, LineNo: line, Typ: val.ExprType()}, nil
		case *ast.Identifier:
			v := l.scope.lookup(target.Value)
			if v == nil {
				if _, isFn := l.funcs[target.Value]; isFn {
					return nil, lowerErr(line, "chpp cbe does not support assigning to a function: %s", target.Value)
				}
				// 解释器先求值右侧再查找/创建目标；先降低 RHS，使 `len = len([1])`
				// 里的 len 仍解析为内置函数，然后才登记隐式变量。
			}
			val, err := l.lowerExpr(x.Value)
			if err != nil {
				return nil, err
			}
			if v == nil {
				v = l.newImplicitVar(target.Value)
			}
			if compound != "" {
				return &CompoundAssign{Var: v, Op: compound, Value: val, LineNo: line, Typ: TypeDyn, Postfix: postfix}, nil
			}
			return &Assign{Var: v, Value: val, LineNo: line, Typ: val.ExprType()}, nil
		case *ast.IndexExpression:
			// 对齐解释器 evalAssignTarget：切片赋值按 Index（下界）当普通下标赋值，
			// Upper 不求值也不使用（a[:] = x 的下标为 nil，运行时按下标类型报错）。
			base, err := l.lowerExpr(target.Left)
			if err != nil {
				return nil, err
			}
			var idx Expr
			if target.Index != nil {
				idx, err = l.lowerExpr(target.Index)
				if err != nil {
					return nil, err
				}
			} else {
				idx = &NilLit{LineNo: line}
			}
			val, err := l.lowerExpr(x.Value)
			if err != nil {
				return nil, err
			}
			if compound != "" {
				return &IndexCompoundAssign{Left: base, Index: idx, Op: compound, Value: val, LineNo: line, Typ: TypeDyn, Postfix: postfix}, nil
			}
			return &IndexAssign{Left: base, Index: idx, Value: val, LineNo: line, Typ: val.ExprType()}, nil
		case *ast.PropertyExpression:
			if _, isSuper := target.Object.(*ast.SuperExpression); isSuper {
				val, err := l.lowerExpr(x.Value)
				if err != nil {
					return nil, err
				}
				typ := TypeDyn
				if compound == "" {
					typ = val.ExprType()
				}
				return &SuperAssign{
					ThisVar:  l.thisVar,
					SuperVar: l.superVar,
					Name:     target.Property,
					Value:    val,
					Op:       compound,
					LineNo:   line,
					Typ:      typ,
				}, nil
			}
			obj, err := l.lowerExpr(target.Object)
			if err != nil {
				return nil, err
			}
			val, err := l.lowerExpr(x.Value)
			if err != nil {
				return nil, err
			}
			if compound != "" {
				return &PropertyCompoundAssign{Obj: obj, Name: target.Property, Op: compound, Value: val, LineNo: line, Typ: TypeDyn, Postfix: postfix}, nil
			}
			return &PropertyAssign{Obj: obj, Name: target.Property, Value: val, LineNo: line, Typ: val.ExprType()}, nil
		default:
			return nil, lowerErr(line, "chpp cbe supports assignment only to variables, array indices, and properties")
		}
	case *ast.FunctionLiteral:
		if x.Name != "" {
			return l.lowerNamedFuncExpr(x, line)
		}
		return l.lowerFunctionLit(x)
	case *ast.IfExpression, *ast.WhileExpression, *ast.ForExpression:
		return nil, lowerErr(line, "chpp cbe does not support control flow as expressions")
	case *ast.ArrayLiteral:
		elems := make([]Expr, 0, len(x.Elements))
		for _, el := range x.Elements {
			v, err := l.lowerExpr(el)
			if err != nil {
				return nil, err
			}
			elems = append(elems, v)
		}
		return &ArrayLit{Elems: elems, LineNo: line}, nil
	case *ast.HashLiteral:
		type astPair struct {
			k, v ast.Expression
		}
		raw := make([]astPair, 0, len(x.Pairs))
		for k, v := range x.Pairs {
			raw = append(raw, astPair{k, v})
		}
		// AST 的 Pairs 是 map；按行号与键的打印形式排序，保证生成的 C 源码稳定。
		sort.SliceStable(raw, func(i, j int) bool {
			li, lj := lineOfExpr(raw[i].k), lineOfExpr(raw[j].k)
			if li != lj {
				return li < lj
			}
			return raw[i].k.String() < raw[j].k.String()
		})
		pairs := make([]HashPair, 0, len(raw))
		for _, p := range raw {
			ke, err := l.lowerExpr(p.k)
			if err != nil {
				return nil, err
			}
			ve, err := l.lowerExpr(p.v)
			if err != nil {
				return nil, err
			}
			pairs = append(pairs, HashPair{Key: ke, Value: ve})
		}
		return &HashLit{Pairs: pairs, LineNo: line}, nil
	case *ast.IndexExpression:
		if x.IsSlice {
			base, err := l.lowerExpr(x.Left)
			if err != nil {
				return nil, err
			}
			var low, high Expr
			if x.Index != nil {
				low, err = l.lowerExpr(x.Index)
				if err != nil {
					return nil, err
				}
			}
			if x.Upper != nil {
				high, err = l.lowerExpr(x.Upper)
				if err != nil {
					return nil, err
				}
			}
			return &Index{Left: base, Index: low, Upper: high, IsSlice: true, LineNo: line, Typ: TypeDyn}, nil
		}
		if x.Index == nil {
			return nil, lowerErr(line, "chpp cbe does not support indexing without an index")
		}
		base, err := l.lowerExpr(x.Left)
		if err != nil {
			return nil, err
		}
		idx, err := l.lowerExpr(x.Index)
		if err != nil {
			return nil, err
		}
		return &Index{Left: base, Index: idx, LineNo: line, Typ: TypeDyn}, nil
	case *ast.MethodCallExpression:
		if _, isSuper := x.Object.(*ast.SuperExpression); isSuper {
			if l.thisVar == nil || l.superVar == nil {
				return &ErrorExpr{Message: "'super' used outside of method", LineNo: line, Typ: TypeDyn}, nil
			}
			args := make([]Expr, 0, len(x.Arguments))
			for _, a := range x.Arguments {
				v, err := l.lowerExpr(a)
				if err != nil {
					return nil, err
				}
				args = append(args, v)
			}
			callee := &SuperGet{ThisVar: l.thisVar, SuperVar: l.superVar, Name: x.Method, LineNo: line, Typ: TypeDyn}
			return &Call{Name: "super." + x.Method, Callee: callee, Args: args, LineNo: line, Typ: TypeDyn}, nil
		}
		// Interpreter special forms on variable references: x.rollback() works
		// for every variable, and traveller variables additionally expose
		// history()/at(n)/changes()/step()/reset(). Arguments are evaluated
		// even for methods that ignore them.
		if id, ok := x.Object.(*ast.Identifier); ok {
			if v := l.scope.lookup(id.Value); v != nil {
				special := x.Method == "rollback"
				if v.Traveller {
					switch x.Method {
					case "history", "at", "changes", "step", "reset":
						special = true
					}
				}
				if special {
					args := make([]Expr, 0, len(x.Arguments))
					for _, a := range x.Arguments {
						av, err := l.lowerExpr(a)
						if err != nil {
							return nil, err
						}
						args = append(args, av)
					}
					return &CellMethodCall{Var: v, Method: x.Method, Args: args, LineNo: line, Typ: TypeDyn}, nil
				}
			}
		}
		obj, err := l.lowerExpr(x.Object)
		if err != nil {
			return nil, err
		}
		args := make([]Expr, 0, len(x.Arguments))
		for _, a := range x.Arguments {
			v, err := l.lowerExpr(a)
			if err != nil {
				return nil, err
			}
			args = append(args, v)
		}
		return &MethodCall{Obj: obj, Method: x.Method, Args: args, LineNo: line, Typ: methodResultType(x.Method)}, nil
	case *ast.PropertyExpression:
		if _, isSuper := x.Object.(*ast.SuperExpression); isSuper {
			if l.thisVar == nil || l.superVar == nil {
				return &ErrorExpr{Message: "'super' used outside of method", LineNo: line, Typ: TypeDyn}, nil
			}
			return &SuperGet{ThisVar: l.thisVar, SuperVar: l.superVar, Name: x.Property, LineNo: line, Typ: TypeDyn}, nil
		}
		if id, ok := x.Object.(*ast.Identifier); ok {
			if v := l.scope.lookup(id.Value); v != nil && v.Traveller {
				switch x.Property {
				case "current", "value", "history", "changes", "step":
					return &CellProperty{Var: v, Name: x.Property, LineNo: line, Typ: TypeDyn}, nil
				}
			}
		}
		obj, err := l.lowerExpr(x.Object)
		if err != nil {
			return nil, err
		}
		return &Property{Obj: obj, Name: x.Property, LineNo: line, Typ: TypeDyn}, nil
	case *ast.ClassLiteral:
		st, err := l.lowerClassDecl(x)
		if err != nil {
			return nil, err
		}
		decl, ok := st.(*LetStmt)
		if !ok {
			return nil, lowerErr(line, "chpp cbe internal error: class lowering did not produce a declaration")
		}
		// 表达式位置 class 求值后 env.Define 名字并返回类对象（对齐 evalClassLiteral）。
		return &Assign{Var: decl.Var, Value: decl.Value, LineNo: line, Typ: TypeDyn, Define: true}, nil
	case *ast.InterfaceLiteral:
		st, err := l.lowerInterfaceDecl(x)
		if err != nil {
			return nil, err
		}
		decl, ok := st.(*LetStmt)
		if !ok {
			return nil, lowerErr(line, "chpp cbe internal error: interface lowering did not produce a declaration")
		}
		// 表达式位置 interface 求值后 env.Define 名字并返回接口对象（对齐 evalInterfaceLiteral）。
		return &Assign{Var: decl.Var, Value: decl.Value, LineNo: line, Typ: TypeDyn, Define: true}, nil
	case *ast.NewExpression:
		cls, err := l.lowerExpr(x.Class)
		if err != nil {
			return nil, err
		}
		args := make([]Expr, 0, len(x.Arguments))
		for _, a := range x.Arguments {
			v, err := l.lowerExpr(a)
			if err != nil {
				return nil, err
			}
			args = append(args, v)
		}
		typeArgs := append([]string(nil), x.TypeArgs...)
		return &NewExpr{Class: cls, Args: args, TypeArgs: typeArgs, LineNo: line, Typ: TypeDyn}, nil
	case *ast.ThisExpression:
		if l.thisVar == nil {
			return &ErrorExpr{Message: "'this' used outside of method", LineNo: line, Typ: TypeDyn}, nil
		}
		return &Ident{Var: l.thisVar, LineNo: line, Typ: l.thisVar.Typ}, nil
	case *ast.SuperExpression:
		return &ErrorExpr{Message: "'super' must be followed by a method/property access", LineNo: line, Typ: TypeDyn}, nil
	case *ast.MatchExpression:
		return l.lowerMatch(x)
	default:
		return nil, lowerErr(line, "chpp cbe does not support this expression: %T", e)
	}
}

// lowerSyntheticFunction lowers a synthetic zero-argument function literal.
// ret != nil makes the body a single return of ret; otherwise stmts are used
// as the body (used for per-task else blocks).
func (l *lowerer) lowerSyntheticFunction(stmts []ast.Statement, ret ast.Expression, line int) (Expr, error) {
	body := &ast.BlockStatement{}
	if ret != nil {
		body.Statements = []ast.Statement{&ast.ReturnStatement{ReturnValue: ret}}
	} else {
		body.Statements = stmts
	}
	fl := &ast.FunctionLiteral{Token: token.Token{Literal: "fn"}, Body: body}
	return l.lowerFunctionLit(fl)
}

func (l *lowerer) lowerStartExpr(x *ast.CallExpression, line int) (Expr, error) {
	out := &StartExpr{LineNo: line, Typ: TypeDyn}
	for _, a := range x.Arguments {
		task := StartTask{LineNo: lineOfExpr(a)}
		if call, ok := a.(*ast.CallExpression); ok {
			task.IsCall = true
			if id, ok := call.Function.(*ast.Identifier); ok && id.Value == "start" {
				task.Nested = true
				out.Tasks = append(out.Tasks, task)
				continue
			}
			callCopy := *call
			callCopy.Alternative = nil
			fnExpr, err := l.lowerSyntheticFunction(nil, &callCopy, lineOfExpr(a))
			if err != nil {
				return nil, err
			}
			task.Fn = fnExpr
			if call.Alternative != nil {
				elseExpr, err := l.lowerSyntheticFunction(call.Alternative.Statements, nil, lineOfExpr(a))
				if err != nil {
					return nil, err
				}
				task.Else = elseExpr
			}
			if id, ok := call.Function.(*ast.Identifier); ok {
				if v := l.scope.lookup(id.Value); v == nil {
					if _, isFn := l.funcs[id.Value]; isFn {
						named, err := l.lowerExpr(id)
						if err != nil {
							return nil, err
						}
						task.Named = named
					}
				} else if !v.Implicit || l.funcs[id.Value] != nil {
					named, err := l.lowerExpr(id)
					if err != nil {
						return nil, err
					}
					task.Named = named
				}
			}
		} else {
			fn, err := l.lowerExpr(a)
			if err != nil {
				return nil, err
			}
			task.Fn = fn
		}
		out.Tasks = append(out.Tasks, task)
	}
	if x.Alternative != nil {
		elseStmts, err := l.lowerBlockSameScope(x.Alternative)
		if err != nil {
			return nil, err
		}
		out.Else = elseStmts
	}
	return out, nil
}

func (l *lowerer) lowerFunctionLit(x *ast.FunctionLiteral) (Expr, error) {
	line := lineOfExpr(x)
	if err := validateTypeHint(x.ReturnType, line); err != nil {
		return nil, err
	}
	l.anonSeq++
	name := fmt.Sprintf("$anon%d", l.anonSeq)
	lit := &FunctionLit{Name: name, ClosureName: x.Name, LineNo: line}
	lit.EnvID = l.newEnvID()
	lit.ReturnType = x.ReturnType

	oldFn := l.curFn
	oldTop := l.inTop
	oldLoop := l.loopDepth
	oldMatchDepth := l.matchDepth
	oldMatchBases := l.matchLoopBases
	oldModuleTop := l.moduleTop
	oldScope := l.scope
	oldEnv := l.envID
	oldOverloads := l.overloads
	defer func() {
		l.curFn = oldFn
		l.inTop = oldTop
		l.loopDepth = oldLoop
		l.matchDepth = oldMatchDepth
		l.matchLoopBases = oldMatchBases
		l.moduleTop = oldModuleTop
		l.scope = oldScope
		l.envID = oldEnv
		l.overloads = oldOverloads
	}()
	l.curFn = &Function{Name: name}
	l.inTop = false
	l.loopDepth = 0
	l.matchDepth = 0
	l.matchLoopBases = nil
	l.moduleTop = false
	l.scope = newScope(oldScope)
	l.envID = lit.EnvID
	var ovStmts []ast.Statement
	if x.Body != nil {
		ovStmts = append(ovStmts, x.Body.Statements...)
	}
	if x.Alternative != nil {
		ovStmts = append(ovStmts, x.Alternative.Statements...)
	}
	l.overloads = scanOverloadNames(ovStmts)

	seen := map[string]bool{}
	for _, p := range x.Parameters {
		if p == nil || p.Value == "" {
			return nil, lowerErr(line, "chpp cbe does not support an empty parameter name")
		}
		if err := validateTypeHint(p.TypeHint, lineOfExpr(p)); err != nil {
			return nil, err
		}
		if seen[p.Value] {
			return nil, lowerErr(lineOfExpr(p), "chpp cbe does not support duplicate parameter name: %s", p.Value)
		}
		seen[p.Value] = true
		pv := l.newVar(p.Value, false, false, name, TypeDyn)
		pv.TypeHint = p.TypeHint
		lit.Params = append(lit.Params, pv)
		l.scope.vars[p.Value] = pv
	}
	if x.Body != nil {
		if x.Alternative != nil {
			all := make([]ast.Statement, 0, len(x.Body.Statements)+len(x.Alternative.Statements))
			all = append(all, x.Body.Statements...)
			all = append(all, x.Alternative.Statements...)
			l.predeclareLocalFuncs(all)
		} else {
			l.predeclareLocalFuncs(x.Body.Statements)
		}
		l.predeclareImplicits(x.Body.Statements)
		for _, st := range x.Body.Statements {
			s, err := l.lowerStmt(st)
			if err != nil {
				return nil, err
			}
			if s != nil {
				lit.Body = append(lit.Body, s)
			}
		}
	}
	if x.Alternative != nil {
		l.predeclareImplicits(x.Alternative.Statements)
		for _, st := range x.Alternative.Statements {
			s, err := l.lowerStmt(st)
			if err != nil {
				return nil, err
			}
			if s != nil {
				lit.Alternative = append(lit.Alternative, s)
			}
		}
	}
	lit.Captures = collectLitCaptures(lit)
	l.prog.Lits = append(l.prog.Lits, lit)
	return lit, nil
}

// lowerMatchParts lowers the value and all case conditions before any case
// body, so declarations in one branch are not visible in later conditions.
func (l *lowerer) lowerMatchParts(x *ast.MatchExpression) (Expr, []*MatchCase, []*ast.MatchCase, error) {
	line := lineOfExpr(x)
	value, err := l.lowerExpr(x.Value)
	if err != nil {
		return nil, nil, nil, err
	}
	cases := make([]*MatchCase, 0, len(x.Cases))
	raw := make([]*ast.MatchCase, 0, len(x.Cases))
	for _, c := range x.Cases {
		if c == nil || c.Condition == nil || c.Body == nil {
			return nil, nil, nil, lowerErr(line, "match case requires a condition or block")
		}
		cond, cerr := l.lowerExpr(c.Condition)
		if cerr != nil {
			return nil, nil, nil, cerr
		}
		cases = append(cases, &MatchCase{Cond: cond})
		raw = append(raw, c)
	}
	return value, cases, raw, nil
}

// lowerMatchStmt lowers a match in statement position; escape statements are
// allowed and become real C return/break/continue (the interpreter behaves the
// same for statement-position match without wrapping them in value objects).
func (l *lowerer) lowerMatchStmt(x *ast.MatchExpression) (Stmt, error) {
	line := lineOfExpr(x)
	value, cases, raw, err := l.lowerMatchParts(x)
	if err != nil {
		return nil, err
	}
	m := &MatchStmt{Value: value, Cases: cases, LineNo: line}
	for i, c := range raw {
		body, berr := l.lowerBlockSameScope(c.Body)
		if berr != nil {
			return nil, berr
		}
		m.Cases[i].Body = body
	}
	if x.Default != nil {
		def, derr := l.lowerBlockSameScope(x.Default)
		if derr != nil {
			return nil, derr
		}
		m.Default = def
	}
	return m, nil
}

func (l *lowerer) lowerMatch(x *ast.MatchExpression) (Expr, error) {
	line := lineOfExpr(x)
	value, cases, raw, err := l.lowerMatchParts(x)
	if err != nil {
		return nil, err
	}
	m := &MatchExpr{Value: value, Cases: cases, LineNo: line, Typ: TypeDyn}
	l.matchDepth++
	l.matchLoopBases = append(l.matchLoopBases, l.loopDepth)
	defer func() {
		l.matchDepth--
		l.matchLoopBases = l.matchLoopBases[:len(l.matchLoopBases)-1]
	}()
	for i, c := range raw {
		body, berr := l.lowerBlockSameScope(c.Body)
		if berr != nil {
			return nil, berr
		}
		m.Cases[i].Body = body
	}
	if x.Default != nil {
		def, derr := l.lowerBlockSameScope(x.Default)
		if derr != nil {
			return nil, derr
		}
		m.Default = def
	}
	return m, nil
}

func (l *lowerer) lowerClassDecl(cl *ast.ClassLiteral) (Stmt, error) {
	line := lineOfExpr(cl)
	if cl.Name == nil || cl.Name.Value == "" {
		return nil, lowerErr(line, "class requires a name")
	}
	name := cl.Name.Value
	var superExpr Expr
	if cl.SuperClass != nil {
		s, err := l.lowerExpr(cl.SuperClass)
		if err != nil {
			return nil, err
		}
		superExpr = s
	}
	classVar := l.scope.vars[name]
	if classVar == nil {
		global := l.curFn == nil && l.scope == l.global
		owner := ""
		if l.curFn != nil {
			owner = l.curFn.Name
		}
		classVar = l.newVar(name, false, global, owner, TypeDyn)
	}
	typeParams := append([]string(nil), cl.TypeParams...)
	seenTypeParam := map[string]bool{}
	for _, tp := range typeParams {
		if tp == "" {
			return nil, lowerErr(line, "generic class type parameter name cannot be empty: %s", name)
		}
		if seenTypeParam[tp] {
			return nil, lowerErr(line, "duplicate generic class type parameter: %s %s", name, tp)
		}
		seenTypeParam[tp] = true
	}

	// 属性初始化表达式在类名绑定之前解析（与解释器 evalClassLiteral 一致）。
	propNames := make([]string, 0, len(cl.Properties))
	for pn := range cl.Properties {
		propNames = append(propNames, pn)
	}
	sort.Strings(propNames)
	props := make([]ClassProperty, 0, len(propNames))
	for _, pn := range propNames {
		val, err := l.lowerExpr(cl.Properties[pn])
		if err != nil {
			return nil, err
		}
		props = append(props, ClassProperty{Name: pn, Value: val})
	}
	ifaces := make([]InterfaceRef, 0, len(cl.Interfaces))
	for _, id := range cl.Interfaces {
		if id == nil || id.Value == "" {
			return nil, lowerErr(line, "implements requires an interface name: %s", name)
		}
		ref := InterfaceRef{Name: id.Value}
		if v := l.scope.lookup(id.Value); v != nil {
			ref.Value = &Ident{Var: v, LineNo: id.Token.Line, Typ: v.Typ}
		} else if fn, ok := l.funcs[id.Value]; ok {
			ref.Value = &FuncRef{Func: fn, LineNo: id.Token.Line, Gate: l.typedGates[fn]}
		}
		ifaces = append(ifaces, ref)
	}

	l.scope.vars[name] = classVar
	methodNames := make([]string, 0, len(cl.Methods))
	for mn := range cl.Methods {
		methodNames = append(methodNames, mn)
	}
	sort.Strings(methodNames)
	methods := make([]MethodDef, 0, len(methodNames))
	for _, mn := range methodNames {
		fnAST := cl.Methods[mn]
		if fnAST == nil {
			return nil, lowerErr(line, "failed to parse method %s", mn)
		}
		lit, err := l.lowerMethodLit(mn, fnAST)
		if err != nil {
			return nil, err
		}
		methods = append(methods, MethodDef{Name: mn, Lit: lit})
	}
	return &LetStmt{Var: classVar, Value: &ClassLit{Name: name, Super: superExpr, Interfaces: ifaces, TypeParams: typeParams, Properties: props, Methods: methods, LineNo: line}, LineNo: line}, nil
}

func (l *lowerer) lowerInterfaceDecl(il *ast.InterfaceLiteral) (Stmt, error) {
	line := il.Token.Line
	if il.Name == nil || il.Name.Value == "" {
		return nil, lowerErr(line, "interface requires a name")
	}
	name := il.Name.Value
	v := l.scope.vars[name]
	if v == nil {
		global := l.curFn == nil && l.scope == l.global
		owner := ""
		if l.curFn != nil {
			owner = l.curFn.Name
		}
		v = l.newVar(name, false, global, owner, TypeDyn)
		l.scope.vars[name] = v
	}
	methods := make([]string, 0, len(il.Methods))
	for _, m := range il.Methods {
		if m == nil || m.Name == "" {
			return nil, lowerErr(line, "interface method requires a name: %s", name)
		}
		methods = append(methods, m.Name)
	}
	parents := make([]Expr, 0, len(il.Extends))
	for _, ext := range il.Extends {
		parent, err := l.lowerExpr(ext)
		if err != nil {
			return nil, err
		}
		parents = append(parents, parent)
	}
	return &LetStmt{Var: v, Value: &InterfaceLit{Name: name, Parents: parents, Methods: methods, LineNo: line}, LineNo: line}, nil
}

func (l *lowerer) lowerMethodLit(methodName string, x *ast.FunctionLiteral) (*FunctionLit, error) {
	line := lineOfExpr(x)
	if err := validateTypeHint(x.ReturnType, line); err != nil {
		return nil, err
	}
	l.anonSeq++
	name := fmt.Sprintf("$method%d", l.anonSeq)
	lit := &FunctionLit{Name: name, LineNo: line}
	lit.EnvID = l.newEnvID()
	lit.ReturnType = x.ReturnType

	oldFn := l.curFn
	oldTop := l.inTop
	oldLoop := l.loopDepth
	oldMatchDepth := l.matchDepth
	oldMatchBases := l.matchLoopBases
	oldModuleTop := l.moduleTop
	oldScope := l.scope
	oldEnv := l.envID
	oldThis := l.thisVar
	oldSuper := l.superVar
	defer func() {
		l.curFn = oldFn
		l.inTop = oldTop
		l.loopDepth = oldLoop
		l.matchDepth = oldMatchDepth
		l.matchLoopBases = oldMatchBases
		l.moduleTop = oldModuleTop
		l.scope = oldScope
		l.envID = oldEnv
		l.thisVar = oldThis
		l.superVar = oldSuper
	}()
	l.curFn = &Function{Name: name}
	l.inTop = false
	l.loopDepth = 0
	l.matchDepth = 0
	l.matchLoopBases = nil
	l.moduleTop = false
	l.scope = newScope(oldScope)
	l.envID = lit.EnvID

	thisVar := l.newVar("this", false, false, name, TypeDyn)
	lit.ThisVar = thisVar
	l.thisVar = thisVar
	superVar := l.newVar("super", false, false, name, TypeDyn)
	lit.SuperVar = superVar
	l.superVar = superVar

	seen := map[string]bool{}
	for _, p := range x.Parameters {
		if p == nil || p.Value == "" {
			return nil, lowerErr(line, "chpp cbe does not support an empty parameter name")
		}
		if err := validateTypeHint(p.TypeHint, lineOfExpr(p)); err != nil {
			return nil, err
		}
		if seen[p.Value] {
			return nil, lowerErr(lineOfExpr(p), "chpp cbe does not support duplicate parameter name: %s", p.Value)
		}
		seen[p.Value] = true
		pv := l.newVar(p.Value, false, false, name, TypeDyn)
		pv.TypeHint = p.TypeHint
		lit.Params = append(lit.Params, pv)
		l.scope.vars[p.Value] = pv
	}
	if x.Body != nil {
		for _, st := range x.Body.Statements {
			s, err := l.lowerStmt(st)
			if err != nil {
				return nil, err
			}
			if s != nil {
				lit.Body = append(lit.Body, s)
			}
		}
	}
	if x.Alternative != nil {
		for _, st := range x.Alternative.Statements {
			s, err := l.lowerStmt(st)
			if err != nil {
				return nil, err
			}
			if s != nil {
				lit.Alternative = append(lit.Alternative, s)
			}
		}
	}
	lit.Captures = collectLitCaptures(lit)
	l.prog.Lits = append(l.prog.Lits, lit)
	return lit, nil
}

// cMethods maps supported built-in method names to min/max argument counts
// (max == -1 means variadic). Runtime dispatch validates the receiver type.
var cMethods = map[string][2]int{
	"length":   {0, 0},
	"upper":    {0, 0},
	"lower":    {0, 0},
	"trim":     {0, 0},
	"contains": {1, 1},
	"indexOf":  {1, 2},
	"split":    {0, 1},
	"replace":  {2, 2},
	"slice":    {0, 2},
	"concat":   {0, -1},
	"reverse":  {0, 0},
	"join":     {0, 1},
	"push":     {0, -1},
	"pop":      {0, 0},
	"shift":    {0, 0},
	"unshift":  {0, -1},
	"insert":   {2, 2},
	"removeAt": {1, 1},
	"clear":    {0, 0},
	"keys":     {0, 0},
	"values":   {0, 0},
	"has":      {1, 1},
	"remove":   {1, 1},
	"get":      {1, 2},
	"map":      {1, -1},
	"filter":   {1, -1},
	"forEach":  {1, -1},
	"reduce":   {1, -1},
	"find":     {1, -1},
}

func methodResultType(name string) Type {
	switch name {
	case "length", "indexOf":
		return TypeInt
	case "contains", "has":
		return TypeBool
	case "upper", "lower", "trim", "join", "replace":
		return TypeString
	case "split", "keys", "values", "map", "filter":
		return TypeArray
	}
	return TypeDyn
}

func binaryType(op string, l, r Type) Type {
	switch op {
	case "&&", "and", "||", "or", "==", "!=", "<", "<=", ">", ">=":
		return TypeBool
	case "+":
		if l == TypeString && r == TypeString {
			return TypeString
		}
		if (l == TypeString && r.IsNumeric()) || (l.IsNumeric() && r == TypeString) {
			return TypeString
		}
		if l == TypeBool && r == TypeBool {
			return TypeInt
		}
		if l == TypeInt && r == TypeInt {
			return TypeInt
		}
		if l.IsNumeric() && r.IsNumeric() {
			return TypeFloat
		}
	case "-":
		if l == TypeInt && r == TypeInt {
			return TypeInt
		}
		if l.IsNumeric() && r.IsNumeric() {
			return TypeFloat
		}
	case "*":
		if (l == TypeString && r == TypeInt) || (l == TypeInt && r == TypeString) {
			return TypeString
		}
		if l == TypeBool && r == TypeBool {
			return TypeInt
		}
		if l == TypeInt && r == TypeInt {
			return TypeInt
		}
		if l.IsNumeric() && r.IsNumeric() {
			return TypeFloat
		}
	case "/", "%":
		if l == TypeInt && r == TypeInt {
			return TypeInt
		}
		if l.IsNumeric() && r.IsNumeric() {
			return TypeFloat
		}
	}
	return TypeDyn
}

func lowerErr(line int, format string, args ...any) error {
	return &LowerError{Line: line, Msg: fmt.Sprintf(format, args...)}
}

func validateTypeHint(hint string, line int) error {
	if hint == "" {
		return nil
	}
	switch hint {
	case "big int", "big big int", "long", "long long", "big float", "long double":
		return nil
	}
	if strings.Contains(hint, "*") {
		// Pointer annotations are accepted like the interpreter (checkVarType has
		// no pointer-specific branch, so the runtime type check is permissive).
		return nil
	}
	return nil
}

func lineOfStmt(st ast.Statement) int {
	switch s := st.(type) {
	case *ast.LetStatement:
		return s.Token.Line
	case *ast.ConstStatement:
		return s.Token.Line
	case *ast.ReturnStatement:
		return s.Token.Line
	case *ast.BreakStatement:
		return s.Token.Line
	case *ast.ContinueStatement:
		return s.Token.Line
	case *ast.ThrowStatement:
		return s.Token.Line
	case *ast.TryStatement:
		return s.Token.Line
	case *ast.ExpressionStatement:
		if s.Token.Line > 0 {
			return s.Token.Line
		}
		return lineOfExpr(s.Expression)
	case *ast.ExportStatement:
		return s.Token.Line
	case *ast.ImportStatement:
		return s.Token.Line
	case *ast.BlockStatement:
		return s.Token.Line
	}
	return 0
}

func lineOfExpr(e ast.Expression) int {
	if e == nil {
		return 0
	}
	switch x := e.(type) {
	case *ast.Identifier:
		return x.Token.Line
	case *ast.IntegerLiteral:
		return x.Token.Line
	case *ast.BigIntLiteral:
		return x.Token.Line
	case *ast.FloatLiteral:
		return x.Token.Line
	case *ast.StringLiteral:
		return x.Token.Line
	case *ast.BooleanLiteral:
		return x.Token.Line
	case *ast.NilLiteral:
		return x.Token.Line
	case *ast.PrefixExpression:
		return x.Token.Line
	case *ast.PostfixExpression:
		return x.Token.Line
	case *ast.InfixExpression:
		if x.Token.Line > 0 {
			return x.Token.Line
		}
		return lineOfExpr(x.Left)
	case *ast.CallExpression:
		return x.Token.Line
	case *ast.IndexExpression:
		return x.Token.Line
	case *ast.ArrayLiteral:
		return x.Token.Line
	case *ast.HashLiteral:
		return x.Token.Line
	case *ast.AssignExpression:
		return x.Token.Line
	case *ast.PropertyExpression:
		return x.Token.Line
	case *ast.MethodCallExpression:
		return x.Token.Line
	case *ast.IfExpression:
		return x.Token.Line
	case *ast.WhileExpression:
		return x.Token.Line
	case *ast.ForExpression:
		return x.Token.Line
	case *ast.FunctionLiteral:
		return x.Token.Line
	case *ast.ClassLiteral:
		return x.Token.Line
	case *ast.NewExpression:
		return x.Token.Line
	case *ast.ThisExpression:
		return x.Token.Line
	case *ast.SuperExpression:
		return x.Token.Line
	case *ast.MatchExpression:
		return x.Token.Line
	case *ast.InterfaceLiteral:
		return x.Token.Line
	}
	return 0
}
