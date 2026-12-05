//go:build !js

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DepInfo 单个依赖信息
type DepInfo struct {
	Name        string
	Version     string
	Path        string
	Requires    map[string]string
	LastCommit  string // 最后更新（无法获取时为空）
	SizeBytes   int64
	FileCount   int
	IsBuiltin   bool
	Health      int // 0-100
	Issues      []DepIssue
}

// DepIssue 依赖问题
type DepIssue struct {
	Level    string // "high" / "medium" / "low"
	Kind     string
	Detail   string
	Advice   string
}

// DepReport 依赖健康报告
type DepReport struct {
	Deps        []*DepInfo
	Score       int
	TotalSize   int64
	TotalFiles  int
	Cycles      [][]string
	Unused      []string
}

// cmdDeps 依赖健康度检查
func cmdDeps(args []string, stdout, stderr io.Writer) int {
	healthOnly := true
	jsonOut := false

	for _, a := range args {
		switch a {
		case "--health", "-health":
			healthOnly = true
		case "--json", "-json":
			jsonOut = true
		case "--help", "-h":
			printDepsHelp(stdout)
			return 0
		}
	}
	_ = healthOnly

	report := analyzeDeps()

	if jsonOut {
		data, _ := json.MarshalIndent(report, "", "  ")
		fmt.Fprintln(stdout, string(data))
		return 0
	}

	printDepsReport(stdout, report)
	return 0
}

// analyzeDeps 分析所有依赖
func analyzeDeps() *DepReport {
	report := &DepReport{}

	dir := packagesDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return report
	}

	// 1. 收集所有包
	depMap := make(map[string]*DepInfo)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pkgDir := filepath.Join(dir, e.Name())
		info := readPackageInfo(pkgDir, e.Name())
		if info == nil {
			continue
		}
		depMap[e.Name()] = info
	}

	// 2. 检查每个包的健康度
	for _, dep := range depMap {
		checkDepHealth(dep, depMap)
		report.Deps = append(report.Deps, dep)
		report.TotalSize += dep.SizeBytes
		report.TotalFiles += dep.FileCount
	}

	// 3. 检测循环依赖
	report.Cycles = findCycles(depMap)

	// 4. 计算总分
	total := 0
	for _, d := range report.Deps {
		total += d.Health
	}
	if len(report.Deps) > 0 {
		report.Score = total / len(report.Deps)
	} else {
		report.Score = 100
	}

	// 5. 按健康度排序（差的在前）
	sort.Slice(report.Deps, func(i, j int) bool {
		return report.Deps[i].Health < report.Deps[j].Health
	})

	return report
}

// readPackageInfo 读取一个包的信息
func readPackageInfo(pkgDir, name string) *DepInfo {
	info := &DepInfo{
		Name:     name,
		Path:     pkgDir,
		Requires: make(map[string]string),
	}

	// 读 manifest.json
	mfPath := filepath.Join(pkgDir, "manifest.json")
	if data, err := os.ReadFile(mfPath); err == nil {
		var mf chmManifest
		if json.Unmarshal(data, &mf) == nil {
			if mf.Name != "" {
				info.Name = mf.Name
			}
			info.Version = mf.Version
			info.Requires = mf.Requires
		}
	}

	// 统计文件数和大小
	filepath.Walk(pkgDir, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return nil
		}
		info.FileCount++
		info.SizeBytes += fi.Size()
		return nil
	})

	return info
}

// checkDepHealth 检查单个依赖的健康度
func checkDepHealth(dep *DepInfo, all map[string]*DepInfo) {
	score := 100
	var issues []DepIssue

	// 1. 无 manifest → 结构不规范
	mfPath := filepath.Join(dep.Path, "manifest.json")
	if _, err := os.Stat(mfPath); err != nil {
		score -= 30
		issues = append(issues, DepIssue{
			Level:  "high",
			Kind:   "结构不规范",
			Detail: "缺少 manifest.json，无法识别版本和依赖",
			Advice: "重新安装或补齐 manifest.json",
		})
	}

	// 2. 无版本号
	if dep.Version == "" {
		score -= 15
		issues = append(issues, DepIssue{
			Level:  "medium",
			Kind:   "版本不明",
			Detail: "manifest.json 没有 version 字段",
			Advice: "补上版本号，方便日后升级和排查",
		})
	}

	// 3. 依赖缺失
	for reqName := range dep.Requires {
		if _, ok := all[reqName]; !ok {
			score -= 25
			issues = append(issues, DepIssue{
				Level:  "high",
				Kind:   "依赖缺失",
				Detail: fmt.Sprintf("依赖 %s 未安装", reqName),
				Advice: fmt.Sprintf("chpp install %s", reqName),
			})
		}
	}

	// 4. 体积过大
	if dep.SizeBytes > 5*1024*1024 {
		score -= 10
		issues = append(issues, DepIssue{
			Level:  "low",
			Kind:   "体积过大",
			Detail: fmt.Sprintf("%.1f MB，%d 个文件", float64(dep.SizeBytes)/1024/1024, dep.FileCount),
			Advice: "考虑精简或按需加载",
		})
	}

	// 5. 文件数过多
	if dep.FileCount > 200 {
		score -= 10
		issues = append(issues, DepIssue{
			Level:  "low",
			Kind:   "文件过多",
			Detail: fmt.Sprintf("%d 个文件", dep.FileCount),
			Advice: "可能包含不必要的文件（测试、示例、文档）",
		})
	}

	// 6. 无入口文件
	if entry := filepath.Join(dep.Path, "index.chpp"); !fileExists(entry) {
		if entry2 := filepath.Join(dep.Path, "index.chr"); !fileExists(entry2) {
			score -= 15
			issues = append(issues, DepIssue{
				Level:  "medium",
				Kind:   "无入口",
				Detail: "找不到 index.chpp 或 index.chr",
				Advice: "确认包结构正确",
			})
		}
	}

	if score < 0 {
		score = 0
	}
	dep.Health = score
	dep.Issues = issues
}

