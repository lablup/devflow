package scope

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/lablup/devflow/config"
)

// NodePackage is what is known of the package of a node check. The paths are
// relative to the repository root, with slashes.
type NodePackage struct {
	Dir string
	// Nested reports whether a directory has a package of its own.
	Nested func(dir string) bool
	// Loaded are files that Vitest loads outside the import graph of the tests.
	Loaded map[string]bool
	// Link reports whether the file is a symbolic link.
	Link func(file string) bool
}

// NodeResult is what the changed files call for.
type NodeResult struct {
	// All lists the files for which every test runs.
	All []string
	// Related are the changed sources whose tests run, if All is empty.
	Related []string
}

// everyTest matches the names of files that may change any test.
var everyTest = regexp.MustCompile(`^(` +
	`pnpm-lock\.yaml|package-lock\.json|npm-shrinkwrap\.json|yarn\.lock|bun\.lockb?|` +
	`package\.json|pnpm-workspace\.yaml|` +
	`tsconfig.*\.json|` +
	`(vite|vitest)(\.[\w-]+)*\.(config|workspace|projects)(\.[\w-]+)*\.([cm]?[jt]s|json)|` +
	// Configurations that tools find by name.
	`.+\.config\.[cm]?[jt]s|\..*` +
	`)$`)

// mocked reports whether the file is below a __mocks__ directory. Vitest uses
// such a file in place of a module without an import that names it.
func mocked(file string) bool {
	return slices.Contains(strings.Split(path.Dir(file), "/"), "__mocks__")
}

// IsSource reports whether the file is JavaScript or TypeScript.
func IsSource(file string) bool {
	return slices.Contains([]string{".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".mts", ".cts"}, path.Ext(file))
}

// SelectNode decides which Vitest tests the changes call for.
func SelectNode(changes []Change, pkg NodePackage, rules []config.FileRule) NodeResult {
	var r NodeResult
	for _, c := range changes {
		if everyTest.MatchString(path.Base(c.Path)) || mocked(c.Path) {
			r.All = append(r.All, c.Path)
			continue
		}
		if i := rule(rules, c.Path); i >= 0 {
			if rules[i].All {
				r.All = append(r.All, c.Path)
			}
			continue
		}
		// Vitest follows the imports of the tests within one package only.
		if !IsSource(c.Path) || c.Deleted || pkg.Loaded[c.Path] || pkg.Link(c.Path) || !pkg.holds(c.Path) {
			r.All = append(r.All, c.Path)
			continue
		}
		r.Related = append(r.Related, c.Path)
	}
	return r
}

// holds reports whether the file is in the package itself: below its directory
// and in no nested package.
func (p NodePackage) holds(file string) bool {
	if p.Dir != "." && !strings.HasPrefix(file, p.Dir+"/") {
		return false
	}
	for dir := path.Dir(file); dir != "." && dir != p.Dir; dir = path.Dir(dir) {
		if p.Nested(dir) {
			return false
		}
	}
	return true
}
