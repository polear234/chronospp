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

// DocItem 一个可文档化的条目
type DocItem struct {
	Kind    string // "function" / "class" / "const"
	Name    string
	Params  []DocParam
	Returns string
	Desc    string   // 从 /// 注释提取
	Tags    map[string]string
	Line    int
	File    string
	Methods []DocItem // 类的方法
}

// DocParam 参数说明
type DocParam struct {
	Name string
	Type string
	Desc string
}

// cmdDoc 从注释生成文档
func cmdDoc(args []string, stdout, stderr io.Writer) int {
	format := "md"
	var files []string
	for _, a := range args {
		switch a {
		case "--json":
			format = "json"
		case "--md":
			format = "md"
		case "-h", "--help":
			fmt.Fprintln(stdout, `用法: chpp doc <文件.chpp | 目录> [--md | --json]

从 /// 注释生成 API 文档。脚本里这样写注释：

  /// 计算两个数的和
  /// @param a 第一个加数
  /// @param b 第二个加数
  /// @return 两数之和
  fn add(a, b) { return a + b }

支持标签：
  @param 名称 说明
  @return 说明
  @example 示例代码
  @deprecated 说明

输出：
  --md     Markdown（默认）
  --json   JSON，便于接其它工具`)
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

	var all []DocItem
	for _, f := range allFiles {
		items := extractDocs(f)
		all = append(all, items...)
	}

	if len(all) == 0 {
		fmt.Fprintln(stdout, "没有找到带 /// 注释的 API")
		fmt.Fprintln(stdout, "\n给函数加注释：")
		fmt.Fprintln(stdout, "  /// 计算两个数的和")
		fmt.Fprintln(stdout, "  /// @param a 第一个加数")
		fmt.Fprintln(stdout, "  fn add(a, b) { return a + b }")
		return 0
	}

	if format == "json" {
		printDocJSON(stdout, all)
	} else {
		printDocMarkdown(stdout, all)
	}
	return 0
}

// extractDocs 从文件提取文档
func extractDocs(path string) []DocItem {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	text := string(src)
	lines := strings.Split(text, "\n")

	p := parser.New(lexer.New(text))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		return nil
	}

	// 收集每个定义位置往上连续的 /// 注释
	comments := collectDocComments(lines)

	var items []DocItem

	inspectNode(prog, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FunctionLiteral:
			if x.Name == "" {
				return true
			}
			doc, tags := findCommentAbove(comments, x.Token.Line)
			if doc == "" {
				return true // 没有注释的不进文档
			}
			item := DocItem{
				Kind:    "function",
				Name:    x.Name,
				Desc:    doc,
				Tags:    tags,
				Line:    x.Token.Line,
				File:    path,
				Returns: x.ReturnType,
			}
			for _, p := range x.Parameters {
				desc := tags["param:"+p.Value]
				item.Params = append(item.Params, DocParam{
					Name: p.Value,
					Type: p.TypeHint,
					Desc: desc,
				})
			}
			items = append(items, item)

		case *ast.ClassLiteral:
			if x.Name == nil {
				return true
			}
			doc, tags := findCommentAbove(comments, x.Token.Line)
			if doc == "" {
				return true
			}
			item := DocItem{
				Kind: "class",
				Name: x.Name.Value,
				Desc: doc,
				Tags: tags,
				Line: x.Token.Line,
				File: path,
			}
			for mName, m := range x.Methods {
				mdoc, mtags := findCommentAbove(comments, m.Token.Line)
				mi := DocItem{
					Kind:    "method",
					Name:    mName,
					Desc:    mdoc,
					Tags:    mtags,
					Line:    m.Token.Line,
					File:    path,
					Returns: m.ReturnType,
				}
				for _, pp := range m.Parameters {
					mi.Params = append(mi.Params, DocParam{Name: pp.Value, Type: pp.TypeHint})
				}
				item.Methods = append(item.Methods, mi)
			}
			items = append(items, item)
		}
		return true
	})

	return items
}

// collectDocComments 收集 /// 注释块，键为起始行号
func collectDocComments(lines []string) map[int][]string {
	out := make(map[int][]string)
	var cur []string
	startLine := 0

	for i, l := range lines {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "///") {
			if len(cur) == 0 {
				startLine = i + 1 // 1-based
			}
			content := strings.TrimPrefix(trimmed, "///")
			content = strings.TrimPrefix(content, " ")
			cur = append(cur, content)
		} else {
			if len(cur) > 0 {
				out[startLine] = cur
				cur = nil
			}
		}
	}
	if len(cur) > 0 {
		out[startLine] = cur
	}
	return out
}

