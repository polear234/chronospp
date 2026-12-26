//go:build !js

package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"

	"chronospp/interpreter"
	"chronospp/lexer"
	"chronospp/object"
	"chronospp/parser"
	"chronospp/repl"
)

// version 由 ldflags 在编译期注入（-X main.version=...），必须是 var 不能是 const
var version = "2.5.1"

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

func main() {
	// GC 调优：解释器会创建大量短命对象（每轮循环的变量环境、整数等），
	// 默认 GOGC=100 太激进，GC 占用 20-30% 的时间。
	// 调到 200 让堆稍大、GC 更少，兼顾速度与内存。
	// 用户显式设置 GOGC 环境变量时尊重用户选择。
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(200)
	}

	// 被 chpp build 编译过的程序：直接执行内嵌脚本
	if script, ok := selfPayload(); ok {
		os.Exit(runEmbedded(script))
	}
	ensureChmm(os.Stderr)
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run 返回进程退出码
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// 无参数：默认启动 REPL
	if len(args) == 0 {
		repl.Start(stdin, stdout)
		return 0
	}

	switch args[0] {
	case "run", "-run", "--run":
		return cmdRun(args[1:], stdin, stdout, stderr)

	case "build", "-build", "--build":
		return cmdBuild(args[1:], stdout, stderr)

	case "sol", "-sol", "--sol", "sln", "-sln", "--sln", "msbuild", "-msbuild", "--msbuild":
		return cmdBuildSLN(args[1:], stdout, stderr)

	case "install", "-install", "--install":
		return cmdInstall(args[1:], stdout, stderr)

	case "uninstall", "-uninstall", "--uninstall":
		return cmdUninstall(args[1:], stdout, stderr)

	case "packages", "list", "-packages", "--packages":
		return cmdPackages(args[1:], stdout, stderr)

	case "search", "-search", "--search":
		return cmdSearch(args[1:], stdout, stderr)

	case "info", "show", "-info", "--info":
		return cmdInfo(args[1:], stdout, stderr)

	case "freeze", "-freeze", "--freeze":
		return cmdFreeze(args[1:], stdout, stderr)

	case "pack", "-pack", "--pack":
		return cmdPack(args[1:], stdout, stderr)

	case "upgrade", "-upgrade", "--upgrade":
		return cmdUpgrade(args[1:], stdout, stderr)

	case "serve", "-serve", "--serve":
		return cmdServe(args[1:], stdout, stderr)

	case "impact", "-impact", "--impact":
		return cmdImpact(args[1:], stdout, stderr)

	case "record", "-record", "--record":
		return cmdRecord(args[1:], stdin, stdout, stderr)

	case "replay", "-replay", "--replay":
		return cmdReplay(args[1:], stdin, stdout, stderr)

	case "migrate", "-migrate", "--migrate":
		return cmdMigrate(args[1:], stdout, stderr)

	case "deps", "-deps", "--deps":
		return cmdDeps(args[1:], stdout, stderr)

	case "explain", "-explain", "--explain":
		return cmdExplain(args[1:], stdout, stderr)

	case "diff", "-diff", "--diff":
		return cmdDiff(args[1:], stdout, stderr)

	case "watch", "-watch", "--watch":
		return cmdWatch(args[1:], stdin, stdout, stderr)

	case "stats", "-stats", "--stats":
		return cmdStats(args[1:], stdout, stderr)

	case "test", "-test", "--test":
		return cmdTest(args[1:], stdout, stderr)

	case "lint", "-lint", "--lint":
		return cmdLint(args[1:], stdout, stderr)

	case "fmt", "-fmt", "--fmt":
		return cmdFmt(args[1:], stdout, stderr)

	case "doc", "-doc", "--doc":
		return cmdDoc(args[1:], stdout, stderr)

	case "bench", "-bench", "--bench":
		return cmdBench(args[1:], stdout, stderr)

	case "check-upgrade", "-check-upgrade", "--check-upgrade":
		return cmdCheckUpgrade(args[1:], stdout, stderr)

	case "pack-standalone", "-pack-standalone", "--pack-standalone":
		return cmdPackStandalone(args[1:], stdout, stderr)

	case "aot", "-aot", "--aot":
		return cmdAOT(args[1:], stdout, stderr)

	case "cbe", "-cbe", "--cbe", "backend", "-backend", "--backend":
		return cmdCBE(args[1:], stdout, stderr)

	case "unpack", "-unpack", "--unpack":
		return cmdUnpack(args[1:], stdout, stderr)

	case "repl", "-repl", "--repl":
		return cmdRepl(args[1:], stdin, stdout, stderr)

	case "version", "-v", "-version", "--version":
		fmt.Fprintf(stdout, "Chronospp %s\n", version)
		return 0

	case "help", "-h", "-help", "--help":
		printUsage(stdout)
		return 0

	default:
		// 兼容旧用法：chronos foo.px 直接运行（视为 run 的简写）
		if isScriptArg(args[0]) {
			return cmdRun(args, stdin, stdout, stderr)
		}
		fmt.Fprintf(stderr, "unknown command: %s\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func cmdRun(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	debugFlag := fs.Bool("debug", false, "调试模式：命令行断点/单步")
	breakFlag := fs.String("break", "", "调试时先设断点，如 -break 5,12,20")
	profileFlag := fs.Bool("profile", false, "性能剖析：输出函数耗时报告")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: chpp run [options] <file.chpp>")
		fmt.Fprintln(stderr, "       chpp     -run <file.chpp>")
		fmt.Fprintln(stderr, "\nOptions:")
		fs.PrintDefaults()
		fmt.Fprintln(stderr, "\n调试: chpp run --debug script.chpp")
		fmt.Fprintln(stderr, "剖析: chpp run --profile script.chpp")
		fmt.Fprintln(stderr, "      chpp run --debug --break 5,12 script.chpp")
	}
	_ = fs.Parse(args)

	files := fs.Args()
	if len(files) == 0 {
		fmt.Fprintln(stderr, "error: no input file (use 'chpp run file.chpp', or '-' to read from stdin)")
		return 2
	}

	// 性能剖析
	var profRestore func()
	if *profileFlag {
		profRestore = interpreter.EnableProfiler()
		defer profRestore()
	}

	exitCode := 0
	for _, file := range files {
		if file == "-" {
			if err := runReader(stdin, stdout); err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				exitCode = 1
			}
			continue
		}
		var err error
		if *debugFlag {
			err = runFileDebug(file, stdin, stdout, stderr, *breakFlag)
		} else {
			err = runFile(file, stdout)
		}
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			exitCode = 1
		}
	}

	if *profileFlag {
		interpreter.ProfileReport(stdout)
	}
	return exitCode
}

