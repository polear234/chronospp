package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestExamplesRun 实际把 examples/*.chpp 逐个跑一遍。
//
// 为什么需要这个：examples 是用户看的第一份代码，但它们长期没有任何
// 自动化验证。2026-12-19 就发现 examples/fibonacci.chpp 一跑就崩——
// 里面写的是 let memo = {}（空数组），却把它当字典用，报
// index out of bounds。单测全绿、文档全对，示例却是坏的。
//
// 这个测试要求仓库根目录已经有一个能跑的 chpp 可执行文件（go build
// -o chpp.exe . 的产物）。没有就跳过，不让 go test 因为缺构建产物而红。
func TestExamplesRun(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "chpp.exe")
	if _, err := os.Stat(bin); err != nil {
		bin = filepath.Join(root, "chpp")
	}
	if _, err := os.Stat(bin); err != nil {
		t.Skip("没有 chpp 可执行文件，先 go build -o chpp.exe .")
	}

	files, err := filepath.Glob(filepath.Join(root, "examples", "*.chpp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Skip("examples 目录没有 .chpp 文件")
	}

	for _, f := range files {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			cmd := exec.Command(bin, "run", f)
			cmd.Dir = filepath.Join(root, "examples")
			cmd.Env = append(os.Environ(), "CHPP_NO_CHMM_AUTOINSTALL=1")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("示例运行失败: %v\n输出:\n%s", err, out)
			}
		})
	}
}
