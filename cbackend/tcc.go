package cbackend

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func cToolchainBaseDir() string {
	if v := strings.TrimSpace(os.Getenv("CHPP_TOOLCHAINS_DIR")); v != "" {
		if abs, err := filepath.Abs(v); err == nil {
			return abs
		}
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(os.TempDir(), "chronos-toolchains")
	}
	return filepath.Join(home, ".chronos", "toolchains")
}

func tccReady(installDir string) bool {
	root := filepath.Join(installDir, "tcc")
	for _, rel := range []string{"tcc.exe", filepath.Join("include", "stdio.h"), filepath.Join("lib", "libtcc1-64.a")} {
		st, err := os.Stat(filepath.Join(root, rel))
		if err != nil || st.IsDir() {
			return false
		}
	}
	return true
}

func tccExePath(installDir string) string {
	return filepath.Join(installDir, "tcc", "tcc.exe")
}

func tccSafeJoin(dest, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return "", fmt.Errorf("TinyCC 归档包含不安全路径: %q", name)
	}
	target := filepath.Join(dest, filepath.FromSlash(name))
	rel, err := filepath.Rel(dest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("TinyCC 归档条目越出目标目录: %q", name)
	}
	return target, nil
}

// ensureBundledTCC extracts the embedded TinyCC archive to
// ~/.chronos/toolchains/tcc-0.9.27-win64 on first use (Windows builds only).
// Non-Windows builds return "" and fall back to a system compiler.
func ensureBundledTCC() (string, error) {
	if len(tccBundledZip) == 0 || tccBundledName == "" {
		return "", nil
	}
	base := cToolchainBaseDir()
	installDir := filepath.Join(base, tccBundledName)
	if tccReady(installDir) {
		return tccExePath(installDir), nil
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", fmt.Errorf("创建 TinyCC 缓存目录失败: %v", err)
	}
	tmpDir, err := os.MkdirTemp(base, ".tcc-*")
	if err != nil {
		return "", fmt.Errorf("创建 TinyCC 临时目录失败: %v", err)
	}
	defer os.RemoveAll(tmpDir)
	zr, err := zip.NewReader(bytes.NewReader(tccBundledZip), int64(len(tccBundledZip)))
	if err != nil {
		return "", fmt.Errorf("读取内置 TinyCC 归档失败: %v", err)
	}
	for _, zf := range zr.File {
		target, err := tccSafeJoin(tmpDir, zf.Name)
		if err != nil {
			return "", err
		}
		if zf.FileInfo().IsDir() || strings.HasSuffix(zf.Name, "/") {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		rc, err := zf.Open()
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return "", err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		rcErr := rc.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if rcErr != nil {
			return "", rcErr
		}
	}
	if !tccReady(tmpDir) {
		return "", fmt.Errorf("内置 TinyCC 归档不完整（缺少 tcc.exe/include/lib）")
	}
	if tccReady(installDir) {
		return tccExePath(installDir), nil
	}
	// Only remove our own managed directory, after validating its path.
	cleanBase := filepath.Clean(base)
	if filepath.Clean(installDir) != filepath.Join(cleanBase, tccBundledName) || filepath.Dir(filepath.Clean(installDir)) != cleanBase {
		return "", fmt.Errorf("内部错误: 非法的 TinyCC 安装路径 %s", installDir)
	}
	if _, err := os.Stat(installDir); err == nil {
		if err := os.RemoveAll(installDir); err != nil {
			return "", fmt.Errorf("清理旧 TinyCC 目录失败: %v", err)
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.Rename(tmpDir, installDir); err != nil {
		if tccReady(installDir) {
			return tccExePath(installDir), nil
		}
		return "", fmt.Errorf("安装内置 TinyCC 失败: %v", err)
	}
	if !tccReady(installDir) {
		return "", fmt.Errorf("安装后的 TinyCC 不完整")
	}
	return tccExePath(installDir), nil
}
