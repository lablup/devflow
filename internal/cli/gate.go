package cli

import (
	"flag"
	"fmt"

	"github.com/lablup/devflow/internal/gate"
	"github.com/lablup/devflow/internal/plan"
	"github.com/lablup/devflow/internal/result"
)

func gateCommand(e env, args []string) error {
	fs := flag.NewFlagSet("devflow gate", flag.ContinueOnError)
	planPath := fs.String("plan", "", "plan `file` (required)")
	results := fs.String("results", "", "`directory` of result files (required)")
	if err := e.parse(fs, args, "plan", "results"); err != nil {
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
	problems := gate.Check(p, files)
	for _, problem := range problems {
		fmt.Fprintln(e.stdout, problem)
	}
	if len(problems) > 0 {
		fmt.Fprintf(e.stdout, "gate failed: %s\n", p.Check)
		return errFailed
	}
	fmt.Fprintf(e.stdout, "gate passed: %s\n", p.Check)
	return nil
}
