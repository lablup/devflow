package rules_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/rules"
)

func TestAnyUse(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.AnyUse(
		[]string{"anyuse/checked/..."},
		[]string{"anyuse/checked/boundary"},
	), "anyuse/checked", "anyuse/checked/boundary", "anyuse/checked/boundary/sub", "anyuse/unchecked")
}

func TestAnyUseEveryPackage(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.AnyUse(nil, nil), "anyuse/every")
}
