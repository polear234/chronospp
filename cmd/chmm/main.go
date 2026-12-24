// chmm is the Chronospp package manager (pip-like).
//
// A .chm package is a ZIP archive (legacy tar.gz archives are also accepted)
// with a root chm.json manifest and the module files. chm.json declares the
// package name, module import name, entry files, dependencies and docs:
//
//	{
//	  "name": "json",
//	  "import": "json",
//	  "version": [1, 0, 0],
//	  "main": ["main/json.chpp"],
//	  "requires": [],
//	  "descriptions": ["README.md"]
//	}
//
// For compatibility, version may also be a string, main a single string and
// requires an object mapping package names to version constraints.
// Packages are installed into ~/.chronos/packages/<import>/ so the interpreter,
// AOT and CBE module resolvers can find them by their import name.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var version = "0.1.0"

const defaultRepo = "polear234/chronospp-packages"

var fallbackRepos = []string{"polear234/chronos-packages"}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// Manifest is the chm.json package manifest.
type Manifest struct {
	Name         string            `json:"name"`
	Import       string            `json:"import"`
	Version      string            `json:"version"`
	Description  string            `json:"description"`
	Author       string            `json:"author"`
	Main         string            `json:"main"`
	Mains        []string          `json:"-"`
	Requires     map[string]string `json:"requires"`
	Descriptions []string          `json:"descriptions"`
}

