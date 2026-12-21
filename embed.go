//go:build !js

package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"chronospp/lexer"
	"chronospp/parser"
)

// 可执行文件尾部布局（payload 区域 = base 之后全部内容）：
//
//	明文模式: [脚本源码][8 字节小端 payload 长度][16 字节 magic]
//	加密模式: [盐(16)][AES-256-CTR 密文][8 字节小端 payload 长度][16 字节 magic]
//
// 加密模式下源码在二进制里是密文，strings / hexdump 无法直接读出脚本内容。
var (
	magicPlain = []byte("CHRONOS_PAYLOAD_V1") // 18 字节：明文
	magicEnc   = []byte("CHRONOS_PAYLOAD_E1") // 18 字节：AES-CTR 加密
	// standalone 打包（含依赖）
	magicPlainBundle = []byte("CHRONOS_BUNDLE_V1!") // 18 字节：明文
	magicEncBundle   = []byte("CHRONOS_BUNDLE_E1!") // 18 字节：AES-CTR 加密
	// 加密且可还原（chpp build --can-unpack）
	magicKey = []byte("CHRONOS_PAYLOAD_K1") // 18 字节：可还原，需还原密钥
	// 加密但不可还原（默认）
	magicSeal = []byte("CHRONOS_PAYLOAD_S1") // 18 字节：已封存，不开放还原
)

const (
	magicLen  = 18
	sizeLen   = 8
	saltLen   = 16
	obfKeyLen = 40 // 混淆后的运行密钥长度
)

// payloadSecret 参与密钥派生。注意：它必须随二进制分发，
// 因此这层保护属于「混淆」而非「密码学安全」。
var payloadSecret = []byte("Chronospp::payload::v1::2026")

// keyObfSecret 用于混淆内嵌密钥。
//
// 这是混淆而非保护：产物必须能自解密运行，密钥就必然在二进制里。
// 目标是让 strings / hexdump / 简单扫描拿不到明文密钥，
// 而不是抵抗有针对性的逆向。
var keyObfSecret = []byte("Chronospp::keywrap::v2::2026::salt")

// obfuscateKey 把 32 字节密钥打散成 40 字节：
//
//	前 32 字节 = 按位置轮转后的密钥字节
//	后  8 字节 = 校验尾（防止单字节篡改后静默产出垃圾）
//
// 每一步都掺入位置索引，避免同样的字节被打散成同样的值。
func obfuscateKey(key []byte) []byte {
	h := sha256.Sum256(keyObfSecret)
	rot := int(h[0]) % 32
	out := make([]byte, 40)
	for i := 0; i < 32; i++ {
		k := key[(i+rot)%32]
		mask := h[(i*7+rot)%len(h)]
		out[i] = k ^ mask ^ byte(i*31)
	}
	// 校验尾：对打散结果做摘要，取前 8 字节
	sum := sha256.Sum256(out[:32])
	copy(out[32:], sum[:8])
	return out
}

// deobfuscateKey 还原被打散的密钥；校验尾不符时返回 nil。
func deobfuscateKey(obf []byte) []byte {
	if len(obf) < 40 {
		return nil
	}
	sum := sha256.Sum256(obf[:32])
	if subtle.ConstantTimeCompare(sum[:8], obf[32:40]) != 1 {
		return nil
	}
	h := sha256.Sum256(keyObfSecret)
	rot := int(h[0]) % 32
	out := make([]byte, 32)
	for i := 0; i < 32; i++ {
		mask := h[(i*7+rot)%len(h)]
		v := obf[i] ^ mask ^ byte(i*31)
		out[(i+rot)%32] = v
	}
	return out
}

// genRunKey 生成 32 字节随机运行密钥
func genRunKey() ([]byte, error) {
	rawKey := make([]byte, 32)
	if _, err := rand.Read(rawKey); err != nil {
		return nil, fmt.Errorf("生成随机密钥失败: %w", err)
	}
	return rawKey, nil
}

// deriveUserKey 由 32 字节原始密钥 + 盐派生 AES 密钥// deriveUserKey 由 32 字节原始密钥 + 盐派生 AES 密钥
func deriveUserKey(rawKey, salt []byte, purpose string) []byte {
	h := sha256.New()
	h.Write(rawKey)
	h.Write(salt)
	h.Write([]byte(purpose))
	return h.Sum(nil)
}

