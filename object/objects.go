package object

import (
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"chronospp/ast"
)

// Integer 整数对象
type Integer struct {
	Value int64
}

func (i *Integer) Type() ObjectType { return INTEGER_OBJ }
func (i *Integer) Inspect() string  { return strconv.FormatInt(i.Value, 10) }
func (i *Integer) HashKey() HashKey {
	return HashKey{Type: i.Type(), Value: uint64(i.Value)}
}

// Float 浮点数对象
// BigInt 任意精度整数。
// 用来替代 C++ 的 long / long long：int64 会溢出，BigInt 不会。
// 语法上写 big int，long long 对应 big big int。
type BigInt struct {
	Value *big.Int
}

func (b *BigInt) Type() ObjectType { return BIGINT_OBJ }
func (b *BigInt) Inspect() string  { return b.Value.String() }

// BigFloat 高精度小数，替代 C++ 的 long double。
// 精度可配置（高精度场景用 256 位，普通用 256 足够）。
type BigFloat struct {
	Value *big.Float
}

func (b *BigFloat) Type() ObjectType { return BIGFLOAT_OBJ }
func (b *BigFloat) Inspect() string  { return b.Value.Text('g', -1) }

// NewBigInt 从 int64 构造
func NewBigInt(v int64) *BigInt { return &BigInt{Value: big.NewInt(v)} }

// NewBigIntFromString 从十进制字符串构造，失败返回 nil
func NewBigIntFromString(s string) *BigInt {
	n, ok := new(big.Int).SetString(strings.TrimSpace(s), 10)
	if !ok {
		return nil
	}
	return &BigInt{Value: n}
}

// NewBigFloat 从 float64 构造
func NewBigFloat(v float64) *BigFloat {
	return &BigFloat{Value: new(big.Float).SetPrec(256).SetFloat64(v)}
}

type Float struct {
	Value float64
}

func (f *Float) Type() ObjectType { return FLOAT_OBJ }
func (f *Float) Inspect() string  { return strconv.FormatFloat(f.Value, 'f', -1, 64) }
func (f *Float) HashKey() HashKey {
	return HashKey{Type: f.Type(), Value: uint64(f.Value)}
}

// String 字符串对象
type String struct {
	Value string
}

func (s *String) Type() ObjectType { return STRING_OBJ }
func (s *String) Inspect() string  { return s.Value }
func (s *String) HashKey() HashKey {
	var h uint64
	for i := 0; i < len(s.Value); i++ {
		h = h*31 + uint64(s.Value[i])
	}
	return HashKey{Type: s.Type(), Value: h}
}

// Boolean 布尔对象
type Boolean struct {
	Value bool
}

func (b *Boolean) Type() ObjectType { return BOOLEAN_OBJ }
func (b *Boolean) Inspect() string  { return fmt.Sprintf("%t", b.Value) }
func (b *Boolean) HashKey() HashKey {
	var v uint64
	if b.Value {
		v = 1
	}
	return HashKey{Type: b.Type(), Value: v}
}

// Nil 空值对象
type Nil struct{}

func (n *Nil) Type() ObjectType { return NIL_OBJ }
func (n *Nil) Inspect() string  { return "nil" }

// ReturnValue 返回值包装器
type ReturnValue struct {
	Value Object
}

func (rv *ReturnValue) Type() ObjectType { return RETURN_VALUE_OBJ }
func (rv *ReturnValue) Inspect() string {
	if rv.Value != nil {
		return rv.Value.Inspect()
	}
	return "nil"
}

// Error 错误对象
// StackFrame 调用栈的一帧
type StackFrame struct {
	Func string // 函数名，空表示顶层
	Line int    // 源码行号
}

type Error struct {
	Message string
	Line    int          // 出错行号（0 表示未知）
	Stack   []StackFrame // 调用栈，从内到外
	// Filled 标记是否已经补过位置信息，避免重复叠加
	Filled bool
}

func (e *Error) Type() ObjectType { return ERROR_OBJ }

func (e *Error) Inspect() string {
	out := "ERROR: " + e.Message
	if e.Line > 0 {
		out += fmt.Sprintf(" (line %d)", e.Line)
	}
	for i := len(e.Stack) - 1; i >= 0; i-- {
		f := e.Stack[i]
		if f.Func == "" {
			out += fmt.Sprintf("\n    at <top-level> line %d", f.Line)
		} else {
			out += fmt.Sprintf("\n    at %s() line %d", f.Func, f.Line)
		}
	}
	return out
}

