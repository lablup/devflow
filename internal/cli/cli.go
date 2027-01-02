// Package cli implements the devflow commands, one file per command.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/lablup/devflow/config"
	"github.com/lablup/devflow/internal/gitrepo"
)

// Exit codes.
const (
	ExitPass  = 0
	ExitFail  = 1
	ExitError = 2 // usage, configuration or input error
)

// errFailed marks a failed check, already reported to the user.
var errFailed = errors.New("check failed")

type env struct {
	dir            string
	stdout, stderr io.Writer
	now            func() time.Time
}

// path resolves a path argument against the working directory.
func (e env) path(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(e.dir, p)
}

var commands = map[string]func(env, []string) error{
	"plan":   planCommand,
	"run":    runCommand,
	"build":  buildCommand,
	"gate":   gateCommand,
	"record": recordCommand,
	"verify": verifyCommand,

	"lint-config": lintConfigCommand,
	// Used by `devflow run` only.
	testExec: testExecCommand,
}

const usage = "usage: devflow <plan|run|build|gate|record|verify|lint-config> [flags]"

// Run executes a command line in dir and returns the exit code.
func Run(dir string, args []string, stdout, stderr io.Writer) int {
	return run(env{dir: dir, stdout: stdout, stderr: stderr, now: time.Now}, args)
}

func run(e env, args []string) int {
	stderr := e.stderr
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return ExitError
	}
	command, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "devflow: unknown command %q\n%s\n", args[0], usage)
		return ExitError
	}
	err := command(e, args[1:])
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return ExitPass
	case errors.Is(err, errFailed):
		return ExitFail
	}
	var invalid config.Errors
	if errors.As(err, &invalid) {
		fmt.Fprintln(stderr, invalid)
	} else {
		fmt.Fprintf(stderr, "devflow %s: %v\n", args[0], err)
	}
	return ExitError
}

// parse parses the flags of a command. Flags named in required must be given,
// and no flag may be given an empty value.
func (e env) parse(fs *flag.FlagSet, args []string, required ...string) error {
	if err := e.parseFlags(fs, args, required...); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return nil
}

// parseFlags is parse for a command that takes arguments after its flags.
func (e env) parseFlags(fs *flag.FlagSet, args []string, required ...string) error {
	fs.SetOutput(e.stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return errors.New("invalid arguments")
	}
	given := map[string]bool{}
	var empty error
	fs.Visit(func(f *flag.Flag) {
		given[f.Name] = true
		if f.Value.String() == "" {
			empty = fmt.Errorf("--%s must not be empty", f.Name)
		}
	})
	if empty != nil {
		return empty
	}
	for _, name := range required {
		if !given[name] {
			return fmt.Errorf("--%s is required", name)
		}
	}
	return nil
}

// checkout is the repository that devflow runs in.
type checkout struct {
	root, commit string
}

func (e env) checkout() (checkout, error) {
	var c checkout
	var err error
	if c.root, err = gitrepo.Root(e.dir); err != nil {
		return c, err
	}
	c.commit, err = gitrepo.Head(c.root)
	return c, err
}

// repository is the checkout and the settings of one check.
type repository struct {
	checkout
	check config.Check
}

func (e env) repository(configRef, check string) (repository, error) {
	var r repository
	var err error
	if r.checkout, err = e.checkout(); err != nil {
		return r, err
	}
	cfg, fallback, err := config.Load(r.root, configRef)
	if fallback {
		fmt.Fprintf(e.stderr, "devflow: %s not found at %q, using the working tree file\n", config.FileName, configRef)
	}
	if err != nil {
		return r, err
	}
	var ok bool
	if r.check, ok = cfg.Checks[check]; !ok {
		return r, fmt.Errorf("check %q is not defined in %s", check, config.FileName)
	}
	return r, nil
}
