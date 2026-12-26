package cbackend

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed third_party/libbf/libbf.c
var libbfSource string

//go:embed third_party/libbf/libbf.h
var libbfHeader string

//go:embed third_party/libbf/cutils.c
var cutilsSource string

//go:embed third_party/libbf/cutils.h
var cutilsHeader string

// The vendored libbf/cutils sources include each other by their upstream
// names. Generated programs use prefixed names so `--emit-c` never clobbers
// unrelated files in the user's directory.
const bigSupportTinyC = `#ifdef __TINYC__
/* TinyCC does not provide GCC's bit-counting builtins; libbf's cutils.h uses
   them in static inline helpers. */
int __builtin_clz(unsigned x) {
    int n = 0;
    if (x == 0) return 32;
    while (!(x & 0x80000000u)) { x <<= 1; n++; }
    return n;
}
int __builtin_clzll(unsigned long long x) {
    int n = 0;
    if (x == 0) return 64;
    while (!(x & 0x8000000000000000ULL)) { x <<= 1; n++; }
    return n;
}
int __builtin_ctz(unsigned x) {
    int n = 0;
    if (x == 0) return 32;
    while (!(x & 1u)) { x >>= 1; n++; }
    return n;
}
#endif
#if defined(__TINYC__) && defined(_WIN32)
/* The bundled TinyCC links against msvcrt, which has no log2 symbol. */
#undef log2
double log2(double x) {
    return log(x) / 0.693147180559945309417232121458176568;
}
#endif
`

// BigSupportFiles returns the auxiliary C/header files needed by generated
// programs that use big numbers. The returned map is keyed by file name.
func BigSupportFiles() map[string]string {
	libbfC := strings.ReplaceAll(libbfSource, `#include "cutils.h"`, `#include "chpp_cutils.h"`)
	libbfC = strings.ReplaceAll(libbfC, `#include "libbf.h"`, `#include "chpp_libbf.h"`)
	cutilsC := strings.ReplaceAll(cutilsSource, `#include "cutils.h"`, `#include "chpp_cutils.h"`)
	return map[string]string{
		"chpp_libbf.c":       libbfC,
		"chpp_libbf.h":       libbfHeader,
		"chpp_cutils.c":      cutilsC,
		"chpp_cutils.h":      cutilsHeader,
		"chpp_big_support.c": bigSupportTinyC,
	}
}

// WriteBigSupportFiles writes the libbf support files into dir. It is used by
// `chpp cbe --emit-c`/`--emit-c-only` so the emitted source can be compiled
// with the documented command.
func WriteBigSupportFiles(dir string) error {
	for name, content := range BigSupportFiles() {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			return fmt.Errorf("failed to write big-number support file %s: %v", name, err)
		}
	}
	return nil
}

