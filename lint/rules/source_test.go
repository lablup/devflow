package rules

import (
	"go/types"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestModuleDir(t *testing.T) {
	module := &analysis.Module{Path: "example.com/app"}
	tests := map[string]struct {
		module *analysis.Module
		path   string
		dir    string
		ok     bool
	}{
		"root":         {module, "example.com/app", ".", true},
		"package":      {module, "example.com/app/internal/db", "internal/db", true},
		"other module": {module, "example.com/apps/db", "example.com/apps/db", false},
		"no module":    {nil, "example.com/app/db", "example.com/app/db", true},
		"empty module": {&analysis.Module{}, "example.com/app/db", "example.com/app/db", true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir, ok := moduleDir(&analysis.Pass{Module: tt.module}, tt.path)
			if dir != tt.dir || ok != tt.ok {
				t.Errorf("moduleDir(%q) = %q, %t, want %q, %t", tt.path, dir, ok, tt.dir, tt.ok)
			}
		})
	}
}

func TestPackageDir(t *testing.T) {
	tests := map[string]struct {
		path, name, dir string
	}{
		"package":               {"example.com/app/foo", "foo", "foo"},
		"external test package": {"example.com/app/foo_test", "foo_test", "foo"},
		"directory ends _test":  {"example.com/app/foo_test", "foo", "foo_test"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			pass := &analysis.Pass{
				Module: &analysis.Module{Path: "example.com/app"},
				Pkg:    types.NewPackage(tt.path, tt.name),
			}
			if dir := packageDir(pass); dir != tt.dir {
				t.Errorf("packageDir(%q, %q) = %q, want %q", tt.path, tt.name, dir, tt.dir)
			}
		})
	}
}

func TestMatchDir(t *testing.T) {
	tests := map[string]struct {
		pattern, dir string
		want         bool
	}{
		"same":                  {"internal/db", "internal/db", true},
		"subdirectory":          {"internal/db", "internal/db/sql", false},
		"parent":                {"internal/db", "internal", false},
		"tree itself":           {"internal/db/...", "internal/db", true},
		"tree subdirectory":     {"internal/db/...", "internal/db/sql/x", true},
		"tree same prefix":      {"internal/db/...", "internal/dbx", false},
		"root":                  {".", ".", true},
		"root not below":        {".", "internal", false},
		"every directory":       {"./...", "internal/db", true},
		"every directory, root": {"./...", ".", true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := matchDir([]string{tt.pattern}, tt.dir); got != tt.want {
				t.Errorf("matchDir(%q, %q) = %t, want %t", tt.pattern, tt.dir, got, tt.want)
			}
		})
	}
}
