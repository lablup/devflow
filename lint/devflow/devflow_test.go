package devflow_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/devflow"
)

// forbid returns settings as golangci-lint passes them.
func forbid(entries ...map[string]any) map[string]any {
	list := make([]any, len(entries))
	for i, e := range entries {
		list[i] = e
	}
	return map[string]any{"forbid": list}
}

func entry(fn string) map[string]any {
	return map[string]any{"func": fn, "message": "use another"}
}

func dirs(names ...string) []any {
	list := make([]any, len(names))
	for i, n := range names {
		list[i] = n
	}
	return list
}

func concreteType(settings map[string]any) map[string]any {
	return map[string]any{"concretetype": settings}
}

func remaining(entries ...map[string]any) map[string]any {
	list := make([]any, len(entries))
	for i, e := range entries {
		list[i] = e
	}
	return concreteType(map[string]any{"remaining": list})
}

func left(pkg string, uses ...any) map[string]any {
	return map[string]any{"package": pkg, "uses": uses}
}

var all = []string{"globalstate", "deferrelease", "resultcount", "blankimport", "concretetype", "packagevar", "goroutine", "anyuse", "siblingimport", "layerimport"}

func names(analyzers []*analysis.Analyzer) []string {
	out := []string{}
	for _, a := range analyzers {
		out = append(out, a.Name)
	}
	return out
}

func TestDisable(t *testing.T) {
	for name, tt := range map[string]struct {
		disable []any
		want    []string
	}{
		"none": {[]any{}, all},
		"two":  {[]any{"globalstate", "resultcount", "goroutine"}, []string{"deferrelease", "blankimport", "concretetype", "packagevar", "anyuse", "siblingimport", "layerimport"}},
		"all":  {[]any{"globalstate", "deferrelease", "resultcount", "blankimport", "concretetype", "packagevar", "goroutine", "anyuse", "siblingimport", "layerimport"}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			plugin, err := devflow.New(map[string]any{"disable": tt.disable})
			if err != nil {
				t.Fatal(err)
			}
			analyzers, err := plugin.BuildAnalyzers()
			if err != nil {
				t.Fatal(err)
			}
			if got := names(analyzers); !slices.Equal(got, tt.want) {
				t.Errorf("analyzers = %v, want %v", got, tt.want)
			}
		})
	}
}

// The allow setting reaches the analyzer.
func TestBlankImportAllow(t *testing.T) {
	plugin, err := devflow.New(map[string]any{"blankimport": map[string]any{"allow": []any{"blankimport/driver"}}})
	if err != nil {
		t.Fatal(err)
	}
	analyzers, err := plugin.BuildAnalyzers()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(analyzers, func(a *analysis.Analyzer) bool { return a.Name == "blankimport" })
	testdata, err := filepath.Abs("../rules/testdata")
	if err != nil {
		t.Fatal(err)
	}
	analysistest.Run(t, testdata, analyzers[i], "blankimport")
}

