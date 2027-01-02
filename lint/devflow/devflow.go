// Package devflow is the golangci-lint module plugin `devflow`: the analyzers of lint/rules.
// The lint command of a repository registers it:
//
//	register.Plugin(devflow.Name, devflow.New)
package devflow

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"

	"github.com/lablup/devflow/lint/layers"
	"github.com/lablup/devflow/lint/rules"
)

// Name is the name of the linter.
const Name = "devflow"

type settings struct {
	Forbid      []rules.Forbidden   `json:"forbid"`
	BlankImport blankImportSettings `json:"blankimport"`
	// ConcreteType are the settings of concretetype.
	ConcreteType rules.ConcreteTypeSettings `json:"concretetype"`
	PackageVar   packageVarSettings         `json:"packagevar"`
	Goroutine    goroutineSettings          `json:"goroutine"`
	AnyUse       anyUseSettings             `json:"anyuse"`
	// SiblingImport are the settings of siblingimport.
	SiblingImport rules.SiblingImportSettings `json:"siblingimport"`
	LayerImport   layerImportSettings         `json:"layerimport"`
	// Disable lists the names of the analyzers that do not run.
	Disable []string `json:"disable"`
}

type layerImportSettings struct {
	// Config is the configuration file of the layer files, relative to the module root.
	Config string `json:"config"`
}

type blankImportSettings struct {
	Allow []string `json:"allow"`
}

type packageVarSettings struct {
	Embed []string `json:"embed"`
}

type goroutineSettings struct {
	Allow []string `json:"allow"`
}

type anyUseSettings struct {
	Check []string `json:"check"`
	Allow []string `json:"allow"`
}

type plugin struct {
	settings settings
}

// New is the constructor golangci-lint calls with the settings of the linter.
func New(raw any) (register.LinterPlugin, error) {
	s, err := register.DecodeSettings[settings](raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Name, err)
	}
	if err := validate(s); err != nil {
		return nil, fmt.Errorf("%s: %w", Name, err)
	}
	return plugin{settings: s}, nil
}

// analyzers returns every analyzer, the disabled ones included.
func analyzers(s settings) []*analysis.Analyzer {
	return []*analysis.Analyzer{
		rules.GlobalState(s.Forbid),
		rules.DeferRelease(),
		rules.ResultCount(),
		rules.BlankImport(s.BlankImport.Allow),
		rules.ConcreteType(s.ConcreteType),
		rules.PackageVar(s.PackageVar.Embed),
		rules.Goroutine(s.Goroutine.Allow),
		rules.AnyUse(s.AnyUse.Check, s.AnyUse.Allow),
		rules.SiblingImport(s.SiblingImport),
		rules.LayerImport(s.LayerImport.Config),
	}
}

func validate(s settings) error {
	if err := validateForbid(s.Forbid); err != nil {
		return err
	}
	if err := validateList("blankimport.allow", s.BlankImport.Allow); err != nil {
		return err
	}
	if err := validateConcreteType(s.ConcreteType); err != nil {
		return fmt.Errorf("concretetype: %w", err)
	}
	if err := validateSiblingImport(s.SiblingImport); err != nil {
		return fmt.Errorf("siblingimport.%w", err)
	}
	if c := s.LayerImport.Config; c != "" {
		if err := layers.CheckConfigPath(c); err != nil {
			return fmt.Errorf("layerimport.config: %w", err)
		}
	}
	for _, d := range []struct {
		key  string
		dirs []string
	}{
		{"packagevar.embed", s.PackageVar.Embed},
		{"goroutine.allow", s.Goroutine.Allow},
		{"anyuse.check", s.AnyUse.Check},
		{"anyuse.allow", s.AnyUse.Allow},
	} {
		if err := validateDirs(d.key, d.dirs); err != nil {
			return err
		}
	}
	if err := validateList("disable", s.Disable); err != nil {
		return err
	}
	all := analyzers(s)
	for i, name := range s.Disable {
		if !slices.ContainsFunc(all, func(a *analysis.Analyzer) bool { return a.Name == name }) {
			return fmt.Errorf("disable[%d]: unknown analyzer %q", i, name)
		}
	}
	return nil
}

