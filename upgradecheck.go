//go:build !js

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"chronospp/ast"
	"chronospp/lexer"
	"chronospp/parser"
)

// 兼容性规则：语言演进过程中废弃或改变的用法
type compatRule struct {
	Name    string
	Level   string // "error" / "warn"
	Since   string // 从哪个版本开始
	Check   func(prog *ast.Program) []compatHit
	Advice  string
}

type compatHit struct {
	Line int
	What string
}

// compatRules 全部兼容性规则
var compatRules = []compatRule{
	{
		Name:   "let 关键字",
		Level:  "warn",
		Since:  "1.8.0",
		Advice: "改用 make，let 只是兼容保留",
		Check: func(prog *ast.Program) []compatHit {
			var hits []compatHit
			inspectNode(prog, func(n ast.Node) bool {
				if ls, ok := n.(*ast.LetStatement); ok {
					if ls.Token.Literal == "let" {
						hits = append(hits, compatHit{ls.Token.Line, "let " + ls.Name.Value})
					}
				}
				return true
			})
			return hits
		},
	},
	{
		Name:   ".px 脚本后缀",
		Level:  "warn",
		Since:  "0.3.0",
		Advice: "改用 .chpp（.px 仍兼容但不推荐）",
		Check:  nil, // 文件级检查，在下面单独处理
	},
	{
		Name:   "print 用于结构化输出",
		Level:  "info",
		Since:  "1.9.0",
		Advice: "需要精确控制格式时用 prints << ... << endl",
		Check: func(prog *ast.Program) []compatHit {
			var hits []compatHit
			inspectNode(prog, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpression)
				if !ok {
					return true
				}
				if id, ok2 := call.Function.(*ast.Identifier); ok2 && id.Value == "print" {
					if len(call.Arguments) > 6 {
						hits = append(hits, compatHit{call.Token.Line,
							fmt.Sprintf("print 传了 %d 个参数", len(call.Arguments))})
					}
				}
				return true
			})
			return hits
		},
	},
	{
		Name:   "make 无类型标注且未赋初值",
		Level:  "error",
		Since:  "1.9.0",
		Advice: "必须先声明类型，比如 make int x",
		Check: func(prog *ast.Program) []compatHit {
			var hits []compatHit
			inspectNode(prog, func(n ast.Node) bool {
				ls, ok := n.(*ast.LetStatement)
				if !ok {
					return true
				}
				if ls.VarType == "" && ls.Value == nil {
					hits = append(hits, compatHit{ls.Token.Line,
						"make " + ls.Name.Value + "（无类型无初值）"})
				}
				return true
			})
			return hits
		},
	},
}

// cmdCheckUpgrade 升级兼容性检查
func cmdCheckUpgrade(args []string, stdout, stderr io.Writer) int {
	fromVer, toVer := "", ""
	var files []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--from":
			if i+1 < len(args) {
				fromVer = args[i+1]
				i++
			}
		case "--to":
			if i+1 < len(args) {
				toVer = args[i+1]
				i++
			}
		case "-h", "--help":
			fmt.Fprintln(stdout, `用法: chpp check-upgrade <文件|目录> [--from 版本] [--to 版本]

检查代码在新版本下是否还能正常工作。

示例：
  chpp check-upgrade src/
  chpp check-upgrade app.chpp --from 1.8.0 --to 2.0.0

检查内容：
  - 废弃的语法（let 等）
  - 行为变化（无类型声明）
  - 平台建议（.px 后缀）`)
			return 0
		default:
			if !strings.HasPrefix(args[i], "-") {
				files = append(files, args[i])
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

	if fromVer == "" {
		fromVer = "(当前)"
	}
	if toVer == "" {
		toVer = "最新"
	}

	fmt.Fprintf(stdout, "兼容性检查 %s → %s\n\n", fromVer, toVer)

	totalIssues := 0
	filesWithIssues := 0

	for _, f := range allFiles {
		src, err := os.ReadFile(f)
		if err != nil {
			continue
		}

		var fileIssues []string

		// 规则：.px 后缀
		if strings.HasSuffix(f, ".px") {
			fileIssues = append(fileIssues, "⚠ 文件后缀 .px 已不推荐，建议改成 .chpp")
		}

		p := parser.New(lexer.New(string(src)))
		prog := p.ParseProgram()
		if len(p.Errors()) > 0 {
			fileIssues = append(fileIssues, fmt.Sprintf("✗ 语法错误（%d 个），新版本可能无法解析", len(p.Errors())))
		} else {
			for _, rule := range compatRules {
				if rule.Check == nil {
					continue
				}
				hits := rule.Check(prog)
				if len(hits) == 0 {
					continue
				}
				icon := "⚠"
				if rule.Level == "error" {
					icon = "✗"
				} else if rule.Level == "info" {
					icon = "ℹ"
				}
				// 合并同类
				var lines []string
				for _, h := range hits {
					lines = append(lines, fmt.Sprintf("%d", h.Line))
				}
				if len(lines) > 5 {
					lines = append(lines[:5], "...")
				}
				fileIssues = append(fileIssues, fmt.Sprintf("%s %s（第 %s 行，自 %s 起）\n     → %s",
					icon, rule.Name, strings.Join(lines, ","), rule.Since, rule.Advice))
				totalIssues += len(hits)
			}
		}

		if len(fileIssues) == 0 {
			continue
		}
		filesWithIssues++
		fmt.Fprintf(stdout, "%s\n", f)
		for _, iss := range fileIssues {
			fmt.Fprintf(stdout, "  %s\n", iss)
		}
		fmt.Fprintln(stdout)
	}

	if filesWithIssues == 0 {
		fmt.Fprintf(stdout, "检查了 %d 个文件，全部兼容 ✓\n", len(allFiles))
		return 0
	}

	fmt.Fprintf(stdout, "检查了 %d 个文件，%d 个有问题（%d 处）\n",
		len(allFiles), filesWithIssues, totalIssues)

	// 按严重程度决定退出码
	return 1
}

// 保持 sort 导入使用
var _ = sort.Strings
