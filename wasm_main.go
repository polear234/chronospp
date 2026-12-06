//go:build js && wasm

package main

import (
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

var version = "2.3.0"

type runResult struct {
	Output string `json:"output"`
	Error  string `json:"error"`
	UI     string `json:"ui,omitempty"`   // ui.show() 生成的 HTML
}

func main() {
	// 交互式输入：脚本在后台 goroutine 里跑，Go 可以安全地挂起等待输入。
	//
	// 为什么必须这样：JS 调 Go（chronosRun）以及 Go 调 JS 都是**同步**的。
	// 如果 Go 在 chronosRun 的调用栈里挂起等输入，JS 事件循环会被冻结，
	// 用户在输入框里的按键事件永远派发不到 → Go 运行时判定死锁并退出。
	// 所以：chronosRun 立即返回，真正的执行放到后台 goroutine，
	// Go 在那里挂起等待，JS 事件循环全程自由。
	//
	// 流程：
	//  1. Go 调 JS 的 askInput(prompt) → JS 显示输入框并返回句柄（同步）
	//  2. Go 挂起在 channel 上
	//  3. 用户输入后，JS 调 chronosInputReady(value) 送值
	//  4. Go 恢复执行
	inputCh := make(chan string, 1)
	js.Global().Set("chronosInputReady", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		value := ""
		if len(args) > 0 {
			value = args[0].String()
		}
		select {
		case inputCh <- value:
		default:
		}
		return ""
	}))

	interpreter.SetInput(func(prompt string) string {
		if prompt != "" {
			// 提示字显示在输出区（ReadInput 在 inputFunc 非 nil 时不会打印）
			js.Global().Call("chronosStream", prompt)
		}
		// 前端提供 askInput 时走网页输入框；否则降级到浏览器原生 prompt()
		if js.Global().Get("askInput").Type() == js.TypeFunction {
			js.Global().Call("askInput", prompt)
			return <-inputCh
		}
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
	// 保持 Go 运行时存活，以便持续接收 JS 调用。
	// 用 JS 的 setInterval 注册一个空回调作为心跳：
	// 它让 Go 运行时始终有"待处理事件"，避免所有 goroutine 阻塞时被判定死锁。
	js.Global().Call("setInterval", js.FuncOf(func(this js.Value, args []js.Value) any {
		return nil
	}), 200)
	select {}
}

// runJS 接收脚本源码。
//
// 立即返回（空 JSON），真正的执行放到后台 goroutine：
// 这样脚本在 input() 挂起等待时，JS 事件循环依然自由，
// 用户可以在网页输入框里打字、点发送。
// 执行结果通过 chronosStream（流式输出）和 chronosFinished（结束回调）送达前端。
func runJS(this js.Value, args []js.Value) any {
	src := ""
	if len(args) > 0 {
		src = args[0].String()
	}
	go func() {
		res := execute(src)
		b, _ := json.Marshal(res)
		if cb := js.Global().Get("chronosFinished"); cb.Type() == js.TypeFunction {
			cb.Invoke(string(b))
		}
	}()
	// 立即返回，让出控制权
	return "{}"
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

// streamWriter 是一个 io.Writer，每次 Write 都把内容推给前端的 chronosStream(text)。
// 这样脚本在 input() 阻塞等待时，之前 print 的内容和输入提示都已经显示到输出区，
// 不会出现"看不到提示字"的死锁。
type streamWriter struct{}

func (streamWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if s := js.Global().Get("chronosStream"); s.Type() == js.TypeFunction {
		s.Invoke(string(p))
	}
	return len(p), nil
}

func execute(src string) (result runResult) {
	// 每次执行前清空 UI 状态，避免多次运行元素累积（重复显示两套界面）
	interpreter.ResetUI()

	// 输出流式推给前端。脚本跑完后前端已显示全部内容，
	// 这里不再重复回传 output（避免二次渲染清空已显示的内容）。
	old := interpreter.SetOutput(streamWriter{})
	defer interpreter.SetOutput(old)

	l := lexer.New(src)
	p := parser.New(l)
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		result.Error = "语法错误:\n" + strings.Join(errs, "\n")
		return
	}

	env := object.NewEnvironment()
	object.AcquireGIL()
	r := interpreter.Eval(prog, env)
	object.ReleaseGIL()
	if r != nil && r.Type() == object.ERROR_OBJ {
		result.Error = r.Inspect()
	}

	// 脚本调用过 ui.show() 时，把生成的 HTML 带回去给前端渲染
	if uiHTML := interpreter.GetUIHTML(); uiHTML != "" {
		result.UI = uiHTML
	}
	return
}
