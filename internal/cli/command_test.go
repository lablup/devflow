package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/record"
)

// commandConfig is a check whose command logs its arguments and fails while
// the file lint-error exists.
func commandConfig(keys string) string {
	return "version: 1\nchecks:\n  unit:\n    kind: command\n" +
		"    command: [sh, -c, 'echo \"$@\" >> args.log; test ! -e lint-error', sh]\n" + keys
}

// newCommandCycle makes a repository with a command check of the keys.
func newCommandCycle(t *testing.T, keys string, files map[string]string) *cycle {
	t.Helper()
	all := map[string]string{
		".devflow.yaml": commandConfig(keys),
		".gitignore":    "args.log\nlint-error\n",
	}
	for name, content := range files {
		all[name] = content
	}
	return newBranch(t, all)
}

// args are the arguments the command plan passes.
func args(t *testing.T, p *plan.Plan, want ...string) {
	t.Helper()
	if p.Command == nil || !slices.Equal(p.Command.Args, want) {
		t.Fatalf("args %+v, want %v (%s)", p.Command, want, p.Reason)
	}
	groups := 1
	if len(want) == 0 {
		groups = 0
	}
	if len(p.Groups) != groups {
		t.Fatalf("groups %+v", p.Groups)
	}
}

func TestCommandPackages(t *testing.T) {
	c := newCommandCycle(t, "    files: [\"**/*.go\"]\n    exclude: [\"**/testdata/**\"]\n    pass: packages\n",
		map[string]string{"lib/a.go": "package lib\n", "lib/b.go": "package lib\n", "lib/testdata/x.go": "package x\n", "gone/g.go": "package gone\n"})

	// Two changed files: their two packages.
	p := c.changed(map[string]string{"calc/extra.go": "package calc\n", "greet/extra.go": "package greet\n", "notes.md": "n\n"})
	args(t, p, "./calc", "./greet")
	targets, _ := c.run(ExitPass)
	if targets["unit"].NotRecorded == "" {
		t.Fatalf("%+v", targets)
	}
	if data, err := os.ReadFile(filepath.Join(c.dir, "args.log")); err != nil || string(data) != "./calc ./greet\n" {
		t.Fatalf("%q %v", data, err)
	}
	c.gate(ExitPass)
	c.record()
	var f record.File
	if err := jsonfile.Read(filepath.Join(c.work, "records", "unit.json"), &f); err != nil || len(f.Entries) != 0 {
		t.Fatalf("%+v %v", f.Entries, err)
	}
	// The records and --all change nothing.
	args(t, c.plan("--scope", "changed", "--base", "base", "--all"), "./calc", "./greet")

	// A failing command fails the run and the gate.
	write(t, filepath.Join(c.dir, "lint-error"), "")
	c.runs++
	c.run(ExitFail)
	c.gate(ExitFail)

	// Documents only: nothing to run, and the gate passes.
	p = c.changed(map[string]string{"notes.md": "n\n", "docs/a.md": "a\n"})
	args(t, p)
	c.runs++
	c.gate(ExitPass)

	// A deleted file counts its directory while it keeps a target file.
	args(t, c.changed(map[string]string{"lib/a.go": ""}), "./lib")
	args(t, c.changed(map[string]string{"gone/g.go": ""}))
	// Excluded files are no targets.
	args(t, c.changed(map[string]string{"lib/testdata/x.go": "package y\n"}))
	// Every scope is every file.
	args(t, c.plan(), "./calc", "./gone", "./greet", "./lib", "./nodoc")
}

func TestCommandFiles(t *testing.T) {
	c := newCommandCycle(t, "    dir: web\n    files: [\"**/*.sh\"]\n    pass: files\n",
		map[string]string{"web/a.sh": "a\n", "web/sub/b.sh": "b\n", "out.sh": "o\n"})
	symlink(t, c.dir, "a.sh", "web/link.sh")
	commit(t, c.dir)
	git(t, c.dir, "branch", "-f", "base")

	// Outside dir, deleted and linked files are not passed.
	p := c.changed(map[string]string{"web/-x.sh": "x\n", "web/sub/b.sh": "c\n", "web/a.sh": "", "out.sh": "p\n"})
	args(t, p, "./-x.sh", "./sub/b.sh")
	c.run(ExitPass)
	if data, err := os.ReadFile(filepath.Join(c.dir, "web", "args.log")); err != nil || string(data) != "./-x.sh ./sub/b.sh\n" {
		t.Fatalf("%q %v", data, err)
	}
	args(t, c.changed(map[string]string{"web/a.sh": ""}))
	args(t, c.changed(nil))
	args(t, c.plan(), "./a.sh", "./sub/b.sh")
}

