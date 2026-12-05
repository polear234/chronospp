package interpreter

import "chronospp/object"

// newStreamModule 构造 stream 模块。
//
// 以前 prints << / inputs >> 是语法糖，随时能用。现在收进 stream 模块，
// 要先 import "stream" 才能用 —— 这样它们和其他输入输出能力一样，
// 是显式引入的，不会让初学者误以为 << >> 是普通运算符。
func newStreamModule() *object.Module {
	env := object.NewEnvironment()

	// 这两个标记变量让求值器判断 stream 是否已导入。
	// 真正的 << >> 由 evalStreamExpression 处理，这里只做占位。
	env.Set("__stream_loaded__", &object.Boolean{Value: true})

	return &object.Module{
		Name: "stream",
		Env:  env,
		Exports: map[string]object.Object{
			"__stream_loaded__": &object.Boolean{Value: true},
		},
	}
}
