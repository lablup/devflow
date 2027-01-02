// Package devflow is the golangci-lint module plugin `devflow`: the analyzers of lint/rules.
// The lint command of a repository registers it:
//
//	register.Plugin(devflow.Name, devflow.New)
package devflow

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"

	"github.com/lablup/devflow/lint/rules"
)

// Name is the name of the linter.
const Name = "devflow"

type settings struct {
	Forbid     []rules.Forbidden  `json:"forbid"`
	PackageVar packageVarSettings `json:"packagevar"`
	Goroutine  goroutineSettings  `json:"goroutine"`
	AnyUse     anyUseSettings     `json:"anyuse"`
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
	if err := s.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", Name, err)
	}
	return plugin{settings: s}, nil
}

func (s settings) validate() error {
	return errors.Join(
		validateForbid(s.Forbid),
		validateDirs("packagevar.embed", s.PackageVar.Embed),
		validateDirs("goroutine.allow", s.Goroutine.Allow),
		validateDirs("anyuse.check", s.AnyUse.Check),
		validateDirs("anyuse.allow", s.AnyUse.Allow),
	)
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

func (p plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{
		rules.GlobalState(p.settings.Forbid),
		rules.PackageVar(p.settings.PackageVar.Embed),
		rules.Goroutine(p.settings.Goroutine.Allow),
		rules.AnyUse(p.settings.AnyUse.Check, p.settings.AnyUse.Allow),
	}, nil
}

func (plugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}
