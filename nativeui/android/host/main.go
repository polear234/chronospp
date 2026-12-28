// chronos-webview-android 把桌面版 chronos-webview 的命令行/环境变量协议
// 桥接到 Android WebView 宿主 APK（Activity + 文件协议）。
//
// 解释器、Go AOT、CBE 的 window 模块无需区分平台：把 CHRONOS_WEBVIEW_HOST
// 指向本程序即可。本程序负责：
//   - 在共享目录中创建会话文件并写 request.json；
//   - 通过 `am start -n com.chronos.webview/.ChronosWebViewActivity --es request <path>`
//     启动 Android 宿主 Activity；
//   - 轮询宿主的 messagesOut/eventsOut/stderrOut/resultOut，把消息与事件实时
//     写到自己的 stdout（与桌面宿主相同：事件带 `@chronos-event ` 前缀）；
//   - 把运行时写在临时控制文件里的 @chronos-host / chronos:event 行转发到
//     宿主可读的控制文件；
//   - 把宿主写的 evalOut 复制到运行时的 CHRONOS_WEBVIEW_EVAL_OUT，把选择器
//     结果写到 stdout。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAndroidSharedDir = "/sdcard/Android/data/com.chronos.webview/files/chronos-webview"
	defaultActivity         = "com.chronos.webview/.ChronosWebViewActivity"
	hostEventPrefix         = "@chronos-event "
	pollInterval            = 15 * time.Millisecond
)

// hostRequest 是 Android HostConfig 接受的 request JSON。
// 字段名使用 camelCase，HostConfig.normalizeKey 会统一归一化。
type hostRequest struct {
	Title            string   `json:"title,omitempty"`
	Width            int      `json:"width,omitempty"`
	Height           int      `json:"height,omitempty"`
	URL              string   `json:"url,omitempty"`
	HTMLFile         string   `json:"htmlFile,omitempty"`
	EvalJS           []string `json:"evalJs,omitempty"`
	EvalOut          string   `json:"evalOut,omitempty"`
	MessagesOut      string   `json:"messagesOut,omitempty"`
	EventsOut        string   `json:"eventsOut,omitempty"`
	ControlOut       string   `json:"controlOut,omitempty"`
	Log              string   `json:"log,omitempty"`
	StdoutOut        string   `json:"stdoutOut,omitempty"`
	StderrOut        string   `json:"stderrOut,omitempty"`
	ResultOut        string   `json:"resultOut,omitempty"`
	MessagesStdout   bool     `json:"messagesStdout,omitempty"`
	EventsStdout     bool     `json:"eventsStdout,omitempty"`
	AutoCloseMs      int      `json:"autoCloseMs,omitempty"`
	PickFolder       bool     `json:"pickFolder,omitempty"`
	PickFile         bool     `json:"pickFile,omitempty"`
	PickOut          string   `json:"pickOut,omitempty"`
	PickerTest       string   `json:"pickerTest,omitempty"`
	PickerCancel     string   `json:"pickerCancel,omitempty"`
	PickerFileTest   string   `json:"pickerFileTest,omitempty"`
	PickerFileCancel string   `json:"pickerFileCancel,omitempty"`
}

type hostResult struct {
	ExitCode int    `json:"exitCode"`
	Error    string `json:"error"`
}

type options struct {
	title        string
	width        int
	height       int
	url          string
	htmlFile     string
	evalJS       []string
	pickFolder   bool
	pickFile     bool
	autoCloseMs  int
	autoCloseSet bool
}

func parseOptions(args []string) (*options, error) {
	opts := &options{title: "Chronospp", width: 1024, height: 700}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name := arg
		value := ""
		hasValue := false
		if strings.HasPrefix(arg, "--") {
			if eq := strings.IndexByte(arg, '='); eq >= 0 {
				name = arg[:eq]
				value = arg[eq+1:]
				hasValue = true
			}
		}
		next := func() (string, error) {
			if hasValue {
				return value, nil
			}
			i++
			if i >= len(args) {
				return "", fmt.Errorf("missing value for %s", name)
			}
			return args[i], nil
		}
		switch name {
		case "--title":
			v, err := next()
			if err != nil {
				return nil, err
			}
			opts.title = v
		case "--width":
			v, err := next()
			if err != nil {
				return nil, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("invalid --width: %s", v)
			}
			opts.width = n
		case "--height":
			v, err := next()
			if err != nil {
				return nil, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("invalid --height: %s", v)
			}
			opts.height = n
		case "--url":
			v, err := next()
			if err != nil {
				return nil, err
			}
			opts.url = v
		case "--html-file":
			v, err := next()
			if err != nil {
				return nil, err
			}
			opts.htmlFile = v
		case "--eval-js":
			v, err := next()
			if err != nil {
				return nil, err
			}
			opts.evalJS = append(opts.evalJS, v)
		case "--pick-folder":
			opts.pickFolder = true
		case "--pick-file":
			opts.pickFile = true
		case "--auto-close-ms":
			v, err := next()
			if err != nil {
				return nil, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("invalid --auto-close-ms: %s", v)
			}
			opts.autoCloseMs = n
			opts.autoCloseSet = true
		default:
			return nil, fmt.Errorf("unknown argument: %s", arg)
		}
	}
	if !opts.autoCloseSet {
		if raw := strings.TrimSpace(os.Getenv("CHRONOS_WEBVIEW_AUTO_CLOSE_MS")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil {
				opts.autoCloseMs = n
			}
		}
	}
	return opts, nil
}

