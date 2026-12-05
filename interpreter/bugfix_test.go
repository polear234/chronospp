package interpreter

import (
	"strings"
	"testing"

	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

// evalStr 跑一段源码，返回输出
func evalStr(t *testing.T, src string) string {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("解析失败: %v", p.Errors())
	}
	var sb strings.Builder
	old := SetOutput(&sb)
	defer SetOutput(old)

	env := object.NewEnvironment()
	if r := Eval(prog, env); r != nil && r.Type() == object.ERROR_OBJ {
		t.Fatalf("运行错误: %s", r.Inspect())
	}
	return sb.String()
}

// ── 字符串方法补充 ─────────────────────────────

func TestStringSlice(t *testing.T) {
	out := evalStr(t, `print("abcdef".slice(1, 3))`)
	if strings.TrimSpace(out) != "bc" {
		t.Errorf("slice(1,3) = %q, want bc", out)
	}
}

func TestStringSliceNegative(t *testing.T) {
	out := evalStr(t, `print("abcdef".slice(-3, -1))`)
	if strings.TrimSpace(out) != "de" {
		t.Errorf("slice(-3,-1) = %q, want de", out)
	}
}

func TestStringSliceUnicode(t *testing.T) {
	out := evalStr(t, `print("你好世界".slice(1, 3))`)
	if strings.TrimSpace(out) != "好世" {
		t.Errorf("Unicode slice = %q, want 好世", out)
	}
}

func TestStringIndexOf(t *testing.T) {
	out := evalStr(t, `print("abcdef".indexOf("cd"))`)
	if strings.TrimSpace(out) != "2" {
		t.Errorf("indexOf = %q, want 2", out)
	}
}

func TestStringIndexOfNotFound(t *testing.T) {
	out := evalStr(t, `print("abcdef".indexOf("zz"))`)
	if strings.TrimSpace(out) != "-1" {
		t.Errorf("indexOf(未找到) = %q, want -1", out)
	}
}

func TestStringConcat(t *testing.T) {
	out := evalStr(t, `print("ab".concat("cd", "ef"))`)
	if strings.TrimSpace(out) != "abcdef" {
		t.Errorf("concat = %q", out)
	}
}

func TestStringReverse(t *testing.T) {
	out := evalStr(t, `print("abcdef".reverse())`)
	if strings.TrimSpace(out) != "fedcba" {
		t.Errorf("reverse = %q", out)
	}
}

func TestStringReverseUnicode(t *testing.T) {
	out := evalStr(t, `print("你好世界".reverse())`)
	if strings.TrimSpace(out) != "界世好你" {
		t.Errorf("Unicode reverse = %q", out)
	}
}

func TestStringJoin(t *testing.T) {
	out := evalStr(t, `print("abc".join("-"))`)
	if strings.TrimSpace(out) != "a-b-c" {
		t.Errorf("join = %q", out)
	}
}

// ── 泛型函数参数 ───────────────────────────────

func TestGenericFunctionParam(t *testing.T) {
	out := evalStr(t, `
fn maxOf<T>(a, b) {
    if a > b { return a }
    return b
}
print(maxOf(3, 7))
`)
	if strings.TrimSpace(out) != "7" {
		t.Errorf("泛型函数 = %q, want 7", out)
	}
}

func TestGenericMultiParams(t *testing.T) {
	out := evalStr(t, `
fn pair<T, U>(a, b) { return a + b }
print(pair(1, 2))
`)
	if strings.TrimSpace(out) != "3" {
		t.Errorf("多泛型参数 = %q, want 3", out)
	}
}

func TestLessThanNotParsedAsGeneric(t *testing.T) {
	// fn f(a) { if a < 3 ... } 里的 < 不能被当成泛型
	out := evalStr(t, `
fn f(a) {
    if a < 3 { return "small" }
    return "big"
}
print(f(1))
print(f(5))
`)
	if !strings.Contains(out, "small") || !strings.Contains(out, "big") {
		t.Errorf("比较运算被误判成泛型: %q", out)
	}
}

// ── traveller 属性 ─────────────────────────────

func TestTravellerHistory(t *testing.T) {
	out := evalStr(t, `
let traveller c = 0
c = 5
c = 10
print(c.history)
`)
	if !strings.Contains(out, "0") || !strings.Contains(out, "5") {
		t.Errorf("history = %q", out)
	}
}

func TestTravellerStep(t *testing.T) {
	out := evalStr(t, `
let traveller c = 0
c = 5
c = 10
print(c.step)
`)
	if strings.TrimSpace(out) != "2" {
		t.Errorf("step = %q, want 2", out)
	}
}

func TestTravellerCurrent(t *testing.T) {
	out := evalStr(t, `
let traveller c = 0
c = 42
print(c.current)
`)
	if strings.TrimSpace(out) != "42" {
		t.Errorf("current = %q, want 42", out)
	}
}

func TestTravellerRollbackStillWorks(t *testing.T) {
	out := evalStr(t, `
let traveller c = 0
c = 5
c = 10
c.rollback()
print(c)
`)
	if strings.TrimSpace(out) != "5" {
		t.Errorf("rollback 后 = %q, want 5", out)
	}
}

// ── 新增数组函数 ───────────────────────────────

func TestUnique(t *testing.T) {
	out := evalStr(t, `print(unique({1,2,2,3,1}))`)
	if strings.TrimSpace(out) != "[1, 2, 3]" {
		t.Errorf("unique = %q", out)
	}
}

func TestFlatten(t *testing.T) {
	out := evalStr(t, `print(flatten({{1,2},{3,4}}))`)
	if strings.TrimSpace(out) != "[1, 2, 3, 4]" {
		t.Errorf("flatten = %q", out)
	}
}

func TestZip(t *testing.T) {
	out := evalStr(t, `print(zip({1,2}, {"a","b"}))`)
	if !strings.Contains(out, "1") || !strings.Contains(out, "a") {
		t.Errorf("zip = %q", out)
	}
}

func TestEnumerate(t *testing.T) {
	out := evalStr(t, `print(enumerate({"x","y"}))`)
	if !strings.Contains(out, "0") || !strings.Contains(out, "x") {
		t.Errorf("enumerate = %q", out)
	}
}

func TestSum(t *testing.T) {
	out := evalStr(t, `print(sum({1,2,3,4}))`)
	if strings.TrimSpace(out) != "10" {
		t.Errorf("sum = %q, want 10", out)
	}
}

func TestSumFloat(t *testing.T) {
	out := evalStr(t, `print(sum({1.5, 2.5}))`)
	if strings.TrimSpace(out) != "4" {
		t.Errorf("sum 浮点 = %q, want 4", out)
	}
}

func TestProduct(t *testing.T) {
	out := evalStr(t, `print(product({1,2,3,4}))`)
	if strings.TrimSpace(out) != "24" {
		t.Errorf("product = %q, want 24", out)
	}
}

// ── bool 转换 ──────────────────────────────────

func TestBoolConversion(t *testing.T) {
	cases := []struct{ src, want string }{
		{`print(bool(0))`, "false"},
		{`print(bool(1))`, "true"},
		{`print(bool(""))`, "false"},
		{`print(bool("x"))`, "true"},
		{`print(bool({}))`, "false"},
		{`print(bool({1}))`, "true"},
	}
	for _, c := range cases {
		if got := strings.TrimSpace(evalStr(t, c.src)); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
}
