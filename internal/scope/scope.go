// Package scope chooses the targets that changed files call for.
package scope

import (
	"path"
	"slices"
	"strings"

	"github.com/lablup/devflow/config"
)

// Change is one changed file, relative to the repository root.
type Change struct {
	Path    string
	Deleted bool
}

// Package is a package of one commit. Dir and Files are relative to the
// repository root, with slashes.
type Package struct {
	Name  string
	Dir   string
	Files []string
}

// Result is what the changed files call for.
type Result struct {
	// Packages are the head packages that changed files belong to, sorted.
	Packages []string
	// Patterns are the `go list` patterns of the matched rules, sorted.
	Patterns []string
	// All lists the files whose rule runs every target, Unmatched those that
	// belong to no package and match no rule. Either means every target.
	All, Unmatched []string
}

// Select assigns every change to its packages or else to a rule. base holds the
// packages before the change; it is only used for deleted files.
func Select(changes []Change, head, base []Package, rules []config.FileRule) Result {
	byDir := map[string][]string{}
	for _, p := range head {
		byDir[p.Dir] = append(byDir[p.Dir], p.Name)
	}
	headOwners, baseOwners := owners(head), owners(base)
	var r Result
	for _, c := range changes {
		dirs := headOwners(c.Path)
		if c.Deleted {
			// A directory that is no longer a package selects nothing: the
			// build covers its removal.
			dirs = append(dirs, baseOwners(c.Path)...)
		}
		if len(dirs) > 0 {
			for _, dir := range dirs {
				r.Packages = append(r.Packages, byDir[dir]...)
			}
			continue
		}
		i := slices.IndexFunc(rules, func(rule config.FileRule) bool {
			return slices.ContainsFunc(rule.Match, func(glob string) bool { return Match(glob, c.Path) })
		})
		switch {
		case i < 0:
			r.Unmatched = append(r.Unmatched, c.Path)
		case rules[i].All:
			r.All = append(r.All, c.Path)
		default:
			r.Patterns = append(r.Patterns, rules[i].Packages...)
		}
	}
	slices.Sort(r.Packages)
	r.Packages = slices.Compact(r.Packages)
	slices.Sort(r.Patterns)
	r.Patterns = slices.Compact(r.Patterns)
	return r
}

// owners returns a function giving the directories of the packages that a file
// belongs to: a .go file of the directory, a file that `go list` reports or a
// file below testdata.
func owners(packages []Package) func(file string) []string {
	dirs, files := map[string]bool{}, map[string][]string{}
	for _, p := range packages {
		dirs[p.Dir] = true
		for _, f := range p.Files {
			files[f] = append(files[f], p.Dir)
		}
	}
	return func(file string) []string {
		out := slices.Clone(files[file])
		if dir := path.Dir(file); dirs[dir] && strings.HasSuffix(file, ".go") {
			out = append(out, dir)
		}
		for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
			if parent := path.Dir(dir); path.Base(dir) == "testdata" && dirs[parent] {
				out = append(out, parent)
			}
		}
		return out
	}
}

// Match reports whether the file matches the glob. "**" stands for any number of
// directories, and at the end for everything below. Other elements are matched
// as by path.Match.
func Match(glob, file string) bool {
	return match(strings.Split(glob, "/"), strings.Split(file, "/"))
}

func match(glob, file []string) bool {
	if len(glob) == 0 {
		return len(file) == 0
	}
	if glob[0] == "**" {
		if len(glob) == 1 {
			return len(file) > 0
		}
		for i := range file {
			if match(glob[1:], file[i:]) {
				return true
			}
		}
		return false
	}
	if len(file) == 0 {
		return false
	}
	ok, err := path.Match(glob[0], file[0])
	return err == nil && ok && match(glob[1:], file[1:])
}
