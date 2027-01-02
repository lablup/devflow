package rules

import (
	"go/ast"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// sourceFiles returns the files of the package that are not generated, without the test files
// if skipTests is set.
func sourceFiles(pass *analysis.Pass, skipTests bool) []*ast.File {
	var out []*ast.File
	for _, file := range pass.Files {
		if ast.IsGenerated(file) || skipTests && isTestFile(pass, file) {
			continue
		}
		out = append(out, file)
	}
	return out
}

func isTestFile(pass *analysis.Pass, file *ast.File) bool {
	return strings.HasSuffix(pass.Fset.File(file.FileStart).Name(), "_test.go")
}

// packageDir returns the directory of the package relative to the module root. An external test
// package has the directory of the package it tests.
func packageDir(pass *analysis.Pass) string {
	path := pass.Pkg.Path()
	// A directory may end in "_test" too; the package name tells an external test package.
	if strings.HasSuffix(pass.Pkg.Name(), "_test") {
		path = strings.TrimSuffix(path, "_test")
	}
	dir, _ := moduleDir(pass, path)
	return dir
}

// moduleDir returns the slash-separated directory of an import path relative to the module root,
// "." for the root, and whether the path is in the module of the package. Without a module the
// directory is the import path.
func moduleDir(pass *analysis.Pass, path string) (string, bool) {
	if pass.Module == nil || pass.Module.Path == "" {
		return path, true
	}
	if path == pass.Module.Path {
		return ".", true
	}
	dir, ok := strings.CutPrefix(path, pass.Module.Path+"/")
	if !ok {
		return path, false
	}
	return dir, true
}

// matchDir reports whether a pattern names dir: the directory itself, or with "/..." at the end
// the directory and everything below it. "./..." is every directory.
func matchDir(patterns []string, dir string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		root, tree := strings.CutSuffix(pattern, "/...")
		return dir == root || tree && (root == "." || strings.HasPrefix(dir, root+"/"))
	})
}

// methodCall returns the selector x.M of a call x.M(...).
func methodCall(e ast.Expr) (*ast.SelectorExpr, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return nil, false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return sel, ok
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}
