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
			Record:  Record{Env: []string{}, Files: []string{}, Tools: map[string][]string{}, AllowSkips: []string{}, Outside: []string{}},
			Split:   Split{MaxGroups: 4, TargetMinutes: 7},
			Changed: Changed{Files: []FileRule{}},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseRecord(t *testing.T) {
	got, err := Parse([]byte("version: 1\nchecks:\n  unit:\n    kind: go\n    always: [./e2e/...]\n    record:\n" +
		"      env: [DB_URL]\n      files: [schema/*.sql]\n      tools: {node: [node, --version]}\n      allow_skips: [example.com/a.TestX]\n" +
		"      outside: [\"~\", \"~/.pgpass\", /tmp, /a/..b, '/a/*']\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Record{
		Env: []string{"DB_URL"}, Files: []string{"schema/*.sql"},
		Tools: map[string][]string{"node": {"node", "--version"}}, AllowSkips: []string{"example.com/a.TestX"},
		Outside: []string{"~", "~/.pgpass", "/tmp", "/a/..b", "/a/*"},
	}
	check := got.Checks["unit"]
	if !reflect.DeepEqual(check.Record, want) || !reflect.DeepEqual(check.Always, []string{"./e2e/..."}) {
		t.Fatalf("got %+v", check)
	}
}

func TestParseSplit(t *testing.T) {
	for in, want := range map[string]Split{
		"{}":                                  {MaxGroups: 4, TargetMinutes: 7},
		"{max_groups: 1}":                     {MaxGroups: 1, TargetMinutes: 7},
		"{target_minutes: 2.5}":               {MaxGroups: 4, TargetMinutes: 2.5},
		"{max_groups: 9, target_minutes: 10}": {MaxGroups: 9, TargetMinutes: 10},
	} {
		got, err := Parse([]byte("version: 1\nchecks:\n  u:\n    kind: go\n    split: " + in + "\n"))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if split := got.Checks["u"].Split; split != want {
			t.Errorf("%s: got %+v, want %+v", in, split, want)
		}
	}
}

func TestParseSplitErrors(t *testing.T) {
	const prefix = "version: 1\nchecks:\n  u:\n    kind: go\n    split:\n"
	groups := ".devflow.yaml:6:19: checks.u.split.max_groups must be an integer of 1 or more"
	minutes := ".devflow.yaml:6:23: checks.u.split.target_minutes must be a number greater than 0"
	for in, want := range map[string]string{
		"      max_groups: 0":        groups,
		"      max_groups: -1":       groups,
		"      max_groups: 1.5":      groups,
		"      max_groups: '2'":      groups,
		"      target_minutes: 0":    minutes,
		"      target_minutes: -3":   minutes,
		"      target_minutes: .nan": minutes,
		"      target_minutes: .inf": minutes,
		"      target_minutes: 7m":   minutes,
		"      other: 1":             `.devflow.yaml:6:7: checks.u.split: unknown key "other"`,
		"      - 1":                  ".devflow.yaml:6:7: checks.u.split must be a mapping",
	} {
		_, err := Parse([]byte(prefix + in + "\n"))
		if err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %s", in, err, want)
		}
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
		{"several", "version: 2\nextra: 1\nchecks:\n  a/b:\n    kind: rust\n    dir: ../x\n", []string{
			"1:10: version must be 1",
			`2:1: configuration: unknown key "extra"`,
			`4:3: invalid check name "a/b"`,
			`5:11: checks.a/b.kind: unsupported kind "rust"`,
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

func TestParseChanged(t *testing.T) {
	got, err := Parse([]byte("version: 1\nchecks:\n  u:\n    kind: go\n    changed:\n      files:\n" +
		"        - {match: [go.mod, go.sum], run: all}\n        - {match: ['**/*.md'], run: none}\n        - {match: ['schema/**'], run: [./db/...]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []FileRule{
		{Match: []string{"go.mod", "go.sum"}, All: true, Packages: []string{}},
		{Match: []string{"**/*.md"}, Packages: []string{}},
		{Match: []string{"schema/**"}, Packages: []string{"./db/..."}},
	}
	if files := got.Checks["u"].Changed.Files; !reflect.DeepEqual(files, want) {
		t.Fatalf("got %+v", files)
	}
}

func TestParseChangedErrors(t *testing.T) {
	const at = "checks.u.changed.files item"
	for in, want := range map[string]string{
		"{other: []}":                               `6:15: checks.u.changed: unknown key "other"`,
		"{files: x}":                                "checks.u.changed.files must be a list of rules",
		"{files: [x]}":                              at + " must be a mapping",
		"{files: [{run: all}]}":                     at + ".match is required",
		"{files: [{match: [a]}]}":                   at + ".run is required",
		"{files: [{match: [], run: all}]}":          at + ".match must not be empty",
		"{files: [{match: [../a], run: all}]}":      at + ".match item must be a glob",
		"{files: [{match: [/a], run: all}]}":        at + ".match item must be a glob",
		"{files: [{match: [a**], run: all}]}":       at + ".match item must be a glob",
		"{files: [{match: ['[a'], run: all}]}":      at + ".match item must be a glob",
		"{files: [{match: [a], run: some}]}":        at + `.run must be "all", "none" or`,
		"{files: [{match: [a], run: []}]}":          at + `.run must be "all", "none" or`,
		"{files: [{match: [a], run: [all]}]}":       at + `.run item must not be "all"`,
		"{files: [{match: [a], run: [-x]}]}":        at + ".run item must not start with '-'",
		"{files: [{match: [a], run: all, if: []}]}": `unknown key "if"`,
	} {
		_, err := Parse([]byte("version: 1\nchecks:\n  u:\n    kind: go\n\n    changed: " + in + "\n"))
		if err == nil || !strings.Contains(err.Error(), want) || !strings.HasPrefix(err.Error(), ".devflow.yaml:6:") {
			t.Errorf("%s: got %v, want %q", in, err, want)
		}
	}
}

func TestParseNode(t *testing.T) {
	got, err := Parse([]byte("version: 1\nchecks:\n  u:\n    commands: {lint: [pnpm, lint]}\n    kind: node\n    dir: web\n" +
		"    vitest: {args: [--silent], shards: 3}\n    changed:\n      files: [{match: ['docs/**'], run: none}]\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Check{
		Kind: KindNode, Dir: "web",
		Commands: map[string][]string{"lint": {"pnpm", "lint"}},
		Vitest:   &Vitest{Args: []string{"--silent"}, Shards: 3},
		Changed:  Changed{Files: []FileRule{{Match: []string{"docs/**"}, Packages: []string{}}}},
	}
	if check := got.Checks["u"]; !reflect.DeepEqual(check, want) {
		t.Fatalf("got %+v", check)
	}
	got, err = Parse([]byte("version: 1\nchecks:\n  u: {kind: node, vitest: {}}\n"))
	if err != nil || got.Checks["u"].Vitest.Shards != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseNodeErrors(t *testing.T) {
	const prefix = "version: 1\nchecks:\n  u:\n"
	for in, want := range map[string]string{
		"    kind: node\n":                                                                        "checks.u needs commands or vitest",
		"    kind: node\n    commands: {}\n":                                                      "checks.u needs commands or vitest",
		"    kind: node\n    vitest: {}\n    packages: [./a]\n":                                   "6:5: checks.u.packages is not a key of kind node",
		"    kind: go\n    vitest: {}\n":                                                          "5:5: checks.u.vitest is not a key of kind go",
		"    commands: {a: [a]}\n    kind: go\n":                                                  "4:5: checks.u.commands is not a key of kind go",
		"    kind: node\n    commands: {vitest: [a]}\n":                                           `invalid command name "vitest"`,
		"    kind: node\n    commands: {a: []}\n":                                                 "checks.u.commands.a must not be empty",
		"    kind: node\n    commands: {a: b}\n":                                                  "checks.u.commands.a must be a list",
		"    kind: node\n    vitest: {shards: 0}\n":                                               "checks.u.vitest.shards must be an integer from 1",
		"    kind: node\n    vitest: {workers: 1}\n":                                              `unknown key "workers"`,
		"    kind: node\n    vitest: {}\n    changed:\n      files: [{match: [a], run: [./a]}]\n": `run must be "all" or "none" for kind node`,
	} {
		if _, err := Parse([]byte(prefix + in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %s", in, err, want)
		}
	}
}

// Every key of either kind is reported with its location, not a panic, when the
// kind is missing or unknown.
func TestParseKeysWithoutKind(t *testing.T) {
	const prefix = "version: 1\nchecks:\n  u:\n"
	for _, key := range []string{
		"dir: a", "packages: [./a]", "args: [a]", "always: [./a]", "record: {tools: {n: [n]}}", "split: {max_groups: 1}",
		"changed: {files: [{match: [a], run: [./a]}]}", "commands: {lint: [a]}", "commands: {vitest: []}", "vitest: {shards: 2}",
	} {
		for kind, want := range map[string]string{
			"":                 "4:5: checks.u.kind is required",
			"    kind: rust\n": `4:11: checks.u.kind: unsupported kind "rust"`,
			"    kind: 1\n":    "4:11: checks.u.kind must be a non-empty string",
		} {
			_, err := Parse([]byte(prefix + kind + "    " + key + "\n"))
			if err == nil || !strings.Contains(err.Error(), ".devflow.yaml:"+want) {
				t.Errorf("%q %q: got %v, want %s", kind, key, err, want)
			}
		}
	}
}

func TestParseOutsideErrors(t *testing.T) {
	const prefix = "version: 1\nchecks:\n  u:\n    kind: go\n    record:\n      outside:\n        - "
	const invalid = ".devflow.yaml:7:11: checks.u.record.outside item must be an absolute path or start with '~/', without '..'"
	const empty = ".devflow.yaml:7:11: checks.u.record.outside item must be a non-empty string"
	for in, want := range map[string]string{
		"a/b": invalid, "./a": invalid, "'~user'": invalid, "'~user/a'": invalid,
		"/a/../b": invalid, "'~/..'": invalid, "..": invalid, "''": empty, "1": empty,
	} {
		_, err := Parse([]byte(prefix + in + "\n"))
		if err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %s", in, err, want)
		}
	}
}

func TestParseLint(t *testing.T) {
	cfg, err := Parse([]byte("version: 1\nlint:\n  exceptions:\n    bodyclose: no HTTP client\n"))
	if err != nil || cfg.Lint.Exceptions["bodyclose"] != "no HTTP client" {
		t.Fatalf("%+v, %v", cfg, err)
	}
	for in, want := range map[string]string{
		"lint: []":                         "2:7: lint must be a mapping",
		"lint: {other: 1}":                 `2:8: lint: unknown key "other"`,
		"lint: {exceptions: [a]}":          "2:20: lint.exceptions must be a mapping",
		"lint: {exceptions: {a: ''}}":      "2:24: lint.exceptions.a must be a non-empty string",
		"lint: {exceptions: {a: ' '}}":     "2:24: lint.exceptions.a must be a non-empty string",
		"lint: {exceptions: {a: 1}}":       "2:24: lint.exceptions.a must be a non-empty string",
		"lint: {exceptions: {a: b, a: c}}": `2:27: lint.exceptions: duplicate key "a"`,
	} {
		_, err := Parse([]byte("version: 1\n" + in + "\n"))
		if err == nil || err.Error() != ".devflow.yaml:"+want {
			t.Errorf("%q: got %v, want %s", in, err, want)
		}
	}
}