func TestCommandNone(t *testing.T) {
	c := newCommandCycle(t, "    files: [\"lib/**\"]\n    pass: none\n", map[string]string{"lib/a": "a\n"})
	// A deleted target file still runs the command, without arguments.
	for _, change := range []map[string]string{{"lib/a": ""}, {"lib/a": "b\n"}} {
		p := c.changed(change)
		expect(t, p, "unit")
		if len(p.Command.Args) != 0 {
			t.Fatal(p.Command.Args)
		}
	}
	expect(t, c.changed(map[string]string{"notes": "n\n"}))
}

func TestCommandScopeAll(t *testing.T) {
	c := newCommandCycle(t, "    files: [\"**/*.go\"]\n    pass: packages\n    scope: all\n", nil)
	p := c.changed(map[string]string{"notes": "n\n"})
	args(t, p, "./calc", "./greet", "./nodoc")
	if !strings.HasPrefix(p.Reason, "every file, by the scope of the check: ") {
		t.Fatal(p.Reason)
	}
}

// The arguments are ones that go accepts, the directory of the check included.
func TestCommandGoVet(t *testing.T) {
	c := newBranch(t, map[string]string{
		".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: command\n    command: [go, vet]\n    files: [\"**/*.go\"]\n    pass: packages\n",
		"root.go":       "package example\n",
	})
	args(t, c.plan(), ".", "./calc", "./greet", "./nodoc")
	c.run(ExitPass)
}

func TestScopeOfCheck(t *testing.T) {
	const config = "version: 1\nchecks:\n  unit:\n    kind: go\n    scope: "
	all := []string{"calc", "greet", "nodoc"}
	c := newBranch(t, map[string]string{".devflow.yaml": config + "all\n"})
	p := c.changed(map[string]string{"nodoc/extra.go": "package nodoc\n"})
	expect(t, p, all...)
	if !strings.HasPrefix(p.Reason, "scope changed: all 3 targets, by the scope of the check; ") || !slices.Equal(p.Build, []string{"./..."}) {
		t.Fatalf("%q %v", p.Reason, p.Build)
	}
	if p = c.plan(); len(p.Build) != 0 || strings.Contains(p.Reason, "scope") {
		t.Fatalf("%q %v", p.Reason, p.Build)
	}
	// Tests selects what packages does.
	expect(t, c.changed(map[string]string{".devflow.yaml": config + "tests\n", "nodoc/extra.go": "package nodoc\n"}), all...)
	git(t, c.dir, "branch", "-f", "base")
	expect(t, c.changed(map[string]string{"calc/extra.go": "package calc\n"}), "calc")
}

func TestScopeOfNodeCheck(t *testing.T) {
	c := newNodeCycle(t)
	writeAll(t, c.dir, map[string]string{".devflow.yaml": nodeConfig + "    scope: all\n"})
	commit(t, c.dir)
	git(t, c.dir, "branch", "-f", "base")
	p := c.plan("--scope", "changed", "--base", "base")
	expect(t, p, "lint", "vitest:1/2", "vitest:2/2")
	if !strings.Contains(p.Reason, "every test, by the scope of the check") {
		t.Fatal(p.Reason)
	}
}

// A command plan with an argument that is not a path of its directory is not run.
func TestCommandPlanArguments(t *testing.T) {
	c := newCommandCycle(t, "    files: [\"**/*.go\"]\n    pass: files\n", nil)
	p := c.plan()
	path := filepath.Join(c.work, "plan.json")
	for _, arg := range []string{"--fix", "./../x", "calc"} {
		p.Command.Args = []string{arg}
		if err := jsonfile.Write(path, p); err != nil {
			t.Fatal(err)
		}
		devflow(t, c.dir, ExitError, "run", "--plan", path, "--group", "1", "--out", filepath.Join(c.work, "r.json"))
	}
}
