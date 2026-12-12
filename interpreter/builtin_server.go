//go:build !js

package interpreter

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"chronospp/object"
)

// 路由表：路径 → 处理函数
var (
	serverMu     sync.Mutex
	serverRoutes map[string]*serverRoute
	serverWrap   func(fn *object.Function, req *object.Hash) object.Object
)

// serverRoute 一条路由
type serverRoute struct {
	method  string
	path    string // 形如 /api/todos/:id，支持 :name 形式的路径参数
	handler *object.Function
	// wantsReq 为 true 时把请求上下文作为第一个参数传给处理函数
	wantsReq bool
}

// SetServerApplyFunc 由 evaluator 注入调用函数，避免初始化环。
// req 为 nil 表示不带请求上下文（兼容旧的 0 参数 handler）。
func SetServerApplyFunc(f func(fn *object.Function, req *object.Hash) object.Object) {
	serverWrap = f
}

// newServerModule 构造 server 模块：简单的 HTTP 服务
func newServerModule() *object.Module {
	env := object.NewEnvironment()

	def := func(name string, fn func(args ...object.Object) object.Object) {
		env.Define(name, &object.Builtin{Fn: fn})
	}

	// ── 注册路由（旧 API：handler 不接收参数） ──────────────────────────
	def("get", func(args ...object.Object) object.Object {
		return registerRoute("GET", args, false)
	})
	def("post", func(args ...object.Object) object.Object {
		return registerRoute("POST", args, false)
	})
	def("put", func(args ...object.Object) object.Object {
		return registerRoute("PUT", args, false)
	})
	def("delete", func(args ...object.Object) object.Object {
		return registerRoute("DELETE", args, false)
	})

	// ── 注册路由（新 API：handler(ctx) 拿到完整请求） ──────────────────
	def("route", func(args ...object.Object) object.Object {
		if len(args) != 3 {
			return newError("server.route 需要 3 个参数（方法, 路径, 处理函数）")
		}
		m, ok := args[0].(*object.String)
		if !ok {
			return newError("server.route 的方法必须是字符串")
		}
		return registerRoute(strings.ToUpper(m.Value), args[1:], true)
	})

	// 便捷写法（x = 带 context）
	def("getx", func(args ...object.Object) object.Object { return registerRoute("GET", args, true) })
	def("postx", func(args ...object.Object) object.Object { return registerRoute("POST", args, true) })
	def("putx", func(args ...object.Object) object.Object { return registerRoute("PUT", args, true) })
	def("deletex", func(args ...object.Object) object.Object { return registerRoute("DELETE", args, true) })

	// ── 路由表（调试用） ────────────────────────────────────────────
	def("routes", func(args ...object.Object) object.Object {
		serverMu.Lock()
		defer serverMu.Unlock()
		out := make([]object.Object, 0, len(serverRoutes))
		for _, rt := range serverRoutes {
			out = append(out, &object.String{Value: rt.method + " " + rt.path})
		}
		return &object.Array{Elements: out}
	})

	// ── 启动 ────────────────────────────────────────────────────────
	def("listen", func(args ...object.Object) object.Object {
		return listenServer(args, nil)
	})

	// server.serve(port, staticDir) —— 未命中 API 的请求走静态文件
	def("serve", func(args ...object.Object) object.Object {
		if len(args) != 2 {
			return newError("server.serve 需要 2 个参数（端口, 静态目录）")
		}
		d, ok := args[1].(*object.String)
		if !ok {
			return newError("server.serve 的静态目录必须是字符串")
		}
		return listenServer(args[:1], &d.Value)
	})

	return &object.Module{
		Name:    "server",
		Env:     env,
		Exports: env.Snapshot(),
	}
}

