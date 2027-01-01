package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/result"
)

const nodeConfig = `version: 1
checks:
  unit:
    kind: node
    dir: web
    commands:
      lint: [sh, -c, "test ! -e lint-error"]
    vitest:
      args: [--silent]
      shards: 2
`

// fakeVitest stands in for Vitest: it logs its arguments, writes report.json of
// the package as the JSON report and exits with the code in exit-code.
const fakeVitest = `#!/bin/sh
echo "$@" >> args.log
for a in "$@"; do
  case "$a" in --outputFile.json=*) [ -e report.json ] && cp report.json "${a#*=}" ;; esac
done
exit "$(cat exit-code 2>/dev/null || echo 0)"
`

const passingReport = `{"success":true,"testResults":[{"name":"x.test.ts","status":"passed",
"assertionResults":[{"fullName":"a","status":"passed"},{"fullName":"b","status":"skipped"}]}]}`

// newNodeCycle makes a repository with a node package and a fake Vitest, which
// is not committed.
func newNodeCycle(t *testing.T) *cycle {
	t.Helper()
	c := newBranch(t, map[string]string{
		".devflow.yaml":       nodeConfig,
		".gitignore":          "node_modules\nargs.log\nreport.json\nexit-code\nlint-error\n",
		"web/package.json":    "{}\n",
		"web/vite.config.ts":  "import './build/plugin';\n",
		"web/build/plugin.ts": "export {};\n",
		"web/src/a.ts":        "export {};\n",
	})
	writeAll(t, c.dir, map[string]string{"web/node_modules/.bin/vitest": fakeVitest, "web/report.json": passingReport})
	if err := os.Chmod(filepath.Join(c.dir, "web", "node_modules", ".bin", "vitest"), 0o755); err != nil {
		t.Fatal(err)
	}
	return c
}

// runAll runs every group of the current plan and returns the targets.
func (c *cycle) runAll(groups []string) map[string]result.Target {
	c.t.Helper()
	c.runs++
	targets := map[string]result.Target{}
	for _, g := range groups {
		path := filepath.Join(c.results(), g+".json")
		var out strings.Builder
		var errOut strings.Builder
		if Run(c.dir, []string{"run", "--plan", filepath.Join(c.work, "plan.json"), "--group", g, "--out", path}, &out, &errOut) == ExitError {
			c.t.Fatal(errOut.String())
		}
		var f result.File
		if err := jsonfile.Read(path, &f); err != nil {
			c.t.Fatal(err)
		}
		for _, target := range f.Targets {
			targets[target.Name] = target
		}
	}
	return targets
}

func (c *cycle) vitestArgs() string {
	c.t.Helper()
	data, err := os.ReadFile(filepath.Join(c.dir, "web", "args.log"))
	if err != nil {
		c.t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(c.dir, "web", "args.log")); err != nil {
		c.t.Fatal(err)
	}
	return string(data)
}

func TestNodeEveryTest(t *testing.T) {
	c := newNodeCycle(t)
	p := c.plan()
	expect(t, p, "lint", "vitest:1/2", "vitest:2/2")
	if len(p.Groups) != 3 || p.Groups[2].Name != "3" || p.Groups[0].Targets[0].Hash != "" {
		t.Fatalf("%+v", p.Groups)
	}
	targets := c.runAll([]string{"1", "2", "3"})
	if v := targets["vitest:2/2"]; v.Result != result.Pass || *v.Tests != 1 || !slices.Equal(v.SkippedTests, []string{"x.test.ts > b"}) {
		t.Fatalf("%+v", v)
	}
	if args := c.vitestArgs(); !strings.Contains(args, "run --shard=1/2 --reporter=default --reporter=json") ||
		!strings.Contains(args, "--shard=2/2") || !strings.Contains(args, "--silent") {
		t.Fatal(args)
	}
	c.gate(ExitPass)
	c.record()
}

func TestNodeFailures(t *testing.T) {
	c := newNodeCycle(t)
	c.plan()
	for name, tc := range map[string]struct {
		report, code, want string
	}{
		"failed test":      {`{"success":false,"testResults":[{"name":"x.test.ts","status":"failed","assertionResults":[{"fullName":"adds","status":"failed"}]}]}`, "1", "x.test.ts > adds"},
		"collection error": {`{"success":false,"testResults":[{"name":"bad.test.ts","status":"failed","assertionResults":[]}]}`, "1", "(tests: bad.test.ts)"},
		"unhandled error":  {passingReport, "1", "failed target: vitest:1/2"},
		"no test":          {`{"success":true,"testResults":[]}`, "0", "failed target: vitest:1/2"},
		"no report":        {"", "0", "failed target: vitest:1/2"},
	} {
		t.Run(name, func(t *testing.T) {
			c.t = t
			writeAll(t, c.dir, map[string]string{"web/report.json": tc.report, "web/exit-code": tc.code, "web/lint-error": ""})
			c.runAll([]string{"1", "2", "3"})
			out := c.gate(ExitFail)
			if !strings.Contains(out, "failed target: lint") || !strings.Contains(out, tc.want) {
				t.Fatal(out)
			}
		})
	}
}

func TestNodeScope(t *testing.T) {
	c := newNodeCycle(t)
	p := c.changed(map[string]string{"web/src/a.ts": "export const a = 1;\n"})
	expect(t, p, "lint", "vitest")
	if !slices.Equal(p.Node.Vitest.Related, []string{"web/src/a.ts"}) {
		t.Fatal(p.Node.Vitest.Related)
	}
	// Finding no related test is a pass.
	write(t, filepath.Join(c.dir, "web", "report.json"), `{"success":true,"testResults":[]}`)
	c.runAll([]string{"1", "2"})
	root, err := filepath.EvalSymlinks(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	if args, want := c.vitestArgs(), "related "+filepath.Join(root, "web", "src", "a.ts")+" --run --passWithNoTests"; !strings.HasPrefix(args, want) {
		t.Fatal(args)
	}
	c.gate(ExitPass)

	every := []string{"lint", "vitest:1/2", "vitest:2/2"}
	for name, content := range map[string]string{
		"pnpm-lock.yaml":      "lockfileVersion: 9\n",
		"web/build/plugin.ts": "export const p = 1;\n",
		"web/src/a.ts":        "",
		"web/src/a.css":       "a {}\n",
	} {
		p = c.changed(map[string]string{name: content})
		expect(t, p, every...)
		if !strings.Contains(p.Reason, `every test, for "`+name+`"`) {
			t.Fatal(p.Reason)
		}
	}
	p = c.changed(nil)
	expect(t, p, "lint")
}
