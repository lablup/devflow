package layers

import (
	"fmt"
	"go/ast"
	"path/filepath"
)

// Misplaced returns the text about a package that is not in exactly one box. dir is relative to
// the module root, and boxes are what Of returns for it.
func (m *Map) Misplaced(dir string, boxes []string) string {
	return fmt.Sprintf("package %s is in %d boxes %v of the layer files in %s, want 1: list it in the packages of one box",
		dir, len(boxes), boxes, m.Dir)
}

// Refusal returns the text about an import that Import refuses, and false for any other import.
// from and to are directories relative to the module root; test says that the importing file is
// a test file.
func (m *Map) Refusal(from, to string, test bool) (string, bool) {
	own, under := m.Rel(from)
	target, targetUnder := m.Rel(to)
	if !under || !targetUnder || m.Import(own, target, test) != Refused {
		return "", false
	}
	// Both ends of a refused import are in one box.
	box, _ := m.Box(m.Of(own)[0])
	other := m.Of(target)[0]
	where := ""
	if test {
		where = " in test files"
	}
	if other == box.ID {
		where += ", and its packages do not import each other"
	}
	return fmt.Sprintf("%s (box %s) imports %s (box %s): box %s may import %v%s (%s)",
		from, box.ID, to, other, box.ID, m.Imports(box, test), where, box.File), true
}

// DocumentOnly reports whether the file only documents its package: a doc.go without a
// declaration or an import. The root package needs no box if it has only such files. file has
// to be parsed as a whole.
func DocumentOnly(filename string, file *ast.File) bool {
	return filepath.Base(filename) == "doc.go" && len(file.Decls) == 0
}