func envFlag(name string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(name)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func defaultSharedDir() string {
	if runtime.GOOS == "android" {
		return defaultAndroidSharedDir
	}
	return filepath.Join(os.TempDir(), "chronos-webview-android")
}

func prepareHTMLFile(path, baseDir, sessionDir string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("cannot read HTML file: %s", path)
	}
	if withinDir(baseDir, abs) {
		return abs, nil
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", fmt.Errorf("cannot read HTML file: %s", path)
	}
	htmlDir := filepath.Join(sessionDir, "html")
	if err := os.MkdirAll(htmlDir, 0777); err != nil {
		return "", fmt.Errorf("cannot prepare HTML file: %v", err)
	}
	_ = os.Chmod(htmlDir, 0777)
	dest := filepath.Join(htmlDir, filepath.Base(abs))
	if err := os.WriteFile(dest, data, 0666); err != nil {
		return "", fmt.Errorf("cannot prepare HTML file: %v", err)
	}
	_ = os.Chmod(dest, 0666)
	return dest, nil
}

func withinDir(dir, file string) bool {
	rel, err := filepath.Rel(dir, file)
	if err != nil || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func createSharedFile(path string) error {
	if err := os.WriteFile(path, nil, 0666); err != nil {
		return err
	}
	_ = os.Chmod(path, 0666)
	return nil
}

func resetRuntimeFile(path string) error {
	if path == "" {
		return nil
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0777); err != nil {
			return err
		}
	}
	return os.WriteFile(path, nil, 0666)
}

