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
	// The configuration is not read: the plan says what to run.
	repo, err := e.checkout()
	if err != nil {
		return err
	}
	if repo.commit != p.Commit {
		return fmt.Errorf("the plan is for commit %s, but %s is checked out", p.Commit, repo.commit)
	}
	dir, err := golang.ModuleDir(repo.root, p.Dir)
	if err != nil {
		return err
	}
	names := make([]string, len(group.Targets))
	for i, t := range group.Targets {
		names[i] = t.Name
	}
	targets, failure, err := golang.Test(dir, names, p.Args, e.stdout, e.stderr)
	if err != nil {
		return err
	}
	failed := len(targets) != len(names)
	for _, t := range targets {
		failed = failed || t.Result != result.Pass
	}
	// A failure that no target accounts for is recorded for the gate.
	var unexplained string
	if !failed {
		unexplained = failure
	}
	err = jsonfile.Write(e.path(*out), result.File{
		Version: result.Version,
		Check:   p.Check,
		Commit:  repo.commit,
		Group:   group.Name,
		Targets: targets,
		Error:   unexplained,
	})
	if err != nil {
		return err
	}
	if failed || unexplained != "" {
		if unexplained != "" {
			fmt.Fprintf(e.stderr, "devflow run: %s\n", unexplained)
		}
		return errFailed
	}
	return nil
}
