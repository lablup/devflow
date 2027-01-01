package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/lablup/devflow/internal/gitrepo"
	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/node"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/result"
	"github.com/lablup/devflow/internal/scope"
)

// nodePlan makes the plan of a node check: one group of every command, then one
// group per Vitest shard. An empty base runs every test.
func nodePlan(repo repository, dir, check, base string, inputs map[string]string) (plan.Plan, error) {
	p := plan.Plan{
		Version: plan.Version,
		Check:   check,
		Commit:  repo.commit,
		Kind:    repo.check.Kind,
		Dir:     repo.check.Dir,
		Args:    []string{},
		Build:   []string{},
		Record: plan.Record{
			Env: []string{}, Files: []string{}, Tools: map[string][]string{}, AllowSkips: []string{}, Inputs: inputs,
		},
		Groups:   []plan.Group{},
		Recorded: []string{},
		Node:     &plan.Node{Commands: repo.check.Commands},
	}
	add := func(names ...string) {
		g := plan.Group{Name: strconv.Itoa(len(p.Groups) + 1)}
		for _, name := range names {
			g.Targets = append(g.Targets, plan.Target{Name: name})
		}
		p.Groups = append(p.Groups, g)
	}
	if len(repo.check.Commands) > 0 {
		add(slices.Sorted(maps.Keys(repo.check.Commands))...)
	}
	why := "no Vitest"
	if v := repo.check.Vitest; v != nil {
		vitest := &plan.Vitest{Args: v.Args, Shards: v.Shards, Related: []string{}}
		p.Node.Vitest = vitest
		run := true
		why = "every test"
		if base != "" {
			r, err := nodeChanges(repo, dir, base)
			if err != nil {
				return p, err
			}
			switch {
			case len(r.All) > 0:
				why = "every test, for " + listed(r.All)
			case len(r.Related) > 0:
				vitest.Shards, vitest.Related = 1, r.Related
				why = fmt.Sprintf("related tests only, changed sources: %d", len(r.Related))
			default:
				run, why = false, "no source changed, no test"
			}
		}
		if run {
			for i := range vitest.Shards {
				add(plan.VitestTarget(i+1, vitest.Shards))
			}
		}
	}
	p.Reason = fmt.Sprintf("%d commands; %s; %d groups", len(repo.check.Commands), why, len(p.Groups))
	return p, nil
}

// nodeChanges reads what the commits since the merge base of base call for.
func nodeChanges(repo repository, dir, base string) (scope.NodeResult, error) {
	var none scope.NodeResult
	mergeBase, err := gitrepo.MergeBase(repo.root, base)
	if err != nil {
		return none, err
	}
	files, err := gitrepo.Changes(repo.root, mergeBase, repo.commit)
	if err != nil {
		return none, err
	}
	changes := make([]scope.Change, len(files))
	for i, f := range files {
		changes[i] = scope.Change{Path: f.Path, Deleted: f.Deleted}
	}
	root, err := filepath.EvalSymlinks(repo.root)
	if err != nil {
		return none, err
	}
	loaded, err := node.Loaded(root, dir, repo.check.Vitest.Args)
	if err != nil {
		return none, err
	}
	full := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	return scope.SelectNode(changes, scope.NodePackage{
		Dir:    repo.check.Dir,
		Loaded: loaded,
		Nested: func(name string) bool {
			_, err := os.Stat(full(name + "/package.json"))
			return !errors.Is(err, fs.ErrNotExist)
		},
		Link: func(name string) bool {
			info, err := os.Lstat(full(name))
			return err == nil && info.Mode()&fs.ModeSymlink != 0
		},
	}, repo.check.Changed.Files), nil
}

// runNode runs the targets of a group of a node plan and writes the result.
func (e env) runNode(p *plan.Plan, group plan.Group, root, dir, out string) error {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	file := result.File{
		Version:   result.Version,
		Check:     p.Check,
		Commit:    p.Commit,
		Group:     group.Name,
		StartedAt: e.now().UTC(),
		Targets:   []result.Target{},
	}
	failed := false
	for _, planned := range group.Targets {
		t := result.Target{
			Name: planned.Name, Result: result.Pass, FailedTests: []string{}, SkippedTests: []string{},
			NotRecorded: "node targets are not recorded",
		}
		started := e.now()
		if command, ok := p.Node.Commands[t.Name]; ok {
			if !node.Command(dir, command, e.stdout, e.stderr) {
				t.Result = result.Fail
			}
		} else {
			// The plan is validated: any other target is a Vitest shard.
			v := p.Node.Vitest
			req := node.Request{Root: root, Dir: dir, Args: v.Args}
			for _, f := range v.Related {
				req.Related = append(req.Related, filepath.Join(root, filepath.FromSlash(f)))
			}
			for i := range v.Shards {
				if v.Shards > 1 && plan.VitestTarget(i+1, v.Shards) == t.Name {
					req.Shard = fmt.Sprintf("%d/%d", i+1, v.Shards)
				}
			}
			report, err := node.Vitest(req, e.stdout, e.stderr)
			if err != nil {
				report.Problem = err.Error()
			}
			t.FailedTests, t.SkippedTests, t.Tests = report.Failed, report.Skipped, &report.Tests
			fmt.Fprintf(e.stdout, "%s: %d tests ran, %d failed, %d skipped\n",
				t.Name, report.Tests, len(report.Failed), len(report.Skipped))
			if report.Problem != "" {
				t.Result = result.Fail
				fmt.Fprintf(e.stderr, "devflow run: %s: %s\n", t.Name, report.Problem)
			}
		}
		t.Seconds = e.now().Sub(started).Seconds()
		failed = failed || t.Result != result.Pass
		file.Targets = append(file.Targets, t)
	}
	if err := jsonfile.Write(out, file); err != nil {
		return err
	}
	if failed {
		return errFailed
	}
	return nil
}
