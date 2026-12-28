//go:build js

package interpreter

import "chronospp/object"

// newWindowModule WASM 版：浏览器环境不能启动原生窗口宿主。
func newWindowModule() *object.Module {
	env := object.NewEnvironment()
	env.Define("open", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		return newError("window.open 在浏览器/WASM 环境不可用（需要本机命令行版本）")
	}})
	env.Define("openFile", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		return newError("window.openFile 在浏览器/WASM 环境不可用（需要本机命令行版本）")
	}})
	env.Define("openHtml", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		return newError("window.openHtml 在浏览器/WASM 环境不可用（需要本机命令行版本）")
	}})
	env.Define("pickFolder", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		return newError("window.pickFolder 在浏览器/WASM 环境不可用（需要本机命令行版本）")
	}})
	env.Define("pickFile", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		return newError("window.pickFile 在浏览器/WASM 环境不可用（需要本机命令行版本）")
	}})
	env.Define("create", &object.Builtin{Fn: func(args ...object.Object) object.Object {
		return newError("window.create 在浏览器/WASM 环境不可用（需要本机命令行版本）")
	}})
	return &object.Module{Name: "window", Env: env, Exports: env.Snapshot()}
}