// smallInts 小整数缓存：-128..127 复用同一对象
// 解释器里整数是最常见的对象，循环里每轮 `i = i + 1` 都会新建一个，
// 缓存后能显著减少 GC 压力。
const smallIntMin = -128
const smallIntMax = 127

var smallInts [smallIntMax - smallIntMin + 1]*Integer

func init() {
	for i := smallIntMin; i <= smallIntMax; i++ {
		smallInts[i-smallIntMin] = &Integer{Value: int64(i)}
	}
}

// NewInteger 返回 Integer 对象，小整数走缓存
func NewInteger(v int64) *Integer {
	if v >= smallIntMin && v <= smallIntMax {
		return smallInts[v-smallIntMin]
	}
	return &Integer{Value: v}
}

// Range 惰性整数区间：for i in range(n) 不预先构造数组
type Range struct {
	Start int64
	End   int64
	Step  int64
}

func (r *Range) Type() ObjectType { return RANGE_OBJ }

// Inspect 展开成数组样子，保持和旧版 range() 返回数组时的输出一致
// 但元素太多时不展开，避免卡死
func (r *Range) Inspect() string {
	n := r.Len()
	if n > 1000 {
		return fmt.Sprintf("<range: %d items>", n)
	}
	parts := make([]string, 0, n)
	for i := int64(0); i < n; i++ {
		parts = append(parts, fmt.Sprintf("%d", r.At(i)))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Len 元素个数
func (r *Range) Len() int64 {
	if r.Step == 0 {
		return 0
	}
	if r.Step > 0 {
		if r.End <= r.Start {
			return 0
		}
		return (r.End - r.Start + r.Step - 1) / r.Step
	}
	if r.End >= r.Start {
		return 0
	}
	return (r.Start - r.End + (-r.Step) - 1) / (-r.Step)
}

// At 第 i 个元素（0 起）
func (r *Range) At(i int64) int64 { return r.Start + i*r.Step }

// Function 用户函数对象
type Function struct {
	Parameters []*ast.Identifier
	Body       *ast.BlockStatement
	Env        *Environment
	Name       string
	ReturnType string // C++ 风格返回类型，空串表示不检查
	// Alternative 函数体的 else 分支：执行完（含提前 return）后运行
	Alternative *ast.BlockStatement
}

func (f *Function) Type() ObjectType { return FUNCTION_OBJ }
func (f *Function) Inspect() string {
	params := make([]string, 0, len(f.Parameters))
	for _, p := range f.Parameters {
		params = append(params, p.Value)
	}
	return "fn " + f.Name + "(" + strings.Join(params, ", ") + ") {...}"
}

// Builtin 内置函数对象
type Builtin struct {
	Fn func(args ...Object) Object
}

func (b *Builtin) Type() ObjectType { return BUILTIN_OBJ }
func (b *Builtin) Inspect() string  { return "builtin function" }

// Array 数组对象
// Array 数组对象
//
// 并发保护：Elements 是 slice，多个 start() 任务同时写同一个数组会
// 触发 "fatal error: concurrent map writes" 或 slice 越界 panic。
// 这里给每个 Array 自带一把读写锁。
type Array struct {
	Elements []Object

	mu sync.RWMutex
}

// Lock 加写锁。
func (a *Array) Lock() { a.mu.Lock() }

// Unlock 解写锁。
func (a *Array) Unlock() { a.mu.Unlock() }

// RLock 加读锁。
func (a *Array) RLock() { a.mu.RLock() }

// RUnlock 解读锁。
func (a *Array) RUnlock() { a.mu.RUnlock() }

// Len 返回元素个数。
func (a *Array) Len() int { return len(a.Elements) }

// At 取第 i 个元素。
func (a *Array) At(i int) Object { return a.Elements[i] }

// SetAt 设置第 i 个元素。
func (a *Array) SetAt(i int, v Object) { a.Elements[i] = v }

// Append 追加元素。
func (a *Array) Append(v Object) { a.Elements = append(a.Elements, v) }

// Pop 弹出最后一个元素，返回它（空数组返回 nil）。
func (a *Array) Pop() Object {
	if len(a.Elements) == 0 {
		return nil
	}
	v := a.Elements[len(a.Elements)-1]
	a.Elements = a.Elements[:len(a.Elements)-1]
	return v
}

// Shift 弹出第一个元素，返回它（空数组返回 nil）。
func (a *Array) Shift() Object {
	if len(a.Elements) == 0 {
		return nil
	}
	v := a.Elements[0]
	a.Elements = a.Elements[1:]
	return v
}

// Unshift 在头部插入元素。
func (a *Array) Unshift(v Object) {
	a.Elements = append([]Object{v}, a.Elements...)
}

// InsertAt 在第 i 个位置插入元素。
func (a *Array) InsertAt(i int, v Object) {
	a.Elements = append(a.Elements, nil)
	copy(a.Elements[i+1:], a.Elements[i:])
	a.Elements[i] = v
}

// RemoveAt 删除第 i 个元素。
func (a *Array) RemoveAt(i int) {
	if i < 0 || i >= len(a.Elements) {
		return
	}
	a.Elements = append(a.Elements[:i], a.Elements[i+1:]...)
}

// Clear 清空数组。
func (a *Array) Clear() { a.Elements = []Object{} }

// Slice 取子切片（副本）。
func (a *Array) Slice(start, end int) []Object {
	return a.Elements[start:end]
}

// ElementsCopy 返回元素副本。
func (a *Array) ElementsCopy() []Object {
	out := make([]Object, len(a.Elements))
	copy(out, a.Elements)
	return out
}

func (a *Array) Type() ObjectType { return ARRAY_OBJ }
func (a *Array) Inspect() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	elems := make([]string, 0, len(a.Elements))
	for _, e := range a.Elements {
		elems = append(elems, e.Inspect())
	}
	return "[" + strings.Join(elems, ", ") + "]"
}

// HashPair 哈希键值对
type HashPair struct {
	Key   Object
	Value Object
}

// Hash 哈希/字典对象
//
// 并发保护：Pairs 是 map，多个 start() 任务同时写同一个哈希会触发
// Go 运行时的 "fatal error: concurrent map writes"（runtime 级 fatal，
// 脚本的 try/catch 救不回来）。所以这里给每个 Hash 自带一把读写锁，
// 读写一律走下面的方法，不要直接摸 Pairs。
type Hash struct {
	Pairs map[HashKey]HashPair

	mu sync.RWMutex
}

// Lock 加写锁。修改 Pairs 前调用。
func (h *Hash) Lock() { h.mu.Lock() }

// Unlock 解写锁。
func (h *Hash) Unlock() { h.mu.Unlock() }

// RLock 加读锁。读取 Pairs 前调用。
func (h *Hash) RLock() { h.mu.RLock() }

// RUnlock 解读锁。
func (h *Hash) RUnlock() { h.mu.RUnlock() }

// Set 写一个键（调用方需自行保证不与其它操作并发，或已持有锁）。
func (h *Hash) Set(key HashKey, pair HashPair) {
	h.Pairs[key] = pair
}

// Get 读一个键。
func (h *Hash) Get(key HashKey) (HashPair, bool) {
	pair, ok := h.Pairs[key]
	return pair, ok
}

// Delete 删一个键，返回是否真的删掉了。
func (h *Hash) Delete(key HashKey) bool {
	if _, ok := h.Pairs[key]; !ok {
		return false
	}
	delete(h.Pairs, key)
	return true
}

// Len 返回键数量。
func (h *Hash) Len() int { return len(h.Pairs) }

// Keys 返回所有键（顺序不保证）。
func (h *Hash) Keys() []HashPair {
	pairs := make([]HashPair, 0, len(h.Pairs))
	for _, pair := range h.Pairs {
		pairs = append(pairs, pair)
	}
	return pairs
}

// Clear 清空哈希。
func (h *Hash) Clear() { h.Pairs = make(map[HashKey]HashPair) }

func (h *Hash) Type() ObjectType { return HASH_OBJ }
func (h *Hash) Inspect() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	pairs := make([]string, 0, len(h.Pairs))
	for _, pair := range h.Pairs {
		pairs = append(pairs, pair.Key.Inspect()+": "+pair.Value.Inspect())
	}
	return "{" + strings.Join(pairs, ", ") + "}"
}

