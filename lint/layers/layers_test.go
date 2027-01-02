package layers_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lablup/devflow/lint/layers"
)

// module writes files into a new directory.
func module(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const config = "layers: [top, bottom, kit]\nservers: [front]\ntest_layer: kit\n"

// A layer file with every key, and one that describes a server.
func TestLoad(t *testing.T) {
	root := module(t, map[string]string{
		"docs/code/layers.yaml": config + "root: internal\n",
		"docs/code/low.yaml": `title: {en: Bottom, ko: 아래}
layer: bottom
boxes:
  - id: low
    label: {en: Low, ko: 아래}
    packages: [low]
    servers: [front]
    state: planned
`,
		"docs/code/up.yaml": `layer: top
boxes:
  - {id: up, packages: [up], imports: [low], test_imports: ["*"], calls: [low], isolated: true}
violations:
  - {from: low, to: up, reason: old code}
`,
		"docs/code/front.yaml": "title: {en: Front}\nserver: front\n",
		"docs/code/figure.svg": "<svg/>",
	})
	m, err := layers.Load(root, "docs/code/layers.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, b := range m.Boxes {
		ids = append(ids, b.ID+" "+b.Layer+" "+b.File)
	}
	if want := []string{"up top docs/code/up.yaml", "low bottom docs/code/low.yaml"}; !slices.Equal(ids, want) {
		t.Errorf("boxes = %v, want %v", ids, want)
	}
	if m.Dir != "docs/code" || len(m.Files) != 3 || len(m.Violations) != 1 || m.Config.TestFiles != layers.Checked {
		t.Errorf("map = %+v", m)
	}
}

func TestLoadErrors(t *testing.T) {
	const layer = "layer: top\nboxes:\n"
	const box = "  - {id: a, packages: [a]"
	tests := map[string]struct {
		config, data string
		want         string
	}{
		"right data":              {config, layer + box + "}\n", ""},
		"unknown config key":      {config + "gone: 1\n", layer, "field gone not found"},
		"no layers":               {"root: a\n", layer, "layers is required"},
		"layer twice":             {"layers: [a, a]\n", layer, "listed twice"},
		"unknown test layer":      {"layers: [top]\ntest_layer: kit\n", layer, `test_layer "kit" is not in layers`},
		"unknown test files":      {config + "test_files: none\n", layer, `test_files "none"`},
		"root outside the module": {config + "root: ../a\n", layer, `root "../a"`},
		"dir outside the module":  {config + "dir: ../..\n", layer, `dir "../.."`},
		"absolute dir":            {config + "dir: /a\n", layer, `dir "/a"`},
		"no layer file":           {config + "dir: none\n", layer, "no such file"},
		"unknown key":             {config, layer + box + ", gone: 1}\n", "field gone not found"},
		"unknown state":           {config, layer + box + ", state: gone}\n", `unknown state "gone"`},
		"unknown target":          {config, layer + box + ", imports: [b]}\n", `points to "b"`},
		"unknown test target":     {config, layer + box + ", test_imports: [b]}\n", `points to "b"`},
		"call of every box":       {config, layer + box + ", calls: [\"*\"]}\n", `points to "*"`},
		"isolated imports itself": {config, layer + box + ", isolated: true, imports: [a]}\n", "imports itself"},
		"one id twice":            {config, layer + box + "}\n" + box + "}\n", "used twice"},
		"unknown server of a box": {config, layer + box + ", servers: [back]}\n", `box a: unknown server "back"`},
		"unknown server of a file": {
			config, "server: back\n", `low.yaml: unknown server "back"`,
		},
		"unknown layer":            {config, "layer: middle\n", `unknown layer "middle"`},
		"neither server nor layer": {config, "title: {en: a}\n", "either a server or a layer"},
		"boxes of a server":        {config, "server: front\nboxes:\n" + box + "}\n", "boxes without a layer"},
		"bad pattern":              {config, layer + "  - {id: a, packages: [\"[\"]}\n", "bad pattern"},
		"violation without reason": {config, layer + "violations:\n  - {from: a, to: b}\n", "reason is required"},
		"violation without from":   {config, layer + "violations:\n  - {to: b, reason: r}\n", "is not one package path"},
		"violation with wildcard":  {config, layer + "violations:\n  - {from: a/*, to: b, reason: r}\n", "is not one package path"},
		"violation twice": {
			config, layer + "violations:\n  - {from: a, to: b, reason: r}\n  - {from: a, to: b, reason: s}\n", "listed twice",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			root := module(t, map[string]string{"x/layers.yaml": tt.config, "x/low.yaml": tt.data})
			_, err := layers.Load(root, "x/layers.yaml")
			switch {
			case tt.want == "" && err != nil:
				t.Errorf("Load() = %v", err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Errorf("Load() = %v, want %q", err, tt.want)
			}
		})
	}
	for _, path := range []string{"", ".", "/a.yaml", "../a.yaml", "a/../b.yaml"} {
		if err := layers.CheckConfigPath(path); err == nil {
			t.Errorf("CheckConfigPath(%q) = nil", path)
		}
	}
}

func TestOfTakesTheHighestRank(t *testing.T) {
	m := &layers.Map{Config: layers.Config{TestLayer: "kit"}, Boxes: []layers.Box{
		{ID: "stores", Layer: "low", Packages: []string{"store/**"}},
		{ID: "shared", Layer: "low", Packages: []string{"store/pipeline/**"}},
		{ID: "exact", Layer: "low", Packages: []string{"store/pipeline/check"}},
		{ID: "helpers", Layer: "kit", Packages: []string{"**/*test"}},
		{ID: "operations", Layer: "top", Packages: []string{"api/*api"}},
		{ID: "twin", Layer: "top", Packages: []string{"api/*api"}},
		{ID: "root", Layer: "top", Packages: []string{"."}},
		{ID: "one", Layer: "top", Packages: []string{"*"}},
	}}
	tests := map[string]struct {
		pkg  string
		want []string
	}{
		"wildcard":              {"store/user", []string{"stores"}},
		"longer path":           {"store/pipeline/gen", []string{"shared"}},
		"path itself":           {"store/pipeline", []string{"shared"}},
		"exact path":            {"store/pipeline/check", []string{"exact"}},
		"test helper":           {"store/pipeline/pipelinetest", []string{"helpers"}},
		"two boxes of one rank": {"api/userapi", []string{"operations", "twin"}},
		"part of one element":   {"api/a/userapi", nil},
		"root":                  {".", []string{"root"}},
		"one element":           {"routine", []string{"one"}},
		"no box":                {"a/b", nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := m.Of(tt.pkg); !slices.Equal(got, tt.want) {
				t.Errorf("Of(%q) = %v, want %v", tt.pkg, got, tt.want)
			}
		})
	}
}

