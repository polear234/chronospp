package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// Chronos 解决方案（.sol）构建驱动（兼容 Visual Studio .sln / .vcxproj 旧格式）：
//   chpp build <file.sol> [-c Release|Debug] [--platform x64|Win32] [-o out.exe]
//   chpp sol <file.sol> ...
//
// .sol = Chronos 解决方案（兼容 Visual Studio .sln 文本格式），.chproj = Chronos 工程（VCXPROJ XML 结构）。
// 目前支持单工程（或只取 Application 工程）的解决方案：
// 解析 .sol 找到 .chproj（兼容旧 .sln/.vcxproj），按 Configuration|Platform 读取 ClCompile / PreprocessorDefinitions /
// AdditionalIncludeDirectories / AdditionalOptions / AdditionalDependencies / SubSystem / EntryPointSymbol /
// RuntimeLibrary / Optimization / LanguageStandard / OutDir / TargetName 等，并用 MinGW g++ / clang++ 调用编译。
// 不支持：ProjectReference 多工程依赖、非 Application 工程、MSBuild 自定义 Target、MSVC cl.exe 专有开关。

const slnBuildUsage = `用法: chpp build <file.sol> [-c Release|Debug] [--platform x64|Win32] [-o out.exe] [--cxx g++] [--dry-run]
      chpp sol <file.sol> [同样参数]

  -c, --config <配置>       解决方案配置（默认优先 Release）
  --platform <平台>         解决方案平台（默认优先 x64；也支持 Win32）
  -o, --output <文件>       覆盖 vcxproj 里的输出路径
  --cxx <编译器>            指定 C++ 编译器（默认 g++ / clang++，可用 CHPP_CXX 环境变量）
  --dry-run                 只打印编译命令，不执行

说明：chpp 解析 .sol / .chproj（VCXPROJ XML 结构；兼容 .sln / .vcxproj 旧扩展名），把工程设置翻译为 g++ 参数（Windows 下自动补 -municode/-mwindows/-static 等）。
当前不支持 cl.exe 专有构建命令、ProjectReference 多工程依赖和非 Application 工程。`

type slnProjectEntry struct {
	Name    string
	RelPath string
	GUID    string
}

var slnProjectLineRe = regexp.MustCompile(`^Project\("[^"]+"\)\s*=\s*"([^"]+)",\s*"([^"]+)",\s*"\{([^}]+)\}"`)

func parseSlnFile(path string) ([]slnProjectEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取解决方案失败: %v", err)
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	var out []slnProjectEntry
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if !strings.HasPrefix(line, "Project(") {
			continue
		}
		m := slnProjectLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		rel := strings.TrimSpace(m[2])
		low := strings.ToLower(rel)
		if strings.HasSuffix(low, ".chproj") || strings.HasSuffix(low, ".vcxproj") {
			out = append(out, slnProjectEntry{Name: m[1], RelPath: rel, GUID: m[3]})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("解决方案里没有找到 Chronos C++ 工程（.chproj，兼容 .vcxproj）")
	}
	return out, nil
}

type vcProjectXML struct {
	ItemGroups []struct {
		Label                 string `xml:"Label,attr"`
		ProjectConfigurations []struct {
			Include string `xml:"Include,attr"`
		} `xml:"ProjectConfiguration"`
		ClCompiles []struct {
			Include           string `xml:"Include,attr"`
			ExcludedFromBuild string `xml:"ExcludedFromBuild"`
		} `xml:"ClCompile"`
		ProjectReferences []struct {
			Include string `xml:"Include,attr"`
		} `xml:"ProjectReference"`
	} `xml:"ItemGroup"`
	PropertyGroups []struct {
		Label             string `xml:"Label,attr"`
		Condition         string `xml:"Condition,attr"`
		ConfigurationType string `xml:"ConfigurationType"`
		OutDir            string `xml:"OutDir"`
		IntDir            string `xml:"IntDir"`
		TargetName        string `xml:"TargetName"`
		TargetExt         string `xml:"TargetExt"`
	} `xml:"PropertyGroup"`
	ItemDefinitionGroups []struct {
		Condition string `xml:"Condition,attr"`
		ClCompile struct {
			Optimization                 string `xml:"Optimization"`
			RuntimeLibrary               string `xml:"RuntimeLibrary"`
			LanguageStandard             string `xml:"LanguageStandard"`
			PreprocessorDefinitions      string `xml:"PreprocessorDefinitions"`
			AdditionalIncludeDirectories string `xml:"AdditionalIncludeDirectories"`
			AdditionalOptions            string `xml:"AdditionalOptions"`
			DebugInformationFormat       string `xml:"DebugInformationFormat"`
		} `xml:"ClCompile"`
		Link struct {
			SubSystem                string `xml:"SubSystem"`
			EntryPointSymbol         string `xml:"EntryPointSymbol"`
			AdditionalDependencies   string `xml:"AdditionalDependencies"`
			GenerateDebugInformation string `xml:"GenerateDebugInformation"`
		} `xml:"Link"`
	} `xml:"ItemDefinitionGroup"`
}

