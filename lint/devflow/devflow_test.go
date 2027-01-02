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

var all = []string{"globalstate", "deferrelease", "resultcount", "blankimport"}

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
		"two":  {[]any{"globalstate", "resultcount"}, []string{"deferrelease", "blankimport"}},
		"all":  {[]any{"globalstate", "deferrelease", "resultcount", "blankimport"}, []string{}},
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
		"unknown analyzer":  {map[string]any{"disable": []any{"nope"}}, `disable[0]: unknown analyzer "nope"`},
		"empty disable":     {map[string]any{"disable": []any{""}}, "disable[0]: empty value"},
		"duplicate disable": {map[string]any{"disable": []any{"resultcount", "resultcount"}}, "listed twice"},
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
