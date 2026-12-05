package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"chronospp/interpreter"
)

// ── impact ──────────────────────────────────────

func TestParseImpactTarget(t *testing.T) {
	cases := []struct {
		in   string
		file string
		line int
	}{
		{"main.go:42", "main.go", 42},
		{"interpreter/evaluator.go:77", "interpreter/evaluator.go", 77},
		{"C:\\work\\a.go:10", "C:\\work\\a.go", 10},
		{"a.go:10-5", "a.go", 10},
	}
	for _, c := range cases {
		f, l, _ := parseImpactTarget(c.in)
		if f != c.file || l != c.line {
			t.Errorf("parseImpactTarget(%q) = (%q,%d), want (%q,%d)", c.in, f, l, c.file, c.line)
		}
	}
}

func TestCompressLines(t *testing.T) {
	got := compressLines([]string{"12", "13", "14", "20", "22", "23"})
	want := "12-14,20,22-23"
	if got != want {
		t.Errorf("compressLines = %q, want %q", got, want)
	}
	// 单个
	if got := compressLines([]string{"7"}); got != "7" {
		t.Errorf("单选题 compressLines = %q, want 7", got)
	}
	// 空
	if got := compressLines(nil); got != "" {
		t.Errorf("空 compressLines = %q, want empty", got)
	}
}

func TestBuildImpactIndex(t *testing.T) {
	dir := t.TempDir()
	// 写一个不带隐藏前缀的源文件
	src := `package demo

func Foo() int { return 1 }

func Bar() int { return Foo() }
`
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	idx := buildImpactIndex(dir, os.Stderr)
	if idx == nil {
		t.Fatal("index is nil")
	}
	// Foo 被 Bar 调用
	refs := idx.Uses["Foo"]
	if len(refs) == 0 {
		t.Errorf("期望 Foo 有调用者，实际 %d 个", len(refs))
	}
	// 两个函数都定义在 a.go
	if len(idx.Defs["Foo"]) != 1 {
		t.Errorf("Foo 定义数 = %d, want 1", len(idx.Defs["Foo"]))
	}
}

// ── replay ──────────────────────────────────────

func TestReplayRoundTrip(t *testing.T) {
	dir := t.TempDir()
	rf := &ReplayFile{
		Version:   1,
		Script:    "print(random())",
		StartedAt: "2026-01-01T00:00:00Z",
		Seed:      42,
		Events: []ReplayEvent{
			{Kind: "random", Index: 0, Value: 0.123456},
		},
		Outcome: "success",
	}
	path := filepath.Join(dir, "x.chpprec")
	if err := saveReplayFile(path, rf); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	loaded := &ReplayFile{}
	if err := json.Unmarshal(data, loaded); err != nil {
		t.Fatal(err)
	}
	if len(loaded.Events) != 1 || loaded.Events[0].Value != 0.123456 {
		t.Errorf("往返失败: %+v", loaded)
	}
}

func TestReplayNext(t *testing.T) {
	rp := newReplay([]ReplayEvent{
		{Kind: "random", Index: 0, Value: 1},
		{Kind: "random", Index: 1, Value: 2},
		{Kind: "now", Index: 0, Value: 3},
	})
	// 每个 kind 独立计数
	e, ok := rp.next("random")
	if !ok || e.Value != 1 {
		t.Errorf("第1个 random = %v, ok=%v", e.Value, ok)
	}
	e, ok = rp.next("now")
	if !ok || e.Value != 3 {
		t.Errorf("第1个 now = %v, ok=%v", e.Value, ok)
	}
	e, ok = rp.next("random")
	if !ok || e.Value != 2 {
		t.Errorf("第2个 random = %v, ok=%v", e.Value, ok)
	}
	// 用完
	if _, ok := rp.next("random"); ok {
		t.Error("超出后应返回 ok=false")
	}
}

// ── profile ──────────────────────────────────────

func TestProfilerBasic(t *testing.T) {
	restore := interpreter.EnableProfiler()
	defer restore()

	exit := interpreter.ProfileEnter("foo", "", 1)
	exit()
	exit = interpreter.ProfileEnter("foo", "", 1)
	exit()

	report := dumpProfileStats(t)
	if !strings.Contains(report, "foo") {
		t.Errorf("剖析报告应包含 foo，实际:\n%s", report)
	}
	if !strings.Contains(report, "×2") && !strings.Contains(report, "2") {
		t.Errorf("应显示调用次数 2，实际:\n%s", report)
	}
}