// listenServer 启动 HTTP 服务。staticDir 非空时未命中 API 的请求走静态文件。
func listenServer(args []object.Object, staticDir *string) object.Object {
	if len(args) != 1 {
		return newError("server.listen 需要 1 个参数（端口）")
	}
	port, ok := args[0].(*object.Integer)
	if !ok {
		return newError("server.listen 的端口必须是整数")
	}

	serverMu.Lock()
	routes := make([]*serverRoute, 0, len(serverRoutes))
	for _, v := range serverRoutes {
		routes = append(routes, v)
	}
	serverMu.Unlock()

	if len(routes) == 0 {
		return newError("server.listen 之前至少要先注册一个路由（server.get / server.post）")
	}

	handler := buildMux(routes, staticDir)

	fmt.Printf("监听 http://localhost:%d（%d 个路由）\n", port.Value, len(routes))

	// ListenAndServe 会一直阻塞。它必须**在释放 GIL 的状态下**运行：
	//   - 否则整个解释器被一个阻塞调用占住，请求处理函数永远取不到 GIL（死锁）；
	//   - 请求处理函数自己会 AcquireGIL（见 server_hook_nojs.go），
	//     所以脚本层的并发语义仍然是串行的，不会出现两个请求同时改同一个全局变量。
	released := object.TryReleaseGIL()
	err := http.ListenAndServe(fmt.Sprintf(":%d", port.Value), handler)
	if released {
		object.AcquireGIL()
	}
	if err != nil {
		return newError("server.listen 失败: %v", err)
	}
	return NIL
}

// buildMux 把路由表编译成 http.Handler。
// 手动匹配而不是用 http.ServeMux，是为了支持 :param 路径参数。
func buildMux(routes []*serverRoute, staticDir *string) http.Handler {
	var fileHandler http.Handler
	if staticDir != nil {
		fileHandler = http.FileServer(http.Dir(*staticDir))
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var matched *serverRoute
		var params map[string]string
		for _, rt := range routes {
			if rt.method != r.Method {
				continue
			}
			if p, ok := matchPath(rt.path, r.URL.Path); ok {
				matched = rt
				params = p
				break
			}
		}

		if matched == nil {
			if fileHandler != nil {
				fileHandler.ServeHTTP(w, r)
				return
			}
			http.Error(w, "not found: "+r.URL.Path, http.StatusNotFound)
			return
		}

		if serverWrap == nil {
			http.Error(w, "server not ready", http.StatusInternalServerError)
			return
		}

		var ctxObj *object.Hash
		if matched.wantsReq {
			ctxObj = buildRequestContext(r, params)
		}

		res := serverWrap(matched.handler, ctxObj)
		writeResponse(w, res)
	})
}

// buildRequestContext 把 HTTP 请求打包成 Chronospp 哈希表
func buildRequestContext(r *http.Request, params map[string]string) *object.Hash {
	body := ""
	if r.Body != nil {
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)) // 1 MB 上限
		if err == nil {
			body = string(b)
		}
		r.Body.Close()
	}

	query := newHash()
	for k, vs := range r.URL.Query() {
		if len(vs) > 0 {
			query.Set(hashKeyOf(k), object.HashPair{Key: &object.String{Value: k}, Value: &object.String{Value: vs[0]}})
		}
	}

	headers := newHash()
	for k, vs := range r.Header {
		if len(vs) > 0 {
			lk := strings.ToLower(k)
			headers.Set(hashKeyOf(lk), object.HashPair{Key: &object.String{Value: lk}, Value: &object.String{Value: vs[0]}})
		}
	}

	ps := newHash()
	for k, v := range params {
		ps.Set(hashKeyOf(k), object.HashPair{Key: &object.String{Value: k}, Value: &object.String{Value: v}})
	}

	ctx := newHash()
	put(ctx, "method", &object.String{Value: r.Method})
	put(ctx, "path", &object.String{Value: r.URL.Path})
	put(ctx, "query", query)
	put(ctx, "headers", headers)
	put(ctx, "params", ps)
	put(ctx, "body", &object.String{Value: body})
	return ctx
}

// newHash 建一个空哈希
func newHash() *object.Hash {
	return &object.Hash{Pairs: map[object.HashKey]object.HashPair{}}
}

// hashKeyOf 由字符串得到哈希键
func hashKeyOf(s string) object.HashKey {
	return (&object.String{Value: s}).HashKey()
}

// put 往哈希里塞一个键值
func put(h *object.Hash, k string, v object.Object) {
	h.Set(hashKeyOf(k), object.HashPair{Key: &object.String{Value: k}, Value: v})
}