// encryptPayload 加密源码。
//
// 布局：[盐(16)][混淆的运行密钥(obfKeyLen)][校验标签(32)][密文]
//
//	运行密钥 —— 内嵌在产物里，供程序自解密运行
//	校验标签 —— 仅 canUnpack 时写入；unpack 用它验证还原密钥
//
// canUnpack=false（默认）：不写校验标签（填零），产物只能运行、不能还原。
// canUnpack=true：写入标签，持有还原密钥者可 unpack 取回源码。
func encryptPayload(src []byte, restoreKey string, canUnpack bool) ([]byte, error) {
	rawKey := make([]byte, 32)
	if _, err := rand.Read(rawKey); err != nil {
		return nil, fmt.Errorf("生成随机密钥失败: %w", err)
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("生成随机盐失败: %w", err)
	}

	aesKey := deriveUserKey(rawKey, salt, "key")
	iv := deriveUserKey(rawKey, salt, "iv")[:aes.BlockSize]

	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	ct := make([]byte, len(src))
	cipher.NewCTR(block, iv).XORKeyStream(ct, src)

	var tag []byte
	if canUnpack {
		tag = restoreTag(normalizeRestoreKey(restoreKey), salt, src)
	} else {
		// 封存：校验标签位填随机字节，不含任何可验证信息
		tag = make([]byte, 32)
		if _, err := rand.Read(tag); err != nil {
			return nil, err
		}
	}

	out := make([]byte, 0, saltLen+obfKeyLen+32+len(ct))
	out = append(out, salt...)
	out = append(out, obfuscateKey(rawKey)...)
	out = append(out, tag...)
	out = append(out, ct...)
	return out, nil
}

// restoreTag 计算还原校验标签
func restoreTag(userKey string, salt, plaintext []byte) []byte {
	sum := sha256.Sum256(plaintext)
	h := sha256.New()
	h.Write([]byte("Chronospp::restore::v2::"))
	h.Write([]byte(normalizeRestoreKey(userKey)))
	h.Write(salt)
	h.Write(sum[:])
	return h.Sum(nil)
}

// decryptPayloadWithKey 解密并校验还原密钥。
// 封存产物（无校验标签）会在这里被拒绝。
func decryptPayloadWithKey(blob []byte, userKey string, canUnpack bool) ([]byte, error) {
	if !canUnpack {
		return nil, errors.New("该产物已封存，不支持还原源码\n" +
			"       需要还原时，请在编译时加 --can-unpack")
	}
	if len(blob) < saltLen+obfKeyLen+32 {
		return nil, errors.New("payload 长度不足")
	}
	salt := blob[:saltLen]
	rawKey := deobfuscateKey(blob[saltLen : saltLen+obfKeyLen])
	if rawKey == nil {
		return nil, errors.New("内嵌密钥已损坏，无法解密")
	}
	tag := blob[saltLen+obfKeyLen : saltLen+obfKeyLen+32]
	ct := blob[saltLen+obfKeyLen+32:]

	aesKey := deriveUserKey(rawKey, salt, "key")
	iv := deriveUserKey(rawKey, salt, "iv")[:aes.BlockSize]

	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	pt := make([]byte, len(ct))
	cipher.NewCTR(block, iv).XORKeyStream(pt, ct)

	if subtle.ConstantTimeCompare(restoreTag(normalizeRestoreKey(userKey), salt, pt), tag) != 1 {
		return nil, errors.New("密钥不正确，无法还原源码")
	}
	return pt, nil
}

// decryptPayloadForKeyless 供程序自解密运行：跳过用户密钥校验。
func decryptPayloadForKeyless(blob []byte) ([]byte, error) {
	if len(blob) < saltLen+obfKeyLen+32 {
		return nil, errors.New("payload 长度不足")
	}
	salt := blob[:saltLen]
	rawKey := deobfuscateKey(blob[saltLen : saltLen+obfKeyLen])
	if rawKey == nil {
		return nil, errors.New("内嵌密钥已损坏，无法解密")
	}
	ct := blob[saltLen+obfKeyLen+32:]

	aesKey := deriveUserKey(rawKey, salt, "key")
	iv := deriveUserKey(rawKey, salt, "iv")[:aes.BlockSize]

	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	pt := make([]byte, len(ct))
	cipher.NewCTR(block, iv).XORKeyStream(pt, ct)
	return pt, nil
}

