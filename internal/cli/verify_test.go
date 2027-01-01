package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// verifyConfig has two default command checks and one that is not. Each logs
// its name, and fails while the file <name>-error exists.
const verifyConfig = `version: 1
repo:
  merge_bases: [main]
checks:
  alpha:
    kind: command
    default: true
    command: [sh, -c, 'echo alpha >> ran.log; test ! -e alpha-error']
    files: ["**/*.go"]
    pass: none
  beta:
    kind: command
    default: true
    command: [sh, -c, 'echo beta >> ran.log; test ! -e beta-error']
    files: ["**/*.go"]
    pass: none
  extra:
    kind: command
    command: [sh, -c, 'echo extra >> ran.log']
    files: ["**/*.go"]
    pass: none
  broken:
    kind: go
    always: [./absent]
`

// newVerifyRepo commits a changed Go file on top of the branch "base".
func newVerifyRepo(t *testing.T, config string) string {
	t.Helper()
	c := newBranch(t, map[string]string{".devflow.yaml": config, ".gitignore": "ran.log\n*-error\n"})
	writeAll(t, c.dir, map[string]string{"calc/extra.go": "package calc\n"})
	commit(t, c.dir)
	return c.dir
}

// ran returns the names the checks logged since the last call.
func ran(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "ran.log")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(data)), " ")
}

func TestVerifyDefaultChecks(t *testing.T) {
	dir := newVerifyRepo(t, verifyConfig)
	out, errOut := devflow(t, dir, ExitPass, "verify", "--base", "base")
	if got := ran(t, dir); got != "alpha beta" {
		t.Fatalf("ran %q", got)
	}
	for _, want := range []string{"== alpha\nchanged files: ", "== results\nalpha: passed\nbeta: passed\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(errOut, "uncommitted") {
		t.Fatal(errOut)
	}

	// A failure does not stop the other checks.
	write(t, filepath.Join(dir, "alpha-error"), "")
	out, _ = devflow(t, dir, ExitFail, "verify", "--base", "base")
	if got := ran(t, dir); got != "alpha beta" || !strings.Contains(out, "alpha: failed\nbeta: passed\n") {
		t.Fatalf("ran %q\n%s", got, out)
	}
}

func TestVerifyNamedChecks(t *testing.T) {
	dir := newVerifyRepo(t, verifyConfig)
	devflow(t, dir, ExitPass, "verify", "--base", "base", "extra", "extra")
	if got := ran(t, dir); got != "extra" {
		t.Fatalf("ran %q", got)
	}

	// An unknown name stops everything before it runs.
	_, errOut := devflow(t, dir, ExitError, "verify", "--base", "base", "alpha", "absent")
	if got := ran(t, dir); got != "" || !strings.Contains(errOut, `check "absent" is not defined`) {
		t.Fatalf("ran %q\n%s", got, errOut)
	}

	// An error does not stop the other checks and outweighs a failure.
	write(t, filepath.Join(dir, "alpha-error"), "")
	out, errOut := devflow(t, dir, ExitError, "verify", "--base", "base", "alpha", "broken", "beta")
	if got := ran(t, dir); got != "alpha beta" || !strings.Contains(out, "alpha: failed\nbroken: error\nbeta: passed\n") {
		t.Fatalf("ran %q\n%s%s", got, out, errOut)
	}
	if !strings.Contains(errOut, "devflow verify: broken: always: ") {
		t.Fatal(errOut)
	}
}

func TestVerifyBase(t *testing.T) {
	dir := newVerifyRepo(t, verifyConfig)
	// The default is the remote branch of the only merge base.
	git(t, dir, "update-ref", "refs/remotes/origin/main", "base")
	write(t, filepath.Join(dir, "untracked"), "")
	_, errOut := devflow(t, dir, ExitPass, "verify")
	if got := ran(t, dir); got != "alpha beta" || strings.Count(errOut, "uncommitted changes are not considered") != 1 {
		t.Fatalf("ran %q\n%s", got, errOut)
	}

	for _, bases := range []string{"[]", "[main, release]"} {
		writeAll(t, dir, map[string]string{".devflow.yaml": strings.Replace(verifyConfig, "[main]", bases, 1)})
		_, errOut = devflow(t, dir, ExitError, "verify")
		if got := ran(t, dir); got != "" || !strings.Contains(errOut, "--base is required") {
			t.Fatalf("ran %q\n%s", got, errOut)
		}
	}
}

func TestVerifyGoCheck(t *testing.T) {
	dir := newVerifyRepo(t, "version: 1\nchecks:\n  unit:\n    kind: go\n")
	out, _ := devflow(t, dir, ExitPass, "verify", "--base", "base")
	for _, want := range []string{"scope changed: 1 of 3 targets", "gate passed: unit", "unit: passed"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	// A package that does not compile fails the run and the build.
	writeAll(t, dir, map[string]string{"calc/extra.go": "package calc\n\nvar x int = \"\"\n"})
	commit(t, dir)
	out, _ = devflow(t, dir, ExitFail, "verify", "--base", "base")
	if !strings.Contains(out, "build failed") || !strings.Contains(out, "unit: failed") {
		t.Fatal(out)
	}
}
