package cli

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lablup/devflow/internal/result"
)

// testsFile declares TestA, TestB and a helper; only TestA is expected to run.
func testsFile(a string) string {
	return "package t\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {" + a + "}\n\n" +
		"func TestB(t *testing.T) { t.Fatal(\"not selected\") }\n\nfunc helper() {}\n"
}

func TestScopeChangedTests(t *testing.T) {
	// The -run flags of the check would run nothing.
	const config = "version: 1\nchecks:\n  unit:\n    kind: go\n    scope: tests\n" +
		"    args: [-run, Nothing, -args, -test.run=Nothing]\n    always: [./greet]\n"
	c := newBranch(t, map[string]string{
		".devflow.yaml": config,
		"t/t.go":        "package t\n",
		"t/a_test.go":   testsFile(""),
		"t/m_test.go": "package t\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" +
			"func TestMain(m *testing.M) { os.Exit(m.Run()) }\n\nfunc TestMoved(t *testing.T) {}\n",
	})

	// Code that is not a test selects nothing, and nothing is built.
	p := c.changed(map[string]string{"t/t.go": "package t\n\nconst C = 1\n"})
	expect(t, p)
	if len(p.Build) != 0 {
		t.Fatal(p.Build)
	}
	c.gate(ExitPass)

	// One changed test, and one moved unchanged to another file.
	p = c.changed(map[string]string{
		"t/a_test.go": testsFile(" t.Log(\"ran A\") "),
		"t/m_test.go": "package t\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) { os.Exit(m.Run()) }\n",
		"t/n_test.go": "package t\n\nimport \"testing\"\n\nfunc TestMoved(t *testing.T) {}\n",
	})
	expect(t, p, "t")
	if target := p.Groups[0].Targets[0]; !slices.Equal(target.Tests, []string{"TestA"}) || target.Hash != "" {
		t.Fatalf("%+v", target)
	}
	targets, _ := c.run(ExitPass)
	if got := targets["t"]; got.Result != result.Pass || got.NotRecorded == "" {
		t.Fatalf("%+v", got)
	}
	c.gate(ExitPass)
	c.record()

	// The package is not skipped by the record of some of its tests.
	writeAll(t, c.dir, map[string]string{".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./t]\n"})
	p = c.plan("--scope", "changed", "--base", "base")
	expect(t, p, "t")
	if len(p.Recorded) != 0 || p.Groups[0].Targets[0].EstimateSeconds != 0 {
		t.Fatalf("%v %+v", p.Recorded, p.Groups)
	}
}

// Examples run only with expected output, and build tags decide the files.
func TestScopeChangedTestKinds(t *testing.T) {
	c := newBranch(t, map[string]string{
		".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    scope: tests\n",
	})
	p := c.changed(map[string]string{
		"k/k_test.go": "package k_test\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n)\n\nfunc FuzzF(f *testing.F) {}\n\n" +
			"func ExampleRun() {\n\tfmt.Println(1)\n\t// Output: 1\n}\n\nfunc ExampleCompiled() {}\n\nfunc Testable(t *testing.T) {}\n",
		"k/tagged_test.go": "//go:build e2e\n\npackage k_test\n\nimport \"testing\"\n\nfunc TestTagged(t *testing.T) {}\n",
	})
	expect(t, p, "k")
	if got := p.Groups[0].Targets[0].Tests; !slices.Equal(got, []string{"ExampleRun", "FuzzF"}) {
		t.Fatal(got)
	}
}

func TestNodeScopeChangedTests(t *testing.T) {
	c := newNodeCycle(t)
	writeAll(t, c.dir, map[string]string{
		".devflow.yaml":      strings.Replace(nodeConfig, "dir: web\n", "dir: web\n    scope: tests\n", 1),
		"web/src/a.test.tsx": "export {};\n",
	})
	commit(t, c.dir)
	git(t, c.dir, "branch", "-f", "base")

	p := c.changed(map[string]string{"web/src/a.ts": "export const a = 1;\n"})
	expect(t, p, "lint")

	p = c.changed(map[string]string{
		"web/src/a.test.ts":        "export {};\n",
		"web/src/a.css":            "a {}\n",
		"web/plugin/package.json":  "{}\n",
		"web/plugin/src/b.spec.ts": "export {};\n",
	})
	expect(t, p, "lint", "vitest")
	if !slices.Equal(p.Node.Vitest.Files, []string{"web/src/a.test.ts"}) {
		t.Fatal(p.Node.Vitest.Files)
	}
	write(t, filepath.Join(c.dir, "web", "report.json"), `{"success":true,"testResults":[]}`)
	c.runAll([]string{"1", "2"})
	root, err := filepath.EvalSymlinks(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	want := "run " + filepath.Join(root, "web", "src", "a.test.ts") + " --passWithNoTests --exclude=src/a.test.tsx --reporter=default"
	if args := c.vitestArgs(); !strings.HasPrefix(args, want) {
		t.Fatal(args)
	}
	c.gate(ExitPass)
}

func TestScopeChangedTestsBelowTheRoot(t *testing.T) {
	test := func(body string) string {
		return "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {" + body + "}\n\nfunc TestB(t *testing.T) {}\n"
	}
	c := newBranch(t, map[string]string{
		".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    dir: m\n    scope: tests\n",
		"m/go.mod":      "module example.com/example/m\n\ngo 1.27.0\n",
		"m/p/p_test.go": test(""),
	})
	p := c.changed(map[string]string{"m/p/p_test.go": test(" t.Log(1) ")})
	expect(t, p, "m/p")
	if got := p.Groups[0].Targets[0].Tests; !slices.Equal(got, []string{"TestA"}) {
		t.Fatal(got)
	}
	c.run(ExitPass)
	c.gate(ExitPass)
}
