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

// fileStats 单个文件的统计
type fileStats struct {
	Path      string
	TotalLines int
	CodeLines  int
	CommentLines int
	BlankLines int
	Functions []funcStats
	MaxComplexity int
}

// funcStats 函数统计
type funcStats struct {
	Name       string
	File       string
	Line       int
	Lines      int
	Complexity int // 圈复杂度
}

// dupPair 重复代码对
type dupPair struct {
	FileA string
	LineA int
	FileB string
	LineB int
	Lines int
	Similar float64
}

// cmdStats 代码统计与健康度
func cmdStats(args []string, stdout, stderr io.Writer) int {
	dir := "."
	if len(args) > 0 {
		dir = args[0]
	}

	files, err := collectScriptFiles(dir)
	if err != nil || len(files) == 0 {
		fmt.Fprintf(stderr, "在 %s 下没找到脚本文件\n", dir)
		return 1
	}

	var all []*fileStats
	var allFuncs []funcStats

	for _, f := range files {
		st := analyzeFileStats(f)
		if st == nil {
			continue
		}
		all = append(all, st)
		allFuncs = append(allFuncs, st.Functions...)
	}

	printStatsReport(stdout, dir, all, allFuncs)
	return 0
}

// collectScriptFiles 收集所有脚本文件
func collectScriptFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			base := filepath.Base(path)
			if strings.HasPrefix(base, ".") || base == "node_modules" || base == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if isScriptFile(path) {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

// analyzeFileStats 分析单个文件
func analyzeFileStats(path string) *fileStats {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	text := string(src)
	lines := strings.Split(text, "\n")

	st := &fileStats{
		Path:       path,
		TotalLines: len(lines),
	}

	// 统计代码/注释/空行
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		switch {
		case trimmed == "":
			st.BlankLines++
		case strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#"):
			st.CommentLines++
		default:
			st.CodeLines++
		}
	}

	// 解析 AST 找函数
	p := parser.New(lexer.New(text))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		return st // 解析失败就只报行数
	}

	inspectNode(prog, func(n ast.Node) bool {
		fl, ok := n.(*ast.FunctionLiteral)
		if !ok || fl.Name == "" {
			return true
		}
		fs := funcStats{
			Name: fl.Name,
			File: path,
			Line: fl.Token.Line,
		}
		if fl.Body != nil {
			fs.Lines = len(fl.Body.Statements)
		}
		fs.Complexity = cyclomaticComplexity(fl.Body)
		st.Functions = append(st.Functions, fs)
		if fs.Complexity > st.MaxComplexity {
			st.MaxComplexity = fs.Complexity
		}
		return true
	})

	return st
}

// cyclomaticComplexity 计算圈复杂度
// 基础 1 + 每个 if/for/while/match case/&&/||
func cyclomaticComplexity(body *ast.BlockStatement) int {
	if body == nil {
		return 1
	}
	c := 1
	inspectNode(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IfExpression:
			c++
			if x.Alternative != nil {
				c++
			}
		case *ast.ForExpression:
			c++
		case *ast.WhileExpression:
			c++
		case *ast.MatchExpression:
			c += len(x.Cases)
		case *ast.InfixExpression:
			if x.Operator == "&&" || x.Operator == "||" || x.Operator == "and" || x.Operator == "or" {
				c++
			}
		}
		return true
	})
	return c
}