func TestProfilerReportOutput(t *testing.T) {
	restore := interpreter.EnableProfiler()
	defer restore()
	exit := interpreter.ProfileEnter("hot", "", 1)
	exit()
	out := dumpProfileStats(t)
	if !strings.Contains(out, "性能剖析报告") {
		t.Errorf("报告缺标题:\n%s", out)
	}
	if !strings.Contains(out, "hot") {
		t.Errorf("报告缺函数名:\n%s", out)
	}
}

// ── migrate ──────────────────────────────────────

func TestAnalyzeSQLFullTableUpdate(t *testing.T) {
	issues := analyzeSQL("UPDATE users SET status = 0;")
	if !hasIssueKind(issues, "全表更新") {
		t.Errorf("应检测到全表更新，实际: %+v", issues)
	}
}

func TestAnalyzeSQLFullTableDelete(t *testing.T) {
	issues := analyzeSQL("DELETE FROM logs;")
	if !hasIssueKind(issues, "全表删除") {
		t.Errorf("应检测到全表删除，实际: %+v", issues)
	}
}

func TestAnalyzeSQLWithWhereIsSafe(t *testing.T) {
	issues := analyzeSQL("UPDATE users SET status = 0 WHERE id = 5;")
	if hasIssueKind(issues, "全表更新") {
		t.Error("有 WHERE 不应报全表更新")
	}
}

func TestAnalyzeSQLDropTable(t *testing.T) {
	issues := analyzeSQL("DROP TABLE orders;")
	if !hasIssueKind(issues, "不可恢复") {
		t.Errorf("应检测到 DROP TABLE，实际: %+v", issues)
	}
}

func TestAnalyzeSQLAddIndexLock(t *testing.T) {
	issues := analyzeSQL("ALTER TABLE orders ADD INDEX idx (user_id);")
	if !hasIssueKind(issues, "锁表") {
		t.Errorf("应检测到锁表风险，实际: %+v", issues)
	}
	// 有 INPLACE 就不报
	safe := analyzeSQL("ALTER TABLE orders ADD INDEX idx (user_id), ALGORITHM=INPLACE, LOCK=NONE;")
	if hasIssueKind(safe, "锁表") {
		t.Error("声明 INPLACE 不应报锁表")
	}
}

func TestStripSQLComments(t *testing.T) {
	in := "-- comment\nDELETE FROM users; /* block */"
	got := stripSQLComments(in)
	if strings.Contains(got, "comment") || strings.Contains(got, "block") {
		t.Errorf("注释未清除: %q", got)
	}
	if !strings.Contains(got, "DELETE") {
		t.Errorf("SQL 被误删: %q", got)
	}
}

// ── deps ────────────────────────────────────────

func TestFindCycles(t *testing.T) {
	all := map[string]*DepInfo{
		"a": {Name: "a", Requires: map[string]string{"b": "^1"}},
		"b": {Name: "b", Requires: map[string]string{"c": "^1"}},
		"c": {Name: "c", Requires: map[string]string{"a": "^1"}},
	}
	cycles := findCycles(all)
	if len(cycles) == 0 {
		t.Error("应检测到循环依赖 a→b→c→a")
	}
}

func TestFindCyclesNone(t *testing.T) {
	all := map[string]*DepInfo{
		"a": {Name: "a", Requires: map[string]string{"b": "^1"}},
		"b": {Name: "b"},
	}
	if cycles := findCycles(all); len(cycles) != 0 {
		t.Errorf("无环却报环: %v", cycles)
	}
}

func TestCheckDepHealthMissingManifest(t *testing.T) {
	dep := &DepInfo{Name: "x", Path: t.TempDir()}
	checkDepHealth(dep, map[string]*DepInfo{})
	if dep.Health >= 100 {
		t.Errorf("缺 manifest 健康度应下降，实际 %d", dep.Health)
	}
	if !hasDepKind(dep.Issues, "结构不规范") {
		t.Errorf("应报结构不规范: %+v", dep.Issues)
	}
}

// ── helpers ─────────────────────────────────────

func dumpProfileStats(t *testing.T) string {
	var buf bytes.Buffer
	interpreter.ProfileReport(&buf)
	return buf.String()
}

func hasIssueKind(issues []MigrationIssue, kind string) bool {
	for _, i := range issues {
		if i.Kind == kind {
			return true
		}
	}
	return false
}

func hasDepKind(issues []DepIssue, kind string) bool {
	for _, i := range issues {
		if i.Kind == kind {
			return true
		}
	}
	return false
}
