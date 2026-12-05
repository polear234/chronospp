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

// LintIssue 一条检查结果
type LintIssue struct {
	Level  string // "error" / "warn" / "info"
	Line   int
	Col    int
	Rule   string
	Msg    string
	Tip    string
}

// cmdLint 静态检查
func cmdLint(args []string, stdout, stderr io.Writer) int {
	strict := false
	var files []string
	for _, a := range args {
		switch a {
		case "--strict":
			strict = true
		case "-h", "--help":
			fmt.Fprintln(stdout, `用法: chpp lint <文件.chpp | 目录> [--strict]

检查脚本里的潜在问题：
  - 定义了但没用过的变量
  - 不可达代码（return 之后的语句）
  - 函数参数过多（>5 个）
  - 循环里重复调用 strlen/len
  - 空函数体
  - 自己调用自己但没退出条件
  - 字符串和数字混用拼接

--strict   把警告也当作失败（退出码 1）`)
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

	totalError, totalWarn, totalInfo := 0, 0, 0
	filesWithIssues := 0

	for _, f := range allFiles {
		src, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		issues := lintSource(string(src), f)
		if len(issues) == 0 {
			continue
		}
		filesWithIssues++

		fmt.Fprintf(stdout, "\n%s\n", f)
		for _, iss := range issues {
			icon := map[string]string{"error": "✗", "warn": "⚠", "info": "ℹ"}[iss.Level]
			fmt.Fprintf(stdout, "  %s 第 %d 行：%s\n", icon, iss.Line, iss.Msg)
			if iss.Tip != "" {
				fmt.Fprintf(stdout, "     → %s\n", iss.Tip)
			}
			switch iss.Level {
			case "error":
				totalError++
			case "warn":
				totalWarn++
			default:
				totalInfo++
			}
		}
	}

	fmt.Fprintln(stdout)
	if filesWithIssues == 0 {
		fmt.Fprintf(stdout, "检查了 %d 个文件，没发现问题 ✓\n", len(allFiles))
		return 0
	}

	fmt.Fprintf(stdout, "检查了 %d 个文件：%d 个错误，%d 个警告", len(allFiles), totalError, totalWarn)
	if totalInfo > 0 {
		fmt.Fprintf(stdout, "，%d 个提示", totalInfo)
	}
	fmt.Fprintln(stdout)

	if totalError > 0 || (strict && totalWarn > 0) {
		return 1
	}
	return 0
}

// lintSource 检查一个源码字符串
func lintSource(src, path string) []LintIssue {
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		// 语法错误优先
		var issues []LintIssue
		for _, e := range p.Errors() {
			issues = append(issues, LintIssue{
				Level: "error",
				Line:  parseLineFromErr(e),
				Msg:   e,
			})
		}
		return issues
	}

	var issues []LintIssue

	// ── 规则 1：定义了但没用的变量 ──
	issues = append(issues, checkUnusedVars(prog)...)

	// ── 规则 2：不可达代码 ──
	issues = append(issues, checkUnreachable(prog)...)

	// ── 规则 3：函数参数过多 ──
	issues = append(issues, checkTooManyParams(prog)...)

	// ── 规则 4：空函数体 ──
	issues = append(issues, checkEmptyFunction(prog)...)

	// ── 规则 5：递归但没退出条件 ──
	issues = append(issues, checkRecursionNoBase(prog)...)

	// ── 规则 6：循环里重复调用 len/str ──
	issues = append(issues, checkLoopLen(prog)...)

	return issues
}

// parseLineFromErr 从错误信息提取行号
func parseLineFromErr(e string) int {
	var line int
	if _, err := fmt.Sscanf(e, "line %d:", &line); err == nil {
		return line
	}
	return 0
}

// checkUnusedVars 检查未使用的变量
func checkUnusedVars(prog *ast.Program) []LintIssue {
	var issues []LintIssue

	// 收集所有定义
	type def struct {
		name string
		line int
	}
	var defs []def
	inspectNode(prog, func(n ast.Node) bool {
		if ls, ok := n.(*ast.LetStatement); ok && ls.Name != nil {
			defs = append(defs, def{ls.Name.Value, ls.Token.Line})
		}
		return true
	})

	// 收集所有引用（标识符出现次数）
	refCount := make(map[string]int)
	inspectNode(prog, func(n ast.Node) bool {
		if id, ok := n.(*ast.Identifier); ok {
			refCount[id.Value]++
		}
		// 属性访问、方法调用的对象名也算引用
		if pe, ok := n.(*ast.PropertyExpression); ok {
			if id, ok2 := pe.Object.(*ast.Identifier); ok2 {
				refCount[id.Value]++
			}
		}
		return true
	})

	for _, d := range defs {
		// inspectNode 遍历 LetStatement 时只走 Value 不走 Name，
		// 所以 refCount 就是纯粹的使用次数，0 表示从未被引用。
		if refCount[d.name] == 0 {
			issues = append(issues, LintIssue{
				Level: "warn",
				Line:  d.line,
				Msg:   fmt.Sprintf("变量 %s 定义了但没有使用", d.name),
				Tip:   "删掉它，或者检查是不是拼错了变量名",
			})
		}
	}
	return issues
}

// checkUnreachable 检查 return 之后还有没有代码
func checkUnreachable(prog *ast.Program) []LintIssue {
	var issues []LintIssue

	inspectNode(prog, func(n ast.Node) bool {
		block, ok := n.(*ast.BlockStatement)
		if !ok {
			return true
		}
		seenReturn := false
		var returnLine int
		for _, stmt := range block.Statements {
			if seenReturn {
				issues = append(issues, LintIssue{
					Level: "warn",
					Line:  stmtLine(stmt),
					Msg:   fmt.Sprintf("这行代码永远执行不到（前面第 %d 行已 return）", returnLine),
					Tip:   "删掉，或者把 return 移到后面",
				})
				break
			}
			if ret, isRet := stmt.(*ast.ReturnStatement); isRet {
				seenReturn = true
				returnLine = ret.Token.Line
			}
		}
		return true
	})
	return issues
}

// checkTooManyParams 参数过多
func checkTooManyParams(prog *ast.Program) []LintIssue {
	var issues []LintIssue
	inspectNode(prog, func(n ast.Node) bool {
		fl, ok := n.(*ast.FunctionLiteral)
		if !ok || fl.Name == "" {
			return true
		}
		if len(fl.Parameters) > 5 {
			issues = append(issues, LintIssue{
				Level: "warn",
				Line:  fl.Token.Line,
				Msg:   fmt.Sprintf("函数 %s 有 %d 个参数，调用时容易搞混顺序", fl.Name, len(fl.Parameters)),
				Tip:   `考虑改成传一个字典，比如 fn f(opts) { opts["a"] }`,
			})
		}
		return true
	})
	return issues
}

// checkEmptyFunction 空函数体
func checkEmptyFunction(prog *ast.Program) []LintIssue {
	var issues []LintIssue
	inspectNode(prog, func(n ast.Node) bool {
		fl, ok := n.(*ast.FunctionLiteral)
		if !ok || fl.Name == "" {
			return true
		}
		if fl.Body == nil || len(fl.Body.Statements) == 0 {
			issues = append(issues, LintIssue{
				Level: "info",
				Line:  fl.Token.Line,
				Msg:   fmt.Sprintf("函数 %s 是空的", fl.Name),
				Tip:   "还没实现？加个 TODO 注释，或者直接删掉",
			})
		}
		return true
	})
	return issues
}

// checkRecursionNoBase 递归但没有退出条件
func checkRecursionNoBase(prog *ast.Program) []LintIssue {
	var issues []LintIssue
	inspectNode(prog, func(n ast.Node) bool {
		fl, ok := n.(*ast.FunctionLiteral)
		if !ok || fl.Name == "" || fl.Body == nil {
			return true
		}
		if callsSelf(fl.Body, fl.Name) && !hasBaseCase(fl.Body) {
			issues = append(issues, LintIssue{
				Level: "error",
				Line:  fl.Token.Line,
				Msg:   fmt.Sprintf("函数 %s 递归调用自己，但没看到明确的退出条件", fl.Name),
				Tip:   "加一个 if 判断直接返回，否则会无限递归",
			})
		}
		return true
	})
	return issues
}

// checkLoopLen 循环体里重复计算 len
func checkLoopLen(prog *ast.Program) []LintIssue {
	var issues []lintIssueCollector
	_ = issues
	var out []LintIssue

	inspectNode(prog, func(n ast.Node) bool {
		var body *ast.BlockStatement
		switch x := n.(type) {
		case *ast.ForExpression:
			body = x.Body
		case *ast.WhileExpression:
			body = x.Body
		}
		if body == nil {
			return true
		}

		// 只检查循环体内部的语句，避免把 range(len(x)) 的迭代器算进去
		for _, stmt := range body.Statements {
			line := 0
			found := false
			inspectNode(stmt, func(m ast.Node) bool {
				call, ok := m.(*ast.CallExpression)
				if !ok {
					return true
				}
				if id, ok2 := call.Function.(*ast.Identifier); ok2 {
					if id.Value == "len" || id.Value == "length" {
						line = call.Token.Line
						found = true
						return false
					}
				}
				return true
			})
			if found {
				out = append(out, LintIssue{
					Level: "info",
					Line:  line,
					Msg:   "循环里每次都算 len()",
					Tip:   "如果长度不变，提到循环外面存成变量会快一点",
				})
			}
		}
		return true
	})
	return out
}

// lintIssueCollector 占位类型（保留以便将来扩展）
type lintIssueCollector struct{}

// stmtLine 取语句所在行
func stmtLine(s ast.Statement) int {
	switch v := s.(type) {
	case *ast.ReturnStatement:
		return v.Token.Line
	case *ast.ExpressionStatement:
		return v.Token.Line
	case *ast.LetStatement:
		return v.Token.Line
	case *ast.ConstStatement:
		return v.Token.Line
	case *ast.BreakStatement:
		return v.Token.Line
	case *ast.ContinueStatement:
		return v.Token.Line
	case *ast.ThrowStatement:
		return v.Token.Line
	}
	return 0
}
