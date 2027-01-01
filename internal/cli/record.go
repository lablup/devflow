package cli

import (
	"flag"
	"fmt"
	"maps"

	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/record"
	"github.com/lablup/devflow/internal/result"
)

func recordCommand(e env, args []string) error {
	fs := flag.NewFlagSet("devflow record", flag.ContinueOnError)
	planPath := fs.String("plan", "", "plan `file` (required)")
	results := fs.String("results", "", "`directory` of result files (required)")
	records := fs.String("records", "", "`directory` of pass records (required)")
	if err := e.parse(fs, args, "plan", "results", "records"); err != nil {
		return err
	}
	p, err := plan.Read(e.path(*planPath))
	if err != nil {
		return err
	}
	files, err := result.ReadDir(e.path(*results))
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Check != p.Check || file.Commit != p.Commit {
			return fmt.Errorf("result %s is for check %q at commit %s, not %q at %s",
				file.Path, file.Check, file.Commit, p.Check, p.Commit)
		}
	}
	f, err := record.Read(e.path(*records), p.Check, e.stderr)
	if err != nil {
		return err
	}

	hashes := map[string]string{}
	for _, g := range p.Groups {
		for _, t := range g.Targets {
			// Some tests of a package say nothing of its pass or run time.
			if len(t.Tests) > 0 {
				continue
			}
			hashes[t.Name] = t.Hash
		}
	}
	now := e.now().UTC()
	failed, reported := map[string]bool{}, map[string]bool{}
	for _, file := range files {
		for _, t := range file.Targets {
			hash, planned := hashes[t.Name]
			if !planned {
				continue
			}
			reported[t.Name] = true
			if t.Result != result.Pass || len(t.FailedTests) > 0 {
				failed[hash] = true
				continue
			}
			f.Timings[t.Name] = t.Seconds
			// A run that failed as a whole proves no pass.
			if hash != "" && t.NotRecorded == "" && file.Error == "" {
				f.Entries[hash] = record.Entry{Target: t.Name, PassedAt: file.StartedAt, Commit: p.Commit}
			}
		}
	}
	// A planned target without a result did not pass.
	for name, hash := range hashes {
		if !reported[name] {
			failed[hash] = true
		}
	}
	maps.DeleteFunc(f.Entries, func(hash string, entry record.Entry) bool {
		return failed[hash] || entry.Expired(now)
	})
	return record.Write(e.path(*records), f)
}