// getHash 取哈希里的值
func getHash(h *object.Hash, k string) (object.Object, bool) {
	pair, ok := h.Get(hashKeyOf(k))
	if !ok {
		return nil, false
	}
	return pair.Value, true
}

// writeResponse 把处理函数的返回值写回 HTTP 响应。
//
// 返回值约定：
//   - NIL / nil  → 200 空响应
//   - ERROR      → 500
//   - HASH       → 结构化响应 {status, headers, body}
//   - 其它       → 200 + text/plain（与原行为一致）
func writeResponse(w http.ResponseWriter, res object.Object) {
	if res == nil || res == NIL {
		w.WriteHeader(http.StatusOK)
		return
	}
	if res.Type() == object.ERROR_OBJ {
		http.Error(w, res.Inspect(), http.StatusInternalServerError)
		return
	}

	if h, ok := res.(*object.Hash); ok {
		status := http.StatusOK
		if v, ok := getHash(h, "status"); ok {
			if i, ok := v.(*object.Integer); ok {
				status = int(i.Value)
			}
		}

		ct := ""
		if v, ok := getHash(h, "headers"); ok {
			if hd, ok := v.(*object.Hash); ok {
				for _, pair := range hd.Pairs {
					ks, ok1 := pair.Key.(*object.String)
					vs, ok2 := pair.Value.(*object.String)
					if ok1 && ok2 {
						w.Header().Set(ks.Value, vs.Value)
					}
				}
			}
		}
		ct = w.Header().Get("Content-Type")

		if v, ok := getHash(h, "body"); ok {
			if s, ok := v.(*object.String); ok {
				if ct == "" {
					w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				}
				w.WriteHeader(status)
				fmt.Fprint(w, s.Value)
				return
			}
			if ct == "" {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
			}
			w.WriteHeader(status)
			if b, err := json.Marshal(plainOf(v)); err == nil {
				w.Write(b)
			}
			return
		}
		w.WriteHeader(status)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, res.Inspect())
}

// plainOf 把 Chronospp 对象转成可 json.Marshal 的 Go 值
func plainOf(o object.Object) interface{} {
	switch v := o.(type) {
	case *object.String:
		return v.Value
	case *object.Integer:
		return v.Value
	case *object.Float:
		return v.Value
	case *object.Boolean:
		return v.Value
	case *object.Nil:
		return nil
	case *object.Array:
		out := make([]interface{}, 0, len(v.Elements))
		for _, e := range v.Elements {
			out = append(out, plainOf(e))
		}
		return out
	case *object.Hash:
		out := map[string]interface{}{}
		for _, pair := range v.Pairs {
			if ks, ok := pair.Key.(*object.String); ok {
				out[ks.Value] = plainOf(pair.Value)
			}
		}
		return out
	}
	return o.Inspect()
}

// matchPath 匹配 /a/:id 形式的路径。返回路径参数；不匹配返回 nil, false。
func matchPath(pattern, path string) (map[string]string, bool) {
	if pattern == path {
		return map[string]string{}, true
	}
	pp := strings.Split(strings.Trim(pattern, "/"), "/")
	ap := strings.Split(strings.Trim(path, "/"), "/")
	if len(pp) != len(ap) {
		return nil, false
	}
	params := map[string]string{}
	for i, seg := range pp {
		if strings.HasPrefix(seg, ":") {
			if ap[i] == "" {
				return nil, false
			}
			params[seg[1:]] = ap[i]
			continue
		}
		if seg != ap[i] {
			return nil, false
		}
	}
	return params, true
}

// registerRoute 注册路由
func registerRoute(method string, args []object.Object, wantsReq bool) object.Object {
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
		serverRoutes = make(map[string]*serverRoute)
	}
	key := method + " " + path.Value
	// 带 context 的版本覆盖旧版本；反过来不覆盖
	if old, exists := serverRoutes[key]; exists && old.wantsReq && !wantsReq {
		serverMu.Unlock()
		return NIL
	}
	serverRoutes[key] = &serverRoute{
		method:   method,
		path:     path.Value,
		handler:  handler,
		wantsReq: wantsReq,
	}
	serverMu.Unlock()

	return NIL
}
