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

	"github.com/lablup/devflow/config"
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
	p := untestedPlan(repo, check, inputs)
	p.Node = &plan.Node{Commands: repo.check.Commands}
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
		switch {
		case base == "":
		case repo.check.Scope == config.ScopeAll:
			why = "every test, by the scope of the check"
		case repo.check.Scope == config.ScopeTests:
			files, err := nodeTestFiles(repo, base)
			if err != nil {
				return p, err
			}
			if len(files) == 0 {
				run, why = false, "no test file changed, no test"
			} else {
				vitest.Shards, vitest.Files = 1, files
				why = fmt.Sprintf("changed test files only: %d", len(files))
			}
		default:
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
	changes, root, pkg, err := nodePackage(repo, base)
	if err != nil {
		return none, err
	}
	if pkg.Loaded, err = node.Loaded(root, dir, repo.check.Vitest.Args); err != nil {
		return none, err
	}
	return scope.SelectNode(changes, pkg, repo.check.Changed.Files), nil
}

// nodeTestFiles returns the test files of the package that the commits since
// the merge base of base added or changed.
func nodeTestFiles(repo repository, base string) ([]string, error) {
	changes, _, pkg, err := nodePackage(repo, base)
	if err != nil {
		return nil, err
	}
	return scope.ChangedTests(changes, pkg), nil
}

// nodePackage reads the changes since the merge base of base and describes the
// package of the check, without what it loads. root is that of the repository.
func nodePackage(repo repository, base string) (changes []scope.Change, root string, pkg scope.NodePackage, err error) {
	mergeBase, err := gitrepo.MergeBase(repo.root, base)
	if err != nil {
		return nil, "", pkg, err
	}
	files, err := gitrepo.Changes(repo.root, mergeBase, repo.commit)
	if err != nil {
		return nil, "", pkg, err
	}
	changes = make([]scope.Change, len(files))
	for i, f := range files {
		changes[i] = scope.Change{Path: f.Path, Deleted: f.Deleted}
	}
	if root, err = filepath.EvalSymlinks(repo.root); err != nil {
		return nil, "", pkg, err
	}
	full := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	return changes, root, scope.NodePackage{
		Dir: repo.check.Dir,
		Nested: func(name string) bool {
			_, err := os.Stat(full(name + "/package.json"))
			return !errors.Is(err, fs.ErrNotExist)
		},
		Link: func(name string) bool {
			info, err := os.Lstat(full(name))
			return err == nil && info.Mode()&fs.ModeSymlink != 0
		},
	}, nil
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
			for _, f := range v.Files {
				req.Files = append(req.Files, filepath.Join(root, filepath.FromSlash(f)))
			}
			if len(v.Files) > 0 {
				tracked, err := gitrepo.Files(root, p.Commit)
				if err != nil {
					return err
				}
				req.Exclude = scope.NameMatches(p.Dir, v.Files, tracked)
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
