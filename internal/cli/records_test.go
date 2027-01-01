package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/result"
)

// writeAll writes files below dir, creating their directories.
func writeAll(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, path, content)
	}
}

// cycle plans, runs and records in a work directory shared by its calls.
type cycle struct {
	t         *testing.T
	dir, work string
	runs      int
}

func newCycle(t *testing.T, files map[string]string) *cycle {
	t.Helper()
	dir := newRepo(t)
	writeAll(t, dir, files)
	commit(t, dir)
	return &cycle{t: t, dir: dir, work: t.TempDir()}
}

func (c *cycle) plan(args ...string) *plan.Plan {
	c.t.Helper()
	path := filepath.Join(c.work, "plan.json")
	devflow(c.t, c.dir, ExitPass, slices.Concat([]string{"plan", "--check", "unit", "--records", filepath.Join(c.work, "records"), "--out", path}, args)...)
	return readPlan(c.t, path)
}

// run runs the current plan and returns the targets and stdout.
func (c *cycle) run(code int) (map[string]result.Target, string) {
	c.t.Helper()
	c.runs++
	path := filepath.Join(c.results(), "1.json")
	out, _ := devflow(c.t, c.dir, code, "run", "--plan", filepath.Join(c.work, "plan.json"), "--group", "1", "--out", path)
	var f result.File
	if err := jsonfile.Read(path, &f); err != nil {
		c.t.Fatal(err)
	}
	targets := map[string]result.Target{}
	for _, target := range f.Targets {
		targets[strings.TrimPrefix(target.Name, module+"/")] = target
	}
	return targets, out
}

func (c *cycle) results() string {
	return filepath.Join(c.work, "results", strings.Repeat("r", c.runs))
}

func (c *cycle) record() {
	c.t.Helper()
	devflow(c.t, c.dir, ExitPass, "record", "--plan", filepath.Join(c.work, "plan.json"), "--results", c.results(), "--records", filepath.Join(c.work, "records"))
}

// selected lists the planned targets without the module path.
func selected(p *plan.Plan) []string {
	names := []string{}
	for _, g := range p.Groups {
		for _, t := range g.Targets {
			names = append(names, strings.TrimPrefix(t.Name, module+"/"))
		}
	}
	return names
}

func expect(t *testing.T, p *plan.Plan, want ...string) {
	t.Helper()
	if got := selected(p); !slices.Equal(got, want) {
		t.Fatalf("selected %v, want %v (%s)", got, want, p.Reason)
	}
}

func TestChangedInputs(t *testing.T) {
	c := newCycle(t, map[string]string{
		".devflow.yaml":     "version: 1\nchecks:\n  unit:\n    kind: go\n    record:\n      allow_skips: [example.com/example/calc.TestSkipped]\n",
		"base/base.go":      "package base\n\nimport _ \"embed\"\n\n//go:embed base.txt\nvar Text string\n",
		"base/base.txt":     "one\n",
		"mid/mid.go":        "package mid\n\nimport \"example.com/example/base\"\n\nvar Text = base.Text\n",
		"top/top_test.go":   "package top_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/example/mid\"\n)\n\nfunc TestTop(t *testing.T) { _ = mid.Text }\n",
		"data/data_test.go": "package data\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestData(t *testing.T) {\n\tif _, err := os.ReadFile(\"testdata/x\"); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n",
		"data/testdata/x":   "aaaa",
	})
	all := []string{"base", "calc", "data", "greet", "mid", "nodoc", "top"}
	first := c.plan()
	expect(t, first, all...)
	targets, out := c.run(ExitPass)
	for name, target := range targets {
		if target.NotRecorded != "" {
			t.Errorf("%s: %s", name, target.NotRecorded)
		}
	}
	if strings.Contains(out, "not recorded") {
		t.Fatal(out)
	}
	c.record()
	expect(t, c.plan())
	if p := c.plan(); len(p.Recorded) != len(all) || p.Reason != "0 targets selected, 7 skipped by pass records" {
		t.Fatalf("%q %v", p.Reason, p.Recorded)
	}
	expect(t, c.plan("--all"), all...)

	// Only the modification time changes.
	later := time.Now().Add(time.Hour)
	for _, name := range []string{"base/base.go", "base/base.txt", "data/testdata/x"} {
		if err := os.Chtimes(filepath.Join(c.dir, name), later, later); err != nil {
			t.Fatal(err)
		}
	}
	expect(t, c.plan())

	// An embedded file of a dependency, then one of its sources.
	writeAll(t, c.dir, map[string]string{"base/base.txt": "two\n"})
	expect(t, c.plan(), "base", "mid", "top")
	writeAll(t, c.dir, map[string]string{"base/base.txt": "one\n", "base/other.go": "package base\n"})
	expect(t, c.plan(), "base", "mid", "top")
	if err := os.Remove(filepath.Join(c.dir, "base", "other.go")); err != nil {
		t.Fatal(err)
	}

	// The same size with other content.
	writeAll(t, c.dir, map[string]string{"data/testdata/x": "bbbb"})
	expect(t, c.plan(), "data")
}

