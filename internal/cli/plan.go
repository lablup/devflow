package cli

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/lablup/devflow/config"
	"github.com/lablup/devflow/internal/golang"
	"github.com/lablup/devflow/internal/inputs"
	"github.com/lablup/devflow/internal/jsonfile"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/record"
)

// Values of --scope.
const (
	scopeAll     = "all"
	scopeChanged = "changed"
)

// inputFlag collects --input name=value.
type inputFlag map[string]string

// String is not empty so that parse does not take a given flag for empty.
func (f inputFlag) String() string { return "name=value" }

func (f inputFlag) Set(s string) error {
	name, value, ok := strings.Cut(s, "=")
	if !ok || name == "" || value == "" {
		return errors.New("want <name>=<value>")
	}
	if _, ok := f[name]; ok {
		return fmt.Errorf("input %q is given twice", name)
	}
	f[name] = value
	return nil
}

func planCommand(e env, args []string) error {
	fs := flag.NewFlagSet("devflow plan", flag.ContinueOnError)
	check := fs.String("check", "", "check `name` (required)")
	configRef := fs.String("config-ref", "", "read the configuration of this git `ref`")
	records := fs.String("records", "", "`directory` of pass records")
	all := fs.Bool("all", false, "ignore pass records")
	out := fs.String("out", "", "write the plan to this `file` instead of stdout")
	scopeName := fs.String("scope", scopeAll, "`all` targets, or those of the changed files")
	base := fs.String("base", "", "git `ref` that --scope changed compares with")
	given := inputFlag{}
	fs.Var(given, "input", "`name=value` that the results depend on (repeatable)")
	if err := e.parse(fs, args, "check"); err != nil {
		return err
	}
	switch {
	case *scopeName != scopeAll && *scopeName != scopeChanged:
		return fmt.Errorf("--scope must be %q or %q", scopeAll, scopeChanged)
	case *scopeName == scopeChanged && *base == "":
		return errors.New("--scope changed requires --base")
	case *scopeName == scopeAll && *base != "":
		return errors.New("--base requires --scope changed")
	}
	repo, err := e.repository(*configRef, *check)
	if err != nil {
		return err
	}
	entries, timings := map[string]record.Entry{}, map[string]float64{}
	if *records != "" {
		f, err := record.Read(e.path(*records), *check, e.stderr)
		if err != nil {
			return err
		}
		entries, timings = f.Entries, f.Timings
	}
	dir, err := golang.ModuleDir(repo.root, repo.check.Dir)
	if err != nil {
		return err
	}
	if repo.check.Kind == config.KindCommand {
		p, err := commandPlan(repo, dir, *check, *base, given)
		if err != nil {
			return err
		}
		return e.writePlan(p, *out)
	}
	if repo.check.Kind == config.KindNode {
		// Node targets have no hash, so the pass records do not apply.
		p, err := nodePlan(repo, dir, *check, *base, given)
		if err != nil {
			return err
		}
		return e.writePlan(p, *out)
	}
	names, err := golang.List(dir, repo.check.Args, repo.check.Packages, e.stderr)
	if err != nil {
		return err
	}
	var always []string
	if len(repo.check.Always) > 0 {
		if always, err = golang.List(dir, repo.check.Args, repo.check.Always, e.stderr); err != nil {
			return fmt.Errorf("always: %w", err)
		}
	}
	build, scopeReason := []string{}, ""
	// With tests, only those listed run, and nothing is built.
	var tests map[string][]string
	if *scopeName == scopeChanged && repo.check.Scope == config.ScopeTests {
		if tests, err = changedTests(repo, dir, *base, e.stderr); err != nil {
			return err
		}
		total, all := 0, len(names)
		names = slices.DeleteFunc(names, func(name string) bool { return len(tests[name]) == 0 })
		for _, name := range names {
			total += len(tests[name])
		}
		scopeReason = fmt.Sprintf("scope changed: %d changed tests in %d of %d targets; ", total, len(names), all)
	} else if *scopeName == scopeChanged {
		var why string
		if repo.check.Scope == config.ScopeAll {
			why = fmt.Sprintf("scope changed: all %d targets, by the scope of the check", len(names))
		} else if names, why, err = changedScope(repo, dir, *base, names, always, e.stderr); err != nil {
			return err
		}
		// Every package is built, whatever is tested.
		build, scopeReason = repo.check.Packages, why+"; "
	}
	settings := plan.Record{
		Env:        repo.check.Record.Env,
		Files:      repo.check.Record.Files,
		Tools:      repo.check.Record.Tools,
		AllowSkips: repo.check.Record.AllowSkips,
		Inputs:     given,
		Outside:    repo.check.Record.Outside,
	}
	targets := make([]plan.Target, len(names))
	var hashed []string
	for i, name := range names {
		targets[i].Name, targets[i].Tests = name, tests[name]
		// A run of some tests of a package has no hash to record.
		if tests == nil && !slices.Contains(always, name) {
			hashed = append(hashed, name)
		}
	}
	if len(hashed) > 0 {
		set, err := inputs.Compute(inputs.Request{
			Root: repo.root, Dir: dir, Targets: hashed, Args: repo.check.Args, Record: settings,
		}, e.stderr)
		if err != nil {
			return err
		}
		for i := range targets {
			if t := set.Targets[targets[i].Name]; t != nil {
				targets[i].Hash = t.Hash
				if t.Hash == "" {
					fmt.Fprintf(e.stderr, "devflow: %s is not hashed: %s\n", targets[i].Name, t.Unknown)
				}
			}
		}
	}
	selection := plan.Select(targets, entries, e.now(), *all)
	// --all ignores the entries only: the timings still apply.
	plan.Estimate(selection.Targets, timings)
	groups, why := plan.Split(selection.Targets, repo.check.Split)
	p := plan.Plan{
		Version:  plan.Version,
		Check:    *check,
		Commit:   repo.commit,
		Reason:   scopeReason + selection.Reason + "; " + why,
		Kind:     repo.check.Kind,
		Dir:      repo.check.Dir,
		Args:     repo.check.Args,
		Build:    build,
		Record:   settings,
		Groups:   groups,
		Recorded: selection.Recorded,
	}
	return e.writePlan(p, *out)
}

// untestedPlan is the start of a plan of a kind without `go test`: it has no
// target hashes and no pass records.
func untestedPlan(repo repository, check string, inputs map[string]string) plan.Plan {
	return plan.Plan{
		Version: plan.Version,
		Check:   check,
		Commit:  repo.commit,
		Kind:    repo.check.Kind,
		Dir:     repo.check.Dir,
		Args:    []string{},
		Build:   []string{},
		Record: plan.Record{
			Env: []string{}, Files: []string{}, Tools: map[string][]string{}, AllowSkips: []string{}, Inputs: inputs,
			Outside: []string{},
		},
		Groups:   []plan.Group{},
		Recorded: []string{},
	}
}

func (e env) writePlan(p plan.Plan, out string) error {
	if out == "" {
		return jsonfile.Encode(e.stdout, p)
	}
	return jsonfile.Write(e.path(out), p)
}
