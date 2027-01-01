// Package plan defines the plan: the targets of a check, split into groups.
package plan

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lablup/devflow/config"
	"github.com/lablup/devflow/internal/golang"
	"github.com/lablup/devflow/internal/jsonfile"
)

// Version is the plan format version.
const Version = 5

// Plan is the output of `devflow plan`.
type Plan struct {
	Version int    `json:"version"`
	Check   string `json:"check"`
	Commit  string `json:"commit"`
	Reason  string `json:"reason"`
	// Kind, Dir, Args, Node and Command are how `devflow run` executes the
	// targets.
	Kind string   `json:"kind"`
	Dir  string   `json:"dir"`
	Args []string `json:"args"`
	// Build holds the `go list` patterns that `devflow build` builds.
	Build []string `json:"build"`
	// Record is what the target hashes include besides the sources.
	Record Record  `json:"record"`
	Groups []Group `json:"groups"`
	// Recorded lists the targets skipped because of a pass record.
	Recorded []string `json:"recorded"`
	// Node is set for the node kind only.
	Node *Node `json:"node,omitempty"`
	// Command is set for the command kind only.
	Command *Command `json:"command,omitempty"`
}

// Command is how the target of a command check runs.
type Command struct {
	Command []string `json:"command"`
	// Args are added to Command: "." or paths starting with "./", relative to
	// the directory of the check.
	Args []string `json:"args"`
}

// Node is how the targets of a node check run.
type Node struct {
	// Commands maps a target name to its command.
	Commands map[string][]string `json:"commands"`
	// Vitest is null if the check runs no Vitest tests.
	Vitest *Vitest `json:"vitest"`
}

// Vitest is how the Vitest targets run.
type Vitest struct {
	Args []string `json:"args"`
	// Shards is the number of Vitest targets.
	Shards int `json:"shards"`
	// Related are the changed sources, relative to the repository root. Only
	// their tests run. Empty runs every test.
	Related []string `json:"related"`
	// Files, relative to the repository root, are the only test files that
	// run.
	Files []string `json:"files,omitempty"`
}

// VitestTarget is the name of the target of shard i, of n shards.
func VitestTarget(i, n int) string {
	if n == 1 {
		return config.VitestTarget
	}
	return fmt.Sprintf("%s:%d/%d", config.VitestTarget, i, n)
}

// Record holds the settings of the hashes and of pass records.
type Record struct {
	// Env are names only: the values go into the hashes.
	Env        []string            `json:"env"`
	Files      []string            `json:"files"`
	Tools      map[string][]string `json:"tools"`
	AllowSkips []string            `json:"allow_skips"`
	Inputs     map[string]string   `json:"inputs"`
	// Outside are paths outside the repository as configured, "~" not expanded.
	Outside []string `json:"outside"`
}

// Group is a set of targets run together.
type Group struct {
	Name    string   `json:"name"`
	Targets []Target `json:"targets"`
}

// Target is one unit of a check. For Go it is a package import path, for node a
// command or a Vitest shard.
type Target struct {
	Name string `json:"name"`
	// Hash identifies the inputs. It is empty for a target that is never
	// recorded.
	Hash            string  `json:"hash"`
	EstimateSeconds float64 `json:"estimate_seconds"`
	// Tests, for Go, are the only tests of the package that run. Without it
	// every test runs.
	Tests []string `json:"tests,omitempty"`
}

// Read loads and validates a plan file.
func Read(path string) (*Plan, error) {
	var p Plan
	if err := jsonfile.Read(path, &p); err != nil {
		return nil, err
	}
	if err := p.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &p, nil
}

