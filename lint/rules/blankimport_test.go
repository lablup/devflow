package rules_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/rules"
)

func TestBlankImport(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.BlankImport([]string{"blankimport/driver"}), "blankimport", "blankimport/cmd")
}