// Class 类对象
type Class struct {
	Name       string
	SuperClass *Class
	Methods    map[string]*Function
	Properties map[string]Object
	TypeParams []string          // 泛型参数名，如 ["T", "U"]
	TypeArgs   []string          // 实例化时的具体类型，如 ["int"]
	FieldTypes map[string]string // 字段类型约束（泛型特化时推断）
}

func (c *Class) Type() ObjectType { return CLASS_OBJ }
func (c *Class) Inspect() string  { return "<class " + c.Name + ">" }

// Instance 实例对象
type Instance struct {
	FieldTypes map[string]string   // 字段类型约束（泛型特化用）
	Class  *Class
	Fields map[string]Object
}

func (i *Instance) Type() ObjectType { return INSTANCE_OBJ }
func (i *Instance) Inspect() string  { return "<instance of " + i.Class.Name + ">" }

// Method 绑定实例的方法
type Method struct {
	Fn       *Function
	Receiver Object
	Class    *Class // 方法所属的类，用于 super 从正确的父类开始查找
}

func (m *Method) Type() ObjectType { return METHOD_OBJ }
func (m *Method) Inspect() string  { return "<method " + m.Fn.Name + ">" }

// Module 模块对象
type Module struct {
	Name    string
	Env     *Environment
	Exports map[string]Object
}

