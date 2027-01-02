// Package layers reads the layer files of a module: boxes of packages and the imports between
// them. The analyzer `layerimport` judges every import with it, and other checks of a repository
// may use the same data and judgement.
//
// The configuration file names the layers and the directory of the layer files. Package paths in
// the layer files are relative to Config.Root, with `/` as the separator; "." is the root itself.
package layers

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The states of a box. A box of code that exists and stays has none.
const (
	Planned    = "planned"
	Deprecated = "deprecated"
)

// The values of Config.TestFiles.
const (
	Checked   = "checked"
	Unchecked = "unchecked"
)

// Every in Box.Imports or Box.TestImports stands for every other box.
const Every = "*"

// Config is the configuration file.
type Config struct {
	// Root is the checked directory, relative to the module root. Default ".".
	Root string `yaml:"root"`
	// Dir is the directory of the layer files, relative to the directory of the configuration
	// file. Default: that directory.
	Dir string `yaml:"dir"`
	// Layers are the names of the layers from the top one to the bottom one.
	Layers []string `yaml:"layers"`
	// Servers are the names of the servers. Empty: server names are not checked.
	Servers []string `yaml:"servers"`
	// TestLayer is the layer of the helpers of tests. Its boxes come before every other box,
	// have no import limit and may be imported by every test file.
	TestLayer string `yaml:"test_layer"`
	// TestFiles is Checked (default) or Unchecked: the imports of test files are not judged.
	TestFiles string `yaml:"test_files"`
}

// Box is a set of packages of one layer.
type Box struct {
	ID string `yaml:"id"`
	// Label is the text of the box by language.
	Label map[string]string `yaml:"label"`
	// Packages are paths under Config.Root. `*` stands for a part of one element, `**` for any
	// number of elements.
	Packages []string `yaml:"packages"`
	// Servers are the servers that use the packages.
	Servers []string `yaml:"servers"`
	State   string   `yaml:"state"`
	// Imports are the boxes the packages may import.
	Imports []string `yaml:"imports"`
	// TestImports are the boxes the test files may import besides Imports.
	TestImports []string `yaml:"test_imports"`
	// Calls are the boxes the packages call through a port, without an import.
	Calls []string `yaml:"calls"`
	// Isolated refuses imports between different packages of the box.
	Isolated bool `yaml:"isolated"`
	// Layer is the layer of the file of the box.
	Layer string `yaml:"-"`
	// File is the path of the layer file of the box, relative to the module root.
	File string `yaml:"-"`
	// Line is the line of the box in File.
	Line int `yaml:"-"`
}

// Violation is an import that the boxes refuse and that is not fixed yet.
type Violation struct {
	// From and To are package paths under Config.Root.
	From   string `yaml:"from"`
	To     string `yaml:"to"`
	Reason string `yaml:"reason"`
	// Line is the line of the entry in its layer file.
	Line int `yaml:"-"`
}

// File is one layer file: the boxes of a layer, or the description of a server without boxes.
type File struct {
	// Path is relative to the module root.
	Path       string            `yaml:"-"`
	Title      map[string]string `yaml:"title"`
	Server     string            `yaml:"server"`
	Layer      string            `yaml:"layer"`
	Boxes      []Box             `yaml:"boxes"`
	Violations []Violation       `yaml:"violations"`
}

// Map is a configuration and the data of its layer files.
type Map struct {
	// Config has the defaults filled in.
	Config Config
	// Dir is the directory of the layer files, relative to the module root.
	Dir   string
	Files []File
	// Boxes are in the order of Config.Layers.
	Boxes      []Box
	Violations []Violation
}

// source is the content of a file of the module.
type source struct {
	path string // relative to the module root
	raw  []byte
}

// CheckConfigPath checks the path of a configuration file: clean and relative to the module
// root, with `/` as the separator.
func CheckConfigPath(config string) error {
	if !local(config) || config == "." {
		return fmt.Errorf("%q is not a file path relative to the module root", config)
	}
	return nil
}