// isScriptFile 判断文件名是否以受支持的脚本后缀结尾（.chpp 新后缀，.chpp/.px 兼容旧版）
func isScriptFile(name string) bool {
	return strings.HasSuffix(name, ".chpp") || strings.HasSuffix(name, ".chpp") || strings.HasSuffix(name, ".px")
}

// isScriptArg 判断参数是否像脚本路径（含脚本后缀或路径分隔符）
func isScriptArg(arg string) bool {
	if isScriptFile(arg) {
		return true
	}
	for _, r := range arg {
		if r == '/' || r == '\\' || r == '.' {
			return true
		}
	}
	return false
}

func printUsage(w io.Writer) {
	// 文字来自 i18n.go，按 CHPP_LANG / 系统语言自动选中文或英文。
	// 命令名、参数、代码示例里的标识符一律不翻译。
	fmt.Fprintf(w, T("usage.title")+"\n\n", version)

	fmt.Fprintf(w, "%s\n", T("usage.section.basic"))
	fmt.Fprintf(w, "  chpp                              %s\n", T("usage.repl"))
	fmt.Fprintf(w, "  chpp run <file.chpp>              %s\n", T("usage.run"))
	fmt.Fprintf(w, "  chpp run -                        %s\n", T("usage.stdin"))
	fmt.Fprintf(w, "  chpp build <file.chpp>            %s\n", T("usage.build"))
	fmt.Fprintf(w, "  chpp build <f.chpp> -p <path>     %s\n", T("usage.buildp"))
	fmt.Fprintf(w, "  chpp build <file.chpp> -o <name>  %s\n", T("usage.buildo"))
	fmt.Fprintf(w, "  chpp build <file.sol>             %s\n", "Build a Chronos .sol solution (.chproj) with chpp (g++/clang++)")
	fmt.Fprintf(w, "  chpp sol <file.sol>               %s\n", "Same as `chpp build <file.sol>`")
	fmt.Fprintf(w, "  chpp aot <file.chpp> [-o <out>]   %s\n", T("usage.aot"))
	fmt.Fprintf(w, "  chpp cbe <file.chpp> [-o <out>]   %s\n", T("usage.cbe"))
	fmt.Fprintf(w, "  chpp serve [dir] [-p port]        %s\n", T("usage.serve"))
	fmt.Fprintf(w, "  chpp upgrade [--check]            %s\n", T("usage.upgrade"))

	fmt.Fprintf(w, "\n%s\n", T("usage.section.eng"))
	fmt.Fprintf(w, "  chpp impact <file:line>           %s\n", T("usage.impact"))
	fmt.Fprintf(w, "  chpp record <file.chpp>           %s\n", T("usage.record"))
	fmt.Fprintf(w, "  chpp replay <file.chpprec>        %s\n", T("usage.replay"))
	fmt.Fprintf(w, "  chpp run --profile <file.chpp>    %s\n", T("usage.profile"))
	fmt.Fprintf(w, "  chpp migrate --check <file.sql>   %s\n", T("usage.migrate"))
	fmt.Fprintf(w, "  chpp deps --health                %s\n", T("usage.deps"))
	fmt.Fprintf(w, "  chpp explain <file.chpp>          %s\n", T("usage.explain"))
	fmt.Fprintf(w, "  chpp diff <old> <new>             %s\n", T("usage.diff"))
	fmt.Fprintf(w, "  chpp watch <file.chpp>            %s\n", T("usage.watch"))
	fmt.Fprintf(w, "  chpp stats <dir>                  %s\n", T("usage.stats"))

	fmt.Fprintf(w, "\n%s\n", T("usage.section.dev"))
	fmt.Fprintf(w, "  chpp test <file|dir>              %s\n", T("usage.test"))
	fmt.Fprintf(w, "  chpp lint <file|dir>              %s\n", T("usage.lint"))
	fmt.Fprintf(w, "  chpp fmt <file|dir> [-w]          %s\n", T("usage.fmt"))
	fmt.Fprintf(w, "  chpp doc <file|dir>               %s\n", T("usage.doc"))
	fmt.Fprintf(w, "  chpp bench <a> <b> [-n N]         %s\n", T("usage.bench"))
	fmt.Fprintf(w, "  chpp check-upgrade <dir>          %s\n", T("usage.checkupg"))
	fmt.Fprintf(w, "  chpp pack-standalone <f> [-o]     %s\n", T("usage.packstand"))
	fmt.Fprintf(w, "  chpp unpack <binary> [-o]         %s\n", T("usage.unpack"))

	fmt.Fprintf(w, "\n%s\n", T("usage.section.pkg"))
	fmt.Fprintf(w, "  chpp install <pkg.chm | name>     %s\n", T("usage.install"))
	fmt.Fprintf(w, "  chpp uninstall <name>             %s\n", T("usage.uninstall"))
	fmt.Fprintf(w, "  chpp list                         %s\n", T("usage.list"))
	fmt.Fprintf(w, "  chpp search [keyword]             %s\n", T("usage.search"))
	fmt.Fprintf(w, "  chpp info <name>                  %s\n", T("usage.info"))
	fmt.Fprintf(w, "  chpp freeze                       %s\n", T("usage.freeze"))
	fmt.Fprintf(w, "  chpp pack <dir> [-o out.chm]      %s\n", T("usage.pack"))

	fmt.Fprintf(w, "\n  chpp version                      %s\n", T("usage.version"))
	fmt.Fprintf(w, "  chpp help                         %s\n", T("usage.help"))

	fmt.Fprintf(w, "\n%s\n", T("usage.section.examples"))
	fmt.Fprintf(w, "  chpp\n")
	fmt.Fprintf(w, "  chpp run examples/hello.chpp\n")
	fmt.Fprintf(w, "  chpp build examples/hello.chpp             %s\n", T("usage.example.build"))
	fmt.Fprintf(w, "  chpp build app.chpp -p /usr/local/bin/app  %s\n", T("usage.example.buildp"))
	fmt.Fprintf(w, "  chpp build app.chpp -p dist/               %s\n", T("usage.example.buildpd"))
	fmt.Fprintf(w, "  chpp build app.chpp -o /usr/local/bin/app\n")
	fmt.Fprintf(w, "  chpp serve ./public -p 8080               %s\n", T("usage.example.serve"))
	fmt.Fprintf(w, "  chpp install json                         %s\n", T("usage.example.install"))
	fmt.Fprintf(w, "  chpp search                               %s\n", T("usage.example.search"))
	fmt.Fprintf(w, "  chpp impact parser/parser.go:125          %s\n", T("usage.example.impact"))
	fmt.Fprintf(w, "  chpp run --profile app.chpp               %s\n", T("usage.example.profile"))
	fmt.Fprintf(w, "  chpp record app.chpp                      %s\n", T("usage.example.record"))
	fmt.Fprintf(w, "  chpp migrate --check 001.sql              %s\n", T("usage.example.migrate"))
	fmt.Fprintf(w, "  chpp deps --health                        %s\n", T("usage.example.deps"))
	fmt.Fprintf(w, "  chpp explain app.chpp                     %s\n", T("usage.example.explain"))
	fmt.Fprintf(w, "  chpp diff v1/app.chpp v2/app.chpp         %s\n", T("usage.example.diff"))
	fmt.Fprintf(w, "  chpp watch app.chpp                       %s\n", T("usage.example.watch"))
	fmt.Fprintf(w, "  chpp stats examples/                      %s\n", T("usage.example.stats"))
	fmt.Fprintf(w, "  chpp test src/                            %s\n", T("usage.example.test"))
	fmt.Fprintf(w, "  chpp lint src/                            %s\n", T("usage.example.lint"))
	fmt.Fprintf(w, "  chpp fmt src/ -w                          %s\n", T("usage.example.fmt"))
	fmt.Fprintf(w, "  chpp doc src/ > API.md                    %s\n", T("usage.example.doc"))
	fmt.Fprintf(w, "  chpp bench a.chpp b.chpp                  %s\n", T("usage.example.bench"))
	fmt.Fprintf(w, "  chpp pack-standalone app.chpp -o app      %s\n", T("usage.example.pack"))
	fmt.Fprintf(w, "  echo 'print(\"hi\")' | chpp run -\n")
}

