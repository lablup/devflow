package golang

import (
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// testPrefixes start the names of the functions that `go test -run` runs.
var testPrefixes = []string{"Test", "Fuzz", "Example"}

// IsTestName reports whether name is that of a function that `go test -run` can
// run.
func IsTestName(name string) bool {
	return token.IsIdentifier(name) && slices.ContainsFunc(testPrefixes, func(p string) bool { return hasTestPrefix(name, p) })
}

// hasTestPrefix reports whether name starts with the prefix the way `go test`
// wants it: "Testable" is not a test.
func hasTestPrefix(name, prefix string) bool {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !unicode.IsLower(r)
}

// TestFuncs parses a test file and returns its package name and the source of
// each of its functions that `go test -run` runs: tests, fuzz tests and
// examples with expected output. TestMain is not one.
func TestFuncs(name string, src []byte) (pkg string, funcs map[string]string, err error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return "", nil, err
	}
	// Only an example with expected output runs.
	examples := map[string]bool{}
	for _, e := range doc.Examples(file) {
		if e.Output != "" || e.EmptyOutput {
			examples["Example"+e.Name] = true
		}
	}
	funcs = map[string]string{}
	for _, d := range file.Decls {
		f, ok := d.(*ast.FuncDecl)
		if !ok || f.Recv != nil {
			continue
		}
		n := f.Name.Name
		runs := hasTestPrefix(n, "Example") && examples[n] ||
			hasTestPrefix(n, "Test") && takes(f, "T") ||
			hasTestPrefix(n, "Fuzz") && takes(f, "F")
		if runs {
			funcs[n] = string(src[fset.Position(f.Pos()).Offset:fset.Position(f.End()).Offset])
		}
	}
	return file.Name.Name, funcs, nil
}

// takes reports whether the only parameter of f is a pointer to a type of this
// name, of any import of testing.
func takes(f *ast.FuncDecl, name string) bool {
	params := f.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 || f.Type.Results != nil {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	switch t := star.X.(type) {
	case *ast.SelectorExpr:
		return t.Sel.Name == name
	case *ast.Ident:
		return t.Name == name
	}
	return false
}
