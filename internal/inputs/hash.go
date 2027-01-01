// Package inputs hashes what the result of a Go test target depends on, and
// checks that a test run read nothing else.
package inputs

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lablup/devflow/internal/plan"
)

// Request says what to hash.
type Request struct {
	Root    string // repository root
	Dir     string // module directory, inside Root
	Targets []string
	Args    []string // arguments of `go test`
	Record  plan.Record
}

// Target holds the hash of one target and what its test run may read.
type Target struct {
	// Hash is empty if the inputs cannot all be known; Unknown says why.
	Hash    string
	Unknown string
	// Dir is the package directory.
	Dir      string
	HasTests bool

	root     string
	testdata string
	// files are the hashed files, dirs the directories leading to them.
	files, dirs map[string]bool
}

// Set is the result of Compute.
type Set struct {
	Targets map[string]*Target

	env []string // names that tests may read
	// outside are the names of the paths of `record.outside`.
	outside map[string]string
	// toolchain are directories whose content does not need to be hashed.
	toolchain []string
}

// hashedEnv are the `go env` values that affect a build or a test.
var hashedEnv = []string{
	"GOVERSION", "GOOS", "GOARCH", "GOFLAGS", "GOEXPERIMENT", "GOFIPS140",
	"GO386", "GOAMD64", "GOARM", "GOARM64", "GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
	"CGO_ENABLED", "CC", "CXX", "CGO_CFLAGS", "CGO_CPPFLAGS", "CGO_CXXFLAGS", "CGO_FFLAGS", "CGO_LDFLAGS",
}

// Compute hashes every target of the request.
func Compute(r Request, stderr io.Writer) (*Set, error) {
	root, err := filepath.EvalSymlinks(r.Root)
	if err != nil {
		return nil, err
	}
	env, err := goEnv(r.Dir, append([]string{"GOROOT", "GOMODCACHE", "GOMOD", "GOWORK"}, hashedEnv...))
	if err != nil {
		return nil, err
	}
	flags := parseFlags(env["GOFLAGS"], r.Args)
	packages, err := list(r.Dir, flags.build, r.Targets, stderr)
	if err != nil {
		return nil, err
	}
	h := &hasher{root: root, cache: map[string]fileSum{}}
	if h.outside, err = outsidePaths(root, r.Record.Outside); err != nil {
		return nil, err
	}
	common, err := h.common(r, env)
	if err != nil {
		return nil, err
	}
	if h.extra, err = h.recordFiles(r.Record.Files); err != nil {
		return nil, err
	}
	set := &Set{
		Targets:   map[string]*Target{},
		env:       slices.Concat(r.Record.Env, []string{"TMPDIR", "GOTMPDIR", "PWD", "GODEBUG"}),
		toolchain: resolveAll(env["GOROOT"], env["GOMODCACHE"]),
		outside:   h.outside.names,
	}
	modcache := resolve(env["GOMODCACHE"])
	for _, name := range r.Targets {
		t, err := h.target(name, packages, common, env, modcache)
		if err != nil {
			return nil, err
		}
		if flags.unknown != "" {
			t.Hash, t.Unknown = "", flags.unknown+" may read files that are not hashed"
		}
		if h.outside.unknown != "" {
			t.Hash, t.Unknown = "", h.outside.unknown
		}
		set.Targets[name] = t
	}
	return set, nil
}

func goEnv(dir string, names []string) (map[string]string, error) {
	var env map[string]string
	err := goJSON(dir, io.Discard, append([]string{"env", "-json"}, names...), func(decode func(any) error) error {
		return decode(&env)
	})
	return env, err
}

// digest hashes a sequence of strings, each prefixed with its length.
type digest struct{ hash.Hash }

func newDigest() digest { return digest{sha256.New()} }

func (d digest) add(values ...string) {
	for _, v := range values {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(v)))
		d.Write(size[:])
		io.WriteString(d, v)
	}
}

func (d digest) sum() string { return hex.EncodeToString(d.Sum(nil)) }

type fileSum struct {
	sum, real string
}

