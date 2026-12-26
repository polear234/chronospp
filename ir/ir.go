// Package ir defines a small backend-agnostic typed intermediate representation
// for Chronospp. The C backend and future native backends consume this IR; the
// existing Go AOT generator remains the semantic oracle during bring-up.
package ir

import "fmt"

// Type is a conservative static type annotation for an IR expression or variable.
// TypeDyn means the value is dynamically typed at runtime (the interpreter's
// normal model); literal expressions and operations with predictable results
// carry more specific annotations so future backends can emit fast paths.
type Type int

const (
	TypeDyn Type = iota
	TypeNil
	TypeBool
	TypeInt
	TypeFloat
	TypeString
	TypeArray
	TypeHash
)

func (t Type) String() string {
	switch t {
	case TypeNil:
		return "NIL"
	case TypeBool:
		return "BOOLEAN"
	case TypeInt:
		return "INTEGER"
	case TypeFloat:
		return "FLOAT"
	case TypeString:
		return "STRING"
	case TypeArray:
		return "ARRAY"
	case TypeHash:
		return "HASH"
	default:
		return "DYN"
	}
}

func (t Type) IsNumeric() bool { return t == TypeInt || t == TypeFloat }

// Var is a resolved variable slot. IDs are unique across the program; backends
// map IDs to native names, so user-visible names never collide with C keywords.
type Var struct {
	ID         int
	Name       string
	Const      bool
	Global     bool
	Owner      string // enclosing function name; "" for top-level/main
	EnvID      int    // runtime environment binding group (main/function/for-loop body)
	TypeHint   string // declared parameter type (empty = untyped)
	InputType  string // explicit or statically inferred variable type for `inputs >>`
	InferInput bool   // infer variable type from its runtime value for `inputs >>`
	Traveller  bool   // declared with the `traveller` modifier (exposes history/at/... APIs)
	Implicit   bool   // created by assigning to an undeclared identifier; undefined until first assignment
	Typ        Type
}

// Program is a lowered Chronospp program.
type Program struct {
	Stmts []Stmt
	Funcs []*Function
	Lits  []*FunctionLit
	Vars  []*Var
}

// Function is a top-level function definition (function values/closures are not
// represented yet; they will extend the IR in later milestones).
type Function struct {
	Name        string
	Params      []*Var
	Body        []Stmt
	Alternative []Stmt
	Line        int
	EnvID       int
	ReturnType  string
}

type Stmt interface {
	stmtNode()
	Line() int
}

type Expr interface {
	exprNode()
	Line() int
	ExprType() Type
}

// Statements.

type LetStmt struct {
	Var    *Var
	Value  Expr
	LineNo int

	// Declaration-site metadata. A variable may be redeclared in the same
	// scope (the interpreter's env.Set reuses the existing binding), so
	// codegen must not read the latest Var flags for earlier declarations.
	DeclConst      bool
	DeclTraveller  bool
	DeclInputType  string
	DeclInferInput bool
}

func (*LetStmt) stmtNode()   {}
func (s *LetStmt) Line() int { return s.LineNo }

type ExprStmt struct {
	X      Expr
	LineNo int
}

func (*ExprStmt) stmtNode()   {}
func (s *ExprStmt) Line() int { return s.LineNo }

type ThrowStmt struct {
	Value  Expr
	LineNo int
}

func (*ThrowStmt) stmtNode()   {}
func (s *ThrowStmt) Line() int { return s.LineNo }

type TryStmt struct {
	Try        []Stmt
	CatchVar   *Var
	Catch      []Stmt
	CatchEnvID int
	Finally    []Stmt
	LineNo     int
}

func (*TryStmt) stmtNode()   {}
func (s *TryStmt) Line() int { return s.LineNo }

