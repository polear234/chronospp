//go:build !js

package main

//                   _ooOoo_
//                  o8888888o
//                  88" . "88
//                  (| -_- |)
//                  O\  =  /O
//               ____/`---'\____
//             .'  \\|     |//  `.
//            /  \\|||  :  |||//  \
//           /  _||||| -:- |||||-  \
//           |   | \\\  -  /// |   |
//           | \_|  ''\---/''  |   |
//           \  .-\__  `-`  ___/-. /
//         ___`. .'  /--.--\  `. . __
//      ."" '<  `.___\_<|>_/___.'  >'"".
//     | | :  `- \`.;`\ _ /`;.`/ - ` : | |
//     \  \ `-.   \_ __\ /__ _/   .-` /  /
//======`-.____`-.___\_____/___.-`____.-'======
//                   `=---='
//^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
//            佛祖保佑       永无BUG

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"chronospp/interpreter"
	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

// ReplayFile 录制文件格式（.chpprec）
type ReplayFile struct {
	Version   int            `json:"version"`
	Script    string         `json:"script"`
	StartedAt string         `json:"startedAt"`
	Seed      int64          `json:"seed"`
	Events    []ReplayEvent  `json:"events"`
	Outcome   string         `json:"outcome,omitempty"`
	Error     string         `json:"error,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
}

// ReplayEvent 录制的一次不确定调用
type ReplayEvent struct {
	Kind  string  `json:"kind"`  // "random" / "now" / "input"
	Index int     `json:"index"` // 第几次调用
	Value float64 `json:"value"` // 结果值（random/now）
	Text  string  `json:"text,omitempty"` // 结果值（input）
}

// recorder 录制器：拦截不确定调用
type recorder struct {
	file    *ReplayFile
	events  []ReplayEvent
	idx     map[string]int // kind → 已记录次数
	enabled bool
}

func newRecorder(script string) *recorder {
	return &recorder{
		file: &ReplayFile{
			Version:   1,
			Script:    script,
			StartedAt: time.Now().Format(time.RFC3339),
			Seed:      time.Now().UnixNano(),
			Events:    []ReplayEvent{},
			Env:       map[string]string{},
		},
		idx:     make(map[string]int),
		enabled: true,
	}
}

// record 记录一次调用，返回录制值
func (r *recorder) record(kind string, value float64, text string) {
	if !r.enabled {
		return
	}
	i := r.idx[kind]
	r.idx[kind] = i + 1
	r.events = append(r.events, ReplayEvent{
		Kind: kind, Index: i, Value: value, Text: text,
	})
}

// replay 回放器：按录制值返回
type replay struct {
	events []ReplayEvent
	idx    map[string]int
}

func newReplay(events []ReplayEvent) *replay {
	return &replay{events: events, idx: make(map[string]int)}
}

// next 取出下一个录制值
func (rp *replay) next(kind string) (ReplayEvent, bool) {
	i := rp.idx[kind]
	rp.idx[kind] = i + 1
	for _, e := range rp.events {
		if e.Kind == kind && e.Index == i {
			return e, true
		}
	}
	return ReplayEvent{}, false
}

// ── 全局钩子：让 interpreter 的 random/now 可被录制 ──────────

var (
	activeRecorder *recorder
	activeReplay   *replay
)

// randomHook 拦截 random()
func randomHook(kind string, fallback func() float64) float64 {
	if activeReplay != nil {
		if e, ok := activeReplay.next(kind); ok {
			return e.Value
		}
		return fallback()
	}
	v := fallback()
	if activeRecorder != nil {
		activeRecorder.record(kind, v, "")
	}
	return v
}

// cmdRecord 录制一次运行
func cmdRecord(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "用法: chpp record <file.chpp> [-o out.chpprec]")
		return 2
	}

	scriptPath := args[0]
	outPath := ""

	// 解析 -o
	for i := 1; i < len(args); i++ {
		if (args[i] == "-o" || args[i] == "--out") && i+1 < len(args) {
			outPath = args[i+1]
			i++
		}
	}
	if outPath == "" {
		base := scriptPath
		if ext := filepath.Ext(base); ext != "" {
			base = base[:len(base)-len(ext)]
		}
		outPath = base + ".chpprec"
	}

	src, err := os.ReadFile(scriptPath)
	if err != nil {
		fmt.Fprintf(stderr, "读取失败: %v\n", err)
		return 1
	}

	rec := newRecorder(string(src))
	activeRecorder = rec
	defer func() { activeRecorder = nil }()

	// 把 random/now 替换为可录制版本
	restore := interpreter.EnableRecordHooks(randomHook)
	defer restore()

	fmt.Fprintf(stdout, "录制运行 %s ...\n", filepath.Base(scriptPath))

	// 执行脚本
	result := evalScriptQuiet(string(src), filepath.Dir(scriptPath), stdout, stderr)

	// 保存
	rec.file.Events = rec.events
	if result != "" {
		rec.file.Outcome = "error"
		rec.file.Error = result
	} else {
		rec.file.Outcome = "success"
	}

	if err := saveReplayFile(outPath, rec.file); err != nil {
		fmt.Fprintf(stderr, "保存录制失败: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "\n录制已保存: %s\n", outPath)
	fmt.Fprintf(stdout, "  事件数: %d（random/now/input）\n", len(rec.events))
	fmt.Fprintf(stdout, "  结果: %s\n", rec.file.Outcome)
	if result != "" {
		fmt.Fprintf(stdout, "\n脚本出错: %s\n", result)
	}
	fmt.Fprintf(stdout, "\n回放: chpp replay %s\n", outPath)
	return 0
}

// cmdReplay 回放一次录制
func cmdReplay(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "用法: chpp replay <file.chpprec> [-v]")
		return 2
	}

	recPath := args[0]

	data, err := os.ReadFile(recPath)
	if err != nil {
		fmt.Fprintf(stderr, "读取录制失败: %v\n", err)
		return 1
	}

	var rf ReplayFile
	if err := json.Unmarshal(data, &rf); err != nil {
		fmt.Fprintf(stderr, "录制文件格式错误: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "回放 %s\n", recPath)
	fmt.Fprintf(stdout, "  原始运行: %s\n", rf.StartedAt)
	fmt.Fprintf(stdout, "  原始结果: %s\n", rf.Outcome)
	fmt.Fprintf(stdout, "  事件数: %d\n\n", len(rf.Events))

	rp := newReplay(rf.Events)
	activeReplay = rp
	defer func() { activeReplay = nil }()

	restore := interpreter.EnableRecordHooks(randomHook)
	defer restore()

	// 回放执行（输出到 stdout）
	restoreOut := interpreter.SetOutput(stdout)
	defer interpreter.SetOutput(restoreOut)

	result := evalScriptQuiet(rf.Script, ".", stdout, stderr)

	// 比较结果
	if result == "" {
		if rf.Outcome == "error" {
			fmt.Fprintf(stdout, "\n⚠ 原始运行出错了，但回放成功——原 bug 未能复现\n")
			return 1
		}
		fmt.Fprintf(stdout, "\n✓ 回放成功（原始运行也是成功）\n")
		return 0
	}

	fmt.Fprintf(stdout, "\n回放结果: 出错\n  %s\n", result)
	if rf.Error != "" && rf.Error == result {
		fmt.Fprintf(stdout, "\n✓ 成功复现原始错误！（错误完全一致）\n")
		return 0
	}
	if rf.Error != "" {
		fmt.Fprintf(stdout, "\n⚠ 错误不一致\n  原始: %s\n  回放: %s\n", rf.Error, result)
		return 1
	}
	fmt.Fprintf(stdout, "\n✓ 复现了错误（原始运行是成功的）\n")
	return 0
}

// evalScriptQuiet 静默执行脚本，返回错误信息（空串表示成功）
func evalScriptQuiet(src, dir string, stdout, stderr io.Writer) string {
	l := lexer.New(src)
	p := parser.New(l)
	program := p.ParseProgram()

	if len(p.Errors()) > 0 {
		msgs := ""
		for _, e := range p.Errors() {
			msgs += e + "; "
		}
		return "parse error: " + msgs
	}

	env := object.NewEnvironment()
	env.ImportDir = dir
	object.AcquireGIL()
	res := interpreter.Eval(program, env)
	object.ReleaseGIL()
	if res != nil && res.Type() == object.ERROR_OBJ {
		return res.Inspect()
	}
	return ""
}

// saveReplayFile 保存录制文件
func saveReplayFile(path string, rf *ReplayFile) error {
	data, err := json.MarshalIndent(rf, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
