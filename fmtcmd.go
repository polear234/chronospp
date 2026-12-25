//go:build !js

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"chronospp/ast"
	"chronospp/lexer"
	"chronospp/parser"
)

// cmdFmt 格式化脚本
func cmdFmt(args []string, stdout, stderr io.Writer) int {
	write := false
	check := false
	var files []string

	for _, a := range args {
		switch a {
		case "-w", "--write":
			write = true
		case "--check":
			check = true
		case "-h", "--help":
			fmt.Fprintln(stdout, `用法: chpp fmt <文件.chpp | 目录> [-w | --check]

统一代码风格：
  - 两空格缩进
  - 运算符两侧留空格
  - 逗号后留空格
  - 统一大括号位置

选项：
  -w, --write   直接写回文件
  --check       只检查是否需要格式化（需要时退出码 1）`)
			return 0
		default:
			if !strings.HasPrefix(a, "-") {
				files = append(files, a)
			}
		}
	}

	if len(files) == 0 {
		files = []string{"."}
	}

	var allFiles []string
	for _, f := range files {
		fi, err := os.Stat(f)
		if err != nil {
			fmt.Fprintf(stderr, "无法访问 %s: %v\n", f, err)
			continue
		}
		if fi.IsDir() {
			filepath.Walk(f, func(p string, info os.FileInfo, err error) error {
				if err != nil || info.IsDir() {
					return nil
				}
				if isScriptFile(p) {
					allFiles = append(allFiles, p)
				}
				return nil
			})
		} else {
			allFiles = append(allFiles, f)
		}
	}

	if len(allFiles) == 0 {
		fmt.Fprintln(stderr, "没有找到脚本文件")
		return 2
	}

	changed := 0
	for _, f := range allFiles {
		src, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		original := string(src)
		formatted, err := formatSource(original)
		if err != nil {
			fmt.Fprintf(stderr, "%s: 格式化失败（语法错误？）: %v\n", f, err)
			continue
		}

		if formatted == original {
			continue
		}
		changed++

		if check {
			fmt.Fprintf(stdout, "%s 需要格式化\n", f)
			continue
		}

		if write {
			if err := os.WriteFile(f, []byte(formatted), 0644); err != nil {
				fmt.Fprintf(stderr, "%s: 写入失败: %v\n", f, err)
				continue
			}
			fmt.Fprintf(stdout, "%s 已格式化\n", f)
		} else {
			// 不写回时输出到标准输出
			fmt.Fprint(stdout, formatted)
		}
	}

	if check && changed > 0 {
		fmt.Fprintf(stdout, "\n%d 个文件需要格式化\n", changed)
		return 1
	}
	if !write && !check && changed == 0 {
		fmt.Fprintln(stdout, "所有文件格式都正确 ✓")
	}
	if write {
		if changed == 0 {
			fmt.Fprintln(stdout, "所有文件格式都正确 ✓")
		} else {
			fmt.Fprintf(stdout, "格式化了 %d 个文件\n", changed)
		}
	}
	return 0
}

// formatSource 格式化源码
func formatSource(src string) (string, error) {
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		return "", fmt.Errorf("%s", strings.Join(p.Errors(), "; "))
	}

	f := &formatter{}
	f.formatProgram(prog)
	return f.buf.String(), nil
}

// formatter 把 AST 重新打印成规范格式
type formatter struct {
	buf    strings.Builder
	indent int
}

func (f *formatter) write(s string) { f.buf.WriteString(s) }

func (f *formatter) newline() {
	f.write("\n")
}

func (f *formatter) writeIndent() {
	for i := 0; i < f.indent; i++ {
		f.write("  ")
	}
}

// formatProgram 格式化整个程序
func (f *formatter) formatProgram(prog *ast.Program) {
	for _, stmt := range prog.Statements {
		f.formatStatement(stmt)
	}
}