func TestFailureRemovesRecord(t *testing.T) {
	// The failure depends on a variable that the hash does not include.
	c := newCycle(t, map[string]string{
		".devflow.yaml":   "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./flaky]\n",
		"flaky/f_test.go": "package flaky\n\nimport (\n\t\"syscall\"\n\t\"testing\"\n)\n\nfunc TestFlaky(t *testing.T) {\n\tif _, ok := syscall.Getenv(\"DEVFLOW_TEST_FAIL\"); ok {\n\t\tt.Fatal(\"fails\")\n\t}\n}\n",
	})
	c.plan()
	c.run(ExitPass)
	c.record()
	expect(t, c.plan())

	t.Setenv("DEVFLOW_TEST_FAIL", "1")
	expect(t, c.plan("--all"), "flaky")
	c.run(ExitFail)
	c.record()
	expect(t, c.plan(), "flaky")
}

const reader = `package reader

import (
	"os"
	"testing"
)

func TestOutside(t *testing.T) {
	os.ReadFile("../schema/a.sql")
}
`

func TestNotRecorded(t *testing.T) {
	test := func(body string) string {
		return "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc Test(t *testing.T) {\n" + body + "\n}\n"
	}
	c := newCycle(t, map[string]string{
		".devflow.yaml":           "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./cases/...]\n",
		"schema/a.sql":            "select 1\n",
		"cases/file/p_test.go":    test(`os.ReadFile("../../schema/a.sql")`),
		"cases/env/p_test.go":     test(`os.Getenv("DEVFLOW_TEST_VALUE")`),
		"cases/list/p_test.go":    test(`os.ReadDir(".")`),
		"cases/missing/p_test.go": test(`os.Stat("absent")`),
		"cases/host/p_test.go":    test(`os.ReadFile("/etc/devflow-absent")`),
		"cases/skip/p_test.go":    test(`t.Run("sub", func(t *testing.T) { t.Skip() }); _ = os.Args`),
		"cases/temp/p_test.go":    test(`d := t.TempDir(); os.WriteFile(d+"/a", nil, 0o600); os.ReadFile(d + "/a"); os.ReadDir(d); os.Stat("p_test.go")`),
		"cases/link/p_test.go":    test(`os.ReadFile("testdata/link")`),
	})
	if err := os.MkdirAll(filepath.Join(c.dir, "cases/link/testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../../schema", filepath.Join(c.dir, "cases/link/testdata/link")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEVFLOW_TEST_VALUE", "do-not-print")
	c.plan()
	targets, out := c.run(ExitPass)
	want := map[string]string{
		"file":    "reads schema/a.sql, which is not hashed",
		"env":     "reads environment variable DEVFLOW_TEST_VALUE",
		"list":    "lists directory cases/list",
		"missing": "looks for a missing file cases/missing/absent",
		"host":    "reads a path outside the repository",
		"skip":    "skipped test Test/sub",
		"temp":    "",
		"link":    "the plan has no hash for it",
	}
	for name, reason := range want {
		if got := targets["cases/"+name].NotRecorded; got != reason {
			t.Errorf("%s: %q, want %q", name, got, reason)
		}
		if line := "not recorded: " + module + "/cases/" + name + ": " + reason + "\n"; reason != "" && !strings.Contains(out, line) {
			t.Errorf("missing line %q", line)
		}
	}
	if strings.Contains(out, "do-not-print") || strings.Contains(out, c.dir) {
		t.Fatal(out)
	}
	c.record()
	p := c.plan()
	if len(p.Recorded) != 1 || p.Recorded[0] != module+"/cases/temp" {
		t.Fatalf("recorded %v", p.Recorded)
	}
}

func TestSettings(t *testing.T) {
	c := newCycle(t, map[string]string{
		".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./reader, ./greet]\n    always: [./greet]\n" +
			"    record:\n      env: [DEVFLOW_TEST_VALUE]\n      files: [schema/*.sql]\n      tools: {tool: [cat, version.txt]}\n",
		"schema/a.sql":     "select 1\n",
		"version.txt":      "1\n",
		"reader/r_test.go": strings.Replace(reader, "os.ReadFile", "os.Getenv(\"DEVFLOW_TEST_VALUE\")\n\tos.ReadFile", 1),
	})
	t.Setenv("DEVFLOW_TEST_VALUE", "secret-value")
	p := c.plan("--input", "db=postgres:1")
	expect(t, p, "greet", "reader")
	if p.Groups[0].Targets[0].Hash != "" {
		t.Fatal("an always target has a hash")
	}
	if data, _ := os.ReadFile(filepath.Join(c.work, "plan.json")); strings.Contains(string(data), "secret-value") {
		t.Fatal("the plan holds a value")
	}
	targets, out := c.run(ExitPass)
	if got := targets["reader"].NotRecorded; got != "" {
		t.Fatal(got)
	}
	if strings.Contains(out, "secret-value") {
		t.Fatal(out)
	}
	c.record()
	expect(t, c.plan("--input", "db=postgres:1"), "greet")

	expect(t, c.plan("--input", "db=postgres:2"), "greet", "reader")
	t.Setenv("DEVFLOW_TEST_VALUE", "other")
	expect(t, c.plan("--input", "db=postgres:1"), "greet", "reader")
	t.Setenv("DEVFLOW_TEST_VALUE", "secret-value")
	for file, content := range map[string]string{"schema/a.sql": "select 2\n", "schema/b.sql": "", "version.txt": "2\n"} {
		writeAll(t, c.dir, map[string]string{file: content})
		expect(t, c.plan("--input", "db=postgres:1"), "greet", "reader")
		git(t, c.dir, "checkout", "-q", ".")
		git(t, c.dir, "clean", "-q", "-f")
		expect(t, c.plan("--input", "db=postgres:1"), "greet")
	}

	// A change after the plan: run does not record.
	expect(t, c.plan("--all", "--input", "db=postgres:1"), "greet", "reader")
	writeAll(t, c.dir, map[string]string{"schema/a.sql": "select 3\n"})
	targets, _ = c.run(ExitPass)
	if got := targets["reader"].NotRecorded; got != "its inputs differ from the plan" {
		t.Fatal(got)
	}

	devflow(t, c.dir, ExitError, "plan", "--check", "unit", "--input", "db")
	devflow(t, c.dir, ExitError, "plan", "--check", "unit", "--input", "a=1", "--input", "a=2")
	writeAll(t, c.dir, map[string]string{".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    record:\n      tools: {none: [git, no-such-command]}\n"})
	devflow(t, c.dir, ExitError, "plan", "--check", "unit")
	writeAll(t, c.dir, map[string]string{".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    always: [./absent]\n"})
	devflow(t, c.dir, ExitError, "plan", "--check", "unit")
}

func TestExecFlagOfTheUser(t *testing.T) {
	c := newCycle(t, map[string]string{
		".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./greet]\n    args: [-exec, env]\n",
	})
	c.plan()
	targets, _ := c.run(ExitPass)
	if got := targets["greet"].NotRecorded; got != "no test log" {
		t.Fatal(got)
	}
}

func TestRecordsExpire(t *testing.T) {
	c := newCycle(t, map[string]string{".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./greet]\n"})
	c.plan()
	c.run(ExitPass)
	c.record()

	passed := time.Now()
	at := func(age time.Duration) *plan.Plan {
		var out, errOut bytes.Buffer
		e := env{dir: c.dir, stdout: &out, stderr: &errOut, now: func() time.Time { return passed.Add(age) }}
		path := filepath.Join(c.work, "expiry.json")
		if code := run(e, []string{"plan", "--check", "unit", "--records", filepath.Join(c.work, "records"), "--out", path}); code != ExitPass {
			t.Fatal(errOut.String())
		}
		return readPlan(t, path)
	}
	expect(t, at(6*24*time.Hour))
	expect(t, at(7*24*time.Hour), "greet")

	// record removes expired entries.
	var out, errOut bytes.Buffer
	e := env{dir: c.dir, stdout: &out, stderr: &errOut, now: func() time.Time { return passed.Add(8 * 24 * time.Hour) }}
	empty := c.work + "/none"
	if code := run(e, []string{"record", "--plan", filepath.Join(c.work, "plan.json"), "--results", empty, "--records", filepath.Join(c.work, "records")}); code != ExitPass {
		t.Fatal(errOut.String())
	}
	var f struct {
		Version int                `json:"version"`
		Check   string             `json:"check"`
		Entries map[string]any     `json:"entries"`
		Timings map[string]float64 `json:"timings"`
	}
	if err := jsonfile.Read(filepath.Join(c.work, "records", "unit.json"), &f); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.Entries, map[string]any{}) || len(f.Timings) != 1 {
		t.Fatalf("%+v", f)
	}
}
