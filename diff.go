//go:build !js

package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"chronospp/ast"
	"chronospp/lexer"
	"chronospp/parser"
)

// scriptShape 脚本的语义快照
type scriptShape struct {
	Functions map[string]*funcShape
	Classes   map[string]*classShape
	Globals   map[string]string // 变量名 → 初值描述
	Calls     map[string]int    // 被调用的次数
}

// funcShape 函数签名
type funcShape struct {
	Name       string
	Params     []string
	ParamTypes []string
	ReturnType string
	BodyHash   string // 函数体指纹（用于检测实现变化）
	Line       int
	BodyLines  int
}

// classShape 类结构
type classShape struct {
	Name       string
	Methods    []string
	Properties []string
	SuperClass string
}

// cmdDiff 比较两个版本的语义差异
func cmdDiff(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		fmt.Fprintln(stderr, "用法: chpp diff <旧文件> <新文件>")
		return 2
	}

	oldPath, newPath := args[0], args[1]

	oldShape, err := parseShape(oldPath)
	if err != nil {
		fmt.Fprintf(stderr, "解析 %s 失败: %v\n", oldPath, err)
		return 1
	}
	newShape, err := parseShape(newPath)
	if err != nil {
		fmt.Fprintf(stderr, "解析 %s 失败: %v\n", newPath, err)
		return 1
	}

	fmt.Fprintf(stdout, "比较 %s → %s\n\n", oldPath, newPath)

	changes := 0

	// 1. 删除的函数
	for name, of := range oldShape.Functions {
		if _, ok := newShape.Functions[name]; !ok {
			changes++
			fmt.Fprintf(stdout, "【删除】函数 %s\n", name)
			fmt.Fprintf(stdout, "  原定义在第 %d 行（%d 行代码）\n", of.Line, of.BodyLines)
			if cnt := oldShape.Calls[name]; cnt > 0 {
				fmt.Fprintf(stdout, "  ⚠ 还有 %d 处引用 → 运行时会崩！\n", cnt)
			}
			fmt.Fprintln(stdout)
		}
	}

	// 2. 新增的函数
	for name, nf := range newShape.Functions {
		if _, ok := oldShape.Functions[name]; !ok {
			changes++
			fmt.Fprintf(stdout, "【新增】函数 %s\n", name)
			fmt.Fprintf(stdout, "  定义在第 %d 行（%d 行代码）\n", nf.Line, nf.BodyLines)
			if cnt := newShape.Calls[name]; cnt == 0 {
				fmt.Fprintf(stdout, "  提示：还没有调用方（可能是死代码）\n")
			}
			fmt.Fprintln(stdout)
		}
	}

	// 3. 签名变化
	for name, nf := range newShape.Functions {
		of, ok := oldShape.Functions[name]
		if !ok {
			continue
		}
		if sigChanged(of, nf) {
			changes++
			fmt.Fprintf(stdout, "【签名变化】函数 %s\n", name)
			fmt.Fprintf(stdout, "  旧：%s\n", sigDesc(of))
			fmt.Fprintf(stdout, "  新：%s\n", sigDesc(nf))
			if cnt := newShape.Calls[name]; cnt > 0 {
				fmt.Fprintf(stdout, "  ⚠ 有 %d 处调用需要检查参数\n", cnt)
			}
			fmt.Fprintln(stdout)
		}

		// 4. 实现变化（签名不变但内容变了）
		if !sigChanged(of, nf) && of.BodyHash != nf.BodyHash {
			changes++
			fmt.Fprintf(stdout, "【实现变化】函数 %s（签名未变）\n", name)
			fmt.Fprintf(stdout, "  第 %d 行，%d 行 → %d 行代码\n", nf.Line, of.BodyLines, nf.BodyLines)
			fmt.Fprintln(stdout)
		}
	}

	// 5. 类变化
	for name, oc := range oldShape.Classes {
		nc, ok := newShape.Classes[name]
		if !ok {
			changes++
			fmt.Fprintf(stdout, "【删除】类 %s\n\n", name)
			continue
		}
		if diff := diffClasses(oc, nc); len(diff) > 0 {
			changes++
			fmt.Fprintf(stdout, "【类变化】%s\n", name)
			for _, d := range diff {
				fmt.Fprintf(stdout, "  · %s\n", d)
			}
			fmt.Fprintln(stdout)
		}
	}
	for name := range newShape.Classes {
		if _, ok := oldShape.Classes[name]; !ok {
			changes++
			fmt.Fprintf(stdout, "【新增】类 %s\n\n", name)
		}
	}

	// 6. 全局变量
	for name, ov := range oldShape.Globals {
		nv, ok := newShape.Globals[name]
		if !ok {
			changes++
			fmt.Fprintf(stdout, "【删除】全局变量 %s（原值 %s）\n\n", name, ov)
		} else if ov != nv {
			changes++
			fmt.Fprintf(stdout, "【值变化】全局变量 %s：%s → %s\n\n", name, ov, nv)
		}
	}
	for name, nv := range newShape.Globals {
		if _, ok := oldShape.Globals[name]; !ok {
			changes++
			fmt.Fprintf(stdout, "【新增】全局变量 %s = %s\n\n", name, nv)
		}
	}

	// 总结
	fmt.Fprintf(stdout, "─────────────────────────────────────\n")
	if changes == 0 {
		fmt.Fprintln(stdout, "两个版本的语义结构完全一致。")
		return 0
	}
	fmt.Fprintf(stdout, "共 %d 处语义变更\n", changes)

	// 检测破坏性变更
	if hasBreaking(oldShape, newShape) {
		fmt.Fprintln(stdout, "\n⚠ 包含破坏性变更（删除的函数仍有引用，或签名不兼容）")
	}
	return 0
}

