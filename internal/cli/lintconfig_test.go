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
	if out, _ := devflow(t, dir, ExitPass, "lint-config"); out != "" {
		t.Fatal(out)
	}
	write(t, filepath.Join(dir, ".golangci.yml"), strings.Replace(example, "    - bodyclose\n", "", 1))
	write(t, filepath.Join(dir, ".devflow.yaml"), "version: 1\nlint:\n  exceptions:\n    bodyclose: no HTTP client\n")
	if out, _ := devflow(t, dir, ExitPass, "lint-config"); out != "applied exceptions:\nbodyclose: no HTTP client\n" {
		t.Fatal(out)
	}
}