// TransactionStmt is a transaction block: snapshot the current environment's
// variable values before running the body; if the body raises an error, restore
// those values and rethrow. Snap lists the visible non-const variables of the
// current runtime environment at the transaction entry.
type TransactionStmt struct {
	Body   []Stmt
	Snap   []*Var
	LineNo int
}

func (*TransactionStmt) stmtNode()   {}
func (s *TransactionStmt) Line() int { return s.LineNo }

type IfStmt struct {
	Cond   Expr
	Then   []Stmt
	Else   []Stmt
	LineNo int
}

func (*IfStmt) stmtNode()   {}
func (s *IfStmt) Line() int { return s.LineNo }

type WhileStmt struct {
	Cond   Expr
	Body   []Stmt
	Else   []Stmt
	LineNo int
}

func (*WhileStmt) stmtNode()   {}
func (s *WhileStmt) Line() int { return s.LineNo }

// ForRangeStmt is `for Var in range(Start, End, Step)` (End exclusive; default
// start 0, step 1; nil Start/Step mean the defaults).
type ForRangeStmt struct {
	Var    *Var
	Start  Expr
	End    Expr
	Step   Expr
	Body   []Stmt
	Else   []Stmt
	LineNo int
}

func (*ForRangeStmt) stmtNode()   {}
func (s *ForRangeStmt) Line() int { return s.LineNo }

// ForEachStmt is `for Var in Iterable` over arrays/strings (range loops use
// ForRangeStmt for lazy iteration).
type ForEachStmt struct {
	Var      *Var
	Iterable Expr
	Body     []Stmt
	Else     []Stmt
	LineNo   int
}

func (*ForEachStmt) stmtNode()   {}
func (s *ForEachStmt) Line() int { return s.LineNo }

type ReturnStmt struct {
	Value  Expr
	LineNo int
}

func (*ReturnStmt) stmtNode()   {}
func (s *ReturnStmt) Line() int { return s.LineNo }

type BreakStmt struct{ LineNo int }

func (*BreakStmt) stmtNode()   {}
func (s *BreakStmt) Line() int { return s.LineNo }

type ContinueStmt struct{ LineNo int }

func (*ContinueStmt) stmtNode()   {}
func (s *ContinueStmt) Line() int { return s.LineNo }

// Expressions.

type IntLit struct {
	Value  int64
	LineNo int
}

func (*IntLit) exprNode()      {}
func (e *IntLit) Line() int    { return e.LineNo }
func (*IntLit) ExprType() Type { return TypeInt }

type FloatLit struct {
	Value  float64
	LineNo int
}

func (*FloatLit) exprNode()      {}
func (e *FloatLit) Line() int    { return e.LineNo }
func (*FloatLit) ExprType() Type { return TypeFloat }

// BigIntLit is a decimal integer literal that does not fit in int64. The C
// backend constructs an arbitrary precision BIGINT value from Value.
type BigIntLit struct {
	Value  string
	LineNo int
}

func (*BigIntLit) exprNode()      {}
func (e *BigIntLit) Line() int    { return e.LineNo }
func (*BigIntLit) ExprType() Type { return TypeDyn }

type StringLit struct {
	Value  string
	LineNo int
}

func (*StringLit) exprNode()      {}
func (e *StringLit) Line() int    { return e.LineNo }
func (*StringLit) ExprType() Type { return TypeString }

type BoolLit struct {
	Value  bool
	LineNo int
}

func (*BoolLit) exprNode()      {}
func (e *BoolLit) Line() int    { return e.LineNo }
func (*BoolLit) ExprType() Type { return TypeBool }

type NilLit struct {
	LineNo int
}

func (*NilLit) exprNode()      {}
func (e *NilLit) Line() int    { return e.LineNo }
func (*NilLit) ExprType() Type { return TypeNil }

type Ident struct {
	Var    *Var
	LineNo int
	Typ    Type
}

func (*Ident) exprNode()        {}
func (e *Ident) Line() int      { return e.LineNo }
func (e *Ident) ExprType() Type { return e.Typ }

