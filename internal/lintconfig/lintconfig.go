// Package lintconfig compares a golangci-lint configuration (version 2) and the
// required golangci-lint version with the shared lint rules. It reads the YAML
// and a go.mod only and does not run golangci-lint.
package lintconfig

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Report is the result of a comparison, in the order of the rules.
type Report struct {
	// Failures are "<rule>: <what differs and what it should be>".
	Failures []string
	// Exceptions are the applied exceptions, "<rule>: <reason>".
	Exceptions []string
}

// Compare compares the content of a .golangci.yml and of a go.mod with the
// shared rules. exceptions maps the name of a rule the repository does not
// follow to why. An unknown name and a file that cannot be parsed are errors.
func Compare(data []byte, goMod GoMod, exceptions map[string]string) (Report, error) {
	var report Report
	for _, name := range slices.Sorted(maps.Keys(exceptions)) {
		if name != versionRule && !slices.ContainsFunc(rules, func(r rule) bool { return r.name == name }) {
			return report, fmt.Errorf("lint.exceptions: unknown rule %q", name)
		}
	}
	c, err := parse(data)
	if err != nil {
		return report, err
	}
	version, err := versionProblem(goMod)
	if err != nil {
		return report, err
	}
	for _, r := range rules {
		report.add(r.name, c.problem(r), exceptions)
	}
	report.add(versionRule, version, exceptions)
	return report, nil
}

// add reports the rule, given how it is broken or "".
func (r *Report) add(name, problem string, exceptions map[string]string) {
	reason, excepted := exceptions[name]
	switch {
	case excepted && problem == "":
		r.Failures = append(r.Failures, name+": the configuration follows this rule; remove it from lint.exceptions")
	case excepted:
		r.Exceptions = append(r.Exceptions, name+": "+strings.Join(strings.Fields(reason), " "))
	case problem != "":
		r.Failures = append(r.Failures, name+": "+problem)
	}
}
