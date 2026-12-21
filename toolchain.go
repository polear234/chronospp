//go:build !js

package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// 受管 Go 工具链：chpp aot 不再要求用户预装 Go。
// 查找顺序：CHPP_GO 显式指定 > ~/.chronos/toolchains/go1.23.5 已缓存工具链 >
// 系统 PATH / GOROOT / 编译时 GOROOT > 自动下载官方 Go 归档到受管目录（SHA-256 校验）。
// CHPP_TOOLCHAINS_DIR 可覆盖受管目录（测试/离线部署用）；--no-download 禁用自动下载。

const goToolchainVersion = "go1.23.5"

const (
	goToolchainDownloadBase = "https://go.dev/dl/"
	goToolchainMirrorBase   = "https://golang.google.cn/dl/"
)

type goArchiveInfo struct {
	FileName string
	SHA256   string
	Size     int64
}

var goToolchainArchives = map[string]goArchiveInfo{
	"windows/amd64": {"go1.23.5.windows-amd64.zip", "96d74945d7daeeb98a7978d0cf099321d7eb821b45f5c510373d545162d39c20", 81943955},
	"windows/arm64": {"go1.23.5.windows-arm64.zip", "4f20c2d8a5a387c227e3ef48c5506b22906139d8afd8d66a78ef3de8dda1d1c3", 77940501},
	"linux/amd64":   {"go1.23.5.linux-amd64.tar.gz", "cbcad4a6482107c7c7926df1608106c189417163428200ce357695cc7e01d091", 73641145},
	"linux/arm64":   {"go1.23.5.linux-arm64.tar.gz", "47c84d332123883653b70da2db7dd57d2a865921ba4724efcdf56b5da7021db0", 70269381},
	"darwin/amd64":  {"go1.23.5.darwin-amd64.tar.gz", "d8b310b0b6bd6a630307579165cfac8a37571483c7d6804a10dd73bbefb0827f", 74976003},
	"darwin/arm64":  {"go1.23.5.darwin-arm64.tar.gz", "047bfce4fbd0da6426bd30cd19716b35a466b1c15a45525ce65b9824acb33285", 71649277},
}

func goToolchainArchiveFor(goos, goarch string) (goArchiveInfo, error) {
	if info, ok := goToolchainArchives[goos+"/"+goarch]; ok {
		return info, nil
	}
	return goArchiveInfo{}, fmt.Errorf("不支持的平台 %s/%s（自动下载支持 windows/linux/darwin 的 amd64/arm64）", goos, goarch)
}

