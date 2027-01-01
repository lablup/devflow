package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// temporaryHome makes a new directory the home directory, keeping the Go caches.
func temporaryHome(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		out, err := exec.Command("go", "env", name).Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(name, strings.TrimSpace(string(out)))
	}
	t.Setenv("GOENV", "off")
	return newHome(t)
}

// newHome makes a new directory the home and configuration directory.
func newHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	// A new home would start a telemetry child that outlives the test.
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	writeAll(t, config, map[string]string{"go/telemetry/mode": "off"})
	return home
}

func remove(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

// outsideConfig is a check of ./p with the paths of `record.outside`.
func outsideConfig(paths ...string) string {
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = fmt.Sprintf("%q", p)
	}
	return "version: 1\nchecks:\n  unit:\n    kind: go\n    packages: [./p]\n" +
		"    record:\n      env: [HOME]\n      outside: [" + strings.Join(quoted, ", ") + "]\n"
}

// homeTest is a test that runs body, where home("x") is the path of x in the
// home directory.
func homeTest(body string) string {
	return "package p\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n\t\"testing\"\n)\n\n" +
		"func home(name string) string {\n\th, _ := os.UserHomeDir()\n\treturn filepath.Join(h, name)\n}\n\n" +
		"func Test(t *testing.T) {\n" + body + "\n}\n"
}

// recorded plans every target, runs and records it, and expects the next plan
// to leave it out.
func (c *cycle) recorded() {
	c.t.Helper()
	c.plan("--all")
	targets, out := c.run(ExitPass)
	if got := targets["p"].NotRecorded; got != "" {
		c.t.Fatal(got, out)
	}
	c.record()
	expect(c.t, c.plan())
}

