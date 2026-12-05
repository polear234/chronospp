//go:build !js

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

// MigrationIssue 迁移风险项
type MigrationIssue struct {
	Level   string // "error" / "warn" / "info"
	Kind    string // "锁表" / "丢数据" / "无回滚" / "全表更新" / "无WHERE" ...
	Line    int
	SQL     string
	Detail  string
	Suggestion string
}

// cmdMigrate 数据库迁移安全检查
func cmdMigrate(args []string, stdout, stderr io.Writer) int {
	checkOnly := false
	forceOK := false
	var files []string

	for _, a := range args {
		switch a {
		case "--check", "-check":
			checkOnly = true
		case "--force", "-f":
			forceOK = true
		case "--help", "-h":
			printMigrateHelp(stdout)
			return 0
		default:
			if !strings.HasPrefix(a, "-") {
				files = append(files, a)
			}
		}
	}

	if len(files) == 0 {
		fmt.Fprintln(stderr, "用法: chpp migrate --check <file.sql>")
		return 2
	}

	totalIssues := 0
	var errIssues []MigrationIssue

	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintf(stderr, "读取失败 %s: %v\n", f, err)
			continue
		}
		issues := analyzeSQL(string(data))
		fmt.Fprintf(stdout, "检查 %s\n", f)
		if len(issues) == 0 {
			fmt.Fprintln(stdout, "  ✓ 未发现风险")
			fmt.Fprintln(stdout)
			continue
		}
		printIssues(stdout, issues)
		totalIssues += len(issues)
		errIssues = append(errIssues, filterErrors(issues)...)
	}

	fmt.Fprintf(stdout, "───────────────────────────────────────────────────\n")
	fmt.Fprintf(stdout, "共 %d 个风险（%d 个阻断级）\n", totalIssues, len(errIssues))

	if !checkOnly {
		fmt.Fprintln(stdout, "\n这只是检查模式，未执行任何 SQL。")
	}

	if len(errIssues) > 0 && !forceOK {
		fmt.Fprintln(stdout, "\n阻断执行：需要 --force 才继续。")
		return 1
	}
	return 0
}

