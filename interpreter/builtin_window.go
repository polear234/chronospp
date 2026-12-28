//go:build !js

package interpreter

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"chronospp/object"
)

type windowHandle struct {
	title     string
	width     int64
	height    int64
	mode      string // url / html / file
	target    string
	eval      []string
	onMessage object.Object
	onEvent   object.Object
	mu        sync.Mutex
	control   string
}

// newWindowModule 构造原生窗口模块（Windows/Linux/macOS 命令行版）。
// window.open(title, width, height, url) 会启动平台 WebView 宿主并阻塞到窗口关闭。
func newWindowModule() *object.Module {
	env := object.NewEnvironment()

	env.Define("pickFolder", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 0 {
			return newError("window.pickFolder 不需要参数")
		}
		return windowPickFolder()
	}})
	env.Define("pickFile", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 0 {
			return newError("window.pickFile 不需要参数")
		}
		return windowPickFile()
	}})

	env.Define("open", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 4 {
			return newError("window.open 需要 4 个参数（标题, 宽度, 高度, URL）")
		}
		title, ok := args[0].(*object.String)
		if !ok {
			return newError("window.open 的标题必须是字符串")
		}
		width, ok1 := args[1].(*object.Integer)
		height, ok2 := args[2].(*object.Integer)
		if !ok1 || !ok2 {
			return newError("window.open 的宽度和高度必须是正整数")
		}
		if width.Value <= 0 || height.Value <= 0 {
			return newError("window.open 的宽度和高度必须是正整数")
		}
		url, ok := args[3].(*object.String)
		if !ok {
			return newError("window.open 的 URL 必须是字符串")
		}
		return windowRunHost("window.open", title.Value, width.Value, height.Value, "--url", url.Value)
	}})

	env.Define("openFile", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 4 {
			return newError("window.openFile 需要 4 个参数（标题, 宽度, 高度, HTML 文件路径）")
		}
		title, ok := args[0].(*object.String)
		if !ok {
			return newError("window.openFile 的标题必须是字符串")
		}
		width, ok1 := args[1].(*object.Integer)
		height, ok2 := args[2].(*object.Integer)
		if !ok1 || !ok2 || width.Value <= 0 || height.Value <= 0 {
			return newError("window.openFile 的宽度和高度必须是正整数")
		}
		path, ok := args[3].(*object.String)
		if !ok {
			return newError("window.openFile 的文件路径必须是字符串")
		}
		return windowRunHost("window.openFile", title.Value, width.Value, height.Value, "--html-file", path.Value)
	}})

	env.Define("openHtml", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 4 {
			return newError("window.openHtml 需要 4 个参数（标题, 宽度, 高度, HTML 内容）")
		}
		title, ok := args[0].(*object.String)
		if !ok {
			return newError("window.openHtml 的标题必须是字符串")
		}
		width, ok1 := args[1].(*object.Integer)
		height, ok2 := args[2].(*object.Integer)
		if !ok1 || !ok2 || width.Value <= 0 || height.Value <= 0 {
			return newError("window.openHtml 的宽度和高度必须是正整数")
		}
		html, ok := args[3].(*object.String)
		if !ok {
			return newError("window.openHtml 的 HTML 内容必须是字符串")
		}
		path, failure := windowWriteTempHTML(html.Value)
		if failure != "" {
			return newError("window.openHtml 失败: %s", failure)
		}
		defer os.Remove(path)
		return windowRunHost("window.openHtml", title.Value, width.Value, height.Value, "--html-file", path)
	}})

	env.Define("create", &object.Builtin{Fn: windowCreateHandle})

	return &object.Module{Name: "window", Env: env, Exports: env.Snapshot()}
}

