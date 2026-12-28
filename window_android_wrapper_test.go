package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"chronospp/interpreter"
)

// windowAndroidWrapperForTest 构建 Android 宿主包装器与 fake am，并设置
// CHRONOS_WEBVIEW_HOST / CHRONOS_WEBVIEW_ANDROID_AM / CHRONOS_WEBVIEW_ANDROID_DIR。
// 本机无 Android 设备，fake am 只验证包装器的协议转发；不冒充设备端验证。
func windowAndroidWrapperForTest(t *testing.T) {
	t.Helper()
	goTool := findGoTool()
	if goTool == "" {
		t.Skip("找不到 go 工具链，跳过 Android 宿主包装器测试")
	}
	dir := t.TempDir()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	wrapper := filepath.Join(dir, "chronos-webview-android"+suffix)
	build := exec.Command(goTool, "build", "-o", wrapper, "./nativeui/android/host")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build Android wrapper: %v\n%s", err, out)
	}
	fakeAm := filepath.Join(dir, "fake-am"+suffix)
	build = exec.Command(goTool, "build", "-o", fakeAm, "./nativeui/android/host/testdata/fakeam")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fake am: %v\n%s", err, out)
	}
	t.Setenv("CHRONOS_WEBVIEW_HOST", wrapper)
	t.Setenv("CHRONOS_WEBVIEW_ANDROID_AM", fakeAm)
	t.Setenv("CHRONOS_WEBVIEW_ANDROID_DIR", filepath.Join(t.TempDir(), "shared"))
	t.Setenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS", "1500")
	t.Setenv("CHRONOS_WEBVIEW_DATA", "")
	t.Setenv("CHRONOS_WEBVIEW_MESSAGES_OUT", "")
	t.Setenv("CHRONOS_WEBVIEW_EVENTS_OUT", "")
	t.Setenv("CHRONOS_WEBVIEW_MESSAGES_STDOUT", "")
	t.Setenv("CHRONOS_WEBVIEW_EVENTS_STDOUT", "")
	t.Setenv("CHRONOS_WEBVIEW_CONTROL_OUT", "")
	t.Setenv("CHRONOS_WEBVIEW_EVAL_OUT", "")
	t.Setenv("CHRONOS_WEBVIEW_LOG", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_TEST", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_CANCEL", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_TEST", "")
	t.Setenv("CHRONOS_WEBVIEW_PICKER_FILE_CANCEL", "")
	t.Setenv("FAKE_AM_FAIL", "")
}

const windowAndroidWrapperWant = "android event: load\n" +
	"android message: hello\n" +
	"android message: ack\n" +
	"android ack: ping\n" +
	"android event: close\n" +
	"after android wrapper\n" +
	"android eval: \"eval-0\"\n"

// TestInterpreterWindowAndroidWrapperExample 验证解释器通过 Android 包装器
// 完成消息/事件/emit/close/evalOut 协议往返。
func TestInterpreterWindowAndroidWrapperExample(t *testing.T) {
	windowAndroidWrapperForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_EVAL_OUT", filepath.Join(t.TempDir(), "eval.txt"))
	var out bytes.Buffer
	oldOut := interpreter.SetOutput(&out)
	interpreter.ResetUI()
	err := runFile(filepath.Join("examples", "cbe", "window_android_wrapper.chpp"), &out)
	interpreter.SetOutput(oldOut)
	if err != nil {
		t.Fatalf("interpreter run failed: %v\nout=%s", err, out.String())
	}
	if out.String() != windowAndroidWrapperWant {
		t.Fatalf("unexpected interpreter output:\n--- got ---\n%s\n--- want ---\n%s", out.String(), windowAndroidWrapperWant)
	}
}

// TestCBackendWindowAndroidWrapperExample 验证 CBE 通过 Android 包装器与 fake am
// 的文件协议交互，并与解释器输出一致。
func TestCBackendWindowAndroidWrapperExample(t *testing.T) {
	windowAndroidWrapperForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_EVAL_OUT", filepath.Join(t.TempDir(), "eval.txt"))
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_android_wrapper.chpp"))
}

// TestAOTParityWindowAndroidWrapperCBEExample 验证 Go AOT 通过同一 Android 包装器
// 协议运行，并与解释器输出一致。
func TestAOTParityWindowAndroidWrapperCBEExample(t *testing.T) {
	windowAndroidWrapperForTest(t)
	t.Setenv("CHRONOS_WEBVIEW_EVAL_OUT", filepath.Join(t.TempDir(), "eval.txt"))
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_android_wrapper.chpp"))
}

// TestCBackendWindowAndroidWrapperPickFolderExample 验证 Android 包装器的
// pickFolder 模式：请求 JSON、pickOut 与 stdout 路径回传。
func TestCBackendWindowAndroidWrapperPickFolderExample(t *testing.T) {
	windowAndroidWrapperForTest(t)
	pickDir := filepath.Join(t.TempDir(), "android picked 目录")
	if err := os.MkdirAll(pickDir, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHRONOS_WEBVIEW_PICKER_TEST", pickDir)
	t.Setenv("CHRONOS_WEBVIEW_PICKER_CANCEL", "")
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_pick_folder.chpp"))
}

// TestAOTParityWindowAndroidWrapperPickFolderCBEExample 验证 AOT 的 pickFolder
// 同样经 Android 包装器返回路径，并与解释器一致。
func TestAOTParityWindowAndroidWrapperPickFolderCBEExample(t *testing.T) {
	windowAndroidWrapperForTest(t)
	pickDir := filepath.Join(t.TempDir(), "android picked 目录")
	if err := os.MkdirAll(pickDir, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHRONOS_WEBVIEW_PICKER_TEST", pickDir)
	t.Setenv("CHRONOS_WEBVIEW_PICKER_CANCEL", "")
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_pick_folder.chpp"))
}

// TestCBackendWindowAndroidWrapperErrorsExample 验证 fake host 非零退出时，
// 包装器把 stderr/result 错误传回解释器与 CBE，错误文案一致。
func TestCBackendWindowAndroidWrapperErrorsExample(t *testing.T) {
	windowAndroidWrapperForTest(t)
	t.Setenv("FAKE_AM_FAIL", "1")
	cbeCompareScript(t, filepath.Join("examples", "cbe", "window_errors.chpp"))
}

// TestAOTParityWindowAndroidWrapperErrorsCBEExample 验证 AOT 经包装器的
// 宿主失败错误与解释器一致。
func TestAOTParityWindowAndroidWrapperErrorsCBEExample(t *testing.T) {
	windowAndroidWrapperForTest(t)
	t.Setenv("FAKE_AM_FAIL", "1")
	aotCompareScript(t, filepath.Join("examples", "cbe", "window_errors.chpp"))
}