func runFile(path string, out io.Writer) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read file %s: %w", path, err)
	}
	// 注入脚本所在目录，供 import 相对路径解析
	return runSource(string(src), out, filepath.Dir(path))
}

// runFileDebug 在调试模式下运行脚本：命令行断点/单步界面
func runFileDebug(path string, stdin io.Reader, stdout, stderr io.Writer, breaks string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read file %s: %w", path, err)
	}

	l := lexer.New(string(src))
	p := parser.New(l)
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		for _, e := range p.Errors() {
			fmt.Fprintf(stderr, "Parse error: %s\n", e)
		}
		return fmt.Errorf("parse failed with %d error(s)", len(p.Errors()))
	}

	dbg := interpreter.NewDebugger()
	dbg.In = stdin
	dbg.Out = stdout

	// 命令行指定的断点：-break 5,12,20
	if breaks != "" {
		for _, part := range strings.Split(breaks, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n > 0 {
				dbg.SetBreakpoint(n)
			}
		}
	}
	dbg.SetStep(interpreter.StepInto) // 调试模式默认单步，方便逐行看

	fmt.Fprintf(stdout, "调试 %s（输入 h 查看命令，c 继续执行）\n\n", filepath.Base(path))

	interpreter.AttachDebugger(dbg)
	defer interpreter.DetachDebugger()

	env := object.NewEnvironment()
	env.ImportDir = filepath.Dir(path)
	object.AcquireGIL()
	result := interpreter.Eval(program, env)
	object.ReleaseGIL()
	if result != nil && result.Type() == object.ERROR_OBJ {
		if dbg.Stopped() {
			fmt.Fprintln(stdout, "\n调试已中止")
			return nil
		}
		return fmt.Errorf("%s", result.Inspect())
	}
	return nil
}

