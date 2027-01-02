package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintConfig(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	module := filepath.Join(dir, "module")
	if err := os.Mkdir(module, 0o755); err != nil {
		t.Fatal(err)
	}
	// Without a configuration file.
	write(t, filepath.Join(dir, "go.mod"), lintGoMod("v2.16.0"))
	devflow(t, dir, ExitError, "lint-config")

	write(t, filepath.Join(dir, ".golangci.yml"), "version: \"2\"\n")
	out, _ := devflow(t, module, ExitFail, "lint-config")
	if !strings.HasPrefix(out, "gofmt: not in formatters.enable; add it\ngoimports: ") || strings.Contains(out, "exceptions") {
		t.Fatal(out)
	}

	// --config is relative to the working directory.
	write(t, filepath.Join(module, "lint.yml"), "version: \"2\"\nformatters: {enable: [gofmt, goimports]}\n")
	write(t, filepath.Join(dir, ".devflow.yaml"), "version: 1\nlint:\n  exceptions:\n    bodyclose: no HTTP client\n")
	out, _ = devflow(t, module, ExitFail, "lint-config", "--config", "lint.yml")
	if strings.Contains(out, "gofmt:") || !strings.HasSuffix(out, "applied exceptions:\nbodyclose: no HTTP client\n") {
		t.Fatal(out)
	}

	write(t, filepath.Join(dir, ".devflow.yaml"), "version: 1\nlint:\n  exceptions:\n    unknown: x\n")
	_, errOut := devflow(t, dir, ExitError, "lint-config")
	if !strings.Contains(errOut, `unknown rule "unknown"`) {
		t.Fatal(errOut)
	}
	write(t, filepath.Join(dir, ".devflow.yaml"), "version: 1\nlint:\n  exceptions:\n    bodyclose: \"\"\n")
	_, errOut = devflow(t, dir, ExitError, "lint-config")
	if !strings.Contains(errOut, ".devflow.yaml:4:16: lint.exceptions.bodyclose must be a non-empty string") {
		t.Fatal(errOut)
	}
	devflow(t, dir, ExitError, "lint-config", "extra")
}

func lintGoMod(version string) string {
	return "module example.com/app\n\nrequire github.com/golangci/golangci-lint/v2 " + version + " // indirect\n"
}

func TestLintConfigGoMod(t *testing.T) {
	outer := t.TempDir()
	dir := filepath.Join(outer, "repo")
	below := filepath.Join(dir, "module", "below")
	if err := os.MkdirAll(below, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q")
	data, err := os.ReadFile("../../docs/lint-rules.md")
	if err != nil {
		t.Fatal(err)
	}
	_, example, _ := strings.Cut(string(data), "```yaml\n")
	example, _, _ = strings.Cut(example, "```")
	write(t, filepath.Join(dir, ".golangci.yml"), example)

	// A go.mod above the repository root is not read.
	write(t, filepath.Join(outer, "go.mod"), lintGoMod("v2.16.0"))
	if _, errOut := devflow(t, below, ExitError, "lint-config"); !strings.Contains(errOut, "no go.mod") {
		t.Fatal(errOut)
	}
	devflow(t, dir, ExitError, "lint-config", "--go-mod", "absent.mod")

	// The nearest go.mod is read, also through a symbolic link.
	write(t, filepath.Join(dir, "go.mod"), lintGoMod("v2.16.0"))
	devflow(t, below, ExitPass, "lint-config")
	write(t, filepath.Join(dir, "module", "go.mod"), lintGoMod("v2.15.0"))
	link := filepath.Join(outer, "link")
	if err := os.Symlink(below, link); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{below, link} {
		out, _ := devflow(t, from, ExitFail, "lint-config")
		if want := "golangci-version: " + filepath.Join("module", "go.mod") + " requires golangci-lint v2.15.0; require v2.16.0\n"; out != want {
			t.Fatal(out)
		}
	}

	// --go-mod is relative to the working directory.
	write(t, filepath.Join(below, "tools.mod"), "module example.com/tools\n")
	out, _ := devflow(t, below, ExitFail, "lint-config", "--go-mod", "tools.mod")
	if !strings.HasPrefix(out, "golangci-version: tools.mod does not require ") {
		t.Fatal(out)
	}
	devflow(t, below, ExitPass, "lint-config", "--go-mod", filepath.Join(dir, "go.mod"))

	write(t, filepath.Join(below, "tools.mod"), "broken\n")
	if _, errOut := devflow(t, below, ExitError, "lint-config", "--go-mod", "tools.mod"); !strings.Contains(errOut, "tools.mod:1:") {
		t.Fatal(errOut)
	}
}

// A repository whose every difference has an exception passes and lists them.
func TestLintConfigPasses(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	data, err := os.ReadFile("../../docs/lint-rules.md")
	if err != nil {
		t.Fatal(err)
	}
	_, example, _ := strings.Cut(string(data), "```yaml\n")
	example, _, _ = strings.Cut(example, "```")
	write(t, filepath.Join(dir, ".golangci.yml"), example)
	write(t, filepath.Join(dir, "go.mod"), lintGoMod("v2.16.0"))
	if out, _ := devflow(t, dir, ExitPass, "lint-config"); out != "" {
		t.Fatal(out)
	}
	write(t, filepath.Join(dir, ".golangci.yml"), strings.Replace(example, "    - bodyclose\n", "", 1))
	write(t, filepath.Join(dir, ".devflow.yaml"), "version: 1\nlint:\n  exceptions:\n    bodyclose: no HTTP client\n")
	if out, _ := devflow(t, dir, ExitPass, "lint-config"); out != "applied exceptions:\nbodyclose: no HTTP client\n" {
		t.Fatal(out)
	}
}
