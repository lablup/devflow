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

const (
	// golangciFile is the golangci-lint configuration at the repository root.
	golangciFile = ".golangci.yml"
	goModFile    = "go.mod"
)

// lintConfigCommand compares a golangci-lint configuration and version with the
// shared rules, with the exceptions of the working tree .devflow.yaml.
func lintConfigCommand(e env, args []string) error {
	flags := flag.NewFlagSet("devflow lint-config", flag.ContinueOnError)
	file := flags.String("config", "", "golangci-lint configuration `file` (default "+golangciFile+" at the repository root)")
	modFile := flags.String("go-mod", "", "`file` that requires golangci-lint (default the nearest "+goModFile+" up to the repository root)")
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
	goMod, err := e.readGoMod(root, *modFile)
	if err != nil {
		return err
	}
	report, err := lintconfig.Compare(data, goMod, exceptions)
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

// readGoMod reads file, or without one the go.mod nearest to the working
// directory, which is named relative to the repository root.
func (e env) readGoMod(root, file string) (lintconfig.GoMod, error) {
	name, path := file, e.path(file)
	if file == "" {
		var err error
		if name, err = findGoMod(root, e.dir); err != nil {
			return lintconfig.GoMod{}, err
		}
		path = filepath.Join(root, name)
	}
	data, err := os.ReadFile(path)
	return lintconfig.GoMod{Path: name, Data: data}, err
}

// findGoMod returns the path, relative to root, of the go.mod in dir or in the
// closest directory above it that is still in root.
func findGoMod(root, dir string) (string, error) {
	// git gives the root without symbolic links.
	resolved, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if resolved, err = filepath.EvalSymlinks(resolved); err != nil {
		return "", err
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil {
		return "", err
	}
	for ; ; rel = filepath.Dir(rel) {
		name := filepath.Join(rel, goModFile)
		_, err := os.Stat(filepath.Join(root, name))
		switch {
		case err == nil:
			return name, nil
		case !errors.Is(err, fs.ErrNotExist):
			return "", err
		case rel == ".":
			return "", errors.New("no go.mod from the working directory up to the repository root; name it with --go-mod")
		}
	}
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