// UnknownIdent is an identifier that has no binding in the static scope. The
// interpreter reports "identifier not found" at runtime (so the error can be
// caught in a try/catch); the C backend emits the same runtime error.
type UnknownIdent struct {
	Name    string
	ThisVar *Var // 所在方法的 this（仅用于对齐解释器 thisMemberHint，可为 nil）
	LineNo  int
	Typ     Type
}

func (*UnknownIdent) exprNode()        {}
func (e *UnknownIdent) Line() int      { return e.LineNo }
func (e *UnknownIdent) ExprType() Type { return e.Typ }

// ShadowedIdent 是被作用域内隐式变量（例如未声明直接赋值 `len = 5`）遮蔽的内置函数名读取：
// 运行时 cell 已定义则取 cell 值，否则回退到全局内置函数值（对齐解释器 env 查找先于 builtins）。
type ShadowedIdent struct {
	Name   string
	Var    *Var
	LineNo int
	Typ    Type
}

func (*ShadowedIdent) exprNode()        {}
func (e *ShadowedIdent) Line() int      { return e.LineNo }
func (e *ShadowedIdent) ExprType() Type { return e.Typ }

// PointerOf creates a pointer to a variable binding. Var is the resolved
// binding when available; Name is kept for runtime error messages and for
// identifiers that are not statically bound (the interpreter reports that the
// variable is not defined yet).
type PointerOf struct {
	Var    *Var
	Name   string
	LineNo int
	Typ    Type
}

func (*PointerOf) exprNode()        {}
func (e *PointerOf) Line() int      { return e.LineNo }
func (e *PointerOf) ExprType() Type { return e.Typ }

// Deref reads through a pointer value (*p).
type Deref struct {
	X      Expr
	LineNo int
	Typ    Type
}

func (*Deref) exprNode()        {}
func (e *Deref) Line() int      { return e.LineNo }
func (e *Deref) ExprType() Type { return e.Typ }

type Unary struct {
	Op     string
	X      Expr
	LineNo int
	Typ    Type
}

func (*Unary) exprNode()        {}
func (e *Unary) Line() int      { return e.LineNo }
func (e *Unary) ExprType() Type { return e.Typ }

type Binary struct {
	Op     string
	L, R   Expr
	LineNo int
	Typ    Type
}

func (*Binary) exprNode()        {}
func (e *Binary) Line() int      { return e.LineNo }
func (e *Binary) ExprType() Type { return e.Typ }

type Call struct {
	Name   string
	Fn     *Function // nil for a builtin
	Gate   *Var      // typed top-level function declaration gate (nil if always available)
	Callee Expr      // non-nil for a dynamic call (function value)
	HofVar *Var      // implicit variable shadowing a global array HOF: call it when defined, else fall back to the HOF
	// OverloadVar 非 nil 时表示顶层带类型函数的调用：先按 gate 判断重载表是否已声明，
	// 再按实参类型分派到 Fn，不匹配时回退普通绑定 cell（OverloadVar）；仅在顶层环境生成。
	OverloadVar *Var
	Args        []Expr
	LineNo      int
	Typ         Type
}

func (*Call) exprNode()        {}
func (e *Call) Line() int      { return e.LineNo }
func (e *Call) ExprType() Type { return e.Typ }

// CellMethodCall handles the history/time-travel methods that the interpreter
// intercepts on a variable reference before any generic method dispatch:
// `x.rollback()` for ordinary variables, plus `history()/at(n)/changes()/step()/reset()`
// on traveller variables. Var is the cell; arguments are evaluated before the
// runtime helper validates them, matching the interpreter.
type CellMethodCall struct {
	Var    *Var
	Method string
	Args   []Expr
	LineNo int
	Typ    Type
}

func (*CellMethodCall) exprNode()        {}
func (e *CellMethodCall) Line() int      { return e.LineNo }
func (e *CellMethodCall) ExprType() Type { return e.Typ }

