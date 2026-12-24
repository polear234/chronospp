package interpreter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePackageModuleMainArray(t *testing.T) {
	base := t.TempDir()
	t.Setenv("CHMM_PACKAGES_DIR", base)
	pkgDir := filepath.Join(base, "newpkg")
	if err := os.MkdirAll(filepath.Join(pkgDir, "main"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"newpkg","import":"newpkg","version":[1,0,0],"main":["main/entry.chpp","main/sub.chpp"],"requires":[]}`
	if err := os.WriteFile(filepath.Join(pkgDir, "chm.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(pkgDir, "main", "entry.chpp")
	sub := filepath.Join(pkgDir, "main", "sub.chpp")
	for _, p := range []string{entry, sub} {
		if err := os.WriteFile(p, []byte("fn f() {\n    return 1\n}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := resolveModulePathPackage("newpkg")
	if filepath.Clean(got) != entry {
		t.Fatalf("resolveModulePathPackage(newpkg) = %q, want %q", got, entry)
	}
	gotSub := resolveModulePathPackage("newpkg/main/sub")
	if filepath.Clean(gotSub) != sub {
		t.Fatalf("resolveModulePathPackage(newpkg/main/sub) = %q, want %q", gotSub, sub)
	}
}
