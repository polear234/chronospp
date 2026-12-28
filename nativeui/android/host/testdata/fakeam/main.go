// fake-am 是 Android 宿主包装器测试用的 `am start` 替身：
// 父进程打印 Starting 并退出，子进程按 Android Activity 的文件协议
// 写 eventsOut/messagesOut/evalOut/pickOut/resultOut，并轮询 controlOut。
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type fakeRequest struct {
	Title            string   `json:"title"`
	EvalJS           []string `json:"evalJs"`
	EvalOut          string   `json:"evalOut"`
	MessagesOut      string   `json:"messagesOut"`
	EventsOut        string   `json:"eventsOut"`
	ControlOut       string   `json:"controlOut"`
	StdoutOut        string   `json:"stdoutOut"`
	StderrOut        string   `json:"stderrOut"`
	ResultOut        string   `json:"resultOut"`
	PickOut          string   `json:"pickOut"`
	AutoCloseMs      int      `json:"autoCloseMs"`
	PickFolder       bool     `json:"pickFolder"`
	PickFile         bool     `json:"pickFile"`
	PickerTest       string   `json:"pickerTest"`
	PickerCancel     string   `json:"pickerCancel"`
	PickerFileTest   string   `json:"pickerFileTest"`
	PickerFileCancel string   `json:"pickerFileCancel"`
}

func requestPathFromArgs(args []string) string {
	for i := 0; i+2 < len(args); i++ {
		if args[i] == "--es" && args[i+1] == "request" {
			return args[i+2]
		}
	}
	return ""
}

func appendLine(path, line string) {
	if path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0777)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line + "\n")
	_ = f.Close()
}

func writeFile(path, content string) {
	if path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0777)
	_ = os.WriteFile(path, []byte(content), 0666)
	_ = os.Chmod(path, 0666)
}

func writeAtomic(path string, data []byte) {
	if path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0777)
	tmp := fmt.Sprintf("%s.tmp-%d", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0666); err != nil {
		return
	}
	_ = os.Chmod(tmp, 0666)
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(path)
		_ = os.Rename(tmp, path)
	}
}

func writeJSONLine(path string, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	appendLine(path, string(data))
}

func writeResult(req fakeRequest, code int, message string) {
	value := map[string]any{"exitCode": code}
	if message != "" {
		value["error"] = message
	}
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	writeAtomic(req.ResultOut, data)
}

func finish(req fakeRequest) {
	writeJSONLine(req.EventsOut, map[string]any{"type": "close"})
	writeResult(req, 0, "")
}

func handleControl(req fakeRequest, line string) bool {
	if strings.HasPrefix(line, "@chronos-host ") {
		fields := strings.Fields(strings.TrimPrefix(line, "@chronos-host "))
		if len(fields) == 0 {
			return false
		}
		switch fields[0] {
		case "close":
			return true
		case "setTitle":
			if len(fields) >= 2 {
				if decoded, err := base64.StdEncoding.DecodeString(fields[1]); err == nil {
					writeJSONLine(req.EventsOut, map[string]any{"type": "title", "title": string(decoded)})
				}
			}
		case "setSize":
			if len(fields) >= 3 {
				w, _ := strconv.Atoi(fields[1])
				h, _ := strconv.Atoi(fields[2])
				writeJSONLine(req.EventsOut, map[string]any{"type": "resize", "width": w, "height": h})
			}
		case "minimize", "maximize", "restore", "hide":
			writeJSONLine(req.EventsOut, map[string]any{"type": fields[0]})
		case "eval":
			// Android Activity 对运行期间 eval 只记录日志，不写入 evalOut；这里同样忽略。
		}
		return false
	}
	var event struct {
		Type string `json:"type"`
		Name string `json:"name"`
		Data any    `json:"data"`
	}
	if err := json.Unmarshal([]byte(line), &event); err != nil || event.Type != "chronos:event" {
		return false
	}
	ack := map[string]any{"type": "ack", "name": event.Name}
	if data, ok := event.Data.(map[string]any); ok {
		if value, ok := data["answer"]; ok {
			ack["value"] = value
		}
	}
	writeJSONLine(req.MessagesOut, ack)
	return false
}

func runHost(args []string) {
	requestPath := requestPathFromArgs(args)
	if requestPath == "" {
		return
	}
	data, err := os.ReadFile(requestPath)
	if err != nil {
		return
	}
	var req fakeRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return
	}
	if os.Getenv("FAKE_AM_FAIL") == "1" {
		appendLine(req.StderrOut, "chronos-webview: fake host failure")
		writeResult(req, 1, "chronos-webview: fake host failure")
		return
	}
	if req.PickFolder || req.PickFile {
		picked := ""
		if req.PickFolder {
			if req.PickerCancel != "1" {
				picked = req.PickerTest
			}
		} else {
			if req.PickerFileCancel != "1" {
				picked = req.PickerFileTest
			}
		}
		if picked != "" {
			writeFile(req.PickOut, picked)
			appendLine(req.StdoutOut, picked)
		}
		writeResult(req, 0, "")
		return
	}

	time.Sleep(20 * time.Millisecond)
	writeJSONLine(req.EventsOut, map[string]any{"type": "load"})
	if len(req.EvalJS) > 0 {
		lines := make([]string, 0, len(req.EvalJS))
		for i := range req.EvalJS {
			encoded, _ := json.Marshal(fmt.Sprintf("eval-%d", i))
			lines = append(lines, string(encoded))
		}
		writeFile(req.EvalOut, strings.Join(lines, "\n"))
	}
	writeJSONLine(req.MessagesOut, map[string]any{"type": "hello", "n": 7})

	var deadline time.Time
	if req.AutoCloseMs > 0 {
		deadline = time.Now().Add(time.Duration(req.AutoCloseMs) * time.Millisecond)
	}
	controlOffset := int64(0)
	var pending []byte
	for {
		if req.ControlOut != "" {
			control, err := os.ReadFile(req.ControlOut)
			if err == nil {
				if int64(len(control)) < controlOffset {
					controlOffset = 0
					pending = nil
				}
				if int64(len(control)) > controlOffset {
					pending = append(pending, control[controlOffset:]...)
					controlOffset = int64(len(control))
				}
				for {
					idx := bytes.IndexByte(pending, '\n')
					if idx < 0 {
						break
					}
					line := strings.TrimSuffix(string(pending[:idx]), "\r")
					pending = pending[idx+1:]
					if line == "" {
						continue
					}
					if handleControl(req, line) {
						finish(req)
						return
					}
				}
			}
		}
		if !deadline.IsZero() && !time.Now().Before(deadline) {
			finish(req)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func main() {
	if os.Getenv("FAKE_AM_CHILD") == "1" {
		runHost(os.Args[1:])
		return
	}
	if requestPathFromArgs(os.Args[1:]) == "" {
		fmt.Fprintln(os.Stderr, "fake-am: missing --es request <path>")
		os.Exit(2)
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "fake-am: %v\n", err)
		os.Exit(1)
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Env = append(os.Environ(), "FAKE_AM_CHILD=1")
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "fake-am: %v\n", err)
		os.Exit(1)
	}
	_ = cmd.Process.Release()
	fmt.Println("Starting: Intent { cmp=com.chronos.webview/.ChronosWebViewActivity }")
}
