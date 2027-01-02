package devflow_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/golangci/plugin-module-register/register"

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
			var names []string
			for _, a := range analyzers {
				names = append(names, a.Name)
			}
			if want := []string{"globalstate", "packagevar", "goroutine", "anyuse"}; !slices.Equal(names, want) {
				t.Errorf("analyzers = %v, want %v", names, want)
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
