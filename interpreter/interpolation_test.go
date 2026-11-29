package interpreter

import (
	"testing"

	"chronospp/object"
)

func TestStringInterpolation(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"变量", `let name = "世界"; "你好，${name}！"`, "你好，世界！"},
		{"数字与表达式", `let n = 3; "结果 ${n + 2 * 4}"`, "结果 11"},
		{"数组与字典", `let a = [1, 2]; let d = {"x": 3}; "${a} / ${d["x"]}"`, "[1, 2] / 3"},
		{"函数调用", `fn twice(n) { return n * 2 }; "值=${twice(6)}"`, "值=12"},
		{"多个插值", `let a = 2; let b = 4; "${a}+${b}=${a+b}"`, "2+4=6"},
		{"嵌套字符串", `let a = [3, 4]; "${str(a[0]) + "!"}"`, "3!"},
		{"嵌套花括号", `let f = fn() { return 7 }; "${f()}"`, "7"},
		{"空文本", `let x = 1; "${x}"`, "1"},
		{"纯文本保持不变", `"普通字符串"`, "普通字符串"},
		{"单引号不插值", `let x = 1; '${x}'`, "${x}"},
		{"转义美元符", `let x = 1; "\${x}=${x}"`, "${x}=1"},
		{"插值中的引号", `let x = "a"; "${x == "a"}"`, "true"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evalErrSrc(t, tt.src)
			if isError(got) {
				t.Fatalf("求值失败：%s", got.Inspect())
			}
			s, ok := got.(*object.String)
			if !ok {
				t.Fatalf("应该得到字符串，实际 %s (%s)", got.Type(), got.Inspect())
			}
			if s.Value != tt.want {
				t.Errorf("得到 %q，期望 %q", s.Value, tt.want)
			}
		})
	}
}

func TestStringInterpolationInPrint(t *testing.T) {
	got := evalErrSrc(t, `let user = "小林"; print("你好 ${user}")`)
	if isError(got) {
		t.Fatalf("print 中的插值失败：%s", got.Inspect())
	}
}