// CellProperty reads a traveller introspection property (current/value/history/
// changes/step) directly from the variable's history cell.
type CellProperty struct {
	Var    *Var
	Name   string
	LineNo int
	Typ    Type
}

func (*CellProperty) exprNode()        {}
func (e *CellProperty) Line() int      { return e.LineNo }
func (e *CellProperty) ExprType() Type { return e.Typ }

// WithSnapshotExpr is the withSnapshot(targets, callback) special form. Args
// keeps every syntactic argument so the runtime can report the same argument
// count errors as the interpreter (including errors before evaluating args).
type WithSnapshotExpr struct {
	Args   []Expr
	LineNo int
	Typ    Type
}

func (*WithSnapshotExpr) exprNode()        {}
func (e *WithSnapshotExpr) Line() int      { return e.LineNo }
func (e *WithSnapshotExpr) ExprType() Type { return e.Typ }

// TimelineExpr is the Timeline(target) special form.
type TimelineExpr struct {
	Args   []Expr
	LineNo int
	Typ    Type
}

func (*TimelineExpr) exprNode()        {}
func (e *TimelineExpr) Line() int      { return e.LineNo }
func (e *TimelineExpr) ExprType() Type { return e.Typ }

// MarkCreateExpr is the mark([name]) special form: snapshot current runtime
// environment variables (and top-level function bindings) into a MARK value.
type MarkCreateExpr struct {
	Args   []Expr
	Vars   []*Var
	Funcs  []string
	LineNo int
	Typ    Type
}

func (*MarkCreateExpr) exprNode()        {}
func (e *MarkCreateExpr) Line() int      { return e.LineNo }
func (e *MarkCreateExpr) ExprType() Type { return e.Typ }

// RestoreExpr is the restore(mark) special form: restore snapshot entries into
// matching variables of the current runtime environment and return the count.
type RestoreExpr struct {
	Args   []Expr
	Vars   []*Var
	LineNo int
	Typ    Type
}

func (*RestoreExpr) exprNode()        {}
func (e *RestoreExpr) Line() int      { return e.LineNo }
func (e *RestoreExpr) ExprType() Type { return e.Typ }

// DiffExpr is the diff(mark) special form: return changed/new variable and
// function names between the mark and the current environment.
type DiffExpr struct {
	Args   []Expr
	Vars   []*Var
	Funcs  []string
	LineNo int
	Typ    Type
}

func (*DiffExpr) exprNode()        {}
func (e *DiffExpr) Line() int      { return e.LineNo }
func (e *DiffExpr) ExprType() Type { return e.Typ }

// StartTask describes one start(...) argument. Fn is either the function
// expression passed directly or a synthetic closure that evaluates a call
// expression inside the task. Named is the closure registered for close(fn)
// (nil for direct function values, which use Fn). Else is a synthetic closure
// for the per-task else branch.
type StartTask struct {
	Fn     Expr
	Named  Expr
	Else   Expr
	IsCall bool
	Nested bool
	LineNo int
}

// StartExpr is the start(...) special form with an optional outer else block.
type StartExpr struct {
	Tasks  []StartTask
	Else   []Stmt
	LineNo int
	Typ    Type
}

func (*StartExpr) exprNode()        {}
func (e *StartExpr) Line() int      { return e.LineNo }
func (e *StartExpr) ExprType() Type { return e.Typ }

// CloseExpr is close(fn); BadArgs reports an argument-count error without
// evaluating any arguments.
type CloseExpr struct {
	Arg     Expr
	BadArgs bool
	LineNo  int
	Typ     Type
}

func (*CloseExpr) exprNode()        {}
func (e *CloseExpr) Line() int      { return e.LineNo }
func (e *CloseExpr) ExprType() Type { return e.Typ }

