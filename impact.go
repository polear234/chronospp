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
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// impactFile 单个源码文件的影响信息
type impactFile struct {
	Path string
	// 本文件定义的所有函数/方法/类型名
	Defines []string
	// 本文件引用的外部符号（函数调用、类型使用）
	Uses []symbolUse
}

// symbolUse 一处对外部符号的使用
type symbolUse struct {
	Name string
	Line int
	Col  int
}

// impactIndex 全局符号索引
type impactIndex struct {
	Files map[string]*impactFile
	// 符号名 → 定义所在文件列表
	Defs map[string][]string
	// 符号名 → 使用处列表
	Uses map[string][]impRef
}

type impRef struct {
	File string
	Line int
	Col  int
}

// cmdImpact 变更影响分析
func cmdImpact(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "用法: chpp impact <文件:行号> [--dir 源码目录]")
		return 2
	}

	// 解析目标：file:line 或 file:line-col
	target := args[0]
	file, line, _ := parseImpactTarget(target)
	if file == "" || line <= 0 {
		fmt.Fprintf(stderr, "无法解析目标: %s（应为 file:line）\n", target)
		return 2
	}

	// 可选的 --dir 指定扫描根目录
	rootDir := "."
	for i := 1; i < len(args); i++ {
		if args[i] == "--dir" && i+1 < len(args) {
			rootDir = args[i+1]
			i++
		}
	}

	// 构建索引
	idx := buildImpactIndex(rootDir, stderr)
	if idx == nil {
		return 1
	}

	// 找到目标行的符号定义
	sym, defFile, defLine := findSymbolAt(idx, file, line)
	if sym == "" {
		fmt.Fprintf(stderr, "在 %s:%d 未找到函数/类型定义\n", file, line)
		return 1
	}

	if defFile == "" {
		defFile = file
		defLine = line
	}

	fmt.Fprintf(stdout, "改动：%s:%d  符号 %s\n\n", relPath(rootDir, defFile), defLine, sym)

	// 找所有使用处
	users := idx.Uses[sym]
	var goodUsers, badUsers []impRef
	for _, u := range users {
		if u.File == defFile {
			continue // 跳过定义文件自身
		}
		if isTestFile(u.File) {
			badUsers = append(badUsers, u)
		} else {
			goodUsers = append(goodUsers, u)
		}
	}

	// 受影响调用方：按文件聚合
	if len(goodUsers) > 0 {
		byFile := groupByFile(goodUsers)
		fmt.Fprintf(stdout, "受影响调用方（%d 处 / %d 个文件）：\n", len(goodUsers), len(byFile))
		for _, fg := range byFile {
			fmt.Fprintf(stdout, "  %s  ", relPath(rootDir, fg.File))
			lines := make([]string, 0, len(fg.Lines))
			for _, l := range fg.Lines {
				lines = append(lines, strconv.Itoa(l))
			}
			// 连续行合并为 N-M
			fmt.Fprintln(stdout, ":"+compressLines(lines))
		}
		fmt.Fprintln(stdout)
	} else {
		fmt.Fprintln(stdout, "受影响调用方：无（仅定义处使用）")
		fmt.Fprintln(stdout)
	}

	// 受影响测试：按文件聚合，提取测试函数名
	if len(badUsers) > 0 {
		testFuncs := collectTestFuncs(rootDir, idx, sym, badUsers)
		fmt.Fprintf(stdout, "受影响测试（%d 个）：\n", len(testFuncs))
		for _, t := range testFuncs {
			fmt.Fprintf(stdout, "  %-45s %s\n", t.Name, relPath(rootDir, t.File)+":"+strconv.Itoa(t.Line))
		}
		fmt.Fprintln(stdout)
	}

	// 风险评级
	risk := "低"
	switch {
	case len(goodUsers)+len(badUsers) > 10:
		risk = "高"
	case len(goodUsers)+len(badUsers) > 3:
		risk = "中"
	}
	fmt.Fprintf(stdout, "风险：%s（%d 处需检查）\n", risk, len(goodUsers)+len(badUsers))

	if len(goodUsers) == 0 && len(badUsers) == 0 {
		fmt.Fprintln(stdout, "判断：这是孤立符号，改动安全。")
	} else if len(goodUsers) == 0 {
		fmt.Fprintln(stdout, "判断：只有测试引用，改动后跑测试即可。")
	}

	return 0
}

