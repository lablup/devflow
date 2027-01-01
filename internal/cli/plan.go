package cli

import (
	"flag"

	"github.com/lablup/devflow/internal/golang"
	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/record"
)

func planCommand(e env, args []string) error {
	fs := flag.NewFlagSet("devflow plan", flag.ContinueOnError)
	check := fs.String("check", "", "check `name` (required)")
	configRef := fs.String("config-ref", "", "read the configuration of this git `ref`")
	records := fs.String("records", "", "`directory` of pass records")
	all := fs.Bool("all", false, "select every target")
	out := fs.String("out", "", "write the plan to this `file` instead of stdout")
	if err := e.parse(fs, args, "check"); err != nil {
		return err
	}
	repo, err := e.repository(*configRef, *check)
	if err != nil {
		return err
	}
	if *records != "" {
		// Only the format is verified; records do not affect the selection.
		if _, err := record.Read(e.path(*records), *check); err != nil {
			return err
		}
	}
	dir, err := golang.ModuleDir(repo.root, repo.check.Dir)
	if err != nil {
		return err
	}
	names, err := golang.List(dir, repo.check.Packages, e.stderr)
	if err != nil {
		return err
	}
	selection := plan.Select(names, *all)
	p := plan.Plan{
		Version:  plan.Version,
		Check:    *check,
		Commit:   repo.commit,
		Reason:   selection.Reason,
		Kind:     repo.check.Kind,
		Dir:      repo.check.Dir,
		Args:     repo.check.Args,
		Groups:   plan.Split(selection.Targets),
		Recorded: selection.Recorded,
	}
	if *out == "" {
		return jsonfile.Encode(e.stdout, p)
	}
	return jsonfile.Write(e.path(*out), p)
}