func (m *Module) Type() ObjectType { return MODULE_OBJ }
func (m *Module) Inspect() string  { return "<module " + m.Name + ">" }

// Interface 接口：只记录方法名，运行时检查实现类
type Interface struct {
	Name    string
	Methods []string
}

func (i *Interface) Type() ObjectType { return INTERFACE_OBJ }
func (i *Interface) Inspect() string {
	return "<interface " + i.Name + ">"
}

// Pointer 指针对象：指向某个变量（按名字引用），支持 *p 读写
type Pointer struct {
	Env  *Environment // 目标变量所在的作用域
	Name string       // 目标变量名
}

func (p *Pointer) Type() ObjectType { return POINTER_OBJ }
func (p *Pointer) Inspect() string  { return "<pointer to " + p.Name + ">" }

// Deref 取指针指向的值
func (p *Pointer) Deref() (Object, bool) {
	return p.Env.Get(p.Name)
}

// Assign 通过指针写值
func (p *Pointer) Assign(val Object) bool {
	p.Env.Set(p.Name, val)
	return true
}

// Break 循环中断信号
type Break struct{}

func (b *Break) Type() ObjectType { return BREAK_OBJ }
func (b *Break) Inspect() string  { return "break" }

// Continue 循环继续信号
type Continue struct{}

func (c *Continue) Type() ObjectType { return CONTINUE_OBJ }
func (c *Continue) Inspect() string  { return "continue" }

// Snapshot 目标状态快照（数组记录长度，字典浅拷贝）
type Snapshot struct {
	Kind      SnapshotKind
	ArrayLen  int
	HashPairs map[HashKey]HashPair // 浅拷贝：值仍是指针，但 map 本身独立
}

type SnapshotKind int

const (
	SnapshotArray SnapshotKind = iota
	SnapshotHash
)

// Timeline 版本历史对象，支持 commit/undo
type Timeline struct {
	Target  Object
	History []Snapshot // 历史栈，栈顶为最近一次 commit
}

func (t *Timeline) Type() ObjectType { return TIMELINE_OBJ }
func (t *Timeline) Inspect() string  { return "<timeline>" }

// CaptureSnapshot 对目标取快照
func CaptureSnapshot(target Object) *Snapshot {
	switch t := target.(type) {
	case *Array:
		return &Snapshot{Kind: SnapshotArray, ArrayLen: len(t.Elements)}
	case *Hash:
		pairs := make(map[HashKey]HashPair, len(t.Pairs))
		for k, v := range t.Pairs {
			pairs[k] = v
		}
		return &Snapshot{Kind: SnapshotHash, HashPairs: pairs}
	default:
		return nil
	}
}

// RestoreSnapshot 原地恢复目标到快照状态（保持目标引用不变）
func RestoreSnapshot(target Object, snap *Snapshot) {
	switch snap.Kind {
	case SnapshotArray:
		if a, ok := target.(*Array); ok {
			if snap.ArrayLen <= len(a.Elements) {
				a.Elements = a.Elements[:snap.ArrayLen]
			}
		}
	case SnapshotHash:
		if h, ok := target.(*Hash); ok {
			h.Pairs = make(map[HashKey]HashPair, len(snap.HashPairs))
			for k, v := range snap.HashPairs {
				h.Pairs[k] = v
			}
		}
	}
}

// Environment 变量作用域环境
//
// 并发保护：store / consts / history / varTypes 都是 map，
// start() 的并行任务如果共享同一个环境（写同一个全局变量），
// 会触发 Go 运行时的 "fatal error: concurrent map writes"。
// 所以这里给每个 Environment 自带一把读写锁。

// maxEnvHistory 是 Environment.history 每个变量最多保留的步数。
//
// 与 Traveller 的 DefaultMaxHistory 保持一致：回滚超过 100 步的用法基本不存在，
// 而循环里反复赋值会让历史无限增长，长时间运行会把内存吃光。
const maxEnvHistory = 100

