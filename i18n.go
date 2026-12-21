package main

// i18n.go —— chpp 命令行界面多国语言
//
// 设计原则：
//   1. 只翻译「给人看的文字」，不动命令名、参数、代码示例里的标识符。
//   2. 语言按以下优先级决定：
//        - 环境变量 CHPP_LANG（zh / en，可带地区后缀如 zh_CN）
//        - 系统语言（Windows 读 LANG 的等价物；其它平台读 LANG / LC_ALL）
//        - 兜底 en
//   3. 翻译表集中在这里，加语言只需加一个 map。
//
// 注意：错误信息里带 %w / %s 占位符的**不**在这里翻，
// 那些由调用点用 fmt.Errorf 拼，避免格式串对不上。

import (
	"os"
	"runtime"
	"strings"
)

// Lang 当前语言代码："zh" 或 "en"
var Lang = detectLang()

// detectLang 按优先级探测语言。
func detectLang() string {
	// 1. 显式指定
	for _, k := range []string{"CHPP_LANG", "LANG", "LC_ALL", "LC_MESSAGES"} {
		if v := os.Getenv(k); v != "" {
			if l := normLang(v); l != "" {
				return l
			}
		}
	}
	// 2. Windows 上 LANG 常常没有，看系统区域
	if runtime.GOOS == "windows" {
		if l := normLang(os.Getenv("USERLANGUAGE")); l != "" {
			return l
		}
		// GetUserDefaultUILanguage 的值形如 "zh-CN"
		if l := normLang(os.Getenv("ChronosppLang")); l != "" {
			return l
		}
	}
	return "en"
}

// normLang 把 "zh_CN.UTF-8" / "zh-CN" / "en_US" 之类规整成 "zh" / "en"。
// 认不出的返回空串，交给下一级判断。
func normLang(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "c" || s == "posix" {
		return ""
	}
	// 去掉编码后缀和地区
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexAny(s, "_-"); i >= 0 {
		s = s[:i]
	}
	switch s {
	case "zh", "cn", "chinese", "chs", "cht":
		return "zh"
	case "en", "english":
		return "en"
	}
	return ""
}

// T 取一条翻译。key 不存在时返回 fallback（一般为英文原文）。
func T(key string) string {
	if m, ok := translations[Lang]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	if v, ok := translations["en"][key]; ok {
		return v
	}
	return key
}

