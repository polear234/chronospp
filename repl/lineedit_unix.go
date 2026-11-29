//go:build !windows && !js

package repl

import (
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
)

// lineEditor 处理交互式终端里的原始按键：
// 历史翻页、Tab 补全、光标移动、行编辑。
type lineEditor struct {
	f        *os.File
	out      io.Writer
	origTerm *termios
	buf      []byte // 读原始按键的缓冲

	history    []string
	histIdx    int
	completer  func(prefix string) []string
	savedInput string // 翻历史前的当前行，按回车或翻到底时恢复
}

func newLineEditor(f *os.File, out io.Writer) (*lineEditor, error) {
	fd := int(f.Fd())
	orig, err := getTermiosImpl(fd)
	if err != nil {
		return nil, err
	}
	raw := *orig
	// 关闭行缓冲、回显和信号键处理，自己读按键
	raw.Lflag &^= syscall.ICANON | syscall.ECHO | syscall.ISIG
	raw.Iflag &^= syscall.ICRNL | syscall.IXON
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if err := setTermiosImpl(fd, &raw); err != nil {
		return nil, err
	}
	return &lineEditor{f: f, out: out, origTerm: orig, buf: make([]byte, 1)}, nil
}

func (le *lineEditor) Close() {
	if le.origTerm != nil {
		setTermiosImpl(int(le.f.Fd()), le.origTerm)
	}
}

func (le *lineEditor) SetCompleter(fn func(string) []string) { le.completer = fn }
func (le *lineEditor) SetHistory(h []string) {
	le.history = h
	le.histIdx = len(h)
}

// ReadLine 读一行，返回输入文本和是否成功（false 表示 EOF）
func (le *lineEditor) ReadLine(prompt string) (string, bool) {
	fmt.Fprint(le.out, prompt)

	var line []byte
	cursor := 0
	le.histIdx = len(le.history)
	le.savedInput = ""

	readByte := func() (byte, bool) {
		n, err := le.f.Read(le.buf)
		if err != nil || n == 0 {
			return 0, false
		}
		return le.buf[0], true
	}

	for {
		ch, ok := readByte()
		if !ok {
			return "", false
		}

		switch ch {
		case '\r', '\n':
			fmt.Fprint(le.out, "\r\n")
			return string(line), true

		case 3: // Ctrl+C：放弃当前行
			fmt.Fprint(le.out, "^C\r\n")
			return "", true

		case 4: // Ctrl+D：EOF
			if len(line) == 0 {
				return "", false
			}

		case 127, 8: // Backspace
			if cursor > 0 {
				line = append(line[:cursor-1], line[cursor:]...)
				cursor--
				le.redraw(prompt, line, cursor)
			}

		case 9: // Tab：补全
			le.handleTab(prompt, &line, &cursor)

		case 1: // Ctrl+A → 行首
			cursor = 0
			le.redraw(prompt, line, cursor)

		case 5: // Ctrl+E → 行尾
			cursor = len(line)
			le.redraw(prompt, line, cursor)

		case 11: // Ctrl+K：删到行尾
			line = line[:cursor]
			le.redraw(prompt, line, cursor)

		case 21: // Ctrl+U：删到行首
			line = line[cursor:]
			cursor = 0
			le.redraw(prompt, line, cursor)

		case 12: // Ctrl+L：清屏
			fmt.Fprint(le.out, "\x1b[2J\x1b[H")
			le.redraw(prompt, line, cursor)

		case 27: // ESC 序列：方向键
			k1, ok1 := readByte()
			if !ok1 {
				continue
			}
			if k1 != '[' {
				continue
			}
			k2, ok2 := readByte()
			if !ok2 {
				continue
			}
			switch k2 {
			case 'A': // 上：历史向前
				le.historyPrev(prompt, &line, &cursor)
			case 'B': // 下：历史向后
				le.historyNext(prompt, &line, &cursor)
			case 'C': // 右
				if cursor < len(line) {
					cursor++
					le.redraw(prompt, line, cursor)
				}
			case 'D': // 左
				if cursor > 0 {
					cursor--
					le.redraw(prompt, line, cursor)
				}
			case 'H': // Home
				cursor = 0
				le.redraw(prompt, line, cursor)
			case 'F': // End
				cursor = len(line)
				le.redraw(prompt, line, cursor)
			case '3': // Delete: ESC [ 3 ~
				if k3, ok3 := readByte(); ok3 && k3 == '~' && cursor < len(line) {
					line = append(line[:cursor], line[cursor+1:]...)
					le.redraw(prompt, line, cursor)
				}
			}

		default:
			if ch < 32 {
				continue // 其它控制键忽略
			}
			// 插入字符（可能是 UTF-8 多字节，逐字节收齐）
			if ch >= 0x80 {
				seq := []byte{ch}
				need := utf8Len(ch) - 1
				for i := 0; i < need; i++ {
					b, ok := readByte()
					if !ok {
						break
					}
					seq = append(seq, b)
				}
				line = append(line[:cursor], append(seq, line[cursor:]...)...)
				cursor += len(seq)
			} else {
				line = append(line[:cursor], append([]byte{ch}, line[cursor:]...)...)
				cursor++
			}
			le.redraw(prompt, line, cursor)
		}
	}
}

