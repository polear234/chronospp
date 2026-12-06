package repl

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"chronospp/interpreter"
	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

const PROMPT = "chronos> "
const CONTINUATION_PROMPT = ".... "

// 历史记录上限
const historyLimit = 200

// Start 启动 REPL
func Start(in io.Reader, out io.Writer) {
	StartWithSave(in, out, "")
}

// StartWithSave 启动 REPL，可把会话记录保存到 savePath。
// savePath 为空表示不保存；非空时每次成功执行的语句都会追加进去。
func StartWithSave(in io.Reader, out io.Writer, savePath string) {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	env := object.NewEnvironment()

	fmt.Fprintln(out, "Chronospp — a lightweight scripting language (Go implementation)")
	fmt.Fprintln(out, "Type 'exit' / 'quit' to leave, 'clear' to reset the environment.")
	fmt.Fprintln(out, "      'help' for more, 'history' to see past input, Tab autocompletes.")
	fmt.Fprintln(out)

	var buffer strings.Builder
	var history []string

	// 判断输入是不是终端：是的话可以读原始按键做补全和历史翻页，
	// 不是（管道）就按行读，避免破坏 `echo '...' | chpp` 这种用法。

	var ttyFile *os.File
	if f, ok := in.(*os.File); ok {
		if fi, err := f.Stat(); err == nil {
			if fi.Mode()&os.ModeCharDevice != 0 {
				ttyFile = f
			}
		}
	}

	if ttyFile != nil {
		runTTY(ttyFile, in, out, env, savePath)
		return
	}

	for {
		if buffer.Len() > 0 {
			fmt.Fprint(out, CONTINUATION_PROMPT)
		} else {
			fmt.Fprint(out, PROMPT)
		}

		if !scanner.Scan() {
			fmt.Fprintln(out)
			return
		}

		line := scanner.Text()

		if buffer.Len() == 0 {
			trimmed := strings.TrimSpace(line)
			switch trimmed {
			case "exit", "quit":
				fmt.Fprintln(out, "Goodbye!")
				return
			case "clear":
				env = object.NewEnvironment()
				fmt.Fprintln(out, "Environment cleared.")
				continue
			case "history":
				printHistory(out, history)
				continue
			case "help":
				printHelp(out)
				continue
			case "save":
				saveSession(out, savePath, history)
				continue
			case "":
				continue
			}
			if trimmed != "" {
				history = appendHistory(history, trimmed)
			}
		}

		buffer.WriteString(line)
		buffer.WriteString("\n")

		if !isBalanced(buffer.String()) {
			continue
		}

		input := buffer.String()
		buffer.Reset()
		if evalAndPrint(input, env, out) {
			return
		}
	}
}

// runTTY 交互式终端模式：支持历史翻页（上下键）和 Tab 补全
func runTTY(f *os.File, in io.Reader, out io.Writer, env *object.Environment, savePath string) {
	// 终端能力通过 ioctl 判断，做不到时退回普通模式
	line, err := newLineEditor(f, out)
	if err != nil {
		// 退回行模式
		runLineMode(in, out, env, savePath)
		return
	}
	defer line.Close()

	var history []string
	var buffer strings.Builder

	for {
		prompt := PROMPT
		if buffer.Len() > 0 {
			prompt = CONTINUATION_PROMPT
		}

		// 补全候选来自当前环境 + 语言关键字
		line.SetCompleter(func(prefix string) []string {
			return completions(prefix, env)
		})
		line.SetHistory(history)

		text, ok := line.ReadLine(prompt)
		if !ok {
			fmt.Fprintln(out)
			return
		}

		if buffer.Len() == 0 {
			trimmed := strings.TrimSpace(text)
			switch trimmed {
			case "exit", "quit":
				fmt.Fprintln(out, "Goodbye!")
				return
			case "clear":
				env = object.NewEnvironment()
				fmt.Fprintln(out, "Environment cleared.")
				continue
			case "history":
				printHistory(out, history)
				continue
			case "help":
				printHelp(out)
				continue
			case "save":
				saveSession(out, savePath, history)
				continue
			case "":
				continue
			}
			if trimmed != "" {
				history = appendHistory(history, trimmed)
			}
		}

		buffer.WriteString(text)
		buffer.WriteString("\n")

		if !isBalanced(buffer.String()) {
			continue
		}

		input := buffer.String()
		buffer.Reset()
		if evalAndPrint(input, env, out) {
			return
		}
	}
}

// runLineMode 无终端能力时的按行模式
func runLineMode(in io.Reader, out io.Writer, env *object.Environment, savePath string) {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var buffer strings.Builder
	var history []string

	for {
		if buffer.Len() > 0 {
			fmt.Fprint(out, CONTINUATION_PROMPT)
		} else {
			fmt.Fprint(out, PROMPT)
		}
		if !scanner.Scan() {
			fmt.Fprintln(out)
			return
		}
		line := scanner.Text()
		if buffer.Len() == 0 {
			trimmed := strings.TrimSpace(line)
			switch trimmed {
			case "exit", "quit":
				fmt.Fprintln(out, "Goodbye!")
				return
			case "clear":
				env = object.NewEnvironment()
				fmt.Fprintln(out, "Environment cleared.")
				continue
			case "history":
				printHistory(out, history)
				continue
			case "help":
				printHelp(out)
				continue
			case "":
				continue
			}
			if trimmed != "" {
				history = appendHistory(history, trimmed)
			}
		}
		buffer.WriteString(line)
		buffer.WriteString("\n")
		if !isBalanced(buffer.String()) {
			continue
		}
		input := buffer.String()
		buffer.Reset()
		if evalAndPrint(input, env, out) {
			return
		}
	}
}

