package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestWasmBuildAndSmoke 验证 WASM 目标能编译，并在有 node 时跑一遍前端标准库冒烟测试。
//
// 为什么需要它：WASM 构建有一套自己的模块表（interpreter/builtin_os_js.go），
// 新模块只加到原生表里的话，go test ./... 永远发现不了 —— 2026-12-19
// 就出现过浏览器里 import "json" 直接 cannot resolve import path 的情况。
func TestWasmBuildAndSmoke(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		// 测试进程自己的 GOROOT 里找
		if gr := runtime.GOROOT(); gr != "" {
			cand := filepath.Join(gr, "bin", "go")
			if runtime.GOOS == "windows" {
				cand += ".exe"
			}
			if _, serr := os.Stat(cand); serr == nil {
				goBin = cand
			}
		}
	}
	if goBin == "" {
		t.Skip("找不到 go 可执行文件，跳过 wasm 构建测试")
	}

	wasmOut := filepath.Join(t.TempDir(), "chronos.wasm")
	cmd := exec.Command(goBin, "build", "-o", wasmOut, ".")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("WASM 构建失败: %v\n%s", err, out)
	}
	if st, err := os.Stat(wasmOut); err != nil || st.Size() == 0 {
		t.Fatalf("WASM 产物不存在或为空: %v", err)
	}

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("WASM 构建通过；没有 node，跳过冒烟运行")
	}
	smoke := exec.Command(nodeBin, filepath.Join(root, "scripts", "wasm-smoke.js"), wasmOut, filepath.Join(root, "scripts", "wasm-smoke.chpp"))
	smoke.Dir = root
	out, err := smoke.CombinedOutput()
	if err != nil {
		t.Fatalf("WASM 冒烟测试失败: %v\n%s", err, out)
	}
	t.Logf("WASM 冒烟测试通过:\n%s", out)
}
