package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTestChm(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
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

func makeTestZipChm(t *testing.T, files map[string]string) []byte {
	t.Helper()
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

func TestChppPackAndInstallChmJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	srcDir := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"packdemo","import":"packdemo_mod","version":"1.2.3","main":"index.chpp"}`
	if err := os.WriteFile(filepath.Join(srcDir, "chm.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "index.chpp"), []byte("fn value() {\n    return 42\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	chmPath := filepath.Join(t.TempDir(), "packdemo.chm")
	var out, errOut bytes.Buffer
	if code := cmdPack([]string{srcDir, "-o", chmPath}, &out, &errOut); code != 0 {
		t.Fatalf("pack failed code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := cmdInstall([]string{chmPath}, &out, &errOut); code != 0 {
		t.Fatalf("install failed code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	installed := filepath.Join(packagesDir(), "packdemo_mod")
	if _, err := os.Stat(filepath.Join(installed, "chm.json")); err != nil {
		t.Fatalf("installed package missing chm.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(installed, "index.chpp")); err != nil {
		t.Fatalf("installed package missing index.chpp: %v", err)
	}
	if mf, err := readPackageManifest(installed); err != nil || mf.Import != "packdemo_mod" || mf.Version != "1.2.3" {
		t.Fatalf("unexpected installed manifest: %v %#v", err, mf)
	}
}

func TestChppInstallRejectsMissingChmJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	legacy := makeTestChm(t, map[string]string{
		"manifest.json": `{"name":"oldpkg","version":"1.0.0","main":"index.chpp"}`,
		"index.chpp":    "print(1)\n",
	})
	path := filepath.Join(t.TempDir(), "old.chm")
	if err := os.WriteFile(path, legacy, 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := cmdInstall([]string{path}, &out, &errOut)
	if code == 0 || !strings.Contains(errOut.String(), "chm.json") {
		t.Fatalf("legacy manifest-only package must fail: code=%d err=%s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(packagesDir(), "oldpkg")); !os.IsNotExist(err) {
		t.Fatalf("failed install should not create package dir")
	}
}

func TestAOTResolvePackageChmJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	pkgDir := filepath.Join(home, ".chronos", "packages", "aot_pkg")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "chm.json"), []byte(`{"name":"aotpkg","import":"aot_pkg","version":"1.0.0","main":"entry.chr"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "entry.chr"), []byte("fn x() { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok := aotResolvePackageModule("aot_pkg")
	if !ok || filepath.Clean(got) != filepath.Join(pkgDir, "entry.chr") {
		t.Fatalf("aotResolvePackageModule = %q, %v", got, ok)
	}
}

func TestPackagesDirOverrideForImports(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CHMM_PACKAGES_DIR", dir)
	if got := packagesDir(); filepath.Clean(got) != filepath.Clean(dir) {
		t.Fatalf("packagesDir() = %q, want %q", got, dir)
	}
	pkgDir := filepath.Join(dir, "envpkg")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "chm.json"), []byte(`{"name":"envpkg","import":"envpkg","version":"1.0.0","main":"entry.chr"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "entry.chr"), []byte("fn x() { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok := aotResolvePackageModule("envpkg")
	if !ok || filepath.Clean(got) != filepath.Join(pkgDir, "entry.chr") {
		t.Fatalf("aotResolvePackageModule with CHMM_PACKAGES_DIR = %q, %v", got, ok)
	}
}

func TestChppPackZipNewFormatAndInstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	srcDir := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(filepath.Join(srcDir, "main"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srcDir, "descriptions"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "name": "zipdemo",
  "import": "zipdemo_mod",
  "version": [1, 2, 3],
  "main": ["main/entry.chpp", "main/extra.chpp"],
  "requires": [],
  "descriptions": ["README.md", "descriptions/other.md"]
}
`
	files := map[string]string{
		"chm.json":              manifest,
		"main/entry.chpp":       "fn value() {\n    return 42\n}\n",
		"main/extra.chpp":       "fn other() {\n    return 7\n}\n",
		"README.md":             "# zipdemo\n",
		"descriptions/other.md": "more docs\n",
	}
	for rel, content := range files {
		if err := os.WriteFile(filepath.Join(srcDir, filepath.FromSlash(rel)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	chmPath := filepath.Join(t.TempDir(), "zipdemo.chm")
	var out, errOut bytes.Buffer
	if code := cmdPack([]string{srcDir, "-o", chmPath}, &out, &errOut); code != 0 {
		t.Fatalf("pack failed code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	raw, err := os.ReadFile(chmPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 4 || string(raw[:4]) != "PK\x03\x04" {
		t.Fatalf("chpp pack did not produce a ZIP archive, head=%x", raw[:minInt(4, len(raw))])
	}
	out.Reset()
	errOut.Reset()
	if code := cmdInstall([]string{chmPath}, &out, &errOut); code != 0 {
		t.Fatalf("install failed code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	installed := filepath.Join(packagesDir(), "zipdemo_mod")
	mf, err := readPackageManifest(installed)
	if err != nil {
		t.Fatal(err)
	}
	if mf.Name != "zipdemo" || mf.Import != "zipdemo_mod" || mf.Version != "1.2.3" {
		t.Fatalf("normalized manifest unexpected: %#v", mf)
	}
	if mf.Main != "main/entry.chpp" || len(mf.Mains) != 2 || mf.Mains[1] != "main/extra.chpp" {
		t.Fatalf("main array not preserved: main=%q mains=%v", mf.Main, mf.Mains)
	}
	if len(mf.Descriptions) != 2 || mf.Descriptions[0] != "README.md" || mf.Descriptions[1] != "descriptions/other.md" {
		t.Fatalf("descriptions not parsed: %v", mf.Descriptions)
	}
	got, ok := aotResolvePackageModule("zipdemo_mod")
	want := filepath.Join(installed, "main", "entry.chpp")
	if !ok || filepath.Clean(got) != want {
		t.Fatalf("aotResolvePackageModule = %q, %v; want %q", got, ok, want)
	}
	gotSub, okSub := aotResolvePackageModule("zipdemo_mod/main/extra")
	wantSub := filepath.Join(installed, "main", "extra.chpp")
	if !okSub || filepath.Clean(gotSub) != wantSub {
		t.Fatalf("subpath resolver = %q, %v; want %q", gotSub, okSub, wantSub)
	}
}

func TestChppInstallLegacyTarGzCompatibility(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	legacy := makeTestChm(t, map[string]string{
		"chm.json":   `{"name":"legacyzip","import":"legacy_mod","version":"0.9.0","main":"index.chpp","requires":{}}`,
		"index.chpp": "fn v() {\n    return 1\n}\n",
	})
	path := filepath.Join(t.TempDir(), "legacy.chm")
	if err := os.WriteFile(path, legacy, 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := cmdInstall([]string{path}, &out, &errOut); code != 0 {
		t.Fatalf("legacy install failed code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	mf, err := readPackageManifest(filepath.Join(packagesDir(), "legacy_mod"))
	if err != nil || mf.Version != "0.9.0" || mf.Main != "index.chpp" {
		t.Fatalf("legacy manifest unexpected: %v %#v", err, mf)
	}
}

func TestChppInstallRejectsMalformedJSONInZip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	bad := makeTestZipChm(t, map[string]string{
		"chm.json": `{
  "name": "bad",
  "import": "bad",
  "version": [1,0,0]
  "main": ["main/bad.chpp"],
  "requires": []
}`,
		"main/bad.chpp": "print(1)\n",
	})
	path := filepath.Join(t.TempDir(), "bad.chm")
	if err := os.WriteFile(path, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := cmdInstall([]string{path}, &out, &errOut); code == 0 {
		t.Fatalf("malformed JSON in ZIP must fail")
	}
	if !strings.Contains(errOut.String(), "chm.json") {
		t.Fatalf("error should mention chm.json, got: %s", errOut.String())
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