// deriveKey 由盐派生 32 字节 AES-256 密钥
func deriveKey(salt []byte) []byte {
	h := sha256.New()
	h.Write(payloadSecret)
	h.Write(salt)
	h.Write([]byte("key"))
	return h.Sum(nil)
}

// deriveIV 由盐派生 16 字节初始计数器
func deriveIV(salt []byte) []byte {
	h := sha256.New()
	h.Write(payloadSecret)
	h.Write(salt)
	h.Write([]byte("iv"))
	return h.Sum(nil)[:aes.BlockSize]
}

// legacyEncryptPayload 用内置固定密钥加密（兼容旧产物）
func legacyEncryptPayload(src []byte) ([]byte, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("生成随机盐失败: %w", err)
	}
	block, err := aes.NewCipher(deriveKey(salt))
	if err != nil {
		return nil, err
	}
	ct := make([]byte, len(src))
	cipher.NewCTR(block, deriveIV(salt)).XORKeyStream(ct, src)

	out := make([]byte, 0, saltLen+len(ct))
	out = append(out, salt...)
	out = append(out, ct...)
	return out, nil
}

// legacyDecryptPayload 用内置固定密钥解密（兼容旧产物）
func legacyDecryptPayload(blob []byte) ([]byte, error) {
	if len(blob) < saltLen {
		return nil, errors.New("payload 长度不足")
	}
	salt := blob[:saltLen]
	ct := blob[saltLen:]
	block, err := aes.NewCipher(deriveKey(salt))
	if err != nil {
		return nil, err
	}
	pt := make([]byte, len(ct))
	cipher.NewCTR(block, deriveIV(salt)).XORKeyStream(pt, ct)
	return pt, nil
}

// splitPayload 把二进制切成「解释器本体」和「payload」。
// encrypted 表示 payload 是否为密文；ok 表示是否确实带有 payload。
func splitPayload(bin []byte) (base, payload []byte, encrypted, ok bool) {
	if len(bin) < magicLen+sizeLen {
		return bin, nil, false, false
	}
	tail := bin[len(bin)-magicLen:]
	switch {
	case bytes.Equal(tail, magicPlain):
		encrypted = false
	case bytes.Equal(tail, magicEnc):
		encrypted = true
	case bytes.Equal(tail, magicKey), bytes.Equal(tail, magicSeal):
		encrypted = true
	default:
		return bin, nil, false, false
	}
	sizePos := len(bin) - magicLen - sizeLen
	n := binary.LittleEndian.Uint64(bin[sizePos : sizePos+sizeLen])
	if n == 0 || n > uint64(sizePos) {
		return bin, nil, false, false
	}
	start := sizePos - int(n)
	return bin[:start], bin[start:sizePos], encrypted, true
}

// selfPayload 读取当前可执行文件里嵌入的脚本（自动解密）。
func selfPayload() ([]byte, bool) {
	exe, err := os.Executable()
	if err != nil {
		return nil, false
	}
	bin, err := os.ReadFile(exe)
	if err != nil {
		return nil, false
	}

	// 优先检查 standalone bundle（含依赖）
	if script, deps, ok := splitBundlePayload(bin); ok {
		// 把依赖释放到可执行文件旁的临时目录，供 import 解析
		tmpDir, err := os.MkdirTemp("", "chpp-bundle-*")
		if err == nil {
			for rel, content := range deps {
				full := filepath.Join(tmpDir, filepath.FromSlash(rel))
				_ = os.MkdirAll(filepath.Dir(full), 0o755)
				_ = os.WriteFile(full, []byte(content), 0o644)
			}
			// 用环境变量告诉 runEmbedded 该去哪找依赖
			os.Setenv("CHPP_BUNDLE_DIR", tmpDir)
		}
		return script, true
	}

	_, payload, encrypted, ok := splitPayload(bin)
	if !ok {
		return nil, false
	}
	if !encrypted {
		return payload, true
	}
	// 新版加密产物（可还原 K1 / 已封存 S1）：用内嵌运行密钥自解密
	if bytes.HasSuffix(bin, magicKey) || bytes.HasSuffix(bin, magicSeal) {
		script, err := decryptPayloadForKeyless(payload)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: 内嵌脚本解密失败: %v\n", err)
			os.Exit(1)
		}
		return script, true
	}
	// 旧版产物：内置固定密钥
	script, err := legacyDecryptPayload(payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: 内嵌脚本解密失败: %v\n", err)
		os.Exit(1)
	}
	return script, true
}