// printStatsReport 打印统计报告
func printStatsReport(w io.Writer, dir string, files []*fileStats, funcs []funcStats) {
	var totalLines, totalCode, totalComment, totalBlank int
	for _, f := range files {
		totalLines += f.TotalLines
		totalCode += f.CodeLines
		totalComment += f.CommentLines
		totalBlank += f.BlankLines
	}

	fmt.Fprintf(w, "代码统计：%s\n", dir)
	fmt.Fprintln(w, "─────────────────────────────────────")
	fmt.Fprintf(w, "文件数        %d\n", len(files))
	fmt.Fprintf(w, "总行数        %d\n", totalLines)
	if totalLines > 0 {
		fmt.Fprintf(w, "代码行        %d  (%.0f%%)\n", totalCode, pct(totalCode, totalLines))
		fmt.Fprintf(w, "注释行        %d  (%.0f%%)\n", totalComment, pct(totalComment, totalLines))
		fmt.Fprintf(w, "空行          %d  (%.0f%%)\n", totalBlank, pct(totalBlank, totalLines))
	}
	fmt.Fprintf(w, "函数数        %d\n", len(funcs))

	// 复杂度 TOP 5
	if len(funcs) > 0 {
		sorted := make([]funcStats, len(funcs))
		copy(sorted, funcs)
		sort.Slice(sorted, func(i, j int) bool {
			return sorted[i].Complexity > sorted[j].Complexity
		})

		fmt.Fprintf(w, "\n复杂度 TOP 5：\n")
		for i, f := range sorted {
			if i >= 5 {
				break
			}
			mark := ""
			if f.Complexity > 10 {
				mark = " ⚠ 过高"
			} else if f.Complexity > 7 {
				mark = " · 偏高"
			}
			fmt.Fprintf(w, "  %-28s 圈复杂度 %-3d%s\n",
				fmt.Sprintf("%s:%s", filepath.Base(f.File), f.Name), f.Complexity, mark)
		}
	}

	// 最长函数
	if len(funcs) > 0 {
		longest := funcs[0]
		for _, f := range funcs {
			if f.Lines > longest.Lines {
				longest = f
			}
		}
		if longest.Lines > 50 {
			fmt.Fprintf(w, "\n最长的函数：%s（%d 条语句）⚠ 建议拆分\n", longest.Name, longest.Lines)
		}
	}

	// 平均函数长度
	if len(funcs) > 0 {
		total := 0
		for _, f := range funcs {
			total += f.Lines
		}
		avg := total / len(funcs)
		fmt.Fprintf(w, "\n函数平均长度  %d 条语句\n", avg)
	}

	// 注释率评估
	if totalLines > 0 {
		ratio := pct(totalComment, totalLines)
		fmt.Fprintf(w, "注释率        %.0f%%", ratio)
		switch {
		case ratio < 5:
			fmt.Fprint(w, "  ⚠ 偏低，建议补充关键逻辑的说明")
		case ratio > 40:
			fmt.Fprint(w, "  · 偏高，注意注释是否与代码同步")
		default:
			fmt.Fprint(w, "  ✓ 合理")
		}
		fmt.Fprintln(w)
	}

	// 重复代码检测
	dups := findDuplicateBlocks(files)
	if len(dups) > 0 {
		fmt.Fprintf(w, "\n重复代码：发现 %d 处相似片段（>5 行）\n", len(dups))
		for i, d := range dups {
			if i >= 3 {
				fmt.Fprintf(w, "  ... 还有 %d 处\n", len(dups)-3)
				break
			}
			fmt.Fprintf(w, "  %s:%d  ≈  %s:%d  （%d 行，%.0f%% 相似）\n",
				filepath.Base(d.FileA), d.LineA, filepath.Base(d.FileB), d.LineB, d.Lines, d.Similar*100)
		}
	} else {
		fmt.Fprintln(w, "\n重复代码：没有发现明显重复 ✓")
	}
}

// pct 百分比
func pct(part, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}

// findDuplicateBlocks 找出相似代码块
func findDuplicateBlocks(files []*fileStats) []dupPair {
	// 简化版：按行内容做滑动窗口比较
	type block struct {
		file string
		line int
		text string
	}
	var blocks []block

	for _, f := range files {
		data, err := os.ReadFile(f.Path)
		if err != nil {
			continue
		}
		lines := strings.Split(string(data), "\n")
		for i := 0; i+5 <= len(lines); i++ {
			window := normalizeBlock(lines[i : i+5])
			if strings.TrimSpace(window) == "" {
				continue
			}
			blocks = append(blocks, block{f.Path, i + 1, window})
		}
	}

	seen := make(map[string]dupPair)
	var dups []dupPair
	// 已经报告过的「文件对+行区间」避免重复
	reported := make(map[string]bool)

	for _, b := range blocks {
		if prev, ok := seen[b.text]; ok {
			// 同一个文件且行距很近 → 是重叠窗口，跳过
			if prev.FileA == b.file && prev.LineA != 0 && abs(prev.LineA-b.line) <= 4 {
				continue
			}
			key := fmt.Sprintf("%s:%d|%s:%d", prev.FileA, prev.LineA, b.file, b.line)
			if reported[key] {
				continue
			}
			// 相邻窗口合并：如果已有报告覆盖了这块，跳过
			nearDup := false
			for _, d := range dups {
				if d.FileA == prev.FileA && d.FileB == b.file &&
					abs(d.LineA-prev.LineA) <= 4 && abs(d.LineB-b.line) <= 4 {
					nearDup = true
					break
				}
			}
			if nearDup {
				continue
			}
			reported[key] = true
			dups = append(dups, dupPair{
				FileA: prev.FileA, LineA: prev.LineA,
				FileB: b.file, LineB: b.line,
				Lines: 5, Similar: 1.0,
			})
			if len(dups) >= 5 {
				break
			}
		} else {
			seen[b.text] = dupPair{FileA: b.file, LineA: b.line}
		}
	}
	return dups
}

// normalizeBlock 归一化代码块（忽略空白）
func normalizeBlock(lines []string) string {
	var parts []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "//") {
			continue
		}
		parts = append(parts, t)
	}
	return strings.Join(parts, "|")
}

// abs 绝对值
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
