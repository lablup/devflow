// Package gate decides whether the results satisfy a plan.
package gate

import (
	"fmt"
	"strings"

	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/result"
)

// Check returns every reason the results do not satisfy the plan. It passes
// only if each planned target has exactly one pass result, and a plan with a
// build has exactly one pass build result.
func Check(p *plan.Plan, files []result.Named) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}

	planned := map[string]bool{}
	for _, g := range p.Groups {
		for _, t := range g.Targets {
			planned[t.Name] = true
		}
	}

	seen := map[string]int{}
	builds := 0
	for _, f := range files {
		if f.Check != p.Check {
			add("result %s is for check %q, not %q", f.Path, f.Check, p.Check)
			continue
		}
		if f.Commit != p.Commit {
			add("result %s is for commit %s, not %s", f.Path, f.Commit, p.Commit)
			continue
		}
		if f.Build != "" {
			builds++
			if f.Build != result.Pass {
				add("build failed")
			}
		}
		if f.Error != "" {
			add("result %s: group %q failed: %s", f.Path, f.Group, f.Error)
		}
		for _, t := range f.Targets {
			if !planned[t.Name] {
				add("target not in the plan: %s", t.Name)
				continue
			}
			seen[t.Name]++
			if t.Result != result.Pass || len(t.FailedTests) > 0 {
				if len(t.FailedTests) > 0 {
					add("failed target: %s (tests: %s)", t.Name, strings.Join(t.FailedTests, ", "))
				} else {
					add("failed target: %s", t.Name)
				}
			}
		}
	}

	switch {
	case len(p.Build) == 0:
		if builds > 0 {
			add("build result for a plan without a build")
		}
	case builds == 0:
		add("missing build result")
	case builds > 1:
		add("duplicate build results (%d)", builds)
	}

	for _, g := range p.Groups {
		for _, t := range g.Targets {
			switch n := seen[t.Name]; {
			case n == 0:
				add("missing result: %s", t.Name)
			case n > 1:
				add("duplicate results: %s (%d)", t.Name, n)
			}
		}
	}
	return problems
}