// runEmbedded 执行编译进二进制的脚本。
// import 的相对路径基准为可执行文件所在目录。
func runEmbedded(script []byte) int {
	dir := "."
	if bundleDir := os.Getenv("CHPP_BUNDLE_DIR"); bundleDir != "" {
		dir = bundleDir
	} else if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	if err := runSource(string(script), os.Stdout, dir); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

// cmdBuild 实现 chpp build <file.chpp> [-o out] [--plain]：
// 把脚本嵌入解释器副本，产出一个独立可执行文件（默认加密混淆）。
func cmdBuild(args []string, stdout, stderr io.Writer) int {
	// 解决方案构建：chpp build <file.sol> ...（兼容 .sln）
	for _, a := range args {
		low := strings.ToLower(a)
		if strings.HasSuffix(low, ".sol") || strings.HasSuffix(low, ".sln") || strings.HasSuffix(low, ".slnx") {
			return cmdBuildSLN(args, stdout, stderr)
		}
	}
	var outPath, srcPath string
	var targetOS, targetArch string
	encrypt := true    // 默认开启混淆加密
	canUnpack := false // 默认封存，不支持还原

	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-p" || a == "--path":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: -p/--path 需要跟输出路径")
				return 2
			}
			i++
			outPath = args[i]
		case strings.HasPrefix(a, "-p="):
			outPath = strings.TrimPrefix(a, "-p=")
		case strings.HasPrefix(a, "--path="):
			outPath = strings.TrimPrefix(a, "--path=")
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
		case a == "--target" || a == "-t":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --target 需要跟目标平台（如 windows / linux / darwin）")
				return 2
			}
			i++
			targetOS = strings.ToLower(args[i])
			// 紧跟的架构名（可省略）
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				next := args[i+1]
				if isArchName(next) {
					i++
					targetArch = strings.ToLower(next)
				} else if looksLikeArch(next) {
					fmt.Fprintf(stderr, "error: 不支持的架构 %q（可选：amd64 / arm64）\n", next)
					return 2
				}
			}
		case strings.HasPrefix(a, "--target="):
			targetOS = strings.ToLower(strings.TrimPrefix(a, "--target="))
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") && isArchName(args[i+1]) {
				i++
				targetArch = strings.ToLower(args[i])
			}
		case a == "--can-unpack" || a == "--can_unpack":
			canUnpack = true
		case a == "--plain" || a == "--no-encrypt" || a == "-P":
			encrypt = false
		case a == "--encrypt" || a == "-e":
			encrypt = true
		case a == "-h" || a == "--help":
			fmt.Fprintln(stdout, `用法: chpp build <file.chpp> [-p 输出路径] [-o 输出名] [--target <os> [架构]] [--can-unpack] [--plain]

  -p, --path <path>     指定输出路径（可以是文件，也可以是目录；
                        目录不存在会自动创建）
  -o, --output <name>   指定输出文件名（默认取脚本名）
  --target, -t <os> [架构]
                        交叉编译到目标平台；架构省略时沿用本机架构
  --can-unpack          允许用还原密钥取回源码（会打印密钥）
                        不加此项时产物封存，只能运行、无法还原
  --plain, -P           不做加密混淆，直接嵌入明文脚本（便于调试）
  --encrypt, -e         加密混淆（默认）

交叉编译：

  chpp build app.chpp --target windows           # Windows，架构同本机
  chpp build app.chpp --target windows arm64     # Windows ARM64
  chpp build app.chpp --target windows amd64     # Windows x86_64
  chpp build app.chpp --target linux             # Linux，架构同本机
  chpp build app.chpp --target darwin arm64      # macOS Apple Silicon

支持的平台：linux / windows / darwin / android
支持的架构：amd64（默认，别名 x86/x86_64/64）、arm64（别名 aarch64）

默认产物是封存的：能运行，但不能还原源码。

需要保留还原能力时加 --can-unpack，编译会打印还原密钥：

  chpp build app.chpp --can-unpack      # 编译并允许还原
  chpp unpack app K7QM-3XZP-...         # 用密钥还原成 app.chpp

说明：运行密钥内嵌在产物里（程序要能自解密运行），
这层加密是「防止 strings 直接读出源码」的混淆，
不是抵抗针对性逆向的密码学保护。`)
			return 0
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "error: 未知选项 %s\n", a)
			return 2
		default:
			if srcPath != "" {
				fmt.Fprintln(stderr, "error: build 一次只能编译一个脚本")
				return 2
			}
			srcPath = a
		}
	}

	if srcPath == "" {
		fmt.Fprintln(stderr, "error: 缺少输入文件（用法: chpp build <file.chpp> [密钥] [-o 输出]）")
		return 2
	}
	// --target 校验：避免把架构名误当成密钥
	if targetOS != "" {
		if err := supportedTarget(targetOS, normalizedArch(targetArch)); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2
		}
	}

	src, err := os.ReadFile(srcPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: 读取 %s 失败: %v\n", srcPath, err)
		return 1
	}

	// 编译前语法检查，避免产出「一跑就报错」的二进制
	if perrs := parseErrors(string(src)); len(perrs) > 0 {
		for _, e := range perrs {
			fmt.Fprintf(stderr, "语法错误: %s\n", e)
		}
		fmt.Fprintf(stderr, "error: %s 存在 %d 处语法错误，已中止\n", srcPath, len(perrs))
		return 1
	}

	// 组装 payload
	var payload []byte
	magic := magicPlain
	var restoreKey string
	if encrypt {
		if canUnpack {
			restoreKey, err = generateRestoreKey()
			if err != nil {
				fmt.Fprintf(stderr, "error: 生成密钥失败: %v\n", err)
				return 1
			}
		}
		payload, err = encryptPayload(src, restoreKey, canUnpack)
		if err != nil {
			fmt.Fprintf(stderr, "error: 加密失败: %v\n", err)
			return 1
		}
		magic = magicSeal
		if canUnpack {
			magic = magicKey
		}
	} else {
		payload = src
	}

	// 取 base 二进制：同平台读自身，跨平台现场交叉编译
	base, err := resolveBaseBinary(targetOS, targetArch, stdout, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	// 默认输出名：脚本文件名去掉扩展名
	if outPath == "" {
		outPath = strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
		if outPath == "" {
			outPath = "a.out"
		}
		outOS := targetOS
		if outOS == "" {
			outOS = runtime.GOOS
		}
		if outOS == "windows" && !strings.HasSuffix(strings.ToLower(outPath), ".exe") {
			outPath += ".exe"
		}
	}

	// -p/--path 指向的是目录时，自动拼上默认文件名
	if fi, statErr := os.Stat(outPath); statErr == nil && fi.IsDir() {
		name := strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
		if name == "" {
			name = "a.out"
		}
		oOS := targetOS
		if oOS == "" {
			oOS = runtime.GOOS
		}
		if oOS == "windows" && !strings.HasSuffix(strings.ToLower(name), ".exe") {
			name += ".exe"
		}
		outPath = filepath.Join(outPath, name)
	}

	// 输出到不存在的目录时自动创建
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if statErr := os.MkdirAll(dir, 0o755); statErr != nil {
			fmt.Fprintf(stderr, "error: 创建输出目录 %s 失败: %v\n", dir, statErr)
			return 1
		}
	}

	// 拼接：[解释器][payload][长度][magic]
	var buf bytes.Buffer
	buf.Write(base)
	buf.Write(payload)
	var sizeBuf [sizeLen]byte
	binary.LittleEndian.PutUint64(sizeBuf[:], uint64(len(payload)))
	buf.Write(sizeBuf[:])
	buf.Write(magic)

	if err := os.WriteFile(outPath, buf.Bytes(), 0o755); err != nil {
		fmt.Fprintf(stderr, "error: 写出 %s 失败: %v\n", outPath, err)
		return 1
	}
	_ = os.Chmod(outPath, 0o755)

	mode := "加密混淆 (AES-256-CTR，每次随机密钥)"
	if !encrypt {
		mode = "明文"
	}
	abs, _ := filepath.Abs(outPath)
	fmt.Fprintf(stdout, "✓ 已编译: %s\n", outPath)
	fmt.Fprintf(stdout, "  源文件: %s (%d 字节)\n", srcPath, len(src))
	fmt.Fprintf(stdout, "  模式:   %s\n", mode)
	fmt.Fprintf(stdout, "  产物:   %s (%d 字节)\n", abs, buf.Len())
	if targetOS != "" {
		fmt.Fprintf(stdout, "  目标:   %s/%s\n", targetOS, normalizedArch(targetArch))
	}
	fmt.Fprintf(stdout, "  运行:   ./%s\n", filepath.Base(outPath))
	if restoreKey != "" {
		fmt.Fprintf(stdout, "\n  还原密钥（请妥善保存，unpack 时需要）:\n")
		fmt.Fprintf(stdout, "    %s\n", restoreKey)
	}
	return 0
}

