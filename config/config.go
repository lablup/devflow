// Package config reads .devflow.yaml, the per-repository devflow settings.
package config

import "regexp"

// FileName is the configuration file at the repository root.
const FileName = ".devflow.yaml"

// Version is the supported configuration version.
const Version = 1

// KindGo is the check kind that runs Go tests.
const KindGo = "go"

// Config is the content of .devflow.yaml.
type Config struct {
	Version int
	Repo    Repo
	Checks  map[string]Check
}

// Repo holds the repository settings.
type Repo struct {
	MergeBases     []string
	RequiredChecks []string
}

// Check is one verification of the repository.
type Check struct {
	Kind string
	// Dir is the module directory, relative to the repository root.
	Dir      string
	Packages []string
	// Args are added to `go test`.
	Args []string
}

var checkName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// ValidCheckName reports whether name is usable as a check name and a file name.
func ValidCheckName(name string) bool {
	return checkName.MatchString(name)
}