func TestImport(t *testing.T) {
	m := &layers.Map{
		Config: layers.Config{Root: "internal", TestLayer: "kit", TestFiles: layers.Checked},
		Boxes: []layers.Box{
			{ID: "all", Layer: "top", Packages: []string{"all/**"}, Imports: []string{"*"}},
			{ID: "up", Layer: "top", Packages: []string{"up/**"}, TestImports: []string{"*"}},
			{ID: "low", Layer: "low", Packages: []string{"low/**"}, Isolated: true, Imports: []string{"*"}},
			{ID: "kit", Layer: "kit", Packages: []string{"kit/**"}},
		},
		Violations: []layers.Violation{{From: "up/a", To: "low/a", Reason: "r"}, {From: "all/a", To: "low/a", Reason: "r"}},
	}
	tests := map[string]struct {
		from, to string
		test     bool
		want     layers.Verdict
	}{
		"every box":                {"all/a", "up/a", false, layers.Allowed},
		"listed":                   {"up/a", "low/a", false, layers.Listed},
		"listed but allowed":       {"all/a", "low/a", false, layers.Allowed},
		"refused":                  {"up/a", "low/b", false, layers.Refused},
		"every box for tests":      {"up/a", "low/b", true, layers.Allowed},
		"same box":                 {"up/a", "up/b", false, layers.Allowed},
		"isolated":                 {"low/a", "low/b", false, layers.Refused},
		"isolated child":           {"low/a", "low/a/b", false, layers.Refused},
		"isolated in a test":       {"low/a", "low/b", true, layers.Refused},
		"itself":                   {"low/a", "low/a", true, layers.Allowed},
		"test helper imports all":  {"kit/a", "up/a", false, layers.Allowed},
		"test helper from code":    {"low/a", "kit/a", false, layers.Allowed},
		"target in no box":         {"up/a", "lost", false, layers.Allowed},
		"importer in no box":       {"lost", "up/a", false, layers.Allowed},
		"test helper of test file": {"up/a", "kit/a", true, layers.Allowed},
		"test helper of code file": {"up/a", "kit/a", false, layers.Refused},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := m.Import(tt.from, tt.to, tt.test); got != tt.want {
				t.Errorf("Import(%q, %q, %t) = %v, want %v", tt.from, tt.to, tt.test, got, tt.want)
			}
		})
	}
	m.Config.TestFiles = layers.Unchecked
	if got := m.Import("low/a", "low/b", true); got != layers.Allowed {
		t.Errorf("unchecked test file = %v, want allowed", got)
	}
	for dir, want := range map[string]string{"internal": ".", "internal/a": "a", "cmd/a": "", "internals": ""} {
		if got, under := m.Rel(dir); under != (want != "") || under && got != want {
			t.Errorf("Rel(%q) = %q, %t", dir, got, under)
		}
	}
}