// redraw 重画整行：回车回到行首，重写提示符和内容，再按光标位置回退
func (le *lineEditor) redraw(prompt string, line []byte, cursor int) {
	// \r 回行首，\x1b[K 清到行尾
	fmt.Fprintf(le.out, "\r%s%s\x1b[K", prompt, string(line))
	// 从行尾回退到光标位置
	back := len(line) - cursor
	if back > 0 {
		fmt.Fprintf(le.out, "\x1b[%dD", back)
	}
}

func (le *lineEditor) historyPrev(prompt string, line *[]byte, cursor *int) {
	if le.histIdx <= 0 {
		return
	}
	if le.histIdx == len(le.history) {
		le.savedInput = string(*line)
	}
	le.histIdx--
	*line = []byte(le.history[le.histIdx])
	*cursor = len(*line)
	le.redraw(prompt, *line, *cursor)
}

func (le *lineEditor) historyNext(prompt string, line *[]byte, cursor *int) {
	if le.histIdx >= len(le.history) {
		return
	}
	le.histIdx++
	if le.histIdx == len(le.history) {
		*line = []byte(le.savedInput)
	} else {
		*line = []byte(le.history[le.histIdx])
	}
	*cursor = len(*line)
	le.redraw(prompt, *line, *cursor)
}

// handleTab 补全：唯一候选直接填，多个候选列出共同前缀
func (le *lineEditor) handleTab(prompt string, line *[]byte, cursor *int) {
	if le.completer == nil || *cursor != len(*line) {
		return
	}
	// 取光标前最后一个标识符
	start := len(*line)
	for start > 0 {
		c := (*line)[start-1]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '_' || c >= 0x80 {
			start--
			continue
		}
		break
	}
	prefix := string((*line)[start:])
	cands := le.completer(prefix)
	if len(cands) == 0 {
		return
	}
	if len(cands) == 1 {
		*line = append((*line)[:start], append([]byte(cands[0]), (*line)[len(*line):]...)...)
		*cursor = len(*line)
		le.redraw(prompt, *line, *cursor)
		return
	}
	// 多个候选：先补到公共前缀，再把候选列在下一行
	common := cands[0]
	for _, c := range cands[1:] {
		for !strings.HasPrefix(c, common) {
			common = common[:len(common)-1]
		}
	}
	if len(common) > len(prefix) {
		*line = append((*line)[:start], append([]byte(common), (*line)[len(*line):]...)...)
		*cursor = len(*line)
	}
	fmt.Fprint(le.out, "\r\n")
	fmt.Fprintln(le.out, strings.Join(cands, "  "))
	le.redraw(prompt, *line, *cursor)
}

// utf8Len 根据首字节判断 UTF-8 字符长度
func utf8Len(b byte) int {
	switch {
	case b&0x80 == 0:
		return 1
	case b&0xE0 == 0xC0:
		return 2
	case b&0xF0 == 0xE0:
		return 3
	case b&0xF8 == 0xF0:
		return 4
	}
	return 1
}
