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
		host := os.Getenv("CHRONOS_WEBVIEW_HOST")
		if host == "" {
			host = "chronos-webview"
		}
		cmd := exec.Command(host,
			"--title", title.Value,
			"--width", strconv.FormatInt(width.Value, 10),
			"--height", strconv.FormatInt(height.Value, 10),
			"--url", url.Value,
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			message := strings.TrimSpace(string(out))
			if message != "" {
				return newError("window.open 失败: %s", message)
			}
			return newError("window.open 失败: %v", err)
		}
		return NIL
	}})

	return &object.Module{Name: "window", Env: env, Exports: env.Snapshot()}
}