// parseErrors 只做词法+语法检查，返回错误列表。
func parseErrors(src string) []string {
	l := lexer.New(src)
	p := parser.New(l)
	p.ParseProgram()
	return p.Errors()
}

// splitBundlePayload 从二进制尾部拆出 standalone bundle
func splitBundlePayload(bin []byte) ([]byte, map[string]string, bool) {
	var magic []byte
	var encrypted bool

	switch {
	case bytes.HasSuffix(bin, magicEncBundle):
		magic = magicEncBundle
		encrypted = true
	case bytes.HasSuffix(bin, magicPlainBundle):
		magic = magicPlainBundle
		encrypted = false
	default:
		return nil, nil, false
	}

	sizeStart := len(bin) - len(magic) - sizeLen
	if sizeStart < 0 {
		return nil, nil, false
	}
	size := binary.LittleEndian.Uint64(bin[sizeStart:])
	payloadStart := sizeStart - int(size)
	if payloadStart < 0 {
		return nil, nil, false
	}
	payload := bin[payloadStart:sizeStart]

	data := payload
	if encrypted {
		decoded, err := legacyDecryptPayload(payload)
		if err != nil {
			return nil, nil, false
		}
		data = decoded
	}

	var bundle struct {
		Main  string            `json:"main"`
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal(data, &bundle); err != nil {
		return nil, nil, false
	}
	return []byte(bundle.Main), bundle.Files, true
}

// cmdUnpack 从编译产物里还原出 .chpp 源码。
// 支持明文、内置密钥加密、用户密钥加密三种产物。
func cmdUnpack(args []string, stdout, stderr io.Writer) int {
	var inPath, outPath, restoreKey string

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
		case a == "-h" || a == "--help":
			fmt.Fprintln(stdout, `用法: chpp unpack <可执行文件> [密钥] [-o 输出文件]

从 chpp build 编译出的产物里还原 .chpp 源码。
加密产物必须提供 build 时打印的还原密钥。

  -o, --output <name>   指定输出文件名（默认取产物名 + .chpp）
  -h, --help            显示本帮助

示例：

  chpp unpack app K7QM-3XZP-9WTV-H2NB-5RDA
  chpp unpack app.exe K7QM3XZP9WTVH2NB5RDA -o app.chpp   # 连字符可省`)
			return 0
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "error: 未知选项 %s\n", a)
			return 2
		default:
			if inPath == "" {
				inPath = a
			} else if restoreKey == "" {
				restoreKey = a
			} else {
				fmt.Fprintln(stderr, "error: 参数过多（用法: chpp unpack <产物> <密钥>）")
				return 2
			}
		}
	}

	if inPath == "" {
		fmt.Fprintln(stderr, "error: 缺少输入文件（用法: chpp unpack <可执行文件>）")
		return 2
	}

	bin, err := os.ReadFile(inPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: 读取 %s 失败: %v\n", inPath, err)
		return 1
	}

	// 1) 先试 standalone bundle（含依赖）
	if script, deps, ok := splitBundlePayload(bin); ok {
		if outPath == "" {
			outPath = strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)) + ".chpp"
		}
		if err := os.WriteFile(outPath, script, 0o644); err != nil {
			fmt.Fprintf(stderr, "error: 写出 %s 失败: %v\n", outPath, err)
			return 1
		}
		fmt.Fprintf(stdout, "✓ 已还原: %s (%d 字节)\n", outPath, len(script))
		if len(deps) > 0 {
			dir := strings.TrimSuffix(outPath, filepath.Ext(outPath)) + "-deps"
			if err := os.MkdirAll(dir, 0o755); err == nil {
				for rel, content := range deps {
					full := filepath.Join(dir, filepath.FromSlash(rel))
					_ = os.MkdirAll(filepath.Dir(full), 0o755)
					_ = os.WriteFile(full, []byte(content), 0o644)
				}
				fmt.Fprintf(stdout, "  依赖:   %d 个文件 → %s/\n", len(deps), dir)
			}
		}
		return 0
	}

	// 2) 普通 payload
	_, payload, encrypted, ok := splitPayload(bin)
	if !ok {
		fmt.Fprintf(stderr, "error: %s 里没有找到嵌入的脚本（不是 chpp build 产物？）\n", inPath)
		return 1
	}

	var script []byte
	if !encrypted {
		script = payload
	} else if bytes.HasSuffix(bin, magicSeal) {
		fmt.Fprintln(stderr, "error: 该产物已封存，不支持还原源码")
		fmt.Fprintln(stderr, "       需要还原能力时，编译请加 --can-unpack")
		return 1
	} else if bytes.HasSuffix(bin, magicKey) {
		if restoreKey == "" {
			fmt.Fprintln(stderr, "error: 这是加密产物，需要提供还原密钥")
			fmt.Fprintln(stderr, "       用法: chpp unpack <产物> <密钥>")
			return 2
		}
		script, err = decryptPayloadWithKey(payload, restoreKey, true)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
	} else {
		script, err = legacyDecryptPayload(payload)
		if err != nil {
			fmt.Fprintf(stderr, "error: 解密失败: %v\n", err)
			return 1
		}
	}

	if outPath == "" {
		outPath = strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)) + ".chpp"
	}
	if err := os.WriteFile(outPath, script, 0o644); err != nil {
		fmt.Fprintf(stderr, "error: 写出 %s 失败: %v\n", outPath, err)
		return 1
	}

	kind := "明文"
	if encrypted {
		kind = "加密"
	}
	fmt.Fprintf(stdout, "✓ 已还原: %s (%d 字节，%s)\n", outPath, len(script), kind)
	return 0
}