// StartTimeExpr reads the total or per-task duration of the latest start().
type StartTimeExpr struct {
	Args     []Expr
	BadArity bool
	LineNo   int
	Typ      Type
}

func (*StartTimeExpr) exprNode()        {}
func (e *StartTimeExpr) Line() int      { return e.LineNo }
func (e *StartTimeExpr) ExprType() Type { return e.Typ }

// TaskPrintExpr is prints(...) inside a start() task: it writes arguments
// separated by spaces without a trailing newline to the task output buffer.
type TaskPrintExpr struct {
	Args   []Expr
	LineNo int
	Typ    Type
}

func (*TaskPrintExpr) exprNode()        {}
func (e *TaskPrintExpr) Line() int      { return e.LineNo }
func (e *TaskPrintExpr) ExprType() Type { return e.Typ }

// FunctionLit is an anonymous function expression. Name is an internal unique
// identifier used to associate its locals; Captures are outer local variables
// (including variables of enclosing function literals) accessed by the body,
// determined after lowering and propagated to enclosing literals.
type FunctionLit struct {
	Name        string
	ClosureName string // declared name for local named functions; empty for anonymous closures
	Params      []*Var
	Body        []Stmt
	Alternative []Stmt
	Captures    []*Var
	LineNo      int
	EnvID       int
	ThisVar     *Var
	SuperVar    *Var
	ReturnType  string
}

func (*FunctionLit) exprNode()      {}
func (e *FunctionLit) Line() int    { return e.LineNo }
func (*FunctionLit) ExprType() Type { return TypeDyn }

// FuncRef references a top-level named function as a first-class value.
type FuncRef struct {
	Func   *Function
	Gate   *Var // typed top-level function declaration gate (nil if always available)
	LineNo int
}

func (*FuncRef) exprNode()      {}
func (e *FuncRef) Line() int    { return e.LineNo }
func (*FuncRef) ExprType() Type { return TypeDyn }

// BuiltinRef is a reference to a built-in function value (e.g. let f = print).
// The runtime returns a singleton closure per builtin name, so identity and
// type/str behavior match the interpreter's shared *object.Builtin entries.
type BuiltinRef struct {
	Name   string
	LineNo int
}

func (*BuiltinRef) exprNode()      {}
func (e *BuiltinRef) Line() int    { return e.LineNo }
func (*BuiltinRef) ExprType() Type { return TypeDyn }

// ClassProperty is a field initializer evaluated when a class declaration runs.
type ClassProperty struct {
	Name  string
	Value Expr
}

// MethodDef is a method of a class. Lit is also present in Program.Lits so the
// C backend emits its function body; class creation only stores a closure value.
type MethodDef struct {
	Name string
	Lit  *FunctionLit
}

type InterfaceRef struct {
	Name  string
	Value Expr // nil when the interface variable was not found while lowering
}

type ClassLit struct {
	Name       string
	Super      Expr
	Interfaces []InterfaceRef
	TypeParams []string
	Properties []ClassProperty
	Methods    []MethodDef
	LineNo     int
}

func (*ClassLit) exprNode()      {}
func (e *ClassLit) Line() int    { return e.LineNo }
func (*ClassLit) ExprType() Type { return TypeDyn }

type InterfaceLit struct {
	Name    string
	Parents []Expr
	Methods []string
	LineNo  int
}

func (*InterfaceLit) exprNode()      {}
func (e *InterfaceLit) Line() int    { return e.LineNo }
func (*InterfaceLit) ExprType() Type { return TypeDyn }

// SuperGet resolves `super.name` in a method environment: method lookup starts
// from the superclass of the class defining the current method, and a bound
// method is returned for methods; otherwise the immediate superclass's default
// property value is returned.
type SuperGet struct {
	ThisVar  *Var
	SuperVar *Var
	Name     string
	LineNo   int
	Typ      Type
}

func (*SuperGet) exprNode()        {}
func (e *SuperGet) Line() int      { return e.LineNo }
func (e *SuperGet) ExprType() Type { return e.Typ }

