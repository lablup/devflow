package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

const anyAdvice = "declare a concrete type or a type parameter, or move the code to a package that anyuse.allow lists"

// AnyUse reports `any` and `interface{}` (an interface with no method and no type set) in files
// other than test files. A generic constraint (`[T any]`) and a method `Scan(any) error` are
// allowed, and a name `any` that the code declares is not the type. check lists the checked
// directories, every package if empty; allow lists the packages that may use `any`. Both are
// relative to the module root, each with an optional "/..." at the end.
func AnyUse(check, allow []string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "anyuse",
		Doc:  "reports any and interface{} outside generic constraints and the allowed packages",
		Run: func(pass *analysis.Pass) (any, error) {
			dir := packageDir(pass)
			if len(check) > 0 && !matchDir(check, dir) || matchDir(allow, dir) {
				return nil, nil
			}
			for _, file := range sourceFiles(pass, true) {
				reportAny(pass, file)
			}
			return nil, nil
		},
	}
}

func reportAny(pass *analysis.Pass, file *ast.File) {
	allowed := map[ast.Node]bool{}
	allowTypes := func(fields *ast.FieldList) {
		if fields == nil {
			return
		}
		for _, f := range fields.List {
			allowed[f.Type] = true
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			allowTypes(n.Type.TypeParams)
			if isScanner(n) {
				allowTypes(n.Type.Params)
			}
		case *ast.TypeSpec:
			allowTypes(n.TypeParams)
		}
		return true
	})
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if n.Name == "any" && !allowed[n] && pass.TypesInfo.Uses[n] == types.Universe.Lookup("any") {
				pass.Reportf(n.Pos(), "any: %s", anyAdvice)
			}
		case *ast.InterfaceType:
			if len(n.Methods.List) == 0 && !allowed[n] {
				pass.Reportf(n.Pos(), "interface{}: %s", anyAdvice)
			}
		}
		return true
	})
}

// isScanner reports a method `Scan(src any) error`, the method of sql.Scanner.
func isScanner(fn *ast.FuncDecl) bool {
	t := fn.Type
	if fn.Recv == nil || fn.Name.Name != "Scan" || t.Params == nil || len(t.Params.List) != 1 || len(t.Params.List[0].Names) > 1 {
		return false
	}
	_, variadic := t.Params.List[0].Type.(*ast.Ellipsis)
	return !variadic && t.Results != nil && len(t.Results.List) == 1 && isIdent(t.Results.List[0].Type, "error")
}
