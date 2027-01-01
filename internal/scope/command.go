package scope

import (
	"path"
	"slices"
	"strings"

	"github.com/lablup/devflow/config"
)

// CommandResult is what a command check runs on.
type CommandResult struct {
	// Files is the number of target files, deleted ones included.
	Files int
	// Args are the arguments of the command, relative to the directory of the
	// check, sorted.
	Args []string
	// Run is false if there is nothing to run the command for.
	Run bool
}

// SelectCommand chooses the arguments of a command check among paths. head and
// base are the regular files of the two commits; a path only in base was
// deleted. dir is the directory of the check. All paths are relative to the
// repository root.
func SelectCommand(check config.Check, dir string, paths, head, base []string) CommandResult {
	matches := func(globs []string, file string) bool {
		return slices.ContainsFunc(globs, func(glob string) bool { return Match(glob, file) })
	}
	target := func(file string) bool {
		return (dir == "." || strings.HasPrefix(file, dir+"/")) &&
			matches(check.Files, file) && !matches(check.Exclude, file)
	}
	inHead, inBase := set(head), set(base)
	var present, deleted []string
	for _, f := range paths {
		switch {
		case !target(f):
		case inHead[f]:
			present = append(present, f)
		case inBase[f]:
			deleted = append(deleted, f)
		}
	}
	r := CommandResult{Files: len(present) + len(deleted)}
	var selected []string
	switch check.Pass {
	case config.PassFiles:
		selected = present
	case config.PassPackages:
		// The directory of a deleted file counts while it has a target file.
		left := map[string]bool{}
		for _, f := range head {
			if target(f) {
				left[path.Dir(f)] = true
			}
		}
		for _, f := range slices.Concat(present, deleted) {
			if d := path.Dir(f); left[d] {
				selected = append(selected, d)
			}
		}
	}
	r.Args = []string{}
	for _, s := range selected {
		switch {
		case s == dir:
			s = "."
		case dir != ".":
			s = strings.TrimPrefix(s, dir+"/")
		}
		r.Args = append(r.Args, s)
	}
	slices.Sort(r.Args)
	r.Args = slices.Compact(r.Args)
	// "./" keeps a name that starts with "-" from being read as an option.
	for i, a := range r.Args {
		if a != "." {
			r.Args[i] = "./" + a
		}
	}
	r.Run = len(r.Args) > 0 || check.Pass == config.PassNone && r.Files > 0
	return r
}

func set(names []string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}
