package plan

import (
	"fmt"
	"time"

	"github.com/lablup/devflow/internal/record"
)

// Selection is the result of choosing which targets have to run.
type Selection struct {
	Targets  []Target
	Recorded []string
	Reason   string
}

// Select chooses the targets to run: those without a current pass record of
// their hash, or every target if all is set.
func Select(targets []Target, entries map[string]record.Entry, now time.Time, all bool) Selection {
	s := Selection{Targets: []Target{}, Recorded: []string{}}
	for _, t := range targets {
		e, ok := entries[t.Hash]
		if !all && t.Hash != "" && ok && e.Target == t.Name && !e.Expired(now) {
			s.Recorded = append(s.Recorded, t.Name)
			continue
		}
		s.Targets = append(s.Targets, t)
	}
	by := ""
	if all {
		by = " by --all"
	}
	s.Reason = fmt.Sprintf("%d targets selected%s, %d skipped by pass records", len(s.Targets), by, len(s.Recorded))
	return s
}