func TestOutsidePaths(t *testing.T) {
	home := temporaryHome(t)
	writeAll(t, home, map[string]string{".postgresql/root.crt": "root-content"})
	// The paths that pgx looks at.
	paths := []string{
		"~/.pgpass", "~/.postgresql/postgresql.crt", "~/.postgresql/postgresql.key", "~/.postgresql/root.crt",
		"/var/run/postgresql", "/private/tmp", "/tmp",
	}
	c := newCycle(t, map[string]string{
		".devflow.yaml": outsideConfig(paths...),
		"p/p_test.go": homeTest(`	for _, name := range []string{".pgpass", ".postgresql/postgresql.crt", ".postgresql/postgresql.key", ".postgresql/root.crt"} {
		os.Stat(home(name))
		os.ReadFile(home(name))
	}
	for _, dir := range []string{"/var/run/postgresql", "/private/tmp", "/tmp"} {
		os.Stat(dir)
	}`),
	})
	c.recorded()
	data, err := os.ReadFile(filepath.Join(c.work, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"~/.pgpass"`) || strings.Contains(string(data), home) {
		t.Fatalf("plan:\n%s", data)
	}

	pass, root := filepath.Join(home, ".pgpass"), filepath.Join(home, ".postgresql", "root.crt")
	write(t, pass, "one")
	expect(t, c.plan(), "p")
	c.recorded()
	write(t, pass, "two")
	expect(t, c.plan(), "p")
	c.recorded()
	if err := os.Chmod(pass, 0o755); err != nil {
		t.Fatal(err)
	}
	expect(t, c.plan(), "p")
	remove(t, pass)
	// The state of the first pass again.
	expect(t, c.plan())
	remove(t, root)
	expect(t, c.plan(), "p")
	c.recorded()
}

func TestOutsideDirectory(t *testing.T) {
	home := temporaryHome(t)
	c := newCycle(t, map[string]string{
		".devflow.yaml": outsideConfig("~/dir"),
		"p/p_test.go":   homeTest(`	os.Stat(home("dir"))`),
	})
	c.recorded()
	dir := filepath.Join(home, "dir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	expect(t, c.plan(), "p")
	c.recorded()
	write(t, filepath.Join(dir, "a"), "1")
	expect(t, c.plan())
}

func TestOutsideNotRecorded(t *testing.T) {
	home := temporaryHome(t)
	writeAll(t, home, map[string]string{"file": "x", "dir/child": "x", "other": "x"})
	symlink(t, home, "file", "alias")
	for name, body := range map[string]string{
		"path not listed":   `os.ReadFile(home("other"))`,
		"missing":           `os.Stat(home("absent"))`,
		"lists a directory": `os.ReadDir(home("dir"))`,
		"below a directory": `os.ReadFile(home("dir/child"))`,
		"another link":      `os.ReadFile(home("alias"))`,
	} {
		t.Run(name, func(t *testing.T) {
			c := newCycle(t, map[string]string{
				".devflow.yaml": outsideConfig("~/file", "~/dir"),
				"p/p_test.go":   homeTest("\t" + body),
			})
			c.plan()
			targets, out := c.run(ExitPass)
			if got := targets["p"].NotRecorded; got != "reads a path outside the repository" {
				t.Fatalf("%q", got)
			}
			if strings.Contains(out, home) {
				t.Fatal(out)
			}
			c.record()
			expect(t, c.plan(), "p")
		})
	}
}

func TestOutsideLinks(t *testing.T) {
	home := temporaryHome(t)
	writeAll(t, home, map[string]string{"real/file": "one", "real/pass": "one"})
	symlink(t, home, "real", "linked")
	symlink(t, home, "real/pass", "pass")
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	// Through a linked directory and a linked file, by the written and by the
	// resolved names, and missing files below a linked directory.
	c := newCycle(t, map[string]string{
		".devflow.yaml": outsideConfig("~/linked/file", "~/pass", "~/linked/absent"),
		"p/p_test.go": homeTest(fmt.Sprintf(`	for _, path := range []string{home("linked/file"), home("pass"), %q, %q} {
		os.Stat(path)
		if _, err := os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
	}
	os.Lstat(home("pass"))
	os.Stat(home("linked/absent"))
	os.ReadFile(home("linked/absent"))`, filepath.Join(resolved, "real", "file"), filepath.Join(resolved, "real", "pass"))),
	})
	c.recorded()
	for _, name := range []string{"real/file", "real/pass", "real/absent"} {
		write(t, filepath.Join(home, name), "two")
		expect(t, c.plan(), "p")
		c.recorded()
	}
}

func TestOutsideLinkTargets(t *testing.T) {
	home := temporaryHome(t)
	writeAll(t, home, map[string]string{"a/file": "same", "b/file": "same"})
	symlink(t, home, "a/file", "link")
	symlink(t, home, "a", "dir")
	c := newCycle(t, map[string]string{
		".devflow.yaml": outsideConfig("~/link", "~/dir/file"),
		"p/p_test.go":   homeTest(`	os.ReadFile(home("link"))`),
	})
	c.recorded()
	for _, change := range []struct{ name, target string }{{"link", "b/file"}, {"dir", "b"}} {
		remove(t, filepath.Join(home, change.name))
		symlink(t, home, change.target, change.name)
		expect(t, c.plan(), "p")
		c.recorded()
	}
	remove(t, filepath.Join(home, "link"))
	write(t, filepath.Join(home, "link"), "same")
	expect(t, c.plan(), "p")
}

// The state when the inputs were hashed decides, not the one after the tests.
func TestOutsideKindWhenHashed(t *testing.T) {
	home := temporaryHome(t)
	for name, body := range map[string]string{
		"removed directory": "\tos.ReadDir(home(\"dir\"))\n\tos.Remove(home(\"dir\"))",
		"created directory": "\tos.Mkdir(home(\"new\"), 0o755)\n\tos.ReadDir(home(\"new\"))",
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.MkdirAll(filepath.Join(home, "dir"), 0o755); err != nil {
				t.Fatal(err)
			}
			c := newCycle(t, map[string]string{
				".devflow.yaml": outsideConfig("~/dir", "~/new"),
				"p/p_test.go":   homeTest(body),
			})
			c.plan()
			targets, _ := c.run(ExitPass)
			if got := targets["p"].NotRecorded; got != "reads a path outside the repository" {
				t.Fatalf("%q", got)
			}
		})
	}
}

func TestOutsideErrors(t *testing.T) {
	home := temporaryHome(t)
	c := newCycle(t, map[string]string{"schema/a.sql": "", "p/p_test.go": homeTest("")})
	symlink(t, home, filepath.Join(c.dir, "schema"), "into")
	symlink(t, c.dir, home, "out")
	planWith := func(code int, path string) string {
		t.Helper()
		writeAll(t, c.dir, map[string]string{".devflow.yaml": outsideConfig(path)})
		_, errOut := devflow(t, c.dir, code, "plan", "--check", "unit", "--out", filepath.Join(c.work, "plan.json"))
		return errOut
	}
	for _, path := range []string{c.dir, filepath.Join(c.dir, "schema", "a.sql"), filepath.Join(c.dir, "absent"), "~/into/a.sql", filepath.Join(c.dir, "out")} {
		want := fmt.Sprintf("record outside path %q is inside the repository: use record.files", path)
		if errOut := planWith(ExitError, path); !strings.Contains(errOut, want) {
			t.Errorf("%s: %s", path, errOut)
		}
	}

	// Neither a loop of links, a link to nothing nor an unreadable file can be hashed.
	symlink(t, home, "loop", "loop")
	symlink(t, home, "nowhere", "dangling")
	writeAll(t, home, map[string]string{"secret": "secret-content"})
	if err := os.Chmod(filepath.Join(home, "secret"), 0); err != nil {
		t.Fatal(err)
	}
	unreadable := []string{"~/loop", "~/dangling", "~/dangling/below", os.DevNull}
	if os.Geteuid() != 0 {
		unreadable = append(unreadable, "~/secret")
	}
	for _, path := range unreadable {
		errOut := planWith(ExitPass, path)
		want := "devflow: " + module + "/p is not hashed: " + path + " cannot be hashed\n"
		if !strings.Contains(errOut, want) || strings.Contains(errOut, home) {
			t.Errorf("%s: %s", path, errOut)
		}
		if p := readPlan(t, filepath.Join(c.work, "plan.json")); p.Groups[0].Targets[0].Hash != "" {
			t.Errorf("%s: hashed", path)
		}
	}

	// Only "~" needs the home directory.
	t.Setenv("HOME", "")
	want := `record outside path "~/x": the home directory is unknown`
	if errOut := planWith(ExitError, "~/x"); !strings.Contains(errOut, want) {
		t.Error(errOut)
	}
	planWith(ExitPass, "/tmp")
}

func TestOutsideHashAcrossHomes(t *testing.T) {
	temporaryHome(t)
	config := outsideConfig("~/file", "~/link")
	c := newCycle(t, map[string]string{"p/p_test.go": homeTest("")})
	hash := func(config string) string {
		t.Helper()
		home := newHome(t)
		writeAll(t, home, map[string]string{"file": "same", "real": "same"})
		symlink(t, home, "real", "link")
		writeAll(t, c.dir, map[string]string{".devflow.yaml": config})
		return c.plan().Groups[0].Targets[0].Hash
	}
	without := strings.Replace(config, "      env: [HOME]\n", "", 1)
	if a, b := hash(without), hash(without); a == "" || a != b {
		t.Errorf("without HOME in record.env: %q, %q", a, b)
	}
	if a, b := hash(config), hash(config); a == "" || a == b {
		t.Errorf("with HOME in record.env: %q, %q", a, b)
	}
}
