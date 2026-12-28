package main

import (
	"bufio"
	"bytes"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"chronospp/cbackend"
	"chronospp/interpreter"
)

func windowLiveTestEnv(t *testing.T) {
	t.Helper()
	windowHostForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", windowTestDataDir(t))
}

func windowRunLiveTimingExpect(t *testing.T, cmd *exec.Cmd, firstLine, restWant string) {
	t.Helper()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stdout)
	line, err := reader.ReadString('\n')
	firstAt := time.Now()
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("read first line: %v stderr=%s", err, stderr.String())
	}
	if line != firstLine {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("unexpected first line %q", line)
	}
	rest, err := io.ReadAll(reader)
	waitErr := cmd.Wait()
	exitAt := time.Now()
	if waitErr != nil {
		t.Fatalf("run failed: %v stderr=%s", waitErr, stderr.String())
	}
	if exitAt.Sub(firstAt) < 500*time.Millisecond {
		t.Fatalf("message callback fired only at exit: first=%v exit=%v", firstAt, exitAt)
	}
	if string(rest) != restWant {
		t.Fatalf("unexpected remaining output %q", string(rest))
	}
}

func windowRunLiveTiming(t *testing.T, cmd *exec.Cmd) {
	windowRunLiveTimingExpect(t, cmd, "live: live\n", "after live\n")
}

// TestCBackendWindowLiveTiming 证明 CBE 消息回调在窗口仍打开时执行，而不是等宿主退出。
func TestCBackendWindowLiveTiming(t *testing.T) {
	windowLiveTestEnv(t)
	t.Setenv("CHPP_TOOLCHAINS_DIR", t.TempDir())
	if _, err := cbackend.FindCompiler(""); err != nil {
		t.Skipf("找不到 C 编译器: %v", err)
	}
	outPath := filepath.Join(t.TempDir(), "window_live_cbe.exe")
	var stdout, stderr bytes.Buffer
	if code := cmdCBE([]string{filepath.Join("examples", "cbe", "window_live.chpp"), "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdCBE failed code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	windowRunLiveTiming(t, exec.Command(outPath))
}

// TestAOTParityWindowLiveTiming 证明 AOT 消息回调在窗口仍打开时执行。
func TestAOTParityWindowLiveTiming(t *testing.T) {
	windowLiveTestEnv(t)
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链")
	}
	outPath := filepath.Join(t.TempDir(), "window_live_aot.exe")
	var stdout, stderr bytes.Buffer
	if code := cmdAOT([]string{filepath.Join("examples", "cbe", "window_live.chpp"), "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdAOT failed code=%d stderr=%s", code, stderr.String())
	}
	windowRunLiveTiming(t, exec.Command(outPath))
}

// TestCBackendWindowEventLiveTiming 证明 CBE 事件回调在窗口仍打开时执行。
func TestCBackendWindowEventLiveTiming(t *testing.T) {
	windowLiveTestEnv(t)
	t.Setenv("CHPP_TOOLCHAINS_DIR", t.TempDir())
	if _, err := cbackend.FindCompiler(""); err != nil {
		t.Skipf("找不到 C 编译器: %v", err)
	}
	outPath := filepath.Join(t.TempDir(), "window_event_live_cbe.exe")
	var stdout, stderr bytes.Buffer
	if code := cmdCBE([]string{filepath.Join("examples", "cbe", "window_event_live.chpp"), "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdCBE failed code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	windowRunLiveTimingExpect(t, exec.Command(outPath), "live-event: load\n", "after event live\n")
}

// TestAOTParityWindowEventLiveTiming 证明 AOT 事件回调在窗口仍打开时执行。
func TestAOTParityWindowEventLiveTiming(t *testing.T) {
	windowLiveTestEnv(t)
	if findGoTool() == "" {
		t.Skip("找不到 go 工具链")
	}
	outPath := filepath.Join(t.TempDir(), "window_event_live_aot.exe")
	var stdout, stderr bytes.Buffer
	if code := cmdAOT([]string{filepath.Join("examples", "cbe", "window_event_live.chpp"), "-o", outPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdAOT failed code=%d stderr=%s", code, stderr.String())
	}
	windowRunLiveTimingExpect(t, exec.Command(outPath), "live-event: load\n", "after event live\n")
}

type windowLiveWriter struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	once   sync.Once
	first  chan time.Time
	needle string
}

func (w *windowLiveWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	if w.needle == "" {
		w.needle = "live: live\n"
	}
	if strings.Contains(w.buf.String(), w.needle) {
		w.once.Do(func() { w.first <- time.Now() })
	}
	return n, err
}

// TestInterpreterWindowEventLiveTiming 证明解释器事件回调在窗口仍打开时执行。
func TestInterpreterWindowEventLiveTiming(t *testing.T) {
	windowLiveTestEnv(t)
	w := &windowLiveWriter{first: make(chan time.Time, 1), needle: "live-event: load\n"}
	oldOut := interpreter.SetOutput(w)
	defer interpreter.SetOutput(oldOut)
	interpreter.ResetUI()
	done := make(chan error, 1)
	go func() {
		done <- runFile(filepath.Join("examples", "cbe", "window_event_live.chpp"), w)
	}()
	var firstAt time.Time
	select {
	case firstAt = <-w.first:
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for live event")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	exitAt := time.Now()
	if exitAt.Sub(firstAt) < 500*time.Millisecond {
		t.Fatalf("event callback fired only at exit: first=%v exit=%v", firstAt, exitAt)
	}
	w.mu.Lock()
	got := w.buf.String()
	w.mu.Unlock()
	if got != "live-event: load\nafter event live\n" {
		t.Fatalf("unexpected output %q", got)
	}
}

// TestInterpreterWindowLiveTiming 证明解释器消息回调在窗口仍打开时执行。
func TestInterpreterWindowLiveTiming(t *testing.T) {
	windowLiveTestEnv(t)
	w := &windowLiveWriter{first: make(chan time.Time, 1)}
	oldOut := interpreter.SetOutput(w)
	defer interpreter.SetOutput(oldOut)
	interpreter.ResetUI()
	done := make(chan error, 1)
	go func() {
		done <- runFile(filepath.Join("examples", "cbe", "window_live.chpp"), w)
	}()
	var firstAt time.Time
	select {
	case firstAt = <-w.first:
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for live message")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	exitAt := time.Now()
	if exitAt.Sub(firstAt) < 500*time.Millisecond {
		t.Fatalf("message callback fired only at exit: first=%v exit=%v", firstAt, exitAt)
	}
	w.mu.Lock()
	got := w.buf.String()
	w.mu.Unlock()
	if got != "live: live\nafter live\n" {
		t.Fatalf("unexpected output %q", got)
	}
}