// parseShape 解析文件得到语义快照
func parseShape(path string) (*scriptShape, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p := parser.New(lexer.New(string(src)))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(p.Errors(), "; "))
	}

	shape := &scriptShape{
		Functions: make(map[string]*funcShape),
		Classes:   make(map[string]*classShape),
		Globals:   make(map[string]string),
		Calls:     make(map[string]int),
	}

	for _, stmt := range prog.Statements {
		// 函数/类定义在 ExpressionStatement 里
		if es, ok := stmt.(*ast.ExpressionStatement); ok {
			switch ex := es.Expression.(type) {
			case *ast.FunctionLiteral:
				shape.addFunction(ex)
			case *ast.ClassLiteral:
				shape.addClass(ex)
			}
		}
		// 变量定义
		if ls, ok := stmt.(*ast.LetStatement); ok {
			if fl, ok := ls.Value.(*ast.FunctionLiteral); ok {
				fl.Name = ls.Name.Value
				shape.addFunction(fl)
			} else {
				shape.Globals[ls.Name.Value] = literalDesc(ls.Value)
			}
		}
		if cs, ok := stmt.(*ast.ConstStatement); ok {
			shape.Globals[cs.Name.Value] = literalDesc(cs.Value)
		}
	}

	// 统计所有调用
	inspectNode(prog, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpression); ok {
			name := exprDesc(call.Function)
			shape.Calls[name]++
		}
		if mc, ok := n.(*ast.MethodCallExpression); ok {
			shape.Calls[mc.Method]++
		}
		return true
	})

	return shape, nil
}

// addFunction 记录函数签名
func (s *scriptShape) addFunction(fl *ast.FunctionLiteral) {
	if fl.Name == "" {
		return
	}
	fs := &funcShape{
		Name:       fl.Name,
		ReturnType: fl.ReturnType,
		Line:       fl.Token.Line,
	}
	for _, p := range fl.Parameters {
		fs.Params = append(fs.Params, p.Value)
		fs.ParamTypes = append(fs.ParamTypes, p.TypeHint)
	}
	// 函数体指纹
	fs.BodyHash = bodyFingerprint(fl.Body)
	fs.BodyLines = countLines(fl.Body)
	s.Functions[fl.Name] = fs
}