func windowCreateHandle(args ...object.Object) object.Object {
	if len(args) != 3 {
		return newError("window.create 需要 3 个参数（标题, 宽度, 高度）")
	}
	title, ok := args[0].(*object.String)
	if !ok {
		return newError("window.create 的标题必须是字符串")
	}
	width, ok1 := args[1].(*object.Integer)
	height, ok2 := args[2].(*object.Integer)
	if !ok1 || !ok2 || width.Value <= 0 || height.Value <= 0 {
		return newError("window.create 的宽度和高度必须是正整数")
	}
	state := &windowHandle{
		title:  title.Value,
		width:  width.Value,
		height: height.Value,
		mode:   "url",
		target: "about:blank",
	}
	env := object.NewEnvironment()
	env.Define("loadUrl", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("window.loadUrl 需要一个字符串")
		}
		value, ok := args[0].(*object.String)
		if !ok {
			return newError("window.loadUrl 需要一个字符串")
		}
		state.mode = "url"
		state.target = value.Value
		return NIL
	}})
	env.Define("loadHtml", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("window.loadHtml 需要一个字符串")
		}
		value, ok := args[0].(*object.String)
		if !ok {
			return newError("window.loadHtml 需要一个字符串")
		}
		state.mode = "html"
		state.target = value.Value
		return NIL
	}})
	env.Define("loadFile", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("window.loadFile 需要一个字符串")
		}
		value, ok := args[0].(*object.String)
		if !ok {
			return newError("window.loadFile 需要一个字符串")
		}
		state.mode = "file"
		state.target = value.Value
		return NIL
	}})
	env.Define("setTitle", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("window.setTitle 需要一个字符串")
		}
		value, ok := args[0].(*object.String)
		if !ok {
			return newError("window.setTitle 需要一个字符串")
		}
		state.title = value.Value
		if windowHandleRunning(state) {
			if errObj := windowAppendControl(state, windowCommandLine("setTitle", windowBase64Text(value.Value)), "setTitle"); isError(errObj) {
				return errObj
			}
		}
		return NIL
	}})
	env.Define("setSize", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newError("window.setSize 需要两个参数（宽度, 高度）")
		}
		width, ok1 := args[0].(*object.Integer)
		height, ok2 := args[1].(*object.Integer)
		if !ok1 || !ok2 || width.Value <= 0 || height.Value <= 0 {
			return newError("window.setSize 的宽度和高度必须是正整数")
		}
		state.width = width.Value
		state.height = height.Value
		if windowHandleRunning(state) {
			if errObj := windowAppendControl(state, windowCommandLine("setSize",
				strconv.FormatInt(width.Value, 10), strconv.FormatInt(height.Value, 10)), "setSize"); isError(errObj) {
				return errObj
			}
		}
		return NIL
	}})
	env.Define("eval", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("window.eval 需要一个字符串")
		}
		value, ok := args[0].(*object.String)
		if !ok {
			return newError("window.eval 需要一个字符串")
		}
		if windowHandleRunning(state) {
			if errObj := windowAppendControl(state, windowCommandLine("eval", windowBase64Text(value.Value)), "eval"); isError(errObj) {
				return errObj
			}
		} else {
			state.eval = append(state.eval, value.Value)
		}
		return NIL
	}})
	env.Define("emit", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newError("window.emit 需要 2 个参数（事件名, 数据）")
		}
		name, ok := args[0].(*object.String)
		if !ok {
			return newError("window.emit 的事件名必须是字符串")
		}
		data, err := json.Marshal(objectToGo(args[1]))
		if err != nil {
			return newError("window.emit 失败: %v", err)
		}
		nameJSON, _ := json.Marshal(name.Value)
		line := fmt.Sprintf("{\"type\":\"chronos:event\",\"name\":%s,\"data\":%s}\n", nameJSON, data)
		return windowAppendControl(state, line, "emit")
	}})
	env.Define("onMessage", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("window.onMessage 需要一个函数")
		}
		switch args[0].(type) {
		case *object.Function, *object.Builtin, *object.Method:
			state.onMessage = args[0]
			return NIL
		default:
			return newError("window.onMessage 需要一个函数")
		}
	}})
	env.Define("onEvent", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("window.onEvent 需要一个函数")
		}
		switch args[0].(type) {
		case *object.Function, *object.Builtin, *object.Method:
			state.onEvent = args[0]
			return NIL
		default:
			return newError("window.onEvent 需要一个函数")
		}
	}})
	env.Define("run", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 0 {
			return newError("window.run 不需要参数")
		}
		return windowHandleRun(state, windowEvalArgs(state.eval))
	}})
	env.Define("show", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 0 {
			return newError("window.show 不需要参数")
		}
		return windowHandleRun(state, windowEvalArgs(state.eval))
	}})
	env.Define("close", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 0 {
			return newError("window.close 不需要参数")
		}
		if !windowHandleRunning(state) {
			return newError("window.close 只能在 run()/show() 期间调用")
		}
		return windowAppendControl(state, windowCommandLine("close"), "close")
	}})
	env.Define("minimize", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 0 {
			return newError("window.minimize 不需要参数")
		}
		if !windowHandleRunning(state) {
			return newError("window.minimize 只能在 run()/show() 期间调用")
		}
		return windowAppendControl(state, windowCommandLine("minimize"), "minimize")
	}})
	env.Define("maximize", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 0 {
			return newError("window.maximize 不需要参数")
		}
		if !windowHandleRunning(state) {
			return newError("window.maximize 只能在 run()/show() 期间调用")
		}
		return windowAppendControl(state, windowCommandLine("maximize"), "maximize")
	}})
	env.Define("restore", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 0 {
			return newError("window.restore 不需要参数")
		}
		if !windowHandleRunning(state) {
			return newError("window.restore 只能在 run()/show() 期间调用")
		}
		return windowAppendControl(state, windowCommandLine("restore"), "restore")
	}})
	env.Define("hide", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		if len(args) != 0 {
			return newError("window.hide 不需要参数")
		}
		if !windowHandleRunning(state) {
			return newError("window.hide 只能在 run()/show() 期间调用")
		}
		return windowAppendControl(state, windowCommandLine("hide"), "hide")
	}})
	return &object.Module{Name: "window-handle", Env: env, Exports: env.Snapshot()}
}

