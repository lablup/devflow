package rules_test

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/rules"
)

func TestLayerImport(t *testing.T) {
	for module, config := range map[string]string{
		"layerimport":          "arch/layers.yaml",
		"layerimportunchecked": "layers.yaml",
		"layerimportroot":      "layers.yaml",
	} {
		t.Run(module, func(t *testing.T) {
			dir := filepath.Join(analysistest.TestData(), "src", module)
			analysistest.Run(t, dir, rules.LayerImport(config), "./...")
		})
	}
}

func TestLayerImportWithoutConfig(t *testing.T) {
	dir := filepath.Join(analysistest.TestData(), "src", "layerimport")
	results := analysistest.Run(ignoreErrors{}, dir, rules.LayerImport(""), "./...")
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

func TestLayerImportWithMissingConfig(t *testing.T) {
	dir := filepath.Join(analysistest.TestData(), "src", "layerimport")
	results := analysistest.Run(ignoreErrors{}, dir, rules.LayerImport("arch/none.yaml"), "./internal/logic")
	if len(results) == 0 {
		t.Fatal("no package was analyzed")
	}
	for _, r := range results {
		if r.Err == nil || !strings.Contains(r.Err.Error(), "none.yaml") {
			t.Errorf("err = %v, want the missing file", r.Err)
		}
	}
}
