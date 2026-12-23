package main

import (
	"fmt"
	"runtime"
	"strings"
)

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
		return fmt.Errorf("unsupported platform %q (supported: linux / windows / darwin / android)", osName)
	}
	switch arch {
	case "amd64", "arm64":
	case "386":
		if osName != "windows" && osName != "linux" {
			return fmt.Errorf("%s does not support the 386 architecture", osName)
		}
	default:
		return fmt.Errorf("unsupported architecture %q (supported: amd64 / arm64)", arch)
	}
	return nil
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

// splitTargetSpec parses forms like "linux", "linux/amd64", "windows-arm64".
func splitTargetSpec(spec string) (string, string) {
	s := strings.ToLower(strings.TrimSpace(spec))
	if i := strings.Index(s, "/"); i >= 0 {
		return s[:i], s[i+1:]
	}
	if i := strings.Index(s, "-"); i > 0 {
		arch := s[i+1:]
		if isArchName(arch) || looksLikeArch(arch) {
			return s[:i], arch
		}
	}
	return s, ""
}

// resolveBuildTarget validates an optional --target value and returns the
// effective GOOS/GOARCH. With no target, the host platform is used.
func resolveBuildTarget(targetOS, targetArch string) (string, string, error) {
	if targetOS == "" {
		return runtime.GOOS, runtime.GOARCH, nil
	}
	osName := strings.ToLower(targetOS)
	arch := normalizedArch(targetArch)
	if err := supportedTarget(osName, arch); err != nil {
		return "", "", err
	}
	return osName, arch, nil
}

// targetFromFlagValue parses a --target value and optionally consumes the next
// argument as the architecture (matching chpp build's --target syntax).
func targetFromFlagValue(val string, args []string, i int, stderr interface{ Write([]byte) (int, error) }) (targetOS, targetArch string, consumed int, ok bool) {
	osName, arch := splitTargetSpec(val)
	if arch != "" {
		if !isArchName(arch) {
			fmt.Fprintf(stderr, "error: unsupported architecture %q (supported: amd64 / arm64 / 386)\n", arch)
			return "", "", 0, false
		}
		return osName, arch, i, true
	}
	if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
		next := args[i+1]
		if isArchName(next) {
			return osName, strings.ToLower(next), i + 1, true
		}
		if looksLikeArch(next) {
			fmt.Fprintf(stderr, "error: unsupported architecture %q (supported: amd64 / arm64 / 386)\n", next)
			return "", "", 0, false
		}
	}
	return osName, "", i, true
}
