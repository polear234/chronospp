//go:build !js

package interpreter

import "chronospp/object"

// 把 applyFunction 注入给 server 模块，避免初始化环
func init() {
	SetServerApplyFunc(func(fn *object.Function) object.Object {
		return applyFunction(fn, nil, nil)
	})
}
