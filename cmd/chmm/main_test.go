package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildChm(t *testing.T, manifest map[string]any, files map[string]string) []byte {
	t.Helper()
	if manifest != nil {
		b, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		if files == nil {
			files = map[string]string{}
		}
		if _, ok := files["chm.json"]; !ok {
			files["chm.json"] = string(b)
		}
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func buildZipChm(t *testing.T, manifest map[string]any, files map[string]string) []byte {
	t.Helper()
	if manifest != nil {
		b, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		if files == nil {
			files = map[string]string{}
		}
		if _, ok := files["chm.json"]; !ok {
			files["chm.json"] = string(b)
		}
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func setupTempPackages(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "packages")
	t.Setenv("CHMM_PACKAGES_DIR", dir)
	t.Setenv("CHMM_REPO", "")
	t.Setenv("CHMM_GITHUB_API", "")
	return dir
}

func TestInstallURLRemoveUpdate(t *testing.T) {
	pkgs := setupTempPackages(t)
	v1 := buildChm(t, map[string]any{
		"name": "demo", "import": "demo_mod", "version": "1.0.0",
		"main": "index.chpp", "description": "demo package",
	}, map[string]string{"index.chpp": "print(1)\n"})
	v2 := buildChm(t, map[string]any{
		"name": "demo", "import": "demo_mod", "version": "1.1.0",
		"main": "index.chpp",
	}, map[string]string{"index.chpp": "print(2)\n"})
	var payload = v1
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(payload)
	}))
	defer srv.Close()

	code, out, errOut := runCLI(t, "--install", srv.URL+"/demo.chm")
	if code != 0 {
		t.Fatalf("install failed code=%d out=%s err=%s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(pkgs, "demo_mod", "chm.json")); err != nil {
		t.Fatalf("import directory not installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(pkgs, "demo")); !os.IsNotExist(err) {
		t.Fatalf("package should be installed under import name, not package name")
	}
	code, out, _ = runCLI(t, "--list")
	if code != 0 || !strings.Contains(out, "demo") || !strings.Contains(out, "demo_mod") {
		t.Fatalf("list output unexpected: code=%d out=%s", code, out)
	}
	code, out, _ = runCLI(t, "--info", "demo")
	if code != 0 || !strings.Contains(out, "1.0.0") || !strings.Contains(out, "demo_mod") {
		t.Fatalf("info output unexpected: code=%d out=%s", code, out)
	}

	payload = v2
	code, out, errOut = runCLI(t, "--update", "demo")
	if code != 0 {
		t.Fatalf("update failed code=%d out=%s err=%s", code, out, errOut)
	}
	mf, err := readManifestFile(filepath.Join(pkgs, "demo_mod", "chm.json"))
	if err != nil || mf.Version != "1.1.0" {
		t.Fatalf("update did not replace files: %v %#v", err, mf)
	}
	code, out, _ = runCLI(t, "--update", "demo")
	if code != 0 || !strings.Contains(out, "up to date") {
		t.Fatalf("second update unexpected: code=%d out=%s", code, out)
	}
	code, _, errOut = runCLI(t, "--remove", "demo")
	if code != 0 {
		t.Fatalf("remove failed: %s", errOut)
	}
	if _, err := os.Stat(filepath.Join(pkgs, "demo_mod")); !os.IsNotExist(err) {
		t.Fatalf("package dir still exists after remove")
	}
	code, _, _ = runCLI(t, "--remove", "demo")
	if code != 1 {
		t.Fatalf("removing missing package should fail, got %d", code)
	}
}

func TestInstallFromRepoAndDependencies(t *testing.T) {
	pkgs := setupTempPackages(t)
	dep := buildChm(t, map[string]any{
		"name": "dep", "import": "dep", "version": "1.2.0", "main": "index.chpp",
	}, map[string]string{"index.chpp": "fn f() { return 1 }\n"})
	mainPkg := buildChm(t, map[string]any{
		"name": "mainpkg", "import": "mainpkg", "version": "2.0.0", "main": "index.chpp",
		"requires": map[string]string{"dep": ">=1.0.0"},
	}, map[string]string{"index.chpp": "import \"dep\"\nprint(dep.f())\n"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/packages/mainpkg/mainpkg.chm"):
			w.Write(mainPkg)
		case strings.HasSuffix(r.URL.Path, "/packages/dep/dep.chm"):
			w.Write(dep)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("CHMM_GITHUB_API", srv.URL)
	t.Setenv("CHMM_REPO", "owner/repo")

	code, out, errOut := runCLI(t, "--install", "mainpkg")
	if code != 0 {
		t.Fatalf("repo install failed code=%d out=%s err=%s", code, out, errOut)
	}
	for _, d := range []string{"mainpkg", "dep"} {
		if _, err := os.Stat(filepath.Join(pkgs, d, "chm.json")); err != nil {
			t.Fatalf("expected %s installed: %v", d, err)
		}
	}
	reg, err := loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if reg.Packages["mainpkg"].SourceType != "repo" || reg.Packages["dep"].Version != "1.2.0" {
		t.Fatalf("registry entries unexpected: %#v", reg.Packages)
	}
}

func TestRejectMissingChmJSON(t *testing.T) {
	pkgs := setupTempPackages(t)
	bad := buildChm(t, nil, map[string]string{
		"manifest.json": `{"name":"old","version":"1.0.0","main":"index.chpp"}`,
		"index.chpp":    "print(1)\n",
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(bad)
	}))
	defer srv.Close()
	code, _, errOut := runCLI(t, "--install", srv.URL+"/old.chm")
	if code == 0 {
		t.Fatalf("package without chm.json must fail")
	}
	if !strings.Contains(errOut, "chm.json") {
		t.Fatalf("error should mention chm.json, got: %s", errOut)
	}
	if _, err := os.Stat(filepath.Join(pkgs, "old")); !os.IsNotExist(err) {
		t.Fatalf("failed install must not leave package directory")
	}
	entries, _ := os.ReadDir(pkgs)
	for _, e := range entries {
		if e.IsDir() {
			t.Fatalf("failed install left temp dir: %s", e.Name())
		}
	}
}

func TestRejectInvalidManifestAndArchive(t *testing.T) {
	setupTempPackages(t)
	cases := []struct {
		name     string
		manifest map[string]any
		files    map[string]string
		wantErr  string
	}{
		{
			name:     "missing import",
			manifest: map[string]any{"name": "p", "version": "1.0.0", "main": "index.chpp"},
			files:    map[string]string{"index.chpp": "print(1)\n"},
			wantErr:  "import",
		},
		{
			name:     "bad import name",
			manifest: map[string]any{"name": "p", "import": "../evil", "version": "1.0.0", "main": "index.chpp"},
			files:    map[string]string{"index.chpp": "print(1)\n"},
			wantErr:  "import",
		},
		{
			name:     "missing main file",
			manifest: map[string]any{"name": "p", "import": "p", "version": "1.0.0", "main": "missing.chpp"},
			files:    map[string]string{"index.chpp": "print(1)\n"},
			wantErr:  "main",
		},
		{
			name:     "path traversal",
			manifest: map[string]any{"name": "p", "import": "p", "version": "1.0.0", "main": "index.chpp"},
			files:    map[string]string{"index.chpp": "print(1)\n", "../evil.txt": "x"},
			wantErr:  "invalid path",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := buildChm(t, tc.manifest, tc.files)
			path := filepath.Join(t.TempDir(), "bad.chm")
			if err := os.WriteFile(path, bad, 0o644); err != nil {
				t.Fatal(err)
			}
			code, _, errOut := runCLI(t, "--install", path)
			if code == 0 {
				t.Fatalf("expected failure for %s", tc.name)
			}
			if !strings.Contains(errOut, tc.wantErr) {
				t.Fatalf("error %q should contain %q", errOut, tc.wantErr)
			}
		})
	}
}

func TestImportNameConflict(t *testing.T) {
	pkgs := setupTempPackages(t)
	p1 := buildChm(t, map[string]any{"name": "one", "import": "shared", "version": "1.0.0", "main": "index.chpp"},
		map[string]string{"index.chpp": "print(1)\n"})
	p2 := buildChm(t, map[string]any{"name": "two", "import": "shared", "version": "1.0.0", "main": "index.chpp"},
		map[string]string{"index.chpp": "print(2)\n"})
	dir := t.TempDir()
	path1 := filepath.Join(dir, "one.chm")
	path2 := filepath.Join(dir, "two.chm")
	os.WriteFile(path1, p1, 0o644)
	os.WriteFile(path2, p2, 0o644)
	if code, _, errOut := runCLI(t, "--install", path1); code != 0 {
		t.Fatalf("first install failed: %s", errOut)
	}
	code, _, errOut := runCLI(t, "--install", path2)
	if code == 0 {
		t.Fatalf("conflicting import name must fail")
	}
	if !strings.Contains(errOut, "already used") {
		t.Fatalf("unexpected error: %s", errOut)
	}
	mf, err := readManifestFile(filepath.Join(pkgs, "shared", "chm.json"))
	if err != nil || mf.Name != "one" {
		t.Fatalf("existing install was modified: %v %#v", err, mf)
	}
}

func TestVersionSatisfies(t *testing.T) {
	tests := []struct {
		version, constraint string
		want                bool
	}{
		{"1.2.3", "*", true},
		{"1.2.3", ">=1.0.0 <2.0.0", true},
		{"2.0.0", ">=1.0.0 <2.0.0", false},
		{"1.5.0", "^1.2.0", true},
		{"2.0.0", "^1.2.0", false},
		{"1.2.9", "~1.2.0", true},
		{"1.3.0", "~1.2.0", false},
		{"1.2.3", "1.2.3", true},
		{"1.2.3", "1.2.4", false},
	}
	for _, tt := range tests {
		if got := versionSatisfies(tt.version, tt.constraint); got != tt.want {
			t.Errorf("versionSatisfies(%q, %q) = %v, want %v", tt.version, tt.constraint, got, tt.want)
		}
	}
}

func TestNormalizeArchivePath(t *testing.T) {
	for _, ok := range []string{"chm.json", "./index.chpp", "src/a.chpp"} {
		if _, _, err := normalizeArchivePath(ok); err != nil {
			t.Errorf("path %q should be accepted: %v", ok, err)
		}
	}
	for _, bad := range []string{"../x", "/abs", "a/../../b", `a\..\b`, "C:/x"} {
		if _, _, err := normalizeArchivePath(bad); err == nil {
			t.Errorf("path %q should be rejected", bad)
		}
	}
}

func TestBadGzip(t *testing.T) {
	setupTempPackages(t)
	path := filepath.Join(t.TempDir(), "bad.chm")
	os.WriteFile(path, []byte("not a chm"), 0o644)
	code, _, errOut := runCLI(t, "--install", path)
	if code == 0 || !strings.Contains(errOut, ".chm") {
		t.Fatalf("bad archive should fail with .chm error, code=%d err=%s", code, errOut)
	}
}

func TestUsageAndUnknown(t *testing.T) {
	if code, out, _ := runCLI(t, "--help"); code != 0 || !strings.Contains(out, "--install") {
		t.Fatalf("help unexpected: code=%d out=%s", code, out)
	}
	if code, _, _ := runCLI(t, "--nope"); code != 2 {
		t.Fatalf("unknown arg should exit 2, got %d", code)
	}
	_ = fmt.Sprint("")
}

func TestInstallZipNewFormat(t *testing.T) {
	pkgs := setupTempPackages(t)
	manifest := map[string]any{
		"name": "example", "import": "example",
		"version":      []any{1, 0, 0},
		"main":         []string{"main/example.chpp", "main/extra.chpp"},
		"requires":     []string{},
		"descriptions": []string{"README.md", "descriptions/other_descriptions.md"},
	}
	files := map[string]string{
		"main/example.chpp":                  "fn greet() {\n    return \"hello\"\n}\n",
		"main/extra.chpp":                    "fn extra() {\n    return 1\n}\n",
		"README.md":                          "# Example\nread me\n",
		"descriptions/other_descriptions.md": "Other docs\n",
	}
	data := buildZipChm(t, manifest, files)
	path := filepath.Join(t.TempDir(), "example.chm")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, "--install", path)
	if code != 0 {
		t.Fatalf("ZIP install failed code=%d out=%s err=%s", code, out, errOut)
	}
	installed := filepath.Join(pkgs, "example")
	for _, rel := range []string{"chm.json", "main/example.chpp", "main/extra.chpp", "README.md", "descriptions/other_descriptions.md"} {
		if _, err := os.Stat(filepath.Join(installed, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("installed package missing %s: %v", rel, err)
		}
	}
	mf, err := readManifestFile(filepath.Join(installed, "chm.json"))
	if err != nil {
		t.Fatal(err)
	}
	if mf.Version != "1.0.0" {
		t.Fatalf("version array not normalized: %q", mf.Version)
	}
	if mf.Main != "main/example.chpp" || len(mf.Mains) != 2 || mf.Mains[1] != "main/extra.chpp" {
		t.Fatalf("main array unexpected: main=%q mains=%v", mf.Main, mf.Mains)
	}
	if len(mf.Requires) != 0 {
		t.Fatalf("requires array should be empty: %v", mf.Requires)
	}
	if len(mf.Descriptions) != 2 {
		t.Fatalf("descriptions unexpected: %v", mf.Descriptions)
	}
	code, out, errOut = runCLI(t, "--info", "example")
	if code != 0 {
		t.Fatalf("info failed code=%d err=%s", code, errOut)
	}
	for _, want := range []string{"1.0.0", "import: example", "descriptions:", "README.md", "# Example", "descriptions/other_descriptions.md", "Other docs"} {
		if !strings.Contains(out, want) {
			t.Fatalf("info output missing %q:\n%s", want, out)
		}
	}
}

func TestInstallZipValidation(t *testing.T) {
	setupTempPackages(t)
	cases := []struct {
		name     string
		manifest map[string]any
		files    map[string]string
		wantErr  string
	}{
		{
			name: "missing second main entry",
			manifest: map[string]any{
				"name": "p", "import": "p", "version": []any{1, 0, 0},
				"main": []string{"main/a.chpp", "main/missing.chpp"},
			},
			files:   map[string]string{"main/a.chpp": "print(1)\n"},
			wantErr: "main",
		},
		{
			name: "missing description file",
			manifest: map[string]any{
				"name": "p", "import": "p", "version": []any{1, 0, 0},
				"main": []string{"main/a.chpp"}, "descriptions": []string{"README.md"},
			},
			files:   map[string]string{"main/a.chpp": "print(1)\n"},
			wantErr: "descriptions",
		},
		{
			name: "malformed json",
			files: map[string]string{
				"chm.json":    "{\n  \"name\": \"p\",\n  \"version\": [1,0,0]\n  \"main\": [\"a.chpp\"]\n}",
				"main/a.chpp": "print(1)\n",
			},
			wantErr: "chm.json",
		},
		{
			name: "bad version element",
			manifest: map[string]any{
				"name": "p", "import": "p", "version": []any{"x", 0, 0},
				"main": []string{"main/a.chpp"},
			},
			files:   map[string]string{"main/a.chpp": "print(1)\n"},
			wantErr: "version",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := buildZipChm(t, tc.manifest, tc.files)
			path := filepath.Join(t.TempDir(), "bad.chm")
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
			code, _, errOut := runCLI(t, "--install", path)
			if code == 0 {
				t.Fatalf("expected failure for %s", tc.name)
			}
			if !strings.Contains(errOut, tc.wantErr) {
				t.Fatalf("error %q should contain %q", errOut, tc.wantErr)
			}
		})
	}
}

func TestInstallZipRequiresArray(t *testing.T) {
	pkgs := setupTempPackages(t)
	dep := buildZipChm(t, map[string]any{
		"name": "dep", "import": "dep", "version": []any{1, 2, 0},
		"main": []string{"main/dep.chpp"}, "requires": []string{},
	}, map[string]string{"main/dep.chpp": "fn f() {\n    return 1\n}\n"})
	mainPkg := buildZipChm(t, map[string]any{
		"name": "mainpkg", "import": "mainpkg", "version": []any{2, 0, 0},
		"main": []string{"main/mainpkg.chpp"}, "requires": []string{"dep"},
	}, map[string]string{"main/mainpkg.chpp": "import \"dep\"\nprint(dep.f())\n"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/packages/mainpkg/mainpkg.chm"):
			w.Write(mainPkg)
		case strings.HasSuffix(r.URL.Path, "/packages/dep/dep.chm"):
			w.Write(dep)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("CHMM_GITHUB_API", srv.URL)
	t.Setenv("CHMM_REPO", "owner/repo")
	code, out, errOut := runCLI(t, "--install", "mainpkg")
	if code != 0 {
		t.Fatalf("repo ZIP install failed code=%d out=%s err=%s", code, out, errOut)
	}
	for _, dir := range []string{"mainpkg", "dep"} {
		if _, err := os.Stat(filepath.Join(pkgs, dir, "chm.json")); err != nil {
			t.Fatalf("expected %s installed: %v", dir, err)
		}
	}
	mf, err := readManifestFile(filepath.Join(pkgs, "mainpkg", "chm.json"))
	if err != nil || mf.Requires["dep"] != "*" || mf.Version != "2.0.0" {
		t.Fatalf("mainpkg manifest unexpected: %v %#v", err, mf)
	}
	reg, err := loadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if reg.Packages["dep"].Version != "1.2.0" || reg.Packages["mainpkg"].Version != "2.0.0" {
		t.Fatalf("registry versions unexpected: %#v", reg.Packages)
	}
}
