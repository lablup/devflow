package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lablup/devflow/internal/gitrepo"
	"github.com/lablup/devflow/internal/golang"
	"github.com/lablup/devflow/internal/scope"
)

// maxListed bounds the files named in a reason.
const maxListed = 3

// changedScope returns the targets, out of names, that the commits since the
// merge base of base call for, and says why.
func changedScope(repo repository, dir, base string, names, always []string, stderr io.Writer) ([]string, string, error) {
	mergeBase, err := gitrepo.MergeBase(repo.root, base)
	if err != nil {
		return nil, "", err
	}
	files, err := gitrepo.Changes(repo.root, mergeBase, repo.commit)
	if err != nil {
		return nil, "", err
	}
	changes := make([]scope.Change, len(files))
	deleted := false
	for i, f := range files {
		changes[i] = scope.Change{Path: f.Path, Deleted: f.Deleted}
		deleted = deleted || f.Deleted
	}
	// Every package of the module owns its files, whether or not it is a target.
	patterns := append([]string{"./..."}, repo.check.Packages...)
	head, err := packagesBelow(repo.root, dir, repo.check.Args, patterns, stderr)
	if err != nil {
		return nil, "", err
	}
	var before []scope.Package
	var beforeNames []string
	if deleted {
		if before, beforeNames, err = basePackages(repo, mergeBase, patterns, stderr); err != nil {
			// What the deleted files belonged to is unknown.
			fmt.Fprintf(stderr, "devflow: cannot list the packages of the merge base: %v\n", err)
			return names, fmt.Sprintf("scope changed: all %d targets, the packages of the merge base cannot be listed", len(names)), nil
		}
	}
	r := scope.Select(changes,
		scope.Commit{Packages: head, Targets: names},
		scope.Commit{Packages: before, Targets: beforeNames},
		repo.check.Changed.Files)
	switch {
	case len(r.Unmatched) > 0:
		return names, fmt.Sprintf("scope changed: all %d targets, no rule for %s", len(names), listed(r.Unmatched)), nil
	case len(r.All) > 0:
		return names, fmt.Sprintf("scope changed: all %d targets, by the rule for %s", len(names), listed(r.All)), nil
	}
	var byRules []string
	if len(r.Patterns) > 0 {
		if byRules, err = golang.List(dir, repo.check.Args, r.Patterns, stderr); err != nil {
			return nil, "", fmt.Errorf("changed.files: %w", err)
		}
	}
	selected := []string{}
	var changed, ruled, forced int
	for _, name := range names {
		c, b, a := slices.Contains(r.Packages, name), slices.Contains(byRules, name), slices.Contains(always, name)
		if c {
			changed++
		}
		if b {
			ruled++
		}
		if a {
			forced++
		}
		if c || b || a {
			selected = append(selected, name)
		}
	}
	return selected, fmt.Sprintf("scope changed: %d of %d targets (%d from changed packages, %d by rules, %d always)",
		len(selected), len(names), changed, ruled, forced), nil
}

// listed names the first few files and counts the rest.
func listed(files []string) string {
	var quoted []string
	for _, f := range files[:min(len(files), maxListed)] {
		quoted = append(quoted, fmt.Sprintf("%q", f))
	}
	s := strings.Join(quoted, ", ")
	if n := len(files) - maxListed; n > 0 {
		s += fmt.Sprintf(" and %d more", n)
	}
	return s
}

// basePackages lists the packages of a copy of the commit, and those of them
// that were targets of the check.
func basePackages(repo repository, commit string, patterns []string, stderr io.Writer) ([]scope.Package, []string, error) {
	temp, err := os.MkdirTemp("", "devflow-base-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(temp)
	root := filepath.Join(temp, "tree")
	if err := gitrepo.Export(repo.root, commit, root); err != nil {
		return nil, nil, err
	}
	dir, err := golang.ModuleDir(root, repo.check.Dir)
	if err != nil {
		return nil, nil, err
	}
	packages, err := packagesBelow(root, dir, repo.check.Args, patterns, stderr)
	if err != nil {
		return nil, nil, err
	}
	targets, err := golang.List(dir, repo.check.Args, repo.check.Packages, stderr)
	return packages, targets, err
}

// packagesBelow lists packages with their paths relative to root.
func packagesBelow(root, dir string, args, patterns []string, stderr io.Writer) ([]scope.Package, error) {
	listed, err := golang.Packages(dir, args, patterns, stderr)
	if err != nil {
		return nil, err
	}
	// go list and root may reach the same directory by different links.
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	var packages []scope.Package
	for _, p := range listed {
		full, err := filepath.EvalSymlinks(p.Dir)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, full)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		pkg := scope.Package{Name: p.ImportPath, Dir: filepath.ToSlash(rel)}
		for _, f := range p.Files() {
			// Generated cgo files are reported with absolute paths.
			if !filepath.IsAbs(f) {
				pkg.Files = append(pkg.Files, filepath.ToSlash(filepath.Join(rel, f)))
			}
		}
		if pkg.Linked, err = linked(root, pkg); err != nil {
			return nil, err
		}
		packages = append(packages, pkg)
	}
	return packages, nil
}
