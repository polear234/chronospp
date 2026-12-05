package interpreter

import (
	"fmt"
	"io"
	"sort"
	"sync"
	"time"
)

// ProfileStat 单个函数的性能统计
type ProfileStat struct {
	Name    string
	Calls   int64
	Total   time.Duration
	Self    time.Duration // 自身耗时（不含子调用）
	Min     time.Duration
	Max     time.Duration
	File    string
	Line    int
	Children map[string]int64 // 子调用次数（用于调用树）
	// Lines 行级耗时统计：行号 → 累计耗时和次数
	Lines map[int]*LineStat
}

// LineStat 单行的耗时统计
type LineStat struct {
	Line    int
	Total   time.Duration
	Hits    int64
}

// profiler 性能剖析器
type profiler struct {
	mu      sync.Mutex
	enabled bool
	stats   map[string]*ProfileStat
	order   []string
	// 调用栈用于计算自身耗时
	stack []*ProfileStat
	start time.Time
	// 当前正在执行的行（用于顶层语句统计）
	topLines map[int]*LineStat
}

// ProfileLineStat 记录一行语句的耗时（顶层语句用）
func ProfileLineStat(line int, d time.Duration) {
	p := activeProfiler
	if p == nil || !p.enabled || line <= 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.topLines == nil {
		p.topLines = make(map[int]*LineStat)
	}
	st, ok := p.topLines[line]
	if !ok {
		st = &LineStat{Line: line}
		p.topLines[line] = st
	}
	st.Total += d
	st.Hits++
}

var activeProfiler *profiler

// EnableProfiler 开启性能剖析，返回恢复函数。
func EnableProfiler() func() {
	p := &profiler{
		enabled: true,
		stats:   make(map[string]*ProfileStat),
		start:   time.Now(),
	}
	activeProfiler = p
	return func() { activeProfiler = nil }
}

// ProfileEnter 进入函数时调用，返回退出函数。
func ProfileEnter(name, file string, line int) func() {
	p := activeProfiler
	if p == nil || !p.enabled {
		return func() {}
	}

	p.mu.Lock()
	st, ok := p.stats[name]
	if !ok {
		st = &ProfileStat{Name: name, File: file, Line: line, Children: make(map[string]int64)}
		p.stats[name] = st
		p.order = append(p.order, name)
	}
	// 记录父子关系
	if len(p.stack) > 0 {
		parent := p.stack[len(p.stack)-1]
		parent.Children[name]++
	}
	p.stack = append(p.stack, st)
	p.mu.Unlock()

	begin := time.Now()

	return func() {
		elapsed := time.Since(begin)
		p.mu.Lock()
		st.Calls++
		st.Total += elapsed
		if st.Min == 0 || elapsed < st.Min {
			st.Min = elapsed
		}
		if elapsed > st.Max {
			st.Max = elapsed
		}
		// 从栈中移除自己
		if len(p.stack) > 0 && p.stack[len(p.stack)-1] == st {
			p.stack = p.stack[:len(p.stack)-1]
		}
		p.mu.Unlock()
	}
}

// ProfileReport 生成剖析报告
func ProfileReport(w io.Writer) {
	p := activeProfiler
	if p == nil {
		fmt.Fprintln(w, "（未开启性能剖析）")
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	pid := p.start

	if len(p.stats) == 0 {
		// 没有函数调用，但可能仍有行级数据（纯顶层代码）
		if len(p.topLines) > 0 {
			fmt.Fprintf(w, "\n性能剖析报告\n")
			fmt.Fprintf(w, "────────────────────────────────────────────────\n")
			fmt.Fprintf(w, "运行时间: %s\n", time.Since(pid).Round(time.Millisecond))
			fmt.Fprintf(w, "没有函数调用，按行统计：\n")

			var totalAll time.Duration
			for _, ls := range p.topLines {
				totalAll += ls.Total
			}
			printLineHotspots(w, p, totalAll)
			return
		}
		fmt.Fprintln(w, "没有函数调用记录")
		return
	}

	// 计算总耗时
	var grand totalDur
	for _, st := range p.stats {
		grand += totalDur(st.Total)
	}
	// 按总耗时排序
	names := make([]string, len(p.order))
	copy(names, p.order)
	sort.Slice(names, func(i, j int) bool {
		return p.stats[names[i]].Total > p.stats[names[j]].Total
	})

	fmt.Fprintf(w, "\n性能剖析报告\n")
	fmt.Fprintf(w, "────────────────────────────────────────────────\n")
	fmt.Fprintf(w, "运行时间: %s\n", time.Since(pid).Round(time.Millisecond))
	fmt.Fprintf(w, "函数调用: %d 个不同函数\n\n", len(names))

	fmt.Fprintf(w, "%-28s %8s %12s %8s  %s\n", "函数", "调用次数", "总耗时", "占比", "分布")
	fmt.Fprintf(w, "%-28s %8s %12s %8s  %s\n", "────", "────────", "──────────", "────", "────")

	var totalAll time.Duration
	for _, st := range p.stats {
		totalAll += st.Total
	}
	if totalAll == 0 {
		totalAll = 1
	}

	for _, name := range names {
		st := p.stats[name]
		pct := float64(st.Total) / float64(totalAll) * 100
		bar := makeBar(pct, 20)
		displayName := st.Name
		if len(displayName) > 27 {
			displayName = displayName[:24] + "..."
		}
		fmt.Fprintf(w, "%-28s %8d %12s %7.1f%%  %s\n",
			displayName, st.Calls, fmtDuration(st.Total), pct, bar)
	}

	// 计算自身耗时：Total - 所有子函数总耗时
	computeSelf(p)

	// 找出瓶颈（自身耗时最大）
	sort.Slice(names, func(i, j int) bool {
		return p.stats[names[i]].Self > p.stats[names[j]].Self
	})
	if len(names) > 0 {
		top := p.stats[names[0]]
		if top.Self > 0 {
			fmt.Fprintf(w, "\n瓶颈：%s（自身耗时 %s，占%.0f%%）\n",
				top.Name, fmtDuration(top.Self), float64(top.Self)/float64(totalAll)*100)
		}
	}

	// 调用树（顶层函数）
	fmt.Fprintf(w, "\n调用树：\n")
	roots := findRoots(p)
	for _, root := range roots {
		printCallTree(w, p, root, "", true)
	}

	// 行级热点：找出最慢的几行
	printLineHotspots(w, p, totalAll)
}

// printLineHotspots 打印行级耗时排行
func printLineHotspots(w io.Writer, p *profiler, totalAll time.Duration) {
	if len(p.topLines) == 0 {
		return
	}

	type lineEntry struct {
		line  int
		total time.Duration
		hits  int64
	}
	var entries []lineEntry
	for _, ls := range p.topLines {
		entries = append(entries, lineEntry{ls.Line, ls.Total, ls.Hits})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].total > entries[j].total
	})

	// 只显示有实质耗时的行
	var shown []lineEntry
	for _, e := range entries {
		if e.total >= time.Microsecond {
			shown = append(shown, e)
		}
	}
	if len(shown) == 0 {
		return
	}

	fmt.Fprintf(w, "\n最慢的行：\n")
	if totalAll == 0 {
		totalAll = 1
	}
	for i, e := range shown {
		if i >= 8 {
			break
		}
		pct := float64(e.total) / float64(totalAll) * 100
		bar := makeBar(pct, 16)
		fmt.Fprintf(w, "  第 %-4d 行  %-10s %5.1f%%  执行 %d 次  %s\n",
			e.line, fmtDuration(e.total), pct, e.hits, bar)
	}
}