// SuperAssign writes the direct superclass's default property `super.name`.
// Op is empty for a plain assignment or one of + - * / % for a compound
// assignment. The value expression is evaluated before the target is resolved.
type SuperAssign struct {
	ThisVar  *Var
	SuperVar *Var
	Name     string
	Value    Expr
	Op       string
	LineNo   int
	Typ      Type
}

func (*SuperAssign) exprNode()        {}
func (e *SuperAssign) Line() int      { return e.LineNo }
func (e *SuperAssign) ExprType() Type { return e.Typ }

type NewExpr struct {
	Class    Expr
	Args     []Expr
	TypeArgs []string
	LineNo   int
	Typ      Type
}

func (*NewExpr) exprNode()        {}
func (e *NewExpr) Line() int      { return e.LineNo }
func (e *NewExpr) ExprType() Type { return e.Typ }

type Property struct {
	Obj    Expr
	Name   string
	LineNo int
	Typ    Type
}

func (*Property) exprNode()        {}
func (e *Property) Line() int      { return e.LineNo }
func (e *Property) ExprType() Type { return e.Typ }

type PropertyAssign struct {
	Obj    Expr
	Name   string
	Value  Expr
	LineNo int
	Typ    Type
}

func (*PropertyAssign) exprNode()        {}
func (e *PropertyAssign) Line() int      { return e.LineNo }
func (e *PropertyAssign) ExprType() Type { return e.Typ }

type PropertyCompoundAssign struct {
	Obj    Expr
	Name   string
	Op     string
	Value  Expr
	LineNo int
	Typ    Type
	// Postfix 为 true 表示后缀 x++ / x--：写入新值后返回旧值；前缀和 += 返回新值。
	Postfix bool
}

func (*PropertyCompoundAssign) exprNode()        {}
func (e *PropertyCompoundAssign) Line() int      { return e.LineNo }
func (e *PropertyCompoundAssign) ExprType() Type { return e.Typ }

// ErrorExpr raises a catchable runtime error at evaluation time (used for
// constructs like `this` outside a method where the interpreter reports an error).
type ErrorExpr struct {
	Message string
	LineNo  int
	Typ     Type
}

func (*ErrorExpr) exprNode()        {}
func (e *ErrorExpr) Line() int      { return e.LineNo }
func (e *ErrorExpr) ExprType() Type { return e.Typ }

// MatchExpr is a statement-level match expression. Each case compares Value
// against Cond with interpreter objectsEqual semantics (strict type equality,
// including int vs float), evaluates Body for the first match, and otherwise
// evaluates Default (or nil). Case bodies are lowered in the surrounding
// environment; control-flow escapes (return/break/continue) are rejected by the
// lowerer because the interpreter would return ReturnValue/Break/Continue value
// objects instead of transferring control.
type MatchExpr struct {
	Value   Expr
	Cases   []*MatchCase
	Default []Stmt
	LineNo  int
	Typ     Type
}

type MatchCase struct {
	Cond Expr
	Body []Stmt
}

func (*MatchExpr) exprNode()        {}
func (e *MatchExpr) Line() int      { return e.LineNo }
func (e *MatchExpr) ExprType() Type { return e.Typ }

// MatchStmt is a match used in statement position. Unlike MatchExpr its bodies
// are emitted inline, so return/break/continue transfer control to the
// enclosing function/loop exactly as the interpreter does for a statement-level
// match. MatchExpr keeps rejecting those escapes because its branch value is
// produced inside an expression wrapper (the interpreter yields a value object).
type MatchStmt struct {
	Value   Expr
	Cases   []*MatchCase
	Default []Stmt
	LineNo  int
}

func (*MatchStmt) stmtNode()   {}
func (e *MatchStmt) Line() int { return e.LineNo }

