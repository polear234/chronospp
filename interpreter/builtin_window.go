//go:build !js

package interpreter

import (
	"os"
	"os/exec"
	"strconv"
	"strings"

	"chronospp/object"
)

// newWindowModule 构造原生窗口模块（Windows/Linux/macOS 命令行版）。
// window.open(title, width, height, url) 会启动平台 WebView 宿主并阻塞到窗口关闭。
func newWindowModule() *object.Module {
	env := object.NewEnvironment()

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

	return &object.Module{Name: "window", Env: env, Exports: env.Snapshot()}
}

// windowRunHost 启动平台 WebView 宿主并等待窗口关闭。
func windowRunHost(name, title string, width, height int64, mode, target string) object.Object {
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