var translations = map[string]map[string]string{
	"zh": {
		"usage.title": "Chronospp %s —— 一门轻量脚本语言",

		"usage.section.basic":    "用法：",
		"usage.section.eng":      "工程化：",
		"usage.section.dev":      "开发：",
		"usage.section.pkg":      "包管理：",
		"usage.section.examples": "示例：",

		"usage.repl":    "启动交互式 REPL",
		"usage.run":     "运行脚本文件",
		"usage.stdin":   "从标准输入读取源码并运行",
		"usage.build":   "编译成独立可执行文件",
		"usage.buildp":  "编译到指定路径（文件或目录）",
		"usage.buildo":  "编译并指定输出名",
		"usage.aot":     "AOT 转译为 Go 并编译成原生程序（子集，实验性）",
		"usage.cbe":     "实验性自研 C 后端：typed IR → C → 原生程序（Windows 内置 TinyCC；不需要 Go 工具链）",
		"usage.serve":   "把目录作为静态网站提供 HTTP 服务",
		"usage.upgrade": "升级到最新版本",

		"usage.impact":   "分析改动影响（调用方 + 测试）",
		"usage.record":   "录制一次运行（可确定性回放）",
		"usage.replay":   "回放已录制的运行",
		"usage.profile":  "按函数统计耗时",
		"usage.migrate":  "检查 SQL 迁移风险",
		"usage.deps":     "依赖健康度报告",
		"usage.explain":  "把脚本讲成人话",
		"usage.diff":     "两个版本的语义差异",
		"usage.watch":    "文件变化时自动重跑",
		"usage.stats":    "代码统计与复杂度",

		"usage.test":      "运行测试（import \"test\"）",
		"usage.lint":      "静态检查",
		"usage.fmt":       "格式化代码",
		"usage.doc":       "从 /// 注释生成 API 文档",
		"usage.bench":     "性能基准 / 对比",
		"usage.checkupg":  "检查升级兼容性",
		"usage.packstand": "把脚本和依赖打包成一个文件",
		"usage.unpack":    "从编译产物还原源码",

		"usage.install":   "安装一个包",
		"usage.uninstall": "卸载已安装的包",
		"usage.list":      "列出已安装的包",
		"usage.search":    "搜索可用的包",
		"usage.info":      "查看包详情",
		"usage.freeze":    "列出已安装版本",
		"usage.pack":      "把目录打成 .chm 包",

		"usage.version": "打印版本号",
		"usage.help":    "显示本帮助",

		"usage.example.build":    "# 产出 ./hello 可执行文件",
		"usage.example.buildp":   "# 编译到指定路径",
		"usage.example.buildpd":  "# 编译到指定目录",
		"usage.example.serve":    "# 静态网站服务器",
		"usage.example.install":  "# 装第三方包",
		"usage.example.search":   "# 看看有哪些包",
		"usage.example.impact":   "# 改动会影响哪些地方",
		"usage.example.profile":  "# 性能剖析",
		"usage.example.record":   "# 录制运行以便复现 bug",
		"usage.example.migrate":  "# 数据库迁移风险检查",
		"usage.example.deps":     "# 依赖健康度",
		"usage.example.explain":  "# 把代码翻译成人话",
		"usage.example.diff":     "# 两个版本语义对比",
		"usage.example.watch":    "# 保存即执行",
		"usage.example.stats":    "# 代码统计",
		"usage.example.test":     "# 跑测试",
		"usage.example.lint":     "# 静态检查",
		"usage.example.fmt":      "# 格式化",
		"usage.example.doc":      "# 生成文档",
		"usage.example.bench":    "# 性能对比",
		"usage.example.pack":     "# 打包单文件",

		"run.usage":       "用法: chpp run [选项] <文件.chpp>",
		"run.options":     "\n选项:",
		"run.debug.hint":  "\n调试: chpp run --debug script.chpp",
		"run.profile.hint": "剖析: chpp run --profile script.chpp",
		"run.break.hint":  "      chpp run --debug --break 5,12 script.chpp",
		"run.noinput":     "错误: 没有输入文件（用 'chpp run 文件.chpp'，或 '-' 从标准输入读）",

		"repl.usage": "用法: chpp repl [--save 文件.chpp]",
		"repl.help":  "  --save <文件>   退出时把会话保存成脚本\n  --no-save       不保存",

		"debug.start": "调试 %s（输入 h 查看命令，c 继续执行）",
		"debug.abort": "\n调试已中止",

		"err.unknowncmd": "未知命令: %s\n\n",
		"err.prefix":     "错误: %v\n",
	},

	"en": {
		"usage.title": "Chronospp %s — a lightweight scripting language",

		"usage.section.basic":    "Usage:",
		"usage.section.eng":      "Engineering:",
		"usage.section.dev":      "Development:",
		"usage.section.pkg":      "Packages:",
		"usage.section.examples": "Examples:",

		"usage.repl":    "Start the interactive REPL",
		"usage.run":     "Run a script file",
		"usage.stdin":   "Read and run source from stdin",
		"usage.build":   "Compile into a standalone executable",
		"usage.buildp":  "Compile to a given path (file or dir)",
		"usage.buildo":  "Compile with a custom output name",
		"usage.aot":     "AOT-transpile to Go and build a native binary (subset, experimental)",
		"usage.cbe":     "Experimental self-developed C backend: typed IR -> C -> native (bundled TinyCC on Windows; no Go toolchain)",
		"usage.serve":   "Serve a directory over HTTP",
		"usage.upgrade": "Update to the latest release",

		"usage.impact":   "Analyze change impact (callers + tests)",
		"usage.record":   "Record a run (deterministic replay)",
		"usage.replay":   "Replay a recorded run",
		"usage.profile":  "Profile function timings",
		"usage.migrate":  "Check SQL migration risks",
		"usage.deps":     "Dependency health report",
		"usage.explain":  "Explain what the script does",
		"usage.diff":     "Semantic diff between two versions",
		"usage.watch":    "Re-run on file changes",
		"usage.stats":    "Code statistics & complexity",

		"usage.test":      "Run tests (import \"test\")",
		"usage.lint":      "Static checks",
		"usage.fmt":       "Format code",
		"usage.doc":       "Generate API docs from /// comments",
		"usage.bench":     "Benchmark / compare",
		"usage.checkupg":  "Check upgrade compatibility",
		"usage.packstand": "Bundle script + deps into one file",
		"usage.unpack":    "Restore source from a build output",

		"usage.install":   "Install a package",
		"usage.uninstall": "Remove an installed package",
		"usage.list":      "List installed packages",
		"usage.search":    "Search available packages",
		"usage.info":      "Show package details",
		"usage.freeze":    "List installed versions",
		"usage.pack":      "Build a .chm from a directory",

		"usage.version": "Print version",
		"usage.help":    "Show this help",

		"usage.example.build":   "# produces ./hello",
		"usage.example.buildp":  "# compile to a given path",
		"usage.example.buildpd": "# compile into a directory",
		"usage.example.serve":   "# static site server",
		"usage.example.install": "# install a third-party package",
		"usage.example.search":  "# see what's available",
		"usage.example.impact":  "# what does this change affect",
		"usage.example.profile": "# profile timings",
		"usage.example.record":  "# record a run to reproduce a bug",
		"usage.example.migrate": "# SQL migration risk check",
		"usage.example.deps":    "# dependency health",
		"usage.example.explain": "# turn code into plain words",
		"usage.example.diff":    "# semantic diff of two versions",
		"usage.example.watch":   "# run on save",
		"usage.example.stats":   "# code statistics",
		"usage.example.test":    "# run tests",
		"usage.example.lint":    "# static checks",
		"usage.example.fmt":     "# format",
		"usage.example.doc":     "# generate docs",
		"usage.example.bench":   "# benchmark",
		"usage.example.pack":    "# bundle into one file",

		"run.usage":        "Usage: chpp run [options] <file.chpp>",
		"run.options":      "\nOptions:",
		"run.debug.hint":   "\nDebug: chpp run --debug script.chpp",
		"run.profile.hint": "Profile: chpp run --profile script.chpp",
		"run.break.hint":   "         chpp run --debug --break 5,12 script.chpp",
		"run.noinput":      "error: no input file (use 'chpp run file.chpp', or '-' to read from stdin)",

		"repl.usage": "Usage: chpp repl [--save file.chpp]",
		"repl.help":  "  --save <file>   save the session as a script on exit\n  --no-save       do not save",

		"debug.start": "Debugging %s (type h for commands, c to continue)",
		"debug.abort": "\ndebug aborted",

		"err.unknowncmd": "unknown command: %s\n\n",
		"err.prefix":     "error: %v\n",
	},
}
