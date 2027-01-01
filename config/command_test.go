package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParseCommand(t *testing.T) {
	got, err := Parse([]byte("version: 1\nchecks:\n  lint:\n    command: [golangci-lint, run]\n    kind: command\n" +
		"    files: [\"**/*.go\"]\n    exclude: [\"**/testdata/**\"]\n    pass: packages\n    default: true\n    scope: all\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Check{
		Kind: KindCommand, Dir: ".", Default: true, Scope: ScopeAll, Command: []string{"golangci-lint", "run"},
		Files: []string{"**/*.go"}, Exclude: []string{"**/testdata/**"}, Pass: PassPackages,
	}
	if !reflect.DeepEqual(got.Checks["lint"], want) {
		t.Fatalf("got %+v, want %+v", got.Checks["lint"], want)
	}
}

func TestDefaultChecks(t *testing.T) {
	for in, want := range map[string][]string{
		"checks: {}":                             {},
		"checks: {b: {kind: go}, a: {kind: go}}": {"a", "b"},
		"checks: {b: {kind: go, default: false}, a: {kind: go}}":                                            {"a", "b"},
		"checks: {c: {kind: go, default: true}, a: {kind: go}, b: {kind: node, default: true, vitest: {}}}": {"b", "c"},
	} {
		cfg, err := Parse([]byte("version: 1\n" + in + "\n"))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got := cfg.DefaultChecks(); got == nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", in, got, want)
		}
	}
}

func TestParseCommandErrors(t *testing.T) {
	const full = "command: [a], files: [a], pass: none"
	for in, want := range map[string]string{
		"{kind: command, files: [a], pass: none}":                "checks.u.command is required",
		"{kind: command, command: [a], pass: none}":              "checks.u.files is required",
		"{kind: command, command: [a], files: [a]}":              "checks.u.pass is required",
		"{kind: command, " + full + ", scope: tests}":            `checks.u.scope must be "packages" or "all" for kind command`,
		"{kind: command, " + full + ", changed: {}}":             "checks.u.changed is not a key of kind command",
		"{kind: command, " + full + ", packages: [a]}":           "checks.u.packages is not a key of kind command",
		"{kind: command, " + full + ", vitest: {}}":              "checks.u.vitest is not a key of kind command",
		"{kind: command, " + full + ", commands: {}}":            "checks.u.commands is not a key of kind command",
		"{kind: command, command: [], files: [a], pass: none}":   "checks.u.command must not be empty",
		"{kind: command, command: [a], files: [], pass: none}":   "checks.u.files must not be empty",
		"{kind: command, command: [a], files: [/a], pass: none}": "checks.u.files item must be a glob",
		"{kind: command, command: [a], files: [a], pass: dirs}":  `checks.u.pass must be "files", "packages" or "none"`,
		"{kind: go, command: [a]}":                               "checks.u.command is not a key of kind go",
		"{kind: go, files: [a]}":                                 "checks.u.files is not a key of kind go",
		"{kind: node, vitest: {}, exclude: [a]}":                 "checks.u.exclude is not a key of kind node",
		"{kind: node, vitest: {}, pass: none}":                   "checks.u.pass is not a key of kind node",
		"{kind: go, default: 'true'}":                            "checks.u.default must be true or false",
		"{kind: go, scope: changed}":                             `checks.u.scope must be "tests", "packages" or "all"`,
	} {
		_, err := Parse([]byte("version: 1\nchecks:\n  u: " + in + "\n"))
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: got %v, want %s", in, err, want)
		}
	}
}