// findCycles 找循环依赖
func findCycles(all map[string]*DepInfo) [][]string {
	visited := make(map[string]int) // 0=未访问 1=访问中 2=已完成
	var cycles [][]string
	var stack []string

	var dfs func(name string)
	dfs = func(name string) {
		switch visited[name] {
		case 1:
			// 找到环：从 stack 中截取
			for i, s := range stack {
				if s == name {
					cycle := make([]string, len(stack)-i)
					copy(cycle, stack[i:])
					cycles = append(cycles, cycle)
					return
				}
			}
			return
		case 2:
			return
		}
		dep, ok := all[name]
		if !ok {
			return
		}
		visited[name] = 1
		stack = append(stack, name)
		for req := range dep.Requires {
			dfs(req)
		}
		stack = stack[:len(stack)-1]
		visited[name] = 2
	}

	for name := range all {
		dfs(name)
	}
	return cycles
}

// printDepsReport 打印依赖报告
func printDepsReport(w io.Writer, r *DepReport) {
	if len(r.Deps) == 0 {
		fmt.Fprintln(w, "依赖健康度：无已安装的第三方包")
		fmt.Fprintln(w, "\n安装包: chpp install <包名>")
		return
	}

	// 总分
	icon := "✓"
	if r.Score < 60 {
		icon = "⚠"
	}
	if r.Score < 40 {
		icon = "✗"
	}
	fmt.Fprintf(w, "依赖健康度：%d/100 %s\n\n", r.Score, icon)

	// 按问题级别分组
	var highRisk, mediumRisk, lowRisk []*DepInfo
	for _, d := range r.Deps {
		if len(d.Issues) == 0 {
			continue
		}
		worst := "low"
		for _, iss := range d.Issues {
			if iss.Level == "high" {
				worst = "high"
				break
			}
			if iss.Level == "medium" {
				worst = "medium"
			}
		}
		switch worst {
		case "high":
			highRisk = append(highRisk, d)
		case "medium":
			mediumRisk = append(mediumRisk, d)
		default:
			lowRisk = append(lowRisk, d)
		}
	}

	if len(highRisk) > 0 {
		fmt.Fprintf(w, "🔴 高风险（%d）\n", len(highRisk))
		for _, d := range highRisk {
			printDepIssues(w, d)
		}
	}

	if len(mediumRisk) > 0 {
		fmt.Fprintf(w, "🟡 需关注（%d）\n", len(mediumRisk))
		for _, d := range mediumRisk {
			printDepIssues(w, d)
		}
	}

	if len(lowRisk) > 0 {
		fmt.Fprintf(w, "🔵 低风险（%d）\n", len(lowRisk))
		for _, d := range lowRisk {
			printDepIssues(w, d)
		}
	}

	// 健康的包
	var healthy int
	for _, d := range r.Deps {
		if len(d.Issues) == 0 {
			healthy++
		}
	}
	if healthy > 0 {
		fmt.Fprintf(w, "🟢 健康（%d）\n", healthy)
		for _, d := range r.Deps {
			if len(d.Issues) > 0 {
				continue
			}
			v := d.Version
			if v == "" {
				v = "?"
			}
			fmt.Fprintf(w, "  %-24s %-10s %.1f KB\n", d.Name, v, float64(d.SizeBytes)/1024)
		}
		fmt.Fprintln(w)
	}

	// 循环依赖
	if len(r.Cycles) > 0 {
		fmt.Fprintf(w, "🔁 循环依赖（%d 处）\n", len(r.Cycles))
		for _, c := range r.Cycles {
			fmt.Fprintf(w, "  %s → %s\n", strings.Join(c, " → "), c[0])
		}
		fmt.Fprintln(w)
	}

	// 汇总
	fmt.Fprintf(w, "合计：%d 个包，%.1f KB，%d 个文件\n",
		len(r.Deps), float64(r.TotalSize)/1024, r.TotalFiles)

	// 给出行动建议
	var actions []string
	for _, d := range highRisk {
		for _, iss := range d.Issues {
			if iss.Advice != "" {
				actions = append(actions, fmt.Sprintf("%s: %s", d.Name, iss.Advice))
			}
		}
	}
	if len(actions) > 0 {
		fmt.Fprintln(w, "\n建议优先处理：")
		for _, a := range actions {
			fmt.Fprintf(w, "  · %s\n", a)
		}
	}
}

// printDepIssues 打印单个包的问题
func printDepIssues(w io.Writer, d *DepInfo) {
	v := d.Version
	if v == "" {
		v = "?"
	}
	fmt.Fprintf(w, "  %s  %s   健康度 %d\n", d.Name, v, d.Health)
	for _, iss := range d.Issues {
		fmt.Fprintf(w, "    · [%s] %s\n", iss.Kind, iss.Detail)
		if iss.Advice != "" {
			fmt.Fprintf(w, "      → %s\n", iss.Advice)
		}
	}
}

// printDepsHelp 帮助
func printDepsHelp(w io.Writer) {
	fmt.Fprintln(w, `用法: chpp deps [--health] [--json]

分析已安装依赖的健康度：
  - 缺失的依赖
  - 版本不明 / 结构不规范
  - 体积膨胀、文件过多
  - 循环依赖

--health   显示健康度（默认）
--json     JSON 格式输出`)
}
