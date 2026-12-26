//go:build !js

package main

import (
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

const (
	chmmRepo       = "polear234/chronospp-model-manager"
	chmmDisableEnv = "CHPP_NO_CHMM_AUTOINSTALL"
	chmmMaxBytes   = 64 << 20
)

// ensureChmm makes sure the chmm package manager is available. When chmm is
// missing, it downloads the latest standalone release next to chpp (or into a
// per-user fallback directory) without invoking a shell script.
func ensureChmm(stderr io.Writer) {
	if envEnabled(chmmDisableEnv) {
		return
	}
	if findChmm() != "" {
		return
	}

	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	targetDir := chooseChmmDir(exeDir)
	if targetDir == "" {
		fmt.Fprintf(stderr, "warning: chmm is not installed and no writable install directory was found\n")
		return
	}
	target := filepath.Join(targetDir, chmmExeName())
	url := strings.TrimSpace(os.Getenv("CHPP_CHMM_URL"))
	if url == "" {
		url = fmt.Sprintf("https://github.com/%s/releases/latest/download/%s", chmmRepo, chmmAssetName(runtime.GOOS, runtime.GOARCH))
	}
	fmt.Fprintf(stderr, "chmm not found; installing latest chmm from %s ...\n", url)
	if err := downloadChmm(url, target); err != nil {
		fmt.Fprintf(stderr, "warning: could not install chmm: %v\n", err)
		fmt.Fprintf(stderr, "  install chmm manually from https://github.com/%s/releases\n", chmmRepo)
		return
	}
	if err := verifyChmm(target); err != nil {
		_ = os.Remove(target)
		fmt.Fprintf(stderr, "warning: downloaded chmm could not be verified: %v\n", err)
		return
	}
	fmt.Fprintf(stderr, "chmm installed: %s\n", target)
}

func envEnabled(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func chmmExeName() string {
	if runtime.GOOS == "windows" {
		return "chmm.exe"
	}
	return "chmm"
}

func chmmAssetName(goos, goarch string) string {
	name := "chmm-" + goos + "-" + goarch
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

func findChmm() string {
	if p, err := exec.LookPath(chmmExeName()); err == nil {
		return p
	}
	dirs := []string{}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".chronos", "bin"),
			filepath.Join(home, ".local", "bin"),
		)
	}
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dirs = append(dirs, filepath.Join(local, "chmm"))
		}
	}
	return findChmmInDirs(dirs)
}

func findChmmInDirs(dirs []string) string {
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, chmmExeName())
		fi, err := os.Stat(p)
		if err != nil || fi.IsDir() {
			continue
		}
		if runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 == 0 {
			continue
		}
		return p
	}
	return ""
}

func chooseChmmDir(exeDir string) string {
	candidates := []string{}
	if exeDir != "" {
		candidates = append(candidates, exeDir)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, ".chronos", "bin"))
	}
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			candidates = append(candidates, filepath.Join(local, "chmm"))
		}
	}
	for _, dir := range candidates {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			continue
		}
		if dirWritable(dir) {
			return dir
		}
	}
	return ""
}

func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".chmm-write-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func downloadChmm(url, target string) error {
	client := &http.Client{Timeout: 45 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Chronospp/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".chmm-download-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	n, copyErr := io.Copy(tmp, io.LimitReader(resp.Body, chmmMaxBytes+1))
	closeErr := tmp.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n == 0 {
		return fmt.Errorf("download returned an empty file")
	}
	if n > chmmMaxBytes {
		return fmt.Errorf("chmm download exceeds %d MB", chmmMaxBytes>>20)
	}
	if err := os.Chmod(tmpName, 0o755); err != nil && runtime.GOOS != "windows" {
		return err
	}
	_ = os.Remove(target)
	return os.Rename(tmpName, target)
}

func verifyChmm(path string) error {
	cmd := exec.Command(path, "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	if !strings.HasPrefix(strings.TrimSpace(string(out)), "chmm ") {
		return fmt.Errorf("unexpected version output: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
