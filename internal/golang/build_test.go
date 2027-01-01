package golang

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBuildFlags(t *testing.T) {
	args := []string{
		"-race", "-run", "TestX", "-v", "--tags", "a,b", "-ldflags=-s", "-count=1", "-n",
		"-coverprofile=c.out", "-o", "x", "-gcflags", "-N", "./extra", "-args", "-tags=c",
	}
	want := []string{"-race", "--tags", "a,b", "-ldflags=-s", "-gcflags", "-N"}
	if got := BuildFlags(args); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func module(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module example.com/m\n\ngo 1.27.0\n"
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// go list -e stops at a directory it cannot read and leaves out what follows.
func TestListUnreadableDirectory(t *testing.T) {
	dir := module(t, map[string]string{"a/a.go": "package a\n", "b/b.go": "package b\n", "c/c.go": "package c\n"})
	closed := filepath.Join(dir, "b")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(closed, 0o755) })
	if _, err := os.ReadDir(closed); err == nil {
		t.Skip("the directory is readable to this user")
	}
	for name, call := range map[string]func() error{
		"List":     func() error { _, err := List(dir, nil, []string{"./..."}, io.Discard); return err },
		"Packages": func() error { _, err := Packages(dir, nil, []string{"./..."}, io.Discard); return err },
		"Build":    func() error { _, err := Build(dir, []string{"./..."}, nil, io.Discard, io.Discard); return err },
	} {
		if err := call(); err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestListKeepsBrokenPackages(t *testing.T) {
	dir := module(t, map[string]string{"a/a.go": "package a\n", "b/b.go": "broken\n"})
	got, err := List(dir, nil, []string{"./..."}, io.Discard)
	if err != nil || !slices.Equal(got, []string{"example.com/m/a", "example.com/m/b"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestBuild(t *testing.T) {
	dir := module(t, map[string]string{
		"cmd/main.go":    "package main\n\nfunc main() {}\n",
		"only/a_test.go": "package only\n",
		"tagged/a.go":    "package tagged\n",
		"tagged/b.go":    "//go:build broken\n\npackage tagged\n\nconst B int = \"b\"\n",
	})
	build := func(args []string, patterns ...string) string {
		t.Helper()
		failure, err := Build(dir, patterns, args, io.Discard, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		return failure
	}
	// A single main package is not written out.
	if got := build(nil, "./cmd"); got != "" {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(dir, "cmd", "cmd")); err == nil {
		t.Fatal("the executable was written")
	}
	if _, err := os.Stat(filepath.Join(dir, "cmd.test")); err == nil {
		t.Fatal("a file was written")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 4 {
		t.Fatalf("files in the module: %v, %v", entries, err)
	}
	for _, patterns := range [][]string{{"./only"}, {"./only", "./cmd"}, {"./..."}} {
		if got := build(nil, patterns...); got != "" {
			t.Fatalf("%v: %s", patterns, got)
		}
	}
	if got := build([]string{"-run", "X", "-tags", "broken"}, "./..."); got == "" {
		t.Fatal("the build tags were not used")
	}
}
