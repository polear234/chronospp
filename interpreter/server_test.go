package interpreter

import (
	"testing"

	"chronospp/object"
)

// 这些测试锁住 server 模块的路由匹配与请求上下文构造逻辑。
// HTTP 层的行为由 examples/todo 的例子和手工压测覆盖，
// 这里只测不依赖网络的纯逻辑部分。

func TestMatchPath(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		wantOK  bool
		wantID  string
	}{
		{"/api/todos", "/api/todos", true, ""},
		{"/api/todos/:id", "/api/todos/42", true, "42"},
		{"/api/todos/:id", "/api/todos/", false, ""},
		{"/api/todos/:id", "/api/todos", false, ""},
		{"/api/todos", "/api/todos/1", false, ""},
		{"/a/:x/b/:y", "/a/1/b/2", true, ""},
		{"/a/:x/b/:y", "/a/1/b/2/c", false, ""},
	}
	for _, c := range cases {
		params, ok := matchPath(c.pattern, c.path)
		if ok != c.wantOK {
			t.Errorf("matchPath(%q, %q) ok=%v, want %v", c.pattern, c.path, ok, c.wantOK)
			continue
		}
		if ok && c.wantID != "" {
			if params["id"] != c.wantID {
				t.Errorf("matchPath(%q, %q) id=%q, want %q", c.pattern, c.path, params["id"], c.wantID)
			}
		}
	}
}

func TestMatchPathMultipleParams(t *testing.T) {
	params, ok := matchPath("/a/:x/b/:y", "/a/1/b/2")
	if !ok {
		t.Fatal("应当匹配")
	}
	if params["x"] != "1" || params["y"] != "2" {
		t.Errorf("参数错了: %#v", params)
	}
}

func TestHashHelpers(t *testing.T) {
	h := newHash()
	put(h, "a", &object.String{Value: "hello"})
	put(h, "b", &object.Integer{Value: 42})

	v, ok := getHash(h, "a")
	if !ok {
		t.Fatal("a 应当存在")
	}
	if v.(*object.String).Value != "hello" {
		t.Errorf("a 的值错了: %v", v.Inspect())
	}

	v, ok = getHash(h, "b")
	if !ok {
		t.Fatal("b 应当存在")
	}
	if v.(*object.Integer).Value != 42 {
		t.Errorf("b 的值错了: %v", v.Inspect())
	}

	if _, ok := getHash(h, "missing"); ok {
		t.Error("不存在的键不该返回 true")
	}
}

func TestPlainOf(t *testing.T) {
	// 嵌套结构转普通 Go 值
	inner := newHash()
	put(inner, "n", &object.Integer{Value: 7})

	outer := newHash()
	put(outer, "name", &object.String{Value: "x"})
	put(outer, "inner", inner)
	put(outer, "arr", &object.Array{Elements: []object.Object{
		&object.Integer{Value: 1},
		&object.String{Value: "two"},
	}})
	put(outer, "nil", &object.Nil{})
	put(outer, "flag", &object.Boolean{Value: true})

	got, ok := plainOf(outer).(map[string]interface{})
	if !ok {
		t.Fatal("顶层应当是 map")
	}
	if got["name"] != "x" {
		t.Errorf("name = %v", got["name"])
	}
	if got["flag"] != true {
		t.Errorf("flag = %v", got["flag"])
	}
	if got["nil"] != nil {
		t.Errorf("nil 应当是 nil, 得到 %v", got["nil"])
	}
	arr, ok := got["arr"].([]interface{})
	if !ok || len(arr) != 2 {
		t.Fatalf("arr = %#v", got["arr"])
	}
	if arr[0] != int64(1) {
		t.Errorf("arr[0] = %#v", arr[0])
	}
	if arr[1] != "two" {
		t.Errorf("arr[1] = %#v", arr[1])
	}
}