func appendRuntimeLine(path, line string) error {
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(line + "\n")
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

type tailState struct {
	path    string
	offset  int64
	pending []byte
}

func (s *tailState) poll(flush bool, onLine func(string)) error {
	if s.path == "" {
		return nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if int64(len(data)) < s.offset {
		s.offset = 0
		s.pending = nil
	}
	if int64(len(data)) > s.offset {
		s.pending = append(s.pending, data[s.offset:]...)
		s.offset = int64(len(data))
	}
	for {
		idx := bytes.IndexByte(s.pending, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimSuffix(string(s.pending[:idx]), "\r")
		s.pending = s.pending[idx+1:]
		if line != "" {
			onLine(line)
		}
	}
	if flush && len(s.pending) > 0 {
		line := strings.TrimSuffix(string(s.pending), "\r")
		s.pending = nil
		if line != "" {
			onLine(line)
		}
	}
	return nil
}

func mirrorControlFile(srcPath, dstPath string, offset *int64) error {
	if srcPath == "" {
		return nil
	}
	data, err := os.ReadFile(srcPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if int64(len(data)) < *offset {
		*offset = 0
	}
	if int64(len(data)) <= *offset {
		return nil
	}
	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data[*offset:])
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	*offset = int64(len(data))
	return nil
}

func readResult(path string) (*hostResult, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return nil, false
	}
	var result hostResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, false
	}
	return &result, true
}

func run(args []string) (int, error) {
	opts, err := parseOptions(args)
	if err != nil {
		return 0, err
	}
	baseDir := strings.TrimSpace(os.Getenv("CHRONOS_WEBVIEW_ANDROID_DIR"))
	if baseDir == "" {
		baseDir = defaultSharedDir()
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return 0, fmt.Errorf("cannot resolve Android shared directory %s: %v", baseDir, err)
	}
	baseDir = absBase
	if err := os.MkdirAll(baseDir, 0777); err != nil {
		return 0, fmt.Errorf("cannot create Android shared directory %s: %v", baseDir, err)
	}
	_ = os.Chmod(baseDir, 0777)
	sessionDir, err := os.MkdirTemp(baseDir, "session-")
	if err != nil {
		return 0, fmt.Errorf("cannot create Android session directory: %v", err)
	}
	_ = os.Chmod(sessionDir, 0777)
	defer func() {
		if !envFlag("CHRONOS_WEBVIEW_ANDROID_KEEP") {
			_ = os.RemoveAll(sessionDir)
		}
	}()

	requestPath := filepath.Join(sessionDir, "request.json")
	paths := map[string]string{
		"control":  filepath.Join(sessionDir, "control.txt"),
		"messages": filepath.Join(sessionDir, "messages.txt"),
		"events":   filepath.Join(sessionDir, "events.txt"),
		"stdout":   filepath.Join(sessionDir, "stdout.txt"),
		"stderr":   filepath.Join(sessionDir, "stderr.txt"),
		"eval":     filepath.Join(sessionDir, "eval.txt"),
		"result":   filepath.Join(sessionDir, "result.json"),
		"pick":     filepath.Join(sessionDir, "pick.txt"),
		"log":      filepath.Join(sessionDir, "host.log"),
	}
	for _, path := range paths {
		if err := createSharedFile(path); err != nil {
			return 0, fmt.Errorf("cannot create Android host file %s: %v", path, err)
		}
	}

	htmlFile := opts.htmlFile
	if htmlFile != "" {
		prepared, err := prepareHTMLFile(htmlFile, baseDir, sessionDir)
		if err != nil {
			return 0, err
		}
		htmlFile = prepared
	}

	messagesRuntime := os.Getenv("CHRONOS_WEBVIEW_MESSAGES_OUT")
	eventsRuntime := os.Getenv("CHRONOS_WEBVIEW_EVENTS_OUT")
	evalRuntime := os.Getenv("CHRONOS_WEBVIEW_EVAL_OUT")
	logRuntime := os.Getenv("CHRONOS_WEBVIEW_LOG")
	controlRuntime := os.Getenv("CHRONOS_WEBVIEW_CONTROL_OUT")
	messagesStdout := envFlag("CHRONOS_WEBVIEW_MESSAGES_STDOUT")
	eventsStdout := envFlag("CHRONOS_WEBVIEW_EVENTS_STDOUT")
	if err := resetRuntimeFile(messagesRuntime); err != nil {
		return 0, fmt.Errorf("cannot open message file: %s", messagesRuntime)
	}
	if err := resetRuntimeFile(eventsRuntime); err != nil {
		return 0, fmt.Errorf("cannot open event file: %s", eventsRuntime)
	}

	req := hostRequest{
		Title:            opts.title,
		Width:            opts.width,
		Height:           opts.height,
		URL:              opts.url,
		HTMLFile:         htmlFile,
		EvalJS:           opts.evalJS,
		EvalOut:          paths["eval"],
		MessagesOut:      paths["messages"],
		EventsOut:        paths["events"],
		ControlOut:       paths["control"],
		Log:              paths["log"],
		StdoutOut:        paths["stdout"],
		StderrOut:        paths["stderr"],
		ResultOut:        paths["result"],
		AutoCloseMs:      opts.autoCloseMs,
		PickFolder:       opts.pickFolder,
		PickFile:         opts.pickFile,
		PickOut:          paths["pick"],
		PickerTest:       os.Getenv("CHRONOS_WEBVIEW_PICKER_TEST"),
		PickerCancel:     os.Getenv("CHRONOS_WEBVIEW_PICKER_CANCEL"),
		PickerFileTest:   os.Getenv("CHRONOS_WEBVIEW_PICKER_FILE_TEST"),
		PickerFileCancel: os.Getenv("CHRONOS_WEBVIEW_PICKER_FILE_CANCEL"),
	}
	var requestBytes bytes.Buffer
	encoder := json.NewEncoder(&requestBytes)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(req); err != nil {
		return 0, fmt.Errorf("cannot encode Android host request: %v", err)
	}
	if err := os.WriteFile(requestPath, requestBytes.Bytes(), 0666); err != nil {
		return 0, fmt.Errorf("cannot write Android host request: %v", err)
	}
	_ = os.Chmod(requestPath, 0666)

	am := strings.TrimSpace(os.Getenv("CHRONOS_WEBVIEW_ANDROID_AM"))
	if am == "" {
		am = "am"
	}
	activity := strings.TrimSpace(os.Getenv("CHRONOS_WEBVIEW_ANDROID_ACTIVITY"))
	if activity == "" {
		activity = defaultActivity
	}
	launch := exec.Command(am, "start", "-n", activity, "--es", "request", requestPath)
	launchOut, err := launch.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(launchOut))
		if message != "" {
			return 0, fmt.Errorf("failed to start Android host: %s", message)
		}
		return 0, fmt.Errorf("failed to start Android host: %v", err)
	}
	launchText := string(launchOut)
	if strings.Contains(launchText, "Error:") || strings.Contains(launchText, "Exception") {
		return 0, fmt.Errorf("failed to start Android host: %s", strings.TrimSpace(launchText))
	}

	eventTail := &tailState{path: paths["events"]}
	messageTail := &tailState{path: paths["messages"]}
	stderrTail := &tailState{path: paths["stderr"]}
	controlOffset := int64(0)
	wroteStderr := false
	handleEvent := func(line string) {
		if eventsStdout {
			_, _ = os.Stdout.WriteString(hostEventPrefix + line + "\n")
		}
		if eventsRuntime != "" {
			if err := appendRuntimeLine(eventsRuntime, line); err != nil {
				// 运行时的输出文件写入失败时，宿主的行为是设置非零退出码；
				// 这里记录到 stderr 让运行时能看到原因。
				fmt.Fprintf(os.Stderr, "chronos-webview: cannot write event file: %s\n", eventsRuntime)
			}
		}
	}
	handleMessage := func(line string) {
		if messagesStdout {
			_, _ = os.Stdout.WriteString(line + "\n")
		}
		if messagesRuntime != "" {
			if err := appendRuntimeLine(messagesRuntime, line); err != nil {
				fmt.Fprintf(os.Stderr, "chronos-webview: cannot write message file: %s\n", messagesRuntime)
			}
		}
	}
	handleStderr := func(line string) {
		wroteStderr = true
		_, _ = os.Stderr.WriteString(line + "\n")
	}

	pollOnce := func(flush bool) error {
		if err := mirrorControlFile(controlRuntime, paths["control"], &controlOffset); err != nil {
			return fmt.Errorf("cannot forward control file: %v", err)
		}
		if err := eventTail.poll(flush, handleEvent); err != nil {
			return fmt.Errorf("cannot read Android event file: %v", err)
		}
		if err := messageTail.poll(flush, handleMessage); err != nil {
			return fmt.Errorf("cannot read Android message file: %v", err)
		}
		if err := stderrTail.poll(flush, handleStderr); err != nil {
			return fmt.Errorf("cannot read Android stderr file: %v", err)
		}
		return nil
	}

	var result *hostResult
	for {
		if err := pollOnce(false); err != nil {
			return 0, err
		}
		if parsed, ok := readResult(paths["result"]); ok {
			result = parsed
			break
		}
		time.Sleep(pollInterval)
	}
	if err := pollOnce(true); err != nil {
		return 0, err
	}

	if evalRuntime != "" {
		data, err := os.ReadFile(paths["eval"])
		if err != nil && !os.IsNotExist(err) {
			return 0, fmt.Errorf("cannot read Android eval file: %v", err)
		}
		if dir := filepath.Dir(evalRuntime); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0777); err != nil {
				return 0, fmt.Errorf("cannot create eval output directory: %v", err)
			}
		}
		if err := os.WriteFile(evalRuntime, data, 0666); err != nil {
			return 0, fmt.Errorf("cannot write eval output file: %s", evalRuntime)
		}
	}
	if logRuntime != "" {
		if data, err := os.ReadFile(paths["log"]); err == nil && len(data) > 0 {
			if dir := filepath.Dir(logRuntime); dir != "" && dir != "." {
				_ = os.MkdirAll(dir, 0777)
			}
			f, openErr := os.OpenFile(logRuntime, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
			if openErr == nil {
				_, _ = f.Write(data)
				_ = f.Close()
			}
		}
	}

	if result.ExitCode != 0 {
		if result.Error != "" && !wroteStderr {
			_, _ = os.Stderr.WriteString(result.Error + "\n")
		}
		return result.ExitCode, nil
	}
	if result.Error != "" {
		_, _ = os.Stderr.WriteString(result.Error + "\n")
		return 1, nil
	}
	if opts.pickFolder || opts.pickFile {
		picked := ""
		if data, err := os.ReadFile(paths["pick"]); err == nil {
			picked = strings.TrimRight(string(data), "\r\n")
		}
		if picked == "" {
			if data, err := os.ReadFile(paths["stdout"]); err == nil {
				picked = strings.TrimRight(string(data), "\r\n")
			}
		}
		if picked != "" {
			_, _ = os.Stdout.WriteString(picked + "\n")
		}
	}
	return 0, nil
}

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "chronos-webview: %v\n", err)
		os.Exit(1)
	}
	os.Exit(code)
}