// envMutex 是 Environment 用的锁。
//
// 为什么不是直接用 sync.RWMutex：
// 解释器在 GIL 下本来就是串行执行的，普通脚本不可能有两个 goroutine
// 同时摸同一个 Environment。只有 start() 派生的并行任务才是真并发。
//
// 所以这里按 InParallel 决定是否真的加锁：
// 单线程（绝大多情况）完全跳过锁，省掉 RWMutex 的全部开销
// （pprof 上 SetChecked 里的 RWMutex.Lock 占了约 9 个百分点）。
// 有并行任务时内部照常用 sync.RWMutex，语义与改动前完全一致。
//
// 偏保守：只要任何并行任务存在，所有环境都加锁。宁可多加点，不能在并行时漏锁。
type envMutex struct {
	mu sync.RWMutex
}

func (m *envMutex) Lock() {
	if InParallel() {
		m.mu.Lock()
	}
}

func (m *envMutex) Unlock() {
	if InParallel() {
		m.mu.Unlock()
	}
}

func (m *envMutex) RLock() {
	if InParallel() {
		m.mu.RLock()
	}
}

func (m *envMutex) RUnlock() {
	if InParallel() {
		m.mu.RUnlock()
	}
}

type Environment struct {
	store    map[string]Object
	consts   map[string]bool     // 标记常量，赋值时拒绝
	history  map[string][]Object // 变量历史旧值栈，用于 rollback
	varTypes map[string]string   // 变量类型约束（"int"/"string"/"dict"/"array"），空串无约束
	outer    *Environment

	// mu 保护上面四个 map。读写 map 时必须持有。
	// 注意：findScope 会递归到 outer，outer 有自己的锁，不会自锁。
	// 单线程执行时 envMutex 是空操作（见其定义），并行任务时才真正加锁。
	mu envMutex

	// overloads 函数重载表：函数名 → 签名 → 函数
	// 签名格式："int,int"、"string"、"any,any"（无类型参数记作 any）
	overloads map[string]map[string]*Function

	ImportDir   string                 // import 解析的基准目录（相对路径基于此）
	ImportChain map[string]bool        // 共享的导入链，用于循环 import 检测

	// cancelCheck 非空时，循环体每轮检查一次；返回 true 表示该任务已被取消
	cancelCheck func() bool
	// hasCancel 表示这条环境链（含 outer）上有没有挂过 cancelCheck。
	// 用来让 Canceled() 在普通脚本里一次判断就返回，不用递归整条链。
	//
	// 用 atomic.Bool 而不是裸 bool：并行任务里 SetCancelCheck / NewEnclosedEnvironment
	// 会在不同 goroutine 上读写它，裸 bool 会被 race detector 判定为数据竞争
	// （实测确实报了 DATA RACE）。
	hasCancel atomic.Bool

	// out 非空时，这个环境的 print 输出写到它而不是全局 outputWriter。
	// start() 给每个任务挂一个独立的 bytes.Buffer，任务结束后按顺序整段输出，
	// 这样并发任务的输出不会交错。
	out io.Writer
}

// SetOutput 给这个环境（及其子环境）挂输出目标。
func (e *Environment) SetOutput(w io.Writer) { e.out = w }

// CopyOutputTo 把输出目标复制到子环境
func (e *Environment) CopyOutputTo(dst *Environment) {
	if e.out != nil {
		dst.out = e.out
	}
}

// Output 返回该环境生效的输出目标：沿作用域链找最近的非空 out，
// 都没有时返回 nil（调用方用全局 outputWriter）。
func (e *Environment) Output() io.Writer {
	for scope := e; scope != nil; scope = scope.outer {
		if scope.out != nil {
			return scope.out
		}
	}
	return nil
}

func NewEnvironment() *Environment {
	return &Environment{
		store:       make(map[string]Object),
		consts:      make(map[string]bool),
		history:     make(map[string][]Object),
		varTypes:    make(map[string]string),
		overloads:   make(map[string]map[string]*Function),
		ImportChain: make(map[string]bool),
	}
}

func NewEnclosedEnvironment(outer *Environment) *Environment {
	// 性能关键路径：循环体每轮都会创建一个环境，100 万次循环就是 100 万个。
	// 这里只分配 store（几乎一定会用到），其余 map 惰性创建，
	// ImportChain 直接共享父环境的引用（只读用途，import 时会复制）。
	env := &Environment{
		store: make(map[string]Object),
		outer: outer,
	}
	if outer != nil {
		env.ImportDir = outer.ImportDir
		env.ImportChain = outer.ImportChain
		// 继承「链上是否挂了取消检查」，让 Canceled() 的快速路径不会漏判。
		env.hasCancel.Store(outer.hasCancel.Load())
	}
	return env
}