type slnBuildSettings struct {
	ProjectName       string
	ProjectDir        string
	Config            string
	Platform          string
	ConfigurationType string
	OutDir            string
	TargetName        string
	TargetExt         string
	OutputPath        string
	Sources           []string
	Definitions       []string
	IncludeDirs       []string
	AdditionalOpts    []string
	Libs              []string
	SubSystem         string
	EntryPoint        string
	RuntimeLibrary    string
	Optimization      string
	LanguageStandard  string
	DebugInfo         bool
	References        []string
}

func slnLocalPath(s string) string {
	if filepath.Separator != '\\' {
		s = strings.ReplaceAll(s, "\\", "/")
	}
	return filepath.FromSlash(s)
}

func slnConditionMatch(cond, cfg, plat string) bool {
	cond = strings.TrimSpace(cond)
	if cond == "" {
		return true
	}
	eq := strings.Index(cond, "==")
	if eq < 0 {
		return false
	}
	lhs := strings.TrimSpace(cond[:eq])
	rhs := strings.TrimSpace(cond[eq+2:])
	if q := strings.Index(rhs, "'"); q >= 0 {
		rhs = rhs[q:]
	}
	rhs = strings.Trim(rhs, "'")
	lhs = strings.Trim(lhs, "'")
	lhs = strings.ReplaceAll(lhs, "$(Configuration)", cfg)
	lhs = strings.ReplaceAll(lhs, "$(Platform)", plat)
	return strings.EqualFold(strings.TrimSpace(lhs), strings.TrimSpace(rhs))
}

