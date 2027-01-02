package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// ConcreteTypeSettings are the settings of ConcreteType. The directories are relative to the
// module root, each with an optional "/..." at the end.
type ConcreteTypeSettings struct {
	// Types are the packages that define implementation types.
	Types []string `json:"types"`
	// Assembly are the packages that put the implementations together. They are not checked.
	Assembly []string `json:"assembly"`
	// Remaining lists the violations that are not fixed yet.
	Remaining []Remaining `json:"remaining"`
}

// Remaining is the violations left in one package.
type Remaining struct {
	// Package is the directory of the package, without "/...".
	Package string `json:"package"`
	// Uses are "<declaration>: <directory>.<type>", as the analyzer prints them.
	Uses []string `json:"uses"`
}

// ConcreteType reports struct fields, parameters and results that use an implementation type of
// another package: a struct with an exported method, defined in a package of settings.Types. It
// also reports the entries of settings.Remaining that no longer match a use. Test files and
// generated files are not checked.
func ConcreteType(settings ConcreteTypeSettings) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "concretetype",
		Doc:  "reports implementation types of other packages in fields, parameters and results",
		Run: func(pass *analysis.Pass) (any, error) {
			files := sourceFiles(pass, true)
			if len(settings.Types) == 0 || len(files) == 0 {
				return nil, nil
			}
			dir := packageDir(pass)
			c := &concreteType{pass: pass, types: settings.Types, seen: map[*ast.Ident]bool{}, found: map[string]bool{}}
			for _, r := range settings.Remaining {
				if r.Package == dir {
					c.remaining = append(c.remaining, r.Uses...)
				}
			}
			if !matchDir(settings.Assembly, dir) {
				for _, file := range files {
					c.file(file)
				}
			}
			// The uses of a file that build constraints leave out are not seen.
			if !ignoresProductFiles(pass) {
				c.reportGone(dir, files[0].Package)
			}
			return nil, nil
		},
	}
}

type concreteType struct {
	pass  *analysis.Pass
	types []string
	// remaining are the listed uses of the package.
	remaining []string
	// seen holds the checked identifiers: nested struct and function types are walked again.
	seen map[*ast.Ident]bool
	// found holds the uses of the package.
	found map[string]bool
}

// reportGone reports the listed uses that were not found, all at once: golangci-lint keeps one
// report per line by default.
func (c *concreteType) reportGone(dir string, pos token.Pos) {
	var lines strings.Builder
	for _, use := range c.remaining {
		if !c.found[use] {
			fmt.Fprintf(&lines, "\n- %q", use)
		}
	}
	if lines.Len() > 0 {
		c.pass.Reportf(pos, "remaining of package %s lists uses that are no longer violations: delete these lines%s", dir, lines.String())
	}
}

// ignoresProductFiles reports whether build constraints leave a Go file that is not a test out
// of the package.
func ignoresProductFiles(pass *analysis.Pass) bool {
	return slices.ContainsFunc(pass.IgnoredFiles, func(name string) bool {
		return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
	})
}

// file checks every top level declaration of file under its name.
func (c *concreteType) file(file *ast.File) {
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			name := decl.Name.Name
			if decl.Recv != nil && len(decl.Recv.List) > 0 {
				name = receiverName(decl.Recv.List[0].Type) + "." + name
			}
			c.declaration(name, decl)
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					c.declaration(spec.Name.Name, spec)
				case *ast.ValueSpec:
					c.declaration(spec.Names[0].Name, spec)
				}
			}
		}
	}
}

// declaration checks the struct and function types in node. The receiver of a method is not
// part of its function type.
func (c *concreteType) declaration(name string, node ast.Node) {
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.StructType:
			c.fields(name, n.Fields)
		case *ast.FuncType:
			c.fields(name, n.Params)
			c.fields(name, n.Results)
		}
		return true
	})
}

// fields checks the names of types in the type expressions of list.
func (c *concreteType) fields(declaration string, list *ast.FieldList) {
	if list == nil {
		return
	}
	for _, field := range list.List {
		ast.Inspect(field.Type, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && !c.seen[id] {
				c.seen[id] = true
				c.ident(declaration, id)
			}
			return true
		})
	}
}

// ident reports id if it names an implementation type of another package.
func (c *concreteType) ident(declaration string, id *ast.Ident) {
	obj, ok := c.pass.TypesInfo.Uses[id].(*types.TypeName)
	if !ok {
		return
	}
	named, ok := types.Unalias(obj.Type()).(*types.Named)
	if !ok {
		return
	}
	named = named.Origin()
	pkg := named.Obj().Pkg()
	if pkg == nil || pkg == c.pass.Pkg {
		return
	}
	dir, inModule := moduleDir(c.pass, pkg.Path())
	if !inModule || !matchDir(c.types, dir) || !implementation(named) {
		return
	}
	use := declaration + ": " + dir + "." + named.Obj().Name()
	c.found[use] = true
	if !slices.Contains(c.remaining, use) {
		c.pass.Reportf(id.Pos(), "%q uses a concrete type of another package: define in this package an interface with only the methods it uses, and use that", use)
	}
}

// implementation reports whether named is a struct with an exported method, including the
// methods with a pointer receiver and those of embedded fields.
func implementation(named *types.Named) bool {
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return false
	}
	for method := range types.NewMethodSet(types.NewPointer(named)).Methods() {
		if method.Obj().Exported() {
			return true
		}
	}
	return false
}

// receiverName returns T of a receiver type T, *T, T[P] or *T[P, Q].
func receiverName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return receiverName(e.X)
	case *ast.ParenExpr:
		return receiverName(e.X)
	case *ast.IndexExpr:
		return receiverName(e.X)
	case *ast.IndexListExpr:
		return receiverName(e.X)
	}
	return ""
}
