package golang

import (
	"regexp"
	"strings"
)

// RunOnly is the `go test` flag that runs the named tests and no other.
func RunOnly(tests []string) string {
	quoted := make([]string, len(tests))
	for i, t := range tests {
		quoted[i] = regexp.QuoteMeta(t)
	}
	return "-run=^(" + strings.Join(quoted, "|") + ")$"
}

// WithoutRun removes the -run flags from the arguments of `go test`, which would
// override that of RunOnly. After -args only -test.run reaches the tests as one.
func WithoutRun(args []string) []string {
	out := []string{}
	binary := false
	for i := 0; i < len(args); i++ {
		if args[i] == "-args" || args[i] == "--args" {
			binary = true
		}
		flag, found := strings.CutPrefix(args[i], "-")
		name, _, hasValue := strings.Cut(strings.TrimPrefix(flag, "-"), "=")
		if found && (name == "test.run" || name == "run" && !binary) {
			if !hasValue {
				i++
			}
			continue
		}
		out = append(out, args[i])
	}
	return out
}