// findScope 定位变量实际所在的作用域（沿外层链查找），不存在返回 nil
//
// 注意：调用方通常已经持有 e 的读锁，这里读 e.store 不再加锁；
// 递归到 outer 时加 outer 的读锁（不同 Environment 是不同的锁，不会自锁）。
func (e *Environment) findScope(name string) *Environment {
	e.mu.RLock()
	_, ok := e.store[name]
	e.mu.RUnlock()
	if ok {
		return e
	}
	if e.outer != nil {
		return e.outer.findScope(name)
	}
	return nil
}

// SetCancelCheck 给环境挂上取消检查（由 start() 的并行任务设置）
func (e *Environment) SetCancelCheck(f func() bool) {
	e.cancelCheck = f
	// 把自己和所有子环境标记为「需要检查」。
	// 子环境是后创建的，创建时从父环境继承 hasCancel（见 NewEnclosedEnvironment），
	// 所以这里只需要往上标，往下会在创建时自动带上。
	for scope := e; scope != nil; scope = scope.outer {
		scope.hasCancel.Store(true)
	}
}

// CopyCancelCheckTo 把取消检查复制到另一个环境（闭包扩展时用）
func (e *Environment) CopyCancelCheckTo(dst *Environment) {
	if e.cancelCheck != nil {
		dst.SetCancelCheck(e.cancelCheck)
	} else if e.hasCancel.Load() {
		// 自己没有 check，但链上有——把标志也传过去，避免漏判
		dst.hasCancel.Store(true)
	}
}

// Canceled 检查当前环境是否已被取消（会向父环境查找）
func (e *Environment) Canceled() bool {
	// 快速路径：hasCancel 是一个预先算好的标志，表示这条环境链上有没有
	// 任何一层挂了 cancelCheck。绝大多数脚本从不调用 start()，此时
	// hasCancel 恒为 false，一次指针比较就能返回，不用递归整条 outer 链。
	if !e.hasCancel.Load() {
		return false
	}
	for scope := e; scope != nil; scope = scope.outer {
		if scope.cancelCheck != nil && scope.cancelCheck() {
			return true
		}
	}
	return false
}

func (e *Environment) Get(name string) (Object, bool) {
	e.mu.RLock()
	obj, ok := e.store[name]
	e.mu.RUnlock()
	if !ok && e.outer != nil {
		return e.outer.Get(name)
	}
	return obj, ok
}

// Set 在当前作用域（或已存在变量的最近作用域）赋值
// functionSignature 生成函数签名："int,string" / "any" / ""
func functionSignature(fn *Function) string {
	parts := make([]string, len(fn.Parameters))
	for i, p := range fn.Parameters {
		if p.TypeHint != "" {
			parts[i] = p.TypeHint
		} else {
			parts[i] = "any"
		}
	}
	return strings.Join(parts, ",")
}

// DefineOverload 注册一个重载函数
func (e *Environment) DefineOverload(fn *Function) {
	if e.overloads == nil {
		e.overloads = make(map[string]map[string]*Function)
	}
	sig := functionSignature(fn)
	if e.overloads == nil {
		e.overloads = make(map[string]map[string]*Function)
	}
	if e.overloads[fn.Name] == nil {
		e.overloads[fn.Name] = make(map[string]*Function)
	}
	e.overloads[fn.Name][sig] = fn
}

// LookupOverload 按实参类型查找匹配的重载
// 匹配优先级：完全匹配 > 可隐式转换 > any
func (e *Environment) LookupOverload(name string, args []Object) *Function {
	overloads, ok := e.overloads[name]
	if !ok || len(overloads) == 0 {
		return nil
	}

	// 1. 完全匹配（参数个数 + 类型完全一致）
	exact := make([]string, len(args))
	for i, a := range args {
		exact[i] = argTypeName(a)
	}
	if fn, ok := overloads[strings.Join(exact, ",")]; ok {
		return fn
	}

	// 2. 可转换匹配（如 int → float）
	for _, fn := range overloads {
		if len(fn.Parameters) != len(args) {
			continue
		}
		ok := true
		for i, p := range fn.Parameters {
			if p.TypeHint == "" || p.TypeHint == "any" {
				continue
			}
			if !canConvertTo(args[i], p.TypeHint) {
				ok = false
				break
			}
		}
		if ok {
			return fn
		}
	}

	// 3. any 参数兜底
	anySig := make([]string, len(args))
	for i := range anySig {
		anySig[i] = "any"
	}
	if fn, ok := overloads[strings.Join(anySig, ",")]; ok {
		return fn
	}
	return nil
}

