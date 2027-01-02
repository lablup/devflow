package lintconfig

import (
	"errors"
	"fmt"
	"regexp"
	"slices"

	"go.yaml.in/yaml/v3"
)

// Values of linters.default.
const (
	defaultStandard = "standard"
	defaultAll      = "all"
	defaultNone     = "none"
	defaultFast     = "fast"
)

// pluginName is the linter name of the devflow module plugin.
const pluginName = "devflow"

// standardLinters are the built-in linters of linters.default "standard".
// Module plugins belong to it too.
var standardLinters = []string{"errcheck", "govet", "ineffassign", "staticcheck", "unused"}

// slowLinters are the linters of the rules that linters.fast-only drops: those
// that golangci-lint marks as slow, mostly because they need type information.
var slowLinters = []string{
	"bodyclose", "errcheck", "exhaustive", "forbidigo", "govet", "revive", "rowserrcheck", "staticcheck", "unused", pluginName,
}

// golangci is the part of a .golangci.yml the rules read. Other keys are ignored.
type golangci struct {
	Version string `yaml:"version"`
	Linters struct {
		Default    string         `yaml:"default"`
		FastOnly   bool           `yaml:"fast-only"`
		Enable     []string       `yaml:"enable"`
		Disable    []string       `yaml:"disable"`
		Settings   linterSettings `yaml:"settings"`
		Exclusions struct {
			Rules []exclusion `yaml:"rules"`
		} `yaml:"exclusions"`
	} `yaml:"linters"`
	Formatters struct {
		Enable []string `yaml:"enable"`
	} `yaml:"formatters"`

	devflow devflowPlugin
	// exclusions are the exclusion rules that apply to every file.
	exclusions []compiledExclusion
	forbidden  []compiledForbid
}

type linterSettings struct {
	Nolintlint struct {
		RequireSpecific    bool     `yaml:"require-specific"`
		RequireExplanation bool     `yaml:"require-explanation"`
		AllowNoExplanation []string `yaml:"allow-no-explanation"`
	} `yaml:"nolintlint"`
	Exhaustive struct {
		Check                      []string `yaml:"check"`
		DefaultSignifiesExhaustive bool     `yaml:"default-signifies-exhaustive"`
		ExplicitExhaustive         bool     `yaml:"explicit-exhaustive"`
		ExplicitExhaustiveSwitch   bool     `yaml:"explicit-exhaustive-switch"`
		ExplicitExhaustiveMap      bool     `yaml:"explicit-exhaustive-map"`
		OnlyTypes                  []string `yaml:"only-types"`
		PackageScopeOnly           bool     `yaml:"package-scope-only"`
		OnlyIotaConstants          bool     `yaml:"only-iota-constants"`
		DisregardConstantsBitwise  bool     `yaml:"disregard-constants-bitwise"`
	} `yaml:"exhaustive"`
	Revive struct {
		Rules []reviveRule `yaml:"rules"`
	} `yaml:"revive"`
	Forbidigo struct {
		AnalyzeTypes bool     `yaml:"analyze-types"`
		Forbid       []forbid `yaml:"forbid"`
	} `yaml:"forbidigo"`
	Depguard struct {
		Rules map[string]depguardRule `yaml:"rules"`
	} `yaml:"depguard"`
	// Other custom linters have settings of their own shapes.
	Custom map[string]yaml.Node `yaml:"custom"`
}

type reviveRule struct {
	Name      string `yaml:"name"`
	Arguments []any  `yaml:"arguments"`
	Disabled  bool   `yaml:"disabled"`
}

type forbid struct {
	Pattern string `yaml:"pattern"`
	Pkg     string `yaml:"pkg"`
	Msg     string `yaml:"msg"`
}

type depguardRule struct {
	Deny []struct {
		Pkg string `yaml:"pkg"`
	} `yaml:"deny"`
}

type devflowPlugin struct {
	Type     string `yaml:"type"`
	Settings struct {
		Disable      []string `yaml:"disable"`
		ConcreteType struct {
			Types []any `yaml:"types"`
		} `yaml:"concretetype"`
		SiblingImport struct {
			Groups []any `yaml:"groups"`
		} `yaml:"siblingimport"`
	} `yaml:"settings"`
}

type exclusion struct {
	Linters    []string `yaml:"linters"`
	Path       string   `yaml:"path"`
	PathExcept string   `yaml:"path-except"`
	Text       string   `yaml:"text"`
	Source     string   `yaml:"source"`
}

type compiledExclusion struct {
	linters []string
	// text is nil for a rule that excludes every report.
	text *regexp.Regexp
}

type compiledForbid struct {
	pattern, pkg *regexp.Regexp
	msg          string
}

func parse(data []byte) (*golangci, error) {
	c := &golangci{}
	if err := yaml.Unmarshal(data, c); err != nil {
		return nil, err
	}
	if c.Version != "2" {
		return nil, errors.New(`version must be "2"`)
	}
	switch c.Linters.Default {
	case "", defaultStandard, defaultAll, defaultNone, defaultFast:
	default:
		return nil, fmt.Errorf("linters.default: unknown value %q", c.Linters.Default)
	}
	if node, ok := c.Linters.Settings.Custom[pluginName]; ok {
		if err := node.Decode(&c.devflow); err != nil {
			return nil, fmt.Errorf("linters.settings.custom.%s: %w", pluginName, err)
		}
	}
	if err := c.compileExclusions(); err != nil {
		return nil, err
	}
	return c, c.compileForbid()
}

// compileExclusions keeps the exclusion rules without a path or source
// condition. The others leave some code checked and are not compared.
func (c *golangci) compileExclusions() error {
	for i, e := range c.Linters.Exclusions.Rules {
		if e.Path != "" || e.PathExcept != "" || e.Source != "" {
			continue
		}
		compiled := compiledExclusion{linters: e.Linters}
		if e.Text != "" {
			var err error
			if compiled.text, err = regexp.Compile(e.Text); err != nil {
				return fmt.Errorf("linters.exclusions.rules[%d].text: %w", i, err)
			}
		}
		c.exclusions = append(c.exclusions, compiled)
	}
	return nil
}

func (c *golangci) compileForbid() error {
	for i, f := range c.Linters.Settings.Forbidigo.Forbid {
		compiled := compiledForbid{msg: f.Msg}
		var err error
		if compiled.pattern, err = regexp.Compile(f.Pattern); err != nil {
			return fmt.Errorf("linters.settings.forbidigo.forbid[%d].pattern: %w", i, err)
		}
		if compiled.pkg, err = regexp.Compile(f.Pkg); err != nil {
			return fmt.Errorf("linters.settings.forbidigo.forbid[%d].pkg: %w", i, err)
		}
		c.forbidden = append(c.forbidden, compiled)
	}
	return nil
}

// enabled reports whether golangci-lint runs the linter. With default "fast"
// only the linters of linters.enable count.
func (c *golangci) enabled(linter string) bool {
	if slices.Contains(c.Linters.Disable, linter) {
		return false
	}
	if slices.Contains(c.Linters.Enable, linter) {
		return true
	}
	switch c.Linters.Default {
	case defaultAll:
		return true
	case "", defaultStandard:
		return linter == pluginName || slices.Contains(standardLinters, linter)
	}
	return false
}