// UnmarshalJSON accepts both the new manifest shape (version as an integer
// array, main as an array of paths) and the legacy string/object shape.
func (mf *Manifest) UnmarshalJSON(data []byte) error {
	var raw struct {
		Name         string          `json:"name"`
		Import       string          `json:"import"`
		Version      json.RawMessage `json:"version"`
		Description  string          `json:"description"`
		Author       string          `json:"author"`
		Main         json.RawMessage `json:"main"`
		Requires     json.RawMessage `json:"requires"`
		Descriptions json.RawMessage `json:"descriptions"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	mf.Name = raw.Name
	mf.Import = raw.Import
	mf.Description = raw.Description
	mf.Author = raw.Author
	ver, err := parseChmVersion(raw.Version)
	if err != nil {
		return err
	}
	mf.Version = ver
	mains, err := parseChmStringList(raw.Main, "main")
	if err != nil {
		return err
	}
	mf.Mains = mains
	mf.Main = ""
	if len(mains) > 0 {
		mf.Main = mains[0]
	}
	reqs, err := parseChmRequires(raw.Requires)
	if err != nil {
		return err
	}
	mf.Requires = reqs
	descs, err := parseChmStringList(raw.Descriptions, "descriptions")
	if err != nil {
		return err
	}
	mf.Descriptions = descs
	return nil
}

func parseChmVersion(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, nil
	}
	var nums []json.Number
	if err := json.Unmarshal(raw, &nums); err == nil {
		if len(nums) == 0 {
			return "", errors.New("chm.json version array must not be empty")
		}
		parts := make([]string, len(nums))
		for i, num := range nums {
			n, err := strconv.ParseInt(num.String(), 10, 64)
			if err != nil || n < 0 {
				return "", errors.New("chm.json version array must contain non-negative integers")
			}
			parts[i] = strconv.FormatInt(n, 10)
		}
		return strings.Join(parts, "."), nil
	}
	return "", errors.New("chm.json version must be a string or an array of integers")
}

func parseChmStringList(raw json.RawMessage, field string) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if s == "" {
			return nil, nil
		}
		return []string{s}, nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		for _, item := range list {
			if item == "" {
				return nil, fmt.Errorf("chm.json %s contains an empty path", field)
			}
		}
		return list, nil
	}
	return nil, fmt.Errorf("chm.json %s must be a string or an array of strings", field)
}

func parseChmRequires(raw json.RawMessage) (map[string]string, error) {
	out := map[string]string{}
	if len(raw) == 0 || string(raw) == "null" {
		return out, nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		for _, name := range list {
			if name == "" {
				return nil, errors.New("chm.json requires contains an empty package name")
			}
			out[name] = "*"
		}
		return out, nil
	}
	var obj map[string]string
	if err := json.Unmarshal(raw, &obj); err == nil {
		for name, constraint := range obj {
			if constraint == "" {
				constraint = "*"
			}
			out[name] = constraint
		}
		return out, nil
	}
	return nil, errors.New("chm.json requires must be an array of package names or an object of version constraints")
}

// Installed is one registry entry (keyed by package name).
type Installed struct {
	Name        string `json:"name"`
	Import      string `json:"import"`
	Version     string `json:"version"`
	Source      string `json:"source"`
	SourceType  string `json:"source_type"` // repo | url | file | installed
	InstalledAt string `json:"installed_at,omitempty"`
}

// Registry is stored at ~/.chronos/packages/.chmm-registry.json.
type Registry struct {
	Packages map[string]Installed `json:"packages"`
}

type installOptions struct {
	stack      map[string]bool
	skipIfSame bool
}

type preparedPackage struct {
	dir string
	mf  *Manifest
}

func packagesDir() string {
	if v := os.Getenv("CHMM_PACKAGES_DIR"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".chronos", "packages")
}

func registryPath() string { return filepath.Join(packagesDir(), ".chmm-registry.json") }

func githubAPIBase() string {
	if v := os.Getenv("CHMM_GITHUB_API"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://api.github.com"
}

func repoList() []string {
	out := []string{}
	add := func(r string) {
		r = strings.TrimSpace(r)
		if r == "" {
			return
		}
		for _, x := range out {
			if x == r {
				return
			}
		}
		out = append(out, r)
	}
	if v := os.Getenv("CHMM_REPO"); v != "" {
		for _, r := range strings.Split(v, ",") {
			add(r)
		}
	} else {
		add(defaultRepo)
	}
	for _, r := range fallbackRepos {
		add(r)
	}
	return out
}

func httpClient() *http.Client { return &http.Client{Timeout: 90 * time.Second} }

func httpGetBytes(rawurl string, accept string) ([]byte, int, error) {
	req, err := http.NewRequest(http.MethodGet, rawurl, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "chmm/"+version)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := httpClient().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	const maxPackage = 128 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPackage+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if len(data) > maxPackage {
		return nil, resp.StatusCode, fmt.Errorf("file exceeds 128 MB limit")
	}
	return data, resp.StatusCode, nil
}

func fetchRepoPackage(name string, preferredRepo string) (data []byte, repo string, err error) {
	if !validName(name) {
		return nil, "", fmt.Errorf("invalid package name %q", name)
	}
	repos := []string{}
	addRepo := func(r string) {
		r = strings.TrimSpace(r)
		if r == "" {
			return
		}
		for _, x := range repos {
			if x == r {
				return
			}
		}
		repos = append(repos, r)
	}
	addRepo(preferredRepo)
	for _, r := range repoList() {
		addRepo(r)
	}
	var lastErr error
	for _, r := range repos {
		apiURL := fmt.Sprintf("%s/repos/%s/contents/packages/%s/%s.chm",
			githubAPIBase(), r, name, name)
		b, status, e := httpGetBytes(apiURL, "application/vnd.github.raw")
		if e == nil {
			return b, r, nil
		}
		lastErr = e
		if status != http.StatusNotFound && status != 0 {
			// Try the raw host for repositories where the contents API is blocked.
			raw := fmt.Sprintf("https://raw.githubusercontent.com/%s/main/packages/%s/%s.chm", r, name, name)
			if rb, _, re := httpGetBytes(raw, ""); re == nil {
				return rb, r, nil
			}
		}
	}
	if lastErr == nil {
		lastErr = errors.New("package not found")
	}
	return nil, "", fmt.Errorf("package %q not found (checked %s; %v)", name, strings.Join(repos, "、"), lastErr)
}

func fetchURLPackage(rawurl string) ([]byte, error) {
	u, err := url.Parse(rawurl)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("invalid package URL: %s", rawurl)
	}
	b, _, err := httpGetBytes(rawurl, "")
	if err != nil {
		return nil, fmt.Errorf("failed to download %s: %v", rawurl, err)
	}
	return b, nil
}

func validName(s string) bool {
	if s == "" || len(s) > 64 || s == "." || s == ".." || strings.Contains(s, "..") {
		return false
	}
	return namePattern.MatchString(s)
}

func validRelPath(p string) bool {
	if p == "" || strings.ContainsRune(p, '\x00') {
		return false
	}
	p = strings.ReplaceAll(p, "\\", "/")
	if strings.HasPrefix(p, "/") || strings.Contains(p, ":") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func readManifestFile(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var mf Manifest
	if err := json.Unmarshal(data, &mf); err != nil {
		return nil, err
	}
	return &mf, nil
}

// readInstalledManifest reads chm.json, falling back to legacy manifest.json
// for packages installed by older chpp versions.
func readInstalledManifest(dir string) (*Manifest, error) {
	if mf, err := readManifestFile(filepath.Join(dir, "chm.json")); err == nil {
		return mf, nil
	}
	return readManifestFile(filepath.Join(dir, "manifest.json"))
}

func validateManifest(mf *Manifest, dir string) error {
	if mf == nil {
		return errors.New("chm.json is empty")
	}
	if mf.Name == "" {
		return errors.New("chm.json is missing name")
	}
	if !validName(mf.Name) {
		return fmt.Errorf("invalid chm.json name: %q", mf.Name)
	}
	if mf.Import == "" {
		return errors.New("chm.json is missing import (module import name)")
	}
	if !validName(mf.Import) {
		return fmt.Errorf("invalid chm.json import: %q", mf.Import)
	}
	if mf.Version == "" {
		mf.Version = "0.0.0"
	}
	mains := mf.Mains
	if len(mains) == 0 && mf.Main != "" {
		mains = []string{mf.Main}
	}
	if len(mains) == 0 {
		for _, cand := range []string{"index.chpp", "index.chr", "index.px"} {
			if st, err := os.Stat(filepath.Join(dir, cand)); err == nil && !st.IsDir() {
				mains = []string{cand}
				break
			}
		}
	}
	if len(mains) == 0 {
		return errors.New("chm.json has no main and the package has no index.chpp/index.chr/index.px")
	}
	for _, rel := range mains {
		if !validRelPath(rel) {
			return fmt.Errorf("invalid chm.json main path: %q", rel)
		}
		mainPath := filepath.Join(dir, filepath.FromSlash(rel))
		st, err := os.Stat(mainPath)
		if err != nil || st.IsDir() {
			return fmt.Errorf("main file specified by chm.json does not exist: %s", rel)
		}
	}
	mf.Mains = mains
	mf.Main = mains[0]
	if mf.Requires == nil {
		mf.Requires = map[string]string{}
	}
	for dep := range mf.Requires {
		if !validName(dep) {
			return fmt.Errorf("chm.json requires contains an invalid package name: %q", dep)
		}
	}
	for _, rel := range mf.Descriptions {
		if !validRelPath(rel) {
			return fmt.Errorf("invalid chm.json descriptions path: %q", rel)
		}
		descPath := filepath.Join(dir, filepath.FromSlash(rel))
		st, err := os.Stat(descPath)
		if err != nil || st.IsDir() {
			return fmt.Errorf("chm.json descriptions file does not exist: %s", rel)
		}
	}
	return nil
}

func normalizeArchivePath(name string) (string, bool, error) {
	raw := name
	name = strings.ReplaceAll(name, "\\", "/")
	dir := strings.HasSuffix(name, "/")
	name = strings.TrimSuffix(name, "/")
	for strings.HasPrefix(name, "./") {
		name = strings.TrimPrefix(name, "./")
	}
	if name == "" || name == "." {
		return "", dir, nil
	}
	if strings.HasPrefix(name, "/") || strings.Contains(name, ":") || strings.ContainsRune(name, '\x00') {
		return "", dir, fmt.Errorf("invalid path in package: %s", raw)
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", dir, fmt.Errorf("invalid path in package: %s", raw)
		}
	}
	return name, dir, nil
}

func extractArchive(data []byte, dest string) error {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) || bytes.HasPrefix(data, []byte("PK\x05\x06")) {
		return extractZipArchive(data, dest)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("not a valid .chm package (expected zip or tar.gz): %v", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	var total int64
	files := 0
	const maxTotal = 256 << 20
	const maxFile = 64 << 20
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("extract failed: %v", err)
		}
		if hdr.Typeflag == tar.TypeXHeader || hdr.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		rel, isDir, nerr := normalizeArchivePath(hdr.Name)
		if nerr != nil {
			return nerr
		}
		if rel == "" {
			continue
		}
		if seen[rel] {
			return fmt.Errorf("duplicate path in package: %s", rel)
		}
		seen[rel] = true
		target := filepath.Join(dest, filepath.FromSlash(rel))
		switch hdr.Typeflag {
		case tar.TypeDir:
			if !isDir {
				return fmt.Errorf("invalid directory entry: %s", hdr.Name)
			}
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if isDir {
				return fmt.Errorf("invalid file entry: %s", hdr.Name)
			}
			files++
			if files > 10000 {
				return errors.New("package contains more than 10000 files")
			}
			if hdr.Size < 0 || hdr.Size > maxFile {
				return fmt.Errorf("file too large: %s", rel)
			}
			total += hdr.Size
			if total > maxTotal {
				return errors.New("extracted package exceeds 256 MB limit")
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported entry type (%v) in package: %s", hdr.Typeflag, hdr.Name)
		}
	}
	return nil
}

// extractZipArchive unpacks a ZIP .chm with the same path-safety and size
// limits as the legacy tar.gz reader.
func extractZipArchive(data []byte, dest string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("not a valid .chm package (zip): %v", err)
	}
	seen := map[string]bool{}
	var total int64
	files := 0
	const maxTotal = 256 << 20
	const maxFile = 64 << 20
	for _, f := range zr.File {
		rel, isDir, nerr := normalizeArchivePath(f.Name)
		if nerr != nil {
			return nerr
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("unsupported symlink in package: %s", f.Name)
		}
		if mode&os.ModeType != 0 && !mode.IsRegular() && !mode.IsDir() {
			return fmt.Errorf("unsupported entry type in package: %s", f.Name)
		}
		if rel == "" {
			continue
		}
		if seen[rel] {
			return fmt.Errorf("duplicate path in package: %s", rel)
		}
		seen[rel] = true
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if isDir || f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		files++
		if files > 10000 {
			return errors.New("package contains more than 10000 files")
		}
		if f.UncompressedSize64 > maxFile {
			return fmt.Errorf("file too large: %s", rel)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		n, cerr := io.Copy(out, io.LimitReader(rc, maxFile+1))
		rc.Close()
		closeErr := out.Close()
		if cerr != nil {
			return cerr
		}
		if closeErr != nil {
			return closeErr
		}
		if n > maxFile {
			return fmt.Errorf("file too large: %s", rel)
		}
		total += n
		if total > maxTotal {
			return errors.New("extracted package exceeds 256 MB limit")
		}
	}
	return nil
}

func preparePackage(data []byte) (*preparedPackage, error) {
	base := packagesDir()
	if err := os.MkdirAll(base, 0o755); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(base, ".chmm-tmp-*")
	if err != nil {
		return nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	if err := extractArchive(data, dir); err != nil {
		cleanup()
		return nil, err
	}
	mfPath := filepath.Join(dir, "chm.json")
	mf, err := readManifestFile(mfPath)
	if err != nil {
		cleanup()
		if os.IsNotExist(err) {
			return nil, errors.New("not a valid .chm package: missing chm.json (legacy manifest.json-only packages are not accepted)")
		}
		return nil, fmt.Errorf("failed to parse chm.json: %v", err)
	}
	if err := validateManifest(mf, dir); err != nil {
		cleanup()
		return nil, err
	}
	return &preparedPackage{dir: dir, mf: mf}, nil
}

func loadRegistry() (*Registry, error) {
	reg := &Registry{Packages: map[string]Installed{}}
	if data, err := os.ReadFile(registryPath()); err == nil {
		if err := json.Unmarshal(data, reg); err != nil {
			return nil, fmt.Errorf("failed to read package registry: %v", err)
		}
		if reg.Packages == nil {
			reg.Packages = map[string]Installed{}
		}
	}
	// Discover packages installed by older chpp/chmm versions (no registry entry).
	if entries, err := os.ReadDir(packagesDir()); err == nil {
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			dir := filepath.Join(packagesDir(), e.Name())
			mf, merr := readInstalledManifest(dir)
			if merr != nil {
				continue
			}
			name := mf.Name
			if name == "" {
				name = e.Name()
			}
			if _, ok := reg.Packages[name]; ok {
				continue
			}
			imp := mf.Import
			if imp == "" {
				imp = e.Name()
			}
			reg.Packages[name] = Installed{
				Name: name, Import: imp, Version: mf.Version,
				SourceType: "installed",
			}
		}
	}
	return reg, nil
}

func saveRegistry(reg *Registry) error {
	if err := os.MkdirAll(packagesDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(packagesDir(), ".chmm-registry-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, registryPath()); err != nil {
		os.Remove(registryPath())
		if err2 := os.Rename(tmpName, registryPath()); err2 != nil {
			os.Remove(tmpName)
			return err2
		}
	}
	return nil
}

func findByImport(reg *Registry, imp string) (Installed, bool) {
	for _, e := range reg.Packages {
		if e.Import == imp {
			return e, true
		}
	}
	return Installed{}, false
}

// installPrepared installs a validated package (and its dependencies).
func installPrepared(p *preparedPackage, source, sourceType string, opts installOptions) (bool, error) {
	if opts.stack == nil {
		opts.stack = map[string]bool{}
	}
	if opts.stack[p.mf.Name] {
		return false, fmt.Errorf("circular dependency detected: %s", p.mf.Name)
	}
	opts.stack[p.mf.Name] = true
	defer delete(opts.stack, p.mf.Name)

	reg, err := loadRegistry()
	if err != nil {
		return false, err
	}

	// Dependencies are installed first from the package repository.
	deps := make([]string, 0, len(p.mf.Requires))
	for dep := range p.mf.Requires {
		deps = append(deps, dep)
	}
	sort.Strings(deps)
	for _, dep := range deps {
		constraint := p.mf.Requires[dep]
		if cur, ok := reg.Packages[dep]; ok && versionSatisfies(cur.Version, constraint) {
			continue
		}
		if opts.stack[dep] {
			return false, fmt.Errorf("circular dependency detected: %s -> %s", p.mf.Name, dep)
		}
		data, repo, ferr := fetchRepoPackage(dep, "")
		if ferr != nil {
			return false, fmt.Errorf("failed to install dependency %s: %v", dep, ferr)
		}
		dp, perr := preparePackage(data)
		if perr != nil {
			return false, fmt.Errorf("invalid package for dependency %s: %v", dep, perr)
		}
		if dp.mf.Name != dep {
			os.RemoveAll(dp.dir)
			return false, fmt.Errorf("dependency %s chm.json name is %q, mismatch", dep, dp.mf.Name)
		}
		changed, ierr := installPrepared(dp, repo, "repo", opts)
		os.RemoveAll(dp.dir)
		if ierr != nil {
			return false, fmt.Errorf("failed to install dependency %s: %v", dep, ierr)
		}
		_ = changed
		reg, err = loadRegistry()
		if err != nil {
			return false, err
		}
		cur, ok := reg.Packages[dep]
		if !ok || !versionSatisfies(cur.Version, constraint) {
			ver := "not installed"
			if ok {
				ver = cur.Version
			}
			return false, fmt.Errorf("dependency %s version does not satisfy %s (installed: %s)", dep, constraint, ver)
		}
	}

	if other, ok := findByImport(reg, p.mf.Import); ok && other.Name != p.mf.Name {
		return false, fmt.Errorf("import name %q is already used by package %q", p.mf.Import, other.Name)
	}

	if opts.skipIfSame {
		if cur, ok := reg.Packages[p.mf.Name]; ok && cur.Version == p.mf.Version && cur.Import == p.mf.Import {
			return false, nil
		}
	}

	old, hadOld := reg.Packages[p.mf.Name]
	dest := filepath.Join(packagesDir(), p.mf.Import)
	baseClean := filepath.Clean(packagesDir())
	if filepath.Dir(filepath.Clean(dest)) != baseClean {
		return false, fmt.Errorf("invalid install path: %s", dest)
	}
	if err := os.MkdirAll(baseClean, 0o755); err != nil {
		return false, err
	}
	var backup string
	if _, err := os.Stat(dest); err == nil {
		backup = dest + ".chmm-old-" + fmt.Sprintf("%d", time.Now().UnixNano())
		if err := os.Rename(dest, backup); err != nil {
			return false, fmt.Errorf("cannot replace existing installation: %v", err)
		}
	}
	if err := os.Rename(p.dir, dest); err != nil {
		if backup != "" {
			os.Rename(backup, dest)
		}
		return false, fmt.Errorf("failed to write install directory: %v", err)
	}
	if backup != "" {
		os.RemoveAll(backup)
	}
	if hadOld && old.Import != "" && old.Import != p.mf.Import {
		oldDir := filepath.Join(packagesDir(), old.Import)
		if filepath.Dir(filepath.Clean(oldDir)) == baseClean {
			os.RemoveAll(oldDir)
		}
	}
	reg.Packages[p.mf.Name] = Installed{
		Name:        p.mf.Name,
		Import:      p.mf.Import,
		Version:     p.mf.Version,
		Source:      source,
		SourceType:  sourceType,
		InstalledAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := saveRegistry(reg); err != nil {
		return false, err
	}
	return true, nil
}

func installTarget(target string, stdout, stderr io.Writer) int {
	if target == "" {
		fmt.Fprintln(stderr, "error: --install requires a package name, URL, or .chm file path")
		return 2
	}
	var data []byte
	var source, sourceType string
	var err error
	switch {
	case strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://"):
		data, err = fetchURLPackage(target)
		source, sourceType = target, "url"
	case fileExists(target) || strings.HasSuffix(strings.ToLower(target), ".chm"):
		abs, aerr := filepath.Abs(target)
		if aerr == nil {
			target = abs
		}
		data, err = os.ReadFile(target)
		source, sourceType = target, "file"
	default:
		if !validName(target) {
			fmt.Fprintf(stderr, "error: invalid package name %q (must start with a letter/digit/underscore; may contain . _ -)\n", target)
			return 1
		}
		var repo string
		data, repo, err = fetchRepoPackage(target, "")
		source, sourceType = repo, "repo"
		if err == nil {
			if p, perr := preparePackage(data); perr == nil {
				if p.mf.Name != target {
					os.RemoveAll(p.dir)
					fmt.Fprintf(stderr, "error: repository package %s chm.json name is %q, mismatch\n", target, p.mf.Name)
					return 1
				}
				os.RemoveAll(p.dir)
			} else {
				err = perr
			}
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	p, err := preparePackage(data)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	defer os.RemoveAll(p.dir)
	changed, err := installPrepared(p, source, sourceType, installOptions{})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if !changed {
		fmt.Fprintf(stdout, "Installed %s %s\n", p.mf.Name, p.mf.Version)
		return 0
	}
	fmt.Fprintf(stdout, "✓ Installed %s %s (import %q)\n", p.mf.Name, p.mf.Version, p.mf.Import)
	fmt.Fprintf(stdout, "  Location: %s\n", filepath.Join(packagesDir(), p.mf.Import))
	return 0
}

func removePackage(name string, stdout, stderr io.Writer) int {
	if name == "" {
		fmt.Fprintln(stderr, "error: --remove requires a package name")
		return 2
	}
	reg, err := loadRegistry()
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	entry, ok := reg.Packages[name]
	if !ok {
		for _, e := range reg.Packages {
			if e.Import == name {
				entry, ok = e, true
				break
			}
		}
	}
	if !ok {
		fmt.Fprintf(stderr, "error: package %q is not installed\n", name)
		return 1
	}
	dir := filepath.Join(packagesDir(), entry.Import)
	if filepath.Dir(filepath.Clean(dir)) != filepath.Clean(packagesDir()) {
		fmt.Fprintf(stderr, "error: invalid install directory\n")
		return 1
	}
	if _, err := os.Stat(dir); err == nil {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(stderr, "error: failed to remove %s: %v\n", dir, err)
			return 1
		}
	}
	delete(reg.Packages, entry.Name)
	if err := saveRegistry(reg); err != nil {
		fmt.Fprintf(stderr, "error: failed to update registry: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "✓ Removed %s\n", entry.Name)
	return 0
}

func updateOne(name string, entry Installed, stdout, stderr io.Writer) (bool, error) {
	var data []byte
	var err error
	source, sourceType := entry.Source, entry.SourceType
	switch entry.SourceType {
	case "url":
		data, err = fetchURLPackage(entry.Source)
	case "file":
		data, err = os.ReadFile(entry.Source)
	case "repo":
		var repo string
		data, repo, err = fetchRepoPackage(entry.Name, entry.Source)
		source = repo
	default:
		if entry.Source != "" {
			if data, err = os.ReadFile(entry.Source); err != nil {
				data, _, err = fetchRepoPackage(entry.Name, "")
				sourceType = "repo"
				source = entry.Source
			}
		} else {
			var repo string
			data, repo, err = fetchRepoPackage(entry.Name, "")
			source, sourceType = repo, "repo"
		}
	}
	if err != nil {
		return false, err
	}
	p, err := preparePackage(data)
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(p.dir)
	if p.mf.Name != entry.Name {
		return false, fmt.Errorf("updated package chm.json name %q does not match installed package %q", p.mf.Name, entry.Name)
	}
	if p.mf.Version == entry.Version && p.mf.Import == entry.Import {
		fmt.Fprintf(stdout, "  %s is already up to date (%s)\n", name, entry.Version)
		return false, nil
	}
	changed, err := installPrepared(p, source, sourceType, installOptions{skipIfSame: true})
	if err != nil {
		return false, err
	}
	if changed {
		fmt.Fprintf(stdout, "✓ Updated %s: %s → %s\n", name, entry.Version, p.mf.Version)
	}
	return changed, nil
}

func updatePackages(name string, stdout, stderr io.Writer) int {
	reg, err := loadRegistry()
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if name != "" {
		entry, ok := reg.Packages[name]
		if !ok {
			fmt.Fprintf(stderr, "error: package %q is not installed\n", name)
			return 1
		}
		if _, err := updateOne(name, entry, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "error: failed to update %s: %v\n", name, err)
			return 1
		}
		return 0
	}
	names := make([]string, 0, len(reg.Packages))
	for n := range reg.Packages {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		fmt.Fprintln(stdout, "No packages installed")
		return 0
	}
	failed := 0
	for _, n := range names {
		entry, ok := reg.Packages[n]
		if !ok {
			continue
		}
		if _, err := updateOne(n, entry, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "error: failed to update %s: %v\n", n, err)
			failed++
		}
	}
	if failed > 0 {
		return 1
	}
	return 0
}

func listPackages(stdout, stderr io.Writer) int {
	reg, err := loadRegistry()
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if len(reg.Packages) == 0 {
		fmt.Fprintf(stdout, "No packages installed yet (directory: %s)\n", packagesDir())
		return 0
	}
	names := make([]string, 0, len(reg.Packages))
	for n := range reg.Packages {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Fprintf(stdout, "Installed %d package(s) (%s):\n", len(names), packagesDir())
	for _, n := range names {
		e := reg.Packages[n]
		fmt.Fprintf(stdout, "  %-20s %-10s import=%-16s %s\n", e.Name, e.Version, e.Import, e.Source)
	}
	return 0
}

func repoPackageNames(keyword string) ([]string, error) {
	var lastErr error
	for _, repo := range repoList() {
		apiURL := fmt.Sprintf("%s/repos/%s/contents/packages", githubAPIBase(), repo)
		b, _, err := httpGetBytes(apiURL, "application/vnd.github+json")
		if err != nil {
			lastErr = err
			continue
		}
		var items []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		}
		if err := json.Unmarshal(b, &items); err != nil {
			lastErr = err
			continue
		}
		kw := strings.ToLower(keyword)
		names := []string{}
		for _, it := range items {
			if it.Type != "dir" {
				continue
			}
			if kw != "" && !strings.Contains(strings.ToLower(it.Name), kw) {
				continue
			}
			names = append(names, it.Name)
		}
		sort.Strings(names)
		return names, nil
	}
	if lastErr == nil {
		lastErr = errors.New("repository unavailable")
	}
	return nil, lastErr
}

func searchPackages(keyword string, stdout, stderr io.Writer) int {
	names, err := repoPackageNames(keyword)
	if err != nil {
		fmt.Fprintf(stderr, "error: failed to query package repository: %v\n", err)
		return 1
	}
	if len(names) == 0 {
		fmt.Fprintln(stdout, "(no matching packages)")
		return 0
	}
	reg, _ := loadRegistry()
	for _, n := range names {
		mark := " "
		if reg != nil {
			if _, ok := reg.Packages[n]; ok {
				mark = "✓"
			}
		}
		fmt.Fprintf(stdout, "  %s %s\n", mark, n)
	}
	return 0
}

func infoPackage(name string, stdout, stderr io.Writer) int {
	if !validName(name) {
		fmt.Fprintf(stderr, "error: invalid package name %q\n", name)
		return 1
	}
	reg, _ := loadRegistry()
	if reg != nil {
		if e, ok := reg.Packages[name]; ok {
			fmt.Fprintf(stdout, "Installed: %s %s\n  import: %s\n  Location: %s\n  Source: %s (%s)\n",
				e.Name, e.Version, e.Import, filepath.Join(packagesDir(), e.Import), e.Source, e.SourceType)
			if mf, err := readInstalledManifest(filepath.Join(packagesDir(), e.Import)); err == nil {
				if mf.Description != "" {
					fmt.Fprintf(stdout, "  Description: %s\n", mf.Description)
				}
				if mf.Author != "" {
					fmt.Fprintf(stdout, "  Author: %s\n", mf.Author)
				}
				printChmDescriptions(stdout, filepath.Join(packagesDir(), e.Import), mf.Descriptions)
			}
			return 0
		}
	}
	data, repo, err := fetchRepoPackage(name, "")
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	p, err := preparePackage(data)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	defer os.RemoveAll(p.dir)
	fmt.Fprintf(stdout, "%s %s (not installed, repository %s)\n", p.mf.Name, p.mf.Version, repo)
	if p.mf.Description != "" {
		fmt.Fprintf(stdout, "  Description: %s\n", p.mf.Description)
	}
	if p.mf.Author != "" {
		fmt.Fprintf(stdout, "  Author: %s\n", p.mf.Author)
	}
	printChmDescriptions(stdout, p.dir, p.mf.Descriptions)
	fmt.Fprintf(stdout, "  import: %s\n  main: %s\n", p.mf.Import, p.mf.Main)
	return 0
}

// printChmDescriptions lists the manifest's descriptions files and prints
// their non-empty contents.
func printChmDescriptions(w io.Writer, baseDir string, descriptions []string) {
	if len(descriptions) == 0 {
		return
	}
	fmt.Fprintln(w, "  descriptions:")
	for _, rel := range descriptions {
		fmt.Fprintf(w, "    %s\n", rel)
		data, err := os.ReadFile(filepath.Join(baseDir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		text := strings.TrimRight(string(data), "\r\n")
		if text == "" {
			continue
		}
		for _, line := range strings.Split(text, "\n") {
			fmt.Fprintf(w, "      %s\n", strings.TrimRight(line, "\r"))
		}
	}
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func usage(w io.Writer) {
	fmt.Fprintf(w, `chmm %s — Chronospp package manager

Usage:
  chmm --install <name|URL|.chm file>   Install a package (from %s, URL, or local .chm)
  chmm --remove <name>                  Remove an installed package
  chmm --update [name]                  Update one package, or all packages if omitted
  chmm --list                           List installed packages
  chmm --search [keyword]               Search packages in the repository
  chmm --info <name>                    Show package details
  chmm --version                        Show version
  chmm --help                           Show this help

Subcommands install/remove/update/list/search/info are also accepted.

Package format: a .chm is a ZIP (legacy tar.gz is also accepted) whose root must contain chm.json:
  {
    "name": "json",                // package name (used by --remove/--update/repository index)
    "import": "json",              // module name used by import "json" (install directory name)
    "version": [1, 0, 0],          // or "1.0.0" (legacy string)
    "main": ["main/json.chpp"],    // first entry is the import entry; other files stay available by path
    "requires": [],                // package name array, or legacy object {name: constraint}
    "descriptions": ["README.md"]  // optional Markdown docs
  }
A .chm without chm.json (or with an invalid manifest) fails to install.
Install directory: %s (override with CHMM_PACKAGES_DIR)
Package repository: %s (override with CHMM_REPO=owner/repo)
`, version, defaultRepo, packagesDir(), defaultRepo)
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	a := args[0]
	rest := args[1:]
	switch a {
	case "--install", "-i", "install":
		if len(rest) == 0 {
			fmt.Fprintln(stderr, "error: --install requires a package name, URL, or .chm file path")
			return 2
		}
		return installTarget(rest[0], stdout, stderr)
	case "--remove", "--uninstall", "-r", "remove", "uninstall":
		if len(rest) == 0 {
			fmt.Fprintln(stderr, "error: --remove requires a package name")
			return 2
		}
		return removePackage(rest[0], stdout, stderr)
	case "--update", "--upgrade", "-u", "update", "upgrade":
		name := ""
		if len(rest) > 0 {
			name = rest[0]
		}
		return updatePackages(name, stdout, stderr)
	case "--list", "--freeze", "list", "freeze":
		return listPackages(stdout, stderr)
	case "--search", "search":
		kw := ""
		if len(rest) > 0 {
			kw = rest[0]
		}
		return searchPackages(kw, stdout, stderr)
	case "--info", "info":
		if len(rest) == 0 {
			fmt.Fprintln(stderr, "error: --info requires a package name")
			return 2
		}
		return infoPackage(rest[0], stdout, stderr)
	case "--version", "-v", "version":
		fmt.Fprintf(stdout, "chmm %s\n", version)
		return 0
	case "--help", "-h", "help":
		usage(stdout)
		return 0
	default:
		if strings.HasPrefix(a, "--install=") {
			return installTarget(strings.TrimPrefix(a, "--install="), stdout, stderr)
		}
		if strings.HasPrefix(a, "--remove=") {
			return removePackage(strings.TrimPrefix(a, "--remove="), stdout, stderr)
		}
		if strings.HasPrefix(a, "--update=") {
			return updatePackages(strings.TrimPrefix(a, "--update="), stdout, stderr)
		}
		fmt.Fprintf(stderr, "error: unknown argument %q\n\n", a)
		usage(stderr)
		return 2
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// ── version constraints (same syntax as chpp install) ─────────────────────

func versionSatisfies(version, constraint string) bool {
	constraint = strings.TrimSpace(constraint)
	if constraint == "" || constraint == "*" {
		return true
	}
	if strings.Contains(constraint, "||") {
		for _, branch := range strings.Split(constraint, "||") {
			if versionSatisfies(version, branch) {
				return true
			}
		}
		return false
	}
	if fields := strings.Fields(constraint); len(fields) > 1 {
		for _, f := range fields {
			if !versionSatisfies(version, f) {
				return false
			}
		}
		return true
	}
	if !strings.ContainsAny(constraint, "<>=^~") {
		return version == constraint
	}
	op := ""
	rest := constraint
	for _, prefix := range []string{"!=", ">=", "<=", "^", "~", ">", "<", "="} {
		if strings.HasPrefix(constraint, prefix) {
			op = prefix
			rest = strings.TrimSpace(constraint[len(prefix):])
			break
		}
	}
	cmp := compareVersions(version, rest)
	switch op {
	case "!=":
		return cmp != 0
	case ">=":
		return cmp >= 0
	case "<=":
		return cmp <= 0
	case ">":
		return cmp > 0
	case "<":
		return cmp < 0
	case "=", "":
		return cmp == 0
	case "^":
		if cmp < 0 {
			return false
		}
		vMajor := strings.Split(version, ".")[0]
		cMajor := strings.Split(rest, ".")[0]
		return vMajor == cMajor
	case "~":
		if cmp < 0 {
			return false
		}
		vParts := strings.Split(version, ".")
		cParts := strings.Split(rest, ".")
		if len(vParts) < 2 || len(cParts) < 2 {
			return true
		}
		return vParts[0] == cParts[0] && vParts[1] == cParts[1]
	}
	return false
}

func compareVersions(a, b string) int {
	parse := func(v string) []int {
		v = strings.TrimPrefix(v, "v")
		if i := strings.IndexAny(v, "-+"); i >= 0 {
			v = v[:i]
		}
		parts := strings.Split(v, ".")
		out := make([]int, len(parts))
		for i, p := range parts {
			n := 0
			for _, r := range p {
				if r < '0' || r > '9' {
					break
				}
				n = n*10 + int(r-'0')
			}
			out[i] = n
		}
		return out
	}
	av, bv := parse(a), parse(b)
	maxLen := len(av)
	if len(bv) > maxLen {
		maxLen = len(bv)
	}
	for i := 0; i < maxLen; i++ {
		var x, y int
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}