// formatStatement 格式化一条语句
func (f *formatter) formatStatement(stmt ast.Statement) {
	switch s := stmt.(type) {
	case *ast.ImportStatement:
		f.writeIndent()
		f.write("import ")
		f.write(s.Module.String())
		if s.Alias != nil {
			f.write(" as ")
			f.write(s.Alias.Value)
		}
		f.newline()

	case *ast.ExportStatement:
		f.writeIndent()
		f.write("export ")
		if s.Value != nil {
			f.formatExpression(s.Value)
		}
		f.newline()

	case *ast.LetStatement:
		f.writeIndent()
		f.write("make ")
		if s.IsTraveller {
			f.write("traveller ")
		}
		if s.VarType != "" && s.VarType != "dict" && s.VarType != "array" {
			f.write(s.VarType)
			f.write(" ")
		}
		if s.Name != nil {
			f.write(s.Name.Value)
		}
		if s.Value != nil {
			f.write(" = ")
			f.formatExpression(s.Value)
		}
		f.newline()

	case *ast.ConstStatement:
		f.writeIndent()
		f.write("const ")
		if s.Name != nil {
			f.write(s.Name.Value)
		}
		if s.Value != nil {
			f.write(" = ")
			f.formatExpression(s.Value)
		}
		f.newline()

	case *ast.ReturnStatement:
		f.writeIndent()
		f.write("return")
		if s.ReturnValue != nil {
			f.write(" ")
			f.formatExpression(s.ReturnValue)
		}
		f.newline()

	case *ast.ExpressionStatement:
		f.writeIndent()
		f.formatExpression(s.Expression)
		f.newline()

	case *ast.BlockStatement:
		f.formatBlock(s)

	case *ast.BreakStatement:
		f.writeIndent()
		f.write("break")
		f.newline()

	case *ast.ContinueStatement:
		f.writeIndent()
		f.write("continue")
		f.newline()

	case *ast.ThrowStatement:
		f.writeIndent()
		f.write("throw ")
		if s.Value != nil {
			f.formatExpression(s.Value)
		}
		f.newline()

	case *ast.TryStatement:
		f.writeIndent()
		f.write("try ")
		f.formatBlock(s.Body)
		if s.CatchBody != nil {
			f.newline()
			f.writeIndent()
			f.write("catch (")
			if s.CatchVar != nil {
				f.write(s.CatchVar.Value)
			}
			f.write(") ")
			f.formatBlock(s.CatchBody)
		}
		if s.FinallyBody != nil {
			f.newline()
			f.writeIndent()
			f.write("finally ")
			f.formatBlock(s.FinallyBody)
		}
		f.newline()

	case *ast.TransactionStatement:
		f.writeIndent()
		f.write("transaction ")
		f.formatBlock(s.Body)
		f.newline()

	default:
		// 未知语句：原样用 String()
		f.writeIndent()
		f.write(stmt.String())
		f.newline()
	}
}

// formatBlock 格式化代码块
func (f *formatter) formatBlock(block *ast.BlockStatement) {
	if block == nil {
		f.write("{}")
		return
	}
	f.write("{")
	f.newline()
	f.indent++
	for _, stmt := range block.Statements {
		f.formatStatement(stmt)
	}
	f.indent--
	f.writeIndent()
	f.write("}")
}