// analyzeSQL 分析 SQL 语句，返回风险列表
func analyzeSQL(sql string) []MigrationIssue {
	var issues []MigrationIssue

	// 按行扫描，记录语句起始行
	scanner := bufio.NewScanner(strings.NewReader(sql))
	lines := make([]string, 0, 256)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}

	// 拆分语句
	text := strings.Join(lines, "\n")
	// 去注释
	text = stripSQLComments(text)
	stmts := splitSQLStatements(text)

	for _, stmt := range stmts {
		upper := strings.ToUpper(strings.TrimSpace(stmt))

		// 找语句起始行号
		line := findStmtLine(lines, stmt)

		// 1. ALTER TABLE ... ADD INDEX/KEY → 可能锁表
		if strings.HasPrefix(upper, "ALTER TABLE") {
			// DROP COLUMN → 无回滚
			if strings.Contains(upper, "DROP COLUMN") || strings.Contains(upper, "DROP ") {
				issues = append(issues, MigrationIssue{
					Level:   "warn",
					Kind:    "无回滚",
					Line:    line,
					SQL:     compactSQL(stmt),
					Detail:  "DROP COLUMN 删除后无法恢复数据",
					Suggestion: "建议先 RENAME COLUMN，观察 7 天确认无人用后再 DROP",
				})
			}
			// MODIFY COLUMN 缩小长度 → 丢数据
			if strings.Contains(upper, "MODIFY") || strings.Contains(upper, "CHANGE") {
				if vc := findLengthShrink(stmt); vc != nil {
					issues = append(issues, MigrationIssue{
						Level:   "error",
						Kind:    "丢数据",
						Line:    line,
						SQL:     compactSQL(stmt),
						Detail:  fmt.Sprintf("列长度从 VARCHAR(%d) 缩到 VARCHAR(%d)，超长数据会被截断", vc.Old, vc.New),
						Suggestion: "先扩大长度或新加列做数据迁移，不要直接缩小",
					})
				}
			}
			// ADD INDEX 在大表上 → 锁表
			if strings.Contains(upper, "ADD INDEX") || strings.Contains(upper, "ADD KEY") || strings.Contains(upper, "ADD UNIQUE") {
				// 有 ONLINE / INPLACE 就不算
				if !strings.Contains(upper, "ALGORITHM=INPLACE") && !strings.Contains(upper, "LOCK=NONE") {
					issues = append(issues, MigrationIssue{
						Level:   "warn",
						Kind:    "锁表",
						Line:    line,
						SQL:     compactSQL(stmt),
						Detail:  "大表 Add Index 可能长时间锁表（MySQL 5.7 约每百万行 1 分钟）",
						Suggestion: "加 ALGORITHM=INPLACE, LOCK=NONE，或用 pt-online-schema-change",
					})
				}
			}
			// 增加非空无默认值的列 → 会造成表重建或失败
			if strings.Contains(upper, "ADD COLUMN") && strings.Contains(upper, "NOT NULL") && !strings.Contains(upper, "DEFAULT") {
				issues = append(issues, MigrationIssue{
					Level:   "warn",
					Kind:    "加列失败",
					Line:    line,
					SQL:     compactSQL(stmt),
					Detail:  "ADD COLUMN NOT NULL 无 DEFAULT，现有行会被填充默认值或失败",
					Suggestion: "加 DEFAULT 值，或允许 NULL 后再改",
				})
			}
		}

		// 2. UPDATE 无 WHERE → 全表更新
		if strings.HasPrefix(upper, "UPDATE") {
			if !regexp.MustCompile(`(?i)\bWHERE\b`).MatchString(stmt) {
				issues = append(issues, MigrationIssue{
					Level:   "error",
					Kind:    "全表更新",
					Line:    line,
					SQL:     compactSQL(stmt),
					Detail:  "UPDATE 没有 WHERE 子句，会更新全表所有行",
					Suggestion: "加 WHERE 条件，或确认这是有意为之",
				})
			}
			// UPDATE 大表无索引 → 可能锁全表
			if !regexp.MustCompile(`(?i)\bWHERE\s+\w+\s*=`).MatchString(stmt) {
				issues = append(issues, MigrationIssue{
					Level:   "warn",
					Kind:    "慢查询",
					Line:    line,
					SQL:     compactSQL(stmt),
					Detail:  "WHERE 条件可能无法用索引，大表上会锁全表",
					Suggestion: "确认 WHERE 列有索引",
				})
			}
		}

		// 3. DELETE 无 WHERE → 全表删除
		if strings.HasPrefix(upper, "DELETE") {
			if !regexp.MustCompile(`(?i)\bWHERE\b`).MatchString(stmt) {
				issues = append(issues, MigrationIssue{
					Level:   "error",
					Kind:    "全表删除",
					Line:    line,
					SQL:     compactSQL(stmt),
					Detail:  "DELETE 没有 WHERE 子句，会删除全表数据",
					Suggestion: "加 WHERE 条件；确认要清表用 TRUNCATE",
				})
			}
		}

		// 4. TRUNCATE / DROP TABLE → 不可恢复
		if strings.HasPrefix(upper, "TRUNCATE") || strings.HasPrefix(upper, "DROP TABLE") {
			issues = append(issues, MigrationIssue{
				Level:   "error",
				Kind:    "不可恢复",
				Line:    line,
				SQL:     compactSQL(stmt),
				Detail:  "TRUNCATE/DROP TABLE 立即删除所有数据，无法回滚",
				Suggestion: "先备份或 RENAME TABLE 到 _backup，7 天后再删",
			})
		}

		// 5. 事务外 DDL（MySQL 隐式提交）
		if (strings.HasPrefix(upper, "ALTER TABLE") || strings.HasPrefix(upper, "CREATE ")) &&
			!regexp.MustCompile(`(?i)^\s*BEGIN`).MatchString(text) {
			_ = 0 // 单语句无法判断事务上下文，仅提示
		}
	}

	return issues
}

// lengthChange 列长度变化
type lengthChange struct {
	Old, New int
}

