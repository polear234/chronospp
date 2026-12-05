//go:build !js

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"chronospp/interpreter"
	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
)

// cmdTest 运行脚本里的测试用例，对应脚本中 import "test" + test.run
func cmdTest(args []string, stdout, stderr io.Writer) int {
	var files []string
	for _, a := range args {
		switch a {
		case "-v", "--verbose":
			// 详细模式：当前版本默认就显示耗时
		case "-h", "--help":
			fmt.Fprintln(stdout, `用法: chpp test <文件.chpp | 目录> [-v]

运行脚本里的测试。脚本里这样写：

  import "test"

  test.run("加法应该正确", fn() {
      assertEq(add(1, 2), 3)
  })

断言函数：
  assert(条件)              条件为假则测试失败
  assertEq(实际, 期望)      不相等则失败，会打印两边的值
  assertThrows(fn)          函数没抛错则失败
  test.skip("名称")          跳过

选项：
  -v, --verbose   显示每个用例的耗时`)
			return 0
		default:
			if !strings.HasPrefix(a, "-") {
				files = append(files, a)
			}
		}
	}

	if len(files) == 0 {
		files = []string{"."}
	}

	// 展开目录
	var allFiles []string
	for _, f := range files {
		fi, err := os.Stat(f)
		if err != nil {
			fmt.Fprintf(stderr, "无法访问 %s: %v\n", f, err)
			continue
		}
		if fi.IsDir() {
			filepath.Walk(f, func(p string, info os.FileInfo, err error) error {
				if err != nil || info.IsDir() {
					return nil
				}
				if isScriptFile(p) {
					allFiles = append(allFiles, p)
				}
				return nil
			})
		} else {
			allFiles = append(allFiles, f)
		}
	}

	if len(allFiles) == 0 {
		fmt.Fprintln(stderr, "没有找到脚本文件")
		return 2
	}

	totalPassed, totalFailed, totalSkipped := 0, 0, 0
	exitCode := 0

	for _, f := range allFiles {
		src, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintf(stderr, "读取 %s 失败: %v\n", f, err)
			exitCode = 1
			continue
		}

		// 快速判断是否包含 test.run，没有就跳过
		if !strings.Contains(string(src), "test.run") && !strings.Contains(string(src), "test.skip") {
			continue
		}

		fmt.Fprintf(stdout, "\n%s\n", f)

		results := runTestFile(string(src), filepath.Dir(f), stdout, stderr)
		if results == nil {
			exitCode = 1
			continue
		}

		if len(results) == 0 {
			fmt.Fprintln(stdout, "  没有找到测试用例")
			continue
		}

		interpreter.ReportTests(stdout, results)

		for _, r := range results {
			switch {
			case r.Skipped:
				totalSkipped++
			case r.Passed:
				totalPassed++
			default:
				totalFailed++
			}
		}
	}

	fmt.Fprintln(stdout)
	if totalPassed+totalFailed+totalSkipped == 0 {
		fmt.Fprintln(stdout, "没有运行任何测试")
		return exitCode
	}

	if totalFailed > 0 {
		fmt.Fprintf(stdout, "总计：%d 通过，%d 失败", totalPassed, totalFailed)
		if totalSkipped > 0 {
			fmt.Fprintf(stdout, "，%d 跳过", totalSkipped)
		}
		fmt.Fprintln(stdout)
		return 1
	}

	fmt.Fprintf(stdout, "总计：%d 通过", totalPassed)
	if totalSkipped > 0 {
		fmt.Fprintf(stdout, "，%d 跳过", totalSkipped)
	}
	fmt.Fprintln(stdout, " ✓")
	return exitCode
}

// runTestFile 执行一个文件里的测试，返回结果
func runTestFile(src, dir string, stdout, stderr io.Writer) []interpreter.TestResult {
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		for _, e := range p.Errors() {
			fmt.Fprintf(stderr, "  解析错误: %s\n", e)
		}
		return nil
	}

	finish := interpreter.StartTestRun(stdout)

	env := object.NewEnvironment()
	env.ImportDir = dir

	// 测试期间把 print 输出留住，避免和测试结果混在一起
	oldOut := interpreter.SetOutput(io.Discard)
	res := interpreter.Eval(prog, env)
	interpreter.SetOutput(oldOut)

	if res != nil && res.Type() == object.ERROR_OBJ {
		fmt.Fprintf(stderr, "  运行错误: %s\n", res.Inspect())
		finish()
		return nil
	}

	return finish()
}
