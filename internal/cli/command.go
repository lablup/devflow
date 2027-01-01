package cli

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/lablup/devflow/config"
	"github.com/lablup/devflow/internal/gitrepo"
	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/node"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/result"
	"github.com/lablup/devflow/internal/scope"
)

// commandPlan makes the plan of a command check: one target named as the check,
// or none without anything to run on. An empty base takes every file.
func commandPlan(repo repository, dir, check, base string, inputs map[string]string) (plan.Plan, error) {
	p := untestedPlan(repo, check, inputs)
	root, err := filepath.EvalSymlinks(repo.root)
	if err != nil {
		return p, err
	}
	// dir has its links resolved, as the tracked paths do.
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return p, err
	}
	head, err := gitrepo.Files(repo.root, repo.commit)
	if err != nil {
		return p, err
	}
	paths, before := head, []string(nil)
	why := "every file"
	switch {
	case base == "":
	case repo.check.Scope == config.ScopeAll:
		why = "every file, by the scope of the check"
	default:
		why = "changed files"
		if paths, before, err = commandChanges(repo, base); err != nil {
			return p, err
		}
	}
	r := scope.SelectCommand(repo.check, filepath.ToSlash(rel), paths, head, before)
	p.Command = &plan.Command{Command: repo.check.Command, Args: r.Args}
	if r.Run {
		p.Groups = []plan.Group{{Name: "1", Targets: []plan.Target{{Name: check}}}}
	}
	p.Reason = fmt.Sprintf("%s: %d target files, %d arguments; %d groups", why, r.Files, len(r.Args), len(p.Groups))
	return p, nil
}

// commandChanges returns the paths that changed since the merge base of base,
// and the files of the merge base.
func commandChanges(repo repository, base string) (paths, before []string, err error) {
	mergeBase, err := gitrepo.MergeBase(repo.root, base)
	if err != nil {
		return nil, nil, err
	}
	changes, err := gitrepo.Changes(repo.root, mergeBase, repo.commit)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range changes {
		paths = append(paths, c.Path)
	}
	before, err = gitrepo.Files(repo.root, mergeBase)
	return paths, before, err
}

// runCheckCommand runs the command of a command plan and writes the result.
func (e env) runCheckCommand(p *plan.Plan, group plan.Group, dir, out string) error {
	started := e.now()
	t := result.Target{
		Name: group.Targets[0].Name, Result: result.Pass, FailedTests: []string{}, SkippedTests: []string{},
		NotRecorded: "command targets are not recorded",
	}
	if !node.Command(dir, slices.Concat(p.Command.Command, p.Command.Args), e.stdout, e.stderr) {
		t.Result = result.Fail
	}
	t.Seconds = e.now().Sub(started).Seconds()
	err := jsonfile.Write(out, result.File{
		Version:   result.Version,
		Check:     p.Check,
		Commit:    p.Commit,
		Group:     group.Name,
		StartedAt: started.UTC(),
		Targets:   []result.Target{t},
	})
	if err != nil {
		return err
	}
	if t.Result != result.Pass {
		return errFailed
	}
	return nil
}