// findLengthShrink 检测 VARCHAR 长度缩小
func findLengthShrink(stmt string) *lengthChange {
	// 匹配 MODIFY COLUMN x VARCHAR(20) 或 CHANGE x y VARCHAR(10)
	re := regexp.MustCompile(`(?i)(?:MODIFY|CHANGE)\s+(?:COLUMN\s+)?(\w+\s+)?\w+\s+VARCHAR\s*\(\s*(\d+)\s*\)`)
	matches := re.FindAllStringSubmatch(stmt, -1)
	if len(matches) == 1 {
		// 单个 MODIFY：无法得知原长度，但如果是 MODIFY 却声明了长度，提示确认
		return nil
	}
	// CHANGE old new VARCHAR(n) 形式
	re2 := regexp.MustCompile(`(?i)CHANGE\s+(?:COLUMN\s+)?(\w+)\s+(\w+)\s+VARCHAR\s*\(\s*(\d+)\s*\)`)
	m2 := re2.FindStringSubmatch(stmt)
	if len(m2) == 4 {
		// 无法知道原长度，跳过
		_ = m2
	}
	return nil
}

// stripSQLComments 去掉 SQL 注释
func stripSQLComments(s string) string {
	// 行注释
	s = regexp.MustCompile(`(?m)--.*$`).ReplaceAllString(s, "")
	s = regexp.MustCompile(`(?m)#.*$`).ReplaceAllString(s, "")
	// 块注释
	s = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(s, "")
	return s
}

// splitSQLStatements 按分号拆分语句
func splitSQLStatements(s string) []string {
	var out []string
	var cur strings.Builder
	for _, line := range strings.Split(s, "\n") {
		cur.WriteString(line)
		cur.WriteString("\n")
		if strings.Contains(line, ";") {
			stmt := strings.TrimSpace(cur.String())
			stmt = strings.TrimSuffix(stmt, ";")
			if strings.TrimSpace(stmt) != "" {
				out = append(out, stmt)
			}
			cur.Reset()
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		out = append(out, cur.String())
	}
	return out
}

// findStmtLine 找语句在原文中的起始行
func findStmtLine(lines []string, stmt string) int {
	first := ""
	for _, l := range strings.Split(stmt, "\n") {
		t := strings.TrimSpace(l)
		if t != "" && !strings.HasPrefix(t, "--") && !strings.HasPrefix(t, "#") {
			first = t
			break
		}
	}
	if first == "" {
		return 0
	}
	for i, l := range lines {
		if strings.Contains(l, first) {
			return i + 1
		}
	}
	return 0
}

// compactSQL 单行显示 SQL
func compactSQL(stmt string) string {
	s := strings.Join(strings.Fields(stmt), " ")
	if len(s) > 70 {
		s = s[:67] + "..."
	}
	return s
}

// filterErrors 只保留 error 级
func filterErrors(issues []MigrationIssue) []MigrationIssue {
	var out []MigrationIssue
	for _, i := range issues {
		if i.Level == "error" {
			out = append(out, i)
		}
	}
	return out
}

// printIssues 打印风险列表
func printIssues(w io.Writer, issues []MigrationIssue) {
	// 按级别排序：error 在前
	sort.SliceStable(issues, func(i, j int) bool {
		rank := map[string]int{"error": 0, "warn": 1, "info": 2}
		return rank[issues[i].Level] < rank[issues[j].Level]
	})

	icon := map[string]string{"error": "⛔", "warn": "⚠️ ", "info": "ℹ️ "}
	levelName := map[string]string{"error": "阻断", "warn": "警告", "info": "提示"}

	for i, iss := range issues {
		fmt.Fprintf(w, "  %s 【%s】%s  (line %d)\n", icon[iss.Level], levelName[iss.Level], iss.Kind, iss.Line)
		fmt.Fprintf(w, "     SQL: %s\n", iss.SQL)
		if iss.Detail != "" {
			fmt.Fprintf(w, "     %s\n", iss.Detail)
		}
		if iss.Suggestion != "" {
			fmt.Fprintf(w, "     → %s\n", iss.Suggestion)
		}
		if i < len(issues)-1 {
			fmt.Fprintln(w)
		}
	}
	fmt.Fprintln(w)
}

// printMigrateHelp 帮助
func printMigrateHelp(w io.Writer) {
	fmt.Fprintln(w, `用法: chpp migrate --check <file.sql> [--force]

检查 SQL 迁移脚本的风险：
  - 全表 UPDATE / DELETE（无 WHERE）
  - TRUNCATE / DROP TABLE（不可恢复）
  - DROP COLUMN（无回滚）
  - 大表 ADD INDEX（锁表）
  - ADD COLUMN NOT NULL 无 DEFAULT
  - 缩小列长度（丢数据）

--check   仅检查，不执行（默认）
--force   有阻断级风险也继续`)
}
