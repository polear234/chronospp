package cbackend

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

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
	var cmd *exec.Cmd
	if isTCCCompiler(cc) {
		args := []string{}
		ccDir := filepath.Dir(cc)
		// Embedded/portable TinyCC needs -B so it finds its include/ and lib/.
		if st, err := os.Stat(filepath.Join(ccDir, "include", "stdio.h")); err == nil && !st.IsDir() {
			if lst, lerr := os.Stat(filepath.Join(ccDir, "lib")); lerr == nil && lst.IsDir() {
				args = append(args, "-B", ccDir)
			}
		}
		args = append(args, "-o", absOut, cPath)
		if runtime.GOOS != "windows" {
			args = append(args, "-lm")
		}
		cmd = exec.Command(cc, args...)
	} else {
		// Windows x64 GCC binaries currently crash inside msvcrt longjmp /
		// RtlUnwind when try/catch frames and runtime errors are compiled with
		// -O1 or -O2 (generated examples reproduce it deterministically).
		// Keep optimization disabled until the root cause in the generated
		// setjmp code is fixed; -O0 passes all C backend parity examples.
		args := []string{"-std=gnu11", "-O0", "-o", absOut, cPath, "-lm"}
		cmd = exec.Command(cc, args...)
	}
	cmd.Dir = tmpDir
	// MinGW/MSYS GCC needs its own bin directory on PATH to find cc1/as/ld.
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
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("C compiler failed: %v\n%s", err, string(out))
	}
	return nil
}