// HasOverloads 判断某个函数名是否有重载
func (e *Environment) HasOverloads(name string) bool {
	_, ok := e.overloads[name]
	return ok
}

// OverloadCount 返回某函数的重载数量
func (e *Environment) OverloadCount(name string) int {
	return len(e.overloads[name])
}

// argTypeName 把对象类型转成签名用的类型名
func argTypeName(o Object) string {
	switch o.(type) {
	case *Integer:
		return "int"
	case *Float:
		return "float"
	case *String:
		return "string"
	case *Boolean:
		return "bool"
	case *Array:
		return "array"
	case *Hash:
		return "hash"
	}
	return strings.ToLower(string(o.Type()))
}

// canConvertTo 判断值能否转换成目标类型
func canConvertTo(o Object, target string) bool {
	switch target {
	case "int":
		_, ok := o.(*Integer)
		return ok
	case "float":
		switch o.(type) {
		case *Float, *Integer:
			return true
		}
		return false
	case "string":
		_, ok := o.(*String)
		return ok
	case "bool":
		_, ok := o.(*Boolean)
		return ok
	case "array":
		_, ok := o.(*Array)
		return ok
	case "hash":
		_, ok := o.(*Hash)
		return ok
	}
	return false
}

func (e *Environment) Set(name string, val Object) Object {
	scope := e.findScope(name)
	if scope != nil {
		scope.mu.Lock()
		defer scope.mu.Unlock()
		if scope.isConst(name) {
			return &Error{Message: "cannot reassign to constant: " + name}
		}
			// 记录历史：把旧值压栈，供 rollback 使用
			if scope.history == nil {
				scope.history = make(map[string][]Object)
			}
			h := append(scope.history[name], scope.store[name])
			// 与 Traveller.DefaultMaxHistory 保持一致的上限：
			// 无限增长会让长时间运行的循环把内存吃光，而语义上
			// 回滚超过 100 步的需求几乎不存在。
			if len(h) > maxEnvHistory {
				h = h[len(h)-maxEnvHistory:]
			}
			scope.history[name] = h
			scope.store[name] = val
		return val
	}
	// 变量不存在：在当前作用域新建（不记录历史）
	e.mu.Lock()
	defer e.mu.Unlock()
	e.store[name] = val
	return val
}

// Define 在当前作用域强制定义（用于函数参数、let 局部变量）
// 重新声明会重置该变量的历史栈
func (e *Environment) Define(name string, val Object) Object {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.store[name] = val
	delete(e.history, name)
	delete(e.varTypes, name)
	return val
}

// DefineTyped 定义带类型约束的变量
func (e *Environment) DefineTyped(name string, val Object, varType string) Object {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.store[name] = val
	delete(e.history, name)
	if varType != "" {
		if e.varTypes == nil {
			e.varTypes = make(map[string]string)
		}
		e.varTypes[name] = varType
	} else if e.varTypes != nil {
		delete(e.varTypes, name)
	}
	return val
}

// GetVarType 返回变量声明的类型约束，空串表示无约束
func (e *Environment) GetVarType(name string) string {
	scope := e.findScope(name)
	if scope == nil {
		return ""
	}
	scope.mu.RLock()
	defer scope.mu.RUnlock()
	return scope.varTypes[name]
}

// DefineVarType 为已存在变量单独设置类型约束（不覆盖值）
func (e *Environment) DefineVarType(name string, varType string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if varType != "" {
		if e.varTypes == nil {
			e.varTypes = make(map[string]string)
		}
		e.varTypes[name] = varType
	} else if e.varTypes != nil {
		delete(e.varTypes, name)
	}
}

// DefineConst 在当前作用域定义常量（不可重新赋值）
func (e *Environment) DefineConst(name string, val Object) Object {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.store[name] = val
	if e.consts == nil {
		e.consts = make(map[string]bool)
	}
	e.consts[name] = true
	delete(e.history, name)
	delete(e.varTypes, name)
	return val
}