// addClass 记录类结构
func (s *scriptShape) addClass(cl *ast.ClassLiteral) {
	if cl.Name == nil {
		return
	}
	cs := &classShape{Name: cl.Name.Value}
	for name := range cl.Methods {
		cs.Methods = append(cs.Methods, name)
	}
	sort.Strings(cs.Methods)
	for name := range cl.Properties {
		cs.Properties = append(cs.Properties, name)
	}
	sort.Strings(cs.Properties)
	if cl.SuperClass != nil {
		cs.SuperClass = exprDesc(cl.SuperClass)
	}
	s.Classes[cl.Name.Value] = cs
}

// bodyFingerprint 函数体指纹（忽略空白差异）
func bodyFingerprint(block *ast.BlockStatement) string {
	if block == nil {
		return ""
	}
	var sb strings.Builder
	inspectNode(block, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Identifier:
			sb.WriteString("I:" + x.Value + ";")
		case *ast.StringLiteral:
			sb.WriteString("S:" + x.Value + ";")
		case *ast.IntegerLiteral:
			sb.WriteString(fmt.Sprintf("N:%d;", x.Value))
		case *ast.FloatLiteral:
			sb.WriteString(fmt.Sprintf("F:%g;", x.Value))
		case *ast.InfixExpression:
			sb.WriteString("OP:" + x.Operator + ";")
		case *ast.PrefixExpression:
			sb.WriteString("PRE:" + x.Operator + ";")
		case *ast.PostfixExpression:
			sb.WriteString("POST:" + x.Operator + ";")
		}
		return true
	})
	return sb.String()
}

// countLines 估算块内代码行数
func countLines(block *ast.BlockStatement) int {
	if block == nil || len(block.Statements) == 0 {
		return 0
	}
	first := block.Statements[0].TokenLiteral()
	_ = first
	return len(block.Statements)
}

// sigChanged 签名是否变化
func sigChanged(old, new *funcShape) bool {
	if old.ReturnType != new.ReturnType {
		return true
	}
	if len(old.Params) != len(new.Params) {
		return true
	}
	for i := range old.Params {
		if old.ParamTypes[i] != new.ParamTypes[i] {
			return true
		}
	}
	return false
}

// sigDesc 签名描述
func sigDesc(f *funcShape) string {
	var ps []string
	for i, p := range f.Params {
		if i < len(f.ParamTypes) && f.ParamTypes[i] != "" {
			ps = append(ps, f.ParamTypes[i]+" "+p)
		} else {
			ps = append(ps, p)
		}
	}
	ret := ""
	if f.ReturnType != "" {
		ret = " → " + f.ReturnType
	}
	return fmt.Sprintf("%s(%s)%s", f.Name, strings.Join(ps, ", "), ret)
}

// diffClasses 比较两个类
func diffClasses(old, new *classShape) []string {
	var diffs []string
	if old.SuperClass != new.SuperClass {
		diffs = append(diffs, fmt.Sprintf("父类：%s → %s", old.SuperClass, new.SuperClass))
	}
	diffs = append(diffs, diffStrSlices("方法", old.Methods, new.Methods)...)
	diffs = append(diffs, diffStrSlices("属性", old.Properties, new.Properties)...)
	return diffs
}

// diffStrSlices 比较两个字符串集合
func diffStrSlices(label string, old, new []string) []string {
	var diffs []string
	oldSet := make(map[string]bool)
	newSet := make(map[string]bool)
	for _, s := range old {
		oldSet[s] = true
	}
	for _, s := range new {
		newSet[s] = true
	}
	for _, s := range old {
		if !newSet[s] {
			diffs = append(diffs, fmt.Sprintf("删除%s %s", label, s))
		}
	}
	for _, s := range new {
		if !oldSet[s] {
			diffs = append(diffs, fmt.Sprintf("新增%s %s", label, s))
		}
	}
	return diffs
}

// hasBreaking 是否有破坏性变更
func hasBreaking(old, new *scriptShape) bool {
	// 删除的函数仍有引用
	for name := range old.Functions {
		if _, ok := new.Functions[name]; !ok {
			if new.Calls[name] > 0 {
				return true
			}
		}
	}
	// 签名变化且仍有调用
	for name, nf := range new.Functions {
		of, ok := old.Functions[name]
		if ok && sigChanged(of, nf) && new.Calls[name] > 0 {
			return true
		}
	}
	return false
}
