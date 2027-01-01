package scope

import (
	"reflect"
	"testing"

	"github.com/lablup/devflow/config"
)

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		glob, file string
		want       bool
	}{
		{"go.mod", "go.mod", true},
		{"go.mod", "sub/go.mod", false},
		{"**/go.mod", "go.mod", true},
		{"**/go.mod", "a/b/go.mod", true},
		{"docs/*", "docs/a.md", true},
		{"docs/*", "docs/a/b.md", false},
		{"docs/**", "docs/a/b.md", true},
		{"docs/**", "docs", false},
		{"a/**/z", "a/z", true},
		{"a/**/z", "a/b/c/z", true},
		{"a/**/z", "b/z", false},
		{"**", ".github/x", true},
		{"**/*.md", "a/b.go", false},
	} {
		if got := Match(tc.glob, tc.file); got != tc.want {
			t.Errorf("Match(%q, %q) = %v", tc.glob, tc.file, got)
		}
	}
}

func TestSelect(t *testing.T) {
	head := []Package{
		{Name: "a", Dir: "a", Files: []string{"a/a.go", "shared/x.txt"}},
		{Name: "b", Dir: "b", Files: []string{"b/b.s", "shared/x.txt"}},
		{Name: "root", Dir: "."},
	}
	base := []Package{{Name: "gone", Dir: "gone", Files: []string{"gone/gone.go", "a/old.s"}}}
	headCommit := Commit{Packages: head, Targets: []string{"a", "b", "root"}}
	baseCommit := Commit{Packages: base, Targets: []string{"gone"}}
	rules := []config.FileRule{
		{Match: []string{"ci/*"}, All: true},
		{Match: []string{"**/*.md"}},
		{Match: []string{"**"}, Packages: []string{"./r"}},
	}
	for _, tc := range []struct {
		name    string
		changes []Change
		want    Result
	}{
		{"go file not listed", []Change{{Path: "a/_x.go"}}, Result{Packages: []string{"a"}}},
		{"go file of the root", []Change{{Path: "main.go"}}, Result{Packages: []string{"root"}}},
		{"listed in two packages", []Change{{Path: "shared/x.txt"}}, Result{Packages: []string{"a", "b"}}},
		{"testdata", []Change{{Path: "a/testdata/d/e.go"}}, Result{Packages: []string{"a"}}},
		{"other file of a package", []Change{{Path: "a/README.md"}, {Path: "a/x.yaml"}}, Result{Patterns: []string{"./r"}}},
		{"first rule", []Change{{Path: "ci/a.md"}}, Result{All: []string{"ci/a.md"}}},
		{"removed package", []Change{{Path: "gone/gone.go", Deleted: true}, {Path: "gone/testdata/x", Deleted: true}}, Result{}},
		{"deleted file of a remaining package", []Change{{Path: "a/old.s", Deleted: true}}, Result{}},
		{"base is for deletions", []Change{{Path: "a/old.s"}}, Result{Patterns: []string{"./r"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Select(tc.changes, headCommit, baseCommit, rules); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
	got := Select([]Change{{Path: "z"}}, headCommit, Commit{}, nil)
	if !reflect.DeepEqual(got.Unmatched, []string{"z"}) {
		t.Fatalf("got %+v", got)
	}
}
