package interpreter

import "testing"

// {} 是空数组，不是空哈希。
// 要空哈希必须写 make dict d = {}。
// 这条曾经让"模拟支付系统"这类字典类代码整体跑不起来。
func TestEmptyBraceLiteralType(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"无标注 {} 是数组", `make e = {}
type(e)`, "ARRAY"},
		{"dict 标注 {} 是哈希", `make dict d = {}
type(d)`, "HASH"},
		{"非空带冒号是哈希", `make m = {"a": 1}
type(m)`, "HASH"},
		{"非空无冒号是数组", `make a = {1, 2}
type(a)`, "ARRAY"},
		{"方括号是数组", `make a = []
type(a)`, "ARRAY"},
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

// 空哈希必须能正常做键值读写。
func TestEmptyHashUsable(t *testing.T) {
	got := evalErrSrc(t, `make dict d = {}
d["alice"] = {"balance": 1000}
d["alice"]["balance"] = 500
str(d["alice"]["balance"])`)
	if isError(got) {
		t.Fatalf("空哈希不可用: %s", got.Inspect())
	}
	if got.Inspect() != "500" {
		t.Errorf("got %s, want 500", got.Inspect())
	}
}

// 空数组按字符串下标赋值会报错（这正是要写 make dict 的原因）。
func TestEmptyArrayStringIndexFails(t *testing.T) {
	got := evalErrSrc(t, `make e = {}
e["alice"] = 1`)
	if !isError(got) {
		t.Errorf("空数组用字符串下标赋值应报错，got %s", got.Inspect())
	}
}

// has 是哈希方法，不是全局函数。
func TestHashHasIsMethod(t *testing.T) {
	got := evalErrSrc(t, `make dict d = {"a": 1}
str(d.has("a")) + str(d.has("b"))`)
	if isError(got) {
		t.Fatalf("哈希 has 方法不可用: %s", got.Inspect())
	}
	if got.Inspect() != "truefalse" {
		t.Errorf("got %s, want truefalse", got.Inspect())
	}
}

// 模拟支付系统：字典 + 哈希方法 + 字符串方法 + 保留字规避的完整回归。
func TestPaymentSystemFlow(t *testing.T) {
	src := `
make dict accounts = {}
make dict orders = {}
make orderSeq = 1000

fn createAccount(name, pwd, init) {
    if accounts.has(name) { return "账户已存在" }
    accounts[name] = {"balance": init, "pwd": pwd}
    return "开户成功"
}

fn pay(src, to, amount, pwd) {
    if amount <= 0 { return "金额必须为正" }
    if !accounts.has(src) { return "账户或密码错误" }
    if accounts[src]["pwd"] != pwd { return "账户或密码错误" }
    if !accounts.has(to) { return "收款方不存在" }
    if accounts[src]["balance"] < amount { return "余额不足" }
    accounts[src]["balance"] = accounts[src]["balance"] - amount
    accounts[to]["balance"] = accounts[to]["balance"] + amount
    make oid = "ORD" + str(orderSeq)
    orderSeq = orderSeq + 1
    orders[oid] = {"from": src, "to": to, "amount": amount, "status": "成功"}
    return "支付成功"
}

createAccount("alice", "123456", 1000)
createAccount("bob", "abcdef", 500)
make r1 = pay("alice", "bob", 200, "123456")
make r2 = pay("alice", "bob", 99999, "123456")
make r3 = pay("alice", "bob", 10, "wrong")
make r4 = pay("alice", "carol", 10, "123456")
make r5 = pay("alice", "bob", -5, "123456")
r1 + "|" + r2 + "|" + r3 + "|" + r4 + "|" + r5
+ "|" + str(accounts["alice"]["balance"])
+ "|" + str(accounts["bob"]["balance"])
+ "|" + str(orders.length())
`
	got := evalErrSrc(t, src)
	if isError(got) {
		t.Fatalf("支付流程失败: %s", got.Inspect())
	}
	want := "支付成功|余额不足|账户或密码错误|收款方不存在|金额必须为正|800|700|1"
	if got.Inspect() != want {
		t.Errorf("got %s, want %s", got.Inspect(), want)
	}
}
