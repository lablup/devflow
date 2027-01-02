// Package devflow is the golangci-lint module plugin `devflow`: the analyzers of lint/rules.
// The lint command of a repository registers it:
//
//	register.Plugin(devflow.Name, devflow.New)
package devflow

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"

	"github.com/lablup/devflow/lint/rules"
)

// Name is the name of the linter.
const Name = "devflow"

type settings struct {
	Forbid       []rules.Forbidden          `json:"forbid"`
	ConcreteType rules.ConcreteTypeSettings `json:"concretetype"`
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
	if err := validate(s.Forbid); err != nil {
		return nil, fmt.Errorf("%s: %w", Name, err)
	}
	if err := validateConcreteType(s.ConcreteType); err != nil {
		return nil, fmt.Errorf("%s: concretetype: %w", Name, err)
	}
	return plugin{settings: s}, nil
}

func validate(forbid []rules.Forbidden) error {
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

// validateDir checks one directory relative to the module root, without "/...".
func validateDir(key, dir string) error {
	if strings.HasSuffix(dir, "/...") {
		return fmt.Errorf("%s: %q is not one directory", key, dir)
	}
	return validateDirs(key, []string{dir})
}

func (p plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{
		rules.GlobalState(p.settings.Forbid),
		rules.ConcreteType(p.settings.ConcreteType),
	}, nil
}

func (plugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}