// local reports whether p is a clean slash-separated path that does not leave its directory.
func local(p string) bool {
	return p != "" && path.Clean(p) == p && !strings.Contains(p, `\`) && filepath.IsLocal(filepath.FromSlash(p))
}

// ModuleRoot returns the nearest directory with a go.mod, from dir up.
func ModuleRoot(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for start := dir; ; dir = filepath.Dir(dir) {
		_, err := os.Stat(filepath.Join(dir, "go.mod"))
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if dir == filepath.Dir(dir) {
			return "", fmt.Errorf("no go.mod in %s or above it", start)
		}
	}
}

// Load reads and checks the configuration file and its layer files. config is relative to
// moduleRoot.
func Load(moduleRoot, config string) (*Map, error) {
	c, dir, sources, err := read(moduleRoot, config)
	if err != nil {
		return nil, err
	}
	m := &Map{Config: c, Dir: dir}
	for _, s := range sources[1:] {
		f := File{Path: s.path}
		if err := decode(s, &f); err != nil {
			return nil, err
		}
		if err := setLines(s, &f); err != nil {
			return nil, err
		}
		m.Files = append(m.Files, f)
		m.Violations = append(m.Violations, f.Violations...)
	}
	for _, layer := range c.Layers {
		for _, f := range m.Files {
			if f.Layer != layer {
				continue
			}
			for _, b := range f.Boxes {
				b.Layer, b.File = layer, f.Path
				m.Boxes = append(m.Boxes, b)
			}
		}
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	return m, nil
}

// read returns the configuration, the directory of the layer files and the files: the
// configuration file first, then the layer files by name.
func read(moduleRoot, config string) (Config, string, []source, error) {
	var c Config
	if err := CheckConfigPath(config); err != nil {
		return c, "", nil, fmt.Errorf("configuration file: %w", err)
	}
	file := func(p string) (source, error) {
		raw, err := os.ReadFile(filepath.Join(moduleRoot, filepath.FromSlash(p)))
		return source{p, raw}, err
	}
	first, err := file(config)
	if err != nil {
		return c, "", nil, err
	}
	if err := decode(first, &c); err != nil {
		return c, "", nil, err
	}
	if err := c.complete(); err != nil {
		return c, "", nil, fmt.Errorf("%s: %w", config, err)
	}
	dir := path.Join(path.Dir(config), c.Dir)
	if path.IsAbs(c.Dir) || !local(dir) {
		return c, "", nil, fmt.Errorf("%s: dir %q is not a directory of the module", config, c.Dir)
	}
	entries, err := os.ReadDir(filepath.Join(moduleRoot, filepath.FromSlash(dir)))
	if err != nil {
		return c, "", nil, err
	}
	sources := []source{first}
	for _, e := range entries {
		p := path.Join(dir, e.Name())
		if e.IsDir() || path.Ext(p) != ".yaml" || p == config {
			continue
		}
		s, err := file(p)
		if err != nil {
			return c, "", nil, err
		}
		sources = append(sources, s)
	}
	if len(sources) == 1 {
		return c, "", nil, fmt.Errorf("%s: no layer file in %s", config, dir)
	}
	return c, dir, sources, nil
}

// decode reads the YAML of a file into out. Unknown keys are errors.
func decode(s source, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(s.raw))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("%s: %w", s.path, err)
	}
	return nil
}

// setLines records the lines of the boxes and violations of f, read from s. It reads the file a
// second time: an UnmarshalYAML method would lose the check of unknown keys.
func setLines(s source, f *File) error {
	var nodes struct {
		Boxes      []yaml.Node `yaml:"boxes"`
		Violations []yaml.Node `yaml:"violations"`
	}
	if err := yaml.Unmarshal(s.raw, &nodes); err != nil {
		return fmt.Errorf("%s: %w", s.path, err)
	}
	// An empty item is no box and no violation, but it is a node.
	lines := func(items []yaml.Node) []int {
		var out []int
		for _, n := range items {
			if n.ShortTag() != "!!null" {
				out = append(out, n.Line)
			}
		}
		return out
	}
	for i, line := range lines(nodes.Boxes) {
		f.Boxes[i].Line = line
	}
	for i, line := range lines(nodes.Violations) {
		f.Violations[i].Line = line
	}
	return nil
}

// complete fills in the defaults and checks the configuration.
func (c *Config) complete() error {
	if c.Root == "" {
		c.Root = "."
	}
	if c.TestFiles == "" {
		c.TestFiles = Checked
	}
	switch {
	case !local(c.Root):
		return fmt.Errorf("root %q is not a directory relative to the module root", c.Root)
	case len(c.Layers) == 0:
		return errors.New("layers is required")
	case c.TestLayer != "" && !slices.Contains(c.Layers, c.TestLayer):
		return fmt.Errorf("test_layer %q is not in layers", c.TestLayer)
	case c.TestFiles != Checked && c.TestFiles != Unchecked:
		return fmt.Errorf("test_files %q is neither %s nor %s", c.TestFiles, Checked, Unchecked)
	}
	for _, list := range []struct {
		key    string
		values []string
	}{{"layers", c.Layers}, {"servers", c.Servers}} {
		for i, v := range list.values {
			if v == "" || slices.Contains(list.values[:i], v) {
				return fmt.Errorf("%s: %q is empty or listed twice", list.key, v)
			}
		}
	}
	return nil
}

// check reports every problem of the layer files.
func (m *Map) check() error {
	var problems []error
	add := func(where, format string, args ...any) {
		problems = append(problems, fmt.Errorf("%s: "+format, append([]any{where}, args...)...))
	}
	unknownServer := func(s string) bool { return len(m.Config.Servers) > 0 && !slices.Contains(m.Config.Servers, s) }
	for _, f := range m.Files {
		if (f.Server == "") == (f.Layer == "") {
			add(f.Path, "has either a server or a layer")
		}
		if f.Server != "" && unknownServer(f.Server) {
			add(f.Path, "unknown server %q", f.Server)
		}
		if f.Layer != "" && !slices.Contains(m.Config.Layers, f.Layer) {
			add(f.Path, "unknown layer %q", f.Layer)
		}
		if f.Layer == "" && len(f.Boxes) > 0 {
			add(f.Path, "has boxes without a layer")
		}
	}
	seen := make(map[string]bool)
	for _, b := range m.Boxes {
		where := b.File + ": box " + b.ID
		if b.ID == "" || b.ID == Every || seen[b.ID] {
			add(where, "the id is empty, %q or used twice", Every)
		}
		seen[b.ID] = true
		if b.State != "" && b.State != Planned && b.State != Deprecated {
			add(where, "unknown state %q", b.State)
		}
		for _, s := range b.Servers {
			if unknownServer(s) {
				add(where, "unknown server %q", s)
			}
		}
		for _, p := range b.Packages {
			if _, err := path.Match(p, ""); err != nil {
				add(where, "bad pattern %q", p)
			}
		}
		every := func(id string) bool { return id == Every }
		for _, to := range slices.Concat(slices.DeleteFunc(slices.Concat(b.Imports, b.TestImports), every), b.Calls) {
			if _, ok := m.Box(to); !ok {
				add(where, "points to %q, which is no box", to)
			}
		}
		if b.Isolated && slices.Contains(b.Imports, b.ID) {
			add(where, "is isolated and imports itself")
		}
	}
	listed := make(map[[2]string]bool)
	for _, f := range m.Files {
		for _, v := range f.Violations {
			where := fmt.Sprintf("%s: violation %q to %q", f.Path, v.From, v.To)
			for _, p := range []string{v.From, v.To} {
				if !local(p) || strings.ContainsAny(p, "*?[") {
					add(where, "%q is not one package path", p)
				}
			}
			if v.Reason == "" {
				add(where, "reason is required")
			}
			if listed[[2]string{v.From, v.To}] {
				add(where, "is listed twice")
			}
			listed[[2]string{v.From, v.To}] = true
		}
	}
	return errors.Join(problems...)
}
