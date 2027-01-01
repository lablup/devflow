package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/result"
)

const scopeConfig = `version: 1
checks:
  unit:
    kind: go
    always: [./greet]
    changed:
      files:
        - {match: [go.mod], run: [./nodoc]}
        - {match: ["**/*.md", "**/*.css"], run: none}
        - {match: ["ci/**"], run: all}
`

// newBranch makes a repository with the files, marked as the branch "base".
func newBranch(t *testing.T, files map[string]string) *cycle {
	t.Helper()
	all := map[string]string{".devflow.yaml": scopeConfig}
	for name, content := range files {
		all[name] = content
	}
	c := newCycle(t, all)
	git(t, c.dir, "branch", "base")
	return c
}

// changed commits the files on top of base, removing those without content,
// and plans the changed scope.
func (c *cycle) changed(files map[string]string) *plan.Plan {
	c.t.Helper()
	git(c.t, c.dir, "reset", "-q", "--hard", "base")
	for name, content := range files {
		if content == "" {
			if err := os.Remove(filepath.Join(c.dir, filepath.FromSlash(name))); err != nil {
				c.t.Fatal(err)
			}
			continue
		}
		writeAll(c.t, c.dir, map[string]string{name: content})
	}
	git(c.t, c.dir, "add", "-A")
	git(c.t, c.dir, "commit", "-q", "--allow-empty", "-m", "change")
	return c.plan("--scope", "changed", "--base", "base")
}

// build runs `devflow build` into the results of the current plan.
func (c *cycle) build(code int) {
	c.t.Helper()
	devflow(c.t, c.dir, code, "build", "--plan", filepath.Join(c.work, "plan.json"), "--out", filepath.Join(c.results(), "build.json"))
}

func (c *cycle) gate(code int) string {
	c.t.Helper()
	out, _ := devflow(c.t, c.dir, code, "gate", "--plan", filepath.Join(c.work, "plan.json"), "--results", c.results())
	return out
}

func TestScopeChangedPackage(t *testing.T) {
	c := newBranch(t, map[string]string{
		"emb/emb.go":        "package emb\n\nimport \"embed\"\n\n//go:embed static\nvar Static embed.FS\n",
		"emb/static/a.css":  "a\n",
		"emb/static/b.css":  "b\n",
		"emb/testdata/x.md": "x\n",
		"asm/asm.go":        "package asm\n",
		"asm/old.h":         "// old\n",
	})
	p := c.changed(map[string]string{"calc/extra.go": "package calc\n"})
	expect(t, p, "calc", "greet")
	want := "scope changed: 2 of 5 targets (1 from changed packages, 0 by rules, 1 always); " +
		"2 targets selected, 0 skipped by pass records; 1 groups"
	if !strings.HasPrefix(p.Reason, want) || !slices.Equal(p.Build, []string{"./..."}) {
		t.Fatalf("%q %v", p.Reason, p.Build)
	}
	// Embedded files and testdata come before the rules that match them.
	expect(t, c.changed(map[string]string{"emb/static/a.css": "c\n"}), "emb", "greet")
	expect(t, c.changed(map[string]string{"emb/testdata/x.md": "y\n"}), "emb", "greet")
	// Deleted files belong where they did before the change.
	expect(t, c.changed(map[string]string{"emb/static/a.css": ""}), "emb", "greet")
	expect(t, c.changed(map[string]string{"asm/old.h": ""}), "asm", "greet")
	// A rename is a deletion and an addition.
	expect(t, c.changed(map[string]string{"emb/testdata/x.md": "", "calc/testdata/x.md": "x\n"}), "calc", "emb", "greet")
	// No change, and a file of a rule that runs nothing.
	expect(t, c.changed(nil), "greet")
	expect(t, c.changed(map[string]string{"docs/a.md": "a\n"}), "greet")

	// The default scope stays as it was.
	all := c.plan()
	expect(t, all, "asm", "calc", "emb", "greet", "nodoc")
	if len(all.Build) != 0 || strings.Contains(all.Reason, "scope") {
		t.Fatalf("%q %v", all.Reason, all.Build)
	}
	devflow(t, c.dir, ExitError, "build", "--plan", filepath.Join(c.work, "plan.json"), "--out", filepath.Join(c.work, "build.json"))
}

