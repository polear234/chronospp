//go:build js

package interpreter

import (
	"encoding/json"
	"strings"
	"syscall/js"

	"chronospp/object"
)

// newRequestsModule WASM 版：用同步 XMLHttpRequest 发请求。
//
// 为什么是同步 XHR：Chronospp 的脚本执行是同步的（解释器一路 Eval 到底），
// 没有 async/await 语法。浏览器的 fetch 是异步的，拿不到返回值。
// 同步 XMLHttpRequest 虽然被标记为 deprecated，但它仍是浏览器里唯一
// 能在同步调用里拿到响应的方式（主线程和 Worker 都可用），
// 所以前端脚本也能像后端一样写 requests.get(...) 然后直接读 r["text"]。
//
// 如果宿主环境没有 XMLHttpRequest（例如某些嵌入式 WebView），
// 会返回明确的错误而不是静默失败。
func newRequestsModule() *object.Module {
	env := object.NewEnvironment()

	unavailable := func(name string) func(args ...object.Object) object.Object {
		return func(args ...object.Object) object.Object {
			return newError("requests.%s 在浏览器/WASM 环境不可用（需要本机命令行版本）", name)
		}
	}

	// 构造响应哈希，字段与原生版 requests 保持一致：
	// status / ok / text / url / headers
	makeResponse := func(xhr js.Value, method, reqURL string) object.Object {
		pairs := map[object.HashKey]object.HashPair{}
		put := func(k string, v object.Object) {
			key := &object.String{Value: k}
			pairs[key.HashKey()] = object.HashPair{Key: key, Value: v}
		}
		status := xhr.Get("status").Int()
		put("status", &object.Integer{Value: int64(status)})
		put("ok", nativeBool(status >= 200 && status < 300))
		put("text", &object.String{Value: xhr.Get("responseText").String()})
		put("url", &object.String{Value: reqURL})

		hdrPairs := map[object.HashKey]object.HashPair{}
		rawHeaders := xhr.Call("getAllResponseHeaders").String()
		for _, line := range strings.Split(rawHeaders, "\r\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			idx := strings.Index(line, ":")
			if idx < 0 {
				continue
			}
			name := strings.ToLower(strings.TrimSpace(line[:idx]))
			val := strings.TrimSpace(line[idx+1:])
			hk := &object.String{Value: name}
			hdrPairs[hk.HashKey()] = object.HashPair{
				Key:   hk,
				Value: &object.String{Value: val},
			}
		}
		put("headers", &object.Hash{Pairs: hdrPairs})
		return &object.Hash{Pairs: pairs}
	}

	extractHeaders := func(o object.Object) map[string]string {
		out := map[string]string{}
		if h, ok := o.(*object.Hash); ok {
			for _, pair := range h.Pairs {
				if k, ok := pair.Key.(*object.String); ok {
					out[k.Value] = pair.Value.Inspect()
				}
			}
		}
		return out
	}

	doRequest := func(method, rawURL string, headers map[string]string, body string) object.Object {
		xhrCtor := js.Global().Get("XMLHttpRequest")
		if xhrCtor.Type() != js.TypeFunction {
			return newError("requests: 当前环境没有 XMLHttpRequest，浏览器端请求不可用")
		}
		xhr := xhrCtor.New()
		xhr.Call("open", method, rawURL, false) // false = 同步
		if _, ok := headers["User-Agent"]; !ok {
			xhr.Call("setRequestHeader", "User-Agent", "Chronospp/1.0")
		}
		for k, v := range headers {
			xhr.Call("setRequestHeader", k, v)
		}
		if method == "HEAD" || body == "" {
			xhr.Call("send")
		} else {
			xhr.Call("send", body)
		}
		return makeResponse(xhr, method, rawURL)
	}

	// ── get(url, headers?) ──────────────
	env.Define("get", &object.Builtin{
		Fn: func(args ...object.Object) object.Object {
			if len(args) < 1 {
				return newError("requests.get 需要 URL")
			}
			headers := map[string]string{}
			if len(args) > 1 {
				headers = extractHeaders(args[1])
			}
			return doRequest("GET", args[0].Inspect(), headers, "")
		},
	})

	// ── post(url, data?, headers?) ──────
	env.Define("post", &object.Builtin{
		Fn: func(args ...object.Object) object.Object {
			if len(args) < 1 {
				return newError("requests.post 需要 URL")
			}
			u := args[0].Inspect()
			headers := map[string]string{}
			body := ""
			if len(args) > 1 && args[1] != NIL {
				switch v := args[1].(type) {
				case *object.Hash:
					b, err := json.Marshal(objectToGo(v))
					if err != nil {
						return newError("requests.post: 序列化失败: %v", err)
					}
					body = string(b)
					headers["Content-Type"] = "application/json"
				case *object.String:
					body = v.Value
				default:
					body = args[1].Inspect()
				}
			}
			if len(args) > 2 {
				for k, val := range extractHeaders(args[2]) {
					headers[k] = val
				}
			}
			return doRequest("POST", u, headers, body)
		},
	})

	// ── put / delete / head ─────────────
	for _, method := range []string{"put", "delete", "head"} {
		m := strings.ToUpper(method)
		name := method
		env.Define(name, &object.Builtin{
			Fn: func(args ...object.Object) object.Object {
				if len(args) < 1 {
					return newError("requests.%s 需要 URL", name)
				}
				u := args[0].Inspect()
				headers := map[string]string{}
				body := ""
				if len(args) > 1 && args[1] != NIL && m != "HEAD" {
					body = args[1].Inspect()
				}
				if len(args) > 2 {
					for k, v := range extractHeaders(args[2]) {
						headers[k] = v
					}
				}
				return doRequest(m, u, headers, body)
			},
		})
	}

	// ── getJson(url) ────────────────────
	env.Define("getJson", &object.Builtin{
		Fn: func(args ...object.Object) object.Object {
			if len(args) < 1 {
				return newError("requests.getJson 需要 URL")
			}
			u := args[0].Inspect()
			headers := map[string]string{"Accept": "application/json"}
			resp := doRequest("GET", u, headers, "")
			if isError(resp) {
				return resp
			}
			h, ok := resp.(*object.Hash)
			if !ok {
				return newError("requests.getJson: 内部错误")
			}
			var text string
			for _, pair := range h.Pairs {
				if k, ok := pair.Key.(*object.String); ok && k.Value == "text" {
					if s, ok := pair.Value.(*object.String); ok {
						text = s.Value
					}
				}
			}
			return jsonToObject(text)
		},
	})

	// ── download：浏览器里不能写本地文件 ──
	env.Define("download", &object.Builtin{
		Fn: unavailable("download"),
	})

	// ── quote ───────────────────────────
	env.Define("quote", &object.Builtin{
		Fn: func(args ...object.Object) object.Object {
			if len(args) < 1 {
				return newError("requests.quote 需要字符串")
			}
			s := args[0].Inspect()
			// URL 编码：与原生版 url.QueryEscape 对齐
			out := ""
			for _, c := range []byte(s) {
				if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
					(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
					out += string(c)
				} else if c == ' ' {
					out += "+"
				} else {
					out += "%" + hexByte(c)
				}
			}
			return &object.String{Value: out}
		},
	})

	return &object.Module{
		Name:    "requests",
		Env:     env,
		Exports: env.Snapshot(),
	}
}

func hexByte(b byte) string {
	const hex = "0123456789ABCDEF"
	return string([]byte{hex[b>>4], hex[b&0xF]})
}
