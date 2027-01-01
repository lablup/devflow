package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/record"
	"github.com/lablup/devflow/internal/result"
)

const module = "example.com/example"

// TestMain lets the test binary stand in for devflow as the `go test -exec`
// wrapper.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == testExec {
		os.Exit(Run(".", os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// newRepo copies the example module into a new git repository.
func newRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "test")
		t.Setenv("GIT_"+who+"_EMAIL", "test@example.com")
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../testdata/example")); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q")
	commit(t, dir)
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commit(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "test")
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// devflow runs a command and verifies its exit code.
func devflow(t *testing.T, dir string, code int, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	if got := Run(dir, args, &out, &errOut); got != code {
		t.Fatalf("devflow %v: exit %d, want %d\n%s%s", args, got, code, out.String(), errOut.String())
	}
	return out.String(), errOut.String()
}

func readPlan(t *testing.T, path string) *plan.Plan {
	t.Helper()
	p, err := plan.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlanRunGateRecord(t *testing.T) {
	dir := newRepo(t)
	work := t.TempDir()
	planPath, results := filepath.Join(work, "plan.json"), filepath.Join(work, "results")
	devflow(t, dir, ExitPass, "plan", "--check", "unit", "--out", planPath)

	p := readPlan(t, planPath)
	var names []string
	if len(p.Groups) != 1 {
		t.Fatalf("groups: %+v", p.Groups)
	}
	for _, target := range p.Groups[0].Targets {
		names = append(names, target.Name)
	}
	want := []string{module + "/calc", module + "/greet", module + "/nodoc"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("targets: %v", names)
	}
	if data, _ := os.ReadFile(planPath); !strings.Contains(string(data), `"recorded": []`) {
		t.Fatalf("recorded is not an empty list:\n%s", data)
	}

	out, _ := devflow(t, dir, ExitFail, "gate", "--plan", planPath, "--results", results)
	if !strings.Contains(out, "missing result: "+module+"/calc") {
		t.Fatal(out)
	}

	resultPath := filepath.Join(results, "1.json")
	devflow(t, dir, ExitPass, "run", "--plan", planPath, "--group", p.Groups[0].Name, "--out", resultPath)
	var f result.File
	if err := jsonfile.Read(resultPath, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Targets) != 3 || !reflect.DeepEqual(f.Targets[0].SkippedTests, []string{"TestSkipped"}) || f.Targets[2].Result != result.Pass {
		t.Fatalf("results: %+v", f.Targets)
	}
	devflow(t, dir, ExitPass, "gate", "--plan", planPath, "--results", results)

	// One target's result removed: gate names it.
	partial := f
	partial.Targets = f.Targets[:2]
	if err := jsonfile.Write(resultPath, partial); err != nil {
		t.Fatal(err)
	}
	out, _ = devflow(t, dir, ExitFail, "gate", "--plan", planPath, "--results", results)
	if !strings.Contains(out, "missing result: "+module+"/nodoc") || strings.Contains(out, "missing result: "+module+"/calc") {
		t.Fatal(out)
	}
	if err := jsonfile.Write(resultPath, f); err != nil {
		t.Fatal(err)
	}

	records := filepath.Join(work, "records")
	devflow(t, dir, ExitPass, "record", "--plan", planPath, "--results", results, "--records", records)
	// calc has a skipped test that is not allowed.
	r, err := record.Read(records, "unit", io.Discard)
	if err != nil || len(r.Entries) != 2 || len(r.Timings) != 3 {
		t.Fatalf("record: %+v, %v", r, err)
	}
	devflow(t, dir, ExitPass, "plan", "--check", "unit", "--records", records, "--all")
	write(t, record.Path(records, "unit"), "{}")
	_, errOut := devflow(t, dir, ExitPass, "plan", "--check", "unit", "--records", records)
	if !strings.Contains(errOut, "ignoring the unit record") {
		t.Fatal(errOut)
	}

	// Duplicate, unplanned and foreign results.
	extra := f
	extra.Targets = []result.Target{f.Targets[0], {Name: module + "/other", Result: result.Pass}}
	if err := jsonfile.Write(filepath.Join(results, "2", "extra.json"), extra); err != nil {
		t.Fatal(err)
	}
	f.Commit = "0000"
	if err := jsonfile.Write(filepath.Join(results, "3.json"), f); err != nil {
		t.Fatal(err)
	}
	out, _ = devflow(t, dir, ExitFail, "gate", "--plan", planPath, "--results", results)
	for _, want := range []string{"duplicate results: " + module + "/calc", "not in the plan: " + module + "/other", "is for commit 0000"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestSeveralGroups(t *testing.T) {
	dir := newRepo(t)
	work := t.TempDir()
	planPath, results := filepath.Join(work, "plan.json"), filepath.Join(work, "results")
	records := filepath.Join(work, "records")
	calc, greet, nodoc := module+"/calc", module+"/greet", module+"/nodoc"
	// nodoc has no record: it gets the median of the other two.
	err := record.Write(records, &record.File{
		Version: record.Version, Check: "unit",
		Timings: map[string]float64{calc: 900, greet: 300},
	})
	if err != nil {
		t.Fatal(err)
	}
	devflow(t, dir, ExitPass, "plan", "--check", "unit", "--records", records, "--all", "--out", planPath)
	p := readPlan(t, planPath)
	// 1800 seconds at 420 per group are 5 groups, limited by the 3 targets.
	var got []string
	for _, g := range p.Groups {
		for _, target := range g.Targets {
			got = append(got, fmt.Sprintf("%s %s %g", g.Name, target.Name, target.EstimateSeconds))
		}
	}
	want := []string{"1 " + calc + " 900", "2 " + nodoc + " 600", "3 " + greet + " 300"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("groups: %v (%s)", got, p.Reason)
	}
	const reason = "3 targets selected by --all, 0 skipped by pass records; " +
		"3 groups (estimated 30.00 min in total, target 7 min per group, at most 4 groups)"
	if p.Reason != reason {
		t.Fatal(p.Reason)
	}

	for _, g := range p.Groups {
		out, _ := devflow(t, dir, ExitFail, "gate", "--plan", planPath, "--results", results)
		if !strings.Contains(out, "missing result: "+g.Targets[0].Name) {
			t.Fatal(out)
		}
		devflow(t, dir, ExitPass, "run", "--plan", planPath, "--group", g.Name,
			"--out", filepath.Join(results, g.Name+".json"))
	}
	devflow(t, dir, ExitPass, "gate", "--plan", planPath, "--results", results)

	devflow(t, dir, ExitPass, "record", "--plan", planPath, "--results", results, "--records", records)
	// calc has a skipped test that is not allowed, so it is not recorded.
	r, err := record.Read(records, "unit", io.Discard)
	if err != nil || len(r.Entries) != 2 || len(r.Timings) != 3 {
		t.Fatalf("record: %+v, %v", r, err)
	}
	devflow(t, dir, ExitPass, "plan", "--check", "unit", "--records", records, "--out", planPath)
	if p = readPlan(t, planPath); len(p.Groups) != 1 || len(p.Groups[0].Targets) != 1 || p.Groups[0].Targets[0].Name != calc {
		t.Fatalf("groups: %+v (%s)", p.Groups, p.Reason)
	}
}

func TestFailures(t *testing.T) {
	dir := newRepo(t)
	write(t, filepath.Join(dir, "greet", "greet.go"), "package greet\n\nfunc Hello() string { return \"bye\" }\n")
	write(t, filepath.Join(dir, "nodoc", "nodoc.go"), "package nodoc\n\nconst One int = \"x\"\n")
	if err := os.Mkdir(filepath.Join(dir, "missingdep"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "missingdep", "a.go"), "package missingdep\n\nimport _ \"example.com/example/absent\"\n")
	commit(t, dir)

	work := t.TempDir()
	planPath, results := filepath.Join(work, "plan.json"), filepath.Join(work, "results")
	devflow(t, dir, ExitPass, "plan", "--check", "unit", "--out", planPath)
	devflow(t, dir, ExitFail, "run", "--plan", planPath, "--group", "1", "--out", filepath.Join(results, "1.json"))

	out, _ := devflow(t, dir, ExitFail, "gate", "--plan", planPath, "--results", results)
	for _, want := range []string{
		"failed target: " + module + "/greet (tests: TestHello)",
		"failed target: " + module + "/nodoc",
		"failed target: " + module + "/missingdep",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestConfigRef(t *testing.T) {
	dir := newRepo(t)
	git(t, dir, "branch", "base")
	config := filepath.Join(dir, ".devflow.yaml")
	write(t, config, "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./calc]\n")

	out, _ := devflow(t, dir, ExitPass, "plan", "--check", "unit")
	if strings.Contains(out, "/greet") {
		t.Fatal(out)
	}
	out, _ = devflow(t, dir, ExitPass, "plan", "--check", "unit", "--config-ref", "base")
	if !strings.Contains(out, "/greet") {
		t.Fatal(out)
	}
	devflow(t, dir, ExitError, "plan", "--check", "unit", "--config-ref", "absent")
	devflow(t, dir, ExitError, "plan", "--check", "unit", "--config-ref", "")

	git(t, dir, "rm", "-q", "--cached", ".devflow.yaml")
	git(t, dir, "commit", "-q", "-m", "remove")
	out, errOut := devflow(t, dir, ExitPass, "plan", "--check", "unit", "--config-ref", "HEAD")
	if strings.Contains(out, "/greet") || !strings.Contains(errOut, "using the working tree file") {
		t.Fatal(out, errOut)
	}
}

func TestRunUsesPlanSettings(t *testing.T) {
	dir := newRepo(t)
	config := filepath.Join(dir, ".devflow.yaml")
	write(t, config, "version: 1\nchecks:\n  unit:\n    kind: go\n    args: [-run, TestSkipped]\n")
	commit(t, dir)
	git(t, dir, "branch", "base")
	write(t, config, "version: 1\nchecks:\n  unit:\n    kind: go\n    args: [-run, NoSuchTest]\n")

	work := t.TempDir()
	planPath, resultPath := filepath.Join(work, "plan.json"), filepath.Join(work, "1.json")
	devflow(t, dir, ExitPass, "plan", "--check", "unit", "--config-ref", "base", "--out", planPath)
	devflow(t, dir, ExitPass, "run", "--plan", planPath, "--group", "1", "--out", resultPath)
	var f result.File
	if err := jsonfile.Read(resultPath, &f); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.Targets[0].SkippedTests, []string{"TestSkipped"}) {
		t.Fatalf("the plan's args were not used: %+v", f.Targets)
	}
	devflow(t, dir, ExitError, "run", "--plan", planPath, "--group", "1", "--out", resultPath, "--config-ref", "base")

	p := readPlan(t, planPath)
	for _, change := range []func(*plan.Plan){
		func(p *plan.Plan) { p.Kind = "node" },
		func(p *plan.Plan) { p.Dir = "../outside" },
		func(p *plan.Plan) { p.Args = nil },
	} {
		bad := *p
		change(&bad)
		if err := jsonfile.Write(planPath, bad); err != nil {
			t.Fatal(err)
		}
		devflow(t, dir, ExitError, "run", "--plan", planPath, "--group", "1", "--out", resultPath)
	}
}

func TestFailureOutsideTargets(t *testing.T) {
	dir := newRepo(t)
	if err := os.Mkdir(filepath.Join(dir, "extra"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "extra", "extra_test.go"), "package extra\n\nimport \"testing\"\n\nfunc TestExtra(t *testing.T) { t.Fatal(\"fails\") }\n")
	write(t, filepath.Join(dir, ".devflow.yaml"), "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./calc]\n    args: [./extra]\n")

	work := t.TempDir()
	planPath, results := filepath.Join(work, "plan.json"), filepath.Join(work, "results")
	devflow(t, dir, ExitPass, "plan", "--check", "unit", "--out", planPath)
	devflow(t, dir, ExitFail, "run", "--plan", planPath, "--group", "1", "--out", filepath.Join(results, "1.json"))
	out, _ := devflow(t, dir, ExitFail, "gate", "--plan", planPath, "--results", results)
	for _, want := range []string{`group "1" failed`, module + "/extra"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestEveryPatternMatches(t *testing.T) {
	dir := newRepo(t)
	if err := os.Mkdir(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "docs", "a.md"), "docs\n")
	config := filepath.Join(dir, ".devflow.yaml")
	packages := func(list string) {
		write(t, config, "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: ["+list+"]\n")
	}
	for _, pattern := range []string{"./docs", "./docs/...", "./absent"} {
		packages("./calc, " + pattern)
		_, errOut := devflow(t, dir, ExitError, "plan", "--check", "unit")
		if !strings.Contains(errOut, "no packages match "+pattern) {
			t.Errorf("%s: %s", pattern, errOut)
		}
	}
	packages("./calc/, ./greet/..., " + module + "/nodoc, ./calc")
	devflow(t, dir, ExitPass, "plan", "--check", "unit")
}

func TestInputErrors(t *testing.T) {
	dir := newRepo(t)
	devflow(t, dir, ExitError)
	devflow(t, dir, ExitError, "nope")
	devflow(t, dir, ExitError, "plan")
	devflow(t, dir, ExitError, "plan", "--check", "absent")
	devflow(t, dir, ExitPass, "plan", "-h")

	config := filepath.Join(dir, ".devflow.yaml")
	write(t, config, "version: 1\nunknown: true\n")
	_, errOut := devflow(t, dir, ExitError, "plan", "--check", "unit")
	if !strings.HasPrefix(errOut, `.devflow.yaml:2:1: configuration: unknown key "unknown"`) {
		t.Fatal(errOut)
	}

	write(t, config, "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./absent]\n")
	devflow(t, dir, ExitError, "plan", "--check", "unit")

	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "outside")); err != nil {
		t.Fatal(err)
	}
	write(t, config, "version: 1\nchecks:\n  unit:\n    kind: go\n    dir: outside\n")
	_, errOut = devflow(t, dir, ExitError, "plan", "--check", "unit")
	if !strings.Contains(errOut, "outside the repository") {
		t.Fatal(errOut)
	}
}