// BuiltinModuleExpr constructs a supported built-in module value (currently
// only math). The C backend maps it to rt_builtin_module(name).
type BuiltinModuleExpr struct {
	Name   string
	LineNo int
	Typ    Type
}

func (*BuiltinModuleExpr) exprNode()        {}
func (e *BuiltinModuleExpr) Line() int      { return e.LineNo }
func (e *BuiltinModuleExpr) ExprType() Type { return e.Typ }

// TypeCoerceExpr performs the interpreter's typed-let initialization: coerce
// the value to the declared type (int/float conversions), then check the type
// and raise `type mismatch: declared T, got U` on failure.
type TypeCoerceExpr struct {
	Value    Expr
	TypeName string
	LineNo   int
	Typ      Type
}

func (*TypeCoerceExpr) exprNode()        {}
func (e *TypeCoerceExpr) Line() int      { return e.LineNo }
func (e *TypeCoerceExpr) ExprType() Type { return e.Typ }

const (
	StreamPrintValue = iota
	StreamPrintEndl
	StreamPrintFlush
	StreamPrintError
)

// StreamPrintExpr lowers `prints << value` / `cout << value` chains. StreamVar
// is the variable named "stream" in scope (nil when absent); the runtime checks
// that it holds a MODULE named "stream" before doing any work.
type StreamPrintExpr struct {
	Prefix    Expr
	Value     Expr
	Mode      int
	ErrorMsg  string
	StreamVar *Var
	LineNo    int
	Typ       Type
}

func (*StreamPrintExpr) exprNode()        {}
func (e *StreamPrintExpr) Line() int      { return e.LineNo }
func (e *StreamPrintExpr) ExprType() Type { return e.Typ }

const (
	StreamInputNormal = iota
	StreamInputBadRight
	StreamInputMissing
	StreamInputNoType
)

// StreamInputExpr lowers `inputs >> ident`: the import's stream module is
// checked first, then the input line is read and parsed according to the
// variable's declared/inferred type and stored through its cell.
type StreamInputExpr struct {
	Var       *Var
	Name      string
	TypeName  string
	Infer     bool
	ConstVar  bool
	Mode      int
	StreamVar *Var
	LineNo    int
	Typ       Type
}

func (*StreamInputExpr) exprNode()        {}
func (e *StreamInputExpr) Line() int      { return e.LineNo }
func (e *StreamInputExpr) ExprType() Type { return e.Typ }

// ModuleLit evaluates a local module entry fresh on every execution, returning
// a new module object bound to that instance's live root cells.
type ModuleLit struct {
	Entry  *FunctionLit
	LineNo int
	Typ    Type
}

func (*ModuleLit) exprNode()        {}
func (e *ModuleLit) Line() int      { return e.LineNo }
func (e *ModuleLit) ExprType() Type { return e.Typ }

// ModuleExport binds an exported name to a cell in the module root environment.
type ModuleExport struct {
	Name string
	Var  *Var
}

// ModuleCreateExpr builds a module object from the live cells exported by a
// local module instance. It is appended as the final statement of a module
// entry closure.
type ModuleCreateExpr struct {
	Name    string
	Exports []ModuleExport
	LineNo  int
	Typ     Type
}

func (*ModuleCreateExpr) exprNode()        {}
func (e *ModuleCreateExpr) Line() int      { return e.LineNo }
func (e *ModuleCreateExpr) ExprType() Type { return e.Typ }

type Assign struct {
	Var    *Var
	Value  Expr
	LineNo int
	Typ    Type
	// Define 为 true 时对齐解释器 Environment.Define：覆盖当前绑定并清除类型约束
	// （用于表达式位置命名函数把函数名绑定到当前环境）。普通赋值仍走 Set 语义。
	Define bool
	// DefineIfUndefined 为 true 时对齐 evalFunctionLiteral 的带参数类型函数声明：
	// 仅当普通绑定尚未存在（undefined）时写入，不覆盖已有赋值/声明。
	DefineIfUndefined bool
	// OverloadName 非空时对齐 evalFunctionLiteral 的带参数类型命名函数：
	// 把 Value 注册到当前运行时环境的重载表（OverloadSig 为参数签名，未标注参数记 any），
	// 仅当普通绑定未定义时写入 Var，表达式结果为函数值。
	OverloadName string
	OverloadSig  string
}

