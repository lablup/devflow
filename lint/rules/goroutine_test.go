package rules_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/rules"
)

func TestGoroutine(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.Goroutine([]string{"goroutine/allowed", "goroutine/tree/..."}),
		"goroutine/start", "goroutine/allowed", "goroutine/allowed/sub", "goroutine/tree/sub")
}

func TestGoroutineNoAllow(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.Goroutine(nil), "goroutine/start")
}
