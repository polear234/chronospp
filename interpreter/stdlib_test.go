//go:build !js

package interpreter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"chronospp/object"
)

// evalModule 在临时目录里跑脚本（避免命中用户装的同名包）
func evalModule(t *testing.T, src string) object.Object {
	t.Helper()
	tmp := t.TempDir()
	// 切到空目录，让 import 解析不到 ~/.chronos/packages
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)

	env := object.NewEnvironment()
	env.ImportDir = tmp
	return evalErrSrc(t, src)
}

func TestJsonModule(t *testing.T) {
	res := evalModule(t, `
import "json"
let o = json.parse("{\"a\":1,\"b\":[2,3],\"c\":\"x\"}")
"" + str(o["a"]) + "," + str(o["b"][1]) + "," + o["c"]
`)
	if isError(res) {
		t.Fatalf("json 模块出错: %s", res.Inspect())
	}
	if got := res.Inspect(); got != "1,3,x" {
		t.Errorf("解析结果不对: %s", got)
	}
}

func TestJsonStringify(t *testing.T) {
	res := evalModule(t, `
import "json"
json.stringify({"n": 1, "s": "a"})
`)
	s, ok := res.(*object.String)
	if !ok {
		t.Fatalf("应该返回字符串，实际 %s", res.Type())
	}
	if !strings.Contains(s.Value, `"n":1`) || !strings.Contains(s.Value, `"s":"a"`) {
		t.Errorf("stringify 结果不对: %s", s.Value)
	}
}

func TestJsonPretty(t *testing.T) {
	res := evalModule(t, `
import "json"
json.pretty({"x": 1})
`)
	s, ok := res.(*object.String)
	if !ok {
		t.Fatalf("应该返回字符串，实际 %s", res.Type())
	}
	if !strings.Contains(s.Value, "\n") {
		t.Errorf("pretty 应该有换行: %q", s.Value)
	}
}

func TestJsonValid(t *testing.T) {
	res := evalModule(t, `import "json"
json.valid("{\"a\":1}")`)
	if res.Inspect() != "true" {
		t.Errorf("合法 JSON 应该返回 true，实际 %s", res.Inspect())
	}
	res = evalModule(t, `import "json"
json.valid("{bad}")`)
	if res.Inspect() != "false" {
		t.Errorf("非法 JSON 应该返回 false，实际 %s", res.Inspect())
	}
}

func TestCryptoHashes(t *testing.T) {
	res := evalModule(t, `
import "crypto"
crypto.md5("abc")
`)
	if res.Inspect() != "900150983cd24fb0d6963f7d28e17f72" {
		t.Errorf("md5 不对: %s", res.Inspect())
	}

	res = evalModule(t, `import "crypto"
crypto.sha256("abc")`)
	want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if res.Inspect() != want {
		t.Errorf("sha256 不对: %s", res.Inspect())
	}
}

func TestCryptoBase64(t *testing.T) {
	res := evalModule(t, `
import "crypto"
crypto.base64Decode(crypto.base64Encode("你好，世界"))
`)
	if res.Inspect() != "你好，世界" {
		t.Errorf("base64 往返失败: %s", res.Inspect())
	}
}

func TestCryptoHex(t *testing.T) {
	res := evalModule(t, `
import "crypto"
crypto.hexEncode("AB")
`)
	if res.Inspect() != "4142" {
		t.Errorf("hexEncode 不对: %s", res.Inspect())
	}
	res = evalModule(t, `import "crypto"
crypto.hexDecode("4142")`)
	if res.Inspect() != "AB" {
		t.Errorf("hexDecode 不对: %s", res.Inspect())
	}
}

func TestCryptoRandomBytes(t *testing.T) {
	res := evalModule(t, `
import "crypto"
len(crypto.randomBytes(16))
`)
	if res.Inspect() != "32" { // 16 字节 → 32 个十六进制字符
		t.Errorf("randomBytes 长度不对: %s", res.Inspect())
	}
}

func TestFsReadWrite(t *testing.T) {
	tmp := t.TempDir()
	old, _ := os.Getwd()
	os.Chdir(tmp)
	defer os.Chdir(old)

	env := object.NewEnvironment()
	env.ImportDir = tmp
	target := filepath.Join(tmp, "test.txt")

	// Windows 路径含反斜杠，直接嵌进源码会被当成转义序列（\U \A \L \T 等），
	// 所以一律转成 / 再嵌入。Chronospp 的 fs.* 用的是 filepath，Windows 认 /。
	src := `import "fs"
fs.write("` + filepath.ToSlash(target) + `", "你好")
fs.read("` + filepath.ToSlash(target) + `")`
	res := evalErrSrc(t, src)
	if isError(res) {
		t.Fatalf("fs 读写失败: %s", res.Inspect())
	}
	if res.Inspect() != "你好" {
		t.Errorf("读回内容不对: %s", res.Inspect())
	}
}

func TestFsPathOps(t *testing.T) {
	tmp := t.TempDir()
	env := object.NewEnvironment()
	env.ImportDir = tmp

	// 期望值与平台相关：fs.base/dir/ext 直接映射到 filepath.*，
	// Windows 的分隔符是 \，不把 / 当分隔符，所以 dir("/a/b/c.chpp") 得到 "\a\b"。
	// 这里用 filepath 自己算期望值，保证在 Linux / macOS / Windows 上都成立。
	p := filepath.Join(string(filepath.Separator), "a", "b", "c.chpp")
	want := filepath.Base(p) + "|" + filepath.Dir(p) + "|" + filepath.Ext(p)

	src := `import "fs"
fs.base("` + filepath.ToSlash(p) + `") + "|" + fs.dir("` + filepath.ToSlash(p) + `") + "|" + fs.ext("` + filepath.ToSlash(p) + `")`
	res := evalErrSrc(t, src)
	if isError(res) {
		t.Fatalf("fs 路径操作失败: %s", res.Inspect())
	}
	if res.Inspect() != want {
		t.Errorf("路径操作结果不对: got %s, want %s", res.Inspect(), want)
	}
}
