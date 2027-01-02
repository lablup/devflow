// Package config reads .devflow.yaml, the per-repository devflow settings.
package config

import (
	"regexp"
	"slices"
)

// FileName is the configuration file at the repository root.
const FileName = ".devflow.yaml"

// Version is the supported configuration version.
const Version = 1

// Check kinds.
const (
	KindGo      = "go"
	KindNode    = "node"
	KindCommand = "command"
)

// Values of Check.Scope: what the changed files select.
const (
	ScopeTests    = "tests"
	ScopePackages = "packages"
	ScopeAll      = "all"
)

// Values of Check.Pass: the arguments a command check adds to its command.
const (
	PassFiles    = "files"
	PassPackages = "packages"
	PassNone     = "none"
)

// Config is the content of .devflow.yaml.
type Config struct {
	Version int
	Repo    Repo
	Checks  map[string]Check
	Lint    Lint
}

// Lint holds the settings of `devflow lint-config`.
type Lint struct {
	// Exceptions maps the name of a shared lint rule that the repository does
	// not follow to the reason. The names are not validated here.
	Exceptions map[string]string
}

// Repo holds the repository settings.
type Repo struct {
	MergeBases     []string
	RequiredChecks []string
}

// Check is one verification of the repository.
//
// Packages, Args, Always, Record and Split are for the go kind only, Commands
// and Vitest for the node kind only, Command, Files, Exclude and Pass for the
// command kind only. Changed is not for the command kind.
type Check struct {
	Kind string
	// Dir is the module or package directory, relative to the repository root.
	Dir string
	// Default marks a default check. Config.DefaultChecks applies it.
	Default bool
	// Scope is ScopeTests, ScopePackages or ScopeAll. It is empty if the file
	// does not give it, which means ScopePackages.
	Scope    string
	Packages []string
	// Args are added to `go test`.
	Args []string
	// Always holds `go list` patterns of targets that run every time and are
	// never recorded.
	Always []string
	// Record holds the inputs of the targets that the sources do not show.
	Record Record
	// Split is how the targets are divided into groups.
	Split Split
	// Changed is how the scope of changed files selects targets.
	Changed Changed
	// Commands maps a name to a command that runs in Dir.
	Commands map[string][]string
	// Vitest is nil for a check that runs no Vitest tests.
	Vitest *Vitest
	// Command runs in Dir without a shell.
	Command []string
	// Files and Exclude are globs relative to the repository root. The targets
	// are the files below Dir that match Files and not Exclude.
	Files   []string
	Exclude []string
	// Pass is PassFiles, PassPackages or PassNone.
	Pass string
}

// DefaultChecks returns the sorted names of the checks marked as default, or of
// every check if none is marked.
func (c *Config) DefaultChecks() []string {
	every, marked := []string{}, []string{}
	for name, check := range c.Checks {
		every = append(every, name)
		if check.Default {
			marked = append(marked, name)
		}
	}
	if len(marked) == 0 {
		marked = every
	}
	slices.Sort(marked)
	return marked
}

// Vitest is how the Vitest tests of a check run.
type Vitest struct {
	// Args are added to the Vitest command.
	Args []string
	// Shards is the number of shards of a run of every test, at least 1.
	Shards int
}

// Changed holds the settings of the `changed` scope.
type Changed struct {
	// Files are the rules for changed files that belong to no package. The
	// first rule that matches a file applies to it.
	Files []FileRule
}

// FileRule says what to run for the files it matches.
type FileRule struct {
	// Match are globs relative to the repository root. "**" stands for any
	// number of directories.
	Match []string
	// All runs every target. Otherwise the targets matching Packages run.
	All bool
	// Packages are `go list` patterns. Without All and Packages nothing runs.
	Packages []string
}

// Split limits the number of groups of a check.
type Split struct {
	// MaxGroups is the largest number of groups, at least 1.
	MaxGroups int
	// TargetMinutes is the run time a group aims at, more than 0.
	TargetMinutes float64
}

// Defaults of Split.
const (
	DefaultMaxGroups     = 4
	DefaultTargetMinutes = 7
)

// Record is what a pass record depends on besides the sources.
type Record struct {
	// Env are names of environment variables.
	Env []string
	// Files are globs of files, relative to the repository root.
	Files []string
	// Tools maps a tool name to the command that prints its version.
	Tools map[string][]string
	// AllowSkips are tests, as <import path>.<test name>, that may be skipped
	// in a recorded pass.
	AllowSkips []string
	// Outside are paths outside the repository that tests may read: absolute,
	// or starting with "~" for the home directory. They are not globs.
	Outside []string
}

// VitestTarget is the target name of the Vitest tests, which no command may have.
const VitestTarget = "vitest"

// maxShards is the most jobs one GitHub matrix holds.
const maxShards = 256

var checkName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// ValidCheckName reports whether name is usable as a check name and a file name.
func ValidCheckName(name string) bool {
	return checkName.MatchString(name)
}