// SetChecked 一次查找完成「常量检查 + 历史记录 + 写入」，避免多次遍历作用域链。
// 返回 (旧值, 找到的作用域, 错误)。作用域为 nil 表示变量不存在。
// 这是赋值热路径的优化版本：普通 Set 需要 findScope + isConst + history 多次查找。
func (e *Environment) SetChecked(name string, val Object) (Object, *Environment, *Error) {
	scope := e
	for scope != nil {
		scope.mu.Lock()
		old, ok := scope.store[name]
		if ok {
			// 找到变量所在作用域
			if scope.consts[name] {
				scope.mu.Unlock()
				return nil, nil, &Error{Message: "cannot reassign to constant: " + name}
			}
			if scope.history == nil {
				scope.history = make(map[string][]Object)
			}
			h := append(scope.history[name], old)
			if len(h) > maxEnvHistory {
				h = h[len(h)-maxEnvHistory:]
			}
			scope.history[name] = h
			scope.store[name] = val
			scope.mu.Unlock()
			return old, scope, nil
		}
		scope.mu.Unlock()
		scope = scope.outer
	}
	return nil, nil, nil
}

// LookupVar 一次查找同时返回「值」和「类型约束」，避免 Get + GetVarType 两次遍历
func (e *Environment) LookupVar(name string) (Object, string, bool) {
	for scope := e; scope != nil; scope = scope.outer {
		scope.mu.RLock()
		obj, ok := scope.store[name]
		if ok {
			var vt string
			if scope.varTypes != nil {
				vt = scope.varTypes[name]
			}
			scope.mu.RUnlock()
			return obj, vt, true
		}
		scope.mu.RUnlock()
	}
	return nil, "", false
}

// Rollback 回滚变量到上一次赋值前的值。
// 返回回滚后的旧值和是否成功（无历史时返回 false）。
func (e *Environment) Rollback(name string) (Object, bool) {
	scope := e.findScope(name)
	if scope == nil {
		return nil, false
	}
	scope.mu.Lock()
	defer scope.mu.Unlock()
	hist := scope.history[name]
	if len(hist) == 0 {
		return nil, false
	}
	oldVal := hist[len(hist)-1]
	scope.history[name] = hist[:len(hist)-1]
	scope.store[name] = oldVal
	return oldVal, true
}

// isConst 判断变量是否是常量。调用方必须已持有 e 的锁。
func (e *Environment) isConst(name string) bool {
	return e.consts[name]
}

// Names 返回当前环境及其外层作用域的所有变量名（供 REPL 补全用）。
// 内层同名变量优先，结果不重复。
func (e *Environment) Names() []string {
	seen := map[string]bool{}
	var out []string
	for scope := e; scope != nil; scope = scope.outer {
		scope.mu.RLock()
		for name := range scope.store {
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
		scope.mu.RUnlock()
	}
	return out
}

// Snapshot 返回当前作用域所有变量的只读副本（用于模块导出）
func (e *Environment) Snapshot() map[string]Object {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make(map[string]Object, len(e.store))
	for k, v := range e.store {
		out[k] = v
	}
	return out
}

// MarkPoint 全局时间点：记录某时刻所有变量的值
type MarkPoint struct {
	Vars map[string]Object
	Time int64 // 创建时刻（纳秒），用于排序和调试
	Name string
}

func (m *MarkPoint) Type() ObjectType { return "MARK" }
func (m *MarkPoint) Inspect() string {
	return "<mark " + m.Name + ">"
}

// SnapshotMark 创建当前环境的全局时间点
func (e *Environment) SnapshotMark(name string) *MarkPoint {
	return &MarkPoint{
		Vars: e.Snapshot(),
		Name: name,
	}
}

// RestoreMark 把环境恢复到某个时间点（只恢复快照里有的变量）
func (e *Environment) RestoreMark(m *MarkPoint) int {
	count := 0
	e.mu.Lock()
	defer e.mu.Unlock()
	for name, val := range m.Vars {
		if e.consts[name] {
			continue // 常量不恢复
		}
		e.store[name] = val
		count++
	}
	return count
}

// DiffMark 对比当前环境和时间点，返回变化的变量名列表
func (e *Environment) DiffMark(m *MarkPoint) []string {
	changed := []string{}
	seen := make(map[string]bool)

	e.mu.RLock()
	for name, oldVal := range m.Vars {
		seen[name] = true
		cur, ok := e.store[name]
		if !ok {
			changed = append(changed, name)
			continue
		}
		if oldVal.Inspect() != cur.Inspect() || oldVal.Type() != cur.Type() {
			changed = append(changed, name)
		}
	}
	for name := range e.store {
		if !seen[name] {
			changed = append(changed, name)
		}
	}
	e.mu.RUnlock()
	return changed
}