func goToolchainBaseDir() string {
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

func managedGoInstallDir() string {
	return filepath.Join(goToolchainBaseDir(), goToolchainVersion)
}

func managedGoBin(installDir string) string {
	name := "go"
	if runtime.GOOS == "windows" {
		name = "go.exe"
	}
	return filepath.Join(installDir, "go", "bin", name)
}

// goToolchainReady 检查解压后的 Go 根目录是否完整（VERSION 文件 + bin/go 可执行文件）。
func goToolchainReady(installDir string) bool {
	root := filepath.Join(installDir, "go")
	if _, err := os.Stat(filepath.Join(root, "VERSION")); err != nil {
		return false
	}
	st, err := os.Stat(managedGoBin(installDir))
	return err == nil && !st.IsDir()
}

// ensureGoToolchain 返回可用的 go 可执行文件路径；在系统没有 Go 时自动下载到受管目录。
func ensureGoToolchain(stderr io.Writer, allowDownload bool) (string, error) {
	if p := strings.TrimSpace(os.Getenv("CHPP_GO")); p != "" {
		if abs, err := filepath.Abs(p); err == nil {
			if st, err := os.Stat(abs); err == nil && !st.IsDir() {
				return abs, nil
			}
		}
		if found, err := exec.LookPath(p); err == nil {
			return found, nil
		}
		return "", fmt.Errorf("CHPP_GO 指定的 Go 可执行文件不可用: %s", p)
	}
	installDir := managedGoInstallDir()
	if goToolchainReady(installDir) {
		return managedGoBin(installDir), nil
	}
	if p := findGoTool(); p != "" {
		return p, nil
	}
	if !allowDownload {
		return "", fmt.Errorf("找不到 Go 工具链（自动下载已禁用）。请安装 Go 并加入 PATH、设置 CHPP_GO，或去掉 --no-download 重新运行；也可用 --emit-go 只生成 Go 源码")
	}
	if stderr != nil {
		fmt.Fprintf(stderr, "chpp aot: 未找到 Go 工具链，正在自动下载并校验 %s（%s/%s，首次约需几十秒）...\n", goToolchainVersion, runtime.GOOS, runtime.GOARCH)
	}
	if err := downloadAndInstallGo(stderr, installDir); err != nil {
		return "", fmt.Errorf("自动下载 Go 工具链失败: %v\n  可手动安装 Go 并加入 PATH、设置 CHPP_GO，或用 --emit-go 只生成 Go 源码", err)
	}
	if stderr != nil {
		fmt.Fprintf(stderr, "chpp aot: Go 工具链已就绪: %s\n", managedGoBin(installDir))
	}
	return managedGoBin(installDir), nil
}

func downloadAndInstallGo(stderr io.Writer, installDir string) error {
	info, err := goToolchainArchiveFor(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	base := goToolchainBaseDir()
	if err := os.MkdirAll(base, 0o755); err != nil {
		return fmt.Errorf("创建工具链目录失败: %v", err)
	}
	tmpDir, err := os.MkdirTemp(base, ".go-download-")
	if err != nil {
		return fmt.Errorf("创建下载临时目录失败: %v", err)
	}
	defer os.RemoveAll(tmpDir)
	archivePath := filepath.Join(tmpDir, info.FileName)

	urls := []string{
		goToolchainDownloadBase + info.FileName,
		goToolchainMirrorBase + info.FileName,
	}
	var lastErr error
	for _, u := range urls {
		if err := downloadGoArchive(stderr, u, archivePath, info); err != nil {
			lastErr = err
			_ = os.Remove(archivePath)
			if stderr != nil {
				fmt.Fprintf(stderr, "chpp aot: 从 %s 下载失败（%v），尝试下一个源...\n", u, err)
			}
			continue
		}
		lastErr = nil
		break
	}
	if lastErr != nil {
		return lastErr
	}

	// SHA-256 校验，防下载损坏/被替换
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("打开下载归档失败: %v", err)
	}
	h := sha256.New()
	_, copyErr := io.Copy(h, f)
	_ = f.Close()
	if copyErr != nil {
		return fmt.Errorf("校验下载归档失败: %v", copyErr)
	}
	gotSum := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(gotSum, info.SHA256) {
		return fmt.Errorf("SHA-256 校验失败（期望 %s，实际 %s）", info.SHA256, gotSum)
	}
	if stderr != nil {
		fmt.Fprintf(stderr, "chpp aot: %s 下载完成，SHA-256 校验通过，解压中...\n", info.FileName)
	}

	extractDir := filepath.Join(tmpDir, "extract")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return fmt.Errorf("创建解压目录失败: %v", err)
	}
	if err := extractGoArchive(archivePath, info.FileName, extractDir); err != nil {
		return fmt.Errorf("解压 Go 工具链失败: %v", err)
	}
	if !goToolchainReady(extractDir) {
		return fmt.Errorf("解压后的 Go 工具链不完整（缺少 go/VERSION 或 go/bin/go）")
	}
	if goToolchainReady(installDir) {
		return nil // 其他进程已完成安装
	}
	// 仅清理我们受管目录下的同版本残留安装目录
	baseClean := filepath.Clean(base)
	if filepath.Clean(installDir) != filepath.Join(baseClean, goToolchainVersion) {
		return fmt.Errorf("内部错误: 非法的工具链安装路径 %s", installDir)
	}
	if _, err := os.Stat(installDir); err == nil {
		if err := os.RemoveAll(installDir); err != nil {
			return fmt.Errorf("清理旧工具链目录失败: %v", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("检查工具链目录失败: %v", err)
	}
	if err := os.Rename(extractDir, installDir); err != nil {
		if goToolchainReady(installDir) {
			return nil
		}
		return fmt.Errorf("安装 Go 工具链失败: %v", err)
	}
	if !goToolchainReady(installDir) {
		return fmt.Errorf("安装后的 Go 工具链不完整")
	}
	if stderr != nil {
		fmt.Fprintf(stderr, "chpp aot: 已安装 Go %s（%s/%s）→ %s\n", goToolchainVersion, runtime.GOOS, runtime.GOARCH, installDir)
	}
	return nil
}

func downloadGoArchive(w io.Writer, url, dest string, info goArchiveInfo) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "chpp/"+version)
	client := &http.Client{Timeout: 15 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	if w != nil {
		fmt.Fprintf(w, "chpp aot: 正在下载 %s（约 %.1f MB）...\n", info.FileName, float64(info.Size)/1024/1024)
	}
	buf := make([]byte, 32*1024)
	var total int64
	lastStep := 0
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			total += int64(n)
			if info.Size > 0 && w != nil {
				step := int(total * 10 / info.Size)
				if step > lastStep && step < 10 {
					lastStep = step
					fmt.Fprintf(w, "  下载进度: %d%%\n", step*10)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if total != info.Size {
		return fmt.Errorf("下载文件大小不符（期望 %d 字节，得到 %d 字节）", info.Size, total)
	}
	if w != nil {
		if info.Size > 0 {
			fmt.Fprintf(w, "  下载进度: 100%%\n")
		}
	}
	return nil
}

func extractGoArchive(archivePath, archiveName, dest string) error {
	low := strings.ToLower(archiveName)
	switch {
	case strings.HasSuffix(low, ".zip"):
		return extractGoZip(archivePath, dest)
	case strings.HasSuffix(low, ".tar.gz"), strings.HasSuffix(low, ".tgz"):
		return extractGoTarGz(archivePath, dest)
	default:
		return fmt.Errorf("不支持的归档格式: %s", archiveName)
	}
}

func goSafeArchiveTarget(dest, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("归档条目路径为空")
	}
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return "", fmt.Errorf("归档条目包含不安全的绝对路径: %q", name)
	}
	target := filepath.Join(dest, filepath.FromSlash(name))
	rel, err := filepath.Rel(dest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("归档条目越出目标目录: %q", name)
	}
	return target, nil
}

func extractGoZip(archivePath, dest string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, zf := range zr.File {
		target, err := goSafeArchiveTarget(dest, zf.Name)
		if err != nil {
			return err
		}
		if zf.FileInfo().IsDir() || strings.HasSuffix(zf.Name, "/") {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		mode := zf.Mode().Perm()
		if mode&0o111 != 0 {
			mode = 0o755
		} else {
			mode = 0o644
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		rcErr := rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if rcErr != nil {
			return rcErr
		}
	}
	return nil
}

func extractGoTarGz(archivePath, dest string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		target, err := goSafeArchiveTarget(dest, hdr.Name)
		if err != nil {
			return err
		}
		mode := hdr.FileInfo().Mode()
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, (mode.Perm()|0o700)&os.ModePerm); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			perm := mode.Perm()
			if perm&0o111 != 0 {
				perm = 0o755
			} else {
				perm = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(out, tr)
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		case tar.TypeSymlink:
			if filepath.IsAbs(hdr.Linkname) {
				return fmt.Errorf("归档符号链接使用了绝对路径: %q", hdr.Name)
			}
			linkTarget := filepath.Join(filepath.Dir(target), filepath.FromSlash(strings.ReplaceAll(hdr.Linkname, "\\", "/")))
			rel, err := filepath.Rel(dest, linkTarget)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return fmt.Errorf("归档符号链接越出目标目录: %q -> %q", hdr.Name, hdr.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			// 元数据条目，无需落盘
		}
	}
	return nil
}