type hasher struct {
	root    string
	cache   map[string]fileSum
	extra   []string // files of `record.files`
	outside outside
}

// errUnknown marks an input that cannot be hashed.
var errUnknown = errors.New("cannot be hashed")

// missing is the digest of a file that does not exist.
const missing = "missing"

func (h *hasher) rel(path string) string {
	rel, err := filepath.Rel(h.root, path)
	if err != nil {
		rel = filepath.Base(path)
	}
	return filepath.ToSlash(rel)
}

// file returns the digest of the file at path and the path it resolves to.
func (h *hasher) file(path string) (fileSum, error) {
	if s, ok := h.cache[path]; ok {
		return s, nil
	}
	// An unreadable input makes the target unknown, without naming an absolute
	// path.
	unknown := fmt.Errorf("%s %w", h.rel(path), errUnknown)
	s := fileSum{sum: missing, real: resolve(path)}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil || !info.Mode().IsRegular():
		return s, unknown
	default:
		if s.sum, err = contentSum(path, info); err != nil {
			return s, unknown
		}
	}
	h.cache[path] = s
	return s, nil
}

// contentSum is the digest of the content and the executable bits of a regular
// file.
func contentSum(path string, info fs.FileInfo) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	d := sha256.New()
	if _, err := io.Copy(d, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x %o", d.Sum(nil), info.Mode().Perm()&0o111), nil
}

// common hashes the inputs shared by every target.
func (h *hasher) common(r Request, env map[string]string) (string, error) {
	d := newDigest()
	version, err := devflowVersion()
	if err != nil {
		return "", err
	}
	d.add("devflow", version)
	for _, name := range hashedEnv {
		d.add("goenv", name, env[name])
	}
	d.add("allow_skips", fmt.Sprint(len(r.Record.AllowSkips)))
	d.add(r.Record.AllowSkips...)
	d.add("args", fmt.Sprint(len(r.Args)))
	d.add(r.Args...)
	for _, name := range append([]string{"GODEBUG"}, r.Record.Env...) {
		value, ok := os.LookupEnv(name)
		d.add("env", name, fmt.Sprint(ok), value)
	}
	for _, name := range sortedKeys(r.Record.Inputs) {
		d.add("input", name, r.Record.Inputs[name])
	}
	for _, name := range sortedKeys(r.Record.Tools) {
		command := r.Record.Tools[name]
		if len(command) == 0 {
			return "", fmt.Errorf("tool %q has no command", name)
		}
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Dir = r.Root
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("tool %q: %w", name, err)
		}
		d.add("tool", name, string(out))
	}
	// Nothing is added without paths.
	for i, written := range r.Record.Outside {
		d.add("outside", written, h.outside.states[i].state, h.outside.states[i].target)
	}
	return d.sum(), nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (h *hasher) target(name string, packages map[string]*pkg, common string, env map[string]string, modcache string) (*Target, error) {
	t := &Target{root: h.root, files: map[string]bool{}, dirs: map[string]bool{}}
	own := packages[name]
	if own == nil {
		t.Unknown = "the package is not listed"
		return t, nil
	}
	t.Dir = resolve(own.Dir)
	t.HasTests = len(own.TestGoFiles)+len(own.XTestGoFiles) > 0
	t.testdata = filepath.Join(t.Dir, "testdata")

	// The test main package depends on everything the test binary links.
	top := own
	if main := packages[name+".test"]; main != nil {
		top = main
	}

	paths, versions := map[string]bool{}, map[string]bool{}
	module := func(gomod string) {
		if gomod != "" {
			paths[gomod] = true
			paths[strings.TrimSuffix(gomod, ".mod")+".sum"] = true
		}
	}
	module(env["GOMOD"])
	if work := env["GOWORK"]; work != "" && work != "off" {
		paths[work] = true
		paths[work+".sum"] = true
	}
	if gomod := env["GOMOD"]; gomod != "" {
		paths[filepath.Join(filepath.Dir(gomod), "vendor", "modules.txt")] = true
	}
	for _, path := range h.extra {
		paths[path] = true
	}

	for _, id := range append([]string{name, top.ImportPath}, top.Deps...) {
		p := packages[id]
		if p == nil {
			t.Unknown = "a dependency is not listed"
			return t, nil
		}
		if p.Error != nil || len(p.DepsErrors) > 0 {
			t.Unknown = "the package or a dependency cannot be loaded"
			return t, nil
		}
		base, _, _ := strings.Cut(p.ImportPath, " ")
		// The test main package is generated; the external test package has
		// the directory and files of the target.
		if p.Standard || base == name+".test" || (p.ForTest == name && base == name+"_test") {
			continue
		}
		dir := resolve(p.Dir)
		if !p.local(within(dir, h.root) && !within(dir, modcache)) {
			// go.sum may not change with the selected version: another
			// module of a workspace can raise it.
			versions[p.version()] = true
			continue
		}
		files := p.files()
		if base == name {
			files = append(files, p.testFiles()...)
		}
		for _, f := range files {
			if !filepath.IsAbs(f) {
				f = filepath.Join(dir, f)
			}
			paths[f] = true
		}
		if p.Module != nil {
			module(p.Module.GoMod)
		}
		if pgo := filepath.Join(dir, "default.pgo"); exists(pgo) {
			paths[pgo] = true
		}
	}

	d := newDigest()
	d.add(common, name)
	d.add("modules", fmt.Sprint(len(versions)))
	d.add(sortedKeys(versions)...)
	err := h.hashTarget(t, d, paths)
	switch {
	case errors.Is(err, errUnknown):
		t.Unknown = err.Error()
	case err != nil:
		return nil, err
	default:
		t.Hash = d.sum()
	}
	return t, nil
}

