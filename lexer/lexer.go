package lexer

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
	"strings"
	"unicode"
	"unicode/utf8"

	"chronospp/token"
)

type Lexer struct {
	input        string
	position     int  // 当前字符位置
	readPosition int  // 下一个字符位置
	ch           byte // 当前字符
	line         int
	column       int
}

func New(input string) *Lexer {
	// 剥离 UTF-8 BOM：Windows 记事本/PowerShell 保存的文件常带 \ufeff，
	// 不去掉会被当成非法字符，导致 line 1:1: unexpected token ILLEGAL
	input = strings.TrimPrefix(input, "\ufeff")
	l := &Lexer{input: input, line: 1, column: 0}
	l.readChar()
	return l
}

func (l *Lexer) readChar() {
	if l.readPosition >= len(l.input) {
		l.ch = 0
	} else {
		l.ch = l.input[l.readPosition]
	}
	l.position = l.readPosition
	l.readPosition++
	if l.ch == '\n' {
		l.line++
		l.column = 0
	} else {
		l.column++
	}
}

// State 是词法分析器的完整状态快照。
// lexer 的状态只有几个整数，存/取成本极低，
// 让调用方（parser）需要前瞻时可以先存一份、看完再还原。
type State struct {
	position     int
	readPosition int
	ch           byte
	line         int
	column       int
}

// SaveState 保存当前状态
func (l *Lexer) SaveState() State {
	return State{
		position:     l.position,
		readPosition: l.readPosition,
		ch:           l.ch,
		line:         l.line,
		column:       l.column,
	}
}

// RestoreState 恢复到之前保存的状态
func (l *Lexer) RestoreState(st State) {
	l.position = st.position
	l.readPosition = st.readPosition
	l.ch = st.ch
	l.line = st.line
	l.column = st.column
}

func (l *Lexer) peekChar() byte {
	if l.readPosition >= len(l.input) {
		return 0
	}
	return l.input[l.readPosition]
}

