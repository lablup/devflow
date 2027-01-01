package cli

import (
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lablup/devflow/internal/gitrepo"
	"github.com/lablup/devflow/internal/golang"
)

// changedTests returns, for each target with one, the tests that the commits
// since the merge base of base added or changed.
func changedTests(repo repository, dir, base string, stderr io.Writer) (map[string][]string, error) {
	mergeBase, err := gitrepo.MergeBase(repo.root, base)
	if err != nil {
		return nil, err
	}
	changes, err := gitrepo.Changes(repo.root, mergeBase, repo.commit)
	if err != nil {
		return nil, err
	}
	before, err := gitrepo.Files(repo.root, mergeBase)
	if err != nil {
		return nil, err
	}
	// The sources of the functions at the merge base, by package (directory
	// and package name) and function name. Only a changed file can hold what a
	// function of the package was.
	type function struct{ dir, pkg, name string }
	old := map[function][]string{}
	changed := map[string]bool{}
	for _, c := range changes {
		if !strings.HasSuffix(c.Path, "_test.go") {
			continue
		}
		if !c.Deleted {
			changed[c.Path] = true
		}
		if !slices.Contains(before, c.Path) {
			continue
		}
		data, _, err := gitrepo.FileAt(repo.root, mergeBase, c.Path)
		if err != nil {
			return nil, err
		}
		// Nothing is known of a file that did not parse.
		pkg, funcs, err := golang.TestFuncs(c.Path, data)
		if err != nil {
			continue
		}
		for name, src := range funcs {
			key := function{path.Dir(c.Path), pkg, name}
			old[key] = append(old[key], src)
		}
	}
	if len(changed) == 0 {
		return map[string][]string{}, nil
	}
	head, err := gitrepo.Files(repo.root, repo.commit)
	if err != nil {
		return nil, err
	}
	// The files that the build flags of the check compile.
	packages, err := golang.Packages(dir, repo.check.Args, repo.check.Packages, stderr)
	if err != nil {
		return nil, err
	}
	// go list and the root may reach the same directory by different links.
	root, err := filepath.EvalSymlinks(repo.root)
	if err != nil {
		return nil, err
	}
	selected := map[string]map[string]bool{}
	for _, p := range packages {
		full, err := filepath.EvalSymlinks(p.Dir)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, full)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		for _, f := range slices.Concat(p.TestGoFiles, p.XTestGoFiles, p.InvalidGoFiles) {
			name := path.Join(filepath.ToSlash(rel), f)
			if !changed[name] {
				continue
			}
			var data []byte
			if slices.Contains(head, name) {
				data, _, err = gitrepo.FileAt(repo.root, repo.commit, name)
			} else { // a symbolic link
				data, err = os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
			}
			if err != nil {
				return nil, err
			}
			pkg, funcs, err := golang.TestFuncs(name, data)
			if err != nil {
				return nil, err
			}
			for fn, src := range funcs {
				if slices.Contains(old[function{path.Dir(name), pkg, fn}], src) {
					continue
				}
				if selected[p.ImportPath] == nil {
					selected[p.ImportPath] = map[string]bool{}
				}
				selected[p.ImportPath][fn] = true
			}
		}
	}
	tests := map[string][]string{}
	for name, set := range selected {
		tests[name] = slices.Sorted(maps.Keys(set))
	}
	return tests, nil
}