// totalDur 辅助累加
type totalDur time.Duration

func (t *totalDur) UnmarshalText(b []byte) error { return nil }

// findRoots 找出没有被其他函数调用的顶层函数
func findRoots(p *profiler) []string {
	called := make(map[string]bool)
	for _, st := range p.stats {
		for child := range st.Children {
			called[child] = true
		}
	}
	var roots []string
	for _, name := range p.order {
		if !called[name] {
			roots = append(roots, name)
		}
	}
	sort.Slice(roots, func(i, j int) bool {
		return p.stats[roots[i]].Total > p.stats[roots[j]].Total
	})
	return roots
}

// printCallTree 递归打印调用树
func printCallTree(w io.Writer, p *profiler, name, prefix string, last bool) {
	st, ok := p.stats[name]
	if !ok {
		return
	}

	connector := "├─ "
	childPrefix := prefix + "│  "
	if last {
		connector = "└─ "
		childPrefix = prefix + "   "
	}

	fmt.Fprintf(w, "%s%s%s (%s, ×%d)\n", prefix, connector, name, fmtDuration(st.Total), st.Calls)

	// 子函数按耗时排序
	var children []string
	for c := range st.Children {
		children = append(children, c)
	}
	sort.Slice(children, func(i, j int) bool {
		ci, cj := p.stats[children[i]], p.stats[children[j]]
		if ci == nil || cj == nil {
			return false
		}
		return ci.Total > cj.Total
	})

	for i, c := range children {
		printCallTree(w, p, c, childPrefix, i == len(children)-1)
	}
}

// computeSelf 计算每个函数的自身耗时
// Self = Total - Σ(子函数.Total × 该子被本函数调用的次数占比)
func computeSelf(p *profiler) {
	// 先算总调用次数（用于分配子函数耗时）
	for _, st := range p.stats {
		var childTotal time.Duration
		for cname := range st.Children {
			c := p.stats[cname]
			if c == nil {
				continue
			}
			// 该子函数被本函数调用的次数，占子函数全部调用的比例
			share := float64(st.Children[cname]) / float64(c.Calls)
			childTotal += time.Duration(float64(c.Total) * share)
		}
		self := st.Total - childTotal
		if self < 0 {
			self = 0
		}
		st.Self = self
	}
}

// makeBar 生成占比条
func makeBar(pct float64, width int) string {
	n := int(pct / 100 * float64(width))
	if n < 0 {
		n = 0
	}
	if n > width {
		n = width
	}
	bar := ""
	for i := 0; i < n; i++ {
		bar += "█"
	}
	return bar
}

// fmtDuration 人性化时长
func fmtDuration(d time.Duration) string {
	switch {
	case d >= time.Second:
		return fmt.Sprintf("%.2fs", d.Seconds())
	case d >= time.Millisecond:
		return fmt.Sprintf("%.1fms", float64(d)/float64(time.Millisecond))
	case d >= time.Microsecond:
		return fmt.Sprintf("%.1fµs", float64(d)/float64(time.Microsecond))
	default:
		return fmt.Sprintf("%dns", d.Nanoseconds())
	}
}