// parseImpactTarget 解析 file:line 或 file:line:col
func parseImpactTarget(s string) (string, int, int) {
	// 从右往左找冒号，兼容 Windows 盘符
	parts := strings.Split(s, ":")
	if len(parts) < 2 {
		return "", 0, 0
	}
	// 最后一段是行号（可能含 -col）
	last := parts[len(parts)-1]
	lineStr := last
	col := 0
	if idx := strings.Index(last, "-"); idx > 0 {
		lineStr = last[:idx]
		if c, err := strconv.Atoi(last[idx+1:]); err == nil {
			col = c
		}
	}
	line, err := strconv.Atoi(lineStr)
	if err != nil {
		return "", 0, 0
	}
	file := strings.Join(parts[:len(parts)-1], ":")
	return file, line, col
}

// buildImpactIndex 扫描目录构建符号索引
func buildImpactIndex(rootDir string, stderr io.Writer) *impactIndex {
	idx := &impactIndex{
		Files: make(map[string]*impactFile),
		Defs:  make(map[string][]string),
		Uses:  make(map[string][]impRef),
	}

	fset := token.NewFileSet()

	err := filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // 忽略无法访问的路径
		}
		if info.IsDir() {
			base := filepath.Base(path)
			abs, _ := filepath.Abs(path)
			rootAbs, _ := filepath.Abs(rootDir)
			if abs == rootAbs {
				return nil // 根目录本身不跳过
			}
			// 跳过隐藏目录、vendor、node_modules、dist、build
			if strings.HasPrefix(base, ".") || base == "vendor" || base == "node_modules" ||
				base == "dist" || base == "build" || base == "android" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}

		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return nil // 解析失败跳过
		}

		imp := &impactFile{Path: path}

		// 1. 收集本文件定义的符号
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if x.Name != nil {
					name := x.Name.Name
					if x.Recv != nil && len(x.Recv.List) > 0 {
						// 方法：记录为 Type.Method
						if recvType := receiverTypeName(x.Recv.List[0].Type); recvType != "" {
							name = recvType + "." + name
						}
					}
					imp.Defines = append(imp.Defines, name)
					idx.Defs[name] = append(idx.Defs[name], path)
				}
			case *ast.TypeSpec:
				if x.Name != nil {
					imp.Defines = append(imp.Defines, x.Name.Name)
					idx.Defs[x.Name.Name] = append(idx.Defs[x.Name.Name], path)
				}
			}
			return true
		})

		// 2. 收集对外部符号的使用
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				// 函数调用：ident(...) 或 pkg.Func(...)
				switch fn := x.Fun.(type) {
				case *ast.Ident:
					pos := fset.Position(fn.Pos())
					idx.Uses[fn.Name] = append(idx.Uses[fn.Name], impRef{path, pos.Line, pos.Column})
				case *ast.SelectorExpr:
					// pkg.Func 或 obj.Method
					if sel, ok := fn.X.(*ast.Ident); ok {
						name := sel.Name + "." + fn.Sel.Name
						pos := fset.Position(fn.Pos())
						idx.Uses[name] = append(idx.Uses[name], impRef{path, pos.Line, pos.Column})
					}
					// 同时记录方法名（Type.Method）
					pos := fset.Position(fn.Pos())
					idx.Uses[fn.Sel.Name] = append(idx.Uses[fn.Sel.Name], impRef{path, pos.Line, pos.Column})
				}
			case *ast.CompositeLit:
				// 类型构造：Type{...}
				if id, ok := x.Type.(*ast.Ident); ok {
					pos := fset.Position(id.Pos())
					idx.Uses[id.Name] = append(idx.Uses[id.Name], impRef{path, pos.Line, pos.Column})
				}
			}
			return true
		})

		idx.Files[path] = imp
		return nil
	})
	if err != nil {
		fmt.Fprintf(stderr, "扫描失败: %v\n", err)
		return nil
	}

	return idx
}

