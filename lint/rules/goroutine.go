package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// Goroutine reports a `go` statement and a call of a `Go` or `TryGo` method whose one argument
// is a function (sync.WaitGroup, errgroup.Group) in files other than test files. allow lists
// the directories that may start goroutines, relative to the module root, each with an optional
// "/..." at the end.
func Goroutine(allow []string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "goroutine",
		Doc:  "reports goroutine starts outside the allowed packages",
		Run: func(pass *analysis.Pass) (any, error) {
			if matchDir(allow, packageDir(pass)) {
				return nil, nil
			}
			for _, file := range sourceFiles(pass, true) {
				ast.Inspect(file, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.GoStmt:
						pass.Reportf(n.Pos(), "go statement: start goroutines in a package that goroutine.allow lists and call it from here")
					case *ast.CallExpr:
						if sel, ok := methodCall(n); ok && (sel.Sel.Name == "Go" || sel.Sel.Name == "TryGo") && len(n.Args) == 1 && isFunc(pass, n.Args[0]) {
							pass.Reportf(n.Pos(), "%s call starts a goroutine: start goroutines in a package that goroutine.allow lists and call it from here", sel.Sel.Name)
						}
					}
					return true
				})
			}
			return nil, nil
		},
	}
}

// isFunc reports whether e has a function type.
func isFunc(pass *analysis.Pass, e ast.Expr) bool {
	t := pass.TypesInfo.TypeOf(e)
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Signature)
	return ok
}
