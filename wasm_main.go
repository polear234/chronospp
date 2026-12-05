//go:build js && wasm

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"syscall/js"

	"chronospp/interpreter"
	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

var version = "1.9.0"

type runResult struct {
	Output string `json:"output"`
	Error  string `json:"error"`
	UI     string `json:"ui,omitempty"`   // ui.show() 生成的 HTML
}

func main() {
	// 输入：调用 JS 的 prompt()（Android 里由 WebChromeClient 弹框）
	interpreter.SetInput(func(prompt string) string {
		v := js.Global().Call("prompt", prompt)
		if v.Type() == js.TypeNull || v.Type() == js.TypeUndefined {
			return ""
		}
		return v.String()
	})

	js.Global().Set("chronosRun", js.FuncOf(runJS))
	js.Global().Set("chronosCheck", js.FuncOf(checkJS))

	// UI 回调桥：JS 调 chronosUICallback(id, value) → 执行回调并返回新 HTML
	js.Global().Set("chronosUICallback", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) < 2 {
			return ""
		}
		id := args[0].String()
		value := args[1].String()
		return interpreter.InvokeUICallback(id, value)
	}))

	// 获取 UI HTML
	js.Global().Set("chronosUIHtml", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		return interpreter.GetUIHTML()
	}))
	// 虚拟文件系统：JS 侧维护 { "lib.chpp": "源码..." }，import 时从这里取
	interpreter.SetModuleReader(func(path string) ([]byte, error) {
		files := js.Global().Get("chronosFiles")
		if files.Type() != js.TypeObject {
			return nil, fmt.Errorf("module not found: %s", path)
		}
		// 依次尝试完整路径、文件名、带/不带扩展名
		cands := []string{path, filepath.Base(path)}
		base := filepath.Base(path)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		cands = append(cands, stem, stem+".chpp", base+".chpp", stem+".chpp", base+".chpp")
		for _, c := range cands {
			v := files.Get(c)
			if v.Type() == js.TypeString {
				return []byte(v.String()), nil
			}
		}
		return nil, fmt.Errorf("module not found: %s", path)
	})
	interpreter.SetModuleExists(func(path string) bool {
		files := js.Global().Get("chronosFiles")
		if files.Type() != js.TypeObject {
			return false
		}
		if files.Get(path).Type() == js.TypeString {
			return true
		}
		base := filepath.Base(path)
		if files.Get(base).Type() == js.TypeString {
			return true
		}
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		for _, n := range []string{stem, stem + ".chpp", stem + ".chpp"} {
			if files.Get(n).Type() == js.TypeString {
				return true
			}
		}
		return false
	})
	js.Global().Set("chronosVersion", js.FuncOf(func(this js.Value, args []js.Value) any {
		return "Chronospp " + version
	}))
	// 通知宿主已就绪（若宿主注册了 onChronosReady）
	if cb := js.Global().Get("onChronosReady"); cb.Type() == js.TypeFunction {
		cb.Invoke("Chronospp " + version)
	}
	// 阻塞，保持 Go 运行时存活以便持续接收 JS 调用
	select {}
}

// runJS 接收脚本源码，返回 JSON: {"output": "...", "error": "..."}
func runJS(this js.Value, args []js.Value) any {
	src := ""
	if len(args) > 0 {
		src = args[0].String()
	}
	res := execute(src)
	b, _ := json.Marshal(res)
	return string(b)
}

// checkJS 只做语法解析，不执行程序（用于编译前校验，等价于 C++ 的编译期检查）
func checkJS(this js.Value, args []js.Value) any {
	src := ""
	if len(args) > 0 {
		src = args[0].String()
	}
	l := lexer.New(src)
	p := parser.New(l)
	p.ParseProgram()
	errs := p.Errors()
	b, _ := json.Marshal(struct {
		OK    bool     `json:"ok"`
		Error string   `json:"error"`
		Count int      `json:"count"`
		Errs  []string `json:"errors"`
	}{OK: len(errs) == 0, Count: len(errs), Errs: errs, Error: strings.Join(errs, "\n")})
	return string(b)
}

func execute(src string) (result runResult) {
	// 每次执行前清空 UI 状态，避免多次运行元素累积（重复显示两套界面）
	interpreter.ResetUI()

	var buf bytes.Buffer
	old := interpreter.SetOutput(&buf)
	defer interpreter.SetOutput(old)

	l := lexer.New(src)
	p := parser.New(l)
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		result.Output = buf.String()
		result.Error = "语法错误:\n" + strings.Join(errs, "\n")
		return
	}

	env := object.NewEnvironment()
	r := interpreter.Eval(prog, env)
	result.Output = buf.String()
	if r != nil && r.Type() == object.ERROR_OBJ {
		result.Error = r.Inspect()
	}

	// 脚本调用过 ui.show() 时，把生成的 HTML 带回去给前端渲染
	if uiHTML := interpreter.GetUIHTML(); uiHTML != "" {
		result.UI = uiHTML
	}
	return
}