// isArchName 判断参数是否是架构名（用于 --target windows arm64 的可选第二参数）
func isArchName(s string) bool {
	switch strings.ToLower(s) {
	case "amd64", "x86", "x86_64", "x64", "64",
		"arm64", "aarch64", "arm", "386", "x86_32", "32":
		return true
	}
	return false
}

// normalizedArch 把用户写的架构名规整成 Go 的 GOARCH。
// 省略时沿用本机架构。
func normalizedArch(arch string) string {
	if arch == "" {
		return runtime.GOARCH
	}
	switch strings.ToLower(arch) {
	case "x86", "x86_64", "x64", "64":
		return "amd64"
	case "aarch64", "arm":
		return "arm64"
	case "x86_32", "32":
		return "386"
	default:
		return strings.ToLower(arch)
	}
}

// supportedTarget 校验平台是否受支持
func supportedTarget(osName, arch string) error {
	switch osName {
	case "linux", "windows", "darwin", "android":
	default:
		return fmt.Errorf("不支持的平台 %q（可选：linux / windows / darwin / android）", osName)
	}
	switch arch {
	case "amd64", "arm64":
	case "386":
		if osName != "windows" && osName != "linux" {
			return fmt.Errorf("%s 不支持 386 架构", osName)
		}
	default:
		return fmt.Errorf("不支持的架构 %q（可选：amd64 / arm64）", arch)
	}
	return nil
}

