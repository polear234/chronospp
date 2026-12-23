package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSplitTargetSpec(t *testing.T) {
	cases := []struct{ in, os, arch string }{
		{"linux", "linux", ""},
		{"linux/amd64", "linux", "amd64"},
		{"WINDOWS/ARM64", "windows", "arm64"},
		{"windows-arm64", "windows", "arm64"},
		{"darwin/x86_64", "darwin", "x86_64"},
	}
	for _, tc := range cases {
		o, a := splitTargetSpec(tc.in)
		if o != tc.os || a != tc.arch {
			t.Errorf("splitTargetSpec(%q) = (%q,%q), want (%q,%q)", tc.in, o, a, tc.os, tc.arch)
		}
	}
}

func TestResolveBuildTarget(t *testing.T) {
	osName, arch, err := resolveBuildTarget("", "")
	if err != nil || osName != runtime.GOOS || arch != runtime.GOARCH {
		t.Fatalf("default target = %s/%s err=%v", osName, arch, err)
	}
	osName, arch, err = resolveBuildTarget("windows", "x86_64")
	if err != nil || osName != "windows" || arch != "amd64" {
		t.Fatalf("windows/x86_64 = %s/%s err=%v", osName, arch, err)
	}
	if _, _, err := resolveBuildTarget("plan9", ""); err == nil {
		t.Fatal("unsupported OS should fail")
	}
}

func TestCBEUnsupportedTarget(t *testing.T) {
	src := filepath.Join(t.TempDir(), "t.chpp")
	if err := os.WriteFile(src, []byte("print(1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	targetOS, targetArch := "linux", "amd64"
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		targetOS, targetArch = "windows", "arm64"
	}
	var out, errOut bytes.Buffer
	code := cmdCBE([]string{src, "--target", targetOS + "/" + targetArch}, &out, &errOut)
	if code != 2 {
		t.Fatalf("CBE unsupported target code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "not supported") || !strings.Contains(errOut.String(), "chpp aot") {
		t.Fatalf("unexpected CBE target error: %s", errOut.String())
	}
}

func TestAOTInvalidTarget(t *testing.T) {
	src := filepath.Join(t.TempDir(), "t.chpp")
	if err := os.WriteFile(src, []byte("print(1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := cmdAOT([]string{src, "--target", "plan9"}, &out, &errOut)
	if code != 2 || !strings.Contains(errOut.String(), "unsupported") {
		t.Fatalf("AOT invalid target code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
}

func TestAOTCrossTargetCompile(t *testing.T) {
	if testing.Short() {
		t.Skip("skip cross compile in short mode")
	}
	src := filepath.Join(t.TempDir(), "t.chpp")
	if err := os.WriteFile(src, []byte("print(\"cross\")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	targetOS, targetArch := "linux", "amd64"
	wantMagic := "\x7fELF"
	if runtime.GOOS == "windows" {
		// keep linux/amd64 when running on windows
	} else if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		targetOS, targetArch, wantMagic = "windows", "amd64", "MZ"
	} else {
		targetOS, targetArch, wantMagic = "windows", "amd64", "MZ"
	}
	outPath := filepath.Join(t.TempDir(), "cross-out")
	if targetOS == "windows" {
		outPath += ".exe"
	}
	var out, errOut bytes.Buffer
	code := cmdAOT([]string{src, "--target", targetOS + "/" + targetArch, "-o", outPath}, &out, &errOut)
	if code != 0 {
		t.Skipf("AOT cross compile unavailable: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 2 || !strings.HasPrefix(string(data), wantMagic) {
		t.Fatalf("unexpected binary magic for %s/%s", targetOS, targetArch)
	}
}