func (*Assign) exprNode()        {}
func (e *Assign) Line() int      { return e.LineNo }
func (e *Assign) ExprType() Type { return e.Typ }

type ArrayLit struct {
	Elems  []Expr
	LineNo int
}

func (*ArrayLit) exprNode()      {}
func (e *ArrayLit) Line() int    { return e.LineNo }
func (*ArrayLit) ExprType() Type { return TypeArray }

type HashPair struct {
	Key   Expr
	Value Expr
}

type HashLit struct {
	Pairs  []HashPair
	LineNo int
}

func (*HashLit) exprNode()      {}
func (e *HashLit) Line() int    { return e.LineNo }
func (*HashLit) ExprType() Type { return TypeHash }

type Index struct {
	Left    Expr
	Index   Expr
	Upper   Expr
	IsSlice bool
	LineNo  int
	Typ     Type
}

func (*Index) exprNode()        {}
func (e *Index) Line() int      { return e.LineNo }
func (e *Index) ExprType() Type { return e.Typ }

type IndexAssign struct {
	Left   Expr
	Index  Expr
	Value  Expr
	LineNo int
	Typ    Type
}

func (*IndexAssign) exprNode()        {}
func (e *IndexAssign) Line() int      { return e.LineNo }
func (e *IndexAssign) ExprType() Type { return e.Typ }

type CompoundAssign struct {
	Var     *Var
	Op      string
	Value   Expr
	LineNo  int
	Typ     Type
	Postfix bool
}

func (*CompoundAssign) exprNode()        {}
func (e *CompoundAssign) Line() int      { return e.LineNo }
func (e *CompoundAssign) ExprType() Type { return e.Typ }

// PointerAssign writes through a pointer (*p = value).
type PointerAssign struct {
	Ptr    Expr
	Value  Expr
	LineNo int
	Typ    Type
}

func (*PointerAssign) exprNode()        {}
func (e *PointerAssign) Line() int      { return e.LineNo }
func (e *PointerAssign) ExprType() Type { return e.Typ }

// PointerCompoundAssign writes a compound assignment through a pointer
// (*p += value). Ptr is evaluated once after the RHS, matching the
// interpreter's assignment order.
type PointerCompoundAssign struct {
	Ptr     Expr
	Op      string
	Value   Expr
	LineNo  int
	Typ     Type
	Postfix bool
}

func (*PointerCompoundAssign) exprNode()        {}
func (e *PointerCompoundAssign) Line() int      { return e.LineNo }
func (e *PointerCompoundAssign) ExprType() Type { return e.Typ }

type IndexCompoundAssign struct {
	Left    Expr
	Index   Expr
	Op      string
	Value   Expr
	LineNo  int
	Typ     Type
	Postfix bool
}

func (*IndexCompoundAssign) exprNode()        {}
func (e *IndexCompoundAssign) Line() int      { return e.LineNo }
func (e *IndexCompoundAssign) ExprType() Type { return e.Typ }

type MethodCall struct {
	Obj    Expr
	Method string
	Args   []Expr
	LineNo int
	Typ    Type
}

func (*MethodCall) exprNode()        {}
func (e *MethodCall) Line() int      { return e.LineNo }
func (e *MethodCall) ExprType() Type { return e.Typ }

// LowerError carries an IR/backend line number without importing parser details.
type LowerError struct {
	Line int
	Msg  string
}

func (e *LowerError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s (line %d)", e.Msg, e.Line)
	}
	return e.Msg
}
