package rules_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/rules"
)

func TestDeferRelease(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.DeferRelease(), "deferrelease", "deferrelease/cmd")
}
