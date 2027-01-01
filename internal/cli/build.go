package cli

import (
	"errors"
	"flag"
	"fmt"

	"github.com/lablup/devflow/internal/golang"
	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/result"
)

func buildCommand(e env, args []string) error {
	fs := flag.NewFlagSet("devflow build", flag.ContinueOnError)
	planPath := fs.String("plan", "", "plan `file` (required)")
	out := fs.String("out", "", "result `file` (required)")
	if err := e.parse(fs, args, "plan", "out"); err != nil {
		return err
	}
	p, err := plan.Read(e.path(*planPath))
	if err != nil {
		return err
	}
	if len(p.Build) == 0 {
		return errors.New("the plan has nothing to build")
	}
	// The configuration is not read: the plan says what to build.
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
	started := e.now().UTC()
	failure, err := golang.Build(dir, p.Build, p.Args, e.stdout, e.stderr)
	if err != nil {
		return err
	}
	outcome := result.Pass
	if failure != "" {
		outcome = result.Fail
	}
	err = jsonfile.Write(e.path(*out), result.File{
		Version:   result.Version,
		Check:     p.Check,
		Commit:    repo.commit,
		StartedAt: started,
		Targets:   []result.Target{},
		Build:     outcome,
	})
	if err != nil {
		return err
	}
	if failure != "" {
		fmt.Fprintf(e.stderr, "devflow build: %s\n", failure)
		return errFailed
	}
	return nil
}
