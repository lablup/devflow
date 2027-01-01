package devflow_test

import (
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
			if len(analyzers) != 1 || analyzers[0].Name != "globalstate" {
				t.Errorf("analyzers = %v", analyzers)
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
