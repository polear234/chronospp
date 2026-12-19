package interpreter

import (
	"encoding/json"

	"chronospp/object"
)

// ── json 模块 ────────────────────────────
// import "json"
//   json.parse(text)        → 对象
//   json.stringify(obj)     → 紧凑文本
//   json.pretty(obj)        → 缩进文本
//   json.valid(text)        → bool
//
// 前后端共用：本文件没有 build tag，原生和 WASM 构建都能用。
func newJsonModule() *object.Module {
	env := object.NewEnvironment()

	def := func(name string, fn func(args ...object.Object) object.Object) {
		env.Define(name, &object.Builtin{Fn: fn})
	}

	def("parse", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("json.parse 需要 1 个参数")
		}
		s, ok := args[0].(*object.String)
		if !ok {
			return newError("json.parse 的参数必须是字符串")
		}
		return jsonToObject(s.Value)
	})

	def("stringify", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("json.stringify 需要 1 个参数")
		}
		data, err := json.Marshal(objectToGo(args[0]))
		if err != nil {
			return newError("json.stringify 失败: %v", err)
		}
		return &object.String{Value: string(data)}
	})

	def("pretty", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("json.pretty 需要 1 个参数")
		}
		data, err := json.MarshalIndent(objectToGo(args[0]), "", "  ")
		if err != nil {
			return newError("json.pretty 失败: %v", err)
		}
		return &object.String{Value: string(data)}
	})

	def("valid", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("json.valid 需要 1 个参数")
		}
		s, ok := args[0].(*object.String)
		if !ok {
			return FALSE
		}
		var v any
		return nativeBool(json.Unmarshal([]byte(s.Value), &v) == nil)
	})

	return &object.Module{Name: "json", Env: env, Exports: env.Snapshot()}
}