// validateList rejects empty and repeated values.
func validateList(key string, values []string) error {
	for i, v := range values {
		switch {
		case v == "":
			return fmt.Errorf("%s[%d]: empty value", key, i)
		case slices.Contains(values[:i], v):
			return fmt.Errorf("%s[%d]: %q is listed twice", key, i, v)
		}
	}
	return nil
}

func validateForbid(forbid []rules.Forbidden) error {
	const (
		element    = `[A-Za-z0-9_.~+\-]+`
		identifier = `[\pL_][\pL\pN_]*`
		object     = element + `(/` + element + `)*\.` + identifier
	)
	format := regexp.MustCompile(`^(` + object + `|\(\*?` + object + `\)\.` + identifier + `)$`)
	seen := make(map[string]bool, len(forbid))
	for i, f := range forbid {
		switch {
		case f.Func == "":
			return fmt.Errorf("forbid[%d]: func is required", i)
		case !format.MatchString(f.Func):
			return fmt.Errorf("forbid[%d]: func %q is not pkg.Func, (*pkg.Type).Method or (pkg.Type).Method", i, f.Func)
		case f.Message == "":
			return fmt.Errorf("forbid[%d]: message is required", i)
		case seen[f.Func]:
			return fmt.Errorf("forbid[%d]: func %q is listed twice", i, f.Func)
		}
		seen[f.Func] = true
	}
	return nil
}

func validateConcreteType(s rules.ConcreteTypeSettings) error {
	if err := validateDirs("types", s.Types); err != nil {
		return err
	}
	if err := validateDirs("assembly", s.Assembly); err != nil {
		return err
	}
	const identifier = `[\pL_][\pL\pN_]*`
	format := regexp.MustCompile(`^` + identifier + `(\.` + identifier + `)?: (\S+)\.` + identifier + `$`)
	packages := make(map[string]bool, len(s.Remaining))
	for i, r := range s.Remaining {
		key := fmt.Sprintf("remaining[%d]", i)
		if err := validateDir(key+".package", r.Package); err != nil {
			return err
		}
		switch {
		case packages[r.Package]:
			return fmt.Errorf("%s: package %q is listed twice", key, r.Package)
		case len(r.Uses) == 0:
			return fmt.Errorf("%s: uses is required", key)
		}
		packages[r.Package] = true
		uses := make(map[string]bool, len(r.Uses))
		for j, use := range r.Uses {
			match := format.FindStringSubmatch(use)
			switch {
			case match == nil || validateDir(key, match[2]) != nil:
				return fmt.Errorf("%s.uses[%d]: %q is not <declaration>: <directory>.<type>", key, j, use)
			case uses[use]:
				return fmt.Errorf("%s.uses[%d]: %q is listed twice", key, j, use)
			}
			uses[use] = true
		}
	}
	return nil
}

func validateSiblingImport(s rules.SiblingImportSettings) error {
	dirs := make(map[string]bool, len(s.Groups))
	for i, g := range s.Groups {
		key := fmt.Sprintf("groups[%d]", i)
		if err := validateDir(key+".dir", g.Dir); err != nil {
			return err
		}
		if dirs[g.Dir] {
			return fmt.Errorf("%s: dir %q is listed twice", key, g.Dir)
		}
		dirs[g.Dir] = true
		if err := validateNames(key+".shared", g.Shared); err != nil {
			return err
		}
	}
	return validateNames("test_suffixes", s.TestSuffixes)
}

// validateNames rejects empty and repeated values and values with "/".
func validateNames(key string, names []string) error {
	for i, name := range names {
		if strings.Contains(name, "/") {
			return fmt.Errorf("%s[%d]: %q is not a name without \"/\"", key, i, name)
		}
	}
	return validateList(key, names)
}

// validateDir checks one directory relative to the module root, without "/...".
func validateDir(key, dir string) error {
	if strings.HasSuffix(dir, "/...") {
		return fmt.Errorf("%s: %q is not one directory", key, dir)
	}
	return validateDirs(key, []string{dir})
}

func (p plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return slices.DeleteFunc(analyzers(p.settings), func(a *analysis.Analyzer) bool {
		return slices.Contains(p.settings.Disable, a.Name)
	}), nil
}

func (plugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}
