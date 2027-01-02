package rules

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// SiblingImportSettings are the settings of SiblingImport.
type SiblingImportSettings struct {
	// Groups are the directories whose subdirectories are one feature each.
	Groups []SiblingGroup `json:"groups"`
	// TestSuffixes name the test-support packages: a package below a feature directory whose
	// name is the feature name followed by one of the suffixes.
	TestSuffixes []string `json:"test_suffixes"`
}

// SiblingGroup is one directory of features.
type SiblingGroup struct {
	// Dir is the directory relative to the module root, without "/...".
	Dir string `json:"dir"`
	// Shared are the names of the subdirectories every feature may import.
	Shared []string `json:"shared"`
}

// SiblingImport reports an import of a package of another feature of the same group. The
// packages of the shared directories are not checked and may be imported by every package. A
// test file or a test-support package may import the test-support packages of other features.
// Of nested groups the innermost one applies. Generated files are not checked.
func SiblingImport(settings SiblingImportSettings) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "siblingimport",
		Doc:  "reports an import of a package of another feature of the same group",
		Run: func(pass *analysis.Pass) (any, error) {
			own, ok := settings.locate(packageDir(pass))
			if !ok {
				return nil, nil
			}
			ownSupport := settings.testSupport(packageDir(pass))
			for _, file := range sourceFiles(pass, false) {
				mayImportSupport := ownSupport || isTestFile(pass, file)
				for _, spec := range file.Imports {
					imported, err := strconv.Unquote(spec.Path.Value)
					if err != nil {
						continue
					}
					dir, inModule := moduleDir(pass, imported)
					if !inModule {
						continue
					}
					other, ok := settings.locate(dir)
					// The package of the group directory belongs to no feature.
					if !ok || other.group != own.group || other.name == "" || other.name == own.name {
						continue
					}
					if settings.testSupport(dir) {
						if !mayImportSupport {
							pass.Reportf(spec.Pos(), "import of %s, a test-support package of the feature %q: import it only from test files and test-support packages", imported, other.name)
						}
						continue
					}
					pass.Reportf(spec.Pos(), "import of %s of the feature %q: move what both use to a shared directory of the group, or connect the two in a package outside the group", imported, other.name)
				}
			}
			return nil, nil
		},
	}
}

// feature is the place of a package in a group. The name is empty for the package of the group
// directory itself.
type feature struct{ group, name string }

// locate returns the feature of a directory, or false if it is in no group or in a shared
// directory of its group.
func (s SiblingImportSettings) locate(dir string) (feature, bool) {
	var group SiblingGroup
	depth := -1
	for _, g := range s.Groups {
		// "." holds every other group.
		d := len(g.Dir)
		if g.Dir == "." {
			d = 0
		}
		if d > depth && matchDir([]string{g.Dir + "/..."}, dir) {
			group, depth = g, d
		}
	}
	if depth < 0 {
		return feature{}, false
	}
	if dir == group.Dir {
		return feature{group: group.Dir}, true
	}
	name, _, _ := strings.Cut(strings.TrimPrefix(dir, group.Dir+"/"), "/")
	return feature{group.Dir, name}, !slices.Contains(group.Shared, name)
}

// testSupport reports whether dir is a test-support package below a feature directory.
func (s SiblingImportSettings) testSupport(dir string) bool {
	f, ok := s.locate(dir)
	if !ok || f.name == "" || dir == path.Join(f.group, f.name) {
		return false
	}
	return slices.ContainsFunc(s.TestSuffixes, func(suffix string) bool { return path.Base(dir) == f.name+suffix })
}