func TestScopeRemovedPackage(t *testing.T) {
	c := newBranch(t, map[string]string{
		"lib/lib.go":          "package lib\n",
		"lib/lib_test.go":     "package lib\n",
		"lib/testdata/x":      "x\n",
		"lib/embedded.go":     "package lib\n\nimport _ \"embed\"\n\n//go:embed sql/a.sql\nvar A string\n",
		"lib/sql/a.sql":       "select 1\n",
		"user/user.go":        "package user\n\nimport _ \"example.com/example/lib\"\n",
		"unused/unused.go":    "package unused\n",
		"unused/testdata/y.x": "y\n",
	})
	p := c.changed(map[string]string{"unused/unused.go": "", "unused/testdata/y.x": ""})
	expect(t, p, "greet")
	c.run(ExitPass)
	if out := c.gate(ExitFail); !strings.Contains(out, "missing build result") {
		t.Fatal(out)
	}
	c.build(ExitPass)
	c.gate(ExitPass)
	c.record()
	// A second build result does not pass.
	data, err := os.ReadFile(filepath.Join(c.results(), "build.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(c.results(), "again.json"), string(data))
	if out := c.gate(ExitFail); !strings.Contains(out, "duplicate build results (2)") {
		t.Fatal(out)
	}

	c.runs++
	p = c.changed(map[string]string{
		"lib/lib.go": "", "lib/lib_test.go": "", "lib/testdata/x": "", "lib/embedded.go": "", "lib/sql/a.sql": "",
	})
	expect(t, p, "greet")
	c.run(ExitPass)
	c.build(ExitFail)
	if out := c.gate(ExitFail); !strings.Contains(out, "build failed") {
		t.Fatal(out)
	}
}

// A plan without groups still needs its build.
func TestScopeBuildWithoutTargets(t *testing.T) {
	c := newBranch(t, map[string]string{".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    changed:\n      files:\n        - {match: [\"**/*.md\"], run: none}\n"})
	p := c.changed(map[string]string{"a.md": "a\n"})
	expect(t, p)
	if out := c.gate(ExitFail); !strings.Contains(out, "missing build result") {
		t.Fatal(out)
	}
	c.build(ExitPass)
	c.gate(ExitPass)
	var f result.File
	if err := jsonfile.Read(filepath.Join(c.results(), "build.json"), &f); err != nil {
		t.Fatal(err)
	}
	f.Commit = "0000"
	if err := jsonfile.Write(filepath.Join(c.results(), "build.json"), f); err != nil {
		t.Fatal(err)
	}
	if out := c.gate(ExitFail); !strings.Contains(out, "missing build result") {
		t.Fatal(out)
	}
	git(t, c.dir, "commit", "-q", "--allow-empty", "-m", "next")
	c.build(ExitError)
}

func TestScopeRules(t *testing.T) {
	c := newBranch(t, map[string]string{"notes/keep": "k\n"})
	all := []string{"calc", "greet", "nodoc"}

	p := c.changed(map[string]string{"notes/n1.txt": "1\n"})
	expect(t, p, all...)
	if !strings.HasPrefix(p.Reason, `scope changed: all 3 targets, no rule for "notes/n1.txt"; `) {
		t.Fatal(p.Reason)
	}
	p = c.changed(map[string]string{"n1": "1", "n2": "2", "n3": "3", "n4": "4", "n5": "5", "calc/extra.go": "package calc\n"})
	expect(t, p, all...)
	if !strings.Contains(p.Reason, `no rule for "n1", "n2", "n3" and 2 more;`) {
		t.Fatal(p.Reason)
	}
	p = c.changed(map[string]string{"ci/deep/run.sh": "x\n"})
	expect(t, p, all...)
	if !strings.Contains(p.Reason, `by the rule for "ci/deep/run.sh"`) {
		t.Fatal(p.Reason)
	}
	// A nested module belongs to no package of this one.
	expect(t, c.changed(map[string]string{"tool/go.mod": "module tool\n", "tool/tool.go": "package tool\n"}), all...)

	gomod, err := os.ReadFile(filepath.Join(c.dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	p = c.changed(map[string]string{"go.mod": string(gomod) + "\n// changed\n"})
	expect(t, p, "greet", "nodoc")
	if !strings.Contains(p.Reason, "(0 from changed packages, 1 by rules, 1 always)") {
		t.Fatal(p.Reason)
	}

	// A rule naming no package is an error when it applies.
	writeAll(t, c.dir, map[string]string{".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    changed:\n      files: [{match: [\"**\"], run: [./absent]}]\n"})
	_, errOut := devflow(t, c.dir, ExitError, "plan", "--check", "unit", "--scope", "changed", "--base", "base")
	if !strings.Contains(errOut, "changed.files: no packages match ./absent") {
		t.Fatal(errOut)
	}
}

func TestScopePassRecords(t *testing.T) {
	c := newBranch(t, nil)
	c.changed(map[string]string{"nodoc/extra.go": "package nodoc\n"})
	c.run(ExitPass)
	c.record()
	p := c.plan("--scope", "changed", "--base", "base")
	expect(t, p, "greet")
	if !slices.Equal(p.Recorded, []string{module + "/nodoc"}) {
		t.Fatal(p.Recorded)
	}
}

func TestScopeUsesTheMergeBase(t *testing.T) {
	c := newBranch(t, nil)
	git(t, c.dir, "checkout", "-q", "-b", "other")
	writeAll(t, c.dir, map[string]string{"notes.txt": "only on base\n"})
	commit(t, c.dir)
	git(t, c.dir, "branch", "-f", "base")
	git(t, c.dir, "checkout", "-q", "-b", "feature", "HEAD~1")
	writeAll(t, c.dir, map[string]string{"calc/extra.go": "package calc\n"})
	commit(t, c.dir)
	expect(t, c.plan("--scope", "changed", "--base", "base"), "calc", "greet")
}

func TestScopeErrors(t *testing.T) {
	c := newBranch(t, nil)
	writeAll(t, c.dir, map[string]string{"calc/extra.go": "package calc\n"})
	commit(t, c.dir)
	for _, args := range [][]string{
		{"--scope", "changed"},
		{"--scope", "some"},
		{"--base", "base"},
		{"--scope", "changed", "--base", "absent"},
	} {
		devflow(t, c.dir, ExitError, append([]string{"plan", "--check", "unit"}, args...)...)
	}

	shallow := filepath.Join(t.TempDir(), "shallow")
	git(t, c.dir, "clone", "-q", "--depth", "1", "--no-single-branch", "file://"+filepath.ToSlash(c.dir), shallow)
	_, errOut := devflow(t, shallow, ExitError, "plan", "--check", "unit", "--scope", "changed", "--base", "origin/base")
	if !strings.Contains(errOut, "no merge base") {
		t.Fatal(errOut)
	}
}

// symlink adds a link below dir, creating its directory.
func symlink(t *testing.T, dir, target, name string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.FromSlash(target), path); err != nil {
		t.Fatal(err)
	}
}

func TestScopeSymbolicLinks(t *testing.T) {
	c := newBranch(t, map[string]string{
		"lnk/lnk_test.go": "package lnk\n",
		"shared/data/x":   "x\n",
		"shared/file":     "f\n",
		"shared/gen.src":  "package lnk\n",
		"shared/deep/y":   "y\n",
		"shared/doc.md":   "d\n",
	})
	// To a directory, a file outside every package, a file of another package,
	// through a second link, and a source file.
	symlink(t, c.dir, "../../shared/data", "lnk/testdata/data")
	symlink(t, c.dir, "../../shared/file", "lnk/testdata/file")
	symlink(t, c.dir, "../../calc/calc.go", "lnk/testdata/calc")
	symlink(t, c.dir, "../deep", "shared/data/deep")
	symlink(t, c.dir, "../shared/gen.src", "lnk/gen.go")
	symlink(t, c.dir, "../../shared/doc.md", "lnk/testdata/doc")
	commit(t, c.dir)
	git(t, c.dir, "branch", "-f", "base")

	// The rules apply to a file that a package only links to: without one, every
	// target runs.
	all := []string{"calc", "greet", "lnk", "nodoc"}
	for _, name := range []string{"shared/data/x", "shared/file", "shared/deep/y"} {
		expect(t, c.changed(map[string]string{name: "changed\n"}), all...)
		expect(t, c.changed(map[string]string{name: ""}), all...)
	}
	expect(t, c.changed(map[string]string{"shared/data/new": "n\n"}), all...)
	expect(t, c.changed(map[string]string{"shared/gen.src": "package lnk\n\nconst G = 1\n"}), all...)
	// With a rule, the package with the link is selected as well.
	expect(t, c.changed(map[string]string{"shared/doc.md": "e\n"}), "greet", "lnk")
	expect(t, c.changed(map[string]string{"calc/calc.go": "package calc\n"}), "calc", "greet", "lnk")
}

// A merge base that cannot be listed is not an empty one.
func TestScopeUnlistableBase(t *testing.T) {
	c := newBranch(t, map[string]string{
		".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    changed:\n      files: [{match: [\"**\"], run: none}]\n",
		"go.work":       "go 1.27.0\n\nuse .\n",
		"notes":         "n\n",
	})
	// The workspace of the checkout does not contain the copy of the base.
	dir, err := filepath.EvalSymlinks(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK", filepath.Join(dir, "go.work"))
	p := c.changed(map[string]string{"notes": ""})
	expect(t, p, "calc", "greet", "nodoc")
	if !strings.HasPrefix(p.Reason, "scope changed: all 3 targets, the packages of the merge base cannot be listed; ") {
		t.Fatal(p.Reason)
	}
}

func TestScopePackagesThatAreNotTargets(t *testing.T) {
	const config = "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./calc, ./greet, ./old/...]\n" +
		"    changed:\n      files: [{match: [\"docs/**\", \"skip/**\"], run: none}]\n"
	c := newBranch(t, map[string]string{
		".devflow.yaml": config,
		"lib/lib.go":    "package lib\n",
		"skip/skip.go":  "package skip\n",
		"old/a/a.go":    "package a\n",
		"old/b/b.go":    "package b\n",
	})
	all := []string{"calc", "greet", "old/a", "old/b"}
	p := c.changed(map[string]string{"lib/extra.go": "package lib\n"})
	expect(t, p, all...)
	if !strings.Contains(p.Reason, `no rule for "lib/extra.go"`) {
		t.Fatal(p.Reason)
	}
	// The rules apply to a package that is not a target, changed or removed.
	expect(t, c.changed(map[string]string{"skip/skip.go": "package skip\n\nconst S = 1\n"}))
	expect(t, c.changed(map[string]string{"skip/skip.go": ""}))
	p = c.changed(map[string]string{"lib/lib.go": ""})
	expect(t, p, all...)
	// A removed target selects nothing.
	expect(t, c.changed(map[string]string{"old/b/b.go": ""}))
}

func TestPlanUsesBuildTags(t *testing.T) {
	const config = "version: 1\nchecks:\n  unit:\n    kind: go\n    args: [-tags=e2e]\n"
	c := newBranch(t, map[string]string{
		".devflow.yaml": config + "    always: [./e2e]\n    changed:\n      files: [{match: [notes], run: [./tagged]}]\n",
		"e2e/e_test.go": "//go:build e2e\n\npackage e2e\n",
		"tagged/t.go":   "//go:build e2e\n\npackage tagged\n",
	})
	expect(t, c.plan(), "calc", "e2e", "greet", "nodoc", "tagged")
	expect(t, c.changed(map[string]string{"notes": "n\n"}), "e2e", "tagged")
}