func (l *Lexer) NextToken() token.Token {
	l.skipWhitespace()

	// 记录 token 起始位置
	line, col := l.line, l.column

	makeTok := func(t token.TokenType, lit string) token.Token {
		return token.Token{Type: t, Literal: lit, Line: line, Column: col}
	}

	switch l.ch {
	case '=':
		switch l.peekChar() {
		case '=':
			ch := l.ch
			l.readChar()
			tok := makeTok(token.EQ, string(ch)+string(l.ch))
			l.readChar()
			return tok
		case '>':
			ch := l.ch
			l.readChar()
			tok := makeTok(token.ARROW, string(ch)+string(l.ch))
			l.readChar()
			return tok
		default:
			tok := makeTok(token.ASSIGN, string(l.ch))
			l.readChar()
			return tok
		}
	case '+':
		if l.peekChar() == '+' {
			l.readChar()
			tok := makeTok(token.INCREMENT, "++")
			l.readChar()
			return tok
		}
		if l.peekChar() == '=' {
			l.readChar()
			tok := makeTok(token.PLUS_ASSIGN, "+=")
			l.readChar()
			return tok
		}
		tok := makeTok(token.PLUS, string(l.ch))
		l.readChar()
		return tok
	case '-':
		if l.peekChar() == '-' {
			l.readChar()
			tok := makeTok(token.DECREMENT, "--")
			l.readChar()
			return tok
		}
		if l.peekChar() == '=' {
			l.readChar()
			tok := makeTok(token.MINUS_ASSIGN, "-=")
			l.readChar()
			return tok
		}
		tok := makeTok(token.MINUS, string(l.ch))
		l.readChar()
		return tok
	case '*':
		if l.peekChar() == '*' {
			l.readChar()
			tok := makeTok(token.POW, "**")
			l.readChar()
			return tok
		}
		if l.peekChar() == '=' {
			l.readChar()
			tok := makeTok(token.MUL_ASSIGN, "*=")
			l.readChar()
			return tok
		}
		tok := makeTok(token.ASTERISK, string(l.ch))
		l.readChar()
		return tok
	case '/':
		if l.peekChar() == '/' {
			l.readChar()
			l.skipComment()
			return l.NextToken()
		} else if l.peekChar() == '*' {
			l.readChar()
			l.skipMultiLineComment()
			return l.NextToken()
		}
		if l.peekChar() == '=' {
			l.readChar()
			tok := makeTok(token.DIV_ASSIGN, "/=")
			l.readChar()
			return tok
		}
		tok := makeTok(token.SLASH, string(l.ch))
		l.readChar()
		return tok
	case '%':
		if l.peekChar() == '=' {
			l.readChar()
			tok := makeTok(token.MOD_ASSIGN, "%=")
			l.readChar()
			return tok
		}
		tok := makeTok(token.MOD, string(l.ch))
		l.readChar()
		return tok
	case '!':
		if l.peekChar() == '=' {
			l.readChar()
			tok := makeTok(token.NOT_EQ, "!=")
			l.readChar()
			return tok
		}
		tok := makeTok(token.NOT, string(l.ch))
		l.readChar()
		return tok
	case '<':
		if l.peekChar() == '=' {
			l.readChar()
			tok := makeTok(token.LTE, "<=")
			l.readChar()
			return tok
		}
		// C++ 风格数据流：prints << x
		if l.peekChar() == '<' {
			l.readChar()
			tok := makeTok(token.SHL, "<<")
			l.readChar()
			return tok
		}
		tok := makeTok(token.LT, string(l.ch))
		l.readChar()
		return tok
	case '>':
		if l.peekChar() == '=' {
			l.readChar()
			tok := makeTok(token.GTE, ">=")
			l.readChar()
			return tok
		}
		// C++ 风格数据流：inputs >> x
		if l.peekChar() == '>' {
			l.readChar()
			tok := makeTok(token.SHR, ">>")
			l.readChar()
			return tok
		}
		tok := makeTok(token.GT, string(l.ch))
		l.readChar()
		return tok
	case '&':
		if l.peekChar() == '&' {
			l.readChar()
			tok := makeTok(token.AND, "&&")
			l.readChar()
			return tok
		}
		// 单个 & = 取地址（C++ 风格指针）
		tok := makeTok(token.AMPERSAND, "&")
		l.readChar()
		return tok
	case '|':
		if l.peekChar() == '|' {
			l.readChar()
			tok := makeTok(token.OR, "||")
			l.readChar()
			return tok
		}
		if l.peekChar() == '>' {
			l.readChar()
			tok := makeTok(token.PIPE, "|>")
			l.readChar()
			return tok
		}
		tok := makeTok(token.ILLEGAL, string(l.ch))
		l.readChar()
		return tok
	case ',':
		tok := makeTok(token.COMMA, string(l.ch))
		l.readChar()
		return tok
	case ';':
		tok := makeTok(token.SEMICOLON, string(l.ch))
		l.readChar()
		return tok
	case ':':
		tok := makeTok(token.COLON, string(l.ch))
		l.readChar()
		return tok
	case '.':
		tok := makeTok(token.DOT, string(l.ch))
		l.readChar()
		return tok
	case '(':
		tok := makeTok(token.LPAREN, string(l.ch))
		l.readChar()
		return tok
	case ')':
		tok := makeTok(token.RPAREN, string(l.ch))
		l.readChar()
		return tok
	case '{':
		tok := makeTok(token.LBRACE, string(l.ch))
		l.readChar()
		return tok
	case '}':
		tok := makeTok(token.RBRACE, string(l.ch))
		l.readChar()
		return tok
	case '[':
		tok := makeTok(token.LBRACKET, string(l.ch))
		l.readChar()
		return tok
	case ']':
		tok := makeTok(token.RBRACKET, string(l.ch))
		l.readChar()
		return tok
	// 只有双引号支持 ${表达式} 插值；单引号保持原样，方便写正则、模板等字面文本。
	case '"':
		lit, _ := l.scanString('"', true)
		// 用解码后的串判断：\${ 已被换成哨兵，不会误判成插值
		if strings.Contains(lit, "${") {
			return makeTok(token.TEMPLATE_STRING, lit)
		}
		return makeTok(token.STRING, lit)
	case '\'':
		lit, _ := l.scanString('\'', false)
		return makeTok(token.STRING, lit)
	case 0:
		return makeTok(token.EOF, "")
	default:
		// ASCII 标识符
		if isLetter(l.ch) {
			lit := l.readIdentifier()
			return makeTok(token.LookupIdent(lit), lit)
		}
		if isDigit(l.ch) {
			tt, lit := l.readNumber()
			return makeTok(tt, lit)
		}
		// 多字节字符：允许 Unicode 字母（中文、日文、俄文等）作为标识符
		if l.ch >= utf8.RuneSelf {
			r, size := utf8.DecodeRuneInString(l.input[l.position:])
			if r != utf8.RuneError && unicode.IsLetter(r) {
				lit := l.readIdentifier()
				return makeTok(token.LookupIdent(lit), lit)
			}
			// 非法多字节字符：整段作为 ILLEGAL，避免拆成乱码字节
			for i := 0; i < size; i++ {
				l.readChar()
			}
			return makeTok(token.ILLEGAL, string(r))
		}
		tok := makeTok(token.ILLEGAL, string(l.ch))
		l.readChar()
		return tok
	}
}

func (l *Lexer) skipWhitespace() {
	for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
		l.readChar()
	}
}

func (l *Lexer) skipComment() {
	for l.ch != '\n' && l.ch != 0 {
		l.readChar()
	}
}

func (l *Lexer) skipMultiLineComment() {
	for {
		if l.ch == '*' && l.peekChar() == '/' {
			l.readChar()
			l.readChar()
			return
		}
		if l.ch == 0 {
			return
		}
		l.readChar()
	}
}