func (h *hasher) allow(t *Target, paths ...string) {
	for _, p := range paths {
		t.files[p] = true
		for dir := filepath.Dir(p); within(dir, h.root); dir = filepath.Dir(dir) {
			t.dirs[dir] = true
			if dir == h.root {
				break
			}
		}
	}
}

// hashTarget adds the files at paths and the testdata of the target to d.
func (h *hasher) hashTarget(t *Target, d digest, paths map[string]bool) error {
	record := func(kind, path string) error {
		s, err := h.file(path)
		if err != nil {
			return err
		}
		d.add(kind, h.rel(path), s.sum)
		if s.sum != missing {
			h.allow(t, path, s.real)
		}
		return nil
	}
	for _, path := range sortedKeys(paths) {
		if err := record("file", path); err != nil {
			return err
		}
	}

	if info, err := os.Lstat(t.testdata); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symbolic link and %w", h.rel(t.testdata), errUnknown)
	}
	return filepath.WalkDir(t.testdata, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist) && path == t.testdata:
			return nil
		case err != nil:
			return fmt.Errorf("%s %w", h.rel(path), errUnknown)
		case entry.IsDir():
			d.add("testdata dir", h.rel(path))
			return nil
		}
		return record("testdata", path)
	})
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// recordFiles returns the files matching the configured globs.
func (h *hasher) recordFiles(patterns []string) ([]string, error) {
	var paths []string
	for _, pattern := range patterns {
		matches, err := fs.Glob(os.DirFS(h.root), pattern)
		if err != nil {
			return nil, fmt.Errorf("record file pattern %q: %w", pattern, err)
		}
		matched := false
		for _, m := range matches {
			path := filepath.Join(h.root, filepath.FromSlash(m))
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				paths = append(paths, path)
				matched = true
			}
		}
		if !matched {
			return nil, fmt.Errorf("no files match record file pattern %q", pattern)
		}
	}
	return paths, nil
}

// resolve follows the symbolic links of the part of path that exists.
func resolve(path string) string {
	if path == "" {
		return ""
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(resolve(parent), filepath.Base(path))
}

func resolveAll(paths ...string) []string {
	var out []string
	for _, p := range paths {
		if p != "" {
			out = append(out, resolve(p))
		}
	}
	return out
}

// within reports whether path is dir or below it.
func within(path, dir string) bool {
	if dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}