// evalAndPrint 求值一段输入；返回 true 表示应该退出 REPL
func evalAndPrint(input string, env *object.Environment, out io.Writer) bool {
	l := lexer.New(input)
	p := parser.New(l)
	program := p.ParseProgram()

	if len(p.Errors()) > 0 {
		for _, err := range p.Errors() {
			fmt.Fprintf(out, "Parse error: %s\n", err)
		}
		return false
	}

	object.AcquireGIL()
	result := interpreter.Eval(program, env)
	object.ReleaseGIL()
	if result != nil && result.Type() != object.NIL_OBJ {
		fmt.Fprintf(out, "%s\n", result.Inspect())
	}
	return false
}

// appendHistory 追加历史，去重连续重复，超出上限时丢最旧的
func appendHistory(h []string, line string) []string {
	if n := len(h); n > 0 && h[n-1] == line {
		return h
	}
	h = append(h, line)
	if len(h) > historyLimit {
		h = h[len(h)-historyLimit:]
	}
	return h
}

// saveSession 把当前会话写入文件
func saveSession(out io.Writer, savePath string, history []string) {
	if savePath == "" {
		fmt.Fprintln(out, "没有指定保存文件。用 chpp --save <文件> 启动 REPL 才能保存。")
		return
	}
	var sb strings.Builder
	sb.WriteString("// Chronospp REPL 会话记录\n")
	for _, h := range history {
		sb.WriteString(h)
		if !strings.HasSuffix(h, ";") {
			sb.WriteString(";")
		}
		sb.WriteString("\n")
	}
	if err := os.WriteFile(savePath, []byte(sb.String()), 0644); err != nil {
		fmt.Fprintf(out, "保存失败: %v\n", err)
		return
	}
	fmt.Fprintf(out, "已保存 %d 条语句到 %s\n", len(history), savePath)
}

func printHistory(out io.Writer, history []string) {
	if len(history) == 0 {
		fmt.Fprintln(out, "（没有历史记录）")
		return
	}
	for i, h := range history {
		fmt.Fprintf(out, "%4d  %s\n", i+1, h)
	}
}

func printHelp(out io.Writer) {
	fmt.Fprintln(out, `
REPL 命令：
  help            显示这份帮助
  history         显示输入的历命令
  clear           清空所有变量
  exit / quit     退出

快捷键（交互式终端）：
  Tab             补全变量名 / 函数名 / 关键字
  上 / 下键        翻阅历史命令
  Ctrl+A / Ctrl+E 跳到行首 / 行尾
  Ctrl+U / Ctrl+K 删除到行首 / 行尾
  Ctrl+C          放弃当前输入
  Ctrl+D          退出`)
}

// ── 补全 ─────────────────────────────────

// 语言关键字和内置函数名，补全时候选
var langKeywords = []string{
	"let", "const", "fn", "return", "if", "else", "elif", "while", "for", "in",
	"break", "continue", "true", "false", "nil", "class", "struct", "interface",
	"new", "this", "super", "match", "default", "import", "as", "traveller",
	"start", "close", "sleep", "now", "elapsed", "startTime", "prints", "inputs",
	"print", "println", "str", "int", "float", "len", "type", "range",
	"abs", "min", "max", "floor", "ceil", "round", "sqrt", "pow", "random", "sort",
	"map", "filter", "forEach", "reduce", "find",
	"input", "inputInt", "inputFloat", "static_cast",
}

// completions 返回匹配 prefix 的候选（变量名优先，其次关键字）
func completions(prefix string, env *object.Environment) []string {
	if prefix == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []string

	// 环境里的变量和函数
	if env != nil {
		for _, name := range env.Names() {
			if strings.HasPrefix(name, prefix) && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	// 关键字和内置
	for _, kw := range langKeywords {
		if strings.HasPrefix(kw, prefix) && !seen[kw] {
			seen[kw] = true
			out = append(out, kw)
		}
	}
	sort.Strings(out)
	return out
}

// isBalanced 检查输入中的括号是否平衡（忽略字符串字面量）
func isBalanced(input string) bool {
	stack := []rune{}
	pairs := map[rune]rune{')': '(', ']': '[', '}': '{'}
	inStr := byte(0) // 0 = 不在字符串中
	escaped := false
	inComment := false

	for i := 0; i < len(input); i++ {
		ch := input[i]

		// 行注释：忽略到行尾
		if inComment {
			if ch == '\n' {
				inComment = false
			}
			continue
		}
		// 处理字符串
		if inStr != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == inStr {
				inStr = 0
			}
			continue
		}
		if ch == '/' && i+1 < len(input) && input[i+1] == '/' {
			inComment = true
			i++
			continue
		}
		if ch == '"' || ch == '\'' {
			inStr = ch
			continue
		}

		r := rune(ch)
		switch r {
		case '(', '[', '{':
			stack = append(stack, r)
		case ')', ']', '}':
			if len(stack) == 0 {
				return false
			}
			top := stack[len(stack)-1]
			if top != pairs[r] {
				return false
			}
			stack = stack[:len(stack)-1]
		}
	}
	return len(stack) == 0
}
