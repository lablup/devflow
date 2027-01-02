package rules

import (
	"slices"
	"strconv"

	"golang.org/x/tools/go/analysis"
)

// BlankImport rejects `import _ "pkg"` in every file, a main package and a test file included,
// unless allow lists the import path exactly.
func BlankImport(allow []string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "blankimport",
		Doc:  "reports a blank import",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, file := range sourceFiles(pass, false) {
				for _, spec := range file.Imports {
					if spec.Name == nil || spec.Name.Name != "_" {
						continue
					}
					if path, err := strconv.Unquote(spec.Path.Value); err == nil && slices.Contains(allow, path) {
						continue
					}
					pass.Reportf(spec.Pos(), "blank import %s: import it by name and call it, or add the path to blankimport.allow", spec.Path.Value)
				}
			}
			return nil, nil
		},
	}
}
