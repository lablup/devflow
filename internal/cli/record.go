package cli

import (
	"flag"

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
	if _, err := result.ReadDir(e.path(*results)); err != nil {
		return err
	}
	f, err := record.Read(e.path(*records), p.Check)
	if err != nil {
		return err
	}
	// No entries are added yet; the record is created or kept as it is.
	return record.Write(e.path(*records), f)
}
