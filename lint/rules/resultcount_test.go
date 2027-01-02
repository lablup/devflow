package rules_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/rules"
)

func TestResultCount(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.ResultCount(), "resultcount", "resultcount/cmd")
}
