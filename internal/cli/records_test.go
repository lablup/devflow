package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/record"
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
	if p := c.plan(); len(p.Recorded) != len(all) || p.Reason != "0 targets selected, 7 skipped by pass records; 0 groups (estimated 0.00 min in total, target 7 min per group, at most 4 groups)" {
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

func TestTemporaryDirectory(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside")
	write(t, outside, "")
	c := newCycle(t, map[string]string{
		".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./own, ./shared]\n",
		"own/p_test.go": "package own\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"testing\"\n)\n\nfunc Test(t *testing.T) {\n" +
			"\tfmt.Println(\"temporary:\" + os.TempDir())\n\td := t.TempDir()\n\tos.ReadDir(d)\n\tf, err := os.CreateTemp(\"\", \"x\")\n" +
			"\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tos.ReadFile(f.Name())\n}\n",
		"shared/p_test.go": fmt.Sprintf("package shared\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc Test(t *testing.T) { os.ReadFile(%q) }\n", outside),
	})
	c.plan()
	targets, out := c.run(ExitPass)
	if got := targets["own"].NotRecorded; got != "" {
		t.Fatal(got)
	}
	if got := targets["shared"].NotRecorded; got != "reads a path outside the repository" {
		t.Fatal(got)
	}
	_, temp, _ := strings.Cut(out, "temporary:")
	temp, _, _ = strings.Cut(temp, "\n")
	if filepath.Dir(temp) != filepath.Clean(os.TempDir()) || !strings.HasPrefix(filepath.Base(temp), "df") {
		t.Fatalf("temporary directory %q", temp)
	}
	if _, err := os.Stat(temp); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s was not removed: %v", temp, err)
	}
}

func TestDirectoryChangedBeforeRun(t *testing.T) {
	c := newCycle(t, map[string]string{
		".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./moved]\n",
		"moved/p_test.go": "package moved\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n" +
			"\tif err := os.Chdir(\"../other\"); err != nil {\n\t\tpanic(err)\n\t}\n\tos.Exit(m.Run())\n}\n\n" +
			"func Test(t *testing.T) {\n\tif _, err := os.ReadFile(\"testdata/x\"); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n",
		"other/testdata/x": "x",
	})
	c.plan()
	targets, _ := c.run(ExitPass)
	if got, want := targets["moved"].NotRecorded, "looks for a missing file moved/testdata/x"; got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}

func TestAllowSkipsInHash(t *testing.T) {
	config := "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./calc]\n"
	c := newCycle(t, map[string]string{".devflow.yaml": config + "    record:\n      allow_skips: [example.com/example/calc.TestSkipped]\n"})
	c.plan()
	c.run(ExitPass)
	c.record()
	expect(t, c.plan())
	writeAll(t, c.dir, map[string]string{".devflow.yaml": config})
	expect(t, c.plan(), "calc")
}

func TestRecordFilesMatch(t *testing.T) {
	c := newCycle(t, map[string]string{"schema/sub/a.sql": ""})
	for _, pattern := range []string{"schema/*.sql", "schema/*", "absent"} {
		writeAll(t, c.dir, map[string]string{".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    record:\n      files: [\"" + pattern + "\"]\n"})
		_, errOut := devflow(t, c.dir, ExitError, "plan", "--check", "unit")
		if !strings.Contains(errOut, fmt.Sprintf("no files match record file pattern %q", pattern)) {
			t.Errorf("%s: %s", pattern, errOut)
		}
	}
}

func TestMissingResultRemovesRecord(t *testing.T) {
	c := newCycle(t, map[string]string{".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./greet, ./nodoc]\n"})
	c.plan()
	c.run(ExitPass)
	c.record()
	expect(t, c.plan())

	// One result is missing, then the whole directory.
	c.plan("--all")
	c.run(ExitPass)
	path := filepath.Join(c.results(), "1.json")
	var f result.File
	if err := jsonfile.Read(path, &f); err != nil {
		t.Fatal(err)
	}
	f.Targets = f.Targets[:1]
	if err := jsonfile.Write(path, f); err != nil {
		t.Fatal(err)
	}
	c.record()
	expect(t, c.plan(), "nodoc")

	c.plan("--all")
	c.runs++
	c.record()
	expect(t, c.plan(), "greet", "nodoc")
}

