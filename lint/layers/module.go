package layers

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

// Problem is one finding of CheckModule.
type Problem struct {
	// File is a Go file or a layer file, relative to the module root.
	File    string
	Line    int
	Message string
}

// String returns "file:line: message".
func (p Problem) String() string {
	return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Message)
}

// CheckModule checks every package under the root of the configuration against the layer files
// and returns the problems, by file and line:
//
//   - an import that Import refuses, in any file, generated ones too
//   - a package in no box or in two
//   - a box without a package, and a planned box with one
//   - a violation whose import is gone or allowed
//
// It reads the imports of the Go files itself, so build constraints leave no file out. config is
// relative to moduleRoot. The error is about a file that cannot be read.
func CheckModule(moduleRoot, config string) ([]Problem, error) {
	m, err := Load(moduleRoot, config)
	if err != nil {
		return nil, err
	}
	mod, err := readGoMod(moduleRoot)
	if err != nil {
		return nil, err
	}
	packages, err := readPackages(moduleRoot, m.Config.Root, mod.Ignore)
	if err != nil {
		return nil, err
	}
	c := check{m: m, module: mod.Module.Mod.Path, boxes: map[string][]string{}, imports: map[[2]string]Verdict{}}
	for _, p := range packages {
		c.add(p)
	}
	c.checkBoxes()
	c.checkViolations()
	slices.SortFunc(c.problems, func(a, b Problem) int {
		return cmp.Or(strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), strings.Compare(a.Message, b.Message))
	})
	return c.problems, nil
}

// readGoMod reads go.mod as the go command reads that of the main module.
func readGoMod(moduleRoot string) (*modfile.File, error) {
	raw, err := os.ReadFile(filepath.Join(moduleRoot, "go.mod"))
	if err != nil {
		return nil, err
	}
	mod, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return nil, err
	}
	if mod.Module == nil || mod.Module.Mod.Path == "" {
		return nil, errors.New("go.mod: no module path")
	}
	return mod, nil
}

// ignoredByGoMod reports whether an ignore directive names dir, a directory relative to the
// module root, or a directory above it. A path that begins with "./" is relative to the module
// root; any other one matches at any depth. Only whole elements match.
func ignoredByGoMod(ignore []*modfile.Ignore, dir string) bool {
	dir = "/" + dir + "/"
	return slices.ContainsFunc(ignore, func(i *modfile.Ignore) bool {
		p, fromRoot := strings.CutPrefix(i.Path, "./")
		p = "/" + strings.Trim(p, "/") + "/"
		if fromRoot {
			return strings.HasPrefix(dir, p)
		}
		return strings.Contains(dir, p)
	})
}

// goFile is a Go file of a package.
type goFile struct {
	path string // relative to the module root
	fset *token.FileSet
	ast  *ast.File
}

// line returns the line in the file itself, whatever its //line directives say.
func (f goFile) line(pos token.Pos) int {
	return f.fset.PositionFor(pos, false).Line
}

// pack is the files of one directory, by name. An external test package is part of it.
type pack struct {
	dir   string // relative to the module root
	files []goFile
}

