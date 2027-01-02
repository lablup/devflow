package rules_test

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/rules"
)

func TestSiblingImport(t *testing.T) {
	dir := filepath.Join(analysistest.TestData(), "src", "siblingimport")
	analysistest.Run(t, dir, rules.SiblingImport(rules.SiblingImportSettings{
		Groups: []rules.SiblingGroup{
			{Dir: "internal/domain", Shared: []string{"errcode"}},
			{Dir: "internal/domain/plugin"},
			{Dir: "internal/store"},
		},
		TestSuffixes: []string{"test", "storetest"},
	}), "./...")
}

func TestSiblingImportWithoutGroups(t *testing.T) {
	dir := filepath.Join(analysistest.TestData(), "src", "siblingimport")
	results := analysistest.Run(ignoreErrors{}, dir, rules.SiblingImport(rules.SiblingImportSettings{}), "./...")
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
