package cli

import (
	"flag"
	"fmt"

	"github.com/lablup/devflow/internal/golang"
	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/result"
)

func runCommand(e env, args []string) error {
	fs := flag.NewFlagSet("devflow run", flag.ContinueOnError)
	planPath := fs.String("plan", "", "plan `file` (required)")
	groupName := fs.String("group", "", "group `name` (required)")
	out := fs.String("out", "", "result `file` (required)")
	configRef := fs.String("config-ref", "", "read the configuration of this git `ref`")
	if err := e.parse(fs, args, "plan", "group", "out"); err != nil {
		return err
	}
	p, err := plan.Read(e.path(*planPath))
	if err != nil {
		return err
	}
	group, ok := p.Group(*groupName)
	if !ok {
		return fmt.Errorf("group %q is not in the plan", *groupName)
	}
	repo, err := e.repository(*configRef, p.Check)
	if err != nil {
		return err
	}
	if repo.commit != p.Commit {
		return fmt.Errorf("the plan is for commit %s, but %s is checked out", p.Commit, repo.commit)
	}
	dir, err := golang.ModuleDir(repo.root, repo.check.Dir)
	if err != nil {
		return err
	}
	names := make([]string, len(group.Targets))
	for i, t := range group.Targets {
		names[i] = t.Name
	}
	targets, ok, err := golang.Test(dir, names, repo.check.Args, e.stdout, e.stderr)
	if err != nil {
		return err
	}
	err = jsonfile.Write(e.path(*out), result.File{
		Version: result.Version,
		Check:   p.Check,
		Commit:  repo.commit,
		Group:   group.Name,
		Targets: targets,
	})
	if err != nil {
		return err
	}
	failed := !ok || len(targets) != len(names)
	for _, t := range targets {
		failed = failed || t.Result != result.Pass
	}
	if failed {
		return errFailed
	}
	return nil
}
