//go:build !js

package interpreter

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"chronospp/object"
)

// 路由表：路径 → 处理函数
var (
	serverMu     sync.Mutex
	serverRoutes map[string]*object.Function
	serverWrap   func(fn *object.Function) object.Object
)

// SetServerApplyFunc 由 evaluator 注入调用函数，避免初始化环
func SetServerApplyFunc(f func(fn *object.Function) object.Object) {
	serverWrap = f
}

// newServerModule 构造 server 模块：简单的 HTTP 服务
func newServerModule() *object.Module {
	env := object.NewEnvironment()

	def := func(name string, fn func(args ...object.Object) object.Object) {
		env.Define(name, &object.Builtin{Fn: fn})
	}

	// server.get(path, handler)
	def("get", func(args ...object.Object) object.Object {
		return registerRoute("GET", args)
	})

	// server.post(path, handler)
	def("post", func(args ...object.Object) object.Object {
		return registerRoute("POST", args)
	})

	// server.put / delete
	def("put", func(args ...object.Object) object.Object {
		return registerRoute("PUT", args)
	})
	def("delete", func(args ...object.Object) object.Object {
		return registerRoute("DELETE", args)
	})

	// server.listen(port) 阻塞启动
	def("listen", func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("server.listen 需要 1 个参数（端口）")
		}
		port, ok := args[0].(*object.Integer)
		if !ok {
			return newError("server.listen 的端口必须是整数")
		}

		serverMu.Lock()
		routes := make(map[string]*object.Function)
		for k, v := range serverRoutes {
			routes[k] = v
		}
		serverMu.Unlock()

		if len(routes) == 0 {
			return newError("server.listen 之前至少要先注册一个路由（server.get / server.post）")
		}

		mux := http.NewServeMux()
		for pattern, handler := range routes {
			// pattern 形如 "GET /api/users"
			parts := strings.SplitN(pattern, " ", 2)
			method := parts[0]
			path := "/"
			if len(parts) == 2 {
				path = parts[1]
			}

			h := handler
			mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != method {
					http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
					return
				}
				if serverWrap == nil {
					http.Error(w, "server not ready", http.StatusInternalServerError)
					return
				}
				// 调用脚本里的处理函数，返回值当响应体
				res := serverWrap(h)
				if res == nil {
					w.WriteHeader(http.StatusOK)
					return
				}
				if res.Type() == object.ERROR_OBJ {
					http.Error(w, res.Inspect(), http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				fmt.Fprint(w, res.Inspect())
			})
		}

		fmt.Printf("监听 http://localhost:%d（%d 个路由）\n", port.Value, len(routes))
		if err := http.ListenAndServe(fmt.Sprintf(":%d", port.Value), mux); err != nil {
			return newError("server.listen 失败: %v", err)
		}
		return NIL
	})

	// server.routes() 查看已注册路由
	def("routes", func(args ...object.Object) object.Object {
		serverMu.Lock()
		defer serverMu.Unlock()
		var out []object.Object
		for k := range serverRoutes {
			out = append(out, &object.String{Value: k})
		}
		return &object.Array{Elements: out}
	})

	return &object.Module{
		Name:    "server",
		Env:     env,
		Exports: env.Snapshot(),
	}
}

// registerRoute 注册路由
func registerRoute(method string, args []object.Object) object.Object {
	if len(args) != 2 {
		return newError("server.%s 需要 2 个参数（路径, 处理函数）", strings.ToLower(method))
	}
	path, ok := args[0].(*object.String)
	if !ok {
		return newError("路径必须是字符串")
	}
	handler, ok := args[1].(*object.Function)
	if !ok {
		return newError("处理函数必须是 fn")
	}

	serverMu.Lock()
	if serverRoutes == nil {
		serverRoutes = make(map[string]*object.Function)
	}
	serverRoutes[method+" "+path.Value] = handler
	serverMu.Unlock()

	return NIL
}
