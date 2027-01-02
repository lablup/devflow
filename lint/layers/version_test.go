package layers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("go.mod", "module example.com/app\n")
	write("layers.yaml", "layers: [one]\n")
	write("one.yaml", "layer: one\n")
	executable := write("lint", "code")
	workDir := filepath.Join(root, "sub")
	if err := os.Mkdir(workDir, 0o700); err != nil {
		t.Fatal(err)
	}
	get := func() string {
		t.Helper()
		v, err := version("v1.2.3", "layers.yaml", workDir, executable)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	first := get()
	if !strings.HasPrefix(first, "v1.2.3+bin.") {
		t.Errorf("version = %q", first)
	}
	if again := get(); again != first {
		t.Errorf("nothing changed: %q, then %q", first, again)
	}
	seen := map[string]bool{first: true}
	for _, change := range [][2]string{
		{"lint", "new code"},
		{"one.yaml", "layer: one\n# a comment\n"},
		{"two.yaml", "layer: one\n"},
		{"layers.yaml", "layers: [one, two]\n"},
	} {
		write(change[0], change[1])
		v := get()
		if seen[v] {
			t.Errorf("%s changed and the version did not", change[0])
		}
		seen[v] = true
	}
}

// Version hashes the running executable and finds the module from the working directory.
func TestVersionOfThisProcess(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Version("v1", "lint/layers/testdata/layers.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want, err := version("v1", "lint/layers/testdata/layers.yaml", ".", executable)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("Version() = %q, want %q", got, want)
	}
}