const windowHostEventPrefix = "@chronos-event "

func windowCommandLine(action string, args ...string) string {
	line := "@chronos-host " + action
	for _, arg := range args {
		line += " " + arg
	}
	return line + "\n"
}

func windowBase64Text(value string) string {
	return base64.StdEncoding.EncodeToString([]byte(value))
}

func windowHandleRunning(state *windowHandle) bool {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.control != ""
}

func windowAppendControl(state *windowHandle, line, name string) object.Object {
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.control == "" {
		return newError("window.%s 只能在 run()/show() 期间调用", name)
	}
	f, err := os.OpenFile(state.control, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return newError("window.%s 失败: %v", name, err)
	}
	_, writeErr := f.WriteString(line)
	closeErr := f.Close()
	if writeErr != nil {
		return newError("window.%s 失败: %v", name, writeErr)
	}
	if closeErr != nil {
		return newError("window.%s 失败: %v", name, closeErr)
	}
	return NIL
}

func windowHandleRun(state *windowHandle, extra []string) object.Object {
	var env []string
	if state.onMessage != nil {
		env = append(env, "CHRONOS_WEBVIEW_MESSAGES_STDOUT=1")
	}
	if state.onEvent != nil {
		env = append(env, "CHRONOS_WEBVIEW_EVENTS_STDOUT=1")
	}
	controlFile, err := os.CreateTemp("", "chronos-window-*.ctl")
	if err != nil {
		return newError("window.run 失败: %v", err)
	}
	controlPath := controlFile.Name()
	if err := controlFile.Close(); err != nil {
		os.Remove(controlPath)
		return newError("window.run 失败: %v", err)
	}
	defer os.Remove(controlPath)
	env = append(env, "CHRONOS_WEBVIEW_CONTROL_OUT="+controlPath)
	state.mu.Lock()
	state.control = controlPath
	state.mu.Unlock()
	defer func() {
		state.mu.Lock()
		state.control = ""
		state.mu.Unlock()
	}()
	var result object.Object
	runHost := func(mode, target string) object.Object {
		if state.onMessage != nil || state.onEvent != nil {
			return windowRunHostLive("window.run", state.title, state.width, state.height, mode, target, env, state.onMessage, state.onEvent, extra...)
		}
		return windowRunHostEnv("window.run", state.title, state.width, state.height, mode, target, env, extra...)
	}
	switch state.mode {
	case "url":
		result = runHost("--url", state.target)
	case "file":
		result = runHost("--html-file", state.target)
	case "html":
		path, failure := windowWriteTempHTML(state.target)
		if failure != "" {
			return newError("window.run 失败: %s", failure)
		}
		defer os.Remove(path)
		result = runHost("--html-file", path)
	default:
		return newError("window.run 失败: 未知的窗口内容类型")
	}
	state.mu.Lock()
	state.control = ""
	state.mu.Unlock()
	return result
}

