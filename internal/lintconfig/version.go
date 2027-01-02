package lintconfig

import "golang.org/x/mod/modfile"

const (
	// versionRule is the name of the rule on the golangci-lint version.
	versionRule   = "golangci-version"
	golangciPath  = "github.com/golangci/golangci-lint/v2"
	golangciWants = "v2.16.0"
)

// GoMod is the go.mod that requires golangci-lint.
type GoMod struct {
	// Path names the file in failures and errors.
	Path string
	Data []byte
}

// versionProblem returns how the required golangci-lint differs from the
// shared version, or "". replace directives are not read.
func versionProblem(goMod GoMod) (string, error) {
	file, err := modfile.Parse(goMod.Path, goMod.Data, nil)
	if err != nil {
		return "", err
	}
	for _, r := range file.Require {
		if r.Mod.Path != golangciPath {
			continue
		}
		if r.Mod.Version == golangciWants {
			return "", nil
		}
		return goMod.Path + " requires golangci-lint " + r.Mod.Version + "; require " + golangciWants, nil
	}
	return goMod.Path + " does not require " + golangciPath + "; require it at " + golangciWants, nil
}
