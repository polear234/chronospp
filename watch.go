//go:build !js

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"chronospp/interpreter"
)

// cmdWatch 监听文件变化并重新运行
func cmdWatch(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "用法: chpp watch <file.chpp>")
		return 2
	}

	path := args[0]
	if _, err := os.Stat(path); err != nil {
		fmt.Fprintf(stderr, "文件不存在: %s\n", path)
		return 1
	}

	// 监听 Ctrl+C
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	fmt.Fprintf(stdout, "👀 监听 %s...（Ctrl+C 退出）\n\n", filepath.Base(path))

	// 立即跑一次
	lastOutput := runOnceWatch(path, stdout, stderr)
	lastMod := modTime(path)
	lastSuccess := lastOutput.success

	// 轮询检测变化
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-sigCh:
			fmt.Fprintln(stdout, "\n已停止监听")
			return 0
		case <-ticker.C:
			mt := modTime(path)
			if mt.Equal(lastMod) {
				continue
			}
			lastMod = mt

			// 短暂等待，确保写入完成
			time.Sleep(80 * time.Millisecond)
			lastMod = modTime(path)

			fmt.Fprintf(stdout, "\n[%s] 文件变了，重新运行...\n", time.Now().Format("15:04:05"))

			result := runOnceWatch(path, stdout, stderr)
			if result.success != lastSuccess {
				if result.success {
					fmt.Fprintf(stdout, "✓ 现在能跑了（上次是错的）\n")
				} else {
					fmt.Fprintf(stdout, "✗ 现在跑不了了（上次是对的）\n")
				}
			}
			lastSuccess = result.success
		}
	}
}

// runResult 单次运行结果
type runResult struct {
	success bool
	output  string
}

// runOnceWatch 运行一次并显示结果
func runOnceWatch(path string, stdout, stderr io.Writer) runResult {
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(stderr, "读取失败: %v\n", err)
		return runResult{success: false}
	}

	// 捕获输出
	var buf bytes.Buffer
	start := time.Now()

	// 用 SetOutput 把 print 重定向到缓冲
	// 注意：这里需要依赖 interpreter 包，但 watch 在 main 包
	oldOut := interpreter.SetOutput(&buf)
	defer interpreter.SetOutput(oldOut)

	errMsg := evalScriptQuiet(string(src), filepath.Dir(path), &buf, &buf)
	elapsed := time.Since(start)

	out := buf.String()
	if out != "" {
		fmt.Fprint(stdout, out)
		if !strings.HasSuffix(out, "\n") {
			fmt.Fprintln(stdout)
		}
	}

	if errMsg != "" {
		fmt.Fprintf(stderr, "✗ %s\n", prettifyError(errMsg))
		fmt.Fprintf(stderr, "   （耗时 %s）\n", elapsed.Round(time.Millisecond))
		return runResult{success: false, output: out}
	}

	fmt.Fprintf(stdout, "✓ 运行成功（%s）\n", elapsed.Round(time.Millisecond))
	return runResult{success: true, output: out}
}

// modTime 文件最后修改时间
func modTime(path string) time.Time {
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// prettifyError 美化错误信息
func prettifyError(msg string) string {
	// 提取行号
	if strings.Contains(msg, "line ") {
		return msg
	}
	return msg
}