// formatExpression 格式化表达式
func (f *formatter) formatExpression(expr ast.Expression) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.FunctionLiteral:
		f.write("fn")
		if e.Name != "" {
			f.write(" " + e.Name)
		}
		if len(e.TypeParams) > 0 {
			f.write("<" + strings.Join(e.TypeParams, ", ") + ">")
		}
		f.write("(")
		for i, p := range e.Parameters {
			if i > 0 {
				f.write(", ")
			}
			if p.TypeHint != "" {
				f.write(p.TypeHint + " ")
			}
			f.write(p.Value)
		}
		f.write(") ")
		f.formatBlock(e.Body)
		if e.Alternative != nil {
			f.write(" else ")
			f.formatBlock(e.Alternative)
		}

	case *ast.IfExpression:
		f.write("if ")
		f.formatExpression(e.Condition)
		f.write(" ")
		f.formatBlock(e.Consequence)
		if e.Alternative != nil {
			f.write(" else ")
			if inner, ok := e.Alternative.Statements[0].(*ast.ExpressionStatement); ok {
				if ie, ok2 := inner.Expression.(*ast.IfExpression); ok2 {
					f.formatExpression(ie)
					return
				}
			}
			f.formatBlock(e.Alternative)
		}

	case *ast.WhileExpression:
		f.write("while ")
		f.formatExpression(e.Condition)
		f.write(" ")
		f.formatBlock(e.Body)

	case *ast.ForExpression:
		f.write("for ")
		if e.Variable != nil {
			f.write(e.Variable.Value)
		}
		f.write(" in ")
		f.formatExpression(e.Iterable)
		f.write(" ")
		f.formatBlock(e.Body)
		if e.Alternative != nil {
			f.write(" else ")
			f.formatBlock(e.Alternative)
		}

	case *ast.CallExpression:
		f.formatExpression(e.Function)
		f.write("(")
		for i, a := range e.Arguments {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpression(a)
		}
		f.write(")")

	case *ast.MethodCallExpression:
		f.formatExpression(e.Object)
		f.write("." + e.Method + "(")
		for i, a := range e.Arguments {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpression(a)
		}
		f.write(")")

	case *ast.InfixExpression:
		f.formatExpression(e.Left)
		f.write(" " + e.Operator + " ")
		f.formatExpression(e.Right)

	case *ast.PrefixExpression:
		f.write(e.Operator)
		f.formatExpression(e.Right)

	case *ast.PostfixExpression:
		f.formatExpression(e.Operand)
		f.write(e.Operator)

	case *ast.AssignExpression:
		f.formatExpression(e.Left)
		f.write(" = ")
		f.formatExpression(e.Value)

	case *ast.IndexExpression:
		f.formatExpression(e.Left)
		f.write("[")
		f.formatExpression(e.Index)
		f.write("]")

	case *ast.PropertyExpression:
		f.formatExpression(e.Object)
		f.write("." + e.Property)

	case *ast.ArrayLiteral:
		f.write("{")
		for i, el := range e.Elements {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpression(el)
		}
		f.write("}")

	case *ast.HashLiteral:
		f.write("{")
		first := true
		for k, v := range e.Pairs {
			if !first {
				f.write(", ")
			}
			first = false
			f.formatExpression(k)
			f.write(": ")
			f.formatExpression(v)
		}
		f.write("}")

	case *ast.ClassLiteral:
		f.write("class ")
		if e.Name != nil {
			f.write(e.Name.Value)
		}
		if e.SuperClass != nil {
			f.write(" extends ")
			f.formatExpression(e.SuperClass)
		}
		f.write(" {")
		f.newline()
		f.indent++
		for name, m := range e.Methods {
			f.writeIndent()
			m.Name = name
			f.formatExpression(m)
			f.newline()
		}
		f.indent--
		f.writeIndent()
		f.write("}")

	case *ast.NewExpression:
		f.write("new ")
		f.formatExpression(e.Class)
		f.write("(")
		for i, a := range e.Arguments {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpression(a)
		}
		f.write(")")

	case *ast.MatchExpression:
		f.write("match (")
		f.formatExpression(e.Value)
		f.write(") {")
		f.newline()
		f.indent++
		for _, c := range e.Cases {
			f.writeIndent()
			f.write("case ")
			f.formatExpression(c.Condition)
			f.write(": ")
			f.formatBlock(c.Body)
			f.newline()
		}
		if e.Default != nil {
			f.writeIndent()
			f.write("default: ")
			f.formatBlock(e.Default)
			f.newline()
		}
		f.indent--
		f.writeIndent()
		f.write("}")

	case *ast.Identifier:
		f.write(e.Value)

	case *ast.IntegerLiteral:
		f.write(fmt.Sprintf("%d", e.Value))

	case *ast.FloatLiteral:
		f.write(fmt.Sprintf("%g", e.Value))

	case *ast.StringLiteral:
		f.write(fmt.Sprintf("%q", e.Value))

	case *ast.BooleanLiteral:
		if e.Value {
			f.write("true")
		} else {
			f.write("false")
		}

	case *ast.NilLiteral:
		f.write("nil")

	case *ast.ThisExpression:
		f.write("this")

	case *ast.SuperExpression:
		f.write("super")

	default:
		f.write(expr.String())
	}
}