// findCommentAbove 找某个行号上方最近的注释块
func findCommentAbove(comments map[int][]string, declLine int) (string, map[string]string) {
	tags := make(map[string]string)

	// 从声明行往上找，允许中间有空行
	bestLine := -1
	for line := range comments {
		if line < declLine && line > bestLine {
			// 注释块结束位置要贴近声明（间隔不超过 3 行）
			if declLine-line <= len(comments[line])+3 {
				bestLine = line
			}
		}
	}
	if bestLine < 0 {
		return "", tags
	}

	var descLines []string
	curTag := ""    // 当前正在收集的标签（支持 @example 多行）
	var curVal []string

	flushTag := func() {
		if curTag != "" {
			tags[curTag] = strings.TrimSpace(strings.Join(curVal, "\n"))
			curTag = ""
			curVal = nil
		}
	}

	for _, l := range comments[bestLine] {
		if strings.HasPrefix(l, "@") {
			flushTag()
			fields := strings.SplitN(l, " ", 3)
			tag := strings.TrimPrefix(fields[0], "@")
			switch tag {
			case "param":
				if len(fields) >= 3 {
					tags["param:"+fields[1]] = fields[2]
				}
			case "return", "returns":
				curTag = "return"
				if len(fields) >= 2 {
					curVal = []string{strings.Join(fields[1:], " ")}
				}
			default:
				curTag = tag
				if len(fields) >= 2 {
					curVal = []string{strings.Join(fields[1:], " ")}
				}
			}
		} else if curTag != "" {
			// 标签的续行
			curVal = append(curVal, strings.TrimSpace(l))
		} else {
			descLines = append(descLines, l)
		}
	}
	flushTag()

	return strings.Join(descLines, "\n"), tags
}

// printDocMarkdown 输出 Markdown
func printDocMarkdown(w io.Writer, items []DocItem) {
	// 按文件分组
	byFile := make(map[string][]DocItem)
	var order []string
	for _, it := range items {
		if _, ok := byFile[it.File]; !ok {
			order = append(order, it.File)
		}
		byFile[it.File] = append(byFile[it.File], it)
	}

	fmt.Fprintln(w, "# API 文档")
	fmt.Fprintln(w)

	for _, f := range order {
		fmt.Fprintf(w, "## %s\n\n", filepath.Base(f))
		for _, it := range byFile[f] {
			switch it.Kind {
			case "function":
				fmt.Fprintf(w, "### `%s`\n\n", it.Name)
				if it.Desc != "" {
					fmt.Fprintln(w, it.Desc)
					fmt.Fprintln(w)
				}
				if len(it.Params) > 0 {
					fmt.Fprintln(w, "| 参数 | 类型 | 说明 |")
					fmt.Fprintln(w, "|------|------|------|")
					for _, p := range it.Params {
						typ := p.Type
						if typ == "" {
							typ = "—"
						}
						desc := p.Desc
						if desc == "" {
							desc = "—"
						}
						fmt.Fprintf(w, "| `%s` | %s | %s |\n", p.Name, typ, desc)
					}
					fmt.Fprintln(w)
				}
				if r := it.Tags["return"]; r != "" {
					fmt.Fprintf(w, "**返回**：%s\n\n", r)
				} else if it.Returns != "" {
					fmt.Fprintf(w, "**返回**：`%s`\n\n", it.Returns)
				}
				if ex := it.Tags["example"]; ex != "" {
					fmt.Fprintln(w, "```chronos")
					fmt.Fprintln(w, ex)
					fmt.Fprintln(w, "```")
					fmt.Fprintln(w)
				}
				if dep := it.Tags["deprecated"]; dep != "" {
					fmt.Fprintf(w, "> ⚠ **已废弃**：%s\n\n", dep)
				}

			case "class":
				fmt.Fprintf(w, "### `class %s`\n\n", it.Name)
				if it.Desc != "" {
					fmt.Fprintln(w, it.Desc)
					fmt.Fprintln(w)
				}
				if len(it.Methods) > 0 {
					fmt.Fprintln(w, "**方法**：")
					fmt.Fprintln(w)
					for _, m := range it.Methods {
						var ps []string
						for _, p := range m.Params {
							ps = append(ps, p.Name)
						}
						desc := m.Desc
						if desc == "" {
							desc = ""
						} else {
							desc = " — " + strings.Split(desc, "\n")[0]
						}
						fmt.Fprintf(w, "- `%s(%s)`%s\n", m.Name, strings.Join(ps, ", "), desc)
					}
					fmt.Fprintln(w)
				}
			}
		}
	}
}

// printDocJSON 输出 JSON
func printDocJSON(w io.Writer, items []DocItem) {
	var sb strings.Builder
	sb.WriteString("[\n")
	for i, it := range items {
		sb.WriteString("  {")
		fmt.Fprintf(&sb, `"kind":%q,"name":%q,"desc":%q,"line":%d`, it.Kind, it.Name, it.Desc, it.Line)
		if len(it.Params) > 0 {
			sb.WriteString(`,"params":[`)
			for j, p := range it.Params {
				if j > 0 {
					sb.WriteString(",")
				}
				fmt.Fprintf(&sb, `{"name":%q,"type":%q,"desc":%q}`, p.Name, p.Type, p.Desc)
			}
			sb.WriteString("]")
		}
		if len(it.Methods) > 0 {
			sb.WriteString(`,"methods":[`)
			for j, m := range it.Methods {
				if j > 0 {
					sb.WriteString(",")
				}
				fmt.Fprintf(&sb, `{"name":%q,"desc":%q}`, m.Name, m.Desc)
			}
			sb.WriteString("]")
		}
		sb.WriteString("}")
		if i < len(items)-1 {
			sb.WriteString(",")
		}
		sb.WriteString("\n")
	}
	sb.WriteString("]")
	fmt.Fprintln(w, sb.String())
}
