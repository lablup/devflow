package scope

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var testFile = regexp.MustCompile(`\.(test|spec)\.[^.]+$`)

// ChangedTests returns the test files among the changes that are in the package
// itself: sources named *.test.* or *.spec.* that are not deleted or links.
func ChangedTests(changes []Change, pkg NodePackage) []string {
	var files []string
	for _, c := range changes {
		if !c.Deleted && testFile.MatchString(path.Base(c.Path)) && IsSource(c.Path) && pkg.holds(c.Path) && !pkg.Link(c.Path) {
			files = append(files, c.Path)
		}
	}
	return files
}

// NameMatches returns the other files of dir that the name filter of Vitest
// matches for one of the files: it takes every path that contains the filter,
// ignoring case. A path that one of the files ends with is left out: as a
// pattern it would exclude that file if Vitest runs in a directory below dir.
// files and tracked are relative to the repository root, the
// result to dir.
func NameMatches(dir string, files, tracked []string) []string {
	within := func(file string) (string, bool) {
		if dir == "." {
			return file, true
		}
		return strings.CutPrefix(file, dir+"/")
	}
	var others []string
	for _, t := range tracked {
		rel, ok := within(t)
		if !ok || slices.Contains(files, t) {
			continue
		}
		if slices.ContainsFunc(files, func(f string) bool { return strings.HasSuffix(f, "/"+rel) }) {
			continue
		}
		if slices.ContainsFunc(files, func(f string) bool {
			name, ok := within(f)
			return ok && strings.Contains(strings.ToLower(rel), strings.ToLower(name))
		}) {
			others = append(others, rel)
		}
	}
	return others
}
