//go:build !js

package interpreter

import "chronospp/object"

// 把 applyFunction 注入给 server 模块，避免初始化环。
// req 非 nil 时作为处理函数的第一个参数传入（请求上下文）。
func init() {
	SetServerApplyFunc(func(fn *object.Function, req *object.Hash) object.Object {
		// HTTP handler 由 net/http 在自己的 goroutine 里并发调用。
		// 解释器不是并发安全的（脚本层有 GIL 语义），这里必须取 GIL：
		//   1) 修复数据竞争——两个请求同时写同一个全局变量会触发
		//      Go 运行时的 "fatal error: concurrent map writes"，脚本层的
		//      try/catch 救不了 runtime 级 fatal；
		//   2) 语义一致——脚本作者预期 GIL 存在，请求之间应当串行。
		// 代价是请求串行，但那本来就是 GIL 的语义，不是这次改动引入的。
		object.AcquireGIL()
		defer object.ReleaseGIL()

		if req == nil {
			return applyFunction(fn, nil, nil)
		}
		return applyFunction(fn, []object.Object{req}, nil)
	})
}