// resolveBaseBinary 返回用于拼接的 base 二进制。
//
// 同平台：直接读自身可执行文件（快，无需编译）。
// 跨平台：现场用 go build 交叉编译一个目标平台的 chpp 作为 base。
// 若目标机器没装 Go，会给出明确提示。
func resolveBaseBinary(targetOS, targetArch string, stdout, stderr io.Writer) ([]byte, error) {
	arch := normalizedArch(targetArch)

	// 同平台：读自身
	if targetOS == "" || (targetOS == runtime.GOOS && arch == runtime.GOARCH) {
		self, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("无法定位当前可执行文件: %w", err)
		}
		bin, err := os.ReadFile(self)
		if err != nil {
			return nil, fmt.Errorf("读取自身失败: %w", err)
		}
		base, _, _, _ := splitPayload(bin)
		return base, nil
	}

	if err := supportedTarget(targetOS, arch); err != nil {
		return nil, err
	}

	// 跨平台：查缓存
	cacheDir := targetCacheDir()
	cacheName := fmt.Sprintf("chpp-%s-%s", targetOS, arch)
	if targetOS == "windows" {
		cacheName += ".exe"
	}
	cachePath := filepath.Join(cacheDir, cacheName)

	if data, err := os.ReadFile(cachePath); err == nil && len(data) > 1<<20 {
		if base, _, _, ok := splitPayload(data); ok {
			return base, nil
		}
		return data, nil
	}

	// 找 Go 工具链
	goBin, err := findGoToolchain()
	if err != nil {
		return nil, fmt.Errorf(
			"交叉编译需要 Go 工具链，但没找到 go 命令。\n"+
				"  请先安装 Go（https://go.dev/dl/），或换用目标平台上的 chpp 直接编译。\n"+
				"  也可预先放入 %s", cachePath)
	}

	// 需要源码目录：从当前可执行文件所在目录找，或环境变量指定
	srcDir, err := findSourceDir()
	if err != nil {
		return nil, fmt.Errorf(
			"交叉编译需要 Chronospp 源码目录。\n" +
				"  请设置 CHPP_SRC 环境变量指向源码根目录，或把 chpp 放在源码目录内运行。")
	}

	fmt.Fprintf(stdout, "  正在交叉编译 %s/%s 的解释器（首次会慢一些）...\n", targetOS, arch)

	tmpOut, err := os.CreateTemp("", "chpp-xc-*")
	if err != nil {
		return nil, fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpPath := tmpOut.Name()
	tmpOut.Close()
	defer os.Remove(tmpPath)

	cmd := exec.Command(goBin, "build", "-trimpath", "-ldflags", "-s -w", "-o", tmpPath, ".")
	cmd.Dir = srcDir
	cmd.Env = append(os.Environ(),
		"GOOS="+targetOS,
		"GOARCH="+arch,
		"CGO_ENABLED=0",
	)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("交叉编译失败: %s", msg)
	}

	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return nil, fmt.Errorf("读取交叉编译产物失败: %w", err)
	}

	// 写入缓存，下次直接用
	_ = os.MkdirAll(cacheDir, 0o755)
	_ = os.WriteFile(cachePath, data, 0o755)

	return data, nil
}

