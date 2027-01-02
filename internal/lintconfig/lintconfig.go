// Package lintconfig compares a golangci-lint configuration (version 2) with
// the shared lint rules. It reads the YAML only and does not run golangci-lint.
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

// Compare compares the content of a .golangci.yml with the shared rules.
// exceptions maps the name of a rule the repository does not follow to why.
// An unknown name and a configuration that cannot be read are errors.
func Compare(data []byte, exceptions map[string]string) (Report, error) {
	var report Report
	for _, name := range slices.Sorted(maps.Keys(exceptions)) {
		if !slices.ContainsFunc(rules, func(r rule) bool { return r.name == name }) {
			return report, fmt.Errorf("lint.exceptions: unknown rule %q", name)
		}
	}
	c, err := parse(data)
	if err != nil {
		return report, err
	}
	for _, r := range rules {
		problem := c.problem(r)
		reason, excepted := exceptions[r.name]
		switch {
		case excepted && problem == "":
			report.Failures = append(report.Failures, r.name+": the configuration follows this rule; remove it from lint.exceptions")
		case excepted:
			report.Exceptions = append(report.Exceptions, r.name+": "+strings.Join(strings.Fields(reason), " "))
		case problem != "":
			report.Failures = append(report.Failures, r.name+": "+problem)
		}
	}
	return report, nil
}