func windowDispatchMessages(path string, callback object.Object) object.Object {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return NIL
		}
		return newError("window.run 失败: %v", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		result := windowApplyFn(callback, []object.Object{&object.String{Value: line}}, nil)
		if isError(result) {
			return result
		}
	}
	return NIL
}

func windowEvalArgs(scripts []string) []string {
	args := make([]string, 0, len(scripts)*2)
	for _, script := range scripts {
		args = append(args, "--eval-js", script)
	}
	return args
}

// windowPickPath 启动宿主原生选择对话框，返回选中路径或 NIL（取消）。
func windowPickPath(flag, name string) object.Object {
	host := os.Getenv("CHRONOS_WEBVIEW_HOST")
	if host == "" {
		host = "chronos-webview"
	}
	out, err := exec.Command(host, flag).CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(out))
		if message != "" {
			return newError("%s 失败: %s", name, message)
		}
		return newError("%s 失败: %v", name, err)
	}
	path := strings.TrimRight(string(out), "\r\n")
	if path == "" {
		return NIL
	}
	return &object.String{Value: path}
}

func windowPickFolder() object.Object { return windowPickPath("--pick-folder", "window.pickFolder") }

func windowPickFile() object.Object { return windowPickPath("--pick-file", "window.pickFile") }

// windowRunHost 启动平台 WebView 宿主并等待窗口关闭。
func windowRunHost(name, title string, width, height int64, mode, target string, extra ...string) object.Object {
	return windowRunHostEnv(name, title, width, height, mode, target, nil, extra...)
}

func windowRunHostEnv(name, title string, width, height int64, mode, target string, env []string, extra ...string) object.Object {
	host := os.Getenv("CHRONOS_WEBVIEW_HOST")
	if host == "" {
		host = "chronos-webview"
	}
	cmd := exec.Command(host,
		"--title", title,
		"--width", strconv.FormatInt(width, 10),
		"--height", strconv.FormatInt(height, 10),
		mode, target,
	)
	cmd.Args = append(cmd.Args, extra...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(out))
		if message != "" {
			return newError("%s 失败: %s", name, message)
		}
		return newError("%s 失败: %v", name, err)
	}
	return NIL
}

// windowRunHostLive 启动宿主并逐行读取 stdout，把每条消息立即交给回调。
func windowRunHostLive(name, title string, width, height int64, mode, target string, env []string, callback, eventCallback object.Object, extra ...string) object.Object {
	host := os.Getenv("CHRONOS_WEBVIEW_HOST")
	if host == "" {
		host = "chronos-webview"
	}
	cmd := exec.Command(host,
		"--title", title,
		"--width", strconv.FormatInt(width, 10),
		"--height", strconv.FormatInt(height, 10),
		mode, target,
	)
	cmd.Args = append(cmd.Args, extra...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return newError("%s 失败: %v", name, err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return newError("%s 失败: %v", name, err)
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, windowHostEventPrefix) {
			if eventCallback != nil {
				if errObj := windowApplyFn(eventCallback, []object.Object{&object.String{Value: strings.TrimPrefix(line, windowHostEventPrefix)}}, nil); isError(errObj) {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
					return errObj
				}
			}
			continue
		}
		if callback != nil {
			if errObj := windowApplyFn(callback, []object.Object{&object.String{Value: line}}, nil); isError(errObj) {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				return errObj
			}
		}
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	if scanErr != nil {
		return newError("%s 失败: %v", name, scanErr)
	}
	if waitErr != nil {
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			return newError("%s 失败: %s", name, message)
		}
		return newError("%s 失败: %v", name, waitErr)
	}
	return NIL
}

// windowWriteTempHTML 把 HTML 写入临时文件，返回路径或失败说明。
func windowWriteTempHTML(html string) (string, string) {
	f, err := os.CreateTemp("", "chronos-window-*.html")
	if err != nil {
		return "", "创建临时文件失败"
	}
	path := f.Name()
	if _, err := f.WriteString(html); err != nil {
		f.Close()
		os.Remove(path)
		return "", "写入临时文件失败"
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", "写入临时文件失败"
	}
	return path, ""
}
