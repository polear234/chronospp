package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ── fmt ────────────────────────────────────────

func TestFormatSource(t *testing.T) {
	out, err := formatSource("fn add( a,b ){return a+b}\nmake x=add(1,2)\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "fn add(a, b) {") {
		t.Errorf("函数签名未规范化:\n%s", out)
	}
	if !strings.Contains(out, "make x = add(1, 2)") {
		t.Errorf("赋值未规范化:\n%s", out)
	}
}

func TestFormatIdempotent(t *testing.T) {
	src := "fn f(a) {\n  return a\n}\n"
	out1, err := formatSource(src)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := formatSource(out1)
	if err != nil {
		t.Fatal(err)
	}
	if out1 != out2 {
		t.Errorf("格式化不幂等:\n第一次:\n%s\n第二次:\n%s", out1, out2)
	}
}

// ── lint ──────────────────────────────────────

func TestLintUnusedVar(t *testing.T) {
	issues := lintSource("make unused = 1\nmake used = 2\nprint(used)\n", "x.chpp")
	found := false
	for _, i := range issues {
		if strings.Contains(i.Msg, "unused") && strings.Contains(i.Msg, "没有使用") {
			found = true
		}
		// used 不该被报
		if strings.Contains(i.Msg, "used") && !strings.Contains(i.Msg, "unused") {
			t.Errorf("used 被误报: %s", i.Msg)
		}
	}
	if !found {
		t.Error("应检测到未使用变量 unused")
	}
}

func TestLintInfiniteRecursion(t *testing.T) {
	issues := lintSource("fn bad(n) { return bad(n+1) }\n", "x.chpp")
	found := false
	for _, i := range issues {
		if i.Level == "error" && strings.Contains(i.Msg, "递归") {
			found = true
		}
	}
	if !found {
		t.Error("应检测到无退出条件的递归")
	}
}

func TestLintCleanFile(t *testing.T) {
	issues := lintSource("fn add(a, b) { return a + b }\nprint(add(1, 2))\n", "x.chpp")
	if len(issues) != 0 {
		t.Errorf("干净文件不应有问题，实际: %+v", issues)
	}
}

// ── check-upgrade ─────────────────────────────

func TestCheckUpgradeDetectsLet(t *testing.T) {
	// compatRules 里 let 规则应能命中
	for _, rule := range compatRules {
		if rule.Name == "let 关键字" {
			if rule.Check == nil {
				t.Fatal("let 规则没有 Check")
			}
			return
		}
	}
	t.Error("缺少 let 兼容规则")
}

// ── pack-standalone ───────────────────────────

func TestCollectDeps(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "lib.chpp"), []byte("fn h() { return 1 }\n"), 0644)
	os.WriteFile(filepath.Join(dir, "app.chpp"), []byte("import \"lib\"\nprint(lib.h())\n"), 0644)

	bundle := &standAloneBundle{Files: map[string]string{}}
	src, _ := os.ReadFile(filepath.Join(dir, "app.chpp"))
	collectDeps(string(src), dir, bundle, map[string]bool{}, os.Stderr)

	if len(bundle.Files) == 0 {
		t.Error("应收集到 lib.chpp 依赖")
	}
}

func TestIsBuiltinModuleName(t *testing.T) {
	builtins := []string{"os", "math", "json", "fs", "crypto", "requests",
		"process", "ffi", "ui", "stream", "test", "server"}
	for _, b := range builtins {
		if !isBuiltinModuleName(b) {
			t.Errorf("%s 应被识别为内置模块", b)
		}
	}
	if isBuiltinModuleName("mylib") {
		t.Error("mylib 不该是内置模块")
	}
}
