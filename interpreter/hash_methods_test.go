package interpreter

import (
	"strings"
	"testing"
)

// 哈希的 remove(key)：删除一个键，返回是否真的删掉了。
// 这条曾经是能力缺口——哈希只有 length/keys/values/has，删不掉键，
// 写"待办清单"这类脚本时只能重建整个哈希。
func TestHashRemove(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"删除存在的键", `make dict h = {"a": 1}
str(h.remove("a"))`, "true"},
		{"删除不存在的键", `make dict h = {"a": 1}
str(h.remove("zzz"))`, "false"},
		{"删除后长度减少", `make dict h = {"a": 1, "b": 2}
h.remove("a")
str(h.length())`, "1"},
		{"删除后 has 为 false", `make dict h = {"a": 1}
h.remove("a")
str(h.has("a"))`, "false"},
		{"删除后 keys 不含该键", `make dict h = {"a": 1, "b": 2}
h.remove("a")
str(h.keys())`, "[b]"},
		{"数字键", `make dict n = {}
n[1] = "one"
n[2] = "two"
str(n.remove(1)) + "|" + str(n.keys()) + "|" + str(n.length())`, "true|[2]|1"},
		{"空哈希删除", `make dict h = {}
str(h.remove("x"))`, "false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evalErrSrc(t, tt.src)
			if isError(got) {
				t.Fatalf("失败: %s", got.Inspect())
			}
			if got.Inspect() != tt.want {
				t.Errorf("got %s, want %s", got.Inspect(), tt.want)
			}
		})
	}
}

// 哈希的 get(key[, default])：取键值，不存在时返回默认值（缺省 nil）。
func TestHashGet(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"取存在的键", `make dict h = {"a": 1}
str(h.get("a"))`, "1"},
		{"取不存在的键返回 nil", `make dict h = {"a": 1}
str(h.get("zzz"))`, "nil"},
		{"带默认值", `make dict h = {"a": 1}
h.get("zzz", "默认")`, "默认"},
		{"带默认值但键存在", `make dict h = {"a": 1}
h.get("a", "默认")`, "1"},
		{"数字键", `make dict n = {}
n[42] = "答案"
n.get(42)`, "答案"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evalErrSrc(t, tt.src)
			if isError(got) {
				t.Fatalf("失败: %s", got.Inspect())
			}
			if got.Inspect() != tt.want {
				t.Errorf("got %s, want %s", got.Inspect(), tt.want)
			}
		})
	}
}

// 完整的待办清单流程：增删改查 + 排序输出。
func TestTodoListFlow(t *testing.T) {
	src := `
make dict todos = {}
make seq = 0

fn add(title) {
    seq = seq + 1
    make id = seq
    todos[id] = {"title": title, "done": false}
    return id
}
fn markDone(id) {
    if !todos.has(id) { return "无此任务" }
    todos[id]["done"] = true
    return "已完成 #" + str(id)
}
fn remove(id) {
    if !todos.has(id) { return "无此任务" }
    todos.remove(id)
    return "已删除 #" + str(id)
}
fn listAll() {
    make keys = todos.keys()
    for id in sort(keys) {
        make t = todos[id]
        make flag = "[ ]"
        if t["done"] { flag = "[x]" }
        print(str(id) + ". " + flag + " " + t["title"])
    }
}
add("买菜")
add("写代码")
add("读手册")
markDone(2)
remove(3)
listAll()
`
	out := strings.TrimSpace(evalStr(t, src))
	want := "1. [ ] 买菜\n2. [x] 写代码"
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

// remove 之后再添加同键，应该能正常写入。
func TestHashRemoveThenReadd(t *testing.T) {
	got := evalErrSrc(t, `make dict h = {}
h["k"] = 1
h.remove("k")
h["k"] = 2
str(h.get("k"))`)
	if isError(got) {
		t.Fatalf("失败: %s", got.Inspect())
	}
	if got.Inspect() != "2" {
		t.Errorf("got %s, want 2", got.Inspect())
	}
}