// FindCompiler returns the C compiler executable to use. Order:
// explicit override > CHPP_CC > gcc/clang/cc on PATH > known MinGW paths on
// Windows > tcc on PATH > bundled TinyCC (Windows fallback).
func FindCompiler(override string) (string, error) {
	check := func(p string) (string, bool) {
		p = strings.TrimSpace(p)
		if p == "" {
			return "", false
		}
		if strings.ContainsAny(p, `/\`) {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, true
			}
			return "", false
		}
		if found, err := exec.LookPath(p); err == nil {
			return found, true
		}
		return "", false
	}
	if p, ok := check(override); ok {
		return p, nil
	}
	if override != "" {
		return "", fmt.Errorf("the specified C compiler is not usable: %s", override)
	}
	if env := os.Getenv("CHPP_CC"); env != "" {
		if p, ok := check(env); ok {
			return p, nil
		}
		return "", fmt.Errorf("the C compiler specified by CHPP_CC is not usable: %s", env)
	}
	for _, name := range []string{"gcc", "clang", "cc"} {
		if p, ok := check(name); ok {
			return p, nil
		}
	}
	if runtime.GOOS == "windows" {
		candidates := []string{
			`C:\msys64\mingw64\bin\gcc.exe`,
			`C:\msys64\ucrt64\bin\gcc.exe`,
			`C:\msys64\clang64\bin\clang.exe`,
			`C:\mingw64\bin\gcc.exe`,
			`C:\ProgramData\mingw64\mingw64\bin\gcc.exe`,
		}
		for _, cand := range candidates {
			if p, ok := check(cand); ok {
				return p, nil
			}
		}
	}
	if p, ok := check("tcc"); ok {
		return p, nil
	}
	var tccErr error
	if p, err := ensureBundledTCC(); err != nil {
		tccErr = err
	} else if p != "" {
		return p, nil
	}
	if tccErr != nil {
		return "", fmt.Errorf("the bundled TinyCC is not usable: %v; install gcc/clang or set CHPP_CC", tccErr)
	}
	return "", fmt.Errorf("no C compiler found (gcc/clang/cc). Install GCC/Clang on PATH or set CHPP_CC to a compiler executable")
}

func isTCCCompiler(cc string) bool {
	return strings.Contains(strings.ToLower(filepath.Base(cc)), "tcc")
}

func ccBaseArgs(cc string) []string {
	if isTCCCompiler(cc) {
		args := []string{}
		ccDir := filepath.Dir(cc)
		// Embedded/portable TinyCC needs -B so it finds its include/ and lib/.
		if st, err := os.Stat(filepath.Join(ccDir, "include", "stdio.h")); err == nil && !st.IsDir() {
			if lst, lerr := os.Stat(filepath.Join(ccDir, "lib")); lerr == nil && lst.IsDir() {
				args = append(args, "-B", ccDir)
			}
		}
		return args
	}
	// Windows x64 GCC binaries currently crash inside msvcrt longjmp /
	// RtlUnwind when try/catch frames and runtime errors are compiled with
	// -O1 or -O2 (generated examples reproduce it deterministically).
	// Keep optimization disabled until the root cause in the generated
	// setjmp code is fixed; -O0 passes all C backend parity examples.
	return []string{"-std=gnu11", "-O0"}
}

func ccEnv(cc string) []string {
	ccDir := filepath.Dir(cc)
	env := os.Environ()
	updated := false
	for i, kv := range env {
		name, val, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(name, "PATH") {
			env[i] = name + "=" + ccDir + string(os.PathListSeparator) + val
			updated = true
			break
		}
	}
	if !updated {
		env = append(env, "PATH="+ccDir)
	}
	return env
}

func writeFileAtomic(path string, content []byte) error {
	tmp := fmt.Sprintf("%s.tmp%d", path, os.Getpid())
	if err := os.WriteFile(tmp, content, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		if _, statErr := os.Stat(path); statErr == nil {
			os.Remove(tmp)
			return nil
		}
		os.Remove(tmp)
		return err
	}
	return nil
}

// prepareBigObjects compiles the vendored libbf/cutils support files once into
// a per-compiler cache directory and returns the object paths. Compiling these
// large files for every CBE invocation would noticeably slow the test suite;
// the cache key includes the support sources, target and compiler path.
func prepareBigObjects(cc string) (string, []string, error) {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		return "", nil, fmt.Errorf("no user cache directory")
	}
	files := BigSupportFiles()
	h := sha256.New()
	names := []string{"chpp_libbf.c", "chpp_libbf.h", "chpp_cutils.c", "chpp_cutils.h", "chpp_big_support.c"}
	for _, name := range names {
		fmt.Fprintf(h, "%s\x00%s\x00", name, files[name])
	}
	fmt.Fprintf(h, "%s\x00%s\x00%s", runtime.GOOS, runtime.GOARCH, cc)
	dir := filepath.Join(base, "chronospp", "cbe-big", fmt.Sprintf("%x", h.Sum(nil))[:24])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, err
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if err := writeFileAtomic(path, []byte(files[name])); err != nil {
			return "", nil, err
		}
	}
	objs := make([]string, 0, 3)
	for _, src := range []string{"chpp_libbf.c", "chpp_cutils.c", "chpp_big_support.c"} {
		obj := filepath.Join(dir, strings.TrimSuffix(src, ".c")+".o")
		if _, err := os.Stat(obj); err == nil {
			objs = append(objs, obj)
			continue
		}
		tmpObj := fmt.Sprintf("%s.tmp%d", obj, os.Getpid())
		args := append(ccBaseArgs(cc), "-DCONFIG_BIGNUM", "-I", dir, "-c", filepath.Join(dir, src), "-o", tmpObj)
		cmd := exec.Command(cc, args...)
		cmd.Dir = dir
		cmd.Env = ccEnv(cc)
		out, err := cmd.CombinedOutput()
		if err != nil {
			os.Remove(tmpObj)
			return "", nil, fmt.Errorf("compile %s: %v\n%s", src, err, string(out))
		}
		if err := os.Rename(tmpObj, obj); err != nil {
			if _, statErr := os.Stat(obj); statErr == nil {
				os.Remove(tmpObj)
			} else {
				os.Remove(tmpObj)
				return "", nil, err
			}
		}
		objs = append(objs, obj)
	}
	return dir, objs, nil
}

// Compile writes the C source to a temporary file and invokes the C compiler.
// Generated code uses GNU statement expressions, so GCC/Clang-compatible
// compilers are required for this milestone.
func Compile(cSource, outPath, cc string) error {
	absOut, err := filepath.Abs(outPath)
	if err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp("", "chpp-cbe-*")
	if err != nil {
		return fmt.Errorf("failed to create a temporary compile directory: %v", err)
	}
	defer os.RemoveAll(tmpDir)
	cPath := filepath.Join(tmpDir, "program.c")
	if err := os.WriteFile(cPath, []byte(cSource), 0o644); err != nil {
		return fmt.Errorf("failed to write generated source: %v", err)
	}
	cacheDir, cachedObjs, cacheErr := prepareBigObjects(cc)
	supportDir := cacheDir
	supportFiles := cachedObjs
	if cacheErr != nil || len(cachedObjs) != 3 {
		// Fall back to compiling the support sources from the temp directory
		// when the user cache is not writable/usable.
		if err := WriteBigSupportFiles(tmpDir); err != nil {
			return err
		}
		supportDir = tmpDir
		supportFiles = []string{
			filepath.Join(tmpDir, "chpp_libbf.c"),
			filepath.Join(tmpDir, "chpp_cutils.c"),
			filepath.Join(tmpDir, "chpp_big_support.c"),
		}
	}
	var cmd *exec.Cmd
	if isTCCCompiler(cc) {
		args := append(ccBaseArgs(cc), "-DCONFIG_BIGNUM", "-I", supportDir, "-o", absOut, cPath)
		args = append(args, supportFiles...)
		if runtime.GOOS != "windows" {
			args = append(args, "-lm")
			if runtime.GOOS == "linux" {
				args = append(args, "-ldl")
			}
			args = append(args, "-pthread")
		}
		cmd = exec.Command(cc, args...)
	} else {
		args := append(ccBaseArgs(cc), "-DCONFIG_BIGNUM", "-I", supportDir, "-o", absOut, cPath)
		args = append(args, supportFiles...)
		args = append(args, "-lm")
		if runtime.GOOS == "linux" {
			args = append(args, "-ldl")
		}
		if runtime.GOOS != "windows" {
			args = append(args, "-pthread")
		}
		cmd = exec.Command(cc, args...)
	}
	cmd.Dir = tmpDir
	cmd.Env = ccEnv(cc)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("C compiler failed: %v\n%s", err, string(out))
	}
	return nil
}