// readPackages reads the packages at and below root, as the pattern "./..." of the go command
// names them: without testdata, vendor, names that begin with "." or "_", the directories that
// go.mod ignores and other modules. Symbolic links on the way to root are followed, those below
// it are not.
func readPackages(moduleRoot, root string, ignore []*modfile.Ignore) ([]pack, error) {
	var out []pack
	// WalkDir does not follow a link that it starts at.
	start, err := filepath.EvalSymlinks(filepath.Join(moduleRoot, filepath.FromSlash(root)))
	if err != nil {
		return nil, err
	}
	err = filepath.WalkDir(start, func(name string, e fs.DirEntry, err error) error {
		if err != nil || !e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(start, name)
		if err != nil {
			return err
		}
		p := pack{dir: path.Join(root, filepath.ToSlash(rel))}
		// The go command never ignores the module root.
		if p.dir != "." && ignoredByGoMod(ignore, p.dir) {
			return filepath.SkipDir
		}
		if name != start {
			if base := e.Name(); base == "testdata" || base == "vendor" || ignored(base) {
				return filepath.SkipDir
			}
			switch _, err := os.Stat(filepath.Join(name, "go.mod")); {
			case err == nil:
				return filepath.SkipDir
			case !errors.Is(err, fs.ErrNotExist):
				return err
			}
		}
		// The root package is read whole for DocumentOnly.
		mode := parser.ParseComments | parser.SkipObjectResolution
		if p.dir != root {
			mode |= parser.ImportsOnly
		}
		entries, err := os.ReadDir(name)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".go" || ignored(entry.Name()) {
				continue
			}
			f := goFile{path: path.Join(p.dir, entry.Name()), fset: token.NewFileSet()}
			src, err := os.ReadFile(filepath.Join(name, entry.Name()))
			if err != nil {
				return err
			}
			if f.ast, err = parser.ParseFile(f.fset, f.path, src, mode); err != nil {
				return err
			}
			if !neverBuilt(f.ast) {
				p.files = append(p.files, f)
			}
		}
		if len(p.files) > 0 {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

// ignored reports whether the go command ignores the name.
func ignored(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// neverBuilt reports whether the build constraint of the file is the tag "ignore" alone, as of
// a program that generates code. A //go:build line overrides +build lines.
func neverBuilt(file *ast.File) bool {
	var goBuild, plusBuild []string
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		for _, c := range group.List {
			switch {
			case constraint.IsGoBuild(c.Text):
				goBuild = append(goBuild, c.Text)
			case constraint.IsPlusBuild(c.Text):
				plusBuild = append(plusBuild, c.Text)
			}
		}
	}
	lines := goBuild
	if len(lines) == 0 {
		lines = plusBuild
	}
	if len(lines) != 1 {
		return false
	}
	expr, err := constraint.Parse(lines[0])
	if err != nil {
		return false
	}
	tag, ok := expr.(*constraint.TagExpr)
	return ok && tag.Tag == "ignore"
}

// check collects the problems of a module.
type check struct {
	m      *Map
	module string
	// boxes are the packages of each box, by id.
	boxes map[string][]string
	// imports are the judgements of the imports under the root, by the two package paths. An
	// import that any file gets Listed for stays Listed.
	imports  map[[2]string]Verdict
	problems []Problem
}

func (c *check) report(file string, line int, format string, args ...any) {
	c.problems = append(c.problems, Problem{File: file, Line: line, Message: fmt.Sprintf(format, args...)})
}

// add checks the box of a package and the imports of its files.
func (c *check) add(p pack) {
	own, under := c.m.Rel(p.dir)
	if !under {
		return
	}
	boxes := c.m.Of(own)
	for _, id := range boxes {
		c.boxes[id] = append(c.boxes[id], own)
	}
	if len(boxes) != 1 && (len(boxes) > 0 || own != "." || !documentPackage(p)) {
		first := p.files[0]
		c.report(first.path, first.line(first.ast.Name.Pos()), "%s", c.m.Misplaced(p.dir, boxes))
	}
	for _, f := range p.files {
		test := strings.HasSuffix(f.path, "_test.go")
		for _, spec := range f.ast.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			dir, inModule := c.dirOf(imported)
			if !inModule {
				continue
			}
			target, under := c.m.Rel(dir)
			if !under {
				continue
			}
			key := [2]string{own, target}
			verdict := c.m.Import(own, target, test)
			if old, seen := c.imports[key]; !seen || old != Listed {
				c.imports[key] = verdict
			}
			if message, refused := c.m.Refusal(p.dir, dir, test); refused {
				c.report(f.path, f.line(spec.Pos()), "%s", message)
			}
		}
	}
}

// documentPackage is DocumentOnly for the files that the analyzer looks at: those that are not
// generated, and every file of a package that has only generated ones.
func documentPackage(p pack) bool {
	files := slices.DeleteFunc(slices.Clone(p.files), func(f goFile) bool { return ast.IsGenerated(f.ast) })
	if len(files) == 0 {
		files = p.files
	}
	return !slices.ContainsFunc(files, func(f goFile) bool { return !DocumentOnly(f.path, f.ast) })
}

// dirOf returns the directory of an import path of the module, relative to the module root.
func (c *check) dirOf(imported string) (string, bool) {
	if imported == c.module {
		return ".", true
	}
	return strings.CutPrefix(imported, c.module+"/")
}

func (c *check) checkBoxes() {
	for _, b := range c.m.Boxes {
		switch packages := c.boxes[b.ID]; {
		case b.State == Planned && len(packages) > 0:
			c.report(b.File, b.Line, "box %s is planned and has the packages %v: remove its state", b.ID, packages)
		case b.State != Planned && len(packages) == 0:
			c.report(b.File, b.Line, "box %s has no package: remove it, or mark it %s", b.ID, Planned)
		}
	}
}

// checkViolations reports the entries that are not needed any more. An import of a package that
// is not in one box is not judged, so its entry stays.
func (c *check) checkViolations() {
	for _, f := range c.m.Files {
		for _, v := range f.Violations {
			verdict, imported := c.imports[[2]string{v.From, v.To}]
			switch {
			case !imported:
				c.report(f.Path, v.Line, "violation %q to %q is gone, no file imports it: remove the entry", v.From, v.To)
			case verdict == Allowed && len(c.m.Of(v.From)) == 1 && len(c.m.Of(v.To)) == 1:
				c.report(f.Path, v.Line, "violation %q to %q is allowed now: remove the entry", v.From, v.To)
			}
		}
	}
}
