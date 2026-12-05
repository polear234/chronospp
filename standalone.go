//go:build !js

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

)

// standAloneBundle 打包进可执行文件的完整内容
type standAloneBundle struct {
	Main   string            `json:"main"`   // 主脚本
	Files  map[string]string `json:"files"`  // 相对路径 → 内容
	Entry  string            `json:"entry"`  // 入口路径（给解释器做 import 解析）
	Version string           `json:"version"`
}

// cmdPackStandalone 把脚本及其依赖打包成单文件可执行程序
func cmdPackStandalone(args []string, stdout, stderr io.Writer) int {
	var outPath, srcPath string
	plain := false

	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-o" || a == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: -o 需要跟输出文件名")
				return 2
			}
			i++
			outPath = args[i]
		case strings.HasPrefix(a, "-o="):
			outPath = strings.TrimPrefix(a, "-o=")
		case strings.HasPrefix(a, "--output="):
			outPath = strings.TrimPrefix(a, "--output=")
		case a == "--plain" || a == "-p":
			plain = true
		case a == "-h" || a == "--help":
			fmt.Fprintln(stdout, `用法: chpp pack-standalone <file.chpp> [-o 输出名] [--plain]

把脚本、它 import 的所有本地文件、以及解释器本身打成一个可执行文件。
目标机器不需要装 chpp，也不需要带依赖文件。

与 chpp build 的区别：
  build            只嵌主脚本，import 的本地文件仍需存在
  pack-standalone  递归收集所有依赖，真正单文件

选项：
  -o, --output <名>   输出文件名（默认取脚本名）
  --plain, -p         不加密（默认 AES-256-CTR 混淆）`)
			return 0
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "error: 未知选项 %s\n", a)
			return 2
		default:
			if srcPath != "" {
				fmt.Fprintln(stderr, "error: 一次只能打包一个入口脚本")
				return 2
			}
			srcPath = a
		}
	}

	if srcPath == "" {
		fmt.Fprintln(stderr, "error: 缺少输入文件（用法: chpp pack-standalone <file.chpp>）")
		return 2
	}

	// 语法检查
	src, err := os.ReadFile(srcPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: 读取 %s 失败: %v\n", srcPath, err)
		return 1
	}
	if perrs := parseErrors(string(src)); len(perrs) > 0 {
		for _, e := range perrs {
			fmt.Fprintf(stderr, "语法错误: %s\n", e)
		}
		fmt.Fprintf(stderr, "error: %s 存在 %d 处语法错误，已中止\n", srcPath, len(perrs))
		return 1
	}

	baseDir := filepath.Dir(srcPath)
	bundle := &standAloneBundle{
		Main:    string(src),
		Files:   make(map[string]string),
		Entry:   ".",
		Version: version,
	}

	// 递归收集本地 import
	visited := make(map[string]bool)
	collectDeps(string(src), baseDir, bundle, visited, stderr)

	// 序列化
	var payload []byte
	jsonData, err := json.Marshal(bundle)
	if err != nil {
		fmt.Fprintf(stderr, "error: 序列化失败: %v\n", err)
		return 1
	}

	magic := magicPlainBundle
	if !plain {
		payload, err = encryptPayload(jsonData)
		if err != nil {
			fmt.Fprintf(stderr, "error: 加密失败: %v\n", err)
			return 1
		}
		magic = magicEncBundle
	} else {
		payload = jsonData
	}

	// 读自身
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintf(stderr, "error: 无法定位自身: %v\n", err)
		return 1
	}
	bin, err := os.ReadFile(self)
	if err != nil {
		fmt.Fprintf(stderr, "error: 读取自身失败: %v\n", err)
		return 1
	}
	base, _, _, _ := splitPayload(bin)
	// 同时剥掉可能存在的旧 bundle
	base = stripBundlePayload(base)

	if outPath == "" {
		outPath = strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
		if outPath == "" {
			outPath = "a.out"
		}
		if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(outPath), ".exe") {
			outPath += ".exe"
		}
	}

	var buf bytes.Buffer
	buf.Write(base)
	buf.Write(payload)
	var sizeBuf [sizeLen]byte
	binary.LittleEndian.PutUint64(sizeBuf[:], uint64(len(payload)))
	buf.Write(sizeBuf[:])
	buf.Write(magic)

	if err := os.WriteFile(outPath, buf.Bytes(), 0o755); err != nil {
		fmt.Fprintf(stderr, "error: 写出失败: %v\n", err)
		return 1
	}
	_ = os.Chmod(outPath, 0o755)

	fmt.Fprintf(stdout, "✓ 已打包: %s\n", outPath)
	fmt.Fprintf(stdout, "  入口:   %s\n", srcPath)
	fmt.Fprintf(stdout, "  依赖:   %d 个文件\n", len(bundle.Files))
	for name := range bundle.Files {
		fmt.Fprintf(stdout, "          %s\n", name)
	}
	mode := "加密混淆 (AES-256-CTR)"
	if plain {
		mode = "明文"
	}
	fmt.Fprintf(stdout, "  模式:   %s\n", mode)
	fmt.Fprintf(stdout, "  产物:   %d 字节\n", buf.Len())
	fmt.Fprintf(stdout, "  运行:   ./%s\n", filepath.Base(outPath))
	return 0
}

