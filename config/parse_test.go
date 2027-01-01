package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	got, err := Parse([]byte("version: 1\nrepo:\n  merge_bases: [main]\nchecks:\n  unit:\n    kind: go\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := &Config{
		Version: 1,
		Repo:    Repo{MergeBases: []string{"main"}},
		Checks: map[string]Check{"unit": {
			Kind: KindGo, Dir: ".", Packages: []string{"./..."}, Args: []string{}, Always: []string{},
			Record: Record{Env: []string{}, Files: []string{}, Tools: map[string][]string{}, AllowSkips: []string{}},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseRecord(t *testing.T) {
	got, err := Parse([]byte("version: 1\nchecks:\n  unit:\n    kind: go\n    always: [./e2e/...]\n    record:\n" +
		"      env: [DB_URL]\n      files: [schema/*.sql]\n      tools: {node: [node, --version]}\n      allow_skips: [example.com/a.TestX]\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Record{
		Env: []string{"DB_URL"}, Files: []string{"schema/*.sql"},
		Tools: map[string][]string{"node": {"node", "--version"}}, AllowSkips: []string{"example.com/a.TestX"},
	}
	check := got.Checks["unit"]
	if !reflect.DeepEqual(check.Record, want) || !reflect.DeepEqual(check.Always, []string{"./e2e/..."}) {
		t.Fatalf("got %+v", check)
	}
}

func TestParseErrors(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		want     []string
	}{
		{"empty", "", []string{"1:1: file is empty"}},
		{"syntax", "version: 1\n\tx\n", []string{".devflow.yaml:"}},
		{"no version", "repo: {}\n", []string{"1:1: version is required"}},
		{"several", "version: 2\nextra: 1\nchecks:\n  a/b:\n    kind: node\n    dir: ../x\n", []string{
			"1:10: version must be 1",
			`2:1: configuration: unknown key "extra"`,
			`4:3: invalid check name "a/b"`,
			`5:11: checks.a/b.kind: unsupported kind "node"`,
			"6:10: checks.a/b.dir must be a relative directory",
		}},
		{"duplicate", "version: 1\nversion: 1\n", []string{`2:1: configuration: duplicate key "version"`}},
		{"types", "version: 1\nrepo:\n  merge_bases: main\nchecks:\n  u:\n    packages: []\n    args: [1]\n", []string{
			"3:16: repo.merge_bases must be a list",
			"6:5: checks.u.kind is required",
			"6:15: checks.u.packages must not be empty",
			"7:12: checks.u.args item must be a non-empty string",
		}},
		{"case", "version: 1\nchecks:\n  a: {kind: go}\n  A: {kind: go}\n", []string{"4:3: check name"}},
		{"documents", "version: 1\n---\nversion: 1\n", []string{"multiple documents"}},
		{"record", "version: 1\nchecks:\n  u:\n    kind: go\n    always: [-x]\n    record:\n      env: [A=1]\n      files: [../x]\n      tools: {n: []}\n      other: []\n", []string{
			"always item must not start with '-'",
			"record.env item must be a variable name",
			"record.files item must be a glob",
			"record.tools.n must not be empty",
			`unknown key "other"`,
		}},
		{"alias", "version: 1\nrepo:\n  merge_bases: &m [main]\n  required_checks: *m\n", []string{"4:20: repo.required_checks must be a list"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.in))
			var errs Errors
			if !errors.As(err, &errs) {
				t.Fatalf("got %v, want Errors", err)
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("missing %q in:\n%v", want, err)
				}
			}
		})
	}
}
