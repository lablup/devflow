package cli

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lablup/devflow/config"
	"github.com/lablup/devflow/internal/gitrepo"
	"github.com/lablup/devflow/internal/lintconfig"
)

// golangciFile is the golangci-lint configuration at the repository root.
const golangciFile = ".golangci.yml"

// lintConfigCommand compares a golangci-lint configuration with the shared
// rules, with the exceptions of the working tree .devflow.yaml.
func lintConfigCommand(e env, args []string) error {
	flags := flag.NewFlagSet("devflow lint-config", flag.ContinueOnError)
	file := flags.String("config", "", "golangci-lint configuration `file` (default "+golangciFile+" at the repository root)")
	if err := e.parse(flags, args); err != nil {
		return err
	}
	root, err := gitrepo.Root(e.dir)
	if err != nil {
		return err
	}
	exceptions, err := lintExceptions(root)
	if err != nil {
		return err
	}
	path := filepath.Join(root, golangciFile)
	if *file != "" {
		path = e.path(*file)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	report, err := lintconfig.Compare(data, exceptions)
	if err != nil {
		return err
	}
	for _, line := range report.Failures {
		fmt.Fprintln(e.stdout, line)
	}
	if len(report.Exceptions) > 0 {
		fmt.Fprintln(e.stdout, "applied exceptions:")
		for _, line := range report.Exceptions {
			fmt.Fprintln(e.stdout, line)
		}
	}
	if len(report.Failures) > 0 {
		return errFailed
	}
	return nil
}

// lintExceptions reads lint.exceptions. Without .devflow.yaml there are none.
func lintExceptions(root string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(root, config.FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cfg, err := config.Parse(data)
	if err != nil {
		return nil, err
	}
	return cfg.Lint.Exceptions, nil
}
