//go:build !js

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"chronospp/interpreter"
	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

// benchRun 一次基准运行的结果
type benchRun struct {
	File    string
	Runs    int
	Total   time.Duration
	Min     time.Duration
	Max     time.Duration
	Avg     time.Duration
	Failed  bool
	ErrMsg  string
}

// cmdBench 基准测试 / 两个实现对比
func cmdBench(args []string, stdout, stderr io.Writer) int {
	runs := 10
	var files []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-n", "--runs":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &runs)
				i++
			}
		case "-h", "--help":
			fmt.Fprintln(stdout, `用法: chpp bench <文件1.chpp> [文件2.chpp ...] [-n 次数]

对每个脚本跑多轮，统计耗时。两个以上文件时自动对比。

选项：
  -n, --runs <次数>   每轮跑几次（默认 10）

示例：
  chpp bench impl_a.chpp impl_b.chpp     # 对比两个实现
  chpp bench app.chpp -n 50              # 单个脚本跑 50 次`)
			return 0
		default:
			if !strings.HasPrefix(args[i], "-") {
				files = append(files, args[i])
			}
		}
	}

	if len(files) == 0 {
		fmt.Fprintln(stderr, "用法: chpp bench <文件.chpp> [-n 次数]")
		return 2
	}

	if runs < 1 {
		runs = 1
	}

	var results []benchRun
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintf(stderr, "读取 %s 失败: %v\n", f, err)
			continue
		}
		r := runBench(f, string(src), filepath.Dir(f), runs)
		results = append(results, r)
	}

	if len(results) == 0 {
		return 1
	}

	// 单个文件：只报统计
	if len(results) == 1 {
		printSingleBench(stdout, results[0])
		if results[0].Failed {
			return 1
		}
		return 0
	}

	// 多个文件：对比
	printCompareBench(stdout, results)
	for _, r := range results {
		if r.Failed {
			return 1
		}
	}
	return 0
}

// runBench 跑一个脚本多轮
func runBench(path, src string, dir string, runs int) benchRun {
	r := benchRun{File: path, Runs: runs}

	l := lexer.New(src)
	p := parser.New(l)
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		r.Failed = true
		r.ErrMsg = strings.Join(p.Errors(), "; ")
		return r
	}

	var times []time.Duration
	for i := 0; i < runs; i++ {
		begin := time.Now()

		env := object.NewEnvironment()
		env.ImportDir = dir

		// 基准测试期间把输出丢弃，避免干扰计时
		oldOut := interpreter.SetOutput(io.Discard)
		res := interpreter.Eval(prog, env)
		interpreter.SetOutput(oldOut)

		elapsed := time.Since(begin)
		if res != nil && res.Type() == object.ERROR_OBJ {
			r.Failed = true
			r.ErrMsg = res.Inspect()
			return r
		}
		times = append(times, elapsed)
	}

	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	r.Min = times[0]
	r.Max = times[len(times)-1]

	// 去掉最快和最慢各 10%，取平均，避免抖动
	lo := len(times) / 10
	hi := len(times) - lo
	if hi <= lo {
		lo, hi = 0, len(times)
	}
	var sum time.Duration
	for _, t := range times[lo:hi] {
		sum += t
	}
	r.Avg = sum / time.Duration(hi-lo)
	r.Total = sum
	return r
}

// printSingleBench 单个脚本的统计
func printSingleBench(w io.Writer, r benchRun) {
	if r.Failed {
		fmt.Fprintf(w, "%s\n  出错: %s\n", r.File, r.ErrMsg)
		return
	}
	fmt.Fprintf(w, "基准测试 %s（%d 轮）\n\n", r.File, r.Runs)
	fmt.Fprintf(w, "  平均  %s\n", fmtBenchDur(r.Avg))
	fmt.Fprintf(w, "  最快  %s\n", fmtBenchDur(r.Min))
	fmt.Fprintf(w, "  最慢  %s\n", fmtBenchDur(r.Max))
	spread := float64(r.Max-r.Min) / float64(r.Avg) * 100
	fmt.Fprintf(w, "  波动  %.1f%%", spread)
	if spread > 30 {
		fmt.Fprint(w, "  ⚠ 抖动较大，结果可能不准")
	}
	fmt.Fprintln(w)
}

// printCompareBench 多脚本对比
func printCompareBench(w io.Writer, results []benchRun) {
	// 过滤失败的
	var ok []benchRun
	for _, r := range results {
		if !r.Failed {
			ok = append(ok, r)
		} else {
			fmt.Fprintf(w, "%s: 出错 %s\n", r.File, r.ErrMsg)
		}
	}
	if len(ok) < 2 {
		return
	}

	// 按平均耗时排序
	sort.Slice(ok, func(i, j int) bool { return ok[i].Avg < ok[j].Avg })
	baseline := ok[0]

	fmt.Fprintf(w, "基准对比（每个 %d 轮）\n\n", baseline.Runs)
	fmt.Fprintf(w, "%-28s %12s %10s %10s\n", "脚本", "平均耗时", "最快", "倍数")
	fmt.Fprintf(w, "%-28s %12s %10s %10s\n", "────", "────────", "────", "────")

	for _, r := range ok {
		name := filepath.Base(r.File)
		if len(name) > 27 {
			name = name[:24] + "..."
		}
		ratio := float64(r.Avg) / float64(baseline.Avg)
		ratioStr := "1.00×（基准）"
		if ratio > 1.0 {
			ratioStr = fmt.Sprintf("%.2f× 慢", ratio)
		}
		fmt.Fprintf(w, "%-28s %12s %10s %10s\n",
			name, fmtBenchDur(r.Avg), fmtBenchDur(r.Min), ratioStr)
	}

	fmt.Fprintln(w)
	if len(ok) >= 2 {
		fastest := ok[0]
		slowest := ok[len(ok)-1]
		speedup := float64(slowest.Avg) / float64(fastest.Avg)
		if speedup > 1.1 {
			fmt.Fprintf(w, "%s 比 %s 快 %.1f 倍 ✓\n",
				filepath.Base(fastest.File), filepath.Base(slowest.File), speedup)
		} else {
			fmt.Fprintln(w, "两者性能接近，差异在波动范围内")
		}
	}
}

// fmtBenchDur 格式化耗时
func fmtBenchDur(d time.Duration) string {
	switch {
	case d >= time.Second:
		return fmt.Sprintf("%.3fs", d.Seconds())
	case d >= time.Millisecond:
		return fmt.Sprintf("%.2fms", float64(d)/float64(time.Millisecond))
	case d >= time.Microsecond:
		return fmt.Sprintf("%.1fµs", float64(d)/float64(time.Microsecond))
	default:
		return fmt.Sprintf("%dns", d.Nanoseconds())
	}
}
