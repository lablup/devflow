// Package golang lists and tests Go packages.
package golang

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// ModuleDir resolves dir inside the repository at root, following symlinks.
func ModuleDir(root, dir string) (string, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	full, err := filepath.EvalSymlinks(filepath.Join(realRoot, dir))
	if err != nil {
		return "", fmt.Errorf("dir %q: %w", dir, err)
	}
	rel, err := filepath.Rel(realRoot, full)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("dir %q points outside the repository", dir)
	}
	return full, nil
}

// Package is a package as reported by `go list`.
type Package struct {
	ImportPath string
	Dir        string
	Match      []string
	Error      *struct{ Err string }

	GoFiles, CgoFiles, CFiles, CXXFiles, MFiles, HFiles, FFiles, SFiles []string
	SwigFiles, SwigCXXFiles, SysoFiles, EmbedFiles                      []string
	IgnoredGoFiles, IgnoredOtherFiles, InvalidGoFiles                   []string
	TestGoFiles, XTestGoFiles, TestEmbedFiles, XTestEmbedFiles          []string
}

// Files are the sources, tests and embedded files, relative to Dir.
func (p *Package) Files() []string {
	return slices.Concat(p.GoFiles, p.CgoFiles, p.CFiles, p.CXXFiles, p.MFiles, p.HFiles, p.FFiles, p.SFiles,
		p.SwigFiles, p.SwigCXXFiles, p.SysoFiles, p.EmbedFiles, p.IgnoredGoFiles, p.IgnoredOtherFiles,
		p.InvalidGoFiles, p.TestGoFiles, p.XTestGoFiles, p.TestEmbedFiles, p.XTestEmbedFiles)
}

// testOnly reports whether the package loads and has nothing but tests.
func (p *Package) testOnly() bool {
	return p.Error == nil && len(p.GoFiles)+len(p.CgoFiles) == 0 && len(p.TestGoFiles)+len(p.XTestGoFiles) > 0
}

const listFields = "ImportPath,Dir,Match,Error," +
	"GoFiles,CgoFiles,CFiles,CXXFiles,MFiles,HFiles,FFiles,SFiles,SwigFiles,SwigCXXFiles,SysoFiles,EmbedFiles," +
	"IgnoredGoFiles,IgnoredOtherFiles,InvalidGoFiles,TestGoFiles,XTestGoFiles,TestEmbedFiles,XTestEmbedFiles"

type listing struct {
	packages []Package
	matched  map[string]bool // patterns that matched a package
	reasons  []string        // errors that are not packages
}

// list runs `go list`. It fails if a pattern matched packages and also reported
// an error that is not a package: with -e, `go list` stops at a directory it
// cannot read and leaves out the packages after it.
func list(dir string, flags, patterns []string, stderr io.Writer) (*listing, error) {
	cmd := exec.Command("go", slices.Concat([]string{"list", "-e", "-json=" + listFields}, flags, patterns)...)
	cmd.Dir = dir
	var stdout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	l := &listing{matched: map[string]bool{}}
	broken := map[string]string{}
	for dec := json.NewDecoder(&stdout); ; {
		var pkg Package
		if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		// With -e, a pattern without a package is reported as a broken one.
		if pkg.Error != nil && len(pkg.Files()) == 0 {
			reason := strings.TrimSpace(pkg.Error.Err)
			l.reasons = append(l.reasons, reason)
			for _, m := range pkg.Match {
				broken[m] = reason
			}
			continue
		}
		l.packages = append(l.packages, pkg)
		for _, m := range pkg.Match {
			l.matched[m] = true
		}
	}
	for _, p := range patterns {
		if m := cleanPattern(p); l.matched[m] && broken[m] != "" {
			return nil, fmt.Errorf("go list %s: %s", p, broken[m])
		}
	}
	return l, nil
}

// unmatched fails unless every pattern matched a package.
func (l *listing) unmatched(patterns []string) error {
	var unmatched []string
	for _, p := range patterns {
		if !l.matched[cleanPattern(p)] {
			unmatched = append(unmatched, p)
		}
	}
	if len(unmatched) == 0 {
		return nil
	}
	msg := "no packages match " + strings.Join(unmatched, ", ")
	if len(l.reasons) > 0 {
		msg += ": " + strings.Join(l.reasons, "; ")
	}
	return errors.New(msg)
}

func importPaths(packages []Package) []string {
	names := []string{}
	for _, p := range packages {
		names = append(names, p.ImportPath)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// List returns the import paths matching the patterns, sorted, as built with the
// arguments of `go test`. Every pattern must match a package. Packages that do not build are included so that testing
// them fails.
func List(dir string, args, patterns []string, stderr io.Writer) ([]string, error) {
	l, err := list(dir, BuildFlags(args), patterns, stderr)
	if err != nil {
		return nil, err
	}
	if err := l.unmatched(patterns); err != nil {
		return nil, err
	}
	return importPaths(l.packages), nil
}

// Packages returns the packages matching any of the patterns, as built with the
// arguments of `go test`. It fails if `go list` reports an error that is not a
// package, such as a module it cannot find: the list would lack packages.
func Packages(dir string, args, patterns []string, stderr io.Writer) ([]Package, error) {
	l, err := list(dir, BuildFlags(args), patterns, stderr)
	if err != nil {
		return nil, err
	}
	if len(l.reasons) > 0 {
		return nil, fmt.Errorf("go list: %s", strings.Join(l.reasons, "; "))
	}
	return l.packages, nil
}

// cleanPattern spells a pattern the way `go list` reports it in Match.
func cleanPattern(p string) string {
	switch {
	case filepath.IsAbs(p):
		return filepath.Clean(p)
	case strings.HasPrefix(p, "./"):
		if p = "./" + path.Clean(p); p == "./." {
			return "."
		}
		return p
	}
	return path.Clean(p)
}