// The directory settings reach the analyzers.
func TestDirectorySettings(t *testing.T) {
	plugin, err := devflow.New(map[string]any{
		"packagevar": map[string]any{"embed": dirs("packagevar/embedded")},
		"goroutine":  map[string]any{"allow": dirs("goroutine/allowed")},
		"anyuse": map[string]any{
			"check": dirs("anyuse/checked/..."),
			"allow": dirs("anyuse/checked/boundary"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	analyzers, err := plugin.BuildAnalyzers()
	if err != nil {
		t.Fatal(err)
	}
	testdata, err := filepath.Abs("../rules/testdata")
	if err != nil {
		t.Fatal(err)
	}
	for name, packages := range map[string][]string{
		"packagevar": {"packagevar/embedded", "packagevar/noembed"},
		"goroutine":  {"goroutine/allowed", "goroutine/start"},
		"anyuse":     {"anyuse/checked", "anyuse/checked/boundary", "anyuse/unchecked"},
	} {
		t.Run(name, func(t *testing.T) {
			i := slices.IndexFunc(analyzers, func(a *analysis.Analyzer) bool { return a.Name == name })
			analysistest.Run(t, testdata, analyzers[i], packages...)
		})
	}
}

func siblingImport(settings map[string]any) map[string]any {
	return map[string]any{"siblingimport": settings}
}

func groups(entries ...map[string]any) map[string]any {
	list := make([]any, len(entries))
	for i, e := range entries {
		list[i] = e
	}
	return siblingImport(map[string]any{"groups": list})
}

// The groups, shared and test_suffixes settings reach the analyzer.
func TestSiblingImportSettings(t *testing.T) {
	settings := groups(
		map[string]any{"dir": "internal/domain", "shared": dirs("errcode")},
		map[string]any{"dir": "internal/domain/plugin"},
		map[string]any{"dir": "internal/store"},
	)
	settings["siblingimport"].(map[string]any)["test_suffixes"] = dirs("test", "storetest")
	plugin, err := devflow.New(settings)
	if err != nil {
		t.Fatal(err)
	}
	analyzers, err := plugin.BuildAnalyzers()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(analyzers, func(a *analysis.Analyzer) bool { return a.Name == "siblingimport" })
	dir, err := filepath.Abs("../rules/testdata/src/siblingimport")
	if err != nil {
		t.Fatal(err)
	}
	analysistest.Run(t, dir, analyzers[i], "./...")
}

// The config setting reaches the analyzer.
func TestLayerImportSettings(t *testing.T) {
	plugin, err := devflow.New(map[string]any{"layerimport": map[string]any{"config": "arch/layers.yaml"}})
	if err != nil {
		t.Fatal(err)
	}
	analyzers, err := plugin.BuildAnalyzers()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(analyzers, func(a *analysis.Analyzer) bool { return a.Name == "layerimport" })
	dir, err := filepath.Abs("../rules/testdata/src/layerimport")
	if err != nil {
		t.Fatal(err)
	}
	analysistest.Run(t, dir, analyzers[i], "./...")
}

func TestNew(t *testing.T) {
	for name, settings := range map[string]any{
		"no settings": nil,
		"empty":       map[string]any{},
		"forms": forbid(
			entry("time.Sleep"),
			entry("example.com/pkg.Func"),
			entry("gopkg.in/yaml.v3.Unmarshal"),
			entry("(*example.com/pkg.Type).Method"),
			entry("(example.com/pkg.Type).Method"),
		),
		"directories": map[string]any{
			"packagevar": map[string]any{"embed": dirs("migrations", ".")},
			"goroutine":  map[string]any{"allow": dirs("internal/run/...", "./...")},
			"anyuse":     map[string]any{"check": dirs("internal/...", "cmd/..."), "allow": dirs("internal/api")},
		},
		"layerimport":   map[string]any{"layerimport": map[string]any{"config": "arch/layers.yaml"}},
		"siblingimport": groups(map[string]any{"dir": "internal/domain"}, map[string]any{"dir": ".", "shared": dirs("errcode")}),
		"concretetype": concreteType(map[string]any{
			"types":    []any{"internal/store/...", "internal/clients"},
			"assembly": []any{"internal/server/app"},
			"remaining": []any{
				left("internal/api/user", "Handler: internal/store/user.Store", "Handler.Get: ..Store"),
				left(".", "_: gopkg.in/yaml.v3.Node"),
			},
		}),
	} {
		t.Run(name, func(t *testing.T) {
			plugin, err := devflow.New(settings)
			if err != nil {
				t.Fatal(err)
			}
			analyzers, err := plugin.BuildAnalyzers()
			if err != nil {
				t.Fatal(err)
			}
			if got := names(analyzers); !slices.Equal(got, all) {
				t.Errorf("analyzers = %v, want %v", got, all)
			}
			if mode := plugin.GetLoadMode(); mode != register.LoadModeTypesInfo {
				t.Errorf("load mode = %q", mode)
			}
		})
	}
}

func TestNewErrors(t *testing.T) {
	tests := map[string]struct {
		settings any
		want     string
	}{
		"unknown key":          {map[string]any{"allow": []any{}}, `unknown field "allow"`},
		"unknown entry key":    {forbid(map[string]any{"func": "a.B", "message": "m", "reason": "r"}), `unknown field "reason"`},
		"wrong type":           {map[string]any{"forbid": "time.Sleep"}, "decoding settings"},
		"missing func":         {forbid(map[string]any{"message": "m"}), "func is required"},
		"missing message":      {forbid(map[string]any{"func": "time.Sleep"}), "message is required"},
		"no package":           {forbid(entry("Sleep")), "is not pkg.Func"},
		"call syntax":          {forbid(entry("time.Sleep()")), "is not pkg.Func"},
		"type without parens":  {forbid(entry("*example.com/pkg.Type.Method")), "is not pkg.Func"},
		"method without name":  {forbid(entry("(*example.com/pkg.Type)")), "is not pkg.Func"},
		"type parameters":      {forbid(entry("(*example.com/pkg.Type[T]).Method")), "is not pkg.Func"},
		"duplicate":            {forbid(entry("time.Sleep"), entry("time.Sleep")), "listed twice"},
		"second entry invalid": {forbid(entry("time.Sleep"), entry("x")), "forbid[1]"},
		"unknown rule key":     {map[string]any{"goroutine": map[string]any{"check": dirs("a")}}, `unknown field "check"`},
		"absolute directory":   {map[string]any{"packagevar": map[string]any{"embed": dirs("/a")}}, "packagevar.embed[0]"},
		"parent directory":     {map[string]any{"goroutine": map[string]any{"allow": dirs("a", "../b")}}, "goroutine.allow[1]"},
		"pattern":              {map[string]any{"anyuse": map[string]any{"check": dirs("internal/*")}}, "anyuse.check[0]"},
		"duplicate directory":  {map[string]any{"anyuse": map[string]any{"allow": dirs("a", "a")}}, "listed twice"},
		"unclean directory":    {map[string]any{"anyuse": map[string]any{"allow": dirs("a/")}}, "anyuse.allow[0]"},
		"unknown blankimport key": {
			map[string]any{"blankimport": map[string]any{"deny": []any{}}}, `unknown field "deny"`,
		},
		"empty allow": {
			map[string]any{"blankimport": map[string]any{"allow": []any{""}}}, "blankimport.allow[0]: empty value",
		},
		"duplicate allow": {
			map[string]any{"blankimport": map[string]any{"allow": []any{"a/b", "a/b"}}}, `blankimport.allow[1]: "a/b" is listed twice`,
		},
		"unknown analyzer":          {map[string]any{"disable": []any{"nope"}}, `disable[0]: unknown analyzer "nope"`},
		"empty disable":             {map[string]any{"disable": []any{""}}, "disable[0]: empty value"},
		"duplicate disable":         {map[string]any{"disable": []any{"resultcount", "resultcount"}}, "listed twice"},
		"unknown siblingimport key": {siblingImport(map[string]any{"shared": []any{}}), `unknown field "shared"`},
		"missing group dir":         {groups(map[string]any{}), "siblingimport.groups[0].dir[0]"},
		"group tree":                {groups(map[string]any{"dir": "a/..."}), "is not one directory"},
		"group outside module":      {groups(map[string]any{"dir": "../a"}), "siblingimport.groups[0].dir[0]"},
		"duplicate group":           {groups(map[string]any{"dir": "a"}, map[string]any{"dir": "a"}), `groups[1]: dir "a" is listed twice`},
		"empty shared":              {groups(map[string]any{"dir": "a", "shared": dirs("")}), "groups[0].shared[0]: empty value"},
		"shared path":               {groups(map[string]any{"dir": "a", "shared": dirs("b/c")}), `"b/c" is not a name`},
		"duplicate shared":          {groups(map[string]any{"dir": "a", "shared": dirs("b", "b")}), `groups[0].shared[1]: "b" is listed twice`},
		"empty suffix":              {siblingImport(map[string]any{"test_suffixes": dirs("")}), "test_suffixes[0]: empty value"},
		"suffix path":               {siblingImport(map[string]any{"test_suffixes": dirs("a/test")}), `"a/test" is not a name`},
		"duplicate suffix":          {siblingImport(map[string]any{"test_suffixes": dirs("test", "test")}), `test_suffixes[1]: "test" is listed twice`},
		"unknown layerimport key":   {map[string]any{"layerimport": map[string]any{"dir": "a"}}, `unknown field "dir"`},
		"absolute layer config":     {map[string]any{"layerimport": map[string]any{"config": "/a.yaml"}}, "layerimport.config"},
		"layer config outside":      {map[string]any{"layerimport": map[string]any{"config": "../a.yaml"}}, "layerimport.config"},
		"unclean layer config":      {map[string]any{"layerimport": map[string]any{"config": "a/../b.yaml"}}, "layerimport.config"},
		"unknown concretetype key":  {concreteType(map[string]any{"allow": []any{}}), `unknown field "allow"`},
		"empty type directory":      {concreteType(map[string]any{"types": []any{""}}), "types[0]"},
		"assembly outside module":   {concreteType(map[string]any{"assembly": []any{"../app"}}), "assembly[0]"},
		"missing package":           {remaining(left("", "A: b.C")), "remaining[0].package[0]"},
		"package tree":              {remaining(left("a/...", "A: b.C")), "is not one directory"},
		"duplicate package":         {remaining(left("a", "A: b.C"), left("a", "B: b.C")), `package "a" is listed twice`},
		"missing uses":              {remaining(left("a")), "uses is required"},
		"empty use":                 {remaining(left("a", "")), "is not <declaration>: <directory>.<type>"},
		"use without declaration":   {remaining(left("a", "b.C")), "is not <declaration>: <directory>.<type>"},
		"use without type":          {remaining(left("a", "A: b")), "is not <declaration>: <directory>.<type>"},
		"use of a tree":             {remaining(left("a", "A: b/....C")), "is not <declaration>: <directory>.<type>"},
		"duplicate use":             {remaining(left("a", "A: b.C", "A: b.C")), `uses[1]: "A: b.C" is listed twice`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := devflow.New(tt.settings)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}