func slnExpand(s string, vars map[string]string) string {
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	for pass := 0; pass < 3; pass++ {
		changed := false
		for _, k := range keys {
			if strings.Contains(s, k) {
				s = strings.ReplaceAll(s, k, vars[k])
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return s
}

func slnMergeInherited(oldVal, newVal, macro string) string {
	if newVal == "" {
		return oldVal
	}
	return strings.ReplaceAll(newVal, "%("+macro+")", oldVal)
}

func loadVCXProjFull(path, solutionDir, wantCfg, wantPlat string) (*slnBuildSettings, error) {
	// 复用解析逻辑：先读 XML 与配置，再在知道 SolutionDir 后展开路径
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取工程失败: %v", err)
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	var p vcProjectXML
	if err := xml.Unmarshal([]byte(text), &p); err != nil {
		return nil, fmt.Errorf("解析 .chproj 失败: %v", err)
	}
	type cfgPair struct{ cfg, plat string }
	var configs []cfgPair
	for _, g := range p.ItemGroups {
		for _, pc := range g.ProjectConfigurations {
			inc := strings.TrimSpace(pc.Include)
			if bar := strings.Index(inc, "|"); bar > 0 {
				configs = append(configs, cfgPair{inc[:bar], inc[bar+1:]})
			}
		}
	}
	cfg, plat := wantCfg, wantPlat
	if len(configs) > 0 {
		if cfg == "" {
			cfg = "Release"
		}
		if plat == "" {
			plat = "x64"
		}
		found := false
		for _, c := range configs {
			if strings.EqualFold(c.cfg, cfg) && strings.EqualFold(c.plat, plat) {
				cfg, plat, found = c.cfg, c.plat, true
				break
			}
		}
		if !found {
			for _, c := range configs {
				if (wantCfg == "" || strings.EqualFold(c.cfg, wantCfg)) &&
					(wantPlat == "" || strings.EqualFold(c.plat, wantPlat)) {
					cfg, plat, found = c.cfg, c.plat, true
					break
				}
			}
		}
		if !found {
			var avail []string
			for _, c := range configs {
				avail = append(avail, c.cfg+"|"+c.plat)
			}
			return nil, fmt.Errorf("工程没有配置 %s|%s（可用：%s）", cfg, plat, strings.Join(avail, ", "))
		}
	} else {
		if cfg == "" {
			cfg = "Release"
		}
		if plat == "" {
			plat = "x64"
		}
	}

	projDir, _ := filepath.Abs(filepath.Dir(path))
	projName := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if solutionDir == "" {
		solutionDir = filepath.Dir(projDir)
	}
	solutionDir, _ = filepath.Abs(solutionDir)

	var configType, outDirRaw, targetNameRaw, targetExtRaw string
	for _, pg := range p.PropertyGroups {
		if !slnConditionMatch(pg.Condition, cfg, plat) {
			continue
		}
		if pg.ConfigurationType != "" {
			configType = pg.ConfigurationType
		}
		if pg.OutDir != "" {
			outDirRaw = pg.OutDir
		}
		if pg.TargetName != "" {
			targetNameRaw = pg.TargetName
		}
		if pg.TargetExt != "" {
			targetExtRaw = pg.TargetExt
		}
	}
	if configType == "" {
		configType = "Application"
	}
	if targetExtRaw == "" {
		targetExtRaw = ".exe"
	}
	if targetNameRaw == "" {
		targetNameRaw = "$(ProjectName)"
	}

	sep := string(filepath.Separator)
	vars := map[string]string{
		"$(SolutionDir)":             strings.TrimSuffix(solutionDir, sep) + sep,
		"$(ProjectDir)":              strings.TrimSuffix(projDir, sep) + sep,
		"$(MSBuildProjectDirectory)": projDir,
		"$(ProjectName)":             projName,
		"$(Configuration)":           cfg,
		"$(Platform)":                plat,
		"$(TargetExt)":               targetExtRaw,
	}
	targetName := slnExpand(targetNameRaw, vars)
	vars["$(TargetName)"] = targetName

	outDir := ""
	if outDirRaw != "" {
		outDir = slnLocalPath(slnExpand(outDirRaw, vars))
		if !filepath.IsAbs(outDir) {
			outDir = filepath.Join(projDir, outDir)
		}
	} else {
		outDir = filepath.Join(projDir, plat, cfg)
	}
	outDir = filepath.Clean(outDir)
	vars["$(OutDir)"] = strings.TrimSuffix(outDir, sep) + sep

	settings := &slnBuildSettings{
		ProjectName:       projName,
		ProjectDir:        projDir,
		Config:            cfg,
		Platform:          plat,
		ConfigurationType: configType,
		OutDir:            outDir,
		TargetName:        targetName,
		TargetExt:         targetExtRaw,
		OutputPath:        filepath.Join(outDir, targetName+targetExtRaw),
	}

	// 合并 ItemDefinitionGroup（无条件组先，按出现顺序覆盖；保持 %(X) 自继承语义）
	var defsOpt, defsRT, defsLang, defsPre, defsInc, defsOpts, defsDebug string
	var linkSub, linkEntry, linkDeps, linkDebug string
	for _, dg := range p.ItemDefinitionGroups {
		if !slnConditionMatch(dg.Condition, cfg, plat) {
			continue
		}
		c := dg.ClCompile
		defsOpt = firstNonEmpty(c.Optimization, defsOpt)
		defsRT = firstNonEmpty(c.RuntimeLibrary, defsRT)
		defsLang = firstNonEmpty(c.LanguageStandard, defsLang)
		defsPre = slnMergeInherited(defsPre, c.PreprocessorDefinitions, "PreprocessorDefinitions")
		defsInc = slnMergeInherited(defsInc, c.AdditionalIncludeDirectories, "AdditionalIncludeDirectories")
		defsOpts = slnMergeInherited(defsOpts, c.AdditionalOptions, "AdditionalOptions")
		defsDebug = firstNonEmpty(c.DebugInformationFormat, defsDebug)
		l := dg.Link
		linkSub = firstNonEmpty(l.SubSystem, linkSub)
		linkEntry = firstNonEmpty(l.EntryPointSymbol, linkEntry)
		linkDeps = slnMergeInherited(linkDeps, l.AdditionalDependencies, "AdditionalDependencies")
		linkDebug = firstNonEmpty(l.GenerateDebugInformation, linkDebug)
	}
	settings.Optimization = defsOpt
	settings.RuntimeLibrary = defsRT
	settings.LanguageStandard = defsLang
	settings.SubSystem = linkSub
	settings.EntryPoint = linkEntry
	settings.DebugInfo = strings.EqualFold(defsDebug, "ProgramDatabase") || strings.EqualFold(defsDebug, "EditAndContinue") || strings.EqualFold(defsDebug, "C7") || strings.EqualFold(linkDebug, "true")

	// 源文件与 ProjectReference
	seenSrc := map[string]bool{}
	seenRef := map[string]bool{}
	for _, g := range p.ItemGroups {
		for _, cc := range g.ClCompiles {
			if strings.EqualFold(strings.TrimSpace(cc.ExcludedFromBuild), "true") {
				continue
			}
			for _, raw := range strings.Split(cc.Include, ";") {
				raw = strings.TrimSpace(raw)
				if raw == "" || strings.Contains(raw, "%(") {
					continue
				}
				exp := slnLocalPath(slnExpand(raw, vars))
				if strings.ContainsAny(exp, "*?") {
					pattern := exp
					if !filepath.IsAbs(pattern) {
						pattern = filepath.Join(projDir, pattern)
					}
					matches, _ := filepath.Glob(pattern)
					for _, m := range matches {
						if !seenSrc[m] {
							seenSrc[m] = true
							settings.Sources = append(settings.Sources, m)
						}
					}
				} else {
					if !filepath.IsAbs(exp) {
						exp = filepath.Join(projDir, exp)
					}
					exp = filepath.Clean(exp)
					if !seenSrc[exp] {
						seenSrc[exp] = true
						settings.Sources = append(settings.Sources, exp)
					}
				}
			}
		}
		for _, pr := range g.ProjectReferences {
			raw := strings.TrimSpace(slnExpand(pr.Include, vars))
			if raw == "" || strings.Contains(raw, "%(") {
				continue
			}
			if !seenRef[raw] {
				seenRef[raw] = true
				settings.References = append(settings.References, raw)
			}
		}
	}
	if len(settings.Sources) == 0 {
		return nil, fmt.Errorf("工程 %s 没有找到可编译的 .cpp 源文件（ClCompile Include）", projName)
	}

	splitClean := func(s string) []string {
		var out []string
		for _, raw := range strings.Split(s, ";") {
			raw = strings.TrimSpace(raw)
			if raw == "" || strings.Contains(raw, "%(") {
				continue
			}
			out = append(out, slnExpand(raw, vars))
		}
		return out
	}
	settings.Definitions = splitClean(defsPre)
	for _, raw := range splitClean(defsInc) {
		p := slnLocalPath(raw)
		if !filepath.IsAbs(p) {
			p = filepath.Join(projDir, p)
		}
		settings.IncludeDirs = append(settings.IncludeDirs, filepath.Clean(p))
	}
	for _, raw := range strings.Fields(defsOpts) {
		if raw == "" || strings.Contains(raw, "%(") {
			continue
		}
		if opt := slnTranslateOption(raw); opt != "" {
			settings.AdditionalOpts = append(settings.AdditionalOpts, opt)
		}
	}
	for _, raw := range splitClean(linkDeps) {
		low := strings.ToLower(raw)
		if strings.HasPrefix(raw, "-") {
			settings.Libs = append(settings.Libs, raw)
		} else if strings.HasSuffix(low, ".lib") {
			base := filepath.Base(slnLocalPath(raw))
			name := strings.TrimSuffix(base, filepath.Ext(base))
			settings.Libs = append(settings.Libs, "-l"+name)
		} else if strings.ContainsAny(raw, `/\`) || strings.HasSuffix(low, ".a") || strings.HasSuffix(low, ".o") {
			p := slnLocalPath(raw)
			if !filepath.IsAbs(p) {
				p = filepath.Join(projDir, p)
			}
			settings.Libs = append(settings.Libs, p)
		} else {
			settings.Libs = append(settings.Libs, "-l"+raw)
		}
	}
	return settings, nil
}

func firstNonEmpty(v, old string) string {
	if v != "" {
		return v
	}
	return old
}

func slnTranslateOption(o string) string {
	low := strings.ToLower(o)
	switch {
	case low == "/utf-8":
		// MinGW g++ 默认按 UTF-8 处理源码，无需额外开关
		return ""
	case low == "/o2":
		return "-O2"
	case low == "/od":
		return "-O0"
	case low == "/zi" || low == "/z7":
		return "-g"
	case strings.HasPrefix(low, "/d"):
		return "-D" + o[2:]
	case strings.HasPrefix(low, "/i"):
		return "-I" + o[2:]
	case low == "/permissive-" || low == "/permissive":
		return ""
	case strings.HasPrefix(low, "/std:c++"):
		return "-std=" + strings.TrimPrefix(low, "/std:")
	case strings.HasPrefix(o, "-"):
		return o
	default:
		return ""
	}
}

func slnFindCompiler(explicit string) (string, error) {
	if explicit == "" {
		explicit = os.Getenv("CHPP_CXX")
	}
	if explicit != "" {
		if p, err := exec.LookPath(explicit); err == nil {
			return p, nil
		}
		if _, err := os.Stat(explicit); err == nil {
			return filepath.Abs(explicit)
		}
		return "", fmt.Errorf("找不到编译器 %q（可用 --cxx 或 CHPP_CXX 指定）", explicit)
	}
	for _, name := range []string{"g++", "clang++", "c++"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	if runtime.GOOS == "windows" {
		for _, p := range []string{
			`C:\msys64\mingw64\bin\g++.exe`,
			`C:\msys64\ucrt64\bin\g++.exe`,
			`C:\msys64\clang64\bin\clang++.exe`,
			`C:\mingw64\bin\g++.exe`,
			`C:\TDM-GCC-64\bin\g++.exe`,
		} {
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	return "", fmt.Errorf("找不到 C++ 编译器（需要 g++ / clang++；可用 --cxx 或 CHPP_CXX 指定）")
}

func slnCommandEnv(cxx string) []string {
	dir := filepath.Dir(cxx)
	env := os.Environ()
	sep := string(os.PathListSeparator)
	for i, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && ((runtime.GOOS == "windows" && strings.EqualFold(k, "PATH")) || k == "PATH") {
			env[i] = k + "=" + dir + sep + v
			return env
		}
	}
	return append(env, "PATH="+dir+sep+os.Getenv("PATH"))
}

func slnCompilerArgs(s *slnBuildSettings, outPath string) []string {
	var args []string
	switch strings.ToLower(s.Optimization) {
	case "maxspeed":
		args = append(args, "-O2")
	case "full":
		args = append(args, "-O3")
	case "minspace":
		args = append(args, "-Os")
	case "disabled":
		args = append(args, "-O0")
	default:
		if strings.EqualFold(s.Config, "Release") {
			args = append(args, "-O2")
		}
	}
	switch strings.ToLower(s.LanguageStandard) {
	case "stdcpp14":
		args = append(args, "-std=c++14")
	case "stdcpp17":
		args = append(args, "-std=c++17")
	case "stdcpp20":
		args = append(args, "-std=c++20")
	case "stdcpplatest":
		args = append(args, "-std=c++23")
	}
	if s.DebugInfo || strings.EqualFold(s.Config, "Debug") {
		args = append(args, "-g")
	}
	switch strings.ToLower(s.RuntimeLibrary) {
	case "multithreaded", "multithreadeddebug":
		if runtime.GOOS == "windows" {
			args = append(args, "-static", "-static-libgcc", "-static-libstdc++")
		}
	case "multithreadeddll", "multithreadeddebugdll":
		// 动态 CRT：保持 g++ 默认
	}
	if strings.EqualFold(s.SubSystem, "windows") {
		args = append(args, "-mwindows")
	}
	if strings.Contains(strings.ToLower(s.EntryPoint), "wwinmain") {
		args = append(args, "-municode")
	}
	for _, d := range s.Definitions {
		if d != "" {
			args = append(args, "-D"+d)
		}
	}
	for _, inc := range s.IncludeDirs {
		args = append(args, "-I"+inc)
	}
	args = append(args, s.AdditionalOpts...)
	args = append(args, s.Sources...)
	args = append(args, "-o", outPath)
	args = append(args, s.Libs...)
	return args
}

func cmdBuildSLN(args []string, stdout, stderr io.Writer) int {
	var slnPath, cfg, plat, outOverride, cxx string
	dryRun := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func(flag string) (string, bool) {
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "error: %s 需要一个参数\n", flag)
				return "", false
			}
			i++
			return args[i], true
		}
		switch {
		case a == "-h" || a == "--help":
			fmt.Fprintln(stdout, slnBuildUsage)
			return 0
		case a == "-c" || a == "--config" || a == "--configuration":
			v, ok := next(a)
			if !ok {
				return 2
			}
			cfg = v
		case strings.HasPrefix(a, "--config="):
			cfg = strings.TrimPrefix(a, "--config=")
		case strings.HasPrefix(a, "--configuration="):
			cfg = strings.TrimPrefix(a, "--configuration=")
		case a == "--platform" || a == "-platform":
			v, ok := next(a)
			if !ok {
				return 2
			}
			plat = v
		case strings.HasPrefix(a, "--platform="):
			plat = strings.TrimPrefix(a, "--platform=")
		case a == "-o" || a == "--output":
			v, ok := next(a)
			if !ok {
				return 2
			}
			outOverride = v
		case strings.HasPrefix(a, "--output="):
			outOverride = strings.TrimPrefix(a, "--output=")
		case a == "--cxx" || a == "--compiler":
			v, ok := next(a)
			if !ok {
				return 2
			}
			cxx = v
		case strings.HasPrefix(a, "--cxx="):
			cxx = strings.TrimPrefix(a, "--cxx=")
		case a == "--dry-run":
			dryRun = true
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "error: 未知选项 %s\n", a)
			return 2
		default:
			if slnPath != "" {
				fmt.Fprintln(stderr, "error: 一次只能构建一个解决方案")
				return 2
			}
			slnPath = a
		}
	}
	if slnPath == "" {
		fmt.Fprintln(stderr, "error: 缺少输入文件（用法: chpp build <file.sol> [-c Release] [--platform x64] [-o out.exe]）")
		return 2
	}
	low := strings.ToLower(slnPath)
	if strings.HasSuffix(low, ".slnx") {
		fmt.Fprintln(stderr, "error: 暂不支持 .slnx；请使用 Chronos .sol 解决方案")
		return 2
	}
	if !strings.HasSuffix(low, ".sol") && !strings.HasSuffix(low, ".sln") {
		fmt.Fprintf(stderr, "error: 不是 Chronos 解决方案文件（需要 .sol，兼容 .sln）：%s\n", slnPath)
		return 2
	}
	absSln, err := filepath.Abs(slnPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	projects, err := parseSlnFile(absSln)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	cxxPath, err := slnFindCompiler(cxx)
	if err != nil && !dryRun {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	slnDir := filepath.Dir(absSln)
	built := 0
	for _, pe := range projects {
		projPath := slnLocalPath(pe.RelPath)
		if !filepath.IsAbs(projPath) {
			projPath = filepath.Join(slnDir, projPath)
		}
		projPath = filepath.Clean(projPath)
		settings, err := loadVCXProjFull(projPath, slnDir, cfg, plat)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		if !strings.EqualFold(settings.ConfigurationType, "Application") {
			fmt.Fprintf(stderr, "error: 暂不支持非 Application 工程 %s（类型 %s）\n", settings.ProjectName, settings.ConfigurationType)
			return 1
		}
		if len(settings.References) > 0 {
			fmt.Fprintf(stderr, "error: 暂不支持 ProjectReference 多工程依赖（%s 引用了 %s）\n", settings.ProjectName, strings.Join(settings.References, ", "))
			return 1
		}
		outPath := settings.OutputPath
		if outOverride != "" {
			if built > 0 {
				fmt.Fprintln(stderr, "error: 多工程解决方案不能共用一个 -o 输出路径")
				return 2
			}
			outPath, err = filepath.Abs(outOverride)
			if err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return 1
			}
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			fmt.Fprintf(stderr, "error: 创建输出目录失败: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "chpp sln: %s [%s|%s]\n", settings.ProjectName, settings.Config, settings.Platform)
		if cxxPath == "" {
			cxxPath = cxx
		}
		compileArgs := slnCompilerArgs(settings, outPath)
		if dryRun {
			fmt.Fprintf(stdout, "%s %s\n", cxxPath, strings.Join(compileArgs, " "))
			built++
			continue
		}
		fmt.Fprintf(stdout, "  编译器: %s\n  源文件: %d 个\n  输出: %s\n", cxxPath, len(settings.Sources), outPath)
		cmd := exec.Command(cxxPath, compileArgs...)
		cmd.Dir = settings.ProjectDir
		cmd.Env = slnCommandEnv(cxxPath)
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(stderr, "error: 编译失败: %v\n  命令: %s %s\n", err, cxxPath, strings.Join(compileArgs, " "))
			return 1
		}
		st, statErr := os.Stat(outPath)
		if statErr != nil {
			fmt.Fprintf(stderr, "error: 编译命令成功但没有生成输出文件 %s\n", outPath)
			return 1
		}
		fmt.Fprintf(stdout, "✓ 构建成功: %s (%d KB)\n", outPath, st.Size()/1024)
		built++
	}
	if built == 0 {
		fmt.Fprintln(stderr, "error: 没有构建任何工程")
		return 1
	}
	return 0
}
