package rules

import (
	"go/ast"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// PackageVar reports every package variable except an `Err` variable made with errors.New or
// fmt.Errorf and a `//go:embed` variable in an embed directory. embed lists directories
// relative to the module root, each with an optional "/..." at the end.
func PackageVar(embed []string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "packagevar",
		Doc:  "reports package variables",
		Run: func(pass *analysis.Pass) (any, error) {
			embedAllowed := matchDir(embed, packageDir(pass))
			for _, file := range sourceFiles(pass, false) {
				for _, decl := range file.Decls {
					gen, ok := decl.(*ast.GenDecl)
					if !ok || gen.Tok != token.VAR {
						continue
					}
					for _, spec := range gen.Specs {
						vs := spec.(*ast.ValueSpec)
						embedded := hasEmbed(gen.Doc) || hasEmbed(vs.Doc)
						switch {
						case isErrSentinel(vs) || embedded && embedAllowed:
						case embedded:
							pass.Reportf(vs.Pos(), "package variable %s: move the embedded files to a package that packagevar.embed lists", names(vs))
						default:
							pass.Reportf(vs.Pos(), "package variable %s: use a const, or pass the value as an argument or field", names(vs))
						}
					}
				}
			}
			return nil, nil
		},
	}
}

func names(vs *ast.ValueSpec) string {
	parts := make([]string, len(vs.Names))
	for i, n := range vs.Names {
		parts[i] = n.Name
	}
	return strings.Join(parts, ", ")
}

func isErrSentinel(vs *ast.ValueSpec) bool {
	if len(vs.Values) != len(vs.Names) {
		return false
	}
	for i, n := range vs.Names {
		if !strings.HasPrefix(n.Name, "Err") || !isErrorConstructor(vs.Values[i]) {
			return false
		}
	}
	return true
}

// isErrorConstructor reports a call written errors.New(...) or fmt.Errorf(...).
func isErrorConstructor(e ast.Expr) bool {
	sel, ok := methodCall(e)
	return ok && (isIdent(sel.X, "errors") && sel.Sel.Name == "New" || isIdent(sel.X, "fmt") && sel.Sel.Name == "Errorf")
}

func hasEmbed(group *ast.CommentGroup) bool {
	if group == nil {
		return false
	}
	for _, c := range group.List {
		if strings.HasPrefix(c.Text, "//go:embed ") || strings.HasPrefix(c.Text, "//go:embed\t") {
			return true
		}
	}
	return false
}