func TestPassedAtIsTheStartOfTheRun(t *testing.T) {
	c := newCycle(t, map[string]string{".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./greet]\n"})
	c.plan()
	records := filepath.Join(c.work, "records")
	at := func(now time.Time, args ...string) {
		var out, errOut bytes.Buffer
		e := env{dir: c.dir, stdout: &out, stderr: &errOut, now: func() time.Time { return now }}
		if code := run(e, args); code != ExitPass {
			t.Fatal(out.String(), errOut.String())
		}
	}
	started := time.Now().Add(-time.Hour).UTC()
	resultPath := filepath.Join(c.results(), "1.json")
	at(started, "run", "--plan", filepath.Join(c.work, "plan.json"), "--group", "1", "--out", resultPath)
	c.record()
	entries := func() []record.Entry {
		f, err := record.Read(records, "unit", io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Collect(maps.Values(f.Entries))
	}
	if got := entries(); len(got) != 1 || !got[0].PassedAt.Equal(started) {
		t.Fatalf("entries %+v, started %v", got, started)
	}

	// A record dated after now is ignored by plan and removed by record.
	path := filepath.Join(c.work, "earlier.json")
	at(started.Add(-time.Minute), "plan", "--check", "unit", "--records", records, "--out", path)
	earlier := readPlan(t, path)
	expect(t, earlier, "greet")
	earlier.Groups, earlier.Recorded = []plan.Group{}, []string{}
	if err := jsonfile.Write(path, earlier); err != nil {
		t.Fatal(err)
	}
	at(started.Add(-time.Minute), "record", "--plan", path, "--results", c.work+"/none", "--records", records)
	if got := entries(); len(got) != 0 {
		t.Fatalf("entries %+v", got)
	}
}

// moduleProxy is a file proxy with the versions of the module example.com/dep.
func moduleProxy(t *testing.T, versions ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, version := range versions {
		base := filepath.Join(dir, "example.com", "dep", "@v", version)
		gomod := "module example.com/dep\n\ngo 1.27.0\n"
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		for name, content := range map[string]string{"go.mod": gomod, "dep.go": "package dep\n\nconst Version = \"" + version + "\"\n"} {
			w, err := z.Create("example.com/dep@" + version + "/" + name)
			if err != nil {
				t.Fatal(err)
			}
			io.WriteString(w, content)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		writeAll(t, filepath.Dir(base), map[string]string{
			version + ".info": `{"Version":"` + version + `"}`, version + ".mod": gomod, version + ".zip": buf.String(),
		})
	}
	return "file://" + filepath.ToSlash(dir)
}

func TestWorkspaceRaisesVersion(t *testing.T) {
	t.Setenv("GOPROXY", moduleProxy(t, "v1.0.0", "v1.1.0"))
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOFLAGS", "-modcacherw")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GONOSUMDB", "")
	t.Setenv("GONOPROXY", "")
	t.Setenv("GOPRIVATE", "")
	t.Setenv("GOWORK", "")
	requires := func(module, version string) string {
		return "module example.com/" + module + "\n\ngo 1.27.0\n\nrequire example.com/dep " + version + "\n"
	}
	c := newCycle(t, map[string]string{
		".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    dir: a\n",
		"go.work":       "go 1.27.0\n\nuse (\n\t./a\n\t./b\n)\n",
		"a/go.mod":      requires("a", "v1.0.0"),
		"a/a.go":        "package a\n\nimport \"example.com/dep\"\n\nconst A = dep.Version\n",
		"b/go.mod":      requires("b", "v1.0.0"),
		"b/b.go":        "package b\n\nimport _ \"example.com/dep\"\n",
	})
	if err := os.Remove(filepath.Join(c.dir, "go.mod")); err != nil {
		t.Fatal(err)
	}
	// The sums of both versions are in the module that is not tested, so that
	// no file read for the target changes with the version.
	sums := ""
	for _, version := range []string{"v1.0.0", "v1.1.0"} {
		cmd := exec.Command("go", "mod", "download", "-json", "example.com/dep@"+version)
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), "GOWORK=off")
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		var m struct{ Sum, GoModSum string }
		if err := json.Unmarshal(out, &m); err != nil {
			t.Fatal(err)
		}
		sums += "example.com/dep " + version + " " + m.Sum + "\nexample.com/dep " + version + "/go.mod " + m.GoModSum + "\n"
	}
	writeAll(t, c.dir, map[string]string{"b/go.sum": sums})
	commit(t, c.dir)
	hash := func() string {
		p := c.plan()
		h := p.Groups[0].Targets[0].Hash
		if h == "" {
			t.Fatalf("no hash: %+v", p)
		}
		return h
	}
	before := hash()
	writeAll(t, c.dir, map[string]string{"b/go.mod": requires("b", "v1.1.0")})
	if hash() == before {
		t.Fatal("the hash ignores the version of the dependency")
	}
}

func TestQuotedGOFLAGS(t *testing.T) {
	t.Setenv("GOFLAGS", "'-tags=extra'")
	c := newCycle(t, map[string]string{
		".devflow.yaml": "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./user]\n",
		"extra/e.go":    "package extra\n\nconst E = 1\n",
		"user/u.go":     "package user\n",
		"user/x.go":     "//go:build extra\n\npackage user\n\nimport _ \"example.com/example/extra\"\n",
	})
	c.plan()
	c.run(ExitPass)
	c.record()
	expect(t, c.plan())
	writeAll(t, c.dir, map[string]string{"extra/e.go": "package extra\n\nconst E = 2\n"})
	expect(t, c.plan(), "user")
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
	expect(t, at(7*24*time.Hour), "greet")
	expect(t, at(6*24*time.Hour))

	// record removes expired entries.
	var out, errOut bytes.Buffer
	e := env{dir: c.dir, stdout: &out, stderr: &errOut, now: func() time.Time { return passed.Add(8 * 24 * time.Hour) }}
	empty := c.work + "/none"
	// The last plan has no targets, so no target lacks a result.
	if code := run(e, []string{"record", "--plan", filepath.Join(c.work, "expiry.json"), "--results", empty, "--records", filepath.Join(c.work, "records")}); code != ExitPass {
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
