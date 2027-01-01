package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lablup/devflow/config"
	"github.com/lablup/devflow/internal/gitrepo"
	"github.com/lablup/devflow/internal/plan"
)

// outcome is how a check of `devflow verify` ended. A higher one is worse.
type outcome int

const (
	checkPassed outcome = iota
	checkFailed
	checkError
)

func (o outcome) String() string {
	return [...]string{"passed", "failed", "error"}[o]
}

// verifyCommand plans, runs, builds and gates the named checks, or the default
// ones, over the changed files. It neither reads nor writes pass records.
func verifyCommand(e env, args []string) error {
	fs := flag.NewFlagSet("devflow verify", flag.ContinueOnError)
	base := fs.String("base", "", "git `ref` to compare with (default origin/<the only branch of repo.merge_bases>)")
	if err := e.parseFlags(fs, args); err != nil {
		return err
	}
	repo, err := e.checkout()
	if err != nil {
		return err
	}
	cfg, _, err := config.Load(repo.root, "")
	if err != nil {
		return err
	}
	names, err := checksToVerify(cfg, fs.Args())
	if err != nil {
		return err
	}
	if *base == "" {
		if len(cfg.Repo.MergeBases) != 1 {
			return fmt.Errorf("--base is required: repo.merge_bases has %d branches, not 1", len(cfg.Repo.MergeBases))
		}
		*base = "origin/" + cfg.Repo.MergeBases[0]
	}
	// Read before the checks run, which may write files.
	uncommitted, err := gitrepo.Uncommitted(repo.root)
	if err != nil {
		return err
	}
	if uncommitted {
		fmt.Fprintln(e.stderr, "devflow verify: uncommitted changes are not considered when selecting what to run")
	}
	temp, err := os.MkdirTemp("", "devflow-verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)

	outcomes := make([]outcome, len(names))
	for i, name := range names {
		fmt.Fprintf(e.stdout, "== %s\n", name)
		// Check names are valid file names.
		outcomes[i] = e.verifyCheck(name, *base, filepath.Join(temp, name))
	}
	fmt.Fprintln(e.stdout, "== results")
	var broken []string
	failed := false
	for i, name := range names {
		fmt.Fprintf(e.stdout, "%s: %s\n", name, outcomes[i])
		failed = failed || outcomes[i] == checkFailed
		if outcomes[i] == checkError {
			broken = append(broken, name)
		}
	}
	switch {
	case len(broken) > 0:
		return fmt.Errorf("could not verify %s", strings.Join(broken, ", "))
	case failed:
		return errFailed
	}
	return nil
}

// checksToVerify returns the given names without repeats, or the default checks
// if none is given. Every name must be defined.
func checksToVerify(cfg *config.Config, given []string) ([]string, error) {
	if len(given) == 0 {
		names := cfg.DefaultChecks()
		if len(names) == 0 {
			return nil, fmt.Errorf("no check is defined in %s", config.FileName)
		}
		return names, nil
	}
	var names []string
	for _, name := range given {
		if _, ok := cfg.Checks[name]; !ok {
			return nil, fmt.Errorf("check %q is not defined in %s", name, config.FileName)
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, nil
}

// verifyCheck runs one check through the other commands, with its plan and
// results below dir.
func (e env) verifyCheck(name, base, dir string) outcome {
	worst := checkPassed
	// step reports the error of a command and says whether it succeeded.
	step := func(err error) bool {
		switch {
		case err == nil:
			return true
		case errors.Is(err, errFailed):
			worst = max(worst, checkFailed)
		default:
			worst = checkError
			fmt.Fprintf(e.stderr, "devflow verify: %s: %v\n", name, err)
		}
		return false
	}
	planPath, results := filepath.Join(dir, "plan.json"), filepath.Join(dir, "results")
	if !step(os.MkdirAll(results, 0o755)) ||
		!step(planCommand(e, []string{"--check=" + name, "--scope=" + scopeChanged, "--base=" + base, "--out=" + planPath})) {
		return worst
	}
	p, err := plan.Read(planPath)
	if !step(err) {
		return worst
	}
	fmt.Fprintln(e.stdout, p.Reason)
	for i, g := range p.Groups {
		out := filepath.Join(results, fmt.Sprintf("group-%d.json", i))
		step(runCommand(e, []string{"--plan=" + planPath, "--group=" + g.Name, "--out=" + out}))
	}
	if len(p.Build) > 0 {
		step(buildCommand(e, []string{"--plan=" + planPath, "--out=" + filepath.Join(results, "build.json")}))
	}
	step(gateCommand(e, []string{"--plan=" + planPath, "--results=" + results}))
	return worst
}
