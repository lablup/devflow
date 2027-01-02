package rules

import (
	"fmt"
	"go/ast"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/lablup/devflow/lint/layers"
)

// LayerImport checks the packages under the root of the configuration against the boxes of its
// layer files: each package is in exactly one box, and an import of the module under the root is
// one that layers.Map.Import does not refuse. config is the configuration file, relative to the
// module root; nothing is reported if it is empty. Generated files are not checked.
func LayerImport(config string) *analysis.Analyzer {
	// The data is read once a module; its place is known only from the files of a package.
	var mu sync.Mutex
	loaded := map[string]func() (*layers.Map, error){}
	load := func(root string) (*layers.Map, error) {
		mu.Lock()
		defer mu.Unlock()
		if loaded[root] == nil {
			loaded[root] = sync.OnceValues(func() (*layers.Map, error) { return layers.Load(root, config) })
		}
		return loaded[root]()
	}
	return &analysis.Analyzer{
		Name: "layerimport",
		Doc:  "reports an import that the layer files refuse and a package in no box or in two",
		Run: func(pass *analysis.Pass) (any, error) {
			if config == "" {
				return nil, nil
			}
			files := sourceFiles(pass, false)
			if len(files) == 0 {
				return nil, nil
			}
			root, err := layers.ModuleRoot(filepath.Dir(pass.Fset.Position(files[0].Package).Filename))
			if err != nil {
				return nil, err
			}
			m, err := load(root)
			if err != nil {
				return nil, fmt.Errorf("layerimport: %w", err)
			}
			checkLayers(pass, m, files)
			return nil, nil
		},
	}
}

func checkLayers(pass *analysis.Pass, m *layers.Map, files []*ast.File) {
	dir := packageDir(pass)
	own, under := m.Rel(dir)
	if !under {
		return
	}
	boxes := m.Of(own)
	if len(boxes) != 1 {
		if len(boxes) == 0 && own == "." && documentOnly(pass, files) {
			return
		}
		pass.Reportf(files[0].Name.Pos(), "%s", m.Misplaced(dir, boxes))
		return
	}
	for _, file := range files {
		test := isTestFile(pass, file)
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			targetDir, inModule := moduleDir(pass, imported)
			if !inModule {
				continue
			}
			if message, refused := m.Refusal(dir, targetDir, test); refused {
				pass.Reportf(spec.Pos(), "%s", message)
			}
		}
	}
}

// documentOnly reports whether the package only documents itself.
func documentOnly(pass *analysis.Pass, files []*ast.File) bool {
	return !slices.ContainsFunc(files, func(file *ast.File) bool {
		return !layers.DocumentOnly(pass.Fset.File(file.FileStart).Name(), file)
	})
}