// targetCacheDir 返回交叉编译缓存目录
func targetCacheDir() string {
	if v := strings.TrimSpace(os.Getenv("CHPP_TARGET_CACHE")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "chpp-targets")
	}
	return filepath.Join(home, ".chronos", "targets")
}

// findGoToolchain 查找 go 命令
func findGoToolchain() (string, error) {
	if p, err := exec.LookPath("go"); err == nil {
		return p, nil
	}
	// 常见安装位置
	for _, p := range []string{
		"/usr/local/go/bin/go",
		"/usr/lib/go/bin/go",
		"/root/gosdk/bin/go",
		"/opt/go/bin/go",
	} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("未找到 go 命令")
}

// findSourceDir 定位 Chronospp 源码目录（含 go.mod 且模块名为 chronospp）
func findSourceDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("CHPP_SRC")); v != "" {
		if isChronosppSource(v) {
			return v, nil
		}
	}
	// 从可执行文件所在目录逐级向上找
	if self, err := os.Executable(); err == nil {
		dir := filepath.Dir(self)
		for i := 0; i < 5; i++ {
			if isChronosppSource(dir) {
				return dir, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	// 从当前工作目录向上找
	if wd, err := os.Getwd(); err == nil {
		dir := wd
		for i := 0; i < 5; i++ {
			if isChronosppSource(dir) {
				return dir, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", errors.New("未找到源码目录")
}

// isChronosppSource 判断目录是否是 Chronospp 源码根
func isChronosppSource(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	return strings.Contains(string(data), "module chronospp")
}

// looksLikeArch 判断一个短参数是否「看起来想写架构」。
// 用于 --target windows mips 这类误用时给出明确错误，
// 而不是把它静默当成密钥。文件名（含 . 或 /）不算。
func looksLikeArch(s string) bool {
	if len(s) > 12 || strings.ContainsAny(s, "./\\-_") {
		return false
	}
	switch strings.ToLower(s) {
	case "mips", "mips64", "riscv", "riscv64", "ppc", "ppc64", "s390x",
		"wasm", "armv7", "armeabi", "i386", "loong64":
		return true
	}
	return false
}

// generateRestoreKey 生成人类可读的还原密钥（分组 Base32，避免混淆字符）。
// 用 crypto/rand 取 20 字节 → Base32 → 形如 "K7QM-3XZP-9WTV-H2NB-5RDA"
func generateRestoreKey() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	enc := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf)
	var parts []string
	for i := 0; i < len(enc); i += 4 {
		end := i + 4
		if end > len(enc) {
			end = len(enc)
		}
		parts = append(parts, enc[i:end])
	}
	return strings.Join(parts, "-"), nil
}

// normalizeRestoreKey 允许用户输入时带空格、小写、无连字符
func normalizeRestoreKey(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	return s
}
