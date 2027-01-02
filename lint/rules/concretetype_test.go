package rules_test

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/rules"
)

func concreteTypeSettings() rules.ConcreteTypeSettings {
	return rules.ConcreteTypeSettings{
		Types:    []string{"internal/store", "internal/clients/..."},
		Assembly: []string{"internal/server/app"},
		Remaining: []rules.Remaining{
			{Package: "internal/api/order", Uses: []string{"Handler: internal/store.Store", "Handler: internal/store.Promoted", "Gone: internal/store.Store"}},
			{Package: "internal/api/tagged", Uses: []string{"Excluded: internal/store.Store"}},
			{Package: "internal/api/only", Uses: []string{"Handler: internal/store.Store"}},
			{Package: "internal/clients/mail", Uses: []string{"Gone: internal/store.Store"}},
			{Package: "internal/server/app", Uses: []string{"App: internal/store.Store"}},
		},
	}
}

func TestConcreteType(t *testing.T) {
	dir := filepath.Join(analysistest.TestData(), "src", "concretetype")
	analysistest.Run(t, dir, rules.ConcreteType(concreteTypeSettings()), "./...")
}

// ignoreErrors drops the unmatched expectations of a run with other settings.
type ignoreErrors struct{}

func (ignoreErrors) Errorf(string, ...any) {}

func TestConcreteTypeWithoutTypes(t *testing.T) {
	settings := concreteTypeSettings()
	settings.Types = nil
	dir := filepath.Join(analysistest.TestData(), "src", "concretetype")
	results := analysistest.Run(ignoreErrors{}, dir, rules.ConcreteType(settings), "./...")
	if len(results) == 0 {
		t.Fatal("no package was analyzed")
	}
	for _, r := range results {
		if r.Err != nil {
			t.Error(r.Err)
		}
		for _, d := range r.Diagnostics {
			t.Errorf("unexpected diagnostic: %s", d.Message)
		}
	}
}