func (p *Plan) validate() error {
	switch {
	case p.Version != Version:
		return fmt.Errorf("unsupported plan version %d", p.Version)
	case !config.ValidCheckName(p.Check):
		return fmt.Errorf("invalid check name %q", p.Check)
	case p.Commit == "":
		return errors.New("commit is missing")
	case p.Kind != config.KindGo && p.Kind != config.KindNode && p.Kind != config.KindCommand:
		return fmt.Errorf("unsupported kind %q", p.Kind)
	case (p.Kind == config.KindNode) != (p.Node != nil):
		return errors.New("node must be set for kind node only")
	case (p.Kind == config.KindCommand) != (p.Command != nil):
		return errors.New("command must be set for kind command only")
	case !filepath.IsLocal(p.Dir):
		return fmt.Errorf("dir %q is not inside the repository", p.Dir)
	case p.Args == nil:
		return errors.New("args is missing")
	case p.Build == nil:
		return errors.New("build is missing")
	case slices.ContainsFunc(p.Build, func(s string) bool { return s == "" || strings.HasPrefix(s, "-") }):
		return errors.New("invalid build pattern")
	case p.Groups == nil:
		return errors.New("groups is missing")
	}
	groups, targets := map[string]bool{}, map[string]bool{}
	for _, g := range p.Groups {
		if g.Name == "" || groups[g.Name] {
			return fmt.Errorf("empty or duplicate group name %q", g.Name)
		}
		groups[g.Name] = true
		if len(g.Targets) == 0 {
			return fmt.Errorf("group %q has no targets", g.Name)
		}
		for _, t := range g.Targets {
			if t.Name == "" || strings.HasPrefix(t.Name, "-") || targets[t.Name] {
				return fmt.Errorf("invalid or duplicate target name %q", t.Name)
			}
			targets[t.Name] = true
			if t.Tests != nil && (p.Kind != config.KindGo || t.Hash != "" || len(t.Tests) == 0 ||
				slices.ContainsFunc(t.Tests, func(s string) bool { return !golang.IsTestName(s) })) {
				return fmt.Errorf("invalid tests of target %q", t.Name)
			}
		}
	}
	if p.Node != nil {
		return p.Node.validate(targets)
	}
	if p.Command != nil {
		return p.validateCommand(targets)
	}
	return nil
}

// validateCommand checks the command and that the only target is the check.
func (p *Plan) validateCommand(targets map[string]bool) error {
	c := p.Command
	if len(c.Command) == 0 || c.Command[0] == "" || c.Args == nil {
		return errors.New("invalid command settings")
	}
	if slices.ContainsFunc(c.Args, func(a string) bool {
		return a != "." && (!strings.HasPrefix(a, "./") || !filepath.IsLocal(a))
	}) {
		return errors.New("invalid command argument")
	}
	if len(p.Groups) > 1 || len(p.Groups) == 1 && (p.Groups[0].Name != "1" || len(targets) != 1 || !targets[p.Check]) {
		return errors.New("a command plan has at most one group, 1, with the check as its target")
	}
	if len(p.Build) > 0 {
		return errors.New("a command plan has no build")
	}
	return nil
}

// validate checks that every target has something to run.
func (n *Node) validate(targets map[string]bool) error {
	known := map[string]bool{}
	for name, command := range n.Commands {
		if len(command) == 0 {
			return fmt.Errorf("command %q is empty", name)
		}
		known[name] = true
	}
	if v := n.Vitest; v != nil {
		if v.Args == nil || v.Related == nil || v.Shards < 1 || len(v.Related) > 0 && v.Shards != 1 {
			return errors.New("invalid vitest settings")
		}
		if v.Files != nil && (len(v.Files) == 0 || len(v.Related) > 0 || v.Shards != 1 ||
			slices.ContainsFunc(v.Files, func(f string) bool { return !filepath.IsLocal(f) })) {
			return errors.New("invalid vitest files")
		}
		if slices.ContainsFunc(v.Related, func(f string) bool { return !filepath.IsLocal(f) }) {
			return errors.New("invalid related file")
		}
		for i := range min(v.Shards, len(targets)) {
			known[VitestTarget(i+1, v.Shards)] = true
		}
	}
	for name := range targets {
		if !known[name] {
			return fmt.Errorf("target %q has nothing to run", name)
		}
	}
	return nil
}

// Group returns the group with the name.
func (p *Plan) Group(name string) (Group, bool) {
	for _, g := range p.Groups {
		if g.Name == name {
			return g, true
		}
	}
	return Group{}, false
}
