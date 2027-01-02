package rules_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/rules"
)

func TestPackageVar(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.PackageVar([]string{"packagevar/embedded", "packagevar/tree/..."}),
		"packagevar/vars", "packagevar/embedded", "packagevar/embedded/sub", "packagevar/tree/sub")
}

func TestPackageVarNoEmbed(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.PackageVar(nil), "packagevar/noembed")
}
