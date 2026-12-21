package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseSlnFile(t *testing.T) {
	dir := t.TempDir()
	sln := "Microsoft Visual Studio Solution File, Format Version 12.00\r\n" +
		"Project(\"{8BC9CEB8-8B4A-11D0-8D11-00A0C91BC942}\") = \"Demo\", \"src\\Demo.chproj\", \"{11111111-2222-3333-4444-555555555555}\"\r\n" +
		"EndProject\r\n" +
		"Project(\"{2150E333-8FDC-42A3-9474-1A3956D46DE8}\") = \"Solution Items\", \"Solution Items\", \"{AAAA}\"\r\n" +
		"EndProject\r\n"
	p := filepath.Join(dir, "Demo.sol")
	if err := os.WriteFile(p, []byte("\ufeff"+sln), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := parseSlnFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Demo" || got[0].RelPath != `src\Demo.chproj` {
		t.Fatalf("unexpected projects: %+v", got)
	}
}

func TestSLNBuildEndToEnd(t *testing.T) {
	if _, err := slnFindCompiler(""); err != nil {
		t.Skipf("找不到 C++ 编译器，跳过 sln 构建测试: %v", err)
	}
	dir := t.TempDir()
	mustWrite := func(rel, content string) string {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	mustWrite("src/main.cpp", "#include <cstdio>\nint main(int argc, char** argv) { std::printf(\"sln-build-ok %d\\n\", argc); return 0; }\n")
	mustWrite("Hello.chproj", `<?xml version="1.0" encoding="utf-8"?>
<Project DefaultTargets="Build" xmlns="http://schemas.microsoft.com/developer/msbuild/2003">
  <ItemGroup Label="ProjectConfigurations">
    <ProjectConfiguration Include="Release|x64">
      <Configuration>Release</Configuration>
      <Platform>x64</Platform>
    </ProjectConfiguration>
  </ItemGroup>
  <PropertyGroup Condition="'$(Configuration)|$(Platform)'=='Release|x64'" Label="Configuration">
    <ConfigurationType>Application</ConfigurationType>
    <PlatformToolset>v143</PlatformToolset>
  </PropertyGroup>
  <PropertyGroup Condition="'$(Configuration)|$(Platform)'=='Release|x64'">
    <OutDir>$(ProjectDir)out\$(Platform)\$(Configuration)\</OutDir>
    <TargetName>hello-sln</TargetName>
  </PropertyGroup>
  <ItemDefinitionGroup>
    <ClCompile>
      <LanguageStandard>stdcpp17</LanguageStandard>
      <PreprocessorDefinitions>DEMO_DEFINE;%(PreprocessorDefinitions)</PreprocessorDefinitions>
      <AdditionalOptions>/utf-8 %(AdditionalOptions)</AdditionalOptions>
    </ClCompile>
    <Link>
      <SubSystem>Console</SubSystem>
    </Link>
  </ItemDefinitionGroup>
  <ItemGroup>
    <ClCompile Include="src\main.cpp" />
  </ItemGroup>
</Project>
`)
	mustWrite("Hello.sol", "Microsoft Visual Studio Solution File, Format Version 12.00\r\n"+
		"Project(\"{8BC9CEB8-8B4A-11D0-8D11-00A0C91BC942}\") = \"Hello\", \"Hello.chproj\", \"{12345678-1234-1234-1234-1234567890AB}\"\r\n"+
		"EndProject\r\n")
	slnPath := filepath.Join(dir, "Hello.sol")
	var stdout, stderr bytes.Buffer
	if code := cmdBuild([]string{slnPath, "-c", "Release", "--platform", "x64"}, &stdout, &stderr); code != 0 {
		t.Fatalf("cmdBuild(sln) code=%d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	outPath := filepath.Join(dir, "out", "x64", "Release", "hello-sln.exe")
	if runtime.GOOS == "windows" {
		if _, err := os.Stat(outPath); err != nil {
			t.Fatalf("missing output %s: %v", outPath, err)
		}
	}
	if !strings.Contains(stdout.String(), "构建成功") {
		t.Fatalf("unexpected stdout: %s", stdout.String())
	}
	// 干跑不执行编译器
	stdout.Reset()
	stderr.Reset()
	if code := cmdBuildSLN([]string{slnPath, "--dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("dry run failed: %s", stderr.String())
	}
	if !strings.Contains(stdout.String(), "-std=c++17") || !strings.Contains(stdout.String(), "-DDEMO_DEFINE") {
		t.Fatalf("dry-run command missing translated options: %s", stdout.String())
	}
	if runtime.GOOS != "windows" {
		runOut, err := exec.Command(outPath).CombinedOutput()
		if err != nil {
			t.Fatalf("run built binary: %v\n%s", err, runOut)
		}
		if got := strings.TrimSpace(string(runOut)); got != fmt.Sprintf("sln-build-ok %d", 1) {
			t.Fatalf("unexpected output: %q", got)
		}
	}
}