func (l *Lexer) readIdentifier() string {
	position := l.position

	// 特殊处理：operator+ / operator- / operator* 等运算符重载名
	// 先读普通标识符，如果是 "operator" 且后面紧跟符号，把符号也吃掉
	savedPos, savedRead, savedCh, savedLine, savedCol :=
		l.position, l.readPosition, l.ch, l.line, l.column
	for l.ch != 0 && (isLetter(l.ch) || isDigit(l.ch) || l.ch >= utf8.RuneSelf) {
		l.readChar()
	}
	word := l.input[position:l.position]
	if word == "operator" && l.ch != 0 && l.ch != ' ' && l.ch != '\t' &&
		l.ch != '\n' && l.ch != '\r' && l.ch != '(' && l.ch != '{' {
		// 吃掉运算符符号（可能两个字符，如 == <= >= !=）
		opStart := l.position
		l.readChar()
		// 双字符运算符
		if l.ch == '=' || l.ch == '&' || l.ch == '|' {
			l.readChar()
		}
		// < > 可能是 <= >=
		if l.position > opStart && (l.input[l.position-1] == '<' || l.input[l.position-1] == '>') && l.ch == '=' {
			l.readChar()
		}
		return "operator" + l.input[opStart:l.position]
	}
	// 不是 operator，恢复并按普通方式重读
	if word != "operator" {
		l.position, l.readPosition, l.ch = savedPos, savedRead, savedCh
		l.line, l.column = savedLine, savedCol
	} else {
		return word
	}
	for l.ch != 0 {
		if isLetter(l.ch) || isDigit(l.ch) {
			l.readChar()
			continue
		}
		if l.ch >= utf8.RuneSelf {
			r, size := utf8.DecodeRuneInString(l.input[l.position:])
			if r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
				for i := 0; i < size; i++ {
					l.readChar()
				}
				continue
			}
		}
		break
	}
	return l.input[position:l.position]
}

func (l *Lexer) readNumber() (token.TokenType, string) {
	position := l.position
	var tokType token.TokenType = token.INT

	for isDigit(l.ch) {
		l.readChar()
	}

	if l.ch == '.' && isDigit(l.peekChar()) {
		tokType = token.FLOAT
		l.readChar()
		for isDigit(l.ch) {
			l.readChar()
		}
	}

	return tokType, l.input[position:l.position]
}

// readString 读取字符串字面量（quote 为分隔符，支持转义）
// 返回 (处理后的字符串值, 原始字面量字符串含引号)
// scanString 读取字符串字面量。
// interp 为 true 时（双引号）识别 ${...}：插值内部的引号/花括号不结束字符串，
// 这样 "值 ${d["x"]}" 能正确读到最后一个引号。
// 返回 (解码后的值, 原始字面量含引号)。
func (l *Lexer) scanString(quote byte, interp bool) (string, string) {
	var result []byte
	var raw []byte
	raw = append(raw, quote) // 开始引号
	l.readChar()             // 消费起始引号

	// 插值状态：inInterp 表示已进入 ${，depth 记录内部花括号层数
	inInterp := false
	depth := 0

	for {
		if l.ch == 0 {
			raw = append(raw, quote)
			break
		}
		if !inInterp && l.ch == quote {
			raw = append(raw, quote) // 结束引号
			l.readChar()
			break
		}

		// 检测 ${ 进入插值
		if interp && !inInterp && l.ch == '$' && l.peekChar() == '{' {
			inInterp = true
			depth = 1
			raw = append(raw, '$', '{')
			result = append(result, '$', '{')
			l.readChar()
			l.readChar()
			continue
		}
		if inInterp {
			switch l.ch {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					inInterp = false
				}
			case '\\':
				// 插值内的 \" 要还原成 "，否则子解析器看到孤立的反斜杠会报错
				if l.peekChar() == '"' || l.peekChar() == '\'' {
					q := l.peekChar()
					raw = append(raw, l.ch, q)
					result = append(result, q)
					l.readChar()
					l.readChar()
					continue
				}
			}
			raw = append(raw, l.ch)
			result = append(result, l.ch)
			l.readChar()
			continue
		}

		if l.ch == '\\' && l.peekChar() != 0 {
			raw = append(raw, '\\')
			l.readChar()
			raw = append(raw, l.ch)
			switch l.ch {
			case 'n':
				result = append(result, '\n')
			case 't':
				result = append(result, '\t')
			case 'r':
				result = append(result, '\r')
			case '\\':
				result = append(result, '\\')
			case '"':
				result = append(result, '"')
			case '\'':
				result = append(result, '\'')
			case '0':
				result = append(result, 0)
			case '$':
				// \${ 是转义：解码结果用哨兵占位，parser 还原成字面 ${ 不触发插值
				result = append(result, escSentinel)
			default:
				result = append(result, '\\', l.ch)
			}
			l.readChar()
			continue
		}
		result = append(result, l.ch)
		raw = append(raw, l.ch)
		l.readChar()
	}
	return string(result), string(raw)
}

// escSentinel 是转义 $ 的占位符（\${ 表示字面量 ${，不触发插值）。
// 用控制字符是因为源码里不会直接出现它。
const escSentinel = '\x01'

// EscSentinel 供 parser 还原 \${ 转义
func EscSentinel() byte { return escSentinel }

func isLetter(ch byte) bool {
	return 'a' <= ch && ch <= 'z' || 'A' <= ch && ch <= 'Z' || ch == '_'
}

func isDigit(ch byte) bool {
	return '0' <= ch && ch <= '9'
}
