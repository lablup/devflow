package rules_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lablup/devflow/lint/rules"
)

func TestGlobalState(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.GlobalState(nil), "globalstate")
}

func TestGlobalStateForbid(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), rules.GlobalState([]rules.Forbidden{
		{Func: "forbid/dep.Connect", Message: "use a fake"},
		{Func: "forbid/dep.Register", Message: "register in TestMain"},
		{Func: "(*forbid/dep.Client).Close", Message: "keep the client open"},
		{Func: "(forbid/dep.Value).Reset", Message: "make a new value"},
		{Func: "(*forbid/dep.Cache).Flush", Message: "make a new cache"},
		{Func: "(forbid/dep.Store).Drop", Message: "use a new store"},
		{Func: "time.Sleep", Message: "wait on a channel"},
		{Func: "os.Setenv", Message: "use config.Load"},
	}), "forbid")
}
