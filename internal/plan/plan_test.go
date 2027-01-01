package plan

import (
	"path/filepath"
	"testing"

	"github.com/lablup/devflow/config"
	"github.com/lablup/devflow/internal/jsonfile"
)

func TestReadRejectsChangedTests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	read := func(p Plan) error {
		t.Helper()
		p.Version, p.Check, p.Commit, p.Dir = Version, "unit", "c", "."
		p.Args, p.Build = []string{}, []string{}
		if err := jsonfile.Write(path, p); err != nil {
			t.Fatal(err)
		}
		_, err := Read(path)
		return err
	}
	goPlan := func(hash string, tests ...string) Plan {
		return Plan{Kind: config.KindGo, Groups: []Group{{Name: "1", Targets: []Target{{Name: "m/a", Hash: hash, Tests: tests}}}}}
	}
	nodePlan := func(shards int, related []string, files ...string) Plan {
		v := &Vitest{Args: []string{}, Shards: shards, Related: related, Files: files}
		return Plan{Kind: config.KindNode, Node: &Node{Vitest: v}, Groups: []Group{}}
	}
	for _, p := range []Plan{goPlan("", "TestA", "FuzzB"), nodePlan(1, []string{}, "web/a.test.ts")} {
		if err := read(p); err != nil {
			t.Fatal(err)
		}
	}
	command := goPlan("", "TestA")
	command.Kind, command.Command = config.KindCommand, &Command{Command: []string{"x"}, Args: []string{}}
	for name, p := range map[string]Plan{
		"not a test":   goPlan("", "helper"),
		"a pattern":    goPlan("", "TestA|TestB"),
		"with a hash":  goPlan("h", "TestA"),
		"command kind": command,
		"outside":      nodePlan(1, []string{}, "../a.test.ts"),
		"with shards":  nodePlan(2, []string{}, "web/a.test.ts"),
		"with related": nodePlan(1, []string{"web/a.ts"}, "web/a.test.ts"),
	} {
		if err := read(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
