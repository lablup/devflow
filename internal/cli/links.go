package cli

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lablup/devflow/internal/scope"
)

// maxLinks bounds the links followed for one path.
const maxLinks = 40

// linked returns the paths inside root that the symbolic links among the files
// of the package and its testdata lead to.
func linked(root string, p scope.Package) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	var walk func(name string) error
	follow := func(name string) error {
		for _, to := range linkPaths(root, name) {
			if seen[to] {
				continue
			}
			seen[to] = true
			out = append(out, to)
			// A linked directory may hold further links.
			if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(to))); err == nil && info.IsDir() {
				if err := walk(to); err != nil {
					return err
				}
			}
		}
		return nil
	}
	isLink := func(name string) bool {
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
		return err == nil && info.Mode()&fs.ModeSymlink != 0
	}
	walk = func(dir string) error {
		return filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(full string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || d.Type()&fs.ModeSymlink == 0 {
				return err
			}
			rel, err := filepath.Rel(root, full)
			if err != nil {
				return err
			}
			return follow(filepath.ToSlash(rel))
		})
	}
	for _, f := range p.Files {
		if isLink(f) {
			if err := follow(f); err != nil {
				return nil, err
			}
		}
	}
	if err := walk(path.Join(p.Dir, "testdata")); err != nil {
		return nil, err
	}
	slices.Sort(out)
	return out, nil
}

// linkPaths resolves the symbolic links of name, relative to root, and returns
// every further link on the way and where it ends, which need not exist. A way
// that leaves root ends there.
func linkPaths(root, name string) []string {
	var out []string
	current, rest, links := ".", strings.Split(name, "/"), 0
	for len(rest) > 0 {
		element := rest[0]
		rest = rest[1:]
		next := path.Join(current, element)
		if !filepath.IsLocal(next) {
			return out
		}
		target, err := os.Readlink(filepath.Join(root, filepath.FromSlash(next)))
		if err != nil {
			current = next
			continue
		}
		if links++; links > maxLinks {
			return out
		}
		if next != name {
			out = append(out, next)
		}
		if filepath.IsAbs(target) {
			if target, err = filepath.Rel(root, target); err != nil || !filepath.IsLocal(target) {
				return out
			}
			current = "."
		}
		rest = append(strings.Split(filepath.ToSlash(target), "/"), rest...)
	}
	return append(out, current)
}
