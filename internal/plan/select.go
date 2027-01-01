package plan

// Selection is the result of choosing which targets have to run.
type Selection struct {
	Targets  []Target
	Recorded []string
	Reason   string
}

// Select chooses the targets to run. Every target is selected; all is set when
// the caller asked for that explicitly.
func Select(names []string, all bool) Selection {
	s := Selection{Targets: []Target{}, Recorded: []string{}, Reason: "every target selected"}
	if all {
		s.Reason = "every target selected by --all"
	}
	for _, name := range names {
		s.Targets = append(s.Targets, Target{Name: name})
	}
	return s
}