func runReader(r io.Reader, out io.Writer) error {
	src, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}
	// stdin 模式：import 相对当前工作目录
	return runSource(string(src), out, ".")
}

func runSource(src string, out io.Writer, importDirs ...string) error {
	l := lexer.New(src)
	p := parser.New(l)
	program := p.ParseProgram()

	if len(p.Errors()) > 0 {
		for _, e := range p.Errors() {
			fmt.Fprintf(out, "Parse error: %s\n", e)
		}
		return fmt.Errorf("parse failed with %d error(s)", len(p.Errors()))
	}

	env := object.NewEnvironment()
	if len(importDirs) > 0 && importDirs[0] != "" {
		env.ImportDir = importDirs[0]
	}
	object.AcquireGIL()
	result := interpreter.Eval(program, env)
	object.ReleaseGIL()
	if result != nil && result.Type() == object.ERROR_OBJ {
		fmt.Fprintf(out, "%s\n", result.Inspect())
		return fmt.Errorf("runtime error")
	}
	return nil
}

// cmdRepl 启动 REPL，支持 --save 保存会话
func cmdRepl(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	savePath := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--save", "-s":
			if i+1 < len(args) {
				savePath = args[i+1]
				i++
			}
		case "-h", "--help":
			fmt.Fprintln(stdout, `用法: chpp repl [--save 文件.chpp]

启动交互式 REPL。

选项：
  --save <文件>   把会话记录保存到文件（输入 save 命令时写入）

会话里的命令：
  save      保存当前会话
  history   查看历史
  clear     清空环境
  exit      退出`)
			return 0
		}
	}
	repl.StartWithSave(stdin, stdout, savePath)
	return 0
}
