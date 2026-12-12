//go:build !js

package interpreter

import "chronospp/object"

// 把 applyFunction 注入给 server 模块，避免初始化环。
// req 非 nil 时作为处理函数的第一个参数传入（请求上下文）。
func init() {
	SetServerApplyFunc(func(fn *object.Function, req *object.Hash) object.Object {
		if req == nil {
			return applyFunction(fn, nil, nil)
		}
		return applyFunction(fn, []object.Object{req}, nil)
	})
}
