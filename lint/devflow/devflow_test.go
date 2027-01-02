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

var all = []string{"globalstate", "deferrelease", "resultcount", "blankimport", "concretetype"}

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
		"two":  {[]any{"globalstate", "resultcount"}, []string{"deferrelease", "blankimport", "concretetype"}},
		"all":  {[]any{"globalstate", "deferrelease", "resultcount", "blankimport", "concretetype"}, []string{}},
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
		"unknown blankimport key": {
			map[string]any{"blankimport": map[string]any{"deny": []any{}}}, `unknown field "deny"`,
		},
		"empty allow": {
			map[string]any{"blankimport": map[string]any{"allow": []any{""}}}, "blankimport.allow[0]: empty value",
		},
		"duplicate allow": {
			map[string]any{"blankimport": map[string]any{"allow": []any{"a/b", "a/b"}}}, `blankimport.allow[1]: "a/b" is listed twice`,
		},
		"unknown analyzer":         {map[string]any{"disable": []any{"nope"}}, `disable[0]: unknown analyzer "nope"`},
		"empty disable":            {map[string]any{"disable": []any{""}}, "disable[0]: empty value"},
		"duplicate disable":        {map[string]any{"disable": []any{"resultcount", "resultcount"}}, "listed twice"},
		"unknown concretetype key": {concreteType(map[string]any{"allow": []any{}}), `unknown field "allow"`},
		"empty type directory":     {concreteType(map[string]any{"types": []any{""}}), "types[0]"},
		"assembly outside module":  {concreteType(map[string]any{"assembly": []any{"../app"}}), "assembly[0]"},
		"missing package":          {remaining(left("", "A: b.C")), "remaining[0].package[0]"},
		"package tree":             {remaining(left("a/...", "A: b.C")), "is not one directory"},
		"duplicate package":        {remaining(left("a", "A: b.C"), left("a", "B: b.C")), `package "a" is listed twice`},
		"missing uses":             {remaining(left("a")), "uses is required"},
		"empty use":                {remaining(left("a", "")), "is not <declaration>: <directory>.<type>"},
		"use without declaration":  {remaining(left("a", "b.C")), "is not <declaration>: <directory>.<type>"},
		"use without type":         {remaining(left("a", "A: b")), "is not <declaration>: <directory>.<type>"},
		"use of a tree":            {remaining(left("a", "A: b/....C")), "is not <declaration>: <directory>.<type>"},
		"duplicate use":            {remaining(left("a", "A: b.C", "A: b.C")), `uses[1]: "A: b.C" is listed twice`},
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
