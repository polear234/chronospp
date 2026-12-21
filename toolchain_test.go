//go:build !js

package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGoToolchainArchiveSelection(t *testing.T) {
	for _, osName := range []string{"windows", "linux", "darwin"} {
		for _, arch := range []string{"amd64", "arm64"} {
			info, err := goToolchainArchiveFor(osName, arch)
			if err != nil {
				t.Fatalf("%s/%s: %v", osName, arch, err)
			}
			if info.FileName == "" || len(info.SHA256) != 64 || info.Size <= 0 {
				t.Fatalf("%s/%s: invalid archive info: %+v", osName, arch, info)
			}
			if strings.Contains(info.FileName, "/") || strings.Contains(info.FileName, "\\") {
				t.Fatalf("unexpected archive filename: %q", info.FileName)
			}
			if !strings.HasPrefix(info.FileName, goToolchainVersion+".") {
				t.Fatalf("archive does not match pinned version %s: %s", goToolchainVersion, info.FileName)
			}
		}
	}
	if _, err := goToolchainArchiveFor("plan9", "amd64"); err == nil {
		t.Fatal("expected unsupported platform error")
	}
}

func TestGoToolchainManagedCacheResolution(t *testing.T) {
	base := t.TempDir()
	t.Setenv("CHPP_TOOLCHAINS_DIR", base)
	t.Setenv("CHPP_GO", "")
	installDir := managedGoInstallDir()
	if got := managedGoBin(installDir); !strings.HasPrefix(got, base) {
		t.Fatalf("managed dir does not respect CHPP_TOOLCHAINS_DIR: %s", got)
	}
	// 伪造一个完整的受管工具链目录：应优先于系统 Go 返回该缓存路径
	if err := os.MkdirAll(filepath.Dir(managedGoBin(installDir)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installDir, "go", "VERSION"), []byte(goToolchainVersion+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managedGoBin(installDir), []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ensureGoToolchain(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got != managedGoBin(installDir) {
		t.Fatalf("expected managed cache %s, got %s", managedGoBin(installDir), got)
	}
}

func TestGoToolchainExtractZip(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "go.zip")
	binName := "go"
	if runtime.GOOS == "windows" {
		binName = "go.exe"
	}
	createTestZip(t, zipPath, map[string]string{
		"go/VERSION":        goToolchainVersion + "\n",
		"go/bin/" + binName: "stub",
		"go/src/a.txt":      "hello",
	})
	dest := filepath.Join(dir, "out")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractGoArchive(zipPath, "go1.23.5.windows-amd64.zip", dest); err != nil {
		t.Fatal(err)
	}
	if !goToolchainReady(dest) {
		t.Fatal("extracted fake toolchain is not ready")
	}
	data, err := os.ReadFile(filepath.Join(dest, "go", "src", "a.txt"))
	if err != nil || string(data) != "hello" {
		t.Fatalf("unexpected extracted file: %q err=%v", string(data), err)
	}
}

func TestGoToolchainExtractZipRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "evil.zip")
	createTestZip(t, zipPath, map[string]string{"../evil.txt": "bad"})
	dest := filepath.Join(dir, "out")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractGoArchive(zipPath, "evil.zip", dest); err == nil {
		t.Fatal("expected traversal rejection")
	}
	if _, err := os.Stat(filepath.Join(dir, "evil.txt")); err == nil {
		t.Fatal("traversal wrote outside extraction dir")
	}
}

func TestGoToolchainExtractTarGz(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "go.tar.gz")
	binName := "go"
	if runtime.GOOS == "windows" {
		binName = "go.exe"
	}
	createTestTarGz(t, tarPath, map[string]testTarEntry{
		"go/VERSION":        {body: goToolchainVersion + "\n", mode: 0o644},
		"go/bin/" + binName: {body: "stub", mode: 0o755},
	})
	dest := filepath.Join(dir, "out")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractGoArchive(tarPath, "go1.23.5.linux-amd64.tar.gz", dest); err != nil {
		t.Fatal(err)
	}
	if !goToolchainReady(dest) {
		t.Fatal("extracted fake toolchain is not ready")
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(managedGoBin(dest)); err != nil || st.Mode()&0o111 == 0 {
			t.Fatalf("go binary should be executable: err=%v mode=%v", err, st.Mode())
		}
	}
}

// TestGoToolchainRealDownload 只在显式设置 CHPP_TEST_REAL_GO_DOWNLOAD=1 时运行（真实下载约 80MB）。
func TestGoToolchainRealDownload(t *testing.T) {
	if os.Getenv("CHPP_TEST_REAL_GO_DOWNLOAD") != "1" {
		t.Skip("set CHPP_TEST_REAL_GO_DOWNLOAD=1 to run real Go toolchain download test")
	}
	base := t.TempDir()
	t.Setenv("CHPP_TOOLCHAINS_DIR", base)
	installDir := managedGoInstallDir()
	var stderr bytes.Buffer
	if err := downloadAndInstallGo(&stderr, installDir); err != nil {
		t.Fatalf("download failed: %v\n%s", err, stderr.String())
	}
	if !goToolchainReady(installDir) {
		t.Fatalf("downloaded toolchain not ready\n%s", stderr.String())
	}
	out, err := exec.Command(managedGoBin(installDir), "version").CombinedOutput()
	if err != nil {
		t.Fatalf("downloaded go cannot run: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), goToolchainVersion+" ") {
		t.Fatalf("unexpected go version: %s", out)
	}
	t.Logf("go version: %s", strings.TrimSpace(string(out)))

	// 端到端：用自动下载的 Go 编译一个脚本（不依赖系统 PATH 里的 Go）
	srcPath := filepath.Join(base, "hello_tc.chpp")
	if err := os.WriteFile(srcPath, []byte("print(\"tc-ok\")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(base, "hello_tc.exe")
	var aotOut, aotErr bytes.Buffer
	if code := cmdAOT([]string{srcPath, "-o", outPath}, &aotOut, &aotErr); code != 0 {
		t.Fatalf("cmdAOT with downloaded toolchain failed code=%d\nstdout:\n%s\nstderr:\n%s", code, aotOut.String(), aotErr.String())
	}
	runOut, err := exec.Command(outPath).CombinedOutput()
	if err != nil {
		t.Fatalf("run AOT binary built by downloaded toolchain: %v\n%s", err, runOut)
	}
	if strings.TrimSpace(string(runOut)) != "tc-ok" {
		t.Fatalf("unexpected AOT output: %q", string(runOut))
	}
}

func createTestZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

type testTarEntry struct {
	body string
	mode int64
}

func createTestTarGz(t *testing.T, path string, files map[string]testTarEntry) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	for name, ent := range files {
		hdr := &tar.Header{Name: name, Mode: ent.mode, Size: int64(len(ent.body)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, ent.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