// receiverTypeName 提取接收者类型名（去掉指针、泛型）
func receiverTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return receiverTypeName(t.X)
	case *ast.IndexExpr:
		return receiverTypeName(t.X)
	case *ast.IndexListExpr:
		return receiverTypeName(t.X)
	}
	return ""
}

// findSymbolAt 在指定文件的行号找到定义的符号
func findSymbolAt(idx *impactIndex, file string, line int) (string, string, int) {
	// 规范化路径
	absFile, _ := filepath.Abs(file)
	for path := range idx.Files {
		absPath, _ := filepath.Abs(path)
		if absPath != absFile && !strings.HasSuffix(absPath, file) {
			continue
		}
		// 在该文件中重新解析，找包含该行的定义
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			continue
		}
		var found string
		var foundLine int
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				start := fset.Position(x.Pos()).Line
				end := fset.Position(x.End()).Line
				if line >= start && line <= end {
					name := x.Name.Name
					if x.Recv != nil && len(x.Recv.List) > 0 {
						if rt := receiverTypeName(x.Recv.List[0].Type); rt != "" {
							name = rt + "." + name
						}
					}
					found = name
					foundLine = start
				}
			case *ast.TypeSpec:
				start := fset.Position(x.Pos()).Line
				end := fset.Position(x.End()).Line
				if line >= start && line <= end && found == "" {
					found = x.Name.Name
					foundLine = start
				}
			}
			return true
		})
		if found != "" {
			return found, path, foundLine
		}
	}
	return "", "", 0
}

// fileGroup 按文件聚合的行号
type fileGroup struct {
	File  string
	Lines []int
}

// groupByFile 把引用按文件分组
func groupByFile(refs []impRef) []fileGroup {
	m := make(map[string][]int)
	var order []string
	for _, r := range refs {
		if _, ok := m[r.File]; !ok {
			order = append(order, r.File)
		}
		m[r.File] = append(m[r.File], r.Line)
	}
	out := make([]fileGroup, 0, len(order))
	for _, f := range order {
		lines := m[f]
		sort.Ints(lines)
		out = append(out, fileGroup{File: f, Lines: lines})
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i].Lines) > len(out[j].Lines) })
	return out
}

// compressLines 把连续行号合并成 "12-15,20" 形式
func compressLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	nums := make([]int, 0, len(lines))
	for _, l := range lines {
		if n, err := strconv.Atoi(l); err == nil {
			nums = append(nums, n)
		}
	}
	sort.Ints(nums)
	var parts []string
	start := nums[0]
	prev := nums[0]
	for _, n := range nums[1:] {
		if n == prev+1 {
			prev = n
			continue
		}
		if start == prev {
			parts = append(parts, strconv.Itoa(start))
		} else {
			parts = append(parts, strconv.Itoa(start)+"-"+strconv.Itoa(prev))
		}
		start, prev = n, n
	}
	if start == prev {
		parts = append(parts, strconv.Itoa(start))
	} else {
		parts = append(parts, strconv.Itoa(start)+"-"+strconv.Itoa(prev))
	}
	return strings.Join(parts, ",")
}

// testFunc 测试函数信息
type testFunc struct {
	Name string
	File string
	Line int
}

// collectTestFuncs 从测试文件中提取包含引用的测试函数名
func collectTestFuncs(rootDir string, idx *impactIndex, sym string, refs []impRef) []testFunc {
	var out []testFunc
	seen := make(map[string]bool)
	for _, r := range refs {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, r.File, nil, 0)
		if err != nil {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			fd, ok := n.(*ast.FuncDecl)
			if !ok || fd.Name == nil {
				return true
			}
			start := fset.Position(fd.Pos()).Line
			end := fset.Position(fd.End()).Line
			if r.Line >= start && r.Line <= end {
				key := r.File + ":" + fd.Name.Name
				if !seen[key] {
					seen[key] = true
					out = append(out, testFunc{Name: fd.Name.Name, File: r.File, Line: start})
				}
			}
			return true
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out
}

// isTestFile 判断是否为测试文件
func isTestFile(path string) bool {
	return strings.HasSuffix(path, "_test.go")
}

// relPath 转为相对路径
func relPath(root, path string) string {
	r, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return r
}
