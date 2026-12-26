//go:build !js

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestChmmAssetName(t *testing.T) {
	cases := []struct {
		goos, goarch string
		want         string
	}{
		{"linux", "amd64", "chmm-linux-amd64"},
		{"linux", "arm64", "chmm-linux-arm64"},
		{"darwin", "arm64", "chmm-darwin-arm64"},
		{"windows", "amd64", "chmm-windows-amd64.exe"},
		{"windows", "arm64", "chmm-windows-arm64.exe"},
	}
	for _, tc := range cases {
		if got := chmmAssetName(tc.goos, tc.goarch); got != tc.want {
			t.Errorf("chmmAssetName(%q, %q) = %q, want %q", tc.goos, tc.goarch, got, tc.want)
		}
	}
}

func TestFindChmmInDirs(t *testing.T) {
	dir := t.TempDir()
	if got := findChmmInDirs([]string{dir}); got != "" {
		t.Fatalf("empty directory unexpectedly found %q", got)
	}
	p := filepath.Join(dir, chmmExeName())
	if err := os.WriteFile(p, []byte("chmm"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := findChmmInDirs([]string{dir}); got != p {
		t.Fatalf("findChmmInDirs = %q, want %q", got, p)
	}
}

func TestDownloadChmm(t *testing.T) {
	want := []byte("fake-chmm-binary")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chmm" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(want)
	}))
	defer srv.Close()

	target := filepath.Join(t.TempDir(), chmmExeName())
	if err := downloadChmm(srv.URL+"/chmm", target); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("downloaded content = %q, want %q", got, want)
	}

	if err := downloadChmm(srv.URL+"/missing", filepath.Join(t.TempDir(), chmmExeName())); err == nil {
		t.Fatal("expected 404 download to fail")
	}

	// An empty response must not replace a target with an empty file.
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "")
	}))
	defer empty.Close()
	if err := downloadChmm(empty.URL, filepath.Join(t.TempDir(), chmmExeName())); err == nil {
		t.Fatal("expected empty download to fail")
	}
}

func TestEnvEnabled(t *testing.T) {
	for _, v := range []string{"1", "true", "YES", "on"} {
		t.Setenv(chmmDisableEnv, v)
		if !envEnabled(chmmDisableEnv) {
			t.Errorf("envEnabled(%q) = false, want true", v)
		}
	}
	for _, v := range []string{"", "0", "false", "off"} {
		t.Setenv(chmmDisableEnv, v)
		if envEnabled(chmmDisableEnv) {
			t.Errorf("envEnabled(%q) = true, want false", v)
		}
	}
}
