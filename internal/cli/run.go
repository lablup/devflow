package cli

import (
	"flag"
	"fmt"
	"os"
	"slices"

	"github.com/lablup/devflow/internal/golang"
	"github.com/lablup/devflow/internal/inputs"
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
	if p.Command != nil {
		return e.runCheckCommand(p, group, dir, e.path(*out))
	}
	if p.Node != nil {
		return e.runNode(p, group, repo.root, dir, e.path(*out))
	}
	names := make([]string, len(group.Targets))
	for i, t := range group.Targets {
		names[i] = t.Name
	}
	started := e.now().UTC()
	// Hashed before the tests run, which may change files.
	var hashed []string
	planned := map[string]string{}
	var whole []string
	for _, t := range group.Targets {
		planned[t.Name] = t.Hash
		if len(t.Tests) == 0 {
			whole = append(whole, t.Name)
		}
		if t.Hash != "" {
			hashed = append(hashed, t.Name)
		}
	}
	var set *inputs.Set
	if len(hashed) > 0 {
		set, err = inputs.Compute(inputs.Request{
			Root: repo.root, Dir: dir, Targets: hashed, Args: p.Args, Record: p.Record,
		}, e.stderr)
		if err != nil {
			return err
		}
	}
	logDir, err := os.MkdirTemp("", "devflow-testlog-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(logDir)
	// The tests may read their temporary directory only. The name is short
	// because the paths of unix sockets are limited.
	tempDir, err := os.MkdirTemp("", "df")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)
	// A cached result would report the time of an earlier run.
	flags := []string{"-count=1"}
	canLog, err := inputs.CanLog(dir, p.Args)
	if err != nil {
		return err
	}
	if canLog {
		wrap, err := execFlag(logDir, tempDir)
		if err != nil {
			return err
		}
		flags = append(flags, wrap)
	}
	targets, failure := []result.Target{}, ""
	if len(whole) > 0 {
		if targets, failure, err = golang.Test(dir, whole, flags, p.Args, e.stdout, e.stderr); err != nil {
			return err
		}
		for i := range targets {
			targets[i].NotRecorded = notRecorded(targets[i], planned[targets[i].Name], set, p.Record.AllowSkips, logDir, tempDir)
		}
	}
	// Each package with listed tests runs alone: a name may be in several.
	for _, t := range group.Targets {
		if len(t.Tests) == 0 {
			continue
		}
		only := append(slices.Clone(flags), golang.RunOnly(t.Tests))
		ran, why, err := golang.Test(dir, []string{t.Name}, only, golang.WithoutRun(p.Args), e.stdout, e.stderr)
		if err != nil {
			return err
		}
		for i := range ran {
			ran[i].NotRecorded = "only some of its tests ran"
		}
		targets = append(targets, ran...)
		if failure == "" {
			failure = why
		}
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
		Version:   result.Version,
		Check:     p.Check,
		Commit:    repo.commit,
		Group:     group.Name,
		StartedAt: started,
		Targets:   targets,
		Error:     unexplained,
	})
	if err != nil {
		return err
	}
	for _, t := range targets {
		if t.NotRecorded != "" {
			fmt.Fprintf(e.stdout, "not recorded: %s: %s\n", t.Name, t.NotRecorded)
		}
	}
	if failed || unexplained != "" {
		if unexplained != "" {
			fmt.Fprintf(e.stderr, "devflow run: %s\n", unexplained)
		}
		return errFailed
	}
	return nil
}

// notRecorded says why the pass of a target cannot be recorded, or returns "".
func notRecorded(t result.Target, hash string, set *inputs.Set, allowSkips []string, logDir, tempDir string) string {
	switch {
	case t.Result != result.Pass:
		return "the target failed"
	case hash == "":
		return "the plan has no hash for it"
	}
	now := set.Targets[t.Name]
	switch {
	case now.Hash == "":
		return "its inputs cannot be hashed: " + now.Unknown
	case now.Hash != hash:
		return "its inputs differ from the plan"
	}
	for _, test := range t.SkippedTests {
		if !slices.Contains(allowSkips, t.Name+"."+test) {
			return "skipped test " + test
		}
	}
	// A package without tests runs no test binary.
	if !now.HasTests {
		return ""
	}
	return set.CheckLog(t.Name, inputs.LogPath(logDir, now.Dir), tempDir)
}
