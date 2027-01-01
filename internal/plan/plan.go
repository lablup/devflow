// Package plan defines the plan: the targets of a check, split into groups.
package plan

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lablup/devflow/config"
	"github.com/lablup/devflow/internal/jsonfile"
)

// Version is the plan format version.
const Version = 3

// Plan is the output of `devflow plan`.
type Plan struct {
	Version int    `json:"version"`
	Check   string `json:"check"`
	Commit  string `json:"commit"`
	Reason  string `json:"reason"`
	// Kind, Dir and Args are how `devflow run` executes the targets.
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
}

// Record holds the settings of the hashes and of pass records.
type Record struct {
	// Env are names only: the values go into the hashes.
	Env        []string            `json:"env"`
	Files      []string            `json:"files"`
	Tools      map[string][]string `json:"tools"`
	AllowSkips []string            `json:"allow_skips"`
	Inputs     map[string]string   `json:"inputs"`
}

// Group is a set of targets run together.
type Group struct {
	Name    string   `json:"name"`
	Targets []Target `json:"targets"`
}

// Target is one unit of a check. For Go it is a package import path.
type Target struct {
	Name string `json:"name"`
	// Hash identifies the inputs. It is empty for a target that is never
	// recorded.
	Hash            string  `json:"hash"`
	EstimateSeconds float64 `json:"estimate_seconds"`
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
	case p.Kind != config.KindGo:
		return fmt.Errorf("unsupported kind %q", p.Kind)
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