// collectDeps 递归收集 import 的本地文件
func collectDeps(src, baseDir string, bundle *standAloneBundle, visited map[string]bool, stderr io.Writer) {

	// 用 AST 遍历拿 import（简单起见按字符串扫描，兼容性更好）
	for _, line := range strings.Split(src, "\n") {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "import ") {
			continue
		}
		rest := strings.TrimPrefix(t, "import ")
		// import "xxx" 或 import "xxx" as y
		idx := strings.Index(rest, "\"")
		if idx < 0 {
			continue
		}
		rest = rest[idx+1:]
		idx = strings.Index(rest, "\"")
		if idx < 0 {
			continue
		}
		modPath := rest[:idx]

		// 内置模块跳过
		if isBuiltinModuleName(modPath) {
			continue
		}

		// 解析相对路径
		candidates := []string{
			filepath.Join(baseDir, modPath),
			filepath.Join(baseDir, modPath+".chpp"),
			filepath.Join(baseDir, modPath+".chr"),
			filepath.Join(baseDir, modPath+".px"),
			filepath.Join(baseDir, modPath, "index.chpp"),
			filepath.Join(baseDir, modPath, "index.chr"),
		}
		for _, c := range candidates {
			if visited[c] {
				break
			}
			data, err := os.ReadFile(c)
			if err != nil {
				continue
			}
			visited[c] = true
			rel, _ := filepath.Rel(filepath.Dir(baseDir), c)
			if rel == "" {
				rel = filepath.Base(c)
			}
			rel = filepath.ToSlash(rel)
			bundle.Files[rel] = string(data)
			// 递归
			collectDeps(string(data), filepath.Dir(c), bundle, visited, stderr)
			break
		}
	}
}

// isBuiltinModuleName 判断是否是内置模块
func isBuiltinModuleName(name string) bool {
	switch name {
	case "os", "math", "json", "fs", "crypto", "requests", "process",
		"ffi", "ui", "stream", "test", "server":
		return true
	}
	return false
}

// stripBundlePayload 剥掉可能存在的旧 standalone payload
func stripBundlePayload(bin []byte) []byte {
	if len(bin) < len(magicPlainBundle)+sizeLen {
		return bin
	}
	// 从尾部检查 magic
	for _, m := range [][]byte{magicEncBundle, magicPlainBundle} {
		if bytes.HasSuffix(bin, m) {
			// [base][payload][size][magic]
			sizeStart := len(bin) - len(m) - sizeLen
			if sizeStart < 0 {
				continue
			}
			size := binary.LittleEndian.Uint64(bin[sizeStart:])
			payloadStart := sizeStart - int(size)
			if payloadStart >= 0 {
				return bin[:payloadStart]
			}
		}
	}
	return bin
}
